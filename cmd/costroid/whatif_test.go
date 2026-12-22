package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/docstest"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

// TestAWhatIfIsEstimatedAsAPlanIs prices the result of Azure's what-if from
// the command to the pull request comment, and writes its usage file. The
// lines on standard error say what the result leaves out.
func TestAWhatIfIsEstimatedAsAPlanIs(t *testing.T) {
	inPullRequest(t)
	bundle := estimatetest.Bundle(t)
	group, subscription := goldenPlan(t, "az-whatif-group"), goldenPlan(t, "az-whatif-subscription")
	at := []string{"--prices", bundle, "--at", "2026-12-15T12:00:00Z"}

	code, stdout, stderr := execute(t, append([]string{"infra", "estimate", "--plan", subscription}, at...)...)
	for _, want := range []string{
		"costroid: warning: what-if gave 1 warning (NestedDeploymentShortCircuited), so it may leave out resources of the deployment, and the estimate covers only what it lists. The what-if result says which\n",
		"costroid: Microsoft.Resources/deployments.network is not priced: what-if does not list the resources of this nested deployment, so none of them is in the estimate\n",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("standard error lacks %q:\n%s", want, stderr)
		}
	}
	if code != 0 || !strings.Contains(stdout, "shop-eu/Microsoft.Web/serverfarms/shop-plan") || strings.Contains(stderr, "the plan is not complete") {
		t.Errorf("exit %d:\n%s%s", code, stdout, stderr)
	}

	rows := agentRows(t)
	code, _, stderr = execute(t, append([]string{"infra", "estimate", "--plan", group, "--out", rows}, at...)...)
	if want := "costroid: note: 1 resource is in the what-if result and not in the deployment, so not in the estimate. What-if also says so of what is past its limits on nested templates\n"; code != 0 || !strings.Contains(stderr, want) {
		t.Errorf("exit %d, no %q in\n%s", code, want, stderr)
	}
	code, stdout, stderr = execute(t, "report", "--rows", rows, "--preview")
	if code != 0 || !strings.Contains(stdout, "Microsoft.Web/serverfarms.plan") || strings.Contains(stdout+stderr, "/subscriptions/") {
		t.Errorf("exit %d:\n%s%s", code, stdout, stderr)
	}

	t.Chdir(t.TempDir())
	if code, _, stderr = execute(t, "infra", "usage", "--plan", group, "--prices", bundle); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	usage := readFile(t, "costroid-usage.yaml")
	if !strings.Contains(usage, "\n  \"Microsoft.Web/serverfarms.plan\":\n") {
		t.Errorf("the usage file names no App Service plan:\n%s", usage)
	}
	if code, _, stderr = execute(t, append([]string{"infra", "estimate", "--plan", group}, at...)...); code != 0 {
		t.Errorf("the usage file is not read back: exit %d: %s", code, stderr)
	}
}

// TestAzuresOwnTypesAreKeysOfTheUsageFile states values by the types a Bicep
// file names, and mistakes one key.
func TestAzuresOwnTypesAreKeysOfTheUsageFile(t *testing.T) {
	group := goldenPlan(t, "az-whatif-group")
	bundle := estimatetest.Bundle(t)
	t.Chdir(t.TempDir())
	args := []string{"infra", "estimate", "--plan", group, "--prices", bundle, "--at", "2026-12-15T12:00:00Z"}
	file := func(entry string) {
		t.Helper()
		if err := os.WriteFile("costroid-usage.yaml", []byte("version: 1\nresources:\n"+entry), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	file("  Microsoft.Web/serverfarms:\n    internet_egress_gb: 300\n")
	code, stdout, stderr := execute(t, args...)
	if !regexp.MustCompile(`Microsoft\.Web/serverfarms\.plan +internet data transfer +300 GB `).MatchString(stdout) || code != 0 {
		t.Errorf("exit %d, and the plan's 300 GB are not in\n%s%s", code, stdout, stderr)
	}
	// The command adds no key the type's entry holds, and says which entry is
	// of no resource.
	file("  Microsoft.Web/serverfarms:\n    internet_egress_gb: 300\n  Microsoft.App/containerApps:\n    requests: 1\n")
	code, _, stderr = execute(t, "infra", "usage", "--plan", group, "--prices", bundle)
	if want := "Microsoft.App/containerApps is no resource of the plan that takes a usage key"; code != 0 || !strings.Contains(stderr, want) || strings.Contains(stderr, "serverfarms") {
		t.Errorf("exit %d, no %q in\n%s", code, want, stderr)
	}
	usage := readFile(t, "costroid-usage.yaml")
	if _, plan, ok := strings.Cut(usage, "\"Microsoft.Web/serverfarms.plan\":\n"); !ok || strings.Contains(plan, "internet_egress_gb:") {
		t.Errorf("the key of the type's entry was added for the plan again:\n%s", usage)
	}

	file("  Microsoft.Web/serverfarms:\n    backup_storage_gb: 300\n")
	code, _, stderr = execute(t, args...)
	if want := "costroid: usage file costroid-usage.yaml: the usage file's Microsoft.Web/serverfarms states backup_storage_gb, which the mapping of Microsoft.Web/serverfarms does not read\n"; code != 125 || !strings.Contains(stderr, want) {
		t.Errorf("exit %d, no %q in\n%s", code, want, stderr)
	}
}

// TestAWhatIfThatFailedIsRefused gives each command that reads a plan the
// file a failed what-if leaves: none says what Azure said, which may quote a
// value of the template.
func TestAWhatIfThatFailedIsRefused(t *testing.T) {
	failed := filepath.Join(t.TempDir(), "plan.json")
	for file, want := range map[string]string{
		`{"status":"Failed","error":{"code":"InvalidTemplateDeployment","message":"The password Hunter2 is too short."},"changes":null}`: "costroid: plan " + failed + ": the what-if did not succeed, so there is nothing to price. Azure's reason is in the file and is not repeated here. Run the what-if again until it succeeds\n",
		"": "costroid: plan " + failed + ": the file is empty: the command that writes it failed, or wrote nothing\n",
	} {
		if err := os.WriteFile(failed, []byte(file), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{
			{"infra", "estimate", "--plan", failed, "--prices", t.TempDir()},
			{"infra", "usage", "--plan", failed, "--prices", t.TempDir()},
			{"prices", "build", "--for-plan", failed, "--cache-key"},
		} {
			if code, stdout, stderr := execute(t, args...); code != 125 || stdout != "" || !strings.HasPrefix(stderr, want) || strings.Contains(stderr, "Hunter2") {
				t.Errorf("%s: exit %d, stdout %q, stderr %q", args[:2], code, stdout, stderr)
			}
		}
	}
}

// TestTheBicepFigureOfTheDocsIsWhatTheCommandPrints holds the first figure from
// Bicep of docs/infrastructure.md to the estimate of the page's own file. The
// page says its prices are made up: they are the tests' own.
func TestTheBicepFigureOfTheDocsIsWhatTheCommandPrints(t *testing.T) {
	page := func(language string) []string {
		return docstest.At(t, repositoryRoot, docstest.Place{Page: "docs/infrastructure.md", Heading: "Estimate a Bicep or ARM deployment", Language: language})
	}
	files, texts := page("bicep"), page("text")
	if len(files) != 1 || len(texts) != 1 {
		t.Fatalf("the page shows %d files and %d outputs", len(files), len(texts))
	}
	plan := goldenPlan(t, "az-whatif-first")
	if files[0]+"\n" != readFile(t, filepath.Join(filepath.Dir(plan), "main.bicep")) {
		t.Errorf("the page's main.bicep is not the one of the az-whatif-first plan:\n%s", files[0])
	}
	code, stdout, stderr := execute(t, "infra", "estimate", "--plan", plan, "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z")
	if code != 0 || !strings.HasPrefix(stdout, texts[0]+"\n") {
		t.Errorf("exit %d: the page shows\n%s\nand the command prints\n%s%s", code, texts[0], stdout, stderr)
	}
	if want := "The change adds USD 239.568 a month here"; !strings.Contains(readFile(t, filepath.Join(repositoryRoot, "docs", "infrastructure.md")), want) {
		t.Errorf("the page does not say %q", want)
	}
}
