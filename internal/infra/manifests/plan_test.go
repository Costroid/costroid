package manifests

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/plan"
)

// billedOf is what one side of a change makes that the cloud bills by itself.
func billedOf(t *testing.T, c Cluster, before, after string) []plan.Made {
	t.Helper()
	billed, err := Billed(c, read(t, before), read(t, after))
	if err != nil {
		t.Fatal(err)
	}
	return billed.After
}

// said is what a thing is, or why it is not told, in one line.
func said(all []plan.Made) string {
	var lines []string
	for _, one := range all {
		line := one.Address + ": " + one.Untold
		if one.Type != "" {
			line = one.Address + ": " + one.Type
			for _, name := range []string{"type", "storage_account_type", "size", "disk_size_gb", "iops", "throughput", "provisioned_iops", "load_balancer_type", "internal", "load_balancing_scheme", "vcpu_millis", "memory_mib", "storage_mib", "pods"} {
				if value, stated := one.Values[name]; stated {
					line += fmt.Sprintf(" %s=%v", name, value)
				}
			}
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

const (
	inFrankfurt = "eu-central-1"
	inGoogles   = "europe-west3"
	inAzures    = "westeurope"
)

// TestAClaimGetsTheDiskOfItsClass reads the class from the manifests, from what
// the team states, and from what each cloud makes in a cluster of its own.
func TestAClaimGetsTheDiskOfItsClass(t *testing.T) {
	claim := func(spec string) string {
		return "apiVersion: v1\nkind: PersistentVolumeClaim\nmetadata: {name: a}\nspec: {" + spec + "resources: {requests: {storage: 10Gi}}}\n"
	}
	class := func(provisioner, parameters, annotations string) string {
		return "---\napiVersion: storage.k8s.io/v1\nkind: StorageClass\nmetadata: {name: own, annotations: {" + annotations + "}}\nprovisioner: " + provisioner + "\nparameters: {" + parameters + "}\n"
	}
	const usual = `storageclass.kubernetes.io/is-default-class: "true"`
	for name, c := range map[string]struct {
		region, text string
		classes      map[string]string
		want         string
	}{
		"the class's type and its IOPS":    {inFrankfurt, claim("storageClassName: own, ") + class("ebs.csi.aws.com", `type: gp3, iops: "4000", throughput: "250"`, ""), nil, "aws_ebs_volume type=gp3 size=10 iops=4000 throughput=250"},
		"a class that states no type":      {inFrankfurt, claim("storageClassName: own, ") + class("ebs.csi.aws.com", "", ""), nil, "aws_ebs_volume type=gp3 size=10"},
		"a class of Kubernetes itself":     {inFrankfurt, claim("storageClassName: own, ") + class("kubernetes.io/aws-ebs", "", ""), nil, "aws_ebs_volume type=gp2 size=10"},
		"the default class":                {inFrankfurt, claim("") + class("ebs.csi.aws.com", "type: io2, iopsPerGB: \"50\"", usual), nil, "aws_ebs_volume type=io2 size=10 iops=500"},
		"no default class":                 {inFrankfurt, claim(""), nil, "it names no storage class, and the manifests do not tell which one is the cluster's default"},
		"a default the team states":        {inFrankfurt, claim(""), map[string]string{"default": "gp3"}, "aws_ebs_volume type=gp3 size=10"},
		"a class the team states":          {inFrankfurt, claim("storageClassName: fast, "), map[string]string{"fast": "io2"}, "aws_ebs_volume type=io2 size=10"},
		"a class nobody states":            {inFrankfurt, claim("storageClassName: fast, "), nil, "the manifests do not hold the storage class fast, which says what disk it is"},
		"a class of a file system":         {inFrankfurt, claim("storageClassName: own, ") + class("efs.csi.aws.com", "", ""), nil, "its storage class is of a driver that makes no disk of AWS's, and is not priced yet"},
		"GKE's own class":                  {inGoogles, claim("storageClassName: premium-rwo, "), nil, "google_compute_disk type=pd-ssd size=10"},
		"GKE's default":                    {inGoogles, claim(""), nil, "google_compute_disk type=pd-balanced size=10"},
		"a disk in two zones":              {inGoogles, claim("storageClassName: own, ") + class("pd.csi.storage.gke.io", "type: pd-ssd, replication-type: regional-pd", ""), nil, "google_compute_region_disk type=pd-ssd size=10"},
		"AKS's default":                    {inAzures, claim(""), nil, "azurerm_managed_disk storage_account_type=StandardSSD_LRS disk_size_gb=10"},
		"a class of AKS by its older name": {inAzures, claim("storageClassName: own, ") + class("disk.csi.azure.com", "skuName: Premium_ZRS", ""), nil, "azurerm_managed_disk storage_account_type=Premium_ZRS disk_size_gb=10"},
	} {
		if got := said(billedOf(t, Cluster{Region: c.region, Classes: c.classes}, "", c.text)); got != "PersistentVolumeClaim a: "+c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
	// A claim of a volume that something else made buys none.
	for _, spec := range []string{`storageClassName: "", `, "volumeName: old, "} {
		if got := said(billedOf(t, Cluster{Region: inFrankfurt}, "", claim(spec))); got != "" {
			t.Errorf("a claim with %s makes %s", spec, got)
		}
	}
}

func TestAServiceGetsTheLoadBalancerItsCloudMakes(t *testing.T) {
	service := func(spec, annotations string) string {
		return "apiVersion: v1\nkind: Service\nmetadata: {name: web, namespace: shop, annotations: {" + annotations + "}}\nspec: {type: LoadBalancer" + spec + "}\n"
	}
	const aws, azure = "service.beta.kubernetes.io/aws-load-balancer-", "service.beta.kubernetes.io/azure-load-balancer-"
	for name, c := range map[string]struct{ region, text, want string }{
		"AWS":                          {inFrankfurt, service("", ""), ": aws_elb internal=false"},
		"AWS, a network one":           {inFrankfurt, service("", aws+"type: nlb"), ": aws_lb load_balancer_type=network internal=false"},
		"AWS's controller":             {inFrankfurt, service("", aws+"type: external"), ": aws_lb load_balancer_type=network internal=true"},
		"AWS's controller, open":       {inFrankfurt, service(", loadBalancerClass: service.k8s.aws/nlb", aws+"scheme: internet-facing"), ": aws_lb load_balancer_type=network internal=false"},
		"another controller":           {inFrankfurt, service(", loadBalancerClass: example.com/own", ""), ": its load balancer class is not one of AWS's"},
		"Google Cloud":                 {inGoogles, service("", ""), ": google_compute_forwarding_rule load_balancing_scheme=EXTERNAL"},
		"Google Cloud, inside":         {inGoogles, service("", "networking.gke.io/load-balancer-type: Internal"), ": google_compute_forwarding_rule load_balancing_scheme=INTERNAL"},
		"Google Cloud, both protocols": {inGoogles, service(", ipFamilyPolicy: RequireDualStack", ""), " ipv4: google_compute_forwarding_rule load_balancing_scheme=EXTERNAL\nService shop/web ipv6: google_compute_forwarding_rule load_balancing_scheme=EXTERNAL"},
		"Azure":                        {inAzures, service("", ""), ": azurerm_public_ip"},
		"Azure, inside":                {inAzures, service("", azure+`internal: "true"`), ": it adds rules to the cluster's internal load balancer, and the manifests do not tell how many rules that has"},
	} {
		if got := said(billedOf(t, Cluster{Region: c.region}, "", c.text)); got != "Service shop/web"+c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
	const ingress = "apiVersion: networking.k8s.io/v1\nkind: Ingress\nmetadata: {name: web}\nspec: {ingressClassName: CLASS}\n"
	const gateway = "apiVersion: gateway.networking.k8s.io/v1\nkind: Gateway\nmetadata: {name: web}\nspec: {gatewayClassName: CLASS}\n"
	for name, c := range map[string]struct {
		region, text, class string
		named               bool
	}{
		"an Ingress of AWS's":    {inFrankfurt, ingress, "alb", true},
		"one inside the cluster": {inFrankfurt, ingress, "nginx", false},
		"an Ingress of GKE's":    {inGoogles, ingress, `""`, true},
		"a Gateway of GKE's":     {inGoogles, gateway, "gke-l7-global-external-managed", true},
		"a Gateway of another's": {inGoogles, gateway, "istio", false},
	} {
		if got := said(billedOf(t, Cluster{Region: c.region}, "", strings.Replace(c.text, "CLASS", c.class, 1))); strings.Contains(got, "of its own or shared, which is not priced yet") != c.named {
			t.Errorf("%s: %q, want it named %t", name, got, c.named)
		}
	}
	if got := said(billedOf(t, Cluster{Region: inFrankfurt}, "", strings.Replace(service("", ""), "LoadBalancer", "ClusterIP", 1))); got != "" {
		t.Errorf("a Service inside the cluster makes %s", got)
	}
}

// TestAPodIsBilledForTheSizeItsCloudRoundsUpTo has the sizes of the tables of
// AWS and Google.
func TestAPodIsBilledForTheSizeItsCloudRoundsUpTo(t *testing.T) {
	pod := func(requests, more string) string {
		return "apiVersion: v1\nkind: Pod\nmetadata: {name: a}\nspec: {" + more + "containers: [{resources: {requests: {" + requests + "}}}]}\n"
	}
	for name, c := range map[string]struct{ region, text, want string }{
		"nothing":                    {inFrankfurt, pod("", ""), "vcpu_millis=250 memory_mib=512 pods=1"},
		"the example of AWS":         {inFrankfurt, pod("cpu: 1, memory: 8Gi", ""), "vcpu_millis=2000 memory_mib=9216 pods=1"},
		"less memory than the least": {inFrankfurt, pod("cpu: 1100m, memory: 1Gi", ""), "vcpu_millis=2000 memory_mib=4096 pods=1"},
		"steps of 4 GB":              {inFrankfurt, pod("cpu: 5, memory: 17Gi", ""), "vcpu_millis=8000 memory_mib=20480 pods=1"},
		"the largest":                {inFrankfurt, pod("cpu: 16, memory: 119Gi", ""), "vcpu_millis=16000 memory_mib=122880 pods=1"},
		"more than the largest":      {inFrankfurt, pod("cpu: 17", ""), "it asks for more than the largest pod of Fargate, 16 vCPU and 120 GB with the 256 MB that Fargate adds"},
		"a GPU on Fargate":           {inFrankfurt, pod("nvidia.com/gpu: 1", ""), "it asks for a device, and Fargate has none"},

		"nothing on Autopilot":         {inGoogles, pod("", ""), "vcpu_millis=500 memory_mib=2048 storage_mib=1024 pods=1"},
		"what Autopilot takes":         {inGoogles, pod("cpu: 500m, memory: 2Gi, ephemeral-storage: 3Gi", ""), "vcpu_millis=500 memory_mib=2048 storage_mib=3072 pods=1"},
		"the least of Autopilot":       {inGoogles, pod("cpu: 10m, memory: 10Mi", ""), "vcpu_millis=50 memory_mib=52 storage_mib=1024 pods=1"},
		"too little memory for a vCPU": {inGoogles, pod("cpu: 2, memory: 1Gi", ""), "vcpu_millis=2000 memory_mib=2048 storage_mib=1024 pods=1"},
		"too much memory for a vCPU":   {inGoogles, pod("cpu: 1, memory: 13Gi", ""), "vcpu_millis=2000 memory_mib=13312 storage_mib=1024 pods=1"},
		"a compute class":              {inGoogles, pod("cpu: 1", "nodeSelector: {cloud.google.com/compute-class: Performance}, "), "it selects a compute class, which has prices of its own that are not priced yet"},
		"Spot": {inGoogles, pod("cpu: 1", "affinity: {nodeAffinity: {requiredDuringSchedulingIgnoredDuringExecution: {nodeSelectorTerms: [{matchExpressions: [{key: cloud.google.com/gke-spot, operator: In, values: [\"true\"]}]}]}}}, "),
			"it runs on Spot, whose prices change and are not priced yet"},
	} {
		got := said(billedOf(t, Cluster{Region: c.region, ByRequests: true}, "", c.text))
		got = strings.NewReplacer("Pod a: ", "", "kubernetes_fargate_pod ", "", "kubernetes_autopilot_pod ", "").Replace(got)
		if got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
	// Where the cluster has nodes, no pod is billed by itself.
	if got := said(billedOf(t, Cluster{Region: inFrankfurt}, "", pod("cpu: 1", ""))); got != "" {
		t.Errorf("a pod on nodes is billed as %s", got)
	}
}

// TestTheVolumesOfAStatefulSetFollowItsPods counts one volume for each pod, and
// those that Kubernetes leaves behind.
func TestTheVolumesOfAStatefulSetFollowItsPods(t *testing.T) {
	set := func(replicas, size, policy string) string {
		return "apiVersion: apps/v1\nkind: StatefulSet\nmetadata: {name: db}\nspec: {replicas: " + replicas + ", persistentVolumeClaimRetentionPolicy: {" + policy + "}, template: {spec: {containers: [{}]}}, volumeClaimTemplates: [{metadata: {name: data}, spec: {storageClassName: gp3, resources: {requests: {storage: " + size + "}}}}]}\n"
	}
	const other = "apiVersion: v1\nkind: Pod\nmetadata: {name: a}\nspec: {containers: [{}]}\n"
	for name, c := range map[string]struct {
		before, after string
		volumes       int
		note          string
	}{
		"more pods":                        {set("1", "10Gi", ""), set("3", "10Gi", ""), 3, ""},
		"fewer pods":                       {set("3", "10Gi", ""), set("1", "10Gi", ""), 3, ""},
		"fewer pods, volumes go with them": {set("3", "10Gi", ""), set("1", "10Gi", "whenScaled: Delete"), 1, ""},
		"taken out":                        {set("3", "10Gi", ""), other, 3, ""},
		"taken out, volumes go with it":    {set("3", "10Gi", "whenDeleted: Delete"), other, 0, ""},
		"a claim that is there already":    {other, set("2", "10Gi", "") + "---\napiVersion: v1\nkind: PersistentVolumeClaim\nmetadata: {name: data-db-0}\nspec: {storageClassName: gp3, resources: {requests: {storage: 10Gi}}}\n", 2, ""},
		"a claim that takes one over":      {set("1", "10Gi", ""), "apiVersion: v1\nkind: PersistentVolumeClaim\nmetadata: {name: data-db-0}\nspec: {storageClassName: gp3, resources: {requests: {storage: 10Gi}}}\n", 1, ""},
		"another size":                     {set("2", "10Gi", ""), set("2", "20Gi", ""), 2, "claims of its pods"},
	} {
		made := billedOf(t, Cluster{Region: inFrankfurt}, c.before, c.after)
		if len(made) != c.volumes {
			t.Errorf("%s: %d volumes, want %d:\n%s", name, len(made), c.volumes, said(made))
		}
		slices.SortFunc(made, func(a, b plan.Made) int { return strings.Compare(a.Address, b.Address) })
		for n, one := range made {
			if one.Address != fmt.Sprintf("PersistentVolumeClaim data-db-%d", n) || (c.note == "") != (len(one.Notes) == 0) || c.note != "" && one.Notes[0].Name != c.note {
				t.Errorf("%s: volume %d is %+v", name, n, one)
			}
		}
	}
}

// TestThePlanOfManifestsHoldsNothingElseOfThem reads the plan that the command
// writes back, and looks for what the manifests hold beside sizes.
func TestThePlanOfManifestsHoldsNothingElseOfThem(t *testing.T) {
	data, err := os.ReadFile("testdata/after.yaml")
	if err != nil {
		t.Fatal(err)
	}
	billed, err := Billed(Cluster{Region: inFrankfurt, ByRequests: true}, nil, read(t, string(data)))
	if err != nil {
		t.Fatal(err)
	}
	text, err := billed.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	for _, kept := range []string{"kept-out-of-every-output", "nginx", "password"} {
		if strings.Contains(string(text), kept) {
			t.Errorf("the plan holds %s:\n%s", kept, text)
		}
	}
	p, err := plan.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Resources) != len(billed.After) || len(p.Resources) == 0 {
		t.Errorf("the plan reads back as %d resources, want %d", len(p.Resources), len(billed.After))
	}
	for says, text := range map[string]string{
		"use one release for both": strings.Replace(string(text), `"costroid_manifests": 1`, `"costroid_manifests": 2`, 1),
		"names a resource twice":   `{"costroid_manifests": 1, "after": [{"address": "Pod a", "untold": "x"}, {"address": "Pod a", "untold": "x"}]}`,
		"what a resource is":       `{"costroid_manifests": 1, "after": [{"address": "Pod a", "type": "aws_ebs_volume"}]}`,
	} {
		if _, err := plan.Parse([]byte(text)); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("the plan is refused with %v, want %q", err, says)
		}
	}
}

func TestAClusterIsToldByItsRegion(t *testing.T) {
	for region, cloud := range map[string]string{
		"eu-central-1": "AWS", "us-gov-west-1": "AWS", "ap-southeast-4": "AWS",
		"europe-west3": "Google Cloud", "northamerica-northeast2": "Google Cloud", "us-central1": "Google Cloud",
		"westeurope": "Azure", "eastus2": "Azure",
		"": "", "eu-central-1a": "", "West Europe": "",
	} {
		c := Cluster{Region: region}
		in, err := c.cloud()
		if in.name != cloud || (err == nil) != (cloud != "") {
			t.Errorf("%q is a region of %q, %v, want %q", region, in.name, err, cloud)
		}
	}
	if err := (Cluster{Region: inAzures, ByRequests: true}).Check(); err == nil {
		t.Error("Azure bills pods by their requests")
	}
}
