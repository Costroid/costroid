// Package configdoc parses costroid.yml for each of its readers, so that the
// comment, the policy, the approval rule and costroid validate refuse the same
// file when YAML would leave a part of it unread.
package configdoc

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"go.yaml.in/yaml/v3"
)

// ErrSeveral refuses a file of more than one YAML document. A reader takes the
// first alone, so a budget in a later one would never run.
var ErrSeveral = errors.New("costroid.yml holds more than one YAML document, and only the first is read: put every key in one")

// Parse reads the file's one YAML document. An empty file is the zero node. A
// later document that holds nothing, as a closing --- leaves, is passed over,
// and any other is ErrSeveral.
func Parse(data []byte) (yaml.Node, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var root yaml.Node
	if err := decoder.Decode(&root); err != nil && !errors.Is(err, io.EOF) {
		return yaml.Node{}, err
	}
	for {
		var later yaml.Node
		err := decoder.Decode(&later)
		if errors.Is(err, io.EOF) {
			return root, nil
		}
		if err != nil {
			return yaml.Node{}, err
		}
		if len(later.Content) > 0 && later.Content[0].Tag != "!!null" {
			return yaml.Node{}, ErrSeveral
		}
	}
}

// Once refuses a mapping that states a key twice. YAML forbids it, and a
// reader that takes one of the two leaves the other's setting unread. With
// keys given, only those are held to it. A node that is not a mapping states
// no key.
func Once(node *yaml.Node, keys ...string) error {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	held := map[string]bool{}
	for _, key := range keys {
		held[key] = true
	}
	first := map[string]int{}
	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i]
		name := key.Value
		if key.Kind == yaml.AliasNode {
			name = key.Alias.Value
		}
		if len(keys) > 0 && !held[name] {
			continue
		}
		if line, seen := first[name]; seen {
			return fmt.Errorf("line %d of costroid.yml states a key line %d already states", key.Line, line)
		}
		first[name] = key.Line
	}
	return nil
}
