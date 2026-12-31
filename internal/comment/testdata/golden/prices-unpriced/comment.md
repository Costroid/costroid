<!-- costroid:comment -->
**Over the cap: this run cost USD 180.00 at list (Measured), USD 175.00 over its USD 5.00 cap. No budget is set, so no rule decides this check.**

Unchecked: the agent's own job wrote these figures, and nothing outside it checked them.

### Costroid

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

| Cost | Basis | Enforcement |
| --- | --- | --- |
| USD 180.00, fallback price | Measured | the wrapper stops the process at the cap |

Cap: USD 5.00 (the wrapper stops the process at the cap). Cost: USD 180.00 at list (Measured), USD 175.00 and 1000000 tokens over the cap. If the cap stopped the agent before its work was done, its job log says so.

Fallback price: `my-gpt-deployment` is not in catalog `0.1.0` for the tier and token class used, so the sheet's highest price, `openai:fallback:output`, priced it and can overstate the cost severalfold. If `my-gpt-deployment` is a name your gateway or cloud gives a model, say which model it is under [`prices.models`](https://docs.costroid.com/configuration#name-a-model-a-gateway-or-a-cloud-renames) in `costroid.yml`.

This run's rows priced `my-gpt-deployment` as `gpt-5.5`. The base branch's `costroid.yml` says nothing of it, so the figure here is priced as the base says. 2 rows priced as another model than the base branch's `costroid.yml` states could not be priced again, so they count as the run priced them.

<details>
<summary>Policy, agents, models and catalog</summary>

No policy ran on this change.

Agents: `codex`. Models: `my-gpt-deployment`. 1 row, catalog `0.1.0`, prices read 2026-11-01.

Costroid's own test, not this run: it runs `claude-code` alone on an Anthropic API key, and this run is not that, so no day on [the accuracy page](https://docs.costroid.com/accuracy) speaks for these figures. Nothing has compared this run with a provider's report.

</details>

<details>
<summary>How USD 180.00 at list (Measured) was computed</summary>

| Catalog | Token class | Price id | Unit price | Tokens | Amount |
| --- | --- | --- | --- | --- | --- |
| `0.1.0` | `output` | `openai:fallback:output` | USD 180.00 per million tokens | 1000000 | USD 180.00 |
| Total at list (Measured) | | | | | USD 180.00 |

</details>

Costroid is the cost check for pull requests. [How the check decides](https://docs.costroid.com/policy)

[Costroid Platform (not open yet)](https://app.costroid.com/?installation=github%3A58120394) · [Export to your FinOps platform or warehouse](https://docs.costroid.com/export)

<details>
<summary>Machine block, copied from check run 16873409921</summary>

```json
{
  "schema": "costroid.result/0.9",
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
  "rows": 1,
  "run_identity": "unverified",
  "figures": [
    {
      "currency": "USD",
      "list_cost": "180",
      "cost_basis": "measured",
      "attribution_grade": "unattributed",
      "enforcement_grade": "wrapper-watchdog",
      "rows": 1,
      "fallback_rows": 1,
      "tokens": {
        "output": "1000000"
      }
    }
  ],
  "figures_omitted": 0,
  "cap": {
    "currency": "USD",
    "amount": "5",
    "enforcement_grade": "wrapper-watchdog",
    "cost": "180",
    "cost_basis": "measured",
    "remainder": "0",
    "overshoot": "175",
    "overshoot_tokens": "1000000"
  },
  "data": {
    "agents": [
      "codex"
    ],
    "models": [
      "my-gpt-deployment"
    ],
    "models_omitted": 0,
    "catalog_versions": [
      "0.1.0"
    ],
    "fallback_models": [
      "my-gpt-deployment"
    ],
    "fallback_models_omitted": 0,
    "fallback_price_ids": [
      "openai:fallback:output"
    ],
    "fallback_price_ids_omitted": 0
  },
  "lifetime": null,
  "agent_stated": null,
  "recorded": null
}
```

</details>
