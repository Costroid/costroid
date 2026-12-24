package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	receipts "github.com/Costroid/costroid/internal/receipt"
	"github.com/Costroid/costroid/internal/receipt/receipttest"
)

// aHost is GitHub as gh answers receipt's five questions: one repository, the
// account signed in, its pull requests and the comments on each.
type aHost struct {
	t          *testing.T
	login      string
	repository string
	visibility string
	parent     string
	pulls      []openPull
	comments   map[string][]postedReceipt
	edits      int
	writes     int
	fail       error
	// hang holds every answer until the caller gives up.
	hang bool
	// page is how many comments one answer holds, 100 when zero.
	page int
}

func (h *aHost) gh(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	if h.hang {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if h.fail != nil {
		return nil, h.fail
	}
	if got := name + " " + strings.Join(args, " "); got != "gh api graphql --hostname github.com --input -" {
		h.t.Errorf("gh was run as %s", got)
	}
	var asked struct {
		Query     string            `json:"query"`
		Variables map[string]string `json:"variables"`
	}
	if err := json.Unmarshal(stdin, &asked); err != nil {
		h.t.Fatal(err)
	}
	var data any
	switch asked.Query {
	case stateQuery:
		data = map[string]any{"viewer": map[string]string{"login": h.login}, "repository": map[string]any{
			"nameWithOwner": h.repository, "visibility": strings.ToUpper(h.visibility),
			"parent": map[string]string{"nameWithOwner": h.parent}, "pullRequests": map[string]any{"nodes": h.pulls},
		}}
	case commentsQuery:
		held, size := h.comments[asked.Variables["pull"]], h.page
		if size == 0 {
			size = 100
		}
		end := len(held)
		if before := asked.Variables["before"]; before != "" {
			_, _ = fmt.Sscan(before, &end)
		}
		start := max(0, end-size)
		data = map[string]any{"node": map[string]any{"comments": map[string]any{
			"pageInfo": map[string]any{"hasPreviousPage": start > 0, "startCursor": fmt.Sprint(start)}, "nodes": held[start:end],
		}}}
	case addQuery:
		h.writes++
		pull := asked.Variables["pull"]
		posted := postedReceipt{ID: fmt.Sprintf("%s-%d", pull, len(h.comments[pull])), URL: "https://github.com/example/widgets/pull/7#issuecomment-" + fmt.Sprint(len(h.comments[pull])+1), Body: asked.Variables["body"], Mine: true}
		h.comments[pull] = append(h.comments[pull], posted)
		data = map[string]any{"addComment": map[string]any{"commentEdge": map[string]any{"node": posted}}}
	case editQuery:
		h.writes++
		h.edits++
		for _, held := range h.comments {
			for index := range held {
				if held[index].ID == asked.Variables["comment"] {
					held[index].Body = asked.Variables["body"]
				}
			}
		}
		data = map[string]any{"updateIssueComment": map[string]any{}}
	case everyQuery:
		var nodes []any
		for _, held := range h.comments {
			nodes = append(nodes, map[string]any{"comments": map[string]any{"nodes": held}})
		}
		data = map[string]any{"search": map[string]any{"nodes": nodes}}
	default:
		h.t.Fatalf("receipt asked GitHub what this test does not know:\n%s", asked.Query)
	}
	out, err := json.Marshal(map[string]any{"data": data})
	return out, err
}

// aClone is a developer's clone of example/widgets on fix/retry-backoff with
// one counted session, the machine that posts from it, and the host.
type aClone struct {
	t       *testing.T
	root    string
	host    *aHost
	machine receiptMachine
}

const pullURL = "https://github.com/example/widgets/pull/7"

func aPull(login string, fork bool) openPull {
	pull := openPull{ID: "PR_7", Number: 7, URL: pullURL, Fork: fork}
	pull.Author.Login = login
	return pull
}

func newClone(t *testing.T) *aClone {
	t.Helper()
	root, find := receiptRepository(t)
	runGit(t, root, "remote", "add", "origin", "git@github.com:example/widgets.git")
	config := t.TempDir()
	receipttest.Write(t, receipttest.OneRequest, config, root, "11111111-0000-4000-8000-000000000001",
		func(receipttest.Line) (string, string) { return root, receiptBranch }, receipttest.Plant("MARKER-c41b"))
	host := &aHost{t: t, login: "octocat", repository: "example/widgets", visibility: "private", pulls: []openPull{aPull("octocat", false)}, comments: map[string][]postedReceipt{}}
	return &aClone{t: t, root: root, host: host, machine: receiptMachine{
		getenv:     machineEnvironment(map[string]string{claudeConfigVariable: config}),
		now:        func() time.Time { return receiptDay },
		find:       find,
		attended:   func() bool { return true },
		run:        host.gh,
		executable: func() (string, error) { return "/opt/it's here/costroid", nil },
		wait:       time.Minute,
	}}
}

func (c *aClone) on(answer string) (int, string) {
	c.t.Helper()
	c.machine.input = strings.NewReader(answer)
	var stdout, stderr bytes.Buffer
	code := c.machine.onCommand(nil, &stdout, &stderr)
	if stdout.Len() != 0 {
		c.t.Errorf("receipt on printed on standard output:\n%s", stdout.String())
	}
	return code, stderr.String()
}

func (c *aClone) agree() {
	c.t.Helper()
	if code, said := c.on("yes\n"); code != 0 || !strings.Contains(said, "costroid: receipts are on in this clone for github.com/example/widgets, as octocat, while it is private\n") {
		c.t.Fatalf("exit %d:\n%s", code, said)
	}
}

func (c *aClone) post(input string, args ...string) (int, string, string) {
	c.t.Helper()
	c.machine.input = strings.NewReader(input)
	var stdout, stderr bytes.Buffer
	code := c.machine.postCommand(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// push posts as Git's pre-push hook does, for a push of the branch at head.
func (c *aClone) push(head string) string {
	c.t.Helper()
	ref := "refs/heads/" + receiptBranch
	code, stdout, stderr := c.post(fmt.Sprintf("%s %s %s %s\n", ref, head, ref, strings.Repeat("0", 40)), "origin", "git@github.com:example/widgets.git")
	if code != 0 || stdout != "" {
		c.t.Errorf("a push: exit %d, stdout %q", code, stdout)
	}
	return stderr
}

func (c *aClone) local() string {
	c.t.Helper()
	return runGit(c.t, c.root, "config", "--local", "--list")
}

// TestReceiptOnShowsWhatItPostsAndWaitsForYes answers receipt on with a no,
// with nothing and with yes, on a private and on a public repository: the
// question holds the comment byte for byte, who can read it, the account and
// each file, and only yes writes or posts.
func TestReceiptOnShowsWhatItPostsAndWaitsForYes(t *testing.T) {
	for visibility, who := range map[string]string{
		"private":  "everyone who can read example/widgets, which is private",
		"internal": "everyone in the enterprise that owns example/widgets, which is internal",
		"public":   "everyone on the internet, because example/widgets is public",
	} {
		c := newClone(t)
		c.host.visibility = visibility
		before := c.local()
		for _, answer := range []string{"no\n", "", "y\n", "yes please\n"} {
			code, said := c.on(answer)
			if code != 0 || !strings.HasSuffix(said, "costroid: nothing was written, and nothing was posted\n") {
				t.Errorf("answer %q: exit %d:\n%s", answer, code, said)
			}
		}
		if _, err := os.Stat(filepath.Join(c.root, ".claude")); err == nil || c.local() != before || c.host.writes != 0 {
			t.Errorf("without a yes: .claude is there: %t, .git/config changed: %t, %d writes on GitHub", err == nil, c.local() != before, c.host.writes)
		}
		code, said := c.on("yes\n")
		posted := c.host.comments["PR_7"]
		if code != 0 || len(posted) != 1 {
			t.Fatalf("yes: exit %d and %d comments:\n%s", code, len(posted), said)
		}
		stated, err := receipts.Parse(posted[0].Body)
		if err != nil {
			t.Fatal(err)
		}
		if stated.Schema != receipts.Schema || stated.Head != runGit(t, c.root, "rev-parse", "HEAD") || stated.LeftOut == nil {
			t.Errorf("the receipt is %s for %s and leaves out %v", stated.Schema, stated.Head, stated.LeftOut)
		}
		for _, want := range []string{
			"This goes up now, on " + pullURL + ":\n\n" + posted[0].Body,
			"Who can read it:  " + who + "\n",
			"Posted as:        octocat, through your own gh\n",
			filepath.Join(c.root, ".git", "config"),
			filepath.Join(c.root, ".claude", "settings.local.json"),
			filepath.Join(c.root, ".git", "info", "exclude"),
			"No workflow in this working tree asks for receipts",
			"Comments already posted\nstay until you delete them",
		} {
			if !strings.Contains(said, want) {
				t.Errorf("%s: receipt on does not say %q:\n%s", visibility, want, said)
			}
		}
		if strings.Contains(said+posted[0].Body, "MARKER-c41b") {
			t.Error("what a session said is in the question or in the comment")
		}
	}
}

// TestReceiptOnNeedsAPersonAndGitHub runs receipt on where nobody is at a
// terminal, in a CI job, without gh, with a gh that is not signed in, and on
// another host. Each stops with 125 and writes nothing.
func TestReceiptOnNeedsAPersonAndGitHub(t *testing.T) {
	for name, state := range map[string]struct {
		change func(*aClone)
		want   string
	}{
		"nobody there": {func(c *aClone) { c.machine.attended = func() bool { return false } }, "costroid: receipt on refused: nobody is at a terminal\n"},
		"a CI job":     {func(c *aClone) { c.machine.getenv = machineEnvironment(map[string]string{"CI": "true"}) }, "costroid: receipt refused: this is a CI job\n"},
		"no gh":        {func(c *aClone) { c.host.fail = errNoGH }, "costroid: asking GitHub through gh\ncostroid: gh is not on PATH\n"},
		"signed out":   {func(c *aClone) { c.host.fail = errors.New("gh exited 4: run gh auth login") }, "costroid: asking GitHub through gh\ncostroid: GitHub did not say who you are and who can read example/widgets: gh exited 4: run gh auth login\n"},
		"on GitLab": {func(c *aClone) {
			runGit(t, c.root, "remote", "set-url", "origin", "https://gitlab.com/example/widgets.git")
		}, "costroid: the remote origin is not a repository on GitHub\n"},
	} {
		c := newClone(t)
		state.change(c)
		before := c.local()
		if code, said := c.on("yes\n"); code != exitFailure || !strings.HasPrefix(said, state.want) || c.local() != before || c.host.writes != 0 {
			t.Errorf("%s: exit %d, %d writes, .git/config changed: %t:\n%s", name, code, c.host.writes, c.local() != before, said)
		}
	}
}

// TestAPushKeepsOneReceipt pushes three times and reads the pull request: one
// comment, edited in place, that names the commit of the last push. It stays
// the one comment when 166 others follow it, past one page of GitHub's answer.
func TestAPushKeepsOneReceipt(t *testing.T) {
	c := newClone(t)
	c.agree()
	address := c.host.comments["PR_7"][0].URL
	var last string
	for _, digit := range []string{"a", "b", "c"} {
		last = strings.Repeat(digit, 40)
		want := "costroid: posted the counts of 1 Claude Code session as octocat on " + address + "; costroid receipt off stops this\n"
		if said := c.push(last); said != want {
			t.Errorf("the push says %q, want %q", said, want)
		}
		for range 83 {
			c.host.comments["PR_7"] = append(c.host.comments["PR_7"], postedReceipt{ID: "other", Body: receipts.Marker + "\nanother account's"})
		}
	}
	stated, err := receipts.Parse(c.host.comments["PR_7"][0].Body)
	if err != nil {
		t.Fatal(err)
	}
	if c.host.edits != 3 || c.host.writes != 4 || stated.Head != last {
		t.Errorf("%d edits in %d writes, and the receipt names %s", c.host.edits, c.host.writes, stated.Head)
	}
}

// TestTheReceiptPageQuotesWhatAPushSays pushes with three sessions counted, to
// the comment the page names.
func TestTheReceiptPageQuotesWhatAPushSays(t *testing.T) {
	c := newClone(t)
	c.agree()
	for _, session := range []string{"22222222-0000-4000-8000-000000000002", "33333333-0000-4000-8000-000000000003"} {
		receipttest.Write(t, receipttest.OneRequest, c.machine.getenv(claudeConfigVariable), c.root, session,
			func(receipttest.Line) (string, string) { return c.root, receiptBranch }, nil)
	}
	c.host.comments["PR_7"][0].URL = pullURL + "#issuecomment-2471000001"
	if said := c.push(strings.Repeat("a", 40)); !strings.Contains(readFile(t, filepath.Join("..", "..", "docs", "receipt.md")), "```text\n"+said+"```\n") {
		t.Errorf("docs/receipt.md does not quote what a push says:\n%s", said)
	}
}

// TestAPushPostsNothingWhereNoReportReadsIt pushes in each state a report
// reads no receipt in, or the yes does not cover: nothing is written, the
// push goes on, and one line says why where there is something to say.
func TestAPushPostsNothingWhereNoReportReadsIt(t *testing.T) {
	ended := "costroid: warning: no receipt posted, because your yes has ended: %s. Run costroid receipt on to agree again, or costroid receipt off\n"
	for name, state := range map[string]struct {
		change func(*aClone)
		want   string
	}{
		"a colleague's":   {func(c *aClone) { c.host.pulls = []openPull{aPull("mona", false)} }, "costroid: no receipt posted: " + pullURL + " is another account's pull request, and a report reads its author's receipt alone\n"},
		"none open":       {func(c *aClone) { c.host.pulls = nil }, "costroid: no receipt posted: no pull request is open for " + receiptBranch + " yet\n"},
		"a fork's":        {func(c *aClone) { c.host.pulls = []openPull{aPull("octocat", true)} }, "costroid: no receipt posted: no pull request is open for " + receiptBranch + " yet\n"},
		"in a fork":       {func(c *aClone) { c.host.pulls, c.host.parent = nil, "up/widgets" }, "costroid: no receipt posted: no pull request in example/widgets is open for " + receiptBranch + ", and a report in up/widgets reads no receipt on a fork's\n"},
		"now public":      {func(c *aClone) { c.host.visibility = "public" }, fmt.Sprintf(ended, "github.com/example/widgets was private then, and is public now")},
		"another account": {func(c *aClone) { c.host.login = "mona" }, fmt.Sprintf(ended, "it is for the account octocat, and gh is signed in as mona")},
		"moved":           {func(c *aClone) { c.host.repository = "other/widgets" }, fmt.Sprintf(ended, "it is for github.com/example/widgets, and the remote is now github.com/other/widgets")},
		"other fields":    {func(c *aClone) { runGit(t, c.root, "config", "costroid.receipt.fields", "costroid.receipt/0.1") }, fmt.Sprintf(ended, "it is for the fields of costroid.receipt/0.1, and this release posts those of costroid.receipt/0.2")},
		"no yes":          {func(c *aClone) { runGit(t, c.root, "config", "--unset", "costroid.receipt.account") }, ""},
		"no gh":           {func(c *aClone) { c.host.fail = errNoGH }, "costroid: no receipt posted: gh is not on PATH\n"},
		"no session": {func(c *aClone) {
			c.machine.getenv = machineEnvironment(map[string]string{claudeConfigVariable: t.TempDir()})
		}, "costroid: no receipt posted: no Claude Code session on branch " + receiptBranch + "\n"},
		"GitHub is silent": {func(c *aClone) { c.host.hang, c.machine.wait = true, 50*time.Millisecond }, "costroid: receipt post stopped after 50ms, so this push may have posted no receipt\n"},
		"a CI job":         {func(c *aClone) { c.machine.getenv = machineEnvironment(map[string]string{"CI": "true"}) }, ""},
		"a narrower one": {func(c *aClone) {
			runGit(t, c.root, "config", "costroid.receipt.visibility", "public")
			c.host.pulls = nil
		}, "costroid: no receipt posted: no pull request is open for " + receiptBranch + " yet\n"},
	} {
		c := newClone(t)
		c.agree()
		state.change(c)
		before := c.host.writes
		if said := c.push(strings.Repeat("a", 40)); said != state.want || c.host.writes != before {
			t.Errorf("%s: %d writes, and the push says\n%swant\n%s", name, c.host.writes-before, said, state.want)
		}
	}
}

// TestAPushOfAnotherBranchPostsNothing gives the hook what Git gives it for a
// tag, for another branch, for a deleted one, for nothing, and for another
// remote. Only the branch checked out, moved on the remote agreed to, posts.
func TestAPushOfAnotherBranchPostsNothing(t *testing.T) {
	c := newClone(t)
	c.agree()
	before, some, none := c.host.writes, strings.Repeat("a", 40), strings.Repeat("0", 40)
	for name, input := range map[string]string{
		"a tag":          "refs/tags/v1 " + some + " refs/tags/v1 " + none + "\n",
		"another branch": "refs/heads/main " + some + " refs/heads/main " + none + "\n",
		"another name":   "refs/heads/" + receiptBranch + " " + some + " refs/heads/other " + none + "\n",
		"a deletion":     "(delete) " + none + " refs/heads/" + receiptBranch + " " + some + "\n",
		"up to date":     "",
	} {
		if code, stdout, stderr := c.post(input, "origin", "git@github.com:example/widgets.git"); code != 0 || stdout+stderr != "" || c.host.writes != before {
			t.Errorf("%s: exit %d, %d writes, and it says %q", name, code, c.host.writes-before, stdout+stderr)
		}
	}
	moved := "refs/heads/" + receiptBranch + " " + some + " refs/heads/" + receiptBranch + " " + none + "\n"
	for _, elsewhere := range []string{"https://github.com/up/widgets", "https://gitlab.com/example/widgets.git", "/srv/widgets.git"} {
		want := "costroid: no receipt posted: this push goes to another repository than github.com/example/widgets, which your yes is for\n"
		if _, _, stderr := c.post(moved, "mirror", elsewhere); stderr != want || c.host.writes != before {
			t.Errorf("a push to %s: %d writes, and it says %q", elsewhere, c.host.writes-before, stderr)
		}
	}
	if _, _, stderr := c.post(moved, "origin", "https://github.com/Example/Widgets"); c.host.writes != before+1 {
		t.Errorf("a push over HTTPS to the repository agreed to posted nothing: %q", stderr)
	}
}

// TestClaudeCodesHookPostsAfterThePullRequestOpens gives post what Claude Code
// gives a hook: after gh pr create it posts, from the directory the command
// ran in, and answers with the one field Claude Code shows a person. After
// any other command, or where nobody said yes, it is silent.
func TestClaudeCodesHookPostsAfterThePullRequestOpens(t *testing.T) {
	c := newClone(t)
	ran := func(command string) string {
		input, _ := json.Marshal(map[string]any{"hook_event_name": "PostToolUse", "cwd": c.root, "tool_input": map[string]string{"command": command}})
		return string(input)
	}
	if code, stdout, stderr := c.post(ran("gh pr create --fill"), "--claude-code"); code != 0 || stdout+stderr != "" {
		t.Errorf("without a yes: exit %d, %q", code, stdout+stderr)
	}
	c.agree()
	before := c.host.writes
	c.machine.find = func() (repository, error) { return repository{}, errNoRepository }
	for _, input := range []string{ran("ls"), "", "not JSON"} {
		if code, stdout, stderr := c.post(input, "--claude-code"); code != 0 || stdout+stderr != "" || c.host.writes != before {
			t.Errorf("%q: exit %d, %q", input, code, stdout+stderr)
		}
	}
	code, stdout, stderr := c.post(ran("git push && gh pr create --fill"), "--claude-code")
	var answer map[string]string
	if err := json.Unmarshal([]byte(stdout), &answer); err != nil || len(answer) != 1 || !strings.HasPrefix(answer["systemMessage"], "costroid: posted the counts of 1 Claude Code session") || code != 0 || stderr != "" || c.host.writes != before+1 {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// TestReceiptOffRemovesOnlyWhatOnWrote turns receipts on and off in a clone
// whose Claude Code settings hold a person's own hooks, and in an empty one:
// each file reads as before, and the comment left is named.
func TestReceiptOffRemovesOnlyWhatOnWrote(t *testing.T) {
	const settings = `{
  "permissions": {
    "allow": [
      "Bash(a && b > c)"
    ],
    "limit": 1.50
  },
  "hooks": {
    "Stop": [],
    "PostToolUse": [
      {
        "matcher": "Edit",
        "hooks": [
          {
            "type": "command",
            "command": "fmt"
          }
        ]
      }
    ]
  }
}
`
	for _, held := range []string{"", settings} {
		c := newClone(t)
		path := filepath.Join(c.root, ".claude", "settings.local.json")
		if held != "" {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			writeFile(t, path, held)
		}
		before := c.local()
		c.agree()
		c.agree()
		on := readFile(t, path)
		if strings.Count(on, `"--claude-code"`) != 1 || !strings.Contains(on, `"command": "/opt/it's here/costroid"`) || !json.Valid([]byte(on)) {
			t.Errorf("the settings hold the hook other than once:\n%s", on)
		}
		if tracked := runGit(t, c.root, "status", "--porcelain"); tracked != "" {
			t.Errorf("a commit would hold what receipt on wrote:\n%s", tracked)
		}
		var stdout, stderr bytes.Buffer
		if code := c.machine.statusCommand(nil, &stdout, &stderr); code != 0 || !strings.HasPrefix(stdout.String(), "Receipts are on in this clone for github.com/example/widgets, as octocat, while it is private.\n") ||
			!strings.HasSuffix(stdout.String(), "The receipt on this branch's pull request: "+c.host.comments["PR_7"][0].URL+"\n") {
			t.Errorf("status: exit %d:\n%s%s", code, stdout.String(), stderr.String())
		}
		stdout.Reset()
		if code := c.machine.offCommand(nil, &stdout, &stderr); code != 0 || stdout.String() != c.host.comments["PR_7"][0].URL+"\n" {
			t.Errorf("off: exit %d, stdout %q:\n%s", code, stdout.String(), stderr.String())
		}
		if c.local() != before {
			t.Errorf(".git/config after off:\n%s\nwant\n%s", c.local(), before)
		}
		after, err := os.ReadFile(path)
		if held == "" && !errors.Is(err, os.ErrNotExist) || string(after) != held {
			t.Errorf("the settings after off:\n%s", after)
		}
		if _, err := os.Lstat(filepath.Join(c.root, ".git", "hooks", "pre-push")); err == nil {
			t.Error("the pre-push hook is still there")
		}
		if said := c.push(strings.Repeat("a", 40)); said != "" {
			t.Errorf("a push after off says %q", said)
		}
		stdout.Reset()
		if code := c.machine.statusCommand(nil, &stdout, &stderr); code != 0 || stdout.String() != "Receipts are off in this clone: nobody said yes. costroid receipt on asks.\nreceipt on wrote no pre-push hook here.\n" {
			t.Errorf("status after off: exit %d:\n%s", code, stdout.String())
		}
	}
}

// TestReceiptOnLeavesAnothersHookAlone turns receipts on where a pre-push
// hook, core.hooksPath, settings git tracks, settings that are not JSON and
// settings behind a link out of the repository stand: each stays byte for
// byte, and the question says what is left to the person.
func TestReceiptOnLeavesAnothersHookAlone(t *testing.T) {
	outside := t.TempDir()
	for name, state := range map[string]struct {
		file, holds string
		prepare     func(*aClone)
		want        string
		old         bool
	}{
		"a pre-push hook": {file: ".git/hooks/pre-push", holds: "#!/bin/sh\nmake test\n", want: "pre-push exists. Add this line to its pre-push hook:\n    " + sharedHookLine + "\n", old: true},
		"core.hooksPath": {file: ".husky/pre-push", holds: "make test\n", prepare: func(c *aClone) { runGit(t, c.root, "config", "core.hooksPath", ".husky") },
			want: "core.hooksPath names .husky, so another tool holds the hooks. Add this line to its pre-push hook:\n    " + sharedHookLine + "\n", old: true},
		"tracked settings":  {file: claudeSettings, holds: "{}\n", prepare: func(c *aClone) { runGit(t, c.root, "add", claudeSettings) }, want: "stays as it is: git tracks it, so a commit would hand the hook to everyone"},
		"settings not JSON": {file: claudeSettings, holds: "{ // mine\n}\n", want: "stays as it is: it is not valid JSON"},
		"a key held twice":  {file: claudeSettings, holds: `{"a":1,"a":2}`, want: `stays as it is: it names the key "a" twice`},
		"a link outside": {file: ".keep", prepare: func(c *aClone) {
			writeFile(t, filepath.Join(outside, "settings.local.json"), "{}")
			if err := os.Symlink(outside, filepath.Join(c.root, ".claude")); err != nil {
				t.Fatal(err)
			}
		}, want: "stays as it is: "},
	} {
		c := newClone(t)
		if state.old && configuresHooks(c.root) {
			continue
		}
		path := filepath.Join(c.root, filepath.FromSlash(state.file))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, path, state.holds)
		if state.prepare != nil {
			state.prepare(c)
		}
		code, said := c.on("yes\n")
		if code != 0 || !strings.Contains(said, "\nLeft to you: ") || !strings.Contains(said, state.want) || readFile(t, path) != state.holds {
			t.Errorf("%s: exit %d, the file reads %q:\n%s", name, code, readFile(t, path), said)
		}
	}
	if held := readFile(t, filepath.Join(outside, "settings.local.json")); held != "{}" {
		t.Errorf("receipt on wrote through a link out of the repository: %s", held)
	}
}

// TestThePrePushHookNeverStopsAPush pushes to a local repository through the
// hook receipt on wrote, first with a program that records what Git gives it
// and fails, then with none there, from the clone and from a second working
// tree.
func TestThePrePushHookNeverStopsAPush(t *testing.T) {
	c := newClone(t)
	tools := t.TempDir()
	program, record := filepath.Join(tools, "it's costroid"), filepath.Join(tools, "record")
	writeFile(t, program, "#!/bin/sh\necho \"$@\" >> '"+record+"'\ncat >> '"+record+"'\nexit 3\n")
	if err := os.Chmod(program, 0o755); err != nil {
		t.Fatal(err)
	}
	c.machine.executable = func() (string, error) { return program, nil }
	c.agree()
	remote := filepath.Join(t.TempDir(), "widgets.git")
	runGit(t, c.root, "init", "--quiet", "--bare", remote)
	runGit(t, c.root, "remote", "set-url", "origin", remote)
	head := runGit(t, c.root, "rev-parse", "HEAD")
	runGit(t, c.root, "push", "--quiet", "origin", receiptBranch)
	ref := "refs/heads/" + receiptBranch
	if want := "receipt post origin " + remote + "\n" + ref + " " + head + " " + ref + " " + strings.Repeat("0", 40) + "\n"; readFile(t, record) != want {
		t.Errorf("the hook got\n%swant\n%s", readFile(t, record), want)
	}
	if err := os.Remove(program); err != nil {
		t.Fatal(err)
	}
	second := filepath.Join(t.TempDir(), "second")
	runGit(t, c.root, "worktree", "add", "--quiet", "-b", "fix/second", second)
	runGit(t, second, "push", "--quiet", "origin", "fix/second")
	if got := runGit(t, remote, "for-each-ref", "--format=%(refname:short)"); got != receiptBranch+"\nfix/second" {
		t.Errorf("the remote holds %q", got)
	}
}

// TestASharedHookLineIsSilentForOthers runs the line a team may commit where
// there is no costroid: it prints nothing and passes.
func TestASharedHookLineIsSilentForOthers(t *testing.T) {
	command := exec.Command("/bin/sh", "-c", sharedHookLine, "pre-push", "origin", "address")
	command.Env = []string{"PATH=" + t.TempDir()}
	if out, err := command.CombinedOutput(); err != nil || len(out) != 0 {
		t.Errorf("%v: %q", err, out)
	}
}

func TestParseRepository(t *testing.T) {
	want := gitHubRepository{"github.com", "example/widgets"}
	for _, address := range []string{
		"git@github.com:example/widgets.git", "https://github.com/example/widgets", "https://user@github.com/example/widgets.git/",
		"ssh://git@github.com/example/widgets.git", "ssh://git@ssh.github.com:443/example/widgets.git", "git@GitHub.com:example/widgets",
	} {
		if got, ok := parseRepository(address); !ok || got != want {
			t.Errorf("%s reads %v, %t", address, got, ok)
		}
	}
	for _, address := range []string{"", "/srv/widgets.git", "../widgets", "https://github.com/example", "https://github.com/a/b/c", "git@-x:a/b", "https://dev.azure.com/o/p/_git/r", "git@github.com:example/wid gets"} {
		if got, ok := parseRepository(address); ok {
			t.Errorf("%q reads %v", address, got)
		}
	}
}

// TestRunGHNamesWhatFailed runs a gh that fails and one that is not there.
func TestRunGHNamesWhatFailed(t *testing.T) {
	fakeGh(t, "gh: Bad credentials (HTTP 401)")
	if _, err := runGH(context.Background(), nil, "gh", "api"); err == nil || err.Error() != "gh exited 1: Bad credentials (HTTP 401)" {
		t.Errorf("a gh that fails: %v", err)
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := runGH(context.Background(), nil, "gh", "api"); !errors.Is(err, errNoGH) {
		t.Errorf("no gh: %v", err)
	}
}
