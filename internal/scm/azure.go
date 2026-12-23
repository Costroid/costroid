package scm

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/Costroid/costroid/internal/vcs"
)

// azureVersion is the REST API's version. Azure DevOps Services takes it, and
// so does Azure DevOps Server from 2022 on
// (https://learn.microsoft.com/en-us/azure/devops/integrate/concepts/rest-api-versioning,
// read 2026-12-22).
const azureVersion = "api-version=7.0"

// maxAzureRefs is the most refs one answer lists.
const maxAzureRefs = 1000

// AzureOptions configures an Azure DevOps adapter.
type AzureOptions struct {
	// Collection is the address of the organization, such as
	// https://dev.azure.com/fabrikam, or of a collection on an Azure DevOps
	// Server. It has no default, so a server's token never reaches
	// dev.azure.com.
	Collection string
	// Project and Repository are the ids the pipeline states, which stay
	// when a name changes, or their names as an address holds them,
	// percent-encoded.
	Project    string
	Repository string
	// Tokens gives the pipeline job's own token, System.AccessToken, or a
	// person's when Personal is set.
	Tokens TokenSource
	// Personal says the token is a personal access token, which goes in the
	// password of basic authentication.
	Personal bool
	// Client is as in GitHubOptions.
	Client *http.Client
}

// Azure is the Reporter for one Azure Repos repository. It has run against a
// stub built from Microsoft's documentation, and on no organization and no
// Azure DevOps Server yet.
type Azure struct {
	collection string
	repository string
	tokens     TokenSource
	personal   bool
	client     *http.Client
}

// NewAzure returns the adapter. The token never travels over plain HTTP,
// except to a loopback address.
func NewAzure(options AzureOptions) (*Azure, error) {
	if !azureName(options.Project) || !azureName(options.Repository) {
		return nil, errors.New("scm: the project or the repository is neither an id nor a name Azure DevOps gives")
	}
	if err := CheckRoot(options.Collection); err != nil {
		return nil, err
	}
	if options.Client == nil {
		return nil, errNoClient
	}
	return &Azure{
		collection: strings.TrimRight(options.Collection, "/"),
		repository: "/" + options.Project + "/_apis/git/repositories/" + options.Repository,
		tokens:     options.Tokens,
		personal:   options.Personal,
		client:     bounded(options.Client),
	}, nil
}

// do sends one request to the repository's part of the API. The path has a
// query of its own or none.
func (a *Azure) do(ctx context.Context, method, path string, in, out any) error {
	token, err := a.tokens.Token(ctx)
	if err != nil {
		return err
	}
	join := "?"
	if strings.Contains(path, "?") {
		join = "&"
	}
	authorization := "Bearer " + token
	if a.personal {
		authorization = "Basic " + base64.StdEncoding.EncodeToString([]byte(":"+token))
	}
	headers := map[string]string{"Authorization": authorization, "Accept": "application/json"}
	return exchange(ctx, a.client, method, a.collection, a.repository+path+join+azureVersion, headers, in, out)
}

// PostCheck posts nothing. Azure Repos has pull request statuses, and none of
// their states says that a verdict could not be proven: succeeded says more,
// notApplicable lifts the branch policy that asks for the status, and any
// other keeps every good change from merging. The verdict is the build's
// result, which the policy that starts the build already reads.
func (a *Azure) PostCheck(context.Context, CheckRun) (int64, error) {
	return 0, ErrNoCheck
}

// UpdateCheck sends nothing, because PostCheck creates no check.
func (a *Azure) UpdateCheck(context.Context, int64, CheckRun) error {
	return ErrNoCheck
}

// The states of a comment thread that this adapter sets. A thread in any other
// state but pending is one a person resolved.
const (
	threadActive  = "active"
	threadPending = "pending"
	threadClosed  = "closed"
)

type azureThread struct {
	ID        int64          `json:"id,omitempty"`
	Status    string         `json:"status,omitempty"`
	IsDeleted bool           `json:"isDeleted,omitempty"`
	Comments  []azureComment `json:"comments,omitempty"`
}

type azureComment struct {
	ID              int64  `json:"id,omitempty"`
	ParentCommentID int64  `json:"parentCommentId"`
	Content         string `json:"content"`
	CommentType     string `json:"commentType"`
	IsDeleted       bool   `json:"isDeleted,omitempty"`
}

// opensWith reports a thread whose first comment a person or a build wrote,
// still stands, and opens with marker.
func (t azureThread) opensWith(marker string) bool {
	if t.IsDeleted || len(t.Comments) == 0 {
		return false
	}
	first := t.Comments[0]
	return !first.IsDeleted && first.CommentType == "text" && strings.HasPrefix(first.Content, marker)
}

// UpsertComment is UpsertThread for a comment that asks nothing of anyone.
func (a *Azure) UpsertComment(ctx context.Context, pullRequest int, marker, body string) error {
	return a.UpsertThread(ctx, pullRequest, marker, body, false)
}

// UpsertThread edits the first comment of the thread that opens with marker,
// or starts the thread when there is none, as after a person deleted it. The
// thread is active when someone must act and closed otherwise, so a branch
// policy that wants every comment resolved holds back a change that breaks a
// rule and no other. A thread a person resolved stays as they left it until
// someone must act again.
//
// The answer names no author this token can compare itself with, so a thread
// another account opened with the marker shows by the edit Azure Repos
// refuses, and is passed over. A search that failed posts nothing, so a pull
// request never holds a second thread.
func (a *Azure) UpsertThread(ctx context.Context, pullRequest int, marker, body string, act bool) error {
	threads := fmt.Sprintf("/pullRequests/%d/threads", pullRequest)
	var list struct {
		Value []azureThread `json:"value"`
	}
	if err := a.do(ctx, http.MethodGet, threads, nil, &list); err != nil {
		return err
	}
	for _, thread := range list.Value {
		if !thread.opensWith(marker) {
			continue
		}
		path := fmt.Sprintf("%s/%d", threads, thread.ID)
		content := struct {
			Content string `json:"content"`
		}{body}
		err := a.do(ctx, http.MethodPatch, fmt.Sprintf("%s/comments/%d", path, thread.Comments[0].ID), content, nil)
		if refused := new(StatusError); errors.As(err, &refused) && refused.Status == http.StatusForbidden {
			continue
		}
		if err != nil {
			return err
		}
		if status := threadStatus(thread.Status, act); status != thread.Status {
			return a.do(ctx, http.MethodPatch, path, azureThread{Status: status}, nil)
		}
		return nil
	}
	return a.do(ctx, http.MethodPost, threads, azureThread{
		Status:   threadStatus("", act),
		Comments: []azureComment{{Content: body, CommentType: "text"}},
	}, nil)
}

// threadStatus is the state a thread moves to from the one it is in.
func threadStatus(now string, act bool) string {
	switch {
	case act:
		return threadActive
	case now == "" || now == threadActive || now == threadPending:
		return threadClosed
	}
	return now
}

// HasComment reports whether a thread opens with marker. It cannot tell whose
// it is.
func (a *Azure) HasComment(ctx context.Context, pullRequest int, marker string) (bool, error) {
	var list struct {
		Value []azureThread `json:"value"`
	}
	if err := a.do(ctx, http.MethodGet, fmt.Sprintf("/pullRequests/%d/threads", pullRequest), nil, &list); err != nil {
		return false, err
	}
	for _, thread := range list.Value {
		if thread.opensWith(marker) {
			return true, nil
		}
	}
	return false, nil
}

// AzurePull is what a report holds the pipeline's variables against.
type AzurePull struct {
	// TargetBranch is the branch the pull request merges into, without
	// refs/heads/, and TargetSHA the commit at its head when Azure Repos
	// last made the merge commit.
	TargetBranch string
	TargetSHA    string
	// Fork says the change comes from another repository.
	Fork bool
	// Open says it is neither completed nor abandoned.
	Open bool
	// SourceBranch is the branch the change is on, and SourceSHA the commit
	// at its head at the last merge.
	SourceBranch, SourceSHA string
	Description             string
}

const branchPrefix = "refs/heads/"

// Pull reads one pull request.
func (a *Azure) Pull(ctx context.Context, number int) (AzurePull, error) {
	var answer struct {
		ID        int       `json:"pullRequestId"`
		Status    string    `json:"status"`
		Text      string    `json:"description"`
		SourceRef string    `json:"sourceRefName"`
		TargetRef string    `json:"targetRefName"`
		Fork      *struct{} `json:"forkSource"`
		Target    struct {
			CommitID string `json:"commitId"`
		} `json:"lastMergeTargetCommit"`
		Source struct {
			CommitID string `json:"commitId"`
		} `json:"lastMergeSourceCommit"`
	}
	if err := a.do(ctx, http.MethodGet, fmt.Sprintf("/pullrequests/%d", number), nil, &answer); err != nil {
		return AzurePull{}, err
	}
	branch, isBranch := strings.CutPrefix(answer.TargetRef, branchPrefix)
	if answer.ID != number || !isBranch || branch == "" {
		return AzurePull{}, fmt.Errorf("scm: the answer for pull request %d names no target branch", number)
	}
	pull := AzurePull{
		TargetBranch: branch, Fork: answer.Fork != nil, Open: answer.Status == "active", Description: answer.Text,
		SourceBranch: strings.TrimPrefix(answer.SourceRef, branchPrefix), SourceSHA: answer.Source.CommitID,
	}
	if vcs.IsCommit(answer.Target.CommitID) {
		pull.TargetSHA = answer.Target.CommitID
	}
	return pull, nil
}

// BranchHead reads the commit at the head of a branch. The API's filter gives
// every branch that starts with the name, so the answer is searched for the
// one that ends there too.
func (a *Azure) BranchHead(ctx context.Context, branch string) (string, error) {
	var list struct {
		Value []struct {
			Name     string `json:"name"`
			ObjectID string `json:"objectId"`
		} `json:"value"`
	}
	path := fmt.Sprintf("/refs?filter=%s&$top=%d", url.QueryEscape("heads/"+branch), maxAzureRefs)
	if err := a.do(ctx, http.MethodGet, path, nil, &list); err != nil {
		return "", err
	}
	for _, ref := range list.Value {
		if ref.Name == branchPrefix+branch && vcs.IsCommit(ref.ObjectID) {
			return ref.ObjectID, nil
		}
	}
	return "", fmt.Errorf("scm: the answer for branch %s names no commit at its head", branch)
}

// ReadFile reads one file at a commit through the items API.
func (a *Azure) ReadFile(ctx context.Context, path, ref string) ([]byte, error) {
	if !vcs.IsCommit(ref) {
		return nil, fmt.Errorf("scm: %s is asked for at %q, which is no commit", path, ref)
	}
	query := url.Values{
		"path": {"/" + path}, "includeContent": {"true"}, "$format": {"json"},
		"versionDescriptor.versionType": {"commit"}, "versionDescriptor.version": {ref},
	}
	var file struct {
		Kind    string  `json:"gitObjectType"`
		Content *string `json:"content"`
	}
	if err := a.do(ctx, http.MethodGet, "/items?"+query.Encode(), nil, &file); err != nil {
		return nil, err
	}
	if file.Kind != "blob" || file.Content == nil {
		return nil, fmt.Errorf("scm: %s at %s is not a readable file", path, ref)
	}
	return []byte(*file.Content), nil
}

// Visibility asks the host for the project's, as a repository on Azure Repos
// has none of its own.
func (a *Azure) Visibility(ctx context.Context) (Visibility, error) {
	var repository struct {
		Project struct {
			Visibility string `json:"visibility"`
		} `json:"project"`
	}
	if err := a.do(ctx, http.MethodGet, "", nil, &repository); err != nil {
		return Public, err
	}
	switch repository.Project.Visibility {
	case "public":
		return Public, nil
	case "private":
		return Private, nil
	}
	return Public, errors.New("scm: the repository answer states no visibility")
}
