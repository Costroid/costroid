package history_test

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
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

const (
	// recordedCommit is the synthetic commit of the recorded check run.
	recordedCommit = "0000000000000000000000000000000000000001"
	secondCommit   = "2b7d9c0e41f35a68b0c2d4e6f8091a2b3c4d5e6f"
	thirdCommit    = "3c8e0d1f52a46b79c1d3e5f7091b2c3d4e5f6a7b"
	pullNumber     = 7
	// plantedDigest and otherDigest stand for digests of rows. The figures
	// beside them are synthetic, so no rows have these digests.
	plantedDigest = "5f1d3c0b8a9e7d6c5b4a39281706f5e4d3c2b1a09f8e7d6c5b4a392817060504"
	otherDigest   = "a0b1c2d3e4f5061728394a5b6c7d8e9f00112233445566778899aabbccddeeff"
)

func adapter(t *testing.T, stub *scmtest.Stub) *scm.GitHub {
	t.Helper()
	host, err := scm.NewGitHub(scm.GitHubOptions{API: stub.Server.URL, Repository: "example/widgets", Tokens: scm.StaticToken(stub.Token), Client: http.DefaultClient})
	if err != nil {
		t.Fatal(err)
	}
	return host
}

func recorded(t *testing.T) []byte {
	t.Helper()
	answer, err := os.ReadFile(filepath.Join("testdata", "check-runs", "check-runs.json"))
	if err != nil {
		t.Fatal(err)
	}
	return answer
}

func figure(currency, basis, cost string) comment.Figure {
	return comment.Figure{Currency: currency, Basis: basis, Attribution: "unattributed", Enforcement: "none", Cost: decimal.MustParse(cost), Rows: 1}
}

// checkText is the check run text this release posts for the figures. The
// figures are synthetic: no run produced them.
func checkText(t *testing.T, figures ...comment.Figure) string {
	t.Helper()
	output, err := comment.Check(comment.Input{State: comment.Reported, Ledger: comment.Ledger{Rows: len(figures), Figures: figures}})
	if err != nil {
		t.Fatal(err)
	}
	return output.Text
}

// withSchema rewrites the object's schema, as another release wrote it.
func withSchema(text, schema string) string {
	return strings.Replace(text, `"schema": "costroid.result/0.9"`, `"schema": "`+schema+`"`, 1)
}

// withDigest writes a rows digest into the object.
func withDigest(text, digest string) string {
	return strings.Replace(text, `"rows_sha256": null`, `"rows_sha256": "`+digest+`"`, 1)
}

// ownReport is this run's report, which wrote no rows.
func ownReport(t *testing.T) history.Report {
	t.Helper()
	result, err := comment.Result(comment.Input{State: comment.NoRows, Reason: comment.EmptyRowsFile})
	if err != nil {
		t.Fatal(err)
	}
	own, err := history.Parse([]byte(result))
	if err != nil {
		t.Fatal(err)
	}
	return own
}

func pullWith(stub *scmtest.Stub, commits ...string) {
	stub.Pulls = append(stub.Pulls, scmtest.Pull{Number: pullNumber, State: "open", HeadSHA: commits[len(commits)-1], Commits: commits})
}

func posted(stub *scmtest.Stub, commit, text string) {
	stub.Checks = append(stub.Checks, scmtest.Check{ID: int64(500 + len(stub.Checks)), Name: comment.CheckName, HeadSHA: commit, Conclusion: "neutral", Text: text, App: "github-actions"})
}

func read(t *testing.T, stub *scmtest.Stub, head string) comment.Lifetime {
	t.Helper()
	return readWith(t, stub, head, ownReport(t)).Lifetime
}

func readWith(t *testing.T, stub *scmtest.Stub, head string, own history.Report) history.Totals {
	t.Helper()
	totals, err := history.Read(context.Background(), adapter(t, stub), pullNumber, head, own)
	if err != nil {
		t.Fatal(err)
	}
	return totals
}

// sentences renders the comment with the lifetime and returns its lifetime
// lines.
func sentences(t *testing.T, lifetime comment.Lifetime) []string {
	t.Helper()
	body, err := comment.CommentWithLifetime(comment.Input{State: comment.NoRows, Amounts: comment.AmountsShown}, &lifetime)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "Across this pull request:") || strings.Contains(line, "left out") || strings.HasPrefix(line, "GitHub lists") {
			lines = append(lines, line)
		}
	}
	return lines
}

type want struct {
	currency, basis, cost string
	reports               int
	undigested            bool
}

func assertFigures(t *testing.T, got []comment.LifetimeFigure, wanted ...want) {
	t.Helper()
	if len(got) != len(wanted) {
		t.Fatalf("%d figures, want %d: %+v", len(got), len(wanted), got)
	}
	for index, figure := range got {
		w := wanted[index]
		if figure.Currency != w.currency || figure.Basis != w.basis || figure.Cost.String() != w.cost || figure.Reports != w.reports || figure.Undigested != w.undigested {
			t.Errorf("figure %d = %s %s %s over %d reports (undigested %t), want %+v", index, figure.Currency, figure.Basis, figure.Cost, figure.Reports, figure.Undigested, w)
		}
	}
}

func TestLifetimeTotalFromCheckRuns(t *testing.T) {
	stub := scmtest.New(t)
	pullWith(stub, recordedCommit, secondCommit, thirdCommit)
	stub.CheckLists[recordedCommit] = recorded(t)
	posted(stub, secondCommit, checkText(t, figure("EUR", "measured", "0.25"), figure("USD", "list_equivalent", "1.5")))
	posted(stub, thirdCommit, checkText(t, figure("EUR", "list_equivalent", "0.4"), figure("USD", "measured", "0.0190116")))
	lifetime := read(t, stub, thirdCommit)
	// USD measured is the recorded run's 0.1309884 and the third commit's
	// 0.0190116, which add up to 0.15 exactly.
	assertFigures(t, lifetime.Figures,
		want{"EUR", "list_equivalent", "0.4", 1, true},
		want{"EUR", "measured", "0.25", 1, true},
		want{"USD", "list_equivalent", "1.5", 1, true},
		want{"USD", "measured", "0.15", 2, true},
	)
	if lifetime.Capped || lifetime.Unread != 0 {
		t.Errorf("capped %t, unread %d", lifetime.Capped, lifetime.Unread)
	}
	lines := sentences(t, lifetime)
	wanted := []string{
		"Across this pull request: EUR 0.40 at list (List-equivalent, not billed), from 1 report.",
		"Across this pull request: EUR 0.25 at list (Measured), from 1 report.",
		"Across this pull request: USD 1.50 at list (List-equivalent, not billed), from 1 report.",
		"Across this pull request: USD 0.15 at list (Measured), from 2 reports, which may include a repeated report.",
	}
	if strings.Join(lines, "\n") != strings.Join(wanted, "\n") {
		t.Errorf("lines\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(wanted, "\n"))
	}
}

func TestLifetimeDropsRepeats(t *testing.T) {
	t.Run("a repeated digest counts once", func(t *testing.T) {
		stub := scmtest.New(t)
		pullWith(stub, secondCommit)
		text := withDigest(checkText(t, figure("USD", "measured", "0.1")), plantedDigest)
		posted(stub, secondCommit, text)
		posted(stub, secondCommit, text)
		lifetime := read(t, stub, secondCommit)
		assertFigures(t, lifetime.Figures, want{"USD", "measured", "0.1", 1, false})
		if lines := sentences(t, lifetime); len(lines) != 1 || lines[0] != "Across this pull request: USD 0.10 at list (Measured), from 1 report." {
			t.Errorf("lines %q", lines)
		}
	})
	t.Run("an object without a digest counts once per check run", func(t *testing.T) {
		stub := scmtest.New(t)
		pullWith(stub, secondCommit)
		text := withSchema(checkText(t, figure("USD", "measured", "0.1")), "costroid.result/0.3")
		posted(stub, secondCommit, text)
		posted(stub, secondCommit, text)
		lifetime := read(t, stub, secondCommit)
		assertFigures(t, lifetime.Figures, want{"USD", "measured", "0.2", 2, true})
		if lines := sentences(t, lifetime); len(lines) != 1 || !strings.HasSuffix(lines[0], "from 2 reports, which may include a repeated report.") {
			t.Errorf("lines %q", lines)
		}
	})
}

// digestedReport is this run's own report: synthetic figures over rows whose
// digest is digest.
func digestedReport(t *testing.T, digest string, figures ...comment.Figure) history.Report {
	t.Helper()
	result, err := comment.Result(comment.Input{State: comment.Reported, Ledger: comment.Ledger{Rows: len(figures), Figures: figures}, RowsSHA256: digest})
	if err != nil {
		t.Fatal(err)
	}
	own, err := history.Parse([]byte(result))
	if err != nil {
		t.Fatal(err)
	}
	return own
}

// TestLifetimeDropsRepeatsByDigest holds the repeat rule to result/v0.6 and
// later: a digest such an object states drops every later report over the
// same rows,
// this run's own included, and an older object's digest is never read, so it
// still counts once per check run and the line says so.
func TestLifetimeDropsRepeatsByDigest(t *testing.T) {
	t.Run("a v0.6 repeat on another commit counts once", func(t *testing.T) {
		stub := scmtest.New(t)
		pullWith(stub, secondCommit, thirdCommit)
		text := withDigest(checkText(t, figure("USD", "measured", "0.1")), plantedDigest)
		posted(stub, secondCommit, text)
		posted(stub, thirdCommit, text)
		totals := readWith(t, stub, thirdCommit, digestedReport(t, otherDigest, figure("USD", "measured", "0.05")))
		assertFigures(t, totals.Lifetime.Figures, want{"USD", "measured", "0.15", 2, false})
		if lines := sentences(t, totals.Lifetime); len(lines) != 1 || lines[0] != "Across this pull request: USD 0.15 at list (Measured), from 2 reports." {
			t.Errorf("lines %q", lines)
		}
		if totals.Earlier.USD.String() != "0.1" || totals.Earlier.MayRepeat || totals.Earlier.OtherCurrency || totals.Earlier.Trust != policy.Unverified {
			t.Errorf("earlier %+v, want USD 0.1, no repeat, unverified", totals.Earlier)
		}
	})
	t.Run("a v0.6 report and a v0.7 report over the same rows count once", func(t *testing.T) {
		stub := scmtest.New(t)
		pullWith(stub, secondCommit, thirdCommit)
		text := withDigest(checkText(t, figure("USD", "measured", "0.1")), plantedDigest)
		posted(stub, secondCommit, withSchema(text, "costroid.result/0.6"))
		posted(stub, thirdCommit, text)
		totals := readWith(t, stub, thirdCommit, digestedReport(t, otherDigest, figure("USD", "measured", "0.05")))
		assertFigures(t, totals.Lifetime.Figures, want{"USD", "measured", "0.15", 2, false})
	})
	t.Run("this run reported again counts once and is not earlier", func(t *testing.T) {
		stub := scmtest.New(t)
		pullWith(stub, secondCommit)
		posted(stub, secondCommit, withDigest(checkText(t, figure("USD", "measured", "0.1")), plantedDigest))
		totals := readWith(t, stub, secondCommit, digestedReport(t, plantedDigest, figure("USD", "measured", "0.1")))
		assertFigures(t, totals.Lifetime.Figures, want{"USD", "measured", "0.1", 1, false})
		if totals.Earlier.USD.Sign() != 0 || totals.Earlier.MayRepeat {
			t.Errorf("earlier %+v counts this run's own rows", totals.Earlier)
		}
	})
	t.Run("an older object's digest is not read", func(t *testing.T) {
		stub := scmtest.New(t)
		pullWith(stub, secondCommit)
		older := withSchema(withDigest(checkText(t, figure("USD", "measured", "0.1")), plantedDigest), "costroid.result/0.5")
		posted(stub, secondCommit, older)
		posted(stub, secondCommit, older)
		totals := readWith(t, stub, secondCommit, digestedReport(t, otherDigest, figure("EUR", "measured", "0.3")))
		assertFigures(t, totals.Lifetime.Figures, want{"EUR", "measured", "0.3", 1, false}, want{"USD", "measured", "0.2", 2, true})
		if lines := sentences(t, totals.Lifetime); len(lines) != 2 || lines[1] != "Across this pull request: USD 0.20 at list (Measured), from 2 reports, which may include a repeated report." {
			t.Errorf("lines %q", lines)
		}
		if totals.Earlier.USD.String() != "0.2" || !totals.Earlier.MayRepeat {
			t.Errorf("earlier %+v, want USD 0.2 that may repeat", totals.Earlier)
		}
	})
	t.Run("a run without a digest cannot tell itself apart", func(t *testing.T) {
		stub := scmtest.New(t)
		pullWith(stub, secondCommit)
		posted(stub, secondCommit, withDigest(checkText(t, figure("USD", "measured", "0.1"), figure("EUR", "billed", "2")), plantedDigest))
		totals := readWith(t, stub, secondCommit, digestedReport(t, "", figure("USD", "measured", "0.1")))
		if totals.Earlier.USD.String() != "0.1" || !totals.Earlier.MayRepeat || !totals.Earlier.OtherCurrency {
			t.Errorf("earlier %+v, want USD 0.1 that may repeat, beside another currency", totals.Earlier)
		}
	})
}

// TestLifetimeLeavesOutARecordedRunsReport posts a report on a recorded run's
// rows beside one on this pull request's own. The recorded figures were spent
// on no commit here, so the total neither counts them nor calls them unread.
func TestLifetimeLeavesOutARecordedRunsReport(t *testing.T) {
	stub := scmtest.New(t)
	pullWith(stub, secondCommit, thirdCommit)
	recordedText := strings.Replace(checkText(t, figure("USD", "measured", "0.0391529")), `"recorded": null`, `"recorded": {"run_id": 42368537950, "date": "2026-11-07"}`, 1)
	if !strings.Contains(recordedText, `"run_id": 42368537950`) {
		t.Fatal("the object states no recorded run")
	}
	posted(stub, secondCommit, recordedText)
	posted(stub, secondCommit, checkText(t, figure("USD", "measured", "0.1")))
	totals := readWith(t, stub, thirdCommit, digestedReport(t, otherDigest, figure("USD", "measured", "0.05")))
	assertFigures(t, totals.Lifetime.Figures, want{"USD", "measured", "0.15", 2, true})
	if totals.Lifetime.Unread != 0 || totals.Earlier.USD.String() != "0.1" {
		t.Errorf("unread %d, earlier %+v: the recorded report was counted", totals.Lifetime.Unread, totals.Earlier)
	}
}

// TestLifetimeNeverAddsTheAgentsOwnFigure reads a result/v0.9 object that
// states an agent's own figure and adds up its USD figure alone, OpenCode's
// own price in USD included.
func TestLifetimeNeverAddsTheAgentsOwnFigure(t *testing.T) {
	text := checkText(t, figure("USD", "measured", "0.1"))
	for _, own := range []string{
		`{"unit": "AIC", "quantity": "1500", "source": "gh-aw"}`,
		`{"unit": "USD", "quantity": "1500", "source": "opencode"}`,
		`{"unit": "nano-AIU", "quantity": "1500", "source": "copilot"}`,
	} {
		stated := strings.Replace(text, `"agent_stated": null`, `"agent_stated": `+own, 1)
		if stated == text {
			t.Fatal("the object states no agent_stated")
		}
		report, err := history.Parse([]byte(strings.TrimSuffix(strings.TrimPrefix(stated, "```json\n"), "\n```")))
		if err != nil {
			t.Fatal(err)
		}
		figures, err := history.Total([]history.Report{report})
		if err != nil {
			t.Fatal(err)
		}
		assertFigures(t, figures, want{"USD", "measured", "0.1", 1, true})
	}
}

func TestLifetimeNeverSumsCurrencies(t *testing.T) {
	var reports []history.Report
	for _, text := range []string{
		checkText(t, figure("USD", "measured", "1.5"), figure("EUR", "measured", "2.25")),
		checkText(t, figure("EUR", "measured", "0.75")),
	} {
		object := strings.TrimSuffix(strings.TrimPrefix(text, "```json\n"), "\n```")
		report, err := history.Parse([]byte(object))
		if err != nil {
			t.Fatal(err)
		}
		reports = append(reports, report)
	}
	figures, err := history.Total(reports)
	if err != nil {
		t.Fatal(err)
	}
	assertFigures(t, figures, want{"EUR", "measured", "3", 2, true}, want{"USD", "measured", "1.5", 1, true})
	lines := strings.Join(sentences(t, comment.Lifetime{Figures: figures}), "\n")
	for _, sum := range []string{"4.5", "3.75", "2.25"} {
		if strings.Contains(lines, sum) {
			t.Errorf("the lines hold %s, a sum across currencies or a figure counted alone:\n%s", sum, lines)
		}
	}
}

// TestAReportOfTwoFiguresCountsOnce: a report states two figures of a currency
// where its rows differ in how they were attributed. Both are added, and the
// report is one.
func TestAReportOfTwoFiguresCountsOnce(t *testing.T) {
	text := checkText(t, figure("USD", "measured", "1.5"), figure("USD", "measured", "0.75"))
	report, err := history.Parse([]byte(strings.TrimSuffix(strings.TrimPrefix(text, "```json\n"), "\n```")))
	if err != nil {
		t.Fatal(err)
	}
	figures, err := history.Total([]history.Report{report})
	if err != nil {
		t.Fatal(err)
	}
	assertFigures(t, figures, want{"USD", "measured", "2.25", 1, true})
}

func TestLifetimeLeavesOutWhatItCannotAddUp(t *testing.T) {
	stub := scmtest.New(t)
	pullWith(stub, secondCommit)
	text := checkText(t, figure("USD", "measured", "0.1"))
	posted(stub, secondCommit, text)
	for _, unread := range []string{
		withSchema(text, "costroid.result/0.2"),
		withSchema(text, "costroid.result/0.15"),
		strings.Replace(text, `"amounts": "shown"`, `"amounts": "withheld"`, 1),
		strings.Replace(text, `"figures_omitted": 0`, `"figures_omitted": 1`, 1),
		strings.Replace(text, `"currency": "USD"`, `"currency": "usd"`, 1),
		strings.Replace(text, `"cost_basis": "measured"`, `"cost_basis": "guessed"`, 1),
		strings.Replace(text, `"list_cost": "0.1"`, `"list_cost": "-0.1"`, 1),
		withDigest(text, "not-a-digest"),
		strings.TrimPrefix(text, "```json\n"),
		"```json\n" + strings.Repeat(" ", 1<<20) + "{}\n```",
	} {
		posted(stub, secondCommit, unread)
	}
	stub.Checks = append(stub.Checks, scmtest.Check{ID: 900, Name: comment.CheckName, HeadSHA: secondCommit, Text: text, App: "someone-else"})
	lifetime := read(t, stub, secondCommit)
	assertFigures(t, lifetime.Figures, want{"USD", "measured", "0.1", 1, true})
	if lifetime.Unread != 10 {
		t.Errorf("%d check runs left out, want 10: another App's check run is not read at all", lifetime.Unread)
	}
	lines := sentences(t, lifetime)
	if want := "10 check runs are left out of these totals: this release cannot read or add up their result objects."; len(lines) != 2 || lines[1] != want {
		t.Errorf("lines %q", lines)
	}
}

func TestLifetimeReadsTheTokensOwnApp(t *testing.T) {
	stub := scmtest.New(t)
	stub.App = "widgets-ci"
	pullWith(stub, secondCommit)
	host := adapter(t, stub)
	if _, err := host.PostCheck(context.Background(), scm.CheckRun{Name: comment.CheckName, HeadSHA: secondCommit, Conclusion: "neutral", Text: checkText(t, figure("USD", "measured", "0.3")), Completed: time.Unix(0, 0)}); err != nil {
		t.Fatal(err)
	}
	posted(stub, secondCommit, checkText(t, figure("USD", "measured", "0.2")))
	stub.Checks = append(stub.Checks, scmtest.Check{ID: 901, Name: comment.CheckName, HeadSHA: secondCommit, Text: checkText(t, figure("USD", "measured", "5")), App: "someone-else"})
	totals, err := history.Read(context.Background(), host, pullNumber, secondCommit, ownReport(t))
	if err != nil {
		t.Fatal(err)
	}
	assertFigures(t, totals.Lifetime.Figures, want{"USD", "measured", "0.5", 2, true})
}

func TestLifetimeSaysWhenGitHubListsNoMoreCommits(t *testing.T) {
	stub := scmtest.New(t)
	commits := make([]string, 260)
	for index := range commits {
		commits[index] = fmt.Sprintf("%040x", index+1)
	}
	pullWith(stub, commits...)
	posted(stub, commits[259], checkText(t, figure("USD", "measured", "0.1")))
	lifetime := read(t, stub, commits[259])
	if !lifetime.Capped {
		t.Error("a list of 250 commits is not marked capped")
	}
	assertFigures(t, lifetime.Figures, want{"USD", "measured", "0.1", 1, true})
	lines := sentences(t, lifetime)
	if len(lines) != 2 || lines[1] != "GitHub lists at most 250 commits of a pull request, so these totals can leave out later commits." {
		t.Errorf("lines %q", lines)
	}
	if reads := len(requestsWith(stub, "/check-runs?")); reads != 251 {
		t.Errorf("%d commits read, want the 250 listed and the head", reads)
	}
}

func TestLifetimeFailsWholeWhenACommitCannotBeRead(t *testing.T) {
	stub := scmtest.New(t)
	pullWith(stub, secondCommit, thirdCommit)
	posted(stub, secondCommit, checkText(t, figure("USD", "measured", "0.1")))
	stub.Fail["GET /commits/"+thirdCommit+"/check-runs"] = http.StatusBadGateway
	if lifetime, err := history.Read(context.Background(), adapter(t, stub), pullNumber, thirdCommit, ownReport(t)); err == nil {
		t.Errorf("a partial history gave %+v", lifetime)
	}
}

func requestsWith(stub *scmtest.Stub, part string) []string {
	var found []string
	for _, line := range stub.Requests {
		if strings.Contains(line, part) {
			found = append(found, line)
		}
	}
	return found
}

// estimatedText is the check run text this release posts for the figures
// beside an infrastructure estimate of USD 1000 and EUR 25.488. Every figure
// is synthetic.
func estimatedText(t *testing.T, head string, figures ...comment.Figure) string {
	t.Helper()
	december := comment.Period{Start: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}
	output, err := comment.Check(comment.Input{State: comment.Reported, HeadSHA: head, Ledger: comment.Ledger{
		Rows: len(figures), Figures: figures,
		Infrastructure: comment.Infrastructure{Figures: []comment.InfrastructureFigure{
			{Currency: "EUR", Basis: "estimate", Source: "infrastructure", Period: december, Cost: decimal.MustParse("25.488"), Rows: 1},
			{Currency: "USD", Basis: "estimate", Source: "infrastructure", Period: december, Cost: decimal.MustParse("1000"), Rows: 1},
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return output.Text
}

// TestOlderResultsStillRead adds up the reports of each version from 0.6 to
// 0.10 that a pull request's check runs carry, and reads the newest check
// run's object whatever its version. An estimate in a result/v0.10 object is
// never added to the pull request's total or to the policy's earlier spend,
// even in USD.
func TestOlderResultsStillRead(t *testing.T) {
	commits := []string{recordedCommit, secondCommit, thirdCommit, "4d9f1e2a63b57c8ad2e4f6081a2c3d4e5f6a7b8c", "5e0a2f3b74c68d9be3f5071a2b3d4e5f6a7b8c9d"}
	estimated := estimatedText(t, commits[4], figure("USD", "measured", "0.1"))
	if !strings.Contains(estimated, `"schema": "costroid.result/0.10"`) || !strings.Contains(estimated, `"list_cost": "1000"`) {
		t.Fatalf("the object states no estimate:\n%s", estimated)
	}
	stub := scmtest.New(t)
	pullWith(stub, commits...)
	for index, version := range []string{"0.6", "0.7", "0.8", "0.9"} {
		posted(stub, commits[index], withSchema(checkText(t, figure("USD", "measured", "0.1")), "costroid.result/"+version))
	}
	posted(stub, commits[4], estimated)
	totals := readWith(t, stub, commits[4], digestedReport(t, otherDigest, figure("USD", "measured", "0.5")))
	assertFigures(t, totals.Lifetime.Figures, want{"USD", "measured", "1", 6, true})
	if totals.Lifetime.Unread != 0 || totals.Earlier.USD.String() != "0.5" || totals.Earlier.OtherCurrency {
		t.Errorf("unread %d, earlier %+v: an estimate was added, or a version was not read", totals.Lifetime.Unread, totals.Earlier)
	}
	newest, err := history.Newest(context.Background(), adapter(t, stub), commits[4])
	if err != nil {
		t.Fatal(err)
	}
	if newest.Object != strings.TrimSuffix(strings.TrimPrefix(estimated, "```json\n"), "\n```") || len(newest.Block.Estimates) != 2 {
		t.Errorf("the newest object reads %d estimates:\n%s", len(newest.Block.Estimates), newest.Object)
	}
}

// versionedRun is the check run text of a run of claude-code on its own rows,
// numbered id, at a synthetic USD cost, beside an infrastructure estimate of
// USD 1000. With p95 its verdict holds a run_p95 result, so this release
// writes it as result/0.11; without, as result/0.10. Every figure is
// synthetic.
func versionedRun(t *testing.T, id int64, cost string, p95 bool) string {
	t.Helper()
	december := comment.Period{Start: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}
	input := comment.Input{
		State: comment.Reported,
		Ledger: comment.Ledger{
			Rows: 1, Agents: []comment.Data{"claude-code"}, Figures: []comment.Figure{figure("USD", "measured", cost)},
			Infrastructure: comment.Infrastructure{Figures: []comment.InfrastructureFigure{
				{Currency: "USD", Basis: "estimate", Source: "infrastructure", Period: december, Cost: decimal.MustParse("1000"), Rows: 1},
			}},
		},
		RowsSHA256: fmt.Sprintf("%064x", id),
	}
	version := "costroid.result/0.10"
	if p95 {
		runs := policy.MinP95Runs
		input.Verdict = &policy.Verdict{Conclusion: policy.Failure, Trust: policy.Unverified, Results: []policy.Result{
			{Rule: policy.RuleRunP95, Outcome: policy.Fail, Reason: policy.ReasonOverBaseline, CostUSD: cost, P95USD: "0.5", LimitFactor: "1.5", BaselineRuns: &runs},
		}}
		version = "costroid.result/0.11"
	}
	result, err := comment.Result(input)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result, `"schema": "`+version+`"`) {
		t.Fatalf("the object is not %s:\n%s", version, result)
	}
	return "```json\n" + result + "\n```"
}

// TestABaselineReadsAMergedHeadsV011Object reads a baseline from 20 merged
// heads whose check runs carry result/0.11 objects, each holding a run_p95
// result, and from the same runs written as result/0.10. Both give the same
// 20 runs, and the same P50 and P95.
func TestABaselineReadsAMergedHeadsV011Object(t *testing.T) {
	costs := func(p95 bool) []policy.RunCost {
		t.Helper()
		stub := scmtest.New(t)
		for run := 1; run <= policy.BaselineWindow; run++ {
			number := pullNumber + run
			pullInto(stub, number, "main", "closed", true, run)
			id := int64(100 + run)
			stub.Checks = append(stub.Checks, scmtest.Check{ID: id, Name: comment.CheckName, HeadSHA: headOf(number), Conclusion: "neutral", Text: versionedRun(t, id, fmt.Sprint(run), p95), App: "github-actions"})
		}
		reports, err := history.Merged(context.Background(), adapter(t, stub), "main", pullNumber, thirdCommit)
		if err != nil {
			t.Fatalf("p95 %t: %v", p95, err)
		}
		own := runReport(t, 0, 999, []comment.Data{"claude-code"}, figure("USD", "measured", "9"))
		runs, err := history.RunCosts(reports, own)
		if err != nil {
			t.Fatal(err)
		}
		slices.SortFunc(runs, func(a, b policy.RunCost) int { return cmp.Compare(a.CheckRun, b.CheckRun) })
		return runs
	}
	older, newer := costs(false), costs(true)
	if len(newer) != policy.BaselineWindow || !reflect.DeepEqual(older, newer) {
		t.Fatalf("result/0.11 heads give %d runs %+v, result/0.10 heads %+v", len(newer), newer, older)
	}
	baseline := policy.BaselineOf(newer, policy.Unverified)
	if baseline == nil || baseline.Runs != policy.BaselineWindow || baseline.MedianUSD.String() != "10" || baseline.P95USD.String() != "19" {
		t.Errorf("the baseline is %+v, want 20 runs, P50 10 and P95 19", baseline)
	}
}

// TestAPullRequestsTotalCountsAV011Report adds a report written as
// result/0.11 to the pull request's total beside a result/0.9 one, and never
// counts it unread.
func TestAPullRequestsTotalCountsAV011Report(t *testing.T) {
	stub := scmtest.New(t)
	pullWith(stub, secondCommit, thirdCommit)
	posted(stub, secondCommit, withDigest(checkText(t, figure("USD", "measured", "0.1")), plantedDigest))
	posted(stub, thirdCommit, versionedRun(t, 7, "0.25", true))
	totals := readWith(t, stub, thirdCommit, ownReport(t))
	assertFigures(t, totals.Lifetime.Figures, want{"USD", "measured", "0.35", 2, false})
	if totals.Lifetime.Unread != 0 || totals.Earlier.USD.String() != "0.35" {
		t.Errorf("unread %d, earlier %+v: the result/0.11 report was not counted", totals.Lifetime.Unread, totals.Earlier)
	}
}

// TestEveryVersionAReleasePostsIsRead holds every reader of check runs to the
// versions this release writes into a check run: the history reader adds each
// up and reads its rows digest, and comment.ParseResult, which costroid
// approve, costroid result, the MCP server and serve's webhook read through,
// never refuses one for its version. A next version the writer posts fails
// here until each reader reads it.
func TestEveryVersionAReleasePostsIsRead(t *testing.T) {
	versions := comment.PostedSchemas()
	if len(versions) == 0 {
		t.Fatal("the writer names no version")
	}
	for _, version := range versions {
		object := withSchema(withDigest(checkText(t, figure("USD", "measured", "0.1")), plantedDigest), version)
		object = strings.TrimSuffix(strings.TrimPrefix(object, "```json\n"), "\n```")
		report, err := history.Parse([]byte(object))
		if err != nil || report.RowsSHA256 != plantedDigest {
			t.Errorf("%s: the history reader gives digest %q: %v", version, report.RowsSHA256, err)
		}
		if _, err := comment.ParseResult("```json\n" + object + "\n```"); err != nil && strings.Contains(err.Error(), "this release reads") {
			t.Errorf("%s: comment.ParseResult refuses the version: %v", version, err)
		}
	}
}
