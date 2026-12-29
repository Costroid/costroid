# Find the savings in what already runs

`costroid infra savings` reads a Terraform or OpenTofu state and names the settings that do the same for less. It is one command and one screen. For each setting it says what it saves a month at list price, what to write, and what the next apply does to the resource.

## What leaves your machine

A state holds secrets: database passwords, keys, the user data of your servers. So this comes first.

- The state is read on the machine you run the command on. It is sent nowhere, and no copy of it is saved.
- Costroid asks the public price lists of AWS, Azure and Google Cloud for the prices of a service in a region, such as Amazon RDS in `eu-central-1`. That is all they learn. With [`--prices`](prices.md) the command makes no request at all.
- No error repeats a value of the state, also when the file is cut short or is no state.
- The screen and `--json` hold the addresses of resources, and the settings that cost less with their values, such as `gp2`. `--json` also holds the id your provider gave each of those resources, and such an id can hold your account number. A value the state marks as sensitive is not among them.
- It needs no account with us and no token. For Google Cloud's prices it needs [an API key of your own](infrastructure.md#make-a-google-api-key).

Pipe the state in, as below, and it never becomes a file that someone could commit.

## The first screen

In a directory where `terraform plan` works, run:

```sh
terraform show -json | costroid infra savings -
```

With OpenTofu it is `tofu show -json`. Both read the state from where you keep it, be that S3, HCP Terraform or a file. They need the right to read the state, and none to change anything. Costroid itself needs no right in your cloud.

A state can be read on its own, too:

```sh
terraform state pull | costroid infra savings -
```

`terraform show -json` is the better of the two. It works on a state that OpenTofu encrypts and on one an old Terraform wrote.

## Several states at once

Most companies keep a state for each environment or service. Name one file for each, and the first lines are the sum of all:

```sh
costroid infra savings shop.json network.json
```

```text
9 resources in 2 states. Those with a price cost USD 688.38 a month at list
price.
4 of them have a setting that does the same for less: USD 184.75 a month
together.
A savings plan, a reservation or a discount of your own can already cover a
resource. The saving is then smaller, or none until it ends.

  shop.json: 5 resources, USD 654.16 a month, USD 184.75 less
  network.json: 4 resources, USD 34.22 a month, USD 0.00 less

1. aws_db_instance.orders in shop.json
   Saves   USD 148.80 a month
   Write   engine_version = "15" (now "13.20")
           allow_major_version_upgrade = true
   Keeps   The instance class and the storage stay as they are.
   Now     Pays for Extended Support. Standard support for 15 ends on
           2028-02-29.
   Apply   In the next maintenance window, or at the next apply with
           apply_immediately = true. The database is down while it upgrades.
   Check   The application and any parameter group fit the newer version.
   Page    https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/extended-support-charges.html

2. aws_ebs_volume.data, 2 of them in shop.json
   Saves   USD 32.23 a month
   Write   type = "gp3" (now "gp2")
           iops = 3600
           throughput = 250 (now 0)
   Keeps   It keeps the IOPS and the throughput that gp2 gives at this size.
   Apply   At the next apply, in place. The volume can stay in use. On an
           instance type of a previous generation AWS can need the instance
           stopped or the volume detached.
   Page    https://docs.aws.amazon.com/ebs/latest/userguide/general-purpose.html

3. aws_instance.web in shop.json
   Saves   USD 3.72 a month. It rests on assumed usage
   Write   instance_type = "m5.large" (now "m4.large")
   Keeps   The newer type has the same vCPUs and at least the memory.
   Apply   At the next apply, in place. The instance stops for some minutes and
           starts on other hardware. A public address that is no Elastic IP
           changes.
   First   Install the ENA and NVMe drivers on the instance, and name each file
           system in /etc/fstab by its UUID or label, as AWS asks.
   Page    https://docs.aws.amazon.com/ec2/latest/instancetypes/pg.html

Billed by use, so with no sum:

aws_nat_gateway.main in network.json
   Pays    Data to S3 through it costs USD 0.04 a GB.
   Add     aws_vpc_endpoint with
           service_name = "com.amazonaws.eu-central-1.s3"
           vpc_endpoint_type = "Gateway"
   Why     No state here has a gateway endpoint for S3 in its VPC. Adding one is
           free, and the data then no longer passes the NAT gateway.
   Check   Open connections to S3 break when the endpoint is added.
   Check   A bucket policy that lets a caller in by its public IP address.
   Page    https://docs.aws.amazon.com/vpc/latest/privatelink/vpc-endpoints-s3.html

1 resource is billed by use alone. A state does not hold the use, so no figure
holds its cost. A usage file can state it.
Priced for 2026-12 from price bundle 379f0e4c3e4e71a7. The states stayed on this
machine.
```

The settings that save the most come first. The screen names five, and `--all` names each. This example is priced from an invented price list, as the figures in these pages are.

The states are read together. A NAT gateway in one state and the VPC in another are seen as one network, so an endpoint that is there already is found.

A file made for this holds the secrets of its state. Write it outside the repository, and remove it afterwards.

## Read an entry

| Line | What it says |
| ---- | ------------ |
| `Saves` | What the resources of the entry cost less in a calendar month, with this setting alone. Where the state does not hold a value the price needs, the line says what the figure rests on. |
| `Write` | Every setting to write, together. One the state already has is there when the provider chose it, because another type would then take its own default. |
| `Keeps` | What stays the same. |
| `Now` | What the resource pays for today that ends with the change. |
| `Apply` | When the next `terraform apply` reaches the resource, and what happens to it: whether it stays in use, stops, or waits for its maintenance window. |
| `First` | What you have to do before you apply. |
| `Check` | What to look at, which Costroid cannot see. |
| `Page` | The provider's own page that the setting comes from. |

Costroid changes nothing. You write the setting in your configuration, and `terraform plan` then shows what will happen. For a resource inside a module, set the input of the module that carries it.

Look at the plan before you apply. None of these settings is meant to make Terraform replace the resource. If the plan says that it will, stop and find out why.

### What to look at

Some changes would cost less and can lose data, or need something that a state does not say. They stand under a heading of their own, with the reason and with no figure:

| Resource | Would be | Why there is no figure |
| -------- | -------- | ---------------------- |
| `aws_instance`, `aws_launch_template` with an `i2` type | `i3` | The data on the local disks is lost when the type changes, and a state does not say what they hold ([Amazon EC2](https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/instance-store-lifetime.html)) |
| `aws_instance` with a `gp2` volume in its own `ebs_block_device` | `gp3` | Terraform replaces the instance when that block changes. Change the volume in AWS first, and then write the same in the block ([Amazon EC2](https://docs.aws.amazon.com/AWSEC2/latest/APIReference/API_ModifyVolume.html)) |
| `azurerm_managed_disk` of `Premium_LRS` | `PremiumV2_LRS` | Not every region and zone has Premium SSD v2, and the machine restarts ([Microsoft](https://learn.microsoft.com/en-us/azure/virtual-machines/disks-convert-types)) |
| `azurerm_service_plan` of size `S1` to `S3` or `P1v2` to `P3v2` | Premium v3 | The plan can sit in a deployment without Premium v3, and the app then has to be deployed again ([Microsoft](https://learn.microsoft.com/en-us/azure/app-service/app-service-configure-premium-v3-tier)) |

## What it knows

The rules are the ones of [Cheaper settings](infrastructure.md#cheaper-settings), and so are the prices. On a pull request they are asked only for what it changes. Here they are asked for every resource, and five more of them have a figure for a resource that runs:

- the older `m4`, `c4` and `r4` instances
- the same types in a launch template
- the `gp2` volume of a launch template
- the `gp2` volumes of OpenSearch domains
- the `gp2` volumes of Elasticsearch domains

[Before you take one](infrastructure.md#before-you-take-one) says more on each kind of change.

On a pull request on GitHub, `comment.suggestions: true` also puts one on its line as a suggestion to accept, and an open suggestion holds a merge back where the branch asks for resolved conversations: [Accept one on the line](infrastructure.md#accept-one-on-the-line) says when.

A NAT gateway that carries the data of S3 or DynamoDB gets [the price of a GB](infrastructure.md#data-that-a-free-endpoint-carries) and no sum, because a state does not say how much data goes there.

### What it does not know

- **Your discounts.** Every figure is at list price. A savings plan or a reservation can already cover a resource. The saving is then smaller, or there is none until it ends.
- **What you use.** A state does not hold requests, gigabytes sent or hours that a server was off. Those parts are in no figure. State them in [a usage file](usage-file.md), which `--usage` names.
- **What was not made with Terraform.** A state holds what Terraform manages.
- **Whether a machine is too large.** Costroid compares settings that do the same work. It does not see how busy a resource is.
- **What changed by hand.** The state is as new as the last apply or refresh.

## For an agent or a script

`--json` prints every setting with exact amounts, as one object on one line. A coding agent can open a pull request for each entry from it. This is the object for a state that holds the database above, broken over lines here:

```sh
terraform show -json | costroid infra savings --json - > savings.json
```

```json
{
  "schema": "costroid.savings/0.1",
  "currency": "USD",
  "cost_basis": "estimate",
  "charge_period_start": "2026-12-01T00:00:00Z",
  "charge_period_end": "2027-01-01T00:00:00Z",
  "price_bundle": "379f0e4c3e4e71a7@sha256:102852519fb7119d8210935beba60d45d78520af795b23bbea0e052715235435",
  "resources": {
    "total": 1,
    "priced": 1,
    "billed_by_use": 0,
    "without_charge": 0,
    "unpriced": 0,
    "with_cheaper_setting": 1
  },
  "list_cost": "315.04",
  "list_cost_decrease": "148.8",
  "states": [
    {
      "name": "stdin",
      "resources": {
        "total": 1,
        "priced": 1,
        "billed_by_use": 0,
        "without_charge": 0,
        "unpriced": 0,
        "with_cheaper_setting": 1
      },
      "list_cost": "315.04",
      "list_cost_decrease": "148.8"
    }
  ],
  "cheaper_settings": [
    {
      "state": "stdin",
      "address": "aws_db_instance.orders",
      "instances": 1,
      "rule": "rds_postgres_extended_support",
      "already_runs": true,
      "settings": [
        {
          "path": "engine_version",
          "from": "13.20",
          "to": "15"
        }
      ],
      "page": "https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/extended-support-charges.html",
      "page_read": "2026-12-22",
      "check": [
        "engine_upgrade"
      ],
      "until": "2028-03-01T00:00:00Z",
      "change": {
        "currency": "USD",
        "charge_period_start": "2026-12-01T00:00:00Z",
        "charge_period_end": "2027-01-01T00:00:00Z",
        "cost_basis": "estimate",
        "list_cost_decrease": "148.8",
        "quality": "complete",
        "price_bundle": "379f0e4c3e4e71a7@sha256:102852519fb7119d8210935beba60d45d78520af795b23bbea0e052715235435"
      },
      "in_sum": true,
      "keeps": "The instance class and the storage stay as they are.",
      "apply": {
        "when": "maintenance_window",
        "does": "The database is down while it upgrades.",
        "also": [
          {
            "path": "allow_major_version_upgrade",
            "from": null,
            "to": true
          }
        ],
        "page": "https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/USER_UpgradeDBInstance.Upgrading.html"
      }
    }
  ],
  "look_at": [],
  "avoidable_charges": [],
  "unpriced": [],
  "condition_unknown": 0,
  "to_follow": {
    "as_of": "2026-12-15T12:00:00Z",
    "currency": "USD",
    "entries": [
      {
        "bill_ids": [
          "arn:aws:rds:eu-central-1:123456789012:db:orders"
        ],
        "no_bill_id": null,
        "list_cost_decrease": "148.8",
        "quality": "complete",
        "changes": [
          {
            "address": "aws_db_instance.orders",
            "instances": 1,
            "rule": "rds_postgres_extended_support",
            "settings": [
              {
                "path": "engine_version",
                "from": "13.20",
                "to": "15"
              },
              {
                "path": "allow_major_version_upgrade",
                "from": null,
                "to": true
              }
            ],
            "add": null,
            "page": "https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/extended-support-charges.html",
            "page_read": "2026-12-22"
          }
        ]
      }
    ]
  }
}
```

- `settings` and `apply.also` are the attributes to write, by their paths in the resource. `to` is the value.
- `apply.when` is `at_once`, `maintenance_window` or `new_instances`. The last is for a launch template: only an instance made after the apply has the change.
- `in_sum` is false for a setting that is another way to a saving of the same resource. `list_cost_decrease` at the top holds each resource once, so take it from there and do not add up the entries.
- `look_at` holds the entries with no figure, `avoidable_charges` the charges by use, and `unpriced` each resource that has no price here, with the reason.
- `to_follow` is for a tool that reads your bill. It is described below.
- An amount is text, so that no reader rounds it. None is a saving made.

[The JSON Schema](https://github.com/Costroid/costroid/blob/main/cmd/costroid/testdata/objects/savings.schema.json) describes each field.

### Find a resource on the bill

A saving is real when the bill shows it. For that, `to_follow` names each change by the ids your bill charges it under, so that a tool can read what the resource cost before the change and after it.

- `bill_ids` are whole ids, as `vol-0abc12345def67890` or an ARN. A root volume has another id than its instance, and the nodes of a cache each have their own. [The id on the bill](infrastructure.md#the-id-on-the-bill) lists the forms. Compare them without regard to letter case, and never by a part of one.
- One entry holds everything that is charged under the same ids. The version of an Aurora cluster and the class of its instances are one, because the bill shows one fall for both.
- The volumes that one block makes with `count` or `for_each` are one entry too, where they take the same settings. One edit changes them all.
- `no_bill_id` says why an entry has no id. `form_unknown`: no public page or bill shows how a bill names such a resource, as with Cloud SQL or MemoryDB. `not_in_state`: the state leaves out what the id is made of. `new_resources`: the setting is one of a launch template, and the instances it will reach do not run yet.
- `list_cost_decrease` is what the changes of the entry take off together at list price. It is null for a charge by use.

The list has no name of a state in it, and nothing that is not in the rest of the object but the ids. To see it alone:

```sh
jq .to_follow savings.json
```
