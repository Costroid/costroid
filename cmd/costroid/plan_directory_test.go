package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

// terragruntReport is a run report of Terragrunt 1.2, cut to the fields that
// tell a unit from another. One unit has a plan, one failed, and the next was
// not run for it.
const terragruntReport = `[
  {"Name": "live/dev/app", "Result": "succeeded", "Ref": "HEAD"},
  {"Name": "live/dev/db", "Result": "failed", "Ref": "HEAD", "Reason": "run error"},
  {"Name": "live/dev/web", "Result": "early exit", "Ref": "HEAD", "Reason": "ancestor error", "Cause": "live/dev/db"},
  {"Name": "live/old", "Result": "excluded", "Ref": "HEAD^1"}
]`

// plansIn writes a directory of plans, each a golden plan by its name.
func plansIn(t *testing.T, directory string, plans map[string]string) {
	t.Helper()
	for file, golden := range plans {
		text := golden
		if !strings.HasPrefix(golden, "[") && !strings.HasPrefix(golden, "{") {
			text = readFile(t, goldenPlan(t, golden))
		}
		writeFile(t, filepath.Join(directory, filepath.FromSlash(file)), text)
	}
}

// TestAPlanDirectoryNamesItsProjects reads the forms a directory of plans
// takes: a project has the name of its directory, without the reference
// Terragrunt planned it at.
func TestAPlanDirectoryNamesItsProjects(t *testing.T) {
	const plan = "{}"
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"Terragrunt's units":           {map[string]string{"units.json": terragruntReport, "@HEAD/live/dev/app/tfplan.json": plan}, "live/dev/app live/dev/db= live/dev/web="},
		"Terragrunt without a filter":  {map[string]string{"live/dev/app/tfplan.json": plan}, "live/dev/app"},
		"a unit at the root":           {map[string]string{"@HEAD/tfplan.json": plan, "units.json": `[{"Name": ".", "Result": "succeeded"}]`}, "root"},
		"a unit that moved":            {map[string]string{"@HEAD/new/tfplan.json": plan, "@HEAD_1/old/tfplan.json": plan}, "new old"},
		"one path at two references":   {map[string]string{"@HEAD/a/tfplan.json": plan, "@HEAD_1/a/tfplan.json": plan}, "@HEAD_1/a a"},
		"plans of one's own":           {map[string]string{"network/plan.json": plan, "plan.json": plan, "apps/shop.json": plan, "apps/log.txt": plan}, "apps/shop network root"},
		"a run that planned nothing":   {map[string]string{"units.json": "[]"}, ""},
		"a unit that failed and wrote": {map[string]string{"units.json": `[{"Name": "a", "Result": "failed"}]`, "@HEAD/a/tfplan.json": plan}, "a"},
	} {
		directory := t.TempDir()
		plansIn(t, directory, c.files)
		found, err := readPlanDirectory(directory)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var got []string
		for _, project := range found.projects {
			if project.file == "" {
				project.name += "="
			}
			got = append(got, project.name)
		}
		if strings.Join(got, " ") != c.want || found.reported != (c.files["units.json"] != "") {
			t.Errorf("%s: the projects are %q, reported %t", name, got, found.reported)
		}
	}
}

// TestEstimatePricesEachPlanOfADirectory estimates two units of Terragrunt and
// one that failed. The comment sums the two, names each beside its resources,
// and says which one is missing.
func TestEstimatePricesEachPlanOfADirectory(t *testing.T) {
	bundle, directory, rows := estimatetest.Bundle(t), t.TempDir(), filepath.Join(t.TempDir(), "rows.jsonl")
	plansIn(t, directory, map[string]string{"units.json": terragruntReport, "@HEAD/live/dev/app/tfplan.json": "update", "@HEAD/live/prod/app/tfplan.json": "update"})
	args := []string{"infra", "estimate", "--plan", directory, "--prices", bundle, "--at", "2026-12-15T12:00:00Z"}
	done(t, append(args, "--out", rows, "--replace")...)
	// Twice USD 91.68.
	comment, _ := previewed(t, rows)
	for _, want := range []string{
		"USD 183.36 for 2026-12", "| `live/dev/app` | `aws_instance.app` |", "| `live/prod/app` | `aws_instance.app` |",
		" for `live/dev/db` and `live/dev/web` (" + focusfile.MissingProject{Reason: focusfile.ReasonPlanFailed}.Sentence(),
	} {
		if !strings.Contains(comment, want) {
			t.Errorf("no %q in\n%s", want, comment)
		}
	}
	// The next push replaces the estimates of the one before.
	done(t, append(args, "--out", rows, "--replace")...)
	if again, _ := previewed(t, rows); !strings.Contains(again, "USD 183.36 for 2026-12") || strings.Count(again, "| `aws_instance.app` |") != strings.Count(comment, "| `aws_instance.app` |") {
		t.Errorf("a second estimate reads\n%s", again)
	}
	code, table, stderr := execute(t, args...)
	if code != 0 || !strings.Contains(table, "Project live/dev/app\n") || strings.Count(table, "USD 91.68 a month for 2026-12") != 2 ||
		!strings.Contains(table, "Project live/dev/db\nNo estimate: the plan ended in an error") {
		t.Errorf("exit %d, and the tables read\n%s%s", code, table, stderr)
	}
}

// TestTheCommentNamesTheOnlyPlanOfADirectory estimates the one unit a pull
// request changes. A repository can hold many, so the comment says which it is,
// as it does not for one plan named by its file.
func TestTheCommentNamesTheOnlyPlanOfADirectory(t *testing.T) {
	bundle, directory, rows := estimatetest.Bundle(t), t.TempDir(), filepath.Join(t.TempDir(), "rows.jsonl")
	plansIn(t, directory, map[string]string{"units.json": `[{"Name": "live/dev/app", "Result": "succeeded"}]`, "@HEAD/live/dev/app/tfplan.json": "update"})
	args := []string{"infra", "estimate", "--prices", bundle, "--at", "2026-12-15T12:00:00Z", "--out", rows, "--replace", "--plan"}
	const named = "| `live/dev/app` | `aws_instance.app` |"
	done(t, append(args, directory)...)
	if comment, _ := previewed(t, rows); !strings.Contains(comment, named) || !strings.Contains(comment, "- In `live/dev/app`, `aws_nat_gateway.main`, ") {
		t.Errorf("the comment does not name the unit:\n%s", comment)
	}
	done(t, append(args, filepath.Join(directory, "@HEAD/live/dev/app/tfplan.json"), "--project", "live/dev/app")...)
	comment, _ := previewed(t, rows)
	// The result object states the project all the same.
	if text, _, _ := strings.Cut(comment, "<summary>Machine"); strings.Contains(text, "live/dev/app") {
		t.Errorf("the comment names the project of a plan that stands alone:\n%s", text)
	}
}

// TestAPlanThatCannotBeReadLeavesTheOthersTheirFigures holds a directory where
// the first plan and the last are none. The command fails unless the estimate is
// optional. What the figure of the one between them leaves out stays named.
func TestAPlanThatCannotBeReadLeavesTheOthersTheirFigures(t *testing.T) {
	bundle, directory, rows := estimatetest.Bundle(t), t.TempDir(), filepath.Join(t.TempDir(), "rows.jsonl")
	plansIn(t, directory, map[string]string{"a/plan.json": `{"none": true}`, "b/plan.json": "update", "c/plan.json": `{"none": true}`})
	args := []string{"infra", "estimate", "--plan", directory, "--prices", bundle, "--at", "2026-12-15T12:00:00Z", "--replace", "--out", rows}
	code, _, stderr := execute(t, args...)
	if code != exitFailure || !strings.Contains(stderr, "project a: ") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	done(t, append(args, "--optional")...)
	if comment, _ := previewed(t, rows); !strings.Contains(comment, "USD 91.68 for 2026-12") || !strings.Contains(comment, " for `a` and `c` (") || !strings.Contains(comment, "- In `b`, `aws_nat_gateway.main`, ") {
		t.Errorf("the comment reads\n%s", comment)
	}
}

// TestAReasonStandsInThePlaceOfAPlan gives three projects a word in place of a
// plan. The comment says each, and a word nobody knows is refused.
func TestAReasonStandsInThePlaceOfAPlan(t *testing.T) {
	bundle, directory, rows := estimatetest.Bundle(t), t.TempDir(), filepath.Join(t.TempDir(), "rows.jsonl")
	// A plan that was made counts, whatever stands beside it.
	plansIn(t, directory, map[string]string{"a/plan.json": "update"})
	for project, reason := range map[string]string{"a": focusfile.ReasonShowFailed, "live/b prod": focusfile.ReasonNoTime, "live/c": focusfile.ReasonPlanFailed, "live/d": focusfile.ReasonPastMost} {
		writeFile(t, filepath.Join(directory, filepath.FromSlash(project), "plan.reason"), reason+"\n")
	}
	args := []string{"infra", "estimate", "--plan", directory, "--prices", bundle, "--at", "2026-12-15T12:00:00Z", "--replace", "--out", rows}
	execute(t, args...)
	comment, _ := previewed(t, rows)
	for _, want := range []string{"USD 91.68 for 2026-12", "`live/c` (the plan ended in an error", "`live/b prod` (the run had no time left to plan it)", "`live/d` (the change reaches more plans than one run makes)", "| `live/b prod` | Not planned |"} {
		if !strings.Contains(comment, want) {
			t.Errorf("the comment does not hold %q:\n%s", want, comment)
		}
	}
	writeFile(t, filepath.Join(directory, "live", "d", "plan.reason"), "tired\n")
	if code, _, stderr := execute(t, args...); code != exitFailure || !strings.Contains(strings.Join(strings.Fields(stderr), " "), `holds "tired", which is no reason`) {
		t.Errorf("a word nobody knows: exit %d: %s", code, stderr)
	}
}

// TestADirectoryWithNoPlanSaysWhy tells a run that had nothing to plan from a
// directory that holds nothing.
func TestADirectoryWithNoPlanSaysWhy(t *testing.T) {
	bundle, none, empty := estimatetest.Bundle(t), t.TempDir(), t.TempDir()
	plansIn(t, none, map[string]string{"units.json": "[]"})
	noted := func(plan string, more ...string) (int, string, string) {
		t.Helper()
		rows := filepath.Join(t.TempDir(), "rows.jsonl")
		code, _, stderr := execute(t, append([]string{"infra", "estimate", "--plan", plan, "--prices", bundle, "--out", rows}, more...)...)
		return code, stderr, readFile(t, estimateNotePath(rows))
	}
	if code, said, note := noted(none); code != 0 || !strings.Contains(note, focusfile.ReasonNoProject) || !strings.Contains(said, "there is no infrastructure estimate: ") {
		t.Errorf("a run with nothing to plan: exit %d: %s\n%s", code, said, note)
	}
	if code, stdout, stderr := execute(t, "infra", "estimate", "--plan", none, "--prices", bundle); code != 0 || !strings.Contains(stdout, " planned no project, so there is nothing to price.\n") {
		t.Errorf("without --out: exit %d: %s%s", code, stdout, stderr)
	}
	for _, c := range []struct {
		more []string
		code int
	}{{nil, exitFailure}, {[]string{"--optional"}, 0}} {
		if code, said, note := noted(empty, c.more...); code != c.code || !strings.Contains(note, focusfile.ReasonNoFile) || !strings.Contains(strings.Join(strings.Fields(said), " "), "holds no plan: write one for each project") {
			t.Errorf("an empty directory with %q: exit %d: %s\n%s", c.more, code, said, note)
		}
	}
	if code, _, stderr := execute(t, "infra", "estimate", "--plan", none, "--project", "a"); code != 2 || !strings.Contains(strings.Join(strings.Fields(stderr), " "), "--project names one plan, and --plan names a directory") {
		t.Errorf("a project beside a directory: exit %d: %s", code, stderr)
	}
	broken := t.TempDir()
	plansIn(t, broken, map[string]string{"units.json": "[1"})
	if code, _, stderr := execute(t, "prices", "build", "--for-plan", broken, "--cache-key"); code != exitFailure || !strings.Contains(strings.Join(strings.Fields(stderr), " "), "is neither a plan nor the JSON of Terragrunt's run report") {
		t.Errorf("a report cut short: exit %d: %s", code, stderr)
	}
}

// TestADirectorysPricesAreBuiltOnce builds the prices of two plans that need
// different ones, as the estimate does when it is given none.
func TestADirectorysPricesAreBuiltOnce(t *testing.T) {
	directory := t.TempDir()
	key := func(plan string) string {
		t.Helper()
		code, stdout, stderr := execute(t, "prices", "build", "--for-plan", plan, "--cache-key")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		return stdout
	}
	plansIn(t, directory, map[string]string{"a/plan.json": "lb-typical"})
	if one := key(directory); one == "" || one != key(goldenPlan(t, "lb-typical")) {
		t.Errorf("a directory of one plan has the key %q", one)
	}
	plansIn(t, directory, map[string]string{"b/plan.json": "volumes"})
	if both := key(directory); both == key(goldenPlan(t, "lb-typical")) || both == key(goldenPlan(t, "volumes")) {
		t.Errorf("a directory of two plans has the key of one: %q", both)
	}
	// A list that refuses leaves the note, and asks nothing for each project.
	refusing := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(refusing.Close)
	t.Setenv(priceListVariable, refusing.URL)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	rows := filepath.Join(t.TempDir(), "rows.jsonl")
	if code, _, stderr := execute(t, "infra", "estimate", "--plan", directory, "--out", rows); code != exitFailure || strings.Count(stderr, "no --prices is given") != 1 {
		t.Errorf("exit %d: %s", code, stderr)
	}
	if note := readFile(t, estimateNotePath(rows)); !strings.Contains(note, focusfile.ReasonPricesNotBuilt) {
		t.Errorf("the note reads %s", note)
	}
}

// TestAProjectsOwnUsageFileIsRead gives a project a usage file in its own
// directory of the repository. One at the root is read in its place.
func TestAProjectsOwnUsageFileIsRead(t *testing.T) {
	bundle, root := estimatetest.Bundle(t), t.TempDir()
	plansIn(t, root, map[string]string{"plans/@HEAD/live/a/tfplan.json": "update", "plans/@HEAD/live/b/tfplan.json": "update", "each/live/a prod/plan.json": "update"})
	t.Chdir(root)
	usage := "version: 1\nresources:\n  aws_nat_gateway.main:\n    data_processed_gb: 200\n"
	own := filepath.Join("live", "a", defaultUsageFile)
	writeFile(t, own, usage)
	args := []string{"infra", "estimate", "--plan", "plans", "--prices", bundle, "--at", "2026-12-15T12:00:00Z"}
	code, _, stderr := execute(t, args...)
	if code != 0 || strings.Count(stderr, "costroid: read the usage file") != 1 || !strings.Contains(stderr, "costroid: read the usage file "+own+"\n") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	writeFile(t, defaultUsageFile, usage)
	if code, _, stderr = execute(t, args...); code != 0 || strings.Count(stderr, "costroid: read the usage file "+defaultUsageFile+"\n") != 2 {
		t.Errorf("with one at the root: exit %d: %s", code, stderr)
	}
	// The name of a project can end with its environment.
	if err := os.Remove(defaultUsageFile); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr = execute(t, "infra", "estimate", "--plan", "each", "--prices", bundle, "--at", "2026-12-15T12:00:00Z"); code != 0 || !strings.Contains(stderr, "costroid: read the usage file "+own+"\n") {
		t.Errorf("a project with an environment: exit %d: %s", code, stderr)
	}
	// An address of no resource is told of a project's own file, and not of one
	// that several read.
	const astray = "no resource of plan"
	wrong := strings.Replace(usage, "gateway.main", "gateway.mian", 1)
	writeFile(t, defaultUsageFile, wrong)
	if code, _, stderr = execute(t, args...); code != 0 || strings.Contains(stderr, astray) {
		t.Errorf("a shared file: exit %d: %s", code, stderr)
	}
	if err := os.Remove(defaultUsageFile); err != nil {
		t.Fatal(err)
	}
	writeFile(t, own, wrong)
	if code, _, stderr = execute(t, args...); code != 0 || strings.Count(stderr, astray) != 1 {
		t.Errorf("a project's own file: exit %d: %s", code, stderr)
	}
	if err := os.Remove(own); err != nil {
		t.Fatal(err)
	}
}
