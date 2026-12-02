package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/comment"
)

// TestPolicysObjectSaysWhoseRowsItJudged prints costroid policy --json on the
// rows demo --out writes and on the same rows without their mark, at one
// time and under one budget the run exceeds. The first object states
// rows_origin recording and the second states it null, and nothing else
// differs: the verdict is the same verdict. Both are costroid.policy/0.2 and
// hold to its schema, which refuses the object without the key, and with a
// value the key does not take.
func TestPolicysObjectSaysWhoseRowsItJudged(t *testing.T) {
	clearCI(t)
	schema := objectSchema(t, "policy")
	dir := t.TempDir()
	recorded, own := demoOut(t), filepath.Join(dir, "own.jsonl")
	writeFile(t, own, demoRows)
	budget := filepath.Join(dir, "budget.yml")
	writeFile(t, budget, "policy:\n  run_budget_usd: \"0.01\"\n")
	printed := func(rows string) string {
		t.Helper()
		code, stdout, stderr := execute(t, "policy", "--rows", rows, "--config", budget, "--at", "2026-12-02T09:00:00Z", "--json")
		if code != 0 || !strings.HasPrefix(stdout, "{\n  \"schema\": \"costroid.policy/0.2\",\n  \"rows_origin\": ") || !strings.Contains(stdout, `"cost_usd": "`+demoTotal+`"`) {
			t.Fatalf("policy --rows %s --json: exit %d, stderr %q, stdout:\n%s", rows, code, stderr, stdout)
		}
		if err := validObject(schema, stdout); err != nil {
			t.Errorf("the schema of costroid.policy/0.2 rejects what the command prints: %v\n%s", err, stdout)
		}
		return stdout
	}
	const stated, unstated = `"rows_origin": "recording",`, `"rows_origin": null,`
	recording, run := printed(recorded), printed(own)
	if strings.Count(recording, stated) != 1 || strings.Count(run, unstated) != 1 || strings.Replace(recording, stated, unstated, 1) != run {
		t.Errorf("the object of a recording is\n%s\nand of the same rows as a run's own\n%s", recording, run)
	}
	for name, object := range map[string]string{
		"without the key":             strings.Replace(run, "  "+unstated+"\n", "", 1),
		"under a value it never took": strings.Replace(run, unstated, `"rows_origin": "developer_machine",`, 1),
	} {
		if object == run || validObject(schema, object) == nil {
			t.Errorf("the schema takes the object %s:\n%s", name, object)
		}
	}
}

// TestTheAgentsPageNamesTheNewestResultVersion holds the first paragraph of
// docs/agents.md, which names the result object's contract, to the newest
// version this build writes, so the page follows the next version.
func TestTheAgentsPageNamesTheNewestResultVersion(t *testing.T) {
	written := comment.WrittenSchemas()
	_, newest, _ := strings.Cut(written[len(written)-1], "/")
	opening, _, _ := strings.Cut(readFile(t, filepath.Join(repositoryRoot, "docs", "agents.md")), "\n## ")
	if link := "[`result/v" + newest + "`](https://github.com/Costroid/costroid-schemas/tree/main/result/v" + newest + ")"; !strings.Contains(opening, "whose newest version is "+link) {
		t.Errorf("docs/agents.md opens without naming %s as the newest version of the result object's contract:\n%s", link, opening)
	}
}
