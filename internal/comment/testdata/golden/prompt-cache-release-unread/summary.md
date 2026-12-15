**No budget set: this run cost USD 0.2822 at list (Measured). No rule decides this check.**

Unchecked: the agent's own job wrote these figures, and nothing outside it checked them.

### Costroid

| Cost | Basis | Enforcement |
| --- | --- | --- |
| USD 0.2822 | Measured | no cap held the run |

Prompt cache, `gpt-5.5-pro`: not figured. No cache was read or written, and this release of Costroid does not carry catalog `0.4.7`, which says whether the model has a prompt cache.

Prompt cache, `claude-opus-5-5`: hit rate 28.6%, cost efficiency 12.9% at list prices (Measured, catalog `0.4.7`).

<details>
<summary>Cap, policy, agents, models, catalog and tokens</summary>

No cap held this run.

No policy ran on this change.

Agents: `claude-code`. Models: `claude-opus-5-5`, `gpt-5.5-pro`. 4 rows, catalog `0.4.7`.

Tokens: 9500 uncached input, 1000 cache read, 2000 cache write and 0 output.

Costroid's own test, not this run: it runs `claude-code` alone on an Anthropic API key, and this run is not that, so no day on [the accuracy page](https://docs.costroid.com/accuracy) speaks for these figures. Nothing has compared this run with a provider's report.

</details>
