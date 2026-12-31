# Move to a newer release, or take Costroid out

Your workflow runs the release it pins, and nothing moves that pin for you. This page moves it, and removes Costroid from a repository.

## Move to a newer release

Start with [the changelog](../CHANGELOG.md). Where a release asks something of you, its entry opens with "Before you move the pin". Read that part of each release between yours and the new one.

If you [host a ledger](ledger.md), [move it first](#move-the-ledger). A ledger takes the rows of its own release and of those before it.

1. [Install the newer binary](install.md) on your machine. `costroid version` prints the release it is.
2. On a branch, run the `init` command that wrote the file, with the same flags and `--force`:

   ```sh
   costroid init github --agent claude --force
   ```

3. Read `git diff`. `--force` writes the whole file, so put back the lines you had changed, such as a budget or a directory. `init` leaves `costroid.yml` alone: change the release in its first line, which names the schema your editor reads.
4. Run `costroid doctor`. It compares each pin with the commit of its release.
5. Open the pull request. It runs the newer release already.

The command writes the same file on each system: `costroid init gitlab`, `costroid init azure --agent none` and `costroid init --ci jenkins`. In a clone from a GitHub Enterprise Server, it is `costroid init --agent none`.

### Move the pins by hand

A workflow that `init --existing` patched and a recipe that you copied have no command that writes them again. Find their pins:

```sh
git grep -nE "Costroid/costroid/|COSTROID_(VERSION|COMMIT)"
```

On GitHub, each line pins a commit and names its release in a comment. Elsewhere, `COSTROID_VERSION` is the release and `COSTROID_COMMIT` its commit. Change both, in every line, to the same release. This prints the commit of a release:

```sh
git ls-remote https://github.com/Costroid/costroid 'refs/tags/v1.0.0-alpha.78^{}'
```

A recipe can change between two releases in more than its pins, so compare yours with the one in [`recipes/`](../recipes) at the new release.

### Move the ledger

The service brings its database up to date as it starts. An older release then refuses that database, so take a copy with `pg_dump` first.

- **Docker Compose.** Check out the new release's tag. Set `COSTROID_IMAGE` to its image and every other variable to the value it had, then run `docker compose -f deploy/compose.yaml up -d` again.
- **Helm.** Run your `helm install` command with `upgrade` in place of `install`, the new release's chart and its `image.tag`.

## Take Costroid out

1. **Stop requiring the check.** Where a branch rule requires `costroid`, take it out of the rule first. A required check that no workflow posts blocks every merge.
2. **Turn receipts off.** Each developer who turned them on runs `costroid receipt off` in their clone. It also prints the address of each comment it left.
3. **Remove the files.** `git grep -il costroid` lists them:

   | File | Where |
   | --- | --- |
   | `.github/workflows/costroid.yml`, `costroid-connect.yml`, `costroid-follow-up.yml` | GitHub |
   | `.gitlab/costroid.yml`, and its line under `include` in `.gitlab-ci.yml` | GitLab |
   | `.azuredevops/costroid.yml` | Azure DevOps |
   | `costroid.jenkinsfile` | Jenkins |
   | `costroid.yml` and `costroid-usage.yaml` | Everywhere |
   | `.agents/skills/costroid`, `.claude/skills/costroid` | Where `init --skills` wrote them |

   In a workflow of your own, take out Costroid's steps and the job that reports.
4. **Delete the secrets** that nothing else reads: the agent's key, the cloud credential of a plan, a GitLab token for the notes, `COSTROID_PLATFORM_TOKEN`. End each one where it was made too.
5. **Remove the ledger**, if you host one. `docker compose -f deploy/compose.yaml down --volumes` deletes its rows as well. [Helm keeps them](ledger.md#helm) until you delete the Secret and the volume.
6. **Remove the binary** and the prices it kept: `~/.local/bin/costroid`, and `costroid` in your cache directory, which is `~/.cache` on Linux and `~/Library/Caches` on macOS.

The comments and checks on earlier pull requests stay. Costroid sent your figures nowhere but there, unless you gave it a ledger, Costroid Platform or [another tool](export.md) to send them to.
