package plan

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// WhatIf is what a plan states beside its resources when it is the result of
// Azure's what-if for a Bicep file or an ARM template.
type WhatIf struct {
	// Untouched counts the resources the result lists that exist and that the
	// deployment does not hold. They are no Resources of the plan.
	Untouched int
	// Diagnostics counts what Azure warned it could not work out, and Codes
	// are the codes it gave, sorted, each once.
	Diagnostics int
	Codes       []string
}

// whatIfResult is the result of a what-if. The command of Azure writes it as
// it is, and Azure's API writes the lists under properties.
type whatIfResult struct {
	Status      string          `json:"status"`
	Error       json.RawMessage `json:"error"`
	Changes     []whatIfChange  `json:"changes"`
	Potential   []whatIfChange  `json:"potentialChanges"`
	Diagnostics []struct {
		Level string `json:"level"`
		Code  string `json:"code"`
	} `json:"diagnostics"`
}

// whatIfChange is one resource of the result, as it is and as the deployment
// would leave it.
type whatIfChange struct {
	ID         string         `json:"resourceId"`
	Deployment string         `json:"deploymentId"`
	Symbol     string         `json:"symbolicName"`
	Type       string         `json:"changeType"`
	Before     map[string]any `json:"before"`
	After      map[string]any `json:"after"`
	Extension  *struct {
		Name string `json:"name"`
	} `json:"extension"`

	// potential says the result lists it as a change that may happen.
	potential bool
}

// The change types of a what-if this package tells apart.
const (
	whatIfCreate      = "create"
	whatIfDelete      = "delete"
	whatIfModify      = "modify"
	whatIfNoChange    = "nochange"
	whatIfIgnore      = "ignore"
	whatIfUnsupported = "unsupported"
)

// The Azure types of a deployment inside another and of a group of resources.
const (
	azureDeployment = "Microsoft.Resources/deployments"
	azureGroup      = "Microsoft.Resources/resourceGroups"
)

// whatIfOf reads the result of a what-if, and answers nil when the JSON is of
// something else. No error holds a text of the result, which can hold a
// password.
func whatIfOf(data []byte) (*Plan, error) {
	var shape struct {
		Changes, Status, Error json.RawMessage
		Properties             struct{ Changes json.RawMessage }
	}
	if err := json.Unmarshal(data, &shape); err != nil && !errors.As(err, new(*json.UnmarshalTypeError)) {
		return nil, nil
	}
	if shape.Changes == nil && shape.Status == nil && shape.Error == nil && shape.Properties.Changes == nil {
		return nil, nil
	}
	var result struct {
		whatIfResult
		Properties whatIfResult `json:"properties"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if decoder.Decode(&result) != nil {
		return nil, errors.New("the what-if result has a shape this release does not read: give the output of az deployment group what-if --no-pretty-print")
	}
	if failed := result.Error != nil && string(result.Error) != "null"; failed || result.Status != "" && !strings.EqualFold(result.Status, "Succeeded") {
		return nil, errors.New("the what-if did not succeed, so there is nothing to price. Azure's reason is in the file and is not repeated here. Run the what-if again until it succeeds")
	}
	inner := result.Properties
	result.Changes = append(result.Changes, inner.Changes...)
	result.Potential = append(result.Potential, inner.Potential...)
	result.Diagnostics = append(result.Diagnostics, inner.Diagnostics...)
	return result.plan()
}

// plan is the result as a plan whose resources are those of the azapi
// provider: their bodies are of the same shape.
func (w whatIfResult) plan() (*Plan, error) {
	p := newPlan()
	p.WhatIf = &WhatIf{}
	for _, d := range w.Diagnostics {
		if strings.EqualFold(d.Level, "Info") {
			continue
		}
		p.Partial = true
		p.WhatIf.Diagnostics++
		if plainText.MatchString(d.Code) {
			p.WhatIf.Codes = append(p.WhatIf.Codes, d.Code)
		}
	}
	slices.Sort(p.WhatIf.Codes)
	p.WhatIf.Codes = slices.Compact(p.WhatIf.Codes)

	if err := w.read(p, false); err != nil {
		return nil, err
	}
	stood := p.earlier()
	if err := w.read(stood, true); err != nil {
		return nil, err
	}
	p.from(stood)
	if err := p.leave(); err != nil {
		return nil, err
	}
	return p, nil
}

// read adds the resources of the result to p, or with before those that stand
// before the deployment, each as it is then.
func (w whatIfResult) read(p *Plan, before bool) error {
	resources := w.resources()
	byID := map[string]*whatIfResource{}
	for _, r := range resources {
		if r.id != "" {
			byID[strings.ToLower(r.id)] = r
		}
	}
	for n, r := range resources {
		// A reference names a resource by this address, which nobody sees.
		r.configAddress = fmt.Sprintf("%s.r%d", azapiResource, n)
		r.steps = []addressStep{{name: r.configAddress}}
		r.Before, r.After = r.object(r.change.Before, byID), r.object(r.change.After, byID)
		if before && !r.Creates() {
			r.Actions, r.After = []string{"no-op"}, r.Before
		}
		if err := r.fromAzapi(); err != nil {
			return err
		}
		if r.Azure == nil {
			r.Type = cmp.Or(r.kind, "resource")
		}
		if r.change.Extension != nil || strings.EqualFold(r.kind, azureDeployment) {
			// It stands for resources nobody sees, so no list of the types
			// with no charge answers for it.
			r.Provider = ""
		}
	}
	types, err := azapiTypes()
	if err != nil {
		return err
	}
	if before {
		resources = slices.DeleteFunc(resources, func(r *whatIfResource) bool { return r.Creates() })
		maps.DeleteFunc(byID, func(_ string, r *whatIfResource) bool { return r.Creates() })
	}
	for _, r := range resources {
		p.linkWhatIf(r, types, byID)
		p.add(r.Resource)
		if r.untouched {
			// It is there for those that refer to it.
			p.Resources = p.Resources[:len(p.Resources)-1]
			if !before {
				p.WhatIf.Untouched++
			}
		}
	}
	return nil
}

// whatIfResource is a resource of the result on its way to one of the plan.
type whatIfResource struct {
	Resource
	change whatIfChange
	azureID
	untouched bool
}

// resources answers the resources of the result, each once, named, and those
// that exist and are not touched last.
func (w whatIfResult) resources() []*whatIfResource {
	for n := range w.Potential {
		w.Potential[n].potential = true
	}
	changes := withChildren(slices.Concat(w.Changes, w.Potential))
	slices.SortStableFunc(changes, func(a, b whatIfChange) int { return cmp.Compare(a.rank(), b.rank()) })
	expanded := map[string]bool{}
	for _, change := range changes {
		expanded[strings.ToLower(change.Deployment)] = true
	}
	seen := map[string]bool{}
	var resources []*whatIfResource
	for _, change := range changes {
		r := &whatIfResource{change: change, azureID: readID(change.ID), untouched: change.rank() > 1}
		lower := strings.ToLower(r.id)
		if r.id != "" && seen[lower] {
			continue
		}
		seen[lower] = true
		if stated, _ := cmp.Or(member(change.After, "type"), member(change.Before, "type")).(string); azureType.MatchString(stated) {
			r.kind = stated
		}
		if strings.EqualFold(r.kind, azureDeployment) && (r.untouched || expanded[lower] || change.holdsTemplate()) {
			// Its resources stand in the same list, and it costs nothing.
			continue
		}
		r.Type, r.Provider = azapiResource, Azapi
		r.act()
		resources = append(resources, r)
	}
	resources = oncePerPool(resources)
	named(resources)
	return resources
}

// rank orders the changes: those the deployment makes, those it may make, and
// the resources it does not touch.
func (c whatIfChange) rank() int {
	switch {
	case strings.EqualFold(c.Type, whatIfIgnore):
		return 2
	case c.potential:
		return 1
	}
	return 0
}

// act reads the change type: the actions a plan of Terraform states for the
// same change, or why the resource has no price.
func (r *whatIfResource) act() {
	c := &r.change
	kind := strings.ToLower(c.Type)
	switch kind {
	case whatIfCreate:
		r.Actions, c.Before = []string{"create"}, nil
	case whatIfDelete:
		r.Actions, c.After = []string{"delete"}, nil
	case whatIfModify:
		r.Actions = []string{"update"}
	case whatIfNoChange, whatIfIgnore:
		// Nothing of it changes, so either side tells both.
		r.Actions = []string{"no-op"}
		if c.After == nil {
			c.After = c.Before
		}
		c.Before = c.After
	default:
		r.Actions = []string{"update"}
		if c.Before == nil {
			r.Actions = []string{"create"}
		}
	}
	switch {
	case c.Extension != nil:
		r.kind = "extension"
		if plainText.MatchString(c.Extension.Name) {
			r.kind = c.Extension.Name
		}
		r.Untold = "it is a resource of an extension of Bicep, and no mapping prices those yet"
	case strings.EqualFold(r.kind, azureDeployment):
		r.Untold = "what-if does not list the resources of this nested deployment, so none of them is in the estimate"
	case c.potential:
		r.Untold = "what-if says it may change and not that it does, so it is in no figure"
	case kind == whatIfUnsupported:
		r.Untold = "what-if could not work out the change to it"
	case c.After == nil && !r.Deletes() || c.Before == nil && !r.Creates():
		r.Untold = "the what-if result does not hold its properties: run what-if with --result-format FullResourcePayloads"
	case !slices.Contains([]string{whatIfCreate, whatIfDelete, whatIfModify, whatIfNoChange, whatIfIgnore}, kind):
		r.Untold = "what-if states a change to it that this release does not know"
	}
}

// holdsTemplate says a nested deployment has its template in the result, which
// what-if expands. One it links to, or a template spec, is not expanded.
func (c whatIfChange) holdsTemplate() bool {
	body := Object{value: c.After}
	if c.After == nil {
		body.value = c.Before
	}
	inline, _ := body.property("properties.template")
	linked, _ := body.property("properties.templateLink")
	return inline.stated() && !linked.stated()
}

// azureID is what a resource's ID states. It is empty for one what-if could
// not work out.
type azureID struct {
	id, kind, name, group string
	// scope is the ID of the group or the subscription the resource is in,
	// and parent that of the resource it is a child of, or else scope.
	scope, parent string
}

// readID reads a resource's ID, as
// /subscriptions/S/resourceGroups/G/providers/Microsoft.Sql/servers/A/databases/B.
func readID(id string) azureID {
	steps := strings.Split(strings.Trim(id, "/"), "/")
	if strings.Contains(id, "[") || len(steps) < 2 {
		return azureID{}
	}
	out := azureID{id: "/" + strings.Join(steps, "/")}
	for n := 0; n+1 < len(steps); n += 2 {
		if strings.EqualFold(steps[n], "resourceGroups") {
			out.group = steps[n+1]
		}
	}
	at := len(steps)
	for n, step := range steps {
		if strings.EqualFold(step, "providers") {
			at = n
		}
	}
	join := func(steps []string) string { return "/" + strings.Join(steps, "/") }
	if at == len(steps) {
		// A group has no provider in its ID.
		if out.group != "" && len(steps) == 4 {
			out.kind, out.name, out.scope, out.parent = azureGroup, out.group, join(steps[:2]), join(steps[:2])
		}
		return out
	}
	own := steps[at+1:]
	if len(own) < 3 || len(own)%2 == 0 {
		return azureID{id: out.id, group: out.group}
	}
	kinds, names := own[:1:1], []string{}
	for n := 1; n < len(own); n += 2 {
		kinds, names = append(kinds, own[n]), append(names, own[n+1])
	}
	out.kind, out.name, out.scope = strings.Join(kinds, "/"), strings.Join(names, "/"), join(steps[:at])
	out.parent = out.scope
	if len(names) > 1 {
		out.parent = join(steps[:len(steps)-2])
	}
	return out
}

// withChildren adds the children a template states inside their parent, where
// the result still holds them there and has no change of their own.
func withChildren(changes []whatIfChange) []whatIfChange {
	listed := map[string]bool{}
	for _, c := range changes {
		listed[strings.ToLower(readID(c.ID).id)] = true
	}
	for n := 0; n < len(changes); n++ {
		c := changes[n]
		parent := readID(c.ID)
		if parent.kind == "" {
			continue
		}
		before, after := childrenOf(c.Before, parent), childrenOf(c.After, parent)
		for _, id := range slices.Compact(slices.Sorted(slices.Values(slices.Concat(slices.Collect(maps.Keys(before)), slices.Collect(maps.Keys(after)))))) {
			child := whatIfChange{ID: id, Type: c.Type, Before: before[id], After: after[id], Deployment: c.Deployment, potential: c.potential}
			switch lower := strings.ToLower(id); {
			case listed[lower], child.After == nil && !strings.EqualFold(c.Type, whatIfDelete):
				// A template that no longer states a child does not delete it.
				continue
			case child.Before == nil && !strings.EqualFold(c.Type, whatIfIgnore):
				child.Type = whatIfCreate
			}
			changes = append(changes, child)
		}
	}
	return changes
}

// childrenOf answers the resources inside one side of a resource, by ID.
func childrenOf(side map[string]any, parent azureID) map[string]map[string]any {
	children := map[string]map[string]any{}
	list, _ := member(side, "resources").([]any)
	for _, item := range list {
		child, _ := item.(map[string]any)
		kind, _ := member(child, "type").(string)
		name, _ := member(child, "name").(string)
		if kind == "" || name == "" || strings.Contains(name, "[") {
			continue
		}
		kind = kind[strings.LastIndex(kind, "/")+1:]
		children[parent.id+"/"+kind+"/"+name[strings.LastIndex(name, "/")+1:]] = child
	}
	return children
}

// oncePerPool leaves each node pool of a cluster in one place. A cluster
// states its pools in its body, and a pool of the deployment's own, or one of
// the cluster that exists, stands beside it as well.
func oncePerPool(resources []*whatIfResource) []*whatIfResource {
	const list = "agentPoolProfiles"
	pools := map[string]bool{}
	for _, r := range resources {
		if strings.EqualFold(r.kind, "Microsoft.ContainerService/managedClusters/agentPools") {
			pools[strings.ToLower(r.id)] = true
		}
	}
	inside := map[string]bool{}
	for _, r := range resources {
		if len(pools) == 0 || r.untouched || !strings.EqualFold(r.kind, "Microsoft.ContainerService/managedClusters") {
			continue
		}
		first := ""
		for _, side := range []*map[string]any{&r.change.After, &r.change.Before} {
			properties, _ := member(*side, "properties").(map[string]any)
			stated, _ := member(properties, list).([]any)
			var kept []any
			for _, pool := range stated {
				name, _ := member(pool, "name").(string)
				id := strings.ToLower(r.id + "/agentPools/" + name)
				if len(kept) == 0 && first == "" {
					first = id
				}
				if id == first || !pools[id] {
					kept = append(kept, pool)
				}
			}
			if len(kept) == len(stated) {
				continue
			}
			properties = maps.Clone(properties)
			maps.DeleteFunc(properties, func(key string, _ any) bool { return strings.EqualFold(key, list) })
			properties[list] = kept
			*side = maps.Clone(*side)
			maps.DeleteFunc(*side, func(key string, _ any) bool { return strings.EqualFold(key, "properties") })
			(*side)["properties"] = properties
		}
		// The first pool of the body is the cluster's own.
		inside[first] = true
	}
	return slices.DeleteFunc(resources, func(r *whatIfResource) bool { return pools[strings.ToLower(r.id)] && inside[strings.ToLower(r.id)] })
}

var (
	// symbol is the symbolic name of a resource, with the index a loop gives.
	symbol = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}(\[[0-9]{1,6}\])?$`)
	// printable is a resource's name an address can hold.
	printable = regexp.MustCompile(`^[\p{L}\p{N}_.()/@*:$ -]{1,512}$`)
)

// named gives each resource the address the estimate prints: its type and
// its symbolic name, or the name what-if prints, and its group in front of
// that where two would have one address. No address holds a subscription.
func named(all []*whatIfResource) {
	var resources []*whatIfResource
	for _, r := range all {
		if r.untouched {
			// Only a sentence about a resource that refers to it names it.
			r.Address = r.kind + "/" + r.name + ", which the deployment does not touch"
		} else {
			resources = append(resources, r)
		}
	}
	forms := make([][]string, len(resources))
	for n, r := range resources {
		kind := cmp.Or(r.kind, "resource")
		name := "(name not known)"
		if printable.MatchString(r.name) {
			name = r.name
		}
		if symbol.MatchString(r.change.Symbol) {
			forms[n] = append(forms[n], kind+"."+r.change.Symbol)
		}
		forms[n] = append(forms[n], kind+"/"+name)
		if r.group != "" && r.kind != azureGroup && printable.MatchString(r.group) {
			forms[n] = append(forms[n], r.group+"/"+kind+"/"+name)
		}
	}
	for alike := true; alike; {
		alike = false
		count := map[string]int{}
		for _, form := range forms {
			count[form[0]]++
		}
		for n, form := range forms {
			if count[form[0]] > 1 && len(form) > 1 {
				forms[n], alike = form[1:], true
			}
		}
	}
	inOrder := slices.Clone(resources)
	for n, r := range resources {
		r.Address = forms[n][0]
	}
	slices.SortStableFunc(inOrder, func(a, b *whatIfResource) int { return cmp.Compare(strings.ToLower(a.id), strings.ToLower(b.id)) })
	taken := map[string]int{}
	for _, r := range inOrder {
		if taken[r.Address]++; taken[r.Address] > 1 {
			r.Address = fmt.Sprintf("%s (%d)", r.Address, taken[r.Address])
		}
	}
}

// groupLocation is the expression of the location of the group a deployment
// is in, which what-if leaves as it is for a group that is not there yet.
var groupLocation = regexp.MustCompile(`(?i)^\[\s*resourceGroup\(\s*\)\.location\s*\]$`)

// object is one side of the resource, as the azapi provider states it.
func (r *whatIfResource) object(side map[string]any, byID map[string]*whatIfResource) Object {
	if side == nil && r.Untold == "" {
		return Object{}
	}
	value, unknown := resolved(side)
	if side == nil {
		value, unknown = nil, true
	}
	attributes := map[string]any{"type": r.kind, "body": value}
	later := map[string]any{"body": unknown}
	if r.id != "" {
		attributes["id"], attributes["parent_id"] = r.id, r.parent
		attributes["name"] = r.name[strings.LastIndex(r.name, "/")+1:]
	}
	if tags := member(value, "tags"); tags != nil {
		attributes["tags"] = tags
	}
	location, known := r.location(side, byID)
	switch {
	case known && location != "":
		attributes["location"] = location
	case !known:
		later["location"] = true
	}
	return Object{value: attributes, unknown: later}
}

// location answers where one side of the resource is. A resource does not
// move, so the other side tells it where this one does not; and known is false
// when only the deployment tells it.
func (r *whatIfResource) location(side map[string]any, byID map[string]*whatIfResource) (place string, known bool) {
	known = true
	for _, from := range []map[string]any{side, r.change.Before, r.change.After} {
		text, _ := member(from, "location").(string)
		known = known && text == ""
		if groupLocation.MatchString(text) {
			if group := byID[strings.ToLower(r.scope)]; group != nil && group != r {
				text, _ = group.location(group.change.After, nil)
			}
		}
		if text != "" && !isExpression(text) {
			return strings.ToLower(strings.ReplaceAll(text, " ", "")), true
		}
	}
	return "", known
}

// isExpression says a text is an expression of a template that what-if left as
// it is: only the deployment tells its value. Two brackets start a text.
func isExpression(text string) bool {
	return strings.HasPrefix(text, "[") && !strings.HasPrefix(text, "[[") && strings.HasSuffix(text, "]")
}

// resolved parts a value from what only the deployment tells of it: known has
// nothing in the place of an expression, and unknown says true there.
func resolved(value any) (known, unknown any) {
	switch v := value.(type) {
	case string:
		if isExpression(v) {
			return nil, true
		}
	case map[string]any:
		values, marks := make(map[string]any, len(v)), map[string]any{}
		for key, inner := range v {
			value, mark := resolved(inner)
			values[key] = value
			if mark != nil {
				marks[key] = mark
			}
		}
		return values, marks
	case []any:
		values, marks := make([]any, len(v)), make([]any, len(v))
		for n, inner := range v {
			values[n], marks[n] = resolved(inner)
		}
		return values, marks
	}
	return value, nil
}

// linkWhatIf gives a resource its references. The result states each by the
// ID of the resource it names, in the property that holds it.
func (p *Plan) linkWhatIf(r *whatIfResource, types map[string]azapiType, byID map[string]*whatIfResource) {
	if r.Azure == nil || r.Azure.As == "" {
		return
	}
	own := map[string][]string{}
	p.references[r.configAddress] = own
	for name, setting := range types[strings.ToLower(r.Azure.Type)].Settings {
		switch {
		case setting.Parent:
			own[name] = refersTo(r.parent, setting.To, byID)
			r.Azure.ofParent[name] = setting.Of != ""
		case len(setting.To) == 0:
		case !strings.Contains(setting.From, "[]."):
			at, property, _ := r.Azure.body.first(setting)
			v, _ := at.property(property)
			id, _ := v.Raw.(string)
			own[name] = refersTo(id, setting.To, byID)
		default:
			if r.Azure.blocks == nil {
				r.Azure.blocks = map[string][][]string{}
			}
			key := strings.ReplaceAll(name, "[].", ".")
			for _, v := range r.Azure.body.each(setting.From) {
				id, _ := v.Raw.(string)
				// One whose ID only the deployment tells may name any.
				if refs := refersTo(id, setting.To, byID); refs != nil || v.State == Unknown {
					r.Azure.blocks[key] = append(r.Azure.blocks[key], refs)
				}
			}
		}
	}
}

// refersTo answers the reference to the resource of the result with an ID, or
// to the one of a type of to that the ID is a part of, as the frontend of a
// load balancer. It is nil for a resource outside the result.
func refersTo(id string, to []string, byID map[string]*whatIfResource) []string {
	for at := readID(id); at.kind != ""; at = readID(at.parent) {
		if found := byID[strings.ToLower(at.id)]; found != nil && (to == nil || slices.Contains(to, found.Type)) {
			return []string{found.configAddress}
		}
		if to == nil {
			break
		}
	}
	return nil
}

// each answers a property of each item of a list of the body, as
// properties.connections[].id.
func (o Object) each(path string) []Value {
	at, inner, _ := strings.Cut(path, "[].")
	list, above := o.part(at)
	if above != "" || list.unknown == true {
		return []Value{{State: Unknown}}
	}
	items, _ := list.value.([]any)
	values := make([]Value, len(items))
	for n := range items {
		next := step{index: n}
		values[n], _ = Object{value: descend(list.value, next), unknown: descend(list.unknown, next), flat: o.flat}.property(inner)
	}
	return values
}
