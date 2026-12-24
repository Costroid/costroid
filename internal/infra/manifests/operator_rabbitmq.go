package manifests

import (
	"cmp"

	"go.yaml.in/yaml/v3"
)

// rabbitVolume is the claim that the operator refuses to take away.
const rabbitVolume = "persistence"

// rabbit reads a RabbitmqCluster: a StatefulSet and a Service, both of which
// the resource can override in part. The operator deletes the claims with the
// cluster, and keeps them where all nodes go. It refuses to take some of the
// nodes away. The size that it gives a claim that is there is that of
// persistence, whatever an override says.
func rabbit(o object, _ []object) (operated, error) {
	spec, err := decoded[struct {
		Replicas    *count       `yaml:"replicas"`
		Resources   *resources   `yaml:"resources"`
		Affinity    yaml.Node    `yaml:"affinity"`
		Tolerations []toleration `yaml:"tolerations"`
		Persistence struct {
			Class   *string  `yaml:"storageClassName"`
			Storage quantity `yaml:"storage"`
		} `yaml:"persistence"`
		Service struct {
			Type        string            `yaml:"type"`
			Families    string            `yaml:"ipFamilyPolicy"`
			Annotations map[string]string `yaml:"annotations"`
		} `yaml:"service"`
		Override struct {
			Service serviceTemplate `yaml:"service"`
			Set     struct {
				Spec struct {
					Replicas *count          `yaml:"replicas"`
					Template podTemplate     `yaml:"template"`
					Claims   []claimTemplate `yaml:"volumeClaimTemplates"`
					Keeps    *setClaims      `yaml:"persistentVolumeClaimRetentionPolicy"`
				} `yaml:"spec"`
			} `yaml:"statefulSet"`
		} `yaml:"override"`
	}](o)
	if err != nil {
		return operated{}, err
	}
	over, name := spec.Override.Set.Spec, o.Metadata.Name
	main := spec.Resources
	if main == nil {
		main = &resources{Requests: map[string]quantity{cpu: "1", memory: "2Gi"}, Limits: map[string]quantity{cpu: "2", memory: "2Gi"}}
	}
	pod := over.Template.pod().alike("rabbitmq", main.under)
	if pod.Affinity.IsZero() {
		pod.Affinity = spec.Affinity
	}
	if len(pod.Tolerations) == 0 {
		pod.Tolerations = spec.Tolerations
	}
	pods := podsMade{name: name, count: over.Replicas.or(spec.Replicas.or(1)), spec: pod}
	size := cmp.Or(spec.Persistence.Storage, "10Gi")
	bytes, err := size.whole(1)
	if err != nil {
		return operated{}, err
	}
	if bytes > 0 {
		one := claimTemplate{Spec: claimSpec{Class: spec.Persistence.Class, Resources: resources{Requests: map[string]quantity{"storage": size}}}}
		one.Metadata.Name = rabbitVolume
		templates, keeps := []claimTemplate{one}, setClaims{Deleted: "Delete"}
		if len(over.Claims) > 0 {
			templates = over.Claims
		}
		if over.Keeps != nil {
			keeps = *over.Keeps
		}
		for _, each := range templates {
			claim := keeps.claim(each.Metadata.Name, name+"-server", each.Spec)
			if each.Metadata.Name == rabbitVolume {
				claim.part, claim.fixed = rabbitVolume, true
			}
			if of, err := each.Spec.Resources.Requests["storage"].whole(1); err != nil || each.Metadata.Name != rabbitVolume || of != bytes {
				claim.resizes = neverResized
			}
			pods.claims = append(pods.claims, claim)
		}
	}
	front := spec.Override.Service
	front.Metadata.Annotations = overlaid(spec.Service.Annotations, front.Metadata.Annotations)
	front.Spec.Type = cmp.Or(front.Spec.Type, spec.Service.Type)
	front.Spec.Families = cmp.Or(front.Spec.Families, spec.Service.Families)
	return operated{neverFewer: true, pods: []podsMade{pods}, services: balancers(map[string]serviceTemplate{name: front})}, nil
}
