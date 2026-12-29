# Configure a repository

`costroid.yml` sits at the repository's root. Every key is optional, and a repository with no file gets the defaults. The report reads it at the head of the pull request's base branch, or a GitLab merge request's target branch, when it runs, so a change cannot alter its own setting.

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/Costroid/costroid/v1.0.0-alpha.76/costroid.schema.json
comment:
  show_cost: false
```

| Key                 | Default | What it does                                                                                                                                               |
| ------------------- | ------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `comment.show_cost` | `true`  | Off, a public repository's comment and job summary show the verdict and what held the run to its cap, without amounts or token counts. The rows, the check run's machine block and the action's outputs keep them. A private repository always prints them, and a GitLab project set to internal counts as private |
| `comment.receipts` | `true` | Off, a report reads no receipt of developer-machine sessions, whatever the workflow's `receipts` input says: a receipt the pull request's author posts is refused for `receipts_off`, and none of its sessions is read. On, a report reads one only where the workflow sets `receipts: "true"`. [`docs/receipt.md`](receipt.md) says what a receipt holds |
| `comment.opportunities` | on a private repository | Whether a report that priced a Terraform plan asks Costroid Platform which savings opportunities name a resource the change touches, and says so. Not set, it does on a repository known to be private and on no other. `true` turns it on for a public repository, whose comment then says what your bill holds and whose artifact then holds the resources' ids. `false` turns it off everywhere. [`docs/infrastructure.md`](infrastructure.md#savings-opportunities) says what it asks. |
| `comment.cheaper_settings` | `true` | Whether the comment names a cheaper setting for a resource the pull request changes. It decides the same for [the data charges a free endpoint ends](infrastructure.md#data-that-a-free-endpoint-carries). `false` turns every one off. A mapping with `except` leaves out the addresses it lists, up to 200, each without an index or with a `*` at its end. [`docs/infrastructure.md`](infrastructure.md#leave-one-out) shows it. |
| `comment.suggestions` | `false` | On GitHub, whether a report also offers a cheaper setting as a suggestion on the changed line of a `.tf` file. An open suggestion holds a merge back where the branch asks for resolved conversations. [`docs/infrastructure.md`](infrastructure.md#accept-one-on-the-line) says when one is made. |
| `policy.run_budget_usd` | none | The budget each run is held to, in USD, such as `5` or `"5.00"`. Unset, the rule does not run |
| `policy.max_run_cost_usd` | none | A ceiling on one run's cost at list, in USD. Unset, the rule does not run |
| `policy.max_increase_usd` | none | How far a run may cost more than the median of this agent's 10 or more runs on merged pull requests, in USD. Unset, the rule does not run |
| `policy.max_increase_percent` | none | The same increase, in percent of the median, such as `25` or `"12.5"`. Unset, the rule does not run |
| `policy.max_p95_factor` | none | How many times the P95 of this agent's latest 20 runs on merged pull requests a run may cost, such as `2` or `"1.5"`, at least 1 and below 10000. With fewer than 20 runs the rule does not run. Unset, the rule does not run |
| `policy.pr_budget_usd` | none | The budget a pull request's runs are held to together, in USD. Unset, the rule does not run |
| `policy.monthly_budget_usd` | none | The budget the runs on the repository's pull requests are held to together over a calendar month, in USD. The month's total then stands in every check, and on GitLab in every note, which everybody can read on a public repository. [`docs/policy.md`](policy.md#the-monthly-budget) says what counts. Unset, the rule does not run |
| `policy.infrastructure_budget` | none | What each infrastructure estimate for a calendar month may reach, as `amount` and `currency`, both required: a plain decimal and an ISO 4217 code such as `USD`. Only an estimate in that currency is compared, and none is converted. Unset, the rule does not run. |
| `policy.infrastructure_increase` | none | How much a change may add to each of those estimates, as `amount` and `currency`, both required. `0` lets no change add cost. Unset, the rule does not run. |
| `policy.models` | none | The models a run may use: exact model ids, or prefixes that end in `*`. Unset, the rule does not run |
| `policy.enforce` | `false` | `true` ends the warn-only period now, so a run over a limit fails the check |
| `policy.auto_demote` | `true` | `false` keeps every rule as written. Otherwise `costroid serve` lowers a cost rule's failure to a warning for 30 days once reviewers approved more than one in five of the latest pull requests it failed, as its own ledger recorded them. No rule is demoted without a ledger. [`docs/policy.md`](policy.md#demotion-by-the-override-rate) says how |
| `policy_pack` | none | The path of a Rego file of the repository's own rules, from the repository's root, such as `.costroid/policy.rego`. Its rules can add a warning or a failure, never a pass. Unset, no pack runs |
| `prices.models` | none | Names a gateway or a cloud gives a model, each with the catalog model it is priced as, such as `anthropic/claude-opus-5-5`. Unset, every name is priced as itself |
| `approval.allow_author` | `false` | Whether the pull request's author can [approve a failed check](approval.md) |
| `approval.expires_days` | `7` | The days a review approves the head it names, from 1 to 90 |
| `workload` | none | The workload this repository's runs serve, such as `payments-assist`, written on every row as `costroid/workload` and sent over OTLP as `focus.workload.id`. Unset, a run is counted to its agent. [`docs/tags.md`](tags.md#name-a-workload-for-every-run) says more. |
| `kubernetes` | none | The clusters your Kubernetes manifests are deployed to, each with a `region`, and with `billed_by: requests` for EKS Fargate and GKE Autopilot. With it, Costroid prices what a change to the manifests moves apart from nodes: volumes, load balancers and those pods. With `node`, a machine type such as `m7g.xlarge` or a machine you describe, it says [what the room the pods ask for is worth](infrastructure.md#say-what-the-room-is-worth). The job that renders the manifests reads it from its own checkout, not from the base branch. [`docs/infrastructure.md`](infrastructure.md#price-what-is-billed-apart-from-the-nodes) shows it |

An amount is a plain decimal of at most 12 fractional digits, quoted or not: `5`, `2.50` and `"2.50"` read the same. Costroid reads the amount's text, never a float made from it, so `0.1` stays 0.1. Any other way YAML writes a number is a problem: an exponent such as `1e3`, `.inf`, `.nan`, hex such as `0x10`, octal such as `0o17` or `017`, an underscore such as `1_000`, and a sign. A leading zero is octal in YAML, so `017` would read as 15. `policy.max_p95_factor` is read the same way, at least 1 and below 10000, so `0.5` and `10000` are problems too. [`docs/policy.md`](policy.md) says what each rule concludes, which rules need figures the check does not read yet, and when the warn-only period ends.

```yaml
policy:
  run_budget_usd: 5
  max_run_cost_usd: 2.50
  pr_budget_usd: 20
  max_increase_percent: 50
  models:
    - claude-sonnet-5-5
    - "gpt-5*"
```

`comment.show_cost` is `true` or `false`. A YAML 1.1 word such as `yes` or `no` is read as it meant, and the report's log names it so it can be rewritten. Any other value cannot be read: a repository not known to be private then withholds amounts, and the comment says the setting could not be read. `comment.receipts` is read the same way, and a value that cannot be read turns receipts off and leaves `comment.show_cost` as it is. So is `comment.opportunities`: a value that cannot be read turns opportunities off and leaves the other two as they are.

A file that is empty, `~`, `null` or only `---` reads as no file. A section written with no value, such as `approval:` alone or `policy: ~`, reads as that section's defaults. `validate`, the report, `costroid policy` and `costroid approve` read both the same way.

The file is one YAML document that states each key once. A second document after a `---`, or a key stated twice, is a problem, because a reader would take one and leave the other unread. Then `validate` names the line, no rule under a repeated `policy` runs, no approval under a repeated `approval` counts, and a repeated `comment` reads as a `show_cost` that cannot be read.

`approval.expires_days` is a whole number of days from 1 to 90, written in plain digits and unquoted, such as `7`. Unlike an amount, a quoted `"7"` is a problem, and so are `7.0`, hex such as `0x7`, octal such as `0o7` or `017`, an underscore such as `1_0`, and a sign. A leading zero is octal in YAML, so `017` would read as 15 days.

`policy.models` must list distinct model ids, each of at most 128 characters, or prefixes that end in `*`. Each entry is read only as a YAML string: an unquoted `2026-11-14` is a date and `!x codex` carries a tag, so each is a problem. An alias such as `*shared` reads as the value `&shared` marks.

`workload` takes 1 to 128 letters, digits and `.`, `_`, `:`, `/`, `+` and `-`, opening with a letter or a digit, and never a value that opens with `sk-`. `costroid run` and `costroid ingest-run` read it from `costroid.yml` in the directory they run in, as they read `prices.models`, and the report does not hold it to the base branch: it changes no figure and no verdict. A value that misses the rule is a problem, and a run leaves it out with a warning that does not repeat it.

`policy_pack` is a path of letters, digits, `.`, `_`, `-` and `/`, at most 256 characters, with no `.` or `..` segment, ending `.rego`. Any other value is a problem, and the file is then not valid, so no rule runs. The pack is read at the commit `costroid.yml` is read at, so a pull request cannot change the pack that judges it. [`docs/policy.md`](policy.md#a-repositorys-own-pack) says what a pack may call, what it sees and what each fault concludes.

The schema also names `budget_owner`, `assumptions`, `catalog` and `agents`. They are reserved: this release accepts them and reads none of them. `costroid report` prints a warning in the job log for each reserved key it finds, and for each key it does not know, and still posts.

## Name a model a gateway or a cloud renames

`prices.models` lists entries of a `name` and a `price_as`. A gateway, a cloud or an Azure deployment can give a model a name of its own, such as `corp-claude-opus` or `us.anthropic.claude-sonnet-4-5-20250929-v1:0`, and the catalog matches a model's name exactly, so such a name is priced at its sheet's highest price. An entry names the model it is:

```yaml
prices:
  models:
    - name: corp-claude-opus
      price_as: anthropic/claude-opus-5-5
    - name: 'us.anthropic.claude-sonnet-4-5-20250929-v1:0'
      price_as: anthropic/claude-sonnet-4-5-20250929
```

`name` is the name the agent reports: letters, digits, `.`, `_`, `:`, `/`, `@` and `-`, opening with a letter or a digit, at most 128 characters, the characters a row's `costroid/model` tag takes. Quote a name that holds `:`. `price_as` is a provider's sheet and a model on it, as a row's `SkuId` names them, and the catalog this release carries must price that model on that sheet. The sheet is the one the agent's requests are priced at: Claude Code's at `anthropic`, Codex's at `openai`, and those GitHub serves to Copilot CLI at `github-copilot`. A name that reads as one provider's model, such as one that opens `claude` or `gpt-`, cannot name another provider's sheet, because the two sheets do not price the same token classes. GitHub's sheet, `github-copilot`, prices models of many publishers, so any name can take a model of it. Two entries for one name are each a problem, and neither is applied. `validate` and `costroid doctor` name each problem.

`costroid run` and `costroid ingest-run` read `costroid.yml` in the directory they run in, the repository's root in a job, and price each request on a name an entry states as that entry's model, in the cap check and in the rows. A row keeps the reported name in `costroid/model`, names the model it was priced as in `SkuId` and `SkuPriceId`, and adds the note `priced as <model> by prices.models in costroid.yml`. Who bills it is not stated, and the provider columns stay the sheet's. An entry on another sheet than the agent's requests are priced at is not applied, and a warning says so. A Copilot CLI request that GitHub did not serve, on a model no sheet prices, writes no row; an entry gives that name its sheet, so its rows are written. The report holds the rows to the base branch's entries in any case, as [`docs/policy.md`](policy.md#model-names-held-to-the-base) says.

Without an entry, such a name is priced at its sheet's highest price, the [fallback tier](catalog.md#the-fallback-tier), and the comment says so. It then says, once for each such name: "If `corp-claude-opus` is a name your gateway or cloud gives a model, say which model it is under `prices.models` in `costroid.yml`." `costroid doctor` warns of a model a workflow names that no sheet prices and no entry names, with the same words. It reads the model from `--model` after `claude`, `codex` or `opencode` in a step's `run`, from `-m` after `codex` or `opencode`, from `--model` in `claude_args`, from the `model` input of `openai/codex-action` and from `ANTHROPIC_MODEL` in an `env`, and leaves out a value that holds `$`.

One shape of name is read further: the one Amazon Bedrock gives a model of Anthropic's or OpenAI's. That is an optional geography, `us`, `eu`, `apac`, `au`, `jp`, `in` or `global`, then `anthropic.` or `openai.`, then the model's own name, with or without a version suffix such as `-v1:0`, as in `global.anthropic.claude-sonnet-4-5-20250929-v1:0` and `us.openai.gpt-6.1-sol`. Bedrock's pages on [geographic](https://docs.aws.amazon.com/bedrock/latest/userguide/geographic-cross-region-inference.html) and [global](https://docs.aws.amazon.com/bedrock/latest/userguide/global-cross-region-inference.html) cross-Region inference and its model pages, such as [Claude Opus 5.5's](https://docs.aws.amazon.com/bedrock/latest/userguide/model-card-anthropic-claude-opus-5-5.html), name those ids, read on 2026-12-07. When exactly one model of that developer's sheet fits, and the comment's rows of the name were priced on that sheet, the comment and `doctor` add the entry to write: "It reads as `anthropic/claude-sonnet-4-5-20250929`." When two fit, as a name could with its suffix and without, they add nothing. That is a suggestion: no row is priced by it until an entry says so. A Bedrock application inference profile is an ARN that names no model, and an Azure deployment's name is the team's own, so neither is read.

## Check a file

```sh
costroid validate costroid.yml
```

It prints `costroid.yml: valid` and exits 0, or names each problem and exits 1. A misspelled key is a problem. With no argument it reads `costroid.yml` in the current directory, and a missing file there is not an error. It exits 125 when it cannot read a file you named, and 2 when its command line is wrong.

The schema is [`costroid.schema.json`](../costroid.schema.json), and the binary embeds the same file, so `validate` works offline.

### A policy pack

When a valid file names a pack with `policy_pack`, `validate` reads the pack from that path beside the file and compiles it as the check does: in a child process, under the same built-ins, the same 64 KiB and the same 2 seconds. A pack that compiles prints a second `valid` line. A pack that does not is a problem: `validate` prints the compiler's error, one fault to a line and eight lines at most, the last saying how many more the compiler wrote, names the next step on standard error and exits 1.

```text
costroid.yml: the policy pack it names is not valid, and its own keys are
.costroid/policy.rego: pack_invalid at line 3: bundle activation failed: 1 error occurred: pack.rego:3: rego_type_error: undefined function http.send
Next: costroid policy --rows FILE --pack FILE runs the pack once corrected.
```

Where the file is not there, as in a directory that holds `costroid.yml` alone, or when the file comes on standard input, `validate` does not read the pack. A warning says so and names `costroid policy --rows FILE --pack FILE`, which reads it. The file is still valid, and `validate` exits 0.

## Try a file on a recorded run

A `costroid.yml` can be held to a run before any agent of yours has run. `costroid demo --out` writes the rows of the run `costroid demo` shows, a claude-code-action run recorded on 2026-11-07. It needs no key and spends nothing.

```sh
costroid demo --out rows.jsonl
costroid policy --rows rows.jsonl
costroid report --preview --rows rows.jsonl
```

`demo --out` says, on standard error, which day's run the rows are and which catalog priced them. For this run that is the catalog the binary carries, which `costroid version` names: each release prices the recorded tokens again, at its catalog's prices for the run's day.

`policy` holds the rows to the `costroid.yml` in the current directory. With no file there it says so, and names the key that sets a budget. With `policy.run_budget_usd` set to `"0.01"` there, it prints:

```text
costroid: rows.jsonl holds the demo's recorded run: no spend of yours
Warn-only: for 7 days from the commit that adds the workflow to the base branch, a rule that fails warns, and no such commit is read here. Add enforce: true under policy in costroid.yml to enforce now.
Over budget, warn-only: the recorded run cost USD 0.0391529 at list (Measured), over the USD 0.01 run budget. After the warn-only period this fails the check.
```

The first line is on standard error, and `--quiet` drops it. At a terminal each sentence is wrapped at 80 columns and stands a blank line from the next. `report --preview` prints the comment a pull request would get, with the same verdict sentence, and says under it that the figures are the demo's recorded run's. The result object in its machine block says so too: it states `rows_origin` `"recording"`, as [`docs/agents.md`](agents.md) describes.

Each row is as the recorded run wrote it, with one tag added: `costroid/origin`, with the value `recording`. The file holds rows of version 0.7 of the row contract in [Costroid/costroid-schemas](https://github.com/Costroid/costroid-schemas), the version whose tag set defines that value. The tag is how `policy` and the preview know whose rows they read. It is also why nothing takes the rows for spend of yours: `costroid export`, `emit-otlp`, `reconcile`, a report in a job and the ledger `costroid serve` hosts each refuse a file that holds such a row. A recording stands alone in its file, so `policy` and the preview refuse one mixed with other rows.

`costroid demo --out rows.jsonl --state capped` writes the rows of the recorded Codex run instead. `--out` keeps a file that exists unless `--force` is given. A folder on its path that is not there is made.
