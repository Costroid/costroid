package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

// manifestsIn writes files into a new directory, and returns it.
func manifestsIn(t *testing.T, files map[string]string) string {
	t.Helper()
	directory := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return directory
}

func podAsking(cpu string) string {
	return "apiVersion: v1\nkind: Pod\nmetadata: {name: web}\nspec: {containers: [{resources: {requests: {cpu: " + cpu + "}}}]}\n"
}

func TestInfraManifestsSaysWhatAChangeAsksFor(t *testing.T) {
	chart := filepath.Join("..", "..", "internal", "infra", "manifests", "testdata")
	code, stdout, stderr := execute(t, "infra", "manifests", "--before", filepath.Join(chart, "before.yaml"), "--after", filepath.Join(chart, "after.yaml"))
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{
		"Kubernetes: the change asks the cluster for 4.5 vCPU and 9.75 GiB more, and for 6.5 vCPU and 13.75 GiB more when it is scaled out.\n",
		"Deployment shop  2 to 10    0.25 vCPU, 512 MiB  0.5 vCPU, 1 GiB",
		"The change also asks for 200 GiB more of volumes. For their price, state the cluster's region under kubernetes in costroid.yml.\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("the output does not hold %q:\n%s", want, stdout)
		}
	}
}

// The note carries the answer to the comment, and the rows hold nothing of it.
func TestInfraManifestsLeavesTheNoteTheCommentReads(t *testing.T) {
	before := manifestsIn(t, map[string]string{"production.yaml": podAsking("1"), "staging.yaml": podAsking("1"), "gone.yaml": podAsking("1")})
	after := manifestsIn(t, map[string]string{"production.yaml": podAsking("3"), "staging.yaml": podAsking("1"), "preview.yml": podAsking("2"), "notes.txt": "read by nobody"})
	rows := filepath.Join(t.TempDir(), "rows.jsonl")
	code, _, stderr := execute(t, "infra", "manifests", "--before", before, "--after", after, "--out", rows)
	if code != 125 || !strings.Contains(stderr, "gone.yaml are not there") {
		t.Errorf("exit %d for a deployment the change does not render: %s", code, stderr)
	}
	if data, err := os.ReadFile(rows); err != nil || len(data) > 0 {
		t.Errorf("the rows are %q, %v", data, err)
	}
	_, comment, warned := execute(t, "report", "--preview", "--rows", rows)
	for _, want := range []string{
		"**Kubernetes: the change moves what the pods of 2 deployments ask for. The manifests of 1 more could not be read.**",
		"Kubernetes, `production`: the change asks the cluster for 2 vCPU more.",
		"Kubernetes, `preview`: the change asks the cluster for 2 vCPU more. There were no manifests before it to compare with, so all of it counts as new.",
		"Kubernetes, `gone`: the manifests of this commit could not be read, as the job log says.",
		"Kubernetes: the change does not move what the pods of `staging` ask for.",
	} {
		if !strings.Contains(comment, want) {
			t.Errorf("the comment does not say %q:\n%s%s", want, comment, warned)
		}
	}
}

func TestInfraManifestsRefusesWhatItCannotRead(t *testing.T) {
	good := filepath.Join(manifestsIn(t, map[string]string{"a.yaml": podAsking("1")}), "a.yaml")
	for name, test := range map[string]struct {
		args []string
		code int
		says string
	}{
		"no side":            {[]string{"--after", good}, 2, "needs --before and --after"},
		"an argument":        {[]string{"--before", good, "--after", good, "more"}, 2, `was given "more"`},
		"a named directory":  {[]string{"--before", filepath.Dir(good), "--after", filepath.Dir(good), "--project", "a"}, 2, "--project names one deployment"},
		"a file to a folder": {[]string{"--before", good, "--after", filepath.Dir(good)}, 2, "are a file and a directory"},
		"no file":            {[]string{"--before", good, "--after", good + ".not"}, 125, "are not there: the step that renders them failed"},
		"an empty directory": {[]string{"--before", t.TempDir(), "--after", t.TempDir()}, 125, "holds no manifests"},
		"a chart":            {[]string{"--before", t.TempDir(), "--after", manifestsIn(t, map[string]string{"Chart.yaml": "name: a"})}, 125, "save what helm template "},
		"another file":       {[]string{"--before", good, "--after", filepath.Join(manifestsIn(t, map[string]string{"v.yaml": "replicas: 3"}), "v.yaml")}, 125, "no Kubernetes object"},
	} {
		t.Run(name, func(t *testing.T) {
			code, _, stderr := execute(t, append([]string{"infra", "manifests"}, test.args...)...)
			if code != test.code || !strings.Contains(stderr, test.says) {
				t.Errorf("exit %d and %q, want %d and %q", code, stderr, test.code, test.says)
			}
		})
	}
}

// TestInfraManifestsHasTheEstimatePriceWhatIsBilledApart goes from the chart to
// the comment: the change asks for 200 GiB more, and its price is in the
// month's.
func TestInfraManifestsHasTheEstimatePriceWhatIsBilledApart(t *testing.T) {
	bundle := estimatetest.Bundle(t)
	chart, err := filepath.Abs(filepath.Join("..", "..", "internal", "infra", "manifests", "testdata"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	writeFile(t, "costroid.yml", "kubernetes:\n  - region: eu-central-1\n")
	sides := []string{"infra", "manifests", "--before", filepath.Join(chart, "before.yaml"), "--after", filepath.Join(chart, "after.yaml"), "--billed", "billed"}
	done(t, append(sides, "--out", "rows.jsonl")...)
	done(t, "infra", "estimate", "--plan", "billed", "--prices", bundle, "--at", "2026-12-15T12:00:00Z", "--out", "rows.jsonl")
	comment, _ := previewed(t, "rows.jsonl")
	for _, want := range []string{
		"The change also asks for 200 GiB more of volumes. The estimate prices them.",
		// Two volumes of 100 GiB at USD 0.08 for a GB-month.
		"The change adds USD 16.00 a month.", "| `PersistentVolumeClaim data-db-1` |", "| `PersistentVolumeClaim data-db-2` |",
	} {
		if !strings.Contains(comment, want) {
			t.Errorf("the comment does not say %q:\n%s", want, comment)
		}
	}

	if code, _, stderr := execute(t, sides...); code != 125 || !strings.Contains(stderr, "--billed names billed, which holds files already") {
		t.Errorf("a directory with a plan in it: exit %d: %s", code, stderr)
	}
	sides[len(sides)-1] = "again"
	writeFile(t, "costroid.yml", "kubernetes:\n  - region: frankfurt\n    billed_by: requests\n")
	rows := filepath.Join(t.TempDir(), "rows.jsonl")
	if code, _, stderr := execute(t, append(sides, "--out", rows)...); code != 125 || !strings.Contains(stderr, "the clusters in costroid.yml could not be read, so nothing is priced: /kubernetes/0/region: ") {
		t.Errorf("a cluster that cannot be read: exit %d: %s", code, stderr)
	}
	if note, err := os.ReadFile(estimateNotePath(rows)); err != nil || !strings.Contains(string(note), `"kind":"StatefulSet"`) {
		t.Errorf("what the pods ask for is lost with it: %v: %s", err, note)
	}
	writeFile(t, "costroid.yml", "comment: {show_cost: true}\n")
	if code, _, stderr := execute(t, sides...); code != 0 || !strings.Contains(stderr, "costroid.yml states no cluster under kubernetes, so volumes and load balancers are not priced") {
		t.Errorf("no cluster: exit %d: %s", code, stderr)
	}
	if _, err := os.Stat("again"); err == nil {
		t.Error("no cluster, and there is a plan")
	}
}
