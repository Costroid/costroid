package plan

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// A launch template and a task definition go on in the versions they had. A
// change that edits one makes a new version, or a new resource, and what names
// it may stay on the old one: a group names a version by its number, or a
// service holds the ARN from before while its configuration ignores the change.
// The plan states two versions at most, the newest before the change and the
// newest after it. A reader that asks for the resource gets the version that is
// used, and nothing where the plan does not state it.

const (
	launchTemplate = "aws_launch_template"
	taskDefinition = "aws_ecs_task_definition"
	// latestVersion and defaultVersion name a version of a launch template
	// that moves.
	latestVersion  = "$Latest"
	defaultVersion = "$Default"
)

// versioned are the types whose old version goes on being used. A value that
// names one of them on neither side of the change names one that the plan does
// not hold.
var versioned = []string{
	launchTemplate, "aws_launch_configuration", taskDefinition,
	"google_compute_instance_template", "google_compute_region_instance_template",
}

// use says which state of a resource another one uses.
type use struct {
	// before says it is the one from before the change.
	before bool
	// not says why the plan does not state it, and is empty where it does.
	not string
	// may says that it can still be the resource as it stands.
	may bool
}

// used answers found as r uses it by the attribute at path, and the plan it is
// in: that of what stood before the change where r stays with that. Where the
// plan does not state it, of says why, and found is no answer.
func (p *Plan) used(r Resource, path string, found Resource) (in *Plan, one Resource, of use) {
	for n, held := range p.heldBy(r, path, found) {
		is := p.useOf(r, held, found)
		switch {
		case n == 0:
			of = is
		case is != of:
			of = use{not: r.Address + " uses " + found.Address + " in several versions", may: !is.before || !of.before}
		}
	}
	if of.not == "" && of.before {
		in, one = p.Stood(found)
		return in, one, of
	}
	return p, found, of
}

// heldName is what one block of a resource, or the resource itself, holds of
// another: the texts that name it, of which the first is the surest, and of a
// launch template its version.
type heldName struct {
	texts   []string
	later   bool
	version Value
	// path is that of the version, and named the one of the attribute that
	// names the template, both without the marks of blocks.
	path, named string
}

// heldBy answers what r holds of found at path, once for each block.
func (p *Plan) heldBy(r Resource, path string, found Resource) []heldName {
	path = strings.ReplaceAll(strings.TrimSuffix(path, "[]"), "[].", ".")
	above, last := "", path
	if at := strings.LastIndex(path, "."); at >= 0 {
		above, last = path[:at+1], path[at+1:]
	}
	names, version := []string{last}, ""
	if found.Type == launchTemplate {
		// An id that a new name leaves behind is no id.
		stem := strings.TrimSuffix(strings.TrimSuffix(last, "name"), "id")
		names, version = []string{stem + "id", stem + "name"}, "version"
	}
	had := func(name string) []any {
		values, _ := valuesAt(r.Before.value, nil, strings.Split(above+name, "."))
		return values
	}
	var held []heldName
	for _, block := range blocksAt(r.After.value, r.After.unknown, strings.Split(above, ".")) {
		one := heldName{path: above + version, named: path}
		for _, name := range names {
			value := valueIn(block, name)
			if text, _ := value.Raw.(string); text != "" {
				one.texts = append(one.texts, text)
			}
			one.later = one.later || value.State == Unknown
		}
		if version != "" {
			one.version = valueIn(block, version)
			one.texts = slices.DeleteFunc(one.texts, func(text string) bool {
				return left(text, valueIn(block, names[0]), had(names[0]), valueIn(block, names[1]), had(names[1]))
			})
		}
		if one.later || len(one.texts) > 0 {
			held = append(held, one)
		}
	}
	return held
}

// left says a text is the id or the name of the template that a block had
// before, while the other of the two is new. A block names its template by one
// of them, and the provider goes on stating the other until the apply.
func left(text string, id Value, hadID []any, name Value, hadName []any) bool {
	isNew := func(value Value, had []any) bool {
		return value.State == Unknown || value.State == Known && value.Raw != "" && !slices.Contains(had, value.Raw)
	}
	return id.Raw == text && slices.Contains(hadID, id.Raw) && len(hadName) > 0 && isNew(name, hadName) ||
		name.Raw == text && slices.Contains(hadName, name.Raw) && len(hadID) > 0 && isNew(id, hadID)
}

// blocksAt answers the objects at the steps of a path, each instance of a block
// for itself. The last step is empty.
func blocksAt(value, unknown any, steps []string) []Object {
	if list, isList := value.([]any); isList && unknown != true {
		var out []Object
		for n, item := range list {
			out = append(out, blocksAt(item, descend(unknown, step{index: n}), steps)...)
		}
		return out
	}
	if len(steps) == 0 || steps[0] == "" || unknown == true {
		return []Object{{value: value, unknown: unknown}}
	}
	return blocksAt(descend(value, step{key: steps[0]}), descend(unknown, step{key: steps[0]}), steps[1:])
}

func valueIn(block Object, name string) Value {
	in := block.in(name)
	switch {
	case block.unknown == true || in.unknown == true:
		return Value{State: Unknown}
	case in.value == nil:
		return Value{State: Null}
	}
	return Value{State: Known, Raw: in.value}
}

// useOf says which state of found the names that r holds are of.
func (p *Plan) useOf(r Resource, held heldName, found Resource) use {
	before, was := p.Stood(found)
	replaced := before != p && slices.Contains(found.Actions, "create")
	for _, text := range held.texts {
		// A change set states the one physical id on both sides of a resource
		// that it replaces.
		old := replaced && found.CloudFormation != nil && text == knownText(was, "id")
		if !old && names(found, text) {
			return p.versionOf(r, held, found)
		}
		if before != p && names(was, text) {
			if !replaced {
				// It is the same one, of which the apply tells a name.
				return p.versionOf(r, held, found)
			}
			of := before.versionOf(r, held, was)
			of.before = true
			return of
		}
	}
	stated := slices.Contains(found.Actions, "create") || len(found.names()) > 0
	if held.later || !stated || found.CloudFormation != nil || !slices.Contains(versioned, found.Type) {
		return p.versionOf(r, held, found)
	}
	return use{not: fmt.Sprintf("%s uses another %s than %s, and the plan does not state it", r.Address, found.Type, found.Address)}
}

// names says a text names r: it is one of its names, or it ends in one of a
// task definition or of a template of Google's, which a link writes in more
// than one way.
func names(r Resource, text string) bool {
	ids := r.names()
	if slices.Contains(ids, plainID(text)) {
		return true
	}
	last := text[strings.LastIndex(text, "/")+1:]
	switch r.Type {
	case taskDefinition:
		// With no revision it is the newest one of the family.
		return last != "" && (last == knownText(r, "family") || strings.Contains(last, ":") && slices.Contains(ids, last))
	case "google_compute_instance_template", "google_compute_region_instance_template":
		last, _, _ = strings.Cut(last, "?")
		return last != "" && last == knownText(r, "name")
	}
	return false
}

// names are what others name the resource by.
func (r Resource) names() []string {
	values, _ := r.side().value.(map[string]any)
	return (&stood{values: values}).ids()
}

func knownText(r Resource, name string) string {
	value, _ := r.side().Get(name)
	text, _ := value.Raw.(string)
	return text
}

// versionOf says whether the version that r names of a launch template is the
// newest, which is the one a plan states, or was the newest before the change. A
// resource of any other type has one version.
func (p *Plan) versionOf(r Resource, held heldName, found Resource) use {
	if found.Type != launchTemplate || slices.Contains(found.Actions, "create") {
		// A new template has one version too.
		return use{}
	}
	not := func(version string) use {
		return use{not: fmt.Sprintf("%s uses %s of %s, and the plan does not state what that one holds", r.Address, version, found.Address)}
	}
	newest, newestKnown := numberIn(found, "latest_version")
	chosen, chosenKnown := numberIn(found, "default_version")
	untold := !newestKnown && !waits(found, "latest_version")
	if !newestKnown && !untold {
		moves, _ := found.After.Get("update_default_version")
		chosenKnown = chosenKnown && moves.Raw != true
	}
	version := fmt.Sprint(held.version.Raw)
	switch {
	case held.version.State == Unknown:
		// The apply tells the version, so it is of one that the change makes,
		// unless the provider fills in what the configuration leaves out.
		if untold {
			of := not("a version")
			of.may = true
			return of
		}
		if chosenKnown && (!newestKnown || chosen != newest) && !p.versionStated(r, held) {
			if len(p.refs(r, held.named)) == 0 || p.Preview != nil {
				of := not("a version")
				of.may = true
				return of
			}
			version = defaultVersion
			break
		}
		return use{}
	case held.version.State == Null || version == "":
		version = defaultVersion
	}
	number := chosen
	switch version {
	case latestVersion:
		return use{}
	case defaultVersion:
		if !chosenKnown && !untold {
			return use{}
		}
		if untold && !chosenKnown {
			return not("the default version")
		}
	default:
		var err error
		if number, err = strconv.ParseInt(version, 10, 64); err != nil {
			return not("version " + version)
		}
	}
	if newestKnown && number == newest {
		return use{}
	}
	if before, was := p.Stood(found); before != p {
		last, known := numberIn(was, "latest_version")
		switch {
		case known && number == last:
			return use{before: true}
		case known && !newestKnown && !untold && number > last:
			// The version that the change makes is the only one after the last.
			return use{}
		}
	}
	return not(fmt.Sprintf("version %d", number))
}

// versionStated says the configuration gives the version that r names a value
// of its own: it refers to something, or r had a version, which the provider
// would have kept.
func (p *Plan) versionStated(r Resource, held heldName) bool {
	switch {
	case r.CloudFormation != nil:
		// A property that a template leaves out is not one that waits.
		return true
	case r.Pulumi != nil:
		if r.Pulumi.states(held.path) {
			return true
		}
	case len(p.refs(r, held.path)) > 0:
		return true
	}
	before, was := p.Stood(r)
	if before == p {
		return false
	}
	had, later := valuesAt(was.After.value, was.After.unknown, strings.Split(held.path, "."))
	return !later && len(had) > 0
}

// waits says the apply tells the attribute of r.
func waits(r Resource, name string) bool {
	value, err := r.After.Get(name)
	return err == nil && value.State == Unknown
}

// numberIn answers a whole number that r states.
func numberIn(r Resource, name string) (int64, bool) {
	value, err := r.After.Get(name)
	if err != nil || value.State != Known {
		return 0, false
	}
	switch raw := value.Raw.(type) {
	case json.Number:
		n, err := raw.Int64()
		return n, err == nil
	case string:
		n, err := strconv.ParseInt(raw, 10, 64)
		return n, err == nil
	}
	return 0, false
}
