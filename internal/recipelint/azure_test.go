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
	azureRecipe = "azure-pipelines.yml"
	planStep    = "Plan"
	priceStep   = "Price it"
	reportStep  = "Report"
	installStep = "Install Costroid"
)

// azurePlans are the values of the template's plan parameter.
var azurePlans = []string{"terraform", "cloudformation", "bicep", "pulumi"}

func azureTemplate(t *testing.T) (string, *yaml.Node) {
	t.Helper()
	source := read(t, filepath.Join(recipesDir, azureRecipe))
	documents, err := parse([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	return source, documents[0]
}

func azureJob(t *testing.T, root *yaml.Node, name string) *yaml.Node {
	t.Helper()
	for _, job := range azureItems(field(root, "jobs")) {
		if scalarField(job, "job") == name {
			return job
		}
	}
	t.Fatalf("the template has no job %s", name)
	return nil
}

func azureStep(t *testing.T, root *yaml.Node, job, name string) *yaml.Node {
	t.Helper()
	for _, step := range azureItems(field(azureJob(t, root, job), "steps")) {
		if scalarField(step, "displayName") == name {
			return step
		}
	}
	t.Fatalf("the job %s has no step %s", job, name)
	return nil
}

// TestEveryAzureRuleBitesTheShippedTemplate breaks the real file, so a rule
// that stopped reading its shape cannot pass.
func TestEveryAzureRuleBitesTheShippedTemplate(t *testing.T) {
	source, _ := azureTemplate(t)
	const (
		fork   = ", ne(variables['System.PullRequest.IsFork'], 'True')"
		report = "    dependsOn: plan\n"
		token  = "          SYSTEM_ACCESSTOKEN: $(System.AccessToken)\n"
		none   = "    steps:\n      - checkout: none\n"
	)
	afterReport := source[strings.Index(source, "  - job: report\n"):]
	for _, change := range []edit{
		{"the checkout keeps the token", "        persistCredentials: false\n", "", RulePipelineToken},
		{"the plan is given the token", "        env:\n          COSTROID_PLAN:", "        env:\n" + token + "          COSTROID_PLAN:", RulePipelineToken},
		{"a branch's name in a script", "          reason=plan_failed\n", "          reason=$(System.PullRequest.SourceBranch)\n", RuleExpressionInScript},
		{"an expression in a script", "          reason=plan_failed\n", "          reason=${{ parameters.plan }}\n", RuleExpressionInScript},
		{"forks reach the credential", fork, "", RuleReportJob},
		{"a mirror over http", `  COSTROID_MIRROR: ""`, "  COSTROID_MIRROR: http://mirror.example.com/costroid", RuleMirror},
		{"a commit cut short", "  COSTROID_COMMIT: ", "  COSTROID_COMMIT: a # ", RuleCosignCommit},
		{"the code in the report", afterReport, strings.Replace(afterReport, none, "    steps:\n      - checkout: self\n        persistCredentials: false\n", 1), RuleReportJob},
		{"forks reach the report", afterReport, strings.Replace(afterReport, fork, "", 1), RuleReportJob},
		{"the secrets in the report", report, report + "    variables:\n      - group: cloud\n", RuleReportJob},
		{"the plan in the report", "          code=0\n", "          costroid infra estimate --plan plan.json\n          code=0\n", RuleReportJob},
		{"a connection in the report", none + "      - bash: |\n", none + "      - task: AzureCLI@2\n        inputs:\n          azureSubscription: cloud\n      - bash: |\n", RuleReportJob},
	} {
		t.Run(change.name, func(t *testing.T) { expectRule(t, source, change) })
	}
}

// The credential of a team's cloud stands in the plan's job alone, and in the
// steps before the plan is priced. The token that comments stands in the
// report's one step. Neither job names the other's.
func TestAzureCredentialAndTokenStandApart(t *testing.T) {
	_, root := azureTemplate(t)
	named := 0
	for _, name := range []string{"plan", "report", "fork"} {
		job := azureJob(t, root, name)
		for _, step := range azureItems(field(job, "steps")) {
			title, whole := scalarField(step, "displayName"), wholeText(t, step)
			if found := cloudCredential.FindString(whole); found != "" {
				named++
				if name != "plan" || !slices.Contains([]string{planStep, "Sign in to Azure", "Sign in to AWS"}, title) {
					t.Errorf("the step %q of the job %s names %s", title, name, found)
				}
			}
			if azureToken.MatchString(whole) && title != reportStep {
				t.Errorf("the step %q of the job %s names the build's token", title, name)
			}
		}
		if credentials := azureCredentials(job); (len(credentials) > 0) != (name == "plan") {
			t.Errorf("the job %s holds %d credentials", name, len(credentials))
		}
	}
	if named != 3 {
		t.Errorf("%d steps name a credential, want 3", named)
	}
	if !azureToken.MatchString(text(azureStep(t, root, "report", reportStep))) {
		t.Error("the report's step is given no token")
	}
}

// A plan can hold secrets, and whoever reads the project can download an
// artifact. The template publishes one directory, which the step that prices
// the plan fills, and caches one, of public prices.
func TestAzureKeepsNoPlanAsAnArtifact(t *testing.T) {
	_, root := azureTemplate(t)
	kept := 0
	for _, name := range []string{"plan", "report", "fork"} {
		for _, step := range azureItems(field(azureJob(t, root, name), "steps")) {
			if field(step, "publish") != nil || field(step, "upload") != nil {
				t.Errorf("%s publishes by a step of its own", name)
			}
			switch task := scalarField(step, "task"); {
			case strings.HasPrefix(task, "Publish"):
				kept++
				if path := scalarField(field(step, "inputs"), "PathtoPublish"); path != "$(Agent.TempDirectory)/costroid-rows" {
					t.Errorf("%s publishes %s", name, path)
				}
			case strings.HasPrefix(task, "Cache"):
				if path := scalarField(field(step, "inputs"), "path"); path != "$(Pipeline.Workspace)/.costroid-prices" {
					t.Errorf("%s caches %s", name, path)
				}
			case task != "" && !slices.Contains([]string{"AzureCLI@2", "AWSShellScript@1", "DownloadBuildArtifacts@1"}, task):
				t.Errorf("%s runs the task %s, which this test does not know", name, task)
			}
		}
	}
	if kept != 1 {
		t.Errorf("the template publishes %d artifacts, want 1", kept)
	}
	if text := azureScriptOf(azureStep(t, root, "plan", planStep)).Value; strings.Contains(text, "costroid-rows") || strings.Contains(text, "##vso[") {
		t.Error("the step that holds the plan writes to the artifact or to the agent")
	}
}

// azureShell runs the plan job's steps as an agent does, on planShell's stubs.
type azureShell struct {
	*planShell
	root *yaml.Node
	env  []string
}

// TestAzureUploadsATemplateToTheBucketItIsGiven is the same for the pipeline.
func TestAzureUploadsATemplateToTheBucketItIsGiven(t *testing.T) {
	s := newAzureShell(t, "cloudformation", "TEMPLATE_BUCKET=shop-builds")
	s.stubClouds()
	if code, output := s.step("plan", planStep, "AWS_ACCESS_KEY_ID=key", "AWS_SECRET_ACCESS_KEY=secret"); code != 0 {
		t.Fatalf("exit %d: %s", code, output)
	}
	if made := uploadedFirst.FindStringSubmatch(s.recorded("calls")); made == nil || made[1] != made[2] {
		t.Errorf("aws was asked\n%s", s.recorded("calls"))
	}
}

func newAzureShell(t *testing.T, plan string, env ...string) *azureShell {
	t.Helper()
	s := &azureShell{planShell: newPlanShell(t)}
	_, s.root = azureTemplate(t)
	workspace := filepath.Join(s.planShell.root, "workspace")
	if err := os.Mkdir(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	s.env = []string{
		"PATH=" + s.path, "STUB_ROOT=" + s.planShell.root, "AGENT_TEMPDIRECTORY=" + filepath.Join(s.planShell.root, "tmp"),
		"PIPELINE_WORKSPACE=" + workspace, "COSTROID_PLAN=" + plan, "SYSTEM_JOBATTEMPT=1",
	}
	for name, value := range azureVariables(field(s.root, "variables")) {
		s.env = append(s.env, name+"="+value)
	}
	s.env = append(s.env, env...)
	return s
}

func (s *azureShell) step(job, name string, env ...string) (int, string) {
	s.t.Helper()
	script := azureScriptOf(azureStep(s.t, s.root, job, name)).Value
	return s.runLines(s.checkout, []string{script}, append(slices.Clone(s.env), env...)...)
}

// left checks what the job leaves: the rows' directory and nothing else in the
// temporary one, no plan anywhere, no credential in costroid's environment.
func (s *azureShell) left(output string) {
	s.t.Helper()
	rows := filepath.Join(s.planShell.root, "tmp", "costroid-rows")
	files, err := os.ReadDir(rows)
	if err != nil {
		s.t.Fatal(err)
	}
	for _, file := range files {
		if strings.Contains(read(s.t, filepath.Join(rows, file.Name())), planSecret) {
			s.t.Errorf("%s holds the plan", file.Name())
		}
	}
	if err := os.RemoveAll(rows); err != nil {
		s.t.Fatal(err)
	}
	s.clean(output)
}

// Each plan is priced in the job that asked for it. The answer reaches no file
// an artifact takes and no log, and it is deleted however the job ends.
// Costroid starts with no credential. A plan that failed fails the job, one that
// could not be priced does not, and each leaves the note that says why.
func TestAzurePlanJobPricesEachPlanAndKeepsNone(t *testing.T) {
	const unavailable = "infra estimate --unavailable %s --out ROWS \n"
	for _, test := range []struct {
		name string
		env  []string
		code int
		argv string
		only []string
	}{
		{"priced", nil, 0, "infra estimate --plan PLAN --out ROWS \n", azurePlans},
		{"priced from a bundle", []string{"COSTROID_PRICES=prices"}, 0, "infra estimate --plan PLAN --prices prices --out ROWS \n", azurePlans},
		{"the plan failed", []string{"STUB_PLAN=3"}, 3, fmt.Sprintf(unavailable, "plan_failed"), azurePlans[:3]},
		{"the preview failed", []string{"STUB_PLAN=3"}, 1, fmt.Sprintf(unavailable, "plan_failed"), azurePlans[3:]},
		{"the saved plan does not read", []string{"STUB_SHOW=4"}, 4, fmt.Sprintf(unavailable, "show_failed"), azurePlans[:1]},
		{"the change set does not read", []string{"STUB_SHOW=4"}, 4, fmt.Sprintf(unavailable, "plan_failed"), azurePlans[1:2]},
		{"no price list answers", []string{"STUB_ESTIMATE=125"}, 0, "infra estimate --plan PLAN --out ROWS \nprices build --for-plan PLAN --cache-key \n" + fmt.Sprintf(unavailable, "prices_not_built"), azurePlans},
		{"costroid cannot read the plan", []string{"STUB_ESTIMATE=125", "STUB_READABLE=125"}, 0, "infra estimate --plan PLAN --out ROWS \nprices build --for-plan PLAN --cache-key \n" + fmt.Sprintf(unavailable, "plan_unreadable"), azurePlans},
		{"the stack does not change", []string{"STUB_UNCHANGED=1"}, 0, "infra estimate --plan PLAN --out ROWS \n", azurePlans[1:2]},
		{"no such plan", nil, 1, fmt.Sprintf(unavailable, "plan_failed"), []string{"ansible"}},
	} {
		for _, plan := range test.only {
			t.Run(test.name+"/"+plan, func(t *testing.T) {
				s := newAzureShell(t, plan, test.env...)
				s.stubClouds()
				code, output := s.step("plan", planStep, "AWS_ACCESS_KEY_ID=key", "AWS_SECRET_ACCESS_KEY=secret", "ARM_CLIENT_SECRET=secret", "PULUMI_ACCESS_TOKEN=token")
				if code != test.code {
					t.Fatalf("exit %d, want %d: %s", code, test.code, output)
				}
				priced, said := s.step("plan", priceStep)
				if priced != 0 {
					t.Fatalf("the price step ends with %d: %s", priced, said)
				}
				argv := strings.ReplaceAll(s.recorded("argv"), filepath.Join(s.planShell.root, "tmp", "costroid", "plan.json"), "PLAN")
				argv = strings.ReplaceAll(argv, filepath.Join(s.planShell.root, "tmp", "costroid-rows", "costroid-rows.jsonl"), "ROWS")
				if argv != test.argv {
					t.Errorf("costroid ran with\n%swant\n%s", argv, test.argv)
				}
				if plan == "cloudformation" && !slices.Contains(test.env, "STUB_PLAN=3") && !slices.Contains(test.env, "STUB_UNCHANGED=1") &&
					!strings.Contains(s.recorded("calls"), "cloudformation delete-change-set --change-set-name arn:aws:cloudformation:us-east-1:111122223333:changeSet/one/two\n") {
					t.Errorf("the change set is not deleted:\n%s", s.recorded("calls"))
				}
				s.left(output + said)
			})
		}
	}
}

// The steps that sign in hand their credential to the plan in a file, which
// the plan's step deletes before it asks the cloud anything. A connection with
// workload identity federation gives a token and no key.
func TestAzurePlanJobSignsInWithItsConnections(t *testing.T) {
	azure := []string{"servicePrincipalId=client", "tenantId=tenant"}
	aws := []string{"AWS_ACCESS_KEY_ID=key", "AWS_SECRET_ACCESS_KEY=a/b+c", "AWS_SESSION_TOKEN=session"}
	account := `[ "$1 $2" != "account show" ] || { echo subscription; exit; }` + "\n"
	for name, test := range map[string]struct {
		plan  string
		azure []string
		aws   []string
		want  []string
		calls string
	}{
		"terraform with a token": {"terraform", append(slices.Clone(azure), "idToken=the-id-token"), nil,
			[]string{"ARM_CLIENT_ID=client", "ARM_TENANT_ID=tenant", "ARM_SUBSCRIPTION_ID=subscription", "ARM_USE_OIDC=true", "ARM_OIDC_TOKEN=the-id-token"}, ""},
		"terraform with a key": {"terraform", append(slices.Clone(azure), "servicePrincipalKey=it's $HOME"), nil, []string{"ARM_CLIENT_SECRET=it's $HOME"}, ""},
		"terraform on AWS":     {"terraform", nil, aws, aws, ""},
		"terraform on both":    {"terraform", append(slices.Clone(azure), "idToken=the-id-token"), aws, append(slices.Clone(aws), "ARM_OIDC_TOKEN=the-id-token"), ""},
		"bicep with a token": {"bicep", append(slices.Clone(azure), "idToken=the-id-token"), nil, nil,
			"login --service-principal --username client --federated-token the-id-token --tenant tenant --output none\ndeployment group what-if --subscription subscription --resource-group my-group "},
		"bicep with a key": {"bicep", append(slices.Clone(azure), "servicePrincipalKey=stored"), nil, nil, "login --service-principal --username client --password=stored --tenant tenant "},
	} {
		t.Run(name, func(t *testing.T) {
			s := newAzureShell(t, test.plan)
			s.stubClouds()
			s.stub("az", account+azStub)
			s.stub("terraform", `[ ! -e "$AGENT_TEMPDIRECTORY/costroid/credential" ] || { echo "the credential is still on disk"; exit 9; }`+"\n"+terraformStub)
			if test.azure != nil {
				if code, output := s.step("plan", "Sign in to Azure", test.azure...); code != 0 {
					t.Fatalf("exit %d: %s", code, output)
				}
			}
			if test.aws != nil {
				if code, output := s.step("plan", "Sign in to AWS", test.aws...); code != 0 {
					t.Fatalf("exit %d: %s", code, output)
				}
			}
			info, err := os.Stat(filepath.Join(s.planShell.root, "tmp", "costroid", "credential"))
			if err != nil || info.Mode().Perm() != 0o600 {
				t.Fatalf("the credential's file: %v, %v", info, err)
			}
			code, output := s.step("plan", planStep)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, output)
			}
			signedIn := "\n" + s.recorded("signed-in")
			for _, want := range test.want {
				if !strings.Contains(signedIn, "\n"+want+"\n") {
					t.Errorf("terraform ran without %s:\n%s", want, signedIn)
				}
			}
			if !strings.HasPrefix(s.recorded("calls"), test.calls) {
				t.Errorf("az ran with\n%swant\n%s", s.recorded("calls"), test.calls)
			}
			_, said := s.step("plan", priceStep)
			s.left(output + said)
		})
	}
}

// A name the variable group does not hold reaches the step as the macro that
// asked for it, which no cloud may read as a key.
func TestAzurePlanJobDropsANameTheGroupDoesNotHold(t *testing.T) {
	s := newAzureShell(t, "terraform")
	s.stubClouds()
	env := field(azureStep(t, s.root, "plan", planStep), "env")
	var given []string
	for _, item := range entries(env) {
		for _, secret := range entries(item.value) {
			given = append(given, secret.key.Value+"="+secret.value.Value)
			if secret.value.Value != "$("+secret.key.Value+")" {
				t.Errorf("%s reads %s", secret.key.Value, secret.value.Value)
			}
		}
	}
	if len(given) < 5 {
		t.Fatalf("the step reads %v", given)
	}
	if code, output := s.step("plan", planStep, append(given, "AWS_ACCESS_KEY_ID=key")...); code != 0 {
		t.Fatalf("exit %d: %s", code, output)
	}
	signedIn := s.recorded("signed-in")
	if regexp.MustCompile(`(?m)^[A-Z_]+=\$\(`).MatchString(signedIn) || !strings.Contains(signedIn, "AWS_ACCESS_KEY_ID=key\n") {
		t.Errorf("terraform ran with\n%s", signedIn)
	}
}

// Azure Pipelines passes a variable to a script under a name in capitals, and
// Terraform reads the ones that hold more arguments in small letters.
func TestAzurePlanStepHandsTerraformItsArguments(t *testing.T) {
	for _, given := range []string{"", "-var-file=prod.tfvars -var token=x"} {
		s := newAzureShell(t, "terraform")
		s.stubClouds()
		s.stub("terraform", `printf '%s|%s|%s\n' "$1" "$TF_CLI_ARGS_init" "$TF_CLI_ARGS_plan" >> "$STUB_ROOT/argv"; echo '{}'`)
		if code, output := s.step("plan", planStep, "TF_CLI_ARGS_INIT=-backend-config=key=prod", "TF_CLI_ARGS_PLAN="+given); code != 0 {
			t.Fatalf("exit %d: %s", code, output)
		}
		for _, command := range []string{"init", "plan"} {
			if argv := s.recorded("argv"); !strings.Contains(argv, command+"|-backend-config=key=prod|"+given+"\n") {
				t.Errorf("terraform ran with\n%s", argv)
			}
		}
	}
}

// The report's exit code is the build's result: a failure verdict fails the
// build, and a neutral one passes it with a warning the pull request shows. It
// reads the rows of the newest attempt.
func TestAzureReportStepTurnsTheVerdictIntoTheBuildsResult(t *testing.T) {
	const warning = "##vso[task.logissue type=warning]"
	for verdict, want := range map[string]struct {
		code  int
		warns bool
	}{"0": {0, false}, "1": {1, false}, "3": {0, true}, "125": {125, false}} {
		s := newAzureShell(t, "terraform")
		s.stub("costroid", `printf '%s ' "$@" > "$STUB_ROOT/argv"; exit `+verdict)
		for _, attempt := range []string{"2", "10", "1"} {
			directory := filepath.Join(s.planShell.root, "tmp", "rows", "costroid-rows-"+attempt)
			if err := os.MkdirAll(directory, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(directory, "costroid-rows.jsonl"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		code, output := s.step("report", reportStep)
		if code != want.code || strings.Contains(output, warning) != want.warns {
			t.Errorf("a report that exits %s ends the step with %d: %s", verdict, code, output)
		}
		if argv := s.recorded("argv"); !strings.HasSuffix(argv, "/rows/costroid-rows-10/costroid-rows.jsonl --agent-result none --exit-on-verdict ") {
			t.Errorf("costroid ran with %s", argv)
		}
	}
	s := newAzureShell(t, "terraform")
	if err := os.Mkdir(filepath.Join(s.planShell.root, "tmp", "rows"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, output := s.step("report", reportStep); code != 1 || !strings.Contains(output, "left no rows") {
		t.Errorf("with no artifact the step ends with %d: %s", code, output)
	}
}

// Several plans, as a matrix gives the job, each publish an artifact of their
// own. The report takes them together, of each plan the newest attempt, and is
// told when a job of the plans failed.
func TestAzureKeepsSeveralPlansApart(t *testing.T) {
	names := regexp.MustCompile(`##vso\[task\.setvariable variable=costroidArtifact\](\S+)`)
	s := newAzureShell(t, "terraform")
	s.stub("costroid", `printf '%s ' "$@" >> "$STUB_ROOT/argv"; echo "$COSTROID_PLAN_RESULT" >> "$STUB_ROOT/argv"
case "$1" in infra) for last; do :; done; echo "$6" > "$last" ;; esac`)
	s.stubClouds()
	temporary := filepath.Join(s.planShell.root, "tmp")
	publish := func(project, attempt string, env ...string) string {
		env = append([]string{"TF_DIRECTORY=infra", "COSTROID_PROJECT=" + project, "SYSTEM_JOBATTEMPT=" + attempt}, env...)
		if code, output := s.step("plan", planStep, env...); code != 0 {
			t.Fatalf("the plan of %s: exit %d: %s", project, code, output)
		}
		code, output := s.step("plan", priceStep, env...)
		artifact := names.FindStringSubmatch(output)
		if code != 0 || artifact == nil {
			t.Fatalf("the prices of %s: exit %d: %s", project, code, output)
		}
		if err := os.MkdirAll(filepath.Join(temporary, "rows"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(temporary, "costroid-rows"), filepath.Join(temporary, "rows", artifact[1])); err != nil {
			t.Fatal(err)
		}
		return artifact[1]
	}
	write(t, filepath.Join(s.checkout, "infra", "costroid-usage.yaml"), "version: 1\n")
	if alone := publish("", "1"); alone != "costroid-rows-1" {
		t.Errorf("one plan is published as %s", alone)
	}
	if argv := s.recorded("argv"); !strings.Contains(argv, " --usage infra/costroid-usage.yaml --out ") || strings.Contains(argv, "--project") {
		t.Errorf("costroid ran with %s", argv)
	}
	// An entry of a matrix that gives no name takes that of its job.
	east := publish("", "2", "SYSTEM_TOTALJOBSINPHASE=2", "AGENT_JOBNAME=plan east")
	west := publish("", "2", "SYSTEM_TOTALJOBSINPHASE=2", "AGENT_JOBNAME=plan west")
	if argv := s.recorded("argv"); east == west || !strings.Contains(argv, " --project plan west ") {
		t.Errorf("two entries are published as %s and %s, and costroid ran with %s", east, west, argv)
	}
	if err := os.RemoveAll(filepath.Join(temporary, "rows")); err != nil {
		t.Fatal(err)
	}
	dev, again, prod := publish("dev", "1"), publish("dev", "10"), publish("prod eu", "1")
	if form := regexp.MustCompile(`^costroid-rows-[0-9a-f]{16}-1$`); !form.MatchString(dev) || !form.MatchString(prod) || dev == prod || again != dev+"0" {
		t.Fatalf("the artifacts are %s, %s and %s", dev, again, prod)
	}
	write(t, filepath.Join(temporary, "rows", dev, "costroid-rows.jsonl"), "an earlier attempt\n")
	write(t, filepath.Join(temporary, "rows", dev, "costroid-rows.infrastructure.json"), "an earlier attempt\n")
	for result, want := range map[string]string{"Succeeded": "success", "SucceededWithIssues": "success", "Failed": "failure", "Canceled": "failure"} {
		if code, output := s.step("report", reportStep, "PLANRESULT="+result); code != 0 {
			t.Fatalf("exit %d: %s", code, output)
		}
		together := filepath.Join(temporary, "costroid-together")
		if argv := s.recorded("argv"); !strings.HasSuffix(argv, "report --rows "+together+" --agent-result none --exit-on-verdict "+want+"\n") {
			t.Errorf("%s: costroid ran with\n%s", result, argv)
		}
		files, err := os.ReadDir(together)
		if err != nil || len(files) != 2 {
			t.Fatalf("the report reads %v, %v", files, err)
		}
		held := read(t, filepath.Join(together, files[0].Name())) + read(t, filepath.Join(together, files[1].Name()))
		if !strings.Contains(held, "dev\n") || !strings.Contains(held, "prod eu\n") {
			t.Errorf("the report reads %q", held)
		}
	}
}

// Both jobs install Costroid as the GitLab template does, line for line, but
// for the directory: an agent's user cannot write to /usr/local/bin. The tools
// a plan may install are at that template's versions.
func TestAzureInstallsWhatTheGitLabTemplateDoes(t *testing.T) {
	_, gitlab := gitLabTemplate(t)
	_, root := azureTemplate(t)
	want := "set -euo pipefail\n" + strings.NewReplacer(
		`$(mktemp -d)`, `$(mktemp -d "$AGENT_TEMPDIRECTORY/install.XXXXXX")`,
		`install -m 0755 "$scratch/costroid-linux-amd64" /usr/local/bin/costroid`,
		`mkdir -p "$AGENT_TEMPDIRECTORY/bin"`+"\n"+`install -m 0755 "$scratch/costroid-linux-amd64" "$AGENT_TEMPDIRECTORY/bin/costroid"`+"\n"+`echo "##vso[task.prependpath]$AGENT_TEMPDIRECTORY/bin"`,
	).Replace(gitLabInstall(t, gitlab))
	for _, job := range []string{"plan", "report"} {
		if got := azureScriptOf(azureStep(t, root, job, installStep)).Value; got != want {
			t.Errorf("the job %s installs by\n%s\nwant\n%s", job, got, want)
		}
	}
	pinned := azureVariables(field(root, "variables"))
	held := 0
	for _, job := range append([]string{".costroid-install", ".costroid-plan", ".costroid-terraform"}, planJobs...) {
		for name, value := range mergeVariables(field(field(gitlab, job), "variables")) {
			if strings.HasSuffix(name, "_VERSION") || strings.HasSuffix(name, "_SHA256") {
				held++
				if pinned[name] != value {
					t.Errorf("%s is %q, and %q on GitLab", name, pinned[name], value)
				}
			}
		}
	}
	if held != 11 {
		t.Errorf("held %d pins, want 11", held)
	}
}
