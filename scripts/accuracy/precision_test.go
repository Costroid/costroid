package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/focus"
)

// smallModel is priced on the catalog at two context tiers, so each row names
// the tier it was priced at.
const smallModel = "claude-haiku-5-5"

// smallLine is one token class of a small day, written for these tests: its
// tokens, its list cost and its line on the cost report.
type smallLine struct {
	class     focus.TokenClass
	tokenType string
	tokens    int64
	list      string
}

// A small day costs 0.00059455 USD at list: 7 uncached input tokens at 0.1
// per million, 1260 cache reads at 0.01, 3002 five-minute cache writes at
// 0.125 and 412 output tokens at 0.5.
var smallLines = []smallLine{
	{focus.InputUncached, "uncached_input_tokens", 7, "0.0000007"},
	{focus.CacheRead, "cache_read_input_tokens", 1260, "0.0000126"},
	{focus.CacheWrite5m, "cache_creation.ephemeral_5m_input_tokens", 3002, "0.00037525"},
	{focus.Output, "output_tokens", 412, "0.000206"},
}

// The small day's cost report in cents: exactly, written to six places, and
// rounded to 0.0001 cents with the last two places zero, as Anthropic's report
// reads from 2026-11-23.
var (
	exactCents   = map[focus.TokenClass]string{focus.InputUncached: "0.000070", focus.CacheRead: "0.001260", focus.CacheWrite5m: "0.037525", focus.Output: "0.020600"}
	roundedCents = map[focus.TokenClass]string{focus.InputUncached: "0.000100", focus.CacheRead: "0.001300", focus.CacheWrite5m: "0.037500", focus.Output: "0.020600"}
)

// smallDay is one small day on date, its cost report stating cents.
type smallDay struct {
	date  string
	cents map[focus.TokenClass]string
}

// changed is the day with one line of its cost report stating other cents.
func (d smallDay) changed(class focus.TokenClass, cents string) smallDay {
	lines := map[focus.TokenClass]string{}
	for each, amount := range d.cents {
		lines[each] = amount
	}
	lines[class] = cents
	return smallDay{date: d.date, cents: lines}
}

func (d smallDay) at(days int, clock string) string {
	at, err := time.Parse(dayLayout, d.date)
	if err != nil {
		panic(err)
	}
	return at.AddDate(0, 0, days).Format(dayLayout) + "T" + clock + "Z"
}

func (d smallDay) rows(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	for _, line := range smallLines {
		row, err := json.Marshal(map[string]any{
			"BillingCurrency":          "USD",
			"ChargeDescription":        smallModel + " " + string(line.class) + " tokens",
			"ChargePeriodStart":        d.at(0, "07:12:00"),
			"ConsumedQuantity":         fmt.Sprint(line.tokens),
			"ConsumedUnit":             "Tokens",
			"HostProviderName":         "Anthropic",
			"ListCost":                 line.list,
			"RegionId":                 "global",
			"ServiceProviderName":      "Anthropic",
			"SkuMeter":                 line.class,
			"SkuPriceId":               "anthropic:" + smallModel + ":global:standard:to-100000:" + string(line.class),
			"SubAccountId":             credential,
			"x_CostroidCatalogVersion": "0.4.3",
			"x_CostroidRowId":          d.date + "-small-" + string(line.class),
			"x_CostroidServiceTier":    "standard",
			"Tags": map[string]string{
				focus.TagAgent:        "claude-code",
				focus.TagAgentVersion: "2.1.316",
				focus.TagCostBasis:    string(focus.Measured),
				focus.TagModel:        smallModel,
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		out.Write(append(row, '\n'))
	}
	return out.Bytes()
}

// report is one page of a report, as the provider answers it, with one
// record per line.
func (d smallDay) report(t *testing.T, records []map[string]any) []byte {
	t.Helper()
	page, err := json.Marshal(map[string]any{"x_synthetic": syntheticNote, "data": records, "has_more": false, "next_page": nil, "data_refreshed_at": d.at(1, "08:00:00")})
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func (d smallDay) group() map[string]any {
	return map[string]any{"api_key_id": credential, "model": smallModel, "service_tier": "standard", "inference_geo": "global", "speed": "standard"}
}

func (d smallDay) usageReport(t *testing.T) []byte {
	usage := map[string]any{}
	writes := map[string]int64{"ephemeral_1h_input_tokens": 0}
	for _, line := range smallLines {
		if line.class == focus.CacheWrite5m {
			writes["ephemeral_5m_input_tokens"] = line.tokens
			continue
		}
		usage[line.tokenType] = line.tokens
	}
	usage["cache_creation"] = writes
	return d.report(t, []map[string]any{{"starting_at": d.at(0, "00:00:00"), "ending_at": d.at(1, "00:00:00"), "group": d.group(), "usage": usage}})
}

func (d smallDay) costReport(t *testing.T) []byte {
	var records []map[string]any
	for _, line := range smallLines {
		group := d.group()
		group["cost_type"], group["token_type"] = "tokens", line.tokenType
		cents := d.cents[line.class]
		records = append(records, map[string]any{"starting_at": d.at(0, "00:00:00"), "ending_at": d.at(1, "00:00:00"), "group": group, "cost": map[string]any{"currency": "USD", "amount": cents, "list_amount": cents}})
	}
	return d.report(t, records)
}

// keepSmall saves the day through -save, as the workflow does, two days
// after it.
func keepSmall(t *testing.T, d smallDay) string {
	t.Helper()
	inputs := t.TempDir()
	rows := filepath.Join(t.TempDir(), "rows.jsonl")
	if err := os.WriteFile(rows, d.rows(t), 0o644); err != nil {
		t.Fatal(err)
	}
	client := doerFunc(func(request *http.Request) (*http.Response, error) {
		body := d.usageReport(t)
		if request.URL.Path == "/v1/organizations/analytics/cost" {
			body = d.costReport(t)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})
	saved := func() time.Time {
		at, err := time.Parse(time.RFC3339, d.at(2, "06:31:00"))
		if err != nil {
			panic(err)
		}
		return at
	}
	outside := world{getenv: func(name string) string {
		if name == "ANTHROPIC_ADMIN_KEY" {
			return adminKey
		}
		return ""
	}, client: client, now: saved}
	args := []string{"-save", filepath.Join(inputs, d.date), "-day", d.date, "-rows", rows, "-writer", shipped}
	if got := runAccuracy(t, outside, args...); got.code != 0 {
		t.Fatalf("-save exited %d: %s", got.code, got.stderr)
	}
	return inputs
}

// smallDayLine reads the page's line of a small day kept alone, and the exit
// code of -check over it.
func smallDayLine(t *testing.T, d smallDay) (string, int) {
	t.Helper()
	page, got := writeAndCheck(t, keepSmall(t, d), 1)
	return dayLine(t, page, d.date), got.code
}

// unroundedLine is the line the page printed for the small day written
// exactly on 2026-11-24, before a rounded report was compared at its
// precision: the build of this page before that change wrote these bytes from
// the same inputs.
const unroundedLine = "| 2026-11-24 | anthropic | claude-code 2.1.316, Costroid 1.0.0-alpha.3 | 0.4.3 | 0.00059455 USD | input_uncached 7 / 7 (0.00%); cache_read 1260 / 1260 (0.00%); cache_write_5m 3002 / 3002 (0.00%); output 412 / 412 (0.00%) | 0.00059455 / 0.00059455 (0.00%); input_uncached 0.0000007 / 0.0000007 (0.00%); cache_read 0.0000126 / 0.0000126 (0.00%); cache_write_5m 0.00037525 / 0.00037525 (0.00%); output 0.000206 / 0.000206 (0.00%) | 0 | none | pass | `4e9abc51691f1cb1d65a91e779619c749ecdf3f6e41574e5e795787df5534ead` |"

// TestARoundedReportPassesAtItsPrecision keeps the same small day in both
// forms. Written exactly, it passes, and its line is the bytes the page
// printed before. Rounded to USD 0.000001, it passes at that precision, and
// its line says so: the two classes the rounding moves past 1% each name it,
// and the line names the precision the day was compared at.
func TestARoundedReportPassesAtItsPrecision(t *testing.T) {
	exact, code := smallDayLine(t, smallDay{date: "2026-11-24", cents: exactCents})
	if code != 0 || verdictOf(t, exact) != "pass" {
		t.Fatalf("-check exited %d on the small day written exactly: %s", code, exact)
	}
	if exact != unroundedLine {
		t.Errorf("the small day written exactly reads\n  %s\nwhere the page printed\n  %s", exact, unroundedLine)
	}

	rounded, code := smallDayLine(t, smallDay{date: "2026-11-24", cents: roundedCents})
	if code != 0 || verdictOf(t, rounded) != "pass" {
		t.Fatalf("-check exited %d on the small day rounded to USD 0.000001: %s", code, rounded)
	}
	for _, want := range []string{
		"| 0.00059455 / 0.000595 (0.08%); ",
		"input_uncached 0.0000007 / 0.000001 (30.00%, inside the report's rounding of USD 0.000001 a line)",
		"cache_read 0.0000126 / 0.000013 (3.08%, inside the report's rounding of USD 0.000001 a line)",
		"cache_write_5m 0.00037525 / 0.000375 (0.07%); ",
		"output 0.000206 / 0.000206 (0.00%); compared at USD 0.000001, the cost report's precision on this day |",
	} {
		if !strings.Contains(rounded, want) {
			t.Errorf("the rounded day's line does not state %q: %s", want, rounded)
		}
	}
}

// TestAPriceWrongByMoreThanTheRoundingFailsTheDayInBothForms bills output at
// 0.6 per million where the catalog says 0.5: 41 units of USD 0.000001.
func TestAPriceWrongByMoreThanTheRoundingFailsTheDayInBothForms(t *testing.T) {
	for form, d := range map[string]smallDay{
		"exact":   smallDay{date: "2026-11-24", cents: exactCents}.changed(focus.Output, "0.024720"),
		"rounded": smallDay{date: "2026-11-24", cents: roundedCents}.changed(focus.Output, "0.024700"),
	} {
		text, code := smallDayLine(t, d)
		if code != exitRefused || verdictOf(t, text) != failPrices+", "+failClassDollars {
			t.Errorf("%s: -check exited %d on output priced 20%% over the catalog: %s", form, code, text)
		}
	}
}

// TestAClassOneUnitOffFailsTheDayInBothForms states output one unit of the
// report's precision above the catalog's exact USD 0.000206. No rounding to
// that unit moves a figure by a whole unit, so the price differs from the
// catalog's and the day fails.
func TestAClassOneUnitOffFailsTheDayInBothForms(t *testing.T) {
	for form, d := range map[string]smallDay{
		"exact":   smallDay{date: "2026-11-24", cents: exactCents}.changed(focus.Output, "0.020601"),
		"rounded": smallDay{date: "2026-11-24", cents: roundedCents}.changed(focus.Output, "0.020700"),
	} {
		text, code := smallDayLine(t, d)
		if code != exitRefused || verdictOf(t, text) != failPrices {
			t.Errorf("%s: -check exited %d on output one unit over the catalog's: %s", form, code, text)
		}
	}
}
