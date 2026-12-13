package deploy

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// pinnedRoot is Sigstore's trusted root as the install script, the action and
// the GitLab template pin it by its SHA-256.
const pinnedRoot = "../scripts/trusted_root.json"

// rootWorkflow is what the tests read of sigstore-root.yml.
type rootWorkflow struct {
	On struct {
		Schedule    []map[string]string `yaml:"schedule"`
		PullRequest struct {
			Paths []string `yaml:"paths"`
		} `yaml:"pull_request"`
	} `yaml:"on"`
	Jobs map[string]struct {
		Needs       string            `yaml:"needs"`
		If          string            `yaml:"if"`
		Permissions map[string]string `yaml:"permissions"`
		Steps       []releaseStep     `yaml:"steps"`
	} `yaml:"jobs"`
}

func readRootWorkflow(t *testing.T) rootWorkflow {
	t.Helper()
	var workflow rootWorkflow
	if err := yaml.Unmarshal(read(t, filepath.Join(workflows, "sigstore-root.yml")), &workflow); err != nil {
		t.Fatal(err)
	}
	return workflow
}

// TestThePinnedRootIsTheFileInTheRepository holds scripts/trusted_root.json to
// the SHA-256 the install script pins, and to the SHA-256 the mirror page says
// the file has. TestTheActionInstallsFromAMirror holds the action's pin and
// the GitLab template's to the install script's.
func TestThePinnedRootIsTheFileInTheRepository(t *testing.T) {
	root := read(t, pinnedRoot)
	if !strings.HasPrefix(string(root), "{\n  \"mediaType\": \"application/vnd.dev.sigstore.trustedroot+json;") {
		t.Fatalf("%s is not a Sigstore trusted root", pinnedRoot)
	}
	pin := trustedRootPin.FindSubmatch(read(t, installScript))
	if pin == nil || string(pin[1]) != sumOf(root) {
		t.Errorf("the install script pins the trusted root at %q, %s has SHA-256 %s", pin, pinnedRoot, sumOf(root))
	}
	if !strings.Contains(string(read(t, "../docs/mirror.md")), "`"+sumOf(root)+"` for `trusted_root.json`") {
		t.Errorf("docs/mirror.md does not give %s as the SHA-256 of trusted_root.json", sumOf(root))
	}
}

// TestTheRootCheckFailsWhenSigstoreServesAnotherRoot runs the served job's
// step against a stand-in cosign that writes what cosign initialize keeps.
// The job passes only on the pinned bytes, and its report, handed to the
// issue job, is what it printed.
func TestTheRootCheckFailsWhenSigstoreServesAnotherRoot(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("the step reads targets.json with jq, which is not on PATH")
	}
	workflow := readRootWorkflow(t)
	served := workflow.Jobs["served"]
	if len(served.Permissions) != 1 || served.Permissions["contents"] != "read" {
		t.Errorf("the served job holds %v, want contents: read alone", served.Permissions)
	}
	if len(workflow.On.Schedule) != 1 {
		t.Errorf("the check runs on %d schedules, want one", len(workflow.On.Schedule))
	}
	if !slices.Contains(workflow.On.PullRequest.Paths, "scripts/trusted_root.json") {
		t.Errorf("a pull request that changes the pinned root does not run the check: %v", workflow.On.PullRequest.Paths)
	}
	var step releaseStep
	for _, s := range served.Steps {
		if strings.Contains(s.Run, "cosign initialize") {
			step = s
		}
	}
	if step.Run == "" {
		t.Fatal("the served job runs no cosign initialize")
	}

	root := read(t, pinnedRoot)
	other := `{"mediaType": "a root Sigstore moved to"}`
	for name, check := range map[string]struct {
		served  string
		exit    string
		code    int
		printed []string
	}{
		"the pinned root": {string(root), "0", 0, []string{"Sigstore's TUF repository serves the pinned trusted root, SHA-256 " + sumOf(root) + ", as version 15 of its targets.json lists it.\n"}},
		"another root":    {other, "0", 1, []string{"serves trusted_root.json with SHA-256 " + sumOf([]byte(other)) + ", as version 15", "The pinned root, scripts/trusted_root.json, has SHA-256 " + sumOf(root) + ".\n"}},
		"cosign fails":    {string(root), "1", 1, []string{"tuf refresh failed\n", "cosign could not read the trusted root from Sigstore's TUF repository.\n"}},
		"no root is kept": {"", "0", 1, []string{"cosign kept 0 copies of trusted_root.json from Sigstore's TUF repository, not one.\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			work := t.TempDir()
			tools, temp := filepath.Join(work, "tools"), filepath.Join(work, "temp")
			for _, dir := range []string{tools, temp, filepath.Join(work, "scripts")} {
				if err := os.Mkdir(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			write(t, filepath.Join(work, "scripts", "trusted_root.json"), root)
			write(t, filepath.Join(work, "served.json"), []byte(check.served))
			stub(t, tools, "cosign", `[ "$1" = initialize ] || exit 2
if [ "$STUB_EXIT" != 0 ]; then
  echo "tuf refresh failed"
  exit "$STUB_EXIT"
fi
kept=$TUF_ROOT/tuf-repo-cdn.sigstore.dev
mkdir -p "$kept/targets"
echo '{"signed": {"_type": "targets", "version": 15}}' >"$kept/targets.json"
if [ -s "$STUB_SERVED" ]; then cp "$STUB_SERVED" "$kept/targets/trusted_root.json"; fi
`)
			outputs := filepath.Join(work, "outputs")
			code, output := runStepFor(t, step, work, append(os.Environ(),
				"PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH"),
				"RUNNER_TEMP="+temp, "TUF_ROOT="+filepath.Join(temp, "tuf"), "GITHUB_OUTPUT="+outputs,
				"STUB_SERVED="+filepath.Join(work, "served.json"), "STUB_EXIT="+check.exit,
			))
			if code != check.code {
				t.Fatalf("exit %d, want %d: %s", code, check.code, output)
			}
			for _, want := range check.printed {
				if !strings.Contains(output, want) {
					t.Errorf("the step did not print %q: %s", want, output)
				}
			}
			report, ok := strings.CutPrefix(strings.TrimSpace(string(read(t, outputs))), "report=")
			decoded, err := base64.StdEncoding.DecodeString(report)
			if !ok || err != nil || string(decoded) != output {
				t.Errorf("the report handed on is %q, want what the step printed, %q", decoded, output)
			}
		})
	}
}

// TestTheRootIssueIsOpenedOnceThenCommentedOn runs the issue job's step
// against a stand-in gh. With no open issue of its title it opens one that
// carries the run, the report and how to move the pin; with one open it
// comments on it. The job runs only after the check failed on the schedule or
// by hand, and its token may write issues and nothing else.
func TestTheRootIssueIsOpenedOnceThenCommentedOn(t *testing.T) {
	workflow := readRootWorkflow(t)
	job := workflow.Jobs["issue"]
	if job.Needs != "served" || job.If != "failure() && github.event_name != 'pull_request'" {
		t.Errorf("the issue job needs %q and runs if %q", job.Needs, job.If)
	}
	if len(job.Permissions) != 1 || job.Permissions["issues"] != "write" {
		t.Errorf("the issue job holds %v, want issues: write alone", job.Permissions)
	}
	if len(job.Steps) != 1 {
		t.Fatalf("the issue job has %d steps", len(job.Steps))
	}

	const (
		title = "Sigstore's trusted root check is failing"
		run   = "https://github.com/Costroid/costroid/actions/runs/49000000000"
	)
	printed := "The pinned root, scripts/trusted_root.json, has SHA-256 " + strings.Repeat("0", 64) + ".\n"
	for name, check := range map[string]struct {
		open, asked, body string
	}{
		"no issue open": {"", "issue\ncreate\n--title\n" + title + "\n--body-file\nissue.md\n", "issue.md"},
		"an issue open": {"7\n", "issue\ncomment\n7\n--body-file\nrun.md\n", "run.md"},
	} {
		t.Run(name, func(t *testing.T) {
			work := t.TempDir()
			tools := filepath.Join(work, "tools")
			if err := os.Mkdir(tools, 0o755); err != nil {
				t.Fatal(err)
			}
			stub(t, tools, "gh", `if [ "$1 $2" = "issue list" ]; then
  printf '%s' "$STUB_OPEN"
  exit 0
fi
printf '%s\n' "$@" >"$STUB_ARGS"
`)
			args := filepath.Join(work, "args")
			code, output := runStepFor(t, job.Steps[0], work, append(os.Environ(),
				"PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH"),
				"GH_TOKEN=unused", "GH_REPO=Costroid/costroid", "TITLE="+title, "RUN="+run,
				"REPORT="+base64.StdEncoding.EncodeToString([]byte(printed)), "STUB_OPEN="+check.open, "STUB_ARGS="+args,
			))
			if code != 0 {
				t.Fatalf("exit %d: %s", code, output)
			}
			if got := string(read(t, args)); got != check.asked {
				t.Fatalf("gh was asked\n%q\nwant\n%q", got, check.asked)
			}
			body := string(read(t, filepath.Join(work, check.body)))
			for _, want := range []string{"failed in " + run + ".", "```text\n" + printed + "```\n"} {
				if !strings.Contains(body, want) {
					t.Errorf("the body lacks %q:\n%s", want, body)
				}
			}
			moves := strings.Contains(body, "To move the pin, read the root as cosign reads it")
			if moves != (check.body == "issue.md") {
				t.Errorf("only the new issue says how to move the pin:\n%s", body)
			}
		})
	}
}
