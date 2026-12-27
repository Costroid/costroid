**Over budget: this run cost USD 0.0817 at list (Measured), over the USD 0.06 run budget. This run's 3 web searches, which cost USD 0.03 at list, took it over.**

Unchecked: the agent's own job wrote these figures, and nothing outside it checked them.

Pull request budget: USD 0.1017 at list (Measured) over this pull request's runs is over the USD 0.08 budget. This run's web searches took it over.

[The approval page](https://docs.costroid.com/approval) says how a reviewer approves a failed check.

### Costroid

| Cost | Basis | Enforcement |
| --- | --- | --- |
| USD 0.0817 | Measured | the wrapper stops the process at the cap |

Cap: USD 0.06 (the wrapper stops the process at the cap). Cost: USD 0.0817 at list (Measured), USD 0.0217 and 1000000 tokens over the cap. This run's web searches took it over. The agent stops at its cap, so its work may be unfinished. If so, raise the cap.

<details>
<summary>Budget, policy, web searches, agents, models, catalog and tokens</summary>

Run budget: USD 0.06, from `policy.run_budget_usd` in `costroid.yml`. The verdict checks this budget, never the cap.

A change to `costroid.yml` in this pull request applies after the merge, because the verdict reads the base branch's file.

3 web searches are USD 0.03 of USD 0.0817 at list (Measured).

Agents: `claude-code`. Models: `claude-opus-5-5`. 2 rows, catalog `0.1.0`, prices read 2026-11-01.

Tokens: 0 uncached input, 0 cache read, 0 cache write and 1000000 output.

Costroid's own test, not this run: `claude-code` 2.1.316 on Anthropic passed 7 of the 13 days it ran, 2026-11-06 to 2026-11-19 (UTC), and on each day that passed every token class matched Anthropic's usage report count for count. [The accuracy page](https://docs.costroid.com/accuracy) lists every day. Nothing has compared this run with a provider's report.

</details>
