**Not decided: part of the month could not be read, so the monthly budget could not be checked. This run cost USD 0.001619725 at list (List-equivalent, not billed).**

Unchecked: the agent's own job wrote these figures, and nothing outside it checked them.

Monthly budget: at least USD 6.50 at list (every basis together) over this month's runs on pull requests (UTC) is within the USD 7.00 budget, but part of the month could not be read, so this rule cannot pass.

### Costroid

| Cost | Basis | Enforcement |
| --- | --- | --- |
| USD 0.001619725 | List-equivalent, not billed | client-side estimate, can pass the cap |

<details>
<summary>Cap, policy, agents, models, catalog and tokens</summary>

Cap: USD 5.00 (client-side estimate, can pass the cap). Cost: USD 0.001619725 at list (List-equivalent, not billed), USD 4.998380275 under the cap.

A change to `costroid.yml` in this pull request applies after the merge, because the verdict reads the base branch's file.

Agents: `claude-code`. Models: `claude-haiku-5-5`. 19 rows, catalog `0.4.9`, prices read 2026-12-23.

Tokens: 8 uncached input, 15605 cache read, 7945 cache write and 272 output.

Costroid's own test, not this run: it runs `claude-code` alone on an Anthropic API key, and this run is not that, so no day on [the accuracy page](https://docs.costroid.com/accuracy) speaks for these figures. Nothing has compared this run with a provider's report.

</details>
