<!-- costroid:comment -->
**Kubernetes: the change moves what the pods of 3 deployments ask for.**

### Costroid

Kubernetes, `production`: the change asks the cluster for 0.5 vCPU more.

Kubernetes, `staging`: the change does not move what the pods ask for, as far as this check could read.

Kubernetes, `review`: the change does not move what the pods ask for, as far as this check could read.

<details>
<summary>What the pods ask for</summary>

**`production`**

| Workload | Pods | One pod, before | One pod, after | All, before | All, after |
| --- | --- | --- | --- | --- | --- |
| Deployment `shop/billing` | 2 | 0.25 vCPU | 0.5 vCPU | 0.5 vCPU | 1 vCPU |

`production` was read without the value of the variable `PODS`, and nothing here shows what it changes. A number of pods can rest on it.

**`staging`**

`staging` was read without the values of an encrypted file, the secret store `vault` and 4 more, and nothing here shows what they change. A number of pods can rest on them.

**`review`**

`review` was read without the value of 1 source, and nothing here shows what it changes. A number of pods can rest on it. The log of the job that rendered the manifests names it.

Where a cluster has nodes of its own, the bill moves when a node is added or removed, and a change that fits in the free room adds nothing. To read what the room is worth, state a node of the cluster under `kubernetes` in `costroid.yml`. EKS Fargate and GKE Autopilot bill what each pod asks for: for that price, state `billed_by: requests` there.

</details>

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

Costroid is the cost check for pull requests. [How the check decides](https://docs.costroid.com/policy)

[Costroid Platform (not open yet)](https://app.costroid.com/?installation=github%3A58120394) · [Export to your FinOps platform or warehouse](https://docs.costroid.com/export)

<details>
<summary>Machine block, copied from check run 16873409921</summary>

```json
{
  "schema": "costroid.result/0.30",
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
        "name": "production",
        "least": {
          "before": {
            "cpu_millis": 500
          },
          "after": {
            "cpu_millis": 1000
          }
        },
        "most": {
          "before": {
            "cpu_millis": 500
          },
          "after": {
            "cpu_millis": 1000
          }
        },
        "workloads": [
          {
            "kind": "Deployment",
            "namespace": "shop",
            "name": "billing",
            "runs": "always",
            "before": {
              "least": 2,
              "most": 2,
              "each": {
                "cpu_millis": 250
              }
            },
            "after": {
              "least": 2,
              "most": 2,
              "each": {
                "cpu_millis": 500
              }
            }
          }
        ],
        "sources_not_read": [
          {
            "type": "variable",
            "name": "PODS"
          }
        ]
      },
      {
        "name": "staging",
        "sources_not_read": [
          {
            "type": "encrypted_file"
          },
          {
            "type": "secret_store",
            "name": "vault"
          }
        ],
        "sources_not_read_omitted": 4
      },
      {
        "name": "review",
        "sources_not_read_omitted": 1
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
