**Failed by an earlier report on this commit: this run was priced at list (List-equivalent, not billed). A run that a comment or a review starts does not clear it. Amounts are withheld here.**

[An earlier report](https://github.com/example/widgets/runs/88001) on this commit failed on the run budget.

Unchecked: the agent's own job wrote these figures, and nothing outside it checked them.

Run budget: the run is within the budget, by the job's own figures, so this rule stays neutral.

[The approval page](https://docs.costroid.com/approval) says how a reviewer approves a failed check.

### Costroid

| Basis | Catalog | Enforcement |
| --- | --- | --- |
| List-equivalent, not billed | `0.4.9` | client-side estimate, can pass the cap |

Amounts and token counts are off on this public repository (`comment.show_cost: false`). The step's outputs and the check run's machine block carry them.

Costroid's own test, not this run: it runs `claude-code` alone on an Anthropic API key, and this run is not that, so no day on [the accuracy page](https://docs.costroid.com/accuracy) speaks for these figures. Nothing has compared this run with a provider's report.
