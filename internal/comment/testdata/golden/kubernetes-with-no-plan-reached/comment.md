<!-- costroid:comment -->
**Infrastructure, estimated: the change adds USD 45.85 a month, to USD 164.27 for 2026-12. No infrastructure limit is set, so this estimate asks nothing of you.**

### Costroid

1 resource is left out of the estimate.

Kubernetes, `production`: the change asks the cluster for 4.5 vCPU and 9.75 GiB more, and for 6.5 vCPU and 13.75 GiB more when it is scaled out.

<details>
<summary>Infrastructure figures</summary>

The estimate states no currency, so USD is the currency the workflow stated. Before the change the estimate was USD 118.42 a month. 1 of 9 resources is unmatched, and no figure here holds its cost.

This month leaves out the 13 Terraform plans that the pull request does not change.

| Resource | Service | Period | Amount | Monthly change | Basis |
| --- | --- | --- | --- | --- | --- |
| `ce-W4qN7rTzK2pXv8Lc` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 45.85 | Estimated |

</details>

<details>
<summary>What the pods ask for</summary>

| Workload | Pods | One pod, before | One pod, after | All, before | All, after |
| --- | --- | --- | --- | --- | --- |
| StatefulSet `db` | 1, then 3 | 2 vCPU, 4.375 GiB | 2 vCPU, 4.375 GiB | 2 vCPU, 4.375 GiB | 6 vCPU, 13.125 GiB |
| Deployment `shop` | 2 to 10 | 0.25 vCPU, 512 MiB | 0.5 vCPU, 1 GiB | 0.5 vCPU, 1 GiB to 2.5 vCPU, 5 GiB | 1 vCPU, 2 GiB to 5 vCPU, 10 GiB |

`shop` scales on CPU use as a share of the CPU it asks for. When a pod asks for more, the same load runs fewer pods, and when it asks for less, more pods.

The change also asks for 200 GiB more of volumes. For their price, state the cluster's region under `kubernetes` in `costroid.yml`.

Where a cluster has nodes of its own, the bill moves when a node is added or removed, and a change that fits in the free room adds nothing. To read what the room is worth, state a node of the cluster under `kubernetes` in `costroid.yml`. EKS Fargate and GKE Autopilot bill what each pod asks for: for that price, state `billed_by: requests` there.

</details>

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

Costroid is the cost check for pull requests. [How the check decides](https://docs.costroid.com/policy)

[Costroid Platform (not open yet)](https://app.costroid.com/?installation=github%3A58120394) · [Export to your FinOps platform or warehouse](https://docs.costroid.com/export)

<details>
<summary>Machine block, copied from check run 16873409921</summary>

```json
{
  "schema": "costroid.result/0.31",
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
  "left_out": {
    "unchanged": {
      "plans": 13
    }
  },
  "kubernetes": {
    "deployments": [
      {
        "name": "production",
        "least": {
          "before": {
            "cpu_millis": 2500,
            "memory_bytes": 5771362304
          },
          "after": {
            "cpu_millis": 7000,
            "memory_bytes": 16240345088
          }
        },
        "most": {
          "before": {
            "cpu_millis": 4500,
            "memory_bytes": 10066329600
          },
          "after": {
            "cpu_millis": 11000,
            "memory_bytes": 24830279680
          }
        },
        "each_node": {
          "before": {
            "cpu_millis": 50,
            "memory_bytes": 104857600
          },
          "after": {
            "cpu_millis": 50,
            "memory_bytes": 104857600
          }
        },
        "workloads": [
          {
            "kind": "StatefulSet",
            "name": "db",
            "runs": "always",
            "before": {
              "least": 1,
              "most": 1,
              "each": {
                "cpu_millis": 2000,
                "memory_bytes": 4697620480
              }
            },
            "after": {
              "least": 3,
              "most": 3,
              "each": {
                "cpu_millis": 2000,
                "memory_bytes": 4697620480
              }
            }
          },
          {
            "kind": "Deployment",
            "name": "shop",
            "runs": "always",
            "before": {
              "least": 2,
              "most": 10,
              "each": {
                "cpu_millis": 250,
                "memory_bytes": 536870912
              }
            },
            "after": {
              "least": 2,
              "most": 10,
              "each": {
                "cpu_millis": 500,
                "memory_bytes": 1073741824
              }
            },
            "notes": [
              "scales_on_cpu"
            ]
          }
        ],
        "workloads_unchanged": 1,
        "volume_bytes": {
          "before": 107374182400,
          "after": 322122547200
        },
        "not_priced": {
          "of": "all",
          "config_key": "region"
        }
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
