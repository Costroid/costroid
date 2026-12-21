package main

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm"
	"go.yaml.in/yaml/v3"
)

// appRefusedTimeout bounds the two reads that explain an absent rows file, so
// a slow host never holds the report up for a sentence.
const appRefusedTimeout = 10 * time.Second

// appRefused is the path of the workflow this job runs from when the Claude
// GitHub App refused the agent's step for it, and is empty otherwise.
//
// The step's job ends in success and leaves nothing that says so: the action
// sets skipped_due_to_workflow_validation_mismatch inside itself and declares
// no such output. The report reads the App's own condition in its place. The
// App refuses a run whose workflow file is not the default branch's, and
// claude-code-action asks the App for a token when its step has no
// github_token, before it decides whether the event asks for a run. A file the
// report cannot read, or a step that did not have to run, names nothing.
func appRefused(ctx context.Context, files policy.FileReader, getenv func(string) string) string {
	var event struct {
		Repository struct {
			DefaultBranch string `json:"default_branch"`
		} `json:"repository"`
	}
	path, err := policy.WorkflowPath(getenv("GITHUB_WORKFLOW_REF"), getenv("GITHUB_REPOSITORY"))
	commit := getenv("GITHUB_WORKFLOW_SHA")
	if err != nil || commit == "" || readJSON(getenv("GITHUB_EVENT_PATH"), &event) != nil || event.Repository.DefaultBranch == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, appRefusedTimeout)
	defer cancel()
	ran, err := files.ReadFile(ctx, path, commit)
	if err != nil || !signsInAsApp(ran) {
		return ""
	}
	held, err := files.ReadFile(ctx, path, event.Repository.DefaultBranch)
	if err != nil && !errors.Is(err, scm.ErrNotFound) || err == nil && bytes.Equal(ran, held) {
		return ""
	}
	return path
}

// signsInAsApp says whether a workflow runs claude-code-action, and every step
// that does asks the Claude GitHub App for its token and has no condition
// that could have skipped it.
func signsInAsApp(source []byte) bool {
	var document yaml.Node
	if yaml.Unmarshal(source, &document) != nil || len(document.Content) == 0 {
		return false
	}
	_, jobs := mappingPair(document.Content[0], "jobs")
	steps := agentSteps(jobs, "claude-code-action")
	for _, step := range steps {
		if field(step.step, "if") != nil || field(field(step.step, "with"), "github_token") != nil {
			return false
		}
	}
	return len(steps) > 0
}
