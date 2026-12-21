# Read the prompt-cache figures

> In no release yet: this is on `main`, after 1.0.0-alpha.48.

A coding agent sends most of its context again on every request. A provider that caches prompts bills the part it has seen before at a lower price, and bills writing it to the cache at a higher one. The comment states two figures for each model a run used, so you can see whether the cache paid for itself.

## The two figures

**Hit rate** is the share of a run's input tokens that the model read from its cache:

```text
cache read ÷ (cache read + cache write + uncached input)
```

**Cost efficiency** is the share of the input's cost that caching saved:

```text
1 − input cost ÷ the same input's cost without a cache
```

The input's cost is what the run's input rows cost at the catalog's list prices. The cost without a cache prices every one of those tokens at the model's uncached input price. A cost efficiency of 0% means caching broke even. A negative one means the cache writes cost more than the cache reads saved, which happens when a run writes a long prefix and reads it back once or not at all.

Definition adapted from "AI Tokenomics Prompt Cache Explainer", Tokenomics Foundation, [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), https://www.tokeneconomics.com/cache-explainer/. Changed: the actual prompt cost is read at list prices for every basis, and each figure is stated for one agent's run on one model, in one currency and at one basis.

## A worked example

The recorded run that [`comment-example.md`](comment-example.md) shows sent 34730 input tokens to `claude-opus-5-5`, priced by catalog 0.4.8 at USD per million tokens:

| Class | Tokens | Price | Cost |
| --- | --- | --- | --- |
| Uncached input | 4 | 4.00 | USD 0.000016 |
| Cache read | 28767 | 0.20 | USD 0.0057534 |
| Cache write, 5 minutes | 5959 | 5.00 | USD 0.029795 |
| All input | 34730 | | USD 0.0355644 |

Without a cache, the same 34730 tokens cost 34730 × 4.00 ÷ 1000000 = USD 0.13892. So:

- the hit rate is 28767 ÷ 34730 = 0.8283, shown as 82.8%;
- the cost efficiency is 1 − 0.0355644 ÷ 0.13892 = 0.7440, shown as 74.4%.

The comment says:

```markdown
Prompt cache, `claude-opus-5-5`: hit rate 82.8%, cost efficiency 74.4% at list prices (Measured, catalog `0.4.8`).
```

## Which tokens count

Three kinds of row count as input: `input_uncached`, `cache_read` and every `cache_write_*` lifetime. Output and reasoning tokens are not input to a cache, so neither figure reads them. `cached_input_reported` repeats tokens that `cache_read` counts, and is left out too.

Each figure covers one agent on one model, in one currency and at one [basis](bases.md). Costroid never adds two of them together, so a run of two models states two figures.

## Where the prices come from

Each cache row names its own price, and carries the model's uncached input price for the same request in the tag `costroid/uncached_unit_price`: the price `costroid run` and `costroid ingest-run` look up in the same catalog, for the same service tier, region and context length. The figure reads that tag, so a reader needs no catalog of its own to check it.

Both sides of the cost efficiency read `ListCost`, at every basis. A Measured run's figure is still at list prices, and the comment says so. A run on a subscription is priced List-equivalent and was never billed per token, so its cost efficiency says what caching would have saved at list prices.

Both figures are rounded to four decimal places, half to even, in the result object. The comment draws each one with one decimal place, rounded once, half to even, from the token counts and amounts themselves. It never rounds the stored figure again, so dividing the counts in the folded table gives the digit the line shows.

## When a figure is missing

| The comment says | Why |
| --- | --- |
| `: none. Catalog <version> prices no prompt cache for this model.` | The catalog holds no cache price for the model, so the run had no cache to use. This is not a hit rate of 0% |
| `. No cost efficiency: <count> cache rows state no uncached price` | Rows written by a release before the uncached price was stated carry no `costroid/uncached_unit_price`. The hit rate counts tokens, so it stands. Rows from a current release state the price |
| `, if its cache writes lasted 5 minutes, which the agent did not state` | The agent did not say how long its cache writes last, so its adapter priced them at the lifetime [`adapters.md`](adapters.md) names for that agent, and tagged them `costroid/assumed_ttl`. The cost efficiency holds only if that lifetime is the one the provider billed |
| `: not figured. No cache was read or written, and this release of Costroid does not carry catalog <version>` | A newer release priced the rows with a catalog this release does not carry, and nothing was cached. Without that catalog it cannot tell a cache that read nothing from a model with no cache, so it states neither figure. Run `costroid report` from the release that ran the agent, or a newer one |
| The hit rate alone | The comment withholds amounts on a public repository with `comment.show_cost: false`. The hit rate is a ratio of token counts and shows. The cost efficiency is a ratio of amounts and is withheld with them |

A hit rate of 0.0% beside a cost efficiency of 0.0% is a true zero. The catalog prices a cache for the model, and the run read and wrote none, so its input cost exactly what it would have cost uncached. The [comment example](comment-example.md) shows one for `claude-haiku-5-5`.

A model gets a line under the figures table when its input cost is at least 1% of the run's in its currency and basis, and at most three models get one. A comment that withholds amounts gives a line to the first three models by agent and model name instead, so the lines it picks say nothing about cost. The folded table "Prompt cache by model" lists every model, up to 20, and the result object's `cache` holds the same entries, as [`agents.md`](agents.md#prompt-cache) shows.

## Why a hit rate is low

[`troubleshooting.md`](troubleshooting.md#a-low-prompt-cache-hit-rate) lists what lowers a coding agent's hit rate and what to change.
