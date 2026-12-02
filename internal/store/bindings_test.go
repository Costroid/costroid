package store_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Costroid/costroid/internal/store"
	"github.com/Costroid/costroid/internal/store/storetest"
)

const (
	ownerID    = "7204411"
	strangerID = "5550123"
	// ownerBindingMigration is the migration that binds owners by id.
	ownerBindingMigration = "0015_owner_bindings.sql"
)

// acmeOwner is a token's owner acme, numbered id.
func acmeOwner(id string) store.Owner {
	return store.Owner{Host: "github.com", ID: id, Name: "acme", Login: "acme", Carry: true}
}

// TestAnUpgradedLedgerBoundByLoginAdmitsItsJobsPinsTheFirstTokenAndRefusesASecondOwner
// migrates a ledger that bound its owner by login and holds a row, as the
// release before owner ids left it. Its owner's next token is admitted and
// pins the owner's id, the row still reads, and a token of another account
// under the same login is refused.
func TestAnUpgradedLedgerBoundByLoginAdmitsItsJobsPinsTheFirstTokenAndRefusesASecondOwner(t *testing.T) {
	db := storetest.Empty(t)
	ctx := context.Background()
	if err := store.MigrateFrom(ctx, db.OwnerURL, migrationsBefore(t, ownerBindingMigration)); err != nil {
		t.Fatal(err)
	}
	tenant := db.Tenant(t, "self-hosted", []store.Binding{{Host: "github.com", Owner: "acme"}})
	s := open(t, db)
	if _, err := s.Ingest(ctx, tenant, batch(record(rowID(1), "1", "exact", "token_verified"))); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx, db.OwnerURL); err != nil {
		t.Fatal(err)
	}
	first, err := s.TenantForOwnerID(ctx, acmeOwner(ownerID))
	if err != nil || first.Tenant != tenant || first.Pinned != "github.com:acme" {
		t.Fatalf("the owner's first token after the upgrade: %+v, %v", first, err)
	}
	next, err := s.TenantForOwnerID(ctx, acmeOwner(ownerID))
	if err != nil || next.Tenant != tenant || next.Pinned != "" {
		t.Fatalf("its next token: %+v, %v", next, err)
	}
	var held *store.LoginHeldError
	if _, err := s.TenantForOwnerID(ctx, acmeOwner(strangerID)); !errors.As(err, &held) || held.HeldID != ownerID {
		t.Fatalf("another account under the login: %v", err)
	}
	lines, err := s.PullRequest(ctx, tenant, repoA, prA)
	if err != nil || len(lines) != 1 || lines[0].Rows != 1 {
		t.Fatalf("the row stored before the upgrade: %+v, %v", lines, err)
	}
}

// TestTheOwnerBindingMigrationRewritesNoRowOfAMillion migrates a ledger of a
// million rows across the owner binding migration, which touches no table of
// rows, and logs the time it took.
func TestTheOwnerBindingMigrationRewritesNoRowOfAMillion(t *testing.T) {
	db := storetest.Empty(t)
	ctx := context.Background()
	if err := store.MigrateFrom(ctx, db.OwnerURL, migrationsBefore(t, ownerBindingMigration)); err != nil {
		t.Fatal(err)
	}
	tenant := db.Tenant(t, "self-hosted", []store.Binding{{Host: "github.com", Owner: "acme"}})
	owner := connect(t, db.OwnerURL)
	err := inTenant(t, owner, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO focus_rows (tenant_id, row_id, billing_currency, service_category, sku_meter, consumed_unit,
				consumed_quantity, list_cost, effective_cost, charge_period_start, charge_period_end, cost_basis,
				cost_source, attribution_grade, enforcement_grade, run_identity, repo, pr, document)
			SELECT costroid_tenant(), encode(sha256(i::text::bytea), 'hex'), 'USD', 'AI and Machine Learning', 'output',
				'Tokens', 1, 0.000015, 0.000015, timestamptz '2026-11-01', timestamptz '2026-11-01 00:00:01', 'measured',
				'agent_stream', 'windowed', 'agent-flag', 'token_verified', 'github.com/acme/widgets', (i % 1000)::text, '{}'
			FROM generate_series(1, 1000000) AS i`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	super := connect(t, db.SuperURL)
	file := func() (node int64) {
		if err := super.QueryRow(ctx, `SELECT pg_relation_filenode('focus_rows')::bigint`).Scan(&node); err != nil {
			t.Fatal(err)
		}
		return node
	}
	before := file()
	started := time.Now()
	if err := store.Migrate(ctx, db.OwnerURL); err != nil {
		t.Fatal(err)
	}
	took := time.Since(started)
	t.Logf("the owner binding migration took %s on 1000000 rows", took.Round(time.Millisecond))
	if after := file(); after != before {
		t.Fatalf("focus_rows was rewritten: file %d, then %d", before, after)
	}
	var rows int
	if err := super.QueryRow(ctx, `SELECT count(*) FROM focus_rows`).Scan(&rows); err != nil || rows != 1_000_000 {
		t.Fatalf("%d rows after the migration, %v", rows, err)
	}
}

// TestTwoTokensRacingToPinOneLoginPinOneID sends tokens of two owner ids
// under one login at once. One id pins the login, every token of it is
// admitted, and every token of the other is refused for the id the login holds.
func TestTwoTokensRacingToPinOneLoginPinOneID(t *testing.T) {
	db := storetest.New(t)
	ctx := context.Background()
	tenant := db.Tenant(t, "self-hosted", []store.Binding{{Host: "github.com", Owner: "acme"}})
	s := open(t, db)
	const senders = 16
	type outcome struct {
		id        string
		admission store.Admission
		err       error
	}
	outcomes := make(chan outcome, senders)
	start := make(chan struct{})
	var wait sync.WaitGroup
	for i := range senders {
		id := []string{ownerID, strangerID}[i%2]
		wait.Go(func() {
			<-start
			admission, err := s.TenantForOwnerID(ctx, acmeOwner(id))
			outcomes <- outcome{id, admission, err}
		})
	}
	close(start)
	wait.Wait()
	close(outcomes)
	winner, pins := "", 0
	var refused []outcome
	for got := range outcomes {
		var held *store.LoginHeldError
		switch {
		case errors.As(got.err, &held):
			refused = append(refused, got)
		case got.err != nil:
			t.Fatalf("a token of %s: %v", got.id, got.err)
		case winner != "" && got.id != winner:
			t.Fatalf("tokens of both %s and %s were admitted", winner, got.id)
		default:
			winner = got.id
			if got.admission.Tenant != tenant {
				t.Fatalf("admitted to %s, want %s", got.admission.Tenant, tenant)
			}
			if got.admission.Pinned != "" {
				pins++
			}
		}
	}
	if winner == "" || pins != 1 || len(refused) != senders/2 {
		t.Fatalf("winner %q, %d pins, %d refused", winner, pins, len(refused))
	}
	for _, got := range refused {
		var held *store.LoginHeldError
		errors.As(got.err, &held)
		if got.id == winner || held.HeldID != winner {
			t.Fatalf("a token of %s was refused for %q", got.id, held.HeldID)
		}
	}
}

// TestASecondPinWaitsForTheFirstAndReadsItsID pins a login in a transaction
// left open, as a token whose pin has not committed yet, and pins it to
// another id from a second connection meanwhile. The second waits on the
// login's lock, then answers the id the first pinned, with no error.
func TestASecondPinWaitsForTheFirstAndReadsItsID(t *testing.T) {
	db := storetest.New(t)
	ctx := context.Background()
	db.Tenant(t, "self-hosted", []store.Binding{{Host: "github.com", Owner: "acme"}})
	first, second := connect(t, db.AppURL), connect(t, db.AppURL)
	pin := `SELECT held_key FROM costroid_pin_owner('github.com:acme', 'acme', $1)`
	open, err := first.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = open.Rollback(ctx) }()
	var held string
	if err := open.QueryRow(ctx, pin, "github.com#"+ownerID).Scan(&held); err != nil {
		t.Fatal(err)
	}
	answered := make(chan error, 1)
	go func() {
		answered <- second.QueryRow(ctx, pin, "github.com#"+strangerID).Scan(&held)
	}()
	select {
	case err := <-answered:
		t.Fatalf("the second pin answered before the first committed: %q, %v", held, err)
	case <-time.After(500 * time.Millisecond):
	}
	if err := open.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-answered; err != nil || held != "github.com#"+ownerID {
		t.Fatalf("the second pin answered %q, %v", held, err)
	}
}

// TestTheApplicationRoleCanPinOnlyACarriedLogin holds the service's role to
// what a pin needs. It reads a binding by its key and cannot write, change or
// remove one. Through the pin function it binds an id only to a login binding
// the ledger holds, under that login's own name and host, once for each name,
// and the function puts back the caller's lookup and tenant settings. No
// other role may call it.
func TestTheApplicationRoleCanPinOnlyACarriedLogin(t *testing.T) {
	db := storetest.New(t)
	ctx := context.Background()
	a, b := tenants(t, db)
	app := connect(t, db.AppURL)
	for _, statement := range []string{
		`INSERT INTO owner_bindings (binding_key, tenant_id) VALUES ('github.com#42', '` + a.String() + `')`,
		`UPDATE owner_bindings SET tenant_id = '` + b.String() + `'`,
		`DELETE FROM owner_bindings`,
		`UPDATE tenant_bindings SET tenant_id = '` + b.String() + `'`,
		`DELETE FROM tenant_bindings`,
	} {
		err := inTenant(t, app, a, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, statement)
			return err
		})
		requireSQLState(t, err, insufficientPrivilege)
	}
	pin := func(login, name, key string) (tenant, held *string) {
		t.Helper()
		err := pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `SELECT set_config('costroid.lookup', 'github.com#77', true)`); err != nil {
				return err
			}
			err := tx.QueryRow(ctx, `SELECT tenant::text, held_key FROM costroid_pin_owner($1, $2, $3)`, login, name, key).Scan(&tenant, &held)
			if errors.Is(err, pgx.ErrNoRows) {
				err = nil
			}
			if err != nil {
				return err
			}
			var lookup, set string
			if err := tx.QueryRow(ctx, `SELECT current_setting('costroid.lookup'), coalesce(current_setting('costroid.tenant_id', true), '')`).Scan(&lookup, &set); err != nil {
				return err
			}
			if lookup != "github.com#77" || set != "" {
				t.Errorf("after a pin the caller's lookup is %q and its tenant %q", lookup, set)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return tenant, held
	}
	for name, call := range map[string][3]string{
		"a login the ledger does not hold": {"github.com:nobody", "nobody", "github.com#42"},
		"a name not under the login":       {"github.com:acme", "beta", "github.com#42"},
		"a name that only begins the same": {"github.com:acme", "acmex", "github.com#42"},
		"an id on another host":            {"github.com:acme", "acme", "gitlab.com#42"},
		"a login key that names no host":   {"acme", "acme", "github.com#42"},
	} {
		if tenant, _ := pin(call[0], call[1], call[2]); tenant != nil {
			t.Errorf("%s: pinned to tenant %s", name, *tenant)
		}
	}
	if tenant, held := pin("github.com:acme", "acme", "github.com#42"); tenant == nil || *tenant != a.String() || held == nil || *held != "github.com#42" {
		t.Fatalf("the carried login's first pin: %v %v", tenant, held)
	}
	if _, held := pin("github.com:acme", "acme", "github.com#43"); held == nil || *held != "github.com#42" {
		t.Fatalf("a second id for the same name: %v", held)
	}
	if count := ownerBindings(t, db); count != 1 {
		t.Fatalf("%d id bindings after one pin", count)
	}
	var public bool
	if err := connect(t, db.SuperURL).QueryRow(ctx, `SELECT has_function_privilege('public', 'costroid_pin_owner(text, text, text)', 'EXECUTE')`).Scan(&public); err != nil || public {
		t.Fatalf("every role may pin: %t, %v", public, err)
	}
}

func ownerBindings(t *testing.T, db storetest.Database) int {
	t.Helper()
	var count int
	if err := connect(t, db.SuperURL).QueryRow(context.Background(), `SELECT count(*) FROM owner_bindings`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

// TestALoginBindingListsItsPins reads the bindings by login of a tenant, each
// with the names its tokens carried over, as start logs them.
func TestALoginBindingListsItsPins(t *testing.T) {
	db := storetest.New(t)
	ctx := context.Background()
	tenant := db.Tenant(t, "self-hosted", []store.Binding{{Host: "gitlab.com", Owner: "group"}, {Host: "github.com", Owner: "acme"}, {Host: "github.com", ID: "9"}})
	s := open(t, db)
	for _, owner := range []store.Owner{
		{Host: "gitlab.com", ID: "12", Name: "group/sub", Login: "group", Carry: true},
		{Host: "gitlab.com", ID: "11", Name: "group", Login: "group", Carry: true},
	} {
		if _, err := s.TenantForOwnerID(ctx, owner); err != nil {
			t.Fatal(err)
		}
	}
	bindings, err := s.LoginBindings(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, binding := range bindings {
		names := []string{binding.Key}
		for _, pin := range binding.Pins {
			if pin.At.IsZero() {
				t.Errorf("%s pinned %s at no time", binding.Key, pin.Name)
			}
			names = append(names, pin.Name+"="+pin.ID)
		}
		got = append(got, strings.Join(names, " "))
	}
	want := []string{"github.com:acme", "gitlab.com:group group=11 group/sub=12"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got %q, want %q", got, want)
	}
}
