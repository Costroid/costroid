package manifests

import (
	"cmp"
	"fmt"
	"slices"

	"go.yaml.in/yaml/v3"
)

// alertingMemory is the memory that the operator asks for Alertmanager and for
// ThanosRuler where their requests state none.
const alertingMemory = "200Mi"

// monitoring is how the Prometheus operator names what it makes of a kind.
type monitoring struct {
	// container is the one that the size is of, and set stands before the name
	// of the resource.
	container, set string
	// volume stands after that where the volume has no name of its own.
	volume string
	// memory is what the requests ask for where they state none.
	memory quantity
}

// reads reads a Prometheus, an Alertmanager or a ThanosRuler, and a Prometheus
// in agent mode. Each shard of a Prometheus is a StatefulSet. The operator lets
// go of a resource that is paused, and one with an agent on each node has no
// count.
func (m monitoring) reads(o object, _ []object) (operated, error) {
	spec, err := decoded[struct {
		Replicas *count `yaml:"replicas"`
		Shards   *count `yaml:"shards"`
		Mode     string `yaml:"mode"`
		Paused   bool   `yaml:"paused"`
		Storage  struct {
			Empty     *yaml.Node       `yaml:"emptyDir"`
			Ephemeral *ephemeralVolume `yaml:"ephemeral"`
			Template  *claimTemplate   `yaml:"volumeClaimTemplate"`
		} `yaml:"storage"`
		Keeps  setClaims `yaml:"persistentVolumeClaimRetentionPolicy"`
		Thanos *struct {
			Resources resources `yaml:"resources"`
		} `yaml:"thanos"`
	}](o)
	if err != nil {
		return operated{}, err
	}
	shards := max(spec.Shards.or(1), 1)
	if spec.Paused || spec.Mode == "DaemonSet" || shards > MaxBilled {
		return operated{}, errNotCounted
	}
	pod, err := decoded[podSpec](o)
	if err != nil {
		return operated{}, err
	}
	main := pod.Resources
	if _, stated := main.Requests[memory]; !stated && m.memory != "" {
		main.Requests = overlaid(map[string]quantity{memory: m.memory}, main.Requests)
	}
	// The size of the container that reloads the configuration is a flag of the
	// operator, so it counts only where the resource states one.
	pod.Resources, pod.Containers = resources{}, slices.DeleteFunc(pod.Containers, func(c container) bool { return c.Name == "config-reloader" && !c.Resources.stated() })
	pod = pod.alike(m.container, main.under)
	if spec.Thanos != nil {
		pod = pod.alike("thanos-sidecar", spec.Thanos.Resources.under)
	}
	set := m.set + o.Metadata.Name
	volume, disk := set+m.volume, spec.Storage
	var made operated
	for shard := range shards {
		pods := podsMade{name: o.Metadata.Name, count: spec.Replicas.or(1), spec: pod}
		of := set
		if shard > 0 {
			of = fmt.Sprintf("%s-shard-%d", set, shard)
			pods.name = of
		}
		switch {
		case disk.Empty != nil:
		case disk.Ephemeral != nil:
			pods.claims = []claimMade{{names: claimNames{before: of + "-", after: "-" + volume}, spec: disk.Ephemeral.Template.Spec, podOwn: true}}
		case disk.Template != nil:
			claim := spec.Keeps.claim(cmp.Or(disk.Template.Metadata.Name, volume), of, disk.Template.Spec)
			claim.resizes = neverResized
			pods.claims = []claimMade{claim}
		}
		made.pods = append(made.pods, pods)
	}
	return made, nil
}
