package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/history"
	"github.com/Costroid/costroid/internal/revert"
	"github.com/Costroid/costroid/internal/scm"
)

// revertedTimeout bounds the reading of what a pull request reverts, which
// runs beside the report's other questions.
const revertedTimeout = 6 * time.Second

// revertedHost answers what a report asks about a reverted pull request: which
// one it is, and the check runs on its last commit.
type revertedHost interface {
	revert.Host
	scm.History
}

// askReverted starts to read which merged pull requests this one says it
// reverts and what their own reports recorded, and returns a function that
// waits for the answer. The words come from the event, so a pull request that
// names none asks the host nothing. What cannot be read is left out, which a
// warning says, and nothing it answers changes the check's conclusion.
func askReverted(ctx context.Context, target reportTarget, pull pullContext, input comment.Input, stderr io.Writer) func() []comment.Reverted {
	host, ok := target.host.(revertedHost)
	if !ok || pull.pullRequest == 0 || input.Amounts != comment.AmountsShown || input.Refused != nil || input.Recorded != nil {
		return func() []comment.Reverted { return nil }
	}
	type answer struct {
		reverted []comment.Reverted
		err      error
	}
	answered := make(chan answer, 1)
	go func() {
		ctx, cancel := context.WithTimeout(ctx, revertedTimeout)
		defer cancel()
		reverted, err := readReverted(ctx, host, target.repository, pull)
		answered <- answer{reverted, err}
	}()
	return func() []comment.Reverted {
		got := <-answered
		if got.err != nil {
			fmt.Fprintf(stderr, "costroid: warning: what the reverted pull request cost is left out, or in part: %v\n", got.err)
		}
		return got.reverted
	}
}

// readReverted reads the pull request as if it merged now, by the rules
// costroid merged reads a merged one by. A reverted one that is itself a revert
// is left out: this pull request brings work back. One that cannot be read
// takes no other away.
func readReverted(ctx context.Context, host revertedHost, repository string, pull pullContext) ([]comment.Reverted, error) {
	reader := revert.NewReader(host, repository, false)
	found, err := reader.Of(ctx, scm.ChangedPull{Number: pull.pullRequest, Title: pull.title, Body: pull.description, HeadSHA: pull.head, MergedAt: time.Now()})
	if err != nil {
		return nil, err
	}
	reverted, errs := make([]comment.Reverted, len(found.Pulls)), make([]error, len(found.Pulls))
	var group sync.WaitGroup
	for index, taken := range found.Pulls {
		group.Go(func() {
			var brings bool
			if brings, errs[index] = revert.NewReader(host, repository, false).States(ctx, taken); errs[index] != nil || brings {
				return
			}
			reverted[index], errs[index] = history.Recorded(ctx, host, taken)
		})
	}
	group.Wait()
	return reverted, errors.Join(errs...)
}
