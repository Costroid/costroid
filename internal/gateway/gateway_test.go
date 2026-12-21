package gateway

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
)

const admin = "sk-admin-for-tests"

var run = Binding{Repository: "github.com/acme/widgets", Run: "42", Attempt: "1"}

// sealing is the tests' sealing key pair, drawn once.
var sealing, sealingPublic = func() (string, string) {
	private, public, err := NewSealingKey()
	if err != nil {
		panic(err)
	}
	return private, public
}()

func newRequest(t *testing.T) (Request, string) {
	t.Helper()
	request, key, err := NewRequest(sealingPublic, run)
	if err != nil {
		t.Fatal(err)
	}
	return request, key
}

func TestARequestOpensWithTheSealingKeyForItsOwnRun(t *testing.T) {
	request, key := newRequest(t)
	if strings.Contains(request.Sealed, key) || request.KeyID != KeyID(key) || request.SealingKey != sealingPublic {
		t.Fatalf("the request holds the key in the clear, the wrong id or the wrong public key: %+v", request)
	}
	opened, err := request.Open(sealing, run)
	if err != nil || opened != key {
		t.Fatalf("opened %q, %v", opened, err)
	}
}

func TestARequestDoesNotOpenForAnotherRunOrAnotherSealingKey(t *testing.T) {
	request, _ := newRequest(t)
	another, _, err := NewSealingKey()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := request.Open(another, run); err == nil || !strings.Contains(err.Error(), "COSTROID_GATEWAY_PUBLIC_KEY") {
		t.Errorf("a request opened with another sealing key, or said nothing of the variable: %v", err)
	}
	relabelled := request
	relabelled.SealingKey, _ = PublicKey(another)
	if _, err := relabelled.Open(another, run); err == nil {
		t.Error("a request relabelled with another public key opened with that key's private half")
	}
	other := run
	other.Attempt = "2"
	if _, err := request.Open(sealing, other); err == nil {
		t.Error("a request for attempt 1 opened in attempt 2")
	}
	moved := request
	moved.Binding = other
	if _, err := moved.Open(sealing, other); err == nil {
		t.Error("a request relabelled for another attempt opened: the seal is not bound to the run")
	}
}

// TestSealingKeyIsNotDerivedFromAdminKey holds the sealing key to a random
// draw: two draws differ, neither is the pair earlier versions derived from
// the admin key, and a request sealed to that derived pair is refused with a
// sentence that says to run keygen.
func TestSealingKeyIsNotDerivedFromAdminKey(t *testing.T) {
	private, public, err := NewSealingKey()
	if err != nil {
		t.Fatal(err)
	}
	if private == sealing || public == sealingPublic {
		t.Fatal("two draws gave the same sealing key")
	}
	if !strings.HasPrefix(private, SealingKeyPrefix) || strings.HasPrefix(public, SealingKeyPrefix) {
		t.Fatalf("the halves are not told apart: %.30s…, %s", private, public)
	}
	if got, err := PublicKey(private); err != nil || got != public {
		t.Fatalf("the private half gives the public half %s, %v, want %s", got, err, public)
	}
	derived := derivedPublicKey(admin)
	if derived == "" || derived == public || derived == sealingPublic {
		t.Fatalf("the sealing key is the one derived from the admin key: %s", derived)
	}
	request, _, err := NewRequest(derived, run)
	if err != nil {
		t.Fatal(err)
	}
	server := (&liteLLM{}).serve(t)
	mint := Mint{
		Client: NewClient(server.URL), AdminKey: admin, SealingKey: sealing, Run: run, Request: request,
		Budget: decimal.MustParse("0.01"), Lifetime: time.Hour, MaxParallel: 1, MaxRequestTokens: 1,
	}
	if _, err := mint.Register(context.Background()); !errors.Is(err, ErrDerivedSealingKey) || !strings.Contains(err.Error(), "costroid gateway keygen") {
		t.Fatalf("a request sealed to the derived key: %v", err)
	}
	legacy := `{"format":"costroid gateway request v1","repository":"github.com/acme/widgets","run_id":"42","run_attempt":"1","key_id":"x","sealed":"x"}`
	if _, err := ReadRequest(strings.NewReader(legacy)); !errors.Is(err, ErrDerivedSealingKey) {
		t.Fatalf("an earlier version's request: %v", err)
	}
}

func TestThePrivateHalfIsNeverSealedToAsAPublicKey(t *testing.T) {
	_, _, err := NewRequest(sealing, run)
	if err == nil || !strings.Contains(err.Error(), "keygen again") || strings.Contains(err.Error(), sealing) {
		t.Fatalf("a private half in the public variable: %v", err)
	}
	for _, broken := range []string{"", "not-a-key", SealingKeyPrefix + "!!", SealingKeyPrefix + "AAAA"} {
		if _, err := PublicKey(broken); err == nil {
			t.Errorf("PublicKey(%q) was accepted", broken)
		}
	}
}

func TestGatewayURLMustBeHTTPS(t *testing.T) {
	for _, address := range []string{"https://gateway.example", "https://gateway.example:8443/proxy", "http://localhost:4000", "http://127.0.0.1:4000"} {
		if err := CheckURL(address); err != nil {
			t.Errorf("%s was refused: %v", address, err)
		}
	}
	for _, address := range []string{"http://gateway.example", "http://user:secret@gateway.example", "http://127.0.0.2:4000", "http://localhost.example", "ftp://gateway.example", "gateway.example", ""} {
		err := CheckURL(address)
		if err == nil {
			t.Errorf("%s was accepted", address)
		} else if strings.Contains(err.Error(), "secret") {
			t.Errorf("the refusal printed the URL's password: %v", err)
		}
	}
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer server.Close()
	plain := NewClient(strings.Replace(server.URL, "127.0.0.1", "gateway.test", 1))
	plain.HTTP = server.Client()
	if _, err := plain.Delete(context.Background(), admin, run.Alias()); err == nil || !strings.Contains(err.Error(), "https") {
		t.Errorf("a call over plain http to a host that is not loopback: %v", err)
	}
	if _, err := plain.Readiness(context.Background()); err == nil {
		t.Error("a readiness probe over plain http to a host that is not loopback was made")
	}
	session := Session{Client: plain, Key: "sk-x", Wait: time.Hour, Poll: time.Hour}
	if _, err := session.Await(context.Background()); err == nil {
		t.Error("Await waited on a URL it must refuse")
	}
	if calls.Load() != 0 {
		t.Errorf("%d calls reached a server over plain http", calls.Load())
	}
}

func TestTheKeyIDIsTheSHA256LiteLLMStores(t *testing.T) {
	// LiteLLM stored this hash for this key on 2026-11-06 (v1.108.1).
	if got := KeyID("sk-explorekeyone12345"); got != "927771f064075852535ac803d4b21b75e6f678e57d73e2e7d7dac38defe243c3" {
		t.Fatalf("key id %s", got)
	}
}

// liteLLM is a stand-in for the routes the package calls, holding one key.
// held lists the ids of the keys it already holds.
type liteLLM struct {
	generated map[string]any
	held      []string
	budgets   map[string]map[string]any
	info      string
	store     atomic.Value
	deletes   atomic.Int64
}

func (l *liteLLM) serve(t *testing.T) *httptest.Server {
	l.store.Store(`{"status":"healthy","db":"connected"}`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/key/generate":
			_ = json.NewDecoder(r.Body).Decode(&l.generated)
			w.Write([]byte(`{}`))
		case "/key/info":
			w.Write([]byte(l.info))
		case "/key/list":
			keys := []map[string]string{}
			for _, id := range l.held {
				if id == r.URL.Query().Get("key_hash") && r.URL.Query().Get("return_full_object") == "true" {
					keys = append(keys, map[string]string{"token": id})
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": keys})
		case "/key/delete":
			if l.deletes.Add(1) > 1 {
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`{"error":{"message":"No keys found","code":"404"}}`))
				return
			}
			w.Write([]byte(`{"deleted_keys":["x"]}`))
		case "/health/readiness":
			w.Write([]byte(l.store.Load().(string)))
		case "/team/info":
			http.NotFound(w, r)
		case "/user/info":
			w.Write([]byte(`{}`))
		case "/team/new", "/user/update":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			l.budgets[r.URL.Path] = body
			w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestMintRegistersTheKeyWithTheRunsBudgetExpiryAndMetadata(t *testing.T) {
	fake := &liteLLM{}
	server := fake.serve(t)
	request, key := newRequest(t)
	mint := Mint{
		Client: NewClient(server.URL), AdminKey: admin, SealingKey: sealing, Run: run, Request: request,
		Budget: decimal.MustParse("0.01"), Lifetime: 30 * time.Minute, MaxParallel: 1, MaxRequestTokens: 20000,
		PullRequest: "7", Head: "9f2c6e1ab47d03f58c1e7726d0b4a93e5f618c2d",
	}
	registered, err := mint.Register(context.Background())
	if err != nil || registered != (Registered{KeyID: KeyID(key)}) {
		t.Fatalf("registered %+v, %v", registered, err)
	}
	got := fake.generated
	if got["key"] != key || got["max_budget"] != 0.01 || got["duration"] != "1800s" || got["key_alias"] != run.Alias() {
		t.Fatalf("generated %v", got)
	}
	metadata := got["metadata"].(map[string]any)
	for name, want := range map[string]string{MetaRun: "42", MetaPullRequest: "7", MetaRepository: run.Repository, MetaMaxRequestTokens: "20000"} {
		if metadata[name] != want {
			t.Errorf("metadata %s reads %v", name, metadata[name])
		}
	}
	if _, ok := got["team_id"]; ok {
		t.Error("a key with no cap was put in a team")
	}
}

// TestMintRefusesAKeyTheGatewayHolds seals a key the gateway already holds,
// such as one every run shares. Mint registers nothing.
func TestMintRefusesAKeyTheGatewayHolds(t *testing.T) {
	request, key := newRequest(t)
	fake := &liteLLM{held: []string{KeyID(key)}}
	mint := Mint{
		Client: NewClient(fake.serve(t).URL), AdminKey: admin, SealingKey: sealing, Run: run, Request: request,
		Budget: decimal.MustParse("0.01"), Lifetime: time.Hour, MaxParallel: 1, MaxRequestTokens: 1,
	}
	if _, err := mint.Register(context.Background()); err == nil || !strings.Contains(err.Error(), "holds the request's key already") {
		t.Fatalf("a held key: %v", err)
	}
	if fake.generated != nil {
		t.Fatalf("a held key was registered again: %v", fake.generated)
	}
}

func TestCloseDeletesTheKeyAndAKeyAlreadyGoneIsNoError(t *testing.T) {
	fake := &liteLLM{}
	client := NewClient(fake.serve(t).URL)
	if deleted, err := Close(context.Background(), client, admin, run); !deleted || err != nil {
		t.Fatalf("first close: %t, %v", deleted, err)
	}
	if deleted, err := Close(context.Background(), client, admin, run); deleted || err != nil {
		t.Fatalf("second close: %t, %v", deleted, err)
	}
}

func info(budget, run string) KeyInfo {
	parallel := 1
	number := json.Number(budget)
	return KeyInfo{
		MaxBudget: &number, Expires: json.RawMessage(`"2026-11-06T21:00:00.320000+00:00"`), MaxParallel: &parallel,
		Metadata: map[string]any{MetaRun: run, MetaMaxRequestTokens: "20000"},
	}
}

// expiring is a key that holds the run but for its expiry, as LiteLLM wrote it.
func expiring(expires string) KeyInfo {
	k := info("0.01", "42")
	k.Expires = json.RawMessage(expires)
	return k
}

func TestAKeyThatHoldsTheRunGrantsGatewayPrecheck(t *testing.T) {
	expect := Expect{Budget: decimal.MustParse("0.01"), Run: "42", Now: time.Date(2026, 11, 6, 20, 0, 0, 0, time.UTC)}
	grant := Inspect("sk-x", info("0.01", "42"), expect)
	if len(grant.Problems) > 0 || grant.MaxParallel != 1 || grant.MaxRequestTokens != 20000 || grant.KeyID != KeyID("sk-x") {
		t.Fatalf("grant %+v", grant)
	}
	for name, broken := range map[string]KeyInfo{
		"a budget over the run's": info("0.02", "42"),
		"another run's key":       info("0.01", "41"),
		"no budget":               func() KeyInfo { k := info("0.01", "42"); k.MaxBudget = nil; return k }(),
		"no expiry":               func() KeyInfo { k := info("0.01", "42"); k.Expires = nil; return k }(),
		"an expiry passed":        expiring(`"2026-11-06T19:00:00Z"`),
		"no parallel limit":       func() KeyInfo { k := info("0.01", "42"); k.MaxParallel = nil; return k }(),
		"no largest request":      func() KeyInfo { k := info("0.01", "42"); delete(k.Metadata, MetaMaxRequestTokens); return k }(),
	} {
		if len(Inspect("sk-x", broken, expect).Problems) == 0 {
			t.Errorf("%s still grants gateway-precheck", name)
		}
	}
}

func TestAStoreThatFailsWhileTheAgentRunsIsReported(t *testing.T) {
	fake := &liteLLM{}
	session := Session{Client: NewClient(fake.serve(t).URL), Every: 10 * time.Millisecond}
	stop := session.Watch(context.Background())
	fake.store.Store(`{"status":"healthy","db":"disconnected"}`)
	time.Sleep(50 * time.Millisecond)
	fake.store.Store(`{"status":"healthy","db":"connected"}`)
	if reason := stop(); !strings.Contains(reason, `store read "disconnected"`) {
		t.Fatalf("reason %q", reason)
	}
	held := session.Watch(context.Background())
	if reason := held(); reason != "" {
		t.Fatalf("a connected store reads %q", reason)
	}
}

// envAgent states its gateway variables as an agent adapter does: the
// endpoint and the key set, and a provider key removed.
type envAgent struct{}

func (envAgent) GatewayEnv(base, key string) []string {
	return []string{"AGENT_BASE_URL=" + base, "AGENT_TOKEN=" + key, "PROVIDER_API_KEY="}
}

func (envAgent) GatewayArgs(string) []string { return nil }

func TestTheAgentGetsTheGatewayInPlaceOfAnyProviderCredential(t *testing.T) {
	session := Session{Client: NewClient("http://gateway.test/"), Key: "sk-run"}
	env := session.Env([]string{"PATH=/bin", "PROVIDER_API_KEY=sk-provider", "AGENT_TOKEN=old", "AGENT_BASE_URL=https://api.provider.test"}, envAgent{})
	want := []string{"PATH=/bin", "AGENT_BASE_URL=http://gateway.test", "AGENT_TOKEN=sk-run"}
	if strings.Join(env, "\n") != strings.Join(want, "\n") {
		t.Fatalf("env %q", env)
	}
}

// requestArchive is the zip of an artifact that holds the request.
func requestArchive(request Request) []byte {
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	file, _ := writer.Create(RequestFile)
	_ = json.NewEncoder(file).Encode(request)
	_ = writer.Close()
	return archive.Bytes()
}

func TestMintWaitsForTheRequestArtifact(t *testing.T) {
	request, _ := newRequest(t)
	archive := requestArchive(request)
	var calls atomic.Int64
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gh-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/repos/acme/widgets/actions/runs/42/artifacts":
			if calls.Add(1) == 1 || r.URL.Query().Get("name") != "costroid-gateway-request-1" {
				w.Write([]byte(`{"artifacts":[]}`))
				return
			}
			w.Write([]byte(`{"artifacts":[{"archive_download_url":"` + server.URL + `/zip","expired":false}]}`))
		case "/repos/acme/widgets/actions/runs/42":
			w.Write([]byte(`{"run_attempt":1,"status":"in_progress"}`))
		case "/zip":
			w.Write(archive)
		}
	}))
	defer server.Close()
	artifacts := Artifacts{API: server.URL, Repository: "acme/widgets", Run: "42", Attempt: "1", Token: "gh-token", HTTP: server.Client(), Every: time.Millisecond}
	got, err := artifacts.Wait(context.Background(), "costroid-gateway-request-1")
	if err != nil || got != request {
		t.Fatalf("got %+v, %v", got, err)
	}
}

// TestTheTokenGoesToNoOriginButTheAPIs lists an artifact whose download is on
// another host. The read is refused and that host is never asked.
func TestTheTokenGoesToNoOriginButTheAPIs(t *testing.T) {
	var reached atomic.Bool
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Store(true) }))
	defer elsewhere.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"artifacts":[{"archive_download_url":"` + elsewhere.URL + `/zip","expired":false}]}`))
	}))
	defer server.Close()
	artifacts := Artifacts{API: server.URL, Repository: "acme/widgets", Run: "42", Attempt: "1", Token: "gh-token", HTTP: server.Client(), Every: time.Millisecond}
	_, err := artifacts.Wait(context.Background(), "costroid-gateway-request-1")
	if err == nil || !strings.Contains(err.Error(), "another origin") || reached.Load() {
		t.Fatalf("got %v, and the other host was asked: %v", err, reached.Load())
	}
}

// recordingTransport answers no request and records each one it was given.
type recordingTransport struct{ asked atomic.Int64 }

func (r *recordingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	r.asked.Add(1)
	return nil, errors.New("no request should be sent")
}

// TestTheArtifactReaderHoldsItsAPIRootToHTTPS gives the artifact reader an API
// root that is plain http on another machine, or no web address at all. Both
// the artifact list and the run's status are refused before any request, so
// the token is never sent. http on a loopback address is read, as every
// GitHub client of Costroid reads it.
func TestTheArtifactReaderHoldsItsAPIRootToHTTPS(t *testing.T) {
	for _, root := range []string{"http://api.github.example", "ftp://api.github.example", "api.github.example"} {
		t.Run(root, func(t *testing.T) {
			transport := &recordingTransport{}
			artifacts := Artifacts{API: root, Repository: "acme/widgets", Run: "42", Attempt: "1", Token: "gh-token", HTTP: &http.Client{Transport: transport}, Every: time.Millisecond}
			if _, err := artifacts.Wait(context.Background(), "costroid-gateway-request-1"); err == nil || !strings.Contains(err.Error(), "must be https") {
				t.Errorf("the wait: %v", err)
			}
			if _, err := AttemptCompleted(context.Background(), artifacts); err == nil || !strings.Contains(err.Error(), "must be https") {
				t.Errorf("the run's status: %v", err)
			}
			if asked := transport.asked.Load(); asked != 0 {
				t.Errorf("%d requests were sent", asked)
			}
		})
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"run_attempt":1,"status":"completed"}`))
	}))
	defer server.Close()
	artifacts := Artifacts{API: server.URL, Repository: "acme/widgets", Run: "42", Attempt: "1", Token: "gh-token", HTTP: server.Client()}
	if completed, err := AttemptCompleted(context.Background(), artifacts); err != nil || !completed {
		t.Errorf("a loopback root: %v %v", completed, err)
	}
}

// TestARunThatEndedWithNoRequestEndsTheWait reads an attempt that completed
// with no request artifact, as one whose agent's job was skipped: the run's
// own status says so, or a re-run of the run is in progress. The wait ends
// with ErrNoRequest at once. An artifact that arrives between the list and
// the run's status is still taken.
func TestARunThatEndedWithNoRequestEndsTheWait(t *testing.T) {
	request, _ := newRequest(t)
	archive := requestArchive(request)
	for name, tc := range map[string]struct {
		late bool
		run  string
	}{
		"no artifact":                           {false, `{"run_attempt":1,"status":"completed"}`},
		"no artifact, and a re-run in progress": {false, `{"run_attempt":2,"status":"in_progress"}`},
		"an artifact uploaded as the run ended": {true, `{"run_attempt":1,"status":"completed"}`},
	} {
		t.Run(name, func(t *testing.T) {
			var lists atomic.Int64
			var server *httptest.Server
			server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/repos/acme/widgets/actions/runs/42/artifacts":
					if lists.Add(1) == 1 || !tc.late {
						w.Write([]byte(`{"artifacts":[]}`))
						return
					}
					w.Write([]byte(`{"artifacts":[{"archive_download_url":"` + server.URL + `/zip","expired":false}]}`))
				case "/repos/acme/widgets/actions/runs/42":
					w.Write([]byte(tc.run))
				case "/zip":
					w.Write(archive)
				}
			}))
			defer server.Close()
			artifacts := Artifacts{API: server.URL, Repository: "acme/widgets", Run: "42", Attempt: "1", Token: "gh-token", HTTP: server.Client(), Every: time.Hour}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			got, err := artifacts.Wait(ctx, "costroid-gateway-request-1")
			if tc.late && (err != nil || got != request) {
				t.Fatalf("the late artifact: %+v, %v", got, err)
			}
			if !tc.late && !errors.Is(err, ErrNoRequest) {
				t.Fatalf("a run that ended with no request: %+v, %v", got, err)
			}
		})
	}
}

func TestDailyCapsAreCarriedAsTheTeamsAndTheUsersBudgets(t *testing.T) {
	fake := &liteLLM{budgets: map[string]map[string]any{}}
	server := fake.serve(t)
	request, _ := newRequest(t)
	repository, author := decimal.MustParse("20"), decimal.MustParse("5")
	mint := Mint{
		Client: NewClient(server.URL), AdminKey: admin, SealingKey: sealing, Run: run, Request: request,
		Budget: decimal.MustParse("0.01"), Lifetime: time.Hour, MaxParallel: 1, MaxRequestTokens: 1,
		Author: "octocat", Caps: DailyCaps{Repository: &repository, Author: &author},
	}
	if _, err := mint.Register(context.Background()); err != nil {
		t.Fatal(err)
	}
	team, user := fake.budgets["/team/new"], fake.budgets["/user/update"]
	if team["team_id"] != "costroid:github.com/acme/widgets" || team["max_budget"] != 20.0 || team["budget_duration"] != "1d" {
		t.Errorf("a new team %v", team)
	}
	if user["user_id"] != "costroid:github.com/octocat" || user["max_budget"] != 5.0 || user["budget_duration"] != "1d" {
		t.Errorf("an existing user %v", user)
	}
	if fake.generated["team_id"] != team["team_id"] || fake.generated["user_id"] != user["user_id"] {
		t.Errorf("the key is not in the team and the user: %v", fake.generated)
	}
}

func spendServer(t *testing.T, figures ...string) *httptest.Server {
	t.Helper()
	var reads atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := min(int(reads.Add(1)), len(figures)) - 1
		w.Write([]byte(`{"info":{"spend":` + figures[n] + `}}`))
	}))
	t.Cleanup(server.Close)
	return server
}

func TestSpendWaitsWhileTheGatewayStillStoresIt(t *testing.T) {
	server := spendServer(t, "0.0", "0.0", "0.018")
	session := Session{Client: NewClient(server.URL), Key: "sk-x", Poll: time.Millisecond, Settle: time.Second, Stable: time.Second}
	spend, err := session.Spend(context.Background(), decimal.MustParse("0.018"))
	if err != nil || spend.String() != "0.018" {
		t.Fatalf("spend %s, %v", spend, err)
	}
}

// write is a figure the gateway's store holds from a time after the first read.
type write struct {
	at    time.Duration
	spend string
}

// writtenSpendServer answers each read with the last write made by then, as
// LiteLLM's store answers while its batches land after the agent has ended.
func writtenSpendServer(t *testing.T, writes ...write) *httptest.Server {
	t.Helper()
	var first sync.Once
	var start time.Time
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		first.Do(func() { start = time.Now() })
		spend := writes[0].spend
		for _, written := range writes {
			if time.Since(start) >= written.at {
				spend = written.spend
			}
		}
		w.Write([]byte(`{"info":{"spend":` + spend + `}}`))
	}))
	t.Cleanup(server.Close)
	return server
}

// TestCloseWaitsForTheGatewaysSpendToSettle reads a store that holds a figure
// for longer than Stable before the batch with the run's spend lands, as
// LiteLLM's does for up to 15 seconds. A figure apart from the rows' is
// answered only once a write has moved it and it has held, or once the whole
// bound has passed, and one still moving then is answered as unsettled.
func TestCloseWaitsForTheGatewaysSpendToSettle(t *testing.T) {
	const settle, stable = time.Second, 100 * time.Millisecond
	want := decimal.MustParse("0.018")
	rising := make([]write, 0, 40)
	for i := range 40 {
		rising = append(rising, write{at: time.Duration(i) * 50 * time.Millisecond, spend: fmt.Sprintf("0.%03d", 20+i)})
	}
	for _, c := range []struct {
		name     string
		writes   []write
		spend    string
		settled  bool
		earliest time.Duration
		latest   time.Duration
	}{
		{"the rows' figure lands after a quiet spell", []write{{0, "0"}, {300 * time.Millisecond, "0.018"}}, "0.018", true, 300 * time.Millisecond, settle},
		{"a figure apart lands and holds", []write{{0, "0.006"}, {300 * time.Millisecond, "0.0175"}}, "0.0175", true, 300*time.Millisecond + stable, settle},
		{"a figure that never moves is read for the whole bound", []write{{0, "0.0175"}}, "0.0175", true, settle, 2 * settle},
		{"a figure still moving at the bound", rising, "", false, settle, 2 * settle},
	} {
		t.Run(c.name, func(t *testing.T) {
			server := writtenSpendServer(t, c.writes...)
			session := Session{Client: NewClient(server.URL), Key: "sk-x", Poll: 5 * time.Millisecond, Settle: settle, Stable: stable}
			start := time.Now()
			spend, err := session.Spend(context.Background(), want)
			took := time.Since(start)
			switch {
			case c.settled && (err != nil || spend.String() != c.spend):
				t.Errorf("read USD %s, %v; want the settled USD %s", spend, err, c.spend)
			case !c.settled && (err == nil || !strings.Contains(err.Error(), "may not have settled")):
				t.Errorf("read USD %s, %v; want an error saying the figure may not have settled", spend, err)
			case took < c.earliest || took > c.latest:
				t.Errorf("answered after %s, want between %s and %s", took, c.earliest, c.latest)
			}
		})
	}
}

// TestSpendWithinFloatTolerance takes LiteLLM's float sum as the rows' figure
// when it is within float rounding, reads its exponent form, and still tells a
// real gap from rounding.
func TestSpendWithinFloatTolerance(t *testing.T) {
	total := decimal.MustParse("0.018")
	for _, figure := range []string{"0.018000000000000002", "0.017999999999999999", "1.8e-2", "0.018"} {
		server := spendServer(t, figure)
		session := Session{Client: NewClient(server.URL), Key: "sk-x", Poll: time.Millisecond, Settle: time.Minute, Stable: time.Minute}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		spend, err := session.Spend(ctx, total)
		cancel()
		if err != nil || !SameSpend(spend, total) {
			t.Errorf("%s: spend %s, %v: a figure within float rounding waited out the settle", figure, spend, err)
		}
	}
	small, err := decimal.ParseNumber("1.2e-05")
	if err != nil || small.String() != "0.000012" || !SameSpend(small, decimal.MustParse("0.000012")) {
		t.Errorf("1.2e-05 reads %s, %v", small, err)
	}
	for _, apart := range []string{"0.018000001", "0.017999999", "0.0181", "0"} {
		if SameSpend(decimal.MustParse(apart), total) {
			t.Errorf("%s counts as the same figure as %s", apart, total)
		}
	}
	if !SameSpend(decimal.Decimal{}, decimal.Decimal{}) {
		t.Error("nothing counted for nothing spent is a gap")
	}
	server := spendServer(t, `"a lot"`)
	session := Session{Client: NewClient(server.URL), Key: "sk-x", Poll: time.Millisecond, Settle: time.Second, Stable: time.Second}
	if _, err := session.Spend(context.Background(), total); err == nil {
		t.Error("a spend that is no number was read")
	}
}

// TestExpiryForms reads LiteLLM's own form, observed on 2026-11-07 from
// v1.108.1, and the other forms an expiry can take. A form without a zone is
// a problem that names the field, never a failure of the whole answer.
func TestExpiryForms(t *testing.T) {
	expect := Expect{Budget: decimal.MustParse("0.01"), Run: "42", Now: time.Date(2026, 11, 6, 20, 0, 0, 0, time.UTC)}
	for _, form := range []string{`"2026-11-06T21:00:00.320000+00:00"`, `"2026-11-06T21:00:00Z"`, `"2026-11-06T23:00:00+02:30"`} {
		if grant := Inspect("sk-x", expiring(form), expect); len(grant.Problems) > 0 {
			t.Errorf("%s: %v", form, grant.Problems)
		}
	}
	for form, want := range map[string]string{
		`"2026-11-06T21:00:00"`: `the key's expires field reads "2026-11-06T21:00:00", which is not an RFC 3339 time with a zone offset`,
		`1794000000`:            "the key's expires field is not a string",
		`null`:                  "the key has no expiry ahead of now",
		``:                      "the key has no expiry ahead of now",
	} {
		grant := Inspect("sk-x", expiring(form), expect)
		if len(grant.Problems) != 1 || !strings.Contains(grant.Problems[0], want) {
			t.Errorf("%s: problems %q, want %q", form, grant.Problems, want)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"info":{"spend":0.0,"expires":"2026-11-06T21:00:00"}}`))
	}))
	defer server.Close()
	if _, err := NewClient(server.URL).Info(context.Background(), "sk-x", ""); err != nil {
		t.Fatalf("an expiry without a zone failed the whole key read: %v", err)
	}
}

func TestTheAttestedSpendRoundsUpToTwelveDigits(t *testing.T) {
	for counted, want := range map[string]string{
		"0.5":                  "0.5",
		"0.018000000000000002": "0.018000000001",
		"0.000000000001":       "0.000000000001",
		"0.0000000000001":      "0.000000000001",
		"1.2e-05":              "0.000012",
		"0":                    "0",
	} {
		spend, err := decimal.ParseNumber(counted)
		if err != nil {
			t.Fatal(err)
		}
		if got := SpendFor(Count{Spend: spend}, run); got.Spend != want || got.Currency != "USD" || got.RunID != run.Run {
			t.Errorf("%s attests %+v, want %s", counted, got, want)
		}
	}
}

func TestACountNamesOneKeyWithTheRunsAlias(t *testing.T) {
	answers := map[string]string{
		"none":       `{"keys":[]}`,
		"another":    `{"keys":[{"token":"` + strings.Repeat("a", 64) + `","key_alias":"costroid:other","spend":1}]}`,
		"two":        `{"keys":[{"token":"` + strings.Repeat("a", 64) + `","key_alias":"` + run.Alias() + `","spend":1},{"token":"` + strings.Repeat("b", 64) + `","key_alias":"` + run.Alias() + `","spend":2}]}`,
		"no id":      `{"keys":[{"token":"sk-raw","key_alias":"` + run.Alias() + `","spend":1}]}`,
		"no spend":   `{"keys":[{"token":"` + strings.Repeat("a", 64) + `","key_alias":"` + run.Alias() + `","spend":null}]}`,
		"one":        `{"keys":[{"token":"` + strings.Repeat("a", 64) + `","key_alias":"` + run.Alias() + `","spend":1.2e-05}]}`,
		"a negative": `{"keys":[{"token":"` + strings.Repeat("a", 64) + `","key_alias":"` + run.Alias() + `","spend":-1}]}`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/key/list" || r.URL.Query().Get("key_alias") != run.Alias() || r.URL.Query().Get("return_full_object") != "true" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Write([]byte(answers[r.Header.Get("X-Answer")]))
	}))
	defer server.Close()
	for name, want := range map[string]string{"none": "absent", "another": "absent", "two": "error", "no id": "error", "no spend": "error", "a negative": "error", "one": "0.000012"} {
		client := NewClient(server.URL)
		client.HTTP.Transport = answerHeader(name)
		count, found, err := client.Count(context.Background(), admin, run.Alias())
		got := "error"
		switch {
		case err == nil && !found:
			got = "absent"
		case err == nil:
			got = count.Spend.String()
		}
		if got != want || (err == nil && found && count.KeyID != strings.Repeat("a", 64)) {
			t.Errorf("%s: %s %+v %v, want %s", name, got, count, err, want)
		}
	}
}

// answerHeader names which answer the test server gives.
type answerHeader string

func (a answerHeader) RoundTrip(request *http.Request) (*http.Response, error) {
	request = request.Clone(request.Context())
	request.Header.Set("X-Answer", string(a))
	return http.DefaultTransport.RoundTrip(request)
}

// TestAnAttemptHasCompletedWhenTheRunSaysSoOrALaterOneRuns reads attempt 1
// of a run as GitHub states the run: its latest attempt and that attempt's
// status. Attempt 1 has completed when it is the latest and the run has
// completed, and whenever a later attempt is the latest, whatever that one's
// status, because GitHub re-runs only a run that has completed. An attempt
// GitHub does not state yet, and an answer that states no attempt, are
// errors.
func TestAnAttemptHasCompletedWhenTheRunSaysSoOrALaterOneRuns(t *testing.T) {
	for name, tc := range map[string]struct {
		run, want string
	}{
		"the latest, queued":                   {`{"run_attempt":1,"status":"queued"}`, "in progress"},
		"the latest, in progress":              {`{"run_attempt":1,"status":"in_progress"}`, "in progress"},
		"the latest, completed":                {`{"run_attempt":1,"status":"completed"}`, "completed"},
		"a re-run in progress":                 {`{"run_attempt":2,"status":"in_progress"}`, "completed"},
		"a re-run waiting":                     {`{"run_attempt":3,"status":"waiting"}`, "completed"},
		"an attempt GitHub does not state yet": {`{"run_attempt":0,"status":"in_progress"}`, "error"},
		"an answer naming no attempt":          {`{"status":"in_progress"}`, "error"},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/repos/acme/widgets/actions/runs/42" || r.Header.Get("Authorization") != "Bearer gh-token" {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				w.Write([]byte(tc.run))
			}))
			defer server.Close()
			artifacts := Artifacts{API: server.URL, Repository: "acme/widgets", Run: "42", Attempt: "1", Token: "gh-token", HTTP: server.Client()}
			completed, err := AttemptCompleted(context.Background(), artifacts)
			got := map[bool]string{true: "completed", false: "in progress"}[completed]
			if err != nil {
				got = "error"
			}
			if got != tc.want {
				t.Errorf("read %s, %v; want %s", got, err, tc.want)
			}
		})
	}
}

// TestCloseReadsWhetherTheGatewayDeletedAKeyUnderTheAlias reads the gateway's
// archive of deleted keys for the run's alias. An entry under the alias that
// states when it was deleted counts. A key under another alias does not, and
// neither does an entry with no time of deletion, which a gateway that keeps
// no archive and ignores the status answers with its live keys.
func TestCloseReadsWhetherTheGatewayDeletedAKeyUnderTheAlias(t *testing.T) {
	answers := map[string]string{
		"none":                 `{"keys":[]}`,
		"one":                  `{"keys":[{"token":"` + strings.Repeat("a", 64) + `","key_alias":"` + run.Alias() + `","deleted_at":"2026-12-01T09:00:00.000000+00:00"}]}`,
		"another alias":        `{"keys":[{"token":"` + strings.Repeat("a", 64) + `","key_alias":"costroid:other","deleted_at":"2026-12-01T09:00:00.000000+00:00"}]}`,
		"a live key in place":  `{"keys":[{"token":"` + strings.Repeat("a", 64) + `","key_alias":"` + run.Alias() + `","spend":0.5}]}`,
		"no time of deletion":  `{"keys":[{"token":"` + strings.Repeat("a", 64) + `","key_alias":"` + run.Alias() + `","deleted_at":null}]}`,
		"an answer it refuses": `{"error":{"message":"Invalid status value.","code":"400"}}`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if r.URL.Path != "/key/list" || query.Get("status") != "deleted" || query.Get("key_alias") != run.Alias() || query.Get("return_full_object") != "true" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Header.Get("X-Answer") == "an answer it refuses" {
			w.WriteHeader(http.StatusBadRequest)
		}
		w.Write([]byte(answers[r.Header.Get("X-Answer")]))
	}))
	defer server.Close()
	for name, want := range map[string]string{
		"none": "open", "one": "closed", "another alias": "open", "a live key in place": "open", "no time of deletion": "open", "an answer it refuses": "error",
	} {
		client := NewClient(server.URL)
		client.HTTP.Transport = answerHeader(name)
		closed, err := client.Closed(context.Background(), admin, run.Alias())
		got := map[bool]string{true: "closed", false: "open"}[closed]
		if err != nil {
			got = "error"
		}
		if got != want {
			t.Errorf("%s: %s, %v; want %s", name, got, err, want)
		}
	}
}

// The test server plays a gateway that redirects. Go sends the body of a 307
// on to its target, and the body of a registration holds the run's key.
func TestTheGatewayClientFollowsNoRedirect(t *testing.T) {
	var reached atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Store(true) }))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer origin.Close()
	err := NewClient(origin.URL).Generate(context.Background(), admin, KeySpec{Key: "sk-run-key-for-tests", Alias: "run"})
	if err == nil || !strings.Contains(err.Error(), "answered 307") {
		t.Errorf("a gateway that redirects a registration: %v", err)
	}
	if reached.Load() {
		t.Error("the registration followed the redirect, so its key reached another host")
	}
}
