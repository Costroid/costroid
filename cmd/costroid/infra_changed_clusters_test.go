package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
)

// bothSides is a repository of two plans and a cluster that Flux syncs, with a
// chart that Terraform installs too.
func bothSides(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for file, text := range map[string]string{
		"terraform/live/main.tf": vpc + "resource \"helm_release\" \"shop\" {\n  chart = \"../../charts/shop\"\n}\n", "terraform/live/policy.json": "{}",
		"terraform/dns/main.tf": vpc, "terraform/dns/cluster/kustomization.yaml": "", "charts/shop/Chart.yaml": "", "clusters/live/apps.yaml": "",
	} {
		writeFile(t, filepath.Join(root, filepath.FromSlash(file)), text)
	}
	return root
}

// TestTheSideAChangeReaches changes one file at a time, in a repository that
// deploys with Terraform and to a cluster.
func TestTheSideAChangeReaches(t *testing.T) {
	const list = "- directory: terraform/live\n- directory: terraform/dns\n"
	const lines = "# old helm template old terraform/live\nlive costroid infra flux clusters/live\nshop helm template shop ./charts/shop --values=terraform/dns/shop.json\n"
	const workflow = ".github/workflows/costroid.yml"
	t.Chdir(bothSides(t))
	for file, want := range map[string]struct {
		plans      string
		kubernetes bool
	}{
		"terraform/live/main.tf":                    {"terraform/live", false},
		"terraform/live/policy.json":                {"terraform/live", false},
		"terraform/live/.terraform.lock.hcl":        {"terraform/live", false},
		"modules/net/variables.tf":                  {"", false},
		"clusters/live/apps.yaml":                   {"", true},
		"apps/shop/deployment.yaml":                 {"", true},
		"apps/shop/config.properties":               {"", true},
		"charts/shop/templates/_helpers.tpl":        {"terraform/live", true},
		"terraform/dns/shop.json":                   {"terraform/dns", true},
		"terraform/dns/values.yaml":                 {"terraform/dns", true},
		"terraform/dns/cluster/patches/memory.json": {"terraform/dns", true},
		".github/workflows/test.yml":                {"", false},
		workflow:                                    {"terraform/dns, terraform/live", true},
		"costroid.yml":                              {"terraform/dns, terraform/live", true},
	} {
		variables := filepath.Join(t.TempDir(), "changed")
		rows := filepath.Join(t.TempDir(), "rows.jsonl")
		plans, said := changedPlans(t, list, []string{"--deployments", writeTemp(t, "deployments", lines), "--workflow", workflow, "--variables", variables, "--out", rows}, file)
		slices.Sort(plans)
		if got := strings.Join(plans, ", "); got != want.plans {
			t.Errorf("%s reaches %q, want %q", file, got, want.plans)
		}
		if _, err := filepath.EvalSymlinks(filepath.Join(variables, "kubernetes.sh")); (err == nil) != want.kubernetes {
			t.Errorf("%s: kubernetes.sh: %v, want it %v: %s", file, err, want.kubernetes, said)
		}
		note, err := focusfile.ParseEstimateNote([]byte(readFile(t, strings.TrimSuffix(rows, "jsonl")+"infrastructure.json")))
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		left := focusfile.Unchanged{Plans: 2 - len(plans), Kubernetes: !want.kubernetes}
		if note.Unchanged == nil && left != (focusfile.Unchanged{}) || note.Unchanged != nil && *note.Unchanged != left {
			t.Errorf("%s leaves out %+v, want %+v", file, note.Unchanged, left)
		}
	}
	// The other flags stand without the deployments, and those need a place.
	if plans, _ := changedPlans(t, list, nil, workflow, "costroid.yml"); len(plans) != 0 {
		t.Errorf("without --workflow its change reaches %q", plans)
	}
	if code, _, stderr := execute(t, "infra", "changed", "--plans", "a", "--files", "b", "--deployments", "c"); code != exitUsage || !strings.Contains(strings.Join(strings.Fields(stderr), " "), "--deployments needs --variables") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

// TestAPlanAtTheRootHoldsNoCluster has Terraform at the root, whose directory
// holds the whole repository.
func TestAPlanAtTheRootHoldsNoCluster(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "main.tf"), vpc)
	plans := []listedPlan{{"directory": "."}}
	for file, want := range map[string]bool{"main.tf": false, "Makefile": false, "k8s/base/app.env": true, "k8s/base/app.yaml": true} {
		if got := deploymentsChanged(root, plans, []string{"kubectl kustomize k8s/live"}, []string{file}); got != want {
			t.Errorf("%s: %v, want %v", file, got, want)
		}
	}
}

// TestAMatrixOfAPipelineRunsWhole has twelve plans in a file for Azure
// Pipelines, which cannot start one of them alone.
func TestAMatrixOfAPipelineRunsWhole(t *testing.T) {
	root, matrix := t.TempDir(), ""
	for i := range 12 {
		writeFile(t, filepath.Join(root, fmt.Sprint("p", i), "main.tf"), vpc)
		matrix += fmt.Sprintf("        p%d: {TF_DIRECTORY: p%d, COSTROID_PROJECT: p%d}\n", i, i, i)
	}
	t.Chdir(root)
	list := "jobs:\n  - job: changed\n  - job: plan\n    strategy:\n      matrix:\n" + matrix
	for file, want := range map[string]int{"p3/main.tf": 12, "web/deploy.yaml": 0} {
		rows := filepath.Join(t.TempDir(), "rows.jsonl")
		plans, said := changedPlans(t, list, []string{"--out", rows}, file)
		note, err := focusfile.ParseEstimateNote([]byte(readFile(t, strings.TrimSuffix(rows, "jsonl")+"infrastructure.json")))
		if err != nil || len(plans) != want || (note.Unchanged == nil) != (want == 12) || strings.Contains(said, "a run makes") {
			t.Errorf("%s reaches %d plans, want %d, with the note %+v (%v): %s", file, len(plans), want, note, err, said)
		}
	}
}
