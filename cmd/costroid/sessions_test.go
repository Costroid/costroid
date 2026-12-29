package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	catalogdata "github.com/Costroid/costroid/catalog"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/docstest"
	"github.com/Costroid/costroid/internal/receipt/receipttest"
)

const (
	pastA     = "aaaaaaaa-0000-4000-8000-000000000001"
	pastFork  = "bbbbbbbb-0000-4000-8000-000000000002"
	pastCodex = "cccccccc-0000-4000-8000-000000000003"
	pastSub   = "cccccccc-0000-4000-8000-000000000004"
	pastOld   = "cccccccc-0000-4000-8000-000000000005"
	// pastPrompt stands in every prompt and answer the tests write, and may
	// stand in nothing costroid prints.
	pastPrompt = "a prompt nobody may print"
)

// pastDay is the test's now: a Tuesday, 12:00 in Istanbul, which is three
// hours ahead of UTC.
var pastDay = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

// pastTest is a developer's machine with a repository, a worktree of it, and a
// directory in no repository.
type pastTest struct {
	t                        *testing.T
	home, config, codex      string
	repo, worktree, plain    string
	machine                  pastMachine
	environment              map[string]string
	code                     int
	stdout, stderr, standsIn string
}

func newPastTest(t *testing.T) *pastTest {
	t.Helper()
	zone, err := time.LoadLocation("Europe/Istanbul")
	if err != nil {
		t.Fatal(err)
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := &pastTest{t: t, home: home, config: filepath.Join(home, ".claude"), codex: filepath.Join(home, ".codex"),
		repo: filepath.Join(home, "widgets"), worktree: filepath.Join(home, "widgets-fix"), plain: filepath.Join(home, "notes")}
	p.environment = map[string]string{"HOME": home}
	p.machine = pastMachine{getenv: machineEnvironment(p.environment), now: pastDay, zone: zone,
		find: func() (repository, error) { return repository{}, errNoRepository }}
	writeFile(t, filepath.Join(p.repo, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(p.worktree, ".git"), "gitdir: "+filepath.Join(p.repo, ".git", "worktrees", "widgets-fix")+"\n")
	for _, dir := range []string{filepath.Join(p.repo, "service"), p.plain} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(p.plain)
	return p
}

// claudeRequest is a response as Claude Code writes one.
type claudeRequest struct {
	id, at, dir, branch, model            string
	input, read, write5m, write1h, output int
	// maker is the session a forked session's copy names.
	maker string
}

func (r claudeRequest) line(session string) string {
	fields := map[string]any{
		"type": "assistant", "requestId": r.id, "sessionId": session, "timestamp": r.at, "cwd": r.dir, "gitBranch": r.branch, "version": "2.1.358",
		"message": map[string]any{"id": "msg_" + r.id, "model": r.model, "content": []any{map[string]any{"type": "text", "text": pastPrompt}},
			"usage": map[string]any{"input_tokens": r.input, "cache_read_input_tokens": r.read, "output_tokens": r.output,
				"cache_creation_input_tokens": r.write5m + r.write1h,
				"cache_creation":              map[string]any{"ephemeral_5m_input_tokens": r.write5m, "ephemeral_1h_input_tokens": r.write1h}}},
	}
	if r.maker != "" {
		fields["requestSessionId"] = r.maker
	}
	encoded, err := json.Marshal(fields)
	if err != nil {
		panic(err)
	}
	return string(encoded) + "\n"
}

// project is where Claude Code keeps the sessions it began in the repository.
func (p *pastTest) project() string {
	return filepath.Join(p.config, "projects", regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(p.repo, "-"))
}

// claude writes a session file, or with a subagent's name that subagent's.
func (p *pastTest) claude(session, subagent, written string, requests ...claudeRequest) string {
	p.t.Helper()
	text := `{"type":"user","sessionId":"` + session + `","message":{"role":"user","content":"` + pastPrompt + `"}}` + "\n"
	for _, request := range requests {
		text += request.line(session)
	}
	path := filepath.Join(p.project(), session+".jsonl")
	if subagent != "" {
		path = filepath.Join(strings.TrimSuffix(path, ".jsonl"), "subagents", "agent-"+subagent+".jsonl")
	}
	p.write(path, text, written)
	return path
}

func (p *pastTest) write(path, text, written string) {
	p.t.Helper()
	writeFile(p.t, path, text)
	at, err := time.Parse(time.RFC3339, written)
	if err != nil {
		p.t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		p.t.Fatal(err)
	}
}

// codexRequest is a request as a rollout file settles it. Its input holds the
// cached part, as Codex counts.
type codexRequest struct {
	at                    string
	input, cached, output int
}

type codexThread struct {
	id, parent, dir, branch, model string
	archived                       bool
}

func (p *pastTest) thread(thread codexThread, written string, requests ...codexRequest) string {
	p.t.Helper()
	line := func(at, kind string, payload map[string]any) string {
		encoded, err := json.Marshal(map[string]any{"timestamp": at, "type": kind, "payload": payload})
		if err != nil {
			p.t.Fatal(err)
		}
		return string(encoded) + "\n"
	}
	meta := map[string]any{"id": thread.id, "session_id": thread.id, "cwd": thread.dir, "cli_version": "0.180.0", "thread_source": "user"}
	if thread.parent != "" {
		meta["session_id"], meta["thread_source"] = thread.parent, "subagent"
	}
	if thread.branch != "" {
		meta["git"] = map[string]any{"branch": thread.branch}
	}
	text := line(requests[0].at, "session_meta", meta)
	usage := func(r codexRequest) map[string]any {
		return map[string]any{"input_tokens": r.input, "cached_input_tokens": r.cached, "output_tokens": r.output, "reasoning_output_tokens": 0, "total_tokens": r.input + r.output}
	}
	var total codexRequest
	for index, request := range requests {
		turn := fmt.Sprintf("turn-%d", index)
		total.input, total.cached, total.output = total.input+request.input, total.cached+request.cached, total.output+request.output
		text += line(request.at, "event_msg", map[string]any{"type": "task_started", "turn_id": turn})
		text += line(request.at, "turn_context", map[string]any{"turn_id": turn, "cwd": thread.dir, "model": thread.model})
		text += line(request.at, "response_item", map[string]any{"type": "message", "content": pastPrompt})
		text += line(request.at, "event_msg", map[string]any{"type": "token_count", "info": map[string]any{"total_token_usage": usage(total), "last_token_usage": usage(request)}})
	}
	path := filepath.Join(p.codex, "sessions", "2026", "12", "01", "rollout-2026-12-01T00-00-00-"+thread.id+".jsonl")
	if thread.archived {
		path = filepath.Join(p.codex, "archived_sessions", "rollout-2026-12-01T00-00-00-"+thread.id+".jsonl")
	}
	p.write(path, text, written)
	return path
}

func (p *pastTest) run(args ...string) {
	p.t.Helper()
	var stdout, stderr bytes.Buffer
	p.code = p.machine.sessions(args, &stdout, &stderr)
	p.stdout, p.stderr = stdout.String(), stderr.String()
	if strings.Contains(p.stdout+p.stderr, pastPrompt) {
		p.t.Errorf("sessions %v prints a prompt:\n%s%s", args, p.stdout, p.stderr)
	}
}

func (p *pastTest) object(args ...string) sessionsObject {
	p.t.Helper()
	p.run(append([]string{"--json"}, args...)...)
	var object sessionsObject
	if p.code != 0 {
		p.t.Fatalf("exit %d: %s", p.code, p.stderr)
	}
	decoder := json.NewDecoder(strings.NewReader(p.stdout))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&object); err != nil {
		p.t.Fatal(err)
	}
	return object
}

// aPast writes the sessions whose cost the tests work out by hand. The list
// prices in USD for a million tokens, as the catalog states them for those days:
//
//	                 input  cache read  5m write  1h write  output
//	claude-opus-5-6   4      0.20        5         8         20
//	claude-haiku-5-5  0.10   0.01        0.125     0.20      0.50
//	gpt-5.6-sol       4                                      20    to 2026-11-30
//	                  5                                      30    from 2026-12-01
//	gpt-5.6-luna      0.20   0.02                            1.20
//	gpt-6.1-sol       2                                      10
func aPast(t *testing.T) *pastTest {
	p := newPastTest(t)
	const opus, haiku = "claude-opus-5-6", "claude-haiku-5-5"
	service := filepath.Join(p.repo, "service")
	// 0.004 + 0.002 + 0.016 + 0.01 = 0.032, one minute before a week ends.
	sunday := claudeRequest{id: "a1", at: "2026-11-29T20:59:00Z", dir: p.repo, branch: "main", model: opus, input: 1000, read: 10000, write1h: 2000, output: 500}
	// 0.0004 + 0.02 + 0.02 = 0.0404, half a minute into the next.
	monday := claudeRequest{id: "a2", at: "2026-11-29T21:00:30Z", dir: service, branch: "feature", model: opus, input: 100, write5m: 4000, output: 1000}
	// 0.001 + 0.001 = 0.002, on two lines, the first of an answer not yet whole.
	begun := claudeRequest{id: "a3", at: "2026-12-01T08:00:00Z", dir: p.repo, branch: "feature", model: haiku, input: 10000, output: 1}
	whole := begun
	whole.at, whole.output = "2026-12-01T08:00:05Z", 2000
	early := claudeRequest{id: "a0", at: "2026-10-25T20:59:59Z", dir: p.repo, branch: "main", model: opus, input: 9000000}
	p.claude(pastA, "", "2026-12-02T00:00:00Z", early, sunday, monday, begun, whole)
	// 0.005 + 0.005 = 0.01.
	p.claude(pastA, "one", "2026-12-01T09:00:00Z", claudeRequest{id: "s1", at: "2026-12-01T09:00:00Z", dir: p.repo, branch: "feature", model: haiku, input: 50000, output: 10000})

	// A fork of that session, which holds copies of its first requests under
	// the fork's branch. Its own is 0.002 + 0.002 = 0.004.
	copies := []claudeRequest{sunday, monday}
	for index := range copies {
		copies[index].branch, copies[index].maker = "fork", pastA
	}
	p.claude(pastFork, "", "2026-12-01T00:00:00Z", append(copies, claudeRequest{id: "b1", at: "2026-12-08T10:00:00Z", dir: p.repo, branch: "fork", model: opus, input: 500, output: 100})...)

	p.claude("dddddddd-0000-4000-8000-000000000006", "", "2026-12-09T10:00:00Z", claudeRequest{id: "d1", at: "2026-12-09T10:00:00Z", dir: p.repo, branch: "main", model: "claude-next-9", input: 700, read: 40, output: 30})
	p.standsIn = p.claude("eeeeeeee-0000-4000-8000-000000000007", "", "2026-12-09T10:00:00Z", claudeRequest{id: "e1", at: "2026-12-09T10:00:00Z", dir: p.repo, branch: "main", model: opus, input: 1000000})
	p.write(p.standsIn, "{\"type\":\"assistant\",\n", "2026-12-09T10:00:00Z")
	// Last written before the first day, so nobody opens it to find it broken.
	p.write(filepath.Join(p.project(), "ffffffff-0000-4000-8000-000000000008.jsonl"), "{\n", "2026-10-25T20:59:59Z")

	// 0.004 + 0.002 = 0.006 the day before a price rose, 0.005 + 0.003 = 0.008
	// the day it did.
	p.thread(codexThread{id: pastCodex, dir: p.plain, model: "gpt-5.6-sol"}, "2026-12-01T12:00:00Z",
		codexRequest{at: "2026-11-30T20:00:00Z", input: 1000, output: 100}, codexRequest{at: "2026-12-01T12:00:00Z", input: 1000, output: 100})
	// 0.001 + 0.0001 + 0.0012 = 0.0023.
	p.thread(codexThread{id: pastSub, parent: pastCodex, dir: p.plain, model: "gpt-5.6-luna"}, "2026-12-01T12:00:00Z",
		codexRequest{at: "2026-12-01T12:01:00Z", input: 10000, cached: 5000, output: 1000})
	// 0.004 + 0.001 = 0.005, in a worktree, by a thread archived since.
	p.thread(codexThread{id: pastOld, dir: p.worktree, branch: "main", model: "gpt-6.1-sol", archived: true}, "2026-12-10T12:00:00Z",
		codexRequest{at: "2026-12-10T12:00:00Z", input: 2000, output: 100})
	return p
}

func sum(cost string, sessions, requests int) sumObject {
	return sumObject{ListCost: cost, Sessions: sessions, Requests: requests}
}

func same(t *testing.T, what string, got, want any) {
	t.Helper()
	text := func(value any) string {
		encoded, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		return string(encoded)
	}
	if text(got) != text(want) {
		t.Errorf("%s:\n%s\nwant\n%s", what, text(got), text(want))
	}
}

// TestSessionsComeToWhatTheirTokensDo holds each figure to the one worked out
// by hand beside aPast's sessions: a session over a week's end, one on two
// branches, a request on two lines, one in two files, a subagent's, a price
// that rose, a worktree, a model with no price and two files nobody can read.
func TestSessionsComeToWhatTheirTokensDo(t *testing.T) {
	p := aPast(t)
	object := p.object("--names")
	same(t, "in all", object.sumObject, sum("0.1097", 4, 9))
	same(t, "days", []string{object.Since, object.Until, object.TimeZone}, []string{"2026-10-26", "2026-12-15", "Europe/Istanbul"})
	same(t, "agents", object.Agents, []agentObject{{Agent: "claude-code", sumObject: sum("0.0884", 2, 5)}, {Agent: "codex", sumObject: sum("0.0213", 2, 4)}})
	same(t, "weeks", object.Weeks, []weekObject{
		{"2026-11-23", "2026-11-29", sum("0.032", 1, 1)},
		{"2026-11-30", "2026-12-06", sum("0.0687", 2, 6)},
		{"2026-12-07", "2026-12-13", sum("0.009", 2, 2)},
		{"2026-12-14", "2026-12-15", sum("0", 0, 0)},
	})
	same(t, "models", object.Models, []modelObject{
		{"claude-opus-5-6", sum("0.0764", 2, 3)},
		{"gpt-5.6-sol", sum("0.014", 1, 2)},
		{"claude-haiku-5-5", sum("0.012", 1, 2)},
		{"gpt-6.1-sol", sum("0.005", 1, 1)},
		{"gpt-5.6-luna", sum("0.0023", 1, 1)},
	})
	same(t, "branches", object.Branches, []placeObject{
		{Repository: p.repo, Branch: "feature", sumObject: sum("0.0524", 1, 3)},
		{Repository: p.repo, Branch: "main", sumObject: sum("0.037", 2, 2)},
		{Directory: p.plain, sumObject: sum("0.0163", 1, 3)},
		{Repository: p.repo, Branch: "fork", sumObject: sum("0.004", 1, 1)},
	})
	same(t, "repositories", object.Repositories, []placeObject{
		{Repository: p.repo, sumObject: sum("0.0934", 3, 6)},
		{Directory: p.plain, sumObject: sum("0.0163", 1, 3)},
	})
	same(t, "unpriced", object.Unpriced, []unpricedObject{{Model: "claude-next-9", Requests: 1,
		Tokens: tokensObject{InputUncached: "700", CacheRead: "40", CacheWrite5m: "0", CacheWrite30m: "0", CacheWrite1h: "0", Output: "30"}}})
	same(t, "unread", object.LeftOut.UnreadPaths, []string{p.standsIn})
	same(t, "cleaning", object.Cleaning, cleaningObject{Days: 30, MissingBefore: "2026-11-16"})
	if want := "costroid: warning: left out the session of 1 file this release cannot read: ~/.claude/projects/" + filepath.Base(p.project()) + "/" + filepath.Base(p.standsIn) + "\n"; p.stderr != want {
		t.Errorf("stderr %q, want %q", p.stderr, want)
	}

	for group, rows := range map[string][]pastSum{
		"weeks": sums(object.Weeks), "models": sums(object.Models), "branches": sums(object.Branches), "repositories": sums(object.Repositories), "agents": sums(object.Agents),
	} {
		var total pastSum
		for _, row := range rows {
			total.cost, total.requests = total.cost.Add(row.cost), total.requests+row.requests
		}
		if total.cost.String() != object.ListCost || total.requests != object.Requests {
			t.Errorf("the %s come to USD %s of %d requests, and the whole to USD %s of %d", group, total.cost, total.requests, object.ListCost, object.Requests)
		}
	}
}

func sums[T interface{ total() sumObject }](rows []T) []pastSum {
	var all []pastSum
	for _, row := range rows {
		all = append(all, pastSum{cost: decimal.MustParse(row.total().ListCost), requests: row.total().Requests})
	}
	return all
}

func (s sumObject) total() sumObject { return s }

// TestSessionsPrintsItsTables is what a person reads of the same sessions.
func TestSessionsPrintsItsTables(t *testing.T) {
	p := aPast(t)
	p.run()
	want := `
USD 0.1097 at list prices: 4 sessions of Claude Code and Codex on this machine,
from 2026-10-26 to 2026-12-15 (Europe/Istanbul).

This is what the tokens cost by the API. Whether a subscription covered them,
costroid does not know: if one did, say so with --plan.

Week                      Sessions  Requests  At list prices
2026-11-23 to 2026-11-29  1         1         USD 0.032
2026-11-30 to 2026-12-06  2         6         USD 0.0687
2026-12-07 to 2026-12-13  2         2         USD 0.009
2026-12-14 to 2026-12-15  0         0         USD 0.00

Model             Sessions  Requests  At list prices
claude-opus-5-6   2         3         USD 0.0764
gpt-5.6-sol       1         2         USD 0.014
claude-haiku-5-5  1         2         USD 0.012
gpt-6.1-sol       1         1         USD 0.005
gpt-5.6-luna      1         1         USD 0.0023

Branch                Sessions  Requests  At list prices
feature in ~/widgets  1         3         USD 0.0524
main in ~/widgets     2         2         USD 0.037
~/notes               1         3         USD 0.0163
fork in ~/widgets     1         1         USD 0.004

In no amount, because the catalog states no price for the model itself:

Model          Requests  Tokens  Why
claude-next-9  1         770     no price

The prices are those of catalog ` + catalogdata.Version + `, for the day of each request.

Claude Code deletes a session's files 30 days after its last use, so sessions
last used before 2026-11-16 may be missing here. cleanupPeriodDays in its
settings keeps them longer.
`
	if p.code != 0 || p.stdout != want {
		t.Errorf("exit %d:\n%s\nwant:\n%s", p.code, p.stdout, want)
	}
	for by, header := range map[string]string{"week": "Week ", "model": "Model ", "branch": "Branch ", "repository": "Repository "} {
		p.run("--by", by)
		if got := regexp.MustCompile(`(?m)^\S+ .*At list prices$`).FindAllString(p.stdout, -1); len(got) != 1 || !strings.HasPrefix(got[0], header) {
			t.Errorf("--by %s prints the tables %q", by, got)
		}
	}
	if p.run("--by", "repository"); !strings.Contains(p.stdout, "\n~/widgets  ") {
		t.Errorf("--by repository:\n%s", p.stdout)
	}
}

// TestSessionsNamesFewBranchesUnlessAskedForAll: the rows left out stand on
// one, so the table comes to the whole.
func TestSessionsNamesFewBranchesUnlessAskedForAll(t *testing.T) {
	p := newPastTest(t)
	var requests []claudeRequest
	for index := range 8 {
		requests = append(requests, claudeRequest{id: fmt.Sprint("r", index), at: "2026-12-14T10:00:00Z", dir: p.repo, branch: fmt.Sprint("b", index), model: "claude-opus-5-6", input: 1000000 * (index + 1)})
	}
	p.claude(pastA, "", "2026-12-14T10:00:00Z", requests...)
	p.run()
	mustHold(t, p.stdout, `
Dearest branches  Sessions  Requests  At list prices
b7 in ~/widgets   1         1         USD 32.00
b6 in ~/widgets   1         1         USD 28.00
b5 in ~/widgets   1         1         USD 24.00
b4 in ~/widgets   1         1         USD 20.00
b3 in ~/widgets   1         1         USD 16.00
the other 3       1         3         USD 24.00
`)
	p.run("--by", "branch")
	if strings.Contains(p.stdout, "the other") || !strings.Contains(p.stdout, "\nb0 in ~/widgets") {
		t.Errorf("--by branch:\n%s", p.stdout)
	}
}

// TestSessionsAndReceiptPriceASessionAlike holds a session alone on the machine
// to what receipt --last says of it, for the recorded sessions of both agents
// and for each one aPast makes that has a price.
func TestSessionsAndReceiptPriceASessionAlike(t *testing.T) {
	amount := regexp.MustCompile(`USD [0-9.]+`)
	alone := func(t *testing.T, config, codexHome, home string, now time.Time) {
		t.Helper()
		getenv := machineEnvironment(map[string]string{claudeConfigVariable: config, codexHomeVariable: codexHome, "HOME": home})
		// The session's repository or directory is what receipt --last looks in.
		var receipt, sessions, stderr bytes.Buffer
		find := func() (repository, error) { return repository{}, errNoRepository }
		if err := printLastSession(getenv, now, find, &receipt, &stderr); err != nil {
			t.Fatal(err)
		}
		machine := pastMachine{getenv: getenv, now: now, zone: time.UTC, find: find}
		if code := machine.sessions(nil, &sessions, &stderr); code != 0 {
			t.Fatalf("exit %d: %s", code, stderr.String())
		}
		if one, other := amount.FindString(receipt.String()), amount.FindString(sessions.String()); one != other || one == "" {
			t.Errorf("receipt --last says %s and sessions %s", one, other)
		}
	}
	for name, write := range map[string]func(*lastMachine){
		"one request": func(m *lastMachine) { m.claude(receipttest.OneRequest, lastClaude, m.dir, at(7, 11, 37), nil) },
		"a subagent":  func(m *lastMachine) { m.claude(receipttest.Subagent, lastClaude, m.dir, at(7, 11, 37), nil) },
		"Codex":       func(m *lastMachine) { m.codex(m.dir, at(7, 13, 29)) },
	} {
		t.Run(name, func(t *testing.T) {
			m := newLastMachine(t)
			write(m)
			alone(t, m.config, filepath.Join(m.home, ".codex"), m.home, receiptDay)
		})
	}
	for name, session := range map[string]string{"over a week's end": pastA, "Codex with a subagent": pastCodex} {
		t.Run(name, func(t *testing.T) {
			p := aPast(t)
			for _, dir := range []string{p.config, p.codex} {
				err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
					if err != nil || entry.IsDir() || strings.Contains(path, session) || session == pastCodex && strings.Contains(path, pastSub) {
						return err
					}
					return os.Remove(path)
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(p.home)
			getenv := p.machine.getenv
			var receipt, stderr bytes.Buffer
			if err := printLastSession(getenv, pastDay, p.machine.find, &receipt, &stderr); err != nil {
				t.Fatal(err)
			}
			p.run("--since", "2026-10-01")
			if one, other := amount.FindString(receipt.String()), amount.FindString(p.stdout); one != other || one == "" {
				t.Errorf("receipt --last says %s and sessions %s", one, other)
			}
		})
	}
}

// TestSessionsSaysWhatAPlanCovered: only the person can say it, and the
// heading then does.
func TestSessionsSaysWhatAPlanCovered(t *testing.T) {
	p := aPast(t)
	unspaced := func() string { return strings.Join(strings.Fields(p.stdout), " ") }
	for _, all := range []func(){
		func() { p.run("--plan") },
		func() { p.run("--plan", "--plan-for", "codex") },
		func() { p.run("--plan-for", "claude-code", "--plan-for", "codex") },
		func() { p.environment[sessionsPlanVariable] = "all"; p.run() },
	} {
		all()
		mustHold(t, unspaced(), "Covered by your plan, as you say. By the API the same tokens cost USD 0.1097 at list prices: 4 sessions of", "The plan bills its own price in place of this amount.")
	}
	p.run("--plan-for", "codex")
	mustHold(t, unspaced(), "USD 0.1097 at list prices: 4 sessions of", "Covered by your plan, as you say: USD 0.0213 of Codex. Whether a subscription covered the USD 0.0884 of Claude Code, costroid does not know.")
	object := p.object("--plan-for", "codex")
	if object.Agents[0].CoveredByPlan != nil || object.Agents[1].CoveredByPlan == nil || !*object.Agents[1].CoveredByPlan {
		t.Errorf("agents %+v", object.Agents)
	}
	p.environment[sessionsPlanVariable] = "max"
	if p.run(); p.code != exitUsage || !strings.Contains(p.stderr, sessionsPlanVariable+`: "max" is not claude-code or codex, or all`) {
		t.Errorf("exit %d: %s", p.code, p.stderr)
	}
}

// TestSessionsKeepsNamesOutOfTheObject: neither a branch nor a directory
// stands in it unless --names asked, nor what a file could smuggle to a
// terminal.
func TestSessionsKeepsNamesOutOfTheObject(t *testing.T) {
	p := aPast(t)
	p.run("--json")
	for _, name := range []string{p.home, "widgets", "feature", "fork", "notes", ".jsonl"} {
		if strings.Contains(p.stdout, name) {
			t.Errorf("%q is in %s", name, p.stdout)
		}
	}
	p.claude(pastA, "", "2026-12-14T10:00:00Z", claudeRequest{id: "x", at: "2026-12-14T10:00:00Z", dir: p.repo, branch: "a | b\x1b[31m\n::error::no", model: "claude-opus-5-6", input: 1})
	p.run()
	mustHold(t, p.stdout, "\na | b?[31m?::error::no in ~/widgets  ")
	if strings.ContainsRune(p.stdout, '\x1b') {
		t.Errorf("an escape reaches the terminal: %q", p.stdout)
	}
}

// TestSessionsReadsTheDaysAskedFor holds the bounds of the window, in the
// machine's zone, over the hour a clock repeats.
func TestSessionsReadsTheDaysAskedFor(t *testing.T) {
	p := newPastTest(t)
	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	// The clocks of Berlin went back on Sunday 2026-10-25.
	p.machine.zone, p.machine.now = zone, time.Date(2026, 11, 3, 12, 0, 0, 0, zone)
	request := func(id, at string) claudeRequest {
		return claudeRequest{id: id, at: at, dir: p.repo, branch: "main", model: "claude-opus-5-6", input: 250000}
	}
	p.claude(pastA, "", "2026-11-03T10:00:00Z",
		request("before", "2026-10-18T21:59:59Z"), request("first", "2026-10-18T22:00:00Z"),
		request("last", "2026-10-25T22:59:59Z"), request("after", "2026-10-25T23:00:00Z"),
		request("late", "2026-11-03T22:59:59Z"), request("tomorrow", "2026-11-03T23:00:00Z"))
	object := p.object("--by", "week")
	same(t, "weeks", object.Weeks, []weekObject{
		{"2026-10-12", "2026-10-18", sum("1", 1, 1)},
		{"2026-10-19", "2026-10-25", sum("2", 1, 2)},
		{"2026-10-26", "2026-11-01", sum("1", 1, 1)},
		{"2026-11-02", "2026-11-03", sum("1", 1, 1)},
	})
	if object.LeftOut.Untimed != 1 || !strings.Contains(p.stderr, "left out 1 request with no time, or with one after today") {
		t.Errorf("%d with no time: %s", object.LeftOut.Untimed, p.stderr)
	}
	object = p.object("--since", "2026-10-21", "--until", "2026-10-25")
	same(t, "part of a week", object.Weeks, []weekObject{{"2026-10-21", "2026-10-25", sum("1", 1, 1)}})
	object = p.object("--until", "2026-10-18")
	same(t, "eight weeks up to a day", []string{object.Since, object.Until}, []string{"2026-08-24", "2026-10-18"})
	for args, want := range map[string]string{
		"--since 2026-13-01":                    `--since "2026-13-01" is not a day written YYYY-MM-DD`,
		"--since 2026-11-04":                    "--since 2026-11-04 is after today, 2026-11-03",
		"--until 2026-11-04":                    "--until 2026-11-04 is after today, 2026-11-03",
		"--since 2026-11-02 --until 2026-11-01": "--since 2026-11-02 is after --until 2026-11-01",
		"--by day":                              `--by "day" is not week, model, branch or repository`,
		"--names":                               "--names puts names into the object of --json",
		"--plan-for team":                       `--plan-for: "team" is not claude-code or codex`,
		"extra":                                 "takes no argument",
	} {
		if p.run(strings.Fields(args)...); p.code != exitUsage || !strings.Contains(p.stderr, want) || p.stdout != "" {
			t.Errorf("%s: exit %d: %s", args, p.code, p.stderr)
		}
	}
}

// TestSessionsSaysWhereItLookedAndRefusesAJob is the two ends with no figure.
func TestSessionsSaysWhereItLookedAndRefusesAJob(t *testing.T) {
	p := newPastTest(t)
	p.run()
	if want := `costroid: no session of Claude Code or Codex on this machine from 2026-10-26 to 2026-12-15 (Europe/Istanbul)
Claude Code's files are looked for under ~/.claude, and Codex's under ~/.codex.
--since reads further back.`; p.code != exitFailure || p.stdout != "" || !strings.HasPrefix(p.stderr, want) {
		t.Errorf("exit %d: %s", p.code, p.stderr)
	}
	p.environment["CI"] = "true"
	if p.run("--json"); p.code != exitFailure || p.stdout != "" || !strings.HasPrefix(p.stderr, "costroid: sessions refused: this is a CI job\n") {
		t.Errorf("in a job, exit %d: %s", p.code, p.stderr)
	}
}

// TestSessionsWithNoPriceAtAllGivesNoAmount: zero would read as free.
func TestSessionsWithNoPriceAtAllGivesNoAmount(t *testing.T) {
	p := newPastTest(t)
	p.claude(pastA, "", "2026-12-14T10:00:00Z", claudeRequest{id: "x", at: "2026-12-14T10:00:00Z", dir: p.repo, branch: "main", model: "claude-next-9", input: 5})
	p.run()
	mustHold(t, p.stdout, "\nNo amount: the catalog states no price for a model used on this machine from\n", "\nclaude-next-9  1         5       no price\n")
	if strings.Contains(p.stdout, "USD") || strings.Contains(p.stdout, "Week") {
		t.Errorf("an amount or a table:\n%s", p.stdout)
	}
}

// TestSessionsSaysWhatClaudeCodeCleaned: the user's own setting counts, and
// where every file of the days asked for still stands nothing is said.
func TestSessionsSaysWhatClaudeCodeCleaned(t *testing.T) {
	p := aPast(t)
	for settings, before := range map[string]string{
		`{"cleanupPeriodDays": 20}`:                  "2026-11-26",
		`{"cleanupPeriodDays": 0}`:                   "2026-11-16",
		`{"cleanupPeriodDays": "x"}`:                 "2026-11-16",
		`{"cleanupPeriodDays": 99999}`:               "",
		`{"cleanupPeriodDays": 9223372036854775807}`: "",
	} {
		writeFile(t, filepath.Join(p.config, "settings.json"), settings)
		cleaning := p.object().Cleaning
		if before == "" && cleaning != nil || before != "" && (cleaning == nil || cleaning.MissingBefore != before) {
			t.Errorf("%s: %+v, want %q", settings, cleaning, before)
		}
	}
	if err := os.Remove(filepath.Join(p.config, "settings.json")); err != nil {
		t.Fatal(err)
	}
	if cleaning := p.object("--since", "2026-11-16").Cleaning; cleaning != nil {
		t.Errorf("a window inside what is kept: %+v", cleaning)
	}
}

// TestSessionsEndsOnInitWhereNoWorkflowCallsCostroid holds the last line to the
// directory: a repository without Costroid, one with it on any host, and none.
func TestSessionsEndsOnInitWhereNoWorkflowCallsCostroid(t *testing.T) {
	p := aPast(t)
	warning := func() string { p.run("--json"); return p.stderr }()
	next := func() string { p.run(); return strings.TrimPrefix(p.stderr, warning) }
	if said := next(); said != "" {
		t.Errorf("in no repository: %q", said)
	}
	root := gitRepository(t)
	p.machine.find = func() (repository, error) { return repository{root: root, dir: root}, nil }
	if said := next(); said != "\n"+nextAfterSessions+"\n" {
		t.Errorf("with no remote: %q", said)
	}
	runGit(t, root, "remote", "add", "origin", "https://gitlab.com/example/widgets.git")
	if said := next(); said != "\nNext: costroid init gitlab --agent claude has each pull request state its cost.\n" {
		t.Errorf("on GitLab: %q", said)
	}
	for _, file := range []struct{ path, text string }{
		{".github/workflows/costroid.yml", "jobs:\n  a:\n    steps:\n      - uses: Costroid/costroid/action@0000000000000000000000000000000000000000\n"},
		{initOut[gitlabHost], "costroid:\n  variables:\n    COSTROID_VERSION: 1.0.0\n"},
		{"Jenkinsfile", "environment {\n    COSTROID_VERSION = '1.0.0'\n}\n"},
	} {
		path := filepath.Join(root, filepath.FromSlash(file.path))
		writeFile(t, path, file.text)
		if said := next(); said != "" {
			t.Errorf("beside %s: %q", file.path, said)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
}

// TestPastPlaces finds the repository a directory was in, whatever became of
// the directory since.
func TestPastPlaces(t *testing.T) {
	p := newPastTest(t)
	bare := filepath.Join(p.home, "bare.git")
	submodule := filepath.Join(p.repo, "vendor", "lib")
	for path, text := range map[string]string{
		filepath.Join(p.home, "from-bare", ".git"): "gitdir: " + filepath.Join(bare, "worktrees", "from-bare") + "\n",
		filepath.Join(submodule, ".git"):           "gitdir: ../../.git/modules/lib\n",
		filepath.Join(p.plain, "odd", ".git"):      "nothing git writes\n",
	} {
		p.write(path, text, "2026-12-01T00:00:00Z")
	}
	if err := os.MkdirAll(filepath.Join(p.plain, "empty", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	places := pastPlaces{}
	for dir, want := range map[string]pastPlace{
		p.repo:                                    {p.repo, true},
		filepath.Join(p.repo, "service", "gone"):  {p.repo, true},
		filepath.Join(p.worktree, "deep"):         {p.repo, true},
		filepath.Join(p.home, "from-bare"):        {bare, true},
		filepath.Join(submodule, "src"):           {submodule, true},
		filepath.Join(p.plain, "odd"):             {filepath.Join(p.plain, "odd"), false},
		filepath.Join(p.plain, "empty"):           {filepath.Join(p.plain, "empty"), false},
		filepath.Join(p.home, "deleted", "since"): {filepath.Join(p.home, "deleted", "since"), false},
		"":         {},
		"relative": {"relative", false},
	} {
		if got := places.of(dir); got != want {
			t.Errorf("%q is in %+v, want %+v", dir, got, want)
		}
	}
}

// TestTheSessionsPageQuotesWhatTheCommandPrints holds both examples of
// docs/sessions.md to aPast's sessions.
func TestTheSessionsPageQuotesWhatTheCommandPrints(t *testing.T) {
	quoted := func(heading, language string) string {
		return strings.Join(docstest.At(t, repositoryRoot, docstest.Place{Page: "docs/sessions.md", Heading: heading, Language: language}), "")
	}
	screen, object := quoted("Add up your past agent sessions", "text"), quoted("Read it from a script", "json")
	p := aPast(t)
	if p.run(); strings.TrimSpace(p.stdout) != strings.TrimSpace(screen) {
		t.Errorf("the page shows\n%s\nand the command prints\n%s", screen, p.stdout)
	}
	p.run("--by", "week", "--json")
	var compact bytes.Buffer
	if err := json.Compact(&compact, []byte(object)); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(p.stdout); got != strings.TrimSpace(compact.String()) {
		t.Errorf("the page shows\n%s\nand the command prints\n%s", compact.String(), got)
	}
}

// TestTheSessionsObjectIsWhatItsSchemaSays holds every shape the command
// prints to the schema, which refuses each example named for its fault.
func TestTheSessionsObjectIsWhatItsSchemaSays(t *testing.T) {
	schema := objectSchema(t, "sessions")
	p := aPast(t)
	for _, args := range [][]string{nil, {"--names"}, {"--plan"}, {"--by", "week"}, {"--by", "model"}, {"--by", "branch", "--names"}, {"--by", "repository"}, {"--since", "2026-12-09", "--until", "2026-12-09"}} {
		p.run(append([]string{"--json"}, args...)...)
		if err := validObject(schema, p.stdout); err != nil || p.code != 0 {
			t.Errorf("sessions --json %v, exit %d: %v\n%s", args, p.code, err, p.stdout)
		}
	}
	examples, err := filepath.Glob(filepath.Join(objectsDir, "sessions", "*.json"))
	if err != nil || len(examples) < 8 {
		t.Fatalf("%d examples, %v", len(examples), err)
	}
	for _, path := range examples {
		if err := validObject(schema, readFile(t, path)); (err == nil) != strings.HasPrefix(filepath.Base(path), "accepted-") {
			t.Errorf("%s: %v", filepath.Base(path), err)
		}
	}
	if !strings.Contains(readFile(t, outputPage), "`"+sessionsSchema+"`") {
		t.Errorf("docs/output.md does not name %s", sessionsSchema)
	}
}
