package comment

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/manifests"
)

// chart is what the change to one chart, rendered before it and after it, asks
// of the cluster.
func chart(t *testing.T, name, before, after string) focusfile.Deployment {
	t.Helper()
	read := func(file string) *manifests.Set {
		if file == "" {
			return nil
		}
		data, err := os.ReadFile(filepath.Join("..", "infra", "manifests", "testdata", file))
		if err != nil {
			t.Fatal(err)
		}
		set, err := manifests.Read(data)
		if err != nil {
			t.Fatal(err)
		}
		return set
	}
	return manifests.Compare(name, read(before), read(after))
}

// clusterStates are reports of a workflow that renders Kubernetes manifests:
// one deployment, one the change leaves alone, a new one, one that goes, several of which one
// does not read, and one beside an estimate of a plan.
func clusterStates(t *testing.T) map[string]Input {
	t.Helper()
	of := func(input Input, deployments ...focusfile.Deployment) Input {
		note := focusfile.ForDeployments(focusfile.DefaultSource, deployments)
		if input.EstimateNote != nil {
			note = input.EstimateNote.With(note)
		}
		input.EstimateNote = &note
		return input
	}
	none := noAgentStates(t)["no-agent-no-estimate"]
	on := func(d focusfile.Deployment, node focusfile.Node) focusfile.Deployment {
		d.Node = &node
		return d
	}
	m7g := focusfile.Node{Type: "m7g.xlarge", Region: "eu-central-1", CPU: 4000, Memory: 16 << 30, Cost: "148.80", Currency: "USD", Month: "2026-12"}
	// The change adds CPU and takes memory away.
	apart := focusfile.Deployment{Name: "batch", Unchanged: 2,
		Least: focusfile.RequestChange{Before: focusfile.Requests{CPU: 2000, Memory: 16 << 30}, After: focusfile.Requests{CPU: 4000, Memory: 12 << 30}},
		Workloads: []focusfile.Workload{{WorkloadName: focusfile.WorkloadName{Kind: "Deployment", Name: "queue"}, Runs: focusfile.RunsAlways,
			Before: &focusfile.Pods{Least: 2, Most: 2, Each: focusfile.Requests{CPU: 1000, Memory: 8 << 30}},
			After:  &focusfile.Pods{Least: 2, Most: 2, Each: focusfile.Requests{CPU: 2000, Memory: 6 << 30}}}}}
	apart.Most = apart.Least
	alone := of(noAgentStates(t)["no-agent"], chart(t, "production", "before.yaml", "after.yaml"))
	alone.EstimateNote.Unchanged = &focusfile.Unchanged{Plans: 13}
	return map[string]Input{
		"kubernetes-with-no-plan-reached": alone,
		"kubernetes":                      of(none, chart(t, "", "before.yaml", "after.yaml")),
		"kubernetes-unchanged":            of(none, chart(t, "", "after.yaml", "after.yaml")),
		"kubernetes-new":                  of(none, chart(t, "production", "", "after.yaml")),
		"kubernetes-gone":                 of(none, chart(t, "production", "before.yaml", "")),
		"kubernetes-several": of(none, chart(t, "production", "before.yaml", "after.yaml"), chart(t, "staging", "after.yaml", "before.yaml"),
			chart(t, "sandbox", "after.yaml", "after.yaml"), focusfile.Deployment{Name: "preview", Unread: true}),
		"kubernetes-on-a-node":  of(none, on(chart(t, "", "before.yaml", "after.yaml"), m7g)),
		"kubernetes-room-apart": of(none, on(apart, m7g)),
		"kubernetes-on-nodes": of(none, on(chart(t, "ankara", "before.yaml", "after.yaml"), focusfile.Node{CPU: 64_000, Memory: 512 << 30, Cost: "63240", Currency: "TRY", Month: "2026-12", Stated: true}),
			on(chart(t, "frankfurt", "after.yaml", "before.yaml"), m7g), on(apart, focusfile.Node{Type: "Standard_X4", Region: "westeurope", Unpriced: focusfile.NodeUnknown})),
		"kubernetes-beside-a-plan":   of(noAgentStates(t)["no-agent"], chart(t, "production", "before.yaml", "after.yaml")),
		"kubernetes-beside-a-failed": of(noAgentStates(t)["no-agent-plan-failed"], chart(t, "production", "before.yaml", "after.yaml")),
	}
}

func TestAChangeToManifestsOpensTheReport(t *testing.T) {
	const asked = "the change asks the cluster for 4.5 vCPU and 9.75 GiB more, and for 6.5 vCPU and 13.75 GiB more when it is scaled out."
	for name, title := range map[string]string{
		"kubernetes":                 "Kubernetes: " + asked,
		"kubernetes-unchanged":       "Kubernetes: the change does not move what the pods ask for.",
		"kubernetes-new":             "Kubernetes, production: the change asks the cluster for 7 vCPU and 15.125 GiB more, and for 11 vCPU and 23.125 GiB more when it is scaled out.",
		"kubernetes-gone":            "Kubernetes, production: the change asks the cluster for ",
		"kubernetes-several":         "Kubernetes: the change moves what the pods of 2 deployments ask for. The manifests of 1 more could not be read.",
		"kubernetes-on-a-node":       "Kubernetes: the change asks the cluster for 4.5 vCPU and 9.75 GiB more, room worth USD 90.68 to USD 167.40 a month. When it is scaled out, it asks for 6.5 vCPU and 13.75 GiB more, room worth USD 127.88 to USD 241.80 a month.",
		"kubernetes-room-apart":      "Kubernetes, batch: the change asks the cluster for 2 vCPU more and 4 GiB less, room worth USD 74.40 more a month where nodes run out of CPU first and USD 37.20 less where they run out of memory first.",
		"kubernetes-on-nodes":        "Kubernetes: the change moves what the pods of 3 deployments ask for.",
		"kubernetes-beside-a-plan":   "Infrastructure, estimated: ",
		"kubernetes-beside-a-failed": "No infrastructure estimate: the plan ended in an error",
	} {
		input := clusterStates(t)[name]
		if got := VerdictSentence(input); !strings.HasPrefix(got, title) {
			t.Errorf("%s: the title is %q, want %q", name, got, title)
		}
		body, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		if beside := strings.Contains(name, "beside"); beside && !strings.Contains(visiblePart(body), "Kubernetes, `production`: "+asked) {
			t.Errorf("%s: the comment reads\n%s", name, body)
		}
		if gone := "Its command prints nothing after the change."; strings.Contains(visiblePart(body), gone) != (name == "kubernetes-gone") {
			t.Errorf("%s: where the manifests are gone, and there alone, the comment says %q:\n%s", name, gone, body)
		}
		if strings.Contains(body, "kept-out-of-every-output") {
			t.Errorf("%s: the comment holds a secret", name)
		}
	}
}

// TestNoNameInTheManifestsBecomesALink names a deployment and a device as the
// start of a web address, which Markdown turns into a link where it is no code.
func TestNoNameInTheManifestsBecomesALink(t *testing.T) {
	const gpu = "www.vendor.example/verify"
	asked := focusfile.RequestChange{After: focusfile.Requests{Devices: map[string]int64{gpu: 1}}}
	named := focusfile.Deployment{Name: "www.shop.example", Least: asked, Most: asked, EachNode: asked,
		Workloads: []focusfile.Workload{{WorkloadName: focusfile.WorkloadName{Kind: "Deployment", Name: "www.queue.example"}, Runs: focusfile.RunsAlways,
			After: &focusfile.Pods{Least: 1, Most: 1, Each: asked.After}}}}
	for name, deployments := range map[string][]focusfile.Deployment{"one": {named}, "two": {named, chart(t, "staging", "before.yaml", "after.yaml")}} {
		input := noAgentStates(t)["no-agent-no-estimate"]
		note := focusfile.ForDeployments(focusfile.DefaultSource, deployments)
		input.EstimateNote = &note
		body, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(body, "`www.shop.example`") && !strings.Contains(body, "`www.queue.example`") {
			t.Fatalf("%s: the comment names neither the deployment nor its workload:\n%s", name, body)
		}
		for text := range map[string]bool{VerdictSentence(input): true, visiblePart(body): true, body: true} {
			for i, piece := range strings.Split(text, "`") {
				if i%2 == 0 && strings.Contains(piece, "www.") {
					t.Errorf("%s: the report shows www. outside code: %q", name, piece)
				}
			}
		}
	}
}

// A comment that withholds amounts names no worth of the room, in its title, in
// the section or in the check.
func TestTheWorthOfTheRoomIsWithheldWithTheAmounts(t *testing.T) {
	const kept = "The worth of the room is withheld with the amounts."
	for _, name := range []string{"kubernetes-on-a-node", "kubernetes-room-apart", "kubernetes-on-nodes"} {
		input := withheld(clusterStates(t)[name])
		body, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		check, err := Check(input)
		if err != nil {
			t.Fatal(err)
		}
		for _, text := range []string{check.Title, check.Summary, body} {
			if strings.Contains(text, "room worth") || strings.Contains(text, "148.80") || strings.Contains(text, "63,240") {
				t.Errorf("%s: withheld, it reads\n%s", name, text)
			}
		}
		if !strings.Contains(body, kept) || strings.Contains(body, "state a node of the cluster") {
			t.Errorf("%s: the comment does not say that the worth is withheld:\n%s", name, body)
		}
	}
}

// Beside an estimate that failed, no line says that it prices the volumes.
func TestNoLineNamesAnEstimateThatIsNotThere(t *testing.T) {
	const there, gone = "The estimate prices them.", "There is no price for them this time."
	states := clusterStates(t)
	for name, want := range map[string]string{"kubernetes-beside-a-failed": gone, "kubernetes-beside-a-plan": there} {
		input := states[name]
		note, asked := *input.EstimateNote, *input.EstimateNote.Kubernetes
		asked.Deployments = slices.Clone(asked.Deployments)
		asked.Deployments[0].Priced = focusfile.PricedApart
		note.Kubernetes, input.EstimateNote = &asked, &note
		if body := commentWithLifetimeOf(t, input); strings.Contains(body, there) != (want == there) || strings.Contains(body, gone) != (want == gone) {
			t.Errorf("%s: the comment does not say %q:\n%s", name, want, body)
		}
		note.Estimate, note.Reason = focusfile.NotAvailable("").Estimate, focusfile.ReasonPricesNotBuilt
		if body := commentWithLifetimeOf(t, input); !strings.Contains(body, gone) {
			t.Errorf("%s: an estimate failed that names no project, and the comment does not say %q", name, gone)
		}
		if name == "kubernetes-beside-a-plan" {
			input.Ledger.Infrastructure.Projects = []string{"network", "production"}
			if body := commentWithLifetimeOf(t, input); !strings.Contains(body, there) {
				t.Errorf("%s: the deployment has a row, and the comment does not say %q", name, there)
			}
		}
		note.Projects = []focusfile.MissingProject{{Project: "production", Reason: focusfile.ReasonPricesNotBuilt}}
		if body := commentWithLifetimeOf(t, input); !strings.Contains(body, gone) {
			t.Errorf("%s: the project is missing, and the comment does not say %q", name, gone)
		}
	}
}

// A comment past the host's limit gives up the last workloads, and counts them.
func TestALongTableOfWorkloadsIsCut(t *testing.T) {
	input := clusterStates(t)["kubernetes-several"]
	if !input.cutCluster() {
		t.Fatal("nothing was cut")
	}
	cut := input.EstimateNote.Kubernetes.Deployments[0]
	if len(cut.Workloads) != 1 || cut.More != 1 {
		t.Errorf("the first deployment names %d workloads and counts %d", len(cut.Workloads), cut.More)
	}
	for range 5 {
		input.cutCluster()
	}
	if input.cutCluster() {
		t.Error("the last workload of a deployment was cut")
	}
	views, _ := input.clusterViews()
	if got := fmt.Sprint(views[0].Lines); !strings.Contains(got, "The change moves 1 more, which this table leaves out.") {
		t.Errorf("the section says %s", got)
	}
}
