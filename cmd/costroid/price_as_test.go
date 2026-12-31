package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/config"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/run"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

// The recorded claude-code-action run, read through ingest-run, comes to
// USD 0.0516717 at list. With claude-opus-5-5 renamed corp-claude-opus, the
// renamed requests price at Anthropic's fallback, and the run at USD
// 0.2527874. Priced as claude-haiku-5-5, each in the context tier its own
// input selects, they come to USD 0.001751515.
const (
	renamedModel   = "corp-claude-opus"
	originalFigure = "0.0516717"
	fallbackFigure = "0.2527874"
	haikuFigure    = "0.001751515"
	mapsToOpus     = "prices:\n  models:\n    - name: corp-claude-opus\n      price_as: anthropic/claude-opus-5-5\n"
	mapsToHaiku    = "prices:\n  models:\n    - name: corp-claude-opus\n      price_as: anthropic/claude-haiku-5-5\n"
	tightBudget    = "policy:\n  run_budget_usd: \"0.10\"\n"
)

// recordedExecution is the recorded run's execution file, by a path that
// holds wherever a test moves the working directory.
var recordedExecution = mustAbsolute(filepath.Join("..", "..", "internal", "adapter", "claudecode", "testdata", "2.1.316", "execution-file", "claude-execution-output.json"))

func mustAbsolute(path string) string {
	absolute, err := filepath.Abs(path)
	if err != nil {
		panic(err)
	}
	return absolute
}

// loadedCatalog parses the embedded catalog once for the test binary.
var loadedCatalog = sync.OnceValues(catalog.Load)

// renamedRows writes the rows ingest-run writes of the recorded run with
// claude-opus-5-5 renamed, run in a directory whose costroid.yml is head, as
// a pull request's job runs at its head, and gives their path. An empty head
// writes no costroid.yml.
func renamedRows(t *testing.T, head string) string {
	t.Helper()
	return editedRunRows(t, head, func(data []byte) []byte {
		return bytes.ReplaceAll(data, []byte(`"claude-opus-5-5"`), []byte(`"`+renamedModel+`"`))
	})
}

// editedRunRows writes the rows ingest-run writes of the recorded run, edited,
// in a directory whose costroid.yml is head, and gives their path.
func editedRunRows(t *testing.T, head string, edit func([]byte) []byte) string {
	t.Helper()
	clearCI(t)
	data, err := os.ReadFile(recordedExecution)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	execution := filepath.Join(dir, "claude-execution-output.json")
	if err := os.WriteFile(execution, edit(data), 0o644); err != nil {
		t.Fatal(err)
	}
	if head != "" {
		if err := os.WriteFile(filepath.Join(dir, configFile), []byte(head), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	out := filepath.Join(dir, "rows.jsonl")
	code, _, stderr := execute(t, "ingest-run", "--from", "execution-file="+execution, "--out", out)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	return out
}

// reportAtBase runs the report on rows under a costroid.yml at the base and
// gives the check's machine block and the comment.
func reportAtBase(t *testing.T, rows, base string) (string, string) {
	t.Helper()
	check, body := checkAtBase(t, rows, base)
	return check.Text, body
}

// checkAtBase is reportAtBase, giving the check run whole.
func checkAtBase(t *testing.T, rows, base string) (scmtest.Check, string) {
	t.Helper()
	stub := reportEnvironment(t, pullRequestEvent())
	stub.FilesAt = map[string]map[string]string{baseCommit: {configFile: base}}
	before, err := os.ReadFile(rows)
	if err != nil {
		t.Fatal(err)
	}
	code, _, stderr := execute(t, "report", "--rows", rows)
	if code != 0 || len(stub.Checks) != 1 || len(stub.Comments) != 1 {
		t.Fatalf("exit %d, %d checks, %d comments: %s", code, len(stub.Checks), len(stub.Comments), stderr)
	}
	if after, err := os.ReadFile(rows); err != nil || !bytes.Equal(after, before) {
		t.Errorf("the report wrote the rows file: %v", err)
	}
	return stub.Checks[0], stub.Comments[0].Body
}

// listCost is the line of the machine block that states a figure's cost.
func listCost(figure string) string {
	return `"list_cost": "` + figure + `"`
}

// mappedSentence is the comment's sentence for a name the base maps.
func mappedSentence(name, model, provider string) string {
	return "`" + name + "` is priced as `" + model + "` at " + provider + "'s list, by `prices.models` in `costroid.yml` at the base. Who bills it is not stated."
}

// repricedSentence is the comment's sentence for a name the report priced
// again. says is what the base says, in code, or nothing of it.
func repricedSentence(name, rowSaid, says string) string {
	return "This run's rows priced `" + name + "` as `" + rowSaid + "`. The base branch's `costroid.yml` says " + says + ", so the figure here is priced as the base says."
}

// TestAPriceEntryOnAnotherProvidersSheetIsRefused holds that validate and
// doctor each refuse an entry whose name reads as one provider's model and
// whose price_as names another provider's sheet, and say why: the two sheets
// do not price the same token classes.
func TestAPriceEntryOnAnotherProvidersSheetIsRefused(t *testing.T) {
	cases := map[string]string{
		"claude-corp-opus":    "openai/gpt-6.1-sol",
		"gpt-corp-deployment": "anthropic/claude-opus-5-5",
	}
	for name, priceAs := range cases {
		path := writeConfig(t, "prices:\n  models:\n    - name: "+name+"\n      price_as: "+priceAs+"\n")
		provider, _, _ := strings.Cut(priceAs, "/")
		place := "/prices/models/0/price_as: " + name + " reads as a model on the "
		refusal := "sheet, and price_as names the " + provider + " sheet: the two sheets do not price the same token classes"
		code, stdout, _ := execute(t, "validate", path)
		if code != exitRejected || !strings.Contains(stdout, place) || !strings.Contains(stdout, refusal) {
			t.Errorf("%s: validate exits %d: %q", name, code, stdout)
		}
		lines, err := configLines(filepath.Dir(path))
		if err != nil {
			t.Fatal(err)
		}
		if len(lines) != 1 || lines[0].verdict != verdictFail || !strings.Contains(lines[0].fact, place) || !strings.Contains(lines[0].fact, refusal) {
			t.Errorf("%s: doctor says %v", name, lines)
		}
	}
	path := writeConfig(t, "prices:\n  models:\n    - name: corp-opus\n      price_as: openai/gpt-6.1-sol\n")
	if code, stdout, _ := execute(t, "validate", path); code != 0 {
		t.Errorf("a name that reads as no provider's model is refused: exit %d, %q", code, stdout)
	}
}

// TestTheReportPricesANameAsTheBasesEntry holds that the report prices a
// name as the base's entry states it. Rows the run priced as the base says
// stand, at USD 0.0516717, and the comment names the entry once. Rows the
// run priced by another entry, as claude-haiku-5-5, are priced again as
// claude-opus-5-5, and the comment says so. The rows file is never written.
func TestTheReportPricesANameAsTheBasesEntry(t *testing.T) {
	agreed, agreedBody := reportAtBase(t, renamedRows(t, mapsToOpus), mapsToOpus+tightBudget)
	if !strings.Contains(agreed, listCost(originalFigure)) || !strings.Contains(agreedBody, mappedSentence(renamedModel, "claude-opus-5-5", "Anthropic")) {
		t.Errorf("rows priced as the base says:\n%s", agreedBody)
	}
	if strings.Contains(agreedBody, "This run's rows priced") {
		t.Errorf("rows priced as the base says were priced again:\n%s", agreedBody)
	}
	block, body := reportAtBase(t, renamedRows(t, mapsToHaiku), mapsToOpus+tightBudget)
	if !strings.Contains(block, listCost(originalFigure)) || !strings.Contains(block, `"fallback_rows": 0`) {
		t.Errorf("rows the head priced as claude-haiku-5-5:\n%s", block)
	}
	for _, want := range []string{
		mappedSentence(renamedModel, "claude-opus-5-5", "Anthropic"),
		repricedSentence(renamedModel, "claude-haiku-5-5", "`claude-opus-5-5`"),
		"Models: `claude-haiku-5-5`, `corp-claude-opus`.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("no %q in\n%s", want, body)
		}
	}
}

// TestARowPricedByTheHeadsEntryIsReadAtTheBase holds that rows a pull
// request's own costroid.yml priced as a cheaper model are priced again as
// the base reads them: the base states nothing of the name, so it takes
// Anthropic's fallback, USD 0.2527874, over the base's USD 0.10 budget, and
// the comment says why.
func TestARowPricedByTheHeadsEntryIsReadAtTheBase(t *testing.T) {
	rows := renamedRows(t, mapsToHaiku)
	data, err := os.ReadFile(rows)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(`"SkuId":"anthropic/claude-haiku-5-5/output"`)) {
		t.Fatal("the head's rows are not priced as claude-haiku-5-5")
	}
	block, body := reportAtBase(t, rows, tightBudget)
	if !strings.Contains(block, listCost(fallbackFigure)) || strings.Contains(block, listCost(haikuFigure)) {
		t.Errorf("the head's entry priced the run:\n%s", block)
	}
	for _, want := range []string{
		repricedSentence(renamedModel, "claude-haiku-5-5", "nothing of it"),
		"**Over budget, warn-only: this run cost USD 0.25",
		"USD 0.25, fallback price",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("no %q in\n%s", want, body)
		}
	}
	if strings.Contains(body, "is priced as `claude-haiku-5-5`") {
		t.Errorf("the comment names the head's entry as the base's:\n%s", body)
	}
}

// TestARowTheBaseMapsAndTheRunDidNotIsReadAtTheBase holds that rows the run
// priced at the fallback, with no entry of its own, are priced as the base's
// entry states: USD 0.0516717, the recorded run's own figure to the last
// digit, under the base's USD 0.10 budget, with no fallback row left.
func TestARowTheBaseMapsAndTheRunDidNotIsReadAtTheBase(t *testing.T) {
	block, body := reportAtBase(t, renamedRows(t, ""), mapsToOpus+tightBudget)
	if !strings.Contains(block, listCost(originalFigure)) || !strings.Contains(block, `"fallback_rows": 0`) {
		t.Errorf("the base's entry did not price the run:\n%s", block)
	}
	for _, want := range []string{
		repricedSentence(renamedModel, renamedModel, "`claude-opus-5-5`"),
		mappedSentence(renamedModel, "claude-opus-5-5", "Anthropic"),
		"**Within budget, by the job's own figures: this run cost USD 0.052",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("no %q in\n%s", want, body)
		}
	}
	if strings.Contains(body, "fallback price") || strings.Contains(body, "Fallback price") {
		t.Errorf("the fallback still prices the run:\n%s", body)
	}
}

// TestAReceiptsNameIsPricedAsTheBasesEntry holds that a receipt's sessions on
// a name the base's prices.models states are priced as that model: 300,000
// output tokens at claude-sonnet-5-5's USD 10 per million, USD 3.00, not at
// Anthropic's fallback of USD 80 per million, USD 24.00.
func TestAReceiptsNameIsPricedAsTheBasesEntry(t *testing.T) {
	renamed := receiptOnBranch()
	for index := range renamed.Sessions {
		renamed.Sessions[index].Model = "corp-claude-sonnet"
	}
	for base, want := range map[string]string{
		"prices:\n  models:\n    - name: corp-claude-sonnet\n      price_as: anthropic/claude-sonnet-5-5\n": "USD 3.00 at list",
		"comment:\n  show_cost: true\n": "USD 24.00 at list",
	} {
		stub := receiptReport(t)
		stub.Files[configFile] = base
		postReceipt(t, stub, 40, "octocat", renamed)
		_, body, _ := reportOutputs(t, stub)
		if !strings.Contains(body, "Developer-machine sessions, unchecked: "+want) {
			t.Errorf("%q: the receipt's line reads\n%s", base, body)
		}
	}
	stated := &comment.Receipt{}
	names, _, err := config.Names([]byte("prices:\n  models:\n    - name: corp-claude-sonnet\n      price_as: anthropic/claude-sonnet-5-5\n"), loadedCatalog)
	if err != nil {
		t.Fatal(err)
	}
	if err := priceReceipt(stated, renamed, names, nil); err != nil || len(stated.Figures) != 1 || stated.Figures[0].Cost.String() != "3" {
		t.Errorf("%+v, %v", stated, err)
	}
}

// TestPolicyHoldsTheRowsToTheFileItReads holds that costroid policy reads
// --config as the base, as the report does: the renamed run's rows, priced at
// the fallback, are priced as the file's entry states.
func TestPolicyHoldsTheRowsToTheFileItReads(t *testing.T) {
	rows := renamedRows(t, "")
	for base, want := range map[string]string{
		mapsToOpus + tightBudget: "Within budget, by the job's own figures: this run cost " + comment.Cents("USD", originalFigure),
		tightBudget:              "Over budget, warn-only: this run cost " + comment.Cents("USD", fallbackFigure),
	} {
		_, stdout, stderr := execute(t, "policy", "--rows", rows, "--config", writeConfig(t, base))
		if !strings.Contains(stdout, want) {
			t.Errorf("%q: %s%s", base, stdout, stderr)
		}
	}
}

// rowsOfFile reads a rows file a test wrote, one row a line.
func rowsOfFile(t *testing.T, path string) []string {
	t.Helper()
	return strings.Split(strings.TrimSuffix(readFile(t, path), "\n"), "\n")
}

// TestAMappedRecordingPricesAsItsOriginal holds the run to each recorded run,
// its model renamed as a gateway or a cloud would rename it, and an entry in
// costroid.yml that names the model back: the Claude Code run prices at USD
// 0.0516717 and the Codex run at USD 0.029324, each its own figure to the
// last digit, where the renamed run alone prices at the fallback.
func TestAMappedRecordingPricesAsItsOriginal(t *testing.T) {
	home := codexActionHome(t)
	_, stderr := ingestIn(t, "", "execution-file="+writeEdited(t, recordedExecution, `"claude-opus-5-5"`, `"corp-claude-opus"`))
	if !strings.Contains(stderr, comment.Cents("USD", fallbackFigure)+" at list") {
		t.Fatalf("the renamed run without an entry: %s", stderr)
	}
	_, stderr = ingestIn(t, mapsToOpus, "execution-file="+writeEdited(t, recordedExecution, `"claude-opus-5-5"`, `"corp-claude-opus"`))
	if !strings.Contains(stderr, comment.Cents("USD", originalFigure)+" at list") {
		t.Errorf("Claude Code, mapped back: %s", stderr)
	}

	const since = "2026-11-07T13:27:51Z"
	rollouts, err := filepath.Glob(filepath.Join(home, "sessions", "*", "*", "*", "*.jsonl"))
	if err != nil || len(rollouts) != 1 {
		t.Fatalf("%v, %v", rollouts, err)
	}
	data := []byte(readFile(t, rollouts[0]))
	renamed := bytes.ReplaceAll(data, []byte(`"model":"gpt-6.1-sol"`), []byte(`"model":"my-gpt-deployment"`))
	if bytes.Equal(renamed, data) {
		t.Fatal("the rollout names no gpt-6.1-sol")
	}
	info, err := os.Stat(rollouts[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rollouts[0], renamed, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(rollouts[0], info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	for head, want := range map[string]string{
		"": "USD 1.82 at list",
		"prices:\n  models:\n    - name: my-gpt-deployment\n      price_as: openai/gpt-6.1-sol\n": "USD 0.029 at list",
	} {
		_, stderr := ingestIn(t, head, "codex-home="+home, "--since", since)
		if !strings.Contains(stderr, want) {
			t.Errorf("Codex under %q: %s", head, stderr)
		}
	}
}

// writeEdited copies a file with every old replaced by new, and gives the
// copy's path.
func writeEdited(t *testing.T, path, old, new string) string {
	t.Helper()
	data := readFile(t, path)
	if !strings.Contains(data, old) {
		t.Fatalf("%s holds no %s", path, old)
	}
	copied := filepath.Join(t.TempDir(), filepath.Base(path))
	if err := os.WriteFile(copied, []byte(strings.ReplaceAll(data, old, new)), 0o644); err != nil {
		t.Fatal(err)
	}
	return copied
}

// ingestIn runs ingest-run on a source in a directory whose costroid.yml is
// head, none for an empty head, and gives the rows' path and what it said.
func ingestIn(t *testing.T, head, source string, more ...string) (string, string) {
	t.Helper()
	clearCI(t)
	dir := t.TempDir()
	if head != "" {
		if err := os.WriteFile(filepath.Join(dir, configFile), []byte(head), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	out := filepath.Join(dir, "rows.jsonl")
	code, _, stderr := execute(t, append([]string{"ingest-run", "--from", source, "--out", out}, more...)...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	return out, stderr
}

// TestAMappedRowMeetsThePublishedContracts holds every row of a mapped run to
// focus-row/v0.14, with tags/v0.9 beside it, as Costroid/costroid-schemas
// publishes them: a mapped row is a row of the contract, its costroid/model
// keeps the reported name, and its SkuId names the model that priced it. A
// name with an @ version stands in the tag set's pattern too.
func TestAMappedRowMeetsThePublishedContracts(t *testing.T) {
	contract := writtenRows(t)
	for name, head := range map[string]string{
		renamedModel:               mapsToOpus,
		"claude-opus-5-5@20261101": "prices:\n  models:\n    - name: claude-opus-5-5@20261101\n      price_as: anthropic/claude-opus-5-5\n",
	} {
		rows, _ := ingestIn(t, head, "execution-file="+writeEdited(t, recordedExecution, `"claude-opus-5-5"`, `"`+name+`"`))
		mapped := 0
		for index, row := range rowsOfFile(t, rows) {
			if err := breaks(t, contract, row); err != nil {
				t.Errorf("%s: line %d breaks %s: %v", name, index+1, writtenRowContract, err)
			}
			if strings.Contains(row, `"costroid/model":"`+name+`"`) {
				mapped++
				if !strings.Contains(row, `"SkuId":"anthropic/claude-opus-5-5/`) {
					t.Errorf("%s: a mapped row reads %s", name, row)
				}
			}
		}
		if mapped == 0 {
			t.Errorf("%s: no row keeps the reported name", name)
		}
	}
}

// TestAPullRequestCannotLowerItsOwnFigureByAddingAnEntry runs the recorded
// Claude Code run at a pull request's head whose costroid.yml prices
// claude-opus-5-5 as claude-haiku-5-5, so the rows its job writes come to
// USD 0.001751515 at list. The report at a base that states nothing of the
// name, under a USD 0.03 budget, prices them again as claude-opus-5-5: the
// figure is the recorded run's own USD 0.0516717, and the verdict is over
// budget.
func TestAPullRequestCannotLowerItsOwnFigureByAddingAnEntry(t *testing.T) {
	head := "prices:\n  models:\n    - name: claude-opus-5-5\n      price_as: anthropic/claude-haiku-5-5\n"
	rows, stderr := ingestIn(t, head, "execution-file="+recordedExecution)
	if !strings.Contains(stderr, comment.Cents("USD", haikuFigure)+" at list") {
		t.Fatalf("the head's run: %s", stderr)
	}
	block, body := reportAtBase(t, rows, "policy:\n  run_budget_usd: \"0.03\"\n")
	if !strings.Contains(block, listCost(originalFigure)) || strings.Contains(block, listCost(haikuFigure)) {
		t.Errorf("the head's entry priced the run:\n%s", block)
	}
	for _, want := range []string{
		"**Over budget, warn-only: this run cost " + comment.Cents("USD", originalFigure) + " at list (Measured), over the USD 0.03 run budget.",
		repricedSentence("claude-opus-5-5", "claude-haiku-5-5", "nothing of it"),
	} {
		if !strings.Contains(body, want) {
			t.Errorf("no %q in\n%s", want, body)
		}
	}
}

// editedRows rewrites the first row of a rows file that holds from with
// edit, adds the rows extra makes of it, and writes the file again.
func editedRows(t *testing.T, path, from string, edit func(map[string]any), extra ...func(map[string]any)) {
	t.Helper()
	lines := rowsOfFile(t, path)
	for index, line := range lines {
		if !strings.Contains(line, from) {
			continue
		}
		var row map[string]any
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		for _, add := range extra {
			copied := maps.Clone(row)
			add(copied)
			encoded, err := json.Marshal(copied)
			if err != nil {
				t.Fatal(err)
			}
			lines = append(lines, string(encoded))
		}
		edit(row)
		encoded, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		lines[index] = string(encoded)
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatalf("%s holds no row with %s", path, from)
}

// TestARowTheHolderCannotPriceAgainIsCountedInTheComment holds the renamed
// run's rows to a base that names corp-claude-opus claude-opus-5-5, with two
// of its rows the report cannot price again: one whose start is no instant,
// and one of cache_write_30m, a class Anthropic's sheet holds no price and no
// fallback for. Both reach the holder, which leaves them as the run priced
// them, and the comment and the check's summary count them. The check stays
// neutral, as it is for any figure the job wrote. A row whose count is no
// decimal never reaches the holder: the report's own reader refuses the file
// first.
func TestARowTheHolderCannotPriceAgainIsCountedInTheComment(t *testing.T) {
	rows := renamedRows(t, "")
	editedRows(t, rows, `"SkuId":"anthropic/corp-claude-opus/output"`,
		func(row map[string]any) { row["ChargePeriodStart"] = "2026-11-04 14:45:57" },
		func(row map[string]any) {
			row["SkuId"], row["SkuMeter"] = "anthropic/corp-claude-opus/cache_write_30m", "cache_write_30m"
			row["x_CostroidRowId"] = strings.Repeat("3", 64)
		})
	check, body := checkAtBase(t, rows, mapsToOpus+tightBudget)
	const counted = "2 rows priced as another model than the base branch's `costroid.yml` states could not be priced again, so they count as the run priced them."
	if !strings.Contains(body, counted) || !strings.Contains(check.Summary, counted) {
		t.Errorf("the comment does not count the rows:\n%s", body)
	}
	if check.Conclusion != "neutral" {
		t.Errorf("the check concludes %s", check.Conclusion)
	}

	refused := renamedRows(t, "")
	editedRows(t, refused, `"SkuId":"anthropic/corp-claude-opus/output"`, func(row map[string]any) { row["ConsumedQuantity"] = "many" })
	check, body = checkAtBase(t, refused, mapsToOpus+tightBudget)
	if !strings.Contains(check.Title, "No figure (invalid_row)") || strings.Contains(body, "could not be priced again") {
		t.Errorf("a count that is no decimal: %q\n%s", check.Title, body)
	}
}

// TestAReportThatCannotHoldItsRowsSaysSoInTheComment holds rows the head's
// own entry priced as claude-haiku-5-5 to a base that states nothing, with a
// catalog that cannot be read, so holding fails. The figure is as the run
// priced it, USD 0.001751515, and the comment and the check's summary say so
// beside it. The verdict reads those rows, and under the base's USD 0.10
// budget concludes neutral, as it does for any figure the job wrote: never
// success.
func TestAReportThatCannotHoldItsRowsSaysSoInTheComment(t *testing.T) {
	rows := rowsFile{path: renamedRows(t, mapsToHaiku)}
	reading, err := readReportRows(rows)
	if err != nil {
		t.Fatal(err)
	}
	input := comment.Input{Ledger: reading.ledger, State: reading.state, Amounts: comment.AmountsShown}
	unread := func() (*catalog.Catalog, error) { return nil, errors.New("the catalog cannot be read") }
	var stderr bytes.Buffer
	held, input := holdToStatement(catalog.Names{}, unread, rows, input, readReportRows, &stderr)
	if held.priced != nil || !input.Prices.Unheld || !strings.Contains(stderr.String(), "the rows are not held to costroid.yml's prices.models: the catalog cannot be read") {
		t.Fatalf("holding reads %+v: %s", input.Prices, stderr.String())
	}
	usage, err := reportUsage(held, input.State)
	if err != nil {
		t.Fatal(err)
	}
	verdict, err := policy.Evaluate(context.Background(), policy.Request{
		Usage: usage, Trust: policy.Unverified, At: time.Now(),
		Config: policy.ConfigFile{Data: []byte(tightBudget), Found: true, Ref: baseCommit, FromBase: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	input.Verdict = &verdict
	body, err := comment.Comment(input)
	if err != nil {
		t.Fatal(err)
	}
	check, err := comment.Check(input)
	if err != nil {
		t.Fatal(err)
	}
	const said = "The rows could not be held to the base branch's `prices.models`, so this figure is as the run priced it."
	if !strings.Contains(body, said) || !strings.Contains(check.Summary, said) || !strings.Contains(body, comment.Cents("USD", haikuFigure)) {
		t.Errorf("the comment reads\n%s", body)
	}
	if verdict.Conclusion != policy.Neutral {
		t.Errorf("the verdict concludes %s", verdict.Conclusion)
	}
}

// TestIngestRunWarnsOfAModelTheFallbackPriced holds that the job's log says a
// figure rests on the sheet's highest price, names the model, and says nothing
// of it once prices.models names the model it is priced as.
func TestIngestRunWarnsOfAModelTheFallbackPriced(t *testing.T) {
	clearCI(t)
	data, err := os.ReadFile(recordedExecution)
	if err != nil {
		t.Fatal(err)
	}
	pinned, err := loadedCatalog()
	if err != nil {
		t.Fatal(err)
	}
	warning := "costroid: warning: catalog " + pinned.Version() + " holds no price for " + renamedModel + " in a tier and token class it used, so the sheet's highest price priced it"
	execution := filepath.Join(t.TempDir(), "claude-execution-output.json")
	if err := os.WriteFile(execution, bytes.ReplaceAll(data, []byte(`"claude-opus-5-5"`), []byte(`"`+renamedModel+`"`)), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	run := func(quiet ...string) string {
		t.Helper()
		code, _, stderr := execute(t, append([]string{"ingest-run", "--from", "execution-file=" + execution, "--out", "rows.jsonl"}, quiet...)...)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		return stderr
	}
	for _, said := range []string{run(), run("--quiet")} {
		if strings.Count(said, warning) != 1 {
			t.Errorf("want one line %q, got:\n%s", warning, said)
		}
	}
	stated := "prices:\n  models:\n    - name: " + renamedModel + "\n      price_as: anthropic/claude-opus-5-5\n"
	if err := os.WriteFile(configFile, []byte(stated), 0o644); err != nil {
		t.Fatal(err)
	}
	if said := run(); strings.Contains(said, "highest price") {
		t.Errorf("a model priced as another still warns:\n%s", said)
	}
	// The shape a reader writes first: names as keys. It prices nothing.
	if err := os.WriteFile(configFile, []byte("prices:\n  models:\n    "+renamedModel+": claude-opus-5-5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if said, want := run(), "costroid: warning: costroid.yml: prices.models is not applied: /prices/models: must be a list of entries, each with a name and a price_as"; !strings.Contains(said, want) {
		t.Errorf("want %q, got:\n%s", want, said)
	}
}

// TestAnEndedPriceWarnsWithItsDay holds that a price that ended reads as that
// in the job's log, and never as a name to state under prices.models.
func TestAnEndedPriceWarnsWithItsDay(t *testing.T) {
	var said strings.Builder
	warnFallback(&said, "0.1.0", run.FallbackModel{Name: "gpt-5.6-sol", EndedOn: "2026-12-01"})
	want := "costroid: warning: catalog 0.1.0's price for gpt-5.6-sol ended on 2026-12-01, so the sheet's highest price priced it and the cost can read several times too high: install the newest release\n"
	if said.String() != want {
		t.Errorf("got %q, want %q", said.String(), want)
	}
}
