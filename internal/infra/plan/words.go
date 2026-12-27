package plan

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/Costroid/costroid/internal/infra/pulumi"
)

// naming is what another form of infrastructure calls what a provider of
// Terraform makes.
type naming struct {
	// types are the types of that form, by the type of Terraform that makes
	// the same thing.
	types map[string]azapiType
	// path is where that form states the properties of a resource.
	path string
	// bridge is the table of one of Pulumi's providers made from Terraform's, in
	// place of types.
	bridge *bridge
}

// name is what that form calls a type of Terraform, empty for one it lacks.
func (n naming) name(as string) string {
	if n.bridge != nil {
		return n.bridge.tokens[as]
	}
	return n.types[as].name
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
	// terraformType is a type of one of Terraform's providers in a sentence.
	terraformType = regexp.MustCompile(`\b(?:azurerm|aws|google)_[a-z0-9_]+`)
	// ofAnother is an attribute of a resource that another refers to, as the
	// sentences of a mapping name it.
	ofAnother = regexp.MustCompile(`([a-z][a-z0-9_.\[\]]*) of the ((?:azurerm|aws|google)_[a-z0-9_]+)`)
	// referring is the attribute that refers to it.
	referring = regexp.MustCompile(` that ([a-z][a-z0-9_.\[\]]*) refers to\b`)
	// attribute is a word of a sentence only an attribute's name can be.
	attribute = regexp.MustCompile(`[a-z][a-z0-9]*_[a-z0-9_]+(?:\[[0-9]+\])?(?:\.[a-z0-9_]+(?:\[[0-9]+\])?)*`)
	// removed is the attribute a change takes out.
	removed = regexp.MustCompile(`^the change takes out ([a-z][a-z0-9_.\[\]]*)`)
	// instance is which instance of a block an attribute is in.
	instance = regexp.MustCompile(`\[[0-9]+\]`)
)

// Words answers a sentence about the resource with the names of the form it
// is written in, Azure's, CloudFormation's or Pulumi's, in place of Terraform's: the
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
	case r.old != nil:
		return r.old.words(r.Type, sentence)
	case r.Azure != nil:
		names, as = azureNaming(), r.Azure.As
	case r.CloudFormation != nil:
		names = awsNaming()
	case r.Pulumi != nil && r.Pulumi.attributes != nil:
		provider, _ := typeIn(r.Pulumi.Type)
		names.bridge, _ = bridgeOf(provider)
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
	if found := removed.FindStringSubmatchIndex(sentence); found != nil {
		name := sentence[found[2]:found[3]]
		sentence = sentence[:found[2]] + cmp.Or(body.stating(name), name) + sentence[found[3]:]
	}
	sentence = attribute.ReplaceAllStringFunc(sentence, func(name string) string {
		return cmp.Or(body.stating(name), name)
	})
	sentence = terraformType.ReplaceAllStringFunc(sentence, func(as string) string {
		return cmp.Or(names.name(as), as)
	})
	if r.Pulumi != nil {
		return r.Pulumi.words(sentence)
	}
	return sentence
}

// Setting is what the form the resource is written in calls the attribute at
// path, empty for one it does not have.
func (r Resource) Setting(path string) string {
	if r.old != nil {
		// An old type can need several of its attributes set where the new one has
		// one, as the tier beside the size of azurerm_app_service_plan.
		if _, elsewhere := r.old.settings[path]; elsewhere {
			return ""
		}
		return path
	}
	body := r.Body()
	if body == nil || r.Azure == nil && r.CloudFormation == nil && body.attributes == nil {
		return path
	}
	property := body.Property(path)
	if r.Pulumi != nil {
		return r.Pulumi.words(property)
	}
	return property
}

// Named is what the form the resource is written in calls another type of
// Terraform's, and the attributes of that type at paths, in their order. kind is
// empty where the form lacks the type or one of the attributes.
func (r Resource) Named(as string, paths ...string) (kind string, settings []string) {
	var names naming
	switch {
	case r.Azure != nil:
		names = azureNaming()
	case r.CloudFormation != nil:
		names = awsNaming()
	case r.Pulumi != nil && r.Pulumi.attributes != nil:
		provider, _ := typeIn(r.Pulumi.Type)
		names.bridge, _ = bridgeOf(provider)
	default:
		return as, paths
	}
	kind = names.name(as)
	for _, path := range paths {
		property := names.property(as, path)
		if property == "" {
			return "", nil
		}
		settings = append(settings, property)
	}
	if r.Pulumi != nil {
		kind = r.Pulumi.words(kind)
		for n, property := range settings {
			settings[n] = r.Pulumi.words(property)
		}
	}
	return kind, settings
}

var (
	// inBody is a property of an Azure body or of a CloudFormation resource,
	// which Pulumi writes without the names around it.
	inBody = regexp.MustCompile(`\b(?:body|Properties)((?:\.[A-Za-z][A-Za-z0-9]*(?:\[[0-9]*\])?)+)`)
	// cloudType is a type of Azure or of CloudFormation in a sentence.
	cloudType = regexp.MustCompile(`\b(?:Microsoft\.[A-Za-z]+(?:/[A-Za-z]+)+|AWS(?:::[A-Za-z0-9]+)+)`)
	// awaited is what a sentence says of a value the plan does not state.
	awaited = `((?:[.\[][A-Za-z0-9.\[\]]*)?) is not known until (?:the )?apply`
)

// words gives a sentence the names Pulumi has for the cloud's own types and
// properties, and says of a value that is a secret that it is one.
func (p *Pulumi) words(sentence string) string {
	sentence = inBody.ReplaceAllStringFunc(sentence, func(path string) string {
		form, path, _ := strings.Cut(path, ".")
		if form == "body" {
			steps := strings.Split(path, ".")
			return strings.Join(slices.DeleteFunc(steps, func(step string) bool { return step == "properties" }), ".")
		}
		return nativePath(path)
	})
	sentence = cloudType.ReplaceAllStringFunc(sentence, func(as string) string {
		name := "azure-native"
		if strings.HasPrefix(as, "AWS") {
			name = "aws-native"
		}
		table, err := bridgeOf(name)
		if err != nil {
			return as
		}
		return cmp.Or(table.tokens[as], as)
	})
	for _, secret := range p.secrets {
		if strings.Contains(sentence, secret) {
			sentence = regexp.MustCompile(`(^|[^A-Za-z0-9.])`+regexp.QuoteMeta(secret)+awaited).
				ReplaceAllString(sentence, "${1}"+strings.ReplaceAll(secret, "$", "$$")+"${2} is a secret, which a preview does not state")
		}
	}
	return sentence
}

// nativePath is what Pulumi calls a property of CloudFormation's, by its path.
func nativePath(path string) string {
	steps := strings.Split(path, ".")
	for n, step := range steps {
		name, index, isItem := strings.Cut(step, "[")
		steps[n] = pulumi.NativeName(name)
		if isItem {
			steps[n] += "[" + index
		}
	}
	return strings.Join(steps, ".")
}

// stating is the property that states an attribute the sentence names in full
// or by its last part, when one alone has that name.
func (b *Body) stating(name string) string {
	if property := b.Property(name); property != "" {
		return property
	}
	if b.attributes != nil {
		return b.attributes.ending(name)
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
	if n.bridge != nil {
		if node := n.bridge.made[of]; node != nil {
			return node.shown(attribute)
		}
		return ""
	}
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

// pulumiType is a type of Pulumi's at the start of a key of the usage file or
// after the stack's name, as aws:ec2:Instance or aws:ec2/instance:Instance.
var pulumiType = regexp.MustCompile(`^(?:[^:/]+/[^:/]+/)?([a-z][a-z0-9_-]*:[A-Za-z0-9_./-]*:[A-Za-z0-9_]+)(?:$|::|\*)`)

// WrittenType answers the type of Pulumi, of AzapiTypes or of
// CloudFormationTypes that a key of the usage file starts with, the longest one, and the types of Terraform
// that make the same thing. The key is the type, or an address or a pattern with it in front, as
// Microsoft.Web/serverfarms.plan or, with the resource's group before it,
// shop/Microsoft.Web/serverfarms/shop-plan. A key with none gets an empty
// name. The key's own spelling of the type is the name.
func WrittenType(key string) (name string, as []string) {
	if types, err := cloudFormationTypes(); err == nil {
		if of, ok := types[strings.ToLower(key)]; ok {
			// A key of a bucket may be one of its transfer acceleration.
			of.each(func(t azapiType) { as = append(as, t.makes()...) })
			return key, as
		}
	}
	if of := pulumiType.FindStringSubmatch(key); of != nil {
		return of[1], makesOf(of[1])
	}
	if strings.Contains(key, "::") {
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

// makesOf answers the types of Terraform that make what a type of Pulumi's
// does.
func makesOf(token string) []string {
	name, kind := typeIn(token)
	table, err := bridgeOf(name)
	if err != nil || table == nil {
		return []string{token}
	}
	as := table.as(kind)
	if as == "" || !table.native() {
		return []string{cmp.Or(as, token)}
	}
	types, err := azapiTypes()
	if table.of == AWSCloudFormation {
		types, err = cloudFormationTypes()
	}
	if err != nil {
		return nil
	}
	var makes []string
	several := byProperty.MatchString(as)
	parent := strings.ToLower(byProperty.ReplaceAllString(as, ""))
	for _, name := range slices.Sorted(maps.Keys(types)) {
		if rest, inside := strings.CutPrefix(name, parent); name == strings.ToLower(as) || several && inside && !strings.Contains(rest, "/") {
			types[name].each(func(t azapiType) { makes = append(makes, t.makes()...) })
		}
	}
	return makes
}
