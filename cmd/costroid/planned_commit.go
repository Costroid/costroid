package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/cicontext"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/vcs"
)

// plannedCommit is the commit that an estimate in the file is of, on an event of
// a person. A comment's job starts on the default branch, and the agent then
// checks out the pull request, so neither the event nor GITHUB_SHA says what a
// plan was made of. The checked out commit does, where the file was written
// after it was: an older file is of what was there before. The commit is empty
// on any other event, whose own commit the rows state.
func plannedCommit(getenv func(string) string, file string) (string, error) {
	event := getenv("GITHUB_EVENT_NAME")
	if cicontext.Detect(getenv) != cicontext.GitHubActions || !isPersonEvent(event) {
		return "", nil
	}
	written, err := planWritten(file)
	if err != nil {
		return "", err
	}
	const unknown = "which commit %s is of is not known: "
	checkedOut, err := gitOutput(".", "rev-parse", "HEAD", "--absolute-git-dir")
	commit, directory, _ := strings.Cut(strings.TrimSpace(checkedOut), "\n")
	if err != nil || !vcs.IsCommit(commit) {
		return "", fmt.Errorf(unknown+"the working directory is no Git repository with a commit checked out", file)
	}
	for _, moved := range []string{"HEAD", filepath.Join("logs", "HEAD")} {
		if at, err := os.Stat(filepath.Join(directory, moved)); err == nil && at.ModTime().After(written) {
			return "", fmt.Errorf("%s was written before commit %s was checked out or made, so it is of another commit: make the plan after the agent's step", file, commit)
		}
	}
	ci, _ := cicontext.Read(getenv)
	if head := checkedOutHead(ci.PullRequest); head != "" {
		return head, nil
	}
	if commit != getenv("GITHUB_SHA") {
		return commit, nil
	}
	if event == underEvent || event == issueEvent {
		return "", fmt.Errorf("%s is of commit %s, the default branch's, because the job has not checked out the pull request: make the plan after the agent's step", file, commit)
	}
	// On a review, GITHUB_SHA is the merge of the head the event names.
	if ci.Head == "" {
		return "", fmt.Errorf(unknown+"the event names no head commit", file)
	}
	return ci.Head, nil
}

// planWritten is when the plan was written, and of a directory of plans when the
// oldest of them was.
func planWritten(file string) (time.Time, error) {
	info, err := os.Stat(file)
	if err != nil {
		return time.Time{}, err
	}
	written := info.ModTime()
	if !info.IsDir() {
		return written, nil
	}
	found, err := readPlanDirectory(file)
	if err != nil {
		return time.Time{}, err
	}
	// A plan written over an earlier one leaves the directory's own time.
	var plans []time.Time
	for _, project := range found.projects {
		if project.file == "" {
			continue
		}
		plan, err := os.Stat(project.file)
		if err != nil {
			return time.Time{}, err
		}
		plans = append(plans, plan.ModTime())
	}
	if len(plans) == 0 {
		return written, nil
	}
	return slices.MinFunc(plans, time.Time.Compare), nil
}

// checkedOutHead is the pull request's head where the job checked out the merge
// that GitHub makes of it, refs/pull/<number>/merge: the second parent. It is
// empty for any other commit.
func checkedOutHead(pull string) string {
	if pull == "" {
		return ""
	}
	ref, err := gitOutput(".", "for-each-ref", "--points-at", "HEAD", "--format=%(refname)", "refs/remotes/pull/"+pull+"/merge")
	if err != nil || strings.TrimSpace(ref) == "" {
		return ""
	}
	// A shallow clone holds the commit's own text and neither parent.
	text, err := gitOutput(".", "cat-file", "commit", "HEAD")
	if err != nil {
		return ""
	}
	var parents []string
	for line := range strings.Lines(text) {
		if line == "\n" {
			break
		}
		if parent, ok := strings.CutPrefix(line, "parent "); ok {
			parents = append(parents, strings.TrimSpace(parent))
		}
	}
	if len(parents) != 2 || !vcs.IsCommit(parents[1]) {
		return ""
	}
	return parents[1]
}

// ci is the run's context for the rows of an estimate, which are of the commit
// the plan was made of.
func (f estimateFlags) ci(stderr io.Writer) cicontext.Context {
	context := readCI(stderr)
	if f.commit != "" {
		context.Head = f.commit
	}
	return context
}

// holdToCommit is the flags with the commit the estimate in the file is of. It
// answers false, and leaves the note that says why, for a file that nothing
// shows to be of the commit under review. That is no fault of the job, so it
// goes on.
func holdToCommit(flags ingestRunFlags, file string, stderr io.Writer) (ingestRunFlags, bool, error) {
	if _, err := os.Stat(file); err != nil {
		// The reader of the file says what is wrong with it.
		return flags, true, nil
	}
	commit, err := plannedCommit(os.Getenv, file)
	if err == nil {
		flags.estimate.commit = commit
		return flags, true, nil
	}
	fmt.Fprintf(stderr, "costroid: the infrastructure estimate is not taken: %v. No rows were added to %s\n", err, flags.out)
	return flags, false, noteNotEstimated(flags, focusfile.NotAvailableFor(flags.estimate.source, focusfile.ReasonOtherCommit), stderr)
}

// heldToHead takes from a report the estimates that are not of the commit it is
// on. A person's comment or review starts a run whose agent can push after the
// plan is made, and the report goes to the newest commit.
func heldToHead(flags reportFlags, input comment.Input, head string, stderr io.Writer) (reportFlags, comment.Input) {
	if len(input.Ledger.Infrastructure.Figures) == 0 {
		return flags, input
	}
	held, others, err := estimatesOf(head, flags.rows)
	if err != nil || others == 0 {
		return flags, input
	}
	fmt.Fprintf(stderr, "costroid: warning: the infrastructure estimate is not read: its rows are not of commit %s, the newest. The agent pushed after the plan was made, or the job that prices the plan does not say of which commit it is\n", head)
	flags.rows = held
	reread := rowsInput(flags, stderr)
	reread.RunURL, reread.CIRun, reread.ReceiptsAsked = input.RunURL, input.CIRun, input.ReceiptsAsked
	return flags, reread
}

// estimatesOf gives the rows without those of an estimate of another commit,
// and how many it left out.
func estimatesOf(commit string, rows rowsFile) (rowsFile, int, error) {
	data, err := rows.read()
	if err != nil {
		return rows, 0, err
	}
	kept := []byte{}
	others := 0
	err = focus.EachLine(bytes.NewReader(data), func(line []byte) error {
		var row struct {
			Tags focus.Tags `json:"Tags"`
		}
		if json.Unmarshal(line, &row) == nil && policy.Classify(row.Tags) == policy.EstimateRow {
			if of, _ := row.Tags.Text(focus.TagCommitSHA); of != commit {
				others++
				return nil
			}
		}
		kept = append(append(kept, line...), '\n')
		return nil
	})
	rows.priced, rows.otherCommit = kept, true
	return rows, others, err
}
