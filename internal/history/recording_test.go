package history_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/history"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

// recordingText is the check run text a job would post for the object of the
// demo's recorded run: a run of claude-code at a synthetic USD cost, its rows
// digested, written as this release writes a recording's object. No job
// posts one, so no check run carries this text outside a test.
func recordingText(t *testing.T, head, cost string) string {
	t.Helper()
	output, err := comment.Check(comment.Input{
		State:      comment.Reported,
		HeadSHA:    head,
		Ledger:     comment.Ledger{Rows: 1, Agents: []comment.Data{"claude-code"}, Figures: []comment.Figure{figure("USD", "measured", cost)}, Recording: true},
		RowsSHA256: otherDigest,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.Text, `"schema": "costroid.result/0.15"`) || !strings.Contains(output.Text, `"rows_origin": "recording"`) {
		t.Fatalf("the object is no recording's:\n%s", output.Text)
	}
	return output.Text
}

// TestNoReaderOfCheckRunsTakesARecordingsObject puts the object of the demo's
// recorded run on a check run, where no job puts one, and gives it to each
// reader of check runs. The history reader refuses it for its version. A pull
// request's total leaves it out and counts it unread, in the line the comment
// has for an object this release does not add up. A baseline, which is read
// whole or not at all, is not read, and the line that says why counts one
// check run as one and two as two. The newest check on a head, which
// costroid approve, costroid result and the MCP server's pull_result read,
// is refused in the line comment.ParseResult has for a version it does not
// read, and an approval then posts no check.
func TestNoReaderOfCheckRunsTakesARecordingsObject(t *testing.T) {
	recording := recordingText(t, thirdCommit, "0.25")
	object := strings.TrimSuffix(strings.TrimPrefix(recording, "```json\n"), "\n```")
	if report, err := history.Parse([]byte(object)); err == nil || err.Error() != `history: schema "costroid.result/0.15" is not one this release adds up` {
		t.Errorf("the history reader read %+v: %v", report.Block.Figures, err)
	}

	stub := scmtest.New(t)
	pullWith(stub, secondCommit, thirdCommit)
	posted(stub, secondCommit, withDigest(checkText(t, figure("USD", "measured", "0.1")), plantedDigest))
	posted(stub, thirdCommit, recording)
	totals := readWith(t, stub, thirdCommit, ownReport(t))
	assertFigures(t, totals.Lifetime.Figures, want{"USD", "measured", "0.1", 1, false})
	if totals.Lifetime.Unread != 1 || totals.Earlier.USD.String() != "0.1" {
		t.Errorf("unread %d, earlier %+v: the recording's figures were added", totals.Lifetime.Unread, totals.Earlier)
	}
	const unread = "1 check run is left out of these totals: this release cannot read or add up its result object."
	if lines := sentences(t, totals.Lifetime); !slices.Contains(lines, unread) {
		t.Errorf("the comment's lines are %q, want %q among them", lines, unread)
	}

	const refusal = `comment: the result object's schema is "costroid.result/0.15", and this release reads `
	host := adapter(t, stub)
	newest := stub.Checks[len(stub.Checks)-1].ID
	if read, err := history.Newest(context.Background(), host, thirdCommit); err == nil || !strings.HasPrefix(err.Error(), fmt.Sprintf("history: check run %d: %s", newest, refusal)) || len(read.Block.Figures) != 0 {
		t.Errorf("the newest check read as %+v: %v", read.Block.Figures, err)
	}
	before := len(stub.Checks)
	approval := &comment.Approval{Approver: "reviewer", HeadSHA: thirdCommit, At: time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)}
	if done, err := history.Reconclude(context.Background(), host, thirdCommit, approval, time.Now); err == nil || !strings.Contains(err.Error(), refusal) || done.CheckRun != 0 || len(stub.Checks) != before {
		t.Errorf("an approval posted check run %d, %d checks after %d: %v", done.CheckRun, len(stub.Checks), before, err)
	}

	merged := scmtest.New(t)
	for number := 1; number <= 3; number++ {
		pullInto(merged, number, "main", "closed", true, number)
		ranOn(t, merged, headOf(number), int64(number), "1")
	}
	for _, want := range []string{
		fmt.Sprintf("history: 1 costroid check run on %s holds no result object this release reads", headOf(2)),
		fmt.Sprintf("history: 2 costroid check runs on %s hold no result object this release reads", headOf(2)),
	} {
		posted(merged, headOf(2), recordingText(t, headOf(2), "0.25"))
		if reports, err := history.Merged(context.Background(), adapter(t, merged), "main", pullNumber, thirdCommit); err == nil || err.Error() != want {
			t.Errorf("a baseline read %d reports beside a recording's object: %v, want %s", len(reports), err, want)
		}
	}
}

// TestNoTotalTakesARecordingsObjectOfAVersionItAddsUp puts on a check run the
// object of a recorded run whose rows state prompt-cache figures, as a preview
// of the demo's rows writes it: result/0.17, a version this release adds up,
// with rows_origin recording. The history reader refuses it for its origin,
// and a pull request's total leaves it out and counts it unread.
func TestNoTotalTakesARecordingsObjectOfAVersionItAddsUp(t *testing.T) {
	hit := decimal.MustParse("0.8283")
	output, err := comment.Check(comment.Input{
		State:   comment.Reported,
		HeadSHA: thirdCommit,
		Ledger: comment.Ledger{
			Rows: 1, Agents: []comment.Data{"claude-code"}, Figures: []comment.Figure{figure("USD", "measured", "0.25")}, Recording: true,
			Cache: []comment.CacheFigure{{
				Agent: "claude-code", Model: "claude-opus-5-5", Currency: "USD", Basis: "measured", State: comment.CacheUnpriced,
				Catalogs: []comment.Data{"0.4.6"}, HitRate: &hit, UnpricedRows: 1,
				Tokens:     map[focus.TokenClass]decimal.Decimal{focus.CacheRead: decimal.MustParse("28767"), focus.InputUncached: decimal.MustParse("5963")},
				PromptCost: decimal.MustParse("0.0355644"),
			}},
		},
		RowsSHA256: otherDigest,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.Text, `"schema": "costroid.result/0.17"`) || !strings.Contains(output.Text, `"rows_origin": "recording"`) {
		t.Fatalf("the object is no recording's of result/0.17:\n%s", output.Text)
	}
	object := strings.TrimSuffix(strings.TrimPrefix(output.Text, "```json\n"), "\n```")
	if report, err := history.Parse([]byte(object)); err == nil || err.Error() != `history: the result object states rows_origin "recording", so its figures are no run's of this pull request` {
		t.Errorf("the history reader read %+v: %v", report.Block.Figures, err)
	}
	stub := scmtest.New(t)
	pullWith(stub, secondCommit, thirdCommit)
	posted(stub, secondCommit, withDigest(checkText(t, figure("USD", "measured", "0.1")), plantedDigest))
	posted(stub, thirdCommit, output.Text)
	totals := readWith(t, stub, thirdCommit, ownReport(t))
	assertFigures(t, totals.Lifetime.Figures, want{"USD", "measured", "0.1", 1, false})
	if totals.Lifetime.Unread != 1 || totals.Earlier.USD.String() != "0.1" {
		t.Errorf("unread %d, earlier %+v: the recording's figures were added", totals.Lifetime.Unread, totals.Earlier)
	}
}
