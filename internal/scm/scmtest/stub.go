// Package scmtest holds stub GitHub and GitLab APIs for tests. They never reach
// the network.
package scmtest

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Repository is the repository a pull request of the stub merges into.
const Repository = "example/widgets"

// Comment is a stored issue comment. Login is its author's account, and an
// App's account ends in [bot]. CreatedAt and UpdatedAt are listed when set.
// Editor is the account that last edited the comment, at UpdatedAt, which the
// GraphQL API alone names: empty, it names none.
type Comment struct {
	ID        int64
	Body      string
	Login     string
	CreatedAt time.Time
	UpdatedAt time.Time
	Editor    string
}

// node is the comment's id in the GraphQL API.
func (c Comment) node() string {
	return "IC_" + strconv.FormatInt(c.ID, 36)
}

// Pull is one pull request of the repository. HeadRepository is owner/name,
// and left empty it answers as a fork GitHub no longer has.
type Pull struct {
	Number         int
	State          string
	HeadSHA        string
	HeadRepository string
	HeadBranch     string
	// BaseBranch is the branch the pull request merges into, and UpdatedAt
	// when GitHub last updated it, which orders the list of pull requests.
	BaseBranch string
	UpdatedAt  time.Time
	// Commits are the pull request's commits, oldest first, as GitHub lists
	// them.
	Commits []string
	// Replaced are the commits of each head that a force push replaced, oldest
	// first and the head last, in the order of the pushes. ReplacedMore says
	// that there were more force pushes than are asked for, and ReplacedGone
	// that GitHub no longer holds the head of one.
	Replaced                   [][]string
	ReplacedMore, ReplacedGone bool
	// Authors maps a commit to the login GitHub ties its author to. A commit
	// it leaves out is listed with no author.
	Authors map[string]string
	// MergedAt is when the pull request merged, zero while it has not, and
	// MergeCommitSHA the commit its merge put on the base branch.
	MergedAt       time.Time
	MergeCommitSHA string
	// Title is the title, Messages the messages of its commits, by commit, and
	// Files the files it changed.
	Title    string
	Messages map[string]string
	Files    []File
	// Body is the description, which GitHub answers as null when it is empty.
	Body string
	// ClosedAt is when the pull request closed. Zero on a closed pull
	// request, it reads as MergedAt.
	ClosedAt time.Time
}

// File is one file a pull request changed, with its name before a rename.
type File struct {
	Name, Previous string
}

// Check is a stored check run. App is the slug of the App that posted it, the
// stub's own App when it was posted through the stub.
type Check struct {
	ID         int64
	Name       string
	HeadSHA    string
	Conclusion string
	Title      string
	Summary    string
	Text       string
	App        string
	// StartedAt is when GitHub started the check run, and Running that it has
	// not ended. The GraphQL API's answers state both.
	StartedAt time.Time
	Running   bool
}

// CommitStatus is a status some tool left on a commit, in its host's own word.
type CommitStatus struct {
	Commit, Name, State string
}

// Stub is one repository on a fake GitHub.
type Stub struct {
	Server *httptest.Server
	// Fail maps "METHOD path-prefix" to a status the stub answers instead.
	Fail map[string]int

	mu       sync.Mutex
	Token    string
	Comments []Comment
	Checks   []Check
	// LineComments are the comments on lines of the pull request, Reviews the
	// reviews, and Changed the files the pull request changes.
	LineComments []LineComment
	Reviews      []Review
	Changed      []ChangedFile
	// CheckLists maps a commit to a recorded answer of GitHub's list of its
	// check runs, which the stub serves as it is in place of Checks.
	CheckLists map[string][]byte
	// Files maps a path to a file at every ref, and FilesAt maps a ref, then
	// a path, to the file at that ref alone. A ref FilesAt names reads only
	// FilesAt.
	Files   map[string]string
	FilesAt map[string]map[string]string
	// Branches maps a branch to the commit at its head.
	Branches map[string]string
	// Held maps a commit to those its history holds beside itself. A
	// comparison finds every other commit one ahead of it.
	Held map[string][]string
	// Statuses are the statuses of every commit, oldest first.
	Statuses []CommitStatus
	// Pulls are the repository's pull requests. The list of a commit's pull
	// requests names those whose commits or merge commit it is, so a fork's
	// pull request is not named there, as on GitHub.
	Pulls []Pull
	// App is the slug of the App the token belongs to. A check run's answer
	// names it, and the stub posts comments as its account.
	App string
	// Person is the login the token belongs to when it is no App's. The stub
	// then takes no check, as GitHub does.
	Person string
	// Closed says the pull request the stub answers for alone is not open.
	Closed bool
	// Commits maps a path to the dates of the commits that touched it,
	// newest first, as the commits API lists them.
	Commits map[string][]time.Time
	// PullsDate, when set, is the Date header of each answer of the list of
	// pull requests, GitHub's clock as that answer states it. Unset, the
	// test server's own clock writes it.
	PullsDate time.Time
	// PullsAnswered, when set, runs after each answer of the list of pull
	// requests, with the count of those answers so far, under the stub's
	// lock, so it can change Pulls between one page and the next as GitHub's
	// list changes while it is read.
	PullsAnswered func(stub *Stub, answered int)
	pullLists     int
	// PullsRefused, when set, says whether a GraphQL query of the check runs
	// of so many pull requests is answered 502, as GitHub answers one that
	// takes too long.
	PullsRefused func(pulls int) bool
	Private      *bool
	Requests     []string
	Head         string
	Author       string
	// HeadBranch and HeadRepository are the pull request's head branch and
	// the owner/name it is in, which its answer names when set.
	HeadBranch     string
	HeadRepository string
	// BaseBranch is the branch the pull request merges into, which its
	// answer names.
	BaseBranch string
	Permission string
	nextID     int64
}

// New starts a stub and stops it with the test.
func New(t *testing.T) *Stub {
	t.Helper()
	stub := &Stub{
		Token: "stub-token", Fail: map[string]int{}, Files: map[string]string{}, FilesAt: map[string]map[string]string{},
		Branches: map[string]string{}, Commits: map[string][]time.Time{}, CheckLists: map[string][]byte{},
		App: "github-actions", nextID: 1000,
	}
	stub.Server = httptest.NewServer(stub)
	t.Cleanup(stub.Server.Close)
	return stub
}

// SetPrivate states the repository's visibility.
func (s *Stub) SetPrivate(private bool) {
	s.Private = &private
}

// Between runs change while the stub answers no request. A test whose client is
// a process of its own reads and sets the stub's fields there, because nothing
// else says that the last answer was given before.
func (s *Stub) Between(change func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change()
}

// Writes returns the requests that were neither a GET nor a question to the
// GraphQL API, which the client only reads with.
func (s *Stub) Writes() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(s.Requests), func(line string) bool {
		return strings.HasPrefix(line, http.MethodGet) || strings.HasSuffix(line, "/graphql")
	})
}

func (s *Stub) failure(r *http.Request) int {
	for rule, status := range s.Fail {
		method, prefix, _ := strings.Cut(rule, " ")
		if r.Method == method && strings.Contains(r.URL.Path, prefix) {
			return status
		}
	}
	return 0
}

func (s *Stub) next() int64 {
	s.nextID++
	return s.nextID
}

// ServeHTTP answers the routes the adapter calls.
func (s *Stub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Requests = append(s.Requests, r.Method+" "+r.URL.RequestURI())
	if r.Header.Get("Authorization") != "Bearer "+s.Token {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if status := s.failure(r); status != 0 {
		w.WriteHeader(status)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	// A GitHub Enterprise Server's API is below a path of its own.
	path := strings.TrimPrefix(r.URL.Path, "/api/v3")
	switch {
	case r.Method == http.MethodPost && (path == "/graphql" || r.URL.Path == "/api/graphql"):
		s.answerQuery(w, body)
	case path == "/user" && s.Person != "":
		s.answer(w, map[string]string{"login": s.Person})
	case path == "/user", s.Person != "" && strings.Contains(path, "/check-runs"):
		w.WriteHeader(http.StatusForbidden)
	case r.Method == http.MethodGet && strings.Contains(path, "/commits/") && strings.HasSuffix(path, "/pulls"):
		s.listCommitPulls(w, r)
	case r.Method == http.MethodGet && strings.Contains(path, "/commits/") && strings.HasSuffix(path, "/check-runs"):
		s.listChecks(w, r)
	case r.Method == http.MethodPost && strings.Contains(path, "/statuses/"):
		s.postStatus(w, path, body)
	case r.Method == http.MethodGet && strings.Contains(path, "/commits/") && strings.HasSuffix(path, "/statuses"):
		s.listStatuses(w, r)
	case r.Method == http.MethodGet && strings.Contains(path, "/pulls/") && strings.HasSuffix(path, "/commits"):
		s.listPullCommits(w, r)
	case r.Method == http.MethodGet && strings.Contains(path, "/pulls/") && strings.HasSuffix(path, "/files") && len(s.Changed) == 0:
		s.listFiles(w, r)
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/pulls"):
		s.listPulls(w, r)
	case r.Method == http.MethodGet && strings.Contains(path, "/commits/") && strings.HasSuffix(path, "/branches-where-head"):
		s.listBranchesAt(w, path)
	case r.Method == http.MethodGet && strings.Contains(path, "/compare/"):
		base, head, _ := strings.Cut(path[strings.LastIndex(path, "/")+1:], "...")
		if listed := s.replacedBy(head); listed != nil {
			s.answer(w, map[string]any{"total_commits": len(listed), "commits": listed[:min(len(listed), 100)]})
			return
		}
		ahead := 1
		if head == base || slices.Contains(s.Held[base], head) {
			ahead = 0
		}
		s.answer(w, map[string]any{"ahead_by": ahead})
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/check-runs"):
		s.postCheck(w, body)
	case r.Method == http.MethodPatch && strings.Contains(path, "/check-runs/"):
		s.patchCheck(w, path, body)
	case strings.Contains(path, "/issues/comments/") && r.Method == http.MethodPatch:
		s.patchComment(w, path, body)
	case strings.Contains(path, "/pulls/comments/") && r.Method == http.MethodPatch:
		s.patchLineComment(w, path, body)
	case strings.Contains(path, "/pulls/") && r.Method == http.MethodGet && (strings.HasSuffix(path, "/comments") || strings.HasSuffix(path, "/reviews") || strings.HasSuffix(path, "/files")):
		s.listOfPull(w, r, path)
	case strings.Contains(path, "/pulls/") && strings.HasSuffix(path, "/reviews") && r.Method == http.MethodPost:
		s.postReview(w, body)
	case strings.HasSuffix(path, "/comments") && r.Method == http.MethodGet:
		s.listComments(w, r)
	case strings.HasSuffix(path, "/comments") && r.Method == http.MethodPost:
		s.postComment(w, body)
	case strings.HasSuffix(path, "/commits") && r.Method == http.MethodGet:
		s.listCommits(w, r)
	case strings.Contains(path, "/contents/"):
		s.readFile(w, r.URL.EscapedPath(), r.URL.Query().Get("ref"))
	case strings.Contains(path, "/git/ref/heads/"):
		s.readBranch(w, path[strings.Index(path, "/git/ref/heads/")+len("/git/ref/heads/"):])
	case strings.Contains(path, "/pulls/"):
		number, err := strconv.Atoi(path[strings.LastIndex(path, "/")+1:])
		if err != nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		for _, pull := range s.Pulls {
			if pull.Number == number && !pull.MergedAt.IsZero() {
				s.answer(w, listedPull(pull))
				return
			}
		}
		s.answer(w, s.pull(number))
	case strings.Contains(path, "/collaborators/"):
		s.answer(w, map[string]string{"permission": s.Permission})
	case strings.HasPrefix(path, "/repos/"):
		s.readRepository(w)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// pull is the answer for one pull request, which the stub's own fields
// describe whatever its number.
func (s *Stub) pull(number int) map[string]any {
	state := "open"
	if s.Closed {
		state = "closed"
	}
	head := map[string]any{"sha": s.Head, "ref": s.HeadBranch, "repo": nil}
	if s.HeadRepository != "" {
		id := 1
		if s.HeadRepository != Repository {
			id = 2
		}
		head["repo"] = map[string]any{"id": id, "full_name": s.HeadRepository}
	}
	base := map[string]any{"ref": s.BaseBranch, "sha": s.Branches[s.BaseBranch], "repo": map[string]any{"id": 1, "full_name": Repository}}
	return map[string]any{"number": number, "state": state, "head": head, "base": base, "user": accountOf(s.Author), "body": nil}
}

func (s *Stub) answer(w http.ResponseWriter, value any) {
	if err := json.NewEncoder(w).Encode(value); err != nil {
		panic(fmt.Sprintf("scmtest: %v", err))
	}
}

func (s *Stub) postCheck(w http.ResponseWriter, body []byte) {
	var request struct {
		Name       string `json:"name"`
		HeadSHA    string `json:"head_sha"`
		Conclusion string `json:"conclusion"`
		Output     struct {
			Title   string `json:"title"`
			Summary string `json:"summary"`
			Text    string `json:"text"`
		} `json:"output"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	check := Check{
		ID: s.next(), Name: request.Name, HeadSHA: request.HeadSHA, Conclusion: request.Conclusion, Title: request.Output.Title,
		Summary: request.Output.Summary, Text: request.Output.Text, App: s.App, StartedAt: time.Now().UTC(),
	}
	s.Checks = append(s.Checks, check)
	w.WriteHeader(http.StatusCreated)
	s.answer(w, map[string]any{"id": check.ID, "app": map[string]string{"slug": s.App}})
}

// commitOf reads the commit out of /repos/o/r/commits/{sha}/....
func commitOf(path string) string {
	rest := path[strings.Index(path, "/commits/")+len("/commits/"):]
	sha, _, _ := strings.Cut(rest, "/")
	return sha
}

// listedPull is a pull request as GitHub's list of pull requests gives it,
// with merged_at null until it merged.
func listedPull(pull Pull) map[string]any {
	head := map[string]any{"sha": pull.HeadSHA, "ref": pull.HeadBranch, "repo": nil}
	if pull.HeadRepository != "" {
		head["repo"] = map[string]string{"full_name": pull.HeadRepository}
	}
	var merged any
	if !pull.MergedAt.IsZero() {
		merged = pull.MergedAt.UTC().Format(time.RFC3339)
	}
	var closed any
	switch {
	case pull.State != "closed":
	case !pull.ClosedAt.IsZero():
		closed = pull.ClosedAt.UTC().Format(time.RFC3339)
	case !pull.MergedAt.IsZero():
		closed = pull.MergedAt.UTC().Format(time.RFC3339)
	}
	return map[string]any{
		"number": pull.Number, "state": pull.State, "head": head, "base": map[string]string{"ref": pull.BaseBranch},
		"updated_at": pull.UpdatedAt.UTC().Format(time.RFC3339), "merged_at": merged, "merge_commit_sha": pull.MergeCommitSHA,
		"closed_at": closed, "title": pull.Title, "body": bodyOf(pull),
	}
}

// bodyOf is the description as GitHub writes it, null when there is none.
func bodyOf(pull Pull) any {
	if pull.Body == "" {
		return nil
	}
	return pull.Body
}

// listPulls answers as GitHub's list of pull requests does, filtered by state
// and by a head of the form owner:branch.
func (s *Stub) listPulls(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	size, err := strconv.Atoi(query.Get("per_page"))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	page, err := strconv.Atoi(query.Get("page"))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	state := cmp.Or(query.Get("state"), "open")
	owner, branch, filtered := strings.Cut(query.Get("head"), ":")
	base := query.Get("base")
	var matched []Pull
	for _, pull := range s.Pulls {
		holder, _, _ := strings.Cut(pull.HeadRepository, "/")
		if pull.State != state || filtered && (holder != owner || pull.HeadBranch != branch) || base != "" && pull.BaseBranch != base {
			continue
		}
		matched = append(matched, pull)
	}
	if query.Get("sort") == "updated" && query.Get("direction") == "desc" {
		slices.SortStableFunc(matched, func(a, b Pull) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	}
	listed := []map[string]any{}
	for index := (page - 1) * size; index >= 0 && index < len(matched) && index < page*size; index++ {
		listed = append(listed, listedPull(matched[index]))
	}
	if !s.PullsDate.IsZero() {
		w.Header().Set("Date", s.PullsDate.UTC().Format(http.TimeFormat))
	}
	s.answer(w, listed)
	s.pullLists++
	if s.PullsAnswered != nil {
		s.PullsAnswered(s, s.pullLists)
	}
}

// listCommitPulls answers as GitHub's list of a commit's pull requests does:
// each pull request the commit belongs to or merged as, with its merged_at
// null until it merged.
func (s *Stub) listCommitPulls(w http.ResponseWriter, r *http.Request) {
	sha := commitOf(r.URL.Path)
	size, page, ok := paging(r)
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var matched []Pull
	for _, pull := range s.Pulls {
		if pull.MergeCommitSHA == sha || slices.Contains(pull.Commits, sha) {
			matched = append(matched, pull)
		}
	}
	listed := []map[string]any{}
	for index := (page - 1) * size; index >= 0 && index < len(matched) && index < page*size; index++ {
		pull := matched[index]
		var merged any
		if !pull.MergedAt.IsZero() {
			merged = pull.MergedAt.UTC().Format(time.RFC3339)
		}
		listed = append(listed, map[string]any{"number": pull.Number, "state": pull.State, "merged_at": merged, "merge_commit_sha": pull.MergeCommitSHA, "body": bodyOf(pull), "head": map[string]string{"sha": pull.HeadSHA}})
	}
	s.answer(w, listed)
}

func (s *Stub) postStatus(w http.ResponseWriter, path string, body []byte) {
	var request struct {
		Context string `json:"context"`
		State   string `json:"state"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	s.Statuses = append(s.Statuses, CommitStatus{path[strings.LastIndex(path, "/")+1:], request.Context, request.State})
	w.WriteHeader(http.StatusCreated)
	s.answer(w, map[string]string{})
}

// listStatuses answers as GitHub's list of a commit's statuses does, newest
// first.
func (s *Stub) listStatuses(w http.ResponseWriter, r *http.Request) {
	sha := commitOf(r.URL.Path)
	size, page, ok := paging(r)
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	all := []map[string]string{}
	for _, status := range slices.Backward(s.Statuses) {
		if status.Commit == sha {
			all = append(all, map[string]string{"context": status.Name, "state": status.State})
		}
	}
	from := min((page-1)*size, len(all))
	s.answer(w, all[from:min(from+size, len(all))])
}

// listChecks answers as GitHub's list of a commit's check runs does, filtered
// by name, from a recorded answer when the commit has one.
func (s *Stub) listChecks(w http.ResponseWriter, r *http.Request) {
	sha := commitOf(r.URL.Path)
	if recorded, found := s.CheckLists[sha]; found {
		if _, err := w.Write(recorded); err != nil {
			panic(fmt.Sprintf("scmtest: %v", err))
		}
		return
	}
	size, page, ok := paging(r)
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var matched []Check
	for _, check := range s.Checks {
		if check.HeadSHA == sha && check.Name == r.URL.Query().Get("check_name") {
			matched = append(matched, check)
		}
	}
	listed := []map[string]any{}
	for index := (page - 1) * size; index >= 0 && index < len(matched) && index < page*size; index++ {
		check := matched[index]
		listed = append(listed, map[string]any{
			"id": check.ID, "name": check.Name, "head_sha": check.HeadSHA, "status": "completed", "conclusion": check.Conclusion,
			"output": map[string]string{"summary": check.Summary, "text": check.Text}, "app": map[string]string{"slug": check.App},
		})
	}
	s.answer(w, map[string]any{"total_count": len(matched), "check_runs": listed})
}

// listPullCommits answers as GitHub's list of a pull request's commits does,
// which stops at 250.
func (s *Stub) listPullCommits(w http.ResponseWriter, r *http.Request) {
	size, page, ok := paging(r)
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	index := s.pullAbove(r)
	if index < 0 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	commits := s.Pulls[index].Commits[:min(len(s.Pulls[index].Commits), maxPullCommits)]
	listed := []map[string]any{}
	for at := (page - 1) * size; at >= 0 && at < len(commits) && at < page*size; at++ {
		var author any
		if login := s.Pulls[index].Authors[commits[at]]; login != "" {
			author = accountOf(login)
		}
		listed = append(listed, map[string]any{
			"sha": commits[at], "author": author, "commit": map[string]string{"message": s.Pulls[index].Messages[commits[at]]},
			"parents": make([]struct{}, 1+strings.Count(s.Pulls[index].Messages[commits[at]], "Merge branch ")),
		})
	}
	s.answer(w, listed)
}

// pullAbove is the pull request whose commits or files are asked for, or -1.
func (s *Stub) pullAbove(r *http.Request) int {
	segments := strings.Split(r.URL.Path, "/")
	number, err := strconv.Atoi(segments[len(segments)-2])
	return slices.IndexFunc(s.Pulls, func(pull Pull) bool { return err == nil && pull.Number == number })
}

// listFiles answers as GitHub's list of the files of a pull request does.
func (s *Stub) listFiles(w http.ResponseWriter, r *http.Request) {
	size, page, ok := paging(r)
	index := s.pullAbove(r)
	if !ok || index < 0 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	files, listed := s.Pulls[index].Files, []map[string]any{}
	for at := (page - 1) * size; at >= 0 && at < len(files) && at < page*size; at++ {
		file := map[string]any{"filename": files[at].Name, "status": "modified"}
		if files[at].Previous != "" {
			file["previous_filename"], file["status"] = files[at].Previous, "renamed"
		}
		listed = append(listed, file)
	}
	s.answer(w, listed)
}

// maxPullCommits is the most commits GitHub lists for a pull request.
const maxPullCommits = 250

// paging reads per_page and page.
func paging(r *http.Request) (int, int, bool) {
	size, err := strconv.Atoi(r.URL.Query().Get("per_page"))
	if err != nil {
		return 0, 0, false
	}
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil {
		return 0, 0, false
	}
	return size, page, true
}

// listBranchesAt answers with every branch whose head is the commit.
func (s *Stub) listBranchesAt(w http.ResponseWriter, path string) {
	sha := commitOf(path)
	listed := []map[string]any{}
	for _, branch := range slices.Sorted(maps.Keys(s.Branches)) {
		if s.Branches[branch] == sha {
			listed = append(listed, map[string]any{"name": branch, "commit": map[string]string{"sha": sha}})
		}
	}
	s.answer(w, listed)
}

// patchCheck replaces a stored check's output, as GitHub does. The posted
// conclusion stays.
func (s *Stub) patchCheck(w http.ResponseWriter, path string, body []byte) {
	id, err := strconv.ParseInt(path[strings.LastIndex(path, "/")+1:], 10, 64)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	var request struct {
		Output *struct {
			Title   string `json:"title"`
			Summary string `json:"summary"`
			Text    string `json:"text"`
		} `json:"output"`
	}
	if err := json.Unmarshal(body, &request); err != nil || request.Output == nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	for index := range s.Checks {
		if s.Checks[index].ID == id {
			s.Checks[index].Title, s.Checks[index].Summary, s.Checks[index].Text = request.Output.Title, request.Output.Summary, request.Output.Text
			s.answer(w, map[string]int64{"id": id})
			return
		}
	}
	w.WriteHeader(http.StatusNotFound)
}

func commentBody(body []byte) string {
	var request struct {
		Body string `json:"body"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		return ""
	}
	return request.Body
}

func (s *Stub) postComment(w http.ResponseWriter, body []byte) {
	s.Comments = append(s.Comments, Comment{ID: s.next(), Body: commentBody(body), Login: cmp.Or(s.Person, s.App+"[bot]")})
	w.WriteHeader(http.StatusCreated)
	s.answer(w, map[string]string{})
}

func (s *Stub) patchComment(w http.ResponseWriter, path string, body []byte) {
	id, err := strconv.ParseInt(path[strings.LastIndex(path, "/")+1:], 10, 64)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	for index := range s.Comments {
		if s.Comments[index].ID == id {
			s.Comments[index].Body = commentBody(body)
			s.answer(w, map[string]string{})
			return
		}
	}
	w.WriteHeader(http.StatusNotFound)
}

func (s *Stub) listComments(w http.ResponseWriter, r *http.Request) {
	size, err := strconv.Atoi(r.URL.Query().Get("per_page"))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	type comment struct {
		ID        int64   `json:"id"`
		Node      string  `json:"node_id"`
		Body      string  `json:"body"`
		User      account `json:"user"`
		CreatedAt string  `json:"created_at,omitempty"`
		UpdatedAt string  `json:"updated_at,omitempty"`
	}
	listed := []comment{}
	start := (page - 1) * size
	for index := start; index >= 0 && index < len(s.Comments) && index < start+size; index++ {
		stored := s.Comments[index]
		listed = append(listed, comment{stored.ID, stored.node(), stored.Body, accountOf(stored.Login), stamp(stored.CreatedAt), stamp(stored.UpdatedAt)})
	}
	s.answer(w, listed)
}

// account is an account as the REST API names it.
type account struct {
	Login string `json:"login"`
	Type  string `json:"type"`
}

func accountOf(login string) account {
	kind := "User"
	if strings.HasSuffix(login, "[bot]") {
		kind = "Bot"
	}
	return account{login, kind}
}

// answerQuery answers a GraphQL query, and one for a comment by its node id as
// GitHub does: a comment no one edited has no time and no editor, an App is
// named without the [bot] of its login, and an id that names nothing answers
// 200 with a null node and an error.
func (s *Stub) answerQuery(w http.ResponseWriter, body []byte) {
	var request struct {
		Query     string `json:"query"`
		Variables struct {
			ID     string `json:"id"`
			Number int    `json:"number"`
		} `json:"variables"`
	}
	if err := json.Unmarshal(body, &request); err != nil || !strings.HasPrefix(request.Query, "query") {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var month monthRequest
	if err := json.Unmarshal(body, &month); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	switch {
	case strings.Contains(request.Query, "field: UPDATED_AT"):
		s.answerUpdatedPulls(w, month)
		return
	case askedPulls.MatchString(request.Query):
		s.answerPullChecks(w, month)
		return
	}
	if strings.Contains(request.Query, "HEAD_REF_FORCE_PUSHED_EVENT") {
		s.answerForcePushes(w, request.Variables.Number)
		return
	}
	at := slices.IndexFunc(s.Comments, func(comment Comment) bool { return comment.node() == request.Variables.ID })
	if at < 0 {
		s.answer(w, map[string]any{"data": map[string]any{"node": nil}, "errors": []map[string]string{{"type": "NOT_FOUND"}}})
		return
	}
	stored := s.Comments[at]
	node := map[string]any{"databaseId": stored.ID, "body": stored.Body, "lastEditedAt": nil, "editor": nil}
	if !stored.UpdatedAt.Equal(stored.CreatedAt) {
		node["lastEditedAt"] = stamp(stored.UpdatedAt)
		if stored.Editor != "" {
			editor := accountOf(stored.Editor)
			node["editor"] = map[string]string{"__typename": editor.Type, "login": strings.TrimSuffix(editor.Login, "[bot]")}
		}
	}
	s.answer(w, map[string]any{"data": map[string]any{"node": node}})
}

// answerForcePushes answers the heads that force pushes replaced, null for one
// that GitHub no longer holds.
func (s *Stub) answerForcePushes(w http.ResponseWriter, number int) {
	nodes := []map[string]any{}
	more := false
	if at := slices.IndexFunc(s.Pulls, func(pull Pull) bool { return pull.Number == number }); at >= 0 {
		more = s.Pulls[at].ReplacedMore
		if s.Pulls[at].ReplacedGone {
			nodes = append(nodes, map[string]any{"beforeCommit": nil})
		}
		for _, commits := range s.Pulls[at].Replaced {
			nodes = append(nodes, map[string]any{"beforeCommit": map[string]string{"oid": commits[len(commits)-1]}})
		}
	}
	s.answer(w, map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": map[string]any{
		"baseRefOid":    strings.Repeat("b", 40),
		"timelineItems": map[string]any{"pageInfo": map[string]bool{"hasPreviousPage": more}, "nodes": nodes},
	}}}})
}

// replacedBy is what a comparison lists for a head that a force push replaced,
// nil for any other commit.
func (s *Stub) replacedBy(head string) []map[string]string {
	for _, pull := range s.Pulls {
		for _, commits := range pull.Replaced {
			if commits[len(commits)-1] != head {
				continue
			}
			var listed []map[string]string
			for _, sha := range commits {
				listed = append(listed, map[string]string{"sha": sha})
			}
			return listed
		}
	}
	return nil
}

// stamp is a time as GitHub writes it, empty for none.
func stamp(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.UTC().Format(time.RFC3339)
}

func (s *Stub) listCommits(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	size, err := strconv.Atoi(query.Get("per_page"))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	page, err := strconv.Atoi(query.Get("page"))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	dates := s.Commits[query.Get("path")]
	listed := []map[string]any{}
	for index := (page - 1) * size; index >= 0 && index < len(dates) && index < page*size; index++ {
		listed = append(listed, map[string]any{"commit": map[string]any{"committer": map[string]string{"date": dates[index].Format(time.RFC3339)}}})
	}
	s.answer(w, listed)
}

// readFile answers as the contents API does for one file, by its path from
// the repository's root. The path is read as it was sent: a / escaped as %2F
// names no file here, since whether GitHub reads one as a directory is not
// known, so a reader that sends one fails its tests.
func (s *Stub) readFile(w http.ResponseWriter, escaped, ref string) {
	_, sent, _ := strings.Cut(escaped, "/contents/")
	name, err := url.PathUnescape(sent)
	if err != nil || strings.Contains(strings.ToUpper(sent), "%2F") {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	files, pinned := s.FilesAt[ref]
	if !pinned {
		files = s.Files
	}
	content, found := files[name]
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(content))
	s.answer(w, map[string]string{"type": "file", "encoding": "base64", "content": encoded + "\n"})
}

// readBranch answers as the git refs API does for one branch.
func (s *Stub) readBranch(w http.ResponseWriter, branch string) {
	head, found := s.Branches[branch]
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	s.answer(w, map[string]any{"ref": "refs/heads/" + branch, "object": map[string]string{"sha": head, "type": "commit"}})
}

func (s *Stub) readRepository(w http.ResponseWriter) {
	if s.Private == nil {
		s.answer(w, map[string]string{})
		return
	}
	s.answer(w, map[string]bool{"private": *s.Private})
}
