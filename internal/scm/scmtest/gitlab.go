package scmtest

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	gitLabRoot    = "/api/v4"
	gitLabProject = "4242"
	gitLabMaxPage = 100
	// GitLabRequest is the merge request's IID on the stub.
	GitLabRequest = 7
	// GitLabPath is the project's path, which the API takes in place of its
	// id.
	GitLabPath = "example/tools/widgets"
)

// Note is a stored merge request note.
type Note struct {
	ID       int64
	Body     string
	AuthorID int64
	System   bool
	// Request is the merge request it is on, GitLabRequest for zero.
	Request int
	// UpdatedAt is when it last changed.
	UpdatedAt time.Time
}

func (n Note) on() int { return cmp.Or(n.Request, GitLabRequest) }

// GitLab is one project on a fake GitLab REST API v4. Its routes and answers
// follow docs.gitlab.com as read on November 1, 2026. e2e/gitlab runs the
// same report on a self-managed GitLab CE; this fake stays for the fast tests.
type GitLab struct {
	Server *httptest.Server
	// Fail maps "METHOD path-part" to a status the stub answers instead.
	Fail map[string]int

	mu       sync.Mutex
	Token    string
	Project  string
	UserID   int64
	Notes    []Note
	Requests []string
	// Files maps a ref, then a path, to the file at that commit.
	Files map[string]map[string]string
	// Branches maps a branch to the commit at its head.
	Branches map[string]string
	// Statuses are the statuses of every commit, oldest first.
	Statuses []CommitStatus
	// Visibility is the project's field. Empty leaves it out of the answer.
	Visibility string
	// Head is the merge request's head, Target the branch it merges into,
	// Closed says it is no longer open, and Fork that its source is another
	// project.
	Head, Target string
	Closed, Fork bool
	// JobToken is a job's own token, which the stub takes in JOB-TOKEN for
	// the reads GitLab lets one make. Empty takes none.
	JobToken string
	// Landed are the commits merge requests merged as, by commit.
	Landed map[string]Landed
	// Merges are the project's other merge requests, each merged or not.
	Merges []MergeRequest
	// ListDate, when set, is the Date header of each answer of the project's
	// list of merge requests, GitLab's own clock.
	ListDate time.Time
	// ListFails, when set, is the status of each answer of that list.
	ListFails int
	nextID    int64
}

// MergeRequest is a merge request as GitLab's API states one. An empty commit
// is null in the answer, and a zero MergedAt too.
type MergeRequest struct {
	Number                                int
	State                                 string
	MergedAt                              time.Time
	Head, MergeCommitSHA, SquashCommitSHA string
	// Commits are the commits of its branch, its head aside.
	Commits     []string
	Description string
	// Title is its title, and Base the commit its changes start from.
	Title, Base string
	// Target is the branch it merges into, main for none.
	Target string
	// UpdatedAt and ClosedAt are what the project's list states. A zero
	// UpdatedAt is the instant it merged or closed, and a zero ClosedAt null.
	UpdatedAt, ClosedAt time.Time
}

// NewGitLab starts a stub and stops it with the test.
func NewGitLab(t *testing.T) *GitLab {
	t.Helper()
	stub := &GitLab{
		Token:    "stub-gitlab-token",
		Project:  gitLabProject,
		UserID:   900,
		Fail:     map[string]int{},
		Files:    map[string]map[string]string{},
		Branches: map[string]string{},
		nextID:   3000,
	}
	stub.Server = httptest.NewServer(stub)
	t.Cleanup(stub.Server.Close)
	return stub
}

// API is the value CI_API_V4_URL holds.
func (s *GitLab) API() string {
	return s.Server.URL + gitLabRoot
}

// Writes returns the requests that were not GETs.
func (s *GitLab) Writes() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(s.Requests), func(line string) bool {
		return strings.HasPrefix(line, http.MethodGet)
	})
}

func (s *GitLab) failure(r *http.Request) int {
	for rule, status := range s.Fail {
		method, part, _ := strings.Cut(rule, " ")
		if r.Method == method && strings.Contains(r.URL.Path, part) {
			return status
		}
	}
	return 0
}

// ServeHTTP answers the routes the adapter calls.
func (s *GitLab) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Requests = append(s.Requests, r.Method+" "+r.URL.RequestURI())
	if r.Header.Get("PRIVATE-TOKEN") != s.Token && !s.takesJobToken(r) {
		s.message(w, http.StatusUnauthorized, "401 Unauthorized")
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
	path, routed := strings.CutPrefix(r.URL.Path, gitLabRoot)
	if !routed {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if path == "/user" && r.Method == http.MethodGet {
		s.answer(w, http.StatusOK, map[string]any{"id": s.UserID, "username": "project_4242_bot_a1b2c3", "bot": true})
		return
	}
	path = strings.Replace(path, "/projects/"+GitLabPath, "/projects/"+s.Project, 1)
	project, routed := strings.CutPrefix(path, "/projects/"+s.Project)
	if !routed {
		s.message(w, http.StatusNotFound, "404 Project Not Found")
		return
	}
	s.route(w, r, project, body)
}

func (s *GitLab) route(w http.ResponseWriter, r *http.Request, path string, body []byte) {
	own := fmt.Sprintf("/merge_requests/%d", GitLabRequest)
	on, note, noted := notesOf(path)
	switch {
	case path == "/merge_requests" && r.Method == http.MethodGet:
		s.listMerges(w, r)
	case jobTokenRead.MatchString(path) && r.Method == http.MethodGet && len(s.Merges) > 0:
		s.readMerges(w, r, jobTokenRead.FindStringSubmatch(path))
	case commitRead.MatchString(path) && r.Method == http.MethodGet:
		s.readCommit(w, commitRead.FindStringSubmatch(path)[1])
	case path == "" && r.Method == http.MethodGet:
		s.readProject(w)
	case path == own && r.Method == http.MethodGet:
		s.readRequest(w)
	case strings.HasPrefix(path, "/repository/commits/") && strings.HasSuffix(path, "/statuses") && r.Method == http.MethodGet:
		s.listStatuses(w, r)
	case noted && note == "" && r.Method == http.MethodGet:
		s.listNotes(w, r, on)
	case noted && note == "" && r.Method == http.MethodPost:
		s.createNote(w, on, body)
	case noted && note != "" && r.Method == http.MethodPut:
		s.updateNote(w, path, body)
	case strings.HasPrefix(path, "/repository/files/") && r.Method == http.MethodGet:
		s.readFile(w, r)
	case strings.HasPrefix(path, "/repository/branches/") && r.Method == http.MethodGet:
		s.readBranch(w, strings.TrimPrefix(path, "/repository/branches/"))
	default:
		s.message(w, http.StatusNotFound, "404 Not Found")
	}
}

// notesPath is the notes of a merge request, or one of them.
var notesPath = regexp.MustCompile(`^/merge_requests/([0-9]+)/notes(?:/([0-9]+))?$`)

func notesOf(path string) (request int, note string, noted bool) {
	parts := notesPath.FindStringSubmatch(path)
	if parts == nil {
		return 0, "", false
	}
	request, err := strconv.Atoi(parts[1])
	return request, parts[2], err == nil
}

func (s *GitLab) answer(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		panic(fmt.Sprintf("scmtest: %v", err))
	}
}

func (s *GitLab) message(w http.ResponseWriter, status int, text string) {
	s.answer(w, status, map[string]string{"message": text})
}

func (s *GitLab) noteAnswer(note Note) map[string]any {
	return map[string]any{
		"id":   note.ID,
		"body": note.Body,
		"author": map[string]any{
			"id":       note.AuthorID,
			"username": fmt.Sprintf("user_%d", note.AuthorID),
			"state":    "active",
		},
		"system":        note.System,
		"noteable_type": "MergeRequest",
		"noteable_iid":  note.on(),
		"updated_at":    note.UpdatedAt.UTC().Format(gitLabInstant),
		"internal":      false,
	}
}

// listNotes pages as GitLab does: at most 100 at a time, newest first unless
// the request asks for sort=asc.
func (s *GitLab) listNotes(w http.ResponseWriter, r *http.Request, on int) {
	query := r.URL.Query()
	size, err := strconv.Atoi(query.Get("per_page"))
	if err != nil {
		size = 20
	}
	page, err := strconv.Atoi(query.Get("page"))
	if err != nil {
		page = 1
	}
	size = min(size, gitLabMaxPage)
	ordered := slices.DeleteFunc(slices.Clone(s.Notes), func(note Note) bool { return note.on() != on })
	if query.Get("sort") != "asc" {
		slices.Reverse(ordered)
	}
	listed := []map[string]any{}
	start := (page - 1) * size
	for index := start; index >= 0 && index < len(ordered) && index < start+size; index++ {
		listed = append(listed, s.noteAnswer(ordered[index]))
	}
	s.answer(w, http.StatusOK, listed)
}

func noteBody(body []byte) string {
	var request struct {
		Body string `json:"body"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		return ""
	}
	return request.Body
}

func (s *GitLab) createNote(w http.ResponseWriter, on int, body []byte) {
	s.nextID++
	note := Note{ID: s.nextID, Body: noteBody(body), AuthorID: s.UserID, Request: on, UpdatedAt: time.Now()}
	s.touch(on)
	s.Notes = append(s.Notes, note)
	s.answer(w, http.StatusCreated, s.noteAnswer(note))
}

// updateNote refuses another user's note, as it does for a token below the
// Maintainer role.
func (s *GitLab) updateNote(w http.ResponseWriter, path string, body []byte) {
	id, err := strconv.ParseInt(path[strings.LastIndex(path, "/")+1:], 10, 64)
	if err != nil {
		s.message(w, http.StatusNotFound, "404 Not found")
		return
	}
	for index := range s.Notes {
		if s.Notes[index].ID != id {
			continue
		}
		if s.Notes[index].AuthorID != s.UserID {
			s.message(w, http.StatusForbidden, "403 Forbidden")
			return
		}
		s.Notes[index].Body, s.Notes[index].UpdatedAt = noteBody(body), time.Now()
		s.touch(s.Notes[index].on())
		s.answer(w, http.StatusOK, s.noteAnswer(s.Notes[index]))
		return
	}
	s.message(w, http.StatusNotFound, "404 Not found")
}

// touch dates a merge request's last change now, as a write of a note on it does.
// GitLab leaves out a change within a minute of the last one.
func (s *GitLab) touch(on int) {
	for index := range s.Merges {
		if s.Merges[index].Number == on {
			s.Merges[index].UpdatedAt = time.Now()
		}
	}
}

// readFile answers as the repository files API does for one file. The API
// takes the file's path as one segment, each / escaped as %2F, so a path sent
// with a / of its own names no file.
func (s *GitLab) readFile(w http.ResponseWriter, r *http.Request) {
	_, sent, _ := strings.Cut(r.URL.EscapedPath(), "/repository/files/")
	path, err := url.PathUnescape(sent)
	if err != nil || strings.Contains(sent, "/") {
		s.message(w, http.StatusNotFound, "404 File Not Found")
		return
	}
	ref := r.URL.Query().Get("ref")
	if ref == "" {
		s.message(w, http.StatusBadRequest, "ref is missing")
		return
	}
	content, found := s.Files[ref][path]
	if !found {
		s.message(w, http.StatusNotFound, "404 File Not Found")
		return
	}
	s.answer(w, http.StatusOK, map[string]any{
		"file_name": path,
		"file_path": path,
		"size":      len(content),
		"encoding":  "base64",
		"content":   base64.StdEncoding.EncodeToString([]byte(content)),
		"ref":       ref,
	})
}

// readBranch answers as the repository branches API does.
func (s *GitLab) readBranch(w http.ResponseWriter, branch string) {
	head, found := s.Branches[branch]
	if !found {
		s.message(w, http.StatusNotFound, "404 Branch Not Found")
		return
	}
	s.answer(w, http.StatusOK, map[string]any{"name": branch, "commit": map[string]string{"id": head}})
}

// readRequest answers as the merge requests API does for one, with the fields
// the adapter reads.
func (s *GitLab) readRequest(w http.ResponseWriter) {
	state, source := "opened", 4242
	if s.Closed {
		state = "merged"
	}
	if s.Fork {
		source = 4343
	}
	s.answer(w, http.StatusOK, map[string]any{
		"iid": GitLabRequest, "state": state, "sha": s.Head, "target_branch": s.Target, "source_branch": "change",
		"project_id": 4242, "target_project_id": 4242, "source_project_id": source, "description": nil,
		"diff_refs": map[string]string{"base_sha": s.Branches[s.Target], "head_sha": s.Head, "start_sha": s.Branches[s.Target]},
	})
}

func (s *GitLab) readProject(w http.ResponseWriter) {
	project := map[string]any{"id": s.Project, "default_branch": "main"}
	if s.Visibility != "" {
		project["visibility"] = s.Visibility
	}
	s.answer(w, http.StatusOK, project)
}

// listStatuses answers as GitLab's list of a commit's statuses does, for one
// name and the highest id first, which is all the adapter asks.
func (s *GitLab) listStatuses(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if query.Get("order_by") != "id" || query.Get("sort") != "desc" || query.Get("per_page") != "1" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	list := []any{}
	for _, status := range slices.Backward(s.Statuses) {
		if len(list) == 0 && status.Name == query.Get("name") && status.Commit == commitOf(r.URL.Path) {
			list = append(list, map[string]string{"name": status.Name, "status": status.State})
		}
	}
	s.answer(w, http.StatusOK, list)
}

// jobTokenRead are the reads of merge requests that GitLab's page on the CI/CD
// job token lists, and that merged makes: a commit's merge requests, one merge
// request, and the project's.
var jobTokenRead = regexp.MustCompile(`^/(?:repository/commits/([0-9a-f]{40})/merge_requests|merge_requests/([0-9]+)|merge_requests)$`)

// commitRead is the read of one commit, which a job token may do too.
var commitRead = regexp.MustCompile(`^/repository/commits/([0-9a-f]{40})$`)

// Landed is a commit by its message and its parents.
type Landed struct {
	Message string
	Parents []string
}

func (s *GitLab) readCommit(w http.ResponseWriter, sha string) {
	landed, found := s.Landed[sha]
	if !found {
		s.message(w, http.StatusNotFound, "404 Commit Not Found")
		return
	}
	s.answer(w, http.StatusOK, map[string]any{"id": sha, "message": landed.Message, "parent_ids": landed.Parents})
}

// listMerges answers a page of the project's merge requests in one state, the
// latest change first, as GitLab orders them by updated_at.
func (s *GitLab) listMerges(w http.ResponseWriter, r *http.Request) {
	if s.ListFails != 0 {
		w.WriteHeader(s.ListFails)
		return
	}
	query := r.URL.Query()
	var after time.Time
	var err error
	if since := query.Get("updated_after"); since != "" {
		after, err = time.Parse(time.RFC3339, since)
	}
	if err != nil || query.Get("order_by") != "updated_at" || query.Get("sort") != "desc" {
		s.message(w, http.StatusBadRequest, "400 Bad request")
		return
	}
	changed := func(m MergeRequest) time.Time {
		for _, at := range []time.Time{m.UpdatedAt, m.MergedAt} {
			if !at.IsZero() {
				return at
			}
		}
		return m.ClosedAt
	}
	held := slices.DeleteFunc(slices.Clone(s.Merges), func(m MergeRequest) bool {
		state, target := query.Get("state"), query.Get("target_branch")
		return state != "all" && m.State != state || target != "" && cmp.Or(m.Target, "main") != target || changed(m).Before(after)
	})
	slices.SortStableFunc(held, func(a, b MergeRequest) int { return changed(b).Compare(changed(a)) })
	listed := []map[string]any{}
	for _, request := range held {
		answer := request.answer()
		answer["updated_at"] = changed(request).Format(gitLabInstant)
		answer["merged_at"], answer["closed_at"] = nil, nil
		if !request.MergedAt.IsZero() {
			answer["merged_at"] = request.MergedAt.Format(gitLabInstant)
		}
		if !request.ClosedAt.IsZero() {
			answer["closed_at"] = request.ClosedAt.Format(gitLabInstant)
		}
		listed = append(listed, answer)
	}
	if !s.ListDate.IsZero() {
		w.Header().Set("Date", s.ListDate.UTC().Format(http.TimeFormat))
	}
	size, _ := strconv.Atoi(query.Get("per_page"))
	page, _ := strconv.Atoi(query.Get("page"))
	first := min(max(page-1, 0)*size, len(listed))
	s.answer(w, http.StatusOK, listed[first:min(first+size, len(listed))])
}

// gitLabInstant is the form of an instant in GitLab's API.
const gitLabInstant = "2006-01-02T15:04:05.000Z07:00"

func (s *GitLab) takesJobToken(r *http.Request) bool {
	path, _ := strings.CutPrefix(r.URL.Path, gitLabRoot+"/projects/"+s.Project)
	return s.JobToken != "" && r.Header.Get("JOB-TOKEN") == s.JobToken && r.Method == http.MethodGet && (jobTokenRead.MatchString(path) || commitRead.MatchString(path))
}

// readMerges answers a commit's merge requests, or one merge request. The list
// leaves merged_at out, as GitLab's page of it does.
func (s *GitLab) readMerges(w http.ResponseWriter, r *http.Request, match []string) {
	if match[2] != "" {
		for _, request := range s.Merges {
			if strconv.Itoa(request.Number) == match[2] {
				answer := request.answer()
				answer["merged_at"] = nil
				if !request.MergedAt.IsZero() {
					answer["merged_at"] = request.MergedAt.Format(gitLabInstant)
				}
				s.answer(w, http.StatusOK, answer)
				return
			}
		}
		s.message(w, http.StatusNotFound, "404 Not found")
		return
	}
	query := r.URL.Query()
	size, _ := strconv.Atoi(query.Get("per_page"))
	page, _ := strconv.Atoi(query.Get("page"))
	listed := []map[string]any{}
	for _, request := range s.Merges {
		held := append([]string{request.Head, request.MergeCommitSHA, request.SquashCommitSHA}, request.Commits...)
		if slices.Contains(held, match[1]) && (query.Get("state") == "" || query.Get("state") == request.State) {
			listed = append(listed, request.answer())
		}
	}
	first := min(max(page-1, 0)*size, len(listed))
	s.answer(w, http.StatusOK, listed[first:min(first+size, len(listed))])
}

func (m MergeRequest) answer() map[string]any {
	optional := func(text string) any {
		if text == "" {
			return nil
		}
		return text
	}
	return map[string]any{
		"iid": m.Number, "state": m.State, "sha": m.Head, "description": optional(m.Description), "title": m.Title, "diff_refs": map[string]string{"base_sha": m.Base}, "project_id": 4242, "target_project_id": 4242,
		"target_branch": cmp.Or(m.Target, "main"), "merge_commit_sha": optional(m.MergeCommitSHA), "squash_commit_sha": optional(m.SquashCommitSHA),
	}
}
