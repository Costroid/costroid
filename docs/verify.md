# Verify a release

Every release carries its binaries, `SHA256SUMS`, an SPDX SBOM and one Sigstore bundle per file. Costroid's release workflow signs each file with cosign, keyless, under its own GitHub Actions identity. The image is signed the same way. Each release also carries SLSA build provenance for each file and for the image, as GitHub artifact attestations. Releases tagged before 2026-11-08 carry none (the last of them was tagged 2026-11-07 17:40 UTC), so `gh attestation verify` fails on them.

Each release also carries `NOTICE`, which lists the modules the binaries link and their licences, and `LICENSE`. `SHA256SUMS` names both, each is signed and attested like a binary, and the image holds the same two files in `/usr/share/doc/costroid/`. Releases tagged after 2026-12-13 also carry the Helm chart packaged as that release, `costroid-<version>.tgz`, summed, signed and attested the same way. `trusted_root.json`, where a release holds it, is Sigstore's trusted root, for [an install that cannot reach Sigstore's host](mirror.md#where-sigstores-host-is-blocked).

The commands below check `1.0.0-alpha.53`. Replace the version in every line for another release.

## The checksum

```sh
curl -fsSLO https://github.com/Costroid/costroid/releases/download/v1.0.0-alpha.53/costroid-linux-amd64
curl -fsSLO https://github.com/Costroid/costroid/releases/download/v1.0.0-alpha.53/SHA256SUMS
grep ' costroid-linux-amd64$' SHA256SUMS | sha256sum -c
```

It prints `costroid-linux-amd64: OK`. A checksum proves the download matches `SHA256SUMS`, and nothing about who wrote `SHA256SUMS`. The signature proves that.

## The signature

With cosign 3 or later:

```sh
curl -fsSLO https://github.com/Costroid/costroid/releases/download/v1.0.0-alpha.53/SHA256SUMS.sigstore.json
cosign verify-blob --bundle SHA256SUMS.sigstore.json \
  --certificate-identity https://github.com/Costroid/costroid/.github/workflows/release.yml@refs/tags/v1.0.0-alpha.53 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com SHA256SUMS
```

The identity is the release workflow at the release's tag, so a file signed by any other workflow, branch or repository fails. With no network, or where `tuf-repo-cdn.sigstore.dev` is blocked, add `--trusted-root trusted_root.json`, Sigstore's trusted root, as [`docs/mirror.md`](mirror.md#how-the-signature-is-checked) describes. A signed `SHA256SUMS` and a matching checksum together cover the binary. Each binary also has a bundle of its own, `costroid-linux-amd64.sigstore.json`, for the same command on the binary.

## The image

The release notes name the image by digest. Check that digest, never a tag, because a tag can move:

```sh
cosign verify ghcr.io/costroid/costroid@sha256:<digest> \
  --certificate-identity https://github.com/Costroid/costroid/.github/workflows/release.yml@refs/tags/v1.0.0-alpha.53 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Image signatures need cosign 3. The release workflow also attaches the image's SPDX SBOM to the image as a signed attestation of type `spdxjson`.

## The provenance

A signature says who signed a file. Provenance also says how it was built: an attestation in the SLSA provenance format names the repository, the workflow, the tag, the commit and the run that produced the file. Each release attests every file it carries, `SHA256SUMS` included, and the image by its digest. The attestations are signed with a Sigstore certificate issued to the workflow that built the files, and GitHub stores them beside the repository.

The release workflow builds nothing itself. It calls [`build.yml`](../.github/workflows/build.yml), a reusable workflow, which builds the files and the image and attests them, so the certificate names `build.yml` at the release's tag.

With the GitHub CLI signed in, set `VERSION` to the release, and in the directory that holds the download:

```sh
gh attestation verify costroid-linux-amd64 --repo Costroid/costroid \
  --signer-workflow Costroid/costroid/.github/workflows/build.yml \
  --source-ref "refs/tags/v$VERSION"
```

The command hashes the file, fetches the attestations for that digest from GitHub, and checks each one's signature and certificate. It exits 0 only when an attestation of the SLSA provenance type covers the file's SHA-256 digest and was signed by `build.yml` in a run for the release's tag. A file changed after the build has another digest, and no attestation covers it. Add `--deny-self-hosted-runners` to refuse provenance from a runner GitHub does not host.

Give both flags. With `--repo` alone, the command accepts provenance from any workflow in the repository. Without `--source-ref`, it also accepts a dry run of the build: a pull request that changes how a release is built runs `build.yml` on its own ref, and that run attests what it built under the same workflow's name.

Releases tagged up to 2026-12-13 were attested by `release.yml` itself, not by `build.yml`. For those, give `--signer-workflow Costroid/costroid/.github/workflows/release.yml`.

The image is checked by the digest the release notes name. The GitHub CLI reads the image from the registry, and its help asks that you be signed in to that registry first:

```sh
gh attestation verify oci://ghcr.io/costroid/costroid@sha256:<digest> --repo Costroid/costroid \
  --signer-workflow Costroid/costroid/.github/workflows/build.yml \
  --source-ref "refs/tags/v$VERSION"
```

Costroid's GitHub action does not read the provenance. It installs a release only after the cosign check on `SHA256SUMS`, described below. Provenance is for a check by hand.

## What the provenance proves

GitHub states that artifact attestations alone provide SLSA Build Level 2, and that a build in a reusable workflow, isolated from the workflow that calls it, can meet Build Level 3. Releases whose provenance names `build.yml` are built that way. Against the Build Level 3 requirements of SLSA 1.2, this holds for them:

- Every job runs on a runner GitHub hosts, each on a fresh machine. The provenance records the runner's environment.
- Only the job that attests holds an OIDC token, so only it can get the certificate that signs provenance. The jobs that run the build hold none. The attesting job checks out no code, downloads no file and runs no build step. It attests the SHA-256 of each file and the image's digest, which the build jobs hand it as job outputs. SLSA allows the build steps to name the subjects and their digests.
- No build reads a cache another run wrote. Go is set up without its module and build cache, and the image build reads no cache.
- The certificate names the workflow that asked for it, and no other workflow can get one in its name. Provenance that any other workflow signed, `release.yml` included, fails the check above.

What it does not prove:

- That the build instructions were reviewed. `build.yml` and `release.yml` come from the commit the tag names, in the same repository, so whoever can push a tag can change both. The provenance names that commit. Claims about how the commit was reviewed belong to SLSA's source track, and Costroid makes none.
- Which modules, base images and actions the build used. They are pinned by checksum, digest and commit, and the SBOM lists the Go modules, but the provenance names the source commit as the build's only dependency.
- That a rebuild gives the same bytes. The build has not been shown to be reproducible.
- Anything beyond the platform: GitHub's runners, its OIDC tokens and its signing service are trusted.

The cosign signatures are separate from the provenance. They are made under `release.yml`'s identity, after the release workflow has checked each file against the digest `build.yml` attested, and they are what the install script and the action check.

The sources, read on 2026-12-13: GitHub's [artifact attestations](https://docs.github.com/en/actions/concepts/security/artifact-attestations) page for the two levels, its guide to [Build Level 3 with reusable workflows](https://docs.github.com/en/actions/how-tos/secure-your-work/use-artifact-attestations/increase-security-rating), and SLSA's [Build track requirements](https://slsa.dev/spec/v1.2/build-requirements) at version 1.2.

## A retried signature

The release workflow tries each `cosign` call up to three times. Every attempt signs afresh, with a new key and certificate, so it writes a new entry to Rekor, Sigstore's transparency log. An upload that times out can still write its entry, and cosign's own retry of that upload then fails with HTTP 409 because the entry exists. The workflow's next attempt sends a different entry, so it never meets that conflict.

The earlier entry stays in the log and belongs to no bundle the release carries. The checks on this page read the bundles and the image's signatures, so an extra entry changes none of them. An image whose signing ran more than once carries more than one signature, and `cosign verify` passes when one of them matches the identity.

## What the action checks

The action pinned by its commit installs the release whose tag points at that commit. It reads the commit from the path the runner checked it out to, `_actions/Costroid/costroid/<commit>/action`, which holds it even when another action calls this one, and falls back to `github.action_ref`. Before it trusts `SHA256SUMS`, it runs `cosign verify-blob` with the identity above for that tag and with `--certificate-github-workflow-sha` set to that commit, so the signature must come from a release built from the commit the workflow pinned. Where cosign cannot read Sigstore's trusted root from Sigstore's host, it checks the signature with the copy the release carries, held to the SHA-256 the action pins. It then checks the binary against its line, and installs nothing when either check fails. cosign itself comes from `sigstore/cosign-installer`, pinned by SHA in the action as in the release workflow.

Passing `version` and `sha256` to the action skips the signature, and the action checks the binary against the SHA-256 you gave.

The sources for these commands, read on 2026-11-04: Sigstore's [verify page](https://docs.sigstore.dev/cosign/verifying/verify/) for `verify-blob --bundle` and `verify`, and its [CI quickstart](https://docs.sigstore.dev/quickstart/quickstart-ci/) for the identity of a GitHub Actions workflow.

The sources for the provenance, read on 2026-11-07: the help text of [`gh attestation verify`](https://github.com/cli/cli/blob/v2.103.3/pkg/cmd/attestation/verify/verify.go) at GitHub CLI v2.103.3, the README of [`actions/attest`](https://github.com/actions/attest/blob/v4.2.1/README.md) at v4.2.1, which `actions/attest-build-provenance` v4.2.2 calls, and the [predicate it writes](https://github.com/actions/toolkit/blob/main/packages/attest/src/provenance.ts).
