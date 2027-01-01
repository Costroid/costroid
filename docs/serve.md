# The ingest service

`costroid serve` receives a run's token counts, prices them against the pinned catalog and keeps the rows in Postgres. It is the same binary as the CLI.

## Run it

The service needs Postgres 15 or later, where the `public` schema grants no `CREATE` by default, built with lz4, as the `postgres:17-alpine` image is. Create two roles first. The owner role runs migrations and owns every table. The application role owns nothing and has `NOBYPASSRLS`. The service refuses to start on a superuser, a `BYPASSRLS` role or a role that owns a relation.

```sql
CREATE ROLE costroid_owner LOGIN PASSWORD '...' NOSUPERUSER NOBYPASSRLS;
CREATE ROLE costroid_app   LOGIN PASSWORD '...' NOSUPERUSER NOBYPASSRLS;
CREATE DATABASE costroid OWNER costroid_owner;
```

```sh
export COSTROID_DATABASE_URL='postgres://costroid_app:...@db/costroid'
export COSTROID_MIGRATION_DATABASE_URL='postgres://costroid_owner:...@db/costroid'
export COSTROID_OIDC_AUDIENCE='https://costroid.example'
export COSTROID_PSEUDONYM_KEY="$(openssl rand -base64 32)"
costroid serve --addr :8080 --bind github-owner:7204411
```

`COSTROID_OIDC_AUDIENCE` names this service. The service refuses to start on GitHub's default audience, any URL on `github.com` such as `https://github.com/example`. A workflow that requests a token without naming an audience gets that one, so a token meant for any other service would pass here too. GitHub's [OIDC reference](https://docs.github.com/en/actions/reference/security/oidc) gives the repository owner's URL as the default.

`--bind` gives an SCM owner to this instance's tenant, by its id, as [Bind an owner by its id](#bind-an-owner-by-its-id) says. `--github-host` trusts [a GitHub Enterprise Server](#a-github-enterprise-server), and `--gitlab-host` one more GitLab instance. GitHub Actions on github.com and gitlab.com are trusted by default, and their keys still need their hosts on the egress allowlist. [`docs/ledger.md`](ledger.md#egress) has the list and its report.

Migrations run forward only. The service refuses a migration edited after it was applied, and a database ahead of the binary.

At start the service waits for Postgres while it does not answer yet: its name does not resolve, it refuses the connection, or it says it is starting. It tries every 2 seconds for up to 110 seconds, and logs each try as `the database does not answer yet`, with the role, host and database it tried and what answered, never the password. Any other error, such as a password or a role Postgres refuses, or a migration that fails, stops it at once. At 110 seconds it stops on the last try's error. The chart's startup probe allows 120 seconds.

### Upgrade

Upgrade the service before the CLI or the Action that send it rows. A service refuses a `costroid/` tag or a column that is newer than it is, and a later release may write one, as `costroid/uncached_unit_price` arrived with the prompt-cache figures. Such a row rejects the whole request with `422` `ROW_INVALID` and `a costroid/ tag this version does not define`, or `<column> is not a column of the row contract`, and nothing in it is stored. The `ingest` stage does not send refused rows again, so a run sent to an older service stays out of the ledger. Its rows are still in the run's `costroid-rows` artifact for the artifact's retention.

## Bind an owner by its id

`--bind` names an SCM owner by the number its CI tokens state. A login can be given up, by a rename or a deleted account, and registered by someone else. The number stays with the account, so a binding by it follows the owner through a rename and never reaches whoever takes the login.

| Owner | `--bind` | The token's claim |
| --- | --- | --- |
| A GitHub account or organization | `github-owner:<id>` | `repository_owner_id` |
| An account or organization on a `--github-host` | `github-owner:<id>@<host>` | `repository_owner_id` |
| A namespace on gitlab.com | `gitlab-namespace:<id>` | `namespace_id` |
| A namespace on a `--gitlab-host` | `gitlab-namespace:<id>@<host>` | `namespace_id` |

A GitLab binding holds one namespace: the project's own, which is a subgroup where the project is in one. A group whose subgroups run jobs takes one binding for each of them.

Read the id from a run of your own repository, never from the login alone, because a lookup by login answers whoever holds the login now. On GitHub a step can print `${{ github.repository_owner_id }}`, and every job has it in `GITHUB_REPOSITORY_OWNER_ID`. On GitLab a job has the namespace's id in `CI_PROJECT_NAMESPACE_ID`. While the login is surely yours, `gh api users/<login> --jq .id` answers the GitHub id too. The service makes no such lookup itself.

The service logs the id and the login of each token it refuses for its owner, so an id written wrong shows at the first job: [What the log says](#what-the-log-says). The line asks you to bind the id only if the owner is yours, and states no `--bind` to paste, since the token may be anyone's.

Each binding joins this instance's one tenant: the tenant a binding stated beside it is in, or the ledger's only tenant, or a new tenant in an empty ledger. A ledger that holds two tenants, started with a new id and no binding of either, stops at start with exit code 125.

No command ends a binding. A binding by id dropped from the command line stays in the ledger, and its owner's tokens are still taken. A binding by login dropped from the command line is no longer carried over: its login's tokens are refused, and the ids it carried over stay bound.

### A GitHub Enterprise Server

Nobody has run this against a real server yet. It ran against a stand-in with a certificate of its own.

```sh
costroid serve --github-host github.example.com \
  --bind github-owner:42@github.example.com \
  --egress-allow github.example.com
```

`--github-host` takes the name in the server's address, with no port and no path. The service then trusts the tokens that server's Actions sign, and rows name their repository as `github.example.com/acme/widgets`. The [workflow for a server](github-enterprise-server.md#send-the-rows-to-a-ledger) sends the rows.

- **The owner.** Each server counts its owners from one, so the binding names the host after the id. `github-owner:42` with no host is an owner on github.com alone.
- **The two never mix.** A token of github.com opens nothing of a server's owner, and the other way round, whatever name, number or repository it states. The host comes from the issuer that signed it. Whoever administers a server can sign tokens for every repository on it, and for none elsewhere.
- **The keys.** GitHub documents a server's issuer, `https://<host>/_services/token`, and its discovery document [10]. No page names the path of the keys, so the service reads the document and takes the address it holds. That address must be on `https`, on the issuer's own port, or on another host that the egress allowlist holds.
- **Another issuer.** Where the tokens state another one, put it after the host as the tokens write it, as in `--github-host acme.ghe.com=https://token.actions.acme.ghe.com` for GitHub Enterprise Cloud with data residency. It must be `https`.
- **The audience.** A token that names none carries `https://<host>/<owner>`. The service does not start with an audience on a host it trusts this way, as it does not with `https://github.com/<owner>`.
- **No `exact` rows are promised.** They need [the claim `ref_protected`](#which-credential-earns-exact), which GitHub's page for servers does not name. Without it, rows read `windowed`.

### An enterprise on github.com with an issuer of its own

An enterprise can have GitHub put its name behind the issuer of its tokens [9]. The service refuses such a token until you state the issuer, because by default it trusts the common one alone:

```sh
costroid serve --github-host github.com=https://token.actions.githubusercontent.com/octo \
  --bind github-owner:7204411 \
  --egress-allow token.actions.githubusercontent.com
```

The host stays github.com, so bindings, rows and totals stay the ones you have.

**After the switch, only the issuer you state is trusted.** Tokens of the common issuer answer `401`, those of your own repositories too. While some jobs still hold them, state both, the second as `--github-host github.com=https://token.actions.githubusercontent.com`, and drop that one once each workflow has run again.

Nobody has run this against a real enterprise's tokens yet.

### A certificate of your own

Your company's own authority may have signed the certificate of your GitHub or GitLab. The service trusts the public authorities that its image holds. Until it trusts yours too, it reads no keys: a token answers `503` `ISSUER_KEYS_UNAVAILABLE`, nothing is stored, and the log says `issuer's key set cannot be read` with the cure beside it.

Put the certificate of the authority in PEM into a directory, and name the directory in `SSL_CERT_DIR`. It adds to the public ones. `SSL_CERT_FILE` replaces them. No setting turns the check off.

With the chart, make a ConfigMap of the file and name it:

```sh
kubectl create configmap company-ca --from-file=company.crt
helm upgrade costroid deploy/helm/costroid --reuse-values --set certificates=company-ca
```

With Compose, write a second file beside a directory `certificates` that holds the certificate, and pass both files with `-f`. The command in it replaces the one in `deploy/compose.yaml`:

```yaml
services:
  costroid:
    command: ["serve", "--addr", ":8080", "--github-host", "github.example.com", "--bind", "github-owner:42@github.example.com"]
    environment:
      SSL_CERT_DIR: /certificates
    volumes:
      - ./certificates:/certificates:ro
```

### A GitLab on another port, path or issuer

`--gitlab-host` takes the host's name, as `CI_SERVER_HOST` holds it in that instance's jobs: no port and no path. The service then trusts tokens whose issuer is `https://` and that name. Some instances state another issuer:

| The GitLab | The issuer its tokens state |
| --- | --- |
| On another port, under a path or on `http` | Its own address, which `CI_SERVER_URL` holds |
| With `ci_id_tokens_issuer_url` set in `gitlab.rb` | That address |

The service refuses such a token with `401` `AUTH_TOKEN_INVALID`, and its log says `oidc: unknown issuer`. State the issuer after the host, exactly as the tokens write it:

```sh
costroid serve --gitlab-host gitlab.example.com=https://gitlab.example.com:8443 \
  --bind gitlab-namespace:4410287@gitlab.example.com \
  --egress-allow gitlab.example.com
```

- The binding names the host, never the issuer. Rows keep the host's name too, as in `gitlab.example.com/tools/widgets`.
- The service reads the signing keys at the issuer's `/oauth/discovery/keys`, so the issuer's host is the one the egress allowlist needs. An instance that is not public can publish its keys at that address of another host, as GitLab [describes](https://docs.gitlab.com/ci/cloud_services/aws/#configure-a-non-public-gitlab-instance) (read 2026-12-23).
- With an `http://` issuer the keys cross the network unprotected. Whoever can change that traffic can put a key of their own in, and then sign tokens for any project on that GitLab. Use `https` where you can.
- One issuer answers for one host. To move an instance to a new issuer, state the host twice, once with each, until no job holds an old token.

### A rename

A repository keeps its id when it or its owner is renamed, and every CI token states that id: `repository_id` on GitHub, `project_id` on GitLab. The service keeps the id beside the repository's name on each row, attestation, spend, failing verdict, demotion and request write id a CI token sends, and notes each name a token of a bound owner presents for it. A token then reads every name its repository's id has carried in the tenant, and leaves out what another repository's id stated under any of them. So a pull request open across a rename reads its rows from both sides of it, in the view, the verdict and the gateway's count. A spend stated after the rename is kept for a key attested before it, and each rule's override record and demotion carry on.

What does not follow a rename:

- A statement kept before the release that keeps repository ids holds no id. It is read under its name by a token of each repository that has presented that name since the upgrade. A repository renamed before its first job on the upgraded service has presented only its new name, so it reads nothing kept under the old one.
- A name two repositories have held, as when one is renamed or deleted and another is created under its name. Neither reads what the other's id stated. What either kept under that name before the upgrade holds no id, and both read it.
- An approval holds no id, because the service reads none from the App's delivery. It counts only beside a failing verdict of the same pull request and head commit in the repository's own record.
- A run re-run after a rename sends its rows again under the new name. The view reads both statements of each row, counts both, and reports them in `contested_rows`.
- An ingest key names a repository by its name alone, and reads every row under that name, whichever repository sent it.

### A ledger bound by login

Before owner ids, the service bound an owner by its login, `--bind github.com:<login>`. A binding by login that the ledger holds is carried over while the command line states it: the next verified token of that login pins its owner's id, and from then on only that id matches. A binding by login the ledger holds and the command line does not state pins nothing, so an account that registers a login an owner gave up cannot pin it. No job of a login the command line states is refused on the day of the upgrade. On GitLab, the login's namespace and each namespace under it pin their own ids at their first tokens. A `--bind` by a login the ledger does not hold stops the start with exit code 2, because pinning it would trust whoever sends first. The first release on or after 2027-01-15 ends each binding by login that no token carried over.

On upgrading a ledger bound by login:

1. Upgrade, and keep `--bind github.com:<login>` as it is. At start the log says `binding by login, not yet carried` for it.
2. After the next job, find `binding by login, carried by its owner id` in the log. Check its `owner_id` against a run of your own repository, as above. If they differ, the login changed hands before the upgrade: stop the service and do not bind the logged id.
3. Replace `--bind github.com:<login>` with the value of the line's `replace_with`, in the chart's `bindings` or in `COSTROID_BIND`, and restart. On GitLab, add one `--bind gitlab-namespace:<id>` for each namespace the log carried over. Replacing the flag ends the carrying: the ids the login pinned stay bound, and the login pins nothing more. On GitLab, a namespace under the login that has not sent a job by then is refused until it is bound by its id.
4. Bind each new owner by its id.

A login that sends no job before the first release on or after 2027-01-15 is not carried over, and that release ends it. Bind its owner by its id before then.

A pin trusts that the account holding the login at its first token after the upgrade is the owner you meant. A binding by login trusted that on every request. The pin trusts it once, then matches the id alone. If the login changed hands before the upgrade, the pin names the other account, and step 2 shows it.

### What the log says

Each line is a JSON object on standard error, like every line of the service. A login and an id in a line come from a token GitHub or GitLab signed, never from a request's body, and no line holds a token. The answer to a token whose owner no binding holds is one: `403` `TENANT_NOT_BOUND`, "No tenant holds this repository's owner.", whether or not a binding holds its login for another id, so a sender who took a login learns nothing of the ledger.

| `msg` | Level | When | Attributes |
| --- | --- | --- | --- |
| `binding by owner id` | Info | At start, for each id the command line states | `binding`, `first_token` |
| `binding by login, not yet carried` | Warn | At start, for each binding by login the command line states and no token has pinned | `binding`, `ends`, `next` |
| `binding by login, not stated` | Warn | At start, for each binding by login of the tenant that the command line does not state | `binding`, `note` |
| `binding by login, carried by its owner id` | Warn | At start, for each name a binding by login carried over, and once when a token pins it | `binding`, `name`, `owner_id`, `replace_with`; `pinned_at` at start, `repository` at the pin |
| `binding's first token since start` | Info | The first token each id binding admits after a start | `binding`, `login` |
| `token of an unbound owner` | Warn | A token whose owner's id no binding holds, once an hour for each id | `host`, `owner_id`, `owner`, `note` |
| `token of a bound login with another owner id` | Error | A token of a login a binding carried over to another id, once an hour for each login and id | `host`, `login`, `owner_id`, `bound_owner_id`, `note` |
| `token of a login the command line does not state` | Warn | A token whose id no binding holds, under a login the ledger holds a binding of and the command line does not state, once an hour for each login and id | `host`, `login`, `owner_id`, `binding`, `note` |

The lines a refused token writes are kept for at most 1,024 owners an hour, so a flood of tokens cannot fill the log.

## Paths

| Path                     | Answers                                                               |
| ------------------------ | --------------------------------------------------------------------- |
| `POST /v1/rows`          | The JSON lines `costroid run --out` writes                            |
| `POST /v1/credentials`   | A minting job's attestation of a gateway key                          |
| `POST /v1/credentials/{key}/spend` | A closing job's attestation of what the gateway counted on the key |
| `POST /otlp/v1/logs`     | OTLP/HTTP logs, protobuf or JSON                                      |
| `POST /otlp/v1/traces`   | OTLP/HTTP traces, protobuf or JSON                                    |
| `POST /otlp/v1/metrics`  | Accepted and not read, so an exporter of all three signals sees no error |
| `GET /v1/pulls/{pr}`     | One pull request's lines and budget spend, with `?repo=host/owner/name` |
| `POST /v1/pulls/{pr}/verdict` | The policy's verdict on that pull request's rows, with `?repo=host/owner/name` |
| `GET /healthz`           | 204                                                                   |
| `POST /webhooks/github`  | The GitHub App's deliveries, when `COSTROID_GITHUB_WEBHOOK_SECRET` is set. [The GitHub App's webhook](#the-github-apps-webhook) |

Set `OTEL_EXPORTER_OTLP_ENDPOINT` to `https://<host>/otlp`.

Every path but `/healthz` and `/webhooks/github` takes a bearer: a CI OIDC ID token, or a tenant ingest key that starts `costroid_ik_`. An absent or invalid bearer answers one `AUTH_TOKEN_INVALID`, and the answer does not say which. A token whose issuer's host is off the egress allowlist cannot be checked, so it answers `503` with `EGRESS_REFUSED`.

A token whose issuer's key set cannot be read answers `503` with `ISSUER_KEYS_UNAVAILABLE` and `Retry-After: 60`: the issuer gave no answer within 10 seconds, answered a status other than `200`, or answered what is not a key set. The answer says nothing about the token: the same request can be sent again after 60 seconds, inside the token's window. The ingest job and `costroid gateway mint` and `close` send it again under the same token after the `Retry-After`, while the next send would start within 150 seconds of the first, so three times in all; then the ingest job warns and goes on, mint fails the step, and close keeps the run's key, blocked, for the close job run again, as [Troubleshoot a run](troubleshooting.md#other-commands) says. `costroid emit-otlp` waits at most 30 seconds between tries, so it stops at the first answer. A key the service read before still verifies while its issuer is down, for 24 hours from the read that gave it, and then answers `503` `ISSUER_KEYS_UNAVAILABLE` until the set is read again. A key id that a key set read whole does not hold answers `401` `AUTH_TOKEN_INVALID`, as any token no key proves.

The service reads one issuer's key set at most once a minute, whatever the read gave, and uses a key it read for an hour. A token of a key id that the last set read does not hold, such as a key rotated in since, waits for the next read. So a stream of tokens, forged or not, reads the set at most once a minute, and a token answers `503` only when the last read failed. A read the service started goes on when the sender that started it hangs up. A token whose key the last read gave, within the hour, is verified while a read is in flight and does not wait for it.

A tenant's ledger keeps a row id once per owner. A row a CI token verified is owned by the token's repository and run, and every row sent with an ingest key has one owner, shared. Within one owner the first statement stands whole. A row sent again under the same `x_CostroidRowId`, whatever else it changes (its tags, its accounts, its stated grade, its token count, its pull request, the order or the request it arrives in, or the run attempt), is counted in `duplicates` and moves no figure.

A row the ledger verified outranks one it did not. A row sent with an ingest key is a duplicate once a run has stated its id, and when a run states the id later, every figure reads the run's row. Another run never displaces a run's row: when two runs state one id, each row stands and counts on its own pull request. The view `ledger_rows` holds the rows that stand, and every figure the service answers reads it.

Four counts say where statements met. `contested` in the answer to `POST /v1/rows` counts the request's rows, accepted or duplicates, whose id another run's verified row also holds. `contested_rows` in `GET /v1/pulls/{pr}` counts the pull request's rows whose id another run's verified row also holds, each counting on both pull requests. `outranked` in the answer counts the request's rows whose charge a row of the other rank also holds, by its id or by another of its request's cache writes: a row sent with an ingest key that a run's row outranks, or a run's row that outranks one. `outranked_rows` counts the pull request's rows that outrank a row sent with an ingest key, which then counts nowhere. A team that sends telemetry with an ingest key and rows with the job's token reads each of the run's rows that telemetry also stated as accepted and outranked, none as contested, and its pull request counts each charge once.

A provider request's cache writes take one split by lifetime, the first its owner stored, so a later write of that request in the same run is left out too, at another lifetime or under another row id, whether telemetry or `POST /v1/rows` sent each. Telemetry names the request by the provider's id, or, where a record states none, by a stand-in made of its span id or of its time, session, model, input count and output count. A row of version 0.11 names it by its `x_CostroidRequestKey`, as [The FOCUS 1.5 columns and the request key](export.md#the-focus-15-columns-and-the-request-key) says. A write sent with an ingest key never keeps a run's write out, and gives way to it at any lifetime when either names its request. Any other row under another id is another charge, and counts.

A row an earlier release wrote names no request. Two such rows that state one request's cache writes at different lifetimes still count twice, because nothing in them says that they are one request's.

## Ingest keys

An ingest key authenticates a sender with no CI token. Its rows stay unverified and unattributed, and never reach a budget.

```sh
export COSTROID_MIGRATION_DATABASE_URL='postgres://costroid_owner:...@db/costroid'
costroid keys create --owner github-owner:7204411 > key
costroid keys revoke 3f1c...
```

`create` gives the key to the tenant holding that SCM owner, named by its id as `--bind` names it, or by a login the ledger holds. It prints the key on stdout, once, and its id on stderr. The ledger keeps the key's SHA-256, which is the id, so a lost key cannot be read back. `revoke` takes the id and stops the key at the next request. Both run under the owner role, because the service's own role can only read the table.

## What the token decides

Repository, run, attempt, actor and event come from the CI token, never from the payload. A stated repository, run or pull request that disagrees rejects the whole request with `JOIN_KEY_MISMATCH`, and nothing is stored.

A row whose `Tags` names one `costroid/` key twice rejects the whole request with `ROW_INVALID`, under any bearer. JSON reads such an object as the last of the two values, and neither statement says it is the true one.

The pull request comes from the token's ref, `refs/pull/<n>/merge`, on GitHub. A token that names none, such as one from a `push` run, cannot prove a stated pull request, so the statement is discarded. No GitLab token names a merge request: `ref_path` is the source branch there. A GitLab row therefore has no pull request and stays out of the per-PR view. A row on no pull request is unlinked, in the VEST Schema's word ([`docs/terms.md`](terms.md#unlinked)).

`costroid/commit_sha` means the head commit, the value of `vcs.ref.head.revision`. A token proves it only on a `push`, where the token's `sha` is the tip of the ref. On every other event the token's `sha` may be another commit, so the two are kept apart:

| Column             | Holds                                                                  |
| ------------------ | ---------------------------------------------------------------------- |
| `token_commit_sha` | The token's `sha`, the verified value. Empty under an ingest key       |
| `commit_sha`       | The head: the token's `sha` on a `push`, otherwise the sender's statement |
| `head_basis`       | `token` or `stated`, and empty when the row names no head              |

A stated head that differs from the token's `sha` on a `pull_request` run is expected, and the row keeps it as a claim. On a `push`, a stated head that differs rejects the request. A stated head that is not a commit rejects it on every event. Nothing writes a token's merge commit into `commit_sha`.

`head_basis = 'stated'` is the seam for an SCM check. No token names a pull request's head, so the join cannot disprove a stated one. A later check reads those rows and reports a head the pull request never had as its own issue. An `exact` row's head is more than the sender's word: it is the head the attesting run read from GitHub's event, as [the next section](#which-credential-earns-exact) says. A row with `head_basis = 'stated'` and `commit_sha` equal to `token_commit_sha` on a `pull_request` run names the merge commit, which is a wrapper stating `GITHUB_SHA`. A wrapper states `github.event.pull_request.head.sha`.

| Credential                                                                                                 | `run_identity`   | `attribution_grade` | Counts toward a budget |
| ---------------------------------------------------------------------------------------------------------- | ---------------- | ------------------- | ---------------------- |
| CI token that names a pull request, on a row whose `SubAccountId` a protected run attested for the token's run and whose head is the head that attestation names | `token_verified` | `exact`             | Yes                    |
| CI token, otherwise                                                                                                                                              | `token_verified` | `windowed`          | Yes                    |
| Ingest key                                                                                                                                                       | `unverified`     | `unattributed`      | Never                  |

A sender may lower an `exact` row to `windowed`. It cannot raise a row. Postgres holds the last line as well: a `CHECK` refuses an unverified row with any other grade, and `budget_eligible` is a generated column.

A budget rule reads `budget` in the per-PR answer. `budget.spend` adds up the eligible rows' list cost per currency. `budget.basis` says what stands behind that spend, and `budget.evidence` is true only for the last two:

| `budget.basis`     | When                                                                                                   |
| ------------------ | ------------------------------------------------------------------------------------------------------ |
| `none`             | No eligible row exists. `budget.spend` is empty                                                        |
| `agent_counts`     | The rows are token-verified, and their token counts are the agent's job's own                          |
| `gateway_measured` | The gateway's attested count covers every eligible row, each in USD. `budget.gateway_usd` holds it     |
| `reconciled`       | A provider's report wrote every eligible row                                                           |

`budget.gateway_usd` holds the gateway's count: always on `gateway_measured`, and on any other basis when the counts that stand add up to more than nothing, because `pr_budget` is held to them either way.

A CI token proves which run sent a row. It does not prove the row's token counts, which the agent's job wrote. So a token-verified row is a budget's evidence only when the gateway's own count, or a provider's report, stands behind its spend. No path stores a provider's report in this release.

`totals` in the same answer adds up every row of the pull request, one figure per currency and cost basis. It is a reading, so an unverified row counts, and a budget rule never reads it.

`SubAccountId` is kept as the sender stated it, so a stored row can reconcile per credential. It is a claim, like every other column a sender states. `exact` means a provider's report can be filtered by the row's credential, and a key every run shares can be filtered by too, so a stated credential is not enough. `exact` needs a credential attested as minted for the token's run, as the next section says. A shared key, a provider's key id, or any credential the service cannot prove reads `windowed`. A session id joins a row and never earns `exact`, so a `SubAccountId` that repeats the session id reads `windowed`. A row from OTLP states no credential, so it stops at `windowed` too.

`BillingAccountId` is kept the same way, up to 512 characters, and `unknown` when a row states none. It is a stated claim that nothing verifies, and it never replaces the tenant. The per-PR view returns it as `billing_account_id` on each line, and a line never adds across two accounts.

## Which credential earns `exact`

A ledger grades a row `exact` only when a run of a protected default branch attested its key: a run that `workflow_run` started, whose ID token states `ref_protected` as `"true"`. On a private repository on GitHub Free no branch can be protected, so the token states `"false"`, and no row reads `exact` there; the rows read `windowed`. That is the true reading: anyone who can push to such a default branch can change the workflow that attests. A private repository on GitHub Pro or Team, where a branch can be protected, earns the grade.

`costroid gateway mint` registers one key per run on a LiteLLM gateway, and the rows name the key's id in `SubAccountId`. The pull request's own run draws the key and seals it. A run of the gateway recipe, which `workflow_run` starts from the default branch's workflow file, mints the key and attests it: it posts to `POST /v1/credentials` under its own OIDC token. [`docs/gateway.md`](gateway.md) describes the two workflows.

```json
{"key_id": "<64 hexadecimal characters>", "repository": "github.com/acme/widgets", "run_id": "16873409921", "run_attempt": "1", "head_sha": "<the run's head commit>", "pull_requests": ["1423"]}
```

`run_id` and `run_attempt` name the run the key was minted for, the pull request's own, and `head_sha` is that run's head commit as GitHub's `workflow_run` event names it. `pull_requests` holds the numbers of the pull requests that event lists for the run, as strings, and is left out or empty when it lists none. The service stores an attestation only when all of these hold:

- the bearer is a CI token, not an ingest key;
- the token's `event_name` is `workflow_run`, its `ref` names a branch, `refs/heads/...`, its `ref_protected` claim is the JSON string `"true"`, compared as the claim's text, so a boolean, another case or any other value is not it, and it names a run attempt;
- the token's `environment` claim equals `COSTROID_GATEWAY_ENVIRONMENT`, `costroid-gateway` by default. This check is the service's own, beside the rule a second ledger applies: the gateway recipe's jobs reach that environment anyway, because it holds the admin key and the sealing key;
- the body is an attestation with a 64-character key id, a run, an attempt and a head commit, and each pull request it names is a number;
- the token's repository is the attestation's, and the token's run is another than the one the attestation names.

A refusal answers `403` with `ATTESTATION_FORBIDDEN` when there is no CI token or the job ran outside the environment, `403` with `CREDENTIAL_RUN_UNPROTECTED` for the second, `400` with `BODY_MALFORMED` for the fourth, and `403` with `JOIN_KEY_MISMATCH` for the fifth. A job of the pull request's own run is refused whatever environment it reached, because that run executes the pull request's own workflow file.

One attesting run attests one key, and a key is attested once. An attesting run is its repository and run id, in any attempt, because GitHub runs a job again as a later attempt of its run. The same attestation again, every field the same, from any attempt of the attesting run that sent it, answers `204` and changes nothing, so a retry and a mint job run again are safe. Any other from the same attesting run, in any attempt, answers `409` with `CREDENTIAL_ATTESTING_RUN_USED`. Any other for a key already attested answers `409` with `CREDENTIAL_ATTESTED_ELSEWHERE`, and the first attestation stands. Where both apply, the attesting run's refusal comes first. A unique index holds the key's rule, and a lock on the attesting run for the transaction holds the attesting run's, so two attestations that race end the same way. No index can hold the attesting run's rule: earlier releases took one attestation from each attempt, so a ledger they wrote can hold two keys that two attempts of one attesting run attested. Each of the two, sent again from any attempt, answers `204`, and any third statement from that run answers `409` with `CREDENTIAL_ATTESTING_RUN_USED`. The pull requests are a set: the same numbers in another order, or with one named twice, are the same attestation, and any other set is another attestation, refused as another head is. `credential_pulls` keeps them, written with the attestation and never after it. Once a run has attested, its token, which lives 300 seconds (recorded GitHub Actions run 45109004242), can only repeat that attestation.

A row reads `exact` only when its `SubAccountId` is an attested key, the row's own CI token names a pull request and the attestation's repository, run and attempt, and the head the row states is the head the attestation names. A key attested for another run, another attempt or another repository reads `windowed`, and so does a key never attested. A row that states another head, or none, reads `windowed` on the attested key.

The token's `ref_protected` claim is a JSON string. Recorded GitHub Actions runs 45109326900, started by hand, and 45109345722, which `workflow_run` started after it, both on a default branch that a ruleset protects, state `ref` `refs/heads/main` and `ref_protected` `"true"` of JSON type string. GitHub's [OIDC reference](https://docs.github.com/en/actions/reference/security/oidc) lists the `environment` claim. No real token from a job that names an environment has been read, so the claim's presence on that job is unverified.

An attestation kept before this rule, which a job in the gateway's environment sent, reads nowhere: the service's role holds no grant on the table that kept it. `credential_basis` records the outcome on each row: `minted` for an attested key, `stated` otherwise, and empty when the row names no credential. Postgres refuses an `exact` row whose basis is not `minted`. A ledger does not rewrite its records, so a row stored `exact` before this rule keeps that grade: it was graded under the environment's rules alone. Nothing rests on it. No count kept before this rule reaches a verdict, and such a row, holding no count a protected run attested, keeps a budget rule on its pull request from passing.

## The gateway's count

The gateway recipe's close job runs once the pull request's run has completed, in a run that `workflow_run` started from the default branch. When `COSTROID_INGEST_URL` names this service, `costroid gateway close --for-triggering-run` blocks the run's key, reads what the gateway counted on it, attests the figure under its own OIDC token, for `COSTROID_INGEST_AUDIENCE`, and then deletes the key:

```json
{"repository": "github.com/acme/widgets", "run_id": "16873409921", "run_attempt": "1", "currency": "USD", "spend": "0.412"}
```

It posts the body to `POST /v1/credentials/{key}/spend`, where `{key}` is the key's 64-character id. The service stores the figure only when all of these hold:

- the token is one an attestation is taken under, as the previous section lists;
- the token's repository is the body's, and the token's run is another than the one the body names;
- the key is attested as minted for that repository, run and attempt;
- the token's run is not the run that attested the key, in any attempt;
- `currency` is `USD`, the only currency the service takes for the count, and `spend` is a decimal of zero or more with at most 26 digits before the point and 12 after.

A refusal answers as an attestation's does for the first two, `409` with `CREDENTIAL_NOT_ATTESTED` for the third, `403` with `CREDENTIAL_SPEND_FROM_ATTESTING_RUN` for the fourth, and `400` with `BODY_MALFORMED` for the fifth.

The closing run is a run of its own. The gateway recipe mints a key in the run that `workflow_run` starts when the key's run is requested, and closes it in the run that `workflow_run` starts when that run has completed. So the attesting run's token, leaked inside its 300 seconds, cannot write the key's figure, which the closing run's own figure would then meet as `CREDENTIAL_SPEND_HELD`.

A key holds one figure, held by a unique index. The same string again for the key, from any closing run and attempt, answers `204` and changes nothing, so a closing job whose answer was lost can send its figure again. Another string answers `409` with `CREDENTIAL_SPEND_HELD` and "The key holds a spend already." The same number written otherwise, `0.50` for `0.5`, is another string. A closing run and attempt writes one figure, held by a second unique index: its figure for another key that holds none answers `409` with `CREDENTIAL_SPEND_HELD` and "Run <run>, attempt <attempt>, has written a spend already." The service is narrower there than the integration contract, which names no such bound: one closing run closes one key, and the bound limits what one run's token can write. A figure is never added to and never replaced, so the larger of two is never kept, and close therefore sends a figure only once it has settled.

`credential_spend` keeps the figures, and Postgres refuses a figure for a key that `credential_attestations` does not hold. The service keeps it only after the checks above, so the figure's key was minted for the run the body names, and a run of a protected branch sent it.

LiteLLM writes spend in binary floating point, so its figure can carry more than 12 fractional digits: `0.018000000000000002` for three requests of `0.006`. Close rounds such a figure up to 12 digits, `0.018000000001`, so the figure the service keeps is never below the gateway's. Close waits up to 60 seconds for the figure to stop moving before it reads it, because LiteLLM writes spend to its store in batches. A figure still moving when the wait ends is not sent.

A pull request's figure adds up the attested spend of two kinds of key, each key once. The first is a key that a budget-eligible row of the pull request names, with `credential_basis` `minted`, attested for the row's own repository, run and attempt. The second is a key attested for a run of the pull request's repository whose attestation names the pull request, whether a row of it arrived or not. So a run whose rows never reached the pull request still counts on it: the pull request's own workflow left them out, an ingest job failed, or the ledger was down. The run that names the pull request is the attesting run, which the pull request cannot edit. A key attested for two pull requests, as when two share a head, counts on each.

The budget reads `gateway_measured` when the figure stands behind every eligible row: each is in USD and on a key of the first kind that holds a count, and every key of the second kind holds a count. A key attested for the pull request that holds no count yet, because its run has not completed or its close failed, keeps the budget at `agent_counts`. `pr_budget` then never passes: within the limit it reads `unproven` with reason `unmeasured_spend`, as beside a row the gateway did not count. A missing count can only add, so over is over: when the counts that stand, or the rows' own list cost, are over the limit, `pr_budget` fails with `over_limit` at the larger, whatever is still uncounted, and the failure is recorded once, as any other. Once close attests the count, the budget reads it.

With no eligible row, the count still holds `pr_budget`. When the keys attested for the pull request hold a count over the limit, `pr_budget` fails with `over_limit` at that count, though every row was left out, and the failure is recorded in the override record as any other. Within the limit it stays `unproven`, with reason `no_rows`, or `unverified_rows` beside rows the ledger did not verify, because a pass needs rows the ledger verified. `budget.basis` is then `none`.

An attestation that names no pull request counts on a pull request only through the rows that name its key, as before: one that an earlier release stored, and one for a run that GitHub's event lists no pull request for. A count that a job in the gateway's environment attested before this rule lets no rule pass.

The gateway counts what passed through it, at its own prices. Spend on a credential that bypassed it is not in the count. In the LiteLLM recipe, the agent's job holds no provider key, only the run's key.

## The verdict

`POST /v1/pulls/{pr}/verdict` runs the policy pack over the pull request's rows in this ledger. The service holds no SCM token, so the caller states what only the repository can tell:

```json
{"config": "<costroid.yml at the base commit, in base64>", "config_ref": "<the base commit>", "workflow_added": "2026-11-01T10:00:00Z", "workflow_not_on_base": false, "measured_pull_requests": 4, "installation": 58}
```

An absent `config` is a base commit with no `costroid.yml`. `installation` is optional. Without it the service reads no file itself, so the verdict concludes `neutral` at best, as [Success only at the base](#success-only-at-the-base) says, and runs no pack. An absent `workflow_added` is a start the caller could not read, and the warn-only period keeps running. `measured_pull_requests` counts the repository's pull requests with a measured cost. At 20 the warn-only period ends, whichever of that and its 7 days comes first, and `warn_only` then reads `ended` with no `ends`. A count can only end the period early, so a caller that overstates it holds its own pull requests to the policy sooner. A CI token asks for its own repository only, and the answer uses the service's clock.

The answer holds `budget`, as the per-PR view has it, and the verdict under `policy`, in the shape [`docs/policy.md`](policy.md) gives:

- `trust` is `token_verified` only when every row of the pull request is.
- `evidence` names what stands behind token-verified spend: `agent_counts`, `gateway_measured` or `reconciled`. Only the last two let a budget rule or `model_allowlist` pass. On `agent_counts`, such a rule that would pass concludes `unproven` with reason `unmeasured_spend`, because the token counts and the model names are the agent's job's own.
- `pr_budget` is held to the larger of the rows' USD list cost and the gateway's count, on any basis. Only `gateway_measured` and `reconciled` let it pass.
- The answer covers the whole pull request, never one run. `run_budget`, `run_cost_threshold`, `run_increase`, `run_increase_percent` and `run_p95` conclude `unproven` with reason `no_run_rows`, whatever stands behind the spend.
- `monthly_budget` is held to [the month to date](#the-month-to-date) over every pull request of the repository, as this ledger holds it.

### The month to date

When `costroid.yml` sets `policy.monthly_budget_usd`, the verdict reads the ledger's rows of the repository's pull requests whose charge began in the calendar month, in UTC. A row that names no pull request is not among them, and an infrastructure estimate never is.

- The figure is the larger of the rows' USD list cost and the gateway's count, as `pr_budget`'s is. The count adds up, each key once, the attested spend of the keys those rows name, and of the keys attested in the month for a pull request, whether a row of it arrived or not. A key counts whole in each month that holds a row of it, so a run across the month's end can count in both.
- Over the budget the rule fails on whatever the figure rests on. It passes only when the ledger verified and attributed every row of the month, each is in USD, and the gateway's count or a provider's report stands behind them all. Otherwise it concludes `unproven`: `no_rows` while the ledger holds no row of the month, as early on the 1st, `unverified_rows` beside a row an ingest key sent, `unmeasured_spend` while one run's key holds no count. So on a repository where a run is always under way, it can fail and seldom passes.
- A run whose rows never reached this ledger, and whose key no run attested, is not in the figure. `costroid report` adds up check runs instead, so the two can differ.
- The rule is never demoted: it fails on what every pull request spent, and an approval of one says nothing of the others.

Only a verdict under a monthly budget reads the month. On 2026-12-29 the read of a repository with 50,000 rows in the month, on a ledger of 1,100,000, took 0.24 to 0.66 seconds on 4 cores. Migration 0017 adds the index it uses. Building it holds new rows back until it is done, which took 0.6 seconds on 1,000,000 rows.

Over a limit, the agent's own counts are enough: a rule that fails on them fails here too.

### Success only at the base

The service concludes `success` only on settings it read itself: `costroid.yml` read through the GitHub App's installation the request names, at `config_ref`, with the bytes the request states, where `config_ref` is the head of the pull request's base branch as GitHub states it. On any other settings the verdict concludes `neutral` at best: a file the request states with no `installation`, or to a ledger without the App's id and KMS key; a file read at another commit, the pull request's own head among them; a pull request or a base branch GitHub does not answer. Each rule's result is answered as computed, a `failure` stays a `failure`, and `override_record` says why: `config_unread`, `not_base` or `pull_unread`.

Settings a caller states are the caller's to choose, a looser budget or no pack among them. So the App is what makes a verdict's `success` mean that the repository's own policy passed, and a ledger with no GitHub App never answers `success`. A base branch that moves while a run is in flight leaves the request's `config_ref` behind: the verdict reads `not_base` and concludes `neutral` at best, and a request that names the new head reads the base again.

### The override record

The ledger keeps its own record of the verdicts the service answered and the approvals it verified, and demotes a cost rule by it, as [`docs/policy.md`](policy.md#demotion-by-the-override-rate) says. Only the service writes the record, from what it read from GitHub itself. Nothing a request body states, and no check run, reaches it.

- A failing verdict is recorded when one of the six cost rules fails, and only when the service read `costroid.yml` at `config_ref` through the installation the request names and found the bytes the request states, then read the pull request through the same installation: its head, which must be a commit, and its base branch, whose head must be `config_ref`. The record names the repository, the base branch, the pull request, that head, the rule, the limit it failed under and the time. A rule's window and its demotion are kept per base branch, so a pull request into one branch never counts toward, or re-arms, the rule at another. Any other verdict is answered as before, records nothing and demotes nothing: a caller that named another commit, its own head among them, could name a looser `costroid.yml`.
- An approval is recorded when a press of the approve button counts: GitHub answered the pull request's head and the presser's write role. The record names the repository, the pull request, the head, the login and the time. A press that does not count records nothing.
- A verdict that read the record answers each demoted rule as `warn` with `demoted`, and concludes `neutral` at best.
- The answer's `override_record` says whether the verdict reached the record: `recorded`; `config_unread` when the service did not read `costroid.yml` at `config_ref` itself, or read other bytes than the request states; `pull_unread` when GitHub did not answer the pull request's head, its base branch or that branch's head; `not_base` when `config_ref` is not the head of the pull request's base branch; `no_record` when `config_ref` is that head and the ledger keeps no override record. Only `recorded` records a failure or demotes a rule.
- `policy.auto_demote: false` in the `costroid.yml` the service read turns demotion off and re-arms every rule. Failing verdicts are still recorded.

The record is three tables: `failing_verdicts` and `pull_request_approvals`, which migration 0009 added, and `rule_demotions`, which migration 0011 adds. Migration 0011 also adds the base branch to `failing_verdicts`, which no release wrote to. `rule_demotions` holds where each rule's demotion stands at each base branch: the limit, when its window last started empty, and the verdict that started its term with the counts it read. A ledger applies 0011 on its next start. All three only grow: the service's role may read and insert, and holds no grant to update or delete a row. Postgres refuses a term whose counts do not demote.

A demotion shows only in the verdict this service answers, and in whatever reads that answer. It changes nothing a reviewer sees on a pull request: the check and the comment the report job posts are not changed by it, because the report never asks the service, and the check the approve button posts repeats the report's own result object. Of the six cost rules only `pr_budget` can fail here, so only it is ever demoted, as [`docs/policy.md`](policy.md#demotion-by-the-override-rate) says.

### A repository's own pack

A `costroid.yml` that names a pack with `policy_pack` runs that pack only when the service read the file itself. A caller never states a pack: a stated pack could be one from the pull request's head. With `installation`, the id of a GitHub App installation the service's installations table holds, that is not suspended and that reaches the repository, the service reads `costroid.yml` at `config_ref` through that installation, as the App, and then the pack at the same commit when that commit is the head of the pull request's base branch:

```json
{"config": "<costroid.yml at the base commit, in base64>", "config_ref": "<the base commit>", "installation": 58}
```

The service runs the pack only when the `costroid.yml` it read is the one the request states, byte for byte, and `config_ref` is the head of the pull request's base branch as GitHub states it. Without `installation`, without the App's id and KMS key, when the file it read differs, at any other commit, or when GitHub does not answer the pull request or its base branch, it reads no pack, and the verdict holds `customer_pack` `unproven` with reason `pack_unread`, so the check concludes `neutral` at best. `override_record` says why: `config_unread`, `not_base` or `pull_unread`. A pack is the repository's own rules, and a caller that named another commit could name one whose pack is looser or absent. [`docs/policy.md`](policy.md#a-repositorys-own-pack) says what a pack may do.

Each pack runs in a child process of the service, which can hold up to 1 GiB on Linux and is killed at 2 seconds. The service runs at most 4 policy packs at once. A verdict that would start a fifth waits up to 2 seconds, the deadline of a running pack, for one to end. If none ends, it answers `503 PACK_BUSY` with `Retry-After: 2` and runs nothing. It never answers without the pack, which could read looser than the repository's policy. A verdict that runs no pack never waits.

## Prices

The service prices every agent's row from its token count. It never reads a cost column, a unit price or a catalog version from such a row, and each one it sees is counted under `client_cost`. An estimate row, whose `Tags` state the basis `estimate`, is never priced: the service stores its `ListCost` as stated, a plain decimal of zero or more with at most 26 integer and 12 fractional digits, and counts its other cost columns under `client_cost`.

`POST /v1/rows` accepts the rows this release writes, and those of every version before it. `x_CostroidRequestKey` names a row's request from version 0.11 on, and the service keeps it as the row states it. It derives `CredentialId`, `RequesterDetails` and `SkuPriceDetails` itself. `RegionId` and `x_CostroidServiceTier` state the region and the tier from version 0.2 on. `SkuPriceId` supplies the context tier, and the service tier of a version 0.1 row. They are usage facts, trusted as far as token counts are, and reconciliation checks them. An id of another shape, or one naming another model or class, states no context tier. When the row's model has more than one context tier, the row prices at the highest, and its note says the figure may read high. An id naming another model or class, or not of six fields, states no service tier either, and the row prices at the standard tier unless `x_CostroidServiceTier` states one. A row with no `RegionId` prices at `global`.

A cache write prices at its own class, and `cache_write_30m` and `cache_write_12h` are classes of their own. `costroid/assumed_ttl` says a rule assigned the class. It stays on the stored row and changes no figure. A value that is not the lifetime of the row's class rejects the request.

A provider with no catalog sheet is refused. It is never stored at zero. An unknown model of a known provider takes a non-zero [fallback price](catalog.md#the-fallback-tier), and the row says so.

A row's `costroid/model` names the model in its `SkuId`, or the row is refused with `ROW_INVALID` and `costroid/model disagrees with SkuId`. One row may differ: one whose `ChargeDescription` holds the note `priced as <model> by prices.models in costroid.yml`, once, naming the model in its `SkuId`, as `costroid run` writes a row a repository's `prices.models` priced as another model than the agent reported. The service prices it from its `SkuId`, as every row, keeps `costroid/model` as stated, and its stored description keeps the note. The per-pull-request view and the model allowlist read `costroid/model`, the name the agent reported. Reconciliation reads the model in `SkuId`, which the provider's report names. The service holds no row to a repository's `prices.models`.

## Estimate rows

A row whose `costroid/cost_basis` tag reads `estimate` is an infrastructure estimate, which `costroid infra estimate`, or `costroid ingest-run --from focus` from another estimator, adds to the rows file after the agent's rows. [`docs/infrastructure.md`](infrastructure.md) describes the file.

The service stores such a row as its sender states it, without the tags that say what the figure rests on, and never prices it. Its `ListCost` is the estimate, a decimal of 0 or more with at most 12 fractional digits, in the row's `BillingCurrency`. `BilledCost`, `EffectiveCost`, `ContractedCost`, `ContractedUnitPrice` and `ListUnitPrice` are not read, and each one is counted under `client_cost`. The stored row has `BilledCost` and `EffectiveCost` 0, `costroid/enforcement_grade` `none`, and no agent and no model. Its join is the CI token's, as for an agent's row: the token decides its repository, run, pull request, `run_identity` and `attribution_grade`.

An estimate states a period that has not happened, so its charge period may start after the service's clock, up to one year after it: an estimator states the month ahead, and a plan at most the year ahead. An estimate that starts later rejects the request with `ROW_INVALID`. Every other row may start at most 5 minutes after the clock.

A row that names an agent or a model beside the basis `estimate` rejects the request with `ROW_INVALID`, and nothing is stored. So does a negative estimate.

In `GET /v1/pulls/{pr}`, an estimate's lines carry `cost_basis` `estimate` and the label `Estimate`, and `totals` states them as one figure per currency, apart from the agent's. `budget` never reads them, whatever their grade, and neither does `POST /v1/pulls/{pr}/verdict`. An estimate never raises a budget's spend and never satisfies a budget.

## What each issuer's token says

Every fact here was read on 2026-11-01 from the page named beside it, and the two ids on 2026-12-02.

| Field          | GitHub Actions                                                  | GitLab CI                                                       |
| -------------- | --------------------------------------------------------------- | --------------------------------------------------------------- |
| Issuer         | `https://token.actions.githubusercontent.com` [1]               | The instance's URL, `https://gitlab.com` [3] [4]                |
| Key set        | `/.well-known/jwks` [2]                                         | `/oauth/discovery/keys` [4]                                     |
| Algorithm      | RS256 [2]                                                       | RS256 [3]                                                       |
| Repository     | `repository` [1]                                                | `project_path` [3]                                              |
| Owner id       | `repository_owner_id` [1]                                       | `namespace_id` [3]                                              |
| Repository id  | `repository_id` [1]                                             | `project_id` [3]                                                |
| Run            | `run_id` [1]                                                    | `pipeline_id` [3]                                               |
| Attempt        | `run_attempt` [1]                                               | None. A pipeline's rows carry no attempt                        |
| Commit         | `sha` [2] [5]                                                   | `sha` [3]                                                       |
| Actor          | `actor` [1]                                                     | `user_login` [3]                                                |
| Event          | `event_name` [1]                                                | `pipeline_source` [3]                                           |
| Ref            | `ref` [1]                                                       | `ref_path` is not read, because it never names a merge request  |
| Lifetime       | Not documented. The example token's `exp` is 300 s after `iat` [5] | The job's timeout, or five minutes without one [3]           |

The vendors document no key set path. For github.com and GitLab each comes from the `jwks_uri` of the issuer's discovery document, which a change at the vendor would move. The service reads the fixed path and fails closed if it stops answering.

GitHub's `pull_request` event: the workflow reference says "`GITHUB_SHA` is the SHA of the merge commit on the merge branch", and `GITHUB_REF` is `refs/pull/<n>/merge` [6]. `pull_request_target` and `issue_comment` run on the last commit of the default branch, with the default branch as their ref [6]. Neither names a pull request. Dependabot's update jobs have the event `dynamic` [1].

GitHub's reference does not describe the `sha` claim. It appears in the example token [5] and in `claims_supported` [2]. That it equals `GITHUB_SHA` on `pull_request` is unverified: no page says so and no real token was read. The service does not depend on it. On any event but `push`, it treats `sha` as saying nothing about the head.

GitLab's token: `ref` is "the source branch ref" in a merge request pipeline, and `ref_path` is "the source branch ref path" [3]. No claim carries the merge request's number. A merged results pipeline tests "a temporary merged commit" [7], and the token cannot tell one from a detached pipeline, because both have the source `merge_request_event` [8]. In a merge request pipeline, `project_path` is the source project [3]. A fork's merge request therefore resolves to the fork's owner.

A token without both ids, or with one in another form, answers `401` `AUTH_TOKEN_INVALID`. GitHub's ids are read as JSON strings of digits, the form the [integration contract](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.7) reads; GitHub's reference does not show their form. GitLab's page writes both as strings of digits [3]. No real GitLab token has been read, so the service also takes the same digits as a JSON number. GitHub says these ids "do not change between renames of entities" [1]. GitLab's `namespace_id` is the "Namespace ID of the project running the job", the project's own namespace, a subgroup's where the project is in one, and in a merge request pipeline it is the source project's, as `project_path` is [3].

A GitHub Enterprise Server issues tokens from its own URL [10] with the claims above, and the service trusts one that [`--github-host`](#a-github-enterprise-server) names. An enterprise on github.com can [state an issuer of its own](#an-enterprise-on-githubcom-with-an-issuer-of-its-own) [9]. A GitLab instance other than gitlab.com takes `--gitlab-host`, and [states its issuer](#a-gitlab-on-another-port-path-or-issuer) there when it is not `https://` and its host.

1. https://docs.github.com/en/actions/reference/security/oidc
2. https://token.actions.githubusercontent.com/.well-known/openid-configuration
3. https://docs.gitlab.com/ci/secrets/id_token_authentication/
4. https://gitlab.com/.well-known/openid-configuration
5. https://docs.github.com/en/actions/concepts/security/openid-connect
6. https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows
7. https://docs.gitlab.com/ci/pipelines/merged_results_pipelines/
8. https://docs.gitlab.com/ci/jobs/job_rules/
9. https://raw.githubusercontent.com/github/docs/main/content/actions/reference/security/oidc.md
10. https://docs.github.com/en/enterprise-server@3.20/actions/reference/security/oidc (read 2026-12-31)

## What is dropped

The edge keeps an allowlist of attributes. Everything else is dropped before anything is stored and counted in `ingest_drops`, one counter per field name per day. Prompts, messages, system instructions, tool parameters, tool output and raw API bodies have named counters. Anything else that reads as content counts as `content_other`, and the rest as `unlisted`. A value never reaches the table.

`user.email` becomes the SCM login under a CI token and a per-tenant HMAC pseudonym under an ingest key. Tags outside the `costroid/` prefix are dropped, because a free-form key and value are where content would hide.

## OTLP dialects

| Agent          | Reads                                                                       | Input includes cache | Cache writes              | Recorded |
| -------------- | --------------------------------------------------------------------------- | -------------------- | ------------------------- | -------- |
| GenAI standard | `gen_ai.usage.*`, with `gen_ai.system`, `prompt_tokens` and `completion_tokens` as older names | Yes | `cache_write`, formerly `cache_creation`; lifetime assumed | No |
| Claude Code    | `claude_code.api_request`                                                   | No                   | Two lifetime counts       | Claude Code 2.1.316 |
| Codex          | `gen_ai.usage.*` on spans, with `codex.usage.reasoning_output_tokens`. The `codex.sse_event` log repeats the span, so it is left out | Yes | `cache_write`; lifetime assumed | Codex 0.164.0-alpha.11.1 |
| Copilot CLI    | `gen_ai.usage.*` on `chat` spans                                            | Yes                  | `cache_creation`; lifetime assumed | No |
| Grok Build, formerly Cursor | `cursor.api.request.*_tokens` on logs                                       | No                   | `cache_creation_tokens`; lifetime assumed | No |
| OpenCode V2    | `gen_ai.usage.*` on spans                                                   | Yes                  | None reported             | No |
| Gemini CLI     | `*_token_count` on `gemini_cli.api_response` logs. The `llm_call` span and the `gen_ai.client.inference.operation.details` log repeat it without cache reads or thoughts, so they are left out | Yes | None reported | No. Built from the source at v0.67.0, and held against a run of 0.74.1 on a local server |

Cursor has been sold as Grok Build since [2026-11-30](https://forum.cursor.com/t/cursor-is-now-grok-build/179623). Costroid reads the `cursor.*` names its telemetry had on 2026-11-01, and calls the agent `cursor` on a row.

A version in the last column is a run in [`docs/adapters.md`](adapters.md#recorded-runs) that sent its telemetry to a local sink. The bodies it sent are not kept as test data. `No` means the dialect rests on no run at all.

Claude Code 2.1.349 and later sends one event for each try, and `request_status` on a reply it stopped reading (`cancelled`) or that broke off (`failed`). [Its documentation](https://code.claude.com/docs/en/monitoring-usage) says the output count of such a reply "can be an estimate". The tokens are priced like any others, and each of the request's rows says so. Before 2.1.349, by [its changelog](https://code.claude.com/docs/en/changelog), stopped and retried replies, billed auto mode checks and background requests sent no event, so their cost is missing from the ledger.

The Gemini CLI dialect is built from Gemini CLI's telemetry source at tag `v0.67.0`, read on 2026-11-08, and so is its test data. Each such file under `internal/otlp/testdata/gemini/` says `from-source` in its name. On 2026-12-27 Gemini CLI 0.74.1 sent its telemetry to `costroid serve` in five runs, eleven requests in all. A small server on the same machine answered in the form of the Gemini API, so the counts it served are known. Every stored count and price was right: with cache reads, thoughts and tool results, on the default model with its routing request, on `gemini-3-pro-preview`, which asked for `gemini-3.1-pro-preview-customtools`, and on `flash-lite`. The two files that say `0.74.1` hold one of those runs. What Google charges was not seen. Every attribute is a whole number of tokens:

| Attribute                    | Set from                                           | Priced as                                                     |
| ---------------------------- | -------------------------------------------------- | ------------------------------------------------------------- |
| `model`                      | The response's `modelVersion`, else the request's model | The model. One the Google sheet does not name takes a fallback price |
| `input_token_count`          | `promptTokenCount`                                 | `input_uncached`, less the cached tokens                      |
| `cached_content_token_count` | `cachedContentTokenCount`                          | `cache_read`                                                  |
| `output_token_count`         | `candidatesTokenCount`                             | `output`                                                      |
| `thoughts_token_count`       | `thoughtsTokenCount`                               | `output`, and repeated in `reasoning_output`                  |
| `tool_token_count`           | `toolUsePromptTokenCount`                          | `input_uncached`, beside the prompt's uncached tokens         |
| `total_token_count`          | `totalTokenCount`                                  | Not priced. Checked against the sum of the prompt, output, thoughts and tool counts |

[`types.ts`](https://github.com/google-gemini/gemini-cli/blob/v0.67.0/packages/core/src/telemetry/types.ts) sets each count, and [`loggingContentGenerator.ts`](https://github.com/google-gemini/gemini-cli/blob/v0.67.0/packages/core/src/core/loggingContentGenerator.ts) names the model. The counts come from `@google/genai` 1.30.0, the version Gemini CLI pins, whose [`types.ts`](https://github.com/googleapis/js-genai/blob/v1.30.0/src/types.ts) says three things:

- The prompt count includes the cached content's tokens "when `cached_content` is set". Gemini CLI's own statistics also take uncached input as the prompt count less the cached count ([`uiTelemetry.ts`](https://github.com/google-gemini/gemini-cli/blob/v0.67.0/packages/core/src/telemetry/uiTelemetry.ts)).
- The tool-use count is "the number of tokens in the results from tool executions, which are provided back to the model as input".
- The total "is the sum of `prompt_token_count`, `candidates_token_count`, `tool_use_prompt_token_count`, and `thoughts_token_count`". So the prompt count leaves the tool results out, and the candidates count leaves the thoughts out.

The catalog's Google sheet bills thinking tokens as output, so thoughts are added to `output`. Tool results are input the model reads, so they price as `input_uncached` and count toward the request's context tier. Whether Google bills them at the input price is not stated on the sheet.

Each request's four counts are checked against its total, with the cached tokens counted once, inside the prompt. When the two differ, each of the request's rows says the figure may read low or high, and `serve` logs one warning naming the request. The rows are stored either way. Gemini CLI writes a total of 0 when the response states none, so such a request carries the note too.

Gemini CLI writes the version of Node.js that runs it as `service.version`, so its rows name no agent version. Every Gemini CLI request is priced on the Google sheet, whose source is the Gemini API's price page, including a request made through Vertex AI.

Where the table says the lifetime is assumed, a row that took those tokens carries `costroid/assumed_ttl`.

A request's rows from OTLP and from the result stream share row ids when both carry the provider's request id, so a run sent both ways counts once.

Telemetry does not say how a run is billed, so an OTLP row is `list_equivalent` unless the wrapper sets `costroid.cost_basis=measured` (or `costroid.cost.basis`, as `costroid emit-otlp` writes it) in `OTEL_RESOURCE_ATTRIBUTES`. `costroid.enforcement_grade` works the same way.

### The FOCUS keys

The edge also reads `focus.workload.id` and `focus.task.id`, two keys of the [FOCUS semantic conventions](otlp.md#the-focus-keys), on spans and log records alike, and stores what they say as tags of the request's rows:

| The sender states | The rows get |
| ----------------- | ------------ |
| `focus.workload.id` other than the request's agent | `costroid/workload`, held to the rule of a [named tag](tags.md#the-keys) |
| `focus.workload.id` that is the request's agent | Nothing: a row without the tag is counted to its agent |
| `focus.task.id` in the form `costroid emit-otlp` writes, `github.com/example/widgets#1423`, where `vcs.repository.url.full` and `vcs.change.id` agree or are not set | `costroid/repo` and `costroid/pr` |
| `focus.task.id` in that form where `vcs.*` name another repository or pull request | The `vcs.*` values. The task id is counted under `focus_task_disagrees` |
| `focus.task.id` that is an issue key, such as `ENG-142` | `costroid/work_item` |
| Any other `focus.task.id`, such as a bare number | Nothing. It is counted under `focus_task_unread` |

A workload that misses the rule is counted under `invalid_tag_value`. A pull request a task id names is a claim like `vcs.change.id`: under a run token it is held to the token's pull request and refused with `403` when they differ, and an OTLP row's grade stops at `windowed` whatever it states.

## Tenants

Every table carries row level security with `FORCE`. The service names a tenant with `SET LOCAL` in each transaction, and no statement carries a tenant predicate of its own. The application role can insert rows and read them. It cannot update or delete them, so a key's attestation and its figure, once kept, are never replaced.

`owner_bindings` holds the owner ids each tenant binds. The application role reads one binding by its key and writes none. It carries a binding by login over to an id only through the function `costroid_pin_owner`, which binds an id to the tenant of a binding by login the ledger holds, under that login's own name or a GitLab namespace under it, once for each name. The owner role reads every tenant's id, so that a binding stated at start joins the one tenant.

`repository_names` holds each name a repository's id has carried in a tenant: one row for each pair of id and name that a verified CI token of a bound owner presented. The application role reads it and inserts into it, and cannot update or delete a row. An ingest key's rows and the App's webhook add no row.

`egress_counters` is the deployment's own table and has no tenant column. Its policy admits every role, and the application role reads, inserts and updates it. It cannot delete from it.

`app_installations`, `app_installation_repositories` and `app_deliveries` are the deployment's own tables too, because the GitHub App is the deployment's. Their policy admits every role. The application role reads, inserts and deletes their rows, and updates a name or the suspension, never an id.

## The GitHub App's webhook

`POST /webhooks/github` receives the GitHub App's deliveries. It is served only when `COSTROID_GITHUB_WEBHOOK_SECRET` holds the secret the App's webhook settings hold, at least 32 bytes. When it is unset, the path answers 404, and `serve` logs `webhook route not served` once at start.

```sh
export COSTROID_GITHUB_WEBHOOK_SECRET="$(openssl rand -hex 32)"
```

The service answers each delivery within two seconds and applies it afterwards. It checks a delivery in this order, and the first check that fails gives the answer:

| Check | Answer when it fails |
| --- | --- |
| The method is `POST` | 405 |
| The body is at most 25 MiB and arrives within 1.5 seconds | 400 |
| `X-Hub-Signature-256` is `sha256=` and the hex HMAC-SHA256 of the body under the secret, compared in constant time | 401, before the body is parsed |
| `X-GitHub-Delivery` is 1 to 64 letters, digits and hyphens | 400 |
| `X-GitHub-Event` is `installation`, `installation_repositories`, `check_run` or `pull_request` | 202, and the delivery is dropped |
| The body is JSON and every field the service reads holds its form | 400 |
| A `pull_request` event's `updated_at` is within 10 minutes of now | 403 |
| The delivery id was not taken in the last 72 hours | 200, and nothing is done again |
| Fewer than 256 deliveries wait | 503, and the id is released, so a redelivery is processed |

A verified delivery takes its id before it waits. A delivery that fails for a reason a redelivery can change, such as GitHub or Postgres not answering, gives its id back, so a redelivery from the App's settings is processed. A delivery refused by a rule keeps its id.

The ids are kept in `app_deliveries` in Postgres, so every instance refuses a delivery another took, and a restart forgets none. An id is kept for 72 hours, GitHub's redelivery window, and pruned after it.

GitHub's delivery headers state no time. A `pull_request` delivery is refused past 10 minutes by its own `updated_at`. A `check_run` or installation delivery states no instant of the delivery, so the id alone refuses its replay. Past 72 hours its id is pruned, and a replayed press is held to the same rules again, against the pull request as it is then.

What GitHub documents, read on 2026-11-09:

- [Webhook events and payloads](https://docs.github.com/en/webhooks/webhook-events-and-payloads): `X-GitHub-Delivery` is "A globally unique identifier (GUID) to identify the event." `X-GitHub-Event` is "The name of the event that triggered the delivery." `X-Hub-Signature-256` "is the HMAC hex digest of the request body, and is generated using the SHA-256 hash function". "Payloads are capped at 25 MB."
- [Validating webhook deliveries](https://docs.github.com/en/webhooks/using-webhooks/validating-webhook-deliveries): "The hash signature always starts with `sha256=`." "The hash signature is generated using your webhook's secret token and the payload contents." "Never use a plain `==` operator."
- [Redelivering webhooks](https://docs.github.com/en/webhooks/testing-and-troubleshooting-webhooks/redelivering-webhooks): "You can redeliver webhook deliveries that occurred in the past 3 days." "GitHub does not automatically redeliver failed deliveries."
- [Best practices for using webhooks](https://docs.github.com/en/webhooks/using-webhooks/best-practices-for-using-webhooks): "To protect against replay attacks, you can use the `X-GitHub-Delivery` header". "If you request a redelivery, the `X-GitHub-Delivery` header will be the same as in the original delivery." "Your server should respond with a 2XX response within 10 seconds of receiving a webhook delivery."

### Installations

Six actions keep the installations tables: `installation` with `created`, `deleted`, `suspend` and `unsuspend`, and `installation_repositories` with `added` and `removed`. A table row holds the installation's id, its account's login and whether it is suspended, or one repository's id and owner/name. No table holds a token: an installation token is minted when it is needed. Any other action, such as `new_permissions_accepted`, is acknowledged and dropped.

A repositories event keeps its installation too, so an installation whose `created` delivery the service missed is held from its next event.

### The approve button

A press of the check's `approve` button arrives as a `check_run` event with the action `requested_action`. [`docs/approval.md`](approval.md#the-approve-button) says which presses count. The service posts the check again as the App's installation, signing its token through the KMS key [`docs/github-app.md`](github-app.md) names, when `COSTROID_GITHUB_APP_ID` and `COSTROID_GITHUB_APP_KMS_KEY` are both set. Without them, a press that counts logs `this service holds no GitHub App key to post a check with` and posts nothing. A press that counts is kept in the override record of the tenant that binds the id of the repository's owner, as the delivery states it. A binding by login that no token has carried over to an id keeps none.

### Not yet observed

No App delivered to this route: the App is not created yet. These fields were read from GitHub's documentation on 2026-11-09 or from its REST schema, and the tests stand in for GitHub with payloads written to that form:

- `installation.account.login`. The REST schema allows an enterprise as the account, which has no login. Such a delivery answers 400.
- `repositories` on `created`, and `repositories_added` and `repositories_removed`, each item with `id` and `full_name`. GitHub's page says of `repositories_removed`: "When repository_selection changes from all to selected, this array is empty." The table then keeps repositories the installation no longer reaches.
- `check_run.pull_requests[0].base.ref`, the base branch whose head holds `costroid.yml`. The page does not describe the items of `pull_requests`.
- `repository.owner.id` on `check_run` and `pull_request`. An approval is kept in the tenant that binds this id, never by the repository's login, which can change hands. GitHub's REST repository object carries `owner.id`. A delivery without it, or with one that is not a positive number, answers 400.

## Where the service differs from the integration contract

Costroid Platform receives what Costroid sends under the [integration contract](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.7), version 0.7. `costroid serve` receives part of the same traffic: rows, a gateway key's attestation and the key's spend. It receives no merge fact, reconciliation result, installation proof or quota read, and takes no integration token. Its paths are the ones [Paths](#paths) lists.

A test sends each example of the contract that the service receives to the service, on Postgres, and holds the answer to the contract's. Where the answer differs, a row below says how and why, and the test fails on a difference this table does not state.

| Where | The contract | The service | Why |
| --- | --- | --- | --- |
| A write the ledger keeps | `201` with the stored attestation or spend, and `200` with it for a repeat | `204` with no body, for both | The sender reads nothing back. The ledger keeps what it sent |
| Input | `400` `TOOL_INPUT_INVALID` | `400` `BODY_MALFORMED`, or `QUERY_INVALID` for the key id in the spend's path | The service's own codes, which each of its paths answers |
| A run token that fails | `403` `RUN_TOKEN_INVALID` | `401` `AUTH_TOKEN_INVALID` | The run token is the bearer. No integration token stands beside it, so a token that fails leaves the request with no caller |
| The owner | `409` `INSTALLATION_NOT_BOUND`, or `403` `RUN_TOKEN_OWNER_MISMATCH` | `403` `TENANT_NOT_BOUND` | A request names no installation. The token's owner id is bound to a tenant with `--bind`, or no tenant takes the request. A login carried over to another id answers the same, so a sender who took a login learns nothing, and [the log](#what-the-log-says) tells the cases apart |
| The order of checks | The bearer, the input, the installation's binding, then the run token | The run token, the tenant its owner names, the run's protection, then the body | The run token is the bearer and names the tenant, so nothing is read before it verifies |
| The audience | One string for each key, run, attempt and write | One audience, `COSTROID_OIDC_AUDIENCE`, as a string or in a list | The service names itself once. In place of an audience for each write, the store takes one attestation and one figure from a run and attempt, so a run's token, leaked or not, writes at most one of each |
| The gateway's environment | No such rule | A token from a job outside `COSTROID_GATEWAY_ENVIRONMENT` answers `403` `ATTESTATION_FORBIDDEN` | The service's own check, beside the contract's. The gateway recipe's jobs reach that environment anyway |
| A closing run's second figure | A figure for a key that holds none is stored, `201` | A closing run and attempt that wrote one key's figure answers `409` `CREDENTIAL_SPEND_HELD` for another key | One closing run closes one key, and the bound stands where the audience would |
| The rows | A CSV of `focus-row/v0.6` rows, to `PUT /exports/{batch_id}` | JSON lines, as `costroid run --out` writes them, to `POST /v1/rows` | The service reads what the wrapper writes, and prices it |
| A row's provider | The row's own cost columns, for any provider | Its price from the token count, for a provider the pinned catalog has a sheet for. Any other answers `422` `PROVIDER_UNKNOWN` | The service never keeps a sender's figure for an agent's row, and never stores one at zero |
| A row's cost basis | `measured`, `list_equivalent`, `estimate`, `billed` or `derived` | `measured`, `list_equivalent` or `estimate`. Any other answers `422` `ROW_INVALID` | No path of the service stores a provider's bill, and it holds no GPU cost to derive a rate from |
| A batch | `202`, and the batch's verdict later from `GET /exports/{batch_id}` | `200` with the request's counts, once its rows are stored | The service stores a request whole before it answers, and keeps no batch |
| A batch the contract fails | Accepted, then failed with `ROW_ORIGIN_REFUSED`, `UNPARSEABLE_FILE` or `ROW_IDENTITY_MISMATCH` | Refused and nothing stored: `422` `ROW_INVALID` naming the line, or `403` `JOIN_KEY_MISMATCH` | As for a batch. A row that states `costroid/origin` states a tag the service's row versions do not define |
| A row without a run token | A `token_verified` row fails its batch, `RUN_TOKEN_MISSING` | Sent with an ingest key, the row is stored `unverified` and `unattributed` | The ledger grades each row itself and never reads a stated `run_identity`, so the row claims nothing the ledger keeps |
| A pull request the token does not name | The row's pull request is stored as stated | The stated pull request is discarded, and the row is on no pull request | Only a token proves a pull request, and the per-PR view reads proven ones alone |
| An issuer's key set that cannot be read | `503` `INSTALLATION_PROOF_KEYS_UNAVAILABLE` with `Retry-After: 60`, on the credential, export, merge and reconciliation paths | `503` `ISSUER_KEYS_UNAVAILABLE` with `Retry-After: 60`, on every path that takes a CI token | The service's own code for its bearer, beside `EGRESS_REFUSED`. It binds no installation, so the code names none |
| A mint job run again | The attesting run is its repository, run and attempt. The same attestation from a later attempt of that run answers `409` `CREDENTIAL_ATTESTED_ELSEWHERE`, and another key from it is stored, `201` | The attesting run is its repository and run, in any attempt. The same attestation from a later attempt answers `204` and changes nothing, and any other from it answers `409` `CREDENTIAL_ATTESTING_RUN_USED`. A key another attesting run holds answers `409` `CREDENTIAL_ATTESTED_ELSEWHERE`. A ledger an earlier release wrote can hold two keys that two attempts of one attesting run attested: each answers `204` from any attempt, and any third statement from that run answers `409` `CREDENTIAL_ATTESTING_RUN_USED` | GitHub runs a job again as a later attempt of its run. A mint job run again after its attestation was taken states it again and goes green on a team's own ledger, and no attempt of the attesting run attests a second key |
| A spend from the attesting run | A spend is taken from any protected `workflow_run` run of the repository, the run that attested the key among them | The run that attested the key, in any attempt, answers `403` `CREDENTIAL_SPEND_FROM_ATTESTING_RUN` | The closing run is a run of its own, so the attesting run's token, leaked or not, never writes the key's figure |
| The run token's event and ref | `event_name` and `ref` are required strings, and a token names pull request `n` only on a `pull_request` run with `ref` `refs/pull/<n>/merge` | Neither is required, and `ref` alone names the pull request | A `ref` of that form is the merge commit of that pull request, whichever event ran on it. A token without it names none |

## Throughput

These figures are readings from 2026-11-01, through the whole path: token check, parse, price and one transaction per batch of 10,000 rows, from a client in the same process. No job holds ingest to a figure, as [`performance.md`](performance.md#ingest) says.

| Cores for the service | One stream, rows/s | Four streams, rows/s |
| --------------------- | ------------------ | -------------------- |
| 2                     | 8,432              | 14,773               |
| 4                     | 8,901 to 10,394    | 18,651 to 18,731     |
| 8                     | 9,645 to 10,918    | 21,875 to 24,756     |
| 16                    | 10,774             | 23,597               |
| 32                    | 10,226             | 23,569               |

A range is every run at that core count, on a machine with other work on it.

Conditions: Postgres 17-alpine in Docker on the same machine, an AMD Ryzen AI MAX+ 395 under WSL2, with `fsync=off` and `shared_buffers=256MB`. A real disk's fsync is not in these figures. The table starts empty. With one million rows already in it, one stream on 4 cores read 9,543 rows/s.

One stream stops rising past 8 cores because one transaction runs on one Postgres backend, which takes about three quarters of each batch's second. A batch stays one transaction so that a retry is whole. Four streams use four backends.
