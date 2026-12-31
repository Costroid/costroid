package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Costroid/costroid/internal/accuracy"
	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/amounts"
	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/cicontext"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/config"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/opportunity"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/reason"
	receipts "github.com/Costroid/costroid/internal/receipt"
	"github.com/Costroid/costroid/internal/scm"
)

const (
	configFile           = "costroid.yml"
	installationVariable = "COSTROID_INSTALLATION_ID"
	gitLabTokenVariable  = "COSTROID_GITLAB_TOKEN"
	agentResultVariable  = "COSTROID_AGENT_RESULT"
	planResultVariable   = "COSTROID_PLAN_RESULT"
	agentBranchVariable  = "COSTROID_AGENT_BRANCH"
	// refusedVariable and refusedCountVariable carry what the action's
	// install found in a costroid-rows artifact it refused.
	refusedVariable      = "COSTROID_ARTIFACT_REFUSED"
	refusedCountVariable = "COSTROID_ARTIFACT_REFUSED_COUNT"
	// reportTimeout bounds every request of one report together, so a stalled
	// host costs the job half a minute at most, and monthTimeout more where the
	// month is read.
	reportTimeout = 30 * time.Second
	// settingsTimeout leaves the check time to post after a stalled read.
	settingsTimeout = 8 * time.Second
	// baseHeadTimeout bounds the one request that resolves the base branch.
	baseHeadTimeout = 4 * time.Second
)

var rowIDPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// errNoCISystem is why a report outside a supported CI system refuses to run.
var errNoCISystem = cli.Stopped("report refused: none of GitHub Actions, GitLab CI and Azure Pipelines was detected", "report posts from a job of one of them.", "On another build system, state the pull request with --pull-request and --commit.", "Run costroid report --preview --rows FILE to print the comment here.")

// reportEvent is the GitHub event of a push to a pull request. Report posts on
// it and on the events of a person who writes on one or on an issue, which
// isPersonEvent names. On any other event the event file names no pull request, and
// GITHUB_SHA can be the default branch's last commit, so a check would land on
// a commit the run did not review.
const reportEvent = "pull_request"

// eventRefusal says why report posts nothing on a GitHub event, empty on an
// event it posts on.
func eventRefusal(eventName string) string {
	switch {
	case eventName == reportEvent, isPersonEvent(eventName):
		return ""
	case eventName == followUpTrigger:
		return "not posted: report posts on a pull request's own events, and a workflow_run job posts through costroid follow-up"
	}
	return fmt.Sprintf("not posted: report posts on the pull_request event, on a comment or a review on a pull request, and for a run that an issue starts, and this run's event is %q. "+
		"https://docs.costroid.com/existing-workflow says how to report from the workflow you have", eventName)
}

type reportFlags struct {
	rows         rowsFile
	budget       *decimal.Decimal
	installation string
	// agentResult is the agent job's result as the CI system states it,
	// empty when the report was not told.
	agentResult string
	// planResult is the result of the job that plans one project in each of its
	// runs, empty where the workflow has one plan.
	planResult string
	json       bool
	// preview prints the comment and posts nothing.
	preview bool
	// exitOnVerdict ends a report on GitLab CI or Azure Pipelines with the verdict's exit code.
	exitOnVerdict bool
	// budgetEmpty says --budget-usd was given empty, so it is no budget.
	budgetEmpty bool
	// recorded names the recorded run whose rows --rows holds, nil when the
	// rows are the pull request's own.
	recorded *comment.Recorded
	// stated is the pull request the job states, nil when its build system
	// says which it is.
	stated *statedPull
}

func parseReport(args []string, stdout, stderr io.Writer) (reportFlags, error) {
	set := flag.NewFlagSet("report", flag.ContinueOnError)
	rows := set.String("rows", "", "the rows file costroid run wrote")
	budget := set.String("budget-usd", "", "the run's cap in USD, read only when the run left no result object")
	installation := set.String("installation-id", os.Getenv(installationVariable), "the GitHub App installation, github:<id> or the bare number; GitLab uses the project id")
	agentResult := set.String("agent-result", os.Getenv(agentResultVariable), "the agent job's result: success, failure, cancelled or skipped, or none where the workflow runs no agent")
	planResult := set.String("plan-result", os.Getenv(planResultVariable), "on GitHub Actions, the result of the job that plans one project in each of its runs: success, failure, cancelled or skipped")
	asJSON := set.Bool("json", false, "print the result object on stdout")
	preview := set.Bool("preview", false, "print the comment and post nothing, as Markdown into a file or a pipe")
	exitOnVerdict := set.Bool("exit-on-verdict", false, "on GitLab CI and Azure Pipelines, exit 1 on a failure verdict and 3 on a neutral one")
	recorded := set.String("recorded", "", "RUN_ID,DATE: the rows are the recorded run RUN_ID's from DATE, not the pull request's")
	pullRequest := set.String("pull-request", "", "the address of the pull request's page, on a build system Costroid does not know")
	planStatus := set.String("plan-status", "", "with --pull-request, the commit status that passes when every plan of the pull request ended well")
	commit := set.String("commit", "", "with --pull-request, the head commit that was planned")
	// report ignores an argument, and so every word after one.
	if err := parseLeadingFlags(set, args, reportHelp, stdout, stderr); err != nil {
		return reportFlags{}, err
	}
	if *rows == "" {
		return reportFlags{}, errors.New("report needs --rows")
	}
	if *preview && *asJSON {
		return reportFlags{}, errors.New("report takes --preview or --json, not both")
	}
	if *preview && *exitOnVerdict {
		return reportFlags{}, errors.New("report takes --preview or --exit-on-verdict, not both")
	}
	flags := reportFlags{rows: rowsFile{path: *rows}, agentResult: *agentResult, planResult: *planResult, json: *asJSON, preview: *preview, exitOnVerdict: *exitOnVerdict}
	if *installation != "" {
		// An unreadable installation costs the comment its account link and
		// nothing else: a missing input never blocks the report.
		if number, ok := appInstallation(*installation); ok {
			flags.installation = number
		} else {
			fmt.Fprintf(stderr, "costroid: warning: --installation-id %q is not github:<id> or a GitHub App installation's bare number, so the comment links no account\n", *installation)
		}
	}
	var err error
	if flags.budget, flags.budgetEmpty, err = parseBudget(set, *budget); err != nil {
		return reportFlags{}, err
	}
	if !*preview {
		if flags.stated, err = parseStatement(set, orVariable(*pullRequest, pullRequestVariable), orVariable(*commit, commitVariable)); err != nil {
			return reportFlags{}, err
		}
	} else if *pullRequest != "" {
		return reportFlags{}, errors.New("report takes --preview or --pull-request, not both: a preview posts nothing")
	}
	if *planStatus != "" && flags.stated == nil {
		return reportFlags{}, errors.New("--plan-status names a status on a pull request's commit, so it needs --pull-request")
	}
	if err := checkPlanResult(flags); err != nil {
		return reportFlags{}, err
	}
	if flags.stated != nil {
		flags.stated.planStatus = *planStatus
		if *recorded != "" {
			return reportFlags{}, errors.New("report takes --recorded or --pull-request, not both")
		}
		if flags.agentResult, err = statedAgentResult(flags.agentResult); err != nil {
			return reportFlags{}, err
		}
	}
	if *recorded != "" {
		if flags.recorded, err = parseRecorded(*recorded); err != nil {
			return reportFlags{}, err
		}
	}
	return flags, nil
}

// parseRecorded reads --recorded: a CI run's id from 1 and the day it was
// recorded, apart by a comma.
func parseRecorded(value string) (*comment.Recorded, error) {
	id, date, found := strings.Cut(value, ",")
	runID, err := strconv.ParseInt(id, 10, 64)
	if err == nil && found {
		_, err = time.Parse(time.DateOnly, date)
	}
	if !found || err != nil || runID < 1 {
		return nil, fmt.Errorf("--recorded takes RUN_ID,DATE, such as 42368537950,2026-11-07, not %q", value)
	}
	return &comment.Recorded{RunID: runID, Date: date}, nil
}

// rowsReading is what the rows file gave the report, and why it gave no
// figures when it gave none. rowsSHA256 and fileSHA256 are the digests of
// the rows and of the file, empty when the file was not read to its end.
// origin says the line at fault states costroid/origin, and the ledger then
// says whether its value marks the demo's recorded run.
type rowsReading struct {
	ledger     comment.Ledger
	state      comment.State
	reason     comment.Reason
	line       int
	origin     bool
	rowsSHA256 string
	fileSHA256 string
}

// rowsDigest hashes the rows file as the report reads it: every byte of it,
// and each row's x_CostroidRowId, which name the rows whatever order or line
// endings the file gives them.
type rowsDigest struct {
	file    hash.Hash
	pending []byte
	ids     []string
	unnamed bool
}

func newRowsDigest() *rowsDigest {
	return &rowsDigest{file: sha256.New()}
}

// Write takes the bytes the rows reader reads and splits them into lines as
// that reader does.
func (d *rowsDigest) Write(p []byte) (int, error) {
	d.file.Write(p)
	rest := p
	for {
		end := bytes.IndexByte(rest, '\n')
		if end < 0 {
			d.pending = append(d.pending, rest...)
			return len(p), nil
		}
		d.row(append(d.pending, rest[:end]...))
		d.pending = d.pending[:0]
		rest = rest[end+1:]
	}
}

// row keeps one line's row id. The rows reader skips an empty line, so this
// does too.
func (d *rowsDigest) row(line []byte) {
	line = bytes.TrimSuffix(line, []byte{'\r'})
	if len(line) == 0 {
		return
	}
	var row struct {
		ID string `json:"x_CostroidRowId"`
	}
	if json.Unmarshal(line, &row) != nil || !rowIDPattern.MatchString(row.ID) {
		d.unnamed = true
		return
	}
	d.ids = append(d.ids, row.ID)
}

// sums returns the digest of the rows and of the file, once the file has been
// read to its end. The rows' digest is the SHA-256 of their row ids, sorted,
// each followed by a line feed. It is empty when a row names no row id.
func (d *rowsDigest) sums() (rows, file string) {
	d.row(d.pending)
	d.pending = nil
	file = hex.EncodeToString(d.file.Sum(nil))
	if d.unnamed {
		return "", file
	}
	slices.Sort(d.ids)
	sum := sha256.New()
	for _, id := range d.ids {
		io.WriteString(sum, id+"\n")
	}
	return hex.EncodeToString(sum.Sum(nil)), file
}

// readReportRows reads the rows a report in a job states. Standard input is
// the job's own, so it is read as it is. A row of the demo's recorded run
// refuses the file, as a row from a developer's machine does.
func readReportRows(rows rowsFile) (rowsReading, error) {
	return readRowsWith(rows, comment.ReadJobRows)
}

// readHeldRows reads the rows a person holds on their own machine, for
// costroid policy and for a preview. The demo's recorded run is read there as
// a run's rows, and the ledger says that it is one.
func readHeldRows(rows rowsFile) (rowsReading, error) {
	return readRowsWith(rows, comment.ReadRows)
}

func readRowsWith(rows rowsFile, read func(io.Reader) (comment.Ledger, error)) (rowsReading, error) {
	unread := rowsReading{state: comment.Unreadable, reason: comment.UnreadRowsFile}
	if !rows.alone() {
		// The agent's job wrote this path, so a link could name any file on
		// the runner.
		info, err := os.Lstat(rows.path)
		if errors.Is(err, fs.ErrNotExist) {
			return rowsReading{state: comment.Unreadable, reason: comment.NoRowsFile}, err
		}
		if err != nil {
			return unread, err
		}
		if !info.Mode().IsRegular() {
			return rowsReading{state: comment.Unreadable, reason: comment.NotAFile}, errors.New("the rows path is not a regular file")
		}
	}
	file, err := rows.open()
	if err != nil {
		return unread, err
	}
	defer file.Close()
	digest := newRowsDigest()
	ledger, err := read(io.TeeReader(file, digest))
	var invalid *comment.RowError
	if errors.As(err, &invalid) {
		recorded := errors.Is(err, policy.ErrRecordedRow)
		return rowsReading{
			ledger: comment.Ledger{Recording: recorded}, state: comment.Unreadable, reason: comment.InvalidRow,
			line: invalid.Line, origin: recorded || errors.Is(err, policy.ErrOriginRow),
		}, err
	}
	if err != nil {
		return unread, err
	}
	rowsSHA256, fileSHA256 := digest.sums()
	if ledger.Rows == 0 {
		return rowsReading{ledger: ledger, state: comment.NoRows, reason: comment.EmptyRowsFile, fileSHA256: fileSHA256}, nil
	}
	return rowsReading{ledger: ledger, state: comment.Reported, rowsSHA256: rowsSHA256, fileSHA256: fileSHA256}, nil
}

// reportCommand exits 0 once its flags parse and a CI system is found. A report
// is never why a job fails, so every failure after that ends as a line on
// stderr. Outside CI there is no job to protect, so it refuses and says why.
// --preview needs no CI system. On GitLab CI and Azure Pipelines, where no
// check can fail, --exit-on-verdict makes the job's exit code the gate:
// verdictExit gives it.
func reportCommand(ctx context.Context, args []string, std stdio) int {
	stdout, stderr := std.stdout, std.stderr
	flags, err := parseReport(args, stdout, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return cli.Fail(stderr, cli.Mistaken("report", err))
	}
	if err := flags.rows.hold(std.stdin); err != nil {
		return cli.Fail(stderr, err)
	}
	// A job that planned the projects and did not succeed may have kept nothing,
	// and its result says that a plan is missing.
	if err := flags.rows.gather(flags.stated != nil && flags.stated.planStatus != "" || flags.planMissing()); err != nil {
		// The report then says that the rows cannot be read.
		fmt.Fprintf(stderr, "costroid: warning: no rows are read from the directory: %v\n", err)
	}
	if flags.preview {
		return previewReport(ctx, flags, previewClock(), stdout, stderr)
	}
	system := cicontext.Detect(os.Getenv)
	if system == cicontext.NoSystem && flags.stated == nil {
		return cli.Fail(stderr, errNoCISystem)
	}
	if system == cicontext.GitHubActions && flags.stated != nil {
		return cli.Fail(stderr, cli.Mistaken("report", errors.New("on GitHub Actions the event names the pull request, so report takes no --pull-request there and no "+pullRequestVariable)))
	}
	if flags.exitOnVerdict && system == cicontext.GitHubActions {
		fmt.Fprintln(stderr, "costroid: warning: --exit-on-verdict applies on GitLab CI and Azure Pipelines only. On GitHub Actions the costroid check is the gate, so the report exits 0")
		flags.exitOnVerdict = false
	}
	if system == cicontext.AzurePipelines {
		stdout, stderr = azureLog{stdout, flags.json}, azureLog{stderr, false}
	}
	if system == cicontext.GitHubActions {
		if flags.recorded != nil && os.Getenv("GITHUB_EVENT_NAME") == followUpTrigger {
			return reportRecordedOnFork(ctx, flags, stdout, stderr)
		}
		if refusal := eventRefusal(os.Getenv("GITHUB_EVENT_NAME")); refusal != "" {
			fmt.Fprintf(stderr, "costroid: %s\n", refusal)
			return 0
		}
	}
	event := os.Getenv("GITHUB_EVENT_NAME")
	written := writtenPull{}
	onWritten := system == cicontext.GitHubActions && isPersonEvent(event)
	if onWritten {
		if written, err = readWrittenPull(event, os.Getenv("GITHUB_EVENT_PATH")); err != nil {
			fmt.Fprintf(stderr, "costroid: not posted: %s\n", cli.Plain(err))
			return 0
		}
	}
	input := rowsInput(flags, stderr)
	if onWritten && leftNothing(input) {
		why := errCommentNoRows
		if written.onIssue {
			why = errIssueNoRows
		}
		fmt.Fprintf(stderr, "costroid: not posted: %s\n", cli.Plain(why))
		return 0
	}
	var target reportTarget
	switch {
	case flags.stated == nil:
		input.RunURL = runURL(system)
		input.CIRun = ciRunFromEnvironment(os.Getenv)
		input.ReceiptsAsked = receiptsAsked(system, stderr)
		unplanned := !input.EstimateNote.OfPlan() && len(input.Ledger.Infrastructure.Figures) == 0 && (flags.planResult == "" || flags.planResult == agentSkipped)
		if flags.planMissing() {
			input = withPlanMissing(input, flags.planEnd(), focusfile.ReasonPlanFailed, focusfile.ReasonNoFile)
		}
		target, err = targetFromEnvironment(ctx, system, flags, stderr)
		switch {
		case err != nil || !onWritten:
		case written.onIssue:
			target.pull, err = bindAgentBranch(ctx, target.host, written)
		default:
			target.pull, err = bindWrittenPull(ctx, target.host, event, written, os.Getenv("GITHUB_REPOSITORY"))
		}
		target.started = onWritten
		if err == nil && onWritten {
			flags, input = heldToHead(flags, input, target.pull.head, stderr)
			if !written.onIssue {
				// A plan of another commit is none of this one.
				unplanned = unplanned || input.EstimateNote != nil && input.EstimateNote.Reason == focusfile.ReasonOtherCommit
				target.earlier, err = readEarlier(ctx, target.host, target.pull.head, unplanned)
			}
		}
	case input.State == comment.Reported:
		err = errStatedAgent
	default:
		input.RunURL = statedRunURL(system)
		target, err = statedTarget(ctx, *flags.stated, flags)
		switch {
		case target.planMissing:
			input = withPlanMissing(input, focusfile.ReasonPlanFailed, focusfile.ReasonPlanFailed)
		case err == nil && flags.rows.directory != nil && flags.rows.directory.empty:
			note := focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonNoProject)
			input.EstimateNote = &note
		}
		target.plansEnded = err == nil && flags.stated.planStatus != "" && !target.planMissing
	}
	input.HeadSHA = target.pull.head
	posted := false
	if err != nil {
		fmt.Fprintf(stderr, "costroid: not posted: %s\n", cli.Plain(err))
	} else {
		if input.Reason == comment.NoRowsFile && flags.agentResult == agentSucceeded && system == cicontext.GitHubActions {
			input.AppRefused = appRefused(ctx, target.host, os.Getenv)
		}
		input, posted = post(ctx, target, input, flags.rows, stderr)
	}
	publish(input, flags.json, stdout, stderr)
	if !flags.exitOnVerdict {
		return 0
	}
	conclusion := input.Conclusion()
	neutral := posted && conclusion == policy.Neutral
	switch {
	case posted && conclusion != policy.Failure && input.NothingPlanned():
		cli.Say(stderr, "costroid: no project was planned at this commit, which no limit holds back, so the report exits 0\n")
		return 0
	case neutral && input.PlanWithin() && input.PartWithin():
		cli.Say(stderr, "costroid: what the change reaches is not over the budget by the job's own figures, so the verdict is neutral and the report exits 0\n")
		return 0
	case neutral && input.PlanWithin():
		cli.Say(stderr, "costroid: the whole plan is within its limit by the job's own figures, so the verdict is neutral and the report exits 0\n")
		return 0
	case neutral && input.ChangesNothing():
		cli.Say(stderr, "costroid: the job's change set changes nothing, which no limit on the increase holds back, so the verdict is neutral and the report exits 0\n")
		return 0
	}
	code := verdictExit(conclusion)
	if flags.stated != nil && !posted && code != exitRejected {
		// Nobody can read what is not known, so it is no warning.
		cli.Say(stderr, "costroid: nothing was posted on the pull request, so the report exits %d\n", cli.ExitCouldNot)
		return cli.ExitCouldNot
	}
	cli.Say(stderr, "costroid: the verdict is %s, so the report exits %d\n", conclusion, code)
	return code
}

// reportRecordedOnFork posts a recorded run's report on a fork's pull request
// from a workflow_run job. The fork's own run holds a read-only token, and
// this job holds the base repository's. The finished run's head commit is
// bound to the fork's one open pull request as follow-up binds it, and the
// settings are read at the default branch, which this job runs from.
func reportRecordedOnFork(ctx context.Context, flags reportFlags, stdout, stderr io.Writer) int {
	repository := os.Getenv("GITHUB_REPOSITORY")
	input := rowsInput(flags, stderr)
	input.RunURL = runURL(cicontext.GitHubActions)
	input.CIRun = ciRunFromEnvironment(os.Getenv)
	finished, head, err := finishedPullRun(followUpTrigger, os.Getenv("GITHUB_EVENT_PATH"), repository, false)
	input.HeadSHA = head
	pull := pullContext{head: head, base: os.Getenv("GITHUB_SHA"), baseBranch: os.Getenv("GITHUB_REF_NAME")}
	var host scm.Reporter
	if err == nil {
		host, err = hostFromEnvironment(ctx, pull)
	}
	if err == nil {
		pull.pullRequest, err = confirmForkPull(ctx, host, finished, repository)
	}
	if err != nil {
		fmt.Fprintf(stderr, "costroid: not posted: %s\n", cli.Plain(err))
	} else {
		input, _ = post(ctx, reportTarget{host: host, pull: pull, installation: flags.installation, platform: os.Getenv(platformVariable), repository: checkedRepository()}, input, flags.rows, stderr)
	}
	publish(input, flags.json, stdout, stderr)
	return 0
}

// exitVerdictNeutral is report's own code, under --exit-on-verdict on GitLab
// CI and Azure Pipelines. The GitLab recipe allows the job to fail on it and
// on no other code, and the Azure recipe ends its step well on it, so a
// neutral verdict shows a warning and a failure verdict fails the pipeline. A
// whole plan within its limit is neutral too and exits 0, as Input.PlanWithin
// says, and so is a change set that changes nothing under a limit on the
// increase alone, as Input.ChangesNothing says: a warning on every good merge
// request is one nobody reads.
const exitVerdictNeutral = 3

// verdictExit maps the check's conclusion to the job's exit code. Neutral
// covers the warn-only period, a policy that could not run and a report that
// could not reach the host, so only a rule the policy found broken exits 1.
func verdictExit(conclusion string) int {
	switch conclusion {
	case policy.Success:
		return 0
	case policy.Failure:
		return exitRejected
	}
	return exitVerdictNeutral
}

// rowsInput is what the rows file, the run's result object beside it and the
// flags give a report, before any host is read, beside the accuracy record
// this build carries. When the action refused the artifact that carried
// them, neither file is read. The rows are a job's, so a recording among them
// refuses the file.
func rowsInput(flags reportFlags, stderr io.Writer) comment.Input {
	return inputFrom(flags, readReportRows, stderr)
}

// heldRowsInput is rowsInput for a preview, whose rows a person holds on
// their own machine: the demo's recorded run is read as a run's rows.
func heldRowsInput(flags reportFlags, stderr io.Writer) comment.Input {
	return inputFrom(flags, readHeldRows, stderr)
}

func inputFrom(flags reportFlags, read func(rowsFile) (rowsReading, error), stderr io.Writer) comment.Input {
	if refused := refusedArtifact(os.Getenv, stderr); refused != nil {
		return comment.Input{State: comment.Unreadable, Reason: comment.NoRowsFile, Refused: refused, Budget: runCap(flags, statedReason{}, stderr), Accuracy: &accuracy.Built}
	}
	rows, err := read(flags.rows)
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: %v\n", err)
	}
	stated, note := readRunReason(flags.rows, stderr), noteBeside(flags.rows, rows.ledger, stderr)
	input := comment.Input{
		Ledger:         rows.ledger,
		State:          rows.state,
		Reason:         rows.reason,
		ReasonLine:     rows.line,
		OriginRow:      rows.origin,
		RunReason:      runReasonFor(rows.state, stated.RunReason, stderr),
		ReaderLine:     stated.ReaderError,
		AgentError:     agentErrorFor(stated.AgentError, stderr),
		AgentStated:    agentStatedFor(stated.AgentStated, stderr),
		Budget:         runCap(flags, stated, stderr),
		RowsSHA256:     rows.rowsSHA256,
		RowsFileSHA256: rows.fileSHA256,
		Recorded:       flags.recorded,
		EstimateNote:   note,
		OwnBranch:      onOwnBranch(),
		Accuracy:       &accuracy.Built,
	}
	return withAgentResult(input, flags.agentResult, stderr)
}

// noteBeside is the estimate's note beside the rows, as a report of ledger,
// what the rows hold, says it.
func noteBeside(rows rowsFile, ledger comment.Ledger, stderr io.Writer) *focusfile.EstimateNote {
	note := readEstimateNote(rows, stderr)
	if note != nil && note.Reason == focusfile.ReasonNoProject && len(ledger.Infrastructure.Figures) > 0 {
		// A project was priced, so the word that there is none is of no use.
		return note.OfOthers()
	}
	return note
}

// readEstimateNote reads the note left beside the rows: that an estimate
// was not available, or the parts it left out for want of a quantity. nil
// when there is none. The agent's job wrote it, so a link, a large file or
// a note off its one form is ignored with a warning.
func readEstimateNote(rows rowsFile, stderr io.Writer) *focusfile.EstimateNote {
	if rows.otherCommit {
		note := focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonOtherCommit)
		return &note
	}
	if rows.directory != nil {
		return rows.directory.note
	}
	if rows.onStandardInput() {
		return nil
	}
	path := estimateNotePath(rows.path)
	data, err := readNoteFile(path, focusfile.MaxEstimateNoteBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var note focusfile.EstimateNote
	if err == nil {
		note, err = focusfile.ParseEstimateNote(data)
	}
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: the estimate's note %s is ignored: %v\n", path, err)
		return nil
	}
	return &note
}

// refusedArtifact reads what the action's install found in a costroid-rows
// artifact it refused: how many entries the artifact held besides the rows
// and the run object, and the first names, separated by a comma and a space.
// nil when the install refused nothing. A count that is not a whole number
// from 1 is still a refusal, of at least the entries named.
func refusedArtifact(getenv func(string) string, stderr io.Writer) *comment.RefusedArtifact {
	names, stated := getenv(refusedVariable), getenv(refusedCountVariable)
	if names == "" && stated == "" {
		return nil
	}
	var entries []string
	if names != "" {
		entries = strings.Split(names, ", ")
	}
	count, err := strconv.Atoi(stated)
	if least := max(len(entries), 1); err != nil || count < least {
		fmt.Fprintf(stderr, "costroid: warning: %s is %q, which is fewer than the entries the artifact was refused for, so the report counts %d\n", refusedCountVariable, stated, least)
		count = least
	}
	return &comment.RefusedArtifact{Count: count, Entries: entries}
}

// previewClock gives the time a preview's verdict is reached at, which the
// comment's machine block states to the second. A test holds it still, so
// that two previews of the same rows are the same bytes.
var previewClock clock = time.Now

// previewReport prints, as Markdown, the comment a report posts for the rows,
// and reads and posts nothing on any host. The verdict holds the rows to
// costroid.yml in the working directory, as costroid policy does, its
// prices.models included, the comment says so, and the amounts are shown. A rows file that is not there
// is refused: no job ran that could say why. So is --recorded beside the
// demo's recorded run: the flag names a CI run whose rows a report shows in
// place of a pull request's own, and a recording is no CI run's.
func previewReport(ctx context.Context, flags reportFlags, at time.Time, stdout, stderr io.Writer) int {
	if flags.recorded != nil && holdsRecording(flags.rows) {
		return cli.Fail(stderr, cli.Mistaken("report", fmt.Errorf("--recorded names a CI run whose rows these are, and %s holds the demo's recorded run, which is no CI run's: leave --recorded out", flags.rows)))
	}
	err := previewRowsExist(flags)
	if err == nil {
		input := heldRowsInput(flags, stderr)
		if flags.agentResult == "" && onlyEstimates(input) {
			// A person who priced a plan ran no agent, and no job is said to
			// have.
			input = withAgentResult(input, noAgentRuns, stderr)
		}
		prices := sync.OnceValues(catalog.Load)
		held := flags.rows
		if input.Refused == nil {
			held, input = holdToStatement(statedNames(policy.ConfigFromFile(configFile), prices, stderr), prices, flags.rows, input, readHeldRows, stderr)
		}
		input.Installation = flags.installation
		input.Amounts = comment.AmountsShown
		if input.Refused == nil && input.Recorded == nil {
			notes, settings := readOpportunityNotes(flags.rows, stderr), heldCommentSettings(stderr)
			input.CheaperSettings = readCheaperSettings(notes, settings, stderr)
			input.AvoidableCharges = readAvoidableCharges(notes, settings, stderr)
		}
		input.Verdict = previewVerdict(ctx, held, input.State, at, stderr)
		input.Preview = true
		err = printPreview(stdout, stderr, input, flags.rows)
	}
	if err != nil {
		return cli.Fail(stderr, err)
	}
	return 0
}

// onlyEstimates says that the rows a person holds are those of an estimate
// alone, with no word of a run beside them.
func onlyEstimates(input comment.Input) bool {
	return input.State == comment.NoRows && input.RunReason == "" && input.AgentError == "" && input.ReaderLine == "" && input.Refused == nil &&
		(len(input.Ledger.Infrastructure.Figures) > 0 || input.EstimateNote.OfClusters() != nil)
}

// heldCommentSettings are the comment settings of the costroid.yml in the
// working directory, and nil when it does not read, which turns the cheaper
// settings off as a report does.
func heldCommentSettings(stderr io.Writer) *comment.Config {
	data, err := os.ReadFile(configFile)
	if errors.Is(err, fs.ErrNotExist) {
		return &comment.Config{}
	}
	var settings comment.Config
	if err == nil {
		settings, _, err = comment.ParseConfig(data)
	}
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: no cheaper setting is stated: %v\n", err)
		return nil
	}
	return &settings
}

// printPreview prints the comment on standard output and nothing else there,
// so a preview written to a file is what the report would post. At a terminal
// it is the text costroid demo shows, without Markdown or the machine block.
// The verdict sentence then goes to standard error as the last line, where a
// terminal leaves the eye. Above it, a preview of the demo's recorded run says whose
// figures the sentence states. A pipe and a file get the two one to a line.
// At a terminal the sentence is the last paragraph, wrapped, as costroid
// policy and costroid demo end on it: a blank line under the note, and the
// first of them a blank line under what the terminal shows above.
func printPreview(stdout, stderr io.Writer, input comment.Input, rows rowsFile) error {
	body, err := comment.Comment(input)
	if err != nil {
		return err
	}
	if cli.AtTerminal(stdout) {
		body = forTerminal(body)
	}
	if _, err := io.WriteString(stdout, body); err != nil {
		return err
	}
	sentence, notes, terminal := comment.VerdictSentence(input), cli.Notes(stderr), cli.AtTerminal(stderr)
	if terminal {
		sentence = strings.TrimSuffix(wrap(sentence, terminalWidth), "\n")
		if cli.AtTerminal(stdout) || cli.Said(stderr) {
			fmt.Fprintln(notes)
		}
	}
	if input.State == comment.Reported && input.Ledger.Recording {
		sayRecording(stderr, rows)
		if terminal {
			fmt.Fprintln(notes)
		}
	}
	_, err = fmt.Fprintln(notes, sentence)
	return err
}

// holdsRecording says whether the rows are the demo's recorded run, as
// costroid policy and a preview read them. Rows that do not read are none:
// the command that reads them says what is wrong.
func holdsRecording(rows rowsFile) bool {
	reading, err := readHeldRows(rows)
	return err == nil && reading.state == comment.Reported && reading.ledger.Recording
}

// recordingNote says that a rows file holds the demo's recorded run, on
// standard error, where a script that reads the result does not meet it.
const recordingNote = "costroid: %s holds the demo's recorded run: no spend of yours\n"

func sayRecording(stderr io.Writer, rows rowsFile) {
	cli.Say(stderr, recordingNote, rows)
}

// previewRowsExist refuses a rows path with no file at it, unless the agent's
// job was skipped or the action refused the artifact, which the comment
// states in place of the rows.
func previewRowsExist(flags reportFlags) error {
	if flags.rows.onStandardInput() {
		return nil
	}
	_, err := os.Lstat(flags.rows.path)
	if !errors.Is(err, fs.ErrNotExist) || flags.agentResult == agentSkipped || flags.agentResult == noAgentRuns ||
		os.Getenv(refusedVariable) != "" || os.Getenv(refusedCountVariable) != "" {
		return nil
	}
	return cli.Stopped("no rows file at "+flags.rows.path, "costroid run writes one at --out, and costroid demo --out FILE writes a recorded run's.")
}

// previewVerdict evaluates the policy offline at the given time. It reads no
// workflow history, so a rule that fails warns, as it does under costroid
// policy without --workflow-added.
func previewVerdict(ctx context.Context, rows rowsFile, state comment.State, at time.Time, stderr io.Writer) *policy.Verdict {
	usage, err := reportUsage(rows, state)
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: %v\n", err)
	}
	verdict, err := policy.Evaluate(ctx, policy.Request{
		Usage:  usage,
		Trust:  policy.Unverified,
		Config: policy.ConfigFromFile(configFile),
		At:     at,
	})
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: %v\n", err)
		return nil
	}
	if problem := verdict.ConfigProblem(); problem != nil {
		fmt.Fprintf(stderr, "costroid: warning: %v\n", problem)
	}
	return &verdict
}

// maxRunResult bounds the run's result object the report reads. The object
// the run writes is a few kilobytes.
const maxRunResult = 1 << 20

// statedReason is what the run's result object says about why the run wrote
// no rows, about the error its agent ended in, and about the cap it was given.
// The comment cleans ReaderError again before it shows it.
type statedReason struct {
	RunReason   reason.Reason     `json:"run_reason"`
	ReaderError string            `json:"reader_error"`
	AgentError  *statedAgentError `json:"agent_error"`
	AgentStated *statedFigure     `json:"agent_stated"`
	// Cap is the run's cap, nil when the run was given none.
	Cap *recordCap `json:"cap"`
	// read says an object was read, so its cap, or its lack of one, is the
	// run's own.
	read bool
}

// recordCap is the cap the run's object states, as costroid run and
// ingest-run --cap-usd recorded it.
type recordCap struct {
	Currency string `json:"currency"`
	Amount   string `json:"amount"`
}

// statedFigure is the agent's own figure for the run, in its own unit, as the
// run's object states it.
type statedFigure struct {
	Unit     string `json:"unit"`
	Quantity string `json:"quantity"`
	Source   string `json:"source"`
}

// statedAgentError is the class of error the run says its agent ended in.
type statedAgentError struct {
	Class string `json:"class"`
}

// readRunReason reads the reason from the result object costroid run or
// ingest-run wrote beside the rows. The agent's job wrote that file, as it
// wrote the rows, so only the reason, the reader's error line, the agent's
// error class, the agent's own figure and the cap are read, and only a reason,
// a class or a figure from its closed list, and a cap in USD above 0, is used.
// A run that wrote no object, as an older release does, gives no reason, and
// neither do rows on standard input, which no object stands beside.
func readRunReason(rows rowsFile, stderr io.Writer) statedReason {
	if rows.onStandardInput() {
		return statedReason{}
	}
	path := rows.runResult()
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return statedReason{}
	}
	if err == nil && !info.Mode().IsRegular() {
		err = errors.New("not a regular file")
	}
	if err == nil && info.Size() > maxRunResult {
		err = fmt.Errorf("larger than %d bytes", maxRunResult)
	}
	var object statedReason
	if err == nil {
		err = readJSON(path, &object)
	}
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: the run's result object %s is ignored: %v\n", path, err)
		return statedReason{}
	}
	object.read = true
	return object
}

func readJSON(path string, into any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, into)
}

// agentErrorFor keeps the agent's error class when it is on the closed list.
func agentErrorFor(stated *statedAgentError, stderr io.Writer) adapter.AgentError {
	if stated == nil {
		return ""
	}
	class := adapter.AgentError(stated.Class)
	if reason.AgentErrorFix(class) == "" {
		fmt.Fprintf(stderr, "costroid: warning: the agent's error class %q is not one this release knows, so it is ignored\n", stated.Class)
		return ""
	}
	return class
}

// agentStatedFor keeps the agent's own figure when its unit, source and
// quantity are ones this release states. It is copied as the run stated it,
// and never converted.
func agentStatedFor(stated *statedFigure, stderr io.Writer) *adapter.Stated {
	if stated == nil {
		return nil
	}
	figure := adapter.Stated{Unit: stated.Unit, Quantity: stated.Quantity, Source: stated.Source}
	if !comment.KnownStated(figure) {
		fmt.Fprintln(stderr, "costroid: warning: the run's object states a figure of the agent's own in a unit or from a source this release does not know, so it is ignored")
		return nil
	}
	return &figure
}

// The results GitHub Actions states for a job a report needs.
const (
	agentSucceeded = "success"
	agentFailed    = "failure"
	agentCancelled = "cancelled"
	agentSkipped   = "skipped"
)

// noAgentRuns is the value of the agent's result where the workflow runs no
// agent, as one that only prices a Terraform plan.
const noAgentRuns = "none"

// planMissing reports that the job that plans the projects did not succeed, so
// one of them is missing whatever the rows hold.
func (f reportFlags) planMissing() bool {
	return f.planResult != "" && f.planResult != agentSucceeded
}

// planEnd is why the estimate of a job that did not succeed is missing: it did
// not run, as on a comment beside an agent that does, or it ended in an error.
func (f reportFlags) planEnd() string {
	if f.planResult == agentSkipped {
		return focusfile.ReasonNoFile
	}
	return focusfile.ReasonPlanFailed
}

// checkPlanResult refuses a plan's result that is none a job has, and one where
// the report has another word for it.
func checkPlanResult(flags reportFlags) error {
	switch flags.planResult {
	case "":
		return nil
	case agentSucceeded, agentFailed, agentCancelled, agentSkipped:
	default:
		return fmt.Errorf("--plan-result is success, failure, cancelled or skipped, as the job's result reads, not %q", flags.planResult)
	}
	if flags.stated != nil {
		return errors.New("--plan-result is a job's of GitHub Actions: with --pull-request, name the status of the plans with --plan-status")
	}
	return nil
}

// withAgentResult applies the agent job's result. A skipped job wrote no
// rows, so a report whose rows file is empty or absent says the agent did not
// run, in place of any other reason. A result the report does not know is
// ignored, and so is a skipped job, or the word that the workflow runs no
// agent, beside a rows file that holds an agent's rows or a line that is not a
// row, which says more than the result does.
func withAgentResult(input comment.Input, result string, stderr io.Writer) comment.Input {
	switch result {
	case "":
		return input
	case agentSucceeded, agentFailed, agentCancelled:
		ran := false
		input.AgentSkipped = &ran
		return input
	case agentSkipped, noAgentRuns:
	default:
		fmt.Fprintf(stderr, "costroid: warning: the agent's result %q is not success, failure, cancelled, skipped or none, so it is ignored\n", result)
		return input
	}
	if input.State != comment.NoRows && input.Reason != comment.NoRowsFile {
		if result == noAgentRuns {
			fmt.Fprintln(stderr, "costroid: warning: the workflow says that it runs no agent, and the rows file holds an agent's rows or cannot be read, so that is ignored")
			return input
		}
		fmt.Fprintln(stderr, "costroid: warning: the agent's job reads skipped, and the rows file is not empty, so the result is ignored")
		return input
	}
	if result == noAgentRuns {
		input.State, input.Reason, input.ReasonLine, input.RunReason = comment.NoRows, comment.NoAgent, 0, ""
		return input
	}
	skipped := true
	input.State, input.Reason, input.ReasonLine, input.RunReason = comment.NoRows, comment.AgentSkipped, 0, ""
	input.AgentSkipped = &skipped
	return input
}

// runReasonFor keeps the run's reason for an empty rows file. A reason this
// release does not know, from a newer run, is ignored, and so is one beside a
// rows file that is not empty, which says more than the reason does.
func runReasonFor(state comment.State, reason reason.Reason, stderr io.Writer) reason.Reason {
	switch {
	case reason == "":
		return ""
	case reason.Sentence() == "":
		fmt.Fprintf(stderr, "costroid: warning: the run's reason %q is not one this release knows, so it is ignored\n", reason)
		return ""
	case state != comment.NoRows:
		fmt.Fprintf(stderr, "costroid: warning: the run's reason %s is ignored, because only an empty rows file carries one\n", reason)
		return ""
	}
	return reason
}

// post posts the check and the comment, and returns the input as posted: with
// the installation, the amounts setting, the policy's verdict and the check
// run's id.
func post(ctx context.Context, target reportTarget, input comment.Input, rows rowsFile, stderr io.Writer) (comment.Input, bool) {
	whole := ctx
	ctx, cancel := context.WithTimeout(ctx, reportTimeout)
	defer cancel()
	host, pull := target.host, resolveBaseHead(ctx, target.host, target.pull, stderr)
	input.Installation = target.installation
	input.AccountHost = target.accountHost
	input.Platform, input.Repository, input.PullRequest = target.platform, target.repository, pull.pullRequest
	// A recorded run's report is posted on a fork's pull request too.
	input.OwnBranch = pull.pullRequest > 0 && !pull.fork && input.Recorded == nil
	shown, settings := resolveSettings(ctx, host, pull.settingsRef(), stderr)
	input.Amounts = shown
	found := func() *opportunity.Found { return nil }
	var planned []string
	if input.Refused == nil && input.Recorded == nil {
		notes := readOpportunityNotes(rows, stderr)
		planned = plannedDirectories(notes)
		found = askOpportunities(ctx, target, pull, settings, notes, stderr)
		input.CheaperSettings = readCheaperSettings(notes, settings, stderr)
		input.AvoidableCharges = readAvoidableCharges(notes, settings, stderr)
	}
	could := couldSuggest(ctx, target, pull, settings, input)
	reverted := askReverted(ctx, target, pull, input, stderr)
	commits := policy.Commits{Base: pull.settingsRef(), Head: pull.head, PullRequest: pull.pullRequest > 0 || pull.branch}
	base := readBaseConfig(ctx, host, commits)
	prices := sync.OnceValues(catalog.Load)
	names := statedNames(base, prices, stderr)
	held := rows
	if input.Refused == nil {
		held, input = holdToStatement(names, prices, rows, input, readReportRows, stderr)
	}
	if input.ReceiptsAsked {
		input.Receipt, input.ReceiptsAsked = readReceipt(ctx, host, pull, settings, names, rows, stderr)
	}
	// A recorded run's figures were spent on no commit of this pull request,
	// so they join no total and no baseline.
	var (
		runs  earlierRuns
		month *policy.Month
		kept  *comment.BlockMonth
		at    = time.Now()
	)
	noted := newNotedRuns(host, pull, input)
	if input.Recorded == nil {
		var (
			asked   = input
			reading sync.WaitGroup
			unread  error
		)
		months, lists := host.(scm.Month)
		reads := (lists || noted != nil) && pull.pullRequest > 0 && sets(base, monthKeys)
		if reads && lists {
			reading.Go(func() { month, kept, unread = readMonth(whole, months, asked, at) })
		}
		if noted != nil {
			runs = noted.readPull(ctx, pull, base, stderr)
		} else {
			runs = readLifetime(ctx, host, pull, input, target.started, stderr)
		}
		if reads && noted != nil {
			// The notes are asked for in turn, and at is known by now.
			month, unread = noted.readMonth(whole, base)
		}
		if reads {
			reading.Wait()
			if unread != nil {
				fmt.Fprintf(stderr, "costroid: warning: the month's total is missing or read in part: %v\n", unread)
			}
			// The month was read in a time of its own, so what follows keeps the
			// time that was left before.
			ends, _ := ctx.Deadline()
			ctx, cancel = context.WithTimeout(whole, ends.Sub(at))
			defer cancel()
		}
	}
	input.Lifetime = runs.lifetime
	// The check run's object states every amount. A total of the whole
	// repository's month stays out of it where the comment withholds amounts.
	if shown == comment.AmountsShown {
		input.Month = kept
	}
	// Where no check run lasts, the warn-only period ends by enforce alone.
	measured := measuredReports(runs.lifetime)
	if noted != nil {
		measured = 0
	}
	if input.Refused == nil {
		input.Verdict = decideVerdict(ctx, host, verdictRequest{
			commits:  commits,
			config:   base,
			start:    func(ctx context.Context) policy.Start { return workflowStart(ctx, host, pull, stderr) },
			rows:     held,
			state:    input.State,
			earlier:  runs.earlier,
			baseline: runs.baseline,
			month:    month,
			measured: measured,
			at:       at,
		}, stderr)
		if shown != comment.AmountsShown {
			input.Verdict = withoutMonthCost(input.Verdict)
		}
		if target.started && runs.unread != nil && target.earlier.Estimated == 0 && len(input.Ledger.Infrastructure.Figures) == 0 && limitsInfrastructure(input.Verdict) {
			fmt.Fprintf(stderr, "costroid: not posted: whether an infrastructure limit failed on an earlier commit could not be read: %s\n", cli.Plain(runs.unread))
			return input, false
		}
		input = input.WithEarlier(target.earlier).WithStanding(runs.standing).WithLastEstimate(runs.estimate, target.started)
		input.Approval = reportApproval(ctx, host, pull, input.Verdict, stderr)
	}
	input = input.WithNothingPlanned(target.plansEnded)
	input.Opportunities = found()
	input.StatedOpportunities = statedOpportunities(input.Opportunities, pull.description)
	input.CouldSuggest = could()
	input.Reverted = reverted()
	input, unchecked := postInputCheck(ctx, host, input, stderr)
	var unsaid error
	if pull.pullRequest > 0 {
		unsaid = postComment(ctx, host, input, runs.lifetime, pull.pullRequest, noted, stderr)
	}
	if settings != nil && settings.Suggestions && speaksForSuggestions(target, pull, input) {
		suggest(ctx, host, pull, input, planned, stderr)
	}
	if pull.fork && forbidden(unchecked) && forbidden(unsaid) {
		cli.Say(stderr, "costroid: a fork's pull request gets a read-only token, so nothing was posted: %s says how its check is posted\n", forkCheckPage)
	}
	return input, unsaid == nil
}

// withoutMonthCost leaves what the month cost out of a verdict.
func withoutMonthCost(verdict *policy.Verdict) *policy.Verdict {
	if verdict == nil {
		return nil
	}
	without := *verdict
	without.Results = slices.Clone(verdict.Results)
	for index := range without.Results {
		if without.Results[index].Rule == policy.RuleMonthlyBudget {
			without.Results[index].CostUSD = ""
		}
	}
	return &without
}

// forbidden reports a post the host refused because the token may not write.
func forbidden(err error) bool {
	var refused *scm.StatusError
	return errors.As(err, &refused) && refused.Status == http.StatusForbidden
}

// forkCheckPage is the section on the check of a fork's pull request, which a
// workflow_run job posts.
const forkCheckPage = "https://docs.costroid.com/required-check#a-forks-pull-request"

// publish hands the result to the job: the step's outputs and its summary
// where GitHub Actions names their files, and the result object on stdout
// under --json. A failure here is a warning, as a failed post is.
func publish(input comment.Input, asJSON bool, stdout, stderr io.Writer) {
	if path := os.Getenv("GITHUB_OUTPUT"); path != "" {
		if err := writeOutputs(path, input); err != nil {
			fmt.Fprintf(stderr, "costroid: warning: %v\n", err)
		}
	}
	if path := os.Getenv("GITHUB_STEP_SUMMARY"); path != "" {
		if err := writeSummary(path, input); err != nil {
			fmt.Fprintf(stderr, "costroid: warning: %v\n", err)
		}
	}
	if asJSON {
		if err := printResult(stdout, input); err != nil {
			fmt.Fprintf(stderr, "costroid: warning: %v\n", err)
		}
	}
}

// writeOutputs appends name=value lines. Every value is one line, so no
// value can start another output.
func writeOutputs(path string, input comment.Input) error {
	outputs, err := comment.Outputs(input)
	if err != nil {
		return fmt.Errorf("step outputs: %w", err)
	}
	var lines strings.Builder
	for _, output := range outputs {
		lines.WriteString(output.Name + "=" + output.Value + "\n")
	}
	return appendTo(path, "step outputs", lines.String(), 0o644)
}

func writeSummary(path string, input comment.Input) error {
	summary, err := comment.Summary(input)
	if err != nil {
		return fmt.Errorf("job summary: %w", err)
	}
	return appendTo(path, "job summary", summary, 0o644)
}

// appendTo writes text after what a file holds. A file it makes has the mode.
func appendTo(path, what, text string, mode os.FileMode) error {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, mode)
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	_, err = file.WriteString(text)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

// printResult prints the result object exactly as the check run carries it.
func printResult(stdout io.Writer, input comment.Input) error {
	result, err := comment.Result(input)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(stdout, result); err != nil {
		return fmt.Errorf("print the result: %w", err)
	}
	return nil
}

// resolveAmounts says whether the report's comment shows amounts, by the
// comment.show_cost rule as amounts.Read applies it. What costroid.yml holds
// that the comment does not read, and what could not be read, are warnings.
// It spends part of the report's time at most, so the check still posts.
func resolveAmounts(ctx context.Context, host scm.Reporter, ref string, stderr io.Writer) comment.Amounts {
	shown, _ := resolveSettings(ctx, host, ref, stderr)
	return shown
}

// resolveSettings is resolveAmounts, beside the comment's settings as
// costroid.yml states them at ref, nil when the file could not be read.
func resolveSettings(ctx context.Context, host scm.Reporter, ref string, stderr io.Writer) (comment.Amounts, *comment.Config) {
	ctx, cancel := context.WithTimeout(ctx, settingsTimeout)
	defer cancel()
	setting := amounts.Read(ctx, host, ref)
	for _, line := range setting.Warnings {
		fmt.Fprintln(stderr, line)
	}
	if setting.Unread != nil {
		fmt.Fprintf(stderr, "costroid: warning: %s: %v\n", configFile, setting.Unread)
	}
	if setting.Unseen != nil {
		fmt.Fprintf(stderr, "costroid: warning: repository visibility: %v\n", setting.Unseen)
	}
	return setting.Amounts, setting.Config
}

// postComment posts a report's comment. One that is not posted ends as a line on
// stderr and the error.
func postComment(ctx context.Context, host scm.Reporter, input comment.Input, lifetime *comment.Lifetime, pullRequest int, noted *notedRuns, stderr io.Writer) error {
	body, err := comment.CommentWithLifetime(input, lifetime)
	if err != nil {
		fmt.Fprintf(stderr, "costroid: comment not posted: %s\n", cli.Plain(err))
		return err
	}
	noun := comment.RequestNoun(input.AccountHost)
	if finder, ok := host.(scm.CommentFinder); ok && input.NothingPlanned() && input.Conclusion() != policy.Failure {
		// The comment of an earlier commit must not stand as this one's. Where
		// there is none, there is nothing to say.
		found, err := finder.HasComment(ctx, pullRequest, comment.Marker)
		if err != nil {
			fmt.Fprintf(stderr, "costroid: comment not posted: %s\n", cli.Plain(err))
			return err
		}
		if !found {
			cli.Say(stderr, "costroid: no project was planned at this commit and %s %d has no comment of an earlier one, so none is posted\n", noun, pullRequest)
			return nil
		}
	}
	upsert := host.UpsertComment
	if threads, ok := host.(scm.ThreadReporter); ok {
		upsert = func(ctx context.Context, pullRequest int, marker, body string) error {
			return threads.UpsertThread(ctx, pullRequest, marker, body, input.Conclusion() == policy.Failure)
		}
	}
	if noted != nil {
		upsert = func(ctx context.Context, _ int, marker, body string) error {
			return noted.write(ctx, marker, body, stderr)
		}
	}
	if err := upsert(ctx, pullRequest, comment.Marker, body); err != nil {
		fmt.Fprintf(stderr, "costroid: comment not posted: %s\n", cli.Plain(err))
		return err
	}
	cli.Say(stderr, "costroid: comment on %s %d\n", noun, pullRequest)
	return nil
}

// measuredReports counts the pull request's reports with a measured figure,
// this run's included, as the lifetime reader added them up. The reader counts
// a report once per currency, so the count is the largest of those counts. It
// reads low when reports state measured figures in different currencies, and a
// low count only lets the period run longer. A history that could not be read
// counts none, so the period runs its 7 days.
func measuredReports(lifetime *comment.Lifetime) int {
	if lifetime == nil {
		return 0
	}
	count := 0
	for _, figure := range lifetime.Figures {
		if figure.Basis == string(focus.Measured) {
			count = max(count, figure.Reports)
		}
	}
	return count
}

// reportUsage reads the rows again for the policy. A file the comment could
// not read gives the policy no rows either.
func reportUsage(rows rowsFile, state comment.State) (policy.Usage, error) {
	if state != comment.Reported && state != comment.NoRows {
		return policy.Usage{}, nil
	}
	file, err := rows.open()
	if state == comment.NoRows && errors.Is(err, fs.ErrNotExist) {
		return policy.Usage{}, nil
	}
	if err != nil {
		return policy.Usage{}, err
	}
	defer file.Close()
	usage, err := policy.ReadUsage(file)
	if err != nil {
		return policy.Usage{}, err
	}
	return usage, nil
}

// readBaseConfig reads costroid.yml at the commit the settings are read at,
// in part of the report's time, so the check still posts.
func readBaseConfig(ctx context.Context, host scm.Reporter, commits policy.Commits) policy.ConfigFile {
	ctx, cancel := context.WithTimeout(ctx, settingsTimeout)
	defer cancel()
	return policy.ReadConfig(ctx, host, commits)
}

// statedNames is what costroid.yml, as the base holds it, states of model
// names under prices.models. A file that could not be read or parsed states
// nothing, and the verdict's own warning names it. Each entry that is not
// applied is a warning, and so is a value that is no list.
func statedNames(settings policy.ConfigFile, prices func() (*catalog.Catalog, error), stderr io.Writer) catalog.Names {
	if settings.Unread != nil || !settings.Found {
		return catalog.Names{}
	}
	names, problems, err := config.Names(settings.Data, prices)
	if err != nil {
		return catalog.Names{}
	}
	for _, problem := range problems {
		refused := "an entry of prices.models"
		if problem.Path == config.ModelsPath {
			refused = "prices.models"
		}
		fmt.Fprintf(stderr, "costroid: warning: %s: %s is not applied: %s\n", configFile, refused, problem)
	}
	return names
}

// holdToStatement holds the run's rows to what the base states of model
// names: a row priced as another model than the base gives its name is
// priced again, in memory, and the comment's ledger is read again from the
// rows so held. The rows file stays as the run wrote it, and so do its
// digests. It gives the rows the verdict reads, and the input with what
// holding found. Rows that gave no figures are left as they are.
func holdToStatement(names catalog.Names, prices func() (*catalog.Catalog, error), rows rowsFile, input comment.Input, read func(rowsFile) (rowsReading, error), stderr io.Writer) (rowsFile, comment.Input) {
	if input.State != comment.Reported {
		return rows, input
	}
	data, err := rows.read()
	var found policy.Held
	if err == nil {
		data, found, err = policy.HoldRows(data, names, prices)
	}
	held, reading := rows, rowsReading{}
	held.priced = data
	if err == nil && len(found.Repriced) > 0 {
		reading, err = read(held)
	}
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: the rows are not held to %s's prices.models: %v\n", configFile, err)
		input.Prices = comment.Prices{Unheld: true}
		return rows, input
	}
	input.Prices = comment.PricesHeld(found)
	if len(found.Repriced) == 0 {
		return rows, input
	}
	input.Ledger = reading.ledger
	return held, input
}

// workflowStart reads when the workflow this job runs from reached the base
// branch, at the commit the settings are read at. A host without the history,
// as GitLab and Azure Repos are here, starts no period.
func workflowStart(ctx context.Context, host scm.Reporter, pull pullContext, stderr io.Writer) policy.Start {
	history, ok := host.(policy.History)
	if !ok {
		return policy.Start{}
	}
	path, err := policy.WorkflowPath(os.Getenv("GITHUB_WORKFLOW_REF"), os.Getenv("GITHUB_REPOSITORY"))
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: %v\n", err)
		return policy.Start{}
	}
	start, err := policy.ReadStart(ctx, history, path, pull.settingsRef())
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: %v\n", err)
	}
	return start
}

// receiptsVariable is the action's receipts input: true asks the report to
// read the receipt the pull request's author posted.
const receiptsVariable = "COSTROID_RECEIPTS"

// receiptsAsked reads whether the workflow asked for receipts. Only a report
// on GitHub reads one in this release.
func receiptsAsked(system cicontext.System, stderr io.Writer) bool {
	switch value := os.Getenv(receiptsVariable); {
	case value == "" || value == "false":
		return false
	case value != "true":
		noReceipt(stderr, fmt.Sprintf("%s is %q, neither true nor false", receiptsVariable, value))
		return false
	case system != cicontext.GitHubActions:
		noReceipt(stderr, "this release reads a receipt on GitHub alone")
		return false
	}
	return true
}

// receiptHost is what reading a receipt needs from the host: who opened the
// pull request and from which branch, and the comments its author posted.
type receiptHost interface {
	PullOrigin(ctx context.Context, number int) (scm.PullOrigin, error)
	AuthorComments(ctx context.Context, pullRequest int, author, marker string) ([]scm.AuthoredComment, error)
	LastEdit(ctx context.Context, comment scm.AuthoredComment) (scm.CommentEdit, error)
	PullCommitAuthors(ctx context.Context, number int) ([]scm.PullCommit, bool, error)
}

// readReceipt reads the newest receipt the pull request's author posted, and
// prices its sessions at the catalog this binary carries. It answers whether
// the comment states a receipt line: false when it could not read one, on a
// fork's pull request, which this release leaves out, on a pull request an
// App opened, which has no developer's machine behind it, and when every
// session the receipt states is one the run's own rows hold. Nothing it returns
// reaches a rule, a total or the verdict.
func readReceipt(ctx context.Context, host scm.Reporter, pull pullContext, settings *comment.Config, names catalog.Names, rows rowsFile, stderr io.Writer) (*comment.Receipt, bool) {
	reader, readable := host.(receiptHost)
	if !readable || pull.pullRequest < 1 {
		return nil, false
	}
	if settings == nil {
		noReceipt(stderr, configFile+" on the base branch could not be read")
		return nil, false
	}
	origin, err := reader.PullOrigin(ctx, pull.pullRequest)
	if err != nil {
		noReceipt(stderr, cli.Plain(err))
		return nil, false
	}
	if origin.Fork {
		noReceipt(stderr, "this release reads none on a fork's pull request")
		return nil, false
	}
	if origin.Bot {
		return nil, false
	}
	posted, err := reader.AuthorComments(ctx, pull.pullRequest, origin.Author, receipts.Marker)
	if err != nil {
		noReceipt(stderr, cli.Plain(err))
		return nil, false
	}
	comments := make([]receipts.Posted, len(posted))
	for index, each := range posted {
		comments[index] = receipts.Posted{ID: each.ID, Body: each.Body, CreatedAt: each.CreatedAt, UpdatedAt: each.UpdatedAt}
	}
	edited := func(newest receipts.Posted) receipts.Edit {
		at := slices.IndexFunc(posted, func(each scm.AuthoredComment) bool { return each.ID == newest.ID })
		return lastEdit(ctx, reader, posted[at], origin.Author, stderr)
	}
	reading, found := receipts.Newest(comments, origin.Branch, !settings.ReceiptsOff, edited)
	if !found {
		return nil, true
	}
	stated := &comment.Receipt{CommentID: reading.Comment.ID, CreatedAt: reading.Comment.CreatedAt, Stated: reading.Stated, SHA256: reading.SHA256, Author: origin.Author}
	if reading.Refused != "" {
		stated.Refused = comment.ReceiptReason(reading.Refused)
		return stated, true
	}
	if err := priceReceipt(stated, reading.Receipt, names, runSessions(rows)); err != nil {
		noReceipt(stderr, err.Error())
		return nil, false
	}
	stated.LeftOut = receiptLeftOut(reading.Receipt)
	placeReceipt(ctx, reader, pull, reading.Receipt.Head, stated, stderr)
	return stated, true
}

// lastEdit asks the host who last edited the author's comment. An answer that
// cannot be read names no one, so the receipt is refused, and the log says
// why.
func lastEdit(ctx context.Context, reader receiptHost, posted scm.AuthoredComment, author string, stderr io.Writer) receipts.Edit {
	edit, err := reader.LastEdit(ctx, posted)
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: who last edited the receipt could not be read, so the receipt is refused: %s\n", cli.Plain(err))
		return receipts.Edit{}
	}
	return receipts.Edit{Body: edit.Body, At: edit.At, ByAuthor: !edit.At.IsZero() && strings.EqualFold(edit.Editor, author)}
}

// receiptLeftOut is what the receipt says it does not count. Version 0.1 of the
// contract says it of whole sessions alone.
func receiptLeftOut(read receipts.Receipt) comment.ReceiptLeftOut {
	left := comment.ReceiptLeftOut{Sessions: int64(read.SessionsOmitted)}
	if read.LeftOut != nil {
		left.SessionsUnread, left.WebSearches = read.LeftOut.SessionsUnread, read.LeftOut.WebSearches
		left.RequestsWithoutBranch, left.RequestsWithoutTime, left.RequestsUnnamed = read.LeftOut.RequestsWithoutBranch, read.LeftOut.RequestsWithoutTime, read.LeftOut.RequestsUnnamed
	}
	return left
}

// placeReceipt sets the receipt's commit beside the pull request's: how many
// came after it up to the report's head, and who else wrote on it. A
// list that cannot be read, or that GitHub cut, leaves out what it cannot
// say.
func placeReceipt(ctx context.Context, reader receiptHost, pull pullContext, head string, stated *comment.Receipt, stderr io.Writer) {
	commits, capped, err := reader.PullCommitAuthors(ctx, pull.pullRequest)
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: the pull request's commits could not be read, so the receipt's line says nothing of them: %s\n", cli.Plain(err))
		return
	}
	others := map[string]bool{}
	for _, commit := range commits {
		if commit.Author != "" && !strings.EqualFold(commit.Author, stated.Author) {
			others[strings.ToLower(commit.Author)] = true
		}
	}
	stated.Others = len(others)
	if head == "" || head == pull.head {
		return
	}
	at := func(sha string) int {
		return slices.IndexFunc(commits, func(commit scm.PullCommit) bool { return commit.SHA == sha })
	}
	written, reported := at(head), at(pull.head)
	switch {
	case written >= 0 && reported > written:
		stated.Behind = reported - written
	case written < 0 && !capped:
		stated.Unlisted = true
	}
}

// noReceipt says why the report reads no receipt, and the comment states no
// receipt line.
func noReceipt(stderr io.Writer, why string) {
	fmt.Fprintf(stderr, "costroid: warning: no receipt is read: %s\n", why)
}

// priceReceipt prices a receipt's sessions, but those the run's own rows
// hold, into stated, each name as the base's prices.models states it.
func priceReceipt(stated *comment.Receipt, read receipts.Receipt, names catalog.Names, held func(string) bool) error {
	prices, err := catalog.Load()
	if err != nil {
		return err
	}
	ci, _ := cicontext.Read(os.Getenv)
	rows, err := receipts.Rows(pricedAs(read, names), prices, ci.Tags(), held)
	if err != nil {
		return err
	}
	_, _, all := receipts.Days(read, nil)
	first, last, sessions := receipts.Days(read, held)
	if sessions == 0 {
		return errors.New("every session the receipt states is one the run's own rows hold")
	}
	stated.Sessions, stated.FirstDay, stated.LastDay, stated.Held = sessions, first, last, all-sessions
	for _, figure := range receipts.Figures(rows) {
		stated.Figures = append(stated.Figures, comment.ReceiptFigure{Currency: figure.Currency, Cost: figure.Cost, Rows: figure.Rows})
	}
	return nil
}

// pricedAs gives a copy of the receipt whose sessions on a name the base's
// prices.models states name the Anthropic model it prices them as, the sheet
// a receipt's entries are priced at. Only the figure of a receipt's rows is
// read, so no name a reader sees changes.
func pricedAs(read receipts.Receipt, names catalog.Names) receipts.Receipt {
	read.Sessions = slices.Clone(read.Sessions)
	for index, session := range read.Sessions {
		if target, stated := names.PriceAs(session.Model); stated && target.Provider == catalog.ProviderAnthropic {
			read.Sessions[index].Model = target.Model
		}
	}
	return read
}

// runSessions reports a session id that a row of the rows file names, so a
// session the run also holds is counted once. A file that cannot be read
// names none.
func runSessions(rows rowsFile) func(string) bool {
	named := map[string]bool{}
	file, err := rows.open()
	if err != nil {
		return func(string) bool { return false }
	}
	defer file.Close()
	_ = focus.EachLine(file, func(line []byte) error {
		var row struct {
			Tags focus.Tags `json:"Tags"`
		}
		if json.Unmarshal(line, &row) == nil {
			if session, err := row.Tags.Text(focus.TagSessionID); err == nil && session != "" {
				named[session] = true
			}
		}
		return nil
	})
	return func(session string) bool { return named[session] }
}
