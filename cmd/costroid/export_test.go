package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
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
	testIntegrationToken = "costroid_it_" + "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789-_AbCdE"
	testRunToken         = "eyJhbGciOiJSUzI1NiJ9.eyJydW5faWQiOiIxNjg3MzQwOTkyMSJ9.c2lnbmF0dXJl"
	testRequestToken     = "request-token"
	testTenant           = "org_01JEXAMPLE0001"
	testInstallation     = "github-owner:7204411"
	// testRun and testRepository are the run and repository the example
	// rows name.
	testRun        = "16873409921"
	testRepository = "example/widgets"
)

// testPace asks for a verdict at once and gives up after 5 s, so no test
// waits as a CI job would.
var testPace = verdictPace{interval: time.Millisecond, limit: 5 * time.Second}

// exampleRows and exampleCSV are focus-row/v0.14's examples, and earlierRows
// and earlierCSV the same rows as an earlier release wrote them, which the
// focus package's tests hold to the schemas' copies.
var (
	exampleRows = filepath.Join("..", "..", "internal", "focus", "testdata", "request-rows.jsonl")
	exampleCSV  = filepath.Join("..", "..", "internal", "focus", "testdata", "request-rows.csv")
	earlierRows = filepath.Join("..", "..", "internal", "focus", "testdata", "request-rows-v0.3.jsonl")
	earlierCSV  = filepath.Join("..", "..", "internal", "focus", "testdata", "request-rows-v0.3.csv")
)

// platformStub answers as Costroid Platform and as GitHub's OIDC token
// endpoint, and keeps what each was sent.
type platformStub struct {
	server *httptest.Server
	// status, body and header are the export's answer.
	status int
	body   string
	header http.Header
	// verdicts answer GET /exports/{batch_id} in turn, each a status and a
	// body. Once they run out, the batch has ingested.
	verdicts []turn
	// states holds, by version path, the contract GET /identity states
	// there. A path it does not hold is not served, and answers 404
	// NOT_FOUND as the contract says.
	states map[string]contract
	// identityRefused, when set, answers every GET /identity in its place,
	// and identityDrops closes the connection instead.
	identityRefused *turn
	identityDrops   bool

	// refusals answer PUT /estimates/{estimate_id} in turn. Once they run out,
	// the statement is stored.
	refusals []turn

	mu       sync.Mutex
	stated   []*http.Request
	said     []string
	exports  []*http.Request
	bodies   [][]byte
	audience []string
	identity []string
	verdict  []string
	asked    int
}

type turn struct {
	status int
	body   string
}

// ingested is the contract's example of a batch that ingested, with its rows
// and dropped entries counted.
func ingested(rows, dropped int) turn {
	return turn{http.StatusOK, `{"batch_id":"903114-16873409921-1","installation_id":"github-owner:7204411","status":"ingested","sha256":"3f7a9c10d2e84b6655a1c0f97e2d4b18c6a35f0e9d7b2c41a8e6f3051d9c7b24","focus_version":"1.4","received_at":"2026-10-14T09:40:03Z","rows":` + itoa(rows) + `,"dropped_tag_keys":` + itoa(dropped) + `,"failure":null}`}
}

func pending(status string) turn {
	return turn{http.StatusOK, `{"batch_id":"903114-16873409921-1","status":"` + status + `","rows":null,"dropped_tag_keys":null,"failure":null}`}
}

func failed(code string) turn {
	return turn{http.StatusOK, `{"batch_id":"903114-16873409921-1","status":"failed","rows":null,"dropped_tag_keys":null,"failure":{"code":` + quote(code) + `,"message":"::error::forged"}}`}
}

func itoa(n int) string {
	data, _ := json.Marshal(n)
	return string(data)
}

func quote(text string) string {
	data, _ := json.Marshal(text)
	return string(data)
}

// speaksEvery states each version export sends by, under its own path, as
// a platform that speaks them all does.
func speaksEvery() map[string]contract {
	states := map[string]contract{}
	for _, version := range exportContracts {
		states[version.path()] = version
	}
	return states
}

// speaksBefore16 states each version export sends by from before
// integration/v0.16, the one that takes rows as this binary writes them.
func speaksBefore16() map[string]contract {
	states := speaksEvery()
	delete(states, contractV16.path())
	return states
}

// speaksBefore13 states each version export sends by from before
// integration/v0.13, the first whose rows name the id on the bill.
func speaksBefore13() map[string]contract {
	states := speaksBefore16()
	delete(states, contractV13.path())
	return states
}

// speaksBefore12 states each version export sends by from before
// integration/v0.12, the first to name an estimate's resource.
func speaksBefore12() map[string]contract {
	states := speaksBefore13()
	delete(states, contractV12.path())
	return states
}

// speaksBefore10 states each version export sends by from before
// integration/v0.10, the first with rows in the columns of FOCUS 1.5.
func speaksBefore10() map[string]contract {
	states := speaksBefore12()
	delete(states, contractV10.path())
	return states
}

// speaksBefore06 states each version export sends by from before
// integration/v0.6, as a platform that speaks no statement path of 0.6 or
// later does.
func speaksBefore06() map[string]contract {
	states := speaksBefore10()
	delete(states, contractV07.path())
	delete(states, contractV06.path())
	return states
}

func newPlatformStub(t *testing.T, status int, body string) *platformStub {
	t.Helper()
	stub := &platformStub{status: status, body: body, header: http.Header{}, states: speaksEvery()}
	stub.server = httptest.NewTLSServer(http.HandlerFunc(stub.serve))
	t.Cleanup(stub.server.Close)
	return stub
}

// served splits a path under a version the stub serves into that version's
// path and the rest.
func (s *platformStub) served(path string) (string, string, bool) {
	for prefix := range s.states {
		if rest, found := strings.CutPrefix(path, prefix+"/"); found {
			return prefix, "/" + rest, true
		}
	}
	return "", "", false
}

func (s *platformStub) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	prefix, rest, served := s.served(r.URL.Path)
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/oidc":
		if r.Header.Get("Authorization") != "Bearer "+testRequestToken {
			http.Error(w, "", http.StatusUnauthorized)
			return
		}
		s.audience = append(s.audience, r.URL.Query().Get("audience"))
		w.Write([]byte(`{"value":"` + testRunToken + `"}`))
	case !served:
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(contractExamples["Error.not-mounted.json"].body))
	case r.Method == http.MethodGet && rest == "/identity" && s.identityDrops:
		panic(http.ErrAbortHandler)
	case r.Method == http.MethodGet && rest == "/identity" && s.identityRefused != nil:
		s.identity = append(s.identity, r.URL.Path)
		w.WriteHeader(s.identityRefused.status)
		w.Write([]byte(s.identityRefused.body))
	case r.Method == http.MethodGet && rest == "/identity":
		s.identity = append(s.identity, r.Header.Get("Authorization"))
		stated, _ := json.Marshal(s.states[prefix])
		w.Write([]byte(`{"contract":` + string(stated) + `,"tenant":{"id":"` + testTenant + `","name":"Example Inc","region":"eu"}}`))
	case r.Method == http.MethodPut && strings.HasPrefix(rest, "/exports/"):
		body := new(bytes.Buffer)
		body.ReadFrom(r.Body)
		s.exports = append(s.exports, r)
		s.bodies = append(s.bodies, body.Bytes())
		for name, values := range s.header {
			w.Header()[name] = values
		}
		w.WriteHeader(s.status)
		w.Write([]byte(s.body))
	case r.Method == http.MethodPut && strings.HasPrefix(rest, "/estimates/") && prefix == contractV16.path():
		body := new(bytes.Buffer)
		body.ReadFrom(r.Body)
		s.stated, s.said = append(s.stated, r), append(s.said, body.String())
		if n := len(s.stated); n <= len(s.refusals) {
			w.WriteHeader(s.refusals[n-1].status)
			w.Write([]byte(s.refusals[n-1].body))
			return
		}
		grade := unverified
		if r.Header.Get("Costroid-Run-Token") != "" {
			grade = tokenVerified
		}
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"run_identity":"` + grade + `"}`))
	case r.Method == http.MethodGet && strings.HasPrefix(rest, "/exports/"):
		s.verdict = append(s.verdict, r.URL.Path)
		answer := ingested(11, 0)
		if s.asked < len(s.verdicts) {
			answer = s.verdicts[s.asked]
		}
		s.asked++
		w.WriteHeader(answer.status)
		w.Write([]byte(answer.body))
	default:
		http.Error(w, "", http.StatusNotFound)
	}
}

// timesAsked reads how often the verdict was asked for, under the lock: a
// request the export stopped waiting for can still be in serve.
func (s *platformStub) timesAsked() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked
}

// githubEnv is a GitHub Actions job with id-token: write, run 16873409921's
// first attempt in repository 903114, example/widgets.
func (s *platformStub) githubEnv() map[string]string {
	return map[string]string{
		"GITHUB_ACTIONS":                 "true",
		"GITHUB_REPOSITORY":              testRepository,
		"GITHUB_REPOSITORY_ID":           "903114",
		"GITHUB_RUN_ID":                  testRun,
		"GITHUB_RUN_ATTEMPT":             "1",
		"ACTIONS_ID_TOKEN_REQUEST_URL":   s.server.URL + "/oidc?api-version=2.0",
		"ACTIONS_ID_TOKEN_REQUEST_TOKEN": testRequestToken,
		platformTokenVariable:            testIntegrationToken,
	}
}

// export runs export against the stub. stderr comes back without its first
// line when that line names the contract version the batch went by, which
// TestExportSendsTheContractThePlatformStates holds.
func (s *platformStub) export(t *testing.T, env map[string]string, extra ...string) (int, string, string) {
	t.Helper()
	return s.exportFrom(t, "", env, extra...)
}

// exportFrom is export with stdin on standard input, for a --rows that names
// it.
func (s *platformStub) exportFrom(t *testing.T, stdin string, env map[string]string, extra ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	args := append([]string{"--rows", exampleRows, "--platform-url", s.server.URL, "--installation-id", testInstallation}, extra...)
	code := export(context.Background(), args, s.server.Client(), func(name string) string { return env[name] }, testPace, stdio{stdin: strings.NewReader(stdin), stdout: &stdout, stderr: &stderr})
	for _, secret := range []string{testIntegrationToken, testRunToken, testRequestToken} {
		if strings.Contains(stdout.String()+stderr.String(), secret) {
			t.Fatalf("the output holds a token: %s%s", stdout.String(), stderr.String())
		}
	}
	return code, stdout.String(), withoutVersionLine(stderr.String())
}

// withoutVersionLine removes the line export prints once it has read the
// contract version the platform states.
func withoutVersionLine(stderr string) string {
	for _, version := range exportContracts {
		if rest, found := strings.CutPrefix(stderr, versionLine(version)); found {
			return rest
		}
	}
	return stderr
}

func versionLine(version contract) string {
	return "costroid: Costroid Platform states integration/v" + version.Version + ", so export sends the batch by it\n"
}

func TestExportSendsTheContractHeaders(t *testing.T) {
	stub := newPlatformStub(t, http.StatusAccepted, `{"batch_id":"903114-16873409921-1","status":"accepted"}`)
	code, stdout, stderr := stub.export(t, stub.githubEnv())
	if code != 0 || len(stub.exports) != 1 {
		t.Fatalf("exit %d, %d exports: %s", code, len(stub.exports), stderr)
	}
	want := withWindowedUnverified(t, exampleCSV)
	sum := sha256.Sum256(want)
	request, body := stub.exports[0], stub.bodies[0]
	if !bytes.Equal(body, want) {
		t.Errorf("the body is not the rows as the schemas' CSV example, its two windowed rows unverified:\n%s", body)
	}
	for name, value := range map[string]string{
		"Authorization":            "Bearer " + testIntegrationToken,
		"Costroid-Installation-Id": testInstallation,
		"Costroid-Content-SHA256":  hex.EncodeToString(sum[:]),
		"Costroid-Focus-Version":   "1.5",
		"Costroid-Run-Token":       testRunToken,
		"Content-Type":             "text/csv",
	} {
		if got := request.Header.Get(name); got != value {
			t.Errorf("%s: %q, want %q", name, got, value)
		}
	}
	if len(stub.audience) != 1 || stub.audience[0] != "https://app.costroid.com/tenants/"+testTenant+"/rows" {
		t.Errorf("the run token's audience: %q", stub.audience)
	}
	if len(stub.identity) != 1 || stub.identity[0] != "Bearer "+testIntegrationToken {
		t.Errorf("the identity request: %q", stub.identity)
	}
	wantOut := "costroid: batch 903114-16873409921-1, 11 rows, sha256 " + hex.EncodeToString(sum[:]) + ": accepted for ingest\n" +
		"costroid: 9 of 11 rows name run 16873409921 of github.com/example/widgets, so they went as token_verified and the rest as unverified\n" +
		"costroid: batch 903114-16873409921-1 ingested, 11 rows\n" +
		"costroid: pull request 1423 of github.com/example/widgets: " + stub.server.URL + "/#/pulls?repo=github.com/example/widgets&pr=1423\n"
	if stdout != "" || withoutVersionLine(stderr) != wantOut {
		t.Errorf("stdout %q, stderr %q, want %q", stdout, stderr, wantOut)
	}
}

// Export reads GET /identity under each version it sends by, newest first,
// and sends the batch and asks for its verdict under the first version whose
// answer states it, naming that version on stderr. A platform that states
// none gets nothing.
func TestExportSendsTheContractThePlatformStates(t *testing.T) {
	if !slices.Equal(exportContracts, []contract{contractV16, contractV13, contractV12, contractV10, contractV07, contractV06, contractV04, contractV03, contractV02}) {
		t.Fatalf("export sends by %v", exportContracts)
	}
	v04, v03, v02 := contractV04, contractV03, contractV02
	for name, check := range map[string]struct {
		states map[string]contract
		want   contract
		asked  int
	}{
		"a platform that states v0.16":                      {speaksEvery(), contractV16, 1},
		"a platform that states v0.13":                      {speaksBefore16(), contractV13, 1},
		"a platform that states v0.12":                      {speaksBefore13(), contractV12, 1},
		"a platform that states v0.10":                      {speaksBefore12(), contractV10, 1},
		"a platform that states v0.7":                       {speaksBefore10(), contractV07, 1},
		"a platform that states v0.4":                       {speaksBefore06(), v04, 1},
		"a platform that states only v0.2":                  {map[string]contract{v02.path(): v02}, v02, 1},
		"a platform whose v0.4 path states another version": {map[string]contract{v04.path(): v03, v03.path(): v03}, v03, 2},
		"a platform whose v0.3 path states another version": {map[string]contract{v03.path(): v02, v02.path(): v02}, v02, 2},
	} {
		t.Run(name, func(t *testing.T) {
			stub := newPlatformStub(t, http.StatusAccepted, `{"batch_id":"903114-16873409921-1","status":"accepted"}`)
			stub.states = check.states
			var stdout, stderr bytes.Buffer
			env := stub.githubEnv()
			args := []string{"--rows", exampleRows, "--platform-url", stub.server.URL, "--installation-id", testInstallation}
			code := export(context.Background(), args, stub.server.Client(), func(name string) string { return env[name] }, testPace, stdio{stdout: &stdout, stderr: &stderr})
			if code != 0 || len(stub.exports) != 1 {
				t.Fatalf("exit %d, %d exports: %s", code, len(stub.exports), stderr.String())
			}
			if !strings.HasPrefix(stderr.String(), versionLine(check.want)) || stdout.String() != "" {
				t.Errorf("stdout %q, stderr %q, want it to open %q", stdout.String(), stderr.String(), versionLine(check.want))
			}
			batch := check.want.path() + "/exports/903114-16873409921-1"
			if path := stub.exports[0].URL.Path; path != batch {
				t.Errorf("the batch went to %s, want %s", path, batch)
			}
			if len(stub.verdict) != 1 || stub.verdict[0] != batch {
				t.Errorf("the verdict was asked at %q, want %s", stub.verdict, batch)
			}
			if len(stub.identity) != check.asked {
				t.Errorf("GET /identity answered %d times, want %d", len(stub.identity), check.asked)
			}
			if len(stub.audience) != 1 || stub.audience[0] != rowsAudience+testTenant+"/rows" {
				t.Errorf("the run token's audience: %q", stub.audience)
			}
		})
	}

	stub := newPlatformStub(t, http.StatusAccepted, `{}`)
	stub.states = map[string]contract{v02.path(): {Version: "0.1", TagSet: "tags/v0.1", FocusRow: "focus-row/v0.1"}}
	code, _, stderr := stub.export(t, stub.githubEnv())
	if code != exitFailure || len(stub.exports) != 0 || stderr != "costroid: the identity answer of Costroid Platform under /api/integration/v0.2 does not state integration/v0.2\n"+seeTroubleshooting {
		t.Errorf("exit %d, %d exports, stderr %q", code, len(stub.exports), stderr)
	}
}

// Outside GitHub Actions a token without identity:read sent rows before
// export read the contract. A 401 or 403 on GET /identity sends by v0.2 as
// then, with one warning, and never fails the export. On GitHub Actions the
// run token needs the tenant, so the refusal still fails it, and a network
// failure fails it anywhere.
func TestExportFallsBackToV02WhenIdentityIsRefused(t *testing.T) {
	outside := map[string]string{platformTokenVariable: testIntegrationToken}
	for name, refused := range map[string]turn{
		"403 AUTH_TOKEN_SCOPE":   {http.StatusForbidden, `{"error":{"code":"AUTH_TOKEN_SCOPE","message":"x"}}`},
		"401 AUTH_TOKEN_INVALID": {http.StatusUnauthorized, `{"error":{"code":"AUTH_TOKEN_INVALID","message":"x"}}`},
	} {
		t.Run(name, func(t *testing.T) {
			stub := newPlatformStub(t, http.StatusAccepted, `{"batch_id":"nightly-2026-11-07","status":"accepted"}`)
			stub.identityRefused = &refused
			var stdout, stderr bytes.Buffer
			args := []string{"--rows", exampleRows, "--platform-url", stub.server.URL, "--installation-id", testInstallation, "--batch-id", "nightly-2026-11-07"}
			code := export(context.Background(), args, stub.server.Client(), func(name string) string { return outside[name] }, testPace, stdio{stdout: &stdout, stderr: &stderr})
			if code != 0 || len(stub.exports) != 1 {
				t.Fatalf("exit %d, %d exports: %s", code, len(stub.exports), stderr.String())
			}
			batch := contractV02.path() + "/exports/nightly-2026-11-07"
			if path := stub.exports[0].URL.Path; path != batch {
				t.Errorf("the batch went to %s, want %s", path, batch)
			}
			if len(stub.verdict) != 1 || stub.verdict[0] != batch {
				t.Errorf("the verdict was asked at %q, want %s", stub.verdict, batch)
			}
			if want := []string{contractV16.path() + "/identity", contractV13.path() + "/identity", contractV12.path() + "/identity", contractV10.path() + "/identity", contractV07.path() + "/identity", contractV06.path() + "/identity", contractV04.path() + "/identity", contractV03.path() + "/identity", contractV02.path() + "/identity"}; !slices.Equal(stub.identity, want) {
				t.Errorf("GET /identity was asked at %q, want %q", stub.identity, want)
			}
			want := "costroid: warning: Costroid Platform refused the identity request: " + name + ", so export could not read the platform's contract and sends the batch by integration/v0.2, as it did before. Give the token identity:read to send by the newest version\n"
			if !strings.HasPrefix(stderr.String(), want) || !strings.Contains(stderr.String(), "costroid: batch nightly-2026-11-07 ingested, 11 rows\n") || stdout.String() != "" {
				t.Errorf("stdout %q, stderr %q, want it to open %q", stdout.String(), stderr.String(), want)
			}
		})
	}

	t.Run("on GitHub Actions the refusal fails the export", func(t *testing.T) {
		stub := newPlatformStub(t, http.StatusAccepted, `{}`)
		stub.identityRefused = &turn{http.StatusForbidden, `{"error":{"code":"AUTH_TOKEN_SCOPE","message":"x"}}`}
		code, _, stderr := stub.export(t, stub.githubEnv())
		if code != exitRejected || len(stub.exports) != 0 || stderr != "costroid: Costroid Platform refused the identity request: 403 AUTH_TOKEN_SCOPE\n" {
			t.Errorf("exit %d, %d exports, stderr %q", code, len(stub.exports), stderr)
		}
	})

	t.Run("a network failure is no refusal and fails the export", func(t *testing.T) {
		stub := newPlatformStub(t, http.StatusAccepted, `{}`)
		stub.identityDrops = true
		code, _, stderr := stub.export(t, outside, "--batch-id", "nightly-2026-11-07")
		if code != exitFailure || len(stub.exports) != 0 || !strings.HasPrefix(stderr, "costroid: send the identity request to Costroid Platform: ") {
			t.Errorf("exit %d, %d exports, stderr %q", code, len(stub.exports), stderr)
		}
	})
}

// exampleWithWindowedUnverified is the schemas' CSV example as export sends
// it from the run the rows name: byte for byte, but for the Tags cells of the
// two windowed rows, which read unverified and unattributed in their place.
func withWindowedUnverified(t *testing.T, path string) []byte {
	t.Helper()
	example, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const windowedRow = `""costroid/attribution_grade"":""windowed"",""costroid/enforcement_grade"":""provider"",""costroid/run_identity"":""token_verified""`
	if n := bytes.Count(example, []byte(windowedRow)); n != 2 {
		t.Fatalf("the example holds %d windowed rows, want 2", n)
	}
	return bytes.ReplaceAll(example, []byte(windowedRow), []byte(`""costroid/attribution_grade"":""unattributed"",""costroid/enforcement_grade"":""provider"",""costroid/run_identity"":""unverified""`))
}

// Outside GitHub Actions no run token exists, so the batch goes without one.
func TestExportOutsideGitHubSendsNoRunToken(t *testing.T) {
	stub := newPlatformStub(t, http.StatusOK, `{}`)
	code, stdout, stderr := stub.export(t, map[string]string{platformTokenVariable: testIntegrationToken}, "--batch-id", "nightly-2026-11-07")
	if code != 0 || len(stub.exports) != 1 || len(stub.identity) != 1 || len(stub.audience) != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if got := stub.exports[0].Header.Values("Costroid-Run-Token"); len(got) != 0 {
		t.Errorf("a run token went: %q", got)
	}
	if !strings.Contains(stderr, ": already held, so nothing changed\n") || stdout != "" {
		t.Errorf("stdout %q, stderr %q", stdout, stderr)
	}
}

func TestExportKeepsRowsOn402And429(t *testing.T) {
	before, err := os.ReadFile(exampleRows)
	if err != nil {
		t.Fatal(err)
	}
	for _, answer := range []struct {
		status     int
		code, line string
	}{
		{http.StatusPaymentRequired, "PLAN_WRITES_REFUSED", "costroid: warning: Costroid Platform refused batch 903114-16873409921-1: 402 PLAN_WRITES_REFUSED. "},
		{http.StatusTooManyRequests, "QUOTA_EXPORTS_PER_DAY", "costroid: warning: Costroid Platform refused batch 903114-16873409921-1: 429 QUOTA_EXPORTS_PER_DAY, retry after 3600 s. "},
	} {
		t.Run(answer.code, func(t *testing.T) {
			stub := newPlatformStub(t, answer.status, `{"error":{"code":"`+answer.code+`","message":"Nothing was stored."}}`)
			if answer.status == http.StatusTooManyRequests {
				stub.header.Set("Retry-After", "3600")
			}
			code, stdout, stderr := stub.export(t, stub.githubEnv())
			if code != 0 || stdout != "" || len(stub.exports) != 1 {
				t.Fatalf("exit %d, stdout %q: %s", code, stdout, stderr)
			}
			if !strings.HasPrefix(stderr, answer.line) || !strings.HasSuffix(stderr, exampleRows+" is kept to send again\n") {
				t.Errorf("stderr %q", stderr)
			}
			after, err := os.ReadFile(exampleRows)
			if err != nil || !bytes.Equal(after, before) {
				t.Fatalf("the rows file changed: %v", err)
			}
		})
	}
}

// Every other refusal fails the command and names the code as the platform
// sent it, and only a code: the platform's message never reaches the log.
func TestExportPrintsTheRefusalCodeAsSent(t *testing.T) {
	for body, line := range map[string]string{
		`{"error":{"code":"RUN_TOKEN_OWNER_MISMATCH","message":"::error::forged"}}`: "costroid: Costroid Platform refused batch 903114-16873409921-1: 403 RUN_TOKEN_OWNER_MISMATCH\n",
		`{"error":{"code":"run_token\n::error::forged","message":""}}`:              "costroid: Costroid Platform refused batch 903114-16873409921-1: 403 with no refusal code\n",
		`not json`: "costroid: Costroid Platform refused batch 903114-16873409921-1: 403 with no refusal code\n",
	} {
		stub := newPlatformStub(t, http.StatusForbidden, body)
		code, stdout, stderr := stub.export(t, stub.githubEnv())
		if code != exitRejected || stdout != "" || stderr != line {
			t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
		}
	}
}

func TestExportBatchIDFromRun(t *testing.T) {
	stub := newPlatformStub(t, http.StatusAccepted, `{}`)
	env := stub.githubEnv()
	for _, attempt := range []string{"1", "2"} {
		env["GITHUB_RUN_ATTEMPT"] = attempt
		if code, _, stderr := stub.export(t, env); code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
	}
	if code, _, stderr := stub.export(t, env, "--batch-id", "chosen.by-the_sender"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var paths []string
	for _, request := range stub.exports {
		paths = append(paths, strings.TrimPrefix(request.URL.Path, exportContracts[0].path()+"/exports/"))
	}
	if want := "903114-16873409921-1 903114-16873409921-2 chosen.by-the_sender"; strings.Join(paths, " ") != want {
		t.Errorf("batch ids %q, want %s", paths, want)
	}

	for name, change := range map[string][2]string{
		"outside GitHub Actions":  {"GITHUB_ACTIONS", ""},
		"an attempt not a number": {"GITHUB_RUN_ATTEMPT", "1 "},
		"no repository id":        {"GITHUB_REPOSITORY_ID", ""},
	} {
		t.Run(name, func(t *testing.T) {
			env := stub.githubEnv()
			env[change[0]] = change[1]
			sent := len(stub.exports)
			if code, _, stderr := stub.export(t, env); code != exitFailure || !strings.Contains(stderr, "--batch-id") {
				t.Errorf("exit %d: %s", code, stderr)
			}
			if len(stub.exports) != sent {
				t.Error("a batch went without its id")
			}
		})
	}
}

// A GitHub job that cannot name its run sends nothing.
func TestExportOnGitHubNeedsTheRunToken(t *testing.T) {
	stub := newPlatformStub(t, http.StatusAccepted, `{}`)
	env := stub.githubEnv()
	delete(env, "ACTIONS_ID_TOKEN_REQUEST_TOKEN")
	code, _, stderr := stub.export(t, env)
	if code != exitFailure || len(stub.exports) != 0 || !strings.Contains(stderr, "id-token: write") {
		t.Fatalf("exit %d, %d exports: %s", code, len(stub.exports), stderr)
	}
}

func TestExportWithNoRowsSendsNothing(t *testing.T) {
	stub := newPlatformStub(t, http.StatusAccepted, `{}`)
	empty := filepath.Join(t.TempDir(), "rows.jsonl")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	env := stub.githubEnv()
	args := []string{"--rows", empty, "--platform-url", stub.server.URL, "--installation-id", testInstallation}
	code := export(context.Background(), args, stub.server.Client(), func(name string) string { return env[name] }, testPace, stdio{stdout: &stdout, stderr: &stderr})
	if code != 0 || len(stub.exports) != 0 || stdout.String() != "" || stderr.String() != "costroid: "+empty+" holds no rows, so nothing was sent\n" {
		t.Fatalf("exit %d, %d exports: %s%s", code, len(stub.exports), stdout.String(), stderr.String())
	}
}

// These refusals come before any request, so the command's own wiring, with
// the process's environment and a real client, runs them.
func TestExportRefusesBeforeSending(t *testing.T) {
	t.Setenv(platformTokenVariable, "sk-ant-not-an-integration-token")
	for name, check := range map[string]struct {
		args []string
		want string
	}{
		"no rows flag":         {[]string{"--platform-url", "https://app.costroid.com", "--installation-id", testInstallation}, "export needs --rows"},
		"plain http":           {[]string{"--rows", exampleRows, "--platform-url", "http://app.costroid.com", "--installation-id", testInstallation}, "an https origin"},
		"a path on the origin": {[]string{"--rows", exampleRows, "--platform-url", "https://app.costroid.com/api/integration/v0.2", "--installation-id", testInstallation}, "an https origin"},
		"an installation name": {[]string{"--rows", exampleRows, "--platform-url", "https://app.costroid.com", "--installation-id", "github-owner:example"}, "--installation-id must be"},
		"a provider key":       {[]string{"--rows", exampleRows, "--platform-url", "https://app.costroid.com", "--installation-id", testInstallation}, "is not an integration token"},
	} {
		t.Run(name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := exportCommand(context.Background(), check.args, stdio{stdout: &stdout, stderr: &stderr})
			// The token is the environment's, and every other case is the
			// command line's.
			want := exitUsage
			if name == "a provider key" {
				want = exitFailure
			}
			if code != want || stdout.Len() != 0 || !strings.Contains(stderr.String(), check.want) || strings.Contains(stderr.String(), "sk-ant") {
				t.Fatalf("exit %d: %s%s", code, stdout.String(), stderr.String())
			}
		})
	}
}

// A token cut short, or pasted with a line break, is told to be copied again,
// and no refusal prints any of it.
func TestATokenCutShortIsToldToBeCopiedAgain(t *testing.T) {
	whole := integrationTokenPrefix + strings.Repeat("a", 43)
	if err := checkIntegrationToken(whole); err != nil {
		t.Fatalf("a whole token: %v", err)
	}
	for name, token := range map[string]string{
		"cut short":         whole[:len(whole)-5],
		"a line break":      whole + "\n",
		"a space before it": " " + whole,
		"too long":          whole + "a",
	} {
		t.Run(name, func(t *testing.T) {
			err := checkIntegrationToken(token)
			if err == nil || !strings.Contains(err.Error(), "is not a whole integration token: copy it again") || strings.Contains(err.Error(), "aaaa") {
				t.Fatalf("checkIntegrationToken: %v", err)
			}
		})
	}
	for name, token := range map[string]string{"empty": "", "a provider key": "sk-ant-not-an-integration-token"} {
		t.Run(name, func(t *testing.T) {
			if err := checkIntegrationToken(token); err == nil || !strings.Contains(err.Error(), "is not an integration token, which starts costroid_it_: create one") {
				t.Fatalf("checkIntegrationToken: %v", err)
			}
		})
	}

	t.Setenv(platformTokenVariable, whole[:len(whole)-5])
	var stdout, stderr bytes.Buffer
	code := exportCommand(context.Background(), []string{"--rows", exampleRows, "--platform-url", "https://app.costroid.com", "--installation-id", testInstallation}, stdio{stdout: &stdout, stderr: &stderr})
	if code != exitFailure || stdout.Len() != 0 || !strings.Contains(stderr.String(), "copy it again from Costroid Platform") || strings.Contains(stderr.String(), "aaaa") {
		t.Fatalf("exit %d: %s%s", code, stdout.String(), stderr.String())
	}
}

// The help names every flag and variable the command reads.
func TestExportHelpNamesEveryFlag(t *testing.T) {
	if _, err := parseExport([]string{"-h"}, new(bytes.Buffer), io.Discard); err != flag.ErrHelp {
		t.Fatalf("-h: %v", err)
	}
	for _, name := range []string{"--rows", "--platform-url", "--installation-id", "--batch-id", "--format", "--out", "--root-dir", "focus-csv", "vantage", "datadog", "harness", "cloudability", "ternary", "focus-1.5", platformTokenVariable} {
		if !strings.Contains(exportHelp, name) {
			t.Errorf("the help does not name %s", name)
		}
	}
}

// sentIdentities reads the Tags cell of each row in a batch's CSV and returns
// each row's run identity and attribution grade.
func sentIdentities(t *testing.T, body []byte) [][2]string {
	t.Helper()
	records, err := csv.NewReader(bytes.NewReader(body)).ReadAll()
	if err != nil || len(records) < 2 {
		t.Fatalf("the body is not a CSV of rows: %v", err)
	}
	column := slices.Index(records[0], "Tags")
	var identities [][2]string
	for _, record := range records[1:] {
		var tags map[string]string
		if err := json.Unmarshal([]byte(record[column]), &tags); err != nil {
			t.Fatal(err)
		}
		identities = append(identities, [2]string{tags["costroid/run_identity"], tags["costroid/attribution_grade"]})
	}
	return identities
}

// writeRows writes the example rows with each row's Tags changed by edit, and
// returns the file's path.
func writeRows(t *testing.T, edit func(row int, tags map[string]string)) string {
	t.Helper()
	data, err := os.ReadFile(exampleRows)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	for row, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
		var fields map[string]any
		if err := json.Unmarshal(line, &fields); err != nil {
			t.Fatal(err)
		}
		tags := map[string]string{}
		for key, value := range fields["Tags"].(map[string]any) {
			tags[key] = value.(string)
		}
		edit(row, tags)
		fields["Tags"] = tags
		encoded, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(append(encoded, '\n'))
	}
	path := filepath.Join(t.TempDir(), "rows.jsonl")
	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestExportStampsOnlyItsRun sends rows as costroid run writes them, every one
// unverified, under a run token. Only a row naming this run and this
// repository, joined by its run and not by a time window, goes as
// token_verified. Without a run token no row does.
func TestExportStampsOnlyItsRun(t *testing.T) {
	rows := writeRows(t, func(row int, tags map[string]string) {
		tags["costroid/run_identity"], tags["costroid/attribution_grade"] = "unverified", "unattributed"
		switch row {
		case 1:
			tags["costroid/workflow_run_id"] = "16873409922"
		case 2:
			tags["costroid/repo"] = "github.com/example/gadgets"
		case 3:
			tags["costroid/attribution_grade"] = "windowed"
		}
	})
	want := [][2]string{{"token_verified", "unattributed"}}
	for range 3 {
		want = append(want, [2]string{"unverified", "unattributed"})
	}
	for range 7 {
		want = append(want, [2]string{"token_verified", "unattributed"})
	}

	stub := newPlatformStub(t, http.StatusAccepted, `{"status":"accepted"}`)
	code, stdout, stderr := stub.export(t, stub.githubEnv(), "--rows", rows)
	if code != 0 || len(stub.exports) != 1 || stub.exports[0].Header.Get("Costroid-Run-Token") != testRunToken {
		t.Fatalf("exit %d, %d exports: %s", code, len(stub.exports), stderr)
	}
	if got := sentIdentities(t, stub.bodies[0]); !slices.Equal(got, want) {
		t.Errorf("sent %v, want %v", got, want)
	}
	if line := "costroid: 8 of 11 rows name run 16873409921 of github.com/example/widgets, so they went as token_verified and the rest as unverified\n"; !strings.Contains(stderr, line) || stdout != "" {
		t.Errorf("stdout %q, stderr %q", stdout, stderr)
	}

	// The same run's variables, outside GitHub Actions: no run token goes, so
	// no row claims one.
	outside := map[string]string{platformTokenVariable: testIntegrationToken, "GITHUB_RUN_ID": testRun, "GITHUB_REPOSITORY": testRepository}
	code, stdout, stderr = stub.export(t, outside, "--rows", rows, "--batch-id", "nightly")
	if code != 0 || len(stub.exports) != 2 || len(stub.exports[1].Header.Values("Costroid-Run-Token")) != 0 {
		t.Fatalf("exit %d, %d exports: %s", code, len(stub.exports), stderr)
	}
	for _, identity := range sentIdentities(t, stub.bodies[1]) {
		if identity != [2]string{"unverified", "unattributed"} {
			t.Errorf("without a run token a row went as %v", identity)
		}
	}
	if strings.Contains(stdout, "token_verified") {
		t.Errorf("stdout %q", stdout)
	}
}

// TestExportLeavesForkRowsUnverified sends a fork's rows from the follow-up
// workflow, whose run is not the run the rows name. The rows claim
// token_verified and exact, and every one goes as unverified and
// unattributed, so the batch cannot fail ROW_IDENTITY_MISMATCH.
func TestExportLeavesForkRowsUnverified(t *testing.T) {
	stub := newPlatformStub(t, http.StatusAccepted, `{"status":"accepted"}`)
	env := stub.githubEnv()
	env["GITHUB_RUN_ID"] = "16873409999"
	code, stdout, stderr := stub.export(t, env)
	if code != 0 || len(stub.exports) != 1 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	identities := sentIdentities(t, stub.bodies[0])
	if len(identities) != 11 {
		t.Fatalf("%d rows went", len(identities))
	}
	for _, identity := range identities {
		if identity != [2]string{"unverified", "unattributed"} {
			t.Errorf("a fork's row went as %v", identity)
		}
	}
	if line := "costroid: 0 of 11 rows name run 16873409999 of github.com/example/widgets, so they went as token_verified and the rest as unverified\n"; !strings.Contains(stderr, line) || stdout != "" {
		t.Errorf("stdout %q, stderr %q", stdout, stderr)
	}
}

// TestExportVerifiesNoRowReadFromAForksRun sends the rows of a run that
// workflow_run started after another run ended, as the gh-aw follow-up does.
// Its rows name its own run, whoever wrote what they were read from. They go as
// token_verified after a run of the repository itself, but for two whose join
// is a time window, and none does after a fork's, or where the event does not say whose it was.
func TestExportVerifiesNoRowReadFromAForksRun(t *testing.T) {
	for name, test := range map[string]struct {
		event    string
		verified int
	}{
		"the repository's own run": {`{"workflow_run":{"head_repository":{"full_name":"Example/widgets"}}}`, 9},
		"a fork's run":             {`{"workflow_run":{"head_repository":{"full_name":"stranger/widgets"}}}`, 0},
		"a fork that is gone":      {`{"workflow_run":{"head_repository":null}}`, 0},
		"no event file":            {"", 0},
	} {
		t.Run(name, func(t *testing.T) {
			stub := newPlatformStub(t, http.StatusAccepted, `{"status":"accepted"}`)
			env := stub.githubEnv()
			env["GITHUB_EVENT_NAME"], env["GITHUB_EVENT_PATH"] = "workflow_run", filepath.Join(t.TempDir(), "event.json")
			if test.event != "" {
				if err := os.WriteFile(env["GITHUB_EVENT_PATH"], []byte(test.event), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if code, _, stderr := stub.export(t, env); code != 0 || len(stub.exports) != 1 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			verified := 0
			for _, identity := range sentIdentities(t, stub.bodies[0]) {
				if identity[0] == "token_verified" {
					verified++
				}
			}
			if verified != test.verified {
				t.Errorf("%d rows went as token_verified, want %d", verified, test.verified)
			}
		})
	}
}

// TestExportReadsTheIngestVerdict waits on GET /exports/{batch_id} after the
// platform took a batch: an ingested batch prints its link, a failed one its
// code alone and exits 1, and no verdict within the wait warns and exits 0.
func TestExportReadsTheIngestVerdict(t *testing.T) {
	for name, check := range map[string]struct {
		verdicts []turn
		limit    time.Duration
		code     int
		// said are lines export says about its work, and stderr is the
		// warning or the error it ends on.
		said   []string
		stderr string
	}{
		"failed after two polls": {
			verdicts: []turn{pending("accepted"), pending("ingesting"), failed("ROW_IDENTITY_MISMATCH")},
			code:     exitRejected,
			stderr:   "costroid: batch 903114-16873409921-1 failed on ingest: ROW_IDENTITY_MISMATCH. Costroid Platform stored none of its rows\n",
		},
		"a failure code outside the contract": {
			verdicts: []turn{failed("row_identity\n::error::forged")},
			code:     exitRejected,
			stderr:   "costroid: batch 903114-16873409921-1 failed on ingest: with no failure code. Costroid Platform stored none of its rows\n",
		},
		"ingested": {
			verdicts: []turn{pending("ingesting"), ingested(11, 2)},
			said: []string{
				"costroid: batch 903114-16873409921-1 ingested, 11 rows\n",
				"costroid: Costroid Platform dropped 2 Tags entries outside costroid/, and stored the rows without them\n",
				"costroid: pull request 1423 of github.com/example/widgets: ",
			},
		},
		"no verdict in the wait": {
			verdicts: slices.Repeat([]turn{pending("ingesting")}, 1000),
			limit:    50 * time.Millisecond,
			stderr:   "costroid: warning: batch 903114-16873409921-1 has no verdict after 0 s. The platform took batch 903114-16873409921-1, and states its verdict at GET /exports/903114-16873409921-1\n",
		},
		"a refused verdict request": {
			verdicts: []turn{{http.StatusForbidden, `{"error":{"code":"AUTH_TOKEN_SCOPE","message":"x"}}`}},
			stderr:   "costroid: warning: Costroid Platform refused the verdict request for batch 903114-16873409921-1: 403 AUTH_TOKEN_SCOPE. The platform took batch 903114-16873409921-1, and states its verdict at GET /exports/903114-16873409921-1\n",
		},
		"a server error is asked again": {
			verdicts: []turn{{http.StatusBadGateway, ``}, ingested(11, 0)},
			said:     []string{"costroid: batch 903114-16873409921-1 ingested, 11 rows\n"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			stub := newPlatformStub(t, http.StatusAccepted, `{"batch_id":"903114-16873409921-1","status":"accepted"}`)
			stub.verdicts = check.verdicts
			pace := testPace
			if check.limit != 0 {
				pace.limit = check.limit
			}
			var stdout, stderr bytes.Buffer
			env := stub.githubEnv()
			args := []string{"--rows", exampleRows, "--platform-url", stub.server.URL, "--installation-id", testInstallation}
			code := export(context.Background(), args, stub.server.Client(), func(name string) string { return env[name] }, pace, stdio{stdout: &stdout, stderr: &stderr})
			if code != check.code || !strings.HasSuffix(stderr.String(), check.stderr) || stdout.String() != "" {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
			}
			if check.stderr == "" && strings.Contains(stderr.String(), "warning") {
				t.Errorf("stderr holds a warning: %q", stderr.String())
			}
			for _, line := range check.said {
				if !strings.Contains(stderr.String(), line) {
					t.Errorf("stderr %q lacks %q", stderr.String(), line)
				}
			}
			if strings.Contains(stdout.String()+stderr.String(), "::error::forged") {
				t.Error("the platform's message reached the log")
			}
			if stub.timesAsked() == 0 {
				t.Error("export never asked for the verdict")
			}
		})
	}
}

// A batch the send already settled is not asked for again.
func TestExportTakesTheVerdictInTheAnswer(t *testing.T) {
	stub := newPlatformStub(t, http.StatusOK, ingested(11, 0).body)
	code, stdout, stderr := stub.export(t, stub.githubEnv())
	if asked := stub.timesAsked(); code != 0 || asked != 0 || stdout != "" || !strings.Contains(stderr, "ingested, 11 rows\n") {
		t.Fatalf("exit %d, asked %d times: %s%s", code, asked, stdout, stderr)
	}
}

// TestExportWarnsWhenNotBound: a 409 INSTALLATION_NOT_BOUND took nothing
// because the tenant has not bound the installation, so export names costroid
// connect, keeps the rows and exits 0. Another 409 still fails.
func TestExportWarnsWhenNotBound(t *testing.T) {
	before, err := os.ReadFile(exampleRows)
	if err != nil {
		t.Fatal(err)
	}
	stub := newPlatformStub(t, http.StatusConflict, `{"error":{"code":"INSTALLATION_NOT_BOUND","message":"::error::forged"}}`)
	code, stdout, stderr := stub.export(t, stub.githubEnv())
	want := "costroid: warning: Costroid Platform refused batch 903114-16873409921-1: 409 INSTALLATION_NOT_BOUND. The tenant holds no binding of github-owner:7204411: run costroid connect, as https://docs.costroid.com/connect shows, and " + exampleRows + " is kept to send again\n"
	if asked := stub.timesAsked(); code != 0 || stdout != "" || stderr != want || asked != 0 {
		t.Fatalf("exit %d, asked %d, stdout %q, stderr %q", code, asked, stdout, stderr)
	}
	if after, err := os.ReadFile(exampleRows); err != nil || !bytes.Equal(after, before) {
		t.Fatalf("the rows file changed: %v", err)
	}

	busy := newPlatformStub(t, http.StatusConflict, `{"error":{"code":"EXPORT_BATCH_BUSY","message":""}}`)
	if code, _, stderr := busy.export(t, busy.githubEnv()); code != exitRejected || strings.Contains(stderr, "costroid connect") {
		t.Errorf("EXPORT_BATCH_BUSY: exit %d, stderr %q", code, stderr)
	}
}

// A run's rows sent again by hand, under the run's batch id and with no run
// token, meet a v0.4 platform's 409 EXPORT_BATCH_RUN_BOUND. Sending them again
// under that id meets the same answer, so export sends once, keeps the rows
// file, says only the run that sent the batch restates it, never says to send
// again, and exits 1.
func TestExportKeepsTheRowsOfABatchBoundToItsRun(t *testing.T) {
	data, err := os.ReadFile(exampleRows)
	if err != nil {
		t.Fatal(err)
	}
	rows := filepath.Join(t.TempDir(), "rows.jsonl")
	if err := os.WriteFile(rows, data, 0o644); err != nil {
		t.Fatal(err)
	}
	stub := newPlatformStub(t, http.StatusConflict, `{"error":{"code":"EXPORT_BATCH_RUN_BOUND","message":"::error::forged"}}`)
	stub.states = map[string]contract{contractV04.path(): contractV04}
	var stdout, stderr bytes.Buffer
	args := []string{"--rows", rows, "--platform-url", stub.server.URL, "--installation-id", testInstallation, "--batch-id", "903114-16873409921-1"}
	env := map[string]string{platformTokenVariable: testIntegrationToken}
	code := export(context.Background(), args, stub.server.Client(), func(name string) string { return env[name] }, testPace, stdio{stdout: &stdout, stderr: &stderr})
	want := versionLine(contractV04) + "costroid: Costroid Platform refused batch 903114-16873409921-1: 409 EXPORT_BATCH_RUN_BOUND. The batch holds token_verified rows, so it is bound to the run that sent it, and only that run restates it. Nothing was stored, and " + rows + " is kept\n"
	if code != exitRejected || stdout.String() != "" || stderr.String() != want {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
	if strings.Contains(stderr.String(), "send again") || strings.Contains(stderr.String(), "warning") {
		t.Errorf("stderr asks for the rows to be sent again: %q", stderr.String())
	}
	if len(stub.exports) != 1 || stub.exports[0].URL.Path != contractV04.path()+"/exports/903114-16873409921-1" {
		t.Fatalf("%d exports, want one under %s", len(stub.exports), contractV04.path())
	}
	if asked := stub.timesAsked(); asked != 0 {
		t.Errorf("the verdict was asked %d times", asked)
	}
	if after, err := os.ReadFile(rows); err != nil || !bytes.Equal(after, data) {
		t.Fatalf("the rows file changed: %v", err)
	}
}

// A platform that states v0.3 and not v0.4 gets the batch by v0.3, as before
// export knew v0.4: one identity answer under v0.3, the batch and its verdict
// under v0.3's path.
func TestExportSendsByV03ToAPlatformThatStatesV03(t *testing.T) {
	stub := newPlatformStub(t, http.StatusAccepted, `{"batch_id":"903114-16873409921-1","status":"accepted"}`)
	stub.states = map[string]contract{contractV03.path(): contractV03, contractV02.path(): contractV02}
	var stdout, stderr bytes.Buffer
	env := stub.githubEnv()
	args := []string{"--rows", exampleRows, "--platform-url", stub.server.URL, "--installation-id", testInstallation}
	code := export(context.Background(), args, stub.server.Client(), func(name string) string { return env[name] }, testPace, stdio{stdout: &stdout, stderr: &stderr})
	if code != 0 || !strings.HasPrefix(stderr.String(), versionLine(contractV03)) || stdout.String() != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
	batch := "/api/integration/v0.3/exports/903114-16873409921-1"
	if len(stub.exports) != 1 || stub.exports[0].URL.Path != batch || !slices.Equal(stub.verdict, []string{batch}) {
		t.Errorf("%d exports, the verdict asked at %q, want both at %s", len(stub.exports), stub.verdict, batch)
	}
	if len(stub.identity) != 1 {
		t.Errorf("GET /identity answered %d times, want 1", len(stub.identity))
	}
}

// TestExportAcceptsLoopbackHTTP reaches a platform on plain http at
// 127.0.0.1, as the end-to-end harness serves it, and refuses plain http to
// any other host, localhost included.
func TestExportAcceptsLoopbackHTTP(t *testing.T) {
	stub := &platformStub{status: http.StatusAccepted, body: `{"status":"accepted"}`, header: http.Header{}, states: speaksEvery()}
	stub.server = httptest.NewServer(http.HandlerFunc(stub.serve))
	t.Cleanup(stub.server.Close)
	if !strings.HasPrefix(stub.server.URL, "http://127.0.0.1:") {
		t.Fatalf("the stub listens at %s", stub.server.URL)
	}
	code, stdout, stderr := stub.export(t, map[string]string{platformTokenVariable: testIntegrationToken}, "--batch-id", "e2e-1")
	if code != 0 || len(stub.exports) != 1 || stdout != "" || !strings.Contains(stderr, "ingested, 11 rows") {
		t.Fatalf("exit %d, %d exports: %s%s", code, len(stub.exports), stdout, stderr)
	}
	if origin, err := platformOrigin("http://[::1]:8787"); err != nil || origin != "http://[::1]:8787" {
		t.Errorf("[::1]: %q, %v", origin, err)
	}
	for _, address := range []string{"http://example.com", "http://localhost:8787", "http://10.0.0.1:8787", "http://127.0.0.1.example.com", "ftp://127.0.0.1"} {
		if origin, err := platformOrigin(address); err == nil {
			t.Errorf("%s was taken as %s", address, origin)
		}
	}
}

// runExport runs costroid export with no platform token in the environment,
// so a test that reaches the platform fails.
func runExport(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	t.Setenv(platformTokenVariable, "")
	var stdout, stderr bytes.Buffer
	code := exportCommand(context.Background(), args, stdio{stdout: &stdout, stderr: &stderr})
	return code, stdout.String(), stderr.String()
}

// TestExportFormatWritesAFileAndSendsNothing writes each format to a file and
// to standard output, the same bytes both ways, and sends nothing: no platform
// flag is given and none is taken.
func TestExportFormatWritesAFileAndSendsNothing(t *testing.T) {
	for format, note := range map[string]string{"focus-csv": "", "vantage": "", "datadog": "", "harness": ", billing period 2026-10-01T00:00:00Z to 2026-11-01T00:00:00Z"} {
		t.Run(format, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "costs.csv")
			code, stdout, stderr := runExport(t, "--rows", exampleRows, "--format", format, "--out", path)
			if code != 0 || stdout != "" || !strings.HasSuffix(stderr, "costroid: wrote 11 rows as "+format+" to "+path+note+"\n") {
				t.Fatalf("exit %d: %s%s", code, stdout, stderr)
			}
			file, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			code, streamed, _ := runExport(t, "--rows", exampleRows, "--format", format)
			if code != 0 || streamed != string(file) {
				t.Fatalf("exit %d, standard output differs from the file", code)
			}
		})
	}
	taken, err := os.ReadFile(exampleCSV)
	if err != nil {
		t.Fatal(err)
	}
	// The example rows state one credential with no name. The file names it,
	// as this release names every credential it writes, and the CSV the
	// platform takes keeps the rows as they are.
	unnamed, named := ",gateway-key-ci,,", ",gateway-key-ci,gateway-key-ci,"
	if count := strings.Count(string(taken), unnamed); count != 1 {
		t.Fatalf("the example CSV holds %q %d times, want once", unnamed, count)
	}
	want := strings.Replace(string(taken), unnamed, named, 1)
	if _, stdout, _ := runExport(t, "--rows", exampleRows, "--format", "focus-csv"); stdout != want {
		t.Error("focus-csv is not the CSV the platform takes with each credential named")
	}
}

// The help and docs/export.md state how many columns focus-csv holds, and how
// many of them are FOCUS's.
func TestExportCountsTheColumnsOfFocusCSV(t *testing.T) {
	_, stdout, _ := runExport(t, "--rows", exampleRows, "--format", "focus-csv")
	header, _, _ := strings.Cut(stdout, "\n")
	columns := strings.Split(strings.TrimSpace(header), ",")
	custom := 0
	for _, column := range columns {
		if strings.HasPrefix(column, "x_") {
			custom++
		}
	}
	page, err := os.ReadFile(filepath.Join("..", "..", "docs", "export.md"))
	if err != nil {
		t.Fatal(err)
	}
	count := fmt.Sprintf("the row contract's %d columns", len(columns))
	parts := fmt.Sprintf("%d are FOCUS 1.5 columns, and %d are Costroid's own", len(columns)-custom, custom)
	if !strings.Contains(exportHelp, count) || !strings.Contains(string(page), count) || !strings.Contains(string(page), parts) {
		t.Errorf("focus-csv holds %d columns, %d of them Costroid's own, and the help or docs/export.md says another number", len(columns), custom)
	}
}

// Without --format, export sends to the platform as before, and --out alone
// is refused, so no file is written by mistake.
func TestExportWithoutFormatStillSends(t *testing.T) {
	for _, flag := range []string{"--out", "--root-dir"} {
		if code, _, stderr := runExport(t, "--rows", exampleRows, flag, filepath.Join(t.TempDir(), "costs")); code != exitUsage || !strings.Contains(stderr, "--out and --root-dir name what --format writes") {
			t.Fatalf("%s: exit %d: %s", flag, code, stderr)
		}
	}
	if code, _, stderr := runExport(t, "--rows", exampleRows); code != exitUsage || !strings.Contains(stderr, "export needs --rows, --platform-url and --installation-id") {
		t.Fatalf("exit %d: %s", code, stderr)
	}
}

func TestExportFormatRefusesBeforeWriting(t *testing.T) {
	for name, check := range map[string]struct {
		args []string
		want string
	}{
		"an unknown format":           {[]string{"--rows", exampleRows, "--format", "parquet"}, `--format is "parquet", and export writes focus-csv, vantage, datadog, harness, cloudability, ternary, focus-1.5`},
		"a layout to standard output": {[]string{"--rows", exampleRows, "--format", "ternary"}, "export --format ternary writes a directory of files, so it needs --out to name the directory"},
		"a drop with no bucket":       {[]string{"--rows", exampleRows, "--format", "cloudability", "--out", "drops"}, "cloudability needs --root-dir"},
		"a bucket for another format": {[]string{"--rows", exampleRows, "--format", "harness", "--root-dir", "drops"}, "only --format cloudability writes one"},
		"no rows":                     {[]string{"--format", "vantage"}, "export --format needs --rows"},
		"a platform flag":             {[]string{"--rows", exampleRows, "--format", "vantage", "--platform-url", "https://app.costroid.com"}, "writes a file and sends nothing"},
		"a batch id":                  {[]string{"--rows", exampleRows, "--format", "datadog", "--batch-id", "nightly"}, "writes a file and sends nothing"},
	} {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := runExport(t, check.args...)
			if code != exitUsage || stdout != "" || !strings.Contains(stderr, check.want) {
				t.Fatalf("exit %d: %s%s", code, stdout, stderr)
			}
		})
	}
}

// A Datadog export with a row in EUR exits 1, names the row and writes no
// file.
func TestExportDatadogRefusalWritesNothing(t *testing.T) {
	rows := writeRows(t, func(int, map[string]string) {})
	data, err := os.ReadFile(rows)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	lines[6] = bytes.Replace(lines[6], []byte(`"BillingCurrency":"USD"`), []byte(`"BillingCurrency":"EUR"`), 1)
	if err := os.WriteFile(rows, append(bytes.Join(lines, []byte("\n")), '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "costs.csv")
	code, stdout, stderr := runExport(t, "--rows", rows, "--format", "datadog", "--out", path)
	if code != exitRejected || stdout != "" || !strings.HasPrefix(stderr, "costroid: datadog refuses row 7 (x_CostroidRowId ") ||
		!strings.Contains(stderr, ") in EUR: Datadog takes USD only, and export never converts an amount. Nothing was written\n") {
		t.Fatalf("exit %d: %s%s", code, stdout, stderr)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("a file was written: %v", err)
	}
}

// Datadog's file has a column for a tag only when every row carries it, and
// the command names the tags it left out.
func TestExportDatadogNamesTheTagsLeftOut(t *testing.T) {
	code, _, stderr := runExport(t, "--rows", exampleRows, "--format", "datadog", "--out", filepath.Join(t.TempDir(), "costs.csv"))
	if code != 0 || !strings.HasPrefix(stderr, "costroid: warning: some rows lack the tags costroid/assumed_ttl, so the datadog file has no column for them\n") || strings.Count(stderr, "warning") != 1 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
}

// Rows past one Vantage file go to numbered files beside --out, and standard
// output, which cannot keep files apart, is refused.
func TestExportVantageNumbersItsFiles(t *testing.T) {
	data, err := os.ReadFile(exampleRows)
	if err != nil {
		t.Fatal(err)
	}
	first, _, _ := bytes.Cut(data, []byte("\n"))
	rows := filepath.Join(t.TempDir(), "rows.jsonl")
	if err := os.WriteFile(rows, bytes.Repeat(append(first, '\n'), 10001), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	code, stdout, stderr := runExport(t, "--rows", rows, "--format", "vantage", "--out", filepath.Join(dir, "costs.csv"))
	if code != 0 || stdout != "" || !strings.Contains(stderr, "costs-1.csv") || !strings.Contains(stderr, "costs-2.csv") {
		t.Fatalf("exit %d: %s%s", code, stdout, stderr)
	}
	written, err := filepath.Glob(filepath.Join(dir, "*"))
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, path := range written {
		records, err := csv.NewReader(bytesFile(t, path)).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		total += len(records) - 1
	}
	if len(written) < 2 || total != 10001 {
		t.Fatalf("%d files hold %d rows", len(written), total)
	}
	code, stdout, stderr = runExport(t, "--rows", rows, "--format", "vantage")
	if code != exitRejected || stdout != "" || !strings.Contains(stderr, "vantage files, so name them with --out. Nothing was written") {
		t.Fatalf("exit %d: %q %s", code, stdout, stderr)
	}
}

func bytesFile(t *testing.T, path string) *bytes.Reader {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(data)
}

func TestExportFormatOfNoRowsWritesNothing(t *testing.T) {
	empty := filepath.Join(t.TempDir(), "rows.jsonl")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runExport(t, "--rows", empty, "--format", "focus-csv")
	if code != 0 || stdout != "" || stderr != "costroid: "+empty+" holds no rows, so nothing was written\n" {
		t.Fatalf("exit %d: %q %q", code, stdout, stderr)
	}
}

// The example of docs/export.md's Files for another tool runs, on the example
// rows, into a file of its own.
func TestExportDocsFormatExampleRuns(t *testing.T) {
	page, err := os.ReadFile(filepath.Join("..", "..", "docs", "export.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(string(page), "## Files for another tool\n")
	_, block, _ := strings.Cut(section, "```sh\n")
	command, _, _ := strings.Cut(block, "\n```")
	fields := strings.Fields(command)
	if !found || len(fields) < 2 || fields[0] != "costroid" || fields[1] != "export" || !slices.Contains(fields, "--format") {
		t.Fatalf("the section's example is %q", command)
	}
	out := filepath.Join(t.TempDir(), "costs.csv")
	args := slices.Clone(fields[2:])
	for i, arg := range args {
		switch arg {
		case "rows.jsonl":
			args[i] = exampleRows
		case "costs.csv":
			args[i] = out
		}
	}
	if code, stdout, stderr := runExport(t, args...); code != 0 || stdout != "" || stderr != "costroid: wrote 11 rows as vantage to "+out+"\n" {
		t.Fatalf("%v: exit %d: %s%s", args, code, stdout, stderr)
	}
}

// writtenLine is a line a layout export prints for each file: its rows and
// format, or what the file is, and its path.
var writtenLine = regexp.MustCompile(`^costroid: wrote (?:(\d+) rows as ([a-z0-9.-]+)|the [A-Za-z ]+) to (.+)$`)

// omittedLine is the line a FOCUS 1.5 export prints for the informational
// rows it leaves out.
var omittedLine = regexp.MustCompile(`^costroid: the focus-1\.5 file leaves out (\d+) informational rows, because each repeats tokens another row counts$`)

// TestExportLayoutFormatsWriteTheirFiles writes each layout format of the
// example rows under a directory, and reads back every file a line names:
// each exists under the directory, and the data files hold the rows the
// lines count. With the rows a line says were left out, that is 11 in all.
func TestExportLayoutFormatsWriteTheirFiles(t *testing.T) {
	for _, format := range []string{"cloudability", "ternary", "focus-1.5"} {
		t.Run(format, func(t *testing.T) {
			dir := t.TempDir()
			args := []string{"--rows", exampleRows, "--format", format, "--out", dir}
			if format == "cloudability" {
				args = append(args, "--root-dir", "example-focus-drops")
			}
			code, stdout, stderr := runExport(t, args...)
			if code != 0 || stdout != "" {
				t.Fatalf("exit %d: %s%s", code, stdout, stderr)
			}
			total := 0
			for _, line := range strings.Split(strings.TrimSpace(stderr), "\n") {
				if omitted := omittedLine.FindStringSubmatch(line); omitted != nil && format == "focus-1.5" {
					rows, _ := strconv.Atoi(omitted[1])
					total += rows
					continue
				}
				match := writtenLine.FindStringSubmatch(line)
				if match == nil || !strings.HasPrefix(match[3], dir+string(filepath.Separator)) {
					t.Fatalf("the line %q names no file under %s", line, dir)
				}
				data, err := os.ReadFile(match[3])
				if err != nil {
					t.Fatal(err)
				}
				if match[1] == "" {
					if !json.Valid(data) {
						t.Errorf("%s is not JSON", match[3])
					}
					continue
				}
				if strings.HasSuffix(match[3], ".gz") {
					data = gunzipFile(t, data)
				}
				records, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
				if err != nil {
					t.Fatal(err)
				}
				if rows, _ := strconv.Atoi(match[1]); match[2] != format || len(records)-1 != rows {
					t.Errorf("%q, and the file holds %d rows", line, len(records)-1)
				}
				total += len(records) - 1
			}
			if total != 11 {
				t.Errorf("the files hold %d rows, want 11", total)
			}
		})
	}
}

func gunzipFile(t *testing.T, data []byte) []byte {
	t.Helper()
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return plain
}

// A FOCUS 1.5 export of a row whose SubAccountId reads like a key exits 1,
// names the row and never the key, and writes nothing.
func TestExportFocus15RefusesAKeyAndWritesNothing(t *testing.T) {
	key := "sk-ant-api03-" + strings.Repeat("K", 40)
	data, err := os.ReadFile(exampleRows)
	if err != nil {
		t.Fatal(err)
	}
	rows := filepath.Join(t.TempDir(), "rows.jsonl")
	if err := os.WriteFile(rows, bytes.Replace(data, []byte(`"SubAccountId":"workspace-ci"`), []byte(`"SubAccountId":"`+key+`"`), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "focus")
	code, stdout, stderr := runExport(t, "--rows", rows, "--format", "focus-1.5", "--out", dir)
	if code != exitRejected || stdout != "" || !strings.HasPrefix(stderr, "costroid: focus-1.5 refuses row 1 (x_CostroidRowId ") || strings.Contains(stderr, key[:8]) {
		t.Fatalf("exit %d: %s%s", code, stdout, stderr)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("the directory was written: %v", err)
	}
}

// TestExportFocus15TakesAFileOfStrictRows writes a file of strict rows as
// FOCUS 1.5 and exits 0, and refuses a file that adds one default row to
// them: it exits 1, names the first row of each profile and writes nothing.
// The page quotes the refusal's reason.
func TestExportFocus15TakesAFileOfStrictRows(t *testing.T) {
	strictRows := filepath.Join("..", "..", "internal", "focus", "testdata", "request-rows-strict.jsonl")
	dir := filepath.Join(t.TempDir(), "focus")
	code, stdout, stderr := runExport(t, "--rows", strictRows, "--format", "focus-1.5", "--out", dir)
	if code != 0 || stdout != "" || !strings.Contains(stderr, "costroid: wrote 9 rows as focus-1.5 to ") {
		t.Fatalf("exit %d: %s%s", code, stdout, stderr)
	}
	data, err := os.ReadFile(filepath.Join(dir, "data", "cost-and-usage.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if header, _, _ := strings.Cut(string(data), "\n"); !strings.Contains(header, ",x_CostroidCatalogVersion,x_CostroidMeasuredCost,x_CostroidOvershootBound,") {
		t.Errorf("the file's header is %s", header)
	}

	strict, err := os.ReadFile(strictRows)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := os.ReadFile(exampleRows)
	if err != nil {
		t.Fatal(err)
	}
	firstDefault, _, _ := bytes.Cut(plain, []byte("\n"))
	mixed := filepath.Join(t.TempDir(), "rows.jsonl")
	if err := os.WriteFile(mixed, append(strict, append(firstDefault, '\n')...), 0o644); err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(t.TempDir(), "focus")
	code, stdout, stderr = runExport(t, "--rows", mixed, "--format", "focus-1.5", "--out", dir)
	line := regexp.MustCompile(`^costroid: focus-1\.5 refuses row 12 \(x_CostroidRowId [0-9a-f]{64}\), the first default row; row 1 \(x_CostroidRowId [0-9a-f]{64}\), the first strict row: a file holds rows of one profile: a default row keeps its figure in EffectiveCost, and a strict row in x_CostroidMeasuredCost\. Nothing was written\n$`)
	if code != exitRejected || stdout != "" || !line.MatchString(stderr) {
		t.Fatalf("exit %d: %s%s", code, stdout, stderr)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("the directory was written: %v", err)
	}
	troubleshootingLists(t, "a file holds rows of one profile: a default row keeps its figure in EffectiveCost, and a strict row in x_CostroidMeasuredCost")
}

// TestTheCandidatesNameIsRefusedAndNamesTheRatifiedFormat refuses the name
// the FOCUS 1.5 format had as a candidate release before anything is written,
// with the exit code an unknown format gets, and a line that says when the
// candidate became FOCUS 1.5 and names the format now.
func TestTheCandidatesNameIsRefusedAndNamesTheRatifiedFormat(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "focus")
	_, _, unknown := runExport(t, "--rows", exampleRows, "--format", "parquet", "--out", dir)
	code, stdout, stderr := runExport(t, "--rows", exampleRows, "--format", "focus-1.5-cr", "--out", dir)
	line := `costroid: --format is "focus-1.5-cr", FOCUS 1.5's candidate release, which became FOCUS 1.5 on 2026-12-03: export writes it as focus-1.5`
	if code != exitUsage || stdout != "" || !strings.HasPrefix(stderr, line+"\n") || !strings.HasPrefix(unknown, `costroid: --format is "parquet"`) {
		t.Fatalf("exit %d: %s%s", code, stdout, stderr)
	}
	if after, _ := strings.CutPrefix(stderr, line); !strings.HasSuffix(unknown, after) {
		t.Errorf("the refusal ends %q, and an unknown format's ends %q", after, unknown)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("the directory was written: %v", err)
	}
}

// TestTheFocus15FileCountsNoTokenTwice exports rows of a run with cached input
// and reasoning tokens as FOCUS 1.5. The file holds no informational row, so
// the ConsumedQuantity of its token rows, summed class by class, is the run's
// token count of each class, and no token is counted twice. The command's line
// says how many rows it left out, and the troubleshooting page quotes it.
func TestTheFocus15FileCountsNoTokenTwice(t *testing.T) {
	run := map[string]int64{
		"input_uncached": 1840, "cache_read": 120000, "cache_write_5m": 6000, "cache_write_1h": 2000,
		"cache_write_30m": 4000, "cache_write_12h": 1000, "output": 912 + 50000,
	}
	informational := map[string]int64{"reasoning_output": 340, "cached_input_reported": 120000}
	stated := map[string]int64{}
	for line := range strings.Lines(readFile(t, exampleRows)) {
		var row struct{ SkuMeter, ConsumedQuantity, ConsumedUnit string }
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		tokens, err := strconv.ParseInt(row.ConsumedQuantity, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		if row.ConsumedUnit != "Credits" {
			stated[row.SkuMeter] += tokens
		}
	}
	if !maps.Equal(stated, mergedCounts(run, informational)) {
		t.Fatalf("the rows state %v, which is not the run this test counts", stated)
	}
	dir := t.TempDir()
	code, stdout, stderr := runExport(t, "--rows", exampleRows, "--format", "focus-1.5", "--out", dir)
	line := "costroid: the focus-1.5 file leaves out 2 informational rows, because each repeats tokens another row counts"
	if code != 0 || stdout != "" || !strings.HasSuffix(stderr, "\n"+line+"\n") {
		t.Fatalf("exit %d: %s%s", code, stdout, stderr)
	}
	records, err := csv.NewReader(strings.NewReader(readFile(t, filepath.Join(dir, "data", "cost-and-usage.csv")))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	header := records[0]
	at := func(column string) int { return slices.Index(header, column) }
	counted := map[string]int64{}
	for _, record := range records[1:] {
		if unit := record[at("ConsumedUnit")]; unit != "Tokens" {
			if unit != "Credits" {
				t.Errorf("a row counts %s %s", record[at("ConsumedQuantity")], unit)
			}
			continue
		}
		tokens, err := strconv.ParseInt(record[at("ConsumedQuantity")], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		counted[record[at("SkuMeter")]] += tokens
	}
	if !maps.Equal(counted, run) {
		t.Errorf("the file counts %v tokens, and the run %v", counted, run)
	}
	troubleshootingLists(t, "costroid: the focus-1.5 file leaves out <count> informational rows, because each repeats tokens another row counts")
}

// mergedCounts is the token counts of two sets of classes as one.
func mergedCounts(sets ...map[string]int64) map[string]int64 {
	merged := map[string]int64{}
	for _, set := range sets {
		maps.Copy(merged, set)
	}
	return merged
}

// TestExportDocsExamplesAllRun runs every costroid export line in the code
// blocks of docs/export.md's Files for another tool, on the example rows,
// into paths of its own. Each writes the 11 rows but those a line says it
// left out.
func TestExportDocsExamplesAllRun(t *testing.T) {
	page, err := os.ReadFile(filepath.Join("..", "..", "docs", "export.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, _ := strings.Cut(string(page), "## Files for another tool\n")
	section, _, _ = strings.Cut(section, "\n## ")
	ran := 0
	for _, block := range strings.Split(section, "```sh\n")[1:] {
		block, _, _ = strings.Cut(block, "\n```")
		for _, line := range strings.Split(block, "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 || fields[0] != "costroid" || fields[1] != "export" {
				continue
			}
			dir := t.TempDir()
			args := slices.Clone(fields[2:])
			for i, arg := range args {
				switch {
				case arg == "rows.jsonl" || arg == "month.jsonl":
					args[i] = exampleRows
				case i > 0 && args[i-1] == "--out":
					args[i] = filepath.Join(dir, arg)
				}
			}
			code, stdout, stderr := runExport(t, args...)
			written := 11
			for _, said := range strings.Split(stderr, "\n") {
				if omitted := omittedLine.FindStringSubmatch(said); omitted != nil {
					rows, _ := strconv.Atoi(omitted[1])
					written -= rows
				}
			}
			if code != 0 || stdout != "" || !strings.Contains(stderr, fmt.Sprintf("costroid: wrote %d rows as ", written)) {
				t.Errorf("%s: exit %d: %s%s", line, code, stdout, stderr)
			}
			ran++
		}
	}
	if ran < 4 {
		t.Fatalf("the section runs %d examples, want the vantage, cloudability, ternary and focus-1.5 ones", ran)
	}
}
