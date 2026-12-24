package comment

import (
	"fmt"
	"os"
	"path/filepath"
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
// one deployment, one the change leaves alone, a new one, several of which one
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
	return map[string]Input{
		"kubernetes":           of(none, chart(t, "", "before.yaml", "after.yaml")),
		"kubernetes-unchanged": of(none, chart(t, "", "after.yaml", "after.yaml")),
		"kubernetes-new":       of(none, chart(t, "production", "", "after.yaml")),
		"kubernetes-several": of(none, chart(t, "production", "before.yaml", "after.yaml"), chart(t, "staging", "after.yaml", "before.yaml"),
			chart(t, "sandbox", "after.yaml", "after.yaml"), focusfile.Deployment{Name: "preview", Unread: true}),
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
		"kubernetes-several":         "Kubernetes: the change moves what the pods of 2 deployments ask for. The manifests of 1 more could not be read.",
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
		if beside := strings.Contains(name, "beside"); beside != strings.Contains(visiblePart(body), "Kubernetes, `production`: "+asked) {
			if beside || name != "kubernetes-several" {
				t.Errorf("%s: the comment reads\n%s", name, body)
			}
		}
		if strings.Contains(body, "kept-out-of-every-output") {
			t.Errorf("%s: the comment holds a secret", name)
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
