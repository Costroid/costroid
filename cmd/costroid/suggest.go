package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
	"go.yaml.in/yaml/v3"
)

// deploysWith names what a repository deploys its infrastructure with, as init
// --agent none reads it, empty where it finds nothing.
func deploysWith(root string) string {
	switch deployedWith(root) {
	case pulumiRecipe:
		return "Pulumi"
	case bicepRecipe:
		return "Bicep"
	case stackRecipe:
		return "CloudFormation"
	}
	if found := findTerraform(root); found.terragrunt || len(found.directories) > 0 && !found.unpriced {
		return "Terraform"
	}
	return ""
}

// agentFiles are what a team that works with a coding agent keeps at the root.
var agentFiles = []string{"CLAUDE.md", "AGENTS.md", ".claude", ".codex", ".mcp.json", "opencode.json", ".github/copilot-instructions.md"}

// worksWithAgent reports whether something in the repository says that a
// coding agent works in it: a file one reads, or a job that runs one.
func worksWithAgent(root string) bool {
	for _, name := range agentFiles {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name))); err == nil {
			return true
		}
	}
	flows, err := readWorkflows(root)
	if err != nil || slices.ContainsFunc(flows, func(flow workflow) bool { return flow.agent }) {
		return true
	}
	return len(pipelineJobs(root, runsAgent)) > 0
}

// suggestedInit is the init command that suits a repository, and what the
// repository deploys with where init should price that and run no agent.
func suggestedInit(root, host string) (command, prices string) {
	if deployed := deploysWith(root); deployed != "" && !worksWithAgent(root) && initRecipes[host][noAgent] != "" {
		return "costroid init " + host + " --agent " + noAgent, deployed
	}
	return initExample(host), ""
}

// initFix is what doctor sends a repository with no workflow of Costroid to.
func initFix(root, host string) string {
	command, prices := suggestedInit(root, host)
	if prices == "" {
		return "run " + command
	}
	return "run " + command + ", which prices the " + prices + " here on each pull request"
}

var (
	runsAgent = regexp.MustCompile(`\bclaude\b.*\s(?:-p|--print)\b|\bcodex\b.*\sexec\b`).MatchString
	// planTool finds the first command that follows each name of a tool that
	// plans, past its options.
	planTool   = regexp.MustCompile(`\b(?:terraform|tofu|terragrunt)\b.*?\s["']?(apply|console|destroy|fmt|force-unlock|get|graph|import|init|metadata|modules|output|plan|providers|refresh|show|state|taint|test|untaint|validate|version|workspace)(?:[\s;|&<>()"'` + "`" + `]|$)`)
	aComment   = regexp.MustCompile(`^\s*#`)
	scriptKeys = []string{"before_script", "script"}
)

// runsAPlan reports whether a line makes a plan. One that applies or shows a
// file named plan makes none.
func runsAPlan(line string) bool {
	return slices.ContainsFunc(planTool.FindAllStringSubmatch(line, -1), func(found []string) bool { return found[1] == "plan" })
}

// pipelineJobs names the jobs of .gitlab-ci.yml with a line that does what
// does says, in the order of the file. A job has the lines of what it extends
// in that file, but for a script of its own.
func pipelineJobs(root string, does func(line string) bool) []string {
	source, err := os.ReadFile(filepath.Join(root, gitlabCI))
	if err != nil {
		return nil
	}
	top, err := pipelineRoot(source)
	if err != nil {
		return nil
	}
	withoutAliases(top, map[*yaml.Node]bool{})
	var jobs []string
	for i := 0; i+1 < len(top.Content); i += 2 {
		name, job := top.Content[i].Value, top.Content[i+1]
		if job.Kind != yaml.MappingNode || strings.HasPrefix(name, ".") {
			continue
		}
		for _, key := range scriptKeys {
			if script := inherited(top, job, key, map[string]bool{}); slices.ContainsFunc(pipelineCommands(top, script, 0), does) {
				jobs = append(jobs, name)
				break
			}
		}
	}
	return jobs
}

// inherited is what a job sets under a key, itself or by a job it extends in
// the same file. Of several, the last goes first, as in GitLab. A name in
// looked set nothing, so it is not followed again.
func inherited(top, job *yaml.Node, key string, looked map[string]bool) *yaml.Node {
	_, set := setBy(top, job, "", key, looked)
	return set
}

// setBy is inherited with the name of the job that sets it, which is name for
// the job itself.
func setBy(top, job *yaml.Node, name, key string, looked map[string]bool) (string, *yaml.Node) {
	if job == nil || job.Kind != yaml.MappingNode {
		return "", nil
	}
	if own := field(job, key); own != nil {
		return name, own
	}
	for _, from := range extended(job) {
		if looked[from] {
			continue
		}
		looked[from] = true
		if holder, set := setBy(top, field(top, from), from, key, looked); set != nil {
			return holder, set
		}
	}
	return "", nil
}

// extended names the jobs that a job extends, the one that counts most first.
func extended(job *yaml.Node) []string {
	extends := field(job, "extends")
	if extends == nil {
		return nil
	}
	if extends.Kind == yaml.ScalarNode {
		return []string{extends.Value}
	}
	var names []string
	for _, name := range slices.Backward(extends.Content) {
		names = append(names, name.Value)
	}
	return names
}

// anyLine reports whether a line of the scalars under node matches.
func anyLine(node *yaml.Node, does func(line string) bool) bool {
	if node.Kind == yaml.ScalarNode {
		for line := range strings.Lines(node.Value) {
			if !aComment.MatchString(line) && does(line) {
				return true
			}
		}
		return false
	}
	return slices.ContainsFunc(node.Content, func(child *yaml.Node) bool { return anyLine(child, does) })
}

// plansAlready names the workflow, other than out, that plans pull requests in
// a step of its own, empty where there is none.
func plansAlready(root, out string) string {
	flows, err := readWorkflows(root)
	if err != nil {
		return ""
	}
	for _, flow := range flows {
		if flow.path != out && onPullRequest(flow.root) && runs(flow.root, runsAPlan, "run") {
			return flow.path
		}
	}
	return ""
}

// runs reports whether a step does what does says, in a script it holds under
// one of the keys.
func runs(node *yaml.Node, does func(line string) bool, keys ...string) bool {
	if node == nil {
		return false
	}
	if node.Kind == yaml.MappingNode {
		for _, key := range keys {
			if step := field(node, key); step != nil && step.Kind == yaml.ScalarNode && anyLine(step, does) {
				return true
			}
		}
	}
	return slices.ContainsFunc(node.Content, func(child *yaml.Node) bool { return runs(child, does, keys...) })
}

// azureScripts are the keys that a script stands under in Azure Pipelines, in
// a step or in the inputs of a task.
var azureScripts = []string{"bash", "script", "pwsh", "powershell", "inlineScript"}

// pipelinesPlanning names the files of Azure Pipelines, other than Costroid's
// own, that plan in a script or with a task for Terraform. Whether one runs on
// a pull request is set in the project.
func pipelinesPlanning(root string) []string {
	var files []string
	for _, name := range azurePipelinePaths(root) {
		source, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		var document yaml.Node
		if err != nil || templateVariable.Match(source) || yaml.Unmarshal(source, &document) != nil {
			continue
		}
		if runs(&document, runsAPlan, azureScripts...) || planningTask(&document) {
			files = append(files, name)
		}
	}
	return files
}

// planningTask reports whether a step runs the command plan of a task for
// Terraform, such as TerraformTask@5 or TerraformCLI@2.
func planningTask(node *yaml.Node) bool {
	if node.Kind == yaml.MappingNode {
		task, command := field(node, "task"), field(field(node, "inputs"), "command")
		if task != nil && command != nil && strings.HasPrefix(task.Value, "Terraform") && command.Value == "plan" {
			return true
		}
	}
	return slices.ContainsFunc(node.Content, planningTask)
}

// secondPlan says that a pull request is planned twice, and how to price the
// plan the repository makes already.
func secondPlan(planner, out string) string {
	return planner + " plans each pull request already, so with " + out + " it is planned twice. To price the plan that " + planner + " makes, leave " + out + " out and add two pieces to " + planner + ": " + cli.Documentation + "/infrastructure#in-a-workflow-that-plans-already"
}

// ownPlanName is the COSTROID_PLAN of a pipeline whose own job makes the plan.
const ownPlanName = "own"

// secondAgent says that a merge request pays for two runs, and how to pay for
// one.
func secondAgent(jobs []string) string {
	runs := "runs"
	if len(jobs) > 1 {
		runs = "run"
	}
	return joinNames(jobs) + " in " + gitlabCI + " " + runs + " an agent already, and the template runs another. To pay for one, put your prompt in COSTROID_PROMPT, and remove yours once the note shows on a merge request."
}

// ownPlan says that the pipeline makes a plan already, and how to have
// Costroid price that one.
func ownPlan(jobs []string, planned string) string {
	makes, yours := "makes a plan", "that one"
	if len(jobs) > 1 {
		makes, yours = "make plans", "those"
	}
	return joinNames(jobs) + " in " + gitlabCI + " " + makes + " already, and costroid:" + planned + " plans once more. To price " + yours + " instead, with no credential of your cloud for Costroid, delete " + initOut[gitlabHost] + " and run " + gitlabInitCommand + ": " + cli.Documentation + "/gitlab-infrastructure#price-a-plan-your-pipeline-makes"
}

// ownAzurePlan says that a pipeline makes a plan already, and how to have
// Costroid price that one. Where a pipeline names the template already, that is
// done, and a second pipeline would write to the same comment.
func ownAzurePlan(root string, files []string, out string) string {
	priced := slices.DeleteFunc(slices.Clone(files), func(name string) bool {
		source, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		return err != nil || !bytes.Contains(source, []byte("/"+ownAzureSteps))
	})
	if len(priced) > 0 {
		has, plans := "has", "the plan it makes"
		if len(priced) > 1 {
			has, plans = "have", "the plans they make"
		}
		return joinNames(priced) + " " + has + " Costroid price " + plans + " already. So leave " + out + " out: it would plan once more, and both would write to one comment."
	}
	makes, yours := "makes a plan", "that one"
	if len(files) > 1 {
		makes, yours = "make plans", "those"
	}
	return joinNames(files) + " " + makes + " already, and " + out + " plans once more. To price " + yours + " instead, with no credential of your cloud for Costroid, delete " + out + " and run " + azureInitCommand + " with no --out: " + azurePage + "#price-a-plan-your-pipeline-makes"
}
