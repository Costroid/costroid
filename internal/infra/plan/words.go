package plan

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// naming is what another form of infrastructure calls what a provider of
// Terraform makes.
type naming struct {
	// types are the types of that form, by the type of Terraform that makes
	// the same thing.
	types map[string]azapiType
	// path is where that form states the properties of a resource.
	path string
}

var (
	azureNaming = sync.OnceValue(func() naming { return namingOf(azapiTypes, "body") })
	awsNaming   = sync.OnceValue(func() naming { return namingOf(cloudFormationTypes, propertiesOf) })
)

// namingOf reads the names of a file of types. Where several make the same
// thing, as AWS::DynamoDB::Table and AWS::DynamoDB::GlobalTable, the shortest
// names it.
func namingOf(read func() (map[string]azapiType, error), path string) naming {
	types, err := read()
	if err != nil {
		return naming{}
	}
	names := map[string]azapiType{}
	for _, key := range slices.Sorted(maps.Keys(types)) {
		of := types[key]
		for _, as := range of.makes() {
			if found, twice := names[as]; !twice || len(of.name) < len(found.name) {
				names[as] = of
			}
		}
	}
	return naming{types: names, path: path}
}

var (
	// terraformType is a type of azurerm or of the aws provider in a sentence.
	terraformType = regexp.MustCompile(`\b(?:azurerm|aws)_[a-z0-9_]+`)
	// ofAnother is an attribute of a resource that another refers to, as the
	// sentences of a mapping name it.
	ofAnother = regexp.MustCompile(`([a-z][a-z0-9_.\[\]]*) of the ((?:azurerm|aws)_[a-z0-9_]+)`)
	// referring is the attribute that refers to it.
	referring = regexp.MustCompile(` that ([a-z][a-z0-9_.\[\]]*) refers to\b`)
	// attribute is a word of a sentence only an attribute's name can be.
	attribute = regexp.MustCompile(`[a-z][a-z0-9]*_[a-z0-9_]+(?:\[[0-9]+\])?(?:\.[a-z0-9_]+(?:\[[0-9]+\])?)*`)
	// instance is which instance of a block an attribute is in.
	instance = regexp.MustCompile(`\[[0-9]+\]`)
)

// Words answers a sentence about the resource with the names of the form it
// is written in, Azure's or CloudFormation's, in place of Terraform's: the
// types, and the properties that state the attributes. The mappings are
// written for Terraform, whose names say nothing to a team that does not use
// it. A name the file of types does not list stays, and so does a sentence
// about the usage file, whose keys have the form of attributes.
func (r Resource) Words(sentence string) string {
	var names naming
	as := r.Type
	switch {
	case strings.Contains(sentence, "the usage file"):
		return sentence
	case r.Azure != nil:
		names, as = azureNaming(), r.Azure.As
	case r.CloudFormation != nil:
		names = awsNaming()
	default:
		return sentence
	}
	for _, found := range ofAnother.FindAllStringSubmatch(sentence, -1) {
		name := found[1]
		property := names.property(found[2], name)
		if property == "" {
			continue
		}
		sentence = strings.ReplaceAll(sentence, name+" of the "+found[2], property+" of the "+found[2])
		sentence = strings.ReplaceAll(sentence, "so "+name+" defaulted to", "so "+property+" defaulted to")
	}
	own, body := names.types[as].Settings, r.Body()
	sentence = referring.ReplaceAllStringFunc(sentence, func(clause string) string {
		name := referring.FindStringSubmatch(clause)[1]
		if own[name].Parent {
			return " it belongs to"
		}
		if property := body.stating(name); property != "" {
			return " that " + property + " refers to"
		}
		return clause
	})
	sentence = attribute.ReplaceAllStringFunc(sentence, func(name string) string {
		return cmp.Or(body.stating(name), name)
	})
	return terraformType.ReplaceAllStringFunc(sentence, func(as string) string {
		return cmp.Or(names.types[as].name, as)
	})
}

// stating is the property that states an attribute the sentence names in full
// or by its last part, when one alone has that name.
func (b *Body) stating(name string) string {
	if property := b.Property(name); property != "" {
		return property
	}
	var stating []string
	for attribute, property := range b.at {
		if strings.HasSuffix(attribute, "."+name) && !slices.Contains(stating, property) {
			stating = append(stating, property)
		}
	}
	if len(stating) != 1 {
		return ""
	}
	return stating[0]
}

// property is the place of the property that states an attribute of the type,
// with no instance of a list, and empty for one it does not state.
func (n naming) property(of, attribute string) string {
	path, settings := n.path, n.types[of].Settings
	for _, name := range strings.Split(instance.ReplaceAllString(attribute, ""), ".") {
		setting, ok := settings[name]
		if !ok || setting.From == "" {
			return ""
		}
		path, settings = path+"."+strings.ReplaceAll(setting.From, "[]", ""), setting.Items
	}
	return path
}

// WrittenType answers the type of AzapiTypes or CloudFormationTypes that a key
// of the usage file starts with, the longest one, and the types of Terraform
// that make the same thing. The key is the type, or an address or a pattern with it in front, as
// Microsoft.Web/serverfarms.plan or, with the resource's group before it,
// shop/Microsoft.Web/serverfarms/shop-plan. A key with none gets an empty
// name. The key's own spelling of the type is the name.
func WrittenType(key string) (name string, as []string) {
	if strings.Contains(key, "::") {
		types, err := cloudFormationTypes()
		if of, ok := types[strings.ToLower(key)]; ok && err == nil {
			// A key of a bucket may be one of its transfer acceleration.
			of.each(func(t azapiType) { as = append(as, t.makes()...) })
			return key, as
		}
		return "", nil
	}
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
				return rest[:end], slices.Sorted(slices.Values(of.makes()))
			}
		}
	}
	return "", nil
}
