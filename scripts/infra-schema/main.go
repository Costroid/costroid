// Command infra-schema writes the attribute paths of the resource types the
// estimate's mappings read, from the provider schema Terraform writes:
//
//	terraform providers schema -json | go run ./scripts/infra-schema \
//	    -provider registry.terraform.io/hashicorp/aws -version 6.75.0 \
//	    aws_alb aws_ebs_volume aws_eks_cluster aws_elb aws_instance aws_lb \
//	    aws_nat_gateway > internal/infra/mappings/aws/schema.json
//
// With -free FILE, it also checks that the provider defines each resource
// type the file lists as free, and each attribute that turns a charge on.
//
// A mapping's attr() paths are checked against this file when the mappings
// load, so a path the provider does not define fails a test.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

type block struct {
	Attributes map[string]attribute `json:"attributes"`
	BlockTypes map[string]struct {
		NestingMode string `json:"nesting_mode"`
		Block       block  `json:"block"`
	} `json:"block_types"`
}

type attribute struct {
	Type       json.RawMessage `json:"type"`
	Optional   bool            `json:"optional"`
	NestedType *struct {
		Attributes  map[string]attribute `json:"attributes"`
		NestingMode string               `json:"nesting_mode"`
	} `json:"nested_type"`
}

type schemas struct {
	ProviderSchemas map[string]struct {
		ResourceSchemas map[string]struct {
			Version int   `json:"version"`
			Block   block `json:"block"`
		} `json:"resource_schemas"`
	} `json:"provider_schemas"`
}

// Output is the file the mappings load.
type Output struct {
	Provider string          `json:"provider"`
	Version  string          `json:"version"`
	Types    map[string]Type `json:"types"`
}

// Type is one resource type: its schema version and every attribute path,
// with [] for a list or set step, and the kind of value at each. A block that
// comes again deeper in one of its own name is left out there.
type Type struct {
	SchemaVersion int               `json:"schema_version"`
	Paths         map[string]string `json:"paths"`
}

func main() {
	provider := flag.String("provider", "", "the provider's address in the schema, as registry.terraform.io/hashicorp/aws")
	version := flag.String("version", "", "the provider's version")
	free := flag.String("free", "", "the provider's free.yaml, whose types and attributes are checked")
	flag.Parse()
	if *provider == "" || *version == "" || flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "infra-schema: give -provider, -version and the resource types")
		os.Exit(2)
	}
	var in schemas
	if err := json.NewDecoder(os.Stdin).Decode(&in); err != nil {
		fmt.Fprintln(os.Stderr, "infra-schema:", err)
		os.Exit(1)
	}
	resources, ok := in.ProviderSchemas[*provider]
	if !ok {
		fmt.Fprintf(os.Stderr, "infra-schema: the schema holds no provider %s\n", *provider)
		os.Exit(1)
	}
	if *free != "" {
		if err := checkFree(*free, func(name string) (block, bool) {
			resource, ok := resources.ResourceSchemas[name]
			return resource.Block, ok
		}); err != nil {
			fmt.Fprintln(os.Stderr, "infra-schema:", err)
			os.Exit(1)
		}
	}
	out := Output{Provider: *provider, Version: *version, Types: map[string]Type{}}
	for _, name := range slices.Sorted(slices.Values(flag.Args())) {
		resource, ok := resources.ResourceSchemas[name]
		if !ok {
			fmt.Fprintf(os.Stderr, "infra-schema: provider %s defines no resource type %s\n", *provider, name)
			os.Exit(1)
		}
		paths := map[string]string{}
		walk(paths, "", resource.Block)
		out.Types[name] = Type{SchemaVersion: resource.Version, Paths: paths}
	}
	text, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(text))
}

// element is one element of a list, which a schema path writes as [].
var element = regexp.MustCompile(`\[[0-9]+\]`)

// checkFree checks the types and the attributes a free.yaml names against
// the provider's. A type of a beta group must be one the provider lacks: once
// it has the type, the type moves to a group that is checked.
func checkFree(file string, resource func(name string) (block, bool)) error {
	text, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var free struct {
		Groups []struct {
			Beta   bool     `yaml:"beta"`
			Unless []string `yaml:"unless"`
			Types  []string `yaml:"types"`
		} `yaml:"groups"`
	}
	if err := yaml.Unmarshal(text, &free); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	for _, group := range free.Groups {
		for _, name := range group.Types {
			b, ok := resource(name)
			if group.Beta {
				if ok {
					return fmt.Errorf("%s: the provider defines %s, which is listed as only its beta's", file, name)
				}
				continue
			}
			if !ok {
				return fmt.Errorf("%s: the provider defines no resource type %s", file, name)
			}
			paths := map[string]string{}
			walk(paths, "", b)
			for _, unless := range group.Unless {
				attribute, _, _ := strings.Cut(unless, "=")
				attribute, _, _ = strings.Cut(attribute, "~")
				if _, ok := paths[element.ReplaceAllString(attribute, "[]")]; !ok {
					return fmt.Errorf("%s: %s has no attribute %s", file, name, attribute)
				}
			}
		}
	}
	return nil
}

// walk adds the paths of a block. It leaves out a block that comes again
// inside one of its own name with others between the two: the statement of a
// web ACL's rule holds an and_statement that holds statements, three deep,
// and written out they are 9 MB that no mapping reads.
func walk(paths map[string]string, prefix string, b block) {
	for name, a := range b.Attributes {
		attributePaths(paths, prefix+name, a)
	}
	for name, nested := range b.BlockTypes {
		around := strings.Split(strings.ReplaceAll(strings.TrimSuffix(prefix, "."), "[]", ""), ".")
		if slices.Contains(around[:len(around)-1], name) {
			continue
		}
		path := prefix + name
		switch nested.NestingMode {
		case "single", "group":
			paths[path] = "object"
			walk(paths, path+".", nested.Block)
		case "map":
			paths[path] = "map"
		default:
			paths[path] = "list"
			walk(paths, path+"[].", nested.Block)
		}
	}
}

func attributePaths(paths map[string]string, path string, a attribute) {
	if a.NestedType != nil {
		switch a.NestedType.NestingMode {
		case "single":
			paths[path] = "object"
			for name, inner := range a.NestedType.Attributes {
				attributePaths(paths, path+"."+name, inner)
			}
		case "map":
			paths[path] = "map"
		default:
			paths[path] = "list"
			for name, inner := range a.NestedType.Attributes {
				attributePaths(paths, path+"[]."+name, inner)
			}
		}
		return
	}
	var primitive string
	if json.Unmarshal(a.Type, &primitive) == nil {
		paths[path] = primitive
		return
	}
	var collection []json.RawMessage
	if json.Unmarshal(a.Type, &collection) == nil && len(collection) > 0 {
		var kind string
		json.Unmarshal(collection[0], &kind)
		switch kind {
		case "list", "set", "tuple":
			paths[path] = "list"
			// A block a person may leave to the provider is a list of objects.
			if a.Optional && len(collection) > 1 {
				objectPaths(paths, path+"[].", collection[1])
			}
		case "map":
			paths[path] = "map"
		default:
			paths[path] = "object"
		}
	}
}

// objectPaths adds what the elements of a list hold, when they are objects.
func objectPaths(paths map[string]string, prefix string, element json.RawMessage) {
	var kind string
	var fields map[string]json.RawMessage
	if json.Unmarshal(element, &[]any{&kind, &fields}) != nil || kind != "object" {
		return
	}
	for name, field := range fields {
		attributePaths(paths, prefix+name, attribute{Type: field, Optional: true})
	}
}
