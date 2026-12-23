<!-- costroid:comment -->
**Within limit, by the job's own figures: an infrastructure estimate adds USD 7.00 a month for 2026-12, within the USD 200.00 infrastructure increase limit. Nothing outside the job checked the figures, so the check is neutral.**

### Costroid

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

Infrastructure, estimated: USD 328.54 for 2026-12, from `hcp-terraform`. The change adds USD 7.00 a month to the estimate.

In `live/shop staging`, `module.db.aws_db_instance.billing` is named by the opportunity `Idle databases (USD)` on Costroid Platform.

In `network`, `module.db.aws_db_instance.billing` is named by the opportunity `Idle databases (USD)` on Costroid Platform.

This change ends Extended Support on `module.db.aws_db_instance.orders` in `live/shop staging` and `module.db.aws_db_instance.orders` in `network`, which the opportunity `AWS RDS Extended Support (USD)` names. Costroid Platform measures the saving after the merge, once [`costroid merged`](https://docs.costroid.com/export#the-opportunities-a-pull-request-names) has sent it.

<details>
<summary>Infrastructure figures</summary>

Before the change the estimate was USD 20.00 a month.

<details>
<summary>Infrastructure rows</summary>

| Project | Resource | Service | Period | Amount | Monthly change | Basis |
| --- | --- | --- | --- | --- | --- | --- |
| `live/shop staging` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 5.00 | Estimated |
| `network` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 2.00 | Estimated |

</details>

</details>

Costroid is the cost check for pull requests. [How the check decides](https://docs.costroid.com/policy)

[Costroid Platform (not open yet)](https://app.costroid.com/?installation=github%3A58120394) · [Export to your FinOps platform or warehouse](https://docs.costroid.com/export)

<details>
<summary>Machine block, copied from check run 16873409921</summary>

```json
{
  "schema": "costroid.result/0.21",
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
      "list_cost": "328.54",
      "rows": 2
    }
  ],
  "estimates_omitted": 0,
  "policy": {
    "conclusion": "neutral",
    "trust": "unverified",
    "pack_sha256": "f4c1ead8c3a3aee90df046f4f8b98f5092c0daf02fbd877779383f8635d0c6e0",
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
        "increase_amount": "7"
      }
    ],
    "joinable_rows": 0
  },
  "opportunities": {
    "read_at": "2026-12-21T20:40:11Z",
    "entries": [
      {
        "project": "live/shop staging",
        "address": "module.db.aws_db_instance.billing",
        "opportunity_id": "b7d10c52-6e3a-4f98-8c41-0a92e5d73f16",
        "name": "Idle databases (USD)",
        "pattern": "Idle databases",
        "state": "named"
      },
      {
        "project": "network",
        "address": "module.db.aws_db_instance.billing",
        "opportunity_id": "b7d10c52-6e3a-4f98-8c41-0a92e5d73f16",
        "name": "Idle databases (USD)",
        "pattern": "Idle databases",
        "state": "named"
      },
      {
        "project": "live/shop staging",
        "address": "module.db.aws_db_instance.orders",
        "opportunity_id": "3f6c2a8e-91d4-4b0f-a2e7-5c18d9b04e61",
        "name": "AWS RDS Extended Support (USD)",
        "pattern": "AWS RDS Extended Support",
        "state": "acts"
      },
      {
        "project": "network",
        "address": "module.db.aws_db_instance.orders",
        "opportunity_id": "3f6c2a8e-91d4-4b0f-a2e7-5c18d9b04e61",
        "name": "AWS RDS Extended Support (USD)",
        "pattern": "AWS RDS Extended Support",
        "state": "acts"
      }
    ],
    "entries_omitted": 0,
    "plan_disagrees": 0,
    "resources": {
      "asked": 4,
      "no_bill_id": 0,
      "no_rule": 4,
      "past_bound": 0,
      "unchanged": 22
    }
  }
}
```

</details>

<!-- costroid:opportunities 9f2c6e1ab47d03f58c1e7726d0b4a93e5f618c2d 3f6c2a8e-91d4-4b0f-a2e7-5c18d9b04e61 -->
