package comment

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/policy"
)

// noAgentInput is the report of a workflow that runs no agent: the rows hold
// the estimate's lines alone, and config is the repository's costroid.yml.
func noAgentInput(t *testing.T, lines, config string, at time.Time) Input {
	t.Helper()
	input := noFigures(NoRows, NoAgent)
	ledger, err := ReadRows(strings.NewReader(lines))
	if err != nil {
		t.Fatal(err)
	}
	usage, err := policy.ReadUsage(strings.NewReader(lines))
	if err != nil {
		t.Fatal(err)
	}
	input.Ledger = ledger
	input.Verdict = verdictOver(t, usage, config, policy.Unverified, at)
	return input
}

// noAgentStates are reports of a workflow that only prices a Terraform plan:
// under no rule, with every rule on an agent's run set beside it, over and
// within what a pull request may add, and with no estimate at all.
func noAgentStates(t *testing.T) map[string]Input {
	t.Helper()
	const (
		none     = "version: 1\n"
		over     = "policy:\n  infrastructure_increase:\n    amount: \"40\"\n    currency: USD\n"
		within   = "policy:\n  infrastructure_increase:\n    amount: \"200\"\n    currency: USD\n"
		runRules = "policy:\n  run_budget_usd: \"5\"\n"
	)
	lines := hcpEstimateLines(t, "USD")
	plain := noAgentInput(t, lines, none, insidePeriod)
	missing := noAgentInput(t, "", none, insidePeriod)
	unavailable := missing
	note := focusfile.NotAvailable(focusfile.DefaultSource)
	unavailable.EstimateNote = &note
	failed := missing
	ended := focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonPlanFailed)
	failed.EstimateNote = &ended
	states := map[string]Input{
		"no-agent":               plain,
		"no-agent-run-rules":     noAgentInput(t, lines, runRules, insidePeriod),
		"no-agent-over":          noAgentInput(t, lines, over, afterPeriod),
		"no-agent-within":        noAgentInput(t, lines, within, insidePeriod),
		"no-agent-no-estimate":   missing,
		"no-agent-not-available": unavailable,
		"no-agent-plan-failed":   failed,
	}
	states["no-agent-withheld"] = withheld(plain)
	states["no-agent-over-withheld"] = withheld(states["no-agent-over"])
	return states
}

// TestAReportWithNoAgentOpensWithTheEstimate reads the title and the body of
// each state: the estimate or the rule that holds it comes first, nothing asks
// for an agent's rows, and a rule on an agent's run is not said to have failed
// to read one.
func TestAReportWithNoAgentOpensWithTheEstimate(t *testing.T) {
	titles := map[string]string{
		"no-agent":               "Infrastructure, estimated: ",
		"no-agent-run-rules":     "Infrastructure, estimated: ",
		"no-agent-over":          "Over limit: an infrastructure estimate adds ",
		"no-agent-within":        "Within limit, by the job's own figures: an infrastructure estimate adds ",
		"no-agent-no-estimate":   "No infrastructure estimate: the job that prices the plan left no estimate, and its log says why.",
		"no-agent-not-available": "No infrastructure estimate: the step before it failed or did not run",
		"no-agent-plan-failed":   "No infrastructure estimate: the plan ended in an error, so it holds nothing to price, as the job log says.",
		"no-agent-withheld":      "Infrastructure, estimated in USD",
		"no-agent-over-withheld": "Over limit: an infrastructure estimate adds more than ",
	}
	for name, input := range noAgentStates(t) {
		title := VerdictSentence(input)
		want, known := titles[name]
		if !known || !strings.HasPrefix(title, want) {
			t.Errorf("%s: the title is %q, want it to start with %q", name, title, want)
		}
		body, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		for _, wrong := range []string{"no rows", "rows file", "Agent cost", "no cost to report"} {
			if strings.Contains(title+body, wrong) {
				t.Errorf("%s: the report says %q:\n%s", name, wrong, body)
			}
		}
		if said, want := strings.Contains(body, noAgentRules), name == "no-agent-run-rules"; said != want {
			t.Errorf("%s: the line on an agent's rules is said %t, want %t:\n%s", name, said, want, body)
		}
	}
}

// TestAReportWithNoAgentIsWrittenAsV020 holds each state's object to the
// schema, reads the check run's object back to the same bytes and the same
// title, and refuses it under an earlier version's name.
func TestAReportWithNoAgentIsWrittenAsV020(t *testing.T) {
	schema := compileSchemaFile(t, resultV020SchemaPath)
	for name, input := range noAgentStates(t) {
		for copied, object := range copies(t, input) {
			var block Block
			if err := json.Unmarshal([]byte(object), &block); err != nil {
				t.Fatal(err)
			}
			if err := resultSchemaErrors(schema, object); err != nil || block.Schema != schemaV020 || block.Reason != NoAgent {
				t.Errorf("%s, %s: written as %s for %s, which breaks result/v0.20: %v\n%s", name, copied, block.Schema, block.Reason, err, object)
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
		older := strings.Replace(object, `"`+schemaV020+`"`, `"`+schemaV019+`"`, 1)
		if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "the reason no_agent, which only costroid.result/0.20 defines") && !slices.Contains([]string{"no-agent-over", "no-agent-within"}, name) {
			t.Errorf("%s, stated as 0.19: %v", name, err)
		}
	}
}

// TestAPlanThatFailedIsWrittenAsV020 writes the object of an agent's report
// whose plan ended in an error. Each copy is result/v0.20 and holds to its
// schema, and the object is refused under an earlier version's name.
func TestAPlanThatFailedIsWrittenAsV020(t *testing.T) {
	schema := compileSchemaFile(t, resultV020SchemaPath)
	input := goldenStates(t)["infrastructure-plan-failed"]
	for copied, object := range copies(t, input) {
		var block Block
		if err := json.Unmarshal([]byte(object), &block); err != nil {
			t.Fatal(err)
		}
		if err := resultSchemaErrors(schema, object); err != nil || block.Schema != schemaV020 {
			t.Errorf("%s: written as %s, which breaks result/v0.20: %v\n%s", copied, block.Schema, err, object)
		}
	}
	object, err := Result(input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseResult(fenced(object)); err != nil {
		t.Error(err)
	}
	older := strings.Replace(object, `"`+schemaV020+`"`, `"`+schemaV019+`"`, 1)
	if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "the estimate reason plan_failed, which only costroid.result/0.20 defines") {
		t.Errorf("stated as 0.19: %v", err)
	}
}
