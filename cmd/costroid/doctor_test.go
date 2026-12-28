package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	costroid "github.com/Costroid/costroid"
	"github.com/Costroid/costroid/internal/recipelint"
	"go.yaml.in/yaml/v3"
)

// fakeKey stands for a provider key. No four characters of it in a row
// appear in anything doctor prints of its own.
const fakeKey = "sk-Zq8xVw7Pk2Lm9Rt4Yb6Nc1Hd3Jf5Gs0Xe"

// fakeHost answers doctor's reads of the environment and of programs. A
// program it does not list is not on PATH, and a command it does not list
// fails.
type fakeHost struct {
	env      map[string]string
	programs []string
	outputs  map[string]string
	ran      []string
}

func (f *fakeHost) host() doctorHost {
	return doctorHost{
		getenv: func(name string) string { return f.env[name] },
		lookPath: func(name string) (string, error) {
			for _, program := range f.programs {
				if program == name {
					return "/fake/" + name, nil
				}
			}
			return "", exec.ErrNotFound
		},
		output: func(_ context.Context, _, name string, args ...string) ([]byte, error) {
			command := strings.Join(append([]string{strings.TrimPrefix(name, "/fake/")}, args...), " ")
			f.ran = append(f.ran, command)
			out, found := f.outputs[command]
			if !found {
				return nil, errors.New(command + " exited 1: not answered")
			}
			return []byte(out), nil
		},
		client: &http.Client{Timeout: 10 * time.Second},
		now:    func() time.Time { return connectNow },
	}
}

// ghHost has gh and claude on PATH, and a repository whose secrets and
// variables gh lists as given.
func ghHost(secrets, variables string) *fakeHost {
	return &fakeHost{
		env:      map[string]string{},
		programs: []string{"gh", "claude"},
		outputs: map[string]string{
			"claude --version": "2.1.316 (Claude Code)\n",
			"gh secret list":   secrets,
			"gh variable list": variables,
			"gh repo view --json isPrivate --jq .isPrivate": "false\n",
		},
	}
}

func pinnedRecipe(t *testing.T, name, agent string) string {
	t.Helper()
	recipe, err := pinRecipe(name, shippedRecipe(t, name), pin{commit: testCommit, version: testRelease}, initFlags{agent: agent})
	if err != nil {
		t.Fatal(err)
	}
	return string(recipe)
}

func doctorRepository(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		writeFile(t, filepath.Join(root, name), text)
	}
	return root
}

func runDoctor(t *testing.T, root string, host *fakeHost, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := doctor(context.Background(), root, releaseBuild, host.host(), args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// troubleshootingPage is where docs/troubleshooting.md is, found before any
// test changes directory.
var troubleshootingPage = func() string {
	page, err := filepath.Abs(filepath.Join("..", "..", "docs", "troubleshooting.md"))
	if err != nil {
		panic(err)
	}
	return page
}()

// troubleshootingLists holds docs/troubleshooting.md to a row for each line,
// quoted as the binary prints it.
func troubleshootingLists(t *testing.T, lines ...string) {
	t.Helper()
	page := readFile(t, troubleshootingPage)
	for _, line := range lines {
		if !strings.Contains(page, "`"+line+"`") {
			t.Errorf("docs/troubleshooting.md does not quote %q", line)
		}
	}
}

func lineWith(output, prefix string) string {
	for line := range strings.SplitSeq(output, "\n") {
		if strings.HasPrefix(line, prefix) {
			return line
		}
	}
	return ""
}

// printsAnyOf reports the first run of four characters of secret that text
// holds.
func printsAnyOf(text, secret string) string {
	for start := 0; start+4 <= len(secret); start++ {
		for end := start + 4; end <= len(secret); end++ {
			if strings.Contains(text, secret[start:end]) {
				return secret[start:end]
			}
		}
	}
	return ""
}

func TestDoctorNeverPrintsSecret(t *testing.T) {
	stub := newDoctorPlatform(t)
	stub.installations = activeInstallation("github-owner:"+testOwner, connectNow.Add(-time.Hour))
	host := ghHost("ANTHROPIC_API_KEY\t2026-11-01T09:00:00Z\nCOSTROID_PLATFORM_TOKEN\t2026-11-01T09:00:00Z\n",
		"COSTROID_INGEST_URL\t"+fakeKey+"\t2026-11-01T09:00:00Z\nCOSTROID_INGEST_AUDIENCE\t"+fakeKey+"\t2026-11-01T09:00:00Z\n")
	host.programs = append(host.programs, "codex")
	host.outputs["codex --version"] = "codex-cli 0.164.0-alpha.11.1\n"
	event := filepath.Join(t.TempDir(), "event.json")
	writeFile(t, event, `{"pull_request":{"head":{"repo":{"full_name":"acme/widgets"}}}}`)
	for _, name := range []string{"ANTHROPIC_API_KEY", "CODEX_API_KEY", "OPENAI_API_KEY", credentialVariable, "GH_TOKEN", "GITHUB_TOKEN", "ACTIONS_ID_TOKEN_REQUEST_TOKEN"} {
		host.env[name] = fakeKey
	}
	for name, value := range map[string]string{
		"GITHUB_ACTIONS": "true", "GITHUB_EVENT_NAME": "pull_request", "GITHUB_EVENT_PATH": event,
		"GITHUB_REPOSITORY": "acme/widgets", "GITHUB_WORKFLOW_REF": "acme/widgets/.github/workflows/costroid.yml@refs/pull/7/merge",
		"GITHUB_JOB": "report", "ACTIONS_ID_TOKEN_REQUEST_URL": "https://token.example/",
		"GITHUB_REPOSITORY_OWNER_ID": testOwner, platformVariable: stub.server.URL, platformTokenVariable: doctorToken,
	} {
		host.env[name] = value
	}
	root := doctorRepository(t, map[string]string{
		".github/workflows/costroid.yml": pinnedRecipe(t, "github-claude-code.yml", "claude"),
		".github/workflows/codex.yml":    pinnedRecipe(t, "github-codex.yml", "codex"),
	})

	code, stdout, stderr := runDoctor(t, root, host, "--ci")
	output := stdout + stderr
	if leaked := printsAnyOf(output, fakeKey); leaked != "" {
		t.Fatalf("doctor printed %q of the key:\n%s", leaked, output)
	}
	if leaked := printsAnyOf(output, strings.TrimPrefix(doctorToken, "costroid_it_")); leaked != "" {
		t.Fatalf("doctor printed %q of the integration token:\n%s", leaked, output)
	}
	if code != exitRejected {
		t.Errorf("exit %d, want %d for the credential that reads like a key", code, exitRejected)
	}
	for _, want := range []string{
		"ok: ANTHROPIC_API_KEY is set in this shell",
		"ok: CODEX_API_KEY and OPENAI_API_KEY are set in this shell",
		"fail: " + credentialVariable + " reads like a key",
		"ok: the repository sets COSTROID_INGEST_URL and COSTROID_INGEST_AUDIENCE",
		"ok: job report of .github/workflows/costroid.yml declares permissions",
		"ok: the repository has the secret COSTROID_PLATFORM_TOKEN",
		"ok: COSTROID_PLATFORM_TOKEN in this shell carries identity:read, installations:write and rows:write",
		"ok: github-owner:" + testOwner + " is bound to tenant " + testTenant,
	} {
		if lineWith(stdout, want) == "" {
			t.Errorf("doctor read no key here, so it proved nothing: no line starts %q:\n%s", want, stdout)
		}
	}
}

func TestPrintsAnyOfFindsFourCharactersOfTheKey(t *testing.T) {
	for _, text := range []string{"key " + fakeKey, "prefix " + fakeKey[:4], "middle Pk2L end"} {
		if printsAnyOf(text, fakeKey) == "" {
			t.Errorf("found nothing in %q", text)
		}
	}
	if found := printsAnyOf("ok: costroid 1.0.0-alpha.10", fakeKey); found != "" {
		t.Errorf("found %q in a line that holds none of the key", found)
	}
}

func TestDoctorNamesEachMissingSecretWithItsCommand(t *testing.T) {
	root := doctorRepository(t, map[string]string{
		".github/workflows/costroid.yml": pinnedRecipe(t, "github-claude-code.yml", "claude"),
		".github/workflows/codex.yml":    pinnedRecipe(t, "github-codex-action.yml", "codex-action"),
		".github/workflows/deploy.yml":   "on: push\npermissions: {}\njobs:\n  deploy:\n    runs-on: ubuntu-24.04\n    steps:\n      - run: ./deploy\n        env:\n          TOKEN: ${{ secrets.DEPLOY_TOKEN }}\n",
	})
	host := ghHost("ANTHROPIC_API_KEY\t2026-11-01T09:00:00Z\nUNRELATED\t2026-11-01T09:00:00Z\n", "")

	code, stdout, stderr := runDoctor(t, root, host)
	// A secret missing from the repository's list is a warning: an
	// organization or environment secret of that name does not show there.
	if code != 0 {
		t.Fatalf("exit %d, want 0 for a secret only the repository list lacks: %s", code, stderr)
	}
	if want := "warn: gh secret list names no repository secret OPENAI_API_KEY; an organization or environment secret of that name is not listed here: gh secret set OPENAI_API_KEY, unless the organization or the environment already holds it"; lineWith(stdout, want) != want {
		t.Errorf("no line %q:\n%s", want, stdout)
	}
	if want := "ok: the repository has the secret ANTHROPIC_API_KEY"; lineWith(stdout, want) != want {
		t.Errorf("no line %q:\n%s", want, stdout)
	}
	if strings.Contains(stdout, "DEPLOY_TOKEN") {
		t.Errorf("doctor judged a secret of a workflow that runs neither Costroid nor an agent:\n%s", stdout)
	}

	host.programs, host.ran = []string{"claude"}, nil
	code, stdout, _ = runDoctor(t, root, host)
	want := "warn: gh is not on PATH, so doctor did not list the repository's secrets: install gh, or check that the repository's settings hold ANTHROPIC_API_KEY and OPENAI_API_KEY"
	if code != 0 || lineWith(stdout, "warn: gh is not on PATH") != want {
		t.Errorf("without gh, exit %d, want 0 and %q:\n%s", code, want, stdout)
	}
	for _, command := range host.ran {
		if strings.HasPrefix(command, "gh ") {
			t.Errorf("doctor ran %q with gh off PATH", command)
		}
	}
}

func TestDoctorWarnsOnTwoAgentWorkflows(t *testing.T) {
	recipe := pinnedRecipe(t, "github-claude-code.yml", "claude")
	nightly := strings.Replace(existingReview, "on:\n  pull_request:\n    types: [opened, synchronize]\n", "on:\n  schedule:\n    - cron: \"0 3 * * *\"\n", 1)
	if nightly == existingReview {
		t.Fatal("the review workflow's trigger was not replaced")
	}
	for name, check := range map[string]struct {
		files map[string]string
		want  string
	}{
		"two on pull_request": {
			files: map[string]string{".github/workflows/costroid.yml": recipe, ".github/workflows/claude.yml": existingReview},
			want: "warn: .github/workflows/claude.yml and .github/workflows/costroid.yml each run an agent on pull_request, so each pull request pays for 2 runs: " +
				"keep one of them. To keep .github/workflows/claude.yml, delete the others and run costroid init github --agent claude-code-action --existing .github/workflows/claude.yml, which prints the patch that reports from it",
		},
		"one on pull_request, one nightly": {
			files: map[string]string{".github/workflows/costroid.yml": recipe, ".github/workflows/claude.yml": nightly},
		},
		"one on pull_request": {
			files: map[string]string{".github/workflows/costroid.yml": recipe},
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, stdout, stderr := runDoctor(t, doctorRepository(t, check.files), ghHost("ANTHROPIC_API_KEY\n", ""))
			got := lineWith(stdout, "warn: .github/workflows/claude.yml and")
			if got != check.want {
				t.Errorf("got %q, want %q:\n%s%s", got, check.want, stdout, stderr)
			}
		})
	}
}

func TestDoctorPassesWhatInitWrites(t *testing.T) {
	root := t.TempDir()
	if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, "github", "--agent", "claude"); code != 0 {
		t.Fatalf("init exited %d: %s", code, stderr)
	}
	code, stdout, stderr := runDoctor(t, root, ghHost("ANTHROPIC_API_KEY\n", ""))
	if code != 0 || strings.Contains(stdout, "warn: ") || strings.Contains(stdout, "fail: ") {
		t.Fatalf("exit %d on what init wrote:\n%s%s", code, stdout, stderr)
	}
	for _, want := range []string{
		"ok: costroid " + testRelease,
		"ok: costroid.yml: valid",
		"ok: .github/workflows/costroid.yml: costroid lint finds nothing high or medium",
		"ok: .github/workflows/costroid.yml:" + firstPinLine(t, readFile(t, filepath.Join(root, ".github/workflows/costroid.yml"))) + ": Costroid/costroid/action pinned to the commit of " + testRelease,
		"ok: claude 2.1.316 is on PATH",
		"ok: the repository is public",
		"costroid: doctor: 0 fail, 0 warn, ",
	} {
		if lineWith(stdout, want) == "" {
			t.Errorf("no line starts %q:\n%s", want, stdout)
		}
	}
}

// TestDoctorReadsTheRepositoryFromAnyDirectoryInIt runs doctor in a folder of
// the repository init wrote to. It prints what it prints at the top.
func TestDoctorReadsTheRepositoryFromAnyDirectoryInIt(t *testing.T) {
	root := t.TempDir()
	if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, "github", "--agent", "claude"); code != 0 {
		t.Fatalf("init exited %d: %s", code, stderr)
	}
	folder := filepath.Join(root, "services", "api")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	inGit := func() *fakeHost {
		host := ghHost("ANTHROPIC_API_KEY\n", "")
		host.programs = append(host.programs, "git")
		host.outputs["git rev-parse --show-toplevel"] = root + "\n"
		return host
	}
	_, atTop, _ := runDoctor(t, root, inGit())
	code, inFolder, stderr := runDoctor(t, folder, inGit())
	if code != 0 || inFolder != atTop {
		t.Errorf("exit %d, and doctor in a folder printed:\n%s%s\nat the top it printed:\n%s", code, inFolder, stderr, atTop)
	}
}

// firstPinLine is the line number of the first call of Costroid's action.
func firstPinLine(t *testing.T, workflow string) string {
	t.Helper()
	for index, line := range strings.Split(workflow, "\n") {
		if strings.Contains(line, costroidActionPath+"@") {
			return strconv.Itoa(index + 1)
		}
	}
	t.Fatal("the workflow calls no Costroid action")
	return ""
}

func TestDoctorFailsAPinThatNamesNoRelease(t *testing.T) {
	recipe := pinnedRecipe(t, "github-claude-code.yml", "claude")
	at := ".github/workflows/costroid.yml:" + firstPinLine(t, recipe) + ": Costroid/costroid/action@"
	for name, check := range map[string]struct{ ref, want string }{
		"a tag":      {"v1.0.0-alpha.10", "fail: " + at + "v1.0.0-alpha.10 is not a full commit SHA: "},
		"a branch":   {"main", "fail: " + at + "main is not a full commit SHA: "},
		"zero":       {zeroCommit, "fail: " + at + zeroCommit + " is the zero SHA, which names no release: "},
		"no comment": {testCommit, "warn: " + at + testCommit + " records no release in its comment: "},
	} {
		t.Run(name, func(t *testing.T) {
			changed := strings.Replace(recipe, "@"+testCommit+" # v"+testRelease, "@"+check.ref, 1)
			if check.ref == testCommit {
				changed = strings.Replace(recipe, " # v"+testRelease, "", 1)
			}
			if changed == recipe {
				t.Fatal("the pin was not replaced")
			}
			_, stdout, _ := runDoctor(t, doctorRepository(t, map[string]string{".github/workflows/costroid.yml": changed}), ghHost("ANTHROPIC_API_KEY\n", ""))
			if lineWith(stdout, check.want) == "" {
				t.Errorf("no line starts %q:\n%s", check.want, stdout)
			}
		})
	}
}

const zeroCommit = "0000000000000000000000000000000000000000"

func TestDoctorStatesWhatAnEmptyRepositoryLacks(t *testing.T) {
	host := ghHost("", "")
	host.programs = nil
	code, stdout, stderr := runDoctor(t, t.TempDir(), host)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{
		"ok: costroid.yml: no file, so the defaults apply",
		"warn: no workflow in .github/workflows calls Costroid's action: run costroid init github --agent claude",
		"warn: claude is not on PATH, so costroid run cannot start it on this machine, though CI installs its own: install it with npm install --global @anthropic-ai/claude-code@2.1.316",
		"ok: ANTHROPIC_API_KEY is not set in this shell",
	} {
		if lineWith(stdout, want) == "" {
			t.Errorf("no line starts %q:\n%s", want, stdout)
		}
	}
}

func TestDoctorFailsACostroidYmlTheSchemaRefuses(t *testing.T) {
	root := doctorRepository(t, map[string]string{configFile: "comment:\n  show_cost: maybe\n"})
	code, stdout, _ := runDoctor(t, root, ghHost("", ""))
	if code != exitRejected || lineWith(stdout, "fail: costroid.yml: ") == "" {
		t.Fatalf("exit %d, want %d and a fail line for costroid.yml:\n%s", code, exitRejected, stdout)
	}
}

func TestDoctorWarnsOnHardenRunnerInAPrivateRepository(t *testing.T) {
	root := doctorRepository(t, map[string]string{".github/workflows/costroid.yml": pinnedRecipe(t, "github-claude-code.yml", "claude")})
	host := ghHost("ANTHROPIC_API_KEY\n", "COSTROID_INGEST_URL\thttps://ledger.example/v1/rows\t2026-11-01T09:00:00Z\n")
	host.outputs["gh repo view --json isPrivate --jq .isPrivate"] = "true\n"
	_, stdout, _ := runDoctor(t, root, host)
	for _, want := range []string{
		"ok: the repository is private, so the comment always shows amounts",
		"warn: .github/workflows/costroid.yml runs step-security/harden-runner, which needs a paid plan on a private repository: ",
		"warn: the repository sets COSTROID_INGEST_URL and not COSTROID_INGEST_AUDIENCE: ",
	} {
		if lineWith(stdout, want) == "" {
			t.Errorf("no line starts %q:\n%s", want, stdout)
		}
	}
}

func TestDoctorInCIReadsTheEventAndTheJob(t *testing.T) {
	root := doctorRepository(t, map[string]string{".github/workflows/costroid.yml": pinnedRecipe(t, "github-claude-code.yml", "claude")})
	event := filepath.Join(t.TempDir(), "event.json")
	writeFile(t, event, `{"pull_request":{"head":{"repo":{"full_name":"someone/widgets"}}}}`)
	host := ghHost("ANTHROPIC_API_KEY\n", "")
	host.env = map[string]string{
		"GITHUB_ACTIONS": "true", "GITHUB_EVENT_NAME": "issue_comment", "GITHUB_EVENT_PATH": event,
		"GITHUB_REPOSITORY": "acme/widgets", "GITHUB_WORKFLOW_REF": "acme/widgets/.github/workflows/costroid.yml@refs/pull/7/merge",
		"GITHUB_JOB": "agent",
	}
	_, stdout, _ := runDoctor(t, root, host, "--ci")
	for _, want := range []string{
		"ok: the event is issue_comment",
		"warn: the pull request's head is the fork someone/widgets, which receives no secrets and cannot post the check: add recipes/github-follow-up.yml, which posts it from acme/widgets",
		"ok: this job does not hold id-token: write",
		"ok: job agent of .github/workflows/costroid.yml declares permissions contents: read",
	} {
		if lineWith(stdout, want) == "" {
			t.Errorf("no line starts %q:\n%s", want, stdout)
		}
	}

	_, stdout, _ = runDoctor(t, root, host)
	if strings.Contains(stdout, "the event is") {
		t.Errorf("doctor without --ci read the job:\n%s", stdout)
	}
}

func TestDoctorInCIRefusesOutsideAJob(t *testing.T) {
	code, stdout, stderr := runDoctor(t, t.TempDir(), ghHost("", ""), "--ci")
	if code != exitFailure || stdout != "" || !strings.Contains(stderr, "costroid: --ci runs as a step of a GitHub Actions job") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestDoctorHelpRunsNoCheck(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := doctorCommand(context.Background(), []string{"--help"}, &stdout, &stderr); code != 0 || stdout.String() != doctorHelp || stderr.Len() != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
}

var (
	markdownYAML  = regexp.MustCompile("(?s)```yaml\n(.*?)```")
	markdownShell = regexp.MustCompile("(?s)```sh\n(.*?)```")
	placeholder   = regexp.MustCompile(`<[a-z][a-z -]*>|__RELEASE_[A-Z_]*`)
	listingPin    = regexp.MustCompile(`Costroid/costroid(?:/action|-action)@(\S+)(?: # (\S+))?`)
)

const repositoryRoot = "../.."

// listingFor writes the listing for tag the way a release does: through
// scripts/marketplace.sh, in a scratch checkout that holds the script and
// marketplace/ with the tag on its one commit. It returns the README the
// script wrote and the tag's commit.
func listingFor(t *testing.T, tag string) (string, string) {
	t.Helper()
	checkout, home := filepath.Join(t.TempDir(), "costroid"), t.TempDir()
	for _, name := range []string{"scripts/marketplace.sh", "marketplace/README.md", "marketplace/action.yml", "marketplace/LICENSE", "marketplace/NOTICE"} {
		writeFile(t, filepath.Join(checkout, name), readFile(t, filepath.Join(repositoryRoot, name)))
	}
	git := func(args ...string) string {
		t.Helper()
		command := exec.Command("git", append([]string{"-C", checkout}, args...)...)
		command.Env = []string{
			"PATH=" + os.Getenv("PATH"), "HOME=" + home, "GIT_CONFIG_NOSYSTEM=1",
			"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
		}
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, output)
		}
		return strings.TrimSpace(string(output))
	}
	git("init", "--quiet")
	git("add", ".")
	git("commit", "--quiet", "--message", "Add the listing")
	git("tag", "--annotate", "--message", tag, tag)
	out := filepath.Join(t.TempDir(), "costroid-action")
	command := exec.Command("bash", filepath.Join(checkout, "scripts", "marketplace.sh"), tag, out)
	command.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home}
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("scripts/marketplace.sh %s: %v: %s", tag, err, output)
	}
	return readFile(t, filepath.Join(out, "README.md")), git("rev-parse", "HEAD")
}

func TestListingHasNoPlaceholder(t *testing.T) {
	if source := readFile(t, filepath.Join(repositoryRoot, "marketplace", "README.md")); strings.Contains(source, "<commit>") {
		t.Error("marketplace/README.md asks the reader to fill in <commit>")
	}
	tag := "v" + testRelease
	listing, tagCommit := listingFor(t, tag)
	if found := placeholder.FindAllString(listing, -1); len(found) > 0 {
		t.Errorf("the listing for %s keeps placeholders: %v", tag, found)
	}
	pins := listingPin.FindAllStringSubmatch(listing, -1)
	if len(pins) == 0 {
		t.Fatal("the listing pins no Costroid action")
	}
	for _, pin := range pins {
		if pin[1] != tagCommit || pin[2] != tag {
			t.Errorf("the listing pins %q, want %s # %s", pin[0], tagCommit, tag)
		}
	}
}

func TestListingRecipeLints(t *testing.T) {
	listing, tagCommit := listingFor(t, "v"+testRelease)
	release := pin{commit: tagCommit, version: testRelease}
	blocks := markdownYAML.FindAllStringSubmatch(listing, -1)
	if len(blocks) != 3 {
		t.Fatalf("the listing has %d YAML blocks, want the recipe and the two blocks", len(blocks))
	}
	recipe := blocks[0][1]
	if report := recipelint.LintBytes("listing.yml", []byte(recipe)); len(report.Findings) > 0 {
		t.Errorf("the listing's recipe breaks a rule of lint-recipes: %v", report.Findings)
	}
	if report := recipelint.LintCustomer("listing.yml", []byte(recipe)); len(report.Findings) > 0 {
		t.Errorf("costroid lint finds %v in the listing's recipe", report.Findings)
	}
	if want := pinnedRecipeAt(t, "github-claude-code.yml", release); recipe != want {
		t.Errorf("the listing's recipe is not recipes/github-claude-code.yml pinned to the tag:\n%s", recipe)
	}
	for index, want := range []string{
		strings.Join(readStep(0, 2, addedStepID, release), "\n") + "\n",
		strings.Join(reportJob(0, 2, "report", "review", pullRequestOnly, release), "\n") + "\n",
	} {
		if got := blocks[index+1][1]; got != want {
			t.Errorf("block %d is not what costroid init --existing adds:\n%s\nwant:\n%s", index+1, got, want)
		}
	}
}

func pinnedRecipeAt(t *testing.T, name string, release pin) string {
	t.Helper()
	recipe, err := pinRecipe(name, shippedRecipe(t, name), release, initFlags{})
	if err != nil {
		t.Fatal(err)
	}
	return string(recipe)
}

func TestListingNamesEveryOutputOfTheAction(t *testing.T) {
	var action struct {
		Outputs map[string]any `yaml:"outputs"`
	}
	if err := yaml.Unmarshal([]byte(readFile(t, filepath.Join(repositoryRoot, "action", "action.yml"))), &action); err != nil {
		t.Fatal(err)
	}
	_, outputs, _ := strings.Cut(readFile(t, filepath.Join(repositoryRoot, "marketplace", "README.md")), "\n## Outputs\n")
	outputs, _, _ = strings.Cut(outputs, "\n## ")
	if len(action.Outputs) == 0 {
		t.Fatal("action.yml declares no outputs")
	}
	for name := range action.Outputs {
		if !strings.Contains(outputs, "`"+name+"`") {
			t.Errorf("the listing's Outputs section does not name %s", name)
		}
	}
}

// TestReadmeAndListingQuoteTheDemoCommentsFirstLine holds the two pages to
// the sentence the demo's comment opens with: the README as costroid demo
// prints it for a terminal, the listing as one quoted line.
func TestReadmeAndListingQuoteTheDemoCommentsFirstLine(t *testing.T) {
	body := demoComment(t, demoNeutral)
	first := strings.Trim(lineWith(body, "**"), "*")
	if !strings.Contains(first, "this run cost USD "+demoTotal+" at list (Measured)") {
		t.Fatalf("the demo's comment does not open on what the run cost:\n%s", body)
	}
	_, printed, _ := execute(t, "demo")
	opening, _, _ := strings.Cut(printed, "\n\n")
	if strings.ReplaceAll(opening, "\n", " ") != first {
		t.Fatalf("costroid demo opens on\n%s\nand its comment on\n%s", opening, first)
	}
	for page, quote := range map[string]string{"README.md": "\n```text\n" + opening + "\n```\n", "marketplace/README.md": "\n> " + first + "\n"} {
		if !strings.Contains(readFile(t, filepath.Join(repositoryRoot, page)), quote) {
			t.Errorf("%s does not quote the comment's first line as %q", page, quote)
		}
	}
}

func TestDoctorSendsAnActionRepositoryToExisting(t *testing.T) {
	for _, check := range []struct{ name, file, source, agent string }{
		{"claude-code-action", "claude.yml", existingReview, "claude-code-action"},
		{"codex-action", "codex.yaml", existingCodexReview, "codex-action"},
	} {
		t.Run(check.name, func(t *testing.T) {
			path := ".github/workflows/" + check.file
			root := doctorRepository(t, map[string]string{path: check.source})
			code, stdout, stderr := runDoctor(t, root, ghHost("ANTHROPIC_API_KEY\nOPENAI_API_KEY\n", ""))
			command := "costroid init github --agent " + check.agent + " --existing " + path
			want := "warn: no workflow in .github/workflows calls Costroid's action: run " + command + ", which prints the patch that reports from it"
			if code != 0 || lineWith(stdout, "warn: no workflow in") != want {
				t.Fatalf("exit %d, want 0 and %q:\n%s%s", code, want, stdout, stderr)
			}
			args := strings.Fields(command)[2:]
			code, patch, stderr := runInit(t, root, releaseBuild, costroid.Recipes, args...)
			if code != 0 || !strings.Contains(patch, "+++ b/"+path) {
				t.Errorf("the command doctor names, %s, exited %d and printed no patch of %s:\n%s%s", command, code, path, patch, stderr)
			}
		})
	}
}

func TestDoctorStillSendsARepositoryWithNoAgentActionToInit(t *testing.T) {
	root := doctorRepository(t, map[string]string{".github/workflows/ci.yml": "on: push\njobs:\n  test:\n    runs-on: ubuntu-24.04\n    steps:\n      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1\n"})
	_, stdout, _ := runDoctor(t, root, ghHost("", ""))
	if want := "warn: no workflow in .github/workflows calls Costroid's action: run costroid init github --agent claude"; lineWith(stdout, "warn: no workflow in") != want {
		t.Errorf("no line %q:\n%s", want, stdout)
	}
}

// fakeGh puts on PATH a gh that fails every command with message on its
// stderr, as gh does, and returns the host that runs it.
func fakeGh(t *testing.T, message string) doctorHost {
	t.Helper()
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "gh"), "#!/bin/sh\necho '"+message+"' >&2\nexit 1\n")
	if err := os.Chmod(filepath.Join(bin, "gh"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return doctorHost{getenv: func(string) string { return "" }, lookPath: exec.LookPath, output: runOutput, now: func() time.Time { return connectNow }}
}

func TestDoctorNamesAMissingRemote(t *testing.T) {
	root := doctorRepository(t, map[string]string{".github/workflows/costroid.yml": pinnedRecipe(t, "github-claude-code.yml", "claude")})
	var stdout, stderr bytes.Buffer
	code := doctor(context.Background(), root, releaseBuild, fakeGh(t, "no git remotes found"), nil, &stdout, &stderr)
	want := "warn: gh variable list failed, so doctor did not read the repository's secrets, variables or visibility: gh exited 1: no git remotes found: add a GitHub remote, or push the repository first"
	if code != 0 || lineWith(stdout.String(), "warn: gh ") != want {
		t.Fatalf("exit %d, want 0 and %q:\n%s%s", code, want, stdout.String(), stderr.String())
	}
	if lines := strings.Count(stdout.String(), "warn: gh "); lines != 1 {
		t.Errorf("%d lines say gh failed, want 1 for the one missing remote:\n%s", lines, stdout.String())
	}
	if strings.Contains(stdout.String(), "gh auth login") {
		t.Errorf("doctor sent a signed-in user to gh auth login for a missing remote:\n%s", stdout.String())
	}
}

// TestDoctorSendsAnUnreadableGhToSignIn runs doctor with a gh that holds no
// sign-in. Every read fails alike, so one line says so and names the fix, in
// place of a line for each read with gh's own text in it.
func TestDoctorSendsAnUnreadableGhToSignIn(t *testing.T) {
	root := doctorRepository(t, map[string]string{".github/workflows/costroid.yml": pinnedRecipe(t, "github-claude-code.yml", "claude")})
	const want = "warn: gh is not signed in, so doctor did not read the repository's secrets, variables or visibility: run gh auth login, then doctor again"
	var stdout, stderr bytes.Buffer
	code := doctor(context.Background(), root, releaseBuild, fakeGh(t, "To get started with GitHub CLI, please run:  gh auth login"), nil, &stdout, &stderr)
	if code != 0 || lineWith(stdout.String(), "warn: gh ") != want {
		t.Fatalf("exit %d, want 0 and %q:\n%s%s", code, want, stdout.String(), stderr.String())
	}
	if lines := strings.Count(stdout.String(), "gh auth login"); lines != 1 {
		t.Errorf("%d lines send the reader to gh auth login, want 1 for the one missing sign-in:\n%s", lines, stdout.String())
	}
	if strings.Contains(stdout.String(), " failed") || strings.Contains(stdout.String(), "To get started") {
		t.Errorf("doctor printed a read that failed, or gh's own text, beside the one line:\n%s", stdout.String())
	}
	fact, _, _ := strings.Cut(want, ": run ")
	troubleshootingLists(t, fact)
}

// TestDoctorTellsA404FromASignIn runs doctor with a gh that is signed in and
// answers that the repository is not found, as GitHub does for one not pushed
// yet. One line says so and sends it to push, and no line says gh auth login.
// A missing or refused sign-in says gh auth login on one line, and an error
// that is neither says to fix what gh says, on a line for each read.
func TestDoctorTellsA404FromASignIn(t *testing.T) {
	const (
		notFound = "the repository is not on GitHub yet, or this account cannot read it: push it, then run doctor again"
		signIn   = "run gh auth login, then doctor again"
	)
	root := doctorRepository(t, map[string]string{".github/workflows/costroid.yml": pinnedRecipe(t, "github-claude-code.yml", "claude")})
	for _, test := range []struct {
		label, message, fix string
		lines               int
	}{
		{"not found", "HTTP 404: Not Found (https://api.github.com/repos/acme/widgets/actions/variables?per_page=100)", notFound, 1},
		{"no repository of that name", "GraphQL: Could not resolve to a Repository with the name acme/widgets. (repository)", notFound, 1},
		{"signed out", "To get started with GitHub CLI, please run:  gh auth login", signIn, 1},
		{"a refused token", "HTTP 401: Bad credentials (https://api.github.com/graphql)", signIn, 1},
		{"another error", "error connecting to api.github.com", "fix what gh's error says, then run doctor again", 3},
	} {
		t.Run(test.label, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := doctor(context.Background(), root, releaseBuild, fakeGh(t, test.message), nil, &stdout, &stderr); code != 0 {
				t.Fatalf("exit %d: %s%s", code, stdout.String(), stderr.String())
			}
			var failed []string
			for line := range strings.SplitSeq(stdout.String(), "\n") {
				if strings.HasPrefix(line, "warn: gh ") {
					failed = append(failed, line)
				}
			}
			if len(failed) != test.lines {
				t.Errorf("%d lines say gh failed, want %d:\n%s", len(failed), test.lines, stdout.String())
			}
			for _, line := range failed {
				ending := ": gh exited 1: " + test.message + ": " + test.fix
				if test.label == "signed out" {
					ending = "warn: gh is not signed in, so doctor did not read the repository's secrets, variables or visibility: " + test.fix
				}
				if !strings.HasSuffix(line, ending) {
					t.Errorf("the line %q does not end %q", line, ending)
				}
			}
			if strings.Contains(stdout.String(), signIn) != (test.fix == signIn) {
				t.Errorf("doctor sends this error to gh auth login: %t, want %t:\n%s", !(test.fix == signIn), test.fix == signIn, stdout.String())
			}
		})
	}
}

// TestDoctorCountsAMissingLocalAgentAsOkWhenAWorkflowInstallsIt runs doctor
// on a machine with no agent installed. Where a workflow or a GitLab template
// of the repository installs the agent, a pull request's run needs nothing of
// this machine, so the line reads ok and says who installs it. Where nothing
// installs it, the line warns and names the install, as before.
func TestDoctorCountsAMissingLocalAgentAsOkWhenAWorkflowInstallsIt(t *testing.T) {
	noAgent := func() *fakeHost {
		host := ghHost("ANTHROPIC_API_KEY\nOPENAI_API_KEY\n", "")
		host.programs = []string{"gh"}
		return host
	}
	for _, check := range []struct{ host, agent, recipe, want string }{
		{githubHost, "claude", "github-claude-code.yml", "ok: claude is not on PATH: the workflow installs its own, and only costroid run on this machine needs it"},
		{githubHost, "codex", "github-codex.yml", "ok: codex is not on PATH: the workflow installs its own, and only costroid run on this machine needs it"},
		{githubHost, "claude-code-action", "github-claude-code-action.yml", "ok: claude is not on PATH: the workflow installs its own, and only costroid run on this machine needs it"},
		{gitlabHost, "codex", "gitlab-ci.yml", "ok: codex is not on PATH: the template installs its own, and only costroid run on this machine needs it"},
	} {
		t.Run(check.host+"/"+check.agent, func(t *testing.T) {
			root := doctorRepository(t, map[string]string{initOut[check.host]: pinnedRecipe(t, check.recipe, check.agent)})
			code, stdout, stderr := runDoctor(t, root, noAgent())
			if code != 0 || lineWith(stdout, "ok: "+strings.Fields(check.want)[1]+" is not on PATH") != check.want {
				t.Fatalf("exit %d, want 0 and %q:\n%s%s", code, check.want, stdout, stderr)
			}
			if strings.Contains(stdout, "npm install") || strings.Contains(stdout, "cannot start it") {
				t.Errorf("doctor asks for an agent on this machine that the %s installs:\n%s", check.host, stdout)
			}
		})
	}
	const warned = "warn: claude is not on PATH, so costroid run cannot start it on this machine, though CI installs its own: install it with npm install --global @anthropic-ai/claude-code@2.1.316"
	code, stdout, _ := runDoctor(t, t.TempDir(), noAgent())
	if code != 0 || lineWith(stdout, "warn: claude ") != warned || strings.Contains(stdout, "installs its own, and only") {
		t.Errorf("no workflow installs the agent: exit %d, want %q:\n%s", code, warned, stdout)
	}
	troubleshootingLists(t, "ok: <agent> is not on PATH: the workflow installs its own, and only costroid run on this machine needs it")
}

// gitAndGh puts git on PATH, and beside it a gh that fails every command
// with message, as gh does, unless message is empty. It returns the host that
// runs them.
func gitAndGh(t *testing.T, message string) doctorHost {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	if message != "" {
		writeFile(t, filepath.Join(bin, "gh"), "#!/bin/sh\necho '"+message+"' >&2\nexit 1\n")
		if err := os.Chmod(filepath.Join(bin, "gh"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	return doctorHost{getenv: func(string) string { return "" }, lookPath: exec.LookPath, output: runOutput, now: func() time.Time { return connectNow }}
}

// TestDoctorWarnsOfARepositoryWithNoRemoteWithoutGh runs doctor in a
// repository git lists no remote for. One line says no pull request can be
// opened from it, read from git alone: with no gh, with a gh that finds no
// remote either, and beside the sign-in line of a gh that holds none. With a
// remote the line is not printed.
func TestDoctorWarnsOfARepositoryWithNoRemoteWithoutGh(t *testing.T) {
	const (
		noRemote = "warn: the repository has no remote, so no pull request can be opened from it: create it on GitHub and add it as origin"
		noGh     = "warn: gh is not on PATH, so doctor did not list the repository's secrets: install gh, or check that the repository's settings hold ANTHROPIC_API_KEY"
		signIn   = "warn: gh is not signed in, so doctor did not read the repository's secrets, variables or visibility: run gh auth login, then doctor again"
	)
	root := gitRepository(t)
	writeFile(t, filepath.Join(root, initOut[githubHost]), pinnedRecipe(t, "github-claude-code.yml", "claude"))
	warns := func(host doctorHost) []string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := doctor(context.Background(), root, releaseBuild, host, nil, &stdout, &stderr); code != 0 {
			t.Fatalf("exit %d:\n%s%s", code, stdout.String(), stderr.String())
		}
		var lines []string
		for line := range strings.SplitSeq(stdout.String(), "\n") {
			if strings.HasPrefix(line, "warn: ") {
				lines = append(lines, line)
			}
		}
		return lines
	}
	for name, check := range map[string]struct {
		gh   string
		want []string
	}{
		"no gh":                      {"", []string{noRemote, noGh}},
		"a gh that finds no remote":  {"no git remotes found", []string{noRemote}},
		"a gh that holds no sign-in": {"To get started with GitHub CLI, please run:  gh auth login", []string{noRemote, signIn}},
	} {
		if got := warns(gitAndGh(t, check.gh)); !slices.Equal(got, check.want) {
			t.Errorf("%s: doctor warns\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(check.want, "\n"))
		}
	}
	runGit(t, root, "remote", "add", "origin", "https://github.com/example/widgets.git")
	if got := warns(gitAndGh(t, "")); !slices.Equal(got, []string{noGh}) {
		t.Errorf("with a remote doctor warns\n%s\nwant\n%s", strings.Join(got, "\n"), noGh)
	}
	fact, _, _ := strings.Cut(noRemote, ": create ")
	troubleshootingLists(t, fact)
}

// markingGh puts git and a gh that leaves a mark and fails first on PATH,
// and returns the mark's path.
func markingGh(t *testing.T) string {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin, mark := t.TempDir(), filepath.Join(t.TempDir(), "gh-ran")
	writeFile(t, filepath.Join(bin, "gh"), "#!/bin/sh\ntouch "+mark+"\nexit 1\n")
	if err := os.Chmod(filepath.Join(bin, "gh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return mark
}

// TestDoctorOutsideARepositorySaysSo runs doctor in a directory no git
// repository holds. One line fails and says so, doctor checks this machine
// alone, and it never runs gh. In a repository the line is not printed.
func TestDoctorOutsideARepositorySaysSo(t *testing.T) {
	const outside = "fail: this directory is in no git repository, so doctor checked only this machine: run doctor at the root of your repository"
	inside := gitRepository(t)
	mark := markingGh(t)
	directory := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(directory))
	host := doctorHost{getenv: func(string) string { return "" }, lookPath: exec.LookPath, output: runOutput, now: func() time.Time { return connectNow }}
	var stdout, stderr bytes.Buffer
	code := doctor(context.Background(), directory, releaseBuild, host, nil, &stdout, &stderr)
	if code != exitRejected || lineWith(stdout.String(), "fail: ") != outside {
		t.Fatalf("exit %d, want 1 and %q:\n%s%s", code, outside, stdout.String(), stderr.String())
	}
	for _, said := range []string{"warn: gh ", "costroid.yml", "workflow", "init github"} {
		if strings.Contains(stdout.String(), said) {
			t.Errorf("outside a repository doctor printed %q:\n%s", said, stdout.String())
		}
	}
	if _, err := os.Stat(mark); !errors.Is(err, os.ErrNotExist) {
		t.Error("doctor ran gh outside a repository")
	}

	stdout.Reset()
	doctor(context.Background(), inside, releaseBuild, host, nil, &stdout, &stderr)
	if strings.Contains(stdout.String(), "no git repository") {
		t.Errorf("in a repository doctor says it is in none:\n%s", stdout.String())
	}
}

// TestDoctorReadsAGitLabProject runs doctor after costroid init gitlab, with
// gh on PATH. doctor holds the template to lint-recipes and its pins as it
// holds a workflow's, names the CI/CD variables it does not read, never runs
// gh and never sends the project to init github. A pin that names no release
// fails, and a project with no template is sent to init gitlab.
func TestDoctorReadsAGitLabProject(t *testing.T) {
	template := filepath.Join(".gitlab", "costroid.yml")
	initGitLab := func(t *testing.T, args ...string) string {
		t.Helper()
		root := t.TempDir()
		if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, append([]string{"gitlab", "--agent", "claude"}, args...)...); code != 0 {
			t.Fatalf("init exited %d: %s", code, stderr)
		}
		return root
	}
	lineOf := func(t *testing.T, path, variable string) string {
		t.Helper()
		for index, line := range strings.Split(readFile(t, path), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), variable+":") {
				return strconv.Itoa(index + 1)
			}
		}
		t.Fatalf("%s sets no %s", path, variable)
		return ""
	}
	neverGitHub := func(t *testing.T, host *fakeHost, stdout string) {
		t.Helper()
		for _, command := range host.ran {
			if strings.HasPrefix(command, "gh ") {
				t.Errorf("doctor ran %s on a GitLab project", command)
			}
		}
		if strings.Contains(stdout, "init github") || strings.Contains(stdout, ".github/workflows") {
			t.Errorf("doctor sent a GitLab project to GitHub:\n%s", stdout)
		}
	}

	for _, test := range []struct{ label, path string }{
		{"the template init writes", template},
		{"a template the pipeline includes", filepath.Join("ci", "costroid.yml")},
	} {
		t.Run(test.label, func(t *testing.T) {
			root := initGitLab(t, "--out", test.path)
			host := ghHost("", "")
			code, stdout, stderr := runDoctor(t, root, host)
			if code != 0 || strings.Contains(stdout, "warn: ") || strings.Contains(stdout, "fail: ") {
				t.Fatalf("exit %d on what init wrote:\n%s%s", code, stdout, stderr)
			}
			shown := filepath.ToSlash(test.path)
			for _, want := range []string{
				"ok: costroid " + testRelease,
				"ok: " + shown + ": costroid lint-recipes finds nothing",
				"ok: " + shown + ":" + lineOf(t, filepath.Join(root, test.path), "COSTROID_VERSION") + ": Costroid pinned to " + testRelease + " at the commit COSTROID_COMMIT names",
				"ok: claude 2.1.316 is on PATH",
				"ok: on GitLab doctor reads no CI/CD variables; the template needs ANTHROPIC_API_KEY scoped to the environment costroid-agent and COSTROID_GITLAB_TOKEN to costroid-report, each with Protect variable cleared",
				"costroid: doctor: 0 fail, 0 warn, ",
			} {
				if lineWith(stdout, want) == "" {
					t.Errorf("no line starts %q:\n%s", want, stdout)
				}
			}
			neverGitHub(t, host, stdout)
		})
	}

	t.Run("a template with no agent", func(t *testing.T) {
		root := initGitLab(t, "--agent", noAgent)
		writeFile(t, filepath.Join(root, "infra", "main.tf"), "")
		code, stdout, stderr := runDoctor(t, root, ghHost("", ""))
		if code != 0 || strings.Contains(stdout, "warn: ") || strings.Contains(stdout, "fail: ") {
			t.Fatalf("exit %d on what init wrote:\n%s%s", code, stdout, stderr)
		}
		want := "ok: on GitLab doctor reads no CI/CD variables; the template needs your cloud's credential scoped to the environment costroid-plan and COSTROID_GITLAB_TOKEN to costroid-report"
		if lineWith(stdout, want) == "" {
			t.Errorf("no line starts %q:\n%s", want, stdout)
		}
	})

	for _, pin := range []struct{ label, from, to, want string }{
		{"a branch", "COSTROID_COMMIT: " + testCommit, "COSTROID_COMMIT: main", "COSTROID_COMMIT main is not a full commit SHA: "},
		{"the zero SHA", "COSTROID_COMMIT: " + testCommit, "COSTROID_COMMIT: " + zeroCommit, "COSTROID_COMMIT is the zero SHA, which names no release: "},
		{"no release", "COSTROID_VERSION: " + testRelease, "COSTROID_VERSION: latest", "COSTROID_VERSION latest names no release: "},
	} {
		t.Run(pin.label, func(t *testing.T) {
			root := initGitLab(t)
			path := filepath.Join(root, template)
			changed := strings.Replace(readFile(t, path), pin.from, pin.to, 1)
			writeFile(t, path, changed)
			variable, _, _ := strings.Cut(pin.from, ":")
			host := ghHost("", "")
			code, stdout, _ := runDoctor(t, root, host)
			want := "fail: .gitlab/costroid.yml:" + lineOf(t, path, variable) + ": " + pin.want
			if code != exitRejected || lineWith(stdout, want) == "" {
				t.Errorf("exit %d, want 1 and a line that starts %q:\n%s", code, want, stdout)
			}
			neverGitHub(t, host, stdout)
		})
	}

	for _, pinned := range []struct{ release, want string }{
		{"1.0.0-alpha.9", " is newer than 1.0.0-alpha.9, which .gitlab/costroid.yml:%s pins: to move the pin, run the costroid init command that wrote the file again with --force and put back the lines you had changed, as https://docs.costroid.com/upgrade shows, or install 1.0.0-alpha.9"},
		{"1.0.0-alpha.11", ", and .gitlab/costroid.yml:%s pins 1.0.0-alpha.11: install 1.0.0-alpha.11, the release the workflow runs, as https://docs.costroid.com/install shows"},
	} {
		t.Run("a template of "+pinned.release, func(t *testing.T) {
			root := initGitLab(t)
			path := filepath.Join(root, template)
			writeFile(t, path, strings.Replace(readFile(t, path), "COSTROID_VERSION: "+testRelease, "COSTROID_VERSION: "+pinned.release, 1))
			_, stdout, _ := runDoctor(t, root, ghHost("", ""))
			want := "warn: costroid " + testRelease + fmt.Sprintf(pinned.want, lineOf(t, path, "COSTROID_VERSION"))
			if got := lineWith(stdout, "warn: costroid "); got != want {
				t.Errorf("got  %q\nwant %q", got, want)
			}
		})
	}

	t.Run("no template", func(t *testing.T) {
		root := doctorRepository(t, map[string]string{gitlabCI: "test:\n  script: make test\n"})
		host := ghHost("", "")
		_, stdout, _ := runDoctor(t, root, host)
		if want := "warn: no GitLab template installs Costroid: run costroid init gitlab --agent claude"; lineWith(stdout, "warn: no ") != want {
			t.Errorf("no line %q:\n%s", want, stdout)
		}
		neverGitHub(t, host, stdout)
	})
}

// aliasedTrigger moves a workflow's pull_request trigger under an anchor and
// reads it back through on: *events.
func aliasedTrigger(t *testing.T, source, trigger string) string {
	t.Helper()
	moved := strings.Replace(source, "on:\n"+trigger, "x-events: &events\n"+trigger+"on: *events\n", 1)
	if moved == source {
		t.Fatalf("the workflow has no trigger %q", trigger)
	}
	return moved
}

func TestDoctorWarnsOnTwoAgentsBehindAnAliasedTrigger(t *testing.T) {
	recipe := pinnedRecipe(t, "github-claude-code.yml", "claude")
	_, trigger, _ := strings.Cut(recipe, "\non:\n")
	trigger, _, _ = strings.Cut(trigger, "\n\n")
	files := map[string]string{
		".github/workflows/costroid.yml": aliasedTrigger(t, recipe, trigger+"\n"),
		".github/workflows/claude.yml":   aliasedTrigger(t, existingReview, "  pull_request:\n    types: [opened, synchronize]\n"),
	}
	_, stdout, stderr := runDoctor(t, doctorRepository(t, files), ghHost("ANTHROPIC_API_KEY\n", ""))
	want := "warn: .github/workflows/claude.yml and .github/workflows/costroid.yml each run an agent on pull_request, so each pull request pays for 2 runs: " +
		"keep one of them. To keep .github/workflows/claude.yml, delete the others and run costroid init github --agent claude-code-action --existing .github/workflows/claude.yml, which prints the patch that reports from it"
	if got := lineWith(stdout, "warn: .github/workflows/claude.yml and"); got != want {
		t.Errorf("got %q, want %q:\n%s%s", got, want, stdout, stderr)
	}
}

func TestDoctorReadsPermissionsBehindAMergeKey(t *testing.T) {
	workflow := "x-read: &read\n  contents: read\non: pull_request\njobs:\n  report:\n    runs-on: ubuntu-24.04\n    permissions:\n      <<: *read\n      checks: write\n    steps:\n      - run: echo\n"
	root := doctorRepository(t, map[string]string{".github/workflows/costroid.yml": workflow})
	host := ghHost("", "")
	event := filepath.Join(t.TempDir(), "event.json")
	writeFile(t, event, `{"pull_request":{"head":{"repo":{"full_name":"acme/widgets"}}}}`)
	host.env = map[string]string{
		"GITHUB_ACTIONS": "true", "GITHUB_EVENT_NAME": "pull_request", "GITHUB_EVENT_PATH": event, "GITHUB_REPOSITORY": "acme/widgets",
		"GITHUB_WORKFLOW_REF": "acme/widgets/.github/workflows/costroid.yml@refs/pull/7/merge", "GITHUB_JOB": "report",
	}
	_, stdout, _ := runDoctor(t, root, host, "--ci")
	if want := "ok: job report of .github/workflows/costroid.yml declares permissions checks: write, contents: read"; lineWith(stdout, want) != want {
		t.Errorf("no line %q:\n%s", want, stdout)
	}
}

// doctorToken is an integration token. No four characters of what follows
// its prefix appear in anything doctor prints of its own.
const doctorToken = "costroid_it_" + "Qw7Ze2Rx9Tb4Yn6Um1Kp3Hs5Jd8Lf0Gc-Va_Xo2Ni4M"

// doctorPlatform answers as Costroid Platform's GET /tokens/current and GET
// /identity, to doctorToken alone, and keeps the paths it answered.
type doctorPlatform struct {
	server *httptest.Server
	// scopes and installations are JSON arrays for the answers.
	scopes, installations string
	// refuse is a code every request is refused with.
	refuse string

	mu    sync.Mutex
	asked []string
}

func newDoctorPlatform(t *testing.T) *doctorPlatform {
	t.Helper()
	stub := &doctorPlatform{scopes: `["identity:read","installations:write","rows:write"]`, installations: "[]"}
	stub.server = httptest.NewServer(http.HandlerFunc(stub.serve))
	t.Cleanup(stub.server.Close)
	return stub
}

func (s *doctorPlatform) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if code := s.refuse; code != "" || r.Header.Get("Authorization") != "Bearer "+doctorToken {
		if code == "" {
			code = "AUTH_TOKEN_INVALID"
		}
		w.WriteHeader(http.StatusUnauthorized)
		// The message holds the token, so a test sees it if doctor prints
		// more of a refusal than its code.
		w.Write([]byte(`{"error":{"code":"` + code + `","message":"` + doctorToken + `"}}`))
		return
	}
	s.asked = append(s.asked, r.URL.Path)
	token := `{"id":"tok_01JEXAMPLE0001","scopes":` + s.scopes + `,"created_at":"2026-10-01T08:00:00Z","expires_at":"2027-01-01T08:00:00Z","last_used_at":null}`
	switch r.URL.Path {
	case integrationPath + "/tokens/current":
		w.Write([]byte(token))
	case integrationPath + "/identity":
		w.Write([]byte(`{"contract":{"version":"0.2","tag_set":"tags/v0.2","focus_row":"focus-row/v0.3"},` +
			`"tenant":{"id":"` + testTenant + `","name":"Example Inc","region":"eu"},` +
			`"account":{"id":"acct_01JEXAMPLE0001","role":"admin"},"token":` + token + `,"installations":` + s.installations + `}`))
	default:
		http.Error(w, "", http.StatusNotFound)
	}
}

func (s *doctorPlatform) paths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.asked)
}

// platformHost is ghHost with the platform's URL and the token set in the
// shell, outside CI, where gh names the owner 7204411.
func (s *doctorPlatform) platformHost(secrets string) *fakeHost {
	host := ghHost(secrets, "")
	host.env[platformVariable] = s.server.URL
	host.env[platformTokenVariable] = doctorToken
	host.outputs["gh api repos/{owner}/{repo} --jq .owner.id"] = testOwner + "\n"
	return host
}

func TestDoctorReadsPlatformScopes(t *testing.T) {
	const (
		every    = "COSTROID_PLATFORM_TOKEN in this shell carries identity:read, installations:write and rows:write, and expires at 2027-01-01T08:00:00Z"
		owner    = "github-owner:" + testOwner
		connects = ": run costroid connect from a scheduled job, as https://docs.costroid.com/connect says"
	)
	revoked := `[{"id":"` + owner + `","tenant_id":"` + testTenant + `","owner_id":"` + testOwner + `","status":"revoked","proof_kind":"ci_oidc","bound_at":"2026-10-01T08:02:11Z","proven_at":"2026-10-02T08:00:00Z","ended_at":"2026-10-03T08:00:00Z"}]`
	for _, check := range []struct {
		name, scopes, installations, refuse string
		want                                []string
		paths                               int
	}{
		{name: "bound", installations: activeInstallation(owner, connectNow.Add(-3*time.Hour)), paths: 2, want: []string{
			"ok: " + every,
			"ok: " + owner + " is bound to tenant " + testTenant + ", proven at 2026-11-08T06:00:00Z",
		}},
		{name: "a scope lacking", scopes: `["identity:read","rows:write"]`, paths: 2, want: []string{
			"warn: COSTROID_PLATFORM_TOKEN in this shell carries identity:read and rows:write, and expires at 2027-01-01T08:00:00Z, and lacks installations:write: create one with identity:read, installations:write and rows:write, as https://docs.costroid.com/connect says",
		}},
		{name: "no identity:read", scopes: `["rows:write","quotas:read"]`, paths: 1, want: []string{
			"warn: COSTROID_PLATFORM_TOKEN in this shell carries rows:write and quotas:read, and expires at 2027-01-01T08:00:00Z, and lacks identity:read and installations:write: ",
		}},
		{name: "unbound", paths: 2, want: []string{
			"ok: " + every,
			"warn: tenant " + testTenant + " holds no binding of " + owner + ", so Costroid Platform refuses its rows with INSTALLATION_NOT_BOUND" + connects,
		}},
		{name: "stale", installations: activeInstallation(owner, connectNow.Add(-8*24*time.Hour)), paths: 2, want: []string{
			"warn: " + owner + " is bound to tenant " + testTenant + ", last proven at 2026-10-31T09:00:00Z, more than 7 days ago, so another tenant's proof can displace it" + connects,
		}},
		{name: "revoked", installations: revoked, paths: 2, want: []string{
			"warn: " + owner + " was bound to tenant " + testTenant + " and is revoked, so Costroid Platform refuses its rows with INSTALLATION_NOT_BOUND" + connects,
		}},
		{name: "refused", refuse: "AUTH_TOKEN_INVALID", paths: 0, want: []string{
			"warn: Costroid Platform refused the token request: 401 AUTH_TOKEN_INVALID: the token is unknown, expired or revoked, so create one on Costroid Platform",
		}},
	} {
		t.Run(check.name, func(t *testing.T) {
			stub := newDoctorPlatform(t)
			if check.scopes != "" {
				stub.scopes = check.scopes
			}
			if check.installations != "" {
				stub.installations = check.installations
			}
			stub.refuse = check.refuse
			root := doctorRepository(t, map[string]string{".github/workflows/costroid.yml": pinnedRecipe(t, "github-claude-code.yml", "claude")})
			_, stdout, stderr := runDoctor(t, root, stub.platformHost("ANTHROPIC_API_KEY\nCOSTROID_PLATFORM_TOKEN\n"))
			for _, want := range append(check.want, "ok: the repository has the secret COSTROID_PLATFORM_TOKEN") {
				if lineWith(stdout, want) == "" {
					t.Errorf("no line starts %q:\n%s%s", want, stdout, stderr)
				}
			}
			if asked := stub.paths(); len(asked) != check.paths {
				t.Errorf("doctor asked %q, want %d requests", asked, check.paths)
			}
			if leaked := printsAnyOf(stdout+stderr, strings.TrimPrefix(doctorToken, "costroid_it_")); leaked != "" {
				t.Errorf("doctor printed %q of the token:\n%s", leaked, stdout)
			}
		})
	}
}

func TestDoctorNamesThePlatformTokenByItsSecret(t *testing.T) {
	stub := newDoctorPlatform(t)
	root := doctorRepository(t, map[string]string{".github/workflows/costroid.yml": pinnedRecipe(t, "github-claude-code.yml", "claude")})

	host := stub.platformHost("ANTHROPIC_API_KEY\n")
	delete(host.env, platformTokenVariable)
	_, stdout, _ := runDoctor(t, root, host)
	for _, want := range []string{
		"warn: gh secret list names no repository secret COSTROID_PLATFORM_TOKEN; an organization or environment secret of that name is not listed here: gh secret set COSTROID_PLATFORM_TOKEN, unless the organization or the environment already holds it",
		"ok: COSTROID_PLATFORM_TOKEN is not set in this shell, so doctor did not read its scopes or the binding; set it to the integration token to check them",
	} {
		if lineWith(stdout, want) != want {
			t.Errorf("no line %q:\n%s", want, stdout)
		}
	}

	host = stub.platformHost("ANTHROPIC_API_KEY\n")
	host.env[platformTokenVariable] = fakeKey
	code, stdout, _ := runDoctor(t, root, host)
	if want := "fail: COSTROID_PLATFORM_TOKEN is not an integration token, which starts costroid_it_: create one on Costroid Platform, as https://docs.costroid.com/connect says"; code != exitRejected || lineWith(stdout, want) != want {
		t.Errorf("exit %d, want %d and %q:\n%s", code, exitRejected, want, stdout)
	}

	host = stub.platformHost("ANTHROPIC_API_KEY\n")
	host.env[platformTokenVariable] = integrationTokenPrefix + "cut-short"
	code, stdout, _ = runDoctor(t, root, host)
	if want := "fail: COSTROID_PLATFORM_TOKEN starts costroid_it_ but is not a whole integration token: copy it again from Costroid Platform, with no space or line break around it"; code != exitRejected || lineWith(stdout, want) != want {
		t.Errorf("exit %d, want %d and %q:\n%s", code, exitRejected, want, stdout)
	}

	host = ghHost("ANTHROPIC_API_KEY\n", "COSTROID_PLATFORM_URL\thttps://app.costroid.com\t2026-11-01T09:00:00Z\n")
	_, stdout, _ = runDoctor(t, root, host)
	for _, want := range []string{
		"ok: the repository sets COSTROID_PLATFORM_URL, so the ingest job sends the rows to Costroid Platform",
		"warn: gh secret list names no repository secret COSTROID_PLATFORM_TOKEN; ",
	} {
		if lineWith(stdout, want) == "" {
			t.Errorf("no line starts %q:\n%s", want, stdout)
		}
	}
	if len(stub.paths()) != 0 || strings.Contains(stdout, "in this shell carries") {
		t.Errorf("doctor asked the platform without COSTROID_PLATFORM_URL in this shell:\n%s", stdout)
	}
}

// withEnvironment adds lines to job of a workflow, after its runs-on: key.
func withEnvironment(t *testing.T, source, job, lines string) string {
	t.Helper()
	start := strings.Index(source, "\n  "+job+":\n")
	if start < 0 {
		t.Fatalf("the workflow has no job %s", job)
	}
	const runsOn = "\n    runs-on: ubuntu-24.04\n"
	at := strings.Index(source[start:], runsOn)
	if at < 0 {
		t.Fatalf("job %s has no runs-on: key", job)
	}
	at += start + len(runsOn)
	return source[:at] + lines + source[at:]
}

// ranEnvironmentListing reports whether doctor asked gh for an environment's
// secrets.
func ranEnvironmentListing(host *fakeHost) bool {
	return slices.ContainsFunc(host.ran, func(command string) bool { return strings.HasPrefix(command, "gh secret list --env") })
}

func TestDoctorReadsTheJobsEnvironmentSecrets(t *testing.T) {
	recipe := pinnedRecipe(t, "github-claude-code.yml", "claude")
	const (
		inDemo    = "    environment: demo\n"
		namedDemo = "    environment:\n      name: demo\n      url: https://demo.example\n"
		repoLine  = "warn: gh secret list names no repository secret ANTHROPIC_API_KEY"
	)
	for name, check := range map[string]struct {
		environment, repository string
		// listing is what gh secret list --env demo prints, or "fail".
		listing string
		want    string
	}{
		"a string": {environment: inDemo, listing: "ANTHROPIC_API_KEY\t2026-11-09T08:00:00Z\n",
			want: "ok: the environment demo has the secret ANTHROPIC_API_KEY"},
		"a name": {environment: namedDemo, listing: "ANTHROPIC_API_KEY\t2026-11-09T08:00:00Z\n",
			want: "ok: the environment demo has the secret ANTHROPIC_API_KEY"},
		"through an alias": {environment: "    environment: *environment\n", listing: "ANTHROPIC_API_KEY\t2026-11-09T08:00:00Z\n",
			want: "ok: the environment demo has the secret ANTHROPIC_API_KEY"},
		"held by the repository": {environment: inDemo, repository: "ANTHROPIC_API_KEY\n", listing: "OTHER\n",
			want: "ok: the repository has the secret ANTHROPIC_API_KEY"},
		"held by neither": {environment: inDemo, listing: "OTHER\n",
			want: "warn: gh secret list names no secret ANTHROPIC_API_KEY in the environment demo or the repository; an organization secret of that name is not listed here: gh secret set ANTHROPIC_API_KEY --env demo, unless the organization already holds it"},
		"the listing fails": {environment: inDemo, listing: "fail",
			want: "warn: gh secret list --env demo failed, so doctor did not check the secrets of the environment demo: gh secret list --env demo exited 1: not answered: fix what gh's error says, then run doctor again"},
	} {
		t.Run(name, func(t *testing.T) {
			source := withEnvironment(t, recipe, "agent", check.environment)
			source = withEnvironment(t, source, "ingest", check.environment)
			if strings.Contains(check.environment, "*environment") {
				source = "x-environment: &environment demo\n" + source
			}
			root := doctorRepository(t, map[string]string{".github/workflows/costroid.yml": source})
			host := ghHost(check.repository, "COSTROID_PLATFORM_URL\thttps://app.costroid.com\t2026-11-01T09:00:00Z\n")
			if check.listing != "fail" {
				host.outputs["gh secret list --env demo"] = check.listing
			}
			code, stdout, stderr := runDoctor(t, root, host)
			if code != 0 || lineWith(stdout, check.want) != check.want {
				t.Errorf("exit %d, want 0 and %q:\n%s%s", code, check.want, stdout, stderr)
			}
			if got := lineWith(stdout, repoLine); got != "" {
				t.Errorf("doctor sent a job of the environment demo to the repository's secrets: %q", got)
			}
			if lines := strings.Count(stdout, "--env demo failed"); check.listing == "fail" && lines != 1 {
				t.Errorf("%d lines say the listing of demo failed, want 1 for its two secrets:\n%s", lines, stdout)
			}
			if listed := slices.DeleteFunc(slices.Clone(host.ran), func(command string) bool { return command != "gh secret list --env demo" }); len(listed) != 1 {
				t.Errorf("doctor listed the environment demo %d times, want 1: %q", len(listed), host.ran)
			}
		})
	}
}

func TestDoctorKeepsRepositorySecretLines(t *testing.T) {
	recipe := pinnedRecipe(t, "github-claude-code.yml", "claude")
	files := map[string]string{
		".github/workflows/costroid.yml": recipe,
		".github/workflows/codex.yml":    pinnedRecipe(t, "github-codex-action.yml", "codex-action"),
	}
	host := ghHost("ANTHROPIC_API_KEY\t2026-11-01T09:00:00Z\n", "")
	_, stdout, stderr := runDoctor(t, doctorRepository(t, files), host)
	want := "ok: the repository has the secret ANTHROPIC_API_KEY\n" +
		"warn: gh secret list names no repository secret OPENAI_API_KEY; an organization or environment secret of that name is not listed here: gh secret set OPENAI_API_KEY, unless the organization or the environment already holds it\n"
	if !strings.Contains(stdout, "\n"+want) {
		t.Errorf("the repository's secret lines changed, want\n%s\nin:\n%s%s", want, stdout, stderr)
	}
	if ranEnvironmentListing(host) {
		t.Errorf("doctor listed an environment no job names: %q", host.ran)
	}

	files[".github/workflows/costroid.yml"] = withEnvironment(t, recipe, "agent", "    environment: demo\n")
	files[".github/workflows/claude.yml"] = existingReview
	host = ghHost("", "")
	host.outputs["gh secret list --env demo"] = "ANTHROPIC_API_KEY\t2026-11-09T08:00:00Z\n"
	_, stdout, stderr = runDoctor(t, doctorRepository(t, files), host)
	for _, want := range []string{
		"ok: the environment demo has the secret ANTHROPIC_API_KEY",
		"warn: gh secret list names no repository secret ANTHROPIC_API_KEY; an organization or environment secret of that name is not listed here: gh secret set ANTHROPIC_API_KEY, unless the organization or the environment already holds it",
	} {
		if lineWith(stdout, want) != want {
			t.Errorf("a job of demo and a job of no environment both read the key, and no line %q:\n%s%s", want, stdout, stderr)
		}
	}
}

func TestDoctorSaysAnEnvironmentExpressionIsUnread(t *testing.T) {
	recipe := pinnedRecipe(t, "github-claude-code.yml", "claude")
	source := withEnvironment(t, recipe, "agent", "    environment: ${{ inputs.target }}\n")
	source = withEnvironment(t, source, "ingest", "    environment:\n      name: ${{ inputs.target }}\n")
	root := doctorRepository(t, map[string]string{".github/workflows/costroid.yml": source})
	const said = "names an environment by the expression"
	variables := "COSTROID_PLATFORM_URL\thttps://app.costroid.com\t2026-11-01T09:00:00Z\n"

	host := ghHost("", variables)
	code, stdout, stderr := runDoctor(t, root, host)
	want := "warn: .github/workflows/costroid.yml names an environment by the expression ${{ inputs.target }}, which doctor does not resolve, so it did not list that environment's secrets: check that every environment it can name holds ANTHROPIC_API_KEY and COSTROID_PLATFORM_TOKEN"
	if code != 0 || lineWith(stdout, want) != want {
		t.Errorf("exit %d, want 0 and %q:\n%s%s", code, want, stdout, stderr)
	}
	if lines := strings.Count(stdout, said); lines != 1 {
		t.Errorf("%d lines say the expression is unread, want 1 for its two jobs and two secrets:\n%s", lines, stdout)
	}
	if ranEnvironmentListing(host) {
		t.Errorf("doctor guessed an environment from the expression: %q", host.ran)
	}
	for _, name := range []string{"ANTHROPIC_API_KEY", "COSTROID_PLATFORM_TOKEN"} {
		if got := lineWith(stdout, "warn: gh secret list names no repository secret "+name); got != "" {
			t.Errorf("doctor sent a job of an unresolved environment to the repository's secrets: %q", got)
		}
	}

	host = ghHost("ANTHROPIC_API_KEY\nCOSTROID_PLATFORM_TOKEN\n", variables)
	_, stdout, _ = runDoctor(t, root, host)
	if strings.Contains(stdout, said) || lineWith(stdout, "ok: the repository has the secret ANTHROPIC_API_KEY") == "" {
		t.Errorf("the repository holds both secrets, so the expression decides nothing:\n%s", stdout)
	}
}

// TestDoctorTellsANewerBinaryToMoveThePin runs a binary newer than the
// workflow it wrote, and then the command the line names, which leaves
// nothing to say.
func TestDoctorTellsANewerBinaryToMoveThePin(t *testing.T) {
	root := t.TempDir()
	older := buildInfo{version: "1.0.0-alpha.9", commit: testCommit}
	if code, _, stderr := runInit(t, root, older, costroid.Recipes, "github", "--agent", "claude"); code != 0 {
		t.Fatalf("init exited %d: %s", code, stderr)
	}
	_, stdout, _ := runDoctor(t, root, ghHost("", ""))
	if want := "warn: costroid " + testRelease + " is newer than 1.0.0-alpha.9, which .github/workflows/costroid.yml:"; lineWith(stdout, want) == "" {
		t.Errorf("no line starts %q:\n%s", want, stdout)
	}
	if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, "github", "--agent", "claude", "--force"); code != 0 {
		t.Fatalf("init --force exited %d: %s", code, stderr)
	}
	_, stdout, _ = runDoctor(t, root, ghHost("", ""))
	if lineWith(stdout, "ok: costroid "+testRelease) == "" {
		t.Errorf("after init --force the binary's line is not ok:\n%s", stdout)
	}
}

func TestLaterRelease(t *testing.T) {
	ordered := []string{"1.0.0-alpha", "1.0.0-alpha.9", "1.0.0-alpha.10", "1.0.0-alpha.71", "1.0.0-beta.2", "1.0.0", "1.0.1-alpha.1", "1.2.0", "1.10.0"}
	for i, a := range ordered {
		for j, b := range ordered {
			if got := laterRelease(a, "v"+b); got != (i > j) {
				t.Errorf("%s after %s: %t", a, b, got)
			}
		}
	}
}
