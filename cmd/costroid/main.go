// Command costroid is the cost check for pull requests.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/cicontext"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/gateway"
	"github.com/Costroid/costroid/internal/infra/helmfile"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/reason"
	"github.com/Costroid/costroid/internal/run"
	"github.com/Costroid/costroid/internal/status"
)

// The codes a command exits with are internal/cli's, under the names this
// package returns them by.
const (
	exitRejected   = cli.ExitFailed
	exitUsage      = cli.ExitUsage
	exitBudgetStop = cli.ExitCapped
	exitFailure    = cli.ExitCouldNot
)

const (
	billingAccountVariable = "COSTROID_BILLING_ACCOUNT"
	credentialVariable     = "COSTROID_CREDENTIAL"
	// maxAccount is the row contract's limit on a text column.
	maxAccount = 512
)

// version is set at link time.
var version = "dev"

func main() {
	if code, child := policy.PackChild(); child {
		os.Exit(code)
	}
	if code, child := helmfile.Child(); child {
		os.Exit(code)
	}
	os.Exit(cli.Main(func(ctx context.Context) int {
		return dispatch(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	}))
}

// dispatch runs one command line. What the command prints because it was
// asked to goes to stdout. What it says about its work goes to stderr, which
// --quiet holds to warnings and errors.
func dispatch(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	stderr = cli.NewMessages(stderr)
	std := stdio{stdin: stdin, stdout: stdout, stderr: stderr}
	if len(args) == 0 {
		// No command is a wrong command line, so the usage goes where a
		// command that exits 2 says why: costroid help prints it on stdout.
		fmt.Fprint(stderr, usage)
		return exitUsage
	}
	switch name := args[0]; {
	case name == "help":
		return helpCommand(ctx, args[1:], std)
	case isHelpFlag(name):
		return helpCommand(ctx, nil, std)
	case name == "--version":
		return versionCommand(ctx, args[1:], std)
	case strings.HasPrefix(name, "-"):
		return flagBeforeCommand(args, stderr)
	}
	entry, ok := lookup(args[0])
	if !ok {
		return unknownCommand(args[0], stderr)
	}
	cli.About(stderr, section(entry.name))
	if len(args) > 1 && isHelpFlag(args[1]) {
		fmt.Fprint(stdout, entry.help)
		return 0
	}
	return entry.run(ctx, args[1:], std)
}

// accountFlags are the two columns a caller states about who a run spends on.
type accountFlags struct {
	billing    *string
	credential *string
}

func addAccountFlags(set *flag.FlagSet) accountFlags {
	return accountFlags{
		billing:    set.String("billing-account", os.Getenv(billingAccountVariable), "the account the run is billed to"),
		credential: set.String("credential", os.Getenv(credentialVariable), "the id of the key, workspace or project the run spends on"),
	}
}

func (a accountFlags) check() error {
	if utf8.RuneCountInString(*a.billing) > maxAccount {
		return fmt.Errorf("--billing-account must be at most %d characters", maxAccount)
	}
	if utf8.RuneCountInString(*a.credential) > maxAccount {
		return fmt.Errorf("--credential must be at most %d characters", maxAccount)
	}
	if focus.ReadsLikeKey(*a.credential) {
		return errors.New("--credential takes the key's id, never the key: this value reads like a key")
	}
	return nil
}

var runHelp = cli.Page{
	Command: "run",
	Summary: "run runs a coding agent under a cap and writes what the run cost as FOCUS rows.",
	Usage: []string{
		"costroid run --budget-usd N [--out FILE] [--agent NAME]",
		"             [--billing-account ID] [--credential ID]",
		"             [--tag KEY=VALUE]... [--focus-profile strict]",
		"             [--gateway URL --gateway-key-file F] [--json] -- <agent command>",
	},
	Examples: []string{
		`costroid run --budget-usd 5 -- claude -p "Fix the failing test."`,
		`costroid run --budget-usd 5 --out rows.jsonl -- codex exec "Review the diff."`,
		"costroid run --budget-usd 5 --agent codex-sdk --json -- node dist/agent.js",
	},
	Flags: slices.Concat([]cli.Row{
		{"--budget-usd N", "the run's cap in USD"},
		{"--out FILE", "the file the FOCUS rows go to, as JSON lines: " + defaultRowsFile + " when not given"},
		{"--agent NAME", "the agent, when the command's name does not say: " + strings.Join(run.Agents, ", ")},
	}, accountFlagRows, rowFlagRows, []cli.Row{
		{"--gateway URL", "the LiteLLM gateway the agent runs through"},
		{"--gateway-key-file F", "the file costroid gateway request wrote the run's key to"},
		{"--json", "print the result object on stdout, and the agent's stream on stderr"},
	}),
	Sections: []cli.Section{
		{Heading: "The agent command", Body: []cli.Block{cli.Text(`The agent command is claude -p or codex exec. Costroid adds the flags it needs. At a terminal it prints the agent's answer, and into a file or a pipe every line the agent writes.

--agent names the agent when the command's name does not: claude-code or codex
for a command that starts the agent through npx, bunx or node, with the flags
placed after the package or script; claude-code-sdk or codex-sdk for a program
that runs the agent through its SDK. An SDK program runs as it is, and its
output is not read. The rows come from every Claude Code session or Codex
thread the program started while it ran. A claude-code-sdk run grades none
unless a gateway holds it, because the budget sits in the program's own
maxBudgetUsd. A codex-sdk run stops the program at the cap, as codex exec does.`)}},
		{Heading: "The rows", Body: []cli.Block{cli.Text(`--out names the file the rows go to. Without it, run writes
costroid-rows.jsonl in the working directory and says so on stderr.`), accountHelp, rowFlagsHelp, ciHelp}},
		{Heading: "A gateway", Body: []cli.Block{cli.Text(`--gateway and --gateway-key-file run Claude Code through a LiteLLM gateway on
the run's own key, which costroid gateway request drew and costroid gateway
mint registered. Without them, COSTROID_GATEWAY_URL and
COSTROID_GATEWAY_KEY_FILE do. run waits for the key, reads it back, and gives
the agent the gateway's URL and the key in place of any provider credential.
The key's id fills SubAccountId. The rows read gateway-precheck when the key
has a budget at or under --budget-usd, an expiry, a parallel-request limit, a
largest request and this run's id, and when the gateway's store answered
before, during and after the run. Otherwise they read none and say why.
costroid gateway help describes the other steps.`)}},
		{Heading: "The result object", Body: []cli.Block{cli.Text(`--json prints one result object on stdout when run ends: figures per currency
and basis, token counts by class, grades, the cap and what is left or over, and
a reason when there are no figures. The agent's stream then goes to stderr,
and the object says why run wrote no rows when it wrote none. run prints no
object when it exits 125 before it creates the rows file. https://docs.costroid.com/agents
describes the object.`), resultFileHelp}},
		{Heading: "The status file", Body: []cli.Block{statusFileHelp}},
		{Heading: "What it leaves", Body: []cli.Block{cli.Text(`run leaves the rows file and the result object beside it, and names both in
one line of its summary. A run of Claude Code also leaves costroid-run.lock,
an empty file, in the agent's config directory: CLAUDE_CONFIG_DIR, or .claude
in your home directory, which run creates when it is not there. The file is
the lock that holds one run to that directory, and it stays after the run:
a second run that had opened a lock file since removed would hold nothing.`)}},
	},
	Environment: []cli.Block{cli.Rows(slices.Concat(accountEnvironment, []cli.Row{
		{gatewayURLVar, "the gateway, when --gateway is not given"},
		{gatewayKeyFileVar, "the key file, when --gateway-key-file is not given"},
		{status.FileVariable, "where the status file goes"},
		{"RUNNER_TEMP", "where costroid-status.json goes when " + status.FileVariable + " is unset"},
		{cicontext.ResourceAttributesVariable, "the attributes the agent already has, which run adds to"},
		ciEnvironment,
	}))},
	Exits: []cli.Row{
		{"the agent's own", "the run finished, or the agent stopped itself: every code below 124 is the agent's"},
		{"124", "costroid stopped the agent at the cap"},
		{"125", "costroid could not run the agent or record the run, or the command line is wrong, which is 2 on every other command"},
	},
	Docs: "adapters",
}.String()

type runFlags struct {
	agent   string
	budget  decimal.Decimal
	out     string
	account accountFlags
	// shape is what --tag and --focus-profile add to every row.
	shape focus.Shape
	argv  []string
	json  bool
	// gateway and gatewayKeyFile are both set, or neither.
	gateway, gatewayKeyFile string
}

func parseRun(args []string, stdout, stderr io.Writer) (runFlags, error) {
	set := flag.NewFlagSet("run", flag.ContinueOnError)
	budget := set.String("budget-usd", "", "the run's cap in USD")
	agent := set.String("agent", "", "the agent, when the command's name does not say: "+strings.Join(run.Agents, ", "))
	out := set.String("out", "", "the file the FOCUS rows go to, as JSON lines: "+defaultRowsFile+" when not given")
	asJSON := set.Bool("json", false, "print the result object on stdout, and the agent's stream on stderr")
	gatewayURL := set.String("gateway", os.Getenv(gatewayURLVar), "the LiteLLM gateway the agent runs through")
	keyFile := set.String("gateway-key-file", os.Getenv(gatewayKeyFileVar), "the file costroid gateway request wrote the run's key to")
	account := addAccountFlags(set)
	shaping := addRowFlags(set)
	// The words after the flags are the agent's command line, whose flags are
	// the agent's.
	if err := parseLeadingFlags(set, args, runHelp, stdout, stderr); err != nil {
		return runFlags{}, err
	}
	if (*gatewayURL == "") != (*keyFile == "") {
		return runFlags{}, errors.New("--gateway and --gateway-key-file go together")
	}
	if *agent != "" && !slices.Contains(run.Agents, *agent) {
		return runFlags{}, fmt.Errorf("--agent takes %s, not %q", strings.Join(run.Agents, ", "), *agent)
	}
	if missing := missingRunArguments(*budget, set.NArg()); missing != "" {
		return runFlags{}, errors.New("run needs " + missing)
	}
	amount, err := decimal.Parse(*budget)
	if err != nil || amount.Sign() <= 0 {
		return runFlags{}, fmt.Errorf(budgetForm, *budget)
	}
	if err := account.check(); err != nil {
		return runFlags{}, err
	}
	shape, err := shaping.shape()
	if err != nil {
		return runFlags{}, err
	}
	// A command no adapter reads is refused before the rows file exists, so
	// no empty file is left to read as a run that printed no usage.
	if *agent == "" {
		if _, err := run.AgentFor(set.Args()); err != nil {
			return runFlags{}, cli.Stopped(filepath.Base(set.Arg(0))+" is not an agent costroid run reads", "It reads "+strings.Join(run.Agents, ", ")+".", "Name the one the command starts with --agent.")
		}
	}
	if *out == "" {
		*out = defaultRowsFile
		cli.Say(stderr, "costroid: no --out was given, so the rows go to %s in the working directory\n", defaultRowsFile)
	}
	return runFlags{
		agent: *agent, budget: amount, out: *out, account: account, shape: shape, argv: set.Args(), json: *asJSON,
		gateway: *gatewayURL, gatewayKeyFile: *keyFile,
	}, nil
}

// budgetForm says what --budget-usd takes, to a value it does not.
const budgetForm = "--budget-usd is an amount in USD above 0, such as 5 or 2.50, not %q"

// defaultRowsFile is where run writes the rows when --out names no file: the
// name the action's run stage gives them.
const defaultRowsFile = "costroid-rows.jsonl"

// missingRunArguments names each of run's required arguments that is absent,
// empty when none is.
func missingRunArguments(budget string, commandWords int) string {
	var missing []string
	if budget == "" {
		missing = append(missing, "--budget-usd")
	}
	if commandWords == 0 {
		missing = append(missing, "an agent command after --")
	}
	switch len(missing) {
	case 0:
		return ""
	case 1:
		return missing[0]
	}
	return strings.Join(missing[:len(missing)-1], ", ") + " and " + missing[len(missing)-1]
}

// readCI never stops a run: a job whose event file cannot be read still spends
// money, and its rows still need writing.
func readCI(stderr io.Writer) cicontext.Context {
	context, err := cicontext.Read(os.Getenv)
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: the rows state no pull request: %v\n", err)
	}
	return context
}

func runCommand(ctx context.Context, args []string, std stdio) int {
	stdin, stdout, stderr := std.stdin, std.stdout, std.stderr
	flags, err := parseRun(args, stdout, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return runFailed(stderr, cli.Mistaken("run", err))
	}
	pinned, err := catalog.Load()
	if err != nil {
		return runFailed(stderr, err)
	}
	// An object an earlier run left would give this run's rows its reason.
	if err := os.Remove(runResultPath(flags.out)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return runFailed(stderr, err)
	}
	rows, err := os.Create(flags.out)
	if err != nil {
		return runFailed(stderr, err)
	}
	// Under --json stdout carries the result object alone.
	agentOutput := stdout
	if flags.json {
		agentOutput = cli.Under(stderr)
	}
	ci := readCI(stderr)
	record := runRecord{out: flags.out, budget: &flags.budget, head: ci.Head, json: flags.json, ciRun: ciRunFromEnvironment(os.Getenv)}
	session, err := gatewaySession(flags)
	if err != nil {
		cli.Explain(stderr, cli.Without("run", errors.Join(err, rows.Close())))
		recordRunResult(stdout, stderr, record)
		return exitFailure
	}
	// Ctrl-C ends the context, and run.Run then stops the agent's process
	// group: SIGTERM, and SIGKILL once the grace has passed. costroid waits
	// for that, and for the rows of what the agent spent, before it exits.
	forget := cli.OnInterrupt(cli.Interrupt{Wait: agentGrace + recordWait, Doing: "stopping " + filepath.Base(flags.argv[0])})
	defer forget()
	result, err := run.Run(ctx, run.Options{
		Grace:          agentGrace,
		Agent:          flags.agent,
		Argv:           flags.argv,
		Budget:         flags.budget,
		BillingAccount: *flags.account.billing,
		Credential:     *flags.account.credential,
		CI:             ci,
		Rows:           focus.Shaped(rows, withWorkload(flags.shape, policy.ConfigFromFile(configFile), stderr)),
		Stdin:          stdin,
		Stdout:         agentOutput,
		AnswerOnly:     !flags.json && cli.AtTerminal(stdout),
		Stderr:         cli.Under(stderr),
		Catalog:        pinned,
		Names:          runNames(pinned, stderr),
		Gateway:        session,
		// The agent can work for minutes and print nothing, so run says it
		// is starting it, by the name and with the cap the summary states.
		Starting: func(agent string) {
			cli.Say(stderr, "costroid: running %s under a cap of %s\n", agent, comment.Money(runCurrency, flags.budget.String()))
		},
	})
	if closeErr := rows.Close(); err == nil && closeErr != nil {
		err = fmt.Errorf("close %s: %w", flags.out, closeErr)
	}
	record.reason, record.agentError, record.agentStated = result.Reason, result.AgentError, result.Report.AgentStated
	if err != nil {
		cli.Explain(stderr, cli.Without("run", err))
		recordRunResult(stdout, stderr, record.failed(err))
		return exitFailure
	}
	// The object is written before the summary, so the line that names the
	// rows names it only when it is there.
	summarize(stderr, flags, pinned.Version(), result, recordRunResult(stdout, stderr, record))
	if result.Stopped {
		return exitBudgetStop
	}
	return result.AgentExit
}

const (
	// agentGrace is how long an agent that run stops has before SIGKILL, at
	// the cap and at an interrupt.
	agentGrace = 5 * time.Second
	// recordWait is how long an interrupt waits, past the grace, for run to
	// stop what the agent left and write the rows.
	recordWait = 5 * time.Second
)

// runFailed explains what stopped run before the agent started. Every code
// below exitBudgetStop is the agent's, so run's own mistakes, a wrong command
// line among them, exit above them: a caller can tell the agent's 2 from
// costroid's.
func runFailed(stderr io.Writer, err error) int {
	cli.Explain(stderr, err)
	return exitFailure
}

// gatewaySession reads the run's key from its file. The key goes to the agent
// alone, and no line costroid prints holds it.
func gatewaySession(flags runFlags) (*gateway.Session, error) {
	if flags.gateway == "" {
		return nil, nil
	}
	key, err := os.ReadFile(flags.gatewayKeyFile)
	if err != nil {
		return nil, fmt.Errorf("read the gateway key: %w", err)
	}
	return &gateway.Session{
		Client: gateway.NewClient(flags.gateway),
		Key:    strings.TrimSpace(string(key)),
		Wait:   gatewayKeyWait,
		Every:  gatewayProbeEvery,
		Poll:   gatewayPoll,
		Settle: gatewaySpendSettle,
		Stable: gatewaySpendStable,
	}, nil
}

// runResultPath is where run writes its result object: beside the rows file,
// named after it, so whatever carries the rows can carry the object, and two
// rows files in one directory never share one.
func runResultPath(rows string) string {
	return strings.TrimSuffix(rows, filepath.Ext(rows)) + ".run.json"
}

// runRecord is what the result object beside the rows states about a run that
// created its rows file, whether or not it wrote a row.
type runRecord struct {
	out    string
	budget *decimal.Decimal
	head   string
	reason reason.Reason
	// readerLine is the reader's first error line, with reader_refused.
	readerLine string
	// agentError is the class of error the agent ended in, empty for none.
	agentError adapter.AgentError
	// ciRun is the CI run the environment names, nil when it names none.
	ciRun *comment.BlockCIRun
	// agentStated is the agent's own figure for the run, nil when it states
	// none.
	agentStated *adapter.Stated
	json        bool
}

// failed adds what err says about a run that ended before its rows were
// written: a reader that refused the stream names its first error line.
func (r runRecord) failed(err error) runRecord {
	var reader *run.ReaderError
	if errors.As(err, &reader) {
		r.reason = reason.ReaderRefused
		r.readerLine = reason.ReaderLine(reader.Err.Error())
	}
	return r
}

// recordRunResult writes the result object beside the rows, where the report
// reads the run's reason, and prints it under --json. A file that cannot be
// written costs the report the reason and nothing else, so it is a warning.
// It answers the file it wrote, empty when it wrote none.
func recordRunResult(stdout, stderr io.Writer, record runRecord) string {
	object, err := runResult(stderr, record)
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: %v\n", err)
		return ""
	}
	written := runResultPath(record.out)
	if err := writeNew(written, object+"\n"); err != nil {
		fmt.Fprintf(stderr, "costroid: warning: the run's result object was not written: %v\n", err)
		written = ""
	}
	if record.json {
		if _, err := fmt.Fprintln(stdout, object); err != nil {
			fmt.Fprintf(stderr, "costroid: warning: %v\n", fmt.Errorf("print the result: %w", err))
		}
	}
	return written
}

// writeNew creates path and fails if anything is there, so a link the agent
// left in its place is never followed.
func writeNew(path, text string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = file.WriteString(text)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}

// runResult is the result object of the rows the run wrote, read as the
// report reads them, with the run's reason when it wrote none. No check has
// concluded on them yet.
func runResult(stderr io.Writer, record runRecord) (string, error) {
	rows, err := readReportRows(rowsFile{path: record.out})
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: %v\n", err)
	}
	input := comment.Input{
		Ledger:         rows.ledger,
		State:          rows.state,
		Reason:         rows.reason,
		ReasonLine:     rows.line,
		RunReason:      record.reason,
		ReaderLine:     record.readerLine,
		AgentError:     record.agentError,
		CIRun:          record.ciRun,
		HeadSHA:        record.head,
		Budget:         record.budget,
		Amounts:        comment.AmountsShown,
		BeforeCheck:    true,
		RowsSHA256:     rows.rowsSHA256,
		RowsFileSHA256: rows.fileSHA256,
		AgentStated:    record.agentStated,
	}
	return comment.Result(input)
}

// runCurrency is the currency of a run's cap and of the cost it is held to.
const runCurrency = "USD"

// summarize prints what a run recorded: its rows and the result object beside
// them, its cost, the cap --budget-usd set and how far the cap held. An amount
// is drawn as the comment draws it. The note stands without its grade's id,
// which the rows and the result object keep. --quiet drops every line but the
// warnings.
func summarize(w io.Writer, flags runFlags, catalogVersion string, result run.Result, object string) {
	report := result.Report
	summarizeRows(w, flags.out, object, catalogVersion, result, flags.budget)
	held := strings.TrimPrefix(result.Enforcement.Note, result.Enforcement.Grade+": ")
	cli.Say(w, "costroid: cap %s (%s)\n", comment.Money(runCurrency, flags.budget.String()), held)
	if result.Stopped {
		cli.Say(w, "costroid: stopped the agent at the cap\n")
	} else if report.CapStop {
		cli.Say(w, "costroid: %s stopped itself at the cap\n", result.Agent)
	}
	if over := result.ListTotal.Sub(flags.budget); over.Sign() > 0 {
		cli.Say(w, "costroid: over the cap by %s\n", comment.Cents(runCurrency, over.String()))
	}
	// The sheet's highest price can take a run to its cap that the model's own
	// would not. The warning on that price says what to do.
	atOwnPrice := !slices.ContainsFunc(result.FallbackModels, func(model run.FallbackModel) bool { return model.StandIn == "" })
	if (result.Stopped || report.CapStop) && atOwnPrice {
		cli.Say(w, "costroid: the agent's work may be unfinished: if a run needs more, raise its cap, which is --budget-usd, or budget-usd in the action\n")
	}
	warnAccount(w, flags.account)
	for _, warning := range report.Warnings {
		fmt.Fprintf(w, "costroid: warning: %s\n", warning)
	}
}

// summarizeRows names every file the run left beside what it holds: the rows,
// and object, the result object, unless it is empty because none was written.
// The cost is drawn beside most, the cap the run had.
func summarizeRows(w io.Writer, out, object, catalogVersion string, result run.Result, most ...decimal.Decimal) {
	report := result.Report
	// A run-grain entry is one model's total for the whole run, so the count is
	// of models, never of runs.
	if count := len(report.Requests); count > 0 && report.Requests[0].Grain == adapter.PerRun {
		cli.Say(w, "costroid: %s, one run, %d %s\n", result.Agent, count, plural("model", count))
	} else {
		cli.Say(w, "costroid: %s, %d %s\n", result.Agent, count, noun(result, count))
	}
	if object == "" {
		cli.Say(w, "costroid: %d rows in %s, catalog %s\n", result.Rows, out, catalogVersion)
	} else {
		cli.Say(w, "costroid: %d rows in %s, catalog %s, and the result object in %s\n", result.Rows, out, catalogVersion, object)
	}
	// A run with no rows measured nothing, so it states no cost.
	if result.Rows > 0 {
		cli.Say(w, "costroid: %s at list (%s)\n", comment.Cents(runCurrency, result.ListTotal.String(), most...), comment.BasisLabel(string(report.CostBasis), result.UnpricedSearches > 0, result.PricedSearches))
	}
	warnSearches(w, result, most...)
	for _, model := range result.FallbackModels {
		warnFallback(w, catalogVersion, model)
	}
}

// warnSearches says how many web searches the run's cost leaves out, because
// the catalog states no price for them. A warning, so --quiet keeps it.
func warnSearches(w io.Writer, result run.Result, most ...decimal.Decimal) {
	if result.UnpricedSearches > 0 {
		fmt.Fprintf(w, "costroid: warning: web searches left out of %s: %d, and the catalog states no price for them, so the run cost more than that\n",
			comment.Cents(runCurrency, result.ListTotal.String(), most...), result.UnpricedSearches)
	}
}

// warnFallback says whose price a model's cost rests on when the catalog holds
// none for it, and what gives it its own. A warning, so --quiet keeps it.
func warnFallback(w io.Writer, catalogVersion string, model run.FallbackModel) {
	const cost = "so the sheet's highest price priced it and the cost can read several times too high: install the newest release"
	if model.EndedOn != "" {
		fmt.Fprintf(w, "costroid: warning: catalog %s's price for %s ended on %s, %s\n", catalogVersion, model.Name, model.EndedOn, cost)
		return
	}
	if model.StandIn != "" {
		fmt.Fprintf(w, "costroid: warning: catalog %s holds no price for %s, so it is priced as %s, the nearest version it has a price for, and the provider can charge more or less: install the newest release\n", catalogVersion, model.Name, model.StandIn)
		return
	}
	fmt.Fprintf(w, "costroid: warning: catalog %s holds no price for %s in a tier and token class it used, %s, or, if the name is your gateway's or cloud's own, say which model it is under prices.models in %s\n", catalogVersion, model.Name, cost, configFile)
}

// warnAccount says the rows name no billing account: as a warning in CI, and
// as a note on a run outside CI.
func warnAccount(w io.Writer, account accountFlags) {
	switch {
	case *account.billing != "":
	case cicontext.Detect(os.Getenv) == cicontext.NoSystem:
		cli.Say(w, "costroid: note: BillingAccountId reads unknown, which is fine on your own machine: a ledger needs --billing-account or %s\n", billingAccountVariable)
	default:
		fmt.Fprintf(w, "costroid: warning: BillingAccountId reads unknown: pass --billing-account or set %s\n", billingAccountVariable)
	}
}

func noun(result run.Result, count int) string {
	word := "request"
	if len(result.Report.Requests) > 0 {
		word = string(result.Report.Requests[0].Grain)
	}
	if count == 1 {
		return word
	}
	return word + "s"
}

func plural(word string, count int) string {
	if count == 1 {
		return word
	}
	return word + "s"
}
