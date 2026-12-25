package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/docstest"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

// TestInfraUsageWritesTheKeysThePlanAsksFor writes a new file, fills one key
// in by hand and runs again for a plan with more resources: the first keys
// cost the most, no value is made up, and the second run only adds lines.
func TestInfraUsageWritesTheKeysThePlanAsksFor(t *testing.T) {
	bundle, first, second := estimatetest.Bundle(t), goldenPlan(t, "typical"), goldenPlan(t, "tgw-typical")
	t.Chdir(t.TempDir())
	code, stdout, stderr := execute(t, "infra", "usage", "--plan", first, "--prices", bundle)
	want := "Wrote 11 keys for 2 resources to costroid-usage.yaml, each empty until you fill it in. One more unit costs the most for public_ipv4_addresses of aws_instance.web (USD 4.464, in addresses), internet_egress_gb of aws_instance.web (USD 0.08, in GB), data_processed_gb of aws_nat_gateway.main (USD 0.04, in GB).\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("exit %d: %s%s", code, stdout, stderr)
	}
	text := readFile(t, "costroid-usage.yaml")
	inOrder(t, text,
		"# What the plan does not state, for costroid infra estimate.",
		"# The prices are those of bundle ", "built on 2026-12-15",
		"\nversion: 1\nresources:\n  # Priced without these keys: compute, root volume.\n  aws_instance.web:\n",
		"Ubuntu Pro. Empty: taken as Linux.\n    operating_system:\n",
		"In addresses, at USD 4.464 a month for one more. Empty:\n    # left out of the figure.\n    public_ipv4_addresses:\n",
		"    internet_egress_gb:\n",
		"    cross_region_gb:\n    # The Region that data goes to, by its code. Empty: left out of the figure.\n    cross_region_to:\n",
		"  # Priced without these keys: hours.\n  aws_nat_gateway.main:\n",
		"# As for aws_instance.web.\n",
		"\n# A key that only takes the place of a value the plan states",
	)
	if strings.Contains(text, "availability_zones:") {
		t.Errorf("a key the plan states the value of is listed:\n%s", text)
	}
	if value := regexp.MustCompile(`(?m)^    [a-z0-9_]+:.+$`).FindString(text); value != "" {
		t.Errorf("a value was made up: %q", value)
	}

	// The same plan again changes nothing.
	code, stdout, stderr = execute(t, "infra", "usage", "--plan", first, "--prices", bundle)
	if code != 0 || stdout != "costroid-usage.yaml names every key the plan asks for. Nothing was added.\n" || stderr != "" || readFile(t, "costroid-usage.yaml") != text {
		t.Errorf("a second run: exit %d: %s%s", code, stdout, stderr)
	}

	filled := strings.Replace(text, "    data_processed_gb:\n", "    data_processed_gb: 500 # from the bill\n", 1)
	if err := errors.Join(os.WriteFile("costroid-usage.yaml", []byte(filled), 0o600), os.Chmod("costroid-usage.yaml", 0o600)); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = execute(t, "infra", "usage", "--plan", second, "--prices", bundle)
	if code != 0 || !strings.HasPrefix(stdout, "Added ") || !strings.Contains(stdout, " to costroid-usage.yaml, each empty until you fill it in, and changed no line that was there. One more unit costs the most for ") {
		t.Fatalf("a second plan: exit %d: %s%s", code, stdout, stderr)
	}
	for _, note := range []string{"aws_instance.web", "aws_nat_gateway.main"} {
		if line := "costroid: note: in costroid-usage.yaml, " + note + " is no resource of the plan that takes a usage key. The line stays as it is\n"; !strings.Contains(stderr, line) {
			t.Errorf("no %q in:\n%s", line, stderr)
		}
	}
	added := readFile(t, "costroid-usage.yaml")
	inOrder(t, added, strings.SplitAfter(filled, "\n")...)
	if !strings.Contains(added, "a month for one more by the prices of 2026-12-15.") || strings.Count(added, "# The prices are those of bundle ") != 1 {
		t.Errorf("the prices added do not name their day beside a head that names another's:\n%s", added)
	}
	if info, err := os.Stat("costroid-usage.yaml"); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the file's mode is %v, %v", info.Mode(), err)
	}
	if left, _ := filepath.Glob("*"); len(left) != 1 {
		t.Errorf("the run left %q", left)
	}

	// The estimate reads the value filled in, and counts the empty keys as
	// not stated.
	code, stdout, stderr = execute(t, "infra", "estimate", "--plan", first, "--prices", bundle, "--at", "2026-12-15T12:00:00Z")
	if code != 0 || !strings.Contains(stdout, "aws_nat_gateway.main  data processed       500 GB ") || !strings.Contains(stdout, "\n3 parts wait for a value the plan does not hold: their keys are in costroid-usage.yaml, with no value yet.\n") || !strings.Contains(stderr, "internet_egress_gb is not set in the usage file") {
		t.Errorf("the estimate with the file: exit %d:\n%s%s", code, stdout, stderr)
	}
}

func inOrder(t *testing.T, text string, parts ...string) {
	t.Helper()
	rest := text
	for _, part := range parts {
		_, after, found := strings.Cut(rest, part)
		if !found {
			t.Errorf("no %q in its place in:\n%s", part, text)
			return
		}
		rest = after
	}
}

// TestInfraUsageWritesOneEntryForABlock gives the instances of a block one
// entry when they ask for the same keys, and each its own when they do not.
func TestInfraUsageWritesOneEntryForABlock(t *testing.T) {
	bundle, plans := estimatetest.Bundle(t), filepath.Dir(filepath.Dir(goldenPlan(t, "typical")))
	t.Chdir(t.TempDir())
	for golden, want := range map[string][]string{
		"tgw-typical": {"  # 2 resources of one block.\n", "  aws_ec2_transit_gateway_vpc_attachment.app[*]:\n"},
		"vpn-typical": {"  # 3 resources of one block.\n", "  aws_vpn_connection.shops[*]:\n"},
	} {
		code, stdout, stderr := execute(t, "infra", "usage", "--plan", filepath.Join(plans, golden, "plan.json"), "--prices", bundle, "--usage", golden+".yaml")
		if code != 0 {
			t.Fatalf("%s: exit %d: %s%s", golden, code, stdout, stderr)
		}
		inOrder(t, readFile(t, golden+".yaml"), want...)
	}
}

// TestInfraUsageExplainsAKeyOnce holds an entry whose keys are all explained
// at an earlier one to a single line that says where, also when its keys join
// an entry the file has. One that shares only some says so at each of them.
func TestInfraUsageExplainsAKeyOnce(t *testing.T) {
	plan := goldenPlan(t, "instances")
	t.Chdir(t.TempDir())
	started := "version: 1\nresources:\n  aws_instance.windows:\n    detailed_monitoring_metrics: 7\n"
	if err := os.WriteFile("started.yaml", []byte(started), 0o644); err != nil {
		t.Fatal(err)
	}
	bare := "    # These keys are explained at aws_instance.dedicated.\n    operating_system:\n    cross_region_gb:\n    cross_region_to:\n    cross_zone_gb:\n    internet_egress_gb:\n    public_ipv4_addresses:\n"
	for file, want := range map[string][]string{
		"new.yaml":     {"  aws_instance.gp3_root:\n" + bare, "  aws_instance.windows:\n" + bare, "    cross_region_gb:\n    # As for aws_instance.dedicated.\n    cross_region_to:\n"},
		"started.yaml": {"  aws_instance.windows:\n" + bare + "    detailed_monitoring_metrics: 7\n"},
	} {
		if code, stdout, stderr := execute(t, "infra", "usage", "--plan", plan, "--usage", file); code != 0 {
			t.Fatalf("%s: exit %d: %s%s", file, code, stdout, stderr)
		}
		inOrder(t, readFile(t, file), want...)
	}
}

func TestInfraUsageWithoutPrices(t *testing.T) {
	plan := goldenPlan(t, "typical")
	// Prices an estimate kept today would be read.
	keptUnder(t)
	t.Chdir(t.TempDir())
	code, stdout, stderr := execute(t, "infra", "usage", "--plan", plan)
	if code != 0 || stdout != "Wrote 11 keys for 2 resources to costroid-usage.yaml, each empty until you fill it in.\n" || stderr != "" {
		t.Errorf("exit %d: %s%s", code, stdout, stderr)
	}
	if text := readFile(t, "costroid-usage.yaml"); strings.Contains(text, "USD") || !strings.Contains(text, "# Written without prices.") {
		t.Errorf("the file written without prices:\n%s", text)
	}
}

func TestInfraUsageSaysWhyItWritesNothing(t *testing.T) {
	plan, free := goldenPlan(t, "typical"), goldenPlan(t, "az-prefix-typical")
	t.Chdir(t.TempDir())
	for name, text := range map[string]string{
		"braces.yaml":  "version: 1\nresources: {aws_nat_gateway: {data_processed_gb: 1}}\n",
		"mistake.yaml": "version: 1\nresources:\n  aws_nat_gateway:\n    data_procesed_gb: 1\n",
	} {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		args       []string
		code       int
		says, file string
	}{
		{[]string{"--prices", "prices"}, 2, "costroid: infra usage needs --plan, such as --plan plan.json", ""},
		{[]string{"--plan", plan, "extra"}, 2, `costroid: infra usage takes no arguments, and was given "extra": name the plan with --plan`, ""},
		{[]string{"--plan", plan, "--usage", ""}, 2, "costroid: --usage names no file", ""},
		{[]string{"--plan", "none.json"}, 125, "costroid: plan: none.json does not exist", ""},
		{[]string{"--plan", plan, "--prices", "none"}, 125, "costroid: prices none: ", ""},
		{[]string{"--plan", plan, "--usage", "braces.yaml"}, 125, "costroid: usage file braces.yaml, which stays as it is: it is written in a form that lines cannot be added to", "braces.yaml"},
		{[]string{"--plan", plan, "--usage", "mistake.yaml"}, 125, "costroid: usage file mistake.yaml: the usage file's aws_nat_gateway states data_procesed_gb, which the mapping of aws_nat_gateway does not read", "mistake.yaml"},
		{[]string{"--plan", free, "--usage", "free.yaml"}, 0, "No resource of the plan asks for a usage key, so no file was written.", ""},
	} {
		before, _ := os.ReadFile(tc.file)
		code, stdout, stderr := execute(t, append([]string{"infra", "usage"}, tc.args...)...)
		if code != tc.code || !strings.Contains(stdout+stderr, tc.says) {
			t.Errorf("%q: exit %d, want %d: %s%s", tc.args, code, tc.code, stdout, stderr)
		}
		if after, _ := os.ReadFile(tc.file); string(after) != string(before) {
			t.Errorf("%q: the file became:\n%s", tc.args, after)
		}
	}
	if left, _ := filepath.Glob("*"); len(left) != 2 {
		t.Errorf("a run that writes nothing left %q", left)
	}
}

// TestAJobsLogNamesNoFileThatIsGoneWithIt reads the same line in a job. A plan
// and prices in the job's temp directory are named as the guides name them,
// because nobody can open them once the job has ended. A path in the checkout
// stays as it is, and so does one in a temp directory of a person's machine.
func TestAJobsLogNamesNoFileThatIsGoneWithIt(t *testing.T) {
	bundle, plan := estimatetest.Bundle(t), goldenPlan(t, "typical")
	kept, temp := t.TempDir(), t.TempDir()
	t.Chdir(kept)
	copyInto(t, plan, "infra.json")
	inTemp := filepath.Join(temp, "costroid-plan.json")
	copyInto(t, plan, inTemp)
	const says = "4 parts wait for a value the plan does not hold: costroid infra usage --plan "
	for name, c := range map[string]struct {
		system, plan, prices, want string
	}{
		"in a job, from its temp directory": {"GITHUB_ACTIONS", inTemp, bundle, "plan.json"},
		"in a job, from the checkout":       {"GITHUB_ACTIONS", "infra.json", bundle, "infra.json"},
		"on a machine":                      {"", inTemp, bundle, inTemp + " --prices " + bundle},
	} {
		clearCI(t)
		t.Setenv("RUNNER_TEMP", temp)
		if c.system != "" {
			t.Setenv(c.system, "true")
		}
		code, stdout, stderr := execute(t, "infra", "estimate", "--plan", c.plan, "--prices", c.prices)
		if want := says + c.want + " writes a usage file with a line for each.\n"; code != 0 || strings.Count(stdout, want) != 1 {
			t.Errorf("%s: exit %d, no %q in\n%s%s", name, code, want, stdout, stderr)
		}
	}
}

// TestInfraEstimateNamesInfraUsageWhenAPartWaits holds the estimate to one
// line that names the command, on stdout under the table and on stderr with
// --out, and to none when the usage file states what the plan does not. It runs
// as on a machine, because the bundle is in a temp directory.
func TestInfraEstimateNamesInfraUsageWhenAPartWaits(t *testing.T) {
	clearCI(t)
	bundle, plan := estimatetest.Bundle(t), goldenPlan(t, "typical")
	t.Chdir(t.TempDir())
	copyInto(t, plan, "my plan.json")
	line := "4 parts wait for a value the plan does not hold: costroid infra usage --plan 'my plan.json' --prices " + bundle + " writes a usage file with a line for each"
	args := []string{"infra", "estimate", "--plan", "my plan.json", "--prices", bundle}
	if code, stdout, stderr := execute(t, args...); code != 0 || strings.Count(stdout, line+".\n") != 1 || strings.Contains(stderr, "infra usage") {
		t.Errorf("exit %d:\n%s%s", code, stdout, stderr)
	}
	if code, stdout, stderr := execute(t, append(args, "--out", "rows.jsonl")...); code != 0 || strings.Contains(stdout, "infra usage") || strings.Count(stderr, "costroid: "+line+"\n") != 1 {
		t.Errorf("with --out: exit %d:\n%s%s", code, stdout, stderr)
	}
	usage := `version: 1
resources:
  aws_instance.web:
    public_ipv4_addresses: 1
    internet_egress_gb: 1
  aws_nat_gateway.main:
    data_processed_gb: 1
    internet_egress_gb: 1
`
	if err := os.WriteFile("costroid-usage.yaml", []byte(usage), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := execute(t, args...); code != 0 || strings.Contains(stdout+stderr, "infra usage") {
		t.Errorf("with each part stated: exit %d:\n%s%s", code, stdout, stderr)
	}
}

// TestTheGuideShowsTheUsageFileAsItIsWritten holds docs/infrastructure.md to
// the file the command writes for a plan with one VPC endpoint.
func TestTheGuideShowsTheUsageFileAsItIsWritten(t *testing.T) {
	place := docstest.Place{Page: "docs/infrastructure.md", Heading: "Write the usage file", Language: "yaml"}
	shown := docstest.At(t, repositoryRoot, place)[0]
	bundle, plan := estimatetest.Bundle(t), goldenPlan(t, "endpoint-minimal")
	t.Chdir(t.TempDir())
	if code, stdout, stderr := execute(t, "infra", "usage", "--plan", plan, "--prices", bundle); code != 0 {
		t.Fatalf("exit %d: %s%s", code, stdout, stderr)
	}
	if text := readFile(t, "costroid-usage.yaml"); !strings.Contains(text, "\n"+shown+"\n") {
		t.Errorf("docs/infrastructure.md shows\n%s\nand the command writes\n%s", shown, text)
	}
}
