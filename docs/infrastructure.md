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
- [Cheaper settings](#cheaper-settings) names a setting that costs less on the resources a pull request changes.
- [Find the savings in what already runs](savings.md) names the cheaper settings of every resource you have, from its Terraform state.
- [What it prices](#what-it-prices) lists each resource type and what is left out of it.
- [The usage file](#the-usage-file) states what a plan cannot, such as the gigabytes a gateway carries.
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

The resources that `count` or `for_each` makes from one block share an entry when they ask for the same keys, such as `aws_vpn_connection.shops[*]`. A key that only takes the place of a value the plan states, such as the node count of a group with a fixed size, is not in the file; the table of [The usage file](#the-usage-file) lists every key. Without `--platform-url`, the command makes no network call. It writes no value the plan marks as sensitive.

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

The month before the change is the month of what stood then. An Auto Scaling group takes its price from its launch template, and an ECS service from its task definition. Before the change, each is priced from the one it used then, as it was then, also when the change edits or deletes it.

The month after the change is the month of what is used then, which can be the old version:

- A group that names version `1` of its launch template stays on it when the template changes. So does one that names no version, or `$Default`, until `update_default_version` or `default_version` moves the default. The group costs the same before and after.
- A group on `$Latest`, or on the template's `latest_version`, follows the change.
- A service that ignores changes to its `task_definition` stays on the old revision, which its ARN in the state names.

A plan states the newest version, and the one before it where the change makes a new one. A resource on any other version is named and has no figure.

The configuration in a plan is the one after the change. What a resource used before is read from the ids, the ARNs and the names in the state. Where they do not tell, the part has no price before the change. The comment then names it among [those the increase leaves out](#hold-what-a-change-adds).

A resource that a `removed` block forgets with `destroy = false` goes on running, so it stays in the month after the change. When the same change makes it again, the old one is `aws_instance.web (kept)`. So is one that a replacement leaves in the cloud, such as a log group with `skip_destroy`.

The use stated for `aws_cloudwatch_log_group.app` is of the group that stands there today. When the change replaces the group and leaves the old one, `aws_cloudwatch_log_group.app (kept)` goes on with that use, and the new group takes it too. A plan does not tell how much of the use moves. Where the old one takes no more data, say so under an address of its own in [the usage file](#the-usage-file):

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

An instance that is replaced costs what it ran with in the month before, also where the change takes the `ebs_block_device` out of the file. A volume made from a snapshot that the file does not state can be one that the image maps. Where the plan [holds the image](#the-image-of-an-instance), the image tells whether the new instance has it again. Elsewhere the plan does not say so, and the volume is named.

### What a change does to the price of use

A function has no monthly charge, so twice the memory adds nothing to the month. It still makes each millisecond cost twice as much. The estimate says so with no usage file, because that holds however often the function runs. The comment on a change that doubles the memory of one function, and moves one table to the infrequent-access class, opens with it:

```markdown
**Infrastructure, estimated: the change does not move the month, USD 0.00 for 2026-12. The use of 2 resources costs from 57.1% less to 100% more. No infrastructure limit is set, so this estimate asks nothing of you.**
```

The folded section says which use it is, by its [usage key](#every-key). The command prints the same on standard error:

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
- [`policy.infrastructure_increase`](#hold-what-a-change-adds) holds amounts, so it does not count these shares. State the use in [the usage file](#the-usage-file) to have it count them.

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

USD 360.84 a month for 2026-12 (744 hours): the change adds USD 239.568 to the USD 121.272 before it, from price bundle 4de814805bbd1961.
```

The unit prices of this example are made up. Yours are Azure's list prices of the day. The change adds USD 239.568 a month here: the cache and the second instance. The site `shop-web` runs on the plan and has no charge of its own.

A resource is called by its type and its symbolic name in the file, and [the usage file](#the-usage-file) takes the same name. A template with no symbolic names gives the type and the resource's own name, such as `Microsoft.Web/serverfarms/shop-plan`.

The other scopes work the same way: `az deployment sub what-if`, `az deployment mg what-if` and `az deployment tenant what-if`, with their usual flags.

### What is read from a what-if

Costroid prices [the Azure types of the `azapi` table](#azure-resources-of-the-azapi-provider), in any API version, and names every other type as not priced.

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

USD 83.364 a month for 2026-12 (744 hours): the change adds USD 83.364 to the USD 0.00 before it, from price bundle 4de814805bbd1961.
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

Costroid prices more than 200 types of CloudFormation with the prices of the `aws` provider's types in [the table below](#what-it-prices), so `AWS::EC2::NatGateway` costs what an `aws_nat_gateway` does. It knows more than 460 others that have no charge of their own, and names every other type as not priced.

A resource is called by its stack and its logical ID, as `shop/Web`, one of a nested stack by both stacks, as `shop/Jobs/Worker`. [The usage file](#cloudformations-own-types) takes the same name, and the resource's type.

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

USD 83.364 a month for 2026-12 (744 hours): the change adds USD 83.364 to the USD 0.00 before it, from price bundle 4de814805bbd1961.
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

Costroid reads the five providers of Pulumi's below. Their types get the prices of the Terraform types that make the same thing, in [the table below](#what-it-prices), so an `aws:ec2:NatGateway` costs what an `aws_nat_gateway` does.

| Provider | Version | Types with a price | Types with no charge of their own |
| -------- | ------- | ------------------ | --------------------------------- |
| `aws` | 7.58.0 | more than 260 | more than 750 |
| `azure` | 6.40.2 | more than 170 | more than 600 |
| `gcp` | 10.6.0 | more than 170 | more than 840 |
| `azure-native` | 3.32.2 | more than 150 | more than 380 |
| `aws-native` | 1.89.0 | more than 210 | more than 420 |

The version is the one whose schema the names come from. Another version of the provider is read the same way, and a property it names otherwise counts as not stated. Resources of any other provider, such as `docker-build` or `kubernetes`, are named as not priced.

A resource is called by its type and its name, as `aws:ec2:Instance::web`. The components around it stand in front where two would have the same name, and the project and the stack, as `shop/dev/`, where the file holds several stacks. [The usage file](#pulumis-own-types) takes the same name, and the resource's type.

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

The estimate prices the resource types of the table below, and names every other resource as not priced. The most common are:

- **AWS:** EC2 instances, Auto Scaling groups, EBS volumes and snapshots, public IPv4 addresses, NAT gateways, load balancers, EKS clusters and node groups, RDS instances, Aurora and Multi-AZ DB clusters, S3 buckets, Lambda functions, VPC endpoints, transit gateway attachments, and CloudWatch alarms and log groups. Its tests price eu-central-1, its Istanbul Local Zone, eu-central-1-ist-1, and us-east-1.
- **Azure:** VMs and scale sets, managed disks, load balancers, public IPs, NAT gateways, Application Gateways, App Service plans, AKS clusters, PostgreSQL and MySQL flexible servers, SQL databases and elastic pools, and storage accounts and file shares. Its tests price westeurope and northeurope.
- **Google Cloud:** Compute Engine VMs, managed instance groups, disks, addresses, forwarding rules, Cloud NAT and sole-tenant nodes, GKE clusters and node pools, Cloud SQL instances, Cloud Storage buckets, Cloud Run services and jobs, Secret Manager secrets, Artifact Registry repositories, Cloud KMS keys, Pub/Sub topics and subscriptions, and Cloud DNS zones. Its tests price europe-west3 and me-west1. [Google Cloud](#google-cloud) says how to read the prices with your own key.

For anything else, Costroid reads the estimate your workflow made, with whatever tool and keys your workflow already holds, as [The command](#the-command) shows.

Each resource type has a mapping: which prices it takes, picked by the price list's own attributes, and in what quantity. A part's monthly cost is its unit price times its quantity, in decimal, never rounded. The month is the calendar month in UTC that `--at` falls in, at its own hours: 744 in December, 720 in November, 672 in February 2027.

| Resource          | Parts priced                                                                                                                                                                                     | Named and not priced                                                                                                                                                                                         |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `aws_instance` | Instance hours by type, operating system and tenancy. The root volume's storage, IOPS and throughput, priced as a volume of its type, and those of each volume in `ebs_block_device`. For a new instance, the type, the volumes, the tenancy, the monitoring and the public address of [its launch template](#instances-made-from-a-launch-template), where it states none itself. A public IPv4 address by the hour, when the instance asks for one or its subnet in the plan gives it one, and no `aws_eip` of the plan is on it. When the plan does not tell, from the usage file. The operating system and a root volume that the instance does not state, from [the image](#the-image-of-an-instance) or else the usage file. The Region fee of Dedicated Instances, [once for a Region](#the-region-fee-of-dedicated-instances). Data sent out to the internet, from the usage file, at its four tiers of quantity. CPU credits of a burstable instance in unlimited mode, which T3 and later types start in and T2 only when told, from the usage file. Detailed monitoring, at 7 metrics for the instance unless the usage file says otherwise. Data sent to another Availability Zone or Region, from the usage file. A Spot instance, by its own `instance_market_options` or its launch template's, at the On-Demand price as [the most it can cost](#aws-spot-prices). | The I/O requests of a magnetic volume. The software of an image that is sold on AWS Marketplace, and the volumes of an image past its root volume. An instance in a Capacity Block, which is paid for up front. A Dedicated Host |
| `aws_spot_instance_request` | What an `aws_instance` is priced by, with the instance's hours at the On-Demand price as [the most they can cost](#aws-spot-prices). | What an instance leaves out. The `spot_price` the request states, which the estimate does not read |
| `aws_ebs_volume`  | Storage by type, gp2 when the type is not set. gp3 IOPS above 3,000 and throughput above 125 MiB/s. io1 IOPS. io2 IOPS in its three tiers. A standard volume's I/O requests, from the usage file | A volume on an Outpost, which is part of what the Outpost costs                                                                                                                                                                                                      |
| `aws_autoscaling_group` | The instances its launch template or launch configuration describes, times `desired_capacity`: instance hours by type, operating system and tenancy, and the storage, IOPS and throughput of every volume either of them states, priced as an `aws_ebs_volume` is. When the plan does not know the desired capacity, as when a scaling policy sets it, the `instances` the usage file gives, else `min_size`, which AWS starts such a group at, at `defaulted_attribute`. A public IPv4 address for each instance when either asks for them, else from the usage file. Data sent out to the internet, from the usage file, at its four tiers of quantity. CPU credits and detailed monitoring, as for `aws_instance`: a launch configuration turns detailed monitoring on unless told otherwise, and never starts unlimited mode. Data sent to another Availability Zone or Region, from the usage file. A mixed instances policy, by the On-Demand share its base and percentage set, rounded up as AWS rounds it, as the first type the policy lists or the `instance_type` the usage file gives, by its weight when the policy weighs its types. Its Spot instances as a part of their own, at the On-Demand price as [the most they can cost](#aws-spot-prices). The operating system and a root volume that neither states, from [the image](#the-image-of-an-instance) or else the usage file. The Region fee of Dedicated Instances, [once for a Region](#the-region-fee-of-dedicated-instances). | The I/O requests of a magnetic volume. The software of an image that is sold on AWS Marketplace, and the volumes of an image past its root volume. A warm pool. A Dedicated Host |
| `aws_launch_template` | Nothing, as a template costs nothing by itself | Its instances and their volumes, priced on the `aws_autoscaling_group`, `aws_eks_node_group` or `aws_instance` that names it |
| `aws_ebs_snapshot`, `aws_ebs_snapshot_copy` | Storage in the standard or the archive tier, by `storage_tier`, standard when it is not set, and data restored from the archive tier, each from the usage file | A snapshot on an Outpost. For a copy, the charge of one that must complete within a set time, and the data transferred from another Region |
| `aws_eip` | Hours as an address in use, when it names an instance or a network interface, or an association, NAT gateway or load balancer of the plan names it, else as an idle one. In a Local Zone's `network_border_group`, at that zone's price. An address from a pool the customer owns costs nothing, as AWS states. An address from an IPAM pool of the plan is billed on the pool. | An address from an IPAM pool that is not in the plan |
| `aws_nat_gateway` | Hours, zonal or regional. A regional gateway is billed for each Availability Zone it is in. Data processed, from the usage file. Data sent out to the internet, from the usage file, at its four tiers of quantity, unless `connectivity_type` is private. Data sent to another Availability Zone or Region, from the usage file | The public IPv4 addresses of a regional gateway that lists no zones. A gateway's own address is its `aws_eip`'s |
| `aws_lb`, `aws_alb` | Hours by `load_balancer_type`, application when it is not set. A gateway load balancer's hours for each Availability Zone of its subnets. Capacity units, from the usage file: LCUs, NLCUs or GLCUs by type. Capacity reserved with `minimum_load_balancer_capacity`, for every hour of the month. The public IPv4 addresses of an internet-facing load balancer: for a network one, one in each zone of its subnets, unless it brings an `aws_eip`, and for an application one, whose count changes as it scales, from the usage file. Data sent out to the internet, from the usage file, at its four tiers of quantity, from a load balancer that is not `internal`. Data sent to another Region and, by a network load balancer, to another Availability Zone, from the usage file | Data an application load balancer sends to another Availability Zone, which AWS does not charge for |
| `aws_elb` | A Classic Load Balancer's hours. Data processed, and the public IPv4 addresses of an internet-facing one, each from the usage file. Data sent out to the internet, from the usage file, at its four tiers of quantity, from a load balancer that is not `internal`. Data sent to another Region, from the usage file | Data sent to another Availability Zone, which AWS does not charge for |
| `aws_eks_cluster` | Cluster hours. Extended support for the hours of the month after the version's standard support ends, unless `upgrade_policy` says `STANDARD`. The provisioned control plane tier, from `tier-xl` up. A local cluster on Outposts, at its own hourly price. The instances EKS Auto Mode runs and its fee for managing each, by the type and count the usage file gives. Hybrid nodes by the vCPU, in the five price tiers, from the usage file. The Spot instances of EKS Auto Mode, from the usage file, at the On-Demand price as [the most they can cost](#aws-spot-prices). | Extended support for a version the release's table of dates does not hold. A version whose extended support has ended, which AWS upgrades. EKS Auto Mode when the usage file does not state what it runs, and its instances' volumes. Hybrid nodes the usage file does not count |
| `aws_ecs_service` | On Fargate, the vCPU and memory hours of `desired_count` tasks, at the size of the `aws_ecs_task_definition` the service names, on x86, Arm or Windows. The Windows licence. Ephemeral storage above 20 GB. A public IPv4 address for each task when `assign_public_ip` asks for one. Data sent out to the internet, from the usage file, at its four tiers of quantity. The usage file's `fargate_tasks` takes the place of the count, for a service that scales or whose cluster says where its tasks run. Data sent to another Availability Zone or Region, from the usage file. Fargate Spot tasks, split from the On-Demand ones by the base and weight of the service's capacity provider strategy, at the regular Fargate price as [the most they can cost](#aws-spot-prices). | Tasks on the cluster's own instances, which are priced as instances. The EBS volumes a service attaches to its tasks. A service whose task definition the plan does not hold. A service with an external deployment controller, whose tasks are priced on its task sets |
| `aws_ecs_task_set` | What a service is priced by, for the share of the service's `desired_count` that `scale` states, rounded up to a whole task as AWS does. The usage file's `fargate_tasks` takes the place of the count. Fargate Spot tasks, as a service's. | What a service leaves out. A task set that states no `scale`, or whose service the plan does not hold, unless the usage file states its tasks |
| `aws_ecs_task_definition` | The tasks that a schedule, a pipeline or a person starts from it on Fargate: their vCPU and memory hours, the Windows licence and ephemeral storage above 20 GB, by the hours the usage file states for them. Tasks on Fargate Spot, at the regular price as [the most they can cost](#aws-spot-prices). | The tasks a service runs, which are priced on the service. Tasks on instances, which are priced as instances: those of a definition whose network mode is not `awsvpc`, that leaves Fargate out of `requires_compatibilities`, or that states no `cpu` and `memory` of its own. Their public IPv4 addresses and the data they send |
| `aws_eks_fargate_profile` | The vCPU, memory and storage hours of the pods the profile runs, from the usage file | Nothing |
| `aws_eks_node_group` | `desired_size` nodes by the hour, as the first of `instance_types`, else the launch template's type, else t3.medium, which EKS then runs. Windows nodes by `ami_type`. A `capacity_type` or `ami_type` that a module hands on as null is On-Demand and Linux, at `defaulted_attribute`. Each node's volumes: every one the launch template maps, or without a template of `disk_size`, 20 GiB when it is not set and 50 GiB for Windows, once the usage file states its type. The root volume of a template that maps none, from [the image](#the-image-of-an-instance) or else the usage file. A public IPv4 address for each node when the launch template asks for them, else from the usage file. Data sent out to the internet, from the usage file, at its four tiers of quantity. CPU credits and detailed monitoring, as for `aws_instance`. Data sent to another Availability Zone or Region, from the usage file. Spot nodes at the On-Demand price as [the most they can cost](#aws-spot-prices). | Capacity Block nodes. The volume of a group with no launch template and no `node_volume_type`, as AWS's pages do not state which type EKS makes. The I/O requests of a magnetic volume. A warm pool |
| `aws_db_instance` | Instance hours by class, engine and licence model, licence included for SQL Server when it is not set, Single-AZ or Multi-AZ, SQL Server's Multi-AZ at its mirrored price. A read replica whose engine, version, licence model or storage size the plan does not know until apply takes its source's, when the plan holds the source. Storage by type, gp3 when neither the type nor IOPS is set. gp3 IOPS and throughput above what the storage includes: 3,000 IOPS and 125 MiB/s, or 12,000 IOPS and 500 MiB/s from 400 GiB (200 GiB for Oracle; never for SQL Server). io1 and io2 IOPS. Magnetic storage's I/O requests, backup storage past the free amount and CPU credits of a T3 or T4g class, from the usage file. Extended Support of MySQL and PostgreSQL for each vCPU of the class, both copies of a Multi-AZ instance, in year 1 and 2 or year 3 pricing by the month. The log data Enhanced Monitoring sends to CloudWatch Logs, from the usage file. Database Insights in advanced mode, and Performance Insights kept past 7 days, for each vCPU. | Aurora engines, priced as clusters. RDS Custom. Oracle's multitenant configuration. The SQL Server and Windows licences of the classes AWS bills them apart for, such as `db.m7i`, for which its price list states no rate. A dedicated log volume. The price of an instance on an Outpost. A licence model AWS does not sell for the engine, and Oracle's when it is not set. Extended Support for a version the release's table of dates does not hold, or after it ends, or not known until apply. The storage of Enhanced Monitoring's log data. A blue/green update. Data transfer |
| `aws_rds_cluster` | Aurora: storage, I/O requests on Standard storage and backup storage past the cluster's size, each from the usage file, at the Standard or I/O-Optimized price by `storage_type`. A Multi-AZ DB cluster of MySQL or PostgreSQL: storage by type, io1 when it is not set. io1 and io2 IOPS. Backup storage, from the usage file. Extended Support for each vCPU of all three instances. Database Insights of a Multi-AZ DB cluster, for each vCPU of all three instances. | A Multi-AZ DB cluster's instance hours, with their unit price: AWS's pages do not say how its three instances' hours count against that price. Its gp3 IOPS, with their unit price, as AWS does not state what a cluster's gp3 storage includes. Its gp3 throughput, with its unit price, as AWS sets it from the IOPS and does not state how. Extended Support of a version not known until apply. Aurora Serverless v1, which AWS ended on 31 March 2025. Aurora Limitless Database. Backtrack. A global database's replicated writes. Data API requests. Data transfer |
| `aws_rds_cluster_instance` | Aurora instance hours by class and engine, at the I/O-Optimized price when its cluster's `storage_type` is `aurora-iopt1`. Serverless v2 capacity, from the usage file. CPU credits of a T3 or T4g class, from the usage file. Extended Support of Aurora MySQL 2 and 3 and Aurora PostgreSQL 11 to 17 for each vCPU of the class. The log data Enhanced Monitoring sends to CloudWatch Logs, from the usage file. Database Insights in the advanced mode of the cluster, and Performance Insights kept past 7 days, for each vCPU or for the Serverless v2 capacity of the usage file. | The storage type of a cluster the plan does not hold. Extended Support of a Serverless v2 instance. A version the release's table of dates does not hold, or not known until apply, or of a cluster the plan does not hold. The storage of Enhanced Monitoring's log data. Data transfer |
| `aws_s3_bucket` | What the usage file states: storage in S3 Standard at its three tiers of quantity, and PUT and GET requests. Storage in Standard-IA, One Zone-IA, the three tiers of Intelligent-Tiering, Glacier Instant Retrieval and Glacier Flexible Retrieval, reads from the first two and from Glacier Instant Retrieval, and the objects Intelligent-Tiering monitors, each once the usage file states it. Data sent out to the internet, from the usage file, at its four tiers of quantity. Data sent to another Region, from the usage file | Requests to a class other than S3 Standard, moves between classes, and the charge for objects smaller or held for less time than their class's minimum. The storage a lifecycle rule moves to another class, when the usage file states none. Glacier Deep Archive |
| `aws_lambda_function` | Requests, and duration for the function's `memory_size` in GB-seconds, at the x86_64 or the Arm price by `architectures` and at its three tiers of quantity. Ephemeral storage above 512 MB. All from the runs a month and their average duration in the usage file. AWS's free amount is not taken off | Lambda Managed Instances. SnapStart, on every runtime but Java. The operations and data of a durable function. Tenant isolation. Response streaming and data transfer |
| `aws_lambda_provisioned_concurrency_config` | The concurrency for every hour of the month, for the memory and the architecture of the function it names, directly or through its `aws_lambda_alias`. Requests and duration of the runs it serves, from the usage file | A function the plan does not hold |
| `aws_dynamodb_table` | On provisioned capacity, the read and write capacity of the table and of its global indexes, for every hour of the month. On-demand, the read and write requests the usage file states. Both in the Standard or the Infrequent Access table class, and at the price of replicated writes when the table has a replica. Storage, the storage of point-in-time recovery and reads of the stream, from the usage file. The same again, without the stream, for each `replica`, at the prices of its own Region | The one-time copy of a table's data to a new replica. Raising the warm throughput and importing from S3, each charged once. AWS's free capacity and storage, which the estimate names and takes nothing off for |
| `aws_kms_key`, `aws_kms_external_key`, `aws_kms_replica_key`, `aws_kms_replica_external_key` | The key by the month. Requests, from the usage file, at the price of the key's kind: symmetric and HMAC, RSA 2048, or another asymmetric one. The price of one more key for each of the first two rotations of a key that rotates, from the usage file | The requests to a replica whose primary key the plan does not hold. A custom key store's own cost. GenerateDataKeyPair requests |
| `aws_secretsmanager_secret` | The secret by the month. API requests, from the usage file | Each `replica`, billed as a secret of its own Region |
| `aws_ecr_repository` | What the usage file states: storage, archived storage and images restored from it, and data sent out to the internet at its four tiers of quantity. Images pulled from or copied to another Region, from the usage file | The 100 GB a month sent to the internet that AWS gives each account free are not taken off |
| `aws_sqs_queue` | Requests, from the usage file, at the price of a standard or a FIFO queue and at its three tiers of quantity. Requests to a fair queue | Nothing |
| `aws_sns_topic` | What the usage file states. For a standard topic: requests, and deliveries to HTTP endpoints, by email and to Amazon Data Firehose. For a FIFO topic: requests, the data published, the messages and data delivered, and its archive | Text messages, mobile push notifications, message filtering by payload and message data protection |
| `aws_sns_topic_data_protection_policy` | The message data it scans and the audit reports it writes, from the usage file | Nothing. |
| `aws_dynamodb_table_replica` | The capacity of its table, or the requests the usage file states, at the prices of replicated writes and of the replica's own Region, in the table class of the table or of `table_class_override`. Storage and point-in-time recovery, from the usage file | The capacity of the table's global indexes, which a `replica` block of the table is priced with. The one-time copy of the table's data. A replica whose table the plan does not hold |
| `aws_dynamodb_global_secondary_index` | The index's own read and write capacity for every hour of the month, or on an on-demand table the requests the usage file states. Its storage, from the usage file | The index in each of its table's replicas. Raising the warm throughput. An index whose table the plan does not hold |
| `aws_elasticache_replication_group` | The hours of every node, over all its shards and replicas, at the price of its engine and node type. The usage file's `nodes` takes the place of the count, for a group that scales. Synchronous writes, when `durability` is `sync`. Extended Support of Redis OSS 4, 5 and 6 from the day after standard support ends. Backups and the data a Global Datastore sends to other Regions, from the usage file | The nodes of a group that joins a Global Datastore, whose node type the primary group in another Region states. Extended Support for a version the release's table of dates does not hold. A shard on Outposts, which is priced as one in the Region |
| `aws_elasticache_cluster` | Each node's hours, for Memcached or Redis OSS, and on Outposts at its own price. A node of a replication group takes the group's node type, engine and version. Extended Support as above. Backups, from the usage file | A node of a group the plan does not hold |
| `aws_elasticache_serverless_cache` | The data the cache holds, from the usage file, and never less than AWS bills: 100 MB on Valkey, 1 GB on Redis OSS and Memcached, or the minimum in `cache_usage_limits`. Processing units, from the usage file, and never less than that minimum. Backups, from the usage file | Nothing |
| `aws_memorydb_cluster` | The hours of every node over its shards and replicas, at the price of its engine. Data written, snapshots and what a multi-Region cluster sends to other Regions, from the usage file. On Valkey the first 10 TB written a month are free | Nothing |
| `aws_dax_cluster` | The hours of its `replication_factor` nodes | Nothing |
| `aws_opensearch_domain`, `aws_elasticsearch_domain` | The hours of the data, cluster manager, warm and coordinator nodes. Each data node's volume by type, and on gp3 the IOPS and throughput above what a volume of its size includes. Extended Support by version: by the normalized hour, or for the oldest versions since November 2026 the price of the nodes again. Data in warm, cold and managed storage, from the usage file | Extended Support for a version the release's table of dates does not hold. A volume with no `volume_type`. Data sent out to the internet and direct queries |
| `aws_opensearchserverless_collection` | Indexing and search compute and storage, from the usage file. Without it, the first collection of the plan in a Region is priced at the least AWS bills for a classic one: an OCU each for indexing and search at every hour, or half of one with `standby_replicas` disabled. The others share that compute, and vector search collections share one of their own | The compute of a collection in a `collection_group_name`, which AWS bills to the group, unless the usage file states it on the collection |
| `aws_opensearchserverless_collection_group` | The indexing and search compute of all its collections, from the usage file, else the least that `capacity_limits` holds at every hour | The compute of a group with no least capacity, unless the usage file states it. |
| `aws_opensearch_vpc_endpoint`, `aws_opensearchserverless_vpc_endpoint`, `aws_msk_vpc_connection` | The hours of the endpoint in each Availability Zone of its subnets, and the data it processes at its three tiers of quantity, from the usage file | The private hosted zone AWS makes with an endpoint of OpenSearch Serverless. |
| `aws_osis_pipeline` | The hours of its OpenSearch compute units: the usage file's `ocus`, else `min_units` | Nothing |
| `aws_kinesis_stream` | A provisioned stream's shards by the hour, records kept longer than a day, each payload unit from the usage file, and `shard_level_metrics` as CloudWatch metrics of each shard. An on-demand stream's hours, and the data written, read and kept past a day, from the usage file, at the prices of On-demand Standard. Records kept past seven days, from the usage file | On-demand Advantage, which an account chooses. The shard metrics of an on-demand stream, whose shards the plan does not state |
| `aws_kinesis_stream_consumer` | The hours of the consumer for each shard of its stream, and what it reads, from the usage file. The stream's shards and capacity mode are read from the plan with `ref_attr` | A consumer of a stream outside the plan, unless the usage file states `shards` |
| `aws_kinesisanalyticsv2_application` | For Apache Flink: the KPUs of the parallelism the plan states, or the `kpus` of the usage file, the KPU for its orchestration, and 50 GB of running application storage for each KPU. Its snapshots, from the usage file. For a Studio notebook and for SQL, the KPUs the usage file states, with the two more that a notebook takes | An application the plan does not start, until the usage file states its KPUs |
| `aws_kinesis_firehose_delivery_stream` | The data taken in, from the usage file, by source and by destination: Iceberg tables and Snowflake have prices of their own. Format conversion, dynamic partitioning, decompression, and delivery into a VPC in each Availability Zone of its subnets | What a Lambda function adds to records on their way to an Iceberg table |
| `aws_msk_cluster` | The hours of its brokers. Standard brokers: the volumes, throughput provisioned for them, and the low-cost tier from the usage file. Express brokers: the data written and kept, from the usage file. Private connectivity by the hour for each way to sign in | CloudWatch metrics past the default level of monitoring |
| `aws_msk_serverless_cluster` | The hours of the cluster. Partitions, data written, read and kept, from the usage file | Nothing |
| `aws_docdb_cluster`, `aws_neptune_cluster` | The storage, the I/O requests of Standard storage, and the backups past the size of the cluster, from the usage file. | What a global cluster copies to its other Regions |
| `aws_docdb_cluster_instance`, `aws_neptune_cluster_instance` | The instance by the hour, at the price of its cluster's storage type. Serverless capacity and CPU credits, from the usage file. Extended Support of DocumentDB 3.6 by the vCPU, from the day AWS starts to bill it. | The cluster's storage type, and Extended Support, when the plan does not hold the cluster |
| `aws_redshift_cluster` | Each node by the hour, twice the nodes for a cluster in two zones. Managed storage, concurrency scaling, the data Spectrum scans and manual snapshots, from the usage file. | Reserved nodes. Data shared with another Region |
| `aws_redshiftserverless_workgroup`, `aws_redshiftserverless_namespace` | The RPU-hours of the workgroup, and the storage and the snapshots of the namespace, from the usage file. | Capacity reservations |
| `aws_mq_broker` | The broker by the hour, by its engine, its type and its deployment: one instance, an ActiveMQ pair, or a RabbitMQ cluster of three. Its storage, from the usage file. | Data between zones. Replication to another Region |
| `aws_directory_service_directory`, `aws_directory_service_region`, `aws_directory_service_shared_directory` | A Simple AD or an AD Connector by the hour, by its size. Each domain controller of a managed Microsoft AD by the hour, by its edition, and those in a second Region at that Region's price. Each account a directory is shared with. | The directory of an account that WorkSpaces, WorkMail or WorkDocs makes free, which is priced and named. A region or a share of a directory the plan does not hold |
| `aws_dms_replication_instance` | The instance by the hour, in one zone or two, and the storage past what its family includes. CPU credits, from the usage file. | The storage of a family for which AWS does not state what the price includes, such as C6i |
| `aws_dms_replication_config` | DMS Serverless by the hours of its capacity units (DCUs), in one zone or two: the usage file's, else `min_capacity_units` at every hour, or 1 DCU with none stated, for a replication that `start_replication` starts and that goes on after its first load | The capacity it adds above the least, unless the usage file states the hours. Data to another zone, another Region or outside AWS. |
| `aws_mwaa_environment` | The environment by the hour, by its class. The workers, schedulers and web servers past those that come with it, at the least the environment states. What it adds under load and its metadata database, from the usage file. | The logs it sends to CloudWatch |
| `aws_transfer_server` | Each protocol the server offers, by the hour. A stopped server is billed as a running one. Data in and out, and the AS2 messages received in their price tiers, from the usage file. | What an AS2 message of more than 50 MB costs past the first 50. Data sent to the internet |
| `aws_transfer_connector` | The calls and the data of an SFTP connector, or the messages an AS2 connector sends in their price tiers, from the usage file. | What an AS2 message of more than 50 MB costs past the first 50 |
| `aws_transfer_web_app` | Its web app units by the hour, one when the plan states none. | Nothing |
| `aws_transfer_workflow` | The data its steps decrypt, from the usage file. | Other steps, for which AWS's price list has no price |
| `aws_sagemaker_endpoint` | The instances of each variant of its endpoint configuration by the hour, shadow variants among them, and their volumes. A serverless variant by the seconds it computes, from the usage file, and its provisioned concurrency for every second of the month. Data in and out, from the usage file. | The volume of a variant that states no size. |
| `aws_sagemaker_endpoint_configuration` | Its instances, priced on the `aws_sagemaker_endpoint` that names it. | A configuration no endpoint of the plan names |
| `aws_sagemaker_notebook_instance` | The instance by the hour, and its volume, 5 GB when the plan states no size. | Nothing |
| `aws_sagemaker_app` | A JupyterLab, Code Editor, Studio Classic or RStudio app by the hour of the instance type it states. | An app that states no instance type and takes its space's or domain's. Canvas and TensorBoard apps |
| `aws_sagemaker_space` | The volume of the space, by the size the plan states. | The default volume of its domain. Its apps, priced on their own resources |
| `aws_sagemaker_domain` | The home directories of its users, on the EFS file system AWS makes for it, from the usage file. | Its RStudio server. Its apps, priced on their own resources |
| `aws_sagemaker_mlflow_tracking_server` | The server by the hour, by its size. Its metadata, from the usage file. | The artifacts, in the bucket of yours it writes to |
| `aws_sagemaker_feature_group` | The online store: the capacity it provisions by the hour, or its requests, and what it holds, both from the usage file. | The offline store, billed as S3 storage on its bucket |
| `aws_emr_cluster`, `aws_emr_instance_group`, `aws_emr_instance_fleet` | Each instance by the hour, at EMR's price and at EC2's, for an instance group or a fleet, with Spot instances at the On-Demand price as [the most they can cost](#aws-spot-prices). The volumes the plan states and the root volumes. Every hour of the month, or the hours the usage file states. | The volumes EMR gives a type that has no storage of its own, and those of a fleet that lists several types. The IOPS and throughput of a volume |
| `aws_emrserverless_application` | The vCPU, memory and storage of its workers, on x86 or Arm, from the usage file. | The hours of the workers `initial_capacity` keeps ready, until the usage file counts them |
| `aws_emrcontainers_virtual_cluster` | What EMR adds for the vCPU and memory of its jobs, on EC2 nodes and on Fargate, from the usage file. | The nodes and pods, priced on the resources of EKS |
| `aws_grafana_workspace`, `aws_grafana_license_association` | The active editors of the workspace, one unless the usage file states them, its viewers, and the users of the Enterprise plugins, from the usage file. | Nothing |
| `aws_prometheus_workspace` | The samples it takes in and its storage, in their price tiers, and the samples of queries, from the usage file. | The 200 billion query samples a month an account has free |
| `aws_prometheus_scraper` | The collector by the hour, and the samples it collects, from the usage file. | The metrics a scraper sends to CloudWatch |
| `aws_dx_connection` | The port by the hour, by its location and its speed, at the price of pay as you go. | The flat rate, which the plan does not state. What the location and your network provider charge |
| `aws_dx_hosted_connection` | Nothing, as AWS bills its hours to the account it is made for. | Its port hours |
| `aws_dx_private_virtual_interface`, `aws_dx_transit_virtual_interface`, `aws_dx_public_virtual_interface` | The data sent to the Direct Connect location, from the usage file. The hours of SiteLink on a private or a transit interface. | The data over SiteLink. The price of data from another Region through a gateway |
| `aws_apprunner_service` | The memory of the instances kept ready, by the minimum of its auto scaling configuration. The vCPUs of active instances, the memory of those past the minimum and build minutes, from the usage file. The monthly fee of automatic deployments. | The second set of instances that runs during a deployment |
| `aws_synthetics_canary` | Its runs, by the rate of its schedule or from the usage file. | The Lambda function, logs, metrics and storage of each run. The 100 runs a month an account has free |
| `aws_guardduty_detector` | The CloudTrail management events and the network logs GuardDuty reads, in their price tiers, from the usage file. For a detector with no feature resource of its own, what the protection plans read that AWS turns on with it. | Nothing |
| `aws_guardduty_detector_feature`, `aws_guardduty_member_detector_feature`, `aws_guardduty_organization_configuration_feature` | What the protection plan it turns on reads or watches: S3 events, EKS audit logs, scans of volumes, databases, Lambda network logs, the vCPUs of Runtime Monitoring and AI events, in their price tiers, from the usage file. | The data risk of databases and the AI analyst, which are named |
| `aws_guardduty_organization_configuration` | The events and network logs of the accounts it turns GuardDuty on for, from the usage file. | The data sources of its deprecated block |
| `aws_guardduty_malware_protection_plan` | The gigabytes and the objects scanned in the bucket, from the usage file. | The requests GuardDuty makes to S3. The amount an account has free each month |
| `aws_securityhub_account`, `aws_securityhub_organization_configuration` | The security checks, the findings of other products and the evaluations of automation rules, in their price tiers, from the usage file. | The 10,000 findings a month an account has free. What AWS Config records for the checks |
| `aws_guardduty_member`, `aws_securityhub_member` | Nothing, as a member costs nothing by itself. | What the services read in the account, priced on the resources of that account |
| `aws_securityhub_account_v2` | The resources the plan watches by the hour, and its additions: code scans of functions, threat analysis and runtime monitoring, from the usage file. | Machine images, and resources in Azure and Google Cloud |
| `aws_inspector2_enabler`, `aws_inspector2_organization_configuration` | The instances, images, functions and repositories it scans, by the types it turns on, from the usage file. | CIS checks |
| `aws_macie2_account`, `aws_macie2_member`, `aws_macie2_organization_configuration` | The buckets and the objects watched by the day, and the gigabytes Macie reads by itself, in their price tiers, from the usage file. | Nothing |
| `aws_macie2_classification_job` | The gigabytes the job reads, in their price tiers, from the usage file. | The requests Macie makes to S3 |
| `aws_detective_graph`, `aws_detective_member`, `aws_detective_organization_configuration` | The gigabytes of logs and findings taken in, in their price tiers, from the usage file. | Nothing |
| `aws_shield_subscription` | The monthly fee of Shield Advanced, once for a payer account. | Nothing |
| `aws_shield_protection` | The data the protected resource sends out, at the price of its kind and in its price tiers, from the usage file. A hosted zone costs nothing. | Nothing |
| `aws_fms_policy` | The monthly fee of the policy by its kind, and nothing for a policy that a subscription to Shield Advanced includes. | A policy for the firewall of another seller. The web ACLs, firewalls and rules the policy makes in each account |
| `aws_auditmanager_assessment` | The evidence collected, from the usage file. | Nothing |
| `aws_securitylake_aws_log_source` | The gigabytes the source takes in, at the price of its kind, and their conversion, from the usage file. | The S3 storage of `aws_securitylake_data_lake`, which is named |
| `aws_config_organization_managed_rule`, `aws_config_organization_custom_rule`, `aws_config_organization_custom_policy_rule`, `aws_config_organization_conformance_pack` | The evaluations over all the accounts, in their price tiers, from the usage file. | What AWS Config records in each account |
| `aws_appsync_graphql_api`, `aws_appsync_api` | The operations, the updates sent to subscribers and the minutes clients are connected, from the usage file. | The logs of the API and its enhanced metrics, which CloudWatch bills. Data out |
| `aws_appsync_api_cache` | The cache by the hour, for its size. | A cache of the older types, such as `T2_MEDIUM`, for which the price list has no price |
| `aws_appconfig_environment` | The requests for a configuration, the configurations received and the hours of experiments, from the usage file. | Nothing |
| `aws_codeartifact_domain` | The storage and the requests of all the repositories of the domain, from the usage file. | Data out. The amount an account has free each month |
| `aws_codecommit_repository` | The active users of the account past the first five, from the usage file. | Storage and Git requests past what the users bring |
| `aws_amplify_app` | The build minutes by the size of the machine, the storage, the data served, and the requests and memory of an app whose pages a server renders, from the usage file. The monthly fee of the firewall, once a web ACL is linked to the app. | The flat rate plans of Amplify |
| `aws_codebuild_fleet` | The machines of the fleet for every minute of the month, by their size, by their vCPUs and memory, or by the instance type. | Machines the fleet adds, until the usage file counts them. Builds past the fleet that run on demand. More than 64 GB of disk on a custom instance |
| `aws_ec2_host` | The host by the hour, for its instance family. | The licence of an operating system that AWS provides for the instances on it |
| `aws_ec2_capacity_reservation` | The instances that are reserved and not used, by the hour, for their type and platform. The usage file states how many run in the reservation. The Region fee of a dedicated one, [once for a Region](#the-region-fee-of-dedicated-instances). | The part of a month after the reservation has ended |
| `aws_ec2_fleet`, `aws_spot_fleet_request` | The instances the target capacity and the weights ask for, by the hour, as the one type the fleet names in the plan or in its launch template, with Spot instances at the On-Demand price as [the most they can cost](#aws-spot-prices). The volumes that the launch template or the launch specification maps, and the root volume of [the image](#the-image-of-an-instance). | Several types at once: the usage file states the one to price. The volumes of a fleet whose launch templates or specifications differ. Data sent out and public IPv4 addresses |
| `aws_batch_job_definition` | The jobs that run on Fargate, at the size `container_properties` or `ecs_properties` states: their vCPU and memory hours, the Windows licence and ephemeral storage above 20 GB, by the hours the usage file states. Jobs on Fargate Spot, at the regular price as [the most they can cost](#aws-spot-prices). | Jobs on instances, which are priced on their compute environment or as instances. A new definition whose properties hold a value that only the apply tells, such as the ARN of a new role: Terraform then shows none of them, so the size is not known. Public IPv4 addresses and the data the jobs send |
| `aws_batch_compute_environment` | The instance hours, or the vCPU and memory hours of jobs on Fargate, from the usage file, with Spot instances at the On-Demand price as [the most they can cost](#aws-spot-prices). The volumes of the instances, for the share of the month that they run. | Data sent out and public IPv4 addresses |
| `aws_elastic_beanstalk_environment` | The instances its settings start at the least, by the hour, their root volumes, whose size and type the settings state or else the usage file, and the hours of the load balancer. A classic load balancer unless the settings name another. | What passes the load balancer. Settings of a saved configuration. Data sent out and public IPv4 addresses |
| `aws_ecs_express_gateway_service` | The vCPU and memory hours of the tasks its scaling keeps at the least, on x86 or Arm. The hours of the load balancers, which services share, from the usage file. | What passes the load balancer. Data sent out, logs |
| `aws_lambda_capacity_provider` | The instance hours at EC2's price, and what Lambda adds to manage them, from the usage file. Their root volumes for the same hours, at the type and size that the usage file states. | Volumes beside the root volume |
| `aws_lambdamicrovms_microvm`, `aws_lambdamicrovms_image` | The vCPU and memory hours of a machine, and what its snapshots or those of an image write, read and hold, from the usage file. | The week an image is billed for at least |
| `aws_lambdaweb_function` | The requests, and the vCPU and memory hours, from the usage file. | Data sent out |
| `aws_ami_copy`, `aws_ami_from_instance`, `aws_ebs_snapshot_import` | The storage of the snapshots, from the usage file. For an import, in the standard or the archive tier, and data restored from the archive tier. | The data a copy from another Region sends |
| `aws_ebs_fast_snapshot_restore` | Every hour that fast restores are on, for one snapshot in one Availability Zone. | Nothing |
| `aws_ebs_volume_copy` | The new volume as an `aws_ebs_volume`, by what it states and else by its source in the plan. The copy itself, once, by the data in the source, from the usage file. | A copy that does not state its type and whose source is not in the plan |
| `aws_imagebuilder_image`, `aws_imagebuilder_image_pipeline` | The hours of the instances that build and test, and the storage of the images, from the usage file. | The volumes of those instances. A container image, whose storage its ECR repository states |
| `aws_ec2_transit_gateway_peering_attachment_accepter` | The hours of the attachment at this end. | The hours at the other end. Data between Regions |
| `aws_ec2_traffic_mirror_session` | The hours of the session. | The copies of the packets, which are billed as data between zones |
| `aws_ec2_network_insights_analysis`, `aws_ec2_network_insights_access_scope` | An analysis each time it runs, one unless the usage file states more. For an access scope, the network interfaces its analyses look at, from the usage file. | Nothing |
| `aws_savingsplans_savings_plan` | Nothing. The estimate prices usage at On-Demand prices, and the plan's `commitment` pays for a part of it. | What the plan saves, and the part of the commitment that nothing uses |
| `aws_autoscaling_policy`, `aws_appautoscaling_policy` | The CloudWatch alarms that AWS makes for a target tracking policy, which the plan does not show: two for a policy of an Auto Scaling group or an ECS service that reads one metric and scales both ways, as AWS's guides state, and for any other the number in the usage file. At the high-resolution price when the metric is read more often than once a minute. | Nothing. A policy of another kind costs nothing, and its alarm is a resource of its own |
| `aws_bedrock_provisioned_model_throughput` | The model units by the hour, for the model and the commitment. A customized model of the plan is priced as its base model. | A model whose price AWS's list does not state, such as Anthropic's |
| `aws_bedrock_custom_model` | The storage of the model by the month. | The training, billed once. A model whose storage price AWS's list does not state |
| `aws_cloudfront_monitoring_subscription` | The eight additional metrics of the distribution, at the price of a custom metric in us-east-1. | Nothing |
| `aws_cloudformation_stack`, `aws_cloudformation_stack_set` | The operations of hooks and of resource types from outside AWS, from the usage file. | The resources the template makes, which the plan does not list and AWS bills as any others |
| `aws_vpc_ipam` | The active IP addresses it manages, by the hour, from the usage file. Nothing on the Free Tier. | Nothing |
| `aws_vpc_ipam_pool_cidr` | Each address of a public IPv4 block that Amazon provides, by the hour, on the pool the block enters first. Any other block costs nothing. | A block of a pool that is not in the plan |
| `aws_route53_resolver_firewall_domain_list` | Each domain name in the list, by the month. A list imported from a file takes the number from the usage file. | Nothing |
| `aws_route53_resolver_firewall_rule_group_association` | The queries the firewall inspects, from the usage file, at their two tiers of quantity. The hours of the association when a rule of its group protects against DNS tunneling or generated names. | The hours of advanced rules in a group that is not in the plan |
| `aws_ssm_parameter` | An advanced parameter by the hour, and the calls to it, from the usage file. A standard one is free. | What an `Intelligent-Tiering` parameter costs once AWS makes it an advanced one |
| `aws_ssm_activation` | The sessions of Session Manager and the invocations of Run Command on the servers registered with it, from the usage file | Nothing |
| `aws_cloudwatch_dashboard`, `aws_cloudwatch_log_metric_filter` | Each dashboard by the month. The custom metrics a filter makes, one unless the usage file states more. | What AWS gives each account free |
| `aws_cloudwatch_metric_stream` | The metric updates it sends, from the usage file. | Nothing |
| `aws_flow_log` | The data it delivers, by where it goes: CloudWatch Logs at the class of the log group, S3 or Firehose, in the four price tiers, and the change to Parquet. From the usage file. | Nothing |
| `aws_cloudwatch_log_delivery` | The logs an AWS service delivers, by where its destination sends them: CloudWatch Logs, S3 or Firehose, in the four price tiers, with the prices of their own that the logs of CloudFront, AWS WAF and MediaTailor have. The change to Parquet. CloudFront's delivery to S3 costs nothing. From the usage file | The lower price of a log group of the Infrequent Access class. A destination with no `delivery_destination_type`. |
| `aws_vpc_peering_connection` | Data between zones, billed where it is sent and where it is received, and data to a VPC in another Region, from the usage file. The connection itself is free. | Nothing |
| `aws_cloudwatch_event_bus`, `aws_cloudwatch_event_archive`, `aws_cloudwatch_event_api_destination` | The events of your own or of a partner, the data an archive takes in and keeps, and the events sent to an API destination, from the usage file. | Events sent to the bus of another account. Schema discovery |
| `aws_pipes_pipe`, `aws_scheduler_schedule` | The requests of a pipe, from the usage file. The invocations of a schedule, of which 14 million a month are free. | Nothing |
| `aws_service_discovery_service`, `aws_service_discovery_instance` | The resources registered in Cloud Map, and the calls that look them up, from the usage file. An instance the plan holds is one resource. | Route 53 health checks of a service |
| `aws_service_discovery_private_dns_namespace`, `aws_service_discovery_public_dns_namespace` | The hosted zone Route 53 bills for the namespace, at the lower price from the plan's 26th zone or namespace on, and the queries to a public one, from the usage file. | Nothing |
| `aws_route53_resolver_endpoint` | The network interface of each address by the hour, and the queries through the endpoint, from the usage file. | Detailed metrics |
| `aws_cloudtrail` | Data events, network activity events and Insights, for a trail whose selectors record them, and management events that another trail records already, from the usage file. | Nothing |
| `aws_config_configuration_recorder`, `aws_config_config_rule`, `aws_config_conformance_pack` | The configuration items, recorded as they change or once a day, and the evaluations of a rule and of a pack in the three price tiers, from the usage file. | Proactive evaluations |
| `aws_codepipeline`, `aws_codebuild_project` | A V1 pipeline by the month, and the action minutes of a V2 one. The build minutes of a project by the kind and the size of its machine, Lambda among them. Minutes come from the usage file. | Builds on instances and on macOS outside a fleet. A Docker server |
| `aws_cognito_user_pool` | The monthly active users at the price of the pool's plan, and those who sign in through SAML or OIDC, from the usage file. | Threat protection on Lite. Messages, and tokens of apps without a user |
| `aws_glue_job`, `aws_glue_crawler` | The minutes a job runs, from the usage file, times the DPUs of its workers: standard, flexible or with more memory, each at its price since Glue 6.0 and before. The DPU-hours of a crawler. | Jobs on Ray, and the lower price of Graviton workers |
| `aws_athena_workgroup`, `aws_athena_capacity_reservation` | The data the queries scan, from the usage file. Reserved DPUs by the hour. | Sessions of Apache Spark |
| `aws_acmpca_certificate_authority` | The authority by the month, by its mode, and the certificates it issues, in the three price tiers, from the usage file. | OCSP |
| `aws_lambda_event_source_mapping` | The provisioned pollers it always keeps, for a queue or for Kafka, by the hour, or those the usage file states. A mapping without provisioned pollers is free. | What several mappings of one poller group save by sharing units |
| `aws_eks_capability` | The capability by the hour, for Argo CD, ACK or kro, and the custom resources it manages, from the usage file. | Nothing |
| `aws_sesv2_email_identity`, `aws_ses_domain_identity`, `aws_ses_email_identity` | The emails sent from the identity and their attachments, from the usage file, at the price of an account without an SES pricing plan. | The prices of the pricing plans |
| `aws_sesv2_dedicated_ip_pool`, `aws_sesv2_dedicated_ip_assignment` | A pool of managed addresses by the month, and the emails sent through it in the four price tiers, from the usage file. Each leased address by the month. A standard pool is free. | Nothing |
| `aws_sesv2_account_vdm_attributes` | The emails Virtual Deliverability Manager watches once it is on, in the three price tiers, from the usage file. | Questions asked on its dashboard |
| `aws_sesv2_tenant`, `aws_sesv2_multi_region_endpoint` | The tenant by the month, and what AWS adds to each email of a tenant or through a global endpoint, from the usage file. | Nothing |
| `aws_ses_receipt_rule` | The emails received and their chunks of 256 KB, from the usage file. | Nothing |
| `aws_ecr_registry_scanning_configuration` | The images Amazon Inspector scans, and those it scans again, for a registry with enhanced scanning, from the usage file. Basic scanning is free. | Nothing |
| `aws_ecr_replication_configuration` | The image data copied to each other Region the first rule names, from the usage file. | The destinations of further rules |
| `aws_ecrpublic_repository` | Storage, of which 50 GB a month are free, from the usage file. | Data pulled from it |
| `aws_s3_bucket_inventory`, `aws_s3_bucket_analytics_configuration` | The objects the lists name, and the objects an analysis watches, from the usage file. | Nothing |
| `aws_s3_bucket_metric` | The 16 request metrics of a filter at the price of custom metrics, or as many as the usage file states. | What AWS gives each account free |
| `aws_s3_bucket_metadata_configuration` | The updates written to the metadata tables, and the objects of the live inventory table in a bucket of more than a billion, from the usage file. | Storage of the tables and queries on them |
| `aws_s3control_storage_lens_configuration` | The objects a dashboard of the advanced tier watches, in the three price tiers, from the usage file. A dashboard of the free tier is free. | Nothing |
| `aws_s3_bucket_accelerate_configuration` | Accelerated data, in and out, once acceleration is on, from the usage file. | Nothing |
| `aws_s3_bucket_replication_configuration` | Data copied to a bucket in another Region, and Replication Time Control, from the usage file. | The requests that write the copies, which the other bucket bills |
| `aws_s3_directory_bucket` | S3 Express One Zone: storage, requests, and the data they write and read, from the usage file. | A bucket in a Local Zone |
| `aws_s3control_access_grants_instance` | The requests for credentials, from the usage file. | Nothing |
| `aws_db_proxy_target` | RDS Proxy by the hour for each vCPU behind it: the class of an RDS instance, or of every instance of an Aurora cluster, when the plan holds the database, and else the usage file. AWS bills at least 2 vCPUs. The capacity of Serverless v2 instances, 8 units at least. The proxy itself is free. | The standby of a Multi-AZ instance: AWS does not say whether it counts |
| `aws_db_proxy_endpoint` | An added endpoint of a proxy in each Availability Zone of its subnets, and the data it processes in the three price tiers, from the usage file. | Nothing |
| `aws_db_snapshot`, `aws_db_snapshot_copy`, `aws_db_cluster_snapshot`, `aws_rds_cluster_snapshot_copy`, `aws_db_instance_automated_backups_replication` | Backup storage at the price of RDS or of Aurora, in the Region a copy is kept in, from the usage file. | What is left of the free backup storage. The data a copy to another Region sends |
| `aws_docdb_cluster_snapshot`, `aws_neptune_cluster_snapshot`, `aws_memorydb_snapshot`, `aws_redshift_cluster_snapshot`, `aws_redshiftserverless_snapshot` | The storage of the snapshot, from the usage file, by engine for MemoryDB and by kind of node for Redshift. | What is left of the free backup storage |
| `aws_redshift_snapshot_copy` | The data copied to the other Region, and the manual snapshots kept there, from the usage file. | Nothing |
| `aws_rds_export_task` | The GB of the snapshot exported to S3, from the usage file. | The files in the bucket, which the bucket bills |
| `aws_msk_replicator` | The hours of the replicator, and the data it copies, from the usage file | The transfer between two Regions, which the estimate names |
| `aws_dsql_cluster` | The distributed processing units (DPUs) it uses, its storage and what point-in-time recovery keeps, from the usage file. AWS's free 100,000 DPUs and 1 GB a month are named and not taken off | Restores. |
| `aws_mskconnect_connector` | The hours of its workers' capacity units: `worker_count`, or with autoscaling the usage file's `workers`, else `min_worker_count` | Nothing |
| `aws_efs_file_system` | Storage by class, in every zone or in one, from the usage file. With elastic throughput, the data read and written. With provisioned throughput, what is above the 50 KiB/s that each GiB of Standard storage includes. Data read from Infrequent Access and Archive and moved to them, when the usage file states it. The backups that an `aws_efs_backup_policy` turns on, from the usage file | Restores of a backup |
| `aws_fsx_windows_file_system`, `aws_fsx_ontap_file_system`, `aws_fsx_openzfs_file_system` | The storage and throughput capacity the plan states, by deployment, and SSD IOPS above the 3 that each GB includes. Backups, from the usage file. For ONTAP, the capacity pool and its requests, from the usage file. For OpenZFS on Intelligent-Tiering, a read cache of a stated size, and each tier, its monitoring and its requests, from the usage file | A read cache whose size follows the throughput |
| `aws_fsx_lustre_file_system` | Storage by deployment, disk and `per_unit_storage_throughput`, scratch included. Metadata IOPS above what the automatic mode gives a file system of its size. On Intelligent-Tiering, the throughput, all metadata IOPS, a read cache of a stated size, and each tier, its monitoring and its requests, from the usage file. Backups, from the usage file | A read cache whose size follows the throughput |
| `aws_fsx_backup` | What the backup holds, from the usage file, at the price of its file system's kind and zones. | The backup of a file system the plan does not hold, unless it names an ONTAP volume |
| `aws_efs_replication_configuration` | The storage of a replica that the replication creates, and the data it sends to another Region, both from the usage file. | Data a replication within the Region sends to another zone. The reads and writes it makes with elastic throughput. The provisioned throughput of a new replica |
| `aws_api_gateway_rest_api` | The calls, at the four tiers of quantity, and the data a public API sends out to the internet, from the usage file | The endpoints of a private API, which its `aws_vpc_endpoint` prices |
| `aws_api_gateway_stage` | The hours of its cache, by size | The traces it records with AWS X-Ray |
| `aws_lb_trust_store` | Its hours for each load balancer that uses it. Each listener of the plan that names it counts as a load balancer of its own, unless the usage file states how many there are | Nothing. |
| `aws_apigatewayv2_api` | The calls of an HTTP API, or the messages and connection minutes of a WebSocket API, and the data sent out to the internet, from the usage file | |
| `aws_backup_vault` | The backups it keeps of EFS, S3 and DynamoDB, in warm and cold storage, and the EBS snapshots, from the usage file. | The backups of RDS, Aurora and FSx, which those services bill. Restores |
| `aws_backup_logically_air_gapped_vault` | The backups it keeps of EBS, RDS, Aurora, EFS, S3 and DynamoDB, at the prices of such a vault, from the usage file. | Restores |
| `aws_backup_plan` | Nothing, as the vault pays for the backups. | Copies to another Region |
| `aws_backup_framework`, `aws_backup_restore_testing_plan` | The evaluations of a framework and the backups a plan tests, from the usage file. | What AWS Config records for a framework. The data a test restores and the resources it makes |
| `aws_sfn_state_machine` | A standard workflow by its state transitions, an express one by its requests and by their duration in GB-seconds at its three tiers of quantity, from the usage file. | The traces of X-Ray. The 4,000 state transitions a month AWS gives each account free are not taken off |
| `aws_networkfirewall_firewall` | The hours of each endpoint, and those of Advanced Inspection when the policy names a TLS inspection configuration. Data processed, and the part that active threat defense inspects, from the usage file. | The attachment to a transit gateway. The NAT gateways AWS gives free beside a firewall are priced at their list price |
| `aws_networkfirewall_vpc_endpoint_association` | The hours of a secondary endpoint. | Its data, which counts with the firewall's |
| `aws_wafv2_web_acl`, `aws_wafv2_web_acl_rule`, `aws_wafv2_web_acl_rule_group_association` | Until January 31, 2027, the web ACL and each rule by the month, the monthly fee of Bot Control, Account Takeover Prevention and Anti-DDoS, and requests, from the usage file. A web ACL for CloudFront pays CloudFront's prices. | Everything from February 1, 2027, when AWS changes what it charges for. Marketplace rule groups, the monthly fee of Account Creation Fraud Prevention, and bodies past the default inspection limit |
| `aws_wafv2_rule_group` | Until January 31, 2027, its rules by the month in each web ACL of the plan that has it. | Everything from February 1, 2027 |
| `aws_route53_zone` | The hosted zone by the month, at the price of an account's first 25, and the lower one from the plan's 26th zone or namespace on. Queries, and those routed by latency and by geolocation, from the usage file, at their two tiers of quantity. Queries to a private zone cost nothing | Accelerated recovery. Records past 10,000 in a zone |
| `aws_route53_health_check` | The check by the month, at the price of an endpoint on AWS or of any other, and each optional feature it has: HTTPS, a text to look for, a check every 10 seconds and the measuring of latency. An endpoint counts as on AWS when it is an address, an instance or a distribution of the plan, or when the usage file does not say otherwise. The check of a load balancer of the plan costs nothing. AWS's 50 free checks are named and not taken off | A check of a routing control |
| `aws_globalaccelerator_accelerator`, `aws_globalaccelerator_custom_routing_accelerator` | The accelerator by the hour, turned on or off, and its public IPv4 addresses, less those the customer brings. The premium on the data that passes through it, from the usage file, by where the endpoints and the clients are. | The data the endpoints send out, which AWS also bills and which belongs on the resource that sends it |
| `aws_cloudfront_distribution` | What the usage file states: data sent to viewers at its seven tiers of quantity, HTTPS and HTTP requests and data sent to the origins, at the prices of where most viewers are, and invalidations. The monthly price of a certificate on addresses of its own, when `ssl_support_method` is `vip` | Lambda@Edge. Origin Shield. A flat-rate plan, which has a price of its own |
| `aws_cloudfront_function` | The times the function runs and its reads from a key value store, from the usage file. AWS's free 2 million of each a month are named and not taken off | The calls the function's code makes over the network |
| `aws_vpc_endpoint` | An interface endpoint's hours in each Availability Zone of its subnets, and the data it processes at its three tiers of quantity, from the usage file. A Gateway Load Balancer endpoint's hours and data. A gateway endpoint, which is what an endpoint with no `vpc_endpoint_type` is, costs nothing, as AWS states | An endpoint for a resource or a service network, and a tunnel endpoint. The data transferred between Regions when the endpoint names a `service_region` |
| `aws_vpn_connection` | Its hours, at the price of its bandwidth or of a connection of a VPN concentrator, and those of its two public IPv4 addresses. The hours of its attachment to a transit gateway. The data it sends to the transit gateway and out to the other end, from the usage file. The hours of the two accelerators of an accelerated connection, and the premium on its data, from the usage file. | The public IPv4 addresses of those accelerators |
| `aws_vpn_concentrator` | Its hours, and those of its attachment to the transit gateway. The data it sends there, from the usage file. | Its connections, priced on their own resources |
| `aws_ec2_client_vpn_endpoint`, `aws_ec2_client_vpn_network_association` | The hours of each association with a subnet, or with an Availability Zone when the endpoint is attached to a transit gateway. The hours clients are connected, from the usage file. | The public IPv4 addresses of an association in a VPC with an internet gateway. The data clients send through a transit gateway |
| `aws_ec2_transit_gateway` | Nothing, as a transit gateway is billed through its attachments | Its attachments, priced on their own resources |
| `aws_ec2_transit_gateway_vpc_attachment` | The attachment's hours, once whatever its subnets. The data the VPC sends to the transit gateway, from the usage file | Nothing |
| `aws_ec2_transit_gateway_peering_attachment` | This end's hours | The hours of the other end, billed to its owner. Data transfer between the Regions |
| `aws_ec2_transit_gateway_connect` | The attachment's hours. Its data is billed on the attachment that carries it | Nothing |
| `aws_vpclattice_service` | The hours of the service. The data that passes through it, and the requests or TLS connections past the free ones, from the usage file | The 300,000 requests of each hour that are free, which AWS does not bill |
| `aws_networkmanager_core_network` | The hours of each edge that its base policy names, at the price of the edge's Region | The edges of a policy that `aws_networkmanager_core_network_policy_attachment` puts in force, which are priced on it. The edges of a policy that the plan does not hold |
| `aws_networkmanager_core_network_policy_attachment` | The hours of each edge that the policy names, at the price of the edge's Region | Nothing |
| `aws_networkmanager_vpc_attachment`, `aws_networkmanager_site_to_site_vpn_attachment` | The hours of the attachment, in the Region of the VPC or the VPN connection. The data it sends into the core network, from the usage file | Nothing |
| `aws_cloudwatch_metric_alarm` | An alarm for each metric it reads, at the high-resolution price when it checks more often than once a minute, and two more for an anomaly band. An alarm on a Metrics Insights query, by the metrics the usage file says the query reads. An alarm on a PromQL query, once | An alarm whose expression does not say which metrics it reads. The samples a PromQL query scans |
| `aws_cloudwatch_composite_alarm` | The alarm, once | Nothing |
| `aws_cloudwatch_contributor_insight_rule` | The rule by the month, and the log events that match it, from the usage file. A rule that is off costs nothing | The rule and the 1 million events a month that AWS gives each account free are not taken off |
| `aws_cloudwatch_log_group` | The data the group takes in and the data it keeps, in the Standard or the Infrequent Access class, from the usage file | Queries. The logs AWS services write, which have prices of their own. The Delivery class |

Azure resources are priced from the Retail Prices API's names, which a mapping matches exactly, in the region of the resource's `location`: `West Europe` is `westeurope`. A part of a mapping can state a location of its own, in place of the mapping's: the SQL Server licence of a database is priced under `Global`, where Azure states it.

| Resource | Parts priced | Named and not priced |
| -------- | ------------ | -------------------- |
| `azurerm_linux_virtual_machine`, `azurerm_windows_virtual_machine` | Hours by size, at the Windows price for a Windows VM. With `license_type` `Windows_Server`, Azure Hybrid Benefit, or `Windows_Client`, a Windows 11 licence the customer brings, at the size's Linux price, as Microsoft then bills only the compute. The OS disk, as a managed disk of its type and size. One that states no size has the image's: 30 GiB for an image of Canonical's and 127 GiB for one of Windows Server, which Microsoft calls the usual sizes, at `defaulted_attribute`. A disk of another image, or of a Windows image for small disks, is left out and named. The OS disk's transactions on Standard SSD or HDD, from the usage file. For a VM that can take Ultra Disks and that no disk attachment of the plan refers to, the reservation charge for each of its vCPUs by the hour, as Microsoft bills it while no Ultra Disk is attached. The vCPUs are read from the size's name, so `Standard_E8-2s_v5`, a size with its vCPUs constrained to 2, pays for 2. Red Hat's licence, by the hour for the VM's vCPUs, when the image is a plain one of `RedHat`'s offer `RHEL` or `license_type` is `RHEL_BASE`. The price list states no region for it. The licence of SQL Server Web, Standard or Enterprise, by the hour for the VM's vCPUs, when the image is one of `MicrosoftSQLServer`'s and its offer and SKU name the system and the edition. On Red Hat and SUSE that price holds the system's licence too. An `azurerm_mssql_virtual_machine` of the plan that states Azure Hybrid Benefit or a replica for disaster recovery takes it away. The data the VM sends to the internet and to another region, from the usage file | The hours of a VM on a dedicated host, as Azure charges its `azurerm_dedicated_host`, and the Windows licence of one. An ephemeral OS disk. The OS disk of a VM that starts from a managed disk, as `os_managed_disk_id` names it: it is priced on its `azurerm_managed_disk`. The charge for each vCPU of a VM that can take Ultra Disks when a disk attachment of the plan refers to it, as the attached disk may be an Ultra Disk, which ends the charge. The software or support charge of any other Linux image from a marketplace plan, a custom image, or a publisher other than Canonical, Red Hat's images for SAP and with high availability among them, unless `license_type` is `RHEL_BYOS` or `SLES_BYOS`: Microsoft states only Ubuntu as carrying no such charge. Red Hat's licence on a size whose name does not state its vCPUs, such as `Standard_G2`. The licence of SQL Server when the image's names do not tell the edition or the system. Data to another zone, data over a virtual network peering, and data an address with the routing preference Internet sends |
| `azurerm_virtual_machine` | As above, Windows when the OS disk states `Windows` or the VM sets `os_profile_windows_config` | As above. `license_type` is for Windows alone on this type. An unmanaged OS disk, which is a blob in a storage account. Disks in `storage_data_disk` |
| `azurerm_dedicated_host` | The host by the hour from the time it is made, at its `sku_name`, whatever runs on it | A SKU the price list does not have, as `DSv3-Type1`. |
| `azurerm_managed_disk` | Premium SSD, Standard SSD and Standard HDD by the size their capacity rounds up to, as Microsoft bills them, or by the `tier` set: 100 GiB on Standard SSD is an E10, of 128 GiB. Transactions of Standard SSD and HDD, from the usage file. The monthly fee for on-demand bursting of a Premium SSD over 512 GiB. Premium SSD v2 capacity, and the IOPS above 3,000 and throughput above 125 MB/s the plan sets, each from the price tier Azure states above the free baseline. A disk whose IOPS or throughput the plan leaves to Azure gets the free baseline, and its capacity line says so, at `defaulted_attribute`. Ultra Disk capacity, IOPS and throughput. A shared Ultra Disk or Premium SSD v2 pays the IOPS and throughput of the machines that only read as well, and nothing for a further mount | Further mounts of a shared Premium SSD or Standard SSD. Burst transactions. The IOPS and throughput of an Ultra Disk that the plan leaves to Azure |
| `azurerm_snapshot` | The space it takes, from the usage file, at the price of standard storage | None. |
| `azurerm_image` | The space the image takes, from the usage file, at the price of a snapshot, zone-redundant when `zone_resilient` is set | None. |
| `azurerm_shared_image_version` | Each replica in each `target_region`, at that region's price of a snapshot, by the `image_gb` of the usage file. The gallery and the image definition cost nothing | Replicas on premium storage and shallow ones, whose price Azure's pages do not state. The first copy of the data to each other region. |
| `azurerm_backup_protected_vm` | The fee of a protected virtual machine, one for each 500 GB its disks use and half of one up to 50 GB, the backups the vault keeps, at the redundancy of the vault, and the snapshots kept for a quick restore. All three from the usage file | The Archive tier. |
| `azurerm_backup_container_storage_account` | The fee of the storage account whose shares are backed up, by their size, and for those backed up into the vault their own fee and storage, from the usage file | The snapshots of the shares, which are charged with the share. |
| `azurerm_data_protection_backup_instance_blob_storage`, `azurerm_data_protection_backup_instance_data_lake_storage` | The fee of the storage account by the size of what is backed up, the writes to the vault and the backups it keeps, from the usage file. A backup of blobs that stays in the account has no fee | The versions and the change feed the account keeps for it. |
| `azurerm_data_protection_backup_instance_postgresql_flexible_server`, `azurerm_data_protection_backup_instance_cosmosdb_account` | The fee, one for each 250 GB of a PostgreSQL server or 500 GB of a Cosmos DB account, and the backups the vault keeps, from the usage file | What a restore costs. |
| `azurerm_data_protection_backup_instance_disk`, `azurerm_data_protection_backup_instance_kubernetes_cluster` | The snapshots, and for a cluster the fee of each namespace and the backups the vault keeps, from the usage file. The backup of a disk has no fee | What a restore costs. |
| `azurerm_site_recovery_replicated_vm` | The fee of the machine for a month. Its first 31 days are free, and the estimate says so. The disks that hold the copy, in the region of its target fabric: one for each `managed_disk` block, of its `target_replica_disk_type` and at the size of the disk it copies, which is read from the `azurerm_managed_disk` or the VM of the plan that the block names. Azure's pages read do not state the size of the copy, and the estimate says so | The disks of a machine whose blocks state two types, or name a disk outside the plan, as the plan does not tell which size goes with which type. The disks of a machine that the provider `azapi` or Pulumi's `azure-native` protects. The snapshots of the copy, the operations on its disks, the staging account and the data sent to the other region. |
| `azurerm_site_recovery_vmware_replicated_vm` | The fee of the machine for a month. Its first 31 days are free, and the estimate says so | The disks that hold the copy, whose size no plan states, their snapshots, and the data sent to Azure. |
| `azurerm_lb` | A Standard or Global load balancer's rules, counted from the `azurerm_lb_rule` and `azurerm_lb_outbound_rule` resources that refer to it: the first five at one hourly price, each further rule by the hour. One with no rule pays nothing, as Microsoft states. Data processed, from the usage file. A Gateway load balancer's hours, its data processed, and its chains by the hour: each frontend of a load balancer and each IP configuration of a network interface in the plan that names one of its frontends counts as one chain | The chains of a Gateway load balancer that nothing in the plan chains to, as they come from outside the plan. A Basic load balancer, which Microsoft retired on 30 September 2025: one made before then may still be in the state. Data transfer: what the load balancer sends to the internet is priced on the VMs, cluster or App Service plan behind it |
| `azurerm_application_gateway` | A v2 gateway, `Standard_v2`, `WAF_v2` or `Basic`: its fixed price for every hour, whatever its instances, and its capacity units by the hour. For a Standard or WAF gateway Azure bills the higher of the units used and the 10 it reserves for each instance of `capacity`, or of the autoscale minimum; a Basic gateway reserves none. The usage file gives the units used in an average hour as `capacity_units`; without it the reserved units are priced, at `defaulted_attribute` | The capacity units of a gateway that reserves none, with their price, until the usage file gives them. A v1 gateway, which Microsoft retired on 28 April 2026: one made before then may still be in the state. Data transfer: what the gateway sends to the internet is priced on the VMs, cluster or App Service plan behind it |
| `azurerm_application_load_balancer`, `azurerm_application_load_balancer_frontend`, `azurerm_application_load_balancer_subnet_association` | Application Gateway for Containers: the gateway, each frontend and each association by the hour, at the higher prices when a security policy belongs to the gateway. The capacity units, from the usage file | None. |
| `azurerm_service_plan` | Each instance's hours by size and operating system: Basic, Standard, Premium v2, v3 and v4 and Isolated v2, `worker_count` of them, 1 when the plan states none, and 2 at least with zone balancing. An Elastic Premium or Workflow Standard plan by its instances' vCPUs and memory. A plan that an autoscale setting or Azure scales takes the usage file's `instances`, else the setting's minimum or the count it states. A Free plan at zero. A Consumption or Flex Consumption plan has no fixed charge: its executions and their GB-seconds, from the usage file. The data its apps send to the internet and to another region, from the usage file | A Shared plan, charged for each app. The free executions of a month, which are the subscription's. A plan for Windows containers. An App Service Environment on dedicated hosts. Data to another zone, data over a virtual network peering, and data an address with the routing preference Internet sends |
| `azurerm_app_service_environment_v3` | An environment that no `azurerm_service_plan` of the plan runs in, as one Windows I1v2 instance, which is what Azure charges for an empty one. The dedicated hosts of `dedicated_host_count`. The region is its resource group's when the plan does not state it | The rate Azure adds for each vCore of the instances on dedicated hosts. |
| `azurerm_app_service_certificate_binding`, `azurerm_app_service_custom_hostname_binding`, `azurerm_app_service_slot_custom_hostname_binding` | A binding whose `ssl_state` is `IpBasedEnabled`, for the month. A binding by name is free | The one IP SSL connection that a Standard or Premium plan has free. |
| `azurerm_function_app_flex_consumption` | The memory of its `always_ready` instances for every second of the month, by `instance_memory_in_mb`. The executions they serve and the GB-seconds those run, from the usage file | What it runs on demand, which its plan's usage states |
| `azurerm_public_ip` | A Standard or Global IPv4 address by the hour, and a Basic static one | A Basic dynamic address, with its price, as it is held only while the resource it serves runs. An IPv6 address is free, and an address of a prefix is part of its prefix's figure |
| `azurerm_public_ip_prefix` | Every address the prefix holds by the hour, used or not, at the Standard or Global price. An IPv6 prefix and one cut from a range the customer brought to Azure are free | |
| `azurerm_nat_gateway` | Hours, whatever the gateway is attached to. A StandardV2 gateway at the Standard prices, as Microsoft prices the two alike. Data processed, from the usage file | Data transfer: what the gateway sends to the internet is priced on the VMs, cluster or App Service plan behind it |
| `azurerm_private_endpoint` | Its hours. The data read and written through it, from the usage file, at the price of each volume tier, which starts at 0, 1 PB and 5 PB | Data transfer between zones or regions, which Azure charges beside it |
| `azurerm_dns_zone`, `azurerm_private_dns_zone` | The zone for the month, at the price of a subscription's first 25, and the lower one from the plan's 26th zone of the type on. Its queries, from the usage file, a public zone's past 1 billion at their own price. Azure states DNS prices for groups of regions, and a zone names no region: the prices are those of `Zone 1`, which holds Europe and North America | The zones the subscription has beside the plan's, which count towards the 25 |
| `azurerm_traffic_manager_profile` | The queries it answers, from the usage file, those past 1 billion at their own price, and the data points of Traffic View, one for each query, when it is on | Its endpoints, which the estimate prices on the endpoint. |
| `azurerm_traffic_manager_azure_endpoint`, `azurerm_traffic_manager_external_endpoint` | The health checks of a month, and what checks every 10 seconds and HTTPS checks add. An external endpoint whose `target` is an address of an Azure service takes the rate of an Azure endpoint. One that is disabled, or whose profile is, costs nothing | The lower rate of a `target` that runs in Azure under a name of its own. |
| `azurerm_traffic_manager_nested_endpoint` | The endpoint for the month | None. |
| `azurerm_kubernetes_cluster` | The Standard tier's hours, or the Premium tier's, whose one price holds the SLA and Long Term Support. The default node pool's VMs by size at the Linux price: `node_count` of them, or for a pool that scales, the `nodes` the usage file gives, else `min_count` at `defaulted_attribute`. Each node's managed OS disk, as a Premium SSD of the tier its `os_disk_size_gb` rounds up to, or of the size AKS gives the node size's vCPUs (128 GiB, a P10, for 1 to 7) at `defaulted_attribute`. With outbound type `loadBalancer`, the default, the public IPs AKS creates for egress by the hour: the `egress_public_ips` the usage file gives, else the count the plan sets, else one, at `defaulted_attribute`, and none when the plan hands the cluster addresses or a prefix. The public IP of each node, where the pool gives its nodes one and not from a prefix. That load balancer's first five rules, at their one hourly price, as its outbound rule is always there. Its rules past five and the data it processes, from the usage file. The data its node pools send to the internet and to another region, from the usage file. | The hours of a node on a dedicated host, as Azure charges its `azurerm_dedicated_host`. The nodes AKS adds by itself with node auto-provisioning. The NAT gateway of outbound type `managedNATGateway`, with its addresses, the application gateway the ingress add-on makes, and Advanced Container Networking Services. The load balancers of the cluster's Kubernetes services when its egress goes another way, as the plan does not hold the services. An ephemeral OS disk, kept on the node's own storage. A managed OS disk of a size whose name does not show it can use Premium SSD. Data to another zone, data over a virtual network peering, and data an address with the routing preference Internet sends |
| `azurerm_kubernetes_cluster_node_pool` | Its VMs by size, Linux or Windows by `os_type`, at the Linux price for Windows nodes too when the cluster's `windows_profile` states Azure Hybrid Benefit, counted as the default pool's are, in its cluster's region. Each node's managed OS disk and public IP, as the cluster's are | The hours of a node on a dedicated host, as Azure charges its `azurerm_dedicated_host`, and the Windows licence of one. OS disks, as the cluster's are |
| `azurerm_kubernetes_automatic_cluster` | The hours of the hosted control plane. The hours of the NAT gateway that AKS makes, and the data through it, from the usage file. A cluster in a subnet of your own has none | The nodes, whose sizes AKS chooses, and its charge for each. The addresses of its NAT gateway. What a cluster in your own subnet sends through |
| `azurerm_mssql_server_security_alert_policy`, `azurerm_mssql_managed_instance_security_alert_policy`, `azurerm_synapse_workspace_security_alert_policy` | Microsoft Defender for SQL on the server, the instance or the workspace, by the hour, when the policy turns it on | A subscription that protects all of its servers pays for this one already, and the plan does not say so |
| `azurerm_security_center_storage_defender` | Microsoft Defender for Storage on the account, by the hour. The transactions of a month past 73 million, and the data that malware scanning reads, from the usage file | A subscription that protects all of its accounts pays for this one already, and the plan does not say so |
| `azurerm_postgresql_flexible_server` | Compute by `sku_name`. The price list states a server's price for a Burstable, Ddsv5, Dadsv5 or Edsv5 size, and the price of a vCore for the other series, where a server pays its size's vCores times that price, as Microsoft's pricing calculator states it. Storage by size. With high availability, the standby's compute and storage again, as Microsoft bills both the primary and the standby. Backup storage, from the usage file, and with geo-redundant backup its copy at the same price, as Microsoft prices it at twice the locally redundant price. Extended support for each vCore of the primary, for the hours of the month after Microsoft starts to charge for the version. Microsoft's price list also holds a free meter and its pages do not say who gets it, so a note says some servers may pay nothing. | Extended support when the plan does not state the version, and that of the standby. A version in the third year of extended support, which Microsoft charges at twice the price: the price the list states is used, and the line says so. A version whose extended support has ended. A Burstable size of version 2. A confidential computing size, of a DC or EC series, whose price in Microsoft's pricing calculator equals neither the price list's per-size nor its per-vCore price. Premium SSD v2 storage. A storage tier set above its size's. The nodes of an elastic cluster past the first |
| `azurerm_mysql_flexible_server` | Burstable compute by `sku_name`. General Purpose and Business Critical compute as the size's vCores times its series' price per vCore, twice with high availability, as Microsoft's pricing calculator states it. Storage by size, twice with high availability, as Microsoft bills both the primary and the standby; Burstable sizes cannot have high availability. The 72 IOPS a month Azure reserves on a high-availability server with configured IOPS. The IO requests of autoscale IOPS, from the usage file. Backup storage, from the usage file, and with geo-redundant backup its copy at the same price. Extended support for each vCore, on both nodes with high availability, for the hours of the month after Microsoft starts to charge for the version, with the same note on the free meter. | Extended support when the plan does not state the version. A version in the third year of extended support, which Microsoft charges at twice the price: the price the list states is used, and the line says so. A version whose extended support has ended. A General Purpose or Business Critical series the price list prices by size only, or not at all per vCore. A Memory Optimized Edsv5 size, whose price in Microsoft's pricing calculator equals neither the price list's per-size nor its per-vCore price. IOPS provisioned above what a server includes. The reserved IOPS of a high-availability server with autoscale IOPS, which Microsoft's pages do not price |
| `azurerm_linux_virtual_machine_scale_set`, `azurerm_windows_virtual_machine_scale_set`, `azurerm_orchestrated_virtual_machine_scale_set` | Each VM's hours, Red Hat or SQL Server licence, OS disk, OS disk transactions and first four data disks, as a VM's, times `instances`. When an `azurerm_monitor_autoscale_setting` of the plan targets the scale set, the VMs the usage file gives as `instances`, else the minimum of the setting's first profile at `defaulted_attribute`. When the plan cannot tell whether a setting targets it, the scale set's own count at `defaulted_attribute`, with the reason. The Ultra Disk reservation for each vCPU of each VM, when the scale set can take Ultra Disks and none of the data disks read is one. On an orchestrated scale set, each VM's public IP, when the first IP configuration of the first network interface states `sku_name` `Standard_Regional` or `Standard_Global` for IPv4. The data its VMs send to the internet and to another region, from the usage file | The hours of a VM on a dedicated host, as Azure charges its `azurerm_dedicated_host`, and the Windows licence of one. An orchestrated scale set with a mix of sizes, or a mix of Spot and regular VMs, which the plan does not say how Azure splits. Data disks past the fourth. The IOPS and throughput of Premium SSD v2 and Ultra data disks. An ephemeral OS disk, on any of the three types. Each VM's public IP on a Linux or Windows scale set, which does not state the IP's SKU, and on an orchestrated scale set a Basic or IPv6 public IP or one with no SKU stated. A public IP of any IP configuration but the first of the first network interface. The image's software charge, as for a VM. Data to another zone, data over a virtual network peering, and data an address with the routing preference Internet sends |
| `azurerm_virtual_machine_scale_set` | The older type: each VM's hours and data disks, times `sku.capacity` or, with an autoscale setting, its minimum. The licence of Red Hat and of SQL Server in an image, as for a VM. Data sent to the internet and to another region, from the usage file | The OS disks, whose size the plan does not state. Low priority VMs. Public IPs. The software charge of another image. |
| `azurerm_batch_pool` | The dedicated nodes of `fixed_scale` for every hour of the month, or the `node_hours` of the usage file, Windows by `node_agent_sku_id` and without its charge when `license_type` is set | Spot nodes, disks, public IPs and load balancer. |
| `azurerm_mssql_database` | A vCore database's compute, from the price of its own size: `GP_Gen5_4` is priced from the General Purpose 4 vCore price, not from a price per vCore. That price is the hardware alone. A General Purpose or Business Critical database whose `license_type` is `LicenseIncluded` or not set also pays the SQL Server licence, a price for each vCore-hour that Azure states under the region `Global`. With `BasePrice`, Azure Hybrid Benefit, the customer's own licence covers the database and only the compute is priced. A standby replica, `secondary_type` `Standby`, pays no licence either. Hyperscale pays no licence: Microsoft dropped the Hyperscale licence fee in December 2023. Storage by `max_size_gb`, and 30% more of a General Purpose or Business Critical database for its log, as Microsoft bills it. A Hyperscale database's compute as its vCores for the primary and each `read_replica_count` replica, as Microsoft's Hyperscale page states that each replica's vCores are charged, and its storage from the usage file. A serverless database's vCore-hours from the usage file, or with auto-pause off its `min_capacity` for every hour of the month, at `defaulted_attribute`. A DTU database's days, by `month_days()`, and its storage past what its size includes. Point-in-time backup storage and long-term retention backups, from the usage file, the second only with a long-term retention policy. The region is its server's, read with `ref_attr`. What the zone redundancy of General Purpose adds, provisioned or serverless. | The licence with `BasePrice`, named as the customer's own. A database in an elastic pool, which the pool pays for. A `sku_name` not known until apply. Hardware other than standard-series (Gen5). Hyperscale backups. Hyperscale serverless |
| `azurerm_mssql_elasticpool` | vCore compute by size and, licence included, the SQL Server licence for each vCore-hour, as for a database. Storage by `max_size_gb` or `max_size_bytes` and 30% more for the log, as for a database, Hyperscale compute at one replica unless the pool states another number, with no licence, and the shared resource management of a Hyperscale pool. An eDTU pool's days by `month_days()`. What the zone redundancy of General Purpose adds. | As for a database: the licence with `BasePrice`. Hardware other than standard-series. Storage past what an eDTU pool's size includes |
| `azurerm_mssql_job_agent` | The elastic job agent by the hour, by its `sku` | The database that holds its jobs, which is priced as a resource of its own. |
| `azurerm_mssql_managed_instance` | Its vCores by the hour, on Gen5 and the premium series, the SQL Server licence of each vCore unless the instance brings its own or only stands by for another, its storage past the first 32 GB, the IOPS that the next generation of General Purpose pays for, and what the zone redundancy of General Purpose adds. Its backups past the size of the storage and its long-term backups, from the usage file | What the zone redundancy of Business Critical adds. The hours a schedule keeps the instance stopped are counted as running, and the estimate says so. |
| `azurerm_storage_account` | Blob capacity in the account's default access tier, from the usage file, at its redundancy. A Hot account's capacity in Azure's three tiers: the first 50 TB, the next 450 TB and the rest. Write, read, list and other operations, each from the usage file, by the 10,000. Data read from a Cool or Cold account, from the usage file. The hours SFTP is on, at the redundancy of the account. General Purpose v2, Data Lake Storage with a hierarchical namespace, legacy Blob Storage and Premium block blob accounts | A part whose tier and redundancy the price list states no price for, such as list operations on some, named with the reason. An account kind not priced, such as `Storage`, General Purpose v1. A `FileStorage` account, whose shares are priced. Early deletion. Geo-replication data transfer, billed under another service |
| `azurerm_storage_share` | A Premium share's provisioned capacity by `quota`. A Standard share's capacity, operations and data retrieval from the usage file, at its tier and its account's redundancy: Azure Files sells RA-GRS as GRS and RA-GZRS as GZRS, so a share of such an account is priced at GRS or GZRS. The account and its region are read with `ref_attr` | A share of a provisioned v2 account. Other operations of a transaction optimized share, as Azure states only protocol operations for it. A part whose tier and redundancy the price list states no price for. Geo-replication data transfer |
| `azurerm_storage_table` | From the usage file, the data the table holds and its operations of each kind, at the redundancy of its account, and by another price list when `table_encryption_key_type` of the account is `Account` | Writes to a table of a Standard RA-GZRS account, which the price list does not state. Data copied to the secondary region. |
| `azurerm_storage_queue` | From the usage file, the data the queue holds and its operations of both classes, at the redundancy of its account and by whether that is of the first or the second version | Class 1 operations of a GZRS or RA-GZRS account, which the price list does not state. Data copied to the secondary region. |
| `azurerm_storage_encryption_scope` | The scope for the month, by the access tier and the redundancy of its account | A scope in a Premium account, or in one whose access tier is Cold. |
| `azurerm_elastic_san` | Its base and its additional capacity for the month, on locally redundant or zone-redundant storage. Its volumes and volume groups are part of it | None. |
| `azurerm_netapp_pool` | Its whole size by the hour, at its `service_level` and `encryption_type`, whatever its volumes hold. The throughput of a Flexible pool past the first 128 MiB/s. The data of its cool tier, once the usage file states `cool_data_gib` | Data in and out of the cool tier. Backups, restores and replication to another region. |
| `azurerm_managed_lustre_file_system` | Its whole `storage_capacity_in_tb` by the hour, at its `sku_name` | The blobs it fills itself from, which are priced on their storage account. |
| `azurerm_storage_sync` | The registered servers past the first, from the usage file | The file share the servers sync with, which is priced as a resource of its own. |
| `azurerm_storage_blob_inventory_policy` | The objects it scans, from the usage file, by the access tier and the redundancy of its account | An account of a kind other than `StorageV2` and `BlockBlobStorage`. |
| `azurerm_container_registry` | The registry's days at its tier, and those of each replica in `georeplications`, at the price of its own region. Storage past the 10, 100 or 500 GB the tier includes, and the vCPU-seconds of registry tasks, from the usage file | What a replica keeps, as Microsoft does not say how much its price includes. The free task time of a month, which is Azure's to take off |
| `azurerm_container_connected_registry` | Each day of the month | The registry it is connected to, which is priced as a resource of its own. |
| `azurerm_container_app` | On the Consumption profile, `min_replicas` replicas at the idle rate for every second of the month, by the vCPUs and memory of the containers together. The seconds the replicas are active and the requests from outside the environment, from the usage file | An app on another workload profile, which its environment prices. Older revisions kept active, each with a minimum of its own. The free grant of a month, which is Azure's to take off |
| `azurerm_container_app_job` | On the Consumption profile, the vCPUs and memory of its replicas for the seconds they run, from the usage file | A job on another workload profile, which its environment prices |
| `azurerm_container_app_environment` | With a dedicated workload profile, the plan's management fee, and the vCPUs and memory of `minimum_count` instances of each D or E size for every hour of the month. The hours of instances beyond the minimum, from the usage file, when the environment has one dedicated profile. The management fee of a private endpoint on it. An environment with none of these is free | GPUs. The instances beyond the minimum when several profiles are dedicated. Planned maintenance, which the provider has no setting for |
| `azurerm_container_group` | The vCPUs of its containers together, rounded up to a whole one, and their memory, rounded up to a tenth of a GB, for every second of the month. A group that does not restart always takes the seconds it runs from the usage file. The Windows licence of each vCPU. A Spot group and a confidential one have prices of their own | A group of the `Dedicated` SKU, for which Microsoft's price page has no price. |
| `azurerm_search_service` | Its search units by the hour, one for each partition of each replica, by its `sku`, and the queries the semantic ranker ranks past the free 1,000 a month, from the usage file. The Free tier costs nothing | Agentic retrieval, and the images and entities an indexer takes out of documents. |
| `azurerm_synapse_sql_pool` | The data warehouse units of `sku_name` by the hour, for the whole month unless the usage file's `running_hours` says how long the pool is not paused | The data it stores, its snapshots and their copy in another region. |
| `azurerm_synapse_spark_pool` | From the usage file's `node_hours`, the vCores of its nodes by `node_size`, on memory optimized or GPU nodes. A pool costs nothing until a job or a notebook starts its nodes | FPGA nodes. |
| `azurerm_synapse_workspace` | From the usage file, the data its serverless SQL pool reads, and what its pipelines run: activity runs, copies, pipeline and external activities, and data flows, in a managed virtual network when it has one | Pipeline operations. The self-hosted integration runtime. |
| `azurerm_kusto_cluster` | The VMs of its instances by the hour, by the `name` and `capacity` of its `sku` or at the minimum of its autoscaling, and the markup of Azure Data Explorer on each of their vCores, which a `Dev` cluster does not pay. The whole month unless the usage file's `running_hours` says otherwise | The VMs of the data management cluster, storage and network. The Premium SSD disks of the sizes that have them. |
| `azurerm_databricks_workspace` | From the usage file, the DBUs of each kind of compute: all-purpose, jobs, the three kinds of SQL warehouse, and serverless jobs and notebooks, at the Premium or the Standard price. A trial costs nothing | The VMs, disks and addresses of its clusters. The NAT gateway of the network Azure makes for it. Pipelines, model serving and training, databases, gateways, and the 10% that enhanced security adds. |
| `azurerm_powerbi_embedded` | Its node by the hour, for the whole month unless the usage file's `running_hours` says how long it is not paused | None. |
| `azurerm_fabric_capacity` | Its capacity units by the hour, for the whole month unless the usage file's `running_hours` says how long it is not paused | The data kept in OneLake. |
| `azurerm_analysis_services_server` | The server by the hour, for the whole month unless the usage file's `running_hours` says how long it is not paused | Query replicas. |
| `azurerm_hdinsight_hadoop_cluster`, `azurerm_hdinsight_spark_cluster`, `azurerm_hdinsight_hbase_cluster`, `azurerm_hdinsight_interactive_query_cluster`, `azurerm_hdinsight_kafka_cluster` | Its two head nodes, its workers, its three ZooKeeper nodes, but for a Hadoop cluster its edge nodes instead, for every hour of the month. ZooKeeper nodes of size A1 cost nothing in a Spark cluster. A cluster that scales by itself is priced at its fewest workers, unless the usage file states `worker_nodes`. The disks of a Kafka cluster's workers | Nodes of a size Azure's prices do not name, such as DSv2. The ZooKeeper nodes of a Hadoop cluster, which Azure's page on prices does not bill. The Enterprise Security Package. The operations of the disks and the management nodes of a Kafka cluster. |
| `azurerm_stream_analytics_job` | Its streaming units by the hour, at the one price of `Standard` or the three steps of `StandardV2`, whose `streaming_units` of 3, 7 and 10 are a third, two thirds and one of what Azure charges. The whole month unless the usage file's `running_hours` says otherwise. An Edge job by the devices the usage file states. A job in a cluster adds nothing to it | |
| `azurerm_stream_analytics_cluster` | Its `streaming_capacity` by the hour | |
| `azurerm_cognitive_deployment` | The units of provisioned throughput of an OpenAI model for every hour of the month, by whether they are regional, of a data zone or global. The tokens of the more common models, from the usage file: prompts, prompts read from the cache, and what the model writes | Models of other makers, images, speech and batches. Long prompts and writes to the cache of the models that charge more for them. |
| `azurerm_cognitive_account` | Nothing: the models of an `OpenAI` or an `AIServices` account are priced on their deployments. An account of a free tier costs nothing | The calls to an account of any other kind. |
| `azurerm_machine_learning_compute_instance` | Its VM by the hour, for the whole month unless the usage file's `running_hours` says otherwise | Its disk and load balancer. |
| `azurerm_machine_learning_compute_cluster` | The nodes it always keeps, `min_node_count`, for every hour of the month, or the `node_hours` of the usage file | Low priority nodes. Disks and load balancer. |
| `azurerm_api_management` | The hours of its units, by the tier and count in `sku_name`: a Premium or v2 instance's units past the first at their own price, and the units of each additional region in that region. With an autoscale setting, the units of the main region are the usage file's `units`, else the setting's minimum. The Consumption tier's operations, and a v2 tier's requests past what its price includes, from the usage file | Workspaces past the five the price includes. The million free operations a month, which are Azure's to take off |
| `azurerm_api_management_gateway` | One deployment of a self-hosted gateway for the hours of the month. Free when the instance is of the Developer tier | Further deployments of the same gateway |
| `azurerm_api_management_standalone_gateway` | The hours of a workspace gateway's units | Workspaces past the five the price includes |
| `azurerm_cosmosdb_account` | In each region, what the account stores, and its continuous backup when that is kept for 30 days. A serverless account's request units, a quarter more in a region with availability zones. All from the usage file | The analytical store. Periodic backups past the two that are free. The free tier's 1,000 RU/s and 25 GB, which are Azure's to take off. The data sent between the account's regions |
| `azurerm_cosmosdb_sql_database`, `azurerm_cosmosdb_sql_container`, `azurerm_cosmosdb_mongo_database`, `azurerm_cosmosdb_mongo_collection`, `azurerm_cosmosdb_gremlin_database`, `azurerm_cosmosdb_gremlin_graph`, `azurerm_cosmosdb_cassandra_keyspace`, `azurerm_cosmosdb_table` | The throughput stated on it, for every hour and in each region of its account: 1.25 times in a region with availability zones, and at the multi-region price when the account writes in several. Autoscale at a tenth of `max_throughput`, the least Azure charges, and what it scales to beyond that from the usage file, at 1.5 times the price in an account that writes in one region | Throughput no one states, on an account that is not serverless. A resource whose account is not in the plan |
| `azurerm_cosmosdb_sql_dedicated_gateway` | The hours of its instances in each region of the account | |
| `azurerm_logic_app_workflow` | From the usage file, the built-in actions it runs, at the price past the free ones, its standard and enterprise connector actions, and the run history it keeps | The free built-in actions of a subscription. The tokens of an agent loop's model |
| `azurerm_logic_app_standard` | From the usage file, the calls of its standard and enterprise managed connectors | Its `azurerm_service_plan` prices the instances it runs on |
| `azurerm_logic_app_integration_account` | A Basic or Standard account for the month | A Free account has no charge |
| `azurerm_servicebus_namespace` | The base charge of the Standard tier, once for the plan's Standard namespaces, on the first of them. The messaging units of a Premium one, which its `capacity` states for all its partitions. With an autoscale setting they are the usage file's `units`, else the setting's minimum. From the usage file, the operations and, on the Standard tier, the connections, by Azure's price steps. The 13 million operations and 1,000 connections the base charge includes cost nothing, once for the plan. | A base charge the subscription already pays. The data of geo-replication |
| `azurerm_eventhub_namespace` | Its throughput units, or processing units on the Premium tier. Capture, when one of the plan's event hubs in it has capture enabled. From the usage file, the events it takes in, and what a Premium namespace keeps past the storage its units include. | A namespace in a dedicated cluster, which the cluster prices. AMQP connections past the included ones, and events kept past 84 GB for each throughput unit. The data of geo-replication |
| `azurerm_eventgrid_namespace` | Its throughput units by the hour. Its MQTT and its event operations, from the usage file. Azure takes the first million of each off the bill of a subscription, which the estimate leaves in | None. |
| `azurerm_eventgrid_topic`, `azurerm_eventgrid_domain`, `azurerm_eventgrid_system_topic` | Their operations, from the usage file, the free 100,000 a month of a subscription left in | None. |
| `azurerm_eventgrid_event_subscription` | Its operations, from the usage file, when its `scope` is a storage account, a key vault, a container registry, an IoT hub or a resource group, for which Azure keeps a system topic of its own. Those of any other topic are priced on the topic | The operations on any other source. |
| `azurerm_relay_namespace` | The hours its WCF relays are open and their messages, from the usage file | None. |
| `azurerm_relay_hybrid_connection` | Its listeners by the hour and the data past the 5 GB each has in its price, from the usage file | None. |
| `azurerm_notification_hub_namespace` | The base charge of its tier and, with `zone_redundancy_enabled`, of availability zones. Its pushes, from the usage file, past the 10 million included | None. |
| `azurerm_bot_service_azure_bot`, `azurerm_bot_channels_registration`, `azurerm_bot_web_app` | The messages of premium channels, from the usage file. A bot of the tier F0 costs nothing | The app the bot runs on, which is priced as a resource of its own. |
| `azurerm_communication_service` | The emails it sends and their size, from the usage file | Calls, chat, text messages and phone numbers. |
| `azurerm_eventhub_cluster` | Its capacity units, and from the usage file what it keeps past the storage they include. | |
| `azurerm_redis_cache` | The cache's nodes by tier and size: one on Basic, two on Standard, two for each of `shard_count` shards on Premium. A Premium cache's replicas past the first of each shard, by `replicas_per_primary` | What its nodes send between availability zones, and to a linked cache in another region. |
| `azurerm_managed_redis` | Each of its nodes by the hour, by its size: two with high availability, which it has unless `high_availability_enabled` turns it off, and one without | None. |
| `azurerm_firewall` | Its hours by tier, at the prices of a firewall in a virtual network or in a virtual hub. The data it processes, from the usage file | The public addresses Azure gives a firewall in a virtual hub. |
| `azurerm_firewall_policy` | A policy that two or more of the plan's firewalls use, by the month, in one region. One that a single firewall uses has no charge | A shared policy's charge in further regions. |
| `azurerm_virtual_network_gateway` | A VPN gateway's hours by its SKU, the plan's connections past the ten it includes, and from the usage file the point-to-site connections past 128. An ExpressRoute gateway's hours by its SKU, or by the scale units of an `ErGwScale` one | The retired `Standard` and `HighPerformance` SKUs of a VPN gateway. What it sends out, which the VMs, cluster or App Service plan behind it price. |
| `azurerm_virtual_hub` | A hub of a Standard virtual WAN, by the hour, at its own price when a route map or a security partner is in it. Its routing infrastructure units past the two it starts with: `virtual_router_auto_scale_min_capacity`, unless the usage file states what it runs. The data its router passes between virtual networks, from the usage file. A hub of a Basic virtual WAN is free. A hub that states no `virtual_wan_id` is a route server, and priced as one | Data to another hub. The routing infrastructure units added to a route server. |
| `azurerm_vpn_gateway`, `azurerm_vpn_gateway_connection` | The scale units of a gateway in a hub, by the hour, and each branch connected to it, whatever the number of its links | A connection whose gateway is not in the plan. |
| `azurerm_point_to_site_vpn_gateway` | Its scale units, by the hour, and the users connected to it, from the usage file | |
| `azurerm_express_route_gateway`, `azurerm_express_route_connection` | The scale units of a gateway in a hub, by the hour, those past the fifth at their own price, and each circuit connected to it | A connection whose gateway is not in the plan. |
| `azurerm_express_route_circuit` | The fee of the circuit for the month, by its bandwidth, tier and plan, at the price of the zone Microsoft lists its peering location in. The data it takes out of Azure, for the metered plan, from the usage file. A Local or Standard circuit on a port of ExpressRoute Direct is part of the port's fee | What the connectivity provider charges, and Global Reach. |
| `azurerm_express_route_port` | The fee of the pair of ports for the month, once the usage file states the zone of its location | A pair whose zone is not stated. |
| `azurerm_bastion_host` | The host by the hour, by SKU, and each instance past the two in its price. The data it sends to those who connect, from the usage file. A Developer host is free | The free 5 GB a month of an account. |
| `azurerm_private_dns_resolver_inbound_endpoint`, `azurerm_private_dns_resolver_outbound_endpoint`, `azurerm_private_dns_resolver_dns_forwarding_ruleset` | Each for the month, at the price of the DNS zone Microsoft lists its region in, or of its continent's zone when the list does not name the region | |
| `azurerm_route_server` | The server by the hour | Routing infrastructure units and route maps, for which the provider has no setting. |
| `azurerm_network_ddos_protection_plan` | The plan, by the hour, and each public address it protects past the 100 it holds, once the usage file states how many | What a protected Application Gateway saves on its web application firewall. |
| `azurerm_static_web_app` | An app on the Standard plan, for the month, and the data it sends past the 100 GB a subscription has free, from the usage file. An app on the Free plan is free | |
| `azurerm_cdn_frontdoor_profile` | The fee of a Standard or Premium profile for the month. The requests of its clients and the data sent to them, from the usage file, in the price tiers of Zone 1, and the data sent to the origins. Endpoints, routes, rules, firewall policies and custom domains are part of the fee | The prices of the other seven zones. |
| `azurerm_app_configuration` | The store by the day, by tier, and each replica in its own region. The requests past those the tier holds each day, from the usage file. A Free store is free | Snapshots past the storage the tier holds. |
| `azurerm_signalr_service`, `azurerm_web_pubsub`, `azurerm_web_pubsub_socketio` | The units by the day, by tier, with the minimum of an autoscale setting when one scales the service. The messages past the units' free ones, from the usage file. A Free service is free | |
| `azurerm_data_factory`, `azurerm_data_factory_integration_runtime_azure`, `azurerm_data_factory_integration_runtime_self_hosted` | Charged by use alone, from the usage file: activity runs, copies, pipeline and external activities, and the vCores of data flows by compute type. A runtime in a managed virtual network has prices of its own | Operations that read, change and monitor a factory, and inactive pipelines. Azure picks the region of an `AutoResolve` runtime, and the factory's is taken. |
| `azurerm_data_factory_integration_runtime_azure_ssis` | Its nodes for the hours the usage file says it is started, by size, edition and licence | The database of the SSIS catalog. |
| `azurerm_automation_account` | Charged by use alone, from the usage file: the minutes of its jobs and the hours of its watchers past the free ones. A Free account is free | Nodes of State Configuration. |
| `azurerm_network_watcher_flow_log` | Charged by use alone, from the usage file: the logs collected past the 5 GB its subscription has free, and what traffic analytics processes, at the price of its interval | The logs kept in the storage account or the workspace, which are charged there. |
| `azurerm_network_connection_monitor` | Its tests for the month: each source with each destination and each test configuration of the test groups that are on | The first 10 tests of a month, which a subscription has free. |
| `azurerm_network_manager` | Charged by use alone, from the usage file: the virtual networks it manages and the addresses its pools manage, by the hour, and reachability analyses | The older price for each subscription, which a manager made before February 2025 can still have. |
| `azurerm_iothub` | The units of the hub for the month, by tier. A Free hub is free | |
| `azurerm_iothub_dps` | Charged by use alone, from the usage file: its operations | |
| `azurerm_iotcentral_application` | Charged by use alone, from the usage file: the devices past the two an application has free, by the hour at its `sku`, and the messages past those the plan has for each device | None. |
| `azurerm_digital_twins_instance` | Charged by use alone, from the usage file: its operations, its messages and its query units | None. |
| `azurerm_dashboard_grafana` | The units its size takes by the hour, two for an X1 and four for an X2, those of its zone redundancy, and the active users, from the usage file | Nothing. |
| `azurerm_virtual_network_peering`, `azurerm_virtual_hub_connection` | The data the network receives and sends, from the usage file, at the price of one region or of two, by where the plan puts both ends | An end that is not in the plan. |
| `azurerm_key_vault` | Charged by use alone, from the usage file: operations, the dearer operations with RSA 3072-bit, RSA 4096-bit and elliptic-curve keys, certificate renewals and key rotations | |
| `azurerm_key_vault_managed_hardware_security_module` | The pool by the hour, for the whole month | None. |
| `azurerm_key_vault_key` | A key kept in an HSM, by the month for each version in use: RSA 2048-bit keys at one price, the other sizes and curves at the four price tiers of their number. A software key has no charge of its own | Its operations, which its vault's usage states |
| `azurerm_active_directory_domain_service`, `azurerm_active_directory_domain_service_replica_set` | Each replica set by the hour, by the `sku` and the type of the domain | The public IP address and the load balancer that Azure makes for each replica set. |
| `azurerm_log_analytics_workspace` | A commitment tier's days, by `reservation_capacity_in_gb_per_day`. Data taken in on the pay-as-you-go tier, and data kept past the first 31 days, from the usage file | Data past a commitment. Tables on the Basic plan and long-term retention, which are priced on the table. Tables on the Auxiliary plan and search jobs. A workspace on an older pricing tier. The data of a workspace linked to a cluster is priced on the cluster |
| `azurerm_log_analytics_workspace_table`, `azurerm_log_analytics_workspace_table_custom_log`, `azurerm_log_analytics_workspace_table_microsoft` | Charged by use alone, from the usage file: the data a table on the Basic plan takes in and the data its queries scan, and what any table keeps in long-term retention | The data of a table on the Analytics plan, which is priced on its workspace. A table on the Auxiliary plan. Search jobs and restored data. |
| `azurerm_log_analytics_cluster` | Its commitment for each day of the month, by `size_gb` | Data past the commitment of a day. |
| `azurerm_log_analytics_data_export_rule` | The data it exports, from the usage file | None. |
| `azurerm_monitor_workspace` | Charged by use alone, from the usage file: the metric samples it takes in, those it processes and those its queries read. The samples a Prometheus rule group reads are among the last | |
| `azurerm_monitor_metric_alert` | The time series it watches, for the month, at the price past the 10 Azure charges nothing for: one for each metric of each resource it names, or the usage file's `time_series`. The dynamic threshold of each, when it uses one | The count of a rule on a resource group or a subscription, of one split by a dimension, and of one on the locations of a web test, which only the usage file can state. A disabled rule has no charge. |
| `azurerm_monitor_scheduled_query_rules_alert_v2`, `azurerm_monitor_scheduled_query_rules_alert` | The rule for the month, by how often its query runs, and the time series past its first, from the usage file | A rule whose query runs at another interval than 1, 5, 10 or 15 minutes. A disabled rule has no charge. |
| `azurerm_monitor_action_group` | From the usage file, the emails and the calls to web hooks it sends, at the prices past the free ones | SMS and voice messages, push notifications, ITSM events and secure web hooks. The free notifications of a month. |
| `azurerm_monitor_diagnostic_setting` | From the usage file, the logs it sends to a storage account, at the price of the account's region | Logs sent to an event hub or a partner. Logs sent to a workspace are charged with the workspace's data. |
| `azurerm_application_insights_standard_web_test` | Its runs in the month: one every `frequency` seconds from each of its `geo_locations` | A disabled test has no charge, and the provider creates a test disabled unless `enabled` is true. |
| `azurerm_application_insights_web_test` | A `multistep` test, for the month | A `ping` test and a disabled one have no charge, and the provider creates a test disabled unless `enabled` is true. |

A part in the right-hand column is named on standard error, in the table and in the rows' count of parts left out, only when the resource has it: an instance with no `ebs_block_device` names no such volumes. When the plan does not know until apply whether the resource has it, the part is named.

Azure's Spot VMs, scale sets and node pools are priced at the Spot price of their size, for every hour of the month. Their rows state `PricingCategory` `Dynamic` and the day the price was read, as Google's Spot VMs do. A VM whose `priority` is not known until apply is priced as a regular one, at `defaulted_attribute`.

An Azure public IP address with `ddos_protection_mode` `Enabled` and no plan of its own pays for DDoS IP Protection by the hour, beside the address.

A priced part whose condition waits for a value that only the apply tells has a line too. The line names the value, and the parts that one value decides on share it: `extended support and extended support year 3, are left out: engine_version decides, and is not known until apply`. A part that the resource cannot have, whatever the value turns out to be, has no line.

A mapping reads the plan through `attr()`, the usage file through `usage()`, and the resource's place through `location()` and `region()`. `region()` is the resource's region: the `region` AWS's provider states for each resource since its version 6, for Google the region of its `region`, `zone` or `location`, else the provider configuration's. When the configuration sets one of these to a value the plan does not know, the provider's region stands in at `defaulted_attribute`. A plan file holds neither a local value nor an environment variable. A provider block that reads its region from one has the region of what the plan read or made through it, while all of that names one region: a `data "aws_region"` or `data "google_client_config"`, an availability zone or an ARN. A block whose `for_each` gives each entry a region of its own is told none. A block inside a module reads the region its caller passes. A module that the plan ties to no provider block, as one two levels down whose caller asks for no AWS provider, has the one of the root and of the modules around it, when there is only one. `location("availability_zone")` is the zone the resource names. A resource whose zone is a Local Zone, such as `eu-central-1-ist-1a`, is priced in that zone. A part the zone's price list does not sell, such as gp3 IOPS in Istanbul, is left out and named. When the zone is not known until apply and the bundle holds a Local Zone of the region, the part is priced in the region at `defaulted_attribute`.

A NAT gateway and a load balancer name subnets, not a zone. `location_of_subnets("subnet_id")` finds each subnet: one the plan makes, one its prior state reads as `data "aws_subnet"`, one named by its id, and one passed to a module as an input. When every subnet is in one Local Zone, the resource is priced there; when every one is in a zone of the region, in the region. A NAT gateway on a subnet in Istanbul is left out and named, because Istanbul sells no NAT gateway: it is never priced in Frankfurt. A subnet the plan cannot place counts as a zone not known until apply.

A gateway load balancer is billed its hourly price once for each Availability Zone it is in, as AWS's pricing page counts it. `zones_of_subnets("subnets", "subnet_mapping[].subnet_id")` counts the zones of the subnets the plan places, two subnets in one zone counting once, and is 0 when the plan cannot place one. The mapping then reads `availability_zones` from the usage file, and leaves the hours out with their unit price when no one gives it.

An Auto Scaling group states how many instances run, and its launch template what each one is. The mapping reads the template with `ref_attr("launch_template[].id", "aws_launch_template", "instance_type")`. A group may also name its template by its name, or inside a mixed instances policy, so the mapping lists each of those paths with ` or ` between them, and the estimate follows the one the plan resolves. A template picked with `aws_launch_template.web[each.key].id` or `[count.index]` is read as the one with the group's own key. The plan says that the expression reads the key, and not what it makes of it, so the parts read this way are at `defaulted_attribute`, with a reason such as `launch_template[].id is read as aws_launch_template.web["api"], which has the same key`. One picked any other way, as with `each.value`, is read as [a module's only template](#a-plan-made-of-modules) or not at all. A group whose template is not in the plan is not priced: its instance type is not known, and none is assumed. The same holds for one on a [version that the plan does not state](#what-a-change-adds). The group's `vpc_zone_identifier` places it, so a group on subnets in Istanbul is priced there.

A resource can also name another by the word you gave it, as an Aurora instance does with `cluster_identifier = "orders"`. The plan then holds no reference between the two, and the estimate looks for the one resource of that name that uses the same provider configuration in the same Region. It does so for clusters of RDS, DocumentDB, Neptune, Redshift and MemoryDB, for RDS instances, proxies and subnet groups, ElastiCache replication groups, DynamoDB tables, Lambda functions, launch templates and configurations, SageMaker endpoint configurations and CloudWatch log delivery sources. Where the plan holds none of the name, or two, the other resource counts as one that is not in the plan. An Aurora, DocumentDB or Neptune instance is then priced as on Standard storage, and the estimate names it, because an instance costs more on I/O-Optimized.

An EKS cluster's extended support depends on the month as well as the plan. The mapping holds a table of the day each Kubernetes version's standard and extended support ends, copied from AWS's Kubernetes versions page with the day it was read. AWS bills extended support for each cluster hour from the start of the day standard support ends, in UTC, so `month_hours_from()` counts the hours of the month priced from that moment: a cluster on 1.34, whose standard support ends on 2 December 2026, pays 720 hours of extended support in December, and all 744 in January. In the month extended support ends, the hours after it are named and not priced, as AWS then upgrades the cluster. `at()` is the moment `--at` names. A weekly job of the repository fails when the newest version of the table leaves standard support within 10 months, as a newer one is then out.

An RDS instance names a subnet group, not a zone, unless it states `availability_zone`. `location_of_subnets_via("db_subnet_group_name", "aws_db_subnet_group", "subnet_ids")` follows the instance's reference to the subnet group in the plan and reads its subnets as `location_of_subnets` does. An instance whose subnet group is in Istanbul is priced from Istanbul's own price list. Istanbul sells Single-AZ instances only, and no Aurora, so a Multi-AZ instance or an Aurora cluster there is left out and named: it is never priced in Frankfurt.

An Aurora instance with no zone and no subnet group of its own is in its cluster's subnet group. `location_of_subnets_via("cluster_identifier", "aws_rds_cluster", "db_subnet_group_name", "aws_db_subnet_group", "subnet_ids")` follows each reference in turn, the instance's to its cluster and the cluster's to its subnet group, so an instance whose cluster is in Istanbul is left out and named with the cluster. `configured("db_subnet_group_name")` tells whether the configuration sets the attribute at all, known or not, so the mapping follows the instance's own subnet group when it names one.

A setting can leave the configuration and stay in the cloud. The provider computes the architectures of a Lambda function when the configuration states none, so taking `architectures = ["arm64"]` out of it leaves the function on Arm. The plan shows the value and no change. `stands("architectures")` is true when the configuration sets the attribute or the resource keeps the value it had, and the function is priced as Arm before the change and after it. A new function that states none has the default. So does one whose value the plan does not know while it shows nothing that the value waits for, as when a module hands on null for a setting that its caller left out of a map. Its parts are at `defaulted_attribute` with the reason, because a plan holds no local value and one can hide what the setting waits for. Where another attribute decides the value, the mapping names it too: `stands("processing_units", "num_nodes")` of a Spanner instance no longer holds once the change gives `num_nodes` another value, because the plan shows the old processing units until the apply.

Another resource can decide the setting. An Aurora cluster turns Performance Insights on for its instances, and an instance shows its old value until the apply. `ref_moves("cluster_identifier", "aws_rds_cluster", "performance_insights_enabled")` is true when the change gives the cluster another value, and an instance whose own configuration leaves the setting out then takes the cluster's.

What an Elastic IP address is attached to stays in its state too, whichever resource attached it. `unlinked("aws_eip_association", "allocation_id")` says that the change removes the association, so the address is idle after it. `named_in("aws_eip", "instance")` tells an instance that an address holds it, so its public address is counted once.

An Aurora instance's price depends on its cluster's storage. `ref_attr("cluster_identifier", "aws_rds_cluster", "storage_type", "aurora")` reads the `storage_type` of the cluster the instance refers to. When the plan does not tell which cluster that is, because the identifier is a literal or names more than one, or the cluster's `storage_type` is not known until apply, the default stands in and the part is at `defaulted_attribute`, with the reason. With no default, the part is not priced. It never guesses another cluster. `ref_state("cluster_identifier", "aws_rds_cluster", "engine_version")` says which of these holds: `unresolved` when the plan does not tell the cluster, `unknown` when the cluster's attribute is not known until apply, `unset` when the configuration does not set it, and `known`. An instance in a module called with `count` or `for_each` reads its cluster as unresolved, as the plan's configuration does not say which instance of the module each reference means, and takes the defaults.

Extended Support is billed for each vCPU and hour. `sku_attr("instance hours", "vCPU")` reads the vCPUs the instance hours' price states, from the price list, so a class AWS adds later needs no table. The mapping holds the days each major version's year 1 and year 3 pricing start and its Extended Support ends, from AWS's release calendars with the day they were read. A PostgreSQL 13 instance with 2 vCPUs pays 1,488 vCPU-hours in December 2026 at year 1 pricing; Multi-AZ doubles that. An instance enrolled with `engine_lifecycle_support` left unset pays it, as AWS enrols it by default. An `engine_version` that the configuration sets but the plan does not know until apply names Extended Support as left out, as the version decides whether it is paid and at which price. So does an Aurora instance whose cluster is not in the plan.

`attr("license_model", "license-included", "AWS states no default for SQL Server, so licence included is assumed")` gives a default with its reason, and the reason rides in the part's quality. AWS states no default licence model for SQL Server, so an instance that leaves `license_model` unset is priced licence included at `defaulted_attribute`, with that reason. Oracle is sold both ways, so an Oracle instance with no licence model is left out and named. `usual("os_disk[0].disk_size_gb", 30, "...")` is the same for a number whose default the provider calls usual and not certain: the default lowers the quality also where the plan shows that no value is set.

The price list writes some instance classes cut short in their usage types, as `InstanceUsage:db.m7i.12xl` for db.m7i.12xlarge. An RDS mapping picks the instance by its `Instance Type` and the start of its usage type, `where_starts`, so such a class is found.

An RDS read replica states `replicate_source_db`, and the plan does not know its engine until apply. The mapping `inherits` the engine, its version, the licence model and the storage size from the instance `replicate_source_db` refers to: a value the replica's plan does not know is read from its source, when the plan resolves the reference to one instance that knows it. A value read from the source is at `defaulted_attribute`, with a reason such as `engine taken from the resource replicate_source_db refers to`. A replica of an instance outside the plan keeps its values unknown, with the defaults and reasons they have.

`where_ending` and `where_not_ending` pick the price whose attribute ends, or does not end, with a text, as a Spot VM's `skuName` ends in ` Spot`. `where_without` picks the one that does not hold a text, as Google writes `(with free tier)` before the city or after it. When more or fewer than one price match, the part is not priced, and the reason says how many did. AWS lists some prices of us-east-1 twice, as `DataProcessing-Bytes` and `USE1-DataProcessing-Bytes`. Where both have one price and one unit, the first is read. Where they differ, the part is not priced, and the reason names both.

A Windows VM and a Linux VM of one size share Azure's `armSkuName`, and only the product name tells them apart. `vm_system`, `Linux` or `Windows`, picks the product. The names have several forms, such as `Virtual Machines Dsv5 Series Windows`, `DCasv7 Series Windows VM` and `Virtual Machines NCCadsv5 Srs Win`. Azure also sells some sizes to its older Cloud Services, under a product such as `Basv2 Series Cloud Services`, which is the price of no VM. One rule reads the names for every type that runs on a VM size.

A load balancer's rules are resources of their own that refer to it. `referred_by("azurerm_lb_rule", "loadbalancer_id")` counts the plan's rules that refer to the load balancer, on the side of the change being priced. When a rule refers to a load balancer in a way the plan does not resolve, such as through a variable, the count is not known and the rules are not priced. A path through a block, as `referred_by("azurerm_network_interface", "ip_configuration[].gateway_load_balancer_frontend_ip_configuration_id")`, counts each block that refers to it. A reference the plan resolves to a resource of another type, as an autoscale setting's `target_resource_id` names a scale set of either kind, refers to that resource and is not counted. `referred_by("azurerm_monitor_autoscale_setting", "target_resource_id", 0)` gives the default instead, at `defaulted_attribute` with the reason, when the plan cannot tell.

A resource made with `count` or `for_each` that names another by its own key, as a NAT gateway with `allocation_id = aws_eip.nat[count.index].id` does, counts for the copy with that key. `aws_eip.nat[0]` is then the address in use of `aws_nat_gateway.main[0]`. With three addresses and two gateways, `aws_eip.nat[2]` is idle. As with a launch template, the plan does not say what the expression makes of the key, so each copy's part is at `defaulted_attribute`, with a reason such as `allocation_id of aws_nat_gateway.main[0] is read as aws_eip.nat[0], which has the same key`. When one resource uses a key that no copy has, the count is not known.

`referrer_attr("azurerm_monitor_autoscale_setting", "target_resource_id", "profile[0].capacity[0].minimum", attr("instances"))` reads an attribute of the one resource that refers to this one, as a scale set reads its autoscale setting's minimum. With no such resource, more than one, or a value not known until apply, the default stands in at `defaulted_attribute`, with the reason.

`any_referrer("azurerm_eventhub", "namespace_id", "capture_description[0].enabled")` says whether one of the resources that refer to this one holds true at an attribute, as an event hub of a namespace that has its capture enabled. When none is known to and the plan does not tell of one, the part is not priced, with the reason.

A proxy is billed by the size of the databases behind it, and its target names a cluster, not the cluster's instances. `ref_referrers("db_cluster_identifier", "aws_rds_cluster", "aws_rds_cluster_instance", "cluster_identifier", "instance_class")` goes to the cluster the attribute refers to and answers the class of each instance that refers to it, an empty text for one that states none. When the plan does not tell one of them, the part is not priced, with the reason.

`month_days()` is the days of the month priced: 31 in December and 28 in February 2027. Azure prices a DTU database by the day.

A mapping counts in whole numbers, except that a quantity may multiply by a usage number with a fraction: at a `cross_zone_gb` of 1.5, `2 * usage("cross_zone_gb")` is 3. Two keys of a part turn the count into what the price is stated for. `times: "0.0009765625"` multiplies it by a decimal. `per: "60"` divides it and keeps the fraction, to six digits: 103 minutes at 7 DPUs are 12.016667 DPU-hours, as AWS bills a Glue job by the second.

Azure states some prices in quantity tiers: a Premium SSD v2 disk's IOPS are free from 0 and priced from 3,000. `tier_minimum: "3000"` picks the price whose tier starts there, and the quantity already leaves out what is free. A part whose price list states two tiers and whose mapping names none is not priced, and the reason names the tiers. `tiers` splits a quantity over them: S3 states one price for the first 51,200 GB a month and another past them, and `- {from: "51200", name: standard storage next 450 tb}` prices what is past 51,200 as a part of its own. The parts of a plan that pay one price fill its tiers together. `tiers_alone: true` gives each resource tiers of its own, as each S3 Storage Lens dashboard and each migration job of Google's has.

`ref_numbers("managed_disk", "azurerm_managed_disk", "disk_size_gb")` lists a number of each resource of a type that an attribute refers to, as the sizes of the disks that the blocks of a replica name. One that is not known until apply leaves the part unpriced.

`usage("nodes", attr("min_count"), "the pool scales, and is priced at min_count")` takes the usage file's value when one is given, at `assumed_usage`, and the mapping's default otherwise, at `defaulted_attribute` with the reason.

`each` prices a part once for every block of a list, as an instance's extra volumes. `each: {name: volume, blocks: 'attr("ebs_block_device").size()'}` counts the blocks, and the part's other expressions write `[each]` for the block's place, as `attr("ebs_block_device[each].volume_size")`. The parts are named `volume gp3 iops`, `volume 2 gp3 iops` and so on. A block with a value the plan does not know is named alone, and the others are priced. For a list that is not a path, such as the volumes of a machine image, `place("[each]")` is the block's place, from 0. `optional: true` in `each` is for blocks of something the plan may not hold: while their count waits for the apply, nothing is named.

A mapping states an expression that several of its parts read once, under `let`, and the parts read it by name. An Auto Scaling group's mapping states `instances: 'known("desired_capacity") ? attr("desired_capacity") : usage("instances", attr("min_size"), "...")'`, and each volume's quantity is `volume_size * instances`. A name can read other names, in any order. It is read only when a part comes to it, so a value the plan does not know lowers the quality of the parts that use it and of no other. A name that reads itself, a name no expression reads, and a name a `cel.bind` or a list macro would hide are refused when the mappings load.

`known("scaling")` says whether the plan knows an attribute, and `known_later("scaling[0].min_instance_count")` whether the configuration gives it a value that only the apply tells. The second is not true of an attribute the provider fills in. `ref_known_later("pool", "example_pool", "mode[0].kind")` says it of an attribute of the resource that `pool` refers to. The `when` of a part needs neither for a value to come: where an `attr()` default or a `known()` would leave the part out, the part gets its line. `quantities("template[0].containers[].resources[0].limits.memory", "512Mi", "Ki")` adds up what the containers of a block list ask for, in a map or an attribute, in the notation of Kubernetes: `512Mi` and `1G` of memory in KiB, `2` and `500m` of a vCPU in thousandths with `"m"`. A container that states no limit counts at the default. One whose limit is not known until apply leaves the part unpriced, with the reason.

`thousandths("min_capacity")` reads a number of the plan in thousandths, so the 0.5 vCores a serverless database can run at least is 500. `attr()` counts whole units and refuses a number with a fraction.

Each `attr()` and `usage()` has the kind the provider's schema or the usage key declares: text, a whole number, true or false, or a list. A mapping that uses one as another kind is refused when the mappings load, before any plan is read.

A resource type with no mapping is not priced: the command names it, and the comment counts it as unmatched. A part whose quantity no one gave is left out and named with its unit price, so you can weigh it. An Azure VM whose size the price list states at zero is left out and named as well, as Azure gives none away. None of these is ever priced at zero.

On AWS the list also holds AWS Organizations, IAM Identity Center, Resource Access Manager, AWS Budgets, scaling targets and schedules, EventBridge rules, Systems Manager documents and maintenance windows, CodeDeploy, AWS Batch queues and job definitions, Lake Formation permissions, and the databases and tables of the Glue Data Catalog.

On Azure and Google Cloud the list also holds budgets, autoscaling and patching schedules, data collection rules, the settings of storage accounts, the databases, parameters and firewall rules of PostgreSQL and MySQL servers, and saved Log Analytics searches on Azure; and who may use a resource, whatever the service, organization policies, tags, VPC Service Controls, network firewall policies, instance groups and autoscalers, fleets and the access rules of buckets on Google Cloud. A firewall policy rule that reads domain names, countries or lists of threats, inspects traffic or keeps logs has a charge and is named.

Version 6.75.0 of the AWS provider has 1,775 resource types. Costroid prices more than 255 of them, and knows that more than 750 others cost nothing by themselves or are billed as part of another resource. A type that is neither is named in the estimate as one without a mapping.

A resource type the provider charges nothing for is not counted as unmatched. Costroid lists such types with the provider's page that says so, in [`aws/free.yaml`](../internal/infra/mappings/aws/free.yaml), [`azure/free.yaml`](../internal/infra/mappings/azure/free.yaml) and [`google/free.yaml`](../internal/infra/mappings/google/free.yaml): IAM roles and policies, VPCs, subnets, route tables, internet gateways, security groups, public certificates and ECS task definitions on AWS; resource groups, role assignments, policies, virtual networks and their security groups on Azure; and enabled services, service accounts, IAM bindings and firewall rules on Google Cloud. The same files list the types billed as part of another resource, such as a load balancer's listeners, which count towards the price of the `aws_lb`, or web and function apps, whose `azurerm_service_plan` is what Azure charges. The command counts both by type, on one line each:

```text
costroid: 3 resources are free by the provider's own pages: 1 google_project_service, 2 google_service_account
costroid: 1 resource is billed as part of another: 1 google_storage_bucket_iam_member of google_storage_bucket
```

A resource that exists only in Terraform's state, or on the machine that runs it, costs nothing and is counted with the free ones: a `random_id`, `null_resource`, `time_sleep`, `tls_private_key`, `local_file` or `terraform_data`. So is the `modtm_telemetry` of Azure's verified modules, which reports the use of a module to Microsoft. [`logical.yaml`](../internal/infra/mappings/logical.yaml) lists their providers.

The objects of a Kubernetes cluster are no resources of a cloud. A namespace, a secret, a config map, a role or a service account of the `kubernetes` provider costs nothing, and [`kubernetes.yaml`](../internal/infra/mappings/kubernetes.yaml) lists them. A deployment, a claim on a volume, an ingress, a Helm release or a manifest is named with the reason it has no price here: it runs on nodes that the cluster pays for, or it makes a load balancer or a disk that the plan does not hold. [Say what a Kubernetes change asks for](#say-what-a-kubernetes-change-asks-for) reads the manifests themselves.

Version 5 of the `azurerm` provider has no `azurerm_app_service_plan`, `azurerm_app_service`, `azurerm_function_app` or `azurerm_static_site`, and version 4 has no `azurerm_sql_server`. A plan of an older version still makes them, so each is read as the type that took its place, at the same price and under its own name. An offer of a cheaper setting is not made for a setting that the old type writes in another way. The single servers of PostgreSQL, MySQL and MariaDB are retired and are named with that reason. [`old/types.yaml`](../internal/infra/mappings/azure/old/types.yaml) lists them.

Some of these types have a setting that turns a charge on, such as the `log_config` of a `google_compute_subnetwork`, whose flow logs Google bills by the gigabyte, the private authority of an `aws_acm_certificate`, or Container Insights on an `aws_ecs_cluster`. With the setting, the resource is named as not priced.

Some types are free until a setting asks for a charge, and are priced from then on. An `aws_ssm_parameter` is free in the standard tier and priced in the advanced one, an `aws_lambda_event_source_mapping` is free until it has a `provisioned_poller_config`, and an `aws_ecr_registry_scanning_configuration` until its `scan_type` is `ENHANCED`.

Other resources cost nothing until they are used. A Cloud Storage bucket has no monthly fee: you pay for what it stores and the operations on it. When the usage file states neither, the table shows a fixed monthly charge of zero marked `by use`, and one line names each part its use adds, with the usage key that states it and the unit price. Resources that say the same, as two buckets in one region do, share the line, and so do the parts left out for the same reason.

```text
costroid: 2 resources have no fixed monthly charge, and their use adds what the usage file states: storage (storage_gb, USD 0.0386 per GiB-Months), class a operations (class_a_operations, USD 0.000013 per Units), class b operations (class_b_operations, USD 0.00000102 per Units). The resources are google_storage_bucket.a and google_storage_bucket.b
```

### Azure resources of the azapi provider

Azure's `azapi` provider makes any Azure resource from its type and a `body`, as Azure's API takes them. Most of Microsoft's own Terraform modules use it. The estimate reads such a resource as the `azurerm` type that makes the same thing, so both cost the same and the table above says what is priced:

```hcl
resource "azapi_resource" "data" {
  type      = "Microsoft.Compute/disks@2024-03-02"
  name      = "data"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Premium_LRS"
    }
    properties = {
      diskSizeGB = 200
      creationData = {
        createOption = "Empty"
      }
    }
  }
}
```

This one is priced as an `azurerm_managed_disk`. The API version after the `@` makes no difference, nor does `body` as text, which version 1 of the provider takes. These Azure types are priced:

| Azure type | Priced as |
| ---------- | --------- |
| `Microsoft.AAD/domainServices` | `azurerm_active_directory_domain_service` |
| `Microsoft.AnalysisServices/servers` | `azurerm_analysis_services_server` |
| `Microsoft.ApiManagement/gateways` | `azurerm_api_management_standalone_gateway` |
| `Microsoft.ApiManagement/service` | `azurerm_api_management` |
| `Microsoft.ApiManagement/service/gateways` | `azurerm_api_management_gateway` |
| `Microsoft.App/containerApps` | `azurerm_container_app` |
| `Microsoft.App/jobs` | `azurerm_container_app_job` |
| `Microsoft.App/managedEnvironments` | `azurerm_container_app_environment` |
| `Microsoft.AppConfiguration/configurationStores` | `azurerm_app_configuration` |
| `Microsoft.Automation/automationAccounts` | `azurerm_automation_account` |
| `Microsoft.Batch/batchAccounts/pools` | `azurerm_batch_pool` |
| `Microsoft.BotService/botServices` | `azurerm_bot_service_azure_bot`, `azurerm_bot_channels_registration` or `azurerm_bot_web_app` |
| `Microsoft.Cache/redis` | `azurerm_redis_cache` |
| `Microsoft.Cache/redisEnterprise` | `azurerm_managed_redis` |
| `Microsoft.Cdn/profiles` | `azurerm_cdn_frontdoor_profile` |
| `Microsoft.CognitiveServices/accounts` | `azurerm_cognitive_account` |
| `Microsoft.CognitiveServices/accounts/deployments` | `azurerm_cognitive_deployment` |
| `Microsoft.Communication/communicationServices` | `azurerm_communication_service` |
| `Microsoft.Compute/disks` | `azurerm_managed_disk` |
| `Microsoft.Compute/galleries/images/versions` | `azurerm_shared_image_version` |
| `Microsoft.Compute/hostGroups/hosts` | `azurerm_dedicated_host` |
| `Microsoft.Compute/images` | `azurerm_image` |
| `Microsoft.Compute/snapshots` | `azurerm_snapshot` |
| `Microsoft.Compute/virtualMachines` | `azurerm_windows_virtual_machine` or `azurerm_linux_virtual_machine` |
| `Microsoft.Compute/virtualMachineScaleSets` | `azurerm_orchestrated_virtual_machine_scale_set`, `azurerm_windows_virtual_machine_scale_set` or `azurerm_linux_virtual_machine_scale_set` |
| `Microsoft.ContainerInstance/containerGroups` | `azurerm_container_group` |
| `Microsoft.ContainerRegistry/registries` | `azurerm_container_registry` |
| `Microsoft.ContainerRegistry/registries/connectedRegistries` | `azurerm_container_connected_registry` |
| `Microsoft.ContainerService/managedClusters` | `azurerm_kubernetes_automatic_cluster` or `azurerm_kubernetes_cluster` |
| `Microsoft.ContainerService/managedClusters/agentPools` | `azurerm_kubernetes_cluster_node_pool` |
| `Microsoft.Dashboard/grafana` | `azurerm_dashboard_grafana` |
| `Microsoft.Databricks/workspaces` | `azurerm_databricks_workspace` |
| `Microsoft.DataFactory/factories` | `azurerm_data_factory` |
| `Microsoft.DataFactory/factories/integrationRuntimes` | `azurerm_data_factory_integration_runtime_self_hosted`, `azurerm_data_factory_integration_runtime_azure_ssis` or `azurerm_data_factory_integration_runtime_azure` |
| `Microsoft.DataProtection/backupVaults/backupInstances` | `azurerm_data_protection_backup_instance_blob_storage`, `azurerm_data_protection_backup_instance_cosmosdb_account`, `azurerm_data_protection_backup_instance_data_lake_storage`, `azurerm_data_protection_backup_instance_disk`, `azurerm_data_protection_backup_instance_kubernetes_cluster` or `azurerm_data_protection_backup_instance_postgresql_flexible_server` |
| `Microsoft.DBforMySQL/flexibleServers` | `azurerm_mysql_flexible_server` |
| `Microsoft.DBforPostgreSQL/flexibleServers` | `azurerm_postgresql_flexible_server` |
| `Microsoft.Devices/IotHubs` | `azurerm_iothub` |
| `Microsoft.Devices/provisioningServices` | `azurerm_iothub_dps` |
| `Microsoft.DigitalTwins/digitalTwinsInstances` | `azurerm_digital_twins_instance` |
| `Microsoft.DocumentDB/databaseAccounts` | `azurerm_cosmosdb_account` |
| `Microsoft.DocumentDB/databaseAccounts/cassandraKeyspaces` | `azurerm_cosmosdb_cassandra_keyspace` |
| `Microsoft.DocumentDB/databaseAccounts/gremlinDatabases` | `azurerm_cosmosdb_gremlin_database` |
| `Microsoft.DocumentDB/databaseAccounts/gremlinDatabases/graphs` | `azurerm_cosmosdb_gremlin_graph` |
| `Microsoft.DocumentDB/databaseAccounts/mongodbDatabases` | `azurerm_cosmosdb_mongo_database` |
| `Microsoft.DocumentDB/databaseAccounts/mongodbDatabases/collections` | `azurerm_cosmosdb_mongo_collection` |
| `Microsoft.DocumentDB/databaseAccounts/services` | `azurerm_cosmosdb_sql_dedicated_gateway` |
| `Microsoft.DocumentDB/databaseAccounts/sqlDatabases` | `azurerm_cosmosdb_sql_database` |
| `Microsoft.DocumentDB/databaseAccounts/sqlDatabases/containers` | `azurerm_cosmosdb_sql_container` |
| `Microsoft.DocumentDB/databaseAccounts/tables` | `azurerm_cosmosdb_table` |
| `Microsoft.ElasticSan/elasticSans` | `azurerm_elastic_san` |
| `Microsoft.EventGrid/domains` | `azurerm_eventgrid_domain` |
| `Microsoft.EventGrid/eventSubscriptions` | `azurerm_eventgrid_event_subscription` |
| `Microsoft.EventGrid/namespaces` | `azurerm_eventgrid_namespace` |
| `Microsoft.EventGrid/systemTopics` | `azurerm_eventgrid_system_topic` |
| `Microsoft.EventGrid/topics` | `azurerm_eventgrid_topic` |
| `Microsoft.EventHub/clusters` | `azurerm_eventhub_cluster` |
| `Microsoft.EventHub/namespaces` | `azurerm_eventhub_namespace` |
| `Microsoft.Fabric/capacities` | `azurerm_fabric_capacity` |
| `Microsoft.HDInsight/clusters` | `azurerm_hdinsight_hadoop_cluster`, `azurerm_hdinsight_hbase_cluster`, `azurerm_hdinsight_interactive_query_cluster`, `azurerm_hdinsight_kafka_cluster` or `azurerm_hdinsight_spark_cluster` |
| `Microsoft.Insights/actionGroups` | `azurerm_monitor_action_group` |
| `Microsoft.Insights/diagnosticSettings` | `azurerm_monitor_diagnostic_setting` |
| `Microsoft.Insights/metricAlerts` | `azurerm_monitor_metric_alert` |
| `Microsoft.Insights/scheduledQueryRules` | `azurerm_monitor_scheduled_query_rules_alert_v2` or `azurerm_monitor_scheduled_query_rules_alert` |
| `Microsoft.Insights/webtests` | `azurerm_application_insights_standard_web_test` or `azurerm_application_insights_web_test` |
| `Microsoft.IoTCentral/iotApps` | `azurerm_iotcentral_application` |
| `Microsoft.KeyVault/managedHSMs` | `azurerm_key_vault_managed_hardware_security_module` |
| `Microsoft.KeyVault/vaults` | `azurerm_key_vault` |
| `Microsoft.KeyVault/vaults/keys` | `azurerm_key_vault_key` |
| `Microsoft.Kusto/clusters` | `azurerm_kusto_cluster` |
| `Microsoft.Logic/integrationAccounts` | `azurerm_logic_app_integration_account` |
| `Microsoft.Logic/workflows` | `azurerm_logic_app_workflow` |
| `Microsoft.MachineLearningServices/workspaces/computes` | `azurerm_machine_learning_compute_cluster` or `azurerm_machine_learning_compute_instance` |
| `Microsoft.Monitor/accounts` | `azurerm_monitor_workspace` |
| `Microsoft.NetApp/netAppAccounts/capacityPools` | `azurerm_netapp_pool` |
| `Microsoft.Network/applicationGateways` | `azurerm_application_gateway` |
| `Microsoft.Network/azureFirewalls` | `azurerm_firewall` |
| `Microsoft.Network/bastionHosts` | `azurerm_bastion_host` |
| `Microsoft.Network/ddosProtectionPlans` | `azurerm_network_ddos_protection_plan` |
| `Microsoft.Network/dnsForwardingRulesets` | `azurerm_private_dns_resolver_dns_forwarding_ruleset` |
| `Microsoft.Network/dnsResolvers/inboundEndpoints` | `azurerm_private_dns_resolver_inbound_endpoint` |
| `Microsoft.Network/dnsResolvers/outboundEndpoints` | `azurerm_private_dns_resolver_outbound_endpoint` |
| `Microsoft.Network/dnsZones` | `azurerm_dns_zone` |
| `Microsoft.Network/expressRouteCircuits` | `azurerm_express_route_circuit` |
| `Microsoft.Network/expressRouteGateways` | `azurerm_express_route_gateway` |
| `Microsoft.Network/expressRouteGateways/expressRouteConnections` | `azurerm_express_route_connection` |
| `Microsoft.Network/expressRoutePorts` | `azurerm_express_route_port` |
| `Microsoft.Network/firewallPolicies` | `azurerm_firewall_policy` |
| `Microsoft.Network/loadBalancers` | `azurerm_lb` |
| `Microsoft.Network/natGateways` | `azurerm_nat_gateway` |
| `Microsoft.Network/networkManagers` | `azurerm_network_manager` |
| `Microsoft.Network/networkWatchers/connectionMonitors` | `azurerm_network_connection_monitor` |
| `Microsoft.Network/networkWatchers/flowLogs` | `azurerm_network_watcher_flow_log` |
| `Microsoft.Network/p2svpnGateways` | `azurerm_point_to_site_vpn_gateway` |
| `Microsoft.Network/privateDnsZones` | `azurerm_private_dns_zone` |
| `Microsoft.Network/privateEndpoints` | `azurerm_private_endpoint` |
| `Microsoft.Network/publicIPAddresses` | `azurerm_public_ip` |
| `Microsoft.Network/publicIPPrefixes` | `azurerm_public_ip_prefix` |
| `Microsoft.Network/trafficManagerProfiles` | `azurerm_traffic_manager_profile` |
| `Microsoft.Network/trafficManagerProfiles/azureEndpoints` | `azurerm_traffic_manager_azure_endpoint` |
| `Microsoft.Network/trafficManagerProfiles/externalEndpoints` | `azurerm_traffic_manager_external_endpoint` |
| `Microsoft.Network/trafficManagerProfiles/nestedEndpoints` | `azurerm_traffic_manager_nested_endpoint` |
| `Microsoft.Network/virtualHubs` | `azurerm_virtual_hub` or `azurerm_route_server` |
| `Microsoft.Network/virtualHubs/hubVirtualNetworkConnections` | `azurerm_virtual_hub_connection` |
| `Microsoft.Network/virtualNetworkGateways` | `azurerm_virtual_network_gateway` |
| `Microsoft.Network/virtualNetworks/virtualNetworkPeerings` | `azurerm_virtual_network_peering` |
| `Microsoft.Network/vpnGateways` | `azurerm_vpn_gateway` |
| `Microsoft.Network/vpnGateways/vpnConnections` | `azurerm_vpn_gateway_connection` |
| `Microsoft.NotificationHubs/namespaces` | `azurerm_notification_hub_namespace` |
| `Microsoft.OperationalInsights/clusters` | `azurerm_log_analytics_cluster` |
| `Microsoft.OperationalInsights/workspaces` | `azurerm_log_analytics_workspace` |
| `Microsoft.OperationalInsights/workspaces/dataExports` | `azurerm_log_analytics_data_export_rule` |
| `Microsoft.OperationalInsights/workspaces/tables` | `azurerm_log_analytics_workspace_table` |
| `Microsoft.PowerBIDedicated/capacities` | `azurerm_powerbi_embedded` |
| `Microsoft.RecoveryServices/vaults/backupFabrics/protectionContainers` | `azurerm_backup_container_storage_account` |
| `Microsoft.RecoveryServices/vaults/backupFabrics/protectionContainers/protectedItems` | `azurerm_backup_protected_vm` or `azurerm_backup_protected_file_share` |
| `Microsoft.RecoveryServices/vaults/replicationFabrics/replicationProtectionContainers/replicationProtectedItems` | `azurerm_site_recovery_replicated_vm` or `azurerm_site_recovery_vmware_replicated_vm` |
| `Microsoft.Relay/namespaces` | `azurerm_relay_namespace` |
| `Microsoft.Relay/namespaces/hybridConnections` | `azurerm_relay_hybrid_connection` |
| `Microsoft.Search/searchServices` | `azurerm_search_service` |
| `Microsoft.Security/defenderForStorageSettings` | `azurerm_security_center_storage_defender` |
| `Microsoft.ServiceBus/namespaces` | `azurerm_servicebus_namespace` |
| `Microsoft.ServiceNetworking/trafficControllers` | `azurerm_application_load_balancer` |
| `Microsoft.ServiceNetworking/trafficControllers/associations` | `azurerm_application_load_balancer_subnet_association` |
| `Microsoft.ServiceNetworking/trafficControllers/frontends` | `azurerm_application_load_balancer_frontend` |
| `Microsoft.SignalRService/signalR` | `azurerm_signalr_service` |
| `Microsoft.SignalRService/webPubSub` | `azurerm_web_pubsub` |
| `Microsoft.Sql/managedInstances` | `azurerm_mssql_managed_instance` |
| `Microsoft.Sql/managedInstances/securityAlertPolicies` | `azurerm_mssql_managed_instance_security_alert_policy` |
| `Microsoft.Sql/servers/databases` | `azurerm_mssql_database` |
| `Microsoft.Sql/servers/elasticPools` | `azurerm_mssql_elasticpool` |
| `Microsoft.Sql/servers/jobAgents` | `azurerm_mssql_job_agent` |
| `Microsoft.Sql/servers/securityAlertPolicies` | `azurerm_mssql_server_security_alert_policy` |
| `Microsoft.Storage/storageAccounts` | `azurerm_storage_account` |
| `Microsoft.Storage/storageAccounts/encryptionScopes` | `azurerm_storage_encryption_scope` |
| `Microsoft.Storage/storageAccounts/fileServices/shares` | `azurerm_storage_share` |
| `Microsoft.Storage/storageAccounts/inventoryPolicies` | `azurerm_storage_blob_inventory_policy` |
| `Microsoft.Storage/storageAccounts/queueServices/queues` | `azurerm_storage_queue` |
| `Microsoft.Storage/storageAccounts/tableServices/tables` | `azurerm_storage_table` |
| `Microsoft.StorageCache/amlFilesystems` | `azurerm_managed_lustre_file_system` |
| `Microsoft.StorageSync/storageSyncServices` | `azurerm_storage_sync` |
| `Microsoft.StreamAnalytics/clusters` | `azurerm_stream_analytics_cluster` |
| `Microsoft.StreamAnalytics/streamingjobs` | `azurerm_stream_analytics_job` |
| `Microsoft.Synapse/workspaces` | `azurerm_synapse_workspace` |
| `Microsoft.Synapse/workspaces/bigDataPools` | `azurerm_synapse_spark_pool` |
| `Microsoft.Synapse/workspaces/securityAlertPolicies` | `azurerm_synapse_workspace_security_alert_policy` |
| `Microsoft.Synapse/workspaces/sqlPools` | `azurerm_synapse_sql_pool` |
| `Microsoft.Web/hostingEnvironments` | `azurerm_app_service_environment_v3` |
| `Microsoft.Web/serverfarms` | `azurerm_service_plan` |
| `Microsoft.Web/sites` | `azurerm_logic_app_standard`, `azurerm_function_app_flex_consumption` or `azurerm_linux_web_app` |
| `Microsoft.Web/sites/hostNameBindings` | `azurerm_app_service_custom_hostname_binding` |
| `Microsoft.Web/sites/slots/hostNameBindings` | `azurerm_app_service_slot_custom_hostname_binding` |
| `Microsoft.Web/staticSites` | `azurerm_static_web_app` |

These Azure types have no `azurerm` type and are priced under their own names:

| Azure type | Priced | Not priced |
| ---------- | ------ | ---------- |
| `Microsoft.Network/dnsResolverPolicies` | The queries from the networks linked to the policy, from the usage file. Microsoft charges them once the policy has a rule | |
| `Microsoft.Network/dnsResolverDomainLists` | Its domains, at the price of 1,000 domains for the month. The domains of a list filled from a file, from the usage file | |

More than 370 others have no charge of their own or are billed as part of another resource, such as virtual networks, subnets, role assignments, locks and blob containers. [`azapi/types.yaml`](../internal/infra/mappings/azure/azapi/types.yaml) lists every type the estimate reads, with the properties a price needs. Any other type is named by its Azure type, such as `Microsoft.Purview/accounts`.

A virtual machine, or a scale set, is a Windows or a Linux one by its `osProfile`, by the `osType` of its OS disk, or by the publisher of its image when that publisher makes images for one system only. A flexible scale set of Windows VMs states a `windowsConfiguration` in its `osProfile`. The data disks the body of a VM lists are named and not priced when the VM makes them. A disk that is a resource of its own is priced there. The endpoints the body of a Traffic Manager profile lists are named the same way.

In [the usage file](#the-usage-file), state a value under the resource's address, such as `azapi_resource.logs`, under its Azure type, such as `Microsoft.OperationalInsights/workspaces`, or under the `azurerm` type it is priced as. `costroid infra usage` writes a key for each such resource.

A resource is named, with the reason, and not priced when:

- its `body`, or the property a price depends on, is known only after the apply: `body.sku.name is not known until the apply, and the price depends on it`;
- the body leaves out a property the price depends on, such as the SKU of an address, or does not tell the system of a VM;
- the property has a value this release does not read;
- the body sets something that changes the price and that `azurerm` has no attribute for, such as a SQL database on Azure's free offer or an App Service plan of spot instances.

The rules of a load balancer count where Azure's API takes them, in the body of the load balancer, as well as where they are `azurerm` resources of their own. A replication of a container registry is a resource of its own in Azure's API, and no price is read for it yet: it is named.

The body of an AKS cluster can state several node pools, and the estimate prices the first, which is the `default_node_pool` of `azurerm`. The others are named, unless they are resources of `Microsoft.ContainerService/managedClusters/agentPools`. A pool that states no `osDiskType` has its OS disks named too, because Azure chooses their type by the size of the VM.

An `azapi_update_resource`, and an `azapi_resource_action` that writes with `PATCH` or `PUT`, changes a resource that something else makes. One that sets nothing a price reads, such as an encryption key, costs nothing by itself. One that sets a SKU or a size is named with the properties it sets, because the estimate does not price the change. An action that reads keys or credentials, or that registers a resource provider, costs nothing. An action of another kind, such as one that starts a machine, is named.

### Instances made from a launch template

A new `aws_instance` takes from its launch template what it does not state itself. The estimate reads the instance type, the tenancy, the CPU credits, detailed monitoring, the public address and every volume the template maps. A device the instance states takes the place of the template's device of that name.

Some of it a plan does not hold:

- **The root volume of the image.** A template that maps no root device leaves the root volume to the image. [The next section](#the-image-of-an-instance) says when a plan tells it.
- **An older version of the template.** A plan states the newest version, and the one before it when the change makes a new one. An instance that names any other, or runs a default version that is neither, has its type and volumes left out. State `version = aws_launch_template.web.latest_version` to run the newest one.
- **A template outside the plan.** The instance's type and volumes are left out. State them on the instance to price them. Whether the template asks for the Spot market or for detailed monitoring is not known either, so the instance is priced On-Demand, and the estimate says so.

An instance that already runs is priced by what the plan holds of it, because a new version of its template does not change it.

### The image of an instance

A machine image decides the operating system of an instance, and its root volume where nothing else states one. A plan names an image by its id. It holds what is in the image only where the configuration looks the image up:

```hcl
data "aws_ami" "linux" {
  most_recent = true
  owners      = ["amazon"]

  filter {
    name   = "name"
    values = ["al2023-ami-2023.*-x86_64"]
  }
}
```

The estimate then takes from the image, for an `aws_instance`, an `aws_spot_instance_request`, an `aws_autoscaling_group`, an `aws_eks_node_group`, an `aws_ec2_fleet`, an `aws_spot_fleet_request` and an `aws_batch_compute_environment`:

- the size and type of the root volume, and its IOPS and throughput above what the price of a gp3 volume includes
- each further volume that the image maps, as `image volume`, `image volume 2` and so on, with its IOPS and throughput in the same way
- the operating system and the software of the hour, such as Windows or SQL Server, by the operation that AWS bills the image's instances as

The `operating_system` of the usage file goes before the image. A size or a type that the configuration states goes before both.

A `root_block_device` of an `aws_instance` or an `aws_spot_instance_request` that states a size and no type has the image's type. Where the image has more IOPS or throughput than gp3 includes and the block states none, the plan does not tell which the instance gets, and the estimate says so. A block that states no size waits for `root_volume_gb`.

A volume of the image is not there where the configuration maps its device: an `ebs_block_device` of the instance or a mapping of its launch template takes its place, and `no_device` takes it away. A mapping of a launch template that states only some of a device keeps the rest as the image has it: with `volume_size` alone, the volume has the image's type, IOPS and throughput. One that names another type leaves the image's IOPS and throughput behind. Where the plan read no image, `root_volume_type` in the usage file states the type of a root volume that the template gives only a size. An `ebs_block_device` that states no `volume_type` is priced as `gp2`, which the provider's page gives as its default. Where the image holds that device too, no page says whose type it gets, and the estimate names it without a price. An instance that already runs keeps the volumes that the state lists. The plan does not tell which volumes of the image are left where a device is mapped whose name waits for the apply, or where an instance uses a launch template that the plan does not hold. The estimate then names them without a price.

An `aws_batch_compute_environment` can name an image itself, and so can its launch template. Where both do, the plan does not tell which one runs, and the estimate reads neither. The volumes of an environment, and those of an `aws_lambda_capacity_provider`, are there while its instances run. So 100 GB for `instance_hours` of a quarter of the month is priced as 25 GB for the whole month. State those hours as a whole number: with a part of an hour, the volumes are left out and named.

Where the plan does not hold the image, the estimate takes Linux, and leaves the root volume out until the usage file states its `root_volume_type` and `root_volume_gb`. This is so for an image written as an id, read from an SSM parameter, or picked by AWS for a platform. It is also so for the plan that HCP Terraform gives to a token which may only read a run, because that plan leaves out what the data sources read.

A plan reads the image of today. Where a change moves to a newer image, the plan does not hold the one that ran before. The estimate takes it to be like the new one, at `defaulted_attribute`. So a change from Linux to Windows moves nothing in the figure. A note under the resource says which image was assumed, and the comment on the pull request says beside its figure that a change of operating system is not in it. Where a resource stays on an image that the plan did not read, what that image gives is as unknown before the change as after it, and nothing of it is said to go.

### The Region fee of Dedicated Instances

AWS bills a fee for each hour of a Region that runs at least one Dedicated Instance, or holds a dedicated Capacity Reservation. It bills it once, however many there are. The estimate puts the fee on the first of the plan's `aws_instance`, `aws_spot_instance_request`, `aws_autoscaling_group` and `aws_ec2_capacity_reservation` resources that need it in the Region: those that stand before the change first, in address order. The others are named as priced on that one. A group with no instances needs no fee.

The count sees only the plan. An account that already runs a Dedicated Instance in the Region pays the fee already, and the change adds none.

### AWS Spot prices

AWS's price list holds no Spot price. A Spot price moves with supply and demand, by Region and zone, and AWS states it only in an account's own Spot price history. AWS does state that a Spot instance never costs more than the On-Demand price, and that Fargate Spot is a discount off the regular Fargate price.

The estimate prices what runs on Spot at the On-Demand price and says that this is the most it can cost. When you know what you pay, state it in the usage file as a share of the On-Demand price:

```yaml
version: 1
resources:
  aws_autoscaling_group.workers:
    spot_price_percent: 35
```

The Spot part of a group, a node group, a cluster or a service is a row of its own, beside the On-Demand part. The On-Demand part is as exact as it would be alone.

A plan can state the most it pays for a Spot instance, as `max_price`, `spot_max_price`, `spot_price` or `bid_price`. Where that is below the On-Demand price, it is a lower limit than the one the estimate takes, and the estimate says so. State it as `spot_price_percent` to count it.

The Terraform provider states an `on_demand_percentage_above_base_capacity` that an `instances_distribution` block leaves out as 0, where AWS's own default is 100. Such a group runs on Spot alone above its base, and the estimate says so in a line of its own.

### Google Cloud

Google's prices come from the Cloud Billing Catalog API, which needs an API key. [Make a Google API key](#make-a-google-api-key) once, set it as `COSTROID_GCP_API_KEY`, and build as for AWS: `costroid prices build --for-plan plan.json --out prices`. The key is sent only in a request header and written nowhere. Without it, the build writes the other providers' prices, sets Google's aside, and names each Google service and region it set aside, and exits 0. Each Google resource is then named as not priced, with the reason that its prices need the key. A plan of Google resources alone adds no rows, and the comment says the estimate is not available because the plan's Google Cloud resources need an API key to be priced. The key's presence, never its value, is part of the cache key `--cache-key` prints, so a bundle built without the key is never the one a later run with it reads.

Google's prices have not yet been checked against the live API. The mappings pick each price by the ids and descriptions of Google's published SKU lists, and the tests price every golden plan from SKUs of that shape with invented prices. The first build against the live API is the check: a part whose price the API does not state as the mapping expects is named, never priced at zero.

A Google resource is priced in its `region`, else the region of its `zone`, else the provider configuration's region. When none of them is stated, what has one price in the whole world is priced all the same, such as a secret, a topic or a global address, and only a part that needs the region is named. The plan file does not hold a region that comes from `GOOGLE_REGION` or from `gcloud`. A GKE node pool that states no location is in its cluster's, when the plan holds the cluster or the pool names it by its whole id. A resource of `hashicorp/google-beta` is priced as the same type of `hashicorp/google`.

| Resource | Parts priced | Named and not priced |
| -------- | ------------ | -------------------- |
| `google_compute_instance` | vCPUs and memory of a predefined type of the N1, N2, N2D, N4, N4A, N4D, E2, C2, C2D, C3, C3D, C4, C4A, C4D, H3, H4D, M1, M2, M3, M4, T2A, T2D, Z3, Z4D, Z4M, A2 and G2 series, by the vCPUs and GiB Google's price pages list for it, at its series' prices. For an M2 type, the upgrade premium on top of the prices it shares with M1. An E2 shared-core type at its fraction of a vCPU: 0.25 for `e2-micro`, 0.5 for `e2-small`, 1 for `e2-medium`. `f1-micro` and `g1-small` at their own hourly prices. A custom type of N1, N2, N2D, E2, N4, N4A or N4D at the custom prices, which hold Google's 5% premium; N1's and N2's memory above the series' most per vCPU at the extended memory price. A Spot VM, by `provisioning_model` `SPOT` or `preemptible`, at the Spot prices; its rows state `PricingCategory` `Dynamic` and say the day the Spot price was read, which Google may change any day. The first network interface's external IPv4 address by the hour, at the rate for a standard or a Spot VM. The boot disk by type and size, `pd-standard` and 10 GiB when the plan does not know them, at `defaulted_attribute`. Each local SSD, 375 GiB unless the type's disks are 3,000 GiB, and the local SSD that a type comes with, as an `a2-ultragpu` type, a `z3` or `z4d` type or one whose name ends in `-lssd` does. That of C4, C4A, C4D, H4D, Z3, Z4D and Z4M is priced at the series' own price. The GPUs an A2 or G2 type comes with, once, whether or not the plan repeats them, or the GPUs of one kind that `guest_accelerator` adds: NVIDIA T4, L4, P4, P100, V100, A100 or A100 80GB, at the Spot price on a Spot VM. The licence of a boot image whose name states Windows Server 2016, 2019, 2022 or 2025, for each vCPU, and of SUSE Linux Enterprise Server 12 or 15, for the VM, at the same price on a Spot VM. Data to the internet, from the usage file's `internet_egress_gb`, at the price past the free amount: on the Premium Tier by where it goes, `internet_egress_to`, and on the Standard Tier by its source. Data to other zones of the region, from `cross_zone_gb`, and to another region, from `cross_region_gb` and `cross_region_to`. A VM with `desired_status = "TERMINATED"` or `"SUSPENDED"` has its disks alone priced | A type that Google's price pages do not list, such as `c3-standard-4-lssd`, and another series, such as A3 and A4. The premium of an M2 type on a Spot VM, for which Google names no Spot price. Extended memory of an N4 custom type, for which no on-demand SKU was found. Of an N2D, N4A or N4D custom type, the pages read do not state the memory above which extended memory is charged, so all its memory is priced at the custom rate and the line says any part above that limit may cost more. A GPU of another kind, and GPUs of two kinds on one VM. An NVIDIA RTX Virtual Workstation's licence. A GPU the configuration sets and the plan does not state, as for a count not known until apply. The licence of another premium image, such as RHEL, SLES for SAP, Ubuntu Pro or SQL Server, and of an image the plan does not state. The external address of a second network interface. A Confidential VM's charge. The VM's vCPUs and memory on a sole-tenant node, priced on its node group. An attached disk, priced on its own resource. Data to a Google service |
| `google_compute_instance_group_manager`, `google_compute_region_instance_group_manager` | `target_size` VMs of the instance template its version names, read with `ref_attr`: their vCPUs and memory as for `google_compute_instance`, Spot by the template's `scheduling`, each VM's first disk by `disk_type` and `disk_size_gb`, `pd-standard` and 10 GiB when the plan does not know them, each local SSD disk, the GPUs and image licences as above, and each VM's external address, and the group's data to the internet, to other zones and to another region. A group whose `target_size` the plan does not state, as one an autoscaler sizes, takes the usage file's `instance_count`, and without it each part is named with its unit price | A template the plan does not resolve to one, as for versions that run two templates. Each VM's other disks. As for `google_compute_instance` |
| `google_compute_instance_from_template` | The VM its `source_instance_template` describes, read with `ref_attr`, as for a group of one: vCPUs and memory, first disk, local SSDs, GPUs, address, and Windows and SUSE licences. The machine type, scheduling, GPUs and network the resource sets itself are used in place of the template's, and so are its own boot disk and `scratch_disk` blocks. Of the three kinds of disk, boot, local SSD and attached, a new VM takes from the template each one that the resource does not set | A VM whose template the plan does not hold. A disk of the template that is neither its first nor a local SSD. The IOPS and throughput of the boot disk |
| `google_compute_instance_template` | Nothing: its VMs are priced on the group that runs it, which the line names | |
| `google_compute_region_instance_template` | Nothing, as above. A group whose version names a regional template is priced from it. | |
| `google_compute_disk`, `google_compute_region_disk` | Capacity by type, `pd-standard` when the type is not set: `pd-standard`, `pd-balanced`, `pd-ssd`, `pd-extreme` and Hyperdisk Balanced, Extreme, Throughput and ML, and of a regional disk `pd-standard`, `pd-balanced`, `pd-ssd` and Hyperdisk Balanced High Availability. The IOPS and MBps a disk is given: of the two balanced Hyperdisk types those above 3,000 IOPS and 140 MBps, and of `pd-extreme` and the other Hyperdisk types all of them | The IOPS or MBps the plan does not state. What a Hyperdisk Storage Pool is billed for: a disk in one is priced as a disk outside it, and the line says so. The IOPS and MBps of a boot disk, named on its VM, group or node pool. Another disk type |
| `google_storage_bucket` | Storage of a regional bucket by class, Standard when it is not set, from the usage file's `storage_gb`. Class A and Class B operations, from the usage file | A multi-region or dual-region bucket, whose SKUs are named by the places they cover. Early deletion and retrieval of Nearline, Coldline and Archive data. Autoclass's management fee. Data transfer |
| `google_sql_database_instance` | An Enterprise edition instance of MySQL, PostgreSQL or SQL Server: the vCPUs and memory of a `db-custom` tier, or a `db-f1-micro` or `db-g1-small` instance by the hour, zonal, or regional at the high-availability prices when `availability_type` is `REGIONAL`. Storage by `disk_type` and `disk_size`, an SSD of 10 GiB when they are not set. Backups, from the usage file. Extended support, for the hours of the month after Google starts to charge for the version: for each vCPU, or by the instance for `db-f1-micro` and `db-g1-small`. An instance with `activation_policy = "NEVER"` has its storage alone priced | A version in the third year of extended support, which Google charges at twice the price: the price the list states is used, and the line says so. A version Google has deprecated. Enterprise Plus. Another tier. SQL Server's licence for each vCPU. Data transfer. Hyperdisk Balanced. The address of a stopped instance |
| `google_cloud_run_v2_service`, `google_cloud_run_service` | The vCPUs and memory of the containers together, 1 vCPU and 512 MiB for one that states no limit, for the seconds in the usage file's `instance_seconds`. Request-based billing at the price tier of the region, and the requests. Instance-based billing, for a v2 service whose first container has a `resources` block without `cpu_idle = true` or a service with CPU throttling off, at the region's prices. The minimum instances, or the instances of a service scaled by hand, for every second of the month: at the idle price while they serve no request, or at the instance-based price. Memory limits are read in whole KiB, rounded up | GPUs. A service of several regions. A region Google's pricing page puts in no price tier. The instances kept running, when their number is not known until apply. The free tier, which the bill takes off for all of an account's services together. Data transfer. A volume of the `DISK` medium |
| `google_cloud_run_v2_job` | The vCPUs and memory of the containers together for the seconds in the usage file's `task_seconds`, at the region's job prices. A job with `delay_execution` at the prices of delayed jobs | GPUs. The free tier. Data transfer. A volume of the `DISK` medium |
| `google_cloudfunctions2_function` | The memory, 256 MB when it is not stated, and the vCPUs `available_cpu` states, for the seconds in the usage file's `instance_seconds`, and the requests, at the request-based prices Google states for functions. The minimum instances for every second of the month, at the idle price while they serve no request. Memory is rounded as for Cloud Run. | The vCPUs of a function that states no `available_cpu`: Google sets them from the memory. The free tier. Data transfer. What Cloud Build and Artifact Registry charge for the function's image |
| `google_cloudfunctions_function` | A function of the first generation: its CPU and memory for the seconds in the usage file's `instance_seconds`, and its requests. The CPU is what Google's table gives for the memory, 256 MB when it is not stated, counted in GHz-seconds. The memory of the instances `min_instances` keeps, at its idle price while they wait | The CPU of kept instances while they wait. The CPU of a memory size that Google's table does not hold. Data transfer, builds and the free tier. |
| `google_secret_manager_secret`, `google_secret_manager_secret_version` | A version in the plan for each location of its secret, enabled or disabled: one for a secret Google replicates by itself. From the usage file, the versions the plan does not have, the reads, and the notices of a secret with a rotation period | The free tier, which the bill takes off for all of an account's secrets together. Regional secrets |
| `google_secret_manager_regional_secret`, `google_secret_manager_regional_secret_version` | What a secret outside one region is priced by: each version, the reads, and the notices of a secret with a rotation period | The free amounts of a month, which Google takes off the bill of a billing account. |
| `google_artifact_registry_repository` | The artifacts stored, from the usage file. A virtual repository stores none and costs nothing | Vulnerability scanning. Data transfer. The free tier |
| `google_kms_crypto_key`, `google_kms_crypto_key_version` | The version made with a key, for the month, by the key's protection level and algorithm: a software key when no `version_template` is set. A version that is a resource of its own, by the template of its key. From the usage file, the versions a key holds after its rotations, and its operations. The keys in Cloud HSM whose price falls past 2,000 versions, at both prices | A key of a single-tenant HSM. Post-quantum algorithms, and Ed25519 in Cloud HSM, for which the pages read state no price. The free operations of keys Autokey makes. The fees of an external key manager |
| `google_pubsub_topic`, `google_pubsub_subscription` | From the usage file, the data published to a topic or taken from its source, the data delivered from a subscription, by where it writes, the messages each keeps, and the data JavaScript functions process | A transform that asks a model. Snapshots. Data transfer. The free tier. Pub/Sub Lite |
| `google_dns_managed_zone` | The zone for the month, at the price of an account's first 25, and the lower one from the plan's 26th zone on. Its queries, from the usage file, at their two tiers of quantity | Queries to a record with a routing policy. Health checks. The zones the account has beside the plan's, which count towards the 25 |
| `google_bigquery_dataset` | From the usage file, the data its tables hold, changed in the last 90 days or not, by the logical or the physical byte as `storage_billing_model` says, and the data that on-demand queries read | A dataset in a multi-region, such as `US`, the default, or `EU`. The free tier. Streaming and copies to another region |
| `google_bigquery_reservation` | `slot_capacity` slots of the edition for every hour of the month, at the price of pay as you go. The slots autoscaling adds, from the usage file | A reservation in a multi-region. The lower price of slots that a capacity commitment covers. What a secondary location adds |
| `google_bigquery_capacity_commitment` | The slots past those that the reservations of the plan hold in the same region and edition, at the price of pay as you go. A commitment costs less by its term, so this is the most they cost | A commitment in a multi-region, and the flat rate Google no longer sells. |
| `google_bigquery_bi_reservation` | The memory of BI Engine by the hour | A reservation in a multi-region. The memory that comes with slot commitments at no cost. |
| `google_cloud_scheduler_job` | The job for each day of the month, paused or not, at the price past an account's first 3 jobs | The free jobs |
| `google_cloud_tasks_queue` | The queue's API calls and delivery attempts, from the usage file, at the price past an account's first million a month | The free operations. Data transfer. |
| `google_workflows_workflow` | The internal and the external steps, from the usage file, at the prices past an account's free ones | The free steps. |
| `google_eventarc_trigger`, `google_eventarc_channel` | The Pub/Sub data that carries the events, from the usage file: what a trigger delivers, and what is published to the topic Eventarc makes for a channel, or for a trigger that names no topic and no channel. Google charges nothing for the events themselves | The free tier of Pub/Sub. |
| `google_eventarc_message_bus`, `google_eventarc_pipeline` | From the usage file, the events published to the bus, the messages sent to the pipeline, and the messages it changes or writes in another format | |
| `google_logging_project_bucket_config`, `google_logging_folder_bucket_config`, `google_logging_organization_bucket_config`, `google_logging_billing_account_bucket_config` | From the usage file, the logs streamed into the bucket, at the price past the free ones, the network logs, which have a price of their own, and what the bucket keeps past 30 days when `retention_days` is above 30. The `_Required` bucket costs nothing | A project's free 50 GiB a month. |
| `google_logging_metric`, `google_monitoring_metric_descriptor` | The data written to the metric, from the usage file's `data_points`: 8 bytes a point, or 80 when `value_type` is `DISTRIBUTION`, at the price past an account's free 150 MiB | The free part. |
| `google_monitoring_uptime_check_config` | The runs of the check in the month, by `period`, every 5 minutes when it is not set, from each of its places: six when `selected_regions` is not set, three for `USA` and one for each other region. A project's free million runs are taken off the plan's checks in address order, those that exist first. A synthetic monitor's runs, one in each period unless the usage file's `executions` says otherwise, at the price past an account's free 100 | The runs of a check whose period or places are known only after apply. The free runs of synthetic monitors. The function a synthetic monitor calls, which is priced on its own. |
| `google_certificate_manager_certificate` | The certificate for the month, past the first 100 of its project, which are free and are given to the plan's certificates in address order, those that exist first. Regional certificates have 100 free ones of their own. The connections to a certificate with an RSA key of 3072 or 4096 bits, from the usage file | Nothing |
| `google_certificate_manager_trust_config` | The mutual TLS connections to the load balancers that use it, from the usage file | |
| `google_privateca_certificate_authority` | The authority for the month, at the price of the `tier` of its pool, read from the `google_privateca_ca_pool` that `pool` refers to | An authority whose pool is not in the plan. |
| `google_privateca_ca_pool` | The certificates its authorities issue, from the usage file, at their three tiers of quantity | Google counts the certificates of every pool of a tier together. |
| `google_cloudbuild_trigger` | The minutes its builds run, from the usage file. On the standard machine, which a build has when it names none, at the price past an account's free 2,500 minutes. On `E2_MEDIUM`, `E2_HIGHCPU_8`, `E2_HIGHCPU_32` and the N1 machines of the same sizes, by vCPU and memory at the price of the trigger's `location`. A trigger that reads its build from a file in the repository is taken to run on the standard machine, with a note | The free minutes. A disk past its first 100 GB. Builds in a private pool, which are priced on the pool, or named when the plan does not hold it. |
| `google_cloudbuild_worker_pool` | The minutes builds run in the pool, from the usage file, by the vCPUs and the memory of its E2, N2D or C3 `machine_type` | A pool that names no machine, or one of another series: Google's page has no price for it. A disk past its first 100 GB. |
| `google_clouddeploy_delivery_pipeline` | A pipeline to more than one target, for a month in which it has a release. The first of the plan is taken as the free one of the billing account. A pipeline to one target is free, and so is a suspended one | The builds that render and deploy a release, which Cloud Build charges. |
| `google_filestore_instance` | The capacity it is made with, `capacity_gb`, at the price of its `tier`, and the fee of a Basic HDD instance below 1 TiB. With a `performance_config`, the instance, its capacity at the price Google has for it, and its IOPS. Its snapshots are part of the capacity | Data to a client in another zone. |
| `google_netapp_storage_pool` | The capacity it is given, at the price of its `service_level`. Of a Flex pool with custom performance, also the IOPS past 1,024 and the MiB/s past 64. Of a pool with auto-tiering, the hot and the cold tier each at its price: the split is `hot_tier_size_gib` for Flex, and comes from the usage file for Premium and Extreme | IOPS and throughput the plan does not state. Moving data to and from the cold tier. |
| `google_netapp_volume`, `google_netapp_backup` | A volume costs nothing by itself, as its pool pays for the capacity. With scheduled backups or a backup in the plan, the backup charge on its capacity, and what the backups keep, from the usage file | Backups kept in another region are priced as if kept in the volume's. |
| `google_netapp_volume_replication` | The data it sends to another region, at the price of its schedule, from the usage file | A replication that stays in its region. The network between the regions. |
| `google_lustre_instance` | The capacity it is given, at the price of its throughput for each TiB or of its dynamic tier | None. |
| `google_dialogflow_cx_agent` | The chat requests and the seconds of audio it answers, with flows alone or with a playbook, from the usage file | The credit of a new customer. |
| `google_document_ai_processor` | The pages a text processor reads and the invoices an invoice processor reads, from the usage file | The other types of processor. |
| `google_discovery_engine_search_engine` | The queries to it, at the price of its tier, and the advanced answers, from the usage file, in Google's general pricing | An engine for media, for healthcare or for an intranet, and Google's configurable pricing. |
| `google_discovery_engine_data_store` | The data in its index, from the usage file | None. |
| `google_parallelstore_instance` | Its capacity by the hour, at the price of its deployment type, and the data moved in and out, from the usage file | None. |
| `google_bigquery_data_transfer_config` | None. A transfer from Cloud Storage is known as free | The queries of a scheduled query, and what another source may cost. |
| `google_looker_instance` | None | The instance, which Google sells by the year at a price it does not publish. |
| `google_oracle_database_autonomous_database`, `google_oracle_database_cloud_exadata_infrastructure`, `google_oracle_database_cloud_vm_cluster`, `google_oracle_database_db_system`, `google_oracle_database_exadb_vm_cluster`, `google_oracle_database_exascale_db_storage_vault`, `google_oracle_database_goldengate_deployment` | None | What Oracle charges through Google Cloud Marketplace, which is not in Google's price list. |
| `google_os_config_patch_deployment`, `google_os_config_os_policy_assignment`, `google_dataplex_datascan` | None | The VMs that VM Manager charges for, and the compute units a scan uses. The plan tells neither. |
| `google_compute_storage_pool` | The capacity, IOPS and throughput of a Hyperdisk Balanced or Throughput pool, each at the Standard or the Advanced price, Advanced when the plan does not say. A disk or a boot disk made in the pool is not charged again | A pool of another type. IOPS the plan does not state. |
| `google_dataflow_job`, `google_dataflow_flex_template_job` | Its workers' vCPUs, memory and standard disks by the hour, at the batch or the streaming price, and the data of Dataflow Shuffle or of the Streaming Engine, or its compute units, from the usage file | GPUs, FlexRS, Dataflow Prime, Confidential VMs and SSD disks. The VM that starts a Flex Template. |
| `google_datastream_stream` | The changes and the backfill it processes, from the usage file, the changes at their four price tiers | The free backfill. |
| `google_database_migration_service_migration_job` | A migration from Oracle: the changes and the backfill, from the usage file. One from MySQL or PostgreSQL costs nothing | A migration whose source is not in the plan. |
| `google_storage_transfer_job` | A transfer from or to a file system: the data moved, from the usage file. Another one costs nothing by itself | Data from S3 over a private network of Google. |
| `google_data_loss_prevention_job_trigger` | The data its jobs inspect, at the hybrid price for a hybrid job, and the data they transform, from the usage file | The free first GiB. |
| `google_data_loss_prevention_discovery_config` | The data it profiles, from the usage file | None. |
| `google_identity_platform_config` | The users who sign in during a month, and those who do so with OpenID Connect or SAML, from the usage file | Text messages. |
| `google_recaptcha_enterprise_key` | Its assessments, from the usage file | The flat fee of the first 100,000 assessments. |
| `google_network_management_connectivity_test` | Its runs, from the usage file | The free first runs of a month. |
| `google_endpoints_service` | The calls to its API, from the usage file | The free first calls of a month. |
| `google_sourcerepo_repository` | The data it holds and the data read from it, from the usage file | The monthly fee of a user past the first five. |
| `google_storage_anywhere_cache` | The data it keeps, takes in and serves, and its read operations, from the usage file | None. |
| `google_parameter_manager_parameter_version`, `google_parameter_manager_regional_parameter_version` | The version, by the month | The free first versions. |
| `google_parameter_manager_parameter`, `google_parameter_manager_regional_parameter` | The reads of its versions, from the usage file | The free first reads. |
| `google_vertex_ai_deployment_resource_pool`, `google_vertex_ai_endpoint_with_model_garden_deployment` | The replicas that always run: the vCPUs, memory and GPUs of their machine type at Vertex AI's own price | A machine Google picks, Spot machines, and machine types and GPUs without a price here. |
| `google_vertex_ai_index_endpoint_deployed_index` | The replicas that always run, by their machine type, for each shard the usage file states | An index on `automatic_resources`, whose machine Google picks. |
| `google_vertex_ai_index` | The data its builds read and the data streamed into it, from the usage file | None. |
| `google_vertex_ai_feature_online_store` | The nodes: the fewest a store on Bigtable scales down to, or the replicas of an optimized one, 2 unless the usage file states more. The data kept on Bigtable and the hours of the data processing nodes, from the usage file | None. |
| `google_vertex_ai_tensorboard` | The logs it keeps, from the usage file | None. |
| `google_network_connectivity_spoke` | Its hours, except for the first three VPN spokes and the first three Cloud Interconnect spokes of the plan, which Google does not charge, and the data a VPC network sends through the hub, from the usage file | Data from one site to another, and a gateway spoke. |
| `google_network_connectivity_regional_endpoint` | Its hours, and the data it processes, from the usage file | Nothing |
| `google_cloud_ids_endpoint` | Its hours, and the traffic it inspects, from the usage file | None. |
| `google_backup_dr_backup_plan_association` | The size of the disk it protects. The size of a VM's disks and the backups of a Cloud SQL instance, an AlloyDB cluster or a Filestore instance, from the usage file | Another kind of resource. |
| `google_backup_dr_backup_vault` | The backups it holds, from the usage file | Backups of a resource that is no longer protected. |
| `google_apigee_environment` | Its hours in each region it runs in, by its type. Its instance attachments in the plan tell the regions, or else the usage file does. The proxies past the 100 of a Comprehensive environment, from the usage file | An environment whose type the plan does not state, and one of a subscription. |
| `google_apigee_organization` | The calls its Standard and its Extensible proxies take, from the usage file, at the lower prices past 50 and 500 million | A subscription, and what Apigee uses on the network. |
| `google_apigee_addons_config`, `google_apigee_environment_addons_config` | The calls Advanced API Security and API Analytics read, from the usage file | The other add-ons. |
| `google_integration_connectors_connection` | The hours of its nodes, the fewest it keeps unless the usage file states more, at the price for Google's services or for other applications, and the data it processes, from the usage file. The first two nodes for Google's services and the first 20 GiB a month are free for a billing account. The estimate does not take them off | The nodes of a custom connector. |
| `google_integrations_client` | The integrations run, from the usage file | None. |
| `google_healthcare_fhir_store`, `google_healthcare_hl7_v2_store`, `google_healthcare_dicom_store` | The data it keeps, DICOM files apart, and its standard, complex and multi-operation requests, from the usage file | Notifications, exports, de-identification, and DICOM files in another class than Standard. |
| `google_spanner_instance_partition` | Its nodes or processing units, or the fewest its autoscaling keeps, at the price of the instance's edition, and its data on SSD, from the usage file. Each is counted three times, once for each replica | A configuration of several regions, and an instance whose edition the plan does not state. |
| `google_filestore_backup` | The data the backup stores, from the usage file | The data sent to a backup in another region. |
| `google_memcache_instance` | The vCPUs and the memory of its nodes, for every hour of the month, at the prices of nodes of up to 4 GiB or of larger ones | |
| `google_dataproc_cluster` | The vCPUs, memory, boot disks and local SSDs of its master, its workers and its secondary workers, the last at the price of Spot VMs unless the plan says otherwise. The fee for each vCPU of the cluster, and the Lightning Engine's when it is on. The external addresses of the nodes, once the usage file says that they have them | M2 types, GPUs, Hyperdisks beside the boot disk, custom machine types, groups with a choice of machine types, nodes that autoscaling adds, data transfer, and the fee of a cluster on Google Kubernetes Engine. A group of nodes that run the drivers |
| `google_composer_environment` | Of Gen 3, which one is when the plan names no version: the DCU-hours, from the usage file. Of Gen 2: the fee of its `environment_size`, and the vCPUs, memory and storage of its schedulers, web server, triggerers and the workers it always keeps, with the workers past those from the usage file. Of both, the database's first 10 GiB, twice for a highly resilient environment of Gen 3, and what it grows by, from the usage file | Legacy Gen 1. What a plan leaves out of Gen 2, because Google fills it in. The second database of a highly resilient environment of Gen 2. The environment's bucket and data transfer. |
| `google_data_fusion_instance` | The instance by the hour, at the price of its `type`: Developer, Basic or Enterprise | The clusters its pipelines run on. The first 120 hours a month of the Basic edition, which are free for a billing account, and which a note names. |
| `google_dataproc_metastore_service` | The scaling factor of its `scaling_config` by the hour, stated as a number or as an instance size. Of a service that scales by itself, the least it keeps, 0.1 when the plan states none, and what it adds, from the usage file. Of a service with a `tier` and no `scaling_config`, the tier by the hour | A service that states neither, whose capacity Google sets. One with a scaling factor in several regions. |
| `google_managed_kafka_cluster` | Its vCPUs and memory by the hour, as Data Compute Units: 0.6 for a vCPU and 0.1 for a GiB. 100 GiB of local storage for each vCPU. The data in tiered storage and the copies to other zones, from the usage file | The local storage of a cluster that states `disk_size_gib`, as the plan does not say how many brokers it has. Data sent to another region or to the internet. |
| `google_managed_kafka_connect_cluster` | Its vCPUs and memory by the hour, as Data Compute Units | Data its connectors move between regions. |
| `google_workstations_workstation_cluster` | The control plane by the hour | None. |
| `google_workstations_workstation_config` | The VMs its `pool_size` keeps ready, for every hour of the month. The VMs of running workstations and the management fee on each of their vCPUs, from the usage file | The disks of the workstations. GPUs, boost configurations and Confidential VMs. Machine types that are not predefined. |
| `google_memorystore_instance`, `google_redis_cluster` | Every node, each shard's own and its replicas, for every hour of the month at the price of its type. With append-only files, the capacity of the instance by the hour. Its backups, from the usage file | Data to clients in another zone or region. The node type of a Valkey instance that names none, which Google picks. |
| `google_firestore_database` | A database in a region, from the usage file. Of the Standard edition, which one is when the plan names none: the data stored with its indexes, and the documents read, written and deleted. Of the Enterprise edition: the data stored, the read and write units, and the units of real-time updates. Point-in-time recovery, when it is on, by as much as the database stores. Its backups | The free quota of one database of each project. A database in a multi-region such as `eur3` or `nam5`, or in Datastore mode. Restored backups and clones. Event units. Data transfer. |
| `google_compute_snapshot` | What a snapshot kept in a region stores, from the usage file, at the standard or the archive price | A snapshot kept in a multi-region, or whose `storage_locations` the plan does not state. The retrieval of an archive snapshot, and its least time of 90 days. Data sent to another region. |
| `google_compute_instant_snapshot`, `google_compute_region_instant_snapshot` | The fee of making the snapshot, and the data that changed on the disk since, from the usage file, at the price of the disk's type | A snapshot of a disk the plan does not hold, or of a type Google's price list has no instant snapshot of. |
| `google_compute_reservation` | The machines it reserves that no VM of the plan uses: their vCPUs, memory, GPUs and local SSDs, with those that the machine type comes with, at the prices of `google_compute_instance`. A VM that runs in the reservation is charged once, as the VM | A machine type that an instance template states. VMs of an instance group or of another plan, which lower what the reservation adds. |
| `google_compute_resource_policy` | What the snapshots of a schedule store in a region, from the usage file. A policy that makes no snapshots costs nothing | A schedule whose snapshots are kept in a multi-region, or that does not state `storage_locations`. Data sent to another region. |
| `google_compute_image` | What an image kept in a region stores, from the usage file | An image kept in a multi-region, or whose `storage_locations` the plan does not state. |
| `google_network_security_firewall_endpoint` | The endpoint for every hour of the month | The data it inspects, which is priced on the rules that send it there. |
| `google_compute_firewall_policy_rule`, `google_compute_network_firewall_policy_rule`, `google_compute_region_network_firewall_policy_rule` | The data a month the rule evaluates, from the usage file: at the Standard price for a rule on domain names, countries or lists of threats, and at the Enterprise price for one that sends the traffic for inspection. Any other rule is free, as is one that is off | The logs of a rule with `enable_logging`. |
| `google_compute_firewall_policy_with_rules`, `google_compute_network_firewall_policy_with_rules`, `google_compute_region_network_firewall_policy_with_rules` | The data its rules evaluate, as above, with a key for each of the two prices. For a policy of a folder or an organization, also the VMs it applies to, as for `google_compute_firewall_policy` | The logs of a rule with `enable_logging`. |
| `google_compute_firewall_policy` | The VMs the policy applies to, for every hour of the month, from the usage file, at the price of a policy of up to 500 attributes, or of more when the usage file says so | Counting the attributes of its rules: state `rule_attributes` for a policy of more than 500. |
| `google_cloud_run_v2_worker_pool` | The vCPUs and memory of the containers together, 1 vCPU and 512 MiB for one that states no limit, for every second of the month and each instance the pool is set to run: `manual_instance_count`, or `min_instance_count` when it scales by itself. The seconds past those, from the usage file's `instance_seconds` | GPUs. The free tier. Data transfer. A volume of the `DISK` medium |
| `google_spanner_instance` | The three replicas of each node, by the hour, at the price of its `edition`, for one in a single region. The capacity is `num_nodes`, `processing_units`, or the least its autoscaling keeps unless the usage file states what it runs. An instance that states no edition is priced as Standard, at `defaulted_attribute`. The data of its databases on each replica, from the usage file. An instance that scales by itself and states no edition is priced as Enterprise, the least that can | An instance in several regions. Backups. A free trial instance costs nothing, and the estimate says for how long. |
| `google_bigtable_instance` | The nodes of each cluster, by the hour, at the price of the `edition` and of the cluster's region: `num_nodes`, or `min_nodes` of its autoscaling unless the usage file states what it runs, or one when the plan states neither. The data of the tables in every cluster, on SSD or HDD, from the usage file | Backups, the infrequent access tier, Data Boost, and data sent to a cluster in another region. A cluster that names no `zone`. |
| `google_alloydb_instance` | The vCPUs and the memory of its nodes, by the hour, at the price of the machine series: two nodes for a regional instance, which one is when it does not say, one for a zonal instance, `node_count` for a read pool. An instance that states `cpu_count` and no `machine_type` is taken to run on N2, at `defaulted_attribute`. The region is that of its cluster | An instance that states no machine, or is stopped. An instance of a free trial cluster costs nothing, and the estimate says for how long. |
| `google_alloydb_cluster` | The data of its databases and its backups, from the usage file | Transaction logs kept past seven days. |
| `google_alloydb_backup` | The data the backup stores, from the usage file | |
| `google_redis_instance` | The capacity, `memory_size_gb`, for every hour of the month, at the price of its tier and of the band the capacity is in. With `read_replicas_mode` at `READ_REPLICAS_ENABLED`, the capacity on the primary and on each replica, two when `replica_count` is not set. | Data to a client in another region |
| `google_vpc_access_connector` | The VMs it runs on, `e2-micro` when `machine_type` is not set, `e2-standard-4` or `f1-micro`, for every hour of the month. Their number is `min_instances`, or one for each 100 Mbps of `min_throughput`, or two, unless the usage file's `instances` says how many run on average. | The data sent through it, which is charged as a VM sends it. Another machine type |
| `google_container_cluster` | The cluster fee by the hour: zonal, regional or Autopilot. The default node pool, unless `remove_default_node_pool` is set or the cluster declares its pools inside it: `initial_node_count` nodes in each zone, for a zonal cluster its own zone and each zone `node_locations` adds, for a regional one the zones `node_locations` names or three, priced as VMs of the node type, `e2-medium` when it is not set, with their boot disks, 100 GiB of `pd-balanced` unless set, their local SSDs of 375 GiB each and their GPUs. The vCPUs and the memory an Autopilot cluster's general-purpose pods request, from the usage file's `pod_vcpus` and `pod_memory_gb`. The fee of Binary Authorization, when `evaluation_mode` turns it on. The second fee of a cluster on the Extended channel, for the hours of the month between the end of its version's standard support and the end of its extended support. The version is the later of `min_master_version` and the one the cluster runs. | The second fee when the plan does not state the version, or its extended support has ended. Autopilot pods' ephemeral storage, and pods on Spot, a compute class or an accelerator. A node pool declared inside the cluster. A Windows Server node's licence. Data transfer. |
| `google_gke_backup_backup_plan` | The namespaces the plan names, or the number the usage file states, and the backups it keeps, from the usage file | Data sent to a backup in another region. |
| `google_workbench_instance` | The vCPUs, memory, GPUs, disks and address of its VM, and the management fee of Vertex AI Workbench on each vCPU, GiB of memory, GPU and GiB of disk. A stopped instance pays for its disks | A disk whose type the plan does not state. What the notebooks use of other services. |
| `google_app_engine_standard_app_version` | The instances it always runs, `min_instances` or those of manual scaling, by the hours of their class. The instance hours past those and the data sent out, from the usage file. The region is that of the application, or the provider's when the plan does not hold it | Idle instances, and the bundled services such as memcache. The free hours and the free GiB of each day are not taken off. |
| `google_app_engine_flexible_app_version` | The vCPUs, memory and disks of the instances it always runs, and the instance hours past those, from the usage file | A version whose `resources` or `min_total_instances` the plan does not state. The memory the runtime needs for itself. Data sent out. |
| `google_container_node_pool` | Its nodes as VMs of the node type, their boot disks, local SSDs and GPUs: `node_count` in each zone of the pool, or, when the pool names none, in its cluster's zones by the cluster's rule, read with `ref_attr`; a pool that scales, at its minimum. The nodes' data to the internet, on the Premium Tier, to other zones and to another region. A node's boot disk is read from `boot_disk` and else from `disk_size_gb` and `disk_type` | Nodes added past the minimum. As for the cluster's default pool. The nodes' external addresses. Confidential nodes. The vCPUs and memory of a pool on sole-tenant nodes, priced on its node group |
| `google_compute_forwarding_rule`, `google_compute_global_forwarding_rule` | Google prices up to five rules of a project as one minimum, and each rule past five by the hour. It counts regional rules by region, global ones apart, and each kind of proxy load balancer apart from the rest. One rule among the plan's rules of the type, the first in address order of those that exist or else of those the plan adds, carries its count's minimum, rules two to five are named as priced on it, and each rule past five is priced. An internal application load balancer pays for its proxies by the hour instead, three for each rule at the least, or the usage file's `proxy_instances`. An endpoint of Private Service Connect is priced by the hour, and a regional one by its data in both directions. A regional rule's data, in and out, is priced from the usage file | A rule of a proxy load balancer whose target the plan does not tell. The data of a global load balancer, which each region that takes it in prices. A rule in front of a VPN gateway is free. Rules of the project outside the plan, which the count does not see |
| `google_compute_vpn_tunnel` | The tunnel by the hour, of a classic or an HA gateway, in the tunnel's region | The data sent through it, which Google prices as data to another region or to the internet. |
| `google_compute_packet_mirroring` | The data the policy mirrors, from the usage file. A policy that is off mirrors none | |
| `google_network_services_gateway` | A gateway of the type `SECURE_WEB_GATEWAY`, by the hour, and the data it handles, from the usage file | A gateway of the type `OPEN_MESH`, which is part of Cloud Service Mesh. |
| `google_service_directory_namespace`, `google_service_directory_service`, `google_service_directory_endpoint` | Each by the hour. The API calls of a namespace, from the usage file | None. |
| `google_compute_interconnect` | Each circuit by the hour, by its speed: of a Dedicated Interconnect, of a partner's, or of a Cross-Cloud Interconnect, which one with a `remote_location` is. Application awareness on each circuit, when it is on | Data transfer, which is charged to the attachments. |
| `google_compute_interconnect_attachment` | The attachment by the hour, by its capacity, 10 Gbps when the plan states none. One through a partner takes its capacity from the usage file's `capacity`, because the partner sets it | The partner's side of an attachment, of the type `PARTNER_PROVIDER`. Data sent out, whose price depends on where the connection is. |
| `google_compute_security_policy`, `google_compute_region_security_policy` | The Cloud Armor policy by the hour, and each of its rules, at the prices of Cloud Armor Standard. The default rule every policy has is counted, whether the plan states it or not. The requests it looks at, from the usage file | A policy of type `CLOUD_ARMOR_NETWORK`, which filters packets. The subscription to Cloud Armor Enterprise, which includes policies, rules and requests. reCAPTCHA's assessments. |
| `google_compute_security_policy_rule`, `google_compute_region_security_policy_rule` | The rule by the hour. The default rule, of priority 2147483647, is named as priced on its policy | A rule of a `CLOUD_ARMOR_NETWORK` policy. |
| `google_compute_project_cloud_armor_tier` | A project on Cloud Armor Enterprise Paygo, by the hour, and its protected resources past the first two, from the usage file | The annual subscription, which belongs to the billing account. The data that protected resources handle. |
| `google_compute_router_nat` | The gateway by the hour for each VM that uses it, up to 32, from the usage file's `vm_count`. Each IP address it uses by the hour, at the NAT rate: those `nat_ips` names, or the plan's addresses its references name when their links are not known until apply, else the usage file's `nat_ip_count`, else one, at `defaulted_attribute`. Data processed, from the usage file | A Private NAT gateway |
| `google_compute_address`, `google_compute_global_address` | An external static address no resource of the plan uses, at the higher rate of an unused address. A static IPv6 address of a region is free | An address a VM or a NAT gateway of the plan uses, named as priced on that VM or gateway, which prices it at the rate of an address in use. An address a forwarding rule uses costs nothing. An address used by a resource outside the plan, which the estimate cannot see |
| `google_compute_node_group` | Each node's vCPUs and memory, read from its node template's `node_type` with `ref_attr`, for `n1` and `n2` node types, times `initial_size`, and the sole-tenancy premium on both | Another node type, or one not known until apply. Nodes added by autoscaling. CPU overcommit's premium |
| `google_compute_node_template` | Nothing: its nodes are priced on the node group that names it | |

Google's machine types are read from the tables of its machine family pages, which Google publishes under CC BY 4.0, and kept in `internal/infra/mappings/google/tables.yaml`, a file of tables every Google mapping reads. A type of a series the file does not hold is named, never guessed.

`rank_in_region()` is the place of the resource among the plan's resources of its type and provider in its region, counted from 1: those that stand before the change first, then those the plan adds, each in address order. So a new resource takes the price of the next one and moves no other. A forwarding rule mapping reads it to put the five rules' minimum on one rule. A mapping's `rank_by` splits the count: its text is worked out for each resource, and only those with the same text are counted together, as the rules of one kind of load balancer. Its `rank_with` names other types whose resources are counted with them, as all that make a Region pay the fee of Dedicated Instances. The count sees only the plan, so a project that already has rules pays the additional price sooner than the estimate says. With the name of an attribute, `rank_in_region("sku")` counts only the resources that state the same in it, as the Standard namespaces of Service Bus, and `first_in_region("sku")` is the address of the first of them. An Azure resource is counted among those of the whole plan, whatever their region. So is one whose mapping states `"global"` as its location, because its price is the same in every region.

`numbers(attr("machine_type"), "-")` answers the whole numbers in a text, in order: `[4, 8192]` for `n2-custom-4-8192`. A custom type's mapping reads its vCPUs and MiB from it.

A part that another resource of the plan prices, such as the nodes of a node template or the shared minimum of forwarding rules two to five, is named as priced elsewhere, with the address of the resource that prices it where the mapping can tell it: the first forwarding rule, the VM or NAT gateway that uses an address, or the group that runs a template. It is not counted among the parts left out, and a resource whose only parts are priced elsewhere is not named as not priced.

A discount or credit the estimate does not take off is named as a note on the line it touches: the sustained use discount on N1, N2, N2D and C2 VMs and node pools, on GPUs of N1 VMs and on sole-tenant nodes, which Google gives self-serve billing accounts only; GKE's monthly free credit against the fee of one zonal or Autopilot cluster; and the free hour a month of an external address on a standard VM. A note is not a part left out: the figure is the list price, the most the part costs.

Google names some sole-tenancy SKUs with `RAM` in one region and `Ram` in another, so a Google SKU's description is matched in any case. AWS's and Azure's names keep their case.

`SkuPriceId` of a Google price is the SKU id and the tier's start joined with nothing between, as `53BB-FF1B-0C910`. Google's page on its FOCUS export ([Structure of the FOCUS export](https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-tables/focus-export)) defines the column as a concatenation of `sku.id` and `price.tier_start_amount` and names no separator, so none is put between them, and the rows join that export with no translation. A row of a real export will confirm the form.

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

[Costroid Platform](export.md#costroid-platform) takes these three from `integration/v0.12` on.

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

A plan does not state how many gigabytes a NAT gateway processes or which operating system an AMI runs. The usage file does:

```yaml
version: 1
resources:
  aws_nat_gateway:
    data_processed_gb: 500
  aws_nat_gateway.egress:
    availability_zones: 3
  module.build.*:
    operating_system: Windows
```

A key is a resource address, an address with `*`, or a resource type. For each value, the most exact key that states it wins: an address, then the pattern with the fewest `*`, then the type. A key no mapping reads is refused, so a typing mistake does not pass unseen. An address or a pattern that no resource of the plan has is named on standard error, as an address without its `[0]` is. The run goes on, because one file can serve several plans. For a directory of plans that share one file, the log names none of them, and it never names a resource type that the plan lacks. [Write the usage file](#write-the-usage-file) shows the command that writes the file for a plan.

#### Azure's own types

A resource of a Bicep file, of an ARM template or of the `azapi` provider takes its Azure type as a key, in any case and with no API version:

```yaml
version: 1
resources:
  Microsoft.Web/serverfarms:
    internet_egress_gb: 300
  Microsoft.Web/serverfarms.reports:
    internet_egress_gb: 20
```

Here every App Service plan sends 300 GB a month to the internet, but for the one whose symbolic name is `reports`. The table below names each type as `azurerm` does. [The Azure types and their names in `azurerm`](#azure-resources-of-the-azapi-provider) stand side by side in another table, or let `costroid infra usage` write the keys for you. The `azurerm` type is a key of such a resource too, and gives way to the Azure type. A resource of `azurerm` itself takes the `azurerm` type alone.

#### CloudFormation's own types

A resource of [a change set](#estimate-a-cloudformation-sam-or-cdk-stack) takes its CloudFormation type as a key, such as `AWS::EC2::NatGateway`, or its own name, such as `shop/Web`. The `aws` provider's type is a key of such a resource too, and gives way to the CloudFormation type. The usage keys under a type are those of the `aws` provider's type in the table below, and `costroid infra usage` writes them for you.

#### Pulumi's own types

A resource of [a preview](#estimate-a-pulumi-stack) takes its Pulumi type as a key, in the short form or in full, or its own name:

```yaml
version: 1
resources:
  aws:ec2:NatGateway:
    data_processed_gb: 500
  aws:ec2/instance:Instance:
    internet_egress_gb: 10
  aws:ec2:Instance::reports:
    internet_egress_gb: 200
```

The usage keys under a type are those of the Terraform type in the table below that makes the same thing, and `costroid infra usage` writes them for you. That type is a key of such a resource too, and gives way to Pulumi's.

#### Every key

State data between zones and regions once, on the resource that sends it. The keys mean the same on each resource that takes them:

```yaml
version: 1
resources:
  google_compute_instance.api:
    cross_zone_gb: 900 # calls to the database in another zone
    cross_region_gb: 250 # the nightly copy
    cross_region_to: us-east4
  aws_instance.api:
    cross_zone_gb: 900
    cross_region_gb: 250
    cross_region_to: eu-west-1
```

| Usage key              | Resource          | Value                                                                                                                             |
| ---------------------- | ----------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| `operating_system`     | `aws_instance`, `aws_spot_instance_request`, `aws_autoscaling_group`, `aws_eks_node_group`, `aws_ec2_fleet`, `aws_spot_fleet_request`, `aws_batch_compute_environment`, `aws_imagebuilder_image`, `aws_imagebuilder_image_pipeline` | `Linux`, the fallback where the plan does not hold the image, `Windows`, `RHEL`, `SUSE`, `Red Hat Enterprise Linux with HA` or `Ubuntu Pro`                              |
| `data_processed_gb`    | `aws_nat_gateway`, `aws_vpc_endpoint`, `aws_ec2_transit_gateway_vpc_attachment` | GB a month, such as `500` or `0.5`. No fallback: without it, data processed is left out                                           |
| `availability_zones`   | `aws_nat_gateway`, `aws_lb`, `aws_vpc_endpoint` | The Availability Zones a regional NAT gateway spans when the plan does not list them, or a gateway load balancer or an interface endpoint is in when the plan cannot place its subnets. No fallback |
| `data_processed_gb`, `availability_zones` | `aws_opensearch_vpc_endpoint`, `aws_opensearchserverless_vpc_endpoint`, `aws_msk_vpc_connection` | GB a month through the endpoint, and the Availability Zones it is in when the plan cannot place its subnets. No fallback. |
| `storage_gb` | `aws_ebs_snapshot`, `aws_ebs_snapshot_copy` | GB a month the snapshot is billed for: in the standard tier the blocks changed since the snapshot before it, in the archive tier the full snapshot. No fallback |
| `archive_retrieval_gb` | `aws_ebs_snapshot`, `aws_ebs_snapshot_copy` | GB a month restored from the archive tier. No fallback |
| `public_ipv4_addresses` | `aws_instance`, `aws_autoscaling_group`, `aws_eks_node_group`, `aws_lb`, `aws_alb`, `aws_elb` | The public IPv4 addresses the resource has on average in a month, read when the plan does not tell them. No fallback |
| `node_volume_type` | `aws_eks_node_group` | `gp2` or `gp3`, the type of each node's root volume in a group with no launch template, or with one that maps none. No fallback |
| `node_volume_gb` | `aws_eks_node_group` | The size in GB of each node's root volume, where the launch template maps none. No fallback |
| `root_volume_type` | `aws_instance`, `aws_spot_instance_request`, `aws_autoscaling_group`, `aws_ec2_fleet`, `aws_spot_fleet_request`, `aws_batch_compute_environment`, `aws_elastic_beanstalk_environment`, `aws_lambda_capacity_provider` | `gp2` or `gp3`, the type of each instance's root volume, where the plan does not tell it. No fallback |
| `root_volume_gb` | `aws_instance`, `aws_spot_instance_request`, `aws_autoscaling_group`, `aws_ec2_fleet`, `aws_spot_fleet_request`, `aws_batch_compute_environment`, `aws_elastic_beanstalk_environment`, `aws_lambda_capacity_provider` | The size in GB of each instance's root volume, where the plan does not tell it. No fallback |
| `auto_mode_instances` | `aws_eks_cluster` | The On-Demand instances EKS Auto Mode runs on average in a month, a whole number. No fallback |
| `auto_mode_spot_instances` | `aws_eks_cluster` | The Spot instances EKS Auto Mode runs on average in a month, a whole number. No fallback |
| `auto_mode_instance_type` | `aws_eks_cluster` | The type of those instances, such as `m7i.large`. No fallback |
| `hybrid_node_vcpus` | `aws_eks_cluster` | The vCPUs of the cluster's hybrid nodes, all added up, on average in a month. AWS bills at most 32 for one node, so count a larger node as 32. No fallback |
| `internet_egress_gb` | `aws_instance`, `aws_autoscaling_group`, `aws_ecs_service`, `aws_ecs_task_set`, `aws_eks_node_group`, `aws_nat_gateway`, `aws_lb`, `aws_alb`, `aws_elb`, `aws_s3_bucket`, `aws_ecr_repository`, `aws_api_gateway_rest_api`, `aws_apigatewayv2_api`, `aws_vpn_connection` | GB a month sent out to the internet, stated on the resource it leaves from: what an instance sends through a NAT gateway or a load balancer belongs on that. AWS gives each account 100 GB a month free, and the estimate does not take it off. No fallback |
| `fargate_tasks` | `aws_ecs_service`, `aws_ecs_task_set` | The On-Demand Fargate tasks the service or task set runs on average in a month, a whole number. Without it, the On-Demand share of `desired_count`, or a task set's share of it, or no price when the plan does not say the tasks run on Fargate |
| `fargate_spot_tasks` | `aws_ecs_service`, `aws_ecs_task_set` | The Fargate Spot tasks the service or task set runs on average in a month, a whole number. State it beside `fargate_tasks` when the service runs both. Without it, the Spot share of `desired_count` by the base and weight of the capacity provider strategy |
| `fargate_task_hours` | `aws_ecs_task_definition` | The hours that all tasks started from the definition run on Fargate in a month, such as 15 for a task of 30 minutes a day. Leave out the tasks a service runs. No fallback |
| `fargate_spot_task_hours` | `aws_ecs_task_definition` | The same hours on Fargate Spot. Not priced unless stated |
| `spot_price_percent` | `aws_instance`, `aws_spot_instance_request`, `aws_autoscaling_group`, `aws_eks_node_group`, `aws_eks_cluster`, `aws_ecs_service`, `aws_ecs_task_set`, `aws_ecs_task_definition`, `aws_emr_cluster`, `aws_emr_instance_group`, `aws_emr_instance_fleet`, `aws_ec2_fleet`, `aws_spot_fleet_request`, `aws_batch_compute_environment`, `aws_batch_job_definition`, `aws_elastic_beanstalk_environment` | What you pay for Spot, as a whole percentage of the On-Demand price, such as `35`. Without it, 100 at `defaulted_attribute`, [the most a Spot instance can cost](#aws-spot-prices) |
| `fargate_vcpu_hours`, `fargate_memory_gb_hours` | `aws_eks_fargate_profile` | The vCPU-hours and GB-hours of the profile's pods in a month, at the size Fargate gives each pod. No fallback |
| `fargate_storage_gb_hours` | `aws_eks_fargate_profile` | GB-hours a month of ephemeral storage above the 20 GB each pod has at no charge. No fallback |
| `instances` | `aws_autoscaling_group` | The instances the group runs on average in a month, a whole number, read when the plan does not know the desired capacity, or states it in vCPUs or memory. A group whose policy weights its types counts it in weights. Without it, `min_size`, at `defaulted_attribute` |
| `instance_type` | `aws_autoscaling_group` | The type the instances of a mixed instances policy have, such as `m7g.large`, in place of the first the policy lists. A policy that picks its types by their attributes needs it |
| `io_requests_millions` | `aws_ebs_volume`  | Millions of I/O requests a month to a `standard` volume, such as `2` or `0.5`. No fallback: without it, the requests are left out |
| `capacity_unit_hours`  | `aws_lb`, `aws_alb` | Capacity unit-hours a month above any the load balancer reserves, such as `1488` for an average of 2 in December. No fallback |
| `data_processed_gb`    | `aws_elb`         | GB a month the Classic Load Balancer processes. No fallback                                                                        |
| `backup_storage_gb`    | `aws_db_instance`, `aws_rds_cluster` | GB a month of backups past the free amount, the storage provisioned in the account and Region, or an Aurora cluster's size. No fallback |
| `client_cross_zone_gb` | `aws_db_instance`, `aws_rds_cluster`, `aws_elasticache_cluster`, `aws_elasticache_replication_group`, `aws_msk_cluster` | GB a month between the service and its clients in other Availability Zones, both ways. AWS bills the client alone for a database or a cache, and both ends for an MSK cluster, so the estimate counts each GB once or twice. State it here and not on the client. What AWS copies between the zones of a Multi-AZ database or between MSK brokers costs nothing. No fallback |
| `io_requests`          | `aws_db_instance`, `aws_rds_cluster` | I/O requests a month to magnetic storage, or to an Aurora cluster on Standard storage. No fallback |
| `cpu_credit_vcpu_hours` | `aws_instance`, `aws_autoscaling_group`, `aws_eks_node_group`, `aws_db_instance`, `aws_rds_cluster_instance`, `aws_docdb_cluster_instance`, `aws_neptune_cluster_instance`, `aws_dms_replication_instance` | vCPU-hours of CPU credits the resource's burstable instances spend past their baseline in a month, all together. No fallback |
| `dcu_hours` | `aws_dms_replication_config` | Hours of DMS capacity units a month: 4 DCUs over 100 hours are `400`. Without them, the least capacity of a replication that keeps running, at `defaulted_attribute`. |
| `detailed_monitoring_metrics` | `aws_instance`, `aws_autoscaling_group`, `aws_eks_node_group` | The metrics each instance sends with detailed monitoring on, which depends on its type. Without it, 7, the number in AWS's own example, at `defaulted_attribute` |
| `enhanced_monitoring_gb` | `aws_db_instance`, `aws_rds_cluster_instance` | GB a month of log data Enhanced Monitoring sends to CloudWatch Logs, more at a shorter `monitoring_interval`. No fallback |
| `storage_gb` | `aws_s3_bucket` | GB in S3 Standard on average in a month, older versions of objects included. No fallback |
| `put_requests`, `get_requests` | `aws_s3_bucket` | Requests a month to S3 Standard: PUT, COPY, POST and LIST in the first, GET and the rest in the second. No fallback |
| `standard_ia_storage_gb`, `one_zone_ia_storage_gb`, `glacier_instant_storage_gb`, `glacier_flexible_storage_gb` | `aws_s3_bucket` | GB in each class on average in a month. A class not stated is not priced |
| `intelligent_tiering_frequent_gb`, `intelligent_tiering_infrequent_gb`, `intelligent_tiering_archive_instant_gb` | `aws_s3_bucket` | GB in each tier of S3 Intelligent-Tiering on average in a month. A tier not stated is not priced |
| `intelligent_tiering_objects` | `aws_s3_bucket` | The objects of 128 KB and above that Intelligent-Tiering monitors. Not priced unless stated |
| `standard_ia_retrieval_gb`, `one_zone_ia_retrieval_gb`, `glacier_instant_retrieval_gb` | `aws_s3_bucket` | GB a month read from each class. Not priced unless stated |
| `requests` | `aws_lambda_function`, `aws_lambda_provisioned_concurrency_config` | Runs a month: on the function those on-demand capacity serves, on the provisioned concurrency those it serves. No fallback |
| `average_duration_ms` | `aws_lambda_function`, `aws_lambda_provisioned_concurrency_config` | How long one of those runs is billed for on average, in milliseconds. No fallback |
| `read_capacity_units`, `write_capacity_units` | `aws_dynamodb_table` | The capacity units a provisioned table and its global indexes have on average in a month, for a table that scales. Without it, the plan's |
| `read_request_units`, `write_request_units` | `aws_dynamodb_table`, `aws_dynamodb_table_replica`, `aws_dynamodb_global_secondary_index` | The request units an on-demand table and its global indexes use in a month, or an index that is a resource of its own. A replica's writes are those of its table over all its Regions. No fallback |
| `replica_read_request_units` | `aws_dynamodb_table` | The read request units each `replica` of an on-demand table serves in a month. No fallback |
| `storage_gb` | `aws_dynamodb_global_secondary_index` | GB the index holds on average in a month. No fallback |
| `storage_gb`, `recovery_storage_gb` | `aws_dynamodb_table`, `aws_dynamodb_table_replica` | GB the table and its indexes hold on average in a month, and GB point-in-time recovery is billed for, which are the table's and its local indexes'. No fallback |
| `stream_read_requests` | `aws_dynamodb_table` | GetRecords requests a month to the table's stream from readers of your own. Not priced unless stated |
| `nodes` | `aws_elasticache_replication_group`, `aws_memorydb_cluster` | The nodes it runs on average in a month over all its shards, for one that scales. Without it, the plan's |
| `backup_storage_gb` | `aws_elasticache_replication_group`, `aws_elasticache_cluster`, `aws_elasticache_serverless_cache`, `aws_memorydb_cluster` | GB of backups kept on average in a month. For MemoryDB, those past the size of all the account's clusters in the Region, which AWS keeps free. No fallback |
| `global_datastore_gb`, `replicated_gb` | `aws_elasticache_replication_group`, `aws_memorydb_cluster` | GB a month sent to other Regions, by a Global Datastore's primary group and by a multi-Region cluster. No fallback |
| `data_mb` | `aws_elasticache_serverless_cache` | MB the cache holds on average in a month, a whole number, 1,000 to the GB. Without it, the least AWS bills |
| `processing_units` | `aws_elasticache_serverless_cache` | ElastiCache processing units a month. A simple read or write uses one for each KB it moves. No fallback, but for a cache with a minimum |
| `data_written_gb` | `aws_memorydb_cluster` | GB written to the cluster in a month. No fallback |
| `managed_storage_gb` | `aws_opensearch_domain`, `aws_elasticsearch_domain` | GB on average in UltraWarm, cold storage and the managed storage of OpenSearch optimized instances. No fallback |
| `indexing_ocu_hours`, `search_ocu_hours` | `aws_opensearchserverless_collection` | Hours of OpenSearch compute units a month, stated on one of the collections that share an encryption key. Without them, the least AWS bills, on the first collection |
| `indexing_ocu_hours`, `search_ocu_hours` | `aws_opensearchserverless_collection_group` | The same over all the collections of a group. Without them, the least capacity the group states. |
| `storage_gb` | `aws_opensearchserverless_collection` | GB the collection holds on average in a month. No fallback |
| `ocus` | `aws_osis_pipeline` | The compute units the pipeline runs on average in a month. Without it, `min_units`, at `defaulted_attribute` |
| `put_payload_units` | `aws_kinesis_stream` | Payload units written to a provisioned stream in a month, one for each 25 KB of each record. No fallback |
| `written_gb` | `aws_kinesis_stream`, `aws_msk_cluster`, `aws_msk_serverless_cluster` | GB written in a month to an on-demand stream, to Express brokers or to a serverless cluster. No fallback |
| `read_gb` | `aws_kinesis_stream`, `aws_kinesis_stream_consumer`, `aws_msk_serverless_cluster` | GB read in a month. On a stream, those that consumers without enhanced fan-out read from an on-demand one. No fallback |
| `extended_storage_gb`, `long_term_storage_gb`, `long_term_read_gb` | `aws_kinesis_stream` | GB on average of an on-demand stream's records between one and seven days old, GB on average of records older than seven days, and GB of those read from a provisioned stream in a month. No fallback |
| `shards` | `aws_kinesis_stream_consumer` | The shards of a provisioned stream that is not in the plan. Without it, such a consumer has no figure |
| `ingested_gb`, `vended_logs_gb` | `aws_kinesis_firehose_delivery_stream` | GB the stream takes in during a month, and GB of logs that AWS services send to it themselves. Count a record sent through the API or read from Kinesis Data Streams in steps of 5 KB. No fallback |
| `partitioned_objects`, `jq_hours`, `decompressed_gb` | `aws_kinesis_firehose_delivery_stream` | Objects that dynamic partitioning writes in a month, hours its JQ parser runs, and GB of CloudWatch logs decompressed. No fallback |
| `availability_zones` | `aws_kinesis_firehose_delivery_stream` | The Availability Zones a stream delivers in, when the plan does not tell the subnets of its VPC destination. No fallback |
| `storage_gb` | `aws_msk_cluster`, `aws_msk_serverless_cluster` | GB that Express brokers or a serverless cluster keep on average in a month. No fallback |
| `tiered_storage_gb`, `tiered_read_gb` | `aws_msk_cluster` | GB on average in the low-cost tier, and GB read from it in a month. No fallback |
| `private_connectivity_gb` | `aws_msk_cluster` | GB a month through private connectivity to other VPCs. No fallback |
| `partitions` | `aws_msk_serverless_cluster` | The partitions of all its topics on average in a month. No fallback |
| `storage_gb`, `io_requests`, `backup_storage_gb` | `aws_docdb_cluster`, `aws_neptune_cluster` | GB the cluster holds on average in a month, once whatever the number of instances. The I/O requests of a month, which I/O-Optimized storage does not bill. GB of backups past the size of the cluster. No fallback |
| `dcu_hours`, `ncu_hours` | `aws_docdb_cluster_instance`, `aws_neptune_cluster_instance` | The capacity unit hours a serverless instance uses in a month. No fallback |
| `storage_gb`, `snapshot_gb` | `aws_redshift_cluster`, `aws_redshiftserverless_namespace` | GB in managed storage on average in a month, which a DC2 node includes in its price, and GB of snapshots that are not free. No fallback |
| `concurrency_scaling_seconds`, `spectrum_scanned_tb` | `aws_redshift_cluster` | The seconds that added clusters run in a month past the free hour a day, and TB that queries scan in S3. Priced only when stated |
| `rpu_hours` | `aws_redshiftserverless_workgroup` | The RPU-hours of a month: the workgroup's capacity in RPUs times the hours its queries run. No fallback |
| `storage_gb` | `aws_mq_broker` | GB of messages the broker keeps on average in a month. No fallback |
| `scaled_worker_hours`, `scaled_webserver_hours` | `aws_mwaa_environment` | The hours in a month of the workers and web servers that run past the least the environment states, all added up. No fallback |
| `metadata_database_gb` | `aws_mwaa_environment` | GB the metadata database holds on average in a month. No fallback |
| `uploaded_gb`, `downloaded_gb` | `aws_transfer_server` | GB clients send to and fetch from the server in a month over SFTP, FTPS and FTP. No fallback |
| `as2_messages_received` | `aws_transfer_server` | The AS2 messages the server receives in a month. No fallback |
| `as2_messages_sent` | `aws_transfer_connector` | The messages an AS2 connector sends in a month. No fallback |
| `connector_calls`, `sent_gb`, `retrieved_gb` | `aws_transfer_connector` | The calls to an SFTP connector in a month, each file sent, fetched, moved or deleted and each listing counted as one, and the GB it sends and fetches. No fallback |
| `decrypted_gb` | `aws_transfer_workflow` | GB the workflow decrypts in a month. No fallback |
| `running_hours` | `aws_sagemaker_app`, `aws_sagemaker_mlflow_tracking_server`, `aws_sagemaker_notebook_instance` | The hours of the month it runs, such as `176` for office hours. Every hour of the month unless given |
| `instances` | `aws_sagemaker_endpoint` | The instances each variant of an endpoint that scales runs on average in a month. Without it, the `initial_instance_count` of each variant |
| `data_in_gb`, `data_out_gb` | `aws_sagemaker_endpoint` | GB in the requests to the endpoint and in its answers in a month. No fallback |
| `serverless_seconds`, `provisioned_seconds` | `aws_sagemaker_endpoint` | The seconds each serverless variant computes in a month, past its provisioned concurrency and on it. No fallback |
| `metadata_storage_gb` | `aws_sagemaker_mlflow_tracking_server` | GB of metadata the server holds on average in a month. No fallback |
| `home_storage_gb` | `aws_sagemaker_domain` | GB the home directories of its users hold on average in a month. No fallback |
| `write_request_units`, `read_request_units`, `online_store_gb` | `aws_sagemaker_feature_group` | The request units of a month, a write unit for each KB of a record written and a read unit for each 4 KB read, or each KB of the in-memory store, and the GB the online store holds on average. No fallback |
| `running_hours` | `aws_emr_cluster`, `aws_emr_instance_group`, `aws_emr_instance_fleet` | The hours of the month it runs, such as `120` for a job of each night. Every hour of the month unless given |
| `core_instances` | `aws_emr_cluster` | The instances of the core group on average in a month, a whole number. Without it, the `instance_count` of the group |
| `primary_instance_type`, `core_instance_type` | `aws_emr_cluster` | Where a fleet lists several types, the one it runs, such as `m7i.xlarge`. No fallback |
| `instances` | `aws_emr_instance_group` | The instances of the group on average in a month, a whole number. Without it, its `instance_count` |
| `instance_type` | `aws_emr_instance_fleet` | Where a fleet lists several types, the one it runs, such as `m7i.xlarge`. No fallback |
| `vcpu_hours`, `memory_gb_hours` | `aws_emrserverless_application`, `aws_emrcontainers_virtual_cluster` | The vCPU-hours and GB-hours of memory of the workers or jobs in a month. On EKS, those on EC2 nodes. No fallback |
| `storage_gb_hours` | `aws_emrserverless_application` | GB-hours of storage past the 20 GB each worker has free. Not priced unless stated |
| `fargate_vcpu_hours`, `fargate_memory_gb_hours` | `aws_emrcontainers_virtual_cluster` | The vCPU-hours and GB-hours of memory of the jobs on Fargate in a month. Not priced unless stated |
| `editors`, `viewers` | `aws_grafana_workspace` | The users active in a month: administrators and editors, with service accounts and API keys, and those who only view. One editor unless given. Viewers are not priced unless stated |
| `users` | `aws_grafana_license_association` | The active users of the workspace in a month, each of whom pays for the Enterprise plugins. No fallback |
| `samples_ingested`, `query_samples` | `aws_prometheus_workspace` | The metric samples taken in and those that queries, dashboards and rules read in a month. No fallback |
| `storage_gb` | `aws_prometheus_workspace` | GB of samples and metadata held on average in a month. No fallback |
| `samples_collected` | `aws_prometheus_scraper` | The metric samples the scraper collects in a month. No fallback |
| `sent_gb` | `aws_dx_private_virtual_interface`, `aws_dx_transit_virtual_interface`, `aws_dx_public_virtual_interface` | GB AWS sends to the Direct Connect location in a month. What comes in is free. No fallback |
| `location_code` | `aws_dx_private_virtual_interface`, `aws_dx_transit_virtual_interface`, `aws_dx_public_virtual_interface` | The code of the location, such as `EqFA5`, when the plan does not hold the connection. Read from the connection |
| `active_instance_hours` | `aws_apprunner_service` | The hours in a month that instances handle requests, all added up. No fallback |
| `added_instance_hours` | `aws_apprunner_service` | The hours in a month of the instances past `min_size`, all added up. Not priced unless stated |
| `build_minutes` | `aws_apprunner_service` | The minutes App Runner builds the service from source code in a month. No fallback |
| `runs` | `aws_synthetics_canary` | The runs of the canary in a month. Those its `rate` gives, when the plan starts it |
| `management_events`, `network_logs_gb` | `aws_guardduty_detector`, `aws_guardduty_organization_configuration` | The CloudTrail management events of a month, and GB of VPC flow logs and DNS query logs. GuardDuty reads the logs itself, also where the account keeps none. No fallback |
| `s3_data_events`, `kubernetes_audit_events`, `malware_scanned_gb`, `lambda_network_logs_gb` | `aws_guardduty_detector`, `aws_guardduty_detector_feature`, `aws_guardduty_member_detector_feature`, `aws_guardduty_organization_configuration_feature` | The CloudTrail data events of S3, the audit log events of EKS, GB of volumes scanned after a finding, and GB of network logs of Lambda functions in a month. No fallback |
| `database_vcpus`, `database_acus` | `aws_guardduty_detector`, `aws_guardduty_detector_feature`, `aws_guardduty_member_detector_feature`, `aws_guardduty_organization_configuration_feature` | The vCPUs of the RDS and Aurora instances watched on average in a month, and the capacity units of Aurora Serverless. No fallback. `database_acus` is priced only when stated |
| `eks_vcpus`, `fargate_vcpus`, `ec2_vcpus`, `ai_events_gb` | `aws_guardduty_detector_feature`, `aws_guardduty_member_detector_feature`, `aws_guardduty_organization_configuration_feature` | The vCPUs that run the agent of Runtime Monitoring on average in a month, on EKS nodes, on Fargate tasks of ECS and on EC2 instances, and GB of CloudTrail data events of Bedrock and SageMaker. No fallback |
| `scanned_gb`, `scanned_objects` | `aws_guardduty_malware_protection_plan` | GB and number of the new objects scanned in a month. No fallback |
| `security_checks`, `findings`, `rule_evaluations` | `aws_securityhub_account`, `aws_securityhub_organization_configuration` | The checks of a month, one for each resource a control looks at, the findings of other products taken in, and the times automation rules look at a finding. No fallback. `rule_evaluations` is priced only when stated |
| `ec2_instances`, `container_images`, `functions`, `iam_users`, `iam_roles` | `aws_securityhub_account_v2` | The resources of the account on average in a month. No fallback |
| `code_scanned_functions`, `threat_events`, `threat_logs_gb`, `runtime_vcpus` | `aws_securityhub_account_v2` | The additions to the plan: functions whose code is scanned, CloudTrail events and GB of logs read for threats in a month, and vCPUs watched. Not priced unless stated |
| `ec2_instances`, `agentless_ec2_instances`, `functions` | `aws_inspector2_enabler`, `aws_inspector2_organization_configuration` | The instances with the agent and without it, and the Lambda functions, on average in a month. No fallback. `agentless_ec2_instances` is priced only when stated |
| `images_pushed`, `images_scanned_again` | `aws_inspector2_enabler`, `aws_inspector2_organization_configuration` | The images pushed to ECR in a month, and the times an image is scanned again. No fallback |
| `dependency_scans`, `code_scans`, `template_scans` | `aws_inspector2_enabler`, `aws_inspector2_organization_configuration` | The scans of repositories in a month, by kind: dependencies, own code and infrastructure code. No fallback |
| `buckets`, `objects` | `aws_macie2_account`, `aws_macie2_member`, `aws_macie2_organization_configuration` | The S3 buckets and the objects in them on average in a month. No fallback |
| `scanned_gb` | `aws_macie2_account`, `aws_macie2_member`, `aws_macie2_organization_configuration`, `aws_macie2_classification_job` | GB read in a month, by Macie itself or by the job, once unpacked. No fallback |
| `ingested_gb` | `aws_detective_graph`, `aws_detective_member`, `aws_detective_organization_configuration` | GB of logs and findings Detective takes in in a month. No fallback |
| `ingested_gb` | `aws_securitylake_aws_log_source` | GB of the source taken in in a month, over all the accounts and Regions it names. No fallback |
| `payer_subscriptions` | `aws_shield_subscription` | The subscriptions the payer account has besides this one. With one, the fee is paid already. None unless given |
| `data_out_gb` | `aws_shield_protection` | GB the protected resource sends to the internet in a month. No fallback |
| `shield_advanced` | `aws_fms_policy` | `yes` when the organization subscribes to Shield Advanced, which includes its web ACL policies. No subscription unless given |
| `resource_assessments` | `aws_auditmanager_assessment` | The pieces of evidence collected in a month, one for each resource and control each time it looks. No fallback |
| `evaluations` | `aws_config_organization_managed_rule`, `aws_config_organization_custom_rule`, `aws_config_organization_custom_policy_rule`, `aws_config_organization_conformance_pack` | The checks of a month over all the accounts, one for each resource a rule checks. No fallback |
| `operations`, `realtime_updates`, `connection_minutes` | `aws_appsync_graphql_api` | The queries and mutations of a month, the messages sent to subscribers, each step of 5 KB counted as one, and the minutes clients are connected. No fallback |
| `operations`, `connection_minutes` | `aws_appsync_api` | The messages published and sent, the handlers called, and the connections, subscriptions and pings of a month, and the minutes clients are connected. No fallback |
| `configuration_requests`, `configurations_received`, `experiment_hours` | `aws_appconfig_environment` | The calls that ask for a configuration in a month, the configurations delivered, one for each new version and host, and the hours experiments run. No fallback |
| `storage_gb`, `requests` | `aws_codeartifact_domain` | GB of packages held on average in a month, and the requests, each file of a package counted as one. No fallback |
| `active_users` | `aws_codecommit_repository` | The people and roles who use any repository of the account in a month, the five free ones included. State them on one repository. No fallback |
| `build_minutes`, `storage_gb`, `served_gb` | `aws_amplify_app` | The minutes of the builds of all the branches in a month, GB of the app held, and GB sent to its visitors. No fallback |
| `ssr_requests`, `ssr_gb_hours` | `aws_amplify_app` | The requests the server of the app answers in a month, and its memory in GB times the hours it works. No fallback |
| `machines` | `aws_codebuild_fleet` | The machines of the fleet on average in a month, when it scales. `base_capacity` |
| `machine` | `aws_codebuild_fleet` | The machine CodeBuild picks for the attributes, as the price list writes it, such as `36cpu.72gib` or `72cpu.144gib.NVME`. The machine with exactly the vCPUs and memory the plan asks for |
| `used_instances` | `aws_ec2_capacity_reservation` | The instances that run in the reservation on average in a month, a whole number. They are billed on their own resources, and the reservation for the rest. 0, at `defaulted_attribute` |
| `instance_type` | `aws_ec2_fleet`, `aws_spot_fleet_request`, `aws_batch_compute_environment`, `aws_elastic_beanstalk_environment`, `aws_lambda_capacity_provider`, `aws_imagebuilder_image`, `aws_imagebuilder_image_pipeline` | The type to price, such as `m7g.large`, where the plan lists several or none. No fallback |
| `instances`, `spot_instances` | `aws_ec2_fleet`, `aws_spot_fleet_request` | The On-Demand and the Spot instances of the fleet on average in a month, where the plan states its capacity in vCPUs or memory, its types have different weights, or the fleet does not run at its target. The instances the target capacity asks for |
| `instances` | `aws_elastic_beanstalk_environment` | The instances of the environment on average in a month. Its `MinSize`, or 1, at `defaulted_attribute` |
| `fargate_job_hours` | `aws_batch_job_definition` | The hours that all jobs of the definition run on Fargate in a month, each job of an array and each retry too. Leave them out of the compute environment's `vcpu_hours` and `memory_gb_hours`. No fallback |
| `fargate_spot_job_hours` | `aws_batch_job_definition` | The same hours on Fargate Spot. Not priced unless stated |
| `instance_hours`, `vcpu_hours`, `memory_gb_hours` | `aws_batch_compute_environment` | The hours all the instances of the environment run in a month, or for Fargate the vCPUs and the GB of memory of the jobs times the hours they run, but for jobs whose definition states its hours. No fallback |
| `tasks`, `load_balancers` | `aws_ecs_express_gateway_service` | The tasks of the service on average in a month, and the load balancers to price on it. State 1 on one service of those that share a load balancer. For `tasks`, the least its scaling keeps, at `defaulted_attribute`. For `load_balancers`, none |
| `instance_hours` | `aws_lambda_capacity_provider` | The hours all the instances of the provider run in a month. No fallback |
| `architecture` | `aws_lambdamicrovms_microvm` | `arm64` or `x86_64`, where the plan does not hold the image the machine runs. No fallback |
| `vcpu_hours`, `memory_gb_hours` | `aws_lambdamicrovms_microvm`, `aws_lambdaweb_function` | The vCPUs and the GB of memory times the hours they are billed in a month. No fallback |
| `snapshot_written_gb`, `snapshot_read_gb`, `snapshot_storage_gb` | `aws_lambdamicrovms_microvm`, `aws_lambdamicrovms_image` | GB written to and read from snapshots in a month, and GB they hold on average. An image has no `snapshot_read_gb`. No fallback |
| `requests` | `aws_lambdaweb_function` | The requests of a month. No fallback |
| `storage_gb` | `aws_ami_copy`, `aws_ami_from_instance`, `aws_ebs_snapshot_import`, `aws_imagebuilder_image`, `aws_imagebuilder_image_pipeline` | GB the snapshots of the images are billed for on average in a month: the blocks of their volumes that hold data. No fallback |
| `archive_retrieval_gb` | `aws_ebs_snapshot_import` | GB a month restored from the archive tier. No fallback |
| `copied_gb`, `io_requests_millions` | `aws_ebs_volume_copy` | GB of the source that hold data when the copy is made, billed once, and the millions of I/O requests of a `standard` volume in a month. No fallback |
| `build_hours` | `aws_imagebuilder_image`, `aws_imagebuilder_image_pipeline` | The hours that instances build and test images in a month, all added up. No fallback |
| `analyses` | `aws_ec2_network_insights_analysis` | The analyses Terraform starts in a month, one each time it makes the resource. 1, at `defaulted_attribute` |
| `interfaces_analyzed` | `aws_ec2_network_insights_access_scope` | The network interfaces all the analyses of the scope look at in a month. No fallback |
| `alarm_metrics` | `aws_autoscaling_policy`, `aws_appautoscaling_policy` | The metrics that the alarms AWS made for the policy read, an alarm of one metric counting once. The CloudWatch console lists them under names that start with `TargetTracking`. Two for a policy that reads one metric and scales an Auto Scaling group or an ECS service both ways, and none for any other |
| `active_ip_addresses` | `aws_vpc_ipam` | The addresses, or prefixes, of network interfaces that a resource uses, on average in a month, in every account and Region that IPAM watches. No fallback |
| `data_processed_gb` | `aws_vpclattice_service`, `aws_networkmanager_vpc_attachment`, `aws_networkmanager_site_to_site_vpn_attachment` | The GB a month that pass through the service, or that the VPC or the VPN connection sends into the core network. No fallback |
| `billed_requests`, `billed_connections` | `aws_vpclattice_service` | The requests of a month past the first 300,000 of each hour, and for a listener with TLS passthrough the connections past them. Priced only when stated |
| `sessions`, `command_invocations` | `aws_ssm_activation` | The sessions of Session Manager and the invocations of Run Command a month on the servers registered with the activation. One command on ten servers is ten. No fallback |
| `matched_events` | `aws_cloudwatch_contributor_insight_rule` | The log events that match the rule in a month. No fallback |
| `kpus`, `snapshot_gb` | `aws_kinesisanalyticsv2_application` | The KPUs that do the work of the application, on average in a month and without the one for its orchestration, and the GB of its snapshots. Those of the parallelism of an Apache Flink application unless given. No fallback for a notebook, for SQL and for snapshots |
| `domain_names` | `aws_route53_resolver_firewall_domain_list` | The domain names the list holds on average in a month. The names the plan lists |
| `queries` | `aws_route53_resolver_firewall_rule_group_association` | The DNS queries of the VPC that the firewall inspects in a month. When the VPC has several associations, state them on one. No fallback |
| `handler_operations` | `aws_cloudformation_stack`, `aws_cloudformation_stack_set` | The operations of hooks and of resource types from outside AWS in a month, past the 1,000 a month that each account has free. Not priced unless stated |
| `api_requests` | `aws_ssm_parameter` | The calls in a month that read or change an advanced parameter. Priced only when stated |
| `metrics` | `aws_cloudwatch_log_metric_filter` | The custom metrics the filter makes, one for each combination of the values of its dimensions. 1 when not stated |
| `metric_updates` | `aws_cloudwatch_metric_stream` | The metric updates of a month. No fallback |
| `log_gb` | `aws_flow_log` | GB the flow log delivers in a month, before compression. No fallback |
| `log_gb` | `aws_cloudwatch_log_delivery` | GB delivered in a month, before compression. For the logs of CloudFront and AWS WAF, only what passes the size for each request that the service's own price includes. No fallback. |
| `cross_zone_gb`, `sent_gb`, `received_gb` | `aws_vpc_peering_connection` | GB that crosses zones in a month within the Region, both ways together, and for a VPC in another Region GB sent there and GB received from it. `received_gb` is priced only when stated, the others have no fallback |
| `events` | `aws_cloudwatch_event_bus` | The events of a month, each 64 KB of an event counted as one. No fallback |
| `archived_gb`, `stored_gb` | `aws_cloudwatch_event_archive` | GB of events archived in a month, and GB kept on average. No fallback |
| `invocations` | `aws_cloudwatch_event_api_destination`, `aws_scheduler_schedule` | The events sent to the destination in a month, each 64 KB counted as one, and the times a schedule runs. A schedule is taken to run once a minute, the most it can; a destination has no fallback |
| `requests` | `aws_pipes_pipe` | The requests of a month that pass the filter, each 64 KB of a request counted as one. No fallback |
| `registered_resources`, `discovery_requests` | `aws_service_discovery_service` | The resources registered on average in a month, those the plan holds left out, and the calls that look them up. `discovery_requests` is priced only when stated, `registered_resources` has no fallback |
| `queries` | `aws_service_discovery_public_dns_namespace`, `aws_route53_resolver_endpoint` | DNS queries in a month. No fallback |
| `data_events`, `network_events`, `insights_events`, `insights_data_events`, `extra_management_events` | `aws_cloudtrail` | The events of a month of each kind, and the management events that another trail records already. `insights_data_events` is priced only when stated, the others have no fallback |
| `configuration_items`, `daily_configuration_items` | `aws_config_configuration_recorder` | The items of a month for the types recorded as they change, and for those recorded once a day. No fallback |
| `evaluations` | `aws_config_config_rule`, `aws_config_conformance_pack` | The checks of a month, one for each resource a rule checks. No fallback |
| `action_minutes` | `aws_codepipeline` | The minutes the actions of a V2 pipeline run in a month. No fallback |
| `build_minutes` | `aws_codebuild_project` | The minutes the builds run in a month, each build rounded up to a whole minute. No fallback |
| `monthly_active_users`, `federated_users` | `aws_cognito_user_pool` | The users of a month, and those who sign in through SAML or OIDC, who are not among the first. `federated_users` is priced only when stated, `monthly_active_users` has no fallback |
| `run_minutes`, `dpus`, `shell_dpu_hours` | `aws_glue_job` | The whole minutes the runs last in a month. The DPUs of a run, when the plan does not say or the job scales. The DPU-hours of a Python shell job. `dpus` comes from the workers of the plan when it is not stated, the others have no fallback |
| `dpu_hours` | `aws_glue_crawler` | The DPU-hours of the runs of a month. No fallback |
| `scanned_tb` | `aws_athena_workgroup` | TB the queries scan in a month. No fallback |
| `certificates` | `aws_acmpca_certificate_authority` | The certificates the authority issues in a month. No fallback |
| `event_poller_units` | `aws_lambda_event_source_mapping` | The event poller units the mapping has on average, one poller each for a queue and ten for Kafka. The minimum of the plan when not stated |
| `custom_resources` | `aws_eks_capability` | The custom resources the capability manages on average. Priced only when stated |
| `emails`, `attachment_gb` | `aws_sesv2_email_identity`, `aws_ses_domain_identity`, `aws_ses_email_identity` | The emails sent in a month, counted once for each recipient, and GB of attachments. `attachment_gb` is priced only when stated, `emails` has no fallback |
| `emails` | `aws_sesv2_dedicated_ip_pool`, `aws_sesv2_account_vdm_attributes`, `aws_sesv2_tenant`, `aws_sesv2_multi_region_endpoint` | The emails of a month that go through it, counted once for each recipient. The identity they come from states them too. No fallback |
| `emails_received`, `mail_chunks` | `aws_ses_receipt_rule` | The emails received in a month, and the full chunks of 256 KB in them. `mail_chunks` is priced only when stated, `emails_received` has no fallback |
| `images_scanned`, `image_rescans` | `aws_ecr_registry_scanning_configuration` | The images scanned for the first time in a month, and the scans of images scanned before. `image_rescans` is priced only when stated, `images_scanned` has no fallback |
| `replicated_gb`, `replicated_to` | `aws_ecr_replication_configuration`, `aws_s3_bucket_replication_configuration` | GB copied in a month, to each destination for images, and for a bucket the Region of the other one. `replicated_to` is the Region of the bucket when not stated, `replicated_gb` has no fallback |
| `storage_gb` | `aws_ecrpublic_repository`, `aws_s3_directory_bucket` | GB kept on average in a month. No fallback |
| `objects_listed` | `aws_s3_bucket_inventory` | The objects all the lists of a month name. No fallback |
| `objects_monitored` | `aws_s3_bucket_analytics_configuration`, `aws_s3control_storage_lens_configuration` | The objects watched over the month. No fallback |
| `pod_vcpus`            | `google_container_cluster` | The vCPUs an Autopilot cluster's general-purpose pods request, on average over the month. No fallback |
| `metrics` | `aws_s3_bucket_metric` | The request metrics the filter sends. 16 when not stated |
| `updates`, `objects` | `aws_s3_bucket_metadata_configuration` | The changes written to the metadata tables in a month, and the objects of the live inventory table. `objects` is priced only when stated and above a billion, `updates` has no fallback |
| `accelerated_in_gb`, `accelerated_in_elsewhere_gb`, `accelerated_out_gb` | `aws_s3_bucket_accelerate_configuration` | GB uploaded in a month through edge locations in the United States, Europe and Japan, GB uploaded through others, and GB downloaded. `accelerated_in_elsewhere_gb` is priced only when stated, the others have no fallback |
| `write_requests`, `read_requests`, `upload_gb`, `retrieval_gb` | `aws_s3_directory_bucket` | The requests of a month that write, copy or list, all others, and GB they write and read. Priced only when stated |
| `data_access_requests` | `aws_s3control_access_grants_instance` | The requests for credentials in a month. No fallback |
| `vcpus` | `aws_db_proxy_target` | The vCPUs of the instances behind the proxy, all added up. Read from the plan when it holds the database, and needed when it does not |
| `acu_hours` | `aws_db_proxy_target` | Aurora capacity unit-hours that the Serverless v2 instances behind the proxy use in a month. 8 for each hour when not stated, the least AWS bills |
| `data_processed_gb`, `availability_zones` | `aws_db_proxy_endpoint` | GB the endpoint processes in a month, and its zones when the plan does not tell its subnets. No fallback |
| `storage_gb` | `aws_db_snapshot`, `aws_db_snapshot_copy`, `aws_db_cluster_snapshot`, `aws_rds_cluster_snapshot_copy`, `aws_db_instance_automated_backups_replication`, `aws_docdb_cluster_snapshot`, `aws_neptune_cluster_snapshot`, `aws_memorydb_snapshot`, `aws_redshift_cluster_snapshot`, `aws_redshiftserverless_snapshot` | GB of the snapshot or the copy that are billed on average in a month. Leave out what the database already states as `backup_storage_gb` or `snapshot_gb`. No fallback |
| `copied_gb`, `storage_gb` | `aws_redshift_snapshot_copy` | GB copied to the other Region in a month, and GB of manual snapshots kept there. `storage_gb` is priced only when stated, `copied_gb` has no fallback |
| `exported_gb` | `aws_rds_export_task` | GB of the snapshot. AWS bills the whole of it when the task exports a part. No fallback |
| `replicated_gb` | `aws_msk_replicator` | GB the replicator copies in a month, metadata included. No fallback |
| `dpus`, `storage_gb`, `recovery_storage_gb` | `aws_dsql_cluster` | DPUs used in a month, which CloudWatch states as `TotalDPU`, and GB of data and of point-in-time recovery kept on average. No fallback. |
| `workers` | `aws_mskconnect_connector` | The workers a connector with autoscaling runs on average in a month. Without it, `min_worker_count`, at `defaulted_attribute` |
| `storage_gb` | `aws_efs_file_system` | GB in Standard or One Zone storage on average in a month. No fallback for the storage. Without it, provisioned throughput is priced whole, at `defaulted_attribute` |
| `infrequent_access_gb`, `archive_gb` | `aws_efs_file_system` | GB in each class on average in a month, a file under 128 KB counted as one of 128 KB. No fallback |
| `read_gb`, `written_gb` | `aws_efs_file_system` | GB read and written in a month with elastic throughput. No fallback |
| `infrequent_access_read_gb`, `infrequent_access_moved_gb`, `archive_read_gb`, `archive_moved_gb` | `aws_efs_file_system` | GB read from each class and moved to it in a month. Not priced unless stated |
| `backup_gb` | `aws_efs_file_system` | GB of its backups that AWS Backup keeps on average in a month. No fallback for a file system with a backup policy, and not priced on another unless stated. |
| `backup_storage_gb` | `aws_fsx_windows_file_system`, `aws_fsx_ontap_file_system`, `aws_fsx_openzfs_file_system`, `aws_fsx_lustre_file_system` | GB of backups kept on average in a month. No fallback |
| `storage_gb` | `aws_fsx_backup` | GB the backup holds on average in a month: what changed since the backup before it. Leave it out of the file system's `backup_storage_gb`. No fallback |
| `storage_gb`, `replicated_gb` | `aws_efs_replication_configuration` | GB a replica holds on average in a month, when the replication creates it, and GB the replication sends in a month. No fallback |
| `capacity_pool_gb`, `capacity_pool_reads`, `capacity_pool_writes` | `aws_fsx_ontap_file_system` | GB in the capacity pool on average, and its reads and writes in a month. No fallback for the storage, and requests are not priced unless stated |
| `frequent_access_gb`, `infrequent_access_gb`, `archive_instant_access_gb` | `aws_fsx_openzfs_file_system`, `aws_fsx_lustre_file_system` | GB in each tier of Intelligent-Tiering on average in a month, whole numbers. No fallback |
| `read_requests`, `write_requests` | `aws_fsx_openzfs_file_system`, `aws_fsx_lustre_file_system` | Reads of Intelligent-Tiering storage and writes to it in a month. No fallback |
| `requests` | `aws_api_gateway_rest_api`, `aws_apigatewayv2_api` | Calls to a REST or an HTTP API a month. An HTTP API counts each 512 KB of a call as one. No fallback |
| `load_balancers` | `aws_lb_trust_store` | The load balancers whose listeners use the trust store. Without it, the listeners of the plan are counted. |
| `messages`, `connection_minutes` | `aws_apigatewayv2_api` | Messages a WebSocket API sends and receives in a month, each 32 KB counted as one, and the minutes clients are connected to it, added up over all of them. No fallback |
| `data_processed_gb` | `aws_vpn_connection`, `aws_vpn_concentrator` | GB a month sent to the transit gateway. No fallback |
| `connection_hours` | `aws_ec2_client_vpn_endpoint` | The hours clients are connected in a month, added over all of them: 20 people for 88 hours each are `1760`. No fallback |
| `ebs_backup_gb`, `efs_backup_gb`, `efs_cold_backup_gb`, `s3_backup_gb`, `dynamodb_backup_gb`, `dynamodb_cold_backup_gb` | `aws_backup_vault`, `aws_backup_logically_air_gapped_vault` | GB of backups the vault keeps on average in a month, by the service they are of and in warm or cold storage. No fallback: with none of them the vault is named as not priced. State the backups of an EFS file system on it or on the vault, not on both |
| `rds_backup_gb`, `aurora_backup_gb` | `aws_backup_logically_air_gapped_vault` | The same for RDS instances and Aurora clusters |
| `evaluations` | `aws_backup_framework` | The times a month a resource is evaluated against a control. No fallback |
| `tested_backups` | `aws_backup_restore_testing_plan` | The backups restored a month to test them. No fallback |
| `state_transitions` | `aws_sfn_state_machine` | State transitions a month of a standard workflow, over all of its runs. No fallback |
| `requests`, `average_duration_ms`, `memory_mb` | `aws_sfn_state_machine` | Runs a month of an express workflow, how long one is billed for on average, in milliseconds, and the memory it is billed for, in MB. No fallback for the first two. Without `memory_mb` a run is priced at 64 MB, the least AWS bills |
| `data_processed_gb`, `threat_protection_gb` | `aws_networkfirewall_firewall` | GB a month the firewall processes over all of its endpoints, and the part of it that active threat defense inspects. No fallback for the first, and the second is not priced unless stated |
| `requests`, `capacity_units` | `aws_wafv2_web_acl` | Requests a month the web ACL inspects, and the WCUs it uses, which AWS shows on it. No fallback for the requests. Without `capacity_units` they are priced at 1,500 WCUs, the most the base price covers |
| `bot_control_requests`, `targeted_bot_control_requests`, `fraud_control_requests`, `ddos_protection_requests`, `captcha_attempts`, `challenges` | `aws_wafv2_web_acl` | Requests a month that each paid rule group inspects, CAPTCHA puzzles completed and challenge pages served. No fallback for a rule group the web ACL has, and the rest is not priced unless stated |
| `web_acls` | `aws_wafv2_rule_group` | The web ACLs that have the rule group, when the plan does not hold them. No fallback |
| `requests` | `aws_kms_key`, `aws_kms_external_key`, `aws_kms_replica_key`, `aws_kms_replica_external_key`, `aws_secretsmanager_secret`, `aws_sqs_queue`, `aws_sns_topic` | Requests a month to the key, secret or queue, or messages published to the topic. SQS and a standard SNS topic count each 64 KB of a message as one. No fallback |
| `key_rotations` | `aws_kms_key`, `aws_kms_replica_key` | How many times the key has rotated so far, `0` for a new one. AWS charges for the first two alone. No fallback |
| `storage_gb` | `aws_ecr_repository` | GB of images the repository keeps on average in a month. No fallback |
| `archive_storage_gb`, `archive_retrieval_gb` | `aws_ecr_repository` | GB of images kept in the archive storage class, and GB a month restored from it. Not priced unless stated |
| `fair_requests` | `aws_sqs_queue` | Those of a standard queue's requests that carry a message group id. Not priced unless stated |
| `http_deliveries`, `email_deliveries`, `firehose_deliveries` | `aws_sns_topic` | Messages a standard topic delivers each way in a month. Not priced unless stated |
| `scanned_gb`, `audit_report_gb` | `aws_sns_topic_data_protection_policy` | GB of messages the policy scans in a month, each counted as at least 1 KB, and GB of audit reports it writes. No fallback. |
| `published_gb`, `subscription_messages`, `delivered_gb` | `aws_sns_topic` | GB a month published to a FIFO topic, and the messages and GB it delivers. No fallback |
| `archived_gb`, `archive_processed_gb` | `aws_sns_topic` | GB a FIFO topic's archive keeps on average, and GB a month written to it. No fallback |
| `queries` | `aws_route53_zone` | DNS queries a month to a public zone, without those to alias records of AWS resources, which cost nothing. No fallback |
| `latency_queries`, `geo_queries` | `aws_route53_zone` | Queries a month to records routed by latency and by geolocation. Not priced unless stated |
| `endpoint` | `aws_route53_health_check` | Whether what is checked runs on AWS: `aws`, the fallback, or `other` |
| `accelerated_gb` | `aws_globalaccelerator_accelerator`, `aws_globalaccelerator_custom_routing_accelerator`, `aws_vpn_connection` | GB a month through the accelerator, or an accelerated connection, in the direction that carries more. No fallback |
| `endpoint_location`, `client_location` | The same | Where the endpoints run and where most clients are, or the two ends of an accelerated connection, AWS's first: `NA`, `EU`, `AP` for the rest of Asia Pacific, `AU`, `IN`, `KR`, `ME`, `SA` or `ZA`. The endpoints' fallback is the place of the resource's Region, and the clients' is the endpoints'. |
| `viewer_location` | `aws_cloudfront_distribution` | Where most viewers are: `US`, the fallback, `CA`, `EU`, `JP`, `AU`, `AP` for the rest of Asia Pacific, `IN`, `SA`, `ME` or `ZA` |
| `internet_egress_gb`, `https_requests` | `aws_cloudfront_distribution` | GB a month sent to viewers, and HTTPS requests from them. AWS gives each account 1 TB and 10 million requests a month free, and the estimate takes nothing off for them. No fallback |
| `invocations`, `key_value_reads` | `aws_cloudfront_function` | The times the function runs, and its reads from its key value store, in a month. No fallback |
| `http_requests`, `origin_upload_gb`, `invalidation_paths` | `aws_cloudfront_distribution` | HTTP requests, GB sent to the origins and paths invalidated in a month. Not priced unless stated |
| `metrics_analyzed` | `aws_cloudwatch_metric_alarm` | The metrics a Metrics Insights query alarm reads, on average in a month. No fallback |
| `ingested_gb` | `aws_cloudwatch_log_group` | GB of log data your own systems send to the group in a month, before compression. No fallback |
| `stored_gb` | `aws_cloudwatch_log_group` | GB of log data the group keeps on average in a month, as CloudWatch compresses it. No fallback |
| `storage_gb`           | `aws_rds_cluster` | GB a month an Aurora cluster stores, which Aurora bills by use. No fallback |
| `acu_hours`            | `aws_rds_cluster_instance` | Aurora capacity unit-hours a Serverless v2 instance uses in a month. No fallback |
| `transactions`         | `azurerm_managed_disk` | Billable transactions a month of a Standard SSD or HDD disk, such as `2000000`. No fallback |
| `os_disk_transactions` | `azurerm_linux_virtual_machine`, `azurerm_windows_virtual_machine`, `azurerm_virtual_machine` | Billable transactions a month of a Standard SSD or HDD OS disk. No fallback |
| `data_processed_gb`    | `azurerm_lb`, `azurerm_nat_gateway`, `azurerm_firewall`, `azurerm_kubernetes_cluster`, `azurerm_kubernetes_automatic_cluster` | GB a month the load balancer, gateway or firewall processes, or the load balancer or NAT gateway of the cluster. No fallback |
| `data_in_gb`, `data_out_gb` | `azurerm_private_endpoint` | GB a month read from the service through the endpoint, and GB written to it. No fallback |
| `capacity_units`       | `azurerm_application_gateway` | The capacity units the gateway uses in an average hour, a whole number. The units it reserves unless given; a gateway that reserves none has no fallback |
| `nodes`                | `azurerm_kubernetes_cluster`, `azurerm_kubernetes_cluster_node_pool` | The nodes a pool that scales runs on average in a month. `min_count` unless given; a pool whose `min_count` is 0 has no fallback |
| `egress_public_ips`    | `azurerm_kubernetes_cluster` | The public IPs AKS creates for the cluster's egress. The plan's `managed_outbound_ip_count`, else 1, unless given |
| `load_balancer_rules`  | `azurerm_kubernetes_cluster` | The rules of the cluster's load balancer: the outbound rule of its egress and those of its Kubernetes services of type LoadBalancer together. The first five are in the estimate without it. No fallback. |
| `transactions`, `scanned_gb` | `azurerm_security_center_storage_defender` | The transactions of the storage account a month, of which those past 73 million are charged, and the GB that malware scanning reads. No fallback |
| `backup_storage_gb`    | `azurerm_postgresql_flexible_server`, `azurerm_mysql_flexible_server`, `azurerm_mssql_database` | GB a month of backups past the free amount, for a SQL database its maximum data size. No fallback |
| `io_requests`          | `azurerm_mysql_flexible_server` | IO requests a month of a server with autoscale IOPS. No fallback |
| `instances`            | `azurerm_linux_virtual_machine_scale_set`, `azurerm_windows_virtual_machine_scale_set`, `azurerm_orchestrated_virtual_machine_scale_set`, `azurerm_service_plan` | The VMs an autoscaled scale set, or the instances an App Service plan that scales, runs on average in a month. The minimum of the autoscale setting's first profile unless given |
| `executions`, `execution_gb_seconds` | `azurerm_service_plan` | Executions a month of the functions on a Consumption or Flex Consumption plan, and their memory by the second they run. No fallback |
| `active_replica_seconds` | `azurerm_container_app`, `azurerm_container_app_job` | The seconds a month the replicas are active, added up over all of them. An app's minimum replicas are priced at the idle rate for the rest of the month. No fallback |
| `extra_instance_hours` | `azurerm_container_app_environment` | The hours a month of the instances beyond the minimum of its one dedicated profile, added up over them. No fallback |
| `requests` | `azurerm_container_app` | The requests a month from outside the environment. No fallback |
| `run_seconds`          | `azurerm_container_group` | The seconds a month a group runs whose `restart_policy` is `OnFailure` or `Never`. No fallback. |
| `samples_ingested`, `samples_processed`, `query_samples` | `azurerm_monitor_workspace` | The metric samples a month the workspace takes in, those Azure counts as processed, and those that queries, dashboards and Prometheus rules read. No fallback. |
| `queries`              | `Microsoft.Network/dnsResolverPolicies` | The DNS queries a month from the networks linked to the policy, once it has a rule. No fallback. |
| `domain_count`         | `Microsoft.Network/dnsResolverDomainLists` | The domains of a list whose body does not tell them, as one filled from a file. No fallback. |
| `queries`              | `azurerm_traffic_manager_profile` | The DNS queries a month the profile answers. No fallback. |
| `api_requests` | `azurerm_api_management` | The API requests a month in every region, on the Consumption tier and on Basic v2 and Standard v2, which include 10 and 50 million. No fallback |
| `autoscale_ru_per_second` | The `azurerm_cosmosdb_` types with `autoscale_settings` | The highest RU/s of each hour, on average over the hours of the month. No fallback. A tenth of the maximum is priced without it |
| `request_units` | `azurerm_cosmosdb_account` | The request units a serverless account uses in a month. No fallback |
| `built_in_actions`, `standard_connector_actions`, `enterprise_connector_actions`, `retained_gb` | `azurerm_logic_app_workflow` | The triggers and actions the workflow runs in a month, by kind, each pass of a loop counted, and the GB its run history holds on average. No fallback |
| `standard_connector_calls`, `enterprise_connector_calls` | `azurerm_logic_app_standard` | The calls the app makes to managed connectors in a month. No fallback |
| `operations`, `brokered_connections` | `azurerm_servicebus_namespace` | The operations of the namespace in a month, and the AMQP connections open to a Standard namespace on average. No fallback |
| `ingress_events` | `azurerm_eventhub_namespace` | The events sent to a Basic or Standard namespace in a month, one for each 64 KB of an event. No fallback |
| `throughput_units` | `azurerm_eventhub_namespace` with `auto_inflate_enabled` | The throughput units it holds on average. The units it starts with |
| `extended_retention_gb` | `azurerm_eventhub_namespace` on the Premium tier, `azurerm_eventhub_cluster` | The GB kept past the storage the units include, on average over the month. No fallback |
| `p2s_connections` | `azurerm_virtual_network_gateway` with `vpn_client_configuration` | The point-to-site connections open on average over the month, the 128 the gateway includes counted, a whole number. No fallback. |
| `routing_units`        | `azurerm_virtual_hub` | The routing infrastructure units the hub runs on average, a whole number, the two it starts with counted. The fewest it keeps, when it is not stated. |
| `processed_gb`         | `azurerm_virtual_hub` | The GB a month its router passes from one virtual network to another. No fallback. |
| `received_gb`, `sent_gb` | `azurerm_virtual_network_peering`, `azurerm_virtual_hub_connection` | The GB a month the network receives and sends through the peering or the connection. No fallback. |
| `outbound_gb`          | `azurerm_express_route_circuit` | The GB a month a circuit with the metered plan takes out of Azure. No fallback. |
| `internet_egress_gb`   | `azurerm_bastion_host` | The GB a month the host sends to those who connect through it. No fallback. |
| `protected_ips`        | `azurerm_network_ddos_protection_plan` | The public addresses the plan protects in every subscription that uses it, on average over the month, a whole number. No fallback. |
| `bandwidth_overage_gb` | `azurerm_static_web_app` | The GB a month the app sends past the 100 GB its subscription has free. No fallback. |
| `requests`, `outbound_gb`, `origin_gb` | `azurerm_cdn_frontdoor_profile` | The requests a month that clients send to the profile, the GB a month it sends to them, and the GB a month it sends to its origins. No fallback. |
| `overage_requests`     | `azurerm_app_configuration` | The requests a month past those the store's tier holds each day. No fallback. |
| `replica_overage_requests` | `azurerm_app_configuration` | The requests a month that each replica answers past those its tier holds each day. No fallback. |
| `messages_past_quota`  | `azurerm_signalr_service`, `azurerm_web_pubsub`, `azurerm_web_pubsub_socketio` | The outbound messages a month, each 2 KB counted as one, past those the units have free each day. No fallback. |
| `units`                | `azurerm_signalr_service`, `azurerm_web_pubsub`, `azurerm_web_pubsub_socketio`, `azurerm_servicebus_namespace`, `azurerm_api_management` | The units a service that scales by itself runs on average over the month. The minimum of its autoscale setting unless given. |
| `activity_runs`        | `azurerm_data_factory`, `azurerm_data_factory_integration_runtime_azure`, `azurerm_data_factory_integration_runtime_self_hosted` | The activity runs a month of the pipelines that use the runtime. A factory's usage stands for the runtime every factory has. No fallback. |
| `copy_diu_hours`       | `azurerm_data_factory`, `azurerm_data_factory_integration_runtime_azure` | The hours a month that copy activities run, times the data integration units each uses. No fallback. |
| `copy_hours`           | `azurerm_data_factory_integration_runtime_self_hosted` | The hours a month that copy activities run on the runtime. No fallback. |
| `pipeline_activity_hours` | `azurerm_data_factory`, `azurerm_data_factory_integration_runtime_azure`, `azurerm_data_factory_integration_runtime_self_hosted` | The hours a month that activities such as Lookup and Get Metadata run. No fallback. |
| `external_activity_hours` | `azurerm_data_factory`, `azurerm_data_factory_integration_runtime_azure`, `azurerm_data_factory_integration_runtime_self_hosted` | The hours a month that activities of other services run, such as a Databricks notebook. No fallback. |
| `data_flow_vcore_hours` | `azurerm_data_factory`, `azurerm_data_factory_integration_runtime_azure` | The vCore-hours a month of the clusters that run data flows. No fallback. |
| `running_hours`        | `azurerm_data_factory_integration_runtime_azure_ssis` | The hours a month the runtime is started. No fallback. |
| `collected_gb_past_free` | `azurerm_network_watcher_flow_log` | The GB of logs a month the flow log collects, past the 5 GB its subscription has free. No fallback. |
| `analytics_gb`         | `azurerm_network_watcher_flow_log` | The GB of logs a month that traffic analytics processes. No fallback. |
| `virtual_networks`, `managed_ips` | `azurerm_network_manager` | The virtual networks the manager's configurations are deployed to, and the addresses in use in the networks its pools manage, both on average over the month. No fallback. |
| `reachability_analyses` | `azurerm_network_manager` | The analyses its verifier workspaces run in a month. No fallback. |
| `operations`           | `azurerm_iothub_dps` | The billable operations a month, such as the registrations of devices. No fallback. |
| `active_users`         | `azurerm_dashboard_grafana` | The people who use the workspace in a month and no other workspace of its subscription. No fallback. |
| `semantic_queries`     | `azurerm_search_service` | The queries a month the semantic ranker ranks, a whole number, the free 1,000 included. No fallback. |
| `job_minutes_past_free` | `azurerm_automation_account` | The minutes a month its runbooks run, past the 500 its subscription has free. No fallback. |
| `watcher_hours_past_free` | `azurerm_automation_account` | The hours a month its watchers run, past the 744 Azure has free. No fallback. |
| `zone`                 | `azurerm_express_route_circuit`, `azurerm_express_route_port` | The price zone of the peering location, a whole number from 1 to 4, for a port, a circuit on a port and a place Microsoft's list does not name. No fallback. |
| `p2s_connections`      | `azurerm_point_to_site_vpn_gateway` | The users connected to the gateway, on average over every hour of the month. No fallback. |
| `scale_units` | `azurerm_virtual_network_gateway` of the `ErGwScale` SKU that scales | The scale units it runs on average over the month. `minimum_scale_unit` unless given. |
| `always_ready_executions`, `always_ready_gb_seconds` | `azurerm_function_app_flex_consumption` | The same for what always ready instances serve. No fallback |
| `internet_egress_gb`   | `azurerm_linux_virtual_machine`, `azurerm_windows_virtual_machine`, `azurerm_virtual_machine`, `azurerm_linux_virtual_machine_scale_set`, `azurerm_windows_virtual_machine_scale_set`, `azurerm_orchestrated_virtual_machine_scale_set`, `azurerm_kubernetes_cluster`, `azurerm_service_plan` | The GB a month the VM sends to the internet, or the scale set's VMs, the cluster's node pools or the plan's apps together, through a load balancer or gateway or not. Priced from Azure's tier that starts at 100 GB a month. No fallback |
| `cross_region_gb`, `cross_region_to` | As for `internet_egress_gb` | The GB a month it sends to another region, and that region, such as `northeurope`. Azure charges the sender alone, at one price to a region of its own continent and another to any other continent, so one key without the other prices nothing. A build with `--for-plan` and the usage file reads the prices; one with `--region` needs the name of the sender's continent, such as `Europe`, or `Intercontinental`. No fallback |
| `vcore_hours`          | `azurerm_mssql_database` | vCore-hours a serverless database is billed in a month. With auto-pause off, `min_capacity` for every hour unless given; else no fallback |
| `ltr_backup_gb`        | `azurerm_mssql_database` | GB a month of long-term retention backups. No fallback |
| `backup_gb_past_free`  | `azurerm_mssql_managed_instance` | GB of backups for a restore to a point in time, kept on average in a month past the size of the storage. No fallback. |
| `long_term_backup_gb`  | `azurerm_mssql_managed_instance` | GB of long-term retention backups kept on average in a month. No fallback. |
| `protected_gb`         | `azurerm_backup_protected_vm`, `azurerm_backup_container_storage_account`, `azurerm_data_protection_backup_instance_blob_storage`, `azurerm_data_protection_backup_instance_data_lake_storage`, `azurerm_data_protection_backup_instance_postgresql_flexible_server`, `azurerm_data_protection_backup_instance_cosmosdb_account` | GB of what is backed up, a whole number: of a virtual machine the space its disks use, of a storage account the shares backed up by snapshots alone, or the data. No fallback. |
| `vaulted_gb`           | `azurerm_backup_container_storage_account` | GB of the shares of the account that are backed up into the vault, a whole number. Named as not priced when it is not stated. |
| `backup_gb`            | `azurerm_backup_protected_vm`, `azurerm_backup_container_storage_account`, `azurerm_data_protection_backup_instance_blob_storage`, `azurerm_data_protection_backup_instance_data_lake_storage`, `azurerm_data_protection_backup_instance_postgresql_flexible_server`, `azurerm_data_protection_backup_instance_cosmosdb_account`, `azurerm_data_protection_backup_instance_kubernetes_cluster` | GB of backups the vault keeps on average in a month. No fallback. |
| `snapshot_gb`          | `azurerm_snapshot`, `azurerm_backup_protected_vm`, `azurerm_data_protection_backup_instance_disk`, `azurerm_data_protection_backup_instance_kubernetes_cluster` | GB of snapshots kept on average in a month. No fallback. |
| `namespaces`           | `azurerm_data_protection_backup_instance_kubernetes_cluster` | The namespaces of the cluster that are backed up. No fallback. |
| `write_operations`     | `azurerm_data_protection_backup_instance_blob_storage`, `azurerm_data_protection_backup_instance_data_lake_storage` | The writes a month Azure Backup makes to the vault. No fallback. |
| `storage_gb`           | `azurerm_container_registry`, `azurerm_cosmosdb_account`, `azurerm_mssql_database`, `azurerm_storage_account`, `azurerm_storage_share` | GB a month a registry keeps, a Cosmos DB account keeps in one region, a Hyperscale database allocates, or an account's blobs or a Standard share hold. No fallback |
| `write_operations`, `read_operations`, `list_operations`, `other_operations` | `azurerm_storage_account`, `azurerm_storage_share` | Operations of each kind in a month, such as `3000000`, priced by the 10,000. No fallback |
| `data_retrieval_gb`    | `azurerm_storage_account`, `azurerm_storage_share` | GB a month read from a Cool or Cold account, or a Cool share. No fallback |
| `operations`, `advanced_key_operations` | `azurerm_key_vault` | Requests a month for secrets, certificates and RSA 2048-bit keys, and operations a month with larger RSA and elliptic-curve keys, priced by the 10,000. No fallback |
| `certificate_renewals`, `key_rotations` | `azurerm_key_vault` | Certificates renewed and keys rotated in a month. No fallback |
| `active_versions`      | `azurerm_key_vault_key` | The versions of a key in an HSM that were used in the last 30 days. 1 unless given |
| `task_vcpu_seconds`    | `azurerm_container_registry` | vCPU-seconds a month of the registry's tasks. No fallback |
| `ingested_gb`, `retained_gb` | `azurerm_log_analytics_workspace` | GB a month the workspace takes in, and GB it keeps past the first 31 days. No fallback |
| `time_series` | `azurerm_monitor_metric_alert`, `azurerm_monitor_scheduled_query_rules_alert_v2`, `azurerm_monitor_scheduled_query_rules_alert` | The time series the rule watches, a whole number: one for each metric of each resource, or for each value of a dimension it splits by. For a query's rule, count the first, which its price includes. For a metric rule, those the plan states unless given; else no fallback. |
| `emails`, `web_hooks` | `azurerm_monitor_action_group` | The emails, and the calls to web hooks, the group sends in a month, each receiver counted. No fallback. |
| `exported_gb` | `azurerm_monitor_diagnostic_setting` | The GB of JSON the setting sends to its storage account in a month, without the categories Azure exports at no charge. No fallback. |
| `running_hours`        | `azurerm_synapse_sql_pool`, `azurerm_kusto_cluster`, `azurerm_stream_analytics_job`, `azurerm_machine_learning_compute_instance` | The hours a month the resource is not paused or stopped. Every hour of the month, when it is not stated. |
| `devices`              | `azurerm_stream_analytics_job` | The devices an Edge job is deployed to. No fallback. |
| `node_hours`           | `azurerm_synapse_spark_pool`, `azurerm_machine_learning_compute_cluster` | The hours a month the nodes run, over all of them. For a cluster that keeps nodes, those for the whole month, when it is not stated. |
| `sql_processed_tb`     | `azurerm_synapse_workspace` | TB a month that queries of the serverless SQL pool read. No fallback. |
| `activity_runs`, `copy_diu_hours`, `pipeline_activity_hours`, `external_activity_hours`, `data_flow_vcore_hours` | `azurerm_synapse_workspace` | What the pipelines of the workspace run in a month, in the units of `azurerm_data_factory`. No fallback. |
| `storage_gb`           | `azurerm_storage_table`, `azurerm_storage_queue` | GB the table or the queue holds on average in a month. No fallback. |
| `write_operations`, `batch_write_operations`, `read_operations`, `scan_operations`, `list_operations`, `delete_operations` | `azurerm_storage_table` | Operations of each kind in a month, priced by the 10,000. A batch counts once. No fallback. |
| `class_1_operations`, `class_2_operations` | `azurerm_storage_queue` | Operations of each class in a month. Azure's page lists which are of which. No fallback. |
| `input_tokens`, `cached_input_tokens`, `output_tokens` | `azurerm_cognitive_deployment` | Tokens a month of the prompts, of the prompts read from the cache, which `input_tokens` leaves out, and of what the model writes. No fallback. |
| `image_gb`             | `azurerm_image`, `azurerm_shared_image_version` | GB the disks of the image have in use, for one replica. A whole number for a version. No fallback. |
| `cool_data_gib`        | `azurerm_netapp_pool` with `cool_access_enabled` | GiB in the cool tier on average in a month, a whole number. All of the pool is priced as data that stays, when it is not stated. |
| `running_hours`        | `azurerm_powerbi_embedded` | The hours a month the capacity is not paused. Every hour of the month, when it is not stated. |
| `all_purpose_dbus`, `jobs_dbus`, `sql_dbus`, `sql_pro_dbus`, `serverless_sql_dbus`, `serverless_jobs_dbus`, `serverless_notebook_dbus` | `azurerm_databricks_workspace` | DBUs a month of each kind of compute. Photon raises how many a cluster uses. No fallback. |
| `mqtt_operations`, `event_operations` | `azurerm_eventgrid_namespace` | Operations of each kind in a month, one for each 64 KB of a message or an event. No fallback. |
| `operations`           | `azurerm_eventgrid_topic`, `azurerm_eventgrid_domain`, `azurerm_eventgrid_system_topic`, `azurerm_eventgrid_event_subscription` | Events taken in, attempts to deliver them and matches of advanced filters in a month, one for each 64 KB of an event. No fallback. |
| `pushes`               | `azurerm_notification_hub_namespace` | Notifications a month, the 10 million included. Azure adds them up over the subscription, and the estimate over the plan. No fallback. |
| `node_hours`           | `azurerm_batch_pool` | The hours a month the dedicated nodes run, over all of them. Those of `fixed_scale` for the whole month, when it is not stated. |
| `instances`            | `azurerm_virtual_machine_scale_set` | The VMs an autoscaled scale set runs on average in a month. The autoscale setting's minimum is priced, when it is not stated. |
| `internet_egress_gb`   | `azurerm_virtual_machine_scale_set` | GB all its VMs send to the internet in a month. No fallback. |
| `cross_region_gb`, `cross_region_to` | `azurerm_virtual_machine_scale_set` | GB all its VMs send to another region in a month, and that region. No fallback. |
| `worker_nodes`         | `azurerm_hdinsight_hadoop_cluster`, `azurerm_hdinsight_spark_cluster`, `azurerm_hdinsight_hbase_cluster`, `azurerm_hdinsight_interactive_query_cluster` | The workers a cluster that scales by itself runs on average in a month. The fewest it scales to or, when it scales by the hours of the day, the count it starts with is priced, when it is not stated. |
| `running_hours`        | `azurerm_fabric_capacity`, `azurerm_analysis_services_server` | The hours a month it is not paused. Every hour of the month, when it is not stated. |
| `premium_messages`     | `azurerm_bot_service_azure_bot`, `azurerm_bot_channels_registration`, `azurerm_bot_web_app` | Messages a month over Direct Line and Web Chat, in both directions. No fallback. |
| `emails`, `email_data_mb` | `azurerm_communication_service` | Emails sent in a month, one for each recipient, and their size in MB over all of them. No fallback. |
| `export_gb`            | `azurerm_log_analytics_data_export_rule` | GB the rule exports in a month, counted as JSON. No fallback. |
| `capacity_units`       | `azurerm_application_load_balancer` | The capacity units used in an average hour. One is 2,500 connections or 2.22 Mbps, whichever needs more. No fallback. |
| `registered_servers`   | `azurerm_storage_sync` | Servers registered, but for those with Software Assurance, which Azure does not charge for. No fallback. |
| `scanned_objects`      | `azurerm_storage_blob_inventory_policy` | Blobs, snapshots, versions and containers looked at in a month, counted again for every report. No fallback. |
| `relay_hours`, `relay_messages` | `azurerm_relay_namespace` | The hours a month its WCF relays are open, over all of them, and their messages, one for each 64 KB. No fallback. |
| `listeners`, `overage_gb` | `azurerm_relay_hybrid_connection` | Listeners connected in an average hour, and GB sent in a month past the 5 GB each has in its price. No fallback. |
| `devices`              | `azurerm_iotcentral_application` | Devices connected, on average over the month, the first two included. No fallback. |
| `overage_messages`     | `azurerm_iotcentral_application` | Messages a month past those the plan has for each device: 400 on `ST0`, 5,000 on `ST1` and 30,000 on `ST2`. No fallback. |
| `operations`, `messages`, `query_units` | `azurerm_digital_twins_instance` | API operations, messages sent to an endpoint, one for each KB, and query units a month. No fallback. |
| `ingested_gb`, `queried_gb` | `azurerm_log_analytics_workspace_table`, `azurerm_log_analytics_workspace_table_custom_log` | GB a month a table on the Basic plan takes in, and GB its queries scan. No fallback. |
| `long_term_gb`         | `azurerm_log_analytics_workspace_table`, `azurerm_log_analytics_workspace_table_custom_log`, `azurerm_log_analytics_workspace_table_microsoft` | GB the table keeps past its interactive retention, on average over the month. No fallback. |
| `size_gb`              | `google_compute_disk`, `google_compute_region_disk` | The GiB of a disk whose size the plan does not state, as one made from a snapshot. No fallback |
| `boot_disk_size_gb`    | `google_compute_instance`, `google_compute_instance_group_manager`, `google_compute_instance_from_template`, `google_compute_region_instance_group_manager` | The GiB of a boot disk whose size the plan does not state. 10 unless given |
| `instance_count`       | `google_compute_instance_group_manager`, `google_compute_region_instance_group_manager` | The VMs a group runs on average in a month, when the plan states no `target_size`. No fallback |
| `internet_egress_gb`   | `google_compute_instance`, `google_compute_instance_group_manager`, `google_compute_instance_from_template`, `google_compute_region_instance_group_manager`, `google_container_node_pool` | The GiB a month the VM, or the group or pool together, sends to the internet. No fallback |
| `internet_egress_to`   | As for `internet_egress_gb` | Where that data goes: `Western Europe`, the fallback, `Eastern Europe`, `Americas`, `Middle East` or `Africa`. The Standard Tier's price does not depend on it |
| `instances` | `google_vpc_access_connector` | The instances the connector runs on average over the month. The fewest it runs unless given. |
| `active_storage_gb`, `long_term_storage_gb` | `google_bigquery_dataset` | The GiB its tables hold on average in a month, in tables and partitions changed in the last 90 days and in the others. Logical bytes, or physical ones when `storage_billing_model` is `PHYSICAL`. No fallback |
| `queried_tb` | `google_bigquery_dataset` | The TiB that on-demand queries read from the dataset in a month. Leave out queries run in a reservation. No fallback |
| `autoscaled_slot_hours` | `google_bigquery_reservation` | The slots autoscaling adds past `slot_capacity` in a month, each times the hours it is held. No fallback |
| `cross_zone_gb` | `aws_instance`, `aws_autoscaling_group`, `aws_eks_node_group`, `aws_ecs_service`, `aws_ecs_task_set`, `aws_nat_gateway`, `aws_lb`, `aws_alb` | GB a month the resource sends to other Availability Zones of its Region. AWS charges the sender and the receiver, so the estimate counts each GB twice, and it belongs on the sender alone. The line of an AWS bill for traffic between zones holds both ends: halve its GB before you state them here. A load balancer takes it when it is a network load balancer. Data exchanged with a database, a cache or an MSK cluster belongs on that, as `client_cross_zone_gb`. No fallback. |
| `cross_region_gb`, `cross_region_to` | Those of `cross_zone_gb`, `aws_elb`, `aws_s3_bucket`, `aws_ecr_repository` | GB a month it sends to another Region, and that Region or Local Zone, such as `eu-west-1`. The price depends on both, so one without the other prices nothing. No fallback. |
| `cross_zone_gb`        | `google_compute_instance`, `google_compute_instance_group_manager`, `google_compute_instance_from_template`, `google_compute_region_instance_group_manager`, `google_container_node_pool` | The GiB a month the VM, or the group or pool together, sends to other zones of its own region. Google charges the sender alone, so state it on the VM the data leaves from. No fallback |
| `cross_region_gb`, `cross_region_to` | As for `cross_zone_gb` | The GiB a month it sends to another region, and that region, such as `us-east4`. The price depends on both regions, so one without the other prices nothing. No fallback |
| `vm_count`, `nat_ip_count`, `data_processed_gb` | `google_compute_router_nat` | The VMs that use the gateway, its addresses when Google picks them, 1 unless given, and the GiB a month it processes. No fallback for the others |
| `inbound_gb`, `outbound_gb` | `google_compute_forwarding_rule` | The GiB a month the load balancer or the endpoint takes in from its clients, and sends to them. No fallback. |
| `proxy_instances` | `google_compute_forwarding_rule`, `google_compute_global_forwarding_rule` | The proxies an internal application load balancer runs for the rule, on average over the month, as a whole number. 3 unless given, and never fewer. |
| `mirrored_gb` | `google_compute_packet_mirroring` | The GiB a month the policy mirrors to its collector. No fallback. |
| `requests` | `google_compute_security_policy`, `google_compute_region_security_policy` | The HTTP requests a month the policy looks at. No fallback. |
| `pod_memory_gb`        | `google_container_cluster` | The GiB of memory an Autopilot cluster's general-purpose pods request, on average over the month. No fallback |
| `storage_gb`, `class_a_operations`, `class_b_operations` | `google_storage_bucket` | The GiB a bucket holds on average, and its operations of each class in a month. No fallback |
| `storage_gb`           | `google_artifact_registry_repository` | The GiB of artifacts the repository stores on average in a month. No fallback |
| `instance_seconds`     | `google_cloud_run_v2_service`, `google_cloud_run_service`, `google_cloudfunctions2_function` | The seconds a month the service's or function's instances are billed for, added up over all of them: the time they handle requests with request-based billing, or the time they run, minimum instances included, with instance-based billing. No fallback |
| `requests`             | `google_cloud_run_v2_service`, `google_cloud_run_service`, `google_cloudfunctions2_function` | The requests a month, for request-based billing. No fallback |
| `instance_seconds`, `requests` | `google_cloudfunctions_function` | The seconds a month the instances handle requests, added up over all of them, and the requests. No fallback. |
| `protected_resources` | `google_compute_project_cloud_armor_tier` | The backend services and buckets the project protects past the two its fee includes. No fallback. |
| `task_seconds`         | `google_cloud_run_v2_job` | The seconds a month the job's tasks run, added up over all tasks and executions. A task that runs less than a minute counts as 60. No fallback |
| `active_versions`      | `google_secret_manager_secret` | The versions the secret holds on average over the month, enabled or disabled, beside those the plan has. No fallback |
| `access_operations`    | `google_secret_manager_secret` | The times a month a version of the secret is read. No fallback |
| `rotations`            | `google_secret_manager_secret` | The rotation notices a month, for a secret with a rotation period. No fallback |
| `active_versions`      | `google_kms_crypto_key` | The versions the key holds on average over the month that are not destroyed. The one version made with the key, when it is not stated |
| `key_operations`       | `google_kms_crypto_key` | The operations a month with the key, such as encrypt, decrypt and sign. No fallback |
| `published_gb`         | `google_pubsub_topic` | GiB published to the topic, or taken from its source, in a month. A request counts for at least 1 KB. No fallback |
| `retained_gb`          | `google_pubsub_topic` | GiB of messages a topic with a retention duration keeps on average in a month. No fallback |
| `delivered_gb`         | `google_pubsub_subscription` | GiB delivered from the subscription in a month, the messages a filter drops included. No fallback |
| `retained_acked_gb`    | `google_pubsub_subscription` | GiB of acknowledged messages the subscription keeps on average, when it retains them. No fallback |
| `backlog_gb`           | `google_pubsub_subscription` | GiB of messages older than a day that wait to be acknowledged, on average. No fallback |
| `transformed_gb`       | `google_pubsub_topic`, `google_pubsub_subscription` | GiB the JavaScript functions process in a month, the larger of what goes in and what comes out. No fallback |
| `operations`           | `google_cloud_tasks_queue` | The API calls and delivery attempts of the queue in a month. Each 32 KB of a task counts as one. No fallback. |
| `internal_steps`       | `google_workflows_workflow` | The steps a month that stay inside Google Cloud, each retry counted. No fallback. |
| `external_steps`       | `google_workflows_workflow` | The steps a month that call an address outside Google Cloud or wait for a callback. No fallback. |
| `events_gb`            | `google_eventarc_trigger`, `google_eventarc_channel` | GiB of events in a month. An event counts for at least 1 KB. No fallback. |
| `events`               | `google_eventarc_message_bus` | The events a month published to the bus. Each 16 KiB of an event counts as one. No fallback. |
| `messages`             | `google_eventarc_pipeline` | The messages a month sent to the pipeline. Each 16 KiB of a message counts as one. No fallback. |
| `transformations`      | `google_eventarc_pipeline` | The messages a month the pipeline changes, or writes in another format. No fallback. |
| `stored_gb`            | `google_logging_*_bucket_config` | GiB of logs streamed into the bucket in a month, without the network logs. No fallback. |
| `network_gb`           | `google_logging_*_bucket_config` | GiB of the logs of VPC flows, firewall rules and Cloud NAT streamed into the bucket in a month. Left out of the estimate, with no line, when it is not stated. |
| `retained_gb`          | `google_logging_*_bucket_config` | GiB of logs older than 30 days the bucket keeps on average, for one with `retention_days` above 30. No fallback. |
| `data_points`          | `google_logging_metric`, `google_monitoring_metric_descriptor` | The points a month written to the time series of the metric. No fallback. |
| `executions`           | `google_monitoring_uptime_check_config` | The times a month a synthetic monitor runs. Once in each period, when it is not stated. |
| `large_key_connections` | `google_certificate_manager_certificate` | The connections a month to load balancers that use the certificate, when its key is RSA-3072 or RSA-4096. Left out of the estimate, with a note on a certificate you upload, when it is not stated. |
| `mtls_connections`     | `google_certificate_manager_trust_config` | The mutual TLS connections a month to the load balancers that check clients against the trust config. No fallback. |
| `certificates`         | `google_privateca_ca_pool` | The certificates the authorities of the pool issue in a month. No fallback. |
| `build_minutes`        | `google_cloudbuild_trigger`, `google_cloudbuild_worker_pool` | The minutes a month the builds of the trigger, or the builds in the pool, run. No fallback. |
| `storage_gb`           | `google_filestore_backup` | The GiB of compressed data the backup stores on average in a month. No fallback. |
| `storage_gb`           | `google_spanner_instance`, `google_bigtable_instance` | The GiB of data the databases or tables hold on average in a month, on SSD for Spanner, counted once whatever the number of replicas or clusters. No fallback. |
| `hdd_storage_gb`       | `google_spanner_instance` | The GiB of data the databases keep on HDD, counted the same way. Not priced unless stated. |
| `processing_units`     | `google_spanner_instance` | The processing units an instance that scales by itself runs on average. A node is 1,000. The least its autoscaling keeps, when it is not stated. |
| `nodes`                | `google_bigtable_instance` | The nodes each cluster that scales by itself runs on average. The least its autoscaling keeps, when it is not stated. |
| `storage_gb`           | `google_alloydb_cluster`, `google_alloydb_backup` | The GiB the databases of the cluster, or the backup, hold on average in a month. No fallback. |
| `backup_storage_gb`    | `google_alloydb_cluster` | The GiB of the cluster's automated and continuous backups, on average in a month. No fallback. |
| `backup_storage_gb`    | `google_memorystore_instance`, `google_redis_cluster` | The GiB of the instance's backups, on average in a month. No fallback. |
| `stored_gb`            | `google_firestore_database` | GiB the database stores with its indexes, on average in a month, past the free 1 GiB for the one free database of a project. No fallback. |
| `document_reads`       | `google_firestore_database` | The documents and index entries read in a month, past the free ones, for the Standard edition. No fallback. |
| `document_writes`      | `google_firestore_database` | The documents written in a month, past the free ones, for the Standard edition. No fallback. |
| `document_deletes`     | `google_firestore_database` | The documents deleted in a month, past the free ones, for the Standard edition. No fallback. |
| `ttl_deletes`          | `google_firestore_database` | The documents a time-to-live policy deletes in a month, for the Standard edition. Left out of the estimate, with no line, when it is not stated. |
| `read_units`           | `google_firestore_database` | The read units of a month, past the free ones, for the Enterprise edition. No fallback. |
| `write_units`          | `google_firestore_database` | The write units of a month, past the free ones, for the Enterprise edition. No fallback. |
| `realtime_units`       | `google_firestore_database` | The units of real-time updates of a month, past the free ones, for the Enterprise edition. Left out of the estimate, with no line, when it is not stated. |
| `backup_gb`            | `google_firestore_database` | GiB of backups kept on average in a month. Left out of the estimate, with no line, when it is not stated. |
| `stored_gb`            | `google_compute_snapshot`, `google_compute_image` | GiB the snapshot stores, compressed, or the archive of the image, on average in a month. No fallback. |
| `stored_gb`            | `google_compute_resource_policy` | GiB all snapshots of the schedule store, compressed, on average in a month, for every disk the policy is attached to. No fallback. |
| `inspected_gb`         | `google_compute_*firewall_policy_rule`, `google_compute_*firewall_policy_with_rules` | GiB in a month that a rule evaluates or sends for inspection. For domain names, countries and lists of threats, only the traffic from and to the internet. No fallback. |
| `standard_gb`          | `google_compute_*firewall_policy_with_rules` | GiB in a month from and to the internet that the rules on domain names, countries or lists of threats evaluate. No fallback. |
| `virtual_machines`     | `google_compute_firewall_policy`, `google_compute_firewall_policy_with_rules` | The VMs the policy applies to, on average in a month. No fallback. |
| `rule_attributes`      | `google_compute_firewall_policy`, `google_compute_firewall_policy_with_rules` | The attributes of all rules of the policy. At most 500, when it is not stated. |
| `instance_seconds`     | `google_cloud_run_v2_worker_pool` | The seconds a month the instances of the pool run, over all of them, with the minimum instances. No fallback. |
| `dcu_hours`            | `google_composer_environment` | The DCU-hours of a month of an environment of Gen 3, for its components and its size together. No fallback. |
| `worker_hours`         | `google_composer_environment` | The hours a month the workers of an environment of Gen 2 run, over all of them, with the ones it always keeps. Named as not priced when it is not stated. |
| `database_gb`          | `google_composer_environment` | GiB of the database's disk, on average in a month. The 10 GiB it starts with, when it is not stated. |
| `cold_tier_gb`         | `google_netapp_storage_pool` | GiB a Premium or Extreme pool with auto-tiering keeps in its cold tier on average over the month, as a whole number. 0 when it is not stated, so all of the pool is priced as hot. |
| `backup_storage_gb`    | `google_netapp_volume`, `google_netapp_backup` | GiB the scheduled backups of the volume, or the backup, keep on average in a month: the first copy, and what changed after it. No fallback. |
| `replicated_gb`        | `google_netapp_volume_replication` | GiB the replication sends in a month, after compression. In the first month that is all the data of the volume. No fallback. |
| `chat_requests`, `playbook_chat_requests`, `voice_seconds`, `playbook_voice_seconds` | `google_dialogflow_cx_agent` | The chat requests and the seconds of audio a month in turns that flows alone answer, and in turns that a playbook, a data store or a generator answers. No fallback. |
| `pages`, `documents` | `google_document_ai_processor` | The pages a text processor reads in a month, and the invoices an invoice processor reads, one for each 10 pages or fewer. No fallback. |
| `queries`, `advanced_answers` | `google_discovery_engine_search_engine` | The queries a month, and those of them that ask for an advanced generative answer. No fallback. |
| `index_gb`             | `google_discovery_engine_data_store` | The GiB of raw data in the index on average. No fallback. |
| `transferred_gb`       | `google_parallelstore_instance` | The GiB that the ImportData and ExportData calls move in a month. No fallback. |
| `job_type`             | `google_dataflow_job`, `google_dataflow_flex_template_job` | `batch` or `streaming`, for a job whose plan does not turn the Streaming Engine on. `batch` when it is not stated. |
| `vcpu_hours`, `memory_gb_hours`, `disk_gb_hours` | `google_dataflow_job`, `google_dataflow_flex_template_job` | The vCPU-hours of the job's workers in a month, over all its runs, and the GiB-hours of their memory and of their standard disks. Dataflow states them for each job. No fallback. |
| `shuffle_gb`, `streaming_gb`, `streaming_compute_units` | `google_dataflow_job`, `google_dataflow_flex_template_job` | The chargeable GiB Dataflow Shuffle handles for a batch job in a month. For a job on the Streaming Engine, the GiB it handles, or its compute units. No fallback. |
| `cdc_gb`, `backfill_gb` | `google_datastream_stream`, `google_database_migration_service_migration_job` | The GiB of changes and the GiB of existing data read from the source in a month. No fallback. |
| `transferred_gb`       | `google_storage_transfer_job` | The GiB that arrive in a month, over all the runs of the job. No fallback. |
| `inspected_gb`, `transformed_gb` | `google_data_loss_prevention_job_trigger` | The GiB the jobs inspect in a month, and the GiB they transform. No fallback. |
| `profiled_gb`          | `google_data_loss_prevention_discovery_config` | The GiB profiled in a month. A large table or bucket counts for 3 TB at the most. 0 when a subscription pays for discovery. No fallback. |
| `active_users`, `federated_active_users` | `google_identity_platform_config` | The accounts that sign in during a month past the first 50,000 of the billing account, and those past the first 50 of the project that do so with OpenID Connect or SAML. No fallback. |
| `assessments`          | `google_recaptcha_enterprise_key` | The assessments made with the key in a month, past the first 100,000 of the organization. No fallback. |
| `test_runs`            | `google_network_management_connectivity_test` | The times the test runs in a month. No fallback. |
| `api_calls`            | `google_endpoints_service` | The calls to the API of the service in a month. No fallback. |
| `storage_gb`, `egress_gb` | `google_sourcerepo_repository` | The GiB the repository holds on average, and the GiB read from it in a month. No fallback. |
| `cache_storage_gb`, `ingested_gb`, `read_gb`, `read_operations` | `google_storage_anywhere_cache` | The GiB the cache keeps on average, the GiB written to it and read from it in a month, and the reads it serves. No fallback. |
| `access_operations`    | `google_parameter_manager_parameter`, `google_parameter_manager_regional_parameter` | The times a version of the parameter is read or rendered in a month. No fallback. |
| `index_shards`         | `google_vertex_ai_index_endpoint_deployed_index` | The shards the index is split into, which is about its size over the shard size. `1` when it is not stated. |
| `built_gb`, `streamed_gb` | `google_vertex_ai_index` | The GiB of vectors the builds of the index read in a month, over all of them, and the GiB streamed into it. No fallback. |
| `serving_replicas`, `online_storage_gb`, `processing_node_hours` | `google_vertex_ai_feature_online_store` | The replicas of an optimized store that run on average, `2` when it is not stated, the GiB a store on Bigtable keeps, and the hours the data processing nodes run in a month. No fallback for the last two. |
| `storage_gb`           | `google_vertex_ai_tensorboard` | The GiB of logs kept on average in a month. No fallback. |
| `hub_data_gb`          | `google_network_connectivity_spoke` | The GiB a VPC network sends to other networks through the hub in a month. No fallback. |
| `processed_gb`         | `google_network_connectivity_regional_endpoint` | The GiB sent to and received from the API in a month. No fallback. |
| `inspected_gb`         | `google_cloud_ids_endpoint` | The GiB of traffic the endpoint inspects in a month. No fallback. |
| `protected_gb`, `backup_gb` | `google_backup_dr_backup_plan_association` | The GiB of the VM's disks together, or of a disk the plan does not hold, and the GiB of backups of a database or a file share. No fallback. |
| `backup_gb`            | `google_backup_dr_backup_vault` | The GiB of backups the vault holds on average in a month. No fallback. |
| `regions`, `extra_deployments` | `google_apigee_environment` | The regions an environment runs in when its instance attachments are not in the plan, `1` when it is not stated, and the proxies and shared flows past the 100 of a Comprehensive environment in each region. No fallback for the last. |
| `standard_calls`, `extensible_calls` | `google_apigee_organization` | The API calls a month that Standard proxies and Extensible proxies take. No fallback. |
| `security_calls`       | `google_apigee_addons_config` | The API calls a month that Advanced API Security reads. No fallback. |
| `analytics_calls`      | `google_apigee_environment_addons_config` | The API calls a month that API Analytics reads. No fallback. |
| `nodes`, `data_processed_gb` | `google_integration_connectors_connection` | The nodes that run on average, and when it is not stated the fewest the plan keeps, or the 2 Google starts with; and the GiB it receives and sends in a month. No fallback for the last. |
| `executions`           | `google_integrations_client` | The integrations run in a month. No fallback. |
| `storage_gb`, `requests`, `complex_requests`, `multi_operation_requests` | `google_healthcare_fhir_store`, `google_healthcare_hl7_v2_store`, `google_healthcare_dicom_store` | The GiB the store keeps on average, with its indexes, and its requests in a month, by kind. No fallback. |
| `image_storage_gb`     | `google_healthcare_dicom_store` | The GiB of DICOM files the store keeps on average. No fallback. |
| `processing_units`, `storage_gb` | `google_spanner_instance_partition` | The processing units a partition that scales by itself runs on average, the fewest its autoscaling keeps when it is not stated, and the GiB it keeps, counted once. No fallback for the last. |
| `external_ip_addresses` | `google_dataproc_cluster` | `all` or `none`, whether the cluster's nodes have external addresses. Read when `internal_ip_only` is not `true`, as the image version of the cluster then decides it. No fallback. |
| `scaled_unit_hours`    | `google_dataproc_metastore_service` | The hours of a scaling factor of 1 a service that scales by itself runs above its least in a month: at a factor of 3 for 10 hours, with a least of 1, 20. No fallback. |
| `long_term_storage_gb` | `google_managed_kafka_cluster` | GiB of the topics kept in tiered storage on average over the month, one replica of each. No fallback. |
| `replicated_gb`        | `google_managed_kafka_cluster` | GiB the brokers copy to other zones in a month. A topic with three replicas copies twice what is produced to it. No fallback. |
| `workstation_hours`    | `google_workstations_workstation_config` | The hours all workstations of the configuration run in a month, added up. No fallback. |
| `processed_gb`         | `google_network_services_gateway` | GiB the web proxy handles in a month. No fallback. |
| `api_calls`            | `google_service_directory_namespace` | The calls to the Service Directory API for the namespace in a month. No fallback. |
| `capacity`             | `google_compute_interconnect_attachment` | The capacity a partner gives an attachment of the type `PARTNER`, as Google writes it, such as `BPS_1G`. No fallback. |
| `namespaces`           | `google_gke_backup_backup_plan` | The namespaces a plan protects that does not list them, without those of the system. No fallback. |
| `backup_gb`            | `google_gke_backup_backup_plan` | GiB of backups kept on average in a month. No fallback. |
| `active_versions`      | `google_secret_manager_regional_secret` | The versions the secret holds on average over the month, beside those the plan has. No fallback. |
| `access_operations`    | `google_secret_manager_regional_secret` | The times a month a version of the secret is read. No fallback. |
| `rotations`            | `google_secret_manager_regional_secret` | The rotation notices a month, for a secret with a rotation period. No fallback. |
| `changed_gb`           | `google_compute_instant_snapshot`, `google_compute_region_instant_snapshot` | GiB that changed on the disk since the snapshot was taken, on average over the month. No fallback. |
| `instance_hours`       | `google_app_engine_standard_app_version`, `google_app_engine_flexible_app_version` | The instance hours a month past those of the instances the plan keeps running. No fallback. |
| `internet_egress_gb`   | `google_app_engine_standard_app_version` | GiB the version sends out in a month. No fallback. |
| `queries`              | `google_dns_managed_zone` | The queries a month the zone answers. No fallback |
| `backup_storage_gb`    | `google_sql_database_instance` | The GiB of backups Cloud SQL keeps, on average over the month. No fallback |

### What changes

A plan that changes or removes resources prices both sides. The first row of each resource states its monthly cost before the change and the change, and a removed resource has rows at zero, [one for each SKU it had](#the-change-at-each-sku), the first of which states both. The comment adds them up: the figure before the change, the change, the parts left out and the rows by quality.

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

Above the agent's table stands one line for each currency, basis, source and period, at most three. When the rows state the cost before the change, the line opens with what the change adds or takes off. It also counts the resources and parts that are left out of the figure.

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

A function has no monthly charge, so the first comment says only [by how much the price of its use moves](#what-a-change-does-to-the-price-of-use). State the use of all of them in [`costroid-usage.yaml`](#the-usage-file) in the repository's root, and the comment says what more memory or another architecture adds a month:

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

The check passes, whatever the pods ask for. No key of `costroid.yml` limits the CPU and the memory or what their room is worth, and no row of them goes to a ledger. What is priced apart from the nodes is an estimate like any other, so [the policy](#the-policy) holds it. On Azure DevOps, and on GitLab with `COSTROID_GATE` set, the report's job shows a warning where nothing limits the change, as it does for any change with no limit.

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
- **A Job, a CronJob and a DaemonSet** cost what they run for, or on how many nodes, and the manifests tell neither. They are left out until [the usage file](#the-usage-file) states `pod_hours` for the first two and `nodes` for the last. Fargate runs no DaemonSet.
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

The note holds a reason from a closed list, the source and the project when `--project` names one. On a pull request whose estimate priced nothing it also holds [what Costroid Platform is told](export.md#an-estimate-that-priced-nothing), which names no resource. The reasons are `no_file`, and the action's own for a plan, which [Price a plan in the action](#price-a-plan-in-the-action) lists. The run's result object beside the rows does not carry it. The report's machine block states it as the last entry of `estimates`, `{"source": "infrastructure", "reason": "no_file"}`, with no amount. The GitLab template keeps `costroid-rows.infrastructure.json` in the agent job's `artifacts`, beside the other two files.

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

### Leave one out

`comment.cheaper_settings` in `costroid.yml` turns them off, all or by address:

```yaml
comment:
  cheaper_settings:
    except:
      - module.db.aws_db_instance.orders
      - module.legacy.*
```

An address without an index, such as `aws_ebs_volume.data`, stands for every instance of the resource. A `*` at the end takes every address that starts with the text before it. `cheaper_settings: false` turns off every offer. The machine block counts what is left out. The same setting turns off the charges a free endpoint would keep away, and nothing counts those.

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

An instance of Aurora or DocumentDB pays for its cluster's version. A pull request that upgrades the cluster ends the cost of its instances, and the comment names them, also where the plan leaves them as they are. The fees of Cloud SQL and GKE are [in the estimate](#what-it-prices), and no opportunity is matched to them yet, because Costroid does not know the ids Google's bill writes for them.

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
