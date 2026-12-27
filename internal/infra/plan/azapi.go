package plan

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math/big"
	"path"
	"reflect"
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
	// As is the azurerm type that makes the same thing, or Type when azurerm
	// has none and a mapping of Azure's own prices it, and empty when
	// AzapiTypes lists neither. The attributes of the Resource are then those
	// of As.
	As string
	Body
	// Sets are the properties a price reads that a resource changing another
	// sets, and Acts says it does something else to it, as start it. Asks says
	// it is an action that changes nothing a price could read.
	Sets       []string
	Acts, Asks bool

	// blocks are what each instance of a block's attribute refers to, by the
	// block's name and the attribute's, as Plan.blocks holds them.
	blocks map[string][][]string

	// body is the body after the change, or before one that deletes it.
	body Object
	// later are the attributes whose value the body gives and only the apply
	// tells, and given those the body gives any value.
	later, given map[string]bool
	// ofParent are the attributes that are those of the resource's parent.
	ofParent map[string]bool
}

// Body is what the body of a resource states beside the attributes of the
// type a mapping prices: the body of a call to Azure's API, or the
// properties of a CloudFormation resource.
type Body struct {
	// UnreadBefore and UnreadAfter are the parts of the body of that side that
	// cost money and that no attribute states.
	UnreadBefore, UnreadAfter []Part
	// UntoldBefore and UntoldAfter, when set, say why the attributes of that
	// side do not tell a price: a part of the body that is not known until
	// the apply, or one the body leaves out.
	UntoldBefore, UntoldAfter string
	// Notes are facts about the change that no attribute states.
	Notes []Part

	// before and after count, by the type a mapping reads, what each side's
	// body holds that Terraform makes as resources of their own.
	before, after map[string]held
	// at is the property of the body that states each attribute, and settings
	// say where one would be that it does not have.
	at       map[string]string
	settings map[string]azapiSetting
	// attributes are those of a type of Pulumi's made from one of Terraform's.
	attributes *attributeNode
}

// held is a count that is not known when only the apply tells its list.
type held struct {
	count   int
	unknown bool
}

// Property is the place in the body of the property that states an attribute
// a mapping reads, as body.sku.name, and empty for one it does not state.
func (b *Body) Property(attribute string) string {
	if b.attributes != nil {
		return b.attributes.shown(attribute)
	}
	if at := b.at[attribute]; at != "" || b.settings == nil {
		return at
	}
	return propertyIn(b.settings, propertiesOf, indexes.ReplaceAllString(attribute, ""))
}

// propertyIn answers where the settings would state the attribute at key, key
// without the indexes of its blocks, for one of a block the body does not
// have.
func propertyIn(settings map[string]azapiSetting, path, key string) string {
	for _, name := range slices.Sorted(maps.Keys(settings)) {
		setting, plain := settings[name], indexes.ReplaceAllString(name, "")
		if setting.From == "" {
			continue
		}
		at := path + "." + setting.From
		if plain == key {
			return at
		}
		if inner, ok := strings.CutPrefix(key, plain+"."); ok && setting.Items != nil {
			if found := propertyIn(setting.Items, at, inner); found != "" {
				return found
			}
		}
	}
	return ""
}

// Part is a part of a body no price is told for, and why.
type Part struct {
	Name, Reason string
}

// azapiFile is the file AzapiTypes names.
type azapiFile struct {
	Schema  string `yaml:"schema"`
	Sources []struct {
		URL       string `yaml:"url"`
		Retrieved string `yaml:"retrieved"`
		For       string `yaml:"for"`
		Quote     string `yaml:"quote"`
		SHA256    string `yaml:"sha256"`
	} `yaml:"sources"`
	Types map[string]azapiType `yaml:"types"`
}

// azapiType is an Azure type: the azurerm type that makes the same thing, or
// itself when none does, and where the body states each attribute of it that a
// price reads.
type azapiType struct {
	As string `yaml:"as"`
	// Kinds are the azurerm types of an Azure type that makes what several
	// do, as a virtual machine with Linux or Windows. The first whose body it
	// is makes the same thing.
	Kinds []azapiKind `yaml:"kinds"`
	// Else is what a body that is none of the kinds does not tell, when more
	// than one property tells the kind.
	Else     string                  `yaml:"else"`
	Settings map[string]azapiSetting `yaml:"settings"`
	// Ignores are the attributes a mapping reads that the settings leave
	// out, each with the reason.
	Ignores map[string]string `yaml:"ignores"`
	Unread  []azapiUnread     `yaml:"unread"`
	// Here is a list of the body with an object for each Region, whose own
	// Region's one a setting reads as Here and the others as the list.
	Here string `yaml:"here"`
	// Holds are the lists of the body whose items azurerm makes as resources
	// of their own, which refer to this one, as the rules of a load balancer:
	// by the type of those, the property. An object is one of them.
	Holds map[string]string `yaml:"holds"`
	// Also are the objects of the body that Terraform makes as resources of
	// their own and a mapping prices, as a bucket's transfer acceleration, by
	// the property that holds one or a list of them.
	Also map[string]azapiType `yaml:"also"`

	name string
}

// azapiKind is an azurerm type and what a body states that makes one, or the
// reason such a body does not say which type it is.
type azapiKind struct {
	As     string    `yaml:"as"`
	When   azapiWhen `yaml:"when"`
	Reason string    `yaml:"reason"`
}

// azapiWhen are properties of a body, each with what it says.
type azapiWhen map[string]azapiSays

// azapiSays is what a property says: "stated", "not stated", a list of texts
// one of which it has, in any case, or under "not" the texts it has none of,
// as when it is not stated.
type azapiSays struct {
	stated bool
	words  []string
	not    bool
}

func (s *azapiSays) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.SequenceNode {
		s.stated = true
		return node.Decode(&s.words)
	}
	if node.Kind == yaml.MappingNode && len(node.Content) == 2 && node.Content[0].Value == "not" {
		s.not = true
		return node.Content[1].Decode(&s.words)
	}
	if node.Value != "stated" && node.Value != "not stated" {
		return fmt.Errorf("line %d: %q is not stated, not stated or a list of texts", node.Line, node.Value)
	}
	s.stated = node.Value == "stated"
	return nil
}

// of says the property has a value that says so.
func (s azapiSays) of(v Value) bool {
	if s.not {
		s.not, s.stated = false, true
		return !s.of(v)
	}
	return v.stated() == s.stated && (len(s.words) == 0 ||
		slices.ContainsFunc(s.words, func(word string) bool { return strings.EqualFold(word, fmt.Sprint(v.Raw)) }))
}

// azapiUnread is a part of a body that costs money and that no attribute of
// the azurerm type states. With no name it is a body whose price as a whole
// this release does not know.
type azapiUnread struct {
	Name string    `yaml:"name"`
	When azapiWhen `yaml:"when"`
	// From is a list of the body, of which an item past the first After is
	// such a part unless it states the property Unless.
	From   string `yaml:"from"`
	After  int    `yaml:"after"`
	Unless string `yaml:"unless"`
	Reason string `yaml:"reason"`
}

// azapiSetting is one attribute of the azurerm type.
type azapiSetting struct {
	// From is the property of the body that states it, as sku.name, or a
	// property of each item of a list, as properties.connections[].id, of
	// which only the resource it refers to is read. Parent says it is the
	// resource's parent_id instead, and Of that it is the same attribute of the
	// parent, which the attribute Of names: a container's account is that of
	// its database. With To it is the nearest resource of those types the
	// resource is a part of: a share's account is that of its file service.
	From   string `yaml:"from"`
	Parent bool   `yaml:"parent"`
	Of     string `yaml:"of"`
	// Or are the properties that state it when From does not, and Unless
	// those with which From says something else.
	Or     []string `yaml:"or"`
	Unless []string `yaml:"unless"`
	// To are the azurerm types of the resource it refers to.
	To oneOrMore `yaml:"to"`
	// Items says the attribute is a block, with an instance for the object
	// the property is, or for each item of its list. They are the settings of
	// an instance, whose properties are the object's. A property that is false
	// is no instance. Where are what an item of the list says that is one, and
	// ByKey says the property is an object that holds the items by a key of
	// theirs, as the settings of each route.
	Items map[string]azapiSetting `yaml:"items"`
	Where azapiWhen               `yaml:"where"`
	ByKey bool                    `yaml:"by_key"`
	// Match takes a part of a text, the one the expression groups. A text it
	// does not match leaves the attribute unset.
	Match string `yaml:"match"`
	// Words are the texts the property takes, as the mapping writes them.
	// Azure reads them in any case.
	Words []string `yaml:"words"`
	// Prefix and Suffix are properties whose texts an underscore joins to
	// this one.
	Prefix *azapiPart `yaml:"prefix"`
	Suffix *azapiPart `yaml:"suffix"`
	// Means are the texts the property takes, or a yes and a no, and what the
	// mapping writes for each. Azure reads them in any case. Rest says a text
	// it leaves out stays as it is.
	Means map[string]string `yaml:"means"`
	Rest  bool              `yaml:"rest"`
	// Times and Per multiply and divide a number, to change its unit.
	Times int64 `yaml:"times"`
	Per   int64 `yaml:"per"`
	// Number says the property is the text of a number.
	Number bool `yaml:"number"`
	// On is the text that turns on what the attribute says with true.
	On string `yaml:"on"`
	// Unset is the number or the text that says the same as to leave the
	// property out.
	Unset string `yaml:"unset"`
	// Which are, by the texts the attribute takes, the properties of which the
	// one that is stated says that text.
	Which map[string]oneOrMore `yaml:"which"`
	// Default is what Azure takes when the body does not state the property,
	// and Needs says that no price is told without it.
	Default any  `yaml:"default"`
	Needs   bool `yaml:"needs"`
	// Later says that a value of its own stands for one the body leaves out,
	// and that only the deployment tells it.
	Later bool `yaml:"later"`
	// New is what AWS takes for a resource the change makes, where one that is
	// there already keeps what it has. It is of the resource, not of a block.
	New any `yaml:"new"`

	match *regexp.Regexp
	// kind is what the attribute takes, "number", "bool" or "string", where
	// the body may write one as another.
	kind string
}

// settingKeys are the keys of a setting.
var settingKeys = func() (keys []string) {
	for field := range reflect.TypeFor[azapiSetting]().Fields() {
		if key := field.Tag.Get("yaml"); key != "" {
			keys = append(keys, key)
		}
	}
	return keys
}()

// UnmarshalYAML reads a setting, or the text that is its From alone.
func (s *azapiSetting) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		s.From = node.Value
		return nil
	}
	for n := 0; n+1 < len(node.Content); n += 2 {
		if key := node.Content[n]; !slices.Contains(settingKeys, key.Value) {
			return fmt.Errorf("line %d: field %s not found in a setting", key.Line, key.Value)
		}
	}
	type fields azapiSetting
	return node.Decode((*fields)(s))
}

// azapiPart is a property joined to another's text.
type azapiPart struct {
	From string `yaml:"from"`
	// To is an expression: a text it does not match is whole without From.
	To string `yaml:"to"`
	// Means are the texts to join, by the property's, when those are others.
	Means map[string]string `yaml:"means"`

	to *regexp.Regexp
}

// oneOrMore is a text, or a list of them.
type oneOrMore []string

func (o *oneOrMore) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		*o = oneOrMore{node.Value}
		return nil
	}
	return node.Decode((*[]string)(o))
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
	return readTypes(text, AzapiTypes, azapiSchema, azureType, "azurerm_")
}

// readTypes reads and checks a file that says which type of Terraform a type
// of another form is: its name, the schema it states, the form of its types
// and the start of Terraform's.
func readTypes(text []byte, file, schema string, form *regexp.Regexp, prefix string) (map[string]azapiType, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	decoder.KnownFields(true)
	var read azapiFile
	if err := decoder.Decode(&read); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if read.Schema != schema {
		return nil, fmt.Errorf("%s: schema is %q, and this release reads %s", file, read.Schema, schema)
	}
	types := make(map[string]azapiType, len(read.Types))
	for name, of := range read.Types {
		of.name = name
		if err := of.check(prefix); err != nil {
			return nil, fmt.Errorf("%s: %s: %w", file, name, err)
		}
		if !form.MatchString(name) {
			return nil, fmt.Errorf("%s: %s: needs the form of a type", file, name)
		}
		lower := strings.ToLower(name)
		if _, twice := types[lower]; twice {
			return nil, fmt.Errorf("%s: %s: is listed twice", file, name)
		}
		types[lower] = of
	}
	return types, nil
}

// check checks a type, or an object of one that Terraform makes as a resource
// of its own. prefix is the start of Terraform's types.
func (t azapiType) check(prefix string) error {
	kinds := make([]string, 0, len(t.Kinds)+1)
	for _, kind := range t.Kinds {
		if kind.As != "" {
			kinds = append(kinds, kind.As)
		}
		if len(kind.When) == 0 || (kind.As == "") == (kind.Reason == "") {
			return errors.New("a kind needs what a body states that makes one, and a type or a reason")
		}
	}
	if len(kinds) == 0 {
		kinds = append(kinds, t.As)
	} else if t.As != "" {
		return errors.New("needs one of as and kinds")
	}
	if slices.ContainsFunc(kinds, func(kind string) bool {
		return !strings.HasPrefix(kind, prefix) && (kind == "" || kind != t.name)
	}) {
		return fmt.Errorf("needs the %s type that makes the same thing, or its own name when none does", strings.TrimSuffix(prefix, "_"))
	}
	if (len(t.telling()) > 1) != (t.Else != "") {
		return errors.New("needs what a body of no kind does not tell when more than one property tells the kind, and only then")
	}
	if err := checkSettings(t.Settings); err != nil {
		return err
	}
	for _, part := range t.Unread {
		if part.Reason == "" || part.From == "" && len(part.When) == 0 || part.Name == "" && part.From != "" {
			return errors.New("a part that is not read needs a reason, and a list or what the body states, and one of a list a name")
		}
	}
	for property, own := range t.Also {
		if err := own.check(prefix); err != nil {
			return fmt.Errorf("%s: %w", property, err)
		}
	}
	return nil
}

// checkSettings checks the settings of a type or of a block, and readies each
// to read its property.
func checkSettings(settings map[string]azapiSetting) error {
	for attribute, setting := range settings {
		if setting.Parent == (setting.From != "") && (setting.Parent || setting.Default == nil && setting.Which == nil) {
			return fmt.Errorf("%s needs one of from and parent, or a default or which alone", attribute)
		}
		if of := settings[setting.Of]; setting.Of != "" && (!setting.Parent || !of.Parent || of.Of != "") {
			return fmt.Errorf("%s: of needs parent, and the attribute that is the parent", attribute)
		}
		if setting.Match != "" {
			match, err := regexp.Compile(setting.Match)
			if err != nil || match.NumSubexp() != 1 {
				return fmt.Errorf("%s: match needs an expression with one group", attribute)
			}
			setting.match = match
		}
		if n, isNumber := setting.Default.(int); isNumber {
			setting.Default = json.Number(fmt.Sprint(n))
		}
		if n, isNumber := setting.New.(int); isNumber {
			setting.New = json.Number(fmt.Sprint(n))
		}
		for _, part := range []*azapiPart{setting.Prefix, setting.Suffix} {
			if part == nil {
				continue
			}
			to, err := regexp.Compile(part.To)
			if err != nil || part.From == "" {
				return fmt.Errorf("%s: a prefix or a suffix needs a from, and an expression in to", attribute)
			}
			part.to = to
		}
		if setting.Times < 0 || setting.Per < 0 {
			return fmt.Errorf("%s: times and per need a number over 0", attribute)
		}
		if (len(setting.Where) > 0 || setting.ByKey) && setting.Items == nil {
			return fmt.Errorf("%s: where and by_key need items", attribute)
		}
		if err := checkSettings(setting.Items); err != nil {
			return fmt.Errorf("%s: %w", attribute, err)
		}
		settings[attribute] = setting
	}
	return nil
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
	r.Azure = &Azure{Type: name, body: bodyOf(object), later: map[string]bool{}, given: map[string]bool{}, ofParent: map[string]bool{}, Body: Body{at: map[string]string{}}}
	of, listed := types[strings.ToLower(name)]
	unkind := ""
	if listed {
		r.Azure.As, unkind = of.kind(r.Azure.body)
	}
	change := r.Type
	if change != azapiResource {
		if r.Azure.Asks = change == AzapiAction && asks(object); !r.Azure.Asks {
			r.Azure.Acts = change == AzapiAction && !updates(object)
			r.Azure.Sets = changedBy(object, of)
		}
	}
	if !listed {
		if change == azapiResource {
			r.Type = name
		}
		r.Before, r.After = withBody(r.Before), withBody(r.After)
		return nil
	}
	if !r.Creates() {
		before := r.Before
		r.Azure.before = of.holds(bodyOf(before))
		was, unkindBefore := of.kind(bodyOf(before))
		if unkindBefore == "" && unkind == "" && was != r.Azure.As {
			unkindBefore = otherKind
		}
		r.Before, r.Azure.UntoldBefore = r.Azure.translate(r.Before, of)
		r.Azure.UntoldBefore = cmp.Or(unkindBefore, r.Azure.UntoldBefore)
		r.Azure.UnreadBefore, _ = of.parts(bodyOf(before))
	}
	if !r.Deletes() {
		clear(r.Azure.later)
		clear(r.Azure.given)
		r.Azure.after = of.holds(bodyOf(object))
		r.After, r.Azure.UntoldAfter = r.Azure.translate(r.After, of)
		r.Azure.UntoldAfter = cmp.Or(unkind, r.Azure.UntoldAfter)
		r.Azure.UnreadAfter, _ = of.parts(bodyOf(object))
	}
	if change == azapiResource {
		r.Type, r.Provider = r.Azure.As, azurerm
	}
	return nil
}

// otherKind is why a resource that a change makes another kind of, as a virtual
// machine that ran Windows and runs Linux, has no price.
const otherKind = "the change makes it another kind of resource, and the two are not compared yet"

// kind answers the azurerm type that makes what the body says, and why it is
// not told when no kind is the body's. It then answers one of them, whose
// mapping the resource waits for.
func (t azapiType) kind(body Object) (as, untold string) {
	if len(t.Kinds) == 0 {
		return t.As, ""
	}
	first := t.makes()[0]
	for _, kind := range t.Kinds {
		holds, waits := kind.When.holds(body)
		if waits != "" {
			return first, waits + " is not known until the apply, and the price depends on it"
		}
		if holds {
			return cmp.Or(kind.As, first), kind.Reason
		}
	}
	return first, cmp.Or(t.Else, "body."+t.telling()[0]+" is not stated") + ", and the price depends on it"
}

// makes answers the types of Terraform that make the same thing.
func (t azapiType) makes() []string {
	if t.As != "" {
		return []string{t.As}
	}
	var all []string
	for _, kind := range t.Kinds {
		if kind.As != "" && !slices.Contains(all, kind.As) {
			all = append(all, kind.As)
		}
	}
	return all
}

// telling are the properties that tell which kind a body is.
func (t azapiType) telling() []string {
	tells := map[string]bool{}
	for _, kind := range t.Kinds {
		for property := range kind.When {
			tells[property] = true
		}
	}
	return slices.Sorted(maps.Keys(tells))
}

// holds says the body is one the conditions are of. waits is the property, or
// the part of the body above it, that only the apply tells, when no other
// condition fails.
func (w azapiWhen) holds(body Object) (holds bool, waits string) {
	for _, path := range slices.Sorted(maps.Keys(w)) {
		v, above := body.property(path)
		switch {
		case above != "" || v.State == Unknown && !(body.ofStack && len(w[path].words) == 0):
			waits = cmp.Or(waits, above, "body."+path)
		case !w[path].of(v):
			return false, ""
		}
	}
	return waits == "", waits
}

// holds counts what the body holds that azurerm makes as resources of their
// own.
func (t azapiType) holds(body Object) map[string]held {
	counts := map[string]held{}
	for kind, path := range t.Holds {
		v, _ := body.property(path)
		items, isList := v.Raw.([]any)
		count := len(items)
		if !isList && v.State == Known {
			count = 1
		}
		counts[kind] = held{count: count, unknown: v.State == Unknown}
	}
	return counts
}

// stated says a body gives the property something: a list with no item and an
// empty text say nothing.
func (v Value) stated() bool {
	items, isList := v.Raw.([]any)
	return v.State == Unknown || v.State == Known && v.Raw != "" && !(isList && len(items) == 0)
}

// parts answers the parts of the body that are not read, and why its price
// is not told, when a part is the whole.
func (t azapiType) parts(body Object) (parts []Part, untold string) {
	for _, unread := range t.Unread {
		holds, waits := unread.When.holds(body)
		if unread.From != "" && (holds || waits != "") {
			var above string
			holds, above = body.others(unread)
			waits = cmp.Or(waits, above)
		}
		reason := unread.Reason
		switch {
		case waits != "":
			reason = waits + " is not known until the apply. " + reason
		case !holds:
			continue
		}
		if unread.Name == "" {
			untold = cmp.Or(untold, reason)
			continue
		}
		parts = append(parts, Part{Name: unread.Name, Reason: reason})
	}
	return parts, untold
}

// others says a list of the body has an item that is not read. waits is the
// list, or the part of the body above it, that only the apply tells.
func (o Object) others(unread azapiUnread) (other bool, waits string) {
	list, above := o.part(unread.From)
	if above != "" || list.unknown == true {
		return false, cmp.Or(above, "body."+unread.From)
	}
	items, _ := list.value.([]any)
	for index := unread.After; index < len(items); index++ {
		item := Object{value: items[index], unknown: descend(list.unknown, step{index: index}), flat: o.flat}
		if v, _ := item.property(unread.Unless); unread.Unless == "" || !v.stated() {
			return true, ""
		}
	}
	return false, ""
}

// updates says an action is an update of the resource, by the method of its
// call to Azure's API.
func updates(object Object) bool {
	method, err := object.Get("method")
	return err == nil && (method.Raw == "PATCH" || method.Raw == "PUT")
}

// asks says an action reads what Azure holds, as the keys of a storage account
// or the credentials of a cluster, registers a provider of resources with the
// subscription, or makes the keys of an SSH public key resource.
func asks(object Object) bool {
	stated, err := object.Get("action")
	action, _ := stated.Raw.(string)
	action = strings.ToLower(path.Base(action))
	return err == nil && !updates(object) && (action == "register" || action == "generatekeypair" || strings.HasPrefix(action, "list"))
}

// changedBy answers the properties a price reads that the body of a resource
// changing another sets, or the part of the body that holds them, when only
// the apply tells it.
func changedBy(object Object, of azapiType) []string {
	body := bodyOf(object)
	var paths, sets []string
	for _, attribute := range slices.Sorted(maps.Keys(of.Settings)) {
		setting := of.Settings[attribute]
		if setting.From == "" {
			continue
		}
		paths = append(append(paths, setting.From), setting.Or...)
		for _, part := range []*azapiPart{setting.Prefix, setting.Suffix} {
			if part != nil {
				paths = append(paths, part.From)
			}
		}
	}
	paths = append(paths, slices.Sorted(maps.Values(of.Holds))...)
	for _, unread := range of.Unread {
		if unread.Name == "" {
			paths = append(paths, slices.Sorted(maps.Keys(unread.When))...)
		}
	}
	for _, path := range paths {
		value, above := body.property(path)
		switch {
		case above != "":
			return []string{above}
		case value.State != Null && !slices.Contains(sets, "body."+path):
			sets = append(sets, "body."+path)
		}
	}
	return sets
}

// bodyOf is the body of a resource of the azapi provider: an object, or the
// JSON text of one, as the provider's first major version took it.
func bodyOf(object Object) Object {
	body := Object{
		value: descend(object.value, step{key: "body"}), unknown: descend(object.unknown, step{key: "body"}),
		sensitive: descend(object.sensitive, step{key: "body"}), flat: object.flat,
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
	at, above := o.part(path)
	switch {
	case above != "":
		return Value{State: Unknown}, above
	case at.unknown == true:
		return Value{State: Unknown, Sensitive: marked(at.sensitive)}, ""
	case at.value == nil:
		return Value{State: Null}, ""
	}
	return Value{State: Known, Raw: at.value, Sensitive: marked(at.sensitive)}, ""
}

// part is property with what the plan marks inside the property. A step may
// be the first item of a list, as NetworkInterfaces[0].
func (o Object) part(path string) (at Object, above string) {
	steps := strings.Split(path, ".")
	for n := 0; n < len(steps); n++ {
		if o.unknown == true {
			return Object{}, strings.Join(append([]string{"body"}, steps[:n]...), ".")
		}
		name, isFirst := strings.CutSuffix(steps[n], "[0]")
		if n+1 < len(steps) {
			// A few names have a dot in them, as odata.type.
			dotted := name + "." + steps[n+1]
			if member(o.value, dotted) != nil || member(o.unknown, dotted) != nil {
				name = dotted
				n++
			} else if joined := name + steps[n+1]; o.flat && member(o.value, name) == nil && member(o.value, joined) != nil {
				name = joined
				n++
			}
		}
		if wraps := name == "properties" || name == "typeProperties"; o.flat && wraps && member(o.value, name) == nil && member(o.unknown, name) == nil {
			continue
		}
		hidden := o.sensitive == true
		o = Object{value: member(o.value, name), unknown: member(o.unknown, name), sensitive: member(o.sensitive, name), ofStack: o.ofStack, flat: o.flat}
		if hidden {
			o.sensitive = true
		}
		if isFirst && o.unknown != true {
			o = Object{value: descend(o.value, step{}), unknown: descend(o.unknown, step{}), sensitive: o.sensitive, ofStack: o.ofStack, flat: o.flat}
		}
	}
	return o, ""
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
	out := newSides()
	for _, name := range []string{"id", "name", "location", "tags"} {
		v, _ := object.property(name)
		if own, _ := body.property(name); name == "location" && v.State != Known && own.State == Known {
			v = own
		}
		out.put(name, v)
	}
	for name, setting := range of.Settings {
		if setting.Parent {
			v, _ := object.property("parent_id")
			out.put(name, v)
			a.mark(name, v)
		}
	}
	untold := out.fill(body, "body", of.Settings, func(name, path string, v Value) {
		a.at[name] = path
		if v.State != Null {
			a.mark(name, v)
		}
	})
	_, whole := of.parts(body)
	return out.object(), cmp.Or(untold, whole)
}

// sides are the attributes of a resource, or of an instance of a block, as an
// Object holds them.
type sides struct {
	value, unknown, sensitive map[string]any
	// alone says to set what the body states alone, and no default.
	alone bool
}

func newSides() sides {
	return sides{value: map[string]any{}, unknown: map[string]any{}, sensitive: map[string]any{}}
}

func (s sides) object() Object {
	return Object{value: s.value, unknown: s.unknown, sensitive: s.sensitive}
}

// put sets the attribute name.
func (s sides) put(name string, v Value) {
	switch v.State {
	case Known:
		place(s.value, name, v.Raw)
	case Unknown:
		place(s.unknown, name, true)
	case Null:
		return
	}
	if v.Sensitive {
		place(s.sensitive, name, true)
	}
}

// noted hears of each attribute a body can state: its name, the place of its
// property in the body and what the body gives it.
type noted func(name, path string, v Value)

// fill sets the attributes settings states from the properties of an object
// of the body, which is at path. untold says why they do not tell a price,
// when they do not.
func (s sides) fill(from Object, path string, settings map[string]azapiSetting, note noted) (untold string) {
	tell := func(format string, args ...any) {
		if untold == "" {
			untold = fmt.Sprintf(format, args...)
		}
	}
	// under names a part of the object by its place in the body.
	under := func(part string) string { return path + strings.TrimPrefix(part, "body") }
	for _, name := range slices.Sorted(maps.Keys(settings)) {
		setting := settings[name]
		if setting.Parent || strings.Contains(setting.From, "[]") {
			continue
		}
		if setting.From == "" {
			raw, stated := setting.Default, false
			for _, text := range slices.Sorted(maps.Keys(setting.Which)) {
				if slices.ContainsFunc(setting.Which[text], func(property string) bool { v, _ := from.property(property); return v.stated() }) {
					raw, stated = text, true
				}
			}
			if s.alone && !stated {
				continue
			}
			s.put(name, Value{State: Known, Raw: raw})
			continue
		}
		at, property, above := from.first(setting)
		v, _ := at.property(property)
		if above != "" && len(setting.To) > 0 {
			// The configuration may still tell which resource it names.
			note(name, under("body."+property), v)
			s.put(name, v)
			continue
		}
		if above != "" {
			tell("%s is not known until the apply, and the price depends on it", under(above))
			continue
		}
		if setting.Items != nil {
			block, _ := at.part(property)
			if !v.stated() {
				v = Value{State: Null}
			}
			untold = cmp.Or(untold, s.block(name, block, under("body."+property), setting, note))
			if instances, isList := s.value[name].([]any); isList && len(instances) == 0 {
				// It states no instance, as a feature that is off does.
				v = Value{State: Null}
			}
			note(name, under("body."+property), v)
			continue
		}
		if err := setting.read(&v, at, under, property); err != nil {
			tell("%v", err)
			continue
		}
		note(name, under("body."+property), v)
		// Such a value says whether the block is there.
		there := setting.Unset != "" && strings.Contains(name, "[0].")
		if v.State == Unknown && (setting.Needs || there) {
			tell("%s is not known until the apply, and the price depends on it", under("body."+property))
		}
		if v.State == Null && s.alone {
			continue
		}
		if v.State == Null {
			if setting.Needs {
				tell("%s is not stated, and the price depends on it", under("body."+property))
			}
			switch {
			case setting.New != nil && from.made:
				v = Value{State: Known, Raw: setting.New}
			case setting.Default != nil:
				v = Value{State: Known, Raw: setting.Default}
			case setting.Later:
				v = Value{State: Unknown}
			default:
				if from.ofStack && !strings.Contains(name, "[") {
					// The aws provider states each attribute of a block.
					s.value[name] = nil
				}
				continue
			}
		}
		s.put(name, v)
	}
	return untold
}

// first answers the object that states a setting, and the property of it that
// does: From or the first of Or that is stated. It is an empty object when
// one of Unless is stated. above is as property's.
func (o Object) first(setting azapiSetting) (at Object, property, above string) {
	for _, other := range setting.Unless {
		v, above := o.property(other)
		if above != "" {
			return o, setting.From, above
		}
		if v.stated() {
			return Object{}, setting.From, ""
		}
	}
	for _, property := range append([]string{setting.From}, setting.Or...) {
		if v, above := o.property(property); v.stated() {
			return o, property, above
		}
	}
	return o, setting.From, ""
}

// block sets the block name from the part of the body at path, which is an
// object or a list of them, and answers why its attributes do not tell a
// price, when they do not.
func (s sides) block(name string, from Object, path string, setting azapiSetting, note noted) (untold string) {
	if from.unknown == true {
		s.put(name, Value{State: Unknown})
		return ""
	}
	if setting.ByKey {
		from = from.byKey()
	}
	list, isList := from.value.([]any)
	if !isList && from.value != nil && from.value != false {
		list = []any{from.value}
	}
	instances := [3][]any{{}, {}, {}}
	add := func(value map[string]any, unknown any, sensitive map[string]any) {
		instances[0], instances[1], instances[2] = append(instances[0], value), append(instances[1], unknown), append(instances[2], sensitive)
	}
	for index := range list {
		of, at := from, path
		if isList {
			next := step{index: index}
			of = Object{value: descend(from.value, next), unknown: descend(from.unknown, next), sensitive: descend(from.sensitive, next), ofStack: from.ofStack, flat: from.flat}
			at = fmt.Sprintf("%s[%d]", path, index)
		}
		holds, waits := setting.Where.holds(of)
		if of.unknown == true || waits != "" {
			// The block may have this instance, and nobody knows what it says.
			add(map[string]any{}, true, nil)
			continue
		}
		if !holds {
			continue
		}
		instance, number := newSides(), len(instances[0])
		instance.alone = s.alone
		untold = cmp.Or(untold, instance.fill(of, at, setting.Items, func(inner, path string, v Value) {
			note(fmt.Sprintf("%s[%d].%s", name, number, inner), path, v)
		}))
		add(instance.value, instance.unknown, instance.sensitive)
	}
	if len(instances[0]) == 0 && s.alone {
		return untold
	}
	if len(instances[0]) == 0 && setting.Later {
		s.put(name, Value{State: Unknown})
		return untold
	}
	place(s.value, name, instances[0])
	place(s.unknown, name, instances[1])
	place(s.sensitive, name, instances[2])
	return untold
}

// byKey answers an object as the list of its values, by the order of their
// keys.
func (o Object) byKey() Object {
	values, _ := o.value.(map[string]any)
	keys := slices.Sorted(maps.Keys(values))
	listed := func(of any) any {
		all, _ := of.(map[string]any)
		list := make([]any, len(keys))
		for n, key := range keys {
			list[n] = all[key]
		}
		return list
	}
	return Object{value: listed(o.value), unknown: listed(o.unknown), sensitive: listed(o.sensitive), ofStack: o.ofStack, flat: o.flat}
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
	list, _ := o.part(at)
	n := 0
	values, _ := list.value.([]any)
	for index := range values {
		item := Object{value: values[index], unknown: descend(list.unknown, step{index: index}), flat: o.flat}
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

// wholeNumber is a number a property states as a text.
var wholeNumber = regexp.MustCompile(`^(0|[1-9][0-9]{0,17})$`)

// read turns the value of a property of an object of the body into the
// attribute's. under names the place of a part of the object in the body.
func (s azapiSetting) read(v *Value, of Object, under func(string) string, property string) error {
	text, plain := plainOf(*v)
	if !plain {
		return nil
	}
	path := under("body." + property)
	if s.kind == "number" && decimalNumber.MatchString(text) {
		v.Raw = json.Number(text)
	}
	if err := s.convert(v, text, of, under, property); err != nil || s.kind == "" || v.State != Known {
		return err
	}
	text, _ = plainOf(*v)
	raw, ok := ofKind(s.kind, text)
	if !ok {
		return fmt.Errorf("%s has a value this release does not read", path)
	}
	v.Raw = raw
	return nil
}

// decimalNumber is the text of a number as JSON writes one.
var decimalNumber = regexp.MustCompile(`^-?(0|[1-9][0-9]{0,17})(\.[0-9]{1,17})?$`)

// ofKind is a text as a value of a kind. ok is false for a text that is none.
func ofKind(kind, text string) (raw any, ok bool) {
	switch kind {
	case "number":
		return json.Number(text), decimalNumber.MatchString(text)
	case "bool":
		return strings.EqualFold(text, "true"), strings.EqualFold(text, "true") || strings.EqualFold(text, "false")
	}
	return text, true
}

// convert turns the text of a property into what the attribute says with it.
func (s azapiSetting) convert(v *Value, text string, of Object, under func(string) string, property string) error {
	path, stated := under("body."+property), text
	if s.Unset != "" && strings.EqualFold(text, s.Unset) {
		*v = Value{State: Null}
		return nil
	}
	switch raw := v.Raw.(type) {
	case json.Number:
		if s.Times == 0 && s.Per == 0 {
			return nil
		}
		number, exact := scaled(raw, max(s.Times, 1), max(s.Per, 1))
		if !exact {
			return unread(*v, text, path)
		}
		v.Raw = number
		return nil
	case bool:
		if s.Means == nil {
			return nil
		}
	}
	if s.On != "" {
		v.Raw = strings.EqualFold(text, s.On)
		return nil
	}
	if s.Number {
		if !wholeNumber.MatchString(text) {
			return unread(*v, text, path)
		}
		v.Raw = json.Number(text)
		return nil
	}
	if len(s.Words) > 0 {
		n := slices.IndexFunc(s.Words, func(word string) bool { return strings.EqualFold(word, text) })
		if n < 0 {
			return unread(*v, text, path)
		}
		text = s.Words[n]
	}
	prefix, err := s.Prefix.of(text, of, under, v)
	if err != nil {
		return err
	}
	suffix, err := s.Suffix.of(text, of, under, v)
	if err != nil {
		return err
	}
	if prefix != "" {
		text = prefix + "_" + text
	}
	if suffix != "" {
		text += "_" + suffix
	}
	if len(s.Means) > 0 {
		meant, listed := meaning(s.Means, text)
		if !listed && !s.Rest {
			return unread(*v, stated, path)
		}
		text = cmp.Or(meant, text)
	}
	if s.match != nil {
		found := s.match.FindStringSubmatch(text)
		switch {
		case found != nil && found[1] != "":
			text = found[1]
		case s.Needs:
			return unread(*v, stated, path)
		default:
			*v = Value{State: Null}
			return nil
		}
	}
	if _, isBool := v.Raw.(bool); isBool && (text == "true" || text == "false") {
		// A yes that means a no, as a test that is disabled is not enabled.
		v.Raw = text == "true"
		return nil
	}
	v.Raw = text
	return nil
}

// of answers the text to join to another, empty when that one is whole. The
// value of the two is sensitive when either is.
func (p *azapiPart) of(text string, object Object, under func(string) string, whole *Value) (string, error) {
	if p == nil || !p.to.MatchString(text) {
		return "", nil
	}
	path := under("body." + p.From)
	v, above := object.property(p.From)
	switch v.State {
	case Unknown:
		if above != "" {
			path = under(above)
		}
		return "", fmt.Errorf("%s is not known until the apply, and the price depends on it", path)
	case Null:
		return "", fmt.Errorf("%s is not stated, and the price depends on it", path)
	case Known:
	}
	whole.Sensitive = whole.Sensitive || v.Sensitive
	stated, plain := plainOf(v)
	joined := stated
	if plain && p.Means != nil {
		joined, plain = meaning(p.Means, stated)
	}
	if !plain {
		return "", unread(v, stated, path)
	}
	return joined, nil
}

// plainOf is the text of a known text, number, yes or no.
func plainOf(v Value) (string, bool) {
	switch raw := v.Raw.(type) {
	case string:
		return raw, v.State == Known
	case json.Number, bool:
		return fmt.Sprint(raw), v.State == Known
	}
	return "", false
}

// meaning is what a text means, which Azure reads in any case.
func meaning(means map[string]string, text string) (string, bool) {
	for _, word := range slices.Sorted(maps.Keys(means)) {
		if strings.EqualFold(word, text) {
			return means[word], true
		}
	}
	return "", false
}

// scaled is a number times one whole number and divided by another, when
// that is a decimal.
func scaled(n json.Number, times, per int64) (json.Number, bool) {
	number, ok := new(big.Rat).SetString(n.String())
	if !ok {
		return "", false
	}
	number.Mul(number, big.NewRat(times, per))
	digits, exact := number.FloatPrec()
	return json.Number(number.FloatString(digits)), exact
}

// unread says the property has a text this release does not know, and which
// one, when it may be told.
func unread(v Value, text, path string) error {
	if v.Sensitive || !plainText.MatchString(text) {
		return fmt.Errorf("%s has a value this release does not read", path)
	}
	return fmt.Errorf("%s is %s, which this release does not read", path, text)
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
				refs = p.climb(r, own["parent_id"], setting.To)
				r.Azure.ofParent[name] = setting.Of != ""
			case len(setting.To) > 0:
				refs = p.naming(r, p.parents(r, own["body"]), setting.To)
			}
			if len(refs) == 0 {
				continue
			}
			if !strings.Contains(setting.From, "[].") {
				own[indexes.ReplaceAllString(name, "")] = refs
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

// climb replaces a reference to an azapi resource of the module that is none
// of the types to by what that one is a part of, as a share is a part of the
// file service of its account. All of refs are answered when to is empty.
func (p *Plan) climb(r Resource, refs, to []string) []string {
	prefix := strings.TrimSuffix(r.configAddress, configName(r.configAddress))
	for range maxInputDepth {
		var above []string
		for _, ref := range refs {
			next := []string{ref}
			if address, _, ok := resourceOf(ref); ok && len(to) > 0 && strings.HasPrefix(ref, azapiResource+".") {
				at := prefix + address
				named := slices.ContainsFunc(p.configuredAt[at], func(other Resource) bool { return slices.Contains(to, other.Type) })
				if parent := p.references[at]["parent_id"]; !named && len(parent) > 0 {
					next = parent
				}
			}
			for _, ref := range next {
				if !slices.Contains(above, ref) {
					above = append(above, ref)
				}
			}
		}
		if slices.Equal(above, refs) {
			break
		}
		refs = above
	}
	return refs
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
		out = append(out, p.references[prefix+BlockAddress(other)]["parent_id"]...)
	}
	// Terraform lists the resource of such a reference beside it.
	return slices.DeleteFunc(out, func(ref string) bool {
		return slices.Contains(refs, ref+".parent_id") ||
			slices.ContainsFunc(refs, func(full string) bool {
				return strings.HasSuffix(full, ".parent_id") && BlockAddress(full) == ref+".parent_id"
			})
	})
}

// naming answers those of refs that name a resource of resourceTypes, with
// the references that pick its instance. All of refs are answered when one of
// them is not resolved, so that no reader takes the others for the whole.
func (p *Plan) naming(r Resource, refs, resourceTypes []string) []string {
	prefix := strings.TrimSuffix(r.configAddress, configName(r.configAddress))
	var named, picks []string
	for _, ref := range refs {
		if strings.HasPrefix(ref, "each.") || strings.HasPrefix(ref, "count.") {
			picks = append(picks, ref)
			continue
		}
		targets, ok := p.follow(prefix, "", []string{ref}, 0)
		if !ok {
			return refs
		}
		if slices.ContainsFunc(targets, func(t target) bool {
			return slices.ContainsFunc(p.configuredAt[t.address], func(other Resource) bool { return slices.Contains(resourceTypes, other.Type) })
		}) {
			named = append(named, ref)
		}
	}
	if len(named) == 0 {
		return nil
	}
	return append(named, picks...)
}
