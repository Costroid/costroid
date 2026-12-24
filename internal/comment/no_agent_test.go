package comment

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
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
		budget   = "policy:\n  infrastructure_budget:\n    amount: \"200\"\n    currency: USD\n"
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
	part := noAgentInput(t, lines, budget, insidePeriod)
	some := focusfile.LeftOut(estimateSource, nil, 0)
	some.Unchanged = &focusfile.Unchanged{Plans: 2, Kubernetes: true}
	part.EstimateNote = &some
	states["no-agent-budget-on-part"] = part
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
		"no-agent":                "Infrastructure, estimated: ",
		"no-agent-run-rules":      "Infrastructure, estimated: ",
		"no-agent-over":           "Over limit: an infrastructure estimate adds ",
		"no-agent-within":         "Within limit, by the job's own figures: an infrastructure estimate adds ",
		"no-agent-budget-on-part": "Not over budget in what this pull request changes, by the job's own figures: an infrastructure estimate is ",
		"no-agent-no-estimate":    "No infrastructure estimate: the job that prices the plan left no estimate, and its log says why.",
		"no-agent-not-available":  "No infrastructure estimate: the step before it failed or did not run",
		"no-agent-plan-failed":    "No infrastructure estimate: the plan ended in an error, so it holds nothing to price, as the job log says.",
		"no-agent-withheld":       "Infrastructure, estimated in USD",
		"no-agent-over-withheld":  "Over limit: an infrastructure estimate adds more than ",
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
		input = whole(input)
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

// TestAChangeThatMovesNothingSaysThatItLeavesTheUseOut reads the title of a
// change whose resources bill by use. More memory for eight functions moves no
// monthly charge and costs more with each run, so the title does not say that
// it moves nothing and leave it there. An amount that moves says what it did
// before, and so does a figure that no use is missing from.
func TestAChangeThatMovesNothingSaysThatItLeavesTheUseOut(t *testing.T) {
	const still = "The change does not move it"
	part := focusfile.MissingPart{Resource: "shop/Worker", Part: "requests", Key: "requests", Currency: "USD", UnitPrice: "0.0000003", Unit: "Requests"}
	dearer := []focusfile.UseMove{{Type: "AWS::Lambda::Function", Count: 8, Key: "average_duration_ms", Price: focusfile.UsePriceMoves, Percent: "100"}}
	starts := []focusfile.UseMove{{Resource: "shop/Orders", Type: "AWS::DynamoDB::Table", Count: 1, Key: "read_request_units", Price: focusfile.UsePriceStarts}}
	other := part
	other.Part, other.Key = "duration", "average_duration_ms"
	for name, c := range map[string]struct {
		cost, change string
		note         focusfile.EstimateNote
		want         string
	}{
		"several by use":                  {"0", "0", focusfile.LeftOut(estimateSource, nil, 8), still + ", and it leaves out what the use of 8 resources costs."},
		"several beside a monthly charge": {"73", "0", focusfile.LeftOut(estimateSource, nil, 8), still + ", and it leaves out what the use of 8 resources costs."},
		"one by use":                      {"0", "0", focusfile.LeftOut(estimateSource, []focusfile.MissingPart{part, other}, 0), still + ", and it leaves out what the use of 1 resource costs."},
		"a part beside a monthly charge":  {"73", "0", focusfile.LeftOut(estimateSource, []focusfile.MissingPart{part}, 0), still + "."},
		"no use left out":                 {"0", "0", focusfile.LeftOut(estimateSource, nil, 0), still + "."},
		"an amount that moves":            {"73", "20", focusfile.LeftOut(estimateSource, nil, 8), "The change adds USD 20.00 a month."},
		"a dearer use":                    {"0", "0", focusfile.LeftOut(estimateSource, nil, 8).WithUse(dearer, 8), still + ", but the use of 8 resources costs up to 100% more."},
		"a dearer use beside an amount":   {"73", "20", focusfile.LeftOut(estimateSource, nil, 8).WithUse(dearer, 8), "The change adds USD 20.00 a month, and the use of 8 resources costs up to 100% more."},
		"a use that starts to cost":       {"73", "-20", focusfile.LeftOut(estimateSource, nil, 0).WithUse(starts, 1), "The change takes USD 20.00 a month off, and 1 resource has a new cost for its use."},
	} {
		input := noAgentStates(t)["no-agent"]
		figure := &input.Ledger.Infrastructure.Figures[0]
		cost := decimal.MustParse(c.cost)
		change, err := decimal.ParseNumber(c.change)
		if err != nil {
			t.Fatal(err)
		}
		figure.Cost, figure.Stated.Change = cost, &change
		input.EstimateNote = &c.note
		if title := VerdictSentence(input); !strings.HasSuffix(title, " "+c.want) {
			t.Errorf("%s: the title is %q, want it to end with %q", name, title, c.want)
		}
		beside := input.Ledger.Infrastructure.openLines(true, false, input.unstatedUse())
		if want := strings.Replace(c.want, "move it", "move the estimate", 1); c.change == "0" && !strings.Contains(beside[0], want) {
			t.Errorf("%s: beside an agent's figure the comment says %q, want %q", name, beside[0], want)
		}
	}
}

// TestTheTitleNamesTheProjectsWithNoEstimate reads the first line of a report
// whose figure lacks projects that failed. It names three, counts the rest, and
// leaves out that the change moves nothing, because the change can be to one of
// those projects. A name that Markdown would show in another way is counted.
func TestTheTitleNamesTheProjectsWithNoEstimate(t *testing.T) {
	const figure = "Infrastructure, estimated: USD 164.27 for 2026-12"
	long := strings.Repeat("a", 64)
	for name, c := range map[string]struct {
		projects []string
		more     int
		change   string
		want     string
	}{
		"one":                      {[]string{"terraform/live"}, 0, "0", figure + ", without terraform/live, which has no estimate."},
		"one beside a change":      {[]string{"terraform/live"}, 0, "20", figure + ", without terraform/live, which has no estimate. The change adds USD 20.00 a month."},
		"two":                      {[]string{"network", "my_app (eu)"}, 0, "0", figure + ", without network and my_app (eu), which have no estimate."},
		"three":                    {[]string{"network", "shop", "jobs"}, 0, "0", figure + ", without network, shop and jobs, which have no estimate."},
		"four":                     {[]string{"network", "shop", "jobs", "edge"}, 0, "0", figure + ", without network, shop, jobs and 1 more, which have no estimate."},
		"more than the note names": {[]string{"network", "shop", "jobs", "edge", "live"}, 4, "0", figure + ", without network, shop, jobs and 6 more, which have no estimate."},
		"no name":                  {nil, 0, "0", figure + ", and another estimate is missing."},
		"the root":                 {[]string{"."}, 0, "0", figure + ", without 1 project, which has no estimate."},
		"names of Markdown":        {[]string{"[a](https://example.com)", "__init__", "www.example.com", "a #1"}, 0, "0", figure + ", without 4 projects, which have no estimate."},
		"one name of Markdown":     {[]string{"shop", "#1"}, 0, "0", figure + ", without shop and 1 more, which have no estimate."},
		"long names":               {[]string{long, long, long}, 0, "0", figure + ", without " + long + " and 2 more, which have no estimate."},
	} {
		input := noAgentStates(t)["no-agent"]
		change, err := decimal.ParseNumber(c.change)
		if err != nil {
			t.Fatal(err)
		}
		input.Ledger.Infrastructure.Figures[0].Stated.Change = &change
		note := focusfile.NotAvailableFor(estimateSource, focusfile.ReasonPlanFailed)
		for _, project := range c.projects {
			note.Projects = append(note.Projects, focusfile.MissingProject{Project: project, Reason: focusfile.ReasonPlanFailed})
		}
		note.ProjectsMore = c.more
		input.EstimateNote = &note
		if title := VerdictSentence(input); title != c.want {
			t.Errorf("%s: the title is\n%q, want\n%q", name, title, c.want)
		}
		body, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(body, "Another infrastructure estimate: not available") {
			t.Errorf("%s: no line says why:\n%s", name, body)
		}
	}
	unchanged := noAgentStates(t)["no-agent"]
	note := focusfile.NotAvailableFor(estimateSource, focusfile.ReasonUnchanged)
	unchanged.EstimateNote = &note
	if title := VerdictSentence(unchanged); strings.Contains(title, "without") || strings.Contains(title, "missing") {
		t.Errorf("a stack that nothing changes in is no missing estimate: %q", title)
	}
}

// TestABudgetIsNotKeptByAMonthThatLeavesPlansOut holds a budget for the month
// to a change that does not reach everything. The title says that it is not
// over, and not that the budget is kept. A limit on the increase is kept, for
// what the change does not reach adds nothing, and a month over the budget is
// over it whatever is left out.
func TestABudgetIsNotKeptByAMonthThatLeavesPlansOut(t *testing.T) {
	const (
		figure  = "an infrastructure estimate is USD 164.27 for 2026-12, "
		started = "Not over budget in what this pull request changes, by the job's own figures: " + figure + "against the USD 200.00 infrastructure budget."
		budget  = "policy:\n  infrastructure_budget:\n    amount: \"%s\"\n    currency: USD\n"
		limit   = "  infrastructure_increase:\n    amount: \"200\"\n    currency: USD\n"
	)
	lines, some := hcpEstimateLines(t, "USD"), &focusfile.Unchanged{Plans: 2}
	for name, c := range map[string]struct {
		config    string
		unchanged *focusfile.Unchanged
		failed    bool
		want      string
	}{
		"plans":              {fmt.Sprintf(budget, "200"), some, false, started + " This month leaves out 2 Terraform plans."},
		"a cluster":          {fmt.Sprintf(budget, "200"), &focusfile.Unchanged{Kubernetes: true}, false, started + " This month leaves out the Kubernetes deployments."},
		"both sides":         {fmt.Sprintf(budget, "200"), &focusfile.Unchanged{Plans: 12, Kubernetes: true}, false, started + " This month leaves out 12 Terraform plans and the Kubernetes deployments."},
		"both limits":        {fmt.Sprintf(budget, "200") + limit, some, false, started + " This month leaves out 2 Terraform plans."},
		"the increase alone": {"policy:\n" + limit, some, false, "Within limit, by the job's own figures: an infrastructure estimate adds USD 45.85 a month for 2026-12, within the USD 200.00 infrastructure increase limit. " + uncheckedClosing},
		"everything":         {fmt.Sprintf(budget, "200"), nil, false, "Within budget, by the job's own figures: " + figure + "within the USD 200.00 infrastructure budget. " + uncheckedClosing},
		"over":               {fmt.Sprintf(budget, "150"), some, false, "Over budget: " + figure + "over the USD 150.00 infrastructure budget."},
		"one failed too":     {fmt.Sprintf(budget, "200"), some, true, missingEstimate + ": " + figure + "within the USD 200.00 infrastructure budget. The plan ended in an error, so it holds nothing to price, as the job log says."},
	} {
		input := noAgentInput(t, lines, c.config, afterPeriod)
		note := focusfile.LeftOut(estimateSource, nil, 0)
		if c.failed {
			note = focusfile.NotAvailableFor(estimateSource, focusfile.ReasonPlanFailed)
		}
		note.Unchanged = c.unchanged
		input.EstimateNote = &note
		if title := VerdictSentence(input); title != c.want {
			t.Errorf("%s: the title is\n%q, want\n%q", name, title, c.want)
		}
	}
	input := withheld(noAgentInput(t, lines, fmt.Sprintf(budget, "200"), afterPeriod))
	note := focusfile.LeftOut(estimateSource, nil, 0)
	note.Unchanged, input.EstimateNote = some, &note
	if title, want := VerdictSentence(input), "Not over budget in what this pull request changes, by the job's own figures: an infrastructure estimate is not over the infrastructure budget. This month leaves out 2 Terraform plans. Amounts are withheld here."; title != want {
		t.Errorf("withheld: the title is\n%q, want\n%q", title, want)
	}
}

// TestTheCommentListsWhatTheUseCosts reads the lines of the infrastructure
// section on the price of use. A comment that withholds amounts leaves them
// out, as it does what the change adds.
func TestTheCommentListsWhatTheUseCosts(t *testing.T) {
	note := focusfile.LeftOut(estimateSource, nil, 8).WithUse([]focusfile.UseMove{
		{Type: "AWS::Lambda::Function", Count: 8, Key: "average_duration_ms", Price: focusfile.UsePriceMoves, Percent: "100"},
		{Resource: "shop/Orders", Type: "AWS::DynamoDB::Table", Count: 1, Key: "read_request_units", Price: focusfile.UsePriceStarts},
	}, 9)
	want := useLead + "\n\n- `read_request_units` of `shop/Orders` cost nothing before, and has a price now.\n" +
		"- `average_duration_ms` of 8 `AWS::Lambda::Function` costs 100% more.\n\n"
	for _, state := range []string{"no-agent", "no-agent-withheld"} {
		input := noAgentStates(t)[state]
		input.EstimateNote = &note
		body, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		if state == "no-agent" && !strings.Contains(body, want) {
			t.Errorf("the comment holds no\n%s\nin\n%s", want, body)
		}
		if state != "no-agent" && (strings.Contains(body, "same use") || strings.Contains(body, "100%")) {
			t.Errorf("the comment that withholds amounts says what use costs:\n%s", body)
		}
	}
}
