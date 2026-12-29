# Estimate what a Terraform plan costs

`costroid infra estimate` answers two questions about a Terraform or OpenTofu plan: what will it cost a month, and what does this change add or take off? It prices the plan from the cloud providers' own price lists, on your machine or your runner. It asks those lists for services and regions, and your plan stays where you run it.

- [A first figure](#a-first-figure) goes from an empty directory to a month's cost.
- [Estimate a Bicep or ARM deployment](#estimate-a-bicep-or-arm-deployment) does the same with no Terraform.
- [Estimate a CloudFormation, SAM or CDK stack](#estimate-a-cloudformation-sam-or-cdk-stack) prices the change set of an AWS stack.
- [Estimate a Pulumi stack](#estimate-a-pulumi-stack) prices what `pulumi preview` says.
- [Price a plan with no agent](#price-a-plan-with-no-agent) puts the estimate on each pull request of a Terraform repository, with sections of their own for [Bicep](#price-a-bicep-deployment-on-each-pull-request), [CloudFormation](#price-a-cloudformation-stack-on-each-pull-request) and [Pulumi](#price-a-pulumi-stack-on-each-pull-request), and [the policy](#the-policy) holds it to a budget.
- [Price infrastructure on each merge request](gitlab-infrastructure.md) does the same on GitLab, for Terraform, Pulumi, CloudFormation and Bicep.
- [Price infrastructure on Azure DevOps](azure-devops.md) does it on each pull request in Azure Repos.
- [Price infrastructure from any build system](other-build-systems.md) does it from Jenkins, Atlantis or another one, for a repository on any of the three hosts.
- [Price a plan in the action](#price-a-plan-in-the-action) puts it beside the cost of the agent your workflow runs.
- [Say what a Kubernetes change asks for](#say-what-a-kubernetes-change-asks-for) puts the CPU and the memory that a change to a Helm chart, an overlay or a manifest asks for in the comment. It prices [the volumes, the load balancers and the pods that are billed apart from nodes](#price-what-is-billed-apart-from-the-nodes), and says [what the room on the nodes is worth](#say-what-the-room-is-worth).
- [Price a change before the pull request](agents.md#price-a-change-before-the-pull-request) lets a coding agent ask for the estimate and the verdict while it works.
- [Cheaper settings](#cheaper-settings) names a setting that costs less on the resources a pull request changes.
- [Find the savings in what already runs](savings.md) names the cheaper settings of every resource you have, from its Terraform state.
- [What it prices](priced-resources.md) lists each resource type and what is left out of it.
- [The usage file](usage-file.md) states what a plan cannot, such as the gigabytes a gateway carries.
- [The command](#the-command) reads an estimate that another tool made.

## A first figure

You need `costroid`, as [`docs/install.md`](install.md) installs it, and Terraform or OpenTofu. AWS's and Azure's prices need no account and no key. Google's need [an API key of your own](#make-a-google-api-key).

If you have a configuration that plans, go to the commands. Otherwise, save this as `main.tf` in an empty directory. It is a server with its disk and a NAT gateway with its address:

```hcl
terraform {
  required_providers {
    aws = { source = "hashicorp/aws", version = "6.75.0" }
  }
}

provider "aws" {
  region = "eu-central-1"

  # These lines let Terraform plan new resources with no AWS account.
  # Leave them out where your credentials are set.
  access_key                  = "none"
  secret_key                  = "none"
  skip_credentials_validation = true
  skip_requesting_account_id  = true
  skip_metadata_api_check     = true
}

resource "aws_instance" "web" {
  ami           = "ami-00000000000000000"
  instance_type = "m7i.large"
  subnet_id     = "subnet-00000000000000000"

  root_block_device {
    volume_type = "gp3"
    volume_size = 30
  }
}

resource "aws_eip" "nat" {
  domain = "vpc"
}

resource "aws_nat_gateway" "main" {
  allocation_id = aws_eip.nat.id
  subnet_id     = "subnet-00000000000000000"
}
```

Then run:

```sh
terraform init
terraform plan -out=plan.bin
terraform show -json plan.bin > plan.json
costroid infra estimate --plan plan.json
```

The last command reads the price lists the plan needs and [keeps the prices for the day](#without-a-price-build-of-your-own). For this plan that took 8 seconds on 2026-12-22, and the next run took under 2. It prints a table on standard output:

```text
RESOURCE              PART                 QUANTITY      UNIT PRICE   MONTHLY     QUALITY
aws_eip.nat           address in use       744 Hours     USD 0.005    USD 3.72    complete
aws_instance.web      compute              744 Hours     USD 0.12075  USD 89.838  defaulted_attribute
aws_instance.web      root volume          30 GB-Months  USD 0.0952   USD 2.856   defaulted_attribute
aws_instance.web      public ipv4 address                                         left out
aws_instance.web      internet egress                                             left out
aws_instance.web      other data transfer                                         left out
aws_nat_gateway.main  hours                744 Hours     USD 0.052    USD 38.688  defaulted_attribute
aws_nat_gateway.main  data processed                                              left out
aws_nat_gateway.main  internet egress                                             left out
aws_nat_gateway.main  other data transfer                                         left out

USD 135.102 a month for 2026-12 (744 hours): the change adds USD 135.102 to the USD 0.00 before it, from price bundle 0b1de62dcc2918d0.
6 parts are left out, and no figure here holds their cost: stderr names each.
QUALITY complete: the plan states every value; defaulted_attribute: the plan does not know a value until apply, or the change takes it out, so a stated default stands in.
4 parts wait for a value the plan does not hold: costroid infra usage --plan plan.json writes a usage file with a line for each.
```

Each line is one charge. `UNIT PRICE` is the provider's list price in USD, and the month has its own hours: 744 in December. The last column says what the figure rests on, and the line under the table explains the words it holds. Here the value that Terraform does not know until apply is the Availability Zone. A third word, `assumed_usage`, means that you or a stated assumption gave a quantity. [Quality](#quality) has the full meaning.

`left out` is a charge that depends on use, which no plan states. Standard error names each with its unit price and the key that adds it, on one line for all the resources it holds for:

```text
costroid: aws_nat_gateway.main, data processed, is left out: data_processed_gb is not set in the usage file, so the quantity is not known; the price is USD 0.052 per unit GB
```

Write the ones that matter to you in `costroid-usage.yaml`, in the directory you run the command from or beside the plan. The command on the table's last line [writes that file for you](#write-the-usage-file), with every key the plan asks for. Here one key is enough:

```yaml
version: 1
resources:
  aws_nat_gateway.main:
    data_processed_gb: 500
```

The same `costroid infra estimate` then prices 500 GB through the gateway:

```text
aws_nat_gateway.main  data processed       500 GB        USD 0.052    USD 26.00   defaulted_attribute
USD 161.102 a month for 2026-12 (744 hours): the change adds USD 161.102 to the USD 0.00 before it, from price bundle 0b1de62dcc2918d0.
```

Where both places hold a file, the one in the directory you run the command from is read. Standard error names the file, and so does the comment on a pull request.

### Write the usage file

You need not look the keys up. One command writes `costroid-usage.yaml`, or the file `--usage` names, with a line for each key the plan's resources ask for. Where the estimate already reads one beside the plan, the command adds to that one:

```sh
costroid infra usage --plan plan.json
```

It gives no key a value. For a plan with one VPC endpoint, it writes:

```yaml
version: 1
resources:
  # Priced without these keys: endpoint hours.
  aws_vpc_endpoint.logs:
    # The data the endpoint processes in a month, in both directions. In GB, at USD 0.012 a month
    # for one more. Empty: left out of the figure.
    data_processed_gb:
```

Fill in the keys you know and run `infra estimate` again. An empty key states nothing: the estimate still names its part as left out, or says what it assumes.

To have the action read the file too, commit it at the repository's root, wherever your Terraform is. The action reads no other place, and says nothing of a file it did not find. With Terraform in `infra`, run both commands from the root, as `costroid infra usage --plan infra/plan.json`.

In an entry, the words that pick a price of the whole resource come first, such as the operating system, then the numbers whose next unit costs the most. A word that only serves one number, such as the Region its data goes to, stands below that number. An entry whose keys are all explained at an earlier one says so once. The first line the command prints names the three keys that cost the most. The prices beside the keys are those of the bundle on the day the file was written. They only put the keys in order: the estimate reads its own bundle. Without `--prices`, it reads the prices [an estimate kept today](#without-a-price-build-of-your-own), and states no price when there are none.

Run the command again when the plan changes. It adds the keys that are new and changes no line that is there, so your values and comments stay. On stderr, it names each entry and key the plan no longer asks for, which you can remove. It adds no line to a file whose entries are written in braces, such as `{data_processed_gb: 500}`, and says so.

The resources that `count` or `for_each` makes from one block share an entry when they ask for the same keys, such as `aws_vpn_connection.shops[*]`. A key that only takes the place of a value the plan states, such as the node count of a group with a fixed size, is not in the file; the table of [The usage file](usage-file.md) lists every key. Without `--platform-url`, the command makes no network call. It writes no value the plan marks as sensitive.

### Fill it from your bill

Last month's bill already holds how many gigabytes your gateway processed. With your bill on Costroid Platform, `infra usage` reads the quantities there and you type none:

```sh
export COSTROID_PLATFORM_TOKEN=costroid_it_...
costroid infra usage --plan plan.json --platform-url https://app.costroid.com
```

```text
3 quantities come from your bill of November 2026 and 3 from similar resources.
```

It writes them at the end of the file, in two sections of their own:

```yaml
# From your bill. costroid infra usage writes these quantities again each time, so do
# not change them here: a value of your own under resources comes first.
billed:
  month: 2026-11
  resources:
    aws_nat_gateway.main:
      cross_zone_gb: 19
      data_processed_gb: 812.4
      internet_egress_gb: 96.5
# For resources no bill knows yet: the middle value of others of their kind.
typical:
  month: 2026-11
  resources:
    aws_nat_gateway.second:
      cross_zone_gb: {middle: 15, of: 4}
      data_processed_gb: {middle: 640, of: 4}
      internet_egress_gb: {middle: 88.2, of: 4}
```

- **`billed`** holds the resources that are there already. The bill counts what the provider charges, such as requests in blocks of 10,000, and a key counts what you would. So a value is the one at which Costroid's own estimate has the bill's quantity.
- **`typical`** holds the resources the change creates, which no bill knows. A value is the middle one of the other resources of the same kind on your bill, and `of` says how many there are. With fewer than three, the key stays empty.

The month is the newest one that has ended and whose bill the platform holds whole. A run says when the provider can still change that bill. Run the command again each month: it writes both sections anew. To state a value of your own, write it under `resources`, where it comes before the bill's. When the two differ, a run names both.

A key stays empty when the bill gives it no single value, and stderr says why for the first ten: the bill holds nothing at that price, two keys are billed at one price, or several values give the same quantity. A resource that began within the month gets no value, since its quantity is not a month's. When the platform cannot be read, the file keeps what it has, and a warning says so.

The estimate says which quantities are the bill's. A row's `ChargeDescription` names each:

```text
data_processed_gb is 812.4, from your bill of 2026-11
data_processed_gb is 640, the middle value of 4 similar resources on your bill of 2026-11
```

The comment, and the table on the terminal, count them:

```markdown
9 quantities come from your bill of November 2026 and 1 from similar resources.
```

The command sends the ids of the plan's resources and of their prices to `POST /usage-readings` of [`integration/v0.13`](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.13#the-usage-reading). It sends nothing else of the plan, and gets quantities back and no amount. Two things to know before you use it:

- **The token reads the quantities of your whole bill.** Create it on Costroid Platform with the scope `usage:read`, which it holds alone. Use it on your own machine, or in a scheduled run of the default branch. Never give it to a job a pull request starts, whose code could read it: there the command refuses to run.
- **The file shows how much you use.** It holds quantities, and no id of the bill and no amount. Leave it out of a public repository if that is not for everyone to read.

### Fill it once a month

[`recipes/github-usage-from-bill.yml`](../recipes/github-usage-from-bill.yml) runs the command for you. On the tenth of each month it plans your default branch, reads the bill, and opens a pull request with the new `costroid-usage.yaml`. You read the change and merge it.

It needs five things:

1. Copy the recipe to `.github/workflows/costroid-usage.yml` on the default branch. Set `TF_DIRECTORY` to the directory of your configuration.
2. Make a GitHub environment named `costroid-usage`, under Settings, Environments. Under "Deployment branches and tags", let it admit the default branch alone.
3. Create an integration token on Costroid Platform with the scope `usage:read`, and keep it as the secret `COSTROID_USAGE_TOKEN` of that environment. A secret of the repository would not do: whoever can push a branch can change a workflow there to read it.
4. Set the repository variable `COSTROID_PLATFORM_URL`, and the two secrets of the plan step to a cloud credential that can only read. The recipe that [prices a plan on each pull request](#price-a-plan-with-no-agent) uses the same two.
5. Under Settings, Actions, General, turn on "Allow GitHub Actions to create and approve pull requests". GitHub leaves it off in a personal repository, and an organization decides for its own.

Then start it once by hand from the Actions tab, for the first file.

- **One job reads and another writes.** The first job holds the cloud credential and the bill's token, each in its own step, and can only read the repository. The second can write, holds neither, and runs none of your code.
- **One pull request a month.** Its branch is `costroid/usage-2026-11`. When the branch is there already, a run changes nothing and says so, so an edit of yours on it stays.
- **No change, no pull request.** That is so when the platform does not hold the newest month whole yet, or could not be read. The run's log says which. Start the workflow by hand once the bill is there.
- **The check waits for you.** GitHub holds the workflows of a pull request that a workflow opened. Choose "Approve workflows to run" on it to see the estimate with the new quantities ([GitHub's page on the token](https://docs.github.com/en/actions/concepts/security/github_token), read 2026-10-30).

### When Terraform cannot plan

- **AWS.** Without credentials, the provider stops before it plans. The five settings in the `provider` block above let it plan new resources with no account. A configuration that looks something up in AWS, or that has a state to refresh, still needs credentials.
- **Azure.** The provider signs in as it starts, so run `az login` first. The prices need no sign-in.
- **Google Cloud.** `access_token = "none"` in the `provider` block lets it plan new resources with no account.

`terraform show -json` also writes a file for a plan that failed, and that file names no resource. Costroid refuses it, and exits 125.

### What a change adds

Plan against the state of what already runs, and the plan holds both sides. The line under the table then states the month after the change, what the change adds or takes off, and the month before it. The pull request's comment opens with what it adds or takes off, and [`policy.infrastructure_increase`](#hold-what-a-change-adds) holds that to an amount.

Nobody knows what the change does to a part that has a price on one side of it only, such as a server that moves to a type the price list does not hold. Neither line reads such a part as money added or saved. Both say what the change does to the rest, and where nothing else moves they say that it is not known:

```text
USD 309.124 a month for 2026-12 (744 hours): what the change does to the USD 383.524 before it is not known, from price bundle 379f0e4c3e4e71a7. The difference, USD 74.40, is of parts with a price on one side of the change only.
```

Where a change leaves nothing in the plan with a price, the estimate has no row. The comment then says [what stood before the change](policy.md#nothing-has-a-price-after-the-change), and names the resources.

The month before the change is the month of what stood then. An Auto Scaling group takes its price from its launch template, and an ECS service from its task definition. Before the change, each is priced from the one it used then, as it was then, also when the change edits or deletes it.

The month after the change is the month of what is used then, which can be the old version:

- A group that names version `1` of its launch template stays on it when the template changes. So does one that names no version, or `$Default`, until `update_default_version` or `default_version` moves the default. The group costs the same before and after.
- A group on `$Latest`, or on the template's `latest_version`, follows the change.
- A service that ignores changes to its `task_definition` stays on the old revision, which its ARN in the state names.

A plan states the newest version, and the one before it where the change makes a new one. A resource on any other version is named and has no figure.

The configuration in a plan is the one after the change. What a resource used before is read from the ids, the ARNs and the names in the state. Where they do not tell, the part has no price before the change. The comment then names it among [those the increase leaves out](#hold-what-a-change-adds).

A resource that a `removed` block forgets with `destroy = false` goes on running, so it stays in the month after the change. When the same change makes it again, the old one is `aws_instance.web (kept)`. So is one that a replacement leaves in the cloud, such as a log group with `skip_destroy`.

The use stated for `aws_cloudwatch_log_group.app` is of the group that stands there today. When the change replaces the group and leaves the old one, `aws_cloudwatch_log_group.app (kept)` goes on with that use, and the new group takes it too. A plan does not tell how much of the use moves. Where the old one takes no more data, say so under an address of its own in [the usage file](usage-file.md):

```yaml
version: 1
resources:
  aws_cloudwatch_log_group.app:
    ingested_gb: 100
    stored_gb: 500
  aws_cloudwatch_log_group.app (kept):
    ingested_gb: 0
```

A volume or a disk can stay when its server goes, and its cloud goes on billing it. When the change removes or replaces the server, the volume stays in the month after the change as a line of its own, such as `aws_instance.web volume /dev/sdf (kept)`. A new server whose block says the same gets a volume beside it. Each provider has its own default:

| Server | Its volume stays |
| ------ | ---------------- |
| `aws_instance`, `aws_spot_instance_request` | Where `delete_on_termination` is `false` in the block of the volume |
| `azurerm_virtual_machine` | Unless `delete_os_disk_on_termination`, or `delete_data_disks_on_termination` for a data disk, is `true` |
| `azurerm_linux_virtual_machine`, `azurerm_windows_virtual_machine` | The OS disk, where the `features` of the provider set `delete_os_disk_on_deletion` to `false` |
| A VM written as the body of a call to Azure, with azapi, azure-native, Bicep or ARM | The OS disk, unless its `deleteOption` is `Delete` |
| `google_compute_instance`, `google_compute_instance_from_template` | The boot disk, where its `auto_delete` is `false` |

A removed VM has no block that names its `azurerm` provider. When the plan holds several and they do not agree, the OS disk is named and the figure takes it off.

An Auto Scaling group, an EKS node group or a managed instance group can have a template that keeps the volumes of its instances. The plan does not list these volumes. A change that removes the group, makes it smaller or gives it another template says that they may stay, with no figure. So does one that removes servers of a managed instance group whose stateful disks or static external addresses have a `delete_rule` that keeps them.

Some resources stay whole when they are destroyed, and cost the same after the change:

- One of Google whose `deletion_policy` is `ABANDON`.
- A version of App Engine whose `noop_on_destroy` is `true`.
- An `aws_cloudwatch_log_group`, `aws_dx_connection`, `aws_lambda_function` or `aws_lambda_provisioned_concurrency_config` whose `skip_destroy` is `true`.
- The instances of an `aws_ec2_fleet` or an `aws_spot_fleet_request`, unless it is told to terminate them. That is not the default.
- An `aws_shield_subscription`, which runs to the end of its year.

Other charges outlast a resource and no plan sizes them, such as the final snapshot of a database, the objects of a bucket or the snapshots that a schedule took of a disk. The estimate names each in one sentence and gives no figure. [`left.yaml`](../internal/infra/mappings/left.yaml) lists most of them, each with the page or the provider release that says so. The backups of an Azure VM stay where the `recovery_service` features of the provider keep them, so the estimate reads those too.

An instance that is replaced costs what it ran with in the month before, also where the change takes the `ebs_block_device` out of the file. A volume made from a snapshot that the file does not state can be one that the image maps. Where the plan [holds the image](priced-resources.md#the-image-of-an-instance), the image tells whether the new instance has it again. Elsewhere the plan does not say so, and the volume is named.

### What a change does to the price of use

A function has no monthly charge, so twice the memory adds nothing to the month. It still makes each millisecond cost twice as much. The estimate says so with no usage file, because that holds however often the function runs. The comment on a change that doubles the memory of one function, and moves one table to the infrequent-access class, opens with it:

```markdown
**Infrastructure, estimated: the change does not move the month, USD 0.00 for 2026-12. The use of 2 resources costs from 57.1% less to 100% more. No infrastructure limit is set, so this estimate asks nothing of you.**
```

The folded section says which use it is, by its [usage key](usage-file.md#every-key). The command prints the same on standard error:

```markdown
At the same use, the change moves what a unit of it costs, and no figure here holds that:

- `average_duration_ms` of `aws_lambda_function.resize` costs 100% more.
- `write_request_units` of `aws_dynamodb_table.orders` costs 33.3% more.
- `read_request_units` of `aws_dynamodb_table.orders` costs 25% more.
- `storage_gb` of `aws_dynamodb_table.orders` costs 57.1% less.
```

The estimate prices each resource that the change edits or replaces twice, before the change and after it, with the same use on both sides.

- `up to 100% more` is the most that the whole use of a resource can cost more. How much it is depends on the mix: a function that runs for a short time pays mostly for its runs, which cost what they did.
- `has a new cost for its use` is a use that cost nothing before, as the requests of a table that moves from capacity to requests.
- `fargate_task_hours` of an `aws_ecs_task_definition` is the use of a task that no service runs, as one that a schedule starts. Twice the CPU and memory reads `costs 100% more` there. Where a service runs the task, the change is in the figure. `fargate_job_hours` of an `aws_batch_job_definition` is the same for a Batch job.
- `35.9% to 47.1% more, depending on how much is used` is where a price falls with volume, and not at the same volume before the change and after it. The two are the least and the most, over uses that cost up to 10,000 a month in the estimate's currency. A change can cost more at first and less later, as `from 30.4% less to 85% more`.
- Where the use decides how far the price moves in another way, the line says that and states no share.
- A use that the usage file states is in the figure, and has no line here.
- [`policy.infrastructure_increase`](#hold-what-a-change-adds) holds amounts, so it does not count these shares. State the use in [the usage file](usage-file.md) to have it count them.

## Estimate a Bicep or ARM deployment

A team that deploys Azure with Bicep, or with ARM templates, needs no Terraform. Azure's own `what-if` compares the file with what runs and changes nothing, and the estimate reads its answer.

You need Azure's CLI, `az`, and a resource group you can deploy to. Where you can only read, [an identity that can only read](#make-an-identity-that-can-only-read) says what to add. This `main.bicep` adds a second instance to an App Service plan that runs, and a Redis cache:

```bicep
param location string = resourceGroup().location

// Runs on one instance today.
resource plan 'Microsoft.Web/serverfarms@2024-11-01' = {
  name: 'shop-plan'
  location: location
  kind: 'linux'
  sku: { name: 'P1V3', capacity: 2 }
  properties: { reserved: true }
}

resource site 'Microsoft.Web/sites@2024-11-01' = {
  name: 'shop-web'
  location: location
  kind: 'app,linux'
  properties: { serverFarmId: plan.id }
}

resource cache 'Microsoft.Cache/redis@2024-11-01' = {
  name: 'shop-cache'
  location: location
  properties: {
    sku: { name: 'Standard', family: 'C', capacity: 1 }
  }
}
```

```sh
az login
az deployment group what-if --resource-group shop --template-file main.bicep --no-pretty-print > what-if.json
costroid infra estimate --plan what-if.json
```

`--no-pretty-print` makes the answer JSON. Add your parameters with `--parameters`, as you would to deploy. The answer can hold values of your resources, so do not commit it. The estimate prints:

```text
RESOURCE                        PART                    QUANTITY    UNIT PRICE  MONTHLY      QUALITY
Microsoft.Cache/redis.cache     cache                   744 Hours   USD 0.159   USD 118.296  complete
Microsoft.Web/serverfarms.plan  instance hours          1488 Hours  USD 0.163   USD 242.544  complete
Microsoft.Web/serverfarms.plan  internet data transfer                                       left out
Microsoft.Web/serverfarms.plan  other data transfer                                          left out

USD 360.84 a month for 2026-12 (744 hours): the change adds USD 239.568 to the USD 121.272 before it, from price bundle 379f0e4c3e4e71a7.
```

The unit prices of this example are made up. Yours are Azure's list prices of the day. The change adds USD 239.568 a month here: the cache and the second instance. The site `shop-web` runs on the plan and has no charge of its own.

A resource is called by its type and its symbolic name in the file, and [the usage file](usage-file.md) takes the same name. A template with no symbolic names gives the type and the resource's own name, such as `Microsoft.Web/serverfarms/shop-plan`.

The other scopes work the same way: `az deployment sub what-if`, `az deployment mg what-if` and `az deployment tenant what-if`, with their usual flags.

### What is read from a what-if

Costroid prices [the Azure types of the `azapi` table](priced-resources.md#azure-resources-of-the-azapi-provider), in any API version, and names every other type as not priced.

| What-if says | In the estimate |
| ------------ | --------------- |
| `Create`, `Modify` | The month before the change and after it |
| `NoChange` | The month's cost. The change adds nothing |
| `Delete`, in complete mode | A cost that goes away |
| `Ignore` | Left out, and counted on standard error: the resource is not in the deployment |
| `Deploy`, `Unsupported`, or a change that only may happen | Named as not priced, with the reason |

- **A value only the deployment knows**, such as a secure parameter that picks the size, is named. It never counts as zero.
- **A module** is priced resource by resource, because what-if opens it. One from a template spec that it did not open is named. What-if stops at 500 nested templates, 800 resource groups or 5 minutes, and says `Ignore` of the rest.
- **A what-if that failed** is refused, and the command exits 125. Azure's reason can quote your values, so Costroid does not repeat it.
- **A deployment stack** has a what-if of its own, which is not read.

## Estimate a CloudFormation, SAM or CDK stack

A team that deploys AWS with CloudFormation, SAM or the CDK needs no Terraform. CloudFormation compares a template with the stack that runs and writes the difference as a change set, which changes nothing until someone executes it. The estimate reads the change set.

You need AWS's CLI, `aws`, version 2, and credentials that can create a change set. Save this as `template.yaml` in an empty directory. It is a server with its disk and its address, and a secret:

```yaml
Resources:
  Web:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: m7i.large
      ImageId: "{{resolve:ssm:/aws/service/ami-amazon-linux-latest/al2023-ami-kernel-default-x86_64}}"
      BlockDeviceMappings:
        - DeviceName: /dev/xvda
          Ebs: { VolumeType: gp3, VolumeSize: 50 }

  Address:
    Type: AWS::EC2::EIP
    Properties: { InstanceId: !Ref Web }

  ApiKey:
    Type: AWS::SecretsManager::Secret
```

```sh
set -- --stack-name shop --change-set-name costroid
aws cloudformation create-change-set "$@" --change-set-type CREATE --template-body file://template.yaml
aws cloudformation wait change-set-create-complete "$@"
aws cloudformation describe-change-set "$@" --include-property-values --output json > change-set.json
aws cloudformation get-template "$@" --template-stage Processed --output json >> change-set.json
costroid infra estimate --plan change-set.json
```

`--include-property-values` has the change set state the properties of each resource. Without them there is nothing to price, and the command says so. The template after the change set tells which resource another one names, such as the server of an address. Both can hold values of your resources, so do not commit the file. The estimate prints:

```text
RESOURCE      PART                 QUANTITY      UNIT PRICE  MONTHLY    QUALITY
shop/Address  address in use       744 Hours     USD 0.006   USD 4.464  complete
shop/ApiKey   secret               1 Secrets     USD 0.50    USD 0.50   complete
shop/ApiKey   requests                                                  left out
shop/Web      compute              744 Hours     USD 0.10    USD 74.40  defaulted_attribute
shop/Web      root volume          50 GB-Months  USD 0.08    USD 4.00   defaulted_attribute
shop/Web      internet egress                                           left out
shop/Web      other data transfer                                       left out

USD 83.364 a month for 2026-12 (744 hours): the change adds USD 83.364 to the USD 0.00 before it, from price bundle 379f0e4c3e4e71a7.
```

The unit prices of this example are made up. Yours are AWS's list prices of the day, in the stack's own Region.

A change set for a new stack leaves an empty stack behind, in the status `REVIEW_IN_PROGRESS`. Take both away:

```sh
aws cloudformation delete-change-set --stack-name shop --change-set-name costroid
aws cloudformation delete-stack --stack-name shop
```

For a stack that runs, write `--change-set-type UPDATE`, and delete the change set alone when you are done. Add `--parameters` and `--capabilities` as you would to deploy, and `--include-nested-stacks` when the template has stacks in it.

- **SAM:** After `sam build`, `sam deploy --no-execute-changeset` makes the change set and prints its ARN. Give that as `--change-set-name` to the last three `aws` commands, with no `--stack-name`.
- **The CDK:** `cdk deploy --method=prepare-change-set --change-set-name costroid` makes one for each stack. Run the last three `aws` commands for each, and write them all to one file.

### What is read from a change set

Costroid prices more than 200 types of CloudFormation with the prices of the `aws` provider's types in [What the estimate prices](priced-resources.md), so `AWS::EC2::NatGateway` costs what an `aws_nat_gateway` does. It knows more than 460 others that have no charge of their own, and names every other type as not priced.

A resource is called by its stack and its logical ID, as `shop/Web`, one of a nested stack by both stacks, as `shop/Jobs/Worker`. [The usage file](usage-file.md#cloudformations-own-types) takes the same name, and the resource's type.

| Change set says | In the estimate |
| --------------- | --------------- |
| `Add`, `Modify`, `Dynamic` | The month before the change and after it |
| `Remove` | A cost that goes away. With `DeletionPolicy: Retain` it stays, and the estimate says so |
| `Import`, `SyncWithActual` | The month's cost. The change adds nothing |
| A replacement that keeps the old resource | Both: the new one, and the old one as `shop/Data (kept)` |

- **A change set lists the resources that change.** The month's cost is theirs. The estimate leaves out what stays as it is, and says so on standard error, in its total and in the comment. A budget for the month can fail on such an estimate and [never pass on it](#the-policy). A new stack changes in every resource, so its estimate is whole. One that a condition of the template leaves out does not change that, unless the condition reads a value AWS hides, such as a parameter with `NoEcho`. The estimate is not called whole then, and a line on standard error names the stack, the parameter and each resource it leaves out.
- **A resource that changes can take its price from one that stays.** An ECS service costs what its task definition asks for, an Auto Scaling group what its launch template does, and an Aurora instance has another price in an I/O-Optimized cluster. Costroid reads the one that stays from the template after the change set, with the stack's parameters, mappings and conditions, and adds it to no figure. Without the template, or where another function sets the value, the part it decides is named or takes a stated default.
- **A change set states no version numbers of a launch template.** A group follows the change when its template takes the version with `!GetAtt Template.LatestVersionNumber`. With a number, or with the default version, the change set does not tell what that version holds, so the group is named and has no figure.
- **A value only the deployment knows**, such as an instance type from the Parameter Store, is named. It never counts as zero.
- **A property you take out of the template.** AWS does not say whether the resource keeps the value it had. The month after the change has the default, and its quality is `defaulted_attribute`, with the property in the reason: `the change takes out Properties.Iops, so a default stands in for it`. To be sure of the figure, state the value you want.
- **A nested stack** has a change set of its own, which `--include-nested-stacks` makes. The one of the stack around it names it as `ChangeSetId`. Describe it too, by that ARN, and write it to the same file. One that is not in the file is named.
- **Several stacks** go in one file, one after the other. One that has no change beside others that do is left out.
- **A change set that holds no change** has nothing to price. The command says so and exits 0.
- **A change set that failed** is refused, and the command exits 125. AWS's reason can quote your parameters, so Costroid does not repeat it.
- **SAM's resources, macros and modules** are priced as what AWS makes of them, since a change set lists that.
- **A custom resource** has no charge of its own. What its function makes is not in the change set.

## Estimate a Pulumi stack

A team that writes its infrastructure in Pulumi needs no Terraform. `pulumi preview` runs the program, compares what it asks for with the stack, and changes nothing. The estimate reads the preview, so the language of the program makes no difference.

You need Pulumi's command, `pulumi`, and credentials that can read your cloud. This first stack keeps its state in the directory you run it in, so it needs no Pulumi account. Save this as `Pulumi.yaml` in an empty directory. It is a server with its disk and its address, and a secret:

```yaml
name: shop
runtime: yaml
config:
  aws:region:
    value: eu-central-1
resources:
  web:
    type: aws:ec2:Instance
    properties:
      instanceType: m7i.large
      ami:
        fn::invoke:
          function: aws:ssm:getParameter
          arguments:
            name: /aws/service/ami-amazon-linux-latest/al2023-ami-kernel-default-x86_64
          return: insecureValue
      rootBlockDevice:
        volumeType: gp3
        volumeSize: 50
  address:
    type: aws:ec2:Eip
    properties:
      instance: ${web.id}
  api-key:
    type: aws:secretsmanager:Secret
```

```sh
export PULUMI_BACKEND_URL="file://$PWD" PULUMI_CONFIG_PASSPHRASE=
pulumi stack init dev
pulumi preview --json --show-sames > preview.json
costroid infra estimate --plan preview.json
```

`--show-sames` lists the resources that stay as they are. Without it the estimate has only those that change, and cannot price a part that one of the others decides. The estimate prints:

```text
RESOURCE                            PART                 QUANTITY      UNIT PRICE  MONTHLY    QUALITY
aws:ec2:Eip::address                address in use       744 Hours     USD 0.006   USD 4.464  complete
aws:ec2:Instance::web               compute              744 Hours     USD 0.10    USD 74.40  defaulted_attribute
aws:ec2:Instance::web               root volume          50 GB-Months  USD 0.08    USD 4.00   defaulted_attribute
aws:ec2:Instance::web               internet egress                                           left out
aws:ec2:Instance::web               other data transfer                                       left out
aws:secretsmanager:Secret::api-key  secret               1 Secrets     USD 0.50    USD 0.50   complete
aws:secretsmanager:Secret::api-key  requests                                                  left out

USD 83.364 a month for 2026-12 (744 hours): the change adds USD 83.364 to the USD 0.00 before it, from price bundle 379f0e4c3e4e71a7.
```

The unit prices of this example are made up. Yours are the list prices of the day, in the region of the stack.

In a project of your own, leave out the `export` line and the `init` line, and select the stack with `pulumi stack select`.

### Before you share a preview

The preview file holds the properties of every resource. Pulumi writes `[secret]` in place of a value your program or the provider marks as a secret. Anything else is in the file as it is: a password a program takes from `config.require`, or writes into a server's user data, stands there in plain text. So:

- Do not commit the file, and do not upload it as an artifact of a build.
- Never add `--show-secrets` to the command.
- If you find a secret in the file, read it with `config.requireSecret`, or wrap it in `pulumi.secret`.

Costroid prints no value of a property that it does not price by, and no message of the preview, which can hold what your program prints. A price that waits on a secret is named and left out.

### What is read from a preview

Costroid reads the five providers of Pulumi's below. Their types get the prices of the Terraform types that make the same thing, in [What the estimate prices](priced-resources.md), so an `aws:ec2:NatGateway` costs what an `aws_nat_gateway` does.

| Provider | Version | Types with a price | Types with no charge of their own |
| -------- | ------- | ------------------ | --------------------------------- |
| `aws` | 7.58.0 | more than 260 | more than 750 |
| `azure` | 6.40.2 | more than 170 | more than 600 |
| `gcp` | 10.6.0 | more than 170 | more than 840 |
| `azure-native` | 3.32.2 | more than 150 | more than 380 |
| `aws-native` | 1.89.0 | more than 210 | more than 420 |

The version is the one whose schema the names come from. Another version of the provider is read the same way, and a property it names otherwise counts as not stated. Resources of any other provider, such as `docker-build` or `kubernetes`, are named as not priced.

A resource is called by its type and its name, as `aws:ec2:Instance::web`. The components around it stand in front where two would have the same name, and the project and the stack, as `shop/dev/`, where the file holds several stacks. [The usage file](usage-file.md#pulumis-own-types) takes the same name, and the resource's type.

| Preview says | In the estimate |
| ------------ | --------------- |
| `create`, `update`, `same` | The month before the change and after it |
| `delete` | A cost that goes away. With `retainOnDelete` it stays, and the estimate says so |
| `replace` | The old cost before the change, the new one after. With `retainOnDelete`, both after it: the old one as `aws:ebs:Volume::data (kept)` |
| `import` | The month's cost. The change adds nothing |
| `read`, or a stack reference | Nothing: another stack or person owns it |

- **A value only the update knows** is named. It never counts as zero.
- **The region** comes from the resource, then from its provider, then from the configuration of the stack, as `aws:region`.
- **A property you take out of the program** can stay in the cloud. The `aws`, `azure` and `gcp` providers keep a value that the cloud also fills in, such as the IOPS of a gp3 volume, and the preview does not mention it. Costroid reads it from the state, so both months have it. With `aws-native` and `azure-native` the change takes the property away, and the month after it has the default. Azure [resets such a property to its default](https://learn.microsoft.com/en-us/azure/azure-resource-manager/templates/deployment-modes). AWS does not say what it does, so with `aws-native` the quality is `defaulted_attribute`, and the reason names the property.
- **A component** has no cost of its own. The resources in it do.
- **A resource with `protect`** is priced as any other.
- **Several stacks** go in one file, one preview after the other.
- **A preview made without `--show-sames`** lists only the resources that change. The total and the comment then say `for the resources that change`, and a budget for the month can fail on them and [never pass](#the-policy). What the change adds can lack a part whose price a resource that stays decides, such as the task definition of an ECS service. Standard error names it.
- **A preview that ended in an error** is priced for what it lists, and the total and the comment say `for part of the resources`. Neither a budget for the month nor [a limit on what the change adds](#hold-what-a-change-adds) can pass on it. One that lists nothing is refused, and the command exits 125.
- **A saved plan or a stack export** is not a preview, and is refused by name.

## Estimate a Terraform plan

```sh
terraform plan -out=plan.bin
terraform show -json plan.bin > plan.json
costroid prices build --for-plan plan.json --out prices
costroid infra estimate --plan plan.json --prices prices --out costroid-rows.jsonl
```

`tofu show -json` writes the same plan. Without `--out`, `infra estimate` prints the table and the month's figure before and after the change. With `--out`, as above, it prints no table: it adds one row for each priced part to the end of the rows file, after the agent's rows, for the report to read.

`prices build --for-plan` reads the plan as the estimate will, and builds only the prices its resources need: for a plan of instances in eu-central-1, that region's price lists of EC2, of VPC, which states public IPv4 addresses, and of data transfer. A plan of Azure resources, or of both, gets Azure's prices the same way, from the Retail Prices API. A plan with a subnet in a Local Zone of such a region also gets the Local Zone's prices of the same services, so a resource whose zone the plan does not know is priced as the next sections say. The same bundle serves later plans that need no other prices.

With `--prices`, `infra estimate` reads only the plan, the usage file and the bundle, and makes no network call. A plan that needs no price gets no bundle, and `infra estimate` then says what each resource is and exits 0. When it knows every resource, and none has a charge of its own, [the estimate is zero](#a-plan-that-costs-nothing). For any other plan, a `--prices` directory that holds no bundle ends the command with 125.

| Flag                       | What it does                                                                                                     |
| -------------------------- | ---------------------------------------------------------------------------------------------------------------- |
| `--plan FILE`              | The plan, as `terraform show -json` or `tofu show -json` writes it, the answer of [a Bicep or ARM what-if](#estimate-a-bicep-or-arm-deployment), [a CloudFormation change set](#estimate-a-cloudformation-sam-or-cdk-stack), or [a Pulumi preview](#estimate-a-pulumi-stack). Or [a directory](#a-directory-of-plans) that holds several |
| `--prices DIR`             | A bundle `costroid prices build` wrote, or the `--out` of a build. [`docs/prices.md`](prices.md) describes it    |
| `--out FILE`               | The rows file the rows are added to. Without it, a table goes to standard output                                |
| `--usage FILE`             | The usage file. Without it, `costroid-usage.yaml` in the working directory, or else the one beside the plan       |
| `--at TIME`                | A moment of the month to price, such as `2026-12-15T12:00:00Z`. Now unless given                                 |
| `--trust-key FILE`         | The public key the bundle must be signed with. An unsigned bundle is then refused                                |
| `--source NAME`            | `costroid/cost_source` of the rows. `infrastructure` unless given                                                |
| `--optional`               | With `--out`, when the plan's file is not there, add no rows, say why and exit 0                                 |
| `--project NAME`           | The project the plan is of, for [a report of several projects](#several-estimates-in-one-rows-file). |
| `--replace`                | With `--out`, make the file hold this estimate alone. |
| `--billing-account ID`     | `BillingAccountId` of every row                                                                                  |
| `--tag`, `--focus-profile` | As for the agent's rows                                                                                           |

### A directory of plans

`--plan` also takes a directory. Each plan's JSON in it is a project of its own, and one set of prices serves them all:

- **Its name.** A `plan.json` or `tfplan.json` is named after the directory it lies in, and any other file after its own path. A plan at the top is `root`. Terragrunt puts the reference it planned at in front, as in `@HEAD/live/prod/app/tfplan.json`, and the name leaves it out. The comment names the project beside each resource, also where the directory holds one plan alone.
- **Its usage file.** `--usage`, or `costroid-usage.yaml` in the working directory, holds for all of them. With neither, the one in the directory of the project's name is read.
- **A plan that is missing.** Where the directory holds the JSON of [Terragrunt's run report](https://docs.terragrunt.com/features/stacks/run-report), a unit that failed is noted as missing. A report of no unit says that there was nothing to plan. A directory with neither a plan nor a report ends the command with 125, or adds no rows with `--optional`.
- **A plan that cannot be read.** The others are priced, and the note names it. The command ends with 125, unless `--optional` is set.

`costroid prices build --for-plan` takes the same directory. `--project` names one plan, so it takes none.

### Without a price build of your own

```sh
costroid infra estimate --plan plan.json
```

With no `--prices`, the command reads the public price lists for what the plan needs, as `prices build --for-plan` does, and then prices the plan. The plan stays on your machine: the price lists are asked for services and regions. Google Cloud's prices still need [your own key](#make-a-google-api-key).

It keeps the prices in your user cache directory, under `costroid/prices`, and says on standard error where: on Linux in `$XDG_CACHE_HOME` or `~/.cache`, on macOS in `~/Library/Caches`, on Windows in `%LocalAppData%`. Until the day ends in UTC, each estimate that needs the same prices reads them there. `costroid infra usage` reads them too, and builds none.

When a price list does not answer, the command reads the same prices from the last day it kept them, up to a week back, and warns which day that is. It removes older ones when it builds.

Set `COSTROID_PRICE_LIST` to read a mirror of AWS's price list, or one of each provider: `aws=http://127.0.0.1:8080,azure=http://127.0.0.1:8081`. In a pipeline, name the prices with `--prices`, as [the action](#price-a-plan-in-the-action) does, so each run reads the ones you chose.

### A plan that leaves resources out

A plan made with `-target` holds some of the configuration's resources, and so does one that ended in an error or defers a change. Their month is not the whole month. The total, the comment and the check's title then say `for part of the resources`, and [a budget for the month](#the-policy) can fail on them and never pass. What such a plan adds can be more than the comment says, because a resource it leaves out may change too. So [a limit on what the change adds](#hold-what-a-change-adds) can also fail on them and never pass. An Azure what-if that gave warnings is read the same way.

Costroid takes this from the file and guesses nothing:

- Terraform 1.8 and later states in each plan whether it is complete.
- OpenTofu does not, and neither does an earlier Terraform. In their plans, a resource that runs today and has no action was left out, so the estimate says so. A new resource that `-target` or `-exclude` leaves out is not in the file at all, and the estimate cannot tell.

Plan without `-target` and `-exclude` in the workflow that comments.

### A plan that costs nothing

A plan can hold only resources that have no charge of their own, such as roles, subnets and security groups. When Costroid knows every one of them, the estimate is zero and passes any limit. With `--out`, one row of zero states it, and names the first of the resources.

- **A resource Costroid does not price yet.** With no price beside it there is no estimate, and the comment says so. It is never counted as zero.
- **A resource that costs what its use adds.** Its row is zero as well, and the comment names the usage that would price it.
- **A change set or a what-if of free resources.** It adds nothing, so it passes [a limit on what a change adds](#hold-what-a-change-adds). It does not say what the rest of the stack costs, so a budget for the month stays undecided.

### A plan made of modules

A module is priced as if its resources stood in your own files. Five things need a word.

- **An argument you leave out.** A module hands it to the provider as null, and the plan then says that the value is not known until apply, the same as for a value that a resource makes. The estimate follows the argument through each module call. When everything it is made of is stated in the plan and part of it is null, the argument was left out, and its documented default counts, as an x86 function and a Standard log group do. A local value, a data source, a resource or a function that waits for the apply on the way keeps it not known, and the part is named and not priced. The plan names no functions, so an expression that joins a variable left at null with `timestamp()` or `uuid()` reads as left out.
- **What another module gives.** `module.vpc.private_subnets` is followed to the subnets that module makes, through modules in modules too, so an interface endpoint counts their zones. Of `module.vpc.private_subnets[0]` it counts the one. When `each.value` may name more subnets than the plan tells, the endpoint is priced for those it tells, at `defaulted_attribute`, and the row says so. A plan writes `aws_subnet.private[*].id` and `slice(aws_subnet.private[*].id, 0, 1)` alike until the subnets exist. Such a list is priced for every subnet, at `defaulted_attribute`, and the row says that it may take fewer. `[aws_subnet.private[0].id]` is counted as the one it is.
- **Subnets written by their ids beside others.** Of `subnet_ids = [aws_subnet.a.id, "subnet-0abc"]` on a new endpoint, a plan file tells `aws_subnet.a` alone. The estimate reads the rest from the `.tf` files when the plan is in their directory. A zone it cannot find is asked for in the usage file, and the part is named and not priced. Without the files beside the plan, the endpoint counts the subnets of the plan alone, so write the plan there.
- **A block that `dynamic` makes.** A plan file leaves it out of the configuration and states what comes of it with the resource. The estimate reads it there: the volumes of a server, the indexes of a table or the rules of a web ACL. A volume, an index, a rule, a replica or a node pool that another resource of the plan makes is priced on that resource alone. When `for_each` waits for the apply, the plan does not say how many blocks there will be. The part is then named and not priced, where the plan tells that there is one. It does not for a block that the provider also fills in by itself, such as the volumes of a new server or the indexes of a new table: that plan reads the same as one with no such block, and the estimate names nothing.
- **A launch template named inside a module.** A plan file holds no local values and no dynamic blocks, and the common Auto Scaling and EKS modules name their launch template through one or both. When the group's own module makes exactly one template, the group is priced from it at `defaulted_attribute`, and the row names the template. With two or more in the module, or none, the group is named and not priced. Once the template exists, the plan states its id, and the group is priced from the template with that id.

### What it prices

[What the estimate prices](priced-resources.md) lists each resource type of AWS, Azure and Google Cloud, with what is left out of it.

### Google Cloud

Google's prices need [an API key of your own](#make-a-google-api-key). [Google Cloud](priced-resources.md#google-cloud) says how its resources are priced.

#### Make a Google API key

The key is your own, from a Google Cloud project of yours. Google's prices are read only with it, on your machine or runner.

1. In the [Google Cloud console](https://console.cloud.google.com/), create a project or pick one.
2. Enable the Cloud Billing API (`cloudbilling.googleapis.com`) in it, under **APIs & Services**.
3. Under **APIs & Services**, **Credentials**, create an API key.
4. Restrict the key to the Cloud Billing API, so it can call nothing else.
5. Set it as `COSTROID_GCP_API_KEY` where the build runs: a secret of your CI provider, or your shell. Never commit it.

The Catalog API's prices are list prices in USD. A build sends one request a second at most, under the API's quota of 300 a minute for a project. What the API answers is covered by the [Google APIs Terms of Service](https://developers.google.com/terms), which limit keeping copies of it, so build Google's prices where you estimate and do not pass the bundle on.

### Quality

Every row states its quality, the worst of what its part rests on, in the tag `costroid/estimate_quality`:

| Quality               | What it means                                                                                                                            |
| --------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- |
| `complete`            | Every value came from the plan                                                                                                           |
| `assumed_usage`       | A quantity or a choice came from the usage file, or from the mapping's stated fallback, such as Linux for an instance's operating system |
| `defaulted_attribute` | The plan does not know a value until apply, and the mapping's default stood in for it. An unknown Availability Zone prices in the region |

A part that is not priced is no row. It is named on standard error and in the table, and counted in the comment. A plan whose only figures wait for the usage file gets one row at zero, `fixed monthly charge`, which carries those counts. [An estimate that priced nothing](export.md#an-estimate-that-priced-nothing) says what Costroid Platform gets in its place.

The tag `costroid/price_bundle` names the bundle the row was priced from: its id, then `@sha256:` and the SHA-256 of its manifest. Both tags are defined by [`tags/v0.9`](https://github.com/Costroid/costroid-schemas/tree/main/tags/v0.9), and the rows follow [`focus-row/v0.14`](https://github.com/Costroid/costroid-schemas/tree/main/focus-row/v0.14). A row's `PricingCategory` is `Standard`, or `Dynamic` for a part priced at a Spot price, which FOCUS asks of a price the provider determines and may change; [`docs/export.md`](export.md#the-row-contract) says how a batch to Costroid Platform states it. The row's `ChargeDescription` says the same for people, in one sentence after the resource's address, with the reasons for the quality. No code reads that sentence back: the comment counts qualities from the tag. A semicolon in an address, which a `for_each` key may hold, is written as a comma, so no address can add a note of its own. This row is for an instance whose type the change moves from m7i.large to c7i.large:

```text
resource name aws_instance.app; Estimated from price bundle 5efc0261067a91d0 (manifest sha256 1ac7e91b77917fca9137f70e5c98fcbb4ebcf898b3208547f997ca356b628bf7), quality assumed_usage: operating_system defaulted to Linux; prior monthly cost 76.8; monthly change -14.88
```

### Prices that change with volume

Many prices have steps. The first 10 TB a month that AWS sends to the internet have one price, and the next 40 TB a lower one. The provider adds up the use of more than one resource to find the step, and the estimate does the same for the resources of a plan:

| Provider | Whose use the provider adds up | What the estimate adds up |
| --- | --- | --- |
| AWS | Every account of an organization, for one SKU, which is one price in one Region | Every resource of the plan that pays the price, of any type |
| Azure | A billing profile, for one meter. A meter can serve several regions, as the one for data out of Europe and North America | Every resource of the plan that pays the meter, in any of its regions |
| Google Cloud | A billing account, for one SKU, or a project where the price list says so | Every resource of the plan that pays the SKU, or those of one project |

The resources that stand before the change fill the first steps, and those it adds come after them, each in the order of their addresses. So a new resource never moves the price of one you already have, and what it adds is what the bill grows by. Two prices are the exception, and each resource fills their steps alone: the dashboards of S3 Storage Lens, and the jobs of Google's Database Migration Service, whose page says that it bills by the job.

A plan does not show what else the account runs. The estimate starts at the first step, and a note says so for each resource that pays such a price:

```text
costroid: aws_lb.shop, note on price steps: AWS counts the use of the whole account, and of its organization's other accounts, towards the steps of a price that changes with volume. The estimate counts the resources of this plan together and starts them at the first step. Other use moves the bill to a later step sooner.
```

A free amount is a first step at no price. The estimate either takes it off once for the whole plan, or states the price without it and says so in a note.

### The resource a row prices

Four tags name what a row is an estimate of, so a ledger can find the row of one resource without reading a sentence:

| Tag                           | On                                             | Value                                                                       |
| ----------------------------- | ---------------------------------------------- | --------------------------------------------------------------------------- |
| `costroid/resource`           | Every row that names a resource                | Its address in the plan                                                     |
| `costroid/monthly_change`     | The first row of each resource                 | What the change adds to its monthly cost, below zero when it takes away     |
| `costroid/sku_monthly_change` | Every row whose cost is known on both sides    | What the change adds to the monthly cost at the row's own SKU               |
| `costroid/project`            | Every row, when `--project` names the project  | The project's name                                                          |

The first row of an instance that a change makes smaller, estimated with `--project network`, holds these beside its other tags:

```json
{ "costroid/monthly_change": "-14.88", "costroid/project": "network", "costroid/resource": "aws_instance.app", "costroid/sku_monthly_change": "59.52" }
```

`costroid/monthly_change` is over the parts that have a price before the change and after it, or that the change adds or takes away. It leaves out a part Costroid could not price, and one with a price on one side alone, because nobody knows what the change does to its cost. In an address, a character a comment does not show becomes `?`, and an address past 256 characters is cut and ends in a digest.

[Costroid Platform](export.md#costroid-platform) takes the first two and the last from `integration/v0.12` on.

#### The change at each SKU

A bill charges each SKU on lines of its own, so a resource's change as one figure cannot be put beside it. `costroid/sku_monthly_change` splits it. That instance leaves one size for a smaller one and keeps its disk, and its rows read:

| `SkuMeter` | `ListCost` | `costroid/sku_monthly_change` |
| ---------- | ---------- | ----------------------------- |
| `compute` | 59.52 | 59.52 |
| `root volume` | 2.4 | 0 |
| `compute, no longer used` | 0 | -74.4 |

The third is the row of the SKU the instance leaves: `ListCost` and the quantity are 0, `SkuId` and `ListUnitPrice` are those of the old size, and `SkuMeter` ends in `, no longer used`. A resource the change removes has one such row for each SKU it had. The values of a resource's rows add up to its `costroid/monthly_change`.

A part that had no price before the change has a row without the tag. A part that had one, and has none after the change, has no row and is named among the parts left out. The comment's table and its figures leave the rows of SKUs left out.

[Costroid Platform](export.md#costroid-platform) takes the tag and these rows from `integration/v0.16` on.

### The id on the bill

`ResourceId` is FOCUS's column for the id a provider's bill writes for a resource. A row that knows the id states it, so a ledger can put what a pull request was estimated to cost beside what the bill then says. Each part of a resource states its own: an instance's root volume has another id than the instance.

It is null in these cases:

- The plan does not state the id. A resource the change creates or replaces has none until the apply, and the next plan of the project states it.
- No export and no page of the provider has shown how the bill writes the type. The table below holds the types that one has shown.
- The repository is public, or the CI system does not say who can read it. An id can hold an account number.

No comment on a pull request shows the id.

| Resource type | The id on the bill |
| ------------- | ------------------ |
| `aws_instance` | The instance's id, `i-0abc12345def67890`. A volume has its own, `vol-…`, and detailed monitoring stands under the instance's ARN |
| `aws_ebs_volume` | The volume's id, `vol-…` |
| `aws_ebs_snapshot`, `aws_ebs_snapshot_copy`, `aws_ebs_snapshot_import` | The snapshot's ARN, with the account, which the provider's ARN leaves out |
| `aws_nat_gateway` | The gateway's ARN, made from its id and the ARN of its subnet. Null when the plan does not hold the subnet |
| `aws_rds_cluster`, `aws_docdb_cluster` | An ARN that ends in the cluster's resource id, `cluster-…`, and not in its name |
| `aws_opensearch_domain`, `aws_elasticsearch_domain` | The domain's ARN. |
| `aws_elasticache_replication_group` | The ARN of each node, which ends in `:cluster:` and the node's name, and not the group's. A row states it for a group of one node. |
| `aws_rds_cluster` that is a Multi-AZ cluster | The ARN of each instance for its hours and for Extended Support, so a row states none. |
| `azurerm_postgresql_flexible_server` | The server's id in Azure Resource Manager. |
| `aws_vpn_connection` | The connection's ARN for its hours and addresses, and its bare id, `vpn-…`, for its data |
| `aws_s3_bucket` | The bucket's name |
| `aws_alb`, `aws_apprunner_service`, `aws_cloudfront_distribution`, `aws_cloudwatch_log_group`, `aws_db_cluster_snapshot`, `aws_db_instance`, `aws_docdb_cluster_instance`, `aws_dynamodb_table`, `aws_ec2_transit_gateway_peering_attachment`, `aws_ec2_transit_gateway_vpc_attachment`, `aws_ecr_repository`, `aws_ecrpublic_repository`, `aws_efs_file_system`, `aws_eip`, `aws_eks_cluster`, `aws_elasticache_cluster`, `aws_elb`, `aws_kms_key`, `aws_lambda_function`, `aws_lb`, `aws_opensearchserverless_collection`, `aws_rds_cluster_instance`, `aws_redshiftserverless_namespace`, `aws_route53_zone`, `aws_secretsmanager_secret`, `aws_sfn_state_machine`, `aws_sns_topic`, `aws_sqs_queue`, `aws_transfer_server`, `aws_vpc_endpoint`, `aws_wafv2_web_acl` | The resource's ARN |
| `azurerm_app_configuration`, `azurerm_application_gateway`, `azurerm_container_group`, `azurerm_container_registry`, `azurerm_dns_zone`, `azurerm_express_route_circuit`, `azurerm_fabric_capacity`, `azurerm_key_vault`, `azurerm_kubernetes_cluster`, `azurerm_lb`, `azurerm_linux_virtual_machine`, `azurerm_linux_virtual_machine_scale_set`, `azurerm_log_analytics_workspace`, `azurerm_logic_app_workflow`, `azurerm_managed_disk`, `azurerm_monitor_action_group`, `azurerm_mssql_database`, `azurerm_mssql_elasticpool`, `azurerm_mysql_flexible_server`, `azurerm_orchestrated_virtual_machine_scale_set`, `azurerm_private_dns_zone`, `azurerm_private_endpoint`, `azurerm_public_ip`, `azurerm_service_plan`, `azurerm_servicebus_namespace`, `azurerm_storage_account`, `azurerm_storage_sync`, `azurerm_synapse_spark_pool`, `azurerm_synapse_workspace`, `azurerm_virtual_machine`, `azurerm_virtual_machine_scale_set`, `azurerm_virtual_network_gateway`, `azurerm_windows_virtual_machine`, `azurerm_windows_virtual_machine_scale_set` | The resource's id in Azure Resource Manager. A virtual machine's disk has its own |

A part that the bill charges under a resource no plan states, such as a public address under its network interface, has no id. The forms are those of [FOCUS's public sample data](https://github.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS-Sample-Data), whose names are masked, and the bucket's is from an AWS bill. The queries of [AWS's dashboard for Extended Support](https://github.com/aws-solutions-library-samples/cloud-intelligence-dashboards-framework/blob/f64aeb77b61ac26c3a06975a84ab41a0baaad583/dashboards/extended-support-cost-projection/extended-support-cost-projection.yaml) read a search domain, a cache group's nodes and a Multi-AZ cluster's instances from the Cost and Usage Report. Microsoft states [the id of every Azure resource](https://learn.microsoft.com/en-us/azure/cost-management-billing/automate/understand-usage-details-fields). A bill can spell an id in other letter case, so compare without regard to it.

A [CloudFormation change set](#estimate-a-cloudformation-sam-or-cdk-stack) states no ARN. It states the id that the stack knows a resource by, such as a database's name, and the ARN of the stack, which holds the Region and the account. Costroid makes the resource's ARN of the three, in the form that AWS's own pages give for the type. A change set does not tell the id on the bill for these types, so nothing is asked about them:

| CloudFormation type | Why |
| ------------------- | --- |
| `AWS::RDS::DBCluster`, `AWS::DocDB::DBCluster` | The bill names a cluster by an id that AWS makes |
| `AWS::ElastiCache::ReplicationGroup` | The bill names each node |
| `AWS::EC2::EIP` | The ARN holds the id of the allocation, and a stack names an address by the address |
| `AWS::RedshiftServerless::Namespace` | The ARN holds an id that AWS makes |
| `AWS::EC2::Snapshot`, `AWS::RDS::ClusterSnapshot` | AWS does not say what a stack names one by |
| `AWS::WAFv2::WebACL` for CloudFront | AWS's pages show the ARN of a web ACL of a Region alone |

[Costroid Platform](export.md#costroid-platform) takes the column from `integration/v0.13` on.

### The usage file

A plan does not state how many gigabytes a NAT gateway processes or which operating system an AMI runs. [The usage file](usage-file.md) does. Its page lists [every key](usage-file.md#every-key).

### What changes

A plan that changes or removes resources prices both sides. The first row of each resource states its monthly cost before the change and the change, and a removed resource has rows at zero, [one for each SKU it had](#the-change-at-each-sku), the first of which states both. A resource with no price after the change has no row, so the first row of the file states what all of those cost before it. The comment adds them up: the figure before the change, the change, the parts left out and the rows by quality.

An address longer than 256 characters, which a deep module or a long `for_each` key can make, is cut to 240 characters, then `...#` and the first 12 hexadecimal digits of the SHA-256 of the whole address. Two long addresses that start alike keep names of their own.

### Old prices

A bundle keeps the prices in force on the day it read each price list. The estimate takes the lists the plan is priced from, and compares the oldest of those days with the plan's `timestamp`, or with `--at` when the plan states none. The day a list was published does not count: a list AWS has not changed since September still states today's prices. A mirror's list counts from the day it was read from the mirror, so keep the mirror current. More than 35 days older, it prints a warning and the comment says how old the prices are. More than 90 days older, both call the prices stale. Build the bundle again for today's prices: in the action, `build` does that each day. Google states no day its prices were published and may change one on any day, so when a part is priced from Google's prices, the estimate also warns once they were read more than 7 days before the plan, naming the day they were read and the `prices build` command that reads them again.

A month before the prices start cannot be priced from the bundle: `--at 2026-10-15` with a bundle of price lists published in December leaves out each part whose price starts later, and says so once, with the count and the first day.

## The command

A pull request can cost money twice: the agent's run that wrote it, and the infrastructure the change will run on. `costroid ingest-run --from focus=FILE` adds the second to the rows the report reads, from a FOCUS cost file that a step of your own workflow wrote. `costroid ingest-run --from hcp-terraform=FILE` adds it from a cost estimate that HCP Terraform made for the change's run, as [an HCP Terraform cost estimate](#an-hcp-terraform-cost-estimate) describes. The comment then states both, apart. The two figures are never added together.

```sh
costroid ingest-run --from focus=infrastructure.csv --optional --out costroid-rows.jsonl
```

The command reads `infrastructure.csv` and adds one row for each of its rows to the end of `costroid-rows.jsonl`, after the agent's rows. It leaves the agent's rows and the run's result object, `costroid-rows.run.json`, as they are. Run it after the agent's run has written its rows: `costroid run` and the other kinds of `ingest-run` replace the rows file they write.

Every row of the file is checked before one is added, so a file the command refuses adds nothing.

| Flag                      | What it does                                                                                                                                                          |
| ------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--from focus=FILE`       | The FOCUS cost file to read                                                                                                                                           |
| `--out FILE`              | The rows file the report reads, created when it is not there                                                                                                          |
| `--source NAME`           | What the estimate came from, as `costroid/cost_source` and in the comment. `infrastructure` unless given. 1 to 64 lower-case letters, digits and single hyphens     |
| `--optional`              | When FILE is not there, add no rows, say why and exit 0. Without it, a missing file ends the command with exit code 125                                              |
| `--billing-account ID`    | `BillingAccountId` of a row whose file states none                                                                                                                    |
| `--tag`, `--focus-profile` | As for the agent's rows: [`docs/tags.md`](tags.md) and [`docs/focus-profile.md`](focus-profile.md)                                                                    |

`--credential` is not read here. `SubAccountId` is the file's.

## The file

The file is CSV with a header line, in UTF-8, of at most 4 MiB (4,194,304 bytes). The header names FOCUS columns, from FOCUS 1.0 to FOCUS 1.4. The command reads the columns below by name and reads no other column.

The figure comes from one column, in this order:

1. `ListCost`, when the header has it. FOCUS defines it as "the cost calculated by multiplying the list unit price and the corresponding Pricing Quantity" ([ListCost, FOCUS 1.4](https://github.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS_Spec/blob/v1.4/specification/datasets/cost_and_usage/columns/listcost.md), retrieved 2026-11-12). It is the column the row contract keeps an estimate in.
2. Without `ListCost`, the one of `EffectiveCost`, `ContractedCost` and `BilledCost` the header has. A header with two or more of them and no `ListCost` is refused: each means a different amount, and nothing in the file says which one is the estimate.

The command prints the column it read from.

| Column                                             | Required | What the row keeps                                                                                                                           |
| -------------------------------------------------- | -------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| The cost column, as above                          | Yes      | The figure: a plain decimal, 0 or more, with at most 26 digits before the point and 12 after it                                              |
| `BillingCurrency`                                  | Yes      | The figure's currency, an ISO 4217 code. Each row keeps its own, and nothing is converted                                                    |
| `ChargePeriodStart`, `ChargePeriodEnd`             | Yes      | The period the figure covers, in FOCUS's form, UTC to the second, such as `2026-12-01T00:00:00Z`. The end is exclusive                       |
| `ResourceName`, `ResourceId`                       | No       | What the figure is for. The comment names the resource by its name, else its id                                                              |
| `ChargeDescription`                                | No       | The file's own words for the row                                                                                                             |
| `ServiceName`, `ServiceCategory`, `ServiceSubcategory` | No   | The service. A category FOCUS does not define reads `Other`. A subcategory it does not define under the category reads the category's own, such as `Other (Compute)` |
| `ServiceProviderName`, else `ProviderName`         | No       | Who provides the service. FOCUS 1.4 removed `ProviderName`, as [the row contract](https://github.com/Costroid/costroid-schemas/tree/main/focus-row/v0.5#the-rows-declare-focus-14) records, so both are read |
| `HostProviderName`, `InvoiceIssuerName`            | No       | As stated, else the provider                                                                                                                 |
| `BillingAccountId`, `BillingAccountName`           | No       | The account, else `--billing-account`, else `unknown`                                                                                        |
| `SubAccountId`, `SubAccountName`                   | No       | The sub-account, project or subscription. A name with no id is left out, and an id with no name is its own name                              |
| `RegionId`, `RegionName`                           | No       | The region. An id outside lower-case letters, digits and hyphens is left out                                                                 |
| `SkuId`, `SkuMeter`, `SkuPriceId`                  | No       | As stated                                                                                                                                    |
| `ChargeCategory`                                   | No       | Empty or `Usage`. Any other category is refused                                                                                              |
| `ChargeClass`                                      | No       | Empty. A correction is refused                                                                                                               |
| `Tags`                                             | No       | Dropped. The command counts the rows that carried tags and prints one warning                                                                |

A file can carry any tag, so none is kept. The pull request, the commit, the repository and the CI run come from the CI system, as they do for the agent's rows, never from the file. [`docs/tags.md`](tags.md) lists them.

Every row of the file is read, whatever its resource, sub-account or project. Rows that share a currency, a period and a source make one figure, the exact sum of their amounts.

## What a row says

Each row follows the row contract [`focus-row/v0.14`](https://github.com/Costroid/costroid-schemas/tree/main/focus-row/v0.14), as the agent's rows do. Its basis is `estimate`. The contract keeps an estimate in `ListCost`:

| Column                                     | Value                                    |
| ------------------------------------------ | ---------------------------------------- |
| `BilledCost`                               | 0. Costroid issues no invoice            |
| `EffectiveCost`                            | 0. An estimate is not a cost incurred    |
| `ListCost`, `ListUnitPrice`                | The figure                               |
| `ContractedCost`, `ContractedUnitPrice`    | The figure                               |
| `PricingQuantity`, `ConsumedQuantity`      | 1                                        |
| `PricingUnit`, `ConsumedUnit`              | `Estimate`                               |
| `ChargeCategory`, `ChargeFrequency`        | `Usage` and `Usage-Based`                |
| `ChargeDescription`                        | `resource name <name>`, `resource id <id>` and the file's description, apart by `; ` |
| `costroid/cost_source`                     | `infrastructure`, or `--source`          |
| `costroid/cost_basis`                      | `estimate`                               |
| `costroid/enforcement_grade`               | `none`                                   |
| `costroid/attribution_grade`               | `unattributed`                           |

A row names no agent and no model. A row that states a cost source and names no agent is not an agent's, and that is how the report and the policy tell the two apart.

`x_CostroidRowId` hashes a stand-in for a request id: the source, the head commit, the CI run, the SHA-256 of the file and the row's line. The same file read in the same run gives the same ids, and another run gives others.

## What Estimated means

[`docs/bases.md`](bases.md) says what each basis promises. The comment prints the basis `estimate` as "estimated". An infrastructure estimate is as good as the estimator and the usage it assumes. Costroid neither checks nor reconciles it: no bill exists for a change that has not merged.

## The period

The file states the period each figure covers, and the comment prints it. An estimator's monthly figure is a month's charge period: write `ChargePeriodStart` as the first instant of the month and `ChargePeriodEnd` as the first instant of the next, and the comment prints `2026-12`. A period of whole UTC days prints its first and last day, and any other period prints its two instants.

The comment never restates a figure to another period. A file that holds two months makes two lines.

## What the comment shows

Above the agent's table stands one line for each currency, basis, source and period, at most three. When the rows state the cost before the change, the line opens with what the change adds or takes off, or [says that it is not known](#what-a-change-adds). It also counts the resources and parts that are left out of the figure.

```markdown
Infrastructure, estimated: EUR 25.488 for 2026-12, from `infrastructure`.

Infrastructure, estimated: USD 1000.00 for 2026-12, from `infrastructure`.
```

Below the table, the comment folds a section labelled `Infrastructure figures`. It says what the figures rest on and that they are not added together. The rows stand in it, in a table of at most 20:

```markdown
| Resource | Service | Period | Amount | Basis |
| --- | --- | --- | --- | --- |
| `aws_instance.web` | `Amazon EC2` | 2026-12 | EUR 25.488 | Estimated |
| `google_compute_instance.batch` | `Compute Engine` | 2026-12 | USD 1000.00 | Estimated |
```

An estimate that Costroid made has a column `Part` after the resource. It names what each row prices, such as `compute`, `root volume` or `image volume io2 iops`, so the rows of one server can be told apart.

The resources whose monthly cost the change moves most come first, up or down, and a `Monthly change` column states the move beside the resource's first row. Those that the change moves alike, or not at all, go by what they cost, the largest first. When no row states a change, the table has no such column and keeps the order of the file.

Each currency stands alone, and none is converted. A comment whose amounts are withheld names each figure's currency, period and source without its amount, in the folded section alone.

The check run's machine block states the same figures in `estimates`, apart from the agent's `figures`, as [`result/v0.10`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.10) defines them: one entry per currency, source and period at the basis `estimate`, with its amount, its rows and its period's two instants. The agent's figures, the cap, the pull request's total and the verdict read the agent's rows alone, as they do without an estimate. The comment's copy of the block leaves the amounts out where the comment withholds them. A report with no estimate and no note writes `costroid.result/0.9`, the object it wrote before, byte for byte. The block's `rows_sha256` and `rows_file_sha256` digest every row of the rows file, the estimate's rows included.

```json
{"source": "infrastructure", "currency": "EUR", "charge_period_start": "2026-12-01T00:00:00Z", "charge_period_end": "2027-01-01T00:00:00Z", "cost_basis": "estimate", "list_cost": "25.488", "rows": 1}
```

A rows file with no estimate row gives the same comment, byte for byte, as before this command existed.

## The policy

The agent's rules read an agent's rows alone. An estimate row never raises an agent's budget and never satisfies one: `policy.run_budget_usd` and every other rule on a run's cost read the rows as if the estimate were not there.

Two rules read the estimates and nothing else. The first is `policy.infrastructure_budget`, an amount a month in the one currency it states.

```yaml
policy:
  infrastructure_budget:
    amount: 500
    currency: USD
```

Each figure of the infrastructure section for a whole calendar month in that currency is held to the amount. A figure over it fails the check, or warns in the warn-only period. An estimate in another currency is never converted and never compared, so beside one the rule cannot pass.

The figure held is the whole month's cost of every resource in the plan, not what the pull request adds to it. A budget of USD 500 on an environment that already costs USD 700 warns on each pull request, however small its change. Set the amount to the most the environment may cost. The second rule holds [what a change adds](#hold-what-a-change-adds).

A CloudFormation change set lists only the resources that change, and so does a Pulumi preview made without `--show-sames`, so their month is less than the stack's. When it is over the budget by itself, the check fails. When it is not, the comment says that the whole month could not be judged, and never that it is within the budget. To hold what each pull request adds, set the second rule. [A plan that leaves resources out](#a-plan-that-leaves-resources-out) is held in the same way.

Where [the change does not reach every plan](#more-than-ten-plans) of the repository, the month is less than the whole too. Over the budget, the check fails. Otherwise the title says how much of the month was held to it: `Not over budget in what this pull request changes, by the job's own figures: an infrastructure estimate is USD 164.27 for 2026-12, against the USD 200.00 infrastructure budget. This month leaves out 2 Terraform plans.`

An estimate with no agent rows beside it, as when the agent stopped before it reported usage, is held to the budget too.

Over a USD 150 budget, the HCP Terraform estimate below gives the check the title `Over budget: the change adds USD 45.85 a month, to an estimate of USD 164.27 for 2026-12, over the USD 150.00 infrastructure budget.` [The infrastructure budget](policy.md#the-infrastructure-budget) in `docs/policy.md` says what the rule concludes in each case.

### A budget where something has no price

Costroid cannot add up a part it has no price for, so the budget is judged without it. The title says so when a whole resource has no price, or when a part lost its price in the change. The comment names every such part straight under it, those that had a price before the change first:

```markdown
**Not over budget in what has a price, by the job's own figures: an infrastructure estimate is USD 164.27 for 2026-12, against the USD 200.00 infrastructure budget. 7 parts of the plan have no price, and 2 of them had one before the change.**

The infrastructure budget is judged without 7 parts of the plan that have no price. 2 of them had one before the change: `aws_db_instance.orders`; and `aws_msk_cluster.events`. The rest had none: `azurerm_frontdoor.edge`; `aws_lb.api`, capacity units; `aws_instance.a`, root volume; and 2 more.
```

A part that lost its price in the change is a reason to look before the merge: the month is lower by what the part cost, and the part still costs something. The estimate's log says why each part has no price, and the [result object](agents.md) holds the parts in `left_out.no_price`. [The infrastructure budget](policy.md#the-infrastructure-budget) in `docs/policy.md` says what counts.

Where only smaller parts have no price, such as the capacity units of a load balancer, the title reads `Within budget` and the line names them. The number of resources an HCP Terraform estimate has no price for stands in the line too, and not in the title.

### Hold what a change adds

`policy.infrastructure_increase` holds the month after the change minus the month before it.

```yaml
policy:
  infrastructure_increase:
    amount: 200
    currency: USD
```

A change that adds more fails the check, or warns in the warn-only period, and the title states what it adds: `Over limit: an infrastructure estimate adds USD 45.85 a month for 2026-12, over the USD 40.00 infrastructure increase limit.`

Costroid cannot count a part it has no price for. So the comment names each part the change adds that has no price, and each it changes that has a price on one side only, straight under the verdict:

```markdown
The change adds or changes 3 parts that have no price, so the increase leaves them out: `azurerm_frontdoor.edge`; `aws_lb.api`, capacity units; and 1 more.
```

Parts with no price on both sides are not among them. The line counts those the change does not touch at its end, as in `2 more that do not change have no price either.` With no limit set, the comment names and counts the same parts, and says that the estimate leaves them out. Beside a budget, [the line on the budget](#a-budget-where-something-has-no-price) names them all. [The infrastructure increase](policy.md#the-infrastructure-increase) in `docs/policy.md` says what counts and what the rule concludes in each case.

## Make the file

Use the estimator your workflow already runs, and write its result in this shape: a header, then one row per resource with its period, its cost and its currency.

```csv
BillingCurrency,ChargePeriodStart,ChargePeriodEnd,ListCost,ResourceName,ServiceName,SubAccountId
EUR,2026-12-01T00:00:00Z,2027-01-01T00:00:00Z,25.488,aws_instance.web,Amazon EC2,example-account-a
EUR,2026-12-01T00:00:00Z,2027-01-01T00:00:00Z,9.52,aws_ebs_volume.data,Amazon EBS,example-account-b
```

Write the cost the resources will have. The row contract holds no negative amount, so a saving cannot be one row: a file with a negative amount is refused.

## An HCP Terraform cost estimate

HCP Terraform and Terraform Enterprise estimate the monthly cost of a run's plan when cost estimation is turned on for the organization, as HashiCorp's [cost estimation overview](https://developer.hashicorp.com/terraform/cloud-docs/cost-estimation) describes. `costroid ingest-run --from hcp-terraform=FILE` adds that estimate as one row, from the answer an earlier step of your workflow saved.

```sh
costroid ingest-run --from hcp-terraform=cost-estimate.json --currency USD --out costroid-rows.jsonl
```

`--currency` is required. HashiCorp's [cost estimates API reference](https://developer.hashicorp.com/terraform/cloud-docs/api-docs/cost-estimates) states every amount as a decimal string and names no currency. State the currency the workspace's prices are in, and the comment says the workflow stated it. `--source` is `hcp-terraform` unless given, and `--optional` works as it does for a FOCUS file.

### Save the estimate

The file is the body of `GET /cost-estimates/:id`. The API has no endpoint that lists estimates: the run names its estimate's id in `relationships.cost-estimate`. Your step fetches both with a token your workflow holds for HCP Terraform. Costroid calls no HashiCorp API and reads no token.

```sh
estimate=$(curl --fail --silent --header "Authorization: Bearer $HCP_TERRAFORM_TOKEN" \
  "https://app.terraform.io/api/v2/runs/$RUN_ID" | jq -r '.data.relationships["cost-estimate"].data.id')
curl --fail --silent --header "Authorization: Bearer $HCP_TERRAFORM_TOKEN" \
  "https://app.terraform.io/api/v2/cost-estimates/$estimate" > cost-estimate.json
costroid ingest-run --from hcp-terraform=cost-estimate.json --currency USD --optional --out costroid-rows.jsonl
```

`HCP_TERRAFORM_TOKEN` and `RUN_ID` stand for a secret of your own and the run your workflow started. On Terraform Enterprise, use your instance's host in place of `app.terraform.io`.

### What its row says

The row follows the same contract as a FOCUS file's row, with the basis `estimate`. These columns differ:

| Column                                 | Value                                                                                                                        |
| -------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------- |
| `ListCost`, `ContractedCost`           | `proposed-monthly-cost`: the workspace's monthly cost if the run's plan were applied                                         |
| `BillingCurrency`                      | `--currency`                                                                                                                 |
| `ChargePeriodStart`, `ChargePeriodEnd` | The UTC month that holds the estimate's `status-timestamps.finished-at`                                                      |
| `ChargeDescription`                    | `resource id` and the estimate's id, then `prior monthly cost`, `monthly change`, `unmatched resources N of M` and `currency stated by the workflow`, apart by `; ` |
| `ServiceName`                          | `HCP Terraform cost estimation`                                                                                              |
| `costroid/cost_source`                 | `hcp-terraform`, or `--source`                                                                                               |

The change, `delta-monthly-cost`, is negative when the run lowers the estimate. The row contract holds no negative amount, so the change is a note on the row and never its figure. The comment states it beside the figure.

The command reads the estimate's totals and its two resource counts. It does not read the `resources` attribute, which the API reference documents as low-level detail whose keys and structure may change. So the comment counts the unmatched resources and does not name them. The run's cost estimate in HCP Terraform lists them, and no figure holds their cost.

Where every resource is unmatched and both monthly costs are 0, HCP Terraform priced nothing. The command then adds no row and leaves the note that there is no estimate, so no limit reads the zero as kept. HCP Terraform does not say whether an unmatched resource is free or one it does not know, so a run that changes only free resources reads the same way.

### What the comment adds

The figure stands above the agent's table, after what the change moves:

```markdown
Infrastructure, estimated: the change adds USD 45.85 a month, to USD 164.27 for 2026-12, from `hcp-terraform`. 1 resource is left out of it.
```

In the `Infrastructure figures` section, one paragraph says who stated the currency, what the month cost before the change, and how many resources are unmatched:

```markdown
The estimate states no currency, so USD is the currency the workflow stated. Before the change the estimate was USD 118.42 a month. 1 of 9 resources is unmatched, and no figure here holds its cost.
```

Where the comment withholds amounts, the paragraph keeps the currency and the count, and drops the two amounts.

### When an estimate is refused

The command names the field, the start of its value and what to do instead, and exits with code 125. The rows file is left as it was.

| Refusal                                                        | Fix                                                                                       |
| -------------------------------------------------------------- | ----------------------------------------------------------------------------------------- |
| No `--currency`, or not three upper-case letters               | State the currency of the workspace's prices, such as `--currency USD`                    |
| The file is not JSON, or holds no `data`                       | Save the body of `GET /cost-estimates/:id`, not an error object                           |
| `data` holds more than one resource, or one of another type    | Save one estimate, whose `data` has the type `cost-estimates`, per file                   |
| `status` is not `finished`                                     | Fetch the estimate again once it has finished                                             |
| An amount is absent, not a string, or not a plain decimal      | Save the answer as the API gave it                                                        |
| `prior-monthly-cost` or `proposed-monthly-cost` is negative    | Save the answer as the API gave it. Only the change can be negative                       |
| An amount has more than 12 digits after the point              | The row contract holds 12                                                                 |
| `delta-monthly-cost` is not `proposed-monthly-cost` less `prior-monthly-cost`, by more than one unit of the last digit any of them states | Save the answer as the API gave it. A limit on the increase reads the change, and the three amounts contradict each other |
| A resource count is absent or negative, or more resources are unmatched than counted | Save the answer as the API gave it                                  |
| No `status-timestamps.finished-at` in RFC 3339                 | Save the answer of a finished estimate                                                    |
| The file is over 4,194,304 bytes                               | Save one estimate per file                                                                |

## In a workflow

The order is: the agent's job records its run, your estimator step writes the file, `ingest-run --from focus` adds its rows, and the report job reads the rows as it does today. In the GitLab template, [`recipes/gitlab-ci.yml`](../recipes/gitlab-ci.yml), the two steps go at the end of the agent job's `script`, after `costroid run`, so the job's artifact carries the rows with the estimate:

```yaml
costroid:claude:
  extends: .costroid-agent
  script:
    # The template's steps, ending with costroid run --out costroid-rows.jsonl.
    - ./scripts/estimate-infrastructure > infrastructure.csv
    - costroid ingest-run --from focus=infrastructure.csv --optional --out costroid-rows.jsonl
  artifacts:
    paths:
      - costroid-rows.jsonl
      - costroid-rows.run.json
      - costroid-rows.infrastructure.json
      - costroid-rows.opportunities.json
```

`./scripts/estimate-infrastructure` stands for your own estimator step. The `costroid:report` job needs no change.

On GitHub Actions, give the file to the action's `run` or `read` step, which adds its rows before it keeps the rows as the `costroid-rows` artifact:

```yaml
      - uses: Costroid/costroid/action@<commit> # v<release>
        with:
          stage: read
          # The other inputs of the step, as before.
          infrastructure-file: ${{ runner.temp }}/infrastructure.csv
          infrastructure-optional: "true"
```

| Input                     | What it does                                                                                       |
| ------------------------- | -------------------------------------------------------------------------------------------------- |
| `infrastructure-file`     | The file an earlier step of the job wrote. Empty reads none                                        |
| `infrastructure-format`   | `focus`, the default, for a FOCUS cost file, or `hcp-terraform` for an HCP Terraform cost estimate. |
| `infrastructure-currency` | `--currency`, required with `hcp-terraform` and refused with `focus`. |
| `infrastructure-source`   | `--source`: what the estimate came from. Empty names it after the format: `infrastructure` or `hcp-terraform` |
| `infrastructure-optional` | `true` is `--optional`. `false`, the default, fails the step when the file is not there            |

For an HCP Terraform estimate, the step that saves it comes before the action's step:

```yaml
      - uses: Costroid/costroid/action@<commit> # v<release>
        with:
          stage: read
          # The other inputs of the step, as before.
          infrastructure-file: ${{ runner.temp }}/cost-estimate.json
          infrastructure-format: hcp-terraform
          infrastructure-currency: USD
          infrastructure-optional: "true"
```

The step needs no permission the agent's job does not hold. [`recipes/github-claude-code-action-infrastructure.yml`](../recipes/github-claude-code-action-infrastructure.yml) runs an estimator before `claude-code-action` and gives the `read` step its file. The report job does not change. `costroid lint-recipes` and `costroid lint` name an estimate input that does nothing or fails its step under `infrastructure-file`.

## Price a plan with no agent

[`recipes/github-terraform-plan.yml`](../recipes/github-terraform-plan.yml) is a whole workflow for a repository of Terraform code. It plans the pull request, prices the plan and comments with the month's cost and what the change adds. It runs no coding agent and reads no model key.

Terraform needs one credential, for your cloud, to read your resources and your state while it plans. The workflow gives it to the plan step alone. Costroid's step starts after that one, never gets the credential, and reads the saved plan and a public price list. The plan stays on the runner.

1. Run `costroid init github --agent none`, or copy the recipe to `.github/workflows/costroid.yml`.
2. Set `TF_DIRECTORY` in the workflow to the directory you run `terraform` in. `init` writes it where one directory alone holds Terraform, apart from modules, examples and tests. Where [several directories](#several-directories) do, or one has files for several environments, it writes a job for each, and for [Terragrunt](#terragrunt) one job for every unit. Otherwise the file says `infra`, and `init` says why.
3. Set the repository secrets and variables that `init` lists. Where a workflow of yours [plans with no stored key](#sign-in-with-no-stored-key) already, `init` signs in as it does, and no key is left to make. Otherwise the first are [a credential that can only read](#make-a-credential-that-can-only-read). For AWS they are `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY`. The plan runs with `-lock=false`, so it writes no state lock. Or [store no key at all](#sign-in-with-no-stored-key).
4. Open a pull request.

`init` reads more from your repository:

- **The clouds.** The workflow signs in to each of AWS, Azure and Google Cloud that your Terraform names, and reaches the hosts of those.
- **What else a plan needs.** Values that no file gives, the settings of the state, and services beside your cloud. [The part on them](#what-a-plan-needs-beside-its-files) says what `init` writes.
- **The version.** The workflow installs the newest Terraform. Where `required_version` asks for one release, such as `1.9.8`, or for a range the newest may be past, such as `~> 1.9.0` or `< 1.8`, it installs one of those. What the modules in the repository ask for counts too. A `.terraform-version` file comes first.
- **OpenTofu.** The workflow installs and runs `tofu` where the lock files name `registry.opentofu.org`. With no lock file, a `.tofu` file or an `.opentofu-version` file says the same, and the second names the version.
- **HCP Terraform.** Where a `cloud` block or a `remote` backend keeps the state in a workspace, [the workspace makes the plan](#plans-in-hcp-terraform). Modules from its private registry get the token they need.

If your organization allows only some actions, [allow these first](recipes.md#where-an-organization-allows-only-some-actions).

The check and the comment then open with the estimate:

```markdown
**Infrastructure, estimated: the change adds USD 45.85 a month, to USD 164.27 for 2026-12. No infrastructure limit is set, so this estimate asks nothing of you.**
```

To see a first comment before you make a key, leave out step 3. In place of step 2, set `TF_DIRECTORY` to `infra` and save the `main.tf` of [a first figure](#a-first-figure) as `infra/main.tf`. It plans a server and a NAT gateway with no AWS account.

The check is neutral until you set a limit. [Hold what a change adds](#hold-what-a-change-adds) sets one on the change, and [the policy](#the-policy) one on the whole month. The check then opens with that rule, and fails when a pull request goes over it.

### Make a credential that can only read

A plan reads each resource your Terraform names, and the state. It changes neither here, since the workflow plans with `-lock=false`. Run the commands of your cloud with your own rights, and put your own names in place of `my-project` and the words in `<>`.

**AWS.** The last command prints `AccessKeyId`, which is `AWS_ACCESS_KEY_ID`, and `SecretAccessKey`, which is `AWS_SECRET_ACCESS_KEY`:

```sh
aws iam create-user --user-name costroid-plan
aws iam attach-user-policy --user-name costroid-plan \
  --policy-arn arn:aws:iam::aws:policy/ReadOnlyAccess
aws iam create-access-key --user-name costroid-plan
```

[`ReadOnlyAccess`](https://docs.aws.amazon.com/aws-managed-policy/latest/reference/ReadOnlyAccess.html) reads every object in your S3 buckets, the state among them (version 193, read 2026-12-23). To give less, start from a user with no policy and add the reads the plan's log asks for. Three things need a right more:

- Terraform that manages the value of a secret in Secrets Manager: `secretsmanager:GetSecretValue` on that secret.
- State or data under a KMS key of your own: `kms:Decrypt` on that key.
- A provider block with `assume_role`: `sts:AssumeRole` on that role. The role then reads, so it is the one to keep to reading.

**Azure.** The command prints three of the four values: `appId` is `ARM_CLIENT_ID`, `password` is `ARM_CLIENT_SECRET` and `tenant` is `ARM_TENANT_ID`. The fourth, `ARM_SUBSCRIPTION_ID`, is your subscription's id:

```sh
az ad sp create-for-rbac --name costroid-plan --role Reader \
  --scopes "/subscriptions/<subscription id>"
```

- For state in Azure Storage, give the identity the role Storage Blob Data Reader on the container too, and set `ARM_USE_AZUREAD: "true"` in the plan step's `env`. Otherwise Terraform asks for the storage account's key, which Reader does not give.
- Version 4 of the provider registers Azure's services in your subscription before it plans, and Reader may not. `init` sets `ARM_RESOURCE_PROVIDER_REGISTRATIONS` to `none`, unless your Terraform holds a setting of its own. For version 3, set `ARM_SKIP_PROVIDER_REGISTRATION` to `"true"` in its place. Version 5 registers none.

**Google Cloud.** The file the last command writes is `GOOGLE_CREDENTIALS`:

```sh
gcloud iam service-accounts create costroid-plan --project=my-project
gcloud projects add-iam-policy-binding my-project --role=roles/viewer \
  --member="serviceAccount:costroid-plan@my-project.iam.gserviceaccount.com"
gcloud iam service-accounts keys create costroid-plan.json \
  --iam-account=costroid-plan@my-project.iam.gserviceaccount.com
```

Set the secret with `gh secret set GOOGLE_CREDENTIALS <costroid-plan.json`, and delete the file. For state in Cloud Storage, give the account the role `roles/storage.objectViewer` on that bucket.

An organization made since 2024-05-03 [allows no such key](https://docs.cloud.google.com/resource-manager/docs/manage-baseline-constraints) unless its administrator lifts the rule (read 2026-12-23). [Sign in with no stored key](#sign-in-with-no-stored-key) there.

### Sign in with no stored key

A workflow of yours may plan pull requests with no stored key already. `init` then signs in with the same identity by itself, and prints the commands that name it. Where that workflow reads the identity from a secret or a variable of the repository, the new one reads it there too, and nothing is left to set. `init` knows these sign-ins:

| Cloud | Your workflow's step | What `init` reads from it |
| ----- | -------------------- | ------------------------- |
| AWS | `aws-actions/configure-aws-credentials` | `role-to-assume` |
| Azure | `azure/login` | `client-id`, `tenant-id` and `subscription-id` |
| Azure, by its Terraform provider | A step that plans, with `ARM_USE_OIDC` set to `true` in the `env` of the step, its job or the workflow, or with `use_oidc = true` in the provider's block | `ARM_CLIENT_ID`, `ARM_TENANT_ID` and `ARM_SUBSCRIPTION_ID`. For one that the `env` lacks, `client_id`, `tenant_id` or `subscription_id` of the block. A Terraform variable there is read where the `env` holds its `TF_VAR_` |
| Google Cloud | `google-github-actions/auth` | `workload_identity_provider`, and `service_account` where it names one |

Your cloud must accept the new workflow too. A trust that accepts the repository's pull requests does. A trust that names a workflow or a branch refuses it, and the plan then fails to sign in. Add the new workflow to the trust, or go back to a stored key:

```sh
costroid init github --agent none --auth api-key --force
```

In any other repository, `--auth oidc` writes the workflow with no key of your cloud in it:

```sh
costroid init github --agent none --auth oidc
```

The plan step asks GitHub for the job's [ID token](https://docs.github.com/en/actions/reference/security/oidc) and your cloud takes it in place of a key. GitHub stores the name of an identity, in a repository variable, and no secret. In your cloud you make that identity once. It trusts the pull requests of your repository and can only read.

The commands for AWS and Azure trust the repository under the words GitHub's tokens name it with. GitHub says which, so run this first, in your clone, with `gh` signed in:

```sh
subject=$(gh api 'repos/{owner}/{repo}/actions/oidc/customization/sub' --jq .sub_claim_prefix)
echo "$subject"
```

It prints `repo:acme/shop`, or `repo:acme@1234/shop@5678` for a repository made, renamed or moved after 2026-07-15 (read 2026-12-23). Then run your cloud's commands in the same shell, with your own rights. They need nothing filled in.

**AWS.** The first command fails when the account knows GitHub already. Go on with the second then:

```sh
aws iam create-open-id-connect-provider \
  --url https://token.actions.githubusercontent.com --client-id-list sts.amazonaws.com
account=$(aws sts get-caller-identity --query Account --output text)
aws iam create-role --role-name costroid-plan --assume-role-policy-document '{
  "Version": "2012-10-17",
  "Statement": [{
    "Effect": "Allow",
    "Principal": {"Federated": "arn:aws:iam::'"$account"':oidc-provider/token.actions.githubusercontent.com"},
    "Action": "sts:AssumeRoleWithWebIdentity",
    "Condition": {"StringEquals": {
      "token.actions.githubusercontent.com:aud": "sts.amazonaws.com",
      "token.actions.githubusercontent.com:sub": "'"$subject"':pull_request"
    }}
  }]
}'
aws iam attach-role-policy --role-name costroid-plan \
  --policy-arn arn:aws:iam::aws:policy/ReadOnlyAccess
gh variable set AWS_ROLE_ARN --body "arn:aws:iam::$account:role/costroid-plan"
```

**Azure.** The identity reads the subscription `az` is set to:

```sh
subscription=$(az account show --query id --output tsv)
client=$(az ad app create --display-name costroid-plan --query appId --output tsv)
object=$(az ad sp create --id "$client" --query id --output tsv)
az role assignment create --role Reader --scope "/subscriptions/$subscription" \
  --assignee-object-id "$object" --assignee-principal-type ServicePrincipal
az ad app federated-credential create --id "$client" --parameters '{
  "name": "costroid-plan",
  "issuer": "https://token.actions.githubusercontent.com",
  "subject": "'"$subject"':pull_request",
  "audiences": ["api://AzureADTokenExchange"]
}'
gh variable set ARM_CLIENT_ID --body "$client"
gh variable set ARM_SUBSCRIPTION_ID --body "$subscription"
gh variable set ARM_TENANT_ID --body "$(az account show --query tenantId --output tsv)"
```

**Google Cloud.** The project is the one `gcloud` is set to, and the repository is known by its number alone. No service account is needed:

```sh
project=$(gcloud config get-value project)
number=$(gcloud projects describe "$project" --format='value(projectNumber)')
repository=$(gh api 'repos/{owner}/{repo}' --jq .id)
gcloud iam workload-identity-pools create costroid --location=global
gcloud iam workload-identity-pools providers create-oidc github \
  --location=global --workload-identity-pool=costroid \
  --issuer-uri=https://token.actions.githubusercontent.com \
  --attribute-mapping=google.subject=assertion.repository_id \
  --attribute-condition="assertion.repository_id == '$repository' && assertion.event_name == 'pull_request'"
pool="projects/$number/locations/global/workloadIdentityPools/costroid"
gcloud projects add-iam-policy-binding "$project" --role=roles/viewer \
  --member="principal://iam.googleapis.com/$pool/subject/$repository"
gh variable set GOOGLE_WORKLOAD_IDENTITY_PROVIDER --body "$pool/providers/github"
```

Google's price list still needs [its own key](#make-a-google-api-key), which opens nothing in your project.

- **What the role leaves out.** The [rights to add](#make-a-credential-that-can-only-read) are the same as for a key: to the state, to a secret's value, or to a role in another account.
- **Who can use it.** Whoever can push a branch to the repository can, as with a stored key. A pull request from a fork gets no token.
- **After a rename or a move.** GitHub then names the repository in other words, and AWS and Azure refuse its plan. Put the new `$subject` in the trust, and take the old one out: it names a repository that is no longer yours. Google Cloud knows the repository by its number, which stays.
- **Which steps can.** The cloud's credential stands in the plan step and ends with it. GitHub lets every step of the job ask for an ID token, though, so keep steps you do not trust out of that job. Costroid's step asks for none.
- **CloudFormation, Bicep and Pulumi.** The flag works for them too. For CloudFormation, attach [the policy that cannot deploy](#make-a-key-that-cannot-deploy) in place of `ReadOnlyAccess`. For Bicep, assign [the role that can ask for a what-if](#make-an-identity-that-can-only-read) in place of Reader, and name the three variables `AZURE_CLIENT_ID`, `AZURE_SUBSCRIPTION_ID` and `AZURE_TENANT_ID`. For Pulumi the flag writes AWS's sign-in, and the token for Pulumi stays a secret.
- **An AWS partition of its own.** In GovCloud or China, write `aws-us-gov` or `aws-cn` for `aws` in the ARNs, and set `AWS_REGION` in the plan step's `env` to a Region there.

### Sign in another way

For another cloud than the one `init` wrote, change the plan step's `env` and the last lines of `allowed-endpoints`:

| Cloud | The plan step's `env` | The hosts |
| ----- | --------------------- | --------- |
| AWS | `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY` | `*.amazonaws.com:443` |
| Azure | `ARM_CLIENT_ID`, `ARM_CLIENT_SECRET`, `ARM_TENANT_ID`, `ARM_SUBSCRIPTION_ID` | `login.microsoftonline.com:443`, `management.azure.com:443`, `prices.azure.com:443`, and `*.blob.core.windows.net:443` for state kept in Azure Storage |
| Google Cloud | `GOOGLE_CREDENTIALS` | `*.googleapis.com:443` |

Google's price list needs a key of its own, `COSTROID_GCP_API_KEY`, on Costroid's step. It is the one key that step reads, and it opens nothing in your project. [Make a Google API key](#make-a-google-api-key) shows how.

### When the plan step fails

The comment then says that there is no estimate, and the log of the plan step says why. These are the usual reasons in a repository's first run:

| The plan step's log says | What to do |
| --- | --- |
| `No valid credential sources found`, or `unable to build authorizer for Resource Manager API` | The secret is not set, or its name is not the one the workflow reads. Run `costroid doctor`, which lists the secrets that are missing. |
| `Not authorized to perform sts:AssumeRoleWithWebIdentity`, `AADSTS700213`, `rejected by the attribute condition` or `iam.serviceAccounts.getAccessToken` | The cloud does not trust this repository's token. `costroid doctor` reads this in the last run, and names what has to trust what. Under `--auth oidc`, look at the names in what [the commands](#sign-in-with-no-stored-key) made: the repository may have been renamed since. |
| `No such file or directory`, for the working directory | Set `TF_DIRECTORY` to a directory of the repository. |
| `No value for required variable` | Where the step's `env` holds `TF_VAR_<name>`, set the variable or the secret it reads. Otherwise [write one](#what-a-plan-needs-beside-its-files), or name the file that holds the value. |
| `The state has no workspace` | `init` took the environment's name for the name of its workspace. Write the right one as `workspace` under `matrix`, or as `TF_WORKSPACE` where the workflow has one plan. `terraform workspace list` prints them. |
| `Unsupported Terraform Core version`, or `Unsupported OpenTofu Core version` | Under `hashicorp/setup-terraform`, add a `with` block whose `terraform_version` names yours. Under `opentofu/setup-opentofu` it is `tofu_version`. |
| `AccessDenied`, `AuthorizationFailed` or `Error 403` | The credential signs in and may not read what the log names. Add that read to it. [Make a credential that can only read](#make-a-credential-that-can-only-read) lists what the clouds' own reading roles leave out. |
| `Terraform does not have the necessary permissions to register Resource Providers` | Version 4 of Azure's provider asks for more than reading. Set `ARM_RESOURCE_PROVIDER_REGISTRATIONS: none` in the step's `env`. |
| `Failed to download module` | The module is in a repository the job may not read. [Modules in private repositories](#modules-in-private-repositories) shows the token it needs. Where the workflow has one, it may have expired, or wait for the approval of an owner of the organization. |
| `domain not allowed`, in the log of `harden-runner` | Add the host to `allowed-endpoints`: your private registry, or a host your providers call. |
| `Required token could not be found` | HCP Terraform or Terraform Enterprise holds the state or a module. Run `init` again, or follow [Plans in HCP Terraform](#plans-in-hcp-terraform). |
| `HCP Terraform has started no plan of this commit after 5 minutes` | The workspace is connected to a repository, and does not plan this pull request. [Where HCP Terraform starts no plan](#where-hcp-terraform-starts-no-plan) lists the reasons. |
| `The log names no run of HCP Terraform` | The workspace leaves the plan to the job. [Where the job plans](#where-the-job-plans) has the step for it. |
| `HCP Terraform made no plan: <run> is errored` | The plan failed there. The run's page in HCP Terraform holds its log. |
| `curl: (22) The requested URL returned error: 404` | HCP Terraform answers so for a workspace the token may not see. Look at `HCP_WORKSPACE`, and at the workspaces the token's team has. |

### What a plan needs beside its files

You may give `terraform init` and `terraform plan` more than your files say: a value, a file of values, or the place of the state. A plan can also read a service that is not your cloud. `init` looks for each and writes it into the workflow, in Terraform's own variables:

| The plan needs | What `init` writes | What is left to you |
| --- | --- | --- |
| A file of values, such as `prod.tfvars` | `TF_CLI_ARGS_plan`, with `-var-file` and the file | Nothing |
| A file of the state's settings, such as `prod.s3.tfbackend` | `TF_CLI_ARGS_init`, with `-backend-config` and the file | Nothing |
| A value that no file gives. `terraform.tfvars` and `*.auto.tfvars` count, unless Git ignores them | `TF_VAR_<name>` in the plan step's `env` | The repository variable `init` names, or the secret where the Terraform marks the value as sensitive or its name says so |
| A setting of the state that no file gives | `TF_CLI_ARGS_init`, from the repository variable `TF_CLI_ARGS_INIT` | The values, in the command `init` prints |
| AWS's Region, where the provider states none | `AWS_REGION` | The repository variable |
| Another service, such as Cloudflare or Datadog | Its host under `allowed-endpoints`, and the variables its provider reads | The secrets `init` names |

`init` leaves a plan out, and says so, where it lacks one of these:

- **The settings of several states.** Two states cannot share one variable. Write the settings of each as `init` under `matrix`, or keep them in a file for each, such as `prod.s3.tfbackend`, and run `init` again with `--force`.
- **A profile of the AWS CLI.** A runner has no profiles. Leave `profile` out of the provider block and of the backend, and let the credential, or `assume_role`, name the account.
- **A service `init` does not know.** Add its host to `allowed-endpoints`, and the variable its provider reads to the plan step's `env`:

```yaml
          allowed-endpoints: >
            api.example.com:443
```

```yaml
        env:
          EXAMPLE_TOKEN: ${{ secrets.EXAMPLE_TOKEN }}
```

### Several directories

Many repositories hold a directory for each environment, or for each part of the system. `init` then writes a job for each. Of [more than ten](#more-than-ten-plans), a pull request runs the ones it changes. One comment states the sum of all of them, and its table names the directory beside each resource. The [limits you set](#the-policy) hold the sum. A directory in which every resource belongs to a service Costroid does not price is left out too, and `init` names it.

To add a directory by hand, list yours under `matrix` in the `plan` job, and take out the `env` block at the top of the workflow:

```yaml
  plan:
    strategy:
      # A plan that fails leaves the others their figures.
      fail-fast: false
      matrix:
        directory:
          - environments/dev
          - environments/prod
    env:
      TF_DIRECTORY: ${{ matrix.directory }}
```

Then three lines tell the plans apart:

- `infrastructure-project: ${{ matrix.directory }}` beside `infrastructure-plan`, in the `plan` job. It names the project in the comment, and keeps each job's rows apart.
- `plan-result: ${{ needs.plan.result }}` beside `stage: ingest`, and beside `agent-result` in the `report` job. Both jobs then read every project's rows.

`costroid lint` names the line that is missing.

**Environments.** Other repositories hold one directory, and a file of values or of the state's settings for each environment. `init` then writes a job for each environment, production first:

```yaml
      matrix:
        include:
          - directory: infra
            environment: prod
            init: -backend-config=prod.s3.tfbackend
            plan: -var-file=prod.tfvars
          - directory: infra
            environment: dev
            init: -backend-config=dev.s3.tfbackend
            plan: -var-file=dev.tfvars
    env:
      TF_DIRECTORY: ${{ matrix.directory }}
      TF_CLI_ARGS_init: ${{ matrix.init }}
      TF_CLI_ARGS_plan: ${{ matrix.plan }}
```

The project is then `${{ matrix.directory }} ${{ matrix.environment }}`. Where one backend holds the states of all, each entry has a `workspace` too, which the job reads as `TF_WORKSPACE`. `init` takes the environment's name for it, and the step fails where the state has no workspace of that name.

In a report step of your own, `costroid report --rows <directory> --agent-result <result> --plan-result <result>` does what `plan-result` does. With no agent, its result is `none`.

- **A plan that fails.** The others keep their figures. The comment names the directory that has none and why, and no limit counts as kept.
- **One credential for all.** Each job signs in with the same secrets. Where each environment has a cloud account of its own, let that credential assume a role in each, in the directory's provider block.

### More than ten plans

Each plan is a job on a runner at each push. In a repository of more than ten, `init` writes the list of them, on GitHub and [GitLab](gitlab-infrastructure.md#several-directories). A first job, `changed`, then starts the ones a pull request changes:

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

An entry holds what an entry of the [matrix](#several-directories) does. The job checks out two levels of history and runs this command, which prints the entries for the matrix as JSON:

```sh
git diff --no-renames --name-only -z HEAD^1 HEAD |
  costroid infra changed --plans plans.yml --files - --out costroid-rows.jsonl
```

With `--workflow` and the path of the workflow, a change to that file or to `costroid.yml` runs every plan of the list. `init` writes it, so the first pull request has a figure. With `--deployments` and a file that holds the lines of `DEPLOYMENTS`, the command also says [whether the change reaches a cluster](#beside-a-plan-or-an-agent), and writes `kubernetes.sh` into the directory of `--variables` where it does.

- **What changes a plan.** A file of its directory, of a local module it calls, or a file its `init` and `plan` name. So does a file or a directory the Terraform names by its path, such as `file("${path.module}/../policy.json")`, and what a link leads to. A file of another plan's directory does not, nor one that only another environment is given.
- **More than ten changed.** The run makes ten, those of production first. The comment names the first five of the others and counts the rest, the job's log names them all, and no limit counts as kept.
- **None changed.** No plan runs, the check says so and passes. A comment that an earlier push left says so too, and a pull request with none gets none.
- **What the sum is of.** The plans the pull request changes, and not the whole repository. The comment says how many plans the month leaves out. A budget for the month is held against that sum. While it is not over, the title says so of what the change reaches, and never that the budget is kept. A limit on [what a change adds](#hold-what-a-change-adds) is exact, because what the change does not reach adds nothing.
- **A new directory.** Add it to the list. The job plans nothing that is not there. The list can hold 128 KB, as Linux allows one variable, which is about 800 plans.
- **A plan it cannot read whole.** Where a file of Terraform does not parse, each pull request counts as a change of the plan, and the log says so.

### Terragrunt

In a repository of Terragrunt, `init` writes one job that plans every unit a pull request changes, on GitHub, [GitLab](gitlab-infrastructure.md#price-your-own-repository), [Azure DevOps](azure-devops.md#price-your-own-repository) and [Jenkins](other-build-systems.md#your-own-repository). One comment states the sum of them all, and its table names the unit beside each resource. A pull request that changes no unit gets a comment that says so.

On GitHub the job plans with this command. The others run it too, with the commit the pull request starts from in place of `HEAD^1`:

```sh
terragrunt run --all --non-interactive \
  --filter '[HEAD^1...HEAD]' --filter-allow-destroy \
  --json-out-dir "$PWD/terragrunt-plans" \
  --report-file "$PWD/terragrunt-plans/units.json" --report-format json \
  -- plan -input=false -lock=false
```

- **What is planned.** The units that differ from the base branch, those that read a file that does, such as `root.hcl` or a local module, and those the pull request removes. Terragrunt's page on [Git expressions](https://docs.terragrunt.com/features/filter/git) says how it finds them. The job on GitHub checks out two levels of history for it, with `fetch-depth: 2`.
- **What is not.** `run --all` with `plan` applies nothing. With `--filter-allow-destroy`, a unit the pull request removes is planned as removed, so the comment shows what leaves the bill.
- **A unit that fails.** The others keep their figures. The comment names the unit that has none, and the job fails.
- **A new unit that depends on another new one.** Its plan needs an output that does not exist yet. Give the `dependency` block [`mock_outputs`](https://docs.terragrunt.com/reference/hcl/blocks/dependency), or the unit has no figure until the other is applied.
- **The release.** The job installs Terragrunt 1.2.4 from GitHub and checks its SHA-256. To run another, set `TERRAGRUNT_VERSION` and `TERRAGRUNT_SHA256` to what its release page states. Take 1.1 or later: from there a change to a local module counts for the units that use it.
- **The cloud.** `init` reads it from the `provider` blocks your files hold or generate, and from `remote_state` where there is none. One credential reads for every unit. Where each environment has an account of its own, let that credential assume a role in each.
- **Quantities.** A `costroid-usage.yaml` at the root holds for every unit. With none there, each unit's own directory can hold one.

On any other system, run the same command in the job that plans, and price the directory it writes:

```sh
costroid infra estimate --plan terragrunt-plans --out costroid-rows.jsonl --replace --optional
```

[A directory of plans](#a-directory-of-plans) says what else such a directory can hold.

### Modules in private repositories

A job's own token reads the repository it runs in and no other, and the runner holds no SSH key. Where your Terraform calls a module of another repository of your organization, `init` gives the plan step a token for it. Git reads the token from the step's `env`, so no file holds it, and sends it for that one owner. Sources such as `git@github.com:acme/modules.git` stay as they are: the step reads them over HTTPS.

The token is a [fine-grained personal access token](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens). `init` prints a link to GitHub's page for it, filled in for your organization. What is left to do there:

1. Under **Repository access**, choose **Only select repositories**, and select the ones that hold the modules.
2. Leave **Contents** at read-only, and add nothing.
3. Generate the token, and store it with `gh secret set MODULES_TOKEN`.

- **What it opens.** The code of those repositories, to read. Anyone who can push a branch to this repository can use it, so select no more than the plan needs.
- **It ends.** After 90 days, or the days you choose, up to 366. The plan step then fails with `Failed to download module` until you store a new one.
- **Approval.** An organization asks an owner to approve such a token, unless it has changed that rule.
- **Modules that are public.** They need no token. Leave the secret out, and the step reads them without one.
- **More than one owner.** A token opens the repositories of one. `init` names the modules of any other, which have to be public.
- **A GitHub App in place of a person's token.** Put [`actions/create-github-app-token`](https://github.com/actions/create-github-app-token) before the plan step, with `owner`, `repositories` and `permission-contents: read`, and read its `token` output where the step reads the secret. Add `api.github.com:443` to `allowed-endpoints`. That token lasts an hour, and the App's private key is the secret you store. GitHub can also take [the job's own identity](https://docs.github.com/en/actions/how-tos/secure-your-work/security-harden-deployments/workload-federation-in-github-apps) in place of the key, but only for a workflow that runs on a branch, and this one runs on a pull request (read 2026-12-23).

### Plans in HCP Terraform

A workspace in HCP Terraform makes the plan itself, with its own variables and its own sign-in to your cloud. The workflow `init` writes then reads that plan and prices it. The job holds no key of your cloud, and one secret:

```sh
gh secret set TF_API_TOKEN
```

What the token needs depends on the workspace. The workflow works with the first two as it is written.

| The workspace | Who starts the plan | What the token's team needs there |
| --- | --- | --- |
| Is connected to the repository | HCP Terraform, at each push to a pull request. The job waits for that plan | The custom permission **Runs: Read**, and nothing else |
| Is not connected | The job, with `terraform plan`. HCP Terraform can never apply such a plan | The permission **Plan** |
| Has the execution mode Local, or belongs to an organization with no teams | [The job makes the plan](#where-the-job-plans) | The custom permissions **Runs: Read** and **State versions: Read** |

1. In HCP Terraform, make a team and give it that permission on the workspaces you price. Leave out all others.
2. Make a token for the team, with an end date, and store it with the command above.
3. Look at `HCP_WORKSPACE` in the workflow. `init` writes the organization and the name from your configuration. Where that names none, as with `tags`, write your own.

- **Read is better than Plan.** A token that reads runs changes nothing. HashiCorp's page on its [security model](https://developer.hashicorp.com/terraform/cloud-docs/architectural-details/security-model) says that the plan permission is equivalent to the write permission against somebody who means harm: a plan runs any code, with the workspace's variables and state. Anyone who can push a branch to the repository can use the token. So connect the workspace to the repository where you can.
- **No token of an administrator.** HashiCorp gives the full JSON of a plan to administrators of the workspace alone, because it holds values the log hides. The workflow reads the form that leaves those out. That form holds no configuration, so the job checks out the branch the plan was made of, and Costroid reads the rest from its `.tf` files.
- **Terraform Enterprise.** The same, at the `hostname` your configuration names. The runner must reach it.

#### What the plan does not tell

Costroid prices a plan of HCP Terraform as it prices one of your own. Where a price depends on something HCP Terraform leaves out, the resource is not priced and the comment says why. No figure is guessed.

| What is left out | What to do |
| --- | --- |
| The region, where the `provider` block reads it from a variable | From version 6, the AWS provider states the region of each resource, so nothing. Before it, write the region into the block. |
| A sensitive value, such as an instance type from a variable marked `sensitive` | Take the mark off a value that is no secret. |
| A module that the job cannot fetch | `terraform get` says why in the log. [Modules in private repositories](#modules-in-private-repositories) has the token for those. |
| A block in a `.tf.json` file or in a file that cannot be read, or one that an override file changes | Write it as a `.tf` file. |

#### Where HCP Terraform starts no plan

A workspace that is connected to a repository starts no plan of a pull request in these cases. The job waits five minutes, fails, and the comment says that there is no estimate.

- **Another branch.** The pull request does not go to the branch the workspace follows.
- **Other files.** The workspace plans only when files in some directories change, and none did. Give the workflow's `pull_request` the same directories under `paths`. It then posts nothing on such a pull request, so do not make the `costroid` check required.
- **Turned off.** The workspace's version control settings leave plans of pull requests out, or start its runs from tags.
- **Another repository.** The workspace is connected to one that is not this one.

#### Where the job plans

A workspace whose execution mode is Local keeps the state, and leaves the plan to the job. The job then signs in to your cloud too. `costroid init github --agent none --auth oidc` writes that, with [no stored key](#sign-in-with-no-stored-key). The token finds the workspace and reads the state: give its team the custom permissions **Runs: Read** and **State versions: Read**, and nothing else.

HCP Terraform's Free plan has no teams. Every token there belongs to an owner, and can apply. Do not store one in a repository that others can push to. Three ways are left:

- Keep the state in your cloud's own storage, and let the job plan with a credential that can only read.
- Take a plan of HCP Terraform that has teams.
- Keep the token in a [GitHub environment](https://docs.github.com/en/actions/how-tos/deploy/configure-and-manage-deployments/manage-environments) with a required reviewer, and name that environment on the `plan` job. A person then lets each run read it.

On GitLab, Azure DevOps and Jenkins our files plan in the job. They need a workspace that leaves the plan to it, and `TF_TOKEN_app_terraform_io` beside your cloud's credential.

### What gets no estimate

- **A pull request from a fork.** GitHub gives it no secret, and a plan runs code the branch names, so the workflow skips it: no check and no comment. If you made the `costroid` check required, add [the follow-up recipe](recipes.md#a-forks-pull-request), which posts a neutral one. For an estimate, push the change to a branch of the repository itself.
- **A pull request from Dependabot.** GitHub gives it [Dependabot's own secrets](https://docs.github.com/en/code-security/reference/supply-chain-security/troubleshoot-dependabot/dependabot-on-actions) and not the repository's. Set the same two there, or the plan fails.
- **A plan that fails.** The `plan` job fails, and the comment still posts and says why there is no estimate:

```markdown
**No infrastructure estimate: the plan ended in an error, so it holds nothing to price, as the job log says.**
```

- **A push that skips the workflow.** If you add a `paths` filter, a later push can take the last infrastructure file out of the pull request. The workflow then does not run, and the comment keeps the figures of the commit before. So does [Costroid Platform](export.md#an-estimate-that-priced-nothing). [Plan only when the infrastructure changes](#plan-only-when-the-infrastructure-changes) shows a job that decides for itself instead.

### Plan only when the infrastructure changes

Do not put a `paths` filter on the workflow. Let the job start on every push, and look at the change itself. When the pull request changes nothing under `TF_DIRECTORY`, the job skips the plan and says so: the check is neutral, which passes a required check, an earlier comment loses its figures, and a pull request that never had a comment gets none.

On GitHub Actions, put these steps in place of the `plan` job's, from the checkout on. They keep the recipe's plan step, its sign-in and its hosts:

```yaml
      - uses: actions/checkout@<commit>
        with:
          persist-credentials: false
          # The merge of the pull request, and the base branch it merges into.
          fetch-depth: 2
      - name: Look for infrastructure in the change
        id: change
        run: |
          plan=true
          if git diff --quiet HEAD^1 HEAD -- "$TF_DIRECTORY"; then plan=false; fi
          echo "plan=$plan" >>"$GITHUB_OUTPUT"
      - uses: hashicorp/setup-terraform@<commit>
        if: steps.change.outputs.plan == 'true'
      - name: Plan
        if: steps.change.outputs.plan == 'true'
        working-directory: ${{ env.TF_DIRECTORY }}
        env:
          AWS_ACCESS_KEY_ID: ${{ secrets.AWS_ACCESS_KEY_ID }}
          AWS_SECRET_ACCESS_KEY: ${{ secrets.AWS_SECRET_ACCESS_KEY }}
          CHECKPOINT_DISABLE: "1"
        run: |
          terraform init -input=false
          terraform plan -input=false -lock=false -out=plan.tfplan
      - name: Estimate
        if: always() && steps.change.outputs.plan != 'false'
        uses: Costroid/costroid/action@<commit> # v<release>
        with:
          stage: estimate
          infrastructure-plan: ${{ env.TF_DIRECTORY }}/plan.tfplan
          infrastructure-optional: "true"
          billing-account: ${{ github.repository_owner }}
      # Nothing to plan: the note says so to the report and to Costroid Platform.
      - uses: Costroid/costroid/action@<commit> # v<release>
        if: steps.change.outputs.plan == 'false'
        with:
          stage: install
      - name: Say that there is nothing to plan
        if: steps.change.outputs.plan == 'false'
        run: costroid infra estimate --unavailable no_project --out "$RUNNER_TEMP/costroid-rows.jsonl"
      - uses: actions/upload-artifact@<commit>
        if: steps.change.outputs.plan == 'false'
        with:
          name: costroid-rows
          path: ${{ runner.temp }}/costroid-rows.infrastructure.json
```

With the [GitLab template](gitlab-infrastructure.md), add this to your `.gitlab-ci.yml` in place of `rules:changes` on `costroid:terraform`. The template's job already says why a plan did not run, and `reason` is the word it says it with:

```yaml
costroid:terraform:
  before_script:
    - !reference [.costroid-plan, before_script]
    - |
      base=$CI_MERGE_REQUEST_DIFF_BASE_SHA
      if git fetch --quiet --depth 1 origin "$base" && git diff --quiet "$base" HEAD -- "$TF_DIRECTORY"; then
        reason=no_project
        exit 0
      fi
```

If the plan reads files outside `TF_DIRECTORY`, such as modules the repository shares, name those directories after it in the `git diff`. Any other pull request that changes them would then get no estimate.

On another build system, [`docs/other-build-systems.md`](other-build-systems.md) says how the same is stated.

### Beside an agent's workflow

Costroid writes one check and one comment on a pull request. So where a workflow of your repository reports an agent's runs already, the plan goes into that one. The same command does it:

```sh
costroid init github --agent none > costroid.patch
git apply costroid.patch
```

`init` finds the workflow, and prints a patch in place of a second workflow. The patch adds the `plan` job of this recipe, with your directories and what your plan needs. The agent's job stays as it is and gets no credential of your cloud. Two lines have the report wait for both jobs and read both:

```yaml
  report:
    needs: [review, plan]
    with:
      agent-result: ${{ needs.review.result }}
      plan-result: ${{ needs.plan.result }}
```

- **`infrastructure-project`** on the plan's step names the plan in the comment, and keeps its rows apart from the agent's. Of [several stacks](#several-stacks), each is named by itself.
- **One of the two fails.** The other keeps its figure, and the comment says why the first has none.
- **The pins of Costroid** in the workflow move to the release you ran `init` with. An earlier release cannot read two jobs.
- **A run that [a comment starts](existing-workflow.md#which-events-report)** makes no plan. Its comment states the estimate that an earlier report gave the same commit, and says so. What a change to manifests asks of a cluster stays the same way. On a commit that no plan was priced for, it says that there is no estimate and links the last one. A limit that the last one broke [still fails the check](existing-workflow.md#a-push-by-the-agent-itself).

Where the agent's job makes the plan itself, set `infrastructure-plan` on its run or read step, as [Price a plan in the action](#price-a-plan-in-the-action) shows. Terragrunt needs that way too, because it makes its plans in one job.

#### A plan in a run that a comment starts

A job that a comment starts begins on the default branch. A plan made there is of the default branch, and its price says nothing of the pull request. So Costroid takes an estimate on such a run only when the checkout shows which commit it is of:

- The working directory is a Git repository, and the commit checked out there is not the default branch's.
- The plan file was written after that commit was checked out or made. So the plan's step comes after the agent's.
- That commit is still the newest of the pull request when the report is made. An agent that pushes after the plan leaves its commit with no estimate.

Any other plan is not priced. The job's log says why, the comment says that nothing shows the plan to be of the newest commit, and no limit counts as kept. The rule holds for `infrastructure-plan` and `infrastructure-file` alike, on `issue_comment`, `issues` and the two review events. A push and `pull_request` are as before.

The plan runs what the agent wrote, beside your cloud's credential. A job of its own, on `pull_request`, keeps the two apart, and is what `init` writes.

### In a workflow that plans already

A workflow of yours may run `terraform plan` on pull requests, with its own sign-in and its own comment. `init` then writes a second workflow, which plans once more, and says so. To price the plan you make already, leave that file out and add two pieces to yours. `<commit>` and `<release>` are the ones after `Costroid/costroid/` in the file that `init` wrote.

The first is a step after the one that plans. That step has to save the plan, with `-out`:

```yaml
      - run: terraform plan -input=false -out=plan.tfplan
        working-directory: infra
      - uses: Costroid/costroid/action@<commit> # v<release>
        if: always()
        with:
          stage: estimate
          infrastructure-plan: infra/plan.tfplan
          infrastructure-optional: "true"
          billing-account: ${{ github.repository_owner }}
```

The second is a job that reports. Put the name of your job in place of `terraform`:

```yaml
  report:
    needs: terraform
    if: always() && needs.terraform.result != 'skipped'
    permissions:
      checks: write
      contents: read
      pull-requests: write
    uses: Costroid/costroid/.github/workflows/report.yml@<commit> # v<release>
    with:
      agent-result: none
```

Where your job plans several directories in a `matrix`, name each plan and have the report read them all:

- `infrastructure-project: ${{ matrix.directory }}` beside `infrastructure-plan`, with your matrix's own word.
- `plan-result: ${{ needs.terraform.result }}` beside `agent-result`.

`stage: estimate` prices the plan and keeps its rows with no agent. `agent-result: none` tells the report that the workflow runs none. Costroid's step reads the saved plan and a public price list, and no credential of yours. Google Cloud's price list needs a key of its own, which opens nothing in your project: [make one](#make-a-google-api-key), store it as the secret `COSTROID_GCP_API_KEY`, and give it to that step with `env: {COSTROID_GCP_API_KEY: "${{ secrets.COSTROID_GCP_API_KEY }}"}`. Where the job limits its egress, it needs the [hosts of the price list](#price-a-plan-in-the-action). The report runs on `pull_request`. A pull request from a fork gets a token that can only read, so it gets [no comment](#a-forks-pull-request).

## Price a Bicep deployment on each pull request

[`recipes/github-bicep-what-if.yml`](../recipes/github-bicep-what-if.yml) is the same workflow for a repository of Bicep code. It compiles the file, asks Azure what the deployment would change, prices the answer and comments with the month's cost and what the change adds. It deploys nothing, runs no coding agent and reads no model key.

1. Run `costroid init github --agent none`, which writes this recipe where the repository holds Bicep files and no Terraform or Pulumi. Or copy it to `.github/workflows/costroid.yml`.
2. Set `BICEP_FILE`, `BICEP_PARAMETERS` and `AZURE_RESOURCE_GROUP` in the workflow. With no parameters file, take out the line that builds it and the `--parameters` line.
3. [Make an identity that can only read](#make-an-identity-that-can-only-read), and set the four repository secrets.
4. Open a pull request.

The check, the comment and [the policy](#the-policy) then work as they do [for a Terraform plan](#price-a-plan-with-no-agent), and [the same pull requests get no estimate](#what-gets-no-estimate). When the what-if fails, the `plan` job fails with Azure's reason in its log, and the comment says there is no estimate.

The credential stands in the what-if step alone. The step before it compiles the branch's files with none, and Costroid's step after it reads the answer from the runner's temp directory and a public price list. The answer is kept in no artifact.

To deploy to a subscription, change `az deployment group what-if` to `az deployment sub what-if`, and its `--resource-group` line to `--location`. For ARM templates, take out the `Compile` step and name your own files in the what-if step. For modules from Microsoft's public registry, add the two hosts the workflow's comment names to `allowed-endpoints`.

### Make an identity that can only read

By default, what-if asks for the right to write each resource. The recipe passes `--validation-level ProviderNoRbac`, which `az` takes since 2.76 and which asks for the right to read them, so the identity needs two things: to read, as the Reader role can, and the action `Microsoft.Resources/deployments/whatIf/action`. These commands make a role with both and an identity that holds it on one resource group:

```sh
az role definition create --role-definition '{
  "Name": "Read and what-if",
  "Description": "Reads resources and previews deployments",
  "Actions": ["*/read", "Microsoft.Resources/deployments/whatIf/action"],
  "AssignableScopes": ["/subscriptions/<subscription id>"]
}'
az ad sp create-for-rbac --name costroid-what-if --role "Read and what-if" \
  --scopes "/subscriptions/<subscription id>/resourceGroups/<resource group>"
```

A new role can take a few minutes to be found. The last command prints the values of three secrets: `appId` is `AZURE_CLIENT_ID`, `password` is `AZURE_CLIENT_SECRET` and `tenant` is `AZURE_TENANT_ID`. The fourth, `AZURE_SUBSCRIPTION_ID`, is your subscription's id.

To store no password, run `init` with `--auth oidc` and [make the identity](#sign-in-with-no-stored-key) with this role.

## Price a CloudFormation stack on each pull request

[`recipes/github-cloudformation-change-set.yml`](../recipes/github-cloudformation-change-set.yml) is the same workflow for a repository of CloudFormation templates, of a [SAM app](#large-templates-and-sam) or of a [CDK app](#the-cdk). It makes a change set from the pull request's template, prices it and comments with the month's cost of what changes and with what the change adds. It then deletes the change set. It deploys nothing, runs no coding agent and reads no model key.

1. Run `costroid init github --agent none`, which writes this recipe where the repository holds CloudFormation and no Terraform, Pulumi or Bicep. It names your template, and for a CDK app it adds the step that writes one. Or copy the recipe to `.github/workflows/costroid.yml`.
2. Set `TEMPLATE_FILE`, `STACK_NAME` and `AWS_REGION` in the workflow, those that `init` did not find.
3. [Make a key that cannot deploy](#make-a-key-that-cannot-deploy), and set the two repository secrets, `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY`.
4. Open a pull request.

The check, the comment and [the policy](#the-policy) then work as they do [for a Terraform plan](#price-a-plan-with-no-agent), and [the same pull requests get no estimate](#what-gets-no-estimate). The key stands in the change set step alone. Costroid's step after it reads the change set from the runner's temp directory and a public price list. The change set is kept in no artifact.

The month's cost is that of the resources in the change set, and the comment says so:

```markdown
**Infrastructure, estimated: the change adds USD 45.85 a month, to USD 164.27 for 2026-12, for the resources that change. No infrastructure limit is set, so this estimate asks nothing of you.**
```

For a new stack that is every resource, and the comment does not say it. Set [`policy.infrastructure_increase`](#hold-what-a-change-adds) to hold what each pull request adds. [A budget for the whole month](#the-policy) can fail on these resources alone, and never pass on them.

- **The template changes nothing in the stack.** The job passes, and the comment says that there is nothing to price.
- **AWS refuses the template.** The `plan` job fails with AWS's reason in its log, and the comment says there is no estimate.
- **The stack runs.** It keeps the parameters it has. To price other values, add `--parameter-overrides Size=large` to the `aws cloudformation deploy` command.
- **The stack is new.** Give each parameter with no default a value in the same way. AWS keeps an empty stack of that name, in the status `REVIEW_IN_PROGRESS`, which costs nothing. The same `aws cloudformation deploy` creates it for real once you merge.
- **The template is over 51,200 bytes.** [Name a bucket](#large-templates-and-sam) in `TEMPLATE_BUCKET`.
- **A nested stack that changes** is priced with the stack around it. The step makes a second change set then, of all of them, and deletes both. Its resources are named as `shop/Jobs/Worker`. Where AWS refuses the second one, the nested stack is named and has no price, and the job's log has AWS's reason. AWS does not show the value of a secret parameter. So the second one of a new stack takes the default, and where there is none, `****` stands in. When that changes which resources the stack has, the nested stack has no price either. [The key](#make-a-key-that-cannot-deploy) needs the nested stacks in its policy.
- **[Several stacks](#several-stacks)** go in one list, in `STACK_NAME`.

### Several stacks

`STACK_NAME` takes a list, with a space between the names. A stack with a template of its own is written with it, and any other takes `TEMPLATE_FILE`:

```yaml
env:
  TEMPLATE_FILE: infra/shop.yaml
  STACK_NAME: shop-dev shop-prod jobs=infra/jobs.yaml
```

The step makes a change set of each, one after the other. One comment states the sum of them, and its table names the stack beside each resource. [The limits you set](#the-policy) hold that sum.

- **A stack that AWS refuses.** The others keep their figures. The comment names the stack that has none, no limit counts as kept, and the `plan` job fails with AWS's reason in its log. A stack that the list holds twice has no price either, until you take one out.
- **A stack that reads another's output** with `Fn::ImportValue`. AWS makes its change set only once the other stack exports the value. So a pull request that adds both sides gets no estimate of the second stack until the first is deployed.
- **The key** needs each stack in its policy, as one more entry of the first statement's `Resource`.
- **The usage file** in the repository's root holds for all of them. A resource's name starts with its stack, as `shop-prod/Worker`.
- **Another Region.** All the stacks of a list are in `AWS_REGION`. The stacks of a [CDK app](#the-cdk) each go to the Region the code gives them.

### Make a key that cannot deploy

A change set changes nothing until someone executes it, which takes a right of its own, `cloudformation:ExecuteChangeSet`. This policy does not give it. Put your account, Region and stack in place of the ones here:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "cloudformation:CreateChangeSet",
        "cloudformation:DeleteChangeSet",
        "cloudformation:DescribeChangeSet",
        "cloudformation:DescribeStacks",
        "cloudformation:GetTemplate",
        "cloudformation:GetTemplateSummary"
      ],
      "Resource": "arn:aws:cloudformation:us-east-1:111122223333:stack/my-stack/*"
    },
    {
      "Effect": "Allow",
      "Action": "cloudformation:CreateChangeSet",
      "Resource": "arn:aws:cloudformation:us-east-1:aws:transform/*"
    },
    {
      "Effect": "Allow",
      "Action": "ssm:GetParameters",
      "Resource": "*"
    }
  ]
}
```

The second statement is for a template with a transform, such as SAM's, and the third for one that reads a parameter from the Parameter Store, as the CDK's do. Leave out what your template does not need. A nested stack is a stack of its own, named after the one around it. For a stack that has some, add `arn:aws:cloudformation:us-east-1:111122223333:stack/my-stack-*/*` to the first statement's `Resource`. When AWS wants to read something else to work out the change, the step fails and its log names the right to add.

To sign in with a role in place of a key, run `init` with `--auth oidc` and [make the role](#sign-in-with-no-stored-key) with this policy.

### Large templates and SAM

CloudFormation takes a template of up to 51,200 bytes as it is, and reads a larger one from a bucket. It also reads the code of a SAM app's functions from one. Name a bucket of yours in `TEMPLATE_BUCKET`, in the stack's Region. The step then uploads the template, and each file and directory it names, under `costroid/`. Let the key read and write there, with this statement beside those above:

```json
{
  "Effect": "Allow",
  "Action": ["s3:GetObject", "s3:PutObject"],
  "Resource": "arn:aws:s3:::my-bucket/costroid/*"
}
```

A SAM app needs nothing else: no `sam build`, no language on the runner and no more hosts. The step uploads the code as it stands in the repository and runs none of it, since no price depends on it. That code is not what your deployment built, so the change set lists each function as changed. What the change adds stays right, because the price of a function comes from its settings.

- A lifecycle rule on `costroid/` clears the uploads.
- Whoever can push a branch can have the template name any file on the runner, the job's key among them. So let only those who may hold that key read `costroid/`.
- A function that is a container image has no file to upload. For such an app, run `sam build` in a step of its own. Then make the change set with `sam deploy --no-execute-changeset --no-fail-on-empty-changeset --stack-name "$STACK_NAME"` in place of `aws cloudformation deploy`, and name the bucket, the image repository and the capabilities as your deployment does. The rest of the step reads its answer as it is.

A function has no monthly charge, so the first comment says only [by how much the price of its use moves](#what-a-change-does-to-the-price-of-use). State the use of all of them in [`costroid-usage.yaml`](usage-file.md) in the repository's root, and the comment says what more memory or another architecture adds a month:

```yaml
version: 1
resources:
  AWS::Lambda::Function:
    requests: 1000000
    average_duration_ms: 120
```

### The CDK

The CDK writes a template for each stack, so `init` adds a step that has it do so before `Change set`. The step runs the branch's code and gets no credential:

```yaml
      # Has the CDK write the templates, which runs the branch's code, so this step
      # gets no credential. Put what else your app needs to be built before it.
      - name: Synthesize
        run: |
          npm ci
          xargs npx cdk synth --quiet --no-notices <<<"$STACK_NAME"
          # Names the template of each nested stack by its file, for the next step to
          # upload.
          find cdk.out -name '*.template.json' | while read -r template; do
            jq '(.Resources[]? | select(.Metadata["aws:asset:property"]? == "TemplateURL")) |= (.Properties.TemplateURL = .Metadata["aws:asset:path"])' "$template" >"$RUNNER_TEMP/template.json"
            cp "$RUNNER_TEMP/template.json" "$template"
          done
```

The lines before `cdk synth` follow your lock file: `npm`, `yarn`, `pnpm`, or `pip` for an app in Python with a `requirements.txt`. The hosts they install from are in `allowed-endpoints`. For anything else, write the install there yourself, and `init` says so where it found no list of packages.

`STACK_NAME` lists the stacks, each by the name `npx cdk list` prints first. `init` lists those your code names, ten at most, so take out the ones you do not deploy. A stack of a stage has the stage's name before its own, as `Prod/Shop`. In place of a template in the repository, the `Change set` step reads the one the CDK wrote for each. What AWS calls the stack, and its account and Region where your code states them, come from the CDK too.

A stack your code gives no Region goes to `AWS_REGION`. One of another account than the key's gets no change set, and the comment names it. So does a name the app has no stack of.

Most of the CDK's templates are too large to go without a bucket, so the step uploads them to the one that `cdk bootstrap` made. Give the key the statement of [the part above](#large-templates-and-sam) for that bucket in each Region, such as `arn:aws:s3:::cdk-hnb659fds-assets-111122223333-us-east-1/costroid/*`.

- **The app looks something up in AWS.** The step cannot ask, so commit `cdk.context.json`, and give the stack its account and Region in the code.
- **The app needs more than its packages**, such as a web page it uploads or another package of the repository. Build it in the same step, before `cdk synth`.
- **The branch's code runs in the job that later holds the key.** Whoever can push a branch can change what that job runs. So give the key the policy above and no more.

## Price a Pulumi stack on each pull request

[`recipes/github-pulumi-preview.yml`](../recipes/github-pulumi-preview.yml) is the same workflow for a repository of Pulumi programs. It runs `pulumi preview` on the pull request's program, prices the answer and comments with the month's cost and what the change adds. It deploys nothing, runs no coding agent and reads no model key.

**A preview runs the program of the branch, with your credentials beside it.** Azure's what-if and an AWS change set only send a template to the cloud. A Pulumi program is code, and in the preview step it can read each secret of that step. So whoever can push a branch to the repository can use them, before anyone reviews the change. The recipe keeps them in that step alone and lets the job reach only the hosts it lists. The rest is yours: give it [credentials that can only read](#make-credentials-that-can-only-read).

1. Run `costroid init github --agent none`, which writes this recipe where the repository holds a `Pulumi.yaml` and no Terraform. Or copy it to `.github/workflows/costroid.yml`.
2. Set `PULUMI_DIRECTORY` to the directory of `Pulumi.yaml`, and `PULUMI_STACK` to the stack, as `organization/project/stack`.
3. [Make the credentials](#make-credentials-that-can-only-read), and set the three repository secrets, `PULUMI_ACCESS_TOKEN`, `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY`.
4. Open a pull request.

The check, the comment and [the policy](#the-policy) then work as they do [for a Terraform plan](#price-a-plan-with-no-agent), and [the same pull requests get no estimate](#what-gets-no-estimate). Costroid's step reads the preview from the runner's temp directory and a public price list. The preview is kept in no artifact, since it [can hold a secret](#before-you-share-a-preview).

- **The preview fails.** The `plan` job fails, and the comment says there is no estimate. The log leaves the reason out, because it can hold what the program prints. Run `pulumi preview` on your machine to read it.
- **The program is not in TypeScript.** Put the hosts it installs from in place of `registry.npmjs.org:443`: `pypi.org:443` and `files.pythonhosted.org:443` for Python, `proxy.golang.org:443` and `sum.golang.org:443` for Go. A program in YAML needs none.
- **Another cloud.** Put the names and the hosts of [your cloud's credential](#sign-in-another-way) in place of AWS's. The `pulumi` command reads the same variables as Terraform's providers do.
- **Several stacks.** Repeat the preview step for each. In the later ones, put `cat "$RUNNER_TEMP/answer.json" >>"$RUNNER_TEMP/preview.json"` in place of the `mv` line.
- **The state is not in Pulumi Cloud.** Set `PULUMI_BACKEND_URL` to your bucket, and `PULUMI_CONFIG_PASSPHRASE` from a secret, in place of the token. The cloud key then needs to read the bucket. Whoever has the passphrase can read every secret of the stack.

### Make credentials that can only read

**The Pulumi token.** Do not use a personal token: it can do whatever you can. In the Pro and Enterprise editions, make an [organization access token](https://www.pulumi.com/docs/administration/concepts/access-tokens/) with a custom role that has Stack Read on this one stack. In the Essentials edition, choose the permission Read, which covers every stack of the organization. Stack Read can run a preview and cannot update a stack. It can still read the stack's secrets, so keep the passwords of a production stack out of a repository whose branches many people can push to.

**The cloud key.** A preview compares the program with the stack's state, so it asks your cloud for little: who the key belongs to, and what the program looks up, such as the newest image or the default network. Start from a user or a role with no rights, run the preview, and add the reads it names. On Azure, the `Reader` role does. On Google Cloud, `roles/viewer` does.

To sign in with a role in place of a key, run `init` with `--auth oidc` and [make the role](#sign-in-with-no-stored-key) with those rights. It writes AWS's sign-in. The job may then ask GitHub for a token, and the branch's program can do so too, so let the role trust this repository and nothing more, and keep it to reading.

## Say what a Kubernetes change asks for

A pull request that raises `resources.requests` in a chart, adds a replica or lifts an autoscaler's limit costs money, and no Terraform plan shows it. `costroid infra manifests` compares the rendered manifests of the base branch with those of the change, and says how much more or less CPU and memory the pods ask for. It reaches no cluster and needs no key. Once you state the cluster's region, [volumes and load balancers have a price](#price-what-is-billed-apart-from-the-nodes), and once you name one of its nodes, so does [the room that the pods take](#say-what-the-room-is-worth).

```sh
helm template shop charts/shop --values charts/shop/values-production.yaml > after.yaml
git worktree add ../base origin/main
(cd ../base && helm template shop charts/shop --values charts/shop/values-production.yaml) > before.yaml
costroid infra manifests --before before.yaml --after after.yaml
```

Any renderer will do: `kubectl kustomize`, `kustomize build`, `helmfile template`, or the plain files themselves. With several environments, give two directories with one file for each, such as `before/production.yaml` and `after/production.yaml`. The file's name is what the comment calls it. Rendered manifests can hold Secrets, so do not commit them or upload them. Costroid keeps the names, the counts and the sizes of the pods, and nothing else of the files.

On a pull request, the comment opens with the sentence:

```markdown
**Kubernetes: the change asks the cluster for 4.5 vCPU and 9.75 GiB more, and for 6.5 vCPU and 13.75 GiB more when it is scaled out.**
```

A table under **What the pods ask for** has the workloads that changed:

```markdown
| Workload | Pods | One pod, before | One pod, after | All, before | All, after |
| --- | --- | --- | --- | --- | --- |
| StatefulSet `db` | 1, then 3 | 2 vCPU, 4.375 GiB | 2 vCPU, 4.375 GiB | 2 vCPU, 4.375 GiB | 6 vCPU, 13.125 GiB |
| Deployment `shop` | 2 to 10 | 0.25 vCPU, 512 MiB | 0.5 vCPU, 1 GiB | 0.5 vCPU, 1 GiB to 2.5 vCPU, 5 GiB | 1 vCPU, 2 GiB to 5 vCPU, 10 GiB |
```

The bill does not move with each request. Where a cluster has nodes of its own, it moves when a node is added or removed, so a change that fits in the free room adds nothing. The sentence says how much of that room the change takes or gives back, and [a node's price](#say-what-the-room-is-worth) says what it is worth.

### Put it on each pull request

[`recipes/github-kubernetes.yml`](../recipes/github-kubernetes.yml) is a whole workflow for GitHub. It runs no coding agent and needs no secret. The [GitLab template](gitlab-infrastructure.md#kubernetes-manifests) and the [pipeline for Azure DevOps](azure-devops.md#kubernetes-manifests) render both sides in the same way and state the same table.

1. Run `costroid init --agent none`, which takes the host from your remote. It writes the file for your host. Where the repository holds Terraform too, that file [checks both](#beside-a-plan-or-an-agent). Or copy the recipe to `.github/workflows/costroid.yml`.
2. Read the lines of `DEPLOYMENTS`: a name, then the command that prints its manifests. `init` takes them from the `helm` commands of your workflows and pipelines and from Argo CD's Applications, for a chart of the repository and for [one of a registry](#a-chart-of-a-registry). Where Flux deploys from the repository, it writes [one line for each cluster](#a-cluster-that-flux-syncs), and for a helmfile [one for each environment](#a-helmfile). Where nothing deploys a chart of the repository, it writes a line for each values file beside the chart. It adds the Kustomize overlays that no other one builds on. Correct what you deploy in another way. Each line has a name of its own, and one that starts with `#` is left out.
3. Open a pull request.

One comment names five deployments at most, so put production first.

- **The chart has dependencies.** Where the repository does not keep them under `charts/`, `init` writes `helm dependency update charts/shop >&2 &&` in front of the command. On GitHub it adds the registry to `allowed-endpoints`, and for Docker Hub, `charts.bitnami.com`, `ghcr.io` and `quay.io` the hosts that they send a download to. Another registry that sends it elsewhere needs that host there too: the log of the blocked step names it. This takes the newest version that `Chart.yaml` allows. To take the ones of `Chart.lock`, run `helm repo add` for each repository and then `helm dependency build`.
- **A deployment cannot be rendered.** The job fails, and its log has the message of Helm or Kustomize. The comment says that the manifests of that deployment could not be read, and states the others.
- **A deployment is new.** The base branch renders nothing for it, so all of it counts as new, and the comment says so. The job's log has a warning, because a command that fails on the base branch for another reason looks the same.
- **A pull request from a fork** renders too on GitHub, since the job holds no secret. Its token cannot post, so [`recipes/github-follow-up.yml`](../recipes/github-follow-up.yml) posts the `costroid` check for it, with the same sentence and table, once the workflow ends. Copy that recipe to `.github/workflows/costroid-follow-up.yml` on the default branch. It posts no comment, and it says that the fork's own run read the manifests. It reads the rows and the note of a job with no `infrastructure-project`, as the recipe's is. On GitLab and on Azure DevOps, nothing runs for a fork.

The check is `neutral`, whatever the pods ask for, and does not block a merge. No key of `costroid.yml` limits the CPU and the memory or what their room is worth, and no row of them goes to a ledger. What is priced apart from the nodes is an estimate like any other, so [the policy](#the-policy) holds it. On Azure DevOps, and on GitLab with `COSTROID_GATE` set, the report's job shows a warning where nothing limits the change, as it does for any change with no limit.

### A chart of a registry

A chart that someone else publishes needs no copy in the repository. Name it in `DEPLOYMENTS` as you install it, with its version and your values file:

```yaml
  DEPLOYMENTS: |
    db helm template db oci://registry-1.docker.io/bitnamicharts/postgresql --version 18.12.34 --values deploy/db.yaml
    ingress helm template ingress ingress-nginx --repo https://kubernetes.github.io/ingress-nginx --values deploy/ingress.yaml
```

- **A new version of the chart, or another `--set`,** counts only where each side reads its own. The base branch and the change run the same line of `DEPLOYMENTS`, so a version that stands in that line is the same on both. Keep the version in a file of the repository: as a dependency in a `Chart.yaml` of your own, or in an Application of Argo CD.
- **An Application of Argo CD** that names a chart states its version, its values and its parameters itself. `init` writes a command that reads them from the Application with `yq`, which GitHub's and Microsoft's runners and the image of the GitLab template hold. A runner of your own needs `yq` of `mikefarah/yq`, 4.47 or later. A change to any of the three then counts. An Application that the change adds counts as new, and all that one asked for counts as less when the change takes it out. The comment then says that the command prints nothing after the change, because an Application that only moved to another file looks the same. When one names another chart, another registry or another values file, correct its line. Take the line out once the Application is gone.
- **A registry that asks for a sign-in** is left out by `init`, because the job holds no secret.

### A cluster that Flux syncs

With Flux, the version and the values of a chart often stand in two places: a base, and a patch for each cluster. `costroid infra flux` puts them together. Name the directory that the cluster syncs, and it prints the manifests that Flux deploys from it:

```sh
costroid infra flux clusters/production > production.yaml
```

It follows each Kustomization of Flux to its directory, with its patches, its target namespace and its variables, and builds that with `kubectl kustomize`. It renders each HelmRelease with `helm template`, from the chart, the version and the values that the repository states. Where an ArtifactGenerator puts the source of a Kustomization together from parts of the repository, it copies those parts as Flux does. A change to a base that two clusters share then counts in both, and so does a release that the change adds. It needs `kubectl` and `helm` on the machine, reaches no cluster, and writes nothing into the repository.

`init` writes the line for each cluster that `flux bootstrap`, a FluxInstance or the chart of one syncs from the repository, and otherwise for each directory of Kustomizations that no other one syncs:

```yaml
  DEPLOYMENTS: |
    production costroid infra flux clusters/production
    staging costroid infra flux --skip billing clusters/staging
```

In the recipe for GitHub, a step installs Costroid first where a line calls it. Add the host of each chart to `allowed-endpoints`, as `init` does.

- **A chart that takes a sign-in** cannot be fetched, since the job holds no secret, and the job fails with the name of its HelmRelease. `--skip billing` leaves that release out on both sides, or `--skip apps/billing` with its namespace. `init` writes it for a chart whose source names a Secret.
- **A value that the repository does not tell** is one of a Secret that SOPS encrypted, of a SealedSecret or an ExternalSecret, or of an object that only the cluster holds. A release is then rendered without those values, and a variable of a Kustomization reads `not-read`, or what the manifest falls back on, as the 2 of `${PODS:=2}`. The job's log names each. Where the change moves such a release, or a manifest that falls back on another value, the comment names the release or the Kustomization too, and says which Secret or other object its values come from. Where such a value is a number of pods or a size, state it in the repository or leave its release out.
- **A part that is not read** and that the pull request changes is named in the comment: a new encrypted value, or another version of a release that is left out. So is a Kustomization or a chart that comes from another Git repository, or from another branch or tag of this one.
- **A version that floats,** such as `1.x` or a tag, is what the registry holds when the job runs, on both sides. Flux finds a new one with no pull request, and nothing here sees that.
- **A suspended** HelmRelease or Kustomization counts like the others. The log says that Flux deploys no change to it until it is resumed.
- **A cluster that deploys to others** names them with `kubeConfig` on a Kustomization or a HelmRelease. What goes to them counts in the line of this cluster, once for each of them. The comment names it with the name of the kubeConfig's Secret or ConfigMap before the namespace, as `east:web/shop`, and the log names each such object. A StorageClass, an IngressClass or a GatewayClass has no namespace, so where two of the clusters hold one of the same name, one of the two counts for both.
- **A directory that Flux cannot build** fails the job with its name, also where only one app of a cluster is wrong. `--skip` leaves its Kustomization out until it is corrected. The log names a word after `--skip` that no HelmRelease or Kustomization has for a name.
- **Files that `.sourceignore` keeps out of Flux** are read all the same.
- **What the repository deploys beside Flux** gets no line from `init`. Add one for it.

### A helmfile

`costroid infra helmfile` prints the manifests that [helmfile](https://helmfile.readthedocs.io) deploys to one environment:

```sh
costroid infra helmfile --environment production > production.yaml
```

It runs `helmfile template`, so the releases, the values, the versions and the patches are those of helmfile itself. Where helmfile is not installed, it runs helmfile's own image with `docker`, pinned by its digest. It reaches no cluster and no secret store.

`init` writes a line for each environment that the helmfile names, and one with no `--environment` where it names none. It leaves out the environment `default` where there are others:

```yaml
  DEPLOYMENTS: |
    production costroid infra helmfile --skip billing --environment production
    staging costroid infra helmfile --skip billing --environment staging
```

For a helmfile that is not at the repository's root, the line says where it is, as in `--file deploy/helmfile.yaml`. In the recipe for GitHub, a step installs Costroid first, and `allowed-endpoints` needs the host of each chart and those of the image, `ghcr.io:443` and `pkg-containers.githubusercontent.com:443`. `init` adds them. In the template for GitLab, it has the job run in helmfile's image.

- **An encrypted value,** in a file under `secrets` that SOPS keeps, needs no key here. The release renders with `not-read` in its place, and so it does for a reference such as `ref+vault://`. The job's log names the file and the release. Where the change moves the release, the comment names it too, and says that its values are in an encrypted file or in which kind of secret store. Where such a value is a number of pods or a size, state it in the repository or leave its release out.
- **A part that is not read** and that the pull request changes is named in the comment, as a HelmfileRelease.
- **A chart that takes a sign-in** cannot be fetched, since the job holds no secret. `--skip billing` leaves the release of that name out on both sides, in every namespace. `init` writes it where the chart's repository states a user name, a password or a certificate. A change to the chart, the version or the values of a release that is left out is named in the comment too.
- **A variable of the environment** that a template takes with `requiredEnv` and that the job does not hold reads `not-read`, a second one `not-read-2`, and so on. The log names each, and the comment names it beside each release that the change moves and that takes it. One that it takes with `env` is empty, as helmfile has it. To state one, write it in front of the command: `production REGION=eu-central-1 costroid infra helmfile --environment production`.
- **A value that is not read and that a template compares or converts,** as in `{{ if eq (requiredEnv "STAGE") "live" }}` or `{{ requiredEnv "PODS" | int }}`, leaves no mark in the release. Such a number is 0. Where the change moves anything of the environment, the comment names the variable, the secret store or an encrypted file, and says that a number of pods can rest on it. It cannot say of which release. A reference that a template reads by itself, with `fetchSecretValue`, is not named where the template then converts it.
- **A release for several clusters,** with one name and another `kubeContext` for each, counts once for each cluster. The comment names its workloads with the cluster before the namespace, as `eu:web/shop`.
- **A name after `--skip`** that no release has is named in the log, and leaves nothing out.
- **A helmfile can run commands of its own,** through hooks of `prepare` and `cleanup` and through `exec` in a template, as it does for `helmfile template`. The job holds no secret and has read rights alone: keep it so.

### Price what is billed apart from the nodes

A cluster's cloud bills some things whatever its nodes do: the disk of each volume claim, the load balancer of a Service, and on EKS Fargate and GKE Autopilot each pod. Say in `costroid.yml` where the cluster is, and the job that reads the manifests prices them, on GitHub, GitLab and Azure DevOps:

```yaml
kubernetes:
  - name: production
    region: eu-central-1
  - name: preview
    region: europe-west3
    billed_by: requests
```

- **`name`** is the deployment, as its file is named: `production` for `production.yaml`. An entry without a name stands for each deployment that no other entry names, so a repository with one cluster states the region alone.
- **`region`** is written as the cloud writes it, and tells the cloud too: `eu-central-1` is AWS, `europe-west3` Google Cloud and `westeurope` Azure.
- **`billed_by: requests`** is for EKS Fargate and GKE Autopilot, which bill what each pod asks for. Leave it out for a cluster with nodes.
- **`storage_classes`** names the disk type of a storage class whose own manifest is not among the rendered ones, as in `{fast: io2, default: gp3}`. `default` is for claims that name no class.

A claim of 200 GiB then costs what the same disk costs in Terraform. Each resource is a row under the name of its deployment, such as `PersistentVolumeClaim shop/data-db-0`. Its cost is in the month's estimate, in what the change adds, in [the policy](#the-policy) and in the rows a ledger takes. The prices are the providers' own, as for [a plan in the action](#price-a-plan-in-the-action), and Google's need [a key](#make-a-google-api-key). The recipe for GitHub lets the job reach their price lists. A job of your own that runs `harden-runner` in block mode has to: add `pricing.us-east-1.amazonaws.com:443` for AWS, `prices.azure.com:443` for Azure or `cloudbilling.googleapis.com:443` for Google Cloud to its `allowed-endpoints`.

At a terminal it takes two commands. The first writes a plan for each deployment into a new directory, with sizes, counts and names in it and nothing else of the manifests:

```sh
costroid infra manifests --before before.yaml --after after.yaml --billed billed
costroid infra estimate --plan billed
```

What each thing is priced as:

| In the manifests | AWS | Google Cloud | Azure |
| --- | --- | --- | --- |
| A volume claim, each pod's claim of a StatefulSet, and each pod's ephemeral volume with a claim | `aws_ebs_volume` | `google_compute_disk`, or `google_compute_region_disk` for a class with `replication-type: regional-pd` | `azurerm_managed_disk` |
| A Service of type `LoadBalancer` | `aws_elb`, or `aws_lb` where an annotation or its class asks for a Network Load Balancer, and with `billed_by: requests` | `google_compute_forwarding_rule` | `azurerm_public_ip` |
| An Ingress of the cloud's own class | `aws_lb`, one for each group of Ingresses | `google_compute_global_forwarding_rule`, or `google_compute_forwarding_rule` for `gce-internal`, one for HTTP and one for HTTPS | |
| A Gateway of the cloud's own class | `aws_lb` | `google_compute_global_forwarding_rule`, or `google_compute_forwarding_rule` for a class of one region, one for each port | |
| A pod, with `billed_by: requests` | the vCPU and memory of the size that Fargate rounds it up to | the vCPU, memory and ephemeral storage that Autopilot bills it for | |

- **The disk's type** comes from the StorageClass in the manifests. Without it, `gp3` or `io2` as a class's name is read as that type on AWS, and `standard-rwo`, `premium-rwo`, `managed-csi` and the other classes that GKE and AKS make are known. EKS makes none that is the default, and most public charts name none. So a claim there that names no class is left out, and the comment says so, until `storage_classes: {default: gp3}` states the disk of yours.
- **IOPS** of `iopsPerGB` or `iops` in a class are counted up to what [AWS gives the type](https://docs.aws.amazon.com/ebs/latest/userguide/ebs-volume-types.html), since [the driver](https://github.com/kubernetes-sigs/aws-ebs-csi-driver/blob/master/docs/parameters.md) asks for no more.
- **A volume whose claim the change takes out** is counted on where nothing deletes it: its class has `reclaimPolicy: Retain`, or the claim has `helm.sh/resource-policy: keep` or Argo CD's `Prune=false`. The estimate says so on the volume.
- **A claim that is there** cannot ask for less or take another kind of disk. Where the change does that, the estimate prices what the manifest states and says that the claim has to be made again.
- **An Ingress on AWS** gets an Application Load Balancer from the AWS Load Balancer Controller or from EKS Auto Mode when its class is `alb`, or one that an IngressClass in the manifests gives to either. The Ingresses of a group share one, which the comment shows as `IngressGroup` with the group's name. The group, the scheme and the capacity come from the Ingress's annotations and from the IngressClassParams of its class. Without the class in the manifests, an Ingress that names no group counts alone, and the comment says so. One of a class with another name counts where it has the controller's annotations, unless the name is that of another controller, such as `nginx`. The comment then names it without a price. The older annotation `kubernetes.io/ingress.class` takes nothing from an IngressClassParams, as in the controller, and EKS Auto Mode does not read it. [The controller's guide](https://kubernetes-sigs.github.io/aws-load-balancer-controller/latest/guide/ingress/annotations/) has the annotations, read 2026-12-24.
- **An Ingress on GKE** gets a load balancer when it names no class, or when the annotation `kubernetes.io/ingress.class` is `gce` or `gce-internal`. GKE leaves one with an `ingressClassName` to other controllers, as [Google's page](https://docs.cloud.google.com/kubernetes-engine/docs/concepts/ingress) says, read 2026-12-24.
- **A Gateway** is priced for the classes `gke-l7-global-external-managed`, `gke-l7-gxlb`, `gke-l7-regional-external-managed` and `gke-l7-rilb` on GKE. On AWS it is priced when the manifests hold its GatewayClass, whose controller is `gateway.k8s.aws/alb` or `gateway.k8s.aws/nlb`.
- **A load balancer whose manifest the change takes out** is counted on where Helm or Argo CD keeps its Service, Ingress or Gateway in the cluster, by the same two annotations as for a claim. So is one that AWS's controller does not delete, because its attributes hold `deletion_protection.enabled=true`.
- **A capacity that AWS's controller has reserved** stays when the change takes its setting out, and the estimate counts it on and says so. To give it back, state `CapacityUnits=0`.
- **Google's price for the first five forwarding rules** is one price, so a second Ingress may add nothing. An internal Ingress or Gateway for HTTP is billed for three proxies for each rule instead.
- **A pod on Fargate** is billed for a size of AWS's table: what it asks for with 256 MB more, rounded up. [AWS's page](https://docs.aws.amazon.com/eks/latest/userguide/fargate-pod-configuration.html) has the sizes, read 2026-12-24.
- **A pod on Autopilot** that asks for less than the least, or for too little memory or CPU for the other, is billed for what GKE raises it to. [Google's page](https://docs.cloud.google.com/kubernetes-engine/docs/concepts/autopilot-resource-requests) has the limits, read 2026-12-24. They are those of a cluster that allows bursting. A pod that has nodes to itself, or that `cluster-autoscaler.kubernetes.io/safe-to-evict: "false"` keeps where it is, is raised to 0.5 vCPU and 512 MiB at least.
- **An autoscaled workload** counts its least number of pods and of their volumes, and the comment says so. `pods` in the usage file states the average.
- **A Job, a CronJob and a DaemonSet** cost what they run for, or on how many nodes, and the manifests tell neither. They are left out until [the usage file](usage-file.md) states `pod_hours` for the first two and `nodes` for the last. Fargate runs no DaemonSet.
- **A cluster in Terraform** may state what its Autopilot pods request too, as `pod_vcpus` and `pod_memory_gb` of its `google_container_cluster`. State the pods in one of the two places, or the estimate counts them twice.

A key of the usage file is an object's kind, or its kind and name:

```yaml
version: 1
resources:
  CronJob nightly:
    pod_hours: 7.75
  DaemonSet:
    nodes: 3
  Deployment shop/web:
    pods: 4
```

Left out, and named in the comment where the manifests hold one: a volume of another driver, such as a shared file system, a Service whose controller is not the cloud's, a Gateway whose class the manifests do not tell, such as one of Istio or one for several clusters, an Ingress or a Gateway of Azure's Application Gateway or its Application Gateway for Containers, the rules of an AKS cluster's shared load balancer, and pods on Spot, on a compute class or with a GPU. The manifests say nothing of snapshots and of the data that volumes and load balancers carry.

### Say what the room is worth

Name one node of the cluster in `costroid.yml`, and the sentence says what the CPU and the memory are worth on it:

```yaml
kubernetes:
  - name: production
    region: eu-central-1
    node: m7g.xlarge
```

```markdown
**Kubernetes: the change asks the cluster for 4.5 vCPU and 9.75 GiB more, room worth USD 90.68 to USD 167.40 a month. When it is scaled out, it asks for 6.5 vCPU and 13.75 GiB more, room worth USD 127.88 to USD 241.80 a month.**
```

This node has 4 vCPU and 16 GiB. The prices of this example are invented, and the node costs USD 148.80 for the 744 hours of December. A cluster adds a node when it runs out of CPU or of memory, whichever comes first:

- **CPU first**: 4.5 vCPU of the node's 4 is 1.125 nodes, so USD 167.40.
- **Memory first**: 9.75 GiB of its 16 is 0.609375 nodes, so USD 90.68.

The comment states both, since the manifests do not say which one your nodes run out of. Where a change moves CPU alone, or memory alone, it says "at most". Where a change adds CPU and takes memory away, or the other way round, it states the two apart, one more and the other less:

```markdown
**Kubernetes, batch: the change asks the cluster for 2 vCPU more and 4 GiB less, room worth USD 74.40 more a month where nodes run out of CPU first and USD 37.20 less where they run out of memory first.**
```

It is the worth of room, and no charge. The bill moves when the cluster adds or removes a node, which it does for many changes together. So the month's estimate, the policy and a ledger's rows hold nothing of it.

`node` takes a machine type of AWS, Google Cloud or Azure, and the job reads its price on demand from the provider's price list, as for [a plan in the action](#price-a-plan-in-the-action). Google's need [a key](#make-a-google-api-key). Where you know better than the list, state it:

```yaml
kubernetes:
  # A node at the price you pay, after a discount.
  - name: production
    region: eu-central-1
    node: { type: m7g.xlarge, price_per_hour: 0.11, currency: EUR }
  # A machine in a data centre of your own. It needs no region.
  - name: on-premises
    node: { vcpu: 64, memory_gib: 512, price_per_hour: 85, currency: TRY }
```

- **`price_per_hour`** and `currency` replace the list price, as for a Savings Plan, Spot or a machine you own. Nothing is converted.
- **`vcpu`** and `memory_gib` replace the size of the type. Every node keeps some of both for the system. To count what is left for pods, state what `kubectl describe node` shows under Allocatable.
- **The size of an Azure type** is not in Azure's price list. Costroid knows the D sizes from version 3 on up to 96 vCPUs, the E sizes from version 5 on up to 64 vCPUs, the F sizes from version 2 on, and the B sizes of version 2. For another one, state `vcpu` and `memory_gib` beside `type`.
- **An E2 shared-core type** of Google Cloud shows two vCPUs, and [GKE keeps 1.06 of them](https://docs.cloud.google.com/kubernetes-engine/docs/concepts/plan-node-sizes). So the comment prices `e2-micro`, `e2-small` and `e2-medium` with the 0.94 vCPU that is left for pods.
- **A node with GPUs** or other accelerators has no price here, because what a pod asks for in CPU and memory says little of what it takes of such a node. To price one all the same, state `vcpu`, `memory_gib` and `price_per_hour`.
- **What a DaemonSet asks of each node** is not in the price. The comment states it beside the sum.
- **A node pool of several types** has one price here, so name the type that most pods run on.

At a terminal, `costroid infra manifests` reads the same key from the `costroid.yml` of the directory it runs in, and builds the node's price where `--prices` names no bundle that holds it. A build for one AWS type in Frankfurt took 6 seconds on 2026-12-24.

### Beside a plan or an agent

Many repositories hold the Terraform of a cloud and what runs on its cluster. There `costroid init --agent none` writes one file that checks both, on GitHub, GitLab and Azure DevOps. One comment and one check hold the two sides, and the month is the sum of both.

- **Three jobs in place of one.** `changed` reads which files the pull request changes. `plan` signs in to your cloud. `kubernetes` renders the manifests and holds no secret. The two sides share no job, so a chart in a pull request never runs beside the cloud's credential.
- **What a change reaches.** A file that [a plan reads](#more-than-ten-plans) reaches that plan. A file of Terraform reaches no deployment, and neither does a file under `.github`, `.gitlab` or `.azuredevops`, or one in a plan's directory that is no YAML and in no chart or overlay. A file that a line of `DEPLOYMENTS` names always does. Every other file counts as a change of the deployments, because a chart can read any of them. A chart that Terraform installs from the repository reaches both sides.
- **The first pull request** adds the file, and so runs everything. So does a later change to it or to `costroid.yml`.
- **What the month is of.** The side that the change does not reach does not run, so the month does not hold it. The comment says so beside the figures: `This month leaves out the 2 Terraform plans that the pull request does not change.` [A budget for the month](#the-policy) is held against that sum.
- **A side that fails.** The other keeps its figures. The comment says which one is missing, and no limit counts as kept.
- **Terraform of no cloud with prices here**, such as a DNS provider's alone, is not planned, and `init` says so. When a cloud comes in later, `costroid doctor` names the directory that the file does not plan.
- **Terragrunt, Pulumi, CloudFormation and Bicep.** On GitHub, `init` writes both jobs too, and both run on each pull request, because Costroid does not follow which files those read. On GitLab and Azure DevOps, it writes the plan's job and says that the manifests are not read.

On GitLab, [a job that has nothing to do](gitlab-infrastructure.md#a-cluster-beside-terraform) starts and ends at once. On Azure DevOps, [all plans run](azure-devops.md#a-cluster-beside-terraform) where the change reaches one.

On 2026-12-24 this ran on GitHub's `ubuntu-24.04` runner, for a made repository with two Terraform configurations and a cluster that Flux syncs, under a budget for the month. The workflow was the one that `init` writes, but it ran on a push, built Costroid from its source, and printed the comment in place of posting it.

- Recorded GitHub Actions run 51537950298 changed the workflow and `costroid.yml`. Both plans and the Kubernetes job ran, and the title said `Within budget`.
- Run 51538170520 changed one configuration. One plan ran, and the Kubernetes job was skipped. The title said `Not over budget in what this pull request changes`, and that the month leaves out 1 Terraform plan and the Kubernetes deployments. The result object held `left_out.unchanged` with the same.
- Run 51538654832 changed the pods of the cluster. The Kubernetes job ran, and no plan did. The title said that the month leaves out 2 Terraform plans.

GitLab's and Microsoft's runners have not run it, and neither has a plan of a real cloud account beside a cluster.

To add the manifests to a workflow by hand, such as one that runs an agent, put them into the workflow that posts the comment. A pull request has one, and a second workflow's report would write over it. Take the steps of the recipe's `plan` job into a job of that workflow, and name the two directories on the step:

```yaml
      - uses: Costroid/costroid/action@<commit> # v<release>
        with:
          stage: estimate
          infrastructure-project: cluster
          manifests-before: ${{ runner.temp }}/before
          manifests-after: ${{ runner.temp }}/after
```

Then add that job to `needs` of the `report` job, and give the report `plan-result: ${{ needs.<job>.result }}`. Where a job prices a Terraform plan already, the two inputs can stand beside `infrastructure-plan` on its step instead, and nothing else changes.

On another build system, and beside a plan other than Terraform's on GitLab and Azure DevOps, render both sides and run the command above in the job that keeps the rows, with `--out` and the path of its rows file. The report reads what it writes beside that file, `costroid-rows.infrastructure.json`, so keep both in one artifact. To price the volumes and the load balancers too, add `--billed billed`, then run `costroid infra estimate --plan billed` with the same `--out` where that directory was written.

### What it counts

- **The pods that run all the time**: those of a Deployment, a StatefulSet, a DaemonSet, a ReplicaSet, a ReplicationController, an Argo Rollout and a Pod. A DaemonSet runs a pod on each node, so the comment states what one node is asked for, apart from the sum.
- **A pod's request**, as the scheduler reads it: its containers and its sidecars together, or its largest init container where that is more, with the overhead of its runtime class. A container with a limit and no request asks for its limit. A pod with neither asks for nothing, and the comment names it.
- **The replicas.** A HorizontalPodAutoscaler or a KEDA ScaledObject gives a least and a most, and the sentence states both.
- **The volumes of a StatefulSet** stay when it loses pods or is taken out, and they are billed until someone deletes their claims. So the comment says no less storage for it, unless the manifest sets `persistentVolumeClaimRetentionPolicy` to delete them. Claims under another name are new ones beside the old. Claims of another size count at that size. Kubernetes does not let a change to a StatefulSet resize them, so that holds once each is resized or made again.
- **The databases, queues, search clusters and monitoring** that an operator runs, [read from their resources](#what-it-reads-of-an-operators-resources).
- **An autoscaler on CPU use** counts in percent of the request. A pod that asks for twice the CPU at the same load is scaled out half as far, so the most is a limit and no forecast.

The sum leaves out a Job and a CronJob, whose cost is in how long they run. The table still shows them, with the pods that one run starts. A hook of Helm that runs only for a chart's tests, when the release is taken out or on a rollback is left out of both. Of a custom resource that another operator makes pods from, the comment names the resource and counts nothing for it. What an admission webhook or a LimitRange adds in the cluster is in no file, so nothing says it. A Vertical Pod Autoscaler changes the requests of running pods, so the comment names what it manages.

Where the change moves volumes or load balancers and `costroid.yml` does not state the region, the comment names them with no price.

### What it reads of an operator's resources

A database that an operator runs has no StatefulSet in the manifests. Its own resource states the instances, their requests and the size of their volumes, and the comment counts from there. A CloudNativePG cluster of three instances that goes from 100 GiB to 250 GiB reads as three claims that do.

| Operator | Read | What it makes |
| --- | --- | --- |
| [CloudNativePG](https://cloudnative-pg.io/docs/current/cloudnative-pg.v1) 1.31, `postgresql.cnpg.io/v1` | `Cluster` | A pod for each instance, with a claim for `storage`, `walStorage`, each tablespace and an ephemeral volume, and the managed services of type `LoadBalancer` |
| | `Pooler` | The pods of PgBouncer |
| [Strimzi](https://strimzi.io/docs/operators/latest/configuring.html) 0.45 and 1.4, `kafka.strimzi.io/v1beta2` and `v1` | `KafkaNodePool` | The nodes and their claims, one for each volume of `jbod` storage |
| | `Kafka` | The entity operator, Cruise Control and the exporter, a load balancer for the listener of type `loadbalancer` and one for each of its brokers, and in `v1beta2` the brokers where no pool has them, and ZooKeeper |
| | `KafkaConnect`, `KafkaMirrorMaker2`, `KafkaBridge` | Their pods |
| [Elastic Cloud on Kubernetes](https://www.elastic.co/docs/reference/cloud-on-k8s/api-docs) 3.6, `elasticsearch.k8s.elastic.co/v1`, `kibana.k8s.elastic.co/v1` and `logstash.k8s.elastic.co/v1alpha1` | `Elasticsearch` | The pods of each node set and their claims, 1 GiB each where the set states none |
| | `Kibana` | Its pods |
| | `Logstash` | Its pods and their claims, and each of its `services` of type `LoadBalancer` |
| [Prometheus operator](https://prometheus-operator.dev/docs/getting-started/design/) 0.96, `monitoring.coreos.com/v1` | `Prometheus`, and `PrometheusAgent` of `v1alpha1` | The pods of each shard with the Thanos sidecar, and their claims |
| | `Alertmanager`, `ThanosRuler` | Their pods and claims |
| [RabbitMQ cluster operator](https://www.rabbitmq.com/kubernetes/operator/using-operator) 2.23, `rabbitmq.com/v1beta1` | `RabbitmqCluster` | A pod and a claim for each node, and the Service where it is of type `LoadBalancer`, all with what `override` changes |
| Percona's for [XtraDB Cluster](https://docs.percona.com/percona-operator-for-xtradb-cluster/latest/) 1.20, `pxc.percona.com/v1` | `PerconaXtraDBCluster` | The nodes, HAProxy or ProxySQL, and the pod that keeps the binary logs |
| for [MySQL](https://docs.percona.com/percona-operator-for-mysql/latest/) 1.3, `ps.percona.com/v1` | `PerconaServerMySQL` | The servers, HAProxy, the router, Orchestrator and the binlog server |
| for [MongoDB](https://docs.percona.com/percona-operator-for-mongodb/latest/) 1.24, `psmdb.percona.com/v1` | `PerconaServerMongoDB` | The members of each replica set, those that do not vote, the arbiter, and with sharding the config servers and `mongos` |
| for [PostgreSQL](https://docs.percona.com/percona-operator-for-postgresql/operator.html) 2.9 and 3.1, `pgv2.percona.com/v2` | `PerconaPGCluster` | The instances, the logical replicas, PgBouncer, and the backup host with a claim for each repository on a volume |

Of a Percona resource, the comment also counts the sidecars for backups, logs and monitoring that it turns on, the claims of its own sidecars, and each Service of type `LoadBalancer`.

- **A size that is left out** is the operator's own. Elasticsearch and Kibana ask for 2 GiB of memory where nothing states a size. A pool of Kafka nodes in `v1beta2` takes the size of its `Kafka`. In `v1` a `Kafka` has no size to give, so the nodes of such a pool ask for nothing. A `v1beta2` `Kafka` that has pools and no `strimzi.io/node-pools` annotation is read as Strimzi 0.48 and newer read it: the nodes are those of the pools, and the `Kafka`'s own `replicas`, `storage` and `zookeeper` count for nothing. What a pool leaves out of its `template` comes from its `Kafka`, as the operator reads it. A Logstash asks for 1 CPU and 2 GiB and has a volume of 1.5 GiB for its data, and a RabbitMQ node asks for as much and has one of 10 GiB. Alertmanager and ThanosRuler ask for 200 MiB. Prometheus and Percona's databases ask for nothing until the resource says so.
- **The small containers that an operator adds** are not counted where their size is in no manifest. The one that reloads the configuration of Prometheus takes its size from a flag of the operator, and the init containers of RabbitMQ and Percona are gone once the pod runs.
- **A volume that is no longer needed** goes or stays as the resource says. CloudNativePG deletes the claims of an instance with it. Strimzi keeps them unless the storage has `deleteClaim: true`. Elastic's operator deletes those of an Elasticsearch node that goes, and with `volumeClaimDeletePolicy: DeleteOnScaledownOnly` it keeps those of a cluster that is taken out. For Strimzi, what a claim said before the change decides, so `deleteClaim: true` in the change that takes a broker away comes too late for its volume. The claims of a Logstash stay. Those of the Prometheus operator stay unless `persistentVolumeClaimRetentionPolicy` says otherwise. RabbitMQ's stay where the cluster goes to no nodes, and go with the cluster. Percona's stay unless the resource has the finalizer that deletes them with the cluster, such as `percona.com/delete-pxc-pvc`, and those of a ProxySQL that is turned off go by `percona.com/delete-proxysql-pvc`. The comment counts on what stays.
- **A volume that the operator does not let go** is counted as before, and a note on it says so. CloudNativePG refuses to take `walStorage` or a tablespace from a database, Elastic's operator refuses to take a claim from a Logstash or from the nodes of a set of an Elasticsearch, RabbitMQ's refuses to take the volume from a cluster, and Strimzi ignores a change of the type of a storage. Where Strimzi refuses a part of a change to a storage, such as a smaller volume, it ignores the rest of it too. With `resizeInUseVolumes: false`, CloudNativePG leaves the volumes that are there at their size, and a note on the larger ones says that too.
- **A volume that is there already** cannot always follow the resource. The Prometheus operator changes no claim that exists, and Percona's operators for XtraDB Cluster, MySQL and MongoDB make one larger only with `storageScaling.enableVolumeScaling`. With `enableExternalAutoscaling` they leave that to another tool, and with `autoscaling` they make a volume larger as it fills. The operators of Strimzi, Elastic, RabbitMQ and Percona give no volume to pods that ran without one. Each of them needs a storage class with `allowVolumeExpansion: true` to make a volume larger, and the comment knows that only of a class in the manifests. The estimate shows the size that the resource states, with a note on that volume.
- **A database that rests** has no pods and keeps its volumes: a CloudNativePG cluster with the annotation `cnpg.io/hibernation: "on"`, and a Percona cluster with `pause: true`.
- **What the operator checks in the cluster** is in no file. Strimzi keeps a broker that still holds replicas of a partition, and Percona's operators refuse a number of nodes that is unsafe, such as two for an XtraDB Cluster, unless `unsafeFlags` allows it. The comment counts the number that the resource states.
- **Not counted, and named instead**: a RabbitMQ cluster that is to run fewer nodes, which its operator refuses, an Elasticsearch that an `ElasticsearchAutoscaler` sizes, a Kibana with pods of its own for background tasks, a Kafka storage with a class for each broker, a pool that takes its size from a `Kafka` outside the manifests, a `Kafka` whose pools are outside them, a Beat, an Elastic Agent and what else these operators run, a Prometheus agent on each node, a `PerconaServerMongoDB` with search or with `vpa` turned on, a resource that its operator is told to leave alone, as with `strimzi.io/pause-reconciliation`, and a resource of another version of the API. One that only one side of the change can be counted for is named too, because its pods would seem to come or to go.

### How it was checked

On 2026-12-24, recorded GitHub Actions run 51511201596 did all of this on GitHub's `ubuntu-24.04` runner, which held Helm 3.22.1, kubectl 1.37.3 and `yq` 4.54.3. [`scripts/kubernetes-check`](../scripts/kubernetes-check) holds the repository it made, with five deployments: an overlay of Kustomize, a chart of Docker Hub and one of `kubernetes-sigs.github.io` that a workflow installs, and two Applications of Argo CD. The change takes one Application out. The job ran the `DEPLOYMENTS`, the `allowed-endpoints` and the step that `init` writes for that repository.

- The comment had the same text and the same amounts as the same lines gave on another machine, for a node, volumes and a load balancer in Frankfurt.
- The text was there 80 seconds after the first of the recipe's two jobs was queued, with no price kept from an earlier run. The first job took 63 seconds. Rendering both sides took 3 of them, and installing Costroid, building the prices and estimating 21.
- Run 51527688190, with the code that also reads Flux and helmfile, gave the same amounts. Its comment also says of the Application that goes that its command prints nothing after the change.
- In run 51508590699, `allowed-endpoints` lacked `kubernetes-sigs.github.io`. The job failed, its log named the host, and the comment said which deployment could not be read and stated the other four.

The workflow is [`.github/workflows/kubernetes-check.yml`](../.github/workflows/kubernetes-check.yml). It is started by hand, can write nothing and posts nothing, so the time that GitHub takes to post is not in those 80 seconds. It installs the release that the recipe pins, and then runs the `costroid` of its own commit. GitLab's and Microsoft's runners have not run this, and neither has a node on Azure or on Google Cloud.

Flux and helmfile were checked in the same way, on 2026-12-24 in recorded GitHub Actions run 51527688331. [`scripts/flux-helmfile-check`](../scripts/flux-helmfile-check) holds that repository. Its cluster of Flux has a chart of Docker Hub and a Secret that SOPS encrypted. Its helmfile has an encrypted values file, a chart of Docker Hub and one of its own.

- The runner had no helmfile, so Costroid started the image of helmfile 1.9.0, which held Helm 4.3.3. The two hosts that `init` allows for the image were enough.
- The comment had the same text and the same amounts as on another machine, which ran helmfile 1.9.0 with Helm 3.22 and no container.
- The runner's network rule holds inside the container. In run 51517488232, `allowed-endpoints` lacked the hosts of Docker Hub. The job failed, and its log named the chart that helmfile could not fetch.
- In run 51516565554, a hook and an `exec` of the helmfile wrote down where they ran. It was in the container, as the runner's own user, with the repository and none of the job's variables, because the helmfile names none. Where helmfile is installed on the runner, they run on the runner itself.

The workflow is [`.github/workflows/flux-helmfile-check.yml`](../.github/workflows/flux-helmfile-check.yml), started by hand too.

## Price a plan in the action

On GitHub Actions, name the plan your job saved, and the action prices it:

```yaml
      - run: terraform plan -out=plan.tfplan
        working-directory: infra
      - uses: Costroid/costroid/action@<commit> # v<release>
        with:
          stage: read
          # The other inputs of the step, as before.
          infrastructure-plan: infra/plan.tfplan
          infrastructure-optional: "true"
```

| Input                   | What it does |
| ----------------------- | ------------ |
| `infrastructure-plan`   | The saved plan, as `terraform plan -out` writes it, or its `terraform show -json` output. Or the answer of [a Bicep or ARM what-if](#estimate-a-bicep-or-arm-deployment), [a CloudFormation change set](#estimate-a-cloudformation-sam-or-cdk-stack), or [a Pulumi preview](#estimate-a-pulumi-stack). Or [a directory](#a-directory-of-plans) of plans in JSON, each a project of its own. Empty reads none |
| `infrastructure-prices` | `build`, the default, or the path of a bundle `costroid prices build` wrote |

If the job limits its egress, as the GitHub recipes do with `harden-runner`, add the hosts these steps reach to its `allowed-endpoints`. Otherwise the prices are not built, and the comment says so:

| Host | What reaches it |
| ---- | --------------- |
| `pricing.us-east-1.amazonaws.com:443` | The build of AWS's prices |
| `prices.azure.com:443` | The build of Azure's prices |
| `cloudbilling.googleapis.com:443` | The build of Google's prices |
| `registry.terraform.io:443`, `releases.hashicorp.com:443` | `terraform init`, for HashiCorp's providers, and `hashicorp/setup-terraform` |
| `registry.opentofu.org:443`, `get.opentofu.org:443` | `tofu init`, and `opentofu/setup-opentofu`, in place of Terraform's two. The registry sends the download to GitHub, which the recipes allow |
| Your cloud's own API | `terraform plan`, when it signs in and refreshes the state |

`costroid lint` reads your workflow and names the hosts of the first five rows that such a list lacks.

A saved plan is read with `terraform show -json`, or `tofu show -json` when only `tofu` is on `PATH`, in the plan's own directory, where `init` installed its providers. Run the action in the job that planned. `hashicorp/setup-terraform` and `opentofu/setup-opentofu` install a wrapper under the plain name by default, which keeps all a command writes as the step's outputs; the action reads the plan with `terraform-bin` or `tofu-bin`, the binary the wrapper moved aside, so the wrapper can stay on. A weekly job of this repository runs both setup actions at their defaults and reads a saved plan through each. The plan's JSON goes to the runner's temp directory, is never kept in an artifact, and is removed when the estimate ends, since a plan can hold secrets.

With `build`, the action builds only the prices the plan needs from AWS's public price list, which needs no account and no key, and keeps them in the Actions cache. A resource whose zone the plan does not know needs the prices of its region's Local Zones too, since they decide its quality. A build of EC2, Elastic Load Balancing and EKS for one region and its Local Zone took 6 seconds. RDS in Frankfurt and Istanbul adds 0.7 seconds and 81 MB of memory.

A plan with Google Cloud resources needs your own key, as [Make a Google API key](#make-a-google-api-key) describes. Pass it to the action's step from a secret:

```yaml
      - uses: Costroid/costroid/action@<commit> # v<release>
        env:
          COSTROID_GCP_API_KEY: ${{ secrets.COSTROID_GCP_API_KEY }}
        with:
          stage: read
          infrastructure-plan: infra/plan.tfplan
```

The key goes to the Cloud Billing Catalog API alone, in a header, and is in no line the step prints, no row and no file it keeps. With no key, a plan of several providers builds the others' prices and the step's log says the plan's Google resources are left out of the bundle. A plan of Google resources alone adds no rows, the step passes, and the comment says the estimate is not available because the plan's Google Cloud resources need an API key to be priced; the note's reason is `price_key_not_set`. A fork's pull request gets no secret, so it gets no Google estimate.

The cache key names the release, the prices and the day. GitHub keeps a cache entry that a pull request's run saves for that pull request alone, and lets a pull request read the entries its base branch saved. So:

- The first run of a pull request on a day builds its prices, unless its base branch kept the same prices that day. Later runs of that pull request that day read what it kept.
- Another pull request with the same plan needs builds them again.
- A run of the action on the base branch, such as a push to `main` that prices the same plan, keeps prices every pull request into that branch then reads.

When a provider's price list does not answer, the bundle the cache kept on an earlier day is used, and the step says which. Set `COSTROID_PRICE_LIST` on the job to read a mirror of the price list instead. A runner that reaches no price list names a bundle it keeps, with `infrastructure-prices`. Before the action reads a bundle the cache gave, it checks every shard against its manifest's SHA-256; a bundle that does not match is set aside with a warning and the prices are built again.

`infrastructure-optional` and `infrastructure-source` work as they do for a file, and a `costroid-usage.yaml` at the root of the workspace is read as the usage file. Where the root holds none, the one beside the plan is read. The step's log and the comment name the file. The step refuses, with exit code 125 and a line that names the input, each plan in the table. With `infrastructure-optional: "true"`, each lets the job go on, and the comment says the estimate is not available, with the reason of the table's last column:

| The step refuses | The comment says it is not available because |
| --- | --- |
| A plan that is not there | the step before it failed or did not run, as its log says, or a fork's pull request got no secret |
| A file that is neither JSON nor a saved plan | the plan the workflow names is neither terraform show -json output nor a saved plan file |
| A saved plan with no `terraform` or `tofu` on `PATH` | the plan is a saved plan, and neither terraform nor tofu is on the runner's PATH to read it |
| A saved plan `show -json` cannot read | terraform show -json could not read the saved plan, as the job log says |
| A plan that ended in an error and names no resource. | the plan ended in an error, so it holds nothing to price, as the job log says |
| JSON that is not a plan, or a usage file costroid cannot read | Costroid could not read the plan or its usage file, as the job log says |
| A bundle path that holds no bundle | the prices the workflow names hold no price bundle |
| Prices that cannot be built, with no bundle in the cache | the prices the plan needs could not be built, as the job log says, and the cache kept none |

Naming both `infrastructure-file` and `infrastructure-plan` always fails the step, since each is an estimate of the same change. A plan with no resource a mapping prices builds no prices, with or without `infrastructure-optional`, and the job log names each resource. When one of them is of a type Costroid does not price yet, it adds no rows, and the comment says the estimate is not available because each resource of the plan is free, waits for a quantity that the plan does not hold or has no price yet. When all of them are free, [the estimate is zero](#a-plan-that-costs-nothing). [`docs/troubleshooting.md`](troubleshooting.md#running-the-agent) lists each line.

A part left out because the usage file does not state its quantity is listed in the comment under the infrastructure figures, at most five of them, each with the usage key that would price it and its unit price:

```markdown
Left out until the usage file states their quantities:

- `aws_lb.web`, capacity units: `capacity_unit_hours`, at USD 0.0101 per `LCU-Hours`.
```

When a plan has two or more resources that cost only what their use adds, the comment counts them on one line instead of listing their parts:

```markdown
8 resources have no fixed monthly charge, and no figure here holds what their use adds. The estimate's log names the usage-file keys that state it.
```

When the change moves [the price of that use](#what-a-change-does-to-the-price-of-use), a list says by how much. When a part waits for a value, one more line names the command that writes the usage file.

```markdown
`costroid infra usage --plan plan.json` writes a usage file with a line for each value the plan does not hold.
```

For a change set, a what-if or a Pulumi preview, the line names that file and links to how you make it on your machine.

Resources with no charge of their own are counted on one line too, so that you can tell them from the unmatched ones. The table that `costroid infra estimate` prints ends with the same line.

```markdown
14 resources are known and have no charge of their own: 12 are free, and 2 are billed as part of another resource.
```

The note beside the rows carries the list and the counts, as it carries a reason the estimate is not available. A comment that withholds amounts lists the parts and keys without their prices.

## A fork's pull request

When the estimator step does not run, as on a fork's pull request whose workflow holds no cloud key, it writes no file. With `--optional`, the command then adds no rows, prints why, and exits 0, so the job does not fail:

```text
costroid: the infrastructure estimate is not available: there is no file at infrastructure.csv. The step before it failed or did not run, as its log says, or a fork's pull request got no secret. No rows were added to costroid-rows.jsonl
```

The command leaves a note beside the rows file, `costroid-rows.infrastructure.json` beside `costroid-rows.jsonl`, and the action keeps it in the artifact with the rows. The report reads it, and the comment prints one line under the agent's figures, in a folded section labelled `Infrastructure estimate`:

```markdown
Infrastructure estimate: not available (the step before it failed or did not run, as its log says, or a fork's pull request got no secret).
```

On a pull request from the repository's own branch, the line does not name a fork.

The note holds a reason from a closed list, the source and the project when `--project` names one. On a pull request whose estimate priced nothing it also holds [what Costroid Platform is told](export.md#an-estimate-that-priced-nothing), which names no resource. Where [nothing has a price after the change](policy.md#nothing-has-a-price-after-the-change), it holds what stood before. The reasons are `no_file`, and the action's own for a plan, which [Price a plan in the action](#price-a-plan-in-the-action) lists. The run's result object beside the rows does not carry it. The report's machine block states it as the last entry of `estimates`, `{"source": "infrastructure", "reason": "no_file"}`, with no amount. The GitLab template keeps `costroid-rows.infrastructure.json` in the agent job's `artifacts`, beside the other two files.

### Several estimates in one rows file

A job can add several estimates to one rows file, such as the plans of three directories, one command after the other. Their rows are added up for each source, and the limits hold the sum. Give each its own `--source` to hold and show them apart.

Name each project, and the comment names it beside every resource when the file holds more than one:

```sh
costroid infra estimate --plan network.json --project network --out costroid-rows.jsonl
costroid infra estimate --plan shop.json --project shop --out costroid-rows.jsonl
```

```markdown
| Project | Resource | Service | Period | Amount | Monthly change | Basis |
| --- | --- | --- | --- | --- | --- | --- |
| `live/shop staging` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 5.00 | Estimated |
| `network` | `aws_instance.web` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 2.00 | Estimated |
```

The name is part of each row too, in `ChargeDescription` and in the row's id. Letters, digits, spaces and the characters of paths and addresses, such as `/`, `.` and `[0]`, stay as they are. Any other character becomes a question mark. A name longer than 64 characters is cut, and ends in a digest of the whole.

When one of them is missing, the others are not the whole, and the report says so. With a limit, the title starts with `Not decided`, and the check stays `neutral`:

```markdown
Not decided, because another estimate is missing: an infrastructure estimate takes USD 18.88 a month off for 2026-12, within the USD 200.00 infrastructure increase limit. The plan ended in an error, so it holds nothing to price, as the job log says.
```

- With no limit, the title states the sum of the estimates that are there and names three projects that are missing: `Infrastructure, estimated: USD 19.04 for 2026-12, without terraform/live, which has no estimate.` It counts the rest, and those whose name holds a mark of Markdown. A line under it says why. With a limit, that line is in the folded section.
- A Kubernetes deployment whose manifests could not be read counts as one that is missing, where `costroid.yml` states the region of its cluster.
- The line names each project that is missing when every failed command had a `--project`. If one had none, it names no project, because the list would be short.
- The two notes beside the rows hold what each estimate said: the parts it left out, the resources it names, what the change does to the price of use and its [cheaper settings](#cheaper-settings). The comment shows the largest settings of all of them. What it says of the estimates that are there stays when another one is missing.
- The order does not matter. The note beside the rows stays when a later command adds rows, and that command warns that an earlier estimate is missing.
- An `infra estimate --out` that fails leaves the note too, so a job that goes on after it cannot pass for a whole one.
- An estimate that is over a limit still fails the check.
- A change set that changes nothing adds nothing, so a limit on the increase is still decided. A budget for the month is not, because nobody knows what that stack costs.
- The rows of a plan estimated twice are added twice, and the command warns of it. With `--replace`, the newest estimate is the whole of the file, as [Any other build system](other-build-systems.md#any-other-build-system) shows.
- To start again, remove the rows file and the notes beside it.

## Cheaper settings

When a pull request adds or changes a resource that has a cheaper setting, the comment names the setting, what it would cost less and what stays the same. These lines stand in a fold whose label counts them and states the largest, such as `3 ways to pay less, the first by USD 297.60 a month at list price`:

```markdown
2 of `aws_ebs_volume.data` would together cost USD 32.234375 a month less at list price with `type` set to `gp3`, `iops` to `3600` and `throughput` to `250`. It keeps the IOPS and the throughput that `gp2` gives at this size ([page](https://docs.aws.amazon.com/ebs/latest/userguide/general-purpose.html)).
```

It needs no token, no bill and no Costroid Platform. The step that runs `costroid infra estimate --out` prices the planned resource a second time from the same bundle, with those settings changed, and leaves the difference in the note beside the rows, `costroid-rows.opportunities.json`. The figure is an estimate at list price for one month. It is in no total, and it is never a saving made. The check's verdict never reads it.

The comment holds the three largest, each of 1 a month or more in the estimate's currency. The machine block holds 20 under `cheaper_settings`, as [`docs/agents.md`](agents.md#cheaper-settings) describes. A comment that [withholds amounts](configuration.md) names none.

### What is offered

Each rule comes from the provider's own page, which the comment links. These are the rules:

| Resource | Offered | When it already runs | The provider's page |
| -------- | ------- | -------------------- | ------------------- |
| `aws_ebs_volume`, and the root volume of an `aws_instance` | `gp2` to `gp3`, with the IOPS and the throughput `gp2` gives at the size | Offered | [Amazon EBS](https://docs.aws.amazon.com/ebs/latest/userguide/general-purpose.html) |
| `aws_ebs_volume` that states no `type` | `gp3`, the same way. AWS makes such a volume `gp2`. | Offered | [Amazon EBS](https://docs.aws.amazon.com/ebs/latest/userguide/general-purpose.html) |
| `aws_launch_template` for its first volume, and `aws_instance` for its one extra volume | `gp2` to `gp3`, the same way | Not offered | [Amazon EBS](https://docs.aws.amazon.com/ebs/latest/userguide/general-purpose.html) |
| `aws_ebs_volume` | `io1` above 32,000 IOPS to `io2` | Offered | [Amazon EBS](https://docs.aws.amazon.com/ebs/latest/userguide/ebs-volume-types.html) |
| `aws_opensearch_domain`, `aws_elasticsearch_domain` | `gp2` to `gp3`, on `t3`, `c5`, `m5` and `r5` instances and the Graviton types from the sixth generation | Not offered | [AWS](https://aws.amazon.com/blogs/big-data/lower-your-amazon-opensearch-service-storage-cost-with-gp3-amazon-ebs-volumes/) |
| `aws_instance`, `aws_launch_template` | `m4`, `c4` and `r4` up to `4xlarge` to the same size of `m5`, `c5` and `r5` | Not offered | [Amazon EC2](https://docs.aws.amazon.com/ec2/latest/instancetypes/pg.html) |
| `aws_instance`, `aws_launch_template` | `i2` to the same size of `i3` | Not offered | [Amazon EC2](https://aws.amazon.com/ec2/previous-generation/) |
| `aws_elasticache_replication_group`, `aws_elasticache_serverless_cache` | Redis OSS 7 to Valkey | An upgrade | [Amazon ElastiCache](https://aws.amazon.com/elasticache/faqs/) |
| `aws_memorydb_cluster` | Redis OSS 7 to Valkey | An upgrade | [AWS](https://aws.amazon.com/blogs/database/amazon-elasticache-and-amazon-memorydb-announce-support-for-valkey/) |
| `aws_db_instance`, and an `aws_rds_cluster` in three zones, with PostgreSQL or MySQL | A version with standard support | An upgrade | [Amazon RDS](https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/extended-support-charges.html) |
| `aws_rds_cluster` with Aurora | A version with standard support | An upgrade | [Amazon Aurora](https://docs.aws.amazon.com/AmazonRDS/latest/AuroraUserGuide/extended-support-charges.html) |
| `aws_db_instance` with PostgreSQL, MySQL or MariaDB, and `aws_rds_cluster_instance` with Aurora | `t3`, `m5` and `r5` classes to the same size of `t4g`, `m6g` and `r6g`, where the version runs on it. | Offered. AWS takes the database down to change its class | [AWS](https://aws.amazon.com/blogs/database/key-considerations-in-moving-to-graviton2-for-amazon-rds-and-amazon-aurora-databases/) |
| `aws_docdb_cluster_instance` of a cluster on version 4.0 or later | `t3` and `r5` classes to the same size of `t4g` and `r6g`. | Offered. AWS takes the database down to change its class | [AWS](https://aws.amazon.com/blogs/database/achieve-better-performance-on-amazon-documentdb-with-aws-graviton2-instances/) |
| `aws_neptune_cluster_instance` of a cluster on engine 1.1.0.0 or later | The same classes. AWS says that [large analytical queries](https://docs.aws.amazon.com/neptune/latest/userguide/instance-types.html) can run a little slower on them. | Offered, with the same downtime | [AWS](https://docs.aws.amazon.com/neptune/latest/userguide/engine-releases-1.1.0.0.html) |
| `aws_docdb_cluster` with version 3.6 | Version 5.0 | An upgrade | [Amazon DocumentDB](https://docs.aws.amazon.com/documentdb/latest/devguide/docdb-mvu.html) |
| `aws_eks_cluster` | A version with standard support | An upgrade | [Amazon EKS](https://docs.aws.amazon.com/eks/latest/userguide/kubernetes-versions.html) |
| `aws_elasticache_cluster`, `aws_elasticache_replication_group` | Redis OSS 7.1 | An upgrade | [Amazon ElastiCache](https://docs.aws.amazon.com/AmazonElastiCache/latest/dg/extended-support-charges.html) |
| `aws_opensearch_domain`, `aws_elasticsearch_domain` | A version with standard support | An upgrade | [Amazon OpenSearch Service](https://docs.aws.amazon.com/opensearch-service/latest/developerguide/what-is.html) |
| `google_sql_database_instance` that states the edition `ENTERPRISE` | A version with standard support | An upgrade | [PostgreSQL](https://docs.cloud.google.com/sql/docs/postgres/db-versions), [MySQL](https://docs.cloud.google.com/sql/docs/mysql/db-versions) |
| `google_container_cluster` | A version with standard support | An upgrade | [GKE](https://cloud.google.com/kubernetes-engine/pricing) |
| `azurerm_postgresql_flexible_server` | PostgreSQL 16 | An upgrade | [Microsoft](https://learn.microsoft.com/en-us/azure/postgresql/configure-maintain/extended-support) |
| `azurerm_mysql_flexible_server` | MySQL 8.4 | An upgrade | [Microsoft](https://learn.microsoft.com/en-us/azure/mysql/concepts-version-policy) |
| `azurerm_managed_disk` of `Premium_LRS` that states its zone, attached with `caching` set to `None` | `PremiumV2_LRS`, with the IOPS, the throughput and the sector size Premium SSD gives at the size. | Not offered | [Microsoft](https://learn.microsoft.com/en-us/azure/virtual-machines/disks-types) |
| `azurerm_service_plan` of size `S1` to `S3` or `P1v2` to `P3v2` | `P0v3`, `P1v3` or `P2v3`, the size with the same vCPUs. | Not offered | [Microsoft](https://azure.microsoft.com/en-us/blog/new-azure-app-service-plans-fuel-greater-choice-and-savings/) |

The third column is what a pull request says of a resource that already runs. To ask the same rules of everything you run, with no pull request, give [`costroid infra savings`](savings.md) your state. It says there what a change does to a resource that "Not offered" stands for.

An offer needs all of this:

- The pull request adds the resource or changes it, or one that pays for its settings. The instances of an Aurora or DocumentDB cluster pay for the cluster's version, and a group's instances for the launch template. The figure is then the sum over all of them. A resource the plan leaves as it is gets no offer otherwise.
- The plan states every value the rule reads. Where one is unknown until the apply, or marked sensitive, there is no offer, and the machine block counts the resource.
- The resource, priced again, costs less. From 171 to 250 GiB, `gp3` with what `gp2` gave costs more, so no offer is made.
- Every part of the resource that has a price today has one with the new setting. A part the setting does not reach may have none, as the root volume of an instance whose plan does not state it.
- The provider supports the new setting on what the plan states. An `r4` database class does not run the newer versions, so it gets no newer version. A cluster of a global database gets none either, because AWS upgrades its clusters together.
- No instance of the launch template or the `aws_instance` runs on Spot capacity, when the offer is another instance type. No list holds a Spot price.

A CloudFormation change set, a Bicep or ARM what-if and a Pulumi preview get the same offers, and the comment then names the settings as that file does. CloudFormation replaces an instance whose root volume changes its type, and can replace an OpenSearch or Elasticsearch domain whose version changes, so a change set gets neither offer for one that already runs.

### Before you take one

Costroid checks the price of a setting. It does not check whether your application can take it, so the comment says what to check first.

For a resource that already runs, "An upgrade" in the table means that the comment says so in those words:

```markdown
`module.db.aws_db_instance.orders` pays for Extended Support. PostgreSQL `15` would cost USD 297.60 a month less at list price. It is an upgrade to plan and test, and standard support for `15` ends on 2028-02-29. The instance class and the storage stay as they are ([page](https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/extended-support-charges.html)).
```

- **Another class of a database.** A database that runs is down while AWS changes its class. That happens in its next maintenance window, or at once with `apply_immediately`. The figure is at list price: a reserved instance covers one type of class, so one you hold for `r5` does not cover `r6g`.
- **A newer version of a database.** Test the application on a copy first. Terraform refuses a new major version of an `aws_db_instance` until `allow_major_version_upgrade` is `true`. A parameter group belongs to one version, so the newer version needs its own. Azure and Cloud SQL move MySQL one major version at a time, so 5.7 goes to 8.0 first and then to 8.4.
- **Aurora and DocumentDB.** Terraform refuses a new major version of the cluster too until `allow_major_version_upgrade` is `true`. The cluster is not available during an upgrade in place. When DocumentDB instances have a `t3` or `t4g` class, give the primary one at least `db.r5.large` or `db.r6g.large` before you start, as AWS asks. It can go back afterwards.
- **Kubernetes.** A control plane moves one minor version at a time. The comment names the version that ends the fee, which can be several upgrades away. Upgrade the nodes and the add-ons with it.
- **Valkey.** It reads the commands of Redis OSS 7. Check that the client library works with it, and give the cache a parameter group of the Valkey family.
- **Premium SSD v2.** It takes no host caching, so an attachment that asks for some gets no offer. Azure Disk Encryption does not encrypt it, and an image of Azure Compute Gallery cannot hold it. Encryption at rest on the server side works as before.
- **A launch template.** It costs nothing itself, so the comment names the instances made from it. The offer is for instances that do not run yet. A group that runs keeps its instances until they are replaced, so a template in use gets no offer.
- **A newer instance type.** `m5`, `c5`, `r5` and `i3` present their disks as NVMe devices or need the ENA driver, so an old image may not start. Check the image first.

### Data that a free endpoint carries

A NAT gateway charges for each GB that passes it. Data to S3 and DynamoDB does not have to: AWS makes no charge for a gateway endpoint, which takes that data to buckets and tables of the same Region by another route. When a pull request adds or changes a NAT gateway and its network has no such endpoint, the comment says what a GB costs:

```markdown
Data to S3 through `aws_nat_gateway.main` costs USD 0.052 a GB at list price. This plan has no gateway endpoint for S3 in its VPC. Adding one is free, and the data then no longer passes the NAT gateway ([page](https://docs.aws.amazon.com/vpc/latest/privatelink/vpc-endpoints-s3.html)). Check first: a bucket policy that lets a caller in by its public IP address.
```

There is no sum, because a plan does not say how much data goes there. The comment holds two of these, and the machine block 20 under `avoidable_charges`, as [`docs/agents.md`](agents.md#avoidable-charges) describes.

| The charge | When it is named | From |
| ---------- | ---------------- | ---- |
| Data to S3 through an `aws_nat_gateway` | The plan holds the VPC and no gateway endpoint for S3 | [AWS](https://docs.aws.amazon.com/vpc/latest/privatelink/vpc-endpoints-s3.html) |
| Data to DynamoDB through an `aws_nat_gateway` | The same for DynamoDB, and the plan holds an `aws_dynamodb_table` | [AWS](https://docs.aws.amazon.com/vpc/latest/privatelink/vpc-endpoints-ddb.html) |

Costroid stays silent where it cannot tell. That is so when the VPC is not in the plan, because it may have an endpoint already, when any endpoint of the plan has a service name that is not known before the apply, and for a private NAT gateway. A gateway in a Local Zone gets none. Neither does a change set or a plan made with `-target`, because it does not show the whole network.

Before you add one:

- **Route tables.** The endpoint works for the subnets whose route tables you give it, in `route_table_ids`. Give it the ones that point to the NAT gateway.
- **The same Region.** Data to a bucket or a table of another Region still passes the NAT gateway. So does what reaches the VPC over a VPN, a peering connection or a transit gateway.
- **Policies.** Requests then come from private addresses. A bucket policy or an IAM policy that lets a caller in by `aws:SourceIp` refuses them, so let the endpoint in by `aws:SourceVpce` first.
- **Open connections.** AWS says that adding an endpoint breaks the connections that are open to the service. The comment says so for a gateway that already runs.

### Accept one on the line

On GitHub, a report can also put a cheaper setting on the changed line, as a suggestion that a person with write access commits with a press. It is off until `costroid.yml` on the base branch asks for it:

```yaml
comment:
  suggestions: true
```

The suggestion holds the lines as they would read, in the form of `terraform fmt` where the file is in it already:

````markdown
`type` set to `gp3`, `iops` to `3600` and `throughput` to `250` costs USD 16.1171875 a month less at list price. It keeps the IOPS and the throughput that `gp2` gives at this size ([page](https://docs.aws.amazon.com/ebs/latest/userguide/general-purpose.html)). The volume can stay in use. On an instance type of a previous generation AWS can need the instance stopped or the volume detached.

```suggestion
  type              = "gp3"
  iops              = 3600
  throughput        = 250
```
````

**It can hold a merge back.** Where a branch protection rule or a ruleset asks for resolved conversations, an open suggestion counts as one. Accept it or resolve it, and the merge is free again. The check's verdict never reads it.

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

A file that says at its top that a program generated it gets none either. A generated file that does not say so gets one, and the program undoes the change the next time it writes the file. Leave its resources out by address, [as below](#leave-one-out).

One pull request gets three suggestions at most, and those of one report come in one review. The same setting is never suggested twice, also after somebody resolved or deleted the comment. When a later push changes the size, the report writes the new values into the comment that is there. When the setting is changed or the suggestion no longer fits, the comment says that Costroid took it back.

### Leave one out

`comment.cheaper_settings` in `costroid.yml` turns them off, all or by address:

```yaml
comment:
  cheaper_settings:
    except:
      - module.db.aws_db_instance.orders
      - module.legacy.*
```

An address without an index, such as `aws_ebs_volume.data`, stands for every instance of the resource. A `*` at the end takes every address that starts with the text before it. `cheaper_settings: false` turns off every offer. The machine block counts what is left out. The same setting turns off the charges a free endpoint would keep away, and nothing counts those. What is left out here gets no suggestion.

## Savings opportunities

Costroid Platform finds costs in your bill that a setting can end, such as RDS Extended Support, and keeps each kind as an opportunity. When a pull request's plan changes a resource that an open opportunity names, the report can say so, on the pull request where the setting is one line away.

The report has to name a resource by the id the bill writes for it. [The id on the bill](#the-id-on-the-bill) lists the types whose id Costroid knows, once an export has shown its form. Nothing is asked about a resource of another type.

These are the costs Costroid knows a remedy for. Each is what a provider charges for a version past its standard support:

| Opportunity | Resource types | Setting, as Terraform names it |
| ----------- | -------------- | ------- |
| `AWS DocumentDB Extended Support` | `aws_docdb_cluster_instance` | None of its own: the version is the cluster's |
| `AWS EKS Extended Support` | `aws_eks_cluster` | `version` |
| `AWS ElastiCache Extended Support` | `aws_elasticache_cluster`, `aws_elasticache_replication_group` | `engine_version` |
| `AWS OpenSearch Extended Support` | `aws_opensearch_domain`, `aws_elasticsearch_domain` | `engine_version`, `elasticsearch_version` |
| `AWS RDS Extended Support` | `aws_db_instance`, `aws_rds_cluster` that is a Multi-AZ cluster | `engine_version` |
| `AWS RDS Extended Support` of Aurora | `aws_rds_cluster_instance` | None of its own: the version is the cluster's |
| `Azure MySQL Extended Support` | `azurerm_mysql_flexible_server` | `version` |
| `Azure PostgreSQL Extended Support` | `azurerm_postgresql_flexible_server` | `version` |

An instance of Aurora or DocumentDB pays for its cluster's version. A pull request that upgrades the cluster ends the cost of its instances, and the comment names them, also where the plan leaves them as they are. The fees of Cloud SQL and GKE are [in the estimate](priced-resources.md), and no opportunity is matched to them yet, because Costroid does not know the ids Google's bill writes for them.

It takes three steps:

1. The step that runs `costroid infra estimate --out` leaves a second note beside the rows, `costroid-rows.opportunities.json` beside `costroid-rows.jsonl`. It names each resource the plan changes, its id on the bill, and whether the change keeps, ends or never had the cost. Of a resource that has a [cheaper setting](#cheaper-settings) it also holds the value that setting has after the change. The bill can charge a resource under several ids, as a cache group under its nodes. The note holds at most 200 ids and counts the resources past them, and the report asks about at most 200 ids of all the plans together. A resource the plan creates has no id on the bill yet, and one the plan leaves as it is, with the same cost, is not named: both are counted.
2. The report job sends those ids, and nothing else, to `POST /opportunity-matches` of `integration/v0.18`, or of [`integration/v0.11`](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.11) where the platform speaks no later one. The platform answers with the opportunities that name them, and with no amount. The agent's job never holds the token.
3. The comment says what the change does.

When the change keeps the cost, the comment names the setting that ends it and what the resource would cost less:

```markdown
`module.db.aws_db_instance.orders` is named by the opportunity `AWS RDS Extended Support (USD)` on Costroid Platform, and this change leaves it in Extended Support. Setting `engine_version` to `15` would cost USD 297.60 a month less at list price (estimated for 2026-12, prices of 2026-12-15). Standard support for `15` ends on 2028-02-29.
```

The figure is Costroid's own estimate. It prices the planned resource twice from the same bundle, with that one setting changed, and states the difference. It is a list price, never a verified saving, and it is in no total. Where a part is priced on a default, because the plan does not state a value, the comment says so beside the figure. Where a part has no price, it names the setting and gives no figure. Costroid checks the price of a setting, not whether your database or your application can take it: a new major version of an engine is a migration to plan and test.

The setting has the name that the file you write gives it: `engine_version` in Terraform, `Properties.EngineVersion` in a CloudFormation template and `engineVersion` in a Pulumi program. The CDK writes into its template which construct makes each resource, and the comment names it beside the resource, so you know where in the program the setting is:

```markdown
`shop/OrdersA9B65338` (construct `Shop/Orders/Resource`) is named by the opportunity `AWS RDS Extended Support (USD)` on Costroid Platform, and this change leaves it in Extended Support. Setting `Properties.EngineVersion` to `15` would cost USD 297.60 a month less at list price (estimated for 2026-12, prices of 2026-12-15). Standard support for `15` ends on 2028-02-29.
```

The [cheaper settings](#cheaper-settings) name the construct too. The estimate reads it from the template that `aws cloudformation get-template` gives, so write that beside the change set, as [the commands above](#estimate-a-cloudformation-sam-or-cdk-stack) do.

When the change ends the cost, the comment says so. After the merge, [`costroid merged`](export.md#the-opportunities-a-pull-request-names) reads the comment and sends the opportunity's id with the merge fact, and the platform measures the saving from there. Nobody writes anything. On GitLab the comment gives a line to add to the merge request's description before the merge, because a job's own token there cannot read notes.

Costroid never edits the description, and never accepts or closes an opportunity. When an opportunity names a resource and Costroid knows no setting for it, the comment says only that. When the plan shows that the resource does not have the cost, the finding is older than the resource, and only the machine block counts it.

An opportunity can also come from a list of cheaper settings that [`costroid infra savings`](savings.md) made and a person added on Costroid Platform. A platform that speaks `integration/v0.18` answers with what the list says to write, and Costroid compares it with the plan. The report says that the change makes it only when the plan gives every resource of the entry each of those settings:

```markdown
This change makes the cheaper setting on `module.db.aws_db_instance.orders` that the opportunity `module.db.aws_db_instance.orders` names, from the list of 2026-12-20. Costroid Platform measures the saving after the merge, once [`costroid merged`](https://docs.costroid.com/export#the-opportunities-a-pull-request-names) has sent it.
```

Where the plan makes a part of it, or another setting, the report says nothing of that entry. [Cheaper settings](#cheaper-settings) still offers what is left.

The comment holds at most five such paragraphs, and the machine block 20 entries. The block's `opportunities` states them, as [`docs/agents.md`](agents.md#savings-opportunities) describes. The check's verdict never reads them: it is the same whatever the platform answers, and when it does not answer within 5 seconds.

### Turn it on

Create an integration token on Costroid Platform with the scope `opportunities:read` and no other, and keep it as a secret of its own, apart from the `ingest` job's. Then give the `report` step both platform inputs:

```yaml
      - uses: Costroid/costroid/action@<commit> # v<release>
        with:
          stage: report
          platform-url: ${{ vars.COSTROID_PLATFORM_URL }}
          platform-token: ${{ secrets.COSTROID_OPPORTUNITIES_TOKEN }}
```

The report job in one call, [`report.yml`](../.github/workflows/report.yml), takes no secret, so it asks nothing: use the job with one step. On GitLab, the `costroid:report` job reads `COSTROID_PLATFORM_URL` and `COSTROID_PLATFORM_TOKEN`. Scope the token's variable to the environment `costroid-report`, so no agent's job can read it, and keep `costroid-rows.opportunities.json` in the agent job's `artifacts`, as the template does.

A report that read no opportunity says why in its result:

| `not_read`    | Why |
| ------------- | --- |
| `fork`        | The pull request comes from a fork, whose author could ask about any resource |
| `no_resource` | The plan changes no resource whose id on the bill is known |
| `no_token`    | The report has no integration token, or one of another form |
| `withheld`    | `comment.opportunities` is off, or is not set and the repository is not known to be private |
| `scope`       | The token does not hold `opportunities:read`, or the platform refused it |
| `version`     | The platform does not speak `integration/v0.11` yet |
| `unreachable` | No platform is named, or it did not answer in time or in the contract's form |

A comment that names an opportunity says that your bill holds that cost, so on a public repository nothing is asked unless [`comment.opportunities`](configuration.md) is `true`. There the note names no resource either, since anyone can read a public run's artifact and an id can hold an account number. With `comment.opportunities: true` it does name them.

## Where the rows go

`costroid export` sends them with the agent's rows, and [`docs/export.md`](export.md) describes it. A ledger behind `costroid serve` stores an estimate row as its sender states it: its `ListCost` is the estimate and is never priced from the catalog, it names no agent, and its join is the CI token's, as for an agent's row. The per-pull-request view states it as its own total, under the label Estimate, and no budget and no verdict reads it. A row that names an agent or a model beside the basis `estimate` is refused, and so is an estimate whose period starts more than a year after the ledger's clock.

## When the file is refused

The command names the line, the column, the start of the value and what to write instead, and exits with code 125. The rows file is left as it was.

| Refusal                                                                | Fix                                                                     |
| ---------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| The header names no cost column                                        | Write the estimate in `ListCost`                                        |
| No `ListCost`, and more than one of the other three                    | Write the estimate in `ListCost`                                        |
| The header lacks `BillingCurrency`, `ChargePeriodStart` or `ChargePeriodEnd` | Add the column, filled on every row                               |
| A column is named twice                                                | Name it once                                                            |
| Not a currency                                                         | Write three upper-case letters, such as `EUR`                           |
| Not a plain decimal                                                    | Write digits and at most one point, with no sign, exponent, grouping or space |
| Negative                                                               | Write what the resources will cost, not the change                      |
| More than 12 digits after the point                                    | Round where the estimator computes the figure                           |
| Not a FOCUS date and time                                              | Write UTC to the second, such as `2026-12-01T00:00:00Z`                 |
| The period ends at or before it starts                                 | Write an end after the start                                            |
| A category other than Usage, or a charge class                         | Leave purchases, taxes, credits, adjustments and corrections out        |
| Longer than 512 characters                                             | Shorten the text in that column                                         |
| The file is over 4,194,304 bytes                                       | Write one row per resource, for this pull request alone                 |
| The rows file does not end with a line feed                            | Run the command after the run's rows file is complete                   |
