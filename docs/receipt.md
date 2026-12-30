# Show your own sessions on the pull request

Costroid's check counts what the agent spent in CI. Work you did with Claude Code on your own machine, on the same branch, never reaches a CI run. `costroid receipt on`, run once in your clone, counts the tokens of those sessions and posts them as one comment on your pull request with each `git push`. The next report prices the comment and states it on one line, apart from the run's cost. `costroid receipt` alone says what those sessions cost at list prices. Into a file or a pipe it prints the same comment, for you to post yourself.

No budget, rule, total or verdict reads a receipt. The check, its title, its conclusion and the step's outputs are the same bytes with or without one.

## Privacy

`costroid receipt` reads token counts and the few facts beside them from the session files on your machine: the model, with its service tier and region, the agent's version, the session's id, the times it ran, of which the receipt keeps the days, the working directory it ran in and the branch it recorded. It compares the working directory with the repository's and never prints it. It does not read a prompt, an answer, a tool's input or output, or a file's contents. It prints the receipt, or its price, and sends nothing anywhere: you read it and post it yourself, or you turn on [a receipt with each push](#post-one-with-each-push), which shows you the comment and who can read it before you say yes. Once posted, everyone who can read the pull request can read it. Token counts with their days say when, and roughly how much, you worked with an agent on this branch. If you do not want that on the pull request, do not post the receipt: the check, the budget and the run's figures are the same without it.

## Post one with each push

Run this once in your clone, in a terminal, on the branch you work on:

```sh
costroid receipt on
```

It shows the exact comment it would post now, who can read it (on a public repository, everyone on the internet), the account it goes up as and each file it writes. It does nothing until you type `yes`. No flag answers for you, and it refuses to run where nobody is at a terminal. It cannot tell a coding agent that types the answer from you.

From then on, each `git push` of a branch brings one comment on your own pull request up to date, before the push's own run starts. Later pushes edit that comment, so reviewers do not get a new one each time. The push says so in one line, and names the comment:

```text
costroid: posted the counts of 3 Claude Code sessions as octocat on https://github.com/example/widgets/pull/7#issuecomment-2471000001; costroid receipt off stops this
```

Every login, count and link in that line is an example.

### What it writes on your machine

| Where                         | What                                                                                              |
| ----------------------------- | ------------------------------------------------------------------------------------------------- |
| `.git/config` of the clone    | Your yes: the repository, your account, its visibility and the version of the receipt's fields    |
| The same file, from Git 2.54  | A `pre-push` hook that runs `costroid receipt post`. Every other hook runs beside it              |
| `.git/hooks/pre-push`         | The same hook, for a Git before 2.54, where no such file exists and `core.hooksPath` is not set   |
| `.claude/settings.local.json` | A Claude Code hook that runs it after `gh pr create`                                              |
| `.git/info/exclude`           | A line that keeps that file out of your commits, unless Git ignores it already                    |

No commit can write `.git/config`, so no repository can say yes for you. One clone needs one yes, however many worktrees it has. The Claude Code hook is there because the first push of a branch comes before its pull request exists. A pull request opened another way gets its receipt with the next push.

Where another tool holds the hooks, such as Husky, or a `pre-push` hook exists already on an older Git, `receipt on` leaves it alone and prints the line to add:

```sh
command -v costroid >/dev/null && costroid receipt post "$@" || true
```

The line can be committed for a team: it does nothing for a person who has no `costroid` or never said yes. Git gives a `pre-push` hook the remote's name and address and, on standard input, what is pushed. A hook manager that does not pass both on needs `costroid receipt post` with nothing after it, which takes the branch's last commit for the one pushed.

### What a push does

`costroid receipt post` reads your pull request and writes the comment through [GitHub's own CLI](https://cli.github.com), under your own sign-in, so Costroid holds no token. It reads no file of the branch you checked out. It takes at most 5 seconds and exits 0 whatever happens, so it never stops a push. It posts nothing, and says so, when:

- no pull request is open for the branch yet,
- the pull request is another account's, or comes from a fork, since a report reads neither,
- no session is counted on the branch,
- `gh` is missing, is not signed in, or GitHub does not answer in time.

`git push --no-verify` skips one push.

### When your yes ends

Your yes covers what you were shown. It ends when the remote is another repository, when `gh` is signed in as another account, when a release changes the receipt's fields, or when more people can read the repository than before, such as a private one that becomes public. Each push then warns you and posts nothing until you run `costroid receipt on` again.

### See it, and turn it off

`costroid receipt status` says whether receipts are on in the clone, names each file that holds something of it, and links the comment. `costroid receipt off` removes what `receipt on` wrote and prints the address of each comment it left on your last 50 pull requests, for you to delete. Mail that GitHub sent stays sent.

## Print a receipt

Run the command in the repository, on the pull request's branch:

```sh
costroid receipt
```

At a terminal it says what the sessions cost: the amount at list prices, a table of the sessions and requests by model and, where there are several, what the session used last cost. The branch needs no commit yet: only the comment names one. The prices are those of the catalog this release holds. A Claude subscription bills its own price in place of that amount. For the comment, send the output to a file:

```sh
costroid receipt > receipt.md
```

Standard output is then the comment's body alone, with the counts and no amount. Standard error says what the requests cost, how many it counted and how many it left out, and why. Read the body, then post it as a comment of its own. GitHub's own CLI posts it as printed:

```sh
costroid receipt | gh pr comment <number> --body-file -
```

Or paste the body into a new comment in the browser. A browser can store a comment with CRLF line endings, and a copy can gain or lose a final line feed: the report reads each CRLF as LF and ignores blank lines after the closing fence, and changes nothing else, so a space added at the end of a line refuses the receipt.

Printing opens no connection and holds no token. The command refuses to run in a CI job, where the run's own rows already hold the agent's sessions, and on a detached head, which has no branch. A receipt holds the sessions of Claude Code alone.

The receipt of a forked session starts where the fork began, so it can come to less than the whole conversation. The fork's file repeats the requests of the session it was begun from, and those stay with that session, on the branch they were made on. Where the first session's file is gone, the fork's is the only record of them, and they count on the fork's branch.

## The cost of your last session

```sh
costroid receipt --last
```

It prices one session, the one of Claude Code or Codex used last, on any branch. In a git repository it looks at the sessions that ran in any of its worktrees. Elsewhere it looks at those that ran in the current directory or under it. A session that began in a directory above and came here later is one of them. Of a forked Claude Code session, the cost starts where the fork began: what came before is the first session's.

```text
USD 0.029324 at list prices: the last Codex session in this directory.

Session 00000000-0000-4000-8000-000000000001 began 2026-11-07 13:28 UTC and was
last used 2026-11-07 13:28 UTC.

Model        Requests  At list prices
gpt-6.1-sol  2         USD 0.029324
```

A last line names the catalog the prices are of, and says that a subscription bills its own price in place of this amount.

The session counts whole, with its subagents, wherever it went and whatever branch it was on. Its web searches are in the amount where the catalog states a price for them, and a warning counts them where it states none. A model the catalog does not name takes the [fallback price](catalog.md#the-fallback-tier), never zero, and a warning names it, as `costroid receipt` does.

Neither agent's files say that a session has ended. Inside a Claude Code session the command knows its own session and says that it is still running. Of any other session written to in the last 5 minutes it says how long ago, because the amount grows with each request. A session you took up again counts from its first request, on whatever day that was.

For the sessions of the past weeks together, run [`costroid sessions`](sessions.md).

It reads Claude Code's files under `CLAUDE_CONFIG_DIR` or `~/.claude`, and Codex's under `CODEX_HOME` or `~/.codex`. It opens no connection, writes no file, and its output is for you to read, not a comment to post. It refuses to run in a CI job.

## What it counts

Claude Code writes one session file per session under `CLAUDE_CONFIG_DIR`, or `~/.claude` when that is not set. Each line records the working directory and the git branch of the request it answers. A request counts when both hold:

- The working directory its line recorded is the repository's root, or under it, for any worktree `git worktree list` names.
- The branch its line recorded is the branch checked out.

A session that began in a directory above the repository counts from the requests it made here, and standard error names that directory. The comment does not.

A session that moved to another branch counts up to the line where it moved. A subagent's requests count under the session that started it, by the same rule.

The oldest entry of the branch's reflog on your machine is the lower bound: a request made before it is not counted, so a branch name used again does not count the earlier branch's sessions. When the reflog holds no entry for the branch, the receipt states `since` as null and has no lower bound.

The receipt holds one entry per session, model, service tier and region: the requests counted, the largest input of any one of them, the token counts by billed class, and the first and last UTC day. A receipt holds at most 150 entries in one comment of at most 65,536 bytes. Past that, the oldest sessions are left out whole, and `sessions_omitted` counts them.

What a receipt cannot see, so its count can read low: planning on the base branch before the branch existed, a session on another machine, in another clone or in a container, a session Claude Code deleted under its `cleanupPeriodDays` setting, a session that wrote no file, and a request Claude Code wrote to no session file. Work on the branch unrelated to the change counts, so it can read high. A receipt is never evidence that a pull request was cheap.

The receipt's contract is [`receipt/v0.1`](https://github.com/Costroid/costroid-schemas/tree/main/receipt/v0.1), or [`receipt/v0.2`](https://github.com/Costroid/costroid-schemas/tree/main/receipt/v0.2), which adds the commit the receipt was written for and counts what it leaves out. The report reads both, and `costroid receipt` writes the second. Versions up to 1.0.0-alpha.55 read the first alone, so a report of one of them refuses a receipt of this release. In each, every string is a closed word, a day or a pattern, and a key the contract does not define refuses the whole receipt. A receipt states counts and never an amount.

## Turn it on

A workflow asks for receipts with `receipts: "true"` on the step that uses `Costroid/costroid/action` with `stage: report`:

```yaml
        with:
          stage: report
          receipts: "true"
```

It is off by default, and only the report's step reads it: `costroid lint-recipes` and `costroid lint` name a step of another stage that sets it. The report job needs no permission it does not hold: it lists the pull request's comments already to find its own.

### Have init write it

`costroid init github --agent <agent> --receipts` writes the workflow with that line in place, for any agent and for `none`, which prices infrastructure alone. For a workflow you already run, `costroid init github --existing <workflow> --receipts` prints a patch that holds it. Where the report is one call to [Costroid's report workflow](existing-workflow.md#the-report-job-in-one-call), the line goes under that job's `with:`. GitLab, Azure DevOps and Jenkins refuse the flag, because the report reads receipts on GitHub alone.

One person turns this on for the repository. Each developer turns on their own receipts, with `costroid receipt on`.

### Which comment is read

The report reads the newest comment that opens with `<!-- costroid:receipt -->` and that the pull request's author posted. It reads no other account's comment, and never takes Costroid's own comment for a receipt. A fork's pull request gets no receipt in this release, and neither does a merge request on GitLab.

The line appears on the first report after the comment is posted: push a commit, or re-run the report job. A receipt posted, edited or deleted after a report leaves that report as it was.

### When the comment was edited

The author can edit the comment in place of posting a new one. The next report asks GitHub who last edited it. When GitHub names the pull request's author, the report reads the text that edit left, and the line states the day of the edit. When GitHub names another account or an App, or names no one, the receipt is refused for `receipt_edited`: anyone who can write to the repository can edit another person's comment, and the counts would no longer be the author's. It is refused too when GitHub does not answer, and the report's log says so. Versions up to 1.0.0-alpha.55 refuse every edited receipt.

A recorded run read the last editor on a public repository, with a token that holds no permission but to read pull requests. No run in a private repository is recorded yet.

## What the line says

The comment, the check run's summary and the job summary carry the same line right under the verdict, above the run's figures:

```text
Developer-machine sessions, unchecked: USD 11.4619213 at list (List-equivalent, not billed), 2 sessions of Claude Code from 2026-11-18 to 2026-11-20 (UTC), as `octocat` stated them in [a comment](https://github.com/example/widgets/pull/7#issuecomment-2471000001) on 2026-11-20. One machine, Claude Code alone. It counts tokens alone, never a web search. No budget reads this figure, and it is not added to the run's.
```

Every figure, login, day and link in that line is an example.

The report prices the counts at the catalog its own binary carries, never at a price the receipt states. The basis is list-equivalent: a session file does not say how the session was billed. A model the catalog does not name takes a [fallback price](catalog.md#the-fallback-tier), never zero. A session the run's own rows also hold is left out of the receipt, so no session counts twice: `sessions`, in the line and in the result object, counts the sessions read after those are left out, and the line names how many were left out when any were.

The provider charges for each web search its own tool ran beside the tokens. A receipt has no field for them, so the figure never holds them, and the line says so. `costroid receipt` warns on standard error how many it found.

Where the workflow asks for receipts and the author posted none, the line says so:

```text
No developer-machine sessions are stated for this pull request, so what agents cost there is not known. The figures here are the CI run's alone. `costroid receipt on`, run once in a clone, states them with each push.
```

On a pull request that an App opened, such as an update of a dependency, the line is left out.

### What the figure is a part of

A receipt is one machine's count, so the line never calls it the cost of the change. It says what it knows to be missing:

| The line says                                                  | When                                                                                      |
| -------------------------------------------------------------- | ----------------------------------------------------------------------------------------- |
| `One machine, Claude Code alone.`                              | Always                                                                                    |
| `It leaves out 2 sessions it could not read and …`             | The receipt counts sessions or requests it left out, and names the reason for each        |
| `It was written 2 commits before this head.`                   | The receipt names its commit, and commits followed it                                     |
| `It was written for a commit this pull request does not list.` | The branch was rewritten since                                                            |
| `1 other account has commits on this pull request, and …`      | GitHub ties a commit to a person other than the author. Commits of an App are not counted |

The second, third and fourth need a receipt of version 0.2, which this release writes. The two figures, the run's and the receipt's, are never added, and no share of one in the other is stated.

A receipt the report refuses reads none of its sessions, and the line says why:

| Code                   | Why                                                                                 |
| ---------------------- | ----------------------------------------------------------------------------------- |
| `receipt_edited`       | Another account edited the comment last, or GitHub names no one. Post a new comment |
| `receipt_other_branch` | The receipt names another branch than the pull request's                            |
| `receipt_invalid`      | The comment is not a valid receipt. `costroid receipt` prints a valid one           |
| `receipts_off`         | `costroid.yml` on the base branch turns receipts off                                |

Where amounts are withheld, the line names the sessions, the days and the comment, and no amount. It says that web searches are left out and not how many, because their number times the public price is an amount.

The result object states the receipt under `receipts`, as [`result/v0.13`](https://github.com/Costroid/costroid-schemas/tree/main/result/v0.13#receipts) defines it: the comment's id, its creation time and the SHA-256 of its body, then the sessions, the days and the figure, or the code it was refused for. It names no login. A report that holds no receipt writes the object it wrote before, byte for byte.

## Turn it off

Set `comment.receipts` to `false` in `costroid.yml` on the base branch:

```yaml
comment:
  receipts: false
```

The report reads the base branch's file, so a pull request cannot turn receipts back on. A receipt posted where they are off is refused for `receipts_off`, and none of its sessions is read.
