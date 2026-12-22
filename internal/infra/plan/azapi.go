package plan

import (
	"bytes"
	"encoding/json"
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

// Azapi is the provider that writes any Azure resource as the body of a call
// to Azure's API, and azurerm the one the mappings of Azure are written for.
const (
	Azapi   = "azure/azapi"
	azurerm = "hashicorp/azurerm"
)

// AzapiTypes is the file, among the mapping files, that says which type of
// azurerm an Azure type is and where its body states the attributes.
const AzapiTypes = "azure/azapi/types.yaml"

// The types of the azapi provider this package reads. Update and Action
// change a resource that something else makes.
const (
	azapiResource = "azapi_resource"
	AzapiUpdate   = "azapi_update_resource"
	AzapiAction   = "azapi_resource_action"
)

// Azure is what a plan states of a resource of the azapi provider.
type Azure struct {
	// Type is the Azure type, as Microsoft.Network/publicIPAddresses, with no
	// API version.
	Type string
	// As is the azurerm type that makes the same thing, empty when AzapiTypes
	// lists none. The attributes of the Resource are then that type's.
	As string
	// UntoldBefore and UntoldAfter, when set, say why the attributes of that
	// side do not tell a price: a part of the body that is not known until
	// the apply, or one the body leaves out.
	UntoldBefore, UntoldAfter string
	// Sets are the properties a price reads that a resource changing another
	// sets, and Acts says it does something else to it, as start it.
	Sets []string
	Acts bool

	// blocks are what each instance of a block's attribute refers to, by the
	// block's name and the attribute's, as Plan.blocks holds them.
	blocks map[string][][]string

	// body is the body after the change, or before one that deletes it.
	body Object
	// later are the attributes whose value the body gives and only the apply
	// tells, and given those the body gives any value.
	later, given map[string]bool
}

// azapiFile is the file AzapiTypes names.
type azapiFile struct {
	Schema  string `yaml:"schema"`
	Sources []struct {
		URL       string `yaml:"url"`
		Retrieved string `yaml:"retrieved"`
		For       string `yaml:"for"`
		Quote     string `yaml:"quote"`
	} `yaml:"sources"`
	Types map[string]azapiType `yaml:"types"`
}

// azapiType is an Azure type: the azurerm type that makes the same thing, and
// where the body states each attribute of it that a price reads.
type azapiType struct {
	As       string                  `yaml:"as"`
	Settings map[string]azapiSetting `yaml:"settings"`
	// Ignores are the attributes a mapping reads that the settings leave
	// out, each with the reason.
	Ignores map[string]string `yaml:"ignores"`
}

// azapiSetting is one attribute of the azurerm type.
type azapiSetting struct {
	// From is the property of the body that states it, as sku.name, or a
	// property of each item of a list, as properties.connections[].id, of
	// which only the resource it refers to is read. Parent says it is the
	// resource's parent_id instead.
	From   string `yaml:"from"`
	Parent bool   `yaml:"parent"`
	// To is the azurerm type of the resource it refers to.
	To string `yaml:"to"`
	// Match takes a part of a text, the one the expression groups. A text it
	// does not match leaves the attribute unset.
	Match string `yaml:"match"`
	// Words are the texts the property takes, as the mapping writes them.
	// Azure reads them in any case.
	Words []string `yaml:"words"`
	// On is the text that turns on what the attribute says with true.
	On string `yaml:"on"`
	// Unset is the number that says the same as to leave the property out.
	Unset json.Number `yaml:"unset"`
	// Default is what Azure takes when the body does not state the property,
	// and Needs says that no price is told without it.
	Default any  `yaml:"default"`
	Needs   bool `yaml:"needs"`

	match *regexp.Regexp
}

// azapiSchema is the version of the format of AzapiTypes.
const azapiSchema = "costroid.azapi/v1"

// azapiTypes reads AzapiTypes once: only a plan with a resource of the azapi
// provider needs it. The types are by their names in lower case, as Azure
// reads a type in any case.
var azapiTypes = sync.OnceValues(func() (map[string]azapiType, error) {
	text, err := fs.ReadFile(mappings.Files, AzapiTypes)
	if err != nil {
		return nil, err
	}
	return readAzapi(text)
})

// readAzapi reads and checks the file AzapiTypes names.
func readAzapi(text []byte) (map[string]azapiType, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	decoder.KnownFields(true)
	var file azapiFile
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("%s: %w", AzapiTypes, err)
	}
	if file.Schema != azapiSchema {
		return nil, fmt.Errorf("%s: schema is %q, and this release reads %s", AzapiTypes, file.Schema, azapiSchema)
	}
	types := make(map[string]azapiType, len(file.Types))
	for name, of := range file.Types {
		fail := func(format string, args ...any) error {
			return fmt.Errorf("%s: %s: %s", AzapiTypes, name, fmt.Sprintf(format, args...))
		}
		if !azureType.MatchString(name) || !strings.HasPrefix(of.As, "azurerm_") {
			return nil, fail("needs the form of an Azure type and the azurerm type that makes the same thing")
		}
		for attribute, setting := range of.Settings {
			if setting.Parent == (setting.From != "") {
				return nil, fail("%s needs one of from and parent", attribute)
			}
			if setting.Match != "" {
				match, err := regexp.Compile(setting.Match)
				if err != nil || match.NumSubexp() != 1 {
					return nil, fail("%s: match needs an expression with one group", attribute)
				}
				setting.match = match
				of.Settings[attribute] = setting
			}
			if n, isNumber := setting.Default.(int); isNumber {
				setting.Default = json.Number(fmt.Sprint(n))
				of.Settings[attribute] = setting
			}
		}
		lower := strings.ToLower(name)
		if _, twice := types[lower]; twice {
			return nil, fail("is listed twice")
		}
		types[lower] = of
	}
	return types, nil
}

// azureType is the form of an Azure resource type, a namespace and at least
// one type under it.
var azureType = regexp.MustCompile(`^[A-Za-z0-9]+(\.[A-Za-z0-9]+)+(/[A-Za-z0-9]+)+$`)

// fromAzapi turns a resource of the azapi provider into the azurerm resource that
// makes the same thing, so that one mapping prices both: its type, its
// provider and the attributes a price reads, each from the property of the
// body that states it. An Azure type with no such type takes its own name for
// its type and keeps its attributes. The version in the type is not read.
func (r *Resource) fromAzapi() error {
	r.Provider = Azapi
	object := r.side()
	value, err := object.Get("type")
	stated, _ := value.Raw.(string)
	name, _, _ := strings.Cut(stated, "@")
	if err != nil || value.State != Known || !azureType.MatchString(name) {
		return nil
	}
	types, err := azapiTypes()
	if err != nil {
		return err
	}
	r.Azure = &Azure{Type: name, body: bodyOf(object), later: map[string]bool{}, given: map[string]bool{}}
	of, listed := types[strings.ToLower(name)]
	if listed {
		r.Azure.As = of.As
	}
	change := r.Type
	if change != azapiResource {
		r.Azure.Acts = change == AzapiAction && !updates(object)
		r.Azure.Sets = changedBy(object, of)
	}
	if !listed {
		if change == azapiResource {
			r.Type = name
		}
		r.Before, r.After = withBody(r.Before), withBody(r.After)
		return nil
	}
	if !r.Creates() {
		r.Before, r.Azure.UntoldBefore = r.Azure.translate(r.Before, of)
	}
	if !r.Deletes() {
		clear(r.Azure.later)
		clear(r.Azure.given)
		r.After, r.Azure.UntoldAfter = r.Azure.translate(r.After, of)
	}
	if change == azapiResource {
		r.Type, r.Provider = of.As, azurerm
	}
	return nil
}

// updates says an action is an update of the resource, by the method of its
// call to Azure's API.
func updates(object Object) bool {
	method, err := object.Get("method")
	return err == nil && (method.Raw == "PATCH" || method.Raw == "PUT")
}

// changedBy answers the properties a price reads that the body of a resource
// changing another sets, or the part of the body that holds them, when only
// the apply tells it.
func changedBy(object Object, of azapiType) []string {
	body := bodyOf(object)
	var sets []string
	for _, attribute := range slices.Sorted(maps.Keys(of.Settings)) {
		setting := of.Settings[attribute]
		if setting.From == "" {
			continue
		}
		value, above := body.property(setting.From)
		switch {
		case above != "":
			return []string{above}
		case value.State != Null && !slices.Contains(sets, "body."+setting.From):
			sets = append(sets, "body."+setting.From)
		}
	}
	return sets
}

// bodyOf is the body of a resource of the azapi provider: an object, or the
// JSON text of one, as the provider's first major version took it.
func bodyOf(object Object) Object {
	body := Object{
		value: descend(object.value, step{key: "body"}), unknown: descend(object.unknown, step{key: "body"}),
		sensitive: descend(object.sensitive, step{key: "body"}),
	}
	if text, isText := body.value.(string); isText {
		decoder := json.NewDecoder(strings.NewReader(text))
		decoder.UseNumber()
		var value any
		if decoder.Decode(&value) == nil {
			body.value = value
		}
	}
	return body
}

// withBody answers the attributes with the body as an object, where it was the
// JSON text of one.
func withBody(object Object) Object {
	attributes, _ := object.value.(map[string]any)
	if _, isText := attributes["body"].(string); isText {
		attributes = maps.Clone(attributes)
		attributes["body"] = bodyOf(object).value
		object.value = attributes
	}
	return object
}

// property reads the property of a body at path, as properties.sku.name. above
// is the part of the body that holds it, when that whole part is not known
// until the apply, so that nobody knows whether the property is set.
func (o Object) property(path string) (v Value, above string) {
	value, unknown, sensitive := o.value, o.unknown, o.sensitive
	steps := strings.Split(path, ".")
	for n, name := range steps {
		if unknown == true {
			if n == 0 {
				return Value{State: Unknown}, "body"
			}
			return Value{State: Unknown}, "body." + strings.Join(steps[:n], ".")
		}
		hidden := sensitive == true
		value, unknown, sensitive = member(value, name), member(unknown, name), member(sensitive, name)
		if hidden {
			sensitive = true
		}
	}
	switch {
	case unknown == true:
		return Value{State: Unknown, Sensitive: marked(sensitive)}, ""
	case value == nil:
		return Value{State: Null}, ""
	}
	return Value{State: Known, Raw: value, Sensitive: marked(sensitive)}, ""
}

// member is the property of an object, whose name Azure reads in any case.
func member(value any, name string) any {
	m, _ := value.(map[string]any)
	if v, ok := m[name]; ok {
		return v
	}
	for _, key := range slices.Sorted(maps.Keys(m)) {
		if strings.EqualFold(key, name) {
			return m[key]
		}
	}
	return nil
}

// plainText is a value that may be printed in a sentence.
var plainText = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// translate answers the azurerm attributes of one side of the resource, and
// why they do not tell a price, when they do not.
func (a *Azure) translate(object Object, of azapiType) (Object, string) {
	if object.value == nil && object.unknown == nil {
		return object, ""
	}
	body := bodyOf(object)
	value, unknown, sensitive := map[string]any{}, map[string]any{}, map[string]any{}
	put := func(name string, v Value) {
		switch v.State {
		case Known:
			place(value, name, v.Raw)
		case Unknown:
			place(unknown, name, true)
		case Null:
			return
		}
		if v.Sensitive {
			place(sensitive, name, true)
		}
	}
	for _, name := range []string{"id", "name", "location", "tags"} {
		v, _ := object.property(name)
		if own, _ := body.property(name); name == "location" && v.State != Known && own.State == Known {
			v = own
		}
		put(name, v)
	}
	untold := ""
	tell := func(format string, args ...any) {
		if untold == "" {
			untold = fmt.Sprintf(format, args...)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(of.Settings)) {
		setting := of.Settings[name]
		if setting.Parent {
			v, _ := object.property("parent_id")
			put(name, v)
			a.mark(name, v)
			continue
		}
		if strings.Contains(setting.From, "[]") {
			continue
		}
		v, above := body.property(setting.From)
		if above != "" && setting.To != "" {
			// The configuration may still tell which resource it names.
			a.mark(name, v)
			put(name, v)
			continue
		}
		if above != "" {
			tell("%s is not known until the apply, and the price depends on it", above)
			continue
		}
		if err := setting.read(&v); err != nil {
			tell("%v", err)
			continue
		}
		if v.State == Unknown && setting.Needs {
			tell("body.%s is not known until the apply, and the price depends on it", setting.From)
		}
		if v.State == Null {
			if setting.Needs {
				tell("body.%s is not stated, and the price depends on it", setting.From)
			}
			if setting.Default == nil {
				continue
			}
			v = Value{State: Known, Raw: setting.Default}
		} else {
			a.mark(name, v)
		}
		put(name, v)
	}
	return Object{value: value, unknown: unknown, sensitive: sensitive}, untold
}

// place sets an attribute, which may be one of the first instance of a block,
// as capture_description[0].enabled.
func place(attributes map[string]any, name string, value any) {
	block, inner, nested := strings.Cut(name, "[0].")
	if !nested {
		attributes[name] = value
		return
	}
	instances, _ := attributes[block].([]any)
	if len(instances) == 0 {
		instances = []any{map[string]any{}}
		attributes[block] = instances
	}
	if of, ok := instances[0].(map[string]any); ok {
		place(of, inner, value)
	}
}

// items counts the items of a list of the body that state a property, as
// properties.connections[].id. One of a list or an item the plan does not
// know counts.
func (o Object) items(path string) int {
	at, inner, _ := strings.Cut(path, "[].")
	whole, above := o.property(at)
	if whole.State == Unknown || above != "" {
		return 1
	}
	list := o
	for _, name := range strings.Split(at, ".") {
		list = Object{value: member(list.value, name), unknown: member(list.unknown, name)}
	}
	n := 0
	values, _ := list.value.([]any)
	for index := range values {
		item := Object{value: values[index], unknown: descend(list.unknown, step{index: index})}
		if v, _ := item.property(inner); v.State != Null {
			n++
		}
	}
	return n
}

// mark notes that the resource gives the attribute a value, or one only the
// apply tells.
func (a *Azure) mark(name string, v Value) {
	a.given[name] = v.State != Null
	a.later[name] = v.State == Unknown
}

// read turns the property's value into the attribute's.
func (s azapiSetting) read(v *Value) error {
	if n, isNumber := v.Raw.(json.Number); isNumber && s.Unset != "" && n == s.Unset {
		*v = Value{State: Null}
		return nil
	}
	text, isText := v.Raw.(string)
	if v.State != Known || !isText {
		return nil
	}
	if s.On != "" {
		v.Raw = strings.EqualFold(text, s.On)
		return nil
	}
	if len(s.Words) > 0 {
		n := slices.IndexFunc(s.Words, func(word string) bool { return strings.EqualFold(word, text) })
		if n < 0 {
			return s.unread(*v, text)
		}
		text = s.Words[n]
	}
	if s.match != nil {
		found := s.match.FindStringSubmatch(text)
		switch {
		case found != nil && found[1] != "":
			text = found[1]
		case s.Needs:
			return s.unread(*v, text)
		default:
			*v = Value{State: Null}
			return nil
		}
	}
	v.Raw = text
	return nil
}

// unread says the property has a text this release does not know, and which
// one, when it may be told.
func (s azapiSetting) unread(v Value, text string) error {
	if v.Sensitive || !plainText.MatchString(text) {
		return fmt.Errorf("body.%s has a value this release does not read", s.From)
	}
	return fmt.Errorf("body.%s is %s, which this release does not read", s.From, text)
}

// ofAzapi says the resource is one of the azapi provider's this package reads.
func (r *Resource) ofAzapi() bool {
	return strings.EqualFold(r.Provider, Azapi) && slices.Contains([]string{azapiResource, AzapiUpdate, AzapiAction}, r.Type)
}

// linkAzapi gives each translated resource the references of the azurerm
// attributes. A configuration states what the whole body refers to, not
// which property does, so a property's reference is the one that names a
// resource of the type the property takes; and nothing when a part of the
// body refers to a value the plan does not resolve.
func (p *Plan) linkAzapi() error {
	types, err := azapiTypes()
	if err != nil {
		return err
	}
	for _, r := range p.Resources {
		if r.Azure == nil || r.Provider != azurerm {
			continue
		}
		own := p.references[r.configAddress]
		if own == nil {
			continue
		}
		for name, setting := range types[strings.ToLower(r.Azure.Type)].Settings {
			var refs []string
			switch {
			case setting.Parent:
				refs = own["parent_id"]
			case setting.To != "":
				refs = p.naming(r, p.parents(r, own["body"]), setting.To)
			}
			if len(refs) == 0 {
				continue
			}
			if !strings.Contains(setting.From, "[].") {
				own[name] = refs
				continue
			}
			if r.Azure.blocks == nil {
				r.Azure.blocks = map[string][][]string{}
			}
			key := strings.ReplaceAll(name, "[].", ".")
			for range r.Azure.body.items(setting.From) {
				r.Azure.blocks[key] = append(r.Azure.blocks[key], refs)
			}
		}
	}
	return nil
}

// parents replaces a reference to the parent_id of another azapi resource of
// the module by what that parent_id refers to, as the reverse of a peering
// names the network its first half is of.
func (p *Plan) parents(r Resource, refs []string) []string {
	prefix := strings.TrimSuffix(r.configAddress, configName(r.configAddress))
	var out []string
	for _, ref := range refs {
		other, isParent := strings.CutSuffix(ref, ".parent_id")
		if !isParent || !strings.HasPrefix(ref, azapiResource+".") {
			out = append(out, ref)
			continue
		}
		out = append(out, p.references[prefix+configAddress(other)]["parent_id"]...)
	}
	// Terraform lists the resource of such a reference beside it.
	return slices.DeleteFunc(out, func(ref string) bool {
		return slices.Contains(refs, ref+".parent_id") ||
			slices.ContainsFunc(refs, func(full string) bool {
				return strings.HasSuffix(full, ".parent_id") && configAddress(full) == ref+".parent_id"
			})
	})
}

// naming answers those of refs that name a resource of resourceType, with
// the references that pick its instance. All of refs are answered when one of
// them is not resolved, so that no reader takes the others for the whole.
func (p *Plan) naming(r Resource, refs []string, resourceType string) []string {
	prefix := strings.TrimSuffix(r.configAddress, configName(r.configAddress))
	var named, picks []string
	for _, ref := range refs {
		if strings.HasPrefix(ref, "each.") || strings.HasPrefix(ref, "count.") {
			picks = append(picks, ref)
			continue
		}
		targets, ok := p.follow(prefix, []string{ref}, 0)
		if !ok {
			return refs
		}
		if slices.ContainsFunc(targets, func(t target) bool {
			return slices.ContainsFunc(p.configuredAt[t.address], func(other Resource) bool { return other.Type == resourceType })
		}) {
			named = append(named, ref)
		}
	}
	if len(named) == 0 {
		return nil
	}
	return append(named, picks...)
}
