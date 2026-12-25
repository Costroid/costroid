//go:build linux

package main

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	catalogdata "github.com/Costroid/costroid/catalog"
)

// atTerminal runs a command line with standard output and standard error on
// one pseudo-terminal, and answers its exit code and what the terminal showed.
func atTerminal(t *testing.T, args ...string) (int, string) {
	t.Helper()
	terminal, shown := openTerminal(t)
	code := dispatch(context.Background(), args, strings.NewReader(""), terminal, terminal)
	return code, shown()
}

// pathStep is one command of the newcomer's path and what an 80-column
// terminal shows of it. settings, when set, is the costroid.yml the person
// writes before typing it. next types the command the last next step named,
// by the verb that follows it there, with FILE as file. A step whose first screens another test holds, the comment of
// demo and of a preview, is held from its last lines alone.
type pathStep struct {
	settings   string
	args       []string
	next, file string
	shows      string
	endsOn     bool
}

// newcomersPath is the conversation, in the order a person reads it. Each
// line answers to the one above it: validate says no file is there and so
// does the verdict; the file demo --out wrote is the one its next step and
// the note name; a costroid.yml that sets nothing is named as a file that
// sets nothing; and a budget of the person's own is held to the recorded run,
// which every sentence after demo names as the recorded run.
var newcomersPath = []pathStep{
	{args: []string{"demo"}, endsOn: true, shows: `
Next: costroid init github --agent claude writes the workflow that posts this.
With --agent none, that workflow prices a Terraform plan and runs no agent.

Within budget, by the job's own figures: this run cost USD 0.0391529 at list
(Measured) of the USD 5.00 run budget. Nothing outside the job checked the
figures, so the check is neutral.
`},
	{args: []string{"demo", "--out", "rows.jsonl"}, shows: `costroid: wrote rows.jsonl, the 12 rows of the demo's recorded run of 2026-11-07
costroid: the rows are priced with catalog CATALOG, which this binary carries
Next: costroid policy --rows rows.jsonl gives the verdict on these rows.
`},
	{args: []string{"validate"}, shows: "costroid.yml: no file, so the defaults apply\n"},
	{next: "gives", shows: `costroid: rows.jsonl holds the demo's recorded run: no spend of yours

No rule applied: there is no costroid.yml in this directory, and the defaults
set no budget and no limit. Set policy.run_budget_usd to hold each run to a
budget.

No budget set: the recorded run cost USD 0.0391529 at list (Measured). No rule
decides this check.
`},
	{args: []string{"report", "--preview", "--rows", "rows.jsonl"}, endsOn: true, shows: "\nExport to your FinOps platform or warehouse (https://docs.costroid.com/export)" + `

costroid: rows.jsonl holds the demo's recorded run: no spend of yours

No budget set: the recorded run cost USD 0.0391529 at list (Measured). No rule
decides this check.
`},
	{settings: "# policy:\n#   run_budget_usd: \"5\"\n", args: []string{"validate"}, shows: `costroid.yml: valid
Next: costroid demo --out FILE writes a recorded run's rows to try this file on.
`},
	{next: "writes", file: "held.jsonl", shows: `costroid: wrote held.jsonl, the 12 rows of the demo's recorded run of 2026-11-07
costroid: the rows are priced with catalog CATALOG, which this binary carries
Next: costroid policy --rows held.jsonl holds these rows to costroid.yml here.
`},
	{next: "holds", shows: `costroid: held.jsonl holds the demo's recorded run: no spend of yours

No rule applied: costroid.yml in this directory sets no budget and no limit. Set
policy.run_budget_usd to hold each run to a budget.

No budget set: the recorded run cost USD 0.0391529 at list (Measured). No rule
decides this check.
`},
	{settings: "policy:\n  run_budget_usd: \"0.01\"\n", args: []string{"policy", "--rows", "held.jsonl"}, shows: `costroid: held.jsonl holds the demo's recorded run: no spend of yours

Warn-only: for 7 days from the commit that adds the workflow to the base branch,
a rule that fails warns, and no such commit is read here. Add enforce: true
under policy in costroid.yml to enforce now.

Over budget, warn-only: the recorded run cost USD 0.0391529 at list (Measured),
over the USD 0.01 run budget. After the warn-only period this fails the check.
`},
	{args: []string{"report", "--preview", "--rows", "held.jsonl"}, endsOn: true, shows: "\nExport to your FinOps platform or warehouse (https://docs.costroid.com/export)" + `

costroid: held.jsonl holds the demo's recorded run: no spend of yours

Over budget, warn-only: the recorded run cost USD 0.0391529 at list (Measured),
over the USD 0.01 run budget. After the warn-only period this fails the check.
`},
	{settings: "policy:\n  run_budget_usd: \"5\"\n", args: []string{"policy", "--rows", "held.jsonl"}, shows: `costroid: held.jsonl holds the demo's recorded run: no spend of yours

Within budget, by the job's own figures: the recorded run cost USD 0.0391529 at
list (Measured) of the USD 5.00 run budget. Nothing outside the job checked the
figures, so the check is neutral.
`},
	{args: []string{"policy", "--quiet", "--rows", "held.jsonl"}, shows: `Within budget, by the job's own figures: the recorded run cost USD 0.0391529 at
list (Measured) of the USD 5.00 run budget. Nothing outside the job checked the
figures, so the check is neutral.
`},
}

// TestEachLineOfTheNewcomersPathFollowsTheLineBefore walks newcomersPath at a
// terminal, in an empty directory with an empty home, no key, no agent, no
// CI system and no program on PATH, and holds what each command shows, line
// for line and in order. A command a next step names is typed as the step
// printed it. Every command exits 0.
//
// Beyond the lines themselves it holds what makes them one conversation. No
// line is wider than 80 columns. Once the rows are a recording, no sentence says this run cost: the
// run is the recorded one. No line speaks of this workflow, which the reader
// does not have. While no costroid.yml is in the directory, no line says that
// one sets or holds anything. And the note that says whose rows a file holds
// stands a blank line above the paragraph under it, as each paragraph stands
// above the next. Under --quiet the note is dropped, and no blank line opens
// what is left.
func TestEachLineOfTheNewcomersPathFollowsTheLineBefore(t *testing.T) {
	clearCI(t)
	noKeyNoSettings(t)
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	var named string
	settings := false
	for number, step := range newcomersPath {
		if step.settings != "" {
			writeFile(t, configFile, step.settings)
			settings = true
		}
		args := step.args
		if step.next != "" {
			args = nextCommand(t, named, step.next)
			if step.file != "" {
				args[len(args)-1] = step.file
			}
		}
		typed := "costroid " + strings.Join(args, " ")
		code, shown := atTerminal(t, args...)
		want := strings.ReplaceAll(step.shows, "CATALOG", catalogdata.Version)
		read := shown
		if step.endsOn {
			read = shown[max(0, len(shown)-len(want)):]
		}
		if code != 0 || read != want {
			t.Fatalf("step %d, %s: exit %d, and the terminal shows\n%swant\n%s", number+1, typed, code, read, want)
		}
		if wide := tooWide(read); len(wide) > 0 {
			t.Errorf("%s: lines past %d columns: %q", typed, usageWidth, wide)
		}
		if number > 0 && strings.Contains(shown, "this run cost") {
			t.Errorf("%s gives the recorded run's cost as this run's:\n%s", typed, read)
		}
		if strings.Contains(shown, "this workflow") {
			t.Errorf("%s speaks of this workflow to a reader who has none:\n%s", typed, read)
		}
		if !settings && (strings.Contains(shown, "costroid.yml here") || strings.Contains(shown, "directory sets")) {
			t.Errorf("%s speaks of a costroid.yml that is not there:\n%s", typed, read)
		}
		if note := lineWith(read, "costroid: "+lastWord(args)+" holds"); note != "" && !strings.Contains(read, note+"\n\n") {
			t.Errorf("%s: the note runs into the paragraph under it:\n%s", typed, read)
		}
		if strings.Contains(shown, "Next: ") {
			named = shown
		}
	}
}

// lastWord is the last word of a command line, which names the rows file on
// every command of the path that reads or writes one.
func lastWord(args []string) string {
	return args[len(args)-1]
}

// wroteCalls are the functions a line that opens costroid: wrote is printed
// through, in the source of the commands: cli.Say, and fmt.Fprintf to the
// writer init names said, which cli.NotesFor makes. Each hangs a line under
// costroid's name at a terminal and drops it under --quiet. fmt.Sprintf
// builds the line init prints for a GitLab include, to the same writer.
var wroteCalls = map[string]bool{"cli.Say": true, "fmt.Fprintf(said)": true, "fmt.Sprintf": true}

// TestEveryWroteLineIsWholeInAPipeAndHungAtATerminal holds the lines that
// say costroid wrote a file to one way of printing. Every such line in the
// commands' source is printed through a writer of wroteCalls. demo --out and
// export --format, given a path too long for one line, print the line whole
// into a pipe, and at a terminal hang it under costroid's name with no line
// past 80 columns but the path's own: put back together it is the pipe's
// line, byte for byte. TestProseOutsideTheHelpFitsEightyColumnsAtATerminal
// holds the same of init's.
func TestEveryWroteLineIsWholeInAPipeAndHungAtATerminal(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			for _, argument := range call.Args {
				literal, ok := argument.(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					continue
				}
				if text, err := strconv.Unquote(literal.Value); err != nil || !strings.HasPrefix(text, "costroid: wrote ") {
					continue
				}
				found++
				if through := calleeOf(call); !wroteCalls[through] {
					t.Errorf("%s prints %s through %s, which hangs no line at a terminal", name, literal.Value, through)
				}
			}
			return true
		})
	}
	if found < 4 {
		t.Fatalf("the source holds %d lines that open costroid: wrote, and demo, export, init and its skill each print one", found)
	}

	clearCI(t)
	noKeyNoSettings(t)
	rows := absolute(t, realRows)
	t.Chdir(t.TempDir())
	deep := filepath.Join("a-directory-of-recorded-rows", "kept-for-the-budget-of-one-cent", "and-no-other")
	for name, args := range map[string][]string{
		"demo --out":      {"demo", "--force", "--out", filepath.Join(deep, "rows.jsonl")},
		"export --format": {"export", "--rows", rows, "--format", "focus-csv", "--out", filepath.Join(deep, "rows.csv")},
	} {
		code, _, piped := execute(t, args...)
		atCode, shown := atTerminal(t, args...)
		wrote, _, _ := strings.Cut(piped, "\n")
		if code != 0 || atCode != 0 || !strings.HasPrefix(wrote, "costroid: wrote ") || len(wrote) <= usageWidth {
			t.Fatalf("%s: exit %d and %d, and the pipe's first line is no long line that says what was written: %q", name, code, atCode, wrote)
		}
		hung, _, _ := strings.Cut(shown, "\nNext: ")
		if wide := tooWide(hung); len(wide) > 0 || unhung(shown) != piped || !strings.Contains(shown, "\n          ") {
			t.Errorf("%s: lines past %d columns %q, and at the terminal it printed\n%sinto a pipe\n%s", name, usageWidth, wide, shown, piped)
		}
	}
}

// calleeOf names the function a call calls, and for fmt.Fprintf the writer
// it prints to when that is a name.
func calleeOf(call *ast.CallExpr) string {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "another function"
	}
	name := selector.Sel.Name
	if receiver, ok := selector.X.(*ast.Ident); ok {
		name = receiver.Name + "." + name
	}
	if name == "fmt.Fprintf" && len(call.Args) > 0 {
		if writer, ok := call.Args[0].(*ast.Ident); ok {
			name += "(" + writer.Name + ")"
		}
	}
	return name
}
