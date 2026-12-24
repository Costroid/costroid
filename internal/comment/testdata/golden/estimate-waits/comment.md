<!-- costroid:comment -->
**No infrastructure estimate: each resource of the plan is free, waits for a quantity that the plan does not hold or is one Costroid does not price yet, as the job log says.**

### Costroid

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

<details>
<summary>Infrastructure estimate</summary>

Infrastructure estimate: not available (each resource of the plan is free, waits for a quantity that the plan does not hold or is one Costroid does not price yet, as the job log says). 1 resource is known and has no charge of its own: it is free.

Costroid can price these parts once the usage file states their values:

- `azurerm_backup_protected_vm.main`, protected instance: `protected_gb`, at USD 11.70 per `Months`.
- `azurerm_backup_protected_vm.main`, backup storage: `backup_gb`, at USD 0.0224 per `GB-Months`.
- `azurerm_backup_protected_vm.main`, protected instance: `protected_gb`, at USD 11.70 per `Months`.
- `azurerm_backup_protected_vm.main`, backup storage: `backup_gb`, at USD 0.0224 per `GB-Months`.
- `azurerm_backup_protected_vm.main`, protected instance: `protected_gb`, at USD 11.70 per `Months`.

1 more part is left out the same way, and the estimate's log names it.

`costroid infra usage --plan plan.json` writes a usage file with a line for each value the plan does not hold.

</details>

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
  "estimates": [
    {
      "source": "infrastructure",
      "reason": "nothing_priced"
    }
  ],
  "estimates_omitted": 0,
  "left_out": {
    "parts": [
      {
        "project": "edge",
        "resource": "azurerm_backup_protected_vm.main",
        "part": "protected instance",
        "usage_key": "protected_gb",
        "currency": "USD",
        "unit_price": "11.7",
        "unit": "Months"
      },
      {
        "project": "edge",
        "resource": "azurerm_backup_protected_vm.main",
        "part": "backup storage",
        "usage_key": "backup_gb",
        "currency": "USD",
        "unit_price": "0.0224",
        "unit": "GB-Months"
      },
      {
        "project": "edge",
        "resource": "azurerm_backup_protected_vm.main",
        "part": "protected instance",
        "usage_key": "protected_gb",
        "currency": "USD",
        "unit_price": "11.7",
        "unit": "Months"
      },
      {
        "project": "edge",
        "resource": "azurerm_backup_protected_vm.main",
        "part": "backup storage",
        "usage_key": "backup_gb",
        "currency": "USD",
        "unit_price": "0.0224",
        "unit": "GB-Months"
      },
      {
        "project": "edge",
        "resource": "azurerm_backup_protected_vm.main",
        "part": "protected instance",
        "usage_key": "protected_gb",
        "currency": "USD",
        "unit_price": "11.7",
        "unit": "Months"
      }
    ],
    "parts_omitted": 1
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
