package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

// projectPlan gives the arguments of the golden change's estimate into a file
// of its own, as a plan step runs it for one project. Call it before the test
// changes directory.
func projectPlan(t *testing.T) func(rows string) []string {
	t.Helper()
	plan, bundle := goldenPlan(t, "update"), estimatetest.Bundle(t)
	return func(rows string) []string {
		return []string{"infra", "estimate", "--replace", "--plan", plan, "--prices", bundle, "--at", "2026-12-15T12:00:00Z", "--out", rows}
	}
}

func missingPlan(rows string, more ...string) []string {
	return append([]string{"infra", "estimate", "--replace", "--unavailable", "plan_failed", "--out", rows}, more...)
}

func done(t *testing.T, args ...string) {
	t.Helper()
	if code, _, stderr := execute(t, args...); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
}

// previewed is the comment on the rows of a workflow that runs no agent.
func previewed(t *testing.T, rows string) (comment, stderr string) {
	t.Helper()
	code, stdout, stderr := execute(t, "report", "--preview", "--agent-result", noAgentRuns, "--rows", rows)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	return stdout, stderr
}

// TestReplaceLeavesTheNewestEstimateAlone plans one project again and again
// into one file: only the newest plan counts, its note included, and neither
// an earlier figure nor an earlier failure stays.
func TestReplaceLeavesTheNewestEstimateAlone(t *testing.T) {
	plan := projectPlan(t)
	t.Chdir(t.TempDir())
	directory := t.TempDir()
	rows := filepath.Join(directory, "project.jsonl")
	files := func() string {
		entries, err := os.ReadDir(directory)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		return strings.Join(names, " ")
	}
	done(t, plan(rows)...)
	once, note, held := readFile(t, rows), readFile(t, estimateNotePath(rows)), files()
	done(t, plan(rows)...)
	if readFile(t, rows) != once || readFile(t, estimateNotePath(rows)) != note {
		t.Error("the second plan did not take the place of the first")
	}
	done(t, missingPlan(rows)...)
	if got := files(); got != "project.infrastructure.json" || !strings.Contains(readFile(t, estimateNotePath(rows)), "plan_failed") {
		t.Errorf("after a plan that failed the directory holds %s", got)
	}
	done(t, plan(rows)...)
	if readFile(t, rows) != once || readFile(t, estimateNotePath(rows)) != note || files() != held {
		t.Errorf("the plan after a failure left %s, want %s", files(), held)
	}
	// A plan nobody can read is an estimate that was not made either.
	broken := filepath.Join(t.TempDir(), "plan.json")
	if err := os.WriteFile(broken, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := execute(t, "infra", "estimate", "--replace", "--plan", broken, "--out", rows); code == 0 || files() != "project.infrastructure.json" {
		t.Errorf("exit %d, and the directory holds %s", code, files())
	}
}

// TestAPlanAddedTwiceIsSaid adds one plan to one file again. Its rows still
// count, because two workspaces can have the same plan, and the warning names
// the two flags that say which of the two it is.
func TestAPlanAddedTwiceIsSaid(t *testing.T) {
	plan, added := projectPlan(t), func(rows string, more ...string) (string, int) {
		t.Helper()
		_, _, stderr := execute(t, more...)
		return stderr, strings.Count(readFile(t, rows), "\n")
	}
	t.Chdir(t.TempDir())
	rows := filepath.Join(t.TempDir(), "rows.jsonl")
	once := slices.DeleteFunc(plan(rows), func(arg string) bool { return arg == "--replace" })
	named := func(project string) []string { return append(slices.Clone(once), "--project", project) }
	const says = "already holds rows of this plan, and the report adds both up"
	stderr, first := added(rows, once...)
	if strings.Contains(stderr, says) {
		t.Errorf("the first says: %s", stderr)
	}
	if stderr, all := added(rows, once...); !strings.Contains(stderr, "costroid: warning: "+rows+" "+says) || all != 2*first {
		t.Errorf("the second: %d rows of %d: %s", all, first, stderr)
	}
	for _, project := range []string{"network", "shop"} {
		if stderr, _ := added(rows, named(project)...); strings.Contains(stderr, says) {
			t.Errorf("the project %s says: %s", project, stderr)
		}
	}
	if stderr, _ := added(rows, named("shop")...); !strings.Contains(stderr, says) {
		t.Errorf("a project added twice: %s", stderr)
	}
	if stderr, all := added(rows, append(named("shop"), "--replace")...); strings.Contains(stderr, says) || all != first {
		t.Errorf("--replace leaves %d rows of %d: %s", all, first, stderr)
	}
	// Only a name makes ids of its own.
	ids := func(arguments []string) map[string]bool {
		held := map[string]bool{}
		done(t, append(arguments, "--replace")...)
		for _, part := range strings.Split(readFile(t, rows), `"x_CostroidRowId":"`)[1:] {
			held[part[:64]] = true
		}
		return held
	}
	bare, network, shop := ids(once), ids(named("network")), ids(named("shop"))
	for id := range bare {
		if network[id] || shop[id] {
			t.Errorf("two projects share the row id %s", id)
		}
	}
	if again := ids(named(" ")); !maps.Equal(again, bare) || len(network) != len(bare) {
		t.Errorf("no name gives %v, want %v", again, bare)
	}
}

func TestReplaceTouchesNothingThatIsNoFile(t *testing.T) {
	plan := projectPlan(t)
	directory := t.TempDir()
	kept := filepath.Join(directory, "kept.jsonl")
	if err := os.WriteFile(kept, []byte("kept\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(directory, "rows.jsonl")
	if err := os.Symlink(kept, link); err != nil {
		t.Skip(err)
	}
	for _, args := range [][]string{plan(link), missingPlan(link)} {
		if code, _, stderr := execute(t, args...); code != exitFailure || !strings.Contains(stderr, "is not a regular file") {
			t.Errorf("exit %d: %s", code, stderr)
		}
		if target, err := os.Readlink(link); err != nil || target != kept || readFile(t, kept) != "kept\n" {
			t.Errorf("the link or its file changed: %v", err)
		}
	}
}

func TestReplaceNeedsAFile(t *testing.T) {
	if code, _, stderr := execute(t, "infra", "estimate", "--plan", "plan.json", "--replace"); code != 2 || !strings.Contains(stderr, "--replace says what becomes of the rows file, so it needs --out") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

// TestADirectoryOfEstimatesIsOneReport prices projects at the same moment,
// each into a file of its own, and reads them as one: every row counts, and a
// project that has a note alone keeps the report from a verdict on the rest.
func TestADirectoryOfEstimatesIsOneReport(t *testing.T) {
	outsideCI(t)
	plan := projectPlan(t)
	t.Chdir(t.TempDir())
	if err := os.WriteFile(configFile, []byte(infrastructureLimit("100000")[configFile]), 0o644); err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	const projects = 8
	golden := readFile(t, plan("")[4])
	var steps []func()
	for i := range projects {
		// The plan's bytes are part of a row's id, so each project has its own.
		own := filepath.Join(t.TempDir(), "plan.json")
		if err := os.WriteFile(own, []byte(golden+strings.Repeat("\n", i)), 0o644); err != nil {
			t.Fatal(err)
		}
		args := plan(filepath.Join(directory, fmt.Sprintf("%d.jsonl", i)))
		args[4] = own
		steps = append(steps, func() {
			if code, _, stderr := execute(t, args...); code != 0 {
				t.Errorf("exit %d: %s", code, stderr)
			}
		})
	}
	var group sync.WaitGroup
	for _, step := range steps {
		group.Go(step)
	}
	group.Wait()
	comment, _ := previewed(t, directory)
	// 8 times USD 91.68, and 6 parts left out of each.
	for _, want := range []string{"Within budget", "USD 733.44 for 2026-12", "48 parts are left out of it"} {
		if !strings.Contains(comment, want) {
			t.Errorf("no %q in\n%s", want, comment)
		}
	}
	done(t, missingPlan(filepath.Join(directory, "9.jsonl"))...)
	comment, _ = previewed(t, directory)
	if strings.Contains(comment, "Within budget") || !strings.Contains(comment, "Not decided, because another estimate is missing") || !strings.Contains(comment, "The plan ended in an error") {
		t.Errorf("a missing project reads as\n%s", comment)
	}
	if open, _, _ := strings.Cut(comment, "<details>"); strings.Contains(open, "Another infrastructure estimate") {
		t.Errorf("the comment says twice that a project is missing:\n%s", open)
	}
	// With no limit the title states the sum alone, so a line under it says
	// that a project is missing from it.
	if err := os.Remove(configFile); err != nil {
		t.Fatal(err)
	}
	comment, _ = previewed(t, directory)
	if open, _, _ := strings.Cut(comment, "<details>"); !strings.Contains(open, "USD 733.44 for 2026-12") || strings.Count(comment, "\nAnother infrastructure estimate: ") != 1 ||
		!strings.Contains(open, "\nAnother infrastructure estimate: not available (the plan ended in an error") {
		t.Errorf("with no limit a missing project reads as\n%s", open)
	}
	// With a name for it, the line says which project is missing, and of two
	// each with its own reason.
	named := func(want string) {
		t.Helper()
		if comment, _ = previewed(t, directory); !strings.Contains(comment, "\nAnother infrastructure estimate: not available"+want+"\n") {
			t.Errorf("no line that ends in %q in\n%s", want, comment)
		}
	}
	ended := " (" + focusfile.MissingProject{Reason: focusfile.ReasonPlanFailed}.Sentence() + ")"
	done(t, missingPlan(filepath.Join(directory, "9.jsonl"), "--project", "live/shop")...)
	named(" for `live/shop`" + ended + ".")
	done(t, missingPlan(filepath.Join(directory, "a.jsonl"), "--project", "live/net")...)
	named(" for `live/shop` and `live/net`" + ended + ".")
	if code, _, _ := execute(t, "infra", "estimate", "--replace", "--plan", filepath.Join(t.TempDir(), "none.json"), "--project", "edge", "--out", filepath.Join(directory, "b.jsonl")); code != exitFailure {
		t.Fatalf("a plan that is not there exits %d", code)
	}
	named(" for `live/shop` and `live/net`" + ended + ", or for `edge` (" + focusfile.NotAvailable("").Sentence() + ").")
	// One that names no project leaves the list short, so no name is shown.
	done(t, missingPlan(filepath.Join(directory, "c.jsonl"))...)
	named(ended + ".")
	// The missing one alone, as when every project's plan failed.
	alone := t.TempDir()
	done(t, missingPlan(filepath.Join(alone, "9.jsonl"))...)
	if comment, _ = previewed(t, alone); !strings.Contains(comment, "No infrastructure estimate: the plan ended in an error") {
		t.Errorf("one missing project reads as\n%s", comment)
	}
}

// TestADirectoryThatCannotBeReadWholeIsNotReadAtAll keeps a report from the
// figures that are left when one file is not what a rows file or a note is.
func TestADirectoryThatCannotBeReadWholeIsNotReadAtAll(t *testing.T) {
	for name, spoil := range map[string]func(directory string) error{
		"a link to rows": func(directory string) error {
			return os.Symlink(filepath.Join(directory, "0.jsonl"), filepath.Join(directory, "1.jsonl"))
		},
		"a directory for a file": func(directory string) error { return os.Mkdir(filepath.Join(directory, "1.jsonl"), 0o755) },
		"a damaged note": func(directory string) error {
			return os.WriteFile(filepath.Join(directory, "1.infrastructure.json"), []byte("{}"), 0o644)
		},
		"no rows and no note": func(directory string) error {
			return os.Rename(directory, directory+"-gone")
		},
	} {
		t.Run(name, func(t *testing.T) {
			plan := projectPlan(t)
			t.Chdir(t.TempDir())
			directory := filepath.Join(t.TempDir(), "rows")
			if err := os.Mkdir(directory, 0o755); err != nil {
				t.Fatal(err)
			}
			done(t, plan(filepath.Join(directory, "0.jsonl"))...)
			if err := spoil(directory); err != nil {
				t.Skip(err)
			}
			if name == "no rows and no note" {
				if err := os.Mkdir(directory, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			comment, stderr := previewed(t, directory)
			if strings.Contains(comment, "91.68") || !strings.Contains(stderr, "costroid: warning: no rows are read from the directory: ") {
				t.Errorf("%s\n%s", stderr, comment)
			}
		})
	}
}
