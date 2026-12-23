package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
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

// readListedPlans reads the list, and refuses an entry that names no
// directory of the repository.
func readListedPlans(data []byte) ([]listedPlan, error) {
	var plans []listedPlan
	if err := yaml.Unmarshal(data, &plans); err != nil {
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
	if data, err = readNamed(*files, stdin); err != nil {
		return err
	}
	changed := plansChanged(".", plans, namedFiles(string(data)), stderr)
	made := changed[:min(len(changed), maxPlanJobs)]
	switch left := changed[len(made):]; {
	case len(changed) == 0:
		cli.Say(stderr, "costroid: the change reaches none of the %d plans\n", len(plans))
		if *out != "" {
			err = sayNothingToPrice(focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonNoProject), flags, stderr)
		}
	case len(left) > 0:
		cli.Say(stderr, "costroid: the change reaches %d of the %d plans, and a run makes %d. It makes %s, and not %s\n", len(changed), len(plans), maxPlanJobs, projectsOf(made), projectsOf(left))
		names := make([]string, len(left))
		for i, p := range left {
			names[i] = focusfile.ProjectName(p.project())
		}
		err = leave(focusfile.PastMost(focusfile.DefaultSource, names))
	default:
		cli.Say(stderr, "costroid: the change reaches %d of the %d plans: %s\n", len(changed), len(plans), projectsOf(made))
		if *out != "" {
			// A plan alone is still one of many, so the comment names it.
			note := focusfile.LeftOut(focusfile.DefaultSource, nil, 0)
			note.Directory = true
			err = addEstimate(flags, nil, &note, stderr)
		}
	}
	if err == nil && *variables != "" {
		err = writePlanVariables(*variables, made)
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
// production first.
func plansChanged(root string, plans []listedPlan, files []string, stderr io.Writer) []listedPlan {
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
	var changed []listedPlan
	for i, p := range plans {
		directory := p.directory()
		if !slices.ContainsFunc(files, func(file string) bool {
			given := arguments[file]
			return slices.Contains(given, i) || given == nil && ownFile(file, directory, directories) || slices.ContainsFunc(reads[directory], func(read string) bool { return under(file, read) || under(read, file) })
		}) {
			continue
		}
		if gone[directory] {
			cli.Say(stderr, "costroid: %s holds no Terraform any more, so it is not planned: take it out of the list\n", directory)
			continue
		}
		changed = append(changed, p)
	}
	slices.SortStableFunc(changed, func(a, b listedPlan) int { return productionFirst(a.name(), b.name()) })
	return changed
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
// the job of that number runs to get the plan's variables.
func writePlanVariables(directory string, plans []listedPlan) error {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	for i, p := range plans {
		var lines strings.Builder
		names := make([]string, 0, len(p))
		for name := range p {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			fmt.Fprintf(&lines, "export %s='%s'\n", name, strings.ReplaceAll(p[name], "'", `'\''`))
		}
		if err := replaceFile(filepath.Join(directory, fmt.Sprintf("%d.sh", i+1)), []byte(lines.String())); err != nil {
			return err
		}
	}
	return nil
}
