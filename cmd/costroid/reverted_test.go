package main

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/reason"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

// widgetsAt is the commit that stands for a pull request's number: its head,
// or, with a letter, the commit it merged as.
func widgetsAt(number int, letter string) string {
	name := strconv.Itoa(number) + letter
	return name + strings.Repeat("0", 40-len(name))
}

// revertingEvent is the event of open pull request 7 with a title and a body.
func revertingEvent(t *testing.T, title, body string) string {
	t.Helper()
	event, err := json.Marshal(map[string]any{"pull_request": map[string]any{
		"number": 7, "title": title, "body": body,
		"head": map[string]string{"sha": headCommit}, "base": map[string]string{"sha": baseCommit},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return string(event)
}

// mergedWidgets adds merged pull request number, which changed pay.go as pull
// request 7 does.
func mergedWidgets(stub *scmtest.Stub, number int, title, body string) {
	stub.Pulls = append(stub.Pulls, scmtest.Pull{
		Number: number, State: "closed", Title: title, Body: body, HeadSHA: widgetsAt(number, ""), MergeCommitSHA: widgetsAt(number, "a"),
		MergedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), Commits: []string{widgetsAt(number, "")}, Files: []scmtest.File{{Name: "pay.go"}},
	})
}

// ranOn is a run's report on the pull request's head: what the run cost, and
// the pull request's total as the report states it, each in USD at list. An
// empty cost is a run that wrote no rows, and an empty total one not stated.
// "3.1 from 2" is a total of two reports. With no digest, the report does not
// say which rows it is of.
func ranOn(t *testing.T, number int, id int64, digest, cost, total string) scmtest.Check {
	t.Helper()
	input := comment.Input{State: comment.NoRows, RunReason: reason.NoUsage, Amounts: comment.AmountsShown}
	if cost != "" {
		figure := comment.Figure{Currency: "USD", Basis: "list_equivalent", Attribution: "unattributed", Enforcement: "agent-flag", Cost: decimal.MustParse(cost), Rows: 1}
		input = comment.Input{State: comment.Reported, Amounts: comment.AmountsShown, RowsSHA256: strings.Repeat(digest, 64), Ledger: comment.Ledger{Rows: 1, Figures: []comment.Figure{figure}}}
	}
	if total != "" {
		amount, from, several := strings.Cut(total, " from ")
		reports := 1
		if several {
			reports, _ = strconv.Atoi(from)
		}
		input.Lifetime = &comment.Lifetime{Figures: []comment.LifetimeFigure{{Currency: "USD", Basis: "list_equivalent", Cost: decimal.MustParse(amount), Reports: reports, Undigested: digest == ""}}}
	}
	output, err := comment.Check(input)
	if err != nil {
		t.Fatal(err)
	}
	return scmtest.Check{ID: id, Name: comment.CheckName, HeadSHA: widgetsAt(number, ""), Conclusion: "neutral", Text: output.Text, App: "github-actions"}
}

// reportedLine is the line about reverted pull requests in the comment of
// pull request 7, empty for none. The check's summary holds the same one.
func reportedLine(t *testing.T, stub *scmtest.Stub) (line, stderr string) {
	t.Helper()
	code, _, stderr := execute(t, "report", "--rows", realRows)
	if code != 0 || len(stub.Comments) != 1 {
		t.Fatalf("exit %d, %d comments: %s", code, len(stub.Comments), stderr)
	}
	of := func(text string) string {
		for said := range strings.Lines(text) {
			if strings.HasPrefix(said, "Reverts ") {
				return strings.TrimSuffix(said, "\n")
			}
		}
		return ""
	}
	line = of(stub.Comments[0].Body)
	posted := stub.Checks[slices.IndexFunc(stub.Checks, func(check scmtest.Check) bool { return check.HeadSHA == headCommit })]
	if summary := of(posted.Summary); summary != line {
		t.Errorf("the check says %q and the comment %q", summary, line)
	}
	if strings.Contains(posted.Text, "1482") {
		t.Errorf("the result object names the reverted pull request: %s", posted.Text)
	}
	return line, stderr
}

// TestAReportSaysWhatTheRevertedPullRequestCost holds the line to what was
// worked out by hand from the check runs of the reverted pull requests, and to
// none where they say nothing.
func TestAReportSaysWhatTheRevertedPullRequestCost(t *testing.T) {
	const reverts1482 = "Reverts example/widgets#1482"
	one := func(checks ...func(*testing.T) scmtest.Check) func(*testing.T, *scmtest.Stub) {
		return func(t *testing.T, stub *scmtest.Stub) {
			mergedWidgets(stub, 1482, "Faster payments", "")
			for _, check := range checks {
				stub.Checks = append(stub.Checks, check(t))
			}
		}
	}
	ran := func(id int64, digest, cost, total string) func(*testing.T) scmtest.Check {
		return func(t *testing.T) scmtest.Check { return ranOn(t, 1482, id, digest, cost, total) }
	}
	changed := func(check func(*testing.T) scmtest.Check, change func(*scmtest.Check)) func(*testing.T) scmtest.Check {
		return func(t *testing.T) scmtest.Check {
			posted := check(t)
			change(&posted)
			return posted
		}
	}
	later := func(check *scmtest.Check) {
		at := strings.Index(check.Text, "costroid.result/")
		check.Text = check.Text[:at] + "costroid.result/9.0" + check.Text[at+strings.IndexByte(check.Text[at:], '"'):]
	}
	said := func(was, is string) func(*scmtest.Check) {
		return func(check *scmtest.Check) {
			if strings.Count(check.Text, was) != 1 {
				t.Errorf("the object does not hold one %s: %s", was, check.Text)
			}
			check.Text = strings.Replace(check.Text, was, is, 1)
		}
	}
	for name, c := range map[string]struct {
		title, body string
		setUp       func(*testing.T, *scmtest.Stub)
		want        string
		warns       bool
	}{
		"one revert": {body: reverts1482, setUp: one(ran(1, "a", "3.1", "3.1")),
			want: "Reverts #1482, whose recorded agent runs cost USD 3.10 at list prices."},
		"the total over every commit, not the last run alone": {body: reverts1482, setUp: one(ran(1, "a", "1.1", "3.100025")),
			want: "Reverts #1482, whose recorded agent runs cost USD 3.100025 at list prices."},
		"the newest of two reports": {body: reverts1482, setUp: one(ran(1, "a", "1", "1"), ran(2, "b", "2.1", "3.1 from 2")),
			want: "Reverts #1482, whose recorded agent runs cost USD 3.10 at list prices."},
		"a report posted again on the same rows": {body: reverts1482, setUp: one(ran(1, "a", "3.1", "3.1"), ran(2, "a", "3.1", "3.1")),
			want: "Reverts #1482, whose recorded agent runs cost USD 3.10 at list prices."},
		"a commit that git names": {title: `Revert "Faster payments"`, setUp: func(t *testing.T, stub *scmtest.Stub) {
			one(ran(1, "a", "3.1", "3.1"))(t, stub)
			stub.Pulls[0].Messages = map[string]string{headCommit: "Revert\n\nThis reverts commit " + widgetsAt(1482, "a") + ".\n"}
		}, want: "Reverts #1482, whose recorded agent runs cost USD 3.10 at list prices."},
		"two": {body: reverts1482 + "\nReverts #1479", setUp: func(t *testing.T, stub *scmtest.Stub) {
			one(ran(1, "a", "3.1", "3.1"))(t, stub)
			mergedWidgets(stub, 1479, "Retry", "")
			stub.Checks = append(stub.Checks, ranOn(t, 1479, 2, "b", "0.42", "0.42"))
		}, want: "Reverts #1482 (USD 3.10) and #1479 (USD 0.42), the cost of their recorded agent runs at list prices."},
		"two, one of them with no check run": {body: reverts1482 + "\nReverts #1479", setUp: func(t *testing.T, stub *scmtest.Stub) {
			one(ran(1, "a", "3.1", "3.1"))(t, stub)
			mergedWidgets(stub, 1479, "Retry", "")
		}, want: "Reverts #1482, whose recorded agent runs cost USD 3.10 at list prices."},
		// 3.1 + 0.42 + 1 + 0.5 = 5.02.
		"four": {body: reverts1482 + "\nReverts #1479\nReverts #1470\nReverts #1466", setUp: func(t *testing.T, stub *scmtest.Stub) {
			one(ran(1, "a", "3.1", "3.1"))(t, stub)
			for number, cost := range map[int]string{1479: "0.42", 1470: "1", 1466: "0.5"} {
				mergedWidgets(stub, number, "Work", "")
				stub.Checks = append(stub.Checks, ranOn(t, number, int64(number), "b", cost, cost))
			}
		}, want: "Reverts 4 pull requests whose recorded agent runs cost USD 5.02 together at list prices."},
		"a revert of a revert, by GitHub's button": {title: `Reapply "Faster payments"`, body: "Reverts example/widgets#1490", setUp: func(t *testing.T, stub *scmtest.Stub) {
			mergedWidgets(stub, 1490, `Revert "Faster payments"`, reverts1482)
			stub.Checks = append(stub.Checks, ranOn(t, 1490, 1, "a", "0.2", "0.2"))
		}},
		"a revert of a revert, by git": {body: "Reverts #1490", setUp: func(t *testing.T, stub *scmtest.Stub) {
			mergedWidgets(stub, 1490, `Revert "Faster payments"`, "")
			stub.Pulls[len(stub.Pulls)-1].Messages = map[string]string{widgetsAt(1490, ""): "Revert\n\nThis reverts commit " + widgetsAt(1482, "a") + "."}
			stub.Checks = append(stub.Checks, ranOn(t, 1490, 1, "a", "0.2", "0.2"))
		}},
		"no check run": {body: reverts1482, setUp: one()},
		"a check of another App by the same name": {body: reverts1482, setUp: one(changed(ran(1, "a", "3.1", "3.1"), func(check *scmtest.Check) { check.App = "another-app" }))},
		"a record of a later version":             {body: reverts1482, setUp: one(changed(ran(1, "a", "3.1", "3.1"), later))},
		"a record of a later version beside one that is read": {body: reverts1482, setUp: one(ran(1, "a", "3.1", "3.1"), changed(ran(2, "b", "1", "4.1"), later)),
			want: "Reverts #1482, whose recorded agent runs cost at least USD 3.10 at list prices."},
		"a run without a price alone": {body: reverts1482, setUp: one(ran(1, "", "", ""))},
		"a run without a price beside one with a price": {body: reverts1482, setUp: one(ran(1, "a", "3.1", "3.1"), ran(2, "", "", "3.1")),
			want: "Reverts #1482, whose recorded agent runs cost at least USD 3.10 at list prices."},
		"two reports that each miss the other": {body: reverts1482, setUp: one(ran(1, "a", "3.1", "3.1"), ran(2, "b", "2", "2")),
			want: "Reverts #1482, whose recorded agent runs cost at least USD 2.00 at list prices."},
		"a report that states no total": {body: reverts1482, setUp: one(ran(1, "a", "3.1", "")),
			want: "Reverts #1482, whose recorded agent runs cost at least USD 3.10 at list prices."},
		"a later report that states no total": {body: reverts1482, setUp: one(ran(1, "a", "3.1", "3.1"), ran(2, "b", "1", "")),
			want: "Reverts #1482, whose recorded agent runs cost at least USD 3.10 at list prices."},
		"a later report beside a total of an earlier commit": {body: reverts1482, setUp: one(ran(1, "a", "1.1", "3.1 from 2"), ran(2, "b", "1", "")),
			want: "Reverts #1482, whose recorded agent runs cost at least USD 3.10 at list prices."},
		"a total that leaves an unread report out": {body: reverts1482, setUp: one(changed(ran(1, "a", "3.1", "3.1"), said(`"unread": 0`, `"unread": 1`))),
			want: "Reverts #1482, whose recorded agent runs cost at least USD 3.10 at list prices."},
		"a total over more commits than GitHub lists": {body: reverts1482, setUp: one(changed(ran(1, "a", "3.1", "3.1"), said(`"capped": false`, `"capped": true`))),
			want: "Reverts #1482, whose recorded agent runs cost at least USD 3.10 at list prices."},
		"a total that can hold a run twice": {body: reverts1482, setUp: one(ran(1, "", "1", "1"), ran(2, "", "1", "2 from 2"))},
		// 2.6 metered and 0.5 at list are 3.1.
		"a total over two bases": {body: reverts1482, setUp: one(func(t *testing.T) scmtest.Check {
			figure := func(currency, basis, cost string) comment.LifetimeFigure {
				return comment.LifetimeFigure{Currency: currency, Basis: basis, Cost: decimal.MustParse(cost), Reports: 1}
			}
			output, err := comment.Check(comment.Input{State: comment.Reported, Reason: comment.NoAgent, Amounts: comment.AmountsShown, Lifetime: &comment.Lifetime{Figures: []comment.LifetimeFigure{
				figure("EUR", "list_equivalent", "2"), figure("USD", "list_equivalent", "0.5"), figure("USD", "measured", "2.6"),
			}}})
			if err != nil {
				t.Fatal(err)
			}
			return scmtest.Check{ID: 1, Name: comment.CheckName, HeadSHA: widgetsAt(1482, ""), Text: output.Text, App: "github-actions"}
		}), want: "Reverts #1482, whose recorded agent runs cost EUR 2.00 and USD 3.10 at list prices."},
		"a run that cost nothing": {body: reverts1482, setUp: one(ran(1, "a", "0", "0"))},
		"check runs nobody may read": {body: reverts1482, setUp: func(t *testing.T, stub *scmtest.Stub) {
			one(ran(1, "a", "3.1", "3.1"))(t, stub)
			stub.Fail["GET /commits/"+widgetsAt(1482, "")+"/check-runs"] = http.StatusForbidden
		}, warns: true},
		"one of two that nobody may read": {body: reverts1482 + "\nReverts #1479", setUp: func(t *testing.T, stub *scmtest.Stub) {
			one(ran(1, "a", "3.1", "3.1"))(t, stub)
			mergedWidgets(stub, 1479, "Retry", "")
			stub.Fail["GET /commits/"+widgetsAt(1479, "")+"/check-runs"] = http.StatusForbidden
		}, want: "Reverts #1482, whose recorded agent runs cost USD 3.10 at list prices.", warns: true},
		"a pull request nobody may read": {body: reverts1482, setUp: func(t *testing.T, stub *scmtest.Stub) {
			one(ran(1, "a", "3.1", "3.1"))(t, stub)
			stub.Fail["GET /pulls/1482"] = http.StatusForbidden
		}, warns: true},
		"a title that says so and nothing that does": {title: "Revert the faster payments", setUp: one(ran(1, "a", "3.1", "3.1"))},
		"a public repository that shows no cost": {body: reverts1482, setUp: func(t *testing.T, stub *scmtest.Stub) {
			one(ran(1, "a", "3.1", "3.1"))(t, stub)
			stub.Files[configFile] = "comment:\n  show_cost: false\n"
			stub.SetPrivate(false)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			stub := reportEnvironment(t, revertingEvent(t, c.title, c.body))
			stub.Pulls = []scmtest.Pull{{Number: 7, State: "open", HeadSHA: headCommit, Commits: []string{headCommit}, Files: []scmtest.File{{Name: "pay.go"}}}}
			c.setUp(t, stub)
			line, stderr := reportedLine(t, stub)
			if line != c.want {
				t.Errorf("the report says %q, want %q", line, c.want)
			}
			if warned := strings.Contains(stderr, "what the reverted pull request cost is left out, or in part"); warned != c.warns {
				t.Errorf("warned %v, want %v: %s", warned, c.warns, stderr)
			}
		})
	}
}

// TestTheLineSaysWhatTheRevertedPullRequestsReportSaid posts two reports on a
// pull request, merges it and reverts it: the line repeats the total that the
// pull request's own comment ended on, digit for digit.
func TestTheLineSaysWhatTheRevertedPullRequestsReportSaid(t *testing.T) {
	stub := reportEnvironment(t, pullRequestEvent())
	pullWithAnEarlierRun(t, stub)
	stub.Checks[0].Text = ranOn(t, 7, 77, "c", "0.002", "0.002").Text
	if code, _, stderr := execute(t, "report", "--rows", realRows); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	const total = "USD 0.003619725 at list"
	if !strings.Contains(stub.Comments[0].Body, "Across this pull request: "+total) {
		t.Fatalf("no total in\n%s", stub.Comments[0].Body)
	}
	stub.Pulls[0].State, stub.Pulls[0].MergedAt, stub.Pulls[0].MergeCommitSHA = "closed", time.Now().Add(-time.Hour), mergeSHA
	stub.Comments = nil
	reverting := strings.Repeat("7", 40)
	event := strings.NewReplacer(headCommit, reverting, `"number":7`, `"number":8`).Replace(revertingEvent(t, "", "Reverts #7"))
	stub.Pulls = append(stub.Pulls, scmtest.Pull{Number: 8, State: "open", HeadSHA: reverting, Commits: []string{reverting}})
	if err := os.WriteFile(os.Getenv("GITHUB_EVENT_PATH"), []byte(event), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := execute(t, "report", "--rows", realRows); code != 0 || len(stub.Comments) != 1 {
		t.Fatalf("exit %d, %d comments: %s", code, len(stub.Comments), stderr)
	}
	if want := "\nReverts #7, whose recorded agent runs cost " + total + " prices.\n"; !strings.Contains(stub.Comments[0].Body, want) {
		t.Errorf("no %q in\n%s", want, stub.Comments[0].Body)
	}
}

// TestAReportAsksForARevertAlone counts what a report asks the host beside
// what one of the same pull request asks that reverts nothing.
func TestAReportAsksForARevertAlone(t *testing.T) {
	asked := func(t *testing.T, title, body, settings string) []string {
		stub := reportEnvironment(t, revertingEvent(t, title, body))
		stub.Files[configFile] = settings
		stub.SetPrivate(false)
		stub.Pulls = []scmtest.Pull{{
			Number: 7, State: "open", HeadSHA: headCommit, Commits: []string{headCommit}, Files: []scmtest.File{{Name: "pay.go"}},
			Messages: map[string]string{headCommit: "This reverts commit " + widgetsAt(1482, "a") + "."},
		}}
		for _, number := range []int{1482, 1479} {
			mergedWidgets(stub, number, "Work", "")
			stub.Checks = append(stub.Checks, ranOn(t, number, int64(number), "a", "1", "1"))
		}
		if code, _, stderr := execute(t, "report", "--rows", realRows); code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		return stub.Requests
	}
	const withheld = "comment:\n  show_cost: false\n"
	for name, c := range map[string]struct {
		title, body, settings string
		more                  int
	}{
		"a pull request that reverts nothing": {"Faster payments", "Closes #12", "", 0},
		"a repository that shows no cost":     {`Revert "Work"`, "Reverts #1482", withheld, 0},
		// The pull request, both lists of files and its check runs.
		"GitHub's button": {`Revert "Work"`, "Reverts #1482", "", 4},
		// The commits' messages, and the commit's pull request in place of the
		// pull request.
		"git's words in a commit": {`Revert "Work"`, "", "", 5},
		"two of them":             {"", "Reverts #1482\nReverts #1479", "", 7},
	} {
		t.Run(name, func(t *testing.T) {
			plain, got := asked(t, "", "", c.settings), asked(t, c.title, c.body, c.settings)
			if len(got) != len(plain)+c.more {
				t.Errorf("%d requests beside %d, want %d more:\n%s", len(got), len(plain), c.more, strings.Join(got, "\n"))
			}
		})
	}
}
