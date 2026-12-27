package recipelint

import (
	"path/filepath"
	"strings"
	"testing"
)

// The tests the gh-aw follow-up recipe makes of whose run ended, one where it
// keeps the rows and one where it sends them.
const (
	keepTest = "        if: " + ownRunTest + "\n"
	sendTest = "      && " + ownRunTest + "\n"
	readTest = "    if: github.event.workflow_run.conclusion != 'skipped'\n"
	sendIf   = "      always() && needs.read.result != 'skipped'\n"
)

// TestAFollowUpThatSendsAForksRowsIsRefused holds both profiles to a high
// finding on the job that sends, in a copy of the gh-aw recipe made before it
// tested whose run ended. One test is enough, wherever it closes the way.
func TestAFollowUpThatSendsAForksRowsIsRefused(t *testing.T) {
	shipped := read(t, filepath.Join(recipesDir, ghAwFollowUpRecipe))
	change := func(source string, pairs ...string) string {
		t.Helper()
		for n := 0; n < len(pairs); n += 2 {
			if strings.Count(source, pairs[n]) != 1 {
				t.Fatalf("the recipe holds %q %d times", pairs[n], strings.Count(source, pairs[n]))
			}
			source = strings.Replace(source, pairs[n], pairs[n+1], 1)
		}
		return source
	}
	old := change(shipped, keepTest, "", sendTest, "")
	sending := func(test string) string { return change(old, sendIf, sendIf+"      && "+test+"\n") }
	const head = "github.event.workflow_run.head_repository"
	script := old[:strings.LastIndex(old, "      - uses:")] + "      - run: costroid export --rows costroid-rows.jsonl\n"
	for name, tc := range map[string]struct {
		source  string
		refused bool
	}{
		"as shipped":                           {shipped, false},
		"a copy from before":                   {old, true},
		"the test where the rows are kept":     {change(old, "      - name: Keep the rows\n", "      - name: Keep the rows\n"+keepTest), false},
		"the test where the rows are sent":     {sending(ownRunTest), false},
		"the test on the job that reads":       {change(old, readTest, "    if: "+ownRunTest+"\n"), false},
		"the test the other way round":         {sending("github.repository == " + head + ".full_name"), false},
		"the ids":                              {sending(head + ".id == github.repository_id"), false},
		"no fork":                              {sending("!" + head + ".fork"), false},
		"a schedule's run":                     {sending("github.event.workflow_run.event == 'schedule'"), false},
		"no pull request's run":                {sending("github.event.workflow_run.event != 'pull_request'"), false},
		"a pull request's run":                 {sending("github.event.workflow_run.event == 'pull_request'"), true},
		"a schedule's or a pull request's run": {sending("(github.event.workflow_run.event == 'schedule' || github.event.workflow_run.event == 'pull_request')"), true},
		"a fork's run alone":                   {sending(head + ".full_name != github.repository"), true},
		"a run on a branch":                    {sending("github.event.workflow_run.head_branch == 'main'"), true},
		"costroid export in a script":          {script, true},
		"costroid export into a file":          {change(script, "--rows costroid-rows.jsonl", "--rows costroid-rows.jsonl --format vantage --out rows.csv"), false},
		"no rows of the finished run":          {strings.ReplaceAll(old, "github.event.workflow_run.id", "github.run_id"), false},
		"another event":                        {change(old, "  workflow_run:\n", "  workflow_call:\n"), false},
	} {
		t.Run(name, func(t *testing.T) {
			for profile, report := range map[string]Report{
				"lint":         LintCustomer("costroid-gh-aw.yml", []byte(tc.source)),
				"lint-recipes": LintBytes("costroid-gh-aw.yml", []byte(tc.source)),
			} {
				var flagged []Finding
				for _, finding := range report.Findings {
					if finding.Rule == RuleFollowUpForkRows {
						flagged = append(flagged, finding)
					}
				}
				if (len(flagged) == 1) != tc.refused || len(flagged) > 1 {
					t.Fatalf("%s: refused %v, want %v: %v", profile, flagged, tc.refused, report.Findings)
				}
				if !tc.refused {
					continue
				}
				if line := strings.Split(tc.source, "\n")[flagged[0].Line-1]; line != "  ingest:" || profile == "lint" && flagged[0].Severity != High ||
					!strings.Contains(flagged[0].Message, "copy recipes/github-gh-aw-follow-up.yml again") {
					t.Errorf("%s: the finding stands on %q: %+v", profile, line, flagged[0])
				}
			}
		})
	}
}

// TestAFollowUpWithAnAgentOfItsOwnSendsItsOwnRows holds a follow-up that runs
// an agent and sends that agent's rows to no such finding: no file of the
// finished run is in them.
func TestAFollowUpWithAnAgentOfItsOwnSendsItsOwnRows(t *testing.T) {
	const source = `on: {workflow_run: {workflows: [ci], types: [completed]}}
jobs:
  agent:
    steps:
      - run: gh run view "$RUN" --log-failed > failed.log
        env: {RUN: "${{ github.event.workflow_run.id }}"}
  ingest:
    needs: agent
    steps:
      - uses: Costroid/costroid/action@2dff00a75c4abcc1f3ae8d29ab36b9605ddb1281
        with: {stage: ingest}
`
	for _, finding := range LintCustomer("fix.yml", []byte(source)).Findings {
		if finding.Rule == RuleFollowUpForkRows {
			t.Errorf("refused: %v", finding)
		}
	}
}

// TestTheLintPageNamesTheRuleOnAForksRows holds docs/lint.md to the rule.
func TestTheLintPageNamesTheRuleOnAForksRows(t *testing.T) {
	if !strings.Contains(read(t, lintDoc), "\n| high     | `"+RuleFollowUpForkRows+"`") {
		t.Errorf("docs/lint.md has no high row for %s", RuleFollowUpForkRows)
	}
}
