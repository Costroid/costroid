<!-- costroid:comment -->
**Infrastructure, estimated: the change adds USD 40.00 a month, to USD 164.27 for 2026-12. No infrastructure limit is set, so this estimate asks nothing of you.**

The change adds or changes 7 parts that have no price, so the estimate leaves them out. The estimate's log names each.

### Costroid

1 resource and 4 parts are left out of the estimate.

Kubernetes, `production`: the change asks for 20 GiB more of volumes, and for as much CPU and memory as before. The estimate leaves out volumes that the change moves.

Kubernetes, `staging`: the change asks for 20 GiB more of volumes, and for as much CPU and memory as before. The estimate leaves out volumes that the change moves.

Kubernetes, `preview`: the change asks for 20 GiB more of volumes, and for as much CPU and memory as before.

<details>
<summary>Infrastructure figures</summary>

The estimate states no currency, so USD is the currency the workflow stated. Before the change the estimate was USD 118.42 a month. The rest of the difference, USD 5.85 a month, is of parts with a price on one side of the change only, so what the change does to their cost is not known. 1 of 9 resources is unmatched, and no figure here holds its cost. 4 cost components of priced resources are left out, and no figure here holds their cost. The estimate's log names each.

| Resource | Service | Period | Amount | Monthly change | Basis |
| --- | --- | --- | --- | --- | --- |
| `ce-W4qN7rTzK2pXv8Lc` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 40.00 | Estimated |

</details>

<details>
<summary>What the pods ask for</summary>

**`production`**

The change also moves Database `orders`. An operator makes the pods of such a resource, so what they ask for is not in this count.

The operator of RabbitmqCluster `shop/queue` refuses to run fewer pods, so they stay as they are and are not in this count.

The change also moves a part of HelmRelease `shop/billing` that this check did not read, so what it asks for is not in this count.

The change also asks for 20 GiB more of volumes. The estimate leaves them out, because the volume claims name no storage class. State the disk of the cluster's default class as `default` under `storage_classes` in `costroid.yml`.

**`staging`**

The change also asks for 20 GiB more of volumes. The estimate leaves out volumes that the change moves, and the job log says why.

**`preview`**

The change also asks for 20 GiB more of volumes. For their price, state the cluster's region under `kubernetes` in `costroid.yml`.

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
        "resources_read": 9,
        "parts": 4,
        "one_sided_change": "5.85"
      }
    }
  ],
  "estimates_omitted": 0,
  "kubernetes": {
    "deployments": [
      {
        "name": "production",
        "priced": "volumes_and_load_balancers",
        "volume_bytes": {
          "after": 21474836480
        },
        "custom_resources": [
          {
            "kind": "Database",
            "name": "orders"
          },
          {
            "kind": "RabbitmqCluster",
            "namespace": "shop",
            "name": "queue",
            "note": "operator_refuses"
          },
          {
            "kind": "HelmRelease",
            "namespace": "shop",
            "name": "billing"
          }
        ],
        "not_priced": {
          "of": "all",
          "no_default_class": true,
          "config_key": "storage_classes.default"
        }
      },
      {
        "name": "staging",
        "priced": "volumes_and_load_balancers",
        "volume_bytes": {
          "after": 21474836480
        },
        "not_priced": {
          "of": "part"
        }
      },
      {
        "name": "preview",
        "volume_bytes": {
          "after": 21474836480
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
