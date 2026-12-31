package comment

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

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

// costroidEstimateLines is the sample estimate's row as one Costroid priced,
// which counts no resource that has no price.
func costroidEstimateLines(t *testing.T) string {
	t.Helper()
	whole := costroidUnmatchedLines(t)
	line := strings.Replace(whole, "; unmatched resources 1 of 9", "", 1)
	if line == whole {
		t.Fatalf("the sample's row is not in the form this test replaces: %s", whole)
	}
	return line
}

// costroidUnmatchedLines is the same row with the sample's count of resources
// that have no price.
func costroidUnmatchedLines(t *testing.T) string {
	t.Helper()
	const source = `"costroid/cost_source":"hcp-terraform"`
	line := hcpEstimateLines(t, "USD")
	tagged := strings.Replace(line, source, `"costroid/cost_source":"infrastructure","costroid/estimate_quality":"complete"`, 1)
	if tagged == line {
		t.Fatalf("the sample's row is not in the form this test replaces: %s", line)
	}
	return tagged
}

// lostPrices is the note of a plan with seven parts that have no price, of which
// two resources had one before the change.
func lostPrices() focusfile.EstimateNote {
	part := func(resource, part string, had bool) focusfile.NoPricePart {
		return focusfile.NoPricePart{UnpricedPart: focusfile.UnpricedPart{Resource: resource, Part: part}, HadPrice: had}
	}
	return focusfile.LeftOut(focusfile.DefaultSource, nil, 0).WithNoPrice([]focusfile.NoPricePart{
		part("azurerm_frontdoor.edge", "", false), part("aws_db_instance.orders", "", true), part("aws_lb.api", "capacity units", false),
		part("aws_msk_cluster.events", "", true), part("aws_instance.a", "root volume", false), part("aws_instance.b", "root volume", false), part("aws_instance.c", "root volume", false),
	})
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
	unpriced := noAgentInput(t, costroidEstimateLines(t), budget, insidePeriod)
	lost := lostPrices()
	unpriced.EstimateNote = &lost
	states["no-agent-budget-without-prices"] = unpriced
	priced := noAgentInput(t, costroidEstimateLines(t), budget, insidePeriod)
	whole := some.WithNoPrice(lost.NoPrice[2:3])
	priced.EstimateNote = &whole
	states["no-agent-budget-on-priced-part"] = priced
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
		"no-agent":                       "Infrastructure, estimated: ",
		"no-agent-run-rules":             "Infrastructure, estimated: ",
		"no-agent-over":                  "Over limit: an infrastructure estimate adds ",
		"no-agent-within":                "Within limit, by the job's own figures: an infrastructure estimate adds ",
		"no-agent-budget-on-priced-part": "Not over budget in the priced part of this pull request, by the job's own figures: an infrastructure estimate is ",
		"no-agent-budget-on-part":        "Not over budget in what this pull request changes, by the job's own figures: an infrastructure estimate is ",
		"no-agent-budget-without-prices": "Not over budget in what has a price, by the job's own figures: an infrastructure estimate is ",
		"no-agent-no-estimate":           "No infrastructure estimate: the job that prices the plan left no estimate, and its log says why.",
		"no-agent-not-available":         "No infrastructure estimate: the step before it failed or did not run",
		"no-agent-plan-failed":           "No infrastructure estimate: the plan ended in an error, so it holds nothing to price, as the job log says.",
		"no-agent-withheld":              "Infrastructure, estimated in USD",
		"no-agent-over-withheld":         "Over limit: an infrastructure estimate adds more than ",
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
	const still, by = "the change does not move the month, USD ", " for 2026-12. "
	part := focusfile.MissingPart{Resource: "shop/Worker", Part: "requests", Key: "requests", Currency: "USD", UnitPrice: "0.0000003", Unit: "Requests"}
	dearer := []focusfile.UseMove{{Type: "AWS::Lambda::Function", Count: 8, Key: "average_duration_ms", Price: focusfile.UsePriceMoves, Percent: "100"}}
	starts := []focusfile.UseMove{{Resource: "shop/Orders", Type: "AWS::DynamoDB::Table", Count: 1, Key: "read_request_units", Price: focusfile.UsePriceStarts}}
	other := part
	other.Part, other.Key = "duration", "average_duration_ms"
	for name, c := range map[string]struct {
		cost, change string
		note         focusfile.EstimateNote
		want, use    string
	}{
		"several by use":                  {"0", "0", focusfile.LeftOut(estimateSource, nil, 8), still + "0.00" + by, "The estimate leaves out what the use of 8 resources costs."},
		"several beside a monthly charge": {"73", "0", focusfile.LeftOut(estimateSource, nil, 8), still + "73.00" + by, "The estimate leaves out what the use of 8 resources costs."},
		"one by use":                      {"0", "0", focusfile.LeftOut(estimateSource, []focusfile.MissingPart{part, other}, 0), still + "0.00" + by, "The estimate leaves out what the use of 1 resource costs."},
		"a part beside a monthly charge":  {"73", "0", focusfile.LeftOut(estimateSource, []focusfile.MissingPart{part}, 0), still + "73.00" + by, ""},
		"no use left out":                 {"0", "0", focusfile.LeftOut(estimateSource, nil, 0), still + "0.00" + by, ""},
		"an amount that moves":            {"73", "20", focusfile.LeftOut(estimateSource, nil, 8), "the change adds USD 20.00 a month, to USD 73.00" + by, ""},
		"a dearer use":                    {"0", "0", focusfile.LeftOut(estimateSource, nil, 8).WithUse(dearer, 8), still + "0.00" + by, "The use of 8 resources costs up to 100% more."},
		"a dearer use beside an amount":   {"73", "20", focusfile.LeftOut(estimateSource, nil, 8).WithUse(dearer, 8), "the change adds USD 20.00 a month, to USD 73.00" + by, "The use of 8 resources costs up to 100% more."},
		"a use that starts to cost":       {"73", "-20", focusfile.LeftOut(estimateSource, nil, 0).WithUse(starts, 1), "the change takes USD 20.00 a month off, to USD 73.00" + by, "1 resource has a new cost for its use."},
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
		want := strings.Replace("Infrastructure, estimated: "+c.want+c.use+" "+noLimit, "  ", " ", 1)
		if title := VerdictSentence(input); title != want {
			t.Errorf("%s: the title is %q, want %q", name, title, want)
		}
		beside := input.Ledger.Infrastructure.openLines(true, false, "", input.unstatedUse(), input.limits())
		if first := strings.TrimSuffix(c.want, ". ") + ", from "; !strings.Contains(beside[0], first) || !strings.Contains(beside[0], "`. "+c.use) {
			t.Errorf("%s: beside an agent's figure the comment says %q, want %q and %q", name, beside[0], first, c.use)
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
		"one beside a change":      {[]string{"terraform/live"}, 0, "20", "Infrastructure, estimated: the change adds USD 20.00 a month, to USD 164.27 for 2026-12, without terraform/live, which has no estimate."},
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
		moved   = "the change adds USD 45.85 a month, to an estimate of USD 164.27 for 2026-12, "
		started = "Not over budget in what this pull request changes, by the job's own figures: " + figure + "against the USD 200.00 infrastructure budget."
		budget  = "policy:\n  infrastructure_budget:\n    amount: \"%s\"\n    currency: USD\n"
		limit   = "  infrastructure_increase:\n    amount: \"200\"\n    currency: USD\n"
	)
	lines, some := costroidEstimateLines(t), &focusfile.Unchanged{Plans: 2}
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
		"everything":         {fmt.Sprintf(budget, "200"), nil, false, "Within budget, by the job's own figures: " + moved + "within the USD 200.00 infrastructure budget. " + uncheckedClosing},
		"over":               {fmt.Sprintf(budget, "150"), some, false, "Over budget: " + moved + "over the USD 150.00 infrastructure budget."},
		"one failed too":     {fmt.Sprintf(budget, "200"), some, true, missingEstimate + ": " + moved + "within the USD 200.00 infrastructure budget. The plan ended in an error, so it holds nothing to price, as the job log says."},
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

// TestABudgetIsJudgedWithoutWhatHasNoPrice reads the title and the line under it
// of a budget for the month over plans with parts that have no price. The title
// speaks of a whole resource and of a lost price, and leaves smaller parts and
// the count of another estimator to the line. A plan with a title that speaks of
// neither is within its limit, and no other is. A budget the rest is over
// stays broken, and where every part has a price, neither says a word of it.
func TestABudgetIsJudgedWithoutWhatHasNoPrice(t *testing.T) {
	const (
		config = "policy:\n  infrastructure_budget:\n    amount: \"%s\"\n    currency: USD\n"
		figure = "an infrastructure estimate is USD 164.27 for 2026-12, "
		moved  = "the change adds USD 45.85 a month, to an estimate of USD 164.27 for 2026-12, "
		held   = "Not over budget in what has a price, by the job's own figures: " + figure + "against the USD 200.00 infrastructure budget."
		kept   = "Within budget, by the job's own figures: " + moved + "within the USD 200.00 infrastructure budget. " + uncheckedClosing
		start  = "The infrastructure budget is judged without "
	)
	of := func(parts ...focusfile.NoPricePart) *focusfile.EstimateNote {
		note := focusfile.LeftOut(focusfile.DefaultSource, nil, 0).WithNoPrice(parts)
		return &note
	}
	seven, onPart := lostPrices(), lostPrices()
	unnamed, had := *of(seven.NoPrice[2]), *of(seven.NoPrice[0])
	unnamed.NoPrice, unnamed.NoPriceMore = nil, 1
	had.NoPrice, had.NoPriceMore, had.HadPrice = nil, 3, 2
	onPart.Unchanged = &focusfile.Unchanged{Plans: 2}
	smallOnPart := *of(seven.NoPrice[3])
	smallOnPart.Unchanged = onPart.Unchanged
	lostPart := seven.NoPrice[4]
	lostPart.HadPrice = true
	own, other := costroidEstimateLines(t), hcpEstimateLines(t, "USD")
	for name, c := range map[string]struct {
		lines, amount string
		note          *focusfile.EstimateNote
		title, under  string
	}{
		"two lost theirs": {own, "200", &seven, held + " 7 parts of the plan have no price, and 2 of them had one before the change.",
			start + "7 parts of the plan that have no price. 2 of them had one before the change: `aws_db_instance.orders`; and `aws_msk_cluster.events`. The rest had none: `azurerm_frontdoor.edge`; `aws_lb.api`, capacity units; `aws_instance.a`, root volume; and 2 more."},
		"one lost its own": {own, "200", of(seven.NoPrice[0]), held + " 1 part of the plan had a price before the change and has none after it.",
			start + "1 part of the plan that had a price before the change and has none after it: `aws_db_instance.orders`."},
		"none had one": {own, "200", of(seven.NoPrice[2], seven.NoPrice[3]), held + " 2 parts of the plan have no price.",
			start + "2 parts of the plan that have no price: `azurerm_frontdoor.edge`; and `aws_lb.api`, capacity units."},
		"parts of priced resources": {own, "200", of(seven.NoPrice[3], seven.NoPrice[4]), kept,
			start + "2 parts of the plan that have no price: `aws_lb.api`, capacity units; and `aws_instance.a`, root volume."},
		"a part that lost its price": {own, "200", of(lostPart, seven.NoPrice[3]), held + " 2 parts of the plan have no price, and 1 of them had one before the change.",
			start + "2 parts of the plan that have no price. 1 of them had one before the change: `aws_instance.a`, root volume. The rest had none: `aws_lb.api`, capacity units."},
		"none is named":           {own, "200", &unnamed, held + " 1 part of the plan has no price.", start + "1 part of the plan that has no price. The estimate's log names it."},
		"none that lost is named": {own, "200", &had, held + " 3 parts of the plan have no price, and 2 of them had one before the change.", start + "3 parts of the plan that have no price, and 2 of them had one before the change. The estimate's log names each."},
		"another tool's estimate": {other, "200", nil, kept, start + "1 resource of the plan that has no price."},
		"another tool's beside one of Costroid's": {other + own, "200", of(seven.NoPrice[2]), held + " 1 part of the plan has no price.",
			start + "1 part of the plan that has no price: `azurerm_frontdoor.edge`."},
		"Costroid's with no note": {costroidUnmatchedLines(t), "200", nil, held + " 1 resource of the plan has no price.", start + "1 resource of the plan that has no price."},
		"over by what has a price": {own, "150", of(seven.NoPrice[0]), "Over budget: " + moved + "over the USD 150.00 infrastructure budget.",
			start + "1 part of the plan that had a price before the change and has none after it: `aws_db_instance.orders`."},
		"on part of the repository": {own, "200", &onPart, "Not over budget in the priced part of this pull request, by the job's own figures: " + figure + "against the USD 200.00 infrastructure budget. This month leaves out 2 Terraform plans.",
			start + "7 parts of the plan"},
		"smaller parts on part of the repository": {own, "200", &smallOnPart, "Not over budget in what this pull request changes, by the job's own figures: " + figure + "against the USD 200.00 infrastructure budget. This month leaves out 2 Terraform plans.",
			start + "1 part of the plan that has no price: `aws_lb.api`, capacity units."},
		"every part has a price": {own, "200", nil, kept, ""},
	} {
		input := noAgentInput(t, c.lines, fmt.Sprintf(config, c.amount), afterPeriod)
		input.EstimateNote = c.note
		if title := VerdictSentence(input); title != c.title {
			t.Errorf("%s: the title is\n%q, want\n%q", name, title, c.title)
		}
		body, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		body = visiblePart(body)
		if under := "**" + c.title + "**\n\n" + c.under; !strings.Contains(body, under) || c.under == "" && strings.Contains(body, start) {
			t.Errorf("%s: %q does not stand straight under the title:\n%s", name, c.under, body)
		}
		if lines := VerdictLines(input, "costroid.yml"); slices.ContainsFunc(lines, func(line string) bool { return strings.HasPrefix(line, start) }) != (c.under != "") {
			t.Errorf("%s: a terminal reads %q", name, lines)
		}
		if within := input.PlanWithin(); within != (c.title == kept || c.note == &smallOnPart) {
			t.Errorf("%s: the whole plan is within its limit: %t", name, within)
		}
		hidden := withheld(input)
		if title := VerdictSentence(hidden); strings.Contains(title, "164.27") || strings.HasPrefix(title, "Within budget") != (c.title == kept) {
			t.Errorf("%s, withheld: the title is %q", name, title)
		}
	}
	result := policy.Result{Rule: policy.RuleInfrastructureBudget, Outcome: policy.Unproven, Reason: policy.ReasonUnverifiedRows, LimitAmount: "200", LimitCurrency: "USD"}
	if got, want := resultSentence(result, 0, true, addedBases{}, RequestNoun(AccountGitHub), true), "Infrastructure budget: what has a price is within the USD 200.00 budget, by the job's own figures, so this rule stays neutral."; got != want {
		t.Errorf("the rule's own line is %q, want %q", got, want)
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

// TestThePlanLeadsWhereNothingIsLimited reads the first line of a report on an
// agent's run beside an estimate. Where no rule holds either, what the change
// does to each month comes before what the run cost once. A run past its cap,
// a rule or a costroid.yml that could not be read come first.
func TestThePlanLeadsWhereNothingIsLimited(t *testing.T) {
	both := withHCPEstimate(t, realInput(t), hcpEstimateLines(t, "USD"))
	capped := both
	budget, err := decimal.Parse("0.001")
	if err != nil {
		t.Fatal(err)
	}
	capped.Budget = &budget
	unread := both
	unread.Verdict = &policy.Verdict{Conclusion: policy.Neutral, Config: policy.ConfigUnread}
	missing := realInput(t)
	note := focusfile.NotAvailable(focusfile.DefaultSource)
	missing.EstimateNote = &note
	long := withHCPEstimate(t, realInput(t), hcpEstimateLines(t, "USD", `"164.27"`, `"`+strings.Repeat("9", 26)+`.27"`, `"118.42"`, `"`+strings.Repeat("8", 26)+`.42"`, `"45.85"`, `"`+strings.Repeat("1", 25)+`0.85"`))
	for name, one := range map[string]struct {
		input Input
		opens string
	}{
		"nothing limited": {both, "Infrastructure, estimated: the change adds USD 45.85 a month, to USD 164.27 for 2026-12. The agent's run cost USD 0.0016 at list (List-equivalent, not billed). No budget is set, so no rule decides this check."},
		"past the cap":    {capped, "Over the cap: this run cost "},
		"no settings":     {unread, "Not decided: "},
		"a budget":        {hcpBudgetInput(t, "USD", "500", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)), "Within budget, by the job's own figures: "},
		"no estimate":     {missing, "No budget set: this run cost "},
		"long amounts":    {long, "Infrastructure, estimated: "},
	} {
		sentence := VerdictSentence(one.input)
		if !strings.HasPrefix(sentence, one.opens) || utf8.RuneCountInString(sentence) > StatusLimit {
			t.Errorf("%s: %d characters, want a title that opens %q:\n%s", name, utf8.RuneCountInString(sentence), one.opens, sentence)
		}
	}
	// The longest amounts a row can state leave the plan no room beside the run.
	longest := both.telling()
	longest.Estimates, longest.Figures = slices.Clone(longest.Estimates), slices.Clone(longest.Figures)
	longest.Estimates[0].ListCost, longest.Figures[0].ListCost = strings.Repeat("9", 64), strings.Repeat("9", 64)
	longest.Estimates[0].Covers = focusfile.CoversPart
	if sentence := longest.sentence(); utf8.RuneCountInString(sentence) > StatusLimit {
		t.Errorf("%d characters:\n%s", utf8.RuneCountInString(sentence), sentence)
	}
}

// TestNoForkIsNamedOnABranchOfTheRepository: a plan that is not there is the
// fault of the step before it, and a fork is a cause only on a fork.
func TestNoForkIsNamedOnABranchOfTheRepository(t *testing.T) {
	for _, reason := range []string{focusfile.ReasonNoFile, focusfile.ReasonPriceKeyNotSet} {
		for _, input := range []Input{noFigures(NoRows, NoAgent), realInput(t)} {
			note := focusfile.NotAvailableFor(focusfile.DefaultSource, reason)
			input.EstimateNote = &note
			for _, own := range []bool{false, true} {
				input.OwnBranch = own
				body, err := Comment(input)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(body, "a fork's pull request") == own || !strings.Contains(body, focusfile.WithoutFork(note.Sentence())) {
					t.Errorf("%s, on a branch of the repository %t:\n%s", reason, own, body)
				}
			}
		}
	}
}
