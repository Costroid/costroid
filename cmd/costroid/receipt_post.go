package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	receipts "github.com/Costroid/costroid/internal/receipt"
	"github.com/Costroid/costroid/internal/vcs"
)

const (
	// receiptWait is the most time receipt post takes of a push, and
	// receiptPatience what the subcommands a person waits on give GitHub.
	receiptWait     = 5 * time.Second
	receiptPatience = 15 * time.Second
	// commentPages is how many pages of a pull request's comments are read
	// for the receipt to edit, the newest first, 100 on a page.
	commentPages = 10
)

// receiptMachine is the developer's machine as the subcommands of receipt
// reach it.
type receiptMachine struct {
	getenv func(string) string
	now    func() time.Time
	find   locate
	// attended reports whether a person is at a terminal, to read what they
	// are asked and to answer it.
	attended func() bool
	// input is standard input: the person's answer to receipt on, or what
	// Git or Claude Code tells its hook.
	input io.Reader
	// run runs gh with stdin and returns its stdout. gh holds the person's
	// own sign-in, and costroid never reads it.
	run func(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error)
	// executable is this program, as a hook can name it later.
	executable func() (string, error)
	wait       time.Duration
}

func thisMachine() receiptMachine {
	return receiptMachine{
		getenv:     os.Getenv,
		now:        time.Now,
		find:       locateRepository,
		attended:   func() bool { return cli.Terminal(os.Stdin) && cli.Terminal(os.Stderr) },
		input:      os.Stdin,
		run:        runGH,
		executable: hookExecutable,
		wait:       receiptWait,
	}
}

var errNoGH = errors.New("gh is not on PATH")

// runGH runs gh, which is never to ask a question: a hook has nobody to
// answer it.
func runGH(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, name, args...)
	command.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1")
	command.Stdin = bytes.NewReader(stdin)
	// A program gh started may hold the output open after gh is killed.
	command.WaitDelay = time.Second
	out, err := command.Output()
	var exit *exec.ExitError
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return nil, errNoGH
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case errors.As(err, &exit):
		return nil, fmt.Errorf("gh exited %d: %s", exit.ExitCode(), strings.TrimPrefix(firstLineOf(string(exit.Stderr)), "gh: "))
	}
	return out, err
}

// gitHubRepository is a repository on GitHub, as a remote's address names it.
type gitHubRepository struct{ host, name string }

func (r gitHubRepository) String() string { return r.host + "/" + r.name }

func (r gitHubRepository) is(other gitHubRepository) bool {
	return strings.EqualFold(r.host, other.host) && strings.EqualFold(r.name, other.name)
}

var (
	repositoryName = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)
	hostName       = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)
)

// parseRepository reads a remote's address, as a URL or in the user@host:path
// form.
func parseRepository(address string) (gitHubRepository, bool) {
	path := ""
	if parsed, err := url.Parse(address); err == nil && parsed.Host != "" {
		path = parsed.Path
	} else if _, after, found := strings.Cut(address, ":"); found {
		path = after
	}
	host := remoteServer(address)
	// GitHub answers SSH on port 443 under another name.
	if host == "ssh.github.com" || host == "www.github.com" {
		host = "github.com"
	}
	name := strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	if !hostName.MatchString(host) || !repositoryName.MatchString(name) || onAzure(address) {
		return gitHubRepository{}, false
	}
	return gitHubRepository{host: host, name: name}, true
}

// gitHubState is what GitHub answers about a repository, the account gh is
// signed in as, and the branch's open pull requests.
type gitHubState struct {
	Account    string
	Repository gitHubRepository
	// Visibility is public, internal or private.
	Visibility string
	// Parent is the repository this one is a fork of, empty for no fork.
	Parent string
	Pulls  []openPull
}

type openPull struct {
	ID     string `json:"id"`
	Number int    `json:"number"`
	URL    string `json:"url"`
	Fork   bool   `json:"isCrossRepository"`
	Author struct {
		Login string `json:"login"`
	} `json:"author"`
}

// mine are the open pull requests that account opened from a branch of the
// repository itself, the ones a report reads a receipt on.
func (s gitHubState) mine() []openPull {
	return slices.DeleteFunc(slices.Clone(s.Pulls), func(pull openPull) bool {
		return pull.Fork || !strings.EqualFold(pull.Author.Login, s.Account)
	})
}

const stateQuery = `query($owner: String!, $name: String!, $branch: String!) {
  viewer { login }
  repository(owner: $owner, name: $name) {
    nameWithOwner visibility parent { nameWithOwner }
    pullRequests(headRefName: $branch, states: OPEN, first: 100) {
      nodes { id number url isCrossRepository author { login } }
    }
  }
}`

// graphQL asks GitHub one question through gh.
func (m receiptMachine) graphQL(ctx context.Context, host, query string, variables map[string]string, answer any) error {
	question, err := json.Marshal(map[string]any{"query": query, "variables": variables})
	if err != nil {
		return err
	}
	out, err := m.run(ctx, question, "gh", "api", "graphql", "--hostname", host, "--input", "-")
	if err != nil {
		return err
	}
	if err := json.Unmarshal(out, &struct {
		Data any `json:"data"`
	}{answer}); err != nil {
		return fmt.Errorf("read what gh printed: %w", err)
	}
	return nil
}

func (m receiptMachine) state(ctx context.Context, repo gitHubRepository, branch string) (gitHubState, error) {
	owner, name, _ := strings.Cut(repo.name, "/")
	var answer struct {
		Viewer struct {
			Login string `json:"login"`
		} `json:"viewer"`
		Repository *struct {
			Name       string `json:"nameWithOwner"`
			Visibility string `json:"visibility"`
			Parent     struct {
				Name string `json:"nameWithOwner"`
			} `json:"parent"`
			Pulls struct {
				Nodes []openPull `json:"nodes"`
			} `json:"pullRequests"`
		} `json:"repository"`
	}
	if err := m.graphQL(ctx, repo.host, stateQuery, map[string]string{"owner": owner, "name": name, "branch": branch}, &answer); err != nil {
		return gitHubState{}, err
	}
	found := answer.Repository
	if answer.Viewer.Login == "" || found == nil || !repositoryName.MatchString(found.Name) {
		return gitHubState{}, errors.New("GitHub named no account or no repository")
	}
	return gitHubState{
		Account:    answer.Viewer.Login,
		Repository: gitHubRepository{host: repo.host, name: found.Name},
		Visibility: strings.ToLower(found.Visibility),
		Parent:     found.Parent.Name,
		Pulls:      found.Pulls.Nodes,
	}, nil
}

// postedReceipt is the comment a push edits.
type postedReceipt struct {
	ID   string `json:"id"`
	URL  string `json:"url"`
	Body string `json:"body"`
	Mine bool   `json:"viewerDidAuthor"`
}

const commentsQuery = `query($pull: ID!, $before: String) {
  node(id: $pull) { ... on PullRequest {
    comments(last: 100, before: $before) {
      pageInfo { hasPreviousPage startCursor }
      nodes { id url body viewerDidAuthor }
    }
  } }
}`

// posted is the newest receipt the account posted on the pull request, which
// is the one a report reads, and false when there is none.
func (m receiptMachine) posted(ctx context.Context, host string, pull openPull) (postedReceipt, bool, error) {
	variables := map[string]string{"pull": pull.ID}
	for range commentPages {
		var answer struct {
			Node struct {
				Comments struct {
					Page struct {
						More  bool   `json:"hasPreviousPage"`
						Start string `json:"startCursor"`
					} `json:"pageInfo"`
					Nodes []postedReceipt `json:"nodes"`
				} `json:"comments"`
			} `json:"node"`
		}
		if err := m.graphQL(ctx, host, commentsQuery, variables, &answer); err != nil {
			return postedReceipt{}, false, err
		}
		for _, comment := range slices.Backward(answer.Node.Comments.Nodes) {
			if comment.Mine && strings.HasPrefix(comment.Body, receipts.Marker) {
				return comment, true, nil
			}
		}
		if !answer.Node.Comments.Page.More {
			break
		}
		variables["before"] = answer.Node.Comments.Page.Start
	}
	return postedReceipt{}, false, nil
}

const (
	addQuery = `mutation($pull: ID!, $body: String!) {
  addComment(input: {subjectId: $pull, body: $body}) { commentEdge { node { url } } }
}`
	editQuery = `mutation($comment: ID!, $body: String!) {
  updateIssueComment(input: {id: $comment, body: $body}) { issueComment { url } }
}`
)

// place writes body as the one receipt on the pull request, over the newest
// one the account posted when it posted any, and answers its address.
func (m receiptMachine) place(ctx context.Context, host string, pull openPull, body string) (string, error) {
	old, found, err := m.posted(ctx, host, pull)
	if err != nil {
		return "", err
	}
	if found {
		return old.URL, m.graphQL(ctx, host, editQuery, map[string]string{"comment": old.ID, "body": body}, &struct{}{})
	}
	var answer struct {
		Added struct {
			Edge struct {
				Node struct {
					URL string `json:"url"`
				} `json:"node"`
			} `json:"commentEdge"`
		} `json:"addComment"`
	}
	err = m.graphQL(ctx, host, addQuery, map[string]string{"pull": pull.ID, "body": body}, &answer)
	return answer.Added.Edge.Node.URL, err
}

// countedSessions is a receipt, its comment and what it was counted from.
type countedSessions struct {
	scope   receipts.Scope
	receipt receipts.Receipt
	body    string
}

func (c countedSessions) sessions() string {
	ids := map[string]bool{}
	for _, session := range c.receipt.Sessions {
		ids[session.SessionID] = true
	}
	return fmt.Sprintf("%d Claude Code %s", len(ids), plural("session", len(ids)))
}

// pushed is one push, as Git's pre-push hook tells it, the zero value for a
// post no push started.
type pushed struct {
	address string
	// refs are the branches the push moves, by name, each with the commit it
	// moves it to.
	refs map[string]string
}

// readPushedRefs reads what Git gives a pre-push hook on standard input: one line
// for each ref, as the local ref, its commit, the remote ref and its commit.
// A deleted branch has no commit, and is left out.
func readPushedRefs(address string, input io.Reader) (pushed, error) {
	push := pushed{address: address, refs: map[string]string{}}
	lines := bufio.NewScanner(input)
	for lines.Scan() {
		fields := strings.Fields(lines.Text())
		if len(fields) != 4 {
			continue
		}
		branch, isBranch := strings.CutPrefix(fields[2], "refs/heads/")
		if isBranch && vcs.IsCommit(fields[1]) && strings.Trim(fields[1], "0") != "" {
			push.refs[branch] = fields[1]
		}
	}
	return push, lines.Err()
}

var (
	// errNothingToSay ends a post that has nothing to do with receipts, such
	// as a push that leaves the branch checked out where it was.
	errNothingToSay = errors.New("nothing to say")
	// errNoYes ends a post in a clone nobody turned receipts on in. A hook
	// says nothing of it: a team may share one with people who never did.
	errNoYes = errors.New("nobody said yes in this clone, which costroid receipt on asks for")
)

// yesEnded is why a person's yes no longer covers a post.
type yesEnded struct{ why string }

func (e yesEnded) Error() string { return e.why }

// post brings the receipt on the person's own pull request up to date, and
// answers what it posted and where. It reads .git/config, the branch and
// Claude Code's session files, and no file of the working tree.
func (m receiptMachine) post(ctx context.Context, push *pushed) (string, error) {
	repo, err := m.find()
	if err != nil {
		return "", err
	}
	agreed, ok := readAgreement(repo.root)
	if !ok {
		return "", errNoYes
	}
	scope, err := receiptScope(m.find, m.now())
	if err != nil {
		return "", err
	}
	_, address, err := remoteAddress(repo.root)
	if err != nil {
		return "", err
	}
	target, onHost := parseRepository(address)
	if push != nil {
		head, moved := push.refs[scope.Branch]
		if !moved {
			return "", errNothingToSay
		}
		scope.Head = head
		to, _ := parseRepository(push.address)
		if target.is(agreed.repository) && !to.is(target) {
			return "", fmt.Errorf("this push goes to another repository than %s, which your yes is for", agreed.repository)
		}
		target = to
	}
	if !onHost || !strings.EqualFold(target.host, agreed.repository.host) {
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
	stated, err := m.count(scope)
	if err != nil {
		return "", err
	}
	var places []string
	for _, pull := range mine {
		place, err := m.place(ctx, target.host, pull, stated.body)
		if err != nil {
			return "", err
		}
		places = append(places, place)
	}
	return fmt.Sprintf("posted the counts of %s as %s on %s", stated.sessions(), state.Account, strings.Join(places, " and ")), nil
}

// noPull says why no open pull request of the branch takes a receipt.
func noPull(state gitHubState, branch string) error {
	own := slices.IndexFunc(state.Pulls, func(pull openPull) bool { return !pull.Fork })
	switch {
	case own >= 0:
		return fmt.Errorf("%s is another account's pull request, and a report reads its author's receipt alone", state.Pulls[own].URL)
	case state.Parent != "":
		return fmt.Errorf("no pull request in %s is open for %s, and a report in %s reads no receipt on a fork's", state.Repository.name, branch, state.Parent)
	}
	return fmt.Errorf("no pull request is open for %s yet", branch)
}

// count reads the sessions of scope's branch into the comment that states
// them.
func (m receiptMachine) count(scope receipts.Scope) (countedSessions, error) {
	config, err := claudeConfig(m.getenv)
	if err != nil {
		return countedSessions{}, err
	}
	found, err := readSessions(config, scope)
	if err != nil {
		return countedSessions{}, err
	}
	stated, _, err := receipts.Collect(found, scope)
	if errors.Is(err, receipts.ErrNoSessions) {
		return countedSessions{}, noSessions(scope)
	}
	if err != nil {
		return countedSessions{}, err
	}
	body, err := stated.Body()
	return countedSessions{scope: scope, receipt: stated, body: body}, err
}

// claudeCodeInput is what a Claude Code hook reads on standard input, as far
// as post needs it: where the command ran, and which one it was.
type claudeCodeInput struct {
	Dir  string `json:"cwd"`
	Tool struct {
		Command string `json:"command"`
	} `json:"tool_input"`
}

// postCommand never fails a push: whatever stops it is one line on standard
// error, it takes no longer than wait, and it exits 0.
func (m receiptMachine) postCommand(args []string, stdout, stderr io.Writer) int {
	set := flag.NewFlagSet("receipt post", flag.ContinueOnError)
	claudeCode := set.Bool("claude-code", false, "")
	err := parseFlags(set, args, receiptHelp, stdout, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err == nil && set.NArg() != 0 && (set.NArg() != 2 || *claudeCode) {
		err = errors.New("receipt post takes no argument, or the remote's name and address as Git gives them to a pre-push hook")
	}
	if err != nil {
		return cli.Fail(stderr, cli.Mistaken("receipt", err))
	}
	if inCI(m.getenv) {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), m.wait)
	defer cancel()
	type outcome struct {
		said string
		err  error
	}
	done := make(chan outcome, 1)
	go func() {
		said, err := m.postFor(ctx, *claudeCode, set.Args())
		done <- outcome{said, err}
	}()
	var ended outcome
	select {
	case ended = <-done:
	case <-ctx.Done():
		ended.err = ctx.Err()
	}
	say := func(warning bool, line string) {
		switch {
		case *claudeCode:
			// Claude Code shows the person this field, and no line of a
			// hook's standard error.
			_ = json.NewEncoder(stdout).Encode(map[string]string{"systemMessage": line})
		case warning:
			fmt.Fprintln(stderr, line)
		default:
			cli.Say(stderr, "%s\n", line)
		}
	}
	switch no := new(yesEnded); {
	case ended.err == nil:
		say(false, fmt.Sprintf("costroid: %s; costroid receipt off stops this", ended.said))
	case errors.Is(ended.err, errNothingToSay):
	case errors.As(ended.err, no):
		say(true, fmt.Sprintf("costroid: warning: no receipt posted, because your yes has ended: %s. Run costroid receipt on to agree again, or costroid receipt off", no.why))
	case errors.Is(ended.err, context.DeadlineExceeded):
		say(false, fmt.Sprintf("costroid: receipt post stopped after %s, so this push may have posted no receipt", m.wait))
	default:
		say(false, fmt.Sprintf("costroid: no receipt posted: %s", firstLineOf(cli.Plain(ended.err))))
	}
	return 0
}

// postFor reads what started the post, then posts.
func (m receiptMachine) postFor(ctx context.Context, claudeCode bool, args []string) (said string, err error) {
	if claudeCode || len(args) == 2 {
		defer func() {
			if errors.Is(err, errNoYes) {
				err = errNothingToSay
			}
		}()
	}
	if len(args) == 2 {
		push, err := readPushedRefs(args[1], m.input)
		if err != nil {
			return "", err
		}
		return m.post(ctx, &push)
	}
	if claudeCode {
		var hook claudeCodeInput
		// A command Claude Code cannot split starts the hook whatever it is.
		if json.NewDecoder(m.input).Decode(&hook) != nil || !strings.Contains(hook.Tool.Command, "gh pr create") {
			return "", errNothingToSay
		}
		if filepath.IsAbs(hook.Dir) {
			m.find = func() (repository, error) { return locateIn(hook.Dir) }
		}
	}
	return m.post(ctx, nil)
}
