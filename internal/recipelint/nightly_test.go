package recipelint

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const (
	gitLabRule     = "    - if: $CI_PIPELINE_SOURCE =~ /^(schedule|web)$/ && $CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH\n"
	azureCondition = "    condition: and(succeeded(), in(variables['Build.Reason'], 'Schedule', 'Manual'), eq(variables['Build.SourceBranch'], 'refs/heads/main'))\n"
)

// TestANightlyJobRunsForTheDefaultBranchAlone takes each nightly recipe of
// GitLab CI and Azure Pipelines past its least, one edit at a time.
func TestANightlyJobRunsForTheDefaultBranchAlone(t *testing.T) {
	for file, change := range map[string]struct {
		rule, environment, command, token, key string
	}{
		"gitlab-bills.yml": {RuleBillJob, "  environment:\n    name: costroid-bills\n    action: access\n", "    - costroid bill openai", "COSTROID_BILLS_TOKEN", "OPENAI_ADMIN_KEY"},
		"gitlab-units.yml": {RuleUnitsJob, "  environment:\n    name: costroid-units\n    action: access\n", "    - costroid units send", "COSTROID_UNIT_COUNTS_TOKEN", "DATABASE_URL"},
	} {
		source := read(t, filepath.Join(recipesDir, file))
		for _, edited := range []edit{
			{"no rules", "  rules:\n" + gitLabRule, "", change.rule},
			{"a merge request", gitLabRule, gitLabRule + "    - if: $CI_PIPELINE_SOURCE == \"merge_request_event\"\n", change.rule},
			{"any branch", " && $CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH", "", change.rule},
			{"a push", "$CI_PIPELINE_SOURCE =~ /^(schedule|web)$/ && ", "", change.rule},
			{"either of the two", "/ && $CI_COMMIT_BRANCH", "/ || $CI_COMMIT_BRANCH", change.rule},
			{"a rule with no if", gitLabRule, gitLabRule + "    - when: manual\n", change.rule},
			{"no environment", change.environment, "", change.rule},
			{"an agent", change.command, "    - claude -p hello\n" + change.command, change.rule},
			{"a token in the file", "COSTROID_PLATFORM_TOKEN: $" + change.token + "\n", "COSTROID_PLATFORM_TOKEN: not-a-secret\n", change.rule},
			{"a key in the file", "    COSTROID_PLATFORM_URL: https://app.costroid.com\n", "    COSTROID_PLATFORM_URL: https://app.costroid.com\n    " + change.key + ": not-a-secret\n", change.rule},
		} {
			t.Run(file+"/"+edited.name, func(t *testing.T) { expectRule(t, source, edited) })
		}
	}
	for file, change := range map[string]struct {
		rule, group, secret, command string
	}{
		"azure-bills.yml": {RuleBillJob, "    variables:\n      - group: costroid-bills\n", "          OPENAI_ADMIN_KEY: $(OPENAI_ADMIN_KEY)\n", "      - bash: costroid bill openai"},
		"azure-units.yml": {RuleUnitsJob, "    variables:\n      - group: costroid-units\n", "          COSTROID_PLATFORM_TOKEN: $(COSTROID_UNIT_COUNTS_TOKEN)\n", "      - bash: costroid units send"},
	} {
		source := read(t, filepath.Join(recipesDir, file))
		name, _, _ := strings.Cut(strings.TrimSpace(change.secret), ":")
		for _, edited := range []edit{
			{"pull requests", "pr: none\n", "", change.rule},
			{"no condition", azureCondition, "", change.rule},
			{"a pull request's build", "'Schedule', 'Manual'", "'Schedule', 'PullRequest'", change.rule},
			{"any branch", ", eq(variables['Build.SourceBranch'], 'refs/heads/main')", "", change.rule},
			{"either of the two", "and(succeeded(), in(", "or(succeeded(), in(", change.rule},
			{"no variable group", change.group, "", change.rule},
			{"an agent", change.command, "      - bash: claude -p hello\n" + change.command, change.rule},
			{"no secret on the step", change.secret, "", change.rule},
			{"a secret in the file", change.secret, "          " + name + ": not-a-secret\n", change.rule},
		} {
			t.Run(file+"/"+edited.name, func(t *testing.T) { expectRule(t, source, edited) })
		}
	}
}

// TestTheJobThatCountsIsHeldAsTheOneThatSends takes the rules from the job
// that reads the database alone.
func TestTheJobThatCountsIsHeldAsTheOneThatSends(t *testing.T) {
	source := read(t, filepath.Join(recipesDir, "gitlab-units.yml"))
	expectRule(t, source, edit{"a job that anybody starts", "costroid:count:\n  extends: .costroid-units\n", "costroid:count:\n  stage: test\n", RuleUnitsJob})
}

func TestAConditionOfAzurePipelinesSplitsIntoItsTerms(t *testing.T) {
	for condition, want := range map[string][]string{
		"and(succeeded(), eq(variables['a'], 'b, c)'))": {"succeeded()", "eq(variables['a'], 'b, c)')"},
		"and(a, b) || and(c, d)":                        nil,
		"or(a, b)":                                      nil,
		"":                                              nil,
	} {
		if got := azureTerms(condition); !slices.Equal(got, want) {
			t.Errorf("%q splits into %q, want %q", condition, got, want)
		}
	}
}

// TestNightlyRecipesInstallAsTheOthersDo holds the install of each to the one
// of the system's first recipe, whose tests run it, and what it reads to the
// same release, commit and sums.
func TestNightlyRecipesInstallAsTheOthersDo(t *testing.T) {
	_, gitlab := gitLabTemplate(t)
	first := field(gitlab, ".costroid-install")
	wants := mergeVariables(field(gitlab, "variables"), field(first, "variables"))
	for _, file := range []string{"gitlab-bills.yml", "gitlab-units.yml"} {
		nightly := field(document(t, read(t, filepath.Join(recipesDir, file))), ".costroid-nightly")
		if got, want := text(field(nightly, "before_script")), text(field(first, "before_script")); got != want {
			t.Errorf("%s installs Costroid otherwise than %s", file, gitLabRecipe)
		}
		if image := scalarField(nightly, "image"); image != wants["COSTROID_JOB_IMAGE"] {
			t.Errorf("%s runs in %s, want %s", file, image, wants["COSTROID_JOB_IMAGE"])
		}
		holdInstallVariables(t, file, mergeVariables(field(nightly, "variables")), wants)
	}
	azure := document(t, read(t, filepath.Join(recipesDir, azureRecipe)))
	want := azureInstall(t, azureItems(field(azure, "jobs"))[0])
	for _, file := range []string{"azure-bills.yml", "azure-units.yml"} {
		root := document(t, read(t, filepath.Join(recipesDir, file)))
		for _, job := range azureItems(field(root, "jobs")) {
			if azureInstall(t, job) != want {
				t.Errorf("%s, job %s, installs Costroid otherwise than %s", file, scalarField(job, "job"), azureRecipe)
			}
		}
		holdInstallVariables(t, file, azureVariables(field(root, "variables")), azureVariables(field(azure, "variables")))
	}
}

// azureInstall is the script that installs Costroid in a job.
func azureInstall(t *testing.T, job *yaml.Node) string {
	t.Helper()
	for _, step := range azureItems(field(job, "steps")) {
		if scalarField(step, "displayName") == "Install Costroid" {
			return azureScriptOf(step).Value
		}
	}
	t.Fatal("no step installs Costroid")
	return ""
}

func holdInstallVariables(t *testing.T, file string, got, want map[string]string) {
	t.Helper()
	for _, name := range []string{"COSTROID_VERSION", "COSTROID_COMMIT", "COSTROID_MIRROR", "COSIGN_VERSION", "COSIGN_SHA256", "SIGSTORE_TRUSTED_ROOT_SHA256"} {
		value, set := got[name]
		if !set || value != want[name] {
			t.Errorf("%s sets %s to %q, want %q", file, name, value, want[name])
		}
	}
}

// TestEveryNightlyRecipeAsksTheSameQuestion holds the query and the commands
// of each system's recipe to GitHub's.
func TestEveryNightlyRecipeAsksTheSameQuestion(t *testing.T) {
	squeeze := func(text string) string { return strings.Join(strings.Fields(text), " ") }
	source := read(t, filepath.Join(recipesDir, unitsRecipe))
	_, query, _ := strings.Cut(source, "          psql ")
	query, _, _ = strings.Cut("psql "+query, "      - name: Send the counts")
	for file, wants := range map[string][]string{
		"gitlab-units.yml": {query, `costroid units send --metric "$METRIC" --counts orders.csv --names "$NAMES"`},
		"azure-units.yml":  {query, `costroid units send --metric "$METRIC" --counts orders.csv --names "$NAMES"`},
		"gitlab-bills.yml": {`costroid bill anthropic --account-id "$ACCOUNT_ID" --account-name "$ACCOUNT_NAME" ${COSTROID_BILLS_TEAMS:+--teams "$COSTROID_BILLS_TEAMS"}`, `costroid bill openai --account-id "$ACCOUNT_ID" --account-name "$ACCOUNT_NAME"`},
		"azure-bills.yml":  {`costroid bill anthropic --account-id "$ACCOUNT_ID" --account-name "$ACCOUNT_NAME"`, `costroid bill openai --account-id "$ACCOUNT_ID" --account-name "$ACCOUNT_NAME"`},
	} {
		text := squeeze(read(t, filepath.Join(recipesDir, file)))
		for _, want := range wants {
			if !strings.Contains(text, squeeze(want)) {
				t.Errorf("%s does not run %q", file, want)
			}
		}
	}
}
