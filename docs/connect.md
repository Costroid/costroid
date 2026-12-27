# Connect an owner to Costroid Platform

`costroid export` sends rows to Costroid Platform under an installation: the GitHub owner or the GitLab.com namespace the rows came through, or [a GitLab you run](#on-a-gitlab-you-run). The platform takes a batch only under an installation its tenant holds, and answers `409 INSTALLATION_NOT_BOUND` to any other. `costroid connect` binds the installation, with a proof that the CI system signs. Costroid Platform is [not open yet](account.md): this page is for an organization that has it already.

The rules it follows are the contract's: [`integration/v0.2`, Identity](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.2#identity).

## One token per owner

Create one integration token on Costroid Platform for each GitHub owner or GitLab group, with three scopes: `identity:read`, `installations:write` and `rows:write`. Keep it as an organization secret named `COSTROID_PLATFORM_TOKEN` on GitHub, or as a masked CI/CD variable of the group on GitLab. Every repository under the owner then connects and exports with the same token, and revoking it stops them all at once.

`costroid connect` uses the first two scopes and `costroid export` the first and the third. Both read the token from `COSTROID_PLATFORM_TOKEN`, never from an argument, and neither prints it. The gateway recipe's mint and close jobs use the first and `credentials:write`, which a token for them carries as well, as [Costroid Platform](gateway.md#costroid-platform) says.

## On GitHub Actions

`connect` binds `github-owner:` and the number in `GITHUB_REPOSITORY_OWNER_ID`, the owner's account id. GitHub states that this id is "different from the owner's name", so a rename does not change it. `connect` reads the tenant from `GET /identity`, asks GitHub for the job's OIDC token with the audience `https://app.costroid.com/tenants/<tenant id>`, and sends that token in the body of `PUT /installations/github-owner:<id>`.

The platform takes the proof from a `schedule` run, or from a `push` run on a protected ref. GitHub runs a scheduled workflow only from the default branch, so the tenant is named by a file that passed the owner's branch rules. A pull request, a `workflow_dispatch` or a push to an unprotected branch is refused with `INSTALLATION_PROOF_UNPROTECTED_RUN`.

Run it from a workflow of its own on the default branch, triggered on a daily schedule and on a push to that branch, with this permission and no other:

```yaml
permissions:
  id-token: write
```

The job installs the binary as the [README](../README.md#install) shows, then runs:

```sh
costroid connect --platform-url https://app.costroid.com
```

with `COSTROID_PLATFORM_TOKEN` set from the organization secret. When the default branch has no protection rule, the first binding waits for the first scheduled run.

[`recipes/github-connect.yml`](../recipes/github-connect.yml) is that workflow. `costroid init github --platform-url https://app.costroid.com` writes it as `.github/workflows/costroid-connect.yml`, pinned to the same release as the agent's recipe, so it reaches the default branch when the pull request merges. `init --existing --platform-url` prints it as a third block of its patch, which creates the file when you apply it.

In a repository that has the check already, the same command writes the connect workflow alone. It leaves the check's own workflow as it is, with what you changed in it.

## On GitLab CI

`connect` binds `gitlab-namespace:` and the number in `CI_PROJECT_NAMESPACE_ID`. GitLab fixes an ID token's audience in the pipeline file, so the job names its tenant there, and `connect` reads the token from `COSTROID_PLATFORM_PROOF`. With the [GitLab template](recipes.md) included, add this job:

```yaml
costroid:connect:
  extends: .costroid-install
  rules:
    - if: $CI_PIPELINE_SOURCE == "schedule"
  id_tokens:
    COSTROID_PLATFORM_PROOF:
      aud: https://app.costroid.com/tenants/<tenant id>
  script:
    - costroid connect --platform-url https://app.costroid.com
```

Then add a daily pipeline schedule on the default branch, and keep that branch protected. The platform takes a proof from a pipeline on a protected ref whose source is `push`, `web` or `schedule`.

The template holds this job already, in the environment `costroid-connect`, and runs it once `COSTROID_PLATFORM_URL` and `COSTROID_PLATFORM_AUDIENCE` are set. [`docs/export.md`](export.md#bind-the-owner) lists its variables.

`connect` binds a namespace only when `CI_SERVER_HOST` is `gitlab.com`. GitLab states that this variable is "the host of the GitLab instance URL, without protocol or port" ([predefined variables](https://docs.gitlab.com/ci/variables/predefined_variables/), read 2026-11-08). A self-managed instance numbers its own namespaces, so its ids are not unique, and the contract takes no proof it issues. [On a GitLab you run](#on-a-gitlab-you-run) says how its projects send.

When `COSTROID_PLATFORM_PROOF` is empty, `connect` stops and prints the audience to set, with the tenant's id in it.

### Two tokens on GitLab

The template's `costroid:export` sends the rows with the token `costroid:connect` binds with, and one token is enough. To keep `installations:write` out of the pipelines of merge requests, make two:

1. A token with `identity:read`, `installations:write` and `merges:write`, as `COSTROID_PLATFORM_TOKEN` with the environment scope `costroid-connect`. `costroid:connect` and `costroid:merged` read it. Protect this variable, since both run on the default branch.
2. A token with `identity:read` and `rows:write`, as a second `COSTROID_PLATFORM_TOKEN` with the environment scope `costroid-export`, unprotected.

Then name the second environment in the `.gitlab-ci.yml` that includes the template:

```yaml
costroid:export:
  environment:
    name: costroid-export
```

## On a GitLab you run

A GitLab server of your own needs no proof and no daily schedule. An administrator of your organization adds it once on Costroid Platform's CI integration page, under **Your own GitLab**, by its host alone, such as `gitlab.example.com`. The whole server is then one installation, `gitlab-instance:gitlab.example.com`, for every project on it.

Set the three variables that [Bind the owner](export.md#bind-the-owner) lists. The token needs `identity:read`, `rows:write` and `merges:write`, and no `installations:write`. The template's jobs name the server from `CI_SERVER_HOST`, and there is nothing else to set. Your runners call Costroid Platform. It never calls your GitLab, so the server can stand behind a firewall.

`costroid:connect` binds nothing there. It says whether your organization holds the server, and so does this command on your own machine, whose line names the tenant:

```sh
costroid connect --platform-url https://app.costroid.com --installation-id gitlab-instance:gitlab.example.com
```

Whoever holds the token can send rows and merges under the server's name, and no proof says otherwise. So rows, closures and sweeps from it are stored as `unverified`. A merge fact goes with the job's ID token.

To have merges verified, the administrator opens `/oauth/discovery/keys` on your GitLab in a browser and pastes what it shows under **Signing keys**, beside the server. These are public keys. The pull request then reads **Verified by your GitLab** once `costroid:merged` has run in the push to a protected default branch that holds the merge. Paste them again when your GitLab signs with a new key.

When the platform holds no signing key of your server for a token, `costroid merged` sends the fact again without the token, says so, and the fact is stored as `unverified` too. Once the key is pasted, start the `costroid:merged` job of that push again, and the merge is verified.

The platform must state [`integration/v0.15`](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.15#a-gitlab-the-tenant-runs). To one that does not, the commands send nothing and say why.

## On a server of your own

Where your company runs Costroid Platform on a server of its own, this page, [`docs/export.md`](export.md) and the recipes hold with that server's address in place of `https://app.costroid.com`: in `--platform-url`, in the action's `platform-url` and in `COSTROID_PLATFORM_URL`. One address stays. The audience of a proof is `https://app.costroid.com/tenants/<tenant id>` on every server.

The address is an https origin, and the runner must reach it. The runners that GitHub and GitLab.com lend call from the internet, so a server inside your network needs a runner there too.

### A certificate of your own

Where your company's own authority signed the server's certificate, a job that does not know the authority sends nothing and says `x509: certificate signed by unknown authority`. Three ways cure it, by where the job runs:

- **In the GitLab template.** Add a CI/CD variable `COSTROID_CA_FILE` of the type **File**, with the authority's certificate in PEM as its value. Every job of the template then trusts it beside the public authorities of its image. The jobs need it too where GitLab itself or [your mirror](mirror.md) holds such a certificate. A certificate is no secret, so leave the variable visible and unprotected, or the pipelines of merge requests do not get it.
- **On a machine of your own, outside a container.** Add the authority to the machine's. On Debian and Ubuntu, copy the certificate to `/usr/local/share/ca-certificates/` with a name that ends in `.crt`, and run `update-ca-certificates`. On Red Hat's systems, copy it to `/etc/pki/ca-trust/source/anchors/` and run `update-ca-trust`.
- **In any other job.** Write one file with the public authorities and yours, and name it in `SSL_CERT_FILE`. That file takes the place of the image's own, so with your certificate alone in it the job reaches no public host. As a step of a GitHub workflow, before Costroid's:

```sh
cat /etc/ssl/certs/ca-certificates.crt company-ca.pem >"$RUNNER_TEMP/trusted.pem"
echo "SSL_CERT_FILE=$RUNNER_TEMP/trusted.pem" >>"$GITHUB_ENV"
```

## When it sends nothing

A binding by a job's proof is current for 7 days after its last proof. When `GET /identity` lists the installation active and proven less than 20 hours ago, `connect` prints that it is bound and sends no proof. The daily run renews the binding, and a push on the same day costs one request.

A binding made through the GitHub App does not save the proof. The contract names it `github:` and the App installation's id, and `GET /identity` gives the owner's account id in its `owner_id`. The platform takes a batch only under the exact installation it names, and the recipes send their rows under `github-owner:`. So `connect` proves `github-owner:` whatever App binding the tenant holds of the same owner. The contract binds both kinds of id to one tenant side by side. `costroid doctor` states the `github-owner:` binding, and an App binding of the same owner on a line of its own.

Outside GitHub Actions and GitLab CI no proof exists. There `connect` needs `--installation-id`, and only reads whether the installation is bound:

```sh
costroid connect --platform-url https://app.costroid.com --installation-id github-owner:7204411
```

## When another tenant holds the owner

One owner belongs to one tenant at a time. A valid proof against an owner that another tenant holds answers `409 INSTALLATION_BOUND_ELSEWHERE` while that tenant's binding is current. A binding that no job renews goes stale 7 days after its last proof, and a valid proof from another tenant then displaces it. A binding made through the GitHub App outranks a job's proof. The contract's table [Who holds an owner](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.2#who-holds-an-owner) lists every case.

## What connect prints

Each line starts with `costroid:`. A refusal names the platform's status and code, then one sentence, and never the platform's own message.

| Code | The sentence |
| ---- | ------------ |
| `INSTALLATION_PROOF_UNPROTECTED_RUN` | Run costroid connect from a scheduled job, or protect the default branch and run it on a push there. |
| `INSTALLATION_BOUND_ELSEWHERE` | Another tenant holds this owner, and this proof does not outrank its binding, as docs/connect.md explains. |
| `INSTALLATION_PROOF_AUDIENCE_MISMATCH` | The proof names another tenant than the integration token, so set the ID token's aud to `<audience>`. |
| `INSTALLATION_PROOF_EXPIRED` | The proof is past its window or older than the binding's last change, so run the job again for a new one. |
| `INSTALLATION_PROOF_SUBJECT_MISMATCH` | The proof names another owner than `<installation>`, so run costroid connect in a job of that owner. |
| `INSTALLATION_PROOF_CLAIMS_INVALID`, `INSTALLATION_PROOF_SIGNATURE_INVALID`, `INSTALLATION_PROOF_MISSING` | The proof is not the ID token the CI system issued, so pass the job's own token unchanged. |
| `INSTALLATION_PROOF_ISSUER_UNTRUSTED` | The platform trusts proofs from GitHub Actions and GitLab.com only, so GitHub Enterprise Server cannot bind. |
| `INSTALLATION_PROOF_KEYS_UNAVAILABLE` | The platform could not read the CI system's keys, so run the job again. |
| `AUTH_TOKEN_INVALID` | The integration token is unknown, expired or revoked, so create one on Costroid Platform. |
| `AUTH_TOKEN_SCOPE` | The integration token needs identity:read and installations:write. |

The platform answers `INSTALLATION_PROOF_KEYS_UNAVAILABLE` when it cannot read the CI system's keys, and the same proof can be sent again inside its window. `connect` sends it once more after the platform's `Retry-After`, which is 60 seconds today, and prints that it does. It waits at most 120 seconds. When the `Retry-After` is absent or not a number of seconds, such as a date, `connect` waits 60 seconds. A `Retry-After` longer than 120 seconds ends the command with the sentence above, and so does a second refusal.

A code outside this table gets a sentence that points here, and the contract's [refusals](https://github.com/Costroid/costroid-schemas/tree/main/integration/v0.2#refusals) say what it means. [`docs/troubleshooting.md`](troubleshooting.md#connecting-to-costroid-platform) lists every other line.

| Exit code | Meaning |
| --------- | ------- |
| 0 | The installation is bound to the token's tenant, or the tenant holds [the GitLab you run](#on-a-gitlab-you-run) |
| 1 | The platform refused, and the line names its code |
| 2 | The command line is wrong |
| 125 | `connect` could not read its input, get a proof or reach the platform |
