package recipelint

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const changedPathsHeading = "### Plan only when the infrastructure changes\n"

// changedPathsBlocks are the two YAML blocks docs/infrastructure.md gives a
// reader to paste, for GitHub Actions and for GitLab CI.
func changedPathsBlocks(t *testing.T) (string, string) {
	t.Helper()
	_, section, found := strings.Cut(read(t, filepath.Join(docsDir, "infrastructure.md")), changedPathsHeading)
	if !found {
		t.Fatalf("docs/infrastructure.md has no %q", changedPathsHeading)
	}
	section, _, _ = strings.Cut(section, "\n### ")
	blocks := regexp.MustCompile("(?s)```yaml\n(.*?)```").FindAllStringSubmatch(section, -1)
	if len(blocks) != 2 {
		t.Fatalf("%d blocks of YAML, want one of each host", len(blocks))
	}
	return blocks[0][1], blocks[1][1]
}

// changedPathsSteps is the recipe with the steps of the docs in place of its
// own, each action at the commit the recipe pins or the action's own does.
func changedPathsSteps(t *testing.T) string {
	t.Helper()
	recipe := read(t, filepath.Join(recipesDir, "github-terraform-plan.yml"))
	steps, _ := changedPathsBlocks(t)
	pinned := recipe + read(t, filepath.Join(repositoryRoot, "action", "action.yml"))
	steps = regexp.MustCompile(`uses: (\S+)@<commit>( # v<release>)?`).ReplaceAllStringFunc(steps, func(line string) string {
		action, _, _ := strings.Cut(line, "<commit>")
		at := regexp.MustCompile(regexp.QuoteMeta(action) + `[^\n]+`).FindString(pinned)
		if at == "" {
			t.Errorf("neither the recipe nor the action pins what %q names", line)
		}
		return at
	})
	start, end := strings.Index(recipe, "      - uses: actions/checkout@"), strings.Index(recipe, "\n  ingest:")
	if start < 0 || end < start {
		t.Fatal("the recipe has no plan job to put the steps in")
	}
	return recipe[:start] + steps + recipe[end:]
}

// changedRepository is a checkout whose head changes the file named and whose
// parent does not, with the base's id.
func changedRepository(t *testing.T, directory, changed string) string {
	t.Helper()
	script := `git init -q . && mkdir -p infra app && echo 1 > infra/main.tf && echo 1 > app/main.go && git add -A
git -c user.name=a -c user.email=a@example.com commit -q -m base && git rev-parse HEAD > ../base
echo 2 > ` + changed + ` && git -c user.name=a -c user.email=a@example.com commit -q -a -m change`
	if output, err := inDirectory(t, directory, script); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
	return strings.TrimSpace(read(t, filepath.Join(filepath.Dir(directory), "base")))
}

// TestTheDocsJobOfChangedPathsIsARecipe holds the steps of the docs to every
// rule the recipes keep, and runs the step that looks at the change: it plans
// when the directory changed, when it did not it says so, and a comparison
// that fails plans.
func TestTheDocsJobOfChangedPathsIsARecipe(t *testing.T) {
	source := changedPathsSteps(t)
	if findings := LintBytes("costroid.yml", []byte(source)).Findings; len(findings) > 0 {
		t.Errorf("the recipe with the docs' steps has findings: %v", findings)
	}
	documents, err := parse([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	var look, say string
	for _, step := range sequence(field(field(field(documents[0], "jobs"), "plan"), "steps")) {
		switch scalarField(step, "name") {
		case "Look for infrastructure in the change":
			look = scalarField(step, "run")
		case "Say that there is nothing to plan":
			say = scalarField(step, "run")
		}
	}
	if look == "" || say != `costroid infra estimate --unavailable no_project --out "$RUNNER_TEMP/costroid-rows.jsonl"` {
		t.Fatalf("the steps look with %q and say with %q", look, say)
	}
	for changed, want := range map[string]string{"infra/main.tf": "plan=true\n", "app/main.go": "plan=false\n", "": "plan=true\n"} {
		s := newShell(t)
		checkout, output := filepath.Join(s.root, "checkout"), filepath.Join(s.root, "output")
		if err := os.Mkdir(checkout, 0o755); err != nil {
			t.Fatal(err)
		}
		if changed != "" {
			changedRepository(t, checkout, changed)
		}
		code, said := s.runLines(checkout, []string{look}, "PATH="+os.Getenv("PATH"), "TF_DIRECTORY=infra", "GITHUB_OUTPUT="+output)
		if code != 0 || read(t, output) != want {
			t.Errorf("a change of %q: exit %d, %q, want %q: %s", changed, code, read(t, output), want, said)
		}
	}
}

// TestTheDocsLinesOfChangedPathsRunInTheGitLabJob runs the template's job with
// the lines of the docs: a merge request that changes nothing under the
// directory leaves the note and calls no terraform, and another is planned.
func TestTheDocsLinesOfChangedPathsRunInTheGitLabJob(t *testing.T) {
	_, block := changedPathsBlocks(t)
	documents, err := parse([]byte(block))
	if err != nil {
		t.Fatal(err)
	}
	before := sequence(field(field(documents[0], "costroid:terraform"), "before_script"))
	if len(before) != 2 || text(before[0]) != ".costroid-plan\nbefore_script" {
		t.Fatalf("the lines do not follow the template's own: %s", block)
	}
	for changed, want := range map[string]string{"infra/main.tf": "infra estimate --plan ", "app/main.go": "infra estimate --unavailable no_project --out costroid-rows.jsonl"} {
		s := newPlanShell(t)
		s.stubClouds()
		base := changedRepository(t, s.checkout, changed)
		if output, err := inDirectory(t, s.checkout, "git remote add origin ."); err != nil {
			t.Fatalf("%v: %s", err, output)
		}
		code, output := s.jobAfter("costroid:terraform", []string{before[1].Value}, "CI_MERGE_REQUEST_DIFF_BASE_SHA="+base)
		calls := strings.Split(strings.TrimSpace(s.recorded("argv")), "\n")
		if code != 0 || !slices.ContainsFunc(calls, func(call string) bool { return strings.HasPrefix(call, want) }) {
			t.Errorf("a change of %s: exit %d, costroid ran with %q: %s", changed, code, calls, output)
		}
		if planned := s.recorded("signed-in") != ""; planned != (changed == "infra/main.tf") {
			t.Errorf("a change of %s: terraform planned is %v", changed, planned)
		}
		s.clean(output)
	}
}
