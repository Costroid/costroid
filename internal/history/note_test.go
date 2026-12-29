package history_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/history"
	"github.com/Costroid/costroid/internal/scm"
)

// noteHost is a project whose notes are held in memory. As on GitLab, a written
// note dates its merge request's last change, but not within a minute of the
// last one.
type noteHost struct {
	now     time.Time
	changed map[int]time.Time
	merged  map[int]time.Time
	notes   map[int]scm.Note
	refuse  map[int]error
	read    []int
}

func newNoteHost() *noteHost {
	return &noteHost{changed: map[int]time.Time{}, merged: map[int]time.Time{}, notes: map[int]scm.Note{}, refuse: map[int]error{}}
}

func (h *noteHost) NoteOn(_ context.Context, number int, _ string) (scm.Note, error) {
	note := h.notes[number]
	note.ReadAt = h.now
	return note, h.refuse[number]
}

func (h *noteHost) RewriteNote(_ context.Context, number int, _ string, body func(scm.Note) string) error {
	note := h.notes[number]
	note.Body, note.Found, note.UpdatedAt = body(note), true, h.now
	h.notes[number] = note
	if h.now.Sub(h.changed[number]) > time.Minute {
		h.changed[number] = h.now
	}
	return nil
}

func (h *noteHost) latest(instants map[int]time.Time, since time.Time) []int {
	var numbers []int
	for number, at := range instants {
		if !at.Before(since) {
			numbers = append(numbers, number)
		}
	}
	slices.SortFunc(numbers, func(a, b int) int { return instants[b].Compare(instants[a]) })
	return numbers
}

func (h *noteHost) PullsUpdatedSince(_ context.Context, since time.Time, limit int) ([]scm.UpdatedPull, bool, error) {
	var pulls []scm.UpdatedPull
	for _, number := range h.latest(h.changed, since) {
		pulls = append(pulls, scm.UpdatedPull{Number: number, UpdatedAt: h.changed[number]})
	}
	return pulls[:min(len(pulls), limit)], len(pulls) > limit, h.refuse[0]
}

func (h *noteHost) MergedInto(_ context.Context, _ string, limit int) ([]scm.MergedHead, error) {
	var pulls []scm.MergedHead
	for _, number := range h.latest(h.merged, time.Time{}) {
		pulls = append(pulls, scm.MergedHead{Number: number, MergedAt: h.merged[number]})
	}
	return pulls[:min(len(pulls), limit)], h.refuse[0]
}

// counted is the host with each note it is asked for kept by number.
type counted struct {
	*noteHost
	ask chan int
}

func (c counted) NoteOn(ctx context.Context, number int, marker string) (scm.Note, error) {
	c.ask <- number
	return c.noteHost.NoteOn(ctx, number, marker)
}

// reported is one run of an agent as its report states it.
func reported(t *testing.T, id int64, agent, cost string) history.Report {
	t.Helper()
	input := monthRun{id: id, figures: spent(cost)}.input()
	input.Ledger.Agents = []comment.Data{comment.Data(agent)}
	object, err := comment.Result(input)
	if err != nil {
		t.Fatal(err)
	}
	report, err := history.Parse([]byte(object))
	if err != nil {
		t.Fatal(err)
	}
	return report
}

// report writes the note of own on a merge request at an instant, as costroid
// report does, and returns the month it read before, in part or not.
func (h *noteHost) report(t *testing.T, number int, at time.Time, own history.Report) (usd string, inPart bool) {
	t.Helper()
	h.now = at
	asked := make(chan int, 1000)
	total, kept, err := history.ReadNotedMonth(context.Background(), counted{h, asked}, number, history.ReportNotes, at, own)
	if err != nil {
		t.Fatalf("at %s: %v", at, err)
	}
	close(asked)
	h.read = nil
	for each := range asked {
		h.read = append(h.read, each)
	}
	if len(h.read) > history.ReportNotes {
		t.Fatalf("one report read %d notes", len(h.read))
	}
	h.write(t, number, own, kept)
	return total.USD.String(), total.InPart
}

func (h *noteHost) write(t *testing.T, number int, own history.Report, kept *history.NoteMonth) {
	t.Helper()
	err := h.RewriteNote(context.Background(), number, comment.Marker, func(note scm.Note) string {
		runs, err := history.ReadNote(note)
		if err != nil {
			t.Fatal(err)
		}
		runs = runs.With(own, h.now)
		runs.Month = kept
		line, err := runs.Line()
		if err != nil {
			t.Fatal(err)
		}
		return comment.Marker + "\nThis run cost something.\n\n" + line + "\n"
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestTheMonthAddsUpWhatTheNotesList has three merge requests of USD 2.00 each
// this month, and one of USD 50.00 on the last day of the month before.
func TestTheMonthAddsUpWhatTheNotesList(t *testing.T) {
	host := newNoteHost()
	host.report(t, 1, time.Date(2026, 11, 30, 23, 59, 59, 0, time.UTC), reported(t, 1, "claude", "50"))
	for number := 1; number <= 3; number++ {
		host.report(t, number, day(number, 9), reported(t, int64(100+number), "claude", "2"))
	}
	if usd, inPart := host.report(t, 4, day(4, 9), reported(t, 104, "claude", "1.50")); usd != "7.5" || inPart {
		t.Errorf("the month reads %s, in part %t, want 7.5", usd, inPart)
	}
	// The same rows reported again are the same run.
	if usd, inPart := host.report(t, 4, day(4, 10), reported(t, 104, "claude", "1.50")); usd != "7.5" || inPart {
		t.Errorf("reported again, the month reads %s, in part %t, want 7.5", usd, inPart)
	}
	if usd, _ := host.report(t, 5, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), reported(t, 105, "claude", "0.25")); usd != "0.25" {
		t.Errorf("the next month begins at %s, want 0.25", usd)
	}
}

// TestAMonthOfNotesThatIsReadInPart holds each way a note can be missing from
// the total to a total that says so.
func TestAMonthOfNotesThatIsReadInPart(t *testing.T) {
	const old = comment.Marker + "\nA note with no list.\n"
	for name, test := range map[string]struct {
		change func(*noteHost)
		usd    string
		inPart bool
	}{
		"nothing is missing": {func(*noteHost) {}, "3", false},
		"a note of an earlier release, of this month": {func(h *noteHost) {
			h.notes[9], h.changed[9] = scm.Note{Found: true, Body: old, UpdatedAt: day(3, 0)}, day(3, 0)
		}, "3", true},
		"a note of an earlier release, of the month before": {func(h *noteHost) {
			h.notes[9], h.changed[9] = scm.Note{Found: true, Body: old, UpdatedAt: day(1, 0).Add(-time.Second)}, day(3, 0)
		}, "3", false},
		"a note of another user's": {func(h *noteHost) {
			h.notes[9], h.changed[9] = scm.Note{OthersUpdatedAt: day(3, 0)}, day(3, 0)
		}, "3", true},
		"a merge request with no note": {func(h *noteHost) { h.changed[9] = day(3, 0) }, "3", false},
		"more merge requests than one report reads": {func(h *noteHost) {
			for number := 100; number < 170; number++ {
				h.changed[number] = day(4, 0)
			}
		}, "1", true},
	} {
		t.Run(name, func(t *testing.T) {
			host := newNoteHost()
			host.now = day(2, 0)
			host.changed[1] = day(2, 0)
			host.write(t, 1, reported(t, 1, "claude", "2"), nil)
			test.change(host)
			if usd, inPart := host.report(t, 2, day(5, 0), reported(t, 2, "claude", "1")); usd != test.usd || inPart != test.inPart {
				t.Errorf("the month reads %s, in part %t, want %s, %t", usd, inPart, test.usd, test.inPart)
			}
		})
	}
}

// TestAMonthOfNotesThatCannotBeRead gives no total when the list of merge
// requests is refused, and one in part when a note is. Neither loses the month
// that was kept.
func TestAMonthOfNotesThatCannotBeRead(t *testing.T) {
	refused := errors.New("refused")
	host := newNoteHost()
	host.report(t, 1, day(2, 0), reported(t, 1, "claude", "2"))
	host.report(t, 2, day(3, 0), reported(t, 2, "claude", "2"))
	host.refuse[1] = refused
	host.changed[1] = day(3, 12)
	own := reported(t, 3, "claude", "1")
	total, kept, err := history.ReadNotedMonth(context.Background(), host, 3, history.ReportNotes, day(4, 0), own)
	if !errors.Is(err, refused) || total == nil || !total.InPart || total.USD.String() != "5" {
		t.Errorf("with a note refused the month is %+v, %v", total, err)
	}
	if kept == nil || kept.ListCostUSD != "2" || kept.InPart {
		t.Errorf("with a note refused the month to keep is %+v", kept)
	}
	host.refuse = map[int]error{0: refused}
	if total, kept, err = history.ReadNotedMonth(context.Background(), host, 3, history.ReportNotes, day(4, 0), own); !errors.Is(err, refused) || total != nil || kept != nil {
		t.Errorf("with the list refused the month is %+v, %+v, %v", total, kept, err)
	}
}

// TestTheLargestKeptMonthStands forges a smaller month than the true one, one
// that says it reaches past its note, and one of another month.
func TestTheLargestKeptMonthStands(t *testing.T) {
	host := newNoteHost()
	for number := 1; number <= 3; number++ {
		host.report(t, number, day(number, 9), reported(t, int64(number), "claude", "2"))
	}
	for number, forged := range map[int]history.NoteMonth{
		11: {Period: "2026-12", ListCostUSD: "0", Through: day(3, 20)},
		12: {Period: "2026-12", ListCostUSD: "900", Through: day(9, 0)},
		13: {Period: "2026-11", ListCostUSD: "900", Through: day(3, 20)},
		14: {Period: "2026-12", ListCostUSD: "-900", Through: day(3, 20)},
		15: {Period: "2026-12", ListCostUSD: "much", Through: day(3, 20)},
	} {
		host.now = day(3, 21)
		host.write(t, number, reported(t, int64(number), "claude", "0"), &forged)
	}
	if usd, inPart := host.report(t, 4, day(4, 9), reported(t, 4, "claude", "1")); usd != "7" || inPart {
		t.Errorf("the month reads %s, in part %t, want 7", usd, inPart)
	}
}

// TestAChainOfNotesNeverLosesARun reports made runs on made merge requests, with
// runs reported again and changes that no report made among them. Each total is
// what the runs of the month cost, and a report reads few notes for it.
func TestAChainOfNotesNeverLosesARun(t *testing.T) {
	for seed := range uint64(4) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			random := rand.New(rand.NewPCG(seed, 2))
			host := newNoteHost()
			at := time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)
			type cost struct {
				at  time.Time
				usd decimal.Decimal
			}
			costs := map[string]cost{}
			opened, asked := 0, 0
			type run struct {
				number int
				own    history.Report
			}
			var last run
			const steps = 500
			for step := range steps {
				at = at.Add(time.Duration(1+random.IntN(200*60)) * time.Second)
				if opened == 0 || random.IntN(2) == 0 {
					opened++
					host.changed[opened] = at.Add(-time.Duration(random.IntN(90)) * time.Minute)
				}
				if random.IntN(3) == 0 {
					// Somebody else changes a merge request.
					host.changed[1+random.IntN(opened)] = at
				}
				this := run{max(1, opened-random.IntN(40)), reported(t, int64(1000+step), "claude", fmt.Sprintf("%d.%02d", random.IntN(3), random.IntN(100)))}
				if last.number > 0 && random.IntN(6) == 0 {
					this = last
				}
				last = this
				if _, told := costs[this.own.RowsSHA256]; !told {
					usd, err := comment.FigureCost(this.own.Block.Figures[0])
					if err != nil {
						t.Fatal(err)
					}
					costs[this.own.RowsSHA256] = cost{at, usd}
				}
				var want decimal.Decimal
				for _, one := range costs {
					if one.at.Month() == at.Month() {
						want = want.Add(one.usd)
					}
				}
				usd, inPart := host.report(t, this.number, at, this.own)
				if usd != want.String() || inPart {
					t.Fatalf("step %d at %s: the month reads %s, in part %t, want %s", step, at, usd, inPart, want)
				}
				asked += len(host.read)
			}
			if asked > 15*steps {
				t.Errorf("a report read %d notes on average", asked/steps)
			}
		})
	}
}

// TestAKeptMonthMeetsTheRunsAfterIt reports forty runs, each on a merge request
// of its own, half a minute apart. The month that a report keeps ends at a run's
// own instant, and more merge requests changed after it than are read first.
func TestAKeptMonthMeetsTheRunsAfterIt(t *testing.T) {
	host := newNoteHost()
	for number := 1; number <= 40; number++ {
		at := day(2, 0).Add(time.Duration(number) * 30 * time.Second)
		if usd, inPart := host.report(t, number, at, reported(t, int64(number), "claude", "1")); usd != fmt.Sprint(number) || inPart {
			t.Fatalf("after %d runs of USD 1 the month reads %s, in part %t", number, usd, inPart)
		}
	}
	runs, err := history.ReadNote(host.notes[40])
	if err != nil || runs.Month == nil || !runs.Month.Through.Equal(day(2, 0).Add(10*time.Minute)) || runs.Month.ListCostUSD != "20" || runs.Month.Reports != 20 {
		t.Errorf("the last report keeps %+v, %v", runs.Month, err)
	}
}

// TestANoteListsTheRunsOfItsMergeRequest reads back what a report wrote, with a
// name in it that would end an HTML comment.
func TestANoteListsTheRunsOfItsMergeRequest(t *testing.T) {
	host := newNoteHost()
	host.now = day(1, 0)
	host.write(t, 1, reported(t, 1, "claude", "2"), nil)
	host.now = day(2, 0)
	host.write(t, 1, reported(t, 2, "--> <b>claude</b>", "3"), nil)
	host.write(t, 1, reported(t, 1, "claude", "9"), nil)
	body := host.notes[1].Body
	if strings.Count(body, "-->") != strings.Count(body, "<!--") || strings.Contains(body, "<b>") {
		t.Errorf("the list ends its own HTML comment:\n%s", body)
	}
	runs, err := history.ReadNote(host.notes[1])
	if err != nil || len(runs.Runs) != 2 || !runs.MissingBefore.IsZero() || !runs.Runs[0].At.Equal(day(1, 0)) || runs.Runs[0].Figures[0].ListCost != "2" {
		t.Fatalf("the note lists %+v, %v", runs, err)
	}
	totals, err := runs.Totals(reported(t, 3, "claude", "1"))
	if err != nil || len(totals.Lifetime.Figures) != 1 || totals.Lifetime.Figures[0].Cost.String() != "6" || totals.Lifetime.Figures[0].Reports != 3 || totals.Earlier.USD.String() != "5" {
		t.Errorf("the totals are %+v, %v", totals, err)
	}
}

func TestALongListDropsItsOldestRunsAndSaysSo(t *testing.T) {
	var runs history.NoteRuns
	for index := range 1003 {
		runs = runs.With(reported(t, int64(1+index), "claude", "1"), day(1, 0).Add(time.Duration(index)*time.Second))
	}
	if len(runs.Runs) != 1000 || !runs.MissingBefore.Equal(day(1, 0).Add(2*time.Second)) || !runs.Runs[0].At.Equal(day(1, 0).Add(3*time.Second)) {
		t.Errorf("the list holds %d runs from %s, and says %s", len(runs.Runs), runs.Runs[0].At, runs.MissingBefore)
	}
	if line, err := runs.Line(); err != nil || len(line) > 300_000 {
		t.Errorf("the list takes %d bytes, %v", len(line), err)
	}
}

// TestAListThatNoReportWroteIsRefused refuses a changed list whole, and still
// says up to when runs can be missing.
func TestAListThatNoReportWroteIsRefused(t *testing.T) {
	run := `{"rows_sha256":"` + digestOf(1) + `","at":"2026-12-01T00:00:00Z","figures":[{"currency":"USD","cost_basis":"list_equivalent","list_cost":"1"}]}`
	for name, line := range map[string]string{
		"no end":             `<!-- costroid:runs {"v":1,"runs":[]}`,
		"no object":          `<!-- costroid:runs x -->`,
		"another version":    `<!-- costroid:runs {"v":2,"runs":[]} -->`,
		"no digest":          `<!-- costroid:runs {"v":1,"runs":[` + strings.Replace(run, digestOf(1), "1", 1) + `]} -->`,
		"no instant":         `<!-- costroid:runs {"v":1,"runs":[` + strings.Replace(run, `"at":"2026-12-01T00:00:00Z",`, "", 1) + `]} -->`,
		"no amount":          `<!-- costroid:runs {"v":1,"runs":[` + strings.Replace(run, `"list_cost":"1"`, `"list_cost":"one"`, 1) + `]} -->`,
		"an unknown basis":   `<!-- costroid:runs {"v":1,"runs":[` + strings.Replace(run, "list_equivalent", "guessed", 1) + `]} -->`,
		"a currency of none": `<!-- costroid:runs {"v":1,"runs":[` + strings.Replace(run, "USD", "dollars", 1) + `]} -->`,
	} {
		t.Run(name, func(t *testing.T) {
			runs, err := history.ReadNote(scm.Note{Found: true, Body: comment.Marker + "\n\n" + line + "\n", UpdatedAt: day(2, 0)})
			if err == nil || len(runs.Runs) != 0 || !runs.MissingBefore.Equal(day(2, 0)) {
				t.Errorf("the list reads %+v, %v", runs, err)
			}
		})
	}
	if runs, err := history.ReadNote(scm.Note{Found: true, Body: comment.Marker + "\n\n<!-- costroid:runs {\"v\":1,\"runs\":[" + run + "]} -->", UpdatedAt: day(2, 0)}); err != nil || len(runs.Runs) != 1 {
		t.Errorf("the list itself reads %+v, %v", runs, err)
	}
}

// TestTheBaselineOfNotes reads the runs of the merged merge requests, but for
// this one's, and passes over a note with no list.
func TestTheBaselineOfNotes(t *testing.T) {
	host := newNoteHost()
	for number := 1; number <= 12; number++ {
		host.now, host.merged[number] = day(number, 0), day(number, 1)
		host.write(t, number, reported(t, int64(number), "claude", fmt.Sprint(number)), nil)
	}
	host.notes[3] = scm.Note{Found: true, Body: comment.Marker + "\nold", UpdatedAt: day(3, 0)}
	delete(host.notes, 4)
	reports, err := history.MergedNotes(context.Background(), host, "main", 12)
	if err != nil || len(reports) != 9 {
		t.Fatalf("the baseline reads %d runs, %v, want 9", len(reports), err)
	}
	costs, err := history.RunCosts(reports, reported(t, 50, "claude", "1"))
	if err != nil || len(costs) != 9 {
		t.Errorf("the baseline has %d costs, %v, want 9", len(costs), err)
	}
	if costs, err = history.RunCosts(reports, reported(t, 50, "codex", "1")); err != nil || len(costs) != 0 {
		t.Errorf("another agent's baseline has %d costs, %v", len(costs), err)
	}
	host.notes[5] = scm.Note{Found: true, Body: comment.Marker + "\n<!-- costroid:runs x -->", UpdatedAt: day(5, 0)}
	if _, err := history.MergedNotes(context.Background(), host, "main", 12); err == nil {
		t.Error("a baseline was read past a list that nobody can read")
	}
}
