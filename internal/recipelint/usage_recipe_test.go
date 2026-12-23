package recipelint

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const usageRecipe = "github-usage-from-bill.yml"

// TestOnlyTheStepThatReadsTheBillGetsItsToken holds the recipe to what its
// header and the guide say: the token that reads the whole bill stands in one
// step's environment, in a job of the environment the guide names that can
// write nothing, and the job that can write holds no secret.
func TestOnlyTheStepThatReadsTheBillGetsItsToken(t *testing.T) {
	jobs := field(document(t, read(t, filepath.Join(recipesDir, usageRecipe))), "jobs")
	holds := map[string][]string{}
	for _, job := range entries(jobs) {
		for _, step := range sequence(field(job.value, "steps")) {
			for _, secret := range strings.Split(text(step), "secrets.")[1:] {
				name, _, _ := strings.Cut(secret, " ")
				holds[name] = append(holds[name], job.key.Value+": "+scalarField(step, "name"))
			}
		}
	}
	for secret, want := range map[string]string{
		"COSTROID_USAGE_TOKEN":  "read-bill: Read the bill",
		"AWS_ACCESS_KEY_ID":     "read-bill: Plan",
		"AWS_SECRET_ACCESS_KEY": "read-bill: Plan",
	} {
		if !slices.Equal(holds[secret], []string{want}) {
			t.Errorf("%s goes to %q, want %q alone", secret, holds[secret], want)
		}
		delete(holds, secret)
	}
	if len(holds) != 0 {
		t.Errorf("the recipe reads the secrets %v too", holds)
	}
	reads, writes := field(jobs, "read-bill"), field(jobs, "propose")
	if granted := grants(field(reads, "permissions")); len(granted) != 1 || granted["contents"] != "read" {
		t.Errorf("the job that reads the bill holds %v", granted)
	}
	if name := scalarField(reads, "environment"); name != "costroid-usage" {
		t.Errorf("the job that reads the bill names the environment %q", name)
	}
	for _, step := range sequence(field(writes, "steps")) {
		if strings.HasPrefix(scalarField(step, "uses"), checkoutAction) {
			t.Error("the job that can write checks out the repository")
		}
	}
}

// TestAUsageJobRunsForTheDefaultBranchAlone takes the job that reads the bill
// past its least, one edit at a time.
func TestAUsageJobRunsForTheDefaultBranchAlone(t *testing.T) {
	source := read(t, filepath.Join(recipesDir, usageRecipe))
	const (
		branch = "      && (github.event_name == 'schedule'\n      || github.ref == format('refs/heads/{0}', github.event.repository.default_branch))\n"
		token  = "          COSTROID_PLATFORM_TOKEN: ${{ secrets.COSTROID_USAGE_TOKEN }}\n"
		prices = "      - name: Build the prices\n"
	)
	for _, change := range []edit{
		{"a pull_request event", "  workflow_dispatch:\n", "  workflow_dispatch:\n  pull_request:\n", RuleUsageJob},
		{"a push event", "  workflow_dispatch:\n", "  push:\n", RuleUsageJob},
		{"no default branch", branch, "", RuleUsageJob},
		{"the default branch or another", branch, strings.Replace(branch, "&&", "||", 1), RuleUsageJob},
		{"an agent", prices, "      - run: claude -p hello\n" + prices, RuleUsageJob},
		{"no token on the step", token, "", RuleUsageJob},
		{"a token in the file", token, "          COSTROID_PLATFORM_TOKEN: costroid_it_AbCdEfGhIjKlMnOpQrStUvWxYz0123456789-_AbCdE\n", RuleUsageJob},
	} {
		t.Run(change.name, func(t *testing.T) { expectRule(t, source, change) })
	}
}

// usageStep is the script of a step of the recipe.
func usageStep(t *testing.T, job, name string) string {
	t.Helper()
	jobs := field(document(t, read(t, filepath.Join(recipesDir, usageRecipe))), "jobs")
	for _, step := range sequence(field(field(jobs, job), "steps")) {
		if scalarField(step, "name") == name {
			return scalarField(step, "run")
		}
	}
	t.Fatalf("the job %s has no step %q", job, name)
	return ""
}

// inDirectory runs a script as GitHub runs a step with shell: bash, in dir.
func inDirectory(t *testing.T, dir, script string, env ...string) (string, error) {
	t.Helper()
	command := exec.Command("bash", "--noprofile", "--norc", "-eo", "pipefail", "-c", script)
	command.Dir = dir
	command.Env = append(os.Environ(), env...)
	output, err := command.CombinedOutput()
	return string(output), err
}

// TestAUsageFileThatDidNotChangeProposesNothing runs the step that compares
// the file with the default branch's: a new file and a changed one name the
// bill's month, and one that is the same, or holds nothing from a bill, names
// none.
func TestAUsageFileThatDidNotChangeProposesNothing(t *testing.T) {
	const (
		own  = "version: 1\nresources:\n  aws_nat_gateway.main:\n    data_processed_gb:\n"
		bill = own + "# From your bill.\nbilled:\n  month: 2026-11\n  resources:\n    aws_nat_gateway.main:\n      data_processed_gb: 812.4\n"
	)
	script := usageStep(t, "read-bill", "See what changed")
	for name, tc := range map[string]struct{ before, after, want string }{
		"a new file":       {"", bill, "month=2026-11\n"},
		"a changed file":   {own, bill, "month=2026-11\n"},
		"the same file":    {bill, bill, ""},
		"nothing billed":   {"", own, "month=\n"},
		"no file":          {"", "", ""},
		"typical and bill": {own, bill + "typical:\n  month: 2026-10\n", "month=2026-11\n"},
	} {
		t.Run(name, func(t *testing.T) {
			dir, out := t.TempDir(), filepath.Join(t.TempDir(), "output")
			write := func(text string) {
				if text == "" {
					return
				}
				if err := os.WriteFile(filepath.Join(dir, "costroid-usage.yaml"), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			write(tc.before)
			if output, err := inDirectory(t, dir, "git init -q . && git add -A && git -c user.name=a -c user.email=a@example.com commit -q --allow-empty -m one"); err != nil {
				t.Fatalf("%v: %s", err, output)
			}
			write(tc.after)
			if output, err := inDirectory(t, dir, script, "GITHUB_OUTPUT="+out); err != nil {
				t.Fatalf("%v: %s", err, output)
			}
			got, err := os.ReadFile(out)
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Errorf("the step answers %q, want %q", got, tc.want)
			}
		})
	}
}

// answeringGH is a gh that keeps what each call was given and answers it as
// GitHub does.
const answeringGH = `#!/usr/bin/env bash
printf '%s\n' "$*" >> "$CALLS"
case "$*" in
  *matching-refs*) printf '%s' "$EXISTING" ;;
  *"/git/commits/"*) echo base-tree ;;
  *"/git/trees"*) cat > "$CALLS.tree"; echo new-tree ;;
  *"/git/commits"*) echo new-commit ;;
  *"/pulls"*) if [ -n "$REFUSED" ]; then echo "gh: GitHub Actions is not permitted to create or approve pull requests. (HTTP 403)" >&2; exit 1; fi
    echo https://github.com/example/widgets/pull/8 ;;
esac
`

// TestTheMonthsFileOpensOnePullRequest runs the step that opens the pull
// request against a gh that answers as GitHub does: the commit holds the file
// and stands on the commit the plan read, a branch that is there is left as it
// is, and a repository that lets no workflow open one gets the page to open it
// by hand.
func TestTheMonthsFileOpensOnePullRequest(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not on PATH")
	}
	script := usageStep(t, "propose", "Open the pull request")
	run := func(t *testing.T, env ...string) (calls []string, tree, output string, err error) {
		t.Helper()
		dir, bin := t.TempDir(), t.TempDir()
		for path, text := range map[string]string{filepath.Join(bin, "gh"): answeringGH, filepath.Join(dir, "costroid-usage.yaml"): "version: 2\n# \"quoted\"\n"} {
			if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		record := filepath.Join(bin, "calls")
		output, err = inDirectory(t, dir, script, append([]string{"PATH=" + bin + ":" + os.Getenv("PATH"), "CALLS=" + record, "EXISTING=", "REFUSED=",
			"MONTH=2026-11", "GITHUB_REPOSITORY=example/widgets", "GITHUB_SERVER_URL=https://github.com", "GITHUB_SHA=head", "GITHUB_REF_NAME=main"}, env...)...)
		if data, readErr := os.ReadFile(record); readErr == nil {
			calls = strings.Split(string(data), "\napi ")
		}
		if data, readErr := os.ReadFile(record + ".tree"); readErr == nil {
			tree = string(data)
		}
		return calls, tree, output, err
	}

	calls, tree, output, err := run(t)
	if err != nil || len(calls) != 6 || !strings.Contains(output, "https://github.com/example/widgets/pull/8") {
		t.Fatalf("%v: %d calls, %s", err, len(calls), output)
	}
	var written struct {
		Base string `yaml:"base_tree"`
		Tree []struct{ Path, Mode, Type, Content string }
	}
	if err := yaml.Unmarshal([]byte(tree), &written); err != nil || written.Base != "base-tree" || len(written.Tree) != 1 ||
		written.Tree[0].Path != "costroid-usage.yaml" || written.Tree[0].Mode != "100644" || written.Tree[0].Content != "version: 2\n# \"quoted\"\n" {
		t.Errorf("the tree: %v, %s", err, tree)
	}
	for n, want := range []string{"heads/costroid/usage-2026-11", "/git/commits/head", "/git/trees", "tree=new-tree -f parents[]=head", "ref=refs/heads/costroid/usage-2026-11 -f sha=new-commit", "head=costroid/usage-2026-11 -f base=main"} {
		if !strings.Contains(calls[n], want) {
			t.Errorf("call %d is %q, and holds no %q", n+1, calls[n], want)
		}
	}

	calls, _, output, err = run(t, "EXISTING=refs/heads/costroid/usage-2026-11")
	if err != nil || len(calls) != 1 || !strings.Contains(output, "is there already") {
		t.Errorf("a branch that is there: %v, %d calls, %s", err, len(calls), output)
	}
	_, _, output, err = run(t, "REFUSED=1")
	if err == nil || !strings.Contains(output, "::error::") || !strings.Contains(output, "https://github.com/example/widgets/compare/costroid/usage-2026-11?expand=1") {
		t.Errorf("a repository that refuses: %v, %s", err, output)
	}
}
