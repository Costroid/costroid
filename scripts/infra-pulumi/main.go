// Command infra-pulumi writes the table of one Pulumi provider that the
// estimate reads a preview by: which type of Terraform, Azure or CloudFormation
// each of its types makes, and what it calls the attributes. It reads the files
// Pulumi publishes in the provider's repository, and checks each name against
// Pulumi's own schema. A name it cannot give is listed and never guessed.
//
//	go run ./scripts/infra-pulumi -package aws -version 7.58.0 \
//	    -bridge bridge-metadata.json -schema schema.json \
//	    -terraform providers.json -of hashicorp/aws -upstream 6.75.0 \
//	    -mappings internal/infra/mappings/aws > internal/infra/pulumi/tables/aws.json
//
// A provider that calls the cloud itself takes -paths, the paths of
// azure-native's types in Azure's API, or -metadata, the metadata of
// aws-native, in place of -bridge.
package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/infra/pulumi"
)

func main() {
	var in input
	flag.StringVar(&in.name, "package", "", "Pulumi's name of the provider, as aws")
	flag.StringVar(&in.version, "version", "", "the provider's version")
	flag.StringVar(&in.of, "of", "", "the provider whose types it makes, as hashicorp/aws")
	flag.StringVar(&in.upstream, "upstream", "", "the version of that provider Pulumi's is made from")
	flag.StringVar(&in.bridge, "bridge", "", "the file bridge-metadata.json")
	flag.StringVar(&in.schema, "schema", "", "the file schema.json of Pulumi's provider")
	flag.StringVar(&in.terraform, "terraform", "", "the output of terraform providers schema -json")
	flag.StringVar(&in.paths, "paths", "", "azure-native's file tokenPaths.json")
	flag.StringVar(&in.metadata, "metadata", "", "aws-native's file metadata.json")
	flag.StringVar(&in.mappings, "mappings", "", "the directory of the mappings the table is for")
	flag.Parse()
	if err := in.write(); err != nil {
		fmt.Fprintln(os.Stderr, "infra-pulumi:", err)
		os.Exit(1)
	}
}

// input names the files the table is made from.
type input struct {
	name, version, of, upstream                          string
	bridge, schema, terraform, paths, metadata, mappings string
}

func (in input) write() error {
	table := pulumi.Table{Schema: pulumi.Schema, Package: in.name, Version: in.version, Of: in.of, Upstream: in.upstream, Missing: []string{}, Types: map[string]pulumi.Type{}}
	var err error
	switch {
	case in.name == "" || in.version == "" || in.of == "" || in.mappings == "":
		err = errors.New("give -package, -version, -of and -mappings")
	case in.bridge != "":
		err = in.bridged(&table)
	case in.paths != "":
		err = in.native(&table, azureTypes)
	case in.metadata != "":
		err = in.native(&table, awsTypes)
	default:
		err = errors.New("give one of -bridge, -paths and -metadata")
	}
	if err != nil {
		return err
	}
	slices.Sort(table.Missing)
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", " ")
	return encoder.Encode(table)
}

func read(file string, into any) error {
	text, err := os.ReadFile(file)
	if err == nil {
		err = json.Unmarshal(text, into)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	return nil
}

// bridgeField is what the bridge records of an attribute.
type bridgeField struct {
	One    bool                   `json:"maxItemsOne"`
	Fields map[string]bridgeField `json:"fields"`
	Elem   *bridgeField           `json:"elem"`
}

// inside are the attributes of the objects an attribute holds.
func (f bridgeField) inside() map[string]bridgeField {
	if f.Fields == nil && f.Elem != nil {
		return f.Elem.inside()
	}
	return f.Fields
}

// shape is a type of a Pulumi schema: a resource, an object or a property.
type shape struct {
	Ref        string           `json:"$ref"`
	Items      *shape           `json:"items"`
	OneOf      []shape          `json:"oneOf"`
	Inputs     map[string]shape `json:"inputProperties"`
	Properties map[string]shape `json:"properties"`
	// Required are the properties a resource always has once it is made, and
	// Asks those a program must give.
	Required []string `json:"required"`
	Asks     []string `json:"requiredInputs"`
	Language struct {
		Node struct {
			Required []string `json:"requiredOutputs"`
		} `json:"nodejs"`
	} `json:"language"`
}

// fillsIn says the provider gives the property a value where a program leaves it
// out: a resource has it once it is made, and no program must state it.
func (s shape) fillsIn(name string) bool {
	if s.Inputs != nil {
		return slices.Contains(s.Required, name) && !slices.Contains(s.Asks, name)
	}
	return slices.Contains(s.Language.Node.Required, name) && !slices.Contains(s.Required, name)
}

// attribute is an attribute or a block of a provider's schema of Terraform.
type attribute struct {
	Type     json.RawMessage `json:"type"`
	Computed bool            `json:"computed"`
	Nested   *struct {
		Attributes map[string]attribute `json:"attributes"`
	} `json:"nested_type"`
}

type block struct {
	Attributes map[string]attribute `json:"attributes"`
	Blocks     map[string]struct {
		Block block `json:"block"`
	} `json:"block_types"`
}

// bridged writes the table of a provider made from one of Terraform's.
func (in input) bridged(table *pulumi.Table) error {
	var bridge struct {
		Aliasing struct {
			Resources map[string]struct {
				Current string                  `json:"current"`
				Past    []struct{ Name string } `json:"past"`
				Fields  map[string]bridgeField  `json:"fields"`
			} `json:"resources"`
		} `json:"auto-aliasing"`
	}
	var schema struct{ Resources, Types map[string]shape }
	var terraform struct {
		Schemas map[string]struct {
			Resources map[string]struct {
				Block block `json:"block"`
			} `json:"resource_schemas"`
		} `json:"provider_schemas"`
	}
	var mapped struct {
		Types map[string]struct {
			Paths map[string]string `json:"paths"`
		} `json:"types"`
	}
	if err := cmp.Or(read(in.bridge, &bridge), read(in.schema, &schema), read(in.terraform, &terraform),
		read(filepath.Join(in.mappings, "schema.json"), &mapped)); err != nil {
		return err
	}
	resources := terraform.Schemas["registry.terraform.io/"+in.of].Resources
	free, charging, err := freeTypes(filepath.Join(in.mappings, "free.yaml"))
	if err != nil {
		return err
	}
	names, before := slices.AppendSeq(free, maps.Keys(mapped.Types)), map[string]string{}
	for _, name := range slices.Compact(slices.Sorted(slices.Values(names))) {
		of, ok := bridge.Aliasing.Resources[name]
		if !ok {
			table.Missing = append(table.Missing, name)
			continue
		}
		t := pulumi.Type{As: name}
		paths := mapped.Types[name].Paths
		if turns := charging[name]; paths == nil && len(turns) > 0 {
			paths = map[string]string{}
			for _, path := range turns {
				kindsTo(paths, resources[name].Block, path)
			}
			t.Kinds = paths
		}
		if paths != nil {
			resource, ok := schema.Resources[of.Current]
			if !ok {
				return fmt.Errorf("%s: the schema has no resource %s", in.schema, of.Current)
			}
			computed := map[string]bool{}
			n := namer{paths: paths, types: schema.Types, out: &t, computed: computed}
			computedIn(computed, "", resources[name].Block)
			n.name("", []shape{resource}, of.Fields)
			for path := range computed {
				if paths[path] != "" && !under(path, t.Absent) {
					t.Computed = append(t.Computed, path)
				}
			}
			slices.Sort(t.One)
			slices.Sort(t.Computed)
			slices.Sort(t.Absent)
		}
		table.Types[of.Current] = t
		for _, past := range of.Past {
			before[past.Name] = of.Current
		}
	}
	maps.DeleteFunc(before, func(name, _ string) bool { return table.Types[name].As != "" })
	table.Before = before
	return nil
}

// kindsTo adds what the attribute at path holds, and each block around it.
func kindsTo(paths map[string]string, b block, path string) {
	under := ""
	steps := strings.Split(element.ReplaceAllString(path, "[]"), ".")
	for n, name := range steps {
		name = strings.TrimSuffix(name, "[]")
		if n+1 < len(steps) {
			paths[under+name] = "list"
			b, under = b.Blocks[name].Block, under+name+"[]."
			continue
		}
		kind := "list"
		if a, ok := b.Attributes[name]; ok && json.Unmarshal(a.Type, &kind) != nil && strings.HasPrefix(string(a.Type), `["map"`) {
			kind = "map"
		}
		paths[under+name] = kind
	}
}

// element is one element of a list, which a schema path writes as [].
var element = regexp.MustCompile(`\[[0-9]+\]`)

func computedIn(out map[string]bool, prefix string, b block) {
	var of func(prefix string, attributes map[string]attribute)
	of = func(prefix string, attributes map[string]attribute) {
		for name, a := range attributes {
			if a.Computed {
				out[prefix+name] = true
			}
			if a.Nested != nil {
				of(prefix+name+"[].", a.Nested.Attributes)
				of(prefix+name+".", a.Nested.Attributes)
			}
		}
	}
	of(prefix, b.Attributes)
	for name, inner := range b.Blocks {
		if strings.Count(prefix, "[].") > 8 {
			// A statement holds statements without end.
			continue
		}
		computedIn(out, prefix+name+"[].", inner.Block)
	}
}

// under says a path is one of those named, or inside one.
func under(path string, named []string) bool {
	return slices.ContainsFunc(named, func(of string) bool {
		return path == of || strings.HasPrefix(path, of+"[].") || strings.HasPrefix(path, of+".")
	})
}

// ofEvery are the attributes Pulumi states beside the properties of every
// resource, or keeps to itself.
var ofEvery = []string{"id", "terraform_labels", "timeouts"}

// byHand are the names that Pulumi's own code gives an attribute, in
// provider/resources.go of pulumi-aws 7.58.0. Each is checked against the schema.
var byHand = map[string]map[string]string{
	"aws_api_gateway_stage":             {"deployment_id": "deployment", "rest_api_id": "restApi"},
	"aws_cloudwatch_metric_alarm":       {"alarm_name": "name"},
	"aws_elastic_beanstalk_environment": {"version_label": "version"},
	"aws_lambda_function":               {"filename": "code", "function_name": "name"},
}

// namer finds the names of the attributes of one type.
type namer struct {
	paths map[string]string
	types map[string]shape
	out   *pulumi.Type
	// computed are the attributes the provider fills in.
	computed map[string]bool
}

// name records the attributes at prefix, which are properties of one of the
// shapes. Pulumi's own list of its fields says which of them it takes alone.
func (n namer) name(prefix string, of []shape, fields map[string]bridgeField) {
	for _, path := range slices.Sorted(maps.Keys(n.paths)) {
		attribute, inside := strings.CutPrefix(path, prefix)
		if !inside || attribute == "" || strings.ContainsAny(attribute, ".[") {
			continue
		}
		if slices.Contains(ofEvery, path) {
			continue
		}
		kind, field := n.paths[path], fields[attribute]
		many := kind == "list" && !field.One
		if kind == "list" && field.One {
			n.out.One = append(n.out.One, path)
		}
		name, found := pulumi.Name(attribute, many), []shape(nil)
		for _, form := range []string{name, pulumi.Name(attribute, false) + "s", byHand[n.out.As][path]} {
			if found = propertyOf(of, form); found != nil {
				if form != name {
					if n.out.Names == nil {
						n.out.Names = map[string]string{}
					}
					n.out.Names[path] = form
				}
				break
			}
		}
		if found == nil {
			n.out.Absent = append(n.out.Absent, path)
			continue
		}
		var inner []shape
		for _, s := range found {
			inner = append(inner, n.objects(s)...)
		}
		if name := cmp.Or(n.out.Names[path], name); len(inner) > 0 && slices.ContainsFunc(of, func(s shape) bool { return s.fillsIn(name) }) {
			// Terraform's schema does not say so of a block.
			n.computed[path] = true
		}
		if len(inner) > 0 {
			step := "."
			if kind == "list" {
				step = "[]."
			}
			n.name(path+step, inner, field.inside())
		}
	}
}

// propertyOf answers the property of the name of each shape that has it.
func propertyOf(of []shape, name string) (found []shape) {
	for _, s := range of {
		for _, properties := range []map[string]shape{s.Properties, s.Inputs} {
			if property, ok := properties[name]; ok {
				found = append(found, property)
			}
		}
	}
	return found
}

// objects are the objects a property holds, by itself or in a list.
func (n namer) objects(s shape) (found []shape) {
	if s.Items != nil {
		return n.objects(*s.Items)
	}
	for _, one := range s.OneOf {
		found = append(found, n.objects(one)...)
	}
	if name, ok := strings.CutPrefix(s.Ref, "#/types/"); ok {
		found = append(found, n.types[strings.NewReplacer("%2F", "/", "%2f", "/").Replace(name)])
	}
	return found
}

// freeTypes are the types a list of free ones names, and the attributes that
// turn a charge on for some of them.
func freeTypes(file string) (names []string, charging map[string][]string, err error) {
	text, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, err
	}
	var free struct {
		Groups []struct {
			Types  []string `yaml:"types"`
			Unless []string `yaml:"unless"`
		} `yaml:"groups"`
	}
	if err := yaml.Unmarshal(text, &free); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", file, err)
	}
	charging = map[string][]string{}
	for _, group := range free.Groups {
		names = append(names, group.Types...)
		for _, unless := range group.Unless {
			path := unless[:len(unless)-len(strings.TrimLeft(unless, "abcdefghijklmnopqrstuvwxyz0123456789_.[]"))]
			for _, name := range group.Types {
				charging[name] = append(charging[name], path)
			}
		}
	}
	return names, charging, nil
}

// native writes the table of a provider that calls the cloud itself: of its
// types those that types.yaml or free.yaml of the mappings names.
func (in input) native(table *pulumi.Table, typesOf func(input) (map[string]string, error)) error {
	names, _, err := freeTypes(filepath.Join(in.mappings, "free.yaml"))
	if err != nil {
		return err
	}
	text, err := os.ReadFile(filepath.Join(in.mappings, "types.yaml"))
	if err != nil {
		return err
	}
	var listed struct {
		Types map[string]any `yaml:"types"`
	}
	if err := yaml.Unmarshal(text, &listed); err != nil {
		return err
	}
	names = slices.AppendSeq(names, maps.Keys(listed.Types))
	types, err := typesOf(in)
	if err != nil {
		return err
	}
	by := map[string][]string{}
	for name, as := range types {
		by[strings.ToLower(as)] = append(by[strings.ToLower(as)], name)
	}
	for _, name := range names {
		made := by[strings.ToLower(name)]
		for _, token := range made {
			table.Types[token] = pulumi.Type{As: name}
		}
		// A type of azure-native may make several of Azure's, by one of its
		// properties: a record set of a zone, by its recordType.
		parent := name[:max(0, strings.LastIndex(name, "/"))]
		for token, as := range types {
			if at := strings.LastIndex(as, "/{"); len(made) == 0 && at > 0 && strings.EqualFold(as[:at], parent) {
				table.Types[token] = pulumi.Type{As: parent + as[at:]}
				made = append(made, token)
			}
		}
		if len(made) == 0 && !slices.Contains(table.Missing, name) {
			table.Missing = append(table.Missing, name)
		}
	}
	return nil
}

// newest is a type of azure-native without the version of Azure's API, which
// every type has beside those that name one.
var newest = regexp.MustCompile(`^azure-native:[a-z0-9]+:\w+$`)

// azureTypes answers the Azure type of each type of azure-native, from its path
// in Azure's API.
func azureTypes(in input) (map[string]string, error) {
	var paths map[string]string
	if err := read(in.paths, &paths); err != nil {
		return nil, err
	}
	types := map[string]string{}
	for name, path := range paths {
		if !newest.MatchString(name) {
			continue
		}
		at := strings.LastIndex(path, "/providers/")
		if at < 0 {
			if strings.HasSuffix(strings.ToLower(path), "/resourcegroups/{resourcegroupname}") {
				types[name] = "Microsoft.Resources/resourceGroups"
			}
			continue
		}
		steps := strings.Split(strings.Trim(path[at+len("/providers/"):], "/"), "/")
		kind := steps[0]
		for n := 1; n < len(steps); n += 2 {
			kind += "/" + steps[n]
		}
		if name == "azure-native:keyvault:AccessPolicy" {
			// Pulumi's own, for one entry of a vault's list.
			kind = "Microsoft.KeyVault/vaults/accessPolicies"
		}
		types[name] = kind
	}
	return types, nil
}

// awsTypes answers the CloudFormation type of each type of aws-native.
func awsTypes(in input) (map[string]string, error) {
	var metadata struct {
		Resources map[string]struct {
			Type string `json:"cf"`
		} `json:"resources"`
	}
	if err := read(in.metadata, &metadata); err != nil {
		return nil, err
	}
	types := map[string]string{}
	for name, of := range metadata.Resources {
		types[name] = of.Type
	}
	return types, nil
}
