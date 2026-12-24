// Package usage reads costroid-usage.yaml: the quantities a plan cannot
// state, such as the gigabytes a NAT gateway will process, by resource
// address, address pattern or resource type, Terraform's, Azure's,
// CloudFormation's or Pulumi's.
package usage

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/pulumi"
)

// MaxBytes bounds the file a reader takes.
const MaxBytes = 1 << 20

// Version is the version of a file that a person writes. One that holds
// quantities of a bill is of BillVersion.
const Version = 1

// Value is one stated value: a number or a text.
type Value struct {
	// Number is set for a number, Text for a text.
	Number *decimal.Decimal
	Text   string
	// From is the key of the file that stated it, as aws_nat_gateway.*.
	From string
	// Month is the billed month a quantity is of, empty for a value a person
	// wrote. Similar, when set, says the value is the middle one of so many
	// resources on that bill, and not the resource's own.
	Month   string
	Similar int
}

// File is a read usage file.
type File struct {
	entries []entry
	// named are the entries of an address or a type by the name in lower
	// case, and patterns those of a key with *, each in the order of entries.
	named    map[string][]entry
	patterns []entry
	// Bill holds the quantities the file has from a bill.
	Bill Bill
}

type entry struct {
	key string
	// name is the key with a type of Pulumi's in its short form, as
	// aws:ec2:NatGateway of aws:ec2/natGateway:NatGateway.
	name string
	// pattern matches the addresses a key with * names; nil for an address or
	// a type.
	pattern *regexp.Regexp
	stars   int
	prefix  string
	values  map[string]Value
	// empty holds the keys the entry names with no value, which state
	// nothing.
	empty map[string]bool
}

// Of is what an entry can name a resource by.
type Of struct {
	Address, Type string
	// Written is the type of a resource whose Type is Terraform's and that
	// something else writes: Azure's own tools or the azapi provider, as
	// Microsoft.Web/serverfarms, CloudFormation, as AWS::EC2::NatGateway, or
	// Pulumi, as aws:ec2:NatGateway. For what a cluster makes it is the kind of
	// the object, as Deployment. Empty for any other.
	Written string
	// Replaced is the address, without the word at its end, of a resource that
	// stays beside the one that takes its place there. Until an entry names it
	// itself it goes on with the use stated for that address. Empty for any
	// other.
	Replaced string
}

// The ways an entry names a resource, the most exact first. A template with
// no symbolic names gives a resource an address of the form of a type, so what
// a key is, only a resource tells.
const (
	address = iota
	replaced
	pattern
	writtenType
	resourceType
	another
)

// names is the way the entry names the resource, another when it does not.
// Azure reads its types in any case.
func (e entry) names(of Of) int {
	switch {
	case e.pattern != nil:
		if e.pattern.MatchString(of.Address) {
			return pattern
		}
	case e.name == of.Address:
		return address
	case of.Replaced != "" && e.name == of.Replaced:
		return replaced
	case of.Written != "" && strings.EqualFold(e.name, of.Written):
		return writtenType
	case e.key == of.Type:
		return resourceType
	}
	return another
}

var (
	typeName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	valueKey = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	// clusterObject is a kind of Kubernetes', or an object by its kind and its
	// name, as CronJob or Deployment shop.
	clusterObject = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*( [^ ]+)*$`)
)

type document struct {
	Version   int                             `yaml:"version"`
	Resources map[string]map[string]yaml.Node `yaml:"resources"`
	Billed    *billedSection                  `yaml:"billed"`
	Typical   *typicalSection                 `yaml:"typical"`
}

// Parse reads a usage file. A key that is neither an address, an address
// with *, nor a resource type is refused, and so is a value that is neither a
// number from 0 nor a text. A key with no value is one no one filled in yet:
// it states nothing.
func Parse(data []byte) (*File, error) {
	if len(data) > MaxBytes {
		return nil, fmt.Errorf("the usage file is over %d bytes", MaxBytes)
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	var doc document
	if err := decoder.Decode(&doc); err != nil {
		return nil, fmt.Errorf("the usage file: %w", err)
	}
	for {
		// A closing --- leaves a document that holds nothing.
		var later any
		err := decoder.Decode(&later)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("the usage file: %w", err)
		}
		if later != nil {
			return nil, errors.New("the usage file holds more than one YAML document, and only the first would be read, so put every entry in one")
		}
	}
	switch holds := doc.Billed != nil || doc.Typical != nil; {
	case doc.Version != Version && doc.Version != BillVersion:
		return nil, fmt.Errorf("the usage file states version %d, and this release reads versions %d and %d", doc.Version, Version, BillVersion)
	case holds && doc.Version != BillVersion:
		return nil, fmt.Errorf("the usage file states version %d and holds quantities of a bill, which version %d does", doc.Version, BillVersion)
	}
	bill, err := readBill(doc.Billed, doc.Typical)
	if err != nil {
		return nil, err
	}
	f := &File{Bill: bill}
	for key, values := range doc.Resources {
		e := entry{key: key, name: short(key), values: map[string]Value{}, empty: map[string]bool{}}
		switch {
		case strings.Contains(key, "*"):
			e.stars = strings.Count(e.name, "*")
			e.prefix, _, _ = strings.Cut(e.name, "*")
			parts := strings.Split(e.name, "*")
			for n := range parts {
				parts[n] = regexp.QuoteMeta(parts[n])
			}
			e.pattern = regexp.MustCompile("^" + strings.Join(parts, ".*") + "$")
		case !typeName.MatchString(key) && !clusterObject.MatchString(key) && !strings.ContainsAny(key, "./:"):
			return nil, fmt.Errorf("the usage file's key %q is not a resource address, an address with *, or a resource type", key)
		}
		for name, node := range values {
			if !valueKey.MatchString(name) {
				return nil, fmt.Errorf("the usage file's %s: %q is not a usage key: write lower-case letters, digits and _", key, name)
			}
			if node.Kind == yaml.ScalarNode && node.ShortTag() == "!!null" {
				e.empty[name] = true
				continue
			}
			value, err := read(node)
			if err != nil {
				return nil, fmt.Errorf("the usage file's %s.%s: %w", key, name, err)
			}
			value.From = key
			e.values[name] = value
		}
		f.entries = append(f.entries, e)
	}
	// Of two patterns, the one with the fewest * comes first, then the one with
	// the longest literal prefix, then in lexical order.
	slices.SortFunc(f.entries, func(a, b entry) int {
		return cmp.Or(cmp.Compare(a.stars, b.stars), cmp.Compare(len(b.prefix), len(a.prefix)), strings.Compare(a.key, b.key))
	})
	f.index()
	return f, nil
}

// index fills named and patterns, so that Lookup does not read every entry.
func (f *File) index() {
	f.named = map[string][]entry{}
	for _, e := range f.entries {
		if e.pattern != nil {
			f.patterns = append(f.patterns, e)
			continue
		}
		name := strings.ToLower(e.name)
		f.named[name] = append(f.named[name], e)
	}
}

// fullType is a type of Pulumi's with the file of its code in it, at the start
// of a key or after the name of a stack, as shop/prod/.
var fullType = regexp.MustCompile(`^((?:[^:/]+/[^:/]+/)?)([a-z][a-z0-9_-]*:[A-Za-z0-9_./-]+:[A-Za-z0-9_]+)`)

// short is a key with a type of Pulumi's as an address has it.
func short(key string) string {
	of := fullType.FindStringSubmatch(key)
	if of == nil {
		return key
	}
	return of[1] + pulumi.Short(of[2]) + key[len(of[0]):]
}

func read(node yaml.Node) (Value, error) {
	if node.Kind != yaml.ScalarNode {
		return Value{}, errors.New("is not a number or a text")
	}
	switch node.ShortTag() {
	case "!!int", "!!float":
		number, err := decimal.ParseNumber(node.Value)
		if err != nil || number.Sign() < 0 {
			return Value{}, fmt.Errorf("%q is not a number from 0, written as 500 or 0.5", node.Value)
		}
		return Value{Number: &number}, nil
	case "!!str":
		if node.Value == "" {
			return Value{}, errors.New("is empty")
		}
		return Value{Text: node.Value}, nil
	}
	return Value{}, fmt.Errorf("%q is not a number or a text", node.Value)
}

// Words is the file without its numbers and without those of a bill, for a
// reader that finds them another way.
func (f *File) Words() *File {
	if f == nil {
		return nil
	}
	out := &File{}
	for _, e := range f.entries {
		e.values = maps.Clone(e.values)
		maps.DeleteFunc(e.values, func(_ string, v Value) bool { return v.Number != nil })
		out.entries = append(out.entries, e)
	}
	out.index()
	return out
}

// Lookup answers the value of key for the resource, from the entry that names
// it the most exactly of those that state the key, and else from the bill.
func (f *File) Lookup(of Of, key string) (Value, bool) {
	if f == nil {
		return Value{}, false
	}
	var found Value
	nearest := another
	look := func(entries []entry) {
		for _, e := range entries {
			if value, ok := e.values[key]; ok {
				if named := e.names(of); named < nearest {
					found, nearest = value, named
				}
			}
		}
	}
	look(f.named[strings.ToLower(of.Address)])
	if nearest == another && of.Replaced != "" {
		look(f.named[strings.ToLower(of.Replaced)])
	}
	if nearest == another {
		look(f.patterns)
	}
	for _, name := range []string{of.Written, of.Type} {
		if nearest == another && name != "" {
			look(f.named[strings.ToLower(name)])
		}
	}
	if nearest == another {
		return f.Bill.of(of, key)
	}
	return found, true
}

// Astray answers the keys that state a value, are the address of a resource
// or a pattern of addresses, and name none of the resources. A type may stand in
// a file that several plans share, so one that no resource is of is no mistake.
// Neither is a kind of Kubernetes' or an object of it, which a plan never holds.
// written is Types.Written.
func (f *File) Astray(resources []Of, written func(key string) (name string, as []string)) []string {
	var keys []string
	for _, e := range f.entries {
		if len(e.values) == 0 || e.pattern == nil && (typeName.MatchString(e.key) || clusterObject.MatchString(e.key)) {
			continue
		}
		if name, _ := written(e.key); e.pattern == nil && name != "" && strings.EqualFold(short(name), e.name) {
			continue
		}
		if !slices.ContainsFunc(resources, func(of Of) bool { return e.names(of) != another }) {
			keys = append(keys, e.key)
		}
	}
	slices.Sort(keys)
	return keys
}

// keys are those the entry holds, with a value or without one.
func (e entry) keys() []string {
	names := slices.AppendSeq(slices.Collect(maps.Keys(e.values)), maps.Keys(e.empty))
	slices.Sort(names)
	return names
}

// Types tells what a mapping set knows of the types a key can name.
type Types struct {
	// Written answers the type of Azure, CloudFormation or Pulumi a key starts with and
	// the types of Terraform it is priced as, and an empty type for a key that
	// starts with none.
	Written func(key string) (name string, as []string)
	// Declared says whether a mapping of the type exists and reads the usage
	// key, and Reads whether any mapping does.
	Declared func(resourceType, key string) (known, mapped bool)
	Reads    func(key string) bool
}

// Check refuses a key the mappings do not read. An entry whose type cannot be
// told, as module.network.*, may hold any key a mapping reads.
func (f *File) Check(types Types) error {
	for _, e := range f.entries {
		name, as := types.Written(e.key)
		if name == "" {
			name, _, _ = strings.Cut(strings.TrimPrefix(e.key, "data."), ".")
			as = []string{name}
		}
		for _, key := range e.keys() {
			known, mapped := false, false
			for _, resourceType := range as {
				reads, exists := types.Declared(resourceType, key)
				known, mapped = known || reads, mapped || exists
			}
			switch {
			case mapped && !known:
				return fmt.Errorf("the usage file's %s states %s, which the mapping of %s does not read", e.key, key, name)
			case !mapped && !types.Reads(key):
				return fmt.Errorf("the usage file's %s states %s, which no mapping reads", e.key, key)
			}
		}
	}
	return nil
}
