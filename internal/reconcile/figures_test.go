package reconcile

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

// The batch sheet prices input at 1 and output at 5 a million: 0.1 and 0.25,
// and the two cache classes stay at 0.05 and 0.06. A ledger that already holds
// the batch prices has the bill's 0.46, so no cause is left to name. A tier
// counted from both sides would name one of -0.7.
func TestALedgerPricedAtTheServedTierLeavesNoTier(t *testing.T) {
	batch := []string{"0.1", "0.05", "0.06", "0.25"}
	rows := anthropicRows()
	for i := range rows {
		rows[i].list = batch[i]
		rows[i].skuPrice = strings.Replace(rows[i].skuPrice, ":standard:", ":batch:", 1)
	}
	got := only(t, pass(t, readRows(t, rows, ""), anthropicReplay(t, "usage-batch.json", "cost-batch.json"), settledNow))
	wantDollars(t, got, "0.46", "0.46", "0", "0", Within)
	wantCauses(t, got)
}

// The provider bills 0.81 on a day the ledger holds nothing of. That is a bill
// with no ledger beside it, and not a day without a bill.
func TestADayTheLedgerHoldsNothingOfIsStillBilled(t *testing.T) {
	ledger := readRows(t, anthropicRows(), "")
	clear(ledger.groups)
	ledger.crossings[account{SourceAnthropic, anthropicID}] = nil
	got := only(t, pass(t, ledger, anthropicReplay(t, "usage.json", "cost-at-list.json"), settledNow))
	if got.State != TokensMiss {
		t.Errorf("state %s, want a miss", got.State)
	}
	wantDollars(t, got, "0", "0.81", "0.81", "0", Outside)
	wantCauses(t, got, cause(CauseSharedKey, "0.81"))
}

// TestASpanJoinsOnlyTheDaysItsRunsTouch joins the days that runs past midnight
// link to each other, and leaves every other day to itself.
func TestASpanJoinsOnlyTheDaysItsRunsTouch(t *testing.T) {
	at := account{SourceAnthropic, anthropicID}
	ledger := &Ledger{crossings: map[account][]crossing{
		at: {{"2026-10-05", "2026-10-06"}, {"2026-10-11", "2026-10-12"}, {"2026-10-10", "2026-10-11"}},
	}}
	for day, want := range map[string][2]string{
		"2026-10-04": {"2026-10-04", "2026-10-04"},
		"2026-10-05": {"2026-10-05", "2026-10-06"},
		"2026-10-06": {"2026-10-05", "2026-10-06"},
		"2026-10-08": {"2026-10-08", "2026-10-08"},
		"2026-10-10": {"2026-10-10", "2026-10-12"},
		"2026-10-12": {"2026-10-10", "2026-10-12"},
		"2026-10-13": {"2026-10-13", "2026-10-13"},
	} {
		from, to := ledger.span(Key{SourceAnthropic, anthropicID, day})
		if from != want[0] || to != want[1] {
			t.Errorf("%s spans %s to %s, want %s to %s", day, from, to, want[0], want[1])
		}
	}
}

// TestDaysJoinedAreTheSumOfTheirRows totals two of three days: 100 and 40
// tokens, USD 0.2 and 0.08, two rows and three.
func TestDaysJoinedAreTheSumOfTheirRows(t *testing.T) {
	made := func(tokens, list string, rows int64, billed, assumed bool) *ledgerGroup {
		group := newLedgerGroup()
		group.tokens[focus.Output] = decimal.MustParse(tokens)
		group.classList[focus.Output] = decimal.MustParse(list)
		group.list, group.rows, group.billed, group.assumedLifetime = decimal.MustParse(list), rows, billed, assumed
		return group
	}
	key := func(day string) Key { return Key{SourceAnthropic, anthropicID, day} }
	ledger := &Ledger{groups: map[Key]*ledgerGroup{
		key("2026-10-14"): made("100", "0.2", 2, false, true),
		key("2026-10-15"): made("40", "0.08", 3, true, false),
		key("2026-10-17"): made("7", "0.01", 1, false, false),
	}}
	got := ledger.joined(SourceAnthropic, anthropicID, []string{"2026-10-14", "2026-10-15", "2026-10-16"})
	if got.tokens[focus.Output].String() != "140" || got.classList[focus.Output].String() != "0.28" || got.list.String() != "0.28" || got.rows != 5 {
		t.Errorf("tokens %s, class list %s, list %s, rows %d; want 140, 0.28, 0.28, 5", got.tokens[focus.Output], got.classList[focus.Output], got.list, got.rows)
	}
	if !got.billed || !got.assumedLifetime {
		t.Errorf("billed %t and lifetime assumed %t: one day of the two is each", got.billed, got.assumedLifetime)
	}
	if ledger.joined(SourceAnthropic, anthropicID, []string{"2026-10-17"}).billed {
		t.Error("a day of list-equivalent rows alone was billed")
	}
	if !ledger.joined(SourceAnthropic, anthropicID, []string{"2026-10-16"}).billed {
		t.Error("a day the ledger holds nothing of was not billed")
	}
}

// TestEveryFigureIsHeldToItsForm puts one figure past its form at a time: an
// amount of 31 places, one below zero where none can be, and a token count of
// 21 digits. Each is refused by the name of its field.
func TestEveryFigureIsHeldToItsForm(t *testing.T) {
	long := decimal.MustParse("0.1234567890123456789012345678901")
	many := decimal.MustParse("123456789012345678901")
	below := decimal.Decimal{}.Sub(decimal.FromInt(1))
	made := func() Row {
		return Row{
			Tokens: []TokenCheck{{}},
			Prices: []PriceCheck{{ImpliedUnitPrice: new(decimal.Decimal)}},
			Dollars: &DollarCheck{
				Classes: []ClassDollars{{}}, ProviderList: new(decimal.Decimal), Causes: []Cause{{}}, Rounding: &RoundingCheck{},
			},
		}
	}
	if refused := formOf(made()); refused != nil {
		t.Fatalf("a row of zeros was refused: %v", refused)
	}
	for field, figure := range map[string]struct {
		past decimal.Decimal
		at   func(*Row) *decimal.Decimal
	}{
		"tokens[0].ledger":             {below, func(r *Row) *decimal.Decimal { return &r.Tokens[0].Ledger }},
		"tokens[0].provider":           {many, func(r *Row) *decimal.Decimal { return &r.Tokens[0].Provider }},
		"tokens[0].delta":              {many, func(r *Row) *decimal.Decimal { return &r.Tokens[0].Delta }},
		"prices[0].tokens":             {many, func(r *Row) *decimal.Decimal { return &r.Prices[0].Tokens }},
		"prices[0].provider_list":      {long, func(r *Row) *decimal.Decimal { return &r.Prices[0].ProviderList }},
		"prices[0].implied_unit_price": {long, func(r *Row) *decimal.Decimal { return r.Prices[0].ImpliedUnitPrice }},
		"prices[0].catalog_unit_price": {below, func(r *Row) *decimal.Decimal { return &r.Prices[0].CatalogUnitPrice }},
		"dollars.classes[0].ledger":    {below, func(r *Row) *decimal.Decimal { return &r.Dollars.Classes[0].Ledger }},
		"dollars.classes[0].provider":  {long, func(r *Row) *decimal.Decimal { return &r.Dollars.Classes[0].Provider }},
		"dollars.classes[0].delta":     {long, func(r *Row) *decimal.Decimal { return &r.Dollars.Classes[0].Delta }},
		"dollars.ledger":               {below, func(r *Row) *decimal.Decimal { return &r.Dollars.Ledger }},
		"dollars.provider":             {long, func(r *Row) *decimal.Decimal { return &r.Dollars.Provider }},
		"dollars.provider_effective":   {long, func(r *Row) *decimal.Decimal { return &r.Dollars.ProviderEffective }},
		"dollars.provider_list":        {long, func(r *Row) *decimal.Decimal { return r.Dollars.ProviderList }},
		"dollars.other_cost":           {long, func(r *Row) *decimal.Decimal { return &r.Dollars.OtherCost }},
		"dollars.residual":             {long, func(r *Row) *decimal.Decimal { return &r.Dollars.Residual }},
		"dollars.causes[0].amount":     {long, func(r *Row) *decimal.Decimal { return &r.Dollars.Causes[0].Amount }},
		"dollars.unattributed":         {long, func(r *Row) *decimal.Decimal { return &r.Dollars.Unattributed }},
		"dollars.rounding.variance":    {long, func(r *Row) *decimal.Decimal { return &r.Dollars.Rounding.Variance }},
	} {
		row := made()
		*figure.at(&row) = figure.past
		if refused := formOf(row); refused == nil || refused.Field != field {
			t.Errorf("%s past its form reads %v", field, refused)
		}
	}
}

// TestAnyFinerFigureShowsAReportThatDidNotRound puts one digit past USD
// 0.000001 into each figure a row states from the report, on the first day the
// report rounds: that day keeps the written digit, USD 0.00000001.
func TestAnyFinerFigureShowsAReportThatDidNotRound(t *testing.T) {
	const firstRounded = "2026-11-23"
	made := func() Row {
		list := decimal.MustParse("0.81")
		return Row{
			Key:     Key{Source: SourceAnthropic, Day: firstRounded},
			Prices:  []PriceCheck{{ProviderList: decimal.MustParse("0.2")}},
			Dollars: &DollarCheck{Provider: list, ProviderEffective: list, ProviderList: &list, Classes: []ClassDollars{{Provider: decimal.MustParse("0.2")}}},
		}
	}
	placesOf := func(row Row) int { return row.Rounding().Precision.Places }
	if places := placesOf(made()); places != 6 {
		t.Errorf("a rounded row is compared at %d places, want 6", places)
	}
	before := made()
	before.Day = "2026-11-22"
	if places := placesOf(before); places != 8 {
		t.Errorf("the day before the report rounds is compared at %d places, want 8", places)
	}
	finer := decimal.MustParse("0.2000001")
	for name, change := range map[string]func(*Row){
		"a price's figure":   func(r *Row) { r.Prices[0].ProviderList = finer },
		"the amount":         func(r *Row) { r.Dollars.Provider = finer },
		"the effective cost": func(r *Row) { r.Dollars.ProviderEffective = finer },
		"the list cost":      func(r *Row) { r.Dollars.ProviderList = &finer },
		"the other cost":     func(r *Row) { r.Dollars.OtherCost = finer },
		"a class's figure":   func(r *Row) { r.Dollars.Classes[0].Provider = finer },
	} {
		row := made()
		change(&row)
		if places := placesOf(row); places != 8 {
			t.Errorf("%s at seven places is compared at %d, want 8", name, places)
		}
		line, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		if stored, err := StoredRounding(line); err != nil || stored.Precision.Places != 8 {
			t.Errorf("%s at seven places, read back from the row, is compared at %d (%v), want 8", name, stored.Precision.Places, err)
		}
	}
}

// Two lines rounded to USD 0.000001 each may sit up to 0.000002 off, and a
// class exactly that far off is not held by the rounding.
func TestAClassAtTheRoundingBoundIsNotHeld(t *testing.T) {
	for delta, held := range map[string]bool{"0.0000019": true, "0.000002": false} {
		row := Row{
			Key:    Key{Source: SourceAnthropic, Day: roundedDay},
			Prices: []PriceCheck{{Class: focus.Output}, {Class: focus.Output}, {Class: focus.CacheRead}},
			Dollars: &DollarCheck{Classes: []ClassDollars{
				{Class: focus.Output, Provider: decimal.MustParse("0.00001"), Delta: decimal.MustParse(delta)},
			}},
		}
		bound, within := row.Rounding().Within(focus.Output)
		if within != held || held && bound.String() != "0.000002" {
			t.Errorf("a difference of %s is held %t to %s, want %t", delta, within, bound, held)
		}
	}
}

// TestAPendingRowIsComparedAtNothing lists what each row was compared at: a
// rounded day at USD 0.000001, a day before it at 0.00000001, OpenAI at each
// figure's own last digit, and a pending day not at all.
func TestAPendingRowIsComparedAtNothing(t *testing.T) {
	rows := []Row{
		{Key: Key{Source: SourceAnthropic, Day: "2026-11-22"}, State: Matched},
		{Key: Key{Source: SourceAnthropic, Day: "2026-11-23"}, State: Pending},
		{Key: Key{Source: SourceOpenAI, Day: "2026-11-23"}, State: Matched},
	}
	said := func(compared []ComparedAt) []string {
		var lines []string
		for _, each := range compared {
			unit := "no unit"
			if each.Unit != nil {
				unit = each.Unit.String()
			}
			lines = append(lines, each.Source+" "+each.Day+" "+unit+" "+each.Read)
		}
		return lines
	}
	compared, rounded := ComparedAtOf(rows)
	want := []string{"anthropic 2026-11-22 0.00000001 written_digit", "openai 2026-11-23 no unit written_digit"}
	if got := said(compared); rounded || !slices.Equal(got, want) {
		t.Errorf("rounded %t, %q; want %q", rounded, got, want)
	}
	rows[1].State = Matched
	compared, rounded = ComparedAtOf(rows)
	want = slices.Insert(want, 1, "anthropic 2026-11-23 0.000001 report_rounding")
	if got := said(compared); !rounded || !slices.Equal(got, want) {
		t.Errorf("rounded %t, %q; want %q", rounded, got, want)
	}
}

// TestALineCountsTheTokensOfItsOwnTierAndRegion counts 100 standard tokens and
// 30 batch ones of one class, and 5 in the US: each line only its own, and a
// line that states no tier all 135.
func TestALineCountsTheTokensOfItsOwnTierAndRegion(t *testing.T) {
	used := func(model, tier, region string, tokens int64) Usage {
		return Usage{Model: model, Tier: tier, Region: region, Tokens: map[focus.TokenClass]decimal.Decimal{focus.Output: decimal.FromInt(tokens), focus.CacheRead: decimal.FromInt(9)}}
	}
	usage := []Usage{
		used(sonnet, "standard", "global", 60), used(sonnet, "standard", "global", 40),
		used(sonnet, "batch", "global", 30), used(sonnet, "standard", "us", 5), used("claude-opus-5", "standard", "global", 1000),
	}
	for _, c := range []struct {
		tier, region, tokens string
		served               int
	}{
		{"standard", "global", "100", 1}, {"batch", "global", "30", 1}, {"standard", "us", "5", 1}, {"", "", "135", 3}, {"batch", "us", "0", 0},
	} {
		tokens, served := servedTokens(usage, priceKey{model: sonnet, tier: c.tier, region: c.region, class: focus.Output})
		if tokens.String() != c.tokens || len(served) != c.served {
			t.Errorf("tier %q in %q: %s tokens at %d places, want %s at %d", c.tier, c.region, tokens, len(served), c.tokens, c.served)
		}
	}
}

// TestADayThatMatchesAloneJoinsNoOther keeps a day to itself where its own
// tokens match, though a run on it went past midnight, and though the day the
// run ended on is not reported in full yet.
func TestADayThatMatchesAloneJoinsNoOther(t *testing.T) {
	lines := runRows(t, day+"T23:50:00Z", nextDay+"T00:10:00Z")
	all := map[string]string{"uncached_input_tokens": "20.000000", "cache_creation.ephemeral_5m_input_tokens": "5.000000", "cache_read_input_tokens": "6.000000", "output_tokens": "50.000000"}
	reported := []reportedDay{{day, 100000, 20000, 300000, 50000, "81.000000"}}
	provider := anthropicReport(t, reported, map[string]map[string]string{day: all})
	got := only(t, passOver(t, lines, day, nextDay, provider, settledNow))
	if got.State != Matched || got.Span != nil || got.Dollars == nil || got.Dollars.Ledger.String() != "0.81" {
		t.Errorf("state %s, span %v, dollars %+v; want the day matched on its own", got.State, got.Span, got.Dollars)
	}

	lines = append(lines, runRows(t, nextDay+"T09:00:00Z", nextDay+"T09:05:00Z")...)
	early := time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)
	result := passOver(t, lines, day, nextDay, provider, early)
	if len(result.Rows) != 2 || result.Rows[0].State != Matched || result.Rows[1].State != Pending {
		t.Errorf("rows %+v; want %s matched and %s pending", result.Rows, day, nextDay)
	}
}

// TestADayOnEitherReportHasARow lists the ledger's days, a day the usage report
// alone holds and one the cost report alone does, and no other credential's.
func TestADayOnEitherReportHasARow(t *testing.T) {
	days, err := ParseRange("2026-10-10", "2026-10-13")
	if err != nil {
		t.Fatal(err)
	}
	key := func(day string) Key { return Key{SourceAnthropic, anthropicID, day} }
	compared := comparison{
		ledger: &Ledger{groups: map[Key]*ledgerGroup{key("2026-10-10"): newLedgerGroup(), {SourceOpenAI, openAIID, "2026-10-10"}: newLedgerGroup()}},
		report: Report{
			Source: SourceAnthropic,
			Usage:  []Usage{{Credential: anthropicID, Day: "2026-10-11"}, {Credential: "another", Day: "2026-10-11"}},
			Costs:  []Cost{{Credential: anthropicID, Day: "2026-10-12"}, {Credential: anthropicID, Day: "2026-10-14"}},
		},
		options: Options{Range: days},
		named:   []string{anthropicID},
	}
	got := compared.keys()
	slices.SortFunc(got, compareKeys)
	if want := []Key{key("2026-10-10"), key("2026-10-11"), key("2026-10-12")}; !slices.Equal(got, want) {
		t.Errorf("days %+v, want %+v", got, want)
	}
}
