package scmtest

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const (
	azureOrganization = "/fabrikam"
	azureProject      = "7484f783-66a3-4f27-b7cd-6b08b0b077ed"
	azureRepository   = "3411ebc1-d5aa-464f-9615-0b527bc66719"
	// AzurePullRequest is the pull request's id on the stub.
	AzurePullRequest = 22
	// AzureTarget is the branch it merges into.
	AzureTarget = "main"
)

// Thread is a stored comment thread, by its first comment.
type Thread struct {
	ID     int64
	Status string
	Body   string
	// Type is the first comment's type, text when empty.
	Type string
	// AuthorID is who wrote the first comment.
	AuthorID string
	// CommentDeleted says a person deleted the first comment and a reply
	// stands, and Deleted that no comment is left.
	CommentDeleted, Deleted bool
}

// Azure is one repository on a fake Azure DevOps organization. Its routes and
// its answers follow learn.microsoft.com as read on December 22, 2026: pull
// request threads, thread comments, pull requests, refs, items and
// repositories of the Git API. The page on thread comments does not say how
// an edit of another account's comment ends, so the 403 here is an
// assumption. No test ran on a real organization.
type Azure struct {
	Server *httptest.Server
	// Fail maps "METHOD path-part" to a status the stub answers instead.
	Fail map[string]int

	mu    sync.Mutex
	Token string
	// Personal says the token is a person's, which comes as the password of
	// basic authentication.
	Personal bool
	UserID   string
	Threads  []Thread
	Requests []string
	// Files maps a commit, then a path, to the file at that commit.
	Files map[string]map[string]string
	// Branches maps a branch to the commit at its head.
	Branches map[string]string
	// Fork says the pull request's source is another repository.
	Fork bool
	// Target is the branch the pull request merges into, and TargetSHA the
	// commit there at the last merge.
	Target, TargetSHA string
	// Statuses are the pull request's statuses, oldest first, each with its
	// genre and its name joined by a slash. A commit's place in Pushes is its
	// iteration.
	Statuses []CommitStatus
	Pushes   []string
	// Closed says the pull request is completed.
	Closed bool
	// Visibility is the project's field. Empty leaves it out of the answer.
	Visibility string
	nextID     int64
}

// NewAzure starts a stub and stops it with the test.
func NewAzure(t *testing.T) *Azure {
	t.Helper()
	stub := &Azure{
		Token:    "stub-azure-token",
		UserID:   "d6245f20-2af8-44f4-9451-8107cb2767db",
		Fail:     map[string]int{},
		Files:    map[string]map[string]string{},
		Branches: map[string]string{},
		Target:   AzureTarget,
		nextID:   140,
	}
	stub.Server = httptest.NewServer(stub)
	t.Cleanup(stub.Server.Close)
	return stub
}

// Collection is the value System.CollectionUri holds, with its slash.
func (s *Azure) Collection() string { return s.Server.URL + azureOrganization + "/" }

// Project and Repository are the ids the pipeline's variables hold.
func (s *Azure) Project() string { return azureProject }

// Page is the address of the pull request's page.
func (s *Azure) Page() string {
	return fmt.Sprintf("%s/shop/_git/widgets/pullrequest/%d", s.Server.URL+azureOrganization, AzurePullRequest)
}

// Repository is Build.Repository.ID.
func (s *Azure) Repository() string { return azureRepository }

// Writes returns the requests that were not GETs.
func (s *Azure) Writes() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(s.Requests), func(line string) bool {
		return strings.HasPrefix(line, http.MethodGet)
	})
}

// ServeHTTP answers the routes the adapter calls.
func (s *Azure) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Requests = append(s.Requests, r.Method+" "+r.URL.RequestURI())
	authorization := "Bearer " + s.Token
	if s.Personal {
		authorization = "Basic " + base64.StdEncoding.EncodeToString([]byte(":"+s.Token))
	}
	if r.Header.Get("Authorization") != authorization {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	for rule, status := range s.Fail {
		if method, part, _ := strings.Cut(rule, " "); r.Method == method && strings.Contains(r.URL.Path, part) {
			w.WriteHeader(status)
			return
		}
	}
	const repositories = "/_apis/git/repositories/"
	path, routed := strings.CutPrefix(r.URL.Path, azureOrganization+"/"+azureProject+repositories+azureRepository)
	if !routed {
		path, routed = strings.CutPrefix(r.URL.Path, azureOrganization+"/shop"+repositories+"widgets")
	}
	body, err := io.ReadAll(r.Body)
	if err != nil || !routed || r.URL.Query().Get("api-version") != "7.0" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	threads := fmt.Sprintf("/pullRequests/%d/threads", AzurePullRequest)
	switch {
	case path == "" && r.Method == http.MethodGet:
		s.readRepository(w)
	case path == fmt.Sprintf("/pullrequests/%d", AzurePullRequest) && r.Method == http.MethodGet:
		s.readPull(w)
	case path == strings.TrimSuffix(threads, "threads")+"iterations" && r.Method == http.MethodGet:
		s.listIterations(w)
	case path == strings.TrimSuffix(threads, "threads")+"statuses" && r.Method == http.MethodGet:
		s.listStatuses(w)
	case path == threads && r.Method == http.MethodGet:
		s.listThreads(w)
	case path == threads && r.Method == http.MethodPost:
		s.createThread(w, body)
	case strings.HasPrefix(path, threads+"/") && r.Method == http.MethodPatch:
		s.updateThread(w, strings.TrimPrefix(path, threads+"/"), body)
	case path == "/refs" && r.Method == http.MethodGet:
		s.listRefs(w, r)
	case path == "/items" && r.Method == http.MethodGet:
		s.readItem(w, r)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (s *Azure) answer(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8; api-version=7.0")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		panic(fmt.Sprintf("scmtest: %v", err))
	}
}

func (s *Azure) thread(thread Thread) map[string]any {
	kind := thread.Type
	if kind == "" {
		kind = "text"
	}
	comment := map[string]any{
		"id": 1, "parentCommentId": 0, "commentType": kind, "usersLiked": []string{},
		"author": map[string]string{"id": thread.AuthorID, "displayName": "shop Build Service (fabrikam)"},
	}
	if thread.CommentDeleted || thread.Deleted {
		// The API leaves a deleted comment's text out.
		comment["isDeleted"] = true
	} else {
		comment["content"] = thread.Body
	}
	answer := map[string]any{
		"id": thread.ID, "comments": []any{comment}, "threadContext": nil, "pullRequestThreadContext": nil,
		"properties": map[string]any{}, "isDeleted": thread.Deleted,
	}
	if thread.Status != "" {
		answer["status"] = thread.Status
	}
	return answer
}

func (s *Azure) listThreads(w http.ResponseWriter) {
	list := []any{}
	for _, thread := range s.Threads {
		list = append(list, s.thread(thread))
	}
	s.answer(w, map[string]any{"value": list, "count": len(list)})
}

// azureThreadRequest is what a request states of a thread or of a comment.
type azureThreadRequest struct {
	Status   string `json:"status"`
	Content  string `json:"content"`
	Comments []struct {
		Content     string `json:"content"`
		CommentType string `json:"commentType"`
	} `json:"comments"`
}

func (s *Azure) createThread(w http.ResponseWriter, body []byte) {
	var request azureThreadRequest
	if json.Unmarshal(body, &request) != nil || len(request.Comments) != 1 || request.Comments[0].Content == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.nextID++
	thread := Thread{ID: s.nextID, Status: request.Status, Body: request.Comments[0].Content, Type: request.Comments[0].CommentType, AuthorID: s.UserID}
	s.Threads = append(s.Threads, thread)
	s.answer(w, s.thread(thread))
}

// updateThread takes a new status at threads/{id} and a new text at
// threads/{id}/comments/1.
func (s *Azure) updateThread(w http.ResponseWriter, path string, body []byte) {
	number, comment, ofComment := strings.Cut(path, "/comments/")
	id, err := strconv.ParseInt(number, 10, 64)
	index := slices.IndexFunc(s.Threads, func(thread Thread) bool { return thread.ID == id })
	var request azureThreadRequest
	switch {
	case err != nil || index < 0 || ofComment && comment != "1":
		w.WriteHeader(http.StatusNotFound)
		return
	case json.Unmarshal(body, &request) != nil:
		w.WriteHeader(http.StatusBadRequest)
		return
	case ofComment && s.Threads[index].AuthorID != s.UserID:
		w.WriteHeader(http.StatusForbidden)
		return
	case ofComment:
		s.Threads[index].Body = request.Content
	default:
		s.Threads[index].Status = request.Status
	}
	s.answer(w, s.thread(s.Threads[index]))
}

func (s *Azure) readPull(w http.ResponseWriter) {
	status := "active"
	if s.Closed {
		status = "completed"
	}
	answer := map[string]any{
		"pullRequestId": AzurePullRequest, "status": status, "targetRefName": "refs/heads/" + s.Target, "sourceRefName": "refs/heads/change",
		"lastMergeTargetCommit": map[string]string{"commitId": s.TargetSHA},
	}
	if s.Fork {
		answer["forkSource"] = map[string]any{"name": "refs/heads/change", "repository": map[string]string{"name": "widgets.fork"}}
	}
	s.answer(w, answer)
}

func (s *Azure) listIterations(w http.ResponseWriter) {
	list := []any{}
	for i, commit := range s.Pushes {
		list = append(list, map[string]any{"id": i + 1, "sourceRefCommit": map[string]string{"commitId": commit}})
	}
	s.answer(w, map[string]any{"value": list, "count": len(list)})
}

func (s *Azure) listStatuses(w http.ResponseWriter) {
	list := []any{}
	for i, status := range s.Statuses {
		slash := strings.LastIndex(status.Name, "/")
		answer := map[string]any{"id": i + 1, "state": status.State, "context": map[string]string{"genre": status.Name[:max(slash, 0)], "name": status.Name[slash+1:]}}
		if push := slices.Index(s.Pushes, status.Commit); push >= 0 {
			answer["iterationId"] = push + 1
		}
		list = append(list, answer)
	}
	s.answer(w, map[string]any{"value": list, "count": len(list)})
}

// listRefs gives every branch that starts with the filter, by name.
func (s *Azure) listRefs(w http.ResponseWriter, r *http.Request) {
	list := []any{}
	names := make([]string, 0, len(s.Branches))
	for name := range s.Branches {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if strings.HasPrefix("heads/"+name, r.URL.Query().Get("filter")) {
			list = append(list, map[string]string{"name": "refs/heads/" + name, "objectId": s.Branches[name]})
		}
	}
	s.answer(w, map[string]any{"value": list, "count": len(list)})
}

// readItem answers as the items API does for one path at a commit, with the
// content when the request asks for it.
func (s *Azure) readItem(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if query.Get("versionDescriptor.versionType") != "commit" || query.Get("$format") != "json" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	commit, path := query.Get("versionDescriptor.version"), query.Get("path")
	content, found := s.Files[commit][strings.TrimPrefix(path, "/")]
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	item := map[string]any{"objectId": commit, "gitObjectType": "blob", "commitId": commit, "path": path}
	if query.Get("includeContent") == "true" {
		item["content"] = content
	}
	s.answer(w, item)
}

func (s *Azure) readRepository(w http.ResponseWriter) {
	project := map[string]any{"id": azureProject, "name": "shop", "state": "wellFormed"}
	if s.Visibility != "" {
		project["visibility"] = s.Visibility
	}
	s.answer(w, map[string]any{"id": azureRepository, "name": "widgets", "project": project})
}
