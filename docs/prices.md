# Build cloud price shards on your own machine

`costroid prices build` reads a cloud provider's public price list and writes it as Parquet shards, one for each service, region and class, with a manifest that states each shard's SHA-256 and where every price came from. `costroid prices verify` checks a bundle against its manifest with no network, and `costroid prices lookup` answers the one price a description matches. Costroid publishes no prices: you build the shards from the provider's own list, and they stay where you build them.

This release builds the list prices of AWS. AWS's price list needs no account and no key.

## Build a bundle

```sh
costroid prices build --region eu-central-1,eu-central-1-ist-1 --out prices
```

| Flag | What it does |
| ---- | ------------ |
| `--region REGION` | The region codes to read, comma-separated. Required: every region of AWS together is several gigabytes |
| `--out DIR` | The directory the bundle goes to |
| `--service NAME` | AWS's service codes to read, comma-separated. Unless given: `AWSDataTransfer`, `AWSELB`, `AWSLambda`, `AmazonCloudWatch`, `AmazonEC2`, `AmazonEKS`, `AmazonRDS`, `AmazonS3` and `AmazonVPC` |
| `--class CLASS` | `ondemand`, `commitment` or both, comma-separated. Both unless given. `commitment` holds Reserved Instance prices |
| `--sign-key FILE` | A cosign private key that signs the manifest, as [Sign a bundle](#sign-a-bundle) describes |
| `--price-list URL` | A mirror of `https://pricing.us-east-1.amazonaws.com` to read from, laid out as AWS lays it out |
| `--provider NAME` | The provider: `aws` |

`build` reads AWS's offer index, then each service's region index, then one CSV file for each service and region. It reads each file once, as a stream, and writes each row as it reads it, so a file of 280 MB never sits in memory whole. It reads four files at a time.

A service that publishes no price list for a region is named, in the table `build` prints and under `absent` in the manifest, and is never priced at zero. On 2026-12-15, AWS's region indexes of `AmazonRDS`, `AmazonEKS`, `AWSLambda` and `AmazonCloudWatch` did not list `eu-central-1-ist-1`, the Local Zone in Istanbul, and `AmazonEC2`'s did. A class that a price list holds no price of is named the same way: on 2026-12-15, the EC2 price list of `eu-central-1-ist-1` held no Reserved Instance price. A price list that states one rate code twice the same is read with the price once, and `build` says how many it kept once; one that states it twice with different values is refused, naming both lines. A region that none of the services asked for lists is refused, so a mistyped region stops the build.

The bundle goes to a directory of its own, `DIR/<bundle id>`, whose name is the first 16 hexadecimal digits of a SHA-256 over its shards. `DIR/CURRENT` names it once every file is written. A build that stops, for any reason, leaves no shard and no manifest behind, and `CURRENT` names the bundle it named before. `build` keeps the bundle in use and the one before it. Of an older bundle it removes only the files that bundle's own manifest names, then each of its directories left empty, so a file of yours in `DIR` is never removed.

When the connection drops, `build` asks for the rest of the file from the byte it stopped at, up to three times, after 1 s, 4 s and 16 s. It asks with the file's ETag, so a file that changed in between ends the build, and its two halves are never joined.

## What a shard holds

Each shard is a Parquet file of the rows of FOCUS 1.5's SkuPrice dataset, which FOCUS 1.5 publishes as a preview, with Costroid's own columns beside them. Every amount is a decimal string as AWS wrote it, never a float, and every time is UTC, as `2006-01-02T15:04:05Z`.

| Column | What it holds |
| ------ | ------------- |
| `SkuPriceId` | AWS's rate code, one per price |
| `SkuId` | AWS's SKU |
| `UnitPrice`, `PricingCurrency` | The price per unit, in USD |
| `PricingUnit` | The unit in FOCUS's form, such as `Hours` or `GB-Months` |
| `QuantityTierMinimum`, `QuantityTierMaximum` | The tier the price applies to. An upfront fee's tier starts at 0. A tier with no top has no maximum |
| `ChargeCategory` | `Usage` for an on-demand price, `Purchase` for a reservation's fee |
| `CommitmentDiscountCategory`, `PurchaseDurationType`, `PurchasePaymentModel` | A reservation's kind, length and payment option |
| `SkuPriceEffectiveStart`, `SkuPriceCreated`, `SkuPriceLastUpdated` | The price's effective day, and the publication time of the file it came from |
| `x_CostroidProviderUnit` | The unit as AWS wrote it |
| `x_CostroidUnitRefusal` | Why `PricingUnit` holds AWS's unit as written, when Costroid does not map it. A lookup that reaches such a price refuses it |
| `x_CostroidSkuAttributes`, `x_CostroidTermAttributes` | Every product attribute, and every term attribute FOCUS's columns do not hold, as a JSON object with sorted keys |
| `x_CostroidSourceUrl`, `x_CostroidSourceVersion` | The file the price was read from and the version it states |

A column AWS adds to its product attributes is carried into `x_CostroidSkuAttributes` by its name. A column AWS adds among the term columns, before `Product Family`, refuses the file and names the column, because a term column can change what a price means.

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

`verify` checks each shard's size, SHA-256 and row count against the manifest, and prints `ok` or `fail` for each. It exits 1 when one does not match, and names the shard. With `--trust-key FILE`, it checks the signature over the manifest's bytes before it reads them, and refuses, with exit code 1, a bundle that is unsigned, that another key signed, or whose manifest or signature changed. Without it, `verify` checks the hashes and says whether the bundle names a key that was not checked.


## Look up a price

```sh
costroid prices lookup --service AmazonEC2 --region eu-central-1 \
    --where 'Instance Type=m7i.large' --where 'Operating System=Linux' \
    --where Tenancy=Shared --where CapacityStatus=Used \
    --where 'Pre Installed S/W=NA' --where 'License Model=No License required' \
    prices
```

`lookup` prints the one price that states every attribute asked for and holds at the moment `--at` names, now unless given, with the bundle it came from. It prints none when no price or more than one matches, or when `--trust-key` refuses the bundle: it says why, names up to ten of the prices that match and the attributes that tell them apart, and exits 1. Costroid never picks one of several prices.

| Flag | What it does |
| ---- | ------------ |
| `--service NAME`, `--region REGION` | The shard to read. Both are required |
| `--class CLASS` | `ondemand` or `commitment`. `ondemand` unless given |
| `--where KEY=VALUE` | A product attribute the price must state, by the name in `x_CostroidSkuAttributes`, which is the name of AWS's column. Repeat it for each attribute |
| `--term KEY=VALUE` | A term attribute the price must state, by the name in `x_CostroidTermAttributes`, such as `PurchaseOption=No Upfront` |
| `--tier-minimum N` | The `QuantityTierMinimum` of the tier, for a price with tiers |
| `--at TIME` | The moment the price must hold at, as `2026-12-15T00:00:00Z` |
| `--trust-key FILE` | The public key the bundle must be signed with, as for `verify` |

`lookup` checks the shard's SHA-256 against the manifest before it reads a row. A price from a bundle whose signature was not checked ends on a line that opens `unsigned:`, and says why. A price whose unit Costroid does not map is refused, with the unit's reason.

## The manifest

`manifest.json` holds, in this order: the format, `costroid.price-bundle/v1`; the bundle id; the FOCUS version and dataset; the Costroid build that wrote it; the build time; the currency, USD; what was asked for; each file read, with its URL, version, publication date, ETag, size, SHA-256, the time it was read and AWS's disclaimer; each service and region with no price list; each shard, with its path, rows, size and SHA-256; and the signing key's SHA-256 and algorithm, or `null`.

The same price lists, read with the same release of Costroid, give the same shards, byte for byte. Only the build time and the times each file was read change the manifest.
