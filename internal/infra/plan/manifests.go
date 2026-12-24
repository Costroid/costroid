package plan

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
)

// Kubernetes is what a resource that a cluster makes from a manifest has beside
// its attributes: a volume of a claim, a load balancer of a Service, or pods
// that are billed by what they request.
type Kubernetes struct {
	Body
	// Kind is the kind of the object that makes it, as StatefulSet.
	Kind string
	// Assumed says what the attributes after the change take for granted, each
	// a clause.
	Assumed []string
}

// Manifests is what a cluster makes from its manifests before a change and
// after it, as far as its cloud bills it apart from the nodes. Its JSON is a
// plan that costroid infra manifests writes, and holds sizes, counts and names.
type Manifests struct {
	Form   int    `json:"costroid_manifests"`
	Before []Made `json:"before"`
	After  []Made `json:"after"`
}

// manifestsForm is the form of the JSON of Manifests that this release writes
// and reads.
const manifestsForm = 1

// Made is a resource that a cluster makes from a manifest, on one side of a
// change.
type Made struct {
	// Address names it among those of its side, and Kind is the kind of the
	// object that makes it.
	Address string `json:"address"`
	Kind    string `json:"kind"`
	// Type is the type of Terraform's that makes the same, of Provider, as
	// aws_ebs_volume of hashicorp/aws. Both are empty where Untold is set.
	Type     string `json:"type,omitempty"`
	Provider string `json:"provider,omitempty"`
	Region   string `json:"region,omitempty"`
	// Values are its attributes: texts, bools and whole numbers of int64.
	Values map[string]any `json:"values,omitempty"`
	// Untold says why the manifests do not tell what it is.
	Untold string `json:"untold,omitempty"`
	// Unread are parts of it that cost money and that no attribute states.
	Unread []Part `json:"unread,omitempty"`
	// Assumed and Notes are as those of a resource.
	Assumed []string `json:"assumed,omitempty"`
	Notes   []Part   `json:"notes,omitempty"`
	// Size is that of a volume in bytes, told or not. It is no part of the JSON.
	Size int64 `json:"-"`
}

// Marshal is the JSON that the parser of a plan reads back.
func (m Manifests) Marshal() ([]byte, error) {
	m.Form = manifestsForm
	return json.MarshalIndent(m, "", "  ")
}

// ofManifests says that the JSON is of Manifests, whose form comes first.
func ofManifests(data []byte) bool {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return false
	}
	key, err := decoder.Token()
	return err == nil && key == "costroid_manifests"
}

func parseManifests(data []byte) (*Plan, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var m Manifests
	if err := decoder.Decode(&m); err != nil {
		return nil, fmt.Errorf("the plan is not what costroid infra manifests --billed writes: %w", err)
	}
	if m.Form != manifestsForm {
		return nil, fmt.Errorf("the plan is of form %d of what costroid infra manifests --billed writes, and this release reads %d: use one release for both", m.Form, manifestsForm)
	}
	for _, side := range [][]Made{m.Before, m.After} {
		named := make(map[string]bool, len(side))
		for _, one := range side {
			switch {
			case one.Address == "" || named[one.Address]:
				return nil, errors.New("the plan is not what costroid infra manifests --billed writes: it names a resource twice, or not at all")
			case (one.Type == "") != (one.Untold != ""), (one.Type == "") != (one.Provider == ""):
				return nil, errors.New("the plan is not what costroid infra manifests --billed writes: it does not say what a resource is")
			}
			named[one.Address] = true
		}
	}
	return m.Plan(), nil
}

// Plan is the change from the one side to the other.
func (m Manifests) Plan() *Plan {
	p := newPlan()
	p.stood, p.was = p.earlier(), map[int]int{}
	had := make(map[string]Made, len(m.Before))
	for _, one := range m.Before {
		had[one.Address] = one
	}
	for _, is := range m.After {
		was, stood := had[is.Address]
		delete(had, is.Address)
		if stood && was.Type != is.Type && was.Type != "" && is.Type != "" {
			// Another thing takes its place, and the two have no attribute in
			// common.
			p.made(&was, nil)
			stood = false
		}
		if stood {
			p.made(&was, &is)
			continue
		}
		p.made(nil, &is)
	}
	for _, one := range m.Before {
		if was, gone := had[one.Address]; gone {
			p.made(&was, nil)
		}
	}
	return p
}

// made takes one resource into the plan and, where it stood before the change,
// into the plan of that. A side it is not on is nil.
func (p *Plan) made(was, is *Made) {
	side := cmp.Or(is, was)
	r := Resource{Address: side.Address, Provider: side.Provider, Type: side.Type, region: side.Region, Kubernetes: &Kubernetes{Kind: side.Kind}}
	if was != nil {
		r.Before = was.attributes()
		r.Type, r.Provider, r.region = cmp.Or(r.Type, was.Type), cmp.Or(r.Provider, was.Provider), cmp.Or(r.region, was.Region)
		r.Kubernetes.UntoldBefore, r.Kubernetes.UnreadBefore = was.Untold, was.Unread
	}
	if is != nil {
		r.After = is.attributes()
		r.Kubernetes.UntoldAfter, r.Kubernetes.UnreadAfter = is.Untold, is.Unread
		r.Kubernetes.Assumed, r.Notes = is.Assumed, is.Notes
	}
	r.Type = cmp.Or(r.Type, side.Kind)
	if side.Untold != "" && side.Type == "" {
		// No mapping is asked for a kind that has none.
		r.Untold = side.Untold
	}
	switch {
	case was == nil:
		r.Actions = []string{"create"}
	case is == nil:
		r.Actions = []string{"delete"}
	case reflect.DeepEqual(r.Before, r.After) && reflect.DeepEqual(was.Unread, is.Unread) && was.Untold == is.Untold:
		r.Actions = []string{"no-op"}
	default:
		r.Actions = []string{"update"}
	}
	r.configAddress = fmt.Sprintf("%s.r%d", r.Type, p.number)
	r.steps = []addressStep{{name: r.configAddress}}
	p.set[r.configAddress] = keys(r.side())
	p.add(r)
	if was == nil {
		return
	}
	then := r
	then.Actions, then.After, then.Notes = []string{"no-op"}, r.Before, nil
	then.Type = cmp.Or(was.Type, r.Type)
	p.was[p.number] = len(p.stood.Resources)
	p.stood.set[r.configAddress] = keys(r.Before)
	p.stood.add(then)
}

func (m Made) attributes() Object {
	values := maps.Clone(m.Values)
	for name, value := range values {
		if whole, isNumber := value.(int64); isNumber {
			values[name] = json.Number(fmt.Sprint(whole))
		}
	}
	if values == nil {
		values = map[string]any{}
	}
	return Object{value: values}
}

// keys are the attributes that have a value.
func keys(o Object) map[string]bool {
	values, _ := o.value.(map[string]any)
	set := make(map[string]bool, len(values))
	for name := range values {
		set[name] = true
	}
	return set
}
