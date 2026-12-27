package plan

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// A plan holds what stands after the change, and in stood another plan of what
// stood before it. There every resource stands as it was, one the change
// creates is absent and one it deletes is present. A reader of the month before
// asks that plan, so that no resource takes its price from what the change makes
// of another.
//
// The configuration is the one after the change. What it says a resource refers
// to holds for the time before where the change leaves the attribute as it is.
// Elsewhere the ids, the ARNs and the names in the state tell it. Where they do
// not, the reference is not proven, and Missed says so of any reading that
// needs it.

// Stood answers the plan of what stood before the change, and r in it. A plan
// that is of what stands, and a resource the change creates, answer themselves.
func (p *Plan) Stood(r Resource) (*Plan, Resource) {
	if n, there := p.was[r.n]; there {
		return p.stood, p.stood.Resources[n]
	}
	return p, r
}

// from gives the plan the one of what stood before it. Both name a resource by
// one address.
func (p *Plan) from(stood *Plan) {
	at := make(map[string]int, len(stood.Resources))
	for n, r := range stood.Resources {
		at[r.Address] = n
	}
	p.stood, p.was = stood, make(map[int]int, len(stood.Resources))
	for _, r := range p.Resources {
		if n, there := at[r.Address]; there && !r.Creates() {
			p.was[r.n] = n
		}
	}
}

// earlier answers a plan of the same run that holds no resource yet.
func (p *Plan) earlier() *Plan {
	q := newPlan()
	q.FormatVersion, q.Version, q.Partial, q.Errored, q.Timestamp = p.FormatVersion, p.Version, p.Partial, p.Errored, p.Timestamp
	q.WhatIf, q.Preview, q.Stacks = p.WhatIf, p.Preview, p.Stacks
	q.gaps = &gaps{answers: map[question]string{}}
	return q
}

// standing answers a plan of the same configuration that holds no resource yet.
func (p *Plan) standing() *Plan {
	q := p.earlier()
	q.providers, q.variables, q.configured, q.blocks, q.set, q.listed = p.providers, p.variables, p.configured, p.blocks, p.set, p.listed
	q.inputs, q.arguments, q.outputs, q.defaults, q.forEach, q.read, q.told = p.inputs, p.arguments, p.outputs, p.defaults, p.forEach, p.read, p.told
	q.past = true
	for address, own := range p.references {
		if strings.HasPrefix(configName(address), "azapi_") {
			// linkAzapi adds to these, for the resources of one plan.
			own = maps.Clone(own)
		}
		q.references[address] = own
	}
	if p.gaps != nil {
		q.gaps.redacted, q.gaps.files = p.gaps.redacted, p.gaps.files
	}
	return q
}

// linked is what a resource refers to where the configuration does not tell.
type linked struct {
	// whole says the configuration has no block of the resource, so that
	// nothing it says is of it.
	whole bool
	// references and blocks are as those of the Plan, for each path the
	// configuration does not tell.
	references map[string][]string
	blocks     map[string][][]string
	// unproven are the paths that named a resource the values do not tell, each
	// with whether it may be one of the plan.
	unproven map[string]bool
	// set are the attributes that had a value.
	set map[string]bool
}

// told says the references at path are those of l, and not the
// configuration's.
func (l *linked) told(path string) bool {
	if l == nil {
		return false
	}
	_, told := l.references[path]
	return told || l.whole
}

// refs answers what the attribute at path of r refers to, path without the
// marks of its blocks.
func (p *Plan) refs(r Resource, path string) []string {
	if l := p.links[r.n]; l.told(path) {
		return l.references[path]
	}
	return p.referencesFrom(r)[path]
}

// unproven notes that the plan does not tell what the attribute at path of r
// referred to. With possible it does so only where that may be a resource of the
// plan.
func (p *Plan) unproven(r Resource, path string, possible bool) {
	l := p.links[r.n]
	if l == nil {
		return
	}
	if may, unproven := l.unproven[path]; unproven && (may || !possible) {
		p.gaps.meet(path + " of " + r.Address + " named another resource before the change, and the plan does not tell which")
	}
}

// ofPlan starts a reference to one resource of the plan, by its number.
const ofPlan = "="

// refTo is a reference to r alone.
func refTo(r Resource) string { return fmt.Sprintf("%s%d %s", ofPlan, r.n, r.configAddress) }

// targetOf reads what refTo writes.
func targetOf(ref string) (t target, ok bool) {
	rest, ok := strings.CutPrefix(ref, ofPlan)
	if !ok {
		return target{}, false
	}
	number, address, _ := strings.Cut(rest, " ")
	is, err := strconv.Atoi(number)
	return target{is: is, address: address}, err == nil
}

// linker finds what resources of a plan refer to by the values they hold.
type linker struct {
	plan *Plan
	// of are the resources by their numbers, ofType by type, and named by what
	// others name them by.
	of     map[int]*stood
	ofType map[string][]*stood
	named  map[string][]*stood
	// ids are the names of ofType by their length, filled in as they are asked.
	ids map[string]map[int]map[string]bool
	// held are the resources by a value of one of their attributes.
	held map[holding][]*stood
}

// holding is a value that a resource of one block holds: one it is named by, or
// a text of its attributes.
type holding struct {
	block, value string
	names        bool
}

func newLinker(p *Plan) *linker {
	l := &linker{plan: p, of: map[int]*stood{}, ofType: map[string][]*stood{}, named: map[string][]*stood{}, ids: map[string]map[int]map[string]bool{}, held: map[holding][]*stood{}}
	for _, r := range p.Resources {
		if r.Deletes() {
			continue
		}
		values, _ := r.After.value.(map[string]any)
		one := &stood{Resource: r, values: values, ref: refTo(r)}
		l.of[r.n], l.ofType[r.Type] = one, append(l.ofType[r.Type], one)
		for _, id := range one.ids() {
			if of := l.named[id]; len(of) == 0 || of[len(of)-1] != one {
				l.named[id] = append(of, one)
			}
			key := holding{r.configAddress, id, true}
			l.held[key] = append(l.held[key], one)
		}
		for _, value := range values {
			if text, isText := value.(string); isText {
				key := holding{r.configAddress, text, false}
				l.held[key] = append(l.held[key], one)
			}
		}
	}
	return l
}

// values answers what the values of r name, by path.
func (l *linker) values(r Resource) *linked {
	one := l.of[r.n]
	found := linking{of: one, named: l.named, parents: true, references: map[string][]string{}, blocks: map[string][][]string{}}
	found.doubts = &doubts{at: map[string]bool{}}
	out := &linked{references: found.references, blocks: found.blocks, unproven: found.doubts.at, set: map[string]bool{}}
	for name, value := range one.values {
		if out.set[name] = value != "" && holdsValue(value); out.set[name] && !slices.Contains(ownOnly, name) {
			found.attribute(name, value)
		}
	}
	return out
}

// alone readies r, which no block of the configuration is of: it takes out of
// its blocks what another resource of the plan makes, and gives it the Region
// its own attributes tell, as no block names its provider.
func (l *linker) alone(r Resource) Resource {
	one := l.of[r.n]
	if region := one.ownRegion(); region != "" && one.Provider == "hashicorp/aws" {
		r.region = region
	}
	// The change itself has the same values.
	one.values = maps.Clone(one.values)
	for _, b := range listedBeside[r.Type] {
		if items, _ := one.values[b.block].([]any); len(items) > 0 {
			one.values[b.block] = slices.Clone(items)
		}
	}
	one.leaveOut(l.ofType)
	r.Before.value, r.After.value = one.values, one.values
	return r
}

// whole links a resource that no block of the configuration is of.
func (l *linker) whole(r Resource) {
	found := l.values(r)
	found.whole = true
	l.plan.links[r.n] = found
}

// before links r, which stands as it was before the change, where the change
// leaves it as now: the paths at which its values are others.
func (l *linker) before(r, now Resource) {
	p := l.plan
	configured, found := p.references[r.configAddress], l.values(r)
	out := &linked{references: map[string][]string{}, blocks: map[string][][]string{}, unproven: map[string]bool{}, set: map[string]bool{}}
	paths := maps.Clone(configured)
	maps.Copy(paths, found.references)
	for path := range paths {
		steps := strings.Split(path, ".")
		was, wasLater := valuesAt(r.After.value, r.After.unknown, steps)
		is, isLater := valuesAt(now.After.value, now.After.unknown, steps)
		if wasLater || !isLater && !now.Deletes() && reflect.DeepEqual(was, is) {
			continue
		}
		targets, followed := p.follow(strings.TrimSuffix(r.configAddress, configName(r.configAddress)), "", configured[path], 0)
		if len(was) > 0 && followed && l.bears(r, targets, was) {
			continue
		}
		out.references[path], out.blocks[path] = found.references[path], found.blocks[path]
		if found.unproven[path] {
			out.unproven[path] = true
		}
		if len(was) > 0 && len(out.references[path]) == 0 && followed && len(targets) > 0 {
			out.unproven[path] = l.within(targets, was)
		}
	}
	for name := range found.set {
		was, wasLater := valuesAt(r.After.value, r.After.unknown, []string{name})
		is, isLater := valuesAt(now.After.value, now.After.unknown, []string{name})
		if wasLater || !isLater && reflect.DeepEqual(was, is) {
			continue
		}
		// The provider fills in the blocks that the configuration leaves out and
		// only the apply tells, as the volumes of an instance. Of a block that a
		// dynamic one makes the plan tells a part. The volumes that a server had
		// were there, whoever wrote them.
		filled := descend(now.After.unknown, step{key: name}) == true && !p.set[r.configAddress][name] && !(name == ebsVolumes && len(outlasting[r.Type]) > 0)
		out.set[name] = found.set[name] && !(filled && ofBlocks(was))
	}
	if len(out.references)+len(out.set) > 0 {
		p.links[r.n] = out
	}
}

// ofBlocks says whether the values of an attribute are its blocks.
func ofBlocks(values []any) bool {
	return slices.ContainsFunc(values, func(value any) bool {
		if items, listed := value.([]any); listed {
			return ofBlocks(items)
		}
		_, block := value.(map[string]any)
		return block
	})
}

// doubts are what the names in a state leave open. A name is of one resource of
// its type in one account and Region alone, and a plan can hold several.
type doubts struct {
	met bool
	at  map[string]bool
}

// nearest leaves out of what a name is of each resource that stands elsewhere
// than of, and one stands where of does. It notes whether several of one type
// are left.
func (d *doubts) nearest(of *stood, found []*stood) []*stood {
	if len(found) < 2 {
		return found
	}
	near := map[string]int{}
	for _, one := range found {
		if one != of && !one.elsewhere(of) {
			near[one.Type]++
		}
	}
	return slices.DeleteFunc(slices.Clone(found), func(one *stood) bool {
		d.met = d.met || near[one.Type] > 1
		return near[one.Type] > 0 && one.elsewhere(of)
	})
}

// elsewhere says the values of two resources state another Region, account or
// project for each.
func (r *stood) elsewhere(other *stood) bool {
	apart := func(a, b string) bool { return a != "" && b != "" && a != b }
	project := func(of *stood) string { text, _ := of.values["project"].(string); return text }
	return apart(r.ownRegion(), other.ownRegion()) || apart(r.account(), other.account()) || apart(project(r), project(other))
}

// account is the AWS account in the ARN of the resource.
func (r *stood) account() string {
	arn, _ := r.values["arn"].(string)
	if parts := strings.SplitN(arn, ":", 6); len(parts) == 6 && parts[0] == "arn" {
		return parts[4]
	}
	return ""
}

// bears says every value is one of a resource the targets name, and every such
// resource has one of the values, so that the configuration named the same ones
// before the change.
func (l *linker) bears(r Resource, targets []target, values []any) bool {
	borne := map[int]bool{}
	for _, t := range targets {
		has := false
		named := func(one *stood) bool { return t.names(one.Resource, r) }
		for n, value := range values {
			text, isText := value.(string)
			if !isText {
				continue
			}
			if slices.ContainsFunc(l.held[holding{t.address, plainID(text), true}], named) ||
				slices.ContainsFunc(l.held[holding{t.address, text, false}], named) && !l.namesPeer(t, text) {
				borne[n], has = true, true
			}
		}
		if !has {
			return false
		}
	}
	return len(borne) == len(values)
}

// namesPeer says a text is what a resource of the type of t is named by. A
// target that holds it in an attribute then is not what it named: the master
// user of one cluster can have the name of another, and a pool holds the id of
// the pool it is a part of.
func (l *linker) namesPeer(t target, text string) bool {
	kind, _, _ := strings.Cut(configName(t.address), ".")
	return slices.ContainsFunc(l.named[plainID(text)], func(one *stood) bool { return one.Type == kind })
}

// within says a value may be made of what names a resource of the types the
// targets are of, as table/orders is of the table orders.
func (l *linker) within(targets []target, values []any) bool {
	types := map[string]bool{}
	for _, t := range targets {
		kind, _, _ := strings.Cut(configName(t.address), ".")
		types[kind] = true
	}
	for kind := range types {
		for length, ids := range l.idsOf(kind) {
			for _, value := range values {
				text, _ := value.(string)
				text = plainID(text)
				for at := 0; at+length <= len(text); at++ {
					if ids[text[at:at+length]] {
						return true
					}
				}
			}
		}
	}
	return false
}

// idsOf answers what names the resources of a type, by its length. A plan can
// hold thousands of them, so a value is looked up and not held against each.
func (l *linker) idsOf(resourceType string) map[int]map[string]bool {
	if found, ok := l.ids[resourceType]; ok {
		return found
	}
	found := map[int]map[string]bool{}
	for _, one := range l.ofType[resourceType] {
		for _, id := range one.ids() {
			if found[len(id)] == nil {
				found[len(id)] = map[string]bool{}
			}
			found[len(id)][id] = true
		}
	}
	l.ids[resourceType] = found
	return found
}

// valuesAt answers the values at a path that goes through blocks, in their
// order. later says that one of them is not known.
func valuesAt(value, unknown any, steps []string) (values []any, later bool) {
	if unknown == true {
		return nil, true
	}
	if list, isList := value.([]any); isList {
		for n, item := range list {
			more, waits := valuesAt(item, descend(unknown, step{index: n}), steps)
			values, later = append(values, more...), later || waits
		}
		return values, later
	}
	if len(steps) > 0 {
		return valuesAt(descend(value, step{key: steps[0]}), descend(unknown, step{key: steps[0]}), steps[1:])
	}
	if value == nil || value == "" {
		return nil, false
	}
	return []any{value}, marked(unknown)
}

// forgotten is the note of a resource that the plan forgets.
const forgotten = "The plan forgets it and does not destroy it, so it goes on costing the same."

// keep splits a change that forgets a resource, or whose destroy leaves it in
// the cloud, in what the change makes, where it makes one, and what stays. why
// says why it stays.
func (c resourceChange) keep() (made, stays *resourceChange, why string) {
	if why = c.leftBehind(); why == "" {
		if !slices.Contains(c.Change.Actions, "forget") {
			return &c, nil, ""
		}
		why = forgotten
	}
	kept := c
	kept.Change.Actions = []string{"no-op"}
	kept.Change.After, kept.Change.AfterUnknown, kept.Change.AfterSensitive = c.Change.Before, nil, c.Change.BeforeSensitive
	if !slices.Contains(c.Change.Actions, "create") {
		return nil, &kept, why
	}
	// It is replaced, and the one before goes on beside the new one.
	kept.Address += keptSuffix
	c.Change.Actions, c.Change.Before, c.Change.BeforeSensitive = []string{"create"}, nil, nil
	return &c, &kept, why
}

// take reads the changes of a plan of Terraform into p, and what stood before
// them into the plan it is from.
func (p *Plan) take(changes []resourceChange) error {
	p.apart(changes)
	stood := p.standing()
	p.was = map[int]int{}
	var kept, forgets []int
	azapi := false
	one := func(change resourceChange, why string) error {
		r := change.resource()
		ofAzapi := r.ofAzapi()
		p.withhold(&r, ofAzapi)
		before := r
		if ofAzapi {
			azapi = true
			if err := r.fromAzapi(); err != nil {
				return err
			}
		}
		if why != "" {
			r.Notes = append(r.Notes, Part{Name: "what stays", Reason: why})
		}
		r.LeftBehind = why != "" && why != forgotten
		r.Before.gaps, r.After.gaps = p.redactedGaps(), p.redactedGaps()
		p.add(r)
		if why != "" {
			forgets = append(forgets, len(p.Resources)-1)
		}
		if r.Creates() {
			return nil
		}
		before.Actions, before.After = []string{"no-op"}, before.Before
		if ofAzapi {
			if err := before.fromAzapi(); err != nil {
				return err
			}
		}
		before.Before.gaps, before.After.gaps = stood.redactedGaps(), stood.redactedGaps()
		p.was[p.number] = len(stood.Resources)
		stood.add(before)
		kept = append(kept, len(p.Resources)-1)
		return nil
	}
	for _, change := range changes {
		if change.Mode != "managed" {
			continue
		}
		made, stays, why := change.keep()
		if made != nil {
			if err := one(*made, ""); err != nil {
				return err
			}
		}
		if stays != nil {
			if err := one(*stays, why); err != nil {
				return err
			}
		}
	}
	p.stood = stood
	if azapi {
		if err := cmp.Or(p.linkAzapi(), stood.linkAzapi()); err != nil {
			return err
		}
	}
	for _, r := range p.Resources {
		if r.Creates() {
			stood.absent[r.configAddress] = append(stood.absent[r.configAddress], r)
		}
	}
	p.linkStood(kept, forgets)
	p.findUnlisted()
	return p.leave()
}

// linkStood finds what the resources refer to where the configuration does not
// tell: of those before the change, at kept in p, and of those it forgets.
func (p *Plan) linkStood(kept, forgets []int) {
	gone := func(r Resource) bool {
		_, configured := p.configured[r.configAddress]
		return !configured
	}
	var before, after *linker
	for _, n := range kept {
		now := p.Resources[n]
		_, r := p.Stood(now)
		if !gone(r) && slices.Equal(now.Actions, []string{"no-op"}) {
			continue
		}
		if before == nil {
			before = newLinker(p.stood)
		}
		if gone(r) {
			p.stood.replace(p.was[now.n], before.alone(r))
			before.whole(r)
			continue
		}
		before.before(r, now)
	}
	for _, n := range forgets {
		r := p.Resources[n]
		if !gone(r) {
			continue
		}
		if after == nil {
			after = newLinker(p)
		}
		p.replace(n, after.alone(r))
		after.whole(r)
	}
}

// replace puts r in the place of the resource at at, which is the same one read
// again.
func (p *Plan) replace(at int, r Resource) {
	p.Resources[at] = r
	for _, list := range [][]Resource{p.ofType[r.Type], p.configuredAt[r.configAddress]} {
		if n := slices.IndexFunc(list, func(other Resource) bool { return other.n == r.n }); n >= 0 {
			list[n] = r
		}
	}
}

// resource is the change as a resource of the plan.
func (c resourceChange) resource() Resource {
	address := strings.TrimSuffix(c.Address, keptSuffix)
	return Resource{
		Address:       c.Address,
		Type:          c.Type,
		Provider:      source(c.ProviderName),
		Actions:       c.Change.Actions,
		Before:        Object{value: c.Change.Before, sensitive: c.Change.BeforeSensitive},
		After:         Object{value: c.Change.After, unknown: c.Change.AfterUnknown, sensitive: c.Change.AfterSensitive},
		configAddress: BlockAddress(address),
		steps:         stepsOf(address),
	}
}
