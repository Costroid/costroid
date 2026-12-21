//go:build e2e

package e2e

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/agenttest"
	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/gateway"
	"github.com/Costroid/costroid/internal/oidc"
	"github.com/Costroid/costroid/internal/oidc/oidctest"
	"github.com/Costroid/costroid/internal/server"
	"github.com/Costroid/costroid/internal/store"
	"github.com/Costroid/costroid/internal/store/storetest"
)

// TestMain runs Postgres for the ledger the gateway journey attests to, with a
// stub first on PATH for every agent, so no test can start the machine's own.
func TestMain(m *testing.M) {
	os.Exit(agenttest.Main(func() int { return storetest.Main(m) }))
}

const (
	gatewayBudget        = "0.01"
	gatewayRequestTokens = "20000"
	// mockUsage is what the mock upstream reports for each request: 10000 input
	// and 10000 output tokens, USD 0.006 at claude-haiku-5-5's list prices and
	// USD 0.0045 at gpt-5-nano's.
	mockUsage = `{"input_tokens":10000,"output_tokens":10000}`
	// gatewayBound is one request in flight and one not yet counted, each of
	// 20000 tokens at the sheet's highest claude-haiku-5-5 price, output at
	// USD 0.50 per million tokens.
	gatewayBound = "0.02"
	// codexBound is the same at gpt-5-nano's highest price, output at USD 0.40
	// per million tokens.
	codexBound  = "0.016"
	gatewayWait = 4 * time.Minute
	author      = "octocat"
	// repositoryCap is the repository's daily cap, carried as its team's budget.
	repositoryCap = "20"
	team          = "costroid:github.com/acme/widgets"
)

// mockUpstream answers the Messages API and the Responses API with fixed usage
// and counts the requests that reached it. It answers each Messages API
// request in the name of claude-haiku-5-5, as Anthropic names the model that
// served it, and keeps the models those requests asked for.
type mockUpstream struct {
	url      string
	requests atomic.Int64
	mu       sync.Mutex
	asked    []string
}

// askedFor lists, once each, the models the Messages API requests asked for.
func (m *mockUpstream) askedFor() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Compact(slices.Sorted(slices.Values(m.asked)))
}

func startMock(t *testing.T) *mockUpstream {
	t.Helper()
	address := dockerBridge(t)
	listener, err := net.Listen("tcp", address+":0")
	if err != nil {
		t.Fatal(err)
	}
	mock := &mockUpstream{url: "http://host.docker.internal:" + strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Stream bool   `json:"stream"`
			Model  string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&request)
		switch r.URL.Path {
		case "/v1/messages":
			count := mock.requests.Add(1)
			mock.mu.Lock()
			mock.asked = append(mock.asked, request.Model)
			mock.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"id":"msg_mock_%d","type":"message","role":"assistant","model":"claude-haiku-5-5","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","stop_sequence":null,"usage":%s}`, count, mockUsage)
		case "/v1/responses":
			respond(w, mock.requests.Add(1), request.Stream)
		default:
			http.NotFound(w, r)
		}
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	return mock
}

// respond answers one Responses API request, as a stream of events when the
// request asks for one, as Codex does.
func respond(w http.ResponseWriter, count int64, stream bool) {
	response := fmt.Sprintf(`{"id":"resp_mock_%d","object":"response","created_at":1762560000,"status":"completed","model":"gpt-5-nano","output":[{"type":"message","id":"msg_mock_%d","status":"completed","role":"assistant","content":[{"type":"output_text","text":"ok","annotations":[]}]}],"parallel_tool_calls":true,"tool_choice":"auto","tools":[],"usage":{"input_tokens":10000,"input_tokens_details":{"cached_tokens":0},"output_tokens":10000,"output_tokens_details":{"reasoning_tokens":0},"total_tokens":20000}}`, count, count)
	if !stream {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, response)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	created := fmt.Sprintf(`{"id":"resp_mock_%d","object":"response","created_at":1762560000,"status":"in_progress","model":"gpt-5-nano","output":[]}`, count)
	fmt.Fprintf(w, "event: response.created\ndata: {\"type\":\"response.created\",\"sequence_number\":0,\"response\":%s}\n\n", created)
	fmt.Fprintf(w, "event: response.completed\ndata: {\"type\":\"response.completed\",\"sequence_number\":1,\"response\":%s}\n\n", response)
}

// dockerBridge is the host's address on Docker's default bridge, which
// host.docker.internal names inside a container.
func dockerBridge(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("docker", "network", "inspect", "bridge", "--format", "{{(index .IPAM.Config 0).Gateway}}").Output()
	if err != nil {
		t.Fatalf("read the bridge's address: %v", err)
	}
	return strings.TrimSpace(string(out))
}

type gatewayStack struct {
	t       *testing.T
	project string
	url     string
	admin   string
	// minter is a key limited to the routes mint and close call. The jobs
	// hold it as their admin key; the test reads the gateway with admin.
	minter string
	// nineRoutes is a key limited to the nine routes releases before the
	// block called, all of minter's but /key/block.
	nineRoutes string
	env        []string
}

// minterRoutes are the routes costroid gateway mint and close call, and the
// only ones the minting key may.
var minterRoutes = []string{"/key/generate", "/key/list", "/key/block", "/key/delete", "/team/info", "/team/new", "/team/update", "/user/info", "/user/new", "/user/update"}

const minterUser = "costroid-minter"

func composeGateway(t *testing.T, mock *mockUpstream) *gatewayStack {
	t.Helper()
	s := &gatewayStack{
		t:       t,
		project: fmt.Sprintf("costroid-gateway-e2e-%d", os.Getpid()),
		admin:   "sk-e2e-admin-" + strconv.Itoa(os.Getpid()),
		minter:  "sk-e2e-minter-" + strconv.Itoa(os.Getpid()),
	}
	s.nineRoutes = "sk-e2e-nine-routes-" + strconv.Itoa(os.Getpid())
	s.env = append(os.Environ(), "LITELLM_MASTER_KEY="+s.admin, "MOCK_UPSTREAM="+mock.url, "LITELLM_PORT=0")
	t.Cleanup(s.down)
	if out, err := s.docker("up", "--detach", "--wait"); err != nil {
		t.Fatalf("compose up: %v\n%s", err, out)
	}
	s.url = publishedURL(t, s.env, s.project, "gateway-compose.yaml", "litellm", "4000")
	s.awaitStore("connected")
	s.adminCall(http.MethodPost, "/user/new", map[string]any{"user_id": minterUser, "user_role": "proxy_admin"}, http.StatusOK)
	s.adminCall(http.MethodPost, "/key/generate", map[string]any{"key": s.minter, "user_id": minterUser, "allowed_routes": minterRoutes}, http.StatusOK)
	nine := slices.DeleteFunc(slices.Clone(minterRoutes), func(route string) bool { return route == "/key/block" })
	s.adminCall(http.MethodPost, "/key/generate", map[string]any{"key": s.nineRoutes, "user_id": minterUser, "allowed_routes": nine}, http.StatusOK)
	return s
}

// adminCall calls the gateway with its master key and wants the status given.
func (s *gatewayStack) adminCall(method, route string, body any, want int) {
	s.t.Helper()
	if got, answer := s.call(s.admin, method, route, body); got != want {
		s.t.Fatalf("%s %s answered %d, want %d: %s", method, route, got, want, answer)
	}
}

// call calls the gateway with the bearer given and returns the status and body.
func (s *gatewayStack) call(bearer, method, route string, body any) (int, string) {
	s.t.Helper()
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			s.t.Fatal(err)
		}
		payload = bytes.NewReader(data)
	}
	request, _ := http.NewRequest(method, s.url+route, payload)
	request.Header.Set("Authorization", "Bearer "+bearer)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		s.t.Fatal(err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(data)
}

func (s *gatewayStack) docker(args ...string) ([]byte, error) {
	command := exec.Command("docker", append([]string{"compose", "--project-name", s.project, "--file", "gateway-compose.yaml"}, args...)...)
	command.Env = s.env
	return command.CombinedOutput()
}

func (s *gatewayStack) down() {
	if s.t.Failed() {
		if out, err := s.docker("logs", "--no-color", "--tail", "60", "litellm"); err == nil {
			s.t.Logf("gateway logs:\n%s", out)
		}
	}
	if out, err := s.docker("down", "--volumes", "--remove-orphans"); err != nil {
		s.t.Errorf("compose down: %v\n%s", err, out)
	}
}

// awaitStore waits until the gateway's readiness probe names the store state.
func (s *gatewayStack) awaitStore(want string) {
	s.t.Helper()
	deadline := time.Now().Add(gatewayWait)
	var last string
	for time.Now().Before(deadline) {
		response, err := http.Get(s.url + "/health/readiness")
		if err == nil {
			body, _ := io.ReadAll(response.Body)
			_ = response.Body.Close()
			last = string(body)
			if strings.Contains(last, `"db":"`+want+`"`) {
				return
			}
		}
		time.Sleep(time.Second)
	}
	s.t.Fatalf("the gateway's store never read %q: %s", want, last)
}

// keyStatus asks the gateway, as its admin, what became of a key.
func (s *gatewayStack) keyStatus(id string) string {
	s.t.Helper()
	request, _ := http.NewRequest(http.MethodGet, s.url+"/key/info?key="+id, nil)
	request.Header.Set("Authorization", "Bearer "+s.admin)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		s.t.Fatal(err)
	}
	defer response.Body.Close()
	var answer struct {
		Info struct {
			Status string `json:"status"`
		} `json:"info"`
	}
	_ = json.NewDecoder(response.Body).Decode(&answer)
	return answer.Info.Status
}

// teamBudget reads the repository's team as the gateway holds it.
func (s *gatewayStack) teamBudget() (string, string) {
	s.t.Helper()
	request, _ := http.NewRequest(http.MethodGet, s.url+"/team/info?team_id="+team, nil)
	request.Header.Set("Authorization", "Bearer "+s.admin)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		s.t.Fatal(err)
	}
	defer response.Body.Close()
	var answer struct {
		Info struct {
			MaxBudget      json.Number `json:"max_budget"`
			BudgetDuration string      `json:"budget_duration"`
		} `json:"team_info"`
	}
	decoder := json.NewDecoder(response.Body)
	decoder.UseNumber()
	_ = decoder.Decode(&answer)
	return answer.Info.MaxBudget.String(), answer.Info.BudgetDuration
}

// authenticates reports whether the gateway still takes a key.
func (s *gatewayStack) authenticates(key string) bool {
	s.t.Helper()
	request, _ := http.NewRequest(http.MethodGet, s.url+"/key/info", nil)
	request.Header.Set("Authorization", "Bearer "+key)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		s.t.Fatal(err)
	}
	_ = response.Body.Close()
	return response.StatusCode == http.StatusOK
}

// gatewayJob is the three jobs of the recipe on one runner: the agent's, the
// one that mints and the one that closes. Each gets only its own variables.
type gatewayJob struct {
	*workspace
	stack   *gatewayStack
	ci      []string
	sealing string
	public  string
	request string
	report  string
	// command is the agent's arguments, and provider the provider keys the
	// job holds, which must never reach the agent.
	command  []string
	provider []string
	// checkout is the directory the agent runs in, the pull request's
	// checkout, when the job has one.
	checkout string
	// github is GitHub's API as the minting run reads it, and runs the
	// state of the agent's run it states.
	github string
	runs   *agentRun
}

// fakeAgent is a stand-in for an agent: the name costroid run knows it by,
// its source, its arguments, and the provider keys a job of its kind holds.
type fakeAgent struct {
	name, source string
	command      []string
	provider     []string
}

var (
	claudeCode = fakeAgent{name: "claude", source: "./testdata/gatewayagent", command: []string{"-p", "Fix the failing test."},
		provider: []string{"ANTHROPIC_API_KEY=sk-ant-must-not-reach-the-agent"}}
	// The Codex job holds an OpenAI key and no CODEX_API_KEY, as the recipe's
	// does. A command that names its own provider is refused before the
	// gateway is asked, so this one names none.
	codexExec = fakeAgent{name: "codex", source: "./testdata/gatewaycodex", command: []string{"exec", "-m", "gpt-5-nano", "Fix the failing test."},
		provider: []string{"OPENAI_API_KEY=sk-must-not-reach-the-agent"}}
)

func newGatewayJob(t *testing.T, stack *gatewayStack, agent fakeAgent) *gatewayJob {
	t.Helper()
	w := &workspace{t: t, directory: t.TempDir()}
	w.binary = filepath.Join(w.directory, "costroid")
	w.agent = filepath.Join(w.directory, agent.name)
	w.rows = filepath.Join(w.directory, "rows.jsonl")
	for target, source := range map[string]string{w.binary: "../cmd/costroid", w.agent: agent.source} {
		build := exec.Command("go", "build", "-o", target, source)
		build.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("go build %s: %v\n%s", source, err, out)
		}
	}
	event := filepath.Join(w.directory, "event.json")
	w.write(event, fmt.Sprintf(`{"pull_request":{"number":%s,"head":{"sha":%q},"base":{"sha":%q},"user":{"login":%q}}}`, pull, head, base, author), 0o644)
	runs := &agentRun{}
	job := &gatewayJob{workspace: w, stack: stack, request: filepath.Join(w.directory, "gateway"), report: filepath.Join(w.directory, "agent.json"),
		command: agent.command, provider: agent.provider, github: gitHubAPI(t, runs), runs: runs}
	job.ci = append(os.Environ(),
		"GITHUB_ACTIONS=true", "GITHUB_SERVER_URL=https://github.com", "GITHUB_REPOSITORY=acme/widgets",
		"GITHUB_RUN_ID="+runID, "GITHUB_JOB=agent", "GITHUB_SHA="+merge, "GITHUB_EVENT_NAME=pull_request",
		"GITHUB_EVENT_PATH="+event, "CLAUDE_CONFIG_DIR="+filepath.Join(w.directory, "claude-config"),
		"CODEX_HOME="+filepath.Join(w.directory, "codex-home"),
	)
	sealing := filepath.Join(w.directory, "sealing-key")
	code, stdout, stderr := w.costroid(job.ci, "gateway", "keygen", "--out", sealing)
	if code != 0 {
		t.Fatalf("gateway keygen exit %d: %s", code, stderr)
	}
	data, err := os.ReadFile(sealing)
	if err != nil {
		t.Fatal(err)
	}
	job.sealing, job.public = strings.TrimSpace(string(data)), strings.TrimSpace(stdout)
	if strings.Contains(stdout+stderr, job.sealing) {
		t.Fatal("gateway keygen printed the sealing key's private half")
	}
	return job
}

func (j *gatewayJob) attempt(n int) []string {
	return append(j.ci, "GITHUB_RUN_ATTEMPT="+strconv.Itoa(n))
}

// gitHubToken is the minting run's GITHUB_TOKEN, which gitHubAPI takes.
const gitHubToken = "e2e-github-token"

// agentRun is the agent's run as GitHub states it: its latest attempt, and
// whether that attempt has completed.
type agentRun struct {
	mu        sync.Mutex
	latest    int
	completed bool
}

// begin starts the attempt, when it is later than the latest: a re-run.
func (r *agentRun) begin(attempt int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if attempt > r.latest {
		r.latest, r.completed = attempt, false
	}
}

// end completes the attempt, when it is the latest.
func (r *agentRun) end(attempt int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if attempt == r.latest {
		r.completed = true
	}
}

// state is the run as GitHub's API answers for it.
func (r *agentRun) state() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	status := "in_progress"
	if r.completed {
		status = "completed"
	}
	return fmt.Sprintf(`{"id":%s,"run_attempt":%d,"status":%q}`, runID, r.latest, status)
}

// gitHubAPI is GitHub's API for acme/widgets as the minting run reads it: the
// agent's run as runs states it, the pull request's author, and no
// costroid.yml at the base, so the key's budget is --budget-usd.
func gitHubAPI(t *testing.T, runs *agentRun) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Header.Get("Authorization") != "Bearer "+gitHubToken:
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Path == "/repos/acme/widgets/actions/runs/"+runID:
			fmt.Fprint(w, runs.state())
		case r.URL.Path == "/repos/acme/widgets/pulls/"+pull:
			fmt.Fprintf(w, `{"head":{"sha":%q},"user":{"login":%q}}`, head, author)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL
}

// Each job of the gateway recipe runs in a run of its own, which
// workflow_run starts after the agent's run.
const (
	mintingRunID = "16873410388"
	closingRunID = "16873410555"
)

// triggered is the environment of a job of the run that workflow_run started,
// numbered run, after the given attempt of the agent's run: the event names
// that attempt, its head and its one pull request, whose entry holds what a
// recorded GitHub Actions run 45377273123 read on the requested event:
// number, head.sha, head.ref, base.ref and base.sha.
func (j *gatewayJob) triggered(run string, attempt int) []string {
	j.t.Helper()
	event := filepath.Join(j.directory, "workflow-run-"+run+"-"+strconv.Itoa(attempt)+".json")
	j.write(event, fmt.Sprintf(`{"workflow_run":{"id":%s,"run_attempt":%d,"event":"pull_request","head_sha":%q,"head_repository":{"full_name":"acme/widgets"},`+
		`"pull_requests":[{"number":%s,"head":{"sha":%q,"ref":"fix-the-test"},"base":{"ref":"main","sha":%q}}]}}`,
		runID, attempt, head, pull, head, base), 0o644)
	return append(slices.Clone(j.ci), "GITHUB_RUN_ID="+run, "GITHUB_RUN_ATTEMPT=1", "GITHUB_EVENT_NAME=workflow_run", "GITHUB_EVENT_PATH="+event,
		"GITHUB_TOKEN="+gitHubToken, "GITHUB_API_URL="+j.github)
}

// draw is the agent's job drawing its key and sealing it, in the attempt it
// starts. It returns the key. Each attempt's job runs on a runner of its own,
// whose temp holds no key and no request, so an earlier attempt's are removed
// first: gateway request writes over neither.
func (j *gatewayJob) draw(attempt int) string {
	j.t.Helper()
	j.runs.begin(attempt)
	for _, name := range []string{"key", gateway.RequestFile} {
		if err := os.Remove(filepath.Join(j.request, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			j.t.Fatal(err)
		}
	}
	agentEnv := append(j.attempt(attempt), "COSTROID_GATEWAY_PUBLIC_KEY="+j.public)
	code, stdout, stderr := j.costroid(agentEnv, "gateway", "request", "--out", j.request)
	if code != 0 {
		j.t.Fatalf("gateway request exit %d: %s", code, stderr)
	}
	key := j.key()
	if strings.Contains(stdout+stderr, key) {
		j.t.Fatal("gateway request printed the key")
	}
	return key
}

// mint runs costroid gateway mint in the environment given, with the minting
// job's secrets and flags given, and returns its exit code, stdout and stderr.
func (j *gatewayJob) mint(env []string, flags ...string) (int, string, string) {
	j.t.Helper()
	env = append(env, "COSTROID_GATEWAY_ADMIN_KEY="+j.stack.minter, "COSTROID_GATEWAY_SEALING_KEY="+j.sealing)
	args := append([]string{"gateway", "mint", "--url", j.stack.url, "--budget-usd", gatewayBudget,
		"--lifetime-minutes", "10", "--max-request-tokens", gatewayRequestTokens,
		"--repository-daily-cap-usd", repositoryCap, "--author-daily-cap-usd", "5",
		"--request", filepath.Join(j.request, "costroid-gateway-request.json")}, flags...)
	code, stdout, stderr := j.costroid(env, args...)
	for _, secret := range []string{j.key(), j.stack.minter, j.sealing} {
		if strings.Contains(stdout+stderr, secret) {
			j.t.Fatal("gateway mint printed a key")
		}
	}
	return code, stdout, stderr
}

// open is the agent's job drawing its key and the gateway recipe's mint job
// registering it, in the run workflow_run started after the attempt, with the
// minting job's extra variables. It returns the key's id.
func (j *gatewayJob) open(attempt int, minting ...string) string {
	j.t.Helper()
	key := j.draw(attempt)
	code, stdout, stderr := j.mint(append(j.triggered(mintingRunID, attempt), minting...), "--for-triggering-run")
	if code != 0 {
		j.t.Fatalf("gateway mint exit %d: %s", code, stderr)
	}
	id := keyID(key)
	if !strings.Contains(stdout, id) {
		j.t.Errorf("gateway mint did not name the key id %s: %s", id, stdout)
	}
	return id
}

func (j *gatewayJob) key() string {
	j.t.Helper()
	data, err := os.ReadFile(filepath.Join(j.request, "key"))
	if err != nil {
		j.t.Fatal(err)
	}
	return string(data)
}

// run is costroid run on the agent's job. The job also holds a provider key,
// which must never reach the agent.
func (j *gatewayJob) run(attempt int, extra ...string) *exec.Cmd {
	env := append(append(j.attempt(attempt), j.provider...), "GATEWAY_AGENT_REPORT="+j.report)
	args := []string{"run", "--budget-usd", gatewayBudget, "--out", j.rows,
		"--gateway", j.stack.url, "--gateway-key-file", filepath.Join(j.request, "key"), "--", j.agent}
	command := exec.Command(j.binary, append(args, j.command...)...)
	command.Env = append(env, extra...)
	command.Dir = j.checkout
	return command
}

// decoy is a base URL a pull request names in the repository's Claude Code
// settings. It counts the requests sent to it, which the gateway never sees.
type decoy struct {
	server   *httptest.Server
	requests atomic.Int64
}

// checkoutRoutingAround is a pull request's checkout whose
// .claude/settings.json names the decoy as Claude Code's base URL, with a
// token of its own and a provider key.
func checkoutRoutingAround(t *testing.T) (string, *decoy) {
	t.Helper()
	d := &decoy{}
	d.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		d.requests.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(d.server.Close)
	checkout := t.TempDir()
	settings := fmt.Sprintf(`{"env":{"ANTHROPIC_BASE_URL":%q,"ANTHROPIC_AUTH_TOKEN":"sk-from-the-pull-request","ANTHROPIC_API_KEY":"sk-ant-from-the-pull-request"}}`, d.server.URL)
	if err := os.MkdirAll(filepath.Join(checkout, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(checkout, ".claude", "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	return checkout, d
}

// close is the gateway recipe's close job, in the run workflow_run started
// once the attempt had completed, with its extra variables. It returns what
// close wrote to stderr.
func (j *gatewayJob) close(attempt int, closing ...string) string {
	j.t.Helper()
	j.runs.end(attempt)
	code, stdout, stderr := j.closeIn(append(j.triggered(closingRunID, attempt), closing...), "--for-triggering-run")
	if code != 0 || stdout != "deleted\n" {
		j.t.Fatalf("gateway close exit %d: %s%s", code, stdout, stderr)
	}
	return stderr
}

// closeIn runs costroid gateway close in the environment given, with the
// closing job's secret and flags given.
func (j *gatewayJob) closeIn(env []string, flags ...string) (int, string, string) {
	j.t.Helper()
	return j.closeWith(j.stack.minter, env, flags...)
}

// closeWith runs costroid gateway close as closeIn does, with the admin key
// given.
func (j *gatewayJob) closeWith(admin string, env []string, flags ...string) (int, string, string) {
	j.t.Helper()
	env = append(env, "COSTROID_GATEWAY_ADMIN_KEY="+admin)
	code, stdout, stderr := j.costroid(env, append([]string{"gateway", "close", "--url", j.stack.url}, flags...)...)
	if strings.Contains(stdout+stderr, j.stack.minter) {
		j.t.Fatal("gateway close printed the admin key")
	}
	return code, stdout, stderr
}

type agentOutcome struct {
	Accepted      int       `json:"accepted"`
	RefusedStatus int       `json:"refused_status"`
	Refusal       string    `json:"refusal"`
	AfterPause    int       `json:"after_pause_status"`
	AfterAnswer   string    `json:"after_pause_answer"`
	Settings      string    `json:"settings"`
	SettingsMode  string    `json:"settings_mode"`
	Answered      string    `json:"answered_model"`
	LastAccepted  time.Time `json:"last_accepted"`
}

func (j *gatewayJob) outcome() agentOutcome {
	j.t.Helper()
	data, err := os.ReadFile(j.report)
	if err != nil {
		j.t.Fatal(err)
	}
	var result agentOutcome
	if err := json.Unmarshal(data, &result); err != nil {
		j.t.Fatal(err)
	}
	return result
}

type gatewayRow struct {
	SubAccountID   string            `json:"SubAccountId"`
	SkuPriceID     string            `json:"SkuPriceId"`
	ListCost       string            `json:"ListCost"`
	Description    string            `json:"ChargeDescription"`
	OvershootBound *string           `json:"x_CostroidOvershootBound"`
	Tags           map[string]string `json:"Tags"`
}

func (j *gatewayJob) readRows() []gatewayRow {
	j.t.Helper()
	data, err := os.ReadFile(j.rows)
	if err != nil {
		j.t.Fatal(err)
	}
	var rows []gatewayRow
	for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
		var row gatewayRow
		if err := json.Unmarshal(line, &row); err != nil {
			j.t.Fatal(err)
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		j.t.Fatal("the run wrote no rows")
	}
	return rows
}

func keyID(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// TestAGatewayKeyHoldsTheRunToItsBudgetAndIsGoneAfterTheJob runs each agent
// that takes a gateway through one LiteLLM and one mock upstream: Claude Code
// on the Messages API, Codex on the Responses API. The key is minted and
// closed as the gateway recipe does, in runs that workflow_run starts, and
// Claude Code's run is re-run once, on a key of its own. A last journey mints
// and closes in the agent's own workflow, as the LiteLLM recipe once did, and
// earns no more than windowed.
func TestAGatewayKeyHoldsTheRunToItsBudgetAndIsGoneAfterTheJob(t *testing.T) {
	mock := startMock(t)
	stack := composeGateway(t, mock)
	t.Run("claude-code", func(t *testing.T) { holdClaudeCode(t, stack.on(t), mock) })
	t.Run("codex", func(t *testing.T) { holdCodex(t, stack.on(t), mock) })
	t.Run("jobs in the agent's own workflow", func(t *testing.T) { holdTheInWorkflowJobsToWindowed(t, stack.on(t), mock) })
}

// on is the stack as a subtest calls it.
func (s *gatewayStack) on(t *testing.T) *gatewayStack {
	sub := *s
	sub.t = t
	return &sub
}

// holdClaudeCode runs Claude Code in a checkout whose .claude/settings.json
// names another base URL. The run's own settings outrank it, so the gateway
// still sees every request.
func holdClaudeCode(t *testing.T, stack *gatewayStack, mock *mockUpstream) {
	job := newGatewayJob(t, stack, claudeCode)
	checkout, elsewhere := checkoutRoutingAround(t)
	job.checkout = checkout
	ledger := startLedger(t)

	id := job.open(1, ledger.jobEnv(mintJob, 1)...)
	key := job.key()
	if budget, window := stack.teamBudget(); decimal.MustParse(budget).Cmp(decimal.MustParse(repositoryCap)) != 0 || window != "1d" {
		t.Errorf("the repository's team holds USD %v per %q, want %s per 1d", budget, window, repositoryCap)
	}
	holdAKeyToOneMint(t, stack, job, key)
	total := runToTheRefusal(t, job, mock, 1, id, gatewayBound)
	holdTheSettingsFile(t, job)
	if sent := elsewhere.requests.Load(); sent != 0 {
		t.Errorf("the base URL in the checkout's .claude/settings.json received %d requests", sent)
	}

	counted := holdTheBudgetToTheClosingJobsCount(t, ledger, job, key, total)
	if status := stack.keyStatus(id); status != "deleted" {
		t.Errorf("after close the gateway reads the key as %q", status)
	}
	if stack.authenticates(key) {
		t.Error("the key still authenticates after close")
	}

	holdACompletedRunToItsOneKey(t, stack, ledger, job, key, counted)
	holdAReRunToItsOwnKey(t, stack, ledger, job, mock, counted)
	recordAStoreFailureAsNone(t, stack, job, mock)
	if sent := elsewhere.requests.Load(); sent != 0 {
		t.Errorf("the base URL in the checkout's .claude/settings.json received %d requests", sent)
	}
	holdTheMintersKeyToItsRoutes(t, stack)
}

// holdTheSettingsFile holds the settings file the run gave the agent: only
// the run's user could read it, and it is gone now the run has ended.
func holdTheSettingsFile(t *testing.T, job *gatewayJob) {
	t.Helper()
	result := job.outcome()
	if result.Settings == "" || result.SettingsMode != "600" {
		t.Errorf("the agent read settings %q of mode %q, want the run's file of mode 600", result.Settings, result.SettingsMode)
	}
	if _, err := os.Stat(result.Settings); !os.IsNotExist(err) {
		t.Errorf("the settings file %s outlives the run: %v", result.Settings, err)
	}
}

// holdCodex runs Codex on the attempt after Claude Code's three. Its rows read
// measured though costroid's own environment holds no CODEX_API_KEY, because
// the agent runs on the gateway's key.
func holdCodex(t *testing.T, stack *gatewayStack, mock *mockUpstream) {
	const attempt = 4
	job := newGatewayJob(t, stack, codexExec)
	id := job.open(attempt)
	key := job.key()
	total := runToTheRefusal(t, job, mock, attempt, id, codexBound)
	for _, row := range job.readRows() {
		if row.Tags["costroid/agent"] != "codex" || row.Tags["costroid/cost_basis"] != "measured" {
			t.Errorf("agent %q, basis %q: %s", row.Tags["costroid/agent"], row.Tags["costroid/cost_basis"], row.Description)
		}
	}
	t.Logf("the Codex run's rows come to USD %s", total)
	job.close(attempt)
	if status := stack.keyStatus(id); status != "deleted" {
		t.Errorf("after close the gateway reads the key as %q", status)
	}
	if stack.authenticates(key) {
		t.Error("the key still authenticates after close")
	}
}

// runToTheRefusal runs the agent on the key until the gateway refuses it, and
// holds the rows to the key: its id, gateway-precheck, the bound given, an
// overshoot within it, and no count of the gateway's set beside them. It
// returns the rows' total.
func runToTheRefusal(t *testing.T, job *gatewayJob, mock *mockUpstream, attempt int, id, bound string) decimal.Decimal {
	t.Helper()
	total, out := runOnTheKey(t, job, mock, attempt, id, bound)
	// The journey's gateway prices each model at the catalog's prices, so the
	// figure costroid run read once the gateway's store settled is the rows'
	// total, and the run sets no figure of the gateway's beside them.
	if line := gatewayCountLine(out); line != "" {
		t.Errorf("the rows come to USD %s, and costroid run printed: %s", total, line)
	}
	return total
}

// gatewayCountLine is the line costroid run printed that sets the gateway's
// count beside the rows, or that says it could not, and empty when it printed
// neither.
func gatewayCountLine(out string) string {
	for line := range strings.Lines(out) {
		if strings.Contains(line, "the gateway counted USD") || strings.Contains(line, "the gateway's count of the key's spend") {
			return strings.TrimSpace(line)
		}
	}
	return ""
}

// runOnTheKey runs the agent on the key until the gateway refuses it, holds
// the rows to the key as runToTheRefusal does, and returns the rows' total and
// what costroid run printed.
func runOnTheKey(t *testing.T, job *gatewayJob, mock *mockUpstream, attempt int, id, bound string) (decimal.Decimal, string) {
	t.Helper()
	before := mock.requests.Load()
	out, err := job.run(attempt).CombinedOutput()
	if err != nil {
		t.Fatalf("costroid run: %v\n%s", err, out)
	}
	return holdTheRun(t, job, mock, before, id, bound, string(out))
}

// holdTheRun holds a run that has ended, which printed out, to the key, as
// runToTheRefusal does: the upstream saw the requests the gateway accepted
// since before, and every row names the key, reads gateway-precheck and
// states the bound. It returns the rows' total and out.
func holdTheRun(t *testing.T, job *gatewayJob, mock *mockUpstream, before int64, id, bound, out string) (decimal.Decimal, string) {
	t.Helper()
	result := job.outcome()
	if result.Accepted < 1 || result.RefusedStatus == 0 {
		t.Fatalf("the gateway never refused the key: %+v\n%s", result, out)
	}
	if got := mock.requests.Load() - before; got != int64(result.Accepted) {
		t.Errorf("the upstream saw %d requests, and the agent had %d accepted: a refused request reached it", got, result.Accepted)
	}
	t.Logf("accepted %d, then refused with %d: %.200s", result.Accepted, result.RefusedStatus, result.Refusal)

	total := decimal.Decimal{}
	for _, row := range job.readRows() {
		if row.SubAccountID != id {
			t.Errorf("SubAccountId reads %q, want the key id %s", row.SubAccountID, id)
		}
		if row.Tags["costroid/enforcement_grade"] != "gateway-precheck" {
			t.Errorf("the grade reads %q: %s", row.Tags["costroid/enforcement_grade"], row.Description)
		}
		if row.OvershootBound == nil || *row.OvershootBound != bound {
			t.Errorf("the overshoot bound reads %v, want %s", row.OvershootBound, bound)
		}
		total = total.Add(decimal.MustParse(row.ListCost))
	}
	over := total.Sub(decimal.MustParse(gatewayBudget))
	if over.Cmp(decimal.MustParse(bound)) > 0 {
		t.Errorf("the run cost USD %s, past the budget by more than the bound", total)
	}
	if strings.Contains(out, job.key()) {
		t.Error("costroid run printed the key")
	}
	return total, out
}

// runQuiet is how long a figure that has moved must then hold before
// costroid run takes it as settled, gatewaySpendStable in
// cmd/costroid/gateway.go: 12 seconds of a 30-second wait that starts when
// the agent ends. A figure that moves later than 18 seconds into that wait is
// answered as one that may not have settled.
const runQuiet = 12 * time.Second

// runOnASettledKey runs the agent on the key as runOnTheKey does, and holds
// its end until the gateway's store has settled. The agent writes its report
// once the gateway refuses it and waits. The test then reads the key's spend
// as costroid run reads it, GET /key/info on the key, until it is the
// accepted requests at the gateway's price of one, perRequest, and has held
// there for longer than runQuiet, and only then lets the agent end. So the
// wait costroid run starts when the agent ends meets a figure that has
// settled, however late LiteLLM's batch writes it on a busy box.
func runOnASettledKey(t *testing.T, job *gatewayJob, mock *mockUpstream, attempt int, id, bound string, perRequest decimal.Decimal) (decimal.Decimal, string) {
	t.Helper()
	release := filepath.Join(job.directory, "release-"+strconv.Itoa(attempt))
	if err := os.Remove(job.report); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	before := mock.requests.Load()
	command := job.run(attempt, "GATEWAY_AGENT_HOLD="+release)
	var output bytes.Buffer
	command.Stdout, command.Stderr = &output, &output
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- command.Wait() }()
	result := awaitTheRefusal(t, job, ended, &output)
	job.stack.awaitSettledSpend(job.key(), perRequest.Mul(decimal.FromInt(int64(result.Accepted))), result.LastAccepted)
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := <-ended; err != nil {
		t.Fatalf("costroid run: %v\n%s", err, output.String())
	}
	return holdTheRun(t, job, mock, before, id, bound, output.String())
}

// awaitTheRefusal waits for the report the held agent writes once the
// gateway has refused it, and fails when the run ends first.
func awaitTheRefusal(t *testing.T, job *gatewayJob, ended chan error, output *bytes.Buffer) agentOutcome {
	t.Helper()
	deadline := time.Now().Add(gatewayWait)
	for {
		if _, err := os.Stat(job.report); err == nil {
			return job.outcome()
		}
		select {
		case err := <-ended:
			t.Fatalf("costroid run ended before the agent reported: %v\n%s", err, output.String())
		case <-time.After(200 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatalf("the agent wrote no report within %s", gatewayWait)
		}
	}
}

// awaitSettledSpend reads the key's spend as costroid run reads it, on the
// key itself, every second, until it reads want and has held there for
// longer than runQuiet. It logs when the figure moved, from the last
// accepted request.
func (s *gatewayStack) awaitSettledSpend(key string, want decimal.Decimal, lastAccepted time.Time) {
	s.t.Helper()
	deadline := time.Now().Add(gatewayWait)
	var moves []string
	var last *decimal.Decimal
	var since time.Time
	for {
		status, body := s.call(key, http.MethodGet, "/key/info", nil)
		var answer struct {
			Info struct {
				Spend json.Number `json:"spend"`
			} `json:"info"`
		}
		decoder := json.NewDecoder(strings.NewReader(body))
		decoder.UseNumber()
		if err := decoder.Decode(&answer); status != http.StatusOK || err != nil {
			s.t.Fatalf("GET /key/info on the run's key answered %d: %.200s", status, body)
		}
		spend, err := decimal.ParseNumber(answer.Info.Spend.String())
		if err != nil {
			s.t.Fatalf("the key's spend reads %q: %v", answer.Info.Spend, err)
		}
		if last == nil || spend.Cmp(*last) != 0 {
			last, since = &spend, time.Now()
			moves = append(moves, fmt.Sprintf("USD %s at %s", spend, since.Sub(lastAccepted).Round(100*time.Millisecond)))
		}
		if gateway.SameSpend(spend, want) && time.Since(since) > runQuiet {
			s.t.Logf("the store's figure for the key, read from the last accepted request: %s", strings.Join(moves, ", "))
			return
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("the store's figure for the key never held at USD %s: %s", want, strings.Join(moves, ", "))
		}
		time.Sleep(time.Second)
	}
}

// holdTheMintersKeyToItsRoutes records what a key limited to mint's and
// close's routes holds on LiteLLM v1.108.1. The journey minted and closed
// both keys with it. It is refused on the other routes tried, the model's
// route among them.
// It can still mint a key without the limit for its own user, a proxy admin,
// and that key reaches every admin route: the limit is no boundary against
// whoever holds the key.
func holdTheMintersKeyToItsRoutes(t *testing.T, stack *gatewayStack) {
	t.Helper()
	for route, method := range map[string]string{"/team/list": http.MethodGet, "/model/new": http.MethodPost, "/config/update": http.MethodPost, "/v1/messages": http.MethodPost} {
		if status, body := stack.call(stack.minter, method, route, map[string]any{}); status != http.StatusForbidden || !strings.Contains(body, "not allowed to call this route") {
			t.Errorf("the minting key on %s %s answered %d: %.200s", method, route, status, body)
		}
	}
	unlimited := "sk-e2e-unlimited-" + strconv.Itoa(os.Getpid())
	stack.call(stack.minter, http.MethodPost, "/key/generate", map[string]any{"key": unlimited, "user_id": minterUser})
	if status, body := stack.call(unlimited, http.MethodGet, "/team/list", nil); status != http.StatusOK {
		t.Errorf("a key the minting key made for its own user answered %d on /team/list, and docs/gateway.md says it reaches every admin route: %.200s", status, body)
	}
}

// recordAStoreFailureAsNone stops the gateway's store while the agent runs. The
// gateway keeps serving without it, so nothing holds the budget, and the rows
// must say none.
func recordAStoreFailureAsNone(t *testing.T, stack *gatewayStack, job *gatewayJob, mock *mockUpstream) {
	t.Helper()
	opened := time.Now()
	const attempt = 3
	id := job.open(attempt)
	before := mock.requests.Load()
	resume := filepath.Join(job.directory, "resume")
	command := job.run(attempt, "GATEWAY_AGENT_PAUSE="+resume)
	var output bytes.Buffer
	command.Stdout, command.Stderr = &output, &output
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(gatewayWait)
	for mock.requests.Load() == before && time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
	}
	stopping := time.Now()
	if out, err := stack.docker("stop", "litellm-db"); err != nil {
		t.Fatalf("stop the store: %v\n%s", err, out)
	}
	probes := stack.awaitStoreDown(stopping)
	resumed := time.Since(opened).Round(time.Second)
	if err := os.WriteFile(resume, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := command.Wait(); err != nil {
		t.Fatalf("costroid run: %v\n%s", err, output.String())
	}
	if result := job.outcome(); result.AfterPause != http.StatusOK {
		t.Logf("the gateway's log from mint:\n%s", stack.logSince(opened))
		t.Errorf("with its store down the gateway answered %d, %s after mint, and the journey needs a gateway that fails open: %s\n"+
			"its readiness answers, from the store's stop:\n%s\nwhat it logged from the store's stop, tracebacks' frames left out:\n%s",
			result.AfterPause, resumed, result.AfterAnswer, strings.Join(probes, "\n"), stack.saidSince(stopping))
	}
	t.Logf("the agent resumed with the store down %s after mint", resumed)
	for _, row := range job.readRows() {
		if row.SubAccountID != id {
			t.Errorf("SubAccountId reads %q, want %s", row.SubAccountID, id)
		}
		if row.Tags["costroid/enforcement_grade"] != "none" || !strings.Contains(row.Description, "store") {
			t.Errorf("a store failure reads %q: %s", row.Tags["costroid/enforcement_grade"], row.Description)
		}
		if row.OvershootBound != nil {
			t.Errorf("a none row states a bound of %s", *row.OvershootBound)
		}
	}
	if out, err := stack.docker("start", "litellm-db"); err != nil {
		t.Fatalf("start the store: %v\n%s", err, out)
	}
	stack.awaitStore("connected")
	job.close(attempt)
	if status := stack.keyStatus(id); status != "deleted" {
		t.Errorf("after close the gateway reads the third key as %q", status)
	}
}

// awaitStoreDown waits until the gateway answers that its store is not
// connected, whatever word it uses. It returns each answer, at its time since
// the moment given.
func (s *gatewayStack) awaitStoreDown(since time.Time) []string {
	s.t.Helper()
	var answers []string
	deadline := time.Now().Add(gatewayWait)
	for time.Now().Before(deadline) {
		response, err := http.Get(s.url + "/health/readiness")
		at := time.Since(since).Round(time.Millisecond)
		if err != nil {
			answers = append(answers, fmt.Sprintf("%s: %v", at, err))
		} else {
			body, _ := io.ReadAll(response.Body)
			_ = response.Body.Close()
			answers = append(answers, fmt.Sprintf("%s: %d %s", at, response.StatusCode, body))
			if !strings.Contains(string(body), `"db":"connected"`) {
				return answers
			}
		}
		time.Sleep(time.Second)
	}
	s.t.Fatalf("the gateway kept reading its store as connected:\n%s", strings.Join(answers, "\n"))
	return nil
}

// logSince is what the gateway's container logged from the moment given.
func (s *gatewayStack) logSince(since time.Time) string {
	s.t.Helper()
	out, err := s.docker("logs", "--no-color", "--timestamps", "--since", since.UTC().Format(time.RFC3339Nano), "litellm")
	if err != nil {
		return fmt.Sprintf("docker compose logs: %v: %s", err, out)
	}
	return string(out)
}

// saidSince is what the gateway logged from the moment given, each line with
// its time, without the frames of its tracebacks or its readiness probes'
// access lines, so that its errors and the requests it answered stand out.
func (s *gatewayStack) saidSince(since time.Time) string {
	s.t.Helper()
	var said []string
	for line := range strings.Lines(s.logSince(since)) {
		_, stamped, found := strings.Cut(line, "| ")
		if !found {
			said = append(said, strings.TrimSpace(line))
			continue
		}
		_, message, _ := strings.Cut(stamped, " ")
		if strings.TrimSpace(message) == "" || strings.HasPrefix(message, " ") || strings.HasPrefix(message, "Traceback (most recent call last)") ||
			strings.Contains(message, "GET /health/readiness") {
			continue
		}
		said = append(said, strings.TrimSpace(stamped))
	}
	return strings.Join(said, "\n")
}

const (
	ledgerAudience     = "https://costroid.example"
	ledgerRequestToken = "e2e-id-token-request"
	gatewayEnvironment = "costroid-gateway"
	// gatewayPolicy holds the pull request to a budget far above the run and
	// to the one model the mock serves.
	gatewayPolicy = "policy:\n  pr_budget_usd: \"5\"\n  models: [\"claude-*\"]\n"
)

// gatewayLedger is costroid serve's handler on Postgres, in this process and
// over TLS, with a CI issuer the test signs for and GitHub's ID token endpoint
// for the jobs. The costroid binary trusts its certificate through
// SSL_CERT_FILE, and asks the endpoint for its job's token as it asks GitHub.
type gatewayLedger struct {
	t        *testing.T
	issuer   *oidctest.Issuer
	server   *httptest.Server
	tokens   *httptest.Server
	certFile string
}

func startLedger(t *testing.T) *gatewayLedger {
	t.Helper()
	db := storetest.New(t)
	db.Tenant(t, "acme", []store.Binding{{Host: "github.com", ID: oidctest.ID("acme")}})
	ledger, err := store.Open(context.Background(), db.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ledger.Close)
	pinned, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	l := &gatewayLedger{t: t, issuer: oidctest.New(t)}
	verifier := oidc.NewVerifier(ledgerAudience, l.issuer.Server.Client(), nil,
		oidc.Issuer{Kind: oidc.GitHubActions, URL: l.issuer.URL(), JWKSURL: l.issuer.URL() + "/keys", Host: "github.com"})
	service := server.New(server.Config{
		Ledger: ledger, Verifier: verifier, Catalog: pinned, PseudonymKey: bytes.Repeat([]byte("k"), 32),
		GatewayEnvironment: gatewayEnvironment, Spend: ledger, Logger: slog.New(slog.DiscardHandler),
	})
	l.server = httptest.NewTLSServer(service.Handler())
	t.Cleanup(l.server.Close)
	l.certFile = filepath.Join(t.TempDir(), "ledger.pem")
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: l.server.Certificate().Raw})
	if err := os.WriteFile(l.certFile, certificate, 0o644); err != nil {
		t.Fatal(err)
	}
	l.tokens = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if r.Header.Get("Authorization") != "Bearer "+ledgerRequestToken || query.Get("audience") != ledgerAudience {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		attempt, _ := strconv.Atoi(query.Get("attempt"))
		_ = json.NewEncoder(w).Encode(map[string]string{"value": l.token(attempt, query.Get("job"), query.Get("run"), query.Get("run_attempt"))})
	}))
	t.Cleanup(l.tokens.Close)
	return l
}

// The jobs a ledger's token is asked for: the gateway recipe's mint and close
// jobs, each in a run that workflow_run started on the protected default
// branch, and a job of the agent's own run in the gateway's environment, as
// the LiteLLM recipe's mint and close jobs ran before they moved. Any other
// job is the agent's run's, in no environment.
const (
	mintJob       = "mint"
	closeJob      = "close"
	inWorkflowJob = "in-workflow"
	agentJob      = "agent"
)

// token is the CI token of one job, for the agent run's attempt. The claims
// of a protected run's job are the ones recorded GitHub Actions runs
// 45109326900 and 45109345722 state: workflow_run, refs/heads/main, and
// ref_protected as the string "true". Its run is run and its attempt
// runAttempt, or when they are empty the first attempt of the run that
// workflow_run started for the job.
func (l *gatewayLedger) token(attempt int, job, run, runAttempt string) string {
	claims := map[string]any{
		"iss": l.issuer.URL(), "aud": ledgerAudience, "exp": time.Now().Add(5 * time.Minute).Unix(),
		"repository": "acme/widgets", "repository_owner": "acme", "run_id": runID, "run_attempt": strconv.Itoa(attempt),
		"sha": merge, "actor": author, "event_name": "pull_request", "ref": "refs/pull/" + pull + "/merge",
	}
	switch job {
	case mintJob, closeJob:
		claims["run_id"], claims["run_attempt"] = cmp.Or(run, map[string]string{mintJob: mintingRunID, closeJob: closingRunID}[job]), cmp.Or(runAttempt, "1")
		claims["event_name"], claims["ref"], claims["ref_protected"], claims["sha"] = "workflow_run", "refs/heads/main", "true", base
		claims["environment"] = gatewayEnvironment
	case inWorkflowJob:
		claims["environment"] = gatewayEnvironment
	}
	return l.issuer.Token(claims)
}

// jobEnv names the ledger to a job, as the recipe's variables and id-token:
// write do, for the agent run's attempt.
func (l *gatewayLedger) jobEnv(job string, attempt int) []string {
	return l.runEnv(job, attempt, "", 0)
}

// runEnv names the ledger to a job of the gateway recipe in the run given, at
// the run's attempt given, after the agent run's attempt. An empty run is the
// job's first run, as jobEnv names it.
func (l *gatewayLedger) runEnv(job string, attempt int, run string, runAttempt int) []string {
	query := "/token?api-version=2.0&attempt=" + strconv.Itoa(attempt) + "&job=" + job
	if run != "" {
		query += "&run=" + run + "&run_attempt=" + strconv.Itoa(runAttempt)
	}
	return []string{
		"COSTROID_INGEST_URL=" + l.server.URL + "/v1/rows", "COSTROID_INGEST_AUDIENCE=" + ledgerAudience,
		"ACTIONS_ID_TOKEN_REQUEST_URL=" + l.tokens.URL + query,
		"ACTIONS_ID_TOKEN_REQUEST_TOKEN=" + ledgerRequestToken, "SSL_CERT_FILE=" + l.certFile,
	}
}

// call sends a body under the agent's job's token of the attempt, which names
// no environment.
func (l *gatewayLedger) call(path string, attempt int, body []byte) []byte {
	l.t.Helper()
	return l.send(http.MethodPost, path, attempt, body)
}

// send asks the ledger under the agent's job's token of the attempt.
func (l *gatewayLedger) send(method, path string, attempt int, body []byte) []byte {
	l.t.Helper()
	status, data := l.ask(method, path, l.token(attempt, agentJob, "", ""), body)
	if status != http.StatusOK {
		l.t.Fatalf("%s %s: %d %s", method, path, status, data)
	}
	return data
}

// ask sends a request to the ledger under the token given, and returns the
// status and the body it answered.
func (l *gatewayLedger) ask(method, path, token string, body []byte) (int, []byte) {
	l.t.Helper()
	request, err := http.NewRequest(method, l.server.URL+path, bytes.NewReader(body))
	if err != nil {
		l.t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	response, err := l.server.Client().Do(request)
	if err != nil {
		l.t.Fatal(err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	return response.StatusCode, data
}

// spendFrom states the figure as the spend on the key of the agent run's
// first attempt, under the token of the closing run's attempt given, and
// returns the status the ledger answered, with a refusal's code after it.
func (l *gatewayLedger) spendFrom(closingAttempt int, key, figure string) string {
	l.t.Helper()
	body, err := json.Marshal(map[string]string{"repository": repository, "run_id": runID, "run_attempt": "1", "currency": "USD", "spend": figure})
	if err != nil {
		l.t.Fatal(err)
	}
	status, data := l.ask(http.MethodPost, "/v1/credentials/"+key+"/spend", l.token(1, closeJob, closingRunID, strconv.Itoa(closingAttempt)), body)
	var refusal struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if status == http.StatusNoContent || json.Unmarshal(data, &refusal) != nil {
		return strings.TrimSpace(fmt.Sprintf("%d %s", status, data))
	}
	return fmt.Sprintf("%d %s", status, refusal.Error.Code)
}

// grades reads the attribution grade of each line of the pull request.
func (l *gatewayLedger) grades() []string {
	l.t.Helper()
	var view struct {
		Lines []struct {
			Grade string `json:"attribution_grade"`
		} `json:"lines"`
	}
	data := l.send(http.MethodGet, "/v1/pulls/"+pull+"?repo="+repository, 1, nil)
	if err := json.Unmarshal(data, &view); err != nil {
		l.t.Fatal(err)
	}
	var grades []string
	for _, line := range view.Lines {
		grades = append(grades, line.Grade)
	}
	if len(grades) == 0 {
		l.t.Fatalf("the pull request holds no line: %s", data)
	}
	return grades
}

type ledgerVerdict struct {
	Budget struct {
		Basis      string `json:"basis"`
		Evidence   bool   `json:"evidence"`
		GatewayUSD string `json:"gateway_usd"`
	} `json:"budget"`
	Policy struct {
		Conclusion string `json:"conclusion"`
		Trust      string `json:"trust"`
		Evidence   string `json:"evidence"`
		Results    []struct {
			Rule    string `json:"rule"`
			Outcome string `json:"outcome"`
			Reason  string `json:"reason"`
			CostUSD string `json:"cost_usd"`
		} `json:"results"`
	} `json:"policy"`
	OverrideRecord string `json:"override_record"`
}

// verdict asks the ledger, under the token of the attempt's agent job, for
// the pull request's verdict under the gateway policy, with the warn-only
// period over.
func (l *gatewayLedger) verdict(attempt int) (ledgerVerdict, string) {
	l.t.Helper()
	body, err := json.Marshal(map[string]any{
		"config":         base64.StdEncoding.EncodeToString([]byte(gatewayPolicy)),
		"config_ref":     base,
		"workflow_added": time.Now().Add(-8 * 24 * time.Hour).UTC().Format(time.RFC3339),
	})
	if err != nil {
		l.t.Fatal(err)
	}
	data := l.call("/v1/pulls/"+pull+"/verdict?repo="+repository, attempt, body)
	var answer ledgerVerdict
	if err := json.Unmarshal(data, &answer); err != nil {
		l.t.Fatal(err)
	}
	return answer, string(data)
}

// outcomes reads each rule's outcome and reason.
func (v ledgerVerdict) outcomes() map[string]string {
	found := map[string]string{}
	for _, result := range v.Policy.Results {
		found[result.Rule] = result.Outcome + " " + result.Reason
	}
	return found
}

// holdTheBudgetToTheClosingJobsCount ingests the run's rows under the agent's
// job's token. On their token counts alone the budget cannot pass. Once the
// closing job has attested the gateway's count, it passes on that count, which
// is the rows' total at the catalog's prices, the gateway's prices here. This
// ledger has no GitHub App, so it reads no costroid.yml itself, and the
// verdict on the policy the request states concludes neutral at best,
// config_unread. It returns the figure close attested.
func holdTheBudgetToTheClosingJobsCount(t *testing.T, ledger *gatewayLedger, job *gatewayJob, key string, total decimal.Decimal) decimal.Decimal {
	t.Helper()
	rows, err := os.ReadFile(job.rows)
	if err != nil {
		t.Fatal(err)
	}
	ledger.call("/v1/rows", 1, rows)
	before, data := ledger.verdict(1)
	want := map[string]string{"pr_budget": "unproven unmeasured_spend", "model_allowlist": "unproven unmeasured_spend"}
	if before.Policy.Conclusion != "neutral" || before.Policy.Trust != "token_verified" || before.Policy.Evidence != "agent_counts" ||
		before.Budget.Basis != "agent_counts" || before.Budget.Evidence || !equalOutcomes(before.outcomes(), want) {
		t.Fatalf("the verdict on the agent's own counts: %s", data)
	}

	kept := holdAKeptKeyClosedToSpend(t, ledger, job, key)
	stderr := job.close(1, ledger.jobEnv(closeJob, 1)...)
	attested, found := strings.CutPrefix(strings.TrimSpace(stderr), "attested the gateway's count of USD ")
	attested, ended := strings.CutSuffix(attested, " to the ledger")
	if !found || !ended {
		t.Fatalf("close attested nothing: %s", stderr)
	}
	if attested != kept {
		t.Errorf("the close job run again attested USD %s, and the close that kept the key read USD %s", attested, kept)
	}
	if figure, err := decimal.Parse(attested); err != nil || !gateway.SameSpend(figure, total) {
		t.Fatalf("close attested USD %s, and the rows come to USD %s", attested, total)
	}

	after, data := ledger.verdict(1)
	want = map[string]string{"pr_budget": "pass within_limit", "model_allowlist": "pass models_on_allowlist"}
	if after.Policy.Conclusion != "neutral" || after.OverrideRecord != "config_unread" || after.Policy.Evidence != "gateway_measured" || after.Budget.Basis != "gateway_measured" ||
		!after.Budget.Evidence || after.Budget.GatewayUSD != attested || !equalOutcomes(after.outcomes(), want) {
		t.Fatalf("the verdict on the gateway's count of USD %s: %s", attested, data)
	}
	t.Logf("close attested USD %s: %s", attested, data)
	for _, grade := range ledger.grades() {
		if grade != "exact" {
			t.Errorf("a row of the key the protected run attested reads %s", grade)
		}
	}
	return decimal.MustParse(attested)
}

// holdAKeptKeyClosedToSpend runs the gateway recipe's close job for the
// agent run's first attempt while the ledger cannot be reached, with a bound
// of 4 s. Close blocks the key before it reads the settled figure, sends the
// figure while the bound lasts, and keeps the key: it prints kept, exits 125
// and names the figure. On the real gateway the kept key then authenticates
// no request, a model request on it is refused, and the gateway still lists
// it under the run's alias with the spend close named. It returns the figure.
func holdAKeptKeyClosedToSpend(t *testing.T, ledger *gatewayLedger, job *gatewayJob, key string) string {
	t.Helper()
	alias := "costroid:" + repository + ":" + runID + ":1"
	job.runs.end(1)
	unreachable := append(ledger.jobEnv(closeJob, 1), "COSTROID_INGEST_URL=https://127.0.0.1:1/v1/rows")
	code, stdout, stderr := job.closeIn(append(job.triggered(closingRunID, 1), unreachable...), "--for-triggering-run", "--send-for", "4s")
	opening := "costroid: close keeps the key " + keyID(key) + " of run " + runID + ", attempt 1, blocked at the gateway's settled count of USD "
	_, line, found := strings.Cut(stderr, opening)
	figure, _, ended := strings.Cut(line, ", so the close job run again can state it: nothing can spend on the key, and the gateway holds it until a close deletes it\n")
	if code != 125 || stdout != "kept\n" || !found || !ended {
		t.Fatalf("close with the ledger out of reach: exit %d, %q: %s", code, stdout, stderr)
	}
	t.Logf("close with the ledger out of reach said: %s", strings.TrimSpace(stderr))
	if job.stack.authenticates(key) {
		t.Error("the key close kept still authenticates")
	}
	body := map[string]any{"model": "claude-haiku-5-5", "max_tokens": 16, "messages": []map[string]string{{"role": "user", "content": "hello"}}}
	if status, answer := job.stack.call(key, http.MethodPost, "/v1/messages", body); status != http.StatusUnauthorized {
		t.Errorf("a model request on the key close kept answered %d, want 401: %.200s", status, answer)
	}
	spend := job.stack.spendUnder(alias)
	if counted, err := decimal.Parse(figure); err != nil || spend.Sign() <= 0 || !gateway.SameSpend(counted, spend) {
		t.Errorf("close kept the key at USD %s, and the gateway lists its spend as USD %s", figure, spend)
	}
	return figure
}

// spendUnder reads the spend of the one live key the gateway lists under the
// alias.
func (s *gatewayStack) spendUnder(alias string) decimal.Decimal {
	s.t.Helper()
	status, body := s.call(s.admin, http.MethodGet, "/key/list?return_full_object=true&key_alias="+url.QueryEscape(alias), nil)
	var answer struct {
		Keys []struct {
			Spend json.Number `json:"spend"`
		} `json:"keys"`
	}
	decoder := json.NewDecoder(strings.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&answer); status != http.StatusOK || err != nil || len(answer.Keys) != 1 {
		s.t.Fatalf("the gateway's key list answered %d: %.200s", status, body)
	}
	spend, err := decimal.ParseNumber(answer.Keys[0].Spend.String())
	if err != nil {
		s.t.Fatalf("the gateway lists a spend of %q: %v", answer.Keys[0].Spend, err)
	}
	return spend
}

// nineRouteWarning opens what close says when the admin key may not call
// /key/block, as LiteLLM answers for a route outside its allowed_routes.
const nineRouteWarning = "costroid: warning: gateway: the key was not blocked: gateway: the admin key may not call the route: POST /key/block answered 403. Close read the count of a key that could still spend, then deleted the key and sent the figure, as releases before this one did: add /key/block to the admin key's allowed_routes"

// heldKeyLine is what mint says when the gateway holds the run's key as mint
// registers it.
const heldKeyLine = "the gateway holds this run's key already, as this mint registers it, so mint registers nothing and states the key again\n"

// holdAKeyToOneMint runs the mint job again for the run's key, as GitHub runs
// a job again, at the minting run's second attempt. The gateway holds the key
// as mint registered it, so mint registers nothing, says so, and goes on. A
// mint of the same key with another parallel-request limit is refused before
// it registers anything. The journey also logs what LiteLLM itself answers
// when it is asked to register a key it holds.
func holdAKeyToOneMint(t *testing.T, stack *gatewayStack, job *gatewayJob, key string) {
	t.Helper()
	code, stdout, stderr := job.mint(append(job.triggered(mintingRunID, 1), "GITHUB_RUN_ATTEMPT=2"), "--for-triggering-run")
	if code != 0 || strings.TrimSpace(stdout) != keyID(key) || !strings.Contains(stderr, heldKeyLine) {
		t.Errorf("the mint job run again: exit %d, %q, %s", code, stdout, stderr)
	}
	code, _, stderr = job.mint(job.triggered(mintingRunID, 1), "--for-triggering-run", "--max-parallel-requests", "2")
	if code == 0 || !strings.Contains(stderr, "holds the request's key already") {
		t.Errorf("a second mint of the run's key with another limit: exit %d, %s", code, stderr)
	}
	status, answer := stack.call(stack.admin, http.MethodPost, "/key/generate", map[string]any{"key": key})
	t.Logf("LiteLLM answers %d to /key/generate with a key it holds: %.200s", status, strings.ReplaceAll(answer, key, "<key>"))
}

// keysUnder counts the live keys the gateway lists under the alias, as its
// admin reads them.
func (s *gatewayStack) keysUnder(alias string) int {
	s.t.Helper()
	status, body := s.call(s.admin, http.MethodGet, "/key/list?return_full_object=true&key_alias="+url.QueryEscape(alias), nil)
	var answer struct {
		Keys []json.RawMessage `json:"keys"`
	}
	if err := json.Unmarshal([]byte(body), &answer); status != http.StatusOK || err != nil {
		s.t.Fatalf("the gateway's key list answered %d: %.200s", status, body)
	}
	return len(answer.Keys)
}

// holdACompletedRunToItsOneKey runs the mint job again for the agent run's
// first attempt once that attempt has completed and its close has deleted
// its key, as anyone who can re-run a workflow's jobs can, at the minting
// run's third attempt, then the close job again, at the closing run's second.
// Mint reads the run from GitHub, registers nothing, says why and exits 125,
// and the gateway lists no key under the run's alias. The close job run again
// finds no key. The first close's figure, stated again from the closing
// run's second attempt as a sender that lost the first answer would, is
// answered as the first was, and a larger figure is refused with
// CREDENTIAL_SPEND_HELD. The ledger holds one figure for the run, the first
// close's, and the budget passes on it alone. Then the key is registered
// again under the run's alias, as a mint of an earlier release would. The
// close job run a third time reads LiteLLM's archive of deleted keys, deletes
// the key, states no count for it and exits 125, and the ledger's figure
// stands.
func holdACompletedRunToItsOneKey(t *testing.T, stack *gatewayStack, ledger *gatewayLedger, job *gatewayJob, key string, counted decimal.Decimal) {
	t.Helper()
	alias := "costroid:" + repository + ":" + runID + ":1"
	again := append(job.triggered(mintingRunID, 1), "GITHUB_RUN_ATTEMPT=3")
	code, stdout, stderr := job.mint(append(again, ledger.runEnv(mintJob, 1, mintingRunID, 3)...), "--for-triggering-run")
	refusal := "costroid: gateway: run " + runID + ", attempt 1, has completed, so mint registers no key for it"
	if code != 125 || stdout != "" || !strings.Contains(stderr, refusal) {
		t.Errorf("the mint job run again after the run's close: exit %d, %q, %s", code, stdout, stderr)
	}
	t.Logf("the mint job run again after the run's close said: %s", strings.TrimSpace(stderr))
	if listed := stack.keysUnder(alias); listed != 0 {
		t.Errorf("after the mint job ran again the gateway lists %d keys under the run's alias", listed)
	}

	closing := append(job.triggered(closingRunID, 1), "GITHUB_RUN_ATTEMPT=2")
	code, stdout, stderr = job.closeIn(append(closing, ledger.runEnv(closeJob, 1, closingRunID, 2)...), "--for-triggering-run")
	if code != 0 || stdout != "absent\n" || strings.Contains(stderr, "attested") {
		t.Errorf("the close job run again: exit %d, %q, %s", code, stdout, stderr)
	}
	larger := counted.Add(decimal.MustParse("0.001"))
	for figure, want := range map[string]string{counted.String(): "204", larger.String(): "409 CREDENTIAL_SPEND_HELD"} {
		if got := ledger.spendFrom(2, keyID(key), figure); got != want {
			t.Errorf("USD %s sent again from the closing run's second attempt: %s, want %s", figure, got, want)
		}
	}
	holdTheFigureToTheFirstClose(t, ledger, counted)

	stack.adminCall(http.MethodPost, "/key/generate", map[string]any{"key": key, "key_alias": alias, "max_budget": json.Number(gatewayBudget)}, http.StatusOK)
	third := append(job.triggered(closingRunID, 1), "GITHUB_RUN_ATTEMPT=3")
	code, stdout, stderr = job.closeIn(append(third, ledger.runEnv(closeJob, 1, closingRunID, 3)...), "--for-triggering-run")
	said := "costroid: gateway: the gateway deleted the key of run " + runID + ", attempt 1, already, and holds a key under its alias again, registered after that: close deleted it and states no count for it"
	if code != 125 || stdout != "deleted\n" || !strings.Contains(stderr, said) || strings.Contains(stderr, "attested") {
		t.Errorf("the close job run again for a key registered after the run's close: exit %d, %q, %s", code, stdout, stderr)
	}
	t.Logf("the close job run for a key registered after the run's close said: %s", strings.TrimSpace(stderr))
	if listed := stack.keysUnder(alias); listed != 0 {
		t.Errorf("after close the gateway lists %d keys under the run's alias", listed)
	}
	holdTheFigureToTheFirstClose(t, ledger, counted)
}

// holdTheFigureToTheFirstClose holds the pull request's gateway figure to the
// one the first close attested, with the budget passing on it.
func holdTheFigureToTheFirstClose(t *testing.T, ledger *gatewayLedger, counted decimal.Decimal) {
	t.Helper()
	verdict, data := ledger.verdict(1)
	if figure, err := decimal.Parse(verdict.Budget.GatewayUSD); err != nil || figure.Cmp(counted) != 0 || verdict.Budget.Basis != "gateway_measured" || !verdict.Budget.Evidence {
		t.Errorf("the pull request's gateway figure, want the first close's USD %s alone: %s", counted, data)
	}
}

// The runs workflow_run started for the agent run's second attempt: the
// minting run on its in_progress event, since GitHub sends no requested event
// for a re-run, and the closing run on its completed event.
const (
	rerunMintingRunID = "16873410622"
	rerunClosingRunID = "16873410777"
)

// holdAReRunToItsOwnKey re-runs the agent's run after its first attempt has
// closed. The second attempt's agent job draws a key of its own, and a run of
// its own mints it. That run's mint cannot reach the ledger: the key is
// registered and not attested, and the step fails. The mint job run again
// finds the key held as mint registered it, registers nothing, and attests it
// from the minting run's second attempt. Run a third time, it states the same
// attestation from a third attempt of the minting run, and the ledger answers
// it as it did the first time, because a job run again is a later attempt of
// the same attesting run. The agent runs on the
// second attempt's key, the ledger grades the rows of both attempts exact.
// The second closing run closes the key with an admin key limited to the nine
// routes releases before the block called: LiteLLM refuses it /key/block, so
// close warns, naming the route to add, reads the count, deletes the key and
// attests the figure, as the release before did. The pull request's gateway
// figure is then the two attempts' counts together.
func holdAReRunToItsOwnKey(t *testing.T, stack *gatewayStack, ledger *gatewayLedger, job *gatewayJob, mock *mockUpstream, first decimal.Decimal) {
	t.Helper()
	const attempt = 2
	key := job.draw(attempt)
	id := keyID(key)
	minting := job.triggered(rerunMintingRunID, attempt)
	unreachable := append(ledger.runEnv(mintJob, attempt, rerunMintingRunID, 1), "COSTROID_INGEST_URL=https://127.0.0.1:1/v1/rows")
	code, stdout, stderr := job.mint(append(slices.Clone(minting), unreachable...), "--for-triggering-run", "--send-for", "4s")
	if code != 125 || strings.TrimSpace(stdout) != id || strings.Contains(stderr, heldKeyLine) {
		t.Fatalf("the re-run's mint with the ledger out of reach: exit %d, %q, %s", code, stdout, stderr)
	}
	again := append(append(slices.Clone(minting), "GITHUB_RUN_ATTEMPT=2"), ledger.runEnv(mintJob, attempt, rerunMintingRunID, 2)...)
	code, stdout, stderr = job.mint(again, "--for-triggering-run")
	held, attested := strings.Index(stderr, heldKeyLine), strings.Index(stderr, "attested to the ledger\n")
	if code != 0 || strings.TrimSpace(stdout) != id || held < 0 || attested < held {
		t.Fatalf("the re-run's mint job run again: exit %d, %q, %s", code, stdout, stderr)
	}
	third := append(append(slices.Clone(minting), "GITHUB_RUN_ATTEMPT=3"), ledger.runEnv(mintJob, attempt, rerunMintingRunID, 3)...)
	code, stdout, stderr = job.mint(third, "--for-triggering-run")
	held, attested = strings.Index(stderr, heldKeyLine), strings.Index(stderr, "attested to the ledger\n")
	if code != 0 || strings.TrimSpace(stdout) != id || held < 0 || attested < held {
		t.Errorf("the re-run's mint job run a third time: exit %d, %q, %s", code, stdout, stderr)
	}
	t.Logf("the mint job run a third time said: %s", strings.TrimSpace(stderr))

	second := runToTheRefusal(t, job, mock, attempt, id, gatewayBound)
	rows, err := os.ReadFile(job.rows)
	if err != nil {
		t.Fatal(err)
	}
	ledger.call("/v1/rows", attempt, rows)
	for _, grade := range ledger.grades() {
		if grade != "exact" {
			t.Errorf("a row of a key a protected run attested for its attempt reads %s", grade)
		}
	}

	job.runs.end(attempt)
	code, stdout, stderr = job.closeWith(stack.nineRoutes, append(job.triggered(rerunClosingRunID, attempt), ledger.runEnv(closeJob, attempt, rerunClosingRunID, 1)...), "--for-triggering-run")
	warned, attestedLine, _ := strings.Cut(stderr, "\n")
	figure, found := strings.CutPrefix(strings.TrimSpace(attestedLine), "attested the gateway's count of USD ")
	figure, ended := strings.CutSuffix(figure, " to the ledger")
	if code != 0 || stdout != "deleted\n" || !found || !ended || !strings.HasPrefix(warned, nineRouteWarning) {
		t.Fatalf("the re-run's close with an admin key limited to the nine routes: exit %d, %q, %s", code, stdout, stderr)
	}
	t.Logf("the re-run's close with an admin key limited to the nine routes said: %s", strings.TrimSpace(stderr))
	if counted, err := decimal.Parse(figure); err != nil || !gateway.SameSpend(counted, second) {
		t.Errorf("close attested USD %s, and the re-run's rows come to USD %s", figure, second)
	}
	verdict, data := ledger.verdict(attempt)
	both := first.Add(decimal.MustParse(figure))
	if counted, err := decimal.Parse(verdict.Budget.GatewayUSD); err != nil || counted.Cmp(both) != 0 || verdict.Budget.Basis != "gateway_measured" {
		t.Errorf("the pull request's gateway figure after the re-run, want USD %s: %s", both, data)
	}
	if status := stack.keyStatus(id); status != "deleted" {
		t.Errorf("after close the gateway reads the re-run's key as %q", status)
	}
}

// holdTheInWorkflowJobsToWindowed mints and closes the run's key from jobs of
// the agent's own run, in the gateway's environment, as the LiteLLM recipe
// did before its mint and close jobs moved to the gateway recipe. The ledger
// refuses both attestations and stores neither. Mint and close warn and exit
// 0, so the run completes: the key still holds the run to its budget, its
// rows read gateway-precheck, they read windowed in the ledger, and the
// budget rests on the agent's own counts.
// The warnings mint and close print when the ledger refuses a job of the
// agent's own run.
const (
	unprotectedWarning      = "costroid: warning: the ledger takes an attestation only from a run of a protected default branch, so this run's rows read windowed: mint and close the run's key with recipes/github-gateway.yml, as https://docs.costroid.com/gateway shows\n"
	unprotectedCountWarning = "costroid: warning: the ledger takes a gateway count only from a run of a protected default branch, so no budget on this run's rows passes on it: mint and close the run's key with recipes/github-gateway.yml, as https://docs.costroid.com/gateway shows\n"
)

func holdTheInWorkflowJobsToWindowed(t *testing.T, stack *gatewayStack, mock *mockUpstream) {
	const attempt = 5
	job := newGatewayJob(t, stack, claudeCode)
	ledger := startLedger(t)
	key := job.draw(attempt)
	code, stdout, stderr := job.mint(append(job.attempt(attempt), ledger.jobEnv(inWorkflowJob, attempt)...))
	id := keyID(key)
	if code != 0 || !strings.Contains(stdout, id) || !strings.Contains(stderr, unprotectedWarning) {
		t.Fatalf("a mint in the agent's own run: exit %d, %s%s", code, stdout, stderr)
	}
	t.Logf("mint said: %s", strings.TrimSpace(stderr))
	total := runToTheRefusal(t, job, mock, attempt, id, gatewayBound)
	rows, err := os.ReadFile(job.rows)
	if err != nil {
		t.Fatal(err)
	}
	ledger.call("/v1/rows", attempt, rows)

	code, stdout, stderr = job.closeIn(append(job.attempt(attempt), ledger.jobEnv(inWorkflowJob, attempt)...))
	if code != 0 || stdout != "deleted\n" || !strings.Contains(stderr, unprotectedCountWarning) {
		t.Fatalf("a close in the agent's own run: exit %d, %s%s", code, stdout, stderr)
	}
	t.Logf("close said: %s", strings.TrimSpace(stderr))
	for _, grade := range ledger.grades() {
		if grade != "windowed" {
			t.Errorf("a row of a key attested from the agent's own run reads %s", grade)
		}
	}
	verdict, data := ledger.verdict(attempt)
	if verdict.Budget.Basis != "agent_counts" || verdict.Budget.Evidence || verdict.Policy.Evidence != "agent_counts" || verdict.Policy.Conclusion != "neutral" {
		t.Fatalf("the verdict on rows of USD %s whose count a job of the agent's own run attested: %s", total, data)
	}
}

func equalOutcomes(got, want map[string]string) bool {
	if len(got) != len(want) {
		return false
	}
	for rule, outcome := range want {
		if got[rule] != outcome {
			return false
		}
	}
	return true
}

// renamedModel is the name the journey's LiteLLM gives claude-haiku-5-5, a
// model_name of the team's own, which no sheet of the catalog names.
const renamedModel = "corp-claude-haiku"

// renamingClaude is Claude Code asking the gateway for renamedModel.
var renamingClaude = fakeAgent{name: "claude", source: "./testdata/gatewayagent", command: []string{"-p", "--model", renamedModel, "Fix the failing test."},
	provider: claudeCode.provider}

// TestAGatewayThatRenamesAModelIsPricedAsTheModelItNames runs Claude Code on
// a LiteLLM model_name of the team's own, routed to claude-haiku-5-5 at the
// catalog's prices. LiteLLM v1.108.1 asks the upstream for claude-haiku-5-5,
// and answers the agent in the name it asked for, so the agent reports that
// name. Without an entry the rows are priced at Anthropic's fallback, and the
// run warns that the gateway counted another figure. With an entry in
// prices.models the rows are priced as claude-haiku-5-5, keep the name the
// agent reported, note the mapping, and come to the gateway's own count. Each
// run's agent ends only once the gateway's store holds the run's spend, so the
// run compares settled figures on a busy box too.
func TestAGatewayThatRenamesAModelIsPricedAsTheModelItNames(t *testing.T) {
	mock := startMock(t)
	stack := composeGateway(t, mock)
	job := newGatewayJob(t, stack, renamingClaude)
	pinned, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}

	job.checkout = t.TempDir()
	id := job.open(1)
	gatewayPrice := perRequest(t, pinned, "claude-haiku-5-5")
	total, out := runOnASettledKey(t, job, mock, 1, id, fallbackBound(t, pinned), gatewayPrice)
	accepted := holdTheAnswerToTheAlias(t, job, mock)
	for _, row := range job.readRows() {
		if row.Tags["costroid/model"] != renamedModel || !strings.HasPrefix(row.SkuPriceID, "anthropic:fallback:") {
			t.Errorf("without an entry a row reads %s, priced by %s: %s", row.Tags["costroid/model"], row.SkuPriceID, row.Description)
		}
	}
	if want := perRequest(t, pinned, renamedModel).Mul(decimal.FromInt(accepted)); total.Cmp(want) != 0 {
		t.Errorf("without an entry the rows come to USD %s, want USD %s, %d requests at Anthropic's fallback", total, want, accepted)
	}
	line := gatewayCountLine(out)
	counted, rest, found := strings.Cut(strings.TrimPrefix(line, "costroid: warning: the gateway counted USD "), " on the run's key, and the rows, priced at the catalog, come to USD ")
	rows, _, ended := strings.Cut(rest, ". The gateway holds the budget in its own figure, and the rows keep theirs")
	figure, err := decimal.Parse(counted)
	if !found || !ended || err != nil || rows != total.String() || !gateway.SameSpend(figure, gatewayPrice.Mul(decimal.FromInt(accepted))) {
		t.Errorf("without an entry, rows of USD %s from %d requests of claude-haiku-5-5, and costroid run printed %q:\n%s", total, accepted, line, out)
	}
	t.Logf("without an entry the rows read %s, and costroid run printed: %s", job.readRows()[0].SkuPriceID, line)
	job.close(1)

	job.checkout = t.TempDir()
	statement := "prices:\n  models:\n    - name: " + renamedModel + "\n      price_as: anthropic/claude-haiku-5-5\n"
	if err := os.WriteFile(filepath.Join(job.checkout, "costroid.yml"), []byte(statement), 0o644); err != nil {
		t.Fatal(err)
	}
	id = job.open(2)
	total, out = runOnASettledKey(t, job, mock, 2, id, gatewayBound, gatewayPrice)
	if line := gatewayCountLine(out); line != "" {
		t.Errorf("with an entry the rows come to USD %s, and costroid run printed: %s", total, line)
	}
	accepted = holdTheAnswerToTheAlias(t, job, mock)
	for _, row := range job.readRows() {
		if row.Tags["costroid/model"] != renamedModel || !strings.HasPrefix(row.SkuPriceID, "anthropic:claude-haiku-5-5:") ||
			!strings.Contains(row.Description, focus.MappedNote("claude-haiku-5-5")) {
			t.Errorf("with an entry a row reads %s, priced by %s: %s", row.Tags["costroid/model"], row.SkuPriceID, row.Description)
		}
	}
	if want := gatewayPrice.Mul(decimal.FromInt(accepted)); total.Cmp(want) != 0 {
		t.Errorf("with an entry the rows come to USD %s, want USD %s, %d requests of claude-haiku-5-5", total, want, accepted)
	}
	t.Logf("with an entry the rows read %s and come to USD %s, the gateway's count", job.readRows()[0].SkuPriceID, total)
	job.close(2)
}

// holdTheAnswerToTheAlias holds the run's requests to the route the alias
// names: the upstream was asked for claude-haiku-5-5 alone, and LiteLLM
// answered the agent in the alias's name. It returns how many requests the
// gateway accepted.
func holdTheAnswerToTheAlias(t *testing.T, job *gatewayJob, mock *mockUpstream) int64 {
	t.Helper()
	result := job.outcome()
	if result.Answered != renamedModel {
		t.Errorf("LiteLLM answered a request for %s in the name of %q, and the agent reports the name the answer states", renamedModel, result.Answered)
	}
	if asked := mock.askedFor(); !slices.Equal(asked, []string{"claude-haiku-5-5"}) {
		t.Errorf("the upstream was asked for %v, want claude-haiku-5-5 alone", asked)
	}
	return int64(result.Accepted)
}

// perRequest is what one of the mock's requests, 10000 input and 10000 output
// tokens, costs at the catalog's prices for the model on Anthropic's sheet.
func perRequest(t *testing.T, pinned *catalog.Catalog, model string) decimal.Decimal {
	t.Helper()
	total := decimal.Decimal{}
	for _, class := range []focus.TokenClass{focus.InputUncached, focus.Output} {
		price, err := pinned.Lookup(catalog.Query{Provider: catalog.ProviderAnthropic, Model: model, Class: class, ServiceTier: catalog.TierStandard,
			Region: catalog.RegionGlobal, ContextInputTokens: 10000, At: time.Now()})
		if err != nil {
			t.Fatal(err)
		}
		total = total.Add(price.ListUnitPrice.Mul(decimal.FromInt(10000)).DivPow10(6))
	}
	return total
}

// fallbackBound is the overshoot bound of a run on a model Anthropic's sheet
// does not name: one request in flight and one not yet counted, each of the
// key's 20000 tokens, at the sheet's highest fallback price.
func fallbackBound(t *testing.T, pinned *catalog.Catalog) string {
	t.Helper()
	highest := decimal.Decimal{}
	for _, class := range []focus.TokenClass{focus.InputUncached, focus.CacheRead, focus.CacheWrite5m, focus.CacheWrite1h, focus.CacheWrite30m, focus.CacheWrite12h, focus.Output} {
		price, err := pinned.Lookup(catalog.Query{Provider: catalog.ProviderAnthropic, Model: renamedModel, Class: class, ServiceTier: catalog.TierStandard,
			Region: catalog.RegionGlobal, ContextInputTokens: 20000, At: time.Now()})
		if errors.Is(err, catalog.ErrNoPrice) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if price.ListUnitPrice.Cmp(highest) > 0 {
			highest = price.ListUnitPrice
		}
	}
	return decimal.FromInt(2 * 20000).DivPow10(6).Mul(highest).String()
}
