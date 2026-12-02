# Performance

Costroid states three performance bars. Each has a make target that measures it and fails when the bar does not hold, and a CI job that runs the target.

| Bar | Measured by | In CI |
| --- | ----------- | ----- |
| `costroid --version` exits in under 100 ms at p95, on two cores | `make bench-start` | the `bench-start` job |
| `costroid policy` exits in under 1 second at p95, on two cores | `make bench-start` | the `bench-start` job |
| The per-PR view, `GET /v1/pulls/{pr}`, answers in under 200 ms at p99 on one million rows | `make bench-view` | the `bench` job |

CI holds each bar on every push to `main` and on every pull request, in the `bench-start` and `bench` jobs of `.github/workflows/ci.yml`. Ingest has no bar: no job runs `make bench-ingest`, so its figures below are readings of one machine.

The readings below were taken on 2026-11-12, of the code at commit `d6e52fc`, on an AMD Ryzen AI MAX+ 395 with 32 cores under WSL2, with other work running on the machine. The load average beside each reading is the machine's, from `uptime`, as the reading started. These are not a hosted runner's cores. The CI job's log holds the runner's reading.

## Start time

`make bench-start` builds `bin/costroid` with the flags `make build` uses, the flags a release is built with. It runs `costroid --version` 30 times and `costroid policy` 30 times, each a fresh process, and times each process from start to exit. It prints the minimum, median, 95th percentile and maximum of each command, and fails when a 95th percentile reaches its bar.

`costroid policy` reads `internal/comment/testdata/rows.jsonl`, the 19 rows of a recorded Claude Code 2.1.316 run, with a `costroid.yml` that sets `run_budget_usd`, `max_run_cost_usd` and `models`.

The bars are stated for two cores. The `bench-start` job prints the runner's core count, runs the timing pinned to two of its cores with `taskset -c 0,1`, and fails when the pin does not give it two.

Last local reading, pinned with `taskset -c 0,1`, load average 4.7:

| Command | Min | Median | p95 | Max | Bar at p95 |
| ------- | --- | ------ | --- | --- | ---------- |
| `costroid --version` | 39.5 ms | 51.4 ms | 59.9 ms | 74.0 ms | 100 ms |
| `costroid policy` | 28.4 ms | 33.0 ms | 43.5 ms | 50.3 ms | 1 second |

`costroid --version` loads the embedded catalog to name its version and the day its prices were read. `costroid policy` loads no catalog.

## The per-PR view

`make bench-view` starts Postgres in Docker and writes one million rows for one tenant and 100,000 for a second, so row level security has rows to exclude. It then sends 3,000 requests for pull requests sampled by their row count, over HTTP, under each repository's CI token, reading both names each repository's id has carried. It prints the p50 and p99 and fails when the p99 reaches 200 ms. For each of its five slowest requests it prints the time spent in the admission that finds the token's tenant, in the view's read and in the spend's read. `make check` ends with it.

Every pair of repository id and name the timed requests present is in the ledger already, as in a ledger past each repository's first job, so no timed request writes. Before the timed requests, the benchmark sends five views under a name the ledger does not hold yet, then the same five again. The first token of a name keeps the pair in its admission's transaction, once. Every later token of the name finds it kept and writes nothing.

Last local readings, on 2026-12-02, on all 32 cores, three runs of `make bench-view` in a row, load average 6.2 as the first started and 2.8 as the last ended:

| Run | p50 | p99 | max |
| --- | --- | --- | --- |
| 1 | 17.8 ms | 56.4 ms | 119.4 ms |
| 2 | 16.4 ms | 48.6 ms | 72.8 ms |
| 3 | 17.0 ms | 51.5 ms | 79.0 ms |

The heaviest pull request held 1,869 to 1,913 rows. In those runs the admission of a name's first token took 5.6 to 14.9 ms, and of its next token 5.1 to 8.7 ms. The benchmark's Postgres runs with `fsync` off, so the disk flush of that one commit is not in these figures.

A run in `make check` earlier the same day had one request of 3,165.7 ms, and another of 2,322.3 ms in a second `make check`; the p99 held in both. Twelve runs since, each printing its slowest requests, did not repeat it. Their slowest request was 612.8 ms, at load average 7.8, spent in the view's read of a small pull request, beside a next request slow in its view's read too. No timed request in them wrote.

## Ingest

`make bench-ingest` starts Postgres in Docker and posts 10 batches of 10,000 rows through `POST /v1/rows`, one after another: token check, parse, price and one batched write. Go runs with `GOMAXPROCS` set to `INGEST_CORES`, 8 by default. It prints the rows per second of that one stream, and of four streams at once.

Neither `make check` nor CI runs it, and it fails at no figure, so this page holds ingest to none.

Last local readings, 8 cores for the service, Postgres 17 in Docker on the same machine with `fsync=off`:

| Load average | One stream, rows/s | Four streams, rows/s |
| ------------ | ------------------ | -------------------- |
| 11.1 | 9,656 | 21,512 |
| 8.3 | 11,221 | 20,798 |
| 5.9 | 9,988 | 17,600 |
| 11.6 | 9,722 | 22,997 |
