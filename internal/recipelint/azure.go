package recipelint

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// RulePipelineToken is a rule only an Azure Pipelines file can break: the
// build's own token stands in the step that reports and in no other.
const RulePipelineToken = "pipeline-token"

const (
	azureForkVariable = "System.PullRequest.IsFork"
	azureCheckout     = "checkout"
)

var (
	// azureToken matches the build's token by either of its names, and the
	// checkout that leaves it in git's configuration.
	azureToken = regexp.MustCompile(`(?i)System\.AccessToken|SYSTEM_ACCESSTOKEN`)
	// azureTyped matches a macro that whoever opened the pull request writes:
	// the agent puts its value in a script before the shell reads it.
	azureTyped = regexp.MustCompile(`(?i)\$\((?:System\.PullRequest\.SourceBranch(?:Name)?|Build\.(?:SourceBranch(?:Name)?|SourceVersionMessage|SourceVersionAuthor|RequestedFor(?:Email)?))\)`)
	// azureExpression is a template expression, which Azure Pipelines writes
	// into a script before it runs.
	azureExpression = regexp.MustCompile(`\$\{\{[^}]*\}\}`)
	// planCommand prices a plan, which the job that holds the cloud's
	// credential does.
	planCommand = regexp.MustCompile(`\bcostroid\s+infra\s+estimate\b`)
	// azureCredential matches a service connection's input and a variable
	// group, the two that give a job a credential.
	azureCredential = regexp.MustCompile(`^(azureSubscription|connectedServiceNameARM|ConnectedServiceName|awsCredentials|group)$`)
)

// isAzure reports a file of Azure Pipelines that states its jobs itself, or a
// template of steps.
func isAzure(root *yaml.Node) bool {
	return field(root, "on") == nil && (len(sequence(field(root, "jobs"))) > 0 || len(sequence(field(root, "steps"))) > 0)
}

func (l *linter) azure(root *yaml.Node) {
	variables := azureVariables(field(root, "variables"))
	l.mirror(root)
	jobs := azureItems(field(root, "jobs"))
	if steps := field(root, "steps"); steps != nil {
		// The steps of a template run in a job of the pipeline that takes it.
		jobs = append(jobs, root)
	}
	for _, job := range jobs {
		name := field(job, "job")
		if job == root {
			name = field(root, "steps")
		}
		if name == nil {
			continue
		}
		steps := azureItems(field(job, "steps"))
		var body strings.Builder
		for _, step := range steps {
			l.azureScript(step)
			l.mirrorIn(field(step, "env"))
			body.WriteString(azureScriptOf(step).Value + "\n")
			// A template sets on its steps what a pipeline sets for every job.
			if script := azureScriptOf(step).Value; workflowSHA.MatchString(script) {
				l.cosignCommit(entry{key: name, value: job}, script, stepVariables(variables, step))
			}
		}
		if !workflowSHA.MatchString(body.String()) {
			l.cosignCommit(entry{key: name, value: job}, body.String(), variables)
		}
		l.azureTokens(steps)
		if reportCommand.MatchString(body.String()) {
			l.azureReport(name, job, steps, body.String())
		}
		if held, found := nightlyHold(body.String()); found {
			l.azureHeldAlone(root, name, job, steps, held)
			continue
		}
		if len(azureCredentials(job)) > 0 && !strings.Contains(scalarField(job, "condition"), azureForkVariable) {
			l.add(name, RuleReportJob, "the job signs in to a cloud, so its condition must test %s", azureForkVariable)
		}
	}
}

// azureItems lists a sequence's entries with the ones a template expression
// inserts in its place: - ${{ if … }}: holds a list of its own.
func azureItems(list *yaml.Node) []*yaml.Node {
	var items []*yaml.Node
	for _, item := range sequence(list) {
		item = resolve(item)
		inserted := entries(item)
		if len(inserted) > 0 && azureExpression.MatchString(inserted[0].key.Value) {
			for _, branch := range inserted {
				items = append(items, azureItems(branch.value)...)
			}
			continue
		}
		items = append(items, item)
	}
	return items
}

// azureVariables reads the variables' values, from the mapping or from the
// list of names and values.
func azureVariables(variables *yaml.Node) map[string]string {
	values := mergeVariables(variables)
	for _, item := range sequence(variables) {
		if name := scalarField(item, "name"); name != "" {
			values[name] = scalarField(item, "value")
		}
	}
	return values
}

// stepVariables are the variables a step's script reads: the file's, and over
// them the step's own.
func stepVariables(variables map[string]string, step *yaml.Node) map[string]string {
	read := maps.Clone(variables)
	maps.Copy(read, mergeVariables(field(step, "env")))
	return read
}

// azureScriptOf is the script of a step, empty when it runs a task that takes
// none.
func azureScriptOf(step *yaml.Node) *yaml.Node {
	for _, key := range []string{"bash", "script", "pwsh", "powershell"} {
		if script := field(step, key); script != nil {
			return script
		}
	}
	for _, key := range []string{"inlineScript", "script"} {
		if script := field(field(step, "inputs"), key); script != nil {
			return script
		}
	}
	return &yaml.Node{}
}

func (l *linter) azureScript(step *yaml.Node) {
	script := azureScriptOf(step)
	if match := azureExpression.FindString(script.Value); match != "" {
		l.add(script, RuleExpressionInScript, "%s is written into the script: pass it through env", match)
	}
	if match := azureTyped.FindString(script.Value); match != "" {
		l.add(script, RuleExpressionInScript, "%s is written into the script, and the pull request's author controls it: read the environment variable", match)
	}
}

// azureTokens holds the build's token to the step that reports, and to its
// env. A checkout leaves the token on disk unless it is told not to.
func (l *linter) azureTokens(steps []*yaml.Node) {
	for _, step := range steps {
		if checkout := field(step, azureCheckout); checkout != nil {
			if checkout.Value != "none" && scalarField(step, "persistCredentials") != "false" {
				l.add(checkout, RulePipelineToken, "the checkout must set persistCredentials to false, or later steps read the build's token from git's configuration")
			}
			continue
		}
		if azureToken.MatchString(text(step)) && !reportCommand.MatchString(azureScriptOf(step).Value) {
			l.add(step, RulePipelineToken, "the build's token reaches a step that does not run costroid report")
		}
	}
}

// azureCredentials lists what gives the job a cloud's credential, wherever the
// job states it.
func azureCredentials(job *yaml.Node) []*yaml.Node {
	var found []*yaml.Node
	seen := map[*yaml.Node]bool{}
	var walk func(*yaml.Node)
	walk = func(node *yaml.Node) {
		node = resolve(node)
		if node == nil || seen[node] {
			return
		}
		seen[node] = true
		if node.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(node.Content); i += 2 {
				if azureCredential.MatchString(node.Content[i].Value) {
					found = append(found, node.Content[i])
				}
			}
		}
		for _, child := range node.Content {
			walk(child)
		}
	}
	walk(job)
	return found
}

// azureReport holds the job that carries the token that comments. It gets the
// rows from the plan's job and nothing else: no code, no cloud's credential.
func (l *linter) azureReport(name, job *yaml.Node, steps []*yaml.Node, body string) {
	if planCommand.MatchString(body) || len(agentsNamed(body)) > 0 {
		l.add(name, RuleReportJob, "the report must run in a job of its own, apart from the plan and from an agent")
	}
	if !slices.ContainsFunc(steps, func(step *yaml.Node) bool { return scalarField(step, azureCheckout) == "none" }) {
		l.add(name, RuleReportJob, "the report's job must hold the step checkout: none, so no pull request code is on disk")
	}
	for _, credential := range azureCredentials(job) {
		l.add(credential, RuleReportJob, "%s gives the report's job a credential it has no use for", credential.Value)
	}
	if !strings.Contains(scalarField(job, "condition"), azureForkVariable) {
		l.add(name, RuleReportJob, "the report's condition must test %s, so a fork never reaches the token", azureForkVariable)
	}
}
