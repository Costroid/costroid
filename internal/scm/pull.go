package scm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/Costroid/costroid/internal/vcs"
)

// Pull is what a host says of one pull request, for a report to hold what it
// was told against.
type Pull struct {
	// Open is false once the pull request merged or closed.
	Open bool
	// HeadSHA is the commit at its head now.
	HeadSHA string
	// Fork says the change comes from another repository, or from one the
	// host no longer has.
	Fork bool
	// BaseBranch is the branch it merges into, and BaseSHA a commit of that
	// branch, empty when the host states none.
	BaseBranch, BaseSHA string
	Description         string
}

// PullReader reads a pull request from its host.
type PullReader interface {
	ReadPull(ctx context.Context, number int) (Pull, error)
}

// checked refuses an answer that names no head or no base branch. Nothing is
// posted on a closed pull request or a fork's, so what else such an answer
// says does not matter.
func (p Pull) checked(number int) (Pull, error) {
	if !p.Open || p.Fork {
		return p, nil
	}
	if !vcs.IsCommit(p.HeadSHA) || p.BaseBranch == "" {
		return Pull{}, fmt.Errorf("scm: the answer for pull request %d names no head commit or no base branch", number)
	}
	if !vcs.IsCommit(p.BaseSHA) {
		p.BaseSHA = ""
	}
	return p, nil
}

// ReadPull reads the pull request as GitHub states it now.
func (g *GitHub) ReadPull(ctx context.Context, number int) (Pull, error) {
	type side struct {
		Ref  string `json:"ref"`
		SHA  string `json:"sha"`
		Repo *struct {
			ID int64 `json:"id"`
		} `json:"repo"`
	}
	var answer struct {
		State string  `json:"state"`
		Body  *string `json:"body"`
		Head  side    `json:"head"`
		Base  side    `json:"base"`
	}
	if err := g.do(ctx, http.MethodGet, g.repo(fmt.Sprintf("/pulls/%d", number)), nil, &answer); err != nil {
		return Pull{}, err
	}
	if answer.Base.Repo == nil || answer.Base.Repo.ID < 1 {
		return Pull{}, fmt.Errorf("scm: the answer for pull request %d names no repository", number)
	}
	pull := Pull{
		Open: answer.State == "open", HeadSHA: answer.Head.SHA, BaseBranch: answer.Base.Ref, BaseSHA: answer.Base.SHA,
		Fork: answer.Head.Repo == nil || answer.Head.Repo.ID != answer.Base.Repo.ID,
	}
	if answer.Body != nil {
		pull.Description = *answer.Body
	}
	return pull.checked(number)
}

// ReadPull reads the merge request as GitLab states it now.
func (g *GitLab) ReadPull(ctx context.Context, number int) (Pull, error) {
	var answer struct {
		State         string  `json:"state"`
		Description   *string `json:"description"`
		SHA           string  `json:"sha"`
		TargetBranch  string  `json:"target_branch"`
		SourceProject int64   `json:"source_project_id"`
		TargetProject int64   `json:"target_project_id"`
		Refs          struct {
			Base string `json:"base_sha"`
		} `json:"diff_refs"`
	}
	if err := g.do(ctx, http.MethodGet, g.projectPath(fmt.Sprintf("/merge_requests/%d", number)), nil, &answer); err != nil {
		return Pull{}, err
	}
	if answer.TargetProject < 1 {
		return Pull{}, fmt.Errorf("scm: the answer for merge request %d names no project", number)
	}
	pull := Pull{
		Open: answer.State == "opened", HeadSHA: answer.SHA, BaseBranch: answer.TargetBranch, BaseSHA: answer.Refs.Base,
		Fork: answer.SourceProject != answer.TargetProject,
	}
	if answer.Description != nil {
		pull.Description = *answer.Description
	}
	return pull.checked(number)
}

// ReadPull reads the pull request as Azure Repos states it now. The answer
// names the head of the last merge it tried, which can be a push behind, so
// the head is read from the branch. A fork's branch is in a repository this
// token need not read, so its head stays as the answer names it.
func (a *Azure) ReadPull(ctx context.Context, number int) (Pull, error) {
	stated, err := a.Pull(ctx, number)
	if err != nil {
		return Pull{}, err
	}
	pull := Pull{Open: stated.Open, HeadSHA: stated.SourceSHA, Fork: stated.Fork, BaseBranch: stated.TargetBranch, BaseSHA: stated.TargetSHA, Description: stated.Description}
	if pull.Open && !pull.Fork {
		if pull.HeadSHA, err = a.BranchHead(ctx, stated.SourceBranch); err != nil {
			return Pull{}, err
		}
	}
	return pull.checked(number)
}

// azureName reports a name of a project or a repository as an address holds
// it, percent-encoded and one segment long.
func azureName(name string) bool {
	plain, err := url.PathUnescape(name)
	return err == nil && plain != "" && plain != "." && plain != ".." && !strings.ContainsAny(plain, "/\\") && !strings.ContainsAny(name, "?#")
}

var errNoAccount = errors.New("scm: GitHub does not say whose token this is, so its own comment cannot be told from another's: the token of a GitHub App needs the right to write checks")

// askLogin reads the account a person's token belongs to. The token of a
// GitHub App has none, and is known by the check it posts.
func (g *GitHub) askLogin(ctx context.Context) (string, error) {
	var user struct {
		Login string `json:"login"`
	}
	err := g.do(ctx, http.MethodGet, "/user", nil, &user)
	if refused := new(StatusError); errors.As(err, &refused) && refused.Status == http.StatusForbidden || err == nil && user.Login == "" {
		return "", errNoAccount
	}
	return user.Login, err
}
