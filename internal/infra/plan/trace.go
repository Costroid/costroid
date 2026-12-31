package plan

import (
	"cmp"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Costroid/costroid/internal/infra/tffiles"
)

// stated is what the configuration gives an argument, an input of a module
// call, an output or a for_each: a constant, or an expression, of which the
// plan states the references alone.
type stated struct {
	refs     []string
	value    any
	constant bool
	// literals are the texts of a list beside what it refers to, which only the
	// .tf files tell.
	literals []string
}

// statedOf reads one expression of the configuration. ok is false for a
// block, which is a list. An expression with neither a constant nor a
// reference is a call of a function, such as timestamp().
func statedOf(raw json.RawMessage) (s stated, ok bool) {
	var e map[string]json.RawMessage
	if json.Unmarshal(raw, &e) != nil {
		return stated{}, false
	}
	if constant, is := e["constant_value"]; is {
		return stated{value: decoded(constant), constant: true}, true
	}
	if refs, is := e["references"]; is && json.Unmarshal(refs, &s.refs) != nil {
		return stated{}, false
	}
	if texts, is := e[tffiles.Literals]; is && json.Unmarshal(texts, &s.literals) != nil {
		return stated{}, false
	}
	return s, true
}

func statedIn(expressions map[string]json.RawMessage) map[string]stated {
	out := map[string]stated{}
	for name, raw := range expressions {
		if s, ok := statedOf(raw); ok {
			out[name] = s
		}
	}
	return out
}

// decoded reads a JSON value with its numbers as written.
func decoded(raw json.RawMessage) any {
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil {
		return nil
	}
	return value
}

// traced is what an expression comes to once each of its references is
// followed to the end. told says every one ends in a value the plan or the
// configuration states, so that the expression is known before the apply;
// null, that one of them is null, or may be a part the value does not have.
// exact says value is the expression's own, or the one it reads.
//
// untold, when set, is why a redacted plan does not tell whether it is null,
// where the whole plan does.
type traced struct {
	told, null, exact bool
	value             any
	untold            string
}

// leftUnset says the configuration of r names the attribute and gives it no
// value: the plan states it as null, or does not know it and yet knows all
// that its expression is made of, and one of them is null. That is how a module hands
// on an argument its caller leaves out, as log_group_class =
// var.log_group_class, and the provider then fills the attribute in as if the
// configuration did not name it.
//
// A local value, a data source, a resource and a function that waits for the
// apply leave the attribute not known. The plan names no function, so an
// expression that joins a variable left at null with timestamp() is read as
// left unset: it states nothing that tells the two apart.
func (p *Plan) leftUnset(r Resource, name string) bool {
	s, ok := p.arguments[r.configAddress][name]
	if !ok {
		return false
	}
	value, err := r.After.Get(name)
	if err != nil || value.State != Unknown {
		return err == nil && value.State == Null
	}
	t := p.trace(s, strings.TrimSuffix(r.configAddress, configName(r.configAddress)), r.configAddress, 0)
	if t.told && t.untold != "" {
		p.gaps.meet(t.untold)
		return false
	}
	return t.told && t.null
}

// HandsOnNothing says the value the configuration gives r at a top-level
// attribute is not known until apply, and that the plan shows nothing the
// value waits for. That is how a module hands on null for a setting of a map
// it builds from its inputs, as capacity_type = each.value.capacity_type: the
// provider then fills the attribute in. A plan holds no local value, so one on
// the way can hide a value that the apply tells, and what is read so is read
// for granted. Where the way ends in a resource or a data source, the value
// waits for that.
func (p *Plan) HandsOnNothing(r Resource, name string) bool {
	s, ok := p.arguments[r.configAddress][name]
	value, err := r.After.Get(name)
	if !ok || s.constant || len(s.refs) == 0 || err != nil || value.State != Unknown {
		return false
	}
	return !p.shown(s, strings.TrimSuffix(r.configAddress, configName(r.configAddress)), r.configAddress, 0, map[[3]string]bool{})
}

// shown says an expression of the module at prefix comes from something only
// the apply tells, as far as the plan shows. each is that of trace. followed
// holds the references followed so far: each is followed once, however many
// ways lead to it.
func (p *Plan) shown(s stated, prefix, each string, depth int, followed map[[3]string]bool) bool {
	if s.constant {
		return false
	}
	return depth > maxInputDepth || slices.ContainsFunc(s.refs, func(ref string) bool {
		at := [3]string{prefix, each, ref}
		if followed[at] {
			return false
		}
		followed[at] = true
		if strings.HasPrefix(ref, "local.") || slices.ContainsFunc(neverNull, func(n string) bool { return strings.HasPrefix(ref, n) }) {
			return false
		}
		if strings.HasPrefix(ref, "each.value") {
			of, ok := p.forEach[each]
			return !ok || p.shown(of, prefix, "", depth+1, followed)
		}
		if name, _, ok := inputOf(ref); ok {
			given, ok := p.arguments[prefix][name]
			return prefix != "" && ok && p.shown(given, callerOf(prefix), prefix, depth+1, followed)
		}
		if call, output, _, ok := outputOf(ref); ok {
			inner := prefix + call.name + "."
			of, ok := p.outputs[inner][output]
			return !ok || p.shown(of, inner, "", depth+1, followed)
		}
		return true
	})
}

// trace follows an expression of the module at prefix. each is the resource
// or the module call whose for_each its each.value is of.
func (p *Plan) trace(s stated, prefix, each string, depth int) traced {
	if s.constant {
		return traced{told: true, null: s.value == nil, exact: true, value: s.value}
	}
	out := traced{told: len(s.refs) > 0 && depth <= maxInputDepth}
	read := 0
	for i, ref := range s.refs {
		if !out.told {
			break
		}
		// Terraform lists each.value.tier and then each.value: one
		// reference, and what holds it.
		if i > 0 && within(s.refs[i-1], ref) {
			continue
		}
		t := p.traceRef(ref, prefix, each, depth)
		out.told, out.null, out.untold = t.told, out.null || t.null, cmp.Or(out.untold, t.untold)
		out.exact, out.value = t.exact, t.value
		read++
	}
	// The one value an expression reads stands for what it comes to: a
	// function that makes another of it is not in the plan.
	if !out.told || read != 1 {
		out.exact, out.value = false, nil
	}
	return out
}

// within says inner is outer with a step or more after it.
func within(inner, outer string) bool {
	rest, ok := strings.CutPrefix(inner, outer)
	return ok && rest != "" && (rest[0] == '.' || rest[0] == '[')
}

// neverNull are the references that always have a value.
var neverNull = []string{"count.index", "each.key", "path.", "terraform."}

func (p *Plan) traceRef(ref, prefix, each string, depth int) traced {
	if slices.ContainsFunc(neverNull, func(n string) bool { return strings.HasPrefix(ref, n) }) {
		return traced{told: true}
	}
	if rest, ok := strings.CutPrefix(ref, "each.value"); ok {
		s, ok := p.forEach[each]
		if !ok {
			return traced{}
		}
		t := p.trace(s, prefix, "", depth+1)
		if !t.told || !t.exact {
			return traced{told: t.told, null: t.told, untold: t.untold}
		}
		// Which entry it is, the reference does not say.
		return traced{told: true, null: anyEntry(t.value, func(entry any) bool { return p.at(traced{told: true, exact: true, value: entry}, rest).null })}
	}
	if name, rest, ok := inputOf(ref); ok {
		if prefix == "" {
			if p.gaps.isRedacted() {
				return traced{told: true, untold: "it reads variable " + name + ", " + leftOut}
			}
			value, ok := p.variables[name]
			return p.at(traced{told: ok, null: value == nil, exact: true, value: value}, rest)
		}
		if s, ok := p.arguments[prefix][name]; ok {
			return p.at(p.trace(s, callerOf(prefix), prefix, depth+1), rest)
		}
		value, ok := p.defaults[prefix][name]
		if why := p.gaps.unread(prefix); !ok && why != "" {
			return traced{told: true, untold: why}
		}
		return p.at(traced{told: ok, null: value == nil, exact: true, value: value}, rest)
	}
	if call, output, rest, ok := outputOf(ref); ok {
		inner := prefix + call.name + "."
		s, ok := p.outputs[inner][output]
		if !ok {
			if why := p.gaps.unread(inner); why != "" {
				return traced{told: true, untold: why}
			}
			return traced{}
		}
		return p.at(p.trace(s, inner, "", depth+1), rest)
	}
	return traced{}
}

// at is the part of a value at path. A map or a list with no path may be
// read by a function, as lookup(var.group, "class", null) reads it, so it may
// give null.
func (p *Plan) at(t traced, path string) traced {
	if !t.told {
		return traced{}
	}
	if t.untold != "" {
		return t
	}
	if !t.exact {
		return traced{told: true, null: t.null || path != ""}
	}
	value := t.value
	for path != "" {
		match := valueStep.FindStringSubmatch(path)
		if match == nil {
			return traced{told: true, null: true}
		}
		path = path[len(match[0]):]
		switch v := value.(type) {
		case map[string]any:
			key := match[1]
			if match[2] != "" {
				key, _ = strconv.Unquote(match[2])
			}
			value = v[key]
		case []any:
			n, err := strconv.Atoi(match[3])
			if err != nil || n >= len(v) {
				return traced{told: true, null: true}
			}
			value = v[n]
		default:
			return traced{told: true, null: true}
		}
	}
	_, isMap := value.(map[string]any)
	_, isList := value.([]any)
	return traced{told: true, null: value == nil || isMap || isList, exact: true, value: value}
}

// valueStep is one step of the path after a reference, as .tier, ["a.b"] or
// [0].
var valueStep = regexp.MustCompile(`^(?:\.([A-Za-z_][A-Za-z0-9_-]*)|\[("(?:[^"\\]|\\.)*")\]|\[([0-9]+)\])`)

func anyEntry(value any, holds func(any) bool) bool {
	switch v := value.(type) {
	case map[string]any:
		for _, entry := range v {
			if holds(entry) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(v, holds)
	}
	return false
}

// inputOf splits var.name.rest.
func inputOf(ref string) (name, rest string, ok bool) {
	ref, ok = strings.CutPrefix(ref, "var.")
	if !ok {
		return "", "", false
	}
	end := strings.IndexAny(ref, ".[")
	if end < 0 {
		return ref, "", true
	}
	return ref[:end], ref[end:], true
}

var moduleOutput = regexp.MustCompile(`^(module\.[A-Za-z_][A-Za-z0-9_-]*)(\[(?:[0-9]+|"(?:[^"\\]|\\.)*")\])?\.([A-Za-z_][A-Za-z0-9_-]*)`)

// outputOf splits module.net["a"].subnets[0]: the call and its instance, the
// output and the rest.
func outputOf(ref string) (call addressStep, output, rest string, ok bool) {
	if !strings.HasPrefix(ref, "module.") {
		return addressStep{}, "", "", false
	}
	match := moduleOutput.FindStringSubmatch(ref)
	if match == nil {
		return addressStep{}, "", "", false
	}
	return addressStep{name: match[1], key: match[2]}, match[3], ref[len(match[0]):], true
}

// callerOf is the prefix of the module that calls the one at prefix, as
// module.a. of module.a.module.b.
func callerOf(prefix string) string {
	trimmed := strings.TrimSuffix(prefix, ".")
	return trimmed[:strings.LastIndex(trimmed, "module.")]
}

// NamesMore says the attribute at one of paths also takes what each.value
// holds, and the plan does not tell what that is: the resources the
// attribute's other references name may then not be all of them.
func (p *Plan) NamesMore(r Resource, paths ...string) bool {
	prefix := strings.TrimSuffix(r.configAddress, configName(r.configAddress))
	return slices.ContainsFunc(paths, func(path string) bool {
		return slices.ContainsFunc(p.refs(r, strings.ReplaceAll(path, "[].", ".")), func(ref string) bool {
			if !strings.HasPrefix(ref, "each.value") {
				return false
			}
			t := p.traceRef(ref, prefix, r.configAddress, 0)
			p.gaps.meet(t.untold)
			return !t.told
		})
	})
}

// onlyOne answers the resource of resourceType that the attribute at path of
// r names when the configuration does not say which: the plan holds no local
// value and no block a dynamic one makes, and modules name a launch template
// through both. One the plan states the id of is the resource with that id.
// One it does not know until apply is of a resource the plan makes, and is
// read as the one of its type in r's own module when there is exactly one:
// byModule then says that this is a reading.
func (p *Plan) onlyOne(r Resource, path, resourceType string) (found Resource, byModule, ok bool) {
	if resourceType != launchTemplate || p.Preview != nil || r.CloudFormation != nil || p.links[r.n].told(strings.ReplaceAll(path, "[].", ".")) {
		return Resource{}, false, false
	}
	value, set := oneAt(r.After, path)
	if !set || value.State == Unknown && !p.untold(r, path) {
		return Resource{}, false, false
	}
	// A template is named by its id or by its name. Where the one is known
	// and is no template's here, the other is only filled in after it.
	for _, names := range [][2]string{{"id", "name"}, {"name", "id"}} {
		if of, is := strings.CutSuffix(path, names[0]); is && value.State == Unknown {
			if other, set := oneAt(r.After, of+names[1]); set && other.State == Known {
				return Resource{}, false, false
			}
		}
	}
	candidates := p.inModuleOf(r, resourceType)
	if text, isText := value.Raw.(string); value.State == Known && isText {
		candidates = p.holding(resourceType, "id", plainID(text))
	}
	var made []Resource
	for _, other := range candidates {
		id, err := other.After.Get("id")
		switch {
		case err != nil:
		case value.State == Known && id.State == Known && id.Raw == value.Raw:
			return other, false, true
		case value.State == Unknown && id.State == Unknown && slices.Equal(other.steps[:len(other.steps)-1], r.steps[:len(r.steps)-1]):
			made = append(made, other)
		}
	}
	if len(made) != 1 {
		return Resource{}, false, false
	}
	return made[0], true, true
}

// untold says the configuration gives the attribute at path of r a value and
// the plan does not hold what: the attribute is of a block a dynamic one
// makes, or its expression comes to a local value or to each.value.
func (p *Plan) untold(r Resource, path string) bool {
	block, _, _ := strings.Cut(path, "[")
	p.unreadFor(r)
	if !p.set[r.configAddress][block] {
		return true
	}
	prefix := strings.TrimSuffix(r.configAddress, configName(r.configAddress))
	return p.meetsLocal(p.refs(r, strings.ReplaceAll(path, "[].", ".")), prefix, 0)
}

// meetsLocal says one of refs, in the module at prefix, comes to a local
// value or to each.value.
func (p *Plan) meetsLocal(refs []string, prefix string, depth int) bool {
	return depth <= maxInputDepth && slices.ContainsFunc(refs, func(ref string) bool {
		if strings.HasPrefix(ref, "local.") || strings.HasPrefix(ref, "each.value") {
			return true
		}
		if call, output, _, ok := outputOf(ref); ok {
			inner := prefix + call.name + "."
			s, _ := p.output(inner, output)
			return p.meetsLocal(s.refs, inner, depth+1)
		}
		name, _, ok := inputOf(ref)
		return ok && prefix != "" && p.meetsLocal(p.inputs[prefix][name], callerOf(prefix), depth+1)
	})
}

// oneAt reads the attribute at a path of blocks, as launch_template[].id,
// when the resource has exactly one of each block.
func oneAt(o Object, path string) (Value, bool) {
	at := ""
	for {
		block, inner, isBlock := strings.Cut(path, "[].")
		if !isBlock {
			value, err := o.Get(at + path)
			return value, err == nil && value.State != Null
		}
		value, err := o.Get(at + block)
		if err != nil || value.State != Known {
			return Value{}, false
		}
		if list, isList := value.Raw.([]any); !isList || len(list) != 1 {
			return Value{}, false
		}
		at, path = at+block+"[0].", inner
	}
}

// ReadByModule answers the address of the resource Referenced answers when
// it was read as the only one of its type in r's own module, and is empty
// otherwise.
func (p *Plan) ReadByModule(r Resource, path, resourceType string) string {
	if _, _, _, ok := p.referenced(r, path, resourceType, true); !ok {
		return ""
	}
	name := strings.ReplaceAll(path, "[].", ".")
	if _, _, ok := p.resolve(r, p.refs(r, name), resourceType, true); ok {
		return ""
	}
	if found, byModule, ok := p.onlyOne(r, path, resourceType); ok && byModule {
		return found.Address
	}
	return ""
}

// part answers those of the targets of a value that the part of it at path
// names, as [0] of a list of subnets. ok is false when the plan does not tell
// which: an item of a list several resources make, or an attribute of an
// object that names several of one type.
func (p *Plan) part(targets []target, path string) ([]target, bool) {
	match := valueStep.FindStringSubmatch(path)
	if match == nil || len(targets) == 0 {
		return targets, path == "" || len(targets) == 0
	}
	if match[1] != "" {
		types := map[string]string{}
		for _, t := range targets {
			kind, _, _ := strings.Cut(configName(t.address), ".")
			if held, ok := types[kind]; ok && held != t.address {
				return nil, false
			}
			types[kind] = t.address
		}
		return targets, true
	}
	if len(targets) > 1 {
		return nil, false
	}
	t := targets[0]
	if of := p.configuredAt[t.address]; t.key != "" || !slices.ContainsFunc(of, func(r Resource) bool { return r.key() != "" }) {
		return targets, true
	}
	t.key = match[0]
	return []target{t}, slices.ContainsFunc(p.configuredAt[t.address], func(r Resource) bool { return r.key() == t.key })
}
