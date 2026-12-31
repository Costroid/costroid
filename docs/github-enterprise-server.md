# Price pull requests on GitHub Enterprise Server

Your repository is on a GitHub Enterprise Server that your company runs. Costroid prices the Terraform plan of each pull request there, and posts one comment and one check: what the month will cost, and what the change adds. It runs no coding agent and reads no model key.

Nobody has run this on a real server yet. It ran against a stand-in that answers as a server does. [What was tested](#tested-so-far) has the details.

## Set it up

You need a server of version 3.20 or later with GitHub Actions on, a runner of your own on Linux x86-64, and `costroid` on your machine as [`docs/install.md`](install.md) installs it.

1. In a clone of the repository, let `init` write the workflow:

   ```sh
   costroid init --agent none
   ```

   It knows a server by the remote's address. Where the address has no `github` in it, run `costroid init github --agent none`. It writes `.github/workflows/costroid.yml` from [`recipes/github-enterprise-server.yml`](../recipes/github-enterprise-server.yml), and a `costroid.yml` that sets nothing yet.
2. Add the secrets it names, a credential of your cloud [that can only read](infrastructure.md#make-a-credential-that-can-only-read). Where the runner has a role of its own, delete those lines from the `Plan` step instead.
3. Commit both files on a branch, push it and open a pull request.

For a first figure with no cloud account, leave out step 2, save the `main.tf` of [the infrastructure guide](infrastructure.md#a-first-figure) as `infra/main.tf` and set `TF_DIRECTORY` to `infra`.

`costroid doctor` reads the workflow in your clone. It names what a server does not have, a directory your repository does not hold and a pin that is no release. It then asks the server for its version, with no token, and says whether this machine trusts the certificate.

## The runner

GitHub hosts no runner for a server, so both jobs ask for one of yours by the labels `self-hosted`, `linux` and `x64`. The runner needs `bash`, `curl`, `unzip`, `sha256sum` and CA certificates. It uses the `terraform` or `tofu` it holds, or installs the one the workflow pins.

A runner that keeps its disk keeps the public prices too, so the next pull request does not fetch them again. A plan runs the branch's code, and what that leaves on such a runner can wait for the job that holds the token. A runner that starts fresh for each job avoids that.

### A runner that reaches only your network

The first run reaches these hosts:

| Host | Why | In its place |
| ---- | --- | ------------ |
| `github.com`, `release-assets.githubusercontent.com`, `tuf-repo-cdn.sigstore.dev` | Costroid, cosign and Sigstore's trusted root | Set `COSTROID_MIRROR` to [a mirror you fill](mirror.md) |
| Your cloud's price list | The prices of what the plan holds | Set `COSTROID_PRICES` to [a bundle built elsewhere](gitlab-infrastructure.md#no-price-list-in-reach) |
| `releases.hashicorp.com`, or `github.com` for OpenTofu | The tool, where the runner holds none | Install it on the runner |
| `registry.terraform.io` and your cloud's API | Terraform's own, for the plan | [A provider mirror](https://developer.hashicorp.com/terraform/cli/config/config-file#provider-installation) for the first |

With the mirror, the bundle, the tool and the provider mirror in place, the job asks github.com for nothing.

### A certificate of your own

Your company's own authority may have signed the server's certificate. A runner outside a container reaches the server only when its machine trusts that authority, and Costroid reads the same store. In a container the image has a store of its own. The report then posts nothing, the job stays green, and the log says once:

`costroid: not posted: this machine does not trust the certificate of <server>: name a file that holds your company's certificate in SSL_CERT_FILE, or add the certificate to the runner's own store, as https://docs.costroid.com/github-enterprise-server#a-certificate-of-your-own shows`

- **In the runner's image or on its machine.** On Debian and Ubuntu, copy the certificate in PEM to `/usr/local/share/ca-certificates/` with a name that ends in `.crt`, and run `update-ca-certificates`. On Red Hat's systems, copy it to `/etc/pki/ca-trust/source/anchors/` and run `update-ca-trust`.
- **In the workflow.** Write one file with the public authorities and yours, and name it in `SSL_CERT_FILE`, in a step before Costroid's in each job. [`docs/connect.md`](connect.md#a-certificate-of-your-own) has the step.

## Several directories

Put commas between them in `TF_DIRECTORY`, as in `network, shop`. `init` writes the ones that hold Terraform, ten at most. The job plans one after another, and one comment states the sum of them all and names the directory beside each resource. A plan that fails leaves the others their figures, and the comment names it.

The directories share one copy of each provider. A runner with a cache of its own in `TF_PLUGIN_CACHE_DIR` uses that one.

## The actions it uses

The workflow uses three actions, all GitHub's own, and a server ships each. They stand by their major version, as [GitHub's page for 3.20](https://docs.github.com/en/enterprise-server@3.20/actions/tutorials/store-and-share-data) writes them (read 2026-12-31). A server resolves the version to the copy it holds, and only its administrators can change that copy. A commit that your server does not hold would stop the first run. To pin one, open the repository `actions/checkout` on your server and take the commit its tag names.

`upload-artifact` and `download-artifact` stay at `v3`. No later version runs on a server, and [github.com refuses that one](https://github.blog/changelog/2024-04-16-deprecation-notice-v3-of-the-artifact-actions/). So this workflow is for a server alone, and the other GitHub recipes are for github.com alone.

`costroid lint-recipes` holds every other action to a full commit SHA, here too.

## Another kind of plan

The workflow runs `terraform` or `tofu`. `costroid infra estimate --plan` reads the plans of [Pulumi](infrastructure.md#estimate-a-pulumi-stack), [CloudFormation](infrastructure.md#estimate-a-cloudformation-sam-or-cdk-stack) and [Bicep](infrastructure.md#estimate-a-bicep-or-arm-deployment) too. In the `Plan` step, put the command in place of the loop, make the directory `$private/1` and leave the command's output there as `plan.json`.

From a build system other than Actions, the server's pull requests take [the same two commands as github.com's](other-build-systems.md). For Jenkins, `costroid init --ci jenkins` writes the pipeline.

## What does not run on a server yet

- The recipes that run a coding agent. They call Costroid's action, which moves its files with an artifact action a server refuses.
- Terragrunt. The workflow plans the directories that `terraform` or `tofu` plans alone.
- Sending the rows on. `costroid serve` and Costroid Platform take a proof that github.com signed, so the workflow sends nothing to either.

## What each job can reach

| Job | Holds | Can change |
| --- | ----- | ---------- |
| `plan` | The branch's code, and in one step your cloud's credential | What the credential allows: nothing, when it can only read |
| `report` | The job's token and the priced rows. No code and no cloud credential | Costroid's comment and its check |

The plan can hold passwords. It is written where only the runner's user can read it, priced there and deleted. The artifact holds the priced rows and two notes, for seven days. A pull request from a fork gets no plan and no comment. [`docs/permissions.md`](permissions.md#github-enterprise-serveryml) lists what the token reads.

## Tested so far

Tests in the repository run every step of the workflow with every change to Costroid. A stand-in answers for the server under `/api/v3` alone, with a certificate no public authority signed. The release comes from a mirror, the prices from a bundle and the plan from a script in Terraform's place. The tests hold these cases:

- One plan is priced, and the check and the comment stand on the server. The run asks for nothing outside the server and the mirror.
- One of three plans fails. The other two are priced, and the comment names the third.
- The job does not trust the certificate. Nothing is posted, and one line says why.

What a real server adds is its Actions service, its copies of the three actions and a runner. None of these was tried.
