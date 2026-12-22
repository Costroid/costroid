// Package usage reads costroid-usage.yaml: the quantities a plan cannot
// state, such as the gigabytes a NAT gateway will process, by resource
// address, address pattern or resource type.
package usage

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/decimal"
)

// MaxBytes bounds the file a reader takes.
const MaxBytes = 1 << 20

// Version is the one version of the file this release reads.
const Version = 1

// Value is one stated value: a number or a text.
type Value struct {
	// Number is set for a number, Text for a text.
	Number *decimal.Decimal
	Text   string
	// From is the key of the file that stated it, as aws_nat_gateway.*.
	From string
}

// File is a read usage file.
type File struct {
	entries []entry
}

type entry struct {
	key string
	// pattern matches the addresses a key with * names; nil for an exact
	// address or a type.
	pattern *regexp.Regexp
	// kind orders the entries: an exact address, a pattern, then a type.
	kind   int
	stars  int
	prefix string
	values map[string]Value
	// empty holds the keys the entry names with no value, which state
	// nothing.
	empty map[string]bool
}

// applies says whether the entry is of the resource.
func (e entry) applies(address, resourceType string) bool {
	switch e.kind {
	case exact:
		return e.key == address
	case wildcard:
		return e.pattern.MatchString(address)
	}
	return e.key == resourceType
}

const (
	exact = iota
	wildcard
	typeDefault
)

var (
	typeName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	valueKey = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

type document struct {
	Version   int                             `yaml:"version"`
	Resources map[string]map[string]yaml.Node `yaml:"resources"`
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
	if doc.Version != Version {
		return nil, fmt.Errorf("the usage file states version %d, and this release reads version %d", doc.Version, Version)
	}
	f := &File{}
	for key, values := range doc.Resources {
		e := entry{key: key, values: map[string]Value{}, empty: map[string]bool{}}
		switch {
		case strings.Contains(key, "*"):
			e.kind, e.stars = wildcard, strings.Count(key, "*")
			e.prefix, _, _ = strings.Cut(key, "*")
			parts := strings.Split(key, "*")
			for n := range parts {
				parts[n] = regexp.QuoteMeta(parts[n])
			}
			e.pattern = regexp.MustCompile("^" + strings.Join(parts, ".*") + "$")
		case typeName.MatchString(key):
			e.kind = typeDefault
		case strings.ContainsAny(key, "./"):
			// Terraform writes aws_instance.web, and a resource of a
			// CloudFormation stack is Stack/Web.
			e.kind = exact
		default:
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
	// Exact addresses first, then patterns with the fewest *, then the
	// longest literal prefix, then in lexical order; then types.
	slices.SortFunc(f.entries, func(a, b entry) int {
		return cmp.Or(cmp.Compare(a.kind, b.kind), cmp.Compare(a.stars, b.stars), cmp.Compare(len(b.prefix), len(a.prefix)), strings.Compare(a.key, b.key))
	})
	return f, nil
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

// Lookup answers the value of key for the resource at address of type
// resourceType, from the first entry in precedence order that states it.
func (f *File) Lookup(address, resourceType, key string) (Value, bool) {
	if f == nil {
		return Value{}, false
	}
	for _, e := range f.entries {
		if value, ok := e.values[key]; ok && e.applies(address, resourceType) {
			return value, true
		}
	}
	return Value{}, false
}

// names are the keys the entry names, with a value or without one.
func (e entry) names() []string {
	names := slices.AppendSeq(slices.Collect(maps.Keys(e.values)), maps.Keys(e.empty))
	slices.Sort(names)
	return names
}

// Check refuses a key the mappings do not read: declared, given a resource
// type, says whether a mapping of that type exists and reads the usage key,
// and someMapping says whether any mapping reads it. An entry whose type
// cannot be told, as module.network.*, is held to someMapping.
func (f *File) Check(declared func(resourceType, key string) (known, mapped bool), someMapping func(key string) bool) error {
	for _, e := range f.entries {
		resourceType, _, _ := strings.Cut(strings.TrimPrefix(e.key, "data."), ".")
		for _, name := range e.names() {
			known, mapped := declared(resourceType, name)
			switch {
			case mapped && !known:
				return fmt.Errorf("the usage file's %s states %s, which the mapping of %s does not read", e.key, name, resourceType)
			case !mapped && !someMapping(name):
				return fmt.Errorf("the usage file's %s states %s, which no mapping reads", e.key, name)
			}
		}
	}
	return nil
}
