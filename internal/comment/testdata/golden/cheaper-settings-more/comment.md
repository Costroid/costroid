<!-- costroid:comment -->
**Infrastructure, estimated: the change adds USD 45.85 a month, to USD 164.27 for 2026-12. The agent's run cost USD 0.0016 at list (List-equivalent, not billed). No budget is set, so no rule decides this check.**

Unchecked: the agent's own job wrote these figures, and nothing outside it checked them.

### Costroid

Infrastructure, estimated: USD 164.27 for 2026-12, from `hcp-terraform`. 1 resource is left out of it.

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

| Cost | Basis | Enforcement |
| --- | --- | --- |
| USD 0.0016 | List-equivalent, not billed | client-side estimate, can pass the cap |

<details>
<summary>3 ways to pay less, the first by USD 297.60 a month at list price</summary>

`module.db.aws_db_instance.orders` pays for Extended Support. PostgreSQL `15` would cost USD 297.60 a month less at list price. It is an upgrade to plan and test, and standard support for `15` ends on 2028-02-29. The instance class and the storage stay as they are ([page](https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/extended-support-charges.html)).

`aws_memorydb_cluster.profiles` runs Redis OSS. Valkey `7.2` would cost USD 178.56 a month less at list price. It is an upgrade to plan and test. The node type and the number of nodes stay as they are ([page](https://aws.amazon.com/blogs/database/amazon-elasticache-and-amazon-memorydb-announce-support-for-valkey/)).

`aws_elasticache_serverless_cache.pages` would cost USD 131.69 a month less at list price with `engine` set to `valkey`. The limits of the cache stay as they are ([page](https://aws.amazon.com/elasticache/faqs/)). Check first: the client works with Valkey. The figure rests on assumed usage. The machine block counts 4 more like these.

</details>

<details>
<summary>Infrastructure figures</summary>

The estimate states no currency, so USD is the currency the workflow stated. Before the change the estimate was USD 118.42 a month. 1 of 9 resources is unmatched, and no figure here holds its cost.

| Resource | Service | Period | Amount | Monthly change | Basis |
| --- | --- | --- | --- | --- | --- |
| `ce-W4qN7rTzK2pXv8Lc` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 45.85 | Estimated |

The agent figure and these infrastructure figures are not added together.

</details>

<details>
<summary>Cap, policy, agents, models and catalog</summary>

Cap: USD 5.00 (client-side estimate, can pass the cap). Cost: USD 0.0016 at list (List-equivalent, not billed), USD 4.998 under the cap.

No policy ran on this change.

Agents: `claude-code`. Models: `claude-haiku-5-5`. 19 rows, catalog `0.4.9`, prices read 2026-12-23.

Costroid's own test, not this run: it runs `claude-code` alone on an Anthropic API key, and this run is not that, so no day on [the accuracy page](https://docs.costroid.com/accuracy) speaks for these figures. Nothing has compared this run with a provider's report.

</details>

<details>
<summary>How USD 0.0016 at list (List-equivalent, not billed) was computed</summary>

| Catalog | Token class | Price id | Unit price | Tokens | Amount |
| --- | --- | --- | --- | --- | --- |
| `0.4.9` | `input_uncached` | `anthropic:claude-haiku-5-5:global:standard:to-100000:input_uncached` | USD 0.10 per million tokens | 8 | USD 0.0000008 |
| `0.4.9` | `cache_read` | `anthropic:claude-haiku-5-5:global:standard:to-100000:cache_read` | USD 0.01 per million tokens | 15605 | USD 0.00015605 |
| `0.4.9` | `cache_write_5m` | `anthropic:claude-haiku-5-5:global:standard:to-100000:cache_write_5m` | USD 0.125 per million tokens | 3495 | USD 0.000436875 |
| `0.4.9` | `cache_write_1h` | `anthropic:claude-haiku-5-5:global:standard:to-100000:cache_write_1h` | USD 0.20 per million tokens | 4450 | USD 0.00089 |
| `0.4.9` | `output` | `anthropic:claude-haiku-5-5:global:standard:to-100000:output` | USD 0.50 per million tokens | 272 | USD 0.000136 |
| `0.4.9` | `reasoning_output` | `anthropic:informational:reasoning_output` | informational, not priced | 121 | No amount: not priced |
| `0.4.9` | `cached_input_reported` | `anthropic:informational:cached_input_reported` | informational, not priced | 15605 | No amount: not priced |
| Total at list (List-equivalent, not billed) | | | | | USD 0.001619725 |

</details>

Costroid is the cost check for pull requests. [How the check decides](https://docs.costroid.com/policy)

[Costroid Platform (not open yet)](https://app.costroid.com/?installation=github%3A58120394) · [Export to your FinOps platform or warehouse](https://docs.costroid.com/export)

<details>
<summary>Machine block, copied from check run 16873409921</summary>

```json
{
  "schema": "costroid.result/0.29",
  "check_run_id": 16873409921,
  "conclusion": "neutral",
  "state": "reported",
  "agent_error": null,
  "agent_skipped": null,
  "head_sha": "9f2c6e1ab47d03f58c1e7726d0b4a93e5f618c2d",
  "ci_run": null,
  "rows_sha256": null,
  "rows_file_sha256": null,
  "amounts": "shown",
  "rows": 19,
  "run_identity": "unverified",
  "figures": [
    {
      "currency": "USD",
      "list_cost": "0.001619725",
      "cost_basis": "list_equivalent",
      "attribution_grade": "unattributed",
      "enforcement_grade": "agent-flag",
      "rows": 19,
      "fallback_rows": 0,
      "tokens": {
        "cache_read": "15605",
        "cache_write_1h": "4450",
        "cache_write_5m": "3495",
        "cached_input_reported": "15605",
        "input_uncached": "8",
        "output": "272",
        "reasoning_output": "121"
      }
    }
  ],
  "figures_omitted": 0,
  "cap": {
    "currency": "USD",
    "amount": "5",
    "enforcement_grade": "agent-flag",
    "cost": "0.001619725",
    "cost_basis": "list_equivalent",
    "remainder": "4.998380275",
    "overshoot": "0",
    "overshoot_tokens": "0"
  },
  "data": {
    "agents": [
      "claude-code"
    ],
    "models": [
      "claude-haiku-5-5"
    ],
    "models_omitted": 0,
    "catalog_versions": [
      "0.4.9"
    ],
    "fallback_models": [],
    "fallback_models_omitted": 0,
    "fallback_price_ids": [],
    "fallback_price_ids_omitted": 0
  },
  "lifetime": null,
  "agent_stated": null,
  "recorded": null,
  "estimates": [
    {
      "source": "hcp-terraform",
      "currency": "USD",
      "charge_period_start": "2026-12-01T00:00:00Z",
      "charge_period_end": "2027-01-01T00:00:00Z",
      "cost_basis": "estimate",
      "list_cost": "164.27",
      "rows": 1,
      "left_out": {
        "resources": 1,
        "resources_read": 9
      }
    }
  ],
  "estimates_omitted": 0,
  "cheaper_settings": {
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
        "address": "aws_memorydb_cluster.profiles",
        "instances": 1,
        "rule": "memorydb_redis_to_valkey",
        "already_runs": true,
        "settings": [
          {
            "path": "engine",
            "from": "redis",
            "to": "valkey"
          },
          {
            "path": "engine_version",
            "from": "7.1",
            "to": "7.2"
          }
        ],
        "page": "https://aws.amazon.com/blogs/database/amazon-elasticache-and-amazon-memorydb-announce-support-for-valkey/",
        "page_read": "2026-11-01",
        "check": [
          "client_library"
        ],
        "until": null,
        "change": {
          "currency": "USD",
          "charge_period_start": "2026-12-01T00:00:00Z",
          "charge_period_end": "2027-01-01T00:00:00Z",
          "cost_basis": "estimate",
          "list_cost_decrease": "178.56",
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
      },
      {
        "address": "aws_ebs_volume.small",
        "instances": 1,
        "rule": "ebs_io1_to_io2",
        "already_runs": false,
        "settings": [
          {
            "path": "type",
            "from": "io1",
            "to": "io2"
          }
        ],
        "page": "https://docs.aws.amazon.com/ebs/latest/userguide/ebs-volume-types.html",
        "page_read": "2026-12-21",
        "check": [],
        "until": null,
        "change": {
          "currency": "USD",
          "charge_period_start": "2026-12-01T00:00:00Z",
          "charge_period_end": "2027-01-01T00:00:00Z",
          "cost_basis": "estimate",
          "list_cost_decrease": "0.99",
          "quality": "complete",
          "price_bundle": "4f1c09d27ab3e865@sha256:c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2"
        }
      }
    ],
    "entries_omitted": 2,
    "not_offered": {
      "condition_unknown": 0,
      "turned_off": 0
    }
  }
}
```

</details>
