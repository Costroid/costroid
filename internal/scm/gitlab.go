package scm

import (
	"cmp"
	"context"
	"errors"
	"fmt"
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

// gitLabProjectPattern is a project's numeric id or its whole path.
var gitLabProjectPattern = regexp.MustCompile(`^([1-9][0-9]{0,19}|[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)+)$`)

// GitLabOptions configures a GitLab adapter.
type GitLabOptions struct {
	// API is the instance's REST root, CI_API_V4_URL in a job. It has no
	// default, so a self-managed instance's token never reaches gitlab.com.
	API string
	// Project is the project's numeric id, or its whole path, as
	// group/widgets.
	Project string
	Tokens  TokenSource
	// JobToken says that Tokens gives a CI/CD job token, which GitLab takes in
	// a header of its own.
	JobToken bool
	// Client is as in GitHubOptions.
	Client *http.Client
}

// GitLab is the Reporter for one project. It reaches GitLab's REST API v4, and
// it has run against a stub built from GitLab's documentation and on a
// self-managed GitLab CE 19.5.1 (e2e/gitlab), not on gitlab.com.
type GitLab struct {
	api     string
	project string
	header  string
	tokens  TokenSource
	client  *http.Client

	mu sync.Mutex
	// user is the token's own user, 0 until the host was asked.
	user int64
}

// NewGitLab returns the adapter. The token never travels over plain HTTP,
// except to a loopback address.
func NewGitLab(options GitLabOptions) (*GitLab, error) {
	if !gitLabProjectPattern.MatchString(options.Project) || slices.Contains(strings.Split(options.Project, "/"), "..") {
		return nil, errors.New("scm: project is neither a numeric id nor a path")
	}
	if err := CheckRoot(options.API); err != nil {
		return nil, err
	}
	if options.Client == nil {
		return nil, errNoClient
	}
	header := "PRIVATE-TOKEN"
	if options.JobToken {
		header = "JOB-TOKEN"
	}
	return &GitLab{
		api:     strings.TrimRight(options.API, "/"),
		project: url.PathEscape(options.Project),
		header:  header,
		tokens:  options.Tokens,
		client:  bounded(options.Client),
	}, nil
}

func (g *GitLab) projectPath(suffix string) string {
	return "/projects/" + g.project + suffix
}

func (g *GitLab) do(ctx context.Context, method, path string, in, out any) error {
	token, err := g.tokens.Token(ctx)
	if err != nil {
		return err
	}
	headers := map[string]string{g.header: token, "Accept": "application/json"}
	return exchange(ctx, g.client, method, g.api, path, headers, in, out)
}

// PostCheck posts nothing. A commit status needs the Developer role and a note
// needs less, so the note's token cannot set one, and a status has no neutral
// state to state.
func (g *GitLab) PostCheck(context.Context, CheckRun) (int64, error) {
	return 0, ErrNoCheck
}

// UpdateCheck sends nothing, because PostCheck creates no check.
func (g *GitLab) UpdateCheck(context.Context, int64, CheckRun) error {
	return ErrNoCheck
}

type gitLabNote struct {
	ID        int64     `json:"id"`
	Body      string    `json:"body"`
	System    bool      `json:"system"`
	UpdatedAt time.Time `json:"updated_at"`
	Author    struct {
		ID int64 `json:"id"`
	} `json:"author"`
}

// UpsertComment edits the sticky note in place. Only a note this token's own
// user wrote qualifies, because a note's author carries no bot field. A failed
// search posts nothing, so a merge request never holds a second note.
func (g *GitLab) UpsertComment(ctx context.Context, mergeRequest int, marker, body string) error {
	return g.RewriteNote(ctx, mergeRequest, marker, func(Note) string { return body })
}

func (g *GitLab) writeNote(ctx context.Context, mergeRequest int, id int64, body string) error {
	content := struct {
		Body string `json:"body"`
	}{Body: body}
	notes := g.projectPath(fmt.Sprintf("/merge_requests/%d/notes", mergeRequest))
	if id == 0 {
		return g.do(ctx, http.MethodPost, notes, content, nil)
	}
	return g.do(ctx, http.MethodPut, fmt.Sprintf("%s/%d", notes, id), content, nil)
}

// HasComment reports whether the token's own user wrote a note that opens with
// marker, as UpsertComment finds one. It writes nothing.
func (g *GitLab) HasComment(ctx context.Context, mergeRequest int, marker string) (bool, error) {
	note, err := g.NoteOn(ctx, mergeRequest, marker)
	return note.Found, err
}

// currentUser is the token's own user, asked once.
func (g *GitLab) currentUser(ctx context.Context) (int64, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.user != 0 {
		return g.user, nil
	}
	var user struct {
		ID int64 `json:"id"`
	}
	if err := g.do(ctx, http.MethodGet, "/user", nil, &user); err != nil {
		return 0, err
	}
	if user.ID <= 0 {
		return 0, errors.New("scm: the user answer states no id")
	}
	g.user = user.ID
	return g.user, nil
}

// findNote reads the oldest notes first, because the sticky note is early and
// system notes make a merge request's list long. The id is 0 when author wrote
// none that opens with marker.
func (g *GitLab) findNote(ctx context.Context, mergeRequest int, author int64, marker string) (int64, Note, error) {
	var found Note
	for page := 1; page <= maxCommentPages; page++ {
		var notes []gitLabNote
		dated := &datedAnswer{body: &notes}
		path := g.projectPath(fmt.Sprintf("/merge_requests/%d/notes?sort=asc&order_by=created_at&per_page=%d&page=%d", mergeRequest, commentsPerPage, page))
		if err := g.do(ctx, http.MethodGet, path, nil, dated); err != nil {
			return 0, Note{}, err
		}
		found.ReadAt = dated.date
		for _, note := range notes {
			switch {
			case !note.opens(marker):
			case note.Author.ID == author:
				found.Found, found.Body, found.UpdatedAt = true, note.Body, note.UpdatedAt.UTC()
				return note.ID, found, nil
			case note.UpdatedAt.After(found.OthersUpdatedAt):
				found.OthersUpdatedAt = note.UpdatedAt.UTC()
			}
		}
		if len(notes) < commentsPerPage {
			return 0, found, nil
		}
	}
	return 0, Note{}, fmt.Errorf("scm: merge request %d holds more than %d notes", mergeRequest, maxCommentPages*commentsPerPage)
}

// BranchHead reads the commit at the head of a branch through the repository
// branches API.
func (g *GitLab) BranchHead(ctx context.Context, branch string) (string, error) {
	var answer struct {
		Name   string `json:"name"`
		Commit struct {
			ID string `json:"id"`
		} `json:"commit"`
	}
	if err := g.do(ctx, http.MethodGet, g.projectPath("/repository/branches/"+url.PathEscape(branch)), nil, &answer); err != nil {
		return "", err
	}
	if answer.Name != branch || !vcs.IsCommit(answer.Commit.ID) {
		return "", fmt.Errorf("scm: the answer for branch %s names no commit at its head", branch)
	}
	return answer.Commit.ID, nil
}

// ReadFile reads one file through the repository files API.
func (g *GitLab) ReadFile(ctx context.Context, path, ref string) ([]byte, error) {
	var file struct {
		Encoding string `json:"encoding"`
		Content  string `json:"content"`
	}
	endpoint := g.projectPath("/repository/files/" + url.PathEscape(path) + "?ref=" + url.QueryEscape(ref))
	if err := g.do(ctx, http.MethodGet, endpoint, nil, &file); err != nil {
		return nil, err
	}
	if file.Encoding != "base64" {
		return nil, fmt.Errorf("scm: %s at %s is not a readable file", path, ref)
	}
	return decodeFile(path, file.Content)
}

// Visibility asks the host. An answer outside GitLab's three values is an
// error, and internal counts as private.
func (g *GitLab) Visibility(ctx context.Context) (Visibility, error) {
	var project struct {
		Visibility string `json:"visibility"`
	}
	if err := g.do(ctx, http.MethodGet, g.projectPath(""), nil, &project); err != nil {
		return Public, err
	}
	switch project.Visibility {
	case "public":
		return Public, nil
	case "private", "internal":
		return Private, nil
	}
	return Public, errors.New("scm: the project answer states no visibility")
}

type gitLabMergeRequest struct {
	IID             int        `json:"iid"`
	State           string     `json:"state"`
	TargetBranch    string     `json:"target_branch"`
	UpdatedAt       time.Time  `json:"updated_at"`
	ClosedAt        *time.Time `json:"closed_at"`
	MergedAt        *time.Time `json:"merged_at"`
	Description     *string    `json:"description"`
	SHA             string     `json:"sha"`
	MergeCommitSHA  string     `json:"merge_commit_sha"`
	SquashCommitSHA string     `json:"squash_commit_sha"`
	Title           string     `json:"title"`
	DiffRefs        struct {
		BaseSHA string `json:"base_sha"`
	} `json:"diff_refs"`
}

// mergedCommit is the commit a merge request put on its target branch: its
// merge commit, or on a fast-forward merge its squash commit, or its head.
func (m gitLabMergeRequest) mergedCommit() string {
	return cmp.Or(m.MergeCommitSHA, m.SquashCommitSHA, m.SHA)
}

// MergedPullsAt lists the merge requests the commit closed. GitLab's list of a
// commit's merge requests also names those that hold the commit among their
// own, so only a merged one that put the commit on its target branch is kept.
// GitLab's page of that list does not say that it states merged_at, so each
// one kept is read on its own.
func (g *GitLab) MergedPullsAt(ctx context.Context, sha string) ([]MergedPull, error) {
	requests, err := g.mergedAt(ctx, sha)
	var pulls []MergedPull
	for _, request := range requests {
		pulls = append(pulls, request.pull())
	}
	return pulls, err
}

func (g *GitLab) mergedAt(ctx context.Context, sha string) ([]gitLabMergeRequest, error) {
	if !vcs.IsCommit(sha) {
		return nil, errors.New("scm: the commit is not a full SHA")
	}
	var merged []gitLabMergeRequest
	for page := 1; page <= maxPullPages; page++ {
		var listed []gitLabMergeRequest
		query := url.Values{"state": {"merged"}, "per_page": {strconv.Itoa(pullsPerPage)}, "page": {strconv.Itoa(page)}}
		if err := g.do(ctx, http.MethodGet, g.projectPath("/repository/commits/"+sha+"/merge_requests?"+query.Encode()), nil, &listed); err != nil {
			return nil, err
		}
		for _, request := range listed {
			if request.State != "merged" || request.mergedCommit() != sha || request.IID <= 0 {
				continue
			}
			whole, err := g.mergeRequest(ctx, request.IID)
			if err != nil {
				return nil, err
			}
			if whole.MergedAt == nil || whole.mergedCommit() != sha {
				return nil, fmt.Errorf("scm: merge request %d does not state when it merged as commit %s", request.IID, sha)
			}
			merged = append(merged, whole)
		}
		if len(listed) < pullsPerPage {
			return merged, nil
		}
	}
	return nil, fmt.Errorf("scm: more than %d merge requests name commit %s", maxPullPages*pullsPerPage, sha)
}

func (g *GitLab) mergeRequest(ctx context.Context, number int) (gitLabMergeRequest, error) {
	var request gitLabMergeRequest
	if err := g.do(ctx, http.MethodGet, g.projectPath(fmt.Sprintf("/merge_requests/%d", number)), nil, &request); err != nil {
		return gitLabMergeRequest{}, err
	}
	if request.IID != number {
		return gitLabMergeRequest{}, fmt.Errorf("scm: the answer for merge request %d names number %d", number, request.IID)
	}
	return request, nil
}

// pull is a merged merge request as MergedPullsAt lists it.
func (m gitLabMergeRequest) pull() MergedPull {
	return MergedPull{Number: m.IID, MergedAt: m.MergedAt.UTC(), MergeCommitSHA: m.mergedCommit(), Body: textOf(m.Description)}
}

// PullsChangedSince lists the project's merge requests in one state, as the
// method of GitHub does: open, or closed, which on GitLab is two lists, those
// closed and those merged. One that both name, closed, opened again and merged
// between the two reads, is the merged one.
func (g *GitLab) PullsChangedSince(ctx context.Context, state string, since time.Time) (ChangedPulls, error) {
	read := func(named string) (ChangedPulls, error) {
		return changedSince(state, since, func(page int) (changedPage, error) { return g.changedPage(ctx, named, since, page) })
	}
	switch state {
	case "open":
		return read("opened")
	case "closed":
	default:
		return ChangedPulls{}, fmt.Errorf("scm: no list of merge requests in state %q", state)
	}
	list, err := read("closed")
	if err != nil {
		return ChangedPulls{}, err
	}
	merged, err := read("merged")
	if err != nil {
		return ChangedPulls{}, err
	}
	list.Pulls = slices.DeleteFunc(list.Pulls, func(closed ChangedPull) bool {
		return slices.ContainsFunc(merged.Pulls, func(pull ChangedPull) bool { return pull.Number == closed.Number })
	})
	list.Pulls = append(list.Pulls, merged.Pulls...)
	list.Moved = list.Moved || merged.Moved
	if merged.Reached.After(list.Reached) {
		list.Reached = merged.Reached
	}
	return list, nil
}

// changedPage reads one page of the project's merge requests in one of
// GitLab's states.
func (g *GitLab) changedPage(ctx context.Context, state string, since time.Time, page int) (changedPage, error) {
	var answer []gitLabMergeRequest
	query := url.Values{
		"state": {state}, "scope": {"all"}, "order_by": {"updated_at"}, "sort": {"desc"}, "updated_after": {since.UTC().Format(time.RFC3339)},
		"per_page": {strconv.Itoa(pullsPerPage)}, "page": {strconv.Itoa(page)},
	}
	dated := &datedAnswer{body: &answer}
	if err := g.do(ctx, http.MethodGet, g.projectPath("/merge_requests?"+query.Encode()), nil, dated); err != nil {
		return changedPage{}, err
	}
	read := changedPage{size: len(answer), date: dated.date}
	for _, request := range answer {
		listed := ChangedPull{Number: request.IID, UpdatedAt: request.UpdatedAt.UTC()}
		switch {
		case state == "merged" && request.MergedAt != nil:
			listed.Merged, listed.MergedAt, listed.ClosedAt = true, request.MergedAt.UTC(), request.MergedAt.UTC()
			listed.MergeCommitSHA, listed.Body, listed.Title = request.mergedCommit(), textOf(request.Description), request.Title
		case state == "closed" && request.ClosedAt != nil:
			listed.ClosedAt = request.ClosedAt.UTC()
		}
		read.pulls = append(read.pulls, listed)
	}
	return read, nil
}
