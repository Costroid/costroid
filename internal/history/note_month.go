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
	// ReportNotes is the most notes one report reads, its own merge request's
	// included. GitLab.com lists a burst of 100 requests a minute on its Free
	// plan.
	ReportNotes = 60
	// monthNotesListed is how many merge requests one page of the list names.
	monthNotesListed = 100
	// monthNotesFirst is how many of the merge requests that changed last are
	// read first. The month that an earlier report kept is on one of them.
	monthNotesFirst = 10
)

// ReadNotedMonth is ReadMonth on a host with no check runs: it adds up the runs
// that the notes on the project's merge requests list, with own, this run's on
// merge request number. at is the host's own clock. A run belongs to the month of
// its first report. The month it returns to keep reaches ten minutes before at,
// so a report that ends about now is read again. It reads limit notes at most.
// Beside an error the total is in
// part, or nil when nothing was read.
func ReadNotedMonth(ctx context.Context, host scm.Notes, number, limit int, at time.Time, own Report) (*policy.Month, *NoteMonth, error) {
	at = at.UTC()
	start := time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, time.UTC)
	pulls, more, err := host.PullsUpdatedSince(ctx, start, monthNotesListed)
	if err != nil {
		return nil, nil, fmt.Errorf("history: list the month's merge requests: %w", err)
	}
	month := notedMonth{start: start}
	read := func(numbers []int) error {
		reads := readNotes(ctx, host, numbers)
		month.reads = append(month.reads, reads...)
		for _, each := range reads {
			if each.err != nil {
				return each.err
			}
		}
		return nil
	}
	numbers := []int{number}
	for _, listed := range numbersSince(pulls, start) {
		if len(numbers) <= monthNotesFirst && listed != number {
			numbers = append(numbers, listed)
		}
	}
	failed := read(numbers)
	kept := month.kept()
	for round := 0; round < monthRounds && failed == nil; round++ {
		since := start
		if kept != nil && kept.Through.Add(-monthOverlap).After(start) {
			since = kept.Through.Add(-monthOverlap)
		}
		numbers := slices.DeleteFunc(numbersSince(pulls, since), month.holds)
		month.short = more && !pulls[len(pulls)-1].UpdatedAt.Before(since)
		if left := limit - len(month.reads); len(numbers) > left {
			numbers, month.short = numbers[:left], true
		}
		if len(numbers) == 0 {
			break
		}
		failed = read(numbers)
		kept = month.kept()
	}
	total, next, err := month.total(kept, at, own)
	if err != nil {
		return nil, nil, err
	}
	if failed != nil {
		total.InPart, next = true, kept
	}
	return &total, next, failed
}

// notedMonth is a month as the notes that were read tell it.
type notedMonth struct {
	start time.Time
	reads []noteRead
	// short says that notes which can list a run of the month were not read.
	short bool
}

func (m *notedMonth) holds(number int) bool {
	return slices.ContainsFunc(m.reads, func(read noteRead) bool { return read.number == number })
}

// kept is the month with the largest sum among those that the notes keep, and
// among equals the one that reaches furthest, as monthSum's is.
func (m *notedMonth) kept() *NoteMonth {
	var (
		best    *NoteMonth
		largest decimal.Decimal
	)
	for _, read := range m.reads {
		month := read.runs.Month
		if read.err != nil || month == nil || month.Period != m.start.Format(comment.MonthPeriod) || month.Reports < 0 ||
			month.Through.Before(m.start) || month.Through.After(read.note.UpdatedAt) {
			continue
		}
		usd, err := decimal.Parse(month.ListCostUSD)
		if err != nil || !policy.Holdable(usd) {
			continue
		}
		if order := usd.Cmp(largest); best == nil || order > 0 || order == 0 && month.Through.After(best.Through) {
			best, largest = month, usd
		}
	}
	return best
}

// total adds the runs first reported after kept ends, or since the month began,
// to what is kept, and own when no note lists it.
func (m *notedMonth) total(kept *NoteMonth, at time.Time, own Report) (policy.Month, *NoteMonth, error) {
	total := policy.Month{Trust: policy.Unverified, InPart: m.short}
	settled := at.Add(-monthSettled).Truncate(time.Second)
	next := NoteMonth{Period: m.start.Format(comment.MonthPeriod), Through: settled, InPart: m.short}
	// from is the last instant whose runs are in the kept sum.
	from := m.start.Add(-time.Nanosecond)
	var sum decimal.Decimal
	if kept != nil {
		usd, err := decimal.Parse(kept.ListCostUSD)
		if err != nil {
			return policy.Month{}, nil, fmt.Errorf("history: the month a note keeps: %w", err)
		}
		from, sum, total.USD = kept.Through, usd, usd
		next.Reports, next.OtherCurrency, next.InPart = kept.Reports, kept.OtherCurrency, next.InPart || kept.InPart
		total.OtherCurrency, total.InPart = kept.OtherCurrency, next.InPart
		if next.Through.Before(kept.Through) {
			next.Through = kept.Through
		}
	}
	for _, read := range m.reads {
		if read.runs.MissingBefore.After(from) {
			total.InPart = true
			next.InPart = next.InPart || !read.runs.MissingBefore.After(next.Through)
		}
	}
	runs, counted := firstRuns(m.reads), false
	for _, run := range runs {
		counted = counted || run.RowsSHA256 == own.RowsSHA256
		if !run.At.After(from) {
			continue
		}
		usd, other, err := usdOf(run.report())
		if err != nil {
			return policy.Month{}, nil, err
		}
		total.USD, total.OtherCurrency = total.USD.Add(usd), total.OtherCurrency || other
		if !run.At.After(next.Through) {
			sum, next.OtherCurrency = sum.Add(usd), next.OtherCurrency || other
			next.Reports++
		}
	}
	if !counted {
		usd, other, err := usdOf(own)
		if err != nil {
			return policy.Month{}, nil, err
		}
		total.USD, total.OtherCurrency = total.USD.Add(usd), total.OtherCurrency || other
	}
	if next.Through.Before(m.start) || !policy.Holdable(sum) {
		return total, nil, nil
	}
	next.ListCostUSD = sum.String()
	return total, &next, nil
}
