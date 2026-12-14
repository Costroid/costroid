#!/usr/bin/env bash
# Adds the rows of the workflow's own estimate of the change's infrastructure,
# a file an earlier step wrote, to the agent's rows before they are kept: a
# FOCUS cost file, or an HCP Terraform cost estimate in the currency the
# workflow states. With infrastructure-optional true, a file that is not there
# adds no rows and leaves a note the report reads to say so.
set -euo pipefail

fail() {
  echo "costroid: $1" >&2
  exit 125
}

case ${COSTROID_INFRASTRUCTURE_OPTIONAL:-false} in
  true) optional=(--optional) ;;
  false) optional=() ;;
  *) fail "infrastructure-optional must be true or false, got '$COSTROID_INFRASTRUCTURE_OPTIONAL'" ;;
esac

format=${COSTROID_INFRASTRUCTURE_FORMAT:-focus}
case $format in
  focus)
    [[ -z ${COSTROID_INFRASTRUCTURE_CURRENCY:-} ]] ||
      fail "infrastructure-currency is for infrastructure-format hcp-terraform: a FOCUS file states BillingCurrency on every row"
    stated=()
    ;;
  hcp-terraform)
    [[ -n ${COSTROID_INFRASTRUCTURE_CURRENCY:-} ]] ||
      fail "infrastructure-format hcp-terraform needs infrastructure-currency, such as USD: HCP Terraform states no currency for its estimates"
    stated=(--currency "$COSTROID_INFRASTRUCTURE_CURRENCY")
    ;;
  *) fail "infrastructure-format must be focus or hcp-terraform, got '$format'" ;;
esac

source=()
if [[ -n ${COSTROID_INFRASTRUCTURE_SOURCE:-} ]]; then
  source=(--source "$COSTROID_INFRASTRUCTURE_SOURCE")
fi

exec costroid ingest-run --from "$format=$COSTROID_INFRASTRUCTURE_FILE" \
  "${stated[@]}" "${source[@]}" "${optional[@]}" --out "$COSTROID_ROWS"
