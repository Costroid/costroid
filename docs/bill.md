# Bring the bill of Anthropic and OpenAI every day

Anthropic and OpenAI answer what an organization spent to an administrator's key alone. Neither writes its bill to a bucket, as a cloud provider does. `costroid bill` asks for it on your side, writes each month as one FOCUS 1.5 file and sends it to Costroid Platform. Run it once a day, and nobody downloads or uploads a file again.

## What the admin key can do

An admin key is more than a key that reads costs.

- An Anthropic Admin API key has no scopes to choose. It can read the organization's usage and costs, and it can also change its members, workspaces and API keys.
- An OpenAI admin key can manage the organization's projects, members and keys, and read its costs.

So keep it where few people and no pull request can reach it:

- Costroid Platform never asks for it, and `costroid bill` never sends it there. The key goes in one header to the provider's own host. It is in no file and in no line of the log.
- Give it to no job that a pull request starts. A workflow in a pull request is written by its author.
- Make a key for this job alone and name it so. You can then revoke it without stopping anything else.

The token that sends the bill holds the scope `bills:write` and no other. It cannot read a cost, and a file it sends can only name the provider and the month it was sent for.

## As a workflow on GitHub

1. Make the provider's admin key. For Anthropic, the Console has it under **Settings**, **Admin keys**. For OpenAI, the platform's settings have it under **Organization**, **Admin keys**.
2. On Costroid Platform, issue a token that holds `bills:write`.
3. In the repository, open **Settings**, **Environments** and make the environment `costroid-bills`. Under **Deployment branches and tags** choose **Selected branches and tags** and add your default branch. Without that rule, a workflow on any branch can read the environment's secrets, a pull request's from the same repository among them.
4. Add two secrets to the environment: `ANTHROPIC_ADMIN_KEY` or `OPENAI_ADMIN_KEY`, and `COSTROID_BILLS_TOKEN` with the token.
5. Copy [`recipes/github-bills.yml`](../recipes/github-bills.yml) to `.github/workflows/costroid-bills.yml` on the default branch. Take out the job of a provider you do not use, and fill in the id and the name of your organization.
6. Open **Actions**, **costroid-bills** and choose **Run workflow**.

The first run brings up to 12 months. The second provider takes two more steps: its admin key, and that key beside the first one.

An environment with secrets and a branch rule needs a public repository, or GitHub Pro, Team or Enterprise ([Deployments and environments](https://docs.github.com/en/actions/reference/workflows-and-actions/deployments-and-environments), retrieved 2026-12-24). In a private repository on the free plan, run the container instead.

GitHub can start a scheduled run late, or leave one out when it is busy. In a public repository it stops a schedule after 60 days with no activity ([Events that trigger workflows](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#schedule), retrieved 2026-11-08). Costroid Platform says so when no run came for more than a day.

## As a pipeline on GitLab

1. Make the provider's admin key, as above.
2. On Costroid Platform, issue a token that holds `bills:write`.
3. In the project, open **Settings**, **Repository**, **Branch rules** and see that your default branch is protected. GitLab protects it unless someone changed that. A protected variable reaches a pipeline of a protected branch alone, and a merge request's pipeline is not one.
4. Open **Settings**, **CI/CD**, **Variables** and add two variables: `ANTHROPIC_ADMIN_KEY` or `OPENAI_ADMIN_KEY`, and `COSTROID_BILLS_TOKEN` with the token. For each, choose **Masked** under **Visibility**, tick **Protect variable**, clear **Expand variable reference** and enter `costroid-bills` under **Environments**.
5. Copy [`recipes/gitlab-bills.yml`](../recipes/gitlab-bills.yml) to `.gitlab/costroid-bills.yml` on the default branch, and include it in `.gitlab-ci.yml`. Take out the job of a provider you do not use, and fill in the id and the name of your organization.
6. Open **Build**, **Pipeline schedules**, choose **New schedule**, and set the default branch and one run a day. Then start it once with the button **Run scheduled pipeline**.

A schedule starts every job of a pipeline that does not leave schedules out. So a project that holds this file alone, as its `.gitlab-ci.yml`, is the simplest place, and it keeps small the number of people who can merge to its default branch.

A schedule runs with the rights of the person who made it. When that person leaves the project it stops, until another maintainer chooses **Take ownership** ([Scheduled pipelines](https://docs.gitlab.com/ci/pipelines/schedules/), read 2026-12-24).

No GitLab runner has run this recipe yet. Its commands ran in the images it names on 2026-12-24, against a Costroid Platform on the same machine and a stand-in for the provider. The install was left out, and it is the one of [the GitLab template](gitlab.md).

## As a pipeline on Azure DevOps

1. Make the provider's admin key, as above.
2. On Costroid Platform, issue a token that holds `bills:write`.
3. In the project, open **Pipelines**, **Library** and make the variable group `costroid-bills`. Under **Approvals and checks** add the check **Branch control** and allow `refs/heads/main`, or your default branch in the same form. Without that check, a build of any branch can read the group, a pull request's among them.
4. Add two variables to the group and close the lock beside each: `ANTHROPIC_ADMIN_KEY` or `OPENAI_ADMIN_KEY`, and `COSTROID_BILLS_TOKEN` with the token.
5. Copy [`recipes/azure-bills.yml`](../recipes/azure-bills.yml) to `.azuredevops/costroid-bills.yml` on the default branch. Take out the job of a provider you do not use, and fill in the id and the name of your organization. Where your default branch is not `main`, change it in the schedule and in the condition of each job.
6. Under **Pipelines**, make a pipeline from that file and run it once. Azure asks the first time whether this pipeline may use the group. Allow this pipeline alone, not every one.

The branch control check is worth as much as the branch: give `main` a branch policy, so that a change to it needs a pull request. Never add this pipeline as a build validation. Its jobs would not run there, and its secrets have no place in one.

The file holds its own schedule, at 06:23 UTC. A schedule that someone sets in the pipeline's settings takes its place ([Configure schedules](https://learn.microsoft.com/en-us/azure/devops/pipelines/process/scheduled-triggers?view=azure-devops), read 2026-12-24).

No Azure agent has run this recipe yet. Its commands ran on Ubuntu 24.04 on 2026-12-24, against a Costroid Platform on the same machine and a stand-in for the provider. The install was left out, and it is the one of [the Azure pipeline](azure-devops.md).

## As a container

1. Make the provider's admin key, as above.
2. On Costroid Platform, issue a token that holds `bills:write`.
3. Put both into a file that only the scheduler's user can read, such as `/etc/costroid/bills.env`:

   ```sh
   ANTHROPIC_ADMIN_KEY=...
   COSTROID_PLATFORM_URL=https://app.costroid.com
   COSTROID_PLATFORM_TOKEN=...
   ```

4. Add a line to your scheduler. This one is for cron, at 06:23 each day:

   ```sh
   23 6 * * * docker run --rm --env-file /etc/costroid/bills.env ghcr.io/costroid/costroid:1.0.0-alpha.53 bill anthropic --account-id ORGANIZATION_ID --account-name "Example Inc"
   ```

5. Run the command once by hand.

The image runs as a CronJob on Kubernetes in the same way, with the file's three values from a Secret.

## Which days a run brings

A run brings this month and the one before, each whole up to its last whole UTC day, because a provider still changes a month's figures in the days after it. Where Costroid Platform holds neither month, the run brings the last twelve.

- **Anthropic** says how far its figures are whole. A later day waits for the next run. It answers for months from January 2026 on, and about a year back.
- **OpenAI** says nothing of the kind. A run sends yesterday as it stands, and the next run sends it again.

A month that cost nothing gives no file. Every figure keeps the digits the provider wrote. An answer that cannot be turned into a bill exactly is refused whole: no part of a month is ever sent as if it were the month.

## When a file waits for an answer

Each file takes the place of the one before it. A provider can answer less than it did the day before, and a person may have uploaded a file for the same month. Costroid Platform then keeps what counts, and asks on its Uploads page. The run's log says so:

```text
costroid: warning: 2027-01 through 2027-01-12, 151 rows: the file waits for an answer on Costroid Platform's Uploads page, because it holds fewer days or a smaller sum than the file that counts
```

The run still ends well. The next day's file is held against the month again, and where it is no smaller it counts and the question goes.

## When a run fails

The log says why in one sentence, and Costroid Platform says it under **When each bill comes**. A run whose token ended cannot tell Costroid Platform anything, so there you read that no run came. From 14 days before its end, each run warns of it in the log.

| The log says | What to do |
| --- | --- |
| `Anthropic refused the key in ANTHROPIC_ADMIN_KEY`, or OpenAI's | The key was revoked, or it is no admin key. Make a new one |
| `did not answer, asked 4 times` | Nothing. The next run brings the same days |
| `Costroid Platform refused the token in COSTROID_PLATFORM_TOKEN` | Issue a new token with `bills:write` and put it in the old one's place |
| `took no more files, because a limit of the organization is reached` | Nothing. The next run sends them |
| `Anthropic's cost answer names a kind of cost this release does not read` | Update to the newest release. If it says the same, [open an issue](https://github.com/Costroid/costroid/issues) |

## Without Costroid Platform

`--out` writes the files to a folder and sends nothing. Any tool that reads FOCUS 1.5 reads them:

```sh
ANTHROPIC_ADMIN_KEY=... costroid bill anthropic --account-id ORGANIZATION_ID --account-name "Example Inc" --out bills
```

It writes one file a month, such as `bills/anthropic-2027-01-focus-1.5.csv`. A row is one cost of one UTC day: a workspace or project, an API key, a model and a kind of token. `SkuPriceDetails` names the model as `ModelId`, and the kind of token as `TokenDirection` and `TokenCacheAction`, so a cache rate can be read from the file. `BilledCost` is what the provider bills after discounts, and `ListCost` its list price. OpenAI states no list price for a day before 2026-12-17, and `ListCost` then repeats the billed amount, as FOCUS asks.
