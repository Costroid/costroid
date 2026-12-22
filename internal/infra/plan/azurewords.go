package plan

import (
	"regexp"
	"slices"
	"strings"
	"sync"
)

// azureNames are the Azure types AzapiTypes lists, by the azurerm type that
// makes the same thing.
var azureNames = sync.OnceValue(func() map[string]azapiType {
	types, err := azapiTypes()
	if err != nil {
		return nil
	}
	names := map[string]azapiType{}
	for _, of := range types {
		for _, as := range append(of.asKinds(), of.As) {
			names[as] = of
		}
	}
	delete(names, "")
	return names
})

var (
	// azurermType is a type of azurerm in a sentence.
	azurermType = regexp.MustCompile(`\bazurerm_[a-z0-9_]+`)
	// ofAnother is an attribute of a resource that another refers to, as the
	// sentences of a mapping name it.
	ofAnother = regexp.MustCompile(`([a-z][a-z0-9_.\[\]]*) of the (azurerm_[a-z0-9_]+)`)
	// referring is the attribute that refers to it.
	referring = regexp.MustCompile(` that ([a-z][a-z0-9_.\[\]]*) refers to\b`)
	// attribute is a word of a sentence only an attribute's name can be.
	attribute = regexp.MustCompile(`[a-z][a-z0-9]*_[a-z0-9_]+(?:\[[0-9]+\])?(?:\.[a-z0-9_]+(?:\[[0-9]+\])?)*`)
	// instance is which instance of a block an attribute is in.
	instance = regexp.MustCompile(`\[[0-9]+\]`)
)

// Words answers a sentence about the resource with Azure's names in place of
// azurerm's: the types, and the properties of the body that state the
// attributes. The mappings are written for azurerm, whose names say nothing to
// a team that does not use it. A name AzapiTypes does not list stays, and so
// does a sentence about the usage file, whose keys have the form of attributes.
func (a *Azure) Words(sentence string) string {
	if strings.Contains(sentence, "the usage file") {
		return sentence
	}
	for _, found := range ofAnother.FindAllStringSubmatch(sentence, -1) {
		name := found[1]
		property := azureNames()[found[2]].property(name)
		if property == "" {
			continue
		}
		sentence = strings.ReplaceAll(sentence, name+" of the "+found[2], property+" of the "+found[2])
		sentence = strings.ReplaceAll(sentence, "so "+name+" defaulted to", "so "+property+" defaulted to")
	}
	own := azureNames()[a.As].Settings
	sentence = referring.ReplaceAllStringFunc(sentence, func(clause string) string {
		name := referring.FindStringSubmatch(clause)[1]
		if own[name].Parent {
			return " it belongs to"
		}
		if property := a.stating(name); property != "" {
			return " that " + property + " refers to"
		}
		return clause
	})
	sentence = attribute.ReplaceAllStringFunc(sentence, func(name string) string {
		if property := a.stating(name); property != "" {
			return property
		}
		return name
	})
	return azurermType.ReplaceAllStringFunc(sentence, func(as string) string {
		if of, ok := azureNames()[as]; ok {
			return of.name
		}
		return as
	})
}

// stating is the property that states an attribute the sentence names in full
// or by its last part, when one alone has that name.
func (a *Azure) stating(name string) string {
	if property := a.at[name]; property != "" {
		return property
	}
	var stating []string
	for attribute, property := range a.at {
		if strings.HasSuffix(attribute, "."+name) && !slices.Contains(stating, property) {
			stating = append(stating, property)
		}
	}
	if len(stating) != 1 {
		return ""
	}
	return stating[0]
}

// property is the place in the body of the property that states an attribute
// of the type, with no instance of a list, and empty for one it does not
// state.
func (t azapiType) property(attribute string) string {
	path, settings := "body", t.Settings
	for _, name := range strings.Split(instance.ReplaceAllString(attribute, ""), ".") {
		setting, ok := settings[name]
		if !ok || setting.From == "" {
			return ""
		}
		path, settings = path+"."+strings.ReplaceAll(setting.From, "[]", ""), setting.Items
	}
	return path
}

// AzureType answers the Azure type of AzapiTypes that a key of the usage file
// starts with, the longest one, and the types of azurerm that make the same
// thing. The key is the type, or an address or a pattern with it in front, as
// Microsoft.Web/serverfarms.plan or, with the resource's group before it,
// shop/Microsoft.Web/serverfarms/shop-plan. A key with none gets an empty
// name. The key's own spelling of the type is the name.
func AzureType(key string) (name string, as []string) {
	_, inGroup, slash := strings.Cut(key, "/")
	if !slash {
		return "", nil
	}
	types, err := azapiTypes()
	if err != nil {
		return "", nil
	}
	for _, rest := range []string{key, inGroup} {
		for end := len(rest); end > 0; end = strings.LastIndexAny(rest[:end], "./*") {
			if of, ok := types[strings.ToLower(rest[:end])]; ok {
				if len(of.Kinds) == 0 {
					return rest[:end], []string{of.As}
				}
				return rest[:end], slices.Compact(slices.Sorted(slices.Values(of.asKinds())))
			}
		}
	}
	return "", nil
}
