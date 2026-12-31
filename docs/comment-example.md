# The comment a pull request gets

This is what `costroid demo --markdown` prints: Costroid's comment on a recorded run of Claude Code.

---

<!-- costroid:comment -->
**Within budget, by the job's own figures: this run cost USD 0.039 at list (Measured) of the USD 5.00 run budget. Nothing outside the job checked the figures, so the check is neutral.**

### Costroid

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

| Cost | Basis | Enforcement |
| --- | --- | --- |
| USD 0.039 | Measured | no cap held the run |

Prompt cache, `claude-opus-5-5`: hit rate 82.8%, cost efficiency 74.4% at list prices (Measured, catalog `0.4.9`).

<details>
<summary>Cap, budget, policy, agents, models and catalog</summary>

No cap held this run.

Run budget: USD 5.00, from `policy.run_budget_usd` in `costroid.yml`.

Over budget, the rule would warn until the warn-only period ends, then fail. [The policy page](https://docs.costroid.com/policy) says what lets a budget pass. A change to `costroid.yml` in this pull request applies after the merge, because the verdict reads the base branch's file.

Agents: `claude-code`. Models: `claude-haiku-5-5`, `claude-opus-5-5`. 12 rows, catalog `0.4.9`, prices read 2026-12-23.

Costroid's own test, not this run: `claude-code` 2.1.316 on Anthropic passed 14 of the 14 days it ran, 2026-11-15 to 2026-11-28 (UTC), and on each day that passed every token class matched Anthropic's usage report count for count. [The accuracy page](https://docs.costroid.com/accuracy) lists every day. Nothing has compared this run with a provider's report.

</details>

<details>
<summary>Prompt cache by model</summary>

| Agent | Model | Basis | Cache read | Cache write | Uncached input | Hit rate | Input cost | Same input uncached | Cost efficiency |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `claude-code` | `claude-opus-5-5` | Measured | 28767 | 5959 | 4 | 82.8% | USD 0.0355644 | USD 0.13892 | 74.4% |
| `claude-code` | `claude-haiku-5-5` | Measured | 0 | 0 | 1200 | 0.0% | USD 0.00012 | USD 0.00012 | 0.0% |

Both figures follow the Tokenomics Foundation's "AI Tokenomics Prompt Cache Explainer" (CC BY 4.0). [How Costroid works them out](https://docs.costroid.com/prompt-cache).

</details>

<details>
<summary>How USD 0.039 at list (Measured) was computed</summary>

| Catalog | Token class | Price id | Unit price | Tokens | Amount |
| --- | --- | --- | --- | --- | --- |
| `0.4.9` | `input_uncached` | `anthropic:claude-haiku-5-5:global:standard:to-100000:input_uncached` | USD 0.10 per million tokens | 1200 | USD 0.00012 |
| `0.4.9` | `input_uncached` | `anthropic:claude-opus-5-5:global:standard:all:input_uncached` | USD 4.00 per million tokens | 4 | USD 0.000016 |
| `0.4.9` | `cache_read` | `anthropic:claude-opus-5-5:global:standard:all:cache_read` | USD 0.20 per million tokens | 28767 | USD 0.0057534 |
| `0.4.9` | `cache_write_5m` | `anthropic:claude-opus-5-5:global:standard:all:cache_write_5m` | USD 5.00 per million tokens | 5959 | USD 0.029795 |
| `0.4.9` | `output` | `anthropic:claude-haiku-5-5:global:standard:to-100000:output` | USD 0.50 per million tokens | 17 | USD 0.0000085 |
| `0.4.9` | `output` | `anthropic:claude-opus-5-5:global:standard:all:output` | USD 20.00 per million tokens | 173 | USD 0.00346 |
| `0.4.9` | `cached_input_reported` | `anthropic:informational:cached_input_reported` | informational, not priced | 28767 | No amount: not priced |
| Total at list (Measured) | | | | | USD 0.0391529 |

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
      "list_cost": "0.0391529",
      "cost_basis": "measured",
      "attribution_grade": "unattributed",
      "enforcement_grade": "none",
      "rows": 12,
      "fallback_rows": 0,
      "tokens": {
        "cache_read": "28767",
        "cache_write_5m": "5959",
        "cached_input_reported": "28767",
        "input_uncached": "1204",
        "output": "190"
      }
    }
  ],
  "figures_omitted": 0,
  "cap": null,
  "data": {
    "agents": [
      "claude-code"
    ],
    "models": [
      "claude-haiku-5-5",
      "claude-opus-5-5"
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
  "policy": {
    "conclusion": "neutral",
    "trust": "unverified",
    "pack_sha256": "607cf834f754152df00d7fa66bf2e12705255b04c89246a55378d747f45adfe1",
    "config_sha256": "d3cbc6bf0befd44c89f0089e36ad6998cc03013cd13de8e31bf49846be83d364",
    "config_ref": "1111111111111111111111111111111111111111",
    "config": "found",
    "config_from_base": true,
    "evaluated_at": "2026-11-07T11:40:00Z",
    "warn_only": {
      "active": true,
      "reason": "in_period",
      "started": "2026-11-02T09:00:00Z",
      "ends": "2026-11-09T09:00:00Z"
    },
    "results": [
      {
        "rule": "run_budget",
        "outcome": "unproven",
        "reason": "unverified_rows",
        "limit_usd": "5",
        "cost_usd": "0.0391529"
      }
    ],
    "joinable_rows": 0
  },
  "cache": [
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
        "cache_read": "28767",
        "cache_write_5m": "5959",
        "input_uncached": "4"
      },
      "prompt_cost": "0.0355644",
      "uncached_equivalent": "0.13892",
      "hit_rate": "0.8283",
      "cost_efficiency": "0.7440",
      "assumed_ttl": [],
      "fallback_rows": 0,
      "unpriced_rows": 0
    },
    {
      "agent": "claude-code",
      "model": "claude-haiku-5-5",
      "currency": "USD",
      "cost_basis": "measured",
      "state": "figured",
      "catalog_versions": [
        "0.4.9"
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
