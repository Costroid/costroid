# Costroid

Costroid is the cost check for pull requests. An agent's own cost figure is an estimate, so Costroid prices the run's tokens from a pinned, [dated catalog](docs/catalog.md) and posts the figure, with its basis, on the pull request. A recorded run on 2026-11-07:

```text
Within budget, by the job's own figures: this run cost USD 0.0391529 at list
(Measured) of the USD 5.00 run budget. Nothing outside the job checked the
figures, so the check is neutral.
```

[The whole comment](docs/comment-example.md) is one page.

## Install

On Linux or macOS, with `curl`:

```sh
curl -fsSLO https://github.com/Costroid/costroid/releases/download/v1.0.0-alpha.49/costroid-install.sh
cat costroid-install.sh
sh costroid-install.sh
```

The script checks the release's signature and checksum, then puts one binary in `$HOME/.local/bin`. [`docs/install.md`](docs/install.md) installs it by hand, with Go, or runs it from the image.

## First commands

They need no key and spend nothing:

```sh
costroid demo                  # the whole comment a pull request gets, from a recorded run
costroid demo --state capped   # a run stopped at its cap; also failure and skipped
costroid demo --markdown       # the same comment as the Markdown the report posts
costroid demo --out rows.jsonl # the recorded run's rows, for costroid policy --rows rows.jsonl
```

## Try it on a pull request

You need a repository on GitHub, the GitHub CLI signed in, and an Anthropic API key. `init` prints the commands left, and `--pr` runs them:

```sh
costroid init github --agent claude
gh secret set ANTHROPIC_API_KEY
git switch -c try-costroid
git add .github/workflows/costroid.yml costroid.yml
git commit -m "Add the costroid check"
git push --set-upstream origin try-costroid
gh pr create --fill
```

The first comment says `No budget set`: a budget in `costroid.yml` applies once the file is merged.

## Without installing anything

1. Copy a recipe to `.github/workflows/costroid.yml`: [`github-claude-code-action.yml`](recipes/github-claude-code-action.yml), capped at USD 5 a run, or [`github-codex-action.yml`](recipes/github-codex-action.yml), uncapped.
2. Set its one secret, `ANTHROPIC_API_KEY` or `OPENAI_API_KEY`.
3. Open a pull request.

Costroid's action installs its own binary. On a private repository, [`harden-runner`](docs/recipes.md#egress-in-the-agents-job) limits egress only with StepSecurity's subscription.

## Add it to the workflow you have

Already on `claude-code-action`, or on `openai/codex-action`:

```sh
costroid lint                  # judges the agent workflows in .github/workflows
costroid init github --existing .github/workflows/claude.yml > costroid.patch
git apply costroid.patch
```

[The patch](docs/existing-workflow.md) adds a `read` step and a `report` job.

## A run on your machine

With Claude Code installed and signed in:

```sh
costroid run --budget-usd 5 --out rows.jsonl -- claude -p "Fix the failing test."
costroid report --preview --rows rows.jsonl
```

`run` prints, for a recorded subscription run:

```text
costroid: running claude-code under a cap of USD 5.00
costroid: claude-code, 4 requests
costroid: 19 rows in rows.jsonl, catalog 0.4.8, and the result object in rows.run.json
costroid: USD 0.001619725 at list (List-equivalent, not billed)
costroid: cap USD 5.00 (client-side estimate, can pass the cap)
costroid: note: BillingAccountId reads unknown: pass --billing-account or set COSTROID_BILLING_ACCOUNT
```

Each row is one request's token class, such as `"SkuMeter":"input_uncached"`.

## Price a Terraform plan

What will the plan cost a month, and what does the change add? Costroid answers from the cloud providers' price lists. AWS's and Azure's need no account and no key:

```sh
terraform plan -out=plan.bin && terraform show -json plan.bin > plan.json
costroid prices build --for-plan plan.json --out prices
costroid infra estimate --plan plan.json --prices prices
```

It prints a line for each charge. For an `m7i.large` server with a 30 GB disk and a NAT gateway in Frankfurt, at the prices AWS listed on 2026-12-22, it ends:

```text
USD 135.102 a month for 2026-12 (744 hours), USD 0.00 before the change, from price bundle 0b1de62dcc2918d0.
6 parts are left out, and no figure here holds their cost: stderr names each.
```

A part left out depends on use, such as the data the gateway carries, until you state it. [`docs/infrastructure.md`](docs/infrastructure.md) starts from an empty directory, and puts the figure on a pull request.

## More

[`docs/`](docs/README.md) lists every task. In Claude Code, install the plugin:

```text
/plugin marketplace add Costroid/costroid
/plugin install costroid@costroid
```

## Licence

Apache-2.0. The CLI, the gate, the ledger schema, the plan schema, the FOCUS tag convention, the price catalog and the policy packs stay Apache-2.0 and are never relicensed. Contributions are under the [Developer Certificate of Origin](https://developercertificate.org/).
