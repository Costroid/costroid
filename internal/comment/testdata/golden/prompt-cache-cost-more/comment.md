<!-- costroid:comment -->
**No budget set: this run cost USD 0.35 at list (Measured). No rule decides this check.**

Unchecked: the agent's own job wrote these figures, and nothing outside it checked them.

### Costroid

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

| Cost | Basis | Enforcement |
| --- | --- | --- |
| USD 0.35 | Measured | no cap held the run |

Prompt cache, `gpt-5.5-pro`: none. Catalog `0.4.9` prices no prompt cache for this model.

Prompt cache, `claude-opus-5-5`: hit rate 8.7%, cost efficiency −78.7% at list prices. The cache writes cost more than the cache reads saved (Measured, catalog `0.4.9`).

<details>
<summary>Cap, policy, agents, models and catalog</summary>

No cap held this run.

No policy ran on this change.

Agents: `claude-code`. Models: `claude-opus-5-5`, `gpt-5.5-pro`. 4 rows, catalog `0.4.9`, prices read 2026-12-23.

Costroid's own test, not this run: it runs `claude-code` alone on an Anthropic API key, and this run is not that, so no day on [the accuracy page](https://docs.costroid.com/accuracy) speaks for these figures. Nothing has compared this run with a provider's report.

</details>

<details>
<summary>Prompt cache by model</summary>

| Agent | Model | Basis | Cache read | Cache write | Uncached input | Hit rate | Input cost | Same input uncached | Cost efficiency |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `claude-code` | `gpt-5.5-pro` | Measured | 0 | 0 | 9000 | No prompt cache in the catalog | USD 0.27 | Not figured | Not figured |
| `claude-code` | `claude-opus-5-5` | Measured | 1000 | 10000 | 500 | 8.7% | USD 0.0822 | USD 0.046 | −78.7% |

Both figures follow the Tokenomics Foundation's "AI Tokenomics Prompt Cache Explainer" (CC BY 4.0). [How Costroid works them out](https://docs.costroid.com/prompt-cache).

</details>

<details>
<summary>How USD 0.35 at list (Measured) was computed</summary>

| Catalog | Token class | Price id | Unit price | Tokens | Amount |
| --- | --- | --- | --- | --- | --- |
| `0.4.9` | `input_uncached` | `anthropic:claude-opus-5-5:global:standard:all:input_uncached` | USD 4.00 per million tokens | 500 | USD 0.002 |
| `0.4.9` | `input_uncached` | `openai:gpt-5.5-pro:global:standard:to-272000:input_uncached` | USD 30.00 per million tokens | 9000 | USD 0.27 |
| `0.4.9` | `cache_read` | `anthropic:claude-opus-5-5:global:standard:all:cache_read` | USD 0.20 per million tokens | 1000 | USD 0.0002 |
| `0.4.9` | `cache_write_1h` | `anthropic:claude-opus-5-5:global:standard:all:cache_write_1h` | USD 8.00 per million tokens | 10000 | USD 0.08 |
| Total at list (Measured) | | | | | USD 0.3522 |

</details>

Costroid is the cost check for pull requests. [How the check decides](https://docs.costroid.com/policy)

[Costroid Platform (not open yet)](https://app.costroid.com/?installation=github%3A58120394) · [Export to your FinOps platform or warehouse](https://docs.costroid.com/export)

<details>
<summary>Machine block, copied from check run 16873409921</summary>

```json
{
  "schema": "costroid.result/0.17",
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
  "cache": [
    {
      "agent": "claude-code",
      "model": "gpt-5.5-pro",
      "currency": "USD",
      "cost_basis": "measured",
      "state": "no_cache_prices",
      "catalog_versions": [
        "0.4.9"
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
        "0.4.9"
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

</details>
