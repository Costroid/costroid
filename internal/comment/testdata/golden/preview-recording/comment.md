<!-- costroid:comment -->
**No budget set: the recorded run cost USD 0.10 at list (Measured). No rule decides this check.**

These figures are from the demo's recorded run, and are no spend of yours.

Unchecked: the agent's own job wrote these figures, and nothing outside it checked them.

### Costroid

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

| Cost | Basis | Enforcement |
| --- | --- | --- |
| USD 0.10 | Measured | no cap held the run |

<details>
<summary>Cap, policy, agents, models and catalog</summary>

No cap held this run. Cap: USD 0.05, which nothing enforced. Cost: USD 0.10 at list (Measured), USD 0.05 and 1000000 tokens over the cap.

No rule applied: there is no `costroid.yml` in this directory, and the defaults set no budget and no limit. Set `policy.run_budget_usd` to hold each run to a budget.

Agents: `codex`. Models: `gpt-5.5`. 1 row, catalog `0.1.0`, prices read 2026-11-01.

Costroid's own test, not this run: it runs `claude-code` alone on an Anthropic API key, and this run is not that, so no day on [the accuracy page](https://docs.costroid.com/accuracy) speaks for these figures. Nothing has compared this run with a provider's report.

</details>

<details>
<summary>How USD 0.10 at list (Measured) was computed</summary>

| Catalog | Token class | Price id | Unit price | Tokens | Amount |
| --- | --- | --- | --- | --- | --- |
| `0.1.0` | `output` | `openai:gpt-5.5:global:standard:output` | USD 0.10 per million tokens | 1000000 | USD 0.10 |
| Total at list (Measured) | | | | | USD 0.10 |

</details>

Costroid is the cost check for pull requests. [How the check decides](https://docs.costroid.com/policy)

[Costroid Platform (not open yet)](https://costroid.com/account/) · [Export to your FinOps platform or warehouse](https://docs.costroid.com/export)

<details>
<summary>Machine block, the check run was not posted</summary>

```json
{
  "schema": "costroid.result/0.15",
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
      "list_cost": "0.1",
      "cost_basis": "measured",
      "attribution_grade": "unattributed",
      "enforcement_grade": "none",
      "rows": 1,
      "fallback_rows": 0,
      "tokens": {
        "output": "1000000"
      }
    }
  ],
  "figures_omitted": 0,
  "cap": {
    "currency": "USD",
    "amount": "0.05",
    "enforcement_grade": "none",
    "cost": "0.1",
    "cost_basis": "measured",
    "remainder": "0",
    "overshoot": "0.05",
    "overshoot_tokens": "1000000"
  },
  "data": {
    "agents": [
      "codex"
    ],
    "models": [
      "gpt-5.5"
    ],
    "models_omitted": 0,
    "catalog_versions": [
      "0.1.0"
    ],
    "fallback_models": [],
    "fallback_models_omitted": 0,
    "fallback_price_ids": [],
    "fallback_price_ids_omitted": 0
  },
  "lifetime": null,
  "agent_stated": null,
  "recorded": null,
  "rows_origin": "recording",
  "policy": {
    "conclusion": "neutral",
    "trust": "unverified",
    "pack_sha256": "607cf834f754152df00d7fa66bf2e12705255b04c89246a55378d747f45adfe1",
    "config_sha256": "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
    "config": "absent",
    "config_from_base": false,
    "evaluated_at": "2026-11-06T09:00:00Z",
    "warn_only": {
      "active": true,
      "reason": "start_unknown"
    },
    "results": [],
    "joinable_rows": 0
  }
}
```

</details>
