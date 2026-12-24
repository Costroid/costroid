package manifests

import (
	"cmp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/focusfile"
)

// billed is what the objects of a set make that a cloud bills whatever the
// nodes do: volumes, load balancers, and pods where the cloud bills those.
type billed struct {
	claims   []volumeClaim
	services map[focusfile.WorkloadName]service
	// routes are the Ingresses and the Gateways, each with its class.
	routes map[focusfile.WorkloadName]string
	// classes are the storage classes by name, and usual is the name of the
	// one that is the cluster's default.
	classes map[string]storageClass
	usual   string
	pods    map[focusfile.WorkloadName]podSpec
}

// volumeClaim is one that the cluster makes a volume for.
type volumeClaim struct {
	// of is the claim, or the StatefulSet that makes one for each of its pods
	// from the template of the name.
	of       focusfile.WorkloadName
	template string
	bytes    int64
	// class is the storage class, which stated says the claim names.
	class  string
	stated bool
}

// storageClass is how the cluster makes the volumes of a claim that names it.
type storageClass struct {
	provisioner string
	// parameters are by their names in lower case.
	parameters map[string]string
}

// service is one of type LoadBalancer.
type service struct {
	class       string
	families    string
	annotations map[string]string
}

// claimSpec is what a claim states of its volume.
type claimSpec struct {
	Class     *string   `yaml:"storageClassName"`
	Volume    string    `yaml:"volumeName"`
	Resources resources `yaml:"resources"`
}

// defaultClass marks the storage class of the claims that name none.
const defaultClass = "storageclass.kubernetes.io/is-default-class"

// bills takes what one object makes that is billed by itself.
func (b *billed) bills(o object) error {
	of := o.named()
	switch group := o.group(); {
	case group == "" && o.Kind == "PersistentVolumeClaim":
		var spec claimSpec
		if o.Spec.Decode(&spec) != nil {
			return errForm
		}
		return b.claim(volumeClaim{of: of}, spec)
	case o.Kind == "StatefulSet" && group == "apps":
		var spec struct {
			Claims []struct {
				Metadata struct {
					Name string `yaml:"name"`
				} `yaml:"metadata"`
				Spec claimSpec `yaml:"spec"`
			} `yaml:"volumeClaimTemplates"`
		}
		if o.Spec.Decode(&spec) != nil {
			return errForm
		}
		for _, each := range spec.Claims {
			name := cmp.Or(each.Metadata.Name, "claim")
			if !(focusfile.WorkloadName{Kind: "PersistentVolumeClaim", Name: name}).IsObject() {
				return errForm
			}
			if err := b.claim(volumeClaim{of: of, template: name}, each.Spec); err != nil {
				return err
			}
		}
	case group == "storage.k8s.io" && o.Kind == "StorageClass":
		class := storageClass{provisioner: o.Provisioner.Value, parameters: map[string]string{}}
		var parameters map[string]quantity
		if o.Parameters.Decode(&parameters) != nil {
			return errForm
		}
		for name, value := range parameters {
			class.parameters[strings.ToLower(name)] = string(value)
		}
		b.classes[of.Name] = class
		if o.Metadata.Annotations[defaultClass] == "true" {
			b.usual = of.Name
		}
	case group == "networking.k8s.io" && o.Kind == "Ingress", group == "gateway.networking.k8s.io" && o.Kind == "Gateway":
		var spec struct {
			Ingress string `yaml:"ingressClassName"`
			Gateway string `yaml:"gatewayClassName"`
		}
		if o.Spec.Decode(&spec) != nil {
			return errForm
		}
		b.routes[of] = cmp.Or(spec.Ingress, spec.Gateway, o.Metadata.Annotations["kubernetes.io/ingress.class"])
	case group == "" && o.Kind == "Service":
		var spec struct {
			Type     string `yaml:"type"`
			Class    string `yaml:"loadBalancerClass"`
			Families string `yaml:"ipFamilyPolicy"`
		}
		if o.Spec.Decode(&spec) != nil {
			return errForm
		}
		if spec.Type == "LoadBalancer" {
			b.services[of] = service{class: spec.Class, families: spec.Families, annotations: o.Metadata.Annotations}
		}
	}
	return nil
}

// claim keeps a claim that a volume is made for. One that names a volume, or
// the empty class, takes a volume that something else made.
func (b *billed) claim(c volumeClaim, spec claimSpec) error {
	if spec.Volume != "" || spec.Class != nil && *spec.Class == "" {
		return nil
	}
	bytes, err := spec.Resources.Requests["storage"].whole(1)
	if err != nil {
		return err
	}
	c.bytes, c.stated = bytes, spec.Class != nil
	if c.stated {
		c.class = *spec.Class
	}
	// Of an object that stands twice, a cluster keeps the last.
	b.claims = append(slices.DeleteFunc(b.claims, func(other volumeClaim) bool { return other.of == c.of && other.template == c.template }), c)
	return nil
}

// selects says whether the pod asks for a node by one of the labels, in a
// selector or in an affinity.
func (p podSpec) selects(labels ...string) bool {
	return slices.ContainsFunc(labels, func(label string) bool {
		_, selected := p.NodeSelector[label]
		return selected || holdsLabel(&p.Affinity, label)
	})
}

// holdsLabel says whether a text of the node is the label.
func holdsLabel(node *yaml.Node, label string) bool {
	return node.Value == label || slices.ContainsFunc(node.Content, func(inner *yaml.Node) bool { return holdsLabel(inner, label) })
}
