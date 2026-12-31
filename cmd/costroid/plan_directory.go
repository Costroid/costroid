package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/estimate"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
)

// plannedProject is a project of a directory of plans. Its file is empty where
// the run that planned it says that it has no plan, and reason then says why.
type plannedProject struct {
	name, file, reason string
}

// reasonFile stands in the place of a project's plan.json where a run made none.
// It holds a reason of the closed list, as --unavailable takes one.
const reasonFile = "plan.reason"

// usage is the usage file of the project's estimate: the one given, or the one
// at the working directory, or else the one in the project's own directory
// there. The name of a project ends with its environment, if it has one. It is
// empty where usageFile is to look.
func (p plannedProject) usage(given string) string {
	if given != "" {
		return given
	}
	if _, err := os.Stat(defaultUsageFile); err == nil {
		return ""
	}
	of := []string{p.name}
	if space := strings.LastIndex(p.name, " "); space > 0 {
		of = append(of, p.name[:space])
	}
	for _, directory := range of {
		own := filepath.Join(filepath.FromSlash(directory), defaultUsageFile)
		if _, err := os.Stat(own); err == nil && filepath.IsLocal(own) {
			return own
		}
	}
	return ""
}

// plansFound is a directory of plans, one for each project, as
// `terragrunt run --all --json-out-dir` leaves it.
type plansFound struct {
	projects []plannedProject
	// reported says that the directory holds the report of the run, so one with
	// no plan is of a run that had none to make.
	reported bool
}

// unitRun is what Terragrunt's run report says of a unit.
type unitRun struct{ Name, Result string }

// planned says that the unit has a plan, or needs none.
func (u unitRun) planned() bool { return u.Result == "succeeded" || u.Result == "excluded" }

// readPlanDirectory finds the plans under a directory. A project has the name
// of the directory its plan.json or tfplan.json lies in, and of the file's own
// path for another name. One with a reasonFile and no plan has none.
func readPlanDirectory(root string) (plansFound, error) {
	var found plansFound
	files, reasons, runs := map[string]string{}, map[string]string{}, []unitRun(nil)
	err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() || filepath.Ext(file) != ".json" && entry.Name() != reasonFile {
			return err
		}
		within, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		if entry.Name() == reasonFile {
			name := projectOf(path.Join(path.Dir(filepath.ToSlash(within)), "plan.json"))
			reasons[name], err = readReason(file)
			return err
		}
		if units, ok, err := readRunReport(file); err != nil {
			return err
		} else if ok {
			found.reported, runs = true, append(runs, units...)
			return nil
		}
		name := projectOf(filepath.ToSlash(within))
		if of := ofUnit(name); files[of] == "" {
			name = of
		}
		files[name] = file
		return nil
	})
	if err != nil {
		return plansFound{}, err
	}
	for _, unit := range runs {
		if name := projectOf(unit.Name + "/plan.json"); !unit.planned() && files[name] == "" {
			files[name] = ""
		}
	}
	for name := range reasons {
		files[name] = cmp.Or(files[name], "")
	}
	for name, file := range files {
		found.projects = append(found.projects, plannedProject{name, file, cmp.Or(reasons[name], focusfile.ReasonPlanFailed)})
	}
	slices.SortFunc(found.projects, func(a, b plannedProject) int { return cmp.Compare(a.name, b.name) })
	return found, nil
}

// readReason reads why a project has no plan.
func readReason(file string) (string, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	reason := strings.TrimSpace(string(data))
	if !(focusfile.EstimateNote{Reason: reason}).Failed() {
		return "", fmt.Errorf("%s holds %q, which is no reason this release knows for a plan that is missing", file, reason)
	}
	return reason, nil
}

// projectOf names the project of a plan by its path in the directory.
func projectOf(file string) string {
	if base := path.Base(file); base != "plan.json" && base != "tfplan.json" {
		return strings.TrimSuffix(file, ".json")
	}
	if directory := path.Dir(file); directory != "." {
		return directory
	}
	return "root"
}

// ofUnit is the name without the reference Terragrunt planned the unit at,
// which stands in front of it as @HEAD does.
func ofUnit(name string) string {
	if !strings.HasPrefix(name, "@") {
		return name
	}
	_, unit, _ := strings.Cut(name, "/")
	return cmp.Or(unit, "root")
}

// readRunReport reads a file that holds a list, as Terragrunt's run report does
// and no plan. It answers false for any other file.
func readRunReport(file string) ([]unitRun, bool, error) {
	data, err := os.ReadFile(file)
	if err != nil || !bytes.HasPrefix(bytes.TrimSpace(data), []byte("[")) {
		return nil, false, err
	}
	var units []unitRun
	if err := json.Unmarshal(data, &units); err != nil {
		return nil, false, fmt.Errorf("%s is neither a plan nor the JSON of Terragrunt's run report: %w", file, err)
	}
	return units, true, nil
}

// errNoPlans is of a directory with no plan, and nothing that says why.
var errNoPlans = errors.New("holds no plan: write one for each project, as terragrunt run --all --json-out-dir does")

// neededBy joins the prices the plans of a directory need, sorted, each once.
// A plan that cannot be read needs none, and its estimate says why.
func (d plansFound) neededBy(ask estimateAsk, stderr io.Writer) []estimate.Need {
	joined := map[estimate.Need]bool{}
	for _, project := range d.projects {
		if project.file == "" {
			continue
		}
		own := ask
		own.planPath, own.usagePath = project.file, project.usage(ask.usagePath)
		of, err := needsOf(own, stderr)
		if err != nil {
			fmt.Fprintf(stderr, "costroid: warning: project %s: %v\n", project.name, err)
			continue
		}
		for _, need := range of {
			local := need.LocalZones
			need.LocalZones = false
			joined[need] = joined[need] || local
		}
	}
	return estimate.Sorted(joined)
}

// estimatePlans prices each plan of a directory as a project of its own, all
// from one bundle. A project whose plan is missing or cannot be read costs the
// others nothing: the rows file's note says that it is not in the figure.
func estimatePlans(ctx context.Context, ask estimateAsk, flags ingestRunFlags, stdout, stderr io.Writer) error {
	source, root := flags.estimate.source, ask.planPath
	flags.estimate.directory = true
	found, err := readPlanDirectory(root)
	if err == nil && len(found.projects) == 0 && !found.reported {
		err = fmt.Errorf("the directory %s %w", root, errNoPlans)
	}
	unread := func(reason string, err error) error {
		if flags.out != "" {
			err = errors.Join(err, noteNotEstimated(flags, focusfile.NotAvailableFor(source, reason), stderr))
		}
		return err
	}
	switch {
	case errors.Is(err, errNoPlans) && flags.estimate.optional:
		cli.Say(stderr, "costroid: the infrastructure estimate is not available: %v. No rows were added to %s\n", err, flags.out)
		return noteNotEstimated(flags, focusfile.NotAvailable(source), stderr)
	case errors.Is(err, errNoPlans):
		return unread(focusfile.ReasonNoFile, err)
	case err != nil:
		return unread(focusfile.ReasonPlanUnreadable, err)
	case len(found.projects) == 0 && flags.out == "":
		fmt.Fprintf(stdout, "The run that wrote %s planned no project, so there is nothing to price.\n", root)
		return nil
	case len(found.projects) == 0:
		return sayNothingToPrice(focusfile.NotAvailableFor(source, focusfile.ReasonNoProject), flags, stderr)
	}
	if ask.mappings, err = mapping.Open(mappings.Files); err != nil {
		return err
	}
	if ask.pricesDir == "" {
		needs := found.neededBy(ask, io.Discard)
		if len(needs) > 0 {
			if ask.built, err = ask.prices(ctx, needs, stderr); err != nil {
				return unread(focusfile.ReasonPricesNotBuilt, err)
			}
		}
	}
	var failed []error
	ask.severalRead = len(found.projects) > 1
	for n, project := range found.projects {
		flags.estimate.project = focusfile.ProjectName(project.name)
		// The first takes the place of what the file held, and the others join it.
		flags.estimate.alone = flags.estimate.alone && n == 0
		if flags.out == "" {
			fmt.Fprintf(stdout, "Project %s\n", flags.estimate.project)
		}
		if err := estimateProject(ctx, ask, project, flags, stdout, stderr); err != nil {
			failed = append(failed, fmt.Errorf("project %s: %w", project.name, err))
		}
	}
	if flags.estimate.optional {
		for _, err := range failed {
			fmt.Fprintf(stderr, "costroid: warning: %v\n", err)
		}
		return nil
	}
	return errors.Join(failed...)
}

// estimateProject prices the plan of one project of a directory, or notes that
// it has none.
func estimateProject(ctx context.Context, ask estimateAsk, project plannedProject, flags ingestRunFlags, stdout, stderr io.Writer) error {
	if project.file != "" {
		own := project.usage(ask.usagePath)
		ask.severalRead = ask.severalRead && own == ask.usagePath
		ask.planPath, ask.usagePath = project.file, own
		return estimatePlan(ctx, ask, flags, stdout, stderr)
	}
	note := focusfile.NotAvailableFor(flags.estimate.source, project.reason)
	if flags.out == "" {
		fmt.Fprintf(stdout, "No estimate: %s.\n", note.Sentence())
		return nil
	}
	cli.Say(stderr, "costroid: project %s has no estimate: %s\n", project.name, note.Sentence())
	return noteNotEstimated(flags, note, stderr)
}
