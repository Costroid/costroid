# Title

Infrastructure, estimated in USD for 2026-12. The agent's run was priced at list (List-equivalent, not billed). No budget is set, so no rule decides this check. Amounts are withheld here.

# Summary

**Infrastructure, estimated in USD for 2026-12. The agent's run was priced at list (List-equivalent, not billed). No budget is set, so no rule decides this check. Amounts are withheld here.**

Unchecked: the agent's own job wrote these figures, and nothing outside it checked them.

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

| Basis | Enforcement |
| --- | --- |
| List-equivalent, not billed | client-side estimate, can pass the cap |

Amounts are off on this public repository (`comment.show_cost: false`). The rows and the check run's machine block carry them.

<details>
<summary>Infrastructure figures</summary>

Infrastructure, estimated, in USD for 2026-12, from `hcp-terraform`.

The estimate states no currency, so USD is the currency the workflow stated. 1 of 9 resources is unmatched, and no figure here holds its cost.

| Resource | Service | Period |
| --- | --- | --- |
| `ce-W4qN7rTzK2pXv8Lc` | `HCP Terraform cost estimation` | 2026-12 |

The agent figure and these infrastructure figures are not added together. The rows carry their amounts, and so does the check run's machine block.

</details>

<details>
<summary>Policy, agents, models and catalog</summary>

No policy ran on this change.

Agents: `claude-code`. Models: `claude-haiku-5-5`. 19 rows, catalog `0.4.9`, prices read 2026-12-23.

Costroid's own test, not this run: it runs `claude-code` alone on an Anthropic API key, and this run is not that, so no day on [the accuracy page](https://docs.costroid.com/accuracy) speaks for these figures. Nothing has compared this run with a provider's report.

</details>

<details>
<summary>Token classes behind line 1</summary>

| Catalog | Token class |
| --- | --- |
| `0.4.9` | `input_uncached` |
| `0.4.9` | `cache_read` |
| `0.4.9` | `cache_write_5m` |
| `0.4.9` | `cache_write_1h` |
| `0.4.9` | `output` |
| `0.4.9` | `reasoning_output` |
| `0.4.9` | `cached_input_reported` |

Token counts are withheld with the amounts. The rows carry them, and the check run's machine block carries the amounts.

</details>

# Text

```json
{
  "schema": "costroid.result/0.29",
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
}
```
