package recipelint

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const planRecipe = "github-terraform-plan.yml"

// TestOnlyThePlanStepGetsTheCloudCredential holds the recipe with no agent to
// what its header and the guide say: in the job that plans, the secrets stand
// in the plan step's environment and nowhere else, and Costroid's step starts
// after it with no environment of its own.
func TestOnlyThePlanStepGetsTheCloudCredential(t *testing.T) {
	documents, err := parse([]byte(read(t, filepath.Join(recipesDir, planRecipe))))
	if err != nil || len(documents) != 1 {
		t.Fatalf("%d documents: %v", len(documents), err)
	}
	job := field(field(documents[0], "jobs"), "plan")
	if granted := grants(field(job, "permissions")); len(granted) != 1 || granted["contents"] != "read" {
		t.Errorf("the plan job holds %v", granted)
	}
	if env := field(job, "env"); env != nil {
		t.Error("the plan job sets an environment for every step")
	}
	planned := false
	for _, step := range sequence(field(job, "steps")) {
		name := scalarField(step, "name")
		env := entries(field(step, "env"))
		var secrets []string
		for _, variable := range env {
			if strings.Contains(variable.value.Value, "secrets.") {
				secrets = append(secrets, variable.key.Value)
			}
		}
		for _, input := range entries(field(step, "with")) {
			if strings.Contains(input.value.Value, "secrets.") {
				t.Errorf("step %q passes a secret as %s", name, input.key.Value)
			}
		}
		switch {
		case name == "Plan":
			planned = true
			if want := []string{"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY"}; !slices.Equal(secrets, want) {
				t.Errorf("the plan step gets %v, want %v", secrets, want)
			}
		case costroidStage(step) != "":
			if !planned || len(env) != 0 || !pricesPlan(step) || costroidStage(step) != estimateStage {
				t.Errorf("Costroid's step: after the plan %t, %d variables, stage %s", planned, len(env), costroidStage(step))
			}
		case len(secrets) != 0:
			t.Errorf("step %q gets %v", name, secrets)
		}
	}
	if !planned {
		t.Error("no step is named Plan")
	}
}

// TestAJobThatPlansMaySignInAndReachItsCloud gives the recipe with no agent
// what the guide shows for a role in place of a key and for another cloud,
// and takes the plan out again. An id token is a finding and a host outside
// the recipes' list is a note only in a job that prices no plan.
func TestAJobThatPlansMaySignInAndReachItsCloud(t *testing.T) {
	const (
		reads = "      contents: read\n    steps:\n"
		cloud = "            *.amazonaws.com:443\n"
		plan  = "          infrastructure-plan: ${{ env.TF_DIRECTORY }}/plan.tfplan\n"
	)
	source := read(t, filepath.Join(recipesDir, planRecipe))
	replace := func(source, from, to string) string {
		t.Helper()
		if strings.Count(source, from) != 1 {
			t.Fatalf("%q stands %d times in the recipe", from, strings.Count(source, from))
		}
		return strings.Replace(source, from, to, 1)
	}
	signsIn := replace(source, reads, "      contents: read\n      id-token: write\n    steps:\n")
	azure := replace(signsIn, cloud, "            login.microsoftonline.com:443\n            management.azure.com:443\n            prices.azure.com:443\n")
	for name, edited := range map[string]string{"a role": signsIn, "a role on Azure": azure} {
		if report := LintBytes("x.yml", []byte(edited)); len(report.Findings)+len(report.Notes) != 0 {
			t.Errorf("%s: findings %v, notes %v", name, report.Findings, report.Notes)
		}
	}
	unpriced := LintBytes("x.yml", []byte(replace(azure, plan, "          infrastructure-file: estimate.csv\n")))
	if !slices.ContainsFunc(unpriced.Findings, func(f Finding) bool { return f.Rule == RuleIDTokenScope }) {
		t.Errorf("an id token in a job that prices no plan: %v", unpriced.Findings)
	}
	if !slices.ContainsFunc(unpriced.Notes, func(f Finding) bool { return f.Rule == RuleEgressEndpoint }) {
		t.Errorf("the cloud's hosts in a job that prices no plan: %v", unpriced.Notes)
	}
}

// TestAnAgentsJobMayReachThePriceListsAndNoCloud adds a plan to an agent's
// job. The hosts Terraform and the price lists need draw no note, and every
// other one does, because an injected agent can send to it.
func TestAnAgentsJobMayReachThePriceListsAndNoCloud(t *testing.T) {
	const file = "          infrastructure-file: ${{ runner.temp }}/infrastructure.csv\n"
	const last = "            registry.npmjs.org:443\n"
	source := read(t, filepath.Join(recipesDir, "github-claude-code-action-infrastructure.yml"))
	if strings.Count(source, file) != 1 || strings.Count(source, last) != 1 {
		t.Fatal("the recipe does not read as this test edits it")
	}
	noted := func(source, host string) bool {
		edited := strings.Replace(source, last, last+"            "+host+"\n", 1)
		return slices.ContainsFunc(LintBytes("x.yml", []byte(edited)).Notes, func(f Finding) bool {
			return f.Rule == RuleEgressEndpoint && strings.Contains(f.Message, host)
		})
	}
	priced := strings.Replace(source, file, "          infrastructure-plan: plan.tfplan\n", 1)
	for host := range planHosts {
		if noted(priced, host) || !noted(source, host) {
			t.Errorf("%s: noted beside a plan %t, and without one %t", host, noted(priced, host), noted(source, host))
		}
	}
	if !noted(priced, "*.amazonaws.com:443") {
		t.Error("an agent's job may reach every host of a cloud with no note")
	}
}

// TestTheEstimateStageFailsWithNothingToRead takes the plan out of the recipe,
// which lint-recipes finds, and runs the step that holds stage estimate to its
// input.
func TestTheEstimateStageFailsWithNothingToRead(t *testing.T) {
	expectRule(t, read(t, filepath.Join(recipesDir, planRecipe)), edit{"an estimate with nothing to read", "          infrastructure-plan: ${{ env.TF_DIRECTORY }}/plan.tfplan\n", "", RuleInfrastructureFile})
	s := newShell(t)
	code, output, _ := newPlanRun(t, s, "", "build").step("Hold the estimate to its input", nil)
	if want := "costroid: the estimate stage reads infrastructure-plan or infrastructure-file, and both are empty: name the plan an earlier step saved\n"; code != 125 || output != want {
		t.Errorf("exit %d: %s", code, output)
	}
}
