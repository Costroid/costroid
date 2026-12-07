package run

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

// statement is what a costroid.yml's prices.models states, read against the
// pinned catalog.
func statement(t *testing.T, entries ...catalog.Entry) catalog.Names {
	t.Helper()
	names, problems := pinned(t).Names(entries)
	if len(problems) != 0 {
		t.Fatalf("%v", problems)
	}
	return names
}

// TestAMappedRowKeepsTheNameTheAgentReported records one request on
// corp-haiku, which prices.models names claude-haiku-5-5. Each row keeps
// corp-haiku in costroid/model, names claude-haiku-5-5 in its SkuId, its
// SkuPriceId and its description's note, keeps Anthropic in each provider
// column, and costs what the same request on claude-haiku-5-5 costs. An entry
// that names another sheet than the request's is not applied, and a warning
// says why.
func TestAMappedRowKeepsTheNameTheAgentReported(t *testing.T) {
	tokens := adapter.Tokens{InputUncached: 1000, Output: 200, ReasoningOutput: 50}
	request := haikuRequest("mapped", tokens)
	request.Model = "corp-haiku"
	var mapped, plain bytes.Buffer
	names := statement(t, catalog.Entry{Name: "corp-haiku", PriceAs: "anthropic/claude-haiku-5-5"})
	result, err := Record(Options{Rows: &mapped, Catalog: pinned(t), Names: names}, "claude-code", adapter.Report{CostBasis: focus.Measured, Requests: []adapter.Request{request}})
	if err != nil {
		t.Fatal(err)
	}
	same, err := Record(Options{Rows: &plain, Catalog: pinned(t)}, "claude-code", adapter.Report{CostBasis: focus.Measured, Requests: []adapter.Request{haikuRequest("mapped", tokens)}})
	if err != nil {
		t.Fatal(err)
	}
	if result.ListTotal.Cmp(same.ListTotal) != 0 || result.ListTotal.Sign() == 0 {
		t.Errorf("the mapped request costs USD %s, the same request on claude-haiku-5-5 USD %s", result.ListTotal, same.ListTotal)
	}
	rows := parseRows(t, mapped.Bytes())
	if len(rows) != 3 {
		t.Fatalf("%d rows", len(rows))
	}
	for _, row := range rows {
		class := row["SkuMeter"].(string)
		description, _ := row["ChargeDescription"].(string)
		switch {
		case tagOf(row, focus.TagModel) != "corp-haiku":
			t.Errorf("%s: costroid/model reads %q", class, tagOf(row, focus.TagModel))
		case row["SkuId"] != "anthropic/claude-haiku-5-5/"+class:
			t.Errorf("%s: SkuId reads %v", class, row["SkuId"])
		case !strings.HasPrefix(row["SkuPriceId"].(string), "anthropic:claude-haiku-5-5:") && class != string(focus.ReasoningOutput):
			t.Errorf("%s: SkuPriceId reads %v", class, row["SkuPriceId"])
		case !slices.Contains(strings.Split(description, "; "), "priced as claude-haiku-5-5 by prices.models in costroid.yml"):
			t.Errorf("%s: the description reads %q", class, description)
		case row["ServiceProviderName"] != "Anthropic" || row["InvoiceIssuerName"] != "Anthropic" || row["HostProviderName"] != "Anthropic":
			t.Errorf("%s: the provider columns read %v, %v and %v", class, row["ServiceProviderName"], row["InvoiceIssuerName"], row["HostProviderName"])
		}
	}

	elsewhere := statement(t, catalog.Entry{Name: "corp-haiku", PriceAs: "openai/gpt-5.6-sol"})
	var other bytes.Buffer
	refused, err := Record(Options{Rows: &other, Catalog: pinned(t), Names: elsewhere}, "claude-code", adapter.Report{CostBasis: focus.Measured, Requests: []adapter.Request{request}})
	if err != nil {
		t.Fatal(err)
	}
	const warning = "prices.models prices corp-haiku on the openai sheet, and this run's requests on it are priced on the anthropic sheet: the two sheets do not price the same token classes, so the entry is not applied"
	if !slices.Contains(refused.Report.Warnings, warning) || !bytes.Contains(other.Bytes(), []byte(`"SkuId":"anthropic/corp-haiku/output"`)) {
		t.Errorf("an entry on another sheet: warnings %q, rows %s", refused.Report.Warnings, other.String())
	}
}

// TestTheWatchdogPricesAMappedNameAsItsEntry runs the recorded Codex exec
// rollout with gpt-5.6-sol renamed my-gpt-deployment, under a cap of USD
// 0.05. Its first request is USD 0.0291216 at gpt-5.6-sol's prices, and the
// two come to USD 0.0369328, as the recording does under its own name. At
// OpenAI's fallback the first alone is past the
// cap, so the watchdog stops the run there. With an entry that names
// gpt-5.6-sol, the watchdog prices each request as that model, and the run
// ends on its own under the cap.
func TestTheWatchdogPricesAMappedNameAsItsEntry(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(codexData, "exec", "rollout.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	renamed := bytes.ReplaceAll(data, []byte(`"model":"gpt-5.6-sol"`), []byte(`"model":"my-gpt-deployment"`))
	if bytes.Equal(renamed, data) {
		t.Fatal("the rollout names no gpt-5.6-sol")
	}
	rollout := filepath.Join(t.TempDir(), "rollout.jsonl")
	if err := os.WriteFile(rollout, renamed, 0o644); err != nil {
		t.Fatal(err)
	}
	names := statement(t, catalog.Entry{Name: "my-gpt-deployment", PriceAs: "openai/gpt-5.6-sol"})
	for _, tc := range []struct {
		names   catalog.Names
		stopped bool
		total   string
	}{
		{catalog.Names{}, true, ""},
		{names, false, "0.0369328"},
	} {
		t.Setenv(fakeMode, "replay")
		t.Setenv(fakeLog, filepath.Join(t.TempDir(), "progress"))
		t.Setenv(fakeRollout, rollout)
		t.Setenv("CODEX_HOME", t.TempDir())
		var rows, stdout, stderr bytes.Buffer
		result, err := Run(context.Background(), Options{
			Argv:    []string{agentNamed(t, "codex"), "exec", "-m", "my-gpt-deployment", "work"},
			Budget:  decimal.MustParse("0.05"),
			Rows:    &rows,
			Stdin:   strings.NewReader(""),
			Stdout:  &stdout,
			Stderr:  &stderr,
			Catalog: pinned(t),
			Grace:   200 * time.Millisecond,
			Now:     testClock,
			Names:   tc.names,
		})
		if err != nil {
			t.Fatal(err)
		}
		if result.Stopped != tc.stopped {
			t.Errorf("mapped %t: stopped %t, total USD %s", tc.total != "", result.Stopped, result.ListTotal)
		}
		if tc.total != "" {
			if err := checkListTotal(result.ListTotal, tc.total); err != nil {
				t.Error(err)
			}
		}
	}
}
