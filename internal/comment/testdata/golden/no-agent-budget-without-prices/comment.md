<!-- costroid:comment -->
**Not over budget in what has a price, by the job's own figures: an infrastructure estimate is USD 164.27 for 2026-12, against the USD 200.00 infrastructure budget. 7 parts of the plan have no price, and 2 of them had one before the change.**

The infrastructure budget is judged without 7 parts of the plan that have no price. 2 of them had one before the change: `aws_db_instance.orders`; and `aws_msk_cluster.events`. The rest had none: `azurerm_frontdoor.edge`; `aws_lb.api`, capacity units; `aws_instance.a`, root volume; and 2 more.

### Costroid

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

Infrastructure, estimated: USD 164.27 for 2026-12, from `infrastructure`. The change adds USD 45.85 a month to the estimate.

<details>
<summary>Infrastructure figures</summary>

The estimate states no currency, so USD is the currency the workflow stated. Before the change the estimate was USD 118.42 a month. Rows by quality: complete 1.

<details>
<summary>Infrastructure rows</summary>

| Resource | Service | Period | Amount | Monthly change | Basis |
| --- | --- | --- | --- | --- | --- |
| `ce-W4qN7rTzK2pXv8Lc` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 45.85 | Estimated |

</details>

</details>

Costroid is the cost check for pull requests. [How the check decides](https://docs.costroid.com/policy)

[Costroid Platform (not open yet)](https://app.costroid.com/?installation=github%3A58120394) · [Export to your FinOps platform or warehouse](https://docs.costroid.com/export)

<details>
<summary>Machine block, copied from check run 16873409921</summary>

```json
{
  "schema": "costroid.result/0.32",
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
      "source": "infrastructure",
      "currency": "USD",
      "charge_period_start": "2026-12-01T00:00:00Z",
      "charge_period_end": "2027-01-01T00:00:00Z",
      "cost_basis": "estimate",
      "list_cost": "164.27",
      "rows": 1
    }
  ],
  "estimates_omitted": 0,
  "left_out": {
    "no_price": {
      "parts": 7,
      "resources": 3,
      "had_price": 2,
      "named": [
        {
          "resource": "aws_db_instance.orders",
          "had_price": true
        },
        {
          "resource": "aws_msk_cluster.events",
          "had_price": true
        },
        {
          "resource": "azurerm_frontdoor.edge"
        },
        {
          "resource": "aws_lb.api",
          "part": "capacity units"
        },
        {
          "resource": "aws_instance.a",
          "part": "root volume"
        }
      ]
    }
  },
  "policy": {
    "conclusion": "neutral",
    "trust": "unverified",
    "pack_sha256": "f4c1ead8c3a3aee90df046f4f8b98f5092c0daf02fbd877779383f8635d0c6e0",
    "config_sha256": "9a5328bd4a6fa7da746a9714ab6d0195e4f4eddfcf98a7de53ce36a448c060b1",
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
        "rule": "infrastructure_budget",
        "outcome": "unproven",
        "reason": "unverified_rows",
        "limit_amount": "200",
        "limit_currency": "USD"
      }
    ],
    "joinable_rows": 0
  }
}
```

</details>
