<!-- costroid:comment -->
**Kubernetes: the change moves what the pods of 2 deployments ask for. The manifests of 1 more could not be read.**

### Costroid

Kubernetes, `production`: the change asks the cluster for 4.5 vCPU and 9.75 GiB more, and for 6.5 vCPU and 13.75 GiB more when it is scaled out.

Kubernetes, `staging`: the change asks the cluster for 4.5 vCPU and 9.75 GiB less, and for 6.5 vCPU and 13.75 GiB less when it is scaled out.

Kubernetes, `preview`: the manifests of this commit could not be read, as the job log says.

Kubernetes: the change does not move what the pods of `sandbox` ask for.

<details>
<summary>What the pods ask for</summary>

**`production`**

| Workload | Pods | One pod, before | One pod, after | All, before | All, after |
| --- | --- | --- | --- | --- | --- |
| StatefulSet `db` | 1, then 3 | 2 vCPU, 4.375 GiB | 2 vCPU, 4.375 GiB | 2 vCPU, 4.375 GiB | 6 vCPU, 13.125 GiB |
| Deployment `shop` | 2 to 10 | 0.25 vCPU, 512 MiB | 0.5 vCPU, 1 GiB | 0.5 vCPU, 1 GiB to 2.5 vCPU, 5 GiB | 1 vCPU, 2 GiB to 5 vCPU, 10 GiB |

`shop` scales on CPU use as a share of the CPU it asks for. When a pod asks for more, the same load runs fewer pods, and when it asks for less, more pods.

The change also asks for 200 GiB more of volumes. For their price, state the cluster's region under `kubernetes` in `costroid.yml`.

**`staging`**

| Workload | Pods | One pod, before | One pod, after | All, before | All, after |
| --- | --- | --- | --- | --- | --- |
| StatefulSet `db` | 3, then 1 | 2 vCPU, 4.375 GiB | 2 vCPU, 4.375 GiB | 6 vCPU, 13.125 GiB | 2 vCPU, 4.375 GiB |
| Deployment `shop` | 2 to 10 | 0.5 vCPU, 1 GiB | 0.25 vCPU, 512 MiB | 1 vCPU, 2 GiB to 5 vCPU, 10 GiB | 0.5 vCPU, 1 GiB to 2.5 vCPU, 5 GiB |

`db` loses pods and keeps their volumes, which are billed until someone deletes their claims.

`shop` scales on CPU use as a share of the CPU it asks for. When a pod asks for more, the same load runs fewer pods, and when it asks for less, more pods.

Where a cluster has nodes of its own, the bill moves when a node is added or removed, and a change that fits in the free room adds nothing. To read what the room is worth, state a node of the cluster under `kubernetes` in `costroid.yml`. EKS Fargate and GKE Autopilot bill what each pod asks for: for that price, state `billed_by: requests` there.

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
      },
      {
        "name": "staging",
        "least": {
          "before": {
            "cpu_millis": 7000,
            "memory_bytes": 16240345088
          },
          "after": {
            "cpu_millis": 2500,
            "memory_bytes": 5771362304
          }
        },
        "most": {
          "before": {
            "cpu_millis": 11000,
            "memory_bytes": 24830279680
          },
          "after": {
            "cpu_millis": 4500,
            "memory_bytes": 10066329600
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
              "least": 3,
              "most": 3,
              "each": {
                "cpu_millis": 2000,
                "memory_bytes": 4697620480
              }
            },
            "after": {
              "least": 1,
              "most": 1,
              "each": {
                "cpu_millis": 2000,
                "memory_bytes": 4697620480
              }
            },
            "notes": [
              "keeps_volumes"
            ]
          },
          {
            "kind": "Deployment",
            "name": "shop",
            "runs": "always",
            "before": {
              "least": 2,
              "most": 10,
              "each": {
                "cpu_millis": 500,
                "memory_bytes": 1073741824
              }
            },
            "after": {
              "least": 2,
              "most": 10,
              "each": {
                "cpu_millis": 250,
                "memory_bytes": 536870912
              }
            },
            "notes": [
              "scales_on_cpu"
            ]
          }
        ],
        "workloads_unchanged": 1,
        "volume_bytes": {
          "before": 322122547200,
          "after": 322122547200
        }
      },
      {
        "name": "sandbox",
        "least": {
          "before": {
            "cpu_millis": 7000,
            "memory_bytes": 16240345088
          },
          "after": {
            "cpu_millis": 7000,
            "memory_bytes": 16240345088
          }
        },
        "most": {
          "before": {
            "cpu_millis": 11000,
            "memory_bytes": 24830279680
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
        "workloads_unchanged": 3,
        "volume_bytes": {
          "before": 322122547200,
          "after": 322122547200
        }
      },
      {
        "name": "preview",
        "unread": true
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
