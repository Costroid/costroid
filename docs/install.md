# Install

`costroid` is one static binary for Linux and macOS. On Windows, run each command here inside WSL. Install it from the release, check it, then let `costroid init` write the workflow for your repository. Hosting the ledger is optional, and [`docs/ledger.md`](ledger.md) sets it up.

## In one step

The release carries `costroid-install.sh`. It checks the release's signature with cosign and the binary against `SHA256SUMS` before it installs anything, to `$HOME/.local/bin`, and asks for no privilege. Read it first:

```sh
curl -fsSLO https://github.com/Costroid/costroid/releases/download/v1.0.0-alpha.79/costroid-install.sh
cat costroid-install.sh
sh costroid-install.sh
```

With no cosign 3 or later on your `PATH`, the script downloads the cosign it pins to a temporary directory, checks it against the SHA-256 it holds, and removes it afterwards. Where that download fails, the script installs nothing and names both ways forward: install cosign 3 or later, as [Sigstore's installation page](https://docs.sigstore.dev/cosign/system_config/installation/) shows, or install by hand as [The binary](#the-binary) shows. A download that does not match its pin also installs nothing, and [`docs/troubleshooting.md`](troubleshooting.md#the-install-script) says what to do. The script never installs on `SHA256SUMS` alone.

On a machine that reaches only your own network, the script installs from a mirror you fill, with the signature still checked: [`docs/mirror.md`](mirror.md) shows how.

Its last line is the command to run next, `costroid demo`. When `$HOME/.local/bin` is not on your `PATH`, it names the binary by its full path, and the line above it adds the directory to `PATH` in that shell.

On a network that reaches GitHub and blocks Sigstore's host, the script checks the signature with the copy of Sigstore's trusted root [the release carries](mirror.md#where-sigstores-host-is-blocked), and says so. A release from before that copy was added installs nothing there. The commands below then work. They check the SHA-256 and no signature, so check [the signature](#the-signature) from another machine if you need it.

## The binary

The commands below install `1.0.0-alpha.79`, the release the recipes pin. It is a pre-release. Download the binary for your platform from [the release](https://github.com/Costroid/costroid/releases/tag/v1.0.0-alpha.79), check it against `SHA256SUMS`, and put it in `~/.local/bin`, where the script installs, with no `sudo`:

```sh
curl -fsSLO https://github.com/Costroid/costroid/releases/download/v1.0.0-alpha.79/costroid-linux-amd64
curl -fsSLO https://github.com/Costroid/costroid/releases/download/v1.0.0-alpha.79/SHA256SUMS
grep ' costroid-linux-amd64$' SHA256SUMS | sha256sum -c
chmod +x costroid-linux-amd64
mkdir -p ~/.local/bin
mv costroid-linux-amd64 ~/.local/bin/costroid
~/.local/bin/costroid version
```

The last line prints `costroid 1.0.0-alpha.79, catalog 0.4.9, prices read 2026-12-23`. Any directory works in place of `~/.local/bin`, such as `/usr/local/bin` with `sudo mv`. With `~/.local/bin` on your `PATH`, `costroid` alone runs it. The release holds four binaries: `costroid-linux-amd64`, `costroid-linux-arm64`, `costroid-darwin-amd64` and `costroid-darwin-arm64`. For another platform, replace `linux-amd64` in every line. On macOS, `shasum -a 256 -c` takes the place of `sha256sum -c`.

## The signature

Each file is signed with cosign, keyless, by this repository's release workflow. To check the binary's signature, with cosign 3 or later:

```sh
curl -fsSLO https://github.com/Costroid/costroid/releases/download/v1.0.0-alpha.79/costroid-linux-amd64.sigstore.json
cosign verify-blob --bundle costroid-linux-amd64.sigstore.json \
  --certificate-identity https://github.com/Costroid/costroid/.github/workflows/release.yml@refs/tags/v1.0.0-alpha.79 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com ~/.local/bin/costroid
```

The identity is the release workflow at the release's tag, so a file signed by any other workflow, branch or repository fails. [`docs/verify.md`](verify.md) checks `SHA256SUMS`, the image and the build provenance as well.

## With Go

With Go 1.27 or later:

```sh
go install github.com/Costroid/costroid/cmd/costroid@v1.0.0-alpha.79
```

`go install` records the release's version, so `costroid version` prints it. The build records no commit, so `init` reads the commit the release's tag names from github.com with `git ls-remote`, pins it and says so. Where github.com is unreachable, pass the commit of `v1.0.0-alpha.79` with `--action-ref 318ebf82767f6f7eafbea6ae05eee1b8aa20ce9e`.

To build from a checkout instead, run `make build`. That build belongs to no release.

## From the image

With Docker:

```sh
docker run --rm ghcr.io/costroid/costroid:1.0.0-alpha.79 demo
```

The image runs `demo`. It holds no git, so `init` needs the binary.

## In GitHub Actions

The workflow `init` writes needs no install step of yours. Costroid's action installs the release its own commit belongs to and checks it by its signature, on `amd64` and `arm64` runners alike. The Claude Code and Codex recipes then need one secret, the provider's API key. [`docs/bases.md`](bases.md#which-key-each-recipe-takes) lists what each recipe takes, and what its figures read as a result. The same action is listed on the [GitHub Marketplace](https://github.com/marketplace/actions/costroid-cost-check) as `Costroid/costroid-action`.

## Write the workflow

From the root of your repository:

```sh
costroid init github --agent claude
```

`init` reads the host from the repository's remote. `github` or `gitlab` after `init`, or `--host`, names it instead. It writes `.github/workflows/costroid.yml` from the recipe this release ships, with Costroid's action pinned to the commit of the release the binary belongs to. `--agent` takes `claude`, `codex`, `claude-code-action`, `codex-action`, `claude-agent-sdk` or `codex-sdk`. Where another workflow runs an agent on each pull request already, `init` names it, because each pull request then pays for both. [`docs/recipes.md`](recipes.md) describes each recipe.

`--agent none` writes a workflow that runs no agent and reads no model key: it [prices the Terraform plan of a pull request](infrastructure.md#price-a-plan-with-no-agent), or, in a repository with no Terraform, its [Pulumi stack](infrastructure.md#price-a-pulumi-stack-on-each-pull-request), [Bicep deployment](infrastructure.md#price-a-bicep-deployment-on-each-pull-request) or [CloudFormation stack](infrastructure.md#price-a-cloudformation-stack-on-each-pull-request). In a repository that holds only Kubernetes manifests, it [says what a change asks of the cluster](infrastructure.md#say-what-a-kubernetes-change-asks-for).

On GitLab, `init` writes `.gitlab/costroid.yml`, with `COSTROID_VERSION` and `COSTROID_COMMIT` set to that release and `COSTROID_AGENT` to the agent, `claude` or `codex`:

```sh
costroid init gitlab --agent codex
```

`costroid init gitlab --agent none` sets the template to run no agent and [price the infrastructure of each merge request](gitlab-infrastructure.md).

`costroid init azure --agent none` writes `.azuredevops/costroid.yml`, a pipeline that [prices the infrastructure of each pull request in Azure Repos](azure-devops.md).

In a clone from a GitHub Enterprise Server, `costroid init --agent none` writes a workflow that [prices the infrastructure of each pull request there](github-enterprise-server.md). It runs no agent.

`costroid init --ci jenkins` writes `costroid.jenkinsfile`, a pipeline that [prices the infrastructure of each pull request from Jenkins](other-build-systems.md#jenkins).

`init` also writes `costroid.yml` at the root when the repository has none. Each key a check reads is in it, commented out under its description, so the file sets nothing until you remove a `#`. A key with a default shows it. `policy.run_budget_usd` has none and shows `"5"`, the budget `costroid demo` holds its run to: remove the `#` before `policy:` and before it to hold each run to it. The check reads the file from the base branch, so the budget applies once the file is merged, and the first pull request's comment reads `No budget set`. Its first line names the schema at the release `init` pins. [`docs/configuration.md`](configuration.md) describes the keys.

It holds the recipe to the rules of `costroid lint-recipes` before it writes it, and it refuses to replace a file unless you pass `--force`. Then it prints what each push to a pull request can spend, and the commands that are left: the secret, a branch, a commit and a pull request, then the label a first-time contributor's pull request needs. It runs none of them.

On GitHub, for an agent that reviews each push, `init` asks one question at a terminal before it writes: whether Costroid should post the review too, as a second comment. Its own comment says only what the review cost. On a public repository anyone can read the review, and it can quote any file the agent read. `y` or `yes` posts it, and Enter leaves it off. Ctrl-C or a closed terminal ends `init` with nothing written. `--post-review` and `--post-review=false` answer in advance. Where standard input or standard error is not a terminal, as in a CI job, `init` does not ask and the review stays off. [`docs/review.md`](review.md) says what the comment shows.

On GitHub, `--pr` runs them up to the pull request, and prints each command before it runs it. It sets the key as a repository secret, read from the environment variable `--key-env` names or from a prompt that does not echo it, and never prints it. Where standard input is not a terminal, it does not ask: it lists the secrets first, and where none is the key it refuses before it writes a file, so a script passes `--key-env`. Then it commits on the branch `try-costroid`, pushes, opens the pull request, watches its run and prints the URL of Costroid's comment. It stops at the first command that fails. After a plain `init`, `--pr` takes the files as they are and goes on from there. Where the branch `try-costroid` exists already, or the workflow is not as `init` writes it, `--pr` changes nothing and names the commands that go on.

With a binary from `make build`, `init` refuses rather than pin a commit that was never released. On GitHub, `--action-ref` names the commit to pin instead.

### A workflow that already runs claude-code-action

```sh
costroid init github > costroid.patch
git apply costroid.patch
```

With no `--agent`, `init` finds the workflow that runs `claude-code-action` or `codex-action` on a pull request, and says which. The one that `/install-github-app` of Claude Code writes for reviews is `.github/workflows/claude-code-review.yml`. `--existing PATH` names another.

`init` writes nothing here. It prints a patch that gives your Claude step an `id` if it has none, adds a `read` step after that step and adds a `report` job. [`docs/existing-workflow.md`](existing-workflow.md) shows the result and what each block holds.
