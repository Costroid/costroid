// Package tffiles reads the configuration of a Terraform plan from the .tf
// files it was made of, for a plan that leaves the configuration out, as the
// redacted plan of HCP Terraform does.
//
// It writes the configuration in the form Terraform's JSON output documents
// (https://developer.hashicorp.com/terraform/internals/json-format#configuration-representation),
// so that both are read alike. It parses the files with HashiCorp's own parser
// and evaluates nothing but constants.
//
// A pull request writes these files, so each is bounded in size and depth, and
// a file that cannot be read is named and ends nothing: what it holds is then
// not in the configuration.
package tffiles

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	ctyjson "github.com/zclconf/go-cty/cty/json"
)

const (
	// maxFile bounds a file, and maxFiles the files read of one configuration.
	maxFile  = 1 << 20
	maxFiles = 5000
	// maxCalls bounds the calls of modules, counted once for each time a module
	// is in the configuration, maxDepth how deep they go, and maxWritten the
	// bytes of the files, counted the same way. A few modules that each call
	// the next one twice would otherwise grow without end.
	maxCalls   = 5000
	maxDepth   = 32
	maxWritten = 64 << 20
	// maxNested bounds the brackets inside each other, and maxChained the
	// operators of the expressions that are open at one place. The parser and
	// what walks its tree call themselves on each.
	maxNested  = 200
	maxChained = 2000
	// maxLoop bounds the expression whose for is worked out, in bytes.
	maxLoop = 4 << 10
	// maxExponent bounds a number, which is written out in full.
	maxExponent = 2000
	// manifest lists where terraform init and terraform get put each module.
	manifest = ".terraform/modules/modules.json"
)

// Configuration is what the files of a directory state.
type Configuration struct {
	// JSON is the configuration, as Terraform's JSON output writes it.
	JSON json.RawMessage
	// Unread is a clause on why a module's files, or some of them, were not
	// read, by the module's address with a full stop after it. The root's
	// address is empty.
	Unread map[string]string
}

// ErrNone is returned for a directory that holds no .tf file.
var ErrNone = errors.New("the directory holds no .tf file")

// Read reads the configuration whose root module is in directory.
func Read(directory string) (*Configuration, error) { return ReadWithin(directory, "") }

// ReadWithin is Read for a caller that may read nothing outside within: the
// files of a module that lies elsewhere, by its path or through a link, are
// not opened. An empty within bounds nothing.
func ReadWithin(directory, within string) (*Configuration, error) {
	r := &reader{
		within:    within,
		parsed:    map[string]source{},
		unread:    map[string]string{},
		providers: map[string]any{},
	}
	if r.outside(directory) {
		return nil, ErrNone
	}
	if names, err := configurationFiles(directory); err != nil {
		return nil, err
	} else if len(names) == 0 {
		return nil, ErrNone
	}
	if !r.outside(filepath.Dir(filepath.Join(directory, filepath.FromSlash(manifest)))) {
		r.installed = installedModules(directory)
	}
	root := r.module(directory, "", nil, 0)
	encoded, err := json.Marshal(map[string]any{"provider_config": r.providers, "root_module": root})
	if err != nil {
		return nil, fmt.Errorf("the configuration: %w", err)
	}
	return &Configuration{JSON: encoded, Unread: r.unread}, nil
}

// named is what a sentence calls the module at address.
func named(address string) string {
	return cmp.Or(strings.TrimSuffix(address, "."), "the root module")
}

type reader struct {
	// within is the directory that holds every file the reader opens, empty
	// where any file may be opened.
	within string
	// installed are the directories of the modules Terraform has fetched, by
	// the names of the calls that lead to each, with full stops between them.
	installed map[string]string
	// parsed holds each directory once, however often it is called.
	parsed                map[string]source
	files, calls, written int
	unread                map[string]string
	providers             map[string]any
}

// outside says that the directory, once each link in its path is followed, is
// not one the reader may read. One that cannot be followed is outside.
func (r *reader) outside(directory string) bool {
	if r.within == "" {
		return false
	}
	root, err := filepath.EvalSymlinks(r.within)
	if err != nil {
		return true
	}
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return true
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return true
	}
	relative, err := filepath.Rel(root, resolved)
	return err != nil || !filepath.IsLocal(relative)
}

// source is what the files of one directory hold.
type source struct {
	blocks []*hclsyntax.Block
	size   int
	// unread names the first file of it that was not read, and why says why.
	unread, why string
}

func (s *source) leave(unread, why string) {
	if s.why == "" {
		s.unread, s.why = unread, why
	}
}

// installedModules reads the list Terraform keeps of the modules it fetched.
// Without one, the modules that are beside the configuration are still found.
func installedModules(directory string) map[string]string {
	data, err := readFile(filepath.Join(directory, filepath.FromSlash(manifest)))
	if err != nil {
		return nil
	}
	var list struct {
		Modules []struct{ Key, Dir string }
	}
	if json.Unmarshal(data, &list) != nil {
		return nil
	}
	found := map[string]string{}
	for _, module := range list.Modules {
		if module.Key != "" && module.Dir != "" && !filepath.IsAbs(module.Dir) {
			found[module.Key] = filepath.Join(directory, filepath.FromSlash(module.Dir))
		}
	}
	return found
}

// configurationFiles names the .tf and .tf.json files of a directory.
func configurationFiles(directory string) ([]string, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if name := strings.TrimSuffix(entry.Name(), ".json"); strings.HasSuffix(name, ".tf") && !strings.HasPrefix(entry.Name(), ".") && !entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

var (
	errNotFile = errors.New("it is a link or no file")
	errTooBig  = fmt.Errorf("it is over %d MiB", maxFile>>20)
	errNotHCL  = errors.New("it is not HCL")
	errJSON    = errors.New("it is JSON, and only HCL is read")
	errNested  = errors.New("it nests too deep")
	errNumber  = errors.New("it holds a number that is too large")
)

// readFile reads a file of at most maxFile bytes. A link or a pipe is not
// opened.
func readFile(path string) ([]byte, error) {
	if held, err := os.Lstat(path); err != nil {
		return nil, reasonOf(err)
	} else if !held.Mode().IsRegular() {
		return nil, errNotFile
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, reasonOf(err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxFile+1))
	switch {
	case err != nil:
		return nil, reasonOf(err)
	case len(data) > maxFile:
		return nil, errTooBig
	}
	return data, nil
}

// reasonOf is an error without the path it names.
func reasonOf(err error) error {
	var of *fs.PathError
	if errors.As(err, &of) {
		return of.Err
	}
	return err
}

// parse reads the files of a directory.
func (r *reader) parse(directory string) source {
	if held, ok := r.parsed[directory]; ok {
		return held
	}
	var s source
	names, err := configurationFiles(directory)
	if err != nil {
		s.leave("the directory", "cannot be read: "+reasonOf(err).Error())
	}
	var overrides []*hclsyntax.Block
	for _, name := range names {
		if r.files++; r.files > maxFiles {
			s.leave(name, fmt.Sprintf("is left out: the configuration has more than %d files", maxFiles))
			break
		}
		body, size, err := parseFile(filepath.Join(directory, name))
		if err != nil {
			s.leave(name, "cannot be read: "+err.Error())
			continue
		}
		s.size += size
		if !isOverride(name) {
			s.blocks = append(s.blocks, body.Blocks...)
			continue
		}
		for _, block := range body.Blocks {
			if block.Type != "terraform" {
				overrides = append(overrides, block)
				s.leave(name, "changes blocks of other files, which is not read")
			}
		}
	}
	// Terraform lays these blocks over the ones they name. The reader does not,
	// so it takes neither.
	s.blocks = slices.DeleteFunc(s.blocks, func(block *hclsyntax.Block) bool {
		return slices.ContainsFunc(overrides, func(over *hclsyntax.Block) bool {
			return over.Type == block.Type && slices.Equal(over.Labels, block.Labels)
		})
	})
	r.parsed[directory] = s
	return s
}

func isOverride(name string) bool {
	return name == "override.tf" || strings.HasSuffix(name, "_override.tf")
}

// parseFile parses one file, once its tokens show that it is not too deep, and
// answers its size.
func parseFile(path string) (*hclsyntax.Body, int, error) {
	if strings.HasSuffix(path, ".json") {
		return nil, 0, errJSON
	}
	data, err := readFile(path)
	if err != nil {
		return nil, 0, err
	}
	start := hcl.Pos{Line: 1, Column: 1}
	tokens, diagnostics := hclsyntax.LexConfig(data, "", start)
	if diagnostics.HasErrors() {
		return nil, 0, errNotHCL
	}
	if err := bounded(tokens); err != nil {
		return nil, 0, err
	}
	file, diagnostics := hclsyntax.ParseConfig(data, "", start)
	if diagnostics.HasErrors() {
		return nil, 0, errNotHCL
	}
	body, ok := file.Body.(*hclsyntax.Body)
	if !ok {
		return nil, 0, errNotHCL
	}
	return body, len(data), nil
}

// bounded refuses a file on which the parser would go too deep. It counts the
// operators of each open bracket apart, since a comma, and a line's end outside
// of them, ends an expression.
func bounded(tokens hclsyntax.Tokens) error {
	type level struct {
		opened  hclsyntax.TokenType
		chained int
	}
	open, chained := []level{{opened: hclsyntax.TokenOBrace}}, 0
	for _, token := range tokens {
		last := &open[len(open)-1]
		opens, closes, chains := false, false, false
		switch token.Type {
		case hclsyntax.TokenOBrace, hclsyntax.TokenOParen, hclsyntax.TokenTemplateInterp, hclsyntax.TokenOQuote, hclsyntax.TokenOHeredoc:
			opens = true
		case hclsyntax.TokenOBrack, hclsyntax.TokenTemplateControl:
			// An index follows what it is of, and an if of a template holds
			// what follows it.
			opens, chains = true, true
		case hclsyntax.TokenCBrace, hclsyntax.TokenCBrack, hclsyntax.TokenCParen, hclsyntax.TokenTemplateSeqEnd, hclsyntax.TokenCQuote, hclsyntax.TokenCHeredoc:
			closes = true
		case hclsyntax.TokenComma:
			chained, last.chained = chained-last.chained, 0
		case hclsyntax.TokenNewline, hclsyntax.TokenComment:
			// A comment to the end of a line holds that end.
			if last.opened == hclsyntax.TokenOBrace && bytes.HasSuffix(token.Bytes, []byte("\n")) {
				chained, last.chained = chained-last.chained, 0
			}
		case hclsyntax.TokenNumberLit:
			if _, exponent, found := bytes.Cut(bytes.ToLower(token.Bytes), []byte("e")); found && len(bytes.TrimLeft(exponent, "+-0")) > 3 {
				return errNumber
			}
		case hclsyntax.TokenIdent, hclsyntax.TokenStringLit, hclsyntax.TokenQuotedLit, hclsyntax.TokenEqual, hclsyntax.TokenEOF:
		default:
			chains = true
		}
		if chains {
			last.chained++
			chained++
		}
		if opens {
			open = append(open, level{opened: token.Type})
		}
		if closes && len(open) > 1 {
			chained -= last.chained
			open = open[:len(open)-1]
		}
		if len(open) > maxNested || chained > maxChained {
			return errNested
		}
	}
	return nil
}

// module writes the module in directory. address is the module's own, as
// module.net., and given names the provider configurations its caller hands
// it.
func (r *reader) module(directory, address string, given map[string]string, depth int) map[string]any {
	held := r.parse(directory)
	if held.why != "" {
		r.unread[address] = held.unread + " of " + named(address) + " " + held.why
	}
	m := module{reader: r, directory: directory, address: address, given: given, depth: depth, sources: map[string]string{},
		resources: []any{}, calls: map[string]any{}, variables: map[string]any{}, outputs: map[string]any{}}
	// What a resource and a call read of the providers comes first.
	for _, first := range []string{"terraform", "provider", ""} {
		for _, block := range held.blocks {
			if kind := block.Type; kind == first || first == "" && kind != "terraform" && kind != "provider" {
				m.add(block)
			}
		}
	}
	return map[string]any{"resources": m.resources, "module_calls": m.calls, "variables": m.variables, "outputs": m.outputs}
}

// module is a module while it is written.
type module struct {
	reader             *reader
	directory, address string
	given              map[string]string
	depth              int
	// sources are the providers' own addresses, by the names the module gives
	// them.
	sources                   map[string]string
	resources                 []any
	calls, variables, outputs map[string]any
}

// requires reads the addresses of the providers.
func (m *module) requires(terraform *hclsyntax.Body) {
	for _, block := range terraform.Blocks {
		if block.Type != "required_providers" {
			continue
		}
		for name, attribute := range block.Body.Attributes {
			value, diagnostics := attribute.Expr.Value(nil)
			if diagnostics.HasErrors() || !value.IsWhollyKnown() || value.IsNull() || !value.Type().IsObjectType() || !value.Type().HasAttribute("source") {
				continue
			}
			if source := value.GetAttr("source"); source.Type() == cty.String && !source.IsNull() {
				m.sources[name] = source.AsString()
			}
		}
	}
}

// labels is how many labels a block of each kind has.
var labels = map[string]int{"provider": 1, "variable": 1, "output": 1, "module": 1, "resource": 2, "data": 2}

func (m *module) add(block *hclsyntax.Block) {
	if block.Type == "terraform" {
		m.requires(block.Body)
	}
	if n, known := labels[block.Type]; !known || len(block.Labels) != n {
		return
	}
	name := block.Labels[0]
	switch block.Type {
	case "provider":
		m.provider(name, block.Body)
	case "variable":
		variable := map[string]any{}
		if attribute, ok := block.Body.Attributes["default"]; ok {
			if value, ok := constant(attribute.Expr); ok {
				variable["default"] = value
			}
		}
		m.variables[name] = variable
	case "output":
		if attribute, ok := block.Body.Attributes["value"]; ok {
			m.outputs[name] = map[string]any{"expression": expression(attribute.Expr)}
		}
	case "module":
		m.call(name, block.Body)
	default:
		m.resource(block.Type, name, block.Labels[1], block.Body)
	}
}

// provider writes a provider's configuration under its name, with its alias
// where it has one.
func (m *module) provider(name string, body *hclsyntax.Body) {
	key := name
	if attribute, ok := body.Attributes["alias"]; ok {
		value, diagnostics := attribute.Expr.Value(nil)
		if diagnostics.HasErrors() || value.Type() != cty.String || value.IsNull() || !value.IsKnown() {
			return
		}
		key += "." + value.AsString()
	}
	m.reader.providers[m.ownKey(key)] = map[string]any{
		"name": name, "full_name": m.fullName(name), "expressions": expressions(body, "alias", "version"),
	}
}

func (m *module) ownKey(name string) string {
	if m.address == "" {
		return name
	}
	return strings.TrimSuffix(m.address, ".") + ":" + name
}

// providerKey is the key of the provider configuration that name means in the
// module: its own, or the one its caller hands it.
func (m *module) providerKey(name string) string {
	own := m.ownKey(name)
	if _, ok := m.reader.providers[own]; ok || m.address == "" {
		return own
	}
	if key, ok := m.given[name]; ok {
		return key
	}
	return name
}

func (m *module) fullName(name string) string {
	source, ok := m.sources[name]
	if !ok {
		source = "hashicorp/" + name
	}
	if strings.Count(source, "/") == 1 {
		source = "registry.terraform.io/" + source
	}
	return source
}

func (m *module) resource(kind, resourceType, name string, body *hclsyntax.Body) {
	of, _, _ := strings.Cut(resourceType, "_")
	if attribute, ok := body.Attributes["provider"]; ok {
		if of, ok = providerNamed(attribute.Expr); !ok {
			return
		}
	}
	key := m.providerKey(of)
	if _, ok := m.reader.providers[key]; !ok {
		base, _, _ := strings.Cut(of, ".")
		m.reader.providers[key] = map[string]any{"name": base, "full_name": m.fullName(base)}
	}
	address, mode := resourceType+"."+name, "managed"
	if kind == "data" {
		address, mode = "data."+address, "data"
	}
	resource := map[string]any{
		"address": address, "mode": mode, "type": resourceType, "name": name, "provider_config_key": key,
		"expressions": expressions(body, "count", "for_each", "provider", "depends_on", "lifecycle", "provisioner", "connection"),
	}
	if attribute, ok := body.Attributes["for_each"]; ok {
		resource["for_each_expression"] = expression(attribute.Expr)
	}
	m.resources = append(m.resources, resource)
}

// call writes the call of a module, with the module itself where its files
// are found.
func (m *module) call(name string, body *hclsyntax.Body) {
	address := m.address + "module." + name + "."
	written := map[string]any{"expressions": expressions(body, "source", "version", "providers", "count", "for_each", "depends_on")}
	if attribute, ok := body.Attributes["for_each"]; ok {
		written["for_each_expression"] = expression(attribute.Expr)
	}
	m.calls[name] = written
	directory, found := m.moduleDirectory(address, body)
	switch m.reader.calls++; {
	case !found:
		m.reader.unread[address] = "the files of " + named(address) + " are not there: run terraform get first"
		return
	case m.reader.calls > maxCalls:
		m.reader.unread[address] = fmt.Sprintf("%s is left out: the configuration calls modules more than %d times", named(address), maxCalls)
		return
	case m.depth+1 > maxDepth:
		m.reader.unread[address] = fmt.Sprintf("%s is left out: it is more than %d modules deep", named(address), maxDepth)
		return
	}
	if m.reader.written += m.reader.parse(directory).size; m.reader.written > maxWritten {
		m.reader.unread[address] = fmt.Sprintf("%s is left out: the modules, counted at each call, are over %d MiB", named(address), maxWritten>>20)
		return
	}
	given := map[string]string{}
	if attribute, ok := body.Attributes["providers"]; ok {
		if list, ok := attribute.Expr.(*hclsyntax.ObjectConsExpr); ok {
			for _, item := range list.Items {
				inside, named := providerNamed(item.KeyExpr)
				outside, known := providerNamed(item.ValueExpr)
				if named && known {
					given[inside] = m.providerKey(outside)
				}
			}
		}
	} else {
		// A module inherits its caller's configurations that have no alias.
		for inside, key := range m.given {
			if !strings.Contains(inside, ".") {
				given[inside] = key
			}
		}
	}
	written["module"] = m.reader.module(directory, address, given, m.depth+1)
}

// moduleDirectory finds the files of a called module: where Terraform's own
// list says they are, or beside the caller's.
func (m *module) moduleDirectory(address string, body *hclsyntax.Body) (string, bool) {
	key := strings.TrimSuffix(strings.ReplaceAll("."+address, ".module.", "."), ".")[1:]
	directory, found := m.reader.installed[key]
	if !found {
		attribute, ok := body.Attributes["source"]
		if !ok {
			return "", false
		}
		value, diagnostics := attribute.Expr.Value(nil)
		if diagnostics.HasErrors() || value.Type() != cty.String || value.IsNull() || !value.IsKnown() {
			return "", false
		}
		source := value.AsString()
		if !strings.HasPrefix(source, "./") && !strings.HasPrefix(source, "../") {
			return "", false
		}
		directory = filepath.Join(m.directory, filepath.FromSlash(source))
	}
	if m.reader.outside(directory) {
		return "", false
	}
	names, err := configurationFiles(directory)
	return directory, err == nil && len(names) > 0
}

// providerNamed reads a provider's name and alias, written as aws.east or as
// "aws.east".
func providerNamed(e hclsyntax.Expression) (string, bool) {
	if key, ok := e.(*hclsyntax.ObjectConsKeyExpr); ok {
		e = key.Wrapped
	}
	if value, ok := constant(e); ok {
		var text string
		return text, json.Unmarshal(value, &text) == nil && text != ""
	}
	traversal, ok := e.(*hclsyntax.ScopeTraversalExpr)
	if !ok {
		return "", false
	}
	var names []string
	for _, step := range traversal.Traversal {
		switch step := step.(type) {
		case hcl.TraverseRoot:
			names = append(names, step.Name)
		case hcl.TraverseAttr:
			names = append(names, step.Name)
		default:
			return "", false
		}
	}
	return strings.Join(names, "."), len(names) > 0
}

// expressions writes the arguments of a block, those of leave left out. A
// block that dynamic makes is not written, as Terraform writes none.
func expressions(body *hclsyntax.Body, leave ...string) map[string]any {
	written := map[string]any{}
	for name, attribute := range body.Attributes {
		if !slices.Contains(leave, name) {
			written[name] = expression(attribute.Expr)
		}
	}
	for _, block := range body.Blocks {
		if block.Type == "dynamic" || slices.Contains(leave, block.Type) {
			continue
		}
		list, _ := written[block.Type].([]any)
		written[block.Type] = append(list, expressions(block.Body))
	}
	return written
}

// expression writes a constant with its value, and any other expression with
// what it refers to.
func expression(e hclsyntax.Expression) map[string]any {
	var references []string
	for _, traversal := range e.Variables() {
		references = append(references, referencesOf(traversal)...)
	}
	if len(references) > 0 {
		written := map[string]any{"references": references}
		if texts := literals(e); len(texts) > 0 {
			written[Literals] = texts
		}
		return written
	}
	if value, ok := constant(e); ok {
		return map[string]any{"constant_value": value}
	}
	return map[string]any{}
}

// Literals is the one key of an expression that Terraform's JSON output has no
// part of: the texts that a list holds beside what it refers to.
const Literals = "costroid_literals"

// literals answers the texts that a list writes out, through the brackets and
// the functions that join lists or change their kind. Terraform's JSON output
// leaves them out where the list also refers to something.
func literals(e hclsyntax.Expression) (texts []string) {
	switch e := e.(type) {
	case *hclsyntax.ParenthesesExpr:
		return literals(e.Expression)
	case *hclsyntax.FunctionCallExpr:
		if slices.Contains([]string{"compact", "concat", "distinct", "flatten", "setunion", "sort", "tolist", "toset"}, e.Name) {
			for _, argument := range e.Args {
				texts = append(texts, literals(argument)...)
			}
		}
	case *hclsyntax.TupleConsExpr:
		for _, item := range e.Exprs {
			value, ok := constant(item)
			var text string
			if ok && json.Unmarshal(value, &text) == nil && text != "" {
				texts = append(texts, text)
			} else if !ok {
				texts = append(texts, literals(item)...)
			}
		}
	}
	return texts
}

// constant works out an expression that refers to nothing. One with a for
// inside another, or with a long one, is left as it is: its work grows with
// their product.
func constant(e hclsyntax.Expression) (json.RawMessage, bool) {
	if len(e.Variables()) > 0 {
		return nil, false
	}
	loops := 0
	_ = hclsyntax.VisitAll(e, func(node hclsyntax.Node) hcl.Diagnostics {
		if _, loop := node.(*hclsyntax.ForExpr); loop {
			loops++
		}
		return nil
	})
	if at := e.Range(); loops > 1 || loops == 1 && at.End.Byte-at.Start.Byte > maxLoop {
		return nil, false
	}
	value, diagnostics := e.Value(nil)
	if diagnostics.HasErrors() || !value.IsWhollyKnown() {
		return nil, false
	}
	small := true
	_ = cty.Walk(value, func(_ cty.Path, part cty.Value) (bool, error) {
		if part.Type() == cty.Number && !part.IsNull() {
			exponent := part.AsBigFloat().MantExp(nil)
			small = small && exponent < maxExponent && exponent > -maxExponent
		}
		return true, nil
	})
	if !small {
		return nil, false
	}
	encoded, err := ctyjson.Marshal(value, value.Type())
	return encoded, err == nil
}

// referencesOf writes what a traversal refers to, from the whole of it down to
// the object: aws_lb.web.arn and aws_lb.web.
func referencesOf(traversal hcl.Traversal) []string {
	var steps []string
	at := ""
	for _, step := range traversal {
		switch step := step.(type) {
		case hcl.TraverseRoot:
			at = step.Name
		case hcl.TraverseAttr:
			at += "." + step.Name
		case hcl.TraverseIndex:
			key, err := ctyjson.Marshal(step.Key, step.Key.Type())
			if err != nil {
				return written(steps, traversal.RootName())
			}
			at += "[" + string(key) + "]"
		default:
			return written(steps, traversal.RootName())
		}
		steps = append(steps, at)
	}
	return written(steps, traversal.RootName())
}

// written picks the steps Terraform lists, the longest first.
func written(steps []string, root string) []string {
	least := 1
	switch root {
	case "data":
		least = 2
	case "count", "each", "path", "terraform", "self":
		// One value, whatever is read of it.
		return steps[min(1, len(steps)-1):min(2, len(steps))]
	}
	if len(steps) <= least {
		return steps[max(0, len(steps)-1):]
	}
	kept := slices.Clone(steps[least:])
	slices.Reverse(kept)
	return kept
}
