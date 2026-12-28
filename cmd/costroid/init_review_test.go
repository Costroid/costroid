package main

import (
	"bytes"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	costroid "github.com/Costroid/costroid"
	"github.com/Costroid/costroid/internal/cli"
)

// reviewers are the agents whose review Costroid can post on GitHub.
var reviewers = []string{"claude", "codex", "claude-code-action", "codex-action"}

// typing is a machine with a person at its terminal who types text there.
func typing(t *testing.T, text string) prSettings {
	t.Helper()
	settings := testPR
	settings.terminal = filepath.Join(t.TempDir(), "tty")
	writeFile(t, settings.terminal, text)
	return settings
}

// timesAsked counts how often the question stands in output, whose lines are
// wrapped.
func timesAsked(output string) int {
	return strings.Count(unwrapped(output), reviewQuestion+" [y/N]")
}

func unwrapped(output string) string { return strings.Join(strings.Fields(output), " ") }

// TestInitAsksWhetherToPostTheReview types each answer for each agent, and
// holds every file init writes to those of the flag that says the same.
func TestInitAsksWhetherToPostTheReview(t *testing.T) {
	const pasted = "a-key-pasted-too-early"
	for _, agent := range reviewers {
		files := map[string]map[string]string{}
		for _, flag := range []string{"--post-review", "--post-review=false", ""} {
			root := t.TempDir()
			args := []string{"github", "--agent", agent}
			if flag != "" {
				args = append(args, flag)
			}
			// No terminal opens here, so no question is put.
			if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, args...); code != 0 || timesAsked(stderr) != 0 {
				t.Fatalf("%s %s: exit %d: %s", agent, flag, code, stderr)
			}
			files[flag] = relativeTree(t, root)
		}
		if !maps.Equal(files[""], files["--post-review=false"]) || maps.Equal(files[""], files["--post-review"]) {
			t.Fatalf("%s: the workflow with no flag is not the one with the review off", agent)
		}
		for answer, flag := range map[string]string{
			"y\n": "--post-review", "yes\n": "--post-review", " YES \r\n": "--post-review",
			"\n": "", "n\n": "", "no\n": "", "yep\n": "", "yes please\n": "", pasted + "\n": "",
		} {
			root := t.TempDir()
			code, output := runPR(t, root, typing(t, answer), "github", "--agent", agent)
			if code != 0 || timesAsked(output) != 1 {
				t.Errorf("%s: %q: exit %d, and init asked %d times:\n%s", agent, answer, code, timesAsked(output), output)
			}
			if !maps.Equal(relativeTree(t, root), files[flag]) {
				t.Errorf("%s: %q did not write what init %s writes", agent, answer, flag)
			}
			if strings.Contains(unwrapped(output), reviewLeftOff) != (flag == "") {
				t.Errorf("%s: %q: what init says of the review:\n%s", agent, answer, output)
			}
			if strings.Contains(output, pasted) {
				t.Errorf("%s: init printed what was typed:\n%s", agent, output)
			}
		}
	}
}

// TestInitPutsTheReviewToAPersonAlone holds each run that states the answer,
// has nobody to give one, or writes no agent's workflow for GitHub.
func TestInitPutsTheReviewToAPersonAlone(t *testing.T) {
	const yes = "y\n"
	claude := []string{"github", "--agent", "claude"}
	person := func(*prSettings) {}
	for name, test := range map[string]struct {
		change func(*prSettings)
		args   []string
		posts  bool
		// said is whether init says that the review is left off and how to
		// post it, where nobody was asked and no flag said so.
		said bool
	}{
		"--post-review":                   {person, append(claude[:3:3], "--post-review"), true, false},
		"--post-review=false":             {person, append(claude[:3:3], "--post-review=false"), false, false},
		"the flag before the host":        {person, []string{"--post-review=false", "--agent", "claude", "github"}, false, false},
		"standard input is no terminal":   {func(s *prSettings) { s.attended = func() bool { return false } }, claude, false, true},
		"the question would go to a file": {func(s *prSettings) { s.watched = func(io.Writer) bool { return false } }, claude, false, true},
		"no terminal opens":               {func(s *prSettings) { s.terminal = testPR.terminal }, claude, false, true},
		"no agent":                        {person, []string{"github", "--agent", "none"}, false, false},
		"a program on an SDK":             {person, []string{"github", "--agent", "codex-sdk"}, false, false},
		"GitLab":                          {person, []string{"gitlab", "--agent", "claude"}, false, false},
		"Azure DevOps":                    {person, []string{"azure", "--agent", "none"}, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			settings := typing(t, yes)
			test.change(&settings)
			root := t.TempDir()
			code, output := runPR(t, root, settings, test.args...)
			if code != 0 || strings.Contains(output, "[y/N]") {
				t.Fatalf("exit %d, or init asked:\n%s", code, output)
			}
			posts := false
			for _, content := range tree(t, root) {
				posts = posts || strings.Contains(content, postReviewInput)
			}
			if posts != test.posts {
				t.Errorf("the workflow posts the review: %t, want %t", posts, test.posts)
			}
			if strings.Contains(unwrapped(output), reviewLeftOff) != test.said {
				t.Errorf("what init says of the review:\n%s", output)
			}
			if strings.Contains(unwrapped(output), gitlabReview) != (name == "GitLab") {
				t.Errorf("what init says of the review on GitLab:\n%s", output)
			}
		})
	}
	t.Run("--existing", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, ".github", "workflows", "review.yml"), existingReview)
		if code, output := runPR(t, root, typing(t, yes), "github"); code != 0 || strings.Contains(output, "[y/N]") || strings.Contains(output, postReviewInput) {
			t.Errorf("exit %d:\n%s", code, output)
		}
	})
}

// TestInitWritesNothingWithoutAnAnswer leaves the question: the terminal
// closes, before a letter or after a y that no Enter follows, or Ctrl-C or a
// signal ends the command, also where a y is typed in the same instant.
func TestInitWritesNothingWithoutAnAnswer(t *testing.T) {
	ended := make(chan struct{})
	close(ended)
	silent := filepath.Join(t.TempDir(), "silent")
	if err := syscall.Mkfifo(silent, 0o600); err != nil {
		t.Fatal(err)
	}
	// Held open and never written to, as a terminal with nobody typing is.
	held, err := os.OpenFile(silent, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	for name, settings := range map[string]prSettings{
		"closed":                    typing(t, ""),
		"closed after y":            typing(t, "y"),
		"ended":                     {terminal: silent, ended: ended},
		"ended as the y is entered": {terminal: typing(t, "y\n").terminal, ended: ended},
	} {
		t.Run(name, func(t *testing.T) {
			settings.attended, settings.watched, settings.getenv = testPR.attended, testPR.watched, testPR.getenv
			for _, workflow := range []string{"", "name: ours\n"} {
				root := t.TempDir()
				args := []string{"github", "--agent", "claude", "--platform-url", "https://app.costroid.com", "--skills"}
				if workflow != "" {
					writeFile(t, filepath.Join(root, checkWorkflow), workflow)
					args = append(args, "--force")
				}
				before := relativeTree(t, root)
				code, output := runPR(t, root, settings, args...)
				if code != exitFailure || timesAsked(output) != 1 || !strings.HasSuffix(output, "\n"+unansweredLines) {
					t.Errorf("exit %d:\n%s", code, output)
				}
				if !maps.Equal(relativeTree(t, root), before) {
					t.Errorf("init wrote with no answer:\n%s", output)
				}
			}
		})
	}
	troubleshootingLists(t, strings.Split(strings.TrimSuffix(unansweredLines, "\n"), "\n")...)
}

const unansweredLines = `costroid: the question about the agent's review got no answer, so init wrote nothing
Run the same command again and answer it, or pass --post-review or --post-review=false.
`

// TestInitAsksNothingOfAWorkflowThatIsThere holds a workflow init may not
// replace. Only --force writes it again, so only --force asks.
func TestInitAsksNothingOfAWorkflowThatIsThere(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, checkWorkflow)
	writeFile(t, file, "name: ours\n")
	code, output := runPR(t, root, typing(t, "y\n"), "github", "--agent", "claude")
	if code == 0 || strings.Contains(output, "[y/N]") || readFile(t, file) != "name: ours\n" {
		t.Errorf("exit %d:\n%s", code, output)
	}
	code, output = runPR(t, root, typing(t, "y\n"), "github", "--agent", "claude", "--force")
	if code != 0 || timesAsked(output) != 1 || strings.Count(readFile(t, file), postReviewInput) != 2 {
		t.Errorf("with --force: exit %d:\n%s", code, output)
	}
}

// TestInitPRKeepsTheAnswer goes on from a plain init, whose question was
// answered: --pr asks nothing and pushes the workflow as it is.
func TestInitPRKeepsTheAnswer(t *testing.T) {
	for answer, posts := range map[string]int{"y\n": 2, "\n": 0} {
		root := againRepository(t)
		if err := os.Remove(filepath.Join(root, checkWorkflow)); err != nil {
			t.Fatal(err)
		}
		if code, output := runPR(t, root, typing(t, answer), "github", "--agent", "claude"); code != 0 {
			t.Fatalf("%q: exit %d:\n%s", answer, code, output)
		}
		other := map[string]string{"y\n": "n\n", "\n": "y\n"}[answer]
		code, output := runPR(t, root, typing(t, other), "github", "--agent", "claude", "--pr", "--key-env", "TEST_AGENT_KEY")
		if code != 0 || strings.Contains(output, "[y/N]") || strings.Contains(output, reviewKeptOn) != (posts > 0) {
			t.Fatalf("%q: exit %d:\n%s", answer, code, output)
		}
		if pushed := runGit(t, root, "show", "origin/try-costroid:"+checkWorkflow); strings.Count(pushed, postReviewInput) != posts {
			t.Errorf("%q: the pushed workflow holds the input %d times, want %d", answer, strings.Count(pushed, postReviewInput), posts)
		}
	}
}

// TestInitPRAsksBeforeItsFirstCommand answers yes to --pr itself.
func TestInitPRAsksBeforeItsFirstCommand(t *testing.T) {
	root := againRepository(t)
	if err := os.Remove(filepath.Join(root, checkWorkflow)); err != nil {
		t.Fatal(err)
	}
	code, output := runPR(t, root, typing(t, "yes\n"), "github", "--agent", "claude", "--pr", "--key-env", "TEST_AGENT_KEY")
	if code != 0 || timesAsked(output) != 1 || strings.Index(output, "[y/N]") > strings.Index(output, "\n$ ") {
		t.Fatalf("exit %d:\n%s", code, output)
	}
	if pushed := runGit(t, root, "show", "origin/try-costroid:"+checkWorkflow); strings.Count(pushed, postReviewInput) != 2 {
		t.Errorf("the pushed workflow does not post the review:\n%s", pushed)
	}
}

// TestTheReviewQuestionSaysWhoReadsIt holds the two facts a yes agrees to, in
// the question and on the pages that name it. --quiet does not drop it.
func TestTheReviewQuestionSaysWhoReadsIt(t *testing.T) {
	for name, text := range map[string]string{
		"the question":    reviewQuestion,
		"docs/install.md": readFile(t, "../../docs/install.md"),
		"docs/review.md":  readFile(t, "../../docs/review.md"),
	} {
		for _, fact := range []string{"On a public repository", "can quote any file the agent read"} {
			if !strings.Contains(text, fact) {
				t.Errorf("%s does not say %q", name, fact)
			}
		}
	}
	root := t.TempDir()
	repo := repository{root: root, dir: root}
	var output bytes.Buffer
	stderr := cli.NewMessages(&output)
	code := initRepository(func() (repository, error) { return repo, nil }, releaseBuild, costroid.Recipes, typing(t, "y\n"), []string{"github", "--agent", "claude", "--quiet"}, stderr, stderr)
	if code != 0 || timesAsked(output.String()) != 1 {
		t.Errorf("--quiet dropped the question: exit %d:\n%s", code, output.String())
	}
}

// relativeTree is tree with each file's path from root.
func relativeTree(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	for name, content := range tree(t, root) {
		relative, err := filepath.Rel(root, name)
		if err != nil {
			t.Fatal(err)
		}
		files[relative] = content
	}
	return files
}
