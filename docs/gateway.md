# Hold an agent to a budget with a LiteLLM gateway

A gateway is the one place a budget stops a request before it is paid. With a [LiteLLM](https://github.com/BerriAI/litellm) proxy you run, Costroid gives each run its own virtual key: a budget equal to the run's budget, an expiry equal to the job's timeout, and the repository, pull request, head commit and run id in its metadata. Claude Code or Codex sends every request through the gateway on that key. The key is deleted when the job ends, also when it fails. The rows read `gateway-precheck`.

## What LiteLLM gives, and under which licence

The key's `max_budget`, its expiry (`duration`), its metadata, its deletion (`POST /key/delete`), team budgets and user budgets sit in LiteLLM's MIT-licensed code, outside its `enterprise/` directory, and none of them checks for an Enterprise licence. Read at [`v1.108.1`](https://github.com/BerriAI/litellm/tree/v1.108.1), commit `93f52b591ee2c91617a8c6975f047f4ad722d7e3`, on 2026-11-06: [`LICENSE`](https://github.com/BerriAI/litellm/blob/v1.108.1/LICENSE), the budget check `virtual_key_max_budget_check` in [`litellm/proxy/auth/auth_checks.py`](https://github.com/BerriAI/litellm/blob/v1.108.1/litellm/proxy/auth/auth_checks.py), and `/key/generate`, `/key/info` and `/key/delete` in [`key_management_endpoints.py`](https://github.com/BerriAI/litellm/blob/v1.108.1/litellm/proxy/management_endpoints/key_management_endpoints.py). The [virtual keys page](https://docs.litellm.ai/docs/proxy/virtual_keys) (read 2026-11-06) marks key rotation as Enterprise, and none of the fields above.

Organizations are Enterprise: every route in [`organization_endpoints.py`](https://github.com/BerriAI/litellm/blob/v1.108.1/litellm/proxy/management_endpoints/organization_endpoints.py) depends on `_enterprise_license_required`.

## How the key reaches the agent

The gateway's admin key is LiteLLM's master key, or a key limited to the routes minting needs ([below](#mint-with-a-key-limited-to-its-routes)). It never enters the job that runs the agent. Only the job that mints the key and the job that deletes it hold it, and both run in [`recipes/github-gateway.yml`](../recipes/github-gateway.yml), a workflow that `workflow_run` starts after each run of the agent's workflow. GitHub runs that workflow's file from the default branch, so a pull request cannot edit what it runs.

A job cannot hand a secret to another job through its outputs: GitHub refuses to pass an output that holds a masked value, and an output that is not masked is printed in the next job's log. So the per-run key never crosses a job at all. The agent's job makes it.

| Step | Job               | What happens                                                                                                                                                                                                                                                                               |
| ---- | ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 1    | Agent             | `costroid gateway request` draws a random key and writes it to a file only the runner's user can read. It seals the key to the gateway's sealing key with [HPKE](https://www.rfc-editor.org/rfc/rfc9180) (X25519, HKDF-SHA256, AES-256-GCM), bound to the repository, the run and the attempt |
| 2    | Agent             | `actions/upload-artifact` keeps the sealed request as an artifact of this run. It holds no secret: only the minting job can open it                                                                                                                                                       |
| 3    | Mint, in its own run | The gateway recipe's mint job starts when the agent's run is requested, or, for a re-run, when the attempt is in progress. `costroid gateway mint --for-triggering-run` reads that run, its attempt and its head commit from the `workflow_run` event, waits for its artifact, opens it with the sealing key's private half, checks that it names that repository, run and attempt, reads the run from GitHub to see that the attempt has not completed, and registers the key on the gateway with its budget, expiry and metadata. With a ledger named, it then attests the key's id and the head for that run to the ledger, and with Costroid Platform named, to the platform |
| 4    | Agent             | `costroid run --gateway` waits until the key authenticates, reads the key back from the gateway, and starts the agent with the gateway's URL and the key in the agent's environment alone                                                                                                 |
| 5    | Close, always     | The gateway recipe's close job starts when the agent's run has completed, also when it failed, and after the mint job of the same run and attempt. `costroid gateway close --for-triggering-run` deletes the key by its alias, which names the run and the attempt. With a ledger or Costroid Platform named, it first reads what the gateway counted on the key, and after the delete attests that figure to each once it has settled. It attests none for a key registered after the run's close |

The LiteLLM recipe gives each step what it needs through variables, and each variable has a flag. `gateway mint` and `gateway close` take the gateway's URL from `COSTROID_GATEWAY_URL`, or `--url`. `costroid run` takes it from the same variable, or `--gateway`, and the key's file from `COSTROID_GATEWAY_KEY_FILE`, or `--gateway-key-file`. `gateway mint` reads the sealed request from this run's artifact, or from the file `--request` names. It sets the key's limits from `--budget-usd`, `--lifetime-minutes`, `--max-request-tokens`, the most tokens one request may hold, input and output together, and `--max-parallel-requests`, the requests the key may have in flight at once, 1 unless it is given. The recipe passes `--max-request-tokens 1128000` and `--max-parallel-requests 1`.

The sealing key pair is drawn at random, once, on your own machine:

```sh
costroid gateway keygen --out sealing-key
```

It writes the private half to `sealing-key`, readable by you alone, and prints the public half. Store the file's content as the secret `COSTROID_GATEWAY_SEALING_KEY` of the `costroid-gateway` environment, store the public half as the repository variable `COSTROID_GATEWAY_PUBLIC_KEY`, then delete the file. Store the gateway's host, with its port when the URL names one, as the repository variable `COSTROID_GATEWAY_HOST`: the agent's job reaches only the hosts it allows, and a workflow expression cannot take the host out of `COSTROID_GATEWAY_URL` ([`docs/recipes.md`](recipes.md#egress-in-the-agents-job)). `costroid gateway public-key` prints the public half of the private half in `COSTROID_GATEWAY_SEALING_KEY`, to check the variable against it.

Versions up to 1.0.0-alpha.8 derived the pair from the admin key, so anyone who read the public key, a repository variable, could test guesses at the admin key offline. `costroid gateway mint` now refuses a request sealed to a key derived that way, and a request from an earlier version, with a sentence that says to run `keygen`. If your public key was derived, run `keygen`, replace the variable, and rotate the admin key.

No value of the key reaches an output or a log. The agent's job keeps `contents: read` and nothing else: it uploads an artifact through the runner's own token, and it learns that the key is ready by asking the gateway, never the GitHub API. The minting job needs `actions: read` to download the other run's artifact and to read whether that run has completed, `contents: read` to read `costroid.yml` at the pull request's base, `pull-requests: read` to read the pull request's author, and `id-token: write` to attest the key, and checks out nothing. The closing job needs `id-token: write` to attest what the gateway counted, and nothing else.

The mint job reads the run it serves from the event and never from its own variables, so the key's alias, its metadata and the attestation name the pull request's run. It refuses a run that `pull_request` did not start, and a run whose head is in another repository: `workflow_run` runs with this repository's secrets for a fork's run too, and a fork's run gets no key. It refuses a key the gateway already holds, because the job that seals a request chooses its key, and a second key under the run's alias, because a run has one key. The one held key it takes is the run's own, registered as mint registers it, which a mint job run again finds: [A re-run](#a-re-run) says what it does then. When the run ends without a sealed request, as when its agent's job was skipped, mint mints no key, says so and ends with 0.

A run that `workflow_run` starts on `requested` begins within seconds and can read the sealed request while the agent's run is still running: in a recorded GitHub Actions run 45124838615, the run was created 4 seconds after the run it followed and its job started 5 seconds later, and 10 seconds after that run was created it read the run as `in_progress`, listed its one artifact and downloaded it with `actions: read`. GitHub sends no `requested` event for a re-run, and the recipe mints a re-run's key on `in_progress` ([A re-run](#a-re-run)). The event of a fork's run has not been read; mint refuses a fork's run whatever its event states.

An injected agent holds its own key, which is what it needs to run. It can spend that key's budget and no other. It cannot open another run's request, because every request is sealed to a key the agent's job never holds. A request copied from another run is refused, because the repository, run and attempt it names are checked.

The gateway's URL must be `https`. Every call sends the admin key or the run's key in its `Authorization` header, so `costroid gateway` and `costroid run` refuse an `http` URL, except on `localhost` and `127.0.0.1`.

## How each agent reaches the gateway

`costroid run --gateway` points the agent at the gateway with the agent's own settings, and takes away any provider key the job holds beside the run's key. An agent with no way to name a gateway is refused before the run asks for its key.

| Agent       | What `costroid run` sets                                                                                                                                                         | What it removes     |
| ----------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------- |
| Claude Code | `ANTHROPIC_BASE_URL` to the gateway's URL, and `ANTHROPIC_AUTH_TOKEN` to the run's key, in its environment and in a [settings file of its own](#claude-codes-settings-file), which the run names with `--settings` at the end of the command's options | `ANTHROPIC_API_KEY` |
| Codex       | `CODEX_API_KEY` to the run's key, and two arguments at the end of the command's options: `--config openai_base_url="<gateway>/v1"` and `--config model_provider="openai"` | `OPENAI_API_KEY`    |

Codex reads its base URL from configuration alone. It stopped reading the `OPENAI_BASE_URL` environment variable in [openai/codex#16720](https://github.com/openai/codex/pull/16720) (2026-04-03), which `rust-v0.164.0-alpha.11.1` holds. Its [advanced configuration page](https://learn.chatgpt.com/docs/config-file/config-advanced) says: "To change the base URL for the built-in OpenAI provider, use `openai_base_url`". Its [basic configuration page](https://learn.chatgpt.com/docs/config-file/config-basic) puts "CLI flags and `--config` overrides" above every configuration file. A later `--config` overrides an earlier one: `build_cli_overrides_layer` in [`codex-rs/config/src/overrides.rs`](https://github.com/openai/codex/blob/rust-v0.164.0-alpha.11.1/codex-rs/config/src/overrides.rs) applies them in order. So the run's two arguments come after every option the command holds, and `model_provider` keeps a provider set in `~/.codex/config.toml` or a profile from sending requests around the gateway. A command that sets either key itself is refused ([below](#commands-a-gateway-run-refuses)). Both pages were read on 2026-11-07.

`codex exec` takes `CODEX_API_KEY` before any other sign-in, so Codex runs on the run's key.

### Claude Code's settings file

A repository's `.claude/settings.json` can set `ANTHROPIC_BASE_URL` in its `env`, and a pull request can change that file. Claude Code applies a project file's `env` over the environment it starts with. So the run does not rely on the environment alone. It writes a settings file for Claude Code and passes it with `--settings`, after every option the command holds. The file's `env` sets `ANTHROPIC_BASE_URL` to the gateway's URL and `ANTHROPIC_AUTH_TOKEN` to the run's key. It sets `ANTHROPIC_API_KEY`, the five provider switches and their endpoints to the empty string, which Claude Code reads as unset.

Claude Code's [settings page](https://code.claude.com/docs/en/settings#settings-precedence) ranks the command line above project local, shared project and user settings: "JSON you pass with `--settings <file-or-json>` when you start `claude`, for that session only ... A key you set there overrides the same key in your project and user settings files". It adds: "An `env` block inside a settings file is an ordinary key and follows the levels above." Its [settings reference](https://code.claude.com/docs/en/settings-reference#how-env-values-interact-with-your-shell) says of `env`: "A value here overwrites the same variable exported in your shell, and when more than one settings file sets a variable, the highest-precedence one applies", and "To cancel a shell export, set the variable to `""`. Claude Code treats an empty value as unset for provider selection". It applies project and local `env` "at startup in `-p` mode, which never shows the trust dialog". Both pages were read on 2026-11-08.

Neither page says what Claude Code does with two `--settings`. On 2026-11-08, Claude Code 2.1.319 ran on a machine with no route out, against local listeners. Given two, it applied the last one alone: an earlier one's base URL, `model` and headers did not reach any request. So the run's file carries the command's own last `--settings`, every key as written, with the gateway's `env` set over it. In the same runs, a project `.claude/settings.json` that named another base URL, another token, an API key or `CLAUDE_CODE_USE_BEDROCK` received no request once the run's file was passed.

The file also sets `apiKeyHelper` to the empty string. A repository's `.claude/settings.json` can name a key helper. Claude Code's [settings reference](https://code.claude.com/docs/en/settings-reference#apikeyhelper) says Claude Code "runs the command through the system shell" and "sends its output as both the `X-Api-Key` and `Authorization: Bearer` headers", that its scope is "Any file", and that its default is "unset, so Claude Code doesn't run a helper". Its [authentication page](https://code.claude.com/docs/en/authentication#authentication-precedence) ranks `ANTHROPIC_AUTH_TOKEN` above the helper. Both pages were read on 2026-11-08. On 2026-11-08, Claude Code 2.1.319 ran with `-p` on a machine with no route out, against a local listener, with `ANTHROPIC_AUTH_TOKEN` set and a project `.claude/settings.json` that named a helper. The helper ran, and its output reached the listener as `x-api-key` on the first request, beside the run's bearer token. With `"apiKeyHelper": ""` in the `--settings` file, the helper did not run, and every request carried the bearer token alone. So a repository cannot run a command through the helper or choose the key the gateway reads.

Each run writes a new file in the temporary directory, which only the run's user can read (mode `0600`), because it holds the key. The run removes it when the agent has ended, also when the agent failed to start, and warns when it cannot. A run that is killed leaves the file behind, and the key in it stops working when the closing job deletes the key or at the key's expiry. A command whose own `--settings` names a routing variable is still [refused](#commands-a-gateway-run-refuses).

The rows of both agents read `measured`. The gateway bills every request per token on its own provider key, whatever key the job holds. So neither the `apiKeySource` Claude Code states nor a `CODEX_API_KEY` in Costroid's own environment changes the basis.

The gateway needs each Codex model on its OpenAI route. Codex calls the Responses API, `/v1/responses`. On 2026-11-07, LiteLLM v1.108.1 served it, streamed and not, to an upstream mock, and charged each request USD 0.0045 for 10,000 input and 10,000 output tokens of `gpt-5-nano` at the catalog's prices. On a key with a USD 0.01 budget it admitted three requests and refused the fourth with HTTP 422, "Budget has been exceeded! ... Current cost: 0.013500000000000003, Max budget: 0.01". The refused request never reached the upstream.

## Commands a gateway run refuses

A run reads `gateway-precheck` only when every request it makes passes through the gateway on the run's key. Under `--gateway`, `costroid run` refuses a command that holds a flag that sends requests anywhere else. It refuses before it asks the gateway anything, and starts no agent:

```text
costroid: <flag> sends <agent>'s requests around the gateway, and a gateway cannot hold a run that routes around it; remove it
```

| Agent       | Refused                                                                                                  | Why                                                                                                                                                                                                                                                         |
| ----------- | -------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Codex       | `--oss`, `--local-provider`                                                                              | `--oss` selects a local provider, LM Studio or Ollama, and Codex sets it above every configuration layer, the run's `--config model_provider` included. `--local-provider` names that provider                                                             |
| Codex       | `-c` or `--config` for `model_provider`, `openai_base_url`, or any key under `model_providers`           | These keys choose the provider or its base URL. The run sets the first two itself                                                                                                                                                                         |
| Claude Code | `--cloud`, `--remote`, `--environment`                                                                   | Each starts the session on another machine, which holds none of the run's environment                                                                                                                                                                      |
| Claude Code | `--settings` whose `env` names `ANTHROPIC_BASE_URL`, `ANTHROPIC_AUTH_TOKEN`, a provider or its endpoint | A settings file's `env` overwrites the variable the run sets. The providers are `CLAUDE_CODE_USE_BEDROCK`, `_MANTLE`, `_VERTEX`, `_FOUNDRY` and `_ANTHROPIC_AWS`, and their endpoints `ANTHROPIC_BEDROCK_BASE_URL`, `ANTHROPIC_BEDROCK_MANTLE_BASE_URL`, `ANTHROPIC_VERTEX_BASE_URL`, `ANTHROPIC_FOUNDRY_BASE_URL`, `ANTHROPIC_FOUNDRY_RESOURCE` and `ANTHROPIC_AWS_BASE_URL` |

Codex at `rust-v0.164.0-alpha.11.1` declares `--oss` as "Use open-source provider" and `--local-provider` as "Specify which local provider to use (lmstudio or ollama)" in [`codex-rs/utils/cli/src/shared_options.rs`](https://github.com/openai/codex/blob/rust-v0.164.0-alpha.11.1/codex-rs/utils/cli/src/shared_options.rs). Under `--oss`, `codex exec` passes the local provider as an override ([`codex-rs/exec/src/lib.rs`](https://github.com/openai/codex/blob/rust-v0.164.0-alpha.11.1/codex-rs/exec/src/lib.rs)), and the provider is chosen in this order: a provider the machine's requirements name, then that override, then `model_provider` from the merged configuration, `--config` included ([`codex-rs/core/src/config/mod.rs`](https://github.com/openai/codex/blob/rust-v0.164.0-alpha.11.1/codex-rs/core/src/config/mod.rs)). Codex splits a `--config` key on every dot, so `model_providers.<id>.base_url` is a key under `model_providers` ([`codex-rs/config/src/overrides.rs`](https://github.com/openai/codex/blob/rust-v0.164.0-alpha.11.1/codex-rs/config/src/overrides.rs)). Codex itself refuses `--remote` on `codex exec`. Read on 2026-11-08.

Claude Code's [CLI reference](https://code.claude.com/docs/en/cli-reference) says `--settings` takes a "Path to a settings JSON file or an inline JSON string", `--cloud` creates "a new cloud session", `--remote` is a "Deprecated alias for `--cloud`", and `--environment` creates "a new cloud session that runs on the self-hosted environment". Its [settings reference](https://code.claude.com/docs/en/settings-reference#how-env-values-interact-with-your-shell) says of `env`: "A value here overwrites the same variable exported in your shell". The variables are listed in its [environment variables reference](https://code.claude.com/docs/en/env-vars). All three pages were read on 2026-11-08. The run reads each `--settings` value: a file it cannot read, or a value that is not a JSON object, stops the run too.

A repository's `.claude/settings.json` can set the same variables, and a pull request can change it. The run does not refuse it: its own [settings file](#claude-codes-settings-file) outranks it.

## When mint is late

The mint job does not wait for the agent's job. The gateway recipe gives each run and attempt one concurrency group, so the close job waits for the mint job of the same run and attempt, and a key that mint registers late is still deleted, with no wait. A mint that starts only once the agent's run has completed registers no key, as [A run that has completed](#a-run-that-has-completed) says: no job of that run can use one. A workflow that runs close beside mint can pass `--retry-after` to wait for a late mint and delete once more.

## A re-run

A re-run mints and closes a key of its own. GitHub sends no `requested` event for a re-run of a workflow run: it sends `in_progress` and `completed`, each naming the new attempt in `workflow_run.run_attempt`, as three re-runs recorded on 2026-11-24 read, among them recorded GitHub Actions run 45377542436, which the `in_progress` event of a second attempt started. For a first attempt GitHub sends all three. So the gateway recipe listens for `requested`, `in_progress` and `completed`, and its mint job runs once for each attempt: on `requested` when the event names attempt 1, and on `in_progress` when it names a later one. Its close job runs on `completed`, once for each attempt. A run of the recipe that an event starts and that runs neither job waits in the attempt's concurrency group, or is cancelled by the next event's run, and nothing is lost.

| Attempt     | Events GitHub sends                     | Mint job runs on | Close job runs on |
| ----------- | --------------------------------------- | ---------------- | ----------------- |
| 1           | `requested`, `in_progress`, `completed` | `requested`      | `completed`       |
| 2 and later | `in_progress`, `completed`              | `in_progress`    | `completed`       |

The agent's job of the re-run draws a new key and seals it for its attempt, and a run of its own, with its own run id, mints it. Its alias, its metadata, the attestation and the statement to Costroid Platform name the new attempt, and the audience of the platform's token names it too. The first attempt's key and its attestation stand. Each attempt ran the agent and spent, so a ledger counts both keys on the pull request.

On `in_progress` the agent's run has started, so the mint begins later than on `requested`. The agent's job does not start the agent until the key authenticates: `costroid run` asks for it every 2 seconds for 10 minutes, counted from when it starts, after the job's earlier steps, and with no key it stops before the agent starts. A mint that starts on `requested` began within seconds in recorded GitHub Actions run 45124838615; the start of one on `in_progress` has not been timed.

A team whose copy of the gateway recipe lists `types: [requested, completed]` meets this on a re-run: nothing mints the new attempt's key, the agent's job waits its 10 minutes and stops with `costroid: gateway: the run's key was not registered within 10m0s`, followed by what the gateway answered, and the close job finds no key and prints `absent`. Copy the recipe again, or add `in_progress` to its types and replace its mint job's `if` with the recipe's. `costroid lint-recipes` passes either copy.

### Run the mint job again

When mint registered the key and its statement then failed, as when the ledger could not be reached or Costroid Platform's `503` outlasted its bound, run the mint job again while the agent's run is in progress. Mint reads the run from GitHub first, and once the attempt has completed it registers nothing, as [A run that has completed](#a-run-that-has-completed) says. Before that, the gateway holds the key as mint registered it: under the run's alias, with the same budget, limits and metadata, in the same team and under the same user, or in none and under none where mint sets none, with no other metadata and no budget window, and with an expiry no later than a key registered now would have. Mint then registers nothing and sets no budget, prints the key's id, says `the gateway holds this run's key already, as this mint registers it, so mint registers nothing and states the key again`, and states it to the ledger and to the platform as a first mint does. A key the gateway holds in any other way, and a second key under the run's alias, are refused before anything is registered.

GitHub runs a job again as a new attempt of its run, and a ledger and the platform take the same attestation again only from the attesting run and attempt that made it first. So a statement the first attempt never made is taken. One it made, as when the ledger took it and the platform did not, or its answer was lost, is refused there with `409` `CREDENTIAL_ATTESTED_ELSEWHERE`, the first attestation stands, and mint exits 1.

A statement the first mint never made stays unmade once the attempt has completed, and the run's rows read `windowed` where it is missing.

### A run that has completed

Close deletes the run's key when the agent's run has completed. If the mint job ran again after that, the gateway would hold no key under the run's alias, and a mint that registered the request's key anew would start it at a spend of 0. A close job run again would then read USD 0 and attest it. A ledger and Costroid Platform keep the first figure they take for a key and refuse another, so that USD 0 would stand only where the first close's figure never reached them: as when the ledger could not be reached at the first close, or the figure had not settled. Anyone who can re-run a workflow's jobs can run both jobs again, so mint and close each refuse their part.

With `--for-triggering-run`, mint reads the run the key is for from GitHub's `GET /repos/{owner}/{repo}/actions/runs/{run_id}`, through `GITHUB_TOKEN`, once it has the sealed request and before it asks the gateway anything. It reads two fields: `run_attempt`, the run's latest attempt, and `status`, that attempt's. The attempt the key is for has completed when it is the latest and `status` is `completed`, and whenever a later attempt is the latest. That rests on GitHub re-running only a run that has completed. A recorded GitHub Actions run, 46745630217 on 2026-12-01, shows it: while the run was in progress, GitHub's API refused a re-run of the run, of its failed jobs and of one job, each with `403` and `This workflow is already running`. Mint then registers no key and sets no budget, whether or not the gateway still holds one, and exits 125:

`costroid: gateway: run <run>, attempt <attempt>, has completed, so mint registers no key for it: a key registered after the run's close would count none of its spend`

A first mint that starts late, while the agent's job waits for its key, reads the attempt as `queued` or `in_progress` and registers it as before, and so does a re-run's mint on `in_progress`, which reads its own attempt as the latest. Without `GITHUB_TOKEN`, or with an answer from GitHub it cannot read, mint cannot tell, and registers nothing either.

One window remains: the attempt can complete after mint reads it and before mint registers the key, a span of a few calls to the gateway. The recipe's concurrency group runs the close job of an attempt only after its mint job has ended, so a close cannot fall inside that span there. A key so registered could still be read by a close job run later. So close reads LiteLLM's archive of deleted keys first, `GET /key/list` with `status=deleted` and the run's alias, which LiteLLM v1.108.1 answers with each key it deleted and the time it deleted it. When the gateway deleted a key under the run's alias before and holds one there again, that key was registered after the run's close: close deletes it, attests no count for it, and exits 125:

`costroid: gateway: the gateway deleted the key of run <run>, attempt <attempt>, already, and holds a key under its alias again, registered after that: close deleted it and states no count for it, because that count is not the run's spend`

A close job run again that finds no key prints `absent` and attests nothing, as before. A gateway that keeps no archive answers with no deleted key, and close then reads it as one that never deleted any. Mint and close of an earlier release make neither check.

## How the rows earn `exact`

`SubAccountId` is what the rows state, and a row could state any key, a key every run shares among them. So the ledger grades a row `exact` only when a run that a pull request cannot edit attested its key for the run.

A ledger grades a row `exact` only when a run of a protected default branch attested its key: a run that `workflow_run` started, whose ID token states `ref_protected` as `"true"`. On a private repository on GitHub Free no branch can be protected, so the token states `"false"`, and no row reads `exact` there; the rows read `windowed`. That is the true reading: anyone who can push to such a default branch can change the workflow that attests. A private repository on GitHub Pro or Team, where a branch can be protected, earns the grade.

A team there that adopts the gateway recipe sees it run: mint registers the key, the gateway holds the run to its budget, close deletes the key, and the ledger refuses both attestations with `CREDENTIAL_RUN_UNPROTECTED`. Mint and close warn that GitHub's token says the default branch is not protected, say to protect it, and go on, so no pull request's run fails, and the rows read `windowed`. A budget rule that needs the gateway's count reads `unmeasured_spend`.

When `COSTROID_INGEST_URL` is set, `costroid gateway mint --for-triggering-run` posts the key's id, the repository, the run and attempt it was minted for, that run's head commit, and the pull requests the `workflow_run` event lists for that run to the ledger's `/v1/credentials`, beside the ingest URL's `/v1/rows`. It sends them under the minting job's OIDC token, for `COSTROID_INGEST_AUDIENCE`, as the ingest job does. The head comes from the `workflow_run` event's `head_sha`, the pull request's head, where the pull request's own token names the merge commit. The ledger takes the attestation only when the token's `event_name` is `workflow_run`, its `ref` is a branch, its `ref_protected` is the string `"true"`, its `environment` claim names the gateway's environment, `costroid-gateway` by default, and its repository is the attestation's. A row reads `exact` only when its key was attested, the row's own token names the attested repository, run and attempt, and the row states the attested head. Recorded GitHub Actions runs 45109326900 and 45109345722 read `ref_protected` as the string `"true"` on a default branch a ruleset protects. [`docs/serve.md`](serve.md#which-credential-earns-exact) has the rest.

A key minted in the agent's own workflow, as earlier versions of the LiteLLM recipe did, still holds its run to its budget, and its rows still read `gateway-precheck`. The ledger refuses its attestation and its count with `CREDENTIAL_RUN_UNPROTECTED` and stores neither, so its rows read `windowed`, and no budget passes on its count. Mint and close warn that the ledger takes an attestation only from a run of a protected default branch, and go on, so the run completes. Move the mint and close jobs to the gateway recipe to earn the grade again. Every other failure to attest fails the step, in either form: a refusal the ledger answered exits 1, and a ledger that cannot be reached exits 125.

## How a budget passes on the gateway's count

The rows' token counts come from the agent's job, so the ledger lets no budget pass on them alone. The gateway counts what passed through it, so its figure can stand behind the rows.

When `COSTROID_INGEST_URL` is set, `costroid gateway close --for-triggering-run` reads the run's key by its alias from `GET /key/list` with `return_full_object=true`, before it deletes the key. It reads the key's id and its `spend`. LiteLLM writes spend to its store in batches, every 10 to 15 seconds ([below](#the-gateway-holds-the-budget-in-its-own-prices)), so close reads the figure again every 2 seconds for up to 30 seconds. The figure counts as settled once a batch has moved it during the wait and it has then held for 12 seconds, or once it has not moved for the whole 30 seconds. A ledger keeps the first figure it takes for a key and never replaces it, so a figure still moving when the 30 seconds end is not sent, and close warns:

```text
costroid: warning: gateway: the key's spend still moved in the last 12s of a 30s wait, so its last figure, USD <gateway's figure>, may not have settled. A ledger keeps the first figure it takes for a key, so close attests none, and no budget on the run's rows can pass on the gateway's count
```

After the delete, close posts the key's id, the repository, the run, the attempt and the settled figure in USD to the ledger's `/v1/credentials/{key}/spend`, under the closing job's OIDC token, for `COSTROID_INGEST_AUDIENCE`. The ledger takes it under the same token rule as the key's attestation, and never from the run that minted and attested the key, which answers `403` `CREDENTIAL_SPEND_FROM_ATTESTING_RUN`: the recipe's close job runs in a run of its own. A figure with more than 12 fractional digits is rounded up to 12. The recipe gives the closing job `id-token: write` and both variables, as it gives the minting job, and `costroid lint-recipes` allows `id-token: write` on a job that runs close or mint only when the job names an environment. [`docs/serve.md`](serve.md#the-gateways-count) says what the ledger checks, and [Costroid Platform](#costroid-platform) what the platform takes.

Close deletes the key even when it cannot read the figure, and then fails the step: the run's budget cannot pass on the gateway's count. A ledger that refuses the figure fails the step too, with exit 1. Without `COSTROID_INGEST_URL`, close reads nothing and attests nothing.

A ledger keeps one figure for a key. The same string sent again for the key, from any closing run or attempt, answers `204` and changes nothing. Another string, `0.50` for `0.5` included, answers `409` `CREDENTIAL_SPEND_HELD`. A closing run and attempt writes one figure, so its figure for a second key that holds none answers that `409` too. Close sends the figure after the delete, so a close job run again finds no key, prints `absent` and sends nothing, even when the first close's answer was lost: the figure the ledger took stands, or none does.

### Every run of a pull request counts

Mint's attestation names the pull requests that the `workflow_run` event lists for the run, so a ledger counts the key's figure on each of them, whether the run's rows reach the ledger or not. A key attested for a pull request with no count yet keeps that pull request's budget from passing on the gateway's count. [`docs/serve.md`](serve.md#the-gateways-count) gives the rule.

The event lists the one pull request for a run of a branch of this repository, every pull request for a head that several share, and none for a run GitHub ties to no pull request, for which the attestation names none. Mint refuses a fork's run before it reads the list. A recorded GitHub Actions run 45377273123, which the `requested` event of a pull request's run started, read the list as the one pull request of a branch of the repository, its entry holding `number`, `head.sha`, `head.ref`, `base.ref` and `base.sha`; the `in_progress` and `completed` events of the same pull request's run listed the same. A fork's run, a head that two pull requests share and a run GitHub lists none for have not been recorded.

Until attestations named their pull requests, a budget in the ledger's verdict could pass while a run's rows were missing, because the figure held only the keys that the rows name. Upgrade `costroid serve`, then the action the gateway recipe pins, or the binary its mint job installs. The recipe needs no other change: mint reads the list from the event file it reads already.

A ledger of an earlier release refuses the list with `400` `BODY_MALFORMED`, as it refuses any field it does not know, and its answer says no more. Mint then sends the attestation again without the list. When the ledger takes that, the list alone was refused: the attestation stands as an earlier release sent it, and mint warns that the ledger is older, that a budget there can pass while a run's rows are missing, and to upgrade it. A refusal of the second body fails the step, as any refusal does. Costroid Platform's statement carries no list, because `integration/v0.7` fixes its body.

`GET /key/list` sits in the same MIT-licensed `key_management_endpoints.py` as the routes above and checks for no Enterprise licence. Read on 2026-11-07 in the `ghcr.io/berriai/litellm:v1.108.1` image the e2e journey pins. Mint lists by `key_hash`, the key's id, to read a key the gateway already holds, and by `key_alias` to refuse a second key under the run's alias; the same file's `list_keys` takes the first filter at v1.108.1, read on 2026-11-23 in the same image. Its `/key/generate` refuses a second key under one alias as well, in `_enforce_unique_key_alias`, read on 2026-11-24 in the same image.

Two runs of the e2e journey `TestAGatewayKeyHoldsTheRunToItsBudgetAndIsGoneAfterTheJob` were logged in full on 2026-11-07, against LiteLLM v1.108.1. In both, the gateway refused a request with "Current cost: 0.012", and close attested USD 0.012, the rows' total. In one of the two, the admin's `GET /key/info` for the key, read after the run and before close, answered a `spend` of `0`: the batch that writes spend to LiteLLM's store, described [below](#the-gateway-holds-the-budget-in-its-own-prices), had not landed yet. The wait is there for that.

The environment still holds the admin key and the sealing key, and its token names it. What makes an attestation worth trusting is the run it came from: the default branch's workflow file, which no pull request edits, on a branch that a rule protects. [Keep the admin key and the sealing key behind an environment](#keep-the-admin-key-and-the-sealing-key-behind-an-environment) says what to set.

## Costroid Platform

When `COSTROID_PLATFORM_URL` is set, `costroid gateway mint --for-triggering-run` and `costroid gateway close --for-triggering-run` state the key and its settled figure to Costroid Platform as well, beside any ledger, by the integration contract [`integration/v0.7`](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.7#the-credential-attestation). The platform grades a row `exact` by the same rule as a ledger: only on a key a run of a protected default branch attested for the row's run and attempt, at the row's head ([What a ledger grades](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.7#what-a-ledger-grades)).

Three runs take part, and the contract names each the same way. The run a key is for is the pull request's own run, whose agent spends on the key. The attesting run is the gateway recipe's mint job, which `workflow_run` starts when that run is requested, or, for a re-run, when its attempt is in progress. The closing run is its close job, which `workflow_run` starts when that run has completed. Each statement names the run a key is for and its attempt, which mint and close read from the `workflow_run` event, and goes under the token of the attesting run or the closing run.

The gateway recipe passes three things to both jobs:

```yaml
          COSTROID_PLATFORM_URL: ${{ vars.COSTROID_PLATFORM_URL }}
          COSTROID_PLATFORM_TOKEN: ${{ secrets.COSTROID_PLATFORM_TOKEN }}
          COSTROID_PLATFORM_INSTALLATION_ID: github-owner:${{ github.repository_owner_id }}
```

The integration token needs `identity:read` and `credentials:write`. The installation must be bound, as [Bind the owner](export.md#bind-the-owner) shows, and it must be a GitHub one, `github-owner:` or `github:`: the platform checks the run token's owner against it.

Mint reads the tenant from `GET /identity` of `integration/v0.7`, asks GitHub for the job's ID token for the audience `https://app.costroid.com/tenants/<tenant>/credentials/<key id>/<run id>/<attempt>`, and sends `PUT /credentials/<key id>` with `Costroid-Installation-Id` and that token in `Costroid-Run-Token`. The body is the run the key is for, its attempt and its head commit, three strings: `{"run_id":"16873409921","run_attempt":"1","head_sha":"4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"}`. The run and the attempt in the audience are the run a key is for, never the minting run, and the platform compares the audience whole, so a token minted for one key, run, attempt or write fits no other.

Close sends the settled figure the same way, once, to `PUT /credentials/<key id>/spend`, under a token for the same audience with `/spend` after it: `{"run_id":"16873409921","run_attempt":"1","currency":"USD","spend":"0.412"}`. The figure is a decimal string, rounded up to 12 fractional digits as for a ledger. A figure that has not settled is not sent. The platform keeps one figure for a key, as a ledger does: the same string again, from any closing run or attempt, is answered as the first was, and another figure is refused with `CREDENTIAL_SPEND_HELD`.

| Answer | What mint and close print | Exit code |
| ------ | ------------------------- | --------- |
| 201 | `attested to Costroid Platform by a run of <ref>`, or for the figure `attested the gateway's count of USD <figure> to Costroid Platform by a run of <ref>`, where `<ref>` is the branch the platform read from the job's token | 0 |
| 200 | `Costroid Platform held this attestation already, from a run of <ref>, so nothing changed`, or for the figure `Costroid Platform held the gateway's count of USD <figure> already, from a run of <ref>, so nothing changed` | 0 |
| 404 `NOT_FOUND` | A warning: the platform speaks no `integration/v0.7`, or its integration paths are shut, and the rows of the run read `windowed` there. A platform of an earlier version and a closed door answer alike, and nothing in the work is wrong | 0 |
| 403 `CREDENTIAL_RUN_UNPROTECTED` | The ledger's warning for the same refusal, word for word: GitHub's token says the default branch is not protected | 0 |
| 409 `INSTALLATION_NOT_BOUND` | A warning that the tenant holds no binding of the installation, so the run's rows read `windowed` there until it is bound, and that names `costroid connect`. A state of the account, not a fault of the run, so the job that mints the agent's key goes on | 0 |
| 503 `INSTALLATION_PROOF_KEYS_UNAVAILABLE` | Nothing at first: the statement is sent again under the same token after `Retry-After`, or every 2 s, while the next send would start within 150 s. Under the contract's `Retry-After` of 60 s that is three sends in all, inside the token's window of 300 s. Still unavailable then, it is named as below | 1 |
| Any other refusal | `costroid: Costroid Platform refused <statement>: <status> <code>. <sentence>. Nothing was stored`, with the sentence below. No other part of the platform's answer reaches the log | 1 |
| No answer | The step fails: the key is registered, or deleted, and the statement is not made | 125 |

| Code | The sentence |
| ---- | ------------ |
| `AUTH_TOKEN_INVALID` | The token is absent, unknown, expired or revoked |
| `AUTH_TOKEN_SCOPE` | The token holds no scope of this version, or lacks credentials:write |
| `TOOL_INPUT_INVALID` | The key id in the path is malformed, a header is missing or malformed, or the body is not an attestation of this version, or for the figure, not a spend of this version |
| `RUN_TOKEN_INVALID` | The run token is not valid for this attestation's audience, or for the figure, this spend's audience |
| `RUN_TOKEN_OWNER_MISMATCH` | The installation is not a GitHub one, or the run token names another owner than the installation |
| `INSTALLATION_PROOF_KEYS_UNAVAILABLE` | GitHub's key set cannot be read. Retry inside the run token's window |
| `CREDENTIAL_ATTESTING_RUN_USED` | This attesting repository, run and attempt holds another key, or this key with another run, attempt or head |
| `CREDENTIAL_ATTESTED_ELSEWHERE` | The key is held by another attesting run. The first one stands |
| `CREDENTIAL_NOT_ATTESTED` | The key holds no attestation for this run and attempt, so no figure is taken |
| `CREDENTIAL_SPEND_HELD` | The key holds another decimal string |

With a ledger and the platform both named, each is told, and the step ends on the worse: a service that could not be reached, 125, over one that refused, 1. When both refuse the run because its branch is not protected, the warning is one line. Without `--for-triggering-run`, mint and close run in the pull request's own run, which the platform takes no statement from, so they send it nothing and warn that it is named. Mint and close state a key and a figure and send no row, so no row that states `costroid/origin` reaches the platform from them.

## What the rows say

| Column or tag                    | Value                                                                                                                         |
| -------------------------------- | ----------------------------------------------------------------------------------------------------------------------------- |
| `SubAccountId`                   | The key's id: the SHA-256 of the key in hex, the value LiteLLM stores and its spend logs carry. Never the key                 |
| `costroid/enforcement_grade`     | `gateway-precheck`, or `none` with the reason in `ChargeDescription`                                                          |
| `x_CostroidOvershootBound`       | The most a run can pass its budget by, in USD: the key's parallel-request limit plus one, times the largest request, times the highest unit price the model's sheet holds |

The gateway checks a key's spend before each request. A request that starts under the budget runs to its end, and so does every request in flight beside it. A request that has ended and that the gateway has not counted yet is still concurrent for that check. The bound covers them all: `max_parallel_requests` on the key plus one, times `max_request_tokens` from the key's metadata, times the highest unit price of any billed class for that model at that context length. A key without a parallel-request limit or a request-size limit has no bound, and its rows read `none`.

A run reads `gateway-precheck` only when the key the gateway returns has a budget at or under the run's, an expiry, a parallel-request limit, a request size, and metadata naming the run the job belongs to. Otherwise the rows read `none` and say which fact was missing.

The plus one comes from how LiteLLM counts. LiteLLM counts a request's cost after it answers, so a request sent at once after the one before it can be admitted before that one is counted. On 2026-11-06, LiteLLM v1.108.1 took requests back to back on a key with a USD 0.01 budget and one request at a time, each USD 0.006 in its prices and the catalog's (its `x-litellm-response-cost` header read `0.006`). In 4 of 6 runs it admitted a third request after two had passed USD 0.01. Its refusal of the fourth read "Current cost: 0.013951" while the third was still being counted, and later refusals read "0.018000000000000002". Those runs came to USD 0.018, over the budget by USD 0.008. In none of the six was a request admitted while two that had ended were still uncounted, so the bound counts one: the plus one above. The journey's bound is 2 × 20000 tokens × USD 0.50 per million tokens, USD 0.02, for Claude Code, and 2 × 20000 tokens × USD 0.40 per million tokens, USD 0.016, for Codex on `gpt-5-nano`.

The plus one rests on that observation of LiteLLM v1.108.1, not on anything LiteLLM promises. So each run checks itself. When the rows, priced at the catalog, pass the key's budget by more than the bound they state, the run warns with both decimal strings, and its rows read `none` with the reason in `ChargeDescription`:

```text
costroid: warning: the rows, priced at the catalog, come to USD <rows' total> against the key's budget of USD <budget>: an overshoot of USD <overshoot>, above the bound of USD <bound>, so the rows read none
```

## The gateway holds the budget in its own prices

LiteLLM checks `max_budget` against its own count of the key's spend, priced by its own model prices. The rows are priced by the Costroid catalog. When the gateway prices a model lower than the catalog, a key lets through more catalog-priced spend than the run's budget.

When the agent ends, `costroid run` reads the key's spend from `/key/info`, which reads LiteLLM's store. LiteLLM v1.108.1 queues a request's spend after it answers and writes the queue to its store in a batch every 10 to 15 seconds by default: `PROXY_BATCH_WRITE_AT`, 10 seconds, in [`litellm/constants.py`](https://github.com/BerriAI/litellm/blob/v1.108.1/litellm/constants.py), plus a random 0 to 5 seconds drawn at startup, in `initialize_scheduled_background_jobs` in [`litellm/proxy/proxy_server.py`](https://github.com/BerriAI/litellm/blob/v1.108.1/litellm/proxy/proxy_server.py). Until that batch lands, `/key/info` answers the figure from before the run's last requests: 0 when none of the key's spend has been written yet.

So the run reads the figure every 2 seconds for up to 30 seconds, two batches' time. It stops as soon as the figure is the rows' total. A figure apart from the rows' total counts as settled once a batch has moved it during the wait and it has then held for 12 seconds, or once a figure that never moved has held for the whole 30 seconds. Then the run compares the two once. When the gateway's figure differs from the rows' total, the run warns and names both decimal strings:

```text
costroid: warning: the gateway counted USD <gateway's figure> on the run's key, and the rows, priced at the catalog, come to USD <rows' total>. The gateway holds the budget in its own figure, and the rows keep theirs
```

A figure still moving when the 30 seconds end is not compared. The run warns that it may not have settled, and sets nothing beside the rows:

```text
costroid: warning: the gateway's count of the key's spend could not be read, so it is not set beside the rows: gateway: the key's spend still moved in the last 12s of a 30s wait, so its last figure, USD <gateway's figure>, may not have settled
```

A gateway set to write its batches less often, with `proxy_batch_write_at` in `general_settings`, can hold a figure for longer than the wait, and the run then compares a figure that has not settled.

LiteLLM sums spend in binary floating point, and its counter read `0.018000000000000002` for three requests of `0.006`. A float64 sum of n terms drifts by about n × 1.1 × 10⁻¹⁶ of the total. So the run reads the gateway's figure exactly, exponent forms such as `1.2e-05` included, and takes it as the rows' total when the two differ by at most 10⁻⁹ of the total. Past that, it warns and prints the gateway's figure as the decimal it read. The gateway's figure is never written to a row.

To make the two agree, give each model on the gateway the catalog's prices. A LiteLLM price is per token, and a catalog price is per million tokens, so divide by 1,000,000. For `claude-haiku-5-5` in catalog `0.1.0`:

| Catalog class, up to 100,000 input tokens | Catalog price, USD per million tokens | LiteLLM field in `litellm_params`         |
| ----------------------------------------- | ------------------------------------- | ----------------------------------------- |
| `input_uncached`                          | 0.10                                  | `input_cost_per_token: 0.0000001`         |
| `cache_read`                              | 0.01                                  | `cache_read_input_token_cost: 0.00000001` |
| `cache_write_5m`                          | 0.125                                 | `cache_creation_input_token_cost: 0.000000125` |
| `cache_write_1h`                          | 0.20                                  | `cache_creation_input_token_cost_above_1hr: 0.0000002` |
| `output`                                  | 0.50                                  | `output_cost_per_token: 0.0000005`        |

Above 100,000 input tokens the catalog's `over-100000` rows apply, and LiteLLM's fields end in `_above_100k_tokens`. LiteLLM's own price map at v1.108.1 holds the same five prices for `claude-haiku-5-5` ([`model_prices_and_context_window.json`](https://github.com/BerriAI/litellm/blob/v1.108.1/model_prices_and_context_window.json)), so a gateway on that release agrees for this model without a setting.

When the prices cannot match, lower the key's budget by the ratio. If the gateway prices a model at a fraction `r` below 1 of the catalog, mint with `--budget-usd` set to the run's budget times `r`, so the gateway refuses at the run's budget in catalog prices. For a model priced at 0.8 of the catalog and a USD 5 run, mint with USD 4.

The journey once showed USD 0.013951, and that figure was not a price. The mock model is priced in [`e2e/testdata/litellm.yaml`](../e2e/testdata/litellm.yaml) at the catalog's prices, and LiteLLM charged each request USD 0.006, USD 0.001 input and USD 0.005 output by its `x-litellm-response-cost-input` and `-output` headers. USD 0.013951 was the key's counter read while the third request's cost was still being settled. LiteLLM reserves an estimate of a request's cost before it runs and settles it to the real cost after (`reserve_budget_for_request` and `reconcile_budget_reservation` in [`budget_reservation.py`](https://github.com/BerriAI/litellm/blob/v1.108.1/litellm/proxy/spend_tracking/budget_reservation.py)). How the counter came to that exact figure was not traced.

## Reconcile the gateway's rows

A provider's report never names a run's key. It names the key the gateway sends with, the one in LiteLLM's model list. `costroid reconcile --upstream-credential anthropic=<that key's id>` compares every run key's rows under it. [Compare a ledger with a provider's report](reconcile.md#a-gateways-rows) says more.

## When the gateway's store fails

LiteLLM keeps spend in a database. With `allow_requests_on_db_unavailable: true` it keeps serving while the database is down: in the e2e journey, with its database stopped, LiteLLM v1.108.1 answered the next request with HTTP 200. `costroid run` asks the gateway's public `/health/readiness` before the agent starts, every two seconds while it runs, and after it ends. If any answer names a database that is not `connected`, or the gateway does not answer, the run's rows read `none`. An outage that starts and ends between two probes is not seen.

LiteLLM serves a key in its cache without reading its store. It caches a key for `user_api_key_cache_ttl` seconds from the store read that loaded it, 60 by default, and a request that finds the key in the cache does not extend that: `in_memory_cache_ttl` and `user_api_key_cache_ttl` in [`litellm/proxy/proxy_server.py`](https://github.com/BerriAI/litellm/blob/v1.108.1/litellm/proxy/proxy_server.py), `get_key_object` in [`litellm/proxy/auth/auth_checks.py`](https://github.com/BerriAI/litellm/blob/v1.108.1/litellm/proxy/auth/auth_checks.py), and `set_cache` and `get_cache` in [`litellm/caching/in_memory_cache.py`](https://github.com/BerriAI/litellm/blob/v1.108.1/litellm/caching/in_memory_cache.py), at v1.108.1. A key that has left the cache is read from the store. With the store down, that read lets the request through only when it fails with an error LiteLLM counts as a connection error. Any other store error, such as one raised while LiteLLM recreates its database client, answers HTTP 503: `handle_authentication_error` and `_as_proxy_exception` in [`litellm/proxy/auth/auth_exception_handler.py`](https://github.com/BerriAI/litellm/blob/v1.108.1/litellm/proxy/auth/auth_exception_handler.py). So fail-open is certain only for a key read within `user_api_key_cache_ttl` seconds before the request. A short lifetime sends more requests to the store during an outage, and some of them are refused. The e2e journey sets 600 seconds in [`e2e/testdata/litellm.yaml`](../e2e/testdata/litellm.yaml), longer than its store-down step.

## Keep the admin key and the sealing key behind an environment

On a pull request from a branch of the same repository, GitHub runs the workflow file from the pull request's head, with the repository's secrets. Anyone who can push a branch can change a job of that workflow and read a secret it holds. That is GitHub's model for every secret a workflow can reach, not something particular to Costroid. A pull request from a fork gets no secrets: "secrets are not passed to the runner when a workflow is triggered from a forked repository" ([Using secrets in GitHub Actions](https://docs.github.com/en/actions/how-tos/write-workflows/choose-what-workflows-do/use-secrets), read 2026-11-06).

So the admin key and the sealing key never sit in the agent's workflow. Keep them as secrets of a GitHub environment, `costroid-gateway`, and let that environment admit the default branch alone, with a deployment branch rule. The gateway recipe names that environment on its mint and close jobs, and on no other job, and `workflow_run` runs them from the default branch. "Secrets stored in an environment are only available to workflow jobs that reference the environment" ([Deployments and environments](https://docs.github.com/en/actions/reference/workflows-and-actions/deployments-and-environments), read 2026-11-06). Protect the default branch with a ruleset as well: its token's `ref_protected` is what the ledger reads, and anyone who can push to an unprotected default branch can change the workflow that mints.

`costroid lint-recipes` refuses a job that sets `COSTROID_GATEWAY_ADMIN_KEY` or `COSTROID_GATEWAY_SEALING_KEY` in a workflow that any event but `workflow_run` starts, refuses either on a job that names no environment, and refuses either on the agent's job.

## Mint with a key limited to its routes

The master key can do everything on the proxy. Mint and close call nine routes: `/key/generate`, `/key/list`, `/key/delete`, `/team/info`, `/team/new`, `/team/update`, `/user/info`, `/user/new` and `/user/update`. Mint calls `/key/list` to read a key the gateway already holds and the keys under the run's alias, and close calls it when a ledger or Costroid Platform is named, for the key's spend and for the keys the gateway deleted under the run's alias. A LiteLLM key can be limited to them with `allowed_routes`, a field of its MIT-licensed code. The key's user is a proxy admin, so the key may create teams and set users' budgets; whether a lesser role suffices was not tested. Create the user and the key with the master key, once:

```sh
curl -sS -X POST "$LITELLM_URL/user/new" -H "Authorization: Bearer $LITELLM_MASTER_KEY" \
  -H 'Content-Type: application/json' -d '{"user_id": "costroid-minter", "user_role": "proxy_admin"}'
curl -sS -X POST "$LITELLM_URL/key/generate" -H "Authorization: Bearer $LITELLM_MASTER_KEY" \
  -H 'Content-Type: application/json' -d '{"user_id": "costroid-minter", "allowed_routes": ["/key/generate", "/key/list", "/key/delete", "/team/info", "/team/new", "/team/update", "/user/info", "/user/new", "/user/update"]}'
```

Store the `key` it answers as the environment's admin key in place of the master key.

Verified on 2026-11-07 against LiteLLM v1.108.1 by the e2e journey `TestAGatewayKeyHoldsTheRunToItsBudgetAndIsGoneAfterTheJob`: both of its keys were minted and closed with such a key, the first with a ledger named, and the key was refused with HTTP 403 on `GET /team/list`, `POST /model/new`, `POST /config/update` and `POST /v1/messages`.

`/key/list` is a proxy admin's route, so the limited key can list every key on the proxy, with each key's id, alias, metadata and spend.

The limit is not a boundary. The same journey shows that the limited key can call `/key/generate` for its own user, a proxy admin, with no `allowed_routes`, and the key it makes reaches `/team/list`. Whoever holds the limited key can therefore make a key with its user's proxy-admin role and no limit. The limit refuses any other route called with the key itself, and nothing more. The environment, admitting the default branch alone, is what keeps the key.

## Daily caps

| Cap              | Carried as                                                                                                         |
| ---------------- | ------------------------------------------------------------------------------------------------------------------ |
| Per repository   | A LiteLLM team per repository, with `max_budget` and `budget_duration: 1d`. Each run's key belongs to it            |
| Per author       | A LiteLLM user per author, with `max_budget` and `budget_duration: 1d`. Each run's key belongs to it. The proxy needs `general_settings.apply_user_budget_to_team_keys: true`, or LiteLLM skips a user's budget on a team's key |
| Per pull request | Not supported. A LiteLLM key belongs to one team and one user, and both are taken                                  |
| Per organization | Not supported. LiteLLM organizations need an Enterprise licence                                                    |

`costroid gateway mint --repository-daily-cap-usd N --author-daily-cap-usd N` creates the team and the user when they are missing and sets their budgets. A cap left out sets nothing. The caps come from the gateway recipe's workflow file, which runs from the default branch, so a pull request cannot change them. With `--for-triggering-run`, the key's budget is `policy.run_budget_usd` in `costroid.yml` at the pull request's base when that file sets one, and `--budget-usd` otherwise, and the author is the pull request's, read through `GITHUB_TOKEN`. An event that names more than one pull request, as a head that two pull requests share does, names none: mint warns, the key names no pull request and no author, and it carries the repository's cap alone. The rows are filed under the one pull request their own run's token names, and the attestation names every pull request the event lists, so a ledger counts the key's figure on each.

## claude-code-action

No recording shows `claude-code-action` sending its requests to a gateway's base URL. Until one does, the recipe runs `claude -p` under `costroid run`, which sets the base URL itself.
