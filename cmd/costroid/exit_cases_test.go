package main

import (
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// exitCase is one way a command ends, the code it ends with, and the words
// docs/exit-codes.md gives that way under that code.
type exitCase struct {
	name  string
	args  []string
	code  int
	words string
}

// codeRow is the row of the exit code page's first table that a code opens.
func codeRow(t *testing.T, page string, code int) string {
	t.Helper()
	for line := range strings.SplitSeq(page, "\n") {
		if strings.HasPrefix(line, "| "+strconv.Itoa(code)+" |") {
			return line
		}
	}
	t.Fatalf("the exit code page has no row for %d", code)
	return ""
}

// TestEachCaseExitsAsTheExitCodesPageSays runs each case docs/exit-codes.md
// names by example, and holds the code the command ends with to the row the
// page names it in. Each wrong command line is refused with 2 before any
// environment variable is read: none that the command needs is set, so a
// command that read one first would end with 125. costroid alone prints its
// usage on stderr. A run that SIGTERM ends exits 143, as the page's section
// on the two signals says.
func TestEachCaseExitsAsTheExitCodesPageSays(t *testing.T) {
	clearCI(t)
	root := gitRepository(t)
	t.Chdir(root)
	writeFile(t, "rows.jsonl", string(readFile(t, filepath.Join(sourceDir, realRows))))
	writeFile(t, "increase.yml", "policy:\n  max_increase_percent: 10\n")
	writeFile(t, "nopack.yml", overBudget)
	writeFile(t, "earlier.jsonl", "")
	writeFile(t, "pack.rego", "package costroid\n")
	for _, variable := range []string{"GITHUB_TOKEN", "GITHUB_REPOSITORY", gatewayURLVar, "COSTROID_GATEWAY_ADMIN_KEY", "COSTROID_GATEWAY_SEALING_KEY"} {
		t.Setenv(variable, "")
	}
	page := string(readFile(t, filepath.Join(sourceDir, exitCodePage)))
	mint := []string{"gateway", "mint", "--url", "https://gateway.example", "--lifetime-minutes", "30", "--max-request-tokens", "1000"}
	for _, test := range []exitCase{
		{"no command", nil, 2, "No command"},
		{"result with a --repo that is no OWNER/NAME", []string{"result", "--repo", "notarepo", "--pr", "1"}, 2, "a `--repo` that is no OWNER/NAME"},
		{"mcp with a --repo that is no OWNER/NAME", []string{"mcp", "--repo", "notarepo"}, 2, "a `--repo` that is no OWNER/NAME"},
		{"gateway mint with a budget of 0", append(mint[:len(mint):len(mint)], "--budget-usd", "0"), 2, "a `--budget-usd` of 0"},
		{"gateway mint with no request in flight allowed", append(mint[:len(mint):len(mint)], "--budget-usd", "5", "--max-parallel-requests", "0"), 2, "a value of the wrong form"},
		{"policy with --history alone beside a baseline rule", []string{"policy", "--rows", "rows.jsonl", "--config", "increase.yml", "--history", "earlier.jsonl"}, 2, "`--history` without `--baseline` where a rule reads a baseline"},
		{"policy with --pack beside a file that names none", []string{"policy", "--rows", "rows.jsonl", "--config", "nopack.yml", "--pack", "pack.rego"}, 2, "`--pack` beside a file that names no pack"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if row := codeRow(t, page, test.code); !strings.Contains(row, test.words) {
				t.Fatalf("the page's row for %d does not say %q:\n%s", test.code, test.words, row)
			}
			code, stdout, stderr := execute(t, test.args...)
			if code != test.code || stdout != "" {
				t.Errorf("exit %d, want %d, stdout %q, stderr:\n%s", code, test.code, stdout, stderr)
			}
			if test.args == nil {
				if stderr != usage.String() || !strings.Contains(page, "`costroid` with no command prints the commands to start with there and exits 2") {
					t.Errorf("costroid alone prints on stderr:\n%s", stderr)
				}
				return
			}
			if lines := strings.Split(strings.TrimSuffix(stderr, "\n"), "\n"); !strings.HasPrefix(lines[0], "costroid: ") || !strings.HasPrefix(lines[len(lines)-1], "Run costroid help") {
				t.Errorf("a wrong command line's lines:\n%s", stderr)
			}
		})
	}
	t.Run("gateway request into a directory that holds a key", func(t *testing.T) {
		const words = "a file in the way, such as the key `costroid gateway request` would write"
		if row := codeRow(t, page, 125); !strings.Contains(row, words) {
			t.Fatalf("the page's row for 125 does not say %q:\n%s", words, row)
		}
		job := newGatewayJob(t)
		job.request(t)
		if code, _, stderr := execute(t, "gateway", "request", "--out", job.dir); code != 125 || !strings.Contains(stderr, "is there already") {
			t.Errorf("exit %d, want 125:\n%s", code, stderr)
		}
	})
	t.Run("infra estimate with no bundle", func(t *testing.T) {
		free := writeTemp(t, "plan.json", `{"format_version":"1.2","terraform_version":"1.17.3","resource_changes":[{"address":"azurerm_resource_group.main","mode":"managed","type":"azurerm_resource_group","provider_name":"registry.terraform.io/hashicorp/azurerm","change":{"actions":["create"],"before":null,"after":{"location":"westeurope"},"after_unknown":{}}}]}`)
		for _, c := range []struct {
			plan, words string
			code        int
		}{
			{free, "`costroid infra estimate` on a plan that needs no price, with or without a bundle", 0},
			{goldenPlan(t, "minimal"), "such as the bundle `costroid infra estimate` needs for the plan", 125},
		} {
			if row := codeRow(t, page, c.code); !strings.Contains(row, c.words) {
				t.Errorf("the page's row for %d does not say %q:\n%s", c.code, c.words, row)
			}
			if code, _, stderr := execute(t, "infra", "estimate", "--plan", c.plan, "--prices", filepath.Join(root, "no-prices")); code != c.code {
				t.Errorf("exit %d, want %d:\n%s", code, c.code, stderr)
			}
		}
	})
	t.Run("run ended by SIGTERM", func(t *testing.T) {
		const section = "exits with the agent's code: 143 when the agent ended on that SIGTERM"
		if !strings.Contains(page, section) {
			t.Fatalf("the page does not say %q", section)
		}
		stream, err := filepath.Abs(filepath.Join(sourceDir, fixtures, "subagent", "stream.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		script := "#!/bin/sh\ncat '" + stream + "'\nsleep 300 &\necho \"$$ $!\" > \"$COSTROID_TEST_PIDS\"\nwait\n"
		for _, which := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP} {
			if code, said, _, _ := signalled(t, script, which, 3*time.Second); code != 128+int(syscall.SIGTERM) {
				t.Errorf("run ended by %s exits %d, want %d:\n%s", which, code, 128+int(syscall.SIGTERM), said)
			}
		}
	})
}
