package recipelint

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const serverRecipe = "github-enterprise-server.yml"

func unpinned(source string) []string {
	var found []string
	for _, finding := range LintBytes("recipe.yml", []byte(source)).Findings {
		if finding.Rule == RuleUnpinned {
			found = append(found, finding.Message)
		}
	}
	return found
}

// TestOneRecipeNamesItsActionsByTheirMajorVersion holds the exception of a
// server's workflow to that one recipe. In every other one, an action of
// GitHub's own by its major version is refused, and so is version 3 of the
// artifact actions, which github.com does not run.
func TestOneRecipeNamesItsActionsByTheirMajorVersion(t *testing.T) {
	pin := regexp.MustCompile(`(actions/(?:checkout|upload-artifact|download-artifact))@[0-9a-f]{40}( # v[0-9.]+)?`)
	excepted, held := 0, 0
	for _, file := range recipeFiles(t) {
		source := read(t, file)
		documents, err := parse([]byte(source))
		if err != nil {
			t.Fatal(err)
		}
		for _, root := range documents {
			if serverWorkflow(root) {
				excepted++
				if filepath.Base(file) != serverRecipe {
					t.Errorf("%s passes for the workflow of a server", file)
				}
			}
		}
		for _, version := range []string{"@v3", "@v7"} {
			if swapped := pin.ReplaceAllString(source, "$1"+version); swapped != source {
				held++
				if len(unpinned(swapped)) == 0 {
					t.Errorf("%s passes with its actions at %s", file, version)
				}
			}
		}
	}
	if excepted != 1 || held == 0 {
		t.Errorf("%d workflows of a server, want 1, and %d recipes held to their pins", excepted, held)
	}
}

// TestAServersWorkflowKeepsEveryOtherPin takes the exception away with each
// thing that would let the workflow run on github.com or reach for more.
func TestAServersWorkflowKeepsEveryOtherPin(t *testing.T) {
	source := read(t, filepath.Join(recipesDir, serverRecipe))
	if found := unpinned(source); len(found) > 0 {
		t.Fatalf("the shipped file: %v", found)
	}
	for name, change := range map[string][2]string{
		"a runner GitHub hosts":              {"runs-on: [self-hosted, linux, x64]", "runs-on: ubuntu-24.04"},
		"a runner an expression names":       {"runs-on: [self-hosted, linux, x64]", "runs-on: ${{ vars.RUNNER }}"},
		"a later artifact action":            {"actions/upload-artifact@v3", "actions/upload-artifact@v4"},
		"an artifact action at a branch":     {"actions/download-artifact@v3", "actions/download-artifact@main"},
		"checkout at a branch":               {"actions/checkout@v6", "actions/checkout@main"},
		"another's action by its version":    {"actions/checkout@v6", "octo/checkout@v6"},
		"another of GitHub's by its version": {"actions/checkout@v6", "actions/cache@v4"},
		"Costroid's own action":              {"      - name: Plan\n", "      - uses: Costroid/costroid/action@v1\n      - name: Plan\n"},
	} {
		if strings.Count(source, change[0]) == 0 {
			t.Fatalf("%s: the recipe holds no %q", name, change[0])
		}
		if len(unpinned(strings.Replace(source, change[0], change[1], 1))) == 0 {
			t.Errorf("%s passes", name)
		}
	}
}

// TestServerGapsNameWhatAServerLacks reads each other recipe for GitHub as a
// server would, and the server's own.
func TestServerGapsNameWhatAServerLacks(t *testing.T) {
	gaps := func(source string) string {
		documents, err := parse([]byte(source))
		if err != nil {
			t.Fatal(err)
		}
		var said []string
		for _, gap := range ServerGaps(documents[0]) {
			said = append(said, gap.Message)
		}
		return strings.Join(said, "\n")
	}
	if said := gaps(read(t, filepath.Join(recipesDir, serverRecipe))); said != "" {
		t.Errorf("the server's own workflow: %s", said)
	}
	plan := gaps(read(t, filepath.Join(recipesDir, "github-terraform-plan.yml")))
	for _, want := range []string{"Costroid/costroid/action@", "Costroid/costroid/.github/workflows/report.yml@", "the job plan asks for the runner ubuntu-24.04"} {
		if !strings.Contains(plan, want) {
			t.Errorf("no gap names %s:\n%s", want, plan)
		}
	}
	const job = "on: pull_request\njobs:\n  one:\n    runs-on: own\n    steps:\n      - uses: "
	for uses, refused := range map[string]bool{
		"actions/upload-artifact@v3":     false,
		"actions/upload-artifact@v3.2.2": false,
		"actions/upload-artifact@0123456789012345678901234567890123456789 # v3.2.2": false,
		"actions/upload-artifact@0123456789012345678901234567890123456789 # v7.0.0": true,
		"actions/download-artifact@v4": true,
		"actions/cache@v4":             false,
	} {
		if said := gaps(job + uses + "\n"); (said != "") != refused {
			t.Errorf("%s: %q", uses, said)
		}
	}
}

// TestTheServersWorkflowInstallsWhatTheGitLabTemplateDoes holds both of its
// installs to the GitLab template's, with the same pins.
func TestTheServersWorkflowInstallsWhatTheGitLabTemplateDoes(t *testing.T) {
	_, gitlab := gitLabTemplate(t)
	source := read(t, filepath.Join(recipesDir, serverRecipe))
	want := strings.NewReplacer(
		`scratch=$(mktemp -d)`, `scratch=$(mktemp -d "$RUNNER_TEMP/install.XXXXXX")`,
		`install -m 0755 "$scratch/costroid-linux-amd64" /usr/local/bin/costroid`,
		`mkdir -p "$RUNNER_TEMP/bin"`+"\n"+`install -m 0755 "$scratch/costroid-linux-amd64" "$RUNNER_TEMP/bin/costroid"`+"\n"+`echo "$RUNNER_TEMP/bin" >>"$GITHUB_PATH"`,
	).Replace(gitLabInstall(t, gitlab))
	documents, err := parse([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	installs := 0
	for _, job := range entries(field(documents[0], "jobs")) {
		for _, step := range sequence(field(job.value, "steps")) {
			if scalarField(step, "name") != "Install Costroid" {
				continue
			}
			installs++
			if got := strings.TrimPrefix(scalarField(step, "run"), "set -euo pipefail\n"); strings.TrimSpace(got) != strings.TrimSpace(strings.TrimPrefix(want, "set -euo pipefail\n")) {
				t.Errorf("the job %s installs by\n%s\nwant\n%s", job.key.Value, got, want)
			}
		}
	}
	if installs != 2 {
		t.Errorf("%d jobs install Costroid, want 2", installs)
	}
	held := 0
	for _, holder := range []string{"", ".costroid-install", ".costroid-terraform"} {
		node := gitlab
		if holder != "" {
			node = field(gitlab, holder)
		}
		for name, value := range mergeVariables(field(node, "variables")) {
			if name != "COSTROID_COMMIT" && !strings.HasSuffix(name, "_VERSION") && !strings.HasSuffix(name, "_SHA256") {
				continue
			}
			held++
			if strings.Count(source, " "+name+": "+value+"\n") != 1 {
				t.Errorf("the workflow does not set %s to %s once, as the GitLab template does", name, value)
			}
		}
	}
	if held < 8 {
		t.Errorf("held %d pins, want 8 or more", held)
	}
}

// TestTheServersCredentialAndTokenStandApart keeps the cloud's credential in the
// one step that plans, the token that comments in the job that holds nothing of
// the branch, and a fork out of both.
func TestTheServersCredentialAndTokenStandApart(t *testing.T) {
	documents, err := parse([]byte(read(t, filepath.Join(recipesDir, serverRecipe))))
	if err != nil {
		t.Fatal(err)
	}
	jobs := field(documents[0], "jobs")
	plan, report := field(jobs, "plan"), field(jobs, "report")
	if !strings.Contains(scalarField(plan, "if"), "github.event.pull_request.head.repo.full_name == github.repository") || !strings.Contains(scalarField(report, "if"), "needs.plan.result != 'skipped'") {
		t.Error("a fork's pull request reaches a job")
	}
	secret := 0
	for _, step := range sequence(field(plan, "steps")) {
		if strings.Contains(text(step), "secrets.") {
			secret++
			if scalarField(step, "name") != "Plan" || strings.Contains(scalarField(step, "run"), "costroid infra") {
				t.Errorf("the step %s holds a secret", scalarField(step, "name"))
			}
		}
	}
	if secret != 1 || strings.Contains(text(plan), "github.token") {
		t.Errorf("%d steps of the plan hold a secret, want 1, and none the token", secret)
	}
	if said := text(report); strings.Contains(said, "secrets.") || strings.Contains(said, "checkout") || !strings.Contains(said, "github.token") {
		t.Error("the job that comments holds more than its token")
	}
}

// TestOnlyTheJobThatSendsAServersRowsMayAskForAToken changes the ingest job of a
// server's workflow into ones that could use its token for more.
func TestOnlyTheJobThatSendsAServersRowsMayAskForAToken(t *testing.T) {
	source := read(t, filepath.Join(recipesDir, serverRecipe))
	asks := func(source string) bool {
		return slices.ContainsFunc(LintBytes("recipe.yml", []byte(source)).Findings, func(f Finding) bool { return f.Rule == RuleIDTokenScope })
	}
	if asks(source) {
		t.Fatal("the shipped ingest job is refused")
	}
	const send, address = "      - name: Send the rows\n        env:\n", "COSTROID_INGEST_URL: ${{ vars.COSTROID_INGEST_URL }}\n"
	for name, change := range map[string][2]string{
		"a checkout first":         {send, "      - uses: actions/checkout@v6\n" + send},
		"a secret beside":          {send, send + "          KEY: ${{ secrets.KEY }}\n"},
		"an address of a branch":   {address, "COSTROID_INGEST_URL: ${{ github.head_ref }}\n"},
		"the report's token":       {"      checks: write\n", "      checks: write\n      id-token: write\n"},
		"a job github.com can run": {"    runs-on: [self-hosted, linux, x64]\n    timeout-minutes: 30\n", "    runs-on: ubuntu-24.04\n    timeout-minutes: 30\n"},
	} {
		if strings.Count(source, change[0]) != 1 {
			t.Fatalf("%s: the recipe holds %d of %q", name, strings.Count(source, change[0]), change[0])
		}
		changed := strings.Replace(source, change[0], change[1], 1)
		if !asks(changed) {
			t.Errorf("%s passes", name)
		}
	}
}
