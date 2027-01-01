<!-- costroid:comment -->
**Within budget, by the job's own figures: this run cost USD 0.052 at list (Tokens only, web searches left out) of the USD 0.06 run budget. Nothing outside the job checked the figures, so the check is neutral.**

Pull request budget: USD 0.072 at list (Tokens only, web searches left out) over this pull request's runs is within the USD 0.08 budget, by the job's own figures, so this rule stays neutral.

### Costroid

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

| Cost | Basis | Enforcement |
| --- | --- | --- |
| USD 0.052 | Tokens only, web searches left out | the wrapper stops the process at the cap |

3 web searches are left out of USD 0.052: no row prices them. At list they cost USD 0.03, so the run comes to USD 0.082 with them. The budgets of this check do not count them.

<details>
<summary>This pull request's total</summary>

Across this pull request: USD 0.072 at list (Tokens only, web searches left out), from 2 reports.

</details>

<details>
<summary>Cap, budget, policy, agents, models and catalog</summary>

Cap: USD 0.06 (the wrapper stops the process at the cap). Cost: USD 0.052 at list (Tokens only, web searches left out), USD 0.0083 under the cap.

Run budget: USD 0.06, from `policy.run_budget_usd` in `costroid.yml`. The verdict checks this budget, never the cap.

Over budget, the rule would fail. [The policy page](https://docs.costroid.com/policy) says what lets a budget pass. A change to `costroid.yml` in this pull request applies after the merge, because the verdict reads the base branch's file.

Agents: `claude-code`. Models: `claude-opus-5-5`. 1 row, catalog `0.1.0`, prices read 2026-11-01.

Costroid's own test, not this run: `claude-code` 2.1.316 on Anthropic passed 7 of the 13 days it ran, 2026-11-06 to 2026-11-19 (UTC), and on each day that passed every token class matched Anthropic's usage report count for count. [The accuracy page](https://docs.costroid.com/accuracy) lists every day. Nothing has compared this run with a provider's report.

</details>

<details>
<summary>How USD 0.052 at list (Tokens only, web searches left out) was computed</summary>

| Catalog | Token class | Price id | Unit price | Tokens | Amount |
| --- | --- | --- | --- | --- | --- |
| `0.1.0` | `output` | `anthropic:claude-opus-5-5:global:standard:all:output` | USD 0.0517 per million tokens | 1000000 | USD 0.0517 |
| Total at list (Tokens only, web searches left out) | | | | | USD 0.0517 |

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
  "rows": 1,
  "run_identity": "unverified",
  "figures": [
    {
      "currency": "USD",
      "list_cost": "0.0517",
      "cost_basis": "measured",
      "attribution_grade": "unattributed",
      "enforcement_grade": "wrapper-watchdog",
      "rows": 1,
      "fallback_rows": 0,
      "tokens": {
        "output": "1000000"
      },
      "web_searches_left_out": {
        "count": "3",
        "list_cost": "0.03"
      }
    }
  ],
  "figures_omitted": 0,
  "cap": {
    "currency": "USD",
    "amount": "0.06",
    "enforcement_grade": "wrapper-watchdog",
    "cost": "0.0517",
    "cost_basis": "measured",
    "remainder": "0.0083",
    "overshoot": "0",
    "overshoot_tokens": "0"
  },
  "data": {
    "agents": [
      "claude-code"
    ],
    "models": [
      "claude-opus-5-5"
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
  "lifetime": {
    "figures": [
      {
        "currency": "USD",
        "cost_basis": "measured",
        "list_cost": "0.0717",
        "reports": 2,
        "may_repeat": false
      }
    ],
    "figures_omitted": 0,
    "capped": false,
    "unread": 0
  },
  "agent_stated": null,
  "recorded": null,
  "policy": {
    "conclusion": "neutral",
    "trust": "unverified",
    "pack_sha256": "13e2bda3ea976b4dc61e07ae86316503abbd966cfbb8b7ed838404f8ad5661bf",
    "config_sha256": "cb65bb0fa7b2445bc7a0d1e91cc82daf2867e4a2fa76afb0e30ccc9d71ab8799",
    "config_ref": "1111111111111111111111111111111111111111",
    "config": "found",
    "config_from_base": true,
    "evaluated_at": "2026-11-12T09:00:00Z",
    "warn_only": {
      "active": false,
      "reason": "ended",
      "started": "2026-11-02T09:00:00Z",
      "ends": "2026-11-09T09:00:00Z"
    },
    "results": [
      {
        "rule": "run_budget",
        "outcome": "unproven",
        "reason": "unverified_rows",
        "limit_usd": "0.06",
        "cost_usd": "0.0517"
      },
      {
        "rule": "pr_budget",
        "outcome": "unproven",
        "reason": "unverified_rows",
        "limit_usd": "0.08",
        "cost_usd": "0.0717"
      }
    ],
    "joinable_rows": 0
  }
}
```

</details>
