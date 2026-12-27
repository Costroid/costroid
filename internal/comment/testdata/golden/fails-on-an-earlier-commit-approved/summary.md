**Failed by an infrastructure limit on an earlier commit, approved by octocat: this commit has no infrastructure estimate. This run cost USD 0.001619725 at list (List-equivalent, not billed). The approval covers commit 9f2c6e1 and ends with a new push.**

[The last infrastructure estimate](https://github.com/example/widgets/runs/88001) of this pull request, on commit `4444444`, failed on the infrastructure increase limit: USD 164.27 estimated for 2026-12. This commit has no infrastructure estimate, and a push by an agent that a comment or a review started does not clear the failure.

`octocat` approved commit `9f2c6e1` at 2026-11-12 09:30 UTC, so the check concludes neutral. The policy's verdict stays failure, and a new push ends the approval.

Unchecked: the agent's own job wrote these figures, and nothing outside it checked them.

Run budget: USD 0.001619725 at list (List-equivalent, not billed) is within the USD 5.00 budget, by the job's own figures, so this rule stays neutral. Infrastructure increase: the rows hold no infrastructure estimate, so the rule did not run.

### Costroid

| Cost | Basis | Enforcement |
| --- | --- | --- |
| USD 0.001619725 | List-equivalent, not billed | client-side estimate, can pass the cap |

<details>
<summary>Cap, budget, policy, agents, models, catalog and tokens</summary>

Cap: USD 5.00 (client-side estimate, can pass the cap). Cost: USD 0.001619725 at list (List-equivalent, not billed), USD 4.998380275 under the cap.

Run budget: USD 5.00, from `policy.run_budget_usd` in `costroid.yml`. The verdict checks this budget, never the cap.

A change to `costroid.yml` in this pull request applies after the merge, because the verdict reads the base branch's file.

Agents: `claude-code`. Models: `claude-haiku-5-5`. 19 rows, catalog `0.4.9`, prices read 2026-12-23.

Tokens: 8 uncached input, 15605 cache read, 7945 cache write and 272 output.

Costroid's own test, not this run: it runs `claude-code` alone on an Anthropic API key, and this run is not that, so no day on [the accuracy page](https://docs.costroid.com/accuracy) speaks for these figures. Nothing has compared this run with a provider's report.

</details>
