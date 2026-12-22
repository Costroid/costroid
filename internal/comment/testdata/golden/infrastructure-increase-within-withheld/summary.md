**Within limit, by the job's own figures: an infrastructure estimate adds no more than the infrastructure increase limit allows. Nothing outside the job checked the figures, so the check is neutral. Amounts are withheld here.**

The change adds or changes 3 parts that have no price, so the increase leaves them out: `azurerm_frontdoor.edge`; `aws_lb.api`, capacity units; and 1 more.

### Costroid

| Basis | Catalog | Enforcement |
| --- | --- | --- |
| List-equivalent, not billed | `0.4.8` | client-side estimate, can pass the cap |

Amounts and token counts are off on this public repository (`comment.show_cost: false`). The step's outputs and the check run's machine block carry them.

Costroid's own test, not this run: it runs `claude-code` alone on an Anthropic API key, and this run is not that, so no day on [the accuracy page](https://docs.costroid.com/accuracy) speaks for these figures. Nothing has compared this run with a provider's report.
