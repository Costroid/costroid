<!-- costroid:comment -->
**Over budget: this run cost USD 0.082 at list (Measured), over the USD 0.06 run budget. This run's 3 web searches, which cost USD 0.03 at list, took it over.**

Unchecked: the agent's own job wrote these figures, and nothing outside it checked them.

Pull request budget: USD 0.10 at list (Measured) over this pull request's runs is over the USD 0.08 budget. This run's web searches took it over.

[The approval page](https://docs.costroid.com/approval) says how a reviewer approves a failed check.

### Costroid

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

| Cost | Basis | Enforcement |
| --- | --- | --- |
| USD 0.082 | Measured | the wrapper stops the process at the cap |

Cap: USD 0.06 (the wrapper stops the process at the cap). Cost: USD 0.082 at list (Measured), USD 0.022 and 1000000 tokens over the cap. This run's web searches took it over. If the cap stopped the agent before its work was done, its job log says so.

<details>
<summary>1 way to pay less</summary>

Data to S3 through `aws_nat_gateway.main` costs USD 0.052 a GB at list price. This plan has no gateway endpoint for S3 in its VPC. Adding one is free, and the data then no longer passes the NAT gateway ([page](https://docs.aws.amazon.com/vpc/latest/privatelink/vpc-endpoints-s3.html)). Check first: a bucket policy that lets a caller in by its public IP address.

</details>

<details>
<summary>This pull request's total</summary>

Across this pull request: USD 0.10 at list (Measured), from 2 reports.

</details>

<details>
<summary>Budget, policy, web searches, agents, models and catalog</summary>

Run budget: USD 0.06, from `policy.run_budget_usd` in `costroid.yml`. The verdict checks this budget, never the cap.

A change to `costroid.yml` in this pull request applies after the merge, because the verdict reads the base branch's file.

3 web searches are USD 0.03 of USD 0.082 at list (Measured).

Agents: `claude-code`. Models: `claude-opus-5-5`. 2 rows, catalog `0.1.0`, prices read 2026-11-01.

Costroid's own test, not this run: `claude-code` 2.1.316 on Anthropic passed 7 of the 13 days it ran, 2026-11-06 to 2026-11-19 (UTC), and on each day that passed every token class matched Anthropic's usage report count for count. [The accuracy page](https://docs.costroid.com/accuracy) lists every day. Nothing has compared this run with a provider's report.

</details>

<details>
<summary>How USD 0.082 at list (Measured) was computed</summary>

| Catalog | Token class | Price id | Unit price | Tokens | Amount |
| --- | --- | --- | --- | --- | --- |
| `0.1.0` | `output` | `anthropic:claude-opus-5-5:global:standard:all:output` | USD 0.0517 per million tokens | 1000000 | USD 0.0517 |
| `0.1.0` | `web_search` | `anthropic:fee:web-search` | USD 10.00 per 1000 searches | 3 searches | USD 0.03 |
| Total at list (Measured) | | | | | USD 0.0817 |

</details>

Costroid is the cost check for pull requests. [How the check decides](https://docs.costroid.com/policy)

[Costroid Platform (not open yet)](https://app.costroid.com/?installation=github%3A58120394) · [Export to your FinOps platform or warehouse](https://docs.costroid.com/export)

<details>
<summary>Machine block, copied from check run 16873409921</summary>

```json
{
  "schema": "costroid.result/0.23",
  "check_run_id": 16873409921,
  "conclusion": "failure",
  "state": "reported",
  "agent_error": null,
  "agent_skipped": null,
  "head_sha": "9f2c6e1ab47d03f58c1e7726d0b4a93e5f618c2d",
  "ci_run": null,
  "rows_sha256": null,
  "rows_file_sha256": null,
  "amounts": "shown",
  "rows": 2,
  "run_identity": "unverified",
  "figures": [
    {
      "currency": "USD",
      "list_cost": "0.0817",
      "cost_basis": "measured",
      "attribution_grade": "unattributed",
      "enforcement_grade": "wrapper-watchdog",
      "rows": 2,
      "fallback_rows": 0,
      "tokens": {
        "output": "1000000"
      },
      "web_searches": {
        "count": "3",
        "list_cost": "0.03"
      }
    }
  ],
  "figures_omitted": 0,
  "cap": {
    "currency": "USD",
    "amount": "0.06",
    "enforcement_grade": "wrapper-watchdog",
    "cost": "0.0817",
    "cost_basis": "measured",
    "remainder": "0",
    "overshoot": "0.0217",
    "overshoot_tokens": "1000000"
  },
  "data": {
    "agents": [
      "claude-code"
    ],
    "models": [
      "claude-opus-5-5"
    ],
    "models_omitted": 0,
    "catalog_versions": [
      "0.1.0"
    ],
    "fallback_models": [],
    "fallback_models_omitted": 0,
    "fallback_price_ids": [],
    "fallback_price_ids_omitted": 0
  },
  "lifetime": {
    "figures": [
      {
        "currency": "USD",
        "cost_basis": "measured",
        "list_cost": "0.1017",
        "reports": 2,
        "may_repeat": false
      }
    ],
    "figures_omitted": 0,
    "capped": false,
    "unread": 0
  },
  "agent_stated": null,
  "recorded": null,
  "policy": {
    "conclusion": "failure",
    "trust": "unverified",
    "pack_sha256": "13e2bda3ea976b4dc61e07ae86316503abbd966cfbb8b7ed838404f8ad5661bf",
    "config_sha256": "cb65bb0fa7b2445bc7a0d1e91cc82daf2867e4a2fa76afb0e30ccc9d71ab8799",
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
        "outcome": "fail",
        "reason": "over_limit",
        "limit_usd": "0.06",
        "cost_usd": "0.0817"
      },
      {
        "rule": "pr_budget",
        "outcome": "fail",
        "reason": "over_limit",
        "limit_usd": "0.08",
        "cost_usd": "0.1017"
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
