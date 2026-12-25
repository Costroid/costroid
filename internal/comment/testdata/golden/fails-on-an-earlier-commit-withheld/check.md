# Title

Failed by an infrastructure limit on an earlier commit: this commit has no infrastructure estimate. This run was priced at list (List-equivalent, not billed). Run the plan on this commit, or approve it. Amounts are withheld here.

# Summary

**Failed by an infrastructure limit on an earlier commit: this commit has no infrastructure estimate. This run was priced at list (List-equivalent, not billed). Run the plan on this commit, or approve it. Amounts are withheld here.**

[The last infrastructure estimate](https://github.com/example/widgets/runs/88001) of this pull request, on commit `4444444`, failed on the infrastructure increase limit, estimated in USD for 2026-12. This commit has no infrastructure estimate, and a push by an agent that a comment or a review started does not clear the failure. Run the plan on this commit, or have a reviewer approve it.

Unchecked: the agent's own job wrote these figures, and nothing outside it checked them.

Run budget: the run is within the budget, by the job's own figures, so this rule stays neutral. Infrastructure increase: the rows hold no infrastructure estimate, so the rule did not run.

[The approval page](https://docs.costroid.com/approval) says how a reviewer approves a failed check.

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

| Basis | Enforcement |
| --- | --- |
| List-equivalent, not billed | client-side estimate, can pass the cap |

Amounts are off on this public repository (`comment.show_cost: false`). The rows and the check run's machine block carry them.

<details>
<summary>Policy, agents, models and catalog</summary>

A change to `costroid.yml` in this pull request applies after the merge, because the verdict reads the base branch's file.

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
  "schema": "costroid.result/0.26",
  "conclusion": "failure",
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
  "earlier": {
    "failed_check_run_id": 88001,
    "failed_head_sha": "4444444444444444444444444444444444444444"
  },
  "policy": {
    "conclusion": "failure",
    "trust": "unverified",
    "pack_sha256": "f4c1ead8c3a3aee90df046f4f8b98f5092c0daf02fbd877779383f8635d0c6e0",
    "config_sha256": "15b2b46a9535fec0e351b3248402043c8b861ce1a55ac357155e6f3aebf07860",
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
        "limit_usd": "5",
        "cost_usd": "0.001619725"
      },
      {
        "rule": "infrastructure_increase",
        "outcome": "unproven",
        "reason": "no_estimate",
        "limit_amount": "40",
        "limit_currency": "USD"
      }
    ],
    "joinable_rows": 0
  }
}
```
