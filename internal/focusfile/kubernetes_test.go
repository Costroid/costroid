package focusfile

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func asks(cpu, memory int64) Requests { return Requests{CPU: cpu, Memory: memory << 20} }

func change(before, after Requests) RequestChange { return RequestChange{Before: before, After: after} }

func TestADeploymentSaysWhatItsChangeAsksFor(t *testing.T) {
	up := change(asks(1000, 1024), asks(2500, 4096))
	moved := []Workload{{WorkloadName: WorkloadName{Kind: "CronJob", Name: "nightly"}, Runs: RunsAtTimes, After: &Pods{Least: 1, Most: 1, Each: asks(1000, 0)}}}
	// A second pod that states no request, as in a chart that leaves them out.
	silent := []Workload{{WorkloadName: WorkloadName{Kind: "Deployment", Name: "agent"}, Runs: RunsAlways, Before: &Pods{Least: 1, Most: 1}, After: &Pods{Least: 2, Most: 2}}}
	disk := CountChange{Before: 20 << 30, After: 100 << 30}
	for want, d := range map[string]Deployment{
		"the change asks the cluster for 1.5 vCPU and 3 GiB more.":                                                                                                           {Least: up, Most: up},
		"the change asks the cluster for 1.5 vCPU and 3 GiB less.":                                                                                                           {Least: change(up.After, up.Before), Most: change(up.After, up.Before)},
		"the change asks the cluster for 1.5 vCPU more and 1 GiB less.":                                                                                                      {Least: change(asks(0, 1024), asks(1500, 0)), Most: change(asks(0, 1024), asks(1500, 0))},
		"the change asks the cluster for as much as before, and for 1.5 vCPU and 3 GiB more when it is scaled out.":                                                          {Most: up},
		"the change asks the cluster for 1.5 vCPU and 3 GiB more, and for as much as before when it is scaled out.":                                                          {Least: up},
		"the change asks the cluster for 1 nvidia.com/gpu more.":                                                                                                             {Least: change(Requests{}, Requests{Devices: map[string]int64{"nvidia.com/gpu": 1}}), Most: change(Requests{}, Requests{Devices: map[string]int64{"nvidia.com/gpu": 1}})},
		"the change asks the cluster for 1 vendor.example/verify more.":                                                                                                      {Least: change(Requests{}, Requests{Devices: map[string]int64{"www.www.vendor.example/verify": 1}}), Most: change(Requests{}, Requests{Devices: map[string]int64{"www.www.vendor.example/verify": 1}})},
		"the change asks each node for 0.05 vCPU and 100 MiB more.":                                                                                                          {EachNode: change(Requests{}, asks(50, 100))},
		"the change asks the cluster for 1.5 vCPU and 3 GiB more. It asks each node for 0.05 vCPU less.":                                                                     {Least: up, Most: up, EachNode: change(asks(50, 0), Requests{})},
		"the change moves only pods that do not run all the time.":                                                                                                           {Workloads: moved},
		"the change does not move what the pods ask for.":                                                                                                                    {},
		"the manifests of this commit could not be read, as the job log says.":                                                                                               {Unread: true},
		"the change does not move what the pods ask for, and moves what is listed below.":                                                                                    {Custom: []CustomResource{{WorkloadName: WorkloadName{Kind: "Database", Name: "orders"}}}},
		"the change asks for 1 load balancer more, and for as much CPU and memory as before.":                                                                                {LoadBalancers: CountChange{After: 1}},
		"the change asks for 80 GiB more of volumes, and for as much CPU and memory as before.":                                                                              {Volumes: disk, Workloads: silent},
		"the change moves only pods that do not run all the time, and asks for 80 GiB more of volumes.":                                                                      {Volumes: disk, Workloads: moved},
		"the change asks the cluster for as much as before, and moves the pods listed below.":                                                                                {Workloads: append(silent, moved...)},
		"the change asks the cluster for as much as before, and moves the pods listed below. There were no manifests before it to compare with, so all of it counts as new.": {New: true, Workloads: moved, More: 1},
		"the change asks the cluster for 1.5 vCPU and 3 GiB less. Its command prints nothing after the change. If it only moved to another file, correct its line in DEPLOYMENTS and this figure goes away.": {Gone: true, Least: change(up.After, up.Before), Most: change(up.After, up.Before), More: 1},
		"the change asks the cluster for under 0.001 MiB more.":                                                                                   {Least: change(Requests{}, Requests{Memory: 1}), Most: change(Requests{}, Requests{Memory: 1})},
		"the change asks the cluster for 1.5 vCPU and 3 GiB more. There were no manifests before it to compare with, so all of it counts as new.": {New: true, Least: up, Most: up, More: 1},
	} {
		if got := d.Sentence(); got != want {
			t.Errorf("the deployment says %q, want %q", got, want)
		}
	}
	if got, want := (Deployment{Gone: true}).Sentence(), (Deployment{}).Sentence(); got != want {
		t.Errorf("one that asked for nothing and goes says %q, want %q", got, want)
	}
}

func TestTheLinesBesideTheTableSayWhatItLeavesOut(t *testing.T) {
	up := change(Requests{}, asks(1000, 0))
	d := Deployment{
		Least: up, Most: up, More: 2, Volumes: CountChange{Before: 300 << 30, After: 100 << 30}, LoadBalancers: CountChange{Before: 2},
		Workloads: []Workload{{WorkloadName: WorkloadName{Kind: "Deployment", Namespace: "web", Name: "shop"}, Runs: RunsAlways, After: &Pods{}, Notes: []string{NoteNoCount}}},
		Custom:    []CustomResource{{WorkloadName: WorkloadName{Kind: "Database", Name: "orders"}}, {WorkloadName: WorkloadName{Kind: "Queue", Name: "mail"}}},
	}
	want := []string{
		"The change moves 2 more, which this table leaves out.",
		"<web/shop> states no number of pods and is counted as one. Something outside these manifests may scale it.",
		"The change also moves Database <orders> and Queue <mail>. An operator makes the pods of such a resource, so what they ask for is not in this count.",
		"The change also asks for 200 GiB less of volumes and 2 load balancers fewer. For their price, state the cluster's region under <kubernetes> in <costroid.yml>.",
	}
	if got := d.Lines(func(name string) string { return "<" + name + ">" }); !reflect.DeepEqual(got, want) {
		t.Errorf("the lines are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestWhatHasNoRoomIsCounted(t *testing.T) {
	d := Deployment{More: 1, MoreNotRead: 1}
	want := []string{
		"The change moves 1 workload, more than this comment has room to name.",
		"1 release was rendered without values that this check did not read. The log of the job that rendered it names them.",
	}
	for range 2 {
		if got := d.Lines(noCode); !slices.Equal(got, want) || !d.Moves() {
			t.Errorf("the lines are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		d = Deployment{More: 3, MoreNotRead: 2}
		want = []string{
			"The change moves 3 workloads, more than this comment has room to name.",
			"2 releases were rendered without values that this check did not read. The log of the job that rendered them names each.",
		}
	}
}

func TestTheNoteOfClustersReadsBackAsItWasWritten(t *testing.T) {
	name := strings.Repeat("a", 60)
	var workloads []Workload
	for n := range MaxWorkloads {
		pods := Pods{Least: 1, Most: 2, Each: Requests{CPU: 1, Memory: 1 << 40, Devices: map[string]int64{"nvidia.com/gpu": 1}}}
		workloads = append(workloads, Workload{
			WorkloadName: WorkloadName{Kind: "Deployment", Namespace: name, Name: fmt.Sprint(name, n)}, Runs: RunsAlways, Before: &pods, After: &pods,
			Notes: []string{NoteScalesOnCPU, NoteScalesOnMemory, NoteVertical, NoteNoCount, NoteNoCPURequest, NoteNoMemoryRequest},
		})
	}
	var deployments []Deployment
	for n := range MaxDeployments + 2 {
		deployments = append(deployments, Deployment{Name: fmt.Sprint("production-", n), Workloads: workloads})
	}
	note := ForDeployments(DefaultSource, deployments)
	data, err := json.Marshal(note)
	if err != nil {
		t.Fatal(err)
	}
	read, err := ParseEstimateNote(data)
	if err != nil {
		t.Fatalf("a note of %d bytes: %v", len(data), err)
	}
	if !reflect.DeepEqual(read, note) || read.Kubernetes.More != 2 || len(read.Kubernetes.Deployments) != MaxDeployments {
		t.Errorf("the note reads back as %+v", read)
	}
}

func TestANoteOfClustersOutsideItsFormIsRefused(t *testing.T) {
	const one = `{"estimate": "left_out", "source": "infrastructure", "kubernetes": {"deployments": [%s]}}`
	workload := func(text string) string { return `{"workloads": [` + text + `]}` }
	for _, deployment := range []string{
		"",
		`{"name": "a\nb"}`,
		`{"new": true, "gone": true}`,
		`{"least": {"after": {"cpu_millis": -1}}}`,
		`{"least": {"after": {"memory_bytes": 9223372036854775807}}}`,
		`{"least": {"after": {"devices": {"[x](https://a.example)": 1}}}}`,
		`{"volume_bytes": {"after": -1}}`,
		`{"custom_resources": [{"kind": "Data|base", "name": "a"}]}`,
		workload(`{"kind": "Pod", "name": "a", "runs": "always"}`),
		workload(`{"kind": "Pod", "name": "a", "runs": "sometimes", "after": {}}`),
		`{"values_not_read": [{"kind": "HelmRelease", "name": "a"}]}`,
		`{"values_not_read": [{"kind": "HelmRelease", "name": "a", "values_from": [{"type": "object", "name": "b"}]}]}`,
		`{"values_not_read": [{"kind": "HelmRelease", "name": "a", "values_from": [{"type": "secret_store", "name": "vault://kv/a"}]}]}`,
		`{"values_not_read": [{"kind": "HelmRelease", "name": "a", "values_from": [{"type": "variable", "name": "A=b"}]}]}`,
		`{"values_not_read": [{"kind": "HelmRelease", "name": "a", "values_from": [{"type": "encrypted_file", "name": "b"}]}]}`,
		`{"values_not_read": [{"kind": "HelmRelease", "name": "a", "values_from": [{"type": "operator"}]}]}`,
		`{"values_not_read": [{"kind": "HelmRelease", "name": "a", "values_from": [` + strings.Repeat(`{"type": "encrypted_file"},`, MaxNotRead) + `{"type": "encrypted_file"}]}]}`,
		`{"values_not_read_omitted": -1}`,
		workload("{\"kind\": \"Pod\", \"name\": \"`a`\", \"runs\": \"always\", \"after\": {}}"),
		workload(`{"kind": "Pod", "name": "a", "runs": "always", "after": {"least": 2, "most": 1}}`),
		workload(`{"kind": "Pod", "name": "a", "runs": "always", "after": {}, "notes": ["**look here**"]}`),
	} {
		if _, err := ParseEstimateNote(fmt.Appendf(nil, one, deployment)); err == nil {
			t.Errorf("the note takes the deployment %s", deployment)
		}
	}
	if _, err := ParseEstimateNote(fmt.Appendf(nil, one, workload(`{"kind": "Pod", "name": "a", "runs": "always", "after": {}}`))); err != nil {
		t.Errorf("a note in its form is refused: %v", err)
	}
}

func TestTwoNotesOfClustersKeepEachDeploymentOnce(t *testing.T) {
	named := func(names ...string) EstimateNote {
		var all []Deployment
		for _, name := range names {
			all = append(all, Deployment{Name: name, Unchanged: len(names)})
		}
		return ForDeployments(DefaultSource, all)
	}
	both := named("staging", "production").With(named("production"))
	var got []string
	for _, d := range both.Kubernetes.Deployments {
		got = append(got, fmt.Sprint(d.Name, " ", d.Unchanged))
	}
	if want := []string{"staging 2", "production 1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the note names %q, want %q", got, want)
	}
	failed := NotAvailable(DefaultSource)
	for _, both := range []EstimateNote{failed.With(named("a")), named("a").With(failed)} {
		data, err := json.Marshal(both)
		if err != nil {
			t.Fatal(err)
		}
		if read, err := ParseEstimateNote(data); err != nil || !read.Failed() || read.Kubernetes == nil {
			t.Errorf("a failed estimate and a cluster join as %s, %v", data, err)
		}
	}
	// A note of manifests is of no plan, so it leaves the kind of the plan's file.
	changes := EstimateNote{Estimate: partsLeftOut, Source: DefaultSource, Plan: PlanChangeSet}
	for _, both := range []EstimateNote{changes.With(named("a")), named("a").With(changes)} {
		if both.Plan != PlanChangeSet || both.Kubernetes == nil {
			t.Errorf("a change set and a cluster join as %+v", both)
		}
	}
}

// TestThePriceOfADeploymentIsNamedWhereItIs says that the estimate prices the
// pods too only where the cloud bills them by their requests, and then nothing
// of nodes.
func TestThePriceOfADeploymentIsNamedWhereItIs(t *testing.T) {
	d := Deployment{Volumes: CountChange{After: 10 << 30}, Least: RequestChange{After: Requests{CPU: 500}}}
	for priced, want := range map[string]string{
		"":              "The change also asks for 10 GiB more of volumes. For their price, state the cluster's region under kubernetes in costroid.yml.",
		PricedApart:     "The change also asks for 10 GiB more of volumes. The estimate prices them.",
		PricedPods:      "The change also asks for 10 GiB more of volumes. The estimate prices them.\nThe cloud bills these pods by what they ask for, so the estimate holds them.",
		NotAsked:        "The change also asks for 10 GiB more of volumes. For their price, write their plan with --billed and run costroid infra estimate on it.",
		NotAskedPods:    "The change also asks for 10 GiB more of volumes. For their price, write their plan with --billed and run costroid infra estimate on it.\nThe cloud bills these pods by what they ask for, so that plan holds them too.",
		Unavailable:     "The change also asks for 10 GiB more of volumes. There is no price for them this time.",
		UnavailablePods: "The change also asks for 10 GiB more of volumes. There is no price for them this time.\nThe cloud bills these pods by what they ask for. There is no price for them this time.",
		PricedByNobody:  "The change also asks for 10 GiB more of volumes.",
	} {
		d.Priced = priced
		if got := strings.Join(d.Lines(func(name string) string { return name }), "\n"); got != want || d.MovesNodes() == strings.HasSuffix(priced, "pods_too") {
			t.Errorf("priced %q: %q, and moves nodes %t", priced, got, d.MovesNodes())
		}
		if err := (Kubernetes{Deployments: []Deployment{d}}).Check(); err != nil {
			t.Error(err)
		}
	}
	for before, want := range map[string]string{PricedApart: Unavailable, PricedPods: UnavailablePods, NotAsked: NotAsked, PricedByNobody: PricedByNobody, "": ""} {
		if got := (Deployment{Priced: before}).NotEstimated().Priced; got != want {
			t.Errorf("priced %q, with no estimate: %q, want %q", before, got, want)
		}
	}
	d.Priced, d.Volumes = NotAskedPods, CountChange{}
	if got := d.Lines(noCode); len(got) != 1 || got[0] != "The cloud bills these pods by what they ask for. For their price, write their plan with --billed and run costroid infra estimate on it." {
		t.Errorf("pods alone, not priced: %q", got)
	}
	d = Deployment{Volumes: CountChange{After: 10 << 30}, LoadBalancers: CountChange{After: 1}}
	const cure = " State the disk of the cluster's default class as default under storage_classes in costroid.yml."
	for _, c := range []struct {
		priced, says string
		left         NotPriced
		open         bool
	}{
		{PricedApart, "The estimate leaves them out, because the volume claims name no storage class." + cure, NotPriced{Of: NotPricedAll, NoDefaultClass: true}, true},
		{PricedPods, "The estimate leaves out the volume claims that name no storage class." + cure, NotPriced{Of: NotPricedPart, NoDefaultClass: true}, true},
		{PricedApart, "The estimate leaves them out, and the job log says why.", NotPriced{Of: NotPricedAll}, true},
		{PricedApart, "The estimate leaves out volumes or load balancers that the change moves, and the job log says why.", NotPriced{Of: NotPricedPart}, true},
		{Unavailable, "The estimate leaves them out, because the volume claims name no storage class." + cure, NotPriced{Of: NotPricedAll, NoDefaultClass: true}, false},
		{UnavailablePods, "There is no price for them this time.", NotPriced{Of: NotPricedPart, NoDefaultClass: true}, false},
	} {
		d.Priced, d.NotPriced = c.priced, c.left
		if got, want := d.Lines(noCode)[0], "The change also asks for 10 GiB more of volumes and 1 load balancer more. "+c.says; got != want {
			t.Errorf("%s, %+v: %q, want %q", c.priced, c.left, got, want)
		}
		of := "volumes or load balancers"
		if c.left.NoDefaultClass {
			of = "volumes"
		}
		if got := strings.HasSuffix(d.Sentence(), " The estimate leaves out "+of+" that the change moves."); got != c.open {
			t.Errorf("%s, %+v: %q", c.priced, c.left, d.Sentence())
		}
		if err := (Kubernetes{Deployments: []Deployment{d}}).Check(); err != nil {
			t.Error(err)
		}
	}
	for want, moved := range map[string]Deployment{
		"volumes":        {Volumes: CountChange{After: 10 << 30}},
		"load balancers": {LoadBalancers: CountChange{After: 1}},
	} {
		if moved.Priced, moved.NotPriced = PricedApart, (NotPriced{Of: NotPricedPart}); !strings.HasSuffix(moved.Sentence(), " The estimate leaves out "+want+" that the change moves.") {
			t.Errorf("%s alone: %q", want, moved.Sentence())
		}
	}
	for name, c := range map[string]struct {
		d    Deployment
		want NotPriced
	}{
		"no storage class":              {Deployment{Priced: PricedApart, NotPriced: NotPriced{Of: NotPricedAll, NoDefaultClass: true}}, NotPriced{Of: NotPricedAll, NoDefaultClass: true, ConfigKey: "storage_classes.default"}},
		"a part with no storage class":  {Deployment{Priced: PricedPods, NotPriced: NotPriced{Of: NotPricedPart, NoDefaultClass: true}}, NotPriced{Of: NotPricedPart, NoDefaultClass: true, ConfigKey: "storage_classes.default"}},
		"a part that the log explains":  {Deployment{Priced: PricedApart, NotPriced: NotPriced{Of: NotPricedPart}}, NotPriced{Of: NotPricedPart}},
		"all of it, and no estimate":    {Deployment{Priced: UnavailablePods, NotPriced: NotPriced{Of: NotPricedAll}}, NotPriced{Of: NotPricedAll}},
		"a part of a missing estimate":  {Deployment{Priced: Unavailable, NotPriced: NotPriced{Of: NotPricedPart, NoDefaultClass: true}}, NotPriced{}},
		"an estimate nobody asked for":  {Deployment{Priced: NotAsked}, NotPriced{}},
		"what an earlier one left out":  {Deployment{Priced: PricedApart, NotPriced: NotPriced{Of: NotPricedUntold}}, NotPriced{}},
		"no region":                     {Deployment{}, NotPriced{Of: NotPricedAll, ConfigKey: "region"}},
		"an estimate that holds it all": {Deployment{Priced: PricedApart}, NotPriced{}},
	} {
		c.d.Volumes = CountChange{After: 10 << 30}
		held := c.d.ForReport()
		if held.NotPriced != c.want {
			t.Errorf("%s: the report's object holds %+v, want %+v", name, held.NotPriced, c.want)
		}
		if names := strings.Contains(strings.Join(c.d.Lines(noCode), " "), "under kubernetes in costroid.yml") || strings.Contains(strings.Join(c.d.Lines(noCode), " "), "under storage_classes in costroid.yml"); names != (held.NotPriced.ConfigKey != "") {
			t.Errorf("%s: the sentence names a key %t, and the object %q", name, names, held.NotPriced.ConfigKey)
		}
		if err := (Kubernetes{Deployments: []Deployment{held}}).Check(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got := (Deployment{Workloads: []Workload{{WorkloadName: WorkloadName{Kind: "Deployment", Name: "web"}}}}).ForReport().NotPriced; got != (NotPriced{}) {
		t.Errorf("a change that moves nothing billed apart: the report's object holds %+v", got)
	}
	d.NotPriced = NotPriced{Of: NotPricedAll, ConfigKey: "node"}
	if (Kubernetes{Deployments: []Deployment{d}}).Check() == nil {
		t.Error("a note may name any key")
	}
	// What an earlier report asked does not say what its estimate left out.
	d.Priced, d.NotPriced = PricedApart, NotPriced{Of: NotPricedUntold}
	if got := d.Lines(noCode)[0]; got != "The change also asks for 10 GiB more of volumes and 1 load balancer more." || strings.Contains(d.Sentence(), "leaves out") {
		t.Errorf("of an earlier report: %q, %q", got, d.Sentence())
	}
	if d.NotPriced.Of = "most"; (Kubernetes{Deployments: []Deployment{d}}).Check() == nil {
		t.Error("a note may say anything of what is left out")
	}
	d = Deployment{LoadBalancers: CountChange{Before: 2, After: 1}}
	for priced, want := range map[string]string{
		"":          " For its price, state the cluster's region under kubernetes in costroid.yml.",
		PricedApart: " The estimate prices it.",
		NotAsked:    " For its price, write its plan with --billed and run costroid infra estimate on it.",
		Unavailable: " There is no price for it this time.",
	} {
		d.Priced = priced
		if got := d.Lines(noCode); len(got) != 1 || got[0] != "The change also asks for 1 load balancer fewer."+want {
			t.Errorf("one load balancer, priced %q: %q", priced, got)
		}
	}
	d.Priced = "all of it"
	if (Kubernetes{Deployments: []Deployment{d}}).Check() == nil {
		t.Error("a note may say anything of what is priced")
	}
}

// TestWhatAnOperatorRefusesIsSaid reads the sentences on resources of other
// kinds: those that are named, those that are only counted, and those whose
// operator refuses the change.
func TestWhatAnOperatorRefusesIsSaid(t *testing.T) {
	of := func(kind, name, note string) CustomResource {
		return CustomResource{WorkloadName: WorkloadName{Kind: kind, Namespace: "shop", Name: name}, Note: note}
	}
	const (
		refuses = "The operator of RabbitmqCluster `shop/queue` refuses to run fewer pods, so they stay as they are and are not in this count."
		makes   = " An operator makes the pods of such a resource, so what they ask for is not in this count."
	)
	queue, orders := of("RabbitmqCluster", "queue", NoteOperatorRefuses), of("Database", "orders", "")
	for name, c := range map[string]struct {
		d    Deployment
		want []string
	}{
		"one that refuses":        {Deployment{Custom: []CustomResource{queue}}, []string{refuses}},
		"one beside another":      {Deployment{Custom: []CustomResource{orders, queue}}, []string{"The change also moves Database `shop/orders`." + makes, refuses}},
		"one beside counted ones": {Deployment{Custom: []CustomResource{queue}, MoreCustom: 2}, []string{"The change also moves 2 of other kinds." + makes, refuses}},
		"named and counted ones":  {Deployment{Custom: []CustomResource{orders}, MoreCustom: 2}, []string{"The change also moves Database `shop/orders` and 2 more." + makes}},
		"a part of Flux and of helmfile": {Deployment{Custom: []CustomResource{of("HelmRelease", "billing", ""), of("Kustomization", "apps", ""), of("HelmfileRelease", "web", "")}}, []string{
			"The change also moves a part of HelmRelease `shop/billing`, Kustomization `shop/apps` and HelmfileRelease `shop/web` that this check did not read, so what it asks for is not in this count.",
		}},
		"a part of Flux beside another": {Deployment{Custom: []CustomResource{of("ResourceSet", "apps", ""), orders}}, []string{
			"The change also moves Database `shop/orders`." + makes, "The change also moves a part of ResourceSet `shop/apps` that this check did not read, so what it asks for is not in this count.",
		}},
		"counted ones alone": {Deployment{MoreCustom: 2}, []string{"The change also moves 2 of other kinds." + makes}},
	} {
		if got := c.d.Lines(func(name string) string { return "`" + name + "`" }); !slices.Equal(got, c.want) || !c.d.Moves() {
			t.Errorf("%s: it says %q, want %q", name, got, c.want)
		}
		if err := (Kubernetes{Deployments: []Deployment{c.d}}).Check(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	queue.Note = "operator_agrees"
	if (Kubernetes{Deployments: []Deployment{{Custom: []CustomResource{queue}}}}).Check() == nil {
		t.Error("a note may say anything of an operator")
	}
}

// TestTheNoteSaysWhatTheChangeDoesNotReach writes the note, reads it back and
// joins it to another job's.
func TestTheNoteSaysWhatTheChangeDoesNotReach(t *testing.T) {
	for want, left := range map[string]Unchanged{
		"This month leaves out the Kubernetes deployments that the pull request does not change.":                            {Kubernetes: true},
		"This month leaves out 1 Terraform plan that the pull request does not change.":                                      {Plans: 1},
		"This month leaves out the 13 Terraform plans and the Kubernetes deployments that the pull request does not change.": {Plans: 13, Kubernetes: true},
	} {
		if got := left.Sentence("pull request"); got != want {
			t.Errorf("%+v says %q, want %q", left, got, want)
		}
		note := LeftOut(DefaultSource, nil, 0)
		note.Unchanged = &left
		data, err := json.Marshal(note)
		if err != nil {
			t.Fatal(err)
		}
		read, err := ParseEstimateNote(data)
		if err != nil || !reflect.DeepEqual(read, note) {
			t.Errorf("%s reads back as %+v (%v)", data, read, err)
		}
		cluster := ForDeployments(DefaultSource, []Deployment{{Name: "live"}})
		for _, both := range []EstimateNote{note.With(cluster), cluster.With(note)} {
			if both.Unchanged == nil || *both.Unchanged != left || both.Kubernetes == nil {
				t.Errorf("the two notes together are %+v", both)
			}
		}
	}
	for _, left := range []string{`{}`, `{"plans": -1}`, `{"plans": 0, "kubernetes": false}`} {
		if _, err := ParseEstimateNote(fmt.Appendf(nil, `{"estimate": "left_out", "source": "infrastructure", "unchanged": %s}`, left)); err == nil {
			t.Errorf("the note takes %s", left)
		}
	}
}
