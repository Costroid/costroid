package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/focus"
)

const (
	docsExample  = "../../docs/comment-example.md"
	demoRowsFile = "demo/rows.jsonl"
	actionDir    = "../../internal/adapter/claudecode/testdata/2.1.316/action-session"
	// actionSession names the session file the recording's result points to.
	actionSession = "00000000-0000-4000-8000-000000000001"
	demoTotal     = "0.0391529"
	demoCost      = "0.039" // as a sentence states it
)

// demoComment is the comment demo renders for a state, as Markdown.
func demoComment(t *testing.T, state string) string {
	t.Helper()
	input, err := demoStateInput(context.Background(), state)
	if err != nil {
		t.Fatal(err)
	}
	body, err := comment.Comment(input)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// TestDemoRendersForATerminal reads the demo as a terminal shows it: the
// verdict sentence, which says who vouched for the figures, the cost table
// and how the cost was computed, in plain text with aligned columns, and no
// machine block.
func TestDemoRendersForATerminal(t *testing.T) {
	code, stdout, stderr := execute(t, "demo")
	if code != 0 || stderr != "\n"+nextAfterDemo+"\n"+planAfterDemo+"\n" {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, markup := range []string{"|", "**", "`", "<", "#", "](", comment.Marker, "costroid.result", "{"} {
		if strings.Contains(stdout, markup) {
			t.Errorf("the demo prints %q to a terminal:\n%s", markup, stdout)
		}
	}
	lines := strings.Split(stdout, "\n")
	if len(lines) > 58 {
		t.Errorf("the demo prints %d lines", len(lines))
	}
	want := "Within budget, by the job's own figures: this run cost USD " + demoCost + " at list\n(Measured) of the USD 5.00 run budget. Nothing outside the job checked the\nfigures, so the check is neutral.\n\nCostroid\n\n"
	if !strings.HasPrefix(stdout, want) || strings.Contains(stdout, "Unchecked:") {
		t.Errorf("the demo does not open on the verdict sentence, or says twice who vouched for the figures:\n%s", stdout)
	}
	header := "Cost       Basis     Enforcement"
	row := "USD " + demoCost + "  Measured  no cap held the run"
	if !strings.Contains(stdout, "\n"+header+"\n"+row+"\n") {
		t.Errorf("no aligned cost table in\n%s", stdout)
	}
	computed := strings.Index(stdout, "\nHow USD "+demoCost+" at list (Measured) was computed:\n\nCatalog                   Token class ")
	if computed < 0 {
		t.Fatalf("no computation in\n%s", stdout)
	}
	tokens := strings.Index(lines[slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, "Catalog  ") })], "Tokens")
	for _, line := range lines {
		if strings.Contains(line, ":cache_write_5m") && strings.Index(line, "5959") != tokens {
			t.Errorf("the Tokens column does not line up:\n%s", stdout)
		}
	}
	for _, line := range lines {
		if len(line) > terminalWidth && !strings.Contains(line, "  ") && !strings.Contains(line, "://") {
			t.Errorf("a line of prose passes %d columns: %q", terminalWidth, line)
		}
	}
}

// TestDemoMarkdownKeepsTheComment holds --markdown to the comment report
// posts, machine block included, for every state.
func TestDemoMarkdownKeepsTheComment(t *testing.T) {
	outsideCI(t)
	code, stdout, stderr := execute(t, "demo", "--markdown")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if _, want, _ := strings.Cut(readFile(t, docsExample), comment.Marker); stdout != comment.Marker+want {
		t.Errorf("costroid demo --markdown does not print %s:\n%s", docsExample, stdout)
	}
	if !strings.HasPrefix(stdout, comment.Marker+"\n**Within budget, by the job's own figures: this run cost USD "+demoCost+" at list (Measured) of the USD 5.00 run budget. ") {
		t.Errorf("the demo does not open on the recorded run's figure:\n%s", stdout)
	}
	for _, state := range demoStates {
		want := demoComment(t, state)
		code, markdown, _ := execute(t, "demo", "--state", state, "--markdown")
		if code != 0 || markdown != want || !strings.HasPrefix(markdown, comment.Marker+"\n") || !strings.Contains(markdown, "Machine block") {
			t.Errorf("--state %s --markdown: exit %d, not the comment:\n%s", state, code, markdown)
		}
		_, plain, _ := execute(t, "demo", "--state", state)
		if !strings.HasPrefix(plain, forTerminal(want)) {
			t.Errorf("--state %s does not render its comment", state)
		}
	}
}

// TestDemoEndsOnTheVerdictSentence holds the last paragraph the demo prints
// for a terminal, in every state, to the sentence its comment opens with,
// wrapped as its prose is. --markdown prints the comment alone.
func TestDemoEndsOnTheVerdictSentence(t *testing.T) {
	for _, state := range demoStates {
		sentence := strings.Trim(lineWith(demoComment(t, state), "**"), "*")
		if sentence == "" {
			t.Fatalf("--state %s: the comment opens on no sentence", state)
		}
		code, plain, stderr := execute(t, "demo", "--state", state)
		if code != 0 {
			t.Fatalf("--state %s: exit %d: %s", state, code, stderr)
		}
		paragraphs := strings.Split(strings.TrimSuffix(plain, "\n"), "\n\n")
		last := paragraphs[len(paragraphs)-1]
		if strings.ReplaceAll(last, "\n", " ") != sentence {
			t.Errorf("--state %s ends on\n%s\nand its comment opens on\n%s", state, last, sentence)
		}
		for line := range strings.SplitSeq(last, "\n") {
			if len(line) > terminalWidth {
				t.Errorf("--state %s: a line of the closing sentence passes %d columns: %q", state, terminalWidth, line)
			}
		}
		if _, markdown, _ := execute(t, "demo", "--state", state, "--markdown"); !strings.HasSuffix(markdown, "\n</details>\n") {
			t.Errorf("--state %s --markdown prints more than the comment", state)
		}
	}
	if _, plain, _ := execute(t, "demo", "--state", demoFailure); !strings.HasSuffix(plain, "\n\nOver budget: this run cost USD "+demoCost+" at list (Measured), over the USD 0.01 run\nbudget.\n") {
		t.Errorf("the failure state does not end on its sentence:\n%s", plain)
	}
}

// TestPreviewEndsOnTheVerdictSentenceOnStandardError holds report --preview
// to two streams. Standard output is the comment the report would post and
// nothing after it, so a preview written to a file is what would be posted.
// Standard error ends on the sentence that comment opens with.
func TestPreviewEndsOnTheVerdictSentenceOnStandardError(t *testing.T) {
	outsideCI(t)
	t.Setenv(installationVariable, "")
	rows := absolute(t, demoRowsFile)
	directory := t.TempDir()
	t.Chdir(directory)
	figure := "this run cost USD " + demoCost + " at list (Measured)"
	for config, sentence := range map[string]string{
		"":                "No budget set: " + figure + ". No rule decides this check.",
		demoConfig:        "Within budget, by the job's own figures: " + figure + " of the USD 5.00 run budget. Nothing outside the job checked the figures, so the check is neutral.",
		demoFailingConfig: "Over budget, warn-only: " + figure + ", over the USD 0.01 run budget. After the warn-only period this fails the check.",
		"policy: [\n":     "Not decided: costroid.yml is not valid, so no rule ran. This run cost USD " + demoCost + " at list (Measured).",
	} {
		os.Remove(configFile)
		if config != "" {
			if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		code, stdout, stderr := execute(t, "report", "--preview", "--rows", rows)
		if code != 0 {
			t.Fatalf("costroid.yml %q: exit %d: %s", config, code, stderr)
		}
		if !strings.HasSuffix(stderr, sentence+"\n") || lastLine(stderr) != sentence {
			t.Errorf("costroid.yml %q: standard error ends on\n%s\nwant\n%s", config, lastLine(stderr), sentence)
		}
		if !strings.HasPrefix(stdout, comment.Marker+"\n**"+sentence+"**\n\n") || !strings.HasSuffix(stdout, "\n```\n\n</details>\n") || strings.Count(stdout, sentence) != 1 {
			t.Errorf("costroid.yml %q: standard output is not the comment alone, opening on the sentence standard error ends on:\n%s", config, stdout)
		}
	}
}

// TestDemoStateOpensOnWhatItsNameAsksFor holds each state's first line, the
// sentence a check's title carries, to the state a reader asked for by name.
// The capped state is a run stopped at its cap, so its line states the cost,
// how far past the cap it went and the cap. Its costroid.yml sets no budget:
// a cap and a budget are two amounts, and under a budget the run was within
// the line would open on the budget and leave the cap to the lines below.
func TestDemoStateOpensOnWhatItsNameAsksFor(t *testing.T) {
	for state, want := range map[string]string{
		demoNeutral: "Within budget, by the job's own figures: this run cost USD " + demoCost + " at list (Measured) of the USD 5.00 run budget. Nothing outside the job checked the figures, so the check is neutral.",
		demoCapped:  "Over the cap: this run cost USD 0.028 at list (Measured), USD 0.027 over its USD 0.001 cap. No budget is set, so no rule decides this check.",
		demoFailure: "Over budget: this run cost USD " + demoCost + " at list (Measured), over the USD 0.01 run budget.",
		demoSkipped: "No agent run: the workflow skipped the agent's job on this pull request, so there is no cost to report.",
	} {
		body := demoComment(t, state)
		if !strings.HasPrefix(body, comment.Marker+"\n**"+want+"**\n") {
			t.Errorf("--state %s opens on\n%s\nwant\n%s", state, lineWith(body, "**"), want)
		}
		_, plain, _ := execute(t, "demo", "--state", state)
		first, _, _ := strings.Cut(plain, "\n\n")
		if strings.ReplaceAll(first, "\n", " ") != want {
			t.Errorf("--state %s opens on a terminal with\n%s", state, first)
		}
	}
	capped, err := demoStateInput(context.Background(), demoCapped)
	if err != nil {
		t.Fatal(err)
	}
	if len(capped.Verdict.Results) != 0 || capped.Budget == nil || capped.Budget.String() != demoCap {
		t.Errorf("the capped state holds the rules %+v and the cap %v, want no rule and a cap of %s", capped.Verdict.Results, capped.Budget, demoCap)
	}
	if body := demoComment(t, demoCapped); strings.Contains(strings.ToLower(body), "run budget") || !strings.Contains(body, "Set `policy.run_budget_usd` to hold each run to a budget.") {
		t.Errorf("the capped state names a budget the example does not set, or does not say how to set one:\n%s", body)
	}
}

// TestDemoStateShowsEachState reads each state the comment can be in, as a
// terminal shows it and as the check run's object states it.
func TestDemoStateShowsEachState(t *testing.T) {
	for state, want := range map[string][]string{
		demoNeutral: {"so the check is neutral.", "no cap held the run", "No cap held this run.", `"conclusion": "neutral"`},
		demoCapped: {
			"Over the cap: this run cost USD 0.028 at list (Measured), USD 0.027 over its USD\n0.001 cap. No budget is set, so no rule decides this check.",
			"Enforcement\nUSD 0.028  Measured  the wrapper stops the process at the cap\n\nCap: USD 0.001 (the wrapper stops the process at the cap). Cost: USD 0.028 at\nlist (Measured), USD 0.027 and 16960 tokens over the cap.",
			`"overshoot": "0.0273136"`,
		},
		demoFailure: {"Over budget: this run cost USD " + demoCost + " at list (Measured), over the USD 0.01 run\nbudget.", `"conclusion": "failure"`},
		demoSkipped: {"No agent run: the workflow skipped the agent's job on this pull request", `"agent_skipped": true`},
	} {
		_, plain, _ := execute(t, "demo", "--state", state)
		_, markdown, _ := execute(t, "demo", "--state", state, "--markdown")
		for _, line := range want {
			if !strings.Contains(plain, line) && !strings.Contains(markdown, line) {
				t.Errorf("--state %s shows no %q:\n%s", state, line, plain)
			}
		}
		if cost := strings.Contains(plain, "this run cost"); cost == (state == demoSkipped) {
			t.Errorf("--state %s states a cost: %t", state, cost)
		}
	}
	code, stdout, stderr := execute(t, "demo", "--state", "passed")
	if want := "costroid: --state takes neutral, capped, failure, skipped, not \"passed\"\n" + seeUsage("demo"); code != exitUsage || stdout != "" || stderr != want {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// TestDemoCappedRowsAreTheRecordedCodexStop keeps the capped state's rows
// the ones the comment's goldens read for the recorded Codex stop.
func TestDemoCappedRowsAreTheRecordedCodexStop(t *testing.T) {
	if readFile(t, "../../internal/comment/testdata/codex-stopped.jsonl") != demoCappedRows {
		t.Error("demo/capped.jsonl is not internal/comment/testdata/codex-stopped.jsonl")
	}
}

func TestDemoTakesNoArgument(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := demoCommand(context.Background(), []string{"rows.jsonl"}, &stdout, &stderr); code != exitUsage || stdout.Len() > 0 {
		t.Errorf("exit %d, stdout %q", code, stdout.String())
	}
}

// TestDemoRowsAreWhatIngestRunReadsFromTheRecording writes the demo's rows
// again from the recorded run, so the demo shows no figure the recording does
// not hold. The demo keeps the rows in the version they were recorded under,
// which the release Costroid/costroid-demo pins reads, so the columns
// focus-row/v0.11 and v0.13 add are in the new rows alone.
func TestDemoRowsAreWhatIngestRunReadsFromTheRecording(t *testing.T) {
	outsideCI(t)
	t.Setenv(billingAccountVariable, "")
	t.Setenv(credentialVariable, "")
	config := t.TempDir()
	copyInto(t, filepath.Join(actionDir, "session.jsonl"), filepath.Join(config, "projects", "-work", actionSession+".jsonl"))
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	work := t.TempDir()
	execution := filepath.Join(work, "claude-execution-output.json")
	copyInto(t, filepath.Join(actionDir, "claude-execution-output.json"), execution)
	saved := time.Date(2026, 11, 7, 11, 33, 30, 0, time.UTC)
	if err := os.Chtimes(execution, saved, saved); err != nil {
		t.Fatal(err)
	}
	rows := filepath.Join(work, "rows.jsonl")
	if code, _, stderr := execute(t, "ingest-run", "--execution-file", execution, "--out", rows); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	written, recorded := decodedRows(t, readFile(t, rows)), decodedRows(t, demoRows)
	for i, row := range written {
		for _, column := range []string{"CredentialId", "PrincipalId", "RequesterDetails", "SkuPriceDetails", focus.ColumnRequestKey, focus.ColumnResourceID} {
			if _, stated := row[column]; !stated {
				t.Errorf("row %d lacks %s", i+1, column)
			}
			delete(row, column)
		}
	}
	if !reflect.DeepEqual(written, recorded) {
		t.Errorf("%s is not what ingest-run reads from %s", demoRowsFile, actionDir)
	}
	ledger, err := comment.ReadRows(strings.NewReader(demoRows))
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger.Figures) != 1 || ledger.Figures[0].Cost.String() != demoTotal {
		t.Errorf("the demo's rows read %+v, not the run's own total %s", ledger.Figures, demoTotal)
	}
}

// decodedRows reads a rows file, each value as the file writes it.
func decodedRows(t *testing.T, data string) []map[string]json.RawMessage {
	t.Helper()
	var rows []map[string]json.RawMessage
	for line := range strings.Lines(data) {
		var row map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	return rows
}

func TestPreviewPrintsTheCommentWithoutAHost(t *testing.T) {
	t.Run("outside CI", func(t *testing.T) {
		outsideCI(t)
		t.Setenv(installationVariable, "")
		rows := absolute(t, demoRowsFile)
		t.Chdir(t.TempDir())
		code, stdout, stderr := execute(t, "report", "--preview", "--rows", rows)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		assertPreview(t, stdout)
		for _, want := range []string{
			"No rule applied: there is no `costroid.yml` in this directory, and the defaults set no budget and no limit.",
			"This is one run, not a total across runs.",
			"(https://costroid.com/account/)",
			"Machine block, the check run was not posted",
		} {
			if !strings.Contains(stdout, want) {
				t.Errorf("no %q in\n%s", want, stdout)
			}
		}
	})
	t.Run("inside GitHub Actions", func(t *testing.T) {
		stub := reportEnvironment(t, pullRequestEvent())
		outputs, summary := stepFiles(t)
		rows := absolute(t, demoRowsFile)
		directory := t.TempDir()
		if err := os.WriteFile(filepath.Join(directory, configFile), []byte(demoConfig), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Chdir(directory)
		code, stdout, stderr := execute(t, "report", "--preview", "--rows", rows, "--installation-id", demoInstallation)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		assertPreview(t, stdout)
		for _, want := range []string{"Within budget, by the job's own figures: ", "installation=github%3A" + demoInstallation} {
			if !strings.Contains(stdout, want) {
				t.Errorf("no %q in\n%s", want, stdout)
			}
		}
		if len(stub.Requests) > 0 {
			t.Errorf("the preview reached the host: %v", stub.Requests)
		}
		if readFile(t, outputs) != "" || readFile(t, summary) != "" {
			t.Error("the preview wrote the step's outputs or its summary")
		}
	})
}

func assertPreview(t *testing.T, stdout string) {
	t.Helper()
	if !strings.HasPrefix(stdout, comment.Marker+"\n**") || !strings.Contains(stdout, "this run cost USD "+demoCost+" at list (Measured)") || !strings.Contains(stdout, "\n\n### Costroid\n\n") {
		t.Errorf("the preview does not open as the comment does:\n%s", stdout)
	}
	if !strings.Contains(stdout, "```json\n{\n  \"schema\": \"costroid.result/0.17\"") {
		t.Errorf("no machine block in\n%s", stdout)
	}
}

func TestPreviewRefusesJSON(t *testing.T) {
	code, stdout, stderr := execute(t, "report", "--preview", "--json", "--rows", demoRowsFile)
	if code != exitUsage || stdout != "" || !strings.Contains(stderr, "--preview or --json") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// TestPreviewNamesThisDirectory holds the preview to what it read: the
// costroid.yml in the working directory, never the base branch's, and a rows
// file that is there. With no costroid.yml there it says that none is, and
// with one that sets nothing a rule reads it names the file.
func TestPreviewNamesThisDirectory(t *testing.T) {
	outsideCI(t)
	t.Setenv(installationVariable, "")
	rows := absolute(t, demoRowsFile)
	directory := t.TempDir()
	t.Chdir(directory)
	for config, want := range map[string]string{
		"":                "No rule applied: there is no `costroid.yml` in this directory, and the defaults set no budget and no limit.",
		"# no key set\n":  "No rule applied: `costroid.yml` in this directory sets no budget and no limit.",
		"policy: [\n":     "No rule ran, so the check concludes neutral: `costroid.yml` in this directory is not valid",
		demoFailingConfig: "Run budget: USD 0.01, from `policy.run_budget_usd` in `costroid.yml`.",
	} {
		os.Remove(configFile)
		if config != "" {
			if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		code, stdout, stderr := execute(t, "report", "--preview", "--rows", rows)
		if code != 0 || !strings.Contains(stdout, want) || strings.Contains(stdout, "base branch's file") || strings.Contains(stdout, "`costroid.yml` on the base branch") {
			t.Errorf("costroid.yml %q: exit %d, no %q, or the base branch's costroid.yml, in\n%s%s", config, code, want, stdout, stderr)
		}
	}

	missing := filepath.Join(directory, "rows.jsonl")
	code, stdout, stderr := execute(t, "report", "--preview", "--rows", missing)
	want := "costroid: no rows file at " + missing + "\ncostroid run writes one at --out, and costroid demo --out FILE writes a recorded run's.\n"
	if code != exitFailure || stdout != "" || stderr != want {
		t.Errorf("a missing rows file: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, stderr = execute(t, "report", "--preview", "--rows", missing, "--agent-result", "skipped")
	if code != 0 || !strings.Contains(stdout, "**No agent run: the workflow skipped the agent's job on this pull request") || strings.Contains(stdout, "job log") {
		t.Errorf("a skipped agent's missing rows file: exit %d:\n%s%s", code, stdout, stderr)
	}
}

// TestPreviewShowsTheOvershoot gives the preview a cap for a run nothing
// held. The comment's text states the cap, the cost and how far over or
// under it the run went, with the figures of its own machine block.
func TestPreviewShowsTheOvershoot(t *testing.T) {
	outsideCI(t)
	rows := absolute(t, demoRowsFile)
	t.Chdir(t.TempDir())
	for budget, want := range map[string]string{
		"0.01": "No cap held this run. Cap: USD 0.01, which nothing enforced. Cost: USD " + demoCost + " at list (Measured), USD 0.029 and 36120 tokens over the cap.\n",
		"5":    "No cap held this run. Cap: USD 5.00, which nothing enforced. Cost: USD " + demoCost + " at list (Measured), USD 4.96 under the cap.\n",
	} {
		code, stdout, stderr := execute(t, "report", "--preview", "--rows", rows, "--budget-usd", budget)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		text, block, _ := strings.Cut(stdout, "<summary>Machine block")
		if !strings.Contains(text, "\n"+want) {
			t.Errorf("--budget-usd %s: the comment's text does not state %q:\n%s", budget, want, text)
		}
		if budget == "0.01" && !strings.Contains(block, `"overshoot": "0.0291529"`) {
			t.Errorf("the machine block states another overshoot:\n%s", block)
		}
	}

	capped := filepath.Join(t.TempDir(), "capped.jsonl")
	if err := os.WriteFile(capped, []byte(demoCappedRows), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := execute(t, "report", "--preview", "--rows", capped, "--budget-usd", demoCap)
	if code != 0 || !strings.Contains(stdout, "\nCap: USD 0.001 (the wrapper stops the process at the cap). Cost: USD 0.028 at list (Measured), USD 0.027 and 16960 tokens over the cap. If the cap stopped the agent before its work was done, its job log says so.\n") || strings.Contains(stdout, "nothing enforced") {
		t.Errorf("a held run's cap line changed: exit %d:\n%s%s", code, stdout, stderr)
	}
}

func outsideCI(t *testing.T) {
	t.Helper()
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("GITLAB_CI", "")
	t.Setenv("TF_BUILD", "")
}

func absolute(t *testing.T, path string) string {
	t.Helper()
	full, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	return full
}
