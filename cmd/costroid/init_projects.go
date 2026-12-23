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
	fromMatrix       = regexp.MustCompile(`(?m)^ +TF_DIRECTORY: \$\{\{ *matrix\.directory *\}\} *$`)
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
	if s.versions == nil {
		matrix.WriteString("        directory:\n")
		for _, directory := range s.projects {
			matrix.WriteString("          - " + directory + "\n")
		}
	} else {
		matrix.WriteString("        include:\n")
		for i, directory := range s.projects {
			fmt.Fprintf(&matrix, "          - directory: %s\n            terraform: %q\n", directory, s.versions[i])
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

// projectNeeds writes the note of the shipped directory for a workflow that
// plans several: which ones, and which not.
func projectNeeds(shipped string, planned, left []string) string {
	where := fmt.Sprintf("in %s, each in a job of its own, and one comment states them all. To leave one out, take it out of matrix in the workflow.", listedDirectories(planned))
	if len(left) > 0 {
		where += fmt.Sprintf(" init found %d directories and wrote %d. Add there each other one you want planned: %s.", len(planned)+len(left), len(planned), listedDirectories(left))
	}
	return ownDirectory.ReplaceAllLiteralString(shipped, where)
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
