package store_test

import (
	"context"
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Costroid/costroid/internal/store"
	"github.com/Costroid/costroid/internal/store/storetest"
	"github.com/Costroid/costroid/migrations"
)

const (
	credentialMigration = "0006_credential_basis.sql"
	protectedMigration  = "0010_protected_attestation.sql"
)

// insertExact writes an exact row naming no credential basis, as the service
// did before the rule.
const insertExact = `
INSERT INTO focus_rows (
	tenant_id, row_id, billing_currency, service_category, sku_meter, consumed_unit, consumed_quantity,
	list_cost, effective_cost, charge_period_start, charge_period_end, cost_basis, cost_source,
	attribution_grade, enforcement_grade, run_identity, document)
VALUES (costroid_tenant(), $1, 'USD', 'AI and Machine Learning', 'output', 'Tokens', 100, 1, 1,
	'2026-11-01T10:00:00Z', '2026-11-01T10:00:01Z', 'measured', 'agent_stream', 'exact', 'none',
	'token_verified', '{}')`

// migrationsBefore is the schema as it stood before the migration named: a
// later migration can depend on it.
func migrationsBefore(t *testing.T, first string) fstest.MapFS {
	t.Helper()
	names, err := fs.Glob(migrations.Files, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{}
	for _, name := range names {
		if name >= first {
			continue
		}
		data, err := fs.ReadFile(migrations.Files, name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	return files
}

func TestAnExactRowStoredBeforeTheMintedRuleKeepsItsGradeAndANewOneCannot(t *testing.T) {
	db := storetest.Empty(t)
	ctx := context.Background()
	if err := store.MigrateFrom(ctx, db.OwnerURL, migrationsBefore(t, credentialMigration)); err != nil {
		t.Fatal(err)
	}
	tenant := db.Tenant(t, "acme", []store.Binding{{Host: "github.com", Owner: "acme"}})
	conn, err := pgx.Connect(ctx, db.OwnerURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, `SELECT set_config('costroid.tenant_id', $1, false)`, tenant.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, insertExact, rowID(1)); err != nil {
		t.Fatal(err)
	}

	if err := store.Migrate(ctx, db.OwnerURL); err != nil {
		t.Fatalf("the migration refused a row stored before it: %v", err)
	}
	var grade string
	if err := conn.QueryRow(ctx, `SELECT attribution_grade FROM focus_rows WHERE row_id = $1`, rowID(1)).Scan(&grade); err != nil {
		t.Fatal(err)
	}
	if grade != "exact" {
		t.Fatalf("a stored row was regraded to %q", grade)
	}
	_, err = conn.Exec(ctx, insertExact, rowID(2))
	requireSQLState(t, err, checkViolation)
}

// minted is an attestation of key for run's first attempt, from a protected
// run of the default branch numbered after it, so each run's key has an
// attesting run of its own.
func minted(key, run string) store.MintedCredential {
	return store.MintedCredential{
		KeySHA256: key, Repository: "github.com/acme/widgets", RunID: run, RunAttempt: "1",
		HeadSHA:        "1d4e7a90c3b25f8866a0e4d17c92b35fa8e6d071",
		AttestingRunID: "9" + run, AttestingRunAttempt: "1", AttestingRef: "refs/heads/main",
	}
}

func TestAnAttestationIsStoredOnceAndNeverMovedToAnotherRun(t *testing.T) {
	db := storetest.New(t)
	s := open(t, db)
	ctx := context.Background()
	a, b := tenants(t, db)
	key := rowID(1)
	if err := s.Attest(ctx, a, minted(key, "1")); err != nil {
		t.Fatal(err)
	}
	if err := s.Attest(ctx, a, minted(key, "1")); err != nil {
		t.Fatalf("the same attestation again: %v", err)
	}
	if err := s.Attest(ctx, a, minted(key, "2")); !errors.Is(err, store.ErrAttestedElsewhere) {
		t.Fatalf("another run for a stored key: %v", err)
	}
	found, err := s.MintedCredentials(ctx, a, []string{key, rowID(2)})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[key] != minted(key, "1") {
		t.Fatalf("%+v", found)
	}
	other, err := s.MintedCredentials(ctx, b, []string{key})
	if err != nil || len(other) != 0 {
		t.Fatalf("another tenant read the attestation: %+v, %v", other, err)
	}
	if err := s.Attest(ctx, b, minted(key, "2")); err != nil {
		t.Fatalf("another tenant's attestation of the same id: %v", err)
	}
}

// TestAnAttestingRunAttestsOnce holds an attesting run, in any attempt, to one
// attestation. Any other from it is ErrAttestingRunUsed, and that refusal
// comes first where the key's own applies too. The same attestation from a
// later attempt restates it. The database holds the rule for one attempt, the
// key's rule and the run an attestation must name, and lets the service's
// role change no row.
func TestAnAttestingRunAttestsOnce(t *testing.T) {
	db := storetest.New(t)
	s := open(t, db)
	ctx := context.Background()
	a, _ := tenants(t, db)
	first := minted(rowID(11), "1")
	if err := s.Attest(ctx, a, first); err != nil {
		t.Fatal(err)
	}
	change := func(edit func(*store.MintedCredential)) store.MintedCredential {
		changed := first
		edit(&changed)
		return changed
	}
	for name, tc := range map[string]struct {
		minted store.MintedCredential
		want   error
	}{
		"another key":                       {change(func(m *store.MintedCredential) { m.KeySHA256 = rowID(12) }), store.ErrAttestingRunUsed},
		"the same key with another head":    {change(func(m *store.MintedCredential) { m.HeadSHA = rowID(13)[:40] }), store.ErrAttestingRunUsed},
		"the same key for another attempt":  {change(func(m *store.MintedCredential) { m.RunAttempt = "2" }), store.ErrAttestingRunUsed},
		"the same key from a later attempt": {change(func(m *store.MintedCredential) { m.AttestingRunAttempt = "2" }), nil},
		"another key from a later attempt":  {change(func(m *store.MintedCredential) { m.KeySHA256, m.AttestingRunAttempt = rowID(12), "2" }), store.ErrAttestingRunUsed},
	} {
		if err := s.Attest(ctx, a, tc.minted); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}

	conn := connect(t, db.AppURL)
	for name, statement := range map[string]struct{ sql, state string }{
		"a second attestation from the run": {`INSERT INTO credential_attestations (tenant_id, key_sha256, repo, workflow_run_id, run_attempt, head_sha, attesting_run_id, attesting_run_attempt, attesting_ref)
			VALUES (costroid_tenant(), '` + rowID(14) + `', 'github.com/acme/widgets', '3', '1', '` + rowID(15)[:40] + `', '91', '1', 'refs/heads/main')`, uniqueViolation},
		"a run that attests itself": {`INSERT INTO credential_attestations (tenant_id, key_sha256, repo, workflow_run_id, run_attempt, head_sha, attesting_run_id, attesting_run_attempt, attesting_ref)
			VALUES (costroid_tenant(), '` + rowID(16) + `', 'github.com/acme/widgets', '95', '1', '` + rowID(15)[:40] + `', '95', '1', 'refs/heads/main')`, checkViolation},
		"a tag's run": {`INSERT INTO credential_attestations (tenant_id, key_sha256, repo, workflow_run_id, run_attempt, head_sha, attesting_run_id, attesting_run_attempt, attesting_ref)
			VALUES (costroid_tenant(), '` + rowID(17) + `', 'github.com/acme/widgets', '3', '1', '` + rowID(15)[:40] + `', '96', '1', 'refs/tags/v1')`, checkViolation},
		"an update": {`UPDATE credential_attestations SET workflow_run_id = '4'`, insufficientPrivilege},
		"a delete":  {`DELETE FROM credential_attestations`, insufficientPrivilege},
	} {
		err := inTenant(t, conn, a, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, statement.sql)
			return err
		})
		if err == nil {
			t.Errorf("%s was taken", name)
			continue
		}
		requireSQLState(t, err, statement.state)
	}
}

// TestALedgerTakesTheSameAttestationFromALaterAttemptOfItsAttestingRun stores
// an attestation from the first attempt of its attesting run, then takes the
// same attestation, its pull requests in another order, from the second and
// the third attempt, as from a mint job run again. Each changes nothing: the
// ledger holds the first, which names the attempt that sent it.
func TestALedgerTakesTheSameAttestationFromALaterAttemptOfItsAttestingRun(t *testing.T) {
	db := storetest.New(t)
	s := open(t, db)
	ctx := context.Background()
	a, _ := tenants(t, db)
	key := rowID(41)
	first := minted(key, "1")
	first.PullRequests = store.PullRequestsOf([]string{"7", "12"})
	if err := s.Attest(ctx, a, first); err != nil {
		t.Fatal(err)
	}
	for _, attempt := range []string{"2", "3"} {
		again := minted(key, "1")
		again.PullRequests = store.PullRequestsOf([]string{"12", "7"})
		again.AttestingRunAttempt = attempt
		if err := s.Attest(ctx, a, again); err != nil {
			t.Errorf("the same attestation from attempt %s of the attesting run: %v", attempt, err)
		}
	}
	found, err := s.MintedCredentials(ctx, a, []string{key})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[key] != first {
		t.Fatalf("the ledger holds %+v, want the first attestation, %+v", found, first)
	}
}

// TestALedgerRefusesAnotherStatementFromALaterAttemptOfTheAttestingRun stores
// an attestation from the first attempt of its attesting run. Any other from
// a later attempt of that run, another key, the key for another run or
// attempt, at another head or with other pull requests, is ErrAttestingRunUsed
// and names the attempt whose attestation stands, and nothing of it is kept.
// The key from another attesting run is ErrAttestedElsewhere. Another key
// from a later attempt that races the first attempt's attestation waits for
// it, and is refused.
func TestALedgerRefusesAnotherStatementFromALaterAttemptOfTheAttestingRun(t *testing.T) {
	db := storetest.New(t)
	s := open(t, db)
	ctx := context.Background()
	a, _ := tenants(t, db)
	first := minted(rowID(51), "1")
	if err := s.Attest(ctx, a, first); err != nil {
		t.Fatal(err)
	}
	later := func(edit func(*store.MintedCredential)) store.MintedCredential {
		changed := first
		changed.AttestingRunAttempt = "2"
		edit(&changed)
		return changed
	}
	for name, sent := range map[string]store.MintedCredential{
		"another key":                      later(func(m *store.MintedCredential) { m.KeySHA256 = rowID(52) }),
		"the same key for another run":     later(func(m *store.MintedCredential) { m.RunID = "2" }),
		"the same key for another attempt": later(func(m *store.MintedCredential) { m.RunAttempt = "2" }),
		"the same key at another head":     later(func(m *store.MintedCredential) { m.HeadSHA = rowID(53)[:40] }),
		"the same key with a pull request": later(func(m *store.MintedCredential) { m.PullRequests = store.PullRequestsOf([]string{"7"}) }),
	} {
		var used store.AttestingRunUsed
		if err := s.Attest(ctx, a, sent); !errors.As(err, &used) || !errors.Is(err, store.ErrAttestingRunUsed) || used.Attempt != "1" {
			t.Errorf("%s from a later attempt: %v, attempt %q; want the attesting run's refusal naming attempt 1", name, err, used.Attempt)
		}
	}
	found, err := s.MintedCredentials(ctx, a, []string{first.KeySHA256, rowID(52)})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[first.KeySHA256] != first {
		t.Fatalf("the ledger holds %+v, want the first attestation alone", found)
	}
	elsewhere := first
	elsewhere.AttestingRunID = "81"
	if err := s.Attest(ctx, a, elsewhere); !errors.Is(err, store.ErrAttestedElsewhere) {
		t.Errorf("the key from another attesting run: %v, want %v", err, store.ErrAttestedElsewhere)
	}

	// Another transaction holds the attesting run's lock and has written its
	// first attempt's attestation, not yet committed, as a racing request
	// would. The second attempt's attestation of another key waits on that
	// transaction, then reads what it wrote and is refused.
	racing, second := minted(rowID(61), "6"), minted(rowID(62), "6")
	second.AttestingRunAttempt = "2"
	lock := store.AttestingRunLock(a, racing.Repository, racing.AttestingRunID)
	conn := connect(t, db.AppURL)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL costroid.tenant_id = '`+a.String()+`'`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, lock); err != nil {
		t.Fatal(err)
	}
	storeAsBefore(t, tx, racing)
	done := make(chan error, 1)
	go func() { done <- s.Attest(ctx, a, second) }()
	watch := connect(t, db.AppURL)
	for waiting := false; !waiting; {
		select {
		case err := <-done:
			t.Fatalf("the second attempt's attestation of another key ended while the first attempt's was being written: %v", err)
		default:
		}
		if err := watch.QueryRow(ctx, waitingOnLock, int64(uint32(lock>>32)), int64(uint32(lock))).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Millisecond)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var used store.AttestingRunUsed
	if err := <-done; !errors.As(err, &used) || used.Attempt != "1" {
		t.Errorf("the second attempt's attestation of another key, after the first attempt's: %v, want the attesting run's refusal naming attempt 1", err)
	}
	if stored, err := s.MintedCredentials(ctx, a, []string{racing.KeySHA256, second.KeySHA256}); err != nil || len(stored) != 1 {
		t.Errorf("the ledger holds %d of the two racing keys, %v; want the first alone", len(stored), err)
	}
}

// waitingOnLock reports whether a session of this database waits for the
// advisory lock whose key's high and low 32 bits are given.
const waitingOnLock = `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE locktype = 'advisory' AND NOT granted
	AND database = (SELECT oid FROM pg_database WHERE datname = current_database())
	AND classid::bigint = $1 AND objid::bigint = $2 AND objsubid = 1)`

// storeAsBefore writes an attestation as releases before the attesting run's
// lock stored one: a row of its own for each attesting run and attempt.
func storeAsBefore(t *testing.T, tx pgx.Tx, m store.MintedCredential) {
	t.Helper()
	_, err := tx.Exec(context.Background(), `INSERT INTO credential_attestations (tenant_id, key_sha256, repo, workflow_run_id, run_attempt, head_sha,
	attesting_run_id, attesting_run_attempt, attesting_ref) VALUES (costroid_tenant(), $1, $2, $3, $4, $5, $6, $7, $8)`,
		m.KeySHA256, m.Repository, m.RunID, m.RunAttempt, m.HeadSHA, m.AttestingRunID, m.AttestingRunAttempt, m.AttestingRef)
	if err != nil {
		t.Fatal(err)
	}
}

// TestALedgerThatHoldsTwoKeysOfOneAttestingRunTakesNoThird holds a ledger
// that a release before this one wrote: two keys, each attested by its own
// attempt of one attesting run, as those releases stored them. Each of the
// two, sent again from any attempt of that run, is answered as the first was
// and changes nothing. Any third statement from the run, a third key or one
// of the two keys otherwise, is refused with the attesting run's refusal,
// which names the run's first attempt, and nothing of it is kept.
func TestALedgerThatHoldsTwoKeysOfOneAttestingRunTakesNoThird(t *testing.T) {
	db := storetest.New(t)
	s := open(t, db)
	ctx := context.Background()
	a, _ := tenants(t, db)
	first, second := minted(rowID(71), "7"), minted(rowID(72), "7")
	second.AttestingRunAttempt = "2"
	conn := connect(t, db.AppURL)
	if err := inTenant(t, conn, a, func(tx pgx.Tx) error {
		storeAsBefore(t, tx, first)
		storeAsBefore(t, tx, second)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, held := range []store.MintedCredential{first, second} {
		for _, attempt := range []string{"1", "2", "3"} {
			again := held
			again.AttestingRunAttempt = attempt
			if err := s.Attest(ctx, a, again); err != nil {
				t.Errorf("key %s again from attempt %s of the attesting run: %v", held.KeySHA256[60:], attempt, err)
			}
		}
	}
	third := minted(rowID(73), "7")
	otherwise := first
	otherwise.HeadSHA = rowID(74)[:40]
	for _, sent := range []store.MintedCredential{third, otherwise} {
		for _, attempt := range []string{"1", "2", "3"} {
			sent.AttestingRunAttempt = attempt
			var used store.AttestingRunUsed
			if err := s.Attest(ctx, a, sent); !errors.As(err, &used) || used.Attempt != "1" {
				t.Errorf("key %s at head %s from attempt %s: %v, want the attesting run's refusal naming attempt 1", sent.KeySHA256[60:], sent.HeadSHA[:7], attempt, err)
			}
		}
	}
	found, err := s.MintedCredentials(ctx, a, []string{first.KeySHA256, second.KeySHA256, third.KeySHA256})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 || found[first.KeySHA256] != first || found[second.KeySHA256] != second {
		t.Fatalf("the ledger holds %+v, want the two keys as they were stored", found)
	}
}

// TestAttestationsAnEnvironmentSentReachNoReading stores a key, its exact row
// and its count as the service did when a job in the gateway's environment
// attested them, then migrates. The service's role can no longer read either
// table, and no attestation or count of them reaches a reading: the count
// lets no rule pass. The row keeps the grade it was stored with.
func TestAttestationsAnEnvironmentSentReachNoReading(t *testing.T) {
	db := storetest.Empty(t)
	ctx := context.Background()
	if err := store.MigrateFrom(ctx, db.OwnerURL, migrationsBefore(t, protectedMigration)); err != nil {
		t.Fatal(err)
	}
	a := db.Tenant(t, "acme", []store.Binding{{Host: "github.com", Owner: "acme"}})
	key := rowID(21)
	owner := connect(t, db.OwnerURL)
	if _, err := owner.Exec(ctx, `SELECT set_config('costroid.tenant_id', $1, false)`, a.String()); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO minted_credentials (tenant_id, key_sha256, repo, workflow_run_id, run_attempt, environment)
			VALUES (costroid_tenant(), '` + key + `', 'github.com/acme/widgets', '1', '1', 'costroid-gateway')`,
		`INSERT INTO gateway_spend (tenant_id, key_sha256, usd) VALUES (costroid_tenant(), '` + key + `', 0.01)`,
	} {
		if _, err := owner.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Migrate(ctx, db.OwnerURL); err != nil {
		t.Fatal(err)
	}
	s := open(t, db)
	if _, err := s.Ingest(ctx, a, batch(runRow(rowID(22), "0.01", key, "1", "1"))); err != nil {
		t.Fatal(err)
	}
	if rows, usd := gatewaySpend(t, s, a); rows != 0 || usd != "0" {
		t.Fatalf("an environment's count reached the reading: %d rows, USD %s", rows, usd)
	}
	if found, err := s.MintedCredentials(ctx, a, []string{key}); err != nil || len(found) != 0 {
		t.Fatalf("an environment's attestation was read: %+v, %v", found, err)
	}
	conn := connect(t, db.AppURL)
	for _, table := range []string{"minted_credentials", "gateway_spend"} {
		err := inTenant(t, conn, a, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `SELECT count(*) FROM `+table)
			return err
		})
		requireSQLState(t, err, insufficientPrivilege)
	}
}
