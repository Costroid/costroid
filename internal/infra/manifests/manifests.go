// Package manifests reads what Kubernetes manifests ask a cluster for: how many
// pods, and the CPU, the memory and the devices that each requests. It reads
// the manifests as helm template or kustomize build prints them, and no
// cluster.
package manifests

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/focusfile"
)

// Set is what the manifests of one deployment ask for. It holds sizes, counts
// and names, and nothing else of the manifests: no Secret, no ConfigMap and no
// environment of a container.
type Set struct {
	workloads map[focusfile.WorkloadName]workload
	// custom are the objects of other kinds that hold containers or requests,
	// each with its spec as text, to tell whether the change moves it.
	custom map[focusfile.WorkloadName]string
	// operated are the operators' resources that are counted.
	operated map[focusfile.WorkloadName]taken
	billed   billed
	// unread are the releases that were rendered without some of their values.
	// Their objects are in the rest of the set too.
	unread map[focusfile.WorkloadName]partial
	// sources are those of values that nobody read and that no release shows.
	sources []focusfile.ValueSource
	// objects counts every one, a ConfigMap too.
	objects int
}

// Blank says that nothing was rendered.
func (s *Set) Blank() bool { return s == nil || s.objects == 0 }

// workload is one that makes pods.
type workload struct {
	runs  string
	pods  focusfile.Pods
	notes []string
}

// object is what every manifest has.
type object struct {
	APIVersion string `yaml:"apiVersion"`
	Kind       string `yaml:"kind"`
	Metadata   struct {
		Name         string            `yaml:"name"`
		GenerateName string            `yaml:"generateName"`
		Namespace    string            `yaml:"namespace"`
		Annotations  map[string]string `yaml:"annotations"`
		Labels       map[string]string `yaml:"labels"`
		Finalizers   []string          `yaml:"finalizers"`
	} `yaml:"metadata"`
	Spec  yaml.Node   `yaml:"spec"`
	Items []yaml.Node `yaml:"items"`
	// Provisioner, Parameters, Reclaim and Expansion are those of a StorageClass.
	Provisioner yaml.Node `yaml:"provisioner"`
	Parameters  yaml.Node `yaml:"parameters"`
	Reclaim     yaml.Node `yaml:"reclaimPolicy"`
	Expansion   yaml.Node `yaml:"allowVolumeExpansion"`
}

func (o object) named() focusfile.WorkloadName {
	name := o.Metadata.Name
	if name == "" {
		name = strings.TrimRight(o.Metadata.GenerateName, "-.")
	}
	return focusfile.WorkloadName{Kind: o.Kind, Namespace: o.Metadata.Namespace, Name: name}
}

// label names the object in an error, when its names are ones a cluster takes.
func (o object) label() string {
	if of := o.named(); of.IsObject() {
		return of.Kind + " " + of.Name
	}
	return "an object whose name no cluster takes"
}

// group is the API group, empty for the core one.
func (o object) group() string {
	group, _, versioned := strings.Cut(o.APIVersion, "/")
	if !versioned {
		return ""
	}
	return group
}

// The annotations that make an object part of a deployment's steps, and not of
// what runs after it.
const (
	helmHook = "helm.sh/hook"
	argoHook = "argocd.argoproj.io/hook"
)

// scaler is an object that sets how many pods a workload has.
type scaler struct {
	target      focusfile.WorkloadName
	least, most int64
	notes       []string
	// stops says that a workload whose manifest asks for no pod is left at
	// none.
	stops bool
}

// reading gathers the objects of a file before those that name each other are
// joined.
type reading struct {
	set      *Set
	scalers  []scaler
	vertical []focusfile.WorkloadName
	stated   map[focusfile.WorkloadName]bool
	objects  int
	// operated are the resources that the fields of operators are read from.
	operated []object
}

// Read reads the manifests of one deployment: documents of YAML or JSON, one
// after the other.
func Read(data []byte) (*Set, error) {
	var documents []*yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	for {
		var node yaml.Node
		err := decoder.Decode(&node)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			// The library's error can repeat a line of the file.
			return nil, errors.New("it is no YAML, so it holds no manifests")
		}
		documents = append(documents, &node)
	}
	documents, sources, err := withoutSources(documents)
	if err != nil {
		return nil, err
	}
	set, err := setOf(documents)
	if err != nil {
		return nil, err
	}
	set.sources = sources
	if set.Blank() && len(sources) == 0 && len(bytes.TrimSpace(data)) > 0 {
		return nil, errors.New("it holds no Kubernetes object: each has an apiVersion and a kind")
	}
	set.unread, err = releases(documents)
	return set, err
}

// setOf is what the documents ask for together.
func setOf(documents []*yaml.Node) (*Set, error) {
	r := reading{stated: map[focusfile.WorkloadName]bool{}, set: &Set{
		workloads: map[focusfile.WorkloadName]workload{}, custom: map[focusfile.WorkloadName]string{}, operated: map[focusfile.WorkloadName]taken{},
		billed: billed{
			services: map[focusfile.WorkloadName]service{}, classes: map[string]storageClass{}, pods: map[focusfile.WorkloadName]podSpec{},
			routes: routes{
				ingresses: map[focusfile.WorkloadName]ingress{}, gateways: map[focusfile.WorkloadName]gateway{},
				classes: map[focusfile.WorkloadName]routeClass{}, settings: map[focusfile.WorkloadName]balancerSettings{},
			},
		},
	}}
	for _, node := range documents {
		if err := r.add(node); err != nil {
			return nil, err
		}
	}
	for _, o := range r.operated {
		if err := r.operate(o, r.operated); err != nil {
			return nil, fmt.Errorf("%s: %w", o.label(), err)
		}
	}
	r.join()
	r.set.objects = r.objects
	return r.set, nil
}

func (r *reading) add(node *yaml.Node) error {
	var o object
	if err := node.Decode(&o); err != nil {
		if o.Kind == "" {
			return errors.New("it holds a document that is no Kubernetes object")
		}
		return fmt.Errorf("%s: %w", o.label(), errForm)
	}
	if o.Kind == "" || o.APIVersion == "" {
		if node.Kind == yaml.DocumentNode && len(node.Content) == 1 && node.Content[0].Tag == "!!null" {
			return nil // an empty document, such as a template that printed only a comment
		}
		return errors.New("it holds a document that is no Kubernetes object: each has an apiVersion and a kind")
	}
	r.objects++
	if strings.HasSuffix(o.Kind, "List") && o.Items != nil {
		for i := range o.Items {
			if err := r.add(&o.Items[i]); err != nil {
				return err
			}
		}
		return nil
	}
	if onRequest(o.Metadata.Annotations[helmHook]) {
		return nil
	}
	err := r.read(o)
	if err == nil {
		err = r.set.billed.bills(o)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", o.label(), err)
	}
	return nil
}

// onRequest says that a hook of Helm runs only when someone asks for a chart's
// tests, takes the release out or takes it back to an earlier revision, and not
// when the chart is deployed.
func onRequest(hooks string) bool {
	return hooks != "" && !slices.ContainsFunc(strings.Split(hooks, ","), func(hook string) bool {
		hook = strings.TrimSpace(hook)
		return !strings.HasPrefix(hook, "test") && !slices.Contains([]string{"pre-delete", "post-delete", "pre-rollback", "post-rollback"}, hook)
	})
}

// read takes what one object asks for.
func (r *reading) read(o object) error {
	of := o.named()
	switch group := o.group(); {
	case group == "" && o.Kind == "Pod":
		var spec podSpec
		if err := o.Spec.Decode(&spec); err != nil {
			return errForm
		}
		spec.stays = o.Metadata.Annotations[notMoved] == "false"
		return r.workload(o, spec, focusfile.RunsAlways, new(count(1)))
	case group == "" && o.Kind == "ReplicationController",
		group == "apps" && slices.Contains([]string{"Deployment", "StatefulSet", "ReplicaSet", "DaemonSet"}, o.Kind),
		group == "argoproj.io" && o.Kind == "Rollout":
		var spec struct {
			Replicas *count       `yaml:"replicas"`
			Template *podTemplate `yaml:"template"`
		}
		if err := o.Spec.Decode(&spec); err != nil {
			return errForm
		}
		if spec.Template == nil {
			// A Rollout can name the Deployment whose pods it makes.
			return r.other(o)
		}
		runs := focusfile.RunsAlways
		if o.Kind == "DaemonSet" {
			runs, spec.Replicas = focusfile.RunsEachNode, new(count(1))
		}
		return r.workload(o, spec.Template.pod(), runs, spec.Replicas)
	case group == "batch" && o.Kind == "Job":
		var spec jobSpec
		if err := o.Spec.Decode(&spec); err != nil {
			return errForm
		}
		return r.workload(o, spec.Template.pod(), focusfile.RunsAtTimes, spec.pods())
	case group == "batch" && o.Kind == "CronJob":
		var spec struct {
			Suspend  bool `yaml:"suspend"`
			Template struct {
				Spec jobSpec `yaml:"spec"`
			} `yaml:"jobTemplate"`
		}
		if err := o.Spec.Decode(&spec); err != nil {
			return errForm
		}
		job := spec.Template.Spec
		job.Suspend = job.Suspend || spec.Suspend
		return r.workload(o, job.Template.pod(), focusfile.RunsAtTimes, job.pods())
	case group == "autoscaling" && o.Kind == "HorizontalPodAutoscaler":
		return r.horizontal(o)
	case group == "keda.sh" && o.Kind == "ScaledObject":
		return r.scaledObject(o)
	case group == "autoscaling.k8s.io" && o.Kind == "VerticalPodAutoscaler":
		var spec struct {
			Target reference `yaml:"targetRef"`
			Policy struct {
				Mode string `yaml:"updateMode"`
			} `yaml:"updatePolicy"`
		}
		if err := o.Spec.Decode(&spec); err != nil {
			return errForm
		}
		if spec.Policy.Mode != "Off" {
			r.vertical = append(r.vertical, spec.Target.in(of.Namespace))
		}
	case group == "" && (o.Kind == "PersistentVolumeClaim" || o.Kind == "Service"):
		// They are read among what is billed.
	case operators[o.APIVersion+" "+o.Kind] != nil:
		// An operator reads some of them beside others, so they wait for the end.
		r.operated = append(r.operated, o)
	case podMakers[group+" "+o.Kind]:
		return r.name(o)
	default:
		return r.other(o)
	}
	return nil
}

// errForm says that a manifest is not in the form of its kind, and repeats
// nothing of it.
var errForm = errors.New("it is not in the form of its kind")

// other names an object of another kind when its spec holds containers or
// requests, for an operator makes pods from it.
func (r *reading) other(o object) error {
	if !makesPods(&o.Spec) {
		return nil
	}
	return r.name(o)
}

// name keeps the resource of an operator for the comment to name.
func (r *reading) name(o object) error {
	text, err := yaml.Marshal(&o.Spec)
	if err != nil {
		return errForm
	}
	if of := o.named(); of.IsObject() {
		r.set.custom[of] = string(text)
	}
	return nil
}

// makesPods says whether a spec states containers, or the requests of some.
func makesPods(node *yaml.Node) bool {
	if node.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, value := node.Content[i].Value, node.Content[i+1]
			if key == "containers" && value.Kind == yaml.SequenceNode || key == "resources" && value.Kind == yaml.MappingNode && sizes(value) {
				return true
			}
		}
	}
	return slices.ContainsFunc(node.Content, makesPods)
}

func sizes(resources *yaml.Node) bool {
	for i := 0; i+1 < len(resources.Content); i += 2 {
		if key := resources.Content[i].Value; key == "requests" || key == "limits" {
			return true
		}
	}
	return false
}

func (r *reading) workload(o object, spec podSpec, runs string, replicas *count) error {
	each, notes, err := spec.asks()
	if err != nil {
		return err
	}
	if o.Metadata.Annotations[helmHook]+o.Metadata.Annotations[argoHook] != "" {
		runs = focusfile.RunsAtTimes
	}
	of, pods := o.named(), int64(1)
	if !of.IsObject() {
		return errForm
	}
	if replicas != nil {
		pods = int64(*replicas)
		r.stated[of] = true
	}
	r.set.workloads[of] = workload{runs: runs, pods: focusfile.Pods{Least: pods, Most: pods, Each: each}, notes: notes}
	r.set.billed.pods[of] = spec
	return r.set.billed.ephemeral(of, spec)
}

// join gives each workload the pods its autoscaler lets it have, and the notes
// of what sets its size.
func (r *reading) join() {
	scaled := map[focusfile.WorkloadName]bool{}
	for _, s := range r.scalers {
		w, ok := r.set.workloads[s.target]
		if !ok {
			continue
		}
		scaled[s.target] = true
		if s.stops && r.stated[s.target] && w.pods.Most == 0 {
			continue
		}
		w.pods.Least, w.pods.Most = s.least, max(s.least, s.most)
		w.notes = append(w.notes, s.notes...)
		r.set.workloads[s.target] = w
	}
	for _, target := range r.vertical {
		if w, ok := r.set.workloads[target]; ok {
			w.notes = append(w.notes, focusfile.NoteVertical)
			r.set.workloads[target] = w
		}
	}
	for of, w := range r.set.workloads {
		if !r.stated[of] && !scaled[of] {
			w.notes = append(w.notes, focusfile.NoteNoCount)
			r.set.workloads[of] = w
		}
	}
}

// totals are what the workloads of a set ask for together.
func (s *Set) totals() (least, most, eachNode focusfile.Requests) {
	for _, of := range sorted(s.workloads) {
		w := s.workloads[of]
		switch w.runs {
		case focusfile.RunsAlways:
			least, most = least.Plus(w.pods.Each.Times(w.pods.Least)), most.Plus(w.pods.Each.Times(w.pods.Most))
		case focusfile.RunsEachNode:
			eachNode = eachNode.Plus(w.pods.Each)
		}
	}
	return least, most, eachNode
}

func sorted[V any](of map[focusfile.WorkloadName]V) []focusfile.WorkloadName {
	return slices.SortedFunc(maps.Keys(of), func(a, b focusfile.WorkloadName) int {
		return slices.Compare([]string{a.Namespace, a.Name, a.Kind}, []string{b.Namespace, b.Name, b.Kind})
	})
}
