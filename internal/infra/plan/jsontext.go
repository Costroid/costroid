package plan

import (
	"encoding/json"
	"io/fs"
	"maps"
	"regexp"
	"strings"
	"sync"

	"github.com/Costroid/costroid/internal/infra/mappings"
)

// JSONTexts is the file, in a provider's directory of the mapping files, that
// says which attributes of its types hold JSON as a text, as the
// container_properties of a Batch job definition, and which parts of it a price
// reads. An attribute it lists reads as a block, with the names the file gives.
const JSONTexts = "json/types.yaml"

// jsonSchema is the version of the format of JSONTexts.
const jsonSchema = "costroid.json/v1"

// awsType is the form of a type of the aws provider.
var awsType = regexp.MustCompile(`^aws_[a-z0-9_]+$`)

// readJSONTexts reads the text of a JSONTexts, by the names of the types.
func readJSONTexts(text []byte) (map[string]azapiType, error) {
	return readTypes(text, JSONTexts, jsonSchema, awsType, "aws_")
}

// jsonTexts reads the file of the aws provider once.
var jsonTexts = sync.OnceValues(func() (map[string]azapiType, error) {
	text, err := fs.ReadFile(mappings.Files, "aws/"+JSONTexts)
	if err != nil {
		return nil, err
	}
	return readJSONTexts(text)
})

// JSONPaths are, by type, the paths that the text of a JSONTexts adds to the
// ones a provider's schema states, each with its kind.
func JSONPaths(text []byte) (map[string]map[string]string, error) {
	types, err := readJSONTexts(text)
	if err != nil {
		return nil, err
	}
	all := map[string]map[string]string{}
	for name, of := range types {
		all[name] = map[string]string{}
		addKinds(all[name], "", of.Settings)
	}
	return all, nil
}

func addKinds(paths map[string]string, under string, settings map[string]azapiSetting) {
	for name, setting := range settings {
		switch path := under + name; {
		case setting.Items != nil:
			paths[path] = "list"
			addKinds(paths, path+"[].", setting.Items)
		case setting.Number:
			paths[path] = "number"
		default:
			paths[path] = "string"
		}
	}
}

// openJSON reads each text of the resource that holds JSON as the blocks a
// price asks for. What else the text says, as the environment of a container,
// is not kept.
func (r *Resource) openJSON() {
	if r.Provider != aws {
		return
	}
	types, err := jsonTexts()
	of, listed := types[r.Type]
	if err != nil || !listed {
		return
	}
	r.Before, r.After = r.Before.opened(of.Settings), r.After.opened(of.Settings)
}

func (o Object) opened(settings map[string]azapiSetting) Object {
	attributes, _ := o.value.(map[string]any)
	if attributes == nil {
		return o
	}
	later, _ := o.unknown.(map[string]any)
	attributes, later = maps.Clone(attributes), maps.Clone(later)
	if later == nil {
		later = map[string]any{}
	}
	for name, setting := range settings {
		text, isText := attributes[name].(string)
		if !isText {
			continue // not known yet, not stated, or a block already
		}
		delete(attributes, name)
		decoder := json.NewDecoder(strings.NewReader(text))
		decoder.UseNumber()
		var body any
		if err := decoder.Decode(&body); err != nil {
			later[name] = true
			continue
		}
		made := newSides()
		untold := made.fill(Object{value: map[string]any{name: body}}, "body", map[string]azapiSetting{name: setting}, func(string, string, Value) {})
		if untold != "" {
			later[name] = true
			continue
		}
		attributes[name], later[name] = made.value[name], made.unknown[name]
	}
	o.value = attributes
	if o.unknown != true {
		o.unknown = later
	}
	return o
}
