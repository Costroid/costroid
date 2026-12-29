#!/bin/sh
# Installs one release of costroid on Linux or macOS, amd64 or arm64.
#
# Read it before you run it. It downloads SHA256SUMS and its signature,
# SHA256SUMS.sigstore.json, into a temporary directory from the release's page,
# https://github.com/Costroid/costroid/releases/download/v<version>/. cosign
# checks that Costroid's release workflow signed SHA256SUMS at this release's
# tag and commit. Only then does it download costroid-<os>-<arch>, the binary
# for this machine, from the same page. The binary must match its line in
# SHA256SUMS, and only then is it copied to DIRECTORY as costroid.
#
# cosign reads Sigstore's trusted root, the keys it checks a signature with,
# from tuf-repo-cdn.sigstore.dev. Where it cannot, the script downloads the
# copy the release carries, trusted_root.json, says so, and has cosign check
# the same signature against that. The copy must match the SHA-256 this script
# holds for it.
#
# The check runs the cosign on PATH when it is 3 or later. Otherwise the script
# first downloads cosign-<os>-<arch> into the same temporary directory from
# https://github.com/sigstore/cosign/releases/download/v3.0.6/, and runs it
# only when its SHA-256 is the one this script holds for that machine. Nothing
# is installed on SHA256SUMS alone.
#
# With COSTROID_MIRROR set to an https URL, every file comes from
# COSTROID_MIRROR/v<version>/ and from nowhere else: the release's files under
# the release's names, cosign-<os>-<arch> when no cosign 3 or later is on PATH,
# and trusted_root.json, held to its SHA-256 as above. cosign then checks the
# same signature, at the same tag and commit, against that file with no
# network. The mirror page of the documentation, docs/mirror.md, says how to
# fill a mirror.
#
# It asks for no privilege and changes nothing outside DIRECTORY. The temporary
# directory is removed when it ends. Its last line is the command to run next.
#
# Usage: sh costroid-install.sh [DIRECTORY]
#        COSTROID_MIRROR=https://mirror.example.com/costroid sh costroid-install.sh
#
# DIRECTORY defaults to $HOME/.local/bin. It needs curl.
set -eu

# The release workflow writes the release's version and commit into the copy
# it attaches to that release.
version=
commit=

# The cosign the GitLab template pins.
cosign_version=v3.0.6

# Sigstore's trusted root, trusted_root.json, as version 14 of the targets.json
# of Sigstore's TUF repository lists it. An install from a mirror checks the
# signature against this file alone, and so does an install that cannot read
# the root from Sigstore's own host.
trusted_root_sha256=6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66

repository=https://github.com/Costroid/costroid
issuer=https://token.actions.githubusercontent.com

fail() {
  echo "costroid: $1" >&2
  exit 1
}

[ -n "$version" ] && [ -n "$commit" ] ||
  fail "this copy names no release: download costroid-install.sh from the release you want to install"
directory=${1:-$HOME/.local/bin}

# The mirror is printed in what the script says, so it names no user or
# password.
mirror=${COSTROID_MIRROR:-}
case $mirror in
  '') ;;
  https://*)
    authority=${mirror#https://}
    case ${authority%%/*} in
      *@*) fail "COSTROID_MIRROR names a user or a password, which this script would print: give the mirror's address alone" ;;
    esac
    mirror=${mirror%/}
    ;;
  *) fail "COSTROID_MIRROR must be an https URL, got $mirror" ;;
esac

case $(uname -s) in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) fail "no release for $(uname -s)" ;;
esac
case $(uname -m) in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) fail "no release for $(uname -m)" ;;
esac
binary=costroid-$os-$arch
# The SHA-256 of cosign-<os>-<arch> at cosign_version, as the cosign release's
# cosign_checksums.txt lists it.
case $os-$arch in
  linux-amd64) cosign_sha256=c956e5dfcac53d52bcf058360d579472f0c1d2d9b69f55209e256fe7783f4c74 ;;
  linux-arm64) cosign_sha256=bedac92e8c3729864e13d4a17048007cfafa79d5deca993a43a90ffe018ef2b8 ;;
  darwin-amd64) cosign_sha256=4c3e7af8372d3ca3296e62fa56f23fcbb5721cc6ac1827900d398f110d7cd280 ;;
  darwin-arm64) cosign_sha256=5fadd012ae6381a6a29ff86a7d39aa873878852f1073fc90b15995961ecfb084 ;;
esac

command -v curl >/dev/null 2>&1 || fail "curl is not on PATH"
if command -v sha256sum >/dev/null 2>&1; then
  sha256() { sha256sum "$1" | cut -d ' ' -f 1; }
elif command -v shasum >/dev/null 2>&1; then
  sha256() { shasum -a 256 "$1" | cut -d ' ' -f 1; }
else
  fail "neither sha256sum nor shasum is on PATH"
fi

scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
trap 'exit 130' INT TERM

# A terminal sees curl's progress bar on the two downloads that take seconds,
# cosign and the binary.
if [ -t 2 ]; then long=--progress-bar; else long=--silent; fi
download() {
  curl --fail "${3:---silent}" --show-error --location --proto '=https' --output "$scratch/$1" "$2/$1"
}

release=$repository/releases/download/v$version
cosign_release=https://github.com/sigstore/cosign/releases/download/$cosign_version
from=
if [ -n "$mirror" ]; then
  release=$mirror/v$version
  cosign_release=$release
  from=" from $release/"
fi

# untrusted ends the script when curl's exit code $1 says that it does not
# trust the server's certificate, which a new download would not change. That
# is a mirror, or a network that opens TLS, with a company's own authority.
untrusted() {
  [ "$1" -ne 60 ] ||
    fail "curl does not trust the certificate that answered for $2, so nothing was installed: name a file with your company's authority in CURL_CA_BUNDLE, as $repository/blob/main/docs/mirror.md#a-certificate-of-your-own shows"
}

# fetching_cosign says why the script downloads cosign, and from where.
fetching_cosign() {
  if [ -n "$mirror" ]; then
    echo "costroid: $1, so this script downloads cosign $cosign_version from $release/ to its temporary directory, checks it against the SHA-256 it holds and removes it afterwards" >&2
  else
    echo "costroid: $1, so this script downloads cosign $cosign_version to its temporary directory, checks it against the SHA-256 it holds and removes it afterwards" >&2
  fi
}

# cosign starts empty, so nothing in the environment can name it. It is set
# only to a cosign on PATH that states 3 or later, or to the one this script
# downloads once it matches its pin, and every install runs it.
cosign=
on_path=$(command -v cosign 2>/dev/null) || on_path=
if [ -n "$on_path" ]; then
  stated=$("$on_path" version 2>&1 | awk '$1 == "GitVersion:" { print $2; exit }')
  major=${stated#v}
  major=${major%%.*}
  case $major in
    '' | *[!0-9]*) ;;
    *) if [ "$major" -ge 3 ]; then cosign=$on_path; fi ;;
  esac
  [ -n "$cosign" ] || fetching_cosign "cosign ${stated:-of an unknown version} is on PATH and this check needs 3 or later"
else
  fetching_cosign "cosign 3 or later is not on PATH"
fi
if [ -z "$cosign" ]; then
  code=0
  download "cosign-$os-$arch" "$cosign_release" "$long" || code=$?
  if [ "$code" -ne 0 ]; then
    untrusted "$code" "$cosign_release/"
    [ -z "$mirror" ] ||
      fail "could not download cosign-$os-$arch from $release/, so nothing was installed: put cosign $cosign_version there, or install cosign 3 or later, as $repository/blob/main/docs/mirror.md shows"
    fail "could not download cosign $cosign_version, so nothing was installed: install cosign 3 or later and run this again, or install costroid by hand as $repository/blob/main/docs/install.md#the-binary shows"
  fi
  [ "$(sha256 "$scratch/cosign-$os-$arch")" = "$cosign_sha256" ] ||
    fail "cosign $cosign_version does not match its pinned SHA-256, so nothing was installed"
  chmod 0755 "$scratch/cosign-$os-$arch"
  cosign=$scratch/cosign-$os-$arch
fi

fetch() {
  code=0
  download "$1" "$release" "${2:-}" || code=$?
  [ "$code" -ne 0 ] || return 0
  untrusted "$code" "$release/"
  [ -z "$mirror" ] || fail "could not download $1 of v$version from $release/, so nothing was installed"
  fail "could not download $1 of v$version"
}

echo "costroid: checking the signature on SHA256SUMS of v$version" >&2
fetch SHA256SUMS
fetch SHA256SUMS.sigstore.json

# signed runs cosign on SHA256SUMS and keeps what it said. With no
# --trusted-root, cosign reads Sigstore's from Sigstore's own host.
signed() {
  said=$("$cosign" verify-blob --bundle "$scratch/SHA256SUMS.sigstore.json" "$@" \
    --certificate-identity "$repository/.github/workflows/release.yml@refs/tags/v$version" \
    --certificate-oidc-issuer "$issuer" \
    --certificate-github-workflow-sha "$commit" "$scratch/SHA256SUMS" 2>&1)
}
refused() {
  printf '%s\n' "$said" >&2
  fail "the signature on SHA256SUMS of v$version does not verify, so nothing was installed"
}

root=
if [ -n "$mirror" ]; then
  fetch trusted_root.json
  root=$scratch/trusted_root.json
elif ! signed; then
  # Without Sigstore's trusted root cosign checks nothing, so the release is
  # not at fault: a network that blocks Sigstore's host reads so. cosign 3.0
  # says the first, and 3.1 the second.
  case $said in
    *"trusted root is required"* | *"getting trusted root from TUF"*) ;;
    *) refused ;;
  esac
  unread="cosign could not read Sigstore's trusted root from tuf-repo-cdn.sigstore.dev"
  if ! download trusted_root.json "$release" 2>/dev/null; then
    printf '%s\n' "$said" >&2
    fail "$unread, and v$version's copy of it could not be downloaded, so the signature on SHA256SUMS of v$version was not checked and nothing was installed: let this machine reach that host, install from a mirror as $repository/blob/main/docs/mirror.md shows, or install costroid by hand, with its SHA-256 checked and no signature, as $repository/blob/main/docs/install.md#the-binary shows"
  fi
  echo "costroid: $unread, so it checks the signature with the copy v$version carries, whose SHA-256 this script holds" >&2
  root=$scratch/trusted_root.json
fi
if [ -n "$root" ]; then
  [ "$(sha256 "$root")" = "$trusted_root_sha256" ] ||
    fail "trusted_root.json from $release/ is not the Sigstore trusted root whose SHA-256 this script holds, so nothing was installed"
  signed --trusted-root "$root" || refused
fi
if [ -n "$said" ]; then printf '%s\n' "$said" >&2; fi

expected=$(awk -v name="$binary" '$2 == name { print $1 }' "$scratch/SHA256SUMS")
[ -n "$expected" ] || fail "SHA256SUMS of v$version holds no line for $binary"
echo "costroid: downloading $binary" >&2
fetch "$binary" "$long"
[ "$(sha256 "$scratch/$binary")" = "$expected" ] ||
  fail "$binary does not match its line in the signed SHA256SUMS of v$version, so nothing was installed"

mkdir -p "$directory"
cp "$scratch/$binary" "$directory/.costroid.new"
chmod 0755 "$directory/.costroid.new"
mv -f "$directory/.costroid.new" "$directory/costroid"
echo "costroid: installed v$version$from at $directory/costroid, checked by its signature" >&2

next=$directory/costroid
case :$PATH: in
  *:"$directory":*)
    if [ "$(command -v costroid)" = "$directory/costroid" ]; then next=costroid; fi
    ;;
  *)
    echo "costroid: $directory is not on your PATH. To add it in this shell, run:" >&2
    printf '  export PATH="%s:%s"\n' "$directory" "\$PATH" >&2
    ;;
esac
echo "Next: $next demo prints the comment a pull request gets." >&2
