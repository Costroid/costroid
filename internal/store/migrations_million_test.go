package store_test

import (
	"context"
	"io/fs"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Costroid/costroid/internal/store"
	"github.com/Costroid/costroid/internal/store/storetest"
	"github.com/Costroid/costroid/migrations"
)

// rowTables are the tables of rows a migration may add a column to.
var rowTables = []string{"focus_rows", "credential_attestations", "credential_spend", "failing_verdicts", "rule_demotions", "request_write_ids"}

// monthMigration is the migration that indexes the month to date.
const monthMigration = "0017_month_to_date.sql"

// scans is what rowTablesReading says of a table's sequential scans.
var scans = regexp.MustCompile(`, [0-9]+ sequential scans`)

// TestTheOwnerAndRepositoryIDMigrationsRewriteNoRowOfAMillion seeds a ledger
// of a million rows once, as the release before owner ids left it, bound by
// login, and walks it across the migrations since, each in a subtest named
// for its migration: 0015, which binds owners by id and was held by
// TestTheOwnerBindingMigrationRewritesNoRowOfAMillion, and 0016, which keeps
// repository ids and was held by
// TestTheRepositoryIdMigrationRewritesNoRowOfAMillion. Across each, every
// table of rows keeps its file, so none was rewritten, and its count of
// sequential scans, so none was read whole, and the ledger keeps its million
// rows. Each logs the time its migration took. 0017 builds an index of the
// month to date, so it reads focus_rows, and rewrites none either.
func TestTheOwnerAndRepositoryIDMigrationsRewriteNoRowOfAMillion(t *testing.T) {
	db := storetest.Empty(t)
	ctx := context.Background()
	if err := store.MigrateFrom(ctx, db.OwnerURL, migrationsBefore(t, ownerBindingMigration)); err != nil {
		t.Fatal(err)
	}
	tenant := db.Tenant(t, "self-hosted", []store.Binding{{Host: "github.com", Owner: "acme"}})
	seeder, err := pgx.Connect(ctx, db.OwnerURL)
	if err != nil {
		t.Fatal(err)
	}
	err = inTenant(t, seeder, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO focus_rows (tenant_id, row_id, billing_currency, service_category, sku_meter, consumed_unit,
				consumed_quantity, list_cost, effective_cost, charge_period_start, charge_period_end, cost_basis,
				cost_source, attribution_grade, enforcement_grade, run_identity, repo, pr, workflow_run_id, document)
			SELECT costroid_tenant(), encode(sha256(i::text::bytea), 'hex'), 'USD', 'AI and Machine Learning', 'output',
				'Tokens', 1, 0.000015, 0.000015, timestamptz '2026-11-01', timestamptz '2026-11-01 00:00:01', 'measured',
				'agent_stream', 'windowed', 'agent-flag', 'token_verified', 'github.com/acme/widgets', (i % 1000)::text,
				(i % 5000)::text, '{}'
			FROM generate_series(1, 1000000) AS i`)
		return err
	})
	_ = seeder.Close(ctx)
	if err != nil {
		t.Fatal(err)
	}
	super := connect(t, db.SuperURL)
	for _, step := range []struct {
		migration string
		through   fs.FS
	}{
		{ownerBindingMigration, migrationsBefore(t, repositoryIDMigration)},
		{repositoryIDMigration, migrationsBefore(t, monthMigration)},
		{monthMigration, migrations.Files},
	} {
		passed := t.Run(step.migration, func(t *testing.T) {
			before := rowTablesReading(t, super, db)
			started := time.Now()
			if err := store.MigrateFrom(ctx, db.OwnerURL, step.through); err != nil {
				t.Fatal(err)
			}
			t.Logf("%s took %s on 1000000 rows", step.migration, time.Since(started).Round(time.Millisecond))
			after := rowTablesReading(t, super, db)
			if step.migration == monthMigration {
				before, after = scans.ReplaceAllString(before, ""), scans.ReplaceAllString(after, "")
			}
			if after != before {
				t.Fatalf("%s rewrote or read a table of rows:\n%s\nwas\n%s", step.migration, after, before)
			}
			var rows int
			if err := super.QueryRow(ctx, `SELECT count(*) FROM focus_rows`).Scan(&rows); err != nil || rows != 1_000_000 {
				t.Fatalf("%d rows after %s, %v", rows, step.migration, err)
			}
		})
		if !passed {
			return
		}
	}
}

// rowTablesReading names, for each table of rows that exists, its file and
// its count of sequential scans. The statistics a session gathers reach other
// sessions once it ends, so the reading waits until no other client of the
// database is connected.
func rowTablesReading(t *testing.T, super *pgx.Conn, db storetest.Database) string {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(2 * time.Minute)
	for {
		var others int
		err := super.QueryRow(ctx, `
			SELECT count(*) FROM pg_stat_activity
			WHERE datname = $1 AND backend_type = 'client backend' AND pid <> pg_backend_pid()`, db.Name).Scan(&others)
		if err != nil {
			t.Fatal(err)
		}
		if others == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d other sessions of the database stayed open", others)
		}
		time.Sleep(100 * time.Millisecond)
	}
	var text string
	err := super.QueryRow(ctx, `
		SELECT string_agg(format('%s file %s, %s sequential scans', c.relname, pg_relation_filenode(c.oid), s.seq_scan), '; ' ORDER BY c.relname)
		FROM pg_class c JOIN pg_stat_all_tables s ON s.relid = c.oid
		WHERE c.relname = ANY($1::text[]) AND c.relnamespace = 'public'::regnamespace`, rowTables).Scan(&text)
	if err != nil {
		t.Fatal(err)
	}
	return text
}
