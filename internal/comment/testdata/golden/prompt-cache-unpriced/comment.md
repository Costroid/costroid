<!-- costroid:comment -->
**No budget set: this run cost USD 0.03 at list (List-equivalent, not billed). No rule decides this check.**

Unchecked: the agent's own job wrote these figures, and nothing outside it checked them.

### Costroid

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

| Cost | Basis | Enforcement |
| --- | --- | --- |
| USD 0.03, subscription | List-equivalent, not billed | no cap held the run |

This run signed in on a subscription: list-equivalent, no provider report to reconcile.

Prompt cache, `claude-sonnet-5-5`: hit rate 82.0%. No cost efficiency: 4 cache rows state no uncached price, so the uncached cost is unknown (List-equivalent, not billed, catalog `0.3.0`).

<details>
<summary>Cap, policy, agents, models and catalog</summary>

No cap held this run.

No policy ran on this change.

Agents: `claude-code`. Models: `claude-haiku-5-5`, `claude-sonnet-5-5`. 12 rows, catalog `0.3.0`, prices read 2026-11-08.

Costroid's own test, not this run: it runs `claude-code` alone on an Anthropic API key, and this run is not that, so no day on [the accuracy page](https://docs.costroid.com/accuracy) speaks for these figures. Nothing has compared this run with a provider's report.

</details>

<details>
<summary>Prompt cache by model</summary>

| Agent | Model | Basis | Cache read | Cache write | Uncached input | Hit rate | Input cost | Same input uncached | Cost efficiency |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `claude-code` | `claude-sonnet-5-5` | List-equivalent, not billed | 28899 | 6341 | 4 | 82.0% | USD 0.0282619 | Unknown | No uncached price on 4 rows |
| `claude-code` | `claude-haiku-5-5` | List-equivalent, not billed | 0 | 0 | 1200 | 0.0% | USD 0.00012 | USD 0.00012 | 0.0% |

Both figures follow the Tokenomics Foundation's "AI Tokenomics Prompt Cache Explainer" (CC BY 4.0). [How Costroid works them out](https://docs.costroid.com/prompt-cache).

</details>

<details>
<summary>How USD 0.03 at list (List-equivalent, not billed) was computed</summary>

| Catalog | Token class | Price id | Unit price | Tokens | Amount |
| --- | --- | --- | --- | --- | --- |
| `0.3.0` | `input_uncached` | `anthropic:claude-haiku-5-5:global:standard:to-100000:input_uncached` | USD 0.10 per million tokens | 1200 | USD 0.00012 |
| `0.3.0` | `input_uncached` | `anthropic:claude-sonnet-5-5:global:standard:all:input_uncached` | USD 2.00 per million tokens | 4 | USD 0.000008 |
| `0.3.0` | `cache_read` | `anthropic:claude-sonnet-5-5:global:standard:all:cache_read` | USD 0.10 per million tokens | 28899 | USD 0.0028899 |
| `0.3.0` | `cache_write_1h` | `anthropic:claude-sonnet-5-5:global:standard:all:cache_write_1h` | USD 4.00 per million tokens | 6341 | USD 0.025364 |
| `0.3.0` | `output` | `anthropic:claude-haiku-5-5:global:standard:to-100000:output` | USD 0.50 per million tokens | 18 | USD 0.000009 |
| `0.3.0` | `output` | `anthropic:claude-sonnet-5-5:global:standard:all:output` | USD 10.00 per million tokens | 184 | USD 0.00184 |
| `0.3.0` | `cached_input_reported` | `anthropic:informational:cached_input_reported` | informational, not priced | 28899 | No amount: not priced |
| Total at list (List-equivalent, not billed) | | | | | USD 0.0302309 |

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
  "rows": 12,
  "run_identity": "unverified",
  "figures": [
    {
      "currency": "USD",
      "list_cost": "0.0302309",
      "cost_basis": "list_equivalent",
      "attribution_grade": "unattributed",
      "enforcement_grade": "none",
      "rows": 12,
      "fallback_rows": 0,
      "tokens": {
        "cache_read": "28899",
        "cache_write_1h": "6341",
        "cached_input_reported": "28899",
        "input_uncached": "1204",
        "output": "202"
      }
    }
  ],
  "figures_omitted": 0,
  "cap": {
    "currency": "USD",
    "amount": "5",
    "enforcement_grade": "none",
    "cost": "0.0302309",
    "cost_basis": "list_equivalent",
    "remainder": "4.9697691",
    "overshoot": "0",
    "overshoot_tokens": "0"
  },
  "data": {
    "agents": [
      "claude-code"
    ],
    "models": [
      "claude-haiku-5-5",
      "claude-sonnet-5-5"
    ],
    "models_omitted": 0,
    "catalog_versions": [
      "0.3.0"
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
      "model": "claude-sonnet-5-5",
      "currency": "USD",
      "cost_basis": "list_equivalent",
      "state": "unpriced",
      "catalog_versions": [
        "0.3.0"
      ],
      "tokens": {
        "cache_read": "28899",
        "cache_write_1h": "6341",
        "input_uncached": "4"
      },
      "prompt_cost": "0.0282619",
      "hit_rate": "0.8200",
      "assumed_ttl": [],
      "fallback_rows": 0,
      "unpriced_rows": 4
    },
    {
      "agent": "claude-code",
      "model": "claude-haiku-5-5",
      "currency": "USD",
      "cost_basis": "list_equivalent",
      "state": "figured",
      "catalog_versions": [
        "0.3.0"
      ],
      "tokens": {
        "input_uncached": "1200"
      },
      "prompt_cost": "0.00012",
      "uncached_equivalent": "0.00012",
      "hit_rate": "0.0000",
      "cost_efficiency": "0.0000",
      "assumed_ttl": [],
      "fallback_rows": 0,
      "unpriced_rows": 0
    }
  ],
  "cache_omitted": 0
}
```

</details>
