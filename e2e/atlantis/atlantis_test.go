//go:build atlantis

// Package atlantis runs the recipe for Atlantis on a real Atlantis server, in
// its own image in Docker, with a recorded GitHub and a recorded plan. The
// server receives signed webhooks, clones the pull request over https, plans
// with a script that stands in for Terraform, and runs the hook. It reaches no
// other host and needs no key.
//
// Run it with go test -tags atlantis -v ./e2e/atlantis. It needs Linux, git and
// a Docker that shares the host's network, which Docker Desktop does once
// "Enable host networking" is on in its settings. COSTROID_E2E_ATLANTIS names
// another image, such as the Debian one.
package atlantis

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

const (
	image      = "ghcr.io/runatlantis/atlantis:v0.50.0"
	recipe     = "../../recipes/atlantis.yaml"
	plan       = "../../internal/infra/estimate/testdata/plans/update/plan.json"
	marker     = "<!-- costroid:comment -->"
	hookStatus = "atlantis/post_workflow_hook: Costroid"
	planStatus = "atlantis/plan"
	account    = "atlantis-bot"
	secret     = "recorded-webhook-secret"
	notShown   = "Not shown to be within a limit: Costroid's comment says why"
	// patience is for one command of the server, which has no real plan to
	// wait for.
	patience = 3 * time.Minute
)

// gitHub is a recorded GitHub Enterprise Server: the stub the other tests use,
// for what Costroid reads and for every write, with the few reads only Atlantis
// makes, and git over https.
type gitHub struct {
	t      *testing.T
	stub   *scmtest.Stub
	server *httptest.Server
	git    http.Handler

	mu       sync.Mutex
	pulls    map[int]pull
	statuses []status
	unknown  []string
}

type pull struct {
	number       int
	branch, head string
	files        []string
}

type status struct {
	Commit      string `json:"-"`
	Context     string `json:"context"`
	State       string `json:"state"`
	Description string `json:"description"`
}

func newGitHub(t *testing.T, repositories string) *gitHub {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	host := &gitHub{t: t, stub: scmtest.New(t), pulls: map[int]pull{}, git: &cgi.Handler{
		Path: git, Args: []string{"http-backend"}, Env: []string{"GIT_PROJECT_ROOT=" + repositories, "GIT_HTTP_EXPORT_ALL=1"},
	}}
	host.stub.App, host.stub.Person = "", account
	host.stub.HeadRepository, host.stub.BaseBranch = scmtest.Repository, "main"
	host.server = httptest.NewTLSServer(host)
	t.Cleanup(host.server.Close)
	return host
}

func (g *gitHub) page(number int) string {
	return fmt.Sprintf("%s/%s/pull/%d", g.server.URL, scmtest.Repository, number)
}

func (g *gitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/"+scmtest.Repository+".git/") {
		g.git.ServeHTTP(w, r)
		return
	}
	// Atlantis gives its token as a password, and the stub takes a bearer's.
	if _, password, basic := r.BasicAuth(); basic {
		r.Header.Set("Authorization", "Bearer "+password)
	}
	if r.Header.Get("User-Agent") == "costroid" {
		g.stub.ServeHTTP(w, r)
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	path := strings.TrimPrefix(r.URL.Path, "/api/v3/repos/"+scmtest.Repository)
	number := 0
	if rest, ofPull := strings.CutPrefix(path, "/pulls/"); ofPull {
		fmt.Sscanf(rest, "%d", &number)
	}
	switch at, known := g.pulls[number]; {
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/statuses/"):
		body, err := io.ReadAll(r.Body)
		left := status{Commit: strings.TrimPrefix(path, "/statuses/")}
		if err != nil || json.Unmarshal(body, &left) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		g.statuses = append(g.statuses, left)
		g.leave(left)
		w.WriteHeader(http.StatusCreated)
		g.answer(w, left)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/issues/") && strings.HasSuffix(path, "/comments"):
		g.stub.ServeHTTP(w, r)
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/reactions"):
		w.WriteHeader(http.StatusCreated)
		g.answer(w, map[string]any{"id": 1})
	case known && strings.HasSuffix(path, "/files"):
		files := []map[string]string{}
		for _, name := range at.files {
			files = append(files, map[string]string{"filename": name, "status": "modified"})
		}
		g.answer(w, files)
	case known && strings.HasSuffix(path, "/reviews"):
		g.answer(w, []any{})
	case known && path == fmt.Sprintf("/pulls/%d", number):
		g.answer(w, g.pull(at))
	default:
		g.unknown = append(g.unknown, r.Method+" "+r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
		g.answer(w, map[string]string{"message": "Not Found"})
	}
}

// leave gives the stub the status too, where Costroid reads it.
func (g *gitHub) leave(left status) {
	request := httptest.NewRequest(http.MethodPost, "/repos/"+scmtest.Repository+"/statuses/"+left.Commit, strings.NewReader(fmt.Sprintf(`{"context":%q,"state":%q}`, left.Context, left.State)))
	request.Header.Set("Authorization", "Bearer "+g.stub.Token)
	recorder := httptest.NewRecorder()
	if g.stub.ServeHTTP(recorder, request); recorder.Code != http.StatusCreated {
		g.t.Errorf("the stub answers %d to a status", recorder.Code)
	}
}

func (g *gitHub) answer(w io.Writer, value any) {
	if err := json.NewEncoder(w).Encode(value); err != nil {
		g.t.Error(err)
	}
}

func (g *gitHub) repository() map[string]any {
	return map[string]any{
		"id": 1, "name": "widgets", "full_name": scmtest.Repository, "owner": map[string]string{"login": "example"},
		"clone_url": g.server.URL + "/" + scmtest.Repository + ".git", "html_url": g.server.URL + "/" + scmtest.Repository,
	}
}

func (g *gitHub) pull(at pull) map[string]any {
	return map[string]any{
		"number": at.number, "state": "open", "html_url": g.page(at.number), "draft": false, "mergeable": true, "mergeable_state": "clean", "body": "",
		"user": map[string]string{"login": "octocat"},
		"head": map[string]any{"ref": at.branch, "sha": at.head, "repo": g.repository()},
		"base": map[string]any{"ref": "main", "sha": g.stub.Branches["main"], "repo": g.repository()},
	}
}

// atlantis is the server in its container.
type atlantis struct {
	*gitHub
	address, container string
	work, bare         string
}

// TestTheRecipeOnAnAtlantisServer follows two pull requests that share a
// project, as one server sees them.
func TestTheRecipeOnAnAtlantisServer(t *testing.T) {
	server := start(t)
	server.limit("200")

	// USD 91.68 for each project.
	server.push(7, "network", "shop")
	server.expect(server.event(7, "opened"), "success", "", "Within budget", "USD 183.36")
	server.expect(server.comment(7, "atlantis plan -d shop"), "success", "", "Within budget", "USD 183.36")

	// The first pull request still holds the lock of shop, so the second gets
	// no plan of it, and no step ran that could say so.
	server.push(8, "queue", "shop")
	server.expect(server.event(8, "opened"), "success", notShown, "Not decided, because another estimate is missing", "The plan ended in an error")

	server.push(7, "network", "shop", "network/fails")
	server.expect(server.event(7, "synchronize"), "success", notShown, "Not decided, because another estimate is missing", "The plan ended in an error")

	server.limit("100")
	server.push(7, "network", "shop")
	server.expect(server.event(7, "synchronize"), "failure", "", "Over budget", "USD 183.36")

	server.mu.Lock()
	defer server.mu.Unlock()
	for _, body := range server.stub.Comments {
		if strings.Contains(body.Body, "resource_changes") {
			t.Errorf("a comment holds the plan's JSON:\n%s", body.Body)
		}
	}
	if len(server.unknown) > 0 {
		t.Logf("requests the recorded GitHub has no answer to: %v", server.unknown)
	}
}

func start(t *testing.T) *atlantis {
	t.Helper()
	name := image
	if other := os.Getenv("COSTROID_E2E_ATLANTIS"); other != "" {
		name = other
	}
	if exec.Command("docker", "image", "inspect", name).Run() != nil {
		run(t, "docker", "pull", "-q", name)
	}
	t.Logf("the image is %s", strings.TrimSpace(run(t, "docker", "image", "inspect", "--format", "{{join .RepoDigests \" \"}} of {{.Created}}", name)))
	root := t.TempDir()
	server := &atlantis{work: filepath.Join(root, "work"), bare: filepath.Join(root, "git", scmtest.Repository+".git")}
	run(t, "git", "init", "-q", "--bare", "-b", "main", server.bare)
	run(t, "git", "init", "-q", "-b", "main", server.work)
	server.gitHub = newGitHub(t, filepath.Join(root, "git"))
	for _, project := range []string{"network", "queue", "shop"} {
		write(t, filepath.Join(server.work, project, "main.tf"), "")
	}
	server.git("add", ".")
	server.git("commit", "-q", "-m", "Start")
	server.git("push", "-q", server.bare, "main")
	server.stub.Branches["main"] = strings.TrimSpace(server.git("rev-parse", "main"))
	server.launch(name, root)
	return server
}

// launch starts the container with the recipe as it is, the binary built from
// this checkout, and a script as terraform.
func (a *atlantis) launch(name, root string) {
	t := a.t
	t.Helper()
	built := exec.Command("go", "build", "-o", filepath.Join(root, "costroid-built"), "../../cmd/costroid")
	built.Env = append(os.Environ(), "CGO_ENABLED=0")
	if output, err := built.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	// Each plan is priced in December 2026, so no figure follows the calendar.
	write(t, filepath.Join(root, "costroid"), `#!/bin/sh
[ "$1 $2 $3" != "infra estimate --plan" ] || set -- "$@" --at 2026-12-15T12:00:00Z
exec /usr/local/bin/costroid-built "$@"
`)
	write(t, filepath.Join(root, "terraform"), `#!/bin/sh
case "$1 $2" in
  "version "*) echo "Terraform v1.17.3" ;;
  "workspace show") echo default ;;
  "show -json") cat /recorded/plan.json ;;
  "plan "*)
    if [ -e fails ]; then
      echo "Error: no valid credential sources found" >&2
      exit 1
    fi
    while [ $# -gt 0 ]; do
      # Every plan has bytes of its own, as a real one does.
      [ "$1" != -out ] || { pwd; date +%s%N; } >"$2"
      shift
    done
    echo "Plan: 1 to add, 0 to change, 0 to destroy." ;;
esac
`)
	write(t, filepath.Join(root, "repos.yaml"), read(t, recipe))
	write(t, filepath.Join(root, "recorded", "plan.json"), read(t, plan))
	write(t, filepath.Join(root, "ca.pem"), string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: a.server.Certificate().Raw})))
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	a.address = free.Addr().String()
	free.Close()
	_, port, _ := net.SplitHostPort(a.address)
	host := strings.TrimPrefix(a.server.URL, "https://")
	// The allowlist names a repository by its host's name, with no port.
	hostName, _, _ := net.SplitHostPort(host)
	shared := []string{"--network", "host", "-v", filepath.Join(root, "ca.pem") + ":/etc/recorded-ca.pem:ro", "-e", "SSL_CERT_FILE=/etc/recorded-ca.pem"}
	probe := append(append([]string{"run", "--rm"}, shared...), "--entrypoint", "curl", name, "--silent", "--show-error", "--cacert", "/etc/recorded-ca.pem", a.server.URL)
	if output, err := exec.Command("docker", probe...).CombinedOutput(); err != nil {
		t.Fatalf("the container cannot reach the recorded GitHub on this machine: %v\n%sIn Docker Desktop, turn on Settings, Resources, Network, Enable host networking", err, output)
	}
	arguments := append([]string{"run", "-d"}, shared...)
	for from, to := range map[string]string{
		"costroid": "/usr/local/bin/costroid", "costroid-built": "/usr/local/bin/costroid-built", "terraform": "/usr/local/bin/terraform",
		"repos.yaml": "/etc/atlantis/repos.yaml", "recorded": "/recorded",
	} {
		arguments = append(arguments, "-v", filepath.Join(root, from)+":"+to+":ro")
	}
	arguments = append(arguments, "-v", estimatetest.Bundle(t)+":/prices:ro",
		"-e", "COSTROID_PRICES=/prices", "-e", "GIT_SSL_CAINFO=/etc/recorded-ca.pem", "-e", "ATLANTIS_PORT="+port,
		"-e", "ATLANTIS_GH_TOKEN="+a.stub.Token, "-e", "ATLANTIS_GH_WEBHOOK_SECRET="+secret,
		name, "server", "--gh-user="+account, "--gh-hostname="+host, "--repo-allowlist="+hostName+"/"+scmtest.Repository,
		"--atlantis-url=http://"+a.address, "--repo-config=/etc/atlantis/repos.yaml", "--tf-download=false", "--log-level=debug")
	a.container = strings.TrimSpace(run(t, "docker", arguments...))
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("the server's log:\n%s", run(t, "docker", "logs", a.container))
		}
		run(t, "docker", "rm", "-f", a.container)
	})
	for end := time.Now().Add(time.Minute); ; time.Sleep(500 * time.Millisecond) {
		response, err := http.Get("http://" + a.address + "/healthz")
		if err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return
			}
		}
		if time.Now().After(end) {
			t.Fatalf("the server does not answer: %v", err)
		}
	}
}

// limit is the budget the base branch sets, at the commit it is at.
func (a *atlantis) limit(amount string) {
	a.stub.FilesAt[a.stub.Branches["main"]] = map[string]string{"costroid.yml": "policy:\n  infrastructure_budget:\n    amount: " + amount + "\n    currency: USD\n  enforce: true\n"}
}

// push gives the pull request a new commit on top of main that changes the
// projects. A name with a slash is a file to add beside them. Between two
// events the server is idle, so the stub's own fields can change.
func (a *atlantis) push(number int, changes ...string) {
	a.t.Helper()
	at := pull{number: number, branch: fmt.Sprintf("change-%d", number)}
	a.git("checkout", "-q", "-B", at.branch, "main")
	for _, change := range changes {
		if !strings.Contains(change, "/") {
			change += "/main.tf"
		}
		write(a.t, filepath.Join(a.work, change), fmt.Sprintf("# %d\n", time.Now().UnixNano()))
		at.files = append(at.files, change)
	}
	a.git("add", ".")
	a.git("commit", "-q", "-m", "Change "+strings.Join(changes, ", "))
	at.head = strings.TrimSpace(a.git("rev-parse", "HEAD"))
	a.git("push", "-q", "-f", a.bare, at.branch)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pulls[number] = at
}

// turn makes the stub answer for the pull request, whose comments start empty
// when another's were there.
func (a *atlantis) turn(number int) pull {
	a.mu.Lock()
	defer a.mu.Unlock()
	at := a.pulls[number]
	if a.stub.HeadBranch != at.branch {
		a.stub.Comments = nil
	}
	a.stub.HeadBranch, a.stub.Head = at.branch, at.head
	a.statuses = nil
	return at
}

func (a *atlantis) event(number int, action string) pull {
	a.t.Helper()
	at := a.turn(number)
	a.send("pull_request", map[string]any{
		"action": action, "number": number, "pull_request": a.pull(at), "repository": a.repository(), "sender": map[string]string{"login": "octocat"},
	})
	return at
}

func (a *atlantis) comment(number int, text string) pull {
	a.t.Helper()
	at := a.turn(number)
	person := map[string]string{"login": "octocat"}
	a.send("issue_comment", map[string]any{
		"action": "created", "repository": a.repository(), "sender": person,
		"issue":   map[string]any{"number": number, "pull_request": map[string]string{"html_url": a.page(number)}},
		"comment": map[string]any{"id": 99, "body": text, "user": person},
	})
	return at
}

// send delivers a webhook, signed as GitHub signs one.
func (a *atlantis) send(kind string, event map[string]any) {
	a.t.Helper()
	body, err := json.Marshal(event)
	if err != nil {
		a.t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, "http://"+a.address+"/events", bytes.NewReader(body))
	if err != nil {
		a.t.Fatal(err)
	}
	signature := hmac.New(sha256.New, []byte(secret))
	signature.Write(body)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-GitHub-Event", kind)
	request.Header.Set("X-GitHub-Delivery", "recorded")
	request.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(signature.Sum(nil)))
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		a.t.Fatal(err)
	}
	defer response.Body.Close()
	if answer, _ := io.ReadAll(response.Body); response.StatusCode != http.StatusOK {
		a.t.Fatalf("the server answers the webhook with %d: %s", response.StatusCode, answer)
	}
}

// expect waits for the hook to end on the pull request's head, and holds its
// status and Costroid's one comment.
func (a *atlantis) expect(at pull, state, description string, says ...string) {
	t := a.t
	t.Helper()
	var ended status
	for end := time.Now().Add(patience); ; time.Sleep(200 * time.Millisecond) {
		a.mu.Lock()
		left := slices.Clone(a.statuses)
		a.mu.Unlock()
		if i := slices.IndexFunc(left, func(s status) bool {
			return s.Commit == at.head && s.Context == hookStatus && s.State != "pending"
		}); i >= 0 {
			ended = left[i]
			break
		}
		if time.Now().After(end) {
			t.Fatalf("no hook ended on pull request %d in %s. The statuses are %+v", at.number, patience, left)
		}
	}
	if ended.State != state || description != "" && ended.Description != description {
		t.Errorf("the hook's status is %+v, want %s %q", ended, state, description)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var ours []string
	for _, comment := range a.stub.Comments {
		if strings.Contains(comment.Body, marker) {
			ours = append(ours, comment.Body)
		}
	}
	if len(ours) != 1 {
		t.Fatalf("Costroid has %d comments on pull request %d", len(ours), at.number)
	}
	for _, words := range append(says, at.head[:7]) {
		if !strings.Contains(ours[0], words) {
			t.Errorf("no %q in\n%s", words, ours[0])
		}
	}
}

func (a *atlantis) git(arguments ...string) string {
	a.t.Helper()
	return run(a.t, "git", append([]string{"-C", a.work, "-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, arguments...)...)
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
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}
