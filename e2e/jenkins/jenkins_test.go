//go:build jenkins

// Package jenkins runs the recipe for Jenkins in Jenkinsfile Runner, the
// Jenkins project's own image, in Docker, on a recorded plan and with a
// recorded GitHub. It is the pipeline alone: no server, no Multibranch job and
// no webhook. The test states what such a job states, and puts the binary built
// from this checkout and a script that writes the recorded plan where the
// recipe would install Costroid and Terraform.
//
// Run it with go test -tags jenkins ./e2e/jenkins. It needs Linux, git, Docker
// and the two images its Dockerfile names.
package jenkins

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

const (
	image   = "costroid-e2e-jenkinsfile-runner"
	recipe  = "../../recipes/Jenkinsfile"
	plan    = "../../internal/infra/estimate/testdata/plans/update/plan.json"
	secret  = "a value of the plan"
	newer   = "00000000000000000000000000000000000000aa"
	noLimit = ""
)

// installing is the script of the recipe that installs the release, which no
// test replaces but here: the release that holds this command is not out yet.
var installing = regexp.MustCompile(`(?s)def installCostroid = '''.*?\n'''`)

// build is one build of the pull request.
type build struct {
	name                 string
	limit                string
	fork                 string
	fails, merged, stale bool
	// directories are what TF_DIRECTORY names, infra when it is empty.
	directories string
	passes      bool
	says        []string
	log         string
	comments    int
}

func TestTheRecipeInJenkinsfileRunner(t *testing.T) {
	run(t, "docker", "build", "-q", "-t", image, "testdata")
	tools := t.TempDir()
	command := exec.Command("go", "build", "-o", filepath.Join(tools, "costroid-built"), "../../cmd/costroid")
	command.Env = append(os.Environ(), "CGO_ENABLED=0")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	// Each plan is priced in December 2026, so no figure follows the calendar.
	write(t, filepath.Join(tools, "costroid"), `#!/bin/sh
[ "$1 $2 $3" != "infra estimate --plan" ] || set -- "$@" --at 2026-12-15T12:00:00Z
exec /tools/costroid-built "$@"
`)
	write(t, filepath.Join(tools, "plan.json"), read(t, plan))
	write(t, filepath.Join(tools, "terraform"), `#!/bin/sh
# A plan prints values that a log should not keep, and show prints the
# recorded one.
case $1 in
  init) [ -d "$TF_PLUGIN_CACHE_DIR" ] || { echo "Error: no copy of the providers to share" >&2; exit 1; } ;;
  plan) echo "`+secret+`"; [ -z "$PLAN_FAILS" ] || { echo "Error: no valid credential sources found" >&2; exit 1; } ;;
  show) cat /tools/plan.json; exit ;;
esac
`)
	const within, reads = "Within budget, by the job's own figures: the change takes USD 18.88 a month off, to an estimate of USD 91.68", "The comment on the pull request says why."
	for _, one := range []build{
		{name: "within the limit", limit: "200", passes: true, says: []string{within}, comments: 1},
		{name: "a merge with the target", limit: "200", merged: true, passes: true, says: []string{within}, comments: 1},
		{name: "over the limit", limit: "50", says: []string{"Over budget: the change takes USD 18.88 a month off, to an estimate of USD 91.68"}, log: "Costroid ended with exit code 1", comments: 1},
		{name: "no limit is set", limit: noLimit, passes: true, says: []string{"USD 91.68 for 2026-12"}, log: reads, comments: 1},
		{name: "the plan fails", limit: "200", fails: true, says: []string{"No infrastructure estimate: the plan ended in an error"}, log: reads, comments: 1},
		{name: "two directories", limit: "200", directories: "infra, live", passes: true, says: []string{"Within budget, by the job's own figures: the change takes USD 37.76 a month off, to an estimate of USD 183.36", "In `live`, "}, comments: 1},
		{name: "two directories and one plan", limit: "200", directories: "gone, infra", says: []string{"because another estimate is missing: the change takes USD 18.88 a month off, to an estimate of USD 91.68", "not available for `gone` (the plan ended in an error"}, log: "the plan of gone failed", comments: 1},
		{name: "a newer push", limit: "200", stale: true, log: "a newer push has a build of its own"},
		{name: "a fork", limit: "200", fork: "someone", passes: true, log: "This pull request comes from a fork"},
	} {
		t.Run(one.name, func(t *testing.T) { one.run(t, tools) })
	}
}

func (b build) run(t *testing.T, tools string) {
	repository, head := pullRequest(t, b.merged)
	host := scmtest.New(t)
	host.App, host.Person = "", "ci-comments"
	host.Head, host.HeadRepository, host.BaseBranch = head, scmtest.Repository, "main"
	host.Branches["main"] = newer
	if b.stale {
		host.Head = newer
	}
	if b.limit != noLimit {
		host.FilesAt[newer] = map[string]string{"costroid.yml": "policy:\n  infrastructure_budget:\n    amount: " + b.limit + "\n    currency: USD\n  enforce: true\n"}
	}
	configuration := t.TempDir()
	fails := ""
	if b.fails {
		fails = "yes"
	}
	write(t, filepath.Join(configuration, "jenkins.yaml"), strings.NewReplacer(
		"{page}", host.Server.URL+"/"+scmtest.Repository+"/pull/7", "{fork}", b.fork, "{fails}", fails, "{token}", host.Token,
	).Replace(read(t, "testdata/jenkins.yaml")))
	source := installing.ReplaceAllLiteralString(read(t, recipe), `def installCostroid = '''
  mkdir -p "$WORKSPACE_TMP/costroid-bin"
  cp /tools/costroid "$WORKSPACE_TMP/costroid-bin/costroid"
'''`)
	source = strings.Replace(source, "COSTROID_PRICES = ''", "COSTROID_PRICES = '/prices'", 1)
	if b.directories != "" {
		source = strings.Replace(source, "TF_DIRECTORY = 'infra'", "TF_DIRECTORY = '"+b.directories+"'", 1)
	}
	write(t, filepath.Join(configuration, "Jenkinsfile"), source)
	write(t, filepath.Join(configuration, "scm.yaml"), `scm:
  git:
    userRemoteConfigs:
      - url: /repository
        refspec: +refs/heads/main:refs/remotes/origin/main +refs/pull/7/head:refs/remotes/origin/PR-7
    branches:
      - name: `+strings.TrimSpace(run(t, "git", "-C", repository, "rev-parse", "built"))+"\n")
	output, err := exec.Command("docker", "run", "--rm", "--network", "host",
		"-v", repository+":/repository:ro", "-v", configuration+":/workspace:ro", "-v", tools+":/tools:ro",
		"-v", estimatetest.Bundle(t)+":/prices:ro", "-e", "CASC_JENKINS_CONFIG=/workspace/jenkins.yaml", "-e", "JAVA_TOOL_OPTIONS=-Dhudson.plugins.git.GitSCM.ALLOW_LOCAL_CHECKOUT=true",
		"-e", "PATH=/tools:/opt/java/openjdk/bin:/usr/local/bin:/usr/bin:/bin", "-e", "GIT_CONFIG_COUNT=1", "-e", "GIT_CONFIG_KEY_0=safe.directory", "-e", "GIT_CONFIG_VALUE_0=*",
		image, "--scm", "/workspace/scm.yaml").CombinedOutput()
	// What the server says of itself before the build is left out.
	_, log, _ := strings.Cut(string(output), "[Pipeline] Start of Pipeline")
	if log == "" {
		t.Fatalf("no build ran:\n%s", output)
	}
	if passed := err == nil; passed != b.passes || !strings.Contains(log, b.log) {
		t.Errorf("passed %v, %v:\n%s", passed, err, log)
	}
	if strings.Contains(log, secret) {
		t.Errorf("the log holds what the plan printed:\n%s", log)
	}
	if len(host.Comments) != b.comments {
		t.Fatalf("%d comments, want %d:\n%s", len(host.Comments), b.comments, log)
	}
	for _, says := range b.says {
		if !strings.Contains(host.Comments[0].Body, says) {
			t.Errorf("no %q in\n%s\n%s", says, host.Comments[0].Body, log)
		}
	}
}

// pullRequest makes the repository a pull request is in, with the commit the
// job builds under the tag built: the head, or its merge with the target.
func pullRequest(t *testing.T, merged bool) (directory, head string) {
	t.Helper()
	directory = t.TempDir()
	git := func(arguments ...string) string {
		return run(t, "git", append([]string{"-C", directory, "-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, arguments...)...)
	}
	git("init", "-q", "-b", "main")
	for _, name := range []string{"infra", "live"} {
		if err := os.Mkdir(filepath.Join(directory, name), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(directory, name, "main.tf"), "")
	}
	git("add", ".")
	git("commit", "-q", "-m", "Start")
	git("checkout", "-q", "-b", "change")
	write(t, filepath.Join(directory, "infra", "main.tf"), "# changed\n")
	git("commit", "-q", "-a", "-m", "Change")
	git("update-ref", "refs/pull/7/head", "change")
	head = strings.TrimSpace(git("rev-parse", "change"))
	if merged {
		git("checkout", "-q", "main")
		git("commit", "-q", "--allow-empty", "-m", "Move on")
		git("merge", "-q", "--no-ff", "-m", "Merge", "change")
	}
	git("tag", "built")
	return directory, head
}

func run(t *testing.T, name string, arguments ...string) string {
	t.Helper()
	output, err := exec.Command(name, arguments...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, arguments, err, output)
	}
	return string(output)
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}
