# Contributing

## Developer Certificate of Origin

Every commit of a contributor carries a sign-off. There is no contributor licence agreement.

Sign off with `git commit -s`. The trailer states that you agree to the [Developer Certificate of Origin 1.1](https://developercertificate.org/):

```text
Signed-off-by: Your Name <you@example.com>
```

CI rejects a pull request with an unsigned commit. Contributions are licensed under Apache-2.0, the licence of this repository.

Commits the maintainers make with their automation carry a `Co-Authored-By` line. They are not signed and carry no `Signed-off-by`. The Developer Certificate of Origin and its CI check apply to pull requests from contributors.

## Changing the repository

1. Install Go 1.27, staticcheck and Docker. `make check` starts Postgres in Docker.
2. Make the change.
3. Run `make check`. It must exit 0.
4. Read [STYLE.md](STYLE.md). It is the bar for every public line.
5. Open a pull request with three sections: changed, deliberately unchanged, verified.

A package whose tests run an agent by name calls `agenttest.Main` from its `TestMain`, so a stub that refuses to run stands first on `PATH` for `claude`, `codex`, `node`, `npx` and `bunx`.

The docs follow `main`. When a change adds a command, a flag, a configuration key, an action input or an attribute that the latest release lacks, its docs carry the sentence that says it is in no release yet, the one `internal/docstest/unreleased_test.go` matches, and the test's list names the part. The release pin refuses each such sentence, so a release removes them and empties the list.

When a change adds, removes or updates a Go module, run `make notice` and commit the new `NOTICE` with it; `make check` fails until `NOTICE` names every module the binary links.

Commit messages use the imperative mood and say what changed and why.
