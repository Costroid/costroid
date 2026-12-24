package manifests

import (
	"cmp"
	"maps"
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
	routes   map[focusfile.WorkloadName]route
	// controllers are those of the Ingress classes and the Gateway classes, by
	// the kind and the name of the class, and usualRoute is the name of the
	// Ingress class that is the cluster's default.
	controllers map[string]string
	usualRoute  string
	// classes are the storage classes by name, and usual is the name of the
	// one that is the cluster's default.
	classes map[string]storageClass
	usual   string
	pods    map[focusfile.WorkloadName]podSpec
}

// volumeClaim is one that the cluster makes a volume for.
type volumeClaim struct {
	// of is the claim, or the workload that makes one for each of its pods from
	// the template of the name.
	of       focusfile.WorkloadName
	template string
	// podOwn says that the claim goes with its pod, as that of an ephemeral
	// volume does, and none other's.
	podOwn bool
	// filled says that something else made the volume, so that the claim buys
	// none.
	filled bool
	// kept says that nothing takes the claim away once its manifest is gone.
	kept bool
	// shared says that several nodes write to the volume.
	shared bool
	bytes  int64
	// class is the storage class, which stated says the claim names.
	class  string
	stated bool
}

// storageClass is how the cluster makes the volumes of a claim that names it.
type storageClass struct {
	provisioner string
	// parameters are by their names in lower case.
	parameters map[string]string
	// retains says that a disk stays when its claim is deleted.
	retains bool
}

// route is an Ingress or a Gateway.
type route struct {
	kind, class string
	annotations map[string]string
}

// service is one of type LoadBalancer.
type service struct {
	class       string
	families    string
	address     string
	kept        bool
	annotations map[string]string
}

// claimSpec is what a claim states of its volume.
type claimSpec struct {
	Class     *string   `yaml:"storageClassName"`
	Volume    string    `yaml:"volumeName"`
	Access    []string  `yaml:"accessModes"`
	Resources resources `yaml:"resources"`
}

const (
	// defaultClass marks the storage class of the claims that name none, and
	// defaultRoute the Ingress class of the Ingresses that name none.
	defaultClass = "storageclass.kubernetes.io/is-default-class"
	defaultRoute = "ingressclass.kubernetes.io/is-default-class"
	// olderClass names the storage class of a claim, in place of its spec.
	olderClass = "volume.beta.kubernetes.io/storage-class"
	// Helm and Argo CD leave an object with these where it is when its manifest
	// goes.
	helmPolicy  = "helm.sh/resource-policy"
	argoOptions = "argocd.argoproj.io/sync-options"
)

// kept says whether the object stays in the cluster once its manifest is gone.
func (o object) kept() bool {
	options := strings.Split(o.Metadata.Annotations[argoOptions], ",")
	return o.Metadata.Annotations[helmPolicy] == "keep" ||
		slices.ContainsFunc(options, func(option string) bool { return strings.TrimSpace(option) == "Prune=false" })
}

// bills takes what one object makes that is billed by itself.
func (b *billed) bills(o object) error {
	of := o.named()
	switch group := o.group(); {
	case group == "" && o.Kind == "PersistentVolumeClaim":
		var spec claimSpec
		if o.Spec.Decode(&spec) != nil {
			return errForm
		}
		if class, stated := o.Metadata.Annotations[olderClass]; stated {
			spec.Class = &class
		}
		return b.claim(volumeClaim{of: of, kept: o.kept()}, spec)
	case o.Kind == "StatefulSet" && group == "apps":
		var spec struct {
			Claims []struct {
				Metadata struct {
					Name        string            `yaml:"name"`
					Annotations map[string]string `yaml:"annotations"`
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
			if class, stated := each.Metadata.Annotations[olderClass]; stated {
				each.Spec.Class = &class
			}
			if err := b.claim(volumeClaim{of: of, template: name, kept: o.kept()}, each.Spec); err != nil {
				return err
			}
		}
	case group == "storage.k8s.io" && o.Kind == "StorageClass":
		class := storageClass{provisioner: o.Provisioner.Value, parameters: map[string]string{}, retains: o.Reclaim.Value == "Retain"}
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
		b.routes[of] = route{o.Kind, cmp.Or(spec.Ingress, spec.Gateway, o.Metadata.Annotations["kubernetes.io/ingress.class"]), o.Metadata.Annotations}
	case group == "networking.k8s.io" && o.Kind == "IngressClass", group == "gateway.networking.k8s.io" && o.Kind == "GatewayClass":
		var spec struct {
			Ingress string `yaml:"controller"`
			Gateway string `yaml:"controllerName"`
		}
		if o.Spec.Decode(&spec) != nil {
			return errForm
		}
		b.controllers[o.Kind+" "+of.Name] = cmp.Or(spec.Ingress, spec.Gateway)
		if o.Metadata.Annotations[defaultRoute] == "true" {
			b.usualRoute = of.Name
		}
	case group == "" && o.Kind == "Service":
		var spec struct {
			Type     string `yaml:"type"`
			Class    string `yaml:"loadBalancerClass"`
			Families string `yaml:"ipFamilyPolicy"`
			Address  string `yaml:"loadBalancerIP"`
		}
		if o.Spec.Decode(&spec) != nil {
			return errForm
		}
		if spec.Type == "LoadBalancer" {
			b.services[of] = service{class: spec.Class, families: spec.Families, address: spec.Address, kept: o.kept(), annotations: o.Metadata.Annotations}
		}
	}
	return nil
}

// ephemeral keeps the claims that the volumes of a pod make for it.
func (b *billed) ephemeral(of focusfile.WorkloadName, spec podSpec) error {
	for _, volume := range spec.Volumes {
		if volume.Ephemeral == nil {
			continue
		}
		if !(focusfile.WorkloadName{Kind: "PersistentVolumeClaim", Name: volume.Name}).IsObject() {
			return errForm
		}
		if err := b.claim(volumeClaim{of: of, template: volume.Name, podOwn: true}, volume.Ephemeral.Template.Spec); err != nil {
			return err
		}
	}
	return nil
}

// claim keeps a claim. One that names a volume, or the empty class, takes a
// volume that something else made.
func (b *billed) claim(c volumeClaim, spec claimSpec) error {
	c.filled = spec.Volume != "" || spec.Class != nil && *spec.Class == ""
	c.shared = slices.Contains(spec.Access, "ReadWriteMany")
	bytes, err := spec.Resources.Requests["storage"].whole(1)
	if err != nil {
		return err
	}
	c.bytes, c.stated = bytes, spec.Class != nil
	if c.stated {
		c.class = *spec.Class
	}
	// Of an object that stands twice, a cluster keeps the last.
	b.claims = append(slices.DeleteFunc(b.claims, c.stands), c)
	return nil
}

// classOf is the name of the storage class of a claim, empty where nothing
// tells it.
func (b *billed) classOf(c volumeClaim) string {
	if c.stated {
		return c.class
	}
	return b.usual
}

// balances says whether an Ingress or a Gateway gets a load balancer of the
// cloud's: by the controller of its class, by the name of a class that the
// cloud makes, or by the annotations that only the cloud's controller reads.
func (b *billed) balances(in cloud, r route) bool {
	class := r.class
	if class == "" && r.kind == "Ingress" {
		class = b.usualRoute
	}
	if controller := b.controllers[r.kind+"Class "+class]; controller != "" {
		return slices.Contains(in.controllers, controller)
	}
	return slices.ContainsFunc(in.routes, func(route string) bool {
		start, each := strings.CutSuffix(route, "*")
		return class == route || each && strings.HasPrefix(class, start)
	}) || slices.ContainsFunc(slices.Collect(maps.Keys(r.annotations)), func(name string) bool {
		return slices.ContainsFunc(in.reads, func(start string) bool { return strings.HasPrefix(name, start) })
	})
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
