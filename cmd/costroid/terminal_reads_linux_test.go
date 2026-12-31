//go:build linux

package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/receipt/receipttest"
)

// readAtTerminal runs one command with both outputs at one terminal, and answers
// what the person sees.
func readAtTerminal(t *testing.T, args ...string) (int, string) {
	t.Helper()
	terminal, shown := openTerminal(t)
	code := dispatch(context.Background(), args, strings.NewReader(""), terminal, terminal)
	return code, shown()
}

// TestAPreviewAtATerminalIsPlainText reads the preview of the demo's rows as
// a person does and as a file holds it: the file is the comment as Markdown,
// machine block and all, and the terminal shows neither.
func TestAPreviewAtATerminalIsPlainText(t *testing.T) {
	outsideCI(t)
	t.Chdir(t.TempDir())
	if code, _, stderr := execute(t, "demo", "--out", "rows.jsonl"); code != 0 {
		t.Fatalf("demo --out: exit %d: %s", code, stderr)
	}
	code, piped, _ := execute(t, "report", "--preview", "--rows", "rows.jsonl")
	if code != 0 || !strings.Contains(piped, "<summary>Machine block") || !strings.Contains(piped, "**") {
		t.Fatalf("exit %d, and a pipe does not get the comment as Markdown:\n%s", code, piped)
	}
	code, shown := readAtTerminal(t, "report", "--preview", "--rows", "rows.jsonl")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, shown)
	}
	for _, markup := range []string{"**", "<details>", "<summary>", "<!--", "Machine block", "```", `"schema"`} {
		if strings.Contains(shown, markup) {
			t.Errorf("the terminal shows %q:\n%s", markup, shown)
		}
	}
	for _, said := range []string{comment.Cents("USD", demoTotal) + " at list", "Prompt cache, claude-opus-5-5", "decides this check."} {
		if !strings.Contains(shown, said) {
			t.Errorf("the terminal does not show %q:\n%s", said, shown)
		}
	}
}

// TestAReceiptAtATerminalSaysWhatTheSessionsCost runs costroid receipt on a
// machine with one recorded session of one request: a terminal shows its cost
// by model and no JSON, and a file gets the comment, whose amount standard
// error alone states.
func TestAReceiptAtATerminalSaysWhatTheSessionsCost(t *testing.T) {
	onAReceiptMachine(t)
	config := machineEnvironment(map[string]string{claudeConfigVariable: os.Getenv(claudeConfigVariable)})
	now := func() time.Time { return receiptDay }
	var body, said bytes.Buffer
	if code := printReceipt(nil, config, now, locateRepository, &body, &said); code != 0 {
		t.Fatalf("exit %d: %s", code, said.String())
	}
	_, after, found := strings.Cut(said.String(), "costroid: these requests cost ")
	amount, _, _ := strings.Cut(after, " at list prices. The comment holds the counts and no amount\n")
	if !found || !strings.HasPrefix(amount, "USD 0.") || strings.Contains(body.String(), "USD") {
		t.Fatalf("standard error states no cost, or the comment does:\n%s\n%s", said.String(), body.String())
	}
	terminal, shown := openTerminal(t)
	if code := printReceipt(nil, config, now, locateRepository, terminal, terminal); code != 0 {
		t.Fatalf("exit %d", code)
	}
	printed := shown()
	if !strings.Contains(printed, "\n"+amount+" at list prices: 1 Claude Code session on branch "+receiptBranch+",\n") || strings.Contains(printed, "{") {
		t.Errorf("the terminal does not open on %s, or shows JSON:\n%s", amount, printed)
	}
	if wide := tooWide(printed); len(wide) > 0 {
		t.Errorf("lines past 80 columns: %q", wide)
	}
}

// TestAReceiptAtATerminalSaysWhatTheLastSessionCost puts a second session
// beside the recorded one, begun a day before it and used until a fortnight after
// it. A person who asks what the last one cost reads it apart from the sum of
// both.
func TestAReceiptAtATerminalSaysWhatTheLastSessionCost(t *testing.T) {
	onAReceiptMachine(t)
	root, config := t.TempDir(), os.Getenv(claudeConfigVariable)
	if got, err := os.Getwd(); err == nil {
		root = got
	}
	read := func() string {
		t.Helper()
		terminal, shown := openTerminal(t)
		if code := printReceipt(nil, os.Getenv, func() time.Time { return receiptDay }, locateRepository, terminal, terminal); code != 0 {
			t.Errorf("exit %d", code)
		}
		return shown()
	}
	cost := func(printed string) string {
		_, after, _ := strings.Cut(printed, "\nUSD ")
		amount, _, _ := strings.Cut(after, " at list prices: ")
		return "USD " + amount
	}
	if alone := read(); strings.Contains(alone, "used last") {
		t.Errorf("one session has no last one to tell apart:\n%s", alone)
	}
	later := func() {
		first := ""
		receipttest.Write(t, receipttest.Subagent, config, root, "22222222-0000-4000-8000-000000000002",
			func(receipttest.Line) (string, string) { return root, receiptBranch },
			func(line receipttest.Line) {
				if at, err := time.Parse(time.RFC3339, fmt.Sprint(line.Fields["timestamp"])); err == nil {
					days := 14
					if request, asked := line.Fields["requestId"].(string); first == "" || first == request {
						days = -1
						if asked {
							first = request
						}
					}
					line.Fields["timestamp"] = at.AddDate(0, 0, days).Format(time.RFC3339Nano)
				}
			})
	}
	later()
	both := read()
	if err := os.RemoveAll(filepath.Join(config, "projects")); err != nil {
		t.Fatal(err)
	}
	later()
	last := cost(read())
	if last == cost(both) || !strings.Contains(both, ": 2 Claude Code sessions on") || !strings.Contains(both, "\nThe session used last cost "+last+".\n") {
		t.Errorf("the terminal does not say that the last session cost %s:\n%s", last, both)
	}
}

// TestAReceiptAtATerminalNeedsNoCommit asks in a new repository, where Claude
// Code wrote a session before the first commit. A person reads its cost. The
// comment names a commit, so a file gets none.
func TestAReceiptAtATerminalNeedsNoCommit(t *testing.T) {
	outsideCI(t)
	root, config := t.TempDir(), t.TempDir()
	runGit(t, root, "init", "--quiet", "--initial-branch", receiptBranch)
	receipttest.Write(t, receipttest.OneRequest, config, root, "11111111-0000-4000-8000-000000000001",
		func(receipttest.Line) (string, string) { return root, receiptBranch }, nil)
	getenv := machineEnvironment(map[string]string{claudeConfigVariable: config})
	find := func() (repository, error) { return repository{root: root, dir: root}, nil }
	now := func() time.Time { return receiptDay }
	terminal, shown := openTerminal(t)
	if code := printReceipt(nil, getenv, now, find, terminal, terminal); code != 0 {
		t.Errorf("exit %d", code)
	}
	if printed := shown(); !strings.Contains(printed, " at list prices: 1 Claude Code session on branch "+receiptBranch+",\n") {
		t.Errorf("the terminal states no cost:\n%s", printed)
	}
	if code, stdout, stderr := runReceipt(t, getenv, find); code != exitFailure || stdout != "" || !strings.HasPrefix(stderr, "costroid: the branch "+receiptBranch+" has no commit yet\n") {
		t.Errorf("into a file: exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}
}

// TestARunAtATerminalShowsTheAgentsAnswer runs a made Claude Code under
// costroid run: a person reads its answer, and --json keeps the stream on
// standard error, as a pipe does on standard output.
func TestARunAtATerminalShowsTheAgentsAnswer(t *testing.T) {
	outsideCI(t)
	directory := t.TempDir()
	t.Chdir(directory)
	t.Setenv(claudeConfigVariable, filepath.Join(directory, "home"))
	agent := filepath.Join(directory, "claude")
	const line = `{"type":"result","subtype":"success","session_id":"s","result":"All 4 tests pass.","modelUsage":{}}`
	writeFile(t, agent, "#!/bin/sh\necho '"+line+"'\n")
	if err := os.Chmod(agent, 0o755); err != nil {
		t.Fatal(err)
	}
	_, shown := readAtTerminal(t, "run", "--budget-usd", "5", "--", agent, "-p", "Run the tests.")
	if !strings.Contains(shown, "\nAll 4 tests pass.\n") || strings.Contains(shown, `"type"`) {
		t.Errorf("the terminal shows the stream, or no answer:\n%s", shown)
	}
	_, piped, _ := execute(t, "run", "--budget-usd", "5", "--", agent, "-p", "Run the tests.")
	if piped != line+"\n" {
		t.Errorf("a pipe gets %q, want the stream", piped)
	}
	_, shown = readAtTerminal(t, "run", "--json", "--budget-usd", "5", "--", agent, "-p", "Run the tests.")
	if !strings.Contains(shown, `"type":"result"`) {
		t.Errorf("--json does not show the stream:\n%s", shown)
	}
}
