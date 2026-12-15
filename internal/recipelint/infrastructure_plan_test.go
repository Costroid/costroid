package recipelint

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

// planSteps are the action's steps that price a plan, in the order they run.
var planSteps = []string{"Read the infrastructure plan", "Restore the prices", "Estimate the infrastructure", "Keep the prices"}

// expression is a value of the action as the runner reads it: an input, a
// step's output, or the runner's temp directory.
var expression = regexp.MustCompile(`\$\{\{ (inputs\.[a-z-]+|steps\.[a-z-]+\.outputs\.[a-z-]+|runner\.temp) \}\}`)

// stepEnv is the environment the action gives a step's script on a runner
// whose temp is root, with the inputs and earlier steps' outputs given,
// named as inputs.<name> and steps.<id>.outputs.<name>. Every value it reads
// must be given.
func stepEnv(t *testing.T, step, root string, values map[string]string) []string {
	t.Helper()
	node := actionSteps(t)[step].node
	if node == nil {
		t.Fatalf("action.yml has no step %q", step)
	}
	var env []string
	for _, item := range entries(field(node, "env")) {
		value := expression.ReplaceAllStringFunc(item.value.Value, func(e string) string {
			name := expression.FindStringSubmatch(e)[1]
			if name == "runner.temp" {
				return root
			}
			given, ok := values[name]
			if !ok {
				t.Fatalf("step %q reads %s, which the test does not give", step, name)
			}
			return given
		})
		env = append(env, item.key.Value+"="+value)
	}
	return env
}

// planRun runs the plan's steps as a runner does, on a shell whose temp is
// its root.
type planRun struct {
	t      *testing.T
	s      *shell
	inputs map[string]string
	extra  []string
}

func newPlanRun(t *testing.T, s *shell, plan, prices string) *planRun {
	return &planRun{t: t, s: s, inputs: map[string]string{
		"inputs.infrastructure-plan": plan, "inputs.infrastructure-file": "", "inputs.infrastructure-prices": prices,
		"inputs.infrastructure-optional": "false", "inputs.infrastructure-source": "",
	}}
}

// step runs one step's script and answers its exit, output and outputs.
func (r *planRun) step(name string, outputs map[string]string) (int, string, map[string]string) {
	r.t.Helper()
	values := map[string]string{}
	for key, value := range r.inputs {
		values[key] = value
	}
	for key, value := range outputs {
		values[key] = value
	}
	file := filepath.Join(r.s.root, "github-output")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		r.t.Fatal(err)
	}
	env := append(stepEnv(r.t, name, r.s.root, values), "GITHUB_OUTPUT="+file)
	code, output := r.s.run("add-infrastructure.sh", append(env, r.extra...)...)
	written := map[string]string{}
	for line := range strings.Lines(read(r.t, file)) {
		if key, value, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "="); ok {
			written[key] = value
		}
	}
	return code, output, written
}

// both runs the plan step and, when it passed, the estimate step, with the
// cache as hit and restored say.
func (r *planRun) both(hit, restored string) (int, string, map[string]string) {
	r.t.Helper()
	code, output, plan := r.step("Read the infrastructure plan", nil)
	if code != 0 {
		return code, output, plan
	}
	code, more, estimated := r.step("Estimate the infrastructure", map[string]string{
		"steps.infrastructure-plan.outputs.cache-key": plan["cache-key"], "steps.infrastructure-prices.outputs.cache-hit": hit,
		"steps.infrastructure-prices.outputs.cache-matched-key": restored,
	})
	if _, err := os.Stat(filepath.Join(r.s.root, "costroid-plan.json")); !os.IsNotExist(err) {
		r.t.Errorf("the plan's JSON is still in the runner's temp directory after the estimate: %v", err)
	}
	for key, value := range plan {
		estimated["plan."+key] = value
	}
	return code, output + more, estimated
}

// estimateRows counts the rows file's estimate rows from infrastructure.
func estimateRows(t *testing.T, rows string) int {
	t.Helper()
	data, err := os.ReadFile(rows)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for line := range strings.Lines(string(data)) {
		var row struct {
			Tags map[string]string `json:"Tags"`
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		if row.Tags["costroid/cost_basis"] == "estimate" && row.Tags["costroid/cost_source"] == "infrastructure" && row.Tags["costroid/price_bundle"] != "" {
			n++
		}
	}
	return n
}

func goldenPlan(t *testing.T, name string) string {
	t.Helper()
	return read(t, filepath.Join("..", "infra", "estimate", "testdata", "plans", name, "plan.json"))
}

// TestTheActionsPlanStepsRunInOrderAndKeepNoPlan holds the plan's steps to
// their place: after the agent's rows are written and before they are kept,
// each in order, the cache's two steps pinned, and neither the plan nor the
// prices among the files kept.
func TestTheActionsPlanStepsRunInOrderAndKeepNoPlan(t *testing.T) {
	steps := actionSteps(t)
	last := steps["Add the infrastructure estimate"].index
	for _, name := range planSteps {
		step := steps[name]
		if step.node == nil || step.index <= last {
			t.Fatalf("step %q is missing or out of order", name)
		}
		last = step.index
	}
	if last > steps["Keep the rows"].index {
		t.Errorf("the prices are kept after the rows")
	}
	for _, name := range []string{"Restore the prices", "Keep the prices"} {
		uses := scalarField(steps[name].node, "uses")
		if !regexp.MustCompile(`^actions/cache/(restore|save)@[0-9a-f]{40}$`).MatchString(uses) {
			t.Errorf("%s uses %q", name, uses)
		}
		if path := scalarField(field(steps[name].node, "with"), "path"); path != "${{ runner.temp }}/costroid-prices" {
			t.Errorf("%s keeps %q", name, path)
		}
	}
	if condition := scalarField(steps["Read the infrastructure plan"].node, "if"); !strings.Contains(condition, "inputs.infrastructure-plan != ''") || strings.Contains(condition, "inputs.stage == 'report'") {
		t.Errorf("the plan step runs if %s", condition)
	}
	for _, kept := range keptFiles(t, "/tmp") {
		if strings.Contains(kept, "plan") || strings.Contains(kept, "prices") {
			t.Errorf("the action keeps %s", kept)
		}
	}
}

// TestActionPricesAPlanIntoTheRows prices the lb-typical golden through the
// action's own steps: from a bundle the workflow names, then from prices the
// estimate step builds from a mirror of the price list, then from the bundle
// the cache kept today, then, with the price list down, from the one it kept
// on an earlier day.
func TestActionPricesAPlanIntoTheRows(t *testing.T) {
	s := newShell(t)
	costroidOnPath(t, s)
	planFile := filepath.Join(s.root, "plan.json")
	write(t, planFile, goldenPlan(t, "lb-typical"))
	rows := filepath.Join(s.root, "costroid-rows.jsonl")

	run := newPlanRun(t, s, planFile, estimatetest.Bundle(t))
	code, output, outputs := run.both("", "")
	if code != 0 || estimateRows(t, rows) == 0 || outputs["plan.cache-key"] != "" {
		t.Fatalf("from a bundle: exit %d, %d rows, outputs %v:\n%s", code, estimateRows(t, rows), outputs, output)
	}
	named := estimateRows(t, rows)
	os.Remove(rows)

	server := httptest.NewServer(estimatetest.PriceList(t))
	run = newPlanRun(t, s, planFile, "build")
	run.extra = []string{"COSTROID_PRICE_LIST=" + server.URL}
	code, output, outputs = run.both("", "")
	today := time.Now().UTC().Format("2006-01-02")
	key, restore := outputs["plan.cache-key"], outputs["plan.cache-restore"]
	if code != 0 || estimateRows(t, rows) != named || outputs["built"] != "true" ||
		!strings.HasSuffix(key, "-"+today) || restore != strings.TrimSuffix(key, today) || !strings.HasPrefix(key, "costroid-prices-v1-") {
		t.Fatalf("built: exit %d, %d rows, outputs %v:\n%s", code, estimateRows(t, rows), outputs, output)
	}
	if !strings.Contains(output, "costroid: reading AWSELB eu-central-1-ist-1, ") || strings.Contains(output, "AmazonEC2") {
		t.Errorf("the build read other than the plan needs:\n%s", output)
	}
	os.Remove(rows)

	code, output, outputs = run.both("true", key)
	if code != 0 || estimateRows(t, rows) != named || outputs["built"] != "" || strings.Contains(output, "costroid: reading") ||
		!strings.Contains(output, "costroid: the cache kept today's prices for this plan, so none were built") {
		t.Fatalf("from the cache: exit %d, %d rows, outputs %v:\n%s", code, estimateRows(t, rows), outputs, output)
	}
	os.Remove(rows)

	server.Close()
	code, output, outputs = run.both("false", restore+"2026-12-14")
	if code != 0 || estimateRows(t, rows) != named || outputs["built"] != "" ||
		!strings.Contains(output, "costroid: warning: the prices could not be built, so the estimate reads the bundle the cache kept as "+restore+"2026-12-14, the day it names") {
		t.Fatalf("with the price list down: exit %d, %d rows, outputs %v:\n%s", code, estimateRows(t, rows), outputs, output)
	}
	os.Remove(rows)
	if err := os.RemoveAll(filepath.Join(s.root, "costroid-prices")); err != nil {
		t.Fatal(err)
	}
	if code, output, _ = run.both("", ""); code != 125 || estimateRows(t, rows) != 0 {
		t.Errorf("with the price list down and no cache: exit %d:\n%s", code, output)
	}
	run.inputs["inputs.infrastructure-optional"] = "true"
	code, output, _ = run.both("", "")
	note := filepath.Join(s.root, "costroid-rows.infrastructure.json")
	if code != 0 || estimateRows(t, rows) != 0 || !strings.Contains(output, "costroid: the prices could not be built, and infrastructure-optional is true") || !strings.Contains(read(t, note), `"reason":"no_file"`) {
		t.Errorf("optional, with the price list down and no cache: exit %d:\n%s", code, output)
	}
}

// TestActionReadsASavedPlanWithShowInItsDirectory gives the plan step a saved
// plan, which starts with PK as a zip does, and a terraform on PATH that
// writes the golden's JSON only when run in the plan's directory.
func TestActionReadsASavedPlanWithShowInItsDirectory(t *testing.T) {
	s := newShell(t)
	costroidOnPath(t, s)
	dir := filepath.Join(s.root, "infra")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	saved := filepath.Join(dir, "plan.tfplan")
	write(t, saved, "PK\x03\x04 a saved plan")
	json := filepath.Join(s.root, "golden.json")
	write(t, json, goldenPlan(t, "minimal"))
	s.stub("terraform", `[[ $* == "show -json -no-color plan.tfplan" && $PWD == `+dir+` ]] || { echo "│ Error: Failed to load plugin schemas" >&2; exit 1; }
cat `+json)
	rows := filepath.Join(s.root, "costroid-rows.jsonl")
	run := newPlanRun(t, s, saved, estimatetest.Bundle(t))
	if code, output, _ := run.both("", ""); code != 0 || estimateRows(t, rows) == 0 {
		t.Fatalf("exit %d, %d rows:\n%s", code, estimateRows(t, rows), output)
	}
}

// TestActionRefusesAPlanItCannotReadEachWithItsSentence gives the plan step
// each plan it refuses. Each refusal exits 125; with infrastructure-optional
// true, each but two inputs at once lets the job go on, and the estimate step
// leaves the note that the estimate is not available.
func TestActionRefusesAPlanItCannotReadEachWithItsSentence(t *testing.T) {
	s := newShell(t)
	costroidOnPath(t, s)
	dir := filepath.Join(s.root, "infra")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	saved, text, notPlan := filepath.Join(dir, "plan.tfplan"), filepath.Join(s.root, "plan.txt"), filepath.Join(s.root, "state.json")
	write(t, saved, "PK\x03\x04 a saved plan")
	write(t, text, "Terraform will perform the following actions:\n")
	write(t, notPlan, `{"version":4,"terraform_version":"1.17.3"}`)
	// tools holds the commands the script runs, and no terraform or tofu.
	tools := filepath.Join(s.root, "tools")
	if err := os.Mkdir(tools, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"bash", "cat", "cp", "rm", "mv", "head", "tr", "dirname", "basename", "grep", "sed", "date", "costroid"} {
		path, err := exec.LookPath(name)
		for _, dir := range []string{"/usr/bin", "/bin"} {
			if _, found := os.Stat(filepath.Join(dir, name)); found == nil {
				path, err = filepath.Join(dir, name), nil
				break
			}
		}
		if name == "costroid" {
			path, err = filepath.Join(s.bin, "costroid"), nil
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(tools, name)); err != nil {
			t.Fatal(err)
		}
	}
	failing := filepath.Join(s.root, "failing")
	if err := os.Mkdir(failing, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(failing, "terraform"), []byte("#!/usr/bin/env bash\necho '╷' >&2\necho '│ Error: Failed to load plugin schemas' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, plan, file, prices, path, want string
		always                               bool
	}{
		{"no plan", filepath.Join(s.root, "gone.tfplan"), "", "build", "", "infrastructure-plan names " + filepath.Join(s.root, "gone.tfplan") + ", which does not exist", false},
		{"text", text, "", "build", "", "infrastructure-plan " + text + " is neither terraform show -json output nor a saved plan file: save one with terraform plan -out=plan.tfplan", false},
		{"no tool", saved, "", "build", tools, "infrastructure-plan " + saved + " is a saved plan, and neither terraform nor tofu is on PATH to read it: name its terraform show -json output instead", false},
		{"show fails", saved, "", "build", failing + ":" + tools, "terraform show -json could not read plan.tfplan in " + dir + "/: Error: Failed to load plugin schemas", false},
		{"not a plan", notPlan, "", "build", "", "infrastructure-plan " + notPlan + " is not a plan costroid can read, as the line above says", false},
		{"both", text, "infrastructure.csv", "build", "", "name infrastructure-file or infrastructure-plan, not both: each is an estimate of the same change", true},
		{"no bundle", text, "", dir, "", "infrastructure-prices names " + dir + ", which holds no price bundle", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rows := filepath.Join(s.root, "costroid-rows.jsonl")
			note := filepath.Join(s.root, "costroid-rows.infrastructure.json")
			for _, optional := range []string{"false", "true"} {
				os.Remove(note)
				run := newPlanRun(t, s, c.plan, c.prices)
				run.inputs["inputs.infrastructure-file"] = c.file
				run.inputs["inputs.infrastructure-optional"] = optional
				if c.path != "" {
					run.extra = []string{"PATH=" + c.path}
				}
				code, output, _ := run.both("", "")
				switch {
				case !strings.Contains(output, "costroid: "+c.want+"\n"):
					t.Errorf("optional %s: no %q in:\n%s", optional, c.want, output)
				case optional == "false" || c.always:
					if code != 125 {
						t.Errorf("optional %s: exit %d:\n%s", optional, code, output)
					}
				case code != 0 || !strings.Contains(read(t, note), `"reason":"no_file"`):
					t.Errorf("optional: exit %d, and no note:\n%s", code, output)
				}
				if estimateRows(t, rows) != 0 {
					t.Errorf("optional %s: rows were added", optional)
				}
				if c.plan == saved && optional == "false" {
					if _, err := os.Stat(filepath.Join(s.root, "costroid-plan.json")); !os.IsNotExist(err) {
						t.Errorf("a refused plan left its JSON: %v", err)
					}
				}
			}
		})
	}
	// A plan with nothing to price is no refusal: no prices are built and
	// no rows added, and the plan's resources are named.
	unmapped := filepath.Join(s.root, "unmapped.json")
	write(t, unmapped, `{"format_version":"1.2","terraform_version":"1.17.3","resource_changes":[{"address":"aws_s3_bucket.logs","mode":"managed","type":"aws_s3_bucket","provider_name":"registry.terraform.io/hashicorp/aws","change":{"actions":["create"],"before":null,"after":{"bucket":"logs"},"after_unknown":{}}}],"configuration":{"provider_config":{"aws":{"name":"aws","expressions":{"region":{"constant_value":"eu-central-1"}}}}}}`)
	run := newPlanRun(t, s, unmapped, "build")
	code, output, outputs := run.both("", "")
	if code != 0 || outputs["plan.cache-key"] != "" || estimateRows(t, filepath.Join(s.root, "costroid-rows.jsonl")) != 0 ||
		!strings.Contains(output, "costroid: aws_s3_bucket.logs is not priced: no mapping prices aws_s3_bucket of hashicorp/aws yet") ||
		slices.Contains(strings.Fields(output), "reading") {
		t.Errorf("a plan with nothing to price: exit %d, outputs %v:\n%s", code, outputs, output)
	}
}
