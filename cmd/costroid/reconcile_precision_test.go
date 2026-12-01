package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A small Haiku 5.5 day, written for these tests: 7 uncached input tokens,
// 1260 cache reads, 3002 five-minute cache writes and 412 output tokens,
// 0.00059455 USD at list. Its cost report states cents exactly, or rounded
// to 0.0001 cents with the last two places zero, as Anthropic's report reads
// from 2026-11-23.
var smallDayLines = []struct {
	class, tokenType, list, exact, rounded string
	tokens                                 int
}{
	{"input_uncached", "uncached_input_tokens", "0.0000007", "0.000070", "0.000100", 7},
	{"cache_read", "cache_read_input_tokens", "0.0000126", "0.001260", "0.001300", 1260},
	{"cache_write_5m", "cache_creation.ephemeral_5m_input_tokens", "0.00037525", "0.037525", "0.037500", 3002},
	{"output", "output_tokens", "0.000206", "0.020600", "0.020600", 412},
}

const smallDayKey = "apikey_01ExampleCi"

// keepSmallDays writes the small day's rows and saved reports for each day,
// rounded where rounded names it, and returns the rows file and the reports'
// directory.
func keepSmallDays(t *testing.T, days []string, rounded map[string]bool) (string, string) {
	t.Helper()
	var rows strings.Builder
	var usage, costs []map[string]any
	for _, day := range days {
		group := map[string]any{"api_key_id": smallDayKey, "model": "claude-haiku-5-5", "service_tier": "standard", "inference_geo": "global", "speed": "standard"}
		counts := map[string]any{"cache_creation": map[string]int{"ephemeral_1h_input_tokens": 0, "ephemeral_5m_input_tokens": 3002}}
		for _, line := range smallDayLines {
			fmt.Fprintf(&rows, `{"BillingCurrency":"USD","ChargeDescription":"claude-haiku-5-5 tokens","ChargePeriodStart":"%sT07:12:00Z","ConsumedQuantity":"%d","ConsumedUnit":"Tokens","HostProviderName":"Anthropic","ListCost":"%s","ServiceProviderName":"Anthropic","SkuMeter":"%s","SkuPriceId":"anthropic:claude-haiku-5-5:global:standard:to-100000:%s","SubAccountId":"%s","Tags":{"costroid/cost_basis":"measured","costroid/model":"claude-haiku-5-5"},"x_CostroidRowId":"%s-%s"}`+"\n",
				day, line.tokens, line.list, line.class, line.class, smallDayKey, day, line.class)
			if line.class != "cache_write_5m" {
				counts[line.tokenType] = line.tokens
			}
			cents := line.exact
			if rounded[day] {
				cents = line.rounded
			}
			split := map[string]any{"cost_type": "tokens", "token_type": line.tokenType}
			for key, value := range group {
				split[key] = value
			}
			costs = append(costs, map[string]any{"starting_at": day + "T00:00:00Z", "group": split, "cost": map[string]any{"currency": "USD", "amount": cents, "list_amount": cents}})
		}
		usage = append(usage, map[string]any{"starting_at": day + "T00:00:00Z", "group": group, "usage": counts})
	}
	reports := t.TempDir()
	for name, data := range map[string][]map[string]any{"anthropic-usage.json": usage, "anthropic-cost.json": costs} {
		page, err := json.Marshal(map[string]any{"data": data, "has_more": false, "next_page": nil, "data_refreshed_at": "2026-11-26T08:00:00Z"})
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(reports, name), string(page))
	}
	path := filepath.Join(t.TempDir(), "rows.jsonl")
	if err := os.WriteFile(path, []byte(rows.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path, reports
}

func reconcileSmallDays(t *testing.T, from, to string, rounded map[string]bool, extra ...string) (int, string, string) {
	t.Helper()
	rows, reports := keepSmallDays(t, daysOf(from, to), rounded)
	args := append([]string{"--rows", rows, "--from", from, "--to", to, "--reports", reports, "--as-of", "2026-11-27T00:00:00Z"}, extra...)
	return runReconcile(t, &replayDoer{t: t}, func(string) string { return "" }, args...)
}

func daysOf(from, to string) []string {
	if from == to {
		return []string{from}
	}
	return []string{from, to}
}

// comparedAt is the object's compared_at, as printed: the last field.
func comparedAt(t *testing.T, printed string) string {
	t.Helper()
	_, field, found := strings.Cut(printed, `,"compared_at":`)
	if !found {
		t.Fatalf("no compared_at in %s", printed)
	}
	return strings.TrimSuffix(field, "}\n")
}

// TestReconcileStatesWhatADayWasComparedAt prints the small day as JSON. A
// day compared at the digit the report writes is version 0.1, with no
// compared_at. A day compared at the report's rounding is version 0.2, and
// compared_at states the unit and how it was read; a range holding both
// states each. Every object is one the schema accepts.
func TestReconcileStatesWhatADayWasComparedAt(t *testing.T) {
	schema := objectSchema(t, "reconcile")
	code, written, stderr := reconcileSmallDays(t, "2026-11-24", "2026-11-24", nil, "--json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if object := oneObject(t, written, reconcileSchema); object["compared_at"] != nil {
		t.Errorf("a day at the written digit states compared_at: %s", written)
	}

	code, rounded, stderr := reconcileSmallDays(t, "2026-11-24", "2026-11-24", map[string]bool{"2026-11-24": true}, "--json")
	if code != 0 {
		t.Fatalf("exit %d on the rounded day: %s", code, stderr)
	}
	want := `[{"source":"anthropic","credential":"apikey_01ExampleCi","day":"2026-11-24","unit":"0.000001","read":"report_rounding"}]`
	oneObject(t, rounded, reconcileSchemaV02)
	if got := comparedAt(t, rounded); got != want {
		t.Errorf("compared_at reads %s, want %s", got, want)
	}

	_, both, _ := reconcileSmallDays(t, "2026-11-22", "2026-11-23", map[string]bool{"2026-11-23": true}, "--json")
	want = `[{"source":"anthropic","credential":"apikey_01ExampleCi","day":"2026-11-22","unit":"0.00000001","read":"written_digit"},{"source":"anthropic","credential":"apikey_01ExampleCi","day":"2026-11-23","unit":"0.000001","read":"report_rounding"}]`
	oneObject(t, both, reconcileSchemaV02)
	if got := comparedAt(t, both); got != want {
		t.Errorf("compared_at over two days reads %s, want %s", got, want)
	}

	for _, object := range []string{written, rounded, both} {
		if err := validObject(schema, object); err != nil {
			t.Errorf("the schema rejects what reconcile prints: %v\n%s", err, object)
		}
	}
	for name, forged := range map[string]string{
		"0.1 with compared_at":          strings.Replace(rounded, reconcileSchemaV02, reconcileSchema, 1),
		"0.2 with no compared_at":       strings.Replace(written, reconcileSchema, reconcileSchemaV02, 1),
		"0.2 with no day at a rounding": strings.ReplaceAll(rounded, `"report_rounding"`, `"written_digit"`),
	} {
		if validObject(schema, forged) == nil {
			t.Errorf("the schema accepts %s", name)
		}
	}
}

// TestAClassInsideTheRoundingSaysWhyBesideItsMark reads the rounded day where
// a person reads it. The day matches and reconcile exits 0, two classes read
// within false, and each line that shows that mark says the difference is
// inside the report's rounding.
func TestAClassInsideTheRoundingSaysWhyBesideItsMark(t *testing.T) {
	rounded := map[string]bool{"2026-11-24": true}
	code, table, stderr := reconcileSmallDays(t, "2026-11-24", "2026-11-24", rounded)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, class := range []string{"input_uncached", "cache_read"} {
		if !strings.Contains(table, "outside 1%, inside the report's rounding of USD 0.000001 a line") || !strings.Contains(table, class+" list dollars differ from the cost report's by ") {
			t.Errorf("the table shows %s outside 1%% without saying why:\n%s", class, table)
		}
	}
	_, object, _ := reconcileSmallDays(t, "2026-11-24", "2026-11-24", rounded, "--json")
	var printed struct {
		Rows []struct {
			State   string   `json:"state"`
			Notes   []string `json:"notes"`
			Dollars struct {
				Classes []struct {
					Class  string `json:"class"`
					Within bool   `json:"within"`
				} `json:"classes"`
			} `json:"dollars"`
		} `json:"rows"`
	}
	if err := json.Unmarshal([]byte(object), &printed); err != nil || len(printed.Rows) != 1 || printed.Rows[0].State != "matched" {
		t.Fatalf("one matched row, want: %v\n%s", err, object)
	}
	row := printed.Rows[0]
	for _, class := range row.Dollars.Classes {
		if class.Within {
			continue
		}
		said := class.Class + " list dollars differ from the cost report's by "
		if !strings.Contains(strings.Join(row.Notes, "\n"), said) || !strings.Contains(strings.Join(row.Notes, "\n"), "the difference is inside the report's rounding of USD 0.000001 a line") {
			t.Errorf("--json reads %s within false on a matched row with no note that says why: %q", class.Class, row.Notes)
		}
	}
}

// TestTheReconcileExamplesHoldTheSchema holds each example object beside the
// schema to it: the accepted ones pass, and the rejected ones do not.
func TestTheReconcileExamplesHoldTheSchema(t *testing.T) {
	schema := objectSchema(t, "reconcile")
	examples, err := filepath.Glob(filepath.Join(objectsDir, "reconcile", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	accepted, rejected := 0, 0
	for _, path := range examples {
		err := validObject(schema, readFile(t, path))
		switch base := filepath.Base(path); {
		case strings.HasPrefix(base, "accepted-"):
			accepted++
			if err != nil {
				t.Errorf("%s is rejected: %v", path, err)
			}
		case strings.HasPrefix(base, "rejected-"):
			rejected++
			if err == nil {
				t.Errorf("%s is accepted", path)
			}
		default:
			t.Errorf("%s is named neither accepted nor rejected", path)
		}
	}
	if accepted < 2 || rejected < 3 {
		t.Errorf("%d accepted and %d rejected examples, which is too few to hold the schema", accepted, rejected)
	}
}
