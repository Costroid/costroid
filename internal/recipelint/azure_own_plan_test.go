package recipelint

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const (
	azureOwnPlan   = "azure-own-plan.yml"
	azureOwnReport = "azure-own-plan-report.yml"
	ownPriceStep   = "Price the plan"
	azureOwnReader = "costroid_report"
)

// ownPlanSteps are the steps that a team adds to the job that plans.
func ownPlanSteps(t *testing.T) []*yaml.Node {
	t.Helper()
	return azureItems(field(document(t, read(t, filepath.Join(recipesDir, azureOwnPlan))), "steps"))
}

func namedStep(t *testing.T, steps []*yaml.Node, name string) *yaml.Node {
	t.Helper()
	for _, step := range steps {
		if scalarField(step, "displayName") == name {
			return step
		}
	}
	t.Fatalf("there is no step %s", name)
	return nil
}

// TestAzureOwnPlanDoesWhatThePipelineDoes holds the two templates to the
// pipeline that plans by itself: the same install at the same pins, the same
// report, and the same words for a fork.
func TestAzureOwnPlanDoesWhatThePipelineDoes(t *testing.T) {
	_, pipeline := azureTemplate(t)
	report := document(t, read(t, filepath.Join(recipesDir, azureOwnReport)))
	reader := azureItems(field(azureJob(t, report, azureOwnReader), "steps"))
	pins := azureVariables(field(pipeline, "variables"))
	for file, step := range map[string]*yaml.Node{
		azureOwnPlan:   namedStep(t, ownPlanSteps(t), installStep),
		azureOwnReport: namedStep(t, reader, installStep),
	} {
		if azureScriptOf(step).Value != azureScriptOf(azureStep(t, pipeline, "plan", installStep)).Value {
			t.Errorf("%s installs Costroid otherwise than %s", file, azureRecipe)
		}
		holdInstallVariables(t, file, mergeVariables(field(step, "env")), pins)
	}
	// The install stands apart, because it holds its pins in the file.
	theirs := azureItems(field(azureJob(t, pipeline, "report"), "steps"))
	if len(reader) != len(theirs) {
		t.Fatalf("the report has %d steps, want %d", len(reader), len(theirs))
	}
	for i, step := range reader {
		if name := scalarField(step, "displayName"); name != installStep && text(step) != text(theirs[i]) {
			t.Errorf("the step %q of %s is\n%s\nwant\n%s", name, azureOwnReport, text(step), text(theirs[i]))
		}
	}
	if got, want := field(azureJob(t, report, "costroid_fork"), "steps"), field(azureJob(t, pipeline, "fork"), "steps"); text(got) != text(want) {
		t.Errorf("a fork is told\n%s\nwant\n%s", text(got), text(want))
	}
}

// TestAzureOwnPlanStaysInItsJob holds the steps to a job that may hold a
// cloud's credential: none names one, none names the build's token, each waits
// for no earlier step to pass, and one directory of rows is kept.
func TestAzureOwnPlanStaysInItsJob(t *testing.T) {
	const condition = "and(succeededOrFailed(), eq(variables['Build.Reason'], 'PullRequest'), ne(variables['System.PullRequest.IsFork'], 'True'))"
	steps := ownPlanSteps(t)
	if len(steps) != 4 {
		t.Fatalf("there are %d steps, want 4", len(steps))
	}
	for _, step := range steps {
		name, whole := scalarField(step, "displayName"), wholeText(t, step)
		if got := scalarField(step, "condition"); got != condition {
			t.Errorf("the step %q runs on %s", name, got)
		}
		if found := cloudCredential.FindString(whole); found != "" || azureToken.MatchString(whole) || len(azureCredentials(step)) > 0 {
			t.Errorf("the step %q names a credential %s or the build's token", name, found)
		}
		inputs := field(step, "inputs")
		switch task := scalarField(step, "task"); {
		case strings.HasPrefix(task, "PublishBuildArtifacts@"):
			if got := scalarField(inputs, "PathtoPublish"); got != "$(Agent.TempDirectory)/costroid-rows" {
				t.Errorf("the job keeps %s", got)
			}
		case strings.HasPrefix(task, "Cache@"):
			if got := scalarField(inputs, "path"); got != "$(Pipeline.Workspace)/.costroid-prices" {
				t.Errorf("the job caches %s", got)
			}
		case task != "":
			t.Errorf("the step %q runs the task %s", name, task)
		}
	}
	report := document(t, read(t, filepath.Join(recipesDir, azureOwnReport)))
	for _, want := range []string{"not(canceled())", "ne(dependencies.${{ parameters.job }}.result, 'Skipped')", "'PullRequest'", azureForkVariable} {
		if got := scalarField(azureJob(t, report, azureOwnReader), "condition"); !strings.Contains(got, want) {
			t.Errorf("the report runs on %s, without %s", got, want)
		}
	}
}

// TestTheAzureRulesBiteTheTemplates breaks each file where a rule reads it.
func TestTheAzureRulesBiteTheTemplates(t *testing.T) {
	steps, report := read(t, filepath.Join(recipesDir, azureOwnPlan)), read(t, filepath.Join(recipesDir, azureOwnReport))
	const token = "      SYSTEM_ACCESSTOKEN: $(System.AccessToken)\n"
	for name, change := range map[string]struct {
		source string
		edit
	}{
		"steps with the token":      {steps, edit{"", "      COSTROID_PLANS: ", token + "      COSTROID_PLANS: ", RulePipelineToken}},
		"steps with an expression":  {steps, edit{"", "      plans=$#\n", "      plans=${{ parameters.plans }}\n", RuleExpressionInScript}},
		"steps at a short commit":   {steps, edit{"", "      COSTROID_COMMIT: ", "      COSTROID_COMMIT: a # ", RuleCosignCommit}},
		"steps with an http mirror": {steps, edit{"", `COSTROID_MIRROR: ""`, "COSTROID_MIRROR: http://mirror.example.com", RuleMirror}},
		"a report at a short commit": {report, edit{"", "          COSTROID_COMMIT: ", "          COSTROID_COMMIT: a # ",
			RuleCosignCommit}},
		"a report with the code": {report, edit{"", "    variables:\n      planResult: $[ dependencies.${{ parameters.job }}.result ]\n    steps:\n      - checkout: none\n",
			"    steps:\n      - checkout: self\n        persistCredentials: false\n", RuleReportJob}},
		"a report for forks": {report, edit{"", ", ne(variables['System.PullRequest.IsFork'], 'True')", "", RuleReportJob}},
	} {
		t.Run(name, func(t *testing.T) { expectRule(t, change.source, change.edit) })
	}
}

// ownPlanShell runs the steps' script with what an agent and the file give it.
func ownPlanShell(t *testing.T) *azureShell {
	s := newAzureShell(t, "", "COSTROID_PROJECT=", "COSTROID_PRICES=", "COSTROID_DIRECTORY=")
	s.stubClouds()
	return s
}

func (s *azureShell) price(env ...string) (int, string) {
	s.t.Helper()
	script := azureScriptOf(namedStep(s.t, ownPlanSteps(s.t), ownPriceStep)).Value
	return s.runLines(s.checkout, []string{script}, append(slices.Clone(s.env), env...)...)
}

// TestAzureOwnPlanIsPriced runs the step on a plan that is there, on one that
// is not, on several and on none.
func TestAzureOwnPlanIsPriced(t *testing.T) {
	const (
		leg         = "AGENT_JOBNAME=plan dev"
		one         = "infra estimate --plan %s --out ROWS/costroid-rows.jsonl \n"
		unavailable = "infra estimate --unavailable %s --out ROWS/costroid-rows.jsonl \n"
	)
	for name, c := range map[string]struct {
		plans string
		held  []string
		env   []string
		argv  string
		said  string
	}{
		"one plan":               {plans: "TMP/plan.json", held: []string{"TMP/plan.json"}, argv: fmt.Sprintf(one, "TMP/plan.json")},
		"one with a bundle":      {plans: "TMP/plan.json", held: []string{"TMP/plan.json"}, env: []string{"COSTROID_PRICES=prices"}, argv: fmt.Sprintf(one, "TMP/plan.json --prices prices")},
		"an entry of a matrix":   {plans: "TMP/plan.json", held: []string{"TMP/plan.json"}, env: []string{"COSTROID_PROJECT=live/dev"}, argv: fmt.Sprintf(one, "TMP/plan.json --project live/dev")},
		"an entry with no name":  {plans: "TMP/plan.json", held: []string{"TMP/plan.json"}, env: []string{leg, "SYSTEM_TOTALJOBSINPHASE=2"}, argv: fmt.Sprintf(one, "TMP/plan.json --project plan dev")},
		"one job with a name":    {plans: "TMP/plan.json", held: []string{"TMP/plan.json"}, env: []string{leg, "SYSTEM_TOTALJOBSINPHASE=1"}, argv: fmt.Sprintf(one, "TMP/plan.json")},
		"a usage file beside it": {plans: "infra/plan.json", held: []string{"infra/plan.json", "infra/costroid-usage.yaml"}, argv: fmt.Sprintf(one, "infra/plan.json --usage infra/costroid-usage.yaml")},
		"no plan":                {plans: "TMP/plan.json", argv: fmt.Sprintf(unavailable, "no_file"), said: "costroid: there is no TMP/plan.json here"},
		"nothing to plan":        {held: []string{"TMP/plan.json"}, argv: fmt.Sprintf(unavailable, "no_project")},
		"no price": {plans: "TMP/plan.json", held: []string{"TMP/plan.json"}, env: []string{"STUB_ESTIMATE=125"},
			argv: fmt.Sprintf(one, "TMP/plan.json") + "prices build --for-plan TMP/plan.json --cache-key \n" + fmt.Sprintf(unavailable, "prices_not_built")},
		"no plan's JSON": {plans: "TMP/plan.json", held: []string{"TMP/plan.json"}, env: []string{"STUB_ESTIMATE=125", "STUB_READABLE=125"},
			argv: fmt.Sprintf(one, "TMP/plan.json") + "prices build --for-plan TMP/plan.json --cache-key \n" + fmt.Sprintf(unavailable, "plan_unreadable")},
		"several, one missing": {plans: "TMP/plan.json live/dev/plan.json TMP/prod.json", held: []string{"TMP/plan.json", "TMP/prod.json"}, said: "costroid: there is no live/dev/plan.json here",
			argv: "infra estimate --plan TMP/plan.json --project root --out ROWS/NAMED/costroid-rows.jsonl \n" +
				"infra estimate --unavailable no_file --project live/dev --out ROWS/NAMED/costroid-rows.jsonl \n" +
				"infra estimate --plan TMP/prod.json --project prod --out ROWS/NAMED/costroid-rows.jsonl \n"},
	} {
		t.Run(name, func(t *testing.T) {
			s := ownPlanShell(t)
			temporary := filepath.Join(s.planShell.root, "tmp")
			place := func(name string) string {
				if rest, found := strings.CutPrefix(name, "TMP/"); found {
					return filepath.Join(temporary, rest)
				}
				return filepath.Join(s.checkout, filepath.FromSlash(name))
			}
			for _, held := range c.held {
				if err := os.MkdirAll(filepath.Dir(place(held)), 0o755); err != nil {
					t.Fatal(err)
				}
				write(t, place(held), "{}")
			}
			code, output := s.price(append([]string{"COSTROID_PLANS=" + strings.ReplaceAll(c.plans, "TMP/", temporary+"/")}, c.env...)...)
			short := func(text string) string {
				text = strings.NewReplacer(filepath.Join(temporary, "costroid-rows")+"/", "ROWS/", temporary+"/", "TMP/").Replace(text)
				return regexp.MustCompile(`ROWS/costroid-rows-[0-9a-f]{16}-1/`).ReplaceAllString(text, "ROWS/NAMED/")
			}
			// The report looks for a file of rows, also where a plan has none.
			kept, err := filepath.Glob(filepath.Join(temporary, "costroid-rows", "costroid-rows.jsonl"))
			if several, _ := filepath.Glob(filepath.Join(temporary, "costroid-rows", "*", "costroid-rows.jsonl")); err != nil || len(kept)+len(several) != max(1, len(strings.Fields(c.plans))) {
				t.Errorf("the step kept %v and %v", kept, several)
			}
			if argv := short(s.recorded("argv")); code != 0 || argv != c.argv || !strings.Contains(short(output), c.said) {
				t.Errorf("exit %d, costroid ran with\n%swant\n%sand the log is\n%s", code, argv, c.argv, output)
			}
		})
	}
}

// TestAzureReportsSeveralOwnPlansTogether hands what the step keeps to the
// report, as the artifact's download lays it out.
func TestAzureReportsSeveralOwnPlansTogether(t *testing.T) {
	s := ownPlanShell(t)
	s.stub("costroid", `printf '%s ' "$@" >> "$STUB_ROOT/argv"; case "$1" in infra) for last; do :; done; echo "$6" > "$last" ;; esac`)
	temporary := filepath.Join(s.planShell.root, "tmp")
	for _, attempt := range []string{"1", "2"} {
		for _, name := range []string{"dev", "prod"} {
			write(t, filepath.Join(temporary, name+".json"), "{}")
		}
		code, output := s.price("COSTROID_PLANS="+temporary+"/dev.json "+temporary+"/prod.json", "SYSTEM_JOBATTEMPT="+attempt)
		if want := "variable=costroidArtifact]costroid-rows-" + attempt + "\n"; code != 0 || !strings.Contains(output, want) {
			t.Fatalf("exit %d, without %q: %s", code, want, output)
		}
		if err := os.MkdirAll(filepath.Join(temporary, "rows"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(temporary, "costroid-rows"), filepath.Join(temporary, "rows", "costroid-rows-"+attempt)); err != nil {
			t.Fatal(err)
		}
	}
	if code, output := s.step("report", reportStep, "PLANRESULT=Succeeded"); code != 0 {
		t.Fatalf("exit %d: %s", code, output)
	}
	together := filepath.Join(temporary, "costroid-together")
	files, err := os.ReadDir(together)
	if err != nil || len(files) != 2 {
		t.Fatalf("the report reads %v, %v", files, err)
	}
	if held := read(t, filepath.Join(together, files[0].Name())) + read(t, filepath.Join(together, files[1].Name())); !strings.Contains(held, "dev\n") || !strings.Contains(held, "prod\n") {
		t.Errorf("the report reads %q", held)
	}
}

// TestAzureOwnPlanShowsASavedPlan hands the step a plan as terraform saves it.
// The JSON is made where the job initialized terraform, and is gone afterwards.
func TestAzureOwnPlanShowsASavedPlan(t *testing.T) {
	const later = "SYSTEM_PIPELINESTARTTIME=2126-12-25 07:00:00+03:00"
	for name, c := range map[string]struct {
		plan, tool string
		env        []string
		shown      string
		argv, said string
	}{
		"where it was made":          {plan: "infra/plan.tfplan", tool: "terraform", shown: "infra show -json CHECKOUT/infra/plan.tfplan"},
		"by the other tool":          {plan: "infra/plan.tfplan", tool: "tofu", shown: "infra show -json CHECKOUT/infra/plan.tfplan"},
		"in the temporary one":       {plan: "TMP/p", tool: "terraform", env: []string{"COSTROID_DIRECTORY=infra"}, shown: "infra show -json TMP/p"},
		"of this build":              {plan: "infra/plan.tfplan", tool: "terraform", env: []string{"SYSTEM_PIPELINESTARTTIME=2026-12-25 07:00:00+03:00"}, shown: "infra show -json CHECKOUT/infra/plan.tfplan"},
		"that nothing can show":      {plan: "infra/plan.tfplan", tool: "terraform", env: []string{"STUB_SHOW=1"}, shown: "infra show -json CHECKOUT/infra/plan.tfplan", argv: "plan_unreadable", said: "no terraform or tofu of this job could show it in infra"},
		"with no tool":               {plan: "infra/plan.tfplan", argv: "plan_unreadable", said: "no terraform or tofu of this job could show it in infra"},
		"that an earlier build left": {plan: "infra/plan.tfplan", tool: "terraform", env: []string{later}, argv: "no_file", said: "infra/plan.tfplan is older than this build"},
	} {
		t.Run(name, func(t *testing.T) {
			s := ownPlanShell(t)
			for _, tool := range []string{"terraform", "tofu"} {
				if err := os.Remove(filepath.Join(s.bin, tool)); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
			}
			if c.tool != "" {
				s.stub(c.tool, `echo "$(basename "$PWD") $*" >> "$STUB_ROOT/shown"; echo '{"shown": true}'; exit "${STUB_SHOW:-0}"`)
			}
			temporary := filepath.Join(s.planShell.root, "tmp")
			file := filepath.Join(s.checkout, c.plan)
			if rest, found := strings.CutPrefix(c.plan, "TMP/"); found {
				file = filepath.Join(temporary, rest)
			}
			write(t, file, "PK\x03\x04"+planSecret)
			code, output := s.price(append([]string{"COSTROID_PLANS=" + strings.ReplaceAll(c.plan, "TMP", temporary)}, c.env...)...)
			if code != 0 || !strings.Contains(output, c.said) {
				t.Fatalf("exit %d: %s", code, output)
			}
			short := strings.NewReplacer(s.checkout, "CHECKOUT", temporary, "TMP")
			if shown := strings.TrimSpace(short.Replace(s.recorded("shown"))); shown != c.shown {
				t.Errorf("the tool ran as %q, want %q", shown, c.shown)
			}
			want := "infra estimate --plan TMP/costroid/plan.json --out TMP/costroid-rows/costroid-rows.jsonl \n"
			if c.argv != "" {
				want = "infra estimate --unavailable " + c.argv + " --out TMP/costroid-rows/costroid-rows.jsonl \n"
			} else if read := s.recorded("read.json"); read != "{\"shown\": true}\n" {
				t.Errorf("costroid read %q", read)
			}
			if argv := short.Replace(s.recorded("argv")); argv != want {
				t.Errorf("costroid ran with\n%swant\n%s", argv, want)
			}
			if _, err := os.Stat(filepath.Join(temporary, "costroid")); !os.IsNotExist(err) {
				t.Errorf("the step left the JSON of the plan: %v", err)
			}
		})
	}
}
