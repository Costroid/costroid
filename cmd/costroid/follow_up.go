package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Costroid/costroid/internal/accuracy"
	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/cicontext"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/vcs"
)

const (
	// maxFollowUpRows caps the rows file a follow-up reads. A fork's workflow
	// wrote it, so its size is the fork's choice.
	maxFollowUpRows = 8 << 20
	followUpTrigger = "workflow_run"
)

var errNotGitHubActions = cli.Stopped("follow-up refused: GitHub Actions was not detected", "follow-up runs in a GitHub Actions job on the workflow_run event, as recipes/github-follow-up.yml does.")

// finishedRun is the part of a workflow_run event the follow-up reads. GitHub
// writes the event, so the head commit and the head repository are GitHub's,
// never the pull request's.
type finishedRun struct {
	ID             int64  `json:"id"`
	Event          string `json:"event"`
	HeadSHA        string `json:"head_sha"`
	HeadBranch     string `json:"head_branch"`
	Path           string `json:"path"`
	HeadRepository *struct {
		FullName string `json:"full_name"`
		Owner    struct {
			Login string `json:"login"`
		} `json:"owner"`
	} `json:"head_repository"`
}

// followUpFlags are what follow-up is given.
type followUpFlags struct {
	rows rowsFile
	// ingested says this job wrote the rows with costroid ingest-run from the
	// finished run's artifact, for a workflow with no report job of its own.
	ingested bool
}

func parseFollowUp(args []string, stdout, stderr io.Writer) (followUpFlags, error) {
	set := flag.NewFlagSet("follow-up", flag.ContinueOnError)
	rows := set.String("rows", "", "the rows file the finished run kept, read as data")
	ingested := set.Bool("ingested", false, "the rows are ones costroid ingest-run wrote in this job, for a workflow with no report job")
	// follow-up ignores an argument, and so every word after one.
	if err := parseLeadingFlags(set, args, followUpHelp, stdout, stderr); err != nil {
		return followUpFlags{}, err
	}
	if *rows == "" {
		return followUpFlags{}, errors.New("follow-up needs --rows")
	}
	return followUpFlags{rows: rowsFile{path: *rows}, ingested: *ingested}, nil
}

// followUpCommand posts the costroid check for a fork's pull request from a
// workflow_run job, which runs in the base repository with its token. It reads
// no code and runs nothing from the finished run: the rows are data, and the
// settings come from the default branch. With --ingested it also posts for a
// branch of this repository, because a workflow such as gh-aw's has no report
// job of its own, and it reads the run's object beside the rows, which this
// job's ingest-run wrote. Like report, it exits 0 once it finds GitHub Actions,
// so a failed post never fails the job.
func followUpCommand(ctx context.Context, args []string, std stdio) int {
	stdout, stderr := std.stdout, std.stderr
	flags, err := parseFollowUp(args, stdout, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return cli.Fail(stderr, cli.Mistaken("follow-up", err))
	}
	if cicontext.Detect(os.Getenv) != cicontext.GitHubActions {
		return cli.Fail(stderr, errNotGitHubActions)
	}
	if err := flags.rows.hold(io.LimitReader(std.stdin, maxFollowUpRows+1)); err != nil {
		return cli.Fail(stderr, err)
	}
	repository := os.Getenv("GITHUB_REPOSITORY")
	run, head, err := finishedPullRun(os.Getenv("GITHUB_EVENT_NAME"), os.Getenv("GITHUB_EVENT_PATH"), repository, flags.ingested)
	if err != nil {
		fmt.Fprintf(stderr, "costroid: not posted: %s\n", cli.Plain(err))
		return 0
	}
	fork := !strings.EqualFold(run.HeadRepository.FullName, repository)
	input := followUpInput(flags, fork, stderr)
	input.HeadSHA, input.RunURL = head, finishedRunURL(run.ID)
	pull := pullContext{head: head, base: os.Getenv("GITHUB_SHA")}
	host, err := hostFromEnvironment(ctx, pull)
	if err != nil {
		fmt.Fprintf(stderr, "costroid: not posted: %s\n", cli.Plain(err))
		publish(input, false, stdout, stderr)
		return 0
	}
	confirm := confirmForkPull
	if !fork {
		confirm = confirmBranchPull
	}
	if _, err := confirm(ctx, host, run, repository); err != nil {
		fmt.Fprintf(stderr, "costroid: not posted: %s\n", cli.Plain(err))
		return 0
	}
	input = postFollowUp(ctx, host, pull, run.Path, input, flags.rows, fork, stderr)
	publish(input, false, stdout, stderr)
	return 0
}

// followUpInput is what the rows say, beside the accuracy record this build
// carries. A fork's missing rows file is a fork's run that left none. Rows
// ingest-run wrote in this job come with the run's object, as report reads
// it: the reason, the agent's error and the agent's own figure.
func followUpInput(flags followUpFlags, fork bool, stderr io.Writer) comment.Input {
	rows, err := readFollowUpRows(flags.rows)
	// The recipes run no agent on a fork's pull request, so no rows file is
	// what its run leaves, and the check's title says so.
	if err != nil && (!fork || rows.reason != comment.NoRowsFile) {
		fmt.Fprintf(stderr, "costroid: warning: %v\n", err)
	}
	// Of the note a fork's run left, only what its manifests ask for is read:
	// a job needs no secret to render them, so a fork's run can.
	var clusters *focusfile.EstimateNote
	if fork {
		clusters = readEstimateNote(flags.rows, stderr).OfClusters()
	}
	switch {
	case clusters != nil && rows.state == comment.NoRows:
		rows.reason = comment.NoAgent
	case fork && rows.reason == comment.NoRowsFile:
		rows.reason = comment.ForkNoRows
	}
	input := comment.Input{
		Ledger:     rows.ledger,
		State:      rows.state,
		Reason:     rows.reason,
		ReasonLine: rows.line,
		OriginRow:  rows.origin,
		Accuracy:   &accuracy.Built,

		EstimateNote: clusters,
	}
	if flags.ingested {
		stated := readRunReason(flags.rows, stderr)
		input.RunReason = runReasonFor(rows.state, stated.RunReason, stderr)
		input.ReaderLine = stated.ReaderError
		input.AgentError = agentErrorFor(stated.AgentError, stderr)
		input.AgentStated = agentStatedFor(stated.AgentStated, stderr)
	}
	return input
}

// confirmBranchPull binds the head commit to the one open pull request from
// the branch of this repository the finished run names, whose head is that
// commit, and returns its number.
func confirmBranchPull(ctx context.Context, host scm.Reporter, run finishedRun, repository string) (int, error) {
	heads, ok := host.(scm.ForkHeads)
	if !ok {
		return 0, errors.New("this host cannot find a branch's pull request")
	}
	if run.HeadBranch == "" || run.HeadRepository.Owner.Login == "" {
		return 0, errors.New("the finished run names no head branch and owner to find its pull request by")
	}
	ctx, cancel := context.WithTimeout(ctx, settingsTimeout)
	defer cancel()
	pulls, err := heads.OpenPullsFrom(ctx, run.HeadRepository.Owner.Login, run.HeadBranch)
	if err != nil {
		return 0, fmt.Errorf("the branch's open pull requests could not be read: %w", err)
	}
	var matched []int
	for _, pull := range pulls {
		if pull.HeadSHA == run.HeadSHA && strings.EqualFold(pull.HeadRepository, repository) {
			matched = append(matched, pull.Number)
		}
	}
	if len(matched) != 1 {
		return 0, fmt.Errorf("%d open pull requests from %s have the head commit as their head, and the check needs exactly 1", len(matched), run.HeadBranch)
	}
	return matched[0], nil
}

// confirmForkPull binds the head commit to the one open pull request from the
// fork's branch the finished run names. A fork can push any commit it can read
// to a branch of its own, such as the head of a branch here, and a check on
// that commit would land on someone else's change. So a commit that heads a
// branch of this repository gets nothing, and so does an answer that cannot
// be read. The lookup is by branch, because GitHub's list of a commit's pull
// requests leaves out a fork's. It returns the pull request's number.
func confirmForkPull(ctx context.Context, host scm.Reporter, run finishedRun, repository string) (int, error) {
	heads, ok := host.(scm.ForkHeads)
	if !ok {
		return 0, errors.New("this host cannot find a fork's pull request")
	}
	fork := run.HeadRepository.FullName
	if run.HeadBranch == "" || run.HeadRepository.Owner.Login == "" {
		return 0, errors.New("the finished run names no head branch and owner to find its pull request by")
	}
	ctx, cancel := context.WithTimeout(ctx, settingsTimeout)
	defer cancel()
	pulls, err := heads.OpenPullsFrom(ctx, run.HeadRepository.Owner.Login, run.HeadBranch)
	if err != nil {
		return 0, fmt.Errorf("the fork's open pull requests could not be read: %w", err)
	}
	var matched []int
	for _, pull := range pulls {
		if pull.HeadSHA == run.HeadSHA && strings.EqualFold(pull.HeadRepository, fork) && !strings.EqualFold(pull.HeadRepository, repository) {
			matched = append(matched, pull.Number)
		}
	}
	if len(matched) != 1 {
		return 0, fmt.Errorf("%d open pull requests from %s have the head commit as their head, and the check needs exactly 1", len(matched), fork)
	}
	if err := notABranchHead(ctx, heads, run.HeadSHA); err != nil {
		return 0, err
	}
	return matched[0], nil
}

// finishedPullRun reads the finished run and returns the head commit of its
// pull request. A branch of this repository gets its check from the report
// job of its own workflow, so the follow-up posts nothing for it, unless the
// rows were ingested here for a workflow that has no report job.
func finishedPullRun(eventName, eventPath, repository string, branches bool) (finishedRun, string, error) {
	if eventName != followUpTrigger {
		return finishedRun{}, "", errors.New("follow-up runs on the workflow_run event alone")
	}
	run, err := readFinishedRun(eventPath)
	if err != nil {
		return run, "", err
	}
	switch {
	case run.Event != "pull_request":
		return run, "", errors.New("the finished run was not started by a pull request")
	case run.HeadRepository == nil || run.HeadRepository.FullName == "":
		return run, "", errors.New("the finished run names no head repository")
	case !branches && strings.EqualFold(run.HeadRepository.FullName, repository):
		return run, "", errors.New("the pull request is from a branch of this repository, and its own report job posts the check")
	case !vcs.IsCommit(run.HeadSHA):
		return run, "", errors.New("no head commit: the event file names none")
	}
	return run, run.HeadSHA, nil
}

func readFinishedRun(path string) (finishedRun, error) {
	if path == "" {
		return finishedRun{}, cicontext.ErrNoEventFile
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return finishedRun{}, fmt.Errorf("read the event file: %w", err)
	}
	var event struct {
		WorkflowRun *finishedRun `json:"workflow_run"`
	}
	if err := json.Unmarshal(data, &event); err != nil {
		return finishedRun{}, fmt.Errorf("parse the event file: %w", err)
	}
	if event.WorkflowRun == nil {
		return finishedRun{}, errors.New("the event file holds no workflow_run")
	}
	return *event.WorkflowRun, nil
}

// readFollowUpRows refuses a file past the cap before it reads a byte, then
// reads the rest as report does: every string from the rows passes the
// comment's allowlist and length cap. Standard input was held to one byte
// past the cap, so what it held past the cap is refused the same way.
func readFollowUpRows(rows rowsFile) (rowsReading, error) {
	size := int64(len(rows.held))
	if !rows.onStandardInput() {
		if info, err := os.Lstat(rows.path); err == nil && info.Mode().IsRegular() {
			size = info.Size()
		}
	}
	if size > maxFollowUpRows {
		return rowsReading{state: comment.Unreadable, reason: comment.UnreadRowsFile},
			fmt.Errorf("the rows file holds %d bytes, over the follow-up's cap of %d, so it was not read", size, maxFollowUpRows)
	}
	return readReportRows(rows)
}

// finishedRunURL links the run the agent's workflow made, not the follow-up's.
func finishedRunURL(id int64) string {
	server, repository := os.Getenv("GITHUB_SERVER_URL"), os.Getenv("GITHUB_REPOSITORY")
	if server == "" || repository == "" || id <= 0 {
		return ""
	}
	return strings.TrimRight(server, "/") + "/" + repository + "/actions/runs/" + strconv.FormatInt(id, 10)
}

// postFollowUp posts the check alone, and names the check run in its own
// result object as report does. The pull request's number is not in a fork's
// workflow_run event, and the check is what a required check reads. A fork's
// verdict is held at neutral, and the check's title and the reason under it
// say so; a branch's stands as report's does.
func postFollowUp(ctx context.Context, host scm.Reporter, pull pullContext, workflow string, input comment.Input, rows rowsFile, fork bool, stderr io.Writer) comment.Input {
	ctx, cancel := context.WithTimeout(ctx, reportTimeout)
	defer cancel()
	input.Amounts = resolveAmounts(ctx, host, pull.base, stderr)
	// The settings come from the default branch's commit, the one the
	// follow-up runs from, and the warn-only period starts from the agent's
	// workflow file on that branch. The rows are held to the model names it
	// states.
	commits := policy.Commits{Base: pull.base, Head: pull.head, PullRequest: true}
	base := readBaseConfig(ctx, host, commits)
	prices := sync.OnceValues(catalog.Load)
	rows, input = holdToStatement(statedNames(base, prices, stderr), prices, rows, input, readReportRows, stderr)
	input.Verdict = decideVerdict(ctx, host, verdictRequest{
		commits: commits,
		config:  base,
		start: func(ctx context.Context) policy.Start {
			return finishedWorkflowStart(ctx, host, workflow, pull.base, stderr)
		},
		rows:    rows,
		state:   input.State,
		at:      time.Now(),
		offHead: true,
	}, stderr)
	if fork {
		input = input.OnForkRows()
	}
	input, _ = postInputCheck(ctx, host, input, stderr)
	return input
}

// finishedWorkflowStart reads the history of the workflow file the finished
// run came from. The event's path can carry @ref, which the history does not
// need.
func finishedWorkflowStart(ctx context.Context, host scm.Reporter, workflow, base string, stderr io.Writer) policy.Start {
	history, ok := host.(policy.History)
	if !ok {
		return policy.Start{}
	}
	repository := os.Getenv("GITHUB_REPOSITORY")
	file, _, _ := strings.Cut(workflow, "@")
	path, err := policy.WorkflowPath(repository+"/"+file+"@"+base, repository)
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: %v\n", err)
		return policy.Start{}
	}
	start, err := policy.ReadStart(ctx, history, path, base)
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: %v\n", err)
	}
	return start
}
