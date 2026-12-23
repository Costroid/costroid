package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
)

// maxPlanJobs is how many directories the workflow init writes plans, each in a
// job of its own. A repository of more starts no more jobs than that unasked,
// and init names the rest.
const maxPlanJobs = 10

// planResultInput is the line that hands the plan job's result to a job that
// reads the rows of several projects.
const planResultInput = "plan-result: ${{ needs.plan.result }}"

// The parts of the recipe that plans Terraform on GitHub which change where it
// plans several directories.
var (
	oneDirectory    = regexp.MustCompile(`(?m)^()env:\n  # The directory terraform runs in, from the repository's root\..*\n(?:  #.*\n)*  TF_DIRECTORY: .*\n\n`)
	directoryToSet  = regexp.MustCompile(`TF_DIRECTORY to the directory of your configuration`)
	planJobTime     = regexp.MustCompile(`(?m)^(  plan:\n(?:    .*\n)*?    timeout-minutes: [0-9]+\n)`)
	planInput       = regexp.MustCompile(`(?m)^( +infrastructure-plan: .*\n)`)
	ingestStage     = regexp.MustCompile(`(?m)^( +stage: ingest\n)`)
	noAgentReported = regexp.MustCompile(`(?m)^( +agent-result: none\n)`)
	// statedDirectory is the line that names the one directory, whole.
	statedDirectory  = regexp.MustCompile(`(?m)^( +TF_DIRECTORY: .*)$`)
	matrixDirectory  = regexp.MustCompile(`(?m)^ +(?:- )?directory: *([^\s#].*?) *$`)
	matrixList       = regexp.MustCompile(`(?m)^ +directory:\n((?: +(?:- |#).*\n)+)`)
	matrixListedItem = regexp.MustCompile(`(?m)^ +- *(.*?) *$`)
	// The same parts of the files for GitLab and Azure Pipelines. The directory is
	// the one variable of GitLab's job, so its block goes with it.
	gitlabDirectory = regexp.MustCompile(`(?m)^()  variables:\n    # The directory terraform runs in, from the repository's root\..*\n(?:    #.*\n)*    TF_DIRECTORY: .*\n`)
	gitlabPlanJob   = regexp.MustCompile(`(?m)^(costroid:terraform:\n  extends: .*\n)`)
	azureDirectory  = regexp.MustCompile(`(?m)^()  # Terraform or OpenTofu: the directory it runs in, .*\n(?:  #.*\n)*  TF_DIRECTORY: .*\n`)
	azurePlanJob    = regexp.MustCompile(`(?m)^(  - job: plan\n(?:    .*\n)*?    timeoutInMinutes: [0-9]+\n)`)
	notInLegName    = regexp.MustCompile(`[^A-Za-z0-9_]`)
	directoryList   = regexp.MustCompile(`(?m)^ +(?:- )?TF_DIRECTORY:\n((?: +(?:- |#).*\n)+)`)
	directoryStated = regexp.MustCompile(`(?m)^ +(?:- )?TF_DIRECTORY: *([^\s#].*?) *$`)
	fromMatrix      = regexp.MustCompile(`(?m)^ +TF_DIRECTORY: \$\{\{ *matrix\.directory *\}\} *$`)
)

// matrixEntry is a line of an entry of the matrix beside its directory: its
// key, the variable of the job that takes it, and what a plan has there.
type matrixEntry struct {
	key, variable string
	value         func(planJob) string
}

// projectLines are the lines of the recipe that change where it makes several
// plans: a job for each, and one report that reads them all.
func (s terraformSettings) projectLines() []recipeLine {
	if len(s.jobs) == 0 {
		return nil
	}
	states := func(of func(planJob) bool) bool { return slices.ContainsFunc(s.jobs, of) }
	environments := states(func(j planJob) bool { return j.name != "" })
	entries := slices.DeleteFunc([]matrixEntry{
		{"environment", "", func(j planJob) string { return j.name }},
		{"terraform", "", func(j planJob) string { return j.version }},
		{"workspace", "", func(j planJob) string {
			if !s.hcp.plans {
				return ""
			}
			return s.hcp.workspaceOf(j.directory)
		}},
		{"workspace", "TF_WORKSPACE", func(j planJob) string { return j.workspace }},
		{"init", "TF_CLI_ARGS_init", func(j planJob) string { return strings.Join(j.init, " ") }},
		{"plan", "TF_CLI_ARGS_plan", func(j planJob) string { return strings.Join(j.plan, " ") }},
	}, func(e matrixEntry) bool { return !states(func(j planJob) bool { return e.value(j) != "" }) })
	var matrix strings.Builder
	matrix.WriteString("    strategy:\n      # A plan that fails leaves the others their figures.\n      fail-fast: false\n      matrix:\n")
	if environments {
		matrix.WriteString("        # The directories terraform runs in, from the repository's root, and the\n        # environments of each. Every one has a job of its own.\n")
	} else {
		matrix.WriteString("        # The directories terraform runs in, from the repository's root. Each has\n        # a job of its own.\n")
	}
	if len(entries) == 0 {
		matrix.WriteString("        directory:\n")
	} else {
		matrix.WriteString("        include:\n")
	}
	for _, job := range s.jobs {
		if len(entries) == 0 {
			matrix.WriteString("          - " + job.directory + "\n")
			continue
		}
		matrix.WriteString("          - directory: " + job.directory + "\n")
		for _, entry := range entries {
			if value := entry.value(job); value != "" {
				if value = yamlText(value); entry.key == "terraform" && value[0] != '"' {
					value = strconv.Quote(value)
				}
				matrix.WriteString("            " + entry.key + ": " + value + "\n")
			}
		}
	}
	matrix.WriteString("    env:\n      TF_DIRECTORY: ${{ matrix.directory }}\n")
	given := false
	for _, entry := range entries {
		if entry.variable == "" {
			continue
		}
		value := "${{ matrix." + entry.key + " }}"
		if entry.variable == initArguments && len(s.missing) > 0 {
			value, given = value+" "+initArgumentsOfRepo, true
		}
		matrix.WriteString("      " + entry.variable + ": " + value + "\n")
	}
	if len(s.missing) > 0 && !given {
		matrix.WriteString("      " + initArguments + ": " + initArgumentsOfRepo + "\n")
	}
	project := "${{ matrix.directory }}"
	if states(func(j planJob) bool { return j.directory == "." }) {
		project = "${{ matrix.directory == '.' && 'root' || matrix.directory }}"
	}
	if environments {
		project += " ${{ matrix.environment }}"
	}
	return []recipeLine{
		{directoryToSet, "the directories of your configurations under matrix"},
		{oneDirectory, ""},
		{planJobTime, strings.ReplaceAll(matrix.String(), "$", "$$")},
		{planInput, "          infrastructure-project: " + strings.ReplaceAll(project, "$", "$$") + "\n"},
		{ingestStage, "          " + planResultInput + "\n"},
		{noAgentReported, "      " + planResultInput + "\n"},
	}
}

// yamlText quotes a value that YAML would take for something other than a text.
func yamlText(value string) string {
	if yamlWord.MatchString(value) || strings.TrimLeft(value, "0123456789._") == "" {
		return strconv.Quote(value)
	}
	return value
}

// environmentLines give the one plan of a recipe the variables of its
// environment. indent is the one of TF_DIRECTORY there.
func environmentLines(variables []string, indent string) []recipeLine {
	var lines strings.Builder
	for _, line := range variables {
		lines.WriteString("\n" + indent + line)
	}
	if lines.Len() == 0 {
		return nil
	}
	return []recipeLine{{statedDirectory, strings.ReplaceAll(lines.String(), "$", "$$")}}
}

// gitlabProjectLines are the lines of the GitLab template that change where it
// makes several plans, each in a job of its own.
func gitlabProjectLines(jobs []planJob) []recipeLine {
	if len(jobs) == 0 {
		return nil
	}
	var matrix strings.Builder
	if !slices.ContainsFunc(jobs, func(j planJob) bool { return len(j.variables()) > 0 }) {
		matrix.WriteString("  # The directories terraform runs in, from the repository's root. Each has a\n  # job of its own, and one note states them all.\n  parallel:\n    matrix:\n      - TF_DIRECTORY:\n")
		for _, job := range jobs {
			matrix.WriteString("          - " + job.directory + "\n")
		}
		return []recipeLine{{gitlabDirectory, ""}, {gitlabPlanJob, matrix.String()}}
	}
	matrix.WriteString("  # The directories terraform runs in, from the repository's root, and the\n  # environments of each. Every one has a job of its own, and one note states\n  # them all.\n  parallel:\n    matrix:\n")
	for _, job := range jobs {
		matrix.WriteString("      - TF_DIRECTORY: " + job.directory + "\n        COSTROID_PROJECT: " + job.project() + "\n")
		for _, line := range job.variables() {
			matrix.WriteString("        " + line + "\n")
		}
	}
	return []recipeLine{{gitlabDirectory, ""}, {gitlabPlanJob, matrix.String()}}
}

// azureProjectLines are those lines of the pipeline for Azure Pipelines.
func azureProjectLines(jobs []planJob) []recipeLine {
	if len(jobs) == 0 {
		return nil
	}
	var matrix strings.Builder
	matrix.WriteString("    # The directories terraform runs in, from the repository's root. Each has a\n    # job of its own, and one comment states them all.\n    strategy:\n      matrix:\n")
	taken := map[string]bool{}
	for _, job := range jobs {
		directory := job.directory
		// The name of a job here holds letters, digits and underscores, starts
		// with a letter and has 100 characters at most.
		project := directory
		if directory == "." {
			project = "root"
		}
		name := notInLegName.ReplaceAllString(project, "_")
		if name[0] == '_' {
			name = "d" + name
		}
		name = name[:min(len(name), 90)]
		for n := 2; taken[strings.ToLower(name)]; n++ {
			name = fmt.Sprintf("%s_%d", name, n)
		}
		taken[strings.ToLower(name)] = true
		fmt.Fprintf(&matrix, "        %s:\n          TF_DIRECTORY: %s\n          COSTROID_PROJECT: %s\n", name, directory, project)
	}
	return []recipeLine{{azureDirectory, ""}, {azurePlanJob, matrix.String()}}
}

// needsOf writes the note of the shipped directory for what init found: a
// directory, several or none.
func (f foundTerraform) needsOf(shipped string) string {
	switch planned, left := f.jobs(); {
	case len(planned) > 1:
		return f.named(projectNeeds(shipped, planned, left))
	case len(planned) == 1 && len(left)+len(planned[0].name) > 0:
		where := "in " + listedJobs(planned) + "."
		if len(left) > 0 {
			where += fmt.Sprintf(" init found %s and wrote one. The %s: %s. %s/infrastructure#several-directories shows how to add one.", countedPlans(planned, left), itOrThey(len(left), "other", "others"), listedJobs(left), cli.Documentation)
		}
		return f.named(ownDirectory.ReplaceAllLiteralString(shipped, where))
	}
	return f.needs(shipped)
}

// projectNeeds writes the note of the shipped directory for a workflow that
// plans several: which ones, and which not.
func projectNeeds(shipped string, planned, left []planJob) string {
	where := fmt.Sprintf("in %s, each in a job of its own, and one comment states them all. To leave one out, take it out of matrix in $1.", listedJobs(planned))
	where += othersFound(planned, left)
	// A name that init quotes can hold a dollar sign.
	where = strings.Replace(strings.ReplaceAll(where, "$", "$$"), "matrix in $$1.", "matrix in $1.", 1)
	return ownDirectory.ReplaceAllString(shipped, where)
}

// countedPlans counts all that init found: directories, or plans where one has
// several environments.
func countedPlans(planned, left []planJob) string {
	all := slices.Concat(planned, left)
	if slices.ContainsFunc(all, func(j planJob) bool { return j.name != "" }) {
		return fmt.Sprintf("%d plans to make", len(all))
	}
	return fmt.Sprintf("%d directories", len(all))
}

// othersFound says which plans a file init wrote does not make: each one of a few,
// and of many the directories it plans nothing of.
func othersFound(planned, left []planJob) string {
	if len(left) == 0 {
		return ""
	}
	said := fmt.Sprintf(" init found %s and wrote %d.", countedPlans(planned, left), len(planned))
	if len(left) <= maxPlanJobs {
		return said + " Add there each other one you want planned: " + listedJobs(left) + "."
	}
	said += " Add there each other one you want planned."
	var none []string
	for _, job := range left {
		if !slices.Contains(none, job.directory) && !slices.ContainsFunc(planned, func(of planJob) bool { return of.directory == job.directory }) {
			none = append(none, job.directory)
		}
	}
	if len(none) > 0 {
		said += " It plans nothing of " + countedDirectories(none) + "."
	}
	return said
}

// listedDirectories writes directories as a sentence names them.
func listedDirectories(directories []string) string {
	names := make([]string, len(directories))
	for i, directory := range directories {
		switch names[i] = directory; {
		case directory == ".":
			names[i] = "the root"
		case !plainDirectory.MatchString(directory):
			names[i] = strconv.Quote(directory)
		}
	}
	last := len(names) - 1
	if last == 0 {
		return names[0]
	}
	return strings.Join(names[:last], ", ") + " and " + names[last]
}

// statedDirectories are the directories of Terraform a file for GitLab or Azure
// Pipelines names, one or several.
func statedDirectories(source []byte) []string {
	var directories []string
	for _, match := range directoryStated.FindAllSubmatch(source, -1) {
		for _, directory := range strings.Split(strings.Trim(string(match[1]), "[]"), ",") {
			directories = append(directories, strings.Trim(directory, ` "'`))
		}
	}
	for _, list := range directoryList.FindAllSubmatch(source, -1) {
		for _, item := range matrixListedItem.FindAllSubmatch(list[1], -1) {
			directories = append(directories, strings.Trim(string(item[1]), `"'`))
		}
	}
	return directories
}

// matrixDirectories are the directories a workflow's matrix names, where its
// plan runs in the one of each job.
func matrixDirectories(source []byte) []string {
	if !fromMatrix.Match(source) {
		return nil
	}
	var directories []string
	for _, match := range matrixDirectory.FindAllSubmatch(source, -1) {
		directories = append(directories, strings.Trim(string(match[1]), `"'`))
	}
	for _, list := range matrixList.FindAllSubmatch(source, -1) {
		for _, item := range matrixListedItem.FindAllSubmatch(list[1], -1) {
			directories = append(directories, strings.Trim(string(item[1]), `"'`))
		}
	}
	return directories
}
