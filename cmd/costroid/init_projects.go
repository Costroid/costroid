package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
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
	oneDirectory     = regexp.MustCompile(`(?m)^()env:\n  # The directory terraform runs in, from the repository's root\..*\n(?:  #.*\n)*  TF_DIRECTORY: .*\n\n`)
	directoryToSet   = regexp.MustCompile(`TF_DIRECTORY to the directory of your configuration`)
	planJobTime      = regexp.MustCompile(`(?m)^(  plan:\n(?:    .*\n)*?    timeout-minutes: [0-9]+\n)`)
	planInput        = regexp.MustCompile(`(?m)^( +infrastructure-plan: .*\n)`)
	ingestStage      = regexp.MustCompile(`(?m)^( +stage: ingest\n)`)
	noAgentReported  = regexp.MustCompile(`(?m)^( +agent-result: none\n)`)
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

// projects are the directories a workflow plans side by side, and left the ones
// it does not. There are none for one directory, which the recipe plans as it
// is shipped, and for a repository of Terragrunt.
func (f foundTerraform) projects() (planned, left []string) {
	if f.terragrunt || len(f.directories) < 2 {
		return nil, nil
	}
	for _, directory := range f.directories {
		if nameable(directory) && len(planned) < maxPlanJobs {
			planned = append(planned, directory)
		} else {
			left = append(left, directory)
		}
	}
	if len(planned) < 2 {
		return nil, nil
	}
	return planned, left
}

// projectLines are the lines of the recipe that change where it plans several
// directories: a job for each, and one report that reads them all.
func (s terraformSettings) projectLines() []recipeLine {
	if len(s.projects) == 0 {
		return nil
	}
	var matrix strings.Builder
	matrix.WriteString("    strategy:\n      # A plan that fails leaves the others their figures.\n      fail-fast: false\n      matrix:\n")
	matrix.WriteString("        # The directories terraform runs in, from the repository's root. Each has\n        # a job of its own.\n")
	if s.versions == nil && !s.hcp.plans {
		matrix.WriteString("        directory:\n")
		for _, directory := range s.projects {
			matrix.WriteString("          - " + directory + "\n")
		}
	} else {
		matrix.WriteString("        include:\n")
		for i, directory := range s.projects {
			matrix.WriteString("          - directory: " + directory + "\n")
			if s.versions != nil {
				fmt.Fprintf(&matrix, "            terraform: %q\n", s.versions[i])
			}
			if s.hcp.plans {
				matrix.WriteString("            workspace: " + s.hcp.workspaceOf(directory) + "\n")
			}
		}
	}
	matrix.WriteString("    env:\n      TF_DIRECTORY: ${{ matrix.directory }}\n")
	project := "matrix.directory"
	if slices.Contains(s.projects, ".") {
		project = "matrix.directory == '.' && 'root' || matrix.directory"
	}
	return []recipeLine{
		{directoryToSet, "the directories of your configurations under matrix"},
		{oneDirectory, ""},
		{planJobTime, matrix.String()},
		{planInput, "          infrastructure-project: ${{ " + project + " }}\n"},
		{ingestStage, "          " + planResultInput + "\n"},
		{noAgentReported, "      " + planResultInput + "\n"},
	}
}

// gitlabProjectLines are the lines of the GitLab template that change where it
// plans several directories, each in a job of its own.
func gitlabProjectLines(projects []string) []recipeLine {
	if len(projects) == 0 {
		return nil
	}
	var matrix strings.Builder
	matrix.WriteString("  # The directories terraform runs in, from the repository's root. Each has a\n  # job of its own, and one note states them all.\n  parallel:\n    matrix:\n      - TF_DIRECTORY:\n")
	for _, directory := range projects {
		matrix.WriteString("          - " + directory + "\n")
	}
	return []recipeLine{{gitlabDirectory, ""}, {gitlabPlanJob, matrix.String()}}
}

// azureProjectLines are those lines of the pipeline for Azure Pipelines.
func azureProjectLines(projects []string) []recipeLine {
	if len(projects) == 0 {
		return nil
	}
	var matrix strings.Builder
	matrix.WriteString("    # The directories terraform runs in, from the repository's root. Each has a\n    # job of its own, and one comment states them all.\n    strategy:\n      matrix:\n")
	taken := map[string]bool{}
	for _, directory := range projects {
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
	if planned, left := f.projects(); len(planned) > 0 {
		return f.named(projectNeeds(shipped, planned, left))
	}
	return f.needs(shipped)
}

// projectNeeds writes the note of the shipped directory for a workflow that
// plans several: which ones, and which not.
func projectNeeds(shipped string, planned, left []string) string {
	where := fmt.Sprintf("in %s, each in a job of its own, and one comment states them all. To leave one out, take it out of matrix in $1.", listedDirectories(planned))
	if len(left) > 0 {
		where += fmt.Sprintf(" init found %d directories and wrote %d. Add there each other one you want planned: %s.", len(planned)+len(left), len(planned), listedDirectories(left))
	}
	// A name that init quotes can hold a dollar sign.
	where = strings.Replace(strings.ReplaceAll(where, "$", "$$"), "matrix in $$1.", "matrix in $1.", 1)
	return ownDirectory.ReplaceAllString(shipped, where)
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
