# Read Costroid's figures in the Tokenomics Foundation's terms

The Tokenomics Foundation publishes names and definitions for the figures of AI spend, under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). Where Costroid shows a figure or a fact the Foundation names, these docs use the Foundation's name and definition. Each definition below states its source and what Costroid changed. Every source was read on 2026-12-15.

Three of Costroid's terms stay its own, each a closed list of values: the cost basis ([`docs/bases.md`](bases.md)), the attribution grade, `exact`, `windowed` or `unattributed` ([`docs/serve.md`](serve.md#what-the-token-decides)), and the enforcement grade ([`docs/adapters.md`](adapters.md#what-the-budget-means)).

## Where Costroid works

The Foundation's stack numbers the layers of AI spend from L0, energy, to L6, demand. Costroid works at two of them. At L5, AI access and control, it holds a run to its budget and attributes each request to a repository, a pull request and a credential. At L6, demand and entry points, it records which agent asked, from which CI run, for which pull request. It serves, routes and selects no model, so L0 to L4 are outside it.

Definition adapted from "The Seven-Layer Tokenomics Stack", Tokenomics Foundation, CC BY 4.0, https://www.tokeneconomics.com/projects/the-seven-layer-tokenomics-stack/. Changed: the layers are named and not described, and L5 and L6 are cut to what Costroid does at each.

## Cost per agent run

> Spend for one complete agent run of a task, the natural unit once workflows stop being single calls.

The comment's figure for a run is this figure, and so is the amount `costroid run` prints. It holds every request of the run, a subagent's and a [nested session](adapters.md#nested-sessions)'s included, priced at list from the pinned catalog. A run that its cap stopped is still one run.

Definition adapted from "AI Tokenomics Terminology and KPIs", Tokenomics Foundation, CC BY 4.0, https://www.tokeneconomics.com/projects/terminology-kpis/. Changed: Costroid states one figure per currency and per cost basis, at list price.

## Cost per task, every attempt counted

> Total cost divided by every attempt at a real task, successes and failures alike, so retries are priced in rather than averaged away.

Costroid's task is the pull request. Its total counts every run of the agent on the pull request: the run each push starts, and each re-run of the agent's job. A run on a commit that a force push has replaced since counts too. A pull request that took three runs costs three runs. The comment states the total under the run's figures, per currency and basis, and the `pr_budget` rule holds it to a budget ([`docs/policy.md`](policy.md#the-rules)).

Definition adapted from "AI Tokenomics Terminology and KPIs", Tokenomics Foundation, CC BY 4.0, https://www.tokeneconomics.com/projects/terminology-kpis/. Changed: Costroid states the total for one pull request, not an average over tasks.

## Concurrency caps

> Limits on simultaneous in-flight requests, which cap agent fan-out.

A gateway key's parallel-request limit is one. `costroid gateway mint --max-parallel-requests` sets it, to 1 unless it is given, and the gateway recipe passes 1. The limit also sets how far a run can pass its budget: the bound grows with it ([`docs/gateway.md`](gateway.md#what-the-rows-say)).

Definition adapted from "AI Tokenomics Terminology and KPIs", Tokenomics Foundation, CC BY 4.0, https://www.tokeneconomics.com/projects/terminology-kpis/. Changed: the cap is on one run's key, not on an account.

## Step and turn budgets

> Hard caps on how many steps an agent may take within a turn and how many turns a run may span, the main defence against an agent spending without bound. A step is one cycle of the agent loop, a single model call and the tool calls it requests; a turn runs from one input to its response and includes every step taken.

Costroid sets neither. Its budget caps what a run costs. An agent's own limit on its loop, such as Claude Code's `--max-turns`, is a budget of this kind: it bounds how many times the loop runs, and never what one pass costs ([`docs/recipes.md`](recipes.md#claude-code-action)).

Definition adapted from "AI Tokenomics Terminology and KPIs", Tokenomics Foundation, CC BY 4.0, https://www.tokeneconomics.com/projects/terminology-kpis/. Changed: nothing in the definition. The text after it says how Costroid's cap differs.

## Unlinked

In the VEST Schema, usage that joins no task or outcome, because the work was abandoned or the link was never recorded, is unlinked.

A Costroid row is unlinked when it names no pull request: a row from a run on a push, a GitLab row in a ledger, or a row whose pull request the CI token could not prove ([`docs/serve.md`](serve.md#what-the-token-decides)). The ledger's per-PR view leaves such rows out.

VEST counts both unlinked cost and the cost of a pull request closed without a merge as scrap, and Costroid names them apart, as unlinked and unmerged, and calls neither scrap nor waste.

Definition adapted from "Value Evidence for Spend and Telemetry (VEST) Schema", version 0.3, Tokenomics Foundation, CC BY 4.0, https://www.tokeneconomics.com/projects/vest/schema/. Changed: the link Costroid reads is to a pull request, rows carry no `UNLINKED` value, and Costroid counts no scrap.

## Gate 1 and Gate 2

In the VEST Schema, Gate 1 asks whether a task's deliverable passed technical verification, such as compiling or passing CI tests. Gate 2 asks whether the shipped result held through its settlement window, with no rollback, reopened ticket or customer failure.

The Foundation's paper "Measuring AI Value in Software Engineering" takes the pull request as the task, checked by its automated tests when it merges. Read that way, a merge is the pull request's pass of Gate 1, and a [merge fact](export.md#merge-facts) records it: the pull request merged, at that instant, as that commit. The fact does not say which checks the merge required. The branch's own rules decide that. For Gate 2 it records one thing: that a later pull request says it [reverts](export.md#reverts) this one. That is the author's word, and it does not make a pull request that nobody reverted a pass of Gate 2. Costroid records no release, no reopened ticket, no failure at a customer and no rollback made without a pull request.

The `costroid` check, which these docs also call the gate, is neither. It holds what a run cost to a policy, and judges nothing about the work.

Definitions adapted from "Value Evidence for Spend and Telemetry (VEST) Schema", version 0.3, Tokenomics Foundation, CC BY 4.0, https://www.tokeneconomics.com/projects/vest/schema/, with the task from "Measuring AI Value in Software Engineering", Tokenomics Foundation, CC BY 4.0, https://www.tokeneconomics.com/projects/measuring-ai-value-in-software-engineering/. Changed: for a pull request, Gate 1 is read as its merge.

## Merged share, unmerged cost and cost per merged pull request

The VEST Schema names three figures for tasks that end. Task Technical Yield is the share of attempted tasks that passed Gate 1. Scrap Rate is the share of a workload's cost that went to unlinked usage and to tasks that did not pass, and the unlinked part is reported on its own line. Cost per Qualified Task divides the workload's whole cost by the tasks that passed, so the cost of the ones that failed is in it.

Costroid Platform reads them per agent, repository and currency, over a window of days, from [merge facts and closures](export.md#closures-and-sweeps):

- The **merged share** is the pull requests that merged in the window, out of those that merged or closed without a merge in it. A pull request still open is pending and counts in neither part. The share is shown only up to the instant the sweeps cover without a gap, because without a sweep a pull request closed without a merge cannot be told from one whose closure never arrived. A pull request that ended after that instant counts as pending.
- The **unmerged cost** is what the agent's runs cost on the pull requests that closed without a merge in the window. Every run of such a pull request counts, also one before the window.
- The **cost per merged pull request** is the merged and unmerged cost together, divided by the pull requests that merged. Its label says the unmerged cost is in it. It is withheld whenever the share is.
- The **unlinked cost**, of rows that name no pull request, is a line of its own and is in none of the three.

Definitions adapted from "Value Evidence for Spend and Telemetry (VEST) Schema", version 0.3, Tokenomics Foundation, CC BY 4.0, https://www.tokeneconomics.com/projects/vest/schema/. Changed: the task is the pull request and Gate 1 its merge; Task Technical Yield is named merged share; the cost Scrap Rate counts is split into unmerged and unlinked cost; cost per merged pull request divides the cost of the pull requests that ended in the window, not the workload's whole cost, so unlinked and pending cost stay out of it.

## Early and late binding

In the VEST Schema, an automated pipeline can stamp the task and outcome ids on its telemetry while it runs. That is early binding. Interactive work has its ids joined afterwards, which is late binding.

Costroid binds early in CI. `costroid run` and `costroid ingest-run` write the repository, the pull request, the head commit and the CI run on every row of the run, in the job that ran the agent. It binds late in two places. A receipt joins a developer's own sessions to a pull request when the author posts it, after the work ([`docs/receipt.md`](receipt.md)). The Schema's own example of late binding is an engineer working in an IDE before a pull request exists, which is the work a receipt counts. A merge fact joins a pull request's rows to its merge, after the runs.

Definition adapted from "Value Evidence for Spend and Telemetry (VEST) Schema", version 0.3, Tokenomics Foundation, CC BY 4.0, https://www.tokeneconomics.com/projects/vest/schema/. Changed: the ids are Costroid's own tags, such as `costroid/pr`, and not VEST's task and outcome ids.

## No growth class on a run

The Big-T paper sorts workloads by how their token use grows as usage, complexity or autonomy grows. Its classes run from T(1) to T(∞), unbounded. The paper calls itself a thinking tool, not a formal system.

Costroid labels no run with a class. A class describes how spend grows across many runs, and one run cannot show it. A label that no measurement backs would be a figure with no basis. One reading carries over. The paper places its unbounded cases in production systems that have no circuit breaker, and a run whose enforcement grade is `none` has none: nothing stops it at its budget.

Definition adapted from "Big-T Notation Paper: A Framework for Token Efficiency", Tokenomics Foundation, CC BY 4.0, https://www.tokeneconomics.com/projects/big-t-notation-paper/. Changed: Costroid applies no class, and reads the unbounded case as an enforcement grade of `none`.
