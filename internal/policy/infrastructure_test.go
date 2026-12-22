package policy

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
)

// estimateRows are the rows costroid ingest-run writes for a FOCUS cost file
// of two resources, one in USD and one in EUR.
func estimateRows(t *testing.T) string {
	t.Helper()
	file, err := focusfile.Read(strings.NewReader(
		"BillingCurrency,ChargePeriodStart,ChargePeriodEnd,ListCost,ResourceName\n"+
			"USD,2026-12-01T00:00:00Z,2027-01-01T00:00:00Z,1000,aws_instance.web\n"+
			"EUR,2026-12-01T00:00:00Z,2027-01-01T00:00:00Z,25.488,azurerm_linux_virtual_machine.web\n"),
		focusfile.Options{Tags: map[string]string{focus.TagPR: "7", focus.TagCommitSHA: head}})
	if err != nil {
		t.Fatal(err)
	}
	var rows bytes.Buffer
	writer := focus.NewWriter(&rows)
	for _, row := range file.Rows {
		if err := writer.Write(row); err != nil {
			t.Fatal(err)
		}
	}
	return rows.String()
}

func TestInfrastructureRowsNeverReachAnAgentBudget(t *testing.T) {
	agent := map[string]string{"costroid/agent": "codex", "costroid/model": "gpt-5.5", "costroid/cost_source": "agent_stream"}
	both := rowsOf(t, line{"USD", "0.4", "key-1", agent}) + estimateRows(t)
	usage, err := ReadUsage(strings.NewReader(both))
	if err != nil {
		t.Fatal(err)
	}
	if usage.Rows != 1 || len(usage.Currencies) != 1 || usage.Currencies[0].ListCost.String() != "0.4" {
		t.Fatalf("the usage holds an estimate: %+v", usage)
	}

	// Rows the agent's job wrote fail a limit they pass and never satisfy one,
	// so a USD 1000 estimate read as agent spend would fail both rules here.
	limits := config("policy:\n  run_budget_usd: \"0.5\"\n  max_run_cost_usd: \"0.5\"\n  models: [\"gpt-*\"]\n  enforce: true\n")
	raised := evaluate(t, Request{Usage: usage, Trust: Unverified, Config: limits})
	if raised.Conclusion == Failure {
		t.Errorf("an agent row of USD 0.4 beside a USD 1000 estimate concluded failure: %+v", raised)
	}
	for _, rule := range []string{RuleRunBudget, RuleRunCostThreshold} {
		if got := result(t, raised, rule); got.Outcome == Fail || got.CostUSD != "0.4" {
			t.Errorf("an agent row of USD 0.4 beside a USD 1000 estimate: %s reads %+v", rule, got)
		}
	}
	if got := result(t, raised, RuleModelAllowlist); got.Outcome == Fail || len(got.Models) != 0 {
		t.Errorf("an estimate, which names no model, reached the model list: %+v", got)
	}

	alone, err := ReadUsage(strings.NewReader(estimateRows(t)))
	if err != nil {
		t.Fatal(err)
	}
	satisfied := evaluate(t, Request{Usage: alone, Trust: TokenVerified, Evidence: GatewayMeasured, Config: limits})
	if got := result(t, satisfied, RuleRunBudget); alone.Rows != 0 || got.Outcome != Unproven || got.Reason != ReasonNoRows {
		t.Errorf("estimates alone: %d rows, the budget reads %+v", alone.Rows, got)
	}
}

func TestARowIsAnAgentsWhenItNamesOneOrStatesNoSource(t *testing.T) {
	cases := []struct {
		tags string
		want Kind
	}{
		{`{"costroid/agent":"codex","costroid/cost_source":"agent_stream"}`, RunRow},
		{`{"costroid/cost_basis":"measured"}`, RunRow},
		{`{}`, RunRow},
		{`{"costroid/cost_source":"infrastructure"}`, EstimateRow},
		{`{"costroid/cost_source":"infrastructure","costroid/agent":""}`, EstimateRow},
		{`{"costroid/cost_source":"infrastructure","costroid/agent":7}`, EstimateRow},
		{`{"costroid/agent":"claude-code","costroid/origin":"developer_machine"}`, ReceiptRow},
		{`{"costroid/agent":"claude-code","costroid/origin":"ci_runner"}`, ReceiptRow},
		{`{"costroid/origin":null}`, ReceiptRow},
		{`{"costroid/cost_source":"infrastructure","costroid/origin":7}`, ReceiptRow},
	}
	for _, tc := range cases {
		var tags focus.Tags
		if err := json.Unmarshal([]byte(tc.tags), &tags); err != nil {
			t.Fatal(err)
		}
		if got := Classify(tags); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.tags, got, tc.want)
		}
	}
}

// estimateRowsIn are the rows ingest-run writes for a FOCUS cost file of one
// resource, at amount in currency, for the charge period given.
func estimateRowsIn(t *testing.T, currency, amount, start, end string) string {
	t.Helper()
	file, err := focusfile.Read(strings.NewReader(
		"BillingCurrency,ChargePeriodStart,ChargePeriodEnd,ListCost,ResourceName\n"+
			currency+","+start+","+end+","+amount+",aws_instance.web\n"),
		focusfile.Options{Source: "hcp-terraform", Tags: map[string]string{focus.TagPR: "7", focus.TagCommitSHA: head}})
	if err != nil {
		t.Fatal(err)
	}
	var rows bytes.Buffer
	if err := focus.NewWriter(&rows).Write(file.Rows[0]); err != nil {
		t.Fatal(err)
	}
	return rows.String()
}

const (
	december     = "2026-12-01T00:00:00Z"
	january      = "2027-01-01T00:00:00Z"
	usdBudget500 = "policy:\n  infrastructure_budget:\n    amount: \"500\"\n    currency: USD\n  enforce: true\n"
)

// infrastructureVerdict reads rows and evaluates the default pack under
// settings, on rows the job wrote or on rows a ledger checked.
func infrastructureVerdict(t *testing.T, rows, settings string, trust Trust) Result {
	t.Helper()
	usage, err := ReadUsage(strings.NewReader(rows))
	if err != nil {
		t.Fatal(err)
	}
	return result(t, evaluate(t, Request{Usage: usage, Trust: trust, Evidence: GatewayMeasured, Config: config(settings)}), RuleInfrastructureBudget)
}

// TestAUSDBudgetRefusesAEURestimate is the rule's currency line: a budget
// stated in USD is never compared with an estimate in EUR, whatever the two
// amounts. The EUR amount is far over 500 and far under it, and the rule
// concludes the same each time: unproven, other_currency, with the budget it
// holds and no figure of the estimate's. On token-verified rows, where a USD
// estimate within the budget passes, the EUR one still does not.
func TestAUSDBudgetRefusesAEURestimate(t *testing.T) {
	for _, amount := range []string{"164.27", "500", "100000"} {
		for _, trust := range []Trust{Unverified, TokenVerified} {
			got := infrastructureVerdict(t, estimateRowsIn(t, "EUR", amount, december, january), usdBudget500, trust)
			want := Result{Rule: RuleInfrastructureBudget, Outcome: Unproven, Reason: ReasonOtherCurrency, LimitAmount: "500", LimitCurrency: "USD"}
			if got.Rule != want.Rule || got.Outcome != want.Outcome || got.Reason != want.Reason || got.LimitAmount != want.LimitAmount || got.LimitCurrency != want.LimitCurrency || got.CostUSD != "" || got.LimitUSD != "" {
				t.Errorf("EUR %s, %s: %+v, want %+v", amount, trust, got, want)
			}
		}
	}
	if got := infrastructureVerdict(t, estimateRowsIn(t, "USD", "164.27", december, january), usdBudget500, TokenVerified); got.Outcome != Pass {
		t.Errorf("a USD estimate within a USD budget on checked rows: %+v, want a pass", got)
	}
	eurBudget := strings.ReplaceAll(usdBudget500, "USD", "EUR")
	if got := infrastructureVerdict(t, estimateRowsIn(t, "USD", "164.27", december, january), eurBudget, TokenVerified); got.Reason != ReasonOtherCurrency {
		t.Errorf("a USD estimate under a EUR budget: %+v, want other_currency", got)
	}
}

func TestTheInfrastructureBudgetHoldsEachMonthlyEstimateInItsCurrency(t *testing.T) {
	agent := rowsOf(t, line{"USD", "0.4", "key-1", map[string]string{"costroid/agent": "codex", "costroid/model": "gpt-5.5", "costroid/cost_source": "agent_stream"}})
	usd := func(amount string) string { return estimateRowsIn(t, "USD", amount, december, january) }
	cases := []struct {
		name, rows string
		trust      Trust
		outcome    string
		reason     string
	}{
		{"over, on rows the job wrote", usd("500.000000000001"), Unverified, Fail, ReasonOverLimit},
		{"at the budget, on rows the job wrote", usd("500"), Unverified, Unproven, ReasonUnverifiedRows},
		{"at the budget, on checked rows", usd("500"), TokenVerified, Pass, ReasonWithinLimit},
		{"agent rows alone", agent, TokenVerified, Unproven, ReasonNoEstimate},
		{"no rows", "", TokenVerified, Unproven, ReasonNoEstimate},
		{"two months, each within", usd("400") + estimateRowsIn(t, "USD", "400", january, "2027-02-01T00:00:00Z"), TokenVerified, Pass, ReasonWithinLimit},
		{"two rows of one month add up past it", usd("300") + usd("300"), Unverified, Fail, ReasonOverLimit},
		{"over beside a EUR estimate", usd("600") + estimateRowsIn(t, "EUR", "1", december, january), Unverified, Fail, ReasonOverLimit},
		{"within beside a EUR estimate", usd("1") + estimateRowsIn(t, "EUR", "1", december, january), TokenVerified, Unproven, ReasonOtherCurrency},
		{"a week's estimate", estimateRowsIn(t, "USD", "1", december, "2026-12-08T00:00:00Z"), TokenVerified, Unproven, ReasonOtherPeriod},
		{"a week's estimate over the monthly amount", estimateRowsIn(t, "USD", "900", december, "2026-12-08T00:00:00Z"), Unverified, Unproven, ReasonOtherPeriod},
		{"a month that does not start on the first", estimateRowsIn(t, "USD", "1", "2026-12-02T00:00:00Z", "2027-01-02T00:00:00Z"), TokenVerified, Unproven, ReasonOtherPeriod},
	}
	for _, tc := range cases {
		got := infrastructureVerdict(t, agent+tc.rows, usdBudget500, tc.trust)
		if tc.name == "no rows" {
			got = infrastructureVerdict(t, "", usdBudget500, tc.trust)
		}
		if got.Outcome != tc.outcome || got.Reason != tc.reason || got.LimitAmount != "500" || got.LimitCurrency != "USD" {
			t.Errorf("%s: %+v, want %s %s", tc.name, got, tc.outcome, tc.reason)
		}
	}
}

func TestTheInfrastructureBudgetWarnsInTheWarnOnlyPeriodAndNeverHoldsAgentRows(t *testing.T) {
	over := estimateRowsIn(t, "USD", "501", december, january)
	usage, err := ReadUsage(strings.NewReader(over))
	if err != nil {
		t.Fatal(err)
	}
	held := evaluate(t, Request{Usage: usage, Trust: Unverified, Config: config(strings.TrimSuffix(usdBudget500, "  enforce: true\n"))})
	if got := result(t, held, RuleInfrastructureBudget); got.Outcome != Warn || !got.HeldByWarnOnly || got.Reason != ReasonOverLimit {
		t.Errorf("in the warn-only period: %+v", got)
	}

	// An agent's USD 900 is spend, never an estimate, so the infrastructure
	// budget does not read it.
	agent := rowsOf(t, line{"USD", "900", "key-1", map[string]string{"costroid/agent": "codex", "costroid/model": "gpt-5.5", "costroid/cost_source": "agent_stream"}})
	if got := infrastructureVerdict(t, agent, usdBudget500, Unverified); got.Reason != ReasonNoEstimate {
		t.Errorf("an agent's USD 900 against the infrastructure budget: %+v", got)
	}

	// A row at the basis estimate is the only estimate the rule holds: one at
	// another basis is left out of the figures.
	measured := strings.Replace(over, `"costroid/cost_basis":"estimate"`, `"costroid/cost_basis":"billed"`, 1)
	if measured == over {
		t.Fatal("the estimate row states no costroid/cost_basis estimate")
	}
	if got := infrastructureVerdict(t, measured, usdBudget500, Unverified); got.Reason != ReasonNoEstimate {
		t.Errorf("a billed infrastructure row against the infrastructure budget: %+v", got)
	}
}

func TestAWithheldVerdictDropsTheInfrastructureBudgetsAmountAndKeepsItsCurrency(t *testing.T) {
	usage, err := ReadUsage(strings.NewReader(estimateRowsIn(t, "USD", "501", december, january)))
	if err != nil {
		t.Fatal(err)
	}
	withheld := evaluate(t, Request{Usage: usage, Trust: Unverified, Config: config(usdBudget500)}).WithoutAmounts()
	if got := result(t, withheld, RuleInfrastructureBudget); got.LimitAmount != "" || got.LimitCurrency != "USD" {
		t.Errorf("withheld: %+v", got)
	}
}

// changeRowsIn are the rows of an estimate of one resource at amount in
// currency for December, whose description ends with the notes given.
func changeRowsIn(t *testing.T, currency, amount, notes string) string {
	t.Helper()
	rows := estimateRowsIn(t, currency, amount, december, january)
	noted := strings.Replace(rows, "aws_instance.web", "aws_instance.web; "+notes, 1)
	if noted == rows {
		t.Fatal("the row names no resource")
	}
	return noted
}

// TestTheInfrastructureIncreaseHoldsWhatTheChangeAdds holds the change of
// each estimate to policy.infrastructure_increase, whatever the estimate
// itself comes to: after minus before, over the parts priced on both sides,
// per currency, source and month. Only checked rows pass, and an estimate
// that states no cost before the change, or leaves resources out for another
// reason than that they do not change, never does.
func TestTheInfrastructureIncreaseHoldsWhatTheChangeAdds(t *testing.T) {
	adds := func(prior, change string) string { return "prior monthly cost " + prior + "; monthly change " + change }
	usd := func(notes string) string { return changeRowsIn(t, "USD", "5000", notes) }
	other := strings.Replace(usd(adds("4850", "150")), `"hcp-terraform"`, `"another-estimator"`, 1)
	part := func(prior, change string) string {
		return usd(adds(prior, change) + "; estimate of part of the resources")
	}
	unstated := strings.Replace(estimateRowsIn(t, "USD", "1", december, january), `"hcp-terraform"`, `"another-estimator"`, 1)
	for name, tc := range map[string]struct {
		rows, limit     string
		trust           Trust
		outcome, reason string
		increase        string
		unpriced        int
	}{
		"over by the least there is":              {usd(adds("4799", "200.000000000001")), "200", Unverified, Fail, ReasonOverLimit, "200.000000000001", 0},
		"at the limit, on rows the job wrote":     {usd(adds("4800", "200")), "200", Unverified, Unproven, ReasonUnverifiedRows, "200", 0},
		"at the limit, on checked rows":           {usd(adds("4800", "200")), "200", TokenVerified, Pass, ReasonWithinLimit, "200", 0},
		"takes cost off, under a limit of 0":      {usd(adds("5012", "-12")), "0", TokenVerified, Pass, ReasonWithinLimit, "-12", 0},
		"adds nothing, under a limit of 0":        {usd(adds("5000", "0")), "0", TokenVerified, Pass, ReasonWithinLimit, "0", 0},
		"adds anything, under a limit of 0":       {usd(adds("4999.99", "0.01")), "0", Unverified, Fail, ReasonOverLimit, "0.01", 0},
		"one resource up, one down":               {usd(adds("0", "300")) + usd(adds("5250", "-250")), "200", TokenVerified, Pass, ReasonWithinLimit, "50", 0},
		"two estimators are not added":            {usd(adds("4850", "150")) + other, "200", TokenVerified, Pass, ReasonWithinLimit, "150", 0},
		"a part priced on one side":               {usd(adds("4700", "300") + "; change priced on one side 250; changed parts with no price 1"), "200", TokenVerified, Pass, ReasonWithinLimit, "50", 1},
		"over beside parts with no price":         {usd(adds("4700", "300") + "; changed parts with no price 4"), "200", Unverified, Fail, ReasonOverLimit, "300", 4},
		"only the resources that change":          {usd(adds("4850", "150") + "; estimate of the resources that change alone"), "200", TokenVerified, Pass, ReasonWithinLimit, "150", 0},
		"part of the resources":                   {part("4850", "150"), "200", TokenVerified, Unproven, ReasonPartOnly, "150", 0},
		"part of them, on rows the job wrote":     {part("4850", "150"), "200", Unverified, Unproven, ReasonPartOnly, "150", 0},
		"part of them, taking cost off":           {part("5012", "-12"), "0", TokenVerified, Unproven, ReasonPartOnly, "-12", 0},
		"part of them, over by itself":            {part("4700", "300"), "200", Unverified, Fail, ReasonOverLimit, "300", 0},
		"part of them, beside every resource":     {part("4900", "100") + other, "200", TokenVerified, Unproven, ReasonPartOnly, "150", 0},
		"part of them, beside no cost before":     {part("4900", "100") + unstated, "200", TokenVerified, Unproven, ReasonNoPriorCost, "100", 0},
		"part of them, beside another currency":   {part("4900", "100") + changeRowsIn(t, "EUR", "1", adds("1", "0")), "200", TokenVerified, Unproven, ReasonOtherCurrency, "100", 0},
		"no cost before the change":               {estimateRowsIn(t, "USD", "5000", december, january), "200", TokenVerified, Unproven, ReasonNoPriorCost, "", 0},
		"one row of an estimate states no change": {usd(adds("4700", "300")) + estimateRowsIn(t, "USD", "1", december, january), "200", TokenVerified, Unproven, ReasonNoPriorCost, "", 0},
		"in another currency":                     {changeRowsIn(t, "EUR", "5000", adds("0", "5000")), "200", TokenVerified, Unproven, ReasonOtherCurrency, "", 0},
		"over beside another currency":            {usd(adds("4700", "300")) + changeRowsIn(t, "EUR", "1", adds("1", "0")), "200", Unverified, Fail, ReasonOverLimit, "300", 0},
		"no estimate":                             {"", "200", TokenVerified, Unproven, ReasonNoEstimate, "", 0},
		"for a week":                              {strings.ReplaceAll(usd(adds("0", "5000")), january, "2026-12-08T00:00:00Z"), "200", TokenVerified, Unproven, ReasonOtherPeriod, "", 0},
	} {
		t.Run(name, func(t *testing.T) {
			usage, err := ReadUsage(strings.NewReader(tc.rows))
			if err != nil {
				t.Fatal(err)
			}
			settings := "policy:\n  infrastructure_increase:\n    amount: \"" + tc.limit + "\"\n    currency: USD\n"
			got := result(t, evaluate(t, Request{Usage: usage, Trust: tc.trust, Config: config(settings + "  enforce: true\n")}), RuleInfrastructureIncrease)
			want := Result{Rule: RuleInfrastructureIncrease, Outcome: tc.outcome, Reason: tc.reason, LimitAmount: tc.limit, LimitCurrency: "USD", IncreaseAmount: tc.increase, UnpricedChanges: tc.unpriced}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("concluded %+v, want %+v", got, want)
			}
			held := evaluate(t, Request{Usage: usage, Trust: tc.trust, Config: config(settings)})
			if got := result(t, held, RuleInfrastructureIncrease); (got.Outcome == Warn && got.HeldByWarnOnly) != (tc.outcome == Fail) {
				t.Errorf("in the warn-only period: %+v", got)
			}
			if got := result(t, held.WithoutAmounts(), RuleInfrastructureIncrease); got.LimitAmount != "" || got.IncreaseAmount != "" || got.LimitCurrency != "USD" || got.UnpricedChanges != tc.unpriced {
				t.Errorf("withheld: %+v", got)
			}
		})
	}
}

// TestTheTwoInfrastructureRulesStandTogether holds one estimate to a budget it
// is within and to an increase it is over: each rule gives its own result.
func TestTheTwoInfrastructureRulesStandTogether(t *testing.T) {
	usage, err := ReadUsage(strings.NewReader(changeRowsIn(t, "USD", "400", "prior monthly cost 100; monthly change 300")))
	if err != nil {
		t.Fatal(err)
	}
	verdict := evaluate(t, Request{Usage: usage, Trust: Unverified, Config: config(usdBudget500 + "  infrastructure_increase:\n    amount: 200\n    currency: USD\n")})
	budget, increase := result(t, verdict, RuleInfrastructureBudget), result(t, verdict, RuleInfrastructureIncrease)
	if budget.Reason != ReasonUnverifiedRows || budget.IncreaseAmount != "" || increase.Outcome != Fail || increase.LimitAmount != "200" || verdict.Conclusion != Failure {
		t.Errorf("the budget %+v, the increase %+v, the check %s", budget, increase, verdict.Conclusion)
	}
}

// TestABudgetIsNotHeldByPartOfTheResources holds an estimate that leaves
// resources out to a budget: one of a change set, and one of a plan made with
// a target. Over it by themselves the resources fail it. Up to it, on checked
// rows too, they never pass it, alone or beside an estimate of every
// resource. In another currency or for a week that reason comes first.
func TestABudgetIsNotHeldByPartOfTheResources(t *testing.T) {
	const january, week = "2027-01-01T00:00:00Z", "2026-12-08T00:00:00Z"
	const theChanges, aPart = "estimate of the resources that change alone", "estimate of part of the resources"
	of := func(note, currency, cost string) string {
		return changeRowsIn(t, currency, cost, "prior monthly cost 0; monthly change "+cost+"; "+note)
	}
	whole := strings.ReplaceAll(changeRowsIn(t, "USD", "2", "prior monthly cost 0; monthly change 2"), `"hcp-terraform"`, `"another-estimator"`)
	for note, reason := range map[string]string{theChanges: ReasonChangesOnly, aPart: ReasonPartOnly} {
		for name, tc := range map[string]struct {
			rows            string
			trust           Trust
			outcome, reason string
		}{
			"over the budget":                {of(note, "USD", "500.01"), Unverified, Fail, ReasonOverLimit},
			"at the budget":                  {of(note, "USD", "500"), TokenVerified, Unproven, reason},
			"on rows the job wrote":          {of(note, "USD", "1"), Unverified, Unproven, reason},
			"beside one of every resource":   {of(note, "USD", "1") + whole, TokenVerified, Unproven, reason},
			"beside one in another currency": {of(note, "USD", "1") + of(note, "EUR", "900"), TokenVerified, Unproven, ReasonOtherCurrency},
			"for a week":                     {strings.ReplaceAll(of(note, "USD", "1"), january, week), TokenVerified, Unproven, ReasonOtherPeriod},
		} {
			if got := budgetResult(t, tc.rows, tc.trust); got.Outcome != tc.outcome || got.Reason != tc.reason {
				t.Errorf("%s, %s: concluded %+v, want %s for %s", note, name, got, tc.outcome, tc.reason)
			}
		}
	}
	both := of(theChanges, "USD", "1") + strings.ReplaceAll(of(aPart, "USD", "1"), `"hcp-terraform"`, `"another-estimator"`)
	if got := budgetResult(t, both, TokenVerified); got.Outcome != Unproven || got.Reason != ReasonChangesOnly {
		t.Errorf("one of each: concluded %+v", got)
	}
}

// budgetResult holds rows to a budget of USD 500.
func budgetResult(t *testing.T, rows string, trust Trust) Result {
	t.Helper()
	usage, err := ReadUsage(strings.NewReader(rows))
	if err != nil {
		t.Fatal(err)
	}
	return result(t, evaluate(t, Request{Usage: usage, Trust: trust, Config: config(usdBudget500 + "  enforce: true\n")}), RuleInfrastructureBudget)
}
