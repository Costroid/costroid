package main

import (
	"slices"

	"go.yaml.in/yaml/v3"
)

const (
	// noPullRequestEvent is what --existing says of a workflow that no event of
	// a pull request starts: the patch applies, and its report job never runs.
	noPullRequestEvent = "This workflow does not start on pull_request, nor on a comment or a review on a pull request, and the report job posts on no other event. So as it stands the patch's report job never runs, and no check or comment is posted. https://docs.costroid.com/existing-workflow#which-events-report says more."

	// defaultBranchRuns is what it says of a workflow that words alone start.
	defaultBranchRuns = "A comment starts the workflow as the default branch has it. So merge the patch first, and the next run that a comment on a pull request starts shows its figure."

	// issueRuns is what it says of a workflow that an issue starts.
	issueRuns = "A run that an issue starts has no pull request yet, so it is not reported."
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

// reportCondition is when the report job of a patch runs. Where a person's
// words can start the workflow, it also runs on a comment or a review on a
// pull request, and then only if the agent's job ran: most comments start no
// agent, and none of those should start a runner.
func reportCondition(source []byte, agentJob string) string {
	events, _ := workflowEvents(source)
	if !slices.ContainsFunc(events, isWrittenEvent) {
		return pullRequestOnly
	}
	return "always() && (github.event_name == 'pull_request' || needs." + agentJob + ".result != 'skipped' && (github.event.issue.pull_request || startsWith(github.event_name, 'pull_request_review')))"
}

// eventNotes is what --existing says of the events that start the workflow.
// appSignIn says the agent's step signs in as the Claude GitHub App, which
// skips a pull request that changes the workflow.
func eventNotes(source []byte, appSignIn bool) []string {
	events, _ := workflowEvents(source)
	pushed, written := startsOnPush(source), slices.ContainsFunc(events, isWrittenEvent)
	var notes []string
	switch {
	case !pushed && !written:
		return []string{noPullRequestEvent}
	case !pushed:
		notes = append(notes, defaultBranchRuns)
	case appSignIn:
		notes = append(notes, appSkipsChange)
	}
	if slices.Contains(events, "issues") {
		notes = append(notes, issueRuns)
	}
	return notes
}
