package estimate

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/pulumi"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// laterText is what Pulumi writes for a value only the update tells.
const laterText = "04da6b54-80e4-46f7-96ec-b56ff0331ba9"

// bridgedPackages are Pulumi's providers made from one of Terraform's, by its
// name, with the directory of the mappings of each.
var bridgedPackages = map[string]struct{ name, directory string }{
	"hashicorp/aws":     {"aws", "aws"},
	"hashicorp/azurerm": {"azure", "azure"},
	"hashicorp/google":  {"gcp", "google"},
}

// pulumiType is a type of Terraform's as Pulumi has it.
type pulumiType struct {
	pulumi.Type
	token string
	kinds map[string]string
}

// name is what Pulumi calls the attribute at a path of the schema.
func (t pulumiType) name(path string) string {
	if name := t.Names[path]; name != "" {
		return name
	}
	return pulumi.Name(path[strings.LastIndex(path, ".")+1:], t.kinds[path] == "list" && !slices.Contains(t.One, path))
}

// pulumiTypes are the types of the providers Pulumi made from Terraform's, by
// Terraform's names.
func pulumiTypes(t *testing.T) map[string]pulumiType {
	t.Helper()
	types := map[string]pulumiType{}
	for _, of := range bridgedPackages {
		table, err := pulumi.Read(of.name)
		if err != nil {
			t.Fatal(err)
		}
		text, err := fs.ReadFile(mappings.Files, of.directory+"/schema.json")
		if err != nil {
			t.Fatal(err)
		}
		var schema struct {
			Types map[string]struct {
				Paths map[string]string `json:"paths"`
			} `json:"types"`
		}
		if err := json.Unmarshal(text, &schema); err != nil {
			t.Fatal(err)
		}
		for token, made := range table.Types {
			kinds := schema.Types[made.As].Paths
			if made.Kinds != nil {
				kinds = made.Kinds
			}
			types[made.As] = pulumiType{Type: made, token: token, kinds: kinds}
		}
	}
	return types
}

// TestAPreviewCostsWhatTheSamePlanDoes writes the resources of every golden plan
// of Terraform again as the preview of a Pulumi stack, and holds each part of
// each to the price it has in the plan.
func TestAPreviewCostsWhatTheSamePlanDoes(t *testing.T) {
	f := newFixture(t)
	w := previewWriter{types: pulumiTypes(t)}
	compared, count := counted()
	eachGolden(t, func(t *testing.T, dir string) {
		data, err := os.ReadFile(filepath.Join(dir, "plan.json"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(data, []byte(`{"format_version"`)) && !bytes.Contains(data, []byte(`"format_version"`)) {
			return
		}
		data = withoutImages(t, data)
		p, err := plan.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		text, renamed := w.write(t, p, data)
		if len(renamed) == 0 {
			return
		}
		twin{dir: dir, plan: p, text: text, renamed: renamed, but: func(address string) bool {
			return noPreview[filepath.Base(dir)+": "+address] != ""
		}}.hold(t, f, count)
	})
	if raceSlowdown != 1 {
		return // Some goldens are left out, so not every type is compared.
	}
	set, err := shipped()
	if err != nil {
		t.Fatal(err)
	}
	for as := range w.types {
		for provider := range bridgedPackages {
			if _, priced := set.Lookup(provider, as); priced && compared[as] == 0 {
				t.Errorf("no golden plan holds a %s to compare with", as)
			}
		}
	}
}

// twin is a golden plan written again as the preview of a stack.
type twin struct {
	dir     string
	plan    *plan.Plan
	text    []byte
	renamed map[string]string
	// but says which resources cannot cost the same.
	but func(address string) bool
}

// counted counts the resources compared, by their types.
func counted() (compared map[string]int, count func(string)) {
	var mu sync.Mutex
	compared = map[string]int{}
	return compared, func(name string) {
		mu.Lock()
		defer mu.Unlock()
		compared[name]++
	}
}

// hold holds each part of each resource of the preview to the price it has in
// the plan.
func (w twin) hold(t *testing.T, f fixture, count func(string)) {
	t.Helper()
	dir, p, text, renamed := w.dir, w.plan, w.text, w.renamed
	stated, err := os.ReadFile(filepath.Join(dir, "usage.yaml"))
	if err != nil {
		stated = []byte("version: 1\n")
	}
	again, err := plan.Parse(text)
	if err != nil {
		t.Fatalf("%s: %v", dir, err)
	}
	was, is := map[string]Resource{}, map[string]Resource{}
	for _, side := range []struct {
		plan  *plan.Plan
		usage []byte
		into  map[string]Resource
	}{{p, stated, was}, {again, usageInStacks(t, p, stated, renamed), is}} {
		u, err := usage.Parse(side.usage)
		if err != nil {
			t.Fatalf("%s: %v\n%s", dir, err, side.usage)
		}
		result, err := Run(Options{Plan: side.plan, Mappings: f.mappings, Usage: u, Bundle: f.bundle, At: estimatetest.At, eachAlone: true})
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		for _, resource := range result.Resources {
			side.into[resource.Address] = resource
		}
	}
	for address, to := range renamed {
		before, after := was[address], is[to]
		if after.Address == "" {
			t.Errorf("%s: %s is not in the preview as %s", dir, address, to)
			continue
		}
		count(before.Type)
		if w.but(address) {
			continue
		}
		if a, b := costsOf(before), costsOf(after); a != b || (before.Free != "") != (after.Free != "") {
			t.Errorf("%s: %s as a plan:\n%s%s%v\nas a preview:\n%s%s%v", dir, address, a, before.Unsupported, before.LeftOut, b, after.Unsupported, after.LeftOut)
		}
	}
}

// TestAPreviewOfAzureNativeCostsWhatTheSamePlanDoes is the same for the
// provider of Azure whose types are Azure's own. A resource of a type it lacks
// is of the other one.
func TestAPreviewOfAzureNativeCostsWhatTheSamePlanDoes(t *testing.T) {
	f := newFixture(t)
	azapi := azapiTypes(t)
	types, tokens := pulumiTypes(t), nativeTokens(t, "azure-native")
	_, count := counted()
	eachGolden(t, func(t *testing.T, dir string) {
		if !strings.HasPrefix(filepath.Base(dir), "az-") || strings.HasPrefix(filepath.Base(dir), "az-azapi-") || strings.HasPrefix(filepath.Base(dir), "az-whatif-") {
			return
		}
		data, err := os.ReadFile(filepath.Join(dir, "plan.json"))
		if err != nil {
			t.Fatal(err)
		}
		p, err := plan.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		written, native, ignores := asAzapi(t, data, azapi)
		if len(native) == 0 {
			return
		}
		w := previewWriter{types: types, native: map[string]nativeResource{}}
		changes := list(decoded(t, data)["resource_changes"])
		for n, change := range list(decoded(t, written)["resource_changes"]) {
			body := object(change["change"])
			name, _ := cmp.Or(object(body["after"])["type"], object(body["before"])["type"]).(string)
			name, _, _ = strings.Cut(name, "@")
			token, before, after := tokens[strings.ToLower(name)], azureNative(name, body, "before"), azureNative(name, body, "after")
			for as, several := range tokens {
				// A property names the end of the type.
				if parent, property, found := strings.Cut(strings.TrimSuffix(as, "type}")+"Type", "/{"); found && strings.HasPrefix(strings.ToLower(name), parent+"/") && token == "" {
					token = several
					before[property], after[property] = name[len(parent)+1:], name[len(parent)+1:]
				}
			}
			if change["type"] == "azapi_resource" && token != "" {
				w.native[changes[n]["address"].(string)] = nativeResource{
					token: token, before: before, after: after, settings: azapi[name].Settings,
					named: func(path string) string {
						path, _, _ = strings.Cut(strings.TrimPrefix(path, "properties."), ".")
						return strings.TrimSuffix(path, "[]")
					},
				}
			}
		}
		text, renamed := w.write(t, p, data)
		twin{dir: dir, plan: p, text: text, renamed: renamed, but: func(address string) bool {
			return ignores[address] || noTwin[filepath.Base(dir)+": "+address] != ""
		}}.hold(t, f, count)
	})
}

// TestAPreviewOfAWSNativeCostsWhatTheSamePlanDoes is the same for the provider
// of AWS whose types are CloudFormation's.
func TestAPreviewOfAWSNativeCostsWhatTheSamePlanDoes(t *testing.T) {
	f := newFixture(t)
	stacks := stackWriter{types: stackTypes(t), properties: stackProperties(t)}
	types, tokens := pulumiTypes(t), nativeTokens(t, "aws-native")
	_, count := counted()
	eachGolden(t, func(t *testing.T, dir string) {
		data, err := os.ReadFile(filepath.Join(dir, "plan.json"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(data, []byte(`hashicorp/aws"`)) {
			return
		}
		data = withoutImages(t, data)
		p, err := plan.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		order, placed, ignores := stacks.place(t, p, data)
		w := previewWriter{types: types, native: map[string]nativeResource{}}
		owners := map[string]string{}
		for _, made := range order {
			if made.also == "" {
				owners[made.stack.name+"/"+made.logical] = made.r.Address
			}
		}
		for _, made := range order {
			own := nativeResource{
				token: tokens[strings.ToLower(made.name)], settings: made.of.Settings,
				before: object(asNative(made.before)), after: object(asNative(made.after)),
				named: func(path string) string {
					path, _, _ = strings.Cut(path, ".")
					path, _, _ = strings.Cut(path, "[")
					return pulumi.NativeName(path)
				},
			}
			if was := made.r.Before; made.r.Type == "aws_launch_template" && own.before != nil {
				for attribute, property := range map[string]string{"latest_version": "latestVersionNumber", "default_version": "defaultVersionNumber"} {
					if number, _ := was.Get(attribute); number.State == plan.Known {
						own.before[property] = fmt.Sprint(number.Raw)
					}
				}
			}
			if made.also != "" {
				owner, part, isPart := strings.Cut(placed[made.r.Address], ".")
				if !isPart {
					continue
				}
				own.of = owners[owner]
				property, index, _ := strings.Cut(part, "[")
				own.path = pulumi.NativeName(property)
				if index != "" {
					own.path += "[" + index
				}
			}
			if own.token != "" {
				w.native[made.r.Address] = own
			}
		}
		if len(w.native) == 0 {
			return
		}
		text, renamed := w.write(t, p, data)
		twin{dir: dir, plan: p, text: text, renamed: renamed, but: func(address string) bool {
			return ignores[address] || noTwin[filepath.Base(dir)+": "+address] != ""
		}}.hold(t, f, count)
	})
}

// noPreview are the resources of the golden plans that a preview states
// otherwise, each with the reason.
var noPreview = map[string]string{
	"image-volumes: aws_instance.grows":                                             "its volumes are in the state, and the program gives none",
	"image-volumes: aws_instance.runs":                                              "its volumes are in the state, and the program gives none",
	"asg-mixed: aws_autoscaling_group.unstated":                                     "the aws provider plans no On-Demand instances where the share is left out, which a preview does not state",
	`eks-by-module: module.cluster.module.nodes["batch"].aws_eks_node_group.this`:   "its settings are variables of a module left at null, which a preview does not have",
	`eks-by-module: module.cluster.module.nodes["web"].aws_eks_node_group.this`:     "its settings are variables of a module left at null, which a preview does not have",
	`eks-by-module: module.cluster.module.nodes["windows"].aws_eks_node_group.this`: "its settings are variables of a module left at null, which a preview does not have",
	"eks-by-module: module.others.aws_ecs_service.this":                             "its launch type is a variable of a module left at null, which a preview does not have",
	"eks-by-module: module.others.aws_vpn_connection.this":                          "its acceleration is a variable of a module left at null, which a preview does not have",
	"modules-typical: aws_vpc_endpoint.every_zone":                                  "its subnets come through a module's output, which a preview does not have",
	"modules-typical: aws_vpc_endpoint.one_zone":                                    "its subnet comes through a module's output, which a preview does not have",
	"modules-typical: module.shop.aws_autoscaling_group.this":                       "it names its template through a local value of a module, which a preview does not have",
	"modules-typical: module.shop.aws_cloudwatch_log_group.this":                    "its class is a variable of a module left at null, which a preview does not have",
	"modules-typical: module.shop.aws_lambda_function.this":                         "its architecture is a variable of a module left at null, which a preview does not have",
}

// previewWriter writes a plan as the preview of a stack.
type previewWriter struct {
	types map[string]pulumiType
	// native are, by their addresses in the plan, the resources of a provider
	// that calls the cloud itself.
	native map[string]nativeResource
}

// nativeResource is a resource of a plan as azure-native or aws-native has it.
type nativeResource struct {
	token         string
	before, after map[string]any
	// settings say which property states an attribute, and named what Pulumi
	// calls the first of its path.
	settings map[string]azapiSetting
	named    func(path string) string
	// of is the resource it is the part at path of, when it has none of its own.
	of, path string
}

// decoded reads a JSON object and keeps each number as it is written.
func decoded(t *testing.T, text []byte) map[string]any {
	t.Helper()
	var doc map[string]any
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.UseNumber()
	if err := decoder.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

// notInName are the characters of an address that a name here does without.
var notInName = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

// write answers the preview of a plan, and the new address of each resource.
func (w previewWriter) write(t *testing.T, p *plan.Plan, data []byte) (text []byte, renamed map[string]string) {
	t.Helper()
	doc := decoded(t, data)
	configs, inputs := map[string]map[string]any{}, map[string]map[string]any{}
	var walk func(prefix string, module map[string]any)
	walk = func(prefix string, module map[string]any) {
		for _, r := range list(module["resources"]) {
			configs[prefix+r["address"].(string)] = r
		}
		for name, call := range object(module["module_calls"]) {
			inputs[prefix+"module."+name+"."] = object(object(call)["expressions"])
			walk(prefix+"module."+name+".", object(object(call)["module"]))
		}
	}
	walk("", object(object(doc["configuration"])["root_module"]))
	all := map[string]*writtenResource{}
	for _, r := range p.Resources {
		if r.WrittenAs() != "" {
			continue // The table has no type that a newer one took the place of.
		}
		if w.types[r.Type].token != "" && bridgedPackages[r.Provider].name != "" && r.Azure == nil {
			all[r.Address] = &writtenResource{r: r}
		}
	}
	names := namer{all: all, inputs: inputs}
	tokens := map[string]string{}
	for address, made := range all {
		tokens[address] = w.types[made.r.Type].token
	}
	for address, own := range w.native {
		if all[address] != nil && own.of == "" {
			tokens[address] = own.token
		}
	}
	urn := func(address string) string {
		return "urn:pulumi:golden::shop::" + tokens[address] + "::" + notInName.ReplaceAllString(address, "_")
	}
	// project is the one of the provider, which a resource that names none has.
	var project any
	for _, change := range list(doc["resource_changes"]) {
		if own := object(object(change["change"])["after"])["project"]; own != nil && object(configs[keyless(change["address"].(string))]["expressions"])["project"] == nil {
			project = own
		}
	}
	depends := map[string]map[string]any{}
	for address, made := range all {
		of, given := w.types[made.r.Type], object(configs[keyless(address)]["expressions"])
		own, isNative := w.native[address]
		at := cmp.Or(own.of, address)
		if depends[at] == nil {
			depends[at] = map[string]any{}
		}
		for attribute, expression := range given {
			var from []any
			for _, other := range names.of(made, refsIn(expression)) {
				from = append(from, urn(cmp.Or(w.native[other].of, other)))
			}
			if len(from) > 0 && !isNative && (of.kinds[attribute] != "" || len(of.kinds) == 0) {
				depends[at][of.name(attribute)] = from
			}
			for name, setting := range own.settings {
				if top, _, _ := strings.Cut(name, "["); top != attribute || len(from) == 0 {
					continue
				}
				property := "parentName"
				if attribute == "scope" {
					property = attribute
				}
				if !setting.Parent {
					property = own.named(strings.TrimPrefix(own.path+"."+setting.From, "."))
				}
				before, _ := depends[at][property].([]any)
				depends[at][property] = append(before, from...)
			}
		}
	}
	var steps []any
	seen := map[string]bool{}
	renamed = map[string]string{}
	for _, change := range list(doc["resource_changes"]) {
		address := change["address"].(string)
		made := all[address]
		if made == nil || change["mode"] != "managed" || change["deposed"] != nil {
			continue
		}
		of, c := w.types[made.r.Type], object(change["change"])
		given := object(configs[keyless(address)]["expressions"])
		own, isNative := w.native[address]
		if own.of != "" {
			renamed[address] = pulumi.Short(tokens[own.of]) + "::" + notInName.ReplaceAllString(own.of, "_") + "." + own.path
			continue
		}
		op := opOf(c)
		if op == "" {
			continue
		}
		step := map[string]any{"op": op, "urn": urn(address)}
		state := map[string]any{"urn": urn(address), "custom": true, "type": tokens[address], "propertyDependencies": depends[address]}
		if region, err := p.Region(made.r); err == nil {
			provider := "urn:pulumi:golden::shop::pulumi:providers:" + strings.SplitN(tokens[address], ":", 2)[0] + "::" + region
			state["provider"] = provider + "::6c9f1a1e"
			if !seen[provider] {
				seen[provider] = true
				settings := map[string]any{"region": region}
				if project != nil {
					settings["project"] = project
				}
				steps = append(steps, map[string]any{"op": "same", "urn": provider, "newState": map[string]any{"urn": provider, "custom": true, "type": "pulumi:providers", "inputs": settings}})
			}
		}
		if before := object(c["before"]); before != nil {
			old := map[string]any{"id": before["id"], "outputs": of.outputs(before, ""), "inputs": of.inputs(before, nil, given, "", configs[keyless(address)] == nil)}
			if isNative {
				old["outputs"], old["inputs"] = own.before, own.before
			}
			for key, value := range state {
				old[key] = value
			}
			step["oldState"] = old
		}
		if after := object(c["after"]); after != nil {
			state["inputs"] = of.inputs(after, object(c["after_unknown"]), given, "", configs[keyless(address)] == nil)
			if isNative {
				state["inputs"] = own.after
			}
			step["newState"] = state
		}
		steps = append(steps, step)
		renamed[address] = pulumi.Short(tokens[address]) + "::" + notInName.ReplaceAllString(address, "_")
	}
	text, err := json.MarshalIndent(map[string]any{"steps": steps, "changeSummary": map[string]int{}}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return text, renamed
}

// outputs are the attributes of a resource that is there, as Pulumi's provider
// answers them.
func (t pulumiType) outputs(values map[string]any, under string) map[string]any {
	out := map[string]any{}
	for attribute, value := range values {
		path := under + attribute
		if value == nil || t.kinds[path] == "" || path == "id" || slices.Contains(t.Absent, path) {
			continue
		}
		out[t.name(path)] = t.each(path, value, nil, nil, func(block, _, _ map[string]any, under string) any { return t.outputs(block, under) })
	}
	return out
}

// inputs are the attributes a program gives, and the defaults of the schema,
// which Pulumi writes beside them. all says that everything stated is given.
func (t pulumiType) inputs(values, unknown, given map[string]any, under string, all bool) map[string]any {
	out, defaults := map[string]any{}, []any{"__defaults"}[:0]
	for attribute, kind := range t.kinds {
		attribute, inside := strings.CutPrefix(attribute, under)
		path := under + attribute
		if !inside || attribute == "" || strings.ContainsAny(attribute, ".[") || kind == "" || path == "id" || slices.Contains(t.Absent, path) {
			continue
		}
		value, isGiven, computed := values[attribute], given[attribute] != nil || all, slices.Contains(t.Computed, path)
		switch {
		case unknown[attribute] == true:
			if isGiven {
				out[t.name(path)] = laterText
			}
			continue
		case value == nil, computed && !isGiven:
			continue
		case !isGiven:
			if items, isList := value.([]any); isList && len(items) == 0 {
				continue
			}
			defaults = append(defaults, t.name(path))
		}
		out[t.name(path)] = t.each(path, value, unknown[attribute], given[attribute], func(block, unknown, given map[string]any, under string) any {
			return t.inputs(block, unknown, given, under, all || given == nil)
		})
		if out[t.name(path)] == nil {
			delete(out, t.name(path)) // A single block that is not there.
		}
	}
	out["__defaults"] = defaults
	return out
}

// each writes the value of an attribute, and each block of one with do.
func (t pulumiType) each(path string, value, unknown, given any, do func(block, unknown, given map[string]any, under string) any) any {
	inner, items := false, []any(nil)
	for other := range t.kinds {
		inner = inner || strings.HasPrefix(other, path+"[].") || strings.HasPrefix(other, path+".")
	}
	laters, _ := unknown.([]any)
	switch v := value.(type) {
	case map[string]any:
		if inner {
			return do(v, object(unknown), object(given), path+".")
		}
		if marks := object(unknown); len(marks) > 0 {
			both := map[string]any{}
			for key, value := range v {
				both[key] = value
			}
			for key, mark := range marks {
				if mark == true {
					both[key] = laterText
				}
			}
			return both
		}
		return v
	case []any:
		for i, item := range v {
			var later any
			if i < len(laters) {
				later = laters[i]
			}
			block, isBlock := item.(map[string]any)
			switch {
			case later == true:
				items = append(items, laterText)
			case inner && isBlock:
				of := configOf(given, block, i)
				if len(of) == 0 {
					of = nil
				}
				items = append(items, do(block, object(later), of, path+"[]."))
			default:
				items = append(items, item)
			}
		}
	default:
		return value
	}
	if slices.Contains(t.One, path) {
		if len(items) == 0 {
			return nil
		}
		return items[0]
	}
	if items == nil {
		items = []any{}
	}
	return items
}

// nativeTokens are Pulumi's types of a provider that calls the cloud itself, by
// the cloud's names in small letters.
func nativeTokens(t *testing.T, name string) map[string]string {
	t.Helper()
	table, err := pulumi.Read(name)
	if err != nil {
		t.Fatal(err)
	}
	tokens := map[string]string{}
	for token, of := range table.Types {
		tokens[strings.ToLower(of.As)] = token
	}
	return tokens
}

// azureNative are the properties of one side of a change of azapi's as
// azure-native has them.
func azureNative(name string, change map[string]any, side string) map[string]any {
	values, unknown := object(change[side]), map[string]any{}
	if side == "after" {
		unknown = object(change["after_unknown"])
	}
	out, _ := flattened(values["body"], unknown["body"]).(map[string]any)
	if out == nil {
		out = map[string]any{}
	}
	own := name[strings.LastIndex(name, "/")+1:]
	own = strings.TrimSuffix(regexp.MustCompile(`ies$`).ReplaceAllString(own, "ys"), "s") + "Name"
	for attribute, property := range map[string]string{"location": "location", "name": own} {
		switch {
		case unknown[attribute] == true:
			out[property] = laterText
		case values[attribute] != nil:
			out[property] = values[attribute]
		}
	}
	return out
}

// flattened writes the properties of an object of Azure's beside its other
// ones, as Pulumi does.
func flattened(value, unknown any) any {
	if unknown == true {
		return laterText
	}
	switch v := value.(type) {
	case nil:
		if waits, isObject := unknown.(map[string]any); isObject && len(waits) > 0 {
			return flattened(map[string]any{}, waits)
		}
	case map[string]any:
		waits, out := object(unknown), map[string]any{}
		names := map[string]bool{}
		for name := range v {
			names[name] = true
		}
		for name := range waits {
			names[name] = true
		}
		for name := range names {
			inner := flattened(v[name], waits[name])
			if of, isObject := inner.(map[string]any); isObject && name == "properties" {
				for name, value := range of {
					out[name] = value
				}
			} else if inner != nil {
				out[name] = inner
			}
		}
		return out
	case []any:
		laters, _ := unknown.([]any)
		out := make([]any, len(v))
		for i, inner := range v {
			var later any
			if i < len(laters) {
				later = laters[i]
			}
			out[i] = flattened(inner, later)
		}
		return out
	}
	return value
}

// opOf is the operation of a change of Terraform's as Pulumi names it.
func opOf(change map[string]any) string {
	return map[string]string{"[create]": "create", "[delete]": "delete", "[update]": "update", "[no-op]": "same", "[delete create]": "replace", "[create delete]": "replace"}[fmt.Sprint(change["actions"])]
}

// asNative writes properties of CloudFormation with aws-native's names.
func asNative(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := map[string]any{}
		for name, inner := range v {
			out[pulumi.NativeName(name)] = asNative(inner)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, inner := range v {
			out[i] = asNative(inner)
		}
		return out
	case string:
		if v == later {
			return laterText
		}
	}
	return value
}

// noProperty are the attributes a price reads that Pulumi's provider does not
// have, each with the reason.
var noProperty = map[string]string{
	"azurerm_firewall.max_capacity":                   "in_body: only Azure's own form of a firewall states it",
	"azurerm_firewall.min_capacity":                   "in_body: only Azure's own form of a firewall states it",
	"azurerm_postgresql_flexible_server.storage_type": "a storage type of azurerm 5, and Pulumi's azure 6 is made from azurerm 4",
}

// TestEveryAttributeAPriceReadsHasItsPropertyInPulumi holds every attribute a
// mapping reads to a property of the type of Pulumi's that makes the same
// thing. One that starts to read another attribute fails here until the
// table has it, which scripts/infra-pulumi.sh writes, or a reason is given.
func TestEveryAttributeAPriceReadsHasItsPropertyInPulumi(t *testing.T) {
	types := pulumiTypes(t)
	missing := map[string]bool{}
	for _, of := range bridgedPackages {
		table, err := pulumi.Read(of.name)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range table.Missing {
			missing[name] = true
		}
	}
	inJSON := jsonPaths(t)
	unread := maps.Clone(noProperty)
	for _, pattern := range []string{"aws/aws_*.yaml", "azure/azurerm_*.yaml", "google/google_*.yaml"} {
		for as, paths := range attributesRead(t, pattern, "id") {
			of, made := types[as]
			if !made {
				if !missing[as] && !strings.Contains(as, "/") {
					t.Errorf("the tables neither have %s nor say that Pulumi lacks it: run scripts/infra-pulumi.sh", as)
				}
				continue
			}
			for path := range paths {
				path = inBlock.ReplaceAllString(path, "[]")
				if top, _, nested := strings.Cut(path, "[]."); nested && of.kinds[top] == "string" && inJSON[as][path] != "" {
					path = top // Pulumi's provider holds the same text.
				}
				if at := strings.LastIndexAny(path, ".["); at > 0 && of.kinds[path[:at]] == "map" {
					path = path[:at] // One key of a map has the name the program gives it.
				}
				if (of.kinds[path] == "" || slices.Contains(of.Absent, path)) && noProperty[as+"."+path] == "" {
					t.Errorf("a price reads %s of %s, which %s does not have", path, as, of.token)
				}
				delete(unread, as+"."+path)
			}
		}
	}
	for path := range unread {
		t.Errorf("says why Pulumi has no %s, and no price reads it", path)
	}
}

// goldenPreviews are the previews written by hand.
var goldenPreviews = []string{"pulumi-aws-native", "pulumi-first", "pulumi-shop", "pulumi-stacks"}

// TestNoValueOfAPreviewIsPrinted plants a password in every property of the
// golden previews that no price reads, among keys, and in each text Pulumi
// writes beside them: none of it is in the estimate, its rows or its usage
// keys. A stack's secret that a program does not mark as one stands there as it
// is.
func TestNoValueOfAPreviewIsPrinted(t *testing.T) {
	f := newFixture(t)
	const password = "Hunter2-Tr0ub4dor"
	for _, name := range append([]string{"pulumi-written"}, goldenPreviews...) {
		sets, count := changeSets(t, name), 0
		// plant puts the password beside what an object states, and in place of
		// each text a price cannot read as a type, a size or a name.
		var plant func(value any)
		plant = func(value any) {
			switch v := value.(type) {
			case map[string]any:
				for _, inner := range v {
					plant(inner)
				}
				for _, key := range []string{"password", "userData", "description", "x" + password} {
					v[key] = password
					count++
				}
				v["tags"] = map[string]any{password: password, "Name": password}
				v["secrets"] = []any{password, map[string]any{password: password}}
			case []any:
				for _, inner := range v {
					plant(inner)
				}
			}
		}
		for _, set := range sets {
			config := object(set["config"])
			if config == nil {
				config = map[string]any{}
			}
			config["shop:password"] = password
			set["config"] = config
			set["diagnostics"] = []any{map[string]any{"message": password, "prefix": password, "urn": password, "severity": "error"}}
			set["policyViolations"] = []any{map[string]any{"message": password}}
			for _, step := range list(set["steps"]) {
				step["detailedDiff"] = map[string]any{password: map[string]any{"kind": password}}
				step["diffReasons"], step["replaceReasons"] = []any{password}, []any{password}
				for _, side := range []string{"oldState", "newState"} {
					state, stated := step[side].(map[string]any)
					if !stated {
						continue
					}
					plant(state["inputs"])
					plant(state["outputs"])
					state["aliases"], state["initErrors"] = []any{password}, []any{password}
				}
			}
		}
		if count < 20 {
			t.Fatalf("%s: only %d places hold the password", name, count)
		}
		data := fileOfSets(t, sets)
		result := estimateOf(t, f, data, &usage.File{})
		printed := summary(result) + string(rowsOf(t, result, data)) + fmt.Sprintf("%+v", keysOf(t, f, data, nil))
		if n := strings.Index(strings.ToLower(printed), strings.ToLower(password)); n >= 0 {
			t.Errorf("%s: the password is printed: %s", name, printed[max(0, n-200):n+len(password)])
		}
	}
}

// TestEveryReasonOfAPreviewNamesTheUpdate reads the reasons of a preview that
// tells nothing: an apply is a word of Terraform's, and so are its types.
func TestEveryReasonOfAPreviewNamesTheUpdate(t *testing.T) {
	f := newFixture(t)
	for _, name := range goldenPreviews {
		sets := changeSets(t, name)
		for _, set := range sets {
			for _, step := range list(set["steps"]) {
				state := object(step["newState"])
				if step["op"] != "create" || state["custom"] != true || strings.Contains(step["urn"].(string), "pulumi:providers:") {
					continue
				}
				inputs := object(state["inputs"])
				for key := range inputs {
					if key != "__defaults" && key != "recordType" {
						inputs[key] = laterText
					}
				}
			}
		}
		got := summary(estimateOf(t, f, fileOfSets(t, sets), &usage.File{}))
		if strings.Contains(got, "apply") || !strings.Contains(got, "until the update") {
			t.Errorf("%s: a reason names an apply:\n%s", name, got)
		}
		if found := regexp.MustCompile(`(?:aws|google)_[a-z_]+|Microsoft\.[A-Z]\w+/\w+|AWS::\w+`).FindString(got); found != "" {
			t.Errorf("%s: a reason names %s:\n%s", name, found, got)
		}
	}
}

// TestAResourceOfAPreviewIsInTheRegionItStates prices one that names another
// region than its provider's, as the aws provider takes since its version 6.
func TestAResourceOfAPreviewIsInTheRegionItStates(t *testing.T) {
	f := newFixture(t)
	sets := changeSets(t, "pulumi-first")
	for _, step := range list(sets[0]["steps"]) {
		if inputs := object(object(step["newState"])["inputs"]); inputs["instanceType"] != nil {
			inputs["region"] = "eu-west-1"
		}
	}
	if got := summary(estimateOf(t, f, fileOfSets(t, sets), &usage.File{})); !strings.Contains(got, "holds no ondemand prices of aws AmazonEC2 in eu-west-1") {
		t.Errorf("the instance is not in the region it states:\n%s", got)
	}
}

// TestTheGuideCountsTheTypesOfPulumi holds the counts of the guide to the
// tables: never more than there are, and not far below.
func TestTheGuideCountsTheTypesOfPulumi(t *testing.T) {
	text, err := os.ReadFile("../../../docs/infrastructure.md")
	if err != nil {
		t.Fatal(err)
	}
	set, err := shipped()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"aws", "azure", "gcp", "azure-native", "aws-native"} {
		table, err := pulumi.Read(name)
		if err != nil {
			t.Fatal(err)
		}
		priced, free := 0, 0
		for token := range table.Types {
			_, makes := plan.WrittenType(pulumi.Short(token))
			either := func(has func(provider, as string) bool) bool {
				return slices.ContainsFunc(makes, func(as string) bool {
					return slices.ContainsFunc([]string{"hashicorp/aws", azurerm, "hashicorp/google"}, func(provider string) bool { return has(provider, as) })
				})
			}
			switch {
			case either(func(provider, as string) bool { _, ok := set.Lookup(provider, as); return ok }):
				priced++
			case either(func(provider, as string) bool { _, ok := set.Free(provider, as); return ok }):
				free++
			}
		}
		row := regexp.MustCompile("(?m)^\\| `" + name + "` \\| ([0-9]+)\\.[0-9.]+ \\| more than ([0-9]+) \\| more than ([0-9]+) \\|$").FindStringSubmatch(string(text))
		if row == nil {
			t.Errorf("the guide has no row of %s, %d types with a price and %d free", name, priced, free)
			continue
		}
		version, _, _ := strings.Cut(table.Version, ".")
		if row[1] != version {
			t.Errorf("the guide names version %s of %s, and the table is of %s", row[1], name, table.Version)
		}
		for n, count := range []int{priced, free} {
			var least int
			if _, err := fmt.Sscan(row[n+2], &least); err != nil || count <= least || count > least+50 {
				t.Errorf("%s: the table has %d, and the guide says more than %s", name, count, row[n+2])
			}
		}
	}
}
