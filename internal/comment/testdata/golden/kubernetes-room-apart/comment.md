<!-- costroid:comment -->
**Kubernetes, batch: the change asks the cluster for 2 vCPU more and 4 GiB less, room worth USD 74.40 more a month where nodes run out of CPU first and USD 37.20 less where they run out of memory first.**

### Costroid

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

<details>
<summary>What the pods ask for</summary>

| Workload | Pods | One pod, before | One pod, after | All, before | All, after |
| --- | --- | --- | --- | --- | --- |
| Deployment `queue` | 2 | 1 vCPU, 8 GiB | 2 vCPU, 6 GiB | 2 vCPU, 16 GiB | 4 vCPU, 12 GiB |

The room is priced on `m7g.xlarge` in eu-central-1, on demand at list price: 4 vCPU and 16 GiB for USD 148.80 in December 2026. It is no charge of its own, so no total and no limit holds it.

Where a cluster has nodes of its own, the bill moves when a node is added or removed, and a change that fits in the free room adds nothing.

</details>

Costroid is the cost check for pull requests. [How the check decides](https://docs.costroid.com/policy)

[Costroid Platform (not open yet)](https://app.costroid.com/?installation=github%3A58120394) · [Export to your FinOps platform or warehouse](https://docs.costroid.com/export)

<details>
<summary>Machine block, copied from check run 16873409921</summary>

```json
{
  "schema": "costroid.result/0.27",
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
        "name": "batch",
        "least": {
          "before": {
            "cpu_millis": 2000,
            "memory_bytes": 17179869184
          },
          "after": {
            "cpu_millis": 4000,
            "memory_bytes": 12884901888
          }
        },
        "most": {
          "before": {
            "cpu_millis": 2000,
            "memory_bytes": 17179869184
          },
          "after": {
            "cpu_millis": 4000,
            "memory_bytes": 12884901888
          }
        },
        "workloads": [
          {
            "kind": "Deployment",
            "name": "queue",
            "runs": "always",
            "before": {
              "least": 2,
              "most": 2,
              "each": {
                "cpu_millis": 1000,
                "memory_bytes": 8589934592
              }
            },
            "after": {
              "least": 2,
              "most": 2,
              "each": {
                "cpu_millis": 2000,
                "memory_bytes": 6442450944
              }
            }
          }
        ],
        "workloads_unchanged": 2,
        "node": {
          "type": "m7g.xlarge",
          "region": "eu-central-1",
          "cpu_millis": 4000,
          "memory_bytes": 17179869184,
          "cost": "148.80",
          "currency": "USD",
          "month": "2026-12"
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
