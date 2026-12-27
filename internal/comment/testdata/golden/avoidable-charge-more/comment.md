<!-- costroid:comment -->
**Infrastructure, estimated: the change adds USD 45.85 a month, to USD 164.27 for 2026-12. No infrastructure limit is set, so this estimate asks nothing of you.**

### Costroid

1 resource is left out of the estimate.

<details>
<summary>2 ways to pay less</summary>

Data to DynamoDB through `aws_nat_gateway.main` costs USD 0.052 a GB at list price. This plan has no gateway endpoint for DynamoDB in its VPC. Adding one is free, and the data then no longer passes the NAT gateway ([page](https://docs.aws.amazon.com/vpc/latest/privatelink/vpc-endpoints-ddb.html)). Check first: a policy that lets a caller in by its public IP address.

Data to S3 through `aws_nat_gateway.main` costs USD 0.052 a GB at list price. This plan has no gateway endpoint for S3 in its VPC. Adding one is free, and the data then no longer passes the NAT gateway ([page](https://docs.aws.amazon.com/vpc/latest/privatelink/vpc-endpoints-s3.html)). Check first: a bucket policy that lets a caller in by its public IP address. The machine block counts 2 more like this.

</details>

<details>
<summary>Infrastructure figures</summary>

The estimate states no currency, so USD is the currency the workflow stated. Before the change the estimate was USD 118.42 a month. 1 of 9 resources is unmatched, and no figure here holds its cost.

| Resource | Service | Period | Amount | Monthly change | Basis |
| --- | --- | --- | --- | --- | --- |
| `ce-W4qN7rTzK2pXv8Lc` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 45.85 | Estimated |

</details>

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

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
    }
  ],
  "estimates_omitted": 0,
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
  },
  "avoidable_charges": {
    "entries": [
      {
        "address": "aws_nat_gateway.main",
        "instances": 1,
        "rule": "nat_gateway_data_to_dynamodb",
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
              "to": "com.amazonaws.eu-central-1.dynamodb"
            },
            {
              "path": "vpc_endpoint_type",
              "to": "Gateway"
            }
          ]
        },
        "page": "https://docs.aws.amazon.com/vpc/latest/privatelink/vpc-endpoints-ddb.html",
        "page_read": "2026-12-13",
        "check": [
          "source_ip_policy"
        ]
      },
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
      },
      {
        "address": "aws_nat_gateway.zone",
        "instances": 1,
        "rule": "nat_gateway_data_to_dynamodb",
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
              "to": "com.amazonaws.eu-central-1.dynamodb"
            },
            {
              "path": "vpc_endpoint_type",
              "to": "Gateway"
            }
          ]
        },
        "page": "https://docs.aws.amazon.com/vpc/latest/privatelink/vpc-endpoints-ddb.html",
        "page_read": "2026-12-13",
        "check": [
          "source_ip_policy"
        ]
      },
      {
        "address": "aws_nat_gateway.zone",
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
