package recipelint

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// reportWorkflow is Costroid's reusable report job. A job that calls it is the
// short form of a recipe's report job: one call in place of a job whose one
// step runs the action's report stage.
const reportWorkflow = "Costroid/costroid/.github/workflows/report.yml"

var (
	// reportWorkflowInputs are the inputs the report workflow declares.
	reportWorkflowInputs = []string{"agent-result", "agent-branch", "plan-result", "budget-usd", "post-review", "receipts"}
	// reportWorkflowPermissions are what the report workflow's job asks for.
	// GitHub fails a call at its start when the calling job grants less.
	reportWorkflowPermissions = map[string]string{"checks": "write", "contents": "read", "pull-requests": "write"}
)

// callsReportWorkflow reports a job that calls the report workflow.
func callsReportWorkflow(job *yaml.Node) bool {
	ref, _, _ := strings.Cut(scalarField(job, "uses"), "@")
	return strings.EqualFold(ref, reportWorkflow)
}

// reportCall holds a job that calls the report workflow to what the recipes'
// report job holds: it follows the agent's job, runs when that job failed,
// grants the three permissions the report asks for and no other, and passes
// no secret and no input the report workflow does not declare.
func (l *linter) reportCall(job entry, granted map[string]string) {
	name := job.key.Value
	if len(sequence(field(job.value, "needs"))) == 0 {
		l.add(job.key, RuleReportJob, "job %s calls the report workflow and needs no job: name the agent's job in needs, so the report reads that job's rows", name)
	}
	if !strings.Contains(scalarField(job.value, "if"), "always()") {
		l.add(job.key, RuleReportJob, "job %s's if must test always(), so the report posts when the agent's job failed", name)
	}
	if !maps.Equal(granted, reportWorkflowPermissions) {
		l.add(job.key, RuleReportJob, "job %s must grant checks: write, contents: read and pull-requests: write, and nothing else: the report workflow asks for those three, and GitHub fails a call that grants less", name)
	}
	if secrets := field(job.value, "secrets"); secrets != nil {
		l.add(secrets, RuleReportJob, "the report workflow reads no secret, so job %s must pass none", name)
	}
	for _, input := range entries(field(job.value, "with")) {
		if !slices.Contains(reportWorkflowInputs, input.key.Value) {
			l.add(input.key, RuleReportJob, "the report workflow takes no input %s: it takes %s and %s", input.key.Value, strings.Join(reportWorkflowInputs[:len(reportWorkflowInputs)-1], ", "), reportWorkflowInputs[len(reportWorkflowInputs)-1])
		}
	}
}

// pinnedTogether refuses a call of the report workflow pinned to another
// commit or release than Costroid's action in the same file. The report
// workflow installs the release at its own commit, so two pins would have
// the report read rows that another release kept.
func (l *linter) pinnedTogether(root *yaml.Node) {
	type pinned struct {
		node *yaml.Node
		at   string
	}
	var actions, calls []pinned
	Uses(field(root, "jobs"), func(key, value *yaml.Node) {
		ref, commit, found := strings.Cut(value.Value, "@")
		if !found {
			return
		}
		at := pinned{node: value, at: commit + " " + cmp.Or(value.LineComment, key.LineComment)}
		switch {
		case strings.EqualFold(ref, costroidAction):
			actions = append(actions, at)
		case strings.EqualFold(ref, reportWorkflow):
			calls = append(calls, at)
		}
	})
	for _, call := range calls {
		for _, action := range actions {
			if call.at != action.at {
				l.add(call.node, RuleReportJob, "%s is pinned to %s, and %s at line %d to %s: pin both to one release's commit, so the report runs the release that kept the rows", reportWorkflow, call.at, costroidAction, action.node.Line, action.at)
				break
			}
		}
	}
}
