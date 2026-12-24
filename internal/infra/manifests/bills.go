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
	routes   routes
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
	// by is the resource whose operator makes the claims, and names are those
	// that it gives them. Both are zero for a claim that Kubernetes makes.
	by      focusfile.WorkloadName
	names   claimNames
	resizes resizing
	// dropped says that the claims of the pods go with what they are of, and
	// shrunk that each goes with a pod that is taken away. Kubernetes keeps
	// both unless the manifest says otherwise.
	dropped, shrunk bool
	// ended says that the claims go when the resource turns off the program
	// that they are of.
	ended bool
	// part is what of a resource the claim holds, where its operator refuses a
	// change that takes the part away.
	part string
	// fixed says that the operator gives pods that are there no part that they
	// have not, and together that it takes the changes of all volumes of the
	// pods or none.
	fixed, together bool
	// fills says that the operator makes the volume larger as it fills.
	fills bool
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

// resizing is what an operator does with the claims that are there when its
// resource states another size.
type resizing int

const (
	// onlyGrows makes them larger and refuses to make them smaller.
	onlyGrows resizing = iota
	// notInUse leaves them at their size, and holds them otherwise as onlyGrows
	// does.
	notInUse
	// neverResized leaves them as they are.
	neverResized
	// bySet makes the StatefulSet again, which then keeps the claims as they are
	// or deletes them, by its own policy.
	bySet
	// unstated is that of a claim which the resource leaves to the operator. It
	// takes no statement of it later, and otherwise holds it as onlyGrows does.
	unstated
	// anySize makes them again where they are to be smaller.
	anySize
)

// storageClass is how the cluster makes the volumes of a claim that names it.
type storageClass struct {
	provisioner string
	// parameters are by their names in lower case.
	parameters map[string]string
	// retains says that a disk stays when its claim is deleted, and grows that a
	// claim that is there can ask for more.
	retains, grows bool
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

// serviceSpec is what moves the price in a Service.
type serviceSpec struct {
	Type     string `yaml:"type"`
	Class    string `yaml:"loadBalancerClass"`
	Families string `yaml:"ipFamilyPolicy"`
	Address  string `yaml:"loadBalancerIP"`
}

// made is the Service with the annotations. kept says that the cluster holds it
// once its manifest is gone.
func (s serviceSpec) made(annotations map[string]string, kept bool) service {
	return service{
		class: s.Class, families: s.Families, address: s.Address, annotations: annotations,
		kept: kept || guarded(annotations["service.beta.kubernetes.io/aws-load-balancer-attributes"]),
	}
}

// unnamedClaim is what a claim template is called that has no name.
const unnamedClaim = "claim"

const (
	// defaultClass marks the storage class of the claims that name none.
	defaultClass = "storageclass.kubernetes.io/is-default-class"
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
			Keeps setClaims `yaml:"persistentVolumeClaimRetentionPolicy"`
		}
		if o.Spec.Decode(&spec) != nil {
			return errForm
		}
		for _, each := range spec.Claims {
			name := cmp.Or(each.Metadata.Name, unnamedClaim)
			if !(focusfile.WorkloadName{Kind: "PersistentVolumeClaim", Name: name}).IsObject() {
				return errForm
			}
			if class, stated := each.Metadata.Annotations[olderClass]; stated {
				each.Spec.Class = &class
			}
			if err := b.claim(volumeClaim{of: of, template: name, kept: o.kept(), dropped: spec.Keeps.Deleted == "Delete", shrunk: spec.Keeps.Scaled == "Delete"}, each.Spec); err != nil {
				return err
			}
		}
	case group == "storage.k8s.io" && o.Kind == "StorageClass":
		class := storageClass{provisioner: o.Provisioner.Value, parameters: map[string]string{}, retains: o.Reclaim.Value == "Retain", grows: o.Expansion.Value == "true"}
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
	case group == "" && o.Kind == "Service":
		var spec serviceSpec
		if o.Spec.Decode(&spec) != nil {
			return errForm
		}
		if spec.Type == "LoadBalancer" {
			b.services[of] = spec.made(o.Metadata.Annotations, o.kept())
		}
	default:
		return b.routes.takes(o)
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
