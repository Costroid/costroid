# Title

Not decided, because another estimate is missing: an infrastructure estimate adds no more than the infrastructure increase limit allows. The plan ended in an error, so it holds nothing to price, as the job log says. Amounts are withheld here.

# Summary

**Not decided, because another estimate is missing: an infrastructure estimate adds no more than the infrastructure increase limit allows. The plan ended in an error, so it holds nothing to price, as the job log says. Amounts are withheld here.**

<details>
<summary>Infrastructure figures</summary>

Infrastructure, estimated, in USD for 2026-12, from `hcp-terraform`.

| Project | Resource | Service | Period |
| --- | --- | --- | --- |
| `app-02` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 |
| `app-04` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 |
| `app-12` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 |
| `app-11` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 |
| `app-10` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 |
| `app-09` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 |
| `app-08` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 |
| `app-07` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 |
| `app-06` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 |
| `app-03` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 |
| `app-01` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 |
| `app-05` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 |

The rows carry their amounts, and so does the check run's machine block.

Another infrastructure estimate: not available for `broken` (the plan ended in an error, so it holds nothing to price, as the job log says), or for `zone` (the run had no time left to plan it).

</details>

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

# Text

```json
{
  "schema": "costroid.result/0.28",
  "conclusion": "neutral",
  "state": "no_rows",
  "reason": "no_agent",
  "agent_error": null,
  "agent_skipped": null,
  "head_sha": "9f2c6e1ab47d03f58c1e7726d0b4a93e5f618c2d",
  "ci_run": null,
  "rows_sha256": null,
  "rows_file_sha256": null,
  "amounts": "shown",
  "rows": 0,
  "run_identity": "unverified",
  "figures": [],
  "figures_omitted": 0,
  "cap": null,
  "data": {
    "agents": [],
    "models": [],
    "models_omitted": 0,
    "catalog_versions": [],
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
      "list_cost": "1971.24",
      "rows": 12
    },
    {
      "source": "infrastructure",
      "reason": "plan_failed",
      "projects": [
        {
          "project": "broken",
          "reason": "plan_failed"
        },
        {
          "project": "zone",
          "reason": "past_most"
        }
      ]
    }
  ],
  "estimates_omitted": 0,
  "policy": {
    "conclusion": "neutral",
    "trust": "unverified",
    "pack_sha256": "13e2bda3ea976b4dc61e07ae86316503abbd966cfbb8b7ed838404f8ad5661bf",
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
        "increase_amount": "-12"
      }
    ],
    "joinable_rows": 0
  }
}
```
