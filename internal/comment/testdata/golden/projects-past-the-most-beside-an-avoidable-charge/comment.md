<!-- costroid:comment -->
**Not decided, because another estimate is missing: an infrastructure estimate adds USD 7.00 a month for 2026-12, within the USD 200.00 infrastructure increase limit. The change reaches more plans than one run makes.**

### Costroid

Infrastructure, estimated: USD 328.54 for 2026-12, from `hcp-terraform`.

| Project | Monthly change, and the new monthly cost | Basis |
| --- | --- | --- |
| `web prod` | +USD 5.00, to USD 164.27 | Estimated |
| `app prod` | +USD 2.00, to USD 164.27 | Estimated |
| `app dev` | Not planned |  |
| `data dev` | Not planned |  |
| `dns dev` | Not planned |  |
| `edge dev` | Not planned |  |
| `jobs dev` | Not planned |  |
| `log dev` | Not planned |  |
| `web dev` | Not planned |  |

<details>
<summary>1 way to pay less</summary>

Data to S3 through `aws_nat_gateway.main` costs USD 0.052 a GB at list price. This plan has no gateway endpoint for S3 in its VPC. Adding one is free, and the data then no longer passes the NAT gateway ([page](https://docs.aws.amazon.com/vpc/latest/privatelink/vpc-endpoints-s3.html)). Check first: a bucket policy that lets a caller in by its public IP address.

</details>

<details>
<summary>Infrastructure figures</summary>

Before the change the estimate was USD 20.00 a month.

| Project | Resource | Service | Period | Amount | Monthly change | Basis |
| --- | --- | --- | --- | --- | --- | --- |
| `web prod` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 5.00 | Estimated |
| `app prod` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 2.00 | Estimated |

Another infrastructure estimate: not available for `app dev`, `data dev`, `dns dev`, `edge dev`, `jobs dev`, `log dev` and `web dev` (the change reaches more plans than one run makes).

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
      "list_cost": "328.54",
      "rows": 2
    },
    {
      "source": "infrastructure",
      "reason": "past_most",
      "projects": [
        {
          "project": "app dev",
          "reason": "past_most"
        },
        {
          "project": "data dev",
          "reason": "past_most"
        },
        {
          "project": "dns dev",
          "reason": "past_most"
        },
        {
          "project": "edge dev",
          "reason": "past_most"
        },
        {
          "project": "jobs dev",
          "reason": "past_most"
        }
      ],
      "projects_omitted": 2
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
        "increase_amount": "7"
      }
    ],
    "joinable_rows": 0
  },
  "avoidable_charges": {
    "entries": [
      {
        "address": "aws_nat_gateway.main",
        "instances": 1,
        "rule": "nat_gateway_data_to_s3",
        "already_runs": false,
        "charge": {
          "currency": "USD",
          "pricing_unit": "GB",
          "list_unit_price": "0.052",
          "price_bundle": "4f1c09d27ab3e865@sha256:c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2c3a1f0e2"
        },
        "add": {
          "type": "aws_vpc_endpoint",
          "settings": [
            {
              "path": "service_name",
              "to": "com.amazonaws.eu-central-1.s3"
            },
            {
              "path": "vpc_endpoint_type",
              "to": "Gateway"
            }
          ]
        },
        "page": "https://docs.aws.amazon.com/vpc/latest/privatelink/vpc-endpoints-s3.html",
        "page_read": "2026-12-20",
        "check": [
          "source_ip_policy"
        ]
      }
    ],
    "entries_omitted": 0
  }
}
```

</details>
