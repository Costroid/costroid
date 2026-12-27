# Price infrastructure on each merge request

With `COSTROID_AGENT` set to `none`, the GitLab template [`recipes/gitlab-ci.yml`](../recipes/gitlab-ci.yml) prices the infrastructure a merge request changes and posts one note: what the month will cost, and what the change adds. It reads a Terraform or OpenTofu plan, a Pulumi preview, a CloudFormation change set or a Bicep what-if. For [Kubernetes manifests](#kubernetes-manifests), the note says how much more CPU and memory the change asks the cluster for, and what that costs once `costroid.yml` says where the cluster is. It runs no coding agent, reads no model key and deploys nothing.

- [A first figure](#a-first-figure) starts from an empty project and needs no cloud account.
- [Price your own repository](#price-your-own-repository) sets the job that plans it.
- [Keep the estimates](#keep-the-estimates) sends them to Costroid Platform.
- [Sign in to your cloud](#sign-in-to-your-cloud) gives the plan its credential, and [what each job can read and change](#what-each-job-can-read-and-change) says who else sees it.
- [What the note says](#what-the-note-says) lists what you read when a plan fails, or goes over a limit.
- [A runner that reaches only your network](#a-runner-that-reaches-only-your-network) names every host the jobs call, the clouds' price lists among them.

## A first figure

You need a GitLab project with a runner for Docker images, and `costroid` as [`docs/install.md`](install.md) installs it.

1. In a clone of the project, on the default branch, let `init` write the template:

   ```sh
   costroid init gitlab --agent none
   ```

   It writes `.gitlab/costroid.yml` with `COSTROID_AGENT` set to `none`, and a `costroid.yml` that sets nothing yet. It also includes the first in `.gitlab-ci.yml`, which it writes where there is none:

   ```yaml
   include:
     - local: .gitlab/costroid.yml
   ```

2. [Give the report a token](recipes.md#give-the-report-a-token): a project access token with the Reporter role and the `api` scope. Store it as the CI/CD variable `COSTROID_GITLAB_TOKEN`, masked, not protected, with the environment scope `costroid-report`.
3. Commit the files to the default branch and push.
4. On a new branch, save the `main.tf` of [the infrastructure guide](infrastructure.md#a-first-figure) as `infra/main.tf`. If `init` found a directory of yours, set `TF_DIRECTORY` to `infra` for this first try. The file plans a server and a NAT gateway with no AWS account.
5. Push the branch and open a merge request.

The job `costroid:terraform` plans the file and prices it from AWS's public price list. The job `costroid:report` then posts the note. It opens with what the change adds and the cost of the month. Here both are USD 135.102 by the prices of 2026-12-22, because all of the plan is new. A change to what runs already reads like this:

```markdown
**Infrastructure, estimated: the change adds USD 45.85 a month, to USD 164.27 for 2026-12. No infrastructure limit is set, so this estimate asks nothing of you.**
```

The next push edits the same note. A merge request needs no label, since no model is paid for.

To hold a change to an amount, set it in the `costroid.yml` of the default branch, as [a budget for the month](infrastructure.md#the-policy) or [a limit on what a change adds](infrastructure.md#hold-what-a-change-adds):

```yaml
policy:
  infrastructure_increase:
    amount: 200
    currency: USD
  enforce: true
```

Then set the CI/CD variable `COSTROID_GATE` to `true`, so a change over the limit fails the pipeline. [`docs/gitlab.md`](gitlab.md#turn-it-on) has the setting that makes a failed pipeline stop the merge.

## Price your own repository

`COSTROID_PLAN` names what the repository deploys with, and each value has a job of its own. `costroid init` sets it from the files it finds: `terragrunt` where there is a `terragrunt.hcl`, `terraform` where there are any `.tf` files, then `pulumi`, `bicep` and `cloudformation`, and `kubernetes` where there is none of these. For Terraform and Kubernetes manifests in one repository, it writes `terraform kubernetes`.

| `COSTROID_PLAN` | The job | Set in it |
| --------------- | ------- | --------- |
| `terraform` | `costroid:terraform` | `TF_DIRECTORY`, the directory you run `terraform` in. `init` sets it, or [a matrix of several](#several-directories) |
| `terragrunt` | `costroid:terragrunt` | Nothing. It plans every unit the merge request changes |
| `pulumi` | `costroid:pulumi` | `PULUMI_DIRECTORY`, and `PULUMI_STACK` as `organization/project/stack` |
| `cloudformation` | `costroid:cloudformation` | `TEMPLATE_FILE`, `STACK_NAME` and `AWS_REGION`, and `TEMPLATE_BUCKET` for a SAM app or a large template |
| `bicep` | `costroid:bicep` | `BICEP_FILE`, `BICEP_PARAMETERS` and `AZURE_RESOURCE_GROUP` |
| `kubernetes` | `costroid:kubernetes` | `DEPLOYMENTS`, a line for each deployment. `init` sets it from [the charts and overlays it finds](#kubernetes-manifests) |
| `terraform kubernetes` | Both of these, [apart from each other](#a-cluster-beside-terraform) | What each of the two needs |
| `own` | `costroid:own` | The job of your pipeline that [makes the plan already](#price-a-plan-your-pipeline-makes) |

Set them in the template, or in the `.gitlab-ci.yml` that includes it, where they stay when you copy a newer template:

```yaml
include:
  - local: .gitlab/costroid.yml

costroid:terraform:
  variables:
    TF_DIRECTORY: environments/production
```

If your `.gitlab-ci.yml` lists its own `stages` without `test`, `init` puts the jobs in one of yours, `plan` where there is one, and says which. A stage that another file lists is one it does not see. To choose the stage yourself, set `stage` on `.costroid-plan` and on `.costroid-agent` to one of yours in the same way. GitLab checks the stage of every job in the template, those that never run for you included.

- **Terraform.** The job installs the Terraform it pins, or uses the `terraform` or `tofu` your image holds. Name such an image in `COSTROID_JOB_IMAGE`. Where your repository runs OpenTofu, `init` sets `TERRAFORM_DISTRIBUTION` to `opentofu`, and the job takes `tofu` alone: the one in the image, or the one it pins. The plan runs with `-lock=false`, so it takes no lock and writes no state.
- **Terragrunt.** One job plans the units that differ from where the merge request starts, and those it removes. One note states the sum of them all, and its table names the unit beside each resource. The job installs the Terragrunt it pins, or uses the `terragrunt` your image holds, and runs the tool the bullet above describes. It fetches the whole history, with `GIT_DEPTH: "0"`, to tell what changed. [The guide's part on Terragrunt](infrastructure.md#terragrunt) has the command, and says what a unit that fails does.
- **Pulumi.** The job runs `pulumi install` and then `pulumi preview`, in Pulumi's image for TypeScript and JavaScript. For another language, name [Pulumi's image for it](https://hub.docker.com/u/pulumi), such as `pulumi/pulumi-python`, in `COSTROID_PLAN_IMAGE`, pinned by its digest.
- **CloudFormation.** The job makes a change set, reads it and deletes it. [The guide's notes](infrastructure.md#price-a-cloudformation-stack-on-each-pull-request) on new stacks and parameters hold here too, and so does [its part on large templates and SAM](infrastructure.md#large-templates-and-sam): name a bucket in `TEMPLATE_BUCKET`. For the CDK, build the template in a job of its own with no credential, keep it as that job's artifact, and add that job to `needs` of `costroid:cloudformation`.
- **Bicep.** With no parameters file, take out the line that builds it and the `--parameters` line. For ARM templates, take out both `build` lines and name your own files.

A `costroid-usage.yaml` in the repository's root is read as [the usage file](infrastructure.md#the-usage-file), which states what a plan cannot, such as the gigabytes a gateway carries. Where the root holds none, the one beside the plan is read, and the note names the file.

### Price a plan your pipeline makes

A pipeline of yours may plan merge requests already, with its own image, its own sign-in and its own flags. Costroid can price that plan and make none. In the repository, run:

```sh
costroid init gitlab --agent none
```

Where a job in `.gitlab-ci.yml` runs `terraform plan` or `tofu plan`, `init` writes the template for that job. It sets `COSTROID_PLAN` to `own` and names the job, its stage and the file its plan is saved to. The job `costroid:own` then needs no credential of your cloud, and none of the plan jobs above run. `init` adds the template to the `include` of `.gitlab-ci.yml` and changes nothing else there. It prints the lines that your own job needs, with that job's name. Paste them. Here the last line of the script and `artifacts` are new:

```yaml
plan:
  stage: test
  rules:
    - if: $CI_PIPELINE_SOURCE == "merge_request_event"
  script:
    - cd infra
    - terraform init -input=false
    - terraform plan -input=false -out=plan.tfplan
    - !reference [.costroid-show, script]
  artifacts: !reference [.costroid-show, artifacts]
```

- **The line shows the plan in your own job.** It runs `terraform show -json`, or `tofu show -json`, where your job ran `terraform init`, and needs no credential for it. A plan that it cannot show does not fail your job. The log then says why, and the note says that there is no estimate.
- **Nobody can download the plan.** Its JSON states each value in the clear, secrets among them. It is kept in `.costroid-plans/` with `access: none`, so GitLab gives it to the pipeline's later jobs and to no person, and deletes it after an hour. Where your job has artifacts of its own, `init` prints the path to add to them.
- **Your job runs in the merge request's pipeline.** Without `rules` of its own, a job runs in the pipelines of branches and tags alone, where Costroid's jobs do not run. `init` prints the two rules that a job without any needs.
- **Several plans.** `init` names each job that plans merge requests, and each plan of a job's `matrix`. The note states them all, and names each by its directory, or by the file where it has another name than `plan.json`, `plan.cache`, `plan.tfplan`, `tfplan` or `plan`.
- **A second run changes nothing.** Where you or an earlier release changed the template, `init` says so and leaves it until you pass `--force`.
- **When Costroid plans itself.** With `--out .gitlab/costroid.yml` or `--auth oidc`, `init` writes the template with a plan job of its own. It does so too in a repository with Terragrunt, or with the manifests of a cluster beside the Terraform. To change over from a template that plans itself, delete it first.

`init` reads `.gitlab-ci.yml` alone. Where your job stands in a file that it includes, or takes the name of its plan from somewhere else, set the parts yourself in `.gitlab-ci.yml`:

```yaml
variables:
  COSTROID_AGENT: none
  COSTROID_PLAN: own
  COSTROID_PLAN_FILES: environments/dev/plan.tfplan environments/prod/plan.tfplan

costroid:own:
  stage: test
  needs: ["plan:dev", "plan:prod"]
```

`COSTROID_PLAN_FILES` names the files from the repository's root. `stage` is that of your job, or a later one.

A job can also write the JSON itself, with `terraform show -json plan.tfplan >plan.json`. Name that file in `COSTROID_PLAN_FILES`, and keep it as an artifact with `access: none`. The `plan.json` that GitLab reads for its Terraform widget is another file: it holds three counts and no plan.

- **A plan that is missing.** Where your job failed, or a file that you name is not there, the note says that there is no estimate and no limit counts as kept.
- **A merge request that changes no infrastructure.** Where `rules:changes` keeps your job out of the pipeline, `init` gives `costroid:own` the same paths. By hand, tell it that there is nothing to plan, with an empty `PLAN_FILES`. Otherwise the plan counts as missing:

  ```yaml
  costroid:own:
    rules:
      - if: $CI_PIPELINE_SOURCE != "merge_request_event" || $CI_MERGE_REQUEST_SOURCE_PROJECT_ID != $CI_MERGE_REQUEST_PROJECT_ID
        when: never
      - changes: [infra/**/*]
        when: always
      - variables:
          PLAN_FILES: ""
  ```

- **Other tools.** The file can also hold [a Pulumi preview](infrastructure.md#estimate-a-pulumi-stack), [a CloudFormation change set](infrastructure.md#estimate-a-cloudformation-sam-or-cdk-stack) or [a Bicep what-if](infrastructure.md#estimate-a-bicep-or-arm-deployment).
- **Google Cloud.** This job is in no environment, so set `COSTROID_GCP_API_KEY` with the scope `*`.

### Kubernetes manifests

With `COSTROID_PLAN` set to `kubernetes`, nothing signs in to a cloud. The job `costroid:kubernetes` runs each command of `DEPLOYMENTS` twice, on the commit the merge request starts from and on the change, and compares what they print. The note then has the sentence and the table that [the guide on Kubernetes](infrastructure.md#say-what-a-kubernetes-change-asks-for) shows.

```yaml
costroid:kubernetes:
  variables:
    DEPLOYMENTS: |
      production helm template shop charts/shop --values charts/shop/values-production.yaml
      staging kubectl kustomize k8s/overlays/staging
```

The first word is the name in the note, and the rest is the command. `init` finds the Helm charts, their values files and the Kustomize overlays, and reads the `helm` commands of your `.gitlab-ci.yml`. For [a cluster that Flux syncs](infrastructure.md#a-cluster-that-flux-syncs), it writes `costroid infra flux` with the directory of the cluster, and for [a helmfile](infrastructure.md#a-helmfile) `costroid infra helmfile` with the environment. Compare the lines with how you deploy.

- **The image.** The job runs in [`alpine/k8s`](https://hub.docker.com/r/alpine/k8s), a community image that holds Helm, kubectl and Kustomize, pinned by its digest. For a helmfile, `init` writes helmfile's own image there. For one of your own, set `COSTROID_PLAN_IMAGE` on the job. It must hold `bash`, `git`, what your commands call, and [what every job needs](mirror.md#name-the-mirror).
- **The price.** State the region of each cluster under `kubernetes` in `costroid.yml`, and the job prices [the volumes, the load balancers and the pods that are billed apart from nodes](infrastructure.md#price-what-is-billed-apart-from-the-nodes), from the same price lists as a Terraform plan. They count in the month, in what the change adds, for your limits, and in the rows that `costroid:ingest` and `costroid:export` send. With a `node` too, the note says [what the room is worth](infrastructure.md#say-what-the-room-is-worth). The job reads the file on the branch of the merge request. Without them, the note states no price.
- **Google's price list** needs `COSTROID_GCP_API_KEY`, as [the guide](infrastructure.md#make-a-google-api-key) shows. This job is in no environment, so set the variable with the scope `*`. It opens nothing in your project.
- **The manifests stay in the job.** They can hold Secrets. The job writes them to a directory that only its own user can read and deletes it at the end. The artifacts hold the names, the counts and the sizes of the pods, volumes and load balancers. What Helm and Kustomize print as errors goes to the log.
- **No credential.** The job reaches no cluster. It is in no environment, so a variable scoped to `costroid-plan` or `costroid-report` does not reach it.

### A cluster beside Terraform

With `COSTROID_PLAN` set to `terraform kubernetes`, one pipeline checks both, and one note states them with one month. `init` writes that where a repository holds the Terraform of a cloud and Kubernetes manifests, with a first job, `costroid:changed`. That job reads which files the merge request changes. [The guide](infrastructure.md#beside-a-plan-or-an-agent) says what counts as a change of each side, and what the note says of the side that does not run.

- **A side that the change does not reach.** GitLab makes the jobs of a pipeline before the first one runs. So `costroid:terraform` and `costroid:kubernetes` both start, and the one with nothing to do ends in seconds, before it installs anything.
- **The credentials stay apart.** Your cloud's stand in the environment `costroid-plan`, which `costroid:terraform` alone names. `costroid:kubernetes` renders the charts of the branch and names no environment.
- **By hand.** The template runs both jobs with that value alone, on every merge request. The first job comes from `init`.

### Several directories

Many repositories hold a directory for each environment, or for each part of the system. `init` then writes one job for each. One note states them all. The table of the note names the project beside each resource, and [the limits you set](infrastructure.md#the-policy) hold the sum of all of them.

To list them yourself, give the job a matrix, in the template or in the file that includes it:

```yaml
costroid:terraform:
  parallel:
    matrix:
      - TF_DIRECTORY: [environments/dev, environments/prod]
```

- **Environments.** Where one directory has a file of values or of the state's settings for each environment, `init` writes an entry for each. `TF_CLI_ARGS_init` and `TF_CLI_ARGS_plan` give Terraform the files, and `COSTROID_PROJECT` is the name in the note. [The guide](infrastructure.md#what-a-plan-needs-beside-its-files) says what else `init` looks for.
- **Workspaces.** Put `TF_WORKSPACE` beside `TF_DIRECTORY` in the matrix, and each workspace is a project of its own. `init` writes it where one backend holds the state of every environment.
- **More than ten plans.** `init` writes them as a list, `COSTROID_PLANS`, in a first job, `costroid:changed`. That job finds the ones the merge request changes, and ten jobs plan ten of them at most, production first. GitLab makes the jobs of a pipeline before the first one runs, so there are always ten. The first job leaves each one's variables in a file, with the flag `--variables` of `costroid infra changed`, and one with nothing to plan ends in seconds, before it installs anything. [The guide](infrastructure.md#more-than-ten-plans) says what changes a plan, and what the note says of the ones past ten.
- **Other plans.** The jobs for Pulumi, CloudFormation and Bicep take a matrix too. List `PULUMI_STACK` with `PULUMI_DIRECTORY`, `STACK_NAME` with `TEMPLATE_FILE`, or `AZURE_RESOURCE_GROUP` with the two Bicep files. The note names each project by its stack or its resource group.
- **A plan that fails.** The others keep their figures. The note names the project that has none and why, and no limit counts as kept.
- **One credential for all.** Each job reads the same variables. Where each environment has a cloud account of its own, let that credential assume a role in each, in the directory's provider block.

### State that GitLab keeps

For [state in GitLab](https://docs.gitlab.com/user/infrastructure/iac/terraform_state/), with `backend "http" {}` in your configuration, let the job read it with its own token. The token has the role of the person who pushed, and a plan with `-lock=false` needs Developer:

```yaml
costroid:terraform:
  variables:
    TF_HTTP_ADDRESS: ${CI_API_V4_URL}/projects/${CI_PROJECT_ID}/terraform/state/production
    TF_HTTP_USERNAME: gitlab-ci-token
    TF_HTTP_PASSWORD: ${CI_JOB_TOKEN}
```

## Keep the estimates

A note shows one merge request. To keep every merge request's estimate beside the bill that follows it, send the rows to [Costroid Platform](https://costroid.com): set `COSTROID_PLATFORM_URL`, `COSTROID_PLATFORM_AUDIENCE` and `COSTROID_PLATFORM_TOKEN`, as [Bind the owner](export.md#bind-the-owner) lists them. The job `costroid:export` then sends the rows, never the plan. After the merge, `costroid:merged` sends [the merge fact](export.md#on-gitlab-ci), so the platform can name the merge request beside a rise of the bill. [From the GitLab template](export.md#from-the-gitlab-template) says what it shows when it sends nothing. [On a GitLab you run](connect.md#on-a-gitlab-you-run), an administrator adds the server first.

## Sign in to your cloud

A plan reads your resources and your state, so it needs a credential that can read and change nothing. Set it as CI/CD variables of the project, each with the environment scope `costroid-plan`. Only the plan's job is in that environment. Clear **Protect variable** on each, because a [protected variable](https://docs.gitlab.com/ci/variables/) does not reach an ordinary branch's merge request.

Each cloud takes a stored key, or the job's [ID token](https://docs.gitlab.com/ci/secrets/id_token_authentication/) in place of one. The token lasts as long as the job, so nothing is stored in GitLab. Prefer it where your cloud can reach your GitLab. `costroid init gitlab --agent none --auth oidc` names the variables your files need for it.

| Cloud | With a key | With the job's ID token |
| ----- | ---------- | ----------------------- |
| AWS | `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY` | `AWS_ROLE_ARN` |
| Azure, Terraform and Pulumi | `ARM_CLIENT_ID`, `ARM_CLIENT_SECRET`, `ARM_TENANT_ID`, `ARM_SUBSCRIPTION_ID` | The same without the secret, and `ARM_USE_OIDC` set to `true` |
| Azure, Bicep | `AZURE_CLIENT_ID`, `AZURE_CLIENT_SECRET`, `AZURE_TENANT_ID`, `AZURE_SUBSCRIPTION_ID` | The same without the secret |
| Google Cloud | `GOOGLE_CREDENTIALS`, the key file's content | `GOOGLE_WORKLOAD_IDENTITY_PROVIDER` |

For Pulumi, set `PULUMI_ACCESS_TOKEN` too, or `PULUMI_BACKEND_URL` and `PULUMI_CONFIG_PASSPHRASE` where the state is in a bucket of yours. Its providers read the cloud variables that Terraform's do.

Mask the secrets. GitLab cannot mask Google's key file, because a masked value holds [no spaces](https://docs.gitlab.com/ci/variables/), which is one more reason to use the ID token there.

What the credential needs:

- **Terraform:** to read what the configuration names, and the state. On AWS the managed policy `ReadOnlyAccess` does, on Azure the role Reader, on Google Cloud the role Viewer. State kept in a bucket needs the right to read that bucket. [The commands](infrastructure.md#make-a-credential-that-can-only-read) make each, and say what those roles leave out. Set the variables they name as CI/CD variables here.
- **Pulumi:** [a token that can only preview, and a key that can only read](infrastructure.md#make-credentials-that-can-only-read).
- **CloudFormation:** [a key that cannot deploy](infrastructure.md#make-a-key-that-cannot-deploy).
- **Bicep:** [an identity that can only read](infrastructure.md#make-an-identity-that-can-only-read) and ask for a what-if.

Google's price list needs a key of its own, `COSTROID_GCP_API_KEY`. Set it with the scope `costroid-plan` too. It opens nothing in your project, and [the guide](infrastructure.md#make-a-google-api-key) shows how to make one.

### Trust the job's ID token

The token's issuer and its audience are your GitLab's address, `https://gitlab.com` or your own. Its subject is `project_path:my-group/my-project:ref_type:branch:ref:my-branch`, with the branch the merge request comes from. Put your own values in place of the ones here. Any branch of the project can then use the role, so give the role nothing but reading.

**AWS.** AWS must reach your GitLab from the internet to check the token ([GitLab's page](https://docs.gitlab.com/ci/cloud_services/aws/), read 2026-12-22). Add the identity provider once for an account:

```sh
aws iam create-open-id-connect-provider --url https://gitlab.com --client-id-list https://gitlab.com
```

Then make a role with this trust policy, and set `AWS_ROLE_ARN` to the role's ARN:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Principal": {
        "Federated": "arn:aws:iam::111122223333:oidc-provider/gitlab.com"
      },
      "Action": "sts:AssumeRoleWithWebIdentity",
      "Condition": {
        "StringEquals": {
          "gitlab.com:aud": "https://gitlab.com"
        },
        "StringLike": {
          "gitlab.com:sub": "project_path:my-group/my-project:ref_type:branch:ref:*"
        }
      }
    }
  ]
}
```

**Google Cloud.** Google takes your GitLab's public keys as a file with `--jwk-json-path`, so it works for a GitLab the internet does not reach ([Google's page](https://docs.cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines), read 2026-12-22). The subject here is the project's id, which stands on the project's page:

```sh
gcloud iam workload-identity-pools create costroid --location=global
gcloud iam workload-identity-pools providers create-oidc gitlab \
  --location=global --workload-identity-pool=costroid \
  --issuer-uri=https://gitlab.com --allowed-audiences=https://gitlab.com \
  --attribute-mapping=google.subject=assertion.project_id \
  --attribute-condition="assertion.project_id == '1234567'"
gcloud projects add-iam-policy-binding my-project --role=roles/viewer \
  --member="principal://iam.googleapis.com/projects/111122223333/locations/global/workloadIdentityPools/costroid/subject/1234567"
```

Set `GOOGLE_WORKLOAD_IDENTITY_PROVIDER` to `projects/111122223333/locations/global/workloadIdentityPools/costroid/providers/gitlab`, with the project's number.

**Azure.** Azure must reach your GitLab as well ([GitLab's page](https://docs.gitlab.com/ci/cloud_services/azure/), read 2026-12-22). A federated credential names one whole subject, so it names one branch. To let it hold for every branch, shorten the subject to the project, with the setting `ci_id_token_sub_claim_components` of [GitLab's API](https://docs.gitlab.com/api/projects/). It changes the subject of every ID token of the project, so change what else trusts them at the same time:

```sh
curl --request PUT --header "PRIVATE-TOKEN: $TOKEN" \
  --data 'ci_id_token_sub_claim_components[]=project_path' \
  "https://gitlab.com/api/v4/projects/1234567"
az ad app federated-credential create --id "$ARM_CLIENT_ID" --parameters '{
  "name": "costroid-plan",
  "issuer": "https://gitlab.com",
  "subject": "project_path:my-group/my-project",
  "audiences": ["https://gitlab.com"]
}'
```

Where you cannot change that setting, store the secret.

## What each job can read and change

| Job | Holds | Can change |
| --- | ----- | ---------- |
| The plan's: `costroid:terraform`, `costroid:terragrunt`, `costroid:pulumi`, `costroid:cloudformation` or `costroid:bicep` | The repository, the cloud's credential and the ID token | What the credential allows: nothing, when it can only read. The CloudFormation job makes and deletes its change set |
| `costroid:kubernetes` | The repository. No cloud credential, no ID token and no access to a cluster | Nothing |
| `costroid:own` | The repository and the plan that your job kept. No cloud credential and no ID token | Nothing |
| `costroid:report` | `COSTROID_GITLAB_TOKEN` and the plan job's rows. No repository and no cloud credential | Costroid's note. [`docs/permissions.md`](permissions.md#gitlab-ciyml) lists each call |
| `costroid:ingest` | The rows. It runs only when you set `COSTROID_INGEST_URL` | Nothing in GitLab |
| `costroid:export` | The rows and `COSTROID_PLATFORM_TOKEN`. It runs only when you set `COSTROID_PLATFORM_URL` | Nothing in GitLab |
| `costroid:merged` | `COSTROID_PLATFORM_TOKEN` and the job's own token and ID token. It runs only in a pipeline of the default branch, when you set `COSTROID_PLATFORM_URL` and `COSTROID_PLATFORM_AUDIENCE` | Nothing in GitLab |

**The plan stays in its job.** A plan can hold passwords, and the members of a project can download a job's artifacts. So no artifact holds the plan. The job writes it to a directory that only its own user can read, prices it there with the credential's variables unset, and deletes the directory. For the same reason `terraform plan` prints nothing to the log but its errors, and a Pulumi preview that fails leaves out what the program said. A plan of your own job is the exception: it has to pass from that job to `costroid:own`, so [your artifact carries it](#price-a-plan-your-pipeline-makes), closed to downloads and gone after the time you give it.

What the job does keep:

- For 7 days, as artifacts: `costroid-rows.jsonl`, with the names of the priced resources and their cost, and two files with what was left out and what the change does.
- In the log: what the installs print, any error of Terraform's, the names of the parts Costroid left out, and the total.
- In the runner's cache: the clouds' public prices, for the day. They serve later pushes. All branches of the project share the cache, so someone who can push a branch can change what it holds. For a cache for each merge request, set `cache:key` on `.costroid-plan` to `costroid-prices-$CI_MERGE_REQUEST_IID`.

**Who can reach the credential.** Planning runs what the branch says. A Pulumi program, and Terraform's providers, modules and external programs, run beside the credential before anyone reviews them. Someone who can push a branch can also name `costroid-plan` in their own `.gitlab-ci.yml` and read its variables. Two things limit that: a credential that can only read, and, on Premium and Ultimate, a [protected environment](https://docs.gitlab.com/ci/environments/protected_environments/), which only the people you name can use.

### A merge request from a fork

The template runs none of its jobs for it, so there is no plan, no note and no estimate. GitLab runs a fork's pipeline [in the fork](https://docs.gitlab.com/ci/pipelines/merge_request_pipelines/), where your variables do not exist, and the template's rules drop the jobs there. For an estimate, push the change to a branch of the project itself.

A member can also start that pipeline in your project, and then it runs with the fork's own `.gitlab-ci.yml` and your variables. Read the change first, or close that way in: [Forks](recipes.md#forks) names the setting.

## What the note says

| What happened | The note | The plan's job | The verdict |
| ------------- | -------- | -------------- | ----------- |
| The plan was priced, and no limit is set | The month and the change | Passes | Neutral |
| It is over a limit | `Over budget` or `Over limit`, with both amounts | Passes | Failure, or neutral in the warn-only period |
| It is within the limits | `Within budget` or `Within limit`, by the job's own figures | Passes | Neutral |
| It is within a budget for the month, and the change does not reach every plan | `Not over budget in what this merge request changes`, and what the month leaves out | Passes | Neutral |
| The plan leaves resources out | The month is that of a part, and is never called within a budget | Passes | Neutral, or failure when that part alone is over |
| Nothing changes | That there is nothing to price, or that the change adds nothing | Passes | Neutral |
| No resource could be priced | Which types have no price | Passes | Neutral |
| The plan failed | That there is no estimate, as below | Fails | Neutral |
| The prices could not be read | That there is no estimate, and why | Passes | Neutral |

```markdown
**No infrastructure estimate: the plan ended in an error, so it holds nothing to price, as the job log says.**
```

A plan that failed fails the pipeline whether the gate is on or not.

### The exit code of the report

With `COSTROID_GATE` set, the verdict is the exit code of the report's job:

| The plan | Exit code | The pipeline |
| --- | --- | --- |
| Over a limit, with `enforce: true` | 1 | Fails |
| Whole, priced, and within every limit | 0 | Passes with no warning |
| A change set or a what-if that changes nothing, or only resources with no charge of their own, where only a limit on what a change adds is set | 0 | Passes with no warning |
| Any other | 3 | Passes, and the job shows a warning |

A plan within its limit is still neutral, and the note says that nothing outside the job checked its figures. The job shows no warning for it, so that a warning means there is something to look at. These keep the exit code at 3:

- no limit is set, or the report could not post its note
- the plan failed, or it holds [part of the resources](infrastructure.md#a-plan-that-leaves-resources-out)
- no resource could be priced
- a change set holds no change, or only resources with no charge of their own, and a budget for the month is set: such a change set does not say what the month costs
- the change adds or changes a part that has no price
- under `infrastructure_budget`, a resource of the plan has no price, or a part of it lost its price in the change: the note's first line then opens with [`Not over budget in what has a price`](infrastructure.md#a-budget-where-something-has-no-price). Under `infrastructure_increase` alone, a resource the change leaves as it is adds nothing, with a price or without
- the prices are [stale](infrastructure.md#old-prices): more than 90 days older than the plan
- another rule is set and could not be checked, such as `run_budget_usd` in a project whose pipeline runs no agent
- a policy pack of your own warns

A part charged by its use, for which `costroid-usage.yaml` states no quantity, does not keep it at 3. Neither does a smaller part with no price that the change leaves as it is, or the number of resources an HCP Terraform estimate has no price for. The note lists such parts, and gives that number.

Three things work otherwise than on GitHub:

- **No check.** GitLab has no neutral commit status, so the verdict is the report's exit code. [No check on GitLab](recipes.md#no-check-on-gitlab) has the reasons.
- **The warn-only period** ends only with `enforce: true`. On GitLab, Costroid cannot read when the template reached the default branch.
- **The pipeline is the branch's.** The limits are read from the default branch, so a merge request cannot raise its own. It can edit the template it runs, so read each change to it.

## A runner that reaches only your network

Where your own authority signed the certificate of your GitLab, your mirror or your Costroid Platform server, [`COSTROID_CA_FILE`](connect.md#a-certificate-of-your-own) names that authority to every job.

The jobs download more than Costroid. Each host has a setting that names your own copy in its place:

| Host | Who calls it | Your own in its place |
| ---- | ------------ | --------------------- |
| Docker Hub, and `mcr.microsoft.com` for Bicep | The runner, for the image | `COSTROID_JOB_IMAGE`, and `COSTROID_PLAN_IMAGE` for Pulumi, CloudFormation, Bicep and Kubernetes |
| The registries of your charts' dependencies | `costroid:kubernetes`, where the repository keeps no copy of them | A copy under the chart's `charts/` |
| `github.com`, `release-assets.githubusercontent.com`, `tuf-repo-cdn.sigstore.dev` | Every job, to install Costroid | `COSTROID_MIRROR`, as [`docs/mirror.md`](mirror.md) shows |
| `releases.hashicorp.com`, or `github.com` and `release-assets.githubusercontent.com` for OpenTofu | `costroid:terraform` and `costroid:terragrunt`, for the tool itself | An image that holds `terraform` or `tofu` |
| `github.com` and `release-assets.githubusercontent.com` | `costroid:terragrunt`, for Terragrunt | An image that holds `terragrunt` |
| `registry.terraform.io` and `releases.hashicorp.com`, or `registry.opentofu.org` and `github.com` | `init`, for providers and modules | A [provider mirror](https://developer.hashicorp.com/terraform/cli/config/config-file#provider-installation), in a file that `TF_CLI_CONFIG_FILE` names |
| `registry.npmjs.org`, or your language's own, and `get.pulumi.com` | `pulumi install`, for packages and providers | Your package registry, and an image that holds the providers |
| `api.pulumi.com` | `costroid:pulumi`, for the state | `PULUMI_BACKEND_URL` |
| `api.nuget.org` | `costroid:bicep`, for Bicep | An image that holds `bicep` |
| Your cloud's own API | The plan | The route your deployments take |
| `app.costroid.com` | `costroid:export`, `costroid:merged` and `costroid:connect`, only when you set `COSTROID_PLATFORM_URL` | Leave the variable unset |
| `pricing.us-east-1.amazonaws.com` for AWS, `prices.azure.com` for Azure, `cloudbilling.googleapis.com` for Google Cloud | Costroid, for the public prices | `COSTROID_PRICE_LIST`, or a bundle in `COSTROID_PRICES` |

A price list is asked for services and regions, never with your plan. The job calls only the lists of the clouds the plan names, or the regions of your clusters, and once a day for the same prices. Where a runner goes out through a proxy, set `HTTPS_PROXY` and allow those hosts.

`COSTROID_PRICE_LIST` names an address that passes the lists on, such as a remote repository of your artifact manager: `aws=https://prices.example.com/aws,azure=https://prices.example.com/azure`.

### No price list in reach

Build the prices on a machine that reaches the lists, for a plan like the ones the job makes, and give the runner the result:

```sh
costroid prices build --for-plan plan.json --out prices
```

Commit the directory `prices` to the repository, or put it in the job's image, and set `COSTROID_PRICES` to its path. The job then calls no price list. When a merge request adds a service or a Region the bundle does not hold, the note names the resource as not priced, never at zero, and the log prints the command that builds what is missing.

Build it again each month. [Old prices](infrastructure.md#old-prices) says when the note starts to warn. Google's terms limit keeping copies of its prices, so for Google Cloud let the runner reach the list instead.

Without a list and without a bundle, the note says that there is no estimate because the prices could not be read. Prices the cache kept on one of the last seven days stand in before that.

## Tested so far

On 2026-12-22 the template ran with no agent on a self-managed GitLab CE 19.5.1 and GitLab Runner 19.5.1 in Docker, with no network. `go test -tags gitlab ./e2e/gitlab` runs it again. A recorded plan stood in for Terraform, with invented prices from a bundle in the repository.

- Over its budget, the merge request got one note, and the pipeline failed.
- A second push with a plan that failed edited the same note, and a third within a higher budget edited it again and could be merged.
- The cloud's key was in the plan's job and not in the report's. No artifact and no log held a password the plan had in it.
- The ID token held the issuer, the audience and the subject this page gives.

The same day the script of `costroid:terraform` ran by itself with Terraform 1.17.3 on [the first figure's](infrastructure.md#a-first-figure) file and AWS's live price list, and took under 30 seconds.

The commands of `costroid:pulumi` ran in its image on a small program with no cloud, and Costroid read the preview Pulumi 3.282.0 wrote.

On 2026-12-24 the script of `costroid:kubernetes` ran by itself on the files of its image, with a chart and an overlay. Its note held the table that the workflow for GitHub and the pipeline for Azure DevOps gave for the same change. The same day all three priced 200 GiB more of volumes from AWS's live price list, and each stated USD 19.04 a month.

On 2026-12-25 `costroid:own` ran on the same kind of server, with a runner and no network. It priced a plan that another job of the pipeline kept with `access: none`, and not even the project's owner could download that plan. When the job failed, the note said that there was no estimate. When it had nothing to plan, the pipeline passed.

The same day `init` wrote the template for a project whose job ran `terraform plan`, and the lines it printed were pasted in. On that server the job planned with Terraform 1.17.3 and version 6.75.0 of the AWS provider, and showed its own plan. The note was the one that a JSON written by hand gives, figure for figure.

Nobody has yet run it on gitlab.com, signed in to a cloud from it, or run its Pulumi, CloudFormation and Bicep jobs against a cloud.
