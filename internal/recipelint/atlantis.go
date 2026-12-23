package recipelint

import (
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The rules only the server's configuration of Atlantis can break.
const (
	// RulePlanOutput: Atlantis shows what a step prints in its comment unless
	// the step hides it, and a step that reads a plan can print what it holds.
	RulePlanOutput = "plan-output"
	// RuleReportHook: the report is of all projects of a command, so it stands
	// in a hook after them, for the plans Atlantis starts itself too.
	RuleReportHook = "report-hook"
)

var (
	// costroidCommand matches a step that runs costroid or writes a plan's
	// JSON for it.
	costroidCommand = regexp.MustCompile(`(?m)\bcostroid\s+(?:infra|report)\b|\bshow\s+-json\b`)
	// atlantisPlans are the commands that plan: a person's comment, and the one
	// Atlantis starts itself on a push.
	atlantisPlans = []string{"plan", "autoplan"}
)

// isAtlantis reports a server's configuration of Atlantis.
func isAtlantis(root *yaml.Node) bool {
	repos, workflows := resolve(field(root, "repos")), resolve(field(root, "workflows"))
	return repos != nil && repos.Kind == yaml.SequenceNode && workflows != nil && workflows.Kind == yaml.MappingNode
}

func (l *linter) atlantis(root *yaml.Node) {
	for _, workflow := range entries(field(root, "workflows")) {
		for _, stage := range entries(workflow.value) {
			for _, step := range sequence(field(stage.value, "steps")) {
				l.atlantisStep(resolve(step))
			}
		}
	}
	for _, repository := range sequence(field(root, "repos")) {
		for _, hook := range sequence(field(repository, "pre_workflow_hooks")) {
			if run := field(hook, "run"); run != nil && reportCommand.MatchString(run.Value) {
				l.add(run, RuleReportHook, "the report runs before any project is planned: put it in post_workflow_hooks")
			}
		}
		for _, hook := range sequence(field(repository, "post_workflow_hooks")) {
			if run := field(hook, "run"); run != nil && reportCommand.MatchString(run.Value) {
				l.atlantisHook(run, scalarField(hook, "commands"))
			}
		}
	}
}

func (l *linter) atlantisStep(step *yaml.Node) {
	run := field(step, "run")
	if run == nil {
		return
	}
	command, output := run, ""
	if inner := field(run, "command"); inner != nil {
		command, output = inner, scalarField(run, "output")
	}
	if reportCommand.MatchString(command.Value) {
		l.add(command, RuleReportHook, "the report runs once for each project, with the figures of those that came first: put it in post_workflow_hooks")
	}
	if costroidCommand.MatchString(command.Value) && output != "hide" {
		l.add(command, RulePlanOutput, "Atlantis writes what this step prints into its comment: set output: hide")
	}
}

func (l *linter) atlantisHook(run *yaml.Node, commands string) {
	if !strings.Contains(run.Value, "--plan-status") {
		l.add(run, RuleReportHook, "the report does not know of a project that failed before its first step, as a locked one does: give it Atlantis' own status with --plan-status atlantis/plan")
	}
	named := strings.FieldsFunc(commands, func(r rune) bool { return strings.ContainsRune(",; \t\n", r) })
	if len(named) == 0 {
		return
	}
	for _, plan := range atlantisPlans {
		if !slices.Contains(named, plan) {
			l.add(run, RuleReportHook, "the hook's commands leave out %s: Atlantis calls a plan autoplan when it starts it itself, and plan when a person asks for it", plan)
		}
	}
}
