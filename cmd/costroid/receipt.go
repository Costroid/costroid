package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/adapter/claudecode"
	"github.com/Costroid/costroid/internal/cicontext"
	"github.com/Costroid/costroid/internal/cli"
	receipts "github.com/Costroid/costroid/internal/receipt"
	"github.com/Costroid/costroid/internal/vcs"
)

// claudeConfigVariable names Claude Code's configuration directory, ~/.claude
// when it is not set.
const claudeConfigVariable = "CLAUDE_CONFIG_DIR"

// codexHomeVariable names Codex's own directory, ~/.codex when it is not set.
const codexHomeVariable = "CODEX_HOME"

// receiptGroup names the subcommands of receipt, which alone prints a receipt.
var receiptGroup = cli.Group{
	Command: "receipt",
	Subcommands: []cli.Row{
		{"on", "post a receipt with each push of this clone"},
		{"status", "say what is on, and where it is written"},
		{"off", "remove what receipt on wrote"},
		{"post", "bring the receipt on your pull request up to date"},
	},
}

var receiptHelp = cli.Page{
	Command: "receipt",
	Summary: `receipt says what your own Claude Code sessions on this branch cost at list
prices, and writes their token counts as a comment for its pull request.`,
	Usage: []string{
		"costroid receipt",
		"costroid receipt --last",
		"costroid receipt on",
		"costroid receipt status",
		"costroid receipt off",
		"costroid receipt post [--claude-code] [<remote> <address>]",
	},
	Examples: []string{"costroid receipt", "costroid receipt --last", "costroid receipt > receipt.md", "costroid receipt on"},
	Flags: []cli.Row{
		{"--last", "say what the last session here cost, on any branch or in no repository"},
		{"--claude-code", "with post, take Claude Code's hook input on standard input, and answer it"},
	},
	Sections: []cli.Section{
		{Heading: "What it reads", Body: []cli.Block{cli.Text(`It reads the session files Claude Code wrote on this machine, under
CLAUDE_CONFIG_DIR or ~/.claude, for this repository's working trees. Of each
line it reads the token counts, the model with its service tier and region,
the agent's version, the session's id, the time, the working directory and
the git branch, and never a prompt, an answer, a tool's input or output, or a
file's contents. A request counts when
its line recorded this branch and a working directory inside the repository,
from the oldest entry of the branch's reflog on. A receipt holds Claude Code's
sessions alone. --last reads Codex's too.`)}},
		{Heading: "What it prints", Body: []cli.Block{cli.Text(`At a terminal it prints the cost at list prices, by model, and of several
sessions what the one used last cost. Into a file or a pipe, standard output is the comment's body alone: a marker line and the
receipt, a JSON object of counts by session, model and UTC day, with no amount
and no working directory. Standard error says what it counted, what it left
out and what the requests cost.
It opens no connection and posts nothing. Post the body yourself on the pull
request, as a comment of its own; once posted, everyone who can read the pull
request can read it. receipt on posts it for you from then on. A report whose workflow asks for receipts prices the
newest one you posted and states it on one line, apart from the run's cost.
No budget reads it.`)}},
		{Heading: "--last", Body: []cli.Block{cli.Text(`--last prices one session: the one of Claude Code or Codex used last in the
repository, or in this directory and those under it where there is no
repository. It counts the session whole, on whatever branch it ran, with its
subagents and its web searches. It says which session it read, when it began
and was last used, and that it is still running or may be. It opens no
connection, and its output is for you to read, not a comment to post.`)}},
		{Heading: "on, status and off", Body: []cli.Block{cli.Text(`receipt on is run once in a clone, by you, at a terminal. It shows the comment
it would post now, who can read it and each file it writes, and does nothing
until you type yes. No flag answers for you. From then on, each git push of a
branch brings one comment on your own pull request up to date, and says so.

Your yes stands in the clone's .git/config, which no commit can write, beside
a pre-push hook on Git 2.54 or later. An older Git gets .git/hooks/pre-push,
unless a hook stands there or another tool holds the hooks: receipt on then
prints the line for you to add. A Claude Code hook in
.claude/settings.local.json covers gh pr create, since the first push comes
before the pull request exists. The yes ends when the repository, gh's account
or the receipt's fields change, or when more people can read the repository.

receipt status says what is on and where it is written, and links the comment.
receipt off removes what receipt on wrote, and prints the address of each
comment left for you to delete.`)}},
		{Heading: "post", Body: []cli.Block{cli.Text(`post is what the hooks run. It reads and writes the pull request through gh,
under your own sign-in, so costroid holds no token. It posts on a pull request
you opened from a branch of the repository itself, and never on a fork's or a
colleague's. It reads no file of the working tree. It takes at most 5 seconds
and exits 0 whatever happens, so it never stops a push.
git push --no-verify skips one push. A pre-push hook hands it the remote's name
and address, as Git does.`)}},
		{Heading: "Where it runs", Body: []cli.Block{cli.Text(`On your machine, on a branch. It refuses to run in a CI job, whose sessions
the run's own rows already hold, and on a detached head. --last needs no
branch and no repository.`)}},
	},
	Environment: []cli.Block{cli.Rows{
		{claudeConfigVariable, "Claude Code's configuration directory, ~/.claude when unset"},
		{codexHomeVariable, "Codex's own directory, ~/.codex when unset, which --last reads"},
		{"CI, GITHUB_ACTIONS, GITLAB_CI, TF_BUILD", "a CI job, where receipt refuses to run"},
	}},
	Exits: []cli.Row{
		{"0", "the cost or the receipt is printed, or the subcommand did its work; post always"},
		cli.UsageExit,
		{"125", "a CI job, no repository, a detached head, or no session on the branch; for --last, a CI job or no session; for on, also no terminal, no gh or no answer from GitHub"},
	},
	Docs: "receipt",
}.String()

var (
	errReceiptInCI   = cli.Stopped("receipt refused: this is a CI job", "A receipt states the sessions of a developer's own machine, and a CI run's rows already hold its sessions.", "Run costroid receipt on your machine, on the pull request's branch.")
	errReceiptNoRepo = cli.Stopped("this directory is in no git repository", "A receipt counts the sessions of one branch of one repository.", "Run costroid receipt inside the repository, on the pull request's branch, or costroid receipt --last for the last session in this directory.")
	errReceiptNoGit  = cli.Stopped("git is not on PATH", "receipt reads the branch, its worktrees and its reflog with git.", "Install git, then run costroid receipt again.")
	errReceiptNoHome = cli.Stopped("neither CLAUDE_CONFIG_DIR nor HOME is set", "Claude Code writes its session files under one of them.", "Set CLAUDE_CONFIG_DIR to Claude Code's configuration directory.")
)

// receiptCommand prints the receipt of the branch checked out in the working
// directory, or runs the subcommand that posts one with each push.
func receiptCommand(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return printReceipt(args, os.Getenv, time.Now, locateRepository, stdout, stderr)
	}
	machine := thisMachine()
	switch args[0] {
	case "on":
		return machine.onCommand(args[1:], stdout, stderr)
	case "off":
		return machine.offCommand(args[1:], stdout, stderr)
	case "status":
		return machine.statusCommand(args[1:], stdout, stderr)
	case "post":
		return machine.postCommand(args[1:], stdout, stderr)
	}
	return cli.Fail(stderr, receiptGroup.Unknown(args[0]))
}

// printReceipt reads the sessions under the configuration directory getenv
// names for the repository find locates, and prints the receipt of its
// branch as of now.
func printReceipt(args []string, getenv func(string) string, now func() time.Time, find locate, stdout, stderr io.Writer) int {
	set := flag.NewFlagSet("receipt", flag.ContinueOnError)
	last := set.Bool("last", false, "")
	err := parseFlags(set, args, receiptHelp, stdout, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err == nil {
		err = cli.NoArgument(set)
	}
	if err != nil {
		return cli.Fail(stderr, cli.Mistaken("receipt", err))
	}
	if inCI(getenv) {
		return cli.Fail(stderr, errReceiptInCI)
	}
	if *last {
		if err := printLastSession(getenv, now(), find, stdout, stderr); err != nil {
			return cli.Fail(stderr, err)
		}
		return 0
	}
	scope, err := branchScope(find, now())
	if err == nil && !cli.AtTerminal(stdout) {
		err = commitNeeded(scope)
	}
	if err != nil {
		return cli.Fail(stderr, err)
	}
	config, err := claudeConfig(getenv)
	if err != nil {
		return cli.Fail(stderr, err)
	}
	found, err := readSessions(config, scope)
	if err != nil {
		return cli.Fail(stderr, err)
	}
	stated, tally, err := receipts.Collect(found, scope)
	describeTally(stderr, scope, found, tally)
	if errors.Is(err, receipts.ErrNoSessions) {
		return cli.Fail(stderr, noSessions(scope))
	}
	if err != nil {
		return cli.Fail(stderr, err)
	}
	if cli.AtTerminal(stdout) {
		err = printReceiptCost(stated, tally.LastUsed, stdout, stderr)
	} else if err = sayReceiptCost(stated, stderr); err == nil {
		err = printReceiptBody(stated, stdout)
	}
	if err != nil {
		return cli.Fail(stderr, err)
	}
	return 0
}

func printReceiptBody(stated receipts.Receipt, stdout io.Writer) error {
	body, err := stated.Body()
	if err != nil {
		return err
	}
	_, err = io.WriteString(stdout, body)
	return err
}

func readSessions(config string, scope receipts.Scope) (claudecode.LocalSessions, error) {
	found, err := claudecode.ReadLocalSessions(config, scope.Roots)
	if err != nil {
		return found, fmt.Errorf("read Claude Code's session files under %s: %w", config, err)
	}
	return found, nil
}

func noSessions(scope receipts.Scope) error {
	return cli.Stopped(fmt.Sprintf("no Claude Code session on branch %s", scope.Branch),
		"A request counts when its line recorded this branch and a working directory inside this repository.",
		"Check out the pull request's branch where you worked with Claude Code, then run costroid receipt again. costroid receipt --last prices the last session on any branch.")
}

// inCI reports a CI job: one cicontext finds, or any that sets CI.
func inCI(getenv func(string) string) bool {
	ci := strings.ToLower(getenv("CI"))
	return cicontext.Detect(getenv) != cicontext.NoSystem || ci == "true" || ci == "1"
}

// receiptScope is branchScope on a branch that has a commit for the receipt
// to name.
func receiptScope(find locate, now time.Time) (receipts.Scope, error) {
	scope, err := branchScope(find, now)
	if err == nil {
		err = commitNeeded(scope)
	}
	return scope, err
}

// noCommit is how git writes the commit of a branch that has none.
var noCommit = strings.Repeat("0", 40)

func commitNeeded(scope receipts.Scope) error {
	if scope.Head != noCommit {
		return nil
	}
	return cli.Stopped(fmt.Sprintf("the branch %s has no commit yet", scope.Branch), "A receipt names the commit it was written for.", "Commit on the branch, then run costroid receipt again.")
}

// branchScope reads, with git, the branch checked out, its last commit, the
// repository's worktrees and the oldest entry of the branch's reflog.
func branchScope(find locate, now time.Time) (receipts.Scope, error) {
	repo, err := find()
	switch {
	case errors.Is(err, errNoRepository):
		return receipts.Scope{}, errReceiptNoRepo
	case errors.Is(err, errNoGit):
		return receipts.Scope{}, errReceiptNoGit
	case err != nil:
		return receipts.Scope{}, err
	}
	branch, err := gitOutput(repo.dir, "symbolic-ref", "--quiet", "--short", "HEAD")
	branch = strings.TrimSpace(branch)
	if err != nil || branch == "" {
		return receipts.Scope{}, cli.Stopped("the working tree is on a detached head", "A receipt is for one branch.", "Check out the pull request's branch, then run costroid receipt again.")
	}
	if !receipts.ValidBranch(branch) {
		return receipts.Scope{}, cli.Stopped(fmt.Sprintf("the branch %q is not one a receipt can name", branch), "A receipt names a branch of letters, digits and . _ + - in parts joined by /.", "Run costroid receipt on a branch with such a name.")
	}
	head, err := gitOutput(repo.root, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
	head = strings.TrimSpace(head)
	if err != nil || !vcs.IsCommit(head) {
		head = noCommit
	}
	scope := receipts.Scope{Branch: branch, Head: head, Roots: worktrees(repo.root), Now: now}
	scope.Since = reflogStart(repo.root, branch)
	return scope, nil
}

// worktrees are the repository's working trees, each as git lists it and with
// its links followed, the root first.
func worktrees(root string) []string {
	roots := []string{root}
	listed, err := gitOutput(root, "worktree", "list", "--porcelain")
	if err != nil {
		return roots
	}
	for line := range strings.Lines(listed) {
		path, found := strings.CutPrefix(strings.TrimSuffix(line, "\n"), "worktree ")
		if !found || !filepath.IsAbs(path) {
			continue
		}
		roots = append(roots, filepath.Clean(path))
		if real, err := filepath.EvalSymlinks(path); err == nil {
			roots = append(roots, real)
		}
	}
	slices.Sort(roots[1:])
	return slices.Compact(roots)
}

// reflogStart is when the oldest entry of the branch's reflog was written,
// zero when the reflog holds none. git names each entry as
// <branch>@{<seconds>} under --date=unix.
func reflogStart(root, branch string) time.Time {
	listed, err := gitOutput(root, "log", "--walk-reflogs", "--date=unix", "--format=%gd", "refs/heads/"+branch, "--")
	if err != nil {
		return time.Time{}
	}
	entries := strings.Fields(listed)
	if len(entries) == 0 {
		return time.Time{}
	}
	oldest := entries[len(entries)-1]
	at := strings.LastIndex(oldest, "@{")
	if at < 0 || !strings.HasSuffix(oldest, "}") {
		return time.Time{}
	}
	seconds, err := strconv.ParseInt(oldest[at+2:len(oldest)-1], 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(seconds, 0).UTC()
}

// claudeConfig is the directory Claude Code writes its session files under.
func claudeConfig(getenv func(string) string) (string, error) {
	if dir := getenv(claudeConfigVariable); dir != "" {
		return dir, nil
	}
	home := getenv("HOME")
	if home == "" {
		return "", errReceiptNoHome
	}
	return filepath.Join(home, ".claude"), nil
}

// describeTally says on standard error what the receipt counted and what it
// left out, lines --quiet drops, and warns of what it cannot state. It names counts, days, the
// branch and the directory a session began in, and nothing a session said.
func describeTally(stderr io.Writer, scope receipts.Scope, found claudecode.LocalSessions, tally receipts.Tally) {
	since := "with no lower bound, because the branch's reflog holds no entry on this machine"
	if !scope.Since.IsZero() {
		since = "from " + scope.Since.Format("2006-01-02 15:04 UTC") + ", the oldest entry of the branch's reflog"
	}
	cli.Say(stderr, "costroid: counted %d %s of %d Claude Code %s on branch %s, %s\n",
		tally.Counted, plural("request", tally.Counted), found.Read, plural("session", found.Read), scope.Branch, since)
	for _, dir := range slices.Sorted(maps.Keys(found.Above)) {
		count := found.Above[dir]
		cli.Say(stderr, "costroid: %d %s began in %s, above this repository\n", count, plural("session", count), cli.OneLine(dir))
	}
	for _, left := range []struct {
		count     int
		noun, why string
	}{
		{found.Unread, "session", "whose files hold a line this release cannot read"},
		{tally.Elsewhere, "request", "made on another branch"},
		{tally.NoBranch, "request", "whose lines recorded no branch"},
		{tally.Outside, "request", "made in a working directory outside this repository"},
		{tally.Earlier, "request", "made before the oldest entry of the branch's reflog"},
		{tally.Untimed, "request", "with no time, or a time after today"},
		{tally.Unnamed, "request", "of sessions whose id or version a receipt cannot state"},
		{tally.SessionsOmitted, "session", "the oldest, so the receipt fits in one comment"},
	} {
		if left.count > 0 {
			cli.Say(stderr, "costroid: left out %d %s %s\n", left.count, plural(left.noun, left.count), left.why)
		}
	}
	if tally.WebSearches > 0 {
		fmt.Fprintf(stderr, "costroid: warning: web searches these requests ran: %d. A receipt states tokens alone, so the figure a report shows for it leaves them out\n", tally.WebSearches)
	}
}
