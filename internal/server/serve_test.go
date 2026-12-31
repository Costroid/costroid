package server

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/oidc/oidctest"
	"github.com/Costroid/costroid/internal/store"
	"github.com/Costroid/costroid/internal/store/storetest"
)

func TestServeRefusesAMissingOrShortConfiguration(t *testing.T) {
	short := base64.StdEncoding.EncodeToString([]byte("short"))
	long := base64.StdEncoding.EncodeToString(make([]byte, minPseudonymKeyBytes))
	cases := []struct {
		name                    string
		database, audience, key string
		want                    string
	}{
		{"no database", "", "aud", long, envDatabase},
		{"no audience", "postgres://x", "", long, envAudience},
		{"no key", "postgres://x", "aud", "", envPseudonym},
		{"short key", "postgres://x", "aud", short, "under 32"},
		{"key not base64", "postgres://x", "aud", "!!", "not base64"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(envDatabase, tc.database)
			t.Setenv(envAudience, tc.audience)
			t.Setenv(envPseudonym, tc.key)
			var stderr bytes.Buffer
			if code := Main(context.Background(), nil, new(bytes.Buffer), &stderr); code != cli.ExitCouldNot {
				t.Fatalf("exit %d", code)
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("stderr %q", stderr.String())
			}
		})
	}
}

func TestServeRefusesABindThatIsNotAnOwner(t *testing.T) {
	for _, args := range [][]string{
		{"--bind", "acme"},
		{"--bind", "github-owner:acme"},
		{"--bind", "github-owner:07204411"},
		{"--bind", "github-owner:123456789012345678901"},
		{"--bind", "gitlab-namespace:"},
		{"--bind", "gitlab-namespace:4410287@github.com"},
		{"--bind", "gitlab-namespace:4410287@gitlab.example.com"},
		{"--gitlab-host", "gitlab.example.com", "--bind", "gitlab-namespace:4410287@GitLab.example.com"},
		{"--gitlab-host", "gitlab.example.com=https://other.example.com", "--bind", "gitlab-namespace:4410287@other.example.com"},
		{"--bind", "github-owner:7204411@gitlab.com"},
		{"--bind", "github-owner:7204411@github.example.com"},
		{"--bind", "github-owner:acme@github.example.com", "--github-host", "github.example.com"},
		{"--bind", "github-owner:7204411@", "--github-host", "github.example.com"},
		{"--bind", "gitlab-namespace:7204411@github.example.com", "--github-host", "github.example.com"},
		{"--bind", "github-owner:7204411@gitlab.example.com", "--gitlab-host", "gitlab.example.com"},
	} {
		var stderr bytes.Buffer
		if code := Main(context.Background(), args, new(bytes.Buffer), &stderr); code != cli.ExitUsage {
			t.Errorf("%v: exit %d: %s", args, code, stderr.String())
		}
	}
}

func TestServeRefusesAGitLabHostNoTokenCouldName(t *testing.T) {
	for _, hosts := range [][]string{
		{"https://gitlab.example.com"},
		{"gitlab.example.com:8443"},
		{"example.com/gitlab"},
		{"github.com"},
		{"github.com=https://gitlab.example.com"},
		{"gitlab.com=https://gitlab.example.com"},
		{"token.actions.githubusercontent.com"},
		{"gitlab.example.com=https://token.actions.githubusercontent.com"},
		{"gitlab.example.com=https://gitlab.com"},
		{"gitlab.example.com="},
		{"gitlab.example.com=gitlab.example.com:8443"},
		{"gitlab.example.com=ftp://gitlab.example.com"},
		{"gitlab.example.com=https://"},
		{"gitlab.example.com=https://user@gitlab.example.com"},
		{"gitlab.example.com=https://gitlab.example.com?a=b"},
		{"one.example.com=https://keys.example.com", "two.example.com=https://keys.example.com"},
	} {
		var args []string
		for _, host := range hosts {
			args = append(args, "--gitlab-host", host)
		}
		var stderr bytes.Buffer
		if code := Main(context.Background(), args, new(bytes.Buffer), &stderr); code != cli.ExitUsage || !strings.Contains(stderr.String(), "--gitlab-host ") {
			t.Errorf("%v: exit %d: %s", hosts, code, stderr.String())
		}
	}
}

// TestServeTakesTheTokensOfAGitLabWithAnIssuerOfItsOwn starts serve beside a
// GitLab on a port, under a path and on http. The host alone trusts another
// issuer, so its tokens are refused. With the issuer stated, a token binds the
// namespace on the host's name, and the keys are read below the issuer.
func TestServeTakesTheTokensOfAGitLabWithAnIssuerOfItsOwn(t *testing.T) {
	gitlab := oidctest.New(t)
	issuer := gitlab.URL() + "/gitlab"
	gitlab.Answer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/gitlab/oauth/discovery/keys" {
			http.NotFound(w, r)
			return
		}
		oidctest.WriteKeySet(w, map[string]*rsa.PublicKey{oidctest.KeyID: &gitlab.Key.PublicKey})
	}))
	token := gitlab.Token(map[string]any{
		"iss": issuer, "aud": audience, "exp": time.Now().Add(time.Hour).Unix(), "namespace_id": "4410287",
		"project_path": "acme/widgets", "pipeline_id": "991", "sha": acmeSHA, "user_login": "gl-dev", "pipeline_source": "push",
	})
	for _, tc := range []struct {
		flag string
		want int
	}{
		{"127.0.0.1", http.StatusUnauthorized},
		{"127.0.0.1=" + issuer, http.StatusOK},
	} {
		serveEnv(t, storetest.New(t))
		address, log, stop := startServe(t, anyPort, "--gitlab-host", tc.flag, "--bind", "gitlab-namespace:4410287@127.0.0.1", "--egress-allow", "127.0.0.1")
		request, err := http.NewRequest(http.MethodGet, "http://"+address+"/v1/pulls/7?repo=127.0.0.1/acme/widgets", nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+token)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		stop()
		if response.StatusCode != tc.want {
			t.Errorf("--gitlab-host %s: status %d, want %d\n%s", tc.flag, response.StatusCode, tc.want, log)
		}
	}
}

// serveEnv gives serve db and the rest of an operator's environment.
func serveEnv(t *testing.T, db storetest.Database) {
	t.Helper()
	t.Setenv(envDatabase, db.AppURL)
	t.Setenv(envMigration, db.OwnerURL)
	t.Setenv(envAudience, audience)
	t.Setenv(envPseudonym, base64.StdEncoding.EncodeToString(make([]byte, minPseudonymKeyBytes)))
	t.Setenv(envWebhook, "")
}

// anyPort has serve bind a port the kernel picks. serve holds it from the bind
// until it exits and names it in its "listening" line, so no other process can
// take it between a test's choice and serve's bind.
const anyPort = "127.0.0.1:0"

// serveStartWait bounds how long serve may take to migrate and listen.
const serveStartWait = 20 * time.Second

// startServe runs serve on addr with args and waits until serve names the
// address it holds and a health probe there answers 204. It returns that
// address, the log, and stop, which ends serve and fails the test unless serve
// exits 0. Cleanup calls stop when the test has not. Only the address serve
// names is probed, never one it was handed and may not hold.
func startServe(t *testing.T, addr string, args ...string) (string, *lockedBuffer, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	log := &lockedBuffer{}
	done := make(chan struct{})
	var code int
	go func() {
		defer close(done)
		code = Main(ctx, append([]string{"--addr", addr}, args...), new(bytes.Buffer), log)
	}()
	stop := sync.OnceFunc(func() {
		cancel()
		<-done
		if code != 0 {
			t.Errorf("serve exited %d: %s", code, log.String())
		}
	})
	t.Cleanup(stop)
	held := listeningAddress(t, log, done)
	response, err := http.Get("http://" + held + "/healthz")
	if err != nil {
		t.Fatalf("serve listens on %s and does not answer: %v", held, err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("serve's health on %s answered %d:\n%s", held, response.StatusCode, log.String())
	}
	return held, log, stop
}

// listeningAddress waits for serve's "listening" line and returns the address
// it names: the one serve bound, and holds until it exits.
func listeningAddress(t *testing.T, log *lockedBuffer, done <-chan struct{}) string {
	t.Helper()
	deadline := time.After(serveStartWait)
	for {
		for _, line := range strings.SplitAfter(log.String(), "\n") {
			var entry struct {
				Msg  string `json:"msg"`
				Addr string `json:"addr"`
			}
			if strings.HasSuffix(line, "\n") && json.Unmarshal([]byte(line), &entry) == nil && entry.Msg == "listening" {
				return entry.Addr
			}
		}
		select {
		case <-done:
			t.Fatalf("serve exited before it listened: %s", log.String())
		case <-deadline:
			t.Fatalf("serve did not listen within %s: %s", serveStartWait, log.String())
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestPostgresServeMigratesBindsAndRestartsCleanly(t *testing.T) {
	db := storetest.Empty(t)
	serveEnv(t, db)
	// Serve twice on one database: the second start finds the schema migrated
	// and the bind in place.
	_, _, stop := startServe(t, anyPort, "--bind", "github-owner:"+acmeID)
	stop()
	_, log, stop := startServe(t, anyPort, "--bind", "github-owner:"+acmeID)
	stop()
	if count := strings.Count(log.String(), `"msg":"webhook route not served"`); count != 1 {
		t.Errorf("serve said %d times that the webhook route is not served:\n%s", count, log.String())
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, db.SuperURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	var tenants, bindings int
	err = conn.QueryRow(ctx, `SELECT (SELECT count(*) FROM tenants), (SELECT count(*) FROM owner_bindings)`).Scan(&tenants, &bindings)
	if err != nil {
		t.Fatal(err)
	}
	if tenants != 1 || bindings != 1 {
		t.Fatalf("%d tenants, %d bindings after two starts", tenants, bindings)
	}
}

// TestServeNeverProbesAnAddressItDoesNotHold takes the address a test hands
// serve, between that choice and serve's bind, with a server that fails on any
// request, as a stub in a test of another package can. serve still binds a port
// of its own and is probed there, and the server that took the address is
// asked nothing.
func TestServeNeverProbesAnAddressItDoesNotHold(t *testing.T) {
	db := storetest.Empty(t)
	serveEnv(t, db)
	addr := anyPort
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	taker := &httptest.Server{Listener: listener, Config: &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("the server that took the address was asked %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusTeapot)
	})}}
	taker.Start()
	_, _, stop := startServe(t, addr)
	stop()
	taker.Close()
}

// startRefused runs serve with args where it is to stop at start, and answers
// its exit code and what it said. A serve that starts anyway is stopped once
// it has had serveStartWait to start, and exits 0.
func startRefused(t *testing.T, args ...string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), serveStartWait)
	defer cancel()
	var stderr bytes.Buffer
	code := Main(ctx, append([]string{"--addr", anyPort}, args...), new(bytes.Buffer), &stderr)
	return code, stderr.String()
}

// TestANewBindingByLoginIsRefusedAtStart starts serve on an empty ledger with
// an owner named by its login. Pinning it would trust whoever sends first, so
// serve stops on the command line, names the form by id, and binds nothing.
func TestANewBindingByLoginIsRefusedAtStart(t *testing.T) {
	db := storetest.Empty(t)
	serveEnv(t, db)
	for bind, form := range map[string]string{
		"github.com:acme":  "--bind github-owner:<id>",
		"gitlab.com:group": "--bind gitlab-namespace:<id>.",
	} {
		code, said := startRefused(t, "--bind", bind)
		if code != cli.ExitUsage || !strings.Contains(said, "--bind "+bind+" names an owner by login, and a login can change hands.") || !strings.Contains(said, form) {
			t.Errorf("--bind %s: exit %d: %s", bind, code, said)
		}
	}
	if tenants := superCount(t, db, `SELECT count(*) FROM tenants`); tenants != 0 {
		t.Fatalf("%d tenants after only refusals", tenants)
	}
}

// TestABindingAddedOnALaterStartJoinsTheInstancesTenant starts serve again
// and again with owners added. Each joins the one tenant: the tenant a binding
// stated beside it is in, or the only tenant the ledger holds, a ledger bound
// by login among them. A ledger of two tenants with no binding stated in one
// cannot say which an owner joins, and serve stops.
func TestABindingAddedOnALaterStartJoinsTheInstancesTenant(t *testing.T) {
	db := storetest.Empty(t)
	serveEnv(t, db)
	for _, binds := range [][]string{
		{"--bind", "github-owner:" + acmeID},
		{"--bind", "github-owner:" + acmeID, "--bind", "github-owner:8"},
		{"--bind", "gitlab-namespace:9"},
	} {
		_, _, stop := startServe(t, anyPort, binds...)
		stop()
	}
	tenants := superCount(t, db, `SELECT count(*) FROM tenants`)
	held := superCount(t, db, `SELECT count(*) FROM owner_bindings`)
	spread := superCount(t, db, `SELECT count(DISTINCT tenant_id) FROM owner_bindings`)
	if tenants != 1 || held != 3 || spread != 1 {
		t.Fatalf("%d tenants, %d bindings in %d tenants after three starts", tenants, held, spread)
	}

	byLogin := storetest.New(t)
	serveEnv(t, byLogin)
	tenant := byLogin.Tenant(t, "self-hosted", []store.Binding{{Host: "github.com", Owner: "acme"}})
	_, _, stop := startServe(t, anyPort, "--bind", "github-owner:"+acmeID)
	stop()
	if joined := superCount(t, byLogin, `SELECT count(*) FROM owner_bindings WHERE tenant_id = $1`, tenant.String()); joined != 1 {
		t.Fatalf("the id did not join the tenant bound by login: %d bindings there", joined)
	}

	two := storetest.New(t)
	serveEnv(t, two)
	two.Tenant(t, "a", []store.Binding{{Host: "github.com", Owner: "acme"}})
	two.Tenant(t, "b", []store.Binding{{Host: "github.com", Owner: "beta"}})
	code, said := startRefused(t, "--bind", "github-owner:"+acmeID)
	if code != cli.ExitCouldNot || !strings.Contains(said, "the ledger holds 2 tenants") {
		t.Fatalf("a new id in a ledger of two tenants: exit %d: %s", code, said)
	}
	if held := superCount(t, two, `SELECT count(*) FROM owner_bindings`); held != 0 {
		t.Fatalf("%d bindings written into a ledger of two tenants", held)
	}
}

// TestStartLogsEachLoginBindingAndItsState starts serve on a ledger bound by
// two logins, one of them carried over to its owner's id and no longer stated,
// and an id stated on the command line. Each binding of the tenant gets a
// line: the stated login not yet carried over with the release that ends it,
// the login no longer stated, which carries nothing more, the id it carried
// over with the --bind that names it, and the stated id with no token seen.
func TestStartLogsEachLoginBindingAndItsState(t *testing.T) {
	db := storetest.New(t)
	serveEnv(t, db)
	db.Tenant(t, "self-hosted", []store.Binding{{Host: "github.com", Owner: "acme"}, {Host: "github.com", Owner: "beta"}})
	ledger, err := store.Open(context.Background(), db.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	defer ledger.Close()
	if _, err := ledger.TenantForOwnerID(context.Background(), store.Owner{Host: "github.com", ID: "42", Name: "beta", Login: "beta", Carry: true}); err != nil {
		t.Fatal(err)
	}
	_, log, stop := startServe(t, anyPort, "--bind", "github.com:acme", "--bind", "github-owner:7")
	stop()
	waiting := logLines(t, log.String(), "binding by login, not yet carried")
	unstated := logLines(t, log.String(), "binding by login, not stated")
	carried := logLines(t, log.String(), "binding by login, carried by its owner id")
	stated := logLines(t, log.String(), "binding by owner id")
	if len(waiting) != 1 || len(unstated) != 1 || len(carried) != 1 || len(stated) != 1 {
		t.Fatalf("%d, %d, %d and %d lines for the bindings:\n%s", len(waiting), len(unstated), len(carried), len(stated), log)
	}
	holds(t, unstated[0], map[string]string{
		"level": "WARN", "binding": "github.com:beta",
		"note": "the command line does not state it, so its tokens are not carried over; the ids it carried over stay bound",
	})
	holds(t, waiting[0], map[string]string{
		"level": "WARN", "binding": "github.com:acme", "ends": "the first release on or after 2027-01-15",
		"next": "the next verified token of this login pins its owner id",
	})
	holds(t, carried[0], map[string]string{"level": "WARN", "binding": "github.com:beta", "name": "beta", "owner_id": "42", "replace_with": "github-owner:42"})
	if at, ok := carried[0]["pinned_at"].(string); !ok || at == "" {
		t.Errorf("the carried login states no time: %v", carried[0])
	}
	holds(t, stated[0], map[string]string{"level": "INFO", "binding": "github-owner:7", "first_token": "none since start"})
}
