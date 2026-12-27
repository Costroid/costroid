package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const customerTestdata = "../../internal/recipelint/testdata/customer"

func runLint(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := lintCommand(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestLintPassesACleanWorkflow(t *testing.T) {
	code, stdout, stderr := runLint(t, filepath.Join(customerTestdata, "clean.yml"))
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "costroid: 1 file, 1 with an agent: 0 high, 0 medium, 0 notes") {
		t.Fatalf("stdout: %s", stdout)
	}
}

func TestLintExitsOneOnAHighFinding(t *testing.T) {
	code, stdout, stderr := runLint(t, filepath.Join(customerTestdata, "mention.yml"))
	if code != exitRejected {
		t.Fatalf("exit %d", code)
	}
	if stderr != "" {
		t.Fatalf("stderr: %s", stderr)
	}
	high, note := strings.Index(stdout, "mention.yml:17: high: agent-id-token: "), strings.Index(stdout, ": note: subscription-token: ")
	if high < 0 || note < high || !strings.HasSuffix(stdout, "2 high, 2 medium, 2 notes\n") {
		t.Fatalf("stdout does not hold the high finding, then the note, then the count: %s", stdout)
	}
}

func TestLintFailsOnAMediumFindingOnlyWhenStrict(t *testing.T) {
	medium := filepath.Join(customerTestdata, "medium.yml")
	if code, _, stderr := runLint(t, medium); code != 0 {
		t.Fatalf("exit %d without --strict: %s", code, stderr)
	}
	code, stdout, stderr := runLint(t, "--strict", medium)
	if code != exitRejected {
		t.Fatalf("exit %d with --strict", code)
	}
	if !strings.Contains(stdout, ": medium: unpinned-action: openai/codex-action@v1 ") || stderr != "" {
		t.Fatalf("stdout: %s\nstderr: %s", stdout, stderr)
	}
}

func TestLintReadsGitHubsWorkflowsByDefault(t *testing.T) {
	root := t.TempDir()
	workflows := filepath.Join(root, ".github", "workflows")
	if err := os.MkdirAll(workflows, 0o755); err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile(filepath.Join(customerTestdata, "high-id-token.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workflows, "review.yml"), source, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	code, stdout, stderr := runLint(t)
	if code != exitRejected {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, filepath.Join(".github", "workflows", "review.yml")+":11: high: agent-id-token: ") || stderr != "" {
		t.Fatalf("stdout: %s\nstderr: %s", stdout, stderr)
	}
}

// TestLintNamesADirectoryWithNoWorkflows runs lint with no path where
// GitHub's directory is not there. It names the directory, what lint reads
// and the two ways on, and never how the system said it. A path the reader
// named keeps its own line.
func TestLintNamesADirectoryWithNoWorkflows(t *testing.T) {
	t.Chdir(t.TempDir())
	const want = "costroid: .github/workflows does not exist\n" +
		"lint reads the GitHub workflows of the repository it runs in.\n" +
		"Run costroid lint at a repository's root, or name the files: costroid lint <paths>.\n"
	if code, stdout, stderr := runLint(t); code != exitFailure || stdout != "" || stderr != want {
		t.Errorf("exit %d, stdout %q, stderr:\n%swant:\n%s", code, stdout, stderr, want)
	}
	if code, _, stderr := runLint(t, "absent.yml"); code != exitFailure || !strings.HasPrefix(stderr, "costroid: absent.yml does not exist\n") || strings.Contains(stderr, "lint reads") {
		t.Errorf("a path that was named: exit %d, stderr:\n%s", code, stderr)
	}
	under := strings.Split(strings.TrimSuffix(want, "\n"), "\n")[1:]
	troubleshootingLists(t, append(under, "costroid: <path> does not exist")...)
}

func TestLintRefusesAPathItCannotRead(t *testing.T) {
	t.Chdir(t.TempDir())
	for name, args := range map[string][]string{
		"no workflows directory": nil,
		"empty directory":        {t.TempDir()},
		"missing file":           {filepath.Join(t.TempDir(), "absent.yml")},
	} {
		t.Run(name, func(t *testing.T) {
			if code, _, stderr := runLint(t, args...); code != exitFailure {
				t.Fatalf("exit %d: %s", code, stderr)
			}
		})
	}
	if code, _, stderr := runLint(t, "--loose"); code != exitUsage {
		t.Errorf("an unknown flag: exit %d: %s", code, stderr)
	}
}

// TestLintOnGitLabNamesDoctor runs lint in a project of GitLab, which has no
// workflow for it to read.
func TestLintOnGitLabNamesDoctor(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, gitlabCI), "build:\n  script: make\n")
	t.Chdir(root)
	const line = "costroid: there is no .github/workflows here for lint to read"
	code, stdout, stderr := runLint(t)
	if code != exitFailure || stdout != "" || !strings.HasPrefix(stderr, line+"\n") || !strings.Contains(stderr, "Run costroid doctor") {
		t.Errorf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}
	troubleshootingLists(t, line)
}
