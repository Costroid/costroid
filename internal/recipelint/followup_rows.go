package recipelint

import (
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// RuleFollowUpForkRows is a follow-up that sends the rows of a finished run
// with no test of whose run it was. A fork's pull request writes that run's
// files, and the follow-up sends them with the repository's own token.
const RuleFollowUpForkRows = "follow-up-fork-rows"

var (
	// finishedRun names the run that started a follow-up, whose files a step
	// fetches by it.
	finishedRun = regexp.MustCompile(`github\.event\.workflow_run\.(id|artifacts_url)\b`)

	// ingestCommand reads a finished run's files and writes their rows.
	ingestCommand = regexp.MustCompile(`\bcostroid\s+ingest-run\b`)

	// exportCommand sends rows, unless it is given a format to write.
	exportCommand = regexp.MustCompile(`\bcostroid\s+export\b`)
	exportFormat  = regexp.MustCompile(`\s--format\b`)

	// ownHead are the tests that hold a finished run to the repository's own:
	// its head is in the repository, or in no fork.
	ownHead = []*regexp.Regexp{
		regexp.MustCompile(`workflow_run\.head_repository\.(full_name|id|node_id|owner\.login)\s*==`),
		regexp.MustCompile(`==\s*github\.event\.workflow_run\.head_repository\.(full_name|id|node_id|owner\.login)\b`),
		regexp.MustCompile(`!\s*github\.event\.workflow_run\.head_repository\.fork\b`),
		regexp.MustCompile(`workflow_run\.head_repository\.fork\s*(==\s*false|!=\s*true)\b`),
		regexp.MustCompile(`workflow_run\.event\s*!=\s*'pull_request'`),
	}

	// finishedEvent is a test of the event that started the finished run.
	finishedEvent = regexp.MustCompile(`workflow_run\.event\s*==\s*'([a-z_]+)'`)
)

// testsOwnRun reports a job or a step whose if tests that the finished run is
// the repository's own, or that no pull request started it. It reads which
// tests an if names and not how they are joined.
func testsOwnRun(node *yaml.Node) bool {
	condition := scalarField(node, "if")
	if slices.ContainsFunc(ownHead, func(test *regexp.Regexp) bool { return test.MatchString(condition) }) {
		return true
	}
	events := finishedEvent.FindAllStringSubmatch(condition, -1)
	return len(events) > 0 && !slices.ContainsFunc(events, func(event []string) bool { return strings.HasPrefix(event[1], "pull_request") })
}

// forkRows calls found with each job of a follow-up that sends the rows of a
// finished run where no if tests whose run that was. The test can stand on the
// job that sends or on its step, or where the rows come from: on the job that
// reads the finished run, or on the steps that fetch its files or keep its rows.
func forkRows(root *yaml.Node, found func(job entry)) {
	if !isFollowUp(field(root, "on")) {
		return
	}
	jobs := entries(field(root, "jobs"))
	kept := slices.ContainsFunc(jobs, func(job entry) bool {
		return readsAnyRun(job.value) && slices.ContainsFunc(sequence(field(job.value, "steps")), func(step *yaml.Node) bool {
			return uploadsRows(step) && !testsOwnRun(step)
		})
	})
	for _, job := range jobs {
		if testsOwnRun(job.value) || !kept && !readsAnyRun(job.value) {
			continue
		}
		if slices.ContainsFunc(sequence(field(job.value, "steps")), func(step *yaml.Node) bool { return sendsRows(step) && !testsOwnRun(step) }) {
			found(job)
		}
	}
}

// readsAnyRun reports a job that fetches the finished run's files and reads or
// passes on rows, with no test of whose run it was.
func readsAnyRun(job *yaml.Node) bool {
	if testsOwnRun(job) {
		return false
	}
	fetches, rows := false, false
	for _, step := range sequence(field(job, "steps")) {
		fetches = fetches || finishedRun.MatchString(text(step)) && !testsOwnRun(step)
		rows = rows || uploadsRows(step) || sendsRows(step) || ingestCommand.MatchString(scalarField(step, "run"))
	}
	return fetches && rows
}

// uploadsRows reports a step that uploads rows under the name the action's ingest
// stage fetches.
func uploadsRows(step *yaml.Node) bool {
	ref, _, _ := strings.Cut(strings.ToLower(scalarField(step, "uses")), "@")
	return ref == uploadArtifact && scalarField(field(step, "with"), "name") == keptRowsName
}

// sendsRows reports a step that sends rows to a ledger or to Costroid Platform.
func sendsRows(step *yaml.Node) bool {
	ref, _, _ := strings.Cut(scalarField(step, "uses"), "@")
	if strings.EqualFold(ref, costroidAction) && scalarField(field(step, "with"), "stage") == "ingest" {
		return true
	}
	run := scalarField(step, "run")
	return exportCommand.MatchString(run) && !exportFormat.MatchString(run)
}

// forkRowsMessage says what a stranger can do, and which recipe has the test.
func forkRowsMessage(job entry) string {
	return "job " + job.key.Value + " sends the rows of the run that finished, and no if tests whose run that was, so a stranger's fork can write rows into your ledger as this repository's own: copy recipes/github-gh-aw-follow-up.yml again, as https://docs.costroid.com/gh-aw says, or add " + ownRunTest + " to the job's if"
}
