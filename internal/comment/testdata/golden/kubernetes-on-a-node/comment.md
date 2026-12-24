<!-- costroid:comment -->
**Kubernetes: the change asks the cluster for 4.5 vCPU and 9.75 GiB more, room worth USD 90.68 to USD 167.40 a month. When it is scaled out, it asks for 6.5 vCPU and 13.75 GiB more, room worth USD 127.88 to USD 241.80 a month.**

### Costroid

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

<details>
<summary>What the pods ask for</summary>

| Workload | Pods | One pod, before | One pod, after | All, before | All, after |
| --- | --- | --- | --- | --- | --- |
| StatefulSet `db` | 1, then 3 | 2 vCPU, 4.375 GiB | 2 vCPU, 4.375 GiB | 2 vCPU, 4.375 GiB | 6 vCPU, 13.125 GiB |
| Deployment `shop` | 2 to 10 | 0.25 vCPU, 512 MiB | 0.5 vCPU, 1 GiB | 0.5 vCPU, 1 GiB to 2.5 vCPU, 5 GiB | 1 vCPU, 2 GiB to 5 vCPU, 10 GiB |

`shop` scales on CPU use as a share of the CPU it asks for. When a pod asks for more, the same load runs fewer pods, and when it asks for less, more pods.

The change also asks for 200 GiB more of volumes. For their price, state the cluster's region under `kubernetes` in `costroid.yml`.

The room is priced on `m7g.xlarge` in eu-central-1, on demand at list price: 4 vCPU and 16 GiB for USD 148.80 in December 2026. The room is worth USD 167.40 where nodes run out of CPU first, and USD 90.68 where they run out of memory first. It is no charge of its own, so no total and no limit holds it.

Where a cluster has nodes of its own, the bill moves when a node is added or removed, and a change that fits in the free room adds nothing.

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
  "kubernetes": {
    "deployments": [
      {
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
        "node": {
          "type": "m7g.xlarge",
          "region": "eu-central-1",
          "cpu_millis": 4000,
          "memory_bytes": 17179869184,
          "cost": "148.80",
          "currency": "USD",
          "month": "2026-12"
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
