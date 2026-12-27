**Over the cap: this run cost USD 0.0283136 at list (Measured), USD 0.0273136 over its USD 0.001 cap. No budget is set, so no rule decides this check.**

Unchecked: the agent's own job wrote these figures, and nothing outside it checked them.

### Costroid

| Cost | Basis | Enforcement |
| --- | --- | --- |
| USD 0.0283136 | Measured | the wrapper stops the process at the cap |

Cap: USD 0.001 (the wrapper stops the process at the cap). Cost: USD 0.0283136 at list (Measured), USD 0.0273136 and 16960 tokens over the cap. The agent stops at its cap, so its work may be unfinished. If so, raise the cap.

<details>
<summary>Policy, agents, models, catalog and tokens</summary>

No policy ran on this change.

Agents: `codex`. Models: `gpt-5.6-sol`. 4 rows, catalog `0.1.0`, prices read 2026-11-01.

Tokens: 5632 uncached input, 11264 cache read, 0 cache write and 64 output.

Costroid's own test, not this run: it runs `claude-code` alone on an Anthropic API key, and this run is not that, so no day on [the accuracy page](https://docs.costroid.com/accuracy) speaks for these figures. Nothing has compared this run with a provider's report.

</details>
