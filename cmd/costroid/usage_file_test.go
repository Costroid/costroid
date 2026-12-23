package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

// TestTheUsageFileBesideThePlanIsReadAndNamed prices a plan in a directory of
// its own with a usage file at the root, one beside the plan, both, and none.
// The root's is read first, and the log and the comment name the one that was.
func TestTheUsageFileBesideThePlanIsReadAndNamed(t *testing.T) {
	bundle, text := estimatetest.Bundle(t), readFile(t, goldenPlan(t, "update"))
	atRoot, beside := defaultUsageFile, filepath.Join("infra", defaultUsageFile)
	for name, c := range map[string]struct {
		files          map[string]string
		read, quantity string
	}{
		"none":            {nil, "", ""},
		"at the root":     {map[string]string{atRoot: "100"}, atRoot, "100"},
		"beside the plan": {map[string]string{beside: "200"}, beside, "200"},
		"both":            {map[string]string{atRoot: "100", beside: "200"}, atRoot, "100"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if err := os.Mkdir("infra", 0o755); err != nil {
				t.Fatal(err)
			}
			plan := filepath.Join("infra", "plan.json")
			write := func(path, text string) {
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			write(plan, text)
			for path, gigabytes := range c.files {
				write(path, "version: 1\nresources:\n  aws_nat_gateway.main:\n    data_processed_gb: "+gigabytes+"\n")
			}
			code, _, stderr := execute(t, "infra", "estimate", "--plan", plan, "--prices", bundle, "--out", "rows.jsonl")
			if code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			comment, _ := previewed(t, "rows.jsonl")
			if c.read == "" {
				if strings.Contains(stderr, "read the usage file") || strings.Contains(comment, "The estimate read") {
					t.Errorf("a usage file is named and there is none:\n%s\n%s", stderr, comment)
				}
				return
			}
			if !strings.Contains(stderr, "costroid: read the usage file "+c.read+"\n") || !strings.Contains(comment, "\nThe estimate read the usage file `"+c.read+"`.\n") {
				t.Errorf("neither names %s:\n%s\n%s", c.read, stderr, comment)
			}
			if rows := readFile(t, "rows.jsonl"); !strings.Contains(rows, `"PricingQuantity":"`+c.quantity+`"`) {
				t.Errorf("no row holds the %s GB of %s:\n%s", c.quantity, c.read, rows)
			}
			// The command that writes the file adds to the one that is read.
			if code, stdout, stderr := execute(t, "infra", "usage", "--plan", plan); code != 0 || !strings.Contains(stdout, " to "+c.read+", ") && !strings.HasPrefix(stdout, c.read+" names every key") {
				t.Errorf("infra usage: exit %d: %s%s", code, stdout, stderr)
			}
		})
	}
}
