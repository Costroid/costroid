# Title

No budget set: this run was priced at list (Measured). No rule decides this check. Amounts are withheld here.

# Summary

**No budget set: this run was priced at list (Measured). No rule decides this check. Amounts are withheld here.**

Unchecked: the agent's own job wrote these figures, and nothing outside it checked them.

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

| Basis | Enforcement |
| --- | --- |
| Measured | no cap held the run |

Prompt cache, `claude-opus-5-5`: hit rate 8.7% (Measured, catalog `0.4.8`).

Prompt cache, `gpt-5.5-pro`: none. Catalog `0.4.8` prices no prompt cache for this model.

Amounts are off on this public repository (`comment.show_cost: false`). The rows and the check run's machine block carry them.

<details>
<summary>Policy, agents, models and catalog</summary>

No policy ran on this change.

Agents: `claude-code`. Models: `claude-opus-5-5`, `gpt-5.5-pro`. 4 rows, catalog `0.4.8`, prices read 2026-12-21.

Costroid's own test, not this run: it runs `claude-code` alone on an Anthropic API key, and this run is not that, so no day on [the accuracy page](https://docs.costroid.com/accuracy) speaks for these figures. Nothing has compared this run with a provider's report.

</details>

<details>
<summary>Prompt cache by model</summary>

| Agent | Model | Basis | Hit rate |
| --- | --- | --- | --- |
| `claude-code` | `claude-opus-5-5` | Measured | 8.7% |
| `claude-code` | `gpt-5.5-pro` | Measured | No prompt cache in the catalog |

Both figures follow the Tokenomics Foundation's "AI Tokenomics Prompt Cache Explainer" (CC BY 4.0). [How Costroid works them out](https://docs.costroid.com/prompt-cache).

</details>

<details>
<summary>Token classes behind line 1</summary>

| Catalog | Token class |
| --- | --- |
| `0.4.8` | `input_uncached` |
| `0.4.8` | `cache_read` |
| `0.4.8` | `cache_write_1h` |

Token counts are withheld with the amounts. The rows carry them, and the check run's machine block carries the amounts.

</details>

# Text

```json
{
  "schema": "costroid.result/0.17",
  "conclusion": "neutral",
  "state": "reported",
  "agent_error": null,
  "agent_skipped": null,
  "head_sha": "9f2c6e1ab47d03f58c1e7726d0b4a93e5f618c2d",
  "ci_run": null,
  "rows_sha256": null,
  "rows_file_sha256": null,
  "amounts": "shown",
  "rows": 4,
  "run_identity": "unverified",
  "figures": [
    {
      "currency": "USD",
      "list_cost": "0.3522",
      "cost_basis": "measured",
      "attribution_grade": "unattributed",
      "enforcement_grade": "none",
      "rows": 4,
      "fallback_rows": 0,
      "tokens": {
        "cache_read": "1000",
        "cache_write_1h": "10000",
        "input_uncached": "9500"
      }
    }
  ],
  "figures_omitted": 0,
  "cap": {
    "currency": "USD",
    "amount": "5",
    "enforcement_grade": "none",
    "cost": "0.3522",
    "cost_basis": "measured",
    "remainder": "4.6478",
    "overshoot": "0",
    "overshoot_tokens": "0"
  },
  "data": {
    "agents": [
      "claude-code"
    ],
    "models": [
      "claude-opus-5-5",
      "gpt-5.5-pro"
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
  "cache": [
    {
      "agent": "claude-code",
      "model": "gpt-5.5-pro",
      "currency": "USD",
      "cost_basis": "measured",
      "state": "no_cache_prices",
      "catalog_versions": [
        "0.4.8"
      ],
      "tokens": {
        "input_uncached": "9000"
      },
      "prompt_cost": "0.27",
      "assumed_ttl": [],
      "fallback_rows": 0,
      "unpriced_rows": 0
    },
    {
      "agent": "claude-code",
      "model": "claude-opus-5-5",
      "currency": "USD",
      "cost_basis": "measured",
      "state": "figured",
      "catalog_versions": [
        "0.4.8"
      ],
      "tokens": {
        "cache_read": "1000",
        "cache_write_1h": "10000",
        "input_uncached": "500"
      },
      "prompt_cost": "0.0822",
      "uncached_equivalent": "0.046",
      "hit_rate": "0.0870",
      "cost_efficiency": "-0.7870",
      "assumed_ttl": [],
      "fallback_rows": 0,
      "unpriced_rows": 0
    }
  ],
  "cache_omitted": 0
}
```
