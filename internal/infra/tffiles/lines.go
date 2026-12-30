package tffiles

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
)

// Setting is one argument of a block to give another value.
type Setting struct {
	// Path is the argument's, as type or root_block_device[0].volume_type.
	Path string
	// From is the value the plan states, and To the one to write. Each is the
	// JSON of a text, a whole number or a bool, and From is null where the plan
	// states none.
	From, To json.RawMessage
}

// name is the argument's own name, and blocks are the ones around it.
func (s Setting) name() (blocks []string, name string) {
	steps := strings.Split(strings.ReplaceAll(s.Path, "[0]", ""), ".")
	return steps[:len(steps)-1], steps[len(steps)-1]
}

// Lines are lines of a file and the ones to put in their place.
type Lines struct {
	// From and To are the first and the last line replaced, counted from 1.
	From, To int
	New      []string
}

const (
	// maxNewLines and maxNewLine bound the lines written, and the bytes of each.
	maxNewLines = 20
	maxNewLine  = 400
)

// generated matches the comment that a program puts at the top of a file it
// writes, and writes again.
var generated = regexp.MustCompile(`(?i)\bgenerated (?:by|from|file|code)\b|\bdo not (?:edit|modify)\b|\bauto-?generated\b`)

// Written finds the one block of a resource of the directory's own files and
// answers the name and the text of its file. It refuses a block whose settings
// cannot be changed in that one place, and the error says why: a file of the
// directory that is not read, or that lays its blocks over others, a file that a
// program writes, a setting whose change Terraform ignores, and one that
// another expression reads.
func Written(directory, kind, name string, settings []Setting) (file string, text []byte, err error) {
	names, err := planned(directory)
	if err != nil {
		return "", nil, reasonOf(err)
	}
	var (
		block  *hclsyntax.Block
		bodies []*hclsyntax.Body
	)
	for _, of := range names {
		if !strings.HasSuffix(of, ".tf") || isOverride(of) {
			return "", nil, fmt.Errorf("%s can change blocks of other files", of)
		}
		held, err := readFile(filepath.Join(directory, of))
		if err != nil {
			return "", nil, fmt.Errorf("%s: %w", of, err)
		}
		body, err := parseText(held)
		if err != nil {
			return "", nil, fmt.Errorf("%s: %w", of, err)
		}
		bodies = append(bodies, body)
		if own, err := resourceIn(body, kind, name); err == nil {
			if block != nil {
				return "", nil, errTwice
			}
			block, file, text = own, of, held
		}
	}
	switch {
	case block == nil:
		return "", nil, errNoBlock
	case isGenerated(text):
		return "", nil, errors.New("a program writes the file")
	case ignored(block, settings):
		return "", nil, errors.New("the block ignores changes of the setting")
	case slices.ContainsFunc(bodies, func(body *hclsyntax.Body) bool { return isRead(body, block, settings) }):
		return "", nil, errors.New("another expression reads the setting")
	}
	return file, text, nil
}

var (
	errNoBlock = errors.New("it holds no such block")
	errTwice   = errors.New("it holds the block twice")
)

// Rewritten answers the lines that give the block of a resource the settings.
// The value of each has to be written as it is in the block, or not at all, and
// the lines hold all that terraform fmt changes with them. The error says why a
// file cannot be changed so.
func Rewritten(text []byte, kind, name string, settings []Setting) (Lines, error) {
	if bytes.IndexByte(text, '\r') >= 0 {
		return Lines{}, errors.New("its lines end as on Windows")
	}
	body, err := argumentsOf(text, kind, name, settings)
	if err != nil {
		return Lines{}, err
	}
	var (
		edits []replacement
		added []string
		after = -1
	)
	for n, setting := range settings {
		_, argument := setting.name()
		written := body.Attributes[argument]
		if written == nil {
			added = append(added, argument+" = "+string(setting.To))
			continue
		}
		if !holds(written.Expr, setting.From) {
			return Lines{}, fmt.Errorf("%s is not the plain value that the plan states", argument)
		}
		at := written.Expr.Range()
		edits = append(edits, replacement{at.Start.Byte, at.End.Byte, string(setting.To)})
		if n == 0 {
			after = at.End.Byte
		}
	}
	if len(added) > 0 {
		if after < 0 {
			after = lastArgument(body)
		}
		line := bytes.IndexByte(text[max(after, 0):], '\n')
		if after < 0 || line < 0 {
			return Lines{}, errors.New("the block has no line to write after")
		}
		start := bytes.LastIndexByte(text[:after], '\n') + 1
		indent := string(text[start : start+len(text[start:])-len(bytes.TrimLeft(text[start:], " \t"))])
		edits = append(edits, replacement{after + line, after + line, "\n" + indent + strings.Join(added, "\n"+indent)})
	}
	changed := replace(text, edits)
	if bytes.Equal(hclwrite.Format(text), text) {
		changed = hclwrite.Format(changed)
	}
	if err := gives(text, changed, kind, name, settings); err != nil {
		return Lines{}, err
	}
	return linesBetween(string(text), string(changed))
}

// replacement puts text in the place of the bytes from from to to.
type replacement struct {
	from, to int
	text     string
}

func replace(text []byte, edits []replacement) []byte {
	slices.SortFunc(edits, func(a, b replacement) int { return b.from - a.from })
	out := slices.Clone(text)
	for _, edit := range edits {
		out = slices.Concat(out[:edit.from], []byte(edit.text), out[edit.to:])
	}
	return out
}

// parseText parses the text of a file, once its tokens show that it is not too
// deep.
func parseText(data []byte) (*hclsyntax.Body, error) {
	start := hcl.Pos{Line: 1, Column: 1}
	tokens, diagnostics := hclsyntax.LexConfig(data, "", start)
	if diagnostics.HasErrors() {
		return nil, errNotHCL
	}
	if err := bounded(tokens); err != nil {
		return nil, err
	}
	file, diagnostics := hclsyntax.ParseConfig(data, "", start)
	if diagnostics.HasErrors() {
		return nil, errNotHCL
	}
	body, ok := file.Body.(*hclsyntax.Body)
	if !ok {
		return nil, errNotHCL
	}
	return body, nil
}

func resourceIn(body *hclsyntax.Body, kind, name string) (*hclsyntax.Block, error) {
	var found *hclsyntax.Block
	for _, block := range body.Blocks {
		if block.Type != "resource" || !slices.Equal(block.Labels, []string{kind, name}) {
			continue
		}
		if found != nil {
			return nil, errTwice
		}
		found = block
	}
	if found == nil {
		return nil, errNoBlock
	}
	return found, nil
}

// argumentsOf is the body that holds the settings, which all stand in one.
func argumentsOf(text []byte, kind, name string, settings []Setting) (*hclsyntax.Body, error) {
	if len(settings) == 0 {
		return nil, errors.New("there is nothing to change")
	}
	if len(text) > maxFile {
		return nil, errTooBig
	}
	whole, err := parseText(text)
	if err != nil {
		return nil, err
	}
	block, err := resourceIn(whole, kind, name)
	if err != nil {
		return nil, err
	}
	around, _ := settings[0].name()
	for _, setting := range settings[1:] {
		if blocks, _ := setting.name(); !slices.Equal(blocks, around) {
			return nil, errors.New("the settings stand in more than one block")
		}
	}
	for _, inner := range around {
		var next []*hclsyntax.Block
		for _, held := range block.Body.Blocks {
			switch {
			case held.Type == inner:
				next = append(next, held)
			case held.Type == "dynamic" && slices.Equal(held.Labels, []string{inner}):
				return nil, fmt.Errorf("a dynamic block makes %s", inner)
			}
		}
		if len(next) != 1 {
			return nil, fmt.Errorf("it writes %s %d times", inner, len(next))
		}
		block = next[0]
	}
	return block.Body, nil
}

// holds says that the expression is a plain value, and the one the JSON is of.
func holds(expression hclsyntax.Expression, stated json.RawMessage) bool {
	switch e := expression.(type) {
	case *hclsyntax.LiteralValueExpr:
	case *hclsyntax.TemplateExpr:
		if !e.IsStringLiteral() {
			return false
		}
	default:
		return false
	}
	value, diagnostics := expression.Value(nil)
	if diagnostics.HasErrors() || value.IsNull() {
		return false
	}
	text, err := convert.Convert(value, cty.String)
	var want any
	return err == nil && json.Unmarshal(stated, &want) == nil && want != nil && text.AsString() == strings.Trim(string(stated), `"`)
}

// lastArgument is where the last argument that takes one line ends, below zero
// where there is none.
func lastArgument(body *hclsyntax.Body) int {
	last := -1
	for _, attribute := range body.Attributes {
		if at := attribute.SrcRange; at.Start.Line == at.End.Line {
			last = max(last, at.End.Byte)
		}
	}
	return last
}

// gives checks the changed text against the one it was made of: the block holds
// each setting at its new value and every other argument as it was, and as many
// blocks stand in the file.
func gives(text, changed []byte, kind, name string, settings []Setting) error {
	broken := errors.New("the file cannot be changed so")
	before, err := argumentsOf(text, kind, name, settings)
	if err != nil {
		return err
	}
	after, err := argumentsOf(changed, kind, name, settings)
	if err != nil {
		return broken
	}
	want := map[string]bool{}
	for name := range before.Attributes {
		want[name] = true
	}
	for _, setting := range settings {
		_, argument := setting.name()
		if want[argument] = true; after.Attributes[argument] == nil || !holds(after.Attributes[argument].Expr, setting.To) {
			return broken
		}
	}
	if len(after.Attributes) != len(want) || len(after.Blocks) != len(before.Blocks) {
		return broken
	}
	return nil
}

// linesBetween are the lines that make the one text the other. Where lines are
// only added, the one before them is held too, because a suggestion takes the
// place of a line.
func linesBetween(text, changed string) (Lines, error) {
	was, is := strings.Split(text, "\n"), strings.Split(changed, "\n")
	top, end := 0, 0
	for top < min(len(was), len(is)) && was[top] == is[top] {
		top++
	}
	for end < min(len(was), len(is))-top && was[len(was)-1-end] == is[len(is)-1-end] {
		end++
	}
	if top == len(was)-end && top > 0 {
		top--
	}
	lines := Lines{From: top + 1, To: len(was) - end, New: is[top : len(is)-end]}
	if lines.To < lines.From || len(lines.New) == 0 || len(lines.New) > maxNewLines {
		return Lines{}, errors.New("the change has no lines, or too many")
	}
	for _, line := range lines.New {
		// A fence of a suggestion must not end inside it.
		if len(line) > maxNewLine || strings.Contains(line, "```") || strings.ContainsFunc(line, unprintable) {
			return Lines{}, errors.New("a line of it cannot stand in a suggestion")
		}
	}
	return lines, nil
}

// unprintable is a character that hides, or turns around, what a line says.
func unprintable(r rune) bool {
	switch {
	case r == '\t':
		return false
	case r < ' ', r >= 0x7f && r < 0xa0, r == '\u00ad', r == '\u061c', r == '\ufeff', r == '\ufffd':
		return true
	}
	return r >= '\u200b' && r <= '\u200f' || r >= '\u2028' && r <= '\u202e' || r >= '\u2060' && r <= '\u206f'
}

// isGenerated reads the comments above the first block of a file.
func isGenerated(text []byte) bool {
	tokens, _ := hclsyntax.LexConfig(text, "", hcl.Pos{Line: 1, Column: 1})
	for _, token := range tokens {
		switch token.Type {
		case hclsyntax.TokenNewline:
		case hclsyntax.TokenComment:
			if generated.Match(token.Bytes) {
				return true
			}
		default:
			return false
		}
	}
	return false
}

// ignored says that the block's lifecycle leaves a change of one of the settings
// out.
func ignored(block *hclsyntax.Block, settings []Setting) bool {
	for _, inner := range block.Body.Blocks {
		list := inner.Body.Attributes["ignore_changes"]
		if inner.Type != "lifecycle" || list == nil {
			continue
		}
		tuple, ok := list.Expr.(*hclsyntax.TupleConsExpr)
		if !ok {
			return true
		}
		for _, item := range tuple.Exprs {
			traversal, diagnostics := hcl.AbsTraversalForExpr(item)
			if diagnostics.HasErrors() || slices.ContainsFunc(settings, func(setting Setting) bool {
				first, _, _ := strings.Cut(strings.ReplaceAll(setting.Path, "[0]", ""), ".")
				return traversal.RootName() == first
			}) {
				return true
			}
		}
	}
	return false
}

// isRead says that an expression of the body reads one of the settings from
// block, or reads the block whole.
func isRead(body *hclsyntax.Body, block *hclsyntax.Block, settings []Setting) bool {
	finder := &readFinder{kind: block.Labels[0], name: block.Labels[1], settings: settings, seen: map[hclsyntax.Node]bool{}}
	_ = hclsyntax.Walk(body, finder)
	return finder.found
}

// readFinder walks the expressions that name a resource. What follows an index
// or a splat is an expression around the one that names it, which the walk
// meets first.
type readFinder struct {
	kind, name string
	settings   []Setting
	seen       map[hclsyntax.Node]bool
	found      bool
}

func (f *readFinder) Enter(node hclsyntax.Node) hcl.Diagnostics {
	switch e := node.(type) {
	case *hclsyntax.Attribute:
		if e.Name == "depends_on" || e.Name == "replace_triggered_by" {
			f.skip(e.Expr)
		}
	case *hclsyntax.RelativeTraversalExpr:
		f.follow(e.Source, e.Traversal)
	case *hclsyntax.SplatExpr:
		if each, ok := e.Each.(*hclsyntax.RelativeTraversalExpr); ok {
			f.follow(e.Source, each.Traversal)
		}
	case *hclsyntax.ForExpr:
		f.loop(e)
	case *hclsyntax.ScopeTraversalExpr:
		if !f.seen[e] && f.names(e.Traversal) {
			f.read(e.Traversal[2:])
		}
	}
	return nil
}

func (f *readFinder) Exit(hclsyntax.Node) hcl.Diagnostics { return nil }

// skip marks the resources an expression names as read already.
func (f *readFinder) skip(expression hclsyntax.Expression) {
	_ = hclsyntax.VisitAll(expression, func(node hclsyntax.Node) hcl.Diagnostics {
		f.seen[node] = true
		return nil
	})
}

// follow reads the steps after an expression that is the resource, or one or
// all of its instances.
func (f *readFinder) follow(source hclsyntax.Expression, steps hcl.Traversal) {
	for {
		switch e := source.(type) {
		case *hclsyntax.IndexExpr:
			source = e.Collection
			continue
		case *hclsyntax.ParenthesesExpr:
			source = e.Expression
			continue
		case *hclsyntax.ScopeTraversalExpr:
			if f.names(e.Traversal) && len(attributesOf(e.Traversal[2:])) == 0 {
				f.seen[e] = true
				f.read(steps)
			}
		}
		return
	}
}

// loop reads what a for expression takes of each instance, where it goes over the
// instances of the resource.
func (f *readFinder) loop(e *hclsyntax.ForExpr) {
	over, ok := e.CollExpr.(*hclsyntax.ScopeTraversalExpr)
	if !ok || !f.names(over.Traversal) || len(over.Traversal) > 2 {
		return
	}
	f.seen[over] = true
	for _, part := range []hclsyntax.Expression{e.KeyExpr, e.ValExpr, e.CondExpr} {
		if part == nil {
			continue
		}
		_ = hclsyntax.VisitAll(part, func(node hclsyntax.Node) hcl.Diagnostics {
			if each, ok := node.(*hclsyntax.ScopeTraversalExpr); ok && each.Traversal.RootName() == e.ValVar {
				f.read(each.Traversal[1:])
			}
			return nil
		})
	}
}

func (f *readFinder) names(traversal hcl.Traversal) bool {
	if len(traversal) < 2 || traversal.RootName() != f.kind {
		return false
	}
	name, ok := traversal[1].(hcl.TraverseAttr)
	return ok && name.Name == f.name
}

// read notes a reader of the steps under the resource.
func (f *readFinder) read(steps hcl.Traversal) {
	names := attributesOf(steps)
	f.found = f.found || len(names) == 0 || slices.ContainsFunc(f.settings, func(setting Setting) bool {
		blocks, name := setting.name()
		path := append(slices.Clone(blocks), name)
		shared := min(len(path), len(names))
		return slices.Equal(path[:shared], names[:shared])
	})
}

func attributesOf(steps hcl.Traversal) []string {
	var names []string
	for _, step := range steps {
		if name, ok := step.(hcl.TraverseAttr); ok {
			names = append(names, name.Name)
		}
	}
	return names
}
