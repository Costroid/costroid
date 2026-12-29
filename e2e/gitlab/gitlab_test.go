//go:build gitlab

// Package gitlab runs the GitLab recipe on a self-managed GitLab CE and a
// GitLab Runner, both in Docker, on recorded rows and on a recorded plan, with
// no agent and no key. One run has loopback only and a shell runner, with the
// binary built from this checkout, and holds two projects: one whose agent's
// job copies the rows, and one that prices the plan. The other has a Docker runner on a network that reaches
// GitLab and a mirror alone, and installs the release the recipe pins from
// the mirror, which it fills first from github.com on this machine, as
// docs/mirror.md does.
//
// Run it with go test -tags gitlab ./e2e/gitlab. It needs Docker, the images
// it names and about 4 GB of memory.
package gitlab

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	marker = "<!-- costroid:comment -->"
	// recordedCost is the list cost of cmd/costroid/demo/rows.jsonl, which
	// its README derives from the recorded run.
	recordedCost = "0.0391529"
	agentLabel   = "costroid-agent"
	sourceBranch = "change"
	agentJob     = "costroid:claude"
	reportJob    = "costroid:report"
)

// gate is what one pipeline must show.
type gate struct {
	pipeline string
	verdict  string
	exit     int
}

var (
	// overBudget is the recorded USD 0.0391529 against a base budget of USD
	// 0.01 with the warn-only period ended: exit 1, and the pipeline fails.
	overBudget = gate{pipeline: "failed", verdict: "failure", exit: 1}
	// withinBudget concludes neutral, because rows the agent's job wrote can
	// show a run over a limit and never one under it: exit 3, a warning, and
	// the pipeline passes.
	withinBudget = gate{pipeline: "success", verdict: "neutral", exit: 3}
)

func TestGitLabSelfManagedMergeRequest(t *testing.T) {
	gitlab := start(t, buildCostroid(t))
	user := maintainer(t, gitlab.rootToken())
	t.Run("a run of an agent", func(t *testing.T) { agentRunReported(t, gitlab, user) })
	t.Run("a plan with no agent", func(t *testing.T) { infrastructurePricedWithNoAgent(t, gitlab, user) })
	t.Run("a plan of the team's own job", func(t *testing.T) { planOfTheTeamsJobPriced(t, gitlab, user) })
	t.Run("the plans of a list", func(t *testing.T) { plansOfAListReported(t, gitlab, user) })
	t.Run("runs before this one", func(t *testing.T) { earlierRunsCounted(t, gitlab, user) })
	t.Run("reports at one moment", func(t *testing.T) { crossingReportsStayListed(t, gitlab, user) })
	t.Run("a merge", func(t *testing.T) { mergeStated(t, gitlab, user) })
}

// agentRunReported runs the template on a labelled merge request, whose
// agent's job copies recorded rows, across three pushes: two over the budget,
// and one within it once the base raises it.
func agentRunReported(t *testing.T, gitlab *instance, user *client) {
	project := newProject(t, gitlab, user, "widgets")

	project.commit("main", "", "Add the pipeline and the base budget",
		create(".gitlab-ci.yml", read(t, "testdata/gitlab-ci.yml")),
		create("costroid-gitlab-ci.yml", read(t, "../../recipes/gitlab-ci.yml")),
		create("costroid.yml", budget("0.01")),
		create("recorded-rows.jsonl", read(t, "../../cmd/costroid/demo/rows.jsonl")))
	head := project.commit(sourceBranch, "main", "Start the change", create("change.txt", "one\n"))
	request := project.openMergeRequest(agentLabel)

	project.expectGate(project.awaitPipeline(request, head), overBudget)
	first := project.stickyNote(request, head, overBudget)
	project.expectMergeRefused(request)

	head = project.commit(sourceBranch, "", "Change it again", update("change.txt", "two\n"))
	project.expectGate(project.awaitPipeline(request, head), overBudget)
	second := project.stickyNote(request, head, overBudget)
	if second.ID != first.ID || second.Body == first.Body {
		t.Fatalf("the second push did not edit note %d: it left note %d", first.ID, second.ID)
	}

	project.commit("main", "", "Raise the base budget", update("costroid.yml", budget("1")))
	head = project.commit(sourceBranch, "", "Change it a third time", update("change.txt", "three\n"))
	project.expectGate(project.awaitPipeline(request, head), withinBudget)
	if third := project.stickyNote(request, head, withinBudget); third.ID != first.ID {
		t.Fatalf("the third push left note %d beside note %d", third.ID, first.ID)
	}
	project.expectMerged(request)
}

// buildCostroid builds the binary the runner's jobs run.
func buildCostroid(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "costroid")
	build := exec.Command("go", "build", "-o", binary, "../../cmd/costroid")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return binary
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func budget(usd string) string {
	return fmt.Sprintf("policy:\n  run_budget_usd: %q\n  enforce: true\n", usd)
}

func secret(t *testing.T) string {
	t.Helper()
	value := make([]byte, 24)
	if _, err := rand.Read(value); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(value)
}

func expiry() string {
	return time.Now().UTC().AddDate(0, 0, 2).Format(time.DateOnly)
}

// maintainer creates a user through the API and returns a client with a token
// for that user.
func maintainer(t *testing.T, root *client) *client {
	t.Helper()
	var user struct {
		ID int64 `json:"id"`
	}
	root.must(http.MethodPost, "/users", map[string]any{
		"username": "maintainer", "name": "Maintainer", "email": "maintainer@example.com",
		"password": secret(t), "skip_confirmation": true,
	}, &user)
	var token struct {
		Token string `json:"token"`
	}
	root.must(http.MethodPost, fmt.Sprintf("/users/%d/impersonation_tokens", user.ID), map[string]any{
		"name": "costroid-e2e", "scopes": []string{"api"}, "expires_at": expiry(),
	}, &token)
	return &client{t: t, http: root.http, root: root.root, token: token.Token}
}

// in is the client for one test, which every failure it meets then fails.
func (c *client) in(t *testing.T) *client {
	return &client{t: t, http: c.http, root: c.root, token: c.token}
}

// project is one GitLab project with the recipe's settings and a runner.
type project struct {
	*client
	t     *testing.T
	path  string
	until time.Time
	// failed is the line, with the exit code as a verb, that the runner's
	// executor ends a failed job's log on.
	failed string
	// bot is the user of the report's project access token.
	bot int64
}

// newProject creates the project, gives the report its token as docs/recipes.md
// says, turns the gate on, makes the pipeline a merge check and registers the
// instance's runner for the project.
func newProject(t *testing.T, in *instance, user *client, name string) *project {
	t.Helper()
	user = user.in(t)
	var created struct {
		ID int64 `json:"id"`
	}
	user.must(http.MethodPost, "/projects", map[string]any{
		"name": name, "visibility": "private", "initialize_with_readme": true,
		"only_allow_merge_if_pipeline_succeeds": true,
	}, &created)
	p := &project{client: user, t: t, path: fmt.Sprintf("/projects/%d", created.ID), until: in.until, failed: in.failed}
	var token struct {
		Token  string `json:"token"`
		UserID int64  `json:"user_id"`
	}
	user.must(http.MethodPost, p.path+"/access_tokens", map[string]any{
		"name": "costroid-report", "scopes": []string{"api"}, "access_level": 20, "expires_at": expiry(),
	}, &token)
	p.bot = token.UserID
	user.must(http.MethodPost, p.path+"/variables", map[string]any{
		"key": "COSTROID_GITLAB_TOKEN", "value": token.Token, "masked": true, "protected": false,
		"environment_scope": "costroid-report",
	}, nil)
	user.must(http.MethodPost, p.path+"/variables", map[string]any{"key": "COSTROID_GATE", "value": "true"}, nil)
	p.registerRunner(in, created.ID)
	return p
}

// registerRunner creates a project runner through the API and registers the
// runner container with its token, passed in the environment, with the
// executor the instance names.
func (p *project) registerRunner(in *instance, id int64) {
	p.t.Helper()
	var runner struct {
		Token string `json:"token"`
	}
	p.must(http.MethodPost, "/user/runners", map[string]any{
		"runner_type": "project_type", "project_id": id, "description": "costroid-e2e",
	}, &runner)
	register := append([]string{"gitlab-runner", "register", "--non-interactive", "--url", in.url, "--name", "costroid-e2e"}, in.executor...)
	if _, err := in.exec(in.runner, []string{"CI_SERVER_TOKEN=" + runner.Token}, register...); err != nil {
		p.t.Fatalf("register the runner: %v", err)
	}
}

type action struct {
	Action   string `json:"action"`
	FilePath string `json:"file_path"`
	Content  string `json:"content"`
	// Encoding is base64 for a file that is no text, and empty for text.
	Encoding string `json:"encoding,omitempty"`
}

func create(path, content string) action { return action{"create", path, content, ""} }
func update(path, content string) action { return action{"update", path, content, ""} }

// commit pushes one commit to branch through the API, creating the branch
// from from when from is not empty, and returns the commit's id.
func (p *project) commit(branch, from, message string, actions ...action) string {
	p.t.Helper()
	body := map[string]any{"branch": branch, "commit_message": message, "actions": actions}
	if from != "" {
		body["start_branch"] = from
	}
	var commit struct {
		ID string `json:"id"`
	}
	p.must(http.MethodPost, p.path+"/repository/commits", body, &commit)
	return commit.ID
}

func (p *project) openMergeRequest(labels string) int {
	p.t.Helper()
	var request struct {
		IID int `json:"iid"`
	}
	p.must(http.MethodPost, p.path+"/merge_requests", map[string]any{
		"source_branch": sourceBranch, "target_branch": "main", "title": "Change", "labels": labels,
	}, &request)
	return request.IID
}

type pipeline struct {
	ID     int64  `json:"id"`
	SHA    string `json:"sha"`
	Status string `json:"status"`
	Source string `json:"source"`
}

// awaitPipeline waits for the merge request's pipeline at head to finish.
func (p *project) awaitPipeline(request int, head string) pipeline {
	p.t.Helper()
	var found pipeline
	await(p.t, fmt.Sprintf("the pipeline at %s", head), p.until, func() (bool, string) {
		var pipelines []pipeline
		p.must(http.MethodGet, fmt.Sprintf("%s/merge_requests/%d/pipelines", p.path, request), nil, &pipelines)
		for _, candidate := range pipelines {
			if candidate.SHA == head {
				found = candidate
				return slices.Contains([]string{"success", "failed", "canceled", "skipped"}, candidate.Status), "status " + candidate.Status
			}
		}
		return false, "no pipeline yet"
	})
	if found.Source != "merge_request_event" {
		p.t.Fatalf("pipeline %d ran for %s, not a merge request", found.ID, found.Source)
	}
	return found
}

type job struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Stage        string `json:"stage"`
	Status       string `json:"status"`
	AllowFailure bool   `json:"allow_failure"`
}

// expectGate checks that the agent's job passed, and the report's as
// expectReport does.
func (p *project) expectGate(run pipeline, want gate) {
	p.t.Helper()
	jobs := p.jobs(run)
	if len(jobs) != 2 || jobs[agentJob].Status != "success" {
		p.t.Fatalf("pipeline %d ran %+v, want %s to pass and %s", run.ID, jobs, agentJob, reportJob)
	}
	p.expectReport(run, jobs[reportJob], want)
}

// jobs are the pipeline's jobs by name.
func (p *project) jobs(run pipeline) map[string]job {
	p.t.Helper()
	var jobs []job
	p.must(http.MethodGet, fmt.Sprintf("%s/pipelines/%d/jobs", p.path, run.ID), nil, &jobs)
	byName := map[string]job{}
	for _, j := range jobs {
		byName[j.Name] = j
	}
	return byName
}

// trace is a job's log.
func (p *project) trace(ran job) string {
	p.t.Helper()
	var trace string
	p.must(http.MethodGet, fmt.Sprintf("%s/jobs/%d/trace", p.path, ran.ID), nil, &trace)
	return trace
}

// expectReport checks that the report's .post job exited as the gate says and
// that the pipeline shows it.
func (p *project) expectReport(run pipeline, report job, want gate) {
	p.t.Helper()
	status, said, ended := "failed", fmt.Sprintf("costroid: the verdict is %s, so the report exits %d", want.verdict, want.exit), fmt.Sprintf(p.failed, want.exit)
	if want.exit == 0 {
		// A job that ends well is one GitLab shows no warning for.
		status, said, ended = "success", "costroid: the whole plan is within its limit by the job's own figures, so the verdict is neutral and the report exits 0", "Job succeeded"
	}
	if report.Stage != ".post" || report.Status != status || want.exit != 0 && report.AllowFailure != (want.exit == 3) {
		p.t.Fatalf("pipeline %d: the report's job is %+v", run.ID, report)
	}
	trace := p.trace(report)
	for _, line := range []string{said, ended} {
		if !strings.Contains(trace, line) {
			p.t.Fatalf("pipeline %d: no %q in the report's log:\n%s", run.ID, line, trace)
		}
	}
	if run.Status != want.pipeline {
		p.t.Fatalf("pipeline %d is %s, want %s", run.ID, run.Status, want.pipeline)
	}
}

type note struct {
	ID     int64  `json:"id"`
	Body   string `json:"body"`
	System bool   `json:"system"`
	Author struct {
		ID int64 `json:"id"`
	} `json:"author"`
}

// stickyNote is oneNote where the note must state the recorded run's cost.
func (p *project) stickyNote(request int, head string, want gate) note {
	p.t.Helper()
	sticky := p.oneNote(request, head, want)
	if !strings.Contains(sticky.Body, "USD "+recordedCost) {
		p.t.Fatalf("no USD %s in note %d:\n%s", recordedCost, sticky.ID, sticky.Body)
	}
	return sticky
}

// oneNote is the merge request's one note that is not GitLab's own, by the
// report's token, about head and with the gate's verdict.
func (p *project) oneNote(request int, head string, want gate) note {
	p.t.Helper()
	var all, written []note
	p.must(http.MethodGet, fmt.Sprintf("%s/merge_requests/%d/notes?sort=asc&per_page=100", p.path, request), nil, &all)
	for _, n := range all {
		if !n.System {
			written = append(written, n)
		}
	}
	if len(written) != 1 {
		p.t.Fatalf("the merge request holds %d notes, want one", len(written))
	}
	sticky := written[0]
	if sticky.Author.ID != p.bot || !strings.HasPrefix(sticky.Body, marker) {
		p.t.Fatalf("note %d is by user %d, not the report's user %d, or lacks the marker", sticky.ID, sticky.Author.ID, p.bot)
	}
	for _, want := range []string{`"head_sha": "` + head + `"`, `"conclusion": "` + want.verdict + `"`} {
		if !strings.Contains(sticky.Body, want) {
			p.t.Fatalf("no %s in note %d:\n%s", want, sticky.ID, sticky.Body)
		}
	}
	return sticky
}

// expectMergeRefused tries the merge: with Pipelines must succeed on, a failed
// pipeline must stop it.
func (p *project) expectMergeRefused(request int) {
	p.t.Helper()
	path := fmt.Sprintf("%s/merge_requests/%d", p.path, request)
	if status, _ := p.call(http.MethodPut, path+"/merge", map[string]any{}, nil); status/100 == 2 {
		p.t.Fatal("the merge request merged on a failed pipeline")
	}
	var state struct {
		State string `json:"state"`
	}
	p.must(http.MethodGet, path, nil, &state)
	if state.State != "opened" {
		p.t.Fatalf("the merge request is %s after a refused merge", state.State)
	}
}

// expectMerged merges: a pipeline whose report only warned does not stop it.
func (p *project) expectMerged(request int) {
	p.t.Helper()
	var state struct {
		State string `json:"state"`
	}
	p.must(http.MethodPut, fmt.Sprintf("%s/merge_requests/%d/merge", p.path, request), map[string]any{}, &state)
	if state.State != "merged" {
		p.t.Fatalf("the merge request is %s after the merge", state.State)
	}
}

// plain is a job's log without the colours and section marks the runner adds.
func plain(trace string) string {
	return regexp.MustCompile("(?m)^[0-9T:.-]+Z [0-9]{2}[OE][ +]|\\x1b\\[[0-9;]*[mK]|\r").ReplaceAllString(trace, "")
}
