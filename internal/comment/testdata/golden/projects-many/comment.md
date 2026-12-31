<!-- costroid:comment -->
**Not decided, because another estimate is missing: an infrastructure estimate takes USD 12.00 a month off for 2026-12, within the USD 200.00 infrastructure increase limit. The plan ended in an error, so it holds nothing to price, as the job log says.**

### Costroid

Infrastructure, estimated: USD 1971.24 for 2026-12, from `hcp-terraform`.

| Project | Monthly change, and the new monthly cost | Basis |
| --- | --- | --- |
| `app-02` | -USD 90.00, to USD 164.27 | Estimated |
| `app-04` | +USD 40.00, to USD 164.27 | Estimated |
| `app-12` | +USD 12.00, to USD 164.27 | Estimated |
| `app-11` | +USD 11.00, to USD 164.27 | Estimated |
| `app-10` | +USD 10.00, to USD 164.27 | Estimated |
| `app-09` | -USD 9.00, to USD 164.27 | Estimated |
| `app-08` | +USD 8.50, to USD 164.27 | Estimated |
| `app-07` | +USD 7.00, to USD 164.27 | Estimated |
| `app-06` | -USD 6.00, to USD 164.27 | Estimated |
| `app-03` | +USD 3.00, to USD 164.27 | Estimated |
| `broken` | Plan failed |  |
| `zone` | Not planned |  |
| 2 more projects | +USD 1.50, to USD 328.54 | Estimated |

<details>
<summary>Infrastructure figures</summary>

Before the change the estimate was USD 120.00 a month.

| Project | Resource | Service | Period | Amount | Monthly change | Basis |
| --- | --- | --- | --- | --- | --- | --- |
| `app-02` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | -USD 90.00 | Estimated |
| `app-04` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 40.00 | Estimated |
| `app-12` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 12.00 | Estimated |
| `app-11` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 11.00 | Estimated |
| `app-10` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 10.00 | Estimated |
| `app-09` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | -USD 9.00 | Estimated |
| `app-08` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 8.50 | Estimated |
| `app-07` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 7.00 | Estimated |
| `app-06` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | -USD 6.00 | Estimated |
| `app-03` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 3.00 | Estimated |
| `app-01` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 1.00 | Estimated |
| `app-05` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 0.50 | Estimated |

Another infrastructure estimate: not available for `broken` (the plan ended in an error, so it holds nothing to price, as the job log says), or for `zone` (the run had no time left to plan it).

</details>

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

Costroid is the cost check for pull requests. [How the check decides](https://docs.costroid.com/policy)

[Costroid Platform (not open yet)](https://app.costroid.com/?installation=github%3A58120394) · [Export to your FinOps platform or warehouse](https://docs.costroid.com/export)

<details>
<summary>Machine block, copied from check run 16873409921</summary>

```json
{
  "schema": "costroid.result/0.28",
  "check_run_id": 16873409921,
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
    "pack_sha256": "607cf834f754152df00d7fa66bf2e12705255b04c89246a55378d747f45adfe1",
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

</details>
