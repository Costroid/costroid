package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/santhosh-tekuri/jsonschema/v6"

	catalogdata "github.com/Costroid/costroid/catalog"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/docstest"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/policy"
)

// recordingMark is the one thing demo --out adds to a recorded row.
const recordingMark = `"costroid/origin":"recording",`

// recordingTags compiles the copied tag set rows are written under now,
// tags/v0.7, which keeps costroid/origin as tags/v0.6 defines it and adds the
// uncached price every cache row states, once its bytes are the ones the
// digest names.
func recordingTags(t *testing.T) *jsonschema.Schema {
	t.Helper()
	data := readFile(t, workloadTagSet)
	if sum := sha256.Sum256([]byte(data)); hex.EncodeToString(sum[:]) != workloadTagSetSHA256 {
		t.Fatalf("%s is not %s of the schemas: sha256 %x", workloadTagSet, writtenTagSet, sum)
	}
	document, err := jsonschema.UnmarshalJSON(strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("tags.schema.json", document); err != nil {
		t.Fatal(err)
	}
	schema, err := compiler.Compile("tags.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// rowTagsOf reads the Tags of one row, as the tag set reads them and as
// policy.Classify does.
func rowTagsOf(t *testing.T, line string) (any, focus.Tags) {
	t.Helper()
	var row struct {
		Tags json.RawMessage `json:"Tags"`
	}
	if err := json.Unmarshal([]byte(line), &row); err != nil {
		t.Fatal(err)
	}
	instance, err := jsonschema.UnmarshalJSON(strings.NewReader(string(row.Tags)))
	if err != nil {
		t.Fatal(err)
	}
	var tags focus.Tags
	if err := json.Unmarshal(row.Tags, &tags); err != nil {
		t.Fatal(err)
	}
	return instance, tags
}

// catalogOf is the catalog version a row names.
func catalogOf(t *testing.T, line string) string {
	t.Helper()
	var row struct {
		Catalog string `json:"x_CostroidCatalogVersion"`
	}
	if err := json.Unmarshal([]byte(line), &row); err != nil || row.Catalog == "" {
		t.Fatalf("the row names no catalog: %v\n%s", err, line)
	}
	return row.Catalog
}

// demoOut runs demo --out in a new directory and answers the file's path.
func demoOut(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rows.jsonl")
	if code, stdout, stderr := execute(t, "demo", "--out", path); code != 0 || stdout != "" {
		t.Fatalf("demo --out: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	return path
}

// TestDemoWritesItsRecordedRows writes each state's rows with demo --out. The
// file holds the recorded run's rows, one line for one: each written line is
// its recorded line with the tag costroid/origin recording added and not a
// byte else changed. The recorded line is a run's row to policy.Classify and
// the written one a recorded row, and the written row's tags hold to the tag
// set that defines the value, which a measured row with the earlier version's
// one value does not. demo prints no comment: standard output is empty, and
// standard error says what was written and names the next command with the
// file in it, quoted where a shell needs it. --quiet drops every line.
//
// What it says is three lines. The first names the file, then the rows and
// the UTC day the run was recorded on, which the rows' own charge periods
// state. The second names the catalog that priced the rows: the binary's own
// for the run the demo shows, as costroid version names it, and for the
// capped run the earlier one its rows keep, beside the binary's. The third is
// the next step: with a costroid.yml in the directory, the command that holds
// the rows to it, and with none, the same command and no file.
func TestDemoWritesItsRecordedRows(t *testing.T) {
	schema := recordingTags(t)
	const carried = catalogdata.Version
	if _, version, _ := execute(t, "version"); !strings.Contains(version, ", catalog "+carried+",") {
		t.Fatalf("costroid version names another catalog than %s: %q", carried, version)
	}
	for state, recorded := range map[string]struct{ rows, day, priced string }{
		demoNeutral: {demoRows, "2026-11-07", "catalog " + carried + ", which this binary carries"},
		demoFailure: {demoRows, "2026-11-07", "catalog " + carried + ", which this binary carries"},
		demoCapped:  {demoCappedRows, "2026-11-01", "catalog 0.1.0, and this binary carries " + carried},
	} {
		t.Chdir(t.TempDir())
		code, stdout, stderr := execute(t, "demo", "--state", state, "--out", "rows.jsonl")
		want := strings.Split(strings.TrimSuffix(recorded.rows, "\n"), "\n")
		said := fmt.Sprintf("costroid: wrote rows.jsonl, the %d rows of the demo's recorded run of %s\ncostroid: the rows are priced with %s\n", len(want), recorded.day, recorded.priced)
		if code != 0 || stdout != "" || stderr != said+"Next: costroid policy --rows rows.jsonl gives the verdict on these rows.\n" {
			t.Fatalf("%s: exit %d, stdout %q, stderr:\n%s", state, code, stdout, stderr)
		}
		for _, line := range strings.Split(strings.TrimSuffix(stderr, "\n"), "\n") {
			if utf8.RuneCountInString(line) > usageWidth {
				t.Errorf("%s: a line of demo --out rows.jsonl is past %d columns: %q", state, usageWidth, line)
			}
		}
		for _, row := range want {
			if !strings.Contains(row, `"ChargePeriodStart":"`+recorded.day+"T") || !strings.Contains(recorded.priced, "catalog "+catalogOf(t, row)+",") {
				t.Fatalf("%s: a recorded row is of another day than %s, or names another catalog than %q:\n%s", state, recorded.day, recorded.priced, row)
			}
		}
		writeFile(t, configFile, "policy:\n  run_budget_usd: \"5\"\n")
		if code, _, stderr := execute(t, "demo", "--state", state, "--out", "rows.jsonl", "--force"); code != 0 || stderr != said+"Next: costroid policy --rows rows.jsonl holds these rows to costroid.yml here.\n" {
			t.Fatalf("%s, with a costroid.yml in the directory: exit %d, stderr:\n%s", state, code, stderr)
		}
		path := "rows.jsonl"
		written := readFile(t, path)
		got := strings.Split(strings.TrimSuffix(written, "\n"), "\n")
		if !strings.HasSuffix(written, "\n") || len(got) != len(want) {
			t.Fatalf("%s: %d lines written, and the recording holds %d", state, len(got), len(want))
		}
		for i, line := range got {
			if strings.Count(line, recordingMark) != 1 || strings.Replace(line, recordingMark, "", 1) != want[i] {
				t.Errorf("%s: line %d is not its recorded line with the one tag added:\n%s\n%s", state, i+1, line, want[i])
			}
			instance, tags := rowTagsOf(t, line)
			if err := schema.Validate(instance); err != nil {
				t.Errorf("%s: line %d breaks the tag set: %v", state, i+1, err)
			}
			if _, was := rowTagsOf(t, want[i]); policy.Classify(tags) != policy.RecordedRow || policy.Classify(was) != policy.RunRow {
				t.Errorf("%s: line %d reads as kind %d, and its recorded line as kind %d", state, i+1, policy.Classify(tags), policy.Classify(was))
			}
		}
	}
	earlier, _ := rowTagsOf(t, strings.Replace(strings.SplitN(demoRows, "\n", 2)[0], `"Tags":{`, `"Tags":{"costroid/origin":"developer_machine",`, 1))
	if err := schema.Validate(earlier); err == nil {
		t.Error("the tag set takes a measured row marked developer_machine, so it does not tell the two values apart")
	}
	if code, _, stderr := execute(t, "demo", "--out", filepath.Join(t.TempDir(), "rows.jsonl"), "--quiet"); code != 0 || stderr != "" {
		t.Errorf("--quiet: exit %d, stderr %q", code, stderr)
	}
	// The directory still holds the costroid.yml written above.
	spaced := filepath.Join(t.TempDir(), "my rows.jsonl")
	if code, _, stderr := execute(t, "demo", "--out", spaced); code != 0 || lineWith(stderr, "Next: ") != "Next: costroid policy --rows '"+spaced+"' holds these rows to costroid.yml here." || !strings.HasPrefix(stderr, "costroid: wrote "+spaced+", the ") {
		t.Errorf("a path with a space: exit %d, and the next step is not the command a shell reads: %q", code, stderr)
	}
}

// TestDemoNeverOverwritesAFile gives demo --out a path that holds a file:
// demo exits 125, says the file exists and names --force, and the file is as
// it was. With --force it writes the rows. A command line that asks for what
// --out cannot do is a wrong command line, exits 2 and writes nothing: the
// skipped state, which has no rows, a dash, --markdown beside it, and --force
// with no --out.
func TestDemoNeverOverwritesAFile(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	const kept = "a file the reader holds\n"
	writeFile(t, "rows.jsonl", kept)
	code, stdout, stderr := execute(t, "demo", "--out", "rows.jsonl")
	if code != cli.ExitCouldNot || stdout != "" || !strings.HasPrefix(stderr, "costroid: rows.jsonl exists: pass --force to replace it\n") || readFile(t, "rows.jsonl") != kept {
		t.Errorf("a file that exists: exit %d, stdout %q, stderr %q, the file %q", code, stdout, stderr, readFile(t, "rows.jsonl"))
	}
	if code, _, stderr := execute(t, "demo", "--out", "rows.jsonl", "--force"); code != 0 || strings.Count(readFile(t, "rows.jsonl"), recordingMark) != strings.Count(demoRows, "\n") {
		t.Errorf("--force: exit %d, stderr %q, the file:\n%s", code, stderr, readFile(t, "rows.jsonl"))
	}
	for name, mistake := range map[string]struct {
		args []string
		says string
	}{
		"the skipped state": {[]string{"demo", "--state", demoSkipped, "--out", "none.jsonl"}, "costroid: --out writes a recorded run's rows, and the skipped state has none: no agent ran in it\n"},
		"a dash":            {[]string{"demo", "--out", "-"}, "costroid: --out names a file, and - names none: demo writes its rows to no stream\n"},
		"--markdown":        {[]string{"demo", "--out", "none.jsonl", "--markdown"}, "costroid: --out writes the rows and prints no comment, so --markdown does not apply\n"},
		"--force alone":     {[]string{"demo", "--force"}, "costroid: --force replaces the file --out names, and no --out names one\n"},
	} {
		code, stdout, stderr := execute(t, mistake.args...)
		if code != exitUsage || stdout != "" || stderr != mistake.says+seeUsage("demo") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, stdout, stderr)
		}
	}
	left, err := os.ReadDir(dir)
	if err != nil || len(left) != 1 {
		t.Errorf("the directory holds %v, want rows.jsonl alone: %v", left, err)
	}
}

// nextCommand reads the command a next step names, as a person types it: the
// words between costroid's name and the verb that says what the command does.
func nextCommand(t *testing.T, stderr, verb string) []string {
	t.Helper()
	named, _, found := strings.Cut(strings.TrimPrefix(lineWith(stderr, "Next: "), "Next: costroid "), " "+verb+" ")
	if !found {
		t.Fatalf("no next step names a command that %s:\n%s", verb, stderr)
	}
	return strings.Fields(named)
}

// TestANewcomerCanHoldTheirOwnSettingsToTheDemosRun walks the path of a
// person who has installed costroid and nothing else: an empty directory, an
// empty home, no key, no agent and no CI system. demo prints the comment.
// demo --out writes the recorded run's rows, and its next step, typed as it
// is printed, is costroid policy on that file. With no costroid.yml in the
// directory the step names none. policy gives a verdict on the recorded
// run's own total, names the recorded run in its sentence, and says on
// standard error that the rows are the demo's, as report --preview does on
// standard error and under the verdict sentence of the comment. validate
// says that no costroid.yml is there, and so does policy.
//
// Then the person writes a costroid.yml. validate finds it valid and names
// demo --out, which, typed with a file's name, writes rows again and names
// policy, this time as the command that holds the rows to the file. Under a
// budget of USD 0.01 the recorded run is over budget, and under one of USD
// 5.00 within it: the settings are theirs, and the run the demo's. Each step
// leaves the home directory empty. docs/configuration.md shows the three
// commands and what policy prints under the first budget, and both are what
// the walk typed and read.
//
// demo's own next step is the path to a real check, and init writes at a
// repository's root: typed here it stops, says this directory is in no
// repository, and is no wrong command line.
// TestDemoNamesACommandThatWritesTheWorkflow types it in a repository.
func TestANewcomerCanHoldTheirOwnSettingsToTheDemosRun(t *testing.T) {
	clearCI(t)
	noKeyNoSettings(t)
	home := os.Getenv("HOME")
	page := docstest.Place{Page: "docs/configuration.md", Heading: "Try a file on a recorded run", Language: "sh"}
	commandsShown := docstest.At(t, repositoryRoot, page)
	page.Language = "text"
	outputShown := docstest.At(t, repositoryRoot, page)
	t.Chdir(t.TempDir())
	const (
		cost   = " cost USD " + demoTotal + " at list (Measured)"
		figure = "the recorded run" + cost
	)
	note := "costroid: rows.jsonl holds the demo's recorded run: no spend of yours\n"

	code, stdout, stderr := execute(t, "demo")
	if code != 0 || !strings.Contains(strings.Join(strings.Fields(stdout), " "), "this run"+cost) {
		t.Fatalf("demo: exit %d, stderr %q", code, stderr)
	}
	code, _, refused := execute(t, nextCommand(t, stderr, "writes")...)
	if code != cli.ExitCouldNot || !strings.HasPrefix(refused, "costroid: this directory is in no git repository\n") || !strings.Contains(refused, "Run costroid init inside your repository.") {
		t.Errorf("demo's next step in a directory that is no repository: exit %d, stderr %q", code, refused)
	}
	// init asks git where the repository is. Nothing after it runs a program.
	t.Setenv("PATH", t.TempDir())

	code, stdout, stderr = execute(t, "demo", "--out", "rows.jsonl")
	if code != 0 || stdout != "" || lineWith(stderr, "Next: ") != "Next: costroid policy --rows rows.jsonl gives the verdict on these rows." {
		t.Fatalf("demo --out: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	gives := nextCommand(t, stderr, "gives")

	if code, stdout, stderr := execute(t, "validate"); code != 0 || stdout != "costroid.yml: no file, so the defaults apply\n" || stderr != "" {
		t.Errorf("validate with no file: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	code, stdout, stderr = execute(t, gives...)
	const noFile = "No rule applied: there is no costroid.yml in this directory, and the defaults set no budget and no limit. Set policy.run_budget_usd to hold each run to a budget.\n"
	sentence := "No budget set: " + figure + ". No rule decides this check."
	if code != 0 || stderr != note || stdout != noFile+sentence+"\n" {
		t.Errorf("costroid %s: exit %d, stderr %q, stdout:\n%s", strings.Join(gives, " "), code, stderr, stdout)
	}
	code, stdout, stderr = execute(t, "report", "--preview", "--rows", "rows.jsonl")
	if code != 0 || stderr != note+sentence+"\n" ||
		!strings.Contains(stdout, "**"+sentence+"**\n\nThese figures are from the demo's recorded run, and are no spend of yours.\n\n") {
		t.Errorf("report --preview: exit %d, stderr %q, stdout:\n%s", code, stderr, stdout)
	}

	for budget, verdict := range map[string]string{
		"0.01": "Over budget, warn-only: " + figure + ", over the USD 0.01 run budget. After the warn-only period this fails the check.",
		"5":    "Within budget, by the job's own figures: " + figure + " of the USD 5.00 run budget. Nothing outside the job checked the figures, so the check is neutral.",
	} {
		writeFile(t, configFile, "policy:\n  run_budget_usd: \""+budget+"\"\n")
		code, stdout, stderr := execute(t, "validate")
		if code != 0 || stdout != "costroid.yml: valid\n" || stderr != nextAfterValidate+"\n" {
			t.Fatalf("validate, budget %s: exit %d, stdout %q, stderr %q", budget, code, stdout, stderr)
		}
		writes := nextCommand(t, stderr, "writes")
		if writes[len(writes)-1] != "FILE" {
			t.Fatalf("validate names costroid %s, and the reader has no file to name yet", strings.Join(writes, " "))
		}
		writes[len(writes)-1] = "budget-" + budget + ".jsonl"
		code, stdout, stderr = execute(t, writes...)
		if code != 0 || stdout != "" {
			t.Fatalf("costroid %s: exit %d, stderr %q", strings.Join(writes, " "), code, stderr)
		}
		holds := nextCommand(t, stderr, "holds")
		code, stdout, stderr = execute(t, holds...)
		if code != 0 || lastLine(stdout) != verdict || !strings.HasPrefix(stderr, strings.Replace(note, "rows.jsonl", writes[len(writes)-1], 1)) {
			t.Errorf("costroid %s, budget %s: exit %d, stderr %q, stdout:\n%s", strings.Join(holds, " "), budget, code, stderr, stdout)
		}
		if code, _, stderr := execute(t, "report", "--preview", "--rows", "rows.jsonl"); code != 0 || lastLine(stderr) != verdict {
			t.Errorf("report --preview, budget %s: exit %d, stderr %q", budget, code, stderr)
		}
	}
	if left, err := os.ReadDir(home); err != nil || len(left) != 0 {
		t.Errorf("the walk left %v in the home directory: %v", left, err)
	}

	typed := "costroid demo --out rows.jsonl\ncostroid policy --rows rows.jsonl\ncostroid report --preview --rows rows.jsonl"
	if len(commandsShown) != 1 || commandsShown[0] != typed {
		t.Errorf("docs/configuration.md does not show the commands of this walk:\n%s", strings.Join(commandsShown, "\n"))
	}
	writeFile(t, configFile, "policy:\n  run_budget_usd: \"0.01\"\n")
	_, printed := executeOnOneStream(t, "policy", "--rows", "rows.jsonl")
	if len(outputShown) != 1 || outputShown[0]+"\n" != printed {
		t.Errorf("docs/configuration.md does not show what policy prints under a budget of USD 0.01:\n%s", printed)
	}
}

// TestDemoOutMakesTheFoldersItsPathNames writes the rows to a file under two
// folders that are not there. demo makes them, and its help and the
// configuration page both say it does.
func TestDemoOutMakesTheFoldersItsPathNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "made", "too", "rows.jsonl")
	if code, stdout, stderr := execute(t, "demo", "--out", path); code != 0 || stdout != "" {
		t.Fatalf("demo --out under missing folders: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("demo --out wrote no file under missing folders: %v", err)
	}
	const said = "folder on FILE's path that is not there is made"
	_, help, _ := execute(t, "demo", "--help")
	if !strings.Contains(strings.Join(strings.Fields(help), " "), said) {
		t.Errorf("demo --help does not say that --out makes the folders on its path")
	}
	page := strings.Join(strings.Fields(readFile(t, "../../docs/configuration.md")), " ")
	if !strings.Contains(page, "A folder on its path that is not there is made.") {
		t.Errorf("docs/configuration.md does not say that demo --out makes the folders on its path")
	}
}
