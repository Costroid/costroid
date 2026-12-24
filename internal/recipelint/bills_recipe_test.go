package recipelint

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const billsRecipe = "github-bills.yml"

// TestOnlyTheStepThatBringsTheBillGetsTheAdminKey holds the recipe to what its
// header and the guide say: each admin key stands in one step's environment
// beside the token that sends the bill, in a job of the environment the guide
// names that can do nothing on GitHub.
func TestOnlyTheStepThatBringsTheBillGetsTheAdminKey(t *testing.T) {
	root := document(t, read(t, filepath.Join(recipesDir, billsRecipe)))
	if names := eventNames(field(root, "on")); !slices.Equal(names, []string{"schedule", "workflow_dispatch"}) {
		t.Errorf("the recipe runs on %v", names)
	}
	holds := map[string][]string{}
	for _, job := range entries(field(root, "jobs")) {
		if name := scalarField(job.value, "environment"); name != "costroid-bills" {
			t.Errorf("the job %s names the environment %q", job.key.Value, name)
		}
		if permissions := field(job.value, "permissions"); permissions == nil || len(grants(permissions)) != 0 {
			t.Errorf("the job %s holds %v on GitHub, want nothing", job.key.Value, grants(permissions))
		}
		for _, step := range sequence(field(job.value, "steps")) {
			for _, secret := range strings.Split(text(step), "secrets.")[1:] {
				name, _, _ := strings.Cut(secret, " ")
				holds[name] = append(holds[name], job.key.Value+": "+scalarField(step, "name"))
			}
		}
	}
	want := map[string][]string{
		"ANTHROPIC_ADMIN_KEY":  {"anthropic: Bring the bill"},
		"OPENAI_ADMIN_KEY":     {"openai: Bring the bill"},
		"COSTROID_BILLS_TOKEN": {"anthropic: Bring the bill", "openai: Bring the bill"},
		"COSTROID_BILLS_TEAMS": {"anthropic: Bring the bill"},
	}
	if !maps.EqualFunc(holds, want, slices.Equal) {
		t.Errorf("the secrets go to %v, want %v", holds, want)
	}
}

// TestABillJobRunsForTheDefaultBranchAlone takes the jobs that hold an admin
// key past their least, one edit at a time.
func TestABillJobRunsForTheDefaultBranchAlone(t *testing.T) {
	source := read(t, filepath.Join(recipesDir, billsRecipe))
	// The recipe's two jobs are alike, so each edit is made to the first.
	source, _, _ = strings.Cut(source, "\n  openai:\n")
	const (
		branch = "    if: >-\n      (github.event_name == 'schedule'\n      || github.ref == format('refs/heads/{0}', github.event.repository.default_branch))\n"
		key    = "          ANTHROPIC_ADMIN_KEY: ${{ secrets.ANTHROPIC_ADMIN_KEY }}\n"
		bring  = "      - name: Bring the bill\n"
		admits = "    environment: costroid-bills\n"
	)
	for _, change := range []edit{
		{"a pull_request event", "  workflow_dispatch:\n", "  workflow_dispatch:\n  pull_request:\n", RuleBillJob},
		{"a push event", "  workflow_dispatch:\n", "  push:\n", RuleBillJob},
		{"no default branch", branch, "", RuleBillJob},
		{"no environment", admits, "", RuleBillJob},
		{"an agent", bring, "      - run: claude -p hello\n" + bring, RuleBillJob},
		{"no key on the step", key, "", RuleBillJob},
		{"a key in the file", key, "          ANTHROPIC_ADMIN_KEY: not-a-secret\n", RuleBillJob},
	} {
		t.Run(change.name, func(t *testing.T) { expectRule(t, source, change) })
	}
}
