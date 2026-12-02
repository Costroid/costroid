package store_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/store"
	"github.com/Costroid/costroid/internal/store/storetest"
)

const (
	// repositoryIDMigration is the migration that keeps repository ids.
	repositoryIDMigration = "0016_repository_ids.sql"
	// widgetsID is the id of the repository first named repoA, and renamedRepo
	// its name after its owner renamed itself.
	widgetsID   = "880012"
	renamedRepo = "github.com/acme-corp/widgets"
	// newcomerID is the id of a repository created under repoA after the first
	// gave the name up.
	newcomerID = "990034"
)

// ownerTenant provisions a tenant that binds the owner ownerID, with an
// ingest key, and opens the store.
func ownerTenant(t *testing.T, db storetest.Database) (*store.Store, store.TenantID) {
	t.Helper()
	tenant := db.Tenant(t, "self-hosted", []store.Binding{{Host: "github.com", ID: ownerID}}, rowID(1001))
	return open(t, db), tenant
}

// present admits a token of the owner ownerID for the repository id under
// name, as the service does for each verified token.
func present(t *testing.T, s *store.Store, tenant store.TenantID, name, id string) {
	t.Helper()
	admission, err := s.TenantForOwnerID(context.Background(), store.Owner{
		Host: "github.com", ID: ownerID, Name: "acme", Repository: store.Repo{Name: name, ID: id},
	})
	if err != nil || admission.Tenant != tenant {
		t.Fatalf("a token of %s under %s: %+v, %v", id, name, admission, err)
	}
}

// tokenRow is a verified row of pull request prA under name, keeping the
// repository id a token stated, none when id is empty.
func tokenRow(row int, list, name, id string) store.Record {
	r := record(rowID(row), list, "windowed", "token_verified")
	r.Row.Tags[store.TagRepo] = name
	r.RepositoryID = id
	return r
}

// readList is the list cost of pull request prA's rows of repo, and how many
// rows it adds up.
func readList(t *testing.T, s *store.Store, tenant store.TenantID, repo store.Repo) (string, int64) {
	t.Helper()
	lines, err := s.PullRequest(context.Background(), tenant, repo, prA)
	if err != nil {
		t.Fatal(err)
	}
	var total decimal.Decimal
	var rows int64
	for _, line := range lines {
		total, rows = total.Add(line.ListCost), rows+line.Rows
	}
	return total.String(), rows
}

func requireList(t *testing.T, s *store.Store, tenant store.TenantID, repo store.Repo, list string, rows int64) {
	t.Helper()
	if got, n := readList(t, s, tenant, repo); got != list || n != rows {
		t.Fatalf("%+v reads %d rows of USD %s, want %d of USD %s", repo, n, got, rows, list)
	}
}

// TestARepositoryOfAnOldNameReadsNothingOfTheOneThatLeftIt renames a
// repository away from repoA and creates another under repoA. Each reads its
// own rows under both names, and the row stored before ids, under repoA, is
// read by both. Neither reads a row the other's id stated, in its pull
// request's rows, its gateway figure, its override record or its demotions.
// An ingest key reads repoA by its name alone.
func TestARepositoryOfAnOldNameReadsNothingOfTheOneThatLeftIt(t *testing.T) {
	db := storetest.New(t)
	ctx := context.Background()
	s, tenant := ownerTenant(t, db)
	present(t, s, tenant, repoA, widgetsID)
	_, err := s.Ingest(ctx, tenant, batch(tokenRow(1, "1", repoA, widgetsID), tokenRow(4, "8", repoA, "")))
	if err != nil {
		t.Fatal(err)
	}
	failed := failure(1, 1, "5", judgedAt.Add(-time.Hour))
	failed.RepositoryID = widgetsID
	if err := s.OverrideRecord().AddFailure(ctx, tenant, failed); err != nil {
		t.Fatal(err)
	}
	armed := demotionOf(judgedAt.Add(-48*time.Hour), time.Time{})
	armed.RepositoryID = widgetsID
	keep(t, s.DemotionRecord(), tenant, armed)
	attested := naming(rowID(501), "1", prA)
	attested.RepositoryID = widgetsID
	if err := s.Attest(ctx, tenant, attested); err != nil {
		t.Fatal(err)
	}
	if err := s.AttestSpend(ctx, tenant, spent(attested, "0.5")); err != nil {
		t.Fatal(err)
	}

	present(t, s, tenant, renamedRepo, widgetsID)
	present(t, s, tenant, repoA, newcomerID)
	if _, err := s.Ingest(ctx, tenant, batch(tokenRow(2, "2", renamedRepo, widgetsID), tokenRow(3, "4", repoA, newcomerID))); err != nil {
		t.Fatal(err)
	}

	widgets, newcomer := store.Repo{Name: renamedRepo, ID: widgetsID}, store.Repo{Name: repoA, ID: newcomerID}
	requireList(t, s, tenant, widgets, "11", 3)
	requireList(t, s, tenant, newcomer, "12", 2)
	requireList(t, s, tenant, store.Repo{Name: repoA}, "13", 3)

	for repo, want := range map[store.Repo]string{newcomer: "0", widgets: "0.5"} {
		if _, usd, err := s.GatewaySpend(ctx, tenant, repo, prA); err != nil || usd.String() != want {
			t.Fatalf("%+v reads a gateway figure of USD %s, %v, want USD %s", repo, usd, err, want)
		}
	}

	query := judging()
	query.Repository = newcomer
	if count, err := s.OverrideRecord().Overrides(ctx, tenant, query); err != nil || count.Failing != 0 {
		t.Fatalf("the newcomer's record holds %+v, %v; the failure is the first repository's", count, err)
	}
	if _, found, err := s.DemotionRecord().Demotion(ctx, tenant, newcomer, overrideBranch, overrideRule); found || err != nil {
		t.Fatalf("the newcomer read the first repository's demotion: %t, %v", found, err)
	}
	query.Repository = widgets
	if count, err := s.OverrideRecord().Overrides(ctx, tenant, query); err != nil || count.Failing != 1 {
		t.Fatalf("the first repository's record holds %+v, %v, want its failure", count, err)
	}
}

// TestAnOverrideRecordFollowsARename records a failing verdict, its approval
// and a demotion's start under repoA, then renames the repository. Read under
// the new name, the record counts the failure and its approval, and the
// demotion holds.
func TestAnOverrideRecordFollowsARename(t *testing.T) {
	db := storetest.New(t)
	ctx := context.Background()
	s, tenant := ownerTenant(t, db)
	present(t, s, tenant, repoA, widgetsID)
	failed := failure(1, 1, "5", judgedAt.Add(-time.Hour))
	failed.RepositoryID = widgetsID
	if err := s.OverrideRecord().AddFailure(ctx, tenant, failed); err != nil {
		t.Fatal(err)
	}
	if err := s.OverrideRecord().AddApproval(ctx, tenant, approval(1, 1, "octo-lead", judgedAt.Add(-time.Hour))); err != nil {
		t.Fatal(err)
	}
	started := demotionOf(judgedAt.Add(-48*time.Hour), judgedAt.Add(-24*time.Hour))
	started.RepositoryID = widgetsID
	keep(t, s.DemotionRecord(), tenant, started)

	present(t, s, tenant, renamedRepo, widgetsID)
	renamed := store.Repo{Name: renamedRepo, ID: widgetsID}
	query := judging()
	query.Repository = renamed
	count, err := s.OverrideRecord().Overrides(ctx, tenant, query)
	if err != nil {
		t.Fatal(err)
	}
	requireCount(t, count, 1, 1, 1)
	kept, found, err := s.DemotionRecord().Demotion(ctx, tenant, renamed, overrideBranch, overrideRule)
	if err != nil || !found {
		t.Fatalf("the demotion after the rename: %t, %v", found, err)
	}
	requireDemotion(t, kept, started)
}

// TestAGatewayFigureFollowsARename attests a key under repoA for a run whose
// rows arrived there, then renames the repository while the run's job is
// still going, so a row of the same run and attempt arrives under the new
// name. The closing run states the key's spend under the new name, and the
// pull request's figure, read under the new name, stands behind the run's
// rows under both names: a row and its key are one repository by their ids.
// A repository that took repoA since reads none of the key, though a row of
// its own names the key under the same name, run and attempt.
func TestAGatewayFigureFollowsARename(t *testing.T) {
	db := storetest.New(t)
	ctx := context.Background()
	s, tenant := ownerTenant(t, db)
	present(t, s, tenant, repoA, widgetsID)
	key := rowID(501)
	attested := naming(key, "1", prA)
	attested.RepositoryID = widgetsID
	if err := s.Attest(ctx, tenant, attested); err != nil {
		t.Fatal(err)
	}
	first, second := runRow(rowID(1), "0.1", key, "1", "1"), runRow(rowID(2), "0.2", key, "1", "1")
	first.RepositoryID, second.RepositoryID = widgetsID, widgetsID
	if _, err := s.Ingest(ctx, tenant, batch(first, second)); err != nil {
		t.Fatal(err)
	}

	present(t, s, tenant, renamedRepo, widgetsID)
	third := runRow(rowID(3), "0.3", key, "1", "1")
	third.Row.Tags[store.TagRepo], third.RepositoryID = renamedRepo, widgetsID
	present(t, s, tenant, repoA, newcomerID)
	stranger := runRow(rowID(4), "0.4", key, "1", "1")
	stranger.RepositoryID = newcomerID
	if _, err := s.Ingest(ctx, tenant, batch(third, stranger)); err != nil {
		t.Fatal(err)
	}
	closing := attested
	closing.Repository = renamedRepo
	if err := s.AttestSpend(ctx, tenant, spent(closing, "0.5")); err != nil {
		t.Fatalf("the key's spend stated under the new name: %v", err)
	}
	rows, usd, err := s.GatewaySpend(ctx, tenant, store.Repo{Name: renamedRepo, ID: widgetsID}, prA)
	if err != nil || rows != 3 || usd.String() != "0.5" {
		t.Fatalf("the figure under the new name: %d rows, USD %s, %v, want 3 rows of USD 0.5", rows, usd, err)
	}
	rows, usd, err = s.GatewaySpend(ctx, tenant, store.Repo{Name: repoA, ID: newcomerID}, prA)
	if err != nil || rows != 0 || usd.String() != "0" {
		t.Fatalf("the repository that took the name reads %d rows, USD %s, %v of the first one's key", rows, usd, err)
	}
	other := attested
	other.Repository, other.RepositoryID = repoA, newcomerID
	if err := s.AttestSpend(ctx, tenant, spent(other, "0.5")); !errors.Is(err, store.ErrNotMinted) {
		t.Fatalf("a spend of another repository's id under the key's first name: %v", err)
	}
}

// TestARowOfBeforeTheMigrationIsReadUnderItsText stores a row as the release
// before repository ids did, then migrates. The migration gives it no id and
// changes nothing of it. A key reads it under its name, and so does a token of
// its repository, under that name and, once the token presented it there,
// after a rename.
func TestARowOfBeforeTheMigrationIsReadUnderItsText(t *testing.T) {
	db := storetest.Empty(t)
	ctx := context.Background()
	if err := store.MigrateFrom(ctx, db.OwnerURL, migrationsBefore(t, repositoryIDMigration)); err != nil {
		t.Fatal(err)
	}
	tenant := db.Tenant(t, "self-hosted", []store.Binding{{Host: "github.com", ID: ownerID}}, rowID(1001))
	err := inTenant(t, connect(t, db.OwnerURL), tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insertEarlierWrite, rowID(1), repoA, prA, "1")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	superuser := connect(t, db.SuperURL)
	snapshot := func(query string) string {
		t.Helper()
		var text string
		if err := superuser.QueryRow(ctx, query).Scan(&text); err != nil {
			t.Fatal(err)
		}
		return text
	}
	before := snapshot(`SELECT string_agg(to_jsonb(f)::text, ' ' ORDER BY row_id) FROM focus_rows f`)
	if err := store.Migrate(ctx, db.OwnerURL); err != nil {
		t.Fatal(err)
	}
	if after := snapshot(`SELECT string_agg((to_jsonb(f) - 'repo_id')::text, ' ' ORDER BY row_id) FROM focus_rows f`); after != before {
		t.Fatalf("the migration changed the stored row:\n%s\nwas\n%s", after, before)
	}
	if ids := snapshot(`SELECT count(*)::text FROM focus_rows WHERE repo_id IS NOT NULL`); ids != "0" {
		t.Fatalf("the migration gave %s rows an id", ids)
	}

	s := open(t, db)
	byKey, err := s.PullRequest(ctx, tenant, store.Repo{Name: repoA}, prA)
	if err != nil || len(byKey) != 1 || byKey[0].Rows != 1 {
		t.Fatalf("a key's read of the earlier row: %+v, %v", byKey, err)
	}
	present(t, s, tenant, repoA, widgetsID)
	requireList(t, s, tenant, store.Repo{Name: repoA, ID: widgetsID}, "1", 1)
	present(t, s, tenant, renamedRepo, widgetsID)
	requireList(t, s, tenant, store.Repo{Name: renamedRepo, ID: widgetsID}, "1", 1)
}

// TestTheApplicationRoleOnlyAddsARepositorysNames holds repository_names to
// what the service does with it. Under the application role's connection,
// Postgres refuses an update and a delete of a pair, the policy refuses a
// pair for another tenant, and a read sees no other tenant's pair.
func TestTheApplicationRoleOnlyAddsARepositorysNames(t *testing.T) {
	db := storetest.New(t)
	ctx := context.Background()
	a, b := tenants(t, db)
	app := connect(t, db.AppURL)
	in := func(tenant store.TenantID, statement string, arguments ...any) error {
		t.Helper()
		return inTenant(t, app, tenant, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, statement, arguments...)
			return err
		})
	}
	const add = `INSERT INTO repository_names (tenant_id, host, repo_id, repo) VALUES ($1, 'github.com', $2, $3)`
	if err := in(a, add, a.String(), widgetsID, repoA); err != nil {
		t.Fatal(err)
	}
	if err := in(b, add, b.String(), newcomerID, "github.com/beta/gadgets"); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`UPDATE repository_names SET repo = 'github.com/acme/gadgets'`,
		`DELETE FROM repository_names`,
	} {
		requireSQLState(t, in(a, statement), insufficientPrivilege)
	}
	err := in(a, add, b.String(), widgetsID, "github.com/beta/widgets")
	requireSQLState(t, err, insufficientPrivilege)
	if !strings.Contains(err.Error(), "row-level security") {
		t.Fatalf("a pair for another tenant was refused by %v, want the policy", err)
	}
	var own, others int
	err = inTenant(t, app, a, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE tenant_id <> $1) FROM repository_names`, a.String()).Scan(&own, &others)
	})
	if err != nil || own != 1 || others != 0 {
		t.Fatalf("the tenant reads %d pairs, %d of another tenant, %v; want its own one", own, others, err)
	}
	var kept int
	if err := connect(t, db.SuperURL).QueryRow(ctx, `SELECT count(*) FROM repository_names`).Scan(&kept); err != nil || kept != 2 {
		t.Fatalf("%d pairs kept, %v; want both", kept, err)
	}
}
