# Price infrastructure from any build system

Your repository is on GitHub, GitLab or Azure Repos, and something else plans it: Jenkins, Atlantis, or a build system of another make. Costroid prices the plan there too, and writes one comment on the pull request: what the month will cost, and what the change adds. It runs no coding agent, reads no model key and deploys nothing.

Nobody has run this on a Jenkins server yet. It ran on a real Atlantis server, with recorded plans and a recorded GitHub. [What was tested](#tested-so-far) has the details.

- [Jenkins](#jenkins) takes a file that `costroid init` writes.
- [Atlantis](#atlantis) takes one step after each plan and one hook after them all, in the server's own configuration.
- [Any other build system](#any-other-build-system) runs two commands, and states two things.
- [The token](#the-token) lists the least right on each host.
- [What the comment says](#what-the-comment-says) lists what you read, and the exit code beside it.

On GitHub Actions, GitLab CI and Azure Pipelines, use their own recipes: [GitHub's](infrastructure.md#price-a-plan-with-no-agent), [that of a GitHub Enterprise Server](github-enterprise-server.md), [GitLab's](gitlab-infrastructure.md) and [Azure DevOps's](azure-devops.md).

## Jenkins

[`recipes/Jenkinsfile`](../recipes/Jenkinsfile) is a declarative pipeline for a Multibranch Pipeline job. You need a repository on GitHub or GitLab, that host's branch source plugin in Jenkins, an agent on Linux x86-64 with `git`, `curl` and `unzip`, and `costroid` on your own machine as [`docs/install.md`](install.md) installs it. Costroid knows of no Jenkins plugin that finds the pull requests of Azure Repos.

1. In a clone of the repository, on the default branch, let `init` write the pipeline:

   ```sh
   costroid init --ci jenkins
   ```

   It writes `costroid.jenkinsfile`, and a `costroid.yml` that sets nothing yet. A `Jenkinsfile` you have stays as it is.
2. Commit both to the default branch and push.
3. In Jenkins, add [a token that can comment](#the-token) as a Secret text with the ID `costroid-token`. The credential of a GitHub App works in its place, with the permissions strategy that passes on all of the installation's.
4. Create a Multibranch Pipeline for the repository. Set its script path to `costroid.jenkinsfile`, and let it discover the pull requests of the repository itself.
5. On a new branch, save the `main.tf` of [the infrastructure guide](infrastructure.md#a-first-figure) as `infra/main.tf`. If `init` found a directory of yours, set `TF_DIRECTORY` to `infra` for this first try. The file plans a server and a NAT gateway with no AWS account.
6. Push the branch and open a pull request.

The stage `Price the change` plans the file and prices it from AWS's public price list. The stage `Comment on the pull request` then writes the comment, which opens with the month and the change. The next push edits it.

`costroid doctor` reads the file in your clone. It names a pin that is no release, a directory your repository does not hold and a credential that is still the example's. It reads nothing in Jenkins.

### Your own repository

- **The directory.** Set `TF_DIRECTORY` to the directory you run `terraform` in. `init` writes the ones that hold Terraform, apart from modules, examples and tests, and says `infra` where it finds none. For several, put commas between them, as in `environments/dev, environments/prod`. The stage plans one after another, and one comment states them all. A plan that fails leaves the others their figures, and the comment names it. The directories share one copy of each provider, for the time of the build. An agent with a cache of its own in `TF_PLUGIN_CACHE_DIR` uses that one. The stage uses the `terraform` or `tofu` the agent holds, or installs the Terraform it pins. Where your repository runs OpenTofu, `init` sets `TERRAFORM_DISTRIBUTION` to `opentofu`, and the stage takes `tofu` alone: the one the agent holds, or the one it pins. The plan runs with `-lock=false`, so it takes no lock and writes no state.
- **Terragrunt.** Where the repository holds a `terragrunt.hcl`, `init` sets `COSTROID_PLAN` to `terragrunt`, and the stage reads no `TF_DIRECTORY`. It plans the units that differ from the target branch, and those the pull request removes. One comment states the sum of them all, and its table names the unit beside each resource. The stage installs the Terragrunt it pins, or uses the `terragrunt` the agent holds. Let the job fetch the target branch too, as it does when it builds the merge of the two. [The guide's part on Terragrunt](infrastructure.md#terragrunt) has the command, and says what a unit that fails does.
- **The credential of your cloud.** Add it to Jenkins, and name it in the file's `withCredentials`. That block stands around the one step that plans. Give it [a key that can only read](infrastructure.md#make-a-credential-that-can-only-read). Where the agent has a role of its own, delete the two example lines.
- **A pipeline you have.** Copy the two stages, the third for forks, the `environment` and the install script into your `Jenkinsfile`. The report needs none of the first stage but its `costroid-rows` directory.
- **An agent that reaches only your network.** Set `COSTROID_MIRROR`, as [`docs/mirror.md`](mirror.md) shows, and `COSTROID_PRICES` to [a bundle built elsewhere](gitlab-infrastructure.md#no-price-list-in-reach).

A `costroid-usage.yaml` in the repository's root is read as [the usage file](usage-file.md), which states what a plan cannot, such as the gigabytes a gateway carries. Where the root holds none, the one beside the plan is read, and the comment names the file.

### The result of the build

A change over a limit you set fails the build. When the figures cannot show that a change is within a limit, or you set none, the build passes, the comment says why and the stage is marked unstable. The branch source plugin puts the result of the build on the commit. On GitHub [its name starts](https://github.com/jenkinsci/github-branch-source-plugin) `continuous-integration/jenkins/` (read 2026-12-23). Require that status, and a pull request over its limit cannot be merged. Costroid posts no commit status of its own: anyone who can push could post one under the same name.

Jenkins can build the pull request merged with its target. That merge is a commit your host has never seen, so the pipeline takes the head from the branch Jenkins fetched and states that.

### What each stage can reach

| Stage | Holds | Can change |
| ----- | ----- | ---------- |
| Price the change | The branch's code, and in one step your cloud's credential | What the credential allows: nothing, when it can only read |
| Comment on the pull request | The token and the priced rows. No code and no cloud credential | Costroid's comment, and what else the token allows |

- **The plan stays in its stage.** A plan can hold passwords, so it is written beside the workspace in a directory only its own user can read, priced there and deleted. Jenkins keeps the priced rows, two notes and the commit, for the time of the build.
- **Who can reach the credential.** Planning runs what the branch says: providers, modules and external programs. Whoever can push a branch can also change this file, and use every credential the job can. So give the plan a credential that can only read, and keep the credentials of other jobs out of this job's folder. [Jenkins' page on multibranch pipelines](https://www.jenkins.io/doc/book/security/securing-org-folders-and-multibranch-pipelines/) says how (read 2026-12-23).
- **An agent that keeps its disk.** What a plan leaves there can wait for the stage that holds the token. Give the second stage an agent that starts fresh.
- **A fork.** The pipeline runs no plan for one and posts nothing, and the build says so. For a fork whose author the job does not trust, Jenkins takes the file from the target branch, so a stranger cannot take the condition out.

## Atlantis

[`recipes/atlantis.yaml`](../recipes/atlantis.yaml) is for a server you run. It is part of [the server's own configuration](https://www.runatlantis.io/docs/server-side-repo-config.html), and not the `atlantis.yaml` of a repository. Each project of a pull request is priced after its plan, and one hook then writes one comment for all of them.

1. Put `costroid` into the server's image. Atlantis 0.50.0 is the one the recipe was written for:

   ```dockerfile
   FROM ghcr.io/runatlantis/atlantis:v0.50.0
   COPY --from=ghcr.io/costroid/costroid:1.0.0-alpha.79 /usr/local/bin/costroid /usr/local/bin/costroid
   ```

2. Save the recipe as the file `--repo-config` names, or merge it into the one you have. In place of `/.*/`, name your repositories.
3. Start the server. It comments with Atlantis' own token. To give Costroid another, set `GITHUB_TOKEN`, `COSTROID_GITLAB_TOKEN` or `COSTROID_AZURE_TOKEN` in the server's environment.
4. Open a pull request that changes a `.tf` file, or comment `atlantis plan` on one.

A GitHub App's server has no token to hand on, so set `GITHUB_TOKEN` there. The recipe knows Atlantis on GitHub, GitLab and Azure DevOps, and no other host.

### Many projects, one figure

- **Planned again.** A project's newest plan replaces its earlier one at the same commit, whether a push, `atlantis plan` or `atlantis plan -d <directory>` asked for it. The others stay.
- **At the same moment.** Each project has a file of its own, so parallel plans lose nothing.
- **A plan that never came.** When one project fails, or another pull request has locked it, the comment says that an estimate is missing and calls nothing within its limit. The hook learns that from Atlantis' own status, `atlantis/plan`, which covers every project of the pull request. If you set `--vcs-status-name`, set it by its variable, `ATLANTIS_VCS_STATUS_NAME`, so the hook sees it.
- **Where the rows stay.** In `costroid` under `ATLANTIS_DATA_DIR`, for 90 days. If you name the data directory by `--data-dir`, or run more than one replica, set `COSTROID_STATE` to a directory that is kept as Atlantis' data is.
- **The table.** With more than one project, each resource stands beside the project it is in: the name in `atlantis.yaml`, or else its directory, and the workspace when it is not `default`.
- **A push that leaves nothing to plan.** The comment of an earlier commit then says that no project was planned, and its figures go. A pull request that never had a comment gets none.

### The hook's result

The hook's result is a status of its own on the commit, `atlantis/post_workflow_hook: Costroid`. A change over a limit you set fails it. One that cannot be shown to be within a limit passes, because the comment says why. When nothing could be posted, it fails. Require that status, and a pull request over its limit cannot be merged. It does not stop `atlantis apply` unless you also set [the apply requirement](https://github.com/runatlantis/atlantis/blob/main/runatlantis.io/docs/command-requirements.md) `mergeable`.

### What Atlantis cannot keep apart

Atlantis runs the plan, the step and the hook in one container, as one user, with the server's whole environment. So code that runs in a plan can read the cloud credential the server applies with, the token it comments with and any token you give Costroid. That is so without Costroid. With it, a figure and a verdict on Atlantis are as true as every branch that server plans, and no required status changes that.

[Atlantis' own page on security](https://www.runatlantis.io/docs/security.html) names what helps: no public repositories, no `--allow-fork-prs`, `--repo-allowlist`, a webhook secret, and providers built into the image (read 2026-12-23). Leave `allow_custom_workflows` off, so that no branch writes a workflow of its own. Costroid comments on no pull request from a fork, but Atlantis has planned it by then.

## Any other build system

Two commands are the whole check. Run them in the build of a pull request, after `terraform plan`:

```sh
terraform show -json plan.tfplan >plan.json
costroid infra estimate --plan plan.json --replace --out costroid-rows.jsonl
costroid report --rows costroid-rows.jsonl --exit-on-verdict \
  --pull-request "$PULL_REQUEST_URL" --commit "$HEAD_COMMIT"
```

What the build must state:

| What | How | Where it comes from |
| ---- | --- | ------------------- |
| The pull request | `--pull-request`, or `COSTROID_PULL_REQUEST` | The address of its page, as a browser shows it |
| The commit that was planned | `--commit`, or `COSTROID_HEAD_COMMIT` | The full id of the head commit. Many systems build a merge of the pull request with its target. That is another commit, and is refused |
| The token | `GITHUB_TOKEN`, `COSTROID_GITLAB_TOKEN` or `COSTROID_AZURE_TOKEN` | [The token](#the-token). Only the one of the address's own host is read |
| A plan that failed | `costroid infra estimate --unavailable plan_failed --replace --out <file>`, with `--project` where there are several | Your script, when `terraform plan` ends in an error. The comment then says so |

The address says which host it is:

| Host | The address |
| ---- | ----------- |
| GitHub, and GitHub Enterprise | `https://github.com/<owner>/<repository>/pull/<number>` |
| GitLab, and a server of your own | `https://gitlab.com/<group>/<project>/-/merge_requests/<number>`. A GitLab below a path, such as `https://example.com/gitlab`, is not read yet |
| Azure Repos, and Azure DevOps Server | `https://dev.azure.com/<organization>/<project>/_git/<repository>/pullrequest/<number>` |

Costroid asks the host for that pull request before it writes anything. It must be open, its head must be the commit you state, and it must not come from a fork. Otherwise nothing is posted and a line says which of the three it was, so a wrong number seldom reaches another team's pull request. A build that a newer push has overtaken posts nothing, and the newer one speaks. The limits are read from the `costroid.yml` of the target branch the host names, and no setting of the build can change them.

- **Keep the two commands apart where you can.** A plan runs the branch's code. Run the report in a job of its own that holds the token and no code, and hand it the rows file with the notes beside it, `costroid-rows.*`.
- **Several projects.** Give each a file of its own in one directory, `rows/network.jsonl` and `rows/shop.jsonl`, and name the directory: `--rows rows`. Name the project as well, with `--project network`, and the comment names it beside each resource. The comment is of their sum, and shows the largest [cheaper settings](infrastructure.md#cheaper-settings) of them all. A project planned again replaces its own file, because of `--replace`.
- **A project whose estimate never ran.** The report cannot know of it from the files. Write the `--unavailable` note before each plan, and let the estimate replace it. If your system leaves a commit status that passes when every plan ended well, name it with `--plan-status`, and the report reads it from the host.
- **A push that leaves nothing to plan.** A pull request can drop its last infrastructure change, and the figures of the commit before would then stand. Run the report all the same, on a directory that is empty: `--rows rows`. An earlier comment then says that no project was planned. With `--plan-status` and a status that passed, the report exits 0. Without it, `costroid infra estimate --unavailable no_project --replace --out <file>` says the same for a report of one file, and it exits 3. Leave the path filter off the job that reports, or an earlier comment stands. For a job that looks at the change itself, use the `git diff` of [Plan only when the infrastructure changes](infrastructure.md#plan-only-when-the-infrastructure-changes).
- **On GitHub Actions** the two flags are refused, because the job's own event names its pull request. On GitLab CI and Azure Pipelines they win over the job's own variables, which serves a repository on another host.

### Price another kind of plan

`--plan` reads more than Terraform's JSON. In the Jenkins file, put the commands in place of the ones in the step that plans, and leave their output at `$private/plan.json`:

| You deploy with | What writes the file |
| --------------- | -------------------- |
| Pulumi | [`pulumi preview --json --show-sames`](infrastructure.md#estimate-a-pulumi-stack) |
| CloudFormation, SAM or the CDK | [`aws cloudformation describe-change-set`](infrastructure.md#estimate-a-cloudformation-sam-or-cdk-stack) |
| Bicep or ARM | [`az deployment group what-if`](infrastructure.md#estimate-a-bicep-or-arm-deployment) |

Atlantis plans Terraform and OpenTofu.

## The token

| Host | The least right |
| ---- | --------------- |
| GitHub, a fine-grained personal token | Contents, read. Pull requests, read and write. For `--plan-status`, as on Atlantis, Commit statuses, read |
| GitHub, a GitHub App | The same, and Checks, read and write: Costroid then posts its `costroid` check too, which a branch can require |
| GitLab, a project access token | The Reporter role and the `api` scope |
| Azure DevOps, a personal token | Code, read, and PR threads, read and write |

GitHub takes a check from an App alone, so with a personal token the exit code is the gate and the comment stands without a check. [`docs/permissions.md`](permissions.md#every-call) lists each call.

The token goes to the host in the address and to no other, over https, and follows no redirect.

## What the comment says

`costroid report --exit-on-verdict` ends with the verdict:

| Exit code | What happened |
| --------- | ------------- |
| 0 | Every plan was priced whole and is within every limit you set, or the status `--plan-status` names passed and no project was planned |
| 1 | The change is over a limit |
| 3 | The comment is posted, and nothing shows that the change is within a limit: you set none, a plan failed or leaves resources out, or a price could not be read |
| 125 | Nothing was posted, and the line on standard error says why |
| 2 | The command line is wrong |

Without the flag a report that posted its comment exits 0, whatever it says. [The exit code of the report](gitlab-infrastructure.md#the-exit-code-of-the-report) lists what keeps a plan at 3. Set the limits in `costroid.yml`, as [a budget for the month](infrastructure.md#the-policy) or [a limit on what a change adds](infrastructure.md#hold-what-a-change-adds):

```yaml
policy:
  infrastructure_increase:
    amount: 200
    currency: USD
  enforce: true
```

## Tested so far

Tests in the repository run with every change to Costroid, and hold the journey of a pull request against recorded servers of GitHub, GitLab and Azure DevOps, with no build system's variables set: a first comment, an edit on the second push, a plan that failed, a change over its limit, a closed pull request, another commit and a fork.

- **Jenkins.** On 2026-12-23 the file ran whole in [Jenkinsfile Runner](https://hub.docker.com/r/jenkins/jenkinsfile-runner), the Jenkins project's own image that runs one pipeline and ends, with a recorded plan and a recorded GitHub. Seven cases passed: within a limit, over it, with none set, a build of the merge, a plan that failed, a newer push and a fork. Costroid's own binary stood in for the install from a release. Nobody has run it on a Jenkins server with a Multibranch Pipeline.
- **Atlantis.** On 2026-12-23 the recipe ran on a real Atlantis 0.50.0 server, in its own image. GitHub was recorded, and a script stood in for Terraform. It held two pull requests that share a project: two projects within a limit, one of them planned again, a project the other pull request had locked, a plan that failed, and a change over its limit. `go test -tags atlantis -v ./e2e/atlantis` runs it again. Nobody has run it with a real cloud and a real GitHub.
