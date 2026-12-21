package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Costroid/costroid/internal/fanout"
	"github.com/Costroid/costroid/internal/focus"
)

// Record is one row and the facts about its run that have no FOCUS column.
type Record struct {
	Row        focus.Row
	RunAttempt string
	// Actor is an SCM login or a per-tenant pseudonym, never an address.
	Actor string
	Event string
	// TokenCommitSHA is the commit the CI token verifies, empty without one.
	TokenCommitSHA string
	// HeadBasis says where costroid/commit_sha came from, empty when the row
	// has none.
	HeadBasis string
	// CredentialBasis says whether SubAccountId is a key attested as minted
	// for the row's run or only stated, empty when the row names no credential.
	CredentialBasis string
	// RequestID is the provider's id for the request the row counts, empty
	// when the sender stated none. It is not stored: it lets a cache write
	// row be matched with the request's write rows of other lifetimes, those
	// that state no x_CostroidRequestKey among them. A row that states the key
	// is matched by it.
	RequestID string
	// RepositoryID is the id the CI token states for the row's repository,
	// empty on a row the ledger did not verify.
	RepositoryID string
}

// Values of HeadBasis.
const (
	HeadFromToken = "token"
	HeadStated    = "stated"
)

// Values of CredentialBasis.
const (
	CredentialMinted = "minted"
	CredentialStated = "stated"
)

// Batch is one ingest request's writes.
type Batch struct {
	Records []Record
	// Drops counts fields dropped at the edge, by field name.
	Drops map[string]int64
	Day   time.Time
}

// Receipt says what a batch changed. Contested counts the verified records
// whose row id another run's verified statement also holds. Outranked counts
// the records whose charge, by the row id or by another of a request's cache
// writes, a statement of the other rank also holds: the
// verified one outranks the other. Each counts a record whether it was kept
// or not.
type Receipt struct {
	Inserted   int
	Duplicates int
	Contested  int
	Outranked  int
}

// columns holds one array per inserted column, in insertRows' order.
type columns struct {
	ids, currencies, categories, meters, units, quantities, listCosts, effectiveCosts []string
	starts, ends, bases, sources, grades, enforcement, identities                     []string
	agents, models, repos, prs, shas, runs, attempts, actors, events, catalogs, docs  []string
	tokenCommits, headBases, accounts, credentialBases, repoIDs                       []string
}

// insertFrom inserts a batch's rows, read from one array per column.
const insertFrom = `
INSERT INTO focus_rows (
	tenant_id, row_id, billing_currency, service_category, sku_meter, consumed_unit,
	consumed_quantity, list_cost, effective_cost, charge_period_start, charge_period_end,
	cost_basis, cost_source, attribution_grade, enforcement_grade, run_identity,
	agent, model, repo, pr, commit_sha, workflow_run_id, run_attempt, actor, event,
	catalog_version, document, token_commit_sha, head_basis, billing_account_id, credential_basis, repo_id)
SELECT costroid_tenant(), id, currency, category, meter, unit,
	quantity::numeric, list::numeric, effective::numeric, start::timestamptz, stop::timestamptz,
	basis, source, grade, enforcement, identity,
	NULLIF(agent, ''), NULLIF(model, ''), NULLIF(repo, ''), NULLIF(pr, ''), NULLIF(sha, ''),
	NULLIF(run, ''), NULLIF(attempt, ''), NULLIF(actor, ''), NULLIF(event, ''),
	NULLIF(catalog, ''), doc::json, NULLIF(token_commit, ''), NULLIF(head_basis, ''), account,
	NULLIF(credential_basis, ''), NULLIF(repo_id, '')
FROM unnest($1::text[], $2::text[], $3::text[], $4::text[], $5::text[], $6::text[], $7::text[], $8::text[],
	$9::text[], $10::text[], $11::text[], $12::text[], $13::text[], $14::text[], $15::text[], $16::text[],
	$17::text[], $18::text[], $19::text[], $20::text[], $21::text[], $22::text[], $23::text[], $24::text[],
	$25::text[], $26::text[], $27::text[], $28::text[], $29::text[], $30::text[], $31::text[])
	AS t(id, currency, category, meter, unit, quantity, list, effective, start, stop, basis, source, grade,
	     enforcement, identity, agent, model, repo, pr, sha, run, attempt, actor, event, catalog, doc,
	     token_commit, head_basis, account, credential_basis, repo_id)`

// A batch holds no stored row in the common case, and ON CONFLICT pays for a
// speculative insert on every row of it. So the first attempt inserts every
// record the stored statements read before it leave in. A repeat inside the
// batch never reaches the index: laterStatements leaves it out. A sender of
// the same owner writing the same row at this moment then fails the unique
// index, and the second attempt takes ON CONFLICT: the index is the authority
// on that race. An unverified statement that races a verified one of its id is
// kept beside it, and ledger_rows reads the verified one.
const insertRows = insertFrom + `
ON CONFLICT DO NOTHING`

// uniqueViolation is Postgres's error code for a broken unique index.
const uniqueViolation = "23505"

// batchWorkMem keeps a batch in memory while the statement reads it. A batch
// past it spills to a temporary file, which is slower and changes nothing else.
const batchWorkMem = `SET LOCAL work_mem = '64MB'`

const addDrops = `
INSERT INTO ingest_drops (tenant_id, day, field, count)
SELECT costroid_tenant(), $1::date, field, count
FROM unnest($2::text[], $3::bigint[]) AS t(field, count)
ON CONFLICT (tenant_id, day, field) DO UPDATE SET count = ingest_drops.count + excluded.count`

const dayLayout = "2006-01-02"

// Ingest writes a batch whole or not at all. A record whose owner already
// stated its row id in this tenant is a duplicate and changes nothing, and so
// is an unverified record of an id any owner stated. A cache write is one too
// once its request's writes stand, by the key it states. A verified record is
// never kept out by another owner's statement: both are kept, and the receipt
// counts the record as contested when the other is a run's, and as outranked
// when the ledger did not verify the other.
func (s *Store) Ingest(ctx context.Context, tenant TenantID, batch Batch) (Receipt, error) {
	cols, err := columnsOf(batch.Records)
	if err != nil {
		return Receipt{}, err
	}
	receipt, err := s.writeBatch(ctx, tenant, batch, cols, insertFrom)
	var refused *pgconn.PgError
	if errors.As(err, &refused) && refused.Code == uniqueViolation {
		return s.writeBatch(ctx, tenant, batch, cols, insertRows)
	}
	return receipt, err
}

func (s *Store) writeBatch(ctx context.Context, tenant TenantID, batch Batch, cols *columns, statement string) (Receipt, error) {
	var receipt Receipt
	err := s.inTenant(ctx, tenant, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, batchWorkMem); err != nil {
			return fmt.Errorf("store: set work_mem: %w", err)
		}
		writes := writesOf(batch.Records)
		if err := writes.lock(ctx, tx, tenant); err != nil {
			return err
		}
		held, err := heldStatements(ctx, tx, writes.readIDs(batch.Records))
		if err != nil {
			return err
		}
		skip, met := map[int]bool{}, newMeetings()
		held.judge(batch.Records, skip, met)
		if err := writes.leaveOutStored(ctx, tx, held, batch.Records, skip, met); err != nil {
			return err
		}
		receipt.Contested, receipt.Outranked = len(met.contested), len(met.outranked)
		if s.beforeInsert != nil {
			s.beforeInsert()
		}
		tag, err := tx.Exec(ctx, statement, cols.without(laterStatements(batch.Records, skip)).args()...)
		if err != nil {
			return fmt.Errorf("store: insert rows: %w", err)
		}
		receipt.Inserted = int(tag.RowsAffected())
		receipt.Duplicates = len(batch.Records) - receipt.Inserted
		if err := writes.record(ctx, tx); err != nil {
			return err
		}
		return writeDrops(ctx, tx, batch)
	})
	if err != nil {
		return Receipt{}, err
	}
	return receipt, nil
}

// laterStatements adds to skip every record whose row id an earlier record of
// the batch states. The earlier line is the first statement and stands, so
// which one does is decided here and never by the order the database happens
// to insert in.
func laterStatements(records []Record, skip map[int]bool) map[int]bool {
	seen := make(map[string]bool, len(records))
	for i := range records {
		id := records[i].Row.RowID
		if !seen[id] {
			seen[id] = true
			continue
		}
		skip[i] = true
	}
	return skip
}

func writeDrops(ctx context.Context, tx pgx.Tx, batch Batch) error {
	if len(batch.Drops) == 0 {
		return nil
	}
	fields := slices.Sorted(maps.Keys(batch.Drops))
	counts := make([]int64, len(fields))
	for i, field := range fields {
		counts[i] = batch.Drops[field]
	}
	if _, err := tx.Exec(ctx, addDrops, batch.Day.UTC().Format(dayLayout), fields, counts); err != nil {
		return fmt.Errorf("store: add drop counters: %w", err)
	}
	return nil
}

func columnsOf(records []Record) (*columns, error) {
	docs := make([]string, len(records))
	err := fanout.Each(len(records), func(_, i int) error {
		doc, err := json.Marshal(&records[i].Row)
		if err != nil {
			return fmt.Errorf("store: encode row %s: %w", records[i].Row.RowID, err)
		}
		docs[i] = string(doc)
		return nil
	})
	if err != nil {
		return nil, err
	}
	c := &columns{docs: docs}
	for i := range records {
		c.add(&records[i])
	}
	return c, nil
}

func (c *columns) add(record *Record) {
	row := &record.Row
	tag := func(key string) string { return row.Tags[key] }
	catalogVersion := ""
	if row.CatalogVersion != nil {
		catalogVersion = *row.CatalogVersion
	}
	c.ids = append(c.ids, row.RowID)
	c.currencies = append(c.currencies, row.BillingCurrency)
	c.categories = append(c.categories, row.ServiceCategory)
	c.meters = append(c.meters, string(row.SkuMeter))
	c.units = append(c.units, row.ConsumedUnit)
	c.quantities = append(c.quantities, row.ConsumedQuantity.String())
	c.listCosts = append(c.listCosts, row.ListCost.String())
	c.effectiveCosts = append(c.effectiveCosts, row.EffectiveCost.String())
	c.starts = append(c.starts, row.ChargePeriodStart)
	c.ends = append(c.ends, row.ChargePeriodEnd)
	c.bases = append(c.bases, tag(focus.TagCostBasis))
	c.sources = append(c.sources, tag(focus.TagCostSource))
	c.grades = append(c.grades, tag(focus.TagAttributionGrade))
	c.enforcement = append(c.enforcement, tag(focus.TagEnforcementGrade))
	c.identities = append(c.identities, tag(focus.TagRunIdentity))
	c.agents = append(c.agents, tag(focus.TagAgent))
	c.models = append(c.models, tag(focus.TagModel))
	c.repos = append(c.repos, tag(TagRepo))
	c.prs = append(c.prs, tag(TagPR))
	c.shas = append(c.shas, tag(TagCommitSHA))
	c.runs = append(c.runs, tag(TagWorkflowRunID))
	c.attempts = append(c.attempts, record.RunAttempt)
	c.actors = append(c.actors, record.Actor)
	c.events = append(c.events, record.Event)
	c.catalogs = append(c.catalogs, catalogVersion)
	c.tokenCommits = append(c.tokenCommits, record.TokenCommitSHA)
	c.headBases = append(c.headBases, record.HeadBasis)
	c.accounts = append(c.accounts, row.BillingAccountID)
	c.credentialBases = append(c.credentialBases, record.CredentialBasis)
	c.repoIDs = append(c.repoIDs, record.RepositoryID)
}

// arrays lists the columns in insertRows' order.
func (c *columns) arrays() []*[]string {
	return []*[]string{
		&c.ids, &c.currencies, &c.categories, &c.meters, &c.units, &c.quantities, &c.listCosts, &c.effectiveCosts,
		&c.starts, &c.ends, &c.bases, &c.sources, &c.grades, &c.enforcement, &c.identities,
		&c.agents, &c.models, &c.repos, &c.prs, &c.shas, &c.runs, &c.attempts, &c.actors, &c.events, &c.catalogs, &c.docs,
		&c.tokenCommits, &c.headBases, &c.accounts, &c.credentialBases, &c.repoIDs,
	}
}

func (c *columns) args() []any {
	arrays := c.arrays()
	args := make([]any, len(arrays))
	for i, array := range arrays {
		args[i] = *array
	}
	return args
}

// without copies the columns less the records at the skipped indexes.
func (c *columns) without(skip map[int]bool) *columns {
	if len(skip) == 0 {
		return c
	}
	kept := &columns{}
	targets := kept.arrays()
	for i, array := range c.arrays() {
		target := targets[i]
		for row, value := range *array {
			if !skip[row] {
				*target = append(*target, value)
			}
		}
	}
	return kept
}

// Tag keys of the convention that the focus package leaves to the join.
const (
	TagRepo          = focus.TagRepo
	TagPR            = focus.TagPR
	TagCommitSHA     = focus.TagCommitSHA
	TagWorkflowRunID = focus.TagWorkflowRunID
)
