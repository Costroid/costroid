package manifests

import (
	"cmp"
	"strings"

	"github.com/Costroid/costroid/internal/focusfile"
)

// reference names the workload an autoscaler acts on.
type reference struct {
	Kind string `yaml:"kind"`
	Name string `yaml:"name"`
}

func (r reference) in(namespace string) focusfile.WorkloadName {
	return focusfile.WorkloadName{Kind: cmp.Or(r.Kind, "Deployment"), Namespace: namespace, Name: r.Name}
}

// notesOf are the notes of the requests an autoscaler measures use against.
func notesOf(onCPU, onMemory bool) []string {
	var notes []string
	if onCPU {
		notes = append(notes, focusfile.NoteScalesOnCPU)
	}
	if onMemory {
		notes = append(notes, focusfile.NoteScalesOnMemory)
	}
	return notes
}

// horizontal reads a HorizontalPodAutoscaler. One that names no metric scales
// on CPU use.
func (r *reading) horizontal(o object) error {
	type target struct {
		Type string `yaml:"type"`
		// Utilization is how autoscaling/v2beta1 states the share.
		Utilization *count `yaml:"averageUtilization"`
	}
	type measured struct {
		Name        string `yaml:"name"`
		Target      target `yaml:"target"`
		Utilization *count `yaml:"targetAverageUtilization"`
	}
	var spec struct {
		Target  reference `yaml:"scaleTargetRef"`
		Least   *count    `yaml:"minReplicas"`
		Most    *count    `yaml:"maxReplicas"`
		Metrics []struct {
			Type      string   `yaml:"type"`
			Resource  measured `yaml:"resource"`
			Container measured `yaml:"containerResource"`
		} `yaml:"metrics"`
	}
	if err := o.Spec.Decode(&spec); err != nil {
		return errForm
	}
	on := map[string]bool{cpu: len(spec.Metrics) == 0}
	for _, metric := range spec.Metrics {
		for _, m := range []measured{metric.Resource, metric.Container} {
			if m.Target.Utilization != nil || m.Utilization != nil {
				on[m.Name] = true
			}
		}
	}
	r.scalers = append(r.scalers, scaler{
		target: spec.Target.in(o.Metadata.Namespace), least: spec.Least.or(1), most: spec.Most.or(1), notes: notesOf(on[cpu], on[memory]), stops: true,
	})
	return nil
}

// KEDA's own counts, for a ScaledObject that states none.
const (
	kedaLeast = 0
	kedaMost  = 100
)

// scaledObject reads a ScaledObject of KEDA.
func (r *reading) scaledObject(o object) error {
	var spec struct {
		Target   reference `yaml:"scaleTargetRef"`
		Idle     *count    `yaml:"idleReplicaCount"`
		Least    *count    `yaml:"minReplicaCount"`
		Most     *count    `yaml:"maxReplicaCount"`
		Triggers []struct {
			Type       string `yaml:"type"`
			MetricType string `yaml:"metricType"`
		} `yaml:"triggers"`
	}
	if err := o.Spec.Decode(&spec); err != nil {
		return errForm
	}
	on := map[string]bool{}
	for _, trigger := range spec.Triggers {
		if trigger.MetricType == "" || strings.EqualFold(trigger.MetricType, "Utilization") {
			on[trigger.Type] = true
		}
	}
	least := spec.Least.or(kedaLeast)
	r.scalers = append(r.scalers, scaler{
		target: spec.Target.in(o.Metadata.Namespace), least: min(least, spec.Idle.or(least)), most: spec.Most.or(kedaMost), notes: notesOf(on[cpu], on[memory]),
	})
	return nil
}
