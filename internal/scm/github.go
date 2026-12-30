package scm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Costroid/costroid/internal/vcs"
)

const (
	// DefaultAPI is github.com's API root.
	DefaultAPI = "https://api.github.com"

	apiVersion      = "2022-11-28"
	requestTimeout  = 10 * time.Second
	maxResponse     = 16 << 20
	commentsPerPage = 100
	// maxCommentPages bounds the search for the sticky comment at 3,000.
	maxCommentPages = 30
	commitsPerPage  = 100
	// maxCommitPages bounds the walk for a file's first commit at 1,000.
	maxCommitPages = 10
	pullsPerPage   = 100
	// maxPullPages bounds a list of pull requests at 1,000.
	maxPullPages = 10
	// maxPullCommits is the most commits GitHub lists for a pull request.
	maxPullCommits   = 250
	checkRunsPerPage = 100
	// maxCheckRunPages bounds a commit's list of check runs of one name at 300.
	maxCheckRunPages = 3
	reviewsPerPage   = 100
	// maxReviewPages bounds a pull request's list of reviews at 1,000.
	maxReviewPages = 10
	// actionsApp is GitHub Actions' App, and actionsLogin the account its own
	// token posts as.
	actionsApp   = "github-actions"
	actionsLogin = actionsApp + botSuffix
	// botSuffix ends the login of a GitHub App's account. A person's login
	// cannot hold a bracket.
	botSuffix = "[bot]"
)

var (
	repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}/[A-Za-z0-9_.-]{1,100}$`)
	appSlugPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,99}$`)
)

// TokenSource supplies the bearer token of each request.
type TokenSource interface {
	Token(ctx context.Context) (string, error)
}

// StaticToken is a token CI hands the process.
type StaticToken string

// Token returns the token.
func (t StaticToken) Token(context.Context) (string, error) {
	return string(t), nil
}

// GitHubOptions configures a GitHub adapter.
type GitHubOptions struct {
	// API is the API root, DefaultAPI when empty.
	API string
	// Repository is owner/name.
	Repository string
	Tokens     TokenSource
	// Client makes the requests, under this package's timeout and redirect
	// rule. Required, so that a service can pass one bound by its allowlist.
	Client *http.Client
	// Limits and Installation apply the App's write limits. A token from CI
	// has neither.
	Limits       *Limiter
	Installation int64
	// AnyAccount says the token need not be GitHub Actions' own or an App's.
	// The account it posts as is then asked for, and a refused check is
	// ErrNoCheck, because GitHub takes one from an App alone.
	AnyAccount bool
}

// GitHub is the Host for one repository.
type GitHub struct {
	api          string
	repository   string
	tokens       TokenSource
	limits       *Limiter
	installation int64
	client       *http.Client
	anyAccount   bool

	mu sync.Mutex
	// login is the account the token posts as: GitHub Actions' until a check
	// run's answer names another App, and empty while it is not known.
	login string
}

// NewGitHub returns the adapter. The token never travels over plain HTTP,
// except to a loopback address.
func NewGitHub(options GitHubOptions) (*GitHub, error) {
	if !repositoryPattern.MatchString(options.Repository) {
		return nil, errors.New("scm: repository is not owner/name")
	}
	root := options.API
	if root == "" {
		root = DefaultAPI
	}
	if err := CheckRoot(root); err != nil {
		return nil, err
	}
	if options.Client == nil {
		return nil, errNoClient
	}
	login := actionsLogin
	if options.AnyAccount {
		login = ""
	}
	return &GitHub{
		api:          strings.TrimRight(root, "/"),
		repository:   options.Repository,
		tokens:       options.Tokens,
		limits:       options.Limits,
		installation: options.Installation,
		client:       bounded(options.Client),
		login:        login,
		anyAccount:   options.AnyAccount,
	}, nil
}

var errNoClient = errors.New("scm: no HTTP client")

// bounded copies a caller's client under this package's rules: a timeout, and
// a redirect that comes back as an answer, so a token never follows one.
func bounded(client *http.Client) *http.Client {
	copied := *client
	copied.Timeout = requestTimeout
	copied.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &copied
}

// CheckRoot refuses an API root that is neither https nor http on a loopback
// address, so a token is never sent in the clear to another machine.
func CheckRoot(root string) error {
	parsed, err := url.Parse(root)
	if err != nil {
		return fmt.Errorf("scm: API root: %w", err)
	}
	if parsed.Scheme == "https" {
		return nil
	}
	if parsed.Scheme == "http" {
		if ip := net.ParseIP(parsed.Hostname()); ip != nil && ip.IsLoopback() {
			return nil
		}
	}
	return errors.New("scm: API root must be https")
}

func (g *GitHub) repo(suffix string) string {
	return "/repos/" + g.repository + suffix
}

func (g *GitHub) do(ctx context.Context, method, path string, in, out any) error {
	if g.limits != nil {
		release, err := g.limits.Admit(g.installation, method != http.MethodGet)
		if err != nil {
			return err
		}
		defer release()
	}
	token, err := g.tokens.Token(ctx)
	if err != nil {
		return err
	}
	return send(ctx, g.client, method, g.api, path, "Bearer "+token, in, out)
}

// send makes one request to GitHub.
func send(ctx context.Context, client *http.Client, method, root, path, authorization string, in, out any) error {
	return exchange(ctx, client, method, root, path, map[string]string{
		"Authorization":        authorization,
		"Accept":               "application/vnd.github+json",
		"X-GitHub-Api-Version": apiVersion,
	}, in, out)
}

// gatewayPause is the wait before a request a gateway dropped is sent again.
const gatewayPause = 500 * time.Millisecond

// gatewayFailed reports a 502, 503 or 504: a proxy in front of the host
// answered, not the host, and the next request usually passes.
func gatewayFailed(err error) bool {
	refused := new(StatusError)
	return errors.As(err, &refused) && refused.RetryAfter == 0 &&
		(refused.Status == http.StatusBadGateway || refused.Status == http.StatusServiceUnavailable || refused.Status == http.StatusGatewayTimeout)
}

// twice makes a request, and makes it once more after a gateway's failure. It
// is for a request that may reach the host twice: a read, or a check run,
// whose newest of one name and commit counts.
func twice(ctx context.Context, once func() error) error {
	err := once()
	if !gatewayFailed(err) {
		return err
	}
	select {
	case <-ctx.Done():
		return err
	case <-time.After(gatewayPause):
	}
	return once()
}

// exchange makes one request with the host's own headers, a read once more
// when a gateway dropped it. Its errors name the method and the path, never
// the credential.
func exchange(ctx context.Context, client *http.Client, method, root, path string, headers map[string]string, in, out any) error {
	once := func() error { return exchangeOnce(ctx, client, method, root, path, headers, in, out) }
	if method != http.MethodGet {
		return once()
	}
	return twice(ctx, once)
}

func exchangeOnce(ctx context.Context, client *http.Client, method, root, path string, headers map[string]string, in, out any) error {
	var body io.Reader
	if in != nil {
		encoded, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("scm: encode %s %s: %w", method, path, err)
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, root+path, body)
	if err != nil {
		return fmt.Errorf("scm: build %s %s: %w", method, path, err)
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	request.Header.Set("User-Agent", "costroid")
	if in != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("scm: %s %s: %w", method, path, unwrapURL(err))
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return &StatusError{Method: method, Path: path, Status: response.StatusCode, RetryAfter: retryAfter(response)}
	}
	if dated, ok := out.(*datedAnswer); ok {
		dated.date, _ = http.ParseTime(response.Header.Get("Date"))
		out = dated.body
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxResponse)).Decode(out); err != nil {
		return fmt.Errorf("scm: read %s %s: %w", method, path, err)
	}
	return nil
}

// datedAnswer decodes an answer into body and keeps the instant its Date
// header states, GitHub's own clock, zero when the header is absent or is no
// HTTP date.
type datedAnswer struct {
	body any
	date time.Time
}

func unwrapURL(err error) error {
	var wrapped *url.Error
	if errors.As(err, &wrapped) {
		return wrapped.Err
	}
	return err
}

func retryAfter(response *http.Response) time.Duration {
	seconds, err := strconv.Atoi(response.Header.Get("Retry-After"))
	if err != nil || seconds < 0 {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

type checkOutput struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Text    string `json:"text"`
}

// PostCheck creates the check run and returns its id. Only a GitHub App can
// create one, and the answer names that App, so the adapter takes the App's
// account as the token's own from then on.
func (g *GitHub) PostCheck(ctx context.Context, check CheckRun) (int64, error) {
	request := struct {
		Name        string      `json:"name"`
		HeadSHA     string      `json:"head_sha"`
		Status      string      `json:"status"`
		Conclusion  string      `json:"conclusion"`
		CompletedAt string      `json:"completed_at"`
		Output      checkOutput `json:"output"`
	}{
		Name:        check.Name,
		HeadSHA:     check.HeadSHA,
		Status:      "completed",
		Conclusion:  check.Conclusion,
		CompletedAt: check.Completed.UTC().Format(time.RFC3339),
		Output:      checkOutput{Title: check.Title, Summary: check.Summary, Text: check.Text},
	}
	var created struct {
		ID  int64 `json:"id"`
		App *struct {
			Slug string `json:"slug"`
		} `json:"app"`
	}
	err := twice(ctx, func() error { return g.do(ctx, http.MethodPost, g.repo("/check-runs"), request, &created) })
	if refused := new(StatusError); g.anyAccount && errors.As(err, &refused) && refused.Status == http.StatusForbidden {
		return 0, ErrNoCheck
	}
	if err != nil {
		return 0, err
	}
	if created.App != nil && appSlugPattern.MatchString(created.App.Slug) {
		g.mu.Lock()
		g.login = created.App.Slug + botSuffix
		g.mu.Unlock()
	}
	return created.ID, nil
}

// UpdateCheck rewrites the output of a check run this token created. The
// conclusion stays as it was posted.
func (g *GitHub) UpdateCheck(ctx context.Context, id int64, check CheckRun) error {
	request := struct {
		Output checkOutput `json:"output"`
	}{Output: checkOutput{Title: check.Title, Summary: check.Summary, Text: check.Text}}
	return g.do(ctx, http.MethodPatch, g.repo(fmt.Sprintf("/check-runs/%d", id)), request, nil)
}

type issueComment struct {
	ID int64 `json:"id"`
	// Node is the comment's id in GitHub's GraphQL API.
	Node string `json:"node_id"`
	Body string `json:"body"`
	// CreatedAt and UpdatedAt are kept as the host wrote them, so a value
	// that is no time costs only the comment that holds it.
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
}

// UpsertComment edits the sticky comment in place. Only a comment the token's
// own account wrote qualifies, so neither a person nor another App that
// writes the marker into its own comment can have it rewritten.
func (g *GitHub) UpsertComment(ctx context.Context, pullRequest int, marker, body string) error {
	id, err := g.findComment(ctx, pullRequest, marker)
	if err != nil {
		return err
	}
	content := struct {
		Body string `json:"body"`
	}{Body: body}
	if id == 0 {
		path := g.repo(fmt.Sprintf("/issues/%d/comments", pullRequest))
		return g.do(ctx, http.MethodPost, path, content, nil)
	}
	return g.do(ctx, http.MethodPatch, g.repo(fmt.Sprintf("/issues/comments/%d", id)), content, nil)
}

// HasComment reports whether the token's own account wrote a comment that
// opens with marker, as UpsertComment finds one. It writes nothing.
func (g *GitHub) HasComment(ctx context.Context, pullRequest int, marker string) (bool, error) {
	id, err := g.findComment(ctx, pullRequest, marker)
	return id != 0, err
}

// ReportComments are the bodies of the comments that open with marker and
// that an App wrote, as a workflow's own token does. The App that posted a
// report can be another than the one whose token asks. No person's account ends
// as an App's does, and an App that can write a comment can write the
// description too.
func (g *GitHub) ReportComments(ctx context.Context, pullRequest int, marker string) (bodies []string, err error) {
	err = g.eachComment(ctx, pullRequest, func(comment issueComment) bool {
		if strings.HasPrefix(comment.Body, marker) && strings.HasSuffix(comment.User.Login, botSuffix) {
			bodies = append(bodies, comment.Body)
		}
		return true
	})
	return bodies, err
}

// ownLogin is the account the token posts as.
func (g *GitHub) ownLogin() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.login
}

func (g *GitHub) findComment(ctx context.Context, pullRequest int, marker string) (int64, error) {
	login, err := g.ownAccount(ctx)
	if err != nil {
		return 0, err
	}
	var found int64
	err = g.eachComment(ctx, pullRequest, func(comment issueComment) bool {
		if strings.EqualFold(comment.User.Login, login) && strings.HasPrefix(comment.Body, marker) {
			found = comment.ID
			return false
		}
		return true
	})
	return found, err
}

// eachComment pages through a pull request's comments, oldest first, and
// hands each to visit until visit answers false or the pages end, at
// maxCommentPages.
func (g *GitHub) eachComment(ctx context.Context, pullRequest int, visit func(issueComment) bool) error {
	for page := 1; page <= maxCommentPages; page++ {
		var comments []issueComment
		path := g.repo(fmt.Sprintf("/issues/%d/comments?per_page=%d&page=%d", pullRequest, commentsPerPage, page))
		if err := g.do(ctx, http.MethodGet, path, nil, &comments); err != nil {
			return err
		}
		for _, comment := range comments {
			if !visit(comment) {
				return nil
			}
		}
		if len(comments) < commentsPerPage {
			return nil
		}
	}
	return nil
}

// AuthoredComment is a comment as the host states it: its id, its body, when
// it was created and when it was last changed.
type AuthoredComment struct {
	ID        int64
	Node      string
	Body      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// PullOrigin is who opened a pull request and the branch it comes from, as
// the host states them now. Fork says the branch is in another repository,
// and Bot that the author is an App's account and no person's.
type PullOrigin struct {
	Author string
	Branch string
	Fork   bool
	Bot    bool
}

// PullOrigin reads the pull request's author and head branch.
func (g *GitHub) PullOrigin(ctx context.Context, number int) (PullOrigin, error) {
	var answer struct {
		Head struct {
			Ref  string `json:"ref"`
			Repo *struct {
				FullName string `json:"full_name"`
			} `json:"repo"`
		} `json:"head"`
		User account `json:"user"`
	}
	if err := g.do(ctx, http.MethodGet, g.repo(fmt.Sprintf("/pulls/%d", number)), nil, &answer); err != nil {
		return PullOrigin{}, err
	}
	fork := answer.Head.Repo == nil || !strings.EqualFold(answer.Head.Repo.FullName, g.repository)
	return PullOrigin{Author: answer.User.Login, Branch: answer.Head.Ref, Fork: fork, Bot: answer.User.bot()}, nil
}

// account is an account as GitHub names it. An App's reads the type Bot, and
// one that acts for itself ends its login in [bot] too.
type account struct {
	Login string `json:"login"`
	Type  string `json:"type"`
}

func (a account) bot() bool {
	return a.Type == "Bot" || strings.HasSuffix(a.Login, botSuffix)
}

// AuthorComments lists the comments on the pull request that author posted
// and that open with marker, oldest first. A comment the token's own account
// posted is never one, and neither is an App's, so Costroid's own comment is
// never taken for a person's whatever marker it opens with. A comment whose
// times are not RFC 3339 is left out.
func (g *GitHub) AuthorComments(ctx context.Context, pullRequest int, author, marker string) ([]AuthoredComment, error) {
	own := g.ownLogin()
	if author == "" || strings.HasSuffix(author, botSuffix) || strings.EqualFold(author, own) {
		return nil, nil
	}
	var found []AuthoredComment
	err := g.eachComment(ctx, pullRequest, func(comment issueComment) bool {
		if !strings.EqualFold(comment.User.Login, author) || !strings.HasPrefix(comment.Body, marker) {
			return true
		}
		created, createdErr := time.Parse(time.RFC3339, comment.CreatedAt)
		updated, updatedErr := time.Parse(time.RFC3339, comment.UpdatedAt)
		if createdErr == nil && updatedErr == nil {
			found = append(found, AuthoredComment{ID: comment.ID, Node: comment.Node, Body: comment.Body, CreatedAt: created, UpdatedAt: updated})
		}
		return true
	})
	return found, err
}

type commitEntry struct {
	Commit struct {
		Committer struct {
			Date time.Time `json:"date"`
		} `json:"committer"`
	} `json:"commit"`
}

// FirstCommit returns the committer date of the oldest commit on ref that
// touched path. The commits API lists the newest first, so it pages to the
// end. A ref where no commit touched path is ErrNoCommit.
func (g *GitHub) FirstCommit(ctx context.Context, path, ref string) (time.Time, error) {
	var oldest *commitEntry
	for page := 1; page <= maxCommitPages; page++ {
		query := url.Values{"sha": {ref}, "path": {path}, "per_page": {strconv.Itoa(commitsPerPage)}, "page": {strconv.Itoa(page)}}
		var commits []commitEntry
		if err := g.do(ctx, http.MethodGet, g.repo("/commits?"+query.Encode()), nil, &commits); err != nil {
			return time.Time{}, err
		}
		if len(commits) > 0 {
			oldest = &commits[len(commits)-1]
		}
		if len(commits) < commitsPerPage {
			if oldest == nil {
				return time.Time{}, ErrNoCommit
			}
			if oldest.Commit.Committer.Date.IsZero() {
				return time.Time{}, errors.New("scm: the oldest commit states no date")
			}
			return oldest.Commit.Committer.Date, nil
		}
	}
	return time.Time{}, fmt.Errorf("scm: more than %d commits touched %s", maxCommitPages*commitsPerPage, path)
}

// BranchHead reads the commit at the head of a branch through the git refs
// API. The answer must name the branch's own ref, so a prefix never matches.
func (g *GitHub) BranchHead(ctx context.Context, branch string) (string, error) {
	var ref struct {
		Ref    string `json:"ref"`
		Object struct {
			SHA  string `json:"sha"`
			Type string `json:"type"`
		} `json:"object"`
	}
	segments := strings.Split(branch, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	if err := g.do(ctx, http.MethodGet, g.repo("/git/ref/heads/"+strings.Join(segments, "/")), nil, &ref); err != nil {
		return "", err
	}
	if ref.Ref != "refs/heads/"+branch || ref.Object.Type != "commit" || !vcs.IsCommit(ref.Object.SHA) {
		return "", fmt.Errorf("scm: the answer for branch %s names no commit at its head", branch)
	}
	return ref.Object.SHA, nil
}

// OpenPullsFrom lists the open pull requests whose head is branch in a
// repository owner holds. It asks by branch, not by commit: GitHub's list of a
// commit's pull requests leaves out a fork's.
func (g *GitHub) OpenPullsFrom(ctx context.Context, owner, branch string) ([]OpenPull, error) {
	if owner == "" || branch == "" {
		return nil, errors.New("scm: a head needs an owner and a branch")
	}
	var pulls []OpenPull
	for page := 1; page <= maxPullPages; page++ {
		var answer []struct {
			Number int `json:"number"`
			Head   struct {
				SHA  string `json:"sha"`
				Repo *struct {
					FullName string `json:"full_name"`
				} `json:"repo"`
			} `json:"head"`
		}
		query := url.Values{
			"state": {"open"}, "head": {owner + ":" + branch},
			"per_page": {strconv.Itoa(pullsPerPage)}, "page": {strconv.Itoa(page)},
		}
		if err := g.do(ctx, http.MethodGet, g.repo("/pulls?"+query.Encode()), nil, &answer); err != nil {
			return nil, err
		}
		for _, pull := range answer {
			listed := OpenPull{Number: pull.Number, HeadSHA: pull.Head.SHA}
			if pull.Head.Repo != nil {
				listed.HeadRepository = pull.Head.Repo.FullName
			}
			pulls = append(pulls, listed)
		}
		if len(answer) < pullsPerPage {
			return pulls, nil
		}
	}
	return nil, fmt.Errorf("scm: more than %d open pull requests have the head %q", maxPullPages*pullsPerPage, owner+":"+branch)
}

// ChangedPull is a pull request as the list of a repository's pull requests
// names it. Merged, ClosedAt, MergedAt and MergeCommitSHA are read on a
// closed pull request alone, and the last two on a merged one.
type ChangedPull struct {
	Number int
	// Title is a merged one's.
	Title string
	// Body is a merged one's description, empty when it has none.
	Body string
	// HeadSHA is a merged one's last commit.
	HeadSHA        string
	Merged         bool
	ClosedAt       time.Time
	MergedAt       time.Time
	MergeCommitSHA string
	UpdatedAt      time.Time
}

// ChangedPulls is a list of a repository's pull requests in one state.
// AsOf is the instant the Date header of the list's first answer states, on
// GitHub's own clock, zero when that answer carried none. Reached is set when
// the bound of maxPullPages stopped the list before its since. Moved is set
// when the list kept moving under every read of it, so a pull request may be
// missing from it.
type ChangedPulls struct {
	Pulls   []ChangedPull
	AsOf    time.Time
	Reached time.Time
	Moved   bool
}

// maxListReads is the most times PullsChangedSince reads one list of more
// than a page, looking for two reads that agree.
const maxListReads = 3

// PullsChangedSince lists the repository's pull requests in one state, open
// or closed, that GitHub updated at or after since, the latest change first.
// A close or a reopening updates a pull request, so every pull request that
// closed or reopened at or after since is in the list. When the bound of
// maxPullPages stops the list before since, Reached is the oldest update it
// read, and the list is whole from Reached alone; otherwise Reached is zero.
//
// GitHub pages the list by number. A pull request that leaves the list while
// it is read, closed or opened again, moves each later one up a place, and
// the first of the next page is then never read. An update only moves a pull
// request to the top, which names it twice and skips none. So a list of more
// than one page is read again, until two reads in a row name the same pull
// requests among those GitHub updated before the first of the two began,
// three reads at most. A pull request that left the list during a read is in
// that read and not in the next; one it skipped is in the next and not in it.
// When no two reads agree, the last is returned with Moved set.
func (g *GitHub) PullsChangedSince(ctx context.Context, state string, since time.Time) (ChangedPulls, error) {
	if state != "open" && state != "closed" {
		return ChangedPulls{}, fmt.Errorf("scm: no list of pull requests in state %q", state)
	}
	return changedSince(state, since, func(page int) (changedPage, error) { return g.changedPage(ctx, state, page) })
}

// changedPage is one page of a list of pull requests, the latest change
// first: what it names, how many it holds, and the instant of its answer.
type changedPage struct {
	pulls []ChangedPull
	size  int
	date  time.Time
}

// changedSince reads a list as PullsChangedSince says, a page at a time.
func changedSince(state string, since time.Time, page func(int) (changedPage, error)) (ChangedPulls, error) {
	list, pages, err := readChanged(state, since, page)
	if err != nil || pages == 1 {
		return list, err
	}
	asOf, earlier := list.AsOf, list
	for read := 2; read <= maxListReads; read++ {
		later, _, err := readChanged(state, since, page)
		if err != nil {
			return ChangedPulls{}, err
		}
		if agree(earlier, later) {
			later.AsOf = asOf
			return later, nil
		}
		earlier = later
	}
	earlier.AsOf, earlier.Moved = asOf, true
	return earlier, nil
}

// agree reports whether two reads of a list name the same pull requests,
// leaving out each that the later read dates at or after the earlier read's
// first answer, since GitHub updated it after the earlier read began, and
// each updated before the oldest update both reads reached. A pull request
// that left the list is in the earlier read alone; one a read skipped is in
// the later read alone. An earlier read with no Date leaves out none for
// its updates.
func agree(earlier, later ChangedPulls) bool {
	floor := earlier.Reached
	if later.Reached.After(floor) {
		floor = later.Reached
	}
	changed := map[int]bool{}
	for _, pull := range later.Pulls {
		if !earlier.AsOf.IsZero() && !pull.UpdatedAt.Before(earlier.AsOf) {
			changed[pull.Number] = true
		}
	}
	named := func(list ChangedPulls) map[int]bool {
		numbers := map[int]bool{}
		for _, pull := range list.Pulls {
			if !changed[pull.Number] && !pull.UpdatedAt.Before(floor) {
				numbers[pull.Number] = true
			}
		}
		return numbers
	}
	return maps.Equal(named(earlier), named(later))
}

// readChanged reads the list once, and says how many pages it asked for.
func readChanged(state string, since time.Time, ask func(int) (changedPage, error)) (list ChangedPulls, pages int, err error) {
	seen := map[int]bool{}
	var reached time.Time
	for page := 1; page <= maxPullPages; page++ {
		answer, err := ask(page)
		if err != nil {
			return ChangedPulls{}, 0, err
		}
		pages = page
		if page == 1 {
			list.AsOf = answer.date.UTC()
		}
		for _, pull := range answer.pulls {
			if pull.UpdatedAt.Before(since) {
				return list, pages, nil
			}
			reached = pull.UpdatedAt
			// An update during the list moves a pull request to its top, so a
			// later page can name one an earlier page did.
			if pull.Number <= 0 || seen[pull.Number] {
				continue
			}
			if state == "closed" && pull.ClosedAt.IsZero() {
				return ChangedPulls{}, 0, fmt.Errorf("scm: the list of those that ended names number %d with no instant for its end", pull.Number)
			}
			seen[pull.Number] = true
			list.Pulls = append(list.Pulls, pull)
		}
		if answer.size < pullsPerPage {
			return list, pages, nil
		}
	}
	list.Reached = reached
	return list, pages, nil
}

// changedPage reads one page of the repository's pull requests in one state.
func (g *GitHub) changedPage(ctx context.Context, state string, page int) (changedPage, error) {
	var answer []struct {
		Number         int        `json:"number"`
		UpdatedAt      time.Time  `json:"updated_at"`
		ClosedAt       *time.Time `json:"closed_at"`
		MergedAt       *time.Time `json:"merged_at"`
		MergeCommitSHA string     `json:"merge_commit_sha"`
		Title          string     `json:"title"`
		Body           *string    `json:"body"`
		Head           headCommit `json:"head"`
	}
	query := url.Values{
		"state": {state}, "sort": {"updated"}, "direction": {"desc"},
		"per_page": {strconv.Itoa(pullsPerPage)}, "page": {strconv.Itoa(page)},
	}
	dated := &datedAnswer{body: &answer}
	if err := g.do(ctx, http.MethodGet, g.repo("/pulls?"+query.Encode()), nil, dated); err != nil {
		return changedPage{}, err
	}
	read := changedPage{size: len(answer), date: dated.date}
	for _, pull := range answer {
		listed := ChangedPull{Number: pull.Number, UpdatedAt: pull.UpdatedAt.UTC()}
		if state == "closed" && pull.ClosedAt != nil {
			listed.ClosedAt, listed.Merged = pull.ClosedAt.UTC(), pull.MergedAt != nil
			if listed.Merged {
				listed.MergedAt, listed.MergeCommitSHA, listed.Body = pull.MergedAt.UTC(), pull.MergeCommitSHA, textOf(pull.Body)
				listed.HeadSHA, listed.Title = pull.Head.SHA, pull.Title
			}
		}
		read.pulls = append(read.pulls, listed)
	}
	return read, nil
}

// MergedPull is a pull request, or on GitLab a merge request, that a commit
// closed: it merged, and its merge put that commit on the base branch.
type MergedPull struct {
	Number         int
	MergedAt       time.Time
	MergeCommitSHA string
	// Title is empty where the host's answer was not asked for it.
	Title string
	// Body is its description as the host holds it now, empty when it has none.
	Body string
	// HeadSHA is its last commit, empty where the host's answer names none.
	HeadSHA string
}

// headCommit is the last commit of a pull request as GitHub lists it.
type headCommit struct {
	SHA string `json:"sha"`
}

// textOf is a text the host writes as null when there is none.
func textOf(text *string) string {
	if text == nil {
		return ""
	}
	return *text
}

// MergedPullsAt lists the pull requests the commit closed. GitHub's list of a
// commit's pull requests also names open ones, whose merge_commit_sha is a
// test merge, and merged ones whose merge put another commit on the base
// branch, so only a pull request with merged_at set and the commit as its
// merge_commit_sha is kept.
func (g *GitHub) MergedPullsAt(ctx context.Context, sha string) ([]MergedPull, error) {
	pulls, err := g.mergedPullsWith(ctx, sha)
	return slices.DeleteFunc(pulls, func(pull MergedPull) bool { return pull.MergeCommitSHA != sha }), err
}

// mergedPullsWith lists the merged pull requests the commit belongs to: those
// it is a commit of, and those whose merge put it on the base branch.
func (g *GitHub) mergedPullsWith(ctx context.Context, sha string) ([]MergedPull, error) {
	if !vcs.IsCommit(sha) {
		return nil, errors.New("scm: the commit is not a full SHA")
	}
	var pulls []MergedPull
	for page := 1; page <= maxPullPages; page++ {
		var answer []struct {
			Number         int        `json:"number"`
			MergedAt       *time.Time `json:"merged_at"`
			MergeCommitSHA string     `json:"merge_commit_sha"`
			Title          string     `json:"title"`
			Body           *string    `json:"body"`
			Head           headCommit `json:"head"`
		}
		query := url.Values{"per_page": {strconv.Itoa(pullsPerPage)}, "page": {strconv.Itoa(page)}}
		if err := g.do(ctx, http.MethodGet, g.repo("/commits/"+sha+"/pulls?"+query.Encode()), nil, &answer); err != nil {
			return nil, err
		}
		for _, pull := range answer {
			if pull.MergedAt != nil && pull.Number > 0 {
				pulls = append(pulls, MergedPull{Number: pull.Number, MergedAt: pull.MergedAt.UTC(), MergeCommitSHA: pull.MergeCommitSHA, Title: pull.Title, Body: textOf(pull.Body), HeadSHA: pull.Head.SHA})
			}
		}
		if len(answer) < pullsPerPage {
			return pulls, nil
		}
	}
	return nil, fmt.Errorf("scm: more than %d pull requests name commit %s", maxPullPages*pullsPerPage, sha)
}

// BranchesAt lists this repository's branches whose head is the commit.
func (g *GitHub) BranchesAt(ctx context.Context, sha string) ([]string, error) {
	if !vcs.IsCommit(sha) {
		return nil, errors.New("scm: the commit is not a full SHA")
	}
	var answer []struct {
		Name string `json:"name"`
	}
	if err := g.do(ctx, http.MethodGet, g.repo("/commits/"+sha+"/branches-where-head"), nil, &answer); err != nil {
		return nil, err
	}
	branches := make([]string, 0, len(answer))
	for _, branch := range answer {
		branches = append(branches, branch.Name)
	}
	return branches, nil
}

// Holds compares the two commits. commit is in head's history when it is no
// commit ahead of it. The second page of the answer states the same counts as
// the first and leaves out the files.
func (g *GitHub) Holds(ctx context.Context, head, commit string) (bool, error) {
	if !vcs.IsCommit(head) || !vcs.IsCommit(commit) {
		return false, errors.New("scm: a commit to compare is not a full SHA")
	}
	var answer struct {
		AheadBy *int `json:"ahead_by"`
	}
	if err := g.do(ctx, http.MethodGet, g.repo("/compare/"+head+"..."+commit+"?per_page=1&page=2"), nil, &answer); err != nil {
		return false, err
	}
	if answer.AheadBy == nil || *answer.AheadBy < 0 {
		return false, errors.New("scm: the comparison does not say how far ahead the commit is")
	}
	return *answer.AheadBy == 0, nil
}

// ReadFile reads one file through the contents API. The path is escaped
// segment by segment, so a file in a directory is asked for as the API names
// it, with each / kept.
func (g *GitHub) ReadFile(ctx context.Context, path, ref string) ([]byte, error) {
	var file struct {
		Type     string `json:"type"`
		Encoding string `json:"encoding"`
		Content  string `json:"content"`
	}
	endpoint := g.repo("/contents/" + escapeSegments(path) + "?ref=" + url.QueryEscape(ref))
	if err := g.do(ctx, http.MethodGet, endpoint, nil, &file); err != nil {
		return nil, err
	}
	if file.Type != "file" || file.Encoding != "base64" {
		return nil, fmt.Errorf("scm: %s at %s is not a readable file", path, ref)
	}
	return decodeFile(path, file.Content)
}

// escapeSegments escapes each segment of a path in a repository and joins
// them with /.
func escapeSegments(path string) string {
	segments := strings.Split(path, "/")
	for index, segment := range segments {
		segments[index] = url.PathEscape(segment)
	}
	return strings.Join(segments, "/")
}

func decodeFile(path, encoded string) ([]byte, error) {
	content, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(encoded, "\n", ""))
	if err != nil {
		return nil, fmt.Errorf("scm: decode %s: %w", path, err)
	}
	return content, nil
}

// Visibility asks the host, and an answer that omits the field is an error.
func (g *GitHub) Visibility(ctx context.Context) (Visibility, error) {
	var repository struct {
		Private *bool `json:"private"`
	}
	if err := g.do(ctx, http.MethodGet, g.repo(""), nil, &repository); err != nil {
		return Public, err
	}
	if repository.Private == nil {
		return Public, errors.New("scm: the repository answer states no visibility")
	}
	if *repository.Private {
		return Private, nil
	}
	return Public, nil
}

// PullRequest reads the head, the repository that holds it, the author and the
// branch the pull request merges into.
func (g *GitHub) PullRequest(ctx context.Context, number int) (PullRequest, error) {
	var answer struct {
		Head struct {
			SHA  string `json:"sha"`
			Repo *struct {
				FullName string `json:"full_name"`
			} `json:"repo"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
		User struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	if err := g.do(ctx, http.MethodGet, g.repo(fmt.Sprintf("/pulls/%d", number)), nil, &answer); err != nil {
		return PullRequest{}, err
	}
	pull := PullRequest{Number: number, HeadSHA: answer.Head.SHA, Author: answer.User.Login, BaseBranch: answer.Base.Ref}
	if answer.Head.Repo != nil {
		pull.HeadRepository = answer.Head.Repo.FullName
	}
	return pull, nil
}

// CanWrite reads the collaborator's permission field.
func (g *GitHub) CanWrite(ctx context.Context, login string) (bool, error) {
	var answer struct {
		Permission string `json:"permission"`
	}
	path := g.repo("/collaborators/" + url.PathEscape(login) + "/permission")
	if err := g.do(ctx, http.MethodGet, path, nil, &answer); err != nil {
		return false, err
	}
	return answer.Permission == "admin" || answer.Permission == "write", nil
}

// CommentEdit is a comment as its last edit left it, all from one answer:
// its body, when it was last edited, and the person who did. Editor is empty
// when GitHub names none, as for an account that is gone, or an App.
type CommentEdit struct {
	Body   string
	At     time.Time
	Editor string
}

// lastEditQuery reads one comment by its node id.
const lastEditQuery = `query($id: ID!) { node(id: $id) { ... on IssueComment { databaseId body lastEditedAt editor { __typename login } } } }`

// LastEdit reads who last edited the comment. The REST API states that a
// comment changed and never by whom, so this asks the GraphQL API, which
// answers a read with the permission the list of comments needs.
func (g *GitHub) LastEdit(ctx context.Context, comment AuthoredComment) (CommentEdit, error) {
	var answer struct {
		Data struct {
			Node *struct {
				ID     int64     `json:"databaseId"`
				Body   string    `json:"body"`
				At     time.Time `json:"lastEditedAt"`
				Editor *struct {
					Type  string `json:"__typename"`
					Login string `json:"login"`
				} `json:"editor"`
			} `json:"node"`
		} `json:"data"`
	}
	question := map[string]any{"query": lastEditQuery, "variables": map[string]string{"id": comment.Node}}
	if err := g.graphQL(ctx, question, &answer); err != nil {
		return CommentEdit{}, err
	}
	node := answer.Data.Node
	if node == nil || node.ID != comment.ID {
		return CommentEdit{}, fmt.Errorf("scm: GitHub's GraphQL API answered no comment %d", comment.ID)
	}
	edit := CommentEdit{Body: node.Body, At: node.At}
	if node.Editor != nil && node.Editor.Type == "User" {
		edit.Editor = node.Editor.Login
	}
	return edit, nil
}

// graphQL sends one read to the GraphQL API, which on github.com is below the
// API's root, and on a GitHub Enterprise Server beside the REST API's.
func (g *GitHub) graphQL(ctx context.Context, question, out any) error {
	if g.limits != nil {
		release, err := g.limits.Admit(g.installation, false)
		if err != nil {
			return err
		}
		defer release()
	}
	token, err := g.tokens.Token(ctx)
	if err != nil {
		return err
	}
	return send(ctx, g.client, http.MethodPost, strings.TrimSuffix(g.api, "/v3"), "/graphql", "Bearer "+token, question, out)
}

// PullCommit is one commit of a pull request. Author is the login of the
// person GitHub ties it to, empty for an App's and for an author GitHub ties
// to no account.
type PullCommit struct {
	SHA    string
	Author string
	// Message is the commit's whole message, and Merge says that it has more
	// than one parent.
	Message string
	Merge   bool
}

// PullCommits pages through the pull request's commits, oldest first. GitHub
// lists 250 at most, and a list that reaches 250 is capped.
func (g *GitHub) PullCommits(ctx context.Context, number int) ([]string, bool, error) {
	listed, capped, err := g.PullCommitAuthors(ctx, number)
	var commits []string
	for _, commit := range listed {
		commits = append(commits, commit.SHA)
	}
	return commits, capped, err
}

// PullCommitAuthors lists what PullCommits lists, each with its author.
func (g *GitHub) PullCommitAuthors(ctx context.Context, number int) ([]PullCommit, bool, error) {
	var commits []PullCommit
	for page := 1; len(commits) < maxPullCommits; page++ {
		var answer []struct {
			SHA    string   `json:"sha"`
			Author *account `json:"author"`
			Commit struct {
				Message string `json:"message"`
			} `json:"commit"`
			Parents []struct{} `json:"parents"`
		}
		query := url.Values{"per_page": {strconv.Itoa(commitsPerPage)}, "page": {strconv.Itoa(page)}}
		if err := g.do(ctx, http.MethodGet, g.repo(fmt.Sprintf("/pulls/%d/commits?%s", number, query.Encode())), nil, &answer); err != nil {
			return nil, false, err
		}
		for _, commit := range answer {
			if !vcs.IsCommit(commit.SHA) {
				return nil, false, fmt.Errorf("scm: pull request %d lists a commit that is not a full SHA", number)
			}
			author := ""
			if commit.Author != nil && !commit.Author.bot() {
				author = commit.Author.Login
			}
			commits = append(commits, PullCommit{SHA: commit.SHA, Author: author, Message: commit.Commit.Message, Merge: len(commit.Parents) > 1})
		}
		if len(answer) < commitsPerPage {
			break
		}
	}
	return commits, len(commits) >= maxPullCommits, nil
}

// CheckRuns lists the commit's completed check runs named name, every
// attempt included, that GitHub Actions or this token's own App posted.
func (g *GitHub) CheckRuns(ctx context.Context, sha, name string) ([]ListedCheck, error) {
	return g.checkRuns(ctx, sha, name, maxCheckRunPages)
}

// HeadCheckRuns lists what CheckRuns lists from its first answer alone, and
// refuses a commit whose list goes on past it.
func (g *GitHub) HeadCheckRuns(ctx context.Context, sha, name string) ([]ListedCheck, error) {
	return g.checkRuns(ctx, sha, name, 1)
}

// mergedAnswer is one closed pull request as GitHub's list gives it.
type mergedAnswer struct {
	Number    int        `json:"number"`
	UpdatedAt time.Time  `json:"updated_at"`
	MergedAt  *time.Time `json:"merged_at"`
	Head      struct {
		SHA string `json:"sha"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
}

// MergedInto lists the pull requests merged into branch from one answer: the
// 100 closed pull requests into branch that GitHub updated last. It keeps
// those that merged, the latest merge first, at most limit. A merge updates
// its pull request, so a merge left out of a full answer came no later than
// its last update, and only a merge after it is kept: the list holds the
// latest merges and skips none. The answer must name branch as each pull
// request's base and a full SHA as its head.
func (g *GitHub) MergedInto(ctx context.Context, branch string, limit int) ([]MergedHead, error) {
	if branch == "" {
		return nil, errors.New("scm: a list of merged pull requests needs a branch")
	}
	var answer []mergedAnswer
	query := url.Values{
		"state": {"closed"}, "base": {branch}, "sort": {"updated"}, "direction": {"desc"},
		"per_page": {strconv.Itoa(pullsPerPage)}, "page": {"1"},
	}
	if err := g.do(ctx, http.MethodGet, g.repo("/pulls?"+query.Encode()), nil, &answer); err != nil {
		return nil, err
	}
	var after time.Time
	if len(answer) >= pullsPerPage {
		after = slices.MinFunc(answer, func(a, b mergedAnswer) int { return a.UpdatedAt.Compare(b.UpdatedAt) }).UpdatedAt
	}
	var merged []MergedHead
	for _, pull := range answer {
		if pull.Base.Ref != branch || !vcs.IsCommit(pull.Head.SHA) {
			return nil, fmt.Errorf("scm: the list of pull requests merged into %s names pull request %d with another base or no head commit", branch, pull.Number)
		}
		if pull.MergedAt != nil && pull.MergedAt.After(after) {
			merged = append(merged, MergedHead{Number: pull.Number, HeadSHA: pull.Head.SHA, MergedAt: pull.MergedAt.UTC()})
		}
	}
	slices.SortStableFunc(merged, func(a, b MergedHead) int { return b.MergedAt.Compare(a.MergedAt) })
	return merged[:min(len(merged), max(limit, 0))], nil
}

func (g *GitHub) checkRuns(ctx context.Context, sha, name string, pages int) ([]ListedCheck, error) {
	if !vcs.IsCommit(sha) {
		return nil, errors.New("scm: the commit is not a full SHA")
	}
	apps := []string{actionsApp, strings.TrimSuffix(g.ownLogin(), botSuffix)}
	var checks []ListedCheck
	for page := 1; page <= pages; page++ {
		var answer struct {
			TotalCount int `json:"total_count"`
			CheckRuns  []struct {
				ID     int64  `json:"id"`
				Status string `json:"status"`
				App    *struct {
					Slug string `json:"slug"`
				} `json:"app"`
				Output struct {
					Text string `json:"text"`
				} `json:"output"`
			} `json:"check_runs"`
		}
		query := url.Values{
			"check_name": {name}, "filter": {"all"},
			"per_page": {strconv.Itoa(checkRunsPerPage)}, "page": {strconv.Itoa(page)},
		}
		if err := g.do(ctx, http.MethodGet, g.repo("/commits/"+sha+"/check-runs?"+query.Encode()), nil, &answer); err != nil {
			return nil, err
		}
		for _, run := range answer.CheckRuns {
			if run.Status == "completed" && run.App != nil && slices.Contains(apps, run.App.Slug) {
				checks = append(checks, ListedCheck{ID: run.ID, Text: run.Output.Text})
			}
		}
		if len(answer.CheckRuns) < checkRunsPerPage || page*checkRunsPerPage >= answer.TotalCount {
			return checks, nil
		}
	}
	return nil, fmt.Errorf("scm: more than %d check runs named %s are on commit %s", pages*checkRunsPerPage, name, sha)
}

// Reviews pages through the pull request's reviews in the order GitHub lists
// them. A review whose account was deleted names no reviewer, and a pending
// review states no time.
func (g *GitHub) Reviews(ctx context.Context, number int) ([]Review, error) {
	var reviews []Review
	err := g.eachReview(ctx, number, func(listed listedReview) {
		review := Review{ID: listed.ID, State: strings.ToUpper(listed.State), CommitID: listed.CommitID, SubmittedAt: listed.SubmittedAt}
		if listed.User != nil {
			review.Reviewer = listed.User.Login
		}
		reviews = append(reviews, review)
	})
	if err != nil {
		return nil, err
	}
	return reviews, nil
}

type listedReview struct {
	ID   int64 `json:"id"`
	User *struct {
		Login string `json:"login"`
	} `json:"user"`
	State       string    `json:"state"`
	Body        string    `json:"body"`
	CommitID    string    `json:"commit_id"`
	SubmittedAt time.Time `json:"submitted_at"`
}

// eachReview hands each review of the pull request to visit, and errs where
// there are more of them than it reads.
func (g *GitHub) eachReview(ctx context.Context, number int, visit func(listedReview)) error {
	for page := 1; page <= maxReviewPages; page++ {
		var answer []listedReview
		query := url.Values{"per_page": {strconv.Itoa(reviewsPerPage)}, "page": {strconv.Itoa(page)}}
		if err := g.do(ctx, http.MethodGet, g.repo(fmt.Sprintf("/pulls/%d/reviews?%s", number, query.Encode())), nil, &answer); err != nil {
			return err
		}
		for _, listed := range answer {
			visit(listed)
		}
		if len(answer) < reviewsPerPage {
			return nil
		}
	}
	return fmt.Errorf("scm: pull request %d has more than %d reviews", number, maxReviewPages*reviewsPerPage)
}
