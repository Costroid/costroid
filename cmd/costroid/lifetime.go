package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
	"time"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/history"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm"
)

// lifetimeTimeout bounds the reading of earlier check runs, the pull
// request's own and the merged pull requests', so the check and the comment
// keep time to post.
const lifetimeTimeout = 6 * time.Second

// monthTimeout bounds the reading of the month's check runs, which a report
// asks for beside the pull request's own. A month of 1,000 pull requests is
// about a hundred queries, ten at once.
const monthTimeout = 20 * time.Second

// monthKeys are the settings of the rule that reads the month.
var monthKeys = []string{"monthly_budget_usd"}

// baselineKeys are the settings of the rules that read a baseline, as
// costroid.yml names them under policy.
var baselineKeys = []string{"max_increase_usd", "max_increase_percent", "max_p95_factor"}

// earlierRuns is what earlier check runs give a report: the total the comment
// states, this run's report included, and for the policy the pull request's
// earlier runs' total and the baseline of this run's agent. Each is nil when
// it was not read.
type earlierRuns struct {
	lifetime *comment.Lifetime
	earlier  *policy.Lifetime
	baseline *policy.Baseline
	// month is the month's total, this run's report included. A report reads it
	// apart, in a time of its own.
	month *policy.Month
	// standing are the failures that earlier reports on the head posted and
	// no later one cleared, for a report that no person's words started.
	standing []comment.Failed
	// estimate is the last infrastructure estimate of an earlier commit, for a
	// report that has none.
	estimate *comment.LastEstimate
	// unread is why nobody can say whether an earlier commit has one.
	unread error
}

// limitsInfrastructure reports a verdict that holds an infrastructure rule.
func limitsInfrastructure(verdict *policy.Verdict) bool {
	return verdict != nil && slices.ContainsFunc(verdict.Results, func(result policy.Result) bool {
		return result.Rule == policy.RuleInfrastructureBudget || result.Rule == policy.RuleInfrastructureIncrease
	})
}

// readLifetime reads the pull request's earlier check runs and, when a rule
// that reads a baseline is set, the agent's baseline from the pull requests
// merged into the base branch. The two are read at once, in the same time.
// Off a pull request and on a host that keeps no check runs it gives nothing,
// and a part that cannot be read whole is left out, which a warning says. A run
// that a person's words started read the head's failures before.
func readLifetime(ctx context.Context, host scm.Reporter, pull pullContext, input comment.Input, started bool, stderr io.Writer) earlierRuns {
	checks, ok := host.(scm.History)
	if !ok || pull.pullRequest == 0 {
		return earlierRuns{}
	}
	ctx, cancel := context.WithTimeout(ctx, lifetimeTimeout)
	defer cancel()
	own, err := ownReport(input)
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: the pull request's total is left out: %v\n", err)
		return earlierRuns{unread: err}
	}
	var (
		runs        earlierRuns
		baselineErr error
		group       sync.WaitGroup
	)
	group.Go(func() { runs.baseline, baselineErr = mergedBaseline(ctx, host, pull, own) })
	cached := newHistoryCache(checks)
	if !started {
		if runs.standing, err = history.Standing(ctx, cached, pull.head, own.Block.CIRun); err != nil {
			fmt.Fprintf(stderr, "costroid: warning: whether an earlier report failed this commit could not be read, so the check says nothing of it: %v\n", err)
		}
	}
	lifetime, earlier, err := pullRunsOf(ctx, cached, pull.pullRequest, pull.head, own)
	group.Wait()
	if runs.unread = err; err == nil && len(input.Ledger.Infrastructure.Figures) == 0 {
		runs.estimate, runs.unread = history.LastEstimate(ctx, cached, pull.pullRequest, pull.head)
	}
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: the pull request's total is left out: %v\n", err)
	} else {
		runs.lifetime, runs.earlier = lifetime, earlier
	}
	if baselineErr != nil {
		fmt.Fprintf(stderr, "costroid: warning: the baseline is left out: %v\n", baselineErr)
	}
	return runs
}

// ownReport is this run's report as the history reader reads an earlier one.
func ownReport(input comment.Input) (history.Report, error) {
	result, err := comment.Result(input)
	if err != nil {
		return history.Report{}, err
	}
	return history.Parse([]byte(result))
}

// pullRunsOf adds up the reports on the pull request's commits with own,
// this run's.
func pullRunsOf(ctx context.Context, checks scm.History, number int, head string, own history.Report) (*comment.Lifetime, *policy.Lifetime, error) {
	totals, err := history.Read(ctx, checks, number, head, own)
	if err != nil {
		return nil, nil, err
	}
	return &totals.Lifetime, &totals.Earlier, nil
}

// mergedBaseline reads the agent's baseline from the pull requests merged
// into the base branch, and only when costroid.yml at the base sets a rule
// that reads one. A host that lists no merged pull requests gives none.
func mergedBaseline(ctx context.Context, host scm.Reporter, pull pullContext, own history.Report) (*policy.Baseline, error) {
	merged, ok := host.(scm.Merged)
	if !ok || !readsBaseline(policy.ReadConfig(ctx, host, policy.Commits{Base: pull.settingsRef(), Head: pull.head, PullRequest: true})) {
		return nil, nil
	}
	if pull.baseBranch == "" {
		return nil, errors.New("the event names no base branch")
	}
	reports, err := history.Merged(ctx, merged, pull.baseBranch, pull.pullRequest, pull.head)
	if err != nil {
		return nil, err
	}
	return baselineOf(reports, own)
}

// baselineOf is the baseline of own's agent over the reports. A check run is
// a claim, so the baseline is unverified.
func baselineOf(reports []history.Report, own history.Report) (*policy.Baseline, error) {
	costs, err := history.RunCosts(reports, own)
	if err != nil {
		return nil, err
	}
	return policy.BaselineOf(costs, policy.Unverified), nil
}

// readMonth reads what the runs on the repository's pull requests cost in the
// calendar month of at, with input's run, and the part of it that the next
// report starts from. What it cannot read leaves the total in part or out, and
// the error says why, so the rule never passes on it.
func readMonth(ctx context.Context, months scm.Month, input comment.Input, at time.Time) (*policy.Month, *comment.BlockMonth, error) {
	ctx, cancel := context.WithTimeout(ctx, monthTimeout)
	defer cancel()
	own, err := ownReport(input)
	if err != nil {
		return nil, nil, err
	}
	read, err := history.ReadMonth(ctx, months, at, own)
	if err != nil && !read.Total.InPart {
		return nil, nil, err
	}
	return &read.Total, read.Kept, err
}

// readsBaseline says whether the file sets a rule that reads a baseline.
func readsBaseline(config policy.ConfigFile) bool { return sets(config, baselineKeys) }

// sets says whether the file sets one of the amounts keys name. A file that
// cannot be read or parsed runs no rule.
func sets(config policy.ConfigFile, keys []string) bool {
	if config.Unread != nil || !config.Found {
		return false
	}
	settings, err := policy.ParseSettings(config.Data)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(keys, func(key string) bool {
		_, set := settings.Amounts[key]
		return set
	})
}
