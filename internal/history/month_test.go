package history_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/history"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

const thisRepository = "example/widgets"

// day is an instant of December 2026, the month these tests read.
func day(n, hour int) time.Time { return time.Date(2026, 12, n, hour, 0, 0, 0, time.UTC) }

// monthRun is a synthetic run whose report is posted as a check run.
type monthRun struct {
	pull    int
	id      int64
	at      time.Time
	figures []comment.Figure
	digest  string
	// claimed says that a fork's own workflow reported it, so the report names
	// no run of the repository's workflow.
	claimed bool
	kept    *comment.BlockMonth
}

func spent(cost string) []comment.Figure {
	return []comment.Figure{figure("USD", "list_equivalent", cost)}
}

func digestOf(id int64) string { return fmt.Sprintf("%064x", id) }

func (r monthRun) input() comment.Input {
	input := comment.Input{State: comment.Reported, Ledger: comment.Ledger{Rows: len(r.figures), Figures: r.figures}, RowsSHA256: r.digest, Month: r.kept}
	if r.digest == "" {
		input.RowsSHA256 = digestOf(r.id)
	}
	if len(r.figures) == 0 {
		input.State, input.Reason, input.RowsSHA256 = comment.NoRows, comment.EmptyRowsFile, ""
	}
	if !r.claimed {
		input.CIRun = &comment.BlockCIRun{ID: r.id, Attempt: 1}
	}
	return input
}

// post puts a run's check run on the last commit of its pull request, which
// changes then.
func post(t *testing.T, stub *scmtest.Stub, run monthRun) {
	t.Helper()
	output, err := comment.Check(run.input())
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(stub.Pulls, func(pull scmtest.Pull) bool { return pull.Number == run.pull })
	if at < 0 {
		t.Fatalf("no pull request %d", run.pull)
	}
	pull := &stub.Pulls[at]
	if pull.UpdatedAt.Before(run.at) {
		pull.UpdatedAt = run.at
	}
	stub.Checks = append(stub.Checks, scmtest.Check{
		ID: run.id, Name: comment.CheckName, HeadSHA: pull.Commits[len(pull.Commits)-1], Conclusion: policy.Neutral, Text: output.Text, App: "github-actions", StartedAt: run.at,
	})
}

// opened adds a pull request with one commit, from this repository or a fork.
func opened(stub *scmtest.Stub, number int, repository string) {
	stub.Pulls = append(stub.Pulls, scmtest.Pull{Number: number, HeadRepository: repository, Commits: []string{fmt.Sprintf("%040d", number*1000)}})
}

// thisRun is the report that reads the month.
func thisRun(t *testing.T, figures []comment.Figure) history.Report {
	t.Helper()
	object, err := comment.Result(monthRun{id: 1 << 40, figures: figures}.input())
	if err != nil {
		t.Fatal(err)
	}
	report, err := history.Parse([]byte(object))
	if err != nil {
		t.Fatal(err)
	}
	return report
}

// threeMerged are three pull requests of this repository, each with one run of
// USD 2.00 this month and one of USD 50.00 on the last day of the month before.
func threeMerged(t *testing.T) *scmtest.Stub {
	t.Helper()
	stub := scmtest.New(t)
	for number := 1; number <= 3; number++ {
		opened(stub, number, thisRepository)
		post(t, stub, monthRun{pull: number, id: int64(number), at: time.Date(2026, 11, 30, 23, 59, 59, 0, time.UTC), figures: spent("50")})
		post(t, stub, monthRun{pull: number, id: int64(100 + number), at: day(number, 9), figures: spent("2")})
	}
	return stub
}

func TestTheMonthAddsUpWhatItsRunsCost(t *testing.T) {
	for name, c := range map[string]struct {
		change func(stub *scmtest.Stub)
		want   string
		inPart bool
		other  bool
	}{
		"three runs, and none of last month's": {nil, "7.5", false, false},
		"a run on the first instant of the month": {func(stub *scmtest.Stub) {
			post(t, stub, monthRun{pull: 1, id: 110, at: day(1, 0), figures: spent("1")})
		}, "8.5", false, false},
		"rows that two reports state": {func(stub *scmtest.Stub) {
			post(t, stub, monthRun{pull: 1, id: 110, at: day(4, 9), figures: spent("2"), digest: digestOf(101)})
		}, "7.5", false, false},
		"rows of last month, reported again": {func(stub *scmtest.Stub) {
			post(t, stub, monthRun{pull: 1, id: 110, at: day(4, 9), figures: spent("50"), digest: digestOf(1)})
		}, "7.5", false, false},
		"this run's rows, reported before": {func(stub *scmtest.Stub) {
			post(t, stub, monthRun{pull: 1, id: 110, at: day(4, 9), figures: spent("1.5"), digest: digestOf(1 << 40)})
		}, "7.5", false, false},
		"a run with no rows": {func(stub *scmtest.Stub) {
			post(t, stub, monthRun{pull: 1, id: 110, at: day(4, 9)})
		}, "7.5", false, false},
		"every basis": {func(stub *scmtest.Stub) {
			post(t, stub, monthRun{pull: 1, id: 110, at: day(4, 9), figures: append(spent("1"), figure("USD", "measured", "0.25"))})
		}, "8.75", false, false},
		"another currency": {func(stub *scmtest.Stub) {
			post(t, stub, monthRun{pull: 1, id: 110, at: day(4, 9), figures: append(spent("1"), figure("EUR", "measured", "3"))})
		}, "8.5", false, true},
		"a run this repository started on a fork's pull request": {func(stub *scmtest.Stub) {
			opened(stub, 4, "octocat/widgets")
			post(t, stub, monthRun{pull: 4, id: 110, at: day(4, 9), figures: spent("3")})
		}, "10.5", false, false},
		"a run of a fork's own workflow": {func(stub *scmtest.Stub) {
			opened(stub, 4, "octocat/widgets")
			post(t, stub, monthRun{pull: 4, id: 110, at: day(4, 9), figures: spent("3"), claimed: true})
		}, "7.5", false, false},
		"a check run on a replaced head": {func(stub *scmtest.Stub) {
			stub.Pulls[0].Replaced = [][]string{stub.Pulls[0].Commits}
			stub.Pulls[0].Commits = []string{strings.Repeat("a", 40)}
		}, "7.5", false, false},
		"an object nobody can read": {func(stub *scmtest.Stub) {
			post(t, stub, monthRun{pull: 1, id: 110, at: day(4, 9), figures: spent("1")})
			stub.Checks[len(stub.Checks)-1].Text = "no object"
		}, "7.5", true, false},
		"an unreadable object of last month": {func(stub *scmtest.Stub) {
			stub.Checks[0].Text = "no object"
		}, "7.5", false, false},
		"a report that is not over": {func(stub *scmtest.Stub) {
			post(t, stub, monthRun{pull: 1, id: 110, at: day(4, 9), figures: spent("1")})
			stub.Checks[len(stub.Checks)-1].Running = true
		}, "7.5", true, false},
		"a report that states no digest": {func(stub *scmtest.Stub) {
			post(t, stub, monthRun{pull: 1, id: 110, at: day(4, 9), figures: spent("1")})
			last := &stub.Checks[len(stub.Checks)-1]
			last.Text = strings.Replace(last.Text, `"`+digestOf(110)+`"`, "null", 1)
		}, "7.5", true, false},
		"commits that GitHub no longer holds": {func(stub *scmtest.Stub) { stub.Pulls[0].ReplacedGone = true }, "7.5", true, false},
	} {
		t.Run(name, func(t *testing.T) {
			stub := threeMerged(t)
			if c.change != nil {
				c.change(stub)
			}
			read, err := history.ReadMonth(context.Background(), adapter(t, stub), day(20, 9), thisRun(t, spent("1.5")))
			if err != nil {
				t.Fatal(err)
			}
			if got := read.Total; got.USD.String() != c.want || got.InPart != c.inPart || got.OtherCurrency != c.other || got.Trust != policy.Unverified {
				t.Errorf("the month reads %s, in part %t, other currency %t, want %s, %t, %t", got.USD, got.InPart, got.OtherCurrency, c.want, c.inPart, c.other)
			}
			if read.Kept == nil || read.Kept.InPart != c.inPart || read.Kept.OtherCurrency != c.other || read.Kept.Period != "2026-12" {
				t.Errorf("the next report starts from %+v", read.Kept)
			}
		})
	}
}

// TestAMonthNobodyCouldReadIsNoTotal has GitHub refuse the list of pull
// requests, the check runs, and all but the first look. The rule never passes on
// what is left.
func TestAMonthNobodyCouldReadIsNoTotal(t *testing.T) {
	own := thisRun(t, spent("0.5"))
	stub := threeMerged(t)
	stub.Fail["POST /graphql"] = http.StatusForbidden
	if read, err := history.ReadMonth(context.Background(), adapter(t, stub), day(20, 9), own); err == nil || read.Kept != nil || read.Total.InPart || read.Total.USD.Sign() != 0 {
		t.Errorf("without a list the month reads %+v: %v", read, err)
	}
	delete(stub.Fail, "POST /graphql")
	stub.PullsRefused = func(int) bool { return true }
	if read, err := history.ReadMonth(context.Background(), adapter(t, stub), day(20, 9), own); err == nil || read.Kept != nil || read.Total.InPart {
		t.Errorf("without a check run the month reads %+v: %v", read, err)
	}
	asked := 0
	stub.PullsRefused = func(int) bool { asked++; return asked > 1 }
	read, err := history.ReadMonth(context.Background(), adapter(t, stub), day(20, 9), own)
	if err == nil || !read.Total.InPart || read.Total.USD.String() != "6.5" || read.Kept != nil {
		t.Errorf("after the first look alone the month reads %+v: %v", read, err)
	}
}

// TestTheNextReportStartsFromTheMonthThatWasKept reads a month of 150 pull
// requests, posts a report that keeps it, and reads again: the total is the same
// and the pull requests of the days before are not asked for again.
func TestTheNextReportStartsFromTheMonthThatWasKept(t *testing.T) {
	stub := scmtest.New(t)
	for number := 1; number <= 150; number++ {
		opened(stub, number, thisRepository)
		post(t, stub, monthRun{pull: number, id: int64(number), at: day(1, 0).Add(time.Duration(number) * time.Hour), figures: spent("0.1")})
	}
	at := day(20, 9)
	first, err := history.ReadMonth(context.Background(), adapter(t, stub), at, thisRun(t, spent("1")))
	if err != nil || first.Total.USD.String() != "16" || first.Kept == nil {
		t.Fatalf("the month reads %+v: %v", first, err)
	}
	if want := (comment.BlockMonth{Period: "2026-12", ListCostUSD: "15", Reports: 150, ThroughCheckRunID: 150, Through: "2026-12-07T06:00:00Z"}); *first.Kept != want {
		t.Errorf("the month kept is %+v, want %+v", *first.Kept, want)
	}
	opened(stub, 200, thisRepository)
	post(t, stub, monthRun{pull: 200, id: 200, at: at, figures: spent("1"), kept: first.Kept})
	asked := 0
	stub.PullsRefused = func(pulls int) bool { asked += pulls; return false }
	second, err := history.ReadMonth(context.Background(), adapter(t, stub), at.Add(time.Hour), thisRun(t, spent("0.5")))
	if err != nil || second.Total.USD.String() != "16.5" || second.Total.InPart {
		t.Fatalf("the month reads %+v: %v", second, err)
	}
	if want := (comment.BlockMonth{Period: "2026-12", ListCostUSD: "16", Reports: 151, ThroughCheckRunID: 200, Through: "2026-12-20T09:00:00Z"}); *second.Kept != want {
		t.Errorf("the month kept is %+v, want %+v", *second.Kept, want)
	}
	// The 100 that changed last at their last commit, and in whole the ones that
	// changed since an hour before the month that was kept ends.
	if asked != 103 {
		t.Errorf("asked for the check runs of %d pull requests", asked)
	}
}

// TestOnlyAMonthThatCanBeOneIsStartedFrom posts reports whose kept month is of
// another month, reaches past its own check run or its own start, or states no
// amount. None of them moves the total. Of two that can be one, the larger sum
// stands: a job can change what a report kept, and a smaller one would hide what
// was spent.
func TestOnlyAMonthThatCanBeOneIsStartedFrom(t *testing.T) {
	month := func(change func(*comment.BlockMonth)) *comment.BlockMonth {
		kept := &comment.BlockMonth{Period: "2026-12", ListCostUSD: "40", Reports: 9, ThroughCheckRunID: 109, Through: "2026-12-04T08:00:00Z"}
		if change != nil {
			change(kept)
		}
		return kept
	}
	for name, c := range map[string]struct {
		kept []*comment.BlockMonth
		want string
	}{
		"another month":           {[]*comment.BlockMonth{month(func(m *comment.BlockMonth) { m.Period = "2026-11" })}, "7.5"},
		"past its own check run":  {[]*comment.BlockMonth{month(func(m *comment.BlockMonth) { m.ThroughCheckRunID = 110 })}, "7.5"},
		"no check run":            {[]*comment.BlockMonth{month(func(m *comment.BlockMonth) { m.ThroughCheckRunID = 0 })}, "7.5"},
		"past its own start":      {[]*comment.BlockMonth{month(func(m *comment.BlockMonth) { m.Through = "2026-12-04T09:00:01Z" })}, "7.5"},
		"no instant":              {[]*comment.BlockMonth{month(func(m *comment.BlockMonth) { m.Through = "yesterday" })}, "7.5"},
		"below zero":              {[]*comment.BlockMonth{month(func(m *comment.BlockMonth) { m.ListCostUSD = "-40" })}, "7.5"},
		"no amount":               {[]*comment.BlockMonth{month(func(m *comment.BlockMonth) { m.ListCostUSD = "much" })}, "7.5"},
		"one that can be":         {[]*comment.BlockMonth{month(nil)}, "41.5"},
		"a smaller one beside it": {[]*comment.BlockMonth{month(nil), month(func(m *comment.BlockMonth) { m.ListCostUSD, m.ThroughCheckRunID = "0", 110 })}, "41.5"},
	} {
		t.Run(name, func(t *testing.T) {
			stub := threeMerged(t)
			opened(stub, 4, thisRepository)
			for index, kept := range c.kept {
				post(t, stub, monthRun{pull: 4, id: int64(110 + index), at: day(4, 9), kept: kept})
			}
			read, err := history.ReadMonth(context.Background(), adapter(t, stub), day(20, 9), thisRun(t, spent("1.5")))
			if err != nil || read.Total.USD.String() != c.want {
				t.Errorf("the month reads %s, want %s: %v", read.Total.USD, c.want, err)
			}
		})
	}
}

// TestAChainOfReportsNeverLosesARun posts 240 reports over two months on some 120
// pull requests, new commits, force pushes, runs started again and forks among
// them. Each report reads the month before it is posted and keeps what the
// reader gives it, and each total is what the runs of the month cost.
func TestAChainOfReportsNeverLosesARun(t *testing.T) {
	for seed := range uint64(3) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) { chainOfReports(t, rand.New(rand.NewPCG(seed, 1))) })
	}
}

func chainOfReports(t *testing.T, random *rand.Rand) {
	t.Helper()
	stub := scmtest.New(t)
	host := adapter(t, stub)
	at := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	type cost struct {
		at  time.Time
		usd decimal.Decimal
	}
	costs := map[string]cost{}
	commits, last := 0, monthRun{}
	for step := range 240 {
		at = at.Add(time.Duration(1+random.IntN(400)) * time.Minute)
		if len(stub.Pulls) == 0 || random.IntN(2) == 0 {
			repository := thisRepository
			if random.IntN(5) == 0 {
				repository = "octocat/widgets"
			}
			opened(stub, len(stub.Pulls)+1, repository)
			stub.Pulls[len(stub.Pulls)-1].UpdatedAt = at
		}
		pull := &stub.Pulls[max(0, len(stub.Pulls)-1-random.IntN(60))]
		again := last.pull > 0 && random.IntN(6) == 0
		change := random.IntN(4)
		if again {
			// A report started again is on the commit it was on.
			pull, change = &stub.Pulls[last.pull-1], 3
		}
		switch change {
		case 0:
			commits++
			pull.Commits = append(pull.Commits, fmt.Sprintf("%040d", 9000000+commits))
		case 1:
			commits++
			pull.Replaced = append(pull.Replaced, pull.Commits)
			pull.Commits = []string{fmt.Sprintf("%040d", 9000000+commits)}
		}
		run := monthRun{pull: pull.Number, id: int64(1000 + step), at: at, figures: spent(fmt.Sprintf("%d.%02d", random.IntN(3), random.IntN(100))), claimed: pull.HeadRepository != thisRepository && random.IntN(2) == 0}
		if again {
			run.figures, run.digest, run.claimed = last.figures, last.digest, last.claimed
		} else {
			run.digest = digestOf(run.id)
		}
		last = run
		object, err := comment.Result(run.input())
		if err != nil {
			t.Fatal(err)
		}
		own, err := history.Parse([]byte(object))
		if err != nil {
			t.Fatal(err)
		}
		if run.claimed {
			post(t, stub, run)
			continue
		}
		read, err := history.ReadMonth(context.Background(), host, at, own)
		if err != nil {
			t.Fatalf("step %d: %v", step, err)
		}
		if _, told := costs[own.RowsSHA256]; !told {
			costs[own.RowsSHA256] = cost{at, run.figures[0].Cost}
		}
		var want decimal.Decimal
		for _, one := range costs {
			if one.at.Month() == at.Month() {
				want = want.Add(one.usd)
			}
		}
		if read.Total.USD.Cmp(want) != 0 || read.Total.InPart {
			t.Fatalf("step %d at %s: the month reads %s, in part %t, want %s", step, at, read.Total.USD, read.Total.InPart, want)
		}
		run.kept = read.Kept
		post(t, stub, run)
	}
}

// TestMonthOfAddsUpTheReportsSomebodyChose reads the same total from a file's
// objects, whatever their check runs' order.
func TestMonthOfAddsUpTheReportsSomebodyChose(t *testing.T) {
	stub := threeMerged(t)
	var chosen []scmtest.Check
	for _, check := range stub.Checks {
		if check.ID > 100 {
			chosen = append(chosen, check)
		}
	}
	checks := listed(chosen)
	total, err := history.MonthOf(checks, thisRun(t, spent("1.5")))
	if err != nil || total.USD.String() != "7.5" || total.InPart {
		t.Errorf("the month reads %+v: %v", total, err)
	}
	checks[1].Text = "no object"
	if total, err = history.MonthOf(checks, thisRun(t, spent("1.5"))); err != nil || total.USD.String() != "5.5" || !total.InPart {
		t.Errorf("with an object nobody can read the month reads %+v: %v", total, err)
	}
}

func listed(checks []scmtest.Check) []scm.ListedCheck {
	var all []scm.ListedCheck
	for _, check := range checks {
		all = append(all, scm.ListedCheck{ID: check.ID, Text: check.Text})
	}
	return all
}
