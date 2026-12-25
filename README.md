# Costroid

Costroid is the cost check for pull requests: it can [hold a merge](docs/required-check.md) over your budget, [compare its figures](docs/reconcile.md) with your provider's cost report and keep its ledger [on your own server](docs/ledger.md). Each pull request shows what its run of Claude Code, Codex or another coding agent cost, in GitHub Actions or GitLab CI. It also [prices a Terraform plan](#price-a-terraform-plan).

An agent's own cost figure is an estimate, so Costroid prices the run's tokens from a pinned, [dated catalog](docs/catalog.md). A recorded run on 2026-11-07:

```text
Within budget, by the job's own figures: this run cost USD 0.0391529 at list
(Measured) of the USD 5.00 run budget. Nothing outside the job checked the
figures, so the check is neutral.
```

A neutral check is grey and blocks no merge. It is never green, because the agent's own job wrote the figures. Over a budget you set, it warns for the first days, then fails. See [the whole comment](docs/comment-example.md) and [what its words mean](docs/glossary.md).

Costroid is free, open source, in pre-release and needs no account. Your provider bills the agent's tokens.

## Install

On Linux, macOS or Windows with WSL:

```sh
curl -fsSLO https://github.com/Costroid/costroid/releases/download/v1.0.0-alpha.64/costroid-install.sh
cat costroid-install.sh
sh costroid-install.sh
```

The script checks the release's signature, then puts one binary in `$HOME/.local/bin`. [`docs/install.md`](docs/install.md) has other ways.

## First commands

They need no key and spend nothing:

```sh
costroid demo                  # the whole comment a pull request gets, from a recorded run
costroid demo --state capped   # a run stopped at its cap; also failure and skipped
```

## Try it on a pull request

Claude Code reviews each push, and Costroid posts the cost. Already running an agent? [Add Costroid to its workflow](#add-it-to-the-workflow-you-have).

You need a GitHub repository, the GitHub CLI signed in, and an Anthropic API key. Each push runs Claude Code on that key, and stops past USD 5. From the repository's root:

```sh
costroid init github --agent claude --pr
```

On a Claude subscription, pass `--agent claude-code-action --auth subscription`, and paste the token `claude setup-token` prints.

It asks whether to post the review, writes the workflow and [`costroid.yml`](docs/configuration.md), asks for the key, opens a pull request and prints the comment's address. Without `--pr` it only writes files. On GitLab:

```sh
costroid init gitlab --agent claude   # writes the pipeline's template, and names the two CI/CD variables to set and the push that is left
```

The first comment says `No budget set`. To hold the check to one, set `policy.run_budget_usd` in `costroid.yml` below the cap, and merge it.

## Without installing anything

1. Copy [`github-claude-code.yml`](recipes/github-claude-code.yml), or [`github-codex.yml`](recipes/github-codex.yml) for Codex, to `.github/workflows/costroid.yml`.
2. Set its one secret, `ANTHROPIC_API_KEY` or `OPENAI_API_KEY`. Each push spends on it, and stops past USD 5.
3. Open a pull request.

On private repositories, [`harden-runner`](docs/recipes.md#egress-in-the-agents-job) limits egress only with StepSecurity's subscription.

## Add it to the workflow you have

Already on `claude-code-action` or `openai/codex-action`:

```sh
costroid lint                           # judges the agent workflows in .github/workflows
costroid init github > costroid.patch   # finds the workflow that a pull request starts
git apply costroid.patch
```

[The patch](docs/existing-workflow.md) adds a `read` step, a `report` job and, where your Claude step has no cap, one of USD 5.

It also reports runs [that `@claude` comments start](docs/existing-workflow.md#which-events-report).

## A run on your machine

With Claude Code installed and signed in:

```sh
costroid run --budget-usd 5 --out rows.jsonl -- claude -p "Fix the failing test."
costroid report --preview --rows rows.jsonl
```

A recorded subscription run prints:

```text
costroid: running claude-code under a cap of USD 5.00
costroid: claude-code, 4 requests
costroid: 19 rows in rows.jsonl, catalog 0.4.9, and the result object in rows.run.json
costroid: USD 0.001619725 at list (List-equivalent, not billed)
costroid: cap USD 5.00 (client-side estimate, can pass the cap)
costroid: note: BillingAccountId reads unknown, which is fine on your own machine: a ledger needs --billing-account or COSTROID_BILLING_ACCOUNT
```

Each row is one request's token class: `"SkuMeter":"input_uncached"`.

## Price a Terraform plan

```sh
terraform plan -out=plan.bin
terraform show -json plan.bin > plan.json
costroid infra estimate --plan plan.json # each charge, the month before the change and after it; AWS and Azure need no key
costroid init github --agent none       # the same on each pull request, with no agent; gitlab and azure too
                                        # CloudFormation, SAM, the CDK, Bicep and Pulumi: init finds which you use
```

For [a server and NAT gateway](docs/infrastructure.md#a-first-figure), 2026-12-22:

```text
USD 135.102 a month for 2026-12 (744 hours): the change adds USD 135.102 to the USD 0.00 before it, from price bundle 0b1de62dcc2918d0.
6 parts are left out, and no figure here holds their cost: stderr names each.
```

[What already runs](docs/savings.md):

```sh
terraform show -json | costroid infra savings -  # the settings that do the same for less; the state stays on your machine
```

## More

[`docs/`](docs/README.md) lists every task. In Claude Code:

```text
/plugin marketplace add Costroid/costroid
/plugin install costroid@costroid
```

## Licence

Apache-2.0. The CLI, the gate, the ledger schema, the plan schema, the FOCUS tag convention, the price catalog and the policy packs stay Apache-2.0 and are never relicensed. Contributions are under the [Developer Certificate of Origin](https://developercertificate.org/).
