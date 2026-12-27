# Changelog

Each release is dated by its tag, in UTC. Every release so far is a pre-release. [`docs/verify.md`](docs/verify.md) checks one.

## 1.0.0-alpha.73 (2026-12-30)

### Before you move the pin

- An infrastructure estimate can hold more than it did, for a plan that did not change. The OS disk of an Azure VM that states no size is priced now, and so are AWS resources whose module hands on null for a setting, and the new types below. A budget near its limit can stop a pull request that passed.
- An amount can also be another one, up or down, where a module has a provider block of its own that reads its Region from a variable.
- `costroid serve`, less than before: a request of a model whose price changed on a day, as GPT-5.6 Sol's did on 2026-12-01, where the prompt was short. It took the price of a long one.
- Google Cloud, more than before: most resources in us-central1, us-east1 and us-west1, which had no price; Hyperdisk Balanced disks; a Spanner instance that scales by itself and names no edition; a connection of Integration Connectors that names no nodes; the forwarding rules of a second project; a sole-tenant node group that states only `min_nodes`; and a NetApp replication between regions.
- Google Cloud, less than before: a stopped VM or Cloud SQL instance, a Cloud SQL instance on Hyperdisk, a GKE pool on sole-tenant nodes, a delayed Cloud Run job, a `c2d-highcpu-56`, and a static address that is IPv6 or in use on a VM made from a template.
- Google Cloud, more or less: a GKE node with a `boot_disk` block or of the C4, N4 and N4D series, and a secondary worker of Dataproc.
- AWS, more than before: what an Infrequent Access log group keeps; a Redshift cluster that states more than one node and `cluster_type = "single-node"`; a vector or NextGen collection of OpenSearch Serverless; a scaling policy whose metric math reads a period under a minute; a broker whose deployment is written in small letters; and what had no price until now, as a Direct Connect port in many locations or a Glue job on `G.025X`.
- AWS, less than before: an instance whose launch template maps the root device with more IOPS or throughput than gp3 includes, or as io1 or io2; an Auto Scaling group in a Capacity Block, an EBS volume on an Outpost, a paused App Runner service, an instance of a host resource group that states no tenancy, and a member of a MemoryDB multi-Region cluster that states no engine. A Security Lake source that names one other Region can cost more or less.
- Azure, more than before: the storage of a Hyperscale database, at 2.5 times the earlier price; a Hyperscale elastic pool that states no replica count; an elastic pool with `max_size_bytes`; a disk that several machines share; an App Service plan with zone balancing, at two instances or more; and a VPN gateway of the two largest sizes with many tunnels or clients.
- Azure, less than before: a standby replica of a SQL database, Windows nodes of AKS under Azure Hybrid Benefit, an AKS cluster that is given its public addresses, a VM whose OS disk the plan makes apart, and a file share on the provisioned v2 model, which is now named as not priced.
- Azure, more or less: what an autoscale setting scales. A setting that is off counts for nothing, and one on a Service Bus Premium namespace or an API Management instance now sets its units. So do a machine learning compute cluster in a region of its own and a virtual hub with no virtual WAN.
- Some estimates keep their amount and are no longer complete, because they name a charge that they left out before, or a value that they assume. Each is under "Fixed". A policy that asks for a complete estimate can give another answer.
- Build Google Cloud's prices again with `costroid prices build`. A bundle built by an earlier version still lacks the prices of the three American regions.

### Added

- AWS: a VPC Lattice service, a Cloud WAN core network with its attachments, a Contributor Insights rule, an application of Managed Service for Apache Flink, and the sessions and commands on a server registered with Systems Manager have a price.
- Azure: an AKS Automatic cluster has a price, and so has Microsoft Defender for SQL and for Storage where a resource turns it on.
- Google Cloud: packet mirroring is priced from the usage file.
- A plan made with version 3 or 4 of the `azurerm` provider has a price for `azurerm_app_service_plan` and the other types that newer versions removed.
- A Kubernetes namespace, secret or role counts as free. A Helm release or a manifest is named with the reason it has no price.

### Fixed

- An EKS node group, an ECS service, a VPN connection and a log group have a price in a module that hands on null for a setting, as `try(each.value.capacity_type, null)` does. A plan says that such a value comes later, and earlier versions left the resource out. The setting has its default now, at `defaulted_attribute`, while the plan shows nothing that the value waits for.
- A plan whose AWS provider reads its Region from a local value is priced in the Region that the plan tells elsewhere, as in a `data "aws_region"`. A module below another module has the Region of the one provider around it.
- A provider block inside a module that reads its Region from a variable has the Region that the module's caller gives. Earlier versions read the root's variable of the same name, and could price the module in another Region.
- A provider block that chooses its Region by a condition on two variables is no longer read by the first of them. Where the plan does not tell the Region, the resource has no price, and the log says why.
- The OS disk of an Azure VM or scale set that states no size has the size Microsoft gives its image: 30 GiB for an image of Canonical's and 127 GiB for one of Windows Server.
- A VM size of Azure's is found in any case, as `STANDARD_DS2_V2`.
- An SSH public key of Azure's, and the action that makes its pair, are free and no longer named as unknown.
- A GKE node pool that states no location is priced in its cluster's, also where it names the cluster by its whole id.
- `costroid prices build` reads the prices of AWS Config in Ireland and Stockholm.
- Google sells the E2 and N1 VMs, and many disks and databases, of us-central1, us-east1 and us-west1 by one SKU for the three. The price build now files it under each region you ask for.
- The capacity of a Hyperdisk Balanced disk has a price, and so has a GKE or Dataproc node of the C4, N4 and N4D series that names no disk type and boots from one.
- Firestore has a price in us-central1 and 16 more regions, and so has a Cloud Storage bucket in a region that belongs to a dual-region.
- Static addresses, images, snapshots, local SSDs and the IOPS of `pd-extreme` have a price in the five regions that Google's price list names no city for.
- C2 VMs and Vertex AI's E2 machines have a price in europe-west12 and me-central1, Cloud Run's processors in asia-northeast1, Vertex AI's Feature Store in europe-central2, and Cloud Run billed by instance in us-east7.
- A VM whose `desired_status` is `TERMINATED` or `SUSPENDED` is priced at its disks alone, and a Cloud SQL instance whose `activation_policy` is `NEVER` at its storage alone.
- Hyperdisk Balanced on Cloud SQL is named as not priced. It was priced as an SSD.
- A Spanner instance that scales by itself and names no edition is priced as Enterprise, because Standard does not scale by itself.
- An AlloyDB instance that states `machine_type` and no `cpu_count` has a price.
- The `boot_disk` block of a GKE node is read. A secondary worker of Dataproc has the boot disk of the other workers, of 1,000 GiB at the most.
- A NetApp replication between regions has a price. It was named as one within a region.
- A connection of Integration Connectors that names no nodes is priced at two, with which Google starts it.
- A Cloud Run job with `delay_execution` has the price of a delayed job. A volume of the `DISK` medium is named as not priced.
- A static address on a VM made from a template, or in a rule of a NAT gateway, is no longer priced as an unused one. A regional IPv6 address is free.
- Forwarding rules are counted for each project.
- A firewall rule with `enable_logging`, an endpoint group to a published service and a URL map that adds request headers are named as charged by use. They were called free.
- Tier 1 networking, flex-start and `max_run_duration` of a VM are named, and so are the external addresses of GKE nodes, confidential nodes, node auto-provisioning and the driver nodes of Dataproc.
- The vCPUs and memory of a GKE pool on sole-tenant nodes are no longer priced twice. A sole-tenant node group that scales and states no size is priced at its `min_nodes`.
- `c2d-highcpu-56` has 112 GiB of memory, as Google prices it.
- `costroid serve` reads the context tier of a request from a price id that states the day its price holds from. It took such an id for one with no tier, and priced a short prompt at the rate of a long one. `costroid reconcile` and the policy read the id in the same way now.
- AWS: an EC2 instance whose launch template maps the image's root device pays once for the IOPS and throughput of that volume. It paid twice since `1.0.0-alpha.67`.
- AWS: SQL Server on RDS classes such as `db.m7i` and `db.r7i` names the licences of SQL Server and Windows as not priced. AWS bills them apart from the instance there.
- AWS: what a log group of the Infrequent Access class keeps has the price of the Standard class, as AWS bills it.
- AWS: a Direct Connect port has a price in the locations where AWS's list states no operation for it, and an ActiveMQ pair on `mq.m5` in us-east-1.
- AWS: `deployment_mode` of a broker is read in small letters too. A pair had the price of one broker.
- AWS: a Redshift cluster has the price of all the nodes in `number_of_nodes`, whatever `cluster_type` says.
- AWS: a consumer of a Kinesis stream that states no mode has a price, and so have a Glue job on `G.025X` workers and a Spot fleet whose overrides state no weight.
- AWS: a Metrics Insights query may break its line after `SELECT`.
- AWS: a member of a MemoryDB multi-Region cluster that states no engine has the price of Valkey.
- AWS: an EBS volume on an Outpost is part of what the Outpost costs, and an instance of a host resource group part of what its hosts cost.
- AWS: a KMS key or replica that is rotated on demand has a price for the versions this adds, once the usage file states `key_rotations`.
- AWS: a Storage Lens dashboard with the expanded prefixes report has a price. It was called free.
- AWS: a group in a Capacity Block has no On-Demand hours, because the block is paid for up front. A Trainium instance no longer asks for CPU credits.
- AWS: a scaling policy that reads its metrics more often than once a minute has the price of high-resolution alarms, in metric math too.
- AWS: a Security Lake source that names one Region has that Region's price, and a paused App Runner service has none for memory.
- AWS: a vector collection of OpenSearch Serverless has compute of its own, and a NextGen collection has the price of hot storage.
- AWS: the two CloudWatch add-ons of EKS, X-Ray insights, automation tasks of Systems Manager, a VPC endpoint of the `Tunnel` type and a dedicated log volume of RDS are named as not priced. Some were called free.
- AWS: an RDS proxy in front of serverless instances and an in-memory feature store of SageMaker name the least that AWS bills them for, and an RDS instance on an Outpost says that its hours cost less there.
- AWS: three families of free types name the resource that pays.
- AWS: an endpoint or a load balancer whose subnets are the list of a whole resource, such as `aws_subnet.private[*].id`, says that it may take fewer than are counted. A plan writes a part of the list in the same way. Where the plan states the ids, only those are counted.
- Azure: a Hyperscale database has the price of its storage for databases made since November 2023. The estimate took the older one, which is 60% lower. A Hyperscale elastic pool that states no replica count has the one replica Azure gives it.
- Azure: an elastic pool whose size stands in `max_size_bytes` pays for the storage past what it includes. A standby replica of a SQL database pays no SQL Server licence.
- Azure: an Ultra or Premium SSD v2 disk that several machines share pays for its read-only IOPS and throughput.
- Azure: tunnels past ten and clients past 128 have a price on `VpnGw4AZ` and `VpnGw5AZ`.
- Azure: an App Service plan with zone balancing has two instances or more, as Azure charges it, and so have the always ready instances of a Flex Consumption app in one.
- Azure: a workspace of a dedicated Log Analytics cluster pays for the data it keeps, once the usage file states it. One that a linked service joins to a cluster says that the cluster pays for the data it takes in.
- Azure: Windows nodes of AKS under Azure Hybrid Benefit cost what Linux nodes cost, and an AKS cluster that is given its public addresses is not charged for one more.
- Azure: the OS disk of a VM is counted once where the plan makes it as an `azurerm_managed_disk`.
- Azure: a file share on the provisioned v2 model is named as not priced. It was priced by its use, which is another model.
- Azure: a metric alert on several resource groups waits for `time_series` in the usage file. Each group was counted as one resource.
- Azure: an autoscale setting with `enabled = false` no longer sets a count. One that is on sets the units of a Service Bus Premium namespace, and of an API Management instance in its main location. The usage file's `units` can state the average.
- Azure: a machine learning compute cluster is priced in its own region, and a virtual hub with no virtual WAN as the Route Server it is.
- Azure: a VM whose size the price list states at zero is named as not priced. Ten sizes of the M series in East US were priced at nothing.
- Azure: these are named as not priced: the nodes of an AKS pool that scales from zero; the NAT gateway and application gateway AKS makes, and Advanced Container Networking Services; the encryption of a confidential VM's OS disk; Policy Analytics of a firewall policy; the accelerated logs of a MySQL server on the General Purpose tier; what runs on a Fabric capacity of `F0`; and the NAT gateway of a Databricks workspace in the network Azure makes for it.
- Azure: a WAF gateway says that Azure charges it less in a network with DDoS protection, and a Databricks workspace on the Standard tier that Azure has ended the tier.

### How we checked it

- 127 published examples of Terraform, from 56 public repositories, were planned without a cloud account and priced before and after. None stopped the command. 25 of them have more priced lines, and no line that had a price changed.
- The ten most expensive of them were worked out by hand from the price lists of AWS and Azure, and agree to the cent. Google's list needs a key, so no amount of Google's was checked this way.
- Every AWS type with a price was worked out by hand from AWS's own price list, for one ordinary resource and one unusual one, on plans of version 6.75.0 of the provider. Every Azure type was worked out in the same way, with the rows of Azure's price list that we held. Nothing was applied, and no bill was compared.
- The code behind each figure was changed one small step at a time, to see which changes no test notices. That found the two figures of `costroid serve` and of the root volume above, and 112 new tests hold what was not held before.
- The price rules of all 172 Google Cloud types with a price were read against Google's own pages, each with one ordinary resource and one unusual one worked out by hand. The amounts in our tests are invented. We have not yet compared an estimate with Google's live price list.

## 1.0.0-alpha.72 (2026-12-29)

### Before you move the pin

- `costroid bill` ends with 0 where Costroid Platform's plan, or one of its limits, takes no more files. A scheduled job that was red for it is green now. The line in its log is a warning, and Costroid Platform still says under **When each bill comes** that the bill was not taken.
- A Codex run with `approvals_reviewer` set to `auto_review`, or with `--approve-for-me`, costs more than earlier versions said. What Codex's reviewer spends now counts, also toward the cap and the budgets, so such a run can stop or fail where it passed.
- **If you copied `recipes/github-gh-aw-follow-up.yml`, copy it again.** The earlier recipe also sent the rows of a run on a fork's pull request, and your ledger took them as your repository's own. The new one sends the rows of your repository's runs alone. `costroid lint` and `costroid doctor` fail on a follow-up that sends rows and does not test whose run left them.
- The check's title opens with "Over the cap" where it opened with "No budget set" for a run that cost more than its cap. A script that looks for the old words has to know the new ones. The check stays neutral.
- `costroid serve` with `sslmode=verify-ca` in its database URL and no `sslrootcert` holds the certificate to the host's name. A URL whose host is not in the certificate stops connecting: name the authority with `sslrootcert`. Before, a certificate of any host passed, if a public authority had signed it.
- Where an agent and an infrastructure estimate are in one report and `costroid.yml` limits neither, the title opens with "Infrastructure, estimated" and what the change adds to the month. What the agent's run cost comes second. It opened with "No budget set" and named the run alone.
- A query of yours that looks for the `ServiceSubcategory` `Other` in the rows of an infrastructure estimate has to look for `Other (Compute)`, `Other (Networking)` and the like.

### Added

- `costroid receipt --last` says what one session cost: the one of Claude Code or Codex used last, on any branch, in the repository or in a directory outside one. It counts the session whole, with its subagents, and says when it may be still running.
- The patch of `costroid init github --existing` makes `costroid.yml` where the repository holds none, with every key commented out.
- `costroid receipt` at a terminal says what the session used last cost, beside the sum of all, and prints a cost on a branch with no commit yet. The comment still needs a commit, because it names one. The README names the command now.

### Fixed

- `costroid export` calls no row `token_verified` that a follow-up read from the run of another repository, such as a fork.
- A name in a Kubernetes manifest that begins with `www.` no longer turns into a link in the comment.
- A damaged price file ends `costroid infra estimate` and `costroid prices verify` with the reason. Some ended them with a stack trace.
- What a command says on standard error, and the tables of `costroid infra`, repeat a name from a plan or a manifest without its control characters, and never as a command to GitHub Actions or Azure Pipelines.
- `costroid lint` advises the job's token in place of `id-token: write`, and says now which permission the job needs for it: `pull-requests: write`, or `issues: write` where an issue starts the job. Without it the agent's comments stop.
- `costroid doctor` asks for no Claude Code in a repository that only prices Terraform, and without `gh` it names the variables the plan signs in with.
- `costroid run`, `costroid ingest-run --codex-home` and a program on the Codex SDK count the requests of Codex's own reviewer, which answers a run's approval requests under `auto_review`. Earlier versions left them out and did not say so. On the pinned Codex 0.164.0-alpha.11.1, a review that starts while another runs leaves no record, and the run says that it is not counted.
- `codex-auto-review`, the model of that reviewer when Codex 0.164.0 is signed in with ChatGPT, is priced as `gpt-5.6-luna`, which does the same work on an API key. OpenAI states no price for it, and the telemetry that `costroid serve` takes priced it at the sheet's highest, 750 times as much for input.
- A 402 or 429 from Costroid Platform no longer fails `costroid bill`. It warns, tells Costroid Platform that the bill was not taken, and exits 0. The next run tries again.
- `costroid bill anthropic` keeps a token's cost that names no model. Since 2026-12-22 Anthropic can state one for Claude Enterprise, for days from 2026-11-01, and earlier versions then left out the whole month. The next run brings this month and the one before.
- `costroid bill anthropic` goes on where the key may not list the workspaces, and names each by its id. It stopped as if the key had been refused.
- A run that ends at its cap says so. The check's title and the comment's first line open with "Over the cap" where no budget is set. They opened with "No budget set" beside a red job. The job's log says who stopped the agent, and names the cap to raise. Where the sheet's highest price stood in for a model's own, the log names that instead.
- On a pull request from a fork, where GitHub answers 403 to both posts, the log says that the fork's token only reads and names the page on posting its check. The two refusals of GitHub stood there alone. The follow-up no longer warns of the rows that a fork's run never leaves.
- A plan that is not there is no longer put down to a fork on a pull request from the repository's own branch.
- `costroid receipt` counts a Claude Code session that began in a directory above the repository, from the requests it made in the repository. It names that directory on standard error, and not in the comment.
- `costroid receipt` leaves out a Claude Code session whose files hold a line it cannot read, and counts it as left out. A broken line in the middle of a file was passed over, and the session was priced without it. A message that Claude Code wrote itself, as for an API error, is no longer counted as a request.
- A Codex subagent that starts with its parent's history no longer counts the parent's responses twice.
- A check that fails for the first time no longer warns that nobody has approved it.
- A change to another machine image says when the plan does not hold the image that ran before. The estimate takes the old image to be like the new one, so a change from Linux to Windows read as no change in cost. The table notes it under each such resource, and the comment says it once beside the figure. The amounts are the same as before.
- A row of an infrastructure estimate has a `ServiceSubcategory` that FOCUS defines under its `ServiceCategory`. Where the source states none, or one that FOCUS does not define there, it reads the category's own, such as `Other (Compute)`. It read `Other`, which FOCUS does not define.
- Five modules moved, two of them for published faults. pgx 5.14.1 closes four, of which the one above can reach `costroid serve`. OPA 1.23.3 closes eight. Costroid's own rules meet none of them, and a policy pack of your own can: an object with lists as keys could lose a key.

## 1.0.0-alpha.71 (2026-12-28)

### Before you move the pin

- The first sentence of the comment, which is also the check's title, has a new order for an infrastructure estimate: what the change adds or takes off comes first. A script that reads the amount out of that sentence has to follow. So does one that looks for "unchecked rows cannot satisfy a budget" or "unattributed rows cannot satisfy a budget": the line of a neutral rule has new words. The JSON object in the comment is as it was.
- The ways to pay less are in a fold of the comment.
- The line under the table of `costroid infra estimate` has a new second half. It still opens with the month's amount.
- A Copilot CLI run on your own key behind a gateway counts against its budget now, so a cap can stop a run that it let through before.
- `costroid merged`, `gateway mint` and `gateway close` end with 0 where Costroid Platform answers 429. A job that was red for it is green now, and only its log says that something was not sent.
- `costroid init github` asks a question at a terminal. A script that runs it there, with neither standard input nor standard error redirected, answers in advance with `--post-review` or `--post-review=false`.

### What is new

- **The comment opens with what the pull request costs.** Its first sentence says what the change adds to the month, what the month then costs, and whether a limit is held or none is set.
- **The comment names each part that the change adds and that has no price,** also where no limit is set.
- **`costroid init github` asks whether to post the agent's review.** Until now the comment said only what the review cost, and `--post-review` was the one way to see the review. At a terminal, `init` asks before it writes the workflow, and says who can read the review. Enter leaves it off, as before. A run with no terminal is not asked.
- **`costroid init github --platform-url` connects a repository that has the check already.** It stopped at the check's workflow and offered `--force`, which replaces it. It now writes the connect workflow alone, and prints the commands that are left.
- A rule that stays neutral on the job's own figures says that the limit holds. It said "unchecked rows cannot satisfy a budget".
- The table of `costroid infra estimate` ends on what the change adds to the month or takes off it.

### Fixed

- A 429 from Costroid Platform no longer fails `costroid merged`, `gateway mint` or `gateway close`. Each warns, says when to run the job again, and exits 0. Before, a mint that met one kept the agent from starting.
- `costroid merged` no longer states that everything was sent when the list of closures was refused.
- Copilot CLI 1.0.103 on a key of your own, behind a company's gateway, wrote no rows, and its cap was not held. Its requests now have the price of the model's own provider.
- In a CI job, `costroid infra estimate` no longer advises a temporary path that is gone with the job.
- `costroid help export` and `docs/export.md` said that `focus-csv` has 45 columns. It has 46.

### How we checked it

- Twelve sample pull requests were priced and reported before and after the new order of the comment. Every figure is the same.
- Copilot CLI 1.0.103 and 1.0.129 ran under `costroid run` against a server on the same machine with known token counts, at a provider's address and behind a gateway's. No provider was reached.
- The commands that send to Costroid Platform met a server that answers 429 to each of them, before the change and after it.
- The question of `init` was answered at a real terminal in 28 ways: with a yes, with Enter, with Ctrl-C and with the window closed among them. No agent's review was posted on GitHub from a workflow that the question wrote.

## 1.0.0-alpha.70 (2026-12-28)

### Before you move the pin

- `costroid init gitlab --agent none` and `costroid init azure --agent none` give another setup where a pipeline of your repository plans pull requests already. They set Costroid up to price that plan, and write no plan job of Costroid's own. For the earlier setup, pass `--out .gitlab/costroid.yml` or `--out .azuredevops/costroid.yml`. A template that is in your repository is not rewritten: to change over, delete it and run the command again.
- A template that you copied from 1.0.0-alpha.69 works as it did. To hand over the file that `terraform plan -out` saves in place of its JSON, write the template again with `init` and `--force`, and set your own values again. On Azure DevOps the new template takes a plan file that is more than five minutes older than the build for a missing plan, so a plan kept from an earlier build is no longer priced.

### What is new

- **On GitLab, one command sets up the pricing of a plan that your own job makes.** `costroid init gitlab --agent none` finds the jobs that run `terraform plan` or `tofu plan` in a merge request, and writes the template with their names, their stage and the files they save. It prints the lines that each job still needs, with that job's name. You no longer write `needs`, a list of files or a `terraform show` by hand. [Price a plan your pipeline makes](docs/gitlab-infrastructure.md#price-a-plan-your-pipeline-makes) shows the result.
- **On Azure DevOps, one command does the same.** `costroid init azure --agent none` writes the two templates and prints the lines that call them, with the name of your job and the path of your plan. `--existing PATH` names a pipeline that `init` does not find. Nobody has tried it on a real organization yet. [Price a plan your pipeline makes](docs/azure-devops.md#price-a-plan-your-pipeline-makes) has the steps.
- **The templates take the file that `terraform plan -out` saves.** They run `terraform show -json`, or `tofu show -json`, inside your own job, which needs no credential for it. On Azure DevOps the JSON is deleted when the step ends. On GitLab it is kept for an hour, and only the pipeline's later jobs can read it.
- **`costroid doctor` says when the setup is half done:** when no pipeline calls a template that `init` wrote on Azure DevOps, or when a job on GitLab keeps no plan that Costroid can read.

`init` changes no job of yours. It prints the lines, and you paste them.

### How we checked it

- On GitLab CE 19.5.1 with a runner, a job planned with Terraform 1.17.3 and version 6.75.0 of the AWS provider. `init` wrote the template, and the lines it printed were pasted in. The note gave the same figures as a pipeline that writes the JSON by hand. GitLab.com was not tried.
- On Azure DevOps, the scripts of both templates ran one after the other on a machine that was no agent, with a local server in Azure DevOps's place. The comment gave the same figures as a JSON plan written by hand.
- `terraform show -json` read a saved plan with no backend and no credential, with Terraform 1.2.9, 1.5.7 and 1.17.3.

## 1.0.0-alpha.69 (2026-12-27)

### Before you move the pin

- A Codex run that sets `service_tier` can cost more or less than before. It was priced at the standard tier, and is now priced at the tier it asks for. At the fast tier that is twice the figure, so a cap stops the run earlier.
- `costroid run` refuses `codex exec fork`, as it refuses `codex exec resume`. The first total of a forked thread holds the spend of the thread it was made from.
- A Copilot run on models that GitHub serves has another figure where GitHub's price is not the publisher's, and a model that had no figure, such as `mai-code-1.1-flash`, has one. The budget now holds it, so a cap can stop a run that it let through before.
- If you run `costroid serve`, update it first. An older server refuses the rows of a cache write that GitHub served.
- The month can read higher where a plan holds a newer machine type of Compute Engine, a machine that Azure Site Recovery copies, an older Azure scale set with Red Hat or SQL Server in its image, or a volume on AWS that states no type. They have a price now, and `policy.infrastructure_budget` counts them.
- The comment's table of infrastructure rows has a new column, `Part`, between the resource and its service. A script that reads the table by the place of a column has to follow.

### What is new

- **On Azure DevOps, Costroid prices a plan that your own pipeline makes.** Two templates do it: steps for the job that plans, and a job that writes the comment. The plan stays in its job, and Costroid's steps are given no credential. Nobody has tried them on a real organization yet. [Price a plan your pipeline makes](docs/azure-devops.md#price-a-plan-your-pipeline-makes) has them. `costroid init azure --agent none` says when a pipeline of the repository plans already.
- **The comment names the part that each infrastructure row prices,** so the volumes of one server can be told apart.
- **The newer machine types of Compute Engine have a price:** C3D, C4, C4A, C4D, H3, H4D, M1, M2, M3, M4, N4A, N4D, T2A, Z3, Z4D and Z4M, and custom types of N4A and N4D. An instance, an instance group, a GKE node pool, a reservation, a Dataproc cluster and a Cloud Workstations configuration use them. The local SSD that a type comes with is priced too.
- **The disks that Azure Site Recovery keeps have a price,** in the region that the machine is copied to.
- The older `azurerm_virtual_machine_scale_set` pays for Red Hat and for SQL Server in its image, as a VM does.
- `costroid init github` finds an Azure sign-in that the provider's block states with `use_oidc = true`.
- `docs/adapters.md` names the newest version of each agent that was checked, and what held.
- Costroid installs on a network that reaches GitHub and blocks Sigstore's host, with the release's signature still checked. Each release carries `trusted_root.json`, Sigstore's trusted root, and the install script, the action and the recipes for GitLab, Azure DevOps and Jenkins read it there when cosign cannot read it from Sigstore. [Where Sigstore's host is blocked](docs/mirror.md#where-sigstores-host-is-blocked) says how.

### Fixed

- Codex runs at the fast, flex or another service tier were priced at the standard tier. Each request now has the price of the tier that the run asked for, and its row says so.
- OpenCode's names for a model in a mode, such as `gpt-5.6-sol-flex`, were priced at the sheet's highest price. They now have the model's price at that tier.
- Requests that GitHub served to Copilot CLI, or through gh-aw, were priced at the list of the model's publisher. They now have GitHub's own list prices, and their rows name GitHub as the provider.
- Copilot CLI's names for Claude models, such as `claude-opus-5.6`, drew a warning that the catalog has no price for them.
- Microsoft Foundry's names for a model in fast mode, such as `claude-opus-5-5-fast`, were priced at the sheet's highest price. They now have the model's fast price.
- A Copilot CLI run that was stopped at the cap now says when a request was in flight, whose tokens reach no row.
- A volume to which a launch template gives a size and no type has a price: that of the image's type, with the image's IOPS and throughput. Where the plan read no image, `root_volume_type` in the usage file states it.
- An `ebs_block_device` of an instance that states no type is priced as `gp2`, the provider's default. Where the image holds the same device, it stays without a price and is named.
- `costroid doctor` asked for a cloud's credential in an Azure pipeline that plans nothing.
- On Azure DevOps, a matrix written by hand whose entries set no `COSTROID_PROJECT` gave the comment one entry's figures as the whole, so a limit could pass that the sum breaks. With two sample plans the comment said USD 4282.88 for the month, and says USD 15989.17 now. An entry with no name takes that of its job. The matrix that `costroid init` writes names its entries and was right. Copy `recipes/azure-pipelines.yml` again if yours has no names.
- On GitLab, Azure DevOps and Jenkins, a network that blocks Sigstore's host is no longer reported as a signature that does not verify.
- The install script says when curl does not trust the certificate of a mirror, and [the mirror's page](docs/mirror.md#a-certificate-of-your-own) shows how to name your own authority.

### How we checked it

- The newest Claude Code, Codex, Copilot CLI and OpenCode ran under `costroid run` against a server on the same machine with known token counts. No provider was reached.
- Claude Code's fast mode and Copilot CLI signed in to GitHub ran against a server on the same machine that answers in their place. What GitHub charges was not seen.
- The volumes of launch templates were priced on a plan that Terraform made with an invented image of three volumes. At AWS's prices for Frankfurt, the plan where the gap was found had missed USD 11.42 a month: three root volumes of 40 GB.
- The machine types are those that Google's price pages listed on 2026-12-25. Their figures were checked by hand from invented prices.
- The templates for Azure DevOps ran as scripts, on one plan, on several and on one that is missing. No real organization, no cloud account and no real sign-in was used.
- The install pages were followed on 1.0.0-alpha.64 as published, on Linux and macOS, from a mirror, on a GitLab and with the image. No release before this one carries `trusted_root.json`, so the install that reads it was tried with the file served beside that release.

## 1.0.0-alpha.68 (2026-12-27)

### Before you move the pin

- The month can read higher where a plan looks up an image with more volumes than its root volume. The estimate named them without a price, and now prices each one. `policy.infrastructure_budget` counts them.
- It can also read higher where a plan holds an EC2 fleet, a Spot fleet request, an AWS Batch environment or a Lambda capacity provider. The volumes of their instances have a price now.
- On GitLab, copy `recipes/gitlab-ci.yml` again if you want `COSTROID_PLAN: own`.

### What is new

- **On GitLab, Costroid prices a plan that your own pipeline makes.** Set `COSTROID_PLAN` to `own`, keep the plan's JSON as an artifact with `access: none`, and name your job in the `needs` of `costroid:own`. That job signs in to no cloud. [Price a plan your pipeline makes](docs/gitlab-infrastructure.md#price-a-plan-your-pipeline-makes) shows it, and `costroid init gitlab --agent none` says so where a pipeline plans already.
- **`costroid doctor` says when your cloud refused the sign-in of the last run's plan.** It names what has to trust the workflow, and the subject to accept. It reads the failed run's log through `gh` and prints none of it.
- **The estimate prices the volumes of fleets, AWS Batch and Lambda capacity providers.** Those of Batch and Lambda count for the hours that the instances run, so state `instance_hours`. Where the plan does not hold the image, `root_volume_type` and `root_volume_gb` answer in the usage file.
- **Every volume of an image has a price.** Where a plan looks up an `aws_ami`, the estimate prices each volume that the image maps, with its IOPS and throughput. A device that your configuration maps itself, or takes away with `no_device`, is not counted twice.
- **`init` sees an Azure sign-in without `azure/login`.** A workflow that plans with `ARM_USE_OIDC` and no stored key has its identity used in the new workflow too, and `init` asks for no client secret.

### Fixed

- A Spot fleet of Windows instances was priced as Linux where the plan looks up its image. The image now decides the operating system and the licence of a fleet and of a Batch environment.
- An EKS node group whose launch template leaves the root volume to the image has the IOPS and the throughput of that volume priced.
- A root volume of an image is named when a launch template maps a device whose name waits for the apply. It was left out with no line.
- `costroid doctor` no longer asks for a credential of your cloud, or for the directories to plan, where your GitLab pipeline makes the plan itself with `COSTROID_PLAN: own`.
- `costroid init` no longer takes a job that applies a saved plan for one that makes a plan.
- A server or a group that stays on a machine image that the plan did not read is no longer said to lose the volumes of another image that the plan did read.

### How we checked it

- On GitLab CE 19.5.1 with a runner, `costroid:own` priced the plan of another job. The project's owner could not download that plan.
- The figures for volumes were worked out by hand first, from plans that Terraform made with invented images. The samples' totals agree to the last digit, and a second reader summed the largest one apart. No cloud account was read.
- No refused sign-in was seen on a real cloud, and no provider signed in to a real Azure. The tests hold the messages that the clouds' own pages and tools give.

## 1.0.0-alpha.67 (2026-12-27)

### Before you move the pin

- The month can read higher or lower where a plan looks up an AWS machine image. The estimate now prices the image's root volume, and Windows, RHEL, SUSE and SQL Server hours at their own price. A Windows image was priced as Linux before. `policy.infrastructure_budget` counts it.
- A plan with a Dedicated Instance holds the hourly fee that AWS bills for its Region. In Frankfurt that is USD 2.00 an hour, USD 1,488.00 in a month of 744 hours.
- On GitLab, copy `recipes/gitlab-ci.yml` again. `costroid:report` now runs in a project with no `COSTROID_GITLAB_TOKEN` and ends in a warning that says what to set. With `COSTROID_GATE` set, it fails the pipeline.

### What is new

- **At a terminal, three commands print what a person reads.** `costroid run` prints the agent's answer, where it printed the agent's JSON stream. `costroid report --preview` prints the comment as text. `costroid receipt` says what your sessions on the branch cost at list prices, by model. A pipe and a file get what they got before, and the receipt's comment still holds no amount.
- **The estimate reads what is in a machine image.** Where the configuration finds the image with an `aws_ami` data source, the root volume, the operating system and the software come from it. Where the plan does not hold the image, state `root_volume_type` and `root_volume_gb` in the usage file. [The image of an instance](docs/infrastructure.md#the-image-of-an-instance) says what it takes.
- **`costroid init --agent none` signs in as your own plan does.** Where a workflow of the repository plans pull requests with an AWS role, an Azure identity or a Google Cloud identity, the new workflow uses the same one in place of a stored key. The trust of that identity must accept the new workflow, and `init` says so. `--auth api-key` keeps to a stored key.
- `costroid init --agent none` says when a workflow plans each pull request already, and [how to price that plan in place](docs/infrastructure.md#in-a-workflow-that-plans-already). `costroid init gitlab` says when a job of the pipeline runs an agent already.
- `costroid init gitlab` says where the CI/CD variables go, which token to make and to clear **Protect variable**. Its push opens the merge request with the label that the agent's job waits for.
- `costroid init` and `costroid doctor` recommend `--agent none` in a repository of infrastructure with no trace of a coding agent. `costroid` alone lists `infra` among the commands for your own machine, and `demo` names `--agent none`.
- The external addresses of Dataproc nodes have a price when the usage file says `external_ip_addresses: all`.

### Fixed

- For a plan that is not there, `costroid infra estimate --plan plan.bin` suggested `terraform show -json plan.bin > plan.bin`, which empties the file. No suggestion reads and writes one file now. A saved plan given in place of its JSON gets the command that writes the JSON.
- `costroid init` asked for a value that `terraform.tfvars` or `*.auto.tfvars` gives, and wrote a values file that Git ignores into the workflow.
- Parts that cost nothing, such as an ephemeral OS disk on Azure, are no longer counted as parts without a price.
- On your own machine, a refused sign-in named an input of the action. It says to sign in to the agent.
- `costroid init --pr` says what to do where `gh` is missing or not signed in, and `costroid lint` in a GitLab project names `costroid doctor`.

### How we checked it

- Three first hours were walked from the README alone: a team with Terraform on GitHub, a developer alone with Claude Code, and a team on GitLab. On GitLab CE 19.5.1 the printed push opened the merge request and made the label. No runner was attached there.
- The new figures were worked out by hand from AWS's own price list for Frankfurt of 2026-12-24. The plans are Terraform's, made against a server on the same machine that answered with invented images. No cloud account was read.
- The sign-ins to Azure and Google Cloud were not tried on a real cloud.

## 1.0.0-alpha.66 (2026-12-25)

### Before you move the pin

- A result object is [`costroid.result/0.32`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.32) where an infrastructure estimate leaves out a part that no price matched, or a resource whose use nobody stated. A reader that accepts only the versions it knows needs it.
- Move the pin in every workflow of a repository together. An older release cannot read this release's result object, so its report on the same commit leaves out these estimates and does not see a limit that failed.
- The month before and after a change can read higher where the plan holds a `google_compute_instance_from_template`. Its boot disk had no price where the resource sets one, or where the VM already runs. `policy.infrastructure_budget` counts it now.
- Taking away an App Engine version with `noop_on_destroy = true` shows no saving, because the version stays.

### What is new

- **An agent reads which parts of a plan have no price.** `left_out.no_price` in the result object counts them and names the first five, those that had a price before the change first. Where a price waits for a value in the usage file, the entry names the key. [The guide for agents](docs/agents.md) says how to act on it.
- **The estimate names more of what you still pay for after a destroy.** No plan states the size of these, so each is one sentence with no figure:
  - on Google Cloud, the snapshots that a schedule took of a disk, the stateful disks and static external addresses of a managed instance group, and what a backup vault holds
  - on Azure, the backups of a VM that the provider's `recovery_service` features keep, and data disks in the body of a VM whose `deleteOption` is not `Delete`
  - on AWS, the final backup of an ONTAP volume and the home file system of a SageMaker domain
- Google does not delete a Bigtable or Spanner instance that holds a backup. The estimate says that such an instance goes on being billed, unless `force_destroy` is `true`.

### Fixed

- A `google_compute_instance_from_template` that sets its own boot disk had no price for the disk, and neither had one that already runs. Where `auto_delete` is `false`, the disk now stays in the month after the VM goes.
- A new `google_compute_instance_from_template` that sets one kind of disk keeps the price of the template's others.
- A server that changes to a machine type, a tier or a version with no price is named as a part that had one, so its cost is not read as a saving.
- A report that a comment starts said of the infrastructure budget that a resource has no price where only its use was not stated. It now says what the first report on the commit said, and names the same parts.

### How we checked it

- Three plans that Terraform made, with a state written by hand and invented keys, hold what stays. Five of their figures were worked out by hand from the list prices. No cloud account was read or changed.
- Two defaults of AWS were read from the calls of a real `terraform destroy` to a stand-in server on the same machine. For an ONTAP volume with nothing set, the provider asks for a final backup. For a SageMaker domain with nothing set, it does not ask AWS to delete the home file system. No volume or domain of a real account was destroyed.
- The command estimated 601 sample plans, and 323 of the reports state `no_price`. 26 of these say that no part lacks a price.

## 1.0.0-alpha.65 (2026-12-25)

### Before you move the pin

- The first run of `costroid bill anthropic` sends the last two months again, because each row now carries its product. The amounts are the same.
- `costroid receipt` writes `receipt/v0.2`, which names the commit. A check on 1.0.0-alpha.55 or older refuses it, so move the check's pin first.

### What is new

- **`costroid receipt on` posts your receipt with each push.** Run it once in a clone. It shows you the exact comment and who can read it, and waits for a typed `yes`. From then on one comment on your own pull request holds the token counts of your Claude Code sessions, and later pushes edit it. Where the pull request is open already, the `yes` posts it at once. A report reads it where the workflow sets `receipts: "true"`. `costroid receipt off` stops it and lists the comments it posted, which stay until you delete them. Costroid holds no token: the comment is written by your own `gh`.
- **`costroid bill anthropic --teams teams.csv` splits Anthropic's daily bill by team.** You say who is in which team in a file of your own. Each row carries the team, and no name leaves the job. [The guide](docs/bill.md#split-anthropics-bill-by-team) says where to keep the file on GitHub, GitLab and Azure DevOps.
- **`costroid bill anthropic --list-people teams.csv` writes that file for you.** Run it again when somebody joins: it adds the new people and keeps every team you wrote.
- Every row of Anthropic's bill names its product, such as `claude_code`, in the tag `anthropic/product`.

### Fixed

- An estimate where one unknown value decides on two parts with long names, such as the two retentions of Performance Insights, no longer loses its list of what is left out.

### How we checked it

- A separate program wrote one month of an invented company with eleven people in four teams, and the file it gives with teams and without. The command gives the same bytes for both. No real Anthropic key was used.
- The hooks of `receipt on` ran on Git 2.43.0 and 2.54.0, and with Claude Code 2.1.357 against stand-ins for the model and for `gh`. No receipt has been posted with it on a real pull request yet.

## 1.0.0-alpha.64 (2026-12-25)

### Before you move the pin

- The month of a resource that already runs can read higher than before. Its price was missing where the plan of an update stated an empty text or a 0 for a setting nobody made. `policy.infrastructure_budget` counts it now.
- Another run on the same commit no longer clears a failed check. A re-run of the run that failed does, once it judges the rule, and so does an approval or a new commit.
- A budget within its limit reads `Not over budget in what has a price`, and no longer `Within budget`, where a whole resource of the plan has no price or a part lost its price in the change. The check still concludes `neutral`.
- `costroid policy` and a pull request without an agent end on 0, where they ended on 3, for an HCP Terraform estimate within its budget that found no price for some resources. The line under the title gives their number.
- An Aurora instance on an I/O-Optimized cluster can cost more than before, where a constant names its cluster.
- The month before and after a replacement is higher where the old resource stays and the usage file states its use. The increase is the same.

### What is new

- **An infrastructure budget says what it is judged without.** The comment, the check and `costroid policy` name the parts of the plan that have no price, those that had one before the change first. "Every estimate is within the budget" stood beside a month whose two dearest resources had just lost their price.
- `costroid bill` names OpenAI's model and kind of token in `SkuPriceDetails`, so the cache rate of an OpenAI bill can be read from the daily file too.
- The GitLab templates take `COSTROID_CA_FILE`, a File variable with the certificate of your company's own authority. Every job then trusts it beside the public ones. [`docs/connect.md`](docs/connect.md#a-certificate-of-your-own) says what to do in any other job. Copy the template again to get it.
- The comment's link to Costroid Platform says `(not open yet)` only where it leads to `app.costroid.com`.

### Fixed

- **A force push started the total of a pull request again from zero.** The report now reads the runs on the commits that the push replaced. Where GitHub does not name them, the total says that reports can be missing.
- **A later check of the same name hid a failure on the same commit.**
- **A change to a resource that already runs could take its price away.** For an update, the providers of Google and AWS state an empty text, a 0 or a false where nobody made a setting, and the plan of a new resource states null. Costroid read them as chosen. A new display name on a Spanner instance that scales by its nodes, or a new image on a Cloud Run worker pool, read as USD 0.00 a month after the change, and an alarm on several metrics as three times its price. Both sides of the change now leave out what nobody set, for every resource type.
- What your configuration gives stays, a 0 included, also through a variable or the input of a module. A 0 that comes from a local value or from another resource reads as not set where the state held nothing before, because a plan does not hold what a local value comes to.
- An estimate says that it assumed the zone of a database instance, or its storage type, where the state of a running one holds an empty text for it.
- **An Aurora, DocumentDB or Neptune instance whose cluster is named by a constant or a local value was priced as on Standard storage.** On an I/O-Optimized Aurora cluster it read 28 percent too low. Where the plan does not hold the cluster, the estimate says that its storage type is not known.
- `costroid policy` said that every estimate was within the budget while another one was missing.
- An HCP Terraform estimate whose change is not the difference of its two monthly costs is refused. One that found no price for any resource no longer reads `Within limit`.
- **An interface endpoint was priced for too few zones where its list holds subnets that the plan does not.** A CloudFormation change set leaves out every subnet that does not change, so an endpoint in two zones could read as one: USD 9.67 a month for 19.34. Each listed subnet counts now. Where the plan does not tell all of them, the part is named as not priced. A new endpoint in a Terraform plan that lists one subnet of the plan and others by their ids read as one zone too. The ids are read from the `.tf` files beside the plan, and those that a module is given from the plan itself.
- What a deletion saves was wrong for three types. A deleted alarm on several metrics read as a high-resolution one, 0.70 for 0.24 a month on two metrics. A deleted EMR cluster had no price for its root volumes. A deleted AKS node pool with public addresses left them out.
- An address in the usage file that no resource of the plan has is named in the log.
- A resource that stays beside its replacement keeps the use stated for its address. An entry under the address with ` (kept)` states another.

### How we checked it

- Three plans that Terraform made for 29 resources that run hold the prices. 26 of the resources are compared with figures worked out by hand from the list prices. The providers planned with invented keys and a state written by hand, so no real cloud account was changed.
- Every other plan of the tests is read again as an update, with an empty text, a 0 and a false in the place of what nobody set, and its prices stay the same.
- The force push and the two checks of one name were seen on GitHub first. The HCP Terraform cases are made documents, and no real run of HCP Terraform was read.

## 1.0.0-alpha.63 (2026-12-24)

### Before you move the pin

- The month after a change is higher where a resource goes and something of it stays: a volume with `delete_on_termination = false`, a disk that Azure or Google keeps, or the instances of a fleet. Taking away an `aws_ec2_fleet` or an `aws_spot_fleet_request` shows no saving unless it is told to terminate its instances. `policy.infrastructure_budget` counts what stays.
- A `costroid.yml` that states a key twice, or holds a second YAML document after a `---`, is refused, as a misspelled key is. Before, one of the two was read and the other passed over without a word. `costroid validate` names the line.
- A usage file that holds a second YAML document is refused too. What stood after the `---` was dropped.

### What is new

- **`costroid units send` sends what your query counted, such as the orders of each product, to Costroid Platform, which divides the bill by it.** It reads the CSV that a database client writes, from a file or standard input, for yesterday or for every day of a month. `--names` counts 0 for a product without an order that day, and `--dry-run` prints the counts and sends nothing. [The guide](docs/unit-counts.md) says how to run it. This needs a Costroid Platform that takes `integration/v0.21`.
- [`recipes/github-units.yml`](recipes/github-units.yml) asks PostgreSQL once a night and sends the last seven days, so a night that was left out is filled by the next.
- **The bills and the counts come without GitHub.** [`recipes/gitlab-bills.yml`](recipes/gitlab-bills.yml) and [`recipes/azure-bills.yml`](recipes/azure-bills.yml) bring the bill of Anthropic and OpenAI once a day, [`recipes/gitlab-units.yml`](recipes/gitlab-units.yml) and [`recipes/azure-units.yml`](recipes/azure-units.yml) send what your database counted once a night. Each runs for the default branch alone, and its secrets stand where no merge request and no pull request can read them. [The guide to bills](docs/bill.md) and [the guide to counts](docs/unit-counts.md) give the steps for each system.
- `costroid lint-recipes` refuses a job that runs `costroid units send` where the code of a pull request could take the token. It holds a copy of the recipes for GitLab and Azure to the same.
- **`costroid` alone opens with the three commands to start with:** `demo`, `init` and `doctor`. `costroid help` lists every command. A script that read the whole list from `costroid` reads it from `costroid help`.

### Fixed

- **A volume that stays when its server goes read as a saving.** AWS goes on billing a volume with `delete_on_termination = false`. The estimate now keeps it in the month after, as `aws_instance.web volume /dev/sdf (kept)`, for Terraform, OpenTofu, CloudFormation and Pulumi.
- **So did a disk that stays when its Azure or Google VM goes.** `azurerm_virtual_machine` keeps its disks unless it is told to delete them. The newer types and `google_compute_instance` keep one where their settings say so.
- **And what a destroy leaves in the cloud:** a resource of Google whose `deletion_policy` is `ABANDON`, one of AWS with `skip_destroy`, the instances of a fleet that does not terminate them, and a Shield Advanced subscription to the end of its year. Each costs the same after the change.
- A final snapshot, a retained backup, the objects of a bucket and other charges that outlast a resource are named, with no figure. So are the volumes of a group's instances, where its template keeps them.
- **The boot disk of a Google VM that already ran had no price.**
- **The month before a server is replaced left out a volume whose block the same change takes out of the file.** The increase read too high by the cost of that volume.
- **A failed budget read `Not decided` where GitHub answered one request with a 502.** A read, and the check run itself, are sent once more after half a second. A comment is still sent once, so none is posted twice.
- In a Pulumi program of AWS's own provider, an endpoint that got a subnet of the same update counted no new zone, and the change added USD 0.
- OpenCode's stream can print one step twice, and both counted. The step counts once now, and a repeat with other counts refuses the reading.
- A Claude Code directory whose path holds a `[` or a backslash was read as empty.
- An Auto Scaling group on a launch configuration had no price for its compute in the month before the change, where the state holds an empty Spot price.
- `costroid init github --pr` goes on after a plain `init`: it commits the files as they are. Where its branch exists, or the workflow is committed or changed, it changes nothing and names the commands that go on.
- `costroid init github --agent` says so when another workflow already runs an agent on each pull request, and prints the commands that read that run's cost instead.
- The README and the install page let `init` find the workflow that a pull request starts.

### How we checked it

- The query of the recipe for GitHub ran against PostgreSQL with a made shop's orders, and the command sent 53 days to a real Costroid Platform server. The cost of one order of each product was the one we had worked out by hand. No GitHub runner has run the workflow.
- The commands of the recipes for GitLab and Azure ran in the images they name, against a Costroid Platform server on one machine, a PostgreSQL database and stand-ins of both providers. No GitLab runner and no Azure agent has run them.

## 1.0.0-alpha.62 (2026-12-24)

### What is new

- **`costroid bill` brings the bill of Anthropic or OpenAI to Costroid Platform every day.** It asks the provider for what the organization spent, writes each month as one FOCUS 1.5 file and sends it. The first run brings up to 12 months, and later runs this month and the one before. `--out` writes the files to a folder and sends nothing. [The guide](docs/bill.md) says how to run it. This needs a Costroid Platform that takes `integration/v0.20`.
- [`recipes/github-bills.yml`](recipes/github-bills.yml) runs it on GitHub once a day, and the container image runs it from any scheduler. The provider answers an admin key alone, which can do more than read costs. So the job stands in an environment that only the default branch can use, and the key is sent to the provider's own host and nowhere else.
- `costroid lint-recipes` refuses a job that runs `costroid bill` where the code of a pull request could take the admin key.
- The list that `costroid` prints without a command has `bill` under `To a platform or a provider`, and `reconcile` under `For a ledger of your own`.

### How we checked it

- The command ran for seven days of a moved clock against stand-ins of both providers and a real Costroid Platform server. The ledger held each bill to the cent. A refused key and a day with no run showed there the same day. No real provider has been asked.

## 1.0.0-alpha.61 (2026-12-24)

### Before you move the pin

- A result object is [`costroid.result/0.31`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.31) where the month leaves out plans or clusters that the pull request does not change: `left_out.unchanged` counts the plans and says whether the clusters are left out. A reader that accepts only the versions it knows needs it.
- With a budget for the month, the title says `Within budget` only where the pull request reaches every plan of the workflow. Otherwise it says `Not over budget in what this pull request changes`, and what the month leaves out. The conclusion and the exit code are as before.

### What is new

- **`costroid init --agent none` checks Terraform and Kubernetes manifests in one repository,** on GitHub, GitLab and Azure DevOps. One comment states both with one month. A first job reads which files a pull request changes, and the side that it does not touch does not run, or ends at once on GitLab. The job that renders the charts of a branch holds no credential. A workflow that `init` wrote before needs `init` run again. [The guide](docs/infrastructure.md#beside-a-plan-or-an-agent) says how.
- `init` does not plan Terraform that names no cloud with prices here, such as a DNS provider's alone, and says so. `costroid doctor` names a directory of Terraform with such a cloud that the workflow does not plan.
- **The first line of a report names the projects that have no estimate,** three of them, and counts the rest: `Infrastructure, estimated: USD 19.04 for 2026-12, without terraform/live, which has no estimate.` It gave the sum of the others and could say that the change does not move it, although the change was to the project that is missing.
- The comment says how many plans the month leaves out because the pull request does not change them. A repository with more than ten plans was not told.

### Fixed

- A Kubernetes deployment whose manifests could not be read counts as an estimate that is missing, where `costroid.yml` states the region of its cluster. A budget was said to be kept without it.
- The first pull request of a repository with more than ten plans runs ten of them. It said that there was nothing to price.

### How we checked it

- The workflow that `init` writes for Terraform and a cluster ran on GitHub's own runners for a made repository: with everything reached, with one plan reached, and with the cluster alone reached. [The guide](docs/infrastructure.md#beside-a-plan-or-an-agent) names the runs. GitLab's and Microsoft's runners have not run it.

## 1.0.0-alpha.60 (2026-12-24)

### Before you move the pin

- A result object is [`costroid.result/0.30`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.30) where a report says one of four things: which values an estimate without a figure waits for, which release was rendered without some of its values, which unread value no release shows, or that a deployment goes. A reader that accepts only the versions it knows needs it.

### What is new

- **`costroid init --agent none` reads a repository that Flux deploys from.** It writes one line for each cluster, and `costroid infra flux clusters/production` prints what Flux deploys from that directory, with each cluster's patches, variables and chart versions. A cluster that it deploys to through a `kubeConfig` counts too, with its name before the namespace. A change to a base counts in every cluster that builds on it. What the repository does not tell, such as an encrypted value, is named. [The guide](docs/infrastructure.md#a-cluster-that-flux-syncs) says how.
- **`costroid init --agent none` reads a helmfile.** It writes one line for each environment, and `costroid infra helmfile --environment production` prints what helmfile deploys there. It needs no key: an encrypted value is left out and named, and the comment says when a pull request changes one. [The guide](docs/infrastructure.md#a-helmfile) says how.
- **An Application of Argo CD that a change takes out counts as less.** The job used to fail. The comment says that the command prints nothing after the change, because an Application that only moved to another file looks the same.
- A workflow that `init` wrote before needs `init` run again for each of the three.
- **The comment names a release that was rendered without some of its values,** where a pull request moves it, and says where they are: a Secret that only the cluster holds, an encrypted file, a secret store or a variable that the job does not have. A number of pods that such a value sets is not in the count. The manifests of a Kustomization of Flux are named the same way. Where a template turns such a value into a number, no release shows it, and the comment names the value by itself.
- **An estimate that could price nothing names what it waits for.** The comment and the result object list the keys of the usage file that would give it a figure. Only the job's log had them.

### Fixed

- `init` says when a workflow installs a chart at a version that a variable holds. Its line names no version, so it prints the newest one, and nothing said so.
- The log says when the manifests of a deployment are empty before the change and after it.

### How we checked it

- The Kubernetes check ran on GitHub's own runners, with what `init` writes for two made repositories: one with Kustomize, charts of a registry and Argo CD, and one with Flux and a helmfile. The comments had the same text and the same amounts as on another machine. [The guide](docs/infrastructure.md#how-it-was-checked) names the runs. GitLab's and Microsoft's runners have not run it.
- For nine public clusters of Flux, the command gave the same releases and workloads as Flux's own `flux build kustomization`. A stand-in rendered the charts in that comparison. No cluster ran any of it.

## 1.0.0-alpha.59 (2026-12-24)

### Before you move the pin

- A result object is [`costroid.result/0.29`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.29) where a report leaves something out, as most infrastructure estimates do. It is [`costroid.result/0.28`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.28) where a report leaves nothing else out and names the projects that have no estimate. A reader that accepts only the versions it knows needs both.

### What is new

- **The cost check for Kubernetes counts what an operator makes of its resource:** the pods, the volumes and the load balancers of a database, a queue, a search cluster or a Prometheus. It reads the resources of CloudNativePG, Strimzi, RabbitMQ, the Prometheus operator, and Elastic's and Percona's operators. It named them and counted nothing before. [The guide](docs/infrastructure.md#say-what-a-kubernetes-change-asks-for) lists the versions, and says what each operator does with a volume that is no longer needed.
- **`costroid init` reads charts of a registry, and the comment says which volumes the estimate leaves out.** It takes the chart that a workflow or an Application of Argo CD installs, unless the registry asks for a sign-in. Most public charts name no storage class. State the disk of your cluster's default class as `default` under `storage_classes` in `costroid.yml`, and their volumes have a price.
- **Costroid prices with catalog 0.4.9, read on 23 December 2026.** Claude Opus 5.6 and Claude Sonnet 5.6 have their own prices on GitHub Copilot. Costroid used to take the price of the version before and say so, and the figure is the same. Muse Ember 1.1 on Cursor costs zero, because Cursor's page prints it as free. It used to take the sheet's highest price.
- **An agent reads what a report leaves out.** The result object names the parts that wait for a quantity with the usage key that states each, and says when a cluster's volumes have no price and which key of `costroid.yml` cures it. [The guide for agents](docs/agents.md) says how to act on each field.
- A report whose infrastructure estimate is missing for some projects names them, in the result object and in the report of a comment's run on the same commit.

### Fixed

- Where one project of several has no estimate, the comment keeps what it says of the others: the parts with no price, those that wait for a quantity in the usage file, and what the change does to the price of use. The comment could say that a change does not move the cost although it raised the price of use.
- A change of volumes or load balancers alone says so in the first line. Hooks that Helm runs only for a chart's tests, a deletion or a rollback are not counted.
- The comment says when an operator refuses to run fewer pods, as RabbitMQ's does. It said that the change moves the resource.
- The comment no longer says that the estimate prices a load balancer whose class is not the cloud's own. It says that the estimate leaves it out.
- A plan whose every resource waits for a quantity in the usage file is no longer said to hold only free resources and ones that Costroid does not price yet.
- Where a comment withholds amounts, it no longer counts the web searches that a receipt leaves out. Their number times the public price is an amount.
- The longest report could pass the 65,535 characters that GitHub takes. The names of usage files, the months of a bill and the last line of the infrastructure table now give way to a count.
- `costroid doctor` no longer warns on `--values -`.

### How we checked it

- Thirty public Helm charts, each with one common change, gave the same 2,282 counts as a second program that shares no code with Costroid.
- The rules for the operators follow the source of each. No cluster ran any of them, and no bill of a real cluster was read.

## 1.0.0-alpha.58 (2026-12-24)

### Before you move the pin

- A result object is [`costroid.result/0.27`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.27) where a report says what a change does to the price of use, or what it asks of a Kubernetes cluster. A reader that accepts only the versions it knows needs it.

### What is new

- **The comment says what a Kubernetes change asks of the cluster.** `costroid infra manifests` compares the rendered manifests of the base branch with those of the change. The comment opens with how much more or less CPU and memory the pods ask for, at the least and at the most an autoscaler allows, and shows the workloads that moved. It reaches no cluster and needs no key. Of a database or another resource that an operator makes pods from, it names the resource and counts nothing.
- **`costroid init --agent none` writes that check for a repository of Kubernetes manifests,** on GitHub, GitLab and Azure DevOps. It takes the commands from your `helm` lines, Argo CD's Applications and the Kustomize overlays. Compare the lines of `DEPLOYMENTS` with what you deploy. [The guide](docs/infrastructure.md#say-what-a-kubernetes-change-asks-for) has the steps.
- **A Kubernetes change has a price for what is billed apart from nodes.** State the cluster's region under `kubernetes` in `costroid.yml`, and the estimate holds volumes, load balancers, those of an Ingress or a Gateway too, and, on EKS Fargate and GKE Autopilot, each pod. Your limits on the infrastructure hold these figures as they hold a plan's.
- Volumes that stay after their claim is gone are counted on, and each pod's ephemeral volume has a price. A load balancer that stays when its manifest goes, and a capacity that stays reserved, are counted on.
- **The comment says what the room that a change asks for is worth.** Name one of the cluster's nodes, as `node: m7g.xlarge`, beside the region. The comment states the node's price by the share of its CPU and by the share of its memory, since manifests do not say which of the two runs out first. It is the worth of room and no charge, so no limit reads it. For a machine of your own, state its size, its price and the currency.
- **The report of a comment's run keeps more of the one before it.** On the same commit it repeats what the change does to the price of use and what it asks of a Kubernetes cluster, with a link to the check that said so. It kept the month's estimate alone.
- **A large plan is priced in seconds.** One with 3,000 changed resources takes about 4 seconds on a cloud machine, where it took 23 to 27. The answers are the same.
- `init` lists the stacks of a CDK stage by their full names, such as `Prod/Shop`. You had to add them by hand.
- `pod_vcpus` in the usage file prices the vCPUs that the pods of a GKE Autopilot cluster in Terraform request, beside `pod_memory_gb`.

### Fixed

- A stack that `STACK_NAME` lists twice is refused by name. The second one was priced over the first, and nothing said so.
- Where the value of a secret parameter decides whether a stack has a resource, the estimate's log names the parameter and the resource it leaves out. It spoke of the rest of the stack.
- The templates for GitLab, Azure Pipelines and Jenkins install Costroid in an image built on Alpine. Its `sha256sum` refused an option of theirs.

### How we checked it

- The files that `init` writes for the three hosts ran on a machine of ours with Helm, kubectl and AWS's own price list, and gave one figure. None of them has run on its host.
- The rules for load balancers follow the guide and the source of the AWS Load Balancer Controller and Google's pages on GKE. No bill of a real cluster was read, and no price of Google's own list.

## 1.0.0-alpha.57 (2026-12-24)

### Before you move the pin

- A result object is [`costroid.result/0.26`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.26) where an infrastructure limit that failed on an earlier commit still fails the check. A reader that accepts only the versions it knows needs it.
- In a workflow that a comment starts, make the plan after the agent's step. A plan made before it is of the default branch, and it is not priced any more. [A plan in a run that a comment starts](docs/infrastructure.md#a-plan-in-a-run-that-a-comment-starts) shows the order.

### What is new

- **`costroid init` fits the workflow to a SAM app and to a CDK app.** It names the template and what `samconfig.toml` states. For a CDK app it adds the step that writes the template, for npm, yarn, pnpm or pip. Compare the settings it found with your own. The workflow finds the stacks of a CDK stage by the name `npx cdk list` gives them.
- **Large templates and SAM apps are priced with one setting.** Name a bucket in `TEMPLATE_BUCKET`, in the recipes for GitHub, GitLab and Azure Pipelines. The job uploads the template and the code it names, and runs none of that code. The key needs `s3:GetObject` and `s3:PutObject` on `costroid/` in that bucket.
- **The GitHub workflow for CloudFormation prices several stacks.** List them in `STACK_NAME`, as `shop jobs=infra/jobs.yaml`, where a stack may name a template of its own. A stack that AWS refuses is named in the comment, and the others keep their figures. For a CDK app, `init` lists the stacks your code names, and each is priced in the Region the code states.
- **Nested stacks are priced.** Where a pull request changes a stack nested in another, of CloudFormation or of the CDK, the comment prices what changes in it. A workflow you have already needs the recipe's new `Change set` step, and the key needs the nested stacks in its policy.
- **The estimate says what a change does to the price of use, with no usage file.** More memory for a function adds nothing to the month and makes each run dearer. The comment now says by how much, such as "the use of 8 resources costs up to 100% more", and names each usage key. Where the share depends on how much is used, it states the least and the most, over uses that cost up to 10,000 a month in the estimate's currency.
- **Fargate tasks that no service runs have a price.** A task that a schedule or a pipeline starts was listed as free, so doubling it added nothing and said nothing. The comment now says what the change does to the price of its use, and `fargate_task_hours` in the usage file puts the cost in the figure.
- A change to an AWS Batch job on Fargate says what it does to the price of the job's hours, and `fargate_job_hours` or `fargate_spot_job_hours` in the usage file puts the jobs in the figure. Before, the job definition was listed as free.
- **An agent's push does not clear a failed infrastructure limit.** In a run that a comment or a review starts, the check goes on failing until a plan runs on the new commit or a reviewer approves it. The comment links the estimate that failed.
- The action takes `infrastructure-project` beside a directory of plans, where it keeps the job's rows apart from an agent's. It refused.

### Fixed

- **A commit with no infrastructure estimate no longer reads "Within budget" beside a limit on the infrastructure.** An agent that a comment started can push a commit that no plan runs on. The check now says that the limit could not be checked, and the comment links the last estimate, with its amount and its commit.
- A plan of the default branch is no longer priced as the pull request's. The estimate's rows name their commit, and the report reads them on that commit alone.
- The estimate of a new stack is whole where a condition of its template leaves a resource out. It was said to be of the resources that change, so a budget for the month could not pass on it.
- The comment names the file that `costroid infra usage` takes for a change set, a what-if or a Pulumi preview. It named `plan.json` to everyone.

### How we checked it

- Two public apps, one of SAM and one of the CDK, and a CDK app of four stacks went from `init` to a comment with the real AWS CLI and CDK. A local stand-in answered for AWS. No change set of a real account was read.

## 1.0.0-alpha.56 (2026-12-24)

### Before you move the pin

- A workflow that reports already goes on reporting pushes alone. To have the runs of comments and issues too, change the `if` of its report job, as [`docs/existing-workflow.md`](docs/existing-workflow.md#which-events-report) shows.
- A result object is [`costroid.result/0.25`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.25) where a report keeps something of an earlier one, names a CDK construct or a template's own setting, or states an opportunity's figure that rests on a default. A reader that accepts only the versions it knows needs it.

### What is new

- **A run that an `@claude` comment or a review starts gets its check and its comment.** `report` posted for `pull_request` alone. It now asks GitHub for the pull request's newest commit, reads `costroid.yml` from the default branch, and counts the run only where the person who started it may write to the repository.
- **A comment does not clear a failed check.** A run that a comment or a review starts keeps the failure of an earlier report on the same commit, names it and links to it. An approval or a new commit clears it.
- **A comment's run keeps the estimate of its commit.** Such a run makes no plan, so its comment repeats the infrastructure estimate that an earlier report stated, with a link to it. It names the savings opportunities the change acts on too, so `costroid merged` still has the saving measured.
- **A run that an issue starts gets its check.** The action takes `agent-branch`, and `report` puts the check on the branch the agent made. The pull request opened from it has the check already, and its total counts the run. `costroid init github --existing` writes both lines.
- **An agent's run and a plan can be two jobs of one workflow.** The check and the comment state both, and the agent's job needs no credential of your cloud. `plan-result` had the report read the plans alone.
- **`costroid init github --agent none` adds the plan to the workflow you have.** Where a workflow reports an agent's runs already, it prints a patch. It refused.
- A pull request that changes a CloudFormation, SAM or CDK stack now says which savings opportunities on Costroid Platform name its resources, and whether the change ends their cost. It names the setting as the template does, and the CDK construct that makes the resource.
- **The report knows seven more fees for a version past its standard support.** They are the fees of EKS, ElastiCache, OpenSearch and DocumentDB, of Aurora and Multi-AZ clusters, and of Azure's PostgreSQL and MySQL servers. Where Costroid Platform has an opportunity for one, the pull request that upgrades is told that it ends the fee, and one that keeps the fee gets the setting that ends it. A CloudFormation template, or a Pulumi program with `aws-native`, that only leaves the version out is not told so, because AWS does not say that the version moves.
- An estimate of a CloudFormation change set, or of a Pulumi preview with `aws-native`, says when a price rests on the default of a property that the change takes out. AWS does not say whether the old value stays.
- **`init --receipts` has the check read what developers state about their own machines.** One person turns it on for the repository. Each developer still posts their own receipt.
- **You can now edit your receipt in place.** The check reads it when you were the last to edit the comment. It refuses a receipt that someone else edited.
- **The line on developers' machines moved up and says more.** It stands right under the verdict and says what the figure leaves out: sessions it could not read, commits made since, and other people's work. No budget reads it, as before. The commit is in a receipt of version 0.2, and `costroid receipt` still prints 0.1.

### Fixed

- A Dataproc Metastore service that scales is priced at its smallest size after an update, no longer at nothing.
- In a Pulumi stack with `aws-native`, the upgrade of an Aurora cluster ends the fee for the old version of its instances in the estimate. The fee stayed in the month after.

### How we checked it

- The runs of comments, reviews and issues were tested against a stand-in for GitHub. None has run on GitHub itself yet.
- GitHub named the last editor of an edited comment to a workflow that can only read pull requests, on a public repository. A private one was not asked.
- A template that CDK 2.1152.0 wrote gave the ARNs and the constructs. No change set of a real account was read, and no real bill with one of the seven fees.

## 1.0.0-alpha.55 (2026-12-24)

### Before you move the pin

- **The monthly total of a change can move, up or down.** Where a setting has left your Terraform but still stands in the cloud, both months now take its price. `policy.infrastructure_budget` and `policy.infrastructure_increase` hold the new figures, so a check can start to fail or to pass.
- On Azure Pipelines the template you have keeps working. To take the new one, run the same `init` command again with `--force`. It replaces the file, so compare the two before you commit, and put your own edits back.

### What is new

- **`init` writes a plan for each environment on Azure Pipelines too, and names the values no file gives.** It did so on GitHub and GitLab alone. On Azure DevOps, one directory with a file of values for each environment got one plan, which failed every time.
- **On GitLab, `init` puts its jobs in a stage your pipeline has, and `doctor` fails a template in a stage it lacks.** GitLab refuses a whole pipeline when one job names a stage that `stages` leaves out, so our template could stop your own jobs too.
- **A row says when Claude Code's reply ended early.** Claude Code 2.1.349 and later marks a reply it stopped reading or that broke off, and says that the output count of one can be an estimate. `costroid serve` now keeps that word on each row of the request. The price is worked out as before.
- **A page for teams that use Claude Approvals.** [`docs/claude-approvals.md`](docs/claude-approvals.md) sets up both checks, one on who approves a change and one on what its agent cost. Neither reads the other. We have not run the two together.

### Fixed

- **A setting that the change takes out of the configuration is priced by the value it keeps.** A provider leaves many settings as they are when the configuration no longer states them, as the architectures of a Lambda function. Both months took the default, so the total was wrong and the difference right. An Elastic IP address attached by another resource is in use, and a health check of a load balancer costs nothing in a change set that takes it away.
- A database instance follows a setting its cluster changes, a scaling group follows a new minimum or maximum, and a node pool follows its cluster's zones.
- **An ECS Express service in a CloudFormation change set has a price for its tasks when it states a scaling target.** It had none, and the report said so.
- **A Pulumi preview that changes a resource, such as a launch template, no longer loses the price of what uses it.** Before, an Auto Scaling group whose launch template changed had no price after the change, and the estimate showed too little.
- An AlloyDB instance that names no machine type is priced as the default machine. It had no price where the state held an empty name.
- `init github --agent none` told a team whose workflow already reports an agent to pass `--force`, which would replace that workflow. It now says where in it the plan goes.
- On GitLab, `init` no longer asks for the address of the state where `.gitlab-ci.yml` sets `TF_HTTP_ADDRESS`.

### How we checked it

- A test takes each setting that can stay behind out of every Terraform test plan that states it, one at a time, and holds both months to the plan that states it. The providers of Azure and Google planned their 11 kinds of resource from a state we wrote. Nothing was applied in a cloud.
- The Azure step that `init` writes ran with Terraform 1.17.3 on our own machine. No pipeline ran in an Azure DevOps organization or on GitLab.com.
- In a Pulumi preview, the `aws`, `azure` and `gcp` providers keep the value of a setting that leaves the program, and both months have it. With `aws-native` and `azure-native` the month after the change has the default.

## 1.0.0-alpha.54 (2026-12-24)

### Before you move the pin

- **`policy.infrastructure_increase` holds the right difference, so a check can start to fail.** The wrong figure that 1.0.0-alpha.53 names is cured. The limit is the same, and both months of the difference are now right: the one before the change and the one after it. A change that adds more than its limit and passed before does not pass now.
- **The month after the change can be another one where a group stays on an old version of its launch template.** Earlier releases read that month from the new template. The same goes for an ECS service that stays on an old revision of its task definition. A `policy.infrastructure_budget` can pass or fail because of it.
- The month after the change is higher where a `removed` block forgets a resource with `destroy = false`. That resource goes on running, and `policy.infrastructure_budget` now counts it too.
- Costroid's comment on GitHub can end with one more hidden line, which names the opportunities of Costroid Platform that the change acts on. It holds their ids and the commit, and no amount. If you do not use Costroid Platform, nothing changes here.
- The month after the change is higher where a `dynamic` block of Terraform or OpenTofu makes something that costs. No release before this one priced it or named it, so `policy.infrastructure_budget` and `policy.infrastructure_increase` can both fail a change that passed.

### What is new

- **Nobody has to copy a line any more to have a saving measured.** When a change ends the cost that an opportunity on Costroid Platform names, `costroid merged` tells the platform after the merge, and the platform measures the saving from there. It reads the ids from Costroid's own comment on the last commit of the pull request, so it needs no new permission. This is for GitHub. On GitLab the line still goes in the description, because a job's own token there cannot read the comments.
- **The report knows the cheaper settings you follow.** Add a list from `costroid infra savings` to Costroid Platform, and a pull request that makes one of its settings says so. It says so only when the plan gives every resource of the entry each setting the list names. This needs a Costroid Platform that takes `integration/v0.18`.

### Fixed

- **The month before a change is priced from what stood then.** It was priced as if the change were made already, for a resource that takes its price from another one. Doubling the launch template of a group of 4 `m7i.large` instances that runs its newest version read as no change. At the prices of our tests it adds USD 348.19 a month. This was wrong for:
  - A change to a launch template, a task definition, a cluster or any other resource that another one takes its price from.
  - A resource whose block the change removes. An ECS service had no cost before the change, and an Infrequent Access log group had the price of a standard one.
  - A setting that turns a charge on. The provisioned pollers of a Lambda event source had a cost on the side that has none.

  This holds for plans of Terraform and OpenTofu, change sets of CloudFormation, previews of Pulumi and the what-if of Azure.
- The same holds for a setting that the change takes out of the configuration. An ECS service that left `launch_type = "FARGATE"` for a Spot capacity provider had no cost before the change. A group of 2 that left a mixed instances policy of `m7i.xlarge` for its `m7i.large` template read as no change. At our test prices it takes USD 174.10 a month off.
- **The month after a change is priced from the version that is used then.** Earlier releases read a launch template and a task definition as the change leaves them, also where a resource goes on using the old one:
  - A group that names version `1`, or that names no version while the default version stays, keeps its instances when the template changes. At our test prices, a group of 4 `m7i.large` instances costs USD 297.60 a month on both sides when its template moves to `m7i.xlarge`. Earlier releases read USD 645.79 after the change.
  - A service that ignores changes to its `task_definition` stays on the old revision.

  The estimate now reads the version from the state. This holds for Auto Scaling groups and their mixed policies, EKS node groups, EC2 and Spot fleets, new instances, ECS services and task sets, launch configurations, and Google's instance groups. It holds for change sets and for previews of Pulumi too.
- **A version that the plan does not state has no figure.** A plan holds the newest version of a launch template, and the one before when it changes. A group on version 1 of five is named with that reason, on both sides. A change set states no version numbers, so a group is priced there when its template takes the number from the launch template with `LatestVersionNumber`.
- An instance whose launch template the plan does not state is priced On-Demand, and the estimate now says so. A group or a node group whose launch template it does not state now names the volumes it leaves out.
- An ECS service or task set that stands with a launch type and names none in its configuration is priced by the one it has, on both sides. It had no cost.
- **A resource that the plan forgets stays in the month after.** It read as deleted. Where the same change makes it again, the old one is listed beside the new one, as `aws_instance.web (kept)`.
- Where the state does not tell which resource another one used before the change, the part has no price before it. The comment names it, and no figure is guessed.
- **What a `dynamic` block makes has its price.** Every release before this one left it out and said nothing. An `m7i.large` with a volume of 1,000 GB from `dynamic "ebs_block_device"` read USD 75.04 a month at our test prices, and is USD 155.04. A table's index and the rules of a web ACL were left out in the same way, and the estimate still called their figures complete. The estimate now reads these blocks where the plan states them, in modules and inside other blocks too. When `for_each` waits for the apply, some of these blocks can still not be told from none. [`docs/infrastructure.md`](docs/infrastructure.md#a-plan-made-of-modules) says which.
- A volume, a table's index or a web ACL's rule that a resource of its own makes counts once. When a server with an attached volume was deleted, the volume counted twice in the month before.
- An Auto Scaling group that moves from a launch template to a mixed instances policy, or back, is priced from the template it moves to. The plan goes on stating the one it leaves, and that one was read.
- A resource that a change removes says so where the plan does not tell what it cost, such as a group whose launch template the plan does not hold. It had no line and no word, and the change read as one that saves nothing.

### How we checked it

- Two plans of `dynamic` blocks that Terraform 1.17.3 and the AWS provider 6.75.0 wrote are priced against figures worked out by hand, one of new resources and one of resources that run. Both use invented data and no account.
- Each of our 580 test plans of Terraform is held against its own reverse: the month before one is the month after the other. Where a plan does not state enough for that, the part has no price and is named, and never another figure. The same plans are held again as change sets and as previews. No plan of a company was read.
- The built command ran against a Costroid Platform on the same machine, with invented data. The report named the settings of a list, and `costroid merged` sent their ids. A merge in a real GitHub workflow has not been tried.

## 1.0.0-alpha.53 (2026-12-23)

### A wrong figure that is not cured yet

- **`policy.infrastructure_increase` can pass a change that adds more than its limit.** Some resources take their price from another one: an Auto Scaling group from its launch template, an ECS service from its task definition. Where the change edits or removes that other one, the month before the change is read as if the change were made already. The difference is then too small, and can read as zero. The rule has done this since 1.0.0-alpha.50, which brought it. A resource that a `removed` block forgets and that goes on running can also be left out of the month after.
- **What is right:** the month after the change, but for that last case. `policy.infrastructure_budget` holds that month to an amount and never uses the one before. Set it beside the other rule until a release says that this is cured.

### Before you move the pin

- **A workflow you have keeps doing what it does.** Most of this release is in what `costroid init` writes. To get it, run the same `init` command again with `--force`. That replaces the file, so compare the two before you commit, and put your own edits back.
- On GitLab, take the whole template with the new pin. `costroid:terragrunt` is a new job in it, and runs only with `COSTROID_PLAN: terragrunt`.
- Where a run prices a directory of plans and only one plan is in it, the comment now names that plan. It named none before.
- A result object is `costroid.result/0.24` where a change reached more than ten plans. Any other report writes the version it wrote before.
- The program now holds `hashicorp/hcl`, unmodified, under the Mozilla Public License 2.0. `NOTICE` has the licence and the place of the source.

### What you can now do

- **Find what already runs and could cost less.** One command reads a Terraform or OpenTofu state:

  ```sh
  terraform show -json | costroid infra savings -
  ```

  It names each setting that does the same for less, what it saves a month at list price, what to write and what the next apply does to the resource. Several states are read together, with one sum. A state holds secrets: it is read on your machine, sent nowhere and saved nowhere. `--json` prints the same as `costroid.savings/0.1`. [`docs/savings.md`](docs/savings.md) has the settings and what leaves your machine.
- **Get a workflow that needs fewer edits.** `costroid init --agent none` now looks for what a plan needs beside its files, and writes it for GitHub and GitLab:
  - A plan for each environment, production first, where one directory has a file of values or of the state's settings for each.
  - The values and the state's settings that no file gives, read from a secret or a variable. `init` prints the commands that set them.
  - A sign-in for each cloud the Terraform names, and on GitHub the host and the token of other services it reads, such as Cloudflare or Datadog.
  - The version of Terraform that the modules in the repository ask for, too.

  It leaves out a plan that would fail until you add something, and says what that is. [`docs/infrastructure.md`](docs/infrastructure.md#what-a-plan-needs-beside-its-files) has the list.
- **Plan only the directories a pull request changes, where there are more than ten.** `init` used to write ten plans and leave the rest to you. On GitHub and GitLab the workflow now lists them all, and a first job starts the ones that read a file the pull request touches, ten at most and production first. When more than ten changed, the comment says so and no limit counts as kept. `costroid infra changed` is the command behind it. [`docs/infrastructure.md`](docs/infrastructure.md#more-than-ten-plans) says what changes a plan.
- **Price the plans that HCP Terraform makes.** `costroid init github --agent none` finds a workspace of HCP Terraform or Terraform Enterprise and reads its plan with a token that can only read runs. The job holds no key of your cloud. Where the plan leaves out what a price needs, the resource is not priced and the comment says why. [`docs/infrastructure.md`](docs/infrastructure.md#plans-in-hcp-terraform) says what the token needs.
- **Price the units a pull request changes with Terragrunt on GitLab, Azure DevOps and Jenkins.** `costroid init` finds a `terragrunt.hcl` and writes that plan, as it does on GitHub.

### Fixed

- `init` asked for a `MODULES_TOKEN` for modules that are public. The workflow now runs without one, and only a private module needs it.
- The offer to move to a newer version now says that MySQL on Azure, Cloud SQL, EKS and GKE move one version at a time. Azure refuses to go from MySQL 5.7 to 8.4 in one step.

### Not proven yet

- The reading of HCP Terraform's plans has not run against HCP Terraform itself. It ran against a stand-in on our own machine. All 580 plans of our tests cost the same in its form as in the whole one.
- No workflow of this release has run on GitHub or Azure DevOps, or on a Jenkins server. On a real GitLab, the list of plans and Terragrunt ran with a stand-in for the plan itself.
- We ran `init` on 78 public repositories and read what it wrote. 36 need no edit of the file, and 17 more need none for the plans `init` writes. That is a reading: none of those plans ran, and the secrets still have to be set.
- No sign-in with `--auth oidc` has reached a real cloud, and no plan has read one of the other services with the token `init` asks for.
- The guard against a workspace that does not exist ran with a state on disk, and with no state in S3 or another store.
- `costroid infra savings` has read no state of a company. It read the states of 29 public examples, applied to a stand-in for AWS, and those of our own test plans. No saving has been held to a bill.

## 1.0.0-alpha.52 (2026-12-23)

### Before you move the pin

- **Budgets count web searches, so a check can start to fail.** Anthropic charges USD 10 for 1,000 searches, beside the tokens, and OpenAI charges for each search too. Costroid named those searches and left them out of the cost. They are now part of the cost, of every limit in `costroid.yml` and of the cap. If a check starts to fail, read its first line: it names the searches when they are what took the run over. Then raise the limit by what your runs spend on searches, or turn the search tool off in the agent.
- **Move every pin of a repository in one change, and upgrade a service of your own first.** Rows have a new token class, `web_search`. A release up to 1.0.0-alpha.51 refuses a file that holds it: a report job on the old pin exits 125, and an older `costroid serve` answers 422 and stores nothing. This release reads the rows of older ones.
- A result object whose figure holds a search is `costroid.result/0.22` or later. A reader that accepts only the versions it knows needs it.
- An estimate has more rows than before, and no other total. A SKU that a change stops using has a row at zero.
- **A usage file beside your plan is now read.** With no `costroid-usage.yaml` at the repository's root, the action and `costroid infra estimate` read the one in the plan's directory. An estimate that left that file out can change, and a `policy.infrastructure_budget` with it. The log and the comment name the file.

### What you can now do

- **See more settings that would cost less on the pull request.** The comment now also offers:
  - Graviton classes for RDS, Aurora, DocumentDB and Neptune: a `t3`, `m5` or `r5` class gets the `t4g`, `m6g` or `r6g` class of the same size, where the engine's version runs on it. For a database that already runs, it says that the change restarts it and when AWS applies it.
  - Premium SSD v2 for an Azure Premium SSD that states its zone and is attached with no host caching, at the size, the IOPS and the throughput it has now.
  - Premium v3 for an App Service plan of `S1` to `S3` or `P1v2` to `P3v2`, at a size with at least the same cores and memory.
  - `gp3` for an EBS volume that states no `type`, which AWS makes `gp2`.
- **See what data to S3 and DynamoDB costs through a NAT gateway.** AWS makes no charge for a gateway endpoint that carries the same data. When a plan adds or changes a NAT gateway and shows no such endpoint in its VPC, the comment states the price of a GB, the endpoint to add and what to check first. It gives no sum, because a plan does not say how much data goes there. The result object holds these under `avoidable_charges` and is then `costroid.result/0.23`. `comment.cheaper_settings` turns them off with the cheaper settings. [`docs/infrastructure.md`](docs/infrastructure.md#data-that-a-free-endpoint-carries) has the rules.
- **See what a run's web searches cost**, in the comment, the terminal, the result object and the exported rows. [`docs/bases.md`](docs/bases.md#web-searches) has the prices and what is still left out.
- **See the change at each SKU.** `costroid/sku_monthly_change` on a row says what the change adds or takes away there, so a move from one instance size to another reads as two amounts.
- **Tell Costroid Platform that a plan has no price or changes no cost.** The figure of an earlier commit no longer stands for it. No new setting, token or scope is needed.
- **Plan only when the infrastructure changes.** [`docs/infrastructure.md`](docs/infrastructure.md#plan-only-when-the-infrastructure-changes) has a job to paste for GitHub Actions and one for GitLab. It looks at the change itself, so the check still posts and an old figure does not stay.
- **Plan every directory of a Terraform repository.** `costroid init --agent none` now writes a plan for each directory it finds, up to ten, on GitHub, GitLab, Azure DevOps and Jenkins. One comment states the sum of them, and names the directory beside each resource. [`docs/infrastructure.md`](docs/infrastructure.md#several-directories) shows how to add one by hand.
- **Plan with no cloud key stored in your repository.** `costroid init --agent none --auth oidc` writes a plan that signs in to AWS, Azure or Google Cloud with the job's own token. [`docs/infrastructure.md`](docs/infrastructure.md#sign-in-with-no-stored-key) has the commands that make each cloud trust it.
- **Make a credential that can only read.** The guide now has the commands for AWS, Azure and Google Cloud, and [lists what each cloud's reading role leaves out](docs/infrastructure.md#make-a-credential-that-can-only-read).
- **Plan with OpenTofu.** `costroid init --agent none` sees which of the two a repository runs and writes the plan for it. On GitLab, Azure DevOps and Jenkins the setting is `TERRAFORM_DISTRIBUTION`.
- **Price every unit a pull request changes with Terragrunt.** `costroid init github --agent none` writes one job that plans those units and no other. One comment states the sum of them, and names the unit beside each resource. [`docs/infrastructure.md`](docs/infrastructure.md#terragrunt) has the command.
- **Plan with modules from private repositories.** Where your Terraform or Terragrunt calls a module in another repository of your organization, `costroid init github --agent none` gives the plan step a token that only reads it, and links to the page that makes one. [`docs/infrastructure.md`](docs/infrastructure.md#modules-in-private-repositories) says what the token opens and when it ends.
- **Price a directory of plans at once.** `costroid infra estimate --plan`, `costroid prices build --for-plan` and the action's `infrastructure-plan` take a directory. Each plan in it is [a project named after its path](docs/infrastructure.md#a-directory-of-plans).

### Fixed

- On GitLab, Azure DevOps and Jenkins, `costroid init --agent none` named the sign-in of AWS alone. It now names the one of the cloud your Terraform uses.
- On a network that reaches GitHub and blocks Sigstore, the install script named a mirror as the one way on. It now also names the install by hand, which checks the SHA-256 and no signature.
- **A very long report left the pull request with no check.** GitHub refuses a comment over 65,536 characters, and a check whose summary or text is over 65,535. A report that would pass that size now shortens its long lists and counts what it left out. The verdict, the total and every figure stay whole. [`docs/agents.md`](docs/agents.md#when-a-report-is-too-long) says what gives way first.
- `costroid emit-otlp` sent more than one span for a request that reads or writes a cache.

### Not proven yet

- `--auth oidc` has not signed in to a real account of any cloud. Its steps for AWS and Google Cloud ran against stand-ins on our own machine. The one for Azure has not run.
- The workflows for several directories and for OpenTofu have not run on GitHub or Azure DevOps. The ones for several directories ran on a real GitLab and a real Jenkins.
- The workflow for Terragrunt ran with the real Terragrunt on our own machine, with units that hold no resource of a cloud.
- The token for modules in private repositories has not read one on GitHub. The settings that hand it to Git ran with Terraform, OpenTofu and Terragrunt against repositories on our own machine.
- No plan of a public module met the conditions for the offer of Premium SSD v2, so only our own test plans have shown it.
- The searches, the change at each SKU and the word that a plan has no price are held to the published `integration/v0.16`. No batch of it has gone to a live platform yet.

## 1.0.0-alpha.51 (2026-12-23)

### Before you move the pin

- **Expect a higher figure for some plans.** Nine more AWS types have a price, more of a Google Cloud plan is priced, and so is the compute of more PostgreSQL servers on Azure. What the plan costs has not changed. More of it is counted, so a `policy.infrastructure_budget` can fail where it passed.
- **Expect another figure for a plan that uses a lot.** The estimate now counts the use of the whole plan towards the steps of a price, as the bill does. That lowers most totals that pass a step. A total rises a little where a free amount was taken off once for each resource. Under Fixed is what was wrong.
- If your usage file states `indexing_ocu_hours` or `search_ocu_hours` on an `aws_opensearchserverless_collection` that belongs to a collection group, move them to the `aws_opensearchserverless_collection_group`. AWS bills the group. The old place still works, and hours stated in both places count twice.

  ```yaml
  # Before
  resources:
    aws_opensearchserverless_collection.docs:
      indexing_ocu_hours: 1488
      search_ocu_hours: 1488
  ```

  ```yaml
  # After
  resources:
    aws_opensearchserverless_collection_group.shared:
      indexing_ocu_hours: 1488
      search_ocu_hours: 1488
  ```

- **`costroid serve` stops at start, with exit 2, on a `--gitlab-host` that no token could match**: one with a scheme, a port or a path, `github.com`, or an issuer that two hosts share. It used to start and refuse each token. [`docs/serve.md`](docs/serve.md#a-gitlab-on-another-port-path-or-issuer) shows how to state a port or a path.
- On GitLab.com, `costroid:merged` in the new template also runs on a schedule and on a start by hand on the default branch. It needs no new token or scope.
- **If `costroid init` of 1.0.0-alpha.50 wrote your infrastructure workflow, run it again with `--force`.** It stopped reading a file of Terraform at the first comment, so it could write the sign-in of another cloud or plan a module by itself. Keep the edits you made: `--force` writes the file anew.
- On a GitLab you run, a project that already sets `COSTROID_PLATFORM_URL` and `COSTROID_PLATFORM_AUDIENCE` now sends its rows and merges, once an administrator has added the server on Costroid Platform. Until then the jobs warn and the pipeline passes.

### What you can now do

- **Price nine more AWS types**: Aurora DSQL, DMS Serverless, private connections to MSK, the VPC endpoints of OpenSearch and OpenSearch Serverless, OpenSearch Serverless collection groups, trust stores of a load balancer, the logs AWS services deliver through CloudWatch, and data protection policies of SNS. The estimate now prices 604 resource types. We found the gaps by planning 282 examples of 126 public Terraform modules.
- **See fewer free resources named as unknown.** 2,261 types are known to have no charge of their own, up from 2,242. On Azure the maintenance windows of an AKS cluster and the sign-in settings of a container app are among them.
- **Price a Google Cloud plan whose provider states no region.** Most published modules leave the region out, and every resource that did not state its own was named as not priced. What has one price in the whole world, such as a secret, a topic or a global address, is now priced. A part that needs the region is named with what is missing. The same holds for AWS services with one price worldwide, such as Route 53 and CloudFront.
- **See which project's estimate is missing.** When a pull request changes several Terraform projects and one plan fails, the comment names that project if each `costroid infra estimate` has a `--project`. The Atlantis recipe gives one.
- **Show the merged share of a GitLab.com project on Costroid Platform.** `costroid:merged` now also sends which merge requests closed without a merge in the past 14 days. Set `COSTROID_SINCE` for one start by hand to read further back. The job's ID token goes with them. [`docs/export.md`](docs/export.md#on-gitlab-ci) has the details.
- **Send rows and merges from a GitLab you run to Costroid Platform.** An administrator adds the server once, by its host, on the CI integration page. It needs no proof and no daily job, and the platform never calls your GitLab. With the server's public keys pasted there too, a merge reads "Verified by your GitLab". [`docs/connect.md`](docs/connect.md#on-a-gitlab-you-run) has the steps.
- **Set up a Terraform repository of Azure or Google Cloud with one command.** `costroid init github --agent none` now writes that cloud's sign-in, and the Terraform version the repository asks for. Where it finds several directories, or none, it says so and names them.
- **Sign in to `costroid serve` from a GitLab on another port, under a path or with an issuer of its own**, with `--gitlab-host gitlab.example.com=https://gitlab.example.com:8443`.

### Fixed

- **A price that falls with volume started again at its first step for every resource.** Ten load balancers that each send 9 TB a month to the internet paid the first price for all of it. A provider adds that use up, over an organization's accounts on AWS, a billing profile on Azure and a billing account on Google Cloud. The estimate now does the same for the resources of a plan, those that stand before the change first, so a new one never moves the price of an old one. What else the account uses is not in a plan, and a note says so. [`docs/infrastructure.md`](docs/infrastructure.md#prices-that-change-with-volume) has the rules.
- Some prices never left their first step: data to the internet from Azure and Google Cloud, data out of Azure Bastion, DNS zones past the 25th, HSM keys, custom metrics of CloudFront and S3, and the volume prices of 16 Google Cloud types.
- A free amount came off once for each resource in Amazon Macie, MemoryDB, EventBridge Scheduler, Security Hub, Managed Service for Prometheus, ECR Public and CodeCommit. It now comes off once for the plan. The monthly fee of managed dedicated IP pools in Amazon SES also counts once for a Region.
- A large plan with a large usage file was slow, because each quantity was looked for in every entry of the file. A plan of 10,000 resources with 7,000 entries takes about 2 seconds, where it took 27.
- A PostgreSQL flexible server on Azure of a series that Azure prices by the vCore, such as `GP_Standard_D2s_v3`, had no compute price. It is now the size's vCores times that price, twice with high availability.
- A PostgreSQL flexible server written with `azapi`, Bicep or Pulumi that states no storage size was left out whole. Now only its storage is.
- A merge whose pipeline GitLab cancelled, because another push followed at once, had no merge fact. The next run of `costroid:merged` sends it.
- On GitLab, a project whose push to the default branch starts no other job now sends its merges. Before, GitLab started no pipeline there.
- A merge or a close that came after the job's token goes with the next run of `costroid merged`, which says how many wait. Costroid Platform refuses them under the earlier token.
- The estimate said that a provider's region could not be resolved where the provider stated none.
- `costroid init` reads a file of Terraform past its first comment.
- The comment for a missing plan blamed a fork's pull request alone. It now says that the step before it failed or did not run, as its log says.
- With two `google` provider blocks in a plan, the first five global forwarding rules of a project were counted once for each block.
- The estimate said that logs AWS services write to a log group have no price yet. They are priced on the flow log or the log delivery that sends them.

### Not proven yet

- What 1.0.0-alpha.50 lists as not proven still stands. On a self-managed GitLab CE 19.5.1 the jobs sent an agent's rows, an infrastructure estimate, merges, closures and sweeps to a test instance of Costroid Platform. Nobody has sent closures or a sweep from gitlab.com yet.

## 1.0.0-alpha.50 (2026-12-23)

### Before you move the pin

- **Move every pin of a repository in one change, and upgrade a service of your own first.** Rows have a new column, `ResourceId`. A release up to 1.0.0-alpha.49 refuses rows that hold it: a report job on the old pin exits 125, and an older `costroid serve` answers 422 and stores nothing. This release reads the rows of older ones.
- `costroid export --format focus-csv` writes the new column too. A loader with a fixed list of columns needs it.
- On GitLab, a project that already sets `COSTROID_PLATFORM_URL` sends each merge request's rows, and each merge, once it takes the new template. The token then needs `rows:write` and `merges:write`. Without them the two jobs warn and the pipeline passes.

### Read this if you estimate a Terraform or OpenTofu plan

Expect a higher figure for the same plan. The estimate now prices 595 resource types of AWS, Azure and Google Cloud, where 1.0.0-alpha.49 priced 143 and named the rest without a price. What a plan costs has not changed. More of it is counted.

- **Spot capacity on AWS and Azure is counted.** 1.0.0-alpha.49 left most of it out of the total and said so.
  - AWS's price list holds no Spot price, so the estimate takes the On-Demand price and says that it is the most a Spot instance can cost. State what you pay with `spot_price_percent` in the usage file. [`docs/infrastructure.md`](docs/infrastructure.md#aws-spot-prices) shows how.
  - On Azure the row takes the Spot price of the size, with the day it was read.
- **A `policy.infrastructure_budget` can fail where it passed.** Read the comment's new rows before you raise the amount. The budget now also runs where the agent's job failed or wrote no rows. It was skipped there.
- **A plan that ended in an error is refused**, with exit 125 from `costroid infra estimate`. Terraform still writes such a plan, and it read as one with nothing to price.
- **A budget no longer passes on part of a plan.** A plan made with `-target`, or one that defers a change, leaves resources out. A budget on it still fails when the part shown is over the amount. Otherwise the check says that the whole month could not be judged. [`docs/infrastructure.md`](docs/infrastructure.md#a-plan-that-leaves-resources-out) says how Costroid tells.
- **The comment can name a cheaper setting**, as described below. `comment.cheaper_settings: false` in `costroid.yml` turns that off.
- A plan whose priced types have no price in the bundle states no monthly figure. It read USD 0.00. A plan of free resources alone is an estimate of zero, and passes any limit.
- A result object that states a cheaper setting, or an estimate of only part of the resources, is [`costroid.result/0.21`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.21). One that judges the new `infrastructure_increase`, or comes from a workflow with no agent, is at least [`0.20`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.20). A reader that accepts only the versions it knows needs both.

A resource the estimate cannot price is still named and never counted as zero.

### What you can now do

- **Get a plan's monthly cost with one command.** `costroid infra estimate --plan plan.json` reads the public price lists for what the plan needs, prices the plan and keeps the prices for the day. For Google Cloud it needs a key for Google's price list. With `--prices` it reads the prices you built and makes no network call, as before. [`docs/infrastructure.md`](docs/infrastructure.md#a-first-figure) goes from an empty folder to a first figure.
- **Price a repository's Terraform pull requests with no coding agent and no model key.** `costroid init github --agent none` writes the workflow, [`recipes/github-terraform-plan.yml`](recipes/github-terraform-plan.yml). It plans the pull request, prices the plan and posts the check and the comment. Your cloud's credential reaches the plan step alone. In a workflow of your own, the action's `stage: estimate` and `agent-result: none` do the same.
- **Price infrastructure that is not Terraform.** `costroid infra estimate --plan` also reads:
  - The what-if of [a Bicep file or an ARM template](docs/infrastructure.md#estimate-a-bicep-or-arm-deployment).
  - The change set of [a CloudFormation, SAM or CDK stack](docs/infrastructure.md#estimate-a-cloudformation-sam-or-cdk-stack).
  - The preview of [a Pulumi stack](docs/infrastructure.md#estimate-a-pulumi-stack), in any of Pulumi's languages.
  - `costroid init github --agent none` finds which one the repository holds and writes its workflow.
- **Use it where your team builds.** The same estimate, comment and limits work [on GitLab](docs/gitlab-infrastructure.md), [on Azure DevOps](docs/azure-devops.md), and [on Jenkins, Atlantis or another build system](docs/other-build-systems.md). A pull request that changes several Terraform projects gets one comment, which names the project beside each resource.
- **See a setting that costs less, on the resource the pull request changes.** When a new or changed resource has one, the comment says what it would cost less a month at list price, what stays the same, and which page of the provider says so. `gp2` to `gp3` is one. A database version that no longer pays for extended support is another. The figure is an estimate and is in no total. [`docs/infrastructure.md`](docs/infrastructure.md#cheaper-settings) lists every rule.
- **Hold what a pull request adds.** `policy.infrastructure_increase` states an amount a month and its currency, and an amount of `0` lets no pull request add cost. A part with no price is left out of the increase, and the comment names it beside the verdict. [`docs/policy.md`](docs/policy.md#the-infrastructure-increase) says how it is counted.
- **Read what a change adds without opening a section.** The comment states each estimate and what the change adds or takes off under the agent's figure. The table of rows starts with the resources whose cost moves most, and a `Monthly change` column shows the move.
- **Fill in what a plan cannot say.** `costroid infra usage --plan plan.json` writes a usage file with a line for each value the estimate waits for, such as the GB a gateway processes, with its unit price beside it.
- **Let last month's bill fill them in.** With your bill on Costroid Platform, `costroid infra usage --platform-url` reads the quantities there. For a resource the change creates, it takes the middle value of three or more like it. The comment says how many quantities came from the bill. [`recipes/github-usage-from-bill.yml`](recipes/github-usage-from-bill.yml) opens a pull request with the new file each month. This needs a Costroid Platform that takes `integration/v0.13`.
- **Price many more resources of a plan.** A row of [`docs/infrastructure.md`](docs/infrastructure.md#what-it-prices) says for each type what is priced and what is not.
  - On AWS:
    - Site-to-Site and Client VPN, Direct Connect, Global Accelerator, Network Firewall, DNS Firewall, WAF, Shield and IP address management.
    - DocumentDB, Neptune, Redshift, RDS Proxy, database snapshots, DMS, Amazon MQ and Managed Airflow.
    - Spot and EC2 fleets, dedicated hosts, capacity reservations, Batch, Elastic Beanstalk, App Runner and EKS hybrid nodes.
    - EMR, Glue, Athena, SageMaker, Bedrock's provisioned throughput and custom models, Step Functions and EventBridge.
    - GuardDuty, Security Hub, Inspector, Macie, Detective, Security Lake, CloudTrail, Config and AWS Backup.
    - AppSync, AppConfig, Amplify, Cognito, SES, CodeBuild, CodePipeline, CodeArtifact, Directory Service, Transfer Family, Managed Grafana, Managed Prometheus and Synthetics.
    - The CloudWatch alarms a scaling policy makes.
    - An instance made from a launch template, with the template's type, volumes and address.
  - On Azure:
    - Firewall, VPN and ExpressRoute gateways and circuits, Virtual WAN, Bastion, Front Door, Traffic Manager, Application Gateway for Containers, network peering, DDoS protection and private DNS resolvers.
    - SQL Managed Instance, Synapse, Data Explorer, Databricks, HDInsight, Fabric, Stream Analytics, Cache for Redis, Managed Redis and AI Search.
    - Azure OpenAI deployments, Machine Learning compute and bots.
    - Service Bus, Event Hubs, Event Grid, Relay, IoT Hub, IoT Central, Digital Twins, Data Factory, Automation, SignalR, Web PubSub, App Configuration, Batch, Container Instances and Static Web Apps.
    - NetApp Files, Managed Lustre, Elastic SAN, Azure Backup, Site Recovery, images and disk snapshots, the tables of Log Analytics, Azure Monitor's alerts and web tests, and Managed Grafana.
    - The SQL Server licence of an image, the load balancer and the Premium tier of an AKS cluster, and Domain Services.
    - Dedicated hosts, DNS resolver policies, and Azure Monitor workspaces with their Prometheus rules.
    - The extended support fee of an old PostgreSQL or MySQL flexible server.
  - On Google Cloud, whose prices have not yet been checked against the live API:
    - Every kind of load balancer rule, Cloud VPN, Interconnect, Cloud Armor, Cloud NGFW and Cloud IDS.
    - AlloyDB, Spanner, Bigtable, Firestore, Filestore, NetApp Volumes, Managed Lustre, Parallelstore and Memorystore.
    - App Engine, Cloud Run functions of both generations and worker pools, Dataproc, Dataflow, Data Fusion, Metastore, Composer, Managed Kafka, Workbench and Workstations.
    - Vertex AI serving, Conversational Agents, Document AI, Agent Search, Apigee, Integration Connectors and Healthcare stores.
    - Cloud Build, Cloud Deploy, Cloud Tasks, Workflows, Eventarc, certificates and private authorities, Cloud Logging, custom metrics and uptime checks.
    - The extended support fee of an old Cloud SQL version, and of a GKE cluster on the Extended channel.
    - Snapshots, storage pools, Backup and DR, VM reservations and BigQuery commitments.
- **Price resources of Azure's `azapi` provider**, which most of Microsoft's own Terraform modules use. 150 of its Azure types take the price of the `azurerm` type that makes the same thing, among them virtual machines, scale sets, AKS, SQL, Cosmos DB, container apps and App Service plans. [`docs/infrastructure.md`](docs/infrastructure.md#azure-resources-of-the-azapi-provider) lists them.
- **See how much of a plan was understood.** The comment and the estimate's log count the resources with no charge of their own. 2,242 types are known to have none, up from 495. What exists only in Terraform's state, such as a `random_id`, counts as free.
- **State the data an AWS resource sends between zones and Regions**, with `cross_zone_gb`, `cross_region_gb` and `cross_region_to` in the usage file. AWS charges both ends of traffic between zones, so each GB counts twice.
- **Match an estimate with the bill that follows it.** A row states the resource, the monthly change and the project in tags of its own. Where the plan knows the id the bill will write, the row holds it in `ResourceId`.
- **Send estimates and merges from GitLab.com to Costroid Platform.** The template has two new jobs, `costroid:export` and `costroid:merged`, which use the variables `costroid:connect` already has. The second sends which merge request a push merged, so an alarm on the bill can name it.
- **State a usage number with a fraction**, such as an average of 2.5 instances. Many keys refused one.
- **Read a shorter log.** `costroid infra estimate` names each kind of left-out part once, with the resources it stands for, and a line under the table explains the words of its last column.
- **Read an estimate as its comment on your own machine.** `costroid report --preview` of a priced plan opens with the estimate and names its cheaper settings. It said that the file holds no agent rows.
- **Start without setting a directory.** `costroid init` writes the directory your Terraform is in, when one alone holds it apart from modules, examples and tests. It wrote `infra` for every repository.
- **Hear of a wrong directory before the first pull request.** `costroid doctor` names a plan's directory or file that is not in the repository, and a setting that is still the example's.
- **Learn which hosts a job blocks.** `costroid lint` prints the note `plan-hosts` when a job prices a plan behind `harden-runner` and its list of allowed hosts lacks a price list or Terraform's registry.
- **Start with less to read.** The README says who Costroid is for and what it costs, and [`docs/glossary.md`](docs/glossary.md) explains the words of the comment. When `costroid init` refuses a workflow, it ends on what to do next. `costroid validate` names the nearest key for a misspelled one.

### Fixed

- A run whose agent searched the web no longer reads as Measured. Anthropic and OpenAI charge for each search beside the tokens, and Costroid counts tokens alone. The comment and the terminal now say how many searches the figure leaves out, what they cost at list, and what the run comes to with them. Budgets still count the tokens only. [Web searches](docs/bases.md#web-searches) has the details.
- The storage of an Azure SQL database on General Purpose or Business Critical, and of a pool of them, read 23% too low. Azure bills 30% more than the maximum size, for the log.
- Azure VMs of some sizes, such as `Standard_B2as_v2`, had no compute price, because Azure sells those sizes under several products.
- The hours of a virtual machine on an Azure dedicated host were counted, and Azure charges the host instead. The host now has the price.
- A serverless Azure SQL database with a minimum of 0.5 vCores that never pauses had no compute price.
- The public IPs of an AKS cluster's nodes were neither priced nor named.
- An Azure plan that sends data to another continent had no price for it, because Azure lists a free tier beside the paid one.
- An internal Google forwarding rule across regions was priced as a global external one.
- An address made with `count` or `for_each` for a NAT gateway made the same way read as idle.
- The comment names a resource made with `count` or `for_each`, as `aws_nat_gateway.main[0]`. It read `not-shown`.
- An empty plan file, which a failed `terraform show` leaves, is named as empty. The message ended in `EOF`.
- When one of several plans in a job failed and the next stood within its limit, the report read "Within limit". It now says that another estimate is missing, and decides nothing.
- A part that depends on a value known only after the apply is named with that value. It was left out without a line when the default would have left it out.
- Use that a provider bills by the second or less, such as a Lambda function's GB-seconds, keeps its fraction. It was rounded up for the month.
- Lambda functions, log groups, Auto Scaling groups and interface endpoints that a Terraform module makes had no price where the module passes on an argument you left out. They have one now, so expect a higher figure for a plan made of modules. [A plan made of modules](docs/infrastructure.md#a-plan-made-of-modules) says what is read and what is not.
- A CloudWatch log group in us-east-1 had no price, because AWS lists some prices of that region twice.
- A plan that updates an Azure resource made elsewhere through `azapi` ended the estimate with a crash. Microsoft's own AKS module makes such a plan.
- `azapi` actions that read keys or credentials, or register a resource provider, and the `modtm_telemetry` of Azure's verified modules count as free. They were named as not priced.
- An estimate behind a proxy that refuses a price list stops at once and names the host to allow. It asked Azure again for 7 minutes.

### Not proven yet

- Google Cloud's prices are tested against the shape of Google's published lists, not against the live API.
- We have not run these on a real account yet: the pipeline on an Azure DevOps organization, the Jenkinsfile on a Jenkins server, the infrastructure and merge jobs on gitlab.com, and an estimate from the what-if, the change set or the preview of a live Azure, AWS or Pulumi account. The pages say what each was tested on. If you run one, [an issue](https://github.com/Costroid/costroid/issues) with what you saw helps the next team.

## 1.0.0-alpha.49 (2026-12-22)

### Read this if a run uses a model released in December

Earlier releases price Claude Opus 5.6, Claude Sonnet 5.6, GPT-6.3 Astra, GPT-6.2 Cyber and Gemini Helium at the highest price on the provider's sheet for each token class, because catalog 0.4.6 was read on 2026-12-06 and names none of them. On a recorded run with the model renamed to `claude-opus-5-6`, the figure was 4.89 times too high: USD 0.2527874 against USD 0.0516717. The run's own cap was priced the same way, so a capped run could be stopped far below its budget. The comment marked the figure "fallback price", and the run's log said nothing.

- This release prices with catalog 0.4.8, whose five sheets were read on 2026-12-21. In USD per million tokens of input, output and cache read, up to 272,000 input tokens for the GPT models:

  | Model | Input | Output | Cache read | Priced for |
  | ----- | ----- | ------ | ---------- | ---------- |
  | Claude Opus 5.6 | 4.00 | 20.00 | 0.20 | Anthropic, Cursor |
  | Claude Sonnet 5.6 | 2.00 | 10.00 | 0.10 | Anthropic, Cursor |
  | GPT-6.3 Astra | 8.00 | 40.00 | 0.40 | OpenAI, GitHub Copilot, Cursor |
  | GPT-6.2 Cyber | 40.00 | 200.00 | 2.00 | OpenAI |
  | Gemini Helium | 1.50 | 7.50 | 0.075 | Google, GitHub Copilot, Cursor |

  It also names the Law and Healthcare versions of GPT-6.3 Astra, the Healthcare versions of GPT-6.1 Terra and GPT-6 Luna, Gemini Decision 2, Kimi K3.1 Pro on GitHub Copilot and Amazon Ergo on Cursor. No price of catalog 0.4.6 changes.
- **A new version of a model the catalog knows takes the price of the version before it**, not the sheet's highest. A model named `claude-opus-5-7` would be priced as `claude-opus-5-6` until a catalog names it. The row, the comment and the run's log name both models and say the provider can charge more or less. A variant takes its own line's price: a Law version never stands in for the plain model. Over the catalog's releases, the earlier version's price was between 0.5 and 4 times the new one's own, and the sheet's highest up to 300 times. [`docs/catalog.md`](docs/catalog.md#the-fallback-tier) states the rule.
- A model whose name shows no earlier version, and a name of your gateway's own, still take the sheet's highest price. The comment now says that price can overstate the cost severalfold.
- `costroid run` and `costroid ingest-run` warn of each model priced either way, by name, and `--quiet` keeps the warning. It says to install the newest release, or, where the name can be your gateway's or cloud's own, to state the model under `prices.models`.
- Catalog 0.4.6 ended the prices of seven OpenAI models, GPT-6 Rosalind among them, on 2027-01-01. OpenAI's page says those prices hold at least through 2026-12-31, which is no last day, so catalog 0.4.8 keeps them until the page states another. 1.0.0-alpha.48 prices those seven at the sheet's highest price from that day.

What to do: move the recipe's pin to this release, before 2027-01-01 if a run uses one of those seven. Rows already written keep their figures, so an increase rule compares a new run with those higher ones until newer runs replace them.

### Upgrade notes

- **A gate can pass where it failed before.** A run on a model the catalog does not name now reads a lower price when an earlier version of that model stands in: USD 0.0516717 where it read USD 0.2527874, on the recorded run above. So a run that was over a budget, or over an increase or P95 limit, at the sheet's highest price can be within it, and `costroid run` stops a capped run later. If the new version costs more than the one before it, the figure is too low until you install a release that names it. No setting brings the highest price back. Two settings hold such a run in other ways:
  - `policy.models` with exact model ids, such as `claude-opus-5-6`, and no prefix that ends in `*`. A run on a model you have not listed then fails the check, whatever it cost, once the warn-only period is over or `policy.enforce` is `true`.
  - `prices.models`, for a new model whose name you know. An entry with `name: claude-opus-5-7` and `price_as: anthropic/claude-fable-5-2` prices it as a dearer model of the same provider. That is still below the sheet's highest price, and the comment no longer marks it as a fallback. Remove the entry once a release names the model.
- **Upgrade `costroid serve` before the CLI or the action that sends it rows.** This release writes `focus-row/v0.11`, whose rows hold five more columns and tags an earlier service does not know. An earlier service refuses such rows with `422` `ROW_INVALID`, and the `ingest` stage does not send them again. [`docs/serve.md`](docs/serve.md#upgrade) says so.
- A rows file of an earlier release is still read. `costroid export` sends its rows by `integration/v0.7` or earlier, since they name no request.
- `gh attestation verify` takes another `--signer-workflow` from this release on: `Costroid/costroid/.github/workflows/build.yml`. [`docs/verify.md`](docs/verify.md#the-provenance) shows the command for both. The cosign check on `SHA256SUMS` is unchanged.

### Breaking changes

- Five wrong command lines end with exit 2, where they ended with 125 or started anyway: `--repo` with a value that is no `OWNER/NAME` on `result` and `mcp`; `--budget-usd 0` and `--max-parallel-requests 0` on `gateway mint`; `policy --history` without the `--baseline` a rule needs; and `policy --pack` beside a `costroid.yml` that names no pack. `costroid` with no command prints its usage on standard error.
- `costroid gateway request` refuses a folder that already holds a key or a sealed request, with exit 125. It replaced the key without a word, and a request sealed with the first key could already be on its way. Give each request a folder of its own.
- Every export format refuses a row whose amount is not a plain, non-negative decimal of at most 64 characters and 12 fractional digits, and names its line. `costroid policy` refused such rows already.
- In a `focus-csv` file, a text cell that a spreadsheet would run as a formula opens with one more apostrophe. Amounts are never changed. [`docs/export.md`](docs/export.md) says how to read such a cell back.

### What you can now do

- **Price a Terraform or OpenTofu plan on your own machine.** `costroid prices build --for-plan` reads the list prices the plan needs from AWS, Azure or Google Cloud, and `costroid infra estimate` states the month's cost and the change. In the action, `infrastructure-plan` with `infrastructure-prices: build` does both, and the comment shows the estimate beside the agent's cost, never added to it. A part the mappings cannot price is named and left out, never counted as zero. [`docs/infrastructure.md`](docs/infrastructure.md#estimate-a-terraform-plan) lists each resource type priced and each part left out.
  - On AWS, in Regions and Local Zones, the Istanbul one among them:
    - EC2 instances, Auto Scaling groups, EBS volumes and snapshots, ECS services on Fargate, EKS clusters, node groups and Fargate profiles, and Lambda.
    - NAT gateways, load balancers, public IPv4 addresses, VPC endpoints, Transit Gateway attachments, API Gateway, CloudFront and Route 53.
    - S3, EFS, the four kinds of FSx, and ECR.
    - RDS and Aurora, DynamoDB, ElastiCache, MemoryDB, DAX and OpenSearch.
    - Kinesis, Firehose, MSK, SQS and SNS, and KMS keys, Secrets Manager secrets and CloudWatch alarms and log groups.
  - On Azure:
    - Virtual machines and scale sets with Red Hat's licence, managed disks, App Service plans, Functions, Logic Apps, Container Apps, Container Registry and AKS.
    - Load balancers, NAT gateways, public IPs, private endpoints, DNS zones, Application Gateway and API Management.
    - PostgreSQL and MySQL flexible servers, SQL databases, Cosmos DB, storage accounts, Key Vault and Log Analytics.
  - On Google Cloud, with a Cloud Billing Catalog API key of your own:
    - Compute Engine with its GPUs, Windows Server and SUSE Linux licences, disks with what a Hyperdisk is provisioned with, GKE and Cloud Run.
    - Networking and Cloud DNS, Cloud Storage, Cloud SQL, BigQuery, Pub/Sub, Cloud Scheduler, Artifact Registry, Cloud KMS and Secret Manager.
    - These prices have not yet been checked against the live API.
  - What a plan cannot say, such as the storage in a bucket, the requests a function serves or the data sent to the internet or to another region, is priced once the usage file states it. Until then the line reads `by use`, with the usage file's key and the unit price of each part.
  - Resources that cost nothing, such as a resource group or a service account, are counted as free and not as unsupported.
- **Keep cloud list prices in signed files of your own.** `costroid prices build` writes them as Parquet shards in the shape of FOCUS 1.5's SkuPrice, `prices verify` checks them with no network, and `prices lookup` answers one price. Costroid publishes none of these prices. [`docs/prices.md`](docs/prices.md) describes each command.
- **Read an HCP Terraform cost estimate.** `costroid ingest-run --from hcp-terraform=FILE --currency USD` adds the estimate a step of your workflow saved. Costroid calls no HashiCorp API and holds no token.
- **Hold infrastructure estimates to a monthly budget.** `policy.infrastructure_budget` states an amount and its currency. An estimate in another currency is never converted: the rule then reads `unproven`.
- **See whether the prompt cache paid for itself.** The comment states each model's cache hit rate and cost efficiency, and the result object holds the amounts behind them. [`docs/prompt-cache.md`](docs/prompt-cache.md) defines both.
- **Name the workload a repository's runs serve**, with `workload` in `costroid.yml` or `--tag workload=`. Rows carry it as `costroid/workload`, and `costroid emit-otlp` sends it as `focus.workload.id` beside `focus.task.id`, two keys of the FOCUS semantic conventions for OpenTelemetry, draft 0.3.
- **Prove OpenAI's prices under a negotiated rate.** `costroid reconcile` reads the list amount OpenAI's costs report states from 2026-12-17, so a discount shows as the cause `contract_rate` and no longer as a price that misses on every line. [`docs/reconcile.md`](docs/reconcile.md#openais-list-price) says which figure is read on which day.
- **Count the pull requests that closed without a merge.** `costroid merged` now sends closures as well as merges, and sends a merge that an earlier push failed to state. Its recipe runs daily as well as on each push.
- **Write strict rows as a FOCUS 1.5 file.** `costroid export --format focus-1.5` takes a file whose rows are all strict, and `costroid emit-otlp` reads one too. A file that mixes strict and default rows is refused.
- **Install the chart as the release packaged it.** `costroid-<version>.tgz` is a file of the release and runs that release's image with no `image.tag` to set.
- **A saving beside the change that makes it, not switched on yet.** When a Terraform change touches a resource that Costroid Platform holds an open savings opportunity for, the report can state what the change does about it. In this release no resource type is matched to a bill yet, so no comment shows one and the report asks the platform nothing. [`docs/infrastructure.md`](docs/infrastructure.md) describes it.

### Security

- `gateway mint` sends `GITHUB_TOKEN` to no origin but the API's, and only over https or to a loopback address. Before, it went to whatever address the artifact list named.
- The clients that speak to the LiteLLM gateway, a ledger and the platform follow no redirect. A gateway that redirected could hand a run's key to another host.
- `costroid mcp`'s `policy_check` reads files inside the repository it was started in, and nowhere else, symbolic links resolved.
- Every recipe installs the agent with npm's install scripts off. Claude Code and OpenCode each need one script of their own, which the recipe runs by its path.
- A signing key an OIDC issuer has stopped answering for is trusted by `costroid serve` for at most 24 hours. Before, there was no limit.
- Releases are built and attested in a reusable workflow that is isolated from the workflow that signs and publishes them.

### Fixed

- SIGHUP, as when a terminal or an SSH session closes, ends a command as SIGTERM does. `costroid run` left its agent running with no cap and wrote no rows of what it had spent. `costroid serve` now finishes the requests it holds.
- An install that cannot reach Sigstore's host says so. It said the release's signature does not verify, as for a forged release.
- `prices.models` written as names and values, and not as a list, is named in a warning. It was ignored without a word.
- `costroid lint` no longer reads `anthropics/claude-code-action/agent-approval-check`, which starts no model, as an agent's step. `lint-recipes --json` counts the workflows that start an agent.
- `costroid doctor` reads the repository from its top, whichever folder it is run in.
- `costroid mcp` answers a malformed line with an error and keeps the session.
- The action's `billing-account` reaches the infrastructure rows as well as the agent's.
- `costroid serve` keeps one request's cache writes once, by the request's key. Two streams that gave the same writes different lifetimes counted them twice.
- `costroid init --existing` says when no pull request starts the workflow it patches, so the report would never run.
- A platform token that was cut short is told apart from one that is no token, `reconcile` names a day of the wrong form in plain words, and the action names a pinned version that is no release.
- `gateway mint --author-daily-cap-usd` warns when the event names no pull request author, so no author's cap applies.
- `costroid init` says why the first comment reads `No budget set`: a budget in `costroid.yml` applies once the file is on the base branch. `docs/install.md` said that a first pull request reads it.
- `costroid init` takes the workflow a pull request starts, when a repository runs an agent's action in several and just one of them starts on a pull request. It asked which one before.
- `costroid init --existing` says that the pull request which adds the patch shows no figure when `claude-code-action` signs in as the Claude GitHub App, and `costroid lint` names the input that does without the App.
- The comment says when the Claude GitHub App refused a run because the pull request changes the agent's workflow. It said only that no rows file arrived.
- `costroid doctor` warns of a price that ended only when a workflow names the model.

## 1.0.0-alpha.48 (2026-12-13)

### Read this if you send a gateway's count to a ledger or to Costroid Platform

`costroid gateway close --for-triggering-run` could state a key's count below what the key spent. A ledger and Costroid Platform keep the first figure close states for a key and never a later one, so such a figure stood, and a pull request's figure that adds up the gateway's counts held less than the run spent. The provider's bill was never affected.

- Close took the figure as settled once a write had moved it and it then held for 12 seconds, or once it had not moved for 30 seconds. LiteLLM gives each of its workers a spend queue of its own, written on a schedule of its own, every 10 to 15 seconds. So one worker's write could move the figure and another's land up to 15 seconds later, and close stated the first worker's share. With `use_redis_transaction_buffer` set, a figure can reach LiteLLM's store more than 30 seconds after the key is blocked, and close stated USD 0 for a run that spent. On a timeline LiteLLM v1.108.1's code allows, with no slow store, the earlier close stated USD 0.012 with two workers and USD 0 with the Redis buffer, for a run that spent USD 0.018. A test now holds both.
- Close now takes a figure as settled once it has held for 20 seconds after a move, longer than any worker waits between two writes, or once it has not moved for 60 seconds. A figure still moving when the 60 seconds end is not sent, and the warning reads `the key's spend still moved in the last 20s of a 60s wait`. `costroid run` keeps its 12 and 30 seconds: it compares the gateway's figure with the rows and states it nowhere.
- Close can now take about 5 and a half minutes, up from about 5, when a ledger or the platform answers late. The gateway recipe gives the close job 10 minutes, and `costroid lint` still flags a close job with less as `gateway-close-timeout`.

What the wait still misses: a write later than LiteLLM's own schedule. A store whose writes are retried after errors, or a gateway set with `proxy_batch_write_at` in `general_settings` to write less often, can leave the figure unmoved for the whole 60 seconds, and close then states the figure from before that write. A request still running when the wait ends lands its spend after the figure is read. [`docs/gateway.md`](docs/gateway.md#when-a-ledger-or-the-platform-answers-later) states both.

What to do: move the recipe's pin to this release. A figure an earlier release stated stays as it was, since neither a ledger nor the platform replaces a key's figure.

### Security

- Built with Go 1.27.5, which fixes four vulnerabilities in the standard library that `govulncheck` reports as reached by Costroid's code: GO-2026-7038 in `encoding/json`, GO-2026-7049 and GO-2026-7051 in `net/http`, and GO-2026-7052 in its HTTP/2 code. Every command decodes JSON, and `costroid serve` is an HTTP server, so a self-hosted `serve` should move to this release. The binary, the container image and every release file are built with it.

### Breaking changes

- Every job of the GitLab template runs in the image `COSTROID_JOB_IMAGE` names, `node:24-bookworm` pinned by its digest unless you set another, and no job runs `apt-get` any more. It ran `node:24-slim` and installed `curl`, `git` and CA certificates in each job. A pipeline that sets its own `image` on a job of the template needs an image that holds `bash` or `sh`, `curl`, CA certificates, `sha256sum`, `grep`, `mktemp` and `install`, and for the agent's jobs `git`, Node.js and npm. Set it in `COSTROID_JOB_IMAGE`, pinned by its digest: `costroid lint-recipes` holds an image a variable names to the value the file gives that variable.

### What you can now do

- Install Costroid on a runner that reaches only your own network. Fill a mirror, any https server your runners reach, with a folder for each release that holds the release's files, cosign v3.0.6 and Sigstore's trusted root, and name its base URL: `COSTROID_MIRROR` for `costroid-install.sh` and for the GitLab template, and the inputs `mirror` and `version` for Costroid's action. The install then reaches the mirror and no other host. [`docs/mirror.md`](docs/mirror.md) lists the files, the commands that fill a folder, and each host a default install reaches.
- The signature on `SHA256SUMS` is still checked, against the same identity, tag and commit as a default install. cosign reads Sigstore's trusted root from the mirror's `trusted_root.json`, with no network, and the install refuses that file and cosign unless each matches the SHA-256 the install holds, so a mirror cannot replace the keys a signature is checked against. Nothing falls back: a mirror that does not answer or lacks a file fails the install, and no request leaves for github.com.
- Tell which script read the mirror. The install's last line names it: `costroid: installed v<version> from <mirror>/v<version>/ at <directory>/costroid, checked by its signature`. This release's script, its action and the template pinned to it are the first to read a mirror. A script from an earlier release ignores `COSTROID_MIRROR` and fetches from GitHub, and its last line names no mirror.
- See what an install reaches. `costroid doctor` prints one line on a repository whose workflow or template installs Costroid: the hosts a default install reaches, `github.com`, `release-assets.githubusercontent.com` and `tuf-repo-cdn.sigstore.dev`, and each mirror a step or a template names. It reads the files, tests no network, and never warns or fails on it.
- Check a release by hand with no network: [`docs/verify.md`](docs/verify.md) adds `--trusted-root trusted_root.json` to the same cosign command.
- `costroid lint-recipes` refuses a `COSTROID_MIRROR` in a GitLab file that is not an https URL or that names a user or a password, which the job's log would show, under the rule `mirror`.

Proven on GitLab: on 2026-12-07 the end-to-end suite ran the template's own install and signature check on GitLab CE 19.5.1 over HTTPS, with the Docker executor, on a network whose only other host was a mirror. [`docs/gitlab.md`](docs/gitlab.md#tested-so-far) states what that run did not cover: an agent, whose install from npm reads the registry in `NPM_CONFIG_REGISTRY`; gitlab.com; and a runner on arm64, since the template installs `costroid-linux-amd64` alone.

The trusted root is pinned: the file Sigstore's root-signing repository last changed at commit `c9bda74` of 2025-09-22, SHA-256 `6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66`. Sigstore states that the file's contents "will change without notification". On the day it changes, a release signed under the new root fails to install from a mirror, with the line that the signature does not verify, until a release that pins the new file. It is never installed unchecked. A default install reads the current root through TUF and is not affected.

### Changed

- [`docs/policy.md`](docs/policy.md) states the model ids `model_allowlist` reads, as the check has read them since 1.0.0-alpha.47: at most 128 characters, opening with a letter or a digit, of letters, digits and `._:/-`, with `+` or `@` but not both. A model off the list fails the rule; the verdict names only models of letters, digits and `._:/+-`, so a model with `@` fails it unnamed. The page stated the narrower set. No verdict changes.

## 1.0.0-alpha.47 (2026-12-07)

### Read this if a gateway or a cloud gives your models names of their own

A gateway, a cloud or a deployment can give a model a name of its own, such as `corp-claude-opus` or `us.anthropic.claude-opus-5-5`. The catalog matches a model's name exactly, so every earlier release priced such a run at the sheet's fallback tier, the highest price of each token class. On two recorded runs with the model's name changed, the figure was 4.89 times too high for Claude Code (USD 0.2527874 against USD 0.0516717) and 62.2 times for Codex (USD 1.82424 against USD 0.029324). The run's own cap was priced the same way, so a capped run could be stopped far below its budget. Where an agent's sheet is read from the model's name, as with GitHub Copilot's CLI, such a request wrote no row at all.

- `costroid.yml` takes `prices.models`: a list of a `name` and the catalog model it is priced as, `price_as: provider/model`. `costroid run` and `costroid ingest-run` price a named model's requests as its entry says, in the rows and in the cap. A row keeps the name the agent reported in `costroid/model`, names the model it is priced as in `SkuId`, and notes the mapping. [`docs/configuration.md`](docs/configuration.md#name-a-model-a-gateway-or-a-cloud-renames) says how to write an entry.
- The report reads the entries at the base branch and prices again, in memory, any row that says otherwise, so a pull request's own entry cannot lower its own figure, and one that adds an honest entry is not failed for it. Where the report cannot hold the rows to the base, the comment says so beside the figure.
- The figure is the named model's list price for the tokens the agent counted, and stays `measured`. An entry says which model a name is, not who bills it: the comment says that who bills it is not stated, and the provider columns of the row stay the sheet's.
- Where the comment says the fallback priced a model, it now says where to name it. For a name of the shape Amazon Bedrock gives a model, it names the entry to write; nothing is priced by that suggestion. `costroid doctor` warns of a workflow that names a model no sheet prices and no entry names.
- `costroid validate` and `costroid doctor` refuse an entry whose model the catalog does not price, a name two entries state, and a name that reads as another provider's model: two providers' sheets do not price the same token classes.
- `costroid serve` takes a row whose `costroid/model` differs from the model in its `SkuId` only when the row states the mapping, prices it from `SkuId` and keeps the reported name. Reconciliation reads the model in `SkuId`.
- Proven through a gateway: the end-to-end suite sends a run through LiteLLM v1.108.1 under a model name of the team's own. LiteLLM answers with that name, so the agent reports it. Without an entry the gateway counted USD 0.012 and the rows came to USD 1.92; with one, the two agree.

What to do: if a comment of yours says "Fallback price" for a model you know, add an entry for it and move the recipe's pin to this release. Runs priced before the entry keep their figures, so the increase rules compare a new run with those older, higher figures until newer runs replace them.

Not in this release: price sheets for Amazon Bedrock, Google Vertex AI or Azure OpenAI. An entry prices a model at its developer's list price, which a cloud may not charge.

### Changed

- A model name with `+` now reads `unknown-model` in the rows, as the published tag pattern holds; a ledger already refused such a row. A name with `@` keeps its name.
- In a `costroid export --format focus-1.5` file, a row the catalog's fallback tier priced has a `SkuPriceId` of its own: the catalog's id, the region or `global`, and the model, such as `anthropic:fallback:output:us:example-model-a`. Fallback rows of two models, or of one model in two regions, no longer share one id. `SkuPriceDetails` keeps the catalog's id as `x_CatalogSkuPriceId`, and names in `ModelId` the model a row is priced as. The rows file and every other format keep the catalog's id. [`docs/export.md`](docs/export.md#focus-15) states the four places where the file still departs from FOCUS 1.5, each with the line of the text.
- [`docs/install.md`](docs/install.md) names the catalog the pinned release prints.

## 1.0.0-alpha.46 (2026-12-06)

### Read this if you write FOCUS files with `costroid export`

FOCUS 1.5 was released on 2026-12-03. `costroid export --format focus-1.5` writes it, in place of its candidate release.

- `--format focus-1.5-cr` is refused before anything is written, and the line names `focus-1.5`. The schema metadata states `FocusVersion` `1.5`, under a new `SchemaId`. The release changed nothing else in the file.
- Reading the released text against the file found three places where the candidate's file was already wrong, in every release since 1.0.0-alpha.24. None changes a figure of cost.
  - A `RequesterDetails` entry's value held no property, which the column's schema refuses. It now holds `Type` `API Key` for the id of a key `costroid run --gateway` made, and `x_CredentialBasis` `stated` for any other credential, whose kind Costroid does not know.
  - The file held the informational rows, `reasoning_output` and `cached_input_reported`, whose tokens another row of the file counts. A FOCUS 1.5 file now leaves them out, and the command says how many. The rows file and every other format keep them.
  - A row that named a credential in `SubAccountId` stated no `SubAccountName`, which FOCUS 1.2, 1.4 and 1.5 require. The next section says what a row states now.
- The file still departs from FOCUS 1.5 in two places, and [`docs/export.md`](docs/export.md#focus-15) states both: `EffectiveCost` on a default row, and the `SkuPriceId` of a row the catalog's fallback tier priced.

What to do: name `focus-1.5` where a job named `focus-1.5-cr`.

### Changed

- Every row that names a credential in `SubAccountId` names it in `SubAccountName`. A key `costroid run --gateway` made is named `gateway key` and its whole id; any other credential is its own name; a FOCUS file read by `costroid ingest-run --from focus` keeps the name it states, else the id. The name is made from the id alone, so a credential has one name on every row. A credential that reads like a key gets no name. No figure changes, and the row contract's version stays the same: its schema takes text or null there.
- `costroid export --format` names the credential of a row an earlier release wrote without a name, in every format, so the `focus-csv`, `ternary` and `focus-1.5` files no longer depart from FOCUS there. The rows file and the CSV sent to Costroid Platform keep each row as written. `--format focus-1.5` refuses a row whose `SubAccountName` reads like a key, as it refuses such a `SubAccountId`, and never prints the value.

### Upgrade notes

- Rows written before this release state no `SubAccountName`. Grouped by name, a credential used across the upgrade shows under its name and under a blank one; grouped by `SubAccountId`, it is one credential. `costroid serve` reads neither name and counts nothing twice.
- The gh-aw follow-up's reading job, run again after the upgrade on a run that names a credential, prices the ended run again, and its rows now state names, so they differ from the batch its first attempt sent. Where that batch holds only `unverified` rows, Costroid Platform replaces them and the names appear. Where it holds `token_verified` rows, the platform keeps the first attempt's rows, so the run counts once, and `costroid export` says so and exits 1, as it does when the ended run's artifacts change between two reads. A recipe whose agent's job writes its own rows is not affected.

## 1.0.0-alpha.45 (2026-12-06)

### Changed

- `costroid version --verbose` and `costroid doctor` warn of a service tier whose every price in the binary's catalog ended while the model keeps prices in its other service tiers, one line for each model and service tier, with the day the last price ended. 1.0.0-alpha.44 named a model only when every one of its prices had ended, so it says nothing of Gemini 4 Argon's Contributor tier on Google. With catalog 0.4.6, from 2026-12-15 both commands print "catalog 0.4.6's price for gemini-4-argon on Google in the contributor service tier ended on 2026-12-15, so the fallback tier prices the model's requests in that service tier", and nothing of it before that day. A model whose every price ended is named once, as before. A service tier that had ended by the day the sheets were read draws no line, as a model's does. The warning never fails `doctor`, and no price, row or exit code changes. [`docs/catalog.md`](docs/catalog.md#a-service-tier-that-ended) shows the line.

## 1.0.0-alpha.44 (2026-12-06)

### Read this if you run Gemini 4 Argon

Google routes requests to `gemini-4-argon` to Gemini 4 Carbon from 2026-12-15, at Carbon's rates, as its pricing page states. This release prices with catalog 0.4.6, read on 2026-12-06, which carries that day.

- In the standard, batch, flex and priority tiers a request prices at Argon's own row through 2026-12-14 and at the row dated from 2026-12-15 after it. The price is the same on both sides of the day: in the standard tier USD 4.00 input, USD 20.00 output and USD 0.20 cache read per million tokens.
- The Contributor tier does not carry over: Google's page says the tier does not transfer through the route, and names no price for it from that day. Through 2026-12-14 it prices at USD 2.00 input, USD 10.00 output and USD 0.10 cache read per million tokens. From 2026-12-15 it prices at Google's fallback tier, USD 7.20, USD 36.00 and USD 0.72, and each row says "priced at the catalog fallback tier: the sheet's price for this model, tier and class ended on 2026-12-15". The fallback is the highest price a request can reach on Google's sheet, so the figure never understates a price Google lists. `costroid version --verbose` and `costroid doctor` do not warn of it, because the model keeps its other tiers' prices.
- On Cursor, Gemini 4 Argon and Gemini 4 Carbon are USD 4 input, USD 0.2 cache read and USD 20 output per million tokens from 2026-12-03, up from USD 2, USD 0.1 and USD 10. Cursor's page gives no day, so the catalog dates the change from the first daily reading that recorded the page. A request dated 2026-12-02 or earlier prices at the old price.
- On GitHub Copilot, Gemini 4 Argon is USD 4.00 input, USD 0.20 cache read and USD 20.00 output per million tokens from 2026-12-03. Its promotional price ended on 2026-12-01 and the page states no price for 2026-12-01 and 2026-12-02, so a request on those two days prices at GitHub Copilot's fallback tier and its row says the price ended on 2026-12-01.

What to do: move the recipe's pin to this release before 2026-12-15. An earlier release prices a Contributor tier request after that day at the price that ended.

### Changed

- Cursor's GPT-6 Astra, GPT-6 Luna, GPT-6 Sol, GPT-6.1 Sol, GPT-6.1 Terra, GPT-6.2 Astra and GPT-6.2 Sol price at their own rows, which earlier releases priced at Cursor's fallback tier. GPT-6 Cyber on OpenAI above 272,000 input tokens prices its 30-minute and 12-hour cache writes at USD 50.00 and USD 100.00 per million tokens, which earlier releases priced at OpenAI's fallback tier. No other price changed, and no fallback moved. The catalog's [diff report](https://github.com/Costroid/costroid-catalog/blob/v0.4.6/reports/0.4.6-diff.md) lists every row 0.4.6 adds, ends or changes.
- [`recipes/github-claude-code-action-infrastructure.yml`](recipes/github-claude-code-action-infrastructure.yml) writes its `report` job as one call to Costroid's report workflow, pinned to the commit its `read` step is pinned to. The other recipes keep the job with one step. A recorded GitHub Actions run, 47660255884 of 2026-12-06, shows the call posting the `costroid` check and the comment from rows a `read` step kept, with no agent in it; no run with an agent has been recorded through the call, and none from a fork's pull request. [`docs/existing-workflow.md`](docs/existing-workflow.md#the-report-job-in-one-call) says what that run showed.

## 1.0.0-alpha.43 (2026-12-02)

### What you can now do

- Write the report job as one call. `costroid init github --existing <workflow> --report-workflow` writes the patch's `report` job as a call to Costroid's report workflow, [`.github/workflows/report.yml`](.github/workflows/report.yml), pinned to the commit the `read` step is pinned to, with the same `needs`, `if` and three permissions. The workflow checks Costroid's repository out at that commit and runs the action from there, so the report installs the release the `read` step installed, checked by its signature. Without the flag, `init` writes the job with one step, as before, and that stays the default: no run of the report workflow with an agent has been recorded yet, and no recipe calls it. It runs on github.com alone. [`docs/existing-workflow.md`](docs/existing-workflow.md) says what it reads.
- `costroid lint-recipes` holds a call of the report workflow to the report job's rules: it needs the agent's job, tests `always()`, grants `checks: write`, `contents: read` and `pull-requests: write` and nothing else, passes no secret and no input the workflow does not take, and is pinned to the commit and release of Costroid's action.

### Changed

- The action takes `release-commit`, the commit whose release to install, ahead of the commit the action was checked out at. The report workflow sets it for the action it runs from its own checkout. The release's tag must name that commit, and its `SHA256SUMS` must carry the release workflow's signature at that tag and commit, as before.

## 1.0.0-alpha.42 (2026-12-02)

### Read this if you use the gh-aw follow-up recipe

1.0.0-alpha.41 named one case as not yet closed: [`recipes/github-gh-aw-follow-up.yml`](recipes/github-gh-aw-follow-up.yml) writes its rows in a job that did not run the agent, so its `read` job run again alone sent the same rows as a second batch, and Costroid Platform could count that gh-aw run twice.

- `costroid export` names the batch of such rows for the attempt of the gh-aw run they were read from, which the follow-up's `workflow_run` event names. GitHub hands every attempt of the follow-up run the same event (a recorded GitHub Actions run, 46667362937, 2026-12-02), so the `read` job run again sends the same batch id and the same bytes, and the platform answers it as a repeat. It names a batch so only when every row is gh-aw's and the run was started by a `workflow_run` event of a run that completed.
- When the `read` job run again reads other rows than the first attempt sent, the platform answers `409` `EXPORT_BATCH_RUN_BOUND` and keeps the first attempt's rows, and export's line says so.

What to do: move the recipe's pin to this release. You can run the follow-up again whether or not its `ingest` job sent the rows.

### Changed

- The per-PR view's benchmark reads a slow request's pull request again: slow twice fails the run, and a single slow request is printed as a stall of the machine with its phases and the load. [`docs/performance.md`](docs/performance.md) states the bound and what was measured.

## 1.0.0-alpha.41 (2026-12-02)

### Read this if you send rows to Costroid Platform

When only the job that sends a run's rows was run again, a pull request's figures and its runs' detail on Costroid Platform could count those rows twice. GitHub gives a job run again the artifact its first attempt kept (a recorded GitHub Actions run, 46883091791, 2026-12-02), and `costroid export` named the batch for the attempt of the job that sent it, so the first attempt's rows went out as a second batch and both stood. The provider's bill was never affected.

- `costroid export` names the batch for the attempt that wrote the rows, as the run's result object beside the rows file states it. A job run again sends the same batch id and the same bytes, which the platform answers as a repeat, and the rows count once. When that attempt is not the sending job's own, export says so in one line.
- `costroid export` refuses a rows file that does not begin with the rows its result object states: it sends nothing and exits 1, because it cannot tell which attempts wrote the file. Rows the job adds after the run's own, such as an infrastructure estimate, are sent as before, and a second send in one attempt still replaces its batch.
- A team's own ledger was not affected: `costroid serve` holds a run's rows once when the job that sends them is run again, and a test now holds that.

What to do: move the recipe's pin to this release. Where a sending job was run again alone on an earlier release, the pull request's figures on Costroid Platform hold that run's rows twice.

Not yet in this release: [`recipes/github-gh-aw-follow-up.yml`](recipes/github-gh-aw-follow-up.yml) writes its rows in a job that did not run the agent. When its `read` job alone is run again it writes the same rows under its own new attempt, and they are sent as a second batch. Run the follow-up again only when its `ingest` job sent nothing. [`docs/export.md`](docs/export.md) states the case.

### Read this if you run `costroid serve`

- A mint job run again goes green on your own ledger. The service reads an attesting run as its repository and run id, in any attempt, because GitHub runs a job again as a later attempt of its run. The same attestation from a later attempt answers `204` and changes nothing, where it answered `409` `CREDENTIAL_ATTESTED_ELSEWHERE`. Any other attestation from that run, in any attempt, answers `409` `CREDENTIAL_ATTESTING_RUN_USED`, and the message names the attempt whose attestation stands; before, a later attempt could attest a second key. A ledger an earlier release wrote may hold two keys attested by two attempts of one attesting run: each is taken again from any attempt, and no third is. [`docs/serve.md`](docs/serve.md#where-the-service-differs-from-the-integration-contract) lists this among the service's differences from the integration contract.

### Changed

- `costroid gateway mint --for-triggering-run`: when Costroid Platform refuses the key's attestation with `409` `CREDENTIAL_ATTESTED_ELSEWHERE`, the line adds `If this job was run again after an attempt that attested the key, nothing is lost and the run's rows read as they did`. The integration contract takes the same attestation only from the attempt that sent it, so a mint job run again after its statement was stored meets this refusal. Mint still exits 1, because it cannot tell its own earlier attempt from another run.

## 1.0.0-alpha.40 (2026-12-02)

### Read this if you run `costroid serve`

- The service follows a repository through a rename of it or of its owner. Every CI token states the repository's id, and the service now keeps it beside each row, attestation, spend, failing verdict, demotion and request write id a token sends. A token reads its pull request's rows, the gateway's figure, the override record and the demotions under every name its repository's id has carried in the tenant, and leaves out what another repository's id stated under any of them. A spend stated after a rename is kept for a key attested before it.
- Migration 0016 runs at start and changes only the catalog: 48 ms on 1,000,000 rows on 2026-12-02. Nothing stored is rewritten. A statement kept before this release holds no id, and is read under its name by each repository that has presented that name since the upgrade.

What to do: nothing. The first job of each repository after the upgrade notes its name for its id, and from then on its history follows it. [`docs/serve.md`](docs/serve.md#a-rename) says what does not follow: a repository renamed before its first job on this release, a name two repositories have held, and a run re-run after a rename, whose rows the view counts twice and reports in `contested_rows`.

### Changed

- `costroid policy --json` prints `costroid.policy/0.2`: every object gains a second key, `rows_origin`, which reads `"recording"` for the rows `costroid demo --out` writes and `null` for a run's own rows. No other key moves. The `policy_check` tool of `costroid mcp` answers as before.
- `costroid policy` refuses `--history` and `--baseline` beside the rows `costroid demo --out` writes, and `costroid report --preview` refuses `--recorded` beside them, each with exit code 2 and a line that names the flag to leave out. A recording joins no pull request's total and no baseline, and is no CI run's. Before, `--history` added the recorded run's cost to the pull request's runs.
- A preview of the demo's recorded run says so in its result object: `costroid report --preview` on those rows prints an object that is `costroid.result/0.15` and states `rows_origin` `"recording"`, as [`result/v0.15`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.15) in Costroid/costroid-schemas defines it. Every other result object is the version and the bytes it was. No check run carries a 0.15 object: given one, `costroid result`, `costroid approve` and the `pull_result` tool refuse it for its version, a pull request's total counts it among the check runs it cannot read, and no baseline is read from a head that carries one.
- The rows `costroid demo --out` writes hold to version 0.7 of the row contract in Costroid/costroid-schemas.
- `costroid version --verbose` and `--json` list `0.15` among the result versions written.
- Two lines that refuse a check run's result object end on the versions this release reads, `costroid.result/0.5` to `0.14`. They named the versions it writes. The warning for a baseline left out reads `1 costroid check run on <head> holds no result object this release reads` where it counts one.

## 1.0.0-alpha.39 (2026-12-02)

### Read this if you run `costroid serve`

The service bound a tenant to an owner's login. A login can be given up, by a rename or a deleted account, and registered by another account. That account's CI tokens then reached the tenant: they could write rows to it, and read the cost history of a repository whose name they created again. No use of this is known; it was found by reading the code against GitHub's and GitLab's own pages.

- `costroid serve` binds an owner by the number its CI tokens state, which stays with the account: `--bind github-owner:<id>`, `--bind gitlab-namespace:<id>`, or `gitlab-namespace:<id>@<host>` on a `--gitlab-host`. `costroid keys create --owner` takes the same forms. A `--bind <host>:<login>` that the ledger does not already hold stops the start with exit code 2.
- A ledger bound by login keeps its jobs on upgrading, while the command line still states the login: the next verified token of that login pins its owner's id, logged as `binding by login, carried by its owner id`, and from then on only that id matches. A login the ledger holds and the command line does not state pins nothing: its jobs answer `403` `TENANT_NOT_BOUND` until the login is stated, and the log names it. The first release on or after 2027-01-15 ends each binding by login that no token carried over.
- A CI token without its owner's and its repository's ids (`repository_owner_id` and `repository_id` on GitHub, `namespace_id` and `project_id` on GitLab) answers `401` `AUTH_TOKEN_INVALID`.
- A GitHub App delivery without `repository.owner.id` answers 400. An approval is kept for the tenant that binds that id.
- A binding added on a later start joins the instance's tenant. It used to start a second, empty one.
- The log names the id and the login of each token refused for its owner, once an hour, and at error level when a login carried over to one id arrives under another.

What to do, on a ledger bound by login: upgrade and keep `--bind <host>:<login>` as it is. After the next job, find `binding by login, carried by its owner id` in the log and check its `owner_id` against a run of your own repository (`${{ github.repository_owner_id }}` on GitHub, `CI_PROJECT_NAMESPACE_ID` on GitLab). If they differ, stop the service and do not bind that id. If they match, replace the flag with the line's `replace_with` and restart. [`docs/serve.md`](docs/serve.md#a-ledger-bound-by-login) has the steps in order.

Not yet in this release: a repository's history does not follow a rename. The owner reaches its tenant under its new login, and a pull request open across the rename reads only the rows sent after it.

### Read this if you use the gateway recipe

`costroid gateway mint` and `costroid gateway close` sent a statement to a ledger once. A ledger that answered a server error, or could not be reached at that moment, never got it, and after a close the key was gone, so the run's count was sent nowhere.

- `mint` and `close` send a statement to a ledger again when it answers a server error or cannot be reached, as they did for Costroid Platform: after the `Retry-After` or 2 s, within one bound of 150 s that the ledger and the platform share. A 4xx is never sent again. `--send-for` sets the bound, up to 4 minutes.
- `close` blocks the run's key with LiteLLM's `/key/block` before it reads the count, and states the settled figure before it deletes the key. When a ledger or the platform could not take the figure within the bound, close keeps the key blocked, prints `kept`, names the key, the run, the attempt and the figure, and fails the step. The close job run again states the figure and deletes the key.
- The ingest stage sends the rows again when the ledger answers a server error or cannot be reached, for up to 150 s, and names the artifact that holds them when it gives up. With a curl before 7.84.0, as on Ubuntu 22.04, it waits a fixed 60 s after a server error, and says so.
- The gateway recipe's close job times out after 10 minutes. `costroid lint` flags a job that runs `gateway close` with a shorter timeout (`gateway-close-timeout`, medium).

What to do: add `/key/block` to the `allowed_routes` of the gateway's admin key. Until then close warns, naming the route, and keeps the earlier order: it reads the count, deletes the key and then sends the figure. Copy the close job's `timeout-minutes: 10` from `recipes/github-gateway.yml`. [`docs/gateway.md`](docs/gateway.md) lists the routes.

### What you can now do

- Price with catalog 0.4.5, read on 2026-12-02. Gemini 4 Argon's Contributor tier on Google is USD 2.00 input, USD 10.00 output and USD 0.10 cache read per million tokens from 2026-12-02; a request dated before that day still prices at USD 1.00, USD 5.00 and USD 0.05. Google's page gives no day for the change, so the catalog dates it from the day it read the page.
- Claude Opus 4.8 in fast mode on GitHub Copilot prices at the fallback tier from 2026-12-02, because GitHub's page no longer lists fast mode for it, and each such row says the sheet's price ended on that day. Its standard tier prices as before.
- Gemini 2.5 Pro and Gemini 2.5 Flash keep their prices as catalog 0.4.4 read them, after Google's page stopped listing them.

### Changed

- `the key is deleted and the gateway's count is not attested, ...` now reads `the gateway's count is not attested, ...`, since close may keep the key. The ingest stage no longer prints curl's own `(22)` line.
- `costroid help serve` and `costroid help keys` show an owner by its id.

## 1.0.0-alpha.38 (2026-12-02)

### Read this if you run `costroid serve`

- A row whose `Tags` named one `costroid/` key twice was read by its last value. Sent with an ingest key, such a row was filed under the last pull request it named. The service now refuses it with `422` `ROW_INVALID`, under any bearer.
- When the service could not read an issuer's key set, as when GitHub's or GitLab's keys could not be fetched, it answered `401` `AUTH_TOKEN_INVALID`, which told a sender its token was bad. It now answers `503` `ISSUER_KEYS_UNAVAILABLE` with `Retry-After`, on every path that verifies a run token. A key id the set does not hold is still `401`. One issuer's key set is read at most once a minute, whatever the first read gave: during an outage each token that was not cached read the set again.
- A gateway key's spend is refused from the run that attested the key, in any attempt, with `403` `CREDENTIAL_SPEND_FROM_ATTESTING_RUN`. A token of that run could write the key's first figure within its lifetime, and the closing run's own figure was then refused. The gateway recipe's close is always another run, so nothing in it changes.
- [`docs/serve.md`](docs/serve.md#where-the-service-differs-from-the-integration-contract) lists where the service differs from the integration contract on purpose, eighteen rows, each with its reason. A test sends every example of the contract that the service receives through the service and fails on a difference the page does not state.

Not yet in this release: `costroid gateway mint` and `costroid gateway close` send to a ledger once. A ledger that answers `503` or cannot be reached at that moment does not get the statement, and after a close the key is gone, so the run's count is not sent again.

### Changed

- The lines of a first run follow one another. With no `costroid.yml`, `costroid policy` and the preview say `there is no costroid.yml in this directory, and the defaults set no budget and no limit`. Outside a job, the warn-only line says what the period is, where it spoke of "this workflow". The verdict on the demo's recorded run says `the recorded run cost`.
- `costroid demo --out FILE` names the file first, the day the run was recorded and the catalog that prices its rows: `costroid: wrote rows.jsonl, the 12 rows of the demo's recorded run of 2026-11-07`.
- A note printed at a terminal hangs under its first line.

## 1.0.0-alpha.37 (2026-12-02)

### Read this if you use the gateway recipe

A gateway key's count could be stated as USD 0 for a run that spent. `costroid gateway close` deletes a run's key once the run has completed. A mint job run again after that registered the same key anew, at a spend of 0, and a close job run again then read USD 0. A ledger and Costroid Platform keep the first figure they take for a key and refuse another, so the 0 stood only where the first close's figure never arrived, as when the ledger could not be reached. A budget held to the gateway's count then passed on USD 0. It took someone who can run a workflow's jobs again.

- `costroid gateway mint --for-triggering-run` reads the run from GitHub before it asks the gateway anything, and registers nothing for an attempt that has completed. It exits 125 and says why. A first mint that starts late and a re-run's mint register their key as before. Mint needs `GITHUB_TOKEN` with `actions: read`, as the gateway recipe gives it; without it, mint registers nothing.
- `costroid gateway close` reads the gateway's deleted keys first. A key the gateway holds under a run's alias after it deleted one there was registered after the run's close: close deletes it, states no count for it and exits 125.

What to do: nothing in a copy of `recipes/github-gateway.yml`, which already passes the token. [`docs/gateway.md`](docs/gateway.md#a-run-that-has-completed) says what each command reads. GitHub re-runs only a run that has completed: its API refused a re-run of a run in progress three ways (a recorded GitHub Actions run 46745630217).

### What you can now do

- Try your own `costroid.yml` before any agent has run. `costroid demo --out FILE` writes the rows of the demo's recorded run, each marked `costroid/origin` `recording`. `costroid policy --rows FILE` and `costroid report --preview --rows FILE` read them and say that the figures are from the demo's recorded run and are no spend of yours. `--out` keeps a file that exists unless `--force` is given. [`docs/configuration.md`](docs/configuration.md#try-a-file-on-a-recorded-run) shows the commands.
- Nothing sends a recording. `export`, `emit-otlp`, `reconcile`, a report in a job and `costroid serve` refuse a file that holds a recorded row, whole, and so does a file that mixes one into a run's rows. Version 0.6 of the tag set, published in [Costroid/costroid-schemas](https://github.com/Costroid/costroid-schemas), defines the value.

### Changed

- `costroid validate` on a valid file ends, on standard error, on `Next: costroid demo --out FILE writes a recorded run's rows to try this file on.`
- `costroid report --preview` on a rows path with no file names `costroid demo --out FILE`.

### Fixed

- `costroid serve` answers the same gateway figure sent again for a key as it answered the first, whichever closing run and attempt sends it, as the integration contract says. It refused the same figure from another closing run with `409 CREDENTIAL_SPEND_HELD`. Another figure for the key is still refused. A closing run and attempt still writes one figure, where the service is narrower than the contract; [`docs/serve.md`](docs/serve.md) says so.
- `costroid gateway mint` no longer waits ten minutes for the request of an attempt that a re-run has superseded.
- Costroid's own tests no longer meet the two-second bound on a policy pack on a slow machine. The product's bound is unchanged: a pack that does not answer within two seconds is stopped, and the check fails.

## 1.0.0-alpha.36 (2026-12-01)

### Read this if a run used GPT-5.6 Sol since 2026-12-01

Its figure was too high. Catalog 0.4.3, which 1.0.0-alpha.26 to 1.0.0-alpha.35 price with, carried OpenAI's promotional price for GPT-5.6 Sol to its last day, 2026-11-30, and no price after it. From 2026-12-01 those releases priced the model at OpenAI's fallback tier, the highest price the sheet holds for each token class: USD 600.00 per million output tokens where OpenAI's list price is USD 30.00. The row said `priced at the catalog fallback tier: the sheet does not name this model, tier and class`, which was not what had happened. A budget held to such a figure failed sooner than it should have; none passed that should have failed. On Cursor the model has had no price since 2026-11-22, and still has none: Cursor's page lists no OpenAI model, so the fallback prices it there, and its rows now say the price ended that day.

This release prices with catalog 0.4.4, read on 2026-12-01: GPT-5.6 Sol at USD 5.00 input, USD 30.00 output and USD 0.50 cache read per million tokens up to 272,000 input tokens, and USD 10.00, USD 45.00 and USD 1.00 above. A request dated before 2026-12-01 still prices at the promotion. Rows already written keep their figure: run the agent again, or read the row's `SkuPriceId`, which reads `openai:fallback:<class>` on each row the fallback priced.

So that it is seen sooner next time: the catalog's daily check now fails two weeks before any price ends with no price after it, and a row whose price ended says so, with the day.

### Read this if you use `costroid reconcile`

Since the day 2026-11-23 a small day read `price miss` with every token count equal to the provider's. From that day Anthropic's cost report rounds each line to USD 0.000001 and still writes six places of a cent, the last two of them zero. `reconcile` held each dollar figure to the last written digit, USD 0.00000001, so a class of 6 tokens that cost USD 0.0000006 and is reported as USD 0.000001 was a miss.

- A day from 2026-11-23 whose every figure from the report is a whole multiple of USD 0.000001 is compared at that unit, one unit for each line a figure sums. Any other day is held to the written digit, as before. A price wrong by a whole unit or more still misses. [`docs/reconcile.md`](docs/reconcile.md) says how to read a day's precision by hand.
- The table reads `match at USD 0.000001` on such a day, and a note states the precision. A token class more than 1% from the report and inside its rounding keeps `within` false and reads `outside 1%, inside the report's rounding of USD 0.000001 a line`.
- `reconcile --json` prints `costroid.reconcile/0.2` when a row was compared at the report's rounding. It adds `compared_at`: for each row, the unit its dollars were compared at and how it was read. Every other object is `costroid.reconcile/0.1`, byte for byte.
- [The accuracy page](docs/accuracy.md) runs to 2026-11-28. The days 2026-11-23 to 2026-11-28 pass, and no earlier day's line changed.

Not established: whether the provider now rounds earlier days too. If it does, a day before 2026-11-23 asked again reads a miss it did not read when first saved, never a pass it should not.

### Read this if you use the gateway recipe

A re-run of an agent's run got no gateway key. GitHub sends no `requested` event for a re-run of a workflow run; it sends `in_progress` and `completed`, each with the new attempt. [`recipes/github-gateway.yml`](recipes/github-gateway.yml) minted on `requested` alone, so the re-run's job waited ten minutes for a key and ended before the agent started. The agent never ran without the gateway.

The recipe now mints on `requested` for a first attempt and on `in_progress` for a later one, once for each attempt, and closes on `completed` as before. Recorded GitHub Actions runs 46666847955, 46667282374 and 46667362937 show the conditions as GitHub evaluates them: the mint ran on a first attempt's `requested` and on a second attempt's `in_progress`, and the close on each attempt's `completed`.

What to do: copy `recipes/github-gateway.yml` to `.github/workflows/costroid-gateway.yml` on the default branch again. A copy whose types are `[requested, completed]` still mints no key for a re-run. `costroid lint` takes both copies.

### What you can now do

- Read why the fallback tier priced a row. A row whose sheet price ended notes `priced at the catalog fallback tier: the sheet's price for this model, tier and class ended on <day>`, and the comment says on which day the catalog's price ended. A model the sheet never named reads as before. The figure is the same fallback price either way. The rows `costroid serve` prices carry the same note.
- See when the release you run has gone stale for a model. `costroid doctor` and `costroid version --verbose` print one warning line for each model whose every price in the embedded catalog ended after the catalog was read, with the day and the next step. Neither fails on it. With this release they print none until 2027-01-01, when the prices of GPT-6 Rosalind, GPT-6 Astra for Law, GPT-6.2 Astra for Law, four healthcare models on OpenAI and Gemini 3.8 Flash on GitHub Copilot end: their pages state no price after 2026-12-31.
- Price GPT-6.2 Astra Healthcare, GPT-6.2 Sol Healthcare, GPT-6 Astra Healthcare and GPT-6.1 Sol Healthcare at their own rows. 1.0.0-alpha.35 priced them at OpenAI's fallback tier.
- Run the mint job again when its statement failed. `costroid gateway mint` refused any key its gateway already held, before it stated anything. When the gateway holds the request's key under the run's alias exactly as this mint registers it (the budget, the limits, the team, the user and the metadata), mint registers nothing, says so and states the key again. Any other held key is refused, and so is a second key under the run's alias. Run the mint job again only while the agent's run is in progress: [`docs/gateway.md`](docs/gateway.md) says why.

Not closed in this release: a mint job run again is a new attempt of the attesting run, so a ledger that stored the first statement answers the repeat `409 CREDENTIAL_ATTESTED_ELSEWHERE`. Running it again cures a statement that was never stored, and not one that was.

### Changed

- The price lookup takes the row whose dates hold the request's day, whatever the order of rows in a sheet. A row that starts by its sheet's date holds on any earlier day, so a request made before the sheet was read is still priced. A row that follows an ended price of the same model, tier, region and class now holds from its own start. No answer of catalogs 0.1.0 to 0.4.3 changes. [`docs/catalog.md`](docs/catalog.md) states the rule.
- Gemini 4 Argon on GitHub Copilot, and Claude Opus 4.8 in fast mode, price at the fallback tier from 2026-12-01, and each such row says its price ended that day. GitHub's page states no Argon price after 2026-11-30, and Anthropic's page no longer lists fast mode for Opus 4.8. Opus 4.8's standard tier prices as before.
- On Cursor, Gemini 4 Carbon stays at USD 2 input, USD 10 output and USD 0.1 cache read per million tokens from 2026-12-01, as Cursor's page prints it. Catalog 0.4.3 read USD 4, USD 20 and USD 0.20 from that day.
- Cursor's page changed its form and no longer states some terms. The prices of Grok 4.7 above 256,000 input tokens and of Claude 4 Sonnet above 200,000, the US data residency multiplier and Cursor's OpenAI models keep their rows from catalog 0.4.3, so they price as before.
- Claude Opus 4.5 is marked deprecated. Its prices are unchanged. The catalog's [diff report](https://github.com/Costroid/costroid-catalog/blob/v0.4.4/reports/0.4.4-diff.md) lists every row 0.4.4 adds, removes or changes.
- [`docs/performance.md`](docs/performance.md) states three bars, each with the make target that measures it and the CI job that runs it. Ingest's rows per second are readings of one machine, with their date and conditions: no job runs `make bench-ingest`, and the benchmark fails at no figure. It stated a floor of 10,000 rows a second that nothing held.

### Fixed

- No test prices at today's date. On 2026-12-01 six tests failed with no change to the code, when the promotion above ended. Each now prices on a stated day, and a guard fails a run test that prices at the wall clock.

## 1.0.0-alpha.35 (2026-11-24)

### Read this if you run `costroid serve`

Release 1.0.0-alpha.34 said that the first statement of a row id stood whole, whoever sent it, so a sender of the same tenant who knew a run's row ids could state them first and keep the run's own rows off its pull request. This release closes that. A statement now has an owner: the repository and run a CI token verified, or one shared owner for every statement the ledger did not verify. A row id is kept once per owner, so a run's statement never meets another sender's, and a statement the ledger verified outranks one it did not. Every figure is read through the statements that stand. No stored row is changed. Migration `0014_statement_owner.sql` adds the index and the view; `costroid serve` applies it when it starts.

Still open, as in 1.0.0-alpha.34: a key whose attestation names no pull request and whose rows never arrive takes its count with it, and a re-run of an agent's run gets no gateway key.

### Read this if a script reads Costroid's lines

This release corrects many lines a person reads at the terminal and in the comment. A script that matches on a line's text, or holds standard error to empty, should be read against the two lists below. No exit code changed its meaning, no flag was renamed or removed, and the `conclusion` output, every other output and the result object did not move.

### Breaking changes

At the terminal:

- A flag of a command that stands after an argument is a wrong command line, exit 2: `costroid: --json stands after an argument, and flags come before arguments`, then the command line with its flags first. `costroid lint FILE --json` answered that `--json` does not exist and exited 125. `costroid run`, `report` and `follow-up` take every word after their first argument as before.
- A flag before the command, as in `costroid -q validate` or `costroid -v`, is named as a flag. It was called an unknown command. The exit code is 2 as before.
- An error that names no next step ends on the address of one section of the troubleshooting page, `See https://docs.costroid.com/troubleshooting#<section>.` It ended on the page's address.
- Every line that named a page as `docs/<page>.md` names it as `https://docs.costroid.com/<page>`: fixes of `costroid doctor`, notes of `costroid init`, fifteen help pages, and warnings of `export`, `merged`, `reconcile`, `connect`, `gateway` and `report`.
- `costroid validate` on a file whose own keys are valid and whose policy pack is not opens with `costroid.yml: the policy pack it names is not valid, and its own keys are`. It opened with `costroid.yml: valid`. Exit 1 is unchanged.
- A policy pack with more than one fault is printed one fault to a line by `costroid validate`, `costroid policy` and the report, eight lines at most, the last saying how many more the compiler wrote. The faults ran together on one line, with a `?` where each line ended. `validate --json` states the same lines in `pack.message`.
- `costroid run` and `costroid ingest-run` name the result object in the line that names the rows: `costroid: 19 rows in rows.jsonl, catalog 0.4.3, and the result object in rows.run.json`. Under `run --json` the object is printed before the summary.
- `costroid policy --json` opens with a key `schema` that names `costroid.policy/0.1`, each line of `costroid merged --json` with one that names `costroid.merged/0.1`, and `costroid egress report --json` with one that names `costroid.egress/0.1`. `merged --dry-run` names its line `costroid.merged-fact/0.1`. The other keys are unchanged.
- `costroid policy` prints the lines above its verdict sentence as plain text. They carried the comment's Markdown code marks.
- `costroid result` says `costroid: asking <host>` on standard error before its first request, and `costroid export` and `costroid gateway mint` and `close` print a line every 10 s while they wait. `--quiet` drops each.
- `costroid init` draws every amount with at least two decimal places, `USD 5.00`, and on GitLab ends on `… before its first merge request.` `costroid report`'s warning of another cap draws the cap the same way.
- `costroid emit-otlp --rows -` with no rows says `costroid: standard input holds no rows, so nothing was sent`. It named `-`.

In the comment, the check and the job summary:

- Every amount states its basis in its own sentence, label or row. A baseline's median or P95 reads "at list". A rule's own line names the bases its cost adds. The cap line reads "Cost: USD 0.0283136 at list (Measured), USD 0.0273136 and 16960 tokens over the cap." A receipt's figure reads "at list (List-equivalent, not billed)". A figure's fold is labelled with its basis, and each infrastructure row has a Basis cell.
- A comment says once who vouched for its figures, in its first line where a rule was kept: "Nothing outside the job checked the figures, so the check is neutral." or "A ledger checked the rows against the job's OIDC token." The "Unchecked:" and "Checked:" lines are left out there.
- The title of a demoted rule carries the figure and the budget, and ends "After 2026-12-12 09:00 UTC this fails the check."
- The job summary holds the comment's three columns. The catalog and each figure's token counts are in its folded details: "Tokens: 8 uncached input, 15605 cache read, 7945 cache write and 272 output." A figure from a subscription login is marked ", subscription" in its cell, and one sentence under the table says what that means.
- Infrastructure figures, a receipt's sessions and the pull request's totals stand in one folded section under the table.
- `costroid demo --state capped` opens on the run past its cap, where it opened "Within budget". Its example sets no budget.

### What you can now do

- Read in every comment what Costroid is, with a link to the page on how the check decides. No failing comment linked it.
- Read under a check that fails because the rows artifact was refused that no approval changes it, with a link to the fix.
- Run `costroid init … --pr` from a script or a coding agent without it waiting for ever. Where standard input is not a terminal and no `--key-env` is given, `init` lists the repository's secrets first, and where none is the agent's key it refuses before it writes a file and names `--key-env`.
- Pipe rows into `costroid policy`, `report`, `follow-up`, `export` and `reconcile` with `--rows -`, as into `emit-otlp`.
- Read `costroid lint-recipes` and `costroid reconcile` as JSON with `--json`: `costroid.lint/0.1` and `costroid.reconcile/0.1`. `lint-recipes` states a rejected line with the severity `costroid lint` gives the same finding, and exits 1 on any of them, so `count.high` can be 0 beside exit 1.
- Ask for a subcommand's help by name: `costroid help keys create`.
- Read `costroid doctor`, `init` and `policy` at a terminal of 80 columns without a word broken. Into a pipe each prints its lines whole, as before.
- Open a pull request with a second `costroid init --force --pr` that holds the `costroid.yml` the first `init` wrote. The list `init` prints before its commit is the set it commits.
- See in a ledger which rows met another statement: `POST /v1/rows` answers `contested`, the rows whose id another run's verified row also holds, and `outranked`, the rows of a run that an unverified statement of the same charge gave way to. `GET /v1/pulls/{pr}` answers `contested_rows` and `outranked_rows`. A team that sends telemetry with an ingest key and rows with the job's token reads its rows outranked, none contested.

### Fixed

- `costroid init --pr` waited for ever on a key prompt when standard input was not a terminal.
- `--rows -` was read as a file named `-` on five commands.
- The baseline sentences and the receipt's amount stated a figure with no basis.

## 1.0.0-alpha.34 (2026-11-24)

### Read this if you ask `costroid serve` for a verdict

Two faults were found in the verdict `costroid serve` answers at `POST /v1/pulls/{pr}/verdict`, each by a test written to look for it. Both are closed in this release. Neither reached the check or the comment the report job posts, which do not ask the service.

**A budget passed on part of what the gateway counted.** The service summed a pull request's gateway figure only over the keys its rows name. A run whose rows were not on the pull request took its key's count with it: left out by the pull request's own workflow, or lost by a failed ingest job. In the test, two runs with USD 0.5 and USD 10 counted against a budget of USD 5 read `success`, with `pr_budget` `pass` at USD 0.5. Now the attesting run, which a pull request cannot edit, names the pull requests GitHub lists for the run a key is for, and the ledger sums the count of every key attested for a pull request, whether its rows arrived or not. A key with no count yet keeps the budget from passing, and a count over the limit fails `pr_budget` with no rows at all.

**A verdict concluded `success` on settings the caller chose.** The service read `costroid.yml` at the commit the request names, or took the file the request states where it has no GitHub App. A pull request's own job could name its own head, whose file holds a looser budget or names no policy pack, and be answered `success` where the base's file answers `failure`. Now the service concludes `success` only on settings it read itself at the head of the pull request's base branch. Anything else is `neutral` at best, a `failure` stays a `failure`, and `override_record` says why.

What to do, in this order:

1. Upgrade `costroid serve`. It applies migration 0013 when it starts.
2. Then move the gateway recipe's pin to this release, so `costroid gateway mint` names the pull requests. A newer `mint` against an older ledger still attests, and warns that the ledger is older.
3. Give the ledger its GitHub App, if a verdict's `success` matters to you. Without the App the service reads no file itself, so its verdict is `neutral` at best from this release on. [`docs/serve.md`](docs/serve.md) states the rule under "Success only at the base".

Not closed in this release, and stated so you can weigh it:

- An attestation that names no pull request reads as before, by its rows: one stored by an earlier release, and a run GitHub lists no pull request for. For such a key, a run whose rows do not arrive still takes its count with it.
- The first statement of a row id stands whole, whoever sent it, so a sender of the same tenant who knows a run's row ids can state them first.
- GitHub sends no `requested` event for a re-run of a run. [`recipes/github-gateway.yml`](recipes/github-gateway.yml) mints on that event, so a re-run of an agent's run gets no key.

### Breaking changes

- `costroid serve` concludes `success` only on settings it read at the head of the pull request's base branch through its GitHub App. A ledger with no App, a `config_ref` that is not the base's head, and a pull request the host did not answer conclude `neutral` at best. A base branch that moved during a run reads `not_base`; asking again cures it.
- `pr_budget` in the service's verdict fails with `over_limit` when the gateway's counts for the pull request are over the limit, with no rows and while another key is uncounted. It read `unproven`. A sum within the limit never passes while a count is missing.
- A customer's policy pack is read only at the base's head. A verdict off the base reads no pack and states `customer_pack` as a pack it did not read.
- `costroid validate` compiles the policy pack beside `costroid.yml` and exits 1 on one that does not compile, where it said `valid`. Where the pack's file is not there to read, it says so and the file is still valid. Its `--json` object is `costroid.validate/0.2` and adds `pack`.
- Migration `0013_credential_pulls.sql` adds the table `credential_pulls`. `costroid serve` applies it when it starts.

### What you can now do

- Install the chart without a crash loop. `costroid serve` waits for its database at start, every 2 s for up to 110 s, under the chart's startup probe of 120 s. With the bundled Postgres a first install restarted the service two to four times; it restarts none now. A wrong password, a missing role or a failed migration still end the start at once.
- Trust the chart on a real cluster. On every pull request, CI installs it on a kind cluster in both shapes, fresh and as an upgrade from the last release's chart and published image, and reads each run's total back exactly. [`scripts/chart-install.sh`](scripts/chart-install.sh) runs the same walk on your machine.
- Read under a policy pack that is not valid what to do next.

### Fixed

- Reinstalling the chart with its bundled Postgres locked the service out of its own database: `helm uninstall` removed the chart's Secret while Postgres kept its volume and its roles' passwords. The Secret is now kept on uninstall. A chart from an earlier release still removes it: run `helm upgrade` with this chart before you uninstall. [`docs/ledger.md`](docs/ledger.md) says how to start empty.

## 1.0.0-alpha.33 (2026-11-24)

### Read this if you run `costroid serve` with both telemetry and rows

`costroid serve` counted one request's cache writes twice when telemetry stored them first at an assumed lifetime and `POST /v1/rows` then sent them at the stated one. The two rows take different ids, and a row sent to the rows entrance names no request, so the ledger could not match them. In the test that found it, one such request raised a month's total from 1.9375 to 2.9375 USD. This release closes it: the ledger records the row ids each request's cache writes take, and leaves out a later write that carries one of them in the same run.

Rows stored before this release are matched as before, so a request whose first write was stored by an earlier release can still be counted twice by a later one. One case is not closed: two statements of one request's cache writes, both sent to `POST /v1/rows`, at different lifetimes. [`docs/serve.md`](docs/serve.md) states the rule a ledger keeps and that limit.

### Breaking changes

- Migration `0012_request_write_ids.sql` adds the table `request_write_ids`. `costroid serve` applies it when it starts.
- A GitHub App registered with `costroid app` now asks for `pull_requests: read`, where it asked for `write`: nothing `costroid serve` does posts on a pull request. An App registered from an earlier release keeps `write` until its owner sets Pull requests to Read-only in the App's settings; its tokens ask for read either way. [`docs/github-app.md`](docs/github-app.md) gives the steps.

### What you can now do

- Read in one place what Costroid can read and change. [`permissions.json`](permissions.json) lists every call Costroid makes to GitHub and GitLab, every `gh` and `git` command it runs under your own sign-in, and every permission each recipe's job and the GitHub App ask, each marked read or write with its reason and its basis: the publisher's own page, or a recorded GitHub Actions run. [`docs/permissions.md`](docs/permissions.md) is the same list for a person. A test holds the file to the code in both directions, so a call cannot be added without it.
- Give the merged job less. [`recipes/github-merged.yml`](recipes/github-merged.yml) no longer asks for `contents: read`: listing a commit's pull requests needs `pull-requests: read` alone, which a recorded run on a private repository showed. `costroid lint` still takes a copy of the recipe from an earlier release.

### Fixed

- Which of two statements of one row in a single batch stands is decided in the batch, the earlier one. It rested on the order the database inserts in.
- [`docs/troubleshooting.md`](docs/troubleshooting.md) told a reader to give the `report` job `contents: read` when the repository's visibility could not be read. Every workflow token reads it, so no permission is missing: the rows now name the real causes and the cure for each.
- `docs/github-app.md` said the App posts Costroid's comment on a pull request. It never did.

## 1.0.0-alpha.32 (2026-11-24)

### Read this if `costroid.yml` writes a switch with a capital letter

`policy.enforce`, `approval.allow_author`, `comment.show_cost` and `comment.receipts` read `True` and `TRUE` as false, though `costroid validate` took them. So under `enforce: True` the warn-only period ran on, under `allow_author: True` the author could not approve, under `show_cost: True` amounts were withheld, and under `receipts: True` receipts were off. Each switch now reads as the boolean YAML writes: `true`, `True` and `TRUE` are true, and `false`, `False` and `FALSE` are false. A file that writes `true` and `false` in lower case reads as it did.

### Breaking changes

- `costroid gateway mint` and `costroid gateway close` exit 1 when a ledger of the team's own took the key's attestation or the gateway's count and refused it. They exited 125 up to 1.0.0-alpha.31. A ledger that cannot be reached still exits 125. [`docs/exit-codes.md`](docs/exit-codes.md) states the rule: a service that took the request and refused it is exit 1.
- Migration `0011_rule_demotions.sql` adds the table `rule_demotions` and the column `base_branch` to `failing_verdicts`, which no release wrote to. `costroid serve` applies it when it starts.

### What you can now do

- Let a ledger demote a cost rule that reviewers keep overriding. `costroid serve` now keeps its own record of the failing verdicts it answered and the approvals it verified, and a cost rule whose failures were approved more than one time in five warns for 30 days where it would fail. The record needs 10 failing pull requests and approvals from 2 accounts, is kept per base branch, and never counts the pull request being judged. A failing verdict is recorded only when the service read `costroid.yml` itself at the head of the pull request's base branch, as GitHub names it, and an approval only after GitHub confirmed the approver's write role. A check run, a rows file and a request body never reach the record, and without a ledger no rule is demoted. A demoted rule concludes `neutral` at best. [`docs/policy.md`](docs/policy.md#demotion-by-the-override-rate) states the rule.
- Know where a demotion shows, and where it does not. It shows in the verdict the service answers at `POST /v1/pulls/{pr}/verdict`. The check and the comment the report job posts are not changed by it. Of the six cost rules only `pr_budget` can fail at the service, so only it is demoted today.
- Turn demotion off: `policy.auto_demote: false` in `costroid.yml` on the base branch keeps every rule as written and re-arms each at once. The default is `true`. A release before this one refuses the whole `policy` mapping when it holds the key, and runs no rule, as for each key added before.
- Read from the verdict's `override_record` whether it reached the ledger's record, and why not when it did not.
- Send to a Costroid Platform that speaks `integration/v0.7`. `costroid export`, `costroid merged` and `costroid reconcile --export` send by v0.7 to a platform that states it, and fall back as before. By v0.7 a batch belongs to one attempt of its run, and on a `pull_request` run a row that names another pull request than the run token's goes as `unverified`. A refusal of a batch bound to another attempt says to drop `--batch-id` on GitHub Actions, where `export` names a batch per attempt.
- State a gateway key to Costroid Platform. With `COSTROID_PLATFORM_URL` set, `costroid gateway mint --for-triggering-run` and `close --for-triggering-run` attest the run's key and the gateway's settled count to the platform as well as to a ledger. A platform that does not offer the statement, one that has not bound the installation, and one that refuses a run no protected branch holds each warn, and the step goes on. Any other refusal names its code and the contract's sentence and exits 1. A server error is sent again for up to 150 s. No request follows a redirect. [`recipes/github-gateway.yml`](recipes/github-gateway.yml) passes the platform's address, its token and the owner's installation to both jobs, and states nothing where they are not set.

### Changed

- An object with a demoted result is written as `costroid.result/0.14`. Its title names no amount and says the check is neutral, and the rule's own line gives the amounts. Every other object is the version it was.
- `costroid merged` names a GitHub key set that stays unavailable: after its resends it prints the code `INSTALLATION_PROOF_KEYS_UNAVAILABLE` with its sentence and exits 1.
- The help of `costroid export`, `costroid merged` and `costroid reconcile` names the versions each sends by.

## 1.0.0-alpha.31 (2026-11-23)

### Read this if you run `costroid serve` with the gateway

Release 1.0.0-alpha.30 said that on a private repository on GitHub Free, Pro or Team, a pull request's own run can reach the environment that holds the gateway's keys, so an attested key and an attested count were the word of whoever can push a branch. This release closes that. A ledger now takes an attestation and a count only from a run that a pull request cannot edit: one that `workflow_run` started from a protected branch.

Until you move to the new recipe, your rows read `windowed` where they read `exact`, and a budget no longer passes on the gateway's count. Nothing stops running: `costroid gateway mint` and `close` warn and go on, and the gateway still holds each run to its budget. To earn the grade again:

1. Copy [`recipes/github-gateway.yml`](recipes/github-gateway.yml) to `.github/workflows/costroid-gateway.yml` on the default branch.
2. Remove the `gateway-mint` and `gateway-close` jobs from the agent's workflow.
3. Let the `costroid-gateway` environment admit the default branch alone.
4. Protect the default branch with a ruleset.

On a private repository on GitHub Free no branch can be protected. There the recipe runs, warns that the default branch is not protected, and its rows read `windowed`. That is the true reading for such a repository. [`docs/gateway.md`](docs/gateway.md) states the rule and its limit.

### Breaking changes

- `costroid serve` takes a key's attestation and a gateway's count only under a token that states `event_name` `workflow_run`, a `ref` under `refs/heads/`, and `ref_protected` as the JSON string `"true"`, from a job in the gateway's environment, for another run than the one that sends it. Any other token is refused with 403 `CREDENTIAL_RUN_UNPROTECTED`, and nothing is stored.
- A key attested from a job of the pull request's own run, the setup `recipes/github-claude-code-litellm.yml` shipped until now, reads `windowed` where it read `exact`, and its count no longer lets a budget rule pass.
- A row reads `exact` only when the head it states is the head the protected run attested, which GitHub's `workflow_run` event named for its run.
- A ledger keeps one gateway figure per key, written once. The same string sent again is answered 204. Another figure is refused with 409 `CREDENTIAL_SPEND_HELD`. The larger of two figures is no longer kept. `costroid gateway close` no longer sends a figure that has not settled: it warns and sends none.
- A ledger keeps one attestation per attesting run. A second key from the same run is refused with 409.
- `costroid gateway mint` refuses a key the gateway already holds. It calls LiteLLM's `/key/list` on every mint, so an admin key limited to named routes needs that route.
- `costroid lint` and `costroid lint-recipes` gain the rule `gateway-trigger`: the gateway's admin or sealing key in a workflow that any event but `workflow_run` starts is a finding.
- Migration `0010_protected_attestation.sql` adds the tables `credential_attestations` and `credential_spend`, and the service's role loses every grant on `minted_credentials` and `gateway_spend`. `costroid serve` applies it when it starts. A row stored `exact` before this release keeps that grade: it was graded under the environment's rules alone, and no count kept before this release reaches a verdict.

### What you can now do

- Mint and close a run's gateway key from a workflow that a pull request cannot edit: `costroid gateway mint --for-triggering-run` and `costroid gateway close --for-triggering-run`. The run, its attempt and its head come from GitHub's `workflow_run` event. A fork's run, and a run that another event than `pull_request` started, are refused. The key's budget is `policy.run_budget_usd` in `costroid.yml` at the pull request's base, where that file sets one.
- Read from a warning why a run's rows read `windowed`, and what to do: move to the new recipe, or protect the default branch.
- Keep a ledger's own record of failing verdicts and approvals: migration `0009_override_record.sql` adds an append-only record. Nothing writes to it or reads a rule's demotion from it in this release.

### Fixed

- `docs/gateway.md` and `docs/serve.md` describe the rule a ledger applies, in place of the paragraph of 1.0.0-alpha.30 that described the weakness.

## 1.0.0-alpha.30 (2026-11-23)

### Read this if you run `costroid serve` with the gateway on a private repository

`docs/gateway.md` and `docs/serve.md` rest an attested key, and a budget that passes on the gateway's count, on the protection rules of the environment that holds the gateway's keys, and they named required reviewers. On GitHub Free, Pro and Team that rule exists only for public repositories. On a private repository on one of those plans, a pull request's own run reaches the environment once its branch rule admits `refs/pull/*/merge`, so an attested key and an attested count are the word of whoever can push a branch. The pages now say so. No behaviour changes in this release: treat the `exact` grade and a pass on the gateway's count as that person's statement on such a repository. A later release moves the two attesting jobs to a workflow that a pull request cannot edit.

### Breaking changes

For anything that matched a line's text or read a stream.

- `costroid run` writes one more line on standard error, first, just before it starts the agent: `costroid: running <agent> under a cap of USD <amount>`, such as `costroid: running claude-code under a cap of USD 5.00`. `--quiet` drops it. A run that starts no agent does not print it. A script that read the first line of `run`'s standard error as the summary's reads the run's result object instead, from `--json` or from the file beside the rows.
- `costroid validate` on a valid file ends, on standard error, on `Next: costroid policy --rows FILE holds a run's rows to this file.`
- `costroid serve` prints its help page on standard output when `--help` or `-h` follows other flags. It printed it on standard error there.
- On a fork's pull request whose rows are within a budget, the comment's fold, the check's summary and the job summary read `Over budget, the check would stay neutral, because a fork's rows are the fork's own claim.` They read `Over budget, the rule would fail.` The title, the conclusion, the machine block and the outputs are unchanged.
- The folded details of a comment with figures, and the check's and the job's summaries, gain one closing paragraph, described below. No title, conclusion, output or machine block reads it.

### What you can now do

- Read Costroid's own accuracy record where you read its figures. The fold of a comment with figures ends on one line about the test Costroid runs on its own repository, as this release carries it: how many of the last 14 days on [`docs/accuracy.md`](docs/accuracy.md) passed, failed days included, and how close the token counts came on the days that passed. A day counts only when the agent ran alone on its key, because a provider reports a key's day and never an agent's. The line speaks only for a measured run of the agent and provider the test ran; a subscription run, a run of several agents or providers, another agent or a fallback price is told that no day speaks for its figures. Every form closes: "Nothing has compared this run with a provider's report."
- See that `costroid run` has started the agent, and under what cap, before the agent prints anything.
- Read the amount and the budget in the title of the check the approve button of `costroid serve` posts, on a repository whose comment shows amounts, as in the one `costroid approve` posts.
- Trust the examples: every example of what a command prints, in the README and in `docs/`, is held by a test to a run of the command or to a recorded state.

### Fixed

- Six documented examples no longer matched their command and now do: the `doctor` and `lint` objects of `docs/output.md`, the pull request's total in `docs/agents.md`, the verdict's times in `docs/policy.md`, the receipt's line in `docs/receipt.md`, and a refusal in `docs/gateway.md`.
- The entry for 1.0.0-alpha.27 said every dollar figure on the accuracy page equals the provider's. They are equal to the digits the provider's report states: the page shows 0.001932885 beside 0.00193288 on 2026-11-12.
- `costroid serve` logs a warning about `costroid.yml` as a line of its JSON log, where a plain line could enter it.

## 1.0.0-alpha.29 (2026-11-22)

### Breaking changes

Standard output and standard error. [`docs/output.md`](docs/output.md) states what every command prints on each. Standard output now holds only what a command was asked to print, and everything a command says about its work is on standard error. A script that read one stream alone reads these lines on the other; `2>&1` reads both as before.

- `costroid lint` prints its high and medium findings on standard output, above its notes and its count. They were on standard error, and the notes came first. `costroid lint-recipes` prints each rejected line on standard output.
- The `Next:` line of `costroid demo`, `costroid init`, `costroid doctor` and `costroid validate` is on standard error. It was on standard output.
- `costroid init` says what it wrote and what is left on standard error: each `costroid: wrote ...` line, `costroid: <file> exists, and init left it as it is`, GitLab's include line, what each push can spend, the commands left, the notes. Standard output is empty unless `--existing` prints its patch there. With `--pr`, each `$ <command>` line and init's own lines are on standard error too.
- `costroid export` says what it sent or wrote on standard error: `costroid: batch <id>, <n> rows, sha256 ...`, `costroid: batch <id> ingested, <n> rows`, `costroid: pull request <n> of <repository>: <link>`, `costroid: <file> holds no rows, so nothing was sent`, and with `--format --out` `costroid: wrote <n> rows as <format> to <path>`. `--format` without `--out` still prints the file on standard output. The action's `ingest` stage prints the same lines as before: it reads both streams as one.
- `costroid merged` says what the platform stored on standard error, with or without `--json`. `costroid connect` prints `costroid: <installation> is bound to tenant <tenant>, proven at <time>` there, `costroid emit-otlp` its `costroid: sent <n> spans ...` line, `costroid reconcile --export` its two lines about what the platform took, and `costroid app create` the address to open and the lines about the App it created.

Command lines and exit codes.

- `costroid serve`, `costroid keys create`, `costroid egress report`, and `costroid gateway keygen`, `public-key`, `request`, `mint` and `close` refuse an argument they do not read: `costroid: <command> takes no argument`, exit 2, and none of their work is done. They ignored it. `costroid report` and `costroid follow-up` still ignore one, so a job that passes one keeps running, and their help says so.
- Ctrl-C ends every command but `costroid serve` with exit 130. `costroid run` first stops the agent and every process it started, writes the rows of what was spent, and then exits 130; it exited with the agent's own code. A command waiting on standard input or on a prompt ends too. `costroid serve` drains and exits 0, as before.
- A rows file with a row that states the tag `costroid/origin` is refused whole. `costroid report` and `costroid follow-up` state no figure, with reason `invalid_row`. `costroid policy`, `costroid export`, `costroid reconcile` and `costroid emit-otlp` exit 125 before they send or write anything. Only the report builds such rows, in memory, from a receipt.

### What you can now do

- State what your own machine spent on a branch: `costroid receipt` prints the token counts of your Claude Code sessions on the branch as a comment for its pull request. Post it with `costroid receipt | gh pr comment <number> --body-file -`, or paste it. It reads no prompt, answer, tool input or output, or file contents, prints no amount, refuses to run in a CI job, and sends nothing. [`docs/receipt.md`](docs/receipt.md) says what it reads and what the posted comment reveals.
- Show a receipt on the pull request: the action's report stage takes `receipts: "true"`. The report reads the newest unedited receipt the pull request's author posted, prices it at the catalog it carries, and states it on one line on the comment, the check and the job summary, apart from the run's cost and marked unchecked. No budget, rule, total, title, conclusion or output reads it. `comment.receipts: false` in `costroid.yml` on the base branch turns it off, and a pull request cannot turn it back on.
- Read the new result by its version: a report that read a receipt writes `costroid.result/0.13`. Every other report writes the object it wrote before, byte for byte.
- Silence a command: `-q` and `--quiet` on every command keep warnings and errors on standard error and drop every other line. Standard output and the exit code do not change.
- Read three more commands from a script: `costroid doctor --json`, `costroid lint --json` and `costroid validate --json` print one object on standard output, `costroid.doctor/0.1`, `costroid.lint/0.1` and `costroid.validate/0.1`. Standard error and the exit code are as without the flag. A field is added under the same first number and never removed or renamed under it.
- Give a bug report what it needs: `costroid version --verbose` adds the build's commit, the operating system and architecture, the result versions this release writes, and whether the directory holds `costroid.yml`. It prints no secret, no value of the environment and no path. `costroid version --json` prints the same facts as `costroid.version/0.1`.
- See that a command is waiting: `costroid export`, `merged`, `connect`, `reconcile`, `doctor`, `app create` and `gateway mint` say `costroid: asking <host>` before their first request to a host.
- Have `costroid lint` and `costroid lint-recipes` name a `receipts` input on a stage that posts no report (`receipts-input`).

### Changed

- `costroid doctor` with nothing left to fix ends on `Next: gh pr create --fill opens the pull request that Costroid comments on.`, and on GitLab on `Next: open a merge request, as https://docs.costroid.com/recipes#gitlab-ci says.`

## 1.0.0-alpha.28 (2026-11-22)

### Breaking changes

Exit codes. [`docs/exit-codes.md`](docs/exit-codes.md) states what every command exits with.

- A wrong command line exits 2 on every command but `costroid run`: an unknown command or subcommand, a flag the command does not have, a flag without its value, a value of the wrong form, a required flag or argument left out, an argument too many. It exited 125. A script that tested for 125 to catch a mistyped flag tests for 2. `costroid run` keeps 125 for its own command line, because it passes the agent's exit code through and every code below 124 is the agent's.
- `costroid init` outside a git repository exits 125. It exited 2.
- `costroid version` and `costroid --version` refuse a flag or an argument they do not read and exit 2. They printed the version and exited 0.
- `costroid gateway`, `costroid app`, `costroid keys` and `costroid egress` with no subcommand print a short page on standard output and exit 2. They printed the whole help page on standard error and exited 125. `costroid keys revoke` with no id, or with one that is not 64 hexadecimal characters, exits 2 and prints two lines.
- Unchanged: 0, 1 and 124 wherever they stood; 3 under `costroid report --exit-on-verdict`; the agent's own code under `costroid run`; 1 where Costroid Platform or an endpoint refuses what `export`, `merged`, `connect` or `emit-otlp` sent.

Help and errors, for anything that matched their text.

- `costroid` alone and `costroid help` print a new screen of 22 lines that lists every command once, in four groups. The lines `Usage:`, `costroid run --budget-usd N -- <agent command>`, `Other commands:` and `Ledger commands:` are gone.
- Every `costroid help <command>` page opens with a sentence, then `Usage:`, examples, a line for each flag, what the command reads from the environment and its exit codes, and ends on `Documentation:` and an address.
- A flag a command refuses prints `costroid: <flag> is not a flag of costroid <command>`, `costroid: <flag> needs a value` or `costroid: <flag> takes <form>, not <value>`, then at most two more lines. `flag provided but not defined: -name`, `flag needs an argument: -name`, `invalid value "v" for flag -name` and the help page after them are no longer printed.
- `costroid: unknown command "x"` is followed by `The nearest command is <name>.` or `No command is near it.` Nothing is run by guess.
- An error that ends a command can have more than one line. The first is `costroid: ` and what is wrong. Under a finding about the command line stands `Run costroid help <command> to see its usage.` Under an error that names no next step stands `See https://docs.costroid.com/troubleshooting.` A script that read the last line of standard error finds the error on the first.
- `costroid init`, `costroid doctor`, `costroid demo`, `costroid run`, `costroid policy` and `costroid report --preview` no longer put the command's name and a colon before an error, and `costroid result` no longer prints `scm:` inside one.
- A file or a program the system could not find is named in words: `<path> does not exist`, `<path> is a directory`, `<program> is not on PATH`. `open <path>: no such file or directory` and its kin are no longer printed by the commands of a first run.
- `costroid validate` and `costroid lint-recipes` read a word that opens with a dash as a flag and refuse it. Put `--` before a path that opens with a dash.
- `costroid demo` prints, above its last paragraph, `Next: costroid init github --agent claude writes the workflow that posts this.` `costroid init`, `costroid validate` on a valid file, and `costroid doctor` with no fail and no warn end on a line that opens `Next:`. A script that read the last line of `doctor` or `validate` finds its line by its prefix (`costroid: doctor:`, `<file>: valid`).
- `costroid init` with a host and no `--agent` prints `costroid: name the agent with --agent`, then each agent of the host once with what its recipe does, and an example that runs as printed. With neither a host nor an agent, in a repository whose remote names no host, it asks for both in one refusal.
- `costroid doctor` counts an agent that is not installed on this machine as `ok` where a workflow or a GitLab template of the repository installs it. It prints one line for a `gh` that is not signed in, where it printed up to three, and one line for a repository with no remote.
- `costroid run` ends on `costroid: cap USD 5.00 (client-side estimate, can pass the cap)`, where it read `costroid: budget USD 5, agent-flag: client-side estimate, can pass the cap`, and on `costroid: over the cap by USD …`, where it read `costroid: over budget by USD …`. `costroid run` and `costroid ingest-run` state the cost as `costroid: USD 0.001619725 at list (List-equivalent, not billed)`.

The check and the comment.

- The check `costroid follow-up` posts for a fork's pull request whose rows break a rule is titled `Over budget, on a fork's own rows: … A fork's rows are the fork's own claim, so the check is neutral.`, in the warn-only period and after it. It no longer says the check will fail when the period ends.
- On a repository whose comment shows amounts, the check `costroid approve` posts names the amount in its title and no longer ends "Amounts are withheld here."
- On GitLab the note says "merge request" where it said "pull request", and the rule's line opens "Merge request budget:". Keys, rule ids, tags and outputs keep `pr` and `pull_request`.
- `policy_pack` is no longer a reserved key. `costroid validate` and the report refuse a value that is not a path from the repository's root ending `.rego`, and a `costroid.yml` with such a value runs no rule.

The install script.

- The script no longer stops on a machine without cosign. With no cosign 3 or later on `PATH`, it downloads cosign v3.0.6 into its temporary directory, runs it only when its SHA-256 is the one the script holds for that machine, and removes it. It exits 0 where it exited 1. `costroid: cosign is not on PATH, and nothing is installed without its check: …` is no longer printed.
- The script never runs a cosign on `PATH` that states a version older than 3, or none: it names it and downloads the pinned one. A cosign older than 3 refused a genuine release.
- `costroid: <directory> is not on your PATH: add it, or run <directory>/costroid` is now `costroid: <directory> is not on your PATH. To add it in this shell, run:`, followed by an `export PATH=…` line. The script's last line is `Next: … demo prints the comment a pull request gets.`
- The by-hand block in `docs/install.md` checks with `sha256sum -c` and installs into `~/.local/bin` without `sudo`.

### What you can now do

- Hold a run to a multiple of what nearly every earlier run cost: `policy.max_p95_factor: 2` fails a run that costs more than twice the P95 of the same agent's latest 20 runs on the pull requests merged into the base branch. The factor is a plain decimal of at least 1 and below 10000. With fewer than 20 runs the rule does not run and never passes: it concludes `unproven` with reason `no_baseline`. The rule is `run_p95`; its result states `p95_usd`, `limit_factor` and `baseline_runs`.
- Add rules of your own: `policy_pack: .costroid/policy.rego` names one Rego file in the repository. The report, a fork's follow-up, `costroid policy` and `costroid serve` read it at the commit they read `costroid.yml` at, which on a pull request is the base branch's, run it in a child process, and add its warnings and failures to the check. A pack never makes a check pass. [`docs/policy.md`](docs/policy.md) holds a complete example, what a pack may call and see, and what each fault concludes.
- Try a pack before a pull request does: `costroid policy --rows rows.jsonl --config base.yml --pack base-policy.rego`.
- Run a pack on a ledger of your own: `costroid serve` runs one when the verdict request names the GitHub App's `installation` and the service read `costroid.yml` and the pack itself. It runs at most 4 at once and answers `503 PACK_BUSY` past that.
- Read the new results by their version: a verdict that holds a `run_p95` result is written as `costroid.result/0.11`, and one that holds a pack as `costroid.result/0.12`. Every other report writes 0.9 or 0.10 as before. A reader that accepts a fixed list of versions adds these two when the repository sets either key.
- Read on the comment when a pull request changes its pack or `policy_pack`: the change applies after the merge, because the verdict reads the base branch's file.
- Read what every command exits with on one page, [`docs/exit-codes.md`](docs/exit-codes.md), and on each command's help page.
- Read an example on every help page. A mistyped command, subcommand or flag names the nearest one.
- Pipe to two more commands: `costroid validate -` and `costroid emit-otlp --rows -` read standard input.
- Install on a machine that has no cosign, with the release's signature still checked on every install.
- See the example comment with nothing installed: `docker run --rm ghcr.io/costroid/costroid:<release> demo`.
- Follow the README from its first line: it installs before its first command, and every command on its first screen runs with no key.
- Check the install path yourself: `make install-walk` follows the README and the install page in fresh `ubuntu:24.04`, `debian:12` and `alpine:3.20` containers and fails on a command that does not run as written.

A branch that pins an older release: a pull request's workflow file is the branch's own, so a branch can pin a release that does not read `policy_pack`. That release warns that the key is reserved, runs Costroid's rules, and runs no pack.

### Fixed

- `costroid help validate` said a policy amount written as a float, such as `5.0`, is a problem. `validate` and the check both take it. The page now says what they do.
- GitHub's contents API is asked for a nested path segment by segment.
- `docs/troubleshooting.md` told a reader whose cosign refused a signature to report a forged release. A cosign older than 3 refuses a genuine one; the row names that cause first.
- Two tests no longer take each other's port.

## 1.0.0-alpha.27 (2026-11-21)

### Breaking changes

- The `costroid` check's title is a sentence that says what is true of the run, such as `Within budget, by the job's own figures: this run cost USD 0.0391529 at list (Measured) of the USD 5.00 run budget. Nothing outside the job checked the figures, so the check is neutral.` It read `Verdict: neutral`. The comment and the job summary open with the same sentence, and the line `**Verdict: neutral.**` is gone. A script that matched on the title or on that line reads the `conclusion` output or the result object instead. The conclusion values, the exit codes, the machine block and the step's outputs are unchanged. [`docs/policy.md`](docs/policy.md#what-the-check-says) lists what the sentence can say.
- `costroid policy` no longer opens with `Verdict: <conclusion>.` It prints each rule its last line does not name, then ends on the same sentence. Its exit codes and `--json` are unchanged.
- An amount a person reads shows at least two decimal places: `USD 5.00`, where the comment read `USD 5`. No digit is rounded or dropped. The machine block, the outputs and `--json` keep the exact string, so a script reads an amount from them.
- The comment's table has no Attribution column, and its Enforcement cell states the note without the grade's id: `client-side estimate, can pass the cap`, where it read `agent-flag: client-side estimate, can pass the cap`. The grades are in the machine block as before. The job summary's table leads with Cost and Basis.
- `Unverified:` and `Verified:` read `Unchecked:` and `Checked:`. A report with no figures reads `No figure (agent_error): …`, where it read ``This report shows no figures. Reason `agent_error`: …``. A unit price reads `per million tokens`. `Run cost threshold` reads `Run cost limit`.
- The increase rules read their baseline from merged pull requests. `run_increase` and `run_increase_percent` compare a run with the median of the same agent's latest 20 runs on the pull requests merged into the base branch, read from the `costroid` check runs on each merged pull request's head. A pull request's own earlier runs no longer count. In 1.0.0-alpha.25 and 1.0.0-alpha.26 they were the baseline, so a pull request set its own baseline: costly early runs raised the median, and a later run over it concluded `unproven` instead of failing. A repository whose latest 30 merges hold fewer than 10 runs of the agent now concludes `unproven` with reason `no_baseline`.
- `costroid policy --history` no longer gives a baseline. It gives the pull request's total and the count that ends the warn-only period. `--baseline FILE` takes the merged pull requests' result objects. Where `costroid.yml` sets `max_increase_usd` or `max_increase_percent`, `--history` without `--baseline` is refused with a sentence.
- `costroid reconcile` compares a run that crosses midnight UTC as one for dollars as well as tokens. The span's first day holds the joined dollar comparison. Each later day's row carries `span` and the span's state, with `tokens` and `dollars` null. A reader of `--out` that summed a later day's dollars now meets null there. Read the span's dollars on the row of `span.from`.
- No residual names `run_spans_days` any more. The days of a span are compared together, so nothing moves out of them. `span.cause` still reads `run_spans_days`.
- Every day of a span reads `price_miss` when a price misses on any of its days. The exit code, the miss count under the table and the dollar table count a span once.
- A row whose figure is past the contract's form is no longer written. That day stops with a line naming the figure, every other day is still written, and `reconcile` exits 125.

### What you can now do

- Read what the check found without opening it: the title names the figure, its basis and the budget. `costroid report --preview` and `costroid demo` end on the same sentence.
- When several rules ran, read which one decided in the title, and each other rule's line under it.
- Read on a failed check where a reviewer's approval is described.
- See a run that went past its cap above the fold: its cap line stands under the table.
- Send Costroid Platform the fact that a pull request merged: `costroid merged`, in a job on a push to the default branch, sends one merge fact per pull request the push closed, by `integration/v0.6`, or by `integration/v0.5` to a platform that states no later version. A fact whose commit is the push's tip, sent with the job's OIDC token from a protected branch, is stored as `token_verified`, and the command names the branch. For any other fact, the command says why it reads `unverified`.
- See what would be sent first: `costroid merged --dry-run` prints each merge id and document and reaches no platform. `--json` prints the platform's status, `run_identity` and `ref` for each fact.
- Send reconciliation rows to Costroid Platform with `costroid reconcile --out FILE --export`. It sends what `--out` writes, by `integration/v0.6`, or by `integration/v0.5` to a platform that states no later version, to the platform `COSTROID_PLATFORM_URL` names, under `COSTROID_PLATFORM_TOKEN`. Bodies are cut at the limits `GET /quotas` states, a server error sends the same body again for up to 60 s, and 402, 409 `INSTALLATION_NOT_BOUND` and 429 keep the rows and warn. On GitHub Actions a job with `id-token: write` sends its run token beside `--installation-id`. The admin key never goes to the platform.
- Read `currency` on every reconciliation row: the currency of every amount in it, `USD`.
- Rely on the form of every amount: a decimal string of at most 30 places and 64 characters, never rounded to fit. Token counts are digits only, at most 20.
- When any part of the baseline cannot be read, the report leaves it out and warns `the baseline is left out`. The pull request's total still posts.
- `costroid lint-recipes` allows `id-token: write` on a job that runs `costroid merged`, which sends the job's OIDC token as each merge fact's run token.
- A new `costroid lint-recipes` rule, `merged-job`, holds a job that runs `costroid merged` to `contents: read`, `pull-requests: read` and `id-token: write` and nothing else, to a workflow that runs on `push` alone, to a job `if` that joins the default-branch test with `&&`, to no agent, checkout or fetch, and to an integration token read from one secret in the step's `env`.
- A token refused by a platform that serves `integration/v0.6` alone is reported as that refusal, not as a platform that serves no version.

## 1.0.0-alpha.26 (2026-11-21)

### What you can now do

- Price GPT-6.2 Astra and GPT-6.2 Sol at their own rows, from catalog 0.4.3, on OpenAI and GitHub Copilot. 1.0.0-alpha.25 priced them at each sheet's fallback tier. GPT-6.2 Astra now reads USD 8.00 input, USD 40.00 output and USD 0.40 cache read per million tokens up to 272,000 input tokens, and USD 16.00, USD 60.00 and USD 0.80 above. GPT-6.2 Sol reads USD 2.00, USD 10.00 and USD 0.10, then USD 4.00, USD 15.00 and USD 0.20. OpenAI's sheet also prices both at the batch, fast and Ultrafast tiers. Their Ultrafast prices double on 2027-03-01, as OpenAI's page states: GPT-6.2 Astra from USD 24.00, USD 120.00 and USD 1.20 to USD 48.00, USD 240.00 and USD 2.40 up to 272,000 input tokens.
- Price GPT-6.2 Astra for Law at its own rows, under the promotion OpenAI's page states through 2026-12-31: USD 8.00 input, USD 40.00 output and USD 0.40 cache read per million tokens up to 272,000 input tokens, and USD 16.00, USD 60.00 and USD 0.80 above. GPT-6 Astra for Law is now priced by context length: its short-context prices are unchanged, and above 272,000 input tokens it reads USD 20.00, USD 75.00 and USD 2.00.
- Price Gemini 4 Neon at its own rows, from catalog 0.4.3: USD 3.00 input, USD 15.00 output and USD 0.15 cache read per million tokens at Google's standard tier, on GitHub Copilot and on Cursor; USD 1.50, USD 7.50 and USD 0.075 at Google's batch and flex tiers; USD 5.40, USD 27.00 and USD 0.27 at its priority tier. 1.0.0-alpha.25 priced it at each sheet's fallback tier.
- Price MAI Code 2 and MAI Code 2 Flash on GitHub Copilot at their own rows: MAI Code 2 at USD 0.50 input, USD 2.50 output and USD 0.025 cache read per million tokens, and USD 1.00, USD 5.00 and USD 0.05 from 2027-05-17; MAI Code 2 Flash at USD 0.05, USD 0.25 and USD 0.005, and USD 0.10, USD 0.50 and USD 0.01 from 2027-05-17, as GitHub's page states.
- GPT-6 Rosalind is cheaper in catalog 0.4.3, as a promotion OpenAI's page states through 2026-12-31: USD 10.00 input, USD 50.00 output and USD 1.00 cache read per million tokens up to 272,000 input tokens, where catalog 0.4.2 read USD 15.00, USD 75.00 and USD 1.50. The page states no price after 2026-12-31, so from 2027-01-01 a request for GPT-6 Rosalind, GPT-6 Astra for Law or GPT-6.2 Astra for Law prices at OpenAI's fallback, USD 150.00 input, USD 600.00 output and USD 12.00 cache read, and its row says it was priced at the fallback tier.
- GitHub's page no longer lists GPT-5.6 Terra and Claude Opus 5. Catalog 0.4.3 keeps their rows as catalog 0.4.2 read them on 2026-11-14, so they price as before.
- On Cursor, the US data residency multiplier of 1.1 now applies to Gemini 3.8 Flash, Gemini 4 Argon, Gemini 4 Carbon, Gemini 4 Hydrogen and Gemini 4 Neon. Catalog 0.4.2 priced those models' US requests at their global price.
- The catalog's [diff report](https://github.com/Costroid/costroid-catalog/blob/v0.4.3/reports/0.4.3-diff.md) lists every row that 0.4.3 adds, removes or changes.
- `costroid export` sends by integration contract v0.4 to a platform that states it, and by v0.3 or v0.2 otherwise, saying which.
- On 409 `EXPORT_BATCH_RUN_BOUND`, `costroid export` says the batch is bound to the run that sent it and that only that run restates it, keeps the rows file, and exits 1. It never says to send again.
- Read Costroid's figures beside the provider's reports in [`docs/accuracy.md`](docs/accuracy.md): sixteen days of the test key, the last eight of which pass, with every token class equal to the provider's count, and every dollar figure equal to the provider's to the digits its report states.

## 1.0.0-alpha.25 (2026-11-14)

### Breaking changes

- `approval.expires_days` is read only when it is written in plain digits, such as `7`. Hex (`0x7`), octal (`0o7`, and a leading zero such as `017`), underscores (`1_0`) and a sign were read as whole numbers, and are now refused, by the approval rule and by `costroid validate`, in one sentence that names the key. `expires_days: 017` read as 15 days. With a refused value no approval counts, as with any other invalid approval setting.

### What you can now do

- Hold a run to its agent's earlier runs: `run_increase` and `run_increase_percent` compare the run with the median of the same agent's latest 20 earlier runs on the pull request, read from the `costroid` check runs on its commits. The median is the nearest-rank P50, one of the runs' costs as an exact decimal. With fewer than 10 such runs both rules still conclude `unproven` with reason `no_baseline`, as they did on every run before. A run whose figures span two currencies, or that names no agent or several, joins no baseline. [`docs/policy.md`](docs/policy.md#the-baseline) says how a run is counted.
- Give `costroid policy` the pull request's history: `--history FILE` takes the result objects of its earlier check runs, one per line, and the command reads the pull request's total, the count that ends the warn-only period and the baseline from them, as the report does. Without it, `pr_budget` and the increase rules do not run offline.
- Read each performance bar, how it is measured and its last reading in [`docs/performance.md`](docs/performance.md).
- Time the start: `make bench-start` runs `costroid --version` and `costroid policy` 30 times each, a fresh process every time, and fails when a p95 reaches 100 ms or 1 second. CI runs it on two cores on every push to `main` and every pull request.
- Hold ingest to its floor: `make bench-ingest` fails when one stream writes under 10,000 rows a second.
- Show an infrastructure estimate beside the agent's cost: `costroid ingest-run --from focus=FILE` adds a FOCUS cost file's rows, from your own estimator step, to the rows file with the basis `estimate`. The figure is read from `ListCost`, or from the one other FOCUS cost column the file holds; every row needs a currency and a charge period, and the file's tags are dropped. The comment states the rows under the agent's figure, one line per currency and period, such as ``Infrastructure, estimated: EUR 25.488 for 2026-12, from `infrastructure`.``, folds them into a table of resource, service, period and amount, and says the agent figure and the estimate are not added together. [`docs/infrastructure.md`](docs/infrastructure.md) lists the columns and the refusals.
- Give the action's `run` or `read` step `infrastructure-file`, with `infrastructure-source` and `infrastructure-optional`, and the estimate rides to the report job with the agent's rows. [`recipes/github-claude-code-action-infrastructure.yml`](recipes/github-claude-code-action-infrastructure.yml) runs an estimator before `claude-code-action`.
- With `--optional`, or `infrastructure-optional: "true"`, a run whose estimator wrote no file, as on a fork's pull request with no secret, does not fail: the comment reads `Infrastructure estimate: not available`, with the reason.
- Send an estimate row to a ledger: `costroid serve` stores it as its sender states it, shows it in the per-pull-request view as its own total under the label Estimate, and keeps it out of every budget and verdict. It refused such a row before.
- Send a day's rows to Vantage or to Datadog's Custom Costs once a day: [`recipes/github-vantage-upload.yml`](recipes/github-vantage-upload.yml) and [`recipes/github-datadog-upload.yml`](recipes/github-datadog-upload.yml) read the `costroid-rows` artifacts the repository's runs kept on the UTC day before, leave out a fork's, write the platform's file with `costroid export`, and upload it with your own token, which reaches `curl` on standard input alone. Datadog counts a file sent twice twice, so send each day once. [`docs/export.md`](docs/export.md#send-the-days-file) quotes each platform's API page and says what a second send of a day does.
- Read the estimate from the machine block: the check run's result object states each infrastructure figure in `estimates`, apart from the agent's `figures`, with its source, currency, charge period, basis, rows and amount, and an estimate that was not available with its reason. Such an object reads `costroid.result/0.10`, [`result/v0.10`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.10). A report with no estimate writes the same `costroid.result/0.9` object as before. `costroid result`, `costroid approve` and the pull request's total read both; a release before this one reads no `0.10` object.
- The GitLab template keeps `costroid-rows.infrastructure.json` in the agent jobs' artifacts, so the report can say that an estimate was not available.
- Price Gemini 4 Hydrogen at its own rows, from catalog 0.4.2. 1.0.0-alpha.24 priced it at each sheet's fallback tier: Google's USD 7.20 input, USD 36.00 output and USD 0.72 cache read per million tokens, GitHub Copilot's USD 20.00, USD 75.00 and USD 2.00, and Cursor's USD 30, USD 150 and USD 3. It now reads USD 1.50 input, USD 7.50 output and USD 0.075 cache read at Google's standard tier, on GitHub Copilot and on Cursor; USD 0.75, USD 3.75 and USD 0.0375 at Google's batch, flex and Contributor tiers; and USD 2.70, USD 13.50 and USD 0.135 at Google's priority tier.
- Google's Contributor tier ends in catalog 0.4.2 for Gemini 3.8 Flash, Gemini 3.5 Flash-Lite and Gemini 3.1 Pro Preview, because Google's pricing page no longer lists that tier for them, and with it the Contributor prices Gemini 2.5 Pro and Gemini 2.5 Flash were to take from 2026-12-01. A request at that tier for those models now prices at Google's fallback, USD 7.20 input, USD 36.00 output and USD 0.72 cache read per million tokens, and its row says it was priced at the fallback tier. Catalog 0.4.1 priced Gemini 3.8 Flash there at USD 0.375, USD 1.875 and USD 0.0375. Gemini 4 Argon and Gemini 4 Hydrogen keep their Contributor prices. The catalog's [diff report](https://github.com/Costroid/costroid-catalog/blob/v0.4.2/reports/0.4.2-diff.md) lists the 30 rows that end.

### Fixes

- `costroid validate` refuses a `policy.models` entry that YAML reads as anything but a string, such as an unquoted `2026-11-14`, which is a date, or `!x codex`, which carries a tag, in the policy's own sentence. It passed such a list, and the report then refused it and read no rule. An alias under `policy` or `approval`, such as `run_budget_usd: *shared`, now reads as the value `&shared` marks, as `validate` read it. The policy and the approval rule refused it. A YAML merge key, `<<`, is a key of that name to `validate`, as the policy, the approval rule and the comment read it, so `validate` names it as a problem; it merged the mapping the key named.
- An estimate row never raises or satisfies an agent's budget: the policy reads an agent's rows alone, in the report and in the ledger.
- `costroid lint-recipes` and `costroid lint` name, under `infrastructure-file`, an estimate input of the action that does nothing or fails its step.
- OpenCode runs read the grade `wrapper-watchdog` again, on a recorded stop: under a USD 0.001 cap, OpenCode 1.19.4 made one step at USD 0.001438275, and the wrapper stopped it before a second step. The wrapper stops OpenCode between steps, so one step can pass the cap; that run passed it by USD 0.000438275, and each row's note says so. A run that calls OpenCode's `task` tool still reads `none`.
- The first link under the comment and the GitLab note reads `Costroid Platform (not open yet)`. It read `Your account on costroid.com`, and no account opens there yet. Where it leads is unchanged.
- `costroid app create` sends the browser the page that says GitHub created the App before it stops listening on the local address. It stopped at once, so the page could be cut short, and a browser that asked again was refused.
- `costroid init github` prints `git push --set-upstream origin try-costroid` before `gh pr create --fill`, as `init gitlab` prints it.
- `costroid policy` names the `costroid.yml` it read: ``No rule applied: `costroid.yml` in this directory sets no budget and no threshold.``, or the path `--config` gives. It said `on the base branch`, which only the report reads. `costroid report --preview` already said `in this directory`.
- A run outside CI whose rows name no billing account prints one `costroid: note:` line that names `--billing-account`, where it printed a warning. In GitHub Actions and GitLab CI the line is still a warning.
- `costroid mcp --help` says `pull_result` reads the repository the git remote names when neither `--repo` nor `GITHUB_REPOSITORY` names one, as `costroid result` does. [`docs/serve.md`](docs/serve.md#prices) says how the ledger reads an estimate row's `ListCost` and a `SkuPriceId` it cannot use, and that a stated spend is at most 64 characters.

## 1.0.0-alpha.24 (2026-11-12)

### Breaking changes

- A rows entry coarser than one request, whose context tier nothing settles, is priced at the highest tier its input could reach, and its rows say the figure may read high. It was priced at the lowest tier with a note that it may read low. Such figures move up. A Claude Haiku 5.5 run of 143642 input tokens over 8 requests, with no `costUSD` from Claude Code, reads USD 0.044186675 where it read USD 0.008837335. A Codex turn of 272001 input tokens and 1000 output tokens on `gpt-5.6-sol` takes the prices above 272000 tokens. An entry that states no whole input is bounded by its own input tokens. Claude Code's own figure still picks the lower tier when it matches it.
- A model or tier a sheet does not name, priced in a region with a data residency multiplier, takes the multiplier on the fallback price. Such figures move up: an unnamed model's output reads USD 660 per million tokens on OpenAI `regional`, where it read USD 600, and USD 88 on Anthropic `us`, where it read USD 75, so the fallback stays at or above every regional price. A model the sheet prices and a multiplier leaves out keeps its global price.
- A price a residency multiplier raised names its region in `SkuPriceId`, in place of `global`, as in `anthropic:claude-opus-5-5:us:fast:all:output`. The id of a global row stood beside a multiplied price before. Fallback ids keep their shape.
- An amount in `costroid.yml` is read only when it is written as a plain decimal. Hex (`0x10`), octal (`0o17`, and a leading zero such as `017`), underscores (`1_000`) and a leading `+` were read as whole numbers, and are now refused, in the policy, in `costroid validate` and in the schema where JSON can tell. A budget of `017` read as USD 15. A refused amount leaves the policy unread, as before.
- The Helm chart and the Compose file run the release the recipes pin by default, no longer 1.0.0-alpha.1. Each release moves that default. To stay on another release, set `image.tag` in the chart or `COSTROID_IMAGE` for Compose.

### Security

- A holder of an ingest token could stall a self-hosted `costroid serve` with one long number: a decimal with tens of thousands of trailing zeros took seconds of CPU for each value, and a row could carry one. `costroid serve` now refuses an `x_CostroidOvershootBound` or a stated spend longer than 64 characters before reading it as a number. A self-hosted `serve` should move to this release.
- A decimal literal is at most 64 characters, and its trailing zeros are cut in time linear in its length. A figure read from a JSON number is refused when its plain form is longer than that.

### What you can now do

- Read where a run stands against its budget in the verdict line: `Run budget: unverified rows cannot satisfy a budget. The run cost USD 0.0391529 of the USD 5 budget.` When the check is neutral only because the agent's own job wrote the rows, the line says so, states what a run over budget concludes, and links [`docs/policy.md`](docs/policy.md), which says what lets a budget pass. With no rule set, it names `policy.run_budget_usd`.
- See the day a catalog's prices were read beside its version: the comment and `costroid version` print `catalog 0.4.1, prices read 2026-11-12`, the date the release's sheets state, and the oldest one when they state several.
- Start with two commands that need no key and spend nothing: the README leads with `costroid demo` and `costroid lint`, then names the two recipes to paste with no install. [`docs/README.md`](docs/README.md) lists every page by task.
- Trace a price to its source: [`docs/catalog.md`](docs/catalog.md) says where the catalog is published, how each price names its page and the day it was read, when a figure takes the fallback tier, and which catalog a binary carries.
- Run Copilot CLI on a Gemini model: a request Copilot serves on `gemini-*` is priced at Google's sheet, in `costroid run` and in gh-aw's usage files. Google's sheet prices no cache write, so a cache write on a Gemini model counts as uncached input, and the row says so.
- Write an amount unquoted: `run_budget_usd: 2.50` is read as the decimal 2.50, from its text, never through a float. It was refused, which left every rule unread and the check `neutral`. The schema takes a number for each amount.
- Read what changed on each release's page: its notes open with that version's section of this changelog, above the install text and the image digest.
- Pin the Marketplace listing, `Costroid/costroid-action`, to its own commit: the listing's release notes name the commit of its tag and show a job that calls it, and its README gives the `git ls-remote` line that prints it. The listing carries a `SECURITY.md` that sends reports to this repository's private vulnerability reporting.
- Add Costroid to an `openai/codex-action` workflow whose step sets no `codex-home`, such as one that sets only `openai-api-key` and `prompt`. `costroid init github --existing` gives the step what [`recipes/github-codex-action.yml`](recipes/github-codex-action.yml) has: a step that makes the directory for the job under `runner.temp`, and the `codex-home` input. A `codex-home` the `read` step cannot read is still refused, with what to do.
- Run `costroid doctor` on a GitLab project. It checks the template that installs Costroid, `.gitlab/costroid.yml` or a local file `.gitlab-ci.yml` includes, against the rules of `costroid lint-recipes`, and the release and commit it pins. It runs no `gh` there and never names `init github`.
- Run `costroid result`, and the plugin's `/costroid:result`, in a clone with no `GITHUB_REPOSITORY`: the repository is the one the git remote `origin`, or the only remote, names on GitHub, and `result` says which it read.
- Load per-pull-request rows into Harness, IBM Cloudability or Ternary: `costroid export --format harness` writes the FOCUS 1.1 CSV Harness's console takes, one file per billing period; `--format cloudability` writes a FOCUS 1.1 drop, a gzip CSV and its `costroid-Manifest.json`, for the bucket `--root-dir` names; `--format ternary` writes one FOCUS 1.2 CSV per UTC day. Each keeps every amount and currency as the row states it, and the repository, pull request, run and basis in `Tags`. [`docs/export.md`](docs/export.md#files-for-another-tool) quotes each tool's page.
- Write FOCUS 1.5's candidate columns: `costroid export --format focus-1.5-cr` fills `SkuPriceDetails` with the model and each class's `TokenDirection` and `TokenCacheAction`, keeps a cache write's lifetime in `x_CacheWriteLifetime`, fills `CredentialId` from a stated credential, and writes the schema metadata that declares `1.5-cr`. A `SubAccountId` that reads like a key refuses the file. Ratification may change the candidate, and the format is then named `focus-1.5`.
- Bring rows to Microsoft FinOps hubs: Costroid writes no Parquet, and [`docs/export.md`](docs/export.md#microsoft-finops-hubs) shows the folder the hubs page names and a DuckDB command that converts the `ternary` files.
- Price Claude Fable 5.2, Claude Mythos 5.2 and Gemini 4 Carbon at their own rows, from catalog 0.4.1. 1.0.0-alpha.23 priced them at the fallback tier. Fable 5.2 and Mythos 5.2 read USD 15 input and USD 75 output per million tokens there, about 1.9 times their standard USD 8 and USD 40, and below their fast-mode USD 16 and USD 80. They now read USD 8 input, USD 40 output, USD 10 and USD 16 for 5-minute and 1-hour cache writes and USD 0.20 for cache reads, and USD 16 and USD 80 in fast mode. Gemini 4 Carbon read Google's fallback of USD 7.20 input and USD 36.00 output. At the standard tier it now reads USD 2.00 input, USD 10.00 output and USD 0.10 cache read through 2026-11-30, and USD 4.00, USD 20.00 and USD 0.20 from 2026-12-01.
- The Anthropic fallback is USD 16 input, USD 80 output, USD 20 for a 5-minute cache write and USD 32 for a 1-hour cache write per million tokens, set by Claude Fable 5.2's fast-mode prices. It was USD 15, USD 75, USD 18.75 and USD 30. A model or tier the Anthropic sheet does not name now prices at these figures.
- Promotional prices in catalog 0.4.1 that end with no later price, and the day the sheet's fallback prices the model from: OpenAI's `gpt-5.6-sol` on 2026-12-01 and `gpt-6-astra-law` on 2027-01-01, GitHub Copilot's `gemini-4-argon` on 2026-12-01 and `gemini-3.8-flash` on 2027-01-01, and Cursor's `gpt-5.6-sol` on 2026-11-22. Cursor's end date is new; catalog 0.3.0 held that price with no end.

### Fixes

- The comment's first line names the cap that held the run, `Cap: USD 5 (agent-flag: ...)`, and over the cap says by how much. A run nothing held reads `No cap held it.`, and its table cell `none: no cap held the run`, so a cap is never called a budget.
- `Unverified: the agent's job wrote these figures.` is printed from the verdict's trust, the one the machine block's `policy.trust` states. Rows a ledger checked against the job's OIDC token read `Verified: a ledger checked the rows the verdict read against the job's OIDC token.`
- Each thing is said once above the fold: the first line, the verdict line, the table and the run line. The cap against the cost, the policy's limits and where they are set, and the agents, models, rows and catalog sit in one folded block. Warnings, failure reasons, agent errors, withheld-amounts notices, reconciliations and an agent's own figure stay above it. The check run's summary and the GitLab note carry the same text. The machine block is unchanged.
- The docs no longer say that OpenCode, the SDK recipes or `init --pr` need a later release: each runs on the release the recipes pin. A docs test fails on such a sentence.
- The docs name one row contract, on [`docs/export.md`](docs/export.md#the-row-contract): `focus-row/v0.5` with `tags/v0.4` by integration contract v0.3, and `focus-row/v0.3` with `tags/v0.2` by v0.2. A docs test reads both from the code.
- [`docs/existing-workflow.md`](docs/existing-workflow.md) shows the workflow `init --existing` writes, cap lines included, and no longer contradicts itself on where the cap goes.
- The `costroid.yml` that `init` writes leaves out `policy.monthly_budget_usd`, which no check reads yet, and names the schema at the release it pins in place of `main`.
- The troubleshooting page lists every line of `costroid-install.sh`, and `GITHUB_TOKEN is not set`, `gh repo view failed` and `run needs --budget-usd`.
- OpenCode runs read the grade `none`. The wrapper still stops the run at the cap between steps, but no recorded run has proven that stop, and a grade is claimed only on a recorded stop. Each row's note says so.
- A Copilot CLI request on a model no sheet prices wrote no row, and the run kept `wrapper-watchdog` though the watch could not count it. The run now reads `none`, and the grade's note and the warning name the model, where the warning said the provider `"copilot"` had no sheet.
- One map names the provider whose sheet prices a model, from the start of its name, and Copilot CLI, gh-aw and `costroid serve`'s telemetry reader share it. Telemetry no longer refuses `o3`, and Copilot CLI no longer drops `codex-*`.
- `costroid serve` reads a GenAI span whose cache counts pass its `gen_ai.usage.input_tokens` as one from a sender that leaves the cache out of its input, and notes the reading on each of the request's rows. It refused such a span before.
- `costroid reconcile` proves the price of a row written by 1.0.0-alpha.23 or earlier in a data residency region, on a model with several context tiers. Such a row carries the global price id beside the regional price, and it read "not proven" once regional ids named their region. A global id now names the same tier's id in the row's own region, and only that.
- `costroid serve` prices a row whose `SkuPriceId` states no context tier at the highest tier its input could reach, and the row says it may read high: the sheet's top tier, or its fallback when the top tier has an upper bound. It took the lowest tier. A tier bounded on both sides, such as `over-256000-to-500000` on the Cursor sheet, now prices as stated; it also took the lowest tier.
- A release waits for `ci`: a tag on a commit with no successful `ci` run on a push to `main` publishes nothing, and neither does a version with no section in this changelog.
- The image is pushed by its digest, signed and attested, and only then tagged with its version, so a failed signature leaves no version tag on ghcr.io.
- The image's binary records the commit it was built from, as the release binaries do, so `costroid init` run from the image pins that commit without reading the tag from github.com.
- `costroid doctor` tells a repository that is not on GitHub yet, which `gh` answers with a 404, from a missing sign-in. One line says to push the repository. Only a missing or refused sign-in says `run gh auth login`. Outside a git repository, doctor says so in a `fail` line, checks this machine alone and exits 1.
- `costroid run` refuses a command no adapter reads before it creates a file. It used to leave an empty rows file and a result object with the reason `empty_rows_file`, so the report said the agent printed no usage. The report now finds no rows file, which is what happened.
- `costroid result` with no `GITHUB_TOKEN` prints the line that sets one, `export GITHUB_TOKEN="$(gh auth token)"`. It never runs `gh` itself.
- `costroid --help` lists `demo`, `lint`, `init` and `doctor` first, in the order a first reader meets them, and no longer under other commands.

## 1.0.0-alpha.23 (2026-11-11)

### What you can now do

- The comment says when a Claude Code run signed in on a Claude subscription. Beside the figure of a run whose `apiKeySource` is `none`, that holds a `rate_limit_event`, and that no gateway bills, it prints `subscription: list-equivalent, no provider report to reconcile`. The figure, its basis and every total are unchanged. `none` alone never marks a run, so a subscription run without the event stays unmarked. The rule rests on a recorded `claude-code-action` run on a subscription's token ([`docs/adapters.md`](docs/adapters.md)).

## 1.0.0-alpha.22 (2026-11-11)

### Security

- Built with Go 1.27.4, which fixes GO-2026-6859: an HTTP/1 server could crash on a header race in `net/http`'s `MaxBytesReader`. `costroid serve` is an HTTP server and its webhook route reads bodies that way, so a self-hosted `serve` should move to this release. The binary, the container image and every release file are built with it.
- `golang.org/x/crypto` is v0.58.0. GO-2026-5932, in its OpenPGP package, never reached Costroid's code; the bump leaves no known vulnerability in the module graph.

## 1.0.0-alpha.21 (2026-11-11)

### What you can now do

- Group an agent's own telemetry by pull request without a vendor exporter: the `claude-code-action` and `codex-action` recipes set `OTEL_RESOURCE_ATTRIBUTES` on the agent step with `vcs.change.id`, `vcs.ref.head.revision`, `vcs.ref.base.revision`, `vcs.repository.url.full`, `cicd.pipeline.run.id` and `cicd.pipeline.task.run.id`, the values `costroid run` already gives the agents it starts. `costroid lint-recipes` rejects an agent step outside `costroid run` that lacks one; `costroid lint` notes it.
- `costroid export` sends by integration contract v0.3, rows `focus-row/v0.5` and tags `tags/v0.4`, to a platform that states it, and by v0.2 otherwise, saying which. Outside GitHub Actions, a token that may not read the platform's contract keeps sending by v0.2, with one warning. The contract is published in [Costroid/costroid-schemas](https://github.com/Costroid/costroid-schemas).

## 1.0.0-alpha.20 (2026-11-10)

### What you can now do

- Know whether a run's repository is public: rows from `costroid run` and `ingest-run` carry `costroid/repo_visibility`, `public`, `private` or `internal`, read from the GitHub event's `repository.visibility` (else `repository.private`) or GitLab's `CI_PROJECT_VISIBILITY`. No network call is made for it, and when the CI system does not say, the tag is left out. `costroid serve` stores it. The row contracts `tags/v0.4` and `focus-row/v0.5` are published in [Costroid/costroid-schemas](https://github.com/Costroid/costroid-schemas).
- `costroid lint` knows Copilot CLI and OpenCode by their command: a `costroid run -- copilot -p ...` or `costroid run -- opencode run ...` step with no `--agent` is checked as that agent, with the same rule `costroid run` uses to pick it.

## 1.0.0-alpha.19 (2026-11-09)

### Breaking changes

- The result object is `costroid.result/0.9`. `agent_stated` also takes OpenCode's own cost in USD and Copilot CLI's credits in nano-AIU, each from its own source. `costroid approve` and the readers still take 0.5 to 0.8.

### What you can now do

- See an agent's own figure beside Costroid's: the comment states OpenCode's cost for the run "by its own prices, which Costroid never adds to its own figures", and Copilot CLI's credits, "which Costroid never converts to dollars".
- `costroid run --agent copilot` names Copilot CLI, as `--agent opencode` names OpenCode. `costroid lint` checks a workflow that runs `costroid run --agent copilot` for Copilot CLI's provider variables and its tool rules.
- Register a GitHub App whose private key never touches a disk: `costroid app manifest` prints the App's minimum permissions, and `costroid app create` runs GitHub's manifest flow and imports the key GitHub returns straight into an AWS KMS key, writing no copy. With `COSTROID_GITHUB_APP_ID` and `COSTROID_GITHUB_APP_KMS_KEY` set, `costroid serve` signs the App's tokens through that key, and the approve button on a check posts. [`docs/github-app.md`](docs/github-app.md) has the steps.

### Fixes

- An unknown agent's error names every agent `costroid run` takes.

## 1.0.0-alpha.18 (2026-11-09)

### What you can now do

- Run OpenCode under a budget: `costroid run --agent opencode -- opencode run ...` reads each step OpenCode prints, prices it and stops the run at the cap. Costroid adds `--title` when the command has none, so OpenCode sends no title request of its own that no row would count, and reads the agent's version. Rows read `measured` on a provider key with no OpenCode sign-in for that provider. OpenCode's own cost for the run is stated beside Costroid's figure and never replaces it. A `task` subagent spends in a session of its own, which the stream does not show, so a run that calls it is graded `none` and says so. `recipes/github-opencode.yml` runs it in a pull request.
- Run Copilot CLI with your own model provider under a budget: `costroid run -- copilot -p ...` names a new session, reads its session file as each request lands and stops the run at the cap. Each model's rows must add up to Copilot CLI's own totals for the session, or the run is refused with the model and the field. Copilot's own credits are stated as it writes them, never converted to dollars. Rows read `measured` on your own provider key; a request Copilot served on its own model routing is priced at the provider's list rate and reads `list_equivalent`. Only a run on your own key has been recorded.

## 1.0.0-alpha.17 (2026-11-09)

### What you can now do

- Receive a GitHub App's webhook in `costroid serve`: set `COSTROID_GITHUB_WEBHOOK_SECRET` and `POST /webhooks/github` checks each delivery's signature before it reads the body, refuses a delivery it has already taken (for 72 hours, GitHub's redelivery window, across instances and restarts), and keeps the App's installations and their repositories. The migration `0008` adds three tables that hold ids and names, never a token. The approve button on a check re-concludes it as `costroid approve` does; it posts only once the App's key is configured. [`docs/serve.md`](docs/serve.md#the-github-apps-webhook) has the details.
- `costroid doctor` lists the secrets of the environment a job names, so a key stored as an environment secret reads as found.
- The GitLab template ran end to end on a self-managed GitLab CE 19.5.1 with GitLab Runner 19.5.1: over budget the merge is refused, a second push edits the one note, under budget the merge goes through. It has not run on gitlab.com. `go test -tags gitlab ./e2e/gitlab` runs it again. [`docs/gitlab.md`](docs/gitlab.md) says what it proved.

### Fixes

- With a LiteLLM gateway, `costroid run` and `costroid gateway close` read the key's spend only after it settles. LiteLLM writes spend every 10 to 15 seconds, and the run stopped waiting after 12, so it could warn that the gateway counted USD 0 when the rows did not, and close could attest that USD 0. A figure settles when it changes and then holds, or holds for 30 seconds; one that never settles carries a warning.
- On GitLab, the report says it commented on a merge request.

## 1.0.0-alpha.16 (2026-11-08)

### What you can now do

- Label a run's rows: `costroid run` and `ingest-run` take `--tag work_item=ENG-142`, `--tag arm=b` and `--tag team=platform`, written to `Tags` as `costroid/<key>`. Any other key, a value outside the allowlist or a value shaped like a secret exits 125. `costroid serve` stores rows carrying the three tags. [`docs/tags.md`](docs/tags.md) has the rules.
- Merge Costroid's rows with your provider's own FOCUS data without counting a run twice: `--focus-profile strict` writes `BilledCost` and `EffectiveCost` as 0 and carries the figure in `x_CostroidMeasuredCost`. The default rows are unchanged; send those to Costroid Platform. [`docs/focus-profile.md`](docs/focus-profile.md) says why.
- Send Gemini CLI's telemetry to `costroid serve`: its `gemini_cli.api_response` logs are priced, with cached tokens as cache reads, thinking tokens as output and tool results as input. A request whose counts do not add up to Gemini's own total carries a note that its figure may read low or high. This dialect is built from Gemini CLI's source at v0.67.0, not from a recorded run.
- The row contracts `tags/v0.3` and `focus-row/v0.4` are published in [Costroid/costroid-schemas](https://github.com/Costroid/costroid-schemas).

### Fixes

- `costroid reconcile` and the accuracy page print one percentage: a provider figure of zero reads `n/a`, and a negative one keeps its sign.

## 1.0.0-alpha.15 (2026-11-08)

### Breaking changes

- The result object is `costroid.result/0.8`. It adds `recorded`: the CI run and the day of a recorded run whose figures a report shows in place of the pull request's own, and null otherwise. `costroid approve` and the readers still take 0.5 to 0.7.
- `costroid report --preview` refuses a `--rows` path that holds no file, with exit 125, instead of printing a comment with no figures.
- `costroid demo` prints plain text for a terminal. `--markdown` prints the comment as before.
- The pull request comment's account link goes to https://costroid.com/account/ when the report names no installation and no platform.

### What you can now do

- Show a recorded run on a pull request that spends nothing: `costroid report --recorded RUN_ID,DATE` opens the check, the comment and the job summary with one line that says the figures are that run's, with its date, not the pull request's. A recorded report is left out of the pull request's total.
- Send a rows file to an OpenTelemetry Collector or a tracing backend: `costroid emit-otlp --rows FILE` sends one span per model request over OTLP/HTTP, with the GenAI attributes and the request's exact cost. [`docs/otlp.md`](docs/otlp.md) lists every attribute.
- Read a gh-aw run's cap: `ingest-run --from gh-aw=DIR` also reads `info/aw_info.json` beside `DIR`, so the comment's Enforcement cell names the AI credit cap gh-aw checks. gh-aw's firewall checks it before each request, so a run can end past it; when gh-aw's stated credits pass the cap, the cell states by how much, in AI credits. `recipes/github-gh-aw-follow-up.yml` downloads both artifacts. The reader admits every file gh-aw v1.0.1 to v1.2.1 writes to its `usage` artifact.
- `costroid demo --state neutral|capped|failure|skipped` shows each kind of comment.
- `costroid run` without `--out` writes `costroid-rows.jsonl` in the working directory, the name the action uses, and says so before the agent starts.

### Fixes

- `costroid reconcile` judges a run that crosses 00:00 UTC by token class across its days.
- A preview states its own sentences in the comment, instead of rewriting the comment's.
- `costroid serve` reads `costroid.cost.basis` from OTLP spans.
- A per-run entry's context tier is chosen where its rows are priced, and a coarse row whose tier is unknown says its figure may read low.
- A command's help prints on stdout when `-h` follows other flags.

## 1.0.0-alpha.14 (2026-11-08)

### Breaking changes

- `costroid reconcile` stops before any request when the rows name a gateway run key and no `--upstream-credential SOURCE=ID` says which provider key the gateway sends with. Give the flag once per source.

### What you can now do

- Install in one step: the release carries `costroid-install.sh`, which checks the release's signature with cosign and the binary against `SHA256SUMS` before it installs.
- `go install github.com/Costroid/costroid/cmd/costroid@<release>` prints its release, and `init` pins the commit that release's tag names.
- Reconcile a service account under Workload Identity Federation by its actor, and a gateway's rows under the provider key the gateway sends with. A run that crosses 00:00 UTC is compared across its days and named as the cause, never as a miss.

### Fixes

- A run whose rows fell to per-model grain could read up to five times its bill. A per-model sum of input tokens took the long-context tier: one `claude-code-action` run on `claude-haiku-5-5` read USD 0.044186675 against Claude Code's own USD 0.008837335. A sum of several requests now never selects a long-context tier; Claude Code's own per-model cost decides it, and where nothing decides, the rows take the standard tier and say the figure may read low.
- Session files that hold every conversation request now stand when the result also counts Claude Code's one request outside the conversation; that request becomes an entry of its own, and each request keeps its own tier.
- A Codex turn whose summed input passes a context boundary takes the standard tier with that note, instead of the tier above.

## 1.0.0-alpha.13 (2026-11-08)

### Breaking changes

- The result object is `costroid.result/0.7`. It adds `agent_stated`, an agent's own figure in its own unit, and the run reasons `unmeasured_spend` and `no_run_rows`. `costroid approve` and the readers still take 0.5 and 0.6, and refuse an older object that carries a value only a newer version defines.
- The report states the cap the run recorded, from the run's result object. The report step needs no budget input; `--budget-usd` is read only when no result object exists, and a figure that disagrees with the object is ignored with a warning. Copy the recipes again.
- Runs price with catalog 0.3.0. Its fallback for a model the sheet does not name is the highest price of each token class across every row, so an unknown OpenAI model's output is priced at USD 600 per million tokens, labelled as the fallback. Gemini 2.5 Pro and 2.5 Flash bill at their successors' rates from 2026-12-01, as Google states.
- A gateway run gives Claude Code a settings file of its own, so a repository's `.claude/settings.json` cannot send requests around the gateway or choose the key through `apiKeyHelper`.
- `costroid connect` binds a GitLab namespace only on gitlab.com.
- `costroid lint-recipes` flags a workflow that states two different caps, and checks the plugin marketplace.

### What you can now do

- Read a GitHub Agentic Workflows run: `ingest-run --from gh-aw` reads its `usage` artifact, `follow-up --ingested` posts the check, and `recipes/github-gh-aw-follow-up.yml` wires both. gh-aw's AI credits appear on a line of their own, never added to a dollar figure.
- Ask Costroid from an agent: `costroid mcp` serves four read-only tools over stdio, and `costroid result --pr N` prints the newest check's result object.
- Install the Claude Code plugin from this repository: `/plugin marketplace add Costroid/costroid`, then `/plugin install costroid@costroid`.
- Run the Claude Agent SDK or the Codex SDK under a budget: `costroid run --agent claude-code-sdk|codex-sdk -- <program>`, with `recipes/github-claude-agent-sdk.yml` and `recipes/github-codex-sdk.yml`. `--agent` also places Costroid's flags after an `npx`, `bunx` or `node` package.
- Go from nothing to an open pull request: `costroid init github --pr` sets the key secret, commits, pushes, opens the pull request and prints the comment's URL, naming each command before it runs. `--skills` writes an agent skill; `--platform-url` also writes the connect workflow; `--existing` takes `--budget-usd`.
- Write the rows for another tool: `costroid export --format focus-csv`, `vantage` or `datadog`. No amount is converted or summed across currencies.
- `costroid doctor` sends a `claude-code-action` repository to `init --existing`, names a missing remote, reads aliased triggers, and checks the platform token's scopes and the owner's binding.
- The image and the release carry `NOTICE` and `LICENSE`, and `NOTICE` names every module the binary includes.
- `costroid init github --agent claude-agent-sdk` and `--agent codex-sdk` write the SDK recipes, and `costroid lint` checks an SDK job as an agent job, egress included.
- Every help page opens with `Usage:`, names every flag and ends with its exit codes. `costroid` with no command prints usage and exits 2.
- CI verifies the embedded catalog's signature with cosign against the catalog's release workflow, and checks every sheet against the signed sums.

### Fixes

- A request reported in two OTLP batches is stored as one write row.
- Every lint finding stays on one line, whatever the value it quotes.
- `costroid connect` retries once when the platform's key set is unavailable, after its `Retry-After`.
- An empty budget from an environment expression reads as no budget, never as zero.
- The SDK agent reads a session line written in the run's first millisecond.
- `gateway close`'s help gave the wrong default for `--retry-after`; it is 0.

## 1.0.0-alpha.12 (2026-11-08)

### Breaking changes

- The GitHub recipes run `step-security/harden-runner` on the agent's job in block mode, with its telemetry off. The job reaches only the model provider, GitHub and the hosts the install needs. Copy the recipes again. The LiteLLM recipe needs the repository variable `COSTROID_GATEWAY_HOST`.
- The `codex` recipe reads the secret `OPENAI_API_KEY`, which the action gives Codex as `CODEX_API_KEY`.
- `costroid init` writes its files at the repository's root, from any directory inside it. Outside a repository it refuses with exit 2.
- `costroid reconcile` exits 1 on a price that misses the catalog, as it does on a token miss.
- A gateway run refuses an agent command that routes around the gateway: Codex's `--oss`, `--local-provider` and its own provider or base URL, and Claude Code's `--settings` naming a base URL, a token or a cloud provider.
- With no account named, the comment's account link opens [docs.costroid.com/account](https://docs.costroid.com/account). On GitLab the link names `gitlab-namespace:<id>` on gitlab.com and no id on a self-managed instance.

### What you can now do

- Hold `claude-code-action` to a cap: pass `--max-budget-usd` in `claude_args` and the same figure to the `read` stage as `budget-usd`, with the new `claude-args` input. The grade then reads `agent-flag`, and `none` with the reason when the two differ. `costroid lint` notes an action step without the flag.
- Run Codex through a LiteLLM gateway on a key made for the run. Codex takes the gateway's address and provider on its command line, which override its own configuration, and its rows read `measured`. Claude Code's gateway rows read `measured` too.
- Watch a run while it works: `costroid run` writes `$COSTROID_STATUS_FILE`, by default `$RUNNER_TEMP/costroid-status.json`, after each priced request. It holds spend per basis, the cap, the grade and counts, never content. Its schema is `costroid.status/0.1`.
- Fail a GitLab merge request's pipeline on its verdict: set `COSTROID_GATE`, and the report job exits 1 on `failure` and 3, a warning, on `neutral`. [`docs/gitlab.md`](docs/gitlab.md) has the template.
- Send the rows to Costroid Platform from the recipes, bind the repository's owner with `costroid connect` and the new `recipes/github-connect.yml`, and read each batch's verdict from `costroid export`.
- Post the agent's own answer as a second comment, opt-in with `post-review: "true"`. The comment shows it as plain text and says Costroid did not write or check it.
- Prove each price from the provider's own figures: `costroid reconcile` reads Anthropic's cost report by model and token type and OpenAI's by line item, and compares each class's dollars within 1%.
- Sign in with a Claude subscription: `costroid init github --agent claude-code-action --auth subscription`.
- Verify a release's build provenance with `gh attestation verify`, on each release file and on the image.

### Fixes

- A per-run row prices Claude Code's input at the context tier of the model's whole input, carries fast mode and a region seen on any message, and composes fast mode's cache prices from the fast input price.
- The follow-up names its own check run in its result object.
- `costroid approve` re-concludes a check that an earlier release wrote as `costroid.result/0.5`.

## 1.0.0-alpha.11 (2026-11-07)

### Breaking changes

- A rows artifact that holds anything besides the rows and the run object now fails the `costroid` check with the run reason `artifact_refused`, naming the entries it refused. It used to skip the report, so no check posted. An approval does not turn it neutral.
- `costroid report` skips an `--installation-id` in neither form `github:<id>` nor a bare number with a warning, and posts without the account link.
- `costroid lint-recipes` refuses `id-token: write` on a gateway job that names no environment, `environment: ""` included.

### What you can now do

- Check a repository's setup with `costroid doctor`: each problem on one line, with its fix. A secret the repository's own list lacks is a warning, because an organization or environment secret does not show there.
- Pass a budget on `costroid serve` only on spend the gateway measured: `costroid gateway close` attests the key's spend, and a budget concludes `success` only on that figure or a reconciled provider report, never on the agent's own counts.
- End the warn-only period at the twentieth pull request with a measured cost, counted from the earlier `costroid` checks.
- Read an empty `costroid.yml`, a file that is only `---`, `~` or `null`, or a section with no value as the defaults, in `validate` and every reader alike.
- Read `openai/codex-action` rows as `measured`: that action takes only an API key.
- See which bases a pull request's budget adds together, on the comment's line.

### Fixes

- The Anthropic usage reader refuses a negative token count, as the OpenAI reader does.
- `costroid validate` refuses `approval.expires_days` written as a float.
- `costroid lint-recipes` reports an agent it does not know instead of stopping.
- A data race between the agent's stderr and the run's own warnings, seen under `go test -race`.

## 1.0.0-alpha.10 (2026-11-07)

### Breaking changes

- The result object is `costroid.result/0.6`. It adds `rows_sha256` and `rows_file_sha256`, which name the rows a report was built from, a `lifetime` object with the pull request's total, the policy's new rule names, and the run reason `artifact_refused`.
- `costroid validate` refuses an amount written as a float, such as `5.0`, as the policy does. Write `5` or `"5.00"`.
- The GitLab template runs `costroid:report` and `costroid:ingest` in the `.post` stage, follows the agent's label rule, and pins `COSTROID_COMMIT` beside `COSTROID_VERSION`. Copy the template again.
- `costroid` with no command prints a short usage. `costroid help <command>` prints one command's flags.

### What you can now do

- Read what the run cost first: the comment and the check open with the figure, its basis and its grade.
- See the pull request's total across its runs, one line per currency and basis, read from the earlier `costroid` checks. Repeated reports are counted once.
- Hold a pull request to a budget across its runs (`policy.pr_budget_usd`), a model allowlist (`policy.models`), and an increase in USD or percent. Budgets accept whole numbers.
- Approve a failing check with a pull-request review from a writer who is not the author. `recipes/github-approval.yml` re-posts the check as `neutral`, naming the approver.
- Write the workflow with `costroid init`, pinned to the release the binary belongs to, and add Costroid to an existing workflow with `costroid init --existing`.
- Lint your own agent workflows with `costroid lint`: an agent reachable by an untrusted actor is a high finding. `claude-code-action`'s own check of who triggered it counts as a guard.
- Measure `openai/codex-action` runs with `recipes/github-codex-action.yml`. The action takes the key from `CODEX_API_KEY` or `OPENAI_API_KEY`.
- Print the comment for a rows file with `costroid report --preview`, or a recorded run's with `costroid demo`.
- Trust that a run leaves nothing behind: on Linux, `costroid run` kills and reaps every process the agent left, `setsid` children included.

## 1.0.0-alpha.9 (2026-11-07)

### Breaking changes

- The action's `stage` input has no default. A step that leaves it out fails at install and lists the six stages, one line each. It used to read `all`.
- The gateway's sealing key pair is drawn at random. Run `costroid gateway keygen`, store the private half as the secret `COSTROID_GATEWAY_SEALING_KEY` of the `costroid-gateway` environment and the public half as the variable `COSTROID_GATEWAY_PUBLIC_KEY`, then rotate the admin key. `costroid gateway mint` refuses a request sealed to a key derived from the admin key, as earlier releases derived it. [`docs/gateway.md`](docs/gateway.md) has the steps.
- The gateway's URL must be `https`, except on `localhost` and `127.0.0.1`.
- The fork follow-up's job needs `pull-requests: read`. `costroid lint-recipes` refuses a follow-up job without it, and one that writes anything but checks.
- `costroid lint-recipes` refuses three more shapes: a checkout in an agent's job without `persist-credentials: false`, a `download-artifact` step that unpacks into `runner.temp` itself or above it, and a job that holds the gateway's admin key or sealing key without naming an environment.
- The result object is `costroid.result/0.5`. It adds the reason `agent_skipped`, the run reasons `reader_refused` and `agent_error`, and the fields `reader_error`, `agent_error`, `agent_skipped` and `ci_run`. Each new field is present, and null until something states it.
- On GitHub, `costroid report` posts on the `pull_request` event alone. On any other event it posts nothing and prints one line that says why.
- The ledger grades a row `exact` only when the gateway job that minted its key attested that key for the row's run. A stated `SubAccountId` alone no longer earns `exact`. For rows to earn it, the mint job needs `id-token: write` and the two ingest variables. Rows already stored keep their grade.

### What you can now do

- See why an agent wrote no usage. A run whose agent ended in an error states `agent_error` with the error's class and its fix, in one line and in the comment. The action's new `agent-result` input lets the report say that the agent's job was skipped, instead of pointing at a job log that does not exist.
- Let the action install the agent. The new `agent-version` input installs that version when the agent is not on the runner, by default the version the recipes install. The `run` stage names every empty input in one line.
- Run any Codex version whose rollout file keeps the shape Costroid checks, with the watchdog and per-request rows. A version with no recorded fixture adds a note that names it.
- Change a budget on the base branch and have every open pull request use it at its next report. The report reads `costroid.yml` at the base branch's head, not at the merge-base, and records the commit as `config_ref`.
- Read the provider's own amounts in `costroid reconcile`'s rows: `provider_effective`, `provider_list`, the report's freshness stamp, and FOCUS 1.4's rounding tolerance on the list figures.
- Set `ENABLE_PROMPT_CACHING_1H` and have Claude Code's unsplit cache writes on an API key read as one-hour writes.

### Fixes

- A fork's follow-up posts only when exactly one open pull request from the fork's branch has the finished run's head commit, and its check concludes `neutral` at most. A fork could otherwise pass or fail a check on a commit of someone else's.
- The report and ingest stages fetch the agent job's artifact into a directory of their own before they install anything, and the install refuses an artifact that holds anything but the rows and the run object. An artifact entry could otherwise replace the binary the report then ran.
- A Claude Code run no longer fails on one odd line. A stream or session file line of a type Costroid does not price is skipped and counted in one warning. A count written as `10.0` or `"10"` reads as 10. A session file cut off inside its last line keeps its rows and counts the request in flight as unrecorded.
- When the reader refuses a stream, the run still writes its result object, with the reason `reader_refused` and the reader's first error line, so the check says why.
- Cache writes in Claude Code's OTLP usage count once. The span's copy used to land a second time, at an assumed lifetime.
- The sticky comment is matched by the token's own account, `github-actions[bot]` by default, instead of any bot.
- In the gateway recipe, the close job runs after the mint job, so a key minted late is deleted at once.

## 1.0.0-alpha.8 (2026-11-06)

### Fixes

- A `claude-code-action` stream line whose `message` is a plain string no longer refuses the run.
- The gateway and fork follow-up recipes pin `1.0.0-alpha.7`, the first release that holds their commands.

## 1.0.0-alpha.7 (2026-11-06)

### Breaking changes

- The result object is `costroid.result/0.3`, which renames `budget` to `cap` and adds the reason `fork_no_rows`.

### What you can now do

- Stop Claude Code at a budget before a request is paid. `costroid gateway` gives each CI run its own LiteLLM virtual key, with the run's budget, an expiry and the run in its metadata, and deletes it when the job ends. The rows read `gateway-precheck` with an overshoot bound. [`docs/gateway.md`](docs/gateway.md) has the design and the recipe.
- Post the `costroid` check on a fork's pull request. The follow-up recipe runs from your default branch once the agent's workflow completes, reads the fork's rows as data, and posts the check.
- Install `costroid` with the action and do nothing else, with `stage: install`.
- Read why a run wrote no rows in the comment. `costroid run` writes its result object beside the rows file, and the report reads the run's reason from it.

### Fixes

- The comment names the run's cap apart from the policy's budget, with the grade that held the run.
- The agent guard of `costroid lint-recipes` no longer applies to a workflow that only runs on `schedule` or `workflow_dispatch`.

## 1.0.0-alpha.6 (2026-11-06)

### Breaking changes

- An informational row's `SkuPriceId` reads `<provider>:informational:<class>`. It used to read `<provider>/<model>/<class>/informational`.

### What you can now do

- Hold a pull request to a cost policy. `policy.run_budget_usd`, `policy.max_run_cost_usd` and `policy.enforce` in `costroid.yml` on the base branch decide the check's conclusion. A failure warns for the first 7 days after the workflow is added. [`docs/policy.md`](docs/policy.md) has the rules.
- Give the check's verdict offline with `costroid policy`.
- Read one result object from `costroid run --json`, `costroid report --json`, the check run and the action's new outputs, from `cost` to `conclusion` and `result`. [`docs/agents.md`](docs/agents.md) shows it.
- Read the cap in USD on the comment's budget line, with the weakest enforcement grade and what is left or over.

### Fixes

- `claude-code-action` runs no longer warn that the session files disagree with the result.
- Codex subagent threads count toward the rows and the cap.
- A run that writes no rows states a reason: `no_usage`, or `concurrent_run` when another run held the agent's state directory.
- A Codex run stopped inside a turn says how many requests were in flight.
- The GitLab template pins the release the GitHub recipes pin and takes the binary's SHA-256 from the signed `SHA256SUMS`.

## 1.0.0-alpha.5 (2026-11-04)

### What you can now do

- Call the action from another action, as the GitHub Marketplace listing `Costroid/costroid-action` does.

### Fixes

- The action installs when another action calls it. It read an empty ref in that case and refused.

## 1.0.0-alpha.4 (2026-11-04)

### What you can now do

- Pin the action by its commit alone. It installs the release that commit belongs to and checks it by its cosign signature, so `version` and `sha256` are needed only for another release.
- Keep `claude-code-action` and report what its runs cost, with [`recipes/github-claude-code-action.yml`](recipes/github-claude-code-action.yml).
- Check each figure in the comment. Each one has a collapsed trace of catalog, token class, price id, unit price, tokens and amount, and a figure priced at the catalog's fallback tier is marked. The comment names the run's head commit and links the CI run.
- Read the export, required-check and troubleshooting pages.

### Fixes

- The comment withholds token counts with the amounts, because a count times the public catalog gives the amount back.
- Sessions that a hook or a plugin starts inside a run count toward its cost.
- `costroid.yml` keys that the report does not read print one warning each.
- Rows whose own arithmetic does not hold are refused.

## 1.0.0-alpha.3 (2026-11-04)

### What you can now do

- Read the execution file of a `claude-code-action` run with the action's `read` stage, held to a minimum agent version.

### Fixes

- The report job holds `contents: read`, so it reads `costroid.yml` on a private repository.
- A run that one reading covers whole counts as one run in the summary.

## 1.0.0-alpha.2 (2026-11-04)

### Fixes

- The agent's stream goes to a file on the runner, not to the job log, which is public on a public repository. `show-output: true` prints it.
- The report step passes the budget to the comment.

## 1.0.0-alpha.1 (2026-11-04)

The first release.

- `costroid run` runs Claude Code or Codex under a budget and writes one FOCUS row per request per token class, priced at list from the pinned catalog `0.1.0`.
- `costroid ingest-run` reads the execution file of a `claude-code-action` run.
- `costroid report` posts one `costroid` check run and one sticky comment on a GitHub pull request, and one sticky note on a GitLab merge request.
- The action and the recipes for Claude Code, Codex and GitLab CI, with `costroid lint-recipes` and `costroid validate`.
- `costroid serve` keeps rows in Postgres, under a CI OIDC token or an ingest key from `costroid keys`, behind an egress allowlist that `costroid egress report` reports on. It ships as an image, a Compose file and a Helm chart.
- `costroid reconcile` compares rows with Anthropic's and OpenAI's usage and cost reports, per credential per UTC day.
- Binaries, the image and the SBOM are signed with cosign, keyless.
