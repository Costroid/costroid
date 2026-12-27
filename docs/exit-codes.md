# Read a command's exit code

Every `costroid` command ends in one of the ways below, and each way has one exit code. A script or a job can tell an answer that is a failure from a command line that is wrong, and both from work Costroid could not do. `costroid help <command>` prints the codes of one command.

| Code | How the command ended | For example |
| ---- | --------------------- | ----------- |
| 0 | It did its work, and a verdict is `success` or `neutral` | `costroid policy` on a run within its budget, `costroid infra estimate` on a plan that needs no price, with or without a bundle |
| 1 | It did its work, and the answer is a failure | A `failure` verdict of `costroid policy`, a finding of `costroid lint` or `costroid validate`, a miss of `costroid reconcile`, a failed check of `costroid doctor` |
| 2 | The command line is wrong | No command, a command or a subcommand that does not exist, a flag the command does not have, a flag that stands before the command or after an argument, a flag without its value, a value of the wrong form such as a `--repo` that is no OWNER/NAME or a `--budget-usd` of 0, a required flag or argument left out such as `--history` without `--baseline` where a rule reads a baseline, a flag the `costroid.yml` given cannot take such as `--pack` beside a file that names no pack, an argument too many |
| 124 | `costroid run` stopped the agent at the cap | A run whose cost reached `--budget-usd` |
| 125 | Costroid could not do its work | A file that is not there or cannot be read, such as the bundle `costroid infra estimate` needs for the plan, a file in the way, such as the key `costroid gateway request` would write, a host or a service that did not answer, a directory that is no repository, a command that needs a CI job and has none, `costroid receipt` in one |

A command that exits 2 or 125 says why on standard error. `costroid` with no command prints the commands to start with there and exits 2; `costroid help` lists every command on standard output and exits 0. Every other such command's first line opens with `costroid:` and says what is wrong. Where a line follows it, the last one says what to do next: it names a command, a file or a page of this documentation. [`troubleshooting.md`](troubleshooting.md) lists the lines.

## Ctrl-C is exit 130

A command that Ctrl-C ends exits 130, whatever it was doing, as a shell reports a process that SIGINT ended. `costroid run` stops the agent first and writes the rows of what it spent, and `costroid serve` finishes its requests and exits 0. [`output.md`](output.md#ctrl-c) says more.

## SIGTERM and SIGHUP end a command

SIGTERM, which a supervisor sends, and SIGHUP, which a terminal or an SSH session sends when it closes, end a command as Ctrl-C does, and the command exits with its own code. `costroid run` stops the agent with SIGTERM, writes the rows of what it spent, and exits with the agent's code: 143 when the agent ended on that SIGTERM, as a shell reports a process SIGTERM ended. `costroid serve` finishes the requests it holds and exits 0. Costroid started under `nohup` ignores SIGHUP and runs on. [`output.md`](output.md#ctrl-c) says more.

## `costroid run` exits with the agent's own code

`costroid run` passes the agent's exit code through, so under `run` every code below 124 is the agent's: 0 when the agent finished, and whatever the agent chose when it stopped itself. Costroid's own codes there are 124 and 125. A wrong command line of `run` itself exits 125, where every other command exits 2, so that a caller never takes an agent's 2 for Costroid's.

## `costroid report --exit-on-verdict` has a code of its own

On GitLab CI, `costroid report --exit-on-verdict` ends with the verdict: 0 on `success`, 1 on `failure`, and 3 on `neutral` or when the report could not reach GitLab. The GitLab template allows the job to fail on 3 and on no other code, as [`gitlab.md`](gitlab.md) describes. Without the flag, and on GitHub Actions, `report` exits 0 once it finds a CI system, whatever the host answers.

One `neutral` verdict exits 0: a workflow that runs no agent, whose whole plan is priced and within every limit set on it. Nothing outside the job checked the figures, so the verdict stays `neutral` and the note says so. [`gitlab-infrastructure.md`](gitlab-infrastructure.md#the-exit-code-of-the-report) lists what keeps such a report at 3.

A change set or a what-if that holds no change exits 0 too, where `policy.infrastructure_increase` is the only limit set: nothing is added, so nothing can pass it. So does one whose resources all have no charge of their own. A report on a commit that left no project to plan exits 0 where the status `--plan-status` names passed.

On Azure Pipelines the flag gives the same codes. [`azure-devops.md`](azure-devops.md#what-the-comment-says) says how the pipeline turns a 3 into a warning.

With `--pull-request`, on [any other build system](other-build-systems.md#what-the-comment-says), a report that posted nothing exits 125 where it would exit 3.

## A service that refuses is exit 1 on seven commands

`costroid export`, `costroid merged`, `costroid connect`, `costroid bill`, `costroid units` and `costroid emit-otlp` exit 1 when Costroid Platform or the endpoint took the request and refused it, and the line names the refusal's code. They exit 125 when the service could not be reached. A bill that Costroid Platform's plan or one of its limits refused, 402 or 429, is a warning and exit 0, because the next run of `costroid bill` tries again.

`costroid gateway mint` and `costroid gateway close` exit 1 when a ledger of the team's own or Costroid Platform took the key's attestation or the gateway's count and refused it, and the line names the code, with the contract's sentence for it on the platform's. Before the release of 2026-11-24 a ledger's refusal exited 125. Three answers warn, and the command exits 0: a platform that does not offer the statement, 404 `NOT_FOUND`; a refusal of a run no protected branch holds, `CREDENTIAL_RUN_UNPROTECTED`, from either; and the platform's 409 `INSTALLATION_NOT_BOUND`. A server error from a ledger or the platform, and one that cannot be reached, is sent again for up to 150 s before it is named, and a 4xx never is. A ledger or a platform that cannot be reached is exit 125. When either could not take the gateway's count within that bound, close keeps the key, blocked, prints `kept`, and exits 1 or 125, so the close job run again can state the figure. When the gateway does not block the key, close warns, deletes the key before it sends, as releases before the block did, and exits 0 when the figure was taken, 1 when it was refused or still answered a server error, and 125 when it could not be reached.

## The codes of each command

| Command | `0` | `1` | `2` | `3` | the agent's own | `124` | `125` |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `costroid demo` | yes |  | yes |  |  |  | yes |
| `costroid init` | yes | the recipe this release ships breaks a rule, a defect in Costroid | yes |  |  |  | yes |
| `costroid doctor` | yes | a check that fails | yes |  |  |  | yes |
| `costroid lint` | yes | a high finding, or a medium one under `--strict` | yes |  |  |  | yes |
| `costroid run` |  |  |  |  | yes | yes | yes |
| `costroid infra` | yes |  | yes |  |  |  | yes |
| `costroid policy` | yes | a `failure` verdict | yes |  |  |  | yes |
| `costroid receipt` | yes |  | yes |  |  |  | yes |
| `costroid validate` | yes | a file that breaks the schema | yes |  |  |  | yes |
| `costroid version` | yes |  | yes |  |  |  | yes |
| `costroid report` | yes | a `failure` verdict, under `--exit-on-verdict` on GitLab CI or Azure Pipelines | yes | a `neutral` verdict but that of a whole plan within its limit, or that of a change set that changes nothing, or the host not reached, under `--exit-on-verdict` |  |  | yes |
| `costroid ingest-run` | yes |  | yes |  |  |  | yes |
| `costroid follow-up` | yes |  | yes |  |  |  | yes |
| `costroid approve` | yes |  | yes |  |  |  | yes |
| `costroid review` | yes |  | yes |  |  |  | yes |
| `costroid result` | yes | no `costroid` check is on the head commit yet | yes |  |  |  | yes |
| `costroid mcp` | yes |  | yes |  |  |  | yes |
| `costroid lint-recipes` | yes | a rejected line | yes |  |  |  | yes |
| `costroid export` | yes | the platform refused, the batch failed, or the format refused rows | yes |  |  |  | yes |
| `costroid merged` | yes | the platform refused a fact | yes |  |  |  | yes |
| `costroid connect` | yes | the platform refused | yes |  |  |  | yes |
| `costroid emit-otlp` | yes | the endpoint refused spans | yes |  |  |  | yes |
| `costroid prices` | yes | `verify`: a shard or the signature does not match, or the bundle has an older layout; `lookup`: no one price matches, or the bundle has an older layout | yes |  |  |  | yes |
| `costroid bill` | yes | the provider refused the key, its answer is no exact bill, the file of teams could not be read, or Costroid Platform refused | yes |  |  |  | yes |
| `costroid units` | yes | Costroid Platform refused the token or a day | yes |  |  |  | yes |
| `costroid reconcile` | yes | a token miss or a price miss | yes |  |  |  | yes |
| `costroid serve` | yes |  | yes |  |  |  | yes |
| `costroid keys` | yes |  | yes |  |  |  | yes |
| `costroid egress` | yes |  | yes |  |  |  | yes |
| `costroid gateway` | yes | a ledger or Costroid Platform refused a statement of a key | yes |  |  |  | yes |
| `costroid app` | yes |  | yes |  |  |  | yes |
