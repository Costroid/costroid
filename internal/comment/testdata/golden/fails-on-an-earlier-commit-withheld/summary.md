**Failed by an infrastructure limit on an earlier commit: this commit has no infrastructure estimate. This run was priced at list (List-equivalent, not billed). Run the plan on this commit, or approve it. Amounts are withheld here.**

[The last infrastructure estimate](https://github.com/example/widgets/runs/88001) of this pull request, on commit `4444444`, failed on the infrastructure increase limit, estimated in USD for 2026-12. This commit has no infrastructure estimate, and a push by an agent that a comment or a review started does not clear the failure. Run the plan on this commit, or have a reviewer approve it.

Unchecked: the agent's own job wrote these figures, and nothing outside it checked them.

Run budget: the run is within the budget, by the job's own figures, so this rule stays neutral. Infrastructure increase: the rows hold no infrastructure estimate, so the rule did not run.

[The approval page](https://docs.costroid.com/approval) says how a reviewer approves a failed check.

### Costroid

| Basis | Catalog | Enforcement |
| --- | --- | --- |
| List-equivalent, not billed | `0.4.9` | client-side estimate, can pass the cap |

Amounts and token counts are off on this public repository (`comment.show_cost: false`). The step's outputs and the check run's machine block carry them.

Costroid's own test, not this run: it runs `claude-code` alone on an Anthropic API key, and this run is not that, so no day on [the accuracy page](https://docs.costroid.com/accuracy) speaks for these figures. Nothing has compared this run with a provider's report.
