package recipelint

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
)

// estimateCSV is a FOCUS cost file an estimator step wrote. Every name and
// figure is synthetic.
const estimateCSV = "BillingCurrency,ChargePeriodStart,ChargePeriodEnd,ListCost,ResourceName,ServiceName\n" +
	"EUR,2026-12-01T00:00:00Z,2027-01-01T00:00:00Z,25.488,aws_instance.web,Amazon EC2\n"

// costroidOnPath puts the binary of this checkout on the shell's PATH, so the
// action's script runs the command it will run on a runner. The first test
// that asks builds it, and TestMain removes it.
func costroidOnPath(t *testing.T, s *shell) {
	t.Helper()
	built.Do(func() {
		if built.directory, built.err = os.MkdirTemp("", "costroid-recipelint-"); built.err != nil {
			return
		}
		build := exec.Command("go", "build", "-o", filepath.Join(built.directory, "costroid"), "../../cmd/costroid")
		if output, err := build.CombinedOutput(); err != nil {
			built.err = fmt.Errorf("build costroid: %w: %s", err, output)
		}
	})
	if built.err != nil {
		t.Fatal(built.err)
	}
	if err := os.Symlink(filepath.Join(built.directory, "costroid"), filepath.Join(s.bin, "costroid")); err != nil {
		t.Fatal(err)
	}
}

// built is the binary of this checkout that the tests share.
var built struct {
	sync.Once
	directory string
	err       error
}

// onRunner reads a value of action.yml as the runner gives it, with runner.temp
// in root.
func onRunner(value, root string) string {
	return strings.NewReplacer("${{ runner.temp }}", root, "${{ steps.project.outputs.suffix }}", "").Replace(value)
}

// estimateStep is the action's step that adds the estimate, with the
// environment it gives its script, read on a runner whose temp is root.
func estimateStep(t *testing.T, root string, inputs map[string]string) []string {
	t.Helper()
	steps := actionSteps(t)
	add, keep := steps["Add the infrastructure estimate"], steps["Keep the rows"]
	if add.node == nil || keep.node == nil {
		t.Fatal("action.yml has no step that adds the estimate, or none that keeps the rows")
	}
	if add.index > keep.index || add.index < steps["Run the agent"].index || add.index < steps["Read the agent's run"].index {
		t.Errorf("the estimate is added at step %d, and the rows are kept at step %d", add.index, keep.index)
	}
	condition := scalarField(add.node, "if")
	for _, want := range []string{"always()", "inputs.stage == 'run'", "inputs.stage == 'read'", "inputs.stage == 'all'", "inputs.infrastructure-file != ''"} {
		if !strings.Contains(condition, want) {
			t.Errorf("the step's if lacks %s: %s", want, condition)
		}
	}
	if run := scalarField(add.node, "run"); run != `bash "$GITHUB_ACTION_PATH/add-infrastructure.sh"` {
		t.Errorf("the step runs %q", run)
	}
	var env []string
	for _, item := range entries(field(add.node, "env")) {
		value := onRunner(item.value.Value, root)
		for name, given := range inputs {
			value = strings.ReplaceAll(value, "${{ inputs."+name+" }}", given)
		}
		// An input the workflow leaves out reads as its default, which is
		// empty for every input the step reads.
		env = append(env, item.key.Value+"="+unsetInput.ReplaceAllString(value, ""))
	}
	return env
}

var unsetInput = regexp.MustCompile(`\$\{\{ inputs\.[a-z-]+ \}\}`)

// keptFiles are the files the step that keeps the rows uploads, on a runner
// whose temp is root.
func keptFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	for line := range strings.Lines(scalarField(field(actionSteps(t)["Keep the rows"].node, "with"), "path")) {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "${{ runner.temp }}/") {
			files = append(files, onRunner(line, root))
		}
	}
	return files
}

func TestActionCarriesTheInfrastructureFileIntoTheRows(t *testing.T) {
	s := newShell(t)
	costroidOnPath(t, s)
	agentRows, err := os.ReadFile("../comment/testdata/rows.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	rows := filepath.Join(s.root, "costroid-rows.jsonl")
	write(t, rows, string(agentRows))
	estimate := filepath.Join(s.root, "infrastructure.csv")
	write(t, estimate, estimateCSV)

	env := estimateStep(t, s.root, map[string]string{"infrastructure-file": estimate, "infrastructure-format": "focus", "infrastructure-currency": "", "infrastructure-source": "infrastructure", "infrastructure-optional": "false"})
	if code, output := s.run("add-infrastructure.sh", env...); code != 0 {
		t.Fatalf("exit %d: %s", code, output)
	}
	kept := keptFiles(t, s.root)
	if len(kept) == 0 || kept[0] != rows {
		t.Fatalf("the action keeps %v, not the rows file first", kept)
	}
	agent, estimated := 0, 0
	for line := range strings.Lines(read(t, rows)) {
		var row struct {
			Tags map[string]string `json:"Tags"`
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		switch {
		case row.Tags["costroid/agent"] != "":
			agent++
		case row.Tags["costroid/cost_basis"] == "estimate" && row.Tags["costroid/cost_source"] == "infrastructure":
			estimated++
		}
	}
	if agent != strings.Count(string(agentRows), "\n") || estimated != 1 {
		t.Errorf("the kept rows hold %d agent rows and %d estimate rows", agent, estimated)
	}

	gone := filepath.Join(s.root, "not-written.csv")
	env = estimateStep(t, s.root, map[string]string{"infrastructure-file": gone, "infrastructure-format": "focus", "infrastructure-currency": "", "infrastructure-source": "infrastructure", "infrastructure-optional": "true"})
	code, output := s.run("add-infrastructure.sh", env...)
	if code != 0 || !strings.Contains(output, "the infrastructure estimate is not available") {
		t.Fatalf("an optional file that is not there: exit %d: %s", code, output)
	}
	note := filepath.Join(s.root, "costroid-rows.infrastructure.json")
	if !strings.Contains(read(t, note), `"reason":"no_file"`) {
		t.Errorf("the note reads %s", read(t, note))
	}
	found := false
	for _, file := range kept {
		found = found || file == note
	}
	if !found {
		t.Errorf("the action keeps %v, not the note", kept)
	}

	env = estimateStep(t, s.root, map[string]string{"infrastructure-file": gone, "infrastructure-format": "focus", "infrastructure-currency": "", "infrastructure-source": "infrastructure", "infrastructure-optional": "yes"})
	if code, output := s.run("add-infrastructure.sh", env...); code != 125 || !strings.Contains(output, "infrastructure-optional must be true or false") {
		t.Errorf("infrastructure-optional yes: exit %d: %s", code, output)
	}
}

// TestActionStatesTheBillingAccountOnInfrastructureRows gives the action a
// billing-account. The estimate's rows state it, as the agent's rows do, and
// the step that prices a plan is given it too.
func TestActionStatesTheBillingAccountOnInfrastructureRows(t *testing.T) {
	s := newShell(t)
	costroidOnPath(t, s)
	rows := filepath.Join(s.root, "costroid-rows.jsonl")
	estimate := filepath.Join(s.root, "infrastructure.csv")
	write(t, estimate, estimateCSV)
	env := estimateStep(t, s.root, map[string]string{"infrastructure-file": estimate, "infrastructure-format": "focus", "infrastructure-source": "infrastructure", "infrastructure-optional": "false", "billing-account": "example-org"})
	code, output := s.run("add-infrastructure.sh", env...)
	if code != 0 || strings.Contains(output, "BillingAccountId reads unknown") {
		t.Fatalf("exit %d: %s", code, output)
	}
	var row struct {
		Account string `json:"BillingAccountId"`
	}
	if err := json.Unmarshal([]byte(read(t, rows)), &row); err != nil || row.Account != "example-org" {
		t.Errorf("the estimate's row states the billing account %q: %v", row.Account, err)
	}
	priced := field(actionSteps(t)["Estimate the infrastructure"].node, "env")
	if got := scalarField(priced, "COSTROID_BILLING_ACCOUNT"); got != "${{ inputs.billing-account }}" {
		t.Errorf("the step that prices a plan is given the billing account %q", got)
	}
}

func TestActionReadsAnHCPTerraformEstimateInTheCurrencyStated(t *testing.T) {
	s := newShell(t)
	costroidOnPath(t, s)
	rows := filepath.Join(s.root, "costroid-rows.jsonl")
	estimate := filepath.Join(s.root, "cost-estimate.json")
	write(t, estimate, read(t, "../hcpterraform/testdata/cost-estimate.json"))

	env := estimateStep(t, s.root, map[string]string{"infrastructure-file": estimate, "infrastructure-format": "hcp-terraform", "infrastructure-currency": "USD", "infrastructure-source": "", "infrastructure-optional": "false"})
	if code, output := s.run("add-infrastructure.sh", env...); code != 0 {
		t.Fatalf("exit %d: %s", code, output)
	}
	var row struct {
		ListCost        string            `json:"ListCost"`
		BillingCurrency string            `json:"BillingCurrency"`
		Tags            map[string]string `json:"Tags"`
	}
	if err := json.Unmarshal([]byte(read(t, rows)), &row); err != nil {
		t.Fatal(err)
	}
	if row.ListCost != "164.27" || row.BillingCurrency != "USD" || row.Tags["costroid/cost_source"] != "hcp-terraform" {
		t.Errorf("the row reads %+v", row)
	}
	for inputs, want := range map[[2]string]string{
		{"hcp-terraform", ""}: "infrastructure-format hcp-terraform needs infrastructure-currency",
		{"focus", "USD"}:      "infrastructure-currency is for infrastructure-format hcp-terraform",
		{"infracost", ""}:     "infrastructure-format must be focus or hcp-terraform",
	} {
		env := estimateStep(t, s.root, map[string]string{"infrastructure-file": estimate, "infrastructure-format": inputs[0], "infrastructure-currency": inputs[1], "infrastructure-source": "", "infrastructure-optional": "false"})
		if code, output := s.run("add-infrastructure.sh", env...); code != 125 || !strings.Contains(output, want) {
			t.Errorf("%v: exit %d: %s", inputs, code, output)
		}
	}
}

// TestEstimateInputsAreHeldToWhatTheStepDoes edits the estimate recipe's read
// step, and the report step of the claude-code-action recipe, whose report job
// is a step of its own, and holds lint-recipes to a finding and costroid lint
// to a note for each input that would do nothing or fail the step.
func TestEstimateInputsAreHeldToWhatTheStepDoes(t *testing.T) {
	const estimateRecipe = "github-claude-code-action-infrastructure.yml"
	source := read(t, filepath.Join(recipesDir, estimateRecipe))
	const file = "          infrastructure-file: ${{ runner.temp }}/infrastructure.csv\n"
	const optional = "          infrastructure-optional: \"true\"\n"
	const plan = "          infrastructure-plan: plan.tfplan\n"
	edits := []struct {
		recipe string
		edit
	}{
		{estimateRecipe, edit{"optional without a file", file, "", RuleInfrastructureFile}},
		{estimateRecipe, edit{"a source without a file", file + optional, "          infrastructure-source: hcp-terraform\n", RuleInfrastructureFile}},
		{estimateRecipe, edit{"a source the command refuses", optional, optional + "          infrastructure-source: HCP Terraform\n", RuleInfrastructureFile}},
		{estimateRecipe, edit{"optional neither true nor false", optional, "          infrastructure-optional: \"yes\"\n", RuleInfrastructureFile}},
		{estimateRecipe, edit{"a format without a file", file + optional, "          infrastructure-format: hcp-terraform\n", RuleInfrastructureFile}},
		{estimateRecipe, edit{"a format the action does not read", optional, optional + "          infrastructure-format: infracost\n", RuleInfrastructureFile}},
		{estimateRecipe, edit{"a currency beside a FOCUS file", optional, optional + "          infrastructure-currency: USD\n", RuleInfrastructureFile}},
		{estimateRecipe, edit{"an HCP Terraform estimate with no currency", optional, optional + "          infrastructure-format: hcp-terraform\n", RuleInfrastructureFile}},
		{"github-claude-code-action.yml", edit{"a file on the report", "          stage: report\n", "          stage: report\n" + file, RuleInfrastructureFile}},
		{estimateRecipe, edit{"a plan beside a file", file, file + plan, RuleInfrastructureFile}},
		{estimateRecipe, edit{"prices beside a file", file, file + "          infrastructure-prices: build\n", RuleInfrastructureFile}},
		{estimateRecipe, edit{"prices without a plan", file + optional, "          infrastructure-prices: build\n", RuleInfrastructureFile}},
		{estimateRecipe, edit{"a currency beside a plan", file, plan + "          infrastructure-currency: USD\n", RuleInfrastructureFile}},
		{estimateRecipe, edit{"a format beside a plan", file, plan + "          infrastructure-format: hcp-terraform\n", RuleInfrastructureFile}},
		{"github-claude-code-action.yml", edit{"a plan on the report", "          stage: report\n", "          stage: report\n" + plan, RuleInfrastructureFile}},
	}
	for _, change := range edits {
		t.Run(change.name, func(t *testing.T) {
			source := read(t, filepath.Join(recipesDir, change.recipe))
			expectRule(t, source, change.edit)
			edited := strings.Replace(source, change.from, change.to, 1)
			notes := LintCustomer("x.yml", []byte(edited)).Notes
			if !slices.ContainsFunc(notes, func(f Finding) bool { return f.Rule == RuleInfrastructureFile && f.Severity == Note }) {
				t.Errorf("costroid lint notes %v", notes)
			}
		})
	}
	stated := strings.Replace(source, optional, optional+"          infrastructure-format: hcp-terraform\n          infrastructure-currency: USD\n", 1)
	if found := LintBytes("x.yml", []byte(stated)).Findings; slices.ContainsFunc(found, func(f Finding) bool { return f.Rule == RuleInfrastructureFile }) {
		t.Errorf("an HCP Terraform estimate in USD: %v", found)
	}
	for name, edited := range map[string]string{
		"a plan":                  strings.Replace(source, file, plan, 1),
		"a plan and a bundle":     strings.Replace(source, file, plan+"          infrastructure-prices: prices\n", 1),
		"a plan and a source":     strings.Replace(source, file, plan+"          infrastructure-source: terraform\n", 1),
		"a plan from an artifact": strings.Replace(source, file, "          infrastructure-plan: ${{ runner.temp }}/plan.tfplan\n", 1),
	} {
		if found := LintBytes("x.yml", []byte(edited)).Findings; edited == source || slices.ContainsFunc(found, func(f Finding) bool { return f.Rule == RuleInfrastructureFile }) {
			t.Errorf("%s: %v", name, found)
		}
	}
	for _, kept := range []string{"${{ inputs.source }}", "hcp-terraform"} {
		edited := strings.Replace(source, optional, optional+"          infrastructure-source: "+kept+"\n", 1)
		if found := LintBytes("x.yml", []byte(edited)).Findings; slices.ContainsFunc(found, func(f Finding) bool { return f.Rule == RuleInfrastructureFile }) {
			t.Errorf("infrastructure-source %s: %v", kept, found)
		}
	}
}
