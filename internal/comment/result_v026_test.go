package comment

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/policy"
)

// resultV026SchemaPath is result/v0.26 of Costroid/costroid-schemas, copied.
var resultV026SchemaPath = filepath.Join("testdata", "result-v0.26.schema.json")

// resultV026SchemaSHA256 is the SHA-256 of result/v0.26/result.schema.json in
// Costroid/costroid-schemas:
//
//	git show main:result/v0.26/result.schema.json | sha256sum
const resultV026SchemaSHA256 = "4dcaf716b1a386ec27ae6b4fa98eff021f28d5dfd9a96f722c1fc90fb24459bc"

// TestResultV026SchemaCopyMatchesItsDigest holds the copied result/v0.26
// schema to the published file byte for byte, and the keys of the object to the
// ones it states.
func TestResultV026SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV026SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV026SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.26 is %s", got, resultV026SchemaSHA256)
	}
	var document struct {
		ID         string                     `json:"$id"`
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(document.ID, "/result/v0.26/result.schema.json") || !strings.Contains(string(document.Properties["schema"]), `"`+schemaV026+`"`) {
		t.Errorf("the copied schema is %s, naming %s; Block emits %q", document.ID, document.Properties["schema"], schemaV026)
	}
	if fromSchema, fromBlock := slices.Sorted(maps.Keys(document.Properties)), keysBeforeV027(); !slices.Equal(fromSchema, fromBlock) {
		t.Errorf("Block's keys %v, the schema's %v", fromBlock, fromSchema)
	}
}

// earlierCommit is a commit of the pull request before the report's own.
const earlierCommit = "4444444444444444444444444444444444444444"

// bothLimits sets a limit on the run and one on what the change adds.
const bothLimits = "policy:\n  run_budget_usd: \"5\"\n  infrastructure_increase:\n    amount: \"40\"\n    currency: USD\n"

// overBefore is the last estimate of the pull request, which broke the limit of
// USD 40 on an earlier commit.
func overBefore(t *testing.T) *LastEstimate {
	t.Helper()
	return &LastEstimate{Commit: earlierCommit, Earlier: saidBefore(t, increaseInput(t, hcpEstimateLines(t, "USD"), "40", afterPeriod))}
}

// lastEstimateStates are the reports on a commit that has no estimate, after one
// that broke a limit: of a run that a push started, and of one that a comment
// started.
func lastEstimateStates(t *testing.T) map[string]Input {
	t.Helper()
	last := overBefore(t)
	run := withVerdict(t, goldenVerdict(t, bothLimits, policy.Unverified, afterPeriod))
	other := run
	note := focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonOtherCommit)
	other.EstimateNote = &note
	first := run
	states := map[string]Input{
		"no-estimate-on-this-commit":              first.WithLastEstimate(nil, false),
		"last-estimate-on-an-earlier-commit":      run.WithLastEstimate(last, false),
		"fails-on-an-earlier-commit":              run.WithLastEstimate(last, true),
		"fails-on-an-earlier-commit-plan-refused": other.WithLastEstimate(last, true),
	}
	approved := states["fails-on-an-earlier-commit"]
	approved.Approval = &Approval{Approver: "octocat", HeadSHA: sampleHead, At: time.Date(2026, 11, 12, 9, 30, 0, 0, time.UTC)}
	states["fails-on-an-earlier-commit-approved"] = approved
	for _, name := range []string{"last-estimate-on-an-earlier-commit", "fails-on-an-earlier-commit"} {
		states[name+"-withheld"] = withheld(states[name])
	}
	return states
}

// addedIn026 reports whether the report holds what only a result/v0.26 object
// does: the failure of an earlier commit, or a plan that nothing shows to be of
// this one.
func addedIn026(input Input) bool {
	return input.earlier.FailedCommit != "" || input.EstimateNote != nil && input.EstimateNote.Reason == focusfile.ReasonOtherCommit
}

// TestAnEarlierCommitIsWrittenAsV026 holds each object to the copied schema,
// reads it and writes it again byte for byte. An object that says it is older is
// refused, and so is a 0.26 object that holds nothing new in it.
func TestAnEarlierCommitIsWrittenAsV026(t *testing.T) {
	schema := compileSchemaFile(t, resultV026SchemaPath)
	states, written := lastEstimateStates(t), 0
	for name, input := range states {
		if !addedIn026(input) {
			continue
		}
		written++
		for copied, object := range copies(t, input) {
			var block Block
			if err := json.Unmarshal([]byte(object), &block); err != nil {
				t.Fatal(err)
			}
			if err := resultSchemaErrors(schema, object); err != nil || block.Schema != schemaV026 {
				t.Errorf("%s, %s: written as %s, which breaks result/v0.26: %v\n%s", name, copied, block.Schema, err, object)
			}
		}
		object, err := Result(input)
		if err != nil {
			t.Fatal(err)
		}
		block, err := ParseResult(fenced(object))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if again, err := block.encode(); err != nil || again != object {
			t.Errorf("%s: written again as\n%s\nwant\n%s (%v)", name, again, object, err)
		}
		older := strings.Replace(object, `"`+schemaV026+`"`, `"`+schemaV025+`"`, 1)
		if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "which only costroid.result/0.26 defines") {
			t.Errorf("%s, stated as 0.25: %v", name, err)
		}
	}
	if written != 4 {
		t.Errorf("%d states are written as 0.26, want 4", written)
	}
	object, err := Result(states["last-estimate-on-an-earlier-commit"])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseResult(fenced(strings.Replace(object, `"`+schemaV020+`"`, `"`+schemaV026+`"`, 1))); err == nil || !strings.Contains(err.Error(), "holds nothing only costroid.result/0.26 defines") {
		t.Errorf("an object that keeps nothing, stated as 0.26: %v", err)
	}
}

// TestAFailureOfAnEarlierCommitIsReadAgain reads the object as the next run on
// the commit does, which finds the earlier commit itself, and as an approval
// does, which titles the check as a report would.
func TestAFailureOfAnEarlierCommitIsReadAgain(t *testing.T) {
	states := lastEstimateStates(t)
	if again := saidBefore(t, states["fails-on-an-earlier-commit"]); again.Failed != 0 || again.Estimated != 0 {
		t.Errorf("the next run reads %+v", again)
	}
	object, err := Result(states["fails-on-an-earlier-commit"])
	if err != nil {
		t.Fatal(err)
	}
	block, err := ParseResult(fenced(object))
	if err != nil {
		t.Fatal(err)
	}
	approval := states["fails-on-an-earlier-commit-approved"].Approval
	posted, err := Reconclude(block, approval, AmountsShown, earlierCheck)
	if err != nil {
		t.Fatal(err)
	}
	if want := VerdictSentence(states["fails-on-an-earlier-commit-approved"]); posted.Title != want || block.ApprovedConclusion(approval) != policy.Neutral {
		t.Errorf("approve titles the check %q and concludes %s, and a report titles it %q", posted.Title, block.ApprovedConclusion(approval), want)
	}
}

// TestWhatDoesNotOutlastAPush takes each report that leaves the earlier commit's
// failure where it is.
func TestWhatDoesNotOutlastAPush(t *testing.T) {
	run := withVerdict(t, goldenVerdict(t, bothLimits, policy.Unverified, afterPeriod))
	last := func(change func(*LastEstimate)) *LastEstimate {
		estimate := *overBefore(t)
		change(&estimate)
		return &estimate
	}
	as := func(change func(*LastEstimate)) Input { return run.WithLastEstimate(last(change), true) }
	same := func(*LastEstimate) {}
	if got := as(same).Conclusion(); got != policy.Failure {
		t.Fatalf("a limit that failed before concludes %s", got)
	}
	estimated := increaseInput(t, hcpEstimateLines(t, "USD"), "200", afterPeriod)
	for name, input := range map[string]Input{
		"a run that a push started":            run.WithLastEstimate(last(same), false),
		"a commit that a push's report judged": as(func(l *LastEstimate) { l.Judged = true }),
		"a fork's own rows":                    as(func(l *LastEstimate) { l.Held = true }),
		"an estimate within its limits":        as(func(l *LastEstimate) { l.Limits = nil }),
		"a commit out of form":                 as(func(l *LastEstimate) { l.Commit = "main" }),
		"the warn-only period":                 withVerdict(t, goldenVerdict(t, bothLimits, policy.Unverified, insidePeriod)).WithLastEstimate(last(same), true),
		"a limit that is set no more":          withVerdict(t, goldenVerdict(t, underBudget, policy.Unverified, afterPeriod)).WithLastEstimate(last(same), true),
		"an estimate of the commit's own":      estimated.WithLastEstimate(last(same), true),
	} {
		if got := input.Conclusion(); got != policy.Neutral || input.earlier.FailedCommit != "" {
			t.Errorf("%s: the check concludes %s and names commit %q", name, got, input.earlier.FailedCommit)
		}
	}
}
