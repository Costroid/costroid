# Report from the workflow you have

A team that already runs `claude-code-action` on its pull requests, on each push or when someone writes `@claude`, can add Costroid to that workflow without replacing it. Two blocks do it: a `read` step after your Claude step, and a `report` job that waits for your job. Your step keeps its prompt, its arguments and its review, and no new secret is needed. A workflow that runs `openai/codex-action` takes the same two blocks, with the changes [below](#on-openaicodex-action).

## The two blocks

`costroid init github --existing` prints a patch that adds them. The workflow below is a review workflow as a team might already have it, after that patch. Every line above `id: claude` is the team's, and stays as it is.

1. Your Claude step gets an `id`, here `claude`, if it has none. The `read` step names it.
2. The `read` step follows your Claude step, in the same job. It reads the run's `execution_file` and keeps the rows as an artifact.
3. The `report` job's `needs:` names your job, here `review`. It posts the check and the comment.

Where the repository holds no `costroid.yml`, the patch makes one too, with every key commented out. It changes nothing until you uncomment a key, such as a budget. Of two workflows, apply the first one's patch before you print the second's.

The `OTEL_RESOURCE_ATTRIBUTES` line on the Claude step is optional, and `init` does not write it. It gives Claude Code's own telemetry the pull request's join keys, the ones `costroid run` sets for the agents it starts. [`docs/adapters.md`](adapters.md#join-attributes) says what each value is. Without it, `costroid lint` prints a `join-attributes` note.

```yaml
name: review

on:
  pull_request:
    types: [opened, synchronize]

permissions: {}

jobs:
  review:
    runs-on: ubuntu-24.04
    permissions:
      contents: read
      pull-requests: write
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          persist-credentials: false
      - name: Review with Claude
        uses: anthropics/claude-code-action@1d6de8cb0c237e7c15e9e1bdf973826ebae490cc # v1.0.248
        env:
          OTEL_RESOURCE_ATTRIBUTES: cicd.pipeline.run.id=${{ github.run_id }},cicd.pipeline.task.run.id=${{ github.job }},vcs.change.id=${{ github.event.pull_request.number }},vcs.ref.base.revision=${{ github.event.pull_request.base.sha }},vcs.ref.head.revision=${{ github.event.pull_request.head.sha }},vcs.repository.url.full=${{ github.server_url }}/${{ github.repository }}
        with:
          anthropic_api_key: ${{ secrets.ANTHROPIC_API_KEY }}
          github_token: ${{ github.token }}
          claude_args: --max-budget-usd 5
          prompt: Review this pull request.
        id: claude
      - name: Read what the run cost
        if: always() && steps.claude.outputs.execution_file != ''
        uses: Costroid/costroid/action@9ba3c01397f5dbf33f9a87a3c9619e7453d32d55 # v1.0.0-alpha.76
        with:
          stage: read
          execution-file: ${{ steps.claude.outputs.execution_file }}
          budget-usd: "5"
          claude-args: --max-budget-usd 5
          billing-account: ${{ github.repository_owner }}

  report:
    needs: review
    if: always() && github.event_name == 'pull_request'
    runs-on: ubuntu-24.04
    timeout-minutes: 5
    permissions:
      checks: write
      contents: read
      pull-requests: write
    steps:
      - uses: Costroid/costroid/action@9ba3c01397f5dbf33f9a87a3c9619e7453d32d55 # v1.0.0-alpha.76
        with:
          stage: report
          budget-usd: "5"
          agent-result: ${{ needs.review.result }}
```

`costroid lint` finds nothing in this workflow. A test runs `init --existing` on the lines above `id: claude`, applies its patch and gets this workflow back, byte for byte.

## The report job in one call

`costroid init github --existing <workflow> --report-workflow` writes the `report` job as one call to Costroid's report workflow, [`.github/workflows/report.yml`](../.github/workflows/report.yml), in place of the job with one step: the same `needs`, `if`, permissions and inputs, and `uses: Costroid/costroid/.github/workflows/report.yml@<commit> # v<release>` at the commit of the release `init` belongs to, the commit the `read` step is pinned to. The report workflow checks Costroid's repository out at that commit and runs the action from there, so the report installs the release the `read` step installed, checked by its signature. It runs on github.com alone: GitHub's [contexts reference](https://docs.github.com/en/actions/reference/workflows-and-actions/contexts) marks `job.workflow_sha`, the commit a called workflow runs at, as not available on GitHub Enterprise Server (read 2026-11-12). A recorded GitHub Actions run, 47660255884 of 2026-12-06, shows the call pinned to a release's commit, `be5e488`. Its first job ran the `read` step on a recorded Claude Code execution file, with no agent and no key, and kept the rows. The called workflow checked Costroid out at its own commit, installed the release whose tag names that commit, checked by its signature, read the kept rows, and posted the `costroid` check and the comment with the `read` step's figure, USD 0.0391529 at list (Measured) over 7 rows. No run with an agent in the calling job has been recorded through the call, and none from a fork's pull request, so the job with one step stays the default. The workflow hands the action its commit as `release-commit`, which the action reads before its own path and `github.action_ref`, so the install does not rest on `github.action_ref`, which that run shows empty for an action run from a checkout.

On the workflow above, the job reads:

```yaml
  report:
    needs: review
    if: always() && github.event_name == 'pull_request'
    permissions:
      checks: write
      contents: read
      pull-requests: write
    uses: Costroid/costroid/.github/workflows/report.yml@9ba3c01397f5dbf33f9a87a3c9619e7453d32d55 # v1.0.0-alpha.76
    with:
      budget-usd: "5"
      agent-result: ${{ needs.review.result }}
```

A test runs `init --existing --report-workflow` on the same lines and gets this job back, byte for byte. `costroid lint` finds nothing in the workflow with this job in place of the other.

## What changes and what does not

Your job keeps the permissions you gave it. The `read` step runs inside it and asks for nothing more. If your job can write to the pull request, so can an injected agent, as before.

The `report` job holds `checks: write` and `pull-requests: write`, and runs nothing your pull request wrote. It reads `costroid.yml` from the base branch.

Your job wrote the rows, so the comment says the figures are unchecked.

## The first pull request

A `claude-code-action` step with no `github_token` signs in as the Claude GitHub App. The App's sign-in refuses a workflow file that differs from the one on the default branch, and the action then ends without starting Claude ([its source](https://github.com/anthropics/claude-code-action/blob/main/src/github/token.ts), read 2026-12-21). So the pull request that adds the two blocks shows no figure, and its comment says that the App refused the run. Merge it, and the next pull request shows one.

The step above passes `github_token: ${{ github.token }}`, so it runs on that first pull request too. It then needs no `id-token: write`, which `costroid lint` flags on an agent's job, and its comments come from `github-actions[bot]`. They need `pull-requests: write` on the job.

## Hold each run to a cap

`--max-budget-usd` in `claude_args` makes Claude Code stop a run once its own estimate of the run's cost passes that figure in USD. It checks between requests, so the request that crosses the cap still runs and is still paid. [`docs/adapters.md`](adapters.md#what-the-budget-means) says what each grade holds.

The `read` step cannot see your step's inputs, so the patch tells it the cap: `budget-usd` is the cap in USD, and `claude-args` is your step's `claude_args`, word for word. The step runs `costroid ingest-run --from execution-file=F --cap-usd N --claude-args TEXT`, which checks the run against that cap and writes it into the run's result object. The `report` job reads the cap from that object. Its own `budget-usd` is read only when the `read` step left no result object.

`init` writes the same cap in four places: `claude_args`, `claude-args` and both `budget-usd` inputs. To change the cap, change all four. It adds `--max-budget-usd 5` to `claude_args` that hold no cap, and `--budget-usd` names another amount in USD, such as `--budget-usd 2.50`. When it cannot read `claude_args`, it leaves them as they are and the patch states no cap: add the four lines by hand, as the example above shows them.

The run's grade then reads `agent-flag` when the run stopped at that cap, or ended under it by Claude Code's own total. It reads `none`, with the reason, when `budget-usd` and the flag differ, when `claude-args` holds no `--max-budget-usd`, or when the run passed the cap without a stop. Without `budget-usd` it reads `none`, because Costroid did not start the run.

`costroid lint` prints a note for a `claude-code-action` step whose `claude_args` hold no `--max-budget-usd`.

## On `openai/codex-action`

`costroid init github --existing` writes the same two blocks into a workflow that runs `openai/codex-action`. The `read` step reads the run from the step's `codex-home` in place of an execution file, so the step needs a `codex-home` made for the job under `runner.temp`.

A step that sets no `codex-home` gets one, as [`recipes/github-codex-action.yml`](../recipes/github-codex-action.yml) has it: the patch adds a step before yours that makes `${{ runner.temp }}/codex-home`, and gives your step that `codex-home`. The new step also writes `otel.log_user_prompt=false` to Codex's config there, so Codex's own telemetry leaves the prompt out. A step that sets its own `codex-home` keeps it, and the `read` step reads that one. A `codex-home` the `read` step cannot read, such as one built from your step's own `env`, makes `init` stop and say so.

`init` gives the step the id `codex` if it has none. On a step that sets only `openai-api-key` and `prompt`, the patch reads:

```diff
       - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
         with:
           persist-credentials: false
+      # Costroid reads the run from this directory once the action ends. It is
+      # made for this job, so every rollout file in it is this job's.
+      - name: Make the Codex home
+        env:
+          CODEX_HOME: ${{ runner.temp }}/codex-home
+        run: |
+          mkdir -p "$CODEX_HOME"
+          echo 'otel.log_user_prompt=false' >"$CODEX_HOME/config.toml"
       - name: Run Codex
         uses: openai/codex-action@bdf19a4a223ec2549a3e2274a0cf61556bc07675 # v1.13
         with:
           openai-api-key: ${{ secrets.OPENAI_API_KEY }}
           prompt: Review this pull request.
+          codex-home: ${{ runner.temp }}/codex-home
+        id: codex
+      - name: Read what the run cost
+        if: always() && steps.codex.outcome != 'skipped'
+        uses: Costroid/costroid/action@9ba3c01397f5dbf33f9a87a3c9619e7453d32d55 # v1.0.0-alpha.76
+        with:
+          stage: read
+          codex-home: ${{ runner.temp }}/codex-home
+          billing-account: ${{ github.repository_owner }}
```

A test runs `init --existing` on such a workflow and holds this block to the start of the patch it prints, line for line.

The step runs `costroid ingest-run --from codex-home=D --since T`, where `T` is when the job started, so a file an earlier job left in that directory is not read. The `report` job is the one above. `openai/codex-action` holds no cap Costroid can read, so the run's grade reads `none`. The action takes only an API key, so the rows read `measured`.

The optional `OTEL_RESOURCE_ATTRIBUTES` line goes on your Codex step in the same way, under its `env`.

## Which events report

`costroid report` posts for a run that one of these events starts:

| Event | What it is |
| ----- | ---------- |
| `pull_request` | A push to a pull request |
| `issue_comment` | A comment under a pull request, such as `@claude add a test` |
| `pull_request_review_comment` | A comment on a line of its change |
| `pull_request_review` | A review |
| `issues`, and `issue_comment` on an issue | An issue that a person opens, assigns or labels, or a comment on one. [A run that an issue starts](#a-run-that-an-issue-starts) has more |

The second, third and fourth come from a person who writes on the pull request, so the report treats them in its own way:

- **Who counts.** Anyone can comment on a public repository. The report asks GitHub whether the person who started the run may write to the repository. If not, or if GitHub does not answer, it posts nothing and says why in the job's log.
- **Which commit.** The event names no commit, or an older one, and the agent may have pushed since. The report asks GitHub for the pull request's head when it posts, and puts the check there. It never checks that commit out.
- **Which limits.** It reads `costroid.yml` from the default branch, whichever branch the pull request merges into.
- **A comment that starts no agent.** The run leaves no rows, and the report posts nothing. The check and the comment of the last run stay.

Each run posts its own check, and GitHub shows the last one. So a run keeps a failure that [another run](required-check.md#a-failed-check-stays-failed) posted on the same commit, and one that a comment or a review starts keeps what an earlier report said of the same commit:

- **A failed check stays failed.** One cheap comment does not clear it. The comment on the pull request links the check that failed and names the rules it broke. A push of yours makes a new commit, which is judged by itself, and [an approval](approval.md) clears the check as it does any other.
- **The infrastructure estimate stays.** Such a run makes no plan, so the comment states the estimate of the report that has one, with a link to it. The limits on the infrastructure read as they did there. Where the plan [moves the price of use](infrastructure.md#what-a-change-does-to-the-price-of-use), the comment still says so.
- **What a change to manifests asks of the cluster stays.** Such a run renders no manifests either, so the comment holds [what the pods ask for](infrastructure.md#say-what-a-kubernetes-change-asks-for) as the earlier report said it, with a link to that report.

When GitHub does not say what the earlier check concluded, nothing is posted, so the failed check stays in its place.

### A push by the agent itself

An agent that a comment started can push to the pull request. GitHub starts no workflow for a push made with the job's own token, so no plan runs on that commit. The newest commit then has no infrastructure estimate, and the report says so.

- **The title.** Where `costroid.yml` sets an infrastructure limit, it opens "Not decided: this commit has no infrastructure estimate". It never reads "Within budget" because the run alone was cheap.
- **The comment** links the last estimate of the pull request, with its commit, its amount and each limit it broke.
- **An infrastructure limit that failed stays failed.** When the last estimate broke one, the check on the agent's commit fails too, and its title opens "Failed by an infrastructure limit on an earlier commit". The agent's push alone does not clear it.

Two things end that failure:

1. **A plan of this commit.** Push a commit of your own, or close the pull request and open it again. Either starts your `pull_request` workflow, and its report is judged by itself.
2. **An approval.** [A reviewer approves the commit](approval.md), as for any failed check. The approval is of that commit alone, so the agent's next push needs another.

It ends too when `costroid.yml` on the default branch no longer sets the limit. A limit on the run is another matter: it is judged on each run, and never carried to the next commit. A limit that the warn-only period held to a warning is not carried either.

To have an estimate of the agent's own commit, make the plan in the agent's job, after its step, as [a plan in a run that a comment starts](infrastructure.md#a-plan-in-a-run-that-a-comment-starts) shows. An estimate made there can clear the failure, because that job can write any row. Where the limit must hold, keep the plan in a job of its own.

A comment starts your workflow as the default branch has it. So merge the patch first, and the next comment shows a figure. `costroid init --existing` says so.

A run on any other event is not reported: `report` posts nothing there, and one line says why. `costroid lint` judges those workflows too.

Where a comment or a review can start your workflow, the patch's report job runs on those events too, and only when your agent's job ran. So a comment that starts no agent starts no report job either.

A workflow that got its patch from an earlier release reports pushes alone, and `init` does not change it again. Move its pins, and give its report job this `if`, with your agent's job in place of `review`: `always() && (github.event_name == 'pull_request' || needs.review.result != 'skipped' && (github.event.issue.pull_request || needs.review.outputs.agent-branch || startsWith(github.event_name, 'pull_request_review')))`. Where an issue can start it, add [the two lines](#a-run-that-an-issue-starts) too.

A fork's pull request receives no secrets on `pull_request`, so your Claude step has no key there, and the fork's token cannot post the check. [`recipes/github-follow-up.yml`](../recipes/github-follow-up.yml) posts it from your repository. It watches the workflow named `costroid`, so put your workflow's `name` in its `workflows:` list. [`docs/recipes.md`](recipes.md#a-forks-pull-request) says more.

## A run that an issue starts

Somebody writes `@claude` on an issue. The action makes a branch, pushes to it and answers with a link that opens a pull request. No pull request exists while the run goes on, so there is none to comment on.

The report puts the check on the branch's newest commit. GitHub keeps a check with its commit, so the pull request has the check when somebody opens it. The first report on the pull request writes the comment, and its total counts the issue's run.

Two lines hand the branch on, and `costroid init github --existing` writes both where an issue can start your workflow:

- In your agent's job: `agent-branch: ${{ steps.claude.outputs.branch_name }}` under `outputs`.
- In the `report` job: `agent-branch: ${{ needs.review.outputs.agent-branch }}` beside `agent-result`.

The rules of a comment on a pull request hold here too: the person who started the run must be able to write to the repository, and `costroid.yml` comes from the default branch. The run's own budget is judged on the branch. The pull request's budget is judged by the first report on the pull request, which judges its own run and not the issue's: a failed check on the branch's commit gives way to it.

Nothing is posted, and one line in the log says why, when:

- the run made no branch, or a branch with no commit of its own;
- the branch is the default branch, or is not in this repository;
- the commit has a `costroid` check already, so no run lays its check over another's.

A run that only answers on the issue belongs to no pull request. Its cost is in the job's summary and in the `costroid-rows` artifact. `openai/codex-action` makes no branch, so the patch hands none on there.

## Add a Terraform plan

`costroid init github --agent none` finds this workflow and prints a second patch. It adds a job that plans and prices your Terraform, and the one comment then states both costs. [Beside an agent's workflow](infrastructure.md#beside-an-agents-workflow) shows it.

## On a Claude subscription

A workflow that signs Claude in with `claude_code_oauth_token` in place of `anthropic_api_key` reports the same way. On Pro and Max, `claude setup-token` prints that token ([setup.md](https://github.com/anthropics/claude-code-action/blob/v1.0.248/docs/setup.md) of `claude-code-action`). `costroid init github --agent claude-code-action --auth subscription` writes such a workflow where you have none. The run's execution file states how it was billed in `apiKeySource`. A value that names a key reads `measured`. Any other value reads `list_equivalent`: the tokens priced at the API's list rate, which says what the run would cost on a key, and the comment prints "not billed" beside the amount. A recorded run on a subscription's token, `claude-code-action` v1.0.248 on 2026-11-11, reads `list_equivalent`, and the comment says so beside its figure ([`docs/adapters.md`](adapters.md)). [`docs/bases.md`](bases.md) defines both bases.

`costroid lint` prints a note for a subscription's token. A note fails nothing.

## Check your workflows

```sh
costroid lint
```

[`docs/lint.md`](lint.md) lists what it checks.
