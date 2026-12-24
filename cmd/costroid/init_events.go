package main

import (
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	// noPullRequestEvent is what --existing says of a workflow that no event of
	// a pull request starts: the patch applies, and its report job never runs.
	noPullRequestEvent = "This workflow does not start on pull_request, nor on a comment or a review on a pull request, and the report job posts on no other event. So as it stands the patch's report job never runs, and no check or comment is posted. https://docs.costroid.com/existing-workflow#which-events-report says more."

	// defaultBranchRuns is what it says of a workflow that words alone start.
	defaultBranchRuns = "A comment starts the workflow as the default branch has it. So merge the patch first, and the next run that a comment on a pull request starts shows its figure."

	// issueRuns is what it says of a workflow that an issue starts, whose agent
	// names no branch the patch could hand on.
	issueRuns = "A run that an issue starts has no pull request yet, so it is not reported."

	// issueBranchRuns is what it says where the patch hands the branch on.
	issueBranchRuns = "A run that an issue starts, or a comment on one, has no pull request yet. The report job puts its check on the branch Claude makes, so the pull request you open from that branch has it already. An issue starts the workflow as the default branch has it, so merge the patch first."
)

// workflowEvents lists the events that start the workflow. known is false for
// one whose on block cannot be read, and for one another workflow calls, which
// runs on its caller's event.
func workflowEvents(source []byte) (events []string, known bool) {
	var document yaml.Node
	if err := yaml.Unmarshal(source, &document); err != nil || len(document.Content) != 1 {
		return nil, false
	}
	_, on := mappingPair(document.Content[0], "on")
	if on == nil {
		return nil, false
	}
	switch on.Kind {
	case yaml.ScalarNode:
		events = []string{on.Value}
	case yaml.SequenceNode:
		for _, event := range on.Content {
			events = append(events, event.Value)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(on.Content); i += 2 {
			events = append(events, on.Content[i].Value)
		}
	default:
		return nil, false
	}
	return events, !slices.Contains(events, "workflow_call")
}

// startsOnPush reports whether a push to a pull request can start the
// workflow. One whose events init does not know is not judged.
func startsOnPush(source []byte) bool {
	events, known := workflowEvents(source)
	return !known || slices.Contains(events, reportEvent)
}

// startsOnIssue reports whether an issue, or a comment on one, can start the
// workflow.
func startsOnIssue(source []byte) bool {
	events, _ := workflowEvents(source)
	return slices.Contains(events, issueEvent) || slices.Contains(events, underEvent)
}

// reportCondition is when the report job of a patch runs. Where a person's
// words can start the workflow, it also runs on a comment or a review on a
// pull request, and then only if the agent's job ran: most comments start no
// agent, and none of those should start a runner. onBranch says that the
// agent's job hands on the branch it made for an issue, and the job runs for
// such a run too.
func reportCondition(source []byte, agentJob string, onBranch bool) string {
	events, _ := workflowEvents(source)
	branch := "needs." + agentJob + ".outputs." + agentBranchInput
	switch {
	case slices.ContainsFunc(events, isWrittenEvent):
		if onBranch {
			branch += " || "
		} else {
			branch = ""
		}
		return "always() && (github.event_name == 'pull_request' || needs." + agentJob + ".result != 'skipped' && (github.event.issue.pull_request || " + branch + "startsWith(github.event_name, 'pull_request_review')))"
	case onBranch:
		return "always() && (github.event_name == 'pull_request' || " + branch + ")"
	}
	return pullRequestOnly
}

// agentBranchInput is the report job's input for the branch an agent made, and
// the output its job hands that branch on by.
const agentBranchInput = "agent-branch"

// handsOnBranch adds to a claude-code-action job the output that names the
// branch the action made for an issue. ok is false for a job whose outputs
// init cannot add to: one that has such an output, or writes them in a layout
// init does not write into.
func handsOnBranch(lines []string, step agentStep, unit int, stepID string) (added edit, ok bool) {
	name := agentBranchInput + ": ${{ steps." + stepID + ".outputs.branch_name }}"
	key, outputs := mappingPair(step.job, "outputs")
	if key == nil {
		steps, _ := mappingPair(step.job, "steps")
		at := strings.Repeat(" ", steps.Column-1)
		return edit{at: commentsAbove(lines, steps.Line-1, steps.Column-1), lines: []string{at + "outputs:", at + strings.Repeat(" ", unit) + name}}, true
	}
	if outputs.Kind != yaml.MappingNode || outputs.Style&yaml.FlowStyle != 0 || field(outputs, agentBranchInput) != nil {
		return edit{}, false
	}
	return edit{at: key.Line, lines: []string{strings.Repeat(" ", outputs.Column-1) + name}}, true
}

// eventNotes is what --existing says of the events that start the workflow.
// appSignIn says the agent's step signs in as the Claude GitHub App, which
// skips a pull request that changes the workflow, and onBranch that the patch
// reports an issue's run on its agent's branch.
func eventNotes(source []byte, appSignIn, onBranch bool) []string {
	events, _ := workflowEvents(source)
	pushed, written := startsOnPush(source), slices.ContainsFunc(events, isWrittenEvent)
	var notes []string
	switch {
	case !pushed && !written && onBranch:
		return []string{issueBranchRuns}
	case !pushed && !written:
		return []string{noPullRequestEvent}
	case !pushed:
		notes = append(notes, defaultBranchRuns)
	case appSignIn:
		notes = append(notes, appSkipsChange)
	}
	switch {
	case onBranch:
		notes = append(notes, issueBranchRuns)
	case slices.Contains(events, issueEvent):
		notes = append(notes, issueRuns)
	}
	return notes
}
