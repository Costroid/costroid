package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/oidc"
	"github.com/Costroid/costroid/internal/oidc/oidctest"
	"github.com/Costroid/costroid/internal/store"
	"github.com/Costroid/costroid/internal/store/storetest"
)

const (
	// acmeID is the bound owner's id, and strangerID the id of another
	// account that holds a login the bound owner gave up.
	acmeID     = "7204411"
	strangerID = "5550123"
)

// ownerWorld is the service with a GitHub and a GitLab issuer, whose log is
// kept, and whose clock a test moves.
type ownerWorld struct {
	*world
	gitlab *oidctest.Issuer
	log    *lockedBuffer
	db     storetest.Database
	tenant store.TenantID
	mu     sync.Mutex
	now    time.Time
}

// newOwnerWorld serves a ledger whose one tenant holds the bindings, on
// Postgres, or on the memory ledger when bindings is nil, as a start that
// states every one of them.
func newOwnerWorld(t *testing.T, bindings []store.Binding) *ownerWorld {
	t.Helper()
	w := &ownerWorld{log: &lockedBuffer{}, now: testNow}
	var ledger Ledger = newMemoryLedger()
	if bindings != nil {
		w.db = storetest.New(t)
		w.tenant = w.db.Tenant(t, "acme", bindings)
		opened, err := store.Open(context.Background(), w.db.AppURL)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(opened.Close)
		ledger = opened
	}
	pinned, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	github, gitlab := oidctest.New(t), oidctest.New(t)
	verifier := oidc.NewVerifier(audience, github.Server.Client(), func() time.Time { return testNow },
		oidc.Issuer{Kind: oidc.GitHubActions, URL: github.URL(), JWKSURL: github.URL() + "/keys", Host: "github.com"},
		oidc.Issuer{Kind: oidc.GitLabCI, URL: gitlab.URL(), JWKSURL: gitlab.URL() + "/keys", Host: "gitlab.com"})
	service := New(Config{
		Ledger: ledger, Verifier: verifier, Catalog: pinned, PseudonymKey: []byte(testMaster),
		GatewayEnvironment: gatewayEnvironment, Now: w.clock, Logger: slog.New(slog.NewJSONHandler(w.log, nil)),
	})
	w.world = &world{t: t, issuer: github, server: service}
	w.gitlab = gitlab
	w.restart(statedLogins(bindings))
	return w
}

// restart serves the same ledger again, as a start whose command line states
// the bindings by login carried, with a log written from then on.
func (w *ownerWorld) restart(carried map[string]bool) {
	config := w.server.Config
	config.CarriedLogins = carried
	w.log = &lockedBuffer{}
	config.Logger = slog.New(slog.NewJSONHandler(w.log, nil))
	w.server = New(config)
	w.http = httptest.NewServer(w.server.Handler())
	w.t.Cleanup(w.http.Close)
}

func (w *ownerWorld) clock() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.now
}

func (w *ownerWorld) advance(by time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.now = w.now.Add(by)
}

// githubToken is a token of login's repository widgets, whose owner the
// token numbers ownerID.
func (w *ownerWorld) githubToken(login, ownerID string) string {
	claims := w.claims()
	claims["repository"], claims["repository_owner"], claims["repository_owner_id"] = login+"/widgets", login, ownerID
	return w.issuer.Token(claims)
}

// gitlabToken is a token of the project at path, in a namespace numbered
// namespaceID.
func (w *ownerWorld) gitlabToken(path, namespaceID string) string {
	return w.gitlab.Token(map[string]any{
		"iss": w.gitlab.URL(), "aud": audience, "exp": testNow.Add(5 * time.Minute).Unix(),
		"project_path": path, "namespace_id": namespaceID, "pipeline_id": "991", "sha": acmeSHA, "pipeline_source": "merge_request_event",
	})
}

// sendRow posts one row under bearer and answers the status and the code.
func (w *ownerWorld) sendRow(t *testing.T, bearer, id string) (int, string) {
	t.Helper()
	got := w.rows(bearer, lines(t, row(id, focus.Output, 10)))
	if got.status == http.StatusOK {
		return got.status, ""
	}
	return got.status, got.code(t)
}

// stored counts the rows the tenant holds, read past row level security.
func (w *ownerWorld) stored(t *testing.T) int {
	t.Helper()
	return superCount(t, w.db, `SELECT count(*) FROM focus_rows`)
}

func superCount(t *testing.T, db storetest.Database, query string, args ...any) int {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, db.SuperURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	var count int
	if err := conn.QueryRow(ctx, query, args...).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

// logLines are the log's lines whose msg is msg.
func logLines(t *testing.T, log string, msg string) []map[string]any {
	t.Helper()
	var found []map[string]any
	for line := range strings.Lines(log) {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("a log line is not JSON: %q", line)
		}
		if entry["msg"] == msg {
			found = append(found, entry)
		}
	}
	return found
}

// holds fails unless the line states each attribute as want says.
func holds(t *testing.T, line map[string]any, want map[string]string) {
	t.Helper()
	for key, value := range want {
		if line[key] != value {
			t.Errorf("%v: %s is %v, want %q", line["msg"], key, line[key], value)
		}
	}
}

func TestABindingByOwnerIDAdmitsItsOwnerUnderANewLogin(t *testing.T) {
	w := newOwnerWorld(t, []store.Binding{{Host: "github.com", ID: acmeID}})
	for i, login := range []string{"acme", "acme-renamed"} {
		if status, code := w.sendRow(t, w.githubToken(login, acmeID), login); status != http.StatusOK {
			t.Fatalf("token %d of %s: %d %s", i, login, status, code)
		}
	}
	if status, code := w.sendRow(t, w.githubToken("acme", strangerID), "stranger"); status != http.StatusForbidden || code != codeNoTenant {
		t.Fatalf("another account under the old login: %d %s", status, code)
	}
	if got := w.stored(t); got != 2 {
		t.Fatalf("%d rows stored, want the bound owner's 2", got)
	}
	first := logLines(t, w.log.String(), "binding's first token since start")
	if len(first) != 1 {
		t.Fatalf("%d lines name the binding's first token:\n%s", len(first), w.log)
	}
	holds(t, first[0], map[string]string{"binding": "github-owner:" + acmeID, "login": "acme"})
}

func TestALoginBindingPinsTheOwnerIDOfItsFirstToken(t *testing.T) {
	w := newOwnerWorld(t, []store.Binding{{Host: "github.com", Owner: "acme"}, {Host: "gitlab.com", Owner: "group"}})
	for _, sent := range []struct{ name, bearer string }{
		{"the login's first token", w.githubToken("acme", acmeID)},
		{"its token after a rename", w.githubToken("acme-renamed", acmeID)},
		{"the group's project", w.gitlabToken("group/app", "11")},
		{"a project of a subgroup", w.gitlabToken("group/sub/app", "12")},
		{"another project of the subgroup", w.gitlabToken("group/sub/other", "12")},
	} {
		if status, code := w.sendRow(t, sent.bearer, sent.name); status != http.StatusOK {
			t.Fatalf("%s: %d %s", sent.name, status, code)
		}
	}
	if status, code := w.sendRow(t, w.gitlabToken("group/sub/third", "13"), "13"); status != http.StatusForbidden || code != codeNoTenant {
		t.Fatalf("a subgroup's path under another id: %d %s", status, code)
	}
	carried := superCount(t, w.db, `SELECT count(*) FROM owner_bindings WHERE tenant_id = $1 AND carried_from IS NOT NULL`, w.tenant.String())
	if carried != 3 {
		t.Fatalf("%d names carried over, want acme, group and group/sub", carried)
	}
	pins := logLines(t, w.log.String(), "binding by login, carried by its owner id")
	if len(pins) != 3 {
		t.Fatalf("%d pins logged, want 3:\n%s", len(pins), w.log)
	}
	byName := map[string]map[string]any{}
	for _, pin := range pins {
		byName[pin["name"].(string)] = pin
	}
	holds(t, byName["acme"], map[string]string{
		"binding": "github.com:acme", "owner_id": acmeID, "repository": "github.com/acme/widgets", "replace_with": "github-owner:" + acmeID,
	})
	holds(t, byName["group/sub"], map[string]string{
		"binding": "gitlab.com:group", "owner_id": "12", "repository": "gitlab.com/group/sub/app", "replace_with": "gitlab-namespace:12",
	})
}

// TestAPinnedLoginRefusesAnotherOwnerUnderTheSameLogin is the attack a
// binding by login was open to: the bound owner gives its login up, another
// account registers it and sends from a repository under it. The service
// stores nothing of it, answers as it answers any owner it does not bind, and
// logs the case once an hour as an error, with no token in the line.
func TestAPinnedLoginRefusesAnotherOwnerUnderTheSameLogin(t *testing.T) {
	w := newOwnerWorld(t, []store.Binding{{Host: "github.com", Owner: "acme"}})
	if status, code := w.sendRow(t, w.githubToken("acme", acmeID), "owner"); status != http.StatusOK {
		t.Fatalf("the owner's first token: %d %s", status, code)
	}
	stranger := w.githubToken("acme", strangerID)
	for i := range 2 {
		if status, code := w.sendRow(t, stranger, "stranger"); status != http.StatusForbidden || code != codeNoTenant {
			t.Fatalf("the stranger's rows, try %d: %d %s", i, status, code)
		}
		read := w.send(http.MethodGet, "/v1/pulls/"+acmePull+"?repo=github.com/acme/widgets", stranger, "", nil)
		if read.status != http.StatusForbidden || read.code(t) != codeNoTenant {
			t.Fatalf("the stranger's read of the owner's pull request, try %d: %d", i, read.status)
		}
	}
	if got := w.stored(t); got != 1 {
		t.Fatalf("%d rows stored, want the owner's one", got)
	}
	held := logLines(t, w.log.String(), "token of a bound login with another owner id")
	if len(held) != 1 {
		t.Fatalf("%d lines name the stranger's tokens in one hour, want 1:\n%s", len(held), w.log)
	}
	holds(t, held[0], map[string]string{"level": "ERROR", "host": "github.com", "login": "acme", "owner_id": strangerID, "bound_owner_id": acmeID})
	if strings.Contains(w.log.String(), stranger) || strings.Contains(w.log.String(), strings.Split(stranger, ".")[1]) {
		t.Fatal("the log holds the stranger's token")
	}
}

func TestTheLogNamesAnUnboundOwnersIDOncePerHour(t *testing.T) {
	w := newOwnerWorld(t, nil)
	stranger := w.githubToken("stranger", strangerID)
	unbound := func() []map[string]any {
		return logLines(t, w.log.String(), "token of an unbound owner")
	}
	for range 3 {
		if status, code := w.sendRow(t, stranger, "a"); status != http.StatusForbidden || code != codeNoTenant {
			t.Fatalf("an unbound owner: %d %s", status, code)
		}
	}
	if got := unbound(); len(got) != 1 {
		t.Fatalf("%d lines in one hour, want 1:\n%s", len(got), w.log)
	}
	w.advance(59 * time.Minute)
	w.sendRow(t, stranger, "b")
	if got := unbound(); len(got) != 1 {
		t.Fatalf("%d lines within the hour, want 1", len(got))
	}
	w.advance(time.Minute)
	w.sendRow(t, stranger, "c")
	lines := unbound()
	if len(lines) != 2 {
		t.Fatalf("%d lines an hour after the first, want 2", len(lines))
	}
	holds(t, lines[1], map[string]string{
		"level": "WARN", "host": "github.com", "owner_id": strangerID, "owner": "stranger", "note": "bind this id only if the owner is yours",
	})
	if strings.Contains(w.log.String(), stranger) {
		t.Fatal("the log holds the token")
	}
}

// TestALoginTheCommandLineDoesNotStateIsNotCarried serves a ledger that holds
// the binding by login acme from a start that does not state it, as after an
// operator replaced the flag. A token of acme is refused, pins nothing, and is
// logged once an hour. Started again stating acme, the token carries it over.
func TestALoginTheCommandLineDoesNotStateIsNotCarried(t *testing.T) {
	w := newOwnerWorld(t, []store.Binding{{Host: "github.com", Owner: "acme"}})
	w.restart(nil)
	owner := w.githubToken("acme", acmeID)
	for range 2 {
		if status, code := w.sendRow(t, owner, "unstated"); status != http.StatusForbidden || code != codeNoTenant {
			t.Fatalf("a token of a login no flag states: %d %s", status, code)
		}
	}
	if pinned := superCount(t, w.db, `SELECT count(*) FROM owner_bindings`); pinned != 0 {
		t.Fatalf("%d ids pinned by a login no flag states", pinned)
	}
	lines := logLines(t, w.log.String(), "token of a login the command line does not state")
	if len(lines) != 1 {
		t.Fatalf("%d lines in one hour, want 1:\n%s", len(lines), w.log)
	}
	holds(t, lines[0], map[string]string{"level": "WARN", "host": "github.com", "login": "acme", "owner_id": acmeID, "binding": "github.com:acme"})
	if unbound := logLines(t, w.log.String(), "token of an unbound owner"); len(unbound) != 0 {
		t.Fatalf("the token was also logged as an unbound owner's: %v", unbound)
	}
	w.restart(map[string]bool{"github.com:acme": true})
	if status, code := w.sendRow(t, owner, "stated"); status != http.StatusOK {
		t.Fatalf("a token of the login once stated: %d %s", status, code)
	}
	if pins := logLines(t, w.log.String(), "binding by login, carried by its owner id"); len(pins) != 1 {
		t.Fatalf("%d pins logged once the login is stated", len(pins))
	}
}

// TestALoginDroppedAfterItsPinKeepsItsIDAndCarriesNoMore pins the login acme
// and the GitLab group's namespace, then starts again with neither login
// stated, as the page's third step leaves it. The pinned ids are still admitted,
// and a namespace under the group that had not sent a job is refused.
func TestALoginDroppedAfterItsPinKeepsItsIDAndCarriesNoMore(t *testing.T) {
	w := newOwnerWorld(t, []store.Binding{{Host: "github.com", Owner: "acme"}, {Host: "gitlab.com", Owner: "group"}})
	for _, bearer := range []string{w.githubToken("acme", acmeID), w.gitlabToken("group/app", "11")} {
		if status, code := w.sendRow(t, bearer, "pin"); status != http.StatusOK {
			t.Fatalf("a pinning token: %d %s", status, code)
		}
	}
	w.restart(nil)
	for name, bearer := range map[string]string{
		"acme's id":      w.githubToken("acme-renamed", acmeID),
		"the group's id": w.gitlabToken("group/app", "11"),
	} {
		if status, code := w.sendRow(t, bearer, name); status != http.StatusOK {
			t.Fatalf("%s after the login was dropped: %d %s", name, status, code)
		}
	}
	if status, code := w.sendRow(t, w.gitlabToken("group/sub/app", "12"), "new namespace"); status != http.StatusForbidden || code != codeNoTenant {
		t.Fatalf("a namespace that had not pinned, after the login was dropped: %d %s", status, code)
	}
	if carried := superCount(t, w.db, `SELECT count(*) FROM owner_bindings`); carried != 2 {
		t.Fatalf("%d ids bound, want the two pinned before", carried)
	}
}
