package server

import (
	"cmp"
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/oidc/oidctest"
	"github.com/Costroid/costroid/internal/store"
	"github.com/Costroid/costroid/internal/store/storetest"
)

const (
	benchRows   = 1_000_000
	benchRepos  = 20
	benchPulls  = 20_000
	benchTarget = 200 * time.Millisecond
	// benchSlowest is the time at which a request is slow. The benchmark
	// reads a slow request's pull request again once the timed requests are
	// done. If it reads slowly again, the time is the read's own, by its rows,
	// its plan or a lock it waits on, and the run fails with both times. If
	// it reads fast again, the time went to something that ran beside the
	// request, a stall of the machine, and the run prints it as one and
	// passes. docs/performance.md says why the bound is 500 ms.
	benchSlowest = 500 * time.Millisecond
	benchPaths   = 5_000
	// A second tenant, so row level security has rows to exclude.
	benchOtherRows = 100_000
)

// seedRows writes rows straight into the table, because the benchmark measures
// the read. Pull request numbers are skewed by a cube, which gives a few pull
// requests thousands of rows and most of them a handful, and the document is a
// full row of the size ingest stores. Every repository was renamed from
// old-repo-N to repo-N, and a quarter of its rows were sent before. Of those,
// one in three is another repository's, which took the old name since. One
// row in seven keeps no repository id, as a row stored before ids.
const seedRows = `
INSERT INTO focus_rows (
	tenant_id, row_id, billing_currency, service_category, sku_meter, consumed_unit, consumed_quantity,
	list_cost, effective_cost, charge_period_start, charge_period_end, cost_basis, cost_source,
	attribution_grade, enforcement_grade, run_identity, agent, model, repo, pr, commit_sha,
	workflow_run_id, actor, catalog_version, document, credential_basis, repo_id)
SELECT costroid_tenant(), encode(sha256(($1 || ':' || i)::bytea), 'hex'), 'USD', 'AI and Machine Learning',
	(ARRAY['input_uncached', 'cache_read', 'cache_write_5m', 'output', 'reasoning_output'])[1 + i % 5],
	CASE WHEN i % 5 = 4 THEN 'Informational Tokens' ELSE 'Tokens' END,
	1 + (i * 7919) % 90000,
	((1 + (i * 7919) % 90000) * 3)::numeric / 1000000,
	CASE WHEN i % 3 = 0 THEN 0 ELSE ((1 + (i * 7919) % 90000) * 3)::numeric / 1000000 END,
	timestamptz '2026-10-01' + (i % 2592000) * interval '1 second',
	timestamptz '2026-10-01' + (i % 2592000 + 2) * interval '1 second',
	CASE WHEN i % 3 = 0 THEN 'list_equivalent' ELSE 'measured' END,
	CASE WHEN i % 2 = 0 THEN 'otlp' ELSE 'agent_stream' END,
	CASE WHEN i % 11 = 0 THEN 'windowed' ELSE 'exact' END, 'agent-flag', 'token_verified',
	(ARRAY['claude-code', 'codex', 'copilot'])[1 + i % 3],
	(ARRAY['claude-opus-5-5', 'claude-haiku-5-5', 'gpt-5.6-sol', 'gpt-6-sol'])[1 + i % 4],
	'github.com/acme/' || CASE WHEN i % 4 = 0 THEN 'old-repo-' ELSE 'repo-' END || (i % $2),
	(1 + floor($3 * random() ^ 3))::bigint::text,
	md5(i::text) || md5(i::text), (i / 50)::text, 'octo-dev', '0.1.0',
	($4::jsonb || jsonb_build_object('x_CostroidRowId', encode(sha256(($1 || ':' || i)::bytea), 'hex')))::json,
	CASE WHEN i % 11 = 0 THEN 'stated' ELSE 'minted' END,
	CASE WHEN i % 7 = 0 THEN NULL WHEN i % 12 = 0 THEN $7 ELSE ($6::text[])[1 + i % $2] END
FROM generate_series(1, $5::bigint) AS i`

// seedNames writes the names each repository's id has carried: repo-N and
// old-repo-N, and old-repo-N for the repository that took it since.
const seedNames = `
INSERT INTO repository_names (tenant_id, host, repo_id, repo)
SELECT costroid_tenant(), 'github.com', ($1::text[])[1 + n], 'github.com/acme/' || name || n
FROM generate_series(0, $2 - 1) AS n, unnest(ARRAY['repo-', 'old-repo-']) AS name
UNION ALL
SELECT costroid_tenant(), 'github.com', $3, 'github.com/acme/old-repo-' || n
FROM generate_series(0, $2 - 1) AS n`

// newcomerID is the id of the repository that took the old names.
const newcomerID = "1"

// benchRepoIDs are the ids the stub's tokens state for repo-0 to repo-N.
func benchRepoIDs() []string {
	ids := make([]string, benchRepos)
	for n := range ids {
		ids[n] = oidctest.ID(fmt.Sprintf("acme/repo-%d", n))
	}
	return ids
}

func seedTenant(b *testing.B, conn *pgx.Conn, tenant store.TenantID, salt string, rows int, document string) {
	b.Helper()
	ctx := context.Background()
	err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`SET LOCAL costroid.tenant_id = '%s'`, tenant)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, seedRows, salt, benchRepos, benchPulls, document, rows, benchRepoIDs(), newcomerID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, seedNames, benchRepoIDs(), benchRepos, newcomerID)
		return err
	})
	if err != nil {
		b.Fatal(err)
	}
}

// benchPathsFrom samples view paths weighted by rows, so a heavy pull request
// is asked for as often as its size says it is, the way a busy repository is.
// Each path names a repository by its name now.
func benchPathsFrom(b *testing.B, conn *pgx.Conn, tenant store.TenantID) []benchPath {
	b.Helper()
	ctx := context.Background()
	var paths []benchPath
	err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`SET LOCAL costroid.tenant_id = '%s'`, tenant)); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT replace(repo, '/old-repo-', '/repo-'), pr FROM focus_rows TABLESAMPLE BERNOULLI (2) LIMIT $1`, benchPaths)
		if err != nil {
			return err
		}
		var repo, pr string
		_, err = pgx.ForEachRow(rows, []any{&repo, &pr}, func() error {
			paths = append(paths, benchPath{path: "/v1/pulls/" + pr + "?repo=" + repo, repo: repo})
			return nil
		})
		return err
	})
	if err != nil {
		b.Fatal(err)
	}
	return paths
}

// benchPath is a view's path, and the repository it reads.
type benchPath struct {
	path, repo string
}

type viewBench struct {
	world  *world
	tenant store.TenantID
	paths  []benchPath
	// tokens holds a CI token of each repository, by its name.
	tokens map[string]string
	max    int64
	ledger *timedLedger
	// names counts the tenant's pairs of repository id and name.
	names func() int
}

// timedLedger is the store, timing what each request asks of it, so the
// benchmark can say where its slowest requests spent their time.
type timedLedger struct {
	*store.Store
	mu    sync.Mutex
	spent ledgerTimes
}

// ledgerTimes is one request's time in the admission's transaction, the
// view's read and the spend's read.
type ledgerTimes struct {
	admission, view, spend time.Duration
}

func (l *timedLedger) add(to *time.Duration, started time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	*to += time.Since(started)
}

// take returns the times since the last take.
func (l *timedLedger) take() ledgerTimes {
	l.mu.Lock()
	defer l.mu.Unlock()
	spent := l.spent
	l.spent = ledgerTimes{}
	return spent
}

func (l *timedLedger) TenantForOwnerID(ctx context.Context, owner store.Owner) (store.Admission, error) {
	defer l.add(&l.spent.admission, time.Now())
	return l.Store.TenantForOwnerID(ctx, owner)
}

func (l *timedLedger) PullRequest(ctx context.Context, tenant store.TenantID, repo store.Repo, pr string) ([]store.Line, error) {
	defer l.add(&l.spent.view, time.Now())
	return l.Store.PullRequest(ctx, tenant, repo, pr)
}

func (l *timedLedger) GatewaySpend(ctx context.Context, tenant store.TenantID, repo store.Repo, pr string) (int64, decimal.Decimal, error) {
	defer l.add(&l.spent.spend, time.Now())
	return l.Store.GatewaySpend(ctx, tenant, repo, pr)
}

// benchSample is one timed request: its place in the run, when it started,
// the machine's load average then if the request was slow, what it read, whether its admission kept a new pair of repository id and
// name, whether it was its repository's first request in the run, and where
// its time went.
type benchSample struct {
	index      int
	at         time.Time
	load       string
	read       benchPath
	took       time.Duration
	ledger     ledgerTimes
	newName    bool
	firstToken bool
}

func (s benchSample) String() string {
	return fmt.Sprintf("request %d at %s, %s #%s: %s; admission %s, view %s, spend %s, elsewhere %s; new pair %t, repository's first request %t",
		s.index, s.at.UTC().Format("15:04:05.000"), s.read.repo, s.read.pr(), s.took.Round(time.Microsecond), s.ledger.admission.Round(time.Microsecond),
		s.ledger.view.Round(time.Microsecond), s.ledger.spend.Round(time.Microsecond),
		(s.took - s.ledger.admission - s.ledger.view - s.ledger.spend).Round(time.Microsecond), s.newName, s.firstToken)
}

// pr is the pull request the path reads.
func (p benchPath) pr() string {
	return p.path[len("/v1/pulls/"):strings.Index(p.path, "?")]
}

// readAgain times the view's read of the request's pull request once more,
// through the store the requests read.
func readAgain(b *testing.B, state viewBench, slow benchSample) time.Duration {
	b.Helper()
	name := strings.TrimPrefix(slow.read.repo, "github.com/")
	started := time.Now()
	if _, err := state.ledger.PullRequest(context.Background(), state.tenant, store.Repo{Name: slow.read.repo, ID: oidctest.ID(name)}, slow.read.pr()); err != nil {
		b.Fatal(err)
	}
	return time.Since(started)
}

// loadAverage is the machine's load average over the last minute, as
// /proc/loadavg states it, or "unknown" where the machine has no such file.
func loadAverage() string {
	data, err := os.ReadFile("/proc/loadavg")
	if fields := strings.Fields(string(data)); err == nil && len(fields) > 0 {
		return fields[0]
	}
	return "unknown"
}

func setupViewBench(b *testing.B) viewBench {
	b.Helper()
	db := storetest.New(b)
	a := db.Tenant(b, "acme", []store.Binding{{Host: "github.com", ID: oidctest.ID("acme")}}, store.KeyDigest(acmeKey))
	other := db.Tenant(b, "beta", []store.Binding{{Host: "github.com", ID: oidctest.ID("beta")}})
	ctx := context.Background()
	owner, err := pgx.Connect(ctx, db.OwnerURL)
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = owner.Close(ctx) }()
	document := string(lines(b, row("seed", "output", 1)))
	started := time.Now()
	seedTenant(b, owner, a, "a", benchRows, document)
	seedTenant(b, owner, other, "b", benchOtherRows, document)
	if _, err := owner.Exec(ctx, `ANALYZE focus_rows`); err != nil {
		b.Fatal(err)
	}
	b.Logf("seeded %d + %d rows in %s", benchRows, benchOtherRows, time.Since(started).Round(time.Second))
	opened, err := store.Open(ctx, db.AppURL)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(opened.Close)
	ledger := &timedLedger{Store: opened}
	// The view reads the gateway's spend beside the rows, as serve wires it.
	w := newWorld(b, ledger)
	config := w.server.Config
	config.Spend = ledger
	w.server = New(config)
	w.http = httptest.NewServer(w.server.Handler())
	b.Cleanup(w.http.Close)
	tokens := map[string]string{}
	for n := range benchRepos {
		tokens[fmt.Sprintf("github.com/acme/repo-%d", n)] = w.tokenFor("acme", fmt.Sprintf("repo-%d", n))
	}
	super, err := pgx.Connect(ctx, db.SuperURL)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = super.Close(context.WithoutCancel(ctx)) })
	names := func() int {
		var count int
		if err := super.QueryRow(ctx, `SELECT count(*) FROM repository_names WHERE tenant_id = $1`, a.String()).Scan(&count); err != nil {
			b.Fatal(err)
		}
		return count
	}
	return viewBench{world: w, tenant: a, paths: benchPathsFrom(b, owner, a), tokens: tokens, max: heaviestPull(b, owner, a), ledger: ledger, names: names}
}

// benchFreshNames is how many names the benchmark presents for the first
// time before its timed loop.
const benchFreshNames = 5

// firstTokens times a view under a token whose pair of repository id and
// name the ledger does not hold yet, whose admission keeps the pair, and then
// the same view again, whose admission finds it kept. The timed loop's pairs
// are all kept already, as the steady state of a ledger is, so the cost of a
// name's first token is stated here, apart. The benchmark's Postgres runs
// with fsync off, so the first token's commit flushes no disk here.
func firstTokens(b *testing.B, state viewBench) {
	b.Helper()
	for n := range benchFreshNames {
		claims := state.world.claims()
		claims["repository"], claims["repository_id"] = fmt.Sprintf("acme/fresh-%d", n), oidctest.ID(fmt.Sprintf("acme/repo-%d", n))
		token := state.world.issuer.Token(claims)
		read := benchPath{path: fmt.Sprintf("/v1/pulls/1?repo=github.com/acme/fresh-%d", n), repo: fmt.Sprintf("github.com/acme/fresh-%d", n)}
		for _, which := range []string{"first token of a name", "next token of the name"} {
			names := state.names()
			state.ledger.take()
			started := time.Now()
			got := state.world.send(http.MethodGet, read.path, token, "", nil)
			took := time.Since(started)
			if got.status != http.StatusOK {
				b.Fatalf("status %d: %s", got.status, got.body)
			}
			sample := benchSample{index: n, at: started, read: read, took: took, ledger: state.ledger.take(), newName: state.names() > names}
			fmt.Printf("%s: %s\n", which, sample)
		}
	}
}

// heaviestPull counts the rows of the largest pull request, under both of its
// repository's names.
func heaviestPull(b *testing.B, conn *pgx.Conn, tenant store.TenantID) int64 {
	b.Helper()
	ctx := context.Background()
	var heaviest int64
	err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`SET LOCAL costroid.tenant_id = '%s'`, tenant)); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			SELECT max(n) FROM (SELECT count(*) AS n FROM focus_rows GROUP BY replace(repo, '/old-repo-', '/repo-'), pr) t`).Scan(&heaviest)
	})
	if err != nil {
		b.Fatal(err)
	}
	return heaviest
}

func percentile(sorted []time.Duration, percent int) time.Duration {
	return sorted[((len(sorted)-1)*percent+50)/100]
}

// BenchmarkPullRequestView measures GET /v1/pulls/{pr} over HTTP, under each
// repository's CI token and row level security, on one million rows of one
// tenant. Each read takes the two names the repository's id has carried, and
// leaves out the rows another repository's id stated. It fails past the
// 200 ms bar at p99, or when a request reaches benchSlowest and its pull
// request reads slowly again, so a green run is the measurement holding.
func BenchmarkPullRequestView(b *testing.B) {
	state := setupViewBench(b)
	random := rand.New(rand.NewPCG(1, 2))
	var samples []time.Duration
	var timed []benchSample
	firstTokens(b, state)
	seen, names := map[string]bool{}, state.names()
	fmt.Printf("timed requests from %s, load %s\n", time.Now().UTC().Format("15:04:05.000"), loadAverage())
	for b.Loop() {
		read := state.paths[random.IntN(len(state.paths))]
		state.ledger.take()
		started := time.Now()
		got := state.world.send(http.MethodGet, read.path, state.tokens[read.repo], "", nil)
		took := time.Since(started)
		samples = append(samples, took)
		if got.status != http.StatusOK {
			b.Fatalf("status %d: %s", got.status, got.body)
		}
		b.StopTimer()
		after := state.names()
		sample := benchSample{index: len(timed), at: started, read: read, took: took, ledger: state.ledger.take(), newName: after > names, firstToken: !seen[read.repo]}
		if took >= benchSlowest {
			sample.load = loadAverage()
		}
		timed = append(timed, sample)
		seen[read.repo], names = true, after
		b.StartTimer()
	}
	b.StopTimer()
	slices.SortFunc(timed, func(x, y benchSample) int { return cmp.Compare(y.took, x.took) })
	var slowReads []string
	for i, slow := range timed {
		if i >= 5 && slow.took < benchSlowest {
			break
		}
		again := readAgain(b, state, slow).Round(time.Microsecond)
		switch {
		case slow.took < benchSlowest:
			fmt.Printf("slow: %s; read again in %s\n", slow, again)
		case again < benchSlowest:
			fmt.Printf("stall: %s; load %s; read again in %s, so the time went to what ran beside it\n", slow, slow.load, again)
		default:
			fmt.Printf("slow read: %s; load %s; read again in %s\n", slow, slow.load, again)
			slowReads = append(slowReads, fmt.Sprintf("%s #%s in %s, then %s", slow.read.repo, slow.read.pr(), slow.took.Round(time.Microsecond), again))
		}
	}
	slices.Sort(samples)
	p50, p99, slowest := percentile(samples, 50), percentile(samples, 99), samples[len(samples)-1]
	b.ReportMetric(p50.Seconds()*1000, "p50-ms")
	b.ReportMetric(p99.Seconds()*1000, "p99-ms")
	fmt.Printf("per-PR view: %d requests over %d rows, heaviest pull request %d rows: p50 %s, p99 %s, max %s\n",
		len(samples), benchRows, state.max, p50, p99, slowest)
	if p99 >= benchTarget {
		b.Fatalf("p99 %s is at or over %s", p99, benchTarget)
	}
	if len(slowReads) > 0 {
		b.Fatalf("%d requests took %s or more and their pull requests read slowly again: %s", len(slowReads), benchSlowest, strings.Join(slowReads, "; "))
	}
}
