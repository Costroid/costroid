package recipelint

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const exportJob = "costroid:export"

// The export follows the agent's jobs and the plan's as ingest does, runs
// nothing for a fork, holds no code, and can fail without failing the
// pipeline.
func TestGitLabExportRunsWhenIngestRuns(t *testing.T) {
	ingest, export := gitLabJob(t, "costroid:ingest"), gitLabJob(t, exportJob)
	rules := sequence(field(export, "rules"))
	if len(rules) != 4 {
		t.Fatalf("%d rules", len(rules))
	}
	for n, first := range sequence(field(ingest, "rules"))[:2] {
		if text(rules[n]) != text(first) {
			t.Errorf("rule %d reads %q, and ingest's %q", n+1, text(rules[n]), text(first))
		}
	}
	if !strings.Contains(scalarField(rules[2], "if"), gitLabForkGuard) || scalarField(rules[2], "when") != "never" {
		t.Errorf("the fork rule reads %q", text(rules[2]))
	}
	if scalarField(rules[3], "if") != "$COSTROID_PLATFORM_URL" || scalarField(rules[3], "when") != "always" {
		t.Errorf("the last rule reads %q", text(rules[3]))
	}
	if text(field(export, "needs")) != text(field(ingest, "needs")) {
		t.Error("the export does not follow the jobs ingest follows")
	}
	if scalarField(export, "allow_failure") != "true" {
		t.Error("a failed export fails the pipeline")
	}
	if strategy := scalarField(field(export, "variables"), gitStrategy); !gitLabCodeFree[strategy] {
		t.Errorf("the export checks the code out, with the strategy %q", strategy)
	}
}

// One integration token serves the job that binds the namespace and the job
// that sends the rows, through the environment they share, and no job that
// runs the merge request's code is in it.
func TestGitLabExportSharesTheConnectJobsTokenWithNoAgent(t *testing.T) {
	_, root := gitLabTemplate(t)
	environment := func(job string) string {
		return scalarField(firstField(chain(root, field(root, job)), "environment"), "name")
	}
	shared := environment(exportJob)
	if shared == "" || shared != environment("costroid:connect") {
		t.Errorf("the export runs in the environment %q and the connect job in %q", shared, environment("costroid:connect"))
	}
	for _, job := range append([]string{"costroid:claude", "costroid:codex"}, planJobs...) {
		if environment(job) == "" || environment(job) == shared {
			t.Errorf("%s runs in the environment %q", job, environment(job))
		}
	}
}

// exportShell is a shell with the job's rows and a costroid that keeps its
// arguments, and the variables GitLab and the project give the job.
func exportShell(t *testing.T, rows string) (*shell, []string) {
	t.Helper()
	s := newShell(t)
	s.stub("costroid", `printf '%s\n' "$@" > "`+s.root+`/export"
[ "$COSTROID_PLATFORM_TOKEN" = "`+testPlatformToken+`" ] || exit 9
exit ${STUB_EXPORT_EXIT:-0}`)
	if err := os.WriteFile(filepath.Join(s.root, "costroid-rows.jsonl"), []byte(rows), 0o644); err != nil {
		t.Fatal(err)
	}
	return s, []string{
		"CI_SERVER_HOST=gitlab.com", "CI_PROJECT_ID=5512", "CI_PIPELINE_ID=2210034", "CI_PROJECT_NAMESPACE_ID=4410287",
		"COSTROID_PLATFORM_URL=https://app.costroid.example", platformTokenVariable + "=" + testPlatformToken,
	}
}

// exportJobRun runs the job's script as a runner does, after the install, whose
// fail the script calls. It returns the arguments costroid ran with.
func (s *shell) exportJobRun(env ...string) (int, string, []string) {
	s.t.Helper()
	install := sequence(field(gitLabJob(s.t, ".costroid-install"), "before_script"))
	line, _, _ := strings.Cut(install[0].Value, "\n")
	if !strings.HasPrefix(line, "fail() {") {
		s.t.Fatalf("the install does not start with fail: %s", line)
	}
	lines := []string{line}
	for _, script := range sequence(field(gitLabJob(s.t, exportJob), "script")) {
		lines = append(lines, script.Value)
	}
	code, output := s.runLines(s.root, lines, append([]string{"PATH=" + s.bin + ":" + os.Getenv("PATH")}, env...)...)
	argv, err := os.ReadFile(filepath.Join(s.root, "export"))
	if err != nil {
		return code, output, nil
	}
	return code, output, strings.Fields(string(argv))
}

// The batch id is the same for the same rows and another for other rows, in
// the form the contract takes.
func TestGitLabExportNamesTheBatchForItsRows(t *testing.T) {
	batch := func(rows string) string {
		s, env := exportShell(t, rows)
		code, output, argv := s.exportJobRun(env...)
		if code != 0 || strings.Contains(output, testPlatformToken) {
			t.Fatalf("exit %d: %s", code, output)
		}
		want := []string{"export", "--rows", "costroid-rows.jsonl", "--platform-url", "https://app.costroid.example", "--installation-id", "gitlab-namespace:4410287", "--batch-id"}
		if len(argv) != len(want)+1 || !slices.Equal(argv[:len(want)], want) {
			t.Fatalf("costroid ran with %q", argv)
		}
		return argv[len(want)]
	}
	first := batch("{\"a\":1}\n")
	if !regexp.MustCompile(`^5512-2210034-[0-9a-f]{16}$`).MatchString(first) {
		t.Errorf("the batch is %q", first)
	}
	if again := batch("{\"a\":1}\n"); again != first {
		t.Errorf("the same rows go as %q, then as %q", first, again)
	}
	if other := batch("{\"a\":2}\n"); other == first {
		t.Errorf("other rows go as the same batch %q", other)
	}
}

// On a GitLab a team runs, the rows go under the server and not the namespace,
// whose number another server has too.
func TestGitLabExportNamesAServerOfTheTeamsOwn(t *testing.T) {
	s, env := exportShell(t, "{}\n")
	code, output, argv := s.exportJobRun(append(env, "CI_SERVER_HOST=gitlab.example.com")...)
	if want := []string{"--installation-id", "gitlab-instance:gitlab.example.com", "--batch-id"}; code != 0 || len(argv) != 9 || !slices.Equal(argv[5:8], want) {
		t.Errorf("exit %d, costroid ran with %q: %s", code, argv, output)
	}
}

// A job that sends nothing says why. One that needs a change of its settings
// exits 1, which allow_failure shows as a warning, and one with no rows passes.
func TestGitLabExportSaysWhyItSentNothing(t *testing.T) {
	for name, test := range map[string]struct {
		rows, env, line string
		code            int
	}{
		"no token": {"{}\n", platformTokenVariable + "=", "costroid: " + platformTokenVariable + " does not reach this job, so no rows were sent to Costroid Platform: set it with the environment scope costroid-connect, and not protected", 1},
		"no rows":  {"", "", "costroid: this pipeline left no rows to send to Costroid Platform", 0},
	} {
		t.Run(name, func(t *testing.T) {
			s, env := exportShell(t, test.rows)
			code, output, argv := s.exportJobRun(append(env, test.env)...)
			if code != test.code || strings.TrimSpace(output) != test.line {
				t.Errorf("exit %d, want %d: %s", code, test.code, output)
			}
			if argv != nil {
				t.Errorf("costroid ran with %q", argv)
			}
		})
	}
	s, env := exportShell(t, "{}\n")
	if code, _, argv := s.exportJobRun(append(env, "STUB_EXPORT_EXIT=125")...); code != 125 || argv == nil {
		t.Errorf("exit %d after an export that exits 125, which ran with %q", code, argv)
	}
}

// An estimate that priced nothing can leave its note and no rows file. The job
// then runs export on an empty file, which tells the platform so.
func TestGitLabExportSendsAnEstimateWithNoRows(t *testing.T) {
	s, env := exportShell(t, "")
	if err := os.Remove(filepath.Join(s.root, "costroid-rows.jsonl")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.root, "costroid-rows.infrastructure.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, output, argv := s.exportJobRun(env...)
	if code != 0 || len(argv) != 9 || !slices.Equal(argv[:3], []string{"export", "--rows", "costroid-rows.jsonl"}) || read(t, filepath.Join(s.root, "costroid-rows.jsonl")) != "" {
		t.Errorf("exit %d, costroid ran with %q: %s", code, argv, output)
	}
}

// Several plans leave a directory of rows and notes. Export reads all of it, and
// the batch is named for the rows alone: a job run again keeps the same rows
// beside notes of another moment.
func TestGitLabExportSendsEveryPlanOfADirectory(t *testing.T) {
	run := func(files map[string]string) (string, []string) {
		s, env := exportShell(t, "")
		dir := filepath.Join(s.root, "costroid-rows")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, held := range files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(held), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		code, output, argv := s.exportJobRun(env...)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, output)
		}
		return output, argv
	}
	batches := map[string]bool{}
	for _, note := range []string{"{\"at\":1}", "{\"at\":2}"} {
		output, argv := run(map[string]string{"1.jsonl": "{\"a\":1}\n", "1.total": "2", "2.total": "2", "2.infrastructure.json": note})
		if len(argv) != 9 || argv[2] != "costroid-rows" {
			t.Fatalf("costroid ran with %q: %s", argv, output)
		}
		batches[argv[8]] = true
	}
	if len(batches) != 1 {
		t.Errorf("the same rows go as the batches %v", batches)
	}
	if output, argv := run(map[string]string{"1.total": "1", "1.infrastructure.json": "{}"}); len(argv) != 9 || argv[2] != "costroid-rows" {
		t.Errorf("one note and no rows: costroid ran with %q: %s", argv, output)
	}
	if output, argv := run(map[string]string{"1.total": "1"}); argv != nil || !strings.Contains(output, "left no rows") {
		t.Errorf("no rows and no note: costroid ran with %q: %s", argv, output)
	}
}

// The job that states a merge runs where the job that binds the namespace runs
// on a push, and there on a schedule and a start by hand too, with the same
// token and no code, waits for no other job, can fail without failing the
// pipeline, and starts a pipeline by itself.
func TestGitLabMergedRunsOnTheDefaultBranch(t *testing.T) {
	_, root := gitLabTemplate(t)
	connect, merged := gitLabJob(t, "costroid:connect"), gitLabJob(t, "costroid:merged")
	bind, rules := sequence(field(connect, "rules")), sequence(field(merged, "rules"))
	const push, any = `$CI_PIPELINE_SOURCE == "push"`, `$CI_PIPELINE_SOURCE =~ /^(push|schedule|web)$/`
	if len(rules) != 1 || len(bind) != 2 || scalarField(rules[0], "if") != strings.Replace(scalarField(bind[1], "if"), push, any, 1) {
		t.Errorf("the rules read %q", text(field(merged, "rules")))
	}
	if text(field(merged, "environment")) != text(field(connect, "environment")) {
		t.Errorf("the job runs in %q", text(field(merged, "environment")))
	}
	if needs := field(merged, "needs"); needs == nil || len(sequence(needs)) != 0 {
		t.Error("the job waits for others, so a pipeline that fails states no merge")
	}
	if scalarField(merged, "allow_failure") != "true" {
		t.Error("a fact that is not sent fails the pipeline")
	}
	// GitLab starts no pipeline whose jobs all run in .post, so in a project
	// with no job of its own this one has to run elsewhere. A !reference reads
	// what the project sets on .costroid-agent, for a stages list without test.
	stage := field(merged, "stage")
	if stage.Tag != "!reference" || text(stage) != ".costroid-agent\nstage" {
		t.Errorf("the job runs in the stage %q, so a push that starts no other job may state no merge", text(stage))
	}
	// A job in an earlier stage than another holds it back when it fails.
	if needs := field(connect, "needs"); scalarField(connect, "stage") != ".post" || needs == nil || len(sequence(needs)) != 0 {
		t.Error("the job that binds waits for others, or holds others back")
	}
	if strategy := mergeVariables(variableLayers(root, chain(root, merged))...)[gitStrategy]; !gitLabCodeFree[strategy] {
		t.Errorf("the job checks the code out, with the strategy %q", strategy)
	}
}
