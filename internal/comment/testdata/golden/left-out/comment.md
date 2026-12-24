<!-- costroid:comment -->
**Within limit, by the job's own figures: an infrastructure estimate adds USD 40.00 a month for 2026-12, within the USD 200.00 infrastructure increase limit. Nothing outside the job checked the figures, so the check is neutral.**

The change adds or changes 7 parts that have no price, so the increase leaves them out: in `shop`, `aws_mq_broker.queue`; in `shop`, `aws_db_instance.orders`, storage; in `shop`, `aws_a.a`; in `shop`, `aws_a.b`; in `shop`, `aws_a.c`; and 2 more.

### Costroid

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

Infrastructure, estimated: USD 164.27 for 2026-12, from `hcp-terraform`. The change adds USD 40.00 a month to the estimate. 1 resource and 4 parts are left out of it.

<details>
<summary>Infrastructure figures</summary>

The estimate states no currency, so USD is the currency the workflow stated. Before the change the estimate was USD 118.42 a month. The rest of the difference, USD 5.85 a month, is of parts with a price on one side of the change only, so what the change does to their cost is not known. 1 of 9 resources is unmatched, and no figure here holds its cost. 4 cost components of priced resources are left out, and no figure here holds their cost. The estimate's log names each.

Left out until the usage file states their quantities:

- In `edge`, `aws_lb.web`, capacity units: `lcu_hours`, at USD 0.0095 per `LCU-Hrs`.
- In `shop`, `aws_nat_gateway.out["eu"]`, data processed: `monthly_data_processed_gb`, at USD 0.052 per `GB`.

3 resources have no fixed monthly charge, and no figure here holds what their use adds. The estimate's log names the usage-file keys that state it.

`costroid infra usage --plan plan.json` writes a usage file with a line for each value the plan does not hold.

<details>
<summary>Infrastructure rows</summary>

| Project | Resource | Service | Period | Amount | Monthly change | Basis |
| --- | --- | --- | --- | --- | --- | --- |
| Not stated | `ce-W4qN7rTzK2pXv8Lc` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 40.00 | Estimated |

</details>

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
      "list_cost": "164.27",
      "rows": 1,
      "left_out": {
        "resources": 1,
        "resources_read": 9,
        "parts": 4,
        "one_sided_change": "5.85"
      }
    }
  ],
  "estimates_omitted": 0,
  "left_out": {
    "resources_by_use": 3,
    "parts": [
      {
        "project": "edge",
        "resource": "aws_lb.web",
        "part": "capacity units",
        "usage_key": "lcu_hours",
        "currency": "USD",
        "unit_price": "0.0095",
        "unit": "LCU-Hrs"
      },
      {
        "project": "shop",
        "resource": "aws_nat_gateway.out[\"eu\"]",
        "part": "data processed",
        "usage_key": "monthly_data_processed_gb",
        "currency": "USD",
        "unit_price": "0.052",
        "unit": "GB"
      }
    ],
    "unpriced_changes": [
      {
        "project": "shop",
        "resource": "aws_mq_broker.queue"
      },
      {
        "project": "shop",
        "resource": "aws_db_instance.orders",
        "part": "storage"
      },
      {
        "project": "shop",
        "resource": "aws_a.a"
      },
      {
        "project": "shop",
        "resource": "aws_a.b"
      },
      {
        "project": "shop",
        "resource": "aws_a.c"
      }
    ],
    "unpriced_changes_omitted": 2
  },
  "policy": {
    "conclusion": "neutral",
    "trust": "unverified",
    "pack_sha256": "f4c1ead8c3a3aee90df046f4f8b98f5092c0daf02fbd877779383f8635d0c6e0",
    "config_sha256": "d2b43c86ce84bf1e8587c83d4687a557168228179f6375f56aeb19d49b14982a",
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
        "increase_amount": "40",
        "unpriced_changes": 7
      }
    ],
    "joinable_rows": 0
  }
}
```

</details>
