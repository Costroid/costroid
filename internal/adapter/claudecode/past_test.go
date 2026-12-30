package claudecode

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var pastWritten = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// pastLine is a response of 1,000 tokens. maker is the session a forked
// session's copy names, empty for its own.
func pastLine(request, branch, maker string) string {
	if maker != "" {
		maker = fmt.Sprintf(`"requestSessionId":%q,`, maker)
	}
	return fmt.Sprintf(`{"type":"assistant","requestId":%q,%s"sessionId":"any","timestamp":"2026-12-01T10:00:00Z","cwd":"/work","gitBranch":%q,"version":"2.1.358","message":{"id":"m","model":"claude-opus-5-6","usage":{"input_tokens":1000,"output_tokens":1}}}`+"\n", request, maker, branch)
}

// pastFiles writes session files under a new configuration directory, each
// last written an hour after the one before it.
func pastFiles(t *testing.T, files ...[2]string) string {
	t.Helper()
	config := t.TempDir()
	for index, file := range files {
		path := filepath.Join(config, "projects", "-work", filepath.FromSlash(file[0]))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(file[1]), 0o644); err != nil {
			t.Fatal(err)
		}
		at := pastWritten.Add(time.Duration(index) * time.Hour)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	return config
}

// pastFacts is what ReadPast finds, one word a request: session/branch/id, in
// their order, then the files it could not read.
func pastFacts(t *testing.T, config string, since time.Time) string {
	t.Helper()
	past, err := ReadPast(config, since)
	if err != nil {
		t.Fatal(err)
	}
	var words []string
	for _, request := range past.Requests {
		if request.Dir != "/work" || request.Tokens.InputUncached != 1000 {
			t.Errorf("%+v", request)
		}
		words = append(words, request.Session+"/"+request.Branch+"/"+request.ID)
	}
	for _, path := range past.Unread {
		words = append(words, "unread:"+filepath.Base(path))
	}
	return strings.Join(words, " ")
}

func TestReadPastCountsARequestTwoSessionsHoldOnce(t *testing.T) {
	first := pastLine("r1", "main", "")
	fork := pastLine("r1", "fork", "a") + pastLine("r2", "fork", "")
	for name, c := range map[string]struct {
		files []([2]string)
		want  string
	}{
		"the fork left first":      {[][2]string{{"b.jsonl", fork}, {"a.jsonl", first}}, "a/main/r1 b/fork/r2"},
		"the fork left last":       {[][2]string{{"a.jsonl", first}, {"b.jsonl", fork}}, "a/main/r1 b/fork/r2"},
		"the first session gone":   {[][2]string{{"b.jsonl", fork}}, "b/fork/r1 b/fork/r2"},
		"a copy that says nothing": {[][2]string{{"a.jsonl", first}, {"b.jsonl", strings.ReplaceAll(fork, `"requestSessionId":"a",`, "")}}, "a/main/r1 b/fork/r2"},
	} {
		if got := pastFacts(t, pastFiles(t, c.files...), time.Time{}); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

// TestReadPastLeavesASessionOutWhole: a line nobody can read, in the session's
// own file or a subagent's, can hold a cost.
func TestReadPastLeavesASessionOutWhole(t *testing.T) {
	good := [2]string{"a.jsonl", pastLine("r1", "main", "")}
	subagent := [2]string{"a/subagents/agent-1.jsonl", pastLine("r2", "main", "")}
	other := [2]string{"b.jsonl", pastLine("r3", "main", "")}
	if got, want := pastFacts(t, pastFiles(t, good, subagent, other), time.Time{}), "a/main/r1 a/main/r2 b/main/r3"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
	broken := subagent
	broken[1] += "{\"type\":\n"
	if got, want := pastFacts(t, pastFiles(t, good, broken, other), time.Time{}), "b/main/r3 unread:agent-1.jsonl"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
	// A line Claude Code is still writing is no broken one.
	unfinished := good
	unfinished[1] += `{"type":"assist`
	if got, want := pastFacts(t, pastFiles(t, unfinished), time.Time{}), "a/main/r1"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
}

// TestReadPastOpensNoFileOlderThanTheWindow: the first two files are broken,
// and last written before the time asked for. A session whose subagent wrote
// since is read for what the subagent asked.
func TestReadPastOpensNoFileOlderThanTheWindow(t *testing.T) {
	config := pastFiles(t, [2]string{"a.jsonl", "{\n"}, [2]string{"b.jsonl", "{\n"}, [2]string{"a/subagents/agent-1.jsonl", pastLine("r1", "main", "")})
	if got, want := pastFacts(t, config, pastWritten.Add(2*time.Hour)), "a/main/r1"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
	if got := pastFacts(t, filepath.Join(config, "absent"), time.Time{}); got != "" {
		t.Errorf("no directory: %s", got)
	}
}

// TestALocalSessionLeavesOutWhatItCopied: a fork's file repeats the first
// session's request under the fork's branch, and a receipt counts it on the
// branch it was made on. The fork's own cost is its own request.
func TestALocalSessionLeavesOutWhatItCopied(t *testing.T) {
	const first, fork = "00000000-0000-4000-8000-0000000000c1", "00000000-0000-4000-8000-0000000000c2"
	copied := pastLine("r1", "fork", first) + pastLine("r2", "fork", "")
	silent := strings.ReplaceAll(copied, `"requestSessionId":"`+first+`",`, "")
	for name, c := range map[string]struct {
		files []([2]string)
		want  string
		last  int
	}{
		"the first session left first": {[][2]string{{first + ".jsonl", pastLine("r1", "main", "")}, {fork + ".jsonl", copied}}, "main/r1 fork/r2", 1},
		"the fork left first":          {[][2]string{{fork + ".jsonl", copied}, {first + ".jsonl", pastLine("r1", "main", "")}}, "main/r1 fork/r2", 1},
		"the first session gone":       {[][2]string{{fork + ".jsonl", copied}}, "fork/r1 fork/r2", 1},
		"a copy that says nothing":     {[][2]string{{first + ".jsonl", pastLine("r1", "main", "")}, {fork + ".jsonl", silent}}, "main/r1 fork/r2", 2},
	} {
		config := pastFiles(t, c.files...)
		found, err := ReadLocalSessions(config, []string{"/work"})
		if err != nil {
			t.Fatal(err)
		}
		var words []string
		for _, request := range found.Requests {
			words = append(words, request.Branch+"/"+request.ID)
		}
		if got := strings.Join(words, " "); got != c.want || found.Read != len(c.files) {
			t.Errorf("%s: %s of %d sessions, want %s", name, got, found.Read, c.want)
		}
		last, ok, _, err := ReadLastLocal(config, []string{"/work"})
		if err != nil || !ok || len(last.Report.Requests) != c.last {
			t.Errorf("%s: the last session holds %+v, want %d requests, err %v", name, last.Report.Requests, c.last, err)
		}
	}
}
