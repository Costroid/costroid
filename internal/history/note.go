package history

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/scm"
)

// On a host with no check runs a report's note is all that lasts, and each
// report writes it again with its own figures. So the note's last line, an HTML
// comment, lists the runs that were reported on its merge request.
const (
	noteOpen    = "<!-- costroid:runs "
	noteClose   = " -->"
	noteVersion = 1
	// maxNoteRuns bounds the runs one note lists. A run takes about 250 bytes,
	// and GitLab takes a note of 1,000,000 characters.
	maxNoteRuns = 1000
)

// NoteRuns is what the last line of a note holds.
type NoteRuns struct {
	Version int       `json:"v"`
	Runs    []NoteRun `json:"runs"`
	// MissingBefore says that runs reported up to then can be missing, zero
	// when none is.
	MissingBefore time.Time `json:"missing_before,omitzero"`
	// Month is the month's total for the next report to start from.
	Month *NoteMonth `json:"month,omitempty"`
}

// NoteRun is one run as its first report on the merge request stated it.
type NoteRun struct {
	RowsSHA256 string         `json:"rows_sha256"`
	At         time.Time      `json:"at"`
	Agents     []comment.Data `json:"agents,omitempty"`
	Figures    []NoteFigure   `json:"figures"`
}

// NoteFigure is a run's cost in one currency and on one basis.
type NoteFigure struct {
	Currency  string `json:"currency"`
	CostBasis string `json:"cost_basis"`
	ListCost  string `json:"list_cost"`
}

// NoteMonth is what the runs on the project's merge requests cost from the
// first instant of Period, a month in UTC, up to Through.
type NoteMonth struct {
	Period        string    `json:"period"`
	ListCostUSD   string    `json:"list_cost_usd"`
	Reports       int       `json:"reports"`
	Through       time.Time `json:"through"`
	OtherCurrency bool      `json:"other_currency,omitempty"`
	InPart        bool      `json:"in_part,omitempty"`
}

// ReadNote reads the runs a note lists. A note with no list is an earlier
// release's, or one of a time when the project hid its amounts, so the runs it
// told of are missing. A list this release cannot read is an error beside the
// same answer.
func ReadNote(note scm.Note) (NoteRuns, error) {
	runs := NoteRuns{Version: noteVersion, MissingBefore: note.OthersUpdatedAt}
	if !note.Found {
		return runs, nil
	}
	missing := runs
	if missing.MissingBefore.Before(note.UpdatedAt) {
		missing.MissingBefore = note.UpdatedAt
	}
	_, line, listed := cutList(note.Body)
	if !listed {
		return missing, nil
	}
	object, closed := strings.CutSuffix(line, noteClose)
	if !closed {
		return missing, errors.New("history: the note's list of runs does not end")
	}
	if err := json.Unmarshal([]byte(object), &runs); err != nil {
		return missing, fmt.Errorf("history: the note's list of runs: %w", err)
	}
	if err := runs.check(); err != nil {
		return missing, err
	}
	if runs.MissingBefore.Before(note.OthersUpdatedAt) {
		runs.MissingBefore = note.OthersUpdatedAt
	}
	return runs, nil
}

// cutList cuts the list off a note's text. line is what follows noteOpen.
func cutList(body string) (text, line string, listed bool) {
	body = strings.TrimRight(body, "\r\n\t ")
	last := strings.LastIndexByte(body, '\n') + 1
	if line, listed = strings.CutPrefix(body[last:], noteOpen); !listed {
		return body, "", false
	}
	return body[:last], line, true
}

// check refuses a list that a report did not write.
func (n NoteRuns) check() error {
	if n.Version != noteVersion {
		return fmt.Errorf("history: the note's list of runs is of version %d, which this release does not read", n.Version)
	}
	for _, run := range n.Runs {
		if !digestPattern.MatchString(run.RowsSHA256) || run.At.IsZero() {
			return errors.New("history: the note lists a run with no digest or no instant")
		}
		for _, figure := range run.report().Block.Figures {
			if _, err := comment.FigureCost(figure); err != nil {
				return fmt.Errorf("history: the note's list of runs: %w", err)
			}
		}
	}
	return nil
}

// With is the list with own, this run's report, as of at. A run that is listed
// stays as its first report stated it. A report on no figures adds nothing, and
// one whose rows have no digest cannot be told from another, so it is missing.
func (n NoteRuns) With(own Report, at time.Time) NoteRuns {
	n.Version, n.Runs = noteVersion, slices.Clone(n.Runs)
	switch {
	case n.Holds(own, at):
	case own.RowsSHA256 == "":
		n.MissingBefore = at.UTC()
	default:
		run := NoteRun{RowsSHA256: own.RowsSHA256, At: at.UTC().Truncate(time.Second), Agents: own.Block.Data.Agents}
		for _, figure := range own.Block.Figures {
			run.Figures = append(run.Figures, NoteFigure{Currency: figure.Currency, CostBasis: figure.CostBasis, ListCost: figure.ListCost})
		}
		n.Runs = append(n.Runs, run)
	}
	if over := len(n.Runs) - maxNoteRuns; over > 0 {
		slices.SortStableFunc(n.Runs, func(a, b NoteRun) int { return a.At.Compare(b.At) })
		if last := n.Runs[over-1].At; n.MissingBefore.Before(last) {
			n.MissingBefore = last
		}
		n.Runs = n.Runs[over:]
	}
	return n
}

// Holds says that With adds nothing: the list has own's run, or says that it is
// missing.
func (n NoteRuns) Holds(own Report, at time.Time) bool {
	switch {
	case len(own.Block.Figures) == 0 || own.Block.Recorded != nil || own.Block.RowsOrigin != "":
		return true
	case own.RowsSHA256 == "":
		return !n.MissingBefore.Before(at)
	}
	return slices.ContainsFunc(n.Runs, func(run NoteRun) bool { return run.RowsSHA256 == own.RowsSHA256 })
}

// Under is a note's text with this list as its last line, in place of the list
// it has.
func (n NoteRuns) Under(body string) (string, error) {
	line, err := n.Line()
	if err != nil {
		return "", err
	}
	text, _, _ := cutList(body)
	return strings.TrimRight(text, "\n") + "\n\n" + line + "\n", nil
}

// Line is the list as the note's last line. JSON writes < and > escaped, so
// nothing in it ends the HTML comment.
func (n NoteRuns) Line() (string, error) {
	if n.Runs == nil {
		n.Runs = []NoteRun{}
	}
	object, err := json.Marshal(n)
	if err != nil {
		return "", fmt.Errorf("history: the note's list of runs: %w", err)
	}
	return noteOpen + string(object) + noteClose, nil
}

// Reports are the runs as reports, each numbered by its instant, so a later one
// has a higher number as check runs do.
func (n NoteRuns) Reports() []Report {
	reports := make([]Report, len(n.Runs))
	for index, run := range n.Runs {
		reports[index] = run.report()
	}
	return reports
}

func (r NoteRun) report() Report {
	report := Report{CheckRun: r.At.UnixMilli(), RowsSHA256: r.RowsSHA256}
	report.Block.Data.Agents = r.Agents
	for _, figure := range r.Figures {
		report.Block.Figures = append(report.Block.Figures, comment.BlockFigure{Currency: figure.Currency, CostBasis: figure.CostBasis, ListCost: figure.ListCost})
	}
	return report
}

// Totals adds up the runs of one merge request with own, this run's, as Read
// does the check runs of a pull request.
func (n NoteRuns) Totals(own Report) (Totals, error) {
	reports := n.Reports()
	figures, err := Total(append(slices.Clone(reports), own))
	if err != nil {
		return Totals{}, err
	}
	earlier, err := Earlier(reports, own)
	if err != nil {
		return Totals{}, err
	}
	return Totals{Lifetime: comment.Lifetime{Figures: figures, MissingBefore: n.MissingBefore}, Earlier: earlier}, nil
}

// MergedNotes reads the runs that the notes on the latest MergedWindow merge
// requests merged into base list, in one request for the merge requests and one
// for each note. Merge request number, the one the verdict is about, never
// counts. Unlike a check run, a note lists every run of its merge request. A
// note with no list is passed over: the runs before it are older than the ones
// that later notes list. A note that cannot be read fails the whole, as in
// Merged.
func MergedNotes(ctx context.Context, host scm.Notes, base string, number int) ([]Report, error) {
	pulls, err := host.MergedInto(ctx, base, MergedWindow)
	if err != nil {
		return nil, fmt.Errorf("history: list the merge requests merged into %s: %w", base, err)
	}
	var numbers []int
	for _, pull := range pulls {
		if pull.Number != number {
			numbers = append(numbers, pull.Number)
		}
	}
	var reports []Report
	for _, read := range readNotes(ctx, host, numbers) {
		if read.err != nil {
			return nil, read.err
		}
		reports = append(reports, read.runs.Reports()...)
	}
	return reports, nil
}

// noteRead is one merge request's note, and what it lists.
type noteRead struct {
	number int
	note   scm.Note
	runs   NoteRuns
	err    error
}

// readNotes reads the notes of merge requests, parallel at a time, in the order
// of numbers.
func readNotes(ctx context.Context, host scm.Notes, numbers []int) []noteRead {
	return each(numbers, func(number int) noteRead {
		read := noteRead{number: number}
		if read.note, read.err = host.NoteOn(ctx, number, comment.Marker); read.err != nil {
			read.err = fmt.Errorf("history: read the note on merge request %d: %w", number, read.err)
			return read
		}
		if read.runs, read.err = ReadNote(read.note); read.err != nil {
			read.err = fmt.Errorf("merge request %d: %w", number, read.err)
		}
		return read
	})
}

// firstRuns are the runs that notes list, each once, under its first instant.
func firstRuns(reads []noteRead) []NoteRun {
	first := map[string]NoteRun{}
	for _, read := range reads {
		for _, run := range read.runs.Runs {
			if held, seen := first[run.RowsSHA256]; !seen || run.At.Before(held.At) {
				first[run.RowsSHA256] = run
			}
		}
	}
	runs := make([]NoteRun, 0, len(first))
	for _, run := range first {
		runs = append(runs, run)
	}
	slices.SortFunc(runs, func(a, b NoteRun) int {
		return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.RowsSHA256, b.RowsSHA256))
	})
	return runs
}
