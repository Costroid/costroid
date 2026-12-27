# Build cloud price shards on your own machine

`costroid prices build` reads a cloud provider's public price list and writes it as Parquet shards, one for each service, region and class, beside one table of product attributes for each service and region, with a manifest that states each shard's SHA-256 and where every price came from. `costroid prices verify` checks a bundle against its manifest with no network, and `costroid prices lookup` answers the one price a description matches. Costroid publishes no prices: you build the shards from the provider's own list, and they stay where you build them.

This release builds the list prices of AWS, Azure and Google Cloud. AWS's and Azure's price lists need no account and no key. Google's Cloud Billing Catalog API needs an API key of your own, as [Build Google's prices](#build-googles-prices) describes.

## Build a bundle

```sh
costroid prices build --region eu-central-1,eu-central-1-ist-1 --out prices
```

| Flag | What it does |
| ---- | ------------ |
| `--region REGION` | The region codes to read, comma-separated. Required unless `--for-plan` names a plan: every region of AWS together is several gigabytes. AWS states some prices once for every region, as those of `AmazonRoute53` and `AmazonCloudFront`, and those of `awswaf` for CloudFront, under `aws-other`: name it beside your regions to read them. `--for-plan` adds it by itself |
| `--out DIR` | The directory the bundle goes to |
| `--service NAME` | AWS's service codes to read, comma-separated. Unless given: `AWSAmplify`, `AWSAppRunner`, `AWSAppSync`, `AWSBackup`, `AWSCertificateManager`, `AWSCloudFormation`, `AWSCloudMap`, `AWSCloudTrail`, `AWSCloudWAN`, `AWSCodeArtifact`, `AWSCodeCommit`, `AWSCodePipeline`, `AWSConfig`, `AWSDataTransfer`, `AWSDatabaseMigrationSvc`, `AWSDirectConnect`, `AWSDirectoryService`, `AWSELB`, `AWSEvents`, `AWSFMS`, `AWSGlobalAccelerator`, `AWSGlue`, `AWSLambda`, `AWSNetworkFirewall`, `AWSQueueService`, `AWSSecretsManager`, `AWSSecurityHub`, `AWSShield`, `AWSSystemsManager`, `AWSTransfer`, `AmazonApiGateway`, `AmazonAthena`, `AmazonBedrock`, `AmazonBedrockFoundationModels`, `AmazonCloudFront`, `AmazonCloudWatch`, `AmazonCognito`, `AmazonDAX`, `AmazonDetective`, `AmazonDocDB`, `AmazonDynamoDB`, `AmazonEC2`, `AmazonECR`, `AmazonECRPublic`, `AmazonECS`, `AmazonEFS`, `AmazonEKS`, `AmazonES`, `AmazonElastiCache`, `AmazonFSx`, `AmazonGrafana`, `AmazonGuardDuty`, `AmazonInspectorV2`, `AmazonKinesis`, `AmazonKinesisAnalytics`, `AmazonKinesisFirehose`, `AmazonMQ`, `AmazonMSK`, `AmazonMWAA`, `AmazonMacie`, `AmazonMemoryDB`, `AmazonNeptune`, `AmazonPrometheus`, `AmazonRDS`, `AmazonRedshift`, `AmazonRoute53`, `AmazonS3`, `AmazonSES`, `AmazonSNS`, `AmazonSageMaker`, `AmazonSecurityLake`, `AmazonStates`, `AmazonVPC`, `AuroraDSQL`, `CodeBuild`, `ElasticMapReduce`, `auditmanager`, `awskms`, `awswaf` |
| `--class CLASS` | `ondemand`, `commitment` and `savingsplan`, comma-separated. All three unless given. `commitment` holds Reserved Instance prices, `savingsplan` the rates of Savings Plans. `--class ondemand,commitment` leaves the Savings Plans files out |
| `--sign-key FILE` | A cosign private key that signs the manifest, as [Sign a bundle](#sign-a-bundle) describes |
| `--price-list URL` | A mirror of `https://pricing.us-east-1.amazonaws.com` to read from, laid out as AWS lays it out, of the Azure Retail Prices API, or of the Cloud Billing Catalog API. A build for a plan of several providers names a mirror for each, as `aws=URL,azure=URL,google=URL` |
| `--provider NAME` | `aws` unless given, `azure`, as [Build Azure's prices](#build-azures-prices) describes, or `google`, as [Build Google's prices](#build-googles-prices) describes |
| `--for-plan FILE` | A plan, as `terraform show -json` writes it, or as `infra estimate --plan` reads it, or [a directory of them](infrastructure.md#a-directory-of-plans). Build only the services and places its resources are priced in, as [Build a plan's prices](#build-a-plans-prices) describes |

`build` reads AWS's offer index, then each service's region index, then one CSV file for each service and region. It reads each file once, as a stream, and packs each row as it reads it, so a file of 280 MB never sits in memory whole. A service and region's packed rows are held until its shards are written. `build` reads one region at a time, its Savings Plans files included, and writes that region's shards before it reads the next, so a build holds no more than its largest region. It reads up to four files of a region at a time.

A service that publishes no price list for a region is named, in the table `build` prints and under `absent` in the manifest, and is never priced at zero. On 2026-12-15, AWS's region indexes of `AmazonEKS`, `AWSLambda` and `AmazonCloudWatch` did not list `eu-central-1-ist-1`, the Local Zone in Istanbul, and `AmazonEC2`'s did. `AmazonRDS`'s listed it from its version of 2026-12-15 22:31 UTC, with 288 prices, all of them Single-AZ. A class that a price list holds no price of is named the same way: on 2026-12-15, the EC2 price list of `eu-central-1-ist-1` held no Reserved Instance price. A price list that states one rate code twice the same is read with the price once, and `build` says how many it kept once; one that states it twice with different values is refused, naming both lines. A region that none of the services asked for lists is refused, so a mistyped region stops the build.

The bundle goes to a directory of its own, `DIR/<bundle id>`, whose name is the first 16 hexadecimal digits of a SHA-256 over its shards. `DIR/CURRENT` names it once every file is written. A build that stops, for any reason, leaves no shard and no manifest behind, and `CURRENT` names the bundle it named before. `build` keeps the bundle in use and the one before it. Of an older bundle it removes only the files that bundle's own manifest names, then each of its directories left empty, so a file of yours in `DIR` is never removed.

For `savingsplan`, `build` reads the Savings Plans file of each region from the index each service's offer names: the Compute Savings Plans file for `AmazonEC2`, which also covers Lambda and Fargate, and the Database Savings Plans file for `AmazonRDS`. Each rate goes to the shard of the service and region it discounts, and takes the product attributes of the SKU it discounts, so a rate and the on-demand price it discounts share a `SkuId` and an attribute set. A rate whose SKU the service's own price list does not state is kept with the attributes the rate names, and `build` counts it. A rate for a service or region the build was not asked for is left out and counted. On 2026-12-15, in `eu-central-1`, the Compute Savings Plans file was 280 MB with 775,739 rates, of which 98.2% joined an EC2 SKU. A build of `AmazonEC2` and `AmazonRDS` there took 11 s and wrote 12.4 MB without Savings Plans, and 29 s and 19.6 MB with them. The same build of `eu-central-1` and `us-east-1` together took 63 s, wrote 41.9 MB, and peaked at 806 MB of resident memory.

`--class savingsplan` alone builds `ondemand` too, and says so: a Savings Plans rate takes its product attributes from the on-demand price it discounts.

A build runs under a soft memory limit of 768 MiB, so that the Go runtime collects memory before the heap doubles. When `GOMEMLIMIT` is set, its limit takes the place of 768 MiB. The `eu-central-1` build above peaked at 817 MB of resident memory, and at 1,184 MB with no limit.

When the connection drops, `build` asks for the rest of the file from the byte it stopped at, up to three times, after 1 s, 4 s and 16 s. It asks with the file's ETag, so a file that changed in between ends the build, and its two halves are never joined.

Each price names the file at AWS it was read from, even when `--price-list` names a mirror. The manifest names the mirror beside each file. The same files give the same shards from AWS or from a mirror, in any row order.

## Build a plan's prices

```sh
costroid prices build --for-plan plan.json --out prices
```

`--for-plan` reads the plan through the mappings `costroid infra estimate` prices it with, and builds the on-demand prices of each service in each place a resource is priced in. A subnet of the plan in a Local Zone adds the Local Zone's prices of the services its region needs. A resource whose zone the plan does not know adds the prices of every Local Zone of its region that AWS's index lists for the service, since whether the region has one decides the resource's quality: a bundle built for a plan gives the same rows as a bundle of every place. A plan of Azure resources adds the prices of each service and region they are priced in, from the Retail Prices API, and a plan of more than one provider builds them all into one bundle. A plan of Google resources adds the prices of each service they are priced in, for each region, with the prices Google states once for every region, under `global`; with no key set, the build writes the rest and names what Google needs. Azure states a load balancer's and a NAT gateway's prices once, under the region `Global`, so a plan's build reads them there. Of `Storage`, which also holds the prices of blob storage, a plan's build reads only the products a managed disk is priced from: those whose name holds `Managed Disks`, and `Ultra Disks` and `Azure Premium SSD v2`, asked for in one filter. Microsoft's page on the API shows `contains` in a filter and does not show `or`; on 2026-12-16, in `westeurope`, the API answered that filter with the 200 prices of those products. It takes no `--region`, `--service`, `--class` or `--provider`. `--usage FILE` and `--at TIME` are read as the estimate reads them. A plan with no resource a mapping prices builds nothing: each resource is named, and the command exits 0.

`--cache-key` builds nothing and prints a key that names the release and the prices the plan needs, as `costroid-prices-v1-<release>-3f6c0d1a2b9e8c47`. Two plans that need the same prices have the same key, so a cache that adds the day to it holds one bundle a day for them. A plan with nothing to price prints no key. [`docs/infrastructure.md`](infrastructure.md#price-a-plan-in-the-action) shows the action's cache.

On 2026-12-15, a build of `AWSELB`, `AmazonEC2` and `AmazonEKS` in `eu-central-1` and `eu-central-1-ist-1`, on-demand, from AWS's price list, took 5.75 s, peaked at 446 MB of resident memory and wrote 8.9 MB.

## Build Azure's prices

```sh
costroid prices build --provider azure --region westeurope --out azure-prices
```

On 2026-12-15 a build read `Virtual Machines` from the live API in two regions. In `westeurope` it wrote 18,743 rows in 23 seconds, with 155 MB of resident memory at its peak, and left out 4,346 Dev/Test prices. In `northeurope` it wrote 17,566 rows in 26 seconds, with 152 MB at its peak, and left out 4,107 Dev/Test prices. Both bundles verify. The tests run the build against a local server that answers pages as Microsoft's page on the API describes them, with pages that fail, repeat or come back empty.

`build --provider azure` reads the [Azure Retail Prices API](https://learn.microsoft.com/en-us/rest/api/cost-management/retail-prices/azure-retail-prices) at `https://prices.azure.com/api/retail/prices`, one service and region at a time, filtered by `serviceName` and `armRegionName`. Unless `--service` is given, it reads `Virtual Machines`, the one service name Microsoft's page on the API states. `--service` names any other, as the API's `serviceName` writes it. Service names are case-sensitive. The API states some prices with no region, as the licences of Linux images in `Virtual Machines Licenses`: `--region no-region` reads those, for `build` and `lookup` alike. It states others under a name in the place of a region, such as `Zone 1` for DNS, and `Europe` and `Intercontinental` for data between regions. `--region` takes that name. A service and region with no price is named in the table `build` prints; a build in which no service and region holds a price is refused, as a mistyped name most often is. `--price-list` names a mirror of the API's URL.

The API answers up to 1,000 prices a page. `build` asks for one page a second and proves it read every page: each next-page link must skip exactly the prices read so far, under the same filter and version, and a request past the last page must answer none, or answer 400 or 404. A 400 or 404 to a page that a next-page link named ends the service and region there; to its first page, it stops the build. A page that fails, with 429, a 5xx status or a dropped connection, is asked again after 1, 2 and 4 minutes, or after the wait the API states in `Retry-After`. A page that comes back empty after a full one is asked again the same way, as the API has answered a throttled request with an empty page. A first page that is empty twice is a service and region with no prices, which `build` names.

`build` reads with API version `2023-01-01-preview`, the one version that states Savings Plans rates. When the API refuses that version, `build` reads with `2021-10-01`, writes no `savingsplan` shard, and says so in its table and in the manifest's `note`.

A `Consumption` price goes to `ondemand`. A `Reservation` price goes to `commitment` with `x_CostroidPriceBasis` `term-total`, because Azure states a reservation's price for its whole term, and `PurchaseDurationType` is its `reservationTerm`, a whole number of years such as `1 Year` or `10 Years`. The API does not say how a reservation is paid for. [Microsoft sells each reservation](https://learn.microsoft.com/en-us/azure/cost-management-billing/reservations/prepare-buy-reservation) paid at once or monthly, at the same total, except SUSE Linux and Red Hat reservations, which are paid at once. FOCUS 1.5 writes each way a purchase can be paid as its own price, so each reservation has a row with `PurchasePaymentModel` `All Upfront` and, unless its product name holds `SUSE` or `Red Hat`, one with `No Upfront`, at the same price. `lookup --term 'PurchasePaymentModel=No Upfront'` picks one; a lookup of class `commitment` that names neither is refused, naming the term. A reservation sold by the block, such as one with the unit `100 TB/Month`, has `PricingUnit` `Units`: one unit is one reservation of that block, for the term. Each Savings Plans term of a consumption price goes to `savingsplan`. `DevTestConsumption` prices, which only Dev/Test subscriptions pay, go to no shard, and `build` counts them. A price stated twice the same is kept once and counted; one stated twice with different values stops the build. A price whose shape `build` cannot read, such as one of a new type, with a term not in whole years or in a currency other than USD, goes to no shard: `build` counts it, names the first ten with their meter and reason in its table and in the manifest, and builds the rest. A price's unit is mapped to FOCUS's form, as `1 Hour` to `Hours` and `1 GiB/Month` to `GiB-Months`. A count of operations keeps its count, so the price stays as Azure wrote it: `1K` is `1000 Units`, `10K` is `10000 Units` and `1M` is `1000000 Units`, and a mapping divides its quantity by the count. A unit Costroid does not map, such as `10K/Month`, is kept as written with the reason, and a lookup that reaches it refuses it. `SkuId` is the meter id, and `SkuPriceId` joins the meter, the SKU, the meter name, the price type, the tier, the term and, for a reservation, the payment model. Azure states one storage meter under two meter names at times, as the read operations and the other operations of a blob, each at its own price, so the meter name is part of the id.

## Build Google's prices

```sh
COSTROID_GCP_API_KEY=... costroid prices build --provider google --region europe-west3 --out google-prices
```

`build --provider google` reads Google's [Cloud Billing Catalog API](https://cloud.google.com/billing/v1/how-tos/catalog-api) at `https://cloudbilling.googleapis.com/v1`. The API needs an API key from a Google Cloud project with the Cloud Billing API enabled; [`docs/infrastructure.md`](priced-resources.md#google-cloud) says how to make one. `build` reads it from `COSTROID_GCP_API_KEY` and sends it only in the `X-Goog-Api-Key` request header, never in a URL, as Google's page on API keys advises. It follows no redirect, since a redirect would carry the header to another host. A mirror that `--price-list` names gets the key in the same header, so `build` reads only from an `https` mirror, or an `http` one on the same machine, as `http://127.0.0.1:8080`, and refuses any other before it sends a request. The key is written to no shard, manifest, log line or error, and a reason that names an unread SKU loses it too. With no key, `--provider google` stops before it reads anything and says what it needs.

Unless `--service` is given, `build` reads `Artifact Registry`, `Cloud DNS`, `Cloud Key Management Service (KMS)`, `Cloud Pub/Sub`, `Cloud Run`, `Cloud SQL`, `Cloud Storage`, `Compute Engine`, `Kubernetes Engine`, `Networking` and `Secret Manager`, by the display name the API gives each service. It reads every SKU of a service page by page, 5,000 to a page, one request at a time and at most one a second, well under the API's quota of 300 a minute for a project. A page that fails is asked again after 1, 2 and 4 minutes, then the build fails, naming the page and Google's reason. A page token the API gave before stops the build, as that page would be read twice.

A SKU's prices go to each place it is sold in: each region asked for, `global` for a price Google states once for every region, such as a GKE cluster's fee, and each multi-region that holds a region asked for, by the name Google gives it. A price Google states for several regions together, as the VMs of `us-central1`, `us-east1` and `us-west1`, goes to each of them that is asked for. A tier of a price is a row of its own. Amounts are read as Google writes them, whole units and billionths, and written as one decimal. A `usageType` of `OnDemand` or `Preemptible` goes to `ondemand`; `Commit1Yr` and `Commit3Yr` go to `commitment`, as `Purchase` rows paid monthly over a term of 1 or 3 years. A unit is mapped to FOCUS's form, as `h` to `Hours` and `GiBy.mo` to `GiB-Months`; a unit Costroid does not map is kept as Google wrote it, with the reason. A SKU whose shape `build` cannot read goes to no shard: `build` counts it and names the first ten. The prices are in USD.

Google states no day its prices were published, and may change a price on any day. The manifest states when each service was read, and `costroid infra estimate` warns when a bundle's Google prices are more than 7 days older than the plan, naming the day and the build that reads them again.

What the API answers to your key is covered by the [Google APIs Terms of Service](https://developers.google.com/terms), which limit keeping copies of it. Build Google's prices where you estimate, and do not pass the bundle on.

Google's prices in this release have not yet been checked against the live API: the tests read SKUs in the API's shape, with the ids and descriptions of Google's published SKU lists and invented prices.

## What a shard holds

Each shard is a Parquet file of the rows of FOCUS 1.5's SkuPrice dataset, which FOCUS 1.5 publishes as a preview, with Costroid's own columns beside them. Every amount is a decimal string as the provider wrote it, never a float, and every time is UTC, as `2006-01-02T15:04:05Z`. Azure's amounts written with an exponent, such as `6E-05`, are written out, as `0.00006`.

| Column | What it holds |
| ------ | ------------- |
| `SkuPriceId` | AWS's rate code, one per price. For Google, the SKU id and the tier's start joined with nothing between, as Google's page on its FOCUS export defines the column (a concatenation of `sku.id` and `price.tier_start_amount`, with no separator named) |
| `SkuId` | AWS's SKU, Azure's meter id, or Google's SKU id. A Savings Plans rate names the SKU it discounts |
| `UnitPrice`, `PricingCurrency` | The price per unit, in USD |
| `PricingUnit` | The unit in FOCUS's form, such as `Hours` or `GB-Months` |
| `QuantityTierMinimum`, `QuantityTierMaximum` | The tier the price applies to. An upfront fee's tier starts at 0. A tier with no top has no maximum |
| `ChargeCategory` | `Usage` for an on-demand price or a Savings Plans rate, `Purchase` for a reservation's fee |
| `CommitmentDiscountCategory`, `PurchaseDurationType`, `PurchasePaymentModel` | A reservation's kind, length and payment option. A Savings Plans rate is `Spend` |
| `SkuPriceEffectiveStart`, `SkuPriceCreated`, `SkuPriceLastUpdated` | The price's effective day, and the publication time of the file it came from |
| `x_CostroidPriceBasis` | `per-unit` for a price per `PricingUnit`, or `term-total` for a price that buys the whole term, as an AWS reservation's upfront fee or an Azure reservation |
| `x_CostroidProviderUnit` | The unit as the provider wrote it |
| `x_CostroidIsPrimaryMeterRegion` | Azure's `isPrimaryMeterRegion`, empty for AWS |
| `x_CostroidUnitRefusal` | Why `PricingUnit` holds AWS's unit as written, when Costroid does not map it. A lookup that reaches such a price refuses it |
| `x_CostroidAttrSetId` | The product attributes, by their row in `attributes.parquet` |
| `x_CostroidTermAttributes` | Every term attribute FOCUS's columns do not hold, as a JSON object with sorted keys |
| `x_CostroidSourceUrl`, `x_CostroidSourceVersion` | The file the price was read from and the version it states |

Most SKUs share their product attributes with other prices: in `eu-central-1`, 364,083 EC2 prices named 105,557 sets of them on 2026-12-15. Each service and region's `attributes.parquet` holds each set once, as `x_CostroidSkuAttributes`, a JSON object with sorted keys, beside its `x_CostroidAttrSetId`. A shard's rows are sorted by attribute set, so a lookup reads only the row groups of the sets that match: a lookup in EC2's shards of `eu-central-1` peaked at 115 MB of resident memory on 2026-12-15. To read prices with their attributes, join the two files on `x_CostroidAttrSetId`. With DuckDB 2.0.1, on 2026-12-15:

```sql
SELECT p.SkuPriceId, p.UnitPrice, p.PricingUnit, a.x_CostroidSkuAttributes
FROM 'ondemand.parquet' AS p
JOIN 'attributes.parquet' AS a USING (x_CostroidAttrSetId)
WHERE json_extract_string(a.x_CostroidSkuAttributes, '$."Instance Type"') = 'm7i.large';
```

A column AWS adds to its product attributes is carried into `x_CostroidSkuAttributes` by its name. A column AWS adds among the term columns, before `Product Family`, or `serviceCode` in a file with no families, refuses the file and names the column, because a term column can change what a price means.

The columns are written with Parquet's PLAIN encoding and zstd compression, with no dictionary, so the same rows give the same bytes on amd64 and arm64.

## Sign a bundle

```sh
COSIGN_PASSWORD='a password of your own' costroid prices key --out costroid-prices
costroid prices build --region eu-central-1 --out prices --sign-key costroid-prices.key
```

`key` writes a key pair in cosign's format: `costroid-prices.key`, an ECDSA P-256 private key sealed with the password in `COSIGN_PASSWORD`, readable by you alone, and `costroid-prices.pub`, its public half. A key that `cosign generate-key-pair` wrote works as well. `build --sign-key` reads the password from `COSIGN_PASSWORD` too.

The signature is `manifest.sig`, an ECDSA signature over the SHA-256 of `manifest.json`, as `cosign sign-blob --key` writes it. Either tool below checks it, with no Costroid installed. A signature made with a key of your own is in no transparency log, so cosign is told not to look for one with `--insecure-ignore-tlog=true`: the key alone vouches for the bundle.

```sh
cosign verify-blob --insecure-ignore-tlog=true --key costroid-prices.pub --signature prices/<bundle id>/manifest.sig prices/<bundle id>/manifest.json
base64 -d prices/<bundle id>/manifest.sig > manifest.sig.der
openssl dgst -sha256 -verify costroid-prices.pub -signature manifest.sig.der prices/<bundle id>/manifest.json
```

A build with no `--sign-key` writes an unsigned bundle and says so on its last line.

## Verify a bundle

```sh
costroid prices verify --trust-key costroid-prices.pub prices
```

`verify` checks each shard's size, SHA-256 and row count against the manifest, and that each shard's rows are in order and name an attribute set its table holds, and prints `ok` or `fail` for each. It exits 1 when one does not match, and names the shard. A bundle an earlier release built, in an older layout, is refused with a line that names its layout, and exits 1: build it again. With `--trust-key FILE`, it checks the signature over the manifest's bytes before it reads them, and refuses, with exit code 1, a bundle that is unsigned, that another key signed, or whose manifest or signature changed. Without it, `verify` checks the hashes and says whether the bundle names a key that was not checked.


## Look up a price

```sh
costroid prices lookup --service AmazonEC2 --region eu-central-1 \
    --where 'Instance Type=m7i.large' --where 'Operating System=Linux' \
    --where Tenancy=Shared --where CapacityStatus=Used \
    --where 'Pre Installed S/W=NA' --where 'License Model=No License required' \
    prices
```

`lookup` prints the one price that states every attribute asked for and holds at the moment `--at` names, now unless given, with the bundle it came from. It prints none when no price or more than one matches, or when `--trust-key` refuses the bundle: it says why, names up to ten of the prices that match and the attributes that tell them apart, prints each of those prices with its value of those attributes, so that the next `--where` or `--term` can name one, and exits 1. Costroid never picks one of several prices. A lookup stops reading once more than 1,000 prices match, and asks for a narrower query with `--where` or `--term`. A lookup runs under a soft memory limit of 64 MiB, unless `GOMEMLIMIT` names another: on 2026-12-15, every lookup in EC2's shards of `us-east-1` peaked under 103 MB of resident memory, one that named no attribute included.

| Flag | What it does |
| ---- | ------------ |
| `--service NAME`, `--region REGION` | The shard to read. Both are required |
| `--provider NAME` | `aws` unless given, `azure` or `google` |
| `--class CLASS` | `ondemand`, `commitment` or `savingsplan`. `ondemand` unless given, so a Savings Plans rate is never the answer unless asked for |
| `--where KEY=VALUE` | A product attribute the price must state, by the name in `x_CostroidSkuAttributes`: AWS's column name, or Azure's field name, such as `meterName=D2s v5`. Repeat it for each attribute |
| `--term KEY=VALUE` | A term attribute the price must state, by the name in `x_CostroidTermAttributes`, such as `PurchaseOption=No Upfront`. `PurchasePaymentModel` matches that column where the term attributes do not state it, as for Azure's reservations |
| `--tier-minimum N` | The `QuantityTierMinimum` of the tier, for a price with tiers |
| `--at TIME` | The moment the price must hold at, as `2026-12-15T00:00:00Z` |
| `--trust-key FILE` | The public key the bundle must be signed with, as for `verify` |

`lookup` checks the shard's SHA-256 against the manifest before it reads a row. A price from a bundle whose signature was not checked ends on a line that opens `unsigned:`, and says why. An Azure price, or refusal, that left out Spot or Low Priority prices says how many, on a line that opens `left out:` or in the reason. A price whose unit Costroid does not map is refused, with the unit's reason.

Azure states one size of virtual machine under several meters, each a price of its own: in December 2026, `armSkuName` `Standard_D2s_v5` in `westeurope` had six consumption prices, Linux and Windows, each also as Spot and as Low Priority. An Azure lookup leaves out Spot and Low Priority prices, whose `meterName` ends in ` Spot` or ` Low Priority`, unless it names `meterName` or `skuName`, and says how many it left out. So a lookup by that `armSkuName` matches 2 prices, Linux and Windows, and says it left out 4 Spot or Low Priority prices. `productName` picks one:

```sh
costroid prices lookup --provider azure --service 'Virtual Machines' --region westeurope \
    --where armSkuName=Standard_D2s_v5 \
    --where 'productName=Virtual Machines Dsv5 Series' \
    azure-prices
```

`--where 'meterName=D2s v5 Spot'` asks for the Spot price. `skuName` is not written the same way for every size: the API wrote `Standard_D2s_v5` for this one and `E4s v5` for another, so `meterName` is the surer name.

Google states a Spot VM's prices as SKUs of their own, of `usageType` `Preemptible`, beside the on-demand ones. A Google lookup leaves them out unless it names `usageType` or `description`, and says how many it left out. `--where usageType=Preemptible` asks for them.

## The manifest

`manifest.json` holds, in this order: the format, `costroid.price-bundle/v2`; the bundle id; the FOCUS version and dataset; the Costroid build that wrote it; the build time; the currency, USD; what was asked for; each file read, with the provider's URL, the mirror it was read from, version, publication date, ETag, size, SHA-256, the time it was read, the provider's disclaimer, the prices it states and the pages it was read in, the prices kept once, left out or unjoined, the prices of a shape the build cannot read with the first ten named, and a note when it was read in another way; each service and region with no price list; each shard and attribute table, with its path, rows, size and SHA-256; and the signing key's SHA-256 and algorithm, or `null`.

The same price lists, read with the same release of Costroid, give the same shards, byte for byte. Only the build time and the times each file was read change the manifest.
