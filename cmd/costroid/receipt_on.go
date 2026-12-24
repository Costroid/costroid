package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
	receipts "github.com/Costroid/costroid/internal/receipt"
)

const (
	// agreementSection holds the person's yes in the clone's .git/config. No
	// commit can write that file, so no repository can say yes for a person.
	agreementSection = "costroid.receipt"
	// hookSection is the pre-push hook in the same file, which Git runs from
	// version 2.54 on.
	hookSection = "hook.costroid-receipt"
	// claudeSettings are one person's own settings for Claude Code in one
	// repository, which Claude Code reads at the main working tree's root.
	claudeSettings = ".claude/settings.local.json"
)

// agreement is what a person said yes to.
type agreement struct {
	repository gitHubRepository
	account    string
	visibility string
	// fields is the version of the receipt's contract, which lists every
	// field the comment holds.
	fields string
}

// readers are GitHub's three visibilities, each with who can read a comment
// there, the narrowest first.
var readers = []struct{ visibility, who string }{
	{"private", "everyone who can read %s, which is private"},
	{"internal", "everyone in the enterprise that owns %s, which is internal"},
	{"public", "everyone on the internet, because %s is public"},
}

// width is a visibility's place among the readers. One GitHub has not named
// before counts as the widest.
func width(visibility string) int {
	for index, reader := range readers {
		if reader.visibility == visibility {
			return index
		}
	}
	return len(readers) - 1
}

// covers is nil while the yes still holds for what GitHub answers now.
func (a agreement) covers(now gitHubState) error {
	switch {
	case !a.repository.is(now.Repository):
		return yesEnded{fmt.Sprintf("it is for %s, and the remote is now %s", a.repository, now.Repository)}
	case !strings.EqualFold(a.account, now.Account):
		return yesEnded{fmt.Sprintf("it is for the account %s, and gh is signed in as %s", a.account, now.Account)}
	case a.fields != receipts.Schema:
		return yesEnded{fmt.Sprintf("it is for the fields of %s, and this release posts those of %s", a.fields, receipts.Schema)}
	case width(now.Visibility) > width(a.visibility):
		return yesEnded{fmt.Sprintf("%s was %s then, and is %s now", a.repository, a.visibility, now.Visibility)}
	}
	return nil
}

func (a agreement) String() string {
	return fmt.Sprintf("%s, as %s, while it is %s", a.repository, a.account, a.visibility)
}

// entries are the agreement as .git/config holds it.
func (a agreement) entries() [][2]string {
	return [][2]string{
		{"host", a.repository.host},
		{"repository", a.repository.name},
		{"account", a.account},
		{"visibility", a.visibility},
		{"fields", a.fields},
	}
}

// readAgreement reads the yes from the clone's own configuration alone, and
// is false when it holds none, or a part of one.
func readAgreement(root string) (agreement, bool) {
	held := map[string]string{}
	for _, entry := range (agreement{}).entries() {
		value, err := gitOutput(root, "config", "--local", "--get", agreementSection+"."+entry[0])
		if err != nil || strings.TrimSpace(value) == "" {
			return agreement{}, false
		}
		held[entry[0]] = strings.TrimSpace(value)
	}
	return agreement{
		repository: gitHubRepository{host: held["host"], name: held["repository"]},
		account:    held["account"], visibility: held["visibility"], fields: held["fields"],
	}, true
}

// clone is where receipt on writes: one clone, however many working trees it
// has.
type clone struct {
	root string
	// common is the .git directory every working tree shares, and main the
	// first working tree's root.
	common, main string
}

func openClone(root string) (clone, error) {
	common, err := gitOutput(root, "rev-parse", "--git-common-dir")
	if err != nil {
		return clone{}, fmt.Errorf("git could not name the repository's directory: %w", err)
	}
	common = strings.TrimSpace(common)
	if !filepath.IsAbs(common) {
		common = filepath.Join(root, common)
	}
	found := clone{root: root, common: common, main: root}
	listed, err := gitOutput(root, "worktree", "list", "--porcelain")
	if err != nil {
		return found, nil
	}
	first, _, _ := strings.Cut(listed, "\n\n")
	path, named := strings.CutPrefix(strings.SplitN(first, "\n", 2)[0], "worktree ")
	if named && !strings.Contains(first, "\nbare") {
		found.main = path
	}
	return found, nil
}

func (c clone) config(args ...string) error {
	if _, err := gitOutput(c.root, append([]string{"config", "--local"}, args...)...); err != nil {
		return fmt.Errorf("git could not write %s: %w", filepath.Join(c.common, "config"), err)
	}
	return nil
}

// holds reports a section of the clone's configuration that has entries.
func (c clone) holds(section string) bool {
	_, err := gitOutput(c.root, "config", "--local", "--get-regexp", "^"+regexp.QuoteMeta(section)+`\.`)
	return err == nil
}

// hookExecutable is this program as a hook can name it later: the path on
// PATH where that is this program, since an upgrade keeps it, and the
// program's own path otherwise.
func hookExecutable() (string, error) {
	own, err := os.Executable()
	if err != nil {
		return "", err
	}
	named, err := exec.LookPath("costroid")
	if err != nil {
		return own, nil
	}
	named, err = filepath.Abs(named)
	if err != nil {
		return own, nil
	}
	a, errA := os.Stat(own)
	b, errB := os.Stat(named)
	if errA == nil && errB == nil && os.SameFile(a, b) {
		return named, nil
	}
	return own, nil
}

func shellQuoted(path string) string {
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

// hookLine posts from a pre-push hook. A program that is gone, or that
// fails, never stops a push.
func hookLine(executable string) string {
	return shellQuoted(executable) + ` receipt post "$@" || true`
}

// sharedHookLine is the line for a hook another tool holds, which a team may
// commit: it does nothing for a person without costroid or without a yes.
const sharedHookLine = `command -v costroid >/dev/null && costroid receipt post "$@" || true`

// hookCommand is hookLine for Git's configuration, where Git adds the hook's
// arguments after the command.
func hookCommand(executable string) string {
	return "f() { " + hookLine(executable) + "; }; f"
}

// hookFile is the pre-push hook of a Git before 2.54.
func hookFile(executable string) string {
	return "#!/bin/sh\n# Written by costroid receipt on. costroid receipt off removes it.\n" + hookLine(executable) + "\n"
}

var ownHookFile = regexp.MustCompile(`\A#!/bin/sh\n# Written by costroid receipt on\. costroid receipt off removes it\.\n'.*' receipt post "\$@" \|\| true\n\z`)

func (c clone) hookPath() string { return filepath.Join(c.common, "hooks", "pre-push") }

// ownHook reports a pre-push hook file that holds what receipt on wrote and
// nothing else.
func (c clone) ownHook() bool {
	written, err := os.ReadFile(c.hookPath())
	return err == nil && ownHookFile.Match(written)
}

var gitVersion = regexp.MustCompile(`git version (\d+)\.(\d+)`)

// configuresHooks reports a Git that runs hooks its configuration names.
func configuresHooks(root string) bool {
	said, err := gitOutput(root, "version")
	found := gitVersion.FindStringSubmatch(said)
	if err != nil || found == nil {
		return false
	}
	major, _ := strconv.Atoi(found[1])
	minor, _ := strconv.Atoi(found[2])
	return major > 2 || major == 2 && minor >= 54
}

// change is one thing receipt on writes: where, what, and how.
type change struct {
	path, what string
	make       func() error
}

// receiptPlan is everything receipt on writes, and what it leaves for the person to
// write by hand because another tool or another person holds the file.
type receiptPlan struct {
	changes []change
	byHand  []string
}

func (c clone) plan(agreed agreement, executable string) receiptPlan {
	var todo receiptPlan
	config := filepath.Join(c.common, "config")
	todo.changes = append(todo.changes, change{config, "your yes: the repository, your account, who can read it and the version of the field list", func() error {
		for _, entry := range agreed.entries() {
			if err := c.config("--replace-all", agreementSection+"."+entry[0], entry[1]); err != nil {
				return err
			}
		}
		return nil
	}})
	c.planPush(&todo, executable)
	c.planClaudeCode(&todo, executable)
	return todo
}

// planPush adds the pre-push hook: beside any other hook where Git reads
// hooks from its configuration, and otherwise as the hook's file, where no
// other stands and no other tool holds the hooks.
func (c clone) planPush(todo *receiptPlan, executable string) {
	what := "a pre-push hook that runs costroid receipt post"
	if configuresHooks(c.root) {
		todo.changes = append(todo.changes, change{filepath.Join(c.common, "config"), what, func() error {
			if c.ownHook() {
				if err := os.Remove(c.hookPath()); err != nil {
					return err
				}
			}
			if err := c.config("--replace-all", hookSection+".command", hookCommand(executable)); err != nil {
				return err
			}
			return c.config("--replace-all", hookSection+".event", "pre-push")
		}})
		return
	}
	held := ""
	if elsewhere, err := gitOutput(c.root, "config", "--get", "core.hooksPath"); err == nil {
		held = "core.hooksPath names " + strings.TrimSpace(elsewhere) + ", so another tool holds the hooks"
	} else if _, err := os.Lstat(c.hookPath()); err == nil && !c.ownHook() {
		held = c.hookPath() + " exists"
	}
	if held != "" {
		todo.byHand = append(todo.byHand, held+". Add this line to its pre-push hook:\n    "+sharedHookLine)
		return
	}
	todo.changes = append(todo.changes, change{c.hookPath(), what, func() error {
		if err := os.MkdirAll(filepath.Dir(c.hookPath()), 0o755); err != nil {
			return err
		}
		if c.ownHook() {
			if err := os.Remove(c.hookPath()); err != nil {
				return err
			}
		}
		file, err := os.OpenFile(c.hookPath(), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
		if err != nil {
			return err
		}
		_, err = io.WriteString(file, hookFile(executable))
		return errors.Join(err, file.Close())
	}})
}

// planClaudeCode adds the hook that runs after gh pr create: the first push
// of a branch comes before its pull request exists.
func (c clone) planClaudeCode(todo *receiptPlan, executable string) {
	path := filepath.Join(c.main, filepath.FromSlash(claudeSettings))
	held, err := readUnder(c.main, claudeSettings)
	var settings []byte
	switch {
	case err != nil && !errors.Is(err, os.ErrNotExist):
	case err == nil && !untracked(c.main, claudeSettings):
		err = errors.New("git tracks it, so a commit would hand the hook to everyone")
	default:
		settings, err = addClaudeHook(held, executable)
	}
	if err != nil {
		todo.byHand = append(todo.byHand, fmt.Sprintf("%s stays as it is: %s. A pull request's receipt then comes with the first push after it is opened.", path, firstLineOf(cli.Plain(err))))
		return
	}
	todo.changes = append(todo.changes, change{path, "a Claude Code hook that runs it after gh pr create", func() error {
		return writeUnder(c.main, claudeSettings, settings)
	}})
	if _, err := gitOutput(c.main, "check-ignore", "--quiet", claudeSettings); err == nil {
		return
	}
	todo.changes = append(todo.changes, change{c.excludePath(), "a line that keeps that file out of your commits", func() error {
		held, err := os.ReadFile(c.excludePath())
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if len(held) > 0 && !bytes.HasSuffix(held, []byte("\n")) {
			held = append(held, '\n')
		}
		if err := os.MkdirAll(filepath.Dir(c.excludePath()), 0o755); err != nil {
			return err
		}
		return os.WriteFile(c.excludePath(), append(held, excludeLines...), 0o644)
	}})
}

func (c clone) excludePath() string { return filepath.Join(c.common, "info", "exclude") }

const excludeLines = "# Written by costroid receipt on: your own Claude Code settings.\n/" + claudeSettings + "\n"

// readUnder and writeUnder reach a file below root and nothing outside it,
// whatever links the working tree holds.
func readUnder(root, name string) ([]byte, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return dir.ReadFile(filepath.FromSlash(name))
}

func writeUnder(root, name string, data []byte) error {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := dir.MkdirAll(filepath.Dir(filepath.FromSlash(name)), 0o755); err != nil {
		return err
	}
	return dir.WriteFile(filepath.FromSlash(name), data, 0o644)
}

// fieldsHeld is what the comment holds, in words, for a person who has no
// session to see it with.
const fieldsHeld = `for each session its id, the agent's version, the model with its service tier
and region, the first and last day, the number of requests and the token
counts, then the branch, its commit and how much was left out. No prompt, no
answer, no file's name and no path.`

// asksForReceipts matches the line of a workflow that asks for receipts.
var asksForReceipts = regexp.MustCompile(`(?m)^\s*receipts:\s*["']?true\b`)

// workflowAsks reports whether a workflow in the working tree asks for
// receipts. Without one, a comment is posted and no report reads it.
func workflowAsks(root string) bool {
	files, _ := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.y*ml"))
	return slices.ContainsFunc(files, func(file string) bool {
		source, err := os.ReadFile(file)
		return err == nil && asksForReceipts.Match(source)
	})
}

var (
	errReceiptUnattended = cli.Stopped("receipt on refused: nobody is at a terminal",
		"It shows what it would post, and to whom, and a person types yes. No flag answers for them.",
		"Run costroid receipt on yourself, in a terminal.")
	errReceiptNoGH = cli.Stopped("gh is not on PATH", "receipt on posts through GitHub's own CLI, under your own sign-in, and holds no token.", "Install gh from https://cli.github.com, run gh auth login, then run costroid receipt on again.")
)

// subcommand reads the command line of a subcommand that takes nothing, and
// is false when there is nothing left to run.
func (m receiptMachine) subcommand(name string, args []string, stdout, stderr io.Writer) (code int, run bool) {
	set := flag.NewFlagSet("receipt "+name, flag.ContinueOnError)
	err := parseFlags(set, args, receiptHelp, stdout, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0, false
	}
	if err == nil {
		err = cli.NoArgument(set)
	}
	if err != nil {
		return cli.Fail(stderr, cli.Mistaken("receipt", err)), false
	}
	if inCI(m.getenv) {
		return cli.Fail(stderr, errReceiptInCI), false
	}
	return 0, true
}

// onCommand shows a person what each push would post, to whom, and what it
// writes on their machine, and does it once they type yes.
func (m receiptMachine) onCommand(args []string, stdout, stderr io.Writer) int {
	code, run := m.subcommand("on", args, stdout, stderr)
	if !run {
		return code
	}
	if !m.attended() {
		return cli.Fail(stderr, errReceiptUnattended)
	}
	if err := m.on(stderr); err != nil {
		return cli.Fail(stderr, err)
	}
	return 0
}

func (m receiptMachine) on(stderr io.Writer) error {
	scope, err := receiptScope(m.find, m.now())
	if err != nil {
		return err
	}
	repo, err := m.find()
	if err != nil {
		return err
	}
	name, address, err := remoteAddress(repo.root)
	if err != nil {
		return err
	}
	target, ok := parseRepository(address)
	if !ok || strings.Contains(target.host, gitlabHost) {
		return cli.Stopped(fmt.Sprintf("the remote %s is not a repository on GitHub", name), "A report reads receipts on GitHub alone in this release.", "https://docs.costroid.com/receipt says what costroid receipt prints anywhere.")
	}
	cli.Say(stderr, "costroid: asking GitHub through gh\n")
	ctx, cancel := context.WithTimeout(context.Background(), receiptPatience)
	defer cancel()
	state, err := m.state(ctx, target, scope.Branch)
	if errors.Is(err, errNoGH) {
		return errReceiptNoGH
	}
	if err != nil {
		return cli.Stopped("GitHub did not say who you are and who can read "+target.name+": "+cli.Plain(err), "receipt on names both before it asks you.", "Run gh auth status, then run costroid receipt on again.")
	}
	stated, counting := m.count(scope)
	executable, err := m.executable()
	if err != nil {
		return err
	}
	where, err := openClone(repo.root)
	if err != nil {
		return err
	}
	agreed := agreement{repository: state.Repository, account: state.Account, visibility: state.Visibility, fields: receipts.Schema}
	todo := where.plan(agreed, executable)
	mine := state.mine()
	if counting != nil {
		mine = nil
	}
	question := ask(state, scope, stated, counting, todo, workflowAsks(repo.root))
	// The question is no note: --quiet never drops what a person agrees to.
	if _, err := io.WriteString(stderr, question); err != nil {
		return err
	}
	answer, err := bufio.NewReader(m.input).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read your answer: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(answer), "yes") {
		cli.Say(stderr, "costroid: nothing was written, and nothing was posted\n")
		return nil
	}
	for _, change := range todo.changes {
		if err := change.make(); err != nil {
			return cli.Stopped("receipts are on in part: "+cli.Plain(err), "What was written before it stands.", "Run costroid receipt off to remove it, or costroid receipt on to try again.")
		}
	}
	cli.Say(stderr, "costroid: receipts are on in this clone for %s\n", agreed)
	posting, cancelPosting := context.WithTimeout(context.Background(), receiptPatience)
	defer cancelPosting()
	for _, pull := range mine {
		place, err := m.place(posting, target.host, pull, stated.body)
		if err != nil {
			cli.Say(stderr, "costroid: no receipt posted: %s\n", firstLineOf(cli.Plain(err)))
			continue
		}
		cli.Say(stderr, "costroid: posted the counts of %s as %s on %s; costroid receipt off stops this\n", stated.sessions(), state.Account, place)
	}
	return nil
}

// ask is everything a person agrees to: the comment, who reads it, as whom
// it goes up, when, and what is written on their machine.
func ask(state gitHubState, scope receipts.Scope, stated countedSessions, counting error, todo receiptPlan, asked bool) string {
	var text strings.Builder
	text.WriteString("costroid receipt on posts the token counts of your own Claude Code sessions with\neach push, as one comment on your own pull request, which later pushes edit.\n\n")
	mine := state.mine()
	switch {
	case counting != nil:
		fmt.Fprintf(&text, "Nothing is posted now: %s.\nThe comment holds "+fieldsHeld+"\n\n", firstLineOf(counting.Error()))
	case len(mine) == 0:
		fmt.Fprintf(&text, "Nothing is posted now: %s.\nFrom a push of today it would read:\n\n%s\n", noPull(state, scope.Branch), stated.body)
	default:
		urls := make([]string, len(mine))
		for index, pull := range mine {
			urls[index] = pull.URL
		}
		fmt.Fprintf(&text, "This goes up now, on %s:\n\n%s\n", strings.Join(urls, " and "), stated.body)
	}
	fmt.Fprintf(&text, "Who can read it:  "+readers[width(state.Visibility)].who+"\n", state.Repository.name)
	fmt.Fprintf(&text, "Posted as:        %s, through your own gh\n\n", state.Account)
	text.WriteString("Your yes writes:\n")
	for _, change := range todo.changes {
		fmt.Fprintf(&text, "  %s\n    %s\n", change.path, change.what)
	}
	for _, left := range todo.byHand {
		fmt.Fprintf(&text, "\nLeft to you: %s\n", left)
	}
	if !asked {
		text.WriteString("\nNo workflow in this working tree asks for receipts, so no report reads the\ncomment yet. costroid init github --receipts adds that:\nhttps://docs.costroid.com/receipt#turn-it-on\n")
	}
	text.WriteString("\ncostroid receipt off stops this and removes what it wrote. Comments already posted\nstay until you delete them. git push --no-verify skips one push.\nThe yes ends when the account, the repository or the fields change, or when more\npeople can read it.\n\nType yes to agree, or anything else to leave everything as it is: ")
	return text.String()
}

// offCommand removes what receipt on wrote and names the comments it leaves.
func (m receiptMachine) offCommand(args []string, stdout, stderr io.Writer) int {
	code, run := m.subcommand("off", args, stdout, stderr)
	if !run {
		return code
	}
	repo, err := m.repository()
	if err != nil {
		return cli.Fail(stderr, err)
	}
	where, err := openClone(repo.root)
	if err != nil {
		return cli.Fail(stderr, err)
	}
	agreed, was := readAgreement(repo.root)
	removed, err := where.remove()
	for _, path := range removed {
		cli.Say(stderr, "costroid: removed what receipt on wrote in %s\n", path)
	}
	if err != nil {
		return cli.Fail(stderr, err)
	}
	if !was {
		cli.Say(stderr, "costroid: receipts are off in this clone\n")
		return 0
	}
	cli.Say(stderr, "costroid: receipts are off in this clone, and the comments posted stay until you delete them\n")
	ctx, cancel := context.WithTimeout(context.Background(), receiptPatience)
	defer cancel()
	links, err := m.everyReceipt(ctx, agreed)
	if err != nil {
		cli.Say(stderr, "costroid: the comments could not be listed: %s. Each opens with %s on a pull request of yours in %s\n", firstLineOf(cli.Plain(err)), receipts.Marker, agreed.repository)
		return 0
	}
	for _, link := range links {
		fmt.Fprintln(stdout, link)
	}
	return 0
}

// repository is find with the lines receipt prints for a directory outside
// any.
func (m receiptMachine) repository() (repository, error) {
	repo, err := m.find()
	switch {
	case errors.Is(err, errNoRepository):
		return repo, errReceiptNoRepo
	case errors.Is(err, errNoGit):
		return repo, errReceiptNoGit
	}
	return repo, err
}

// remove takes out what receipt on wrote, wherever it stands, and answers
// the files it changed.
func (c clone) remove() ([]string, error) {
	var removed []string
	config := filepath.Join(c.common, "config")
	for _, section := range []string{agreementSection, hookSection} {
		if !c.holds(section) {
			continue
		}
		if err := c.config("--remove-section", section); err != nil {
			return removed, err
		}
		if !slices.Contains(removed, config) {
			removed = append(removed, config)
		}
	}
	if c.ownHook() {
		if err := os.Remove(c.hookPath()); err != nil {
			return removed, err
		}
		removed = append(removed, c.hookPath())
	}
	settings := filepath.Join(c.main, filepath.FromSlash(claudeSettings))
	held, err := readUnder(c.main, claudeSettings)
	if err == nil {
		left, found, err := removeClaudeHook(held)
		switch {
		case err != nil || !found:
		case left == nil:
			if err := os.Remove(settings); err != nil {
				return removed, err
			}
			// The directory goes too when receipt on made it, which is when
			// nothing else is in it.
			_ = os.Remove(filepath.Dir(settings))
			removed = append(removed, settings)
		default:
			if err := writeUnder(c.main, claudeSettings, left); err != nil {
				return removed, err
			}
			removed = append(removed, settings)
		}
	}
	// The line stays while the file it hides does.
	if _, err := os.Lstat(settings); !errors.Is(err, os.ErrNotExist) {
		return removed, nil
	}
	excluded, err := os.ReadFile(c.excludePath())
	if err != nil || !bytes.Contains(excluded, []byte(excludeLines)) {
		return removed, nil
	}
	if err := os.WriteFile(c.excludePath(), bytes.ReplaceAll(excluded, []byte(excludeLines), nil), 0o644); err != nil {
		return removed, err
	}
	return append(removed, c.excludePath()), nil
}

const everyQuery = `query($find: String!) {
  search(query: $find, type: ISSUE, first: 50) {
    nodes { ... on PullRequest { comments(last: 100) { nodes { url body viewerDidAuthor } } } }
  }
}`

// everyReceipt lists the receipts the account posted on its 50 pull requests
// of the repository that changed last.
func (m receiptMachine) everyReceipt(ctx context.Context, agreed agreement) ([]string, error) {
	var answer struct {
		Search struct {
			Nodes []struct {
				Comments struct {
					Nodes []postedReceipt `json:"nodes"`
				} `json:"comments"`
			} `json:"nodes"`
		} `json:"search"`
	}
	find := fmt.Sprintf("repo:%s is:pr author:%s commenter:%s sort:updated-desc", agreed.repository.name, agreed.account, agreed.account)
	if err := m.graphQL(ctx, agreed.repository.host, everyQuery, map[string]string{"find": find}, &answer); err != nil {
		return nil, err
	}
	var links []string
	for _, pull := range answer.Search.Nodes {
		for _, comment := range pull.Comments.Nodes {
			if comment.Mine && strings.HasPrefix(comment.Body, receipts.Marker) {
				links = append(links, comment.URL)
			}
		}
	}
	return links, nil
}

// statusCommand says whether receipts are on in the clone, what receipt on
// wrote and where, and links the receipt on the branch's pull request.
func (m receiptMachine) statusCommand(args []string, stdout, stderr io.Writer) int {
	code, run := m.subcommand("status", args, stdout, stderr)
	if !run {
		return code
	}
	repo, err := m.repository()
	if err != nil {
		return cli.Fail(stderr, err)
	}
	where, err := openClone(repo.root)
	if err != nil {
		return cli.Fail(stderr, err)
	}
	agreed, on := readAgreement(repo.root)
	if on {
		fmt.Fprintf(stdout, "Receipts are on in this clone for %s.\n", agreed)
	} else {
		fmt.Fprintln(stdout, "Receipts are off in this clone: nobody said yes. costroid receipt on asks.")
	}
	for _, line := range where.written() {
		fmt.Fprintln(stdout, line)
	}
	if !on {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), receiptPatience)
	defer cancel()
	said, err := m.standing(ctx, repo, agreed)
	if err != nil {
		said = "Nothing is posted with a push now: " + firstLineOf(cli.Plain(err)) + "."
		if errors.As(err, new(yesEnded)) {
			said = "Your yes has ended: " + err.Error() + ". Run costroid receipt on to agree again."
		}
	}
	fmt.Fprintln(stdout, said)
	return 0
}

// written says what of receipt on's stands on the machine, one line each.
func (c clone) written() []string {
	var lines []string
	config := filepath.Join(c.common, "config")
	if c.holds(agreementSection) {
		lines = append(lines, config+" holds your yes.")
	}
	switch {
	case c.holds(hookSection) && configuresHooks(c.root):
		lines = append(lines, config+" holds the pre-push hook.")
	case c.holds(hookSection):
		lines = append(lines, config+" holds the pre-push hook, and this Git is older than 2.54 and does not run it. Run costroid receipt on again.")
	case c.ownHook():
		lines = append(lines, c.hookPath()+" is the pre-push hook.")
	default:
		lines = append(lines, "receipt on wrote no pre-push hook here.")
	}
	settings := filepath.Join(c.main, filepath.FromSlash(claudeSettings))
	if held, err := readUnder(c.main, claudeSettings); err == nil {
		if _, found, err := removeClaudeHook(held); err == nil && found {
			lines = append(lines, settings+" holds the Claude Code hook that runs after gh pr create.")
		}
	}
	return lines
}

// standing is what a push of the checked-out branch would find now.
func (m receiptMachine) standing(ctx context.Context, repo repository, agreed agreement) (string, error) {
	scope, err := receiptScope(m.find, m.now())
	if err != nil {
		return "", err
	}
	_, address, err := remoteAddress(repo.root)
	if err != nil {
		return "", err
	}
	target, ok := parseRepository(address)
	if !ok || !strings.EqualFold(target.host, agreed.repository.host) {
		return "", yesEnded{fmt.Sprintf("it is for %s, and the remote is on another host", agreed.repository)}
	}
	state, err := m.state(ctx, target, scope.Branch)
	if err != nil {
		return "", err
	}
	if err := agreed.covers(state); err != nil {
		return "", err
	}
	mine := state.mine()
	if len(mine) == 0 {
		return "", noPull(state, scope.Branch)
	}
	var lines []string
	for _, pull := range mine {
		comment, found, err := m.posted(ctx, target.host, pull)
		switch {
		case err != nil:
			return "", err
		case found:
			lines = append(lines, "The receipt on this branch's pull request: "+comment.URL)
		default:
			lines = append(lines, "No receipt is on "+pull.URL+" yet: the next push posts one.")
		}
	}
	return strings.Join(lines, "\n"), nil
}
