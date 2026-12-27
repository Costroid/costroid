# Price infrastructure on Azure DevOps

The pipeline [`recipes/azure-pipelines.yml`](../recipes/azure-pipelines.yml) prices the infrastructure a pull request in Azure Repos changes, and writes one comment on it: what the month will cost, and what the change adds. It reads a Terraform or OpenTofu plan, a Pulumi preview, a CloudFormation change set or a Bicep what-if. For [Kubernetes manifests](#kubernetes-manifests), the comment says how much more CPU and memory the change asks the cluster for, and what that costs once `costroid.yml` says where the cluster is. It runs no coding agent, reads no model key and deploys nothing.

Nobody has run it on a real organization yet. [What was tested](#tested-so-far) says what stood in for one.

- [A first figure](#a-first-figure) starts from an empty project and needs no cloud account.
- [Add it to your project](#add-it-to-your-project) has the three settings Azure DevOps needs.
- [Price your own repository](#price-your-own-repository) names what to set for each kind of plan.
- [Sign in to your cloud](#sign-in-to-your-cloud) gives the plan its credential, and [what each job can read and change](#what-each-job-can-read-and-change) says who else can reach it.
- [What the comment says](#what-the-comment-says) lists what you read when a plan fails, or goes over a limit.
- [Azure DevOps Server](#azure-devops-server) and [an agent that reaches only your network](#an-agent-that-reaches-only-your-network) are for closed networks.

## A first figure

You need a project with a repository in Azure Repos, a pool that can run its builds, and `costroid` as [`docs/install.md`](install.md) installs it.

1. In a clone of the repository, on the default branch, let `init` write the pipeline:

   ```sh
   costroid init azure --agent none
   ```

   It writes `.azuredevops/costroid.yml`, and a `costroid.yml` that sets nothing yet.
2. Commit both to the default branch and push.
3. [Add the pipeline to your project](#add-it-to-your-project).
4. On a new branch, save the `main.tf` of [the infrastructure guide](infrastructure.md#a-first-figure) as `infra/main.tf`. If `init` found a directory of yours, set `TF_DIRECTORY` to `infra` for this first try. The file plans a server and a NAT gateway with no AWS account.
5. Push the branch and open a pull request.

The job `Price the change` plans the file and prices it from AWS's public price list. The job `Comment on the pull request` then writes the comment. It opens with what the change adds and the cost of the month. Here both are USD 135.102 by the prices of 2026-12-22, because all of the plan is new. A change to what runs already reads like this:

```markdown
**Infrastructure, estimated: the change adds USD 45.85 a month, to USD 164.27 for 2026-12. No infrastructure limit is set, so this estimate asks nothing of you.**
```

The next push edits the same comment.

To hold a change to an amount, set it in the `costroid.yml` of the default branch, as [a budget for the month](infrastructure.md#the-policy) or [a limit on what a change adds](infrastructure.md#hold-what-a-change-adds):

```yaml
policy:
  infrastructure_increase:
    amount: 200
    currency: USD
  enforce: true
```

A change over the limit then fails the build.

## Add it to your project

Azure Repos does not start a pull request's build from the YAML file. It takes [a build validation policy](https://learn.microsoft.com/en-us/azure/devops/pipelines/repos/azure-repos-git?view=azure-devops) on the target branch (read 2026-12-22). So three things are set in the project, once.

1. **The pipeline.** Under Pipelines, choose New pipeline, then Azure Repos Git, your repository and Existing Azure Pipelines YAML file. Name the default branch and `/.azuredevops/costroid.yml`. Save it. A run you start by hand does nothing, because both jobs wait for a pull request.
2. **The policy.** Under Repos, Branches, open the branch policies of the default branch and add this pipeline under [Build validation](https://learn.microsoft.com/en-us/azure/devops/repos/git/branch-policies?view=azure-devops) (read 2026-12-22). Trigger it automatically. Make it Required, and a change over your limit cannot be completed. Make it Optional, and the failure only shows.
3. **The right to comment.** Under Project settings, Repositories, your repository, [Security](https://learn.microsoft.com/en-us/azure/devops/repos/git/set-git-repository-permissions?view=azure-devops) (read 2026-12-22), select `<project> Build Service (<organization>)` and set Contribute to pull requests to Allow. If the project does not limit the scope of its pipelines' jobs, the account is `Project Collection Build Service (<organization>)`.

Nothing is stored for the third: the build comments with its own token, `System.AccessToken`, which ends with the job. The account also needs Read on the repository, which it has unless someone took it away.

A policy starts no build for a draft pull request. The build starts once the draft is published.

`costroid doctor` reads the pipeline in your clone and names the settings that are still the example's, and a pipeline that needs a credential and names none. It reads nothing in the project, so it cannot tell whether these three are done.

## Price your own repository

The parameter `plan`, at the top of the file, names what the repository deploys with. `costroid init` sets it from the files it finds: `terragrunt` where there is a `terragrunt.hcl`, `terraform` where there are any `.tf` files, then `pulumi`, `bicep` and `cloudformation`, and `kubernetes` where there is none of these. For Terraform and Kubernetes manifests in one repository, it writes [a job for each](#a-cluster-beside-terraform). The variables under it say where:

| `plan` | Set |
| ------ | --- |
| `terraform` | `TF_DIRECTORY`, the directory you run `terraform` in. `init` sets it, or [a matrix of several](#several-directories) |
| `terragrunt` | Nothing. The job plans every unit the pull request changes |
| `pulumi` | `PULUMI_DIRECTORY`, and `PULUMI_STACK` as `organization/project/stack` |
| `cloudformation` | `TEMPLATE_FILE`, `STACK_NAME` and `AWS_REGION`, and `TEMPLATE_BUCKET` for a SAM app or a large template |
| `bicep` | `BICEP_FILE`, `BICEP_PARAMETERS` and `AZURE_RESOURCE_GROUP` |
| `kubernetes` | `DEPLOYMENTS`, a line for each deployment. `init` sets it from [the charts and overlays it finds](#kubernetes-manifests) |

Set them in the file. A pull request's build takes each parameter's default, so change the default. For two stacks, [give the job a matrix](#several-directories). A second pipeline would write to the same comment, and the later build's figures would stand.

- **Terraform.** The job installs the Terraform it pins, or uses the `terraform` or `tofu` the agent holds. Where your repository runs OpenTofu, `init` sets `TERRAFORM_DISTRIBUTION` to `opentofu`, and the job takes `tofu` alone: the one the agent holds, or the one it pins. The plan runs with `-lock=false`, so it takes no lock and writes no state. Azure Pipelines passes a variable to a script under a name in capitals, so `TF_VAR_region` would arrive as `TF_VAR_REGION`. Give your own variables in a `.tfvars` file, or in `TF_CLI_ARGS_PLAN` under `variables`, as `-var region=westeurope`. `TF_CLI_ARGS_INIT` holds what you give `terraform init`, such as `-backend-config=key=prod.tfstate`. The job hands both to Terraform. `init` writes what your files tell it, and names the values that no file gives. The file is in the repository, so write no secret there.
- **Terragrunt.** One job plans the units that differ from the target branch, and those the pull request removes. One comment states the sum of them all, and its table names the unit beside each resource. The job installs the Terragrunt it pins, or uses the `terragrunt` the agent holds, and runs the tool the bullet above describes. It compares the merge that the build checks out with the target branch's side of it, so keep `fetchDepth: 2`. [The guide's part on Terragrunt](infrastructure.md#terragrunt) has the command, and says what a unit that fails does.
- **Modules in a private repository.** The checkout leaves no token behind (`persistCredentials: false`), so `terraform init` cannot fetch a module from another private repository unless you give it a credential for that.
- **Pulumi.** The job runs `pulumi install` and then `pulumi preview`. The agent must hold Pulumi and what your program is written in.
- **CloudFormation.** The job makes a change set, reads it and deletes it. [The guide's notes](infrastructure.md#price-a-cloudformation-stack-on-each-pull-request) on new stacks and parameters hold here too, and so does [its part on large templates and SAM](infrastructure.md#large-templates-and-sam): name a bucket in `TEMPLATE_BUCKET`. For the CDK, build the template in a job of its own with no credential, and hand it on as an artifact.
- **Bicep.** With no parameters file, take out the line that builds it and the `--parameters` line. For ARM templates, take out both `build` lines and name your own files.

A `costroid-usage.yaml` in the repository's root is read as [the usage file](infrastructure.md#the-usage-file), which states what a plan cannot, such as the gigabytes a gateway carries. Where the root holds none, the one beside the plan is read, and the comment names the file.

### Price a plan your pipeline makes

A pipeline of yours may plan pull requests already, with its own agent, its own connection and its own flags. Costroid can price that plan and make none. In the repository, run:

```sh
costroid init azure --agent none
```

Where a file in `.azuredevops` or `.azure-pipelines`, or one whose name starts with `azure-pipelines`, runs `terraform plan` or `tofu plan`, or has a Terraform task with the command `plan`, `init` writes two templates and leaves out the pipeline of Costroid's own:

- `.azuredevops/costroid-own-plan.yml`, from [`recipes/azure-own-plan.yml`](../recipes/azure-own-plan.yml). Its steps price the plan in the job that made it.
- `.azuredevops/costroid-own-plan-report.yml`, from [`recipes/azure-own-plan-report.yml`](../recipes/azure-own-plan-report.yml). Its job writes the comment.

`init` changes no pipeline of yours. It prints the lines that call the two templates, with the name of your job and the file your plan is saved to. Paste them. Where your job saves no plan, `init` says so: add `-out=plan.tfplan` to its `terraform plan`.

- A second run changes nothing. A template that you or an earlier release changed stays as it is until you pass `--force`.
- `--existing PATH` names a pipeline that `init` does not find.
- `--out .azuredevops/costroid.yml` writes the pipeline of Costroid's own, which plans once more. Where that file exists already, `init` stays with it. To change over, delete it first.

Nobody has tried these two on a real organization, or on a server. [What was tested](#tested-so-far) says what stood in for one.

Here is a pipeline whose job is named `plan`. The two `template` entries are what `init` printed:

```yaml
jobs:
  - job: plan
    steps:
      - checkout: self
        persistCredentials: false
      - bash: |
          set -euo pipefail
          terraform init -input=false
          terraform plan -input=false -out=plan.tfplan
        workingDirectory: infra
      - template: /.azuredevops/costroid-own-plan.yml
        parameters:
          plans: infra/plan.tfplan

  - template: /.azuredevops/costroid-own-plan-report.yml
    parameters:
      job: plan
```

- **Your job runs on Linux** on x86-64, with `bash`, `curl`, CA certificates and `sha256sum`. Microsoft's `ubuntu-24.04` has them.
- **A pipeline that has only `steps`** has no job that the report can wait for. Put the steps under `jobs`, in a job with a name, as above.
- **Where several jobs plan,** make them one job with a matrix. The report waits for one job and reads every entry of it.
- **The plan stays in your job.** A plan states each value in the clear, secrets among them, and people who can read the project can download a build's artifacts. So publish none. The step runs `terraform show -json`, or `tofu show -json` where the plan is OpenTofu's, on the file that you saved, and deletes the JSON when it ends. That command reads the provider's files in your job and needs no credential. The artifact that Costroid keeps holds the priced rows, as [below](#what-each-job-can-read-and-change).
- **Costroid's steps are given no credential.** They run beside your plan, so a secret that you give to a whole job as a plain variable reaches them. A connection's task and `env` on your own step do not pass one on.
- **Your pipeline needs the two settings that Costroid's own would.** It runs as [build validation](#add-it-to-your-project) on the target branch, and its build service may contribute to pull requests. In any other build, and for a fork, the steps do nothing.
- **A task that plans.** Where a task of an extension makes the plan, let it save one with `-out`, and name that file in `plans`. `init` reads it from the task's `commandOptions`.
- **Google Cloud.** Its price list needs [a key of its own](infrastructure.md#make-a-google-api-key), which opens nothing in your project. Set `COSTROID_GCP_API_KEY` as a variable of your pipeline and leave it unmarked.
- **A mirror.** `COSTROID_MIRROR`, with the release and its pins, stands in the `env` of the step that installs Costroid, in both files.
- **An agent of your own.** Give the second template your `pool`, as in `pool: {name: my-pool}`.

The first template takes these parameters:

| Parameter | What it says |
| --------- | ------------ |
| `plans` | The file that `terraform plan -out` saved, by its path in the repository, or the JSON that `terraform show -json` writes. It is `$(Agent.TempDirectory)/plan.json` until you set it. It takes several, with a space between. The comment names each by its directory, or by the file where it has another name than `plan.json`, `plan.tfplan`, `tfplan` or `plan` |
| `directory` | Where your job ran `terraform init`. Set it where the saved plan lies in another directory |
| `project` | The plan's name in the comment. In a matrix, give each entry another through a variable, as in `project: $(COSTROID_PROJECT)`. An entry with none is named by its job |
| `prices` | The path of [a bundle of prices](#an-agent-that-reaches-only-your-network) in the repository |
| `cachePrices` | `false` on [an Azure DevOps Server](#azure-devops-server) |

- **A plan that is missing.** Where your step failed, a file that you name is not there, or a saved plan is older than the build, the comment says that there is no estimate and no limit counts as kept.
- **Nothing to plan.** An empty `plans` says so. Where a condition skips your job, no comment is written.
- **The usage file** is read from the repository's root, or from beside the plan where that is a directory of the repository.
- **Other tools.** The file can also hold [a Pulumi preview](infrastructure.md#estimate-a-pulumi-stack), [a CloudFormation change set](infrastructure.md#estimate-a-cloudformation-sam-or-cdk-stack) or [a Bicep what-if](infrastructure.md#estimate-a-bicep-or-arm-deployment).

### Kubernetes manifests

With `plan` set to `kubernetes`, nothing signs in to a cloud, so leave `azureConnection` and `awsConnection` empty. Leave `secrets` empty too, unless a cluster runs on Google Cloud: its price list needs a key. The job runs each command of `DEPLOYMENTS` twice, on the target branch and on the change, and compares what they print. The comment then has the sentence and the table that [the guide on Kubernetes](infrastructure.md#say-what-a-kubernetes-change-asks-for) shows.

```yaml
  DEPLOYMENTS: |
    production helm template shop charts/shop --values charts/shop/values-production.yaml
    staging kubectl kustomize k8s/overlays/staging
```

The first word is the name in the comment, and the rest is the command. `init` finds the Helm charts, their values files and the Kustomize overlays, and reads the `helm` commands of your pipelines. For [a cluster that Flux syncs](infrastructure.md#a-cluster-that-flux-syncs), it writes `costroid infra flux` with the directory of the cluster, and for [a helmfile](infrastructure.md#a-helmfile) `costroid infra helmfile` with the environment. Compare the lines with how you deploy.

- **The agent** must hold what the commands call. Microsoft's `ubuntu-24.04` has `helm`, `kubectl` and `docker`, which runs helmfile's image. Install them on an agent of your own.
- **The price.** State the region of each cluster under `kubernetes` in `costroid.yml`, and the job prices [the volumes, the load balancers and the pods that are billed apart from nodes](infrastructure.md#price-what-is-billed-apart-from-the-nodes), from the same price lists as a Terraform plan. They count in the month, in what the change adds and for your limits. With a `node` too, the comment says [what the room is worth](infrastructure.md#say-what-the-room-is-worth). The job reads the file on the pull request's merge commit. Without them, the comment states no price.
- **Google's price list** needs `COSTROID_GCP_API_KEY`, as [the guide](infrastructure.md#make-a-google-api-key) shows. Put it in a variable group, leave it unmarked, and name the group in the parameter `secrets`. It opens nothing in your project.
- **The manifests stay in the job.** They can hold Secrets. The job writes them to a directory that only its own user can read and deletes it before the artifact is kept. The artifact holds the names, the counts and the sizes of the pods, volumes and load balancers. What Helm and Kustomize print as errors goes to the log.

### A cluster beside Terraform

Where a repository holds the Terraform of a cloud and Kubernetes manifests, `init` writes a pipeline that checks both. One comment states them with one month. The parameter `plan` stays `terraform`, and the file has two more jobs:

- **`changed`** reads which files the pull request changes, and starts the jobs that they reach. [The guide](infrastructure.md#beside-a-plan-or-an-agent) says what counts as a change of each side, and what the comment says of the side that does not run. The matrix of the job `plan` is fixed before the build starts, so where the change reaches one of its plans, all of them run.
- **`kubernetes`** reads [the manifests](#kubernetes-manifests) of `DEPLOYMENTS`. It names no service connection and no variable group, so a chart of the branch never runs beside your cloud's credential. A cluster on Google Cloud needs [a key](infrastructure.md#make-a-google-api-key) for its price list. Put it in a variable group of its own, write the `variables` of this job as a list, and add `- group:` with the group's name.

### Several directories

Many repositories hold a directory for each environment, or for each part of the system. `init` then writes one job for each, up to ten, and names the ones it left out. One comment states them all. The table of the comment names the project beside each resource, and [the limits you set](infrastructure.md#the-policy) hold the sum of all of them.

To list them yourself, take `TF_DIRECTORY` out of the variables and give the job `plan` a matrix. The name of each entry holds letters, digits and underscores:

```yaml
  - job: plan
    strategy:
      matrix:
        dev:
          TF_DIRECTORY: environments/dev
          COSTROID_PROJECT: environments/dev
        prod:
          TF_DIRECTORY: environments/prod
          COSTROID_PROJECT: environments/prod
```

`COSTROID_PROJECT` is the name in the comment, and it keeps the rows of each job apart, so give each entry another. An entry with none is named by its job.

- **Environments.** Where one directory has a file of values or of the state's settings for each environment, `init` writes an entry for each. `TF_CLI_ARGS_INIT` and `TF_CLI_ARGS_PLAN` give Terraform the files, and `COSTROID_PROJECT` is the name in the comment.
- **Workspaces.** `init` puts `TF_WORKSPACE` in each entry where one backend holds the state of every environment. The job fails on a workspace the state does not have, since Terraform would plan all of it as new.
- **Other plans.** A matrix works for the other plans too. Set `PULUMI_STACK`, `STACK_NAME` or `AZURE_RESOURCE_GROUP` in each entry in place of `TF_DIRECTORY`, with the files that go with it, and take them out of the variables.
- **A plan that fails.** The others keep their figures. The comment names the project that has none and why, and no limit counts as kept.
- **How many run at once.** That is what your organization's parallel jobs allow. With one, the plans run one after another.

## Sign in to your cloud

A plan reads your resources and your state, so it needs a credential that can read and change nothing. Three parameters at the top of the file name one. Azure DevOps looks up what they name before a build starts and refuses the build if it is not there, so name only what exists.

| Cloud | The parameter | What it names |
| ----- | ------------- | ------------- |
| Azure | `azureConnection` | An Azure Resource Manager service connection |
| AWS | `awsConnection` | An AWS service connection |
| Any, with a stored key | `secrets` | A variable group |

The first two sign in with a token that ends with the job, so nothing is stored in Azure DevOps. Prefer them.

**Azure.** Under Project settings, Service connections, make one of the type Azure Resource Manager with [the credential Workload identity federation](https://learn.microsoft.com/en-us/azure/devops/pipelines/library/connect-to-azure?view=azure-devops) (read 2026-12-22). A form that makes the identity for you may give it the right to deploy. Look at its roles in the Azure portal: Reader is enough for Terraform and Pulumi, and [Bicep needs one action more](infrastructure.md#make-an-identity-that-can-only-read). Terraform may need [one of two settings](infrastructure.md#make-a-credential-that-can-only-read) with it, which go under `variables` in the file. Set `azureConnection` to the connection's name.

**AWS.** Install [AWS Toolkit for Azure DevOps](https://github.com/aws/aws-toolkit-azure-devops) in the organization, make a service connection of the type AWS, tick Use OIDC and name a role. [AWS's own page](https://aws.amazon.com/blogs/modernizing-with-aws/how-to-federate-into-aws-from-azure-devops-using-openid-connect/) (of 2024-12-17, read 2026-12-22) shows the identity provider and the role's trust policy. The issuer there is `https://vstoken.dev.azure.com/` and your organization's id, the audience is `api://AzureADTokenExchange`, and the subject is `sc://my-organization/my-project/my-connection`. Hold the policy to that whole subject. Give the role `ReadOnlyAccess` for Terraform and Pulumi, or [a policy that cannot deploy](infrastructure.md#make-a-key-that-cannot-deploy) for CloudFormation. Set `awsConnection` to the connection's name, and `AWS_REGION` to your Region.

Microsoft ends that issuer on 2027-07-01 for [connections to Azure](https://devblogs.microsoft.com/devops/retirement-of-azure-devops-issuer-in-workload-identity-federation-service-connections/), where new ones already use another (read 2026-12-22). Its page does not say what that means for AWS, so follow AWS's page before then.

**A stored key.** Make [a variable group](https://learn.microsoft.com/en-us/azure/devops/pipelines/library/variable-groups?view=azure-devops) under Pipelines, Library, mark each secret as one, and set `secrets` to the group's name. The plan reads these names from it, and only these reach it when they are secret:

| Cloud | Names |
| ----- | ----- |
| AWS | `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, and `AWS_SESSION_TOKEN` if there is one |
| Azure | `ARM_CLIENT_SECRET`, and `ARM_CLIENT_ID`, `ARM_TENANT_ID` and `ARM_SUBSCRIPTION_ID`, which are no secrets |
| Google Cloud | `GOOGLE_CREDENTIALS`, the key file's content on one line |
| Pulumi | `PULUMI_ACCESS_TOKEN`, or `PULUMI_CONFIG_PASSPHRASE` where the state is in a bucket of yours, with `PULUMI_BACKEND_URL` |

Google Cloud has no connection that this pipeline signs in with yet, so it takes a stored key. Google's price list needs a key too, `COSTROID_GCP_API_KEY`, which opens nothing in your project. Put it in the group and leave it unmarked. [The guide](infrastructure.md#make-a-google-api-key) shows how to make one.

A Pulumi preview runs your program, so give it [a token that can only preview](infrastructure.md#make-credentials-that-can-only-read).

## What each job can read and change

| Job | Holds | Can change |
| --- | ----- | ---------- |
| `plan`, Price the change | The repository and the cloud's credential | What the credential allows: nothing, when it can only read. For CloudFormation it makes and deletes its change set |
| `report`, Comment on the pull request | The build's token and the plan job's rows. No repository and no cloud credential | Costroid's thread on the pull request. [`docs/permissions.md`](permissions.md#azure-pipelinesyml) lists each call |

**The plan stays in its job.** A plan can hold passwords, and people who can read the project can download a build's artifacts. So no artifact holds the plan. The job writes it to a directory that only its own user can read, prices it there in a step that is given no credential, and deletes the directory. For the same reason `terraform plan` prints nothing to the log but its errors, and a Pulumi preview that fails leaves out what the program said.

What the job does keep:

- As an artifact, for as long as Azure DevOps keeps the build: `costroid-rows.jsonl`, with the names of the priced resources and their cost, and two files with what was left out and what the change does.
- In the log: what the installs print, any error of Terraform's, the names of the parts Costroid left out, and the total.
- In the pipeline's cache: the clouds' public prices, for the day. A pull request's build [writes a cache only its own later builds read](https://learn.microsoft.com/en-us/azure/devops/pipelines/release/caching?view=azure-devops) (read 2026-12-22).

**Who can reach the credential.** Planning runs what the branch says. A Pulumi program, and Terraform's providers, modules and external programs, run beside the credential before anyone reviews them. The build also takes this file from the pull request, so someone who can push a branch can change what the pipeline does with everything it may use. Three things limit that:

- A credential that can only read.
- [An approval or a check](https://learn.microsoft.com/en-us/azure/devops/pipelines/process/approvals?view=azure-devops) on the service connection or the variable group (read 2026-12-22). The build then waits until a person you name lets it go on.
- Permission for this pipeline alone. Do not tick Grant access permission to all pipelines when you make a connection.

On an agent of your own that keeps its disk between jobs, a plan can also leave something behind for the report's job, which holds the token that comments. Use Microsoft's agents, or your own that start fresh for each job.

### A pull request from a fork

Azure Repos allows a fork [inside the same organization only](https://learn.microsoft.com/en-us/azure/devops/pipelines/repos/azure-repos-git?view=azure-devops), and treats its build like any other (read 2026-12-22), so your connections would reach it. The pipeline does not let that happen: for a fork it runs no plan and writes no comment, and the build passes with a warning that says so. `costroid report` refuses such a build too. For an estimate, push the change to a branch of the repository itself.

These conditions are in the file, and a fork can change its own copy. A check on the connection holds there as well.

## What the comment says

| What happened | The comment | The build |
| ------------- | ----------- | --------- |
| The plan was priced, and no limit is set | The month and the change | Passes, with a warning |
| It is over a limit | `Over budget` or `Over limit`, with both amounts | Fails, or passes with a warning in the warn-only period |
| It is within the limits | `Within budget` or `Within limit`, by the job's own figures | Passes |
| It is within a budget for the month, and the change does not reach every plan | `Not over budget in what this pull request changes`, and what the month leaves out | Passes |
| The plan leaves resources out | The month is that of a part, and is never called within a budget | Passes with a warning, or fails when that part alone is over |
| Nothing changes | That there is nothing to price, or that the change adds nothing | Passes, with a warning unless a limit on what a change adds is all that is set |
| No resource could be priced | Which types have no price | Passes, with a warning |
| The plan failed | That there is no estimate, and that the job log says why | Fails |
| The prices could not be read | That there is no estimate, and why | Passes, with a warning |

[The exit code of the report](gitlab-infrastructure.md#the-exit-code-of-the-report) is the same as on GitLab, and that page lists what keeps a plan from passing without a warning. The pipeline turns the exit code 3 into the warning. The warn-only period ends only with `enforce: true`, as on GitLab.

### The thread

The comment is a thread of its own on the pull request. Costroid finds it again by a line it holds, and edits it on each push.

- **Its state.** The thread is active while the change is over a limit, and closed otherwise. If your branch policy checks for comment resolution, an active thread holds the pull request until the change is within its limit or a person resolves the thread.
- **A person resolved it.** The next push edits the text and leaves the thread closed, unless the change is over a limit. Then the thread is active again.
- **A person deleted it.** The next push starts a new one.
- **Another account wrote it.** Where the pipelines' account has changed and Azure DevOps refuses the edit, Costroid leaves that thread as it is and starts one of its own.

### Why the build and not a status

Azure DevOps also has [pull request statuses](https://learn.microsoft.com/en-us/azure/devops/repos/git/branch-policies?view=azure-devops), which a policy can require (read 2026-12-22). Costroid posts none. Any pipeline of the project that may contribute to pull requests can post a status under any name, so a green one would show less than the build does, and it would look like more.

A build that passed is no proof either. The limits are read from the target branch, so a pull request cannot raise its own. But the pull request's own copy of the pipeline runs, so someone can change it to pass. Read each change to `.azuredevops/costroid.yml`, or add its path to [the reviewers a branch requires](https://learn.microsoft.com/en-us/azure/devops/repos/git/branch-policies?view=azure-devops). That is why a plan within its limit reads as the job's own figures.

## Azure DevOps Server

The address of the server is never set by hand. Costroid reads it from the build, `System.CollectionUri`, and calls no other. It asks for version 7.0 of the API, which Azure DevOps Server 2022 has. An older server refuses it.

Two lines of the file change:

- Set `cachePrices` to `false`. [The cache](https://learn.microsoft.com/en-us/azure/devops/pipelines/release/caching?view=azure-devops) is of Azure DevOps Services alone.
- Put `name:` and your pool's name in place of `vmImage`, since a server has no agents of Microsoft's.

`costroid init azure --agent none` knows a server's address by the `/_git/` in the remote.

Nothing here is proven on a server. Two things to look at first: whether your version offers workload identity federation for a connection, which Microsoft's page does not say, and whether the agents trust the server's certificate. Without the first, use a stored key.

## An agent that reaches only your network

The jobs download more than Costroid. Each host has a setting that names your own copy in its place:

| Host | Who calls it | Your own in its place |
| ---- | ------------ | --------------------- |
| `dev.azure.com`, and [the hosts Microsoft lists](https://learn.microsoft.com/en-us/azure/devops/organizations/security/allow-list-ip-url?view=azure-devops) | The agent, the checkout, the artifact and Costroid's comment | Your Azure DevOps Server |
| `github.com`, `release-assets.githubusercontent.com`, `tuf-repo-cdn.sigstore.dev` | Both jobs, to install Costroid | `COSTROID_MIRROR`, as [`docs/mirror.md`](mirror.md) shows |
| `releases.hashicorp.com`, or `github.com` and `release-assets.githubusercontent.com` for OpenTofu | The tool that plans, unless the agent holds it | An agent that holds it |
| `github.com` and `release-assets.githubusercontent.com` | Terragrunt, unless the agent holds it | An agent that holds it |
| `registry.terraform.io` and `releases.hashicorp.com`, or `registry.opentofu.org` and `github.com` | `init`, for providers and modules | A [provider mirror](https://developer.hashicorp.com/terraform/cli/config/config-file#provider-installation), in a file that `TF_CLI_CONFIG_FILE` names |
| `registry.npmjs.org`, or your language's own, and `get.pulumi.com` | `pulumi install`, for packages and providers | Your package registry, and an agent that holds the providers |
| `api.pulumi.com` | Pulumi, for the state | `PULUMI_BACKEND_URL` |
| `api.nuget.org` | Bicep, unless the agent holds `bicep` | An agent that holds it |
| `login.microsoftonline.com` and `management.azure.com`, or your cloud's own | The sign-in and the plan | The route your deployments take |
| `pricing.us-east-1.amazonaws.com` for AWS, `prices.azure.com` for Azure, `cloudbilling.googleapis.com` for Google Cloud | Costroid, for the public prices | `COSTROID_PRICE_LIST`, or a bundle in `COSTROID_PRICES` |

A price list is asked for services and regions, never with your plan. [No price list in reach](gitlab-infrastructure.md#no-price-list-in-reach) shows how to build a bundle on another machine. Commit it, and set `COSTROID_PRICES` to its path. Where an agent goes out through a proxy, set `HTTPS_PROXY` and allow those hosts.

## Tested so far

Tests in the repository stand in for the service, and run with every change to Costroid:

- A recorded server of Azure DevOps's calls, written from Microsoft's documentation, holds the journey of a pull request: a first comment, an edit on the second push, a plan that failed, a change over its limit, and a fork.
- Each script of the pipeline runs on its own, with stand-ins for Terraform, Pulumi, Helm, kubectl and the two clouds' commands.
- One chart gives the same table on Azure DevOps, on GitLab and on GitHub, and its volumes the same price.
- No job but the plan's names a credential, no job but the report's names the token, and no artifact holds the plan.
- The two templates for [a plan of your own pipeline](#price-a-plan-your-pipeline-makes) install and report as the pipeline does, line for line. Their script for the prices runs on one plan, on several, on one that is missing and on none. No agent has run them, and nobody held them to Microsoft's schema.

On 2026-12-22 the file was also held to the schema Microsoft publishes for Azure Pipelines, with each plan and each way to sign in. `AWSShellScript@1`, the task of AWS's extension, is not in that schema and was left out of it.

On 2026-12-24 the scripts for Kubernetes ran on a chart and an overlay with Helm 4.3.3 and kubectl 1.38.0, on a machine that was no agent. With the cluster's region stated, the pipeline, the GitLab job and the GitHub action each priced 200 GiB more of volumes from AWS's live price list, at USD 19.04 a month.

On 2026-12-25 the script that prices a plan of your own pipeline ran on three names with AWS's live price list, on a machine that was no agent. Two were plans, and Costroid's report added them up. The third had no file, and the report named it.

On the same day `init` wrote both templates into a repository whose pipeline ran `terraform plan`, and the lines it printed were pasted in. The pipeline's scripts then ran one after the other on a machine that was no agent, with Terraform 1.17.3, version 6.75.0 of the AWS provider and a local server in Azure DevOps's place. The comment was the one that a plan's JSON gives, figure for figure.

Nobody has yet run it on a real organization or a server. Until someone does, these are open: that a required build stops a pull request on a change over its limit, how a closed thread looks on the page, that the sign-in with a federated connection works from the first step to the plan, and what Azure DevOps answers when the pipelines' account changes.
