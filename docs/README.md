# Costroid documentation

One page per task, in the order a team meets them.

The pages follow `main`. A part marked as on `main` is not in the release the recipes pin yet: it needs a build of `main` until the next release.

## Try it

- [`comment-example.md`](comment-example.md): the comment a pull request gets, as `costroid demo --markdown` prints it.
- [`glossary.md`](glossary.md): what the words on the comment and the check mean.
- [`install.md`](install.md): install the binary, check it and write the workflow.
- [`mirror.md`](mirror.md): install from a mirror, on a runner with no outbound access.
- [`upgrade.md`](upgrade.md): move to a newer release, or take Costroid out of a repository.
- [`lint.md`](lint.md): judge the agent workflows a repository already has.

## Add it to a workflow

- [`recipes.md`](recipes.md): the workflow for each agent and CI system, and what each needs.
- [`existing-workflow.md`](existing-workflow.md): report from a `claude-code-action` or `openai/codex-action` workflow you already run.
- [`sdk.md`](sdk.md): record a program that runs an agent through its SDK.
- [`gh-aw.md`](gh-aw.md): read what a GitHub Agentic Workflows run cost.
- [`review.md`](review.md): post the agent's own answer beside the report.
- [`infrastructure.md`](infrastructure.md): estimate what a Terraform plan costs, on your machine or on each pull request.
- [`priced-resources.md`](priced-resources.md): each resource type of AWS, Azure and Google Cloud that the estimate prices, and what it leaves out.
- [`usage-file.md`](usage-file.md): state what a plan cannot, such as the gigabytes a gateway carries, with every key the file takes.
- [`many-plans.md`](many-plans.md): price a repository of many Terraform directories, where a pull request plans the ones it changes.
- [`savings.md`](savings.md): find what would cost less in the infrastructure that already runs, from its Terraform state.
- [`suggestions.md`](suggestions.md): accept a cheaper setting on the changed line of a pull request.
- [`receipt.md`](receipt.md): show your own Claude Code sessions on the pull request, apart from the run's cost.
- [`sessions.md`](sessions.md): add up what your own Claude Code and Codex sessions cost, by week, model and branch.
- [`configuration.md`](configuration.md): the keys of `costroid.yml`.
- [`security.md`](security.md): what a fork's pull request and a branch can reach.
- [`permissions.md`](permissions.md): what each recipe and the GitHub App can read and change on GitHub or GitLab.

## Require it

- [`policy.md`](policy.md): hold a pull request to budgets, a ceiling and a model list.
- [`required-check.md`](required-check.md): make the `costroid` check required on a branch.
- [`approval.md`](approval.md): let a reviewer approve a failed check.
- [`claude-approvals.md`](claude-approvals.md): require `costroid` beside Claude Approvals, one check on the change and one on its cost.
- [`gitlab.md`](gitlab.md): fail a merge request's pipeline on its cost.
- [`gitlab-infrastructure.md`](gitlab-infrastructure.md): price the infrastructure each merge request changes, with no agent.
- [`azure-devops.md`](azure-devops.md): price the infrastructure each pull request in Azure Repos changes, with no agent.
- [`github-enterprise-server.md`](github-enterprise-server.md): price the infrastructure each pull request changes on a server your company runs, with no agent.
- [`other-build-systems.md`](other-build-systems.md): price the infrastructure of each pull request from Jenkins, Atlantis or any other build system.

## Cap a run

- [`adapters.md`](adapters.md#what-the-budget-means): how each agent is read, and what each budget grade holds.
- [`gateway.md`](gateway.md): stop a request before it is paid, with a LiteLLM gateway.

## Read a figure

- [`bases.md`](bases.md): what Measured, List-equivalent and Billed promise.
- [`catalog.md`](catalog.md): where each price comes from, and the day it was read.
- [`prices.md`](prices.md): build a cloud provider's list prices into signed shards on your own machine.
- [`accuracy.md`](accuracy.md): Costroid's figures beside the provider's reports, one UTC day at a time.
- [`prompt-cache.md`](prompt-cache.md): how well a run's prompt cache worked, and what it saved.
- [`agents.md`](agents.md): read a run's result object from an agent or a script.
- [`terms.md`](terms.md): the Tokenomics Foundation's names for Costroid's figures, and where Costroid sits on its stack.

## Export

- [`export.md`](export.md): every way the rows leave Costroid, and the row contract they follow.
- [`tags.md`](tags.md): tag a run with its work item, arm or team.
- [`focus-profile.md`](focus-profile.md): write rows another FOCUS reader can merge.
- [`otlp.md`](otlp.md): send the rows as OpenTelemetry spans.
- [`connect.md`](connect.md): bind an owner to Costroid Platform.
- [`bill.md`](bill.md): bring the bill of Anthropic and OpenAI to Costroid Platform every day.
- [`unit-counts.md`](unit-counts.md): send how many orders or calls each product had, so that Costroid Platform can say what one cost.
- [`account.md`](account.md): the account page the comment links to.

## Run a ledger

- [`ledger.md`](ledger.md): host the ledger with Docker Compose or Helm.
- [`serve.md`](serve.md): what the ingest service checks, stores and answers.
- [`reconcile.md`](reconcile.md): compare a ledger with a provider's usage report.
- [`github-app.md`](github-app.md): register the GitHub App the approve button posts as.

## Verify a release

- [`verify.md`](verify.md): check a release's checksum, signature, image and provenance.
- [`performance.md`](performance.md): the performance bars, how each is measured and its last reading.

## When something fails

- [`troubleshooting.md`](troubleshooting.md): each line Costroid prints, what it means and what to do.
- [`exit-codes.md`](exit-codes.md): what each command exits with, for a script or a job.
- [`output.md`](output.md): what each command prints on standard output and on standard error, `--quiet`, and the objects `--json` prints.
