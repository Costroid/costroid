package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/reconcile"
	"github.com/Costroid/costroid/internal/server"
)

// command is one entry of the dispatch table. A new command is a file with its
// function and help, and one line here.
type command struct {
	name string
	// where is the group costroid help lists the command under.
	where group
	// does is the command's line there.
	does string
	// help is what costroid help <name> prints.
	help string
	run  runner
	// subcommands says the command takes a subcommand, which costroid help
	// reads after its name.
	subcommands bool
}

// group is where a command runs, or what it speaks to.
type group int

const (
	startHere group = iota
	onYourMachine
	inAWorkflowJob
	toAPlatform
	forALedger
)

// groupNames head the groups. costroid help sets those after the first two
// abreast, in this order.
var groupNames = []string{"Start here", "On your machine", "In a workflow job", "To a platform or a provider", "For a ledger of your own"}

type runner func(ctx context.Context, args []string, std stdio) int

type stdio struct {
	stdin          io.Reader
	stdout, stderr io.Writer
}

// commands lists each group's commands in the order they are printed. The
// first group holds the three that take a new user to a first pull request, in
// the order to run them.
var commands = []command{
	{name: "demo", where: startHere, does: "print an example comment, with nothing set up", help: demoHelp, run: withOutputs(demoCommand)},
	{name: "init", where: startHere, does: "write the workflow that posts one on your pull requests", help: initHelp, run: initCommand},
	{name: "doctor", where: startHere, does: "check the repository before its first pull request", help: doctorHelp, run: withOutputs(doctorCommand)},
	{name: "lint", where: onYourMachine, does: "judge agent workflows", help: lintHelp, run: withoutContext(lintCommand)},
	{name: "run", where: onYourMachine, does: "run an agent under a cap", help: runHelp, run: runCommand},
	{name: "infra", where: onYourMachine, does: "price a Terraform plan", help: infraUsage, run: infraCommand, subcommands: true},
	{name: "policy", where: onYourMachine, does: "give the verdict offline", help: policyHelp, run: policyCommand},
	{name: "receipt", where: onYourMachine, does: "price your own sessions", help: receiptHelp, run: withoutContext(receiptCommand), subcommands: true},
	{name: "sessions", where: onYourMachine, does: "price your past weeks", help: sessionsHelp, run: withoutContext(sessionsCommand)},
	{name: "validate", where: onYourMachine, does: "check costroid.yml", help: validateHelp, run: validateCommand},
	{name: "version", where: onYourMachine, does: "print the release", help: versionHelp, run: versionCommand},
	{name: "report", where: inAWorkflowJob, does: "post the check and comment", help: reportHelp, run: reportCommand},
	{name: "ingest-run", where: inAWorkflowJob, does: "write rows after a run", help: ingestRunHelp, run: withoutContext(ingestRunCommand)},
	{name: "follow-up", where: inAWorkflowJob, does: "post a fork's check", help: followUpHelp, run: followUpCommand},
	{name: "approve", where: inAWorkflowJob, does: "post an approved check", help: approveHelp, run: withOutputs(approveCommand)},
	{name: "review", where: inAWorkflowJob, does: "post the agent's answer", help: reviewHelp, run: withOutputs(reviewCommand)},
	{name: "result", where: inAWorkflowJob, does: "print a check's result", help: resultHelp, run: withOutputs(resultCommand)},
	{name: "mcp", where: inAWorkflowJob, does: "answer an agent over MCP", help: mcpHelp, run: mcpCommand},
	{name: "lint-recipes", where: inAWorkflowJob, does: "check Costroid's recipes", help: lintRecipesHelp, run: withoutContext(lintRecipes)},
	{name: "export", where: toAPlatform, does: "send or convert rows", help: exportHelp, run: exportCommand},
	{name: "merged", where: toAPlatform, does: "send merge facts", help: mergedHelp, run: mergedCommand},
	{name: "connect", where: toAPlatform, does: "bind an owner", help: connectHelp, run: connectCommand},
	{name: "emit-otlp", where: toAPlatform, does: "send rows as OTLP spans", help: emitOTLPHelp, run: emitOTLPCommand},
	{name: "prices", where: toAPlatform, does: "build price shards", help: pricesUsage, run: withOutputs(pricesCommand), subcommands: true},
	{name: "bill", where: toAPlatform, does: "bring a provider's bill", help: billHelp, run: billCommand},
	{name: "units", where: toAPlatform, does: "send a day's counts", help: unitsHelp, run: unitsCommand, subcommands: true},
	{name: "reconcile", where: forALedger, does: "compare with a provider", help: reconcileHelp, run: reconcileWithProvider},
	{name: "serve", where: forALedger, does: "run the ingest service", help: server.ServeUsage, run: withOutputs(server.Main)},
	{name: "keys", where: forALedger, does: "issue and revoke keys", help: server.KeysUsage, run: withOutputs(server.KeysMain), subcommands: true},
	{name: "egress", where: forALedger, does: "report outbound calls", help: server.EgressUsage, run: withOutputs(server.EgressMain), subcommands: true},
	{name: "gateway", where: forALedger, does: "give a run its own key", help: gatewayUsage, run: withOutputs(gatewayCommand), subcommands: true},
	{name: "app", where: forALedger, does: "register the GitHub App", help: appHelp, run: appCommand, subcommands: true},
}

// sections names, for each command that has one, the section of the
// troubleshooting page that lists the command's lines. An error of the
// command that names no next step ends on its address. export and ingest-run
// name another once they know what they were asked for.
var sections = map[string]string{
	"doctor":     "checking-a-repository",
	"run":        "running-the-agent",
	"receipt":    "printing-a-receipt",
	"sessions":   "adding-up-past-sessions",
	"validate":   "costroidyml",
	"report":     "posting-the-report",
	"ingest-run": "reading-a-claude-code-action-run",
	"follow-up":  "posting-the-report",
	"approve":    "posting-the-report",
	"review":     "posting-the-agents-answer",
	"export":     "sending-rows-to-costroid-platform",
	"merged":     "sending-merge-facts-to-costroid-platform",
	"connect":    "connecting-to-costroid-platform",
	"emit-otlp":  "sending-spans-over-otlp",
	"app":        "registering-the-github-app",
	"prices":     "building-price-shards",
	"infra":      "estimating-a-terraform-plan",
	"bill":       "bringing-a-providers-bill",
	"units":      "sending-the-counts-of-a-day",
}

// otherCommands is the section for the lines of a command that has none of
// its own.
const otherCommands = "other-commands"

func section(command string) string {
	if named, ok := sections[command]; ok {
		return named
	}
	return otherCommands
}

func withOutputs(fn func(ctx context.Context, args []string, stdout, stderr io.Writer) int) runner {
	return func(ctx context.Context, args []string, std stdio) int { return fn(ctx, args, std.stdout, std.stderr) }
}

func withoutContext(fn func(args []string, stdout, stderr io.Writer) int) runner {
	return func(_ context.Context, args []string, std stdio) int { return fn(args, std.stdout, std.stderr) }
}

// reconcileWithProvider reads the admin key from the environment and asks the
// provider's API.
func reconcileWithProvider(ctx context.Context, args []string, std stdio) int {
	return reconcileCommand(ctx, args, os.Getenv, asking(reconcile.NewClient(), std.stderr), time.Now, std)
}

func lookup(name string) (command, bool) {
	for _, entry := range commands {
		if entry.name == name {
			return entry, true
		}
	}
	return command{}, false
}

// usage prints as the bare call and everyCommand as costroid help. The String
// method of each builds it from the table.
var (
	usage        bareCall
	everyCommand commandList
)

type (
	bareCall    struct{}
	commandList struct{}
)

const purpose = "Costroid is the cost check for pull requests.\n"

// String gives one line of purpose, the commands to start with, those that a
// person runs on their own machine, and where the rest are listed. A command
// that runs elsewhere takes no line here, so the bare call stays one screen
// however many of those there are.
func (bareCall) String() string {
	return purpose + firstCommands() +
		"\n" + strings.Join(groupLines(onYourMachine), "\n") + "\n" +
		"\nEvery command:         costroid help\n" +
		"Help for one command:  costroid help <command>\n" +
		"Documentation:         " + cli.Documentation + "\n"
}

// String gives one line of purpose, every command once under its group with
// what it does, how to read a command's help, and where the documentation is.
func (commandList) String() string {
	var text strings.Builder
	text.WriteString(purpose + firstCommands())
	// blocks holds one more than the groups that stand abreast when their
	// count is odd, so the last group has an empty block beside it.
	var blocks [][]string
	for where := onYourMachine; int(where) < len(groupNames); where++ {
		blocks = append(blocks, groupLines(where))
	}
	if len(blocks)%2 == 1 {
		blocks = append(blocks, nil)
	}
	left := 0
	for where := 0; where < len(blocks); where += 2 {
		for _, line := range blocks[where] {
			left = max(left, len(line))
		}
	}
	for where := 0; where < len(blocks); where += 2 {
		text.WriteString("\n")
		for i := range max(len(blocks[where]), len(blocks[where+1])) {
			text.WriteString(strings.TrimRight(fmt.Sprintf("%-*s  %s", left, line(blocks[where], i), line(blocks[where+1], i)), " ") + "\n")
		}
	}
	text.WriteString("\nHelp for one command:  costroid help <command>\n")
	text.WriteString("Documentation:         " + cli.Documentation + "\n")
	return text.String()
}

// firstCommands is the block that opens both. It names each command as it is
// typed.
func firstCommands() string {
	lines := groupLines(startHere)
	for i := range lines[1:] {
		lines[i+1] = "  costroid " + strings.TrimPrefix(lines[i+1], "  ")
	}
	return "\n" + strings.Join(lines, "\n") + "\n"
}

// groupLines gives a group's heading, then each of its commands beside what
// it does.
func groupLines(where group) []string {
	widest := 0
	for _, entry := range commands {
		if entry.where == where {
			widest = max(widest, len(entry.name))
		}
	}
	lines := []string{groupNames[where]}
	for _, entry := range commands {
		if entry.where == where {
			lines = append(lines, fmt.Sprintf("  %-*s  %s", widest, entry.name, entry.does))
		}
	}
	return lines
}

// line answers the line at index i, empty past the last.
func line(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return ""
}

// The line a command that succeeded ends on names the command a person runs
// next, on standard error, where --quiet drops it. demo ends on the verdict
// sentence, so its line stands above that. On GitLab the noun is the host's,
// a merge request. No command of costroid's opens one, there or on Azure
// DevOps, so doctor's line on either names the page. validate names the
// command that writes rows to try its file on, which works before any agent
// has run, and demo --out then names the command that holds them to it. Where
// no costroid.yml is in the directory yet, demo --out names the same command
// and no file: the verdict it gives says that none is there and which key
// sets a budget.
const (
	nextAfterDemo            = "Next: costroid init github --agent claude writes the workflow that posts this."
	nextAfterInit            = "Next: costroid doctor checks this repository before its first pull request."
	nextAfterInitOnGitLab    = "Next: costroid doctor checks this repository before its first merge request."
	nextAfterDoctor          = "Next: gh pr create --fill on a branch you pushed opens the first pull request."
	nextAfterDoctorOnGitLab  = "Next: open a merge request, as " + cli.Documentation + "/recipes#gitlab-ci says."
	nextAfterDoctorOnAzure   = "Next: open a pull request, as " + cli.Documentation + "/azure-devops says."
	nextAfterDoctorOnJenkins = "Next: open a request, as " + cli.Documentation + "/other-build-systems says."
	nextAfterValidate        = "Next: costroid demo --out FILE writes a recorded run's rows to try this file on."
	nextAfterDemoRows        = "Next: costroid policy --rows FILE holds these rows to costroid.yml here."
	nextAfterDemoRowsAlone   = "Next: costroid policy --rows FILE gives the verdict on these rows."
	nextAfterSessions        = "Next: costroid init github --agent claude has each pull request state its cost."
)

// planAfterDemo stands under demo's next step, for a team whose pull requests
// change infrastructure and run no agent.
const planAfterDemo = "With --agent none, that workflow prices a Terraform plan and runs no agent."

// nextAfterDemoOut is demo --out's next step, with the file it has just
// written in place of FILE, as a shell reads it: the reader holds that file,
// so the line is the command to type. settings says a costroid.yml is in
// the directory for the rows to be held to.
func nextAfterDemoOut(path string, settings bool) string {
	next := nextAfterDemoRowsAlone
	if settings {
		next = nextAfterDemoRows
	}
	return strings.Replace(next, "FILE", cli.CommandLine([]string{path}), 1)
}

// printObject prints, under --json, one object on one line of stdout, which
// then holds nothing else.
func printObject(stdout io.Writer, object any) error {
	encoded, err := json.Marshal(object)
	if err == nil {
		_, err = fmt.Fprintf(stdout, "%s\n", encoded)
	}
	if err != nil {
		return fmt.Errorf("print the object: %w", err)
	}
	return nil
}

// standardInput is the path that names standard input where a command reads a
// file.
const standardInput = "-"

// standardInputName is what a line calls standard input.
const standardInputName = "standard input"

// readNamed reads the file at path, or stdin when path names it.
func readNamed(path string, stdin io.Reader) ([]byte, error) {
	if path == standardInput {
		return io.ReadAll(stdin)
	}
	return os.ReadFile(path)
}

// rowsFile is what --rows names: a file, or standard input for a dash.
// Standard input is read once, by hold, and every later reading is of those
// bytes. Nothing stands beside it: no result object, no note and no cache.
type rowsFile struct {
	path string
	// held is what standard input held, once hold has read it.
	held []byte
	// priced are the rows as a report holds them to a statement of model
	// names, nil when it priced no row again. Every later reading is of
	// these bytes, and the rows keep their name.
	priced []byte
	// otherCommit says that the rows are held without an estimate's, which is
	// of another commit, so no note of that estimate is read either.
	otherCommit bool
	// directory is what the directory holds that --rows names for a report
	// or an export, nil when it names none.
	directory *rowsDirectory
}

// hold reads standard input when a dash names the rows.
func (r *rowsFile) hold(stdin io.Reader) (err error) {
	if r.onStandardInput() {
		r.held, err = readNamed(r.path, stdin)
	}
	return err
}

func (r rowsFile) onStandardInput() bool { return r.path == standardInput }

// String names the rows in a line a command prints.
func (r rowsFile) String() string {
	if r.onStandardInput() {
		return standardInputName
	}
	return r.path
}

// kept ends a line about rows a platform did not take with clause, which
// names the file that is as it was. Standard input is no file to keep, so its
// line ends before the clause.
func (r rowsFile) kept(clause string) string {
	if r.onStandardInput() {
		return ""
	}
	return fmt.Sprintf(clause, r.path)
}

// read gives the rows whole.
func (r rowsFile) read() ([]byte, error) {
	switch {
	case r.priced != nil:
		return r.priced, nil
	case r.onStandardInput():
		return r.held, nil
	case r.directory != nil:
		return r.directory.rows, nil
	}
	return os.ReadFile(r.path)
}

// open opens the rows for one reading.
func (r rowsFile) open() (io.ReadCloser, error) {
	switch {
	case r.priced != nil:
		return io.NopCloser(bytes.NewReader(r.priced)), nil
	case r.onStandardInput():
		return io.NopCloser(bytes.NewReader(r.held)), nil
	case r.directory != nil:
		return io.NopCloser(bytes.NewReader(r.directory.rows)), nil
	}
	return os.Open(r.path)
}

// usageWidth is the widest line a help page or a closing screen may print.
const usageWidth = cli.Width

// wrap breaks text into lines of at most width bytes at its spaces.
func wrap(text string, width int) string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		if line != "" && len(line)+1+len(word) > width {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	return strings.Join(append(lines, line), "\n") + "\n"
}

func isHelpFlag(arg string) bool {
	return arg == "-h" || arg == "-help" || arg == "--help"
}

// parseFlags parses args with set. Help asked for after other flags prints on
// stdout, as costroid <name> -h does. A flag the set refuses, or one that
// stands after an argument, comes back as the lines that say so, and nothing
// is printed for it here. --quiet, which every set takes, quiets stderr.
func parseFlags(set *flag.FlagSet, args []string, help string, stdout, stderr io.Writer) error {
	return helpOnStdout(cli.Parse(set, args, stderr), help, stdout)
}

// parseLeadingFlags is parseFlags for a command that leaves every word after
// its first argument as it is.
func parseLeadingFlags(set *flag.FlagSet, args []string, help string, stdout, stderr io.Writer) error {
	return helpOnStdout(cli.ParseLeading(set, args, stderr), help, stdout)
}

func helpOnStdout(err error, help string, stdout io.Writer) error {
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, help)
	}
	return err
}

// helpCommand answers costroid help, with or without a command's name. After
// the name of a command that takes a subcommand, a subcommand gets what
// costroid <name> <subcommand> --help gets: the page, or the lines that say
// the command has no such subcommand.
func helpCommand(ctx context.Context, args []string, std stdio) int {
	if len(args) == 0 {
		fmt.Fprint(std.stdout, everyCommand)
		return 0
	}
	entry, ok := lookup(args[0])
	switch {
	case ok && len(args) == 1:
		fmt.Fprint(std.stdout, entry.help)
		return 0
	case ok && entry.subcommands && len(args) == 2 && !strings.HasPrefix(args[1], "-"):
		return entry.run(ctx, []string{args[1], "--help"}, std)
	}
	return unknownCommand(strings.Join(args, " "), std.stderr)
}

// flagBeforeCommand says that a flag stands where the command goes, and runs
// nothing. When a command's name follows, it shows the line with the command
// first; it reads no meaning into a flag that stands alone.
func flagBeforeCommand(args []string, stderr io.Writer) int {
	typed, _, _ := strings.Cut(args[0], "=")
	lines := []string{
		typed + " is a flag, and no command stands before it",
		"Without a command, costroid takes --help and --version.",
		"Run costroid help to list the commands.",
	}
	at := slices.IndexFunc(args, func(word string) bool { return !strings.HasPrefix(word, "-") })
	if at > 0 {
		if _, ok := lookup(args[at]); ok {
			line := slices.Concat([]string{"costroid", args[at]}, args[:at], args[at+1:])
			lines = []string{
				typed + " stands before the command, and flags come after it",
				"With the command first: " + cli.CommandLine(line),
			}
		}
	}
	fmt.Fprintf(stderr, "costroid: %s\n", strings.Join(lines, "\n"))
	return exitUsage
}

// unknownCommand names the command as it was typed and the nearest one the
// table holds, and runs neither.
func unknownCommand(name string, stderr io.Writer) int {
	names := make([]string, len(commands))
	for i, entry := range commands {
		names[i] = entry.name
	}
	near := cli.NearestLine("command", "", cli.Nearest(name, names))
	if near == "" {
		near = "No command is near it."
	}
	fmt.Fprintf(stderr, "costroid: unknown command %q\n%s\nRun costroid help to list the commands.\n", name, near)
	return exitUsage
}

// accountFlagRows and rowFlagRows are the flags run and ingest-run share.
var accountFlagRows = []cli.Row{
	{"--billing-account ID", "the account the run is billed to"},
	{"--credential ID", "the id of the key, workspace or project the run spends on"},
}

// accountEnvironment is what stands in for the account flags.
var accountEnvironment = []cli.Row{
	{billingAccountVariable, "the billing account, when --billing-account is not given"},
	{credentialVariable, "the credential's id, when --credential is not given"},
}

// ciEnvironment is what a CI system says about the job that runs the command.
var ciEnvironment = cli.Row{"GITHUB_*, CI_*", "what GitHub Actions or GitLab CI sets about the job; on Azure Pipelines, its own variables"}

// billingAccountHelp is accountHelp's first paragraph, for a command that
// takes no credential.
const billingAccountHelp cli.Text = `--billing-account fills BillingAccountId on every row. Without it, the
COSTROID_BILLING_ACCOUNT variable does. With neither, the rows read unknown.`

const accountHelp cli.Text = billingAccountHelp + `

--credential fills SubAccountId: the id of the key, workspace or project the run
spends on, never the key itself. Without it, COSTROID_CREDENTIAL does. With
neither, the column is null and reconcile asks for one.`

const ciHelp cli.Text = `Inside GitHub Actions or GitLab CI, run and ingest-run state the repository,
the pull request, the head commit and the CI run on every row, and run sets the
vcs.* and cicd.* attributes through OTEL_RESOURCE_ATTRIBUTES for the agent.
These are claims. Rows stay unverified and unattributed until a ledger checks
them against the job's OIDC token. Azure Pipelines' variables are read too.`

const resultFileHelp cli.Text = `run and ingest-run write the same object beside the rows file they created,
whether or not --json is given and whatever their exit: --out rows.jsonl gives
rows.run.json. report reads the run's reason for an empty rows file from it,
and a reader that refused the agent's output adds its first error line.`

const statusFileHelp cli.Text = `While the agent works, run writes a status file: what the run has spent so
far, its cap, what is left and what holds it. It is COSTROID_STATUS_FILE, or
costroid-status.json in RUNNER_TEMP when that is unset; with neither set, run
writes none. https://docs.costroid.com/agents describes the file.`

var ingestRunHelp = cli.Page{
	Command: "ingest-run",
	Summary: `ingest-run writes the rows of an agent's run after the run ended, from what
the run left at PATH.`,
	Usage: []string{
		"costroid ingest-run --from KIND=PATH --out rows.jsonl [--since T]",
		"                    [--billing-account ID] [--credential ID]",
		"                    [--tag KEY=VALUE]... [--focus-profile strict]",
		"costroid ingest-run --from execution-file=F --out rows.jsonl --cap-usd N",
		"                    [--claude-args TEXT]",
		"costroid ingest-run --from focus=FILE --out rows.jsonl [--source NAME]",
		"                    [--optional] [--billing-account ID]",
		"costroid ingest-run --from hcp-terraform=FILE --currency CODE",
		"                    --out rows.jsonl [--source NAME] [--optional]",
	},
	Examples: []string{
		"costroid ingest-run --from execution-file=execution.json --out rows.jsonl",
		"costroid ingest-run --from execution-file=execution.json --out rows.jsonl \\",
		"    --cap-usd 5",
		"costroid ingest-run --from codex-home=codex-home --out rows.jsonl \\",
		"    --since 2026-11-21T09:00:00Z",
		"costroid ingest-run --from focus=infrastructure.csv --out rows.jsonl \\",
		"    --optional",
		"costroid ingest-run --from hcp-terraform=cost-estimate.json --currency USD \\",
		"    --out rows.jsonl",
	},
	Flags: slices.Concat([]cli.Row{
		{"--from KIND=PATH", "the source to read"},
		{"--execution-file F", "the execution_file output of anthropics/claude-code-action"},
		{"--codex-home D", "the codex-home given to openai/codex-action"},
		{"--out FILE", "the file the FOCUS rows go to, as JSON lines"},
		{"--since T", "when the job started, in RFC 3339"},
		{"--cap-usd N", "the cap the workflow held the run to, in USD"},
		{"--claude-args TEXT", "the claude_args the claude-code-action step was given"},
		{"--source NAME", "with an estimate, what it came from, in costroid/cost_source"},
		{"--optional", "with an estimate, add no rows and say why when the file is not there"},
		{"--currency CODE", "with hcp-terraform, the ISO 4217 code of the estimate's amounts"},
	}, accountFlagRows, rowFlagRows),
	Sections: []cli.Section{
		{Heading: "Sources", Body: []cli.Block{
			cli.Text("KIND is one of:"),
			cli.Rows{
				{"execution-file", "the execution_file output of anthropics/claude-code-action"},
				{"codex-home", "the codex-home given to openai/codex-action"},
				{"gh-aw", "the directory a gh-aw run's usage artifact was downloaded to"},
				{"focus", "a FOCUS cost file, as CSV, that a step of the workflow wrote"},
				{"hcp-terraform", "an HCP Terraform cost estimate, as JSON, that a step saved"},
			},
			cli.Text(`--since, with codex-home, is when the job started, in RFC 3339: a file last
written before it belongs to an earlier job and is not read. --execution-file F
and --codex-home D read as --from execution-file=F and --from codex-home=D.
ingest-run reads one source. Costroid did not start the run, so the grade reads
none unless the workflow states a cap.`),
		}},
		{Heading: "A cap the workflow states", Body: []cli.Block{cli.Text(`--cap-usd, with execution-file, is the cap the workflow gave Claude Code as
--max-budget-usd, and --claude-args the step's claude_args. The grade reads
agent-flag when the run stopped at that cap, or ended under it with
claude_args stating it; otherwise it reads none, with the reason. The result
object states the cap.`)}},
		{Heading: "A FOCUS cost file", Body: []cli.Block{cli.Text(`--from focus=FILE adds one row per row of FILE after the rows the rows file
holds, each with the basis estimate, and leaves the run's object as it is. The
figure is read from ListCost, or else from the one of EffectiveCost,
ContractedCost and BilledCost the file holds. Every row needs BillingCurrency,
ChargePeriodStart and ChargePeriodEnd. The file's Tags are dropped, and
--credential is not read: SubAccountId is the file's. --source names the
estimate's origin, infrastructure unless given. --optional adds no rows and
says why when FILE is not there. https://docs.costroid.com/infrastructure describes the file.`)}},
		{Heading: "An HCP Terraform cost estimate", Body: []cli.Block{cli.Text(`--from hcp-terraform=FILE adds one row for the cost estimate an earlier step
saved from HCP Terraform's GET /cost-estimates/:id: the workspace's proposed
monthly cost, for the month the estimate finished in, with the basis estimate.
The prior cost, the change and the unmatched resources are notes on the row.
The API states no currency, so --currency is required, and the comment says
the workflow stated it. Only a finished estimate is read. --source is
hcp-terraform unless given, and --optional is as for focus.`)}},
		{Heading: "The rows", Body: []cli.Block{accountHelp, rowFlagsHelp, ciHelp}},
		{Heading: "The result object", Body: []cli.Block{resultFileHelp}},
	},
	Environment: []cli.Block{cli.Rows(append(slices.Clone(accountEnvironment), ciEnvironment))},
	Exits: []cli.Row{
		{"0", "the rows and the result object are written"},
		cli.UsageExit,
		{"125", "costroid could not read the source or write the rows"},
	},
	Docs: "existing-workflow",
}.String()

var reportHelp = cli.Page{
	Command: "report",
	Summary: "report posts from CI, and selects the host from the job's variables.",
	Usage: []string{
		"costroid report --rows rows.jsonl [--budget-usd N] [--installation-id ID]",
		"                [--agent-result RESULT] [--json] [--exit-on-verdict]",
		"costroid report --rows DIRECTORY --agent-result RESULT --plan-result RESULT",
		"costroid report --preview --rows rows.jsonl",
		"costroid report --recorded RUN_ID,DATE --rows rows.jsonl",
		"costroid report --rows FILE_OR_DIRECTORY --pull-request URL --commit SHA",
		"                [--plan-status NAME] [--json] [--exit-on-verdict]",
	},
	Examples: []string{
		"costroid report --rows rows.jsonl",
		"costroid report --preview --rows rows.jsonl",
		"costroid report --rows rows.jsonl --exit-on-verdict",
		"costroid report --recorded 19283746501,2026-11-07 --rows rows.jsonl",
		"costroid report --rows rows.jsonl --exit-on-verdict \\",
		"    --pull-request https://github.com/example/shop/pull/7 --commit SHA",
	},
	Flags: []cli.Row{
		{"--rows FILE", "the rows file costroid run wrote"},
		{"--budget-usd N", "the run's cap in USD, read only when the run left no result object"},
		{"--installation-id ID", "the GitHub App installation, github:<id> or the bare number; GitLab uses the project id"},
		{"--agent-result RESULT", "the agent job's result: success, failure, cancelled or skipped, or none where the workflow runs no agent"},
		{"--plan-result RESULT", "on GitHub Actions, with a directory of rows, the result of the job that makes the plans: with any but success, the comment says that a plan is missing"},
		{"--json", "print the result object on stdout"},
		{"--exit-on-verdict", "on GitLab CI, exit 1 on a failure verdict and 3 on a neutral one, but 0 on a whole plan within its limit; on Azure Pipelines too"},
		{"--preview", "print the comment as Markdown and post nothing"},
		{"--recorded RUN_ID,DATE", "the rows are the recorded run RUN_ID's from DATE, not the pull request's"},
		{"--pull-request URL", "the address of the pull request's page, on a build system Costroid does not know"},
		{"--commit SHA", "with --pull-request, the pull request's head commit that was planned"},
		{"--plan-status NAME", "with --pull-request, the commit status that passes when every plan of the pull request ended well, such as atlantis/plan; when it failed, the comment says that a plan is missing"},
	},
	Sections: []cli.Section{
		{Heading: "The rows", Body: []cli.Block{cli.Text(`With --rows -, report reads the rows from standard input, and no result
object: none stands beside them. --preview reads the rows costroid demo --out
writes and says they are the demo's recorded run. A report in a job refuses
them, and --preview refuses --recorded beside them.`)}},
		{Heading: "What it posts", Body: []cli.Block{cli.Text(`On a pull
request it reads costroid.yml at the head of the base branch when it runs, and
at the event's base commit when that head cannot be read. On GitHub
Actions it posts one check run and one sticky comment, with GITHUB_TOKEN and the
GITHUB_* variables, then writes the step's outputs and a job summary. The
summary withholds amounts and token counts where the comment does. On GitLab CI
it posts one sticky merge request note, with COSTROID_GITLAB_TOKEN and the CI_*
variables, and no check. It exits 0 whatever the host answers, so a failed post
never fails the job. Outside both it refuses and exits 125.

On Azure Pipelines it writes one comment thread on the pull request of an Azure
Repos repository, with SYSTEM_ACCESSTOKEN, and posts no status. The thread is
active while the change breaks a limit and closed otherwise. It refuses a build
of a fork's pull request.`)}},
		{Heading: "A run a comment starts", Body: []cli.Block{cli.Text(`On GitHub Actions report also posts for a run that a comment or a review on a
pull request starts, on the head the pull request has when it posts, and by the
default branch's costroid.yml. The run counts only when the person who started
it may write to the repository. A run that left no rows posts nothing.

A run that an issue starts has no pull request yet. report puts its check on the
newest commit of the branch COSTROID_AGENT_BRANCH names, and the pull request
somebody opens from that branch has the check already.
https://docs.costroid.com/existing-workflow#a-run-that-an-issue-starts says more.`)}},
		{Heading: "Any other build system", Body: []cli.Block{cli.Text(`--pull-request states the address of the pull request's page as a browser shows
it, on GitHub, GitLab or Azure Repos, and --commit the head commit that was
planned. report asks the host for the rest with the one token of that host:
GITHUB_TOKEN, COSTROID_GITLAB_TOKEN or COSTROID_AZURE_TOKEN. It is for a job
that prices a plan and runs no agent. It posts the comment, and on GitHub the
check too where the token is a GitHub App's. It posts nothing for a pull request
that is closed, that comes from a fork or whose head is another commit, and
exits 125.

--rows takes a directory there too: each file in it whose name ends in .jsonl
is the estimate of one project, and the comment is of all of them.
https://docs.costroid.com/other-build-systems goes through it, with Jenkins
and Atlantis.`)}},
		{Heading: "The cap and the account link", Body: []cli.Block{cli.Text(`The run's cap
comes from its result object; --budget-usd is read only when there is none.
--installation-id puts the GitHub App installation, github:<id> or the bare
number, on the account link; COSTROID_INSTALLATION_ID does the same. A value
in neither form is skipped with a warning. GitLab's link names the project id.`)}},
		{Heading: "The verdict as an exit code", Body: []cli.Block{cli.Text(`--exit-on-verdict, on GitLab CI alone, ends the report with the verdict's exit
code instead of 0: 1 on failure, 3 on neutral, 0 on success. Where no agent
runs, a whole infrastructure plan within every limit exits 0 and stays neutral,
as nothing outside the job checked its figures. On GitHub Actions the check is
the gate, and the flag is ignored with a warning.

Azure Pipelines has no check either, so the flag works there as on GitLab CI. On
both, a change set that changes nothing exits 0 too, where a limit on what a
change adds is the only one set.

With --pull-request it works on every build system, and a report that posted
nothing exits 125 instead of 3.`)}},
		{Heading: "The agent's job", Body: []cli.Block{cli.Text(`--agent-result is the agent job's result as CI states it: success, failure,
cancelled or skipped. Without it, COSTROID_AGENT_RESULT does. When the job was
skipped and left no rows, the comment says the agent did not run on the pull
request, in place of a report with no rows. A workflow that runs no agent
passes none: the report then opens with the infrastructure estimate.

Where other jobs make the plans, --rows names a directory: costroid-rows.jsonl
is the agent's run there, with the run's object beside it, and every other file
in it whose name ends in .jsonl is the estimate of one project. --plan-result
is the result of the job that makes the plans.`)}},
		{Heading: "A preview", Body: []cli.Block{cli.Text(`--preview prints, as Markdown, the comment report would post for the rows, and
reads and posts nothing on any host. Its verdict holds the rows to costroid.yml
in the working directory, as costroid policy does. Standard output is the
comment alone. The last line, on standard error, is the verdict sentence the
comment opens with.`)}},
		{Heading: "An argument", Body: []cli.Block{cli.Text(`report reads no argument, and ignores one it is given, so a job that passes
one keeps running. Every other command but follow-up refuses one and exits 2.`)}},
		{Heading: "A recorded run", Body: []cli.Block{cli.Text(`--recorded says the rows are a recorded run's, not the pull request's: CI run
RUN_ID's, recorded on DATE, written YYYY-MM-DD. The check, the comment and the
job summary say so in the line under their first, without the head commit, and
the result object names the run under recorded. The pull request's total neither
reads these figures nor counts them. On the workflow_run event of a fork's
pull request, whose own run holds a read-only token, report posts the check
and the comment there, on the one open pull request follow-up would find.`)}},
		{Heading: "The result object", Body: []cli.Block{cli.Text(`--json prints on stdout the result object the check run carries, byte for
byte: the conclusion, figures per currency and basis, token counts by class,
grades, the cap and what is left or over, and a reason when there are no
figures. https://docs.costroid.com/agents describes the object.`), resultFileHelp}},
	},
	Environment: []cli.Block{cli.Rows{
		{"GITHUB_TOKEN", "the token the check run and the comment are posted with"},
		{gitLabTokenVariable, "the token the merge request note is posted with"},
		{azureTokenVariable, "the build's token on Azure Pipelines, which the comment is written with: $(System.AccessToken)"},
		{azurePersonalToken, "with --pull-request, a personal access token of Azure DevOps that can write code comments"},
		{pullRequestVariable, "the pull request's address, when --pull-request is not given"},
		{commitVariable, "the head commit, when --commit is not given"},
		{installationVariable, "the installation, when --installation-id is not given"},
		{agentResultVariable, "the agent job's result, when --agent-result is not given"},
		{agentBranchVariable, "on GitHub Actions, the branch the agent made in a run that an issue starts; the action's agent-branch input sets it"},
		{planResultVariable, "the result of the job that plans the projects, when --plan-result is not given"},
		{receiptsVariable, "true reads the receipt the pull request's author posted; the action's receipts input sets it"},
		{platformVariable, "Costroid Platform's origin, for the account link"},
		ciEnvironment,
	}},
	Exits: []cli.Row{
		{"0", "the report ran, whatever the host answered, or --preview printed the comment"},
		{"1", "with --exit-on-verdict on GitLab CI, the verdict is failure; on Azure Pipelines too"},
		cli.UsageExit,
		{"3", "with --exit-on-verdict on GitLab CI, the verdict is neutral, or the report could not reach GitLab; a whole plan within its limit is neutral too, and exits 0; on Azure Pipelines too"},
		{"125", "neither GitHub Actions nor GitLab CI was detected, or --preview could not build the comment; Azure Pipelines counts as one of them; or, with --pull-request, nothing was posted"},
	},
	Docs: "policy",
}.String()

var billHelp = cli.Page{
	Command: "bill",
	Summary: `bill asks Anthropic or OpenAI for what an organization spent, writes each
month as one FOCUS 1.5 file and sends it to Costroid Platform.`,
	Usage: []string{
		"costroid bill anthropic --account-id ID --account-name NAME",
		"                        [--teams FILE [--team-tag TAG]]",
		"                        [--source NAME] [--out DIR]",
		"costroid bill anthropic --list-people FILE",
		"costroid bill openai --account-id ID --account-name NAME",
		"                     [--source NAME] [--out DIR]",
	},
	Examples: []string{
		"costroid bill anthropic --account-id 1f0c --account-name \"Example Inc\"",
		"costroid bill anthropic --account-id 1f0c --account-name \"Example Inc\" \\",
		"    --teams teams.csv",
		"costroid bill anthropic --list-people teams.csv",
		"costroid bill openai --account-id org-example --account-name \"Example Inc\" \\",
		"    --out bills",
	},
	Flags: []cli.Row{
		{"--account-id ID", "the billing account's id, which every row names"},
		{"--account-name NAME", "the billing account's name, which every row names"},
		{"--source NAME", "the name Costroid Platform keeps the bill under, when it is not the provider's: anthropic-research for a second organization at Anthropic"},
		{"--teams FILE", "the file of who is in which team, or - for standard input: Anthropic's rows then carry the team"},
		{"--team-tag TAG", "the tag that carries the team, as your cloud bills name it: team unless given"},
		{"--out DIR", "write the files to this folder, and send nothing"},
		{"--list-people FILE", "add everyone who cost something to this file of teams, keep the lines it has, and bring no bill"},
	},
	Sections: []cli.Section{
		{Heading: "Teams", Body: []cli.Block{cli.Text(`Anthropic's rows carry the product, such as claude_code, in the tag
anthropic/product. With --teams the command also asks what each person cost,
and each row carries the team of whoever ran it. The file is a CSV file with
the columns address and team. No name and no address is written, sent or
printed: they are read to find the team. A file that cannot be read ends the
run, because a bill without the teams would take the place of the one with
them.

--list-people writes that file for you. It asks who cost something in the last
twelve months and adds a line for each person the file does not name, with no
team. No line that stands is changed, so run it again when somebody joins. It
needs the admin key alone, and the file stays on the machine you run it on.`)}},
		{Heading: "Where it runs", Body: []cli.Block{cli.Text(`Run it once a day where the admin key is kept, never in a job that a pull
request starts. The key goes to the provider alone. It is in no file, in no
line this command prints and in no request to Costroid Platform.`)}},
		{Heading: "Which months", Body: []cli.Block{cli.Text(`A run brings this month and the one before, each up to its last whole UTC day.
Where Costroid Platform holds neither, it brings the last twelve. Anthropic
answers for months from January 2026 on, and about a year back. A month that
cost nothing gives no file.`)}},
		{Heading: "What becomes of a file", Body: []cli.Block{cli.Text(`Each file takes the place of the one before it. One that holds less than what
counts, or differs from a file a person uploaded, waits for an answer on the
Uploads page, and a warning says so. The run ends by telling Costroid Platform
how it went, so that a run that failed is seen there.`)}},
	},
	Environment: []cli.Block{cli.Rows{
		{anthropicKeyVariable, "Anthropic's admin key, for costroid bill anthropic"},
		{openAIKeyVariable, "OpenAI's admin key, for costroid bill openai"},
		{platformVariable, "Costroid Platform's origin, such as https://app.costroid.com"},
		{platformTokenVariable, "an integration token that holds bills:write"},
	}},
	Exits: []cli.Row{
		{"0", "the files were sent or written, or nothing was new"},
		{"1", "the provider refused the key or gave an answer that is no exact bill, the file of teams could not be read, or Costroid Platform refused a file"},
		cli.UsageExit,
		{"125", "a key or a token is not set, or the provider or Costroid Platform did not answer"},
	},
	Docs: "bill",
}.String()

var followUpHelp = cli.Page{
	Command: "follow-up",
	Summary: `follow-up posts the check for a fork's pull request from a workflow_run job,
which holds the base repository's token.`,
	Usage: []string{
		"costroid follow-up --rows rows.jsonl",
		"costroid follow-up --ingested --rows rows.jsonl",
	},
	Examples: []string{
		"costroid follow-up --rows rows.jsonl",
		"costroid follow-up --ingested --rows rows.jsonl",
	},
	Flags: []cli.Row{
		{"--rows FILE", "the rows file the finished run kept, read as data"},
		{"--ingested", "the rows are ones costroid ingest-run wrote in this job, for a workflow with no report job"},
	},
	Sections: []cli.Section{
		{Heading: "What it reads and posts", Body: []cli.Block{cli.Text(`It reads the finished run's rows as
data, up to 8 MiB, and costroid.yml at the default branch's commit. It posts no
comment, and nothing for a branch of the repository itself, whose report job
posts the check.

With --rows -, follow-up reads the rows from standard input, up to the same
8 MiB.`)}},
		{Heading: "Rows this job ingested", Body: []cli.Block{cli.Text(`--ingested says this job wrote the rows with costroid ingest-run from the
finished run's artifact, for a workflow with no report job of its own, such as
gh-aw's. follow-up then posts for a branch of the repository as well, and reads
the run's object beside the rows. A fork's check still concludes neutral at
most.`)}},
		{Heading: "An argument", Body: []cli.Block{cli.Text(`follow-up reads no argument, and ignores one it is given, so a job that
passes one keeps running. Every other command but report refuses one and
exits 2.`)}},
	},
	Environment: []cli.Block{cli.Rows{
		{"GITHUB_TOKEN", "the base repository's token, which the check is posted with"},
		{"GITHUB_*", "what GitHub Actions sets about the workflow_run job"},
	}},
	Exits: []cli.Row{
		{"0", "follow-up ran, whatever the host answered"},
		cli.UsageExit,
		{"125", "GitHub Actions was not detected"},
	},
	Docs: "security",
}.String()

var reconcileHelp = cli.Page{
	Command: "reconcile",
	Summary: `reconcile compares rows with the provider's usage and cost reports, per
credential per UTC day.`,
	Usage: []string{
		"costroid reconcile --rows rows.jsonl --from D --to D [--credential ID]",
		"                   [--upstream-credential SOURCE=ID]",
		"                   [--out FILE] [--reports DIR --as-of T]",
		"                   [--export [--installation-id ID]] [--json]",
	},
	Examples: []string{
		"costroid reconcile --rows rows.jsonl --from 2026-11-01 --to 2026-11-20",
		"costroid reconcile --rows rows.jsonl --from 2026-11-01 --to 2026-11-01 \\",
		"    --reports saved --as-of 2026-11-04T00:00:00Z",
		"costroid reconcile --rows rows.jsonl --from 2026-11-01 --to 2026-11-20 \\",
		"    --out reconciliation.jsonl --export",
		"costroid reconcile --rows rows.jsonl --from 2026-11-01 --to 2026-11-20 --json",
	},
	Flags: []cli.Row{
		{"--rows FILE", "the FOCUS rows, as JSON lines"},
		{"--from D", "the first UTC day, YYYY-MM-DD"},
		{"--to D", "the last UTC day, YYYY-MM-DD"},
		{"--credential ID", "the credential of rows whose SubAccountId is null"},
		{"--upstream-credential SOURCE=ID", "the provider key a gateway holds, which rows drawn on its run keys are compared under"},
		{"--out FILE", "the file reconciliation rows are kept in, one per source, credential and day"},
		{"--reports DIR", "a directory of saved provider reports, read in place of the provider"},
		{"--as-of T", "when the saved reports were saved, as a UTC instant"},
		{"--export", "send the rows --out keeps to Costroid Platform, by integration/v0.7, v0.6 or v0.5"},
		{"--installation-id ID", "with --export, the installation the job runs under: github:<id>, github-owner:<id> or gitlab-namespace:<id>"},
		{"--json", "print the comparison as one JSON object"},
	},
	Sections: []cli.Section{
		{Heading: "The rows", Body: []cli.Block{cli.Text("With --rows -, reconcile reads the rows from standard input.")}},
		{Heading: "The comparison as an object", Body: []cli.Block{cli.Text(`--json prints one object on stdout in place of the tables,
costroid.reconcile/0.1: the reconciliation rows as --out keeps them, each
source and credential the provider reports and the rows do not name, each day
a figure stopped, and the count of misses. Standard error and the exit code
are as without it. https://docs.costroid.com/output describes the object.`)}},
		{Heading: "What counts as a match", Body: []cli.Block{cli.Text(`Tokens must match within 1% by class. List-price dollars
are compared within 10%, and the residual is split into named causes.`)}},
		{Heading: "The provider's reports", Body: []cli.Block{cli.Text(`It runs where the admin key lives, and it reads the key from
ANTHROPIC_ADMIN_KEY or OPENAI_ADMIN_KEY. The key never leaves the process.
--reports reads saved report files from a directory instead, and needs no key;
--as-of states when they were saved. https://docs.costroid.com/reconcile names the files.`)}},
		{Heading: "Credentials and days", Body: []cli.Block{cli.Text(`A row's credential is its SubAccountId. --credential names one for rows where
that is null. A gateway's rows name its run keys, which the provider never
sees: --upstream-credential names the key the gateway sends with, once per
source, such as anthropic=apikey_01Example. --out keeps one row per source,
credential and day, and a rerun replaces it. Rerun through the eighth day after
month end, when restating stops. Every amount is a decimal string in USD, and
a figure past 30 places or 64 characters stops its day, unrounded.

A run that crosses midnight UTC is compared over the days it spans, for tokens
and dollars, on the first day's row. A later day's row keeps its own prices
and carries no tokens or dollars.`)}},
		{Heading: "Sending to Costroid Platform", Body: []cli.Block{cli.Text(`--export sends the rows this run wrote to --out to the Costroid Platform
COSTROID_PLATFORM_URL names, under the integration token in
COSTROID_PLATFORM_TOKEN, by integration/v0.7, or by v0.6 or v0.5 to a
platform that states no later version, and names the version on standard
error. A platform
that states only an earlier version gets nothing. The rows go in bodies cut at
the limits GET /quotas states, a span's rows in one body. On GitHub Actions
with id-token: write the job's run token goes with them, beside the
installation --installation-id names. A server error sends the same body again
every 2 s for up to 60 s. On 402, 409 INSTALLATION_NOT_BOUND or 429 reconcile
warns and keeps the rows. The admin key never goes to the platform.`)}},
	},
	Environment: []cli.Block{cli.Rows{
		{anthropicKeyVariable, "Anthropic's admin key"},
		{openAIKeyVariable, "OpenAI's admin key"},
		{platformVariable, "with --export, the Costroid Platform the rows go to"},
		{platformTokenVariable, "with --export, the integration token"},
	}},
	Exits: []cli.Row{
		{"0", "no token miss and no price miss"},
		{"1", "a token miss or a price miss, each a defect"},
		cli.UsageExit,
		{"125", "costroid could not read the rows or a report, a figure stopped its day, or the rows could not be sent"},
	},
	Docs: "reconcile",
}.String()

var policyHelp = cli.Page{
	Command: "policy",
	Summary: `policy gives, offline, the verdict the check gives: it holds the rows to the
policy keys of the costroid.yml named, which should be the base branch's.`,
	Usage: []string{
		"costroid policy --rows rows.jsonl [--config costroid.yml] [--pack FILE]",
		"                [--history earlier.jsonl] [--baseline merged.jsonl]",
		"                [--workflow-added T] [--at T] [--json] [--month month.jsonl]",
	},
	Examples: []string{
		"costroid policy --rows rows.jsonl",
		"costroid policy --rows rows.jsonl --config base.yml",
		"costroid policy --rows rows.jsonl --config base.yml --pack base-policy.rego",
		"costroid policy --rows rows.jsonl --config base.yml --history earlier.jsonl \\",
		"    --baseline merged.jsonl",
	},
	Flags: []cli.Row{
		{"--rows FILE", "the rows file costroid run wrote"},
		{"--config FILE", "costroid.yml as the base branch holds it"},
		{"--pack FILE", "the policy pack costroid.yml names, as the base branch holds it"},
		{"--history FILE", "the result objects of the pull request's earlier check runs, one per line"},
		{"--baseline FILE", "the result objects of the check runs on the merged pull requests' heads, one per line"},
		{"--month FILE", "the result objects of the month's check runs on every pull request, one per line"},
		{"--workflow-added T", "when the workflow reached the base branch, as RFC 3339"},
		{"--at T", "the time of the check, as RFC 3339; now when empty"},
		{"--json", "print the verdict as the machine block carries it"},
	},
	Sections: []cli.Section{
		{Heading: "The rows", Body: []cli.Block{cli.Text(`With --rows -, policy reads the rows from standard input. It reads the rows
costroid demo --out writes as a run's rows, and says on standard error that
they are the demo's recorded run. Beside them it refuses --history,
--baseline and --month.`)}},
		{Heading: "The policy pack", Body: []cli.Block{cli.Text(`--pack names the file of the policy pack its policy_pack names, as the base
branch holds it. Without --pack, the path policy_pack names is read from the
directory that holds the costroid.yml named.`)}},
		{Heading: "Earlier runs and the baseline", Body: []cli.Block{cli.Text(`--history names the result objects of the pull request's earlier check runs,
one per line, each with its check_run_id: the pull request's total is read
from them as the report reads it. --baseline names, in the same form, the
result objects of the check runs on the heads of the pull requests merged
into the base branch: the agent's baseline is read from them. --history
without --baseline is refused when a rule reads a baseline. --month names, in
the same form, the result objects of the calendar month's check runs on every
pull request: the month's total is read from them.`)}},
		{Heading: "The warn-only period", Body: []cli.Block{cli.Text(`--workflow-added
and --at state when the workflow reached the base branch and when the check
ran, both as RFC 3339. Without --workflow-added the warn-only period has not
ended.`)}},
		{Heading: "What it prints", Body: []cli.Block{cli.Text(`The last line is the verdict sentence, the title the check gets. --json
prints the verdict as the check's machine block carries it. Its first key,
schema, names the object costroid.policy/0.2. Its second, rows_origin, reads
recording for the rows costroid demo --out writes and null for a run's own.
At a terminal each sentence is wrapped at 80 columns, a blank line apart, and
the last paragraph is the verdict sentence.`)}},
	},
	Exits: []cli.Row{
		{"0", "success or neutral"},
		{"1", "failure"},
		cli.UsageExit,
		{"125", "costroid could not read the rows or the file"},
	},
	Docs: "policy",
}.String()

var validateHelp = cli.Page{
	Command: "validate",
	Summary: `validate checks costroid.yml, or the file named, against the schema this
release ships, costroid.schema.json: every key and every value must be one
the schema allows.`,
	Usage:    []string{"costroid validate [--json] [costroid.yml]"},
	Examples: []string{"costroid validate", "costroid validate base.yml", "costroid validate --json"},
	Flags:    []cli.Row{{"--json", "print what validate found as one JSON object"}},
	Sections: []cli.Section{
		{Heading: "What it checks and prints", Body: []cli.Block{cli.Text(`A policy amount is a plain decimal of at most 12 fractional digits, quoted
or not: 5, 5.0 and "2.50" are valid, and an amount written another way, such
as 1e3, is a problem. approval.expires_days is a whole number of days from 1
to 90, in plain digits and unquoted: 7 is valid, and 7.0, 017 and "7" are
problems. YAML reads 017 as 15.

validate prints one line per problem, or valid. With no file named and no
costroid.yml here, it says the defaults apply.

With - in place of a file, validate reads standard input.

When a valid file names a policy pack, validate compiles the pack from the
path it names beside the file, as the check does, and prints a line for it.
A pack that is not valid is a problem. Where no such file is there, as for
standard input, a warning says validate did not read it.

--json prints one object on stdout in place of the lines,
costroid.validate/0.2: the file, whether it is valid, invalid or absent, each
problem's pointer and message, and the pack. https://docs.costroid.com/output describes the
object.`)}},
	},
	Exits: []cli.Row{
		{"0", "the file is valid, or there is none and the defaults apply"},
		{"1", "the file breaks the schema, or its policy pack is not valid"},
		cli.UsageExit,
		{"125", "costroid could not read the file"},
	},
	Docs: "configuration",
}.String()

var lintRecipesHelp = cli.Page{
	Command: "lint-recipes",
	Summary: `lint-recipes holds the CI recipes Costroid ships, and its action, to their
security rules: no pull_request_target trigger, every action pinned by commit
SHA, explicit permissions, an agent's job that holds read access to the code
and no OIDC token, agent telemetry that carries no prompt or response, and no
expression inside a script.`,
	Usage:    []string{"costroid lint-recipes [--json] <paths>"},
	Examples: []string{"costroid lint-recipes recipes action/action.yml", "costroid lint-recipes --json recipes"},
	Flags:    []cli.Row{{"--json", "print the rejected lines as one JSON object"}},
	Sections: []cli.Section{
		{Heading: "What else it holds, and where it prints", Body: []cli.Block{cli.Text(`When the working directory holds a plugin
marketplace, it holds the marketplace and its plugins to their rules too. Each
rejected line goes to stdout. costroid lint judges your own workflows instead.

--json prints one object on stdout in place of the lines, costroid.lint/0.1,
the object costroid lint prints. A rejected line is a finding there, with the
severity costroid lint gives the same finding, and high where the rule is
lint-recipes' alone. lint-recipes exits 1 on any rejected line, whatever its
severity. https://docs.costroid.com/output describes the object.`)}},
	},
	Exits: []cli.Row{
		{"0", "every file passes"},
		{"1", "a line is rejected"},
		cli.UsageExit,
		{"125", "costroid could not read a path"},
	},
	Docs: "recipes",
}.String()

var versionHelp = cli.Page{
	Command:  "version",
	Summary:  "version prints this binary's release and the price catalog it carries.",
	Usage:    []string{"costroid version [--verbose] [--json]", "costroid --version"},
	Examples: []string{"costroid version", "costroid version --verbose", "costroid version --json"},
	Flags: []cli.Row{
		{"--verbose", "add what a bug report needs"},
		{"--json", "print the same facts as one JSON object"},
	},
	Sections: []cli.Section{
		{Heading: "For a bug report", Body: []cli.Block{cli.Text(`--verbose adds the build's commit, the operating system and architecture, the
versions of the result object this release writes, and whether this directory
holds costroid.yml. It prints no secret, no value of the environment, and no
path but the name costroid.yml.

--json prints the same facts as one object on stdout, costroid.version/0.1.
https://docs.costroid.com/output describes the object.`)}},
	},
	Exits: []cli.Row{
		{"0", "printed"},
		cli.UsageExit,
		{"125", "costroid could not load its catalog"},
	},
	Docs: "install",
}.String()

var demoHelp = cli.Page{
	Command: "demo",
	Summary: `demo prints the comment Costroid posts on a pull request, built from the rows of
a recorded run, as plain text for a terminal.`,
	Usage: []string{
		"costroid demo [--state STATE] [--markdown]",
		"costroid demo --out FILE [--state STATE] [--force]",
	},
	Examples: []string{
		"costroid demo",
		"costroid demo --state capped",
		"costroid demo --markdown",
		"costroid demo --out rows.jsonl",
	},
	Flags: []cli.Row{
		{"--state STATE", "the comment to show: " + strings.Join(demoStates, ", ")},
		{"--markdown", "print the comment as the Markdown report posts"},
		{"--out FILE", "the file the recorded run's rows go to, in place of the comment"},
		{"--force", "replace a file that exists"},
	},
	Sections: []cli.Section{
		{Heading: "What it prints", Body: []cli.Block{cli.Text(`It ends on the verdict sentence
the comment opens with. It reads nothing and posts nothing. Without --out it
writes nothing.`)}},
		{Heading: "The comments", Body: []cli.Block{
			cli.Text("--state picks the comment:"),
			cli.Rows{
				{"neutral", "a recorded claude-code-action run that nothing held to a budget (the default)"},
				{"capped", "a recorded Codex run that costroid stopped at a USD 0.001 cap, and what it spent past it"},
				{"failure", "the claude-code-action run over a USD 0.01 run budget, after the seven days in which a broken rule only warns"},
				{"skipped", "a pull request on which the workflow skipped the agent"},
			},
			cli.Text(`--markdown prints the comment as the Markdown report posts, with the machine
block the check run carries.`),
		}},
		{Heading: "The rows", Body: []cli.Block{cli.Text(`--out FILE writes the rows the comment is built from, one JSON line each,
and prints no comment. costroid policy --rows FILE and costroid report
--preview --rows FILE then hold your own costroid.yml to a run before any
agent of yours has run.

Each row is as the recorded run wrote it, with the tag costroid/origin
recording added. The tag says the rows are no spend of yours: policy and the
preview say so, and export, emit-otlp, reconcile, a report in a job and the
ledger costroid serve hosts refuse them.

--state picks the run: neutral and failure write the claude-code-action
run's rows, and capped the Codex run's. The skipped state has no rows, so
--out refuses it. A file that exists is kept unless --force is given. A
folder on FILE's path that is not there is made.`)}},
	},
	Exits: []cli.Row{
		{"0", "printed, or the rows are written"},
		cli.UsageExit,
		{"125", "costroid could not build the comment or write the file"},
	},
	Docs: "comment-example",
}.String()
