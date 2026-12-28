# The words on the comment

Costroid's comment and check use these words. Most link the page that defines them in full.

| Word | What it means |
| ---- | ------------- |
| Agent | A program that writes or reviews code with an AI model, such as Claude Code or Codex |
| Check | The line GitHub shows on a pull request for each test or tool. Costroid's is named `costroid` |
| Neutral | A grey check. GitHub counts it as passing. Costroid's is neutral, never green, when only the agent's own job wrote the figures ([`policy.md`](policy.md)) |
| Failure | A red check. It blocks a merge only on a branch that requires the check ([`required-check.md`](required-check.md)) |
| Cap | The amount at which a run is stopped. The recipes set it as `budget-usd`, and some pages call it the run's budget ([`adapters.md`](adapters.md#what-the-budget-means)) |
| Budget | The amount the check compares a finished run with. `costroid.yml` sets it as `policy.run_budget_usd`. Set it below the cap: a run stopped at its cap costs little more than the cap ([`configuration.md`](configuration.md)) |
| Warn-only | The first days of a new workflow, when a run over its budget warns and the check does not fail ([`policy.md`](policy.md#the-warn-only-period)) |
| Token | The unit a model provider bills: a piece of the text a model reads or writes |
| At list | Priced at the provider's public price, not at your contract's |
| Measured | Priced from the agent's own token counts, on a run that bills an API key ([`bases.md`](bases.md)) |
| List-equivalent, not billed | What a run on a subscription would cost at list. No invoice exists for it ([`bases.md`](bases.md)) |
| Enforcement | What held the run to its cap: the agent itself, `costroid run` or a gateway ([`adapters.md`](adapters.md#what-the-budget-means)) |
| Catalog | The dated list of provider prices inside each release ([`catalog.md`](catalog.md)) |
| Row | One line of a run's record: one kind of token, on one model, with its count and its cost. A row follows FOCUS, the FinOps Foundation's open format for billing data ([`export.md`](export.md)) |
| Recipe | A workflow file Costroid ships for you to copy ([`recipes.md`](recipes.md)) |
| Ledger | A server of your own that keeps the rows of every run. It is optional ([`ledger.md`](ledger.md)) |
