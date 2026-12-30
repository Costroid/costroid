package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/Costroid/costroid/internal/cicontext"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/history"
	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/vcs"
)

// The events of a person who writes on a pull request: under it, on a line of
// its change, or as a review. A run that one of them starts is the pull
// request's as well.
const (
	underEvent    = "issue_comment"
	lineEvent     = "pull_request_review_comment"
	reviewedEvent = approveEvent
)

// isWrittenEvent reports an event of a person who writes on a pull request.
func isWrittenEvent(name string) bool {
	return name == underEvent || name == lineEvent || name == reviewedEvent
}

var (
	errCommentNoRows  = errors.New("the run left no rows, so the check and the comment on the pull request stay as they are")
	errCommentFork    = errors.New("a review on a fork's pull request runs with a read-only token, so it cannot post the check")
	errCommentUnnamed = errors.New("the event names no pull request, or nobody who started it")
)

// writtenPull is what the event file says of the pull request a person wrote
// on. The head there is the one at that moment, which the agent has often
// moved since, so nothing here is a commit to post on.
type writtenPull struct {
	number        int
	actor         string
	defaultBranch string
	title         string
	description   string
	// fallback is the commit costroid.yml is read at when the default branch's
	// head cannot be.
	fallback string
	// onIssue says that the person wrote on an issue, which has no pull request.
	onIssue bool
}

func readWrittenPull(eventName, path string) (writtenPull, error) {
	if path == "" {
		return writtenPull{}, cicontext.ErrNoEventFile
	}
	type request struct {
		Number int     `json:"number"`
		Title  string  `json:"title"`
		Body   *string `json:"body"`
		// PullRequest is set on an issue that is a pull request.
		PullRequest *struct{} `json:"pull_request"`
		Base        struct {
			SHA string `json:"sha"`
		} `json:"base"`
	}
	var event struct {
		Issue       *request `json:"issue"`
		PullRequest *request `json:"pull_request"`
		Repository  struct {
			DefaultBranch string `json:"default_branch"`
		} `json:"repository"`
		Sender struct {
			Login string `json:"login"`
		} `json:"sender"`
	}
	if err := readJSON(path, &event); err != nil {
		return writtenPull{}, fmt.Errorf("read the event file: %w", err)
	}
	pull, fallback := event.PullRequest, ""
	onIssue := event.Issue != nil && event.Issue.PullRequest == nil && (eventName == underEvent || eventName == issueEvent)
	if onIssue && event.Sender.Login != "" {
		return writtenPull{actor: event.Sender.Login, defaultBranch: event.Repository.DefaultBranch, onIssue: true}, nil
	}
	if eventName == underEvent || eventName == issueEvent {
		// GitHub runs this event on the default branch's last commit.
		pull, fallback = event.Issue, os.Getenv("GITHUB_SHA")
	} else if pull != nil {
		fallback = pull.Base.SHA
	}
	if pull == nil || pull.Number <= 0 || event.Sender.Login == "" {
		return writtenPull{}, errCommentUnnamed
	}
	written := writtenPull{number: pull.Number, actor: event.Sender.Login, defaultBranch: event.Repository.DefaultBranch, title: pull.Title, fallback: fallback}
	if pull.Body != nil {
		written.description = *pull.Body
	}
	return written, nil
}

// leftNothing reports a run that left the report nothing to say. A comment
// that calls no agent starts the workflow too, and it must not replace what
// the last run cost with the word that there are no figures.
func leftNothing(input comment.Input) bool {
	switch input.Reason {
	case comment.NoRowsFile, comment.AgentSkipped, comment.NoAgent:
		return input.Refused == nil && input.EstimateNote == nil && len(input.Ledger.Infrastructure.Figures) == 0
	}
	return false
}

// writtenHost is what binding a run to the pull request a person wrote on
// needs from the host.
type writtenHost interface {
	scm.Host
	scm.ForkHeads
}

// bindWrittenPull gives the pull request a person wrote on, at the head it has
// now. Anyone can write on a public repository's pull request, so the run
// counts only where the person may write to the repository, and an answer that
// cannot be read counts nothing. costroid.yml comes from the default branch,
// where the workflow of such a run comes from, whichever branch the pull
// request merges into. The head is read and never checked out.
func bindWrittenPull(ctx context.Context, reporter scm.Reporter, eventName string, written writtenPull, repository string) (pullContext, error) {
	host, ok := reporter.(writtenHost)
	if !ok {
		return pullContext{}, errors.New("this host cannot read the pull request")
	}
	ctx, cancel := context.WithTimeout(ctx, settingsTimeout)
	defer cancel()
	if err := mayWrite(ctx, host, written.actor); err != nil {
		return pullContext{}, err
	}
	current, err := host.PullRequest(ctx, written.number)
	if err != nil {
		return pullContext{}, fmt.Errorf("read the pull request: %w", err)
	}
	if !vcs.IsCommit(current.HeadSHA) {
		return pullContext{}, errors.New("no head commit: the pull request names none")
	}
	fork := !strings.EqualFold(current.HeadRepository, repository)
	if fork {
		if eventName != underEvent {
			return pullContext{}, errCommentFork
		}
		if err := notABranchHead(ctx, host, current.HeadSHA); err != nil {
			return pullContext{}, err
		}
	}
	return pullContext{
		head:        current.HeadSHA,
		base:        written.fallback,
		baseBranch:  cmp.Or(written.defaultBranch, current.BaseBranch),
		pullRequest: written.number,
		fork:        fork,
		title:       written.title,
		description: written.description,
	}, nil
}

// mayWrite refuses a run whose starter may not write to the repository, or of
// whom that cannot be read.
func mayWrite(ctx context.Context, host scm.Host, person string) error {
	writes, err := host.CanWrite(ctx, person)
	if err != nil {
		return fmt.Errorf("whether %s may write to the repository could not be read: %w", person, err)
	}
	if !writes {
		return fmt.Errorf("%s may not write to this repository, and a run counts only when a person who may starts it", person)
	}
	return nil
}

// notABranchHead refuses a fork's head that is the head of a branch of this
// repository too, since a check there would land on someone else's change.
func notABranchHead(ctx context.Context, heads scm.ForkHeads, commit string) error {
	branches, err := heads.BranchesAt(ctx, commit)
	if err != nil {
		return fmt.Errorf("the branches at the head commit could not be read: %w", err)
	}
	if len(branches) > 0 {
		return errors.New("the head commit is the head of a branch of this repository")
	}
	return nil
}

// readEarlier reads what earlier reports said of the commit that a run a
// person's words started keeps. One comment must not turn a failed check green,
// so nothing is posted when the newest check cannot be read. A run that made no
// plan, as unplanned says, must not take away the estimate the commit has, and
// one that did states its own.
func readEarlier(ctx context.Context, reporter scm.Reporter, commit string, unplanned bool) (comment.Earlier, error) {
	host, ok := reporter.(scm.History)
	if !ok {
		return comment.Earlier{}, errors.New("this host cannot read the checks of a commit")
	}
	ctx, cancel := context.WithTimeout(ctx, lifetimeTimeout)
	defer cancel()
	before, err := history.Before(ctx, host, commit)
	if err != nil {
		return comment.Earlier{}, fmt.Errorf("what an earlier report said of this commit could not be read: %w", err)
	}
	if !unplanned {
		before = comment.Earlier{Failed: before.Failed, FailedRules: before.FailedRules, Asked: before.Asked, Clusters: before.Clusters}
	}
	return before, nil
}
