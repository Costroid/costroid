package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
)

// maxPlanJobs is how many plans a run makes, each in a job of its own. Where a
// repository has more, a first job lists the ones the change reaches.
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

// ofEnvironment are the lines that give a plan its environment.
var ofEnvironment = []matrixEntry{
	{"environment", "", func(j planJob) string { return j.name }},
	{"workspace", "TF_WORKSPACE", func(j planJob) string { return j.workspace }},
	{"init", "TF_CLI_ARGS_init", func(j planJob) string { return strings.Join(j.init, " ") }},
	{"plan", "TF_CLI_ARGS_plan", func(j planJob) string { return strings.Join(j.plan, " ") }},
}

// statedEntries are the ones that at least one of the plans has.
func statedEntries(jobs []planJob, entries []matrixEntry) []matrixEntry {
	return slices.DeleteFunc(slices.Clone(entries), func(e matrixEntry) bool {
		return !slices.ContainsFunc(jobs, func(j planJob) bool { return e.value(j) != "" })
	})
}

// projectLines are the lines of the recipe that change where it makes several
// plans: a job for each, and one report that reads them all.
func (s terraformSettings) projectLines() []recipeLine {
	if len(s.jobs) == 0 {
		return nil
	}
	states := func(of func(planJob) bool) bool { return slices.ContainsFunc(s.jobs, of) }
	environments := states(func(j planJob) bool { return j.name != "" })
	entries := statedEntries(s.jobs, slices.Insert(slices.Clone(ofEnvironment), 1,
		matrixEntry{"terraform", "", func(j planJob) string { return j.version }},
		matrixEntry{"workspace", "", func(j planJob) string {
			if !s.hcp.plans {
				return ""
			}
			return s.hcp.workspaceOf(j.directory)
		}}))
	var matrix strings.Builder
	matrix.WriteString("    strategy:\n      # A plan that fails leaves the others their figures.\n      fail-fast: false\n      matrix:\n")
	list := entriesOf(s.jobs, entries)
	if s.listed() {
		matrix.WriteString("        include: ${{ fromJSON(needs.changed.outputs.plans) }}\n")
	} else if environments {
		matrix.WriteString("        # The directories terraform runs in, from the repository's root, and the\n        # environments of each. Every one has a job of its own.\n")
	} else {
		matrix.WriteString("        # The directories terraform runs in, from the repository's root. Each has\n        # a job of its own.\n")
	}
	switch {
	case s.listed():
	case len(entries) == 0:
		matrix.WriteString("        directory:\n" + strings.ReplaceAll(listLines(list, 10), "- directory: ", "- "))
	default:
		matrix.WriteString("        include:\n" + listLines(list, 10))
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
	result, where, plans := planResultInput, "matrix", ""
	if s.listed() {
		result, where = planResultInput[:len("plan-result: ")]+changedResult, "PLANS"
		plans = "env:\n" + strings.ReplaceAll(listedPlansNote, "\n#", "\n  #") + "  PLANS: |\n" + listLines(list, 4) + "\n"
	}
	return []recipeLine{
		{directoryToSet, "the directories of your configurations under " + where},
		{oneDirectory, plans},
		{planJobTime, strings.ReplaceAll(matrix.String(), "$", "$$")},
		{planInput, "          infrastructure-project: " + strings.ReplaceAll(project, "$", "$$") + "\n"},
		{ingestStage, "          " + strings.ReplaceAll(result, "$", "$$") + "\n"},
		{noAgentReported, "      " + strings.ReplaceAll(result, "$", "$$") + "\n"},
	}
}

// entriesOf writes the plans as entries of a list, a line each for the
// directory and for what else a plan has.
func entriesOf(jobs []planJob, entries []matrixEntry) []string {
	var lines []string
	for _, job := range jobs {
		lines = append(lines, "- directory: "+job.directory)
		for _, entry := range entries {
			if value := entry.value(job); value != "" {
				if value = yamlText(value); entry.key == "terraform" && value[0] != '"' {
					value = strconv.Quote(value)
				}
				lines = append(lines, "  "+entry.key+": "+value)
			}
		}
	}
	return lines
}

func listLines(lines []string, by int) string {
	var text strings.Builder
	for _, line := range lines {
		text.WriteString(strings.Repeat(" ", by) + line + "\n")
	}
	return text.String()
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
func gitlabProjectLines(s terraformSettings, template string) []recipeLine {
	jobs := s.jobs
	if len(jobs) == 0 {
		return nil
	}
	if s.listed() {
		return gitlabChangedLines(jobs, s.beside, template)
	}
	var matrix strings.Builder
	if !slices.ContainsFunc(jobs, func(j planJob) bool { return len(j.variables()) > 0 }) {
		matrix.WriteString("  # The directories terraform runs in, from the repository's root. Each has a\n  # job of its own, and one note states them all.\n  parallel:\n    matrix:\n      - TF_DIRECTORY:\n")
		for _, job := range jobs {
			matrix.WriteString("          - " + job.directory + "\n")
		}
		return []recipeLine{{gitlabDirectory, ""}, {gitlabPlanJob, matrix.String()}}
	}
	var list []string
	for _, job := range jobs {
		list = append(list, "- TF_DIRECTORY: "+job.directory, "  COSTROID_PROJECT: "+job.project())
		for _, line := range job.variables() {
			list = append(list, "  "+line)
		}
	}
	matrix.WriteString("  # The directories terraform runs in, from the repository's root, and the\n  # environments of each. Every one has a job of its own, and one note states\n  # them all.\n  parallel:\n    matrix:\n" + listLines(list, 6))
	return []recipeLine{{gitlabDirectory, ""}, {gitlabPlanJob, matrix.String()}}
}

// azureProjectLines are those lines of the pipeline for Azure Pipelines.
func azureProjectLines(jobs []planJob) []recipeLine {
	if len(jobs) == 0 {
		return nil
	}
	var matrix strings.Builder
	what := "    # The directories terraform runs in, from the repository's root. Each has a\n    # job of its own, and one comment states them all.\n"
	if slices.ContainsFunc(jobs, func(j planJob) bool { return j.name != "" }) {
		what = "    # The directories terraform runs in, from the repository's root, and the\n    # environments of each. Every one has a job of its own, and one comment\n    # states them all.\n"
	}
	matrix.WriteString(what + "    strategy:\n      matrix:\n")
	taken := map[string]bool{}
	for _, job := range jobs {
		// The name of a job here holds letters, digits and underscores, starts
		// with a letter and has 100 characters at most.
		project := job.project()
		name := notInLegName.ReplaceAllString(project, "_")
		if name[0] == '_' {
			name = "d" + name
		}
		name = name[:min(len(name), 90)]
		for n := 2; taken[strings.ToLower(name)]; n++ {
			name = fmt.Sprintf("%s_%d", name, n)
		}
		taken[strings.ToLower(name)] = true
		fmt.Fprintf(&matrix, "        %s:\n          TF_DIRECTORY: %s\n          COSTROID_PROJECT: %s\n", name, job.directory, project)
		for _, line := range inCapitals(job.variables()) {
			matrix.WriteString("          " + line + "\n")
		}
	}
	return []recipeLine{{azureDirectory, ""}, {azurePlanJob, matrix.String()}}
}

// needsOf writes the note of the shipped directory for what init found: a
// directory, several or none.
func (f foundTerraform) needsOf(shipped string) string {
	switch planned, left := f.jobs(); {
	case len(planned) > 1:
		return f.named(projectNeeds(shipped, planned, left, f.host, f.beside))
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
// plans several: which ones, and which not. Where a cluster is checked beside
// them, they stand in a list, as more than a run makes do.
func projectNeeds(shipped string, planned, left []planJob, host string, beside bool) string {
	name := "PLANS"
	if host == gitlabHost {
		name = "COSTROID_PLANS"
	}
	list, each := map[bool]string{false: "matrix", true: name}[beside && host != azureHost], "each in a job of its own, and one comment states them all"
	if len(planned) > maxPlanJobs {
		request := "pull request"
		if list = name; host == gitlabHost {
			request = "merge request"
		}
		each = fmt.Sprintf("and a %s runs those of the %d plans that it changes: ten at most, production first, each in a job of its own. One comment states them all", request, len(planned))
	}
	where := fmt.Sprintf("in %s, %s. To leave one out, take it out of %s in $1.", listedJobs(planned), each, list)
	where += othersFound(planned, left)
	// A name that init quotes can hold a dollar sign.
	where = strings.Replace(strings.ReplaceAll(where, "$", "$$"), list+" in $$1.", list+" in $1.", 1)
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
	return listDirectories(source)
}

// listDirectories are the directories the entries of a list name, each once.
func listDirectories(source []byte) []string {
	var directories []string
	for _, match := range matrixDirectory.FindAllSubmatch(source, -1) {
		if directory := strings.Trim(string(match[1]), `"'`); !slices.Contains(directories, directory) {
			directories = append(directories, directory)
		}
	}
	for _, list := range matrixList.FindAllSubmatch(source, -1) {
		for _, item := range matrixListedItem.FindAllSubmatch(list[1], -1) {
			directories = append(directories, strings.Trim(string(item[1]), `"'`))
		}
	}
	return directories
}
