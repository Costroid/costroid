package main

import (
	"bytes"
	"context"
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

// endedOn lists catalog 0.4.6's models whose every price ended by a day, the
// last of them after the sheets were read on 2026-12-06, as version and doctor
// say each: none from the day the sheets were read, though Cursor's price for
// GPT-5.6 Sol ended on 2026-11-22, GitHub Copilot's for Gemini 4 Argon on
// 2026-12-01 until its price from 2026-12-03, GitHub Copilot's fast mode for
// Claude Opus 4.8, whose standard price holds, on 2026-12-02, and Google's
// Contributor tier for Gemini 4 Argon, whose other tiers hold, on 2026-12-15;
// and the eight models whose prices end on 2027-01-01 from that day.
var endedOn = map[string][]string{
	"2026-11-21": nil,
	"2026-11-30": nil,
	"2026-12-01": nil,
	"2026-12-02": nil,
	"2026-12-03": nil,
	"2026-12-06": nil,
	"2026-12-15": nil,
	"2026-12-31": nil,
	"2027-01-01": {
		"catalog 0.4.6's price for gemini-3.8-flash on GitHub ended on 2027-01-01, so the fallback tier prices it",
		"catalog 0.4.6's price for gpt-6-astra-healthcare on OpenAI ended on 2027-01-01, so the fallback tier prices it",
		"catalog 0.4.6's price for gpt-6-astra-law on OpenAI ended on 2027-01-01, so the fallback tier prices it",
		"catalog 0.4.6's price for gpt-6-rosalind on OpenAI ended on 2027-01-01, so the fallback tier prices it",
		"catalog 0.4.6's price for gpt-6.1-sol-healthcare on OpenAI ended on 2027-01-01, so the fallback tier prices it",
		"catalog 0.4.6's price for gpt-6.2-astra-healthcare on OpenAI ended on 2027-01-01, so the fallback tier prices it",
		"catalog 0.4.6's price for gpt-6.2-astra-law on OpenAI ended on 2027-01-01, so the fallback tier prices it",
		"catalog 0.4.6's price for gpt-6.2-sol-healthcare on OpenAI ended on 2027-01-01, so the fallback tier prices it",
	},
}

// endedFix is the next step each line names.
const endedFix = "install the newest release, as README.md#install shows; if this line remains, the provider states no later price"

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
	if line := strings.TrimSuffix(shown[0], "\n"); len(shown) != 1 || line != "costroid: warning: "+endedOn["2027-01-01"][3]+": "+endedFix {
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

// TestDoctorWarnsOfEachPriceThatEnded runs doctor on a repository with
// nothing to fix, on a day on each side of each end in catalog 0.4.6. Each
// model whose every price ended by the day is a warn line under the binary's
// own, never a fail, so doctor still exits 0.
func TestDoctorWarnsOfEachPriceThatEnded(t *testing.T) {
	if catalogdata.Version != "0.4.6" {
		t.Fatalf("the days of this test are catalog 0.4.6's, and the binary carries %s: state the new catalog's", catalogdata.Version)
	}
	clearCI(t)
	root := initialized(t, "github")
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
	}
}
