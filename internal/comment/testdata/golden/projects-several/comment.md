<!-- costroid:comment -->
**Within limit, by the job's own figures: an infrastructure estimate adds USD 7.00 a month for 2026-12, within the USD 200.00 infrastructure increase limit. Nothing outside the job checked the figures, so the check is neutral.**

The change adds or changes 2 parts that have no price, so the increase leaves them out: in `network`, `aws_instance.web`, root volume; and in `live/shop staging`, `aws_instance.web`.

### Costroid

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

Infrastructure, estimated: USD 328.54 for 2026-12, from `hcp-terraform`. The change adds USD 7.00 a month to the estimate.

In `live/shop staging`, the instances made from `aws_launch_template.web` would together cost USD 12.40 a month less at list price with `instance_type` set to `m5.large`. The newer type has the same vCPUs and at least the memory ([page](https://docs.aws.amazon.com/ec2/latest/instancetypes/pg.html)). Check first: the image needs the NVMe and ENA drivers.

In `network`, the instances made from `aws_launch_template.web` would together cost USD 12.40 a month less at list price with `instance_type` set to `m5.large`. The newer type has the same vCPUs and at least the memory ([page](https://docs.aws.amazon.com/ec2/latest/instancetypes/pg.html)). Check first: the image needs the NVMe and ENA drivers.

<details>
<summary>Infrastructure figures</summary>

Before the change the estimate was USD 20.00 a month.

Left out until the usage file states their quantities:

- In `network`, `aws_nat_gateway.main`, data processed: `data_processed_gb`, at USD 0.052 per `GB`.
- In `live/shop staging`, `aws_nat_gateway.main`, data processed: `data_processed_gb`, at USD 0.052 per `GB`.

`costroid infra usage --plan plan.json` writes a usage file with a line for each value the plan does not hold.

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
      "list_cost": "328.54",
      "rows": 2
    }
  ],
  "estimates_omitted": 0,
  "left_out": {
    "parts": [
      {
        "project": "network",
        "resource": "aws_nat_gateway.main",
        "part": "data processed",
        "usage_key": "data_processed_gb",
        "currency": "USD",
        "unit_price": "0.052",
        "unit": "GB"
      },
      {
        "project": "live/shop staging",
        "resource": "aws_nat_gateway.main",
        "part": "data processed",
        "usage_key": "data_processed_gb",
        "currency": "USD",
        "unit_price": "0.052",
        "unit": "GB"
      }
    ],
    "unpriced_changes": [
      {
        "project": "network",
        "resource": "aws_instance.web",
        "part": "root volume"
      },
      {
        "project": "live/shop staging",
        "resource": "aws_instance.web"
      }
    ]
  },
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
        "increase_amount": "7",
        "unpriced_changes": 2
      }
    ],
    "joinable_rows": 0
  },
  "cheaper_settings": {
    "entries": [
      {
        "project": "live/shop staging",
        "address": "aws_launch_template.web",
        "instances": 1,
        "rule": "launch_template_previous_generation",
        "already_runs": false,
        "settings": [
          {
            "path": "instance_type",
            "from": "m4.large",
            "to": "m5.large"
          }
        ],
        "page": "https://docs.aws.amazon.com/ec2/latest/instancetypes/pg.html",
        "page_read": "2026-12-21",
        "check": [
          "image_drivers"
        ],
        "until": null,
        "change": {
          "currency": "USD",
          "charge_period_start": "2026-12-01T00:00:00Z",
          "charge_period_end": "2027-01-01T00:00:00Z",
          "cost_basis": "estimate",
          "list_cost_decrease": "12.4",
          "quality": "complete",
          "price_bundle": "4f1c09d27ab3e865@sha256:c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2"
        }
      },
      {
        "project": "network",
        "address": "aws_launch_template.web",
        "instances": 1,
        "rule": "launch_template_previous_generation",
        "already_runs": false,
        "settings": [
          {
            "path": "instance_type",
            "from": "m4.large",
            "to": "m5.large"
          }
        ],
        "page": "https://docs.aws.amazon.com/ec2/latest/instancetypes/pg.html",
        "page_read": "2026-12-21",
        "check": [
          "image_drivers"
        ],
        "until": null,
        "change": {
          "currency": "USD",
          "charge_period_start": "2026-12-01T00:00:00Z",
          "charge_period_end": "2027-01-01T00:00:00Z",
          "cost_basis": "estimate",
          "list_cost_decrease": "12.4",
          "quality": "complete",
          "price_bundle": "4f1c09d27ab3e865@sha256:c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2"
        }
      }
    ],
    "entries_omitted": 0,
    "not_offered": {
      "condition_unknown": 0,
      "turned_off": 0
    }
  }
}
```

</details>
