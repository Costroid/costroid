# Price a repository of many Terraform directories

A repository can hold a directory for each team, region or environment. In one with more than ten plans, a pull request plans the ones it changes, and one comment states them all.

`costroid init` writes the workflow and the list, on GitHub, [GitLab](gitlab-infrastructure.md#several-directories) and [a GitHub Enterprise Server](github-enterprise-server.md#more-than-ten-directories). A repository of ten plans or fewer needs no list: [a job for each](infrastructure.md#several-directories) plans it.

## A line for each project

From three projects on, the comment holds a table with what the change adds to each one's month or takes off, and the month after it:

```markdown
| Project | Change a month, and the month after it | Basis |
| --- | --- | --- |
| `app-02` | -USD 90.00, to USD 164.27 | Estimated |
| `app-04` | +USD 40.00, to USD 164.27 | Estimated |
| `app-12` | +USD 12.00, to USD 164.27 | Estimated |
| `app-11` | +USD 11.00, to USD 164.27 | Estimated |
| `app-10` | +USD 10.00, to USD 164.27 | Estimated |
| `app-09` | -USD 9.00, to USD 164.27 | Estimated |
| `app-08` | +USD 8.50, to USD 164.27 | Estimated |
| `app-07` | +USD 7.00, to USD 164.27 | Estimated |
| `app-06` | -USD 6.00, to USD 164.27 | Estimated |
| `app-03` | +USD 3.00, to USD 164.27 | Estimated |
| `broken` | Plan failed |  |
| `zone` | Not planned |  |
| 2 more projects | +USD 1.50, to USD 328.54 | Estimated |
```

The largest change comes first, up or down. Ten lines show a figure each, and one line sums the rest of each currency. A project with two currencies has a line for each, and no line adds them. One that has no figure keeps its line, with the word for why and no amount. A comment whose amounts are withheld has no such table.

## The list

On GitHub, a first job, `changed`, starts the plans that a pull request changes:

```yaml
env:
  PLANS: |
    - directory: network
    - directory: app
      environment: prod
      plan: -var-file=prod.tfvars
    - directory: app
      environment: dev
      plan: -var-file=dev.tfvars
```

An entry holds what an entry of the [matrix](infrastructure.md#several-directories) does. The job checks out two levels of history and runs this command, which prints the entries for the matrix as JSON:

```sh
git diff --no-renames --name-only -z HEAD^1 HEAD |
  costroid infra changed --plans plans.yml --files - --out costroid-rows.jsonl
```

With `--workflow` and the path of the workflow, a change to that file or to `costroid.yml` runs every plan of the list. `init` writes it, so the first pull request has a figure. With `--deployments` and a file that holds the lines of `DEPLOYMENTS`, the command also says [whether the change reaches a cluster](infrastructure.md#beside-a-plan-or-an-agent), and writes `kubernetes.sh` into the directory of `--variables` where it does.

- **What changes a plan.** A file of its directory, of a local module it calls, or a file its `init` and `plan` name. So does a file or a directory the Terraform names by its path, such as `file("${path.module}/../policy.json")`, and what a link leads to. A file of another plan's directory does not, nor one that only another environment is given.
- **More than ten changed.** The run makes ten, those of production first. The comment names up to a hundred of the others and counts the rest, the job's log names them all, and no limit counts as kept. A command of your own takes another number with `--most`.
- **None changed.** No plan runs, the check says so and passes. A comment that an earlier push left says so too, and a pull request with none gets none.
- **What the sum is of.** The plans the pull request changes, and not the whole repository. The comment says how many plans the month leaves out. A budget for the month is held against that sum. While it is not over, the title says so of what the change reaches, and never that the budget is kept. A limit on [what a change adds](infrastructure.md#hold-what-a-change-adds) is exact, because what the change does not reach adds nothing.
- **A new directory.** Add it to the list. The job plans nothing that is not there. The list can hold 128 KB, as Linux allows one variable, which is about 800 plans.
- **A plan it cannot read whole.** Where a file of Terraform does not parse, each pull request counts as a change of the plan, and the log says so.
- **What changed outside Terraform.** A plan compares the whole directory with your cloud. Where somebody changed a resource by hand, the plan of a directory that the pull request touches takes that back, and the figure holds it beside the pull request's own change.

## A file the list does not see

Costroid reads the paths your Terraform writes out. It does not see one that a function builds, as in `format("%s/../policies/%s.json", path.module, var.name)`, nor a file that a script of the plan opens. A change to such a file alone runs no plan. Name the file in the entry, by its path from the plan's directory, under a key of your own:

```yaml
    - directory: live/app
      reads: ../../policies/app/limits.json
```

A change to that file then runs the plan. Put spaces between several files. A directory does not count here, so name each file.
