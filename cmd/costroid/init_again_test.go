package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid"
)

const checkWorkflow = workflowDir + "/costroid.yml"

// againRepository is a git repository on main in which a plain init ran, with
// a remote to push to and a fake gh that opens a pull request.
func againRepository(t *testing.T) string {
	t.Helper()
	installFakes(t)
	bin := os.Getenv("PATH")
	if err := os.Remove(filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+realPath)
	t.Setenv("TEST_AGENT_KEY", "sk-ant-test-again")
	root := gitRepository(t)
	runGit(t, root, "branch", "--move", "main")
	remote := t.TempDir()
	runGit(t, remote, "init", "--bare", "--quiet")
	runGit(t, root, "remote", "add", "origin", remote)
	if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, "github", "--agent", "claude"); code != 0 {
		t.Fatalf("the plain init: exit %d: %s", code, stderr)
	}
	return root
}

// realPath is the PATH the tests started with.
var realPath = os.Getenv("PATH")

func initAgain(t *testing.T, root string, flags ...string) (int, string) {
	t.Helper()
	return runPR(t, root, testPR, append([]string{"github", "--agent", "claude", "--pr", "--key-env", "TEST_AGENT_KEY"}, flags...)...)
}

// TestInitPRGoesOnFromAPlainInit runs init, then init --pr: the second commits
// the files the first wrote, as they are.
func TestInitPRGoesOnFromAPlainInit(t *testing.T) {
	root := againRepository(t)
	code, output := initAgain(t, root)
	if code != 0 || !strings.Contains(output, "costroid: "+checkWorkflow+" exists as init writes it, so init commits it as it is\n") {
		t.Fatalf("exit %d:\n%s", code, output)
	}
	held := strings.Fields(runGit(t, root, "ls-tree", "-r", "--name-only", "origin/try-costroid"))
	if want := []string{checkWorkflow, "costroid.yml"}; !slices.Equal(held, want) {
		t.Errorf("the pushed branch holds %v, want %v", held, want)
	}

	for name, on := range map[string]string{"on its branch": "try-costroid", "from main": "main"} {
		runGit(t, root, "switch", "--quiet", on)
		before := runGit(t, root, "status", "--porcelain")
		code, output := initAgain(t, root)
		for _, next := range []string{"gh pr view try-costroid --web", "git push --set-upstream origin try-costroid", "gh pr create --fill --head try-costroid", "git branch -D try-costroid"} {
			if !strings.Contains(output, next) {
				t.Errorf("a second --pr %s does not name %s:\n%s", name, next, output)
			}
		}
		if code != exitFailure || strings.Contains(output, "ran:\tgh") || runGit(t, root, "status", "--porcelain") != before {
			t.Errorf("a second --pr %s: exit %d, and it changed something:\n%s", name, code, output)
		}
	}

	runGit(t, root, "switch", "--quiet", "try-costroid")
	runGit(t, root, "branch", "--move", "--force", "main")
	if code, output := initAgain(t, root); code != exitFailure || !strings.Contains(output, checkWorkflow+" is committed already, so --pr has nothing to add. Push the branch it is on") {
		t.Errorf("a committed workflow: exit %d:\n%s", code, output)
	}
	troubleshootingHolds(t, "the branch try-costroid exists already, so init changed nothing.", "is committed already, so --pr has nothing to add.", "exists as init writes it, so init commits it as it is")
}

// TestInitPRTakesTheConnectWorkflowAPlainInitWrote does the same with the
// workflow that binds the owner to Costroid Platform.
func TestInitPRTakesTheConnectWorkflowAPlainInitWrote(t *testing.T) {
	root := againRepository(t)
	platform := []string{"--platform-url", "https://app.costroid.com"}
	if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, append([]string{"github", "--agent", "claude", "--force"}, platform...)...); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if code, output := initAgain(t, root, platform...); code != 0 {
		t.Fatalf("exit %d:\n%s", code, output)
	}
	if held := strings.Fields(runGit(t, root, "ls-tree", "-r", "--name-only", "origin/try-costroid")); len(held) != 3 {
		t.Errorf("the pushed branch holds %v", held)
	}
	if code, output := initAgain(t, root, platform...); code != exitFailure || !strings.Contains(output, "the branch try-costroid exists already") {
		t.Errorf("a second --pr: exit %d:\n%s", code, output)
	}
}

// TestInitPRLeavesAWorkflowYouChanged changes the workflow between the two.
// The commands that init names then open the pull request with it as it is.
func TestInitPRLeavesAWorkflowYouChanged(t *testing.T) {
	root := againRepository(t)
	changed := readFile(t, filepath.Join(root, checkWorkflow)) + "# ours\n"
	writeFile(t, filepath.Join(root, checkWorkflow), changed)
	code, output := initAgain(t, root)
	_, commands, found := strings.Cut(output, "with it as it is, run ")
	commands, _, ended := strings.Cut(commands, ". To write it again, pass --force")
	if code != exitFailure || !found || !ended || strings.Contains(output, "ran:\tgh") || readFile(t, filepath.Join(root, checkWorkflow)) != changed {
		t.Fatalf("exit %d:\n%s", code, output)
	}
	shell := exec.Command("sh", "-c", commands)
	shell.Dir, shell.Stdin = root, strings.NewReader("sk-ant-test-again\n")
	if output, err := shell.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", commands, err, output)
	}
	if held := runGit(t, root, "show", "origin/try-costroid:"+checkWorkflow); strings.TrimSpace(held) != strings.TrimSpace(changed) {
		t.Error("the pushed workflow is not the changed one")
	}
	if untracked := runGit(t, root, "status", "--porcelain"); untracked != "" {
		t.Errorf("the commands left %q", untracked)
	}
	troubleshootingHolds(t, "exists and is not what this command writes, so init left it.")
}

func troubleshootingHolds(t *testing.T, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(readFile(t, troubleshootingPage), part) {
			t.Errorf("docs/troubleshooting.md does not quote %q", part)
		}
	}
}

// TestInitNamesAnAgentThatRunsAlready writes a second agent beside a workflow
// that a pull request starts, and beside one that only a comment starts.
func TestInitNamesAnAgentThatRunsAlready(t *testing.T) {
	const review = workflowDir + "/claude-code-review.yml"
	const paysTwice = review + " runs an agent on each pull request already, so with " + checkWorkflow + " each pull request pays for 2 runs. To have the cost of the run you had instead, delete " + checkWorkflow + " and run: costroid init github --existing " + review + " > costroid.patch git apply costroid.patch"
	mention := strings.Replace(existingReview, "  pull_request:\n", "  issue_comment:\n", 1)
	if mention == existingReview {
		t.Fatal("the review has no pull_request trigger to replace")
	}
	for name, test := range map[string]struct {
		workflow, agent string
		said            bool
	}{
		"on pull requests":        {existingReview, "claude", true},
		"on comments":             {mention, "claude", false},
		"beside a plan's reading": {existingReview, "none", false},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, review), test.workflow)
			code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, "github", "--agent", test.agent)
			if code != 0 && test.agent != noAgent {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			if said := strings.Contains(strings.Join(strings.Fields(stderr), " "), paysTwice); said != test.said {
				t.Errorf("init says that each pull request pays twice: %t, want %t:\n%s", said, test.said, stderr)
			}
			if !test.said || test.agent == noAgent {
				return
			}
			if err := os.Remove(filepath.Join(root, checkWorkflow)); err != nil {
				t.Fatal(err)
			}
			if code, patch, stderr := runInit(t, root, releaseBuild, costroid.Recipes, "github", "--existing", review); code != 0 || patch == "" {
				t.Errorf("the command init names: exit %d: %s", code, stderr)
			}
		})
	}
	troubleshootingHolds(t, "runs an agent on each pull request already, so with "+checkWorkflow+" each pull request pays for 2 runs.")
}
