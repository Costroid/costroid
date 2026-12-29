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
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm"
)

// notedRuns is a report on a host that keeps no check runs, where the note on
// each merge request lists the runs that were reported there. It reads what the
// policy asks of them, and writes this report's note with its own run listed.
type notedRuns struct {
	host   scm.Notes
	number int
	// own is this run's report, and unlisted why it cannot be listed.
	own      history.Report
	unlisted error
	// at is when this run was reported, by the host's own clock when it says.
	at time.Time
	// month is what the next report starts from, nil to leave the one that is
	// kept.
	month *history.NoteMonth
}

// newNotedRuns is nil on a host with check runs, off a merge request, and where
// the note withholds amounts, because the list states every amount.
func newNotedRuns(host scm.Reporter, pull pullContext, input comment.Input) *notedRuns {
	notes, ok := host.(scm.Notes)
	if !ok || pull.pullRequest == 0 || input.Amounts != comment.AmountsShown {
		return nil
	}
	n := &notedRuns{host: notes, number: pull.pullRequest, at: time.Now()}
	if input.Recorded == nil {
		n.own, n.unlisted = ownReport(input)
	}
	return n
}

// readPull reads the merge request's own runs and, when a rule that reads a
// baseline is set, those of the merge requests merged into the base branch.
func (n *notedRuns) readPull(ctx context.Context, pull pullContext, base policy.ConfigFile, stderr io.Writer) earlierRuns {
	if n.unlisted != nil {
		fmt.Fprintf(stderr, "costroid: warning: the merge request's total is left out: %v\n", n.unlisted)
		return earlierRuns{}
	}
	ctx, cancel := context.WithTimeout(ctx, lifetimeTimeout)
	defer cancel()
	var (
		runs        earlierRuns
		baselineErr error
		group       sync.WaitGroup
	)
	if readsBaseline(base) {
		group.Go(func() { runs.baseline, baselineErr = n.baseline(ctx, pull) })
	}
	lifetime, earlier, err := n.lifetime(ctx)
	group.Wait()
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: the merge request's total is left out: %v\n", err)
	} else {
		runs.lifetime, runs.earlier = lifetime, earlier
	}
	if baselineErr != nil {
		fmt.Fprintf(stderr, "costroid: warning: the baseline is left out: %v\n", baselineErr)
	}
	return runs
}

func (n *notedRuns) lifetime(ctx context.Context) (*comment.Lifetime, *policy.Lifetime, error) {
	note, err := n.host.NoteOn(ctx, n.number, comment.Marker)
	if err != nil {
		return nil, nil, err
	}
	if !note.ReadAt.IsZero() {
		n.at = note.ReadAt
	}
	listed, err := history.ReadNote(note)
	if err != nil {
		return nil, nil, err
	}
	totals, err := listed.Totals(n.own)
	if err != nil {
		return nil, nil, err
	}
	return &totals.Lifetime, &totals.Earlier, nil
}

func (n *notedRuns) baseline(ctx context.Context, pull pullContext) (*policy.Baseline, error) {
	if pull.baseBranch == "" {
		return nil, errors.New("the pipeline names no target branch")
	}
	reports, err := history.MergedNotes(ctx, n.host, pull.baseBranch, n.number)
	if err != nil {
		return nil, err
	}
	return baselineOf(reports, n.own)
}

// readMonth reads the month to date from the project's notes. The notes that a
// baseline reads leave the month fewer.
func (n *notedRuns) readMonth(ctx context.Context, base policy.ConfigFile) (*policy.Month, error) {
	if n.unlisted != nil {
		return nil, n.unlisted
	}
	ctx, cancel := context.WithTimeout(ctx, monthTimeout)
	defer cancel()
	limit := history.ReportNotes
	if readsBaseline(base) {
		limit -= history.MergedWindow
	}
	total, kept, err := history.ReadNotedMonth(ctx, n.host, n.number, limit, n.at, n.own)
	n.month = kept
	return total, err
}

// noteSettles is how long a report waits before it reads its note again. A
// report that read the note before this one's write has written its own by then,
// because one request lies between the two. noteWrites is how often at most a
// report writes its run.
var noteSettles = 2 * time.Second

const noteWrites = 4

// write posts the note with this run listed after those it lists by then. A
// list that nobody can read gives way to a new one, which says what is missing.
//
// GitLab takes no condition on a write, so a report that ran at the same moment
// can have written its note over this one. Then this run is written into that
// note, whose text stays. The note is posted by then, so what fails after it is
// a warning.
func (n *notedRuns) write(ctx context.Context, marker, body string, stderr io.Writer) error {
	err := n.host.RewriteNote(ctx, n.number, marker, func(note scm.Note) string {
		// ReadNote answers with what is missing beside its error.
		listed, _ := history.ReadNote(note)
		listed = n.with(listed)
		if n.month != nil {
			listed.Month = n.month
		}
		text, err := listed.Under(body)
		if err != nil {
			return body
		}
		return text
	})
	if err != nil || n.holds(history.NoteRuns{}) {
		return err
	}
	for write := 1; ; write++ {
		lost, err := n.writeLost(ctx, marker, write < noteWrites)
		if err == nil && lost && write == noteWrites {
			err = fmt.Errorf("other reports wrote over it %d times", noteWrites)
		}
		if err != nil {
			fmt.Fprintf(stderr, "costroid: warning: later reports can miss this run, because the note's list of runs could not be confirmed: %v\n", err)
		}
		if err != nil || !lost {
			return nil
		}
	}
}

// writeLost reads the note again after a while. lost says that this run was not
// in it, and with again it is written there.
func (n *notedRuns) writeLost(ctx context.Context, marker string, again bool) (lost bool, err error) {
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case <-time.After(noteSettles):
	}
	var unread error
	err = n.host.RewriteNote(ctx, n.number, marker, func(note scm.Note) string {
		if !note.Found {
			unread = errors.New("the note is gone")
			return ""
		}
		var listed history.NoteRuns
		if listed, unread = history.ReadNote(note); unread != nil || n.holds(listed) {
			return ""
		}
		lost = true
		if !again {
			return ""
		}
		var text string
		text, unread = n.with(listed).Under(note.Body)
		return text
	})
	return lost, errors.Join(err, unread)
}

// with is the list with this run in it, or with word that it is missing.
func (n *notedRuns) with(listed history.NoteRuns) history.NoteRuns {
	listed = listed.With(n.own, n.at)
	if n.unlisted != nil && listed.MissingBefore.Before(n.at) {
		listed.MissingBefore = n.at
	}
	return listed
}

func (n *notedRuns) holds(listed history.NoteRuns) bool {
	return listed.Holds(n.own, n.at) && (n.unlisted == nil || !listed.MissingBefore.Before(n.at))
}
