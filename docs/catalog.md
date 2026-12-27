# Read the price catalog

Costroid prices a run's tokens from a catalog of list prices, never from the agent's own figure. The catalog is a set of dated price sheets, one per provider. Each binary carries one release of it, and every row a run writes names the catalog version and the price it used.

## Where it is published

The sheets are published in [Costroid/costroid-catalog](https://github.com/Costroid/costroid-catalog), one directory per release under `sheets/`. A published release never changes in place. For each release, [`reports/`](https://github.com/Costroid/costroid-catalog/tree/main/reports) holds a cross-check against LiteLLM's price map and OpenRouter's listing, the diff from the release before, and what the sheets leave out.

From 0.3.0, the catalog's release workflow signs each release's `SHA256SUMS` at the release's tag. This repository embeds the same files under `catalog/<version>/`, and its CI checks that signature, then each sheet against the signed `SHA256SUMS`.

Catalog 0.4.9 holds five sheets, each dated 2026-12-23: `anthropic-2026-12-23.json`, `cursor-2026-12-23.json`, `github-copilot-2026-12-23.json`, `google-2026-12-23.json` and `openai-2026-12-23.json`. The `cursor` sheet holds the prices of Grok Build, formerly Cursor. The sheets' prices were read on 2026-11-01, 2026-11-08, 2026-11-14, 2026-11-21, 2026-12-01, 2026-12-02, 2026-12-06 and 2026-12-23. A row read before 2026-12-23 is one its provider's page no longer states, such as a price that ended or a model that left the page, and the release keeps it as an earlier release read it. A price is zero only where the provider's page prints it as free. In this release that is `muse-ember-1.1` on Cursor alone.

## How a price names its source

A sheet's `unit_price` row is one list price in USD for a model, a service tier, a region, a context tier and a token class, per the row's `PricingUnit`, such as `1000000 Tokens`. Each row carries three fields that say where the price came from:

| Field | What it holds |
| ----- | ------------- |
| `SourceUrl` | The provider's page the price was read from |
| `RetrievalDate` | The UTC day the page was read |
| `SourceSha256` | The SHA-256 of the page as it was read, so a later change to the page shows |

`EffectiveStart` is the day the price took effect. `EffectiveEnd`, when a row states one, is the first day it no longer holds: a price with an end has ended on that day. The column names follow FOCUS's pricing columns, and the catalog's [schema](https://github.com/Costroid/costroid-catalog/tree/main/schema/v0.1) defines each.

A request is priced by the row that holds on its UTC day. A row holds from its `EffectiveStart` to the day before its `EffectiveEnd`. A row that starts on or before its sheet's `SheetDate` also holds on every earlier day, because a request made before the sheet was read is still priced by the release that carries it. The exception is a row that follows an earlier price: when a row of the same model, service tier, region, token class and context tier ended on or before its start, it holds from its start only. In catalog 0.4.4, whose sheets are dated 2026-12-01, `gpt-5.6-sol`'s standard output up to 272,000 input tokens has a promotion row from 2026-11-21 that ends on 2026-12-01, and a list row from 2026-12-01. A request on 2026-11-30 is priced at the promotion, USD 20.00 per million tokens, and one on 2026-12-01 at the list price, USD 30.00. The list row follows the promotion, so it prices no day before 2026-12-01.

A row Costroid writes names its price in `SkuPriceId`, such as `anthropic:claude-fable-5-1:global:standard:all:input_uncached`, and the catalog release in `x_CostroidCatalogVersion`. Those two find the sheet row, and the sheet row finds the page.

## The fallback tier

Each sheet holds one `fallback` row per token class. Its price is the highest list price for that class across every `unit_price` row of the sheet, and its `FallbackBasis` names the row that set it.

A figure uses the fallback tier when the sheet holds no price for the request's model, service tier and token class on the request's UTC day: the sheet does not name them, or every price it states for them ended by that day. The row's `ChargeDescription` adds a note that says why, and the comment marks the figure and names the model, why and the price that stood in. `costroid run` and `costroid ingest-run` warn of each such model on standard error, `--quiet` or not. Two prices can stand in:

- **The nearest earlier version's**, for a model the sheet does not name yet. A provider often releases a new version days before a catalog prices it. Where the model's name shows its line and version, as `claude-opus-5-6`, `gpt-6.3-astra` and `gemini-4.1-carbon` do, the row takes the price of the newest version of that line the sheet names that is no later. A name with a word more is a line of its own: `gpt-6.3-astra-law` takes the price of `gpt-6.2-astra-law`, never of `gpt-6.2-astra`. A version the sheet lists as free never stands in for a later one. The row's `SkuPriceId` is that version's, its `SkuId` keeps the model's own name, and the provider can charge more or less than the figure.
- **Another model's**, for `codex-auto-review` alone. Codex 0.164.0 answers approval requests on it when it is signed in with ChatGPT, and OpenAI states no price for it. On an API key the same version answers them on `gpt-5.6-luna`, so the row takes that model's price. Its note is worded as for an earlier version.
- **The sheet's highest**, for any other model, and for a service tier, token class or day the earlier version has no price for. The row's `SkuPriceId` reads `<provider>:fallback:<class>`. That price can be several times the model's own, so the comment says it can overstate the cost.

Over the catalog's releases, the earlier version's price was the new version's own, or up to four times it, for each model but two: `gpt-6-cyber` and `gpt-6.2-cyber` cost more than the version before them, whose price was 0.5 to 0.75 of their own. The sheet's highest price was up to 300 times the model's own.

The bound a gateway run states for how far it can pass its budget always takes the sheet's highest price for a model the sheet does not name.

Where an earlier version's price stood in, the note names it, as in `priced at the catalog fallback tier: the sheet does not name this model, so it is priced as gpt-6.2-astra, the nearest version the sheet prices`. For any other model, tier and class the sheet does not name, the note reads `priced at the catalog fallback tier: the sheet does not name this model, tier and class`. For a price that ended, it names the day, as in `priced at the catalog fallback tier: the sheet's price for this model, tier and class ended on 2026-12-01`, and the comment says on which day the catalog's price ended.

A provider with no sheet has no fallback tier, and Costroid does not price its requests.

A gateway, a cloud or an Azure deployment can give a model a name of its own, which the sheet does not name, so its requests take the sheet's highest price. `prices.models` in `costroid.yml` names the catalog model such a name is, and the report then prices the rows of that name at that model's list price. Where a name the sheet does not name took that price, the comment says where to write such an entry. [`docs/configuration.md`](configuration.md#name-a-model-a-gateway-or-a-cloud-renames) says how to write one, and [`docs/policy.md`](policy.md#model-names-held-to-the-base) how the report holds the rows to the base branch's entries.

## See which catalog a binary carries

```sh
costroid version
```

It prints the release, then the catalog and the day its sheets state, such as `catalog 0.4.9, prices read 2026-12-23`. `costroid run` names the same version in its summary line, and the action's `catalog_version` output on the report job states it. The dates are in that release's sheets: their file names and `SheetDate` give the sheet's day, which `prices read` names, and each row's `RetrievalDate` the day its own price was read.

## A price that ended

A sheet can state when a price ends, as when a provider's page gives a promotion's last day. From that day the price no longer holds, and when no later row prices the model, every request for it prices at the fallback tier. `costroid version --verbose` says so for each such model whose last price ended after the catalog's sheets were read, one warning line each, with the day its last price ended:

```text
costroid: warning: catalog 0.4.9's price for gpt-6.3-astra-law on OpenAI ended on 2027-04-01, so the fallback tier prices it: install the newest release, as https://docs.costroid.com/install shows; if this line remains, the provider states no later price
```

`doctor` prints the same words as a `warn:` line when a workflow of the repository names the model, by its own name or by one `prices.models` states. It counts the other prices that ended in one `ok` line. The plain `costroid version` and `costroid version --json` print none, because scripts and job logs read them. Neither command fails on it: `version` exits 0, and a `warn` line never fails `doctor`. A newer release carries a newer catalog, and when the provider's page states a later price, its catalog prices the model again. When the line remains on the newest release, the page states no price after the one that ended.

A price that had ended by the day the sheets were read draws no line. The sheet carries it for the days before its end, and a newer release cannot price the model on that account. A request for such a model on a later day still prices at the fallback tier, and its row still says the sheet's price ended, and on which day.

## A service tier that ended

A model can lose its prices in one service tier and keep them in the others. In catalog 0.4.6, read on 2026-12-06, every price of `gemini-4-argon` on Google in the `contributor` service tier ends on 2026-12-15, and its standard, batch, flex and priority prices hold after that day. With that catalog, from that day, a request in the contributor service tier prices at the fallback tier, and a request in another service tier prices at its own row. `costroid version --verbose` says so for each such model and service tier whose last price ended after the catalog's sheets were read, one warning line each, with the service tier as the sheet's rows write it. A release that carries catalog 0.4.6 prints:

```text
costroid: warning: catalog 0.4.6's price for gemini-4-argon on Google in the contributor service tier ended on 2026-12-15, so the fallback tier prices the model's requests in that service tier: install the newest release, as https://docs.costroid.com/install shows; if this line remains, the provider states no later price
```

`doctor` prints the same words as a `warn:` line when a workflow names the model, and neither command fails on it. A model whose every price ended draws the one line the section above shows, and no line for each of its service tiers. A service tier whose prices had all ended by the day the sheets were read draws no line, as a model's does: in catalog 0.4.9, read on 2026-12-23, that contributor tier draws none, and neither does the fast tier of `claude-opus-4-8` on Anthropic, which ended on 2026-12-01.

## A newer catalog

No command imports a catalog. The catalog moves with Costroid's releases: a release embeds the catalog it was built with, and pinning a newer release of Costroid moves the prices with it. `costroid version` names the catalog of the release you run.
