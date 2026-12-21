package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	catalogdata "github.com/Costroid/costroid/catalog"
	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/docstest"
)

// catalogRead is the day the tests' version and doctor read the embedded
// catalog's ended prices on: the day its sheets were read, before any price
// in them ended. A test that means another day states it. It is read on its
// first use and never when the binary starts: the binary also starts as a
// customer pack's child, which has two seconds to answer, and as main for
// the tests that run a command, and neither reads a sheet for this.
var catalogRead = sync.OnceValue(func() time.Time {
	day, known := catalog.PricesRead(catalogdata.Version)
	read, err := time.Parse(time.DateOnly, day)
	if !known || err != nil {
		panic("the embedded catalog states no day its prices were read")
	}
	return read
})

// endedOn lists catalog 0.4.6's models whose every price ended by a day, and
// the service tiers of its other models whose every price in the tier did, the
// last of them after the sheets were read on 2026-12-06, as version and doctor
// say each: none from the day the sheets were read, though Cursor's price for
// GPT-5.6 Sol ended on 2026-11-22, GitHub Copilot's for Gemini 4 Argon on
// 2026-12-01 until its price from 2026-12-03, and GitHub Copilot's fast mode
// for Claude Opus 4.8, whose standard price holds, on 2026-12-02; Google's
// contributor tier for Gemini 4 Argon, whose other tiers hold, from
// 2026-12-15; and the eight models whose prices end on 2027-01-01 from that
// day.
var endedOn = map[string][]string{
	"2026-11-21": nil,
	"2026-11-30": nil,
	"2026-12-01": nil,
	"2026-12-02": nil,
	"2026-12-03": nil,
	"2026-12-06": nil,
	"2026-12-15": {argonContributorLapsed},
	"2026-12-31": {argonContributorLapsed},
	"2027-01-01": {
		"catalog 0.4.6's price for gemini-3.8-flash on GitHub ended on 2027-01-01, so the fallback tier prices it",
		argonContributorLapsed,
		"catalog 0.4.6's price for gpt-6-astra-healthcare on OpenAI ended on 2027-01-01, so the fallback tier prices it",
		"catalog 0.4.6's price for gpt-6-astra-law on OpenAI ended on 2027-01-01, so the fallback tier prices it",
		"catalog 0.4.6's price for gpt-6-rosalind on OpenAI ended on 2027-01-01, so the fallback tier prices it",
		"catalog 0.4.6's price for gpt-6.1-sol-healthcare on OpenAI ended on 2027-01-01, so the fallback tier prices it",
		"catalog 0.4.6's price for gpt-6.2-astra-healthcare on OpenAI ended on 2027-01-01, so the fallback tier prices it",
		"catalog 0.4.6's price for gpt-6.2-astra-law on OpenAI ended on 2027-01-01, so the fallback tier prices it",
		"catalog 0.4.6's price for gpt-6.2-sol-healthcare on OpenAI ended on 2027-01-01, so the fallback tier prices it",
	},
}

// argonContributorLapsed is the line for Gemini 4 Argon's contributor tier on
// Google, whose every price ends on 2026-12-15 while its other tiers' hold.
const argonContributorLapsed = "catalog 0.4.6's price for gemini-4-argon on Google in the contributor service tier ended on 2026-12-15, so the fallback tier prices the model's requests in that service tier"

// endedFix is the next step each line names.
const endedFix = "install the newest release, as https://docs.costroid.com/install shows; if this line remains, the provider states no later price"

func onDay(t *testing.T, day string) time.Time {
	t.Helper()
	at, err := time.Parse(time.DateOnly, day)
	if err != nil {
		t.Fatal(err)
	}
	return at.Add(12 * time.Hour)
}

// TestVersionWarnsOfEachPriceThatEnded runs version --verbose, version,
// --version and version --json on a day on each side of each end in catalog
// 0.4.6. Under --verbose each model whose every price ended by the day is one
// warning on stderr, with the day and the next step. The other three, which
// scripts and job logs read, say nothing of it. Every exit code and stdout is
// what it is on a day with none. The line docs/catalog.md shows is one of
// the warnings.
func TestVersionWarnsOfEachPriceThatEnded(t *testing.T) {
	if catalogdata.Version != "0.4.6" {
		t.Fatalf("the days of this test are catalog 0.4.6's, and the binary carries %s: state the new catalog's", catalogdata.Version)
	}
	running := catalogClock
	t.Cleanup(func() { catalogClock = running })
	want := map[string]string{}
	for _, args := range [][]string{{"version", "--verbose"}, {"version"}, {"--version"}, {"version", "--json"}} {
		catalogClock = catalogRead
		_, want[strings.Join(args, " ")], _ = execute(t, args...)
	}
	shown := docstest.At(t, repositoryRoot, docstest.Place{Page: "docs/catalog.md", Heading: "A price that ended", Language: "text"})
	if line := strings.TrimSuffix(shown[0], "\n"); len(shown) != 1 || line != "costroid: warning: "+endedOn["2027-01-01"][4]+": "+endedFix {
		t.Errorf("docs/catalog.md shows %q, which version does not print", shown)
	}
	for day, lines := range endedOn {
		catalogClock = func() time.Time { return onDay(t, day) }
		said := ""
		for _, line := range lines {
			said += "costroid: warning: " + line + ": " + endedFix + "\n"
		}
		for _, args := range [][]string{{"version", "--verbose"}, {"version"}, {"--version"}, {"version", "--json"}} {
			code, stdout, stderr := execute(t, args...)
			name, warned := strings.Join(args, " "), ""
			if name == "version --verbose" {
				warned = said
			}
			if code != 0 || stdout != want[name] || stderr != warned {
				t.Errorf("%s on %s: exit %d, stdout %q, stderr %q; want exit 0, stdout %q, stderr %q", name, day, code, stdout, stderr, want[name], warned)
			}
		}
	}
}

// nameModels adds a workflow that names each model to the repository.
func nameModels(t *testing.T, root string, models ...string) {
	t.Helper()
	workflow := "on: workflow_dispatch\njobs:\n"
	for index, model := range models {
		workflow += fmt.Sprintf("  job%d:\n    runs-on: ubuntu-24.04\n    env:\n      ANTHROPIC_MODEL: %s\n    steps:\n      - run: make\n", index, model)
	}
	writeFile(t, filepath.Join(root, workflowDir, "models.yml"), workflow)
}

// endedModel is the model an ended line names.
var endedModel = regexp.MustCompile(`price for (\S+) on `)

// TestDoctorWarnsOfEachPriceThatEnded runs doctor on a day on each side of
// each end in catalog 0.4.6, in a repository with nothing to fix. Where the
// workflows name the models, each whose every price ended by the day is a
// warn line under the binary's own, never a fail, so doctor still exits 0.
// Where they name none, one ok line counts them in place of the warnings.
func TestDoctorWarnsOfEachPriceThatEnded(t *testing.T) {
	if catalogdata.Version != "0.4.6" {
		t.Fatalf("the days of this test are catalog 0.4.6's, and the binary carries %s: state the new catalog's", catalogdata.Version)
	}
	clearCI(t)
	root, silent := initialized(t, "github"), initialized(t, "github")
	var models []string
	for _, lines := range endedOn {
		for _, line := range lines {
			models = append(models, endedModel.FindStringSubmatch(line)[1])
		}
	}
	slices.Sort(models)
	nameModels(t, root, slices.Compact(models)...)
	for day, lines := range endedOn {
		host := ghHost("ANTHROPIC_API_KEY\n", "").host()
		host.now = func() time.Time { return onDay(t, day) }
		var stdout, stderr bytes.Buffer
		code := doctor(context.Background(), root, releaseBuild, host, nil, &stdout, &stderr)
		printed := strings.Split(stdout.String(), "\n")
		if code != 0 || len(printed) < len(lines)+1 || !strings.HasPrefix(printed[0], "ok: costroid ") {
			t.Fatalf("%s: exit %d:\n%s%s", day, code, stdout.String(), stderr.String())
		}
		for index, line := range lines {
			if want := "warn: " + line + ": " + endedFix; printed[1+index] != want {
				t.Errorf("%s: line %d reads %q, want %q", day, 2+index, printed[1+index], want)
			}
		}
		if next := printed[1+len(lines)]; strings.Contains(next, "price for") {
			t.Errorf("%s: one more ended line: %q", day, next)
		}
		if count := strings.Count(stdout.String(), "\nwarn: "); count != len(lines) || strings.Contains(stdout.String(), "fail: ") {
			t.Errorf("%s: %d warn lines, want %d and no fail:\n%s", day, count, len(lines), stdout.String())
		}

		want := map[int]string{
			0: "",
			1: "ok: 1 price of catalog 0.4.6 ended, for a model no workflow here names: costroid version --verbose names it",
		}[min(len(lines), 2)]
		if len(lines) > 1 {
			want = fmt.Sprintf("ok: %d prices of catalog 0.4.6 ended, each for a model no workflow here names: costroid version --verbose names them", len(lines))
		}
		stdout.Reset()
		code = doctor(context.Background(), silent, releaseBuild, host, nil, &stdout, &stderr)
		second := strings.Split(stdout.String(), "\n")[1]
		if code != 0 || strings.Contains(stdout.String(), "warn: ") || want != "" && second != want || want == "" && strings.Contains(stdout.String(), " ended, ") {
			t.Errorf("%s, no model named: exit %d, want the line %q and no warning:\n%s", day, code, want, stdout.String())
		}
	}
}

// TestDoctorAndVersionNameALapsedTier runs version and doctor on 2026-12-14
// and 2026-12-15, the day every price of Gemini 4 Argon's contributor tier on
// Google ends while its other tiers' prices hold. On 2026-12-14 neither says
// anything of it. On 2026-12-15 version --verbose adds the tier's line to
// stderr and exits 0, and the plain version, --version and version --json
// print what they print the day before. doctor adds it as a warn line under
// the binary's own, in its table and in its --json object, one more warn and
// no fail, and exits 0 as on the day before. docs/catalog.md shows the line
// under its heading, and docs/troubleshooting.md quotes it, and doctor's, in
// rows that a model's line does not fill.
func TestDoctorAndVersionNameALapsedTier(t *testing.T) {
	if catalogdata.Version != "0.4.6" {
		t.Fatalf("the days of this test are catalog 0.4.6's, and the binary carries %s: state the new catalog's", catalogdata.Version)
	}
	running := catalogClock
	t.Cleanup(func() { catalogClock = running })
	warned := "costroid: warning: " + argonContributorLapsed + ": " + endedFix + "\n"
	type printed struct {
		code           int
		stdout, stderr string
	}
	versionOn := func(on string) map[string]printed {
		catalogClock = func() time.Time { return onDay(t, on) }
		said := map[string]printed{}
		for _, args := range [][]string{{"version", "--verbose"}, {"version"}, {"--version"}, {"version", "--json"}} {
			code, stdout, stderr := execute(t, args...)
			said[strings.Join(args, " ")] = printed{code, stdout, stderr}
		}
		return said
	}
	before, after := versionOn("2026-12-14"), versionOn("2026-12-15")
	for name, was := range before {
		want := was
		if name == "version --verbose" {
			want.stderr = warned
		}
		if was.code != 0 || was.stderr != "" || after[name] != want {
			t.Errorf("%s: on 2026-12-14 %+v, on 2026-12-15 %+v; want exit 0 and nothing on stderr, then %+v", name, was, after[name], want)
		}
	}

	clearCI(t)
	root := initialized(t, "github")
	nameModels(t, root, "gemini-4-argon")
	line := "warn: " + argonContributorLapsed + ": " + endedFix
	doctorOn := func(on string, args ...string) (int, string) {
		host := ghHost("ANTHROPIC_API_KEY\n", "").host()
		host.now = func() time.Time { return onDay(t, on) }
		var stdout, stderr bytes.Buffer
		code := doctor(context.Background(), root, releaseBuild, host, args, &stdout, &stderr)
		return code, stdout.String()
	}
	beforeCode, beforeTable := doctorOn("2026-12-14")
	afterCode, afterTable := doctorOn("2026-12-15")
	if beforeCode != 0 || afterCode != 0 || strings.Contains(beforeTable, "price for") {
		t.Fatalf("doctor exits %d on 2026-12-14 and %d on 2026-12-15, and on 2026-12-14 prints:\n%s", beforeCode, afterCode, beforeTable)
	}
	first, rest, _ := strings.Cut(beforeTable, "\n")
	count := strings.Replace(rest, "costroid: doctor: 0 fail, 0 warn,", "costroid: doctor: 0 fail, 1 warn,", 1)
	if want := first + "\n" + line + "\n" + count; afterTable != want || count == rest {
		t.Errorf("doctor on 2026-12-15 prints:\n%swant:\n%s", afterTable, want)
	}
	for on, warns := range map[string]int{"2026-12-14": 0, "2026-12-15": 1} {
		code, printed := doctorOn(on, "--json")
		var found checkup
		if err := json.Unmarshal([]byte(printed), &found); err != nil || code != 0 {
			t.Fatalf("doctor --json on %s: exit %d, %v:\n%s", on, code, err, printed)
		}
		named := slices.Contains(found.Checks, doctorCheck{Status: verdictWarn, Line: line})
		if named != (warns == 1) || found.Count.Warn != warns || found.Count.Fail != 0 {
			t.Errorf("doctor --json on %s: %+v; want %d warn, no fail, and the tier's line %t", on, found, warns, warns == 1)
		}
	}

	shown := docstest.At(t, repositoryRoot, docstest.Place{Page: "docs/catalog.md", Heading: "A service tier that ended", Language: "text"})
	if len(shown) != 1 || strings.TrimSuffix(shown[0], "\n") != strings.TrimSuffix(warned, "\n") {
		t.Errorf("docs/catalog.md shows %q, which version does not print", shown)
	}
	quoted := regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(readFile(t, troubleshootingPage), -1)
	for _, printed := range []string{strings.TrimSuffix(warned, "\n"), "warn: " + argonContributorLapsed} {
		var rows []string
		for _, quote := range quoted {
			if strings.Contains(quote[1], "'s price for <model>") && docstest.Fills(quote[1], printed) {
				rows = append(rows, quote[1])
			}
		}
		if len(rows) != 1 {
			t.Errorf("docs/troubleshooting.md quotes %d price lines that %q fills, want one: %q", len(rows), printed, rows)
		}
	}
}

// TestDoctorReadsAnEndedModelByItsStatedName names the ended model as
// OpenCode does, by its provider and its name, and by the name of a gateway
// that prices.models states. A name stated as another model is not warned of.
func TestDoctorReadsAnEndedModelByItsStatedName(t *testing.T) {
	clearCI(t)
	for name, test := range map[string]struct {
		model, config string
		warned        bool
	}{
		"provider and model": {"google/gemini-4-argon", "", true},
		"a gateway's name":   {"team-argon", "prices:\n  models:\n    - name: team-argon\n      price_as: google/gemini-4-argon\n", true},
		"another model":      {"gemini-4-argon", "prices:\n  models:\n    - name: gemini-4-argon\n      price_as: google/gemini-3.8-flash\n", false},
	} {
		root := initialized(t, "github")
		nameModels(t, root, test.model)
		if test.config != "" {
			writeFile(t, filepath.Join(root, configFile), test.config)
		}
		host := ghHost("ANTHROPIC_API_KEY\n", "").host()
		host.now = func() time.Time { return onDay(t, "2026-12-15") }
		var stdout, stderr bytes.Buffer
		doctor(context.Background(), root, releaseBuild, host, nil, &stdout, &stderr)
		if strings.Contains(stdout.String(), "warn: "+argonContributorLapsed) != test.warned {
			t.Errorf("%s: want the warning %t:\n%s%s", name, test.warned, stdout.String(), stderr.String())
		}
	}
}
