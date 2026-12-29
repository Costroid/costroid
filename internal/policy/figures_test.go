package policy

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/decimal"
)

// TestHoldingPricesARowAtItsOwnTierRegionAndDay holds rows a run priced as one
// model to the one the base states. Each want is the public price a million of
// the stated model, at the row's own tier, context tier, region and day, times
// the row's million tokens.
func TestHoldingPricesARowAtItsOwnTierRegionAndDay(t *testing.T) {
	prices, err := heldCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name            string
		as, class, id   string
		tier, region    string
		day, basis      string
		priceAs         string
		want, effective string
		noted           string
	}{
		{name: "the batch tier its price id names", as: "anthropic/claude-haiku-5-5", class: "output", id: "anthropic:claude-haiku-5-5:global:batch:to-100000:output",
			priceAs: "anthropic/claude-sonnet-5", want: "5", effective: "5"},
		{name: "the batch tier its column names", as: "anthropic/claude-haiku-5-5", class: "output", id: "anthropic:fallback:output", tier: "batch",
			priceAs: "anthropic/claude-sonnet-5", want: "5", effective: "5"},
		{name: "a column before a price id", as: "anthropic/claude-haiku-5-5", class: "output", id: "anthropic:claude-haiku-5-5:global:batch:to-100000:output", tier: "standard",
			priceAs: "anthropic/claude-sonnet-5", want: "10", effective: "10"},
		{name: "a subscription's row costs nothing effective", as: "anthropic/claude-haiku-5-5", class: "input_uncached", id: "anthropic:claude-haiku-5-5:global:standard:to-100000:input_uncached", basis: "list_equivalent",
			priceAs: "anthropic/claude-sonnet-5", want: "2", effective: "0"},
		// 25 times 1.1 for the US.
		{name: "the region served", as: "anthropic/claude-haiku-5-5", class: "output", id: "anthropic:claude-haiku-5-5:us:standard:to-100000:output", region: "us",
			priceAs: "anthropic/claude-opus-4-8", want: "27.5", effective: "27.5", noted: "list price times 1.1 for data residency in us"},
		{name: "the lower context tier", as: "openai/gpt-5.6-luna", class: "output", id: "openai:gpt-5.6-luna:global:standard:to-272000:output", day: "2026-11-25",
			priceAs: "openai/gpt-5.6-sol", want: "20", effective: "20"},
		{name: "the upper context tier", as: "openai/gpt-5.6-luna", class: "output", id: "openai:gpt-5.6-luna:global:standard:over-272000:output", day: "2026-11-25",
			priceAs: "openai/gpt-5.6-sol", want: "30", effective: "30"},
		{name: "a price id of another model states no context tier, so the upper one", as: "openai/gpt-5.6-luna", class: "output", id: "openai:gpt-5.4:global:standard:to-272000:output", day: "2026-11-25",
			priceAs: "openai/gpt-5.6-sol", want: "30", effective: "30"},
		{name: "a price id of another class states none either", as: "openai/gpt-5.6-luna", class: "output", id: "openai:gpt-5.6-luna:global:standard:to-272000:cache_read", day: "2026-11-25",
			priceAs: "openai/gpt-5.6-sol", want: "30", effective: "30"},
		{name: "a price id of another provider states none either", as: "openai/gpt-5.6-luna", class: "output", id: "github-copilot:gpt-5.6-luna:global:standard:to-272000:output", day: "2026-11-25",
			priceAs: "openai/gpt-5.6-sol", want: "30", effective: "30"},
		// The price id of a changed price ends in the day it holds from.
		{name: "the lower context tier of a dated price", as: "openai/gpt-5.6-sol", class: "output", id: "openai:gpt-5.6-sol:global:standard:to-272000:output:from-2026-12-01", day: "2026-12-24",
			priceAs: "openai/gpt-5.6-luna", want: "1.2", effective: "1.2"},
		{name: "the upper context tier of a dated price", as: "openai/gpt-5.6-sol", class: "output", id: "openai:gpt-5.6-sol:global:batch:over-272000:output:from-2026-12-01", day: "2026-12-24",
			priceAs: "openai/gpt-5.6-luna", want: "0.9", effective: "0.9"},
	} {
		t.Run(c.name, func(t *testing.T) {
			names, problems := prices.Names([]catalog.Entry{{Name: "corp-model", PriceAs: c.priceAs}})
			if len(problems) != 0 {
				t.Fatal(problems)
			}
			day, basis := c.day, c.basis
			if day == "" {
				day = "2026-12-24"
			}
			if basis == "" {
				basis = "measured"
			}
			row := map[string]any{
				"BillingCurrency": "USD", "ChargePeriodStart": day + "T00:00:00Z", "ConsumedQuantity": "1000000", "ChargeDescription": "corp-model " + c.class + " tokens; list price times 3 for a test; kept",
				"SkuId": c.as + "/" + c.class, "SkuPriceId": c.id, "ListCost": "999",
				"Tags": map[string]string{"costroid/agent": "codex", "costroid/model": "corp-model", "costroid/cost_basis": basis},
			}
			if c.tier != "" {
				row["x_CostroidServiceTier"] = c.tier
			}
			if c.region != "" {
				row["RegionId"] = c.region
			}
			line, err := json.Marshal(row)
			if err != nil {
				t.Fatal(err)
			}
			held, found, err := HoldRows(line, names, heldCatalog)
			if err != nil {
				t.Fatal(err)
			}
			var got struct{ ListCost, ContractedCost, EffectiveCost, ListUnitPrice, ChargeDescription string }
			if err := json.Unmarshal(held, &got); err != nil {
				t.Fatal(err)
			}
			if got.ListCost != c.want || got.ContractedCost != c.want || got.ListUnitPrice != c.want || got.EffectiveCost != c.effective || found.Unpriced != 0 {
				t.Errorf("list %s, contracted %s, effective %s at %s, %d unpriced; want %s and %s", got.ListCost, got.ContractedCost, got.EffectiveCost, got.ListUnitPrice, found.Unpriced, c.want, c.effective)
			}
			if !strings.Contains(got.ChargeDescription, c.noted) || strings.Contains(got.ChargeDescription, "times 3") || !strings.HasSuffix(got.ChargeDescription, "; kept") {
				t.Errorf("described as %q", got.ChargeDescription)
			}
		})
	}
}

// TestHoldingCountsWhatItCannotPrice counts each row whose start or count
// cannot be read, and leaves it as the run priced it.
func TestHoldingCountsWhatItCannotPrice(t *testing.T) {
	prices, err := heldCatalog()
	if err != nil {
		t.Fatal(err)
	}
	names, _ := prices.Names([]catalog.Entry{{Name: "corp-model", PriceAs: "anthropic/claude-sonnet-5"}})
	row := func(start, count string) string {
		return fmt.Sprintf(`{"ChargePeriodStart":%q,"ConsumedQuantity":%q,"SkuId":"anthropic/another/output","Tags":{"costroid/agent":"codex","costroid/model":"corp-model","costroid/cost_basis":"measured"}}`, start, count)
	}
	file := strings.Join([]string{row("yesterday", "1"), row("2026-12-24T00:00:00Z", "many"), row("2026-12-24T00:00:00Z", "1")}, "\n")
	held, found, err := HoldRows([]byte(file), names, heldCatalog)
	if err != nil {
		t.Fatal(err)
	}
	before, after := strings.Split(file, "\n"), strings.Split(string(held), "\n")
	if found.Unpriced != 2 || after[0] != before[0] || after[1] != before[1] || after[2] == before[2] {
		t.Errorf("%d rows unpriced, want 2:\n%s", found.Unpriced, held)
	}
}

// TestADemotionIsKeptOnlyWhenItMoved keeps nothing for a verdict that leaves
// the demotion as it was, and keeps each part of it that moved. What a ledger
// hands back demotes by its own record.
func TestADemotionIsKeptOnlyWhenItMoved(t *testing.T) {
	limit := decimal.MustParse("5")
	at := func(days int) time.Time { return demotionStart.Add(time.Duration(days) * 24 * time.Hour) }
	stands := Demotion{Limit: limit, Rearmed: at(-3), From: at(0), Crossed: ledgerOverrides(10, 3, 2)}
	if !stands.same(stands) {
		t.Error("a demotion differs from itself")
	}
	for name, move := range map[string]func(*Demotion){
		"the limit":     func(d *Demotion) { d.Limit = decimal.MustParse("6") },
		"the window":    func(d *Demotion) { d.Rearmed = at(-2) },
		"the term":      func(d *Demotion) { d.From = at(1) },
		"off":           func(d *Demotion) { d.Off = true },
		"the failures":  func(d *Demotion) { d.Crossed.Failing = 11 },
		"the approvals": func(d *Demotion) { d.Crossed.Approved = 4 },
		"the approvers": func(d *Demotion) { d.Crossed.Approvers = 3 },
	} {
		moved := stands
		move(&moved)
		if stands.same(moved) || moved.same(stands) {
			t.Errorf("a demotion whose %s moved stands alike", name)
		}
	}

	record := newMemoryRecord(emptySinceRearmed)
	record.kept[RulePullRequestBudget] = stands
	got, err := standing(context.Background(), record, RulePullRequestBudget, limit, true, true, at(10))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Demoted(at(10)) || got.Demoted(at(30)) || record.reads != 1 {
		t.Errorf("a kept demotion stands as %+v after %d reads; want it demoted for its 30 days and not kept again", got, record.reads)
	}
	// A rule that did not fail reads no window, and one with demotion off
	// reads none either.
	asked := len(record.asked)
	for _, c := range []struct{ on, failed bool }{{true, false}, {false, true}} {
		if _, err := standing(context.Background(), record, RulePullRequestBudget, limit, c.on, c.failed, at(10)); err != nil {
			t.Fatal(err)
		}
	}
	if len(record.asked) != asked {
		t.Errorf("%d windows were read, want none", len(record.asked)-asked)
	}
}

// TestABaselineIsAnAmountALedgerHolds takes amounts up to 26 digits and 12
// places, and a lifetime from zero up.
func TestABaselineIsAnAmountALedgerHolds(t *testing.T) {
	below := decimal.Decimal{}.Sub(decimal.MustParse("0.01"))
	for text, held := range map[string]bool{"0": true, "99999999999999999999999999.999999999999": true, "100000000000000000000000000": false, "0.0000000000001": false} {
		if got := Holdable(decimal.MustParse(text)); got != held {
			t.Errorf("%s is held: %t, want %t", text, got, held)
		}
	}
	good := decimal.MustParse("1")
	for _, c := range []struct {
		baseline *Baseline
		used     bool
	}{{nil, false}, {&Baseline{MedianUSD: good, P95USD: good}, true}, {&Baseline{MedianUSD: below, P95USD: good}, false}, {&Baseline{MedianUSD: good, P95USD: below}, false}} {
		if got := usable(c.baseline); got != c.used {
			t.Errorf("%+v is usable: %t, want %t", c.baseline, got, c.used)
		}
	}
	if lifetimeInput(&Lifetime{USD: below}, Usage{}) != nil || lifetimeInput(nil, Usage{}) != nil || lifetimeInput(&Lifetime{}, Usage{}) == nil {
		t.Error("a lifetime below zero is none, and one of zero is one")
	}
}
