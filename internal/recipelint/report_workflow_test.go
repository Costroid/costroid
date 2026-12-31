package recipelint

import (
	"bytes"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const (
	// reportWorkflowFile is the report workflow, from the repository's root.
	reportWorkflowFile = ".github/workflows/report.yml"
	// shortFormFile is a recipe whose report job calls it.
	shortFormFile = "testdata/short-form.yml"
	// workflowCommit is the expression for the commit GitHub runs a called
	// workflow at.
	workflowCommit = "${{ job.workflow_sha }}"
)

// reportWorkflowJob reads the report workflow, and its one job.
func reportWorkflowJob(t *testing.T) (*yaml.Node, *yaml.Node) {
	t.Helper()
	root := document(t, read(t, filepath.Join(repositoryRoot, reportWorkflowFile)))
	jobs := entries(field(root, "jobs"))
	if len(jobs) != 1 {
		t.Fatalf("%s holds %d jobs, want 1", reportWorkflowFile, len(jobs))
	}
	return root, jobs[0].value
}

// TestTheReportWorkflowInstallsTheReleaseAtItsOwnCommit reads the report
// workflow: a workflow_call alone, with the inputs and the permissions the lint
// holds a call to, that checks Costroid's repository out at the commit it runs
// at and runs the action from that checkout with that commit. Then it runs the
// action's install as that step runs it, and the install takes the release
// whose tag names the commit, checked against that tag and commit.
func TestTheReportWorkflowInstallsTheReleaseAtItsOwnCommit(t *testing.T) {
	root, job := reportWorkflowJob(t)
	if got := eventNames(field(root, "on")); !slices.Equal(got, []string{"workflow_call"}) {
		t.Errorf("the report workflow starts on %v, want workflow_call alone", got)
	}
	var inputs []string
	for _, input := range entries(field(field(field(root, "on"), "workflow_call"), "inputs")) {
		inputs = append(inputs, input.key.Value)
	}
	if !slices.Equal(inputs, reportWorkflowInputs) {
		t.Errorf("the report workflow takes %v, and the lint holds a call to %v", inputs, reportWorkflowInputs)
	}
	if workflow := field(root, "permissions"); workflow == nil || len(grants(workflow)) != 0 {
		t.Error("the report workflow grants something to every job")
	}
	if got := grants(field(job, "permissions")); !maps.Equal(got, reportWorkflowPermissions) {
		t.Errorf("the job asks for %v, and the lint holds a call to %v", got, reportWorkflowPermissions)
	}
	if scalarField(job, "timeout-minutes") == "" || scalarField(job, "runs-on") == "" {
		t.Error("the job names no runner or no timeout")
	}

	steps := sequence(field(job, "steps"))
	checkout := slices.IndexFunc(steps, func(step *yaml.Node) bool {
		return strings.HasPrefix(scalarField(step, "uses"), checkoutAction+"@")
	})
	action := slices.IndexFunc(steps, func(step *yaml.Node) bool {
		return strings.HasPrefix(scalarField(step, "uses"), "./")
	})
	if checkout < 0 || action < checkout {
		t.Fatalf("the job does not check out the action before it runs it: checkout at %d, the action at %d", checkout, action)
	}
	fetched := field(steps[checkout], "with")
	path := scalarField(fetched, "path")
	for key, want := range map[string]string{"repository": "Costroid/costroid", "ref": workflowCommit, "persist-credentials": "false"} {
		if got := scalarField(fetched, key); got != want || path == "" {
			t.Errorf("the checkout's %s is %q, want %q, into a path of its own", key, got, want)
		}
	}
	if got := scalarField(steps[action], "uses"); got != "./"+path+"/action" {
		t.Errorf("the job runs %s, not the action it checked out into %s", got, path)
	}
	with := field(steps[action], "with")
	passed := map[string]string{"stage": "report", "release-commit": workflowCommit}
	for _, input := range reportWorkflowInputs {
		passed[input] = "${{ inputs." + input + " }}"
	}
	if got := scalars(with); !maps.Equal(got, passed) {
		t.Errorf("the action's step is given %v, want %v", got, passed)
	}

	var install *yaml.Node
	for _, step := range sequence(field(field(document(t, read(t, filepath.Join(actionDir, "action.yml"))), "runs"), "steps")) {
		if scalarField(step, "id") == "install" {
			install = step
		}
	}
	if got := scalarField(field(install, "env"), "COSTROID_RELEASE_COMMIT"); got != "${{ inputs.release-commit }}" {
		t.Fatalf("the action's install step reads release-commit as %q", got)
	}
	r := newRelease(t)
	code, output := r.install("COSTROID_STAGE=report", "COSTROID_ACTION_REF=",
		"GITHUB_ACTION_PATH=/home/runner/work/app/app/"+path+"/action", "COSTROID_RELEASE_COMMIT="+releaseCommit)
	if code != 0 || !r.installed() {
		t.Fatalf("exit %d: %s", code, output)
	}
	argv := read(t, filepath.Join(r.root, "cosign-argv"))
	for _, want := range []string{"@refs/tags/v" + testVersion + "\n", "--certificate-github-workflow-sha\n" + releaseCommit + "\n"} {
		if !strings.Contains(argv, want) {
			t.Errorf("cosign argv lacks %q:\n%s", want, argv)
		}
	}
}

// TestTheReportWorkflowRunsOnlyAsCostroidsOwnFile runs the job's first step,
// which refuses a copy of the file in another repository before anything is
// checked out.
func TestTheReportWorkflowRunsOnlyAsCostroidsOwnFile(t *testing.T) {
	_, job := reportWorkflowJob(t)
	guard := sequence(field(job, "steps"))[0]
	if got := scalarField(field(guard, "env"), "WORKFLOW_REF"); got != "${{ job.workflow_ref }}" {
		t.Fatalf("the first step reads WORKFLOW_REF as %q", got)
	}
	for ref, want := range map[string]int{
		reportWorkflow + "@" + releaseCommit:                     0,
		reportWorkflow + "@refs/heads/main":                      0,
		"octo/app/.github/workflows/report.yml@" + releaseCommit: 1,
		"Costroid/costroid/.github/workflows/other.yml@main":     1,
		"": 1,
	} {
		command := exec.Command("bash", "-e", "-c", scalarField(guard, "run"))
		command.Env = append(os.Environ(), "WORKFLOW_REF="+ref)
		var output bytes.Buffer
		command.Stdout, command.Stderr = &output, &output
		err := command.Run()
		if err != nil && command.ProcessState == nil {
			t.Fatal(err)
		}
		if code := command.ProcessState.ExitCode(); code != want {
			t.Errorf("%q: exit %d, want %d: %s", ref, code, want, output.String())
		}
		if want != 0 && !strings.Contains(output.String(), "costroid: this job runs "+ref+": call "+reportWorkflow+", pinned to the commit of a release") {
			t.Errorf("%q: %s", ref, output.String())
		}
	}
}

// localAction is the path the report workflow's action runs from: a checkout
// in the workspace, which names no commit.
const localAction = "GITHUB_ACTION_PATH=/home/runner/work/app/app/.costroid-report/action"

// TestTheCommitInputCannotNameAReleaseItsTagDoesNotName holds release-commit to
// what the action's own commit is held to: a full commit that a release tag
// names, whose SHA256SUMS cosign shows the release workflow signed at that tag
// and that commit. It comes before the action's path and its ref, so the
// report workflow's install does not rest on what either reads for an action
// run from a checkout, and one it refuses is never passed over for either.
func TestTheCommitInputCannotNameAReleaseItsTagDoesNotName(t *testing.T) {
	for name, commit := range map[string]string{
		"an untagged commit":          strings.Repeat("ab", 20),
		"the tag's own object":        "0be99bdf73564b9c305bfd027dbf2f2d824f5272",
		"a commit no release names":   "a3eafe5698de9b4803b468854d29fb8bd709f100",
		"a release's tag":             "v" + testVersion,
		"a shortened commit":          releaseCommit[:12],
		"an upper-case commit":        strings.ToUpper(releaseCommit),
		"a commit and something else": releaseCommit + " " + otherRelease,
	} {
		for where, at := range map[string][]string{
			"from a checkout":                      {"COSTROID_ACTION_REF=", localAction},
			"beside a path and a ref to a release": {"COSTROID_ACTION_REF=" + releaseCommit, actionPath("Costroid/costroid", releaseCommit)},
		} {
			t.Run(name+" "+where, func(t *testing.T) {
				r := newRelease(t)
				code, output := r.install(append(at, "COSTROID_RELEASE_COMMIT="+commit)...)
				if code == 0 || !strings.Contains(output, "pin Costroid/costroid/action to the full commit SHA of a release tag") {
					t.Fatalf("exit %d: %s", code, output)
				}
				if r.fetched() != "" || r.installed() {
					t.Fatalf("it fetched:\n%s", r.fetched())
				}
				if _, err := os.Stat(filepath.Join(r.root, "cosign-argv")); !os.IsNotExist(err) {
					t.Fatal("cosign ran")
				}
			})
		}
	}

	t.Run("a signature cosign refuses", func(t *testing.T) {
		r := newRelease(t)
		code, output := r.install("COSTROID_ACTION_REF=", localAction, "COSTROID_RELEASE_COMMIT="+releaseCommit, "STUB_COSIGN_EXIT=1")
		if code == 0 || r.installed() || strings.Contains(r.fetched(), releaseAsset) {
			t.Fatalf("exit %d: %s", code, output)
		}
	})

	for name, test := range map[string]struct {
		env     []string
		version string
		commit  string
	}{
		"the input alone":       {[]string{"COSTROID_ACTION_REF=", localAction, "COSTROID_RELEASE_COMMIT=" + otherRelease}, "1.2.2", otherRelease},
		"it over the path":      {[]string{"COSTROID_ACTION_REF=", actionPath("Costroid/costroid", releaseCommit), "COSTROID_RELEASE_COMMIT=" + otherRelease}, "1.2.2", otherRelease},
		"it over the ref":       {[]string{"COSTROID_ACTION_REF=" + releaseCommit, localAction, "COSTROID_RELEASE_COMMIT=" + otherRelease}, "1.2.2", otherRelease},
		"the path without it":   {[]string{"COSTROID_ACTION_REF=", actionPath("Costroid/costroid", releaseCommit), "COSTROID_RELEASE_COMMIT="}, testVersion, releaseCommit},
		"the ref without it":    {[]string{"COSTROID_ACTION_REF=" + releaseCommit, localAction, "COSTROID_RELEASE_COMMIT="}, testVersion, releaseCommit},
		"neither, and no input": {[]string{"COSTROID_ACTION_REF=", localAction, "COSTROID_RELEASE_COMMIT="}, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRelease(t)
			code, output := r.install(test.env...)
			if test.version == "" {
				if code == 0 || !strings.Contains(output, "the action's ref '' is not a commit SHA") {
					t.Fatalf("exit %d: %s", code, output)
				}
				return
			}
			if code != 0 || !r.installed() {
				t.Fatalf("exit %d: %s", code, output)
			}
			argv := read(t, filepath.Join(r.root, "cosign-argv"))
			for _, want := range []string{"@refs/tags/v" + test.version + "\n", "--certificate-github-workflow-sha\n" + test.commit + "\n"} {
				if !strings.Contains(argv, want) {
					t.Errorf("cosign argv lacks %q:\n%s", want, argv)
				}
			}
			if !strings.Contains(r.fetched(), "/releases/download/v"+test.version+"/"+releaseAsset+"\n") {
				t.Errorf("it fetched:\n%s", r.fetched())
			}
		})
	}
}

// The two messages actionlint v1.7.12 prints for the two expressions, as it
// printed them on report.yml, cut after the type's opening brace.
const (
	workflowSHAMessage = `property "workflow_sha" is not defined in object type {check_run_id: number; `
	workflowRefMessage = `property "workflow_ref" is not defined in object type {check_run_id: number; `
)

// TestOnlyTheReportWorkflowMayUseTheJobsWorkflowCommit holds job.workflow_sha
// and job.workflow_ref to the report workflow, and the lint's leave to use
// them there to the narrowest form: one actionlint command for that file alone,
// whose two ignores match those two messages and no other. The recipe for a
// GitHub Enterprise Server has a command of its own too, whose one ignore
// matches what actionlint says of version 3 of the artifact actions, the last a
// server takes. No other command, file or setting ignores a finding.
func TestOnlyTheReportWorkflowMayUseTheJobsWorkflowCommit(t *testing.T) {
	expression := regexp.MustCompile(`\bjob\.workflow_(?:sha|ref)\b`)
	var users []string
	for _, pattern := range []string{".github/workflows/*", "recipes/*", "action/*", "marketplace/*"} {
		files, err := filepath.Glob(filepath.Join(repositoryRoot, pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if expression.MatchString(read(t, file)) {
				users = append(users, filepath.ToSlash(strings.TrimPrefix(file, repositoryRoot+"/")))
			}
		}
	}
	if !slices.Equal(users, []string{reportWorkflowFile}) {
		t.Errorf("job.workflow_sha or job.workflow_ref stands in %v, want %s alone", users, reportWorkflowFile)
	}
	for _, name := range []string{".github/actionlint.yaml", ".github/actionlint.yml"} {
		if _, err := os.Stat(filepath.Join(repositoryRoot, name)); !os.IsNotExist(err) {
			t.Errorf("%s exists, and its ignores would reach every file", name)
		}
	}
	if ci := read(t, filepath.Join(repositoryRoot, ".github/workflows/ci.yml")); strings.Contains(ci, "-ignore") || strings.Contains(ci, "actionlint") {
		t.Error("ci.yml runs actionlint or ignores a finding of its own, apart from make lint")
	}

	makefile := read(t, filepath.Join(repositoryRoot, "Makefile"))
	if !strings.Contains(makefile, "\nREPORT_WORKFLOW = "+reportWorkflowFile+"\n") {
		t.Fatalf("the Makefile does not name %s as REPORT_WORKFLOW", reportWorkflowFile)
	}
	var commands []string
	for line := range strings.SplitSeq(makefile, "\n") {
		if strings.HasPrefix(line, "\t$(ACTIONLINT) ") {
			commands = append(commands, line)
		}
	}
	if len(commands) != 3 {
		t.Fatalf("the Makefile runs actionlint %d times, want 3:\n%s", len(commands), strings.Join(commands, "\n"))
	}
	rest, alone, server := commands[0], commands[1], commands[2]
	if strings.Contains(rest, "-ignore") || !strings.Contains(rest, "$(filter-out $(REPORT_WORKFLOW),$(wildcard .github/workflows/*.yml))") {
		t.Errorf("the command for every other workflow ignores a finding, or lints the report workflow too:\n%s", rest)
	}
	if !strings.HasSuffix(alone, " $(REPORT_WORKFLOW)") {
		t.Errorf("the command that ignores lints more than the report workflow:\n%s", alone)
	}
	if !strings.Contains(makefile, "\nSERVER_RECIPE = recipes/"+serverRecipe+"\n") {
		t.Errorf("the Makefile does not name recipes/%s as SERVER_RECIPE", serverRecipe)
	}
	if !strings.HasSuffix(rest, " $(filter-out $(SERVER_RECIPE),$(wildcard recipes/github-*.yml))") {
		t.Errorf("the command for every other workflow leaves out more recipes than the server's:\n%s", rest)
	}
	if !strings.HasSuffix(server, " $(SERVER_RECIPE)") || strings.Count(server, "$(") != 3 {
		t.Errorf("the command that ignores version 3 of the artifact actions lints more than the server's recipe:\n%s", server)
	}
	if strings.Count(makefile, "-ignore ") != 3 {
		t.Errorf("the Makefile ignores %d actionlint findings, want 3", strings.Count(makefile, "-ignore "))
	}
	ignoresOnly(t, alone, []string{workflowSHAMessage, workflowRefMessage}, []string{
		`property "workflow_shas" is not defined in object type {check_run_id: number; `,
		`property "workflow_sha" is not defined in object type string`,
		`property "workflow_ref" is not defined`,
		`"job.workflow_sha" is not defined in object type {check_run_id: number; `,
		tooOld("actions/upload-artifact@v3"),
	}, 2)
	ignoresOnly(t, server, []string{tooOld("actions/upload-artifact@v3"), tooOld("actions/download-artifact@v3")}, []string{
		tooOld("actions/checkout@v3"),
		tooOld("actions/cache@v3"),
		tooOld("actions/upload-artifact@v2"),
		tooOld("actions/upload-artifact@v3.1"),
		tooOld("actions/upload-artifact/merge@v3"),
		tooOld("example/upload-artifact@v3"),
		`missing input "path" which is required by action "actions/upload-artifact@v3"`,
		workflowSHAMessage,
	}, 1)
}

// tooOld is what actionlint v1.7.12 prints for an action github.com refuses.
func tooOld(action string) string {
	return `the runner of "` + action + `" action is too old to run on GitHub Actions. update the action's version to fix this issue`
}

// ignoresOnly holds an actionlint command to a number of ignores, which match
// each message it may leave out and none of the others.
func ignoresOnly(t *testing.T, command string, messages, others []string, count int) {
	t.Helper()
	var ignores []*regexp.Regexp
	for _, match := range regexp.MustCompile(`-ignore '([^']*)'`).FindAllStringSubmatch(command, -1) {
		ignores = append(ignores, regexp.MustCompile(match[1]))
	}
	if len(ignores) != count {
		t.Fatalf("the command ignores %d findings, want %d:\n%s", len(ignores), count, command)
	}
	for _, message := range messages {
		if !slices.ContainsFunc(ignores, func(ignore *regexp.Regexp) bool { return ignore.MatchString(message) }) {
			t.Errorf("no ignore matches %q", message)
		}
	}
	for _, other := range append(others,
		`undefined variable "jobs"`,
		`shellcheck reported issue in this script: SC2086:info:1:6: Double quote to prevent globbing and word splitting`,
	) {
		for _, ignore := range ignores {
			if ignore.MatchString(other) {
				t.Errorf("the ignore %s also matches %q", ignore, other)
			}
		}
	}
}

// shortFormCalls reads a workflow whose report job is one call of the report
// workflow, and fails unless exactly one job calls it and no step reports.
func shortFormCalls(t *testing.T, path string) string {
	t.Helper()
	source := read(t, path)
	documents, err := parse([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	for _, job := range entries(field(documents[0], "jobs")) {
		if callsReportWorkflow(job.value) {
			calls++
		}
		for _, step := range sequence(field(job.value, "steps")) {
			if costroidStage(step) == "report" {
				t.Errorf("%s still reports in a step of job %s", path, job.key.Value)
			}
		}
	}
	if calls != 1 {
		t.Fatalf("%s calls the report workflow from %d jobs, want 1", path, calls)
	}
	return source
}

// shortFormSource is the test data recipe whose report job is one call.
func shortFormSource(t *testing.T) string {
	t.Helper()
	return shortFormCalls(t, shortFormFile)
}

// TestShortFormLintsClean lints the recipe whose report job is one call of the
// report workflow under both profiles: lint-recipes and costroid lint find
// nothing in it.
func TestShortFormLintsClean(t *testing.T) {
	recipe := shortFormSource(t)
	if report := LintBytes(shortFormFile, []byte(recipe)); len(report.Findings) != 0 {
		t.Errorf("lint-recipes on %s: %v", shortFormFile, report.Findings)
	}
	if report := LintCustomer(shortFormFile, []byte(recipe)); report.Agents != 1 || len(report.Findings) != 0 {
		t.Errorf("costroid lint on %s: %d agents, %v", shortFormFile, report.Agents, report.Findings)
	}
}

// shortFormExample is the page's two-block example with its report job in one
// call, as the page's second block shows it.
func shortFormExample(t *testing.T) string {
	t.Helper()
	blocks := regexp.MustCompile("(?s)```yaml\n(.*?)```").FindAllStringSubmatch(read(t, existingWorkflowMD), -1)
	if len(blocks) != 2 {
		t.Fatalf("the page holds %d YAML blocks, want 2", len(blocks))
	}
	long, call := blocks[0][1], blocks[1][1]
	at := strings.Index(long, "\n  report:\n")
	if at < 0 || !strings.HasPrefix(call, "  report:\n") {
		t.Fatal("the page's blocks hold no report job to swap")
	}
	return long[:at+1] + call
}

// TestTheShippedShortFormRecipeAndThePageLintClean holds the recipe that
// ships with its report job as one call, and the page's example of the same,
// under both profiles. The recipe is the test data recipe, its header and its
// pins apart, so every test of the test data holds it too.
func TestTheShippedShortFormRecipeAndThePageLintClean(t *testing.T) {
	const name = "github-claude-code-action-infrastructure.yml"
	recipe := shortFormCalls(t, filepath.Join(recipesDir, name))
	if report := LintBytes(name, []byte(recipe)); len(report.Findings) != 0 {
		t.Errorf("lint-recipes on %s: %v", name, report.Findings)
	}
	example := shortFormExample(t)
	for _, finding := range LintBytes("x.yml", []byte(example)).Findings {
		if finding.Rule == RuleReportJob || finding.Rule == RuleUnpinned || finding.Rule == RuleUnrecordedPin || finding.Rule == RulePermissions || finding.Rule == RuleTwoCaps {
			t.Errorf("lint-recipes on the page's example: %s", finding)
		}
	}
	for label, source := range map[string]string{name: recipe, "the page's example": example} {
		if report := LintCustomer("x.yml", []byte(source)); report.Agents != 1 || len(report.Findings) != 0 {
			t.Errorf("costroid lint on %s: %d agents, %v", label, report.Agents, report.Findings)
		}
	}
	pin := regexp.MustCompile(`@[0-9a-f]{40} # v\S+`)
	body := func(source string) string {
		_, rest := recipeBody(source)
		return pin.ReplaceAllString(rest, "@<pin>")
	}
	if body(recipe) != body(read(t, shortFormFile)) {
		t.Errorf("%s and %s differ beyond their header and their pins", name, shortFormFile)
	}
}

// recipeBody splits a recipe into the comment lines it opens with and the rest.
func recipeBody(source string) (string, string) {
	rest := source
	for strings.HasPrefix(rest, "#") {
		_, rest, _ = strings.Cut(rest, "\n")
	}
	return source[:len(source)-len(rest)], rest
}

// TestShortFormAgentJobStillHoldsNoWritePermission edits the agent's job of
// the recipe whose report job is one call: it still holds contents: read and
// nothing else, and no id token, under both profiles. The call itself holds no
// id token either.
func TestShortFormAgentJobStillHoldsNoWritePermission(t *testing.T) {
	source := shortFormSource(t)
	const agentGrant = "    timeout-minutes: 30\n    permissions:\n      contents: read\n"
	const callGrant = "      contents: read\n      pull-requests: write\n    uses: "
	for _, change := range []edit{
		{"pull-requests: write on the agent", agentGrant, agentGrant + "      pull-requests: write\n", RuleAgentPermissions},
		{"checks: write on the agent", agentGrant, agentGrant + "      checks: write\n", RuleAgentPermissions},
		{"contents: write on the agent", agentGrant, strings.Replace(agentGrant, "read", "write", 1), RuleAgentPermissions},
		{"id-token on the agent", agentGrant, agentGrant + "      id-token: write\n", RuleAgentIDToken},
		{"write-all on the agent", agentGrant, "    timeout-minutes: 30\n    permissions: write-all\n", RuleAgentIDToken},
		{"id-token on the call", callGrant, "      contents: read\n      pull-requests: write\n      id-token: write\n    uses: ", RuleIDTokenScope},
	} {
		t.Run(change.name, func(t *testing.T) {
			expectRule(t, source, change)
		})
	}
	edited := strings.Replace(source, agentGrant, agentGrant+"      id-token: write\n", 1)
	if !slices.ContainsFunc(LintCustomer("x.yml", []byte(edited)).Findings, func(f Finding) bool {
		return f.Rule == RuleAgentIDToken && f.Severity == High
	}) {
		t.Error("costroid lint passes an agent's job that holds id-token: write beside a report call")
	}
}

// TestShortFormIsHeldToTheReportJobsRules edits the call of the report
// workflow, one rule at a time.
func TestShortFormIsHeldToTheReportJobsRules(t *testing.T) {
	source := shortFormSource(t)
	pin := regexp.MustCompile(regexp.QuoteMeta(reportWorkflow) + `@([0-9a-f]{40}) # (\S+)`).FindStringSubmatch(source)
	if pin == nil {
		t.Fatal("the recipe does not pin the report workflow to a commit and a release")
	}
	const other = "17ec021200c2e0c5dc11ac28fceb7fc834819518"
	for _, change := range []edit{
		{"no needs", "  report:\n    needs: agent\n", "  report:\n", RuleReportJob},
		{"no always()", "    if: always() && (github.event.action", "    if: (github.event.action", RuleReportJob},
		{"fewer permissions", "      contents: read\n      pull-requests: write\n    uses: ", "      pull-requests: write\n    uses: ", RuleReportJob},
		{"another permission", "      pull-requests: write\n    uses: ", "      pull-requests: write\n      actions: write\n    uses: ", RuleReportJob},
		{"the secrets", "    with:\n      agent-result:", "    secrets: inherit\n    with:\n      agent-result:", RuleReportJob},
		{"an input it does not take", "      agent-result: ${{ needs.agent.result }}\n", "      agent-result: ${{ needs.agent.result }}\n      platform-url: https://app.costroid.com\n", RuleReportJob},
		{"another commit", pin[0], reportWorkflow + "@" + other + " " + "# " + pin[2], RuleReportJob},
		{"another release", pin[0], reportWorkflow + "@" + pin[1] + " # v1.0.0-alpha.1", RuleReportJob},
		{"a branch", pin[0], reportWorkflow + "@main # " + pin[2], RuleUnpinned},
		{"no release", pin[0], reportWorkflow + "@" + pin[1], RuleUnrecordedPin},
		{"another cap", "      agent-result: ${{ needs.agent.result }}\n", "      agent-result: ${{ needs.agent.result }}\n      budget-usd: \"7\"\n", RuleTwoCaps},
	} {
		t.Run(change.name, func(t *testing.T) {
			expectRule(t, source, change)
		})
	}
	edited := strings.Replace(source, "      agent-result: ${{ needs.agent.result }}\n", "      agent-result: ${{ needs.agent.result }}\n      budget-usd: \"5\"\n", 1)
	if found := LintBytes("x.yml", []byte(edited)).Findings; len(found) != 0 {
		t.Errorf("the call given the cap the workflow states: %v", found)
	}
}

// TestTheReportWorkflowPassesTheRecipeLinter holds the report workflow to the
// recipes' rules. Its action runs from a checkout of Costroid's repository at
// the commit the caller pinned, and counts as pinned only from such a
// checkout, earlier in the same job.
func TestTheReportWorkflowPassesTheRecipeLinter(t *testing.T) {
	source := read(t, filepath.Join(repositoryRoot, reportWorkflowFile))
	if report := LintBytes(reportWorkflowFile, []byte(source)); len(report.Findings) != 0 {
		t.Fatalf("findings: %v", report.Findings)
	}
	const run = "        uses: ./.costroid-report/action\n"
	for _, change := range []edit{
		{"another repository", "          repository: Costroid/costroid\n", "          repository: octo/costroid\n", RuleUnpinned},
		{"another commit", "          ref: ${{ job.workflow_sha }}\n", "          ref: ${{ github.workflow_sha }}\n", RuleUnpinned},
		{"a branch", "          ref: ${{ job.workflow_sha }}\n", "          ref: main\n", RuleUnpinned},
		{"another path", run, "        uses: ./elsewhere/action\n", RuleUnpinned},
		{"a path outside the workspace", "          path: .costroid-report\n", "          path: ../costroid-report\n", RuleUnpinned},
		{"before the checkout", "      - name: Check out the action", "      - uses: ./.costroid-report/action\n      - name: Check out the action", RuleUnpinned},
		{"a checkout by tag", "actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1", "actions/checkout@v7", RuleUnpinned},
	} {
		t.Run(change.name, func(t *testing.T) {
			expectRule(t, source, change)
		})
	}
	if !strings.Contains(source, run) {
		t.Fatal("the workflow runs no action from its checkout")
	}
	if edited := strings.Replace(source, "          path: .costroid-report\n", "          path: ../costroid-report\n", 1); edited == source {
		t.Fatal("the edit changed nothing")
	} else if found := LintBytes("x.yml", []byte(strings.Replace(edited, run, "        uses: ./../costroid-report/action\n", 1))).Findings; len(found) == 0 {
		t.Error("a checkout outside the workspace pins the action run from it")
	}
}
