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
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

func stackTypes(t *testing.T) map[string]azapiType {
	t.Helper()
	text, err := fs.ReadFile(mappings.Files, plan.CloudFormationTypes)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Types map[string]azapiType `yaml:"types"`
	}
	if err := yaml.Unmarshal(text, &file); err != nil {
		t.Fatal(err)
	}
	return file.Types
}

// stackProperties are, by the type and the path, the properties the table
// reads and their kinds, as AWS's public schemas state them.
func stackProperties(t *testing.T) map[string]map[string]string {
	t.Helper()
	data, err := os.ReadFile("testdata/cloudformation-properties.json")
	if err != nil {
		t.Fatal(err)
	}
	var kinds map[string]map[string]string
	if err := json.Unmarshal(data, &kinds); err != nil {
		t.Fatal(err)
	}
	return kinds
}

// inBlock is the place of an instance in its block, as [0] or [each].
var inBlock = regexp.MustCompile(`\[[^\]]*\]`)

// TestEveryAttributeAPriceReadsHasItsPropertyInCloudFormation is the same for
// the aws provider and the properties of CloudFormation.
func TestEveryAttributeAPriceReadsHasItsPropertyInCloudFormation(t *testing.T) {
	set, err := shipped()
	if err != nil {
		t.Fatal(err)
	}
	reads := attributesRead(t, "aws/aws_*.yaml", "id", "region", "name", "tags")
	var hold func(name string, of azapiType)
	hold = func(name string, of azapiType) {
		unread := maps.Clone(of.Ignores)
		for _, as := range of.makes() {
			_, priced := set.Lookup("hashicorp/aws", as)
			if _, free := set.Free("hashicorp/aws", as); !priced && !free {
				t.Errorf("%s is %s, which nothing prices or lists as free", name, as)
			}
			for path := range reads[as] {
				top, _, _ := strings.Cut(path, "[")
				plain := inBlock.ReplaceAllString(path, "")
				if !placed(of.Settings, path) && cmp.Or(of.Ignores[plain], of.Ignores[top]) == "" {
					t.Errorf("%s: a price reads %s of %s: give its property, or the reason there is none", name, path, as)
				}
				delete(unread, plain)
				delete(unread, top)
			}
		}
		for property, own := range of.Also {
			hold(name+"."+property, own)
		}
		for path := range unread {
			t.Errorf("%s: says why %s has no property, and no price reads it", name, path)
		}
	}
	for name, of := range stackTypes(t) {
		hold(name, of)
	}
}

// noTwin are the resources of the golden plans whose price another resource
// decides that CloudFormation has no type or no property for.
var noTwin = map[string]string{
	"aws-other-prices: aws_dynamodb_table.orders":                                   "its replica is an aws_dynamodb_table_replica",
	"aws-other-prices: aws_fms_policy.web":                                          "CloudFormation has no type for the subscription to Shield Advanced that includes its fee",
	"cloud-wan-typical: aws_networkmanager_site_to_site_vpn_attachment.office":      "its connection is in another Region, which only the provider of the connection states",
	"image-volumes: aws_instance.untold":                                            "CloudFormation states the root volume in the same list, and tells the two by the name that the plan does not tell",
	"firewalls-typical: aws_wafv2_rule_group.ours":                                  "a rule outside the ACL uses it, as aws_wafv2_web_acl_rule_group_association",
	"instance-templates-running: aws_instance.batch_default":                        "CloudFormation takes no $Default as a version",
	"instance-templates-running: aws_instance.default":                              "CloudFormation takes no $Default as a version",
	"instance-templates-running: aws_instance.running":                              "its volumes are in the state, which a change set does not hold",
	"instance-templates-running: aws_instance.third":                                "a change set does not tell that version 3 is the newest",
	`eks-by-module: module.cluster.module.nodes["batch"].aws_eks_node_group.this`:   "its settings are variables of a module left at null, which a change set does not have",
	`eks-by-module: module.cluster.module.nodes["web"].aws_eks_node_group.this`:     "its settings are variables of a module left at null, which a change set does not have",
	`eks-by-module: module.cluster.module.nodes["windows"].aws_eks_node_group.this`: "its settings are variables of a module left at null, which a change set does not have",
	"eks-by-module: module.others.aws_ecs_service.this":                             "its launch type is a variable of a module left at null, which a change set does not have",
	"eks-by-module: module.others.aws_vpn_connection.this":                          "its acceleration is a variable of a module left at null, which a change set does not have",
	`az-vm-os-disks: module.machines.azurerm_linux_virtual_machine.this["web"]`:     "its disk is a variable of a module left at null, which a body does not have",
	"modules-typical: aws_vpc_endpoint.every_zone":                                  "its subnets come through a module's output, which a change set does not have",
	"modules-typical: aws_vpc_endpoint.one_zone":                                    "its subnet comes through a module's output, which a change set does not have",
	"modules-typical: module.shop.aws_autoscaling_group.this":                       "it names its template through a local value of a module, which a change set does not have",
	"modules-typical: module.shop.aws_cloudwatch_log_group.this":                    "its class is a variable of a module left at null, which a change set does not have",
	"modules-typical: module.shop.aws_lambda_function.this":                         "its architecture is a variable of a module left at null, which a change set does not have",
	"instance-templates-running: aws_instance.typed":                                "CloudFormation takes no $Default as a version",
	"lambda-typical: aws_lambda_provisioned_concurrency_config.live":                "it is of an alias, which states it itself in CloudFormation",
	"neptune-typical: aws_neptune_cluster_instance.busy":                            "its cluster states its storage",
	"neptune-typical: aws_neptune_cluster_instance.elastic":                         "its cluster states its storage",
	"replica-typical: aws_dynamodb_table.archive":                                   "its replica is an aws_dynamodb_table_replica",
	"replica-typical: aws_dynamodb_table.orders":                                    "its replica is an aws_dynamodb_table_replica",
	"replica-typical: aws_dynamodb_table.sessions":                                  "its replica is an aws_dynamodb_table_replica",
}

// TestAChangeSetCostsWhatTheSamePlanDoes writes the resources of every golden
// plan of AWS again as the change set of a stack, and holds each part of each
// to the price it has in the plan.
func TestAChangeSetCostsWhatTheSamePlanDoes(t *testing.T) {
	f := newFixture(t)
	w := stackWriter{types: stackTypes(t), properties: stackProperties(t)}
	var mu sync.Mutex
	compared := map[string]int{}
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
		text, renamed, ignores := w.write(t, p, data)
		if len(renamed) == 0 {
			return
		}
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
				t.Errorf("%s: %s is not in the change set as %s", dir, address, to)
				continue
			}
			mu.Lock()
			compared[before.Type]++
			mu.Unlock()
			if ignores[address] || noTwin[filepath.Base(dir)+": "+address] != "" {
				continue
			}
			if a, b := costsOf(before), costsOf(after); a != b || (before.Free != "") != (after.Free != "") {
				t.Errorf("%s: %s as a plan:\n%s%s%v\nas a change set:\n%s%s%v", dir, address, a, before.Unsupported, before.LeftOut, b, after.Unsupported, after.LeftOut)
			}
		}
	})
	if raceSlowdown != 1 {
		return // Some goldens are left out, so not every type is compared.
	}
	set, err := shipped()
	if err != nil {
		t.Fatal(err)
	}
	for name, of := range w.types {
		for _, as := range of.makes() {
			if _, priced := set.Lookup("hashicorp/aws", as); priced && compared[as] == 0 {
				t.Errorf("no golden plan holds a %s to compare %s with", as, name)
			}
		}
	}
}

// usageInStacks writes a usage file for the addresses of the change set.
func usageInStacks(t *testing.T, p *plan.Plan, stated []byte, renamed map[string]string) []byte {
	t.Helper()
	var file struct {
		Version   int                       `yaml:"version"`
		Resources map[string]map[string]any `yaml:"resources"`
	}
	if err := yaml.Unmarshal(stated, &file); err != nil {
		t.Fatal(err)
	}
	u, err := usage.Parse(stated)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, r := range p.Resources {
		to, ok := renamed[r.Address]
		if !ok {
			continue
		}
		for _, values := range file.Resources {
			for key := range values {
				value, ok := u.Lookup(UsageOf(r), key)
				if !ok {
					continue
				}
				if out[to] == nil {
					out[to] = map[string]any{}
				}
				out[to][key] = file.Resources[value.From][key]
			}
		}
	}
	file.Version, file.Resources = 1, out
	text, err := yaml.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Replace(text, []byte("resources: {}\n"), nil, 1)
}

// stackWriter writes a plan as change sets.
type stackWriter struct {
	types      map[string]azapiType
	properties map[string]map[string]string
}

// later is what a change set writes for a value only the deployment tells.
const later = "{{changeSet:KNOWN_AFTER_APPLY}}"

// madeStack is a stack as it is written: its Region, its changes and its template.
type madeStack struct {
	name, region string
	changes      []any
	resources    map[string]any
}

// writtenResource is a resource of a plan in a stack.
type writtenResource struct {
	r             plan.Resource
	change, given map[string]any
	stack         *madeStack
	name, logical string
	of            azapiType
	// also is the property of the resource this one is a part of.
	also string
	// before, after and template are the properties of each side, and those
	// of the template.
	before, after, template map[string]any
}

// write answers the change sets of a plan, one for each Region, each with its
// template, the new address of each resource, and which of them state what
// CloudFormation has no property for.
func (w stackWriter) write(t *testing.T, p *plan.Plan, data []byte) (text []byte, renamed map[string]string, ignores map[string]bool) {
	t.Helper()
	order, renamed, ignores := w.place(t, p, data)
	stacks := map[string]*madeStack{}
	for _, made := range order {
		stacks[made.stack.region] = made.stack
		if made.also == "" {
			made.stack.add(t, made)
		}
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	for _, region := range slices.Sorted(maps.Keys(stacks)) {
		stack := stacks[region]
		if len(stack.changes) == 0 {
			continue
		}
		for _, value := range []any{
			map[string]any{
				"ChangeSetId": "arn:aws:cloudformation:" + region + ":111122223333:changeSet/x/" + region, "ChangeSetName": "x",
				"StackId":   "arn:aws:cloudformation:" + region + ":111122223333:stack/" + stack.name + "/1",
				"StackName": stack.name, "Status": "CREATE_COMPLETE", "CreationTime": "2026-12-01T00:00:00+00:00", "Changes": stack.changes,
			},
			map[string]any{"TemplateBody": map[string]any{"Resources": stack.resources}},
		} {
			if err := encoder.Encode(value); err != nil {
				t.Fatal(err)
			}
		}
	}
	return out.Bytes(), renamed, ignores
}

// place puts the resources of a plan in stacks, one for each Region, with their
// properties, and answers the new address of each, and which of them state
// what CloudFormation has no property for.
func (w stackWriter) place(t *testing.T, p *plan.Plan, data []byte) (order []*writtenResource, renamed map[string]string, ignores map[string]bool) {
	t.Helper()
	var doc map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&doc); err != nil {
		t.Fatal(err)
	}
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
	byAddress := map[string]plan.Resource{}
	for _, r := range p.Resources {
		byAddress[r.Address] = r
	}
	stacks := map[string]*madeStack{}
	all := map[string]*writtenResource{}
	renamed, ignores = map[string]string{}, map[string]bool{}
	for _, change := range list(doc["resource_changes"]) {
		address := change["address"].(string)
		r, managed := byAddress[address]
		if !managed || r.Provider != "hashicorp/aws" {
			continue
		}
		region, err := p.Region(r)
		if err != nil {
			continue
		}
		if stacks[region] == nil {
			stacks[region] = &madeStack{name: "golden-" + region, region: region, resources: map[string]any{}}
		}
		given := object(configs[keyless(address)]["expressions"])
		name, also, of := w.typeOf(r.Type, given, object(object(change["change"])["after"]))
		if name == "" {
			continue
		}
		made := &writtenResource{
			r: r, change: object(change["change"]), given: given, stack: stacks[region],
			name: name, also: also, of: of, logical: logicalOf(address),
			before: map[string]any{}, after: map[string]any{}, template: map[string]any{},
		}
		made.openJSON(t)
		all[address] = made
		order = append(order, made)
	}
	names := namer{all: all, inputs: inputs}
	for _, made := range order {
		target := made
		if made.also != "" {
			owner := ""
			for attribute, setting := range made.of.Settings {
				if found := names.of(made, refsIn(made.given[attribute])); setting.Parent && len(found) == 1 {
					owner = found[0]
				}
			}
			if target = all[owner]; target == nil || target.stack != made.stack || !slices.Equal(made.r.Actions, target.r.Actions) {
				continue
			}
		}
		for attribute := range made.of.Ignores {
			// A default alone is no attribute the configuration gives.
			ignores[made.r.Address] = ignores[made.r.Address] || gives(made.given, strings.Split(attribute, "."))
		}
		ignores[made.r.Address] = ignores[made.r.Address] || made.of.others(object(made.change["after"])) > 0
		if made.also != "" && w.properties[made.name][made.also] != "list" && target.template[made.also] != nil {
			continue // Another of the plan stands there.
		}
		path := w.compose(names, made, target)
		renamed[made.r.Address] = target.stack.name + "/" + target.logical + path
	}
	return order, renamed, ignores
}

// jsonPaths are, by type, the paths inside the texts of the aws provider that
// hold JSON.
func jsonPaths(t *testing.T) map[string]map[string]string {
	t.Helper()
	text, err := fs.ReadFile(mappings.Files, "aws/"+plan.JSONTexts)
	if err != nil {
		t.Fatal(err)
	}
	inside, err := plan.JSONPaths(text)
	if err != nil {
		t.Fatal(err)
	}
	return inside
}

// openJSON states a text that holds JSON as the plan reads it, for AWS's own
// types take its parts as properties.
func (w *writtenResource) openJSON(t *testing.T) {
	t.Helper()
	for path := range jsonPaths(t)[w.r.Type] {
		for name, side := range map[string]plan.Object{"before": w.r.Before, "after": w.r.After} {
			value, err := side.Get(path)
			values := object(w.change[name])
			if _, isText := values[path].(string); err != nil || !isText || value.State != plan.Known {
				continue
			}
			values[path] = value.Raw
			w.given = maps.Clone(w.given)
			delete(w.given, path)
		}
	}
}

// logicalOf writes an address with the letters a logical id takes.
func logicalOf(address string) string {
	return regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllStringFunc(strings.TrimPrefix(address, "aws_"), func(c string) string {
		return map[string]string{"_": "", ".": "X", "[": "N", "]": "", `"`: "", "-": "D"}[c]
	})
}

// gives says a configuration states an attribute of a block, or one of its own.
func gives(given map[string]any, path []string) bool {
	if len(path) == 1 {
		return given[path[0]] != nil
	}
	blocks, _ := given[path[0]].([]any)
	return slices.ContainsFunc(blocks, func(block any) bool { return gives(object(block), path[1:]) })
}

// add puts a resource among the changes of the stack and in its template.
func (s *madeStack) add(t *testing.T, made *writtenResource) {
	t.Helper()
	context := func(properties map[string]any) string {
		text, err := json.Marshal(map[string]any{"Properties": texts(properties)})
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	change := map[string]any{"LogicalResourceId": made.logical, "ResourceType": made.name, "Replacement": "False"}
	switch {
	case made.r.Creates():
		change["Action"], change["AfterContext"] = "Add", context(made.after)
		delete(change, "Replacement")
	case made.r.Deletes():
		change["Action"], change["PolicyAction"], change["BeforeContext"] = "Remove", "Delete", context(made.before)
	default:
		change["Action"], change["BeforeContext"], change["AfterContext"] = "Modify", context(made.before), context(made.after)
	}
	if id, ok := object(made.change["before"])["id"].(string); ok {
		change["PhysicalResourceId"] = id
	}
	s.changes = append(s.changes, map[string]any{"Type": "Resource", "ResourceChange": change})
	s.resources[made.logical] = map[string]any{"Type": made.name, "Properties": made.template}
}

// texts writes every number and every yes and no as a text, as a change set
// does.
func texts(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := map[string]any{}
		for key, inner := range v {
			out[key] = texts(inner)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, inner := range v {
			out[i] = texts(inner)
		}
		return out
	case nil, string:
		return v
	}
	return fmt.Sprint(value)
}

// others counts the attributes for which the type alone tells a value, and
// that have another one.
func (t azapiType) others(values map[string]any) (n int) {
	for attribute, setting := range t.Settings {
		alone := setting.From == "" && !setting.Parent && setting.Which == nil
		if value := values[attribute]; alone && value != nil && fmt.Sprint(value) != fmt.Sprint(setting.Default) {
			n++
		}
	}
	return n
}

// typeOf answers the CloudFormation type that makes a type of Terraform with
// what the configuration gives, and the property that does when it is a part
// of another. Of several it is the one that leaves out the least.
func (w stackWriter) typeOf(as string, given, values map[string]any) (name, also string, of azapiType) {
	if as == "aws_alb" {
		as = "aws_lb" // Its older name.
	}
	least := -1
	for _, candidate := range slices.Sorted(maps.Keys(w.types)) {
		t := w.types[candidate]
		if slices.Contains(t.makes(), as) {
			left := 0
			for attribute := range t.Ignores {
				if given[attribute] != nil {
					left++
				}
			}
			left += t.others(values)
			if least < 0 || left < least || also != "" {
				name, also, of, least = candidate, "", t, left
			}
		}
		for _, property := range slices.Sorted(maps.Keys(t.Also)) {
			if part := t.Also[property]; part.As == as && least < 0 {
				name, also, of, least = candidate, property, part, 0
			}
		}
	}
	return name, also, of
}

// compose writes the properties of a resource into those of target, which is
// itself or the resource it is a part of, and answers its place in it.
func (w stackWriter) compose(names namer, made, target *writtenResource) (path string) {
	at := made.also
	kind := w.properties[made.name][at]
	for _, side := range []struct {
		name string
		into map[string]any
	}{{"before", target.before}, {"after", target.after}} {
		values := object(made.change[side.name])
		if made.change[side.name] == nil {
			continue
		}
		unknown := map[string]any{}
		if side.name == "after" {
			unknown = object(made.change["after_unknown"])
		}
		template := map[string]any{}
		properties := map[string]any{}
		c := composer{w: w, names: names, made: made}
		c.settings(made.of.Settings, at, values, unknown, made.given, properties, template)
		made.of.choose(made.r.Type, properties)
		if here := made.of.Here; here != "" {
			for _, side := range []map[string]any{properties, template} {
				own := object(side["Here"])
				if side["Here"] == nil {
					own = map[string]any{}
				}
				own["Region"] = made.stack.region
				delete(side, "Here")
				others, _ := side[here].([]any)
				side[here] = append([]any{own}, others...)
			}
		}
		switch {
		case at == "":
			maps.Copy(side.into, properties)
			maps.Copy(target.template, template)
		case kind == "list":
			before, _ := side.into[at].([]any)
			inTemplate, _ := target.template[at].([]any)
			path = fmt.Sprintf(".%s[%d]", at, len(before))
			side.into[at] = append(before, properties)
			target.template[at] = append(inTemplate, template)
		default:
			path = "." + at
			side.into[at], target.template[at] = properties, template
		}
	}
	return path
}

// composer writes the settings of one side of a resource.
type composer struct {
	w     stackWriter
	names namer
	made  *writtenResource
}

// settings states the attributes of a resource, or of an instance of a block,
// in the properties of an object, which is at the path under in the schema.
func (c composer) settings(settings map[string]azapiSetting, under string, values, unknown, given, properties, template map[string]any) {
	for _, attribute := range slices.Sorted(maps.Keys(settings)) {
		setting := settings[attribute]
		if setting.Parent || setting.From == "" {
			continue
		}
		if top, inner, nested := strings.Cut(attribute, "[0]."); nested {
			// A setting of the only instance of a block.
			block, laters := list(values[top]), list(unknown[top])
			if len(block) > 0 {
				waits := map[string]any{}
				if len(laters) > 0 {
					waits = laters[0]
				}
				c.settings(map[string]azapiSetting{inner: setting}, under, block[0], waits, object(itemAt(given[top], 0)), properties, template)
			}
			continue
		}
		at := strings.TrimPrefix(under+"."+setting.From, ".")
		refs := c.names.template(c.made, given[attribute])
		if of := member(refs, "Ref"); attribute == "version" && of != nil {
			refs = map[string]any{"Fn::GetAtt": []any{of, "LatestVersionNumber"}}
		}
		switch {
		case unknown[attribute] == true:
			if given[attribute] != nil {
				put(properties, setting.From, later)
				put(template, setting.From, refs)
			}
		case setting.Items != nil:
			c.block(setting, at, list(values[attribute]), list(unknown[attribute]), given[attribute], properties, template)
		case values[attribute] == nil && setting.New != nil:
			// Terraform's provider takes another number than AWS.
			put(properties, setting.From, "0")
		case values[attribute] == nil || values[attribute] == "":
		case given[attribute] == nil && c.made.r.Creates():
			// The provider fills it in, and a change set leaves it out.
		default:
			value := values[attribute]
			for word, meant := range setting.Means {
				if meant == fmt.Sprint(value) {
					value = word
				}
			}
			if laters, isList := unknown[attribute].([]any); isList {
				items, _ := value.([]any)
				items = slices.Clone(items)
				for i := range items {
					if i < len(laters) && laters[i] == true {
						items[i] = later
					}
				}
				value = items
			}
			put(properties, setting.From, value)
			put(template, setting.From, refs)
		}
	}
}

// block states the instances of a block.
func (c composer) block(setting azapiSetting, at string, blocks, laters []map[string]any, given any, properties, template map[string]any) {
	schema := strings.ReplaceAll(strings.ReplaceAll(at, "[0]", "[]"), "Here.", "Replicas[].")
	isList := c.w.properties[c.made.name][schema] == "list"
	if isList {
		schema += "[]"
	}
	for i, block := range blocks {
		item, itemTemplate, unknown := map[string]any{}, map[string]any{}, map[string]any{}
		if i < len(laters) {
			unknown = laters[i]
		}
		of := maps.Clone(configOf(given, block, i))
		for name, value := range block {
			// A block's own attributes are the configuration's.
			if of[name] == nil && value != nil {
				of[name] = value
			}
		}
		c.settings(setting.Items, schema, block, unknown, of, item, itemTemplate)
		for property, says := range setting.Where {
			switch says := says.(type) {
			case string:
				if item[property] == nil {
					item[property] = map[string]any{}
				}
			case []any:
				item[property] = says[0]
			case map[string]any:
				if not, _ := says["not"].([]any); item[property] == nil || slices.Contains(not, item[property]) {
					item[property] = "another"
				}
			}
		}
		if !isList {
			put(properties, setting.From, item)
			put(template, setting.From, itemTemplate)
			return
		}
		for _, side := range []struct{ into, item map[string]any }{{properties, item}, {template, itemTemplate}} {
			before, _ := stated(side.into, setting.From).([]any)
			put(side.into, setting.From, append(before, side.item))
		}
	}
}

// configOf answers the block of a configuration that a block of the plan is
// from: the one at its place, or, as the plan sorts the blocks of a set, the
// one that states the most of its values.
func configOf(given any, block map[string]any, place int) map[string]any {
	blocks, _ := given.([]any)
	best, most := map[string]any{}, -1
	for i, of := range blocks {
		same := 0
		for name, expression := range object(of) {
			if constant, isConstant := object(expression)["constant_value"]; isConstant && reflect.DeepEqual(constant, block[name]) {
				same += 2
			}
		}
		if i == place {
			same++
		}
		if same > most {
			best, most = object(of), same
		}
	}
	return best
}

// put sets the property at path, a step of which may be the first of a list.
func put(properties map[string]any, path string, value any) {
	names := strings.Split(path, ".")
	for i, name := range names {
		name, isFirst := strings.CutSuffix(name, "[0]")
		last := i == len(names)-1
		if isFirst {
			items, _ := properties[name].([]any)
			if len(items) == 0 {
				items = []any{map[string]any{}}
			}
			if last {
				items[0] = value
			}
			properties[name] = items
			properties = object(items[0])
			continue
		}
		if last {
			properties[name] = value
			return
		}
		if _, ok := properties[name].(map[string]any); !ok {
			properties[name] = map[string]any{}
		}
		properties = object(properties[name])
	}
}

// keyless is an address without the keys of its instances.
func keyless(address string) string {
	return regexp.MustCompile(`\[(?:[0-9]+|"(?:[^"\\]|\\.)*")\]`).ReplaceAllString(address, "")
}

// namer answers which resources of a plan a reference of its configuration
// names.
type namer struct {
	all    map[string]*writtenResource
	inputs map[string]map[string]any
}

// template writes what an expression refers to as a template does: a function
// that holds the reference to each.
func (n namer) template(from *writtenResource, expression any) any {
	var refs []any
	for _, address := range n.of(from, refsIn(expression)) {
		if to := n.all[address]; to.stack == from.stack && to.also == "" {
			refs = append(refs, map[string]any{"Ref": to.logical})
		}
	}
	switch len(refs) {
	case 0:
		return "written out"
	case 1:
		return refs[0]
	}
	return map[string]any{"Fn::Join": []any{",", refs}}
}

// of answers the addresses of the resources that references of a resource
// name, through the inputs of its modules.
func (n namer) of(from *writtenResource, refs []any) []string {
	module := from.r.Address[:strings.LastIndex(from.r.Address, cmp.Or(from.r.WrittenAs(), from.r.Type)+".")]
	return n.inModule(module, from.r.Address, refs)
}

var resourceRef = regexp.MustCompile(`^((?:aws|azurerm|google)_[a-z0-9_]+\.[A-Za-z0-9_-]+)(\[(?:[0-9]+|"[^"]*")\])?`)

func (n namer) inModule(module, address string, refs []any) []string {
	key := regexp.MustCompile(`\[[^\]]*\]$`).FindString(address)
	picks := slices.ContainsFunc(refs, func(ref any) bool { return ref == "each.key" || ref == "count.index" || ref == "each.value" })
	found := map[string]bool{}
	for _, ref := range refs {
		text := ref.(string)
		if name, isVar := strings.CutPrefix(text, "var."); isVar && module != "" {
			name, _, _ = strings.Cut(name, ".")
			outer := module[:strings.LastIndex(strings.TrimSuffix(module, "."), "module.")]
			for _, address := range n.inModule(outer, strings.TrimSuffix(module, "."), refsIn(n.inputs[keyless(module)][name])) {
				found[address] = true
			}
			continue
		}
		match := resourceRef.FindStringSubmatch(text)
		if match == nil || match[2] == "" && slices.ContainsFunc(refs, func(other any) bool { return strings.HasPrefix(other.(string), match[1]+"[") }) {
			// Terraform lists the whole beside the instance a reference picks.
			continue
		}
		var named []string
		for _, other := range slices.Sorted(maps.Keys(n.all)) {
			rest, inside := strings.CutPrefix(other, module+match[1])
			if inside && (rest == "" || rest[0] == '[') && (match[2] == "" || rest == match[2]) {
				named = append(named, other)
			}
		}
		if picks && len(named) > 1 {
			named = slices.DeleteFunc(named, func(other string) bool { return !strings.HasSuffix(other, key) })
		}
		for _, other := range named {
			found[other] = true
		}
	}
	return slices.Sorted(maps.Keys(found))
}

// changeSets are the values a golden file of change sets holds: what each
// command of AWS answers, one after another.
func changeSets(t *testing.T, name string) []map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata/plans", name, "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	var sets []map[string]any
	for decoder.More() {
		var set map[string]any
		if err := decoder.Decode(&set); err != nil {
			t.Fatal(err)
		}
		sets = append(sets, set)
	}
	return sets
}

func fileOfSets(t *testing.T, sets []map[string]any) []byte {
	t.Helper()
	var out bytes.Buffer
	for _, set := range sets {
		if err := json.NewEncoder(&out).Encode(set); err != nil {
			t.Fatal(err)
		}
	}
	return out.Bytes()
}

// unlisted answers the properties without the places in their lists.
func unlisted(properties map[string]string) map[string]string {
	out := map[string]string{}
	for path, kind := range properties {
		out[inBlock.ReplaceAllString(path, "")] = kind
	}
	return out
}

// planted answers the value with text in place of each text in it that the
// table does not read, and counts them. path is where it is in the properties,
// without the places in its lists.
func planted(value any, path, text string, read map[string]string, count *int) any {
	switch v := value.(type) {
	case map[string]any:
		out := map[string]any{text: text}
		*count++
		for key, inner := range v {
			out[key] = planted(inner, strings.TrimPrefix(path+"."+key, "."), text, read, count)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for n, inner := range v {
			out[n] = planted(inner, path, text, read, count)
		}
		return out
	case string:
		if read[path] == "" {
			*count++
			return text
		}
	}
	return value
}

// TestNoValueOfAChangeSetIsPrinted plants a password in every property of the
// golden change sets that no price reads, among keys, and in each text that
// AWS writes beside them: none of it is in the estimate, its rows or its usage
// keys, and neither is the account.
func TestNoValueOfAChangeSetIsPrinted(t *testing.T) {
	f := newFixture(t)
	const password = "Hunter2-Tr0ub4dor"
	properties := stackProperties(t)
	for _, name := range []string{"cfn-shop", "cfn-changes", "cfn-defaults"} {
		sets, count := changeSets(t, name), 0
		for _, set := range sets {
			if set["Changes"] == nil {
				set["Metadata"], set["StagesAvailable"] = password, []string{password}
				continue
			}
			set["Description"], set["ChangeSetName"] = password, password
			if set["StatusReason"] == nil {
				set["StatusReason"] = password
			}
			set["Parameters"] = []any{map[string]any{"ParameterKey": "Password", "ParameterValue": password}}
			set["Tags"] = []any{map[string]any{"Key": password, "Value": password}}
			for _, item := range set["Changes"].([]any) {
				change := item.(map[string]any)["ResourceChange"].(map[string]any)
				change["Details"] = []any{map[string]any{"Target": map[string]any{"BeforeValue": password, "AfterValue": password, "Path": "/Properties/" + password}, "CausingEntity": password}}
				change["ModuleInfo"] = map[string]any{"LogicalIdHierarchy": password}
				read := unlisted(properties[change["ResourceType"].(string)])
				for _, side := range []string{"BeforeContext", "AfterContext"} {
					text, ok := change[side].(string)
					if !ok {
						continue
					}
					var stated map[string]any
					if err := json.Unmarshal([]byte(text), &stated); err != nil {
						t.Fatal(err)
					}
					stated["Properties"] = planted(stated["Properties"], "", password, read, &count)
					stated["Metadata"] = map[string]any{"Password": password}
					again, err := json.Marshal(stated)
					if err != nil {
						t.Fatal(err)
					}
					change[side] = string(again)
				}
			}
		}
		if count < 15 {
			t.Fatalf("%s: only %d places hold the password", name, count)
		}
		data := fileOfSets(t, sets)
		result := estimateOf(t, f, data, &usage.File{})
		printed := summary(result) + string(rowsOf(t, result, data)) + fmt.Sprintf("%+v", keysOf(t, f, data, nil))
		if n := strings.Index(strings.ToLower(printed), strings.ToLower(password)); n >= 0 {
			t.Errorf("%s: the password is printed: %s", name, printed[max(0, n-200):n+len(password)])
		}
		if strings.Contains(printed, "123456789012") {
			t.Errorf("%s: the estimate names the account", name)
		}
	}
}

// waits has the resource a change set creates state no property that is known
// before the deployment, and answers false for another.
func waits(t *testing.T, change map[string]any) bool {
	t.Helper()
	of := change["ResourceChange"].(map[string]any)
	text, ok := of["AfterContext"].(string)
	if !ok || of["Action"] != "Add" {
		return false
	}
	var stated map[string]any
	if err := json.Unmarshal([]byte(text), &stated); err != nil {
		t.Fatal(err)
	}
	properties := stated["Properties"].(map[string]any)
	for key := range properties {
		properties[key] = later
	}
	again, err := json.Marshal(stated)
	if err != nil {
		t.Fatal(err)
	}
	of["AfterContext"] = string(again)
	return true
}

// TestEveryReasonOfAChangeSetNamesTheDeployment reads the reasons of a change
// set that tells nothing: an apply is a word of Terraform's.
func TestEveryReasonOfAChangeSetNamesTheDeployment(t *testing.T) {
	f := newFixture(t)
	doc := readDocument(t, "testdata/plans/cfn-shop")
	changes := doc.changes()
	for _, change := range changes {
		waits(t, change)
	}
	if got := summary(estimateOf(t, f, doc.with(changes), &usage.File{})); strings.Contains(got, "apply") || !strings.Contains(got, "until the deployment") {
		t.Errorf("a reason names an apply:\n%s", got)
	}
}

// TestEveryPropertyOfTheTableIsAWSs holds each property that the table reads
// to those of AWS's public schemas, of which testdata has the ones it reads.
func TestEveryPropertyOfTheTableIsAWSs(t *testing.T) {
	properties := map[string]map[string]string{}
	for name, paths := range stackProperties(t) {
		properties[name] = unlisted(paths)
	}
	for name, of := range stackTypes(t) {
		var hold func(under string, settings map[string]azapiSetting)
		has := func(path string) {
			path = strings.TrimPrefix(inBlock.ReplaceAllString(path, ""), ".")
			if _, ok := properties[name][path]; !ok && !strings.HasPrefix(path, "Here.") && !strings.HasPrefix(path, "PolicyDocument.") && !strings.HasPrefix(path, "RouteSettings.") {
				t.Errorf("%s has no property %s in AWS's schema", name, path)
			}
		}
		hold = func(under string, settings map[string]azapiSetting) {
			for _, setting := range settings {
				if setting.From == "" {
					continue
				}
				has(under + "." + setting.From)
				hold(under+"."+setting.From, setting.Items)
			}
		}
		hold("", of.Settings)
		for property, own := range of.Also {
			has(property)
			hold(property, own.Settings)
		}
	}
}

// TestTheGuideCountsTheTypesOfCloudFormation holds the two counts of the guide
// to the table: never more than there are, and not far below.
func TestTheGuideCountsTheTypesOfCloudFormation(t *testing.T) {
	text, err := os.ReadFile("../../../docs/infrastructure.md")
	if err != nil {
		t.Fatal(err)
	}
	set, err := shipped()
	if err != nil {
		t.Fatal(err)
	}
	priced, others := 0, 0
	for _, of := range stackTypes(t) {
		if slices.ContainsFunc(of.makes(), func(as string) bool { _, ok := set.Lookup("hashicorp/aws", as); return ok }) {
			priced++
		} else {
			others++
		}
	}
	for want, count := range map[string]int{"prices more than 200 types of CloudFormation": priced, "knows more than 460 others that have no charge of their own": others} {
		var least int
		_, _ = fmt.Sscan(regexp.MustCompile("[0-9]+").FindString(want), &least)
		if !strings.Contains(string(text), want) || count <= least || count > least+50 {
			t.Errorf("the table has %d, and the guide should say %q", count, want)
		}
	}
}

// TestAStackStatesWhatIsInsideABlock reads the least number of tasks inside an
// Express service's scaling, and the log inside an event API's settings.
func TestAStackStatesWhatIsInsideABlock(t *testing.T) {
	f := newFixture(t)
	one := func(kind, properties string) Resource {
		t.Helper()
		result := estimateOf(t, f, fmt.Appendf(nil, `{"ChangeSetId": "arn:aws:cloudformation:eu-central-1:111122223333:changeSet/x/1", "ChangeSetName": "x",
			"StackId": "arn:aws:cloudformation:eu-central-1:111122223333:stack/shop/1", "StackName": "shop", "Status": "CREATE_COMPLETE", "CreationTime": "2026-12-01T00:00:00+00:00",
			"Changes": [{"Type": "Resource", "ResourceChange": {"Action": "Add", "LogicalResourceId": "One", "ResourceType": %q, "AfterContext": %q}}]}
			{"TemplateBody": {"Resources": {"One": {"Type": %[1]q, "Properties": %[3]s}}}}`, kind, `{"Properties":`+properties+`}`, properties), &usage.File{})
		if len(result.Resources) != 1 {
			t.Fatalf("%d resources, not one", len(result.Resources))
		}
		return result.Resources[0]
	}
	for properties, hours := range map[string]string{
		`{}`:                                   "vcpu: 186 ",
		`{"ScalingTarget":{}}`:                 "vcpu: 186 ",
		`{"ScalingTarget":{"MaxTaskCount":9}}`: "vcpu: 186 ",
		`{"ScalingTarget":{"MinTaskCount":3}}`: "vcpu: 558 ",
	} {
		r := one("AWS::ECS::ExpressGatewayService", properties)
		if got := sideText(&Result{Resources: []Resource{r}}, true)[r.Address]; !strings.Contains(got, hours) {
			t.Errorf("a service of %s costs\n%s\n%v\nnot %s", properties, got, r.LeftOut, hours)
		}
	}
	for properties, logs := range map[string]bool{
		`{"EventConfig":{}}`: false,
		`{"EventConfig":{"LogConfig":{"LogLevel":"ALL"}}}`: true,
	} {
		r := one("AWS::AppSync::Api", properties)
		if got := slices.ContainsFunc(r.LeftOut, func(l LeftOut) bool { return l.Component == "logs" }); got != logs {
			t.Errorf("an event API of %s names its logs: %v", properties, got)
		}
	}
}

// TestEveryIDTheBillNamesByAnARNHasAFormOrAReason holds the table of ARNs to the
// mappings: a type is in it when, and only when, the id on its bill is made of
// its ARN. The guide names each type that has none.
func TestEveryIDTheBillNamesByAnARNHasAFormOrAReason(t *testing.T) {
	text, err := fs.ReadFile(mappings.Files, plan.CloudFormationARNs)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Types map[string]any    `yaml:"types"`
		None  map[string]string `yaml:"none"`
	}
	if err := yaml.Unmarshal(text, &file); err != nil {
		t.Fatal(err)
	}
	set, err := shipped()
	if err != nil {
		t.Fatal(err)
	}
	guide, err := os.ReadFile("../../../docs/infrastructure.md")
	if err != nil {
		t.Fatal(err)
	}
	for name := range file.None {
		if !strings.Contains(string(guide), "`"+name+"`") {
			t.Errorf("the guide does not say that %s has no ARN to tell", name)
		}
	}
	readsARN := func(as string) bool {
		m, ok := set.Lookup("hashicorp/aws", as)
		if !ok || m.BillID == nil {
			return false
		}
		texts := []string{m.BillID.Value}
		for _, part := range m.BillID.Parts {
			texts = append(texts, part.Value, part.Values)
		}
		return slices.ContainsFunc(texts, func(text string) bool { return strings.Contains(text, "arn") })
	}
	of := stackTypes(t)
	for name, one := range of {
		_, form := file.Types[name]
		_, none := file.None[name]
		if needs := slices.ContainsFunc(one.makes(), readsARN); needs != (form || none) {
			t.Errorf("the id on the bill of %s reads its ARN: %v, and the table has a form %v or a reason %v", name, needs, form, none)
		}
	}
	for _, name := range slices.Concat(slices.Collect(maps.Keys(file.Types)), slices.Collect(maps.Keys(file.None))) {
		if _, ok := of[name]; !ok {
			t.Errorf("%s has an ARN and is no type that is read", name)
		}
	}
}
