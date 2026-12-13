# Performance

Costroid states four performance bars. Each has a make target that measures it and fails when the bar does not hold, and a CI job that runs the target.

| Bar | Measured by | In CI |
| --- | ----------- | ----- |
| `costroid --version` exits in under 100 ms at p95, on two cores | `make bench-start` | the `bench-start` job |
| `costroid policy` exits in under 1 second at p95, on two cores | `make bench-start` | the `bench-start` job |
| The per-PR view, `GET /v1/pulls/{pr}`, answers in under 200 ms at p99 on one million rows | `make bench-view` | the `bench` job |
| `POST /v1/rows` writes at least 10,000 rows a second for one stream, on four cores | `make bench-ingest` | the `bench-ingest` job |

CI holds each bar on every push to `main` and on every pull request, in the `bench-start`, `bench` and `bench-ingest` jobs of `.github/workflows/ci.yml`.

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

`make bench-view` starts Postgres in Docker and writes one million rows for one tenant and 100,000 for a second, so row level security has rows to exclude. It then sends 3,000 requests for pull requests sampled by their row count, over HTTP, under each repository's CI token, reading both names each repository's id has carried. It prints when the timed requests start and the machine's load average then, the p50, the p99 and the slowest request, and fails when the p99 reaches 200 ms. For each of its five slowest requests, and every slow one, it prints when the request started, the time spent in the admission that finds the token's tenant, in the view's read and in the spend's read, and the time the store takes to read the same pull request again once the timed requests are done. `make check` ends with it.

A request of 500 ms or more is slow. The benchmark reads a slow request's pull request again:

- If it reads in 500 ms or more again, the time is the read's own: its rows, its plan or a lock it waits on. The run prints it as a `slow read`, with both times, and fails.
- If it reads in less, the time went to something that ran beside the request, such as a stall of the machine. The run prints it as a `stall`, with the load average as it ended, and passes. The p99 bar still holds the run.

Every pair of repository id and name the timed requests present is in the ledger already, as in a ledger past each repository's first job, so no timed request writes. Before the timed requests, the benchmark sends five views under a name the ledger does not hold yet, then the same five again. The first token of a name keeps the pair in its admission's transaction, once. Every later token of the name finds it kept and writes nothing.

Last local readings, on 2026-12-02, on all 32 cores, five runs of `make bench-view` in a row, load average 8.7 as the first started and 7.1 as the last ended:

| Run | p50 | p99 | max |
| --- | --- | --- | --- |
| 1 | 16.3 ms | 49.6 ms | 99.9 ms |
| 2 | 17.6 ms | 51.0 ms | 76.8 ms |
| 3 | 17.1 ms | 48.3 ms | 86.1 ms |
| 4 | 16.2 ms | 49.8 ms | 63.8 ms |
| 5 | 16.9 ms | 61.8 ms | 197.3 ms |

The heaviest pull request held 1,903 to 1,944 rows. In those runs the admission of a name's first token took 5.3 to 18.5 ms, and of its next token 5.0 to 8.1 ms. The benchmark's Postgres runs with `fsync` off, so the disk flush of that one commit is not in these figures.

Four of run 5's five slowest requests came within 7 seconds of each other as the load rose. Their time was spread over the admission, the view's read, the spend's read and the service outside the store.

### The slowest request

On 2026-12-02 three runs of `make check` on this machine each had one request of 1.4 to 3.2 seconds: 1,382 ms, 2,322 ms and 3,166 ms. A run of `make bench-view` had one of 612.8 ms. The p99 held in all four. The 1,382 ms request spent 1,369 ms in the view's read of a small pull request, and the 612.8 ms request spent 595.6 ms in the same read of another.

The read's plan does not explain them. Measured the same day:

- Every pull request the benchmark samples reads with one plan: an index scan of `focus_rows_pull_request` on the tenant, the repository's names and the pull request, with the subqueries of `ledger_rows` run for each row by its row id. The planner estimated 1 row for a pull request of 7 and 319 for one of 1,888, and its costs ran from 97 to 18,507. Postgres compiles a statement with JIT from a cost of 100,000. From the prepared statement's sixth run on a connection, Postgres ran its generic plan, which has the same shape.
- Each of the 4,614 pull requests one seed's benchmark samples, read straight from the store three times in turn, read in 122 ms or less, and none was slow twice. The slow reads came several in a row, each of a different pull request.
- In 63 runs of 3,000 requests at load averages of 1.8 to 12.8, the slowest request of a run took 63 to 219 ms. In 60 of them Postgres logged every statement that took 100 ms or more, with its plan, and no statement of a timed request did.
- The code before repository ids read one name with `repo = $1`. It reads with the same plan. Under CI tokens, four of its runs read p50 12.3 to 13.6 ms, p99 49.9 to 57.1 ms and their slowest request in 70.7 to 95.8 ms.

So the plan is not what made those four requests slow. What did is not established. A run with such a request now prints it as a `stall` or a `slow read`, and fails on a slow read only, so a stall of the machine never fails the benchmark and a slow read never passes it.

The bound of 500 ms is 2.5 times the p99 bar, and more than twice the slowest request of any of the 63 runs. Each of the four requests above was over it.

## Ingest

`make bench-ingest` starts Postgres in Docker and posts 10 batches of 10,000 rows through `POST /v1/rows`, one after another: token check, parse, price and one batched write. Go runs with `GOMAXPROCS` set to `INGEST_CORES`, 8 by default. It prints the rows per second of that one stream, and of four streams at once, with the machine's load average as each started and as it ended. It fails when the one stream writes fewer than 10,000 rows a second. Four streams have no bar.

The bar is stated for four cores, which the service shares with its Postgres. The `bench-ingest` job prints the runner's core count and model, fails when the runner does not have four, and runs `make bench-ingest INGEST_CORES=4`.

Last readings on the `bench-ingest` job's runners, on 2026-12-13: ten runs on each of two hosted runners of 4 cores, five with `INGEST_CORES` at 8 and five at 4. The load average is the runner's, and the benchmark's own Postgres and build are most of it.

| Runner's processor | Load average as the one stream started | One stream, rows/s | Four streams, rows/s |
| ------------------ | -------------------------------------- | ------------------ | -------------------- |
| Intel Xeon 6975P-C | 3.5 to 6.3 | 15,069 to 16,330 | 27,012 to 28,171 |
| Intel Xeon Platinum 8573C | 2.5 to 5.7 | 11,425 to 12,028 | 18,907 to 19,421 |

The lowest reading, 11,425 rows a second, is 14% above the bar. A runner slower than both would fail the job, and its log names the processor.

On 2026-11-12, on the 32-core machine above, with other work running, 8 cores for the service and Postgres 17 in Docker with `fsync=off`, one stream read 9,656 to 11,221 rows a second at load averages of 5.9 to 11.6.
