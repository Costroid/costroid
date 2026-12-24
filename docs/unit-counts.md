# Send the counts behind a unit cost

A bill says what a product cost. It does not say how many orders that product had, so it cannot say what one order cost. Your database knows. `costroid units send` takes what a query counted and sends it to Costroid Platform, which divides the bill by it: 635.50 USD over 25,420 orders is 0.025 USD an order.

Costroid Platform is [not open yet](account.md). This page is for an organization that has it already. Without it, `--dry-run` reads a file of counts and prints what it would send.

## Try your query first

Write a query that counts your units by the name the bill has for them, such as the orders of each product. Save what it answers, and let the command read it:

```sh
costroid units send --counts orders.csv --dry-run
```

This needs no token and sends nothing. With the counts of yesterday in `orders.csv`:

```csv
product,orders
checkout,1840
search,96210
```

it prints each count with its day, where yesterday is 2027-01-04:

```text
day,name,count
2027-01-04,checkout,1840
2027-01-04,search,96210
```

## The file

- A line holds a name and a count. A comma, a semicolon, a tab or a bar stands between them. A first line of headings is left out.
- A line of three columns holds its own day first, so one file can hold a month: `2027-01-04,checkout,1840`. The day is a UTC day, as `2027-01-04`, or a time at midnight UTC.
- The name is the one the bill has. Upper and lower case are two names. A name that no charge has is sent too, and the metric's page says that it has no cost.
- The count is a number of zero or more, with a point before its decimals and no separator of thousands.
- A day holds at most 200 names, and a file reaches over at most 400 days.

A file that breaks one of these is refused whole. The line that is wrong is named, and nothing is sent.

## Names that had none

A query that groups by the product has no line for a product without an order that day. Costroid Platform cannot tell that from a count that never came. A month that lacks a day of a name has no unit cost of it, and the page says how many days are in.

Say with `--names` which names you count. Each is sent as 0 on every day that leaves it out:

```sh
costroid units send --metric METRIC_ID --counts orders.csv --names checkout,search,returns
```

`--names` fills the days from the first to the last of the file. A query that answered part of its days would then count 0 on the rest, so let a job stop when its query fails. An empty file is always refused, because a query that fails often leaves one.

## As a workflow on GitHub

1. On Costroid Platform, make a unit metric that counts by the dimension your names are of. The address of its page holds its id.
2. Issue an integration token that holds `unit_counts:write`. It holds no other scope, and it can read nothing.
3. In the repository, open **Settings**, **Environments** and make the environment `costroid-units`. Under **Deployment branches and tags** choose **Selected branches and tags** and add your default branch. Without that rule, a workflow on any branch can read the environment's secrets, a pull request's from the same repository among them.
4. Add two secrets to the environment: `COSTROID_UNIT_COUNTS_TOKEN` with the token, and `DATABASE_URL` with the address of your database. Use a user that can only read.
5. Copy [`recipes/github-units.yml`](../recipes/github-units.yml) to `.github/workflows/costroid-units.yml` on the default branch. Set the query, the database's host, the metric's id and the names.
6. Open **Actions**, **costroid-units** and choose **Run workflow**. For the first run, enter as many days as last month and this one have.

The recipe asks PostgreSQL through `psql`. Any other client that writes CSV serves as well.

A run sends the last seven days, not yesterday alone. A night that GitHub left out is filled by the next, and an order that was written late is counted. A day whose counts are the same changes nothing.

An environment with secrets and a branch rule needs a public repository, or GitHub Pro, Team or Enterprise ([Deployments and environments](https://docs.github.com/en/actions/reference/workflows-and-actions/deployments-and-environments), retrieved 2026-12-24). A database that the runner cannot reach needs a runner or [a scheduler of your own](#with-a-scheduler-of-your-own).

## As a pipeline on GitLab

1. On Costroid Platform, make the unit metric, as above.
2. Issue an integration token that holds `unit_counts:write` alone.
3. In the project, open **Settings**, **Repository**, **Branch rules** and see that your default branch is protected. GitLab protects it unless someone changed that. A protected variable reaches a pipeline of a protected branch alone, and a merge request's pipeline is not one.
4. Open **Settings**, **CI/CD**, **Variables** and add two variables: `COSTROID_UNIT_COUNTS_TOKEN` with the token, and `DATABASE_URL` with the address of your database. Use a user that can only read. For each, choose **Masked** under **Visibility**, tick **Protect variable**, clear **Expand variable reference** and enter `costroid-units` under **Environments**.
5. Copy [`recipes/gitlab-units.yml`](../recipes/gitlab-units.yml) to `.gitlab/costroid-units.yml` on the default branch, and include it in `.gitlab-ci.yml`. Set the query, the metric's id and the names. For the first run, set `DAYS` to as many days as last month and this one have.
6. Open **Build**, **Pipeline schedules**, choose **New schedule**, and set the default branch and one run a night, after midnight UTC. Then start it once with the button **Run scheduled pipeline**, and set `DAYS` back to 7.

The first job counts, in an image that holds `psql`. The second sends, and does not run when the first fails. The counts go between them as an artifact that nobody can download and that ends after a day.

A schedule starts every job of a pipeline that does not leave schedules out. So a project that holds this file alone, as its `.gitlab-ci.yml`, is the simplest place, and it keeps small the number of people who can merge to its default branch.

No GitLab runner has run this recipe yet. Its commands ran in the images it names on 2026-12-24, against a Costroid Platform on the same machine and PostgreSQL 16. The install was left out, and it is the one of [the GitLab template](gitlab.md).

## As a pipeline on Azure DevOps

1. On Costroid Platform, make the unit metric, as above.
2. Issue an integration token that holds `unit_counts:write` alone.
3. In the project, open **Pipelines**, **Library** and make the variable group `costroid-units`. Under **Approvals and checks** add the check **Branch control** and allow `refs/heads/main`, or your default branch in the same form. Without that check, a build of any branch can read the group, a pull request's among them.
4. Add two variables to the group and close the lock beside each: `COSTROID_UNIT_COUNTS_TOKEN` with the token, and `DATABASE_URL` with the address of your database. Use a user that can only read.
5. Copy [`recipes/azure-units.yml`](../recipes/azure-units.yml) to `.azuredevops/costroid-units.yml` on the default branch. Set the query, the metric's id and the names. Where your default branch is not `main`, change it in the schedule and in the job's condition.
6. Under **Pipelines**, make a pipeline from that file and choose **Run pipeline**. For the first run, enter as many days as last month and this one have. Azure asks the first time whether this pipeline may use the group. Allow this pipeline alone, not every one.

Give `main` a branch policy, so that a change to it needs a pull request, and never add this pipeline as a build validation. For a database that Microsoft's agents cannot reach, name [an agent of your own](azure-devops.md#an-agent-that-reaches-only-your-network) under `pool`. It must hold `psql`.

No Azure agent has run this recipe yet. Its commands ran on Ubuntu 24.04 on 2026-12-24, against a Costroid Platform on the same machine and PostgreSQL 16. The install was left out, and it is the one of [the Azure pipeline](azure-devops.md).

## With a scheduler of your own

Put the address and the token into a file that only the scheduler's user can read, such as `/etc/costroid/units.env`:

```sh
COSTROID_PLATFORM_URL=https://app.costroid.com
COSTROID_PLATFORM_TOKEN=...
```

Run the query and the container after midnight UTC. The counts go in through standard input:

```sh
psql --csv --file orders.sql > orders.csv &&
  docker run --rm --interactive --env-file /etc/costroid/units.env ghcr.io/costroid/costroid:1.0.0-alpha.53 units send --metric METRIC_ID --counts - < orders.csv
```

`&&` keeps the counts back when the query fails. A pipe would not.

## Put a day right

Send the day again. What a day holds takes the place of what it held before, whole: a name that the new file leaves out has no count that day. So a name that was sent wrong goes when the day is sent without it.

```sh
costroid units send --metric METRIC_ID --counts orders.csv --day 2027-01-04
```

Other days stay. A count that a person typed for a month on Costroid Platform stands in front of its days.

## When a run fails

The log says why in one sentence. Each day is sent by itself, the oldest first. A run that stops says from which day on nothing was sent, and the same file can be sent again.

| The log says | What to do |
| --- | --- |
| `it is empty, so the query that wrote it may have failed` | Look at the step that runs the query |
| `has not ended in UTC` | Leave today out of the query |
| `Costroid Platform refused the token in COSTROID_PLATFORM_TOKEN` | Issue a new token with `unit_counts:write` and put it in the old one's place |
| `Costroid Platform holds no unit metric` | Copy the id from the address of the metric's page |
| `Costroid Platform takes no counts at` | Check `COSTROID_PLATFORM_URL`. Where it is right, that Costroid Platform is older than this command, or its integration is not open |

[The list of every line](troubleshooting.md#sending-the-counts-of-a-day) has the rest. From 14 days before the token ends, each run warns of it in the log.

The token can change what a unit cost says. Give it to no job that a pull request starts. `costroid lint-recipes` holds a workflow or a pipeline to that by its rule `units-job`.
