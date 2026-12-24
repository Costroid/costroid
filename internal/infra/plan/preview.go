package plan

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/infra/pulumi"
)

// Preview is what a plan states beside its resources when it is of Pulumi.
type Preview struct {
	// Unlisted counts the resources that stay as they are and that the preview
	// counts and does not list.
	Unlisted int
}

// Pulumi is what a preview states of a resource.
type Pulumi struct {
	// Type is the type as Pulumi's command prints it, as aws:ec2:Instance.
	Type string
	Body
	// secrets are the properties the preview states as a secret, by their
	// paths.
	secrets []string
	// after are the properties the program states, and marks of those that
	// the update tells.
	after Object
}

// states says the program states a value for the attribute at path, known or
// not. The provider fills in what it leaves out.
func (p *Pulumi) states(path string) bool {
	values, later := valuesAt(p.after.value, p.after.unknown, strings.Split(p.Property(path), "."))
	return later || len(values) > 0
}

// previewDigest is the part of what pulumi preview --json writes that this
// package reads. It leaves out the text of the diagnostics, which holds what
// the program prints.
type previewDigest struct {
	Config      map[string]any `json:"config"`
	Steps       []previewStep  `json:"steps"`
	Diagnostics []struct {
		Severity string `json:"severity"`
	} `json:"diagnostics"`
	Summary      map[string]int `json:"changeSummary"`
	MaybeCorrupt bool           `json:"maybeCorrupt"`
}

type previewStep struct {
	Op  string        `json:"op"`
	URN string        `json:"urn"`
	Old *previewState `json:"oldState"`
	New *previewState `json:"newState"`
}

// previewState is a resource before the update or after it.
type previewState struct {
	Type           string              `json:"type"`
	ID             string              `json:"id"`
	ImportID       string              `json:"importID"`
	Custom         bool                `json:"custom"`
	Delete         bool                `json:"delete"`
	RetainOnDelete bool                `json:"retainOnDelete"`
	Provider       string              `json:"provider"`
	Inputs         map[string]any      `json:"inputs"`
	Outputs        map[string]any      `json:"outputs"`
	Dependencies   map[string][]string `json:"propertyDependencies"`
}

// The operations of a preview this package tells apart. The parts of a
// replacement stand beside the step that says there is one.
const (
	previewSame    = "same"
	previewCreate  = "create"
	previewUpdate  = "update"
	previewDelete  = "delete"
	previewReplace = "replace"
	previewImport  = "import"
	previewRead    = "read"
)

// ofPulumi says a file is what a command of Pulumi writes as JSON: the first of
// its keys that only Pulumi's has tells.
func ofPulumi(data []byte) bool {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return false
	}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return false
		}
		switch key {
		case "steps", "changeSummary", "policyViolations", "maybeCorrupt", "deployment", "resourcePlans", "manifest", "sequence":
			return true
		case "format_version", "resource_changes", "planned_values", "changes", "potentialChanges", "Changes":
			return false
		}
		var skip json.RawMessage
		if decoder.Decode(&skip) != nil {
			return false
		}
	}
	return false
}

// notPreview are the keys of what other commands of Pulumi write, and what each
// file is.
var notPreview = []struct{ key, is string }{
	{"deployment", "the output of pulumi stack export, which holds the state of a stack and no change"},
	{"resourcePlans", "a plan that pulumi preview --save-plan writes, which does not state the resources before the update"},
	{"manifest", "a plan that pulumi preview --save-plan writes, which does not state the resources before the update"},
	{"sequence", "a stream of events, which PULUMI_ENABLE_STREAMING_JSON_PREVIEW or --event-log gives"},
}

// parsePreviews reads the previews of a file as one plan: what
// pulumi preview --json writes for each stack, one JSON value after another. No
// error quotes the file, whose property values may be secrets.
func parsePreviews(data []byte) (*Plan, error) {
	p := newPlan()
	p.Preview = &Preview{}
	r := previews{plan: p, byURN: map[string]*previewed{}, known: map[string]bool{}, providers: map[string]map[string]any{}, config: map[string]any{}}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	for {
		var raw json.RawMessage
		if err := decoder.Decode(&raw); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fmt.Errorf("the preview is not the JSON of pulumi preview --json: it does not read past byte %d", decoder.InputOffset())
		}
		var keys map[string]json.RawMessage
		if json.Unmarshal(raw, &keys) != nil {
			return nil, errors.New("the file holds a JSON value that is no preview: give the output of pulumi preview --json --show-sames")
		}
		for _, other := range notPreview {
			if keys[other.key] != nil {
				return nil, fmt.Errorf("the file is %s: give the output of pulumi preview --json --show-sames", other.is)
			}
		}
		if keys["steps"] == nil && keys["changeSummary"] == nil && keys["diagnostics"] == nil {
			return nil, errors.New("the file holds a JSON object that is no preview: give the output of pulumi preview --json --show-sames")
		}
		var digest previewDigest
		inner := json.NewDecoder(bytes.NewReader(raw))
		inner.UseNumber()
		if inner.Decode(&digest) != nil {
			return nil, errors.New("the preview has a shape this release does not read: give the output of pulumi preview --json --show-sames")
		}
		if err := r.take(digest); err != nil {
			return nil, err
		}
	}
	if err := r.read(); err != nil {
		return nil, err
	}
	stood := previews{plan: p.earlier(), steps: r.steps, byURN: map[string]*previewed{}, known: map[string]bool{},
		providers: map[string]map[string]any{}, config: r.config, stacks: r.stacks, names: r.names, before: true}
	if err := stood.read(); err != nil {
		return nil, err
	}
	p.from(stood.plan)
	if err := p.leave(); err != nil {
		return nil, err
	}
	return p, nil
}

// previews reads the steps of previews into a plan.
type previews struct {
	plan  *Plan
	steps []previewStep
	// byURN holds each resource by its name in the stack, known says which
	// names are of something with no cost, as a component, and providers holds
	// the inputs of each provider.
	byURN     map[string]*previewed
	known     map[string]bool
	providers map[string]map[string]any
	config    map[string]any
	all       []*previewed
	// stacks are the stacks of the file, as shop/prod.
	stacks []string
	// links are the properties of aws-native's resources that may refer to
	// another.
	links []link
	// before says to read what stands before the update, and names are the
	// addresses of that, each by the number of its step.
	before bool
	names  map[int]string
	step   int
}

// previewed is a resource of a preview on its way to one of the plan, with
// those the types of a mapping make of its parts.
type previewed struct {
	made  []*Resource
	name  urn
	state previewState
	// table is Pulumi's own provider the type is of, and of the type in it.
	table  *bridge
	as     string
	pulumi *Pulumi
	// before and after are the properties of each side, and native those of a
	// resource whose provider calls the cloud itself.
	before, after Object
	native        bool
	// existing says it is one the stack only reads.
	existing bool
	// step is the number of the step it is of.
	step int
}

// urn is Pulumi's name of a resource, of its parts.
type urn struct {
	text, stack, project, types, name string
}

// urnParts are the parts of a name, as
// urn:pulumi:prod::shop::my:app:Web$aws:ec2/instance:Instance::web.
var urnParts = regexp.MustCompile(`^urn:pulumi:([^:]*)::([^:]*)::(.+?)::((?s:.+))$`)

// kind is the type of the resource itself.
func (u urn) kind() string { return u.types[strings.LastIndex(u.types, "$")+1:] }

// take takes the steps of one stack's preview. Of several steps of one
// resource, as a refresh and what follows it, the last tells what the update
// does.
func (r *previews) take(digest previewDigest) error {
	var stack string
	at, same := map[string]int{}, 0
	var steps []previewStep
	for _, step := range digest.Steps {
		name, err := readURN(step.URN)
		if err != nil {
			return err
		}
		stack = name.project + "/" + name.stack
		if step.Op == previewSame {
			same++
		}
		if !slices.Contains([]string{previewSame, previewCreate, previewUpdate, previewDelete, previewReplace, previewImport, previewRead}, step.Op) {
			continue
		}
		if step.Op == previewDelete && step.Old != nil && step.Old.Delete {
			// The rest of an update that did not end: the resource that
			// replaced it has the same name.
			steps = append(steps, step)
			continue
		}
		if n, again := at[step.URN]; again {
			steps[n] = step
			continue
		}
		at[step.URN] = len(steps)
		steps = append(steps, step)
	}
	if stack != "" {
		if slices.Contains(r.stacks, stack) {
			return errors.New("the file holds the preview of one stack twice, so give each stack's once")
		}
		r.stacks = append(r.stacks, stack)
	}
	r.steps = append(r.steps, steps...)
	r.plan.Preview.Unlisted += max(0, digest.Summary[previewSame]-same)
	for key, value := range digest.Config {
		r.config[stack+" "+key] = value
	}
	for _, d := range digest.Diagnostics {
		r.plan.Errored = r.plan.Errored || d.Severity == "error"
	}
	r.plan.Partial = r.plan.Partial || r.plan.Errored || digest.MaybeCorrupt
	return nil
}

func readURN(text string) (urn, error) {
	parts := urnParts.FindStringSubmatch(text)
	if parts == nil {
		return urn{}, errors.New("the preview names a resource in a form Pulumi does not have")
	}
	return urn{text: text, stack: parts[1], project: parts[2], types: parts[3], name: parts[4]}, nil
}

// read adds the resources of every step to the plan.
func (r *previews) read() error {
	var made []previewStep
	for _, step := range r.steps {
		state := cmp.Or(step.New, step.Old)
		if r.before {
			state = cmp.Or(step.Old, step.New)
		}
		if state == nil {
			return errors.New("the preview states a step with no resource, before or after: give the output of pulumi preview --json --show-sames")
		}
		name, _ := readURN(step.URN)
		if state.Custom && !strings.HasPrefix(name.kind(), "pulumi:") {
			made = append(made, step)
			continue
		}
		// The stack, a provider, a reference to another stack, or a component,
		// whose resources stand in the same list.
		r.known[step.URN] = true
		if strings.HasPrefix(name.kind(), "pulumi:providers:") {
			r.providers[step.URN] = state.Inputs
		}
	}
	// A provider the update deletes stands after the resources it made.
	for n, step := range made {
		r.step = n
		if err := r.resource(step); err != nil {
			return err
		}
	}
	r.address()
	n := 0
	for _, one := range r.all {
		for _, made := range one.made {
			made.configAddress = fmt.Sprintf("%s.r%d", cmp.Or(strings.ToLower(notName.ReplaceAllString(made.Type, "_")), "x"), n)
			made.steps = []addressStep{{name: made.configAddress}}
			made.region, made.keepsOSDisk = r.region(one), r.keepsOSDisk(one)
			n++
		}
	}
	if err := r.link(); err != nil {
		return err
	}
	for _, one := range r.all {
		for _, made := range one.made {
			r.plan.add(*made)
			if one.existing {
				// It is there for those that refer to it.
				r.plan.Resources = r.plan.Resources[:len(r.plan.Resources)-1]
			}
		}
	}
	return nil
}

// keptOnDelete is the note of a resource the stack lets go of and does not
// delete.
const keptOnDelete = "Its option retainOnDelete keeps it when the stack lets go of it, so it goes on costing the same."

// resource makes the resource of a step, and the one the step leaves behind.
func (r *previews) resource(step previewStep) error {
	if r.before {
		return r.stood(step)
	}
	stays, kept := step.Old != nil && step.Old.RetainOnDelete, Part{"what stays", keptOnDelete}
	if step.Old != nil && !stays {
		name, _ := readURN(step.URN)
		if why := step.Old.leftBehind(name); why != "" {
			stays, kept.Reason = true, why
		}
	}
	switch step.Op {
	case previewSame:
		return r.make(step, []string{"no-op"}, cmp.Or(step.Old, step.New), nil)
	case previewCreate:
		return r.make(step, []string{"create"}, nil, step.New)
	case previewUpdate:
		return r.make(step, []string{"update"}, step.Old, step.New)
	case previewDelete:
		if stays {
			return r.make(step, []string{"no-op"}, step.Old, nil, kept)
		}
		return r.make(step, []string{"delete"}, step.Old, nil)
	case previewReplace:
		if !stays {
			return r.make(step, []string{"delete", "create"}, step.Old, step.New)
		}
		if err := r.make(step, []string{"create"}, nil, step.New); err != nil {
			return err
		}
		return r.make(step, []string{"no-op"}, step.Old, nil, kept)
	case previewImport:
		// It is there before the update, which makes nothing.
		return r.make(step, []string{"no-op"}, nil, step.New)
	}
	return r.make(step, []string{"no-op"}, cmp.Or(step.Old, step.New), nil)
}

// stood makes the resource of a step as it is before the update, when it is
// there.
func (r *previews) stood(step previewStep) error {
	switch step.Op {
	case previewCreate:
		return nil
	case previewSame, previewImport, previewRead:
	default:
		if step.Old == nil {
			return r.make(step, []string{"update"}, nil, step.New)
		}
	}
	return r.make(step, []string{"no-op"}, cmp.Or(step.Old, step.New), nil)
}

// make makes a resource of the plan from what a step states of it. A resource
// that stays as it is has one state, old or new.
func (r *previews) make(step previewStep, actions []string, before, after *previewState, notes ...Part) error {
	name, _ := readURN(step.URN)
	state := *cmp.Or(after, before, &previewState{})
	if before != nil && slices.Contains(actions, "update") {
		// Pulumi gives the state after an update its id with the update.
		state.ID = cmp.Or(state.ID, before.ID)
	}
	if step.Op == previewImport {
		state.ID = cmp.Or(state.ID, state.ImportID)
	}
	one := &previewed{name: name, state: state, existing: step.Op == previewRead, step: r.step}
	one.pulumi = &Pulumi{Type: pulumi.Short(name.kind()), Body: Body{at: map[string]string{}, Notes: notes}}
	made := &Resource{Actions: actions, Type: one.pulumi.Type, Pulumi: one.pulumi}
	made.LeftBehind = len(notes) > 0 && notes[0].Reason != keptOnDelete
	one.made = []*Resource{made}
	r.all = append(r.all, one)
	if r.byURN[step.URN] == nil || len(notes) == 0 && !state.Delete {
		r.byURN[step.URN] = one
	}

	provider, kind := typeIn(name.kind())
	table, err := bridgeOf(provider)
	if err != nil {
		return err
	}
	made.Provider = cmp.Or(logicalPackages[provider], "pulumi/"+provider)
	if table != nil {
		one.as = table.as(kind)
		if property := byProperty.FindStringSubmatch(one.as); property != nil {
			text, _ := state.Inputs[property[1]].(string)
			if !azureName.MatchString(text) {
				one.as = ""
			}
			one.as = byProperty.ReplaceAllLiteralString(one.as, text)
		}
	}
	if one.as == "" {
		return nil
	}
	one.table, one.native = table, table.native()
	switch {
	case !made.Creates() && before == nil && !slices.Contains(actions, "no-op"):
		made.Untold = "the preview does not state what it is before the update"
		return nil
	case !made.Deletes() && after == nil && !slices.Contains(actions, "no-op"):
		made.Untold = "the preview does not state what it is after the update"
		return nil
	}
	if before != nil {
		one.before = one.pulumi.split(whole(before))
	}
	if after != nil {
		stated := after.Inputs
		if before != nil && slices.Contains(actions, "update") && one.native {
			stated = keeping(stated, before)
		}
		one.after = one.pulumi.split(stated)
	}
	if slices.Contains(actions, "no-op") {
		if before == nil {
			one.before = one.after
		}
		one.after = one.before
	}
	one.pulumi.after = one.after
	switch {
	case !one.native:
		one.attributes(made, before == nil, r.settings(one))
	case table.of == Azapi:
		return one.ofAzure(made)
	default:
		return r.ofCloudFormation(one, made)
	}
	return nil
}

// azureName is the last part of a type of Azure's.
var azureName = regexp.MustCompile(`^[A-Za-z]{1,64}$`)

// logicalPackages are the packages of Pulumi made from a provider of
// Terraform's that makes nothing in a cloud.
var logicalPackages = map[string]string{
	"archive": "hashicorp/archive", "cloudinit": "hashicorp/cloudinit", "local": "hashicorp/local", "null": "hashicorp/null",
	"random": "hashicorp/random", "time": "hashicorp/time", "tls": "hashicorp/tls",
}

// whole is a resource as it is: what its provider answered, and what the
// program gave it where the provider says nothing of it.
func whole(state *previewState) map[string]any {
	all := maps.Clone(state.Outputs)
	if all == nil {
		all = map[string]any{}
	}
	for name, value := range state.Inputs {
		if _, stated := all[name]; !stated {
			all[name] = value
		}
	}
	return all
}

// keeping is what the program gives a resource, with what its provider filled
// in before where no program says anything of it. The provider sends each
// property that changes whole, so one that does not keeps what was filled in
// inside it too.
func keeping(inputs map[string]any, before *previewState) map[string]any {
	all := maps.Clone(inputs)
	if all == nil {
		all = map[string]any{}
	}
	for name, value := range before.Outputs {
		_, now := all[name]
		was, stated := before.Inputs[name]
		if !now && !stated || now && stated && reflect.DeepEqual(all[name], was) {
			all[name] = value
		}
	}
	return all
}

// The texts Pulumi writes in place of a value that only the update tells, by
// what the value would be, and the one in place of a secret.
var unknownValues = []string{
	"04da6b54-80e4-46f7-96ec-b56ff0331ba9", "1c4a061d-8072-4f0a-a4cb-0ff528b18fe7", "3eeb2bf0-c639-47a8-9e75-3b44932eb421",
	"6a19a0b0-7e62-4c92-b797-7f8e31da9cc2", "030794c1-ac77-496b-92df-f27374a8bd58", "e48ece36-62e2-4504-bad9-02848725956a",
	"dd056dcd-154b-4c76-9bd3-c8f88648b5ff",
}

const secretValue = "[secret]"

// signature is the key of an object that stands for a value of another kind,
// as a file or an encrypted secret.
const signature = "4dabf18193072939515e22adb298388d"

// split parts the properties of a resource from what the preview does not
// state of them, and keeps where the secrets are.
func (p *Pulumi) split(properties map[string]any) Object {
	known, unknown := p.part(properties, "")
	return Object{value: known, unknown: unknown}
}

func (p *Pulumi) part(value any, path string) (known, unknown any) {
	switch v := value.(type) {
	case string:
		if v == secretValue && !slices.Contains(p.secrets, path) {
			p.secrets = append(p.secrets, path)
		}
		if v == secretValue || slices.Contains(unknownValues, v) {
			return nil, true
		}
	case map[string]any:
		if v[signature] != nil {
			return nil, nil
		}
		stated, later := make(map[string]any, len(v)), map[string]any{}
		for key, inner := range v {
			if strings.HasPrefix(key, "__") {
				// The bridge's own, as __defaults and __meta.
				continue
			}
			value, unknown := p.part(inner, strings.TrimPrefix(path+"."+key, "."))
			if value != nil {
				stated[key] = value
			}
			if unknown != nil {
				later[key] = unknown
			}
		}
		if len(later) == 0 {
			return stated, nil
		}
		return stated, later
	case []any:
		stated, later, waits := make([]any, len(v)), make([]any, len(v)), false
		for n, inner := range v {
			stated[n], later[n] = p.part(inner, fmt.Sprintf("%s[%d]", path, n))
			waits = waits || later[n] != nil
		}
		if !waits {
			return stated, nil
		}
		return stated, later
	}
	return value, nil
}

// attributes gives a resource of a provider made from one of Terraform's the
// attributes of the type there. alone says no state from before is told, and
// settings are those of its provider.
func (one *previewed) attributes(made *Resource, alone bool, settings map[string]string) {
	made.Type, made.Provider = one.as, one.table.of
	of := one.schema()
	one.pulumi.attributes = of
	if after, ok := one.after.value.(map[string]any); ok && !made.Deletes() {
		// The provider gives a resource that names none its own.
		for name, value := range settings {
			if child := of.inner[name]; child != nil && child.computed && one.after.in(child.name) == (Object{}) {
				after[child.name] = value
			}
		}
	}
	unchanged := slices.Contains(made.Actions, "no-op")
	var was *Object
	if !alone && slices.Contains(made.Actions, "update") {
		was = &one.before
	}
	side := func(o Object, was *Object) Object {
		s := of.read(o, was)
		if one.state.ID != "" && one.state.ID != unknownValues[0] {
			s.value["id"] = one.state.ID
		} else if was == nil {
			s.unknown["id"] = true
		}
		if was == &one.before && made.Type == launchTemplate {
			// Each update makes one more version.
			delete(s.value, "latest_version")
			s.unknown["latest_version"] = true
		}
		return s.object()
	}
	if !made.Creates() {
		was := &Object{}
		if alone {
			was = nil
		}
		made.Before = side(one.before, was)
	}
	if !made.Deletes() {
		made.After = made.Before
		if !unchanged {
			made.After = side(one.after, was)
		}
	}
}

// schema is the attributes of the resource's type.
func (one *previewed) schema() *attributeNode {
	_, kind := typeIn(one.name.kind())
	return one.table.types[keyOf(kind)]
}

// ofAzure makes a resource of azure-native one of the azapi provider, whose
// body is of the same shape but for the properties Pulumi writes beside the
// type's own.
func (one *previewed) ofAzure(made *Resource) error {
	made.Type, made.Provider = azapiResource, Azapi
	side := func(o Object) Object {
		o.flat = true
		value, later := map[string]any{"type": one.as, "body": o.value}, map[string]any{"body": o.unknown}
		for attribute, property := range map[string]string{"location": "location", "tags": "tags", "name": one.ownName()} {
			switch v, _ := o.property(property); v.State {
			case Known:
				value[attribute] = v.Raw
			case Unknown:
				later[attribute] = true
			case Null:
				if attribute == "location" {
					later[attribute] = true
				}
			}
		}
		if place, isText := value["location"].(string); isText {
			value["location"] = strings.ToLower(strings.ReplaceAll(place, " ", ""))
		}
		if strings.HasPrefix(one.state.ID, "/") {
			value["id"] = one.state.ID
		} else {
			later["id"] = true
		}
		return Object{value: value, unknown: later, flat: true}
	}
	if !made.Creates() {
		made.Before = side(one.before)
	}
	if !made.Deletes() {
		made.After = side(one.after)
	}
	return made.fromAzapi()
}

// ownName is the property that names the resource, as serverName of a server
// and databaseName of a database in it.
func (one *previewed) ownName() string {
	kind := one.as[strings.LastIndex(one.as, "/")+1:]
	if strings.HasSuffix(kind, "ies") {
		kind = strings.TrimSuffix(kind, "ies") + "y"
	}
	return strings.TrimSuffix(kind, "s") + "Name"
}

// nestedInAnother is why the resources of a stack inside a program's are not
// told.
const nestedInAnother = "the preview does not say which resources are in this CloudFormation stack, so none of them is in the estimate"

// ofCloudFormation makes a resource of aws-native one of a change set, whose
// properties have the same names but for their capitals.
func (r *previews) ofCloudFormation(one *previewed, made *Resource) error {
	types, err := cloudFormationTypes()
	if err != nil {
		return err
	}
	arns, err := arnForms()
	if err != nil {
		return err
	}
	s := stacks{plan: r.plan, types: types, arns: arns}
	one.before.ofStack, one.after.ofStack = true, true
	of := stackChange{Type: one.as, LogicalID: one.name.text, PhysicalID: one.state.ID}
	set := &changeSet{region: r.region(one)}
	one.made = s.make(set, of, "", made.Actions, context{properties: one.before, stated: true}, context{properties: one.after, stated: true}, one.pulumi.Notes)
	for _, part := range one.made {
		part.Pulumi = one.pulumi
	}
	one.versions(one.made[0])
	if one.as == nestedStack {
		one.made[0].CloudFormation.UntoldAfter = nestedInAnother
	}
	r.links = append(r.links, s.links...)
	return nil
}

// versions gives a launch template of aws-native the numbers of its versions,
// which AWS answers and no template has. An update makes one more.
func (one *previewed) versions(made *Resource) {
	if made.Type != launchTemplate || made.Creates() {
		return
	}
	for name, property := range map[string]string{"latest_version": "LatestVersionNumber", "default_version": "DefaultVersionNumber"} {
		number, _ := one.before.property(property)
		if number.State != Known {
			continue
		}
		made.Before, _ = made.Before.With(name, number.Raw)
		if name == "latest_version" && slices.Contains(made.Actions, "update") {
			later, _ := made.After.unknown.(map[string]any)
			later = maps.Clone(later)
			if later == nil {
				later = map[string]any{}
			}
			later[name] = true
			made.After.unknown = later
		}
		if !made.Deletes() && (name == "default_version" || slices.Contains(made.Actions, "no-op")) {
			made.After, _ = made.After.With(name, number.Raw)
		}
	}
}

// settings are the region, the zone and the project of a resource's provider, by
// its inputs or by the stack's configuration.
func (r *previews) settings(one *previewed) map[string]string {
	provider := one.state.Provider
	if at := strings.LastIndex(provider, "::"); at > 0 {
		provider = provider[:at]
	}
	inputs := r.providers[provider]
	name, _ := typeIn(one.name.kind())
	found := map[string]string{}
	for _, key := range []string{"project", "region", "zone"} {
		text, stated := inputs[key].(string)
		if !stated || text == "" {
			text, _ = r.config[one.name.project+"/"+one.name.stack+" "+name+":"+key].(string)
		}
		if plainText.MatchString(text) && !slices.Contains(unknownValues, text) {
			found[key] = text
		}
	}
	return found
}

// keepsOSDisk says the features of the provider of a resource have it keep the
// OS disk of a VM that it deletes.
func (r *previews) keepsOSDisk(one *previewed) bool {
	provider := one.state.Provider
	if at := strings.LastIndex(provider, "::"); at > 0 {
		provider = provider[:at]
	}
	features := r.providers[provider]["features"]
	if features == nil {
		features = r.config[one.name.project+"/"+one.name.stack+" azure:features"]
	}
	if text, isText := features.(string); isText && json.Unmarshal([]byte(text), &features) != nil {
		return false
	}
	value := descend(descend(features, step{key: "virtualMachine"}), step{key: "deleteOsDiskOnDeletion"})
	return value == false || value == "false"
}

// region is the region a resource is in when it states none itself.
func (r *previews) region(one *previewed) string {
	of := r.settings(one)
	if zone := of["zone"]; of["region"] == "" && strings.Count(zone, "-") > 1 {
		return zone[:strings.LastIndex(zone, "-")]
	}
	return of["region"]
}

// namePrintable is a resource's name an address can hold.
var namePrintable = regexp.MustCompile(`^[\p{L}\p{N}_.()/@*:$ \[\]#+=,~-]{1,512}$`)

// address gives each resource the name the estimate prints: its type and its
// name, the types of the components around it where two would have one name,
// and the stack in front when the file holds more than one.
func (r *previews) address() {
	short := func(one *previewed) string {
		name := "(name not printed)"
		if namePrintable.MatchString(one.name.name) {
			name = one.name.name
		}
		return "::" + name
	}
	if r.before {
		for _, one := range r.all {
			for _, made := range one.made {
				made.Address = r.names[one.step] + nativePath(made.Address)
			}
		}
		return
	}
	r.names = map[int]string{}
	names, count := make([]string, len(r.all)), map[string]int{}
	for n, one := range r.all {
		names[n] = one.pulumi.Type + short(one)
		count[one.name.project+"/"+one.name.stack+"/"+names[n]]++
	}
	taken := map[string]int{}
	for n, one := range r.all {
		stack := one.name.project + "/" + one.name.stack + "/"
		if count[stack+names[n]] > 1 && namePrintable.MatchString(one.name.types) {
			around := strings.Split(one.name.types, "$")
			for i := range around {
				around[i] = pulumi.Short(around[i])
			}
			names[n] = strings.Join(around, "$") + short(one)
		}
		if len(r.stacks) > 1 && namePrintable.MatchString(stack) {
			names[n] = stack + names[n]
		}
		if len(one.pulumi.Notes) > 0 && taken[names[n]] > 0 {
			names[n] += keptSuffix
		}
		if taken[names[n]]++; taken[names[n]] > 1 {
			names[n] = fmt.Sprintf("%s (%d)", names[n], taken[names[n]])
		}
		if !one.made[0].Creates() {
			r.names[one.step] = names[n]
		}
		for _, made := range one.made {
			// A part of aws-native's has its property for its address.
			made.Address = names[n] + nativePath(made.Address)
		}
	}
}

// link gives each resource its references. A preview says of each property of
// a resource which others its value comes from, and of a property that holds
// several values not which of them.
func (r *previews) link() error {
	for _, l := range r.links {
		if err := r.linkNative(l); err != nil {
			return err
		}
	}
	types, err := azapiTypes()
	if err != nil {
		return err
	}
	for _, one := range r.all {
		made := one.made[0]
		switch {
		case one.as == "":
		case !one.native:
			r.linkAttributes(one)
		case made.Azure != nil && made.Azure.As != "":
			r.linkAzure(one, types[strings.ToLower(one.as)])
		}
	}
	return nil
}

// sideOf is the properties the references are read from: those after the
// update, or before one that deletes the resource.
func (one *previewed) sideOf() Object {
	if one.made[0].Deletes() {
		return one.before
	}
	return one.after
}

// capitals start the words of a property after the first.
var capitals = regexp.MustCompile(`[A-Z]`)

// linkAttributes writes what each attribute refers to where the configuration
// of a Terraform plan has it.
func (r *previews) linkAttributes(one *previewed) {
	p, at := r.plan, one.made[0].configAddress
	set, references, blocks := map[string]bool{}, map[string][]string{}, map[string][][]string{}
	p.set[at], p.references[at], p.blocks[at] = set, references, blocks
	inputs := one.state.Inputs
	filled, _ := inputs["__defaults"].([]any)
	of := one.schema()
	for name, child := range of.inner {
		// A program that gives a list with nothing in it asks for none.
		set[name] = holdsValue(inputs[child.name]) && !slices.Contains(filled, any(child.name))
	}
	if len(of.inner) == 0 {
		// The table has no attribute of a type nothing prices, as a Lambda
		// alias. One of them may still be the function another resource names
		// by it.
		for property := range one.state.Dependencies {
			name := capitals.ReplaceAllStringFunc(property, func(c string) string { return "_" + strings.ToLower(c) })
			references[name] = r.named(one, property, Value{State: Unknown}, nil, false)
		}
	}
	var walk func(o Object, n *attributeNode, under, property string, depth int)
	walk = func(o Object, n *attributeNode, under, property string, depth int) {
		for name, child := range n.inner {
			inside, path, top := o.in(child.name), under+name, cmp.Or(property, child.name)
			if inside.value == nil && inside.unknown == nil || depth > maxDepth {
				continue
			}
			if len(child.inner) > 0 && inside.unknown != true {
				list, isList := inside.value.([]any)
				if !isList {
					walk(inside, child, path+".", top, depth+1)
					continue
				}
				for index := range list {
					next := step{index: index}
					walk(Object{value: list[index], unknown: descend(inside.unknown, next)}, child, path+".", top, depth+1)
				}
				continue
			}
			v := Value{State: Known, Raw: inside.value}
			if inside.unknown != nil {
				v = Value{State: Unknown}
			}
			refs := r.named(one, top, v, nil, under != "")
			if len(refs) == 0 {
				continue
			}
			references[path] = append(references[path], refs...)
			if under != "" {
				blocks[path] = append(blocks[path], refs)
			}
		}
	}
	walk(one.sideOf(), of, "", "", 0)
}

// linkAzure gives a resource of azure-native the references of the attributes
// that refer to another.
func (r *previews) linkAzure(one *previewed, of azapiType) {
	made := one.made[0]
	own := map[string][]string{}
	r.plan.references[made.configAddress] = own
	body := one.sideOf()
	body.flat = true
	// property is the one of Pulumi's that holds the place of the body.
	property := func(from string) string {
		first, _, _ := strings.Cut(strings.TrimPrefix(from, "properties."), ".")
		return strings.TrimSuffix(indexes.ReplaceAllString(first, ""), "[]")
	}
	for name, setting := range of.Settings {
		switch {
		case setting.Parent:
			own[name] = r.parentOf(one)
			made.Azure.ofParent[name] = setting.Of != ""
		case len(setting.To) == 0:
		case !strings.Contains(setting.From, "[]."):
			at, from, _ := body.first(setting)
			v, _ := at.property(from)
			own[name] = r.named(one, property(from), v, setting.To, false)
		default:
			if made.Azure.blocks == nil {
				made.Azure.blocks = map[string][][]string{}
			}
			key := strings.ReplaceAll(name, "[].", ".")
			for _, v := range body.each(setting.From) {
				if refs := r.named(one, property(setting.From), v, setting.To, true); refs != nil {
					made.Azure.blocks[key] = append(made.Azure.blocks[key], refs)
				}
			}
		}
	}
}

// parentOf is the reference to the resource an Azure one is a part of, which
// one of its properties names, as serverName.
func (r *previews) parentOf(one *previewed) []string {
	// What is made on a resource of any type names it as its scope.
	var scopes []string
	for _, name := range one.state.Dependencies["scope"] {
		if other := r.byURN[name]; other != nil {
			scopes = append(scopes, other.made[0].configAddress+".id")
		}
	}
	if len(scopes) > 0 {
		return scopes
	}
	parent := one.as[:strings.LastIndex(one.as, "/")]
	var nearest *previewed
	byName := false
	for _, property := range slices.Sorted(maps.Keys(one.state.Dependencies)) {
		for _, name := range one.state.Dependencies[property] {
			// What a backup vault keeps names the vault and no type between.
			other := r.byURN[name]
			if other == nil || other.as == "" || !strings.HasPrefix(strings.ToLower(one.as), strings.ToLower(other.as)+"/") {
				continue
			}
			// The parent is the one a name of it says: a peering has two
			// networks, its own virtualNetworkName and the remote one.
			named := strings.HasSuffix(property, "Name")
			if nearest == nil || len(other.as) > len(nearest.as) || len(other.as) == len(nearest.as) && named && !byName {
				nearest, byName = other, named
			}
		}
	}
	if nearest != nil {
		return []string{nearest.made[0].configAddress + ".id"}
	}
	for _, other := range r.all {
		// One whose name the program writes out, or that was there before.
		id := strings.ToLower(other.state.ID)
		if id != "" && strings.EqualFold(other.as, parent) && strings.HasPrefix(strings.ToLower(one.state.ID), id+"/") {
			return []string{other.made[0].configAddress + ".id"}
		}
	}
	// The parent may be one of Pulumi's other provider of Azure: the type a
	// price asks for tells it from what else the resource names.
	var refs []string
	for _, property := range slices.Sorted(maps.Keys(one.state.Dependencies)) {
		for _, name := range one.state.Dependencies[property] {
			if other := r.byURN[name]; other != nil && !other.native {
				refs = append(refs, other.made[0].configAddress+".id")
			}
		}
	}
	if len(refs) == 0 {
		return []string{unresolved}
	}
	return refs
}

// linkNative writes what a property of a resource of aws-native refers to.
func (r *previews) linkNative(l link) error {
	one := r.byURN[l.logical]
	p, at := r.plan, l.of.configAddress
	if p.set[at] == nil {
		p.set[at], p.references[at], p.blocks[at] = map[string]bool{}, map[string][]string{}, map[string][][]string{}
	}
	top, _, _ := strings.Cut(l.name, "[")
	refs := []string{}
	if l.path == "" {
		// The resource its own body is a part of.
		p.set[at][top] = true
		refs = append(refs, one.made[0].configAddress+".id")
	} else {
		steps := strings.SplitN(l.path, ".", 3)
		property := indexes.ReplaceAllString(steps[1], "")
		// The provider answers every property, those of no program too.
		if _, stated := one.state.Inputs[nativePath(property)]; stated {
			p.set[at][top] = true
		}
		refs = r.named(one, nativePath(property), l.value, l.to, property != steps[1])
	}
	if len(refs) == 0 {
		return nil
	}
	key := indexes.ReplaceAllString(l.name, "")
	p.references[at][key] = append(p.references[at][key], refs...)
	if strings.Contains(l.name, "[") {
		p.blocks[at][key] = append(p.blocks[at][key], refs)
	}
	return nil
}

// absent is a reference to a resource the preview does not list.
const absent = "absent.resource"

// named answers the references of a value of a property of a resource: to the
// resources the preview says the property's value comes from. to are the types
// it may name, nil where the reader of the reference knows them. A value the
// preview states is of the one that has it among its own; and one inside a
// block, nested, of none when no other does.
func (r *previews) named(one *previewed, property string, v Value, to []string, nested bool) []string {
	var urns []string
	for name, from := range one.state.Dependencies {
		if strings.EqualFold(name, property) {
			urns = append(urns, from...)
		}
	}
	var candidates []*previewed
	missing := false
	for _, name := range urns {
		switch other := r.byURN[name]; {
		case other != nil:
			candidates = append(candidates, other)
		case !r.known[name]:
			missing = true
		}
	}
	stated := texts(v.Raw)
	if v.State == Known {
		var having []*previewed
		for _, other := range r.all {
			named := slices.Contains(candidates, other) && slices.ContainsFunc(stated, other.has)
			// What a list waits for is of a resource the update makes.
			later := hasGap(v) && slices.Contains(candidates, other) && (other.state.ID == "" || slices.Contains(unknownValues, other.state.ID))
			if other != one && (named || later || to != nil && slices.ContainsFunc(stated, other.is)) {
				having = append(having, other)
			}
		}
		if len(having) > 0 || nested {
			candidates, missing = having, false
		}
	}
	var refs []string
	for _, other := range candidates {
		for _, made := range other.made {
			if to == nil && made == other.made[0] || slices.Contains(to, made.Type) {
				if ref := made.configAddress + ".id"; !slices.Contains(refs, ref) {
					refs = append(refs, ref)
				}
			}
		}
	}
	switch {
	case missing:
		refs = append(refs, absent)
	case len(refs) == 0 && v.State == Unknown:
		refs = append(refs, unresolved)
	}
	slices.Sort(refs)
	return refs
}

// is says a text is the resource's ID or the ID of a part of it.
func (one *previewed) is(text string) bool {
	id := strings.ToLower(one.state.ID)
	return text != "" && (text == one.state.ID || strings.HasPrefix(id, "/") && strings.HasPrefix(strings.ToLower(text)+"/", id+"/"))
}

// has says a text is the resource's ID or another text it states, as its name.
func (one *previewed) has(text string) bool {
	if one.is(text) {
		return true
	}
	for _, side := range []map[string]any{one.state.Outputs, one.state.Inputs} {
		for _, value := range side {
			if value == text && text != "" {
				return true
			}
		}
	}
	return false
}
