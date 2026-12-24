package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/agenttest"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/infra/helmfile"
	"github.com/Costroid/costroid/internal/policy"
)

const (
	replayStream = "COSTROID_REPLAY_STREAM"
	fixtures     = "../../internal/adapter/claudecode/testdata/2.1.316"
	sessionID    = "00000000-0000-4000-8000-000000000002"
)

// TestMain runs main when a customer pack's runner starts the test binary as
// its child, or a test starts it as costroid itself or in the place of helm, and replays a recorded
// stream when the harness runs the test binary under the name claude. Otherwise it records, as main does, that this
// executable hands a child to the pack, gives that child the tests' bound of
// time in place of the product's, so no test meets it on a slow runner,
// states the day version reads the catalog's ended prices on, and runs the
// tests with a stub first on PATH for every agent, so no test can start the
// machine's own.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == policy.PackChildArgument || os.Getenv(runsMain) != "" || os.Getenv(helmfile.ChildVariable) != "" {
		main()
	}
	if stream := os.Getenv(replayStream); stream != "" {
		data, err := os.ReadFile(stream)
		if err != nil {
			os.Exit(97)
		}
		os.Stdout.Write(data)
		return
	}
	policy.PackChild()
	policy.WidenPackTimeForTests()
	catalogClock = catalogRead
	os.Exit(agenttest.Main(m.Run))
}

// TestMainRunsACustomerPackAsItsChild runs a pack through main's own entry:
// the runner starts this binary as its child, and main hands the process to
// the pack before it reads a command.
func TestMainRunsACustomerPackAsItsChild(t *testing.T) {
	source := []byte("package costroid.pack\n\nresults contains {\"rule\": \"team_rule\", \"outcome\": \"warn\", \"reason\": \"answered\"}\n")
	verdict := policy.Verdict{Conclusion: policy.Success, Results: []policy.Result{}}
	out := policy.RunCustomerPack(context.Background(), source, policy.Request{}, verdict)
	want := []policy.PackResult{{Rule: "team_rule", Outcome: policy.PackWarn, Reason: "answered"}}
	if !slices.Equal(out.Pack, want) || out.Verdict.Conclusion != policy.Neutral || len(out.Verdict.Results) != 0 {
		t.Fatalf("main did not run the pack: %+v", out)
	}
}

// seeTroubleshooting is the line an error that names no next step ends on,
// where the command was called without the command line that names it.
const seeTroubleshooting = "See " + cli.Troubleshooting + ".\n"

// see is that line under a command line: it names the section of the
// troubleshooting page that lists the error's line.
func see(section string) string {
	return "See " + cli.Troubleshooting + "#" + section + ".\n"
}

// seeUsage is the line a command's own finding about its command line ends
// on.
func seeUsage(command string) string {
	return "Run costroid help " + command + " to see its usage.\n"
}

// mistakeExit is the code a wrong command line of command exits with. run
// passes the agent's code through, so its own mistakes exit above every code
// an agent returns.
func mistakeExit(command string) int {
	if command == "run" {
		return exitFailure
	}
	return exitUsage
}

func execute(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := dispatch(context.Background(), args, strings.NewReader(""), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func copyInto(t *testing.T, from, to string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// replayClaude installs the recorded subagent run and returns a fake claude.
func replayClaude(t *testing.T) string {
	t.Helper()
	config := t.TempDir()
	project := filepath.Join(config, "projects", "-work")
	copyInto(t, filepath.Join(fixtures, "subagent", "session.jsonl"), filepath.Join(project, sessionID+".jsonl"))
	copyInto(t, filepath.Join(fixtures, "subagent", "subagents", "agent-1.jsonl"), filepath.Join(project, sessionID, "subagents", "agent-1.jsonl"))
	stream, err := filepath.Abs(filepath.Join(fixtures, "subagent", "stream.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(replayStream, stream)
	for _, variable := range []string{"GITHUB_ACTIONS", "GITLAB_CI", "TF_BUILD", credentialVariable} {
		t.Setenv(variable, "")
	}
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "claude")
	if err := os.Symlink(self, path); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadmeFirstCommandShowsWhatTheProgramPrints(t *testing.T) {
	claude := replayClaude(t)
	readme, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	t.Chdir(directory)
	code, stdout, stderr := execute(t, "run", "--budget-usd", "5", "--out", "rows.jsonl", "--", claude, "-p", "Fix the failing test.")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, `"type":"result"`) {
		t.Error("the agent's stream did not pass through")
	}
	if !bytes.Contains(readme, []byte(stderr)) {
		t.Errorf("README.md does not show this output:\n%s", stderr)
	}
	first := firstRow(t, filepath.Join(directory, "rows.jsonl"))
	if !bytes.Contains(readme, []byte(fmt.Sprintf(`"SkuMeter":"%s"`, first["SkuMeter"]))) {
		t.Errorf("README.md does not show the first row's class %v", first["SkuMeter"])
	}
}

// startWatch is a standard error that notes, when run's opening line reaches
// it, whether the agent has left its file yet.
type startWatch struct {
	bytes.Buffer
	started string
	// early says the line arrived before the agent's file did, nil until the
	// line arrives.
	early *bool
}

func (w *startWatch) Write(p []byte) (int, error) {
	if w.early == nil && bytes.Contains(p, []byte("costroid: running ")) {
		_, err := os.Stat(w.started)
		early := errors.Is(err, fs.ErrNotExist)
		w.early = &early
	}
	return w.Buffer.Write(p)
}

// TestRunSaysItHasStartedBeforeTheAgent runs the recorded run through an
// agent that leaves a file as it starts. The first line run writes on stderr
// names the agent as the summary's first line does, and the cap with the
// amount as the summary's cap line draws it, and it is written while the
// agent's file is not there yet. --quiet drops the line, and stdout and the
// exit code are the same without it. A run that starts no agent never says
// the line: one whose command is not there opens on what is wrong.
func TestRunSaysItHasStartedBeforeTheAgent(t *testing.T) {
	replayClaude(t)
	claude := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(claude, []byte("#!/bin/sh\n: > \"$COSTROID_TEST_STARTED\"\ncat \"$"+replayStream+"\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for cap, amount := range map[string]string{"5": "USD 5.00", "0.5": "USD 0.50", "0.0001": "USD 0.0001"} {
		started := filepath.Join(t.TempDir(), "started")
		t.Setenv("COSTROID_TEST_STARTED", started)
		args := []string{"run", "--budget-usd", cap, "--out", filepath.Join(t.TempDir(), "rows.jsonl"), "--", claude, "-p", "work"}
		stderr := &startWatch{started: started}
		var stdout bytes.Buffer
		code := dispatch(context.Background(), args, strings.NewReader(""), &stdout, stderr)
		if _, err := os.Stat(started); code != 0 || err != nil {
			t.Fatalf("a cap of %s: exit %d, the agent's file: %v\n%s", cap, code, err, stderr.String())
		}
		first, _, _ := strings.Cut(stderr.String(), "\n")
		if want := "costroid: running claude-code under a cap of " + amount; first != want {
			t.Errorf("a cap of %s: run opens on %q, want %q", cap, first, want)
		}
		if !strings.Contains(stderr.String(), "\ncostroid: claude-code, ") {
			t.Errorf("a cap of %s: the summary names another agent than the opening line:\n%s", cap, stderr.String())
		}
		if !strings.Contains(stderr.String(), "\ncostroid: cap "+amount+" (") {
			t.Errorf("a cap of %s: the summary's cap line draws another amount than %s:\n%s", cap, amount, stderr.String())
		}
		if stderr.early == nil || !*stderr.early {
			t.Errorf("a cap of %s: run did not say it had started before the agent did", cap)
		}
		quiet := slices.Insert(slices.Clone(args), 1, "--quiet")
		quiet[5] = filepath.Join(t.TempDir(), "rows.jsonl")
		quietCode, quietOut, said := execute(t, quiet...)
		if quietCode != code || quietOut != stdout.String() || strings.Contains(said, "costroid: running") {
			t.Errorf("a cap of %s under --quiet: exit %d, stderr %q", cap, quietCode, said)
		}
	}
	absent := filepath.Join(t.TempDir(), "claude")
	code, _, stderr := execute(t, "run", "--budget-usd", "5", "--out", filepath.Join(t.TempDir(), "rows.jsonl"), "--", absent, "-p", "work")
	if first, _, _ := strings.Cut(stderr, "\n"); code != exitFailure || strings.Contains(stderr, "costroid: running") || !strings.HasPrefix(first, "costroid: ") {
		t.Errorf("a command that is not there: exit %d, and run says it is running an agent, or opens on no error:\n%s", code, stderr)
	}
}

func firstRow(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var row map[string]any
	line, _, _ := bytes.Cut(data, []byte("\n"))
	if err := json.Unmarshal(line, &row); err != nil {
		t.Fatal(err)
	}
	return row
}

func TestSummarySaysWhenAnAgentFlagRunPassedTheBudget(t *testing.T) {
	claude := replayClaude(t)
	out := filepath.Join(t.TempDir(), "rows.jsonl")
	_, _, stderr := execute(t, "run", "--budget-usd", "0.0001", "--out", out, "--", claude, "-p", "work")
	if !strings.Contains(stderr, "costroid: over the cap by USD 0.001519725\n") {
		t.Errorf("stderr: %s", stderr)
	}
}

// TestRunSummaryNamesTheCapAndShowsTwoDecimals runs the recorded run under a
// cap it stays within and under one it passes. The summary calls what
// --budget-usd sets the cap and never a budget, says how far the cap held
// without the grade's id, states the cost in the comment's form, with its
// basis in brackets, and shows each amount with at least two decimal places
// and every digit of the exact string. The exit code is the agent's
// own either way, and the rows keep the grade's id and its note as they were.
func TestRunSummaryNamesTheCapAndShowsTwoDecimals(t *testing.T) {
	for name, tc := range map[string]struct {
		budget string
		lines  []string
	}{
		"a whole cap, within it":     {"5", []string{"costroid: cap USD 5.00 (client-side estimate, can pass the cap)\n"}},
		"a cap of one decimal place": {"0.5", []string{"costroid: cap USD 0.50 (client-side estimate, can pass the cap)\n"}},
		"a cap the run passed":       {"0.0001", []string{"costroid: cap USD 0.0001 (client-side estimate, can pass the cap)\n", "costroid: over the cap by USD 0.001519725\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			claude := replayClaude(t)
			out := filepath.Join(t.TempDir(), "rows.jsonl")
			code, _, stderr := execute(t, "run", "--budget-usd", tc.budget, "--out", out, "--", claude, "-p", "work")
			if code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			for _, line := range append(tc.lines, "costroid: USD "+realTotal+" at list (List-equivalent, not billed)\n") {
				if !strings.Contains(stderr, line) {
					t.Errorf("the summary has no line %q:\n%s", line, stderr)
				}
			}
			for _, old := range []string{"budget", "agent-flag"} {
				if strings.Contains(stderr, old) {
					t.Errorf("the summary says %q:\n%s", old, stderr)
				}
			}
			for _, amount := range regexp.MustCompile(`USD [0-9]+(\.[0-9]+)?`).FindAllStringSubmatch(stderr, -1) {
				if len(amount[1]) < 3 {
					t.Errorf("the summary shows %q with fewer than two decimal places:\n%s", amount[0], stderr)
				}
			}
			rows, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(rows, []byte("agent-flag: client-side estimate, can pass the cap")) {
				t.Errorf("the rows lost the grade's id or its note:\n%s", rows)
			}
		})
	}
}

func TestBillingAccountComesFromTheFlagThenTheVariableAndWarnsOnlyWhenAbsent(t *testing.T) {
	const warning = "BillingAccountId reads unknown"
	cases := []struct {
		name, variable string
		args           []string
		want           string
		warned         bool
	}{
		{name: "neither", want: "unknown", warned: true},
		{name: "variable", variable: "org-variable", want: "org-variable"},
		{name: "flag", args: []string{"--billing-account", "org-flag"}, want: "org-flag"},
		{name: "flag over variable", variable: "org-variable", args: []string{"--billing-account", "org-flag"}, want: "org-flag"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			claude := replayClaude(t)
			t.Setenv(billingAccountVariable, tc.variable)
			out := filepath.Join(t.TempDir(), "rows.jsonl")
			args := append([]string{"run", "--budget-usd", "5", "--out", out}, tc.args...)
			code, _, stderr := execute(t, append(args, "--", claude, "-p", "work")...)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			if account := firstRow(t, out)["BillingAccountId"]; account != tc.want {
				t.Errorf("account %v", account)
			}
			if strings.Contains(stderr, warning) != tc.warned {
				t.Errorf("stderr: %s", stderr)
			}
		})
	}
}

// TestUnknownBillingAccountIsAWarningInCIAndANoteOutside holds the line for
// rows with no billing account to a warning where a CI system is detected,
// and to one note on a run outside CI.
func TestUnknownBillingAccountIsAWarningInCIAndANoteOutside(t *testing.T) {
	const (
		warning = "costroid: warning: BillingAccountId reads unknown: pass --billing-account or set " + billingAccountVariable + "\n"
		note    = "costroid: note: BillingAccountId reads unknown: pass --billing-account or set " + billingAccountVariable + "\n"
	)
	for name, check := range map[string]struct {
		system string
		want   string
	}{
		"outside CI":     {"", note},
		"GitHub Actions": {"GITHUB_ACTIONS", warning},
		"GitLab CI":      {"GITLAB_CI", warning},
	} {
		t.Run(name, func(t *testing.T) {
			claude := replayClaude(t)
			t.Setenv(billingAccountVariable, "")
			if check.system != "" {
				t.Setenv(check.system, "true")
			}
			out := filepath.Join(t.TempDir(), "rows.jsonl")
			code, _, stderr := execute(t, "run", "--budget-usd", "5", "--out", out, "--", claude, "-p", "work")
			if code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			if strings.Count(stderr, "BillingAccountId reads unknown") != 1 || !strings.Contains(stderr, check.want) {
				t.Errorf("stderr does not hold %q once:\n%s", check.want, stderr)
			}
		})
	}
}

func TestBillingAccountPastTheContractsLimitIsRefused(t *testing.T) {
	out := filepath.Join(t.TempDir(), "rows.jsonl")
	code, _, stderr := execute(t, "run", "--budget-usd", "1", "--out", out, "--billing-account", strings.Repeat("a", maxAccount+1), "--", "claude", "-p", "x")
	if code != exitFailure || !strings.Contains(stderr, "--billing-account") {
		t.Errorf("exit %d, %q", code, stderr)
	}
}

func TestVersionNamesTheBinaryAndTheCatalog(t *testing.T) {
	code, stdout, _ := execute(t, "version")
	if code != 0 || !regexp.MustCompile(`^costroid \S+, catalog 0\.4\.9, prices read 2026-12-23\n$`).MatchString(stdout) {
		t.Errorf("exit %d, %q", code, stdout)
	}
}

func TestRunRefusesAMissingOrZeroBudget(t *testing.T) {
	out := filepath.Join(t.TempDir(), "rows.jsonl")
	for _, args := range [][]string{
		{"run", "--out", out, "--", "claude", "-p", "x"},
		{"run", "--budget-usd", "0", "--out", out, "--", "claude", "-p", "x"},
		{"run", "--budget-usd", "1e3", "--out", out, "--", "claude", "-p", "x"},
		{"run", "--budget-usd", "1", "--out", out},
	} {
		if code, _, _ := execute(t, args...); code != exitFailure {
			t.Errorf("%v exited %d", args, code)
		}
	}
}

// TestRefusedRunLeavesNoMisleadingRowsFile runs a command no adapter reads.
// run refuses it before it creates a file: no rows file and no result object
// is left, at the default path or at --out, and run never says where rows
// went. The report then finds no rows file, and never says the agent printed
// no usage.
func TestRefusedRunLeavesNoMisleadingRowsFile(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{
		{"run", "--budget-usd", "5", "--", "echo", "hi"},
		{"run", "--budget-usd", "5", "--out", "rows.jsonl", "--json", "--", "echo", "hi"},
	} {
		code, stdout, stderr := execute(t, args...)
		if code != exitFailure || stdout != "" || stderr != "costroid: echo is not an agent costroid run reads\nIt reads claude-code, claude-code-sdk, codex, codex-sdk, opencode, copilot.\nName the one the command starts with --agent.\n"+seeUsage("run") {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
	}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		t.Errorf("the refused runs left %s", entry.Name())
	}
	_, _, stderr := execute(t, "report", "--preview", "--rows", defaultRowsFile)
	if !strings.Contains(stderr, "no rows file at "+defaultRowsFile) || strings.Contains(stderr, "no usage") {
		t.Errorf("report --preview after the refused run: %q", stderr)
	}
}

func TestTheEgressCommandIsDispatched(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := dispatch(context.Background(), []string{"egress", "--help"}, nil, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "costroid egress report [--json]") {
		t.Fatalf("stdout %q", stdout.String())
	}
}

func TestUnknownCommandExitsAsAFailureAndNamesHelp(t *testing.T) {
	for _, args := range [][]string{{"diff"}, {"help", "diff"}} {
		code, _, stderr := execute(t, args...)
		if code != exitUsage || stderr != "costroid: unknown command \"diff\"\nNo command is near it.\nRun costroid help to list the commands.\n" {
			t.Errorf("%v: exit %d, %q", args, code, stderr)
		}
	}
}

var update = flag.Bool("update", false, "rewrite testdata/usage.golden and testdata/existing-claude.golden")

// TestBareCallListsTheFirstCommandsFirst holds the first group to the order a
// first reader meets the commands: demo and lint, which need no key, then init
// and doctor, which add the check to a repository, then run.
func TestBareCallListsTheFirstCommandsFirst(t *testing.T) {
	var named []string
	for _, entry := range commands {
		if entry.where == onYourMachine {
			named = append(named, entry.name)
		}
	}
	if want := []string{"demo", "lint", "init", "doctor", "run"}; len(named) < len(want) || !slices.Equal(named[:len(want)], want) {
		t.Errorf("the first group names %v, want it to open with %v", named, want)
	}
	text := usage.String()
	at := 0
	for _, name := range named {
		next := strings.Index(text[at:], "\n  "+name+" ")
		if next < 0 {
			t.Fatalf("%s does not open a line below the command before it:\n%s", name, text)
		}
		at += next + 1
	}
}

func TestHelpPerCommand(t *testing.T) {
	for _, entry := range commands {
		t.Run(entry.name, func(t *testing.T) {
			code, stdout, stderr := execute(t, "help", entry.name)
			if code != 0 {
				t.Fatalf("help %s: exit %d, %q", entry.name, code, stderr)
			}
			if !strings.Contains(stdout+stderr, "costroid "+entry.name) {
				t.Errorf("help %s does not show its usage:\n%s%s", entry.name, stdout, stderr)
			}
			if entry.help == "" {
				return
			}
			if stdout != entry.help || !strings.Contains(stdout, "\nUsage:\n  costroid "+entry.name) {
				t.Errorf("help %s printed:\n%s", entry.name, stdout)
			}
			for _, option := range []string{"-h", "-help", "--help"} {
				code, flagOut, flagErr := execute(t, entry.name, option)
				if code != 0 || flagOut != entry.help || flagErr != "" {
					t.Errorf("%s %s: exit %d, stdout %q, stderr %q", entry.name, option, code, flagOut, flagErr)
				}
			}
		})
	}
}

func TestRunHelpAfterAFlagPrintsRunsHelp(t *testing.T) {
	code, stdout, stderr := execute(t, "run", "--out", "rows.jsonl", "--help")
	if code != 0 || stdout != runHelp || stderr != "" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestVersionFlag(t *testing.T) {
	code, stdout, stderr := execute(t, "--version")
	_, want, _ := execute(t, "version")
	if code != 0 || stderr != "" || stdout != want {
		t.Errorf("exit %d, stdout %q, stderr %q, version prints %q", code, stdout, stderr, want)
	}
}

func TestUsageGolden(t *testing.T) {
	golden := filepath.Join("testdata", "usage.golden")
	if *update {
		if err := os.WriteFile(golden, []byte(usage.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"help"}, {"-h"}, {"-help"}, {"--help"}} {
		code, stdout, stderr := execute(t, args...)
		if code != 0 || stderr != "" || stdout != string(want) {
			t.Errorf("%v: exit %d, stderr %q, stdout differs from %s:\n%s", args, code, stderr, golden, stdout)
		}
	}
}

// TestRunNamesEveryFileItLeavesBesideTheRows runs costroid run in an empty
// directory and holds its summary to name every file the run left there: the
// rows, and the result object in the line that names the rows. ingest-run
// leaves the same two and says the same. Where the object cannot be written,
// the line ends at the catalog and a warning says why, so the line never
// names a file that is not there.
func TestRunNamesEveryFileItLeavesBesideTheRows(t *testing.T) {
	claude := replayClaude(t)
	rowsLine := regexp.MustCompile(`(?m)^costroid: [0-9]+ rows in rows\.jsonl, catalog [0-9.]+, and the result object in rows\.run\.json$`)
	named := func(t *testing.T, dir, stderr string) {
		t.Helper()
		if !rowsLine.MatchString(stderr) {
			t.Errorf("no line names the rows and the result object beside them:\n%s", stderr)
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 2 {
			t.Fatalf("the directory holds %d entries, want the rows and the object: %v", len(entries), err)
		}
		for _, entry := range entries {
			if !strings.Contains(stderr, " in "+entry.Name()) {
				t.Errorf("the run left %s, and no line names it:\n%s", entry.Name(), stderr)
			}
		}
	}
	t.Run("run", func(t *testing.T) {
		dir := t.TempDir()
		t.Chdir(dir)
		code, _, stderr := execute(t, "run", "--budget-usd", "5", "--out", "rows.jsonl", "--", claude, "-p", "work")
		if code != 0 {
			t.Fatalf("exit %d:\n%s", code, stderr)
		}
		named(t, dir, stderr)
	})
	t.Run("ingest-run", func(t *testing.T) {
		source, err := filepath.Abs(measuredExecutionFile)
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		t.Chdir(dir)
		code, _, stderr := execute(t, "ingest-run", "--from", "execution-file="+source, "--out", "rows.jsonl")
		if code != 0 {
			t.Fatalf("exit %d:\n%s", code, stderr)
		}
		named(t, dir, stderr)
	})
	t.Run("an object that cannot be written", func(t *testing.T) {
		if os.Getuid() == 0 {
			t.Skip("root writes in a directory no one may write in")
		}
		dir := t.TempDir()
		t.Chdir(dir)
		writeFile(t, filepath.Join(dir, "rows.jsonl"), "")
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
		code, _, stderr := execute(t, "run", "--budget-usd", "5", "--out", "rows.jsonl", "--", claude, "-p", "work")
		if code != 0 || !strings.Contains(stderr, "costroid: warning: the run's result object was not written: ") {
			t.Fatalf("exit %d:\n%s", code, stderr)
		}
		if strings.Contains(stderr, "the result object in") || !regexp.MustCompile(`(?m)^costroid: [0-9]+ rows in rows\.jsonl, catalog [0-9.]+$`).MatchString(stderr) {
			t.Errorf("the summary names an object that was not written:\n%s", stderr)
		}
	})
}
