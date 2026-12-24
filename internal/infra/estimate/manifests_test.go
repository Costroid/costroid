package estimate

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/manifests"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// clustered is the estimate of a change to manifests, read back from the plan
// that the command writes. "" stands for no manifests.
func clustered(t *testing.T, f fixture, c manifests.Cluster, before, after string, file *usage.File) *Result {
	t.Helper()
	var sides []*manifests.Set
	for _, text := range []string{before, after} {
		set, err := manifests.Read([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		sides = append(sides, set)
	}
	billed, err := manifests.Billed(c, sides[0], sides[1])
	if err != nil {
		t.Fatal(err)
	}
	data, err := billed.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	p, err := plan.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if file == nil {
		file = &usage.File{}
	}
	r, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: estimatetest.At})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func claimed(size, class string) string {
	return "apiVersion: v1\nkind: PersistentVolumeClaim\nmetadata: {name: data}\nspec: {storageClassName: " + class + ", resources: {requests: {storage: " + size + "}}}\n"
}

// TestAClaimCostsWhatItsDiskDoesInTerraform prices 200 GiB that a claim asks
// for and the same disk of a Terraform state.
func TestAClaimCostsWhatItsDiskDoesInTerraform(t *testing.T) {
	f := newFixture(t)
	const google = `{"address":"google_compute_disk.a","mode":"managed","type":"google_compute_disk","provider_name":"registry.terraform.io/hashicorp/google","values":{"name":"a","zone":"europe-west3-a","type":"pd-ssd","size":200}}`
	for name, c := range map[string]struct{ region, class, disk string }{
		"AWS":          {"eu-central-1", "gp3", inState("aws_ebs_volume.a", `{"id":"vol-1","region":"eu-central-1","availability_zone":"eu-central-1a","type":"gp3","size":200}`)},
		"Google Cloud": {"europe-west3", "premium-rwo", google},
		"Azure":        {"westeurope", "managed-csi-premium", inState("azurerm_managed_disk.a", `{"id":"/subscriptions/1/disks/a","location":"westeurope","storage_account_type":"Premium_LRS","disk_size_gb":200}`)},
	} {
		terraform, err := Run(statesOf(t, f, []string{c.disk}))
		if err != nil {
			t.Fatal(err)
		}
		_, want := terraform.Totals()
		before, after := clustered(t, f, manifests.Cluster{Region: c.region}, "", claimed("200Gi", c.class), nil).Totals()
		if want.Sign() <= 0 || after.Cmp(want) != 0 || before.Sign() != 0 {
			t.Errorf("%s: the claim costs USD %s and cost %s before it, and the disk costs %s", name, after, before, want)
		}
		// A gigabyte has fewer bytes than a disk's, and its claim gets a disk
		// of whole ones.
		if _, less := clustered(t, f, manifests.Cluster{Region: c.region}, "", claimed("214G", c.class), nil).Totals(); less.Cmp(want) != 0 {
			t.Errorf("%s: 214 GB cost USD %s, and 200 GiB cost %s", name, less, want)
		}
	}
}

// TestAnIngressCostsWhatItsLoadBalancerDoesInTerraform prices load balancers
// that Kubernetes makes and the same of a Terraform state. Two Ingresses of one
// group cost as much as one.
func TestAnIngressCostsWhatItsLoadBalancerDoesInTerraform(t *testing.T) {
	f := newFixture(t)
	object := func(kind, name, class, annotations, more string) string {
		group, field := "networking.k8s.io", "ingressClassName"
		if kind == "Gateway" {
			group, field = "gateway.networking.k8s.io", "gatewayClassName"
		}
		if class != "" {
			class = field + ": " + class + ", "
		}
		return "---\napiVersion: " + group + "/v1\nkind: " + kind + "\nmetadata: {name: " + name + ", annotations: {" + annotations + "}}\nspec: {" + class + more + "}\n"
	}
	rule := func(kind, scheme, target string) string {
		return `{"address":"` + kind + `.a","mode":"managed","type":"` + kind + `","provider_name":"registry.terraform.io/hashicorp/google","values":{"name":"a","region":"europe-west3","load_balancing_scheme":"` + scheme + `","target":"https://www.googleapis.com/compute/v1/projects/p/` + target + `"}}`
	}
	const (
		shop     = "alb.ingress.kubernetes.io/group.name: shop"
		regional = "google_compute_forwarding_rule"
		web      = "regions/europe-west3/targetHttpProxies/a"
	)
	alb := inState("aws_lb.a", `{"arn":"arn:aws:elasticloadbalancing:eu-central-1:123456789012:loadbalancer/app/a/1","region":"eu-central-1","load_balancer_type":"application","internal":true}`)
	http := "listeners: [{port: 80, protocol: HTTP}]"
	for name, c := range map[string]struct{ region, text, balancer string }{
		"an Ingress on AWS":          {"eu-central-1", object("Ingress", "web", "alb", "", ""), alb},
		"two of a group":             {"eu-central-1", object("Ingress", "web", "alb", shop, "") + object("Ingress", "api", "alb", shop, ""), alb},
		"an Ingress on GKE":          {"europe-west3", object("Ingress", "web", "", "", "tls: [{secretName: a}]"), rule("google_compute_global_forwarding_rule", "EXTERNAL", "global/targetHttpProxies/a")},
		"one inside the network":     {"europe-west3", object("Ingress", "web", "", "kubernetes.io/ingress.class: gce-internal", ""), rule(regional, "INTERNAL_MANAGED", web)},
		"a Gateway of the region":    {"europe-west3", object("Gateway", "web", "gke-l7-regional-external-managed", "", http), rule(regional, "EXTERNAL_MANAGED", web)},
		"a Gateway for all regions":  {"europe-west3", object("Gateway", "web", "gke-l7-global-external-managed", "", http), rule("google_compute_global_forwarding_rule", "EXTERNAL_MANAGED", "global/targetHttpProxies/a")},
		"a Gateway inside, with TLS": {"europe-west3", object("Gateway", "web", "gke-l7-rilb", "", "listeners: [{port: 443, protocol: TLS}]"), rule(regional, "INTERNAL_MANAGED", "regions/europe-west3/targetTcpProxies/a")},
	} {
		terraform, err := Run(statesOf(t, f, []string{c.balancer}))
		if err != nil {
			t.Fatal(err)
		}
		_, want := terraform.Totals()
		if _, got := clustered(t, f, manifests.Cluster{Region: c.region}, "", c.text, nil).Totals(); want.Sign() <= 0 || got.Cmp(want) != 0 {
			t.Errorf("%s: it costs USD %s, and in Terraform %s", name, got, want)
		}
	}
}

// monthHours are the hours of the month that the fixtures price, and the rest
// are their prices of an hour. Google states a thousandth of a vCPU's.
const (
	monthHours    = 744
	fargateVCPU   = "0.051"
	fargateGB     = "0.0061"
	autopilotVCPU = "0.0788"
	autopilotGiB  = "0.00827"
	autopilotDisk = "0.0000102"
)

// costOf is the sum of the prices, each times its quantity.
func costOf(parts ...[2]string) string {
	sum := decimal.FromInt(0)
	for _, part := range parts {
		sum = sum.Add(decimal.MustParse(part[0]).Mul(decimal.MustParse(part[1])))
	}
	return sum.String()
}

func workloadOf(kind, name, spec string) string {
	group := "apps/v1"
	if kind == "CronJob" {
		group = "batch/v1"
	}
	return "---\napiVersion: " + group + "\nkind: " + kind + "\nmetadata: {name: " + name + "}\nspec: {" + spec + "}\n"
}

func podsOf(cpu, memory string) string {
	return "template: {spec: {containers: [{resources: {requests: {cpu: " + cpu + ", memory: " + memory + "}}}]}}"
}

// TestPodsCostWhatTheyAskFor prices pods where the cloud bills them by their
// requests, from the invented prices of the fixtures.
func TestPodsCostWhatTheyAskFor(t *testing.T) {
	f := newFixture(t)
	fargate, autopilot := manifests.Cluster{Region: "eu-central-1", ByRequests: true}, manifests.Cluster{Region: "europe-west3", ByRequests: true}
	scaled := workloadOf("Deployment", "web", podsOf("500m", "1Gi")) +
		"---\napiVersion: autoscaling/v2\nkind: HorizontalPodAutoscaler\nmetadata: {name: web}\nspec: {scaleTargetRef: {kind: Deployment, name: web}, minReplicas: 2, maxReplicas: 9}\n"
	nightly := workloadOf("CronJob", "nightly", "jobTemplate: {spec: {"+podsOf("1", "2Gi")+"}}")
	logs := workloadOf("DaemonSet", "logs", podsOf("50m", "100Mi"))
	for name, c := range map[string]struct {
		cluster manifests.Cluster
		text    string
		usage   string
		want    string
	}{
		// 1 GiB with Fargate's 256 MB is a pod of 2 GiB.
		"Fargate":              {fargate, workloadOf("Deployment", "web", "replicas: 3, "+podsOf("500m", "1Gi")), "", costOf([2]string{fargateVCPU, hours("1.5")}, [2]string{fargateGB, hours("6")})},
		"Fargate, scaled":      {fargate, scaled, "", costOf([2]string{fargateVCPU, hours("1")}, [2]string{fargateGB, hours("4")})},
		"Fargate, on average":  {fargate, scaled, "Deployment web: {pods: 4}", costOf([2]string{fargateVCPU, hours("2")}, [2]string{fargateGB, hours("8")})},
		"Fargate, by the hour": {fargate, nightly, "CronJob: {pod_hours: 7.75}", costOf([2]string{fargateVCPU, "7.75"}, [2]string{fargateGB, "23.25"})},
		"Autopilot":            {autopilot, workloadOf("Deployment", "web", "replicas: 2, "+podsOf("500m", "1Gi")), "", costOf([2]string{autopilotVCPU, hours("1")}, [2]string{autopilotGiB, hours("2")}, [2]string{autopilotDisk, hours("2")})},
		"Autopilot, each node": {autopilot, logs, "DaemonSet logs: {nodes: 3}", costOf([2]string{autopilotVCPU, hours("0.15")}, [2]string{autopilotGiB, hours("0.29296875")}, [2]string{autopilotDisk, hours("0.29296875")})},
	} {
		t.Run(name, func(t *testing.T) {
			var file *usage.File
			if c.usage != "" {
				var err error
				if file, err = usage.Parse([]byte("version: 1\nresources:\n  " + c.usage + "\n")); err != nil {
					t.Fatal(err)
				}
			}
			r := clustered(t, f, c.cluster, "", c.text, file)
			if _, after := r.Totals(); after.String() != c.want {
				t.Errorf("the pods cost USD %s, want %s", after, c.want)
			}
		})
	}
	for text, key := range map[string]string{nightly: "pod_hours", logs: "nodes"} {
		r := clustered(t, f, autopilot, "", text, nil)
		if _, after := r.Totals(); after.Sign() != 0 || len(r.Resources) != 1 || !slices.ContainsFunc(r.Resources[0].LeftOut, func(l LeftOut) bool { return strings.Contains(l.Reason, key) }) {
			t.Errorf("without %s the pods cost USD %s and leave out %+v", key, after, r.Resources)
		}
	}
}

// TestWhatStaysAndWhatIsRaisedHasItsPrice works the figures out by hand from the
// fixtures' prices: USD 0.08 for a GB-month of gp3, 0.12 of io1 and 0.065 for
// each of its IOPS, 0.031 for an hour of a Network Load Balancer and 0.03 for one
// of an Application Load Balancer.
func TestWhatStaysAndWhatIsRaisedHasItsPrice(t *testing.T) {
	f := newFixture(t)
	aws := manifests.Cluster{Region: "eu-central-1"}
	const other = "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: a}\n"
	set := func(name, size, replicas string) string {
		return workloadOf("StatefulSet", "db", "replicas: "+replicas+", template: {spec: {containers: [{}]}}, volumeClaimTemplates: [{metadata: {name: "+name+"}, spec: {storageClassName: gp3, resources: {requests: {storage: "+size+"}}}}]")
	}
	const fast = "---\napiVersion: storage.k8s.io/v1\nkind: StorageClass\nmetadata: {name: fast}\nprovisioner: ebs.csi.aws.com\nparameters: {type: io1, iopsPerGB: \"50\"}\n"
	scratch := "replicas: 3, template: {spec: {containers: [{}], volumes: [{name: scratch, ephemeral: {volumeClaimTemplate: {spec: {storageClassName: gp3, resources: {requests: {storage: 100Gi}}}}}}]}}"
	apart := "replicas: 6, " + strings.Replace(podsOf("100m", "128Mi"), "containers:", "tolerations: [{key: group, value: a}], nodeSelector: {group: a}, containers:", 1)
	ingress := func(spec, annotations string) string {
		return "---\napiVersion: networking.k8s.io/v1\nkind: Ingress\nmetadata: {name: web, annotations: {" + annotations + "}}\nspec: {" + spec + "}\n"
	}
	const class = "---\napiVersion: networking.k8s.io/v1\nkind: IngressClass\nmetadata: {name: own}\nspec: {controller: ingress.k8s.aws/alb, parameters: {kind: IngressClassParams, name: own}}\n" +
		"---\napiVersion: elbv2.k8s.aws/v1beta1\nkind: IngressClassParams\nmetadata: {name: own}\nspec: {group: {name: all}, minimumLoadBalancerCapacity: {capacityUnits: 0}}\n"
	older := ingress("", "kubernetes.io/ingress.class: own")
	for name, c := range map[string]struct {
		cluster       manifests.Cluster
		before, after string
		want          string
	}{
		"a claim that Helm keeps":           {aws, strings.Replace(claimed("500Gi", "gp3"), "{name: data}", "{name: data, annotations: {helm.sh/resource-policy: keep}}", 1), other, "40"},
		"claims under another name":         {aws, set("data", "100Gi", "3"), set("store", "100Gi", "3"), "48"},
		"larger claims, and fewer of them":  {aws, set("data", "100Gi", "3"), set("data", "120Gi", "1"), "25.6"},
		"volumes that go with their pods":   {aws, "", workloadOf("Deployment", "web", scratch), "24"},
		"no more IOPS than the type allows": {aws, "", claimed("4000Gi", "fast") + fast, "4640"},
		"a Service in front of Fargate":     {manifests.Cluster{Region: "eu-central-1", ByRequests: true}, "", "apiVersion: v1\nkind: Service\nmetadata: {name: web}\nspec: {type: LoadBalancer}\n", "23.064"},

		"an Ingress that Helm keeps":                      {aws, ingress("ingressClassName: alb", "helm.sh/resource-policy: keep"), other, "22.32"},
		"an Ingress whose load balancer is protected":     {aws, ingress("ingressClassName: alb", "alb.ingress.kubernetes.io/load-balancer-attributes: deletion_protection.enabled=true"), other, "22.32"},
		"an Ingress whose class moves elsewhere":          {aws, ingress("ingressClassName: own", "") + class, ingress("ingressClassName: own", ""), "22.32"},
		"an Ingress that only its annotations explain":    {aws, "", ingress("ingressClassName: public", "alb.ingress.kubernetes.io/scheme: internal"), "22.32"},
		"two that name in the older way a class's group":  {aws, "", class + older + strings.Replace(older, "name: web", "name: api", 1), "44.64"},
		"one with a Network Load Balancer in front of it": {aws, "", ingress("ingressClassName: alb", `alb.ingress.kubernetes.io/enable-frontend-nlb: "True"`), "45.384"},
		"a class that takes the reserved capacity away":   {aws, "", class + ingress("ingressClassName: own", "alb.ingress.kubernetes.io/minimum-load-balancer-capacity: CapacityUnits=500"), "22.32"},
		// 744 hours of 0.031 and of 3,000 units at 0.0056, and of 0.03 and of 500
		// at 0.0078.
		"a Service with a reserved capacity": {aws, "", "apiVersion: v1\nkind: Service\nmetadata: {name: web, annotations: {service.beta.kubernetes.io/aws-load-balancer-minimum-load-balancer-capacity: CapacityUnits=3000}}\nspec: {type: LoadBalancer, loadBalancerClass: service.k8s.aws/nlb}\n", "12522.264"},
		"a reserved capacity that stays":     {aws, ingress("ingressClassName: alb", "alb.ingress.kubernetes.io/minimum-load-balancer-capacity: CapacityUnits=500"), ingress("ingressClassName: alb", ""), "2923.92"},
		// Six pods of half a vCPU, half a GiB and a GiB of storage.
		"pods with nodes of their own": {manifests.Cluster{Region: "europe-west3", ByRequests: true}, "", workloadOf("Deployment", "web", apart),
			costOf([2]string{autopilotVCPU, hours("3")}, [2]string{autopilotGiB, hours("3")}, [2]string{autopilotDisk, hours("6")})},
	} {
		if _, after := clustered(t, f, c.cluster, c.before, c.after, nil).Totals(); after.String() != c.want {
			t.Errorf("%s: USD %s, want %s", name, after, c.want)
		}
	}
}

// TestWhatAnOperatorKeepsHasItsPrice counts gp3 at 0.08 for a GB and a month.
func TestWhatAnOperatorKeepsHasItsPrice(t *testing.T) {
	f := newFixture(t)
	made := func(version, kind, spec string) string {
		return "---\napiVersion: " + version + "\nkind: " + kind + "\nmetadata: {name: main, labels: {strimzi.io/cluster: main}}\nspec: {" + spec + "}\n"
	}
	database := func(instances, rest string) string {
		return made("postgresql.cnpg.io/v1", "Cluster", "instances: "+instances+", storage: {size: 100Gi, storageClass: gp3}"+rest)
	}
	pool := func(version, replicas, storage string) string {
		return made("kafka.strimzi.io/"+version, "KafkaNodePool", "replicas: "+replicas+", roles: [broker], storage: {"+storage+"}")
	}
	const (
		tables = ", tablespaces: [{name: old, storage: {size: 50Gi, storageClass: gp3}}]"
		stays  = "type: persistent-claim, size: 100Gi, class: gp3"
		goes   = stays + ", deleteClaim: true"
	)
	kafka := made("kafka.strimzi.io/v1beta2", "Kafka", "kafka: {replicas: 3, storage: {type: persistent-claim, size: 500Gi, class: gp3}}, zookeeper: {replicas: 3, storage: {type: persistent-claim, size: 10Gi, class: gp3}}")
	nodes := func(name string) string {
		return "{name: " + name + ", count: 3, volumeClaimTemplates: [{metadata: {name: elasticsearch-data}, spec: {storageClassName: gp3, resources: {requests: {storage: 100Gi}}}}]}"
	}
	search := func(policy, set string) string {
		return made("elasticsearch.k8s.elastic.co/v1", "Elasticsearch", policy+"nodeSets: ["+nodes(set)+"]")
	}
	for name, c := range map[string]struct{ before, after, want string }{
		// Three volumes of 100 GB and three of 20.
		"a database that would give up the volume of its log": {database("3", ", walStorage: {size: 20Gi, storageClass: gp3}"), database("3", ""), "28.8"},
		// Two of 100 and two of 50, for the third instance goes with both of its own.
		"one that would give up a tablespace and an instance": {database("3", tables), database("2", ""), "24"},
		// Two brokers go with claims that say nothing of going, and so three stay.
		"claims that are to go only from now on":   {pool("v1", "3", stays), pool("v1", "1", goes), "24"},
		"claims that are to stay only from now on": {pool("v1", "3", goes), pool("v1", "1", stays), "8"},
		"brokers that would keep nothing":          {pool("v1", "3", goes), pool("v1", "3", "type: ephemeral"), "24"},
		"a pool of v1 with no size and no Kafka":   {"", pool("v1", "2", stays), "16"},
		// The nodes that the Kafka itself states run no more.
		"a Kafka with pools, and nodes of old": {"", kafka + pool("v1beta2", "3", stays), "24"},
		// Three new volumes of 100, and those of the old name go with their nodes.
		"a node set of another name":                    {search("", "hot"), search("volumeClaimDeletePolicy: DeleteOnScaledownOnly, ", "warm"), "24"},
		"a search cluster that keeps, and is taken out": {search("volumeClaimDeletePolicy: DeleteOnScaledownOnly, ", "hot"), database("1", ""), "32"},
	} {
		if _, after := clustered(t, f, manifests.Cluster{Region: "eu-central-1"}, c.before, c.after, nil).Totals(); after.String() != c.want {
			t.Errorf("%s: USD %s, want %s", name, after, c.want)
		}
	}
}

func hours(each string) string {
	return decimal.MustParse(each).Mul(decimal.FromInt(monthHours)).String()
}

// TestAChangeToManifestsAndItsReverseSwapTheirSides prices the chart of the
// manifests' own tests in each cloud. A volume stays when its pod goes, unless
// the StatefulSet says otherwise, as this one does.
func TestAChangeToManifestsAndItsReverseSwapTheirSides(t *testing.T) {
	f := newFixture(t)
	chart := func(name string) string {
		data, err := os.ReadFile(filepath.Join("..", "manifests", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "after.yaml" {
			for _, class := range []string{"alb", "gce"} {
				data = append(data, "\n---\napiVersion: networking.k8s.io/v1\nkind: Ingress\nmetadata: {name: "+class+", annotations: {kubernetes.io/ingress.class: "+class+"}}\nspec: {}\n"...)
			}
		}
		return strings.Replace(string(data), "volumeClaimTemplates:", "persistentVolumeClaimRetentionPolicy: {whenScaled: Delete, whenDeleted: Delete}\n  volumeClaimTemplates:", 1)
	}
	for _, c := range []manifests.Cluster{
		{Region: "eu-central-1", ByRequests: true},
		{Region: "europe-west3", ByRequests: true, Classes: map[string]string{"gp3": "pd-balanced"}},
		{Region: "westeurope", Classes: map[string]string{"gp3": "Premium_LRS"}},
	} {
		before, after := clustered(t, f, c, chart("before.yaml"), chart("after.yaml"), nil).Totals()
		less, more := clustered(t, f, c, chart("after.yaml"), chart("before.yaml"), nil).Totals()
		if before.Cmp(more) != 0 || after.Cmp(less) != 0 || after.Cmp(before) <= 0 {
			t.Errorf("%s: the change goes from USD %s to %s, and its reverse from %s to %s", c.Region, before, after, less, more)
		}
	}
	// The same manifests again change nothing.
	r := clustered(t, f, manifests.Cluster{Region: "eu-central-1", ByRequests: true}, chart("after.yaml"), chart("after.yaml"), nil)
	if before, after := r.Totals(); before.Cmp(after) != 0 || after.Sign() <= 0 {
		t.Errorf("no change goes from USD %s to %s", before, after)
	}
}
