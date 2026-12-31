package plan

import (
	"fmt"
	"sync"
)

// index finds the resources of a plan by what they hold. Each of its indexes
// is made for the first that asks. A plan of thousands of resources asks
// thousands of times, and to look through all of them for each would take
// minutes.
type index struct {
	making sync.Mutex
	// ready says the plan is read to its end. Until then a resource can still
	// change, and nothing is kept of what it holds.
	ready bool
	// standing are the resources that stand after the change, by their type.
	standing map[string][]Resource
	// groups are the resources of a type, by what they were asked for.
	groups map[question]map[string][]Resource
	// subnets are the zones of the subnets, by their ids.
	subnets map[string]subnet
}

// subnet is the zone of a subnet, where the plan tells it.
type subnet struct {
	zone string
	told bool
}

// finish says that no resource of the plan changes any more.
func (p *Plan) finish() {
	p.index.ready = true
	if p.stood != nil {
		p.stood.index.ready = true
	}
}

// AllOf answers the resources of a type that stand after the change, in the
// plan's order.
func (p *Plan) AllOf(resourceType string) []Resource {
	p.index.making.Lock()
	defer p.index.making.Unlock()
	if p.index.standing == nil {
		p.index.standing = map[string][]Resource{}
		for _, r := range p.Resources {
			if !r.Deletes() {
				p.index.standing[r.Type] = append(p.index.standing[r.Type], r)
			}
		}
	}
	return p.index.standing[resourceType]
}

// holding answers the resources of a type that may hold the text at path, in
// the plan's order: every one that does is among them. plainID reads the text
// each holds.
func (p *Plan) holding(resourceType, path, text string) []Resource {
	return p.grouped(question{from: resourceType, path: path}, plainID(text), func(r Resource) string {
		value, err := r.After.Get(path)
		own, isText := value.Raw.(string)
		if err != nil || !isText {
			return ""
		}
		return plainID(own)
	})
}

// inModuleOf answers the resources of a type in the module instance of r, in
// the plan's order.
func (p *Plan) inModuleOf(r Resource, resourceType string) []Resource {
	module := func(r Resource) string { return fmt.Sprint(r.steps[:len(r.steps)-1]) }
	return p.grouped(question{from: resourceType}, module(r), module)
}

// grouped answers those of the resources at.from that by gives the text wanted.
// It answers all of them for a plan that is not read to its end, and for a
// redacted one, whose readers note each gap they meet.
func (p *Plan) grouped(at question, wanted string, by func(Resource) string) []Resource {
	if !p.index.ready || p.gaps.isRedacted() {
		return p.ofType[at.from]
	}
	p.index.making.Lock()
	defer p.index.making.Unlock()
	groups, made := p.index.groups[at]
	if !made {
		groups = map[string][]Resource{}
		for _, r := range p.ofType[at.from] {
			text := by(r)
			groups[text] = append(groups[text], r)
		}
		if p.index.groups == nil {
			p.index.groups = map[question]map[string][]Resource{}
		}
		p.index.groups[at] = groups
	}
	return groups[wanted]
}

// subnetByID answers the zone of a subnet the plan or its prior state holds,
// found by its id. A redacted plan is read again each time, for the gaps that a
// reader is to meet.
func (p *Plan) subnetByID(id string) (string, bool) {
	if p.gaps.isRedacted() {
		found := p.subnetsByID()[id]
		return found.zone, found.told
	}
	p.index.making.Lock()
	defer p.index.making.Unlock()
	if p.index.subnets == nil {
		p.index.subnets = p.subnetsByID()
	}
	found := p.index.subnets[id]
	return found.zone, found.told
}

// subnetsByID reads the zone of every subnet. The first that states an id is
// the one it is of.
func (p *Plan) subnetsByID() map[string]subnet {
	subnets := map[string]subnet{}
	note := func(id any, zone string, told bool) {
		text, isText := id.(string)
		if _, noted := subnets[text]; isText && !noted {
			subnets[text] = subnet{zone: zone, told: told}
		}
	}
	for _, r := range p.ofType["aws_subnet"] {
		for _, side := range []Object{r.Before, r.After} {
			if value, err := side.Get("id"); err == nil && value.State == Known {
				zone, told := zoneIn(side)
				note(value.Raw, zone, told)
			}
		}
	}
	for _, read := range p.read {
		if read.kind == "aws_subnet" {
			zone, _ := read.values["availability_zone"].(string)
			note(read.values["id"], zone, zone != "")
		}
	}
	return subnets
}
