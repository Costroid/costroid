**Within budget, by the job's own figures: this run cost USD 0.0517 at list (Tokens only, web searches left out) of the USD 0.06 run budget. Nothing outside the job checked the figures, so the check is neutral.**

Pull request budget: unchecked rows cannot satisfy a budget. This pull request's runs cost USD 0.0717 at list (Tokens only, web searches left out) of the USD 0.08 budget.

### Costroid

| Cost | Basis | Enforcement |
| --- | --- | --- |
| USD 0.0517 | Tokens only, web searches left out | the wrapper stops the process at the cap |

3 web searches are left out of USD 0.0517: they are priced apart from the tokens. At list they cost USD 0.03, so the run comes to USD 0.0817 with them. The budgets of this check do not count web searches.

<details>
<summary>Cap, budget, policy, agents, models, catalog and tokens</summary>

Cap: USD 0.06 (the wrapper stops the process at the cap). Cost: USD 0.0517 at list (Tokens only, web searches left out), USD 0.0083 under the cap.

Run budget: USD 0.06, from `policy.run_budget_usd` in `costroid.yml`. The verdict checks this budget, never the cap.

Over budget, the rule would fail. [The policy page](https://docs.costroid.com/policy) says what lets a budget pass. A change to `costroid.yml` in this pull request applies after the merge, because the verdict reads the base branch's file.

Agents: `claude-code`. Models: `claude-opus-5-5`. 1 row, catalog `0.1.0`, prices read 2026-11-01.

Tokens: 0 uncached input, 0 cache read, 0 cache write and 1000000 output.

Costroid's own test, not this run: `claude-code` 2.1.316 on Anthropic passed 7 of the 13 days it ran, 2026-11-06 to 2026-11-19 (UTC), and on each day that passed every token class matched Anthropic's usage report count for count. [The accuracy page](https://docs.costroid.com/accuracy) lists every day. Nothing has compared this run with a provider's report.

</details>
