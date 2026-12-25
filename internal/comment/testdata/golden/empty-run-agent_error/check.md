# Title

No figure (agent_error): the agent ended in an error before it reported usage, so the run wrote no rows. No rule ran.

# Summary

**No figure (agent_error): the agent ended in an error before it reported usage, so the run wrote no rows. No rule ran.**

It ended with `authentication_failed`: check the key the agent signs in with. On your own machine, start the agent and sign in. In CI, check the secret or the variable that holds the key: GitLab keeps a protected variable from an ordinary branch.

This is one run at commit `9f2c6e1`, not a total across runs. [CI run](https://github.com/example/widgets/actions/runs/19203384756)

# Text

```json
{
  "schema": "costroid.result/0.9",
  "conclusion": "neutral",
  "state": "no_rows",
  "reason": "empty_rows_file",
  "run_reason": "agent_error",
  "agent_error": {
    "class": "authentication_failed"
  },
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
  "recorded": null
}
```
