<!-- costroid:comment -->
**Within budget, by the job's own figures: this run cost USD 0.0016 at list (List-equivalent, not billed) of the USD 5.00 run budget. Nothing outside the job checked the figures, so the check is neutral.**

### Costroid

Infrastructure, estimated: USD 164.27 for 2026-12, as [an earlier report](https://github.com/example/widgets/runs/88001) on the same commit states it.

Kubernetes, `production`: the change asks the cluster for 4.5 vCPU and 9.75 GiB more, and for 6.5 vCPU and 13.75 GiB more when it is scaled out.

Kubernetes, `staging`: the change asks the cluster for 4.5 vCPU and 9.75 GiB more, and for 6.5 vCPU and 13.75 GiB more when it is scaled out.

That is what [an earlier report](https://github.com/example/widgets/runs/88001) on the same commit says of Kubernetes.

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

| Cost | Basis | Enforcement |
| --- | --- | --- |
| USD 0.0016 | List-equivalent, not billed | client-side estimate, can pass the cap |

<details>
<summary>What the pods ask for</summary>

**`production`**

| Workload | Pods | One pod, before | One pod, after | All, before | All, after |
| --- | --- | --- | --- | --- | --- |
| StatefulSet `db` | 1, then 3 | 2 vCPU, 4.375 GiB | 2 vCPU, 4.375 GiB | 2 vCPU, 4.375 GiB | 6 vCPU, 13.125 GiB |
| Deployment `shop` | 2 to 10 | 0.25 vCPU, 512 MiB | 0.5 vCPU, 1 GiB | 0.5 vCPU, 1 GiB to 2.5 vCPU, 5 GiB | 1 vCPU, 2 GiB to 5 vCPU, 10 GiB |

`shop` scales on CPU use as a share of the CPU it asks for. When a pod asks for more, the same load runs fewer pods, and when it asks for less, more pods.

The change also asks for 200 GiB more of volumes. The estimate prices them.

**`staging`**

| Workload | Pods | One pod, before | One pod, after | All, before | All, after |
| --- | --- | --- | --- | --- | --- |
| StatefulSet `db` | 1, then 3 | 2 vCPU, 4.375 GiB | 2 vCPU, 4.375 GiB | 2 vCPU, 4.375 GiB | 6 vCPU, 13.125 GiB |
| Deployment `shop` | 2 to 10 | 0.25 vCPU, 512 MiB | 0.5 vCPU, 1 GiB | 0.5 vCPU, 1 GiB to 2.5 vCPU, 5 GiB | 1 vCPU, 2 GiB to 5 vCPU, 10 GiB |

`shop` scales on CPU use as a share of the CPU it asks for. When a pod asks for more, the same load runs fewer pods, and when it asks for less, more pods.

The change also asks for 200 GiB more of volumes. There is no price for them this time.

The cloud bills these pods by what they ask for. There is no price for them this time.

Where a cluster has nodes of its own, the bill moves when a node is added or removed, and a change that fits in the free room adds nothing. To read what the room is worth, state a node of the cluster under `kubernetes` in `costroid.yml`. EKS Fargate and GKE Autopilot bill what each pod asks for: for that price, state `billed_by: requests` there.

</details>

<details>
<summary>Cap, budget, policy, agents, models and catalog</summary>

Cap: USD 5.00 (client-side estimate, can pass the cap). Cost: USD 0.0016 at list (List-equivalent, not billed), USD 4.998 under the cap.

Run budget: USD 5.00, from `policy.run_budget_usd` in `costroid.yml`. The verdict checks this budget, never the cap.

Over budget, the rule would fail. [The policy page](https://docs.costroid.com/policy) says what lets a budget pass. A change to `costroid.yml` in this pull request applies after the merge, because the verdict reads the base branch's file.

Agents: `claude-code`. Models: `claude-haiku-5-5`. 19 rows, catalog `0.4.9`, prices read 2026-12-23.

Costroid's own test, not this run: it runs `claude-code` alone on an Anthropic API key, and this run is not that, so no day on [the accuracy page](https://docs.costroid.com/accuracy) speaks for these figures. Nothing has compared this run with a provider's report.

</details>

<details>
<summary>How USD 0.0016 at list (List-equivalent, not billed) was computed</summary>

| Catalog | Token class | Price id | Unit price | Tokens | Amount |
| --- | --- | --- | --- | --- | --- |
| `0.4.9` | `input_uncached` | `anthropic:claude-haiku-5-5:global:standard:to-100000:input_uncached` | USD 0.10 per million tokens | 8 | USD 0.0000008 |
| `0.4.9` | `cache_read` | `anthropic:claude-haiku-5-5:global:standard:to-100000:cache_read` | USD 0.01 per million tokens | 15605 | USD 0.00015605 |
| `0.4.9` | `cache_write_5m` | `anthropic:claude-haiku-5-5:global:standard:to-100000:cache_write_5m` | USD 0.125 per million tokens | 3495 | USD 0.000436875 |
| `0.4.9` | `cache_write_1h` | `anthropic:claude-haiku-5-5:global:standard:to-100000:cache_write_1h` | USD 0.20 per million tokens | 4450 | USD 0.00089 |
| `0.4.9` | `output` | `anthropic:claude-haiku-5-5:global:standard:to-100000:output` | USD 0.50 per million tokens | 272 | USD 0.000136 |
| `0.4.9` | `reasoning_output` | `anthropic:informational:reasoning_output` | informational, not priced | 121 | No amount: not priced |
| `0.4.9` | `cached_input_reported` | `anthropic:informational:cached_input_reported` | informational, not priced | 15605 | No amount: not priced |
| Total at list (List-equivalent, not billed) | | | | | USD 0.001619725 |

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
  "state": "reported",
  "agent_error": null,
  "agent_skipped": null,
  "head_sha": "9f2c6e1ab47d03f58c1e7726d0b4a93e5f618c2d",
  "ci_run": null,
  "rows_sha256": null,
  "rows_file_sha256": null,
  "amounts": "shown",
  "rows": 19,
  "run_identity": "unverified",
  "figures": [
    {
      "currency": "USD",
      "list_cost": "0.001619725",
      "cost_basis": "list_equivalent",
      "attribution_grade": "unattributed",
      "enforcement_grade": "agent-flag",
      "rows": 19,
      "fallback_rows": 0,
      "tokens": {
        "cache_read": "15605",
        "cache_write_1h": "4450",
        "cache_write_5m": "3495",
        "cached_input_reported": "15605",
        "input_uncached": "8",
        "output": "272",
        "reasoning_output": "121"
      }
    }
  ],
  "figures_omitted": 0,
  "cap": {
    "currency": "USD",
    "amount": "5",
    "enforcement_grade": "agent-flag",
    "cost": "0.001619725",
    "cost_basis": "list_equivalent",
    "remainder": "4.998380275",
    "overshoot": "0",
    "overshoot_tokens": "0"
  },
  "data": {
    "agents": [
      "claude-code"
    ],
    "models": [
      "claude-haiku-5-5"
    ],
    "models_omitted": 0,
    "catalog_versions": [
      "0.4.9"
    ],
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
        "priced": "volumes_and_load_balancers",
        "volume_bytes": {
          "before": 107374182400,
          "after": 322122547200
        }
      },
      {
        "name": "staging",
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
        "priced": "not_available_pods_too",
        "volume_bytes": {
          "before": 107374182400,
          "after": 322122547200
        }
      }
    ]
  },
  "earlier": {
    "estimates_check_run_id": 88001,
    "kubernetes_check_run_id": 88001
  },
  "policy": {
    "conclusion": "neutral",
    "trust": "unverified",
    "pack_sha256": "13e2bda3ea976b4dc61e07ae86316503abbd966cfbb8b7ed838404f8ad5661bf",
    "config_sha256": "d3cbc6bf0befd44c89f0089e36ad6998cc03013cd13de8e31bf49846be83d364",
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
        "outcome": "unproven",
        "reason": "unverified_rows",
        "limit_usd": "5",
        "cost_usd": "0.001619725"
      }
    ],
    "joinable_rows": 0
  }
}
```

</details>
