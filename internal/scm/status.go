package scm

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// Status is what the newest status of one name says at a commit.
type Status string

// The states a status can have. A host's other words, such as a canceled
// job's, count as StatusFailed.
const (
	StatusAbsent Status = "absent"
	StatusOpen   Status = "pending"
	StatusPassed Status = "passed"
	StatusFailed Status = "failed"
)

// StatusReader reads a status another tool left on a pull request's commit.
type StatusReader interface {
	// CommitStatus reads the newest status of the name at the commit, which
	// is the pull request's.
	CommitStatus(ctx context.Context, pullRequest int, sha, name string) (Status, error)
}

const (
	statusesPerPage = 100
	// maxStatusPages is far more than one build leaves on a commit. The list
	// is newest first, so the status looked for is on the first page unless
	// a thousand came after it.
	maxStatusPages = 10
)

func statusOf(word string) Status {
	switch word {
	case "success", "succeeded":
		return StatusPassed
	case "pending", "running", "created", "notSet":
		return StatusOpen
	}
	return StatusFailed
}

// CommitStatus reads GitHub's list of a commit's statuses, which is newest
// first.
func (g *GitHub) CommitStatus(ctx context.Context, _ int, sha, name string) (Status, error) {
	for page := 1; page <= maxStatusPages; page++ {
		var list []struct {
			Context string `json:"context"`
			State   string `json:"state"`
		}
		path := g.repo(fmt.Sprintf("/commits/%s/statuses?per_page=%d&page=%d", sha, statusesPerPage, page))
		if err := g.do(ctx, http.MethodGet, path, nil, &list); err != nil {
			return "", err
		}
		for _, status := range list {
			if status.Context == name {
				return statusOf(status.State), nil
			}
		}
		if len(list) < statusesPerPage {
			return StatusAbsent, nil
		}
	}
	return "", fmt.Errorf("scm: commit %s has more statuses than the %d read, and none of them is %s", sha, maxStatusPages*statusesPerPage, name)
}

// CommitStatus asks GitLab for the statuses of the name, the newest first, on
// every pipeline of the commit.
func (g *GitLab) CommitStatus(ctx context.Context, _ int, sha, name string) (Status, error) {
	var list []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	query := url.Values{"name": {name}, "order_by": {"id"}, "sort": {"desc"}, "per_page": {"1"}}
	if err := g.do(ctx, http.MethodGet, g.projectPath("/repository/commits/"+sha+"/statuses?"+query.Encode()), nil, &list); err != nil {
		return "", err
	}
	if len(list) == 0 || list[0].Name != name {
		return StatusAbsent, nil
	}
	return statusOf(list[0].Status), nil
}

// CommitStatus reads the statuses of the pull request on Azure Repos, where a
// status names an iteration, which is one push. The name is the status's genre
// and name joined by a slash.
func (a *Azure) CommitStatus(ctx context.Context, pullRequest int, sha, name string) (Status, error) {
	var iterations struct {
		Value []struct {
			ID     int `json:"id"`
			Source struct {
				CommitID string `json:"commitId"`
			} `json:"sourceRefCommit"`
		} `json:"value"`
	}
	path := fmt.Sprintf("/pullRequests/%d", pullRequest)
	if err := a.do(ctx, http.MethodGet, path+"/iterations", nil, &iterations); err != nil {
		return "", err
	}
	ofCommit := map[int]bool{}
	for _, iteration := range iterations.Value {
		ofCommit[iteration.ID] = iteration.Source.CommitID == sha
	}
	var list struct {
		Value []struct {
			ID        int64  `json:"id"`
			Iteration int    `json:"iterationId"`
			State     string `json:"state"`
			Context   struct {
				Genre string `json:"genre"`
				Name  string `json:"name"`
			} `json:"context"`
		} `json:"value"`
	}
	if err := a.do(ctx, http.MethodGet, path+"/statuses", nil, &list); err != nil {
		return "", err
	}
	newest, found := int64(0), StatusAbsent
	for _, status := range list.Value {
		if status.ID > newest && ofCommit[status.Iteration] && status.Context.Genre+"/"+status.Context.Name == name {
			newest, found = status.ID, statusOf(status.State)
		}
	}
	return found, nil
}
