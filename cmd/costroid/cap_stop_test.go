package main

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

// TestARunThatEndedAtItsCapSaysSoInItsLog replays the recorded run Claude Code
// ended at its own --max-budget-usd. The job is red with the agent's own exit
// code, so the log says why, and what to change if the run needs more. A run
// that only passed its cap, and ended well, says neither.
func TestARunThatEndedAtItsCapSaysSoInItsLog(t *testing.T) {
	claude := replayClaude(t)
	lines := []string{
		"costroid: claude-code stopped itself at the cap\n",
		"costroid: the agent's work may be unfinished: if a run needs more, raise its cap, which is --budget-usd, or budget-usd in the action\n",
	}
	run := func() string {
		_, _, stderr := execute(t, "run", "--budget-usd", "0.0001", "--out", filepath.Join(t.TempDir(), "rows.jsonl"), "--", claude, "-p", "work")
		return stderr
	}
	ended := run()
	stream, err := filepath.Abs(filepath.Join(fixtures, "budget-stop", "stream.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(replayStream, stream)
	stopped := run()
	for _, line := range lines {
		if !strings.Contains(stopped, line) {
			t.Errorf("the log of a run that ended at its cap has no line %q:\n%s", line, stopped)
		}
		if strings.Contains(ended, line) {
			t.Errorf("the log of a run that ended well says %q:\n%s", line, ended)
		}
	}
}

// TestAForksRefusedReportSaysWhyNothingWasPosted: a fork's token only reads,
// so both posts are refused on every fork's pull request, and the log says
// that this is how it goes and which page posts the check. A refusal on a
// branch of the repository itself is a missing permission, and gets no such
// line.
func TestAForksRefusedReportSaysWhyNothingWasPosted(t *testing.T) {
	const line = "costroid: a fork's pull request gets a read-only token, so nothing was posted: " + forkCheckPage + " says how its check is posted\n"
	for name, head := range map[string]string{"a fork": `"repo":{"id":2}`, "a branch here": `"repo":{"id":1}`} {
		event := `{"pull_request":{"number":7,"head":{"sha":"` + headCommit + `",` + head + `},"base":{"sha":"` + baseCommit + `","ref":"main","repo":{"id":1}}}}`
		stub := reportEnvironment(t, event)
		stub.Fail["POST /"] = http.StatusForbidden
		code, _, stderr := execute(t, "report", "--rows", realRows)
		if code != 0 || strings.Contains(stderr, line) != (name == "a fork") || !strings.Contains(stderr, "costroid: check not posted: ") {
			t.Errorf("%s: exit %d:\n%s", name, code, stderr)
		}
		stub = reportEnvironment(t, event)
		if _, _, stderr := execute(t, "report", "--rows", realRows); len(stub.Checks) != 1 || strings.Contains(stderr, forkCheckPage) {
			t.Errorf("%s, with a token that writes: %d checks:\n%s", name, len(stub.Checks), stderr)
		}
	}
}
