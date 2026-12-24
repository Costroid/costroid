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

// TestAChangeSetIsEstimatedAsAPlanIs prices CloudFormation change sets from
// the command to the pull request comment, and writes their usage file. The
// lines on standard error say what a change set does not tell.
func TestAChangeSetIsEstimatedAsAPlanIs(t *testing.T) {
	inPullRequest(t)
	bundle := estimatetest.Bundle(t)
	changes, shop := goldenPlan(t, "cfn-changes"), goldenPlan(t, "cfn-shop")
	at := []string{"--prices", bundle, "--at", "2026-12-15T12:00:00Z"}
	const rest = "costroid: note: a change set lists the resources that change, so the estimate leaves out the rest of the stack\n"
	const untold = "costroid: note: the file has no template for stack shop, so what its new resources name is not known. Write the output of aws cloudformation get-template for the same change set after it\n"

	code, stdout, stderr := execute(t, append([]string{"infra", "estimate", "--plan", changes}, at...)...)
	for _, want := range []string{
		rest,
		"costroid: site/Mail is not priced: the change set does not say what changes in this nested stack: create it with --include-nested-stacks\n",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("standard error lacks %q:\n%s", want, stderr)
		}
	}
	for _, want := range []string{"site/Server", "site/Jobs/Worker", "site/Data (kept)", " a month for 2026-12 (744 hours) for the resources that change, "} {
		if !strings.Contains(stdout, want) {
			t.Errorf("standard output lacks %s:\n%s", want, stdout)
		}
	}
	if code != 0 || strings.Contains(stderr, "has no template") {
		t.Errorf("exit %d:\n%s", code, stderr)
	}

	// The stack shop is new, so its estimate leaves none of it out.
	const only = "for 2026-12, for the resources that change"
	for _, c := range []struct {
		plan, names string
		whole       bool
	}{{changes, "site/Server", false}, {shop, "shop/Database", true}} {
		rows := agentRows(t)
		if code, _, stderr = execute(t, append([]string{"infra", "estimate", "--plan", c.plan, "--out", rows}, at...)...); code != 0 || strings.Contains(stderr, rest) == c.whole {
			t.Errorf("exit %d:\n%s", code, stderr)
		}
		code, stdout, stderr = execute(t, "report", "--rows", rows, "--preview")
		if code != 0 || !strings.Contains(stdout, c.names) || strings.Contains(stdout, only) == c.whole || strings.Contains(stdout+stderr, "123456789012") ||
			!strings.Contains(stdout, "`costroid infra usage --plan change-set.json` writes a usage file") {
			t.Errorf("exit %d, whole %t:\n%s%s", code, c.whole, stdout, stderr)
		}
	}

	// The change set alone: the template after it is left out.
	t.Chdir(t.TempDir())
	set, _, _ := strings.Cut(readFile(t, shop), "\n}\n")
	alone := filepath.Join(t.TempDir(), "alone.json")
	if err := os.WriteFile(alone, []byte(set+"\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr = execute(t, append([]string{"infra", "estimate", "--plan", alone}, at...)...); code != 0 || !strings.Contains(stderr, untold) {
		t.Errorf("exit %d, no %q in\n%s", code, untold, stderr)
	}

	if code, _, stderr = execute(t, "infra", "usage", "--plan", shop, "--prices", bundle); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	usage := readFile(t, "costroid-usage.yaml")
	if !strings.Contains(usage, "\n  shop/Images:\n") {
		t.Errorf("the usage file names no bucket:\n%s", usage)
	}
	if code, _, stderr = execute(t, append([]string{"infra", "estimate", "--plan", shop}, at...)...); code != 0 {
		t.Errorf("the usage file is not read back: exit %d: %s", code, stderr)
	}
}

// TestCloudFormationsOwnTypesAreKeysOfTheUsageFile states a value by the type a
// template names, one of a part of the resource, and mistakes one key.
func TestCloudFormationsOwnTypesAreKeysOfTheUsageFile(t *testing.T) {
	plan, bundle := goldenPlan(t, "cfn-shop"), estimatetest.Bundle(t)
	t.Chdir(t.TempDir())
	estimated := func(entry string) (int, string, string) {
		t.Helper()
		if err := os.WriteFile("costroid-usage.yaml", []byte("version: 1\nresources:\n"+entry), 0o600); err != nil {
			t.Fatal(err)
		}
		return execute(t, "infra", "estimate", "--plan", plan, "--prices", bundle, "--at", "2026-12-15T12:00:00Z")
	}
	code, stdout, stderr := estimated("  AWS::EC2::NatGateway:\n    data_processed_gb: 300\n  AWS::S3::Bucket:\n    accelerated_in_gb: 7\n")
	for _, want := range []string{` data processed +300 GB `, ` data accelerated in +7 GB `} {
		if code != 0 || !regexp.MustCompile(want).MatchString(stdout) {
			t.Errorf("exit %d, no %q in\n%s%s", code, want, stdout, stderr)
		}
	}
	code, _, stderr = estimated("  AWS::EC2::NatGateway:\n    backup_storage_gb: 300\n")
	if want := "the usage file's AWS::EC2::NatGateway states backup_storage_gb, which the mapping of AWS::EC2::NatGateway does not read\n"; code != 125 || !strings.Contains(stderr, want) {
		t.Errorf("exit %d, no %q in\n%s", code, want, stderr)
	}
}

// TestAChangeSetThatFailedIsRefused gives each command that reads a plan a
// change set that failed: none says what AWS said, which may quote a value of
// the template.
func TestAChangeSetThatFailedIsRefused(t *testing.T) {
	inPullRequest(t)
	file := failedChangeSet(t, "Parameter Password: Hunter2 is too short")
	for _, args := range [][]string{
		{"infra", "estimate", "--plan", file},
		{"infra", "usage", "--plan", file},
		{"prices", "build", "--for-plan", file, "--out", t.TempDir()},
	} {
		code, stdout, stderr := execute(t, args...)
		if code != 125 || !strings.Contains(stderr, "failed, so it does not say what the stack becomes") || strings.Contains(stdout+stderr, "Hunter2") {
			t.Errorf("%s: exit %d:\n%s%s", strings.Join(args[:2], " "), code, stdout, stderr)
		}
	}
}

// failedChangeSet writes what AWS answers for a change set that it could not
// make for the reason given, and returns its path.
func failedChangeSet(t *testing.T, reason string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "changes.json")
	text := `{"Changes": [], "ChangeSetId": "arn:aws:cloudformation:eu-central-1:123456789012:changeSet/a/1", "StackId": "arn:aws:cloudformation:eu-central-1:123456789012:stack/shop/1", "StackName": "shop", "Status": "FAILED", "StatusReason": "` + reason + `"}`
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// TestAChangeSetWithNoChangeIsNoFault gives the commands what AWS answers for
// a template that changes nothing, and what the recipe writes when the AWS CLI
// makes no change set. There is nothing to price, and the comment says why.
func TestAChangeSetWithNoChangeIsNoFault(t *testing.T) {
	inPullRequest(t)
	const nothing = "the template changes nothing in the stack, so there is nothing to price"
	written := filepath.Join(t.TempDir(), "unchanged.json")
	if err := os.WriteFile(written, []byte("{\"Changes\": []}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{failedChangeSet(t, "The submitted information didn't contain changes. Hunter2"), written} {
		code, stdout, stderr := execute(t, "infra", "estimate", "--plan", file)
		if want := "The change set " + file + " holds no change: " + nothing + ".\n"; code != 0 || stdout != want || stderr != "" {
			t.Errorf("exit %d, want %q:\n%s%s", code, want, stdout, stderr)
		}
		bundle := filepath.Join(t.TempDir(), "prices")
		code, stdout, stderr = execute(t, "prices", "build", "--for-plan", file, "--out", bundle)
		if _, err := os.Stat(bundle); code != 0 || !strings.Contains(stderr, "holds no change, so no prices were built") || !os.IsNotExist(err) {
			t.Errorf("exit %d, %v:\n%s%s", code, err, stdout, stderr)
		}
		if code, stdout, stderr = execute(t, "infra", "usage", "--plan", file); code != 125 || !strings.Contains(stderr, "the change set holds no change, so it has nothing to price") {
			t.Errorf("infra usage: exit %d:\n%s%s", code, stdout, stderr)
		}
		rows := agentRows(t)
		before := readFile(t, rows)
		code, stdout, stderr = execute(t, "infra", "estimate", "--plan", file, "--out", rows)
		if want := "costroid: there is no infrastructure estimate: " + nothing + ". No rows were added to " + rows + "\n"; code != 0 || stderr != want || readFile(t, rows) != before {
			t.Errorf("exit %d, want %q:\n%s%s", code, want, stdout, stderr)
		}
		code, stdout, stderr = execute(t, "report", "--rows", rows, "--preview")
		if code != 0 || !strings.Contains(stdout, "Infrastructure estimate: none, because "+nothing+".") || strings.Contains(stdout+stderr, "Hunter2") {
			t.Errorf("the report: exit %d:\n%s%s", code, stdout, stderr)
		}
	}
}

// TestTheStackOfTheDocsIsWhatTheCommandPrints holds the first figure from
// CloudFormation of docs/infrastructure.md to the estimate of the page's own
// template. The page says its prices are made up: they are the tests' own.
func TestTheStackOfTheDocsIsWhatTheCommandPrints(t *testing.T) {
	page := func(language string) []string {
		return docstest.At(t, repositoryRoot, docstest.Place{Page: "docs/infrastructure.md", Heading: "Estimate a CloudFormation, SAM or CDK stack", Language: language})
	}
	files, texts := page("yaml"), page("text")
	if len(files) != 1 || len(texts) != 1 {
		t.Fatalf("the page shows %d files and %d outputs", len(files), len(texts))
	}
	plan := goldenPlan(t, "cfn-first")
	if files[0]+"\n" != readFile(t, filepath.Join(filepath.Dir(plan), "template.yaml")) {
		t.Errorf("the page's template.yaml is not the one of the cfn-first change set:\n%s", files[0])
	}
	code, stdout, stderr := execute(t, "infra", "estimate", "--plan", plan, "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z")
	if code != 0 || !strings.HasPrefix(stdout, texts[0]+"\n") {
		t.Errorf("exit %d: the page shows\n%s\nand the command prints\n%s%s", code, texts[0], stdout, stderr)
	}
}
