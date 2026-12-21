package store

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Costroid/costroid/internal/focus"
)

// writeLifetimes are the cache write classes. A request's writes take one
// split, so a row of one lifetime and a row of another for the same request
// count its writes twice.
var writeLifetimes = []focus.TokenClass{focus.CacheWrite5m, focus.CacheWrite1h, focus.CacheWrite30m, focus.CacheWrite12h}

// lockWrites serializes the batches that write one request's cache writes, so
// two of them cannot both find the other's rows absent. A record that names
// its request locks the request's key, and every id it knows the request's
// writes to take. One that names none locks its own id, so a batch from either
// path waits on the other. Keys are taken in order, so two batches never wait
// on each other.
const lockWrites = `SELECT count(pg_advisory_xact_lock(k)) FROM unnest($1::bigint[]) AS t(k)`

const (
	recordedWrites = `
SELECT row_id, workflow_run_id, verified, coalesce(repo, '') FROM request_write_ids WHERE row_id = ANY($1::text[])`
	// storedWrites reads the owners of the stored writes of each request key.
	// A row counts as the request's where its own owner recorded its id under
	// the key, so no sender ties another owner's row to a request.
	storedWrites = `
SELECT w.request_key, w.verified, CASE WHEN w.verified THEN w.repo ELSE '' END, CASE WHEN w.verified THEN w.workflow_run_id ELSE '' END
FROM request_write_ids w
JOIN focus_rows f ON f.tenant_id = w.tenant_id AND f.row_id = w.row_id
	AND f.sku_meter LIKE 'cache\_write\_%'
	AND (f.run_identity = '` + verifiedIdentity + `') = w.verified
	AND (NOT w.verified OR (coalesce(f.repo, '') = w.repo AND coalesce(f.workflow_run_id, '') = w.workflow_run_id))
WHERE w.request_key = ANY($1::text[])`
	recordWrites = `
INSERT INTO request_write_ids (tenant_id, row_id, workflow_run_id, verified, repo, request_key, repo_id)
SELECT costroid_tenant(), id, run, verified, repo, request, NULLIF(repo_id, '')
FROM unnest($1::text[], $2::text[], $3::boolean[], $4::text[], $5::text[], $6::text[]) AS t(id, run, verified, repo, request, repo_id)
ON CONFLICT DO NOTHING`
)

// namedWrite is what a batch records for one id a named request's writes
// take: the owner of the earliest record that named the request, the id the
// record's CI token states for its repository, and the request's key, the id
// its five-minute write takes.
type namedWrite struct {
	owner   owner
	repoID  string
	request string
}

// batchWrites holds a batch's cache write records by the ids and the keys that
// can match them.
type batchWrites struct {
	// siblings maps an id another write of a named request takes to the
	// records of that request.
	siblings map[string][]int
	// keyed maps the key of a named request to its records.
	keyed map[string][]int
	// unnamed maps the id of a record that names no request to the record.
	unnamed map[string][]int
	// named maps each id known to belong to a named request's writes to what
	// the batch records for it.
	named map[string]namedWrite
	// locks lists the ids the batch locks.
	locks []string
}

// requestKey is the key of the request a record names, empty where it names
// none. A row states the key itself, and the telemetry path the id the key is
// made from.
func requestKey(record *Record) string {
	if record.RequestID != "" {
		return focus.RequestKey(record.RequestID)
	}
	if record.Row.RequestKey != nil {
		return *record.Row.RequestKey
	}
	return ""
}

// writeIDs lists the row ids known to belong to a named request's cache
// writes: the record's own, the key, which is the id of the five-minute
// write, and, where the record states the request's id, that of each lifetime.
func writeIDs(record *Record, key string) []string {
	ids := []string{record.Row.RowID, key}
	if record.RequestID != "" {
		for _, lifetime := range writeLifetimes {
			ids = append(ids, focus.RowIdentity(record.RequestID, lifetime))
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func writesOf(records []Record) batchWrites {
	w := batchWrites{siblings: map[string][]int{}, keyed: map[string][]int{}, unnamed: map[string][]int{}, named: map[string]namedWrite{}}
	for i := range records {
		if records[i].Row.SkuMeter.Lifetime() == "" {
			continue
		}
		own, key := records[i].Row.RowID, requestKey(&records[i])
		if key == "" {
			w.unnamed[own] = append(w.unnamed[own], i)
			w.locks = append(w.locks, own)
			continue
		}
		w.keyed[key] = append(w.keyed[key], i)
		for _, id := range writeIDs(&records[i], key) {
			if id != own {
				w.siblings[id] = append(w.siblings[id], i)
			}
			if _, stated := w.named[id]; !stated {
				w.named[id] = namedWrite{owner: ownerOf(&records[i]), repoID: records[i].RepositoryID, request: key}
			}
			w.locks = append(w.locks, id)
		}
	}
	return w
}

// lock takes the batch's locks on its requests' writes.
func (w batchWrites) lock(ctx context.Context, tx pgx.Tx, tenant TenantID) error {
	if len(w.locks) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, lockWrites, lockKeys(tenant, w.locks)); err != nil {
		return fmt.Errorf("store: lock requests: %w", err)
	}
	return nil
}

// readIDs lists the ids whose stored statements decide the batch: its own,
// and the others known to belong to its named requests' writes.
func (w batchWrites) readIDs(records []Record) []string {
	ids := make([]string, 0, len(records)+len(w.siblings))
	for i := range records {
		ids = append(ids, records[i].Row.RowID)
	}
	return append(ids, slices.Collect(maps.Keys(w.siblings))...)
}

// leaveOutStored marks the cache write records whose request already has a
// stored write that keeps them out: the first batch that holds a request's
// writes decides their split, so a later write is left out whatever its
// lifetime or its row id, even when it was stated and the stored one assumed.
// Rows are never rewritten. A record that names its request is matched by the
// ids known to belong to the request's writes among the stored rows, and by
// its key among the ids earlier records recorded with one. A record that names
// none is matched by its own id among the ids an earlier record of its request
// recorded. A record is kept out as a statement of its own id would be: by its
// own owner's write, or, when the ledger did not verify it, by anyone's. An
// unverified claim of a run never keeps that run's write out. m notes each
// record whose request's writes a statement of the other rank also holds.
func (w batchWrites) leaveOutStored(ctx context.Context, tx pgx.Tx, held statements, records []Record, skip map[int]bool, m meetings) error {
	meet := func(i int, h owner) {
		mine := ownerOf(&records[i])
		if mine.leftOutBy(h) {
			skip[i] = true
		}
		m.byRank(i, mine, h)
	}
	for id, indexes := range w.siblings {
		for _, h := range held[id] {
			for _, i := range indexes {
				meet(i, h)
			}
		}
	}
	if err := w.eachStored(ctx, tx, meet); err != nil {
		return err
	}
	if len(w.unnamed) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, recordedWrites, slices.Collect(maps.Keys(w.unnamed)))
	if err != nil {
		return fmt.Errorf("store: read recorded writes: %w", err)
	}
	var id, run, repo string
	var verified pgtype.Bool
	_, err = pgx.ForEachRow(rows, []any{&id, &run, &verified, &repo}, func() error {
		for _, i := range w.unnamed[id] {
			if keptOutByRecord(&records[i], verified, repo, run) {
				skip[i] = true
			}
			if verified.Valid {
				m.byRank(i, ownerOf(&records[i]), owner{verified: verified.Bool, repo: repo, run: run})
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("store: read recorded writes: %w", err)
	}
	return nil
}

// eachStored calls meet with each record that names its request and the owner
// of each stored write of that request.
func (w batchWrites) eachStored(ctx context.Context, tx pgx.Tx, meet func(int, owner)) error {
	if len(w.keyed) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, storedWrites, slices.Collect(maps.Keys(w.keyed)))
	if err != nil {
		return fmt.Errorf("store: read stored writes: %w", err)
	}
	var key string
	var h owner
	_, err = pgx.ForEachRow(rows, []any{&key, &h.verified, &h.repo, &h.run}, func() error {
		for _, i := range w.keyed[key] {
			meet(i, h)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("store: read stored writes: %w", err)
	}
	return nil
}

// keptOutByRecord reports whether a recorded id keeps a record out. An id
// recorded before owners were names a run alone, and keeps out a record of
// that run, as it did.
func keptOutByRecord(record *Record, verified pgtype.Bool, repo, run string) bool {
	if !verified.Valid {
		return record.Row.Tags[TagWorkflowRunID] == run
	}
	held := owner{}
	if verified.Bool {
		held = owner{verified: true, repo: repo, run: run}
	}
	return ownerOf(record).leftOutBy(held)
}

// record keeps the ids each named request's writes take with the request's
// key, so a later record of the request is known by its key, or, where it
// names none, by its id.
func (w batchWrites) record(ctx context.Context, tx pgx.Tx) error {
	if len(w.named) == 0 {
		return nil
	}
	ids := slices.Sorted(maps.Keys(w.named))
	n := len(ids)
	runs, repos, requests, repoIDs, verified := make([]string, n), make([]string, n), make([]string, n), make([]string, n), make([]bool, n)
	for i, id := range ids {
		named := w.named[id]
		runs[i], verified[i], repos[i], requests[i] = named.owner.run, named.owner.verified, named.owner.repo, named.request
		repoIDs[i] = named.repoID
	}
	if _, err := tx.Exec(ctx, recordWrites, ids, runs, verified, repos, requests, repoIDs); err != nil {
		return fmt.Errorf("store: record request writes: %w", err)
	}
	return nil
}

// lockKeys names each id once, in ascending order, within its tenant.
func lockKeys(tenant TenantID, ids []string) []int64 {
	keys := make([]int64, 0, len(ids))
	for _, id := range ids {
		sum := sha256.Sum256([]byte(tenant.text + "\x00" + id))
		keys = append(keys, int64(binary.BigEndian.Uint64(sum[:8])))
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}
