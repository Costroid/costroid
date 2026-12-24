<!-- costroid:comment -->
**Infrastructure, estimated: USD 164.27 for 2026-12, without network, shop (eu), jobs and 2 more, which have no estimate. The change adds USD 45.85 a month, and the use of 1 resource costs up to 100% more.**

### Costroid

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

1 resource is left out of the estimate.

Another infrastructure estimate: not available for `network` (the plan ended in an error, so it holds nothing to price, as the job log says), or for `shop (eu)` and `jobs` (the prices the plan needs could not be built, as the job log says, and the cache kept none), nor for 2 more.

<details>
<summary>Infrastructure figures</summary>

The estimate states no currency, so USD is the currency the workflow stated. Before the change the estimate was USD 118.42 a month. 1 of 9 resources is unmatched, and no figure here holds its cost.

Left out until the usage file states their quantities:

- In `edge`, `aws_lb.web`, capacity units: `lcu_hours`, at USD 0.0095 per `LCU-Hrs`.

At the same use, the change moves what a unit of it costs, and no figure here holds that:

- In `edge`, `gb_seconds` of `aws_lambda_function.resize` costs 100% more.

2 resources have no fixed monthly charge, and no figure here holds what their use adds. The estimate's log names the usage-file keys that state it.

`costroid infra usage --plan change-set.json` writes a usage file with a line for each value the change set does not hold. [How to make that file](https://docs.costroid.com/infrastructure#estimate-a-cloudformation-sam-or-cdk-stack).

4 quantities come from your bill of November 2026.

4 resources are known and have no charge of their own: 3 are free, and 1 is billed as part of another resource.

<details>
<summary>Infrastructure rows</summary>

| Project | Resource | Service | Period | Amount | Monthly change | Basis |
| --- | --- | --- | --- | --- | --- | --- |
| Not stated | `ce-W4qN7rTzK2pXv8Lc` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 45.85 | Estimated |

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
        "resources_read": 9
      }
    },
    {
      "source": "infrastructure",
      "reason": "prices_not_built",
      "projects": [
        {
          "project": "network",
          "reason": "plan_failed"
        },
        {
          "project": "shop (eu)",
          "reason": "prices_not_built"
        },
        {
          "project": "jobs",
          "reason": "prices_not_built"
        }
      ],
      "projects_omitted": 2
    }
  ],
  "estimates_omitted": 0,
  "left_out": {
    "resources_by_use": 2,
    "parts": [
      {
        "project": "edge",
        "resource": "aws_lb.web",
        "part": "capacity units",
        "usage_key": "lcu_hours",
        "currency": "USD",
        "unit_price": "0.0095",
        "unit": "LCU-Hrs"
      }
    ]
  },
  "price_of_use": {
    "resources": 1,
    "moves": [
      {
        "project": "edge",
        "resource": "aws_lambda_function.resize",
        "type": "aws_lambda_function",
        "count": 1,
        "usage_key": "gb_seconds",
        "price": "moves",
        "percent": "100"
      }
    ]
  },
  "policy": {
    "conclusion": "neutral",
    "trust": "unverified",
    "pack_sha256": "f4c1ead8c3a3aee90df046f4f8b98f5092c0daf02fbd877779383f8635d0c6e0",
    "config_sha256": "09bfcc6a14b83e2192b8673677725c84883ee9cd0c70e45c9ec09daa8f2b2847",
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
    "results": [],
    "joinable_rows": 0
  }
}
```

</details>
