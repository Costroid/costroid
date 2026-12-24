<!-- costroid:comment -->
**No budget set: this run was priced at list (List-equivalent, not billed). No rule decides this check. Amounts are withheld here.**

Unchecked: the agent's own job wrote these figures, and nothing outside it checked them.

### Costroid

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

| Basis | Enforcement |
| --- | --- |
| List-equivalent, not billed | client-side estimate, can pass the cap |

`shop/OrdersA9B65338` (construct `Shop/Orders/Resource`) is named by the opportunity `AWS RDS Extended Support (USD)` on Costroid Platform, and this change leaves it in Extended Support. Setting `Properties.EngineVersion` to `15` would end that cost. Standard support for `15` ends on 2028-02-29.

Amounts are off on this public repository (`comment.show_cost: false`). The rows and the check run's machine block carry them.

<details>
<summary>Policy, agents, models and catalog</summary>

No policy ran on this change.

Agents: `claude-code`. Models: `claude-haiku-5-5`. 19 rows, catalog `0.4.8`, prices read 2026-12-21.

Costroid's own test, not this run: it runs `claude-code` alone on an Anthropic API key, and this run is not that, so no day on [the accuracy page](https://docs.costroid.com/accuracy) speaks for these figures. Nothing has compared this run with a provider's report.

</details>

<details>
<summary>Token classes behind line 1</summary>

| Catalog | Token class |
| --- | --- |
| `0.4.8` | `input_uncached` |
| `0.4.8` | `cache_read` |
| `0.4.8` | `cache_write_5m` |
| `0.4.8` | `cache_write_1h` |
| `0.4.8` | `output` |
| `0.4.8` | `reasoning_output` |
| `0.4.8` | `cached_input_reported` |

Token counts are withheld with the amounts. The rows carry them, and the check run's machine block carries the amounts.

</details>

Costroid is the cost check for pull requests. [How the check decides](https://docs.costroid.com/policy)

[Costroid Platform (not open yet)](https://app.costroid.com/?installation=github%3A58120394) · [Export to your FinOps platform or warehouse](https://docs.costroid.com/export)

<details>
<summary>Machine block, copied from check run 16873409921</summary>

```json
{
  "schema": "costroid.result/0.25",
  "check_run_id": 16873409921,
  "conclusion": "neutral",
  "state": "reported",
  "agent_error": null,
  "agent_skipped": null,
  "head_sha": "9f2c6e1ab47d03f58c1e7726d0b4a93e5f618c2d",
  "ci_run": null,
  "rows_sha256": null,
  "rows_file_sha256": null,
  "amounts": "withheld",
  "rows": 19,
  "run_identity": "unverified",
  "figures": [
    {
      "currency": "USD",
      "cost_basis": "list_equivalent",
      "attribution_grade": "unattributed",
      "enforcement_grade": "agent-flag",
      "rows": 19,
      "fallback_rows": 0
    }
  ],
  "figures_omitted": 0,
  "cap": null,
  "data": {
    "agents": [
      "claude-code"
    ],
    "models": [
      "claude-haiku-5-5"
    ],
    "models_omitted": 0,
    "catalog_versions": [
      "0.4.8"
    ],
    "fallback_models": [],
    "fallback_models_omitted": 0,
    "fallback_price_ids": [],
    "fallback_price_ids_omitted": 0
  },
  "lifetime": null,
  "agent_stated": null,
  "recorded": null,
  "opportunities": {
    "read_at": "2026-12-21T20:40:11Z",
    "entries": [
      {
        "address": "shop/OrdersA9B65338",
        "construct": "Shop/Orders/Resource",
        "opportunity_id": "3f6c2a8e-91d4-4b0f-a2e7-5c18d9b04e61",
        "name": "AWS RDS Extended Support (USD)",
        "pattern": "AWS RDS Extended Support",
        "state": "offer",
        "setting": "Properties.EngineVersion",
        "value": "15",
        "value_until": "2028-03-01T00:00:00Z",
        "change": {
          "currency": "USD",
          "charge_period_start": "2026-12-01T00:00:00Z",
          "charge_period_end": "2027-01-01T00:00:00Z",
          "cost_basis": "estimate",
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
}
```

</details>
