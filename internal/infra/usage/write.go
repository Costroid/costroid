package usage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Block is an entry to add to a usage file: an address, or an address with
// *, and the keys to fill in, each with no value.
type Block struct {
	Key string
	// Comment and each line's Comment stand above it, a line of text each.
	Comment []string
	Lines   []Line
}

// Line is a key of a block.
type Line struct {
	Name    string
	Comment []string
}

// Names says whether an entry of the resource names the key, with a value or
// without one, or a bill gives it one.
func (f *File) Names(of Of, key string) bool {
	if f == nil {
		return false
	}
	if _, billed := f.Bill.lookup(of.Address, key); billed {
		return true
	}
	return slices.ContainsFunc(f.entries, func(e entry) bool {
		_, stated := e.values[key]
		return (stated || e.empty[key]) && e.names(of) != another
	})
}

// Resource is a resource a file can state keys for, and those it asks for.
type Resource struct {
	Of
	Asked map[string]bool
}

// Unmatched says, in one clause each, what of the file is of no use for the
// resources: an entry that is of none of them, and a key none of an entry's
// resources asks for.
func (f *File) Unmatched(resources []Resource) []string {
	var out []string
	for _, e := range f.entries {
		of := slices.DeleteFunc(slices.Clone(resources), func(r Resource) bool { return e.names(r.Of) == another })
		if len(of) == 0 {
			out = append(out, e.key+" is no resource of the plan that takes a usage key")
			continue
		}
		for _, name := range e.keys() {
			if !slices.ContainsFunc(of, func(r Resource) bool { return r.Asked[name] }) {
				out = append(out, fmt.Sprintf("%s states %s, which the plan does not ask for", e.key, name))
			}
		}
	}
	return out
}

// Write makes a usage file of the blocks, with head and foot as comments
// around them.
func Write(head, foot []string, blocks []Block) ([]byte, error) {
	var out []string
	for _, line := range head {
		out = append(out, comment("", line))
	}
	out = append(out, fmt.Sprintf("version: %d", Version), "resources:")
	for n, block := range blocks {
		if n > 0 {
			out = append(out, "")
		}
		out = append(out, block.text("  ")...)
	}
	out = append(out, "")
	for _, line := range foot {
		out = append(out, comment("", line))
	}
	text := []byte(strings.Join(out, "\n") + "\n")
	return checked(&File{}, text, blocks)
}

// ErrLayout says a file is written in a form Add does not add lines to.
var ErrLayout = errors.New("it is written in a form that lines cannot be added to")

// Add puts the blocks into the text of a usage file, a key of an entry the
// file has under that entry and the others after its last entry, before foot
// when the file ends with it. It only adds lines: every line of the text stays
// as it is.
func Add(text []byte, foot []string, blocks []Block) ([]byte, error) {
	old, err := Parse(text)
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(text, &doc); err != nil {
		return nil, err
	}
	end := "\n"
	if bytes.Contains(text, []byte("\r\n")) {
		end = "\r\n"
	}
	lines := strings.SplitAfter(string(text), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	} else {
		lines[len(lines)-1] += end
	}
	// after holds what to add below a line of the text, counted from 1.
	after := map[int][]string{}
	last := len(lines)
	if n := len(foot); n > 0 && last >= n && slices.EqualFunc(lines[last-n:], foot, func(line, want string) bool {
		return strings.TrimRight(line, "\r\n") == comment("", want)
	}) {
		last -= n
		if strings.TrimSpace(lines[last-1]) == "" {
			last--
		}
	}
	top := doc.Content[0]
	key, resources := child(top, "resources")
	indent := "  "
	switch {
	case key == nil:
		after[last] = append(after[last], "resources:")
	case resources.Kind == yaml.MappingNode && resources.Style&yaml.FlowStyle != 0, resources.Kind != yaml.MappingNode && resources.Value != "":
		return nil, ErrLayout
	case key != top.Content[len(top.Content)-2]:
		last = key.Line
	}
	if resources != nil && len(resources.Content) > 0 {
		indent = strings.Repeat(" ", resources.Content[0].Column-1)
	}
	apart := key != nil && last != key.Line
	for _, block := range blocks {
		entry, values := child(resources, block.Key)
		if entry == nil {
			if apart {
				after[last] = append(after[last], "")
			}
			apart = true
			after[last] = append(after[last], block.text(indent)...)
			continue
		}
		if values.Kind == yaml.MappingNode && values.Style&yaml.FlowStyle != 0 {
			return nil, fmt.Errorf("%w: %s holds its keys in braces", ErrLayout, block.Key)
		}
		inner := indent + "  "
		if len(values.Content) > 0 {
			inner = strings.Repeat(" ", values.Content[0].Column-1)
		}
		after[entry.Line] = append(after[entry.Line], block.keys(inner)...)
	}
	var out strings.Builder
	for n, line := range lines {
		out.WriteString(line)
		for _, add := range after[n+1] {
			out.WriteString(add + end)
		}
	}
	return checked(old, []byte(out.String()), blocks)
}

// checked answers the text when it states what old does and names each key of
// the blocks, so a text that was read wrongly is never written.
func checked(old *File, text []byte, blocks []Block) ([]byte, error) {
	if len(text) > MaxBytes {
		return nil, fmt.Errorf("the plan asks for more keys than fit in a usage file, which holds %d bytes at the most", MaxBytes)
	}
	now, err := Parse(text)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrLayout, err)
	}
	entries := map[string]entry{}
	for _, e := range now.entries {
		entries[e.key] = e
	}
	for _, e := range old.entries {
		is := entries[e.key]
		if !sameValues(e, is) {
			return nil, fmt.Errorf("%w: %s would not state what it does now", ErrLayout, e.key)
		}
	}
	for _, block := range blocks {
		for _, line := range block.Lines {
			if !entries[block.Key].empty[line.Name] {
				return nil, fmt.Errorf("%w: %s of %s would not be read", ErrLayout, line.Name, block.Key)
			}
		}
	}
	return text, nil
}

// child is the key and the value of name in a mapping, nil when it has none.
func child(of *yaml.Node, name string) (key, value *yaml.Node) {
	if of == nil {
		return nil, nil
	}
	for n := 0; n+1 < len(of.Content); n += 2 {
		if of.Content[n].Value == name {
			return of.Content[n], of.Content[n+1]
		}
	}
	return nil, nil
}

func (b Block) text(indent string) []string {
	var out []string
	for _, line := range b.Comment {
		out = append(out, comment(indent, line))
	}
	return append(append(out, indent+keyText(b.Key)+":"), b.keys(indent+"  ")...)
}

func (b Block) keys(indent string) []string {
	var out []string
	for _, line := range b.Lines {
		for _, text := range line.Comment {
			out = append(out, comment(indent, text))
		}
		out = append(out, indent+line.Name+":")
	}
	return out
}

// comment is a comment of one line, whatever the text holds.
func comment(indent, text string) string {
	return strings.TrimRight(indent+"# "+strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f || r == 0x85 || r == 0x2028 || r == 0x2029 {
			return ' '
		}
		return r
	}, text), " ")
}

// plainKey is an address YAML reads as it is written.
var plainKey = regexp.MustCompile(`^[a-z][A-Za-z0-9_.*"/\[\]-]*$`)

// keyText writes an address as a key: with quotes when it holds anything
// YAML could read as more than text. YAML reads every JSON text as itself.
func keyText(key string) string {
	if plainKey.MatchString(key) {
		return key
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	// A text always encodes.
	_ = encoder.Encode(key)
	return strings.TrimSpace(out.String())
}

func sameValues(a, b entry) bool {
	return maps.EqualFunc(a.values, b.values, func(a, b Value) bool {
		return a.Text == b.Text && (a.Number == nil) == (b.Number == nil) && (a.Number == nil || a.Number.Cmp(*b.Number) == 0)
	})
}
