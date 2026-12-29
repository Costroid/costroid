package history

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm"
)

const (
	// MonthPulls is the most pull requests of a month that one report reads.
	MonthPulls = 1000
	// monthHeads is how many of the pull requests that changed last are read at
	// their last commit first. The month that an earlier report kept is on one
	// of them, and so is a run started again on a commit nobody pushed since.
	monthHeads = 100
	// monthSettled is how old a check run is before a kept month reaches it.
	// GitHub numbers check runs in the order it creates them, so by then every
	// earlier one is in the lists this report read.
	monthSettled = 10 * time.Minute
	// monthOverlap is how far before a kept month's end a pull request's last
	// change is still read. A run started by a comment posts its check after the
	// comment, which is the last change.
	monthOverlap = time.Hour
	// monthRounds bounds how often the reader looks further back because it
	// found a kept month with a larger sum that ends earlier.
	monthRounds = 3
)

// MonthTotal is the month to date: the total the policy holds to the budget,
// this run included, and the part of it the next report starts from, nil when
// there is none to keep.
type MonthTotal struct {
	Total policy.Month
	Kept  *comment.BlockMonth
}

// MonthOf adds up the reports of a month that somebody chose, with own, this
// run's. A report that Parse refuses leaves the total in part.
func MonthOf(checks []scm.ListedCheck, own Report) (policy.Month, error) {
	month := monthSum{seen: map[int64]monthCheck{}}
	for _, check := range checks {
		month.add(false, scm.StartedCheck{ID: check.ID, Completed: true, Text: check.Text})
	}
	total, err := month.total(nil, time.Time{}, time.Time{}, own)
	return total.Total, err
}

// ReadMonth adds up what the runs on the repository's pull requests cost in
// the calendar month of at, in UTC, with own, this run's. It starts from the
// month an earlier report kept and reads what came after, and the whole month
// where none is kept. What it could not read leaves the total in part. It
// returns an error, and no total, only when it read nothing.
func ReadMonth(ctx context.Context, host scm.Month, at time.Time, own Report) (MonthTotal, error) {
	at = at.UTC()
	start := time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, time.UTC)
	month := monthSum{seen: map[int64]monthCheck{}}
	// whole is the instant each pull request was read in whole from.
	whole := map[int]time.Time{}
	// A read that fails leaves the total in part and keeps the month as it was
	// found, so the next report reads the same again.
	var failed error
	read := func(numbers []int, reach scm.Reach, since time.Time) {
		pulls, err := host.CheckRunsOfPulls(ctx, numbers, comment.CheckName, reach, since)
		if err != nil {
			failed = fmt.Errorf("history: read the check runs of the month's pull requests: %w", err)
		}
		for _, pull := range pulls {
			if reach == scm.Whole {
				whole[pull.Number] = since
			}
			month.short = month.short || pull.Short
			month.older = month.older || pull.Older
			for _, check := range pull.Checks {
				month.add(pull.Fork || check.Behind, check)
			}
		}
	}
	// A run started again changes no pull request, so the first look takes the
	// latest ones whenever they changed.
	pulls, more, err := host.PullsUpdatedSince(ctx, time.Time{}, monthHeads)
	if err != nil {
		return MonthTotal{}, fmt.Errorf("history: list the month's pull requests: %w", err)
	}
	if len(pulls) > 0 {
		if read(numbersSince(pulls, time.Time{}), scm.Heads, start); failed != nil && len(month.seen) == 0 {
			return MonthTotal{}, failed
		}
	}
	// covers is the instant from which the list is whole.
	covers := start
	if more {
		covers = pulls[len(pulls)-1].UpdatedAt.Add(time.Nanosecond)
	}
	kept := month.kept(start)
	for round := 0; round < monthRounds && failed == nil; round++ {
		since := start
		if kept != nil && kept.through.Add(-monthOverlap).After(start) {
			since = kept.through.Add(-monthOverlap)
		}
		if since.Before(covers) {
			if pulls, more, err = host.PullsUpdatedSince(ctx, since, MonthPulls); err != nil {
				failed = fmt.Errorf("history: list the month's pull requests: %w", err)
				break
			}
			month.short, covers = month.short || more, since
		}
		numbers := slices.DeleteFunc(numbersSince(pulls, since), func(number int) bool {
			from, read := whole[number]
			return read && !since.Before(from)
		})
		if len(numbers) == 0 {
			break
		}
		read(numbers, scm.Whole, since)
		kept = month.kept(start)
	}
	total, err := month.total(kept, start, at, own)
	if err != nil {
		return MonthTotal{}, err
	}
	if failed != nil {
		total.Total.InPart, total.Kept = true, nil
		if kept != nil {
			total.Kept = &kept.block
		}
	}
	return total, failed
}

func numbersSince(pulls []scm.UpdatedPull, since time.Time) []int {
	var numbers []int
	for _, pull := range pulls {
		if !pull.UpdatedAt.Before(since) {
			numbers = append(numbers, pull.Number)
		}
	}
	return numbers
}

// monthCheck is one check run named costroid, and what its object says.
type monthCheck struct {
	scm.StartedCheck
	report Report
	unread bool
	fork   bool
}

// monthSum holds every check run that was read, once.
type monthSum struct {
	seen map[int64]monthCheck
	// short says that a check run can be missing, and older that commits before
	// those that were read can carry one.
	short, older bool
}

// add keeps a check run. fork says that it is on a fork's pull request, or that
// it can be. A commit can be on a fork's pull request and on one of this
// repository, and its check run is then this repository's.
func (m *monthSum) add(fork bool, check scm.StartedCheck) {
	if held, seen := m.seen[check.ID]; seen {
		held.fork = held.fork && fork
		m.seen[check.ID] = held
		return
	}
	report, err := parseText(check.Text)
	report.CheckRun = check.ID
	m.seen[check.ID] = monthCheck{StartedCheck: check, report: report, unread: err != nil || !check.Completed, fork: fork}
}

// foreign reports a report on rows that a fork's own workflow wrote. Such a run
// spent the fork's key, and its rows are the fork's claim. follow-up posts it,
// and names no run of this repository's workflow. A run that this repository
// started on a fork's pull request names one.
func (c monthCheck) foreign() bool {
	return c.fork && c.report.Block.CIRun == nil
}

// keptMonth is a month that an earlier report kept.
type keptMonth struct {
	block   comment.BlockMonth
	usd     decimal.Decimal
	through time.Time
}

// kept is the month with the largest sum among those that earlier reports kept
// for the month that begins at start, and among equals the one that reaches
// furthest. A job can change what a report kept, so the largest stands: a
// smaller one would hide what was spent.
func (m *monthSum) kept(start time.Time) *keptMonth {
	var best *keptMonth
	for _, check := range m.seen {
		block := check.report.Block.Month
		if check.unread || block == nil || block.Period != start.Format(comment.MonthPeriod) || block.ThroughCheckRunID < 1 || block.ThroughCheckRunID >= check.ID || block.Reports < 0 {
			continue
		}
		usd, amount := decimal.Parse(block.ListCostUSD)
		through, instant := time.Parse(time.RFC3339, block.Through)
		if amount != nil || instant != nil || !policy.Holdable(usd) || through.After(check.Started) {
			continue
		}
		if best == nil || usd.Cmp(best.usd) > 0 || usd.Cmp(best.usd) == 0 && block.ThroughCheckRunID > best.block.ThroughCheckRunID {
			best = &keptMonth{block: *block, usd: usd, through: through}
		}
	}
	return best
}

// monthRun is one run: the check runs that state its rows, under the first.
type monthRun struct {
	first monthCheck
	usd   decimal.Decimal
	other bool
}

// total adds up the runs whose first check run is in the month: started at or
// after start, or later than the one that kept reaches. A run whose rows two
// reports state costs what the larger one says.
func (m *monthSum) total(kept *keptMonth, start, at time.Time, own Report) (MonthTotal, error) {
	inMonth := func(check monthCheck) bool {
		if kept != nil {
			return check.ID > kept.block.ThroughCheckRunID
		}
		return !check.Started.Before(start)
	}
	total := policy.Month{Trust: policy.Unverified, InPart: m.short || m.older && kept == nil}
	next := comment.BlockMonth{Period: start.Format(comment.MonthPeriod), InPart: total.InPart}
	var sum decimal.Decimal
	if kept != nil {
		next, sum, total.USD = kept.block, kept.usd, kept.usd
		next.InPart = next.InPart || total.InPart
		total.InPart, total.OtherCurrency = next.InPart, next.OtherCurrency
	}
	settled := at.Add(-monthSettled)
	for _, check := range m.seen {
		if check.ID > next.ThroughCheckRunID && !check.Started.After(settled) {
			next.ThroughCheckRunID, next.Through = check.ID, check.Started.UTC().Format(time.RFC3339)
		}
	}
	runs := map[string]*monthRun{}
	for _, check := range m.seen {
		switch {
		case check.unread, !check.foreign() && check.report.Block.Recorded == nil && len(check.report.Block.Figures) > 0 && check.report.RowsSHA256 == "":
			// Its cost is not known, or it may be another's told again.
			if inMonth(check) {
				total.InPart = true
				next.InPart = next.InPart || check.ID <= next.ThroughCheckRunID
			}
			continue
		case check.foreign(), check.report.Block.Recorded != nil, len(check.report.Block.Figures) == 0:
			continue
		}
		usd, other, err := usdOf(check.report)
		if err != nil {
			return MonthTotal{}, err
		}
		run, seen := runs[check.report.RowsSHA256]
		if !seen {
			run = &monthRun{first: check}
			runs[check.report.RowsSHA256] = run
		}
		if check.ID < run.first.ID {
			run.first = check
		}
		if usd.Cmp(run.usd) > 0 {
			run.usd = usd
		}
		run.other = run.other || other
	}
	ownUSD, ownOther, err := usdOf(own)
	if err != nil {
		return MonthTotal{}, err
	}
	if len(own.Block.Figures) > 0 && (own.RowsSHA256 == "" || runs[own.RowsSHA256] == nil) {
		total.USD, total.OtherCurrency = total.USD.Add(ownUSD), total.OtherCurrency || ownOther
	}
	for _, run := range runs {
		if !inMonth(run.first) {
			continue
		}
		total.USD, total.OtherCurrency = total.USD.Add(run.usd), total.OtherCurrency || run.other
		if run.first.ID <= next.ThroughCheckRunID {
			sum, next.OtherCurrency = sum.Add(run.usd), next.OtherCurrency || run.other
			next.Reports++
		}
	}
	if next.ThroughCheckRunID == 0 || !policy.Holdable(sum) {
		return MonthTotal{Total: total}, nil
	}
	next.ListCostUSD = sum.String()
	return MonthTotal{Total: total, Kept: &next}, nil
}

// usdOf adds a report's figures in USD up over every basis, and says whether
// it holds one in another currency.
func usdOf(report Report) (total decimal.Decimal, other bool, err error) {
	for _, figure := range report.Block.Figures {
		cost, err := comment.FigureCost(figure)
		if err != nil {
			return decimal.Decimal{}, false, fmt.Errorf("history: %w", err)
		}
		if figure.Currency != usd {
			other = true
			continue
		}
		total = total.Add(cost)
	}
	return total, other, nil
}
