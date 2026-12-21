# Tag a run with its work item, arm, team or workload

`--tag` writes a label on every row of a run, so a ledger can group runs by the issue they worked on, the arm of an experiment they belong to, the team they are counted to, or the workload they serve. `costroid run` and `costroid ingest-run` take it, once per key.

```sh
costroid run --budget-usd 5 --out rows.jsonl --tag work_item=ENG-142 --tag arm=b --tag team=platform -- claude -p "Fix the failing test."
```

Every row's `Tags` then holds the three tags beside the ones Costroid writes:

```json
{ "costroid/arm": "b", "costroid/team": "platform", "costroid/work_item": "ENG-142" }
```

## The keys

[The tag set](https://github.com/Costroid/costroid-schemas/tree/main/tags/v0.7#tags-a-caller-names) of [the row contract](export.md#the-row-contract) defines four keys a caller names. `--tag KEY=VALUE` writes the tag `costroid/KEY`.

| Key         | Tag                  | Value                                                                                                         |
| ----------- | -------------------- | ------------------------------------------------------------------------------------------------------------- |
| `work_item` | `costroid/work_item` | An issue key: an upper-case project key, a hyphen and a number from 1, as in `ENG-142`. At most 64 characters |
| `arm`       | `costroid/arm`       | The arm of an experiment, as in `control` or `b`                                                              |
| `team`      | `costroid/team`      | The team the run is counted to                                                                                |
| `workload`  | `costroid/workload`  | The workload the run serves, as in `payments-assist`. Unset, a run is counted to its agent. In no release yet: this is on `main`, after 1.0.0-alpha.48. |

`work_item` matches `^[A-Z][A-Z0-9_]*-[1-9][0-9]*$`, and nothing else. `arm`, `team` and `workload` take 1 to 128 letters, digits and `.`, `_`, `:`, `/`, `+` and `-`, opening with a letter or a digit: the allowlist every string from a pull request passes before Costroid prints it.

## What is refused

The command prints why before it writes a row, and exits 2 under `costroid ingest-run` and 125 under `costroid run`, whose own mistakes exit above the agent's codes, for:

- a key other than `work_item`, `arm`, `team` and `workload`. The row contract defines no other, because a free-form key and value are where content would hide;
- a value that opens with `sk-`, as provider keys do. `--credential` refuses the same shape. The value is never printed;
- a value outside the allowlist, or a `work_item` that is not an issue key;
- one key given twice.

## Name a workload for every run

> In no release yet: this is on `main`, after 1.0.0-alpha.48.

A repository names its workload once, as `workload` in [`costroid.yml`](configuration.md):

```yaml
workload: payments-assist
```

`costroid run` and `costroid ingest-run` read it from `costroid.yml` in the directory they run in, and write it on every row as `costroid/workload`. A run's `--tag workload=NAME` takes its place for that run, so a job can name its workload with no change to the file. A workload is a label, not a limit: it changes no figure and no verdict, so a pull request's own `costroid.yml` names the workload of its own runs.

A workload that is the row's own agent, such as `claude-code`, is not written: a row without the tag is counted to its agent already. A value in `costroid.yml` that misses the rule above is not applied, and the run warns that it is not, without repeating the value. `costroid validate` names it as a problem.

`costroid emit-otlp` sends the workload as `focus.workload.id`, and the agent where no workload is named. [`docs/otlp.md`](otlp.md#the-focus-keys) says more.

## Where the tags go

The tags travel with the rows. Costroid Platform keeps every tag under `costroid/`, but no version of [the integration contract](export.md#the-row-contract) that `costroid export` speaks defines `costroid/workload` yet, so export leaves it out of the batch and says on how many rows. The ledger that `costroid serve` hosts stores the four tags with the row, and holds each value to the rule above: a row whose value misses it is refused with 422 `ROW_INVALID`, and the refusal never repeats the value. It refuses any other key under `costroid/` the same way.

The comment and `costroid report` do not show the tags.

A row priced from a receipt of a developer's own sessions carries one more key, `costroid/origin`, with the value `developer_machine`. The version of the tag set after the one these rows follow defines it, and `--tag` does not take it. The report builds such rows in memory, prices them and writes them to no file. A rows file that holds a row with the tag is refused whole, before any of it is read, sent or written, by `costroid report`, `follow-up`, `policy`, `export`, `reconcile` and `emit-otlp`, and the ledger refuses such a row with 422 `ROW_INVALID`. [`docs/receipt.md`](receipt.md) says more.

The key takes one other value, `recording`. `costroid demo --out` writes it on each row of the demo's recorded run, and version 0.6 of [the tag set](https://github.com/Costroid/costroid-schemas) defines it. `costroid policy` and `costroid report --preview` read a file of such rows as a run's rows and say that they are the demo's, no spend of yours. A report in a job, `follow-up`, `export`, `reconcile` and `emit-otlp` refuse the file whole, and the ledger refuses such a row with 422 `ROW_INVALID`. [`docs/configuration.md`](configuration.md#try-a-file-on-a-recorded-run) shows the commands.

## The repository's visibility

`costroid run` and `costroid ingest-run` also write `costroid/repo_visibility` on every row: who can read the repository the run belongs to. No caller names it, and `--tag` does not take it. [The tag set](https://github.com/Costroid/costroid-schemas/tree/main/tags/v0.4) of [the row contract](export.md#the-row-contract) defines it, and it takes one of three values: `public`, `private` or `internal`.

Costroid reads it from what the CI system already gives the job, and never asks the host:

| CI system      | Where Costroid reads it                                                                                                    |
| -------------- | -------------------------------------------------------------------------------------------------------------------------- |
| GitHub Actions | The event file at `GITHUB_EVENT_PATH`: `repository.visibility`, else `repository.private`, where `true` reads as `private` |
| GitLab CI      | The variable `CI_PROJECT_VISIBILITY`                                                                                       |

The tag is left out, never guessed, when:

- the job runs outside GitHub Actions and GitLab CI;
- the event file cannot be read, or its `repository` states neither field;
- the value is not one of the three, as written, in lower case. Costroid does not read `repository.private` in place of a `repository.visibility` it does not know;
- the repository's name was not kept, because it missed the pattern of `costroid/repo`.

From `repository.private` alone, Costroid writes `public` or `private`, never `internal`.

The ledger that `costroid serve` hosts stores the tag with the row. A row whose value is not one of the three is refused with 422 `ROW_INVALID`, and the refusal never repeats the value.

GitLab's [predefined CI/CD variables](https://docs.gitlab.com/ci/variables/predefined_variables/), read 2026-11-10, describes `CI_PROJECT_VISIBILITY` as "The project visibility. Can be `internal`, `private`, or `public`." Its availability there is "Pre-pipeline".

GitHub's [webhook events and payloads](https://docs.github.com/en/webhooks/webhook-events-and-payloads) states, read 2026-11-10, that `repository` is "The repository on GitHub where the event occurred. Webhook payloads contain the repository property when the event occurs from activity in a repository." The page as read that day does not list that object's fields. GitHub's REST API answers them for a repository: on 2026-11-10, `gh api repos/Costroid/costroid` returned `"visibility": "public"` and `"private": false`, and a private repository returned `"visibility": "private"` and `"private": true`. The event's `repository` is read the same way; Costroid reads `visibility` first and falls back to `private`.
