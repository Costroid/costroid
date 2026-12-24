#!/usr/bin/env bash
# Sends the run's rows to the ledger under this job's OIDC token, to Costroid
# Platform under an integration token, or to both. A failure warns and never
# fails the job, because an outage must not block a merge.
set -euo pipefail

# On a runner, curl, jq and sleep are the system's own and costroid is the
# binary install.sh checked, each by absolute path, so nothing a step put on
# PATH answers for them while this job holds id-token: write. Off a runner, as
# in this script's tests, PATH finds them.
curl=curl
jq=jq
sleep="sleep"
costroid=costroid
if [[ ${GITHUB_ACTIONS:-} == true ]]; then
  curl=/usr/bin/curl
  jq=/usr/bin/jq
  sleep=/usr/bin/sleep
  costroid=${RUNNER_TEMP:-}/costroid-bin/costroid
fi

# The ledger's rows are sent again when it answers a server error, such as
# the 503 the service answers while it cannot read the signing keys of the
# job's token, or cannot be reached: after the Retry-After it names, or 2 s,
# whichever is longer, while the time spent sending and waiting stays within
# 150 s. Under serve's Retry-After of 60 s that is three sends, inside the
# token's 300 s. A row sent again moves no figure. Any other answer is the
# last. Each send takes at most 30 s.
rows_bound=150
send_timeout=30
# A curl that cannot read the Retry-After waits this long after a server
# error: the Retry-After the service answers with.
fixed_wait=60

# curl_reads_answers reports whether the curl named, of the version given,
# writes a header in --write-out, as %header{} does from curl 7.84.0: the
# stage reads the ledger's Retry-After through it. Ubuntu 22.04 packages curl
# 7.81.0, which cannot.
curl_reads_answers() {
  local major minor
  IFS=. read -r major minor _ <<<"$1"
  [[ $major =~ ^[0-9]+$ && $minor =~ ^[0-9]+$ ]] || return 1
  ((major > 7 || (major == 7 && minor >= 84)))
}

# warn ends the destination it is called for. Each destination runs in a
# subshell, so a warning for one never skips the other.
warn() {
  echo "::warning::costroid: $1"
  exit 0
}

send_to_ledger() {
  [[ -n ${ACTIONS_ID_TOKEN_REQUEST_URL:-} ]] || warn "this job has no id-token permission"
  [[ $curl != /* || (-x $curl && -x $jq && -x $sleep) ]] || warn "this runner has no /usr/bin/curl, /usr/bin/jq or /usr/bin/sleep, so no rows were sent"

  version=""
  read -r _ version _ < <("$curl" --version) || true
  written='%{http_code} %header{retry-after}'
  if ! curl_reads_answers "$version"; then
    written='%{http_code} '
    stated="states version $version"
    [[ -n $version ]] || stated="states no version"
    echo "costroid: this runner's curl $stated, and curl reads the ledger's Retry-After from 7.84.0, so after a server error the rows are sent again in a fixed $fixed_wait s"
  fi

  answer=$(printf 'Authorization: Bearer %s\n' "$ACTIONS_ID_TOKEN_REQUEST_TOKEN" |
    "$curl" --fail --silent --show-error --get --header @- \
      --data-urlencode "audience=${COSTROID_INGEST_AUDIENCE:-}" \
      "$ACTIONS_ID_TOKEN_REQUEST_URL") || warn "GitHub issued no OIDC token"
  token=$("$jq" --raw-output .value <<<"$answer")
  [[ -n $token && $token != null ]] || warn "GitHub issued no OIDC token"
  echo "::add-mask::$token"

  spent=0
  while :; do
    began=$SECONDS
    status=0
    answer=$(printf 'Authorization: Bearer %s\n' "$token" |
      "$curl" --silent --show-error --proto '=https' --max-time "$send_timeout" --header @- \
        --header 'Content-Type: application/x-ndjson' --output /dev/null \
        --write-out "$written" \
        --data-binary "@$COSTROID_ROWS" "$COSTROID_INGEST_URL") || status=$?
    spent=$((spent + SECONDS - began))
    code=${answer%% *}
    after=${answer#* }
    case $status in
      0) ;;
      # No answer: no address, no connection, a timeout, a failed TLS
      # handshake, an empty reply, or a broken connection.
      6 | 7 | 28 | 35 | 52 | 55 | 56) code="" ;;
      *) warn "the ledger refused the rows: curl exited $status" ;;
    esac
    [[ $code != 2?? ]] || return 0
    [[ -z $code || $code == 5?? ]] || warn "the ledger refused the rows: it answered $code"
    wait=2
    if [[ -n $code && $written != *retry-after* ]]; then
      wait=$fixed_wait
    elif [[ $after =~ ^[0-9]{1,6}$ ]] && ((10#$after > wait)); then
      wait=$((10#$after))
    fi
    reason="answered $code"
    [[ -n $code ]] || reason="could not be reached, curl exit $status"
    ((spent + wait <= rows_bound)) ||
      warn "the ledger $reason, and the rows were not sent within $rows_bound s: the run's costroid-rows artifact holds them"
    echo "costroid: the ledger $reason, so the rows are sent again in $wait s, within $rows_bound s"
    "$sleep" "$wait"
    spent=$((spent + wait))
  done
}

# costroid export reads the token from the environment, never from its
# arguments. Its warnings become annotations, as this script's own are.
send_to_platform() {
  [[ -n ${COSTROID_PLATFORM_TOKEN:-} ]] || warn "platform-token is empty, so no rows were sent to Costroid Platform"
  [[ -n ${COSTROID_PLATFORM_INSTALLATION_ID:-} ]] || warn "installation-id is empty, so no rows were sent to Costroid Platform"
  status=0
  output=$("$costroid" export --rows "$rows" --platform-url "$COSTROID_PLATFORM_URL" \
    --installation-id "$COSTROID_PLATFORM_INSTALLATION_ID" 2>&1) || status=$?
  printf '%s\n' "$output" | sed 's/^costroid: warning: /::warning::costroid: /'
  ((status == 0)) || warn "Costroid Platform did not take the rows"
}

[[ -n ${COSTROID_INGEST_URL:-}${COSTROID_PLATFORM_URL:-} ]] || warn "ingest-url and platform-url are empty, so no rows were sent"
# An estimate that priced nothing leaves its note and can leave no rows. The
# note's statement goes to Costroid Platform alone, because the ledger takes rows.
# Where several plans each left a note, the rows file stands alone beside them,
# and costroid export reads the directory.
rows=$COSTROID_ROWS note=${COSTROID_ROWS%.jsonl}.infrastructure.json
for kept in "${COSTROID_ROWS%.jsonl}"-*.infrastructure.json; do
  [[ ! -f $kept ]] || rows=$(dirname -- "$COSTROID_ROWS") note=$kept
done
[[ -s $COSTROID_ROWS || (-n ${COSTROID_PLATFORM_URL:-} && -s $note) ]] ||
  warn "the run left no rows"
if [[ -n ${COSTROID_INGEST_URL:-} && -s $COSTROID_ROWS ]]; then
  (send_to_ledger)
fi
if [[ -n ${COSTROID_PLATFORM_URL:-} ]]; then
  (send_to_platform)
fi
