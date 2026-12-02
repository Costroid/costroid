package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Costroid/costroid/internal/store"
	"github.com/Costroid/costroid/internal/store/storetest"
)

// runRow is an exact row of run and attempt in repoA's pull request prA, naming
// key as its credential, as the service writes one.
func runRow(id, list, key, run, attempt string) store.Record {
	r := record(id, list, "exact", "token_verified")
	r.Row.SubAccountID = &key
	r.Row.Tags[store.TagWorkflowRunID] = run
	r.RunAttempt = attempt
	return r
}

func gatewaySpend(t *testing.T, s *store.Store, tenant store.TenantID) (int64, string) {
	t.Helper()
	rows, usd, err := s.GatewaySpend(context.Background(), tenant, store.Repo{Name: repoA}, prA)
	if err != nil {
		t.Fatal(err)
	}
	return rows, usd.String()
}

// spent is a figure for key's attestation, from a closing run numbered after
// the run, so each run's key has a closing run of its own.
func spent(key store.MintedCredential, figure string) store.AttestedSpend {
	return store.AttestedSpend{Key: key, Spend: figure, AttestingRunID: "8" + key.RunID, AttestingRunAttempt: "1"}
}

func TestSpendIsKeptForAnAttestedKey(t *testing.T) {
	db := storetest.New(t)
	s := open(t, db)
	ctx := context.Background()
	a, b := tenants(t, db)
	first, second, elsewhere := rowID(501), rowID(502), rowID(503)
	for _, key := range []store.MintedCredential{minted(first, "1"), minted(second, "2"), minted(elsewhere, "3")} {
		if err := s.Attest(ctx, a, key); err != nil {
			t.Fatal(err)
		}
	}
	shared := record(rowID(5), "4", "windowed", "token_verified")
	shared.CredentialBasis = store.CredentialStated
	shared.Row.SubAccountID = &first
	_, err := s.Ingest(ctx, a, batch(
		runRow(rowID(1), "0.1", first, "1", "1"),
		runRow(rowID(2), "0.2", first, "1", "1"),
		runRow(rowID(3), "0.3", second, "2", "1"),
		runRow(rowID(4), "8", elsewhere, "1", "1"),
		shared,
	))
	if err != nil {
		t.Fatal(err)
	}
	if rows, usd := gatewaySpend(t, s, a); rows != 0 || usd != "0" {
		t.Fatalf("before any attestation: %d rows, USD %s", rows, usd)
	}

	if err := s.AttestSpend(ctx, a, spent(minted(first, "1"), "0.5")); err != nil {
		t.Fatal(err)
	}
	if rows, usd := gatewaySpend(t, s, a); rows != 2 || usd != "0.5" {
		t.Fatalf("one key's count: %d rows, USD %s", rows, usd)
	}
	if err := s.AttestSpend(ctx, a, spent(minted(second, "2"), "0.700000000001")); err != nil {
		t.Fatal(err)
	}
	if err := s.AttestSpend(ctx, a, spent(minted(elsewhere, "3"), "90")); err != nil {
		t.Fatal(err)
	}
	// The row naming elsewhere's key belongs to run 1, which that key was not
	// minted for, and the shared row only states first's key. Neither counts,
	// and elsewhere's figure stays out of the sum.
	if rows, usd := gatewaySpend(t, s, a); rows != 3 || usd != "1.200000000001" {
		t.Fatalf("two keys, each once: %d rows, USD %s", rows, usd)
	}
	if rows, usd := gatewaySpend(t, s, b); rows != 0 || usd != "0" {
		t.Fatalf("another tenant read %d rows, USD %s", rows, usd)
	}

	conn := connect(t, db.AppURL)
	for _, statement := range []string{
		`UPDATE credential_spend SET spend = '9'`,
		`UPDATE credential_spend SET tenant_id = gen_random_uuid()`,
		`DELETE FROM credential_spend`,
	} {
		err := inTenant(t, conn, a, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, statement)
			return err
		})
		requireSQLState(t, err, insufficientPrivilege)
	}
}

// sentBy is a figure for key's attestation from the closing run and attempt
// named.
func sentBy(key store.MintedCredential, figure, closingRun, closingAttempt string) store.AttestedSpend {
	return store.AttestedSpend{Key: key, Spend: figure, AttestingRunID: closingRun, AttestingRunAttempt: closingAttempt}
}

// heldSpend reads the figure the key holds and the closing run and attempt
// that wrote it, past row level security.
func heldSpend(t *testing.T, db storetest.Database, key string) string {
	t.Helper()
	var spend, run, attempt string
	err := connect(t, db.SuperURL).QueryRow(context.Background(),
		`SELECT spend, attesting_run_id, attesting_run_attempt FROM credential_spend WHERE key_sha256 = $1`, key).Scan(&spend, &run, &attempt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "none"
	}
	if err != nil {
		t.Fatal(err)
	}
	return spend + " from " + run + "/" + attempt
}

// TestASpendSentAgainIsAnsweredByTheFigureTheKeyHolds holds a key to its
// first figure, whichever closing run sends the next. The same string for
// the run and attempt the key is for is answered as the first was: from the
// closing run and attempt that wrote it, from another attempt of that run,
// from another closing run, and from a closing run that has written another
// key's figure. Another string from any of them is ErrSpendHeld, the same
// number at another scale included. A spend for an attempt the key is not
// attested for is ErrNotMinted, before the figure the key holds is read.
func TestASpendSentAgainIsAnsweredByTheFigureTheKeyHolds(t *testing.T) {
	db := storetest.New(t)
	s := open(t, db)
	ctx := context.Background()
	a, _ := tenants(t, db)
	key, another := minted(rowID(801), "1"), minted(rowID(802), "2")
	for _, m := range []store.MintedCredential{key, another} {
		if err := s.Attest(ctx, a, m); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Ingest(ctx, a, batch(runRow(rowID(1), "0.1", key.KeySHA256, "1", "1"))); err != nil {
		t.Fatal(err)
	}
	if err := s.AttestSpend(ctx, a, sentBy(key, "0.412", "81", "1")); err != nil {
		t.Fatal(err)
	}
	if err := s.AttestSpend(ctx, a, sentBy(another, "0.1", "77", "1")); err != nil {
		t.Fatal(err)
	}
	nextAttempt := key
	nextAttempt.RunAttempt = "2"
	closers := []struct{ name, run, attempt string }{
		{"the closing run and attempt that wrote it", "81", "1"},
		{"another attempt of that closing run", "81", "2"},
		{"another closing run", "78", "1"},
		{"a closing run that wrote another key's figure", "77", "1"},
	}
	for _, closer := range closers {
		for _, tc := range []struct {
			key    store.MintedCredential
			figure string
			want   error
		}{
			{key, "0.412", nil},
			{key, "0.519", store.ErrSpendHeld},
			{key, "0.4120", store.ErrSpendHeld},
			{nextAttempt, "0.412", store.ErrNotMinted},
			{nextAttempt, "0.519", store.ErrNotMinted},
			{minted(rowID(803), "3"), "0.412", store.ErrNotMinted},
		} {
			err := s.AttestSpend(ctx, a, sentBy(tc.key, tc.figure, closer.run, closer.attempt))
			if !errors.Is(err, tc.want) {
				t.Errorf("%q for run %s, attempt %s, of key %s from %s: %v, want %v",
					tc.figure, tc.key.RunID, tc.key.RunAttempt, tc.key.KeySHA256[60:], closer.name, err, tc.want)
			}
		}
	}
	if held := heldSpend(t, db, key.KeySHA256); held != "0.412 from 81/1" {
		t.Errorf("the key holds %s, want 0.412 from 81/1", held)
	}
	if rows, usd := gatewaySpend(t, s, a); rows != 1 || usd != "0.412" {
		t.Fatalf("the key's count after the figures sent again: %d rows, USD %s", rows, usd)
	}
}

// TestAClosingRunAndAttemptWritesOneFigure holds a closing run and attempt
// to the one figure it wrote. Its figure for a second key that holds none is
// ErrAttestingRunUsed, and nothing is kept, while another attempt of that run
// writes it. The rule decides only for a key that holds no figure: once the
// second key holds one, the first closing run and attempt is answered by that
// figure, as any other closing run is.
func TestAClosingRunAndAttemptWritesOneFigure(t *testing.T) {
	db := storetest.New(t)
	s := open(t, db)
	ctx := context.Background()
	a, _ := tenants(t, db)
	key, second := minted(rowID(811), "1"), minted(rowID(812), "2")
	for _, m := range []store.MintedCredential{key, second} {
		if err := s.Attest(ctx, a, m); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AttestSpend(ctx, a, sentBy(key, "0.412", "81", "1")); err != nil {
		t.Fatal(err)
	}
	for _, figure := range []string{"0.1", "0.412"} {
		if err := s.AttestSpend(ctx, a, sentBy(second, figure, "81", "1")); !errors.Is(err, store.ErrAttestingRunUsed) {
			t.Errorf("%q for a second key from a closing run that wrote a figure: %v, want %v", figure, err, store.ErrAttestingRunUsed)
		}
	}
	if held := heldSpend(t, db, second.KeySHA256); held != "none" {
		t.Fatalf("a refused figure was kept: %s", held)
	}
	if err := s.AttestSpend(ctx, a, sentBy(second, "0.1", "81", "2")); err != nil {
		t.Fatalf("another attempt of the closing run: %v", err)
	}
	for figure, want := range map[string]error{"0.1": nil, "0.2": store.ErrSpendHeld} {
		if err := s.AttestSpend(ctx, a, sentBy(second, figure, "81", "1")); !errors.Is(err, want) {
			t.Errorf("%q for a second key that holds 0.1, from a closing run that wrote another figure: %v, want %v", figure, err, want)
		}
	}
	if held := heldSpend(t, db, second.KeySHA256); held != "0.1 from 81/2" {
		t.Errorf("the second key holds %s, want 0.1 from 81/2", held)
	}
}

func TestSpendForAnotherRunRefused(t *testing.T) {
	db := storetest.New(t)
	s := open(t, db)
	ctx := context.Background()
	a, b := tenants(t, db)
	key := rowID(601)
	if err := s.Attest(ctx, a, minted(key, "1")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Ingest(ctx, a, batch(runRow(rowID(1), "0.1", key, "1", "1"))); err != nil {
		t.Fatal(err)
	}
	another := func(change func(*store.MintedCredential)) store.MintedCredential {
		stated := minted(key, "1")
		change(&stated)
		return stated
	}
	for name, tc := range map[string]struct {
		tenant store.TenantID
		key    store.MintedCredential
	}{
		"another run":        {a, another(func(m *store.MintedCredential) { m.RunID = "2" })},
		"another attempt":    {a, another(func(m *store.MintedCredential) { m.RunAttempt = "2" })},
		"another repository": {a, another(func(m *store.MintedCredential) { m.Repository = "github.com/acme/other" })},
		"a key never minted": {a, minted(rowID(602), "1")},
		"another tenant":     {b, minted(key, "1")},
	} {
		if err := s.AttestSpend(ctx, tc.tenant, spent(tc.key, "0.5")); !errors.Is(err, store.ErrNotMinted) {
			t.Errorf("%s: %v, want %v", name, err, store.ErrNotMinted)
		}
	}
	if err := s.AttestSpend(ctx, a, spent(minted(key, "1"), "-0.5")); err == nil {
		t.Error("a negative figure was kept")
	}
	if rows, figure := gatewaySpend(t, s, a); rows != 0 || figure != "0" {
		t.Fatalf("a refused spend was kept: %d rows, USD %s", rows, figure)
	}
	var kept int
	if err := connect(t, db.SuperURL).QueryRow(ctx, `SELECT count(*) FROM credential_spend`).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if kept != 0 {
		t.Fatalf("credential_spend holds %d rows", kept)
	}
}

func TestTheDatabaseKeepsSpendOnlyForAMintedKey(t *testing.T) {
	db := storetest.New(t)
	ctx := context.Background()
	a, _ := tenants(t, db)
	conn := connect(t, db.AppURL)
	insert := `INSERT INTO credential_spend (tenant_id, key_sha256, spend, attesting_repo, attesting_run_id, attesting_run_attempt)
		VALUES (costroid_tenant(), $1, $2, 'github.com/acme/widgets', $3, '1')`
	err := inTenant(t, conn, a, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insert, rowID(701), "1", "81")
		return err
	})
	requireSQLState(t, err, foreignKeyViolation)
	if err := open(t, db).Attest(ctx, a, minted(rowID(701), "1")); err != nil {
		t.Fatal(err)
	}
	for figure, state := range map[string]string{"-1": checkViolation, "1e5": checkViolation, "0.1000000000000": checkViolation} {
		err = inTenant(t, conn, a, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, insert, rowID(701), figure, "81")
			return err
		})
		requireSQLState(t, err, state)
	}
	if err := inTenant(t, conn, a, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insert, rowID(701), "1", "81")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	err = inTenant(t, conn, a, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insert, rowID(701), "2", "82")
		return err
	})
	requireSQLState(t, err, uniqueViolation)
}

const (
	foreignKeyViolation = "23503"
	uniqueViolation     = "23505"
)
