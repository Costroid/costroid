package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/oidc/oidctest"
	"github.com/Costroid/costroid/internal/store"
	"github.com/Costroid/costroid/internal/store/storetest"
)

var mintedKey = regexp.MustCompile(`^costroid_ik_[A-Za-z0-9_-]{43}\n$`)

func keysCommandLine(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := KeysMain(context.Background(), args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func createdKey(t *testing.T, w *ledgerWorld) (key, id string) {
	t.Helper()
	t.Setenv(envMigration, w.db.OwnerURL)
	code, stdout, stderr := keysCommandLine(t, "create", "--owner", "github-owner:"+oidctest.ID("acme"))
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !mintedKey.MatchString(stdout) {
		t.Fatalf("stdout %q is not one key", stdout)
	}
	key = strings.TrimSpace(stdout)
	if strings.Contains(stderr, key) {
		t.Fatal("the key reached stderr")
	}
	if !strings.Contains(stderr, store.KeyDigest(key)) {
		t.Fatalf("stderr %q does not name the id", stderr)
	}
	return key, store.KeyDigest(key)
}

func dumpKeys(t *testing.T, db storetest.Database) string {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, db.SuperURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	rows, err := conn.Query(ctx, `SELECT coalesce(json_agg(k), '[]')::text FROM ingest_keys k`)
	if err != nil {
		t.Fatal(err)
	}
	dump, err := pgx.CollectOneRow(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return dump
}

func TestACreatedKeyIsPrintedOnceAndStoredOnlyAsItsHash(t *testing.T) {
	w := postgresWorld(t)
	key, id := createdKey(t, w)
	dump := dumpKeys(t, w.db)
	if strings.Contains(dump, key) || strings.Contains(dump, strings.TrimPrefix(key, store.KeyPrefix)) {
		t.Fatal("the key is stored in the clear")
	}
	if !strings.Contains(dump, id) {
		t.Fatalf("no digest stored: %s", dump)
	}
}

func TestACreatedKeyWritesToItsOwnersTenantAsUnverifiedRows(t *testing.T) {
	w := postgresWorld(t)
	key, _ := createdKey(t, w)
	w.rows(key, lines(t, row("req-1", focus.Output, 100))).want(t, http.StatusOK)
	view := w.view(t, key, acmeRepo, acmePull)
	if view.Budget.Evidence {
		t.Fatalf("a key's row reached a budget: %+v", view.Budget)
	}
	beta := w.view(t, betaKey, acmeRepo, acmePull)
	if len(beta.Lines) != 0 {
		t.Fatalf("another tenant reads the row: %+v", beta)
	}
}

func TestARevokedKeyStopsAtTheNextRequest(t *testing.T) {
	w := postgresWorld(t)
	key, id := createdKey(t, w)
	body := lines(t, row("req-1", focus.Output, 100))
	w.rows(key, body).want(t, http.StatusOK)
	for range 2 {
		if code, _, stderr := keysCommandLine(t, "revoke", id); code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
	}
	if got := w.rows(key, body).want(t, http.StatusUnauthorized); got.code(t) != codeAuth {
		t.Fatalf("code %s", got.code(t))
	}
}

func TestRevokingOneKeyLeavesTheOthers(t *testing.T) {
	w := postgresWorld(t)
	_, id := createdKey(t, w)
	if code, _, stderr := keysCommandLine(t, "revoke", id); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	w.rows(acmeKey, lines(t, row("req-1", focus.Output, 100))).want(t, http.StatusOK)
}

func TestARevocationKeepsItsFirstStamp(t *testing.T) {
	w := postgresWorld(t)
	_, id := createdKey(t, w)
	if code, _, stderr := keysCommandLine(t, "revoke", id); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	first := dumpKeys(t, w.db)
	if code, _, stderr := keysCommandLine(t, "revoke", id); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if second := dumpKeys(t, w.db); second != first {
		t.Fatalf("%s became %s", first, second)
	}
}

func TestKeysRefuseWhatTheyCannotAct(t *testing.T) {
	w := postgresWorld(t)
	t.Setenv(envMigration, w.db.OwnerURL)
	unknown := strings.Repeat("c", 64)
	for name, refusal := range map[string]struct {
		args []string
		code int
	}{
		"unknown":        {[]string{"rotate"}, cli.ExitUsage},
		"no owner":       {[]string{"create"}, cli.ExitUsage},
		"malformed":      {[]string{"create", "--owner", "acme"}, cli.ExitUsage},
		"unbound owner":  {[]string{"create", "--owner", "github.com:nobody"}, cli.ExitCouldNot},
		"no id":          {[]string{"revoke"}, cli.ExitUsage},
		"unknown id":     {[]string{"revoke", unknown}, cli.ExitCouldNot},
		"a pasted key":   {[]string{"revoke", "costroid_ik_pasted-by-mistake"}, cli.ExitUsage},
		"two ids":        {[]string{"revoke", unknown, unknown}, cli.ExitUsage},
		"an upper id":    {[]string{"revoke", strings.Repeat("C", 64)}, cli.ExitUsage},
		"flag-less item": {[]string{"create", "github.com:acme"}, cli.ExitUsage},
	} {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := keysCommandLine(t, refusal.args...)
			if code != refusal.code {
				t.Fatalf("exit %d, want %d", code, refusal.code)
			}
			if stdout != "" {
				t.Fatalf("stdout %q", stdout)
			}
			if strings.Contains(stderr, "pasted-by-mistake") {
				t.Fatalf("stderr repeats the argument: %s", stderr)
			}
		})
	}
	var keys []json.RawMessage
	if err := json.Unmarshal([]byte(dumpKeys(t, w.db)), &keys); err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 {
		t.Fatalf("%d keys after only refusals, want the two fixtures", len(keys))
	}
}

func TestKeysNeedTheOwnerConnection(t *testing.T) {
	t.Setenv(envMigration, "")
	if code, _, stderr := keysCommandLine(t, "create", "--owner", "github.com:acme"); code != cli.ExitCouldNot || !strings.Contains(stderr, envMigration) {
		t.Fatalf("exit %d: %s", code, stderr)
	}
}

// TestAKeyIsCreatedForAnOwnerByItsID creates a key for each kind of owner id
// the tenant binds, and refuses an id no tenant binds or one written wrong.
func TestAKeyIsCreatedForAnOwnerByItsID(t *testing.T) {
	db := storetest.New(t)
	tenant := db.Tenant(t, "self-hosted", []store.Binding{{Host: "github.com", ID: acmeID}, {Host: "gitlab.com", ID: "4410287"}})
	ledger, err := store.Open(context.Background(), db.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	defer ledger.Close()
	t.Setenv(envMigration, db.OwnerURL)
	for _, owner := range []string{"github-owner:" + acmeID, "gitlab-namespace:4410287"} {
		code, stdout, stderr := keysCommandLine(t, "create", "--owner", owner)
		if code != 0 || !mintedKey.MatchString(stdout) {
			t.Fatalf("--owner %s: exit %d: %s", owner, code, stderr)
		}
		if got, err := ledger.TenantForKey(context.Background(), store.KeyDigest(strings.TrimSpace(stdout))); err != nil || got != tenant {
			t.Fatalf("--owner %s: the key resolves to %v, %v", owner, got, err)
		}
	}
	for owner, want := range map[string]int{
		"github-owner:" + strangerID:    cli.ExitCouldNot,
		"github-owner:acme":             cli.ExitUsage,
		"gitlab-namespace:1@github.com": cli.ExitUsage,
	} {
		code, _, stderr := keysCommandLine(t, "create", "--owner", owner)
		if code != want {
			t.Errorf("--owner %s: exit %d, want %d: %s", owner, code, want, stderr)
		}
		if want == cli.ExitCouldNot && !strings.Contains(stderr, "no tenant holds "+owner) {
			t.Errorf("--owner %s: %s", owner, stderr)
		}
	}
}
