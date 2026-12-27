package plan

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/infra/mappings"
)

// OldTypes is the file, in a provider's directory of the mapping files, that
// lists types which a major version of the provider removed and older ones
// still have, each with the type that makes the same thing now, or the reason a
// plan of it has no price.
const OldTypes = "old/types.yaml"

// oldSchema is the version of the format of OldTypes.
const oldSchema = "costroid.old/v1"

// azurermType is the form of a type of the azurerm provider.
var azurermType = regexp.MustCompile(`^azurerm_[a-z0-9_]+$`)

// oldType is a type of OldTypes.
type oldType struct {
	// As is the type that makes the same thing now, and Settings the attribute of
	// the old type that states each attribute the new one's price reads, where
	// the two have other names or places for it.
	As       string                  `yaml:"as"`
	Settings map[string]azapiSetting `yaml:"settings"`
	// Unread are the attributes of the old type that, when true, make what the
	// new one's price does not cover, each with the reason it has no price.
	Unread map[string]string `yaml:"unread"`
	// Reason is why the type has no price, when nothing makes the same thing or
	// the old type does not tell its price.
	Reason string `yaml:"reason"`
}

// old is the type a resource had before Resource.Type, and where that type states
// the attributes the new one has other names for.
type old struct {
	name     string
	settings map[string]azapiSetting
}

// words answers a sentence about a resource of the type as with the names of the
// old type in place of the new one's.
func (o *old) words(as, sentence string) string {
	sentence = attribute.ReplaceAllStringFunc(sentence, func(name string) string {
		return cmp.Or(o.settings[name].From, name)
	})
	return terraformType.ReplaceAllStringFunc(sentence, func(name string) string {
		if name == as {
			return o.name
		}
		return name
	})
}

// readOldTypes reads the text of an OldTypes, by the names of the types.
func readOldTypes(text []byte) (map[string]oldType, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	decoder.KnownFields(true)
	var read struct {
		Schema  string             `yaml:"schema"`
		Sources []any              `yaml:"sources"`
		Types   map[string]oldType `yaml:"types"`
	}
	if err := decoder.Decode(&read); err != nil {
		return nil, fmt.Errorf("%s: %w", OldTypes, err)
	}
	if read.Schema != oldSchema {
		return nil, fmt.Errorf("%s: schema is %q, and this release reads %s", OldTypes, read.Schema, oldSchema)
	}
	for name, of := range read.Types {
		err := error(nil)
		switch {
		case !azurermType.MatchString(name):
			err = errors.New("needs the form of a type")
		case (of.As == "") == (of.Reason == ""):
			err = errors.New("needs one of as and reason")
		case of.As != "":
			err = azapiType{As: of.As, Settings: of.Settings}.check("azurerm_")
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", OldTypes, name, err)
		}
	}
	return read.Types, nil
}

// oldTypes reads the file of the azurerm provider once.
var oldTypes = sync.OnceValues(func() (map[string]oldType, error) {
	text, err := fs.ReadFile(mappings.Files, "azure/"+OldTypes)
	if err != nil {
		return nil, err
	}
	return readOldTypes(text)
})

// fromOld makes a resource of a type that newer versions of its provider do
// not have the one they make in its place. Its address stays.
func (r *Resource) fromOld() {
	if r.Provider != azurerm {
		return
	}
	types, err := oldTypes()
	of, listed := types[r.Type]
	if err != nil || !listed {
		return
	}
	if of.Reason != "" {
		r.Untold = cmp.Or(r.Untold, of.Reason)
		return
	}
	r.old, r.Type = &old{name: r.Type, settings: of.Settings}, of.As
	for _, side := range []*Object{&r.Before, &r.After} {
		var untold string
		for _, name := range slices.Sorted(maps.Keys(of.Unread)) {
			if v, _ := side.property(name); v.Raw == true {
				untold = of.Unread[name]
			}
		}
		var unfilled string
		*side, unfilled = side.renewed(of.Settings)
		r.Untold = cmp.Or(r.Untold, untold, unfilled)
	}
}

// renewed answers the object with the attributes that settings states beside
// its own, and why they do not tell a price, when they do not.
func (o Object) renewed(settings map[string]azapiSetting) (Object, string) {
	attributes, _ := o.value.(map[string]any)
	if attributes == nil {
		return o, ""
	}
	made := newSides()
	untold := made.fill(o, "", settings, func(string, string, Value) {})
	later, _ := o.unknown.(map[string]any)
	hidden, _ := o.sensitive.(map[string]any)
	for _, part := range []struct{ of, own map[string]any }{{made.value, attributes}, {made.unknown, later}, {made.sensitive, hidden}} {
		for name, v := range part.own {
			if _, stated := part.of[name]; !stated {
				part.of[name] = v
			}
		}
	}
	return made.object(), strings.TrimPrefix(untold, ".")
}
