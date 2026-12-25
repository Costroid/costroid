package main

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/recipelint"
	"go.yaml.in/yaml/v3"
)

// The two templates that price the plan of a pipeline of the repository's own:
// the steps for the job that plans, and the job that writes the comment.
const (
	ownAzureSteps  = "costroid-own-plan.yml"
	ownAzureReport = "costroid-own-plan-report.yml"
	// ownAzurePlanFile is what the steps read where nothing names a file.
	ownAzurePlanFile = "$(Agent.TempDirectory)/plan.json"
)

// ownAzureFiles are the paths init writes them to, by the recipe of each.
var ownAzureFiles = []struct{ recipe, out string }{
	{"azure-own-plan.yml", path.Dir(initOut[azureHost]) + "/" + ownAzureSteps},
	{"azure-own-plan-report.yml", path.Dir(initOut[azureHost]) + "/" + ownAzureReport},
}

// azureJob is a job of a pipeline that plans, as far as its file tells.
type azureJob struct {
	// name is empty for a job with none, and of a pipeline that has steps alone.
	name      string
	stepsOnly bool
	// jobColumn and stepColumn are where the lists of jobs and of steps stand.
	jobColumn, stepColumn int
	// plan is the file that holds the plan, empty where the job saves none, and
	// directory is where terraform ran. Each is unreadPath where a script says it
	// in words that init cannot read.
	plan, directory string
}

// ownPipeline is a pipeline that plans, and which of the two templates it calls.
type ownPipeline struct {
	file          string
	jobs          []azureJob
	steps, report bool
}

// ownPipelines reads the pipelines that make a plan already.
func ownPipelines(root string) []ownPipeline {
	var found []ownPipeline
	for _, name := range pipelinesPlanning(root) {
		if pipeline, err := readOwnPipeline(root, name); err == nil {
			found = append(found, pipeline)
		}
	}
	return found
}

func readOwnPipeline(root, name string) (ownPipeline, error) {
	source, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		return ownPipeline{}, err
	}
	var document yaml.Node
	if err := yaml.Unmarshal(source, &document); err != nil {
		return ownPipeline{}, fmt.Errorf("read %s: %w", name, err)
	}
	pipeline := ownPipeline{file: name, steps: calls(&document, ownAzureSteps), report: calls(&document, ownAzureReport)}
	pipeline.jobs = planningJobs(&document)
	return pipeline, nil
}

// calls reports whether a template of that name stands in a list of the file.
func calls(node *yaml.Node, template string) bool {
	if named := field(node, "template"); named != nil && path.Base(strings.TrimSpace(named.Value)) == template {
		return true
	}
	return slices.ContainsFunc(node.Content, func(child *yaml.Node) bool { return calls(child, template) })
}

// planningJobs reads the jobs of a pipeline with a step that plans.
func planningJobs(document *yaml.Node) []azureJob {
	var jobs []azureJob
	var visit func(node *yaml.Node, column int)
	visit = func(node *yaml.Node, column int) {
		if node.Kind == yaml.MappingNode {
			for _, key := range []string{"job", "deployment"} {
				if name := field(node, key); name != nil {
					if job, plans := readAzureJob(node); plans {
						job.name, job.jobColumn = name.Value, column
						jobs = append(jobs, job)
					}
					return
				}
			}
		}
		if node.Kind == yaml.SequenceNode {
			column = node.Column
		}
		for _, child := range node.Content {
			visit(child, column)
		}
	}
	visit(document, 1)
	if len(jobs) == 0 {
		if job, plans := readAzureJob(document); plans {
			job.stepsOnly = true
			jobs = append(jobs, job)
		}
	}
	return jobs
}

// readAzureJob reads where a job saves its plan, and reports whether it makes
// one.
func readAzureJob(node *yaml.Node) (azureJob, bool) {
	job := azureJob{stepColumn: 1}
	steps := azureSteps(node, &job.stepColumn)
	var plans bool
	job.plan, job.directory, plans = savedPlan(steps)
	return job, plans
}

// scriptStep is one step of a job: the commands of a script, or the options of a
// task for Terraform, and the directory it starts in.
type scriptStep struct {
	commands  []string
	directory string
	task      bool
}

// savedPlan reads from the steps of a job where it saves its plan and where
// terraform ran, and reports whether it makes a plan. Of several plans it reads
// the last. A JSON that terraform shows of the plan goes before the saved one,
// since nothing has to show it again.
func savedPlan(steps []scriptStep) (plan, directory string, plans bool) {
	json := ""
	for _, step := range steps {
		in := step.directory
		for _, command := range step.commands {
			ran := in
			if !step.task && movesElsewhere.MatchString(command) {
				ran = unreadPath
				moved := changesDirectory.FindStringSubmatch(command)
				if moved != nil && len(movesElsewhere.FindAllString(command, -1)) == 1 {
					ran = joinAzure(in, plainAzure(moved[2]))
				}
				if moved == nil || moved[1] == "" {
					in = ran // A shell of its own comes back.
				}
			}
			if step.task || runsAPlan(command) {
				plans, plan, directory = true, "", ran
				if chdir := chdirOption.FindStringSubmatch(command); chdir != nil {
					directory = joinAzure(ran, plainAzure(chdir[1]))
				}
				if out := outOption.FindStringSubmatch(command); out != nil {
					plan = joinAzure(directory, plainAzure(out[1]))
				}
			}
			if shown := showsJSON.FindStringSubmatch(command); shown != nil {
				if name := joinAzure(ran, plainAzure(shown[1])); name != unreadPath {
					json = name
				}
			}
		}
	}
	if json != "" {
		plan, directory = json, path.Dir(json)
	}
	return plan, directory, plans
}

var (
	movesElsewhere   = regexp.MustCompile(`(?:^|[\s;&|({])(?:cd|pushd|popd)(?:\s|$)`)
	changesDirectory = regexp.MustCompile(`^\s*(\(?)\s*(?:cd|pushd)\s+("[^"]*"|'[^']*'|[^\s;&|]+)`)
	chdirOption      = regexp.MustCompile(`\s-chdir=("[^"]*"|'[^']*'|[^\s;&|]+)`)
	outOption        = regexp.MustCompile(`(?:^|\s)["']?--?out(?:=|\s+)("[^"]*"|'[^']*'|[^\s"';&|]+)`)
	// showsJSON finds the file that the JSON of a plan goes to as it is. One that
	// another program writes from it, such as the counts for GitLab's widget,
	// holds no plan.
	showsJSON = regexp.MustCompile(`\b(?:terraform|tofu)\b[^|]*\sshow\s[^|]*-json\b[^|]*?(?:[^0-9&>|]>|\|\s*tee\s)\s*("[^"]*"|'[^']*'|[^\s;&|]+)`)
	// shellVariables are the variables of Azure Pipelines under the names that a
	// script has them by.
	shellVariables = strings.NewReplacer(
		"${AGENT_TEMPDIRECTORY}", "$(Agent.TempDirectory)", "$AGENT_TEMPDIRECTORY", "$(Agent.TempDirectory)",
		"${BUILD_ARTIFACTSTAGINGDIRECTORY}", "$(Build.ArtifactStagingDirectory)", "$BUILD_ARTIFACTSTAGINGDIRECTORY", "$(Build.ArtifactStagingDirectory)",
		"${PIPELINE_WORKSPACE}", "$(Pipeline.Workspace)", "$PIPELINE_WORKSPACE", "$(Pipeline.Workspace)",
		"${BUILD_SOURCESDIRECTORY}", sourcesDirectory, "$BUILD_SOURCESDIRECTORY", sourcesDirectory,
		"${SYSTEM_DEFAULTWORKINGDIRECTORY}", sourcesDirectory, "$SYSTEM_DEFAULTWORKINGDIRECTORY", sourcesDirectory,
		"$(System.DefaultWorkingDirectory)", sourcesDirectory, "$(Build.Repository.LocalPath)", sourcesDirectory,
	)
	agentsDirectory = regexp.MustCompile(`^\$\([A-Za-z0-9_]+\.`)
	// plainAzurePath is a path the steps can be given as it is: no word of a
	// shell, and of the variables the ones that Azure Pipelines fills in.
	plainAzurePath = regexp.MustCompile(`^(?:\$\([A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z0-9_]+)*\)|[A-Za-z0-9._/@+=-])+$`)
)

const (
	sourcesDirectory = "$(Build.SourcesDirectory)"
	// unreadPath stands for a path that init cannot read from a script.
	unreadPath = "\x00"
)

// plainAzure is a path of a script or of a step with the variables of the shell
// under their names in Azure Pipelines, where nothing else is left to fill in.
func plainAzure(name string) string {
	name = shellVariables.Replace(strings.Trim(name, `"'`))
	if name == "" || name == "-" || strings.Contains(name, "$(pwd)") || !plainAzurePath.MatchString(name) {
		return unreadPath
	}
	return name
}

// joinAzure is name as a command in directory finds it, from the repository's
// root. A variable of Azure
// Pipelines whose name has a dot is a directory of the agent. Any other may hold
// a path from where the command runs, which is known at the root alone.
func joinAzure(directory, name string) string {
	switch {
	case name == unreadPath:
		return unreadPath
	case name == sourcesDirectory || strings.HasPrefix(name, sourcesDirectory+"/"):
		return joinAzure(".", "."+strings.TrimPrefix(name, sourcesDirectory))
	case strings.HasPrefix(name, "/") || agentsDirectory.MatchString(name) || directory == "." && strings.HasPrefix(name, "$("):
		return name
	case directory == unreadPath || strings.HasPrefix(name, "$("):
		return unreadPath
	}
	if joined := path.Join(directory, name); joined != ".." && !strings.HasPrefix(joined, "../") {
		return joined
	}
	return unreadPath
}

// planSteps reads the steps of a job in the order of the file, and into column
// where their list stands.
func azureSteps(node *yaml.Node, column *int) []scriptStep {
	if node.Kind == yaml.MappingNode {
		if listed := field(node, "steps"); listed != nil && listed.Kind == yaml.SequenceNode {
			*column = listed.Column
		}
		if step, is := readAzureStep(node); is {
			return []scriptStep{step}
		}
	}
	var steps []scriptStep
	for _, child := range node.Content {
		steps = append(steps, azureSteps(child, column)...)
	}
	return steps
}

// readAzureStep reads a step that runs a script, or a task that plans.
func readAzureStep(node *yaml.Node) (scriptStep, bool) {
	step, is := scriptStep{directory: "."}, false
	inputs := field(node, "inputs")
	for _, from := range []*yaml.Node{node, inputs} {
		if from == nil || from.Kind != yaml.MappingNode {
			continue
		}
		if stated := field(from, "workingDirectory"); stated != nil && stated.Value != "" {
			step.directory = joinAzure(".", plainAzure(stated.Value))
		}
		for _, key := range azureScripts {
			if script := field(from, key); script != nil && script.Kind == yaml.ScalarNode {
				step.commands, is = append(step.commands, commandLines(script.Value)...), true
			}
		}
	}
	if field(node, "task") != nil && planningTask(node) {
		step.task, is = true, true
		if options := field(inputs, "commandOptions"); options != nil {
			step.commands = []string{options.Value}
		} else {
			step.commands = []string{""}
		}
	}
	return step, is
}

// commandLines are the lines of a script with no comment, one for each command
// that goes on over several.
func commandLines(script string) []string {
	joined := strings.NewReplacer("\\\r\n", " ", "\\\n", " ").Replace(script)
	return slices.DeleteFunc(strings.Split(joined, "\n"), aComment.MatchString)
}

// pricesOwnPlan reports whether init prices the plan of a pipeline there is, in
// place of writing one that plans once more. A path in --out names that one,
// and so does the one an earlier init wrote, which a person takes away.
func (f initFlags) pricesOwnPlan(repo repository) bool {
	if f.host != azureHost || f.agent != noAgent || f.out != "" {
		return false
	}
	if f.existing != "" {
		return true
	}
	if _, err := os.Stat(repo.file(filepath.FromSlash(initOut[azureHost]))); err == nil {
		return false
	}
	if deployedWith(repo.root) != "" || findTerraform(repo.root).terragrunt {
		return false
	}
	return len(pipelinesPlanning(repo.root)) > 0
}

// writeOwnPlan writes the two templates and prints the lines that call them.
// It writes nothing into a pipeline.
func writeOwnPlan(repo repository, flags initFlags, release pin, recipes fs.FS, stderr io.Writer) int {
	said := cli.NotesFor(stderr)
	var pipelines []ownPipeline
	if flags.existing != "" {
		pipeline, err := readOwnPipeline(repo.root, filepath.ToSlash(flags.existing))
		if err != nil {
			return cli.Fail(stderr, err)
		}
		pipelines = []ownPipeline{pipeline}
	} else {
		pipelines = ownPipelines(repo.root)
	}
	files := make([][]byte, len(ownAzureFiles))
	var changed []string
	for i, file := range ownAzureFiles {
		source, err := fs.ReadFile(recipes, path.Join("recipes", file.recipe))
		if err != nil {
			return cli.Fail(stderr, fmt.Errorf("read the shipped recipe: %w", err))
		}
		if files[i], err = setLines(file.recipe, source, []recipeLine{{gitlabVersion, release.version}, {gitlabCommit, release.commit}}); err != nil {
			return cli.Fail(stderr, err)
		}
		files[i] = dropCopyInstruction(files[i])
		if report := recipelint.LintBytes(file.out, files[i]); len(report.Findings) > 0 {
			for _, finding := range report.Findings {
				fmt.Fprintln(stderr, finding)
			}
			fmt.Fprintf(stderr, "costroid: init wrote nothing: recipes/%s breaks a rule of lint-recipes, which is a defect in costroid\n", file.recipe)
			return exitRejected
		}
		switch held, err := os.ReadFile(repo.file(filepath.FromSlash(file.out))); {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return cli.Fail(stderr, err)
		case !bytes.Equal(held, files[i]):
			changed = append(changed, file.out)
		default:
			files[i] = nil
		}
	}
	if len(changed) > 0 && !flags.force {
		return cli.Fail(stderr, notAsWritten(changed))
	}
	var wrote []string
	for i, file := range ownAzureFiles {
		if files[i] == nil {
			fmt.Fprintf(said, asWritten, file.out)
			continue
		}
		if err := createFile(repo.file(filepath.FromSlash(file.out)), files[i], flags.force); err != nil {
			return cli.Fail(stderr, err)
		}
		verb := "wrote"
		if slices.Contains(changed, file.out) {
			verb = "replaced"
		}
		fmt.Fprintf(said, "costroid: %s %s from recipes/%s, %s\n", verb, file.out, file.recipe, release)
		wrote = append(wrote, file.out)
	}
	switch commits, err := writeSettings(repo, release, nil, false, said); {
	case err != nil:
		return cli.Fail(stderr, err)
	case commits:
		wrote = append(wrote, configFile)
	}
	pasted := printOwnLines(said, pipelines)
	if pasted != "" {
		wrote = append(wrote, pasted)
	}
	if len(wrote) > 0 {
		commands := append(repo.climb(), addingCommands(wrote, flags)...)
		printCommands(said, repo, hostNames[azureHost], commands)
	}
	fmt.Fprint(said, "\n"+wrap(ownAzureProject, usageWidth))
	if slices.Contains(wrote, configFile) {
		fmt.Fprint(said, "\n"+wrap(firstPlanComment, usageWidth))
	}
	fmt.Fprintf(said, "\n%s\n", nextAfterInit)
	return 0
}

// asWritten names a file that a second run finds as it would write it.
const asWritten = "costroid: %s exists as init writes it, and init left it as it is\n"

// notAsWritten names the files that somebody changed, or an earlier release
// wrote. init writes none of its files then.
func notAsWritten(files []string) error {
	is, it := "is", "it"
	if len(files) > 1 {
		is, it = "are", "them"
	}
	return fmt.Errorf("%s %s not what this release writes, so init left every file as it is: pass --force to replace %s", joinNames(files), is, it)
}

// ownAzureProject is what is left in Azure DevOps for a pipeline there is.
const ownAzureProject = "Two settings in Azure DevOps let the comment appear. The pipeline runs as build validation of the branch your pull requests go to, and the build service may contribute to pull requests on the repository. " + azurePage + "#add-it-to-your-project shows both."

// printOwnLines prints the lines that call the two templates, for the first
// pipeline, and answers its file, or empty where nothing is left to paste.
func printOwnLines(said io.Writer, pipelines []ownPipeline) string {
	say := func(text string) { fmt.Fprint(said, "\n"+wrap(text, usageWidth)) }
	if done := slices.IndexFunc(pipelines, func(p ownPipeline) bool { return p.steps && p.report }); done >= 0 {
		say(pipelines[done].file + " calls both templates already, so there is nothing to paste.")
		return ""
	}
	pipeline := pipelines[0]
	say("Costroid prices the plan that " + pipeline.file + " makes, and gets no credential of your cloud. Paste the lines below into that file. For a pipeline of Costroid's own, which plans once more, pass --out " + initOut[azureHost] + ".")
	if len(pipelines) > 1 {
		var others []string
		for _, other := range pipelines[1:] {
			others = append(others, other.file)
		}
		plan := "plans"
		if len(others) > 1 {
			plan = "plan"
		}
		say(joinNames(others) + " " + plan + " too, and two pipelines would write to one comment. If your pull requests run another one, name it: " + azureInitCommand + " --existing " + others[0])
	}
	job := azureJob{name: "plan", jobColumn: 3, stepColumn: 7, plan: unreadPath}
	if len(pipeline.jobs) == 0 {
		say("init finds no terraform plan in the file. The lines are for a job named plan: write the name of the job that plans in its place.")
	} else {
		job = pipeline.jobs[0]
	}
	if len(pipeline.jobs) > 1 {
		names := make([]string, len(pipeline.jobs))
		for i, job := range pipeline.jobs {
			names[i] = cmp.Or(job.name, "with no name")
		}
		say("The jobs " + joinNames(names) + " each plan, and the report waits for one job. To have them all in the comment, make them one job with a matrix. The lines are for " + names[0] + ".")
	}
	switch {
	case job.stepsOnly:
		say("The file has steps, and no job that the report can wait for. Put the steps in a job first:")
		fmt.Fprint(said, "jobs:\n  - job: plan\n    steps:\n      # your steps\n")
		job.name, job.jobColumn, job.stepColumn = "plan", 3, 7
	case job.name == "":
		say("The job that plans has no name. Name it, as in job: plan.")
		job.name = "plan"
	}
	if job.plan == "" {
		say("The job saves no plan. Add -out=plan.tfplan to its plan command.")
		if job.plan = unreadPath; job.directory != unreadPath {
			job.plan = path.Join(job.directory, "plan.tfplan")
		}
	}
	if job.plan == unreadPath || job.directory == unreadPath {
		job.plan, job.directory = "infra/plan.tfplan", "infra"
		say("init cannot read from the file where the plan is saved. In place of " + job.plan + ", write the path of the file that -out names, from the repository's root.")
	}
	if !pipeline.steps {
		say("As the last step of the job " + job.name + ":")
		lines := []string{"- template: /" + ownAzureFiles[0].out}
		if job.plan != ownAzurePlanFile {
			lines = append(lines, "  parameters:", "    plans: "+job.plan)
			if job.directory != path.Dir(job.plan) {
				lines = append(lines, "    directory: "+job.directory)
			}
		}
		printLines(said, job.stepColumn, lines)
	}
	if !pipeline.report {
		say("As an entry of jobs, after the job " + job.name + ":")
		printLines(said, job.jobColumn, []string{"- template: /" + ownAzureFiles[1].out, "  parameters:", "    job: " + job.name})
	}
	return pipeline.file
}

// printLines prints lines of YAML from the column they stand in.
func printLines(said io.Writer, column int, lines []string) {
	for _, line := range lines {
		fmt.Fprintln(said, strings.Repeat(" ", max(column-1, 0))+line)
	}
}
