# Add up your past agent sessions

`costroid sessions` says what your own Claude Code and Codex sessions on this machine cost at list prices, by week, by model and by branch. It needs no repository, no setup and no key:

```sh
costroid sessions
```

It reads the last eight weeks, the running one included:

```text
USD 0.1097 at list prices: 4 sessions of Claude Code and Codex on this machine,
from 2026-10-26 to 2026-12-15 (Europe/Istanbul).

This is what the tokens cost by the API. Whether a subscription covered them,
costroid does not know: if one did, say so with --plan.

Week                      Sessions  Requests  At list prices
2026-11-23 to 2026-11-29  1         1         USD 0.032
2026-11-30 to 2026-12-06  2         6         USD 0.0687
2026-12-07 to 2026-12-13  2         2         USD 0.009
2026-12-14 to 2026-12-15  0         0         USD 0.00

Model             Sessions  Requests  At list prices
claude-opus-5-6   2         3         USD 0.0764
gpt-5.6-sol       1         2         USD 0.014
claude-haiku-5-5  1         2         USD 0.012
gpt-6.1-sol       1         1         USD 0.005
gpt-5.6-luna      1         1         USD 0.0023

Branch                Sessions  Requests  At list prices
feature in ~/widgets  1         3         USD 0.0524
main in ~/widgets     2         2         USD 0.037
~/notes               1         3         USD 0.0163
fork in ~/widgets     1         1         USD 0.004

In no amount, because the catalog states no price for the model itself:

Model          Requests  Tokens  Why
claude-next-9  1         770     no price

The prices are those of catalog 0.4.9, for the day of each request.

Claude Code deletes a session's files 30 days after its last use, so sessions
last used before 2026-11-16 may be missing here. cleanupPeriodDays in its
settings keeps them longer.
```

The amounts of each table come to the whole. Where there are more than six branches, the table names the five dearest and puts the rest on one row. `--by` prints one table with every row:

```sh
costroid sessions --by branch
costroid sessions --by repository --since 2026-12-01 --until 2026-12-14
```

`--by` takes `week`, `model`, `branch` or `repository`. `--since` and `--until` take a day, and both days are read.

## What the amount is

It is the list price of the tokens, at the price that held on the day of each request. It is what the same work costs by the API, which is what a CI run pays with an API key. Each session comes to the amount [`costroid receipt --last`](receipt.md#the-cost-of-your-last-session) gives for it.

A Claude subscription or a ChatGPT plan bills its own price in place of this amount. `costroid sessions` does not know whether one covered your sessions, so say it yourself:

```sh
costroid sessions --plan
costroid sessions --plan-for claude-code
```

The first says that a plan covered every session, the second that it covered those of Claude Code. The heading then says so, and the amount stays: it is what the same tokens cost by the API. To say it for every call on the machine, set `COSTROID_SESSIONS_PLAN` to `all`, `claude-code` or `codex` in your shell.

## How a session is split

Each request counts once, by itself:

- **Week.** A week runs from Monday to Sunday in the machine's time zone, which the heading names. A session over a week's end is in both weeks, each with the requests made in it. The table opens with the week of the first request.
- **Model.** A session that used two models is in both rows.
- **Branch.** A request is on the branch Claude Code wrote beside it, so a session that moved to another branch is in both rows. Codex writes the branch once, as the session begins, so all its requests are on that one. The branch `main` of two repositories is two rows. Every worktree of a repository is that repository.
- **Subagents.** Their requests count under the session that started them.
- **Forks and resumed sessions.** A fork's file can open with copies of the first session's requests. A copy is not counted again: the request stays with the session and the branch that made it.

So the column "Sessions" can add up to more than the heading says. The requests and the amounts never do.

## What it leaves out

Each of these is said where it applies, and none is guessed:

- **A model with no price.** The catalog states no price for it under its own name, or the price has ended. It is named with its requests and tokens, and is in no amount. `costroid receipt` prices the same model at a [fallback price](catalog.md#the-fallback-tier) and warns, so here the two differ.
- **A file it cannot read.** The session is left out whole, because that line can hold a cost. A warning counts the files and names them.
- **What Claude Code deleted.** It deletes a session's files 30 days after its last use, unless `cleanupPeriodDays` in its settings says otherwise. Where the days you ask for reach further back, the output says from which day on nothing can be missing. It reads the setting in your own `settings.json` alone, and not one of a project or of your organization. Codex keeps its files.
- **Answers that name no request.** Behind a gateway that does not pass Anthropic's `request-id` header on, Claude Code writes nothing to tell one request from another. They are counted in a warning.
- **Other machines.** Sessions on another computer, in a container or in the browser leave no file here.

## What it reads

It reads Claude Code's files under `CLAUDE_CONFIG_DIR` or `~/.claude`, and Codex's under `CODEX_HOME` or `~/.codex`, with the sessions that `codex archive` put away. Of each line it takes the token counts, the model with its service tier and region, the time, the ids, the working directory and the branch. It takes no prompt, no answer, nothing a tool read or wrote, and no contents of a file. It opens no connection, writes no file, and refuses to run in a CI job.

A file last written before the first day is not opened. On 2026-12-29, 2,000 sessions of 5 GB, all of them in the eight weeks, took 17 seconds on a Linux machine with 4 processors, with the files in memory already. Fewer days take less time.

A branch or a directory can name a customer or a plan. The tables show them to you. Look at what you paste.

## Read it from a script

`--json` prints one object, `costroid.sessions/0.1`. It names no branch, no directory and no file unless `--names` asks for them. With `--by`, it holds that breakdown alone.

```sh
costroid sessions --by week --json
```

```json
{
  "schema": "costroid.sessions/0.1",
  "currency": "USD",
  "cost_basis": "list-equivalent",
  "catalog": "0.4.9",
  "time_zone": "Europe/Istanbul",
  "since": "2026-10-26",
  "until": "2026-12-15",
  "agents": [
    {
      "agent": "claude-code",
      "covered_by_plan": null,
      "list_cost": "0.0884",
      "sessions": 2,
      "requests": 5
    },
    {
      "agent": "codex",
      "covered_by_plan": null,
      "list_cost": "0.0213",
      "sessions": 2,
      "requests": 4
    }
  ],
  "list_cost": "0.1097",
  "sessions": 4,
  "requests": 9,
  "weeks": [
    {
      "from": "2026-11-23",
      "to": "2026-11-29",
      "list_cost": "0.032",
      "sessions": 1,
      "requests": 1
    },
    {
      "from": "2026-11-30",
      "to": "2026-12-06",
      "list_cost": "0.0687",
      "sessions": 2,
      "requests": 6
    },
    {
      "from": "2026-12-07",
      "to": "2026-12-13",
      "list_cost": "0.009",
      "sessions": 2,
      "requests": 2
    },
    {
      "from": "2026-12-14",
      "to": "2026-12-15",
      "list_cost": "0",
      "sessions": 0,
      "requests": 0
    }
  ],
  "unpriced": [
    {
      "model": "claude-next-9",
      "price_ended_on": null,
      "nearest_priced_model": null,
      "requests": 1,
      "tokens": {
        "input_uncached": "700",
        "cache_read": "40",
        "cache_write_5m": "0",
        "cache_write_30m": "0",
        "cache_write_1h": "0",
        "output": "30"
      }
    }
  ],
  "left_out": {
    "unread_files": 1,
    "requests_without_time": 0,
    "answers_without_request_id": 0,
    "sessions_with_unseen_reviews": 0,
    "web_searches_without_price": 0
  },
  "claude_code_cleaning": {
    "days": 30,
    "missing_before": "2026-11-16"
  }
}
```

- Amounts are exact, as decimal text. Token counts are text too.
- `covered_by_plan` is `true` where you said so with `--plan`, and else `null`.
- `unpriced` holds each model with no price, its tokens by class and why: `price_ended_on`, or `nearest_priced_model` where an earlier version has a price.
- `left_out` counts what is in no amount. With `--names`, `unread_paths` names the files.
- `claude_code_cleaning` is `null` where Claude Code still keeps every session of those days.
- With `--names`, a row of `branches` and `repositories` holds `repository` or `directory`, and `branch` where a file stated one.

[`docs/output.md`](output.md#--json) says how the object can change in a later release, and its JSON Schema is [`sessions.schema.json`](../cmd/costroid/testdata/objects/sessions.schema.json).
