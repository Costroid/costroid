package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm"
)

// issueEvent is GitHub's event of an issue that a person opens, assigns or
// labels. A comment on an issue comes as underEvent does.
const issueEvent = "issues"

// isPersonEvent reports an event of a person who writes on a pull request or
// on an issue.
func isPersonEvent(name string) bool {
	return name == issueEvent || isWrittenEvent(name)
}

var (
	errIssueNoRows   = errors.New("the run left no rows, so there is nothing to report on its branch")
	errIssueNoBranch = errors.New("a run that an issue starts is reported on the branch its agent made, and agent-branch names none")
)

// branchHost is what binding an issue's run to its agent's branch needs from
// the host.
type branchHost interface {
	scm.Host
	scm.History
	scm.Ancestry
	policy.Branches
}

// bindAgentBranch gives the head of the branch that an agent made for an
// issue. No pull request exists yet, and GitHub keeps a check with its commit,
// so the check is there when somebody opens one. The agent's job names the
// branch, so the name is held to what such a branch can be: one of this
// repository, with a commit the default branch has not, that no report has
// judged. The last keeps a run from laying its check over another run's.
func bindAgentBranch(ctx context.Context, reporter scm.Reporter, written writtenPull) (pullContext, error) {
	host, ok := reporter.(branchHost)
	if !ok {
		return pullContext{}, errors.New("this host cannot read the agent's branch")
	}
	branch := os.Getenv(agentBranchVariable)
	switch {
	case branch == "":
		return pullContext{}, errIssueNoBranch
	case !policy.IsBranch(branch):
		return pullContext{}, fmt.Errorf("agent-branch %q is not the name of a branch", branch)
	case branch == written.defaultBranch:
		return pullContext{}, fmt.Errorf("agent-branch %s is the default branch, and a run that an issue starts is reported on a branch of its own", branch)
	}
	ctx, cancel := context.WithTimeout(ctx, settingsTimeout)
	defer cancel()
	if err := mayWrite(ctx, host, written.actor); err != nil {
		return pullContext{}, err
	}
	head, err := policy.BaseHead(ctx, host, branch)
	if refused := new(scm.StatusError); errors.As(err, &refused) && refused.Status == http.StatusNotFound {
		return pullContext{}, fmt.Errorf("agent-branch %s is no branch of this repository", branch)
	}
	if err != nil {
		return pullContext{}, fmt.Errorf("the agent's branch could not be read: %w", err)
	}
	base, err := policy.BaseHead(ctx, host, written.defaultBranch)
	if err != nil {
		return pullContext{}, fmt.Errorf("the default branch could not be read: %w", err)
	}
	held, err := host.Holds(ctx, base, head)
	if err != nil {
		return pullContext{}, fmt.Errorf("whether the default branch holds the agent's commit could not be read: %w", err)
	}
	if held {
		return pullContext{}, fmt.Errorf("the default branch holds the head of %s, so the run left no commit of its own", branch)
	}
	checks, err := host.CheckRuns(ctx, head, comment.CheckName)
	if err != nil {
		return pullContext{}, fmt.Errorf("the checks of the agent's commit could not be read: %w", err)
	}
	if len(checks) > 0 {
		return pullContext{}, fmt.Errorf("the head of %s has a costroid check already", branch)
	}
	return pullContext{head: head, base: base, baseHead: base, baseBranch: written.defaultBranch, branch: true}, nil
}
