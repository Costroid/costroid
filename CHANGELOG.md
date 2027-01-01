# Changelog

Each release is dated by its tag, in UTC. Every release so far is a pre-release. [`docs/verify.md`](docs/verify.md) checks one. The releases before 1.0.0-alpha.60 are on [a page of their own](CHANGELOG-before-alpha.60.md).

## Unreleased

### Added

- [`docs/permissions.md`](docs/permissions.md#calls-without-a-token) lists the calls Costroid makes to GitHub and GitLab without a token, and `permissions.json` holds them under `calls_without_token`. Among them is `GET /meta`, which `costroid report`, `costroid follow-up`, `costroid approve` and `costroid doctor` ask a GitHub Enterprise Server to see whether this machine trusts its certificate. The pages named it for `doctor` alone.

### Fixed

- `costroid serve` answered a question about a month's budget with the reason `unverified_rows` while its ledger held no row of the month, as early on the 1st. The reason is `no_rows` now. The verdict stays `unproven`, and a gateway's count over the budget still fails it.

## 1.0.0-alpha.80 (2027-01-02)

### Before you move the pin

- The sentences of the comment and of the terminal round their amounts. A script that reads an amount out of them reads fewer digits now. The rows, the outputs, the result object and `--json` keep every digit.

### Added

- `costroid serve --github-host github.example.com` trusts the Actions tokens of a GitHub Enterprise Server, so a ledger of your own keeps the rows of that server's pull requests. `--bind github-owner:42@github.example.com` binds an owner there. An owner bound without a host stays github.com's. A token of one GitHub opens nothing of the other's. The keys are read at the address the server's discovery document names. Nobody has run it against a real server yet. [`docs/serve.md`](docs/serve.md#a-github-enterprise-server) has the steps.
- `--github-host github.com=https://token.actions.githubusercontent.com/octo` trusts the tokens of an enterprise on github.com that has an issuer of its own. They were refused before. The common issuer is then trusted only where it is stated too.
- `recipes/github-enterprise-server.yml` sends the priced rows to that ledger, in a job of its own, where `COSTROID_INGEST_URL` is set. The job asks for `id-token: write` and never fails a pull request.
- A ledger can trust a certificate that your company's own authority signed. The chart takes a ConfigMap in `certificates`. Without it, the log names the cure where it said `x509` alone.

### Changed

- An amount in a sentence goes to the cent: `USD 16.12 a month less`, where it read `USD 16.1171875`. A small amount keeps its first two digits, so `USD 0.0016` never reads as zero, and a currency without cents shows none. Next to a budget or a limit an amount keeps the digits that show which side it is on, and the check still compares the exact amounts. [`docs/bases.md`](docs/bases.md#how-an-amount-is-written) says where every digit stands.
- The table that computes a run's cost ends on a total with every digit.
- On GitHub, a comment that names a cheaper setting which could stand on its line says that `comment.suggestions: true` puts it there. The line is gone once `costroid.yml` sets `comment.suggestions`, to `true` or to `false`.

## 1.0.0-alpha.79 (2027-01-01)

### Before you move the pin

- In a clone from a GitHub Enterprise Server, `costroid init` writes the workflow for a server and refuses `--agent claude` and the other agents. It wrote github.com's workflow before, which cannot run there.
- On such a server, a report that does not trust the server's certificate asks the server for nothing and prints one line in place of several.

### Added

- `recipes/github-enterprise-server.yml` prices the Terraform plan of each pull request on a GitHub Enterprise Server of version 3.20 or later, and posts the comment and the check there. It runs on your own runner, calls no action of Costroid's and no workflow on github.com, and installs from a mirror where the runner cannot reach github.com. `costroid init` writes it, with the directories and the cloud's credential it found. It ran against a stand-in for a server, and nobody has tried it on a real one yet. [`docs/github-enterprise-server.md`](docs/github-enterprise-server.md) goes from there to the first figure.
- `costroid doctor` names what a workflow asks for that a server does not have: Costroid's action, a later version of the artifact actions, a runner that GitHub hosts. It asks the server for its version, with no token, and says whether this machine trusts its certificate.
- The comment on a pull request of three projects or more holds a table with a line for each: its monthly change and its new monthly cost, the largest change first. A project whose plan failed or was not made stands in it with that word and no amount. With one or two projects the comment stays as it was. [`docs/many-plans.md`](docs/many-plans.md#a-line-for-each-project) shows it.
- On a GitHub Enterprise Server, one run takes a repository of any number of directories. `PLANS` lists them, a pull request plans the ones it changes, 50 at most, and `costroid init` writes the list. The job starts no plan once it has run for 20 minutes. It prices the ones it has, and the comment names the others and says why. [`docs/github-enterprise-server.md`](docs/github-enterprise-server.md#more-than-ten-directories) says how to give it longer.
- `costroid infra changed --most N` makes another number of plans than ten. In a directory of plans, a file `plan.reason` says why a project has none.

### Changed

- Where a run leaves out plans, the comment names up to a hundred of them. It named five and counted the rest. The machine block still names five.
- The review that posts suggestions for cheaper settings says that they are optional and that the check's verdict does not depend on them. Where the branch asks for resolved conversations, it says to accept or resolve each one before the merge.
- On Jenkins, the directories of one build share one copy of each provider. Each unpacked its own before, 777 MB for AWS's.

### Fixed

- A report on a server whose certificate the job does not trust. The job stayed green, nothing was posted, and the log held nine lines about x509. It now says once that the certificate is the cause, and names `SSL_CERT_FILE` and the runner's own store as the ways to cure it.
- The time a large plan takes. A plan of 10,010 new resources with 3,640 autoscaling groups did not end in 100 seconds, because each resource searched the whole plan for the ones that name it. It takes 9.5 seconds on two processors now, and no figure of any plan changes. One `costroid infra estimate --plan` over a folder of 200 plans prices them in 14 seconds, where it took 51. That is the pricing alone, and not the time Terraform takes to plan.

## 1.0.0-alpha.78 (2026-12-31)

### Before you move the pin

- A run of Claude Code can cost more or less than before where the responses do not say how long their cache writes last, as behind some gateways. A budget near its limit can stop a pull request that passed. "Fixed" says which way each goes.

### Added

- On GitHub, the report of a pull request that reverts a merged one says what the runs on that one cost: "Reverts #1482, whose recorded agent runs cost USD 3.10 at list prices." The amount is the total that the reverted pull request's own report stated, read from its check runs. It is a record that any job of the repository can write, so no rule, total or output reads it. A pull request that reverts nothing asks GitHub nothing more, and the job needs no other permission. [`docs/policy.md`](docs/policy.md#a-pull-request-that-reverts-another) says when the line stands.
- `costroid merged` tells Costroid Platform which merged pull requests a later one says it reverts, so the cost of work that was taken back can stand beside the cost of the rest. It reads the words that git and the Revert buttons of GitHub and GitLab write, and on GitHub it asks that the later one changes at least half of the other's files. A revert is the author's word and goes when the description no longer says it. The job, its token and its permissions stay as they are. It needs a platform that states `integration/v0.22`. [`docs/export.md`](docs/export.md#reverts) says what counts and what is not seen.
- `costroid merged --dry-run` prints those reverts too, as `costroid.merged-revert/0.1`, after the closures.
- With `comment.suggestions: true` in `costroid.yml`, a report on GitHub offers a cheaper setting as a suggestion on the changed line of a `.tf` file, and a person with write access commits it with a press. It offers `gp2` to `gp3`, for an EBS volume and for an instance's root volume. It is off by default, because an open suggestion holds a merge back where the branch asks for resolved conversations. [`docs/suggestions.md`](docs/suggestions.md) lists every case that gets none.

### Fixed

- `costroid receipt` on the branch of a forked Claude Code session. The fork's file repeats the first session's requests, and the receipt counted them again. It now starts where the fork began, so it can come to less than before, and to less than the whole conversation. The earlier requests stay in the receipt of the branch they were made on. `costroid receipt --last` does the same, where the file says that another session made a request. Claude Code 2.1.358 says it. [`docs/receipt.md`](docs/receipt.md#print-a-receipt) says what counts when the first session's file is gone.
- On GitLab, two reports that write Costroid's note at the same moment. The later write took the other's run out of the note's list, so the merge request's total and the month stayed too low. A report now reads its note again 2 seconds after it wrote it, and writes its run back. The template runs one report at a time and was not affected. [`docs/policy.md`](docs/policy.md#earlier-runs-on-gitlab) says what remains.
- `costroid merged` in a repository whose pull requests have long descriptions. GitHub's answer for 100 pull requests passed 2 MB there, Costroid stopped reading at that size, and the command ended with `unexpected EOF`. It reads up to 16 MB now.
- The price of Claude Code's cache writes where a response does not state their lifetime. An hour's write costs 1.6 times a five-minute one, and Costroid read `ENABLE_PROMPT_CACHING_1H` alone to tell them apart. It now takes the lifetime each request asked for, which Claude Code writes in its session file since 2.1.318. For an older session, or where only the result is read, it follows Claude Code's own order: `FORCE_PROMPT_CACHING_5M`, `CLAUDE_CODE_PROMPT_CACHE_TTL` and `CLAUDE_CODE_SUBAGENT_PROMPT_CACHE_TTL`, the settings `promptCacheTtl` and `subagentPromptCacheTtl`, then `ENABLE_PROMPT_CACHING_1H`. A run on an API key that chose the hour by one of the newer ones costs more. A run on a gateway's key that chose nothing, a subagent on a subscription, and a run with `ENABLE_PROMPT_CACHING_1H` set to `0` cost less. [`docs/adapters.md`](docs/adapters.md#a-cache-write-with-no-lifetime) has the order and what it does not see.
- [`docs/troubleshooting.md`](docs/troubleshooting.md#a-low-prompt-cache-hit-rate) names a long pause as a cause of a low prompt-cache hit rate, and says when an hour's cache costs more than it saves.

## 1.0.0-alpha.77 (2026-12-30)

### Before you move the pin

- `policy.monthly_budget_usd` is answered. A repository that set it had a rule that never ran, and now a pull request fails once the month's runs pass the amount. The month's total then stands in every check and comment, which everybody can read on a public repository.
- On GitLab, a project that set `pr_budget_usd`, `max_increase_usd`, `max_increase_percent`, `max_p95_factor` or `monthly_budget_usd` had rules that never ran there. They run now, and with `enforce: true` and the gate on they can fail a pipeline.
- A run of Claude Code behind a gateway that drops Anthropic's `request-id` header can cost more than before, because requests that were left out now count. A budget near its limit can stop a pull request that passed. "Fixed" says which runs.
- The action installs cosign 3.1.5 to check the release, in place of 3.0.6. It runs `sigstore/cosign-installer` v4.1.4, so an organization that allows actions by commit has to allow `881c63bd87e38389154debd8331404ce7ca8a3ab`.
- The recipes and `costroid init` write `step-security/harden-runner` v2.24.1, in place of v2.22.3. A workflow that you already have goes on as it is. An organization that allows actions by commit has to allow `2729a7c62761011636927c1fdd6ae297c79cf96c` before it takes the new one.

### Added

- `monthly_budget` answers on a GitHub pull request with no server. The report adds up the month's runs on every pull request of the repository, this run included, from the check runs that earlier reports posted. Over the budget it warns during the warn-only period, then fails. Within it, the check stays neutral, because the agent's own job wrote the figures. A month that cannot be read whole never passes, and still fails when what was read is over. [`docs/policy.md`](docs/policy.md#the-monthly-budget) says what counts, how much is read and what can be missed.
- `costroid serve` answers `monthly_budget` in its own verdict from the rows its ledger holds of the month, and there the rule can pass. [`docs/serve.md`](docs/serve.md#the-month-to-date) says when. Migration 0017 adds one index. Building it holds new rows back until it is done: 0.6 seconds on 1,000,000 rows on 2026-12-29.
- The result object is `costroid.result/0.33` when it states a month: `month` holds the total up to a check run, so that the next report reads only what came after.
- `costroid policy --month` reads the month's result objects from a file.
- On GitLab, `pr_budget`, `run_increase`, `run_increase_percent`, `run_p95` and `monthly_budget` answer on a merge request. Costroid's note lists the merge request's runs in a last line that GitLab does not show, and the report reads those lists. The token and its scope stay as they are. [`docs/policy.md`](docs/policy.md#earlier-runs-on-gitlab) says what differs from GitHub.
- `costroid init` writes `monthly_budget_usd` into `costroid.yml` again, commented out.
- `costroid sessions` says what your own Claude Code and Codex sessions on this machine cost at list prices, by week, by model and by branch, for the last eight weeks or the days you name. It counts a request once, also where a forked session's file repeats it, reads no prompt or answer and sends nothing. `--plan` says that a subscription covered the sessions, and `--json` prints one object. [`docs/sessions.md`](docs/sessions.md) says how a session is split and what is left out.
- `costroid mcp` has a fifth tool, `change_cost`: a coding agent prices its change to the infrastructure before the pull request, and hears fine, warn or stop by the base branch's `costroid.yml`. [`docs/agents.md`](docs/agents.md#price-a-change-before-the-pull-request) sets it up in Claude Code, Codex and OpenCode.

### Fixed

- The cost of Claude Code behind a gateway that does not pass Anthropic's `request-id` header on. Its session files then name no request, and Costroid read none from them. A session that the agent started inside a run was missing from the rows without a word. A run that was stopped before its result was refused, and a killed Agent SDK program wrote no rows. An Agent SDK program in fast mode was priced at the standard price, half of what it cost. `costroid receipt` left such sessions out. Each request now counts by the id that Claude Code gives it itself. Rows of a request that has its `request-id` keep their ids and amounts.
- The install script, on a network that reaches GitHub and blocks Sigstore's host, with cosign 3.1 on PATH. It said that the release's signature does not verify, and installed nothing. It now checks the signature with the copy of Sigstore's trusted root that the release carries, as it does with cosign 3.0. The action's install step does the same.

### Changed

- A price bundle that you build with this release has another id than one from an earlier release, even where no price changed: its files now say that the lowest and the highest value of each column are exact. A bundle that you keep has the same id and signature as before, so nothing has to be built again.

## 1.0.0-alpha.76 (2026-12-29)

### Before you move the pin

- An estimate can hold another amount for a plan that did not change. Of Azure, six kinds of resource cost more than before, or have a price for the first time, and one costs less. Of Google Cloud, seven cost more or have their first price, and nine cost less. Of AWS, nine cost more or have their first price, three cost less, and an instance in a Local Zone takes the prices of the zone. A budget near its limit can stop a pull request that passed. Each is under "Fixed", with its direction.

### Fixed

- Azure, more than before: storage past the first 50 TB in a region that has one price for all of it, as Hot GZRS blobs in UK South. The part past 50 TB had no price and was left out, so 100 TB cost half of what Azure charges.
- Azure, more than before: a serverless SQL database that keeps 0.5 vCores at least and never pauses. Azure bills the memory it keeps, 2.02 to 2.10 GB, at 3 GB a vCore, which is 35% to 40% more than the 0.5 vCores that were counted. The same holds for what zone redundancy adds to it.
- Azure, more than before: an Elastic Premium plan whose function apps keep more instances ready than the plan states. The plan is billed for the most that one of its apps asks for in `elastic_instance_minimum`. It was priced at its own count, or at one instance.
- Azure, more than before: a firewall that is prescaled, in a plan of `azapi` or a Bicep deployment. Each instance past the first two that it keeps at least is charged by the hour. The instances it adds with its load are named as not priced.
- Azure, less than before: the data of a metered ExpressRoute circuit on an ExpressRoute Direct port with the plan `UnlimitedData`. The port's fee holds it, and the estimate added it again.
- Azure, a price for the first time: the rules of a load balancer, in a plan where another rule names a load balancer made elsewhere by a variable or a local value. One such rule left every load balancer of the plan without the price of its rules. The same holds wherever a price counts the resources that refer to another, for every provider.
- Azure, a price for the first time: the backups of a VM or a file share in a Bicep deployment that makes the vault too. The estimate said that it could not tell which vault they belong to.
- AWS, more than before: an EC2 fleet or a Spot fleet whose template or specifications ask for `dedicated` tenancy. Its instances were priced as on shared hardware, and the hourly fee of a Region with Dedicated Instances was left out.
- AWS, more than before: an instance, a Spot request or a fleet that states no tenancy or `default`, in a VPC of the plan with `instance_tenancy = "dedicated"`. AWS runs it as a Dedicated Instance.
- AWS, more than before: an Auto Scaling group whose subnets are in such a VPC. Its instances are Dedicated Instances too, whatever its template asks for, unless they are on a Dedicated Host.
- AWS, more than before: the builds of EC2 Image Builder on Dedicated Instances.
- AWS, a price for the first time: `aws_vpc_encryption_control`, `aws_vpc_route_server_endpoint`, `aws_route53_traffic_policy_instance` and `aws_route53profiles_association`. An account pays one fee for its first 100 associations of Route 53 Profiles in a Region, and the estimate puts it on the first of the plan.
- AWS, a price for the first time: `aws_rds_cluster_activity_stream`. AWS makes an on-demand Kinesis stream for it and charges for that stream. The estimate said that it costs nothing.
- AWS, less than before: a web ACL of AWS WAF, its rules and its requests, where Shield Advanced protects each resource it is associated with. The subscription includes them, up to 1,500 WCUs. The new key `shield_protected` of the usage file says it where the plan cannot.
- AWS, less than before: a web ACL policy of Firewall Manager in a plan that holds an `aws_shield_subscription`. The usage file's `shield_advanced: "no"` keeps the fee, for a policy of another organization.
- AWS, less than before: a fleet or an image build on a Dedicated Host, as the host is charged for its instances.
- AWS, another amount: an instance or a Spot request in the subnet of a Local Zone that does not state the zone itself. It was priced as in the Region, and has the prices of the zone.
- AWS, the same amounts with a better quality word: the parts of an instance or a Spot request that states no zone, in a subnet whose zone the plan knows. The zone is no longer assumed, so a part that read `defaulted_attribute` for it reads `complete`, or `assumed_usage` where the usage file states its quantity.
- AWS, named for the first time as not priced: the dedicated tenancy of EKS nodes and of the instances of AWS Batch, Amazon EMR, Elastic Beanstalk and Lambda capacity providers, in such a VPC. They are priced as on shared hardware, which costs less.
- AWS, a new note, with no other amount: an instance, a group or a fleet whose VPC the plan does not tell, in a plan that holds a VPC of dedicated tenancy, as where a module names its VPC through a local value. It is priced as on shared hardware. A Spot fleet of which one specification states a tenancy and another states none says so too.
- AWS, named for the first time as not priced: a global index of DynamoDB in the Region of each replica, where the index and the replica are resources of their own.
- Google Cloud, more than before: a custom machine type of N2D, N4, N4A or N4D with more than 8 GiB for each vCPU. Google charges the memory past that as extended memory, at about twice the rate. All of it was priced at the custom rate, on VMs, instance groups and GKE nodes alike.
- Google Cloud, more than before: the operations on a bucket with a hierarchical namespace, which have prices of their own.
- Google Cloud, a price for the first time: the C3 bare metal types, on everything that runs machines.
- Google Cloud, a price for the first time: a BigQuery reservation or capacity commitment that names no edition. Google takes it as Enterprise.
- Google Cloud, a price for the first time: a NAT gateway for load balancers, which is charged as one of 32 VMs. The usage file's `vm_count` still decides where it is set.
- Google Cloud, a price for the first time: the data a Dataflow job streams, where the usage file states it and the plan does not say whether the Streaming Engine is on. It was dropped without a word.
- Google Cloud, a price for the first time: the fee of Vertex AI Workbench in southamerica-west1.
- Google Cloud, less than before: a Dataproc cluster on sole-tenant nodes. The node group is charged for the vCPUs and memory, and the estimate added them again on the cluster.
- Google Cloud, less than before: a model of Vertex AI Model Garden on machines of a named reservation. The reservation is charged for them. The management fee on top is named as not priced.
- Google Cloud, less than before: a vector index on storage-optimized shards. Its builds and updates are charged by the data written, at the price of a write unit, and were priced at that of an index build. The capacity units that serve it are named as not priced.
- Google Cloud, less than before: the Cloud Armor policies and rules of a project that the plan enrolls in Cloud Armor Enterprise. The subscription includes them.
- Google Cloud, less than before: a subordinate Certificate Authority that waits to be activated, which costs nothing.
- Google Cloud, less than before: a BigQuery capacity commitment beside a reservation that names no edition, as the slots of that reservation count towards it.
- Google Cloud, less than before: an address that a `google_compute_router_nat_address` hands to a NAT gateway. It was priced as unused too.
- Google Cloud, less than before: a Cloud SQL instance of a `db-perf-optimized` tier that names no edition. It is Enterprise Plus, which has no price here yet. Its storage and backups were priced as those of the Enterprise edition.
- Google Cloud, less than before: a NetApp replication between pools of the Flex Unified type. It has a price of its own, which is named as not read, and it was priced by its schedule.
- Google Cloud, the same amounts from the price made for them: Cloud SQL on N4 machines, and the changes a Datastream stream sends from Spanner to BigQuery. Where Google sells one of the two at another price in your region, the line moves to it.
- Google Cloud, named for the first time as not priced or as a condition of the price: the disks of a standby pool, confidential mode of a Hyperdisk, the second instance of a Cloud SQL blue-green deployment, extended support of AlloyDB, backups of Firestore that a schedule makes, backups sent to a vault in another region, the external addresses of Workstations, builds of Cloud Deploy, single-tenant HSMs, and the first 100 GiB a month of changes from Spanner and AlloyDB that Google does not charge. Reasons that were wrong for a Network Connectivity gateway, a KMS key and a Dataplex scan are corrected.

## 1.0.0-alpha.75 (2026-12-29)

### Fixed

- A change that leaves nothing in the plan with a price, as when the only server moves to a type the price list does not hold, is told on the pull request. The comment and the check's title say what stood before the change and that what it does is not known, and the comment names the resources. Earlier versions said that there is no estimate, and not what stood. No row is written, and budgets and limits answer as they did.
- `costroid --version` reads only the catalog release it prices with. It read all of them for one date, so each release of the catalog made it slower.
- `costroid doctor`, run by a release newer than the one the workflow pins, says how to move the pin. It said to install the older release.

## 1.0.0-alpha.74 (2026-12-29)

### Before you move the pin

- No amount after a change moves, and no budget or policy gives another answer. The words of the infrastructure estimate do, in the log and in the comment: where all that moves is parts with a price on one side of the change only, both say that what the change does is not known. A script that looks for "the change does not move the month" or "the change takes USD" can miss them.
- The month before a change can be more than it was in the comment, because it now holds what a resource cost that has no price after the change. In the result object, `one_sided_change` holds the same amount.

### Fixed

- `costroid infra estimate`: a part that loses its price, as a server does that moves to a type the price list does not hold, is no longer read as money the change takes off the month. The line under the table states the rest of the change and names the difference that such parts make.
- The comment no longer says that the change does not move the month where a changed part has no price. It says that what the change does is not known, and states the difference.
- The comment's month before the change holds what a resource cost that has no price after it. Its total was too low, and differed from the one `costroid infra estimate` printed.
- The comment names the part that a change takes away. Its row said `not-shown` in place of the name.
- A part that waits for the usage file is listed with the whole unit of its price, as `USD 0.00304 per 10000 Units`. A unit of two words was shown as `not-shown`.
- `costroid init` says how to set a first budget in a way that `costroid validate` accepts: uncomment `policy:` too, and state less than the cap. The README says the same.
- `costroid init github --pr` says that the agent's review will be posted where the workflow it found turns that on, and how to leave it off.
- `costroid init gitlab` says that the merge request's note does not show the agent's review, and where to read it. The README says that the copied recipe posts no review, and that the pull request which adds the patch shows no figure with the Claude GitHub App.

## 1.0.0-alpha.73 (2026-12-28)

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

## 1.0.0-alpha.72 (2026-12-28)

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
- `costroid serve` takes the rows that `costroid infra estimate` writes. It refused such a row with 422 `ROW_INVALID`, and the whole file with it, the agent's rows too. Update the server before the jobs that send to it.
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
- **The estimate reads what is in a machine image.** Where the configuration finds the image with an `aws_ami` data source, the root volume, the operating system and the software come from it. Where the plan does not hold the image, state `root_volume_type` and `root_volume_gb` in the usage file. [The image of an instance](docs/priced-resources.md#the-image-of-an-instance) says what it takes.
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
