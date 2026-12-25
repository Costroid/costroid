package run

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
)

// TestAPersonReadsTheAnswerAndNotTheStream gives each agent's stream to the
// writer a terminal gets. The lines are cut to what the reader looks at.
func TestAPersonReadsTheAnswerAndNotTheStream(t *testing.T) {
	const noAnswer = "costroid: warning: the agent gave no answer. Send standard output to a file to read what it wrote\n"
	for name, c := range map[string]struct {
		agent, stream, want, warned string
	}{
		"Claude Code ends on its result": {agent: "claude-code", want: "Two tests failed.\n\nBoth are fixed.\n", stream: `{"type":"system","subtype":"init"}
{"type":"assistant","message":{"content":[{"type":"text","text":"Let me look."}]}}
{"type":"result","subtype":"success","result":"Two tests failed.\n\nBoth are fixed.\n"}`},
		"Claude Code with no sign-in": {agent: "claude-code", want: "Not logged in · Please run /login\n", stream: `{"type":"result","subtype":"success","is_error":true,"result":"Not logged in · Please run /login"}`},
		"Claude Code at its cap":      {agent: "claude-code", want: "Reached maximum budget ($5)\n", stream: `{"type":"result","subtype":"error_max_budget_usd","is_error":true,"errors":["Reached maximum budget ($5)"]}`},
		"Claude Code says nothing":    {agent: "claude-code", warned: noAnswer, stream: `{"type":"result","subtype":"error_during_execution","is_error":true}`},
		"a field of another kind":     {agent: "claude-code", want: "Done.\n", stream: `{"type":"result","data":"x","result":"Done."}`},
		"a line that is no JSON":      {agent: "claude-code", want: "npm notice\nDone.\n", stream: "npm notice\n" + `{"type":"result","result":"Done."}`},
		"Codex ends on its last message": {agent: "codex", want: "Fixed.\n", stream: `{"type":"item.completed","item":{"type":"agent_message","text":"Looking."}}
{"type":"item.completed","item":{"type":"command_execution","text":"ls"}}
{"type":"item.completed","item":{"type":"agent_message","text":"Fixed."}}
{"type":"turn.completed","usage":{}}`},
		"Codex says why a turn failed": {agent: "codex", want: "no quota\n", stream: `{"type":"turn.failed","error":{"message":"no quota"}}`},
		"OpenCode says each text": {agent: "opencode", want: "One.\nTwo.\n", stream: `{"type":"text","part":{"type":"text","text":"One."}}
{"type":"tool_use","part":{"type":"tool"}}
{"type":"text","part":{"type":"text","text":"Two."}}`},
		"OpenCode says its error": {agent: "opencode", want: "bad key\n", stream: `{"type":"error","error":{"name":"APIError","data":{"message":"bad key","statusCode":401}}}`},
		"Copilot says its own messages": {agent: "copilot", want: "Mine.\n", stream: `{"type":"assistant.message","agentId":"a","data":{"content":"A helper's."}}
{"type":"assistant.message","data":{"content":""}}
{"type":"assistant.message","data":{"content":"Mine."}}`},
		"a control sequence is dropped": {agent: "claude-code", want: "[2Jred\ttab\n", stream: `{"type":"result","result":"\u001b[2Jred\ttab\u0007"}`},
	} {
		t.Run(name, func(t *testing.T) {
			var shown, warned bytes.Buffer
			answer := answersOnly(c.agent, []string{"agent", "-p", "do it"}, &shown)
			for _, line := range strings.SplitAfter(c.stream, "\n") {
				if n, err := answer.Write([]byte(line)); err != nil || n != len(line) {
					t.Fatalf("a write took %d of %d bytes: %v", n, len(line), err)
				}
			}
			if err := answer.end(&warned); err != nil {
				t.Fatal(err)
			}
			if shown.String() != c.want || warned.String() != c.warned {
				t.Errorf("shown %q, want %q\nwarned %q, want %q", shown.String(), c.want, warned.String(), c.warned)
			}
		})
	}
}

func TestEveryAgentCostroidReadsHasAnAnswer(t *testing.T) {
	for _, agent := range Agents {
		// An SDK program prints what it likes, and that is shown as it is.
		if known := answersOnly(agent, nil, nil) != nil; known == strings.HasSuffix(agent, "-sdk") {
			t.Errorf("%s: an answer is read: %t", agent, known)
		}
	}
}

// TestTheStreamStaysWhereItWasAskedFor runs a made Claude Code with and
// without a person at a terminal, and with the format in the command.
func TestTheStreamStaysWhereItWasAskedFor(t *testing.T) {
	outsideCIForRun(t)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	const stream = `{"type":"result","subtype":"success","is_error":false,"session_id":"s","result":"Done.","modelUsage":{}}` + "\n"
	agent := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(agent, []byte("#!/bin/sh\ncat <<'EOF'\n"+stream+"EOF\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	budget, err := decimal.Parse("5")
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		only bool
		argv []string
		want string
	}{
		"a pipe":                      {argv: []string{agent, "-p", "x"}, want: stream},
		"a terminal":                  {only: true, argv: []string{agent, "-p", "x"}, want: "Done.\n"},
		"a terminal, the format told": {only: true, argv: []string{agent, "-p", "x", "--output-format=stream-json"}, want: stream},
	} {
		t.Run(name, func(t *testing.T) {
			var stdout, stderr, rows bytes.Buffer
			_, err := Run(t.Context(), Options{Argv: c.argv, Budget: budget, AnswerOnly: c.only, Rows: &rows, Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr, Catalog: pinned(t), Now: testClock})
			if err != nil || stdout.String() != c.want {
				t.Errorf("stdout %q, want %q, error %v\n%s", stdout.String(), c.want, err, stderr.String())
			}
		})
	}
}
