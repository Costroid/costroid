package manifests

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/plan"
)

func read(t *testing.T, text string) *Set {
	t.Helper()
	set, err := Read([]byte(text))
	if err != nil {
		t.Fatalf("%v, of\n%s", err, text)
	}
	return set
}

func readFile(t *testing.T, path string) *Set {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return read(t, string(data))
}

// The two files are one chart as Helm renders it with the values of two
// commits.
func TestAChartSaysWhatItsChangeAsksOfTheCluster(t *testing.T) {
	d := Compare("shop", readFile(t, "testdata/before.yaml"), readFile(t, "testdata/after.yaml"))
	if got, want := d.Sentence(), "the change asks the cluster for 4.5 vCPU and 9.75 GiB more, and for 6.5 vCPU and 13.75 GiB more when it is scaled out."; got != want {
		t.Errorf("the change reads %q, want %q", got, want)
	}
	var rows []string
	for _, w := range d.Workloads {
		cells := w.Cells()
		rows = append(rows, w.Kind+" "+w.Path()+" | "+strings.Join(cells[:], " | "))
	}
	want := []string{
		// 4.375 GiB is the two containers and the sidecar. 2 vCPU is what the
		// init container asks for, which is more than theirs together.
		"StatefulSet db | 1, then 3 | 2 vCPU, 4.375 GiB | 2 vCPU, 4.375 GiB | 2 vCPU, 4.375 GiB | 6 vCPU, 13.125 GiB",
		"Deployment shop | 2 to 10 | 0.25 vCPU, 512 MiB | 0.5 vCPU, 1 GiB | 0.5 vCPU, 1 GiB to 2.5 vCPU, 5 GiB | 1 vCPU, 2 GiB to 5 vCPU, 10 GiB",
	}
	if !slices.Equal(rows, want) {
		t.Errorf("the workloads read\n%s\nwant\n%s", strings.Join(rows, "\n"), strings.Join(want, "\n"))
	}
	if d.Unchanged != 1 {
		t.Errorf("%d workloads are unchanged, want the DaemonSet alone", d.Unchanged)
	}
	if d.Volumes != (focusfile.CountChange{Before: 100 << 30, After: 300 << 30}) {
		t.Errorf("the volumes are %+v", d.Volumes)
	}
}

func TestNothingOfASecretIsKept(t *testing.T) {
	const secret = "kept-out-of-every-output"
	data, err := os.ReadFile("testdata/after.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), secret) {
		t.Fatal("the chart holds no secret to look for")
	}
	note, err := json.Marshal(Compare("", nil, read(t, string(data))))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(note), secret) {
		t.Errorf("the secret is in %s", note)
	}
	for _, text := range []string{
		"apiVersion: v1\nkind: Secret\nstringData: {a: " + secret + "\n",
		"apiVersion: v1\nkind: Secret\nmetadata: " + secret,
		"apiVersion: v1\nkind: Secret\nmetadata: {name: '" + secret + "!'}\nitems: " + secret,
		secret,
		"apiVersion: v1\nkind: Pod\nmetadata: {name: a}\nspec: {containers: [{resources: {requests: {cpu: " + secret + "}}}]}",
		"apiVersion: v1\nkind: Pod\nmetadata: {name: '" + secret + "!'}\nspec: {containers: [{resources: {requests: {cpu: a}}}]}",
	} {
		_, err := Read([]byte(text))
		if err == nil {
			t.Errorf("nothing is wrong with\n%s", text)
		} else if strings.Contains(err.Error(), secret) {
			t.Errorf("the error repeats the file: %v", err)
		}
	}
}

func pod(spec string) string {
	return "apiVersion: v1\nkind: Pod\nmetadata: {name: a}\nspec: " + spec + "\n"
}

// The rule is Kubernetes' own, of the pages on init containers, sidecar
// containers, pod-level resources and pod overhead.
func TestAPodAsksForWhatTheSchedulerCounts(t *testing.T) {
	for name, test := range map[string]struct{ spec, asks string }{
		"containers together": {
			"{containers: [{resources: {requests: {cpu: 1, memory: 1Gi}}}, {resources: {requests: {cpu: 500m, memory: 512Mi}}}]}", "1.5 vCPU, 1.5 GiB",
		},
		"a limit stands for a request that is not stated": {
			"{containers: [{resources: {limits: {cpu: 1, memory: 1Gi}}}, {resources: {requests: {cpu: 100m}, limits: {cpu: 4, memory: 2Gi}}}]}", "1.1 vCPU, 3 GiB",
		},
		"the largest init container, when it is more": {
			"{initContainers: [{resources: {requests: {cpu: 3}}}, {resources: {requests: {cpu: 2, memory: 100Mi}}}], containers: [{resources: {requests: {cpu: 1, memory: 1Gi}}}]}", "3 vCPU, 1 GiB",
		},
		"a sidecar runs beside the containers and the init containers after it": {
			"{initContainers: [{resources: {requests: {cpu: 2}}}, {restartPolicy: Always, resources: {requests: {cpu: 1}}}, {resources: {requests: {cpu: 2}}}], containers: [{resources: {requests: {cpu: 1}}}]}", "3 vCPU",
		},
		"what the pod states stands for its containers": {
			"{resources: {requests: {cpu: 2}}, containers: [{resources: {requests: {cpu: 500m, memory: 1Gi}}}]}", "2 vCPU, 1 GiB",
		},
		"a pod's limit gives way to what its containers ask for": {
			"{resources: {limits: {cpu: 2, memory: 4Gi}}, containers: [{resources: {requests: {cpu: 500m}}}]}", "0.5 vCPU, 4 GiB",
		},
		"overhead": {
			"{overhead: {cpu: 250m, memory: 120Mi}, containers: [{resources: {requests: {cpu: 1, memory: 8Mi}}}]}", "1.25 vCPU, 128 MiB",
		},
		"devices, and nothing of the disk": {
			"{containers: [{resources: {requests: {cpu: 1, ephemeral-storage: 10Gi}, limits: {nvidia.com/gpu: 2}}}]}", "1 vCPU, 2 nvidia.com/gpu",
		},
		"nothing": {"{containers: [{}]}", "nothing"},
	} {
		t.Run(name, func(t *testing.T) {
			_, most, _ := read(t, pod(test.spec)).totals()
			if got := most.String(); got != test.asks {
				t.Errorf("the pod asks for %s, want %s", got, test.asks)
			}
		})
	}
}

func TestAQuantityReadsAsKubernetesReadsIt(t *testing.T) {
	for text, want := range map[string]int64{
		"1": 1000, "0.1": 100, ".5": 500, "1.": 1000, "250m": 250, "+2": 2000, "1e1": 10000, "5E-1": 500, "100u": 1, "1n": 1, "0": 0, "0.0001": 1, "2k": 2_000_000,
	} {
		if got, err := quantity(text).whole(1000); err != nil || got != want {
			t.Errorf("%s is %d thousandths and %v, want %d", text, got, err, want)
		}
	}
	for text, want := range map[string]int64{"1Ki": 1 << 10, "1.5Gi": 3 << 29, "128M": 128_000_000, "1G": 1_000_000_000, "1e3": 1000, "1Pi": 1 << 50, "128974848": 128974848} {
		if got, err := quantity(text).whole(1); err != nil || got != want {
			t.Errorf("%s is %d bytes and %v, want %d", text, got, err, want)
		}
	}
	for _, text := range []string{"-1", "1 Gi", "1gi", "1GB", "one", "1e99", "1E", "9Ei", "0x10", "1_000", "."} {
		if got, err := quantity(text).whole(1); err == nil {
			t.Errorf("%q reads as %d", text, got)
		}
	}
}

const shop = `
apiVersion: apps/v1
kind: Deployment
metadata: {name: shop, namespace: web}
spec: {REPLICAS template: {spec: {containers: [{resources: {requests: {cpu: CPU, memory: 1Gi}}}]}}}
---
`

func deployment(replicas, cpu string) string {
	return strings.NewReplacer("REPLICAS", replicas, "CPU", cpu).Replace(shop)
}

func TestAnAutoscalerSetsHowManyPodsThereAre(t *testing.T) {
	const target = "scaleTargetRef: {kind: Deployment, name: shop}"
	horizontal := func(spec string) string {
		return "apiVersion: autoscaling/v2\nkind: HorizontalPodAutoscaler\nmetadata: {name: h, namespace: web}\nspec: {" + target + ", " + spec + "}\n"
	}
	keda := func(spec string) string {
		return "apiVersion: keda.sh/v1alpha1\nkind: ScaledObject\nmetadata: {name: k, namespace: web}\nspec: {scaleTargetRef: {name: shop}, " + spec + "}\n"
	}
	const byCPU = "metrics: [{type: Resource, resource: {name: cpu, target: {type: Utilization, averageUtilization: 70}}}]"
	for name, test := range map[string]struct {
		replicas, scaler string
		least, most      int64
		notes            []string
	}{
		"none":                           {"replicas: 3,", "", 3, 3, nil},
		"none, and no count":             {"", "", 1, 1, []string{focusfile.NoteNoCount}},
		"two bounds":                     {"", horizontal("minReplicas: 2, maxReplicas: 9, " + byCPU), 2, 9, []string{focusfile.NoteScalesOnCPU}},
		"one is the least by default":    {"replicas: 5,", horizontal("maxReplicas: 9, " + byCPU), 1, 9, []string{focusfile.NoteScalesOnCPU}},
		"no metric is CPU use":           {"", horizontal("maxReplicas: 9"), 1, 9, []string{focusfile.NoteScalesOnCPU}},
		"a value and no share":           {"", horizontal("maxReplicas: 9, metrics: [{type: Resource, resource: {name: cpu, target: {type: AverageValue, averageValue: 1}}}]"), 1, 9, nil},
		"stopped by its own manifest":    {"replicas: 0,", horizontal("minReplicas: 2, maxReplicas: 9"), 0, 0, nil},
		"KEDA by default":                {"", keda("triggers: [{type: prometheus}]"), 0, 100, nil},
		"KEDA with bounds":               {"", keda("minReplicaCount: 2, maxReplicaCount: 8, triggers: [{type: cpu, metricType: Utilization}]"), 2, 8, []string{focusfile.NoteScalesOnCPU}},
		"KEDA idles below its least":     {"", keda("idleReplicaCount: 0, minReplicaCount: 2, maxReplicaCount: 8"), 0, 8, nil},
		"one of another namespace":       {"replicas: 3,", strings.ReplaceAll(horizontal("maxReplicas: 9"), "namespace: web", "namespace: other"), 3, 3, nil},
		"a VerticalPodAutoscaler":        {"replicas: 3,", "apiVersion: autoscaling.k8s.io/v1\nkind: VerticalPodAutoscaler\nmetadata: {name: v, namespace: web}\nspec: {targetRef: {kind: Deployment, name: shop}}\n", 3, 3, []string{focusfile.NoteVertical}},
		"a VerticalPodAutoscaler, off":   {"replicas: 3,", "apiVersion: autoscaling.k8s.io/v1\nkind: VerticalPodAutoscaler\nmetadata: {name: v, namespace: web}\nspec: {targetRef: {kind: Deployment, name: shop}, updatePolicy: {updateMode: 'Off'}}\n", 3, 3, nil},
		"the most is no less than least": {"", horizontal("minReplicas: 4, maxReplicas: 2, " + byCPU), 4, 4, []string{focusfile.NoteScalesOnCPU}},
	} {
		t.Run(name, func(t *testing.T) {
			before, after := read(t, test.scaler+"---"+deployment(test.replicas, "1")), read(t, deployment(test.replicas, "2")+test.scaler)
			d := Compare("", before, after)
			if len(d.Workloads) != 1 {
				t.Fatalf("the change moves %+v", d.Workloads)
			}
			w := d.Workloads[0]
			if w.After.Least != test.least || w.After.Most != test.most {
				t.Errorf("there are %d to %d pods, want %d to %d", w.After.Least, w.After.Most, test.least, test.most)
			}
			if !slices.Equal(w.Notes, test.notes) {
				t.Errorf("the notes are %q, want %q", w.Notes, test.notes)
			}
		})
	}
}

// What a change takes away does not pay for what it adds, so the two never
// stand as one amount.
func TestMoreCPUAndLessMemoryStandApart(t *testing.T) {
	before := read(t, "apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: a}\nspec: {replicas: 2, template: {spec: {containers: [{resources: {requests: {cpu: 1, memory: 4Gi}}}]}}}")
	after := read(t, "apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: a}\nspec: {replicas: 2, template: {spec: {containers: [{resources: {requests: {cpu: 2, memory: 1Gi}}}]}}}")
	if got, want := Compare("", before, after).Sentence(), "the change asks the cluster for 2 vCPU more and 6 GiB less."; got != want {
		t.Errorf("the change reads %q, want %q", got, want)
	}
}

func TestWhatDoesNotRunAllTheTimeStandsApart(t *testing.T) {
	const job = `
apiVersion: batch/v1
kind: CronJob
metadata: {name: nightly}
spec: {jobTemplate: {spec: {parallelism: 8, completions: 4, template: {spec: {containers: [{resources: {requests: {cpu: 2}}}]}}}}}
---
apiVersion: batch/v1
kind: Job
metadata: {generateName: migrate-, annotations: {helm.sh/hook: pre-upgrade}}
spec: {template: {spec: {containers: [{resources: {requests: {cpu: 1}}}]}}}
---
apiVersion: apps/v1
kind: DaemonSet
metadata: {name: logs}
spec: {template: {spec: {containers: [{resources: {requests: {cpu: 50m}}}]}}}
`
	d := Compare("", read(t, ""), read(t, job))
	if got, want := d.Sentence(), "the change asks each node for 0.05 vCPU more."; got != want {
		t.Errorf("the change reads %q, want %q", got, want)
	}
	said := map[string]string{}
	for _, w := range d.Workloads {
		said[w.Name] = w.Cells()[4]
	}
	if said["nightly"] != "8 vCPU while it runs" || said["migrate"] != "1 vCPU while it runs" || said["logs"] != "0.05 vCPU on each node" {
		t.Errorf("the workloads ask for %q", said)
	}
}

// TestAHookCountsWhenTheChartIsDeployed leaves out what Helm runs only when
// someone asks for it.
func TestAHookCountsWhenTheChartIsDeployed(t *testing.T) {
	for hooks, counts := range map[string]bool{
		"pre-install,pre-upgrade": true, "post-upgrade": true, "pre-upgrade, pre-rollback": true, "post-install,test": true,
		"test": false, "test-success": false, "pre-delete": false, "post-delete,pre-rollback": false, "post-rollback": false,
	} {
		d := Compare("", read(t, ""), read(t, "apiVersion: batch/v1\nkind: Job\nmetadata: {name: a, annotations: {helm.sh/hook: \""+hooks+"\"}}\nspec: {template: {spec: {containers: [{resources: {requests: {cpu: 1}}}]}}}"))
		if got := len(d.Workloads) == 1; got != counts {
			t.Errorf("a hook of %s counts: %t, want %t", hooks, got, counts)
		}
	}
}

// TestWhatMovesWithoutARequestIsSaid holds two changes that leave the sum where
// it was and move pods that run all the time: a chart that states no requests
// and gets a second pod, and one that gives its StatefulSet another name.
func TestWhatMovesWithoutARequestIsSaid(t *testing.T) {
	set := func(kind, name, replicas, requests string) string {
		return "apiVersion: apps/v1\nkind: " + kind + "\nmetadata: {name: " + name + "}\nspec: {replicas: " + replicas + ", template: {spec: {containers: [{resources: {requests: {" + requests + "}}}]}}}\n"
	}
	for name, sides := range map[string][2]string{
		"a second pod with no requests": {set("Deployment", "agent", "1", ""), set("Deployment", "agent", "2", "")},
		"another name":                  {set("StatefulSet", "db", "1", "cpu: 1"), set("StatefulSet", "db-primary", "1", "cpu: 1")},
	} {
		if got, want := Compare("", read(t, sides[0]), read(t, sides[1])).Sentence(), "the change asks the cluster for as much as before, and moves the pods listed below."; got != want {
			t.Errorf("%s reads %q, want %q", name, got, want)
		}
	}
}

func TestAListAndTheDocumentsBetweenAreRead(t *testing.T) {
	text := "# only a comment\n---\n" + `{"apiVersion": "v1", "kind": "List", "items": [
	{"apiVersion": "v1", "kind": "PersistentVolumeClaim", "metadata": {"name": "p"}, "spec": {"resources": {"requests": {"storage": "10Gi"}}}},
	{"apiVersion": "v1", "kind": "Service", "metadata": {"name": "s"}, "spec": {"type": "LoadBalancer"}}]}` + "\n---\n"
	d := Compare("", read(t, ""), read(t, text))
	lines := d.Lines(func(name string) string { return name })
	if want := []string{"The change also asks for 10 GiB more of volumes and 1 load balancer more. For their price, state the cluster's region under kubernetes in costroid.yml."}; !slices.Equal(lines, want) {
		t.Errorf("the lines are %q, want %q", lines, want)
	}
	for _, text := range []string{"a: 1", "- 1", "kind: Pod", "apiVersion: v1\nkind: Pod\nmetadata: {name: a}\nspec: {containers: 3}"} {
		if _, err := Read([]byte(text)); err == nil {
			t.Errorf("%q reads as manifests", text)
		}
	}
}

func TestAnOperatorsResourceIsNamedAndNotCounted(t *testing.T) {
	const database = "apiVersion: acme.example/v1\nkind: Database\nmetadata: {name: orders}\nspec: {instances: N, resources: {requests: {cpu: 1}}}\n---\napiVersion: acme.example/v1\nkind: Route\nmetadata: {name: r}\nspec: {to: N}\n"
	d := Compare("", read(t, strings.ReplaceAll(database, "N", "1")), read(t, strings.ReplaceAll(database, "N", "2")))
	if want := []focusfile.CustomResource{{WorkloadName: focusfile.WorkloadName{Kind: "Database", Name: "orders"}}}; !slices.Equal(d.Custom, want) {
		t.Errorf("the change names %+v, want %+v", d.Custom, want)
	}
	if got, want := d.Sentence(), "the change does not move what the pods ask for, and moves what is listed below."; got != want {
		t.Errorf("the change reads %q, want %q", got, want)
	}

	var many strings.Builder
	for n := range focusfile.MaxWorkloads + 2 {
		fmt.Fprintf(&many, "---\n%s\n", strings.ReplaceAll(strings.ReplaceAll(database[:strings.Index(database, "---")], "orders", fmt.Sprintf("d%02d", n)), "N", "1"))
	}
	d = Compare("", read(t, ""), read(t, many.String()))
	if line := d.Lines(func(name string) string { return name })[0]; len(d.Custom) != focusfile.MaxWorkloads || d.MoreCustom != 2 || !strings.Contains(line, "Database d09 and 2 more. An operator") {
		t.Errorf("%d are named and %d counted: %s", len(d.Custom), d.MoreCustom, line)
	}
}

func TestAStatefulSetKeepsTheVolumesOfThePodsItLoses(t *testing.T) {
	set := func(replicas, policy string) *Set {
		return read(t, "apiVersion: apps/v1\nkind: StatefulSet\nmetadata: {name: a}\nspec: {replicas: "+replicas+", persistentVolumeClaimRetentionPolicy: {"+policy+"}, template: {spec: {containers: [{}]}}, volumeClaimTemplates: [{spec: {resources: {requests: {storage: 10Gi}}}}]}")
	}
	const drops, shrinks = "whenDeleted: Delete", "whenDeleted: Retain, whenScaled: Delete"
	for name, c := range map[string]struct {
		before, after *Set
		left          int64
	}{
		"fewer pods":                          {set("3", ""), set("1", ""), 30},
		"fewer pods, volumes go with them":    {set("3", ""), set("1", shrinks), 10},
		"fewer pods, volumes go with it":      {set("3", drops), set("1", drops), 30},
		"taken out":                           {set("3", ""), &Set{}, 30},
		"taken out, volumes go with it":       {set("3", drops), &Set{}, 0},
		"taken out, volumes go with its pods": {set("3", shrinks), &Set{}, 30},
		"more pods":                           {set("1", ""), set("3", ""), 30},
	} {
		d := Compare("", c.before, c.after)
		if d.Volumes.After != c.left<<30 {
			t.Errorf("%s: %+v, want %d GiB after it", name, d.Volumes, c.left)
		}
		said, keeps := strings.Join(d.Lines(func(s string) string { return s }), " "), c.left == 30 && name != "more pods"
		if strings.Contains(said, "a loses pods and keeps their volumes, which are billed until someone deletes their claims.") != keeps {
			t.Errorf("%s: the comment says %q", name, said)
		}
	}
}

func FuzzRead(f *testing.F) {
	for _, path := range []string{"testdata/before.yaml", "testdata/after.yaml"} {
		data, err := os.ReadFile(path)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Add([]byte(deployment("", "1e18")))
	f.Add([]byte("apiVersion: v1\nkind: PersistentVolumeClaim\nmetadata: {name: a}\nspec: {resources: {requests: {storage: 1Gi}}}\n---\napiVersion: v1\nkind: Service\nmetadata: {name: a}\nspec: {type: LoadBalancer, ipFamilyPolicy: RequireDualStack}\n"))
	f.Add([]byte(routeOf("Ingress", "a", "tls: [{}]", ofALB+"group.name: b, "+ingressClass+": alb") + routeOf("IngressClass", "alb", "controller: ingress.k8s.aws/alb, parameters: {kind: IngressClassParams, name: a}", "") +
		routeOf("IngressClassParams", "a", "scheme: internal, minimumLoadBalancerCapacity: {capacityUnits: 9}", "")))
	f.Add([]byte(routeOf("Gateway", "a", "gatewayClassName: gke-l7-rilb, listeners: [{port: 80, protocol: HTTP}, {port: 443, protocol: TLS}], addresses: [{}, {}]", "") +
		routeOf("GatewayClass", "a", "controllerName: gateway.k8s.aws/nlb, parametersRef: {kind: LoadBalancerConfiguration, name: a, namespace: b}", "")))
	f.Add([]byte("apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: a}\nspec: {replicas: 2, template: {spec: {containers: [{}], volumes: [{name: b, ephemeral: {volumeClaimTemplate: {spec: {resources: {requests: {storage: 1Gi}}}}}}]}}}\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		set, err := Read(data)
		if err != nil {
			return
		}
		for _, c := range []Cluster{{Region: inFrankfurt, ByRequests: true}, {Region: inGoogles, ByRequests: true}, {Region: inAzures}} {
			billed, err := Billed(c, set, &Set{})
			if err != nil {
				continue // more than one deployment has
			}
			text, err := billed.Marshal()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := plan.Parse(text); err != nil {
				t.Errorf("%s: the plan of what was read is refused: %v\n%s", c.Region, err, text)
			}
		}
		for _, d := range []focusfile.Deployment{Compare("", nil, set), Compare("", set, &Set{})} {
			note, err := json.Marshal(focusfile.ForDeployments(focusfile.DefaultSource, []focusfile.Deployment{d}))
			if err != nil {
				t.Fatal(err)
			}
			if len(note) > focusfile.MaxEstimateNoteBytes {
				t.Skip("a note over the bound is refused where it is read")
			}
			if _, err := focusfile.ParseEstimateNote(note); err != nil {
				t.Errorf("the note of what was read is refused: %v\n%s", err, note)
			}
		}
	})
}
