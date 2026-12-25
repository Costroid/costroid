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

// TestAPreviewIsEstimatedAsAPlanIs prices previews of Pulumi from the command to
// the pull request comment, and writes their usage file.
func TestAPreviewIsEstimatedAsAPlanIs(t *testing.T) {
	inPullRequest(t)
	bundle := estimatetest.Bundle(t)
	shop, stacks := goldenPlan(t, "pulumi-shop"), goldenPlan(t, "pulumi-stacks")
	at := []string{"--prices", bundle, "--at", "2026-12-15T12:00:00Z"}

	code, stdout, stderr := execute(t, append([]string{"infra", "estimate", "--plan", shop}, at...)...)
	for _, want := range []string{"aws:ebs:Volume::data (kept)", "shop:web:Service$aws:ec2:Instance::server", "aws:ec2:NatGateway::out"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("the table lacks %s:\n%s", want, stdout)
		}
	}
	if want := "costroid: docker-build:index:Image::image is not priced: no mapping prices docker-build:index:Image of pulumi/docker-build yet\n"; code != 0 || !strings.Contains(stderr, want) || strings.Contains(stderr, "by number alone") || strings.Contains(stderr, "not complete") {
		t.Errorf("exit %d, want %q in\n%s", code, want, stderr)
	}

	rows := agentRows(t)
	if code, _, stderr = execute(t, append([]string{"infra", "estimate", "--plan", stacks, "--out", rows}, at...)...); code != 0 {
		t.Errorf("exit %d:\n%s", code, stderr)
	}
	code, stdout, stderr = execute(t, "report", "--rows", rows, "--preview")
	if code != 0 || !strings.Contains(stdout, "shop/dev/azure-native:sql:Database::orders") || !strings.Contains(stdout, "jobs/dev/gcp:compute:Instance::worker") {
		t.Errorf("exit %d:\n%s%s", code, stdout, stderr)
	}

	t.Chdir(t.TempDir())
	if code, _, stderr = execute(t, "infra", "usage", "--plan", shop, "--prices", bundle); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if usage := readFile(t, "costroid-usage.yaml"); !strings.Contains(usage, "\n  \"aws:ec2:NatGateway::out\":\n") {
		t.Errorf("the usage file names no gateway:\n%s", usage)
	}
	if code, _, stderr = execute(t, append([]string{"infra", "estimate", "--plan", shop}, at...)...); code != 0 {
		t.Errorf("the usage file is not read back: exit %d: %s", code, stderr)
	}
}

// TestPulumisOwnTypesAreKeysOfTheUsageFile states values by a type in short, in
// full and by one resource, and mistakes one key.
func TestPulumisOwnTypesAreKeysOfTheUsageFile(t *testing.T) {
	plan, bundle := goldenPlan(t, "pulumi-shop"), estimatetest.Bundle(t)
	t.Chdir(t.TempDir())
	estimated := func(entry string) (int, string, string) {
		t.Helper()
		if err := os.WriteFile("costroid-usage.yaml", []byte("version: 1\nresources:\n"+entry), 0o600); err != nil {
			t.Fatal(err)
		}
		return execute(t, "infra", "estimate", "--plan", plan, "--prices", bundle, "--at", "2026-12-15T12:00:00Z")
	}
	code, stdout, stderr := estimated("  aws:ec2:NatGateway:\n    data_processed_gb: 300\n  aws:ec2/instance:Instance:\n    internet_egress_gb: 7\n  aws:ec2:Instance::hidden:\n    internet_egress_gb: 9\n")
	for _, want := range []string{`NatGateway::out +data processed +300 GB `, `\naws:ec2:Instance::server +internet egress +7 GB `, `aws:ec2:Instance::hidden +internet egress +9 GB `} {
		if code != 0 || !regexp.MustCompile(want).MatchString(stdout) {
			t.Errorf("exit %d, no %q in\n%s%s", code, want, stdout, stderr)
		}
	}
	code, _, stderr = estimated("  aws:ec2:NatGateway:\n    backup_storage_gb: 300\n")
	if want := "the usage file's aws:ec2:NatGateway states backup_storage_gb, which the mapping of aws:ec2:NatGateway does not read\n"; code != 125 || !strings.Contains(stderr, want) {
		t.Errorf("exit %d, no %q in\n%s", code, want, stderr)
	}
}

// TestAPreviewThatFailedIsRefused gives each command that reads a plan a preview
// that failed before its first resource, which says so without Pulumi's words,
// and one that failed after it.
func TestAPreviewThatFailedIsRefused(t *testing.T) {
	inPullRequest(t)
	const failed = `"diagnostics": [{"message": "the password Hunter2 is too short", "severity": "error"}], "changeSummary": {"same": 2}, "duration": 1}`
	file := filepath.Join(t.TempDir(), "preview.json")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("{" + failed)
	for _, args := range [][]string{
		{"infra", "estimate", "--plan", file},
		{"infra", "usage", "--plan", file},
		{"prices", "build", "--for-plan", file, "--out", t.TempDir()},
	} {
		code, stdout, stderr := execute(t, args...)
		if want := "costroid: plan " + file + ": the preview ended in an error and names no resource, so there is nothing to price."; code != 125 || !strings.Contains(stderr, want) || strings.Contains(stdout+stderr, "Hunter2") {
			t.Errorf("%s: exit %d, want %q:\n%s%s", strings.Join(args[:2], " "), code, want, stdout, stderr)
		}
	}
	const volume = `{"config": {"aws:region": "eu-central-1"}, "steps": [{"op": "create", "urn": "urn:pulumi:dev::shop::aws:ebs/volume:Volume::v", "newState": {"custom": true, "inputs": {"size": 10, "type": "gp3", "availabilityZone": "eu-central-1a"}}}], `
	write(volume + failed)
	code, stdout, stderr := execute(t, "infra", "estimate", "--plan", file, "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z")
	for _, want := range []string{
		"costroid: warning: the preview ended in an error, so the estimate covers only the resources it lists. The preview says why\n",
		"costroid: note: 2 resources are in the preview by number alone, so not in the estimate. Run pulumi preview with --show-sames to list what stays as it is\n",
	} {
		if code != 0 || !strings.Contains(stderr, want) || !strings.Contains(stdout, "USD 0.80") || strings.Contains(stdout+stderr, "Hunter2") {
			t.Errorf("exit %d, want %q in\n%s%s", code, want, stdout, stderr)
		}
	}
	for summary, covers := range map[string]string{
		failed: " for part of the resources",
		`"changeSummary": {"same": 2, "create": 1}}`: " for the resources that change",
		`"changeSummary": {"create": 1}}`:            "",
	} {
		write(volume + summary)
		if _, stdout, _ := execute(t, "infra", "estimate", "--plan", file, "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z"); !strings.Contains(stdout, "USD 0.80 a month for 2026-12 (744 hours)"+covers+": the change adds USD 0.80 to the USD 0.00 before it, ") {
			t.Errorf("the total of a preview with %s does not say%q:\n%s", summary, covers, stdout)
		}
	}
}

// TestThePulumiStackOfTheDocsIsWhatTheCommandPrints holds the first figure from
// Pulumi of docs/infrastructure.md to the estimate of the page's own program. The
// page says its prices are made up: they are the tests' own.
func TestThePulumiStackOfTheDocsIsWhatTheCommandPrints(t *testing.T) {
	page := func(language string) []string {
		return docstest.At(t, repositoryRoot, docstest.Place{Page: "docs/infrastructure.md", Heading: "Estimate a Pulumi stack", Language: language})
	}
	files, texts := page("yaml"), page("text")
	if len(files) != 1 || len(texts) != 1 {
		t.Fatalf("the page shows %d files and %d outputs", len(files), len(texts))
	}
	plan := goldenPlan(t, "pulumi-first")
	if files[0]+"\n" != readFile(t, filepath.Join(filepath.Dir(plan), "Pulumi.yaml")) {
		t.Errorf("the page's Pulumi.yaml is not the one of the pulumi-first preview:\n%s", files[0])
	}
	code, stdout, stderr := execute(t, "infra", "estimate", "--plan", plan, "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z")
	if code != 0 || !strings.HasPrefix(stdout, texts[0]+"\n") {
		t.Errorf("exit %d: the page shows\n%s\nand the command prints\n%s%s", code, texts[0], stdout, stderr)
	}
}
