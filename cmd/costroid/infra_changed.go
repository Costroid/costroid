package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/tffiles"
)

// listedPlan is an entry of the list infra changed reads: what a job of the
// workflow is given, by name, as an entry of its matrix would state it.
type listedPlan map[string]string

// directory is where the plan runs. GitHub's workflow names it directory, and
// GitLab's by the variable of its job.
func (p listedPlan) directory() string {
	return path.Clean(cmp.Or(p["directory"], p["TF_DIRECTORY"]))
}

// project is the name the comment gives the plan, as the job that makes it
// states it.
func (p listedPlan) project() string {
	if name := p["COSTROID_PROJECT"]; name != "" {
		return name
	}
	name := p.directory()
	if name == "." {
		name = "root"
	}
	return strings.TrimSpace(name + " " + cmp.Or(p["environment"], p["TF_WORKSPACE"]))
}

// name is the project as a path, whose parts say which environment it is.
func (p listedPlan) name() string { return strings.ReplaceAll(p.project(), " ", "/") }

// files are the ones its arguments name, by their paths from the root.
func (p listedPlan) files(root string) []string {
	var files []string
	for _, value := range p {
		for _, word := range strings.Fields(value) {
			word = strings.Trim(word[strings.LastIndex(word, "=")+1:], `"'`)
			file := path.Join(p.directory(), word)
			if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(file))); word != "" && err == nil && info.Mode().IsRegular() {
				files = append(files, file)
			}
		}
	}
	return files
}

// pipelineMatrix is the part of a file for Azure Pipelines that lists its plans.
type pipelineMatrix struct {
	Jobs []struct {
		Strategy struct {
			Matrix yaml.Node `yaml:"matrix"`
		} `yaml:"strategy"`
	} `yaml:"jobs"`
}

// plans are the entries of the matrixes, in their order.
func (m pipelineMatrix) plans() ([]listedPlan, error) {
	var plans []listedPlan
	for _, job := range m.Jobs {
		for i := 1; i < len(job.Strategy.Matrix.Content); i += 2 {
			var plan listedPlan
			if err := job.Strategy.Matrix.Content[i].Decode(&plan); err != nil {
				return nil, err
			}
			plans = append(plans, plan)
		}
	}
	return plans, nil
}

// fixedPlans says whether the list is the matrix of a file for Azure Pipelines.
func fixedPlans(data []byte) bool {
	var pipeline pipelineMatrix
	return yaml.Unmarshal(data, &pipeline) == nil && len(pipeline.Jobs) > 0
}

// readListedPlans reads the list, and refuses an entry that names no
// directory of the repository. A file for Azure Pipelines holds its list as the
// matrix of a job.
func readListedPlans(data []byte) ([]listedPlan, error) {
	var plans []listedPlan
	var pipeline pipelineMatrix
	if yaml.Unmarshal(data, &pipeline) == nil && len(pipeline.Jobs) > 0 {
		var err error
		if plans, err = pipeline.plans(); err != nil {
			return nil, fmt.Errorf("the matrix of the pipeline is not one of entries that each hold names and texts: %w", err)
		}
	} else if err := yaml.Unmarshal(data, &plans); err != nil {
		return nil, fmt.Errorf("the list of plans is not one of entries that each hold names and texts: %w", err)
	}
	if len(plans) == 0 {
		return nil, errors.New("the list of plans is empty")
	}
	for i, p := range plans {
		if p["directory"] == "" && p["TF_DIRECTORY"] == "" || !filepath.IsLocal(filepath.FromSlash(p.directory())) {
			return nil, fmt.Errorf("plan %d of the list names no directory of the repository: write its path from the root as directory, or as TF_DIRECTORY", i+1)
		}
		for name := range p {
			if !variableName.MatchString(name) {
				return nil, fmt.Errorf("plan %d of the list holds the name %q: take letters, digits and underscores", i+1, name)
			}
		}
	}
	return plans, nil
}

// infraChanged names the plans of a list that a change reaches.
func infraChanged(args []string, stdin io.Reader, stdout, stderr io.Writer) (failed error) {
	set := flag.NewFlagSet("infra changed", flag.ContinueOnError)
	list := set.String("plans", "", "")
	files := set.String("files", "", "")
	out := set.String("out", "", "")
	variables := set.String("variables", "", "")
	deployments := set.String("deployments", "", "")
	workflow := set.String("workflow", "", "")
	most := set.Int("most", maxPlanJobs, "")
	if err := parseFlags(set, args, infraUsage, stdout, stderr); err != nil {
		return err
	}
	mistaken := func(err error) error { return cli.Mistaken("infra", err) }
	switch {
	case set.NArg() > 0:
		return mistaken(fmt.Errorf("infra changed takes no arguments, and was given %q: name the list of plans with --plans", set.Arg(0)))
	case *list == "" || *files == "":
		return mistaken(errors.New("infra changed needs --plans, the list of plans, and --files, the files of the change"))
	case *list == "-" && *files == "-":
		return mistaken(errors.New("--plans and --files both read stdin: give one of them a file"))
	case *most < 1:
		return mistaken(fmt.Errorf("--most is how many plans a run makes, so it is 1 or more, and not %d", *most))
	case *deployments != "" && *variables == "":
		return mistaken(errors.New("--deployments needs --variables, the directory where changed says that the change reaches them"))
	}
	flags := ingestRunFlags{out: *out, estimate: estimateFlags{source: focusfile.DefaultSource, alone: true, directory: true}}
	leave := func(note focusfile.EstimateNote) error {
		if *out == "" {
			return nil
		}
		return noteNotEstimated(flags, note, stderr)
	}
	defer func() {
		if failed != nil {
			failed = errors.Join(failed, leave(focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonPlanFailed)))
		}
	}()
	data, err := readNamed(*list, stdin)
	if err != nil {
		return err
	}
	plans, err := readListedPlans(data)
	if err != nil {
		return err
	}
	touched, err := readNamed(*files, stdin)
	if err != nil {
		return err
	}
	names := namedFiles(string(touched))
	// The workflow and costroid.yml say what is read and how, so a change to one
	// of them reaches everything, as in the pull request that adds them.
	everything := *workflow != "" && (slices.Contains(names, path.Clean(*workflow)) || slices.Contains(names, configFile))
	reached, rest := plansChanged(".", plans, names, everything, stderr)
	// A pipeline's matrix stands before its first job runs, so where one of its
	// plans is reached, all of them run.
	if fixedPlans(data) && len(reached) > 0 {
		reached, rest, *most = plans, 0, len(plans)
	}
	made := reached[:min(len(reached), *most)]
	unchanged := focusfile.Unchanged{Plans: rest}
	clusters := false
	if *deployments != "" {
		lines, err := os.ReadFile(*deployments)
		if err != nil {
			return err
		}
		if commands := commandsOf(string(lines)); len(commands) > 0 {
			clusters = everything || deploymentsChanged(".", plans, commands, names)
			unchanged.Kubernetes = !clusters
			cli.Say(stderr, "costroid: the change %s the Kubernetes deployments\n", map[bool]string{true: "reaches", false: "does not reach"}[clusters])
		}
	}
	noted := func(note focusfile.EstimateNote) focusfile.EstimateNote {
		if unchanged != (focusfile.Unchanged{}) {
			note.Unchanged = &unchanged
		}
		return note
	}
	switch left := reached[len(made):]; {
	case len(reached) == 0:
		cli.Say(stderr, "costroid: the change reaches none of the %d plans\n", len(plans))
		if *out != "" {
			err = sayNothingToPrice(noted(focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonNoProject)), flags, stderr)
		}
	case len(left) > 0:
		cli.Say(stderr, "costroid: the change reaches %d of the %d plans, and a run makes %d. It makes %s, and not %s\n", len(reached), len(plans), *most, projectsOf(made), projectsOf(left))
		projects := make([]string, len(left))
		for i, p := range left {
			projects[i] = focusfile.ProjectName(p.project())
		}
		err = leave(noted(focusfile.PastMost(focusfile.DefaultSource, projects)))
	default:
		cli.Say(stderr, "costroid: the change reaches %d of the %d plans: %s\n", len(reached), len(plans), projectsOf(made))
		if *out != "" {
			// A plan alone is still one of many, so the comment names it.
			note := noted(focusfile.LeftOut(focusfile.DefaultSource, nil, 0))
			note.Directory = true
			err = addEstimate(flags, nil, &note, stderr)
		}
	}
	if err == nil && *variables != "" {
		err = writePlanVariables(*variables, made)
		if err == nil && clusters {
			err = replaceFile(filepath.Join(*variables, "kubernetes.sh"), []byte("# The change reaches the Kubernetes deployments.\n"))
		}
	}
	if err != nil {
		return err
	}
	if made == nil {
		made = []listedPlan{}
	}
	return json.NewEncoder(stdout).Encode(made)
}

// namedFiles reads the names git diff --name-only prints, with -z or without.
func namedFiles(text string) []string {
	end := "\n"
	if strings.Contains(text, "\x00") {
		end = "\x00"
	}
	return slices.DeleteFunc(strings.Split(text, end), func(name string) bool { return name == "" })
}

// plansChanged are the plans of a list that read one of the files, those of
// production first, or all of them where everything counts as changed. rest
// counts the others that there still are.
func plansChanged(root string, plans []listedPlan, files []string, everything bool, stderr io.Writer) (changed []listedPlan, rest int) {
	// arguments are the files that some plan is given, each with the plans that
	// are. Another environment's file in a directory is no file of this one's.
	arguments := map[string][]int{}
	var directories []string
	for i, p := range plans {
		for _, file := range p.files(root) {
			arguments[file] = append(arguments[file], i)
		}
		if !slices.Contains(directories, p.directory()) {
			directories = append(directories, p.directory())
		}
	}
	reads := map[string][]string{}
	gone := map[string]bool{}
	for _, directory := range directories {
		at := filepath.Join(root, filepath.FromSlash(directory))
		if gone[directory] = !tffiles.Holds(at); gone[directory] {
			continue
		}
		paths, whole := tffiles.Reads(root, at)
		if !whole {
			cli.Say(stderr, "costroid: not every file that %s reads could be read, so each change counts as one of it\n", directory)
			paths = []string{"."}
		}
		reads[directory] = paths
	}
	for i, p := range plans {
		directory := p.directory()
		if !everything && !slices.ContainsFunc(files, func(file string) bool {
			given := arguments[file]
			return slices.Contains(given, i) || given == nil && ownFile(file, directory, directories) || slices.ContainsFunc(reads[directory], func(read string) bool { return under(file, read) || under(read, file) })
		}) {
			if !gone[directory] {
				rest++
			}
			continue
		}
		if gone[directory] {
			cli.Say(stderr, "costroid: %s holds no Terraform any more, so it is not planned: take it out of the list\n", directory)
			continue
		}
		changed = append(changed, p)
	}
	slices.SortStableFunc(changed, func(a, b listedPlan) int { return productionFirst(a.name(), b.name()) })
	return changed, rest
}

// commandsOf are the commands of the deployments, a line for each: the name the
// comment gives it, then the command. A line that starts with # is left out.
func commandsOf(lines string) []string {
	var commands []string
	for line := range strings.Lines(lines) {
		if name, command, _ := strings.Cut(strings.TrimSpace(line), " "); name != "" && !strings.HasPrefix(name, "#") {
			commands = append(commands, command)
		}
	}
	return commands
}

var (
	// hostDirectories hold what the host of the repository reads.
	hostDirectories = []string{".github", ".gitlab", ".azuredevops"}
	// ofTerraform is a file that Terraform or Terragrunt alone reads.
	ofTerraform = regexp.MustCompile(`\.(tf|tofu|hcl|tfvars|tftest)(\.json)?$`)
	// ofManifests is one that a manifest, or the values of a chart, may be.
	ofManifests = regexp.MustCompile(`\.(ya?ml|gotmpl)$`)
)

// deploymentsChanged says whether one of the files may change what the commands
// print. A command can read any file of the repository, and init does not know
// which, so a file counts unless it is the host's, Terraform's own, or one of a
// plan's directory that is no manifest and belongs to no chart or overlay there.
func deploymentsChanged(root string, plans []listedPlan, commands, files []string) bool {
	named := map[string]bool{}
	for _, command := range commands {
		for _, word := range strings.FieldsFunc(command, func(r rune) bool { return strings.ContainsRune(" \t=,\"'()", r) }) {
			if word = path.Clean(word); filepath.IsLocal(filepath.FromSlash(word)) && word != "." {
				named[word] = true
			}
		}
	}
	return slices.ContainsFunc(files, func(file string) bool {
		for directory := file; directory != "." && directory != "/"; directory = path.Dir(directory) {
			if named[directory] {
				return true
			}
		}
		first, _, _ := strings.Cut(file, "/")
		switch {
		case slices.Contains(hostDirectories, first) || ofTerraform.MatchString(file):
			return false
		case ofManifests.MatchString(file):
			return true
		}
		return !slices.ContainsFunc(plans, func(p listedPlan) bool { return planAlone(root, file, p.directory()) })
	})
}

// planAlone says whether a file lies in a plan's directory and in no chart or
// overlay there. The files of a plan at the root are those at the root itself.
func planAlone(root, file, directory string) bool {
	if directory == "." {
		return !strings.Contains(file, "/")
	}
	if !under(file, directory) {
		return false
	}
	for at := path.Dir(file); under(at, directory); at = path.Dir(at) {
		for _, name := range []string{"Chart.yaml", "kustomization.yaml", "kustomization.yml", "Kustomization"} {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(at), name)); err == nil {
				return false
			}
		}
	}
	return true
}

// ownFile says whether a file is of the directory, and not of another plan's
// directory in it or of a hidden one.
func ownFile(file, directory string, directories []string) bool {
	if !under(file, directory) || slices.ContainsFunc(directories, func(other string) bool {
		return other != directory && under(other, directory) && under(file, other)
	}) {
		return false
	}
	within := path.Dir(strings.TrimPrefix(file, directory+"/"))
	return within == "." || !strings.HasPrefix(within, ".") && !strings.Contains(within, "/.")
}

// under says whether a path is the directory or lies in it.
func under(file, directory string) bool {
	return directory == "." || file == directory || strings.HasPrefix(file, directory+"/")
}

func projectsOf(plans []listedPlan) string {
	names := make([]string, len(plans))
	for i, p := range plans {
		names[i] = p.project()
	}
	return joinNames(names)
}

// writePlanVariables writes a file for each plan, numbered from one, with what
// the job of that number runs to get the plan's variables. Each states the
// directory and the name the comment gives the plan, also where the list leaves
// them to other words.
func writePlanVariables(directory string, plans []listedPlan) error {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	for i, p := range plans {
		var lines strings.Builder
		all := maps.Clone(p)
		all["TF_DIRECTORY"], all["COSTROID_PROJECT"] = p.directory(), p.project()
		for _, name := range slices.Sorted(maps.Keys(all)) {
			fmt.Fprintf(&lines, "export %s='%s'\n", name, strings.ReplaceAll(all[name], "'", `'\''`))
		}
		if err := replaceFile(filepath.Join(directory, fmt.Sprintf("%d.sh", i+1)), []byte(lines.String())); err != nil {
			return err
		}
	}
	return nil
}
