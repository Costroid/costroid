package main

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/history"
	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

// madeRun is a run of USD 1.00 whose rows' digest repeats digit.
func madeRun(host scm.Notes, digit string) *notedRuns {
	own := history.Report{RowsSHA256: strings.Repeat(digit, 64)}
	own.Block.Figures = []comment.BlockFigure{{Currency: "USD", CostBasis: "list_equivalent", ListCost: "1.00"}}
	return &notedRuns{host: host, number: scmtest.GitLabRequest, own: own, at: time.Now()}
}

// noteOf is the note of a report on runs, whose text names it.
func noteOf(t *testing.T, text string, digits ...string) string {
	t.Helper()
	var listed history.NoteRuns
	for _, digit := range digits {
		run := madeRun(nil, digit)
		listed = run.with(listed)
	}
	body, err := listed.Under(textOf(text))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func textOf(name string) string { return comment.Marker + "\nThe report of " + name + ".\n" }

// listedIn names the runs a note lists, by the digit of each.
func listedIn(t *testing.T, body string) string {
	t.Helper()
	listed, err := history.ReadNote(scm.Note{Found: true, Body: body})
	if err != nil {
		t.Fatalf("%v:\n%s", err, body)
	}
	var digits []string
	for _, run := range listed.Runs {
		digits = append(digits, run.RowsSHA256[:1])
	}
	slices.Sort(digits)
	return strings.Join(digits, "")
}

// turns lets the requests of several reports for a merge request's notes through
// one at a time, in the order that names their reports. Those it does not name
// follow it.
type turns struct {
	mu    sync.Mutex
	moved *sync.Cond
	order string
}

// turnTaker is one report's transport.
type turnTaker struct {
	*turns
	name string
}

func (t turnTaker) RoundTrip(request *http.Request) (*http.Response, error) {
	if strings.Contains(request.URL.Path, "/notes") {
		t.mu.Lock()
		defer t.mu.Unlock()
		for t.order != "" && !strings.HasPrefix(t.order, t.name) {
			t.moved.Wait()
		}
		defer t.moved.Broadcast()
		t.order = strings.TrimPrefix(t.order, t.name)
	}
	return http.DefaultTransport.RoundTrip(request)
}

// leaves drops the turns a report did not take.
func (t turnTaker) leaves() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.order = strings.ReplaceAll(t.order, t.name, "")
	t.moved.Broadcast()
}

// ordersOf are the orders in which two reports can each take steps steps.
func ordersOf(a, b int) []string {
	if a == 0 || b == 0 {
		return []string{strings.Repeat("a", a) + strings.Repeat("b", b)}
	}
	var orders []string
	for _, rest := range ordersOf(a-1, b) {
		orders = append(orders, "a"+rest)
	}
	for _, rest := range ordersOf(a, b-1) {
		orders = append(orders, "b"+rest)
	}
	return orders
}

// stepOf is where a report takes its nth step in an order.
func stepOf(order, name string, n int) int {
	for at := range order {
		if order[at:at+1] == name {
			if n--; n == 0 {
				return at
			}
		}
	}
	return -1
}

// TestTwoReportsThatCrossBothStayListed crosses two reports on one merge request
// in every order. Each reads the note, writes it and reads it again. A run is
// lost in one case alone: the other report reads before this one writes, and
// writes after this one has read again. A report waits so that this cannot be.
func TestTwoReportsThatCrossBothStayListed(t *testing.T) {
	const read, write, again = 1, 2, 3
	for _, earlier := range []bool{false, true} {
		orders := ordersOf(3, 3)
		if len(orders) != 20 {
			t.Fatalf("%d orders, want 20", len(orders))
		}
		for _, order := range orders {
			t.Run(fmt.Sprintf("earlier=%t/%s", earlier, order), func(t *testing.T) {
				stub := scmtest.NewGitLab(t)
				want := "ab"
				if earlier {
					stub.Notes = []scmtest.Note{{ID: 1, Body: noteOf(t, "an earlier run", "0"), AuthorID: stub.UserID}}
					want = "0"
					for _, pair := range []string{"ab", "ba"} {
						own, other := pair[:1], pair[1:]
						if stepOf(order, other, read) > stepOf(order, own, write) || stepOf(order, other, write) < stepOf(order, own, again) {
							want += own
						}
					}
				}
				taken := &turns{order: order}
				taken.moved = sync.NewCond(&taken.mu)
				var group sync.WaitGroup
				for _, name := range []string{"a", "b"} {
					taker := turnTaker{taken, name}
					host, err := scm.NewGitLab(scm.GitLabOptions{API: stub.API(), Project: stub.Project, Client: &http.Client{Transport: taker}, Tokens: scm.StaticToken(stub.Token)})
					if err != nil {
						t.Fatal(err)
					}
					group.Go(func() {
						defer taker.leaves()
						var stderr strings.Builder
						if err := madeRun(host, name).write(t.Context(), comment.Marker, textOf(name), &stderr); err != nil || stderr.Len() != 0 {
							t.Errorf("report %s: %v, %s", name, err, stderr.String())
						}
					})
				}
				group.Wait()
				if got := listedIn(t, stub.Notes[0].Body); got != sorted(want) {
					t.Errorf("the note lists the runs %q, want %q:\n%s", got, sorted(want), stub.Notes[0].Body)
				}
				if strings.Count(stub.Notes[0].Body, "costroid:runs") != 1 || !strings.Contains(stub.Notes[0].Body, "The report of ") {
					t.Errorf("the note holds no report's text and one list:\n%s", stub.Notes[0].Body)
				}
			})
		}
	}
}

func sorted(letters string) string {
	parts := strings.Split(letters, "")
	slices.Sort(parts)
	return strings.Join(parts, "")
}

// slowNote is one merge request's note on a host that takes a while from each
// read to the write made of it.
type slowNote struct {
	scm.Notes
	mu      sync.Mutex
	body    string
	between func() time.Duration
	writes  int
	// after changes the note once it was written.
	after func(body string) string
}

func (s *slowNote) RewriteNote(_ context.Context, _ int, _ string, body func(scm.Note) string) error {
	s.mu.Lock()
	standing := s.body
	between := s.between()
	s.mu.Unlock()
	text := body(scm.Note{Found: standing != "", Body: standing})
	time.Sleep(between)
	s.mu.Lock()
	defer s.mu.Unlock()
	if text != "" {
		s.writes++
		if s.body = text; s.after != nil {
			s.body = s.after(text)
		}
	}
	return nil
}

// TestReportsAtOneMomentAllStayListed has two to four reports begin within three
// seconds, each up to 0.6 seconds from its read to its write. One can write over
// the note, the next put the run back and a third, which read between them, take
// it out again, so the wait covers three such times.
func TestReportsAtOneMomentAllStayListed(t *testing.T) {
	settles := noteSettles
	t.Cleanup(func() { noteSettles = settles })
	noteSettles = 2 * time.Second
	random := rand.New(rand.NewPCG(1, 2))
	for range 500 {
		reports := 2 + random.IntN(3)
		begins := make([]time.Duration, reports)
		for index := range begins {
			begins[index] = random.N(3 * time.Second)
		}
		synctest.Test(t, func(t *testing.T) {
			host := &slowNote{body: noteOf(t, "an earlier run", "0"), between: func() time.Duration { return random.N(noteSettles * 3 / 10) }}
			var group sync.WaitGroup
			for index, begin := range begins {
				group.Go(func() {
					time.Sleep(begin)
					var stderr strings.Builder
					digit := fmt.Sprint(index + 1)
					if err := madeRun(host, digit).write(t.Context(), comment.Marker, textOf(digit), &stderr); err != nil || stderr.Len() != 0 {
						t.Errorf("report %s: %v, %s", digit, err, stderr.String())
					}
				})
			}
			group.Wait()
			if got, want := listedIn(t, host.body), "01234"[:reports+1]; got != want {
				t.Errorf("reports that begin at %v leave the runs %q, want %q", begins, got, want)
			}
		})
	}
}

// TestARunThatCannotStayListedIsSaid has another program write over the note
// each time, take it away, or put a list there that this release cannot read.
// The note was posted, so the report goes on, and the job's log says it.
func TestARunThatCannotStayListedIsSaid(t *testing.T) {
	other := noteOf(t, "another run", "0")
	for name, test := range map[string]struct {
		after  string
		writes int
		said   string
	}{
		"written over": {other, noteWrites, "other reports wrote over it 4 times"},
		"gone":         {"", 1, "the note is gone"},
		"newer":        {strings.Replace(other, `"v":1`, `"v":9`, 1), 1, "of version 9"},
	} {
		t.Run(name, func(t *testing.T) {
			host := &slowNote{between: func() time.Duration { return 0 }, after: func(string) string { return test.after }}
			var stderr strings.Builder
			if err := madeRun(host, "a").write(t.Context(), comment.Marker, textOf("a"), &stderr); err != nil {
				t.Fatal(err)
			}
			if host.writes != test.writes || strings.Count(stderr.String(), "warning: later reports can miss this run") != 1 || !strings.Contains(stderr.String(), test.said) {
				t.Errorf("%d writes, want %d, and the log says %q", host.writes, test.writes, stderr.String())
			}
		})
	}
}

// TestAReportWithNothingToListReadsItsNoteOnce asks GitLab nothing more, and
// waits for nothing.
func TestAReportWithNothingToListReadsItsNoteOnce(t *testing.T) {
	reads := 0
	host := &slowNote{between: func() time.Duration { reads++; return 0 }}
	run := madeRun(host, "a")
	run.own = history.Report{}
	var stderr strings.Builder
	if err := run.write(t.Context(), comment.Marker, textOf("a"), &stderr); err != nil || reads != 1 || stderr.Len() != 0 {
		t.Errorf("%d reads, %v, %s", reads, err, stderr.String())
	}
}

// TestARunWithNoDigestStaysMissing keeps the word that a run is missing through
// a write over it.
func TestARunWithNoDigestStaysMissing(t *testing.T) {
	first := true
	host := &slowNote{between: func() time.Duration { return 0 }}
	host.after = func(text string) string {
		if first {
			first = false
			return noteOf(t, "another run", "0")
		}
		return text
	}
	run := madeRun(host, "a")
	run.own, run.unlisted = history.Report{}, fmt.Errorf("no digest")
	var stderr strings.Builder
	if err := run.write(t.Context(), comment.Marker, textOf("a"), &stderr); err != nil || stderr.Len() != 0 {
		t.Fatalf("%v, %s", err, stderr.String())
	}
	listed, err := history.ReadNote(scm.Note{Found: true, Body: host.body})
	if err != nil || listed.MissingBefore.Before(run.at) || len(listed.Runs) != 1 {
		t.Errorf("the note lists %+v, %v, want the other run and that one is missing", listed, err)
	}
}
