# Fail a merge request's pipeline on its cost

On GitLab, `costroid report` posts one note on the merge request and no check. With the gate on, the report's exit code carries the verdict, and a run that breaks the policy on the base branch fails the pipeline. The gate is off until you set one variable. [`docs/recipes.md`](recipes.md#gitlab-ci) sets up the template first.

The same gate holds [the infrastructure a merge request changes](gitlab-infrastructure.md), with no agent.

## Turn it on

1. On the base branch, set the budget and end the warn-only period in `costroid.yml`:

   ```yaml
   policy:
     run_budget_usd: "5"
     enforce: true
   ```

   On GitLab the report cannot read when the template reached the base branch, so without `enforce: true` the warn-only period never ends, and a run over its budget exits 3, not 1.

2. Set the CI/CD variable `COSTROID_GATE` to `true` on the project. Any value that is not empty turns the gate on. Leave it unprotected: a protected variable reaches a merge request pipeline only when [both branches are protected](https://docs.gitlab.com/ci/pipelines/merge_request_pipelines/) (read 2026-11-01), so an ordinary branch would run without the gate.

3. Turn on **Pipelines must succeed** under **Settings > Merge requests > Merge checks**. Without it, a failed pipeline does not stop the merge. "The setting requires the existence of a successful pipeline, not the absence of failed pipelines" ([Auto-merge](https://docs.gitlab.com/user/project/merge_requests/auto_merge/), read 2026-11-07).

With `COSTROID_GATE` set, the template's `costroid:report` job runs `costroid report --exit-on-verdict`. Without it, the job runs without the flag, is allowed to fail on any exit code, and never fails the pipeline.

## Exit codes

| Verdict   | Exit code | The pipeline                           |
| --------- | --------- | -------------------------------------- |
| `success` | 0         | Passes                                 |
| `neutral` | 3         | Passes, and the job shows a warning    |
| `failure` | 1         | Fails                                  |

The report's last line names both: `costroid: the verdict is failure, so the report exits 1`.

The template sets `allow_failure: exit_codes: [3]` on the report's job. GitLab's rule: "The job is `allow_failure: true` for any of the listed exit codes, and `allow_failure` false for any other exit code" ([`allow_failure:exit_codes`](https://docs.gitlab.com/ci/yaml/#allow_failureexit_codes), read 2026-11-07). The rule without the gate sets `allow_failure: true`, and "the rule-level `rules:allow_failure` overrides the job-level `allow_failure`" ([`rules:allow_failure`](https://docs.gitlab.com/ci/yaml/#rulesallow_failure), read 2026-11-07). `costroid lint-recipes` refuses any list but `[3]` on the report's job, because a 1 in it would let a failure verdict pass as a warning.

Any other exit code fails the pipeline while the gate is on. The template's install step exits 1 when it cannot download the release or the signature does not verify, and a flag the report cannot read exits 2.

## What concludes neutral

- A rule that fails while the warn-only period runs. Step 1 ends the period.
- A run within every limit. The agent's job wrote the rows, and a figure from them can show that a run went over a limit, never that it stayed under one. So with the template a run within its budget concludes `neutral`, not `success`, and its job shows a warning. [`docs/policy.md`](policy.md#from-the-rules-to-the-conclusion) has the table. An infrastructure plan is `neutral` too, and where the project runs no agent its job [passes with no warning](gitlab-infrastructure.md#the-exit-code-of-the-report).
- No rule set in `costroid.yml`.
- A rule against earlier runs that found too few of them, or a total that could not be read whole. [The next section](#budgets-over-more-than-one-run) says where they come from.
- A report that could not reach GitLab: no token, no merge request, or a fork's pipeline. It posts nothing, has no verdict, and exits 3. A line above the last one says why.

The verdict does not wait on the note. When GitLab refuses the note, the report still exits on its verdict.

## Budgets over more than one run

`pr_budget_usd`, `max_increase_usd`, `max_increase_percent`, `max_p95_factor` and `monthly_budget_usd` work here as on GitHub, with the same token. Costroid's note lists the runs reported on its merge request in a last line that GitLab does not show, and the report reads those lists. [`docs/policy.md`](policy.md#earlier-runs-on-gitlab) says what each rule reads and what it cannot see.

Do not delete the note or its last line. The runs it lists then stop counting.

## What a merge request can change

The report reads `costroid.yml` at the head of the base branch when it runs, through GitLab's API, never at the merge request's head. A merge request that raises its own budget or removes `policy.enforce` does not change its own verdict. [`docs/policy.md`](policy.md#settings-come-from-the-base-branch) says how the head is found.

The pipeline's definition is another matter. A merge request pipeline runs "on the contents of the source branch only and ignore[s] the content of the target branch" ([Merge request pipelines](https://docs.gitlab.com/ci/pipelines/merge_request_pipelines/), read 2026-11-07). A merge request that edits `.gitlab-ci.yml` or the template it includes can drop the report's job or its exit code. Read every change to those files before you merge it.

## GitHub

GitHub's `costroid` check concludes `failure` on its own, so `--exit-on-verdict` does nothing there. The report warns and exits 0. [`docs/required-check.md`](required-check.md) says how to require the check.

## Tested so far

On 2026-11-09 the template ran end to end on a self-managed GitLab CE 19.5.1 (the image `gitlab/gitlab-ce:19.5.1-ce.0`, pushed 2026-10-21) with GitLab Runner 19.5.1 (`gitlab/gitlab-runner:ubuntu-v19.5.1`, pushed 2026-10-22), both in Docker. `go test -tags gitlab ./e2e/gitlab` runs it again. The report's token and the gate were set as this page and [`docs/recipes.md`](recipes.md#give-the-report-a-token) say, with a project access token of the Reporter role, and **Pipelines must succeed** was on. The base branch's `costroid.yml` set `run_budget_usd: "0.01"` and `enforce: true`, and the merge request carried the label `costroid-agent`.

- The report's job ran in `.post`, posted one note, and exited 1 on the recorded run's USD 0.0391529. The pipeline failed, and GitLab refused the merge.
- A second push ran the pipeline again. The report edited its note and added none.
- After the base budget was raised to USD 1, a third push ran it again. The report concluded neutral and exited 3. The job failed with `allow_failure` set, which GitLab shows as a warning, the pipeline passed, and the merge request merged.

On 2026-12-07 a second run used the same two images and GitLab Runner's helper image for the Docker executor (`gitlab/gitlab-runner-helper:x86_64-v19.5.1`, pushed 2026-10-22). The same command runs both, in about 11 minutes together. GitLab answered on HTTPS, with a certificate from an authority the test makes, and the runner used the Docker executor. GitLab, the runner's jobs and a mirror sat on a Docker network with no route out of it and no address on the machine that ran them. The mirror was filled first, on that machine, by the commands [`docs/mirror.md`](mirror.md#fill-the-mirror) gives, and `COSTROID_MIRROR` named it. The template ran as it ships, with only the agent's script changed to copy the recorded rows.

- Both jobs ran in the template's default image and installed the release the template pins from the mirror. cosign checked the signature on `SHA256SUMS` against the mirror's copy of Sigstore's trusted root, with no network, and each job's log reads `Verified OK`, then `costroid: installed <version> from <mirror>/v<version>, checked by its signature`.
- The mirror served cosign, `SHA256SUMS`, its signature, the trusted root and the binary to each job, and nothing else.
- The report's job reached GitLab over HTTPS, posted one note, and exited 1 on the recorded run's USD 0.0391529. The pipeline failed.

On 2026-12-29 a third run used the first run's two images and layout, and held the budgets over several runs. The base branch's `costroid.yml` set `pr_budget_usd: 0.07`, `monthly_budget_usd: 0.1` and `enforce: true`. Every run handed on the recorded rows of USD 0.0391529 again, under row ids of its commit.

- The second run of a merge request failed on the merge request budget, with the first run read from Costroid's own note.
- The next run, on another merge request, failed on the monthly budget, with the runs of the first merge request counted.
- After both budgets were raised to USD 9 and the first merge request had merged with three runs, the P95 rule found those three. It needs 20. The note stated USD 0.1957645 for the month's five runs.

None of the runs covered:

- An agent. The agent's job copied recorded rows, `cmd/costroid/demo/rows.jsonl`, instead of running Claude Code or Codex, so the agent's own install from npm did not run either.
- gitlab.com: its shared runners, its Free tier's token rules, and the namespace id the comment's account link names there.
- Premium and Ultimate features: protected environments and merged results pipelines.
- The `costroid:ingest` job, which needs a ledger, the `costroid:connect`, `costroid:export` and `costroid:merged` jobs, which need Costroid Platform, and a fork's merge request.
- A runner on arm64. The template installs `costroid-linux-amd64` alone.

The first run's jobs ran a binary built from the checkout, on a shell runner, with GitLab at `http://127.0.0.1`. It alone covered the gate across three pushes: an edited note, and a merge after the base budget was raised. The second ran one pipeline.
