# Accept a cheaper setting on its line

On a GitHub pull request that changes Terraform or OpenTofu files, a report can put a [cheaper setting](infrastructure.md#cheaper-settings) on the changed line, as a suggestion. A person with write access commits it with a press. It is off until `costroid.yml` on the base branch asks for it:

```yaml
comment:
  suggestions: true
```

The suggestion says what the change saves:

```markdown
`type` set to `gp3`, `iops` to `3600` and `throughput` to `250` costs USD 16.12 a month less at list price. It keeps the IOPS and the throughput that `gp2` gives at this size ([page](https://docs.aws.amazon.com/ebs/latest/userguide/general-purpose.html)). The volume can stay in use. On an instance type of a previous generation AWS can need the instance stopped or the volume detached.
```

Under it stand the lines as they would read, in the form of `terraform fmt` where the file is in it already:

```hcl
  type              = "gp3"
  iops              = 3600
  throughput        = 250
```

As long as `costroid.yml` does not mention `comment.suggestions`, a comment that names a setting which could stand on its line says so under its list:

```markdown
`comment.suggestions: true` in `costroid.yml` puts one of these on its line, to accept with a press ([page](https://docs.costroid.com/suggestions)).
```

`suggestions: false` leaves that line out.

The recipes need no change and no new permission for it: the report's `pull-requests: write` covers a suggestion.

## It can hold a merge back

Where a branch protection rule or a ruleset asks for resolved conversations, an open suggestion counts as one. Accept it or resolve it, and the merge is free again. The check's verdict never reads it.

## When there is none

Costroid suggests `gp2` to `gp3` alone, for an `aws_ebs_volume` and for the root volume of an `aws_instance`, because that change leaves nothing to look at first. A suggestion is made only for a setting that the comment names, and only where one change of the file is the whole of it. There is none in these cases:

- The block is in a module, which other configurations can use too.
- The value is not written as plain text: it comes from a variable, a local value or a condition, or a `dynamic` block makes it.
- The block makes several resources with `count` or `for_each`, and not all of them would take the same settings.
- `ignore_changes` names the setting, or another expression of the directory reads it.
- The directory holds a file in JSON, a `.tofu` file or an override file, any of which can change the block from elsewhere.
- The line is outside what the pull request shows, or its file is not the same at the pull request's newest commit as in the plan. That is so when the base branch changed the file since.
- The plan is of another workspace too, and the two do not take the same settings.
- The plan has no `.tf` files beside it. The action looks for them in the directory of `infrastructure-plan`, so give it the saved plan or its JSON where Terraform wrote it. A step that runs `costroid infra estimate` on a plan's JSON elsewhere names the directory in `COSTROID_PLAN_DIRECTORY`. A directory of plans, as Terragrunt writes one, gets no suggestions.
- The pull request comes from a fork, or the comment withholds amounts.

The comment names the setting in each of these cases, as it does without suggestions.

## A file that a program writes

A file that says at its top that a program generated it gets no suggestion. A generated file that does not say so gets one, and the program undoes the change the next time it writes the file. Leave its resources out by address under [`comment.cheaper_settings`](infrastructure.md#leave-one-out).

## After the first one

One pull request gets three suggestions at most, and those of one report come in one review. The same setting is never suggested twice, also after somebody resolved or deleted the comment.

When a later push changes the size, the report writes the new values into the comment that is there. When the setting is changed or the suggestion no longer fits, the comment says that Costroid took it back.
