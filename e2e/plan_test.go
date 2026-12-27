//go:build e2e

package e2e

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/prices/google"
	"github.com/Costroid/costroid/internal/prices/google/googletest"
)

// TestAPlanTravelsThroughTheActionIntoTheCommentAndTheBudget carries a
// Terraform plan through the action's own steps, as infrastructure-plan
// names it: the plan step reads it and names the prices it needs, the
// estimate step builds them from a mirror of AWS's price list and prices the
// plan into the agent's rows. The report states the estimate apart from the
// agent's figure, and infrastructure_budget judges it, failing a limit it
// passes and never satisfying one, as rows the job wrote are unproven.
func TestAPlanTravelsThroughTheActionIntoTheCommentAndTheBudget(t *testing.T) {
	job := newWorkspace(t)
	runAgent(t, job)
	server := httptest.NewServer(estimatetest.PriceList(t))
	t.Cleanup(server.Close)

	plan, err := filepath.Abs(filepath.Join("..", "internal", "infra", "estimate", "testdata", "plans", "update", "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs(filepath.Join("..", "action", "add-infrastructure.sh"))
	if err != nil {
		t.Fatal(err)
	}
	temp := filepath.Join(job.directory, "runner-temp")
	workspace := filepath.Join(job.directory, "repository")
	job.write(filepath.Join(workspace, "costroid-usage.yaml"), "version: 1\nresources:\n  aws_nat_gateway.main:\n    data_processed_gb: 100\n", 0o644)
	rows := filepath.Join(temp, "costroid-rows.jsonl")
	job.copy(job.rows, rows)
	job.copy(strings.TrimSuffix(job.rows, ".jsonl")+".run.json", strings.TrimSuffix(rows, ".jsonl")+".run.json")

	step := func(name string, env ...string) (string, map[string]string) {
		t.Helper()
		outputs := filepath.Join(temp, name+".output")
		job.write(outputs, "", 0o644)
		command := exec.Command("bash", script)
		command.Dir = workspace
		command.Env = append(slices.Clone(job.env), append(env,
			"PATH="+filepath.Dir(job.binary)+string(os.PathListSeparator)+os.Getenv("PATH"),
			"GITHUB_OUTPUT="+outputs, "COSTROID_PLAN_JSON="+filepath.Join(temp, "costroid-plan.json"),
			"COSTROID_INFRASTRUCTURE_PRICES=build", "COSTROID_INFRASTRUCTURE_OPTIONAL=true",
		)...)
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, output)
		}
		written := map[string]string{}
		for line := range strings.Lines(string(job.read(outputs))) {
			if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
				written[key] = value
			}
		}
		return string(output), written
	}
	_, read := step("plan", "COSTROID_INFRASTRUCTURE_STEP=plan", "COSTROID_INFRASTRUCTURE_PLAN="+plan, "COSTROID_INFRASTRUCTURE_FILE=")
	if read["cache-key"] == "" {
		t.Fatalf("the plan step named no cache key: %v", read)
	}
	output, estimated := step("estimate", "COSTROID_INFRASTRUCTURE_STEP=estimate", "COSTROID_INFRASTRUCTURE_SOURCE=",
		"COSTROID_PRICES_DIR="+filepath.Join(temp, "costroid-prices"), "COSTROID_PRICES_KEY="+read["cache-key"],
		"COSTROID_PRICES_HIT=", "COSTROID_PRICES_RESTORED=", "COSTROID_PRICE_LIST="+server.URL, "COSTROID_ROWS="+rows)
	if estimated["built"] != "true" || !strings.Contains(output, "costroid: reading AmazonEC2 eu-central-1, ") || !strings.Contains(output, "estimated, from infrastructure, 6 rows") {
		t.Fatalf("the estimate step: outputs %v:\n%s", estimated, output)
	}
	if _, err := os.Stat(filepath.Join(temp, "costroid-plan.json")); !os.IsNotExist(err) {
		t.Errorf("the plan's JSON is still in the runner's temp directory: %v", err)
	}

	report := job.report(t, rows)
	for _, want := range []string{
		"USD " + recordedTotal,
		"Infrastructure, estimated: the change ",
		"from `infrastructure`.",
		"Rows by quality: complete 2, assumed_usage 1, defaulted_attribute 2.",
		"The agent figure and these infrastructure figures are not added together",
	} {
		if !strings.Contains(report.comment, want) {
			t.Errorf("comment: want %q in:\n%s", want, report.comment)
		}
	}
	type leftOutPart struct {
		Resource string `json:"resource"`
		UsageKey string `json:"usage_key"`
	}
	var block struct {
		Schema    string          `json:"schema"`
		Estimates []estimateEntry `json:"estimates"`
		LeftOut   struct {
			Parts []leftOutPart `json:"parts"`
		} `json:"left_out"`
		Opportunities struct {
			NotRead   string         `json:"not_read"`
			Resources map[string]int `json:"resources"`
		} `json:"opportunities"`
	}
	if err := json.Unmarshal([]byte(report.check), &block); err != nil {
		t.Fatal(err)
	}
	if block.Opportunities.NotRead != "no_token" || block.Opportunities.Resources["asked"] != 2 || block.Opportunities.Resources["no_bill_id"] != 1 {
		t.Errorf("the plan's changed resources read %+v in the result object, and the plan states the bill's id of two of the three", block.Opportunities)
	}
	if block.Schema != "costroid.result/0.29" || len(block.Estimates) != 1 || block.Estimates[0].Source != "infrastructure" ||
		block.Estimates[0].Basis != "estimate" || block.Estimates[0].Currency != "USD" || block.Estimates[0].Rows != 6 {
		t.Errorf("the check run's result object reads %s", report.check)
	}

	// The usage file states no egress of the instance, and the estimate says so.
	if !slices.Contains(block.LeftOut.Parts, leftOutPart{"aws_instance.app", "internet_egress_gb"}) {
		t.Errorf("the result object leaves out %+v, and not the instance's egress", block.LeftOut.Parts)
	}

	for budget, want := range map[string]string{"\"100000\"": policy.Unproven, "\"1\"": policy.Fail} {
		config := filepath.Join(job.directory, "costroid.yml")
		job.write(config, "policy:\n  infrastructure_budget:\n    amount: "+budget+"\n    currency: USD\n  enforce: true\n", 0o644)
		_, stdout, stderr := job.costroid(job.env, "policy", "--rows", rows, "--config", config, "--json")
		var verdict policy.Verdict
		if err := json.Unmarshal([]byte(stdout), &verdict); err != nil {
			t.Fatalf("policy: %v: %s", err, stderr)
		}
		found := slices.ContainsFunc(verdict.Results, func(r policy.Result) bool {
			return r.Rule == policy.RuleInfrastructureBudget && r.Outcome == want
		})
		if !found {
			t.Errorf("a budget of USD %s: want %s in %s", budget, want, stdout)
		}
	}
}

// TestAnRDSPlanTravelsThroughTheActionIntoTheComment prices a plan of RDS
// instances through the action's steps: the plan step names AmazonRDS among
// the prices it needs, the estimate step builds them and prices each
// instance, its storage and its Extended Support, and the comment counts the
// rows by quality.
func TestAnRDSPlanTravelsThroughTheActionIntoTheComment(t *testing.T) {
	job := newWorkspace(t)
	runAgent(t, job)
	server := httptest.NewServer(estimatetest.PriceList(t))
	t.Cleanup(server.Close)

	golden := filepath.Join("..", "internal", "infra", "estimate", "testdata", "plans", "rds-typical")
	plan, err := filepath.Abs(filepath.Join(golden, "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs(filepath.Join("..", "action", "add-infrastructure.sh"))
	if err != nil {
		t.Fatal(err)
	}
	temp := filepath.Join(job.directory, "runner-temp")
	workspace := filepath.Join(job.directory, "repository")
	job.copy(filepath.Join(golden, "usage.yaml"), filepath.Join(workspace, "costroid-usage.yaml"))
	rows := filepath.Join(temp, "costroid-rows.jsonl")
	job.copy(job.rows, rows)
	job.copy(strings.TrimSuffix(job.rows, ".jsonl")+".run.json", strings.TrimSuffix(rows, ".jsonl")+".run.json")

	step := func(name string, env ...string) (string, map[string]string) {
		t.Helper()
		outputs := filepath.Join(temp, name+".output")
		job.write(outputs, "", 0o644)
		command := exec.Command("bash", script)
		command.Dir = workspace
		command.Env = append(slices.Clone(job.env), append(env,
			"PATH="+filepath.Dir(job.binary)+string(os.PathListSeparator)+os.Getenv("PATH"),
			"GITHUB_OUTPUT="+outputs, "COSTROID_PLAN_JSON="+filepath.Join(temp, "costroid-plan.json"),
			"COSTROID_INFRASTRUCTURE_PRICES=build", "COSTROID_INFRASTRUCTURE_OPTIONAL=true",
		)...)
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, output)
		}
		written := map[string]string{}
		for line := range strings.Lines(string(job.read(outputs))) {
			if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
				written[key] = value
			}
		}
		return string(output), written
	}
	_, read := step("plan", "COSTROID_INFRASTRUCTURE_STEP=plan", "COSTROID_INFRASTRUCTURE_PLAN="+plan, "COSTROID_INFRASTRUCTURE_FILE=")
	output, estimated := step("estimate", "COSTROID_INFRASTRUCTURE_STEP=estimate", "COSTROID_INFRASTRUCTURE_SOURCE=",
		"COSTROID_PRICES_DIR="+filepath.Join(temp, "costroid-prices"), "COSTROID_PRICES_KEY="+read["cache-key"],
		"COSTROID_PRICES_HIT=", "COSTROID_PRICES_RESTORED=", "COSTROID_PRICE_LIST="+server.URL, "COSTROID_ROWS="+rows)
	if estimated["built"] != "true" || !strings.Contains(output, "costroid: reading AmazonRDS eu-central-1, ") || !strings.Contains(output, "estimated, from infrastructure, 35 rows") {
		t.Fatalf("the estimate step: outputs %v:\n%s", estimated, output)
	}
	report := job.report(t, rows)
	for _, want := range []string{
		"Infrastructure, estimated: the change ",
		"Rows by quality: complete 23, assumed_usage 4, defaulted_attribute 8.",
	} {
		if !strings.Contains(report.comment, want) {
			t.Errorf("comment: want %q in:\n%s", want, report.comment)
		}
	}
}

// TestAPlanOfAWSAndAzureTravelsThroughTheActionIntoTheComment carries one
// plan that holds AWS and Azure resources through the action: the estimate
// step builds each provider's prices from the price list named for it, and
// the comment states the estimate of both.
func TestAPlanOfAWSAndAzureTravelsThroughTheActionIntoTheComment(t *testing.T) {
	job := newWorkspace(t)
	runAgent(t, job)
	awsList := httptest.NewServer(estimatetest.PriceList(t))
	t.Cleanup(awsList.Close)
	azureList := httptest.NewServer(estimatetest.RetailPrices(t))
	t.Cleanup(azureList.Close)

	plan, err := filepath.Abs(filepath.Join("..", "internal", "infra", "estimate", "testdata", "plans", "two-clouds", "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs(filepath.Join("..", "action", "add-infrastructure.sh"))
	if err != nil {
		t.Fatal(err)
	}
	temp := filepath.Join(job.directory, "runner-temp")
	workspace := filepath.Join(job.directory, "repository")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	rows := filepath.Join(temp, "costroid-rows.jsonl")
	job.copy(job.rows, rows)
	job.copy(strings.TrimSuffix(job.rows, ".jsonl")+".run.json", strings.TrimSuffix(rows, ".jsonl")+".run.json")

	step := func(name string, env ...string) (string, map[string]string) {
		t.Helper()
		outputs := filepath.Join(temp, name+".output")
		job.write(outputs, "", 0o644)
		command := exec.Command("bash", script)
		command.Dir = workspace
		command.Env = append(slices.Clone(job.env), append(env,
			"PATH="+filepath.Dir(job.binary)+string(os.PathListSeparator)+os.Getenv("PATH"),
			"GITHUB_OUTPUT="+outputs, "COSTROID_PLAN_JSON="+filepath.Join(temp, "costroid-plan.json"),
			"COSTROID_INFRASTRUCTURE_PRICES=build", "COSTROID_INFRASTRUCTURE_OPTIONAL=true",
		)...)
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, output)
		}
		written := map[string]string{}
		for line := range strings.Lines(string(job.read(outputs))) {
			if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
				written[key] = value
			}
		}
		return string(output), written
	}
	_, read := step("plan", "COSTROID_INFRASTRUCTURE_STEP=plan", "COSTROID_INFRASTRUCTURE_PLAN="+plan, "COSTROID_INFRASTRUCTURE_FILE=")
	output, estimated := step("estimate", "COSTROID_INFRASTRUCTURE_STEP=estimate", "COSTROID_INFRASTRUCTURE_SOURCE=",
		"COSTROID_PRICES_DIR="+filepath.Join(temp, "costroid-prices"), "COSTROID_PRICES_KEY="+read["cache-key"],
		"COSTROID_PRICES_HIT=", "COSTROID_PRICES_RESTORED=", "COSTROID_ROWS="+rows,
		"COSTROID_PRICE_LIST=aws="+awsList.URL+",azure="+azureList.URL+"/api/retail/prices")
	for _, want := range []string{"costroid: reading AmazonEC2 eu-central-1, ", "costroid: reading Virtual Machines westeurope, ", "costroid: reading Storage westeurope, ", "estimated, from infrastructure, "} {
		if estimated["built"] != "true" || !strings.Contains(output, want) {
			t.Fatalf("the estimate step: outputs %v, want %q in:\n%s", estimated, want, output)
		}
	}
	report := job.report(t, rows)
	for _, want := range []string{"Infrastructure, estimated: the change ", "aws_instance.web", "azurerm_linux_virtual_machine.app"} {
		if !strings.Contains(report.comment, want) {
			t.Errorf("comment: want %q in:\n%s", want, report.comment)
		}
	}
}

// TestAGooglePlanTravelsThroughTheActionIntoTheComment carries a plan of
// Google Cloud resources through the action with the key in the job's
// environment: the estimate step builds the plan's Google prices from a
// stand-in of the Cloud Billing Catalog API, the comment states the
// estimate, and the key is in no line the steps print, no output they write
// and no line of the comment.
func TestAGooglePlanTravelsThroughTheActionIntoTheComment(t *testing.T) {
	job := newWorkspace(t)
	runAgent(t, job)
	api := estimatetest.CatalogAPI(t)
	catalog := httptest.NewServer(api)
	t.Cleanup(catalog.Close)

	plan, err := filepath.Abs(filepath.Join("..", "internal", "infra", "estimate", "testdata", "plans", "gce-typical", "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs(filepath.Join("..", "action", "add-infrastructure.sh"))
	if err != nil {
		t.Fatal(err)
	}
	temp := filepath.Join(job.directory, "runner-temp")
	workspace := filepath.Join(job.directory, "repository")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	rows := filepath.Join(temp, "costroid-rows.jsonl")
	job.copy(job.rows, rows)
	job.copy(strings.TrimSuffix(job.rows, ".jsonl")+".run.json", strings.TrimSuffix(rows, ".jsonl")+".run.json")

	printed := ""
	step := func(name string, env ...string) (string, map[string]string) {
		t.Helper()
		outputs := filepath.Join(temp, name+".output")
		job.write(outputs, "", 0o644)
		command := exec.Command("bash", script)
		command.Dir = workspace
		command.Env = append(slices.Clone(job.env), append(env,
			"PATH="+filepath.Dir(job.binary)+string(os.PathListSeparator)+os.Getenv("PATH"),
			"GITHUB_OUTPUT="+outputs, "COSTROID_PLAN_JSON="+filepath.Join(temp, "costroid-plan.json"),
			"COSTROID_INFRASTRUCTURE_PRICES=build", "COSTROID_INFRASTRUCTURE_OPTIONAL=true",
			google.KeyVariable+"="+googletest.Key,
		)...)
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, output)
		}
		written := map[string]string{}
		for line := range strings.Lines(string(job.read(outputs))) {
			if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
				written[key] = value
			}
		}
		printed += string(output) + string(job.read(outputs))
		return string(output), written
	}
	_, read := step("plan", "COSTROID_INFRASTRUCTURE_STEP=plan", "COSTROID_INFRASTRUCTURE_PLAN="+plan, "COSTROID_INFRASTRUCTURE_FILE=")
	output, estimated := step("estimate", "COSTROID_INFRASTRUCTURE_STEP=estimate", "COSTROID_INFRASTRUCTURE_SOURCE=",
		"COSTROID_PRICES_DIR="+filepath.Join(temp, "costroid-prices"), "COSTROID_PRICES_KEY="+read["cache-key"],
		"COSTROID_PRICES_HIT=", "COSTROID_PRICES_RESTORED=", "COSTROID_ROWS="+rows,
		"COSTROID_PRICE_LIST=google="+catalog.URL)
	for _, want := range []string{"costroid: reading Compute Engine", "estimated, from infrastructure, "} {
		if estimated["built"] != "true" || !strings.Contains(output, want) {
			t.Fatalf("the estimate step: outputs %v, want %q in:\n%s", estimated, want, output)
		}
	}
	if len(api.Keys) == 0 || slices.ContainsFunc(api.Keys, func(key string) bool { return key != googletest.Key }) {
		t.Fatalf("the API was asked with the key headers %q", api.Keys)
	}
	report := job.report(t, rows)
	for _, want := range []string{"Infrastructure, estimated: the change ", "google_compute_instance.app"} {
		if !strings.Contains(report.comment, want) {
			t.Errorf("comment: want %q in:\n%s", want, report.comment)
		}
	}
	for name, text := range map[string]string{"the steps' lines and outputs": printed, "the comment": report.comment, "the rows": string(job.read(rows))} {
		if strings.Contains(text, googletest.Key) {
			t.Errorf("%s hold the key", name)
		}
	}
}
