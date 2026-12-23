# Costroid beside Claude Approvals

Claude Approvals and Costroid each post one check on a pull request. `Claude Approvals` says who still has to approve the change. `costroid` says what the agent's run cost, against your budget. Require both, and a merge waits for both.

Claude Approvals is Anthropic's, in public beta for Claude Team and Enterprise plans, on github.com. It is not available with Zero Data Retention, the HIPAA configuration or customer-managed encryption keys ([Claude Approvals](https://code.claude.com/docs/en/approvals.md), read 2026-12-23). Costroid needs no Claude plan.

## What each check reads

| | `Claude Approvals` | `costroid` |
| --- | --- | --- |
| Question | Who has to approve this change? | What did the agent's run cost, and is that within the budget? |
| Rules | `.claude/approvals.yml` on the default branch | `costroid.yml` on the base branch |
| Reads | The files and lines changed, the authors, the approvals, the target branch, the repository's visibility, and a model's answers | The run's tokens, priced from a dated catalog |
| Blocks a merge | When it is required and its policy is enforced | When it is required and the run is over a limit, after the warn-only period |

## Neither reads the other

A rule in Claude Approvals cannot read Costroid's result. Anthropic's page says: "A condition can't read CI results, so keep CI as its own required check in GitHub" ([Claude Approvals](https://code.claude.com/docs/en/approvals.md), read 2026-12-23). So `.claude/approvals.yml` cannot ask for a second person when a run cost more than USD 5.

Costroid does not read Claude Approvals either. An approval there does not turn a failed `costroid` check neutral. [`docs/approval.md`](approval.md) has the approval that does.

A policy can start Code Reviews and other model runs, which Anthropic bills to your organization's usage credits ([What Approvals costs](https://code.claude.com/docs/en/approvals-setup.md#what-approvals-costs), read 2026-12-23). They run outside your workflow, so Costroid's figure for the pull request leaves them out.

## The rules for the change

Save this as `.claude/approvals.yml`. It asks for one person who is not an author of the pull request, on every file:

```yaml
version: 1
mode: observe
rules:
  - purpose: "One person who did not write the change approves it."
    paths: ["**"]
    nested: inherit
    verdict:
      claude: comments
      seats: [{ count: 1, from: [humans, "!pr/authors"] }]
```

`**` takes in `costroid.yml` and `.github/workflows/`. That matters to the cost check, because [anyone who can push a branch can edit the workflow there](required-check.md#what-a-required-check-holds-against) and post a `costroid` check of their own. With this rule, another person has to approve that edit before it merges.

`mode: observe` shows what the policy would decide and blocks nothing. Delete the line to enforce it, and follow Anthropic's steps for the pull requests that are already open ([Set up Claude Approvals](https://code.claude.com/docs/en/approvals-setup.md#enforce-your-policy-and-require-claude-approvals)). With this file, Code Review normally stops its automatic reviews. To keep them, and pay for them, add `advisory: [claude/code_review]` to the rule.

## The rules for its cost

Save this as `costroid.yml`:

```yaml
policy:
  run_budget_usd: 5
  pr_budget_usd: 20
```

A run over USD 5, or a pull request whose runs add up to more than USD 20, warns in the [warn-only period](policy.md#the-warn-only-period) and fails after it. [`docs/policy.md`](policy.md) has the other limits, and [`docs/recipes.md`](recipes.md) the workflow that posts the check.

## Require both

Merge both files. Open a pull request and wait until each check has posted once, because a required check that never posts blocks the merge. Then save this as `ruleset.json`:

```json
{
  "name": "The change and its cost",
  "target": "branch",
  "enforcement": "active",
  "conditions": {
    "ref_name": { "include": ["~DEFAULT_BRANCH"], "exclude": [] }
  },
  "rules": [
    {
      "type": "required_status_checks",
      "parameters": {
        "strict_required_status_checks_policy": false,
        "required_status_checks": [
          { "context": "Claude Approvals", "integration_id": 1236702 },
          { "context": "costroid", "integration_id": 15368 }
        ]
      }
    }
  ]
}
```

An administrator of the repository creates it:

```sh
gh api repos/{owner}/{repo}/rulesets --input ruleset.json
```

`integration_id` names the app a check has to come from. `1236702` is the Claude app ([Set the source](https://code.claude.com/docs/en/approvals-setup.md#set-the-source-that-github-accepts-for-claude-approvals), read 2026-12-23). `15368` is GitHub Actions, which posts `costroid` from the recipes. If your ledger's own [GitHub App](github-app.md) posts it too, from the approve button, leave `integration_id` out of the `costroid` line, so that GitHub accepts both.

To click instead, follow [Require it](required-check.md#require-it) and add both names in step 5.

Costroid has not run in a repository with Claude Approvals. This page is read from Anthropic's documentation.
