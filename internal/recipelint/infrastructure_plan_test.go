package recipelint

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/focusfile"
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
		"inputs.infrastructure-optional": "false", "inputs.infrastructure-source": "", "inputs.billing-account": "",
		"inputs.infrastructure-project": "", "steps.project.outputs.suffix": "",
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
		"steps.infrastructure-prices.outputs.cache-matched-key": restored, "steps.infrastructure-plan.outputs.unavailable": plan["unavailable"],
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
// the cache kept today, then from prices built again when that bundle no
// longer matches its manifest, then, with the price list down, from the one
// the cache kept on an earlier day.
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

	shards, err := filepath.Glob(filepath.Join(s.root, "costroid-prices", "*", "aws", "AWSELB", "eu-central-1", "*.parquet"))
	if err != nil || len(shards) == 0 {
		t.Fatalf("no shard to damage: %v", err)
	}
	damaged := []byte(read(t, shards[0]))
	damaged[len(damaged)/2] ^= 0xff
	write(t, shards[0], string(damaged))
	code, output, outputs = run.both("true", key)
	if code != 0 || estimateRows(t, rows) != named || outputs["built"] != "true" ||
		!strings.Contains(output, "costroid: warning: the bundle the cache kept as "+key+" does not match its manifest, so it is not used") {
		t.Fatalf("from a damaged cache: exit %d, %d rows, outputs %v:\n%s", code, estimateRows(t, rows), outputs, output)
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
	if code != 0 || estimateRows(t, rows) != 0 || !strings.Contains(output, "costroid: the prices could not be built, and infrastructure-optional is true") || !strings.Contains(read(t, note), `"reason":"prices_not_built"`) {
		t.Errorf("optional, with the price list down and no cache: exit %d:\n%s", code, output)
	}
}

// TestTheActionsCopyOfAPlanKeepsItsTime copies the plan as the action does. The
// estimate refuses a plan older than the checkout, so a copy that is newer than
// its plan would pass for one of the commit.
func TestTheActionsCopyOfAPlanKeepsItsTime(t *testing.T) {
	s := newShell(t)
	costroidOnPath(t, s)
	planFile := filepath.Join(s.root, "plan.json")
	write(t, planFile, goldenPlan(t, "lb-typical"))
	made := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	if err := os.Chtimes(planFile, made, made); err != nil {
		t.Fatal(err)
	}
	if code, output, _ := newPlanRun(t, s, planFile, estimatetest.Bundle(t)).step("Read the infrastructure plan", nil); code != 0 {
		t.Fatalf("exit %d:\n%s", code, output)
	}
	kept, err := os.Stat(filepath.Join(s.root, "costroid-plan.json"))
	if err != nil || !kept.ModTime().Equal(made) {
		t.Errorf("the copy is of %v (%v), and the plan of %v", kept.ModTime(), err, made)
	}
}

// TestActionLeavesTheKeyNoteForAGooglePlanWithoutIt prices the gce-minimal
// golden through the action's own steps with no COSTROID_GCP_API_KEY, as on
// a fork's pull request that gets no secret. The job goes on: the build sets
// Google's prices aside, no rows are added, and the note's reason is the key,
// which the comment states without naming another provider's price list.
func TestActionLeavesTheKeyNoteForAGooglePlanWithoutIt(t *testing.T) {
	s := newShell(t)
	costroidOnPath(t, s)
	planFile := filepath.Join(s.root, "plan.json")
	write(t, planFile, goldenPlan(t, "gce-minimal"))
	rows := filepath.Join(s.root, "costroid-rows.jsonl")
	note := filepath.Join(s.root, "costroid-rows.infrastructure.json")

	run := newPlanRun(t, s, planFile, "build")
	run.extra = []string{"COSTROID_PRICE_LIST=http://127.0.0.1:9", "COSTROID_GCP_API_KEY="}
	code, output, outputs := run.both("", "")
	if code != 0 || estimateRows(t, rows) != 0 || outputs["plan.cache-key"] == "" {
		t.Fatalf("exit %d, %d rows, outputs %v:\n%s", code, estimateRows(t, rows), outputs, output)
	}
	if !strings.Contains(read(t, note), `"reason":"price_key_not_set"`) {
		t.Errorf("the note does not name the key:\n%s", read(t, note))
	}
	if strings.Contains(output, "AWS") || strings.Contains(output, "costroid: reading") {
		t.Errorf("the job read or named another provider's price list:\n%s", output)
	}
}

// TestActionReadsASavedPlanWithShowInItsDirectory gives the plan step a saved
// plan, which starts with PK as a zip does, and a terraform on PATH that
// writes the golden's JSON only when run in the plan's directory. A wrapper
// a setup action installs as terraform or tofu is passed over for the
// binary it moved aside, and a name that starts with a hyphen is read as a
// file.
func TestActionReadsASavedPlanWithShowInItsDirectory(t *testing.T) {
	s := newShell(t)
	costroidOnPath(t, s)
	dir := filepath.Join(s.root, "infra")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	json := filepath.Join(s.root, "golden.json")
	write(t, json, goldenPlan(t, "minimal"))
	rows := filepath.Join(s.root, "costroid-rows.jsonl")
	bundle := estimatetest.Bundle(t)
	wrapper := `echo "::debug::the wrapper ran"; echo "stdout<<EOF"`
	for _, c := range []struct{ file, tool, wrapped string }{
		{"plan.tfplan", "terraform", ""},
		{"-plan.tfplan", "terraform", ""},
		{"plan.tfplan", "terraform-bin", "terraform"},
		{"plan.tfplan", "tofu-bin", "tofu"},
	} {
		saved := filepath.Join(dir, c.file)
		write(t, saved, "PK\x03\x04 a saved plan")
		s.stub(c.tool, `[[ $* == "show -json -no-color ./`+c.file+`" && $PWD == `+dir+` ]] || { echo "│ Error: Failed to load plugin schemas" >&2; exit 1; }
cat `+json)
		if c.wrapped != "" {
			s.stub(c.wrapped, wrapper)
		}
		os.Remove(rows)
		run := newPlanRun(t, s, saved, bundle)
		if code, output, _ := run.both("", ""); code != 0 || estimateRows(t, rows) == 0 {
			t.Errorf("%s with %s: exit %d, %d rows:\n%s", c.file, c.tool, code, estimateRows(t, rows), output)
		}
		for _, name := range []string{c.tool, c.wrapped} {
			if name != "" {
				os.Remove(filepath.Join(s.bin, name))
			}
		}
		os.Remove(saved)
	}
}

// TestActionRefusesAPlanItCannotReadEachWithItsSentence gives the plan step
// each plan it refuses. Each refusal exits 125; with infrastructure-optional
// true, each but two inputs at once lets the job go on, and the estimate step
// leaves the note that the estimate is not available, with the refusal's own
// reason, which the comment states in its own sentence.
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
	priced := filepath.Join(s.root, "priced.json")
	write(t, priced, goldenPlan(t, "minimal"))
	write(t, notPlan, `{"version":4,"terraform_version":"1.17.3"}`)
	// What terraform show -json prints of the plan a step with no credential
	// saves.
	failed := filepath.Join(s.root, "failed.json")
	write(t, failed, `{"format_version":"1.2","terraform_version":"1.17.3","planned_values":{"root_module":{}},"configuration":{"root_module":{}},"applyable":false,"complete":false,"errored":true}`)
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
		name, plan, file, prices, path, want, reason string
		always                                       bool
	}{
		{"no plan", filepath.Join(s.root, "gone.tfplan"), "", "build", "", "infrastructure-plan names " + filepath.Join(s.root, "gone.tfplan") + ", which does not exist", focusfile.ReasonNoFile, false},
		{"text", text, "", "build", "", "infrastructure-plan " + text + " is neither terraform show -json output nor a saved plan file: save one with terraform plan -out=plan.tfplan", focusfile.ReasonNotAPlanFile, false},
		{"no tool", saved, "", "build", tools, "infrastructure-plan " + saved + " is a saved plan, and neither terraform nor tofu is on PATH to read it: name its terraform show -json output instead", focusfile.ReasonNoTerraform, false},
		{"show fails", saved, "", "build", failing + ":" + tools, "terraform show -json could not read plan.tfplan in " + dir + "/: Error: Failed to load plugin schemas", focusfile.ReasonShowFailed, false},
		{"not a plan", notPlan, "", "build", "", "costroid cannot read infrastructure-plan " + notPlan + " or its usage file, as the line above says", focusfile.ReasonPlanUnreadable, false},
		{"a plan that failed", failed, "", "build", "", "infrastructure-plan " + failed + " is of a plan that ended in an error, as the line above says: read the log of the step that plans", focusfile.ReasonPlanFailed, false},
		{"both", text, "infrastructure.csv", "build", "", "name infrastructure-file or infrastructure-plan, not both: each is an estimate of the same change", "", true},
		{"no bundle", priced, "", dir, "", "infrastructure-prices names " + dir + ", which holds no price bundle", focusfile.ReasonNoPriceBundle, false},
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
				case code != 0 || !strings.Contains(read(t, note), `"reason":"`+c.reason+`"`):
					t.Errorf("optional: exit %d, and no note of %s:\n%s", code, c.reason, output)
				default:
					written, err := focusfile.ParseEstimateNote([]byte(read(t, note)))
					if err != nil || !strings.Contains(output, "costroid: the infrastructure estimate is not available: "+written.Sentence()+".") {
						t.Errorf("optional: the note %+v, %v, is not said in:\n%s", written, err, output)
					}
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
	// no rows added, the plan's resources are named, and the note says so.
	unmapped := filepath.Join(s.root, "unmapped.json")
	write(t, unmapped, `{"format_version":"1.2","terraform_version":"1.17.3","resource_changes":[{"address":"aws_workspaces_workspace.logs","mode":"managed","type":"aws_workspaces_workspace","provider_name":"registry.terraform.io/hashicorp/aws","change":{"actions":["create"],"before":null,"after":{"bucket":"logs"},"after_unknown":{}}}],"configuration":{"provider_config":{"aws":{"name":"aws","expressions":{"region":{"constant_value":"eu-central-1"}}}}}}`)
	// The path of a bundle an earlier step was to build holds none either,
	// as a build for such a plan writes nothing.
	for _, prices := range []string{"build", filepath.Join(s.root, "no-prices")} {
		note := filepath.Join(s.root, "costroid-rows.infrastructure.json")
		os.Remove(note)
		run := newPlanRun(t, s, unmapped, prices)
		code, output, outputs := run.both("", "")
		if code != 0 || outputs["plan.cache-key"] != "" || estimateRows(t, filepath.Join(s.root, "costroid-rows.jsonl")) != 0 ||
			!strings.Contains(output, "costroid: aws_workspaces_workspace.logs is not priced: no mapping prices aws_workspaces_workspace of hashicorp/aws yet") ||
			slices.Contains(strings.Fields(output), "reading") ||
			!strings.Contains(read(t, note), `"reason":"nothing_priced"`) {
			t.Errorf("a plan with nothing to price, prices %s: exit %d, outputs %v:\n%s", prices, code, outputs, output)
		}
	}
	// Neither is a change set with no change, and its note says that nothing
	// changes, not that something has no price.
	unchanged := filepath.Join(s.root, "unchanged.json")
	write(t, unchanged, `{"Changes": []}`)
	for _, prices := range []string{"build", filepath.Join(s.root, "no-prices")} {
		note := filepath.Join(s.root, "costroid-rows.infrastructure.json")
		os.Remove(note)
		run := newPlanRun(t, s, unchanged, prices)
		code, output, outputs := run.both("", "")
		if code != 0 || outputs["plan.cache-key"] != "" || outputs["plan.unavailable"] != "" || estimateRows(t, filepath.Join(s.root, "costroid-rows.jsonl")) != 0 ||
			!strings.Contains(output, "costroid: there is no infrastructure estimate: the template changes nothing in the stack, so there is nothing to price.") ||
			!strings.Contains(read(t, note), `"reason":"infrastructure_unchanged"`) {
			t.Errorf("a change set with no change, prices %s: exit %d, outputs %v:\n%s", prices, code, outputs, output)
		}
	}
}

// TestAFailedPriceBuildLeavesNoPartialBundle has the estimate step build
// prices from a price list that answers with no price file, as a list that
// is down or moved does. The build fails, and the step leaves nothing of it
// in the runner's temp: the next step that keeps the prices, and any later
// job on a runner that is not wiped, finds no half-built bundle there.
func TestAFailedPriceBuildLeavesNoPartialBundle(t *testing.T) {
	s := newShell(t)
	costroidOnPath(t, s)
	planFile := filepath.Join(s.root, "plan.json")
	write(t, planFile, goldenPlan(t, "lb-typical"))
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	for _, optional := range []string{"false", "true"} {
		run := newPlanRun(t, s, planFile, "build")
		run.inputs["inputs.infrastructure-optional"] = optional
		run.extra = []string{"COSTROID_PRICE_LIST=" + server.URL}
		code, output, _ := run.both("", "")
		if want := map[string]int{"false": 125, "true": 0}[optional]; code != want {
			t.Errorf("infrastructure-optional %s: exit %d, want %d:\n%s", optional, code, want, output)
		}
		left, err := filepath.Glob(filepath.Join(s.root, "costroid-prices*"))
		if err != nil {
			t.Fatal(err)
		}
		if len(left) > 0 {
			t.Errorf("infrastructure-optional %s: the failed build left %v in the runner's temp", optional, left)
		}
	}
}

// TestAProjectKeepsItsRowsApart runs the action's steps for two projects as two
// jobs of a matrix do. Each keeps files of its own name, which the install
// takes, and its rows and its note name the project.
func TestAProjectKeepsItsRowsApart(t *testing.T) {
	names := regexp.MustCompile(`^-[0-9a-f]{16}$`)
	seen := map[string]bool{}
	for _, project := range []string{"environments/dev", "environments/prod"} {
		s := newShell(t)
		costroidOnPath(t, s)
		output := filepath.Join(s.root, "github-output")
		step := actionSteps(t)["Name the project's rows"].node
		if code, said := s.runLines(s.root, []string{scalarField(step, "run")}, "COSTROID_INFRASTRUCTURE_PROJECT="+project, "GITHUB_OUTPUT="+output); code != 0 {
			t.Fatalf("exit %d: %s", code, said)
		}
		suffix := strings.TrimSpace(strings.TrimPrefix(read(t, output), "suffix="))
		if !names.MatchString(suffix) || seen[suffix] {
			t.Fatalf("%s: the rows go by %q", project, suffix)
		}
		seen[suffix] = true
		priced := filepath.Join(s.root, "plan.json")
		write(t, priced, goldenPlan(t, "minimal"))
		for name, plan := range map[string]string{"priced": priced, "missing": filepath.Join(s.root, "none.tfplan")} {
			r := newPlanRun(t, s, plan, estimatetest.Bundle(t))
			r.inputs["inputs.infrastructure-optional"], r.inputs["inputs.infrastructure-project"], r.inputs["steps.project.outputs.suffix"] = "true", project, suffix
			if code, said, _ := r.both("", ""); code != 0 {
				t.Fatalf("%s, %s: exit %d: %s", project, name, code, said)
			}
			file, want := ".jsonl", `"costroid/project":"`+project+`"`
			if name == "missing" {
				file, want = ".infrastructure.json", `"project":"`+project+`"`
			}
			if held := read(t, filepath.Join(s.root, "costroid-rows"+suffix+file)); !strings.Contains(strings.ReplaceAll(held, `": "`, `":"`), want) {
				t.Errorf("%s, %s: no %s in\n%.600s", project, name, want, held)
			}
		}
	}
}

// TestLintKeepsTheProjectsOfAMatrixTogether takes away, one at a time, the
// lines that tell several plans apart, and adds each where it does nothing.
func TestLintKeepsTheProjectsOfAMatrixTogether(t *testing.T) {
	source := read(t, filepath.Join(recipesDir, planRecipe))
	const (
		plan, project = "          infrastructure-plan: ${{ env.TF_DIRECTORY }}/plan.tfplan\n", "          infrastructure-project: ${{ matrix.directory }}\n"
		ingest        = "          stage: ingest\n"
		report        = "      agent-result: none\n"
		result        = "plan-result: ${{ needs.plan.result }}\n"
		time          = "    timeout-minutes: 30\n"
		matrix        = "    strategy:\n      matrix:\n        directory: [dev, prod]\n"
	)
	for _, line := range []string{plan, ingest, report, time} {
		if strings.Count(source, line) != 1 {
			t.Fatalf("%q stands %d times in the recipe", line, strings.Count(source, line))
		}
	}
	several := strings.NewReplacer(plan, plan+project, ingest, ingest+"          "+result, report, report+"      "+result, time, time+matrix).Replace(source)
	if findings := LintBytes("x.yml", []byte(several)).Findings; len(findings) != 0 {
		t.Fatalf("a workflow of several directories: %v", findings)
	}
	for _, change := range []edit{
		{"a matrix that names no project", project, "", RuleInfrastructureFile},
		{"an ingest job that is not told", ingest + "          " + result, ingest, RuleInfrastructureFile},
		{"a report job that is not told", report + "      " + result, report, RuleInfrastructureFile},
		{"a project of a file", plan, "          infrastructure-file: estimate.csv\n", RuleInfrastructureFile},
	} {
		expectRule(t, several, change)
	}
	expectRule(t, source, edit{"a result of one plan", report, report + "      " + result, RuleInfrastructureFile})

	// The agent's job keeps its rows under the name that a plan without a project has.
	agents := read(t, filepath.Join(recipesDir, "github-claude-code-action.yml"))
	job := source[strings.Index(source, "  plan:\n"):strings.Index(source, "  ingest:\n")]
	beside := strings.Replace(agents, "  ingest:\n", strings.ReplaceAll(strings.Replace(job, plan, plan+"          infrastructure-project: infra\n", 1), "${{ env.TF_DIRECTORY }}", "infra")+"  ingest:\n", 1)
	for _, stage := range []string{ingest, "          stage: report\n"} {
		beside = strings.Replace(beside, stage, stage+"          "+result, 1)
	}
	if findings := LintBytes("x.yml", []byte(beside)).Findings; len(findings) != 0 {
		t.Fatalf("a plan beside an agent: %v", findings)
	}
	expectRule(t, beside, edit{"a plan under the agent's name", "          infrastructure-project: infra\n", "", RuleInfrastructureFile})
}

// TestActionReadsTheUsageFileBesideThePlan prices a saved plan's directory with
// a usage file in it, then with one at the workspace's root too, which is read
// first. Each time the log names the file and both of the plan's steps read it.
// TestActionPricesEachPlanOfADirectory gives the action the directory
// Terragrunt keeps the plans of a run in. It prices each, leaves them where
// they are. A name given for the job keeps its rows apart and names no project.
func TestActionPricesEachPlanOfADirectory(t *testing.T) {
	s := newShell(t)
	costroidOnPath(t, s)
	directory := filepath.Join(s.root, "terragrunt-plans")
	for _, unit := range []string{"dev", "prod"} {
		if err := os.MkdirAll(filepath.Join(directory, "@HEAD", unit), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(directory, "@HEAD", unit, "tfplan.json"), goldenPlan(t, "update"))
	}
	write(t, filepath.Join(directory, "units.json"), `[{"Name": "dev", "Result": "succeeded"}, {"Name": "prod", "Result": "succeeded"}, {"Name": "edge", "Result": "failed"}]`)
	r := newPlanRun(t, s, directory, estimatetest.Bundle(t))
	code, said, _ := r.both("", "")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, said)
	}
	rows := read(t, filepath.Join(s.root, "costroid-rows.jsonl"))
	for _, unit := range []string{"dev", "prod"} {
		if !strings.Contains(rows, `"costroid/project":"`+unit+`"`) {
			t.Errorf("no row names %s:\n%.900s", unit, rows)
		}
		if _, err := os.Stat(filepath.Join(directory, "@HEAD", unit, "tfplan.json")); err != nil {
			t.Error(err)
		}
	}
	if note := read(t, filepath.Join(s.root, "costroid-rows.infrastructure.json")); !strings.Contains(note, `"edge"`) || !strings.Contains(note, "plan_failed") {
		t.Errorf("the note reads %s", note)
	}
	r.inputs["inputs.infrastructure-project"] = "dev edge"
	if code, said, _ := r.both("", ""); code != 0 {
		t.Fatalf("a name beside a directory: exit %d: %s", code, said)
	}
	if again := read(t, filepath.Join(s.root, "costroid-rows.jsonl")); strings.Contains(again, `"dev edge"`) || !strings.Contains(again, `"costroid/project":"prod"`) {
		t.Errorf("the name of the job names a project:\n%.900s", again)
	}
	r = newPlanRun(t, s, t.TempDir(), estimatetest.Bundle(t))
	r.inputs["inputs.infrastructure-optional"] = "true"
	if code, said, outputs := r.both("", ""); code != 0 || !strings.Contains(said, "costroid cannot read the plans in infrastructure-plan ") || outputs["plan.unavailable"] != "no_file" {
		t.Errorf("a directory with no plan: exit %d, unavailable %q: %s", code, outputs["plan.unavailable"], said)
	}
}

// TestActionPricesTheRedactedPlanOfHCPTerraform gives the action the plan HCP
// Terraform gives to a token that only reads, which holds no configuration.
// The action reads it beside the .tf files and leaves it there.
func TestActionPricesTheRedactedPlanOfHCPTerraform(t *testing.T) {
	s := newShell(t)
	costroidOnPath(t, s)
	var whole map[string]json.RawMessage
	if err := json.Unmarshal([]byte(goldenPlan(t, "update")), &whole); err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	plan := filepath.Join(directory, "plan.json")
	write(t, plan, `{"plan_format_version": "1.2", "resource_changes": `+string(whole["resource_changes"])+`}`)
	r := newPlanRun(t, s, plan, estimatetest.Bundle(t))
	r.inputs["inputs.infrastructure-optional"] = "true"
	if code, said, outputs := r.both("", ""); code != 0 || !strings.Contains(said, "write it into the directory of the .tf files it was made of") || outputs["plan.unavailable"] != "plan_unreadable" {
		t.Errorf("with no .tf file: exit %d, unavailable %q: %s", code, outputs["plan.unavailable"], said)
	}
	source, err := os.ReadFile(filepath.Join("..", "infra", "estimate", "testdata", "plans", "update", "main.tf"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(directory, "main.tf"), string(source))
	rows := filepath.Join(s.root, "costroid-rows.jsonl")
	os.Remove(rows)
	if code, said, _ := r.both("", ""); code != 0 || estimateRows(t, rows) == 0 {
		t.Fatalf("exit %d: %s", code, said)
	}
	if _, err := os.Stat(plan); err != nil {
		t.Error(err)
	}
}

func TestActionReadsTheUsageFileBesideThePlan(t *testing.T) {
	s := newShell(t)
	costroidOnPath(t, s)
	workspace, bundle := t.TempDir(), estimatetest.Bundle(t)
	script, err := filepath.Abs(filepath.Join(actionDir, "add-infrastructure.sh"))
	if err != nil {
		t.Fatal(err)
	}
	usage := func(gigabytes string) string {
		return "version: 1\nresources:\n  aws_nat_gateway.main:\n    data_processed_gb: " + gigabytes + "\n"
	}
	if err := os.Mkdir(filepath.Join(workspace, "infra"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(workspace, "infra", "plan.json"), goldenPlan(t, "update"))
	write(t, filepath.Join(workspace, "infra", "costroid-usage.yaml"), usage("200"))
	estimated := func() (string, string) {
		r := newPlanRun(t, s, "infra/plan.json", bundle)
		rows := filepath.Join(s.root, "costroid-rows.jsonl")
		os.Remove(rows)
		log := ""
		for _, name := range []string{"Read the infrastructure plan", "Estimate the infrastructure"} {
			r.inputs["steps.infrastructure-plan.outputs.cache-key"], r.inputs["steps.infrastructure-prices.outputs.cache-hit"] = "", ""
			r.inputs["steps.infrastructure-prices.outputs.cache-matched-key"], r.inputs["steps.infrastructure-plan.outputs.unavailable"] = "", ""
			env := append(stepEnv(t, name, s.root, r.inputs), "PATH="+s.bin+":"+os.Getenv("PATH"), "GITHUB_OUTPUT="+filepath.Join(s.root, "github-output"))
			code, said := s.runLines(workspace, []string{"bash '" + script + "'"}, env...)
			if code != 0 {
				t.Fatalf("%s: exit %d: %s", name, code, said)
			}
			log += said
		}
		return log, read(t, rows)
	}
	log, rows := estimated()
	if !strings.Contains(log, "costroid: read the usage file infra/costroid-usage.yaml\n") || !strings.Contains(rows, `"PricingQuantity":"200"`) {
		t.Errorf("beside the plan: the log reads\n%s\nand the rows are\n%s", log, rows)
	}
	write(t, filepath.Join(workspace, "costroid-usage.yaml"), usage("100"))
	if log, rows = estimated(); !strings.Contains(log, "costroid: read the usage file costroid-usage.yaml\n") || !strings.Contains(rows, `"PricingQuantity":"100"`) {
		t.Errorf("at the root: the log reads\n%s\nand the rows are\n%s", log, rows)
	}
	// The step that names the cache's key reads the same file as the estimate.
	write(t, filepath.Join(workspace, "costroid-usage.yaml"), "version: 1\nresources:\n  aws_nat_gateway:\n    no_such_key: 1\n")
	r := newPlanRun(t, s, "infra/plan.json", bundle)
	env := append(stepEnv(t, "Read the infrastructure plan", s.root, r.inputs), "PATH="+s.bin+":"+os.Getenv("PATH"), "GITHUB_OUTPUT="+filepath.Join(s.root, "github-output"))
	if code, said := s.runLines(workspace, []string{"bash '" + script + "'"}, env...); code != 125 || !strings.Contains(said, "usage file costroid-usage.yaml: ") {
		t.Errorf("a mistake in the file: exit %d: %s", code, said)
	}
}
