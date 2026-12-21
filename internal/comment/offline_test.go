package comment

import (
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/policy"
)

// TestAnOfflineVerdictSaysWhetherTheFileIsThere holds the line that says no
// rule applied to what costroid validate says of the same directory. With no
// costroid.yml there, costroid policy and a preview say that there is none
// and that the defaults set no budget, and never that a file sets none. With
// a file that sets nothing a rule reads, they name the file. A file --config
// names is named by its path in both. A report in a job reads the base
// branch's file, and says so of that branch: on the pull request that adds
// the file, the branch holds none yet.
func TestAnOfflineVerdictSaysWhetherTheFileIsThere(t *testing.T) {
	const (
		budget = " Set `policy.run_budget_usd` to hold each run to a budget."
		none   = "No rule applied: there is no `costroid.yml` in this directory, and the defaults set no budget and no limit." + budget
		unset  = "No rule applied: `costroid.yml` in this directory sets no budget and no limit." + budget
	)
	absent, found := unheldInput(t, policy.ConfigFile{}), unheldInput(t, policy.ConfigFile{Data: []byte("comment:\n  show_cost: true\n"), Found: true})
	for name, check := range map[string]struct {
		input  Input
		config string
		want   string
	}{
		"no file":             {absent, "costroid.yml", none},
		"a file with no rule": {found, "costroid.yml", unset},
		"no file at a path":   {absent, "base.yml", "No rule applied: there is no `base.yml`, and the defaults set no budget and no limit." + budget},
		"a file at a path":    {found, "base.yml", "No rule applied: `base.yml` sets no budget and no limit." + budget},
	} {
		if lines := VerdictLines(check.input, LocalConfig(check.config)); len(lines) != 1 || lines[0] != check.want {
			t.Errorf("%s: costroid policy prints %q, want %q", name, lines, check.want)
		}
	}
	for name, check := range map[string]struct {
		input   Input
		preview bool
		want    string
	}{
		"a preview with no file":           {absent, true, none},
		"a preview of a file with no rule": {found, true, unset},
		"a job with no file on the base":   {absent, false, "No rule applied: there is no `costroid.yml` on the base branch, and the defaults set no budget and no limit." + budget},
		"a job with a file with no rule":   {found, false, "No rule applied: `costroid.yml` on the base branch sets no budget and no limit." + budget},
	} {
		check.input.Preview = check.preview
		body, err := Comment(check.input)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(body, "\n"+check.want+"\n") || strings.Count(body, "No rule applied") != 1 {
			t.Errorf("%s: the comment does not say %q:\n%s", name, check.want, body)
		}
	}
}

// TestAnOfflineVerdictNamesNoWorkflowOfTheReaders holds the warn-only line of
// a verdict that read no commit for the period's start. costroid policy
// without --workflow-added and a preview ask no host for it, and the reader
// may have no workflow: the line states the rule, says no such commit is
// read, and names the key that ends the period. It never says this workflow.
// A report in a job could not read the commit of its own workflow, and says
// so. A verdict that was given the start says when the period ends, offline
// as in a job.
func TestAnOfflineVerdictNamesNoWorkflowOfTheReaders(t *testing.T) {
	const (
		enforce = " Add `enforce: true` under `policy` in `costroid.yml` to enforce now."
		offline = "Warn-only: for 7 days from the commit that adds the workflow to the base branch, a rule that fails warns, and no such commit is read here." + enforce
		unread  = "Warn-only: the commit that added this workflow to the base branch could not be read, so a rule that fails warns." + enforce
		running = "Warn-only until 2026-11-09 09:00 UTC: for 7 days from the commit that added this workflow to the base branch, a rule that fails warns." + enforce
	)
	over := unheldInput(t, policy.ConfigFile{Data: []byte(overBudget), Found: true})
	if period := over.Verdict.WarnOnly; !period.Active || period.Reason != policy.PeriodStartUnknown {
		t.Fatalf("the verdict's period is %+v, want one whose start was not read", period)
	}
	lines := VerdictLines(over, LocalConfig("costroid.yml"))
	if len(lines) != 1 || lines[0] != offline || strings.Contains(lines[0], "this workflow") {
		t.Errorf("costroid policy prints %q, want %q", lines, offline)
	}
	for name, check := range map[string]struct {
		preview bool
		want    string
	}{"a preview": {true, offline}, "a job": {false, unread}} {
		over.Preview = check.preview
		body, err := Comment(over)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(body, "\n"+check.want+"\n") || strings.Count(body, "Warn-only: ") != 1 {
			t.Errorf("%s: the comment does not say %q:\n%s", name, check.want, body)
		}
	}
	started := withVerdict(t, goldenVerdict(t, overBudget, policy.Unverified, insidePeriod))
	if lines := VerdictLines(started, LocalConfig("costroid.yml")); len(lines) == 0 || lines[0] != running {
		t.Errorf("costroid policy with the period's start prints %q, want %q first", lines, running)
	}
}
