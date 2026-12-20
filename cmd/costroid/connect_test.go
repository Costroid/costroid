package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testOwner       = "7204411"
	testNamespace   = "4410287"
	testGitLabProof = "eyJhbGciOiJSUzI1NiJ9.eyJuYW1lc3BhY2VfaWQiOiI0NDEwMjg3In0.Z2l0bGFiLXNpZ25hdHVyZQ"
	testAudience    = "https://app.costroid.com/tenants/" + testTenant
)

// connectNow is the clock connect reads in these tests.
var connectNow = time.Date(2026, 11, 8, 9, 0, 0, 0, time.UTC)

// connectStub answers as Costroid Platform and as GitHub's OIDC token
// endpoint, and keeps what each was sent.
type connectStub struct {
	server *httptest.Server
	// installations is the identity answer's list, as JSON.
	installations string
	// status and body are the answer to a proof. A 200 without a body echoes
	// an active binding of the path's installation. When refusals is set,
	// each of its answers is given to one proof, in order, before status.
	status int
	body   string
	// retryAfter is the Retry-After header of a refusal, when set.
	retryAfter string
	refusals   []string
	// waits are the pauses connect asked for.
	waits []time.Duration

	mu        sync.Mutex
	identity  int
	audiences []string
	proofs    []sentProof
	urls      []string
}

type sentProof struct {
	path, authorization, contentType string
	body                             []byte
}

func newConnectStub(t *testing.T) *connectStub {
	t.Helper()
	stub := &connectStub{installations: "[]", status: http.StatusOK}
	stub.server = httptest.NewTLSServer(http.HandlerFunc(stub.serve))
	t.Cleanup(stub.server.Close)
	return stub
}

func (s *connectStub) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.urls = append(s.urls, r.URL.String())
	installationsPath := integrationPath + "/installations/"
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/oidc":
		if r.Header.Get("Authorization") != "Bearer "+testRequestToken {
			http.Error(w, "", http.StatusUnauthorized)
			return
		}
		s.audiences = append(s.audiences, r.URL.Query().Get("audience"))
		w.Write([]byte(`{"value":"` + testRunToken + `"}`))
	case r.Method == http.MethodGet && r.URL.Path == integrationPath+"/identity":
		s.identity++
		if r.Header.Get("Authorization") != "Bearer "+testIntegrationToken {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":{"code":"AUTH_TOKEN_INVALID","message":"no"}}`))
			return
		}
		w.Write([]byte(`{"contract":{"version":"0.2","tag_set":"tags/v0.2","focus_row":"focus-row/v0.3"},` +
			`"tenant":{"id":"` + testTenant + `","name":"Example Inc","region":"eu"},` +
			`"account":{"id":"acct_01JEXAMPLE0001","role":"admin"},` +
			`"token":{"id":"tok_01JEXAMPLE0001","scopes":["identity:read","installations:write","rows:write"],"created_at":"2026-10-01T08:00:00Z","expires_at":"2027-01-01T08:00:00Z","last_used_at":null},` +
			`"installations":` + s.installations + `}`))
	case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, installationsPath):
		body, _ := io.ReadAll(r.Body)
		installation := strings.TrimPrefix(r.URL.Path, installationsPath)
		s.proofs = append(s.proofs, sentProof{path: installation, authorization: r.Header.Get("Authorization"), contentType: r.Header.Get("Content-Type"), body: body})
		if s.retryAfter != "" {
			w.Header().Set("Retry-After", s.retryAfter)
		}
		if len(s.refusals) > 0 {
			code := s.refusals[0]
			s.refusals = s.refusals[1:]
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte(`{"error":{"code":"` + code + `","message":"the platform's own words"}}`))
			return
		}
		w.WriteHeader(s.status)
		if s.status == http.StatusOK && s.body == "" {
			owner := installation[strings.Index(installation, ":")+1:]
			w.Write([]byte(`{"id":"` + installation + `","tenant_id":"` + testTenant + `","owner_id":"` + owner + `","status":"active","proof_kind":"ci_oidc","bound_at":"2026-11-08T08:59:58Z","proven_at":"2026-11-08T08:59:30Z","ended_at":null}`))
			return
		}
		w.Write([]byte(s.body))
	default:
		http.Error(w, "", http.StatusNotFound)
	}
}

// githubEnv is a scheduled GitHub Actions job with id-token: write, under the
// owner 7204411.
func (s *connectStub) githubEnv() map[string]string {
	return map[string]string{
		"GITHUB_ACTIONS":                 "true",
		"GITHUB_EVENT_NAME":              "schedule",
		"GITHUB_REPOSITORY_OWNER_ID":     testOwner,
		"ACTIONS_ID_TOKEN_REQUEST_URL":   s.server.URL + "/oidc?api-version=2.0",
		"ACTIONS_ID_TOKEN_REQUEST_TOKEN": testRequestToken,
		platformTokenVariable:            testIntegrationToken,
	}
}

// gitlabEnv is a GitLab.com job in namespace 4410287 whose id_tokens set the
// proof.
func gitlabEnv() map[string]string {
	return map[string]string{
		"GITLAB_CI":               "true",
		"CI_SERVER_HOST":          "gitlab.com",
		"CI_PROJECT_NAMESPACE_ID": testNamespace,
		proofVariable:             testGitLabProof,
		platformTokenVariable:     testIntegrationToken,
	}
}

func (s *connectStub) connect(t *testing.T, env map[string]string, extra ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	args := append([]string{"--platform-url", s.server.URL}, extra...)
	pause := func(_ context.Context, d time.Duration) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.waits = append(s.waits, d)
		return nil
	}
	code := connect(context.Background(), args, s.server.Client(), func(name string) string { return env[name] }, connectClock{now: func() time.Time { return connectNow }, wait: pause}, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// activeInstallation is an identity list holding one active binding proven at
// the time given.
func activeInstallation(id string, provenAt time.Time) string {
	return `[{"id":"` + id + `","tenant_id":"` + testTenant + `","owner_id":"` + id[strings.Index(id, ":")+1:] +
		`","status":"active","proof_kind":"ci_oidc","bound_at":"2026-10-01T08:02:11Z","proven_at":"` + provenAt.Format(time.RFC3339) + `","ended_at":null}]`
}

func TestConnectSendsOneProof(t *testing.T) {
	cases := []struct {
		name, installations, installation, proof string
		gitlab                                   bool
		audiences                                []string
	}{
		{name: "a GitHub owner with no binding", installations: "[]", installation: "github-owner:" + testOwner, proof: testRunToken, audiences: []string{testAudience}},
		{name: "a GitHub binding proven 20 hours ago", installations: activeInstallation("github-owner:"+testOwner, connectNow.Add(-20*time.Hour)), installation: "github-owner:" + testOwner, proof: testRunToken, audiences: []string{testAudience}},
		{name: "a displaced GitHub binding", installations: `[{"id":"github-owner:` + testOwner + `","tenant_id":"` + testTenant + `","owner_id":"` + testOwner + `","status":"displaced","proof_kind":"ci_oidc","bound_at":"2026-10-01T08:02:11Z","proven_at":"2026-11-08T08:00:00Z","ended_at":"2026-11-08T08:30:00Z"}]`, installation: "github-owner:" + testOwner, proof: testRunToken, audiences: []string{testAudience}},
		{name: "a GitLab namespace", installations: "[]", installation: "gitlab-namespace:" + testNamespace, proof: testGitLabProof, gitlab: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := newConnectStub(t)
			stub.installations = tc.installations
			env := stub.githubEnv()
			if tc.gitlab {
				env = gitlabEnv()
			}
			code, stdout, stderr := stub.connect(t, env)
			if code != 0 || len(stub.proofs) != 1 {
				t.Fatalf("exit %d, %d proofs: %s", code, len(stub.proofs), stderr)
			}
			sent := stub.proofs[0]
			if sent.path != tc.installation {
				t.Errorf("the proof went to /installations/%s, want %s", sent.path, tc.installation)
			}
			if sent.authorization != "Bearer "+testIntegrationToken || sent.contentType != "application/json" {
				t.Errorf("Authorization %q, Content-Type %q", sent.authorization, sent.contentType)
			}
			if want := `{"proof":"` + tc.proof + `"}`; string(sent.body) != want {
				t.Errorf("body %s, want %s", sent.body, want)
			}
			if strings.Join(stub.audiences, ",") != strings.Join(tc.audiences, ",") {
				t.Errorf("the OIDC token was asked for audiences %q, want %q", stub.audiences, tc.audiences)
			}
			want := "costroid: " + tc.installation + " is bound to tenant " + testTenant + ", proven at 2026-11-08T08:59:30Z\n"
			if stderr != want || stdout != "" {
				t.Errorf("stdout %q, stderr %q, want stderr %q", stdout, stderr, want)
			}
		})
	}
}

func TestConnectSkipsWhenBound(t *testing.T) {
	provenAt := connectNow.Add(-20*time.Hour + time.Second)
	noIDToken := func(*connectStub) map[string]string {
		return map[string]string{"GITHUB_ACTIONS": "true", "GITHUB_REPOSITORY_OWNER_ID": testOwner, platformTokenVariable: testIntegrationToken}
	}
	gitlab := func(*connectStub) map[string]string { return gitlabEnv() }
	outsideCI := func(*connectStub) map[string]string {
		return map[string]string{platformTokenVariable: testIntegrationToken}
	}
	cases := []struct {
		name         string
		env          func(*connectStub) map[string]string
		installation string
		args         []string
	}{
		{name: "a GitHub job", env: (*connectStub).githubEnv, installation: "github-owner:" + testOwner},
		{name: "a GitHub job with no id-token permission", env: noIDToken, installation: "github-owner:" + testOwner},
		{name: "a GitLab job", env: gitlab, installation: "gitlab-namespace:" + testNamespace},
		{name: "outside CI", env: outsideCI, installation: "github-owner:" + testOwner, args: []string{"--installation-id", "github-owner:" + testOwner}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := newConnectStub(t)
			stub.installations = activeInstallation(tc.installation, provenAt)
			code, stdout, stderr := stub.connect(t, tc.env(stub), tc.args...)
			if code != 0 || stdout != "" {
				t.Fatalf("exit %d, stdout %q: %s", code, stdout, stderr)
			}
			if len(stub.proofs) != 0 || len(stub.audiences) != 0 || stub.identity != 1 {
				t.Errorf("%d proofs, %d OIDC requests and %d identity requests, want 0, 0 and 1", len(stub.proofs), len(stub.audiences), stub.identity)
			}
			want := "costroid: " + tc.installation + " is bound to tenant " + testTenant + ", proven at " + provenAt.Format(time.RFC3339) + ", so no proof was sent\n"
			if stderr != want {
				t.Errorf("stderr %q, want %q", stderr, want)
			}
		})
	}
}

// refuseProof is the platform's refusal of a proof, with a message that the
// command must not print.
func refuseProof(t *testing.T, status int, code string) *connectStub {
	t.Helper()
	stub := newConnectStub(t)
	stub.status = status
	stub.body = `{"error":{"code":"` + code + `","message":"the platform's own words"}}`
	return stub
}

func TestConnectNamesUnprotectedRun(t *testing.T) {
	for name, env := range map[string]func(*connectStub) map[string]string{
		"GitHub": (*connectStub).githubEnv,
		"GitLab": func(*connectStub) map[string]string { return gitlabEnv() },
	} {
		t.Run(name, func(t *testing.T) {
			stub := refuseProof(t, http.StatusForbidden, "INSTALLATION_PROOF_UNPROTECTED_RUN")
			code, stdout, stderr := stub.connect(t, env(stub))
			installation := "github-owner:" + testOwner
			if name == "GitLab" {
				installation = "gitlab-namespace:" + testNamespace
			}
			want := "costroid: Costroid Platform refused the proof for " + installation + ": 403 INSTALLATION_PROOF_UNPROTECTED_RUN. " +
				"Run costroid connect from a scheduled job, or protect the default branch and run it on a push there.\n"
			if code != exitRejected || stdout != "" || stderr != want {
				t.Errorf("exit %d, stdout %q, stderr %q, want stderr %q", code, stdout, stderr, want)
			}
		})
	}
}

func TestConnectNamesBoundElsewhere(t *testing.T) {
	stub := refuseProof(t, http.StatusConflict, "INSTALLATION_BOUND_ELSEWHERE")
	code, stdout, stderr := stub.connect(t, stub.githubEnv())
	want := "costroid: Costroid Platform refused the proof for github-owner:" + testOwner + ": 409 INSTALLATION_BOUND_ELSEWHERE. " +
		"Another tenant holds this owner, and this proof does not outrank its binding, as https://docs.costroid.com/connect explains.\n"
	if code != exitRejected || stdout != "" || stderr != want {
		t.Errorf("exit %d, stdout %q, stderr %q, want stderr %q", code, stdout, stderr, want)
	}
}

// TestConnectNamesEveryRefusal gives each code of the contract its own
// sentence, so no refusal falls through to the generic line.
func TestConnectNamesEveryRefusal(t *testing.T) {
	generic := refusalSentence("", binding{})
	seen := map[string]string{}
	for _, code := range []string{
		"INSTALLATION_PROOF_MISSING", "INSTALLATION_PROOF_ISSUER_UNTRUSTED", "INSTALLATION_PROOF_SIGNATURE_INVALID",
		"INSTALLATION_PROOF_AUDIENCE_MISMATCH", "INSTALLATION_PROOF_EXPIRED", "INSTALLATION_PROOF_CLAIMS_INVALID",
		"INSTALLATION_PROOF_UNPROTECTED_RUN", "INSTALLATION_PROOF_SUBJECT_MISMATCH", "INSTALLATION_BOUND_ELSEWHERE",
		"INSTALLATION_PROOF_KEYS_UNAVAILABLE", "AUTH_TOKEN_INVALID", "AUTH_TOKEN_SCOPE",
	} {
		sentence := refusalSentence(code, binding{installation: "github-owner:" + testOwner, tenant: testTenant})
		if sentence == generic {
			t.Errorf("%s gets the generic sentence", code)
		}
		if strings.Contains(sentence, ". ") || strings.Contains(sentence, ": ") || !strings.HasSuffix(sentence, ".") {
			t.Errorf("%s: %q is not one sentence", code, sentence)
		}
		seen[code] = sentence
	}
	if want := "set the ID token's aud to " + testAudience + "."; !strings.HasSuffix(seen["INSTALLATION_PROOF_AUDIENCE_MISMATCH"], want) {
		t.Errorf("the audience refusal says %q, want it to end %q", seen["INSTALLATION_PROOF_AUDIENCE_MISMATCH"], want)
	}
}

func TestConnectRefusesAnInstallationTheJobCannotProve(t *testing.T) {
	stub := newConnectStub(t)
	for _, tc := range []struct {
		name string
		env  map[string]string
		args []string
		code int
		want string
	}{
		{"another owner on GitHub", stub.githubEnv(), []string{"--installation-id", "github-owner:1"}, exitFailure, "costroid: --installation-id is github-owner:1, and this job runs under github-owner:" + testOwner + ": a job proves only its own owner\n" + seeTroubleshooting},
		{"an App installation", stub.githubEnv(), []string{"--installation-id", "github:58120394"}, exitUsage, "costroid: --installation-id must be github-owner:<id> or gitlab-namespace:<id>, the ids a CI job proves\n" + seeUsage("connect")},
		{"no id outside CI", map[string]string{platformTokenVariable: testIntegrationToken}, nil, exitFailure, "costroid: outside GitHub Actions and GitLab CI, connect needs --installation-id, and only reads whether it is bound\n" + seeTroubleshooting},
		{"a name for the owner", map[string]string{"GITHUB_ACTIONS": "true", "GITHUB_REPOSITORY_OWNER_ID": "example"}, nil, exitFailure, "costroid: GITHUB_REPOSITORY_OWNER_ID is \"example\", not an owner's number\n" + seeTroubleshooting},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := stub.connect(t, tc.env, tc.args...)
			if code != tc.code || stdout != "" || stderr != tc.want {
				t.Errorf("exit %d, stdout %q, stderr %q, want %q", code, stdout, stderr, tc.want)
			}
		})
	}
	if stub.identity != 0 || len(stub.proofs) != 0 {
		t.Errorf("%d identity requests and %d proofs, want none", stub.identity, len(stub.proofs))
	}
}

func TestConnectOutsideCINamesTheJobThatCanProve(t *testing.T) {
	stub := newConnectStub(t)
	code, stdout, stderr := stub.connect(t, map[string]string{platformTokenVariable: testIntegrationToken}, "--installation-id", "github-owner:"+testOwner)
	want := "costroid: github-owner:" + testOwner + " has no binding to tenant " + testTenant + " proven in the last 20 hours, and outside GitHub Actions and GitLab CI no proof exists: run connect in a scheduled job\n" + seeTroubleshooting
	if code != exitFailure || stdout != "" || stderr != want || len(stub.proofs) != 0 {
		t.Errorf("exit %d, %d proofs, stdout %q, stderr %q", code, len(stub.proofs), stdout, stderr)
	}
}

func TestConnectGitLabNamesTheAudienceItNeeds(t *testing.T) {
	stub := newConnectStub(t)
	env := gitlabEnv()
	delete(env, proofVariable)
	code, _, stderr := stub.connect(t, env)
	want := "costroid: COSTROID_PLATFORM_PROOF is empty, so this job has no proof: give the job an ID token of that name with aud " + testAudience + "\n" + seeTroubleshooting
	if code != exitFailure || stderr != want || len(stub.proofs) != 0 {
		t.Errorf("exit %d, %d proofs, stderr %q, want %q", code, len(stub.proofs), stderr, want)
	}
}

// TestConnectRefusesSelfManagedGitLab stops a GitLab job that is not on
// gitlab.com before it asks the platform anything. Only gitlab.com's
// namespace ids are unique, so only they bind.
func TestConnectRefusesSelfManagedGitLab(t *testing.T) {
	for _, host := range []string{"gitlab.example.com", "", "GitLab.com", "gitlab.com.example.net"} {
		t.Run(host, func(t *testing.T) {
			stub := newConnectStub(t)
			env := gitlabEnv()
			env["CI_SERVER_HOST"] = host
			code, stdout, stderr := stub.connect(t, env)
			want := "costroid: CI_SERVER_HOST is \"" + host + "\", and Costroid Platform binds a GitLab namespace only on gitlab.com, because a self-managed instance's namespace ids are not unique\n" + seeTroubleshooting
			if code != exitFailure || stdout != "" || stderr != want {
				t.Errorf("exit %d, stdout %q, stderr %q, want stderr %q", code, stdout, stderr, want)
			}
			if stub.identity != 0 || len(stub.proofs) != 0 {
				t.Errorf("%d identity requests and %d proofs, want none", stub.identity, len(stub.proofs))
			}
		})
	}
}

// keysRetry is a refusal for unreadable keys and what connect does with it.
type keysRetry struct {
	name, retryAfter string
	refusals         []string
	gitlab           bool
	// wait is the pause before the retry, zero when there is none. atOnce is
	// a retry with no pause.
	wait   time.Duration
	atOnce bool
	code   int
}

const keysUnavailableCode = "INSTALLATION_PROOF_KEYS_UNAVAILABLE"

// checkKeysRetry runs connect against refusals for unreadable keys and holds
// the proofs it sends, the pause it asks the clock for and what it prints.
func checkKeysRetry(t *testing.T, tc keysRetry) {
	t.Helper()
	stub := newConnectStub(t)
	stub.retryAfter, stub.refusals = tc.retryAfter, tc.refusals
	env, installation, proof := stub.githubEnv(), "github-owner:"+testOwner, testRunToken
	if tc.gitlab {
		env, installation, proof = gitlabEnv(), "gitlab-namespace:"+testNamespace, testGitLabProof
	}
	code, stdout, stderr := stub.connect(t, env)
	if code != tc.code {
		t.Fatalf("exit %d, want %d: %s", code, tc.code, stderr)
	}
	sends, want, waits := 1, "", []time.Duration(nil)
	if tc.wait > 0 {
		waits = []time.Duration{tc.wait}
	}
	if tc.wait > 0 || tc.atOnce {
		sends = 2
		want = fmt.Sprintf("costroid: Costroid Platform could not read the CI system's keys, so connect sends the proof again in %d s\n", int(tc.wait.Seconds()))
	}
	if len(stub.proofs) != sends {
		t.Fatalf("%d proofs, want %d", len(stub.proofs), sends)
	}
	for _, sent := range stub.proofs {
		if string(sent.body) != `{"proof":"`+proof+`"}` {
			t.Errorf("a proof's body is %s, want the same proof each time", sent.body)
		}
	}
	if len(stub.audiences) > 1 {
		t.Errorf("the OIDC token was asked %d times, want once", len(stub.audiences))
	}
	if !slices.Equal(stub.waits, waits) {
		t.Errorf("waits %v, want %v", stub.waits, waits)
	}
	if tc.code == exitRejected {
		want += "costroid: Costroid Platform refused the proof for " + installation + ": 503 " + keysUnavailableCode + ". The platform could not read the CI system's keys, so run the job again.\n"
	} else {
		want += "costroid: " + installation + " is bound to tenant " + testTenant + ", proven at 2026-11-08T08:59:30Z\n"
	}
	if stdout != "" {
		t.Errorf("stdout %q", stdout)
	}
	if stderr != want {
		t.Errorf("stderr %q, want %q", stderr, want)
	}
}

// TestConnectRetriesOnceWhenKeysAreUnavailable sends the same proof a second
// time after the platform's Retry-After, when that is 120 seconds or less,
// and never a third time. Past 120 seconds it stops with the refusal's
// sentence.
func TestConnectRetriesOnceWhenKeysAreUnavailable(t *testing.T) {
	keys := keysUnavailableCode
	for _, tc := range []keysRetry{
		{name: "bound on the retry", retryAfter: "5", refusals: []string{keys}, wait: 5 * time.Second},
		{name: "a GitLab job bound on the retry", retryAfter: "1", refusals: []string{keys}, gitlab: true, wait: time.Second},
		{name: "the platform's 60 seconds", retryAfter: "60", refusals: []string{keys}, wait: 60 * time.Second},
		{name: "120 seconds", retryAfter: "120", refusals: []string{keys}, wait: 120 * time.Second},
		{name: "past 120 seconds", retryAfter: "121", refusals: []string{keys}, code: exitRejected},
		{name: "seconds past any whole number", retryAfter: "99999999999999999999", refusals: []string{keys}, code: exitRejected},
		{name: "refused again", retryAfter: "2", refusals: []string{keys, keys, keys}, wait: 2 * time.Second, code: exitRejected},
	} {
		t.Run(tc.name, func(t *testing.T) { checkKeysRetry(t, tc) })
	}
}

// TestConnectRetriesAtOnceOnZero sends the same proof a second time at once
// when the refusal for unreadable keys names a Retry-After of 0 seconds. It
// asks the clock for no pause, and never sends a third time.
func TestConnectRetriesAtOnceOnZero(t *testing.T) {
	keys := keysUnavailableCode
	for _, tc := range []keysRetry{
		{name: "bound on the retry", retryAfter: "0", refusals: []string{keys}, atOnce: true},
		{name: "a GitLab job bound on the retry", retryAfter: "0", refusals: []string{keys}, gitlab: true, atOnce: true},
		{name: "0 written twice", retryAfter: "00", refusals: []string{keys}, atOnce: true},
		{name: "refused again", retryAfter: "0", refusals: []string{keys, keys, keys}, atOnce: true, code: exitRejected},
	} {
		t.Run(tc.name, func(t *testing.T) { checkKeysRetry(t, tc) })
	}
}

// TestConnectWaitsSixtySecondsWithoutRetryAfter sends the proof once more
// after 60 seconds, the platform's own figure, when the refusal for
// unreadable keys names no Retry-After in whole seconds. The clock is the
// stub's, so the test never sleeps.
func TestConnectWaitsSixtySecondsWithoutRetryAfter(t *testing.T) {
	keys := keysUnavailableCode
	for _, tc := range []keysRetry{
		{name: "no Retry-After", refusals: []string{keys}, wait: 60 * time.Second},
		{name: "a GitLab job with no Retry-After", refusals: []string{keys}, gitlab: true, wait: 60 * time.Second},
		{name: "an HTTP date", retryAfter: "Sun, 08 Nov 2026 09:01:00 GMT", refusals: []string{keys}, wait: 60 * time.Second},
		{name: "a word", retryAfter: "soon", refusals: []string{keys}, wait: 60 * time.Second},
		{name: "a fraction", retryAfter: "1.5", refusals: []string{keys}, wait: 60 * time.Second},
		{name: "a negative number", retryAfter: "-5", refusals: []string{keys}, wait: 60 * time.Second},
		{name: "refused again", refusals: []string{keys, keys, keys}, wait: 60 * time.Second, code: exitRejected},
	} {
		t.Run(tc.name, func(t *testing.T) { checkKeysRetry(t, tc) })
	}
}

// appEntry is an identity entry for a binding made through the GitHub App,
// as integration/v0.2's Installation.app-attestation.json states one.
func appEntry(owner, status string, provenAt time.Time) string {
	return `{"id":"github:58120394","tenant_id":"` + testTenant + `","owner_id":"` + owner + `","status":"` + status +
		`","proof_kind":"app_attestation","bound_at":"2026-08-01T08:02:11Z","proven_at":"` + provenAt.Format(time.RFC3339) + `","ended_at":null}`
}

// TestConnectProvesTheOwnerBesideAnAppBinding sends the job's proof for
// github-owner:, which the recipes export under, whatever App binding the
// tenant holds of the same owner. Only that exact binding, active and proven
// in the last 20 hours, saves the proof. doctor states the github-owner:
// binding as it stands, and the App binding on a line of its own.
func TestConnectProvesTheOwnerBesideAnAppBinding(t *testing.T) {
	appProven := connectNow.Add(-90 * 24 * time.Hour)
	app := appEntry(testOwner, "active", appProven)
	owner := "github-owner:" + testOwner
	fresh := connectNow.Add(-time.Hour)
	entries := func(list ...string) string { return "[" + strings.Join(list, ",") + "]" }
	inner := func(list string) string { return strings.TrimSuffix(strings.TrimPrefix(list, "["), "]") }
	for _, tc := range []struct {
		name, installations string
		proofs              int
	}{
		{name: "the App alone", installations: entries(app), proofs: 1},
		{name: "the App beside a stale proof", installations: entries(inner(activeInstallation(owner, connectNow.Add(-8*24*time.Hour))), app), proofs: 1},
		{name: "the App beside a proof older than 20 hours", installations: entries(inner(activeInstallation(owner, connectNow.Add(-21*time.Hour))), app), proofs: 1},
		{name: "the App beside a fresh proof", installations: entries(inner(activeInstallation(owner, fresh)), app), proofs: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := newConnectStub(t)
			stub.installations = tc.installations
			code, stdout, stderr := stub.connect(t, stub.githubEnv())
			if code != 0 || stdout != "" {
				t.Fatalf("exit %d, stdout %q: %s", code, stdout, stderr)
			}
			if len(stub.proofs) != tc.proofs {
				t.Fatalf("%d proofs, want %d", len(stub.proofs), tc.proofs)
			}
			want := "costroid: " + owner + " is bound to tenant " + testTenant + ", proven at 2026-11-08T08:59:30Z\n"
			if tc.proofs == 0 {
				want = "costroid: " + owner + " is bound to tenant " + testTenant + ", proven at " + fresh.Format(time.RFC3339) + ", so no proof was sent\n"
			} else if stub.proofs[0].path != owner {
				t.Errorf("the proof went to /installations/%s, want %s", stub.proofs[0].path, owner)
			}
			if stderr != want {
				t.Errorf("stderr %q, want %q", stderr, want)
			}
		})
	}

	stub := newConnectStub(t)
	stub.installations = entries(app)
	env := map[string]string{platformTokenVariable: testIntegrationToken}
	if code, _, stderr := stub.connect(t, env, "--installation-id", owner); code != exitFailure || !strings.HasPrefix(stderr, "costroid: "+owner+" has no binding to tenant ") {
		t.Errorf("outside CI beside an App binding: exit %d, stderr %q", code, stderr)
	}

	appLine := "ok: tenant " + testTenant + " also holds owner " + testOwner + " through the GitHub App installation github:58120394, proven at " + appProven.Format(time.RFC3339)
	for _, tc := range []struct {
		name, installations, owned string
		app                        bool
	}{
		{"the App alone", entries(app), "warn: tenant " + testTenant + " holds no binding of " + owner + ", so Costroid Platform refuses its rows with INSTALLATION_NOT_BOUND", true},
		{"the App beside a stale proof", entries(inner(activeInstallation(owner, connectNow.Add(-8*24*time.Hour))), app), "warn: " + owner + " is bound to tenant " + testTenant + ", last proven at 2026-10-31T09:00:00Z, more than 7 days ago", true},
		{"a revoked App", entries(appEntry(testOwner, "revoked", appProven)), "warn: tenant " + testTenant + " holds no binding of " + owner, false},
		{"the App of another owner", entries(appEntry("1", "active", appProven)), "warn: tenant " + testTenant + " holds no binding of " + owner, false},
	} {
		t.Run("doctor reads "+tc.name, func(t *testing.T) {
			stub := newDoctorPlatform(t)
			stub.installations = tc.installations
			root := doctorRepository(t, map[string]string{".github/workflows/costroid.yml": pinnedRecipe(t, "github-claude-code.yml", "claude")})
			_, stdout, stderr := runDoctor(t, root, stub.platformHost("ANTHROPIC_API_KEY\nCOSTROID_PLATFORM_TOKEN\n"))
			if lineWith(stdout, tc.owned) == "" {
				t.Errorf("no line starts %q:\n%s%s", tc.owned, stdout, stderr)
			}
			if got := lineWith(stdout, appLine) == appLine; got != tc.app {
				t.Errorf("the App line is there: %v, want %v:\n%s", got, tc.app, stdout)
			}
		})
	}
}

// secretsIn are the values no line of connect may hold: the integration
// token, GitHub's request token, and both proofs.
var secretsIn = []string{testIntegrationToken, testRequestToken, testRunToken, testGitLabProof, "the platform's own words"}

func TestConnectNeverPrintsTheToken(t *testing.T) {
	type scenario struct {
		name   string
		gitlab bool
		setup  func(*connectStub, map[string]string)
	}
	scenarios := []scenario{
		{name: "bound by this proof"},
		{name: "bound already", setup: func(s *connectStub, _ map[string]string) {
			s.installations = activeInstallation("github-owner:"+testOwner, connectNow.Add(-time.Hour))
		}},
		{name: "a GitLab binding", gitlab: true},
		{name: "a GitLab proof that is not an ID token", gitlab: true, setup: func(_ *connectStub, env map[string]string) {
			env[proofVariable] = strings.ReplaceAll(testGitLabProof, ".", "")
		}},
		{name: "an answer that echoes the proof", setup: func(s *connectStub, _ map[string]string) {
			s.body = `{"id":"` + testRunToken + `","proof":"` + testRunToken + `"}`
		}},
		{name: "a refusal that echoes the proof", setup: func(s *connectStub, _ map[string]string) {
			s.status, s.body = http.StatusForbidden, `{"error":{"code":"`+testRunToken+`","message":"`+testRunToken+`"}}`
		}},
		{name: "an unknown integration token", setup: func(_ *connectStub, env map[string]string) {
			env[platformTokenVariable] = "costroid_it_" + strings.Repeat("Z", 43)
		}},
		{name: "a token of another kind", setup: func(_ *connectStub, env map[string]string) {
			env[platformTokenVariable] = "sk-ant-" + testIntegrationToken
		}},
		{name: "GitHub refusing the OIDC request", setup: func(_ *connectStub, env map[string]string) {
			env["ACTIONS_ID_TOKEN_REQUEST_TOKEN"] = testRequestToken + "-wrong"
		}},
	}
	for _, code := range []string{"INSTALLATION_PROOF_UNPROTECTED_RUN", "INSTALLATION_BOUND_ELSEWHERE", "INSTALLATION_PROOF_AUDIENCE_MISMATCH", "INSTALLATION_PROOF_KEYS_UNAVAILABLE", "QUOTA_SOMETHING_NEW"} {
		scenarios = append(scenarios, scenario{name: code, setup: func(s *connectStub, _ map[string]string) {
			s.status, s.body = http.StatusForbidden, `{"error":{"code":"`+code+`","message":"the platform's own words"}}`
		}})
	}
	for _, tc := range scenarios {
		t.Run(tc.name, func(t *testing.T) {
			stub := newConnectStub(t)
			env := stub.githubEnv()
			if tc.gitlab {
				env = gitlabEnv()
			}
			if tc.setup != nil {
				tc.setup(stub, env)
			}
			_, stdout, stderr := stub.connect(t, env)
			if stdout+stderr == "" {
				t.Fatal("connect printed nothing")
			}
			for _, secret := range append(secretsIn, env[platformTokenVariable], env[proofVariable]) {
				if secret != "" && strings.Contains(stdout+stderr, secret) {
					t.Errorf("the output holds %q:\n%s%s", secret, stdout, stderr)
				}
			}
			for _, address := range stub.urls {
				for _, secret := range []string{testIntegrationToken, testRunToken, testGitLabProof} {
					if strings.Contains(address, secret) {
						t.Errorf("a request's URL holds a token: %s", address)
					}
				}
			}
		})
	}
}

// TestConnectDocsMatchTheCommand holds docs/connect.md's commands to the
// flags connect parses, and its GitLab job to the variable and the audience
// connect reads.
func TestConnectDocsMatchTheCommand(t *testing.T) {
	page := readFile(t, "../../docs/connect.md")
	commands := regexp.MustCompile(`(?m)^[\s-]*costroid connect( [^\n]*)?$`).FindAllStringSubmatch(page, -1)
	if len(commands) == 0 {
		t.Fatal("docs/connect.md runs no costroid connect")
	}
	for _, command := range commands {
		if _, err := parseConnect(strings.Fields(command[1]), io.Discard, io.Discard); err != nil {
			t.Errorf("docs/connect.md runs %q, which connect refuses: %v", strings.TrimSpace(command[0]), err)
		}
	}
	for _, want := range []string{
		"    " + proofVariable + ":\n      aud: " + proofAudience,
		"GITHUB_REPOSITORY_OWNER_ID", "CI_PROJECT_NAMESPACE_ID", "id-token: write", "identity:read", "installations:write", "rows:write",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("docs/connect.md does not hold %q", want)
		}
	}
}

// integrationContractPath is integration/v0.2's openapi.json of
// Costroid/costroid-schemas at 6f6ed69, copied.
var integrationContractPath = filepath.Join("testdata", "integration-v0.2.openapi.json")

// contractCode is a code integration/v0.2 writes as "CODE: what it means".
var contractCode = regexp.MustCompile(`\b([A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+):`)

// connectContractCodes reads from integration/v0.2 every refusal code of
// connect's two requests, GET /identity and PUT /installations/{installation_id},
// with the status that answers it. A response names its codes in its
// description and its examples, and a $ref response is read where it points.
func connectContractCodes(t *testing.T) map[string]int {
	t.Helper()
	type response struct {
		Ref         string `json:"$ref"`
		Description string `json:"description"`
		Content     map[string]struct {
			Examples map[string]json.RawMessage `json:"examples"`
		} `json:"content"`
	}
	var contract struct {
		Paths      map[string]map[string]json.RawMessage `json:"paths"`
		Components struct {
			Responses map[string]response `json:"responses"`
		} `json:"components"`
	}
	if err := json.Unmarshal([]byte(readFile(t, integrationContractPath)), &contract); err != nil {
		t.Fatal(err)
	}
	codes := map[string]int{}
	for _, operation := range [][2]string{{"/identity", "get"}, {"/installations/{installation_id}", "put"}} {
		var answers struct {
			Responses map[string]response `json:"responses"`
		}
		if err := json.Unmarshal(contract.Paths[operation[0]][operation[1]], &answers); err != nil || len(answers.Responses) == 0 {
			t.Fatalf("integration/v0.2 has no %s %s: %v", operation[1], operation[0], err)
		}
		for status, answer := range answers.Responses {
			if name, ok := strings.CutPrefix(answer.Ref, "#/components/responses/"); ok {
				answer = contract.Components.Responses[name]
			}
			named := []string{}
			for _, match := range contractCode.FindAllStringSubmatch(answer.Description, -1) {
				named = append(named, match[1])
			}
			for _, content := range answer.Content {
				for example := range content.Examples {
					if refusalCodePattern.MatchString(example) {
						named = append(named, example)
					}
				}
			}
			number, err := strconv.Atoi(status)
			if err != nil {
				t.Fatalf("%s %s answers %q, not a status", operation[1], operation[0], status)
			}
			for _, code := range named {
				if held, seen := codes[code]; seen && held != number {
					t.Fatalf("integration/v0.2 answers %s with %d and %d", code, held, number)
				}
				codes[code] = number
			}
		}
	}
	return codes
}

// TestConnectPrintsOnlyContractCodes holds every code connect gives a
// sentence, and the one it retries on, to the refusals integration/v0.2 lists
// for its two requests, and gives each of those its own sentence. A refusal
// the contract lists prints the contract's code word for word.
func TestConnectPrintsOnlyContractCodes(t *testing.T) {
	contract := connectContractCodes(t)
	if len(contract) < 2 {
		t.Fatalf("integration/v0.2 lists %d refusals of connect's requests: %v", len(contract), contract)
	}
	printed := slices.Sorted(maps.Keys(refusalSentences))
	if !slices.Contains(printed, keysUnavailable) {
		printed = append(printed, keysUnavailable)
	}
	for _, code := range printed {
		if _, listed := contract[code]; !listed {
			t.Errorf("connect names %s, which integration/v0.2 does not list for GET /identity or PUT /installations/{installation_id}", code)
		}
	}
	installation := "github-owner:" + testOwner
	named := binding{installation: installation, tenant: testTenant}
	for _, code := range slices.Sorted(maps.Keys(contract)) {
		t.Run(code, func(t *testing.T) {
			says, ok := refusalSentences[code]
			if !ok {
				t.Fatalf("integration/v0.2 lists %s, and connect gives it no sentence", code)
			}
			status := contract[code]
			stub := refuseProof(t, status, code)
			exit, stdout, stderr := stub.connect(t, stub.githubEnv())
			want := fmt.Sprintf("costroid: Costroid Platform refused the proof for %s: %d %s. %s\n", installation, status, code, says(named))
			if exit != exitRejected || stdout != "" || !strings.HasSuffix(stderr, want) {
				t.Errorf("exit %d, stdout %q, stderr %q, want it to end %q", exit, stdout, stderr, want)
			}
		})
	}
	t.Run("the identity request", func(t *testing.T) {
		stub := newConnectStub(t)
		env := stub.githubEnv()
		env[platformTokenVariable] = "costroid_it_" + strings.Repeat("Z", 43)
		exit, _, stderr := stub.connect(t, env)
		want := "costroid: Costroid Platform refused the identity request: 401 AUTH_TOKEN_INVALID. " + refusalSentence("AUTH_TOKEN_INVALID", binding{}) + "\n"
		if exit != exitRejected || stderr != want || contract["AUTH_TOKEN_INVALID"] != http.StatusUnauthorized {
			t.Errorf("exit %d, stderr %q, want %q", exit, stderr, want)
		}
	})
}

// The help names the one http origin connect takes, as export's help does,
// and connect takes that origin and no other http one.
func TestConnectHelpNamesTheHTTPOriginItTakes(t *testing.T) {
	entry, ok := lookup("connect")
	if !ok {
		t.Fatal("connect is no command")
	}
	page := strings.Join(strings.Fields(entry.help), " ")
	if want := "An http origin on a loopback address, such as http://127.0.0.1:8787, is taken too"; !strings.Contains(page, want) {
		t.Errorf("the help does not say %q:\n%s", want, entry.help)
	}
	if origin, err := platformOrigin("http://127.0.0.1:8787"); err != nil || origin != "http://127.0.0.1:8787" {
		t.Errorf("the origin the help names: %q, %v", origin, err)
	}
	for _, address := range []string{"http://app.costroid.com", "http://localhost:8787"} {
		if _, err := platformOrigin(address); err == nil {
			t.Errorf("%s was taken", address)
		}
	}
}
