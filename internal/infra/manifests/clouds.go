package manifests

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"strconv"
	"strings"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/plan"
)

// Cluster is what a team states of the cluster that a set of manifests is
// deployed to.
type Cluster struct {
	// Region is the cluster's, by the name of its cloud, which tells the cloud
	// too: eu-central-1 is AWS's, europe-west3 Google's and westeurope Azure's.
	Region string
	// ByRequests says that the cloud bills the pods by what they request, as
	// on EKS Fargate and on GKE Autopilot, and no nodes.
	ByRequests bool
	// Classes are the disk types of the storage classes whose manifests are
	// not among the set's, as gp3, pd-ssd or Premium_LRS. That of "default" is
	// the type for a claim that names no class.
	Classes map[string]string
}

// cloud is how one provider makes and bills what manifests ask for.
type cloud struct {
	name, provider string
	// disk is the type of Terraform's that makes a disk.
	disk string
	// drivers make its disks, and named says which type a class of a
	// provisioner that states none gives.
	drivers map[string]string
	// known are the disk types of the classes the provider makes in each
	// cluster, and usual is the one of a claim that names no class.
	known map[string]string
	usual string
	// assumed is what a class of known takes for granted.
	assumed string
	// attributes are those of a disk of the kind and the size in GiB, with
	// the parameters of its class.
	attributes func(kind string, size int64, parameters map[string]string) (diskMade, string)
	// shared says why a claim of several nodes that names no class has no
	// price, empty where it gets the disk of usual.
	shared string
	// balancer is what a Service gets, and whether the cloud bills the pods by
	// their requests.
	balancer func(s service, byRequests bool) balancerMade
	// routes are the classes of the Ingresses and the Gateways that get a load
	// balancer of the cloud's. A class that ends in * stands for each that
	// starts so, and the empty one for an Ingress that names none.
	routes []string
	// controllers are the ones that make such a load balancer for the classes
	// that name them, and reads are the starts of the annotations that only
	// they read.
	controllers, reads []string
	// pods are the ones it bills by their requests, by the type of the mapping
	// that prices them, and size is what it bills for one.
	pods string
	size func(focusfile.WorkloadName, podSpec, workload) (podMade, string)
}

type diskMade struct {
	// kind replaces the type of the cloud's disk where it is not empty.
	kind    string
	values  map[string]any
	assumed []string
}

type balancerMade struct {
	kind           string
	values         map[string]any
	count          int
	untold         string
	assumed        []string
	unread, noting []plan.Part
}

type podMade struct {
	// millis and mib are what one pod is billed for: thousandths of a vCPU,
	// and MiB.
	millis, mib int64
	// disk is the ephemeral storage it is billed for, in MiB, and 0 where the
	// cloud bills none.
	disk    int64
	unread  []plan.Part
	assumed []string
}

var (
	awsRegion    = regexp.MustCompile(`^[a-z]{2,4}(-[a-z]+)+-[0-9]$`)
	googleRegion = regexp.MustCompile(`^[a-z]+-[a-z]+[0-9]{1,2}$`)
	azureRegion  = regexp.MustCompile(`^[a-z]+[0-9]?$`)
)

// Check says what is wrong with the statement, nil where nothing is.
func (c Cluster) Check() error {
	_, err := c.cloud()
	return err
}

func (c Cluster) cloud() (cloud, error) {
	switch {
	case awsRegion.MatchString(c.Region):
		return aws, nil
	case googleRegion.MatchString(c.Region):
		return google, nil
	case azureRegion.MatchString(c.Region):
		if c.ByRequests {
			return cloud{}, errors.New("pods are billed by their requests on EKS Fargate and on GKE Autopilot, and the cluster's region is one of Azure's")
		}
		return azure, nil
	}
	return cloud{}, errors.New("the cluster's region is none of AWS, Google Cloud or Azure: want one such as eu-central-1, europe-west3 or westeurope")
}

var aws = cloud{
	name: "AWS", provider: "hashicorp/aws", disk: "aws_ebs_volume",
	// The driver of today and the one that EKS's own mode has make a gp3 where
	// the class states no type. The one in Kubernetes itself made a gp2.
	drivers: map[string]string{"ebs.csi.aws.com": "gp3", "ebs.csi.eks.amazonaws.com": "gp3", "kubernetes.io/aws-ebs": "gp2"},
	known:   map[string]string{"gp2": "gp2", "gp3": "gp3", "io1": "io1", "io2": "io2", "st1": "st1", "sc1": "sc1"},
	assumed: "the storage class %s is read as the EBS type of its name, because its StorageClass is not in the manifests",
	attributes: func(kind string, size int64, parameters map[string]string) (diskMade, string) {
		made := diskMade{values: map[string]any{"type": strings.ToLower(kind), "size": size}}
		if parameters["configurationtype"] != "" {
			return made, "its storage class asks for a volume in several zones, which is not priced yet"
		}
		if per := parameters["iopspergb"]; per != "" {
			each, err := strconv.ParseInt(per, 10, 32)
			if err != nil || each < 0 {
				return made, "its storage class states iopsPerGB in a form this release does not read"
			}
			made.values["iops"] = each * size
			made.assumed = append(made.assumed, "its IOPS are the class's iopsPerGB for each GiB, within what AWS gives the type")
		}
		untold := whole(made.values, parameters, map[string]string{"iops": "iops", "throughput": "throughput"})
		if limit, limited := ebsIOPS[strings.ToLower(kind)]; limited {
			if iops, stated := made.values["iops"].(int64); stated {
				made.values["iops"] = max(limit.least, min(iops, limit.each*size, limit.most))
			}
		}
		return made, untold
	},
	balancer:    ofAWS,
	routes:      []string{"alb"},
	controllers: []string{"ingress.k8s.aws/alb", "eks.amazonaws.com/alb", "gateway.k8s.aws/alb", "gateway.k8s.aws/nlb"},
	reads:       []string{"alb.ingress.kubernetes.io/"},
	pods:        "kubernetes_fargate_pod",
	size:        onFargate,
}

// ebsIOPS are the least and the most IOPS of a volume by its type, and the most
// for each GiB of it, as AWS's pages on its volume types state them. The driver
// asks for no more, whatever the class states.
var ebsIOPS = map[string]struct{ least, each, most int64 }{
	"gp3": {3000, 500, 80_000}, "io1": {100, 50, 64_000}, "io2": {100, 1000, 256_000},
}

var google = cloud{
	name: "Google Cloud", provider: "hashicorp/google", disk: "google_compute_disk",
	drivers: map[string]string{"pd.csi.storage.gke.io": "pd-standard", "kubernetes.io/gce-pd": "pd-standard"},
	known:   map[string]string{"standard": "pd-standard", "standard-rwo": "pd-balanced", "premium-rwo": "pd-ssd"},
	usual:   "standard-rwo",
	shared:  "several nodes write to it and it names no storage class, and GKE gives such a claim shared files, which are not priced yet",
	assumed: "the storage class %s is read as the one that GKE makes",
	attributes: func(kind string, size int64, parameters map[string]string) (diskMade, string) {
		made := diskMade{values: map[string]any{"type": strings.ToLower(kind), "size": size}}
		switch {
		case parameters["storage-pools"] != "":
			return made, "its storage class takes the disk out of a storage pool, which is billed instead"
		case parameters["replication-type"] == "regional-pd", strings.EqualFold(kind, "hyperdisk-balanced-high-availability"):
			made.kind = "google_compute_region_disk"
		}
		if text, stated := parameters["provisioned-throughput-on-create"]; stated {
			parameters = maps.Clone(parameters)
			parameters["provisioned-throughput-on-create"] = strings.TrimSuffix(text, "Mi")
		}
		return made, whole(made.values, parameters, map[string]string{
			"provisioned-iops-on-create": "provisioned_iops", "provisioned-throughput-on-create": "provisioned_throughput",
		})
	},
	balancer: ofGoogle,
	routes:   []string{"", "gce", "gce-internal", "gke-*"},
	pods:     "kubernetes_autopilot_pod",
	size:     onAutopilot,
}

var azure = cloud{
	name: "Azure", provider: "hashicorp/azurerm", disk: "azurerm_managed_disk",
	drivers: map[string]string{"disk.csi.azure.com": "StandardSSD_LRS", "kubernetes.io/azure-disk": "StandardSSD_LRS"},
	known: map[string]string{
		"default": "StandardSSD_LRS", "managed": "StandardSSD_LRS", "managed-csi": "StandardSSD_LRS",
		"managed-premium": "Premium_LRS", "managed-csi-premium": "Premium_LRS", "managed-csi-premium-v2": "PremiumV2_LRS",
	},
	usual:   "managed-csi",
	assumed: "the storage class %s is read as the one that AKS makes in a cluster of one zone. In a cluster across zones its disks are zone-redundant and cost more",
	attributes: func(kind string, size int64, parameters map[string]string) (diskMade, string) {
		made := diskMade{values: map[string]any{"storage_account_type": kind, "disk_size_gb": size}}
		if parameters["enablebursting"] == "true" {
			made.values["on_demand_bursting_enabled"] = true
		}
		return made, whole(made.values, parameters, map[string]string{
			"diskiopsreadwrite": "disk_iops_read_write", "diskmbpsreadwrite": "disk_mbps_read_write", "maxshares": "max_shares",
		})
	},
	balancer:    ofAzure,
	routes:      []string{"azure-application-gateway", "azure/application-gateway", "azure-alb-external"},
	controllers: []string{"azure/application-gateway", "alb.networking.azure.io/alb-controller"},
	reads:       []string{"appgw.ingress.kubernetes.io/", "alb.networking.azure.io/"},
}

// typeOf are the parameters that name the type of a disk, by the clouds'
// drivers.
var typeOf = []string{"type", "skuname", "storageaccounttype"}

// whole reads parameters that are whole numbers into attributes, and answers
// why it cannot.
func whole(values map[string]any, parameters, as map[string]string) string {
	for from, to := range as {
		text, stated := parameters[from]
		if !stated {
			continue
		}
		number, err := strconv.ParseInt(text, 10, 32)
		if err != nil || number < 0 {
			return "its storage class states " + from + " in a form this release does not read"
		}
		values[to] = number
	}
	return ""
}

// diskOf answers the type of the disk that a claim gets and the parameters of
// its class, with what is taken for granted, or why it is not told.
func (s *Set) diskOf(c Cluster, in cloud, claim volumeClaim) (kind string, parameters map[string]string, assumed, untold string) {
	name := s.billed.classOf(claim)
	if class, here := s.billed.classes[name]; here && name != "" {
		usual, disks := in.drivers[class.provisioner]
		if !disks {
			return "", nil, "", "its storage class is of a driver that makes no disk of " + in.name + "'s, and is not priced yet"
		}
		for _, parameter := range typeOf {
			kind = cmp.Or(kind, class.parameters[parameter])
		}
		return cmp.Or(kind, usual), class.parameters, "", ""
	}
	if !claim.stated {
		if kind := c.Classes["default"]; kind != "" {
			return kind, nil, "", ""
		}
		if claim.shared && in.shared != "" {
			return "", nil, "", in.shared
		}
		name = in.usual
		if name == "" {
			return "", nil, "", "it names no storage class, and the manifests do not tell which one is the cluster's default"
		}
	} else if kind := c.Classes[name]; kind != "" {
		return kind, nil, "", ""
	}
	if kind := in.known[name]; kind != "" {
		return kind, nil, fmt.Sprintf(in.assumed, name), ""
	}
	if !(focusfile.WorkloadName{Kind: "StorageClass", Name: name}).IsObject() {
		return "", nil, "", "its storage class has a name no cluster takes"
	}
	return "", nil, "", "the manifests do not hold the storage class " + name + ", which says what disk it is"
}

func ofAWS(s service, byRequests bool) balancerMade {
	const annotation = "service.beta.kubernetes.io/aws-load-balancer-"
	private := s.annotations[annotation+"internal"]
	inside := private != "" && private != "false"
	kind := s.annotations[annotation+"type"]
	// No other load balancer reaches a pod on Fargate.
	forced := byRequests && kind == ""
	switch {
	case s.class == "service.k8s.aws/nlb", s.class == "eks.amazonaws.com/nlb", s.class == "" && (kind == "external" || kind == "nlb-ip" || forced):
		// AWS's own controller makes one inside the network, unless it is told
		// otherwise.
		scheme, stated := s.annotations[annotation+"scheme"]
		if stated || private == "" {
			inside = scheme != "internet-facing"
		}
		made := balancerMade{kind: "aws_lb", count: 1, values: map[string]any{"load_balancer_type": "network", "internal": inside}}
		if forced && s.class == "" {
			made.assumed = []string{"a Service that names no controller gets a Network Load Balancer from the AWS Load Balancer Controller, as a Classic one reaches no pod on Fargate"}
		}
		return made
	case s.class != "":
		return balancerMade{count: 1, untold: "its load balancer class is not one of AWS's"}
	case kind == "nlb":
		return balancerMade{kind: "aws_lb", count: 1, values: map[string]any{"load_balancer_type": "network", "internal": inside}}
	}
	return balancerMade{kind: "aws_elb", count: 1, values: map[string]any{"internal": inside}, assumed: []string{
		"a Service that names no controller gets a Classic Load Balancer from the one Kubernetes has for AWS. The AWS Load Balancer Controller would make a Network Load Balancer",
	}}
}

func ofGoogle(s service, _ bool) balancerMade {
	const class = "networking.gke.io/l4-regional-"
	made := balancerMade{kind: "google_compute_forwarding_rule", count: 1, values: map[string]any{"load_balancing_scheme": "EXTERNAL"}}
	inside := strings.EqualFold(cmp.Or(s.annotations["networking.gke.io/load-balancer-type"], s.annotations["cloud.google.com/load-balancer-type"]), "internal")
	switch s.class {
	case class + "internal":
		inside = true
	case class + "external", class + "external-legacy":
		inside = false
	case "":
	default:
		return balancerMade{count: 1, untold: "its load balancer class is not one of GKE's"}
	}
	if inside {
		made.values["load_balancing_scheme"] = "INTERNAL"
	}
	if s.families == "RequireDualStack" {
		made.count = 2 // one for IPv4 and one for IPv6
	}
	return made
}

func ofAzure(s service, _ bool) balancerMade {
	const annotation = "service.beta.kubernetes.io/azure-"
	made := balancerMade{kind: "azurerm_public_ip", count: 1, values: map[string]any{"sku": "Standard", "allocation_method": "Static", "ddos_protection_mode": "VirtualNetworkInherited"}, unread: []plan.Part{{
		Name: "load balancer rules", Reason: "The Services of a cluster share its load balancer. Azure bills that by its rules and its data, and the manifests do not tell how many rules it has.",
	}}}
	switch {
	case s.class != "":
		return balancerMade{count: 1, untold: "its load balancer class is not one of Azure's"}
	case s.annotations[annotation+"load-balancer-internal"] == "true":
		return balancerMade{count: 1, untold: "it adds rules to the cluster's internal load balancer, and the manifests do not tell how many rules that has"}
	case s.annotations[annotation+"pip-name"] != "", s.annotations[annotation+"load-balancer-ipv4"] != "", s.annotations[annotation+"load-balancer-ipv6"] != "", s.address != "":
		return balancerMade{count: 1, untold: "its public address is made elsewhere, and the manifests do not tell how many rules the cluster's load balancer has"}
	}
	return made
}
