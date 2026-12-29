# Read a result from an agent

Every Costroid report writes one result object: the figures of one run per currency and basis, the token counts by class, the grades, the cap and what is left or over. An agent reads that object, never the comment's prose. Its contract is the `result` family in `Costroid/costroid-schemas`, whose newest version is [`result/v0.33`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.33). An object states its own version in `schema`.

## Where the object is

| Where                                    | What it holds                                                                                                                                                           |
| ---------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `costroid run --json`, on stdout         | The run just finished. `conclusion` is null, because no check has concluded yet.                                                                                        |
| `<rows>.run.json`, beside the rows file  | What `run --json` prints, written whether or not `--json` is given. `--out costroid-rows.jsonl` gives `costroid-rows.run.json`, and the action's artifact carries both. |
| `costroid report --json`, on stdout      | The object the check run carries, byte for byte.                                                                                                                        |
| The `costroid` check run's `output.text` | The same object, inside one fenced `json` block. Every amount is in it, and `check_run_id` names the check run.                                                         |
| The pull request comment                 | A copy that names `check_run_id`. On a public repository with `comment.show_cost: false` it withholds amounts and token counts.                                         |
| The action's `result` output             | The check run's object as one line of JSON.                                                                                                                             |

Under `run --json` the agent's own stream goes to stderr, so stdout holds the object alone. `run` and `ingest-run` write the object whenever they created the rows file, and exit 125 does not change that: a run that another run held, or whose reader refused the agent's output, says so in its object. Before that file exists, as when a flag is missing, they write none.

## Read it for a head commit

The check run sits on the pull request's head commit. With the GitHub CLI:

```sh
gh api "repos/OWNER/REPO/commits/$HEAD_SHA/check-runs?check_name=costroid" \
  --jq '.check_runs | max_by(.completed_at) | .output.text | ltrimstr("```json\n") | rtrimstr("\n```") | fromjson'
```

A commit can carry more than one `costroid` check run, one per report, so the program takes the one that completed last. GitHub assigns a check run its id when the report creates it, so the report writes `check_run_id` into the object with a second request. When that request fails, the object has no `check_run_id`, and the `id` field beside `output` is the same number.

## Read the figures

Each entry of `figures` is one currency, one basis and one pair of grades. Figures in two currencies or two bases are never summed, so an agent never adds one entry to another unless both fields match.

```json
{
  "currency": "USD",
  "list_cost": "0.0283136",
  "cost_basis": "measured",
  "attribution_grade": "unattributed",
  "enforcement_grade": "wrapper-watchdog",
  "rows": 4,
  "fallback_rows": 0,
  "tokens": {
    "cache_read": "11264",
    "cached_input_reported": "11264",
    "input_uncached": "5632",
    "output": "64"
  }
}
```

Amounts and token counts are decimal strings. `reasoning_output` and `cached_input_reported` repeat tokens that `output` and `cache_read` already count, so they are not added to them.

`cost_basis` says what the amount is: `measured` from an API key's usage, `list_equivalent` for a subscription run at list price, which nobody billed. `enforcement_grade` says what held the run to its cap, and [`adapters.md`](adapters.md) defines each grade. `run_identity` reads `unverified` on every object a CI job writes, because the agent's own job wrote the rows.

### The web searches of a figure

A provider charges for each web search its own tool runs, and `list_cost` and every budget hold that charge. No token count does, so an entry whose rows hold searches states them as `web_searches`, such as `{ "count": "3", "list_cost": "0.03" }`, and the object is then [`costroid.result/0.22`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.22). `list_cost` less `web_searches.list_cost` is what the tokens cost.

## Prompt cache

`cache` says how well the prompt cache worked, one entry per agent, model, currency and basis whose rows hold input tokens. [`prompt-cache.md`](prompt-cache.md) defines both figures. An object holds `cache` and `cache_omitted` only when there is an entry, and is then `costroid.result/0.17`.

```json
{
  "agent": "claude-code",
  "model": "claude-opus-5-5",
  "currency": "USD",
  "cost_basis": "measured",
  "state": "figured",
  "catalog_versions": ["0.4.9"],
  "tokens": { "cache_read": "28767", "cache_write_5m": "5959", "input_uncached": "4" },
  "prompt_cost": "0.0355644",
  "uncached_equivalent": "0.13892",
  "hit_rate": "0.8283",
  "cost_efficiency": "0.7440",
  "assumed_ttl": [],
  "fallback_rows": 0,
  "unpriced_rows": 0
}
```

`hit_rate` and `cost_efficiency` are ratios rounded to four places, half to even, never percentages. `prompt_cost` and `uncached_equivalent` are the amounts the efficiency was computed from, so an agent can compute it again. `state` says what the entry can state:

| `state` | `hit_rate` | `cost_efficiency` |
| --- | --- | --- |
| `figured` | yes | yes |
| `unpriced` | yes | no: a cache row states no uncached price, and `unpriced_rows` counts them |
| `no_cache_prices` | no: the catalog prices no cache for the model | no |
| `no_input` | no | no |
| `release_unread` | no: nothing was cached, and this release does not carry the catalog release the rows name, so it cannot tell whether the model has a cache | no |

The comment's copy that withholds amounts keeps `hit_rate`, and drops `tokens`, `prompt_cost`, `uncached_equivalent` and `cost_efficiency`. Entries are sorted by currency, then basis, then `prompt_cost` from the most. The withheld copy sorts them by currency, basis, agent and model instead, so its order tells nothing about cost. `cache` holds at most 20, and `cache_omitted` counts the rest.

## What a newer version states

An object is `costroid.result/0.18`, whatever else it holds, when an entry of `estimates` says the infrastructure estimate is not available with the reason `price_key_not_set`, the plan's Google Cloud resources need an API key to be priced and the step had none, or `prices_not_built`, the prices the plan needs could not be built and the cache kept none. Version 0.17 named the second reason for AWS's price list; version 0.18 states it for any provider.

An object is [`costroid.result/0.21`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.21) when its estimate does not hold every resource. The entry of `estimates` then states `covers`: `changes` for a CloudFormation change set, whose amount is of the resources that change and not of the whole stack, and `part` for a plan that leaves resources out, as one made with `-target` does. An object is 0.21 too when the reason of an entry is `infrastructure_unchanged`: the template changes nothing in the stack, which is no fault. The reason `no_project` is another: the build system planned no project at this commit. The last is the `project` of an entry of `opportunities` or `cheaper_settings`, which tells apart two projects that hold the same address.

An object is [`costroid.result/0.24`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.24), whatever else it holds, when the reason of an entry of `estimates` is `past_most`: the pull request changes more plans than one run makes. The figures beside it are of the plans the run made, so they are not the whole.

An object is [`costroid.result/0.25`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.25), whatever else it holds, when it states `earlier`: what this report keeps of the reports before it on the same commit. A run that a person's comment or review started keeps a failure, and the estimates it did not make itself. Any other run, such as a second workflow on the same push, keeps [a failure that it does not clear](required-check.md#a-failed-check-stays-failed) and nothing else. `failed_check_run_id` names the check run that failed, and `policy.conclusion` is `failure` because of it. `estimates_check_run_id` names the check run whose `estimates` these are, so a reader that adds estimates up counts them once.

It is `costroid.result/0.25` too when it names a resource's `construct`, when an opportunity's `setting` has a name that no attribute of Terraform has, such as `Properties.EngineVersion`, or when the `quality` of its `change` is `defaulted_attribute`: a part of the figure is priced on a default, because the plan does not state a value. `construct` is the path of the CDK construct that makes the resource, as in `Shop/Orders/Resource`, and stands beside the `address` of an entry of `opportunities` or `cheaper_settings`. It is there only when the template states one.

An object is [`costroid.result/0.26`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.26), whatever else it holds, when `earlier` states `failed_head_sha`. `failed_check_run_id` is then a check run on that earlier commit: an infrastructure limit failed there, and no later commit has an estimate. The rule's own result stays `unproven` with the reason `no_estimate`. An object is 0.26 too when the reason of an entry of `estimates` is `other_commit`: nothing showed that the plan was of the newest commit, so it was not priced.

An object is [`costroid.result/0.27`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.27), whatever else it holds, when it states `price_of_use` or `kubernetes`:

- **`price_of_use`** is what the change does to the cost of the use of its resources, whatever that use is. Each entry of `moves` names the key of the usage file and says in `price` what happens to the cost of a unit: it `starts`, it `moves` by the share in `percent`, it `varies`, so that how much it moves depends on the use, or it `ends`. The figures of `estimates` hold none of it, because no plan states the use.
- **`kubernetes`** is what the change asks of a cluster, one entry of `deployments` for each. `least` and `most` are what all the pods ask for, before the change and after, and are apart when a workload scales. CPU is in thousandths of a vCPU, and memory in bytes. `node` says what that room is worth on the machine type that `costroid.yml` names. Room is no charge, so do not add its cost to a figure. `priced` says what of that cluster `estimates` holds, and reads `not_available` or `not_available_pods_too` where its estimate is missing, also beside the figures of another cluster.

Both can be of an earlier report on the same commit. `earlier.estimates_check_run_id` then names the check run that `price_of_use` is of, and `earlier.kubernetes_check_run_id` the one that `kubernetes` is of.

An object is [`costroid.result/0.28`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.28), whatever else it holds, when an entry of `estimates` with a `reason` holds `projects`: the projects that have no estimate, each with a `reason` of its own. It names five at most, and `projects_omitted` counts the rest. The figures beside it hold none of theirs, so they are not the whole.

An object is [`costroid.result/0.29`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.29), whatever else it holds, when the comment names something that a figure leaves out:

- **`left_out`** names the parts of the infrastructure estimates that no figure holds. Each entry of `parts` waits for a value: state its `usage_key` for its `resource` in the [usage file](infrastructure.md#write-the-usage-file), and the next estimate holds it. Most keys take a quantity, and a few take a word, such as `instance_type`: `costroid infra usage` writes what each one takes. `unit_price` is the list price of one `unit`. A part that waits for no value is counted by its figure, and `no_price` of a 0.32 object names it. `resources_by_use` counts the resources that have no fixed monthly charge and whose use nobody stated. `unpriced_changes` are parts that the change adds or changes and that have no price, or a price on one side of the change alone, so no increase holds them. An entry with no `part` is a resource of which no increase holds anything. One that `parts` names too waits for the values there.
- **`left_out` of an entry of `estimates`** counts what that one figure leaves out: `resources`, of `resources_read`, of which it holds nothing, and `parts` of the others. A resource whose every part waits for a value is one of `resources`, so the `left_out` of the whole object can name more parts than `parts` counts here. `one_sided_change` is the part of the month's difference that is not in the change, because its price is on one side alone. What a resource cost that has no price after the change counts in it.
- **`web_searches_left_out` of an entry of `figures`** counts the web searches that no row prices. `list_cost` is what they cost at list, and `unpriced` counts those that the catalog states no price for.
- **`left_out` of an entry of `receipts`** counts what a developer's receipt does not hold, such as `requests_without_branch` and `commits_since`. The copy that withholds amounts leaves out `web_searches`, because their number times the public price is an amount.
- **`not_priced` of an entry of `kubernetes.deployments`** says in `of` whether the estimate leaves out `all` or `part` of the volumes and load balancers that the change moves. `priced` stands beside it and does not say so. `config_key` is the key that cures it, in the deployment's entry under `kubernetes` in `costroid.yml`: `region`, or `storage_classes.default` where a volume claim names no storage class. Without a `config_key` the job's log says why.
- **`note` of an entry of `custom_resources`** is `operator_refuses` where the change asks an operator for fewer pods than it runs and the operator does not take pods away, as RabbitMQ's does. The pods stay, and so does their cost.
- **An entry of `custom_resources` whose `kind` is `HelmRelease`, `Kustomization` or `ResourceSet`** is an object of Flux, and `HelmfileRelease` is a release of helmfile. The change moves a part of it that the check did not read, such as an encrypted value or a chart that takes a sign-in, and no count holds that part.

`parts` and `unpriced_changes` hold five entries at most, and the count beside each says how many more there are.

An object is [`costroid.result/0.30`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.30), whatever else it holds, when it states one of these:

- **`left_out` beside `estimates` that hold no figure.** The estimate could price none of the plan's resources, and its `reason` is `nothing_priced`. `parts` then names the values that would give it a figure: state each `usage_key` for its `resource` in the [usage file](infrastructure.md#write-the-usage-file), and run the estimate again. `left_out` holds nothing else here. Without it, no resource of the plan waits for a value.
- **`values_not_read` of an entry of `kubernetes.deployments`**, or `values_not_read_omitted`. Each entry is a release that was rendered without some of its values, a `HelmRelease` of Flux or a `HelmfileRelease`, or the manifests of a `Kustomization` of Flux. Its pods are in every number of the entry, and a value that was not read can set another number of them. `values_from` says where the values are, by `type`: an `object` that only the cluster holds or that is encrypted, a `secret_store`, a `variable` that the job does not hold, or an `encrypted_file`. No value is ever stated. `values_not_read_omitted` counts the releases that the list has no room for, and the job's log names them.
- **`sources_not_read` of such an entry**, or `sources_not_read_omitted`. These are sources in the same form whose values no release shows, as a variable that a helmfile turns into a number. Any number of pods in the entry can rest on one, so do not state such a number as certain.
- **`gone` of an entry of `kubernetes.deployments`** is `true` where the deployment had manifests before the change and its command prints none after it. All that it asked for counts as less. Where the deployment only moved to another file, correct its line in `DEPLOYMENTS`, and the figure goes away.

An object is [`costroid.result/0.31`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.31), whatever else it holds, when it states **`unchanged` of `left_out`**: what the month leaves out because the pull request does not change it. `plans` counts the Terraform plans that the workflow did not make, and `kubernetes` is `true` where it left out the manifests of its clusters. The estimates are then no total of the repository, and a budget on the month was held to them alone. An increase is not affected, because nothing of what is left out changes.

An object is [`costroid.result/0.32`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.32), whatever else it holds, when it states **`no_price` of `left_out`**: the parts of the plan that no price matched, whether the pull request changes them or not. No figure holds them, and [a budget on the month](infrastructure.md#a-budget-where-something-has-no-price) was held without them.

- `parts` counts them, and `resources` those that are a whole resource. Most have no price whatever the usage file says. Where `left_out.parts` names the same resource, state the values it waits for there.
- `had_price` counts those that had a price before the change. The month is then lower by a cost that has not ended, so do not read the difference as a saving.
- `named` holds the first five, those with `had_price` first. An entry with a `usage_key` has a price that depends on that key, such as `instance_type`: state it in the usage file, and the next estimate can price the part. The job's log names every one, and says why it has no price.
- `parts` of `0` says that each resource the figure leaves out is charged for a use that nobody stated, or goes with the change. Nothing in the month after the change then lacks a price.

## Savings opportunities

`opportunities` says which savings opportunities of Costroid Platform name a resource the pull request changes, and what the change does about each. `pattern` is the kind of cost that was found on the bill, or for an entry of a list of cheaper settings the name of its rule. An object holds it when the run's job priced a Terraform plan with `costroid infra estimate`, and is then [`costroid.result/0.19`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.19). [`docs/infrastructure.md`](infrastructure.md#savings-opportunities) says when a report asks.

`resources` is always there. It counts the plan's resources of a type Costroid prices, each once: `asked`, and the reasons for the rest. When nothing was read, `not_read` says why and stands beside `resources` alone. No `not_read` and an empty `entries` means the platform answered, and no open opportunity names a resource it was asked about.

Each entry holds an `address`, an `opportunity_id` and a `state`:

| `state` | What the change does | What to do |
| ------- | -------------------- | ---------- |
| `offer` | Leaves the cost. `setting` and `value` end it, until `value_until` where that is stated | Weigh the setting. `change.list_cost_decrease` is an estimate at list price for one month, which a copy that withholds amounts leaves out, and `change_reason` says why there is none |
| `acts`  | Ends the cost, or makes the setting a list names | Nothing on GitHub, where [`costroid merged`](export.md#the-opportunities-a-pull-request-names) sends it after the merge. On GitLab, add `Costroid-Opportunity: <opportunity_id>` to the merge request's description, on a line of its own |
| `named` | Costroid cannot tell | Read the opportunity on Costroid Platform |

```json
{
  "read_at": "2026-12-21T20:40:11Z",
  "entries": [
    {
      "address": "module.db.aws_db_instance.orders",
      "opportunity_id": "3f6c2a8e-91d4-4b0f-a2e7-5c18d9b04e61",
      "name": "AWS RDS Extended Support (USD)",
      "pattern": "AWS RDS Extended Support",
      "state": "offer",
      "setting": "engine_version",
      "value": "15",
      "value_until": "2028-03-01T00:00:00Z",
      "change": {
        "currency": "USD",
        "charge_period_start": "2026-12-01T00:00:00Z",
        "charge_period_end": "2027-01-01T00:00:00Z",
        "cost_basis": "estimate",
        "list_cost_decrease": "297.6",
        "quality": "complete",
        "price_bundle": "4f1c09d27ab3e865@sha256:c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2"
      }
    }
  ],
  "entries_omitted": 0,
  "plan_disagrees": 0,
  "resources": {
    "asked": 1,
    "no_bill_id": 0,
    "no_rule": 2,
    "past_bound": 0,
    "unchanged": 11
  }
}
```

`plan_disagrees` counts the matches left out because the plan shows that the resource does not have the cost. Never add a decrease to `figures`, and never state one as a saving made: Costroid Platform measures that after the merge.

## Cheaper settings

`cheaper_settings` names settings that give a resource of the pull request at least the same for a lower list price. An object holds it when the run's job priced a plan with `costroid infra estimate` and a rule had something to say, and is then [`costroid.result/0.21`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.21). The copy that withholds amounts leaves it out. [`docs/infrastructure.md`](infrastructure.md#cheaper-settings) lists the rules.

```json
{
  "entries": [
    {
      "address": "module.db.aws_db_instance.orders",
      "instances": 1,
      "rule": "rds_postgres_extended_support",
      "already_runs": true,
      "settings": [
        {
          "path": "engine_version",
          "from": "13.20",
          "to": "15"
        }
      ],
      "page": "https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/extended-support-charges.html",
      "page_read": "2026-12-22",
      "check": [
        "engine_upgrade"
      ],
      "until": "2028-03-01T00:00:00Z",
      "change": {
        "currency": "USD",
        "charge_period_start": "2026-12-01T00:00:00Z",
        "charge_period_end": "2027-01-01T00:00:00Z",
        "cost_basis": "estimate",
        "list_cost_decrease": "297.6",
        "quality": "complete",
        "price_bundle": "4f1c09d27ab3e865@sha256:c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2"
      }
    },
    {
      "address": "aws_elasticache_serverless_cache.pages",
      "instances": 1,
      "rule": "elasticache_serverless_redis_to_valkey",
      "already_runs": false,
      "settings": [
        {
          "path": "engine",
          "from": "redis",
          "to": "valkey"
        }
      ],
      "page": "https://aws.amazon.com/elasticache/faqs/",
      "page_read": "2026-12-11",
      "check": [
        "client_library"
      ],
      "until": null,
      "change": {
        "currency": "USD",
        "charge_period_start": "2026-12-01T00:00:00Z",
        "charge_period_end": "2027-01-01T00:00:00Z",
        "cost_basis": "estimate",
        "list_cost_decrease": "131.688",
        "quality": "assumed_usage",
        "price_bundle": "4f1c09d27ab3e865@sha256:c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2"
      }
    },
    {
      "address": "aws_ebs_volume.data",
      "instances": 2,
      "rule": "ebs_gp2_to_gp3",
      "already_runs": false,
      "settings": [
        {
          "path": "type",
          "from": "gp2",
          "to": "gp3"
        },
        {
          "path": "iops",
          "from": null,
          "to": 3600
        },
        {
          "path": "throughput",
          "from": null,
          "to": 250
        }
      ],
      "page": "https://docs.aws.amazon.com/ebs/latest/userguide/general-purpose.html",
      "page_read": "2026-12-21",
      "check": [],
      "until": null,
      "change": {
        "currency": "USD",
        "charge_period_start": "2026-12-01T00:00:00Z",
        "charge_period_end": "2027-01-01T00:00:00Z",
        "cost_basis": "estimate",
        "list_cost_decrease": "32.234375",
        "quality": "complete",
        "price_bundle": "4f1c09d27ab3e865@sha256:c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2"
      }
    }
  ],
  "entries_omitted": 0,
  "not_offered": {
    "condition_unknown": 1,
    "turned_off": 0
  }
}
```

`settings` is what to change: the attribute's path as the plan names it, its value now, which is null where the plan states none, and the value to set. Change all of them together, because the figure is for all of them. `instances` counts the resources of one block that take the same settings, and the decrease is theirs together. `address` names the resource to change. Where others pay for its settings, as the instances of an Aurora cluster do for its version or those made from a launch template, the decrease is theirs. `already_runs` says that the resource exists, so a change of engine or version is an upgrade to plan. `until` is the instant the new version leaves standard support, where the provider has set one.

`check` names what Costroid cannot tell. Look at each before you change the setting:

| `check`          | What to look at |
| ---------------- | --------------- |
| `engine_upgrade` | The application, its extensions and any parameter group fit the newer version |
| `client_library` | The client library and any parameter group work with the new engine |
| `image_drivers`  | The machine image has the NVMe and ENA drivers |

`not_offered` counts what has no entry. `condition_unknown` counts the resources whose plan does not state a value a rule reads, and `turned_off` the offers that `comment.cheaper_settings` leaves out. Never add a decrease to `figures`, and never state one as a saving made.

## Avoidable charges

`avoidable_charges` names what a resource of the pull request charges by use for something a free resource beside it would do. A plan does not say how much is used, so an entry states the price of one unit and no sum. An object holds it when the run's job priced a plan with `costroid infra estimate` and a rule had something to say, and is then [`costroid.result/0.23`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.23). The copy that withholds amounts leaves it out. [`docs/infrastructure.md`](infrastructure.md#data-that-a-free-endpoint-carries) says when there is an entry.

```json
{
  "entries": [
    {
      "address": "aws_nat_gateway.main",
      "instances": 1,
      "rule": "nat_gateway_data_to_s3",
      "already_runs": false,
      "charge": {
        "currency": "USD",
        "pricing_unit": "GB",
        "list_unit_price": "0.052",
        "price_bundle": "4f1c09d27ab3e865@sha256:c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2"
      },
      "add": {
        "type": "aws_vpc_endpoint",
        "settings": [
          {
            "path": "service_name",
            "to": "com.amazonaws.eu-central-1.s3"
          },
          {
            "path": "vpc_endpoint_type",
            "to": "Gateway"
          }
        ]
      },
      "page": "https://docs.aws.amazon.com/vpc/latest/privatelink/vpc-endpoints-s3.html",
      "page_read": "2026-12-20",
      "check": [
        "source_ip_policy"
      ]
    }
  ],
  "entries_omitted": 0
}
```

`charge` is the list price of one `pricing_unit`. Where the price list has steps it is the price of the first unit of a month. `add` is the resource to add, in the names of the file the plan was made from, with the settings that make it the right one. It needs the network and the route tables too, which `add` does not name. `instances` counts the resources of one block that each charge that price. `already_runs` says that the resource exists.

| `rule`                         | What the charge is for |
| ------------------------------ | ---------------------- |
| `nat_gateway_data_to_s3`       | The data that resources behind the NAT gateway exchange with S3 buckets of the same Region |
| `nat_gateway_data_to_dynamodb` | The same with DynamoDB tables of the same Region |

`check` names what to look at before you add it:

| `check`            | What to look at |
| ------------------ | --------------- |
| `open_connections` | A connection that is open over the NAT gateway breaks when the endpoint is added |
| `source_ip_policy` | A policy that lets a caller in by its public IP address sees a private one from then on |

Entries that `comment.cheaper_settings` turns off are not counted. Never multiply the price by a quantity the object does not state, and never state the result as a saving made.

## When a report is too long

GitHub takes [65,535 characters](https://docs.github.com/en/rest/checks/runs) in a check run's summary and as many in its text, and about as many in a comment. Costroid holds each of them to 65,535 bytes. GitLab and Azure Repos take more, and get the same comment.

A report over that size loses entries from the end of its long lists, and each list counts what it lost:

1. `avoidable_charges`, then `cheaper_settings`, then `opportunities`, down to one entry each.
2. The lines of the infrastructure table, the workloads of `kubernetes`, the arithmetic of each figure, and `cache`.
3. The entries of `left_out` and of `price_of_use`.
4. The names of models and prices, and the deployments of `kubernetes`.
5. The names of the usage files, the months of a bill and the last line of the infrastructure table, which give way to a count.

The verdict, the total, `figures` and `estimates` are always whole. If a comment still has no room, it leaves out its copy of this object and says where to read it: in the check run on GitHub, and from `costroid report --json` on GitLab and Azure Repos.

## Read the cap

`cap` is the cap the run was given. It is null when the report was not told the cap. Otherwise it sets the cap beside the figures in its currency:

```json
{
  "currency": "USD",
  "amount": "0.001",
  "enforcement_grade": "wrapper-watchdog",
  "cost": "0.0283136",
  "cost_basis": "measured",
  "remainder": "0",
  "overshoot": "0.0273136",
  "overshoot_tokens": "16960"
}
```

This is a recorded Codex run, stopped at a 0.001 USD cap after its first request settled at 0.0283136 USD. `overshoot_tokens` counts the billed tokens of the request that took the cost past the cap and of every request that ended after it. `enforcement_grade` is the weakest grade of the figures. `agent-flag` is the agent's own client-side estimate and can pass the cap; `none` means nothing held the run, and the comment then states no cap. A cap is never stated in turns.

`cost` and the fields after it are null when the figures in USD span more than one basis, because no single figure compares with the cap.

The cap is not the policy's budget. The policy reads its budget from `policy.run_budget_usd` in `costroid.yml`, and `policy.results` states it as `limit_usd` beside the rule `run_budget`. An infrastructure budget states its own currency, so its result carries `limit_amount` and `limit_currency` in place of `limit_usd`. So does the result of `infrastructure_increase`, which adds `increase_amount`, what the change adds to the month's estimate, and `unpriced_changes`, how many parts of the change that amount leaves out because they have no price. An object with that result is [`costroid.result/0.20`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.20), whatever else it holds. No rule reads the cap. Either can be present without the other, and the comment names them apart: `Cap:` for the one, `Run budget:` for the other.

## Name the rows

Two digests name what the figures were built from, each as lower-case hex:

| Field              | Value                                                                                                                  |
| ------------------ | ---------------------------------------------------------------------------------------------------------------------- |
| `rows_sha256`      | The SHA-256 of the rows' `x_CostroidRowId` values, sorted, each followed by a line feed. Null when there are no figures |
| `rows_file_sha256` | The SHA-256 of the rows file, byte for byte, as the report read it. Null when the report could not read it to its end   |

Two objects with the same `rows_sha256` report the same rows, whatever order or line endings each file gave them. `rows_sha256` is null as well when a row names no `x_CostroidRowId` of 64 lower-case hex digits. Both can be checked by hand against the rows file:

```sh
jq -r .x_CostroidRowId costroid-rows.jsonl | LC_ALL=C sort | sha256sum
sha256sum costroid-rows.jsonl
```

`costroid report` fills both.

## Read the pull request's total

`lifetime` holds the totals the comment states under the figures: the reports on every commit of the pull request, this run's included, added up per currency and basis.

```json
{
  "figures": [
    {
      "currency": "EUR",
      "cost_basis": "measured",
      "list_cost": "0.25",
      "reports": 1,
      "may_repeat": false
    },
    {
      "currency": "USD",
      "cost_basis": "list_equivalent",
      "list_cost": "0.00323945",
      "reports": 2,
      "may_repeat": true
    }
  ],
  "figures_omitted": 0,
  "capped": true,
  "unread": 1
}
```

Reports with the same `rows_sha256` count once. An object older than `result/v0.6` states no digest, so it counts once per check run, and `may_repeat` is `true` when such a report shares a total with another. `figures` holds at most 10 totals, and `figures_omitted` counts the rest. `capped` is `true` when GitHub listed 250 commits, its limit, so a later commit can be missing. `unread` counts the check runs whose object could not be read or added up.

On GitLab the total adds up the runs that [Costroid's note lists](policy.md#earlier-runs-on-gitlab). The note says when earlier runs can be missing from it, and the object does not.

`lifetime` is null off a pull request, on Azure Repos, when a commit's check runs or the note could not be read, and in a comment's copy that withholds amounts. Any job of the repository can post a check run named `costroid`, so the total is a claim, never a measurement.

## When there are no figures

`state` is `reported` when the rows gave figures. Otherwise `figures` is empty and `reason` is one of a closed list:

| `reason`               | Meaning                                                                                                                        |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| `no_rows_file`         | No rows file reached the report. The agent's job log says why.                                                                 |
| `empty_rows_file`      | The rows file holds no rows.                                                                                                   |
| `rows_path_not_a_file` | The rows path is not a regular file, so it was not read.                                                                       |
| `rows_file_unread`     | The rows file could not be read.                                                                                               |
| `invalid_row`          | A line is not a valid row, and `reason_line` names it. No partial total is shown.                                              |
| `fork_no_rows`         | A fork's pull request whose workflow run left no rows file. The recipes run no agent there, and the follow-up posts its check. |
| `no_agent`             | The workflow states that it runs no agent, as [one that only prices a plan](infrastructure.md#price-a-plan-with-no-agent) does. |

When the rows file holds no rows and the run said why, `run_reason` carries the run's own code:

| `run_reason`     | Meaning                                                                            |
| ---------------- | ---------------------------------------------------------------------------------- |
| `no_usage`       | The agent ended and reported no usage.                                             |
| `concurrent_run` | Another run held the agent's state directory, so this run never started its agent. |
| `reader_refused` | The reader refused the agent's stream or its execution file, so no usage was read. |

The report writes `artifact_refused` when the action refused the artifact that carried the rows; the check then fails, and an approval does not change that.

With `reader_refused`, `reader_error` carries the reader's first error line. The error can quote the agent's stream, so every character outside letters, digits, the space and `.,:;()'=_/+-` reads `?`, and the line is cut at 160 bytes.

`run` and `ingest-run` write it into the object beside the rows file. `report` reads it from there, with no flag, and the comment then states the reason in words beside its code. A reason the report does not know, from a newer run, is ignored with a warning.

Three fields say how the agent's job ended and which run wrote the object. Each is in every object, and null when nothing stated it.

| Field           | Value                                                                                                                                                                                         |
| --------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `agent_error`   | `{"class": ...}`, one of `authentication_failed`, `billing_error`, `rate_limit`, `invalid_request`, `server_error` or `unknown`, read from the agent's result fields and never from its text |
| `agent_skipped` | `true` when the CI system skipped the agent's job, with the reason `agent_skipped`; `false` when the job ran                                                                                 |
| `ci_run`        | `{"id": ..., "attempt": ...}` from `GITHUB_RUN_ID` and `GITHUB_RUN_ATTEMPT`, a claim the environment makes                                                                                    |

An agent can fail after some requests, so `agent_error` can sit beside figures. With no rows it comes with the run reason `agent_error`. This release fills all three. `costroid ingest-run` fills `agent_error` and `ci_run` as `costroid run` does.

`agent_stated` is a figure the agent states about its own run, in its own unit, null when it states none and in a copy that withholds amounts. Three agents state one, each in one unit:

| `source`   | `unit`     | What it is                                                                                                    |
| ---------- | ---------- | ------------------------------------------------------------------------------------------------------------- |
| `gh-aw`    | `AIC`      | gh-aw's AI credits. [`docs/gh-aw.md`](gh-aw.md) says how the quantity is read                                 |
| `opencode` | `USD`      | OpenCode's own price for the run's steps, from its own price list. [`docs/adapters.md`](adapters.md#opencode) |
| `copilot`  | `nano-AIU` | Copilot CLI's `totalNanoAiu`, as written, 0 included. [`docs/adapters.md`](adapters.md#copilot-cli)           |

Costroid never converts it and never adds it to `figures`, `cap` or `lifetime`. OpenCode's figure is in USD and is still not Costroid's: never add it to a figure in USD, and never set the two against each other.

`recorded` names a recorded run whose rows the figures are, in place of the pull request's own: `{"run_id": 42368537950, "date": "2026-11-07"}`. `costroid report --recorded` fills it, and the comment then says, in the line under its first, that the figures are that run's, not the pull request's. It is null on every other report. The pull request's total never counts a recorded report. `costroid report --preview` refuses `--recorded` beside the rows `costroid demo --out` writes, which are no CI run's.

`rows_origin` says what the rows are when they are no run's own. It reads `"recording"` in the object `costroid report --preview` prints for the rows `costroid demo --out` writes, where every row states the tag `costroid/origin` `recording`. That object is `result/v0.17` when its rows hold prompt-cache figures, as the demo's rows do, `result/v0.16` when its verdict holds an infrastructure budget, and otherwise [`result/v0.15`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.15#rows-of-a-recording). No other object holds the field. Its figures are a recorded run's and no spend of yours, so its verdict sentence names the recorded run. No check run carries such an object. Given one, `costroid result`, `costroid approve` and `pull_result` refuse it for its version, a pull request's total leaves it out, and no baseline is read from a head that carries one.

## Read the run's status

While the agent works, `costroid run` writes a status file: what the run has spent so far, its cap, what is left and what holds it. The agent, or a later step of the job, reads it to learn what the run costs before the run ends. Its contract is [`status/v0.1`](https://github.com/Costroid/costroid-schemas/tree/main/status/v0.1) in `Costroid/costroid-schemas`.

The file is at `$COSTROID_STATUS_FILE`. When that is unset, it is `$RUNNER_TEMP/costroid-status.json`, and GitHub Actions empties `RUNNER_TEMP` at the start and end of each job. When neither is set, as on GitLab unless the job sets `COSTROID_STATUS_FILE`, `run` writes no file.

`run` writes the file when it reads the agent's first line, after each request it sees settle while it watches the agent, and when the agent ends. Each write replaces the whole file by renaming a new file over it, so a reader never meets part of one. No file means no `costroid run` has started an agent in this job. A file that reads `running`, with an empty `spend` and `requests` at `0`, is a run that has priced nothing yet.

This is a recorded Codex run after its first request, under a 5 USD cap:

```json
{
  "schema": "costroid.status/0.1",
  "state": "running",
  "agent": "codex",
  "updates": "each_request",
  "started_at": "2026-11-01T11:17:09Z",
  "updated_at": "2026-11-01T11:17:10.25Z",
  "spend": [
    {
      "currency": "USD",
      "cost_basis": null,
      "list_cost": "0.0291216"
    }
  ],
  "requests": 1,
  "cap": {
    "currency": "USD",
    "amount": "5",
    "remainder": "4.9708784",
    "overshoot": "0"
  },
  "enforcement_grade": "wrapper-watchdog"
}
```

`updates` says when `spend` changes. `each_request` is a Codex run the wrapper watches: each request is priced from Codex's rollout file as it settles. `agent_end` is every other run, Claude Code's among them: the agent states its usage only when it ends, so `spend` and `requests` are null until then.

`spend` holds one entry per currency and basis, at the catalog's list prices. Entries are never added across a currency or a basis. `cost_basis` is null while Codex works, because its reader states the basis when Codex ends. `requests` counts the model requests priced so far, and is null when the agent states some usage as a turn's or a run's total. `cap.remainder` and `cap.overshoot` set the spend in USD beside the cap, and both are null when that spend is not known.

The file holds amounts, counts, times and words from closed lists. It never holds a prompt, a path, a model name or the model's answer.

When the agent has ended, `state` reads `ended`. The run's last write states the grade the run earned once its rows were checked, the same grade as the run's object beside the rows file, which states what the run came to.

## Ask from inside a run

`costroid mcp` answers the Model Context Protocol on standard input and output, so an agent can ask what its run has cost while it works. Its tools only read: `run_status` reads the status file above, `pull_result` reads the result object of the newest `costroid` check on a pull request's head commit, `policy_check` gives the verdict `costroid policy` gives, and `ledger_pull` reads a pull request's total from a ledger you host. Every amount is a decimal string beside its currency. `policy_check` reads files inside the repository `costroid mcp` was started in, or inside its directory outside a repository, and refuses a rows file, a `costroid.yml` or a policy pack anywhere else, through a symbolic link too. Its verdict judges the rows that are there: only `costroid policy` says that [another infrastructure estimate is missing](policy.md#check-a-verdict-offline). `claude mcp add costroid -- costroid mcp` adds it to Claude Code.

`pull_result` reads GitHub with `GITHUB_TOKEN`, and the repository from `--repo`, else `GITHUB_REPOSITORY`. `ledger_pull` asks the `costroid serve` that `--ledger` names, with `COSTROID_LEDGER_TOKEN` as its bearer: an ingest key, or a CI job's OIDC token. `--ledger` is `https`, or `http` on a loopback address. The agent names a pull request and never a host, so no token goes to a host the command line did not name.

## Price a change before the pull request

The fifth tool of `costroid mcp`, `change_cost`, tells an agent what its change to the infrastructure costs a month while the change is still on its machine. It takes the file that [`costroid infra estimate`](infrastructure.md) reads: a Terraform or OpenTofu plan as JSON, a what-if of Azure, a CloudFormation change set or a Pulumi preview. For Kubernetes it takes the manifests of both sides. In the repository, build the prices once and add the server:

```sh
terraform plan -out=plan.bin && terraform show -json plan.bin > plan.json
costroid infra estimate --plan plan.json   # keeps the prices; change_cost opens no connection
claude mcp add costroid -- costroid mcp    # Claude Code
codex mcp add costroid -- costroid mcp     # Codex
opencode mcp add costroid -- costroid mcp  # OpenCode 2
```

Then ask the agent: `Plan this change, price it with costroid, and tell me before you open the pull request if it says warn or stop.` The description of the tool tells the agent when to ask, how to make the file and to leave the file out of the commit.

This is part of the answer for [the first figure](infrastructure.md#a-first-figure) of the infrastructure guide, where `costroid.yml` on the base branch enforces a budget of USD 250 a month and an increase of USD 100:

```json
{
  "means": "An estimate at list price, not a bill. The costroid check on the pull request decides.",
  "month": {"period": "2026-12", "currency": "USD", "basis": "estimate", "before": "0.00", "after": "135.102", "change": "135.102"},
  "verdict": {
    "word": "stop",
    "why": "The change passes a limit, so the check fails on it.",
    "limits": [
      {"rule": "infrastructure_budget", "currency": "USD", "limit": "250.00", "held": "135.102", "left": "114.898"},
      {"rule": "infrastructure_increase", "currency": "USD", "limit": "100.00", "held": "135.102", "over_by": "35.102"}
    ]
  }
}
```

| Word | Meaning |
| --- | --- |
| `fine` | What has a price is within each infrastructure limit and passes the policy pack. `no_price` names each part that no figure holds. |
| `warn` | The change passes a limit in the warn-only period, the pack warns, or something keeps a limit from being judged: a project with no estimate, a file that leaves resources out, or more parts with no price than the answer names. |
| `stop` | A limit or the pack fails, so the check on the pull request fails. |
| `null` | There is nothing to judge by: `costroid.yml` sets no [infrastructure limit](infrastructure.md#the-policy), or it does not read, or the clone holds no copy of the base branch. `why` says which. |

- The amounts are those of `costroid infra estimate`, in the digits the comment shows, and the verdict is that of `costroid policy`.
- `costroid.yml` is read at the base branch as the clone last fetched it, so an edit in the change does not move its own limit. `verdict.config` names the branch and the commit. The check on the pull request reads the newest one.
- `changes` names the ten resources that move the month most, `needs_usage` the parts that wait for a line in the [usage file](usage-file.md), and `cheaper_settings` the [settings that cost less](infrastructure.md#cheaper-settings).
- The prices are those that `costroid infra estimate` kept on the machine in the last 7 days, and `prices.read_on` says from which day. Where a change needs others, the tool refuses and gives the command that builds them. `costroid mcp --prices DIR` reads a [price build of your own](prices.md). The agent cannot name one.
- The tool runs no Terraform. It runs `git` to read the clone, with every connection of `git` turned off. A file outside the repository is refused, through a symbolic link too.
- A resource can be called anything, so a name in a plan can be written to steer the agent that reads it. Names stand in fields of their own and in no sentence, a name with a space or another character that no address holds reads `not-shown`, and no name changes the word. A refusal that can quote the file says so and puts its reason in quotation marks. The check on the pull request still decides.

## In a workflow

The action sets the same figures as step outputs on the report job: `cost`, `currency`, `cost_basis`, `tokens_input_uncached`, `tokens_cache_read`, `tokens_cache_write`, `tokens_output`, `enforcement_grade`, `catalog_version`, `check_run_id`, `conclusion` and `result`. When the figures hold more than one currency or basis, `currency` or `cost_basis` reads `multiple`, `cost` and the token outputs are empty, and `result` holds each figure.
