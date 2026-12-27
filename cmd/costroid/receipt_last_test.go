package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/docstest"
	"github.com/Costroid/costroid/internal/receipt/receipttest"
)

const (
	lastClaude = "11111111-0000-4000-8000-000000000001"
	olderOne   = "22222222-0000-4000-8000-000000000002"
	lastCodex  = "00000000-0000-4000-8000-000000000001"
	// codexSession is a recorded Codex session of two requests, which began
	// 2026-11-07 13:28 UTC.
	codexSession = "../../internal/adapter/codex/testdata/0.164.0-alpha.11.1/action/rollout.jsonl"
)

// lastMachine is a developer's machine with the directories of both agents
// and a directory in no repository.
type lastMachine struct {
	t                 *testing.T
	dir, config, home string
	find              locate
	now               time.Time
	// inside is the session costroid runs in, as Claude Code names it.
	inside string
	// rollout is the recorded Codex session.
	rollout string
}

func newLastMachine(t *testing.T) *lastMachine {
	t.Helper()
	recorded, err := os.ReadFile(codexSession)
	if err != nil {
		t.Fatal(err)
	}
	m := &lastMachine{t: t, rollout: string(recorded), dir: t.TempDir(), config: t.TempDir(), home: t.TempDir(), now: receiptDay,
		find: func() (repository, error) { return repository{}, errNoRepository }}
	t.Chdir(m.dir)
	return m
}

// claude writes a copy of a recorded Claude Code session made in dir, on a
// branch that is not the one checked out, last written at written.
func (m *lastMachine) claude(recorded, id, dir string, written time.Time, edit func(receipttest.Line)) {
	m.t.Helper()
	receipttest.Write(m.t, recorded, m.config, dir, id, func(receipttest.Line) (string, string) { return dir, "another-branch" }, edit)
	files, err := filepath.Glob(filepath.Join(m.config, "projects", "*", id+".jsonl"))
	if err != nil || len(files) != 1 {
		m.t.Fatalf("%v, %v", files, err)
	}
	m.touch(files[0], written)
}

// codex writes the recorded Codex session as one started in dir.
func (m *lastMachine) codex(dir string, written time.Time) {
	m.t.Helper()
	day := filepath.Join(m.home, ".codex", "sessions", "2026", "11", "07")
	if err := os.MkdirAll(day, 0o755); err != nil {
		m.t.Fatal(err)
	}
	path := filepath.Join(day, "rollout-2026-11-07T13-28-51-"+lastCodex+".jsonl")
	writeFile(m.t, path, strings.ReplaceAll(m.rollout, `"cwd":"/work"`, fmt.Sprintf(`"cwd":%q`, dir)))
	m.touch(path, written)
}

func (m *lastMachine) touch(path string, at time.Time) {
	m.t.Helper()
	if err := os.Chtimes(path, at, at); err != nil {
		m.t.Fatal(err)
	}
}

func (m *lastMachine) last() (int, string, string) {
	m.t.Helper()
	getenv := machineEnvironment(map[string]string{claudeConfigVariable: m.config, "HOME": m.home, claudeSessionVariable: m.inside})
	var stdout, stderr bytes.Buffer
	code := printReceipt([]string{"--last"}, getenv, func() time.Time { return m.now }, m.find, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func at(day, hour, minute int) time.Time {
	return time.Date(2026, 11, day, hour, minute, 0, 0, time.UTC)
}

func mustHold(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%q is not in:\n%s", want, text)
		}
	}
}

func TestLastWithNoSessionSaysWhereItLooked(t *testing.T) {
	m := newLastMachine(t)
	m.claude(receipttest.OneRequest, lastClaude, t.TempDir(), at(7, 11, 37), nil)
	code, stdout, stderr := m.last()
	if code != exitFailure || stdout != "" {
		t.Errorf("exit %d, stdout %q", code, stdout)
	}
	if !strings.HasPrefix(stderr, "costroid: no session of Claude Code or Codex in this directory\n") {
		t.Errorf("stderr:\n%s", stderr)
	}
}

// TestLastTellsTwoAgentsOfOneDayApart holds a session of each agent, a day's
// work in one directory, and reads the one used last whichever agent ran
// it. docs/receipt.md quotes the first of the two answers.
func TestLastTellsTwoAgentsOfOneDayApart(t *testing.T) {
	page := docstest.At(t, repositoryRoot, docstest.Place{Page: "docs/receipt.md", Heading: "The cost of your last session", Language: "text"})
	m := newLastMachine(t)
	m.claude(receipttest.OneRequest, lastClaude, m.dir, at(7, 11, 37), nil)
	m.codex(filepath.Join(m.dir, "service"), at(7, 13, 29))
	code, stdout, stderr := m.last()
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	mustHold(t, stdout, strings.Join(page, ""), "\nUSD 0.029324 at list prices: the last Codex session in this directory.\n",
		"gpt-6.1-sol  2 ", "A ChatGPT plan bills its own price")
	if strings.Contains(stdout, lastClaude) {
		t.Errorf("the other session is named:\n%s", stdout)
	}

	m.claude(receipttest.OneRequest, lastClaude, m.dir, at(7, 18, 0), func(line receipttest.Line) {
		if stamp, ok := line.Fields["timestamp"].(string); ok {
			line.Fields["timestamp"] = strings.Replace(stamp, "T11:", "T17:", 1)
		}
	})
	_, stdout, _ = m.last()
	mustHold(t, stdout, " at list prices: the last Claude Code session in this directory.\n", "\nSession "+lastClaude+" began 2026-11-07 17:36 UTC and was\nlast used 2026-11-07 17:36 UTC.\n", "A Claude subscription bills")
}

// TestLastPricesAnOlderSessionTakenUpAgain takes a session of six days before
// up again after a newer one ended: it is the one used last.
func TestLastPricesAnOlderSessionTakenUpAgain(t *testing.T) {
	m := newLastMachine(t)
	m.codex(m.dir, at(7, 13, 29))
	taken := false
	m.claude(receipttest.Subagent, olderOne, m.dir, at(8, 9, 0), func(line receipttest.Line) {
		if line.File == "session.jsonl" && line.Index > 0 && line.Fields["type"] == "assistant" {
			line.Fields["timestamp"], taken = "2026-11-08T09:00:00.000Z", true
		}
	})
	if !taken {
		t.Fatal("no request of the older session was moved")
	}
	code, stdout, stderr := m.last()
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	mustHold(t, stdout, "\nSession "+olderOne+" began 2026-11-01 11:15 UTC and was\nlast used 2026-11-08 09:00 UTC.\n")
	if strings.Contains(stdout, lastCodex) {
		t.Errorf("the other session is named:\n%s", stdout)
	}
}

func TestLastWarnsOfAModelTheCatalogDoesNotKnow(t *testing.T) {
	m := newLastMachine(t)
	m.claude(receipttest.OneRequest, lastClaude, m.dir, at(7, 11, 37), func(line receipttest.Line) {
		if message, ok := line.Fields["message"].(map[string]any); ok && message["model"] != nil {
			message["model"] = "house-model-9"
		}
	})
	code, stdout, stderr := m.last()
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	mustHold(t, stdout, "\nhouse-model-9  1         USD 0.")
	mustHold(t, stderr, " holds no price for house-model-9 in a tier and token class it used, so the sheet's highest price priced it")
}

// TestLastSaysASessionIsRunning asks from inside the session, just after its
// last line, a few minutes later and long after.
func TestLastSaysASessionIsRunning(t *testing.T) {
	m := newLastMachine(t)
	written := at(7, 11, 37)
	m.claude(receipttest.OneRequest, lastClaude, m.dir, written, nil)
	for _, asked := range []struct {
		after   time.Duration
		session string
		want    string
	}{
		{time.Hour, lastClaude, "UTC.\nIt is still running, so this is what it cost so far.\n"},
		{20 * time.Second, olderOne, "UTC.\nIt was written to less than a minute ago. If it is still running, this is what\nit cost so far.\n"},
		{3 * time.Minute, "", "UTC.\nIt was written to 3 minutes ago. If it is still running, this is what it cost so\nfar.\n"},
		{time.Hour, olderOne, "UTC.\n\nModel "},
	} {
		m.now, m.inside = written.Add(asked.after), asked.session
		if _, stdout, _ := m.last(); !strings.Contains(stdout, asked.want) {
			t.Errorf("%s after its last line, want %q in:\n%s", asked.after, asked.want, stdout)
		}
	}
}

// TestLastWarnsOfANewerSessionItCannotRead leaves a session with a broken
// line out, and says so.
func TestLastWarnsOfANewerSessionItCannotRead(t *testing.T) {
	m := newLastMachine(t)
	m.claude(receipttest.OneRequest, lastClaude, m.dir, at(7, 11, 37), nil)
	m.claude(receipttest.OneRequest, olderOne, m.dir, at(9, 11, 37), func(line receipttest.Line) {
		if line.Fields["requestId"] != nil {
			line.Fields["requestId"] = 7
		}
	})
	code, stdout, stderr := m.last()
	if code != 0 || stderr != "costroid: warning: left out 1 session that may be newer, whose files hold a line this release cannot read\n" {
		t.Errorf("exit %d, stderr:\n%s", code, stderr)
	}
	mustHold(t, stdout, "\nSession "+lastClaude+" began ")
}

// TestLastReadsTheWholeRepository asks in a repository with a detached head:
// a session of another of its worktrees counts, on a branch of its own.
func TestLastReadsTheWholeRepository(t *testing.T) {
	m := newLastMachine(t)
	root := gitRepository(t)
	tree := filepath.Join(t.TempDir(), "tree")
	runGit(t, root, "worktree", "add", "--quiet", "--detach", tree)
	runGit(t, root, "checkout", "--quiet", "--detach")
	m.find = func() (repository, error) { return repository{root: root, dir: root}, nil }
	m.claude(receipttest.OneRequest, lastClaude, tree, at(7, 11, 37), nil)
	code, stdout, stderr := m.last()
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	mustHold(t, stdout, " at list prices: the last Claude Code session in this repository.\n", "\nSession "+lastClaude+" began ")
}

func TestLastIsRefusedInACIJob(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := printReceipt([]string{"--last"}, machineEnvironment(map[string]string{"CI": "true"}), time.Now, locateRepository, &stdout, &stderr)
	if code != exitFailure || stdout.Len() > 0 || !strings.HasPrefix(stderr.String(), "costroid: receipt refused: this is a CI job\n") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, &stdout, &stderr)
	}
}

// TestLastLeavesOutASessionWithALineItCannotRead breaks one line in the middle
// of the newest session's file, and then of its subagent's: a request can be
// lost with it, so the session is named left out and never priced short.
func TestLastLeavesOutASessionWithALineItCannotRead(t *testing.T) {
	for _, broken := range []string{olderOne + ".jsonl", filepath.Join(olderOne, "subagents", "*.jsonl")} {
		t.Run(broken, func(t *testing.T) {
			m := newLastMachine(t)
			m.codex(m.dir, at(7, 13, 29))
			m.claude(receipttest.Subagent, olderOne, m.dir, at(9, 9, 0), nil)
			files, err := filepath.Glob(filepath.Join(m.config, "projects", "*", broken))
			if err != nil || len(files) != 1 {
				t.Fatalf("%v, %v", files, err)
			}
			data, err := os.ReadFile(files[0])
			if err != nil {
				t.Fatal(err)
			}
			first, rest, _ := strings.Cut(string(data), "\n")
			writeFile(t, files[0], first+"\n"+`{"type":"assistant","requestId":"req_lo`+"\n"+rest)
			m.touch(files[0], at(9, 9, 0))
			code, stdout, stderr := m.last()
			if code != 0 || !strings.HasPrefix(stderr, "costroid: warning: left out 1 session that may be newer, ") {
				t.Errorf("exit %d, stderr:\n%s", code, stderr)
			}
			mustHold(t, stdout, "\nSession "+lastCodex+" began ")
		})
	}
}

// TestLastFollowsASessionBegunAboveTheDirectory begins a session of each agent
// in the directory above and moves it here. A session that stayed above is
// never read as one of this directory's, broken or not.
func TestLastFollowsASessionBegunAboveTheDirectory(t *testing.T) {
	m := newLastMachine(t)
	here := filepath.Join(m.dir, "service")
	if err := os.Mkdir(here, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(here)
	stayed := func(line receipttest.Line) { line.Fields["requestId"] = 7 }
	m.claude(receipttest.OneRequest, olderOne, m.dir, at(9, 9, 0), stayed)
	if code, _, stderr := m.last(); code != exitFailure || strings.Contains(stderr, "left out") {
		t.Errorf("a session that stayed above: exit %d, %s", code, stderr)
	}
	receipttest.Write(t, receipttest.OneRequest, m.config, m.dir, lastClaude, func(line receipttest.Line) (string, string) { return here, "main" }, nil)
	code, stdout, stderr := m.last()
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	mustHold(t, stdout, "the last Claude Code session in this directory.", "\nSession "+lastClaude+" began ")

	turn := `"turn_id":"turn-1","cwd":`
	if !strings.Contains(m.rollout, turn+`"/work"`) {
		t.Fatal("the recorded session's turn does not name its directory")
	}
	m.rollout = strings.Replace(m.rollout, turn+`"/work"`, turn+fmt.Sprintf("%q", here), 1)
	m.codex(m.dir, at(9, 10, 0))
	code, stdout, stderr = m.last()
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	mustHold(t, stdout, "the last Codex session in this directory.", "\nSession "+lastCodex+" began ")
}

// TestLastPassesOverASessionNoModelAnswered: Claude Code writes an API error as
// a message of its own under a model named <synthetic>. It is no request.
func TestLastPassesOverASessionNoModelAnswered(t *testing.T) {
	m := newLastMachine(t)
	m.claude(receipttest.OneRequest, lastClaude, m.dir, at(7, 11, 37), nil)
	m.claude(receipttest.OneRequest, olderOne, m.dir, at(9, 9, 0), func(line receipttest.Line) {
		line.Fields["timestamp"] = "2026-11-09T09:00:00.000Z"
		if message, ok := line.Fields["message"].(map[string]any); ok && message["model"] != nil {
			message["model"], message["usage"] = "<synthetic>", map[string]any{"input_tokens": 0, "output_tokens": 0}
		}
	})
	code, stdout, stderr := m.last()
	if code != 0 || stderr != "" {
		t.Errorf("exit %d, stderr:\n%s", code, stderr)
	}
	mustHold(t, stdout, "\nSession "+lastClaude+" began ")
}

// TestLastPrintsNoEscapeOfASessionFile: a session's id and a model's name are
// text of a file, and cannot steer the terminal.
func TestLastPrintsNoEscapeOfASessionFile(t *testing.T) {
	m := newLastMachine(t)
	m.rollout = strings.NewReplacer(lastCodex, `\u001b[2J`+lastCodex, "gpt-6.1-sol", `gpt-6.1-sol\u001b[31m`).Replace(m.rollout)
	m.codex(m.dir, at(7, 13, 29))
	code, stdout, stderr := m.last()
	if code != 0 || strings.Contains(stdout+stderr, "\x1b") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}
