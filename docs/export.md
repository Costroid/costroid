# Export the rows

Costroid records what a run cost as FOCUS rows. This page lists every way those rows leave Costroid today, and names what does not exist yet. [`docs/otlp.md`](otlp.md) sends them as OpenTelemetry traces.

## The rows file

`costroid run --out rows.jsonl` and `costroid ingest-run --out rows.jsonl` write one JSON object per line. Each line is one FOCUS row: one model request, or one model's whole run where the agent reports no more, for one token class.

The columns are those of [the row contract](#the-row-contract), in FOCUS 1.5. Every amount is a decimal string, and every row names its currency. The `Tags` column carries the `costroid/` tags that join the row to its repository, pull request, commit and CI run.

Any tool that reads newline-delimited JSON reads this file. Load amounts as decimals, never as floating point, and never add two currencies into one figure.

### The row contract

The row and its tags each have a contract, published in [Costroid/costroid-schemas](https://github.com/Costroid/costroid-schemas). `costroid run`, `costroid ingest-run` and `costroid infra estimate` write rows of [`focus-row/v0.14`](https://github.com/Costroid/costroid-schemas/tree/main/focus-row/v0.14) with tags of [`tags/v0.9`](https://github.com/Costroid/costroid-schemas/tree/main/tags/v0.9). [The FOCUS 1.5 columns and the request key](#the-focus-15-columns-and-the-request-key) says what `focus-row/v0.11` added, [The resource an estimate prices](infrastructure.md#the-resource-a-row-prices) what `focus-row/v0.12` did, [The id on the bill](infrastructure.md#the-id-on-the-bill) what `focus-row/v0.13` did, and [What the newest rows add](#what-the-newest-rows-add) what this version does. `costroid export` sends a batch to Costroid Platform by an integration contract, and each version of that contract names the rows and tags it carries:

| Integration contract | Rows | Tags |
| -------------------- | ---- | ---- |
| `integration/v0.16` | `focus-row/v0.14` | `tags/v0.9` |
| `integration/v0.13` | `focus-row/v0.13` | `tags/v0.8` |
| `integration/v0.12` | `focus-row/v0.12` | `tags/v0.8` |
| `integration/v0.10` | `focus-row/v0.11` | `tags/v0.7` |
| `integration/v0.7` | `focus-row/v0.6` | `tags/v0.5` |
| `integration/v0.6` | `focus-row/v0.5` | `tags/v0.4` |
| `integration/v0.4` | `focus-row/v0.5` | `tags/v0.4` |
| `integration/v0.3` | `focus-row/v0.5` | `tags/v0.4` |
| `integration/v0.2` | `focus-row/v0.3` | `tags/v0.2` |

[Costroid Platform](#costroid-platform) says which version `costroid export` sends by.

A batch by `integration/v0.16` holds the rows as the file states them, but for the claim each row makes. A batch by `integration/v0.13` lacks [what the newest rows add](#what-the-newest-rows-add). A batch by `integration/v0.12` lacks the column `ResourceId` as well, and export says how many rows lost an id. A batch by `integration/v0.10` lacks it too, and `costroid/resource`, `costroid/monthly_change` and `costroid/project`, which `tags/v0.8` added, and export says how many rows lost one.

A batch by a version before `integration/v0.10` lacks all of these too, and differs in three more ways:

- It has 40 columns, in FOCUS 1.4. The five that `focus-row/v0.11` adds stay in the rows file.
- It leaves out `costroid/workload`, which `tags/v0.7` added. Export says on how many rows it did, and sends every other tag as the rows state it.
- It states `PricingCategory` `Standard` for an infrastructure estimate's row priced at a Spot price, which the rows file states as `Dynamic` ([Pricing category](https://github.com/Costroid/costroid-schemas/tree/main/focus-row/v0.11#pricing-category)). Export says on how many rows it did. The row's `ChargeDescription`, which says the day the Spot price was read, goes as it is, and the rows file keeps `Dynamic`.

A row that names a credential in `SubAccountId` states its name in `SubAccountName`, as [A credential's name](#a-credentials-name) says. Every version of the row contract takes text or null there, so the versions above stay as they are.

### What the newest rows add

`focus-row/v0.14` has the columns of the version before it, and adds two kinds of row and one tag. A platform that states no `integration/v0.16` does not know them, so a batch to it differs from the rows file:

| In the rows file | In a batch by an earlier version |
| ---------------- | -------------------------------- |
| A request's [web searches](bases.md#web-searches) are a row, with `web_search` in `SkuMeter` | The row is left out, and the batch costs less by it. The `ChargeDescription` of one token row of the request says how many searches there were and what each cost: `web searches left out: 3, at USD 0.01 each` |
| `costroid/sku_monthly_change` states [the change at each SKU](infrastructure.md#the-change-at-each-sku) of an estimate | The tag is left out |
| A SKU that a part of a resource leaves has a row at zero | The row is left out. A resource the change removes keeps one row, with `removed` in `SkuMeter` |

Export says each on standard error, with the count. The rows file keeps everything, so the batch sent again once the platform states `integration/v0.16` restates it whole.

A reader of rows files that holds each row to `focus-row/v0.13` refuses `web_search`. `costroid serve` of an earlier release does too, so upgrade it before the jobs that send to it.

### The FOCUS 1.5 columns and the request key

`focus-row/v0.11` adds five columns to the row, four of FOCUS 1.5 and one of Costroid's own. The other 40 keep their names and their values.

| Column | What the row states |
| ------ | ------------------- |
| `CredentialId` | The credential in `SubAccountId`. Null where the row names none, and on an infrastructure estimate |
| `PrincipalId` | Null on every row: no source Costroid reads states a principal |
| `RequesterDetails` | What Costroid knows of the credential, as [FOCUS 1.5](#focus-15) shows. Null where `CredentialId` is null |
| `SkuPriceDetails` | The model the row is priced as, in `ModelId`, and FOCUS 1.5's `TokenDirection` and `TokenCacheAction` of its token class. Null on an infrastructure estimate |
| `x_CostroidRequestKey` | The request the row belongs to, as 64 lower-case hexadecimal digits. Null on an infrastructure estimate |

The request key is the SHA-256 of the id the row's `x_CostroidRowId` is made from, followed by `:cache_write_5m`. So every row of one request has one key, whichever file or stream Costroid read it from. Where the agent reports only a turn or a run, the key names that.

The key keeps a cache write from counting twice. A provider states a cache write's lifetime in one report and leaves it out of another. The two reports then give the same tokens two token classes, and two row ids. The key names the one request both came from, so a reader can keep its cache writes once ([The request key](https://github.com/Costroid/costroid-schemas/tree/main/focus-row/v0.11#the-request-key)).

A rows file an earlier release wrote has none of the five columns. Every command still reads it. Export sends it by `integration/v0.7` or earlier, because its rows name no request, and says so.

## The artifact

In GitHub Actions, the action's `run` and `read` stages keep the file as the artifact `costroid-rows` for 7 days. To fetch it from a finished run:

```sh
gh run download <run-id> --name costroid-rows
```

The GitLab template keeps `costroid-rows.jsonl` as the agent job's artifact, also for 7 days. Beside the rows, both keep the run's result object as `costroid-rows.run.json`, which names why a run wrote no rows.

The agent's job wrote this file, so every row in it is a claim. Its rows read `unverified` and `unattributed` until a ledger checks them against the job's OIDC token.

## A ledger you host

`costroid serve` keeps every run's rows in your own Postgres. The recipes' `ingest` job sends the rows under the job's OIDC token, and the service reprices them from their token counts and takes the run's identity from the token. [`docs/ledger.md`](ledger.md) sets it up, and [`docs/serve.md`](serve.md) says what it checks.

The per-pull-request view reads them back:

```sh
curl --header "Authorization: Bearer $TOKEN" \
  "https://costroid.example/v1/pulls/42?repo=github.com/example/app"
```

`$TOKEN` is an ingest key, or a CI job's OIDC token, which reads its own repository only. The answer holds one total per currency and cost basis, the budget's spend from verified rows only, and one line per account, agent, model, token class and grade. Reading the Postgres tables directly is not a documented interface yet, and their shape may change between releases.

## Costroid Platform

`costroid export` sends a rows file to Costroid Platform as one batch, by the integration contract [`integration/v0.16`](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.16), or by `integration/v0.13`, `integration/v0.12`, `integration/v0.10`, `integration/v0.7`, `integration/v0.6`, `integration/v0.4`, `integration/v0.3` or `integration/v0.2` to a platform that states no later version. It reads the version from `GET /identity`, under `v0.16` first, then `v0.13`, `v0.12`, `v0.10`, `v0.7`, `v0.6`, `v0.4`, `v0.3` and `v0.2`, and names it on standard error. It asks for neither `v0.8` nor `v0.9`, whose request key is defined for fewer rows, nor for `v0.11`, whose rows are those of `v0.10`. It asks for `v0.15`, whose rows are those of `v0.13`, only where the rows come from [a GitLab you run](connect.md#on-a-gitlab-you-run), because no earlier version takes them. A platform that does not speak a version answers its path with 404 `NOT_FOUND`, and the command asks the next. `integration/v0.6` sends a batch as `integration/v0.4` does. The body is the rows as CSV, in the form [the row contract](#the-row-contract) of that version gives it: a header of its columns, 46 by `integration/v0.16` and `integration/v0.13`, 45 by `integration/v0.12` and `integration/v0.10`, and 40 by an earlier version, a blank cell for null, and `Tags` and the two details columns as JSON in one cell each. Each row's `costroid/run_identity` is set as [What a row claims](#what-a-row-claims) says, and a tag the version does not define is left out, as [The row contract](#the-row-contract) says. Nothing else in the row changes.

The platform needs an integration token, which a tenant administrator creates there. It needs the `rows:write` scope, and `identity:read` on GitHub Actions. Elsewhere, a token without `identity:read` still sends, by `integration/v0.2`, and `costroid export` warns that it could not read the platform's contract. Keep it as a secret named `COSTROID_PLATFORM_TOKEN`. `costroid export` reads it from `COSTROID_PLATFORM_TOKEN` and never from an argument. [`docs/connect.md`](connect.md) says why one token per owner, with `installations:write` as well, serves both commands.

The platform takes rows only under an installation its tenant has bound, so bind the owner first, as [Bind the owner](#bind-the-owner) shows.

### An estimate that priced nothing

A pull request can hold a plan with no figure. Its page on Costroid Platform should then say so, and must not keep the figure of an earlier commit. A row at zero cannot say it, because zero is an amount. So `costroid infra estimate` writes what it found into the note beside the rows, and `costroid export` sends that to `PUT /estimates/{estimate_id}` of [`integration/v0.16`](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.16), with no amount:

| What the estimate found | What the platform is told |
| ----------------------- | ------------------------- |
| Resources whose cost waits for the usage file, or that have no price yet, and nothing it could price | `no_price` |
| Resources that have no charge of their own, a change set that changes nothing, or [no project to plan](infrastructure.md#plan-only-when-the-infrastructure-changes) | `no_cost_change` |
| At least one price | Nothing. The rows say it |
| A plan that failed, or that could not be read | Nothing. The report says it on the pull request |

`--rows` also names a directory, with a file of rows and a note for each project, as a workflow that [plans several directories](infrastructure.md#several-directories) leaves. Export sends all of it as one batch and one statement.

One statement covers the projects whose rows and notes export reads: the repository, the pull request, the commit, when the estimate began, and each project's name with its outcome. A project that a later command of the job priced is left out. The statement holds no resource, no count and no price.

Its id is the run's. On GitHub Actions it is the repository id, the run id and the attempt, as for a batch. On GitLab it is `gitlab`, the project's, the pipeline's and the job's ids, with a number for the server in front of them on a GitLab you run. A job that is run again says the same again, and nothing changes. On GitHub Actions the job's OIDC token goes with it when the job runs for that very pull request and commit, and it is stored `token_verified`. Any other statement is stored `unverified`.

The rows at zero that stand for such a plan in the rows file stay out of the batch. If the file holds nothing else, no batch is sent. A platform that states no `integration/v0.16` gets those rows, as before, and no statement.

Nothing here fails the job. If the platform refuses the statement, export warns and exits as it would have without it. Outside a pull request, no statement is written.

### Reconciliation rows

`costroid reconcile --export` sends a second kind of statement: how each credential's UTC day compared with the provider's usage and cost reports. It sends the rows `reconcile --out` writes, one per source, credential and day, as newline-delimited JSON to `PUT /reconciliations` of [`integration/v0.7`](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.7#the-reconciliation-result), or of `integration/v0.6` or `integration/v0.5` to a platform that states no later version, and only to a platform that states one of them. The row is the same in each. It reads the same `COSTROID_PLATFORM_URL` and `COSTROID_PLATFORM_TOKEN` under the same rules, with `quotas:read` and `reconciliations:write` on the token beside `identity:read`, and a GitHub job's run token goes beside the installation as on a batch. The provider's admin key never goes with them. [Send the rows to Costroid Platform](reconcile.md#send-the-rows-to-costroid-platform) says how the rows are cut into bodies and how each answer is read.

### A gateway key and its count

With the [gateway recipe](gateway.md), `costroid gateway mint --for-triggering-run` and `costroid gateway close --for-triggering-run` make two statements to the platform by `integration/v0.7`: which run a key is for, from the run that mints it, and what the gateway counted on it, from the run that closes it. Only such a key lets a row read `exact` there. They read the same `COSTROID_PLATFORM_URL` and `COSTROID_PLATFORM_TOKEN`, with `credentials:write` on the token beside `identity:read`, and the installation from `COSTROID_PLATFORM_INSTALLATION_ID`. [Costroid Platform](gateway.md#costroid-platform) says what each sends and how each answer is read.

### From the action

Every GitHub recipe that runs an agent has an `ingest` job. It runs when the repository variable `COSTROID_INGEST_URL` or `COSTROID_PLATFORM_URL` is set, and sends to each one that is. To send to the platform, set two things on the repository or its organization:

```sh
gh variable set COSTROID_PLATFORM_URL --body https://app.costroid.com
gh secret set COSTROID_PLATFORM_TOKEN
```

The job passes them to the action's `ingest` stage, with the owner's installation:

```yaml
        with:
          stage: ingest
          ingest-url: ${{ vars.COSTROID_INGEST_URL }}
          ingest-audience: ${{ vars.COSTROID_INGEST_AUDIENCE }}
          platform-url: ${{ vars.COSTROID_PLATFORM_URL }}
          installation-id: github-owner:${{ github.repository_owner_id }}
          platform-token: ${{ secrets.COSTROID_PLATFORM_TOKEN }}
```

`installation-id` names the installation the platform bound: `github-owner:` and the owner's number for a repository that runs only the action, or `github:` and the App installation's id where the GitHub App is installed. GitHub states that `github.repository_owner_id` "is different from the owner's name" ([contexts reference](https://docs.github.com/en/actions/reference/workflows-and-actions/contexts), read 2026-11-08), so a rename does not change it. A bare number is an App installation, and is sent as `github:<id>`. `costroid report --installation-id` takes an App installation in the same two forms and refuses any other, and its account link names it as `github:<id>`. The job keeps `id-token: write`.

`costroid lint-recipes` holds an `ingest` step that sets `platform-url` to the rest: `installation-id` of a GitHub kind, `platform-token` as one secret and never the token itself, and a job `if` that names the platform's variable beside any other it tests, so the job runs when only the platform is named. Each break is an `ingest-platform` finding.

On GitHub Actions the batch id is the repository id, the run id and the attempt that wrote the rows, joined by hyphens: `903114-16873409921-1`. The attempt is read from the run's result object, which `costroid run` and `costroid ingest-run` write beside the rows file and the action keeps in the `costroid-rows` artifact with the rows ([`docs/agents.md`](agents.md) describes its `ci_run`). Sending one attempt's rows again restates its batch, and the same bytes change nothing. That holds when only the `ingest` job is run again: GitHub gives the job the artifact its first attempt kept, as a recorded GitHub Actions run, 46883091791, showed on 2026-12-02, so the job sends the first attempt's rows under the first attempt's batch id, and the platform answers 200. An attempt that runs the agent again writes rows of its own, so it sends a batch of its own: a later attempt never restates an earlier attempt's batch, and both stand. The command then says which attempt wrote the rows when it is not the job's own.

Rows beside no result object of the run, as on standard input or in a file a person wrote, are named for the job's own attempt, as before. A rows file that does not begin with the rows its result object states holds rows that attempt did not write, so the command cannot tell which attempts wrote them: it sends nothing and exits 1. Rows the job adds after the run's, as the infrastructure estimate does, keep the run's rows first, so a second send from the same attempt restates its batch with them.

One recipe writes its rows in a job that did not run the agent. In [`recipes/github-gh-aw-follow-up.yml`](../recipes/github-gh-aw-follow-up.yml), the `read` job reads a finished gh-aw run's usage, in a run that the gh-aw run's `workflow_run` event started. Those rows are the gh-aw run's, so the batch is named for the gh-aw run's attempt, which the event names: `903114-16873409921-2` for follow-up run 16873409921, started when attempt 2 of a gh-aw run completed. GitHub hands every attempt of the follow-up run the same event, as a recorded GitHub Actions run, 46667362937, showed on 2026-12-02 when one of its jobs was run again. So when the `read` job alone is run again, it writes the same rows byte for byte, the `ingest` job sends them under the same batch id, and the platform answers 200 and counts the gh-aw run once. Each completed attempt of a gh-aw run starts a follow-up run of its own, with a run id of its own, so two gh-aw runs, or two attempts of one, never share a batch. You can run the follow-up again whether or not its `ingest` job sent the rows.

The command names a batch so only when both hold: every row is gh-aw's, and the job runs in a run that `workflow_run` started when a run completed. Costroid reads gh-aw only from the usage artifact a gh-aw run uploads, so no agent ran in the follow-up to write those rows. A run that `workflow_run` starts can run an agent of its own, so the event alone changes no batch. When the `read` job run again reads other rows than the first attempt sent, as when the gh-aw run's artifacts changed between the two reads, the platform answers 409 `EXPORT_BATCH_RUN_BOUND`, stores nothing and keeps the first attempt's rows, and the command's line says so.

The job's OIDC token rides with the batch in `Costroid-Run-Token`, minted for the tenant's rows audience, which `costroid export` reads from `GET /identity`. It names the run and the repository that sent the rows, and the platform refuses a batch whose run belongs to an owner other than the installation's. It says nothing about the counts in the rows, which the agent's job wrote.

A batch that holds `token_verified` rows is bound to the run that sent it, and only a run token of that run and repository restates it ([`integration/v0.4`, The batch id](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.4#the-batch-id)). The same batch id sent from another run, or from outside GitHub Actions, answers 409 `EXPORT_BATCH_RUN_BOUND`, and the platform keeps the batch's earlier rows. From `integration/v0.7` on the batch belongs to the run's attempt as well ([A batch belongs to one attempt](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.7#a-batch-belongs-to-one-attempt)), so a later attempt that names an earlier attempt's batch id, as a job that passes `--batch-id` can, meets the same refusal. On GitHub Actions the command names a batch for each attempt itself, so leave `--batch-id` out there; the refusal's line says so.

### Bind the owner

[`recipes/github-connect.yml`](../recipes/github-connect.yml) binds the repository's owner to the token's tenant. Copy it to `.github/workflows/costroid-connect.yml` on the default branch. It runs `costroid connect` once a day and on each push to the default branch, when `COSTROID_PLATFORM_URL` is set, in a job that holds `id-token: write` and no other permission. The token needs `installations:write` for it.

GitHub's [events reference](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows) states, read 2026-11-08: "Scheduled workflows will only run on the default branch." It also states: "In a public repository, scheduled workflows are automatically disabled when no repository activity has occurred in 60 days." A binding stays current for 7 days after its last proof, so in a public repository that sits idle, enable the workflow again before its binding goes stale. A push to the default branch binds at once only where that branch is protected. [`docs/connect.md`](connect.md) lists what the platform takes as a proof.

On GitLab CI, the template's `costroid:connect` job does the same in a scheduled pipeline, or on a push to the default branch. Set three CI/CD variables:

| Variable | Value |
| -------- | ----- |
| `COSTROID_PLATFORM_URL` | `https://app.costroid.com` |
| `COSTROID_PLATFORM_AUDIENCE` | `https://app.costroid.com/tenants/<tenant id>`. Run `costroid connect --platform-url https://app.costroid.com --installation-id gitlab-namespace:<namespace id>` once on your own machine, with the token set, and its line names the tenant |
| `COSTROID_PLATFORM_TOKEN` | The integration token, masked and scoped to the environment `costroid-connect`, so no agent's job reads it |

The job takes its proof through `id_tokens`, as `COSTROID_PLATFORM_PROOF`, with that audience. It waits for no other job, and no job of yours waits for it. Add a daily pipeline schedule on the default branch, and keep that branch protected.

### From the GitLab template

The job `costroid:export` sends the rows of each merge request, an agent's run or [an infrastructure estimate](gitlab-infrastructure.md), once `COSTROID_PLATFORM_URL` is set. It reads the same token as `costroid:connect`, from the same environment, so [the variables that bind the namespace](#bind-the-owner) are all it needs. The token carries `rows:write` beside `identity:read` and `installations:write`, and `merges:write` for [the merge facts](#on-gitlab-ci).

Leave `COSTROID_PLATFORM_TOKEN` and `COSTROID_PLATFORM_URL` unprotected. GitLab gives a [protected variable](https://docs.gitlab.com/ci/pipelines/merge_request_pipelines/) to a merge request's pipeline only where both branches are protected (read November 1, 2026). Someone who can push a branch can then write a job that reads the token. With it they can send rows and merge facts, which read `unverified`, and end the namespace's binding, which stops the rows until `costroid:connect` runs again. They cannot bind a namespace, because that takes a proof from a protected branch. Where that is too much, [`docs/connect.md`](connect.md#two-tokens-on-gitlab) splits the token in two.

The job never fails the pipeline. What it does when it sends nothing:

| What happened | What the job shows |
| ------------- | ------------------ |
| The merge request comes from a fork | No job. The template runs no agent and no plan for it, so there are no rows |
| The plan or the agent left no rows | A line in its log, and it passes. An estimate that priced nothing [is still told to the platform](#an-estimate-that-priced-nothing) |
| The namespace is not bound yet, or a quota is spent | A line in its log, and it passes. The rows stay in the pipeline's artifact for 7 days, so run the job again |
| The token does not reach the job, the platform refused the rows, or it could not be reached | A line in its log, and GitLab marks the job with a warning |

On a GitLab you run, the rows go under the server, once an administrator added it, as [`docs/connect.md`](connect.md#on-a-gitlab-you-run) shows.

The batch id is the project's id, the pipeline's id and the first 16 digits of the rows file's SHA-256. Run again, the job sends the same batch, and it counts once. An agent's job that is run again leaves other rows, and they go as a batch of their own.

The rows go as `unverified` and `unattributed`, as every row from outside GitHub Actions does.

### From anywhere else

Outside GitHub Actions, name the batch, and no run token is sent:

```sh
COSTROID_PLATFORM_TOKEN=costroid_it_... costroid export --rows rows.jsonl \
  --platform-url https://app.costroid.com \
  --installation-id gitlab-namespace:4410287 --batch-id nightly-2026-11-07
```

The batch id is 1 to 128 letters, digits, dots, hyphens or underscores, unique within the tenant.

`--platform-url` is an `https` origin. Plain `http` is taken only on a loopback address, such as `http://127.0.0.1:8787` or `http://[::1]:8787`, so a platform on the same machine can be reached for a test. The name `localhost` is refused, because a resolver can answer it with another address.

### What a row claims

The contract lets the sender say which rows the run token stands behind: a row that reads `token_verified` must name the token's run and repository, or the whole batch fails ([`integration/v0.2`, The run token](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.2#the-run-token)). `costroid export` decides each row's claim itself, whatever the file says:

| The row | Sent as |
| ------- | ------- |
| On GitHub Actions, its `costroid/workflow_run_id` is `GITHUB_RUN_ID`, its `costroid/repo` is `github.com/` and `GITHUB_REPOSITORY`, and its `costroid/attribution_grade` is not `windowed`. From `integration/v0.7` on, on a `pull_request` run, its `costroid/pr` is also the pull request the run token names | `token_verified` |
| Any other row, a fork's rows sent from the follow-up's own run among them | `unverified`, and `unattributed`, because the tag set allows no other grade beside it |
| Every row sent outside GitHub Actions, where no run token goes | `unverified` and `unattributed` |

From `integration/v0.7` on a run token names a pull request only when its `event_name` is `pull_request` and its `ref` is `refs/pull/<n>/merge` ([The pull request](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.7#the-pull-request)). The command reads both from the job's `GITHUB_EVENT_NAME` and `GITHUB_REF`, which state the same run as its token. A `token_verified` row that names another pull request would fail the whole batch `ROW_IDENTITY_MISMATCH`, so such a row goes as `unverified`. Under any other event, a merged close, `pull_request_target` and `merge_group` among them, the token names no pull request, and each row's `costroid/pr` is the row's own statement.

The command prints how many rows went as `token_verified`, and from `integration/v0.7` on, on a `pull_request` run, the pull request they name. A `token_verified` row proves which run sent it. It proves nothing about its counts, as [What a row proves](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.2#what-a-row-proves) says.

### What the platform answers

`costroid export` prints the code the platform sent and no other part of its answer.

| Answer | `costroid export` | Exit code |
| ------ | ----------------- | --------- |
| 202 | `costroid: batch <id>, <n> rows, sha256 <digest>: accepted for ingest`, then the verdict below | |
| 200 | The same line, ending `already held, so nothing changed`, then the verdict below | |
| 402 `PLAN_WRITES_REFUSED` | A warning. Nothing in the rows is wrong, and the file is kept to send again | 0 |
| 409 `INSTALLATION_NOT_BOUND` | A warning that names `costroid connect`. The tenant holds no binding of the installation, or it was revoked or displaced. The file is kept to send again | 0 |
| 429 `QUOTA_` and the quota's name | A warning with the seconds in `Retry-After`. The file is kept to send again | 0 |
| 409 `EXPORT_BATCH_RUN_BOUND` | The refusal line, then that the batch is bound to the run that sent it and only that run restates it, or from `integration/v0.7` on that it belongs to the run and the attempt that sent it and only that attempt restates it, and to drop `--batch-id` on GitHub Actions. For rows read from a finished run, it says instead that another attempt sent other rows read from that run, and that the platform keeps them. Nothing was stored, and the file is kept. The same batch id meets the same answer, so the line never says to send it again | 1 |
| 409 `EXPORT_BATCH_HELD_ELSEWHERE` | From `integration/v0.10` on. The refusal line, then that the platform holds these rows already as another batch, so they count once. Nothing was stored, and the file is kept | 1 |
| Any other refusal | `costroid: Costroid Platform refused batch <id>: <status> <code>` | 1 |

A batch the platform took can still fail as it ingests. So `costroid export` asks `GET /exports/{batch_id}` for the verdict every 2 s, for up to 60 s:

| Verdict | `costroid export` | Exit code |
| ------- | ----------------- | --------- |
| `ingested` | `costroid: batch <id> ingested, <n> rows`, then one line for each pull request the rows name, with its page on the platform | 0 |
| `failed` | `costroid: batch <id> failed on ingest: <code>`. The contract's [failed batches](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.2#failed-batches) say what each code means | 1 |
| None within 60 s, or the request refused | A warning that the verdict is at `GET /exports/{batch_id}` | 0 |

In the `ingest` stage, each warning becomes a warning annotation, and any failure warns and passes the job, as a ledger outage does. The artifact `costroid-rows` keeps the rows for 7 days.

### Merge facts

Rows say what a pull request's runs spent. A merge fact says when the pull request ended: this pull request of this repository merged at this instant as this commit. With it the platform counts merged pull requests and dates what follows a merge. In the Tokenomics Foundation's VEST terms, a merge fact records a pull request's pass of Gate 1 ([`docs/terms.md`](terms.md#gate-1-and-gate-2)). `costroid merged` sends one fact per merged pull request by `PUT /merges/{merge_id}` of [`integration/v0.11`](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.11#the-merge-fact), or of `integration/v0.9`, `integration/v0.7`, `integration/v0.6` or `integration/v0.5` to a platform that states no later version. It reads `GET /identity` under `v0.11` first, then `v0.9`, `v0.7`, `v0.6` and `v0.5`, names the version it sends by on standard error, and sends nothing to a platform that states none of them. The document is the same in each, but for the [savings opportunities](#the-opportunities-a-pull-request-names) that `v0.11` alone takes:

```json
{"repo":"github.com/example/widgets","pull_request":1482,"merged_at":"2026-11-21T10:07:52Z","merge_commit_sha":"9f2c6e1ab47d03f58c1e7726d0b4a93e5f618c2d"}
```

`repo` is written as the rows' `costroid/repo` is, in lower case, the whole string with its host: a repository GitHub names `Example/Widgets` is `github.com/example/widgets`, the only form `integration/v0.6` [admits](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.6#letter-case). `pull_request` is the number their `costroid/pr` carries, so a reader joins the fact to the pull request's rows by the same strings. `merged_at` is GitHub's `merged_at`, in UTC, to the second. The merge id is the repository id and the pull request's number, joined by a hyphen: `903114-1482`. The same document sent again under it changes nothing.

Run it in a job on a push to the default branch, with the integration token and the job's own token. The daily schedule sends the closures of pull requests closed between pushes, as [Closures and sweeps](#closures-and-sweeps) says:

```yaml
on:
  push:
  schedule:
    - cron: "17 3 * * *"

jobs:
  merged:
    if: >-
      (github.event_name == 'schedule'
      || github.ref == format('refs/heads/{0}', github.event.repository.default_branch))
    runs-on: ubuntu-24.04
    permissions:
      pull-requests: read
      id-token: write
    steps:
      # A step that installs costroid, then:
      - name: Send the merge facts and the closures
        env:
          COSTROID_PLATFORM_URL: ${{ vars.COSTROID_PLATFORM_URL }}
          COSTROID_PLATFORM_TOKEN: ${{ secrets.COSTROID_PLATFORM_TOKEN }}
          GITHUB_TOKEN: ${{ github.token }}
        run: costroid merged --platform-url "$COSTROID_PLATFORM_URL" --installation-id "github-owner:$GITHUB_REPOSITORY_OWNER_ID"
```

The token needs `identity:read` and `merges:write`. `--platform-url` and `--installation-id` are read as `costroid export` reads them, and the installation must be bound, as [Bind the owner](#bind-the-owner) shows.

The command reads the push's commits from the event, asks GitHub's list of each commit's pull requests, `GET /repos/{owner}/{repo}/commits/{sha}/pulls`, and keeps a pull request only when its `merged_at` is set and its `merge_commit_sha` is that commit. An open pull request, and one whose merge put another commit on the branch, get no fact. A push that closed no pull request sends nothing, and the command says so and exits 0. A push that lists more than 100 commits is asked about at its tip alone, with a warning.

#### The opportunities a pull request names

A merge fact can say which [savings opportunities](infrastructure.md#savings-opportunities) of Costroid Platform the pull request acts on, so the platform measures each saving from the merge.

On GitHub nobody has to write anything. When the report finds that the change ends the cost an opportunity names, or makes the setting an entry of a list names, its comment says so. After the merge `costroid merged` reads that comment and sends the ids. It believes only a comment that a workflow or a GitHub App wrote, and only a report on the last commit of the pull request.

A person can name one too, and on GitLab a person has to, because a job's own token there cannot read the notes of a merge request. The description names each on a line of its own:

```markdown
Costroid-Opportunity: 3f6c2a8e-91d4-4b0f-a2e7-5c18d9b04e61
```

`costroid merged` reads the lines when it sends the merge fact. The fact of `integration/v0.11` and later carries their ids in the order written, and then the report's:

```json
{"repo":"github.com/example/widgets","pull_request":1482,"merged_at":"2026-11-21T10:07:52Z","merge_commit_sha":"9f2c6e1ab47d03f58c1e7726d0b4a93e5f618c2d","opportunities":["3f6c2a8e-91d4-4b0f-a2e7-5c18d9b04e61"]}
```

- A pull request that names none sends no such key. Commit messages are not read, and neither is a person's comment.
- An id is 1 to 64 letters, digits, `.`, `_` and `-`, with nothing after it on its line. A line of another form is left out, with a warning that counts it.
- A repeated id is sent once. A fact holds eight at most: the first eight go, and a warning names the others.
- An id the platform does not know links nothing and is not an error.
- A platform that states an earlier version gets the fact without the ids, and the command says so.

Write the line before the merge. A pull request merges once, so its first fact stands, and a line changed later makes a different one, which the platform refuses with 409 `MERGE_FACT_CONFLICT`. The one exception is the platform's own: a `token_verified` fact replaces an `unverified` one, whatever it names. Every daily sweep of the next 14 days reads the description again and asks the platform for the fact it holds. Where the description names an opportunity the held fact does not, the platform refuses it, and the sweep warns, counts the fact as sent and passes. The report's comment is read once, when the platform holds no fact yet. A fact the platform stored before it took opportunities is a different one too, so the ids of that merge are not added: link the pull request to the opportunity on Costroid Platform instead.

#### Why a push, and not the pull request's close

A job on a pull request's `closed` event runs the workflow file of the pull request's own changes, so the pull request's author decides what that job sends. A job on a push to the default branch runs the default branch's file. On a push, `GITHUB_SHA` is the commit the push put at the tip, and the job's run token names that commit in its `sha` claim, so the platform can hold the fact's commit to it. The contract's section [Who sends it](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.6#who-sends-it-and-what-the-run-token-proves) cites GitHub for each. On `schedule` and `workflow_dispatch` there is no push, so `costroid merged` sends only what the sweep finds: the merge facts a push job did not send, the closures and the sweep. On any other event it sends nothing, says which event it ran on, and exits 0.

#### What `token_verified` proves

The job's OIDC token rides with each fact in `Costroid-Run-Token`, minted for the tenant's rows audience as on an export. By `integration/v0.6`, the platform stores a fact as `token_verified` when that token verifies, its `sha` is the fact's `merge_commit_sha`, its `ref_type` is `branch`, and its `ref_protected` is `"true"`: the push was to a protected branch. `integration/v0.7` grades it the same way, and also needs the token's `ref` to begin `refs/heads/`. It then proves which repository and which run sent the fact, and that the run was on a protected branch at that commit. It proves nothing about `pull_request` or `merged_at`: the command reads both from GitHub, and the platform does not check them. So a `token_verified` fact does not prove that the commit closed this pull request, or when. `integration/v0.5` grades a fact the same way without `ref_protected`, so a `token_verified` fact of that version can come from any branch.

#### The grade needs a protected branch

A branch other than the default runs its own copy of the workflow file. Without the protected branch, anyone who can push a branch could send a fact that reads `token_verified`. The rule has two costs, which [What the grade costs](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.6#what-the-grade-costs) states:

- A repository whose default branch is not protected gets only `unverified` facts. Protect the default branch, by a branch protection rule or a ruleset, to have its facts read `token_verified`.
- A protected branch that is not the default passes too. So the stored fact carries the branch the run token named, in `ref`, and a reader shows it beside the fact.

`costroid merged` names that branch on each `token_verified` fact, by its name after `refs/heads/`, and `--json` prints the whole `ref`:

```text
costroid: merge 903114-1482, pull request 1482 of github.com/example/widgets: stored as token_verified, from a push to the protected branch main
```

#### When a fact reads `unverified`

Any other fact is stored as `unverified`, and the command says why when the cause is one of its send:

| Cause | The line |
| ----- | -------- |
| The job holds no `id-token: write`, so no run token went with the fact | `costroid: merge <id> reads unverified because no run token went with it: give the job id-token: write, so the run token names the commit` |
| The fact's commit is not the tip of the push | `costroid: merge <id> reads unverified because its commit <sha> is not the tip of the push, <sha>, which the run token names, as in a merge queue's group` |
| By `integration/v0.6` or later, the push was to a branch that is not protected. The command reads that from the job's `GITHUB_REF_PROTECTED`, `false`, and prints nothing when the variable is absent | `costroid: merge <id> reads unverified because the push was to a branch that is not protected, and a merge fact reads token_verified only from a protected branch` |

A fact can have more than one cause, and each gets its line. A merge queue's group puts more than one pull request's commit on the branch in one push. The run token names the tip alone, so only the pull request merged as the tip reads `token_verified`, and the group's others read `unverified`. That is an honest cause, not a defect: those facts still count the merge and date it. `GITHUB_REF_PROTECTED` only names a cause. Whatever it holds, the run token goes with each fact, and the platform grades it from the token.

#### What the platform answers

`costroid merged` prints the code the platform sent and no other part of its answer. A 5xx, or a lost connection, is sent again every 2 s for up to 60 s, as `costroid export` asks for a verdict.

| Answer | `costroid merged` | Exit code |
| ------ | ----------------- | --------- |
| 201 | `costroid: merge <id>, pull request <number> of <repo>: stored as <grade>`, and on a `token_verified` fact by `integration/v0.6` or later, `, from a push to the protected branch <branch>` | 0 |
| 200 | The same line, with `already held as <grade>` and ending `, so nothing changed` | 0 |
| 402 `PLAN_WRITES_REFUSED` | A warning. Nothing in the fact is wrong, and nothing keeps it: run the job again once the plan allows writes | 0 |
| 429 `QUOTA_MERGES_PER_DAY` | A warning. The tenant stored as many merge facts today as it may, and nothing keeps this one: run the job again after midnight UTC. A sweep, a closure and a revert have limits of their own, `QUOTA_SWEEPS_PER_DAY`, `QUOTA_CLOSURES_PER_DAY` and `QUOTA_REVERTS_PER_DAY`, and the same cure | 0 |
| Any other 429 | A warning, with the seconds in `Retry-After`: run the job again later | 0 |
| 409 `INSTALLATION_NOT_BOUND` | A warning that names `costroid connect`, then run the job again | 0 |
| 409 `MERGE_FACT_CONFLICT` | The refusal line, then that the pull request already holds a different fact. A pull request merges once, so the command does not send it again. By `integration/v0.11` it adds that a `Costroid-Opportunity:` line changed after the merge makes a different fact, and a [sweep](#closures-and-sweeps) warns and exits 0 | 1 |
| 401, 403 or 422, or 503 `INSTALLATION_PROOF_KEYS_UNAVAILABLE` still answered when the 60 s of resends end | The refusal line, then the contract's meaning of its code | 1 |
| Any other refusal | `costroid: Costroid Platform refused merge <id>: <status> <code>` | 1 |

The facts of one push are sent in turn, and the exit code is the worst answer's. A platform that cannot be reached ends the command with exit code 125.

`--json` prints, on standard output, one object per fact sent: `schema`, which names it `costroid.merged/0.1`, `merge_id`, `pull_request`, the `status` the platform answered, `run_identity` and, on a `token_verified` fact by `integration/v0.6` or later, its `ref`, or the refusal's `code`. The lines above go to standard error, with or without it. `--dry-run` prints each fact as one object, `costroid.merged-fact/0.1` with its `merge_id` and `document`, and sends nothing to the platform, so it needs neither the integration token nor the platform's flags:

```sh
costroid merged --dry-run
```

#### On GitLab CI

The template's job `costroid:merged` sends the merge facts of a project. It runs on each push to the default branch, under the same three variables as `costroid:connect`, which [Bind the owner](#bind-the-owner) lists. Give the token `merges:write` beside its other scopes. There is nothing else to set up: the job asks GitLab with its own `CI_JOB_TOKEN`, which may read a commit's merge requests ([CI/CD job token](https://docs.gitlab.com/ci/jobs/ci_job_token/), read 2026-12-23).

```json
{"repo":"gitlab.com/example/tools/widgets","pull_request":12,"merged_at":"2026-11-21T10:07:52Z","merge_commit_sha":"9f2c6e1ab47d03f58c1e7726d0b4a93e5f618c2d"}
```

The merge id is `gitlab-`, the project's id and the merge request's number: `gitlab-4242-12`. `merge_commit_sha` is the commit the merge put on the branch: the merge commit, or on a fast-forward merge the squash commit, or the merge request's last commit. A `Costroid-Opportunity:` line in the merge request's description goes with the fact, as on GitHub.

The job's [ID token](https://docs.gitlab.com/ci/secrets/id_token_authentication/) rides with the fact, as `COSTROID_PLATFORM_RUN_TOKEN`, by [`integration/v0.14`](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.14#the-merge-fact). The platform stores the fact as `token_verified` when the token names the fact's commit, a pipeline of a push, and a protected branch. GitLab protects the default branch of a new project. A platform that states an earlier version takes no run token from GitLab, so the fact goes without one and reads `unverified`, and the command says so.

- The job runs in the stage `test`, or in the one you [set on `.costroid-agent`](recipes.md#gitlab-ci), so it runs in a project with no other job too. GitLab starts no pipeline whose jobs all stand in `.post` ([CI/CD YAML reference](https://docs.gitlab.com/ci/yaml/), read 2026-11-08).
- The job does not wait for the rest of the pipeline and never fails it. When the platform refuses the fact or cannot be reached, GitLab marks the job with a warning, and you can run it again.
- It asks about the pushed commit alone, since each merge on GitLab is a push of its own.
- When GitLab cancels the pipeline before the job starts, as [auto-cancel](https://docs.gitlab.com/ci/pipelines/settings/) can when another push follows at once, the next job's sweep sends that merge's fact, which reads `unverified`.
- A [GitLab you run](connect.md#on-a-gitlab-you-run) sends too. Each server numbers its own projects, so in every id the first 12 digits of the SHA-256 of its host follow `gitlab-`: for `gitlab.example.com` the merge id is `gitlab-b84e2e8ded4f-4242-12`.

On 2026-12-23 the job ran so on a self-managed GitLab CE 19.5.1, after a merge commit, a squash, a fast-forward and both of the last two together. Each fact named its merge request and the pushed commit, and the ID token named the same commit and a protected branch. A scheduled pipeline there then stated the closure of a merge request that closed without a merge. `go test -tags gitlab ./e2e/gitlab` repeats the run. Nobody has run it on gitlab.com yet.

After the facts, the job sends the [closures and a sweep](#closures-and-sweeps) of the past 14 days, so Costroid Platform can show the project's merged share. The closure id is `gitlab-`, the project's id and the merge request's number, and the sweep id ends in the pipeline's id and the job's: `gitlab-4242-88120-731905`. GitLab.com's ID token goes with both [by `integration/v0.15`](#by-integrationv015). By an earlier version, and from a GitLab you run, they go without one and read `unverified`.

- Each push to the default branch sweeps. In a project with days between two pushes, a [pipeline schedule](https://docs.gitlab.com/ci/pipelines/schedules/) on the default branch keeps the share up to date, and the one `costroid:connect` needs serves both.
- To send the closures of a longer past once, start a pipeline by hand on the default branch with the variable `COSTROID_SINCE` set to a day such as `2026-09-07`, up to 400 days back.

#### Closures and sweeps

A merge fact says a pull request ended in a merge. A closure says one ended without: this pull request of this repository closed at this instant, and did not merge. With both, the platform can tell what share of the pull requests that ended in a span merged, and what the others cost. By [`integration/v0.9`](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.9#the-closure) or later, after the merge facts, `costroid merged` sends a closure by `PUT /closures/{closure_id}` for each pull request that closed without a merge:

```json
{"repo":"github.com/example/widgets","pull_request":1483,"closed_at":"2026-12-03T02:17:04Z"}
```

`repo` and `pull_request` are written as in a merge fact. `closed_at` is GitHub's `closed_at`, in UTC, to the second. The closure id is the repository id and the pull request's number, joined by a hyphen: `903114-1483`. A merge fact outranks a closure, so the platform refuses a closure for a pull request that holds one, with 409 `CLOSURE_MERGED`, and the command counts that as sent.

A pull request can open again after its close. Its cost is then pending again, so the command withdraws its closure by `DELETE /closures/{closure_id}`. A platform cannot tell a pull request that closed without a merge from one that no closure ever reached. So the command ends with a sweep, `PUT /sweeps/{sweep_id}`, which states that every closure from one instant to another was sent:

```json
{"repo":"github.com/example/widgets","from":"2026-11-22T03:17:04Z","to":"2026-12-06T03:17:04Z"}
```

The sweep id is the repository id, the run id and the run's attempt: `903114-16990415532-1`. The platform shows the merged share and the cost per merged pull request only up to the instant its sweeps cover without a gap, and a pull request that ended after that instant counts as pending. When a merge fact, a closure or a withdrawal is refused, the command sends no sweep, says so, and the next run sends it.

A merge fact comes from the push job. When that job fails, the pull request has no fact, and the platform would count it as pending. So the sweep also sends the merge fact of each merged pull request in its span, unless this run's push already sent it. A fact the platform holds answers 200 and changes nothing. A new one reads `unverified` unless the run token names its commit, and a push job's `token_verified` fact replaces it later. Since the sweep goes only once every fact is stored, a merge before the sweep's end always has its fact.

How the command finds them:

1. It lists the repository's closed pull requests, then its open ones, by `GET /repos/{owner}/{repo}/pulls` sorted by the time GitHub last updated them, back to the sweep's first instant. A close and a reopening both update a pull request, so the lists hold every one of the span. Each list is read to 1,000 pull requests at most. Past that, the sweep starts a second after the oldest one read, with a warning. GitHub pages the list by number, so a pull request that closes or opens again during the read moves the next ones up a place, and one of them can go unread. A list longer than one page is therefore read again until two reads agree. If three reads never agree, the command sends the closures and no sweep, and the next run reads the span again.
2. It sends the merge fact of each merged pull request of the closed list that this run's push did not send, by `PUT /merges/{merge_id}`.
3. It asks the platform which of those pull requests hold a closure, by `GET /closures?repo=&pull_requests=`, 100 at a time.
4. It withdraws the closure of each open pull request that holds one, and sends a closure for each closed pull request that did not merge, unless the platform holds the same `closed_at` as `token_verified` already.
5. It sends the sweep. The sweep ends at the instant in the `Date` header of GitHub's first answer to the closed list, or at the runner's clock when that is earlier, so a runner's clock ahead of GitHub's claims no second the list could not hold.

By `integration/v0.22` it sends the [reverts](#reverts) too, before the sweep.

The span starts 14 days before the run, which covers a daily job that missed a few days. Pass `--since` with a day once to send the closures of a longer past, up to 400 days back:

```sh
costroid merged --platform-url "$COSTROID_PLATFORM_URL" --installation-id "github-owner:$GITHUB_REPOSITORY_OWNER_ID" --since 2026-09-07
```

A closure and a sweep go with the run token, as a merge fact does, and are graded the same way: `token_verified` when the token verifies, names this repository, and its `ref_protected` is `"true"`. A closure does not need the token to name a commit, so a run on a schedule sends closures too, and they carry the grade its token earns. No recorded schedule run is cited here yet to show which grade that is on a protected default branch. Nothing more of the job is needed: GitHub is asked with `pull-requests: read`, and the platform token's `merges:write` covers the three paths. A platform that states a version before `integration/v0.9` gets the merge facts alone, and the command says it sent no closure.

`--dry-run` prints each closure after the facts, as one object, `costroid.merged-closure/0.1` with its `closure_id` and `document`. Which closures a reopened pull request would withdraw needs the platform's answer, so none is printed.

##### By `integration/v0.15`

`costroid merged` asks for [`integration/v0.22`](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.22#the-merge-fact) first, then for [`integration/v0.15`](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.15#the-merge-fact), before every version named above. By both a run cannot vouch for what came after its token: a merge or a close more than 60 seconds later than the run token is refused. So the command leaves such a pull request to the next run and says how many, and its sweep ends when the token was issued, if that is earlier than the instant step 5 names.

A GitLab job gets its one token when it starts. What closes while the job runs therefore waits for the next one, and the merged share follows at the next push or schedule.

What the platform makes of them is in [`docs/terms.md`](terms.md#merged-share-unmerged-cost-and-cost-per-merged-pull-request).

#### Reverts

A merged pull request can be taken back by a later one. The merge fact stays true, and a revert stands beside it: this merged pull request says that it reverts that one. With it the platform can tell how many of the merged pull requests were reverted since, and what their runs cost. By [`integration/v0.22`](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.22#the-revert), after the closures, `costroid merged` sends a revert by `PUT /reverts/{revert_id}` for each such pair:

```json
{"repo":"github.com/example/widgets","pull_request":1482,"reverted_by":1490,"reverted_at":"2026-12-05T09:12:40Z","stated_in":"description"}
```

`pull_request` is the one that was reverted, and `reverted_by` the one that says so. `reverted_at` is the instant `reverted_by` merged. `stated_in` is `description`, or `commit` when the words stand in the message of a commit. The revert id is the repository id and the two numbers, the reverting one first: `903114-1490-1482`.

The command reads the words that git, GitHub and GitLab write by themselves, and guesses nothing from the code:

| Where | The words |
| ----- | --------- |
| The description | `Reverts example/widgets#1482` or `Reverts #1482`, which GitHub's Revert button writes |
| The description | `This reverts merge request !1482`, which GitLab writes |
| The description | `This reverts commit <sha>`, which `git revert` writes, with the whole SHA |
| A commit's message, when the description says none of these and the title begins with `Revert` or `Reapply` | `This reverts commit <sha>`, or on GitLab `This reverts merge request !1482` |

It then asks whether the words stand for the whole of a pull request that merged earlier:

- A commit stands for a pull request when the pull request merged as that commit, or when as many of its commits are named as it has. One that reverts some of another's commits is not sent, and the command says how many it named.
- On GitHub the reverting pull request must change at least half of the files the other one changed. Below that it is not sent, and the command says so.
- Words in a comment that the page does not show, in a block of code or in a quoted line name nothing. `Reverts #1482 except the migration` names nothing either.
- One pull request states 20 reverts at most, those of the highest numbers.

A revert is the pull request's own word. Nobody compares the code before and after, so it does not prove that the change is gone. A revert pushed to the branch without a pull request, or written by hand in other words, is not seen. A pull request merged by rebase lands as several commits and GitHub names the last one, so a revert of that commit alone reads as a revert of the whole, unless it changes fewer than half of the files. The branches the two pull requests merged into are not compared either: a revert that merged into a release branch counts for a pull request that still stands on the default branch.

**To take a wrong one back**, correct the description of the merged pull request, or its title when the words stand in a commit. The command asks the platform which reverts each pull request holds, by `GET /reverts?repo=&reverted_by=`, and withdraws by `DELETE /reverts/{revert_id}` each one that the pull request no longer states. An edit updates the pull request, so the next run finds it.

Once every revert is stored, the sweep says so with one more key:

```json
{"repo":"github.com/example/widgets","from":"2026-11-22T03:17:04Z","to":"2026-12-06T03:17:04Z","reverts":true}
```

When a pull request's words cannot be read, or the platform refuses a revert, the command warns or names the refusal, and the sweep goes without the key. The merged share then stays up to date, and the platform does not know the reverts of those days. A refused revert exits as a refused closure does, and `QUOTA_REVERTS_PER_DAY` has the cure of the other daily limits. One run stops after 500 questions about reverts, since GitHub gives the workflows of a repository 1,000 requests an hour together. It reads the newest pull requests first. A run with `--since` of a longer past can need more than that in a large repository, and then its sweep goes without the key.

The job needs nothing new. GitHub is asked with `pull-requests: read`, GitLab with the job's `CI_JOB_TOKEN`, and the platform token's `merges:write` covers the paths. A platform that states an earlier version gets no revert, and the command says so.

**On GitLab** no check of the files stands behind a revert. A job's token reads neither the diff nor the commits of a merge request ([fine-grained permissions](https://docs.gitlab.com/ci/jobs/fine_grained_permissions/), read 2026-12-29), so the command reads the description and the message of the one commit that the merge request merged as. The revert id is `gitlab-`, the project's id and the two numbers: `gitlab-4242-16-12`. On 2026-12-29 the command, run dry with a job's token, found the reverts of a self-managed GitLab CE 19.7 so. Nobody has run it on gitlab.com yet.

`--dry-run` prints each revert after the closures, as one object, `costroid.merged-revert/0.1` with its `revert_id` and `document`. Which reverts would be withdrawn needs the platform's answer, so none is printed.

## Files for another tool

`costroid export --format` writes the rows file as a file another cost tool imports, and sends nothing. It writes to `--out`, or to standard output when `--out` is absent:

```sh
costroid export --rows rows.jsonl --format vantage --out costs.csv
```

Every amount is written as the row states it. None is converted, rounded or added up, and each row keeps its own currency.

Every format reads an amount as `costroid policy` does: a plain decimal of at most 64 characters and 12 fractional digits, with no sign and no exponent. A rows file with an amount such as `-5`, `1e3` or `NaN` is refused at its line, and no file is written. The CSV that `costroid export` sends to Costroid Platform is held to the same rule.

A spreadsheet runs a cell that starts with `=`, `+`, `-`, `@`, a tab or a carriage return as a formula. So in the file `focus-csv` writes, a cell of words whose text starts with one of those six, after any apostrophes it begins with, is written behind one more apostrophe, which a spreadsheet reads as text. A reader gets the row's text back by removing one apostrophe from a cell that starts with one and, after its apostrophes, starts with one of the six. An apostrophe the row's own text began with stays, so the rule loses nothing. An amount never needs it, since no amount starts with any of the six. The CSV sent to Costroid Platform is written as the rows state it, with no apostrophe added.

| `--format` | The file |
| ---------- | -------- |
| `focus-csv` | FOCUS 1.5 CSV: the row contract's 46 columns, the CSV Costroid Platform takes, with every credential named as [A credential's name](#a-credentials-name) says. 41 are FOCUS 1.5 columns, and 5 are Costroid's own, each named with the `x_` prefix FOCUS requires of a custom column |
| `vantage` | A Vantage custom provider's CSV |
| `datadog` | A Datadog Custom Costs CSV |
| `harness` | A Harness custom cost CSV, in FOCUS 1.1 columns |
| `cloudability` | A Cloudability FOCUS 1.1 drop: a gzip CSV and its manifest for each billing period, under the directory `--out` names |
| `ternary` | FOCUS 1.2 CSV, one file for each UTC day, under the directory `--out` names |
| `focus-1.5` | FOCUS 1.5, with its token and credential columns and its metadata, under the directory `--out` names. It leaves out the informational rows. It is the one format that takes rows of the strict profile, when every row is strict |

A row's `BilledCost` is 0, because Costroid issues no invoice, and FOCUS requires 0 there of anyone who does not invoice the charge. The row's figure is in `EffectiveCost`: the priced figure of a `measured` row, and 0 on a `list_equivalent` row, whose figure is never shown as billed. [The row contract](https://github.com/Costroid/costroid-schemas/tree/main/focus-row/v0.11#which-cost-column-holds-what) lists each cost column by basis. Vantage and Datadog read their cost from `BilledCost`, so both files carry the row's `EffectiveCost` there. Harness reads `EffectiveCost`. The Cloudability, Ternary and FOCUS 1.5 files are whole FOCUS files, so each keeps `BilledCost` at 0 and the figure in `EffectiveCost`, as the row states them. A FOCUS 1.5 file of strict rows keeps `EffectiveCost` at 0 too, and the figure in `x_CostroidMeasuredCost`, as [Strict rows](#strict-rows) says. Every other format refuses a strict row.

Every file keeps the row's `Tags`, so the repository, pull request, commit, run and cost basis of each figure travel with it. Datadog's file carries each tag that every row has as a column of its own, as [Datadog](#datadog) says.

### A credential's name

FOCUS 1.2, 1.4 and 1.5 say `SubAccountName` "MUST NOT be null when SubAccountId is not null" (`subaccountname.md` at the tags `v1.2`, `v1.4` and `v1.5`). So a row that names a credential in `SubAccountId` names it in `SubAccountName` too, and a row with no `SubAccountId` states neither. A name Costroid makes is made from the credential's id alone, so the credential has the same name on every row, whichever command wrote it:

| The credential | `SubAccountName` |
| -------------- | ---------------- |
| A key `costroid run --gateway` made, whose id is the SHA-256 of the key in 64 lower-case hexadecimal digits | `gateway key ` and the whole id, because a part of the id could name two keys |
| One a run names with `--credential` or `COSTROID_CREDENTIAL`, or a sender to `costroid serve` states | The credential itself, such as `apikey_01Example` |
| A sub account a FOCUS file names, read by `costroid ingest-run --from focus` | The name the file states, else the id |

A credential that opens with `sk-`, as a provider key does, gets no name, so a key that reached `SubAccountId` is never copied into a second column. `--credential` refuses that shape.

Rows written by releases made up to 2026-12-06 state no name. Every format names such a row's credential as a row written now would, and the rows file and the CSV `costroid export` sends to Costroid Platform keep each row as it was written.

### Older FOCUS versions

FOCUS 1.1 and 1.2 have `ProviderName` and `PublisherName`, which FOCUS 1.5 does not, and lack `ServiceProviderName` and `HostProviderName`, which 1.5 has. The `harness`, `cloudability` and `ternary` files read `ProviderName`, and `PublisherName` where the file has it, from the row's `ServiceProviderName`: the provider that sells a model's tokens and, in a row Costroid writes, the one that produces them. `HostProviderName` has no 1.1 or 1.2 column, so the Cloudability and Ternary files carry it as the custom column `x_HostProviderName`, after every FOCUS column, as FOCUS 1.1's column ordering asks of a custom column. Their four `x_Costroid` columns stay as they are. Every other column keeps its name. The column lists are the specification's at the tags [v1.1](https://github.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS_Spec/tree/v1.1/specification/columns) and [v1.2](https://github.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS_Spec/tree/v1.2/specification/columns), read 2026-11-12.

A row whose four date columns are not UTC instants to the second, as `2026-10-14T09:31:02Z`, is refused by these files, so no charge moves to another day or period to fit.

Those figures are the same spend the provider bills. If the tool also imports the provider's own bill, do not add the two.

### Vantage

Vantage's [custom providers page](https://docs.vantage.sh/connecting_custom_providers), read 2026-11-08, states: "Vantage supports columns from FOCUS 1.1–1.3." The file holds the 15 columns of that page a row fills, in the page's order: `ChargeCategory`, `ChargePeriodStart`, `BilledCost`, `ServiceName`, `ChargePeriodEnd`, `BillingCurrency`, `ConsumedQuantity`, `ConsumedUnit`, `BillingAccountId`, `SubAccountId`, `RegionId`, `RegionName`, `ServiceCategory`, `ServiceSubcategory` and `Tags`. Each is the row's column of the same name, but `BilledCost`, which is the row's `EffectiveCost`. A row has no `ResourceId` or `ResourceType`.

The file has no `EffectiveCost` column. The page states that when `EffectiveCost` is "provided and different from `BilledCost`, Vantage records the row at `EffectiveCost` and adds a separate `Discount` charge for the `BilledCost − EffectiveCost` difference". The row's two columns as they are would add a discount that no provider gave.

The page states: "Note that there is a maximum of 10,000 rows and a file size of 2MB allowed." It does not say whether 2MB is 2,000,000 or 2,097,152 bytes, so a file stays within 2,000,000. Past either limit the rows go to more than one file, each with the header: `--out costs.csv` writes `costs-1.csv`, `costs-2.csv` and on. Rows that need more than one file are not written to standard output.

Vantage takes a currency other than USD, and the page states: "Check that currency conversion is also enabled." The file keeps each row's currency.

[Send the day's file](#send-the-days-file) uploads it once a day from a scheduled job.

### Datadog

Datadog's [Custom Costs page](https://docs.datadoghq.com/cloud_cost_management/setup/custom/), read 2026-11-08, names six required columns and states: "The required fields must appear as columns in your CSV in the order listed above." The file holds them in that order:

| Column | From the row |
| ------ | ------------ |
| `ProviderName` | `ServiceProviderName`, the column that replaced `ProviderName` in FOCUS 1.3 |
| `ChargeDescription` | `ChargeDescription` |
| `ChargePeriodStart` | The UTC day of `ChargePeriodStart`, as `YYYY-MM-DD` |
| `ChargePeriodEnd` | The UTC day of the charge's last instant. A row's `ChargePeriodEnd` is exclusive, and Datadog's is the "Last day of a charge (inclusive)", so a charge that ends at midnight ends the day before |
| `BilledCost` | `EffectiveCost` |
| `BillingCurrency` | `BillingCurrency` |

The page states of `BillingCurrency`: "Must be USD." A rows file with a row in another currency is refused whole. The line names each such row by its place and its `x_CostroidRowId`, and no file is written. Write `focus-csv` or `vantage` for those rows instead.

"For a CSV file, add a column per tag." Each tag key becomes a column after the six, named as the key, such as `costroid/repo`. The page also states: "NULL or blank ("") parameter values are not accepted." So a tag gets a column only when every row carries it with a value, and the command names the tags it left out. `costroid/cost_basis` is on every row Costroid writes, so each figure keeps its basis. A value past the page's 1,000 characters, or blank in a required column, refuses the file and names the row.

[Send the day's file](#send-the-days-file) uploads it once a day from a scheduled job.

### Harness

Harness's [custom cost provider page](https://developer.harness.io/cloud-cost-management/integrations/custom-cost-provider), read 2026-11-12, states: "All uploads must follow the FOCUSv1 specification. The following fields are mandatory." Its link for FOCUSv1 is the FOCUS 1.1 specification. The file holds the page's 17 fields in the page's order: `BillingAccountId`, `BillingAccountName`, `BillingPeriodStart`, `BillingPeriodEnd`, `ChargeCategory`, `ChargePeriodStart`, `ChargePeriodEnd`, `ConsumedQuantity`, `EffectiveCost`, `ProviderName`, `RegionName`, `ResourceId`, `ServiceName`, `SkuId`, `SubAccountId`, `SubAccountName` and `Tags`. Each is the row's column of the same name, but `ProviderName`, which is the row's `ServiceProviderName`. `ResourceId` is null, because a row is no resource.

`BillingCurrency` and `ConsumedUnit` follow them. The page lists neither. FOCUS 1.1 states `EffectiveCost` in `BillingCurrency` and counts `ConsumedQuantity` in `ConsumedUnit`, so each figure keeps its currency and each count its unit: `Tokens`, `Informational Tokens` or `Credits`. The page names no currency rule, so the file keeps each row's currency.

The page states of `BillingPeriodStart`: "Must match invoice month on upload." So each file holds one billing period, and the command's line names it. It also states: "File size limit: 20 MB per upload. Split larger files before uploading." It does not say whether 20 MB is 20,000,000 or 20,971,520 bytes, so a file stays within 20,000,000. Past either bound the rows go to more than one file, each with the header: `--out costs.csv` writes `costs-1.csv`, `costs-2.csv` and on, the earlier billing period first.

The page states "no nulls" for `BillingAccountId`, both billing period columns, `ChargeCategory`, both charge period columns, `EffectiveCost`, `ProviderName` and `ServiceName`, and lists `Usage`, `Purchase`, `Tax`, `Credit` and `Adjustment` as `ChargeCategory`'s allowed values. A row that misses either refuses the file, and the line names it.

The page states that `ProviderName` "Should match the ProviderType used when setting up the integration." Name the source after the provider in the rows' `ServiceProviderName`. The page documents an upload in the console only: "Select the External Cost Data Sources tab. Click + Create New. Fill in the required details and upload your FOCUS CSV file." So no command can upload it from a CI job.

### Cloudability

IBM Cloudability's [FOCUS ingress page](https://www.ibm.com/docs/en/cloudability-commercial/cloudability-essentials/saas?topic=cloudability-connect-custom-data-focus-ingress), read 2026-11-12, states that Cloudability "currently supports" FOCUS 1.0 and 1.1, that a CSV is compressed with gzip, and that each drop lies at:

```text
<Root Directory>/<Optional_Sub_Directories>/<Vendor>/<Report_Period>/<Epoch Time Folder>/<prefix>-Manifest.json
```

The rows are FOCUS 1.5, so the file is their FOCUS 1.1 form, as [Older FOCUS versions](#older-focus-versions) says. `--out` names a directory, and `--root-dir` the bucket or container the manifest names:

```sh
costroid export --rows month.jsonl --format cloudability --out drops --root-dir example-focus-drops
```

For each billing period the rows name, the command writes a folder under `drops`:

| Part of the path | What it is |
| ---------------- | ---------- |
| `Costroid` | The vendor, "A vendor name which would help in identifying the vendor type". Enter `Costroid` as the vendor when you connect the bucket |
| `20261001-20261101` | The billing period, from its first day to the day its end falls on. The page states it "must be in the formats YYYYMMDD-YYYYMM(+1)DD" |
| `1794475800` | The export's time in seconds since 1970, which "will be used to identify the latest drop for month-to-date data" |
| `costroid-cost-and-usage.csv.gz` | The rows, compressed with gzip |
| `costroid-Manifest.json` | The manifest. "The M in Manifest should always be capitalized." |

The manifest holds the page's required fields and two of its optional ones:

```json
{
  "compression": "GZIP",
  "content_type": "CSV",
  "root_dir": "example-focus-drops",
  "all_report_keys": [
    "Costroid/20261001-20261101/1794475800/costroid-cost-and-usage.csv.gz"
  ],
  "updated_at": "2026-11-12T09:30:00Z",
  "focus_version": "1.1"
}
```

`all_report_keys` is "the list of only new absolute file paths excluding the root directory". The page's table reads "CSV : gzip" for `compression`, and its one sample manifest writes the value as `GZIP`, which the manifest follows. `focus_version` "must match the exact FOCUS Spec version". The page states that dates in Parquet "must be stored as ISO-8601 UTC strings" in the form `YYYY-MM-DDTHH:mm:ssZ`, which is the form every row's dates take.

The page states: "All the data that is uploaded to any of the storage services must be the entire month-to-date data." So build each drop from every rows file of the month so far, not from one run's. The artifact `costroid-rows` lasts 7 days, so keep each run's rows file where the month's drop can be built from it. Copy the folder `Costroid` and its contents to the root of the bucket, keeping the paths. The page states no limit on size and no rule on currency, so the file keeps each row's currency.

### Ternary

LiteLLM's [Ternary page](https://docs.litellm.ai/docs/observability/ternary.md), read 2026-11-12, states that a gateway "transforms recent spend into FOCUS 1.2 CSV and uploads one file per UTC day", and that "Each day maps to one file, so re-sending a day replaces it rather than double-counting." `--out` names a directory, and the command writes one FOCUS 1.2 file in it for each UTC day a row's charge starts on, named for the day, such as `2026-10-14.csv`. A charge that runs past midnight is in the day it started.

The file is the rows' FOCUS 1.2 form, as [Older FOCUS versions](#older-focus-versions) says, with `InvoiceId` beside it. FOCUS 1.2 recommends `InvoiceId` and requires it to be null on a charge that no invoice holds, which is every row Costroid writes.

Since a day sent again replaces the day, a day's file must hold every row of that day. Write it once the UTC day is over, from every rows file of the day. LiteLLM's page states that the upload asks Ternary for a URL with `POST {TERNARY_BASE_URL}/external-cost-sources/v1/{TERNARY_CONNECTION_ID}/upload-url` and the body `{"day": "YYYY-MM-DD"}`, and that "Ternary returns a short-lived signed Google Cloud Storage URL for exactly that day's file, plus the headers the upload must carry." It does not name the fields of that answer, so this page gives no upload command.

Ternary's [Bring Your Own Data page](https://docs.ternary.app/docs/focus), read 2026-11-12, reads CSV from a bucket every four hours and states that "Column names must be valid BigQuery identifiers", which every column of the file is. It also states: "Tags or other JSON-heavy columns can cause “response too big” errors during the update lineage step. Leave these columns unmapped." A file loaded that way leaves out `Tags`, and with it the repository, pull request, run and basis of each figure.

### Microsoft FinOps hubs

Costroid writes no Parquet. Microsoft's [FinOps hubs data processing page](https://learn.microsoft.com/en-us/cloud-computing/finops/toolkit/hubs/data-processing), read 2026-11-12, states that data from outside Cost Management goes to the `ingestion` container as Parquet, at:

```text
ingestion/{dataset}/{date-folder-path}/{scope-id-path}/{ingestion-id}__{original-file-name}.parquet
```

For cost rows, `{dataset}` is `Costs`, and `{date-folder-path}` as `{yyyy}/{mm}` keeps "the latest ingestion per month". The page states of `{ingestion-id}`: "This value is used to remove previously ingested data in the same folder path." So each ingestion holds the month's rows so far. Once every file is in place, an empty `manifest.json` in the same folder starts the ingestion. The page states that "support for non-Azure data hasn't been explicitly tested in the latest release", and it names no column type or FOCUS version for such a file. Hubs convert the data they ingest to FOCUS 1.2, which the `ternary` files are.

To try it, write the month's rows as `ternary`, then convert the files to one Parquet file with a tool of your own. With DuckDB, `all_varchar` keeps every amount as the decimal string the row wrote. The command below ran with DuckDB 1.5.5 on 2026-11-12:

```sh
costroid export --rows month.jsonl --format ternary --out days
duckdb -c "COPY (SELECT * FROM read_csv('days/*.csv', all_varchar = true)) TO 'costroid.parquet' (FORMAT parquet)"
```

Place it at `ingestion/Costs/2026/11/costroid/<ingestion-id>__costroid.parquet`, then add the empty `manifest.json` beside it.

### FOCUS 1.5

FOCUS 1.5 was released on 2026-12-03 as the tag [v1.5](https://github.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS_Spec/releases/tag/v1.5) of the specification, with the files `FOCUS_spec-v1_5.pdf`, `FOCUS_specification-v1.5.zip` and `model-1.5.json`. `--format focus-1.5` writes the rows with the columns 1.5 adds. Read 2026-12-06, from the tag's `specification` directory and `model-1.5.json`.

```sh
costroid export --rows rows.jsonl --format focus-1.5 --out focus
```

`--out` names a directory, laid out as the specification's metadata examples lay theirs out:

| File | What it holds |
| ---- | ------------- |
| `data/cost-and-usage.csv` | The rows |
| `data/cost-and-usage-metadata.json` | The schema the rows conform to, by its `SchemaId`, and the data file's bytes and rows |
| `metadata/data_generator.json` | `{"DataGenerator": "Costroid"}` |
| `metadata/dataset_instances.json` | The one dataset instance, `Costroid rows`, of the dataset `CostAndUsage` |
| `metadata/schemas/schema-<SchemaId>.json` | `FocusVersion`, the date the schema was written, and each column's name and type, in the file's order |

The schema declares `FocusVersion` `1.5`. Its id is derived from the version and the columns, so the same columns keep the same id.

The file holds 40 of the row contract's 41 FOCUS columns, in the specification's alphabetical order, then four of the five `x_Costroid` columns. It leaves out `ResourceId`, because FOCUS 1.5 asks for a `ResourceType` beside it and a row states none, and `x_CostroidRequestKey`. Four of the FOCUS columns are new in 1.5, and each is the row's own cell. On a row an earlier release wrote, the file fills them from the row's other columns:

| Column | From the row |
| ------ | ------------ |
| `SkuPriceDetails` | `ModelId`, the model in `SkuId`, which is the model the row is priced as (a row `prices.models` priced as another model keeps the reported name in its `costroid/model` tag), and the token properties of the row's class in `SkuMeter`, as the next table shows. A row states no model developer, family or version, so the file names none. A row the fallback tier priced adds `x_CatalogSkuPriceId`, as [A fallback row's price](#a-fallback-rows-price) says |
| `CredentialId` | The row's `SubAccountId`: the credential a run named with `--credential` or `COSTROID_CREDENTIAL`, or the id of the key `costroid run --gateway` made. Null where `SubAccountId` is null or is the session id, which names no credential, and on an infrastructure estimate |
| `RequesterDetails` | One `Credential` entry where `CredentialId` is not null, and null where it is. A gateway key's id, 64 lower-case hexadecimal digits, names an API key: `[{"key":"Credential","value":{"Type":"API Key"}}]`. Any other credential is a name the rows state, and Costroid does not know what kind of credential it is: `[{"key":"Credential","value":{"x_CredentialBasis":"stated"}}]` |
| `PrincipalId` | Null on every row: no row states a principal |

FOCUS 1.5 requires the entry's `value` to hold at least one property, and describes `Type` as "The kind of entity the entry describes". So the file states a `Type` only for a key Costroid's gateway made. The custom property `x_CredentialBasis` has one value, `stated`: the rows name the credential, and Costroid neither made it nor knows its kind. A provider's key id given with `--credential`, such as `apikey_01Example`, is such a name.

| `SkuMeter` | `TokenDirection` | `TokenCacheAction` | `x_CacheWriteLifetime` |
| ---------- | ---------------- | ------------------ | ---------------------- |
| `input_uncached` | `Input` | `Uncached` | |
| `cache_read` | `Input` | `Read` | |
| `cache_write_5m`, `cache_write_30m`, `cache_write_1h`, `cache_write_12h` | `Input` | `Write` | `5m`, `30m`, `1h`, `12h` |
| `output` | `Output` | | |

FOCUS 1.5 gives a cache write no lifetime, and states that "cache retention duration" is not a value of either property. A 5-minute and a 1-hour write are both `Write`, and the custom property `x_CacheWriteLifetime` keeps which it was.

The file leaves out the rows of the two informational classes, `reasoning_output` and `cached_input_reported`. Each counts tokens that a billed row already counts: reasoning tokens are part of the `output` row, and the cached input a provider reports is the `cache_read` row. FOCUS 1.5 states that `ConsumedQuantity` "MUST NOT include tokens counted on a different row with TokenCacheAction "Read" or "Write"" when the row carries neither value. So a sum of `ConsumedQuantity` over the file counts each token once. The command says how many rows it left out. The rows file and every other format keep them.

A file of default rows departs from FOCUS 1.5 in four places, and a file of strict rows in the last three. Each cites a page of `specification/datasets/cost_and_usage/columns` at the tag `v1.5`:

- `EffectiveCost` holds the default row's figure. FOCUS 1.5, as 1.4 did, says it "MUST be 0 for charges generated by entities that do not originate the cost and usage data" (`effectivecost.md`, line 24). [Why the default departs from FOCUS](focus-profile.md#why-the-default-departs-from-focus) says why the row keeps it. A file of strict rows meets the requirement, as [Strict rows](#strict-rows) says.
- A `SkuPriceId` names a price in Costroid's catalog, or one the file makes from it, and no price in a provider's price list. FOCUS 1.5 says a `SkuPriceId` "MUST reference a *SKU Price* in a service-provider-supplied *price list*" (`skupriceid.md`, line 30).
- Where two releases of Costroid priced rows of one `ChargePeriodStart` in one file, an id whose price moved between their catalogs holds two unit prices there: a fallback's id, or one of 13 ids whose price catalogs 0.4.3 and 0.4.4 changed in place, which no catalog since has done. FOCUS 1.5 says a `SkuPriceId` "MUST have one and only one ListUnitPrice for a given ServiceProviderName, BillingCurrency, and ChargePeriodStart" (`skupriceid.md`, line 31); each row's `x_CostroidCatalogVersion` names its catalog, and a file one release priced meets it.
- An estimate row, which `costroid ingest-run --from focus` reads from a FOCUS cost file, keeps the `SkuPriceId` the file states, or `unknown`, with the estimate's figure as its unit price, so rows of one id can carry two `SkuId`s or two figures. FOCUS 1.5 says a `SkuPriceId` "MUST have one and only one parent SkuId" and one `ListUnitPrice` at a `ChargePeriodStart` (`skupriceid.md`, lines 22 and 31).

FOCUS 1.5 states that `CredentialId` "MUST NOT contain a *credential* value that authenticates a request (e.g., an API key string, an access token, a password)". A `SubAccountId`, a `CredentialId` or a `SubAccountName` that opens with `sk-`, as provider keys do, refuses the file, and the line names the row and never the value. `--credential` refuses the same shape.

#### What FOCUS 1.5 leaves to the tags

FOCUS 1.5 has no column for the pull request, the CI run or the agent's session. The rows carry them as tags: `costroid/pr`, `costroid/workflow_run_id` and `costroid/session_id`. The Tokenomics Foundation's FOCUS working group lists what 1.5 left out, in three groups:

- Postponed: region scope on prices, and scoped detail for the requester columns.
- Filed and not taken up: reasoning tokens, the standing charge for keeping a context cache, input modality, prices that change with the context window, inference tiers such as priority and batch, provisioned throughput as a commitment, and AI subcategories such as Agentic AI.
- Set aside as observability, not billing: tool or harness identity, application session and event ids, and per-request token limits.

The last group is why the tags stay. The list calls session and event ids join signals for observability, with no home in FOCUS, and a pull request and a CI run are join keys of the same kind. Reasoning tokens show the second group in this file: they are counted in the `output` row, and the `reasoning_output` row is left out, as above.

List adapted from "What FOCUS 1.5 does for AI cost, and what it does not", Tokenomics Foundation, CC BY 4.0, https://www.tokeneconomics.com/projects/what-1-5-does-for-ai-cost-and-what-it-does-not/, updated 2026-11-13 and read 2026-12-15. Changed: shortened to the items, and the reason for the tags added. [`docs/terms.md`](terms.md) gives the Foundation's other terms Costroid uses.

#### Strict rows

`focus-1.5` takes a rows file whose rows are all in the strict profile, which `costroid run` and `costroid ingest-run` write under `--focus-profile strict`. [Write rows another FOCUS reader can merge](focus-profile.md) says what the profile is for.

```sh
costroid ingest-run --from execution-file=claude-execution-output.json --out rows.jsonl --focus-profile strict
costroid export --rows rows.jsonl --format focus-1.5 --out focus
```

It is the file the same rows make in the default profile, with two changes:

- `EffectiveCost` is 0 on every row, as the strict row states it, and `BilledCost` stays 0. So the file adds nothing to either sum when a reader merges it with the provider's own FOCUS data, and it meets the requirement on `EffectiveCost` that a file of default rows departs from.
- The custom column `x_CostroidMeasuredCost` holds the strict row's figure, byte for byte, which is the default row's `EffectiveCost`. It stands in name order among the `x_Costroid` columns, after `x_CostroidCatalogVersion`, so the file holds 45 columns. A `list_equivalent` row holds 0 there, as it holds 0 in `EffectiveCost` in the default profile.

The columns differ, so the schema differs: the schema metadata defines `x_CostroidMeasuredCost` as a `DECIMAL`, and the `SchemaId` derived from the version and the columns is `924aff14-4aab-820c-81ea-a4350a9cdd33`, where a file of default rows has `32418c14-e6c7-8b37-a46f-a0a89c7a9b70`. Both schemas belong to the one dataset instance, `Costroid rows`. A reader tells the files apart by the `SchemaId` in `data/cost-and-usage-metadata.json`.

A rows file that mixes the two profiles is refused before anything is written. In such a file some figures would stand in `EffectiveCost` and the rest beside it, and a sum of either column would be wrong. The line names the first row of each profile, by its place among the rows and its `x_CostroidRowId`, and the command exits 1. An informational row counts, though the file leaves it out. A strict row that the [row contract](https://github.com/Costroid/costroid-schemas/tree/main/focus-row/v0.6#profiles) rules out is refused at its line too: an `EffectiveCost` other than 0, a figure that is not a decimal string, or a figure other than 0 on a `list_equivalent`, `estimate` or informational row. [Troubleshooting](troubleshooting.md#writing-rows-for-another-tool) lists each line.

Every other format reads the row contract's columns, which have no `x_CostroidMeasuredCost`, and refuses a strict row at its line. A batch for Costroid Platform refuses it the same way, and nothing is sent: the platform's detectors read the figure in `EffectiveCost`.

#### A fallback row's price

A row the catalog's fallback tier priced holds in the rows file the `SkuPriceId` of the price that stood in: the fallback's, which names the provider and the token class and no model, such as `anthropic:fallback:output`, or that of an [earlier version](catalog.md#the-fallback-tier) of the model. FOCUS 1.5 says a `SkuPriceId` "MUST have one and only one parent SkuId" and "one and only one ListUnitPrice" for a provider, a currency and a `ChargePeriodStart`. So the file gives such a row a `SkuPriceId` made of what decides its price in one catalog: the catalog's id, the region or `global`, and the model, as in `anthropic:fallback:output:us:example-model-a`. A region's data-residency multiplier raises the price, and the model decides whether the multiplier applies. The model comes last, because a model's name can hold a colon. Like the catalog's own ids, the id names no catalog version, so it stays the same across releases, and the row's `x_CostroidCatalogVersion` names the catalog that priced it.

The row's `SkuPriceDetails` keep the catalog's id as `x_CatalogSkuPriceId`, which joins the row to the sheet's row that priced it. The rows file and every other format keep the catalog's id.

### Send the day's file

Two recipes send one UTC day's rows with your own token: [`recipes/github-vantage-upload.yml`](../recipes/github-vantage-upload.yml) to Vantage, and [`recipes/github-datadog-upload.yml`](../recipes/github-datadog-upload.yml) to Datadog. Copy one to `.github/workflows/` on the default branch, beside the agent's recipe. It runs at 04:41 UTC and sends the UTC day before. To send a day the schedule did not send, run it by hand with the input `day`, such as `2026-11-10`. A day that is not over in UTC is refused. No pull request starts either recipe.

Neither recipe has been run against its platform yet. Each call is written from the page quoted below, and the scripts are tested against stand-ins for the two APIs. Run it by hand for one day first, and read the file in the platform before you leave the schedule on.

The job holds `actions: read` and no other permission. It installs Costroid, gathers the day's rows, writes the platform's file with `costroid export`, and sends it with `curl`. Each secret reaches the send step alone, through its environment. The API token or keys reach `curl` on standard input, so they are never on a command line, and no step prints a secret.

#### The day's rows

A ledger you host keeps every run's rows, and has no export of one day's rows yet. So the rows come from the artifacts. Each agent recipe keeps its run's rows as the artifact `costroid-rows` for 7 days, as [The artifact](#the-artifact) says. The job lists the repository's artifacts of that name, takes each one created on the day, reads `costroid-rows.jsonl` from it, and joins the files into one rows file. Nothing in an artifact runs.

- An artifact belongs to the UTC day it was created on, so each run's rows go out with one day, even when the run crosses midnight.
- An artifact that a fork's pull request kept is left out, because the fork wrote the job that kept it.
- A run that kept no rows file adds nothing.
- An artifact lasts 7 days, so a day more than 6 days ago is refused, and an artifact of the day that has expired stops the job before anything is sent. No day goes out in part.

The agents' jobs wrote these rows, so every figure in the file is the claim [The artifact](#the-artifact) describes.

#### To Vantage

Vantage's [custom providers page](https://docs.vantage.sh/connecting_custom_providers), read 2026-11-12, states: "Use the `token` to upload a CSV file via the `/integrations/{integration_token}/costs.csv` endpoint." Its example posts the file as the form field `csv` to `https://api.vantage.sh/v2`, with the headers `accept: application/json`, `authorization: Bearer <token>` and `content-type: multipart/form-data`. The [API reference for that call](https://docs.vantage.sh/api/integrations/upload-custom-provider-costs), read 2026-11-12, describes `csv` as "CSV file containing custom costs", answers `201` for a file it took, and lists the call under the `write` scope. The recipe sends that request. Any answer but `201` fails the job, and the log prints the `errors` the answer lists.

| Secret | Value |
| ------ | ----- |
| `VANTAGE_API_TOKEN` | An API token with the Write scope. Vantage's [authentication page](https://docs.vantage.sh/api/authentication), read 2026-11-12, names a service token as best for "Shared automation, background jobs, CI pipelines, and long-lived integrations" |
| `VANTAGE_INTEGRATION_TOKEN` | The custom provider's token. The custom providers page states: "On a successful `200` response, a Custom Provider `token` is returned." It is part of the address the job calls |

The day's file is `costroid-<owner>-<repository>-<day>.csv`. Past 10,000 rows or 2,000,000 bytes the export writes more than one file, as [Vantage](#vantage) says, and the job sends each in turn. A refused file stops the job, and the files before it stay sent.

The custom providers page states: "If you upload a file with the same name as an existing import, your new file will overwrite the original file." The reference's example answer names the stored file `costs.csv20240827-15484-pfxe9o`, not the name sent, and neither page says whether an upload through the API keeps its name. So a day sent twice may count twice. Before you send a day again, delete its import. The page states: "If you delete a CSV, the corresponding data will be deleted from the provider."

With the file in hand, from any other job:

```sh
costroid export --rows rows.jsonl --format vantage --out costs.csv
printf 'authorization: Bearer %s\n' "$VANTAGE_API_TOKEN" |
  curl --fail-with-body --silent --show-error --proto '=https' --request POST \
    --header @- --header 'accept: application/json' --header 'content-type: multipart/form-data' \
    --form csv=@costs.csv "https://api.vantage.sh/v2/integrations/$VANTAGE_INTEGRATION_TOKEN/costs.csv"
```

#### To Datadog

Datadog's [Custom Costs page](https://docs.datadoghq.com/cloud_cost_management/setup/custom/), read 2026-11-12, states that you can "upload your CSV and JSON files to Cloud Cost Management on the Custom Costs Files page or programmatically by using the API", and: "To send a file programmatically, use the `PUT api/v2/cost/custom_costs` API endpoint." Its example sends the file as the form field `file` of type `text/json`, with the headers `Content-Type: multipart/form-data`, `DD-API-KEY` and `DD-APPLICATION-KEY`. The [API reference for that call](https://docs.datadoghq.com/api/latest/cloud-cost-management/upload-custom-costs-file/), read 2026-11-12, lists its address for each Datadog site, such as `https://api.datadoghq.eu/api/v2/cost/custom_costs` for `app.datadoghq.eu`, and answers `202` "Accepted". The recipe sends the page's request, with the CSV file under the type the example names. Any answer but `202` fails the job, and the log prints the `errors` the answer lists. The page's examples follow a redirect with `-L`, and the recipe does not, so the keys reach the site's API host alone.

| Kind | Name | Value |
| ---- | ---- | ----- |
| Variable | `DD_SITE` | Your site as the reference writes it, such as `datadoghq.com` or `datadoghq.eu`. The job runs only when it is set, and refuses a site the reference does not list |
| Secret | `DD_API_KEY` | An API key |
| Secret | `DD_APP_KEY` | An application key. The reference states: "This endpoint requires the `cloud_cost_management_write` permission." |

Datadog takes USD alone, so a day with a row in another currency stops the job at `costroid export`, which names the row, and nothing is sent. The page states: "Cost data appears in Datadog after 24 hours." The reference also takes the query string `ai_provider`, "Whether the uploaded file contains the costs of an AI provider", and does not say what it changes, so the recipe leaves it at its default, `false`.

The page states: "Ensure that you don't upload the same file twice, since the cost will appear as doubled in the product." So every figure of a day counts twice when the day is sent twice: by a re-run of the job, by a manual run for a day the schedule sent, or by a second copy of the recipe. When the send step fails after Datadog may have taken the file, as on a timeout, find the day's file on the Custom Costs Files page before you send the day again, and delete it there or with the reference's [Delete Custom Costs file](https://docs.datadoghq.com/api/latest/cloud-cost-management/delete-custom-costs-file/) call.

With the file in hand, from any other job, once:

```sh
costroid export --rows rows.jsonl --format datadog --out costs.csv
printf 'DD-API-KEY: %s\nDD-APPLICATION-KEY: %s\n' "$DD_API_KEY" "$DD_APP_KEY" |
  curl --fail-with-body --silent --show-error --proto '=https' --request PUT \
    --header @- --header 'Content-Type: multipart/form-data' \
    --form 'file=@costs.csv;type=text/json' https://api.datadoghq.com/api/v2/cost/custom_costs
```

#### To Ternary

Ternary's [Bring Your Own Data page](https://docs.ternary.app/docs/focus), which now answers at `https://docs.ternary.app/docs/bring-your-own-data-byod`, read 2026-11-12, documents an import from a bucket or a BigQuery table that you own, and no call that takes a file: "Ternary checks for updates every four hours and ingests changes automatically." It also states: "Full table rebuild occurs every ingestion cycle. There is no incremental ingestion mode." Its recommended limits name 100 files per integration, which one file per UTC day passes after 100 days.

A write to your bucket goes through your cloud's own credentials, which that page does not cover. LiteLLM's page does not name the fields of the upload URL's answer, as [Ternary](#ternary) says. So no recipe sends a Ternary file.

## What does not exist yet

Costroid has no writer for an S3 or GCS bucket, no Snowflake or BigQuery share, no Parquet, and sends to no FinOps platform besides Costroid Platform. For Vantage, Datadog, Harness, Cloudability and Ternary it writes the file their import takes, as [Files for another tool](#files-for-another-tool) shows, and you upload it. To reach any other tool today, load the rows file or a `focus-csv` file with that tool's own import.
