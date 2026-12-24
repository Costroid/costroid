#!/usr/bin/env bash
# The made repository of the kubernetes-check workflow, and the comment that a
# change to it gets.
#
#   scripts/kubernetes-check.sh repository DIR
#     makes a Git repository in DIR, with one commit of the files under
#     scripts/kubernetes-check/before and one that changes some of them.
#   scripts/kubernetes-check.sh build FILE
#     has the action's install script, FILE, take the costroid that this commit
#     built once it has installed the release.
#   scripts/kubernetes-check.sh compare FILE
#     holds the comment that costroid report --preview printed to
#     scripts/kubernetes-check/comment.md, with each amount and month left out,
#     since those are of the day.
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/kubernetes-check

usage() {
  echo "usage: scripts/kubernetes-check.sh repository DIR | build FILE | compare FILE" >&2
  exit 2
}

commit() {
  git -C "$1" add --all
  git -C "$1" -c user.name=check -c user.email=check@example.com -c commit.gpgsign=false commit --quiet --message "$2"
}

# reads prints what a person reads of a comment above its last section.
reads() {
  sed -E -e '/^Costroid is the cost check for pull requests\./,$d' \
    -e 's/USD [0-9]+(\.[0-9]+)?/USD N/g' \
    -e 's/\b20[0-9]{2}-[0-9]{2}\b/MONTH/g' \
    -e 's/\b[A-Z][a-z]+ 20[0-9]{2}\b/MONTH/g' "$1"
}

[[ $# -eq 2 ]] || usage
case $1 in
  repository)
    mkdir -p "$2"
    git -C "$2" init --quiet
    cp -R "$here/before/." "$2"
    commit "$2" "What stands"
    cp -R "$here/after/." "$2"
    commit "$2" "The change"
    ;;
  build)
    # shellcheck disable=SC2016 # the install script expands them
    echo 'install -m 0755 "$RUNNER_TEMP/built/costroid" "$bin/costroid"' >>"$2"
    ;;
  compare)
    diff --unified "$here/comment.md" <(reads "$2") ||
      {
        echo "kubernetes-check: the comment is not the one that scripts/kubernetes-check/comment.md holds" >&2
        exit 1
      }
    ;;
  *) usage ;;
esac
