package plan

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/pulumi"
)

// bridge is the table of one of Pulumi's providers, ready to read a preview by.
type bridge struct {
	// of is the provider whose types the table's are.
	of string
	// kinds are the types there by Pulumi's as key writes them, and tokens
	// Pulumi's in short by the types there.
	kinds, tokens map[string]string
	// types hold the attributes, by the same keys, for a provider made from
	// one of Terraform's.
	types map[string]*attributeNode
	// made are the same by Terraform's names.
	made map[string]*attributeNode
}

// attributeNode is an attribute of Terraform's, or the whole of a type's.
type attributeNode struct {
	// name is what Pulumi calls it, and kind what it holds.
	name, kind string
	// one says Pulumi takes the only item of the list by itself, and computed
	// that the provider fills it in where a program leaves it out.
	one, computed bool
	// inner are the attributes of the objects it holds, by Terraform's names.
	inner map[string]*attributeNode
}

// bridges read the table of each package once: only a preview that has its
// types needs it.
var bridges = map[string]func() (*bridge, error){
	"aws":          sync.OnceValues(func() (*bridge, error) { return readBridge("aws", awsSchema) }),
	"azure":        sync.OnceValues(func() (*bridge, error) { return readBridge("azure", "azure/schema.json") }),
	"gcp":          sync.OnceValues(func() (*bridge, error) { return readBridge("gcp", "google/schema.json") }),
	"azure-native": sync.OnceValues(func() (*bridge, error) { return readBridge("azure-native", "") }),
	"aws-native":   sync.OnceValues(func() (*bridge, error) { return readBridge("aws-native", "") }),
}

// bridgeOf answers the table of a package, nil for one that has none.
func bridgeOf(name string) (*bridge, error) {
	read, ok := bridges[name]
	if !ok {
		return nil, nil
	}
	return read()
}

func readBridge(name, schema string) (*bridge, error) {
	table, err := pulumi.Read(name)
	if err != nil {
		return nil, err
	}
	b := &bridge{of: table.Of, kinds: map[string]string{}, tokens: map[string]string{}, types: map[string]*attributeNode{}, made: map[string]*attributeNode{}}
	for _, token := range slices.Sorted(maps.Keys(table.Types)) {
		as := table.Types[token].As
		b.kinds[keyOf(token)] = as
		if short := pulumi.Short(token); b.tokens[as] == "" || len(short) < len(b.tokens[as]) {
			b.tokens[as] = short
		}
	}
	for was, now := range table.Before {
		b.kinds[keyOf(was)] = table.Types[now].As
	}
	if schema == "" {
		return b, nil
	}
	text, err := fs.ReadFile(mappings.Files, schema)
	if err != nil {
		return nil, err
	}
	var kinds struct {
		Types map[string]struct {
			Paths map[string]string `json:"paths"`
		} `json:"types"`
	}
	if err := json.Unmarshal(text, &kinds); err != nil {
		return nil, fmt.Errorf("%s: %w", schema, err)
	}
	for token, of := range table.Types {
		paths := kinds.Types[of.As].Paths
		if of.Kinds != nil {
			paths = of.Kinds
		}
		node := attributesOf(of, paths)
		b.types[keyOf(token)], b.made[of.As] = node, node
	}
	for was, now := range table.Before {
		b.types[keyOf(was)] = b.types[keyOf(now)]
	}
	return b, nil
}

// native says the provider calls the cloud itself.
func (b *bridge) native() bool { return b != nil && len(b.types) == 0 }

// keyOf is a type of Pulumi's, in its full form or the short one, as the maps
// of a bridge have it.
func keyOf(token string) string { return strings.ToLower(pulumi.Short(token)) }

// as answers the type there that a type of Pulumi's makes, empty for one the
// table does not list.
func (b *bridge) as(kind string) string { return b.kinds[keyOf(kind)] }

// byProperty is the end of a type of Azure's that a property of Pulumi's names.
var byProperty = regexp.MustCompile(`\{(\w+)\}$`)

// apiVersion is a version of Azure's API in the module of a type of
// azure-native, or in the package of a provider made for one alone.
var (
	apiVersion     = regexp.MustCompile(`^(azure-native:[a-z0-9]+)/v[0-9]{8}[a-z0-9]*:`)
	ownAPIVersions = regexp.MustCompile(`^azure-native_[a-z0-9]+_v[0-9]{8}[a-z0-9]*:`)
)

// typeIn answers the package of a type, and the type without a version of
// Azure's API.
func typeIn(token string) (name, kind string) {
	token = ownAPIVersions.ReplaceAllString(token, "azure-native:")
	token = apiVersion.ReplaceAllString(token, "$1:")
	name, _, _ = strings.Cut(token, ":")
	return name, token
}

// attributesOf builds the attributes of a type from the paths Terraform's
// schema has of it and what the table says beside them.
func attributesOf(of pulumi.Type, paths map[string]string) *attributeNode {
	root := &attributeNode{kind: "object", inner: map[string]*attributeNode{}}
	nodes := map[string]*attributeNode{"": root}
	for _, path := range slices.Sorted(maps.Keys(paths)) {
		above, name := "", path
		if at := strings.LastIndex(path, "."); at > 0 {
			above, name = strings.TrimSuffix(path[:at], "[]"), path[at+1:]
		}
		parent := nodes[above]
		if parent == nil || slices.Contains(of.Absent, path) {
			// An attribute Pulumi does not have, or inside one.
			continue
		}
		node := &attributeNode{kind: paths[path], inner: map[string]*attributeNode{}}
		node.one = slices.Contains(of.One, path)
		node.computed = slices.Contains(of.Computed, path)
		if node.name = of.Names[path]; node.name == "" {
			node.name = pulumi.Name(name, node.kind == "list" && !node.one)
		}
		nodes[path], parent.inner[name] = node, node
	}
	return root
}

// read answers the attributes an object states, by Terraform's names. was is
// the object before the update, nil for one the update makes: an attribute the
// provider fills in keeps what it had, and is not known of a new one.
func (n *attributeNode) read(o Object, was *Object) sides {
	out := newSides()
	for name, child := range n.inner {
		at := o.in(child.name)
		var before *Object
		if was != nil {
			inside := was.in(child.name)
			before = &inside
		}
		value, unknown := child.convert(at, before)
		if unknown != nil {
			out.unknown[name] = unknown
		}
		if unknown != true {
			// A plan of Terraform leaves out what is not known.
			out.value[name] = value
		}
	}
	return out
}

// in is a property of the object, by its exact name.
func (o Object) in(name string) Object {
	return Object{value: descend(o.value, step{key: name}), unknown: descend(o.unknown, step{key: name})}
}

// convert answers the value of an attribute from the property that states it.
func (n *attributeNode) convert(at Object, was *Object) (value, unknown any) {
	blocks := n.kind == "list" && len(n.inner) > 0
	switch {
	case at.unknown == true:
		return nil, true
	case at.value == nil && n.computed && was == nil:
		return nil, true
	case at.value == nil && n.computed && was.value != nil:
		return n.convert(*was, was)
	case at.value == nil && blocks:
		return []any{}, nil
	case at.value == nil:
		return nil, nil
	case n.kind == "list":
		list, isList := at.value.([]any)
		if !isList {
			list, at.unknown = []any{at.value}, []any{at.unknown}
		}
		if !blocks {
			return list, at.unknown
		}
		values, marks := make([]any, len(list)), make([]any, len(list))
		for index := range list {
			next := step{index: index}
			item := Object{value: descend(any(list), next), unknown: descend(at.unknown, next)}
			if item.unknown == true {
				values[index], marks[index] = map[string]any{}, true
				continue
			}
			made := n.read(item, was.item(index, len(list)))
			values[index], marks[index] = made.value, made.unknown
		}
		return values, marks
	case n.kind == "object" && len(n.inner) > 0:
		made := n.read(at, was)
		return made.value, made.unknown
	case n.kind == "map" || n.kind == "object" || at.unknown != nil:
		return at.value, at.unknown
	}
	if text, plain := plainOf(Value{State: Known, Raw: at.value}); plain && slices.Contains([]string{"number", "bool", "string"}, n.kind) {
		if raw, ok := ofKind(n.kind, text); ok {
			return raw, nil
		}
	}
	return at.value, nil
}

// item is the one of a list from before the update that an item of the list
// after it was, when the two have as many. It is nil when nobody can tell.
func (o *Object) item(index, length int) *Object {
	if o == nil {
		return nil
	}
	list, isList := o.value.([]any)
	if !isList && o.value != nil {
		list = []any{o.value}
	}
	if len(list) != length {
		return nil
	}
	return &Object{value: list[index]}
}

// shown is what Pulumi calls the attribute at path, with the index of an
// instance where Pulumi has a list, and empty for one the type does not have.
func (n *attributeNode) shown(path string) string {
	var steps []string
	for _, step := range strings.Split(path, ".") {
		name, index, _ := strings.Cut(step, "[")
		child := n.inner[name]
		if child == nil {
			return ""
		}
		name = child.name
		if index != "" && !child.one {
			name += "[" + index
		}
		n, steps = child, append(steps, name)
	}
	return strings.Join(steps, ".")
}

// ending is what Pulumi calls every attribute whose path ends in the one given,
// as volumeSize for volume_size. It is empty when they have several names.
func (n *attributeNode) ending(path string) string {
	found := map[string]bool{}
	n.end(found, path, 0)
	if len(found) != 1 {
		return ""
	}
	return slices.Collect(maps.Keys(found))[0]
}

func (n *attributeNode) end(found map[string]bool, path string, depth int) {
	if depth > maxDepth {
		return
	}
	for _, child := range n.inner {
		if name := child.shown(path); name != "" {
			found[name] = true
		}
		child.end(found, path, depth+1)
	}
}
