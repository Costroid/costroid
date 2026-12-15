// Package mapping reads the files that say how a resource type of a plan is
// priced: for each part of its cost, the price list attributes that pick one
// price and the quantity a month, each a CEL expression over the resource's
// attributes and the usage file.
//
// A file is strict YAML, and every expression is compiled and type-checked
// when the files load: an attribute path the provider's schema does not
// define, or a usage key the file does not declare, fails the load. A
// program runs under a cost limit, sees no clock and never sees a price: it
// answers text and quantities, and the estimate multiplies in decimal.
//
// Two helpers lower a priced part's quality, and nothing else does. attr(path,
// default) that falls back to its default because the plan does not know the
// value gives defaulted_attribute, and usage(key) gives assumed_usage. The
// tags are ordered: complete, assumed_usage, defaulted_attribute, then
// unsupported, and a resource takes the worst of its parts.
package mapping

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Costroid/costroid/internal/focusfile"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/common/types/ref"
	"cel.dev/cel-go/ext"
	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/plan"
)

// Schema is the format a mapping file states.
const Schema = "costroid.mapping/v1"

// CostLimit bounds what one program may compute. The costliest program of the
// mappings shipped costs under a tenth of it.
const CostLimit = 10_000

// Quality says how much of a priced part the plan stated.
type Quality int

// The quality tags, from best to worst.
const (
	Complete Quality = iota
	AssumedUsage
	DefaultedAttribute
	Unsupported
)

var qualityNames = []string{"complete", "assumed_usage", "defaulted_attribute", "unsupported"}

func (q Quality) String() string { return qualityNames[q] }

// Mapping is one file: how one resource type of one provider is priced.
type Mapping struct {
	Schema   string `yaml:"schema"`
	Provider string `yaml:"provider"`
	Type     string `yaml:"type"`
	// ProviderVersion and SchemaVersion are the provider release and the
	// type's schema version the paths were checked against.
	ProviderVersion string `yaml:"provider_version"`
	SchemaVersion   int    `yaml:"schema_version"`
	// Sources are the pages the file's rules come from.
	Sources []Source `yaml:"sources"`
	// Usage declares the usage keys the file reads.
	Usage map[string]UsageKey `yaml:"usage"`
	// NotPriced names the parts of the type's cost the file does not price.
	NotPriced  []NotPriced `yaml:"not_priced"`
	Components []Component `yaml:"components"`

	file string
}

// Source is a page or file a rule of the file comes from: its URL, the day
// it was read and what it is the source of, with the SHA-256 of the bytes
// read, or, for a page read through a reader that gives its text and not its
// bytes, the words the rule relies on.
type Source struct {
	URL       string `yaml:"url"`
	Retrieved string `yaml:"retrieved"`
	For       string `yaml:"for"`
	SHA256    string `yaml:"sha256"`
	Quote     string `yaml:"quote"`
}

// UsageKey is a usage key a file reads: a number with its unit, or a text
// from a closed list.
type UsageKey struct {
	Kind        string   `yaml:"kind"`
	Unit        string   `yaml:"unit"`
	Values      []string `yaml:"values"`
	Description string   `yaml:"description"`
}

// NotPriced is a part of the type's cost the file does not price.
type NotPriced struct {
	Name   string `yaml:"name"`
	Reason string `yaml:"reason"`
}

// Component is one part of a resource's cost: one price, picked by its
// attributes, times a quantity a month.
type Component struct {
	Name    string `yaml:"name"`
	Service string `yaml:"service"`
	Class   string `yaml:"class"`
	// Category is the FOCUS ServiceCategory of the part's rows.
	Category string `yaml:"category"`
	// Unit is the PricingUnit the price must state.
	Unit string `yaml:"unit"`
	// When, a CEL bool, says whether the resource has this part at all.
	When string `yaml:"when"`
	// Where maps a price list attribute to a CEL text its value must equal.
	Where map[string]string `yaml:"where"`
	// WhereEnds maps a price list attribute to a CEL text its value must end
	// with, after a hyphen, as AWS's usageType ends after its location's
	// prefix: the one value of the price list that does is asked for.
	WhereEnds map[string]string `yaml:"where_ends"`
	// Quantity is a CEL int: how many units a month. A usage number with a
	// fraction can be a quantity only on its own, as usage("data_gb"): CEL
	// has no decimal, so the engine reads that one value exactly itself.
	Quantity string `yaml:"quantity"`
	// Times, a decimal, multiplies the quantity, as 0.0009765625 turns MiBps
	// into the 1,024ths of a GiBps a price states.
	Times string `yaml:"times"`

	when, quantity   cel.Program
	where, whereEnds map[string]cel.Program
	// alone is the usage key the quantity is on its own, empty when the
	// quantity is any other expression.
	alone string
	times *decimal.Decimal
}

// Set is the mappings, by provider and type.
type Set struct {
	byType map[string]*Mapping
}

// Lookup answers the mapping of a provider's resource type.
func (s *Set) Lookup(provider, resourceType string) (*Mapping, bool) {
	m, ok := s.byType[provider+" "+resourceType]
	return m, ok
}

// Declared says whether a mapping of resourceType exists and reads key.
func (s *Set) Declared(resourceType, key string) (known, mapped bool) {
	for _, m := range s.byType {
		if m.Type == resourceType {
			_, known = m.Usage[key]
			return known, true
		}
	}
	return false, false
}

// Reads says whether any mapping reads the usage key.
func (s *Set) Reads(key string) bool {
	for _, m := range s.byType {
		if _, ok := m.Usage[key]; ok {
			return true
		}
	}
	return false
}

// schemaFile is what scripts/infra-schema writes of a provider's schema.
type schemaFile struct {
	Provider string `json:"provider"`
	Version  string `json:"version"`
	Types    map[string]struct {
		SchemaVersion int               `json:"schema_version"`
		Paths         map[string]string `json:"paths"`
	} `json:"types"`
}

var (
	nameText   = regexp.MustCompile(`^[a-z][a-z0-9 ]{0,39}$`)
	usageName  = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	indexes    = regexp.MustCompile(`\[[0-9]+\]`)
	classNames = []string{"ondemand"}
	unitKinds  = []string{"number", "text"}
)

// Load reads every mapping under dir of files: each provider's directory
// holds schema.json and one YAML file per type.
func Load(files fs.FS) (*Set, error) {
	set := &Set{byType: map[string]*Mapping{}}
	providers, err := fs.ReadDir(files, ".")
	if err != nil {
		return nil, err
	}
	for _, dir := range providers {
		if !dir.IsDir() {
			continue
		}
		text, err := fs.ReadFile(files, path.Join(dir.Name(), "schema.json"))
		if err != nil {
			return nil, err
		}
		var schema schemaFile
		if err := json.Unmarshal(text, &schema); err != nil {
			return nil, fmt.Errorf("%s/schema.json: %w", dir.Name(), err)
		}
		names, err := fs.Glob(files, path.Join(dir.Name(), "*.yaml"))
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			text, err := fs.ReadFile(files, name)
			if err != nil {
				return nil, err
			}
			m, err := parse(name, text, schema)
			if err != nil {
				return nil, err
			}
			key := m.Provider + " " + m.Type
			if _, twice := set.byType[key]; twice {
				return nil, fmt.Errorf("%s: a second mapping of %s", name, m.Type)
			}
			set.byType[key] = m
		}
	}
	return set, nil
}

func parse(file string, text []byte, schema schemaFile) (*Mapping, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	decoder.KnownFields(true)
	m := &Mapping{file: file}
	if err := decoder.Decode(m); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	fail := func(format string, args ...any) error {
		return fmt.Errorf("%s: %s", file, fmt.Sprintf(format, args...))
	}
	resource, known := schema.Types[m.Type]
	switch {
	case m.Schema != Schema:
		return nil, fail("schema is %q, and this release reads %s", m.Schema, Schema)
	case "registry.terraform.io/"+m.Provider != schema.Provider:
		return nil, fail("provider %s is not the provider of schema.json, %s", m.Provider, schema.Provider)
	case !known:
		return nil, fail("schema.json holds no type %s", m.Type)
	case m.ProviderVersion != schema.Version || m.SchemaVersion != resource.SchemaVersion:
		return nil, fail("the paths were checked against %s %s, schema version %d, and schema.json is %s, schema version %d: check them again", m.Provider, m.ProviderVersion, m.SchemaVersion, schema.Version, resource.SchemaVersion)
	case len(m.Sources) == 0:
		return nil, fail("names no source")
	case len(m.Components) == 0:
		return nil, fail("prices no component")
	}
	for _, source := range m.Sources {
		if !strings.HasPrefix(source.URL, "https://") || !dated(source.Retrieved) || source.For == "" || sha256Hex(source.SHA256) == (source.Quote != "") {
			return nil, fail("source %s needs an https url, the day it was retrieved, what it is for, and either the sha256 of what was read or the words relied on", source.URL)
		}
	}
	for name, key := range m.Usage {
		if !usageName.MatchString(name) || !slices.Contains(unitKinds, key.Kind) || key.Description == "" || (key.Kind == "number") == (key.Unit == "") || key.Kind == "number" && len(key.Values) > 0 {
			return nil, fail("usage key %s needs a kind, number with a unit or text, and a description", name)
		}
	}
	env, err := environment(resource.Paths, m.Usage)
	if err != nil {
		return nil, fail("%v", err)
	}
	names := map[string]bool{}
	for n := range m.Components {
		c := &m.Components[n]
		switch {
		case !nameText.MatchString(c.Name) || names[c.Name]:
			return nil, fail("component %q needs a name of its own, in lower-case words", c.Name)
		case c.Service == "" || c.Unit == "" || c.Quantity == "" || len(c.Where)+len(c.WhereEnds) == 0:
			return nil, fail("component %s needs a service, a unit, a quantity and where", c.Name)
		case !slices.Contains(classNames, c.Class):
			return nil, fail("component %s: class %q is not one of %s", c.Name, c.Class, strings.Join(classNames, ", "))
		case !focusfile.IsServiceCategory(c.Category):
			return nil, fail("component %s: category %q is not a ServiceCategory FOCUS defines, such as Compute, Storage or Networking", c.Name, c.Category)
		}
		names[c.Name] = true
		what := func(field string) string { return fmt.Sprintf("component %s, %s", c.Name, field) }
		if c.quantity, c.alone, err = compileQuantity(env, c.Quantity); err != nil {
			return nil, fail("%s: %v", what("quantity"), err)
		}
		if c.Times != "" {
			times, err := decimal.Parse(c.Times)
			if err != nil || times.Sign() <= 0 {
				return nil, fail("%s: %q is not a decimal above 0", what("times"), c.Times)
			}
			c.times = &times
		}
		if c.When != "" {
			if c.when, err = compile(env, c.When, cel.BoolType); err != nil {
				return nil, fail("%s: %v", what("when"), err)
			}
		}
		c.where, c.whereEnds = map[string]cel.Program{}, map[string]cel.Program{}
		for attribute, expression := range c.Where {
			if c.where[attribute], err = compile(env, expression, cel.StringType); err != nil {
				return nil, fail("%s: %v", what("where "+attribute), err)
			}
		}
		for attribute, expression := range c.WhereEnds {
			if c.whereEnds[attribute], err = compile(env, expression, cel.StringType); err != nil {
				return nil, fail("%s: %v", what("where_ends "+attribute), err)
			}
		}
	}
	return m, nil
}

func dated(text string) bool {
	return regexp.MustCompile(`^20[0-9]{2}-[01][0-9]-[0-3][0-9]$`).MatchString(text)
}

func sha256Hex(text string) bool {
	return regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(text)
}

// The helpers' names.
const (
	attrFunction       = "attr"
	usageFunction      = "usage"
	monthHoursFunction = "month_hours"
)

// environment declares the helpers. attr and usage are bound late, for each
// resource, and month_hours with them; a literal path or key is checked here.
func environment(paths map[string]string, usage map[string]UsageKey) (*cel.Env, error) {
	env, err := cel.NewEnv(
		ext.Strings(ext.StringsVersion(4)),
		ext.Math(),
		cel.Function(attrFunction,
			cel.Overload("attr_path", []*cel.Type{cel.StringType}, cel.DynType, cel.LateFunctionBinding()),
			cel.Overload("attr_path_default", []*cel.Type{cel.StringType, cel.DynType}, cel.DynType, cel.LateFunctionBinding())),
		cel.Function(usageFunction,
			cel.Overload("usage_key", []*cel.Type{cel.StringType}, cel.DynType, cel.LateFunctionBinding()),
			cel.Overload("usage_key_fallback", []*cel.Type{cel.StringType, cel.DynType}, cel.DynType, cel.LateFunctionBinding())),
		cel.Function(monthHoursFunction,
			cel.Overload("month_hours", nil, cel.IntType, cel.LateFunctionBinding())),
	)
	if err != nil {
		return nil, err
	}
	return env.Extend(cel.ASTValidators(literalArguments{paths: paths, usage: usage}))
}

// compile checks an expression and makes its program. Its type must be want,
// or dyn.
func compile(env *cel.Env, expression string, want *cel.Type) (cel.Program, error) {
	checked, err := check(env, expression, want)
	if err != nil {
		return nil, err
	}
	return env.Program(checked, cel.CostLimit(CostLimit), cel.InterruptCheckFrequency(100))
}

func check(env *cel.Env, expression string, want *cel.Type) (*cel.Ast, error) {
	checked, issues := env.Compile(expression)
	if issues.Err() != nil {
		return nil, issues.Err()
	}
	if got := checked.OutputType(); !got.IsExactType(cel.DynType) && !got.IsExactType(want) {
		return nil, fmt.Errorf("%q is a %s", expression, got)
	}
	return checked, nil
}

// compileQuantity compiles a quantity, an int, and answers the usage key it
// is on its own, if it is one: usage("key"), with or without a fallback.
func compileQuantity(env *cel.Env, expression string) (cel.Program, string, error) {
	checked, err := check(env, expression, cel.IntType)
	if err != nil {
		return nil, "", err
	}
	alone := ""
	if e := checked.NativeRep().Expr(); e.Kind() == ast.CallKind && e.AsCall().FunctionName() == usageFunction {
		key, _ := e.AsCall().Args()[0].AsLiteral().(types.String)
		alone = string(key)
	}
	program, err := env.Program(checked, cel.CostLimit(CostLimit), cel.InterruptCheckFrequency(100))
	return program, alone, err
}

// literalArguments holds attr's path and usage's key to literals the schema
// and the file declare.
type literalArguments struct {
	paths map[string]string
	usage map[string]UsageKey
}

func (literalArguments) Name() string { return "costroid.literal_arguments" }

func (v literalArguments) Validate(_ *cel.Env, _ cel.ValidatorConfig, checked *ast.AST, issues *cel.Issues) {
	ast.PostOrderVisit(checked.Expr(), ast.NewExprVisitor(func(e ast.Expr) {
		if e.Kind() != ast.CallKind {
			return
		}
		call := e.AsCall()
		name := call.FunctionName()
		if name != attrFunction && name != usageFunction || len(call.Args()) == 0 {
			return
		}
		first := call.Args()[0]
		if first.Kind() != ast.LiteralKind {
			issues.ReportErrorAtID(e.ID(), "%s takes a literal as its first argument", name)
			return
		}
		literal, _ := first.AsLiteral().(types.String)
		switch {
		case name == attrFunction:
			kind, ok := v.paths[indexes.ReplaceAllString(string(literal), "[]")]
			if !ok {
				issues.ReportErrorAtID(e.ID(), "the provider's schema defines no attribute %s", literal)
			} else if kind == "object" || kind == "map" {
				issues.ReportErrorAtID(e.ID(), "%s is a %s: read one of its attributes", literal, kind)
			}
		case name == usageFunction:
			if _, ok := v.usage[string(literal)]; !ok {
				issues.ReportErrorAtID(e.ID(), "the file declares no usage key %s", literal)
			}
		}
	}))
}

// Input is what one resource's evaluation reads.
type Input struct {
	Address, Type string
	After         plan.Object
	// Usage answers a usage key's value for the resource.
	Usage func(key string) (Value, bool)
	// MonthHours is the hours of the month priced.
	MonthHours int
}

// Value is a usage value: a number or a text, and where it was stated.
type Value struct {
	Number *decimal.Decimal
	Text   string
	From   string
}

// Part is one component, evaluated for one resource.
type Part struct {
	Component            string
	Service, Class, Unit string
	Category             string
	Where, WhereEnds     map[string]string
	Quantity             decimal.Decimal
	Quality              Quality
	// Reasons say why the quality is not complete, each as one clause.
	Reasons []string
	// Sensitive says a value the plan marks sensitive picked the price, so
	// no attribute's value is named.
	Sensitive bool
	// NotSet, when set, is the usage key whose value no one gave: the part
	// has no quantity and is left out of the total.
	NotSet string
	// Unsupported, when set, says why the part cannot be priced.
	Unsupported string
}

// evaluation is the state of one component's programs for one resource.
type evaluation struct {
	in        Input
	m         *Mapping
	quality   Quality
	reasons   []string
	sensitive bool
	notSet    string
	failed    string
	// alone is the usage key the quantity is on its own, and exact the
	// value it read, which may hold a fraction.
	alone string
	exact *decimal.Decimal
}

func (e *evaluation) degrade(q Quality, reason string) {
	e.quality = max(e.quality, q)
	if !slices.Contains(e.reasons, reason) {
		e.reasons = append(e.reasons, reason)
	}
}

// errStop ends a program whose part cannot be priced; the evaluation holds
// why.
var errStop = types.NewErr("stop")

func (e *evaluation) functions() map[string]cel.LateBoundFunction {
	return map[string]cel.LateBoundFunction{
		attrFunction: func(_ string, args ...ref.Val) ref.Val {
			path := string(args[0].(types.String))
			value, err := e.in.After.Get(path)
			if err != nil {
				e.failed = err.Error()
				return errStop
			}
			e.sensitive = e.sensitive || value.Sensitive
			if value.State == plan.Known {
				return native(value.Raw)
			}
			if len(args) == 1 {
				if value.State == plan.Unknown {
					e.failed = path + " is not known until apply, and the mapping gives no default"
					return errStop
				}
				return types.NullValue
			}
			if value.State == plan.Unknown {
				e.degrade(DefaultedAttribute, fmt.Sprintf("%s defaulted to %s", path, written(args[1])))
			}
			return args[1]
		},
		usageFunction: func(_ string, args ...ref.Val) ref.Val {
			key := string(args[0].(types.String))
			if value, ok := e.in.Usage(key); ok {
				if reason := e.m.Usage[key].refuses(key, value); reason != "" {
					e.failed = reason
					return errStop
				}
				e.degrade(AssumedUsage, fmt.Sprintf("%s is %s, from the usage file's %s", key, usageText(value), value.From))
				if value.Number != nil {
					if n, whole := wholeNumber(*value.Number); whole {
						return n
					}
					if key == e.alone {
						e.exact = value.Number
						return types.Int(0)
					}
					e.failed = fmt.Sprintf("the usage file's %s states %s as %s, and the mapping counts it in whole %s", value.From, key, value.Number, e.m.Usage[key].Unit)
					return errStop
				}
				return types.String(value.Text)
			}
			if len(args) == 1 {
				e.notSet = key
				return errStop
			}
			e.degrade(AssumedUsage, fmt.Sprintf("%s defaulted to %s", key, written(args[1])))
			return args[1]
		},
		monthHoursFunction: func(string, ...ref.Val) ref.Val {
			return types.Int(e.in.MonthHours)
		},
	}
}

// refuses says why a value the usage file states cannot be the key's, empty
// when it can.
func (k UsageKey) refuses(name string, v Value) string {
	switch {
	case k.Kind == "number" && v.Number == nil:
		return fmt.Sprintf("the usage file's %s states %s as text, and it is a number of %s", v.From, name, k.Unit)
	case k.Kind == "text" && v.Number != nil:
		return fmt.Sprintf("the usage file's %s states %s as a number, and it is one of %s", v.From, name, strings.Join(k.Values, ", "))
	case k.Kind == "text" && len(k.Values) > 0 && !slices.Contains(k.Values, v.Text):
		return fmt.Sprintf("the usage file's %s states %s %q, which is not one of %s", v.From, name, v.Text, strings.Join(k.Values, ", "))
	}
	return ""
}

func usageText(v Value) string {
	if v.Number != nil {
		return v.Number.String()
	}
	return v.Text
}

// written is a mapping's own default as the reason names it.
func written(v ref.Val) string {
	if text, ok := v.(types.String); ok {
		return string(text)
	}
	return fmt.Sprint(v.Value())
}

// Evaluate prices the mapping's components for one resource: each part the
// resource has, with its attributes, quantity and quality. A part whose
// value is not known, or whose quantity no one gave, says so and is not
// priced.
func (m *Mapping) Evaluate(in Input) ([]Part, error) {
	var parts []Part
	for _, c := range m.Components {
		e := &evaluation{in: in, m: m, alone: c.alone}
		vars, err := cel.FunctionVars(map[string]any{}, e.functions())
		if err != nil {
			return nil, err
		}
		run := func(program cel.Program) (ref.Val, bool, error) {
			out, _, err := program.Eval(vars)
			switch {
			case e.failed != "" || e.notSet != "":
				return nil, false, nil
			case err != nil:
				// The plan's values reached a case the mapping does not
				// hold, or the expression ran past its cost: the part is
				// named, and the rest of the plan is priced.
				e.failed = fmt.Sprintf("the mapping %s could not evaluate it: %v", m.file, err)
				return nil, false, nil
			}
			return out, true, nil
		}
		part := Part{Component: c.Name, Service: c.Service, Class: c.Class, Category: c.Category, Unit: c.Unit, Where: map[string]string{}, WhereEnds: map[string]string{}}
		finish := func() {
			part.Quality, part.Reasons, part.Sensitive = e.quality, e.reasons, e.sensitive
			switch {
			case e.failed != "":
				part.Quality, part.Unsupported = Unsupported, e.failed
			case e.notSet != "":
				part.NotSet = e.notSet
			}
			parts = append(parts, part)
		}
		if c.when != nil {
			out, ok, err := run(c.when)
			if err != nil {
				return nil, err
			}
			if !ok {
				finish()
				continue
			}
			if out != types.True {
				continue
			}
		}
		stopped := false
		for _, field := range []struct {
			programs map[string]cel.Program
			into     map[string]string
		}{{c.where, part.Where}, {c.whereEnds, part.WhereEnds}} {
			for _, attribute := range slices.Sorted(keysOf(field.programs)) {
				out, ok, err := run(field.programs[attribute])
				if err != nil {
					return nil, err
				}
				if !ok {
					stopped = true
					break
				}
				text, isText := out.(types.String)
				if !isText {
					e.failed = fmt.Sprintf("where %s is not a text", attribute)
					stopped = true
					break
				}
				field.into[attribute] = string(text)
			}
			if stopped {
				break
			}
		}
		if !stopped {
			out, ok, err := run(c.quantity)
			if err != nil {
				return nil, err
			}
			if ok {
				if part.Quantity, err = quantity(out); err != nil {
					e.failed = err.Error()
				}
				if e.exact != nil {
					part.Quantity = *e.exact
				}
				if c.times != nil {
					part.Quantity = part.Quantity.Mul(*c.times)
				}
			}
		}
		finish()
	}
	return parts, nil
}

func keysOf(m map[string]cel.Program) func(func(string) bool) {
	return func(yield func(string) bool) {
		for key := range m {
			if !yield(key) {
				return
			}
		}
	}
}

// native turns a value of the plan's JSON into a CEL value. CEL has no
// decimal, so a number is an int when it is whole and fits one; any other
// number is an error the part names, never a double.
func native(raw any) ref.Val {
	switch v := raw.(type) {
	case json.Number:
		if n, err := strconv.ParseInt(string(v), 10, 64); err == nil {
			return types.Int(n)
		}
		if d, err := decimal.ParseNumber(string(v)); err == nil {
			if n, whole := wholeNumber(d); whole {
				return n
			}
		}
		return types.NewErr("the plan's number %s is not a whole number, and a mapping counts whole units", v)
	case []any:
		list := make([]ref.Val, len(v))
		for n, item := range v {
			list[n] = native(item)
		}
		return types.NewRefValList(types.DefaultTypeAdapter, list)
	case map[string]any:
		m := make(map[ref.Val]ref.Val, len(v))
		for key, item := range v {
			m[types.String(key)] = native(item)
		}
		return types.NewRefValMap(types.DefaultTypeAdapter, m)
	case nil:
		return types.NullValue
	}
	return types.DefaultTypeAdapter.NativeToValue(raw)
}

// wholeNumber answers a decimal as a CEL int when it is whole and fits one.
func wholeNumber(d decimal.Decimal) (ref.Val, bool) {
	text := d.String()
	if whole, fraction, cut := strings.Cut(text, "."); cut {
		if strings.Trim(fraction, "0") != "" {
			return nil, false
		}
		text = whole
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return nil, false
	}
	return types.Int(n), true
}

// quantity reads a program's answer, a whole number from 0, as a decimal.
func quantity(v ref.Val) (decimal.Decimal, error) {
	switch q := v.(type) {
	case types.Int:
		if q < 0 {
			return decimal.Decimal{}, fmt.Errorf("the quantity %d is negative", q)
		}
		return decimal.FromInt(int64(q)), nil
	case types.Uint:
		return decimal.Parse(strconv.FormatUint(uint64(q), 10))
	}
	return decimal.Decimal{}, fmt.Errorf("the quantity %s is not a whole number", written(v))
}
