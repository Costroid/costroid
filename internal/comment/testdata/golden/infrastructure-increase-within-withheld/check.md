# Title

Within limit, by the job's own figures: an infrastructure estimate adds no more than the infrastructure increase limit allows. Nothing outside the job checked the figures, so the check is neutral. Amounts are withheld here.

# Summary

**Within limit, by the job's own figures: an infrastructure estimate adds no more than the infrastructure increase limit allows. Nothing outside the job checked the figures, so the check is neutral. Amounts are withheld here.**

The change adds or changes 3 parts that have no price, so the increase leaves them out: `azurerm_frontdoor.edge`; `aws_lb.api`, capacity units; and 1 more.

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

| Basis | Enforcement |
| --- | --- |
| List-equivalent, not billed | client-side estimate, can pass the cap |

Amounts are off on this public repository (`comment.show_cost: false`). The rows and the check run's machine block carry them.

<details>
<summary>Infrastructure figures</summary>

Infrastructure, estimated, in USD for 2026-12, from `hcp-terraform`.

The estimate states no currency, so USD is the currency the workflow stated. 1 of 9 resources is unmatched, and no figure here holds its cost.

The agent figure and these infrastructure figures are not added together. The rows carry their amounts, and so does the check run's machine block.

<details>
<summary>Infrastructure rows</summary>

| Resource | Service | Period |
| --- | --- | --- |
| `ce-W4qN7rTzK2pXv8Lc` | `HCP Terraform cost estimation` | 2026-12 |

</details>

</details>

<details>
<summary>Policy, agents, models and catalog</summary>

[The policy page](https://docs.costroid.com/policy) says what lets a rule pass. A change to `costroid.yml` in this pull request applies after the merge, because the verdict reads the base branch's file.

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
  "left_out": {
    "unpriced_changes": [
      {
        "resource": "azurerm_frontdoor.edge"
      },
      {
        "resource": "aws_lb.api",
        "part": "capacity units"
      }
    ]
  },
  "policy": {
    "conclusion": "neutral",
    "trust": "unverified",
    "pack_sha256": "f4c1ead8c3a3aee90df046f4f8b98f5092c0daf02fbd877779383f8635d0c6e0",
    "config_sha256": "0c06d6d5e7c1986e3027068655a26ffe1c4d66f0fd533c5c274dac8dfb15a893",
    "config_ref": "1111111111111111111111111111111111111111",
    "config": "found",
    "config_from_base": true,
    "evaluated_at": "2026-11-06T09:00:00Z",
    "warn_only": {
      "active": true,
      "reason": "in_period",
      "started": "2026-11-02T09:00:00Z",
      "ends": "2026-11-09T09:00:00Z"
    },
    "results": [
      {
        "rule": "infrastructure_increase",
        "outcome": "unproven",
        "reason": "unverified_rows",
        "limit_amount": "200",
        "limit_currency": "USD",
        "increase_amount": "45.85",
        "unpriced_changes": 3
      }
    ],
    "joinable_rows": 0
  }
}
```
