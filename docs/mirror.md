# Install with no outbound access

A default install of Costroid reaches the internet from the machine it runs on. A runner that reaches only your own network can install from a mirror you fill: an https server that holds the release's files, cosign and Sigstore's trusted root. The install then reaches the mirror and no other host, and still checks the release's signature, with no network.

## What a default install reaches

Read from the files that install Costroid, `scripts/install.sh`, `action/install.sh`, `recipes/gitlab-ci.yml`, `recipes/azure-pipelines.yml`, `recipes/github-enterprise-server.yml` and `recipes/Jenkinsfile`. The pipelines that bring [a bill](bill.md) or send [counts](unit-counts.md), and the templates for Azure DevOps that price [a plan of your own pipeline](azure-devops.md#price-a-plan-your-pipeline-makes), install it with the same lines:

| Host | What reaches it | Why |
| ---- | --------------- | --- |
| `github.com` | The install script, the action's install step, the GitLab template | The release's files, under `/Costroid/costroid/releases/download/v<version>/`, and cosign v3.0.6, under `/sigstore/cosign/releases/download/v3.0.6/`. The action also lists Costroid's tags with `git ls-remote` to find the release at its own commit, and `sigstore/cosign-installer` v4.1.2 downloads cosign v3.0.6 from the same place |
| `release-assets.githubusercontent.com` | The same | github.com answers each release download with a redirect to this host. `curl -I` on a release's `SHA256SUMS` showed it on 2026-12-07 |
| `tuf-repo-cdn.sigstore.dev` | cosign, in each | cosign reads Sigstore's trusted root here before it checks the signature (`tuf.DefaultMirror` in [`sigstore-go`](https://github.com/sigstore/sigstore-go/blob/main/pkg/tuf/options.go)). Where a network blocks this host alone, the install takes [the copy the release carries](#where-sigstores-host-is-blocked) |
| The registry of `COSTROID_JOB_IMAGE` | The GitLab runner, for each job of the template | The template's jobs run in that image, `node:24-bookworm` from Docker Hub by default. The runner pulls it, not the job |

A job that prices a plan reaches more: [the hosts of the GitLab template's plan jobs](gitlab-infrastructure.md#a-runner-that-reaches-only-your-network), the clouds' price lists among them. [The Azure pipeline's](azure-devops.md#an-agent-that-reaches-only-your-network) are much the same.

A job that runs the agent reaches more, and none of it is Costroid's: [What the agent's jobs still reach](#what-the-agents-jobs-still-reach) lists it. `costroid doctor` prints one `ok` line on a repository whose workflow or template installs Costroid: the three hosts above, and whether a mirror is named and where. It reads the files and tests no network.

### Where Sigstore's host is blocked

A network that reaches github.com and not `tuf-repo-cdn.sigstore.dev` needs no mirror. A release carries Sigstore's trusted root as `trusted_root.json`. When cosign cannot read the root from Sigstore's host, the install downloads that file from the release, holds it to the SHA-256 the install itself carries, and checks the same signature with it. The log says so in one line, which starts `costroid: cosign could not read Sigstore's trusted root from tuf-repo-cdn.sigstore.dev, so it checks the signature with the copy`. A network that refuses the host costs no time. One that drops what is sent there and says nothing costs half a minute first: 32 seconds on 2026-12-25, on a runner of GitHub's. A release from before this file was added carries none. Its install then stops and installs nothing, and needs the host or a mirror.

## Fill the mirror

The mirror is any https server your runners reach, such as a generic repository of an artifact manager. Under its base URL it holds one folder for each release, named by the release's tag. A folder holds these files, byte for byte, under these names:

| File | From |
| ---- | ---- |
| `SHA256SUMS` and `SHA256SUMS.sigstore.json` | The release |
| `costroid-linux-amd64`, and any other binary your machines run: `costroid-linux-arm64`, `costroid-darwin-amd64`, `costroid-darwin-arm64` | The release |
| `costroid-install.sh`, for the one-step install | The release |
| `cosign-linux-amd64`, and the other platforms your machines run, the same names | [cosign v3.0.6](https://github.com/sigstore/cosign/releases/tag/v3.0.6) |
| `trusted_root.json` | Sigstore's root-signing repository, at the commit that last changed it, `c9bda74ad2221f938f7d2e0295ca3aad2da710a8` of 2025-09-22. A release that carries the file holds the same bytes |

On a machine that reaches github.com, fill the folder for `1.0.0-alpha.79`:

```sh
mkdir v1.0.0-alpha.79
cd v1.0.0-alpha.79
release=https://github.com/Costroid/costroid/releases/download/v1.0.0-alpha.79
for file in SHA256SUMS SHA256SUMS.sigstore.json costroid-install.sh costroid-linux-amd64; do
  curl -fsSLO "$release/$file"
done
curl -fsSLO https://github.com/sigstore/cosign/releases/download/v3.0.6/cosign-linux-amd64
curl -fsSLO https://raw.githubusercontent.com/sigstore/root-signing/c9bda74ad2221f938f7d2e0295ca3aad2da710a8/targets/trusted_root.json
sha256sum trusted_root.json cosign-linux-amd64
```

The last line prints `6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66` for `trusted_root.json`, the SHA-256 that version 14 of the `targets.json` of Sigstore's TUF repository lists for it, and `c956e5dfcac53d52bcf058360d579472f0c1d2d9b69f55209e256fe7783f4c74` for `cosign-linux-amd64`. With the GitHub CLI, `gh release download v1.0.0-alpha.79 --repo Costroid/costroid` downloads the release's files in place of the loop.

Copy the folder under the mirror's base URL, so that `https://mirror.example.com/costroid/v1.0.0-alpha.79/SHA256SUMS` answers. The install checks every file, so a mirror filled from any machine is refused rather than trusted when a file is wrong: cosign and the trusted root against the SHA-256 the install holds for each, `SHA256SUMS` by its signature, and the binary against its line in `SHA256SUMS`. A mirror must answer without a credential in its address, because the install prints the address. Fill a new folder for each release you move to.

## Name the mirror

The install takes the base URL, the address that holds the folders, never a folder's own address.

With the install script, on a machine that reaches the mirror alone:

```sh
curl -fsSLO https://mirror.example.com/costroid/v1.0.0-alpha.79/costroid-install.sh
cat costroid-install.sh
COSTROID_MIRROR=https://mirror.example.com/costroid sh costroid-install.sh
```

It ends `costroid: installed v1.0.0-alpha.79 from https://mirror.example.com/costroid/v1.0.0-alpha.79/ at <directory>/costroid, checked by its signature`. A cosign 3 or later on `PATH` is used as on a default install, and then the folder needs no cosign.

The install's last line names the mirror it read. A last line that names none, `costroid: installed v<version> at <directory>/costroid, checked by its signature`, comes from a script that knows no mirror: it ignored `COSTROID_MIRROR` and fetched every file from GitHub. Where GitHub is out of reach, such a script stops on a line that names no mirror either, such as `costroid: could not download SHA256SUMS of v<version>`. The cure is the script of a newer release, copied into the mirror. The action's line works the same way: `costroid: installing <version> from <mirror>/v<version>/, the release at this action's commit, checked by its signature` names the mirror, and an action that knows no `mirror` input prints its line without it.

### A certificate of your own

Where your company's own authority signed the mirror's certificate, curl refuses it, and the script stops on `costroid: curl does not trust the certificate that answered for <address>`. Name the authority's certificate, in PEM, in `CURL_CA_BUNDLE`, for the script's own download as well:

```sh
export CURL_CA_BUNDLE=company-ca.pem
curl -fsSLO https://mirror.example.com/costroid/v1.0.0-alpha.79/costroid-install.sh
COSTROID_MIRROR=https://mirror.example.com/costroid sh costroid-install.sh
```

curl then trusts that file alone, which is enough for the mirror. Where there is no mirror and your network opens TLS on the way to github.com, put the public authorities in the file as well. A machine that holds your authority already needs none of this: [`docs/connect.md`](connect.md#a-certificate-of-your-own) shows how to add it, and what a job in GitLab or GitHub takes.

### In a pipeline

In the GitLab template, set the CI/CD variable `COSTROID_MIRROR` to the base URL, or set it under `variables` in the `.gitlab-ci.yml` that includes the template. Where Docker Hub is out of reach as well, set `COSTROID_JOB_IMAGE` to an image of your own registry, pinned by its digest. The image must hold `bash` or `sh`, `curl`, CA certificates that trust the mirror, unless [`COSTROID_CA_FILE`](connect.md#a-certificate-of-your-own) names its authority, `sha256sum`, `grep`, `mktemp` and `install`, and for the agent's jobs `git`, Node.js and npm. No job of the template runs a package manager to install Costroid. `costroid lint-recipes` rejects a `COSTROID_MIRROR` that is not an https URL or that names a user or a password, and a `COSTROID_JOB_IMAGE` that is not pinned to a digest.

In a GitHub workflow, give each step of Costroid's action the input `mirror` and the input `version`, the release in the comment beside the action's pin:

```yaml
      - uses: Costroid/costroid/action@318ebf82767f6f7eafbea6ae05eee1b8aa20ce9e # v1.0.0-alpha.79
        with:
          stage: report
          mirror: https://mirror.example.com/costroid
          version: 1.0.0-alpha.79
```

With a mirror, the action reads no tag list, so `version` names the release. The signature binds that release to the action's commit, and a `version` that is not the release at that commit is refused. The step skips `sigstore/cosign-installer` and takes cosign from the mirror. The workflow's other actions, such as `actions/checkout` and the artifact actions, come from wherever your runners take actions, which this page does not cover.

Nothing falls back. A mirror that does not answer, or that lacks a file, fails the install, and no request leaves for github.com or any other host. Setting `version` and `sha256` together still installs by the checksum alone, from the mirror when one is named, as [`docs/troubleshooting.md`](troubleshooting.md#installing-the-binary) describes.

## How the signature is checked

A default install runs `cosign verify-blob` on `SHA256SUMS` with its bundle, `SHA256SUMS.sigstore.json`, against the identity of Costroid's release workflow at the release's tag and the commit the tag names. cosign reads Sigstore's trusted root through TUF from `tuf-repo-cdn.sigstore.dev`.

From a mirror, and with the copy the release carries, the command is the same, with the identity, the issuer and the commit unchanged, and one flag more: `--trusted-root trusted_root.json`. The bundle carries the signing certificate, the transparency log entry with its inclusion proof, and a timestamp, and the trusted root carries the keys that check them, so cosign makes no request. Sigstore's [cosign README at v3.0.6](https://github.com/sigstore/cosign/blob/v3.0.6/README.md#verify-a-container-in-an-air-gapped-environment) (read 2026-12-07) says that "Cosign can do completely offline verification by verifying a bundle", and that for the public instance "you will need to retrieve the trusted root file from the production TUF repository". Its `verify-blob` reference at v3.0.6 describes `--trusted-root` as "Path to a Sigstore TrustedRoot JSON file". On 2026-12-07, cosign v3.0.6 in a container with no network verified a release's `SHA256SUMS` this way. Without `--trusted-root`, the same command failed, because it could not reach `tuf-repo-cdn.sigstore.dev`.

The install script, the action and the template each hold the SHA-256 of the trusted root, and refuse any other file before cosign runs, so neither a mirror nor a changed release can replace the keys a signature is checked against. They hold cosign's SHA-256 the same way. The README says the trusted root's contents "will change without notification". A release whose signature the pinned trusted root cannot verify fails to install from a mirror or with the release's copy, and is never installed unchecked. What a pinned root cannot do is learn that Sigstore replaced a key after the release, so the install asks Sigstore's host first and takes the copy only when that fails.

Two checks catch a pin that no longer matches the root Sigstore serves. Before a release is published, the release workflow runs the same command on the release's `SHA256SUMS`, under the pinned trusted root and with no network, and publishes nothing when it fails. Once a day, a workflow reads the trusted root through Sigstore's TUF repository and opens an issue in this repository when it differs from the pinned file, [`scripts/trusted_root.json`](../scripts/trusted_root.json).

## What the agent's jobs still reach

The GitLab template's agent jobs install Claude Code or Codex with `npm install --global`, at the version the template names, from the npm registry. npm reads its registry from the environment: "Any environment variables that start with `npm_config_` will be interpreted as a configuration parameter", and "Config values are case-insensitive" ([npm's config page](https://docs.npmjs.com/cli/v11/using-npm/config), read 2026-12-07). Set the CI/CD variable `NPM_CONFIG_REGISTRY` to your registry's mirror. What the package fetches as it installs, and where the agent sends its requests, its provider's API or your gateway, are yours to route. The prompt and `pull-request.diff` go wherever the agent sends them. Once Costroid is installed, the report's job reaches your GitLab instance at `CI_API_V4_URL` and no other host.

## A release behind a mirror

No command imports a catalog: a release's prices move only with a newer release ([`docs/catalog.md`](catalog.md#a-newer-catalog)). A sheet can state the day a price ends. From that day, a model that no later row prices is priced at the [fallback tier](catalog.md#the-fallback-tier), the highest price of its class. `costroid version --verbose` and `costroid doctor` each print one warning line for such a model, with the day its price ended, as [`docs/catalog.md`](catalog.md#a-price-that-ended) shows. A release held behind a mirror keeps its catalog's prices, so once a price ends, it prices that model at the fallback tier until you fill the mirror with a newer release and move to it.
