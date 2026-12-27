package copilot_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

// addCount adds n to a count of l, which may not hold it yet.
func addCount(t *testing.T, l line, key string, n int64) {
	t.Helper()
	var held int64
	if _, ok := l[key]; ok {
		held = count(t, l, key)
	}
	l[key] = json.Number(strconv.FormatInt(held+n, 10))
}

// renameRecord gives usage record index the model named, with no word of who
// served it, and moves its counts in session.shutdown from the recorded
// model's totals to that model's, so the file still agrees with its own
// totals. It returns the record's usage.
func renameRecord(t *testing.T, events []line, index int, model string) map[string]any {
	t.Helper()
	usage := usageOf(t, ofType(events, "session.usage_record")[index])
	from := metricOf(t, events, usage["model"].(string))
	metrics := object(t, ofType(events, "session.shutdown")[0], "data", "modelMetrics")
	if _, ok := metrics[model]; !ok {
		metrics[model] = map[string]any{"requests": map[string]any{}, "usage": map[string]any{}}
	}
	to := metricOf(t, events, model)
	for _, key := range []string{"inputTokens", "outputTokens", "cacheReadTokens", "cacheWriteTokens", "reasoningTokens"} {
		n := count(t, usage, key)
		addCount(t, object(t, from, "usage"), key, -n)
		addCount(t, object(t, to, "usage"), key, n)
	}
	addCount(t, object(t, from, "requests"), "count", -1)
	addCount(t, object(t, to, "requests"), "count", 1)
	if count(t, object(t, from, "requests"), "count") == 0 {
		delete(metrics, usage["model"].(string))
	}
	usage["model"] = model
	for _, key := range []string{"isByok", "byokKind", "modelProvider"} {
		delete(usage, key)
	}
	return usage
}

// writeEvents writes a session file for the stand-in to replay.
func writeEvents(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "events.jsonl")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestCopilotUnpricedModelDropsTheGrade runs the stand-in under costroid run
// on the recorded session with its second request on mai-code-1.1-flash, a
// model whose publisher has no sheet in the catalog, in a record that does not
// say who served it. That request writes no row and the watch cannot count it, so
// the run earns the grade none, and the result, its rows and a warning name
// the model. The other two requests write their rows, USD 0.00302772 at
// list. A request on the user's key through a provider with no sheet is
// named by its model and that provider.
func TestCopilotUnpricedModelDropsTheGrade(t *testing.T) {
	events := writeEvents(t, editedEvents(t, func(events []line) {
		renameRecord(t, events, 1, "mai-code-1.1-flash")
	}))
	result, rows, err := runFakeOn(t, "copilot", "", "1", "0.05", events)
	if err != nil {
		t.Fatalf("the run failed: %v", err)
	}
	want := adapter.Enforcement{Grade: adapter.GradeNone, Note: `none: the budget was not enforced: the catalog holds no price for the model "mai-code-1.1-flash", so the watch could not count 1 request`}
	if result.Enforcement != want {
		t.Errorf("the run earned %+v, want %+v", result.Enforcement, want)
	}
	if len(result.Report.Requests) != 2 || listTotal(t, rows).Cmp(decimal.MustParse("0.00302772")) != 0 {
		t.Errorf("the run wrote %d requests at USD %s", len(result.Report.Requests), listTotal(t, rows))
	}
	for _, r := range rows {
		if r.Tags[focus.TagEnforcementGrade] != adapter.GradeNone {
			t.Errorf("a row reads the grade %q", r.Tags[focus.TagEnforcementGrade])
		}
	}
	warning := `1 request on the model "mai-code-1.1-flash" wrote no row: the catalog holds no sheet of the provider that publishes the model, so their spend is not stated`
	if !slices.Contains(result.Report.Warnings, warning) {
		t.Errorf("no warning names the model: %q", result.Report.Warnings)
	}
	if slices.ContainsFunc(result.Report.Warnings, func(w string) bool { return strings.Contains(w, `"copilot"`) }) {
		t.Errorf("a warning names Copilot as a provider with no sheet: %q", result.Report.Warnings)
	}

	keyed := readEvents(t, editedEvents(t, func(events []line) {
		usageOf(t, ofType(events, "session.usage_record")[2])["modelProvider"] = "azure"
	}), false)
	warning = `1 request on the model "claude-haiku-5-5" through the provider "azure" wrote no row: the catalog holds no sheet for that provider, so their spend is not stated`
	if len(keyed.Requests) != 2 || !slices.Contains(keyed.Warnings, warning) {
		t.Errorf("a request through a provider with no sheet read %d requests with %q", len(keyed.Requests), keyed.Warnings)
	}
}

// servedEvents is the recorded session with every request on the model named.
// say writes who served a request into its usage. Copilot CLI 1.0.103 states
// isByok and its own kind of provider, and 1.0.129 the kind alone.
func servedEvents(t *testing.T, model string, say func(usage map[string]any)) []byte {
	t.Helper()
	return editedEvents(t, func(events []line) {
		for i := range ofType(events, "session.usage_record") {
			say(renameRecord(t, events, i, model))
		}
	})
}

func saysKindAlone(usage map[string]any) {
	usage["provider"] = map[string]any{"kind": "copilot"}
}

func saysNotByok(usage map[string]any) {
	usage["isByok"] = false
	saysKindAlone(usage)
}

// TestARequestGitHubServedIsPricedAtItsOwnList reads the recorded session's
// counts as GitHub serves them on five models: 8 uncached input tokens, 43418
// cache reads, 21958 cache writes and 229 output tokens. The figures are
// worked by hand from GitHub's price list, in USD per million tokens. No run
// that GitHub served was recorded: the records are the recorded ones with the
// model and the words on who served them changed, as Copilot CLI writes them.
//
//   - claude-opus-5.6 at 4, 0.2, 5 and 20: 0.1230856. The sheet states one
//     price of a write, whatever its lifetime, and its names have a dot.
//   - gpt-5.6-sol at 4, 0.4, 5 and 20: 0.1317692. OpenAI's own prices are 5,
//     0.5, 6.25 and 30.
//   - gemini-3.8-flash at 0.75, 0.075 and 3.75, with no price of a write, so
//     the writes count as uncached input: 0.0205896.
//   - mai-code-1.1-flash at 0.2, 0.02 and 1.2, whose publisher has no sheet:
//     0.00553636.
//   - grok-4.7 at 2, 0.5 and 6, whose publisher has no sheet either: 0.067015.
//
// Under costroid run the watch prices them too, and the run keeps the grade
// wrapper-watchdog.
func TestARequestGitHubServedIsPricedAtItsOwnList(t *testing.T) {
	cases := []struct {
		model, total string
		writes       bool
	}{
		{"claude-opus-5.6", "0.1230856", true},
		{"gpt-5.6-sol", "0.1317692", true},
		{"gemini-3.8-flash", "0.0205896", false},
		{"mai-code-1.1-flash", "0.00553636", false},
		{"grok-4.7", "0.067015", false},
	}
	for _, tc := range cases {
		for version, say := range map[string]func(map[string]any){"1.0.103": saysNotByok, "1.0.129": saysKindAlone} {
			t.Run(tc.model+" on "+version, func(t *testing.T) {
				result, rows, err := runFakeOn(t, "copilot", "", "1", "0.05", writeEvents(t, servedEvents(t, tc.model, say)))
				if err != nil {
					t.Fatalf("the run failed: %v", err)
				}
				if result.Enforcement.Grade != adapter.GradeWrapperWatchdog || listTotal(t, rows).Cmp(decimal.MustParse(tc.total)) != 0 {
					t.Errorf("the run reads %s at USD %s, want %s", result.Enforcement.Grade, listTotal(t, rows), tc.total)
				}
				asInput := 0
				for _, r := range rows {
					if r.Tags[focus.TagCostBasis] != string(focus.ListEquivalent) {
						t.Errorf("a row reads the basis %q", r.Tags[focus.TagCostBasis])
					}
					if !strings.Contains(r.ChargeDescription, "GitHub served this request; priced at GitHub's list rate for the model") || strings.Contains(r.ChargeDescription, "fallback") {
						t.Errorf("a row reads %q", r.ChargeDescription)
					}
					if strings.Contains(r.ChargeDescription, catalog.WritesAsInputNote) {
						asInput++
					}
				}
				if (asInput == 0) != tc.writes {
					t.Errorf("%d rows say the writes count as uncached input", asInput)
				}
				if slices.ContainsFunc(result.Report.Warnings, func(w string) bool { return strings.Contains(w, "holds no") }) {
					t.Errorf("a warning says the catalog lacks a price: %q", result.Report.Warnings)
				}
			})
		}
	}
}

// TestAGitHubServedRowNamesGitHub reads who a row says sold the tokens: the
// one whose bill they are on, GitHub, and not the model's publisher.
func TestAGitHubServedRowNamesGitHub(t *testing.T) {
	report := readEvents(t, servedEvents(t, "claude-opus-5.6", saysKindAlone), true)
	for _, raw := range bytes.Split(bytes.TrimSpace(writtenRows(t, report)), []byte("\n")) {
		var row struct{ ServiceName, ServiceProviderName, InvoiceIssuerName, SkuID string }
		if err := json.Unmarshal(raw, &row); err != nil {
			t.Fatal(err)
		}
		if row.ServiceName != "GitHub Copilot" || row.ServiceProviderName != "GitHub" || row.InvoiceIssuerName != "GitHub" || !strings.HasPrefix(row.SkuID, "github-copilot/claude-opus-5.6/") {
			t.Errorf("a row reads %+v", row)
		}
	}
}

// TestARequestNobodyIsNamedForPricesAtItsPublisher reads a record as Copilot
// CLI 1.0.129 writes it for the user's own provider: it names neither GitHub
// nor a provider. With the provider variables set it is measured, and without
// them, as with a provider of providers.json, it is a list-equivalent figure
// and each request says why.
func TestARequestNobodyIsNamedForPricesAtItsPublisher(t *testing.T) {
	events := servedEvents(t, "claude-opus-5-6", func(map[string]any) {})
	for keyed, want := range map[bool]focus.CostBasis{true: focus.Measured, false: focus.ListEquivalent} {
		report := readEvents(t, events, keyed)
		if report.CostBasis != want || len(report.Requests) != 3 {
			t.Fatalf("keyed %v reads %s over %d requests", keyed, report.CostBasis, len(report.Requests))
		}
		for _, request := range report.Requests {
			if request.Provider != "anthropic" || strings.Contains(request.Note, "does not say who served this request") == keyed {
				t.Errorf("keyed %v: a request reads %s noted %q", keyed, request.Provider, request.Note)
			}
		}
	}
}

// TestAGatewayInFrontOfAProviderIsPricedByTheModel holds a request on the
// user's own key through a base URL that is no provider's own. Copilot CLI
// 1.0.103 names its provider "other" there, and 1.0.129 names none. Both are
// priced at the sheet of the model's own provider, so the budget holds.
func TestAGatewayInFrontOfAProviderIsPricedByTheModel(t *testing.T) {
	recorded := readEvents(t, editedEvents(t, func([]line) {}), true)
	behind := readEvents(t, editedEvents(t, func(events []line) {
		for _, record := range ofType(events, "session.usage_record") {
			usageOf(t, record)["modelProvider"] = "other"
		}
	}), true)
	if len(recorded.Requests) != 3 || !reflect.DeepEqual(behind.Requests, recorded.Requests) {
		t.Errorf("behind a gateway the requests read\n%+v, want those at the provider's own address\n%+v", behind.Requests, recorded.Requests)
	}
	if behind.CostBasis != focus.Measured || !slices.Equal(behind.Warnings, recorded.Warnings) {
		t.Errorf("behind a gateway the run reads %s with the warnings %q", behind.CostBasis, behind.Warnings)
	}

	unknown := readEvents(t, editedEvents(t, func(events []line) {
		renameRecord(t, events, 1, "corp-large")
		usageOf(t, ofType(events, "session.usage_record")[1])["modelProvider"] = "other"
	}), true)
	warning := `1 request on the model "corp-large" wrote no row: the catalog holds no sheet of the provider that publishes the model, so their spend is not stated`
	if len(unknown.Requests) != 2 || !slices.Contains(unknown.Warnings, warning) {
		t.Errorf("a gateway's own name for a model read %d requests with %q", len(unknown.Requests), unknown.Warnings)
	}
}
