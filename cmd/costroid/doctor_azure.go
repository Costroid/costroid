package main

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
	"go.yaml.in/yaml/v3"
)

// azureInitCommand writes the pipeline, and azureInitFix is what doctor sends
// a repository on Azure DevOps with no pipeline to.
const (
	gitlabInitCommand = "costroid init " + gitlabHost + " --agent " + noAgent
	azureInitCommand  = "costroid init azure --agent none"
	azureInitFix      = "run " + azureInitCommand
)

// azurePage is the guide, which has the credential and the project's
// settings.
const azurePage = "https://docs.costroid.com/azure-devops"

// templatesOn reads the templates that install Costroid in place of a
// workflow, and says which host the repository runs Costroid on: GitHub when
// a workflow calls Costroid's action, Azure DevOps when a pipeline installs it
// or the remote origin is there, GitLab as onGitLab finds it, and GitHub for
// any other. Where none of their files installs it and a Jenkinsfile does, it
// answers Jenkins, whichever host the repository is on. A workflow that installs
// Costroid itself is that of a GitHub Enterprise Server, and so is any where the
// remote origin is on one.
func templatesOn(ctx context.Context, root string, host doctorHost, flows []workflow) ([]installTemplate, string, error) {
	address := originAddress(ctx, root, host)
	installing, err := serverTemplates(root, flows, address)
	if err != nil {
		return nil, "", err
	}
	if len(installing) > 0 {
		return installing, serverHost, nil
	}
	templates, err := readGitLabTemplates(root)
	if err != nil {
		return nil, "", err
	}
	if len(templates) == 0 && !slices.ContainsFunc(flows, func(flow workflow) bool { return len(flow.costroid) > 0 }) {
		pipelines, err := readTemplates(root, templateVariable, azurePipelinePaths(root))
		if err != nil {
			return nil, "", err
		}
		on := azureHost
		if len(pipelines) == 0 {
			if pipelines, err = readTemplates(root, jenkinsVariable, jenkinsPaths(root)); err != nil {
				return nil, "", err
			}
			if len(pipelines) > 0 {
				on = jenkinsCI
			}
		}
		if len(pipelines) > 0 || onAzure(address) {
			for index := range pipelines {
				pipelines[index].agent = noAgent
			}
			return pipelines, on, nil
		}
	}
	if onGitLab(ctx, root, host, flows, templates) {
		return templates, gitlabHost, nil
	}
	if onServerOf(address, flows) {
		return templates, serverHost, nil
	}
	return templates, githubHost, nil
}

// azurePipelinePaths are the YAML files a repository keeps its pipelines in:
// those of .azuredevops, where init writes, and of .azure-pipelines, and at the
// root the ones whose name starts azure-pipelines. Azure DevOps takes a
// pipeline from any path, so one kept elsewhere is not found.
func azurePipelinePaths(root string) []string {
	var patterns []string
	for _, pattern := range []string{path.Dir(initOut[azureHost]) + "/*", ".azure-pipelines/*", "azure-pipelines*"} {
		patterns = append(patterns, pattern+".yml", pattern+".yaml")
	}
	return globbed(root, patterns...)
}

// azureParameter finds a parameter of the pipeline init writes, with its
// default, and planVariable a variable of its settings.
var (
	azureParameter = regexp.MustCompile(`(?m)^ +- name: (plan|azureConnection|awsConnection|secrets)\n +type: string\n +default: *(.*?) *$`)
	// azureClusterJob is the job that reads manifests beside the plan's.
	azureClusterJob = regexp.MustCompile(`(?m)^  - job: kubernetes$`)
	planVariable    = regexp.MustCompile(`(?m)^ +(TF_DIRECTORY|PULUMI_DIRECTORY|PULUMI_STACK|TEMPLATE_FILE|STACK_NAME|TEMPLATE_BUCKET|BICEP_FILE|BICEP_PARAMETERS|AZURE_RESOURCE_GROUP): *(.*?) *$`)
)

// planSettings are the settings each plan reads: the ones that name a
// path in the repository, and the ones that name something in a cloud, with
// the names the shipped files have in its place.
var planSettings = map[string]struct {
	paths []string
	names map[string][]string
}{
	terraformPlan:               {paths: []string{"TF_DIRECTORY"}},
	templatePlans[pulumiRecipe]: {paths: []string{"PULUMI_DIRECTORY"}, names: map[string][]string{"PULUMI_STACK": {"my-organization/my-project/my-stack"}}},
	templatePlans[stackRecipe]:  {paths: []string{"TEMPLATE_FILE"}, names: map[string][]string{"STACK_NAME": {"my-stack"}}},
	templatePlans[bicepRecipe]:  {paths: []string{"BICEP_FILE", "BICEP_PARAMETERS"}, names: map[string][]string{"AZURE_RESOURCE_GROUP": {"my-group", "my-resource-group"}}},
}

// azureSettingLines name what a pipeline still needs: a setting that is not
// the repository's own yet, the credential its plan signs in with, and what
// doctor cannot read in the project.
func azureSettingLines(root string, templates []installTemplate) []finding {
	var lines []finding
	for _, template := range templates {
		settings := map[string]string{}
		for _, pattern := range []*regexp.Regexp{azureParameter, planVariable} {
			for _, match := range pattern.FindAllSubmatch(template.source, -1) {
				settings[string(match[1])] = strings.Trim(string(match[2]), `"'`)
			}
		}
		// A pipeline with no such parameter plans nothing: the templates that price
		// a plan of another, and the ones that send a bill or a count.
		if settings["plan"] == "" {
			lines = append(lines, uncalledLines(root, template.path)...)
			continue
		}
		if azureClusterJob.Match(template.source) {
			settings["plan"] = terraformPlan + " " + kubernetesPlan
		}
		lines = append(lines, eachDirectoryLines(root, template, settings)...)
		lines = append(lines, unplannedLines(root, template.path, plannedBy(settings, template.source))...)
		if settings["plan"] != kubernetesPlan && settings["azureConnection"]+settings["awsConnection"]+settings["secrets"] == "" {
			lines = append(lines, warn(template.path+" names no credential, so the plan reaches no cloud", "set azureConnection, awsConnection or secrets at its top, as "+azurePage+"#sign-in-to-your-cloud says"))
		}
	}
	if len(templates) > 0 {
		lines = append(lines, ok("on Azure DevOps doctor reads nothing in the project; the pipeline needs build validation on the target branch, and the build service the right to contribute to pull requests, as %s#add-it-to-your-project says", azurePage))
	}
	return lines
}

// uncalledLines says that no pipeline calls one of the templates for a plan of
// a pipeline's own, so nothing runs it. Azure DevOps takes a pipeline from any
// path, so one kept elsewhere may.
func uncalledLines(root, template string) []finding {
	name := path.Base(template)
	if name != ownAzureSteps && name != ownAzureReport {
		return nil
	}
	for _, file := range azurePipelinePaths(root) {
		source, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		var document yaml.Node
		if err == nil && yaml.Unmarshal(source, &document) == nil && calls(&document, name) {
			return nil
		}
	}
	return []finding{warn("no pipeline that doctor finds here calls "+template+", so nothing runs it", "paste the lines that "+azureInitCommand+" prints into the pipeline that plans, which --existing names where init does not find it")}
}

// planSettingLines hold the settings of the pipeline's plan to the repository.
// A value that holds a variable is known only in the build.
func planSettingLines(root, file string, settings map[string]string) []finding {
	if settings["plan"] == templatePlans[stackRecipe] {
		return stackSettingLines(root, file, settings)
	}
	plan := planSettings[settings["plan"]]
	var lines []finding
	for _, name := range plan.paths {
		value := settings[name]
		if why := notHeld(root, value); why != "" {
			lines = append(lines, warn(file+" sets "+name+" to "+value+why, "set it to your own path, from the repository's root"))
		}
	}
	for name, shipped := range plan.names {
		if slices.Contains(shipped, settings[name]) {
			lines = append(lines, warn(file+" still sets "+name+" to "+settings[name]+", the example's", "set it to your own"))
		}
	}
	return lines
}

// notHeld says that the repository does not hold a path a setting names, empty
// for one it holds. A value that holds a variable is known only in the build.
func notHeld(root, value string) string {
	if value == "" || strings.Contains(value, "$") {
		return ""
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(value))); err == nil || writtenByCDK(root, value) {
		return ""
	}
	return ", which this repository does not hold"
}

// stackSettingLines hold the settings of a plan of CloudFormation to the
// repository. STACK_NAME may list several stacks, and one with a template of
// its own is written stack=template.
func stackSettingLines(root, file string, settings map[string]string) []finding {
	const ownPath = "set it to your own path, from the repository's root"
	names := strings.Fields(settings[stackName])
	var lines []finding
	var templates []string
	if len(names) == 0 || slices.ContainsFunc(names, func(entry string) bool { return !strings.Contains(entry, "=") }) {
		templates = append(templates, settings[stackTemplate])
		if why := notHeld(root, templates[0]); why != "" {
			lines = append(lines, warn(file+" sets "+stackTemplate+" to "+templates[0]+why, ownPath))
		}
	}
	for _, entry := range names {
		stack, template, own := strings.Cut(entry, "=")
		if slices.Contains(planSettings[settings["plan"]].names[stackName], stack) {
			lines = append(lines, warn(file+" still sets "+stackName+" to "+stack+", the example's", "set it to your own"))
		}
		if own {
			templates = append(templates, template)
			if why := notHeld(root, template); why != "" {
				lines = append(lines, warn(file+" gives the stack "+stack+" the template "+template+why, ownPath))
			}
		}
	}
	if bucket, stated := settings[stackBucket]; stated && bucket == "" {
		for _, template := range templates {
			if why := wantsBucket(filepath.Join(root, filepath.FromSlash(template))); why != "" {
				lines = append(lines, warn(file+" names no bucket in "+stackBucket+", and "+why, "set it to a bucket that the key can write to, as "+cli.Documentation+"/infrastructure#large-templates-and-sam says"))
				break
			}
		}
	}
	return lines
}

// writtenByCDK says that a path is of a template the CDK writes in the build,
// so the repository holds its app and not the file.
func writtenByCDK(root, file string) bool {
	app, _, written := strings.Cut("./"+file, "/"+cdkOutput+"/")
	if !written {
		return false
	}
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(app), cdkSettings))
	return err == nil
}

// maxTemplateBody is the longest template CloudFormation takes with no bucket.
const maxTemplateBody = 51200

// wantsBucket says why CloudFormation reads a template from a bucket alone,
// empty for one it takes as it is.
func wantsBucket(file string) string {
	info, err := os.Stat(file)
	if err != nil {
		return ""
	}
	if text, err := readStart(file); err == nil && bytes.Contains(text, samTransform) {
		return "AWS reads the code of a SAM app from one"
	}
	if info.Size() > maxTemplateBody {
		return "AWS reads a template over 51,200 bytes from one"
	}
	return ""
}

// statedSettings are the plan's settings a workflow or a template states, by
// name.
func statedSettings(source []byte) map[string]string {
	settings := map[string]string{}
	for _, match := range planVariable.FindAllSubmatch(source, -1) {
		settings[string(match[1])] = strings.Trim(string(match[2]), `"'`)
	}
	return settings
}

// workflowSettingLines hold the settings of each GitHub workflow that plans to
// the repository. Such a workflow makes one kind of plan, which the settings
// it states tell.
func workflowSettingLines(root string, flows []workflow) []finding {
	var lines []finding
	infrastructure, planned := "", []string(nil)
	for _, flow := range flows {
		if len(flow.costroid) == 0 {
			continue
		}
		settings := statedSettings(flow.source)
		if clusterLines.Match(flow.source) || len(settings) > 0 {
			infrastructure = flow.path
		}
		planned = append(append(planned, settings["TF_DIRECTORY"]), matrixDirectories(flow.source)...)
		for _, kind := range slices.Sorted(maps.Keys(planSettings)) {
			// A workflow for a CDK app states its stack and no template.
			_, stated := settings[planSettings[kind].paths[0]]
			for name := range planSettings[kind].names {
				_, named := settings[name]
				stated = stated || named
			}
			if stated {
				settings["plan"] = kind
				lines = append(lines, planSettingLines(root, flow.path, settings)...)
			}
		}
		lines = append(lines, deploymentLines(root, flow.path, flow.source)...)
		for _, directory := range matrixDirectories(flow.source) {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(directory))); err != nil {
				lines = append(lines, warn(flow.path+" plans the directory "+directory+", which this repository does not hold", "take it out of the workflow, or write its path from the repository's root"))
			}
		}
	}
	if infrastructure != "" {
		lines = append(lines, unplannedLines(root, infrastructure, planned)...)
	}
	return lines
}

// plannedBy are the directories of Terraform that a template for GitLab or Azure
// Pipelines plans. One that plans something else names the example's alone.
func plannedBy(settings map[string]string, sources ...[]byte) []string {
	if !strings.HasPrefix(settings["plan"], terraformPlan) {
		return nil
	}
	planned := []string{settings["TF_DIRECTORY"]}
	for _, source := range sources {
		planned = append(planned, statedDirectories(source)...)
	}
	return planned
}

// unplannedLines name the Terraform of a cloud Costroid prices that the file
// does not plan. A repository can add its first cloud long after init read it.
func unplannedLines(root, file string, planned []string) []finding {
	found := findTerraform(root)
	if found.terragrunt {
		return nil
	}
	var directories, clouds []string
	for _, directory := range found.directories {
		of := pricedClouds(found.wants[directory])
		if len(of) == 0 || slices.ContainsFunc(planned, func(name string) bool {
			return strings.Contains(name, "$") || path.Clean(name) == directory && name != ""
		}) {
			continue
		}
		directories, clouds = append(directories, directory), append(clouds, of...)
	}
	if len(directories) == 0 {
		return nil
	}
	slices.Sort(clouds)
	return []finding{warn(fmt.Sprintf("%s does not plan the Terraform in %s, which names %s, so no comment prices it", file, countedDirectories(directories), cloudNames(slices.Compact(clouds))),
		"add it to the directories the file plans, or let costroid init --agent none --force write the file again")}
}

// gitlabSettingLines hold the settings of the plan a GitLab template makes to
// the repository. .gitlab-ci.yml may set them in the template's place, so one
// that it names is left to the pipeline. With COSTROID_PLAN own the template
// plans no directory, and the job that makes the plan names its own.
func gitlabSettingLines(root string, template installTemplate) []finding {
	settings := statedSettings(template.source)
	settings["plan"] = gitlabPlanOf(root, template)
	if settings["plan"] == ownPlanName {
		return unreadPlanLines(root)
	}
	pipeline, err := os.ReadFile(filepath.Join(root, gitlabCI))
	unplanned := unplannedLines(root, template.path, plannedBy(settings, template.source, pipeline))
	if err == nil {
		if settings["plan"] == kubernetesPlan && clusterLines.Match(pipeline) {
			return append(deploymentLines(root, gitlabCI, pipeline), unplanned...)
		}
		for _, match := range planVariable.FindAllSubmatch(pipeline, -1) {
			delete(settings, string(match[1]))
		}
		if len(statedDirectories(pipeline)) > 0 {
			delete(settings, planSettings[terraformPlan].paths[0])
		}
	}
	return append(eachDirectoryLines(root, template, settings), unplanned...)
}

// gitlabPlanOf is the plan a GitLab template makes: the one .gitlab-ci.yml
// names, or else the template's own.
func gitlabPlanOf(root string, template installTemplate) string {
	pipeline, _ := os.ReadFile(filepath.Join(root, gitlabCI))
	for _, source := range [][]byte{pipeline, template.source} {
		if plan := gitlabPlan.FindSubmatchIndex(source); plan != nil {
			line, _, _ := strings.Cut(string(source[plan[3]:]), "\n")
			return strings.Trim(strings.TrimSpace(line), `"'`)
		}
	}
	return ""
}

// renderedFrom finds, in a command that prints manifests, the values files, the
// overlay and the Application of Argo CD that it reads. A chart is left out: its
// name may be one of a repository that helm knows.
var renderedFrom = regexp.MustCompile(`(?:\s(?:--values|--file|-f)[ =]|\b(?:kubectl kustomize|kustomize build|costroid infra flux(?: --skip[ =]\S+)*) |\[ ! -e )["']?([A-Za-z0-9._/@+-]+)(?:[\s"',]|$)`)

// deploymentLines hold the commands that DEPLOYMENTS names to the repository.
func deploymentLines(root, file string, source []byte) []finding {
	_, deployments, _ := strings.Cut(string(clusterLines.Find(source)), "\n")
	var lines []finding
	for line := range strings.Lines(deployments) {
		name, command, _ := strings.Cut(strings.TrimSpace(line), " ")
		if strings.HasPrefix(name, "#") {
			continue
		}
		for _, match := range renderedFrom.FindAllStringSubmatch(command, -1) {
			if match[1] == "-" {
				continue // what the command before it prints
			}
			if why := notHeld(root, match[1]); why != "" {
				lines = append(lines, warn(file+" renders "+name+" from "+match[1]+why, "write the command that prints your own manifests, from the repository's root"))
			}
		}
	}
	return lines
}

// gitlabStageLines fail a template whose jobs are in a stage the pipeline does
// not have.
func gitlabStageLines(root string, template installTemplate) []finding {
	pipeline := readPipeline(root)
	if !pipeline.lacksStage() || !templateStageLine.Match(template.source) {
		return nil
	}
	return []finding{fail(fmt.Sprintf("%s lists no stage %s, which the jobs of %s are in, so GitLab refuses the whole pipeline", gitlabCI, templateStage, template.path), "set stage on .costroid-plan and on .costroid-agent in "+gitlabCI+" to one of yours, such as "+pipeline.stage())}
}

// eachDirectoryLines hold a template's settings to the repository, and each
// directory of a matrix where it plans several.
func eachDirectoryLines(root string, template installTemplate, settings map[string]string) []finding {
	if settings["plan"] == kubernetesPlan {
		return deploymentLines(root, template.path, template.source)
	}
	var lines []finding
	if settings["plan"] == terraformPlan+" "+kubernetesPlan {
		settings["plan"], lines = terraformPlan, deploymentLines(root, template.path, template.source)
	}
	directories := statedDirectories(template.source)
	if settings["plan"] != terraformPlan || len(directories) < 2 {
		return append(lines, planSettingLines(root, template.path, settings)...)
	}
	for _, directory := range directories {
		settings["TF_DIRECTORY"] = directory
		lines = append(lines, planSettingLines(root, template.path, settings)...)
	}
	return lines
}
