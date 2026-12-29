#!/usr/bin/env bash
# Installs one released costroid binary and refuses it unless its SHA-256 matches.
# It first refuses a stage the action does not have and, in stages report and
# ingest, an artifact that holds anything but the rows and the run object. In
# stage ingest such an artifact fails the step. In stage report it is deleted
# unread, the binary is installed from the release as ever, and the report
# posts a failed check that names the entries.
# Given no version and no sha256, it installs the release whose tag points at
# this action's commit, and takes the SHA-256 from that release's SHA256SUMS
# once cosign shows the release workflow signed it at that tag and commit.
# cosign reads Sigstore's trusted root from tuf-repo-cdn.sigstore.dev. Where it
# cannot, the step takes the copy the release carries, at the SHA-256 below.
# Given a mirror, every file comes from <mirror>/v<version>/ and from nowhere
# else. The version is then the workflow's, since no tag list is read, and the
# signature binds it to the action's commit. cosign comes from the mirror at the
# SHA-256 below, and checks the signature against Sigstore's trusted root from
# the mirror at the SHA-256 below, with no network.
# The commit comes from the release-commit input when it is set, as the report
# workflow sets it for the action it runs from its own checkout. Otherwise it
# comes from the action's checkout path, because an action called from another
# composite action gets an empty github.action_ref.
set -euo pipefail

repository=Costroid/costroid
issuer=https://token.actions.githubusercontent.com
release_tag='^v[0-9]+\.[0-9]+\.[0-9]+([-.][0-9A-Za-z.-]+)?$'
pin_hint="pin Costroid/costroid/action to the full commit SHA of a release tag, as the recipes do, or set both version and sha256"

# cosign v3.0.6 for each runner, as the cosign release's cosign_checksums.txt
# lists it, and Sigstore's trusted root, as version 14 of the targets.json of
# Sigstore's TUF repository lists it. An install from a mirror reads both, and
# one that cannot read the root from Sigstore's own host reads the root.
cosign_version=v3.0.6
declare -A cosign_sha256=(
  [amd64]=c956e5dfcac53d52bcf058360d579472f0c1d2d9b69f55209e256fe7783f4c74
  [arm64]=bedac92e8c3729864e13d4a17048007cfafa79d5deca993a43a90ffe018ef2b8
)
trusted_root_sha256=6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66

fail() {
  echo "costroid: $1" >&2
  exit 1
}

# check_stage refuses an empty or unknown stage and lists every stage, one line
# each, because the action has no default stage. The action always sets
# COSTROID_STAGE, empty when the workflow gives none. Run by itself, with the
# variable unset, the script installs, as stage install does.
check_stage() {
  case ${COSTROID_STAGE-install} in
    run | read | estimate | ingest | report | install | all) return ;;
    "") echo "costroid: stage is empty: set it to one of the stages below" >&2 ;;
    *) echo "costroid: stage '$COSTROID_STAGE' is not one of the stages below" >&2 ;;
  esac
  cat >&2 <<'STAGES'
  run      installs and runs the agent, then keeps its rows as an artifact
  read     reads a claude-code-action run that already ended, then keeps its rows
  estimate prices a Terraform plan or reads an estimate's file with no agent, then keeps its rows
  ingest   sends the kept rows to a ledger
  report   posts the check and the comment from the kept rows
  install  installs costroid and does nothing else
  all      runs the agent and the report in one job, so the agent holds the report's permissions
STAGES
  exit 1
}

# check_rows refuses the costroid-rows artifact unless each entry in it is one
# of the files the run stage keeps: the rows, the run object, the note of an
# estimate that was not there and the note of the resources a plan changes, or
# the agent's answer it keeps beside them, each as a plain file. Stage report takes the answer only when
# post-review is true. Stage ingest reads the rows alone, so it takes the
# answer whatever the setting and deletes it unread. The agent's job chose
# the names, so the first ten are printed with anything outside A-Z, a-z, 0-9,
# ., _, / and - as ?. No artifact at all leaves an empty directory, and the
# report then says the run left no rows. In stage report a refused artifact is
# deleted, an empty directory takes its place, and the step outputs refused and
# refused_count tell the report what it held.
#
# With a plan's result, each project's job kept an artifact of its own, and the
# entries are their rows and notes, each named by a digest of the project, beside
# the agent's where the workflow runs one. Stage ingest sends the ledger one file,
# so the rows of all are in one there, the agent's first, because costroid export
# reads the attempt that wrote them from the run object and their digest. The
# notes beside the file stay as they are.
check_rows() {
  local LC_ALL=C dir=$RUNNER_TEMP/costroid-rows-in entry kind count=0 names="" answer=false
  local kept='^costroid-rows\.(jsonl|(run|infrastructure|opportunities)\.json)$'
  if [[ -n ${COSTROID_PLAN_RESULT:-} ]]; then
    kept='^costroid-rows(\.run\.json|(-[0-9a-f]{16})?\.(jsonl|(infrastructure|opportunities)\.json))$'
  fi
  mkdir -p "$dir"
  while IFS= read -r -d '' entry && IFS= read -r -d '' kind; do
    if [[ $kind == f && $entry =~ $kept ]]; then
      continue
    fi
    if [[ $kind == f && $entry == costroid-review.md && ($COSTROID_STAGE == ingest || ${COSTROID_POST_REVIEW:-false} == true) ]]; then
      answer=true
      continue
    fi
    count=$((count + 1))
    if ((count <= 10)); then
      names+="${names:+, }${entry//[^A-Za-z0-9._\/-]/?}"
    fi
  done < <(find "$dir" -mindepth 1 -printf '%P\0%y\0')
  if [[ $answer == true && $COSTROID_STAGE == ingest ]]; then
    rm -- "$dir/costroid-review.md"
  fi
  if ((count == 0)); then
    if [[ -n ${COSTROID_PLAN_RESULT:-} && $COSTROID_STAGE == ingest ]]; then
      [[ ! -f $dir/costroid-rows.jsonl ]] || cat -- "$dir/costroid-rows.jsonl" >"$RUNNER_TEMP/costroid-rows-joined"
      find "$dir" -name 'costroid-rows-*.jsonl' -print0 | sort -z | xargs -0 -r cat -- >>"$RUNNER_TEMP/costroid-rows-joined"
      find "$dir" -name '*.jsonl' -delete
      mv -- "$RUNNER_TEMP/costroid-rows-joined" "$dir/costroid-rows.jsonl"
    fi
    return
  fi
  if [[ $COSTROID_STAGE != report ]]; then
    fail "the costroid-rows artifact holds $count entries besides the rows and the run object, so nothing was installed: $names"
  fi
  [[ -n ${GITHUB_OUTPUT:-} ]] || fail "GITHUB_OUTPUT is not set, so the report cannot be told the artifact was refused"
  rm -rf "$dir"
  mkdir "$dir"
  printf 'refused=%s\nrefused_count=%d\n' "$names" "$count" >>"$GITHUB_OUTPUT"
  echo "costroid: the costroid-rows artifact holds $count entries besides the rows and the run object, so the report reads none of it and fails its check: $names" >&2
}

check_stage
case ${COSTROID_STAGE-install} in
  report | ingest) check_rows ;;
esac

case $(uname -m) in
  x86_64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) fail "no release for $(uname -m)" ;;
esac
asset=costroid-linux-$arch

scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT

# mirror is printed in what the step says, so it names no user or password.
mirror=${COSTROID_MIRROR:-}
if [[ -n $mirror ]]; then
  [[ $mirror == https://* ]] || fail "mirror must be an https URL, got $mirror"
  authority=${mirror#https://}
  [[ ${authority%%/*} != *@* ]] || fail "mirror names a user or a password, which this step would print: give the mirror's address alone"
  mirror=${mirror%/}
fi

# release prints the address of the release's files: the mirror's folder for
# the release when there is one, and the release's page on github.com when not.
release() {
  if [[ -n $mirror ]]; then
    echo "$mirror/v$version"
  else
    echo "https://github.com/Costroid/costroid/releases/download/v$version"
  fi
}

download() {
  curl --fail --silent --show-error --location --proto '=https' --output "$scratch/$1" "$(release)/$1"
}

# fetch downloads one file of the release, and fails the step naming the
# mirror when the mirror does not hold it.
fetch() {
  download "$1" && return
  [[ -z $mirror ]] || fail "could not download $1 of v$version from $(release)/, so nothing was installed"
  return 1
}

# action_commit prints the commit whose release to install. release-commit
# comes first: find_release holds it to a release's tag and read_signed_sum to
# the signature, as either source below. Without it, the runner checks a
# remote action out at _actions/<owner>/<repo>/<ref>/<path>, and that path
# holds the commit even where github.action_ref is empty or names the calling
# action, so it wins over the ref. Any other path, such as one named by a tag,
# leaves the ref.
action_commit() {
  local path=${GITHUB_ACTION_PATH:-}
  if [[ -n ${COSTROID_RELEASE_COMMIT:-} ]]; then
    echo "$COSTROID_RELEASE_COMMIT"
  elif [[ $path =~ /_actions/$repository/([0-9a-f]{40})/action$ ]]; then
    echo "${BASH_REMATCH[1]}"
  else
    echo "${COSTROID_ACTION_REF:-}"
  fi
}

# tags_at prints the tags that point at a commit. An annotated tag's own object
# is not a commit, so its peeled line, which ends in ^{}, names the commit.
tags_at() {
  awk -v commit="$1" '
    { name = $2; sub(/^refs\/tags\//, "", name) }
    name ~ /\^\{\}$/ { sub(/\^\{\}$/, "", name); peeled[name] = $1; next }
    { plain[name] = $1 }
    END {
      for (name in plain) {
        target = plain[name]
        if (name in peeled) target = peeled[name]
        if (target == commit) print name
      }
    }'
}

# find_release sets version to the release whose tag points at the commit. Two
# release tags on one commit are one build: a release wins over a pre-release,
# and the higher of two wins.
find_release() {
  local commit=$1 tags candidate tag=""
  [[ $commit =~ ^[0-9a-f]{40}$ ]] || fail "the action's ref '$commit' is not a commit SHA: $pin_hint"
  tags=$(GIT_TERMINAL_PROMPT=0 git ls-remote --tags "https://github.com/$repository") ||
    fail "could not list the tags of $repository"
  while IFS= read -r candidate; do
    if [[ -z $tag || $candidate != *-* || $tag == *-* ]]; then
      tag=$candidate
    fi
  done < <(tags_at "$commit" <<<"$tags" | { grep --extended-regexp "$release_tag" || true; } | sort --version-sort)
  [[ -n $tag ]] || fail "$commit is not the commit of a release of $repository: $pin_hint"
  version=${tag#v}
}

# signed runs cosign, $1, on SHA256SUMS for the tag and the commit, and sets
# said to what it printed. With no --trusted-root, cosign reads Sigstore's from
# Sigstore's own host.
signed() {
  local cosign=$1 tag=$2 commit=$3
  shift 3
  said=$("$cosign" verify-blob --bundle "$scratch/SHA256SUMS.sigstore.json" "$@" \
    --certificate-identity "https://github.com/$repository/.github/workflows/release.yml@refs/tags/$tag" \
    --certificate-oidc-issuer "$issuer" \
    --certificate-github-workflow-sha "$commit" \
    "$scratch/SHA256SUMS" 2>&1)
}

refused() {
  echo "$said" >&2
  fail "the signature on SHA256SUMS of $1 does not verify, so nothing was installed"
}

# read_signed_sum sets sum to the binary's line of SHA256SUMS, once cosign
# shows that the release workflow signed SHA256SUMS at the tag, from the commit.
read_signed_sum() {
  local commit=$1 tag=v$version cosign=cosign root="" said unread
  fetch SHA256SUMS || fail "$tag has no SHA256SUMS"
  fetch SHA256SUMS.sigstore.json || fail "$tag has no signature for SHA256SUMS"
  if [[ -n $mirror ]]; then
    cosign=$(mirrored_cosign)
    fetch trusted_root.json
    root=$scratch/trusted_root.json
  elif ! signed "$cosign" "$tag" "$commit"; then
    # Without Sigstore's trusted root cosign checks nothing, so the release is
    # not at fault: a runner whose egress blocks Sigstore's host reads so.
    # cosign 3.0 says the first, and 3.1 the second.
    [[ $said == *"trusted root is required"* || $said == *"getting trusted root from TUF"* ]] || refused "$tag"
    unread="cosign could not read Sigstore's trusted root from tuf-repo-cdn.sigstore.dev"
    if ! download trusted_root.json 2>/dev/null; then
      echo "$said" >&2
      fail "$unread, and $tag carries no copy of it, so the signature on SHA256SUMS of $tag was not checked and nothing was installed: let the job reach that host, or name a mirror"
    fi
    echo "costroid: $unread, so it checks the signature with the copy $tag carries, whose SHA-256 this step holds" >&2
    root=$scratch/trusted_root.json
  fi
  if [[ -n $root ]]; then
    echo "$trusted_root_sha256  $root" | sha256sum --check --status ||
      fail "trusted_root.json from $(release)/ is not the Sigstore trusted root whose SHA-256 this step holds, so nothing was installed"
    signed "$cosign" "$tag" "$commit" --trusted-root "$root" || refused "$tag"
  fi
  echo "$said" >&2
  sum=$(awk -v name="$asset" '$2 == name { print $1 }' "$scratch/SHA256SUMS")
  [[ $sum =~ ^[0-9a-f]{64}$ ]] || fail "SHA256SUMS of $tag holds no line for $asset"
}

# mirrored_cosign prints the path of cosign from the mirror, once it matches
# its pin for this runner.
mirrored_cosign() {
  local name=cosign-linux-$arch
  fetch "$name"
  echo "${cosign_sha256[$arch]}  $scratch/$name" | sha256sum --check --status ||
    fail "cosign $cosign_version from $(release)/ does not match its pinned SHA-256, so nothing was installed"
  chmod 0755 "$scratch/$name"
  echo "$scratch/$name"
}

version=${COSTROID_VERSION:-}
sum=${COSTROID_SHA256:-}
if [[ -z $version && -z $sum ]]; then
  [[ -z $mirror ]] || fail "set version to the release this action's commit belongs to: with a mirror, the step reads no tag from github.com"
  commit=$(action_commit)
  find_release "$commit"
  read_signed_sum "$commit"
  echo "costroid: installing $version, the release at this action's commit, checked by its signature" >&2
elif [[ -n $mirror && -z $sum ]]; then
  [[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+([-.][0-9A-Za-z.-]+)?$ ]] || fail "version must be a release number, got '$version'"
  commit=$(action_commit)
  [[ $commit =~ ^[0-9a-f]{40}$ ]] || fail "the action's ref '$commit' is not a commit SHA: $pin_hint"
  read_signed_sum "$commit"
  echo "costroid: installing $version from $(release)/, the release at this action's commit, checked by its signature" >&2
elif [[ -z $version || -z $sum ]]; then
  fail "set both version and sha256, or neither to install the release this action is pinned to"
fi
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+([-.][0-9A-Za-z.-]+)?$ ]] || fail "version must be a release number, got '$version'"
[[ $sum =~ ^[0-9a-f]{64}$ ]] || fail "sha256 must be 64 lowercase hex characters"

fetch "$asset" ||
  fail "could not download $asset of v$version from $(release)/, so nothing was installed: check that $version is a release of $repository"
echo "$sum  $scratch/$asset" | sha256sum --check --status ||
  fail "the binary for $version does not match the pinned SHA-256"

bin=$RUNNER_TEMP/costroid-bin
mkdir -p "$bin"
install -m 0755 "$scratch/$asset" "$bin/costroid"
echo "$bin" >>"$GITHUB_PATH"
