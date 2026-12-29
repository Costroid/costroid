package scm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/Costroid/costroid/internal/vcs"
)

// maxPullFiles is the most files GitHub lists for a pull request.
const maxPullFiles = 3000

// absent reports an answer that says the host holds no such pull request or
// commit. GitHub answers 422 for a commit it does not know.
func absent(err error) bool {
	var status *StatusError
	return errors.As(err, &status) && (status.Status == http.StatusNotFound || status.Status == http.StatusUnprocessableEntity)
}

// MergedPull reads the pull request of that number, and reports whether there
// is one and it merged.
func (g *GitHub) MergedPull(ctx context.Context, number int) (MergedPull, bool, error) {
	var answer struct {
		Number         int        `json:"number"`
		MergedAt       *time.Time `json:"merged_at"`
		MergeCommitSHA string     `json:"merge_commit_sha"`
		Title          string     `json:"title"`
		Body           *string    `json:"body"`
		Head           headCommit `json:"head"`
	}
	err := g.do(ctx, http.MethodGet, g.repo("/pulls/"+strconv.Itoa(number)), nil, &answer)
	if absent(err) || err == nil && answer.MergedAt == nil {
		return MergedPull{}, false, nil
	}
	if err != nil {
		return MergedPull{}, false, err
	}
	if answer.Number != number {
		return MergedPull{}, false, fmt.Errorf("scm: the answer for pull request %d names number %d", number, answer.Number)
	}
	return MergedPull{
		Number: number, MergedAt: answer.MergedAt.UTC(), MergeCommitSHA: answer.MergeCommitSHA,
		Title: answer.Title, Body: textOf(answer.Body), HeadSHA: answer.Head.SHA,
	}, true, nil
}

// PullsWith is mergedPullsWith, with none for a commit GitHub does not know.
func (g *GitHub) PullsWith(ctx context.Context, sha string) ([]MergedPull, error) {
	pulls, err := g.mergedPullsWith(ctx, sha)
	if absent(err) {
		return nil, nil
	}
	return pulls, err
}

// Messages are the messages of the pull request's commits, 250 at most.
func (g *GitHub) Messages(ctx context.Context, pull ChangedPull) ([]string, error) {
	commits, _, err := g.PullCommitAuthors(ctx, pull.Number)
	var messages []string
	for _, commit := range commits {
		messages = append(messages, commit.Message)
	}
	return messages, err
}

// PullFile is one file a pull request changed, with the name it had before
// when the pull request renamed it.
type PullFile struct {
	Name     string `json:"filename"`
	Previous string `json:"previous_filename"`
}

// PullFiles pages through the files the pull request changed. GitHub lists
// 3000 at most.
func (g *GitHub) PullFiles(ctx context.Context, number int) ([]PullFile, error) {
	var files []PullFile
	for page := 1; len(files) < maxPullFiles; page++ {
		var answer []PullFile
		query := url.Values{"per_page": {strconv.Itoa(pullsPerPage)}, "page": {strconv.Itoa(page)}}
		if err := g.do(ctx, http.MethodGet, g.repo(fmt.Sprintf("/pulls/%d/files?%s", number, query.Encode())), nil, &answer); err != nil {
			return nil, err
		}
		files = append(files, answer...)
		if len(answer) < pullsPerPage {
			break
		}
	}
	return files, nil
}

// MergedPull reads the merge request of that number, and reports whether there
// is one and it merged.
func (g *GitLab) MergedPull(ctx context.Context, number int) (MergedPull, bool, error) {
	request, err := g.mergeRequest(ctx, number)
	if absent(err) || err == nil && request.MergedAt == nil {
		return MergedPull{}, false, nil
	}
	if err != nil {
		return MergedPull{}, false, err
	}
	return request.pull(), true, nil
}

// PullsWith lists the merge requests that merged as the commit, whole. A
// fast-forward merge puts each commit of its branch on the target and names
// the last alone, so one of more than one commit is left out: its first
// commit does not stand on the commit it started from. None is listed for a
// commit GitLab does not know.
func (g *GitLab) PullsWith(ctx context.Context, sha string) ([]MergedPull, error) {
	requests, err := g.mergedAt(ctx, sha)
	if absent(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var pulls []MergedPull
	for _, request := range requests {
		if request.MergeCommitSHA == "" && request.SquashCommitSHA == "" {
			landed, err := g.commit(ctx, sha)
			if err != nil {
				return nil, err
			}
			if len(landed.Parents) != 1 || landed.Parents[0] != request.DiffRefs.BaseSHA {
				continue
			}
		}
		pulls = append(pulls, request.pull())
	}
	return pulls, nil
}

// Messages is the message of the commit the merge request merged as. A job
// token lists no other commit of a merge request.
func (g *GitLab) Messages(ctx context.Context, pull ChangedPull) ([]string, error) {
	landed, err := g.commit(ctx, pull.MergeCommitSHA)
	if err != nil {
		return nil, err
	}
	return []string{landed.Message}, nil
}

type gitLabCommit struct {
	ID      string   `json:"id"`
	Message string   `json:"message"`
	Parents []string `json:"parent_ids"`
}

func (g *GitLab) commit(ctx context.Context, sha string) (gitLabCommit, error) {
	if !vcs.IsCommit(sha) {
		return gitLabCommit{}, errors.New("scm: the commit is not a full SHA")
	}
	var answer gitLabCommit
	if err := g.do(ctx, http.MethodGet, g.projectPath("/repository/commits/"+sha), nil, &answer); err != nil {
		return gitLabCommit{}, err
	}
	if answer.ID != sha {
		return gitLabCommit{}, fmt.Errorf("scm: the answer for commit %s names another", sha)
	}
	return answer, nil
}
