**Over budget: this run cost USD 0.00162 at list (List-equivalent, not billed), over the USD 0.0016 run budget.**

Unchecked: the agent's own job wrote these figures, and nothing outside it checked them.

[The approval page](https://docs.costroid.com/approval) says how a reviewer approves a failed check.

### Costroid

| Cost | Basis | Enforcement |
| --- | --- | --- |
| USD 0.00162 | List-equivalent, not billed | client-side estimate, can pass the cap |

Cap: USD 0.0016 (client-side estimate, can pass the cap). Cost: USD 0.00162 at list (List-equivalent, not billed), USD 0.00002 and 7255 tokens over the cap. If the cap stopped the agent before its work was done, its job log says so.

<details>
<summary>Budget, policy, agents, models, catalog and tokens</summary>

Run budget: USD 0.0016, from `policy.run_budget_usd` in `costroid.yml`. The verdict checks this budget, never the cap.

A change to `costroid.yml` in this pull request applies after the merge, because the verdict reads the base branch's file.

Agents: `claude-code`. Models: `claude-haiku-5-5`. 19 rows, catalog `0.4.9`, prices read 2026-12-23.

Tokens: 8 uncached input, 15605 cache read, 7945 cache write and 272 output.

Costroid's own test, not this run: it runs `claude-code` alone on an Anthropic API key, and this run is not that, so no day on [the accuracy page](https://docs.costroid.com/accuracy) speaks for these figures. Nothing has compared this run with a provider's report.

</details>
