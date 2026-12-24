package recipelint

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	planRecipe   = "github-terraform-plan.yml"
	bicepRecipe  = "github-bicep-what-if.yml"
	stackRecipe  = "github-cloudformation-change-set.yml"
	pulumiRecipe = "github-pulumi-preview.yml"
)

// TestOnlyThePlanStepGetsTheCloudCredential holds the recipes with no agent to
// what their headers and the guide say: in the job that plans, the secrets
// stand in the plan step's environment and nowhere else, and Costroid's step
// starts after it with no environment of its own.
func TestOnlyThePlanStepGetsTheCloudCredential(t *testing.T) {
	for _, c := range []struct {
		recipe, step string
		secrets      []string
	}{
		{planRecipe, "Plan", []string{"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY"}},
		{bicepRecipe, "What-if", []string{"AZURE_CLIENT_ID", "AZURE_CLIENT_SECRET", "AZURE_TENANT_ID", "AZURE_SUBSCRIPTION_ID"}},
		{stackRecipe, "Change set", []string{"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY"}},
		{pulumiRecipe, "Preview", []string{"PULUMI_ACCESS_TOKEN", "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY"}},
	} {
		t.Run(c.recipe, func(t *testing.T) { onlyStepGets(t, c.recipe, c.step, c.secrets) })
	}
}

func onlyStepGets(t *testing.T, recipe, plans string, want []string) {
	t.Helper()
	documents, err := parse([]byte(read(t, filepath.Join(recipesDir, recipe))))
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
		case name == plans:
			planned = true
			if !slices.Equal(secrets, want) {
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
		t.Errorf("no step is named %s", plans)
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
	if want := "costroid: the estimate stage reads infrastructure-plan, infrastructure-file or manifests-after, and all are empty: name what an earlier step saved\n"; code != 125 || output != want {
		t.Errorf("exit %d: %s", code, output)
	}
}

// planScript is what a step of a recipe's plan job runs.
func planScript(t *testing.T, recipe, name string) string {
	t.Helper()
	documents, err := parse([]byte(read(t, filepath.Join(recipesDir, recipe))))
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range sequence(field(field(field(documents[0], "jobs"), "plan"), "steps")) {
		if scalarField(step, "name") == name {
			return scalarField(step, "run")
		}
	}
	t.Fatalf("%s has no step %s", recipe, name)
	return ""
}

// TestTheWhatIfStepKeepsAnAnswerOnlyOnceItSucceeded runs the step of the Bicep
// recipe against a stand-in for az. An answer goes to the file the estimate
// reads. A sign-in or a what-if that fails fails the step and leaves no such
// file, so the comment says there is no estimate. The sign-in is gone either
// way, and the password is on no line the step prints.
func TestTheWhatIfStepKeepsAnAnswerOnlyOnceItSucceeded(t *testing.T) {
	script := planScript(t, bicepRecipe, "What-if")
	const az = `#!/bin/sh
printf '%s\n' "$*" >>"$RUNNER_TEMP/asked"
mkdir -p "$AZURE_CONFIG_DIR" && : >"$AZURE_CONFIG_DIR/token"
case "$FAILS:$1" in
"$1:$1") echo "ERROR: refused" >&2; exit 1 ;;
*:deployment) echo '{"status":"Succeeded","changes":[]}' ;;
esac
`
	for fails, kept := range map[string]bool{"": true, "login": false, "deployment": false} {
		bin, temp := t.TempDir(), t.TempDir()
		if err := os.WriteFile(filepath.Join(bin, "az"), []byte(az), 0o755); err != nil {
			t.Fatal(err)
		}
		signedIn := filepath.Join(temp, "azure")
		command := exec.Command("bash", "-e", "-c", script)
		command.Env = []string{
			"PATH=" + bin + ":" + os.Getenv("PATH"), "RUNNER_TEMP=" + temp, "AZURE_CONFIG_DIR=" + signedIn, "FAILS=" + fails,
			"AZURE_CLIENT_ID=client", "AZURE_CLIENT_SECRET=-pass word", "AZURE_TENANT_ID=tenant", "AZURE_SUBSCRIPTION_ID=subscription", "AZURE_RESOURCE_GROUP=shop",
		}
		printed, err := command.CombinedOutput()
		answer, unread := os.ReadFile(filepath.Join(temp, "what-if.json"))
		if (err == nil) != kept || (unread == nil) != kept || kept && !strings.HasPrefix(string(answer), "{") {
			t.Errorf("az %q fails: %v, the answer %q, %v\n%s", fails, err, answer, unread, printed)
		}
		if _, err := os.Stat(signedIn); !os.IsNotExist(err) {
			t.Errorf("az %q fails: the sign-in is still there: %v", fails, err)
		}
		if strings.Contains(string(printed), "pass word") {
			t.Errorf("az %q fails: the step prints the password:\n%s", fails, printed)
		}
		if kept {
			asked := read(t, filepath.Join(temp, "asked"))
			for _, want := range []string{"--password=-pass word", "deployment group what-if --subscription subscription --resource-group shop", "--validation-level ProviderNoRbac --no-pretty-print"} {
				if !strings.Contains(asked, want) {
					t.Errorf("az was not asked with %q:\n%s", want, asked)
				}
			}
		}
	}
}

// TestTheChangeSetStepKeepsAChangeSetOnlyOnceItHasAllOfIt runs the step of the
// CloudFormation recipe against a stand-in for aws. The change set and its
// template go to the file the estimate reads. One that cannot be made or read
// fails the step and leaves no such file, and so does an answer that names no
// change set. A template that changes nothing passes and leaves a change set
// with no change. A change set that was made is deleted in each case.
// No line the step prints holds the number of the account. With a bucket named,
// the step uploads the template and what it names there first, and one that
// cannot be uploaded makes no change set.
func TestTheChangeSetStepKeepsAChangeSetOnlyOnceItHasAllOfIt(t *testing.T) {
	script := planScript(t, stackRecipe, "Change set")
	const made = "arn:aws:cloudformation:eu-central-1:111122223333:changeSet/awscli-cloudformation-package-deploy-1766361600/5b0c8c3a"
	const aws = `#!/bin/sh
printf '%s\n' "$*" >>"$RUNNER_TEMP/asked"
[ "$2" != "$FAILS" ] || { echo "An error occurred (AccessDenied)" >&2; exit 254; }
case "$2" in
package)
	printf 'Successfully packaged artifacts\n' ;;
deploy)
	printf '\nWaiting for changeset to be created..\n'
	[ -z "$SAYS" ] || { printf '\n%s\n' "$SAYS"; exit 0; }
	printf 'Changeset created successfully. Run the following command to review changes:\naws cloudformation describe-change-set --change-set-name %s\n' "$MADE" ;;
describe-change-set) echo '{"ChangeSetName":"a"}' ;;
get-template) echo '{"TemplateBody":{}}' ;;
esac
`
	const whole, unchanged = "{\"ChangeSetName\":\"a\"}\n{\"TemplateBody\":{}}\n", "{\"Changes\": []}\n"
	for _, c := range []struct {
		fails, says, kept string
		passes, deleted   bool
		bucket            string
	}{
		{"", "", whole, true, true, ""},
		{"", "No changes to deploy. Stack shop is up to date", unchanged, true, false, ""},
		{"", "Something else", "", false, false, ""},
		{"deploy", "", "", false, false, ""},
		{"describe-change-set", "", "", false, true, ""},
		{"get-template", "", "", false, true, ""},
		{"", "", whole, true, true, "shop-builds"},
		{"", "No changes to deploy. Stack shop is up to date", unchanged, true, false, "shop-builds"},
		{"package", "", "", false, false, "shop-builds"},
	} {
		bin, temp := t.TempDir(), t.TempDir()
		if err := os.WriteFile(filepath.Join(bin, "aws"), []byte(aws), 0o755); err != nil {
			t.Fatal(err)
		}
		command := exec.Command("bash", "-e", "-c", script)
		command.Env = []string{
			"PATH=" + bin + ":" + os.Getenv("PATH"), "RUNNER_TEMP=" + temp, "FAILS=" + c.fails, "SAYS=" + c.says, "MADE=" + made,
			"STACK_NAME=shop", "TEMPLATE_FILE=infra/my template.yaml", "TEMPLATE_BUCKET=" + c.bucket,
		}
		printed, err := command.CombinedOutput()
		kept, unread := os.ReadFile(filepath.Join(temp, "change-set"))
		if (err == nil) != c.passes || (unread == nil) != (c.kept != "") || string(kept) != c.kept {
			t.Errorf("aws %q fails, says %q: %v, the file %q, %v\n%s", c.fails, c.says, err, kept, unread, printed)
		}
		if strings.Contains(string(printed), "111122223333") {
			t.Errorf("aws %q fails: the step prints the account:\n%s", c.fails, printed)
		}
		asked := read(t, filepath.Join(temp, "asked"))
		if strings.Contains(asked, "cloudformation delete-change-set --change-set-name "+made+"\n") != c.deleted {
			t.Errorf("aws %q fails, says %q: aws was asked\n%s", c.fails, c.says, asked)
		}
		wants := []string{"cloudformation deploy --no-execute-changeset --no-fail-on-empty-changeset --stack-name shop --template-file infra/my template.yaml "}
		if c.bucket != "" {
			const to = "--s3-bucket shop-builds --s3-prefix costroid "
			wants = []string{
				"cloudformation package --template-file infra/my template.yaml " + to + "--output-template-file " + temp + "/template.yaml\n",
				"cloudformation deploy --no-execute-changeset --no-fail-on-empty-changeset " + to + "--stack-name shop --template-file " + temp + "/template.yaml ",
			}
		}
		if c.fails == "package" {
			wants = wants[:1]
			if strings.Contains(asked, "cloudformation deploy ") {
				t.Errorf("a template that was not uploaded is deployed:\n%s", asked)
			}
		}
		if c.kept == whole {
			wants = append(wants, "describe-change-set --change-set-name "+made+" --include-property-values", "get-template --change-set-name "+made+" --template-stage Processed")
		}
		for _, want := range wants {
			if !strings.Contains(asked, want) {
				t.Errorf("aws was not asked with %q:\n%s", want, asked)
			}
		}
		if strings.Contains(asked, "execute-change-set") {
			t.Errorf("the step executes the change set:\n%s", asked)
		}
	}
}

// TestTheChangeSetStepReadsEachStackOfAList runs the step with more than one
// stack against a stand-in for aws. Each stack leaves a file of its own, and a
// template of its own is the one it is read from. One that AWS refuses fails the
// step, and the list beside the others names it and no other.
func TestTheChangeSetStepReadsEachStackOfAList(t *testing.T) {
	script := planScript(t, stackRecipe, "Change set")
	const aws = `#!/bin/sh
printf '%s\n' "$*" >>"$RUNNER_TEMP/asked"
set -- "$2" "$@"
case "$1 $*" in
"deploy "*"--stack-name $REFUSES "*) echo "An error occurred (ValidationError)" >&2; exit 254 ;;
"deploy "*"--stack-name same "*) echo 'No changes to deploy. Stack same is up to date' ;;
"deploy "*) printf '%s\n' "$*" | sed 's|.*--stack-name \([^ ]*\) .*|describe-change-set --change-set-name arn:aws:cloudformation:eu-central-1:111122223333:changeSet/\1/1|' ;;
"describe-change-set "* | "get-template "*) printf '{"%s":"%s"}\n' "$1" "$(printf '%s' "$*" | sed 's|.*changeSet/\([^/]*\)/1.*|\1|')" ;;
esac
`
	const list = "shop jobs=infra/jobs.yaml\n same"
	answers := func(stack string) string {
		return `{"describe-change-set":"` + stack + `"}` + "\n" + `{"get-template":"` + stack + `"}` + "\n"
	}
	for refuses, want := range map[string]map[string]string{
		"none": {"shop/plan.json": answers("shop"), "jobs/plan.json": answers("jobs"), "same/plan.json": "{\"Changes\": []}\n", "stacks.json": "[]\n"},
		"shop": {"jobs/plan.json": answers("jobs"), "same/plan.json": "{\"Changes\": []}\n", "stacks.json": `[{"Name":"shop","Result":"failed"}]` + "\n"},
		"same": {"shop/plan.json": answers("shop"), "jobs/plan.json": answers("jobs"), "stacks.json": `[{"Name":"same","Result":"failed"}]` + "\n"},
	} {
		bin, temp := t.TempDir(), t.TempDir()
		if err := os.WriteFile(filepath.Join(bin, "aws"), []byte(aws), 0o755); err != nil {
			t.Fatal(err)
		}
		command := exec.Command("bash", "-e", "-c", script)
		command.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "RUNNER_TEMP=" + temp, "REFUSES=" + refuses, "STACK_NAME=" + list, "TEMPLATE_FILE=template.yaml", "TEMPLATE_BUCKET="}
		printed, err := command.CombinedOutput()
		if (err == nil) != (refuses == "none") || (refuses != "none") != strings.Contains(string(printed), "::error::There is no change set of "+refuses+" to price") {
			t.Errorf("aws refuses %s: %v\n%s", refuses, err, printed)
		}
		kept := map[string]string{}
		for _, name := range []string{"shop/plan.json", "jobs/plan.json", "same/plan.json", "stacks.json"} {
			if data, err := os.ReadFile(filepath.Join(temp, "change-set", name)); err == nil {
				kept[name] = string(data)
			}
		}
		if !maps.Equal(kept, want) {
			t.Errorf("aws refuses %s: the step leaves %q, want %q\n%s", refuses, kept, want, printed)
		}
		asked := read(t, filepath.Join(temp, "asked"))
		for _, each := range []string{"--stack-name shop --template-file template.yaml ", "--stack-name jobs --template-file infra/jobs.yaml ", "--stack-name same --template-file template.yaml "} {
			if !strings.Contains(asked, each) {
				t.Errorf("aws was not asked with %q:\n%s", each, asked)
			}
		}
		if made, deleted := strings.Count(asked, "--include-property-values"), strings.Count(asked, "delete-change-set"); made != deleted {
			t.Errorf("aws refuses %s: %d change sets were made and %d deleted:\n%s", refuses, made, deleted, asked)
		}
	}
}

// TestTheChangeSetStepRefusesAStackListedTwice lists one stack three times, with
// another template once. Which of them is meant is not told, so AWS is not asked
// about it, and the step fails once in its name. The other stack is read.
func TestTheChangeSetStepRefusesAStackListedTwice(t *testing.T) {
	bin, temp := t.TempDir(), t.TempDir()
	const aws = "#!/bin/sh\nprintf '%s\\n' \"$*\" >>\"$RUNNER_TEMP/asked\"\necho 'No changes to deploy. Stack is up to date'\n"
	if err := os.WriteFile(filepath.Join(bin, "aws"), []byte(aws), 0o755); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("bash", "-e", "-c", planScript(t, stackRecipe, "Change set"))
	command.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "RUNNER_TEMP=" + temp, "STACK_NAME=shop my.jobs shop=infra/shop.yaml\n shop", "TEMPLATE_FILE=template.yaml", "TEMPLATE_BUCKET="}
	printed, err := command.CombinedOutput()
	if says := strings.Count(string(printed), "::error::STACK_NAME lists shop more than once, so it has no price. List it once.\n"); err == nil || says != 1 {
		t.Errorf("the step ends with %v:\n%s", err, printed)
	}
	if asked := read(t, filepath.Join(temp, "asked")); strings.Contains(asked, "--stack-name shop ") || !strings.Contains(asked, "--stack-name my.jobs ") {
		t.Errorf("aws was asked\n%s", asked)
	}
	if refused := read(t, filepath.Join(temp, "change-set", "stacks.json")); refused != `[{"Name":"shop","Result":"failed"}]`+"\n" {
		t.Errorf("the list beside the plans is %s", refused)
	}
}

// TestThePreviewStepKeepsAPreviewOnlyOnceItSucceeded runs the step of the
// Pulumi recipe against a stand-in for pulumi. A preview goes to the file the
// estimate reads. One that fails, which writes its file all the same, fails the
// step and leaves no such file. No line the step prints holds what the file does,
// and the file is its owner's alone.
func TestThePreviewStepKeepsAPreviewOnlyOnceItSucceeded(t *testing.T) {
	script := planScript(t, pulumiRecipe, "Preview")
	const pulumi = `#!/bin/sh
printf '%s\n' "$*" >>"$RUNNER_TEMP/asked"
echo '{"diagnostics":[{"message":"Hunter2"}]}'
exit "$EXITS"
`
	for exits, passes := range map[string]bool{"0": true, "1": false, "255": false} {
		bin, temp := t.TempDir(), t.TempDir()
		if err := os.WriteFile(filepath.Join(bin, "pulumi"), []byte(pulumi), 0o755); err != nil {
			t.Fatal(err)
		}
		command := exec.Command("bash", "-e", "-c", script)
		command.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "RUNNER_TEMP=" + temp, "EXITS=" + exits, "PULUMI_STACK=acme/shop/dev"}
		printed, err := command.CombinedOutput()
		info, missing := os.Stat(filepath.Join(temp, "preview.json"))
		if (err == nil) != passes || (missing == nil) != passes || passes && info.Mode().Perm() != 0o600 {
			t.Errorf("pulumi exits %s: %v, the file %v, %v\n%s", exits, err, info, missing, printed)
		}
		if strings.Contains(string(printed), "Hunter2") || !passes && !strings.Contains(string(printed), "The preview of acme/shop/dev failed.") {
			t.Errorf("pulumi exits %s: the step prints\n%s", exits, printed)
		}
		if asked := read(t, filepath.Join(temp, "asked")); asked != "preview --stack acme/shop/dev --json --show-sames --non-interactive\n" {
			t.Errorf("pulumi was asked\n%s", asked)
		}
	}
}
