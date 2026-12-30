# How each agent is read

What holds a run of each agent to its budget, what its stream states, and which versions were recorded. The fixtures sit beside each adapter under `testdata/<agent version>/`, and every figure below is asserted by a test.

## What the budget means

| Agent       | Grade              | What holds the run to the budget                                                                                                                            |
| ----------- | ------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Claude Code | `gateway-precheck` | Through a LiteLLM gateway on a key made for the run: the gateway checks the key's budget before each request. The requests in flight can pass it by the bound each row states. [`gateway.md`](gateway.md) has the design. |
| Claude Code | `agent-flag`       | Costroid passes `--max-budget-usd`. Claude Code checks its own estimate between requests, so the request that crosses the cap still runs and is still paid. |
| Codex       | `gateway-precheck` | Through the same gateway: Costroid gives Codex the gateway's address and provider on its command line, which override its configuration files. [`gateway.md`](gateway.md) has the design. |
| Codex       | `wrapper-watchdog` | Costroid reads Codex's rollout file during the turn, prices each request as it settles and stops the process at the cap. Requests in flight can pass it.    |
| Codex       | `none`             | The rollout file could not be read: `--ephemeral`, a file whose shape the reader does not know, or a file that contradicts the stream. Nothing stops the run.  |
| Copilot CLI | `wrapper-watchdog` | Costroid names a new session with `--session-id`, reads that session's file during the run, prices each request as its usage record lands and stops the process at the cap. Requests in flight can pass it. |
| Copilot CLI | `none`             | The session file did not appear during the run, a line of it could not be read, or Copilot CLI ran another session than the one named. Nothing stops the run. A request on a model no sheet prices also reads `none`: the watch could not count it. |
| OpenCode    | `wrapper-watchdog` | Costroid reads each `step_finish` line OpenCode prints, prices the run after each step and stops the process at the cap, between steps. The step that crosses the cap is paid in full. A run that called OpenCode's `task` tool reads `none`. [OpenCode](#opencode) has the recorded stop. |

A recorded run with a 0.001 USD cap stopped mid-turn at 0.0283136 USD, 65 milliseconds after its first request settled. The tool the agent had started kept running, because Codex gives tools their own process group. A `none` run says why on every row. The recorded runs behind this table are below.

## Recorded runs

| Fixture                      | Version                  | Command shape                                                     | Model              |
| ---------------------------- | ------------------------ | ----------------------------------------------------------------- | ------------------ |
| `claudecode/.../one-request` | Claude Code 2.1.316      | `claude -p`, no tools                                             | `claude-haiku-5-5` |
| `claudecode/.../subagent`    | Claude Code 2.1.316      | `claude -p`, one subagent, partial messages, OTLP to a local sink | `claude-haiku-5-5` |
| `claudecode/.../budget-stop` | Claude Code 2.1.316      | `claude -p --max-budget-usd 0.0001`                               | `claude-haiku-5-5` |
| `codex/.../exec`             | Codex 0.164.0-alpha.11.1 | `codex exec --json`, one shell command, OTLP to a local sink      | `gpt-5.6-sol`      |
| `codex/.../resume`           | Codex 0.164.0-alpha.11.1 | `codex exec resume --json` on the thread above                    | `gpt-5.6-sol`      |
| `codex/.../stopped`          | Codex 0.164.0-alpha.11.1 | `costroid run --budget-usd 0.001 -- codex exec`, one shell tool   | `gpt-5.6-sol`      |

All six ran on a subscription, so their rows are `list_equivalent`. Two one-word Codex prompts through the built binary were smoke tests and left no fixture. The later one reported 14065 input tokens on both the stream and the rollout file, and kept `wrapper-watchdog`.

Fixtures are cut to an allowlist of keys. Prompts, tool output, paths, user and account ids, and rate-limit data are gone, and session, thread, request and message ids are replaced by synthetic ones. Each adapter has a test that scans its `testdata/` for those patterns. The next section says how a new recording is made.

## Recording a fixture

`scripts/record` turns a run into a fixture, and `make fixture` places one. Neither is part of the `costroid` binary.

On a developer's machine, `local` runs the agent and keeps only what the scrub leaves:

```
go run ./scripts/record local --agent claude-code --scenario NAME --out DIR \
  -- claude -p "PROMPT" --output-format stream-json --verbose
```

It takes the session id from the stream's `system/init` line, then copies that session's file and its `subagents/` from `CLAUDE_CONFIG_DIR`, or `~/.claude` without it. No other session in that directory is opened. With `--agent codex` and `codex exec --json`, it reads the thread from `thread.started` and copies that thread's rollout file from `CODEX_HOME`, or `~/.codex`, with the rollout files of its subagents written since the run began. The raw copy is removed when the command ends.

The scrub keeps the keys the recordings of November 1, 2026 hold, and the few an adapter reads that those runs did not write: `cwd`, Codex's `thread_source` and `session_id`, and Claude Code's `error`. A count under a `usage` object is kept even when the list does not name it. Every other key is dropped, and the scrub prints the dropped key's path, never its value. A working directory reads `/work`, an agent's own text `@content` and a prompt `@prompt`. Session, thread, request, message, tool-use, response and turn ids take the synthetic forms the fixtures already use, and one raw id takes one synthetic id in every file of the run.

`go run ./scripts/record verify DIR` exits 1 and names each problem: a key outside the allowlist, an id in no synthetic form, `sk-ant-`, `sk-`, `ghp_`, `ghs_`, `github_pat_`, `/home/`, `/Users/`, `/runner/work/`, `/tmp/`, or the text of a `--prompt-file`. It prints `ok` otherwise. `TestRecordingsHoldNoContent` runs it on every recording under a `testdata/` directory: each directory a `manifest.json` marks, and each one laid out as `testdata/<agent version>/<scenario>/` from before manifests. Fixtures written by hand sit under `synthetic/` or `not-recorded/`, and it skips them.

Runs on an API key are recorded by a workflow that is dispatched by hand, never by a pull request. It runs one scenario, scrubs and verifies its files on the runner, and uploads only the scrubbed directory, kept 3 days. The raw files never leave the runner.

```
make fixture RUN=<workflow run id> SCENARIO=<scenario>
```

downloads that artifact with `gh`, verifies it again and places it under `internal/adapter/<adapter>/testdata/<agent version>/<scenario>/`, with a `manifest.json` and a README that states the run, the date, the versions and the run's own total. A scenario already placed is refused. To record it again, remove it in its own commit first.

## Claude Code

| Canonical class         | Session file field                               | Result `modelUsage` field             |
| ----------------------- | ------------------------------------------------ | ------------------------------------- |
| `input_uncached`        | `usage.input_tokens`                             | `inputTokens`                         |
| `cache_read`            | `usage.cache_read_input_tokens`                  | `cacheReadInputTokens`                |
| `cache_write_5m`        | `usage.cache_creation.ephemeral_5m_input_tokens` | `cacheCreationEphemeral5mInputTokens` |
| `cache_write_1h`        | `usage.cache_creation.ephemeral_1h_input_tokens` | `cacheCreationEphemeral1hInputTokens` |
| `output`                | `usage.output_tokens`                            | `outputTokens`                        |
| `reasoning_output`      | `usage.output_tokens_details.thinking_tokens`    | `thinkingTokens`                      |
| `cached_input_reported` | `usage.cache_read_input_tokens`                  | `cacheReadInputTokens`                |

Input excludes cache reads and cache writes. Output includes thinking, and `reasoning_output` is never added to it.

Fast mode costs more for each token. Claude Code writes the speed each request was served at, and each request is priced at that speed. Where the session files are not kept and the result alone states a model that ran at both speeds, its tokens are priced at the fast price, and the row says so. Microsoft Foundry names a model in fast mode with an ending, as in `claude-opus-5-5-fast`. Costroid prices that name as the model at its fast price, and the row names both.

Anthropic charges for each web search its own tool runs, beside the tokens ([pricing](https://platform.claude.com/docs/en/about-claude/pricing.md), retrieved 2026-12-21), and no token count holds that charge. A response states its searches in `usage.server_tool_use.web_search_requests`, and the result in `modelUsage.<model>.webSearchRequests`. The result's count stands where it is the larger. The request's searches are one row more, at the price of the catalog's fee row, as [Web searches](bases.md#web-searches) says. A web fetch has no charge of its own, and is not counted.

Rows come from the session files, `<config>/projects/*/<session>.jsonl` and `<session>/subagents/*.jsonl`, and from any [nested session](#nested-sessions) beside them. A response's content blocks are separate lines sharing a `requestId`, and they count once. Claude Code reads that id from the response's `request-id` header. Behind a gateway that does not pass the header on, the lines state none, and the `requestRef` of Claude Code's own `api-request` line names the request. A line with neither takes the message's id. An answer that no id tells from another is not counted from the files, and the run says so unless its result counts it. The adapter uses the files when their billed classes equal the last result's `modelUsage`, per model.

One kind of model is left out of that comparison: a model the result counts that no session file line and no assistant message on the stream names. Claude Code makes such a request outside the conversation, and writes it nowhere but the result's totals. Its rows take the result's total for that model, at run grain, marked `agent_stream`, or `execution_file` from an execution file, with the note `a request outside the conversation`. The other models' rows stay per request.

A request outside the conversation can also run on the conversation's own model. It reads and writes no cache, so the result then counts more uncached input than the files, at least as much output, and the same cache reads and writes. The files still stand when they are complete: every `api-request` line has a response that names it in `requestRef`, and no file ends inside a line. What the result counts beyond the files is one set of rows for that model, at run grain, with the note `requests outside the conversation`. The two recorded Agent SDK runs show it: 1200 input tokens beside the files' 4, on `claude-haiku-5-5`, the conversation's model. Any other difference means the files are not used: the adapter writes one set of rows per model, marked `agent_stream`, with a warning.

A set of rows at run grain sums a model's requests, so its whole input is a sum. Within the lowest context tier, every request is in that tier, and the rows say so. Past it, the sum says nothing about any one request, and it never selects a tier on its own. Claude Code's own figure for the model does: the result's `costUSD`, the model's tokens at the prices of the tier its requests were billed in. The rows are priced at the lowest tier and at the tier the sum would select, and the tier whose figure equals `costUSD` to one part in 10^9 prices the rows. Claude Code adds in binary64, and every recorded `costUSD` equals the pinned catalog's exact figure to 1.6 parts in 10^16. When neither figure matches, or the result states none, the lowest tier prices the rows, and they say the tier is unknown and the figure may read low. A test holds the shape of a `claude-code-action` run of `claude-haiku-5-5`: 8 requests, 143642 input tokens in all, none past 100000, and a `costUSD` of 0.008837335 USD. Its rows come to that figure; priced above 100000 tokens, they would read 0.044186675 USD.

Five `claude-code-action` runs on an API key, on 2026-11-04, each warned that the session files disagreed with the result. The three whose result was read counted `claude-haiku-5-5` at 1219 input and 18 output tokens, beside the `claude-opus-5-5` the workflow ran, and no message on the recorded stream named `claude-haiku-5-5`. The three `costroid run` runs of `claude -p --bare` that day read with no warning. A run recorded on 2026-11-07 kept the runner's session files, and they hold no line for the side request, which confirms the reading. Read with the rule above, that recording comes to 0.0391529 USD, the run's own `total_cost_usd`, with no warning. It is under `testdata/2.1.316/action-session/`.

What the runs showed:

- The last result's `modelUsage` is the run total, subagents included. The subagent run ended on 8 input, 15605 cache read, 3495 five-minute writes, 4450 one-hour writes, 272 output and 121 thinking tokens. The rows sum to the same figures.
- A run can emit two results. A background subagent woke the main thread, and the second result followed. `usage` covers only that last turn, and `modelUsage` is cumulative, so adding results double counts.
- On `error_max_budget_usd`, `usage` is zero in every field, and `modelUsage` still holds the spend.
- The output count on a stream assistant message is a placeholder: 16 on the wire, 84 final. The session file holds the final figure.
- A cap of 0.0001 USD ended at 0.0007324 USD. The check runs after a request, so the first request always completes. The agent then exited 1 with the tool call unexecuted.
- The subagent's writes were five-minute and the main thread's were one-hour, on one subscription. The lifetime is per request, so the rule that assigns an [unreported lifetime](#a-cache-write-with-no-lifetime) is a last resort. `costroid/assumed_ttl` sits on the class that took those tokens.
- The pinned catalog equals Claude Code's own `total_cost_usd` on all three runs: 0.00060589, 0.001619725 and 0.0007324 USD. The rows never read that field.

Under `costroid run --gateway`, `SubAccountId` is the id of the key made for the run, the SHA-256 that LiteLLM's spend logs carry, and never a credential the caller states. A gateway run reads `none` when the key lacks a budget at or under the run's, an expiry, a parallel-request limit, a largest request or this run's id, when the gateway's store did not answer before, during or after the run, or when its rows, priced at the catalog, passed the key's budget by more than the bound they state. The e2e journey `TestAGatewayKeyHoldsTheRunToItsBudgetAndIsGoneAfterTheJob` runs it against LiteLLM v1.108.1 and a mock upstream: the gateway refuses a key at USD 0.01 before the run passes it by more than the bound, no refused request reaches the upstream, the key is gone after the job, and a run whose gateway store was stopped reads `none`.

A Claude Code `session.id` joins a row and never earns `exact`. Anthropic's usage `session_id` is a Managed Agents id, null outside a managed session ([usage analytics](https://platform.claude.com/docs/en/api/beta/organization/analytics/usage.md), retrieved 2026-11-01), so it cannot filter Anthropic's report. `exact` rests on the credential in `SubAccountId`.

`apiKeySource` was `none` on these runs. Costroid reads `none`, an absent value and any unknown value as a subscription. A recorded `claude -p` run on an API key, Claude Code 2.1.319, reads `ANTHROPIC_API_KEY`.

### A subscription on the comment

That rule sets the basis and no more. The comment also says when a run proves it signed in on a Claude subscription. Beside that run's figure it prints `subscription: list-equivalent, no provider report to reconcile`. A subscription bills no tokens, so no provider usage report can reconcile the figure. The figure, its basis and every total stay as they are.

A run proves it when two facts hold together: its `init` message states `apiKeySource` `none`, and the run holds a message of type `rate_limit_event`. Its rows then carry the same words as a note in `ChargeDescription`, and the comment prints the line beside a figure only when every row of that figure carries the note. The machine block does not name it.

Nothing else marks a run:

- `apiKeySource` `none` alone. The recordings of November 1, 2026 state it and hold no `rate_limit_event`, so they stay unmarked.
- A `rate_limit_event` on a run whose `apiKeySource` names a key, is absent or is any other value.
- A run on a gateway's key, which the gateway bills per token.
- The model, the figure or the workflow's inputs. `costroid lint` notes a `claude_code_oauth_token` in a workflow, but the comment reads only the run.
- A nested session. Its file states neither fact.

The recording is `testdata/2.1.316/action-subscription/`: `claude-code-action` v1.0.248 on Claude Code 2.1.316, workflow run 42999335843 on 2026-11-11, signed in with `claude_code_oauth_token` and no API key. Its execution file states `apiKeySource` `none` and holds one `rate_limit_event`, whose body the scrub removed. Its rows come to 0.0302309 USD, list-equivalent. The run's own `total_cost_usd` reads 0.030230900000000005, the same figure in binary64. The three API-key recordings of `claude-code-action`, `action-session`, `action-budget-stop` and `execution-file`, state `ANTHROPIC_API_KEY` and hold no `rate_limit_event`. A test reads every recording and holds each to its mark.

### A cache write with no lifetime

A response usually states how long its cache writes last, and that decides their class. Where it states a total alone, as behind some gateways, the first of these that says something decides, and the row carries `costroid/assumed_ttl`:

1. The lifetime the request asked for. Claude Code writes it on each response in the session file, as `promptCacheRequested`, since 2.1.318.
2. `FORCE_PROMPT_CACHING_5M`, five minutes for every request.
3. `CLAUDE_CODE_PROMPT_CACHE_TTL` for the main conversation, and `CLAUDE_CODE_SUBAGENT_PROMPT_CACHE_TTL` for a subagent.
4. The settings `promptCacheTtl` and `subagentPromptCacheTtl`, for the same two.
5. `ENABLE_PROMPT_CACHING_1H`, an hour for every request.
6. Claude Code's default: an hour for the main conversation on a subscription, and five minutes for a subagent, on an API key and on the key of a run's gateway.

Steps 2 to 6 are [Claude Code's own order](https://code.claude.com/docs/en/prompt-caching#choose-the-ttl-yourself), retrieved 2026-12-29. They matter for an older session file, and for a run whose result alone was read. The result does not part a subagent's writes from the conversation's, so there every write takes the conversation's lifetime.

Costroid reads the variables from its own environment, which the agent inherits, and from the `env` of the settings files, which replaces them. It reads the files as Claude Code ranks them: the command's `--settings`, then `.claude/settings.local.json` and `.claude/settings.json` in the run's directory, then `settings.json` in the config directory. `--setting-sources` and `--restricted` leave files out as they do for Claude Code. On 2026-12-29, Claude Code 2.1.358 ran against a local server that kept what each request asked for, in 48 setups of these variables, files and options. A test holds the reading to all of them.

Three things only the session file shows: an organization's managed settings, a `cacheTtl` in a subagent's own file, and settings an Agent SDK program passes in its code.

`costroid receipt` and `costroid sessions` read sessions of the past, whose environment is gone. They take step 1, then the default of a subscription.

### Nested sessions

A hook or a plugin can start its own `claude -p`. That process writes its own session file under its own session id, and the run's result does not hold its spend. Costroid counts such a session when every rule holds:

- It sits in a project directory under `<config>/projects/`, the tree that holds the run's own session file.
- No line names the run's session id, and no line is a subagent's. Those files are the run's own record.
- Its first and last events fall inside the run's window.
- Outside CI, it also sits beside the main session file, in the run's project directory `<config>/projects/<directory>/`, and the first working directory it states, `cwd`, is the run's. The run's comes from the stream's `init` line, then from the main session file. A developer's machine runs unrelated sessions, and these two rules keep them out.

Inside CI, which Costroid reads from `GITHUB_ACTIONS` or `GITLAB_CI` set to `true`, the runner hosts one job. There a session in any project directory counts, whatever its `cwd`. That covers a plugin that starts its side calls in a temporary directory, because Claude Code files such a session under that directory's project directory.

Under `costroid run`, the window opens when Costroid starts the agent, rounded down to the millisecond the session files date their lines by, and closes when the agent exits. For an execution file, it opens at the earlier of the first message and the file's save time less the result's `duration_ms`, and closes at the later of the last message and the save time.

A counted session's rows carry its own `costroid/session_id`, `costroid/cost_source` `agent_session_file`, and the note `nested session: started and ended inside this run` in `ChargeDescription`. Its own subagents count with it. A request id the run already holds counts once. Its file does not state how it bills, and a process a hook starts inherits the run's environment, so its rows take the run's basis: `measured` when the run's `apiKeySource` names a key, `list_equivalent` otherwise. Nothing checks them against a result object: the nested process's result went to whatever started it.

A session that started inside the window and then wrote after the agent exited is not counted, and a warning names it. Outside CI, so is one that states another working directory. If the run states no working directory, no nested session is counted outside CI.

What Costroid cannot see:

- Outside CI, a nested process that runs in another working directory. It writes to another project directory.
- A process that writes no session file.
- A process that outlives the agent, such as a detached job started by a `SessionEnd` hook.
- A process that runs under another `CLAUDE_CONFIG_DIR`.
- Which of two agents started the other. Two agents run at once look like a run and its nested session, so a run that started before the other and ended after it would count the other's spend a second time. `costroid run` holds a lock, `costroid-run.lock` in the config directory, for as long as the agent runs. A second `costroid run` of Claude Code in that directory is refused before its agent starts, with the reason `concurrent_run`, and writes no rows. A `claude` started without Costroid takes no lock, so it still reads as a nested session.

`costroid receipt` reads the same session files on a developer's machine, with the same reader, and also the `gitBranch` each line records, to count a branch's requests. No recording holds `gitBranch`: the recordings name each branch as a synthetic `fixture/branch-<n>`, and the tests plant the branch on copies of the recordings. Claude Code 2.1.358 wrote it on each user, assistant and system line on 2026-12-25. What it holds on a detached head or in a subagent's file is unverified. [`docs/receipt.md`](receipt.md) says what the command reads.

No recorded run holds a nested session. The tests use `testdata/not-recorded/nested/`, written in the line shapes of the `subagent` recording. The recordings cut `cwd` because it holds a path. Claude Code 2.1.318 wrote `cwd` on its user, assistant and system lines on 2026-11-04. Claude Code 2.1.358 wrote it on the stream's `init` line too, on 2026-12-25 ([below](#newer-versions)).

## Codex

Costroid reads two sources. The rollout file gives per-request rows and the budget stop. The stream checks the file, and it is the record when the file cannot be read.

The rollout file is `<codex home>/sessions/<year>/<month>/<day>/rollout-<local time>-<thread>.jsonl`. Its format is undocumented, so the reader is written from recorded runs, of 0.164.0-alpha.11.1 and 0.167.0. The version comes from the file's `session_meta` line. A file of another version is read by the same rules, and a warning says that the version is not a recorded one.

| Canonical class         | Rollout usage field and `turn.completed.usage` field                                                        |
| ----------------------- | ----------------------------------------------------------------------------------------------------------- |
| `input_uncached`        | `input_tokens` − `cached_input_tokens` − `cache_write_input_tokens`                                         |
| `cache_read`            | `cached_input_tokens`                                                                                       |
| `cache_write_30m`       | `cache_write_input_tokens`, with the tag `costroid/assumed_ttl`. Absent reads as zero, and no run wrote one |
| `output`                | `output_tokens`                                                                                             |
| `reasoning_output`      | `reasoning_output_tokens`                                                                                   |
| `cached_input_reported` | `cached_input_tokens`                                                                                       |

Codex reports one write total with no lifetime. 30 minutes is OpenAI's default ([prompt caching](https://developers.openai.com/api/docs/guides/prompt-caching), retrieved 2026-11-01), and Codex drops `cache_write_tokens_details` ([`responses.rs`](https://github.com/openai/codex/blob/67f0994b532b8740f14b5b738af7b7b2a915b1d6/codex-rs/codex-api/src/sse/responses.rs), retrieved 2026-11-01), so a 12-hour share cannot be seen. Every write lands in `cache_write_30m` at that class's price, and the row carries `costroid/assumed_ttl: 30m`. The tokens never move to another class.

A request settles on the first of two lines. `token_usage_record` carries `usage`, `thread_token_usage` and `response_id`. `token_count` carries `last_token_usage` and `total_token_usage`. Both state the same running total, so a total that has not moved is not a new request, and a total that moved by anything but the request's own usage stops the reading.

Rows from the file are one per request. Their id is `response_id`, or `<thread>:request:<n>` when only a `token_count` was seen. Their context tier comes from that request's `input_tokens`, their model from the request's own `token_usage_record`, which Codex 0.180.0 writes it in, or else from the last `turn_context`, and their `costroid/cost_source` is `agent_session_file`.

The grade is decided when the run ends:

| What happened                                          | Grade              | Rows                                 |
| ------------------------------------------------------ | ------------------ | ------------------------------------ |
| The file was read, and its total equals the stream's   | `wrapper-watchdog` | One per request                      |
| The file was read, and the run ended inside a turn     | `wrapper-watchdog` | One per request, with a warning      |
| `--ephemeral`, which the help says persists no session | `none`             | One per turn, stream                 |
| No file appeared for the thread                        | `none`             | One per turn, stream                 |
| The file names a version with no fixture, and passes   | `wrapper-watchdog` | One per request, with a warning      |
| The file names no version                              | `none`             | One per turn, stream                 |
| The file contradicts itself or the stream              | `none`             | One per turn, stream, if it reported |

A `none` run is never stopped, and every row says why. Its id is `<thread>:turn:<n>`.

The basis follows the key Codex runs on. Under `costroid run`, rows read `measured` when `CODEX_API_KEY` is set and `list_equivalent` otherwise. Codex refused a key given only as `OPENAI_API_KEY` in a recorded run (GitHub Actions run 42379804344, scenario `codex-openai-key`), and the action's `run` stage passes a key it finds under that name to Codex as `CODEX_API_KEY`. `costroid ingest-run --codex-home` reads a run of `openai/codex-action`, which takes only an API key, its `openai-api-key` input, so those rows read `measured`.

Codex can ask OpenAI for a service tier: `--service-tier`, or `service_tier` in `config.toml`, in a profile or in a `-c` override. OpenAI charges each tier at its own price. The rollout file's `thread_settings_applied` line states the tier the thread asks for, and each request is priced at the last one stated before it. Without that line, the tier comes from the command and the config files. `priority`, OpenAI's name for the tier, is the sheet's `fast`. Three things follow:

- Neither the file nor the stream states the tier that served a request. OpenAI can serve one at another tier, so the row says that the tier is the one the run asked for.
- Codex leaves out a tier that it does not know for the model, and says so on its stream. Those requests are priced at the standard tier.
- A tier that the sheet has no price for on the model is priced at the standard tier, and the row says so.

Codex can also say that another model answered in place of the one asked for (`model rerouted`). Its file keeps the name asked for, so the rows price that one, and a warning names both.

A profile is a table of `config.toml`, or a file of its own beside it, `<name>.config.toml`, which `--profile` names.

OpenAI charges for each web search its own tool runs, beside the tokens. The rollout file holds one `web_search_call` item for each, and the stream one `web_search` item. The searches of the request, or of the turn, are one row more, at the price of the catalog's fee row, as [Web searches](bases.md#web-searches) says. A call whose action is `open_page` or `find_in_page` opens a page and is not counted as a search. The item's shape is the one Codex 0.164.0 and 0.167.0 declare ([`models.rs`](https://github.com/openai/codex/blob/rust-v0.167.0/codex-rs/protocol/src/models.rs), read 2026-12-23). No recorded run holds one.

A turn row's input is the turn's whole input, a sum over its requests, which no request in the turn can pass. At or below the sheet's boundary, 272000 input tokens on the pinned OpenAI sheet, every request in the turn is in the lowest tier, so that tier is each request's own. Above it, the stream cannot say whether any one request passed the boundary, and a sum never selects the tier above: the lowest tier prices the turn, and the row says its context tier is unknown and the figure may read low. A request row from the rollout file takes the tier of its own input, so a request past the boundary is priced above it. The boundary is read from the sheet, never from the code.

What the runs showed:

- `turn.completed.usage` is the thread's running total. The resumed turn reported 52174 input tokens, which is 33907 from the first run plus its own 18267. `costroid run` refuses `codex exec resume` for that reason, and `codex exec fork`, whose first total is the thread's it was made from. Where `--codex-home` or a program holds a forked thread, only its own requests are counted.
- One `codex exec` prompt is one turn. The first run made two model requests, 16888 and 17019 input tokens, and `turn.completed` arrived once, last. The stream cannot stop a one-prompt run partway, which is why the watchdog reads the file.
- `token_count` waits for tools. In the `stopped` recording, a 20-second `sleep` was running when the `token_usage_record` of its request landed, and no `token_count` was written. Watching `token_count` alone would have stopped that run 20 seconds later.
- The stopped run ended 65 milliseconds after that record, at 0.0283136 USD, under a 0.001 USD cap. The first request always completes, because usage is reported after it.
- A stop can leave a request uncounted. If a model request is in flight, Codex is killed before it reports usage, so its tokens reach no row. The rollout file shows when a request left: at `task_started`, and at each `function_call_output` or `custom_tool_call_output`, the tool result Codex sends as the next request. A run that ended inside a turn says how many requests were in flight and when the last left, or that the files show none. In the `stopped` recording a tool was running, so none was.
- A stop does not reach a running tool. Codex starts tool commands in their own process group, so the `sleep` outlived the agent and ended on its own. A tool spends no model tokens, and it can still change files.
- A Codex subagent thread writes its own rollout file. On 2026-11-04, the rollout files Codex 0.147.0-alpha.6.5 had left on one machine held 7 subagent threads. Each `session_meta` line carried `thread_source` `subagent` and a `session_id` naming the parent thread, and each file held its own usage lines. Costroid reads every rollout file whose `session_meta` names the run's thread, or one of its subagent threads, that way. Each subagent request is one row, under its own `response_id`, at its own model, and it counts toward the cap. No recorded run had a subagent, so the fixture under `testdata/not-recorded/subagent/` is written. On Codex 0.180.0 the stream's total leaves a subagent's spend out ([below](#newer-versions)). The file reading stands when the stream's total equals the run's own file or that file plus its subagents'.
- With `approvals_reviewer` set to `auto_review`, or with `--approve-for-me`, Codex asks a model to answer each approval request, in a thread of its own. Its requests are in no total of the stream. Its rollout file's `thread_source` is `guardian_review`, its `session_id` names the run's thread, and Costroid reads it as it reads a subagent's. A review that starts while another runs gets a thread that writes no file. Codex 0.180.0 names every review's response, model and usage in the file of the thread that asked, in a `raw_response_completed` event, and Costroid takes from there the reviews no file holds. Codex 0.164.0 writes no such event, so a run whose reviewer worked says that a review beside another is not counted. On an API key, the reviewer of 0.164.0 ran on `gpt-5.6-luna` and that of 0.180.0 on the run's own model. Signed in with ChatGPT, 0.164.0 asks for `codex-auto-review`, which OpenAI's price list does not name, so [it is priced as `gpt-5.6-luna`](catalog.md#the-fallback-tier). The fixture under `testdata/not-recorded/reviews/` is Codex 0.180.0's own files from a run against a local server.
- A separate `codex exec` that a plugin or a tool command starts has the shape of a Claude Code nested session: its own thread and its own rollout file, which Costroid does not read. Under `--ephemeral` it writes no rollout file, so no file can show it. Costroid counts no nested Codex session.
- The stream names no model and no request id. Without a rollout file, the model comes from `-m`, `--model`, `-c model=` or the top-level `model` key of `config.toml`, and otherwise reads `unknown` and prices at the fallback tier.
- A `codex.sse_event` reported a `response.completed` of 2 input tokens before the first turn, from startup. It is in neither the turn total nor the rollout file.

## Copilot CLI

Copilot CLI's stream carries no token counts. The `result` line of `copilot -p --output-format json` names the session, and the session's file, `<COPILOT_HOME>/session-state/<session>/events.jsonl`, holds one `session.usage_record` per model request and one `session.shutdown` with each model's totals. `COPILOT_HOME` defaults to `~/.copilot`. Rows come from the usage records, one per request, with `costroid/cost_source` `agent_session_file`. The reader is pinned to the recorded release, 1.0.103, and a warning names any other. `costroid run` picks it by the command's name, `copilot`, or by `--agent copilot`. `costroid ingest-run` does not read it.

| Canonical class         | `session.usage_record` field                                                                                        |
| ----------------------- | ------------------------------------------------------------------------------------------------------------------- |
| `input_uncached`        | `inputTokens` − `cacheReadTokens` − `cacheWriteTokens`                                                              |
| `cache_read`            | `cacheReadTokens`                                                                                                   |
| `cache_write_5m`        | `cacheWriteTokens` on Anthropic, with `costroid/assumed_ttl`; `cache_write_1h` when `cachePolicyTtlSeconds` is 3600 |
| `cache_write_30m`       | `cacheWriteTokens` on any other model, with `costroid/assumed_ttl`                                                  |
| `output`                | `outputTokens`                                                                                                      |
| `reasoning_output`      | `reasoningTokens`                                                                                                   |
| `cached_input_reported` | `cacheReadTokens`                                                                                                   |

The fields' meanings come from the session event types Copilot ships in `@github/copilot-sdk` 1.0.26, the release whose `copilotCliVersion` is 1.0.103, in `dist/generated/session-events.d.ts` (read 2026-11-09). They declare `session.shutdown` and the `assistant.usage` event, whose fields a usage record carries under `usage`. They declare neither `session.usage_record` itself nor `cachePolicyTtlSeconds`, and they do not say whether `inputTokens` holds the cache. The recording below does.

The usage records' sums for each model must equal that model's `modelMetrics` in `session.shutdown`, field by field, and their number its `requests.count`. Any difference refuses the run with the model and the field, and writes no row. A session file with more than one `session.shutdown` was resumed, and is refused. The plan refuses `--resume`, `--continue`, `--session-id` and `--connect`, and a command without `-p`.

The plan adds `--output-format json` and `--session-id` with a new random UUID. `copilot --help` on 1.0.103 says `--session-id` will "Resume an existing session or task by ID, or set the UUID for a new session". So the run knows the session's file before Copilot CLI writes it, and reads it every 50 milliseconds while the agent runs. The `byok` recording did not pass `--session-id`. The `stop` recording below ran under `costroid run`, which passed it, and the watch stopped that run at the cap. A stop at the cap ended Copilot CLI 1.0.103 before it printed its `result` line or wrote `session.shutdown`. The rows then come from the named session's usage records, unchecked, and a warning says so and that a request in flight reached no row. Copilot CLI 1.0.129 writes an `abort` and its `session.shutdown` when it is stopped. Its totals are checked, and they leave out a request that was in flight, so a warning says when that request was sent. A last line cut short is left unread, with a warning.

Rows read `measured` when every usage record states `isByok` on a provider off the device: `byokKind` is not `local_managed` or `local_user`. A record that does not state `isByok` follows the provider variables: `COPILOT_PROVIDER_BASE_URL` with `COPILOT_PROVIDER_API_KEY`, `COPILOT_PROVIDER_API_KEY_COMMAND` or `COPILOT_PROVIDER_BEARER_TOKEN`. A run with requests on a key and requests GitHub served reads `list_equivalent` with a warning.

A request GitHub served states `isByok` false, or `copilot` as the `kind` of its `provider`; 1.0.129 writes the kind alone. It is priced at GitHub's own list, the catalog's `github-copilot` sheet, reads `list_equivalent`, and its row says so and names GitHub as the provider. GitHub's list has models of many publishers under names of its own, such as `claude-opus-5.6` and `mai-code-1.1-flash`, and its price for a model can differ from the publisher's: on 2026-12-23 `gpt-5.6-sol` was USD 4 for a million input tokens at GitHub and USD 5 at OpenAI. The list states one price for a cache write, whatever its lifetime. Where it states none for a model, as for Gemini, the writes count as uncached input, and the row says so.

A record that names neither GitHub nor a provider, with none of the variables above set, is priced at the list rate of the model's own provider, reads `list_equivalent`, and its row says that Copilot CLI does not say who served it. Copilot CLI 1.0.129 writes such records for a provider of its `providers.json`. A request on your key through a base URL that is no provider's own, such as a company's gateway, is priced at the same rate: 1.0.103 names its provider `other`, and 1.0.129 names none. It reads `measured`, as at the provider's own address. The model's own provider is read from the start of its name: `claude` is Anthropic's; `gpt-`, `chatgpt`, `chat-latest`, `codex`, `o1`, `o3` and `o4` are OpenAI's; `gemini-` is Google's. Google's sheet prices no cache write, so a cache write counts as uncached input there too. A request that GitHub did not serve on a model no sheet prices, or on the user's key through a provider with no sheet, writes no row. A warning names its model, and the run's grade reads `none`, because the watch could not count it.

Copilot states two figures of its own: `totalNanoAiu`, in nano-AI units, and each model's `requests.cost`, which its types call a cost multiplier. Costroid states both as written on a warning line, and `totalNanoAiu` as the run's own figure in nano-AI units, every digit kept, 0 included. The result object carries it as `agent_stated`, `{"unit": "nano-AIU", "quantity": "0", "source": "copilot"}` in [`result/v0.9`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.9), and the check and the comment state it on a line of their own: `Copilot CLI stated 0 nano-AI units for this run, which Costroid never converts to dollars.` It never converts them to dollars and never puts them in a row. On the user's own key both read 0, and every usage record's `aiCreditsStatus` reads `unavailable`, which Copilot's types define as "No AI-credit amount was reported for the observed calls. Numeric zero is not a zero-cost claim." The warning states the 0 and that definition.

A web search that Anthropic or OpenAI runs for Copilot CLI is an item under `serverTools` of the `assistant.message` that follows the request's usage record, by the same types. The request's searches are one row more, as [Web searches](bases.md#web-searches) says. On GitHub's own routing a row of the request notes how many ran and no price: Costroid has read no page that says what GitHub charges for one. No recorded run holds a search.

`codeChanges.filesModified`, in `session.shutdown` and on the `result` line, lists file paths. The reader never reads it, and the scrub drops it.

The grade is `wrapper-watchdog`, or `none` with the reason when the watch could not read the file or a request had no price. It rests on a recorded stop, `testdata/1.0.103/stop/` (GitHub Actions run 42945131550, 2026-11-11): `costroid run --budget-usd 0.001 -- copilot -p` on Costroid at commit `e91e457`, the build of that day, `claude-haiku-5-5` on an Anthropic key. The run made one request, at 0.002566775 USD `measured`, and was stopped at the cap before a second one started. It passed the cap by 0.001566775 USD, because usage is reported only when a request ends, so the request in flight when the cap was crossed was paid in full. The session file holds no `session.shutdown`, and the run warned that its usage records went unchecked. `TestCopilotRecordedStopAtTheCap` replays it. Copilot CLI has no cap in tokens or dollars of its own. Its `--max-ai-credits` caps its own credits, which read 0 on the `byok` run on the user's own key.

What the recorded run showed, `testdata/1.0.103/byok/` (GitHub Actions run 42629874786, 2026-11-09, `claude-haiku-5-5` on an Anthropic key, no GitHub sign-in):

- `inputTokens` holds the request's cache reads and writes. The three requests read 21660 = 4 + 0 + 21656, 21764 = 2 + 21656 + 106 and 21960 = 2 + 21762 + 196, uncached plus read plus written. The session's 65384 input tokens are 8 uncached, 43418 read and 21958 written.
- `--output-format json` printed no `assistant.usage` line. Its `model.call_finished` lines carry no counts, and Copilot's types say one stands for a logical dispatch, not an HTTP request.
- The `result` line was printed 14 milliseconds before `session.shutdown` was written.
- `--deny-tool='shell'` held. The model asked for Copilot CLI's `bash` tool once, and Copilot CLI refused it: the tool's `tool.execution_complete` reads `success` false, with the error code `denied` and the message "Permission to run this tool was denied due to the following rules: `shell`". The request that asked for the tool was still made and still counted. `shell` is the rule's name, as in `copilot --help`'s example `--deny-tool='shell(git push)'`; `bash` is the tool's. The raw run shows this; the fixture keeps no tool event's data.
- The rows come to 0.00329423 USD at list, `measured`.

## OpenCode

`costroid run -- opencode run ...` reads the stream OpenCode prints under `--format json`, which Costroid adds when the command does not. Through `npx` or another launcher, `--agent opencode` names the adapter. Each step is one model request, and OpenCode prints its `step_finish` line when the request ends, with the step's tokens and its own price for them (`packages/opencode/src/session/processor.ts` at [v1.19.4](https://github.com/anomalyco/opencode/tree/v1.19.4), read 2026-11-09).

| Canonical class         | `step_finish` field                                                                                    |
| ----------------------- | ------------------------------------------------------------------------------------------------------ |
| `input_uncached`        | `part.tokens.input`                                                                                    |
| `cache_read`            | `part.tokens.cache.read`                                                                               |
| `cache_write_5m`        | `part.tokens.cache.write` on Anthropic, with the tag `costroid/assumed_ttl`; `cache_write_30m` on OpenAI |
| `output`                | `part.tokens.output` + `part.tokens.reasoning`                                                         |
| `reasoning_output`      | `part.tokens.reasoning`                                                                                |

OpenCode takes the cache reads and writes out of the provider's input, and the reasoning out of its output: "Always subtract cache tokens to get the non-cached input count" (`getUsage` in `packages/opencode/src/session/session.ts` at v1.19.4). It marks Anthropic's cache `{ type: "ephemeral" }` with no lifetime (`packages/opencode/src/provider/transform.ts`), which Anthropic writes for five minutes. A row's id is `<session>:<part id>`, and its context tier comes from the step's input, cache reads and cache writes together.

The stream names no model. The model comes from `--model provider/model`, then from the `model` key of OpenCode's config, read in OpenCode's own order: the global directory, `OPENCODE_CONFIG`, each `opencode.json` and `opencode.jsonc` from the repository's root down, each `.opencode` directory, `OPENCODE_CONFIG_DIR`, then `OPENCODE_CONFIG_CONTENT`. An agent's own model in that config would replace it, so a run whose model came from the config says so. A run with no model, or a model on a provider the catalog does not price, is refused before OpenCode starts. Costroid prices `anthropic` and `openai`.

Rows read `measured` when the provider's key variable is set, `ANTHROPIC_API_KEY` or `OPENAI_API_KEY`, and OpenCode's auth store holds no OAuth login for that provider, which OpenCode would use in the key's place. Otherwise they read `list_equivalent`. The store is `OPENCODE_AUTH_CONTENT` when it holds JSON, and otherwise `auth.json` in OpenCode's data directory, `$XDG_DATA_HOME/opencode` or `~/.local/share/opencode` (`packages/opencode/src/auth/index.ts` at v1.19.4). Costroid reads each entry's `type` and nothing else from it. Before the run, Costroid runs the command's own `opencode --version`, and the rows carry it as `costroid/agent_version`. A command that starts OpenCode through a launcher has no version read.

OpenCode's `part.cost` is its own price for a step, from its own price list. Costroid adds the steps' costs as the agent's own figure for the run, in USD, and never puts it in a row. The result object carries it as `agent_stated`, `{"unit": "USD", "quantity": "0.00153317", "source": "opencode"}` in [`result/v0.9`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.9), and the check and the comment state it on a line of their own: `OpenCode stated USD 0.00153317 for this run by its own prices, which Costroid never adds to its own figures.` It is OpenCode's claim. Costroid never adds it to its own figure, compares the two, or counts it in a cap, a total or a policy. A run of OpenCode 1.19.4 on 2026-11-09, workflow run 42629412567, made two steps on `claude-haiku-5-5` with one read tool call. OpenCode stated USD 0.0013544 and 0.00017877, and the rows come to USD 0.00153317 at catalog 0.3.0's prices. `TestOpenCodeRecordedRunCostsWhatItStated` holds both figures.

A run may continue a session with `--continue` or `--session`. OpenCode subscribes to the session's events once the run has picked the session, and prints a part only when it changes (`client.event.subscribe()` and the `message.part.updated` loop in `packages/opencode/src/cli/cmd/run.ts` at v1.19.4), so an earlier run's steps do not reach the stream or the rows. Pruning can print an earlier tool part again, so a `task` call counts only when its message started a step in this run.

What the stream does not show:

- A title. On a new session whose title is the default, OpenCode asks a model for a title in a request of its own (`ensureTitle` in `packages/opencode/src/session/prompt.ts`). The recorded run's log shows it, on `claude-haiku-5-5`. When the command names no title, Costroid adds `--title=`, which OpenCode documents as "uses truncated prompt if no value provided", so that request is never sent, and the run says so once. A command's own `--title` is kept.
- A subagent. The stream prints the parts of the run's own session alone (`packages/opencode/src/cli/cmd/run.ts`), and the `task` tool runs a subagent in a session of its own. Its steps reach no row and the watchdog cannot see them, so a run that called `task` reads `none` and counts the calls. The recipe denies `task`.
- What a web search costs. OpenCode's `websearch` tool asks Exa or Parallel, not the model's provider (`packages/opencode/src/tool/websearch.ts` at v1.19.4), so no provider charge for a search is missing from the rows. A key of your own for either service bills apart, and Costroid does not read it.
- A service tier. OpenCode names some models with a mode of theirs: `gpt-5.6-sol-flex` is `gpt-5.6-sol` at OpenAI's flex tier. Costroid reads the ends `-fast`, `-flex`, `-ultrafast` and `-pro` where the sheet names the model without them and not with them, and prices the model at that tier. `-pro` changes how the model works and not its price. A tier set in the options of OpenCode's config is not on its stream, and such a run is priced at the standard tier.
- A step in flight. A run stopped inside a step loses that step's tokens, because OpenCode reports them when the step ends.

The grade is `wrapper-watchdog`. The wrapper prices the run after each step and stops the process at the cap, so it stops OpenCode between steps, and one step can pass the cap: OpenCode reports a step's tokens only when the step ends. Every row's note says so, with the figures of the recorded stop below. A run that called `task` reads `none` with its own note.

The grade rests on a recorded stop, `testdata/1.19.4/stop/` (GitHub Actions run 43223648675, 2026-11-12): `costroid run --agent opencode --budget-usd 0.001 -- opencode run --model anthropic/claude-haiku-5-5` on the binary released on 2026-11-12 (commit `4b6ede7`), on an Anthropic API key. The run made one step, with two tool calls, at 0.001438275 USD `measured`, the figure OpenCode stated for it. The step ended asking for its tools' results, and the run was stopped at the cap before a second step started: the stream holds no second `step_start`, and OpenCode's own store holds no second assistant message. The run passed the cap by 0.000438275 USD, the part of that one step above the cap, and exited 124. The provider's own count of requests is not in the recording. That release planned OpenCode at `none`, so its rows read `none`; the stop is unchanged. `TestOpenCodeRecordedStopHoldsTheCap` replays the stream under `costroid run` with that cap, and `TestOpenCodeWatchdogStopsAtTheCap` holds the stop on the two-step run above.

## claude-code-action

`costroid ingest-run --execution-file F` reads the file the action names in its `execution_file` output: a JSON array of every SDK message, pretty-printed, at `$RUNNER_TEMP/claude-execution-output.json` ([`execution-file.ts`](https://github.com/anthropics/claude-code-action/blob/d535f5172dec02b204866b393d6b20b9b2aaf98d/base-action/src/execution-file.ts), read 2026-11-01). The messages are the ones `claude -p` streams, so one session reads both, and the last result's `modelUsage` is the run.

| Field                  | Value                                                                                                                                                                |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `costroid/cost_source` | `execution_file`, or `agent_session_file` when the runner still holds session files that agree. A request outside the conversation reads `execution_file` either way |
| Grain                  | One set of rows per model, unless those session files agree. Then one row per request, and one set per model for requests outside the conversation                   |
| Grade                  | `agent-flag` when `--max-budget-usd` in the step's `claude_args` equals the cap the read step is given; otherwise `none`, with the reason                             |
| Charge period          | The messages' own timestamps. With none, the file's save time back by the result's `duration_ms`                                                                     |
| Basis                  | `measured` when `apiKeySource` names a key, otherwise `list_equivalent`                                                                                              |

The fixture is under `testdata/not-recorded/`. No run of the action made it. It is the recorded `subagent` stream, cut to the SDK's messages, with one synthetic prompt that a test holds out of every row. Rows come to USD 0.001619725, the recorded total.

## Join attributes

`costroid run` gives every agent the run's join keys in `OTEL_RESOURCE_ATTRIBUTES`, so the agent's own telemetry names the pull request it ran for. They are the OpenTelemetry `vcs.*` and `cicd.*` attributes:

| Attribute                   | GitHub Actions                                                                                                  | GitLab CI                                                  |
| --------------------------- | --------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------- |
| `vcs.change.id`             | The pull request's number, from the event file                                                                  | `CI_MERGE_REQUEST_IID`                                     |
| `vcs.ref.head.revision`     | The pull request's head commit, from the event file; `GITHUB_SHA` on `push`, `schedule` and `workflow_dispatch` | `CI_MERGE_REQUEST_SOURCE_BRANCH_SHA`, else `CI_COMMIT_SHA` |
| `vcs.ref.base.revision`     | The pull request's base commit, from the event file                                                             | `CI_MERGE_REQUEST_DIFF_BASE_SHA`                           |
| `vcs.repository.url.full`   | `GITHUB_SERVER_URL`, then `/` and `GITHUB_REPOSITORY`                                                           | `CI_PROJECT_URL`                                           |
| `cicd.pipeline.run.id`      | `GITHUB_RUN_ID`                                                                                                 | `CI_PIPELINE_ID`                                           |
| `cicd.pipeline.task.run.id` | `GITHUB_JOB`                                                                                                    | `CI_JOB_ID`                                                |

The job's own attributes stay, and a join key the job set already is replaced. A value that fails its tag pattern is left out, and outside CI none is set. A character the variable's syntax does not allow is percent-encoded. Like the rows' tags, these are what the CI system states, and nothing checks them before a server does.

An agent that `costroid run` does not start gets none of them. The `claude-code-action` and `codex-action` recipes therefore set them on the agent's step, from the same context `costroid run` reads on a pull request:

```yaml
env:
  OTEL_RESOURCE_ATTRIBUTES: cicd.pipeline.run.id=${{ github.run_id }},cicd.pipeline.task.run.id=${{ github.job }},vcs.change.id=${{ github.event.pull_request.number }},vcs.ref.base.revision=${{ github.event.pull_request.base.sha }},vcs.ref.head.revision=${{ github.event.pull_request.head.sha }},vcs.repository.url.full=${{ github.server_url }}/${{ github.repository }}
```

None is a secret, and none comes from the pull request's text. A test evaluates the line on a pull request run and holds it to what `costroid run` sets, byte for byte. `costroid lint-recipes` rejects an agent step outside `costroid run` that lacks one of the six, and `costroid lint` notes it in your own workflow. On a GitLab job that runs the agent without `costroid run`, set the variable from the variables in the table.

Both actions hand the step's environment to the agent. `claude-code-action` v1.0.248 builds the agent's environment from the whole step environment and removes only its OIDC and input variables (`base-action/src/parse-sdk-options.ts`). `codex-action` at the recipe's commit spawns `codex exec` with the whole step environment; its default `safety-strategy: drop-sudo` removes only the `SUDO_*` variables (`src/runCodexExec.ts`). Under `safety-strategy: unprivileged-user` it starts Codex through `sudo -u`, whose default `env_reset` drops `OTEL_RESOURCE_ATTRIBUTES`; the recipe uses `drop-sudo`. Read on 2026-11-10.

## Newer versions

The recordings above come from runs on a provider's own API. On 2026-12-25 the newest version of each agent on npm also ran under `costroid run`, on Linux, with no key: each one asked a small server on the same machine, which answered in the form of the provider's API with token counts of its own. So the counts that a run was served are known, and Costroid's rows are held to them. This shows that Costroid reads what these versions write. It does not show what a provider charges, and it is not a recording.

| Agent                                          | Version          | The rows against the counts served                                             | The stop at the cap                                                  |
| ---------------------------------------------- | ---------------- | ------------------------------------------------------------------------------ | -------------------------------------------------------------------- |
| Claude Code                                    | 2.1.358          | Equal: tokens, model, cache reads and writes, also in fast mode                | Claude Code's own cap ended the run after the request that passed it |
| Claude Agent SDK, `claude-agent-sdk` in Python | 0.3.358, 0.2.205 | Equal, and the program's own `total_cost_usd` is the figure of the rows        | The program's own, as [`sdk.md`](sdk.md) says                        |
| Codex                                          | 0.180.0          | Equal, with a subagent on a model of its own, and at the fast and flex tiers   | Stopped 46 milliseconds after the request that passed the cap        |
| Codex SDK                                      | 0.180.0          | Equal, also at the flex tier                                                   | Not run                                                              |
| Copilot CLI                                    | 1.0.129          | Equal, on a key of your own, and on models GitHub serves                       | Stopped with one request in flight, which the run warns of           |
| OpenCode                                       | 1.19.6           | Equal, on Anthropic and OpenAI, and at the fast and flex modes of a model      | Stopped after the step that passed the cap                           |

In fast mode, Claude Code's own `total_cost_usd` was the figure of the rows, and a request that fell back to the standard speed was priced at the standard price. Copilot CLI ran on a key of your own over OpenAI's Responses and Chat Completions forms and over Anthropic's. For the models GitHub serves, a server on the same machine answered in GitHub's place, and Copilot CLI 1.0.103 ran against it too. What GitHub charges was not seen.

On 2026-12-27 these were still the newest versions, and the coming ones ran the same way:

- Codex 0.181.0-alpha.29 and Copilot CLI 1.0.130-12: equal, in 51 figures. Codex's own approval reviewer ran on 0.164.0-alpha.11.1, 0.180.0 and 0.181.0-alpha.29, and its requests are [counted](#codex).
- Copilot CLI 1.0.130-12 adds `--service-tier flex`, which 1.0.129 does not have. On a key of your own the requests went out at the standard tier, and the rows say so. On models GitHub serves it was not run. GitHub's price list in the catalog has no price for that tier, so such a request is priced at the standard tier, which can overstate it.
- Gemini CLI 0.74.1 has no adapter. Its telemetry was sent to `costroid serve`, as [`serve.md`](serve.md#otlp-dialects) says.

Not run: gh-aw, whose firewall and proxy need a workflow run; `claude-code-action`, which needs one too; and Grok Build. Costroid has no adapter for Aider and no dialect for it.

## Stdin

Costroid passes its stdin to the agent unchanged. When that stdin is a pipe with no data, `claude -p` waits three seconds and prints a warning. The warning is Claude Code's. A caller who wants it gone redirects `< /dev/null`.

## Price ids

Every row's `SkuPriceId` has one of two shapes. Both open with the provider and close with the token class, as `SkuId` does.

| Shape                                                  | Rows                                                                                                                                                                                                                         |
| ------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `<provider>:<model>:<region>:<tier>:<context>:<class>` | A row priced by a catalog unit price, for example `openai:gpt-5.6-sol:global:standard:to-272000:input_uncached`. `<context>` is the context tier: `all`, `to-<tokens>` or `over-<tokens>`                                    |
| `<provider>:<kind>:<class>`                            | A row with no unit price of its own. `<kind>` is `fallback` when the catalog's fallback row priced a model, tier or class the sheet does not name. A model an [earlier version's price](catalog.md#the-fallback-tier) stood in for holds that version's unit price id instead. `<kind>` is `informational` for a class that repeats tokens a billed class counts |

## Recorded facts easy to get wrong

- `modelUsage` has a lifetime split on 2.1.316, in `cacheCreationEphemeral5mInputTokens` and `cacheCreationEphemeral1hInputTokens`.
- Stream assistant messages carry `request_id`.
- `model_usage_since_last_result` sits beside `modelUsage` on each result.
