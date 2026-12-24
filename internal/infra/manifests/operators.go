package manifests

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/focusfile"
)

// operated is what an operator makes from one resource.
type operated struct {
	pods []podsMade
	// claims stand with no pod, and services are load balancers by their names.
	claims   []claimMade
	services map[string]service
	// under is the resource that this one takes its size from, the zero one for
	// none.
	under focusfile.WorkloadName
	// neverFewer says that the operator refuses to take some of the pods away.
	neverFewer bool
}

// podsMade are equal pods that an operator makes.
type podsMade struct {
	// name is the resource's own, or that of the Deployment or the set where
	// one resource makes several.
	name   string
	count  int64
	spec   podSpec
	claims []claimMade
}

// claimMade is a claim, or one for each pod.
type claimMade struct {
	names claimNames
	spec  claimSpec
	// These are as in volumeClaim.
	dropped, shrunk, podOwn, ended bool
	fixed, together, fills         bool
	resizes                        resizing
	part                           string
}

// claimNames are how an operator names the claims of its pods: a number stands
// between the two texts, and the first pod has first. A whole name has no
// number.
type claimNames struct {
	before, after string
	first         int64
	whole         bool
}

func (n claimNames) of(pod int64) string {
	if n.whole {
		return n.before
	}
	return fmt.Sprintf("%s%d%s", n.before, n.first+pod, n.after)
}

// rests has the claims of pods that do not run stand by themselves.
func (m *operated) rests(pods podsMade) podsMade {
	for n := range pods.count {
		for _, c := range pods.claims {
			if !c.podOwn {
				c.names.first += n
				m.claims = append(m.claims, c)
			}
		}
	}
	pods.count, pods.claims = 0, nil
	return pods
}

// errNotCounted says that the fields of a resource do not tell what its pods
// ask for, or that nothing here knows them. The comment then names the resource.
var errNotCounted = errors.New("its fields do not say what its pods ask for")

// check holds the names to those that a cluster takes, and reads each amount.
func (m operated) check() error {
	object := func(kind, name string) error {
		if !(focusfile.WorkloadName{Kind: kind, Name: name}).IsObject() {
			return errForm
		}
		return nil
	}
	var wrong []error
	claims := slices.Clone(m.claims)
	for _, pods := range m.pods {
		_, _, err := pods.spec.asks()
		wrong = append(wrong, err, object("Pod", pods.name))
		claims = append(claims, pods.claims...)
	}
	for _, c := range claims {
		_, err := c.spec.Resources.Requests["storage"].whole(1)
		wrong = append(wrong, err, object("PersistentVolumeClaim", c.names.of(0)))
	}
	for name := range m.services {
		wrong = append(wrong, object("Service", name))
	}
	return errors.Join(wrong...)
}

// taken is what a set holds of one resource of an operator.
type taken struct {
	text  string
	under focusfile.WorkloadName
	makes []focusfile.WorkloadName
	// neverFewer is as in operated.
	neverFewer bool
}

// stops are the annotations, and the label of RabbitMQ, that have an operator do
// nothing for a resource, each with its value.
var stops = map[string]string{
	"cnpg.io/reconciliationLoop":             "disabled",
	"strimzi.io/pause-reconciliation":        "true",
	"eck.k8s.elastic.co/managed":             "false",
	"eck.k8s.elastic.co/pause-orchestration": "true",
	"common.k8s.elastic.co/pause":            "true",
	"rabbitmq.com/pauseReconciliation":       "true",
}

// leftAlone says that the operator does nothing for the resource, so that what
// runs is not what the manifests state.
func (o object) leftAlone() bool {
	for key, value := range stops {
		if o.Metadata.Annotations[key] == value || o.Metadata.Labels[key] == value {
			return true
		}
	}
	return false
}

// operate counts what an operator makes from a resource, and names a resource
// that it cannot count. all are the resources of the deployment, some of which
// an operator reads beside this one.
func (r *reading) operate(o object, all []object) error {
	if o.leftAlone() {
		return r.name(o)
	}
	made, err := operators[o.APIVersion+" "+o.Kind](o, all)
	if err == nil {
		err = made.check()
	}
	if err != nil {
		return r.name(o)
	}
	text, err := yaml.Marshal(&o.Spec)
	if err != nil {
		return errForm
	}
	holds := taken{text: string(text), under: made.under, neverFewer: made.neverFewer}
	names := func(kind, name string) focusfile.WorkloadName {
		of := focusfile.WorkloadName{Kind: kind, Namespace: o.Metadata.Namespace, Name: name}
		holds.makes = append(holds.makes, of)
		return of
	}
	claim := func(c claimMade, as volumeClaim) error {
		as.by, as.kept, as.dropped, as.shrunk, as.podOwn = o.named(), o.kept(), c.dropped, c.shrunk, c.podOwn
		as.resizes, as.part, as.ended, as.fixed, as.together, as.fills = c.resizes, c.part, c.ended, c.fixed, c.together, c.fills
		return r.set.billed.claim(as, c.spec)
	}
	for _, pods := range made.pods {
		of := names(o.Kind, pods.name)
		for _, c := range pods.claims {
			if err := claim(c, volumeClaim{of: of, template: c.names.before + "*" + c.names.after, names: c.names}); err != nil {
				return err
			}
		}
		makes := o
		makes.Metadata.Name = pods.name
		if err := r.workload(makes, pods.spec, focusfile.RunsAlways, new(count(pods.count))); err != nil {
			return err
		}
	}
	for _, c := range made.claims {
		if err := claim(c, volumeClaim{of: names("PersistentVolumeClaim", c.names.of(0)), names: c.names}); err != nil {
			return err
		}
	}
	for _, name := range slices.Sorted(maps.Keys(made.services)) {
		one := made.services[name]
		one.kept = one.kept || o.kept()
		r.set.billed.services[names("Service", name)] = one
	}
	r.set.operated[o.named()] = holds
	return nil
}

// level has both sides of a change name a resource that one of them cannot
// count, or whose operator refuses the change. Its pods would seem to come or to
// go otherwise.
func level(before, after *Set) (*Set, *Set, map[focusfile.WorkloadName]bool) {
	uncounted, refused := maps.Clone(after.custom), map[focusfile.WorkloadName]bool{}
	for of, holds := range after.operated {
		if holds.neverFewer && before.runsMore(of, after) {
			uncounted[of], refused[of] = holds.text, true
		}
	}
	before = before.without(uncounted)
	return before, after.without(before.custom), refused
}

// runsMore says whether the resource runs more pods here than in the other set,
// which runs some.
func (s *Set) runsMore(of focusfile.WorkloadName, other *Set) bool {
	left := other.workloads[of].pods.Least
	return left > 0 && s.workloads[of].pods.Least > left
}

// without is the set with the resources that others names no longer counted, and
// the set itself where it counts none of them.
func (s *Set) without(others map[focusfile.WorkloadName]string) *Set {
	less, gone := *s, map[focusfile.WorkloadName]bool{}
	less.custom, less.operated = maps.Clone(s.custom), maps.Clone(s.operated)
	for of, holds := range s.operated {
		_, named := others[of]
		if _, under := others[holds.under]; !named && !under {
			continue
		}
		less.custom[of] = holds.text
		delete(less.operated, of)
		for _, made := range holds.makes {
			gone[made] = true
		}
	}
	if len(less.operated) == len(s.operated) {
		return s
	}
	less.workloads, less.billed.services, less.billed.pods = minus(s.workloads, gone), minus(s.billed.services, gone), minus(s.billed.pods, gone)
	less.billed.claims = slices.DeleteFunc(slices.Clone(s.billed.claims), func(c volumeClaim) bool { return gone[c.of] })
	return &less
}

// minus is a copy without the objects that are gone.
func minus[V any](of map[focusfile.WorkloadName]V, gone map[focusfile.WorkloadName]bool) map[focusfile.WorkloadName]V {
	kept := maps.Clone(of)
	maps.DeleteFunc(kept, func(name focusfile.WorkloadName, _ V) bool { return gone[name] })
	return kept
}

// decoded reads the spec of a resource into the fields that are counted.
func decoded[T any](o object) (T, error) {
	var spec T
	if o.Spec.Decode(&spec) != nil {
		return spec, errForm
	}
	return spec, nil
}

// serviceTemplate is what a resource states of a Service that its operator
// makes.
type serviceTemplate struct {
	Metadata struct {
		Name        string            `yaml:"name"`
		Annotations map[string]string `yaml:"annotations"`
	} `yaml:"metadata"`
	Spec serviceSpec `yaml:"spec"`
}

// balancers are the templates of type LoadBalancer.
func balancers(templates map[string]serviceTemplate) map[string]service {
	made := map[string]service{}
	for name, t := range templates {
		if t.Spec.Type == "LoadBalancer" {
			made[name] = t.Spec.made(t.Metadata.Annotations, false)
		}
	}
	return made
}

// alike has the operator's own container state what the resource states for it.
// A pod template may name it, to add to it.
func (p podSpec) alike(name string, own func(resources) resources) podSpec {
	p.Containers = slices.Clone(p.Containers)
	at := slices.IndexFunc(p.Containers, func(c container) bool { return c.Name == name })
	if at < 0 {
		at = len(p.Containers)
		p.Containers = append(p.Containers, container{Name: name})
	}
	p.Containers[at].Resources = own(p.Containers[at].Resources)
	return p
}

// joined joins the parts of a name that are not empty.
func joined(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(part string) bool { return part == "" }), "-")
}

// overlaid is own with what over states put over it.
func overlaid[V any](own, over map[string]V) map[string]V {
	both := map[string]V{}
	maps.Copy(both, own)
	maps.Copy(both, over)
	return both
}

// under puts what a pod template states over the resource's own size.
func (r resources) under(over resources) resources {
	return resources{Requests: overlaid(r.Requests, over.Requests), Limits: overlaid(r.Limits, over.Limits)}
}

// claimTemplate is a claim that a resource states for each of its pods.
type claimTemplate struct {
	Metadata struct {
		Name string `yaml:"name"`
	} `yaml:"metadata"`
	Spec claimSpec `yaml:"spec"`
}

// setClaims is what a StatefulSet does with the claims of its pods. Kubernetes
// keeps them unless it says otherwise.
type setClaims struct {
	Deleted string `yaml:"whenDeleted"`
	Scaled  string `yaml:"whenScaled"`
}

// claim is the one that each pod of the set makes from a template of the name.
func (s setClaims) claim(template, set string, spec claimSpec) claimMade {
	return claimMade{names: claimNames{before: joined(template, set) + "-"}, spec: spec, dropped: s.Deleted == "Delete", shrunk: s.Scaled == "Delete"}
}
