package deploy

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

const (
	serverRecipe = "../recipes/github-enterprise-server.yml"
	serverPlan   = "../internal/infra/estimate/testdata/plans/asg-minimal/plan.json"
	serverHead   = "1111111111111111111111111111111111111111"
	serverBase   = "2222222222222222222222222222222222222222"
)

// serverStep is a step of the workflow, and serverFile the workflow.
type serverStep struct {
	Name, Uses, Run string
	If              string `yaml:"if"`
	Env, With       map[string]string
}

type serverFile struct {
	Env  map[string]string
	Jobs map[string]struct {
		RunsOn []string `yaml:"runs-on"`
		Steps  []serverStep
	}
}

// ghes stands for a GitHub Enterprise Server: the REST and GraphQL API of one
// repository with one pull request, over TLS with a certificate no public
// authority signed. As a server does, it answers REST under /api/v3 alone.
type ghes struct {
	url string

	mu       sync.Mutex
	asked    []string
	comments []map[string]any
	checks   []map[string]any
}

func newGHES(t *testing.T) *ghes {
	t.Helper()
	g := &ghes{}
	server := httptest.NewTLSServer(http.HandlerFunc(g.answer))
	t.Cleanup(server.Close)
	g.url = server.URL
	return g
}

func (g *ghes) answer(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.asked = append(g.asked, r.Method+" "+r.URL.Path)
	reply := func(status int, answer any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(answer)
	}
	if r.URL.Path == "/api/graphql" {
		reply(200, map[string]any{"data": map[string]any{}})
		return
	}
	path, found := strings.CutPrefix(r.URL.Path, "/api/v3")
	if !found {
		reply(404, map[string]string{"message": "Not Found"})
		return
	}
	var sent map[string]any
	if body, _ := io.ReadAll(r.Body); len(body) > 0 {
		_ = json.Unmarshal(body, &sent)
	}
	bot := map[string]any{"login": "github-actions[bot]", "id": 41898282, "type": "Bot"}
	app := map[string]any{"id": 15368, "slug": "github-actions"}
	path = strings.TrimPrefix(path, "/repos/acme/widgets")
	switch {
	case path == "/meta":
		reply(200, map[string]any{"installed_version": "3.20.0"})
	case r.Header.Get("Authorization") != "Bearer ghs_made_up":
		reply(401, map[string]string{"message": "Bad credentials"})
	case path == "/issues/7/comments" && r.Method == http.MethodPost:
		sent["id"], sent["user"], sent["performed_via_github_app"] = len(g.comments)+1, bot, app
		g.comments = append(g.comments, sent)
		reply(201, sent)
	case path == "/issues/7/comments":
		reply(200, g.comments)
	case path == "/check-runs" && r.Method == http.MethodPost:
		sent["id"], sent["app"] = len(g.checks)+1, app
		g.checks = append(g.checks, sent)
		reply(201, sent)
	case strings.HasPrefix(path, "/check-runs/") && r.Method == http.MethodPatch:
		for key, value := range sent {
			g.checks[len(g.checks)-1][key] = value
		}
		reply(200, g.checks[len(g.checks)-1])
	case strings.HasSuffix(path, "/check-runs"):
		reply(200, map[string]any{"total_count": 0, "check_runs": []any{}})
	case strings.HasPrefix(path, "/pulls/7/") || path == "/commits":
		reply(200, []any{})
	default:
		reply(404, map[string]string{"message": "Not Found"})
	}
}

// serverRun runs the workflow's jobs as a runner of a company's own would, one
// after another, each with a directory of its own.
type serverRun struct {
	t      *testing.T
	m      *mirror
	g      *ghes
	file   serverFile
	source string
	// checkout is the repository at the pull request's head.
	checkout string
	// trusted is the file SSL_CERT_FILE names, or empty.
	trusted string
	output  strings.Builder
	// failed says that a step of the job in hand failed.
	failed bool
}

func newServerRun(t *testing.T) *serverRun {
	t.Helper()
	r := &serverRun{t: t, g: newGHES(t), checkout: t.TempDir()}
	r.source = string(read(t, serverRecipe))
	if err := yaml.Unmarshal([]byte(r.source), &r.file); err != nil {
		t.Fatal(err)
	}
	version, commit := r.file.Env["COSTROID_VERSION"], r.file.Env["COSTROID_COMMIT"]
	r.m = newMirror(t, version, commit)
	r.m.put("costroid-linux-amd64", string(serverBinary(t, version, commit)), 0o755)
	r.m.put("SHA256SUMS", r.m.sum("costroid-linux-amd64")+"  costroid-linux-amd64\n", 0o644)
	r.m.sign(version, commit)
	r.m.tools("bash", "env", "curl", "mktemp", "rm", "mkdir", "mv", "cut", "cat", "grep", "sha256sum", "chmod", "install", "sed", "tr", "touch")
	// A terraform that plans what the directory holds, and fails in one that
	// holds nothing.
	r.m.stub("terraform", `case "$1" in
  init) [ -d "$TF_PLUGIN_CACHE_DIR" ] ;;
  plan) [ -f plan.json ] || { echo "Error: no plan here" >&2; exit 1; }
    for a in "$@"; do case "$a" in -out=*) cp plan.json "${a#-out=}" ;; esac; done ;;
  show) cat "$3" ;;
esac`)
	r.m.tools("cp")
	r.trusted = r.m.path("ca.pem")
	estimatetest.BundleIn(t, filepath.Join(r.checkout, "prices"))
	r.file.Env["COSTROID_MIRROR"] = r.m.url
	r.file.Env["COSTROID_PRICES"] = "prices"
	r.file.Env["COSIGN_SHA256"] = r.m.cosignPin
	r.file.Env["SIGSTORE_TRUSTED_ROOT_SHA256"] = r.m.rootPin
	return r
}

var builtServerBinary = sync.OnceValues(func() ([]byte, error) {
	dir, err := os.MkdirTemp("", "costroid-server-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	binary := filepath.Join(dir, "costroid")
	if output, err := exec.Command("go", "build", "-o", binary, "../cmd/costroid").CombinedOutput(); err != nil {
		return nil, fmt.Errorf("go build: %w: %s", err, output)
	}
	return os.ReadFile(binary)
})

// serverBinary is this tree's costroid, which stands for the release the
// workflow pins.
func serverBinary(t *testing.T, version, commit string) []byte {
	t.Helper()
	data, err := builtServerBinary()
	if err != nil {
		t.Fatalf("version %s at %s: %v", version, commit, err)
	}
	return data
}

// plans writes the plan of a volume into each directory.
func (r *serverRun) plans(directories ...string) {
	r.t.Helper()
	for _, directory := range directories {
		if err := os.MkdirAll(filepath.Join(r.checkout, directory), 0o755); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(r.checkout, directory, "plan.json"), read(r.t, serverPlan), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
}

var expression = regexp.MustCompile(`\$\{\{ *(.*?) *\}\}`)

// job runs one job's steps. kept is the directory that the artifact is, and
// planned the result of the job before.
func (r *serverRun) job(name, kept, planned string) string {
	r.t.Helper()
	r.failed = false
	job := r.file.Jobs[name]
	if !slices.Equal(job.RunsOn, []string{"self-hosted", "linux", "x64"}) {
		r.t.Fatalf("the job %s runs on %v", name, job.RunsOn)
	}
	temp := filepath.Join(r.t.TempDir(), "temp")
	for _, dir := range []string{temp, filepath.Join(temp, "work")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			r.t.Fatal(err)
		}
	}
	event := filepath.Join(temp, "event.json")
	repository := `{"id":1,"full_name":"acme/widgets","private":true,"default_branch":"main","owner":{"login":"acme","id":9,"type":"Organization"}}`
	text := fmt.Sprintf(`{"action":"synchronize","number":7,"pull_request":{"number":7,"user":{"login":"octocat","id":583231,"type":"User"},"head":{"sha":%q,"ref":"change","repo":%s},"base":{"sha":%q,"ref":"main","repo":%s}},"repository":%s}`, serverHead, repository, serverBase, repository, repository)
	if err := os.WriteFile(event, []byte(text), 0o600); err != nil {
		r.t.Fatal(err)
	}
	values := strings.NewReplacer("github.repository_owner", "acme", "runner.temp", temp, "github.token", "ghs_made_up", "needs.plan.result", planned,
		"secrets.AWS_ACCESS_KEY_ID", "id", "secrets.AWS_SECRET_ACCESS_KEY", "secret")
	fill := func(value string) string {
		return expression.ReplaceAllStringFunc(value, func(found string) string { return values.Replace(expression.FindStringSubmatch(found)[1]) })
	}
	added := filepath.Join(temp, "path")
	result, installed := "success", false
	for _, step := range job.Steps {
		if r.failed && !strings.Contains(step.If, "always()") || strings.Contains(step.If, "steps.install.outcome == 'success'") && !installed {
			continue
		}
		switch {
		case step.Uses == "actions/checkout@v6":
			continue
		case step.Uses == "actions/upload-artifact@v3":
			r.copy(fill(step.With["path"]), kept)
			continue
		case step.Uses == "actions/download-artifact@v3":
			r.copy(kept, fill(step.With["path"]))
			continue
		case step.Uses != "":
			r.t.Fatalf("the job %s uses %s, which this runner does not know", name, step.Uses)
		}
		env := r.m.env("RUNNER_TEMP="+temp, "GITHUB_PATH="+added, "GITHUB_ACTIONS=true", "CI=true", "GITHUB_SERVER_URL="+r.g.url, "GITHUB_API_URL="+r.g.url+"/api/v3", "GITHUB_GRAPHQL_URL="+r.g.url+"/api/graphql",
			"GITHUB_REPOSITORY=acme/widgets", "GITHUB_REPOSITORY_ID=1", "GITHUB_REPOSITORY_OWNER=acme", "GITHUB_REPOSITORY_OWNER_ID=9", "GITHUB_EVENT_NAME=pull_request", "GITHUB_EVENT_PATH="+event,
			"GITHUB_SHA="+serverHead, "GITHUB_RUN_ID=19", "GITHUB_RUN_ATTEMPT=1", "GITHUB_BASE_REF=main", "GITHUB_HEAD_REF=change", "GITHUB_REF=refs/pull/7/merge", "RUNNER_ENVIRONMENT=self-hosted")
		if r.trusted != "" {
			env = append(env, "SSL_CERT_FILE="+r.trusted)
		}
		if more, err := os.ReadFile(added); err == nil {
			env = append(env, "PATH="+strings.ReplaceAll(strings.TrimSpace(string(more)), "\n", ":")+":"+filepath.Join(r.m.root, "bin"))
		}
		for _, layer := range []map[string]string{r.file.Env, step.Env} {
			for key, value := range layer {
				env = append(env, key+"="+fill(value))
			}
		}
		command := exec.Command("bash", "-e", "-c", step.Run)
		command.Dir, command.Env = r.checkout, env
		if name != "plan" {
			// The job that comments checks nothing out.
			command.Dir = filepath.Join(temp, "work")
		}
		output, err := command.CombinedOutput()
		fmt.Fprintf(&r.output, "--- %s: %s\n%s", name, step.Name, output)
		installed = installed || step.Name == "Install Costroid" && err == nil
		if err != nil {
			r.failed, result = true, "failure"
		}
	}
	return result
}

// copy copies the files of one directory into another, if there are any.
func (r *serverRun) copy(from, to string) {
	r.t.Helper()
	files, err := os.ReadDir(from)
	if err != nil {
		return
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		r.t.Fatal(err)
	}
	for _, file := range files {
		if err := os.WriteFile(filepath.Join(to, file.Name()), read(r.t, filepath.Join(from, file.Name())), 0o600); err != nil {
			r.t.Fatal(err)
		}
	}
}

// run runs both jobs and answers the result of each, and the names of the
// files the first handed to the second.
func (r *serverRun) run() (plan, report string, kept []string) {
	r.t.Helper()
	artifact := filepath.Join(r.t.TempDir(), "artifact")
	plan = r.job("plan", artifact, "")
	report = r.job("report", artifact, plan)
	files, _ := os.ReadDir(artifact)
	for _, file := range files {
		kept = append(kept, file.Name())
	}
	return plan, report, kept
}

// alone holds the run to the server and the mirror: nothing else was asked for
// anything, and the server for nothing outside its API.
func (r *serverRun) alone() {
	r.t.Helper()
	if hosts := r.m.elsewhere(); len(hosts) > 0 {
		r.t.Errorf("the run reached for %v besides the server and the mirror", hosts)
	}
	for _, asked := range r.g.asked {
		if _, path, _ := strings.Cut(asked, " "); !strings.HasPrefix(path, "/api/v3/") && path != "/api/graphql" {
			r.t.Errorf("the run asked the server for %s", asked)
		}
	}
}

// TestTheServersWorkflowRunsOnTheServerAlone runs every step of the workflow for
// a GitHub Enterprise Server, with a stand-in for the server and a mirror, each
// with a certificate no public authority signed. The check and the comment stand
// on the server with the plan's figure, and nothing asks another host.
func TestTheServersWorkflowRunsOnTheServerAlone(t *testing.T) {
	r := newServerRun(t)
	r.plans("infra")
	plan, report, kept := r.run()
	if plan != "success" || report != "success" || len(r.g.comments) != 1 || len(r.g.checks) != 1 {
		t.Fatalf("plan %s, report %s, %d comments, %d checks:\n%s", plan, report, len(r.g.comments), len(r.g.checks), r.output.String())
	}
	if body := fmt.Sprint(r.g.comments[0]["body"]); !strings.Contains(body, "the change adds USD 148.80 a month") {
		t.Errorf("the comment does not state the month:\n%s", body)
	}
	if check := r.g.checks[0]; check["name"] != "costroid" || check["head_sha"] != serverHead || check["status"] != "completed" {
		t.Errorf("the check is %v", check)
	}
	if want := []string{"costroid-rows.infrastructure.json", "costroid-rows.jsonl", "costroid-rows.opportunities.json"}; len(kept) == 0 || slices.ContainsFunc(kept, func(name string) bool { return !slices.Contains(want, name) }) {
		t.Errorf("the job handed on %v", kept)
	}
	r.alone()
}

// TestTheServersWorkflowSaysWhichPlanFailed plans three directories, one of
// which fails: the other two are priced, the job fails, and the comment names
// the one that is missing.
func TestTheServersWorkflowSaysWhichPlanFailed(t *testing.T) {
	r := newServerRun(t)
	r.plans("network", "app")
	if err := os.Mkdir(filepath.Join(r.checkout, "broken"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.file.Env["TF_DIRECTORY"] = "network, broken, app"
	plan, report, _ := r.run()
	if plan != "failure" || report != "success" || len(r.g.comments) != 1 {
		t.Fatalf("plan %s, report %s, %d comments:\n%s", plan, report, len(r.g.comments), r.output.String())
	}
	body := fmt.Sprint(r.g.comments[0]["body"])
	for _, want := range []string{"network", "app", "broken"} {
		if !strings.Contains(body, want) {
			t.Errorf("the comment does not name %s:\n%s", want, body)
		}
	}
	r.alone()
}

// TestAReportSaysOnceThatItDoesNotTrustTheServer runs the workflow with no
// certificate of the company's. Nothing is posted, the job stays green, and one
// line names the cause and the cure.
func TestAReportSaysOnceThatItDoesNotTrustTheServer(t *testing.T) {
	r := newServerRun(t)
	r.plans("infra")
	r.trusted = ""
	if plan, report, _ := r.run(); plan != "success" || report != "success" {
		t.Fatalf("plan %s, report %s:\n%s", plan, report, r.output.String())
	}
	if len(r.g.asked)+len(r.g.comments)+len(r.g.checks) > 0 {
		t.Errorf("the server was asked for %v", r.g.asked)
	}
	_, said, _ := strings.Cut(r.output.String(), "--- report: Report on the pull request\n")
	want := "costroid: not posted: this machine does not trust the certificate of " + strings.TrimPrefix(r.g.url, "https://") + ": name a file that holds your company's certificate in SSL_CERT_FILE, or add the certificate to the runner's own store, as https://docs.costroid.com/github-enterprise-server#a-certificate-of-your-own shows\n"
	if strings.Count(said, want) != 1 || strings.Count(said, "certificate") != strings.Count(want, "certificate") {
		t.Errorf("the report said\n%s\nwant once\n%s", said, want)
	}
}
