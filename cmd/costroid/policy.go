package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/history"
	"github.com/Costroid/costroid/internal/policy"
)

// timeForm says what a flag that takes a time takes, to a value it does not.
const timeForm = "%s takes a time in RFC 3339, such as 2026-11-21T09:00:00Z, not %q"

type policyFlags struct {
	rows                                   rowsFile
	config, pack, history, baseline, month string
	start                                  policy.Start
	at                                     time.Time
	json                                   bool
	// warnings takes a warning, on the stderr the flags were parsed with.
	warnings io.Writer
}

func parsePolicy(args []string, stdout, stderr io.Writer) (policyFlags, error) {
	set := flag.NewFlagSet("policy", flag.ContinueOnError)
	rows := set.String("rows", "", "the rows file costroid run wrote")
	config := set.String("config", configFile, "costroid.yml as the base branch holds it")
	pack := set.String("pack", "", "the policy pack policy_pack names, as the base branch holds it; the path it names, beside --config, when empty")
	earlier := set.String("history", "", "the result objects of the pull request's earlier check runs, one per line")
	baseline := set.String("baseline", "", "the result objects of the check runs on the merged pull requests' heads, one per line")
	month := set.String("month", "", "the result objects of the month's check runs on every pull request, one per line")
	added := set.String("workflow-added", "", "when the workflow reached the base branch, as RFC 3339")
	at := set.String("at", "", "the time of the check, as RFC 3339; now when empty")
	asJSON := set.Bool("json", false, "print the verdict as the machine block carries it")
	if err := parseFlags(set, args, policyHelp, stdout, stderr); err != nil {
		return policyFlags{}, err
	}
	if *rows == "" || set.NArg() > 0 {
		return policyFlags{}, errors.New("policy needs --rows and takes no argument")
	}
	flags := policyFlags{rows: rowsFile{path: *rows}, config: *config, pack: *pack, history: *earlier, baseline: *baseline, month: *month, at: time.Now(), json: *asJSON, warnings: stderr}
	if *added != "" {
		start, err := time.Parse(time.RFC3339, *added)
		if err != nil {
			return policyFlags{}, fmt.Errorf(timeForm, "--workflow-added", *added)
		}
		flags.start = policy.Start{At: start}
	}
	if *at != "" {
		checked, err := time.Parse(time.RFC3339, *at)
		if err != nil {
			return policyFlags{}, fmt.Errorf(timeForm, "--at", *at)
		}
		flags.at = checked
	}
	return flags, nil
}

// policyCommand gives the verdict the check gives, offline, and ends on the
// sentence the check's title carries. It exits 1 on failure, so a script can
// stop on it.
func policyCommand(ctx context.Context, args []string, std stdio) int {
	stdout, stderr := std.stdout, std.stderr
	flags, err := parsePolicy(args, stdout, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return cli.Fail(stderr, cli.Mistaken("policy", err))
	}
	if err := flags.rows.hold(std.stdin); err != nil {
		return cli.Fail(stderr, err)
	}
	flags.rows = flags.heldToConfig()
	if err := flags.besideRecording(); err != nil {
		return cli.Fail(stderr, cli.Mistaken("policy", err))
	}
	if err := flags.besideConfig(); err != nil {
		return cli.Fail(stderr, cli.Mistaken("policy", err))
	}
	verdict, runs, recording, err := offlineCheck(ctx, flags)
	if err != nil {
		return cli.Fail(stderr, cli.Without("policy", cli.File(err)))
	}
	if problem := verdict.ConfigProblem(); problem != nil {
		fmt.Fprintf(stderr, "costroid: warning: %v\n", problem)
	}
	warnPack(verdict, stderr)
	if recording {
		sayRecording(stderr, flags.rows)
	}
	if err := printVerdict(stdout, verdict, runs.lifetime, recording, flags); err != nil {
		return cli.Fail(stderr, err)
	}
	if verdict.Conclusion == policy.Failure {
		return exitRejected
	}
	return 0
}

// heldToConfig holds the rows to what --config states of model names under
// prices.models, as a report holds them to the base's file: a row priced as
// another model than the file gives its name is priced again, in memory.
// Rows that cannot be read are left as they are, for the reading that says
// why.
func (f policyFlags) heldToConfig() rowsFile {
	data, err := f.rows.read()
	if err != nil {
		return f.rows
	}
	prices := sync.OnceValues(catalog.Load)
	held, found, err := policy.HoldRows(data, statedNames(policy.ConfigFromFile(f.config), prices, f.warnings), prices)
	if err != nil {
		fmt.Fprintf(f.warnings, "costroid: warning: the rows are not held to %s's prices.models: %v\n", f.config, err)
		return f.rows
	}
	if len(found.Repriced) == 0 {
		return f.rows
	}
	rows := f.rows
	rows.priced = held
	return rows
}

// besideConfig refuses a flag the costroid.yml given cannot take: --history
// without --baseline beside a rule that reads a baseline, and --pack beside a
// file that names no policy pack. Each is a wrong command line, found before
// the rows are judged. A file that is not there or cannot be read is left to
// the reading that says why.
func (f policyFlags) besideConfig() error {
	if f.history == "" && f.pack == "" {
		return nil
	}
	config := policy.ConfigFromFile(f.config)
	if config.Unread != nil || !config.Found {
		return nil
	}
	if f.history != "" && f.baseline == "" && readsBaseline(config) {
		return errHistoryIsNoBaseline
	}
	if f.pack != "" && config.PackPath() == "" {
		return errPackNamesNone(f.config)
	}
	return nil
}

// errPackNamesNone refuses --pack beside a costroid.yml that names no pack.
func errPackNamesNone(config string) error {
	return fmt.Errorf("--pack names a policy pack, and %s names none in %s", config, policy.PackKey)
}

// besideRecording refuses --history, --baseline and --month beside the demo's
// recorded run. Each reads this run among a pull request's, a base branch's or
// a month's runs, and a recording joins no total and no baseline.
func (f policyFlags) besideRecording() error {
	if f.history == "" && f.baseline == "" && f.month == "" || !holdsRecording(f.rows) {
		return nil
	}
	if f.history == "" && f.baseline == "" {
		return fmt.Errorf("--month adds this run to the month's runs, and %s holds the demo's recorded run, which no pull request spent: leave --month out", f.rows)
	}
	if f.history != "" {
		return fmt.Errorf("--history adds this run to a pull request's earlier runs, and %s holds the demo's recorded run, which no pull request spent: leave --history out", f.rows)
	}
	return fmt.Errorf("--baseline holds this run to the base branch's runs, and %s holds the demo's recorded run, which is no run of this repository: leave --baseline out", f.rows)
}

// offlineVerdict gives the verdict alone, to a caller with no line beside it
// to say whose rows it judged. So it refuses the demo's recorded run, as it
// refuses a row from a developer's machine.
func offlineVerdict(ctx context.Context, flags policyFlags) (policy.Verdict, error) {
	rows, err := flags.rows.read()
	if err == nil {
		err = policy.RefuseOriginRows(rows)
	}
	if err != nil {
		return policy.Verdict{}, err
	}
	verdict, _, _, err := offlineCheck(ctx, flags)
	return verdict, err
}

// offlineCheck gives the verdict and the history it was read with, so the
// pull request's total the last line names is the one the verdict read. It
// also says whether the rows are the demo's recorded run.
func offlineCheck(ctx context.Context, flags policyFlags) (policy.Verdict, earlierRuns, bool, error) {
	file, err := flags.rows.open()
	if err != nil {
		return policy.Verdict{}, earlierRuns{}, false, err
	}
	defer file.Close()
	usage, err := policy.ReadUsage(file)
	if err != nil {
		return policy.Verdict{}, earlierRuns{}, false, err
	}
	config := policy.ConfigFromFile(flags.config)
	if config.Unread != nil {
		return policy.Verdict{}, earlierRuns{}, false, config.Unread
	}
	pack, err := offlinePack(flags, config)
	if err != nil {
		return policy.Verdict{}, earlierRuns{}, false, err
	}
	runs, err := historyOf(ctx, flags, config)
	if err != nil {
		return policy.Verdict{}, earlierRuns{}, false, err
	}
	verdict, err := policy.Evaluate(ctx, policy.Request{
		Usage:                usage,
		Trust:                policy.Unverified,
		Config:               config,
		Pack:                 pack,
		Start:                flags.start,
		At:                   flags.at,
		Baseline:             runs.baseline,
		Lifetime:             runs.earlier,
		Month:                runs.month,
		MeasuredPullRequests: measuredReports(runs.lifetime),
	})
	return verdict, runs, usage.Recording, err
}

// offlinePack reads the customer pack the costroid.yml named names, as the
// report reads it at the base commit: from --pack, or from the path it names
// beside --config, which a costroid.yml at a repository's root names it from.
// A --pack beside a costroid.yml that names no pack is refused, since no pack
// would run online.
func offlinePack(flags policyFlags, config policy.ConfigFile) (policy.Pack, error) {
	path := config.PackPath()
	switch {
	case flags.pack != "" && path == "":
		return policy.Pack{}, errPackNamesNone(flags.config)
	case path == "":
		return policy.Pack{}, nil
	case flags.pack != "":
		return policy.PackFromFile(flags.pack, config), nil
	}
	return policy.PackFromFile(filepath.Join(filepath.Dir(flags.config), filepath.FromSlash(path)), config), nil
}

// errHistoryIsNoBaseline refuses --history alone where a rule reads a
// baseline. The file once gave the baseline too, and a verdict without it
// would differ from the one it gave.
var errHistoryIsNoBaseline = errors.New("--history gives no baseline: run_increase, run_increase_percent and run_p95 read the merged pull requests' check runs, which --baseline names")

// historyOf reads --history, --baseline and --month as the report reads the
// pull request's check runs, the merged pull requests' and the month's, with
// the rows as this run's report. Without a flag its part is not read, and the rules that read
// it do not run. A baseline file whose part cannot be read is left out, as
// the report leaves out the baseline, and a warning says so.
func historyOf(ctx context.Context, flags policyFlags, config policy.ConfigFile) (earlierRuns, error) {
	if flags.history == "" && flags.baseline == "" && flags.month == "" {
		return earlierRuns{}, nil
	}
	if flags.history != "" && flags.baseline == "" && readsBaseline(config) {
		return earlierRuns{}, errHistoryIsNoBaseline
	}
	rows, err := readHeldRows(flags.rows)
	if err != nil {
		return earlierRuns{}, err
	}
	own, err := ownReport(comment.Input{Ledger: rows.ledger, State: rows.state, Reason: rows.reason, RowsSHA256: rows.rowsSHA256, RowsFileSHA256: rows.fileSHA256})
	if err != nil {
		return earlierRuns{}, err
	}
	var runs earlierRuns
	if flags.history != "" {
		checks, err := readCheckFile(flags.history, "--history")
		if err != nil {
			return earlierRuns{}, err
		}
		if runs.lifetime, runs.earlier, err = pullRunsOf(ctx, &fileHistory{checks}, 0, historyFileCommit, own); err != nil {
			return earlierRuns{}, err
		}
	}
	if flags.month != "" {
		checks, err := readCheckFile(flags.month, "--month")
		if err != nil {
			return earlierRuns{}, err
		}
		month, err := history.MonthOf(checks, own)
		if err != nil {
			return earlierRuns{}, err
		}
		runs.month = &month
	}
	if flags.baseline != "" {
		checks, err := readCheckFile(flags.baseline, "--baseline")
		if err != nil {
			return earlierRuns{}, err
		}
		reports, err := history.Merged(ctx, &fileMerged{checks}, "", 0, historyFileCommit)
		if err != nil {
			fmt.Fprintf(flags.warnings, "costroid: warning: the baseline is left out: %v\n", err)
			return runs, nil
		}
		if runs.baseline, err = baselineOf(reports, own); err != nil {
			return earlierRuns{}, err
		}
	}
	return runs, nil
}

// policySchema names the object policy --json prints.
const policySchema = "costroid.policy/0.2"

// namedVerdict is that object: the verdict as the check's machine block
// carries it, under its name and what its rows are. RowsOrigin is recording
// for the demo's recorded run and null for a run's own rows, as the result
// object's rows_origin is, so a reader that holds the object alone knows
// whose cost the verdict judged.
type namedVerdict struct {
	Schema     string  `json:"schema"`
	RowsOrigin *string `json:"rows_origin"`
	policy.Verdict
}

// printVerdict prints what the verdict sentence leaves unsaid, one sentence a
// line, and last the sentence itself, which names the rows' figures and,
// under --history, the bases of lifetime, the pull request's total. --json
// prints the verdict alone, and says whether the rows are the demo's
// recorded run, as recording tells it. The verdict holds no word of an
// estimate that is missing, so a warning says it there.
func printVerdict(stdout io.Writer, verdict policy.Verdict, lifetime *comment.Lifetime, recording bool, flags policyFlags) error {
	if flags.json {
		if note := readEstimateNote(flags.rows, flags.warnings); note != nil && note.Failed() {
			fmt.Fprintf(flags.warnings, "costroid: warning: an estimate for %s is not available: %s. The verdict judges the rows that are there\n", flags.rows, note.Sentence())
		}
		named := namedVerdict{Schema: policySchema, Verdict: verdict}
		if recording {
			origin := policy.OriginRecording
			named.RowsOrigin = &origin
		}
		encoded, err := json.MarshalIndent(named, "", "  ")
		if err != nil {
			return fmt.Errorf("encode the verdict: %w", err)
		}
		_, err = fmt.Fprintf(stdout, "%s\n", encoded)
		return err
	}
	file, err := flags.rows.open()
	if err != nil {
		return err
	}
	defer file.Close()
	ledger, err := comment.ReadRows(file)
	if err != nil {
		return err
	}
	report := comment.Input{Ledger: ledger, State: comment.Reported, Verdict: &verdict, Lifetime: lifetime, Amounts: comment.AmountsShown,
		EstimateNote: noteBeside(flags.rows, ledger, flags.warnings), OwnBranch: onOwnBranch()}
	if ledger.Rows == 0 {
		report.State, report.Reason = comment.NoRows, comment.EmptyRowsFile
		if failed := report.EstimateNote != nil && report.EstimateNote.Failed(); !readRunReason(flags.rows, flags.warnings).read && (failed || onlyEstimates(report)) {
			// The rows are of a plan alone: no agent ran.
			report = withAgentResult(report, noAgentRuns, flags.warnings)
		}
	}
	// The lines are the comment's, which marks a key as code. A terminal
	// and a pipe show no Markdown, so the marks are taken off.
	var lines []string
	for _, line := range comment.VerdictLines(report, comment.LocalConfig(flags.config)) {
		lines = append(lines, plainText(line))
	}
	lines = append(lines, comment.VerdictSentence(report))
	// A program reads one sentence a line. At a terminal each sentence is
	// wrapped for the person there, a blank line apart, so the last
	// paragraph is the verdict sentence. What the command said above them,
	// a warning or the note on a recording, is one more thing a paragraph
	// stands a blank line under.
	if cli.AtTerminal(stdout) {
		for i, line := range lines {
			lines[i] = strings.TrimSuffix(wrap(line, terminalWidth), "\n")
		}
		apart := ""
		if cli.AtTerminal(flags.warnings) && cli.Said(flags.warnings) {
			apart = "\n"
		}
		_, err = fmt.Fprintln(stdout, apart+strings.Join(lines, "\n\n"))
		return err
	}
	_, err = fmt.Fprintln(stdout, strings.Join(lines, "\n"))
	return err
}
