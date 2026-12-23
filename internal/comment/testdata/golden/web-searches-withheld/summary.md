**Within budget, by the job's own figures: this run is within its run budget, priced at list (Tokens only, web searches left out). Nothing outside the job checked the figures, so the check is neutral. Amounts are withheld here.**

Pull request budget: unchecked rows cannot satisfy a budget. This pull request's runs are within the budget. The total is at list (Tokens only, web searches left out).

### Costroid

| Basis | Catalog | Enforcement |
| --- | --- | --- |
| Tokens only, web searches left out | `0.1.0` | the wrapper stops the process at the cap |

Web searches are left out: they are priced apart from the tokens, and the figures count tokens alone. The budgets of this check do not count web searches.

Amounts and token counts are off on this public repository (`comment.show_cost: false`). The step's outputs and the check run's machine block carry them.

Costroid's own test, not this run: `claude-code` 2.1.316 on Anthropic passed 7 of the 13 days it ran, 2026-11-06 to 2026-11-19 (UTC), and on each day that passed every token class matched Anthropic's usage report count for count. [The accuracy page](https://docs.costroid.com/accuracy) lists every day. Nothing has compared this run with a provider's report.
