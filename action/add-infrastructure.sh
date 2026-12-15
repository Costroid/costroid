#!/usr/bin/env bash
# Adds the rows of an estimate of the change's infrastructure to the agent's
# rows before they are kept. COSTROID_INFRASTRUCTURE_STEP says which step runs
# it:
#
#   file      reads a file an earlier step wrote: a FOCUS cost file, or an HCP
#             Terraform cost estimate in the currency the workflow states.
#   plan      reads infrastructure-plan, a saved plan or its terraform show
#             -json output, into the JSON the next steps price, and names the
#             cache key of the prices it needs.
#   estimate  builds those prices, unless the cache kept today's or the
#             workflow names a bundle, and prices the plan into the rows.
#
# With infrastructure-optional true, a file or plan that is not there, or a
# plan that cannot be read, adds no rows and leaves a note the report reads to
# say so.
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

source=()
if [[ -n ${COSTROID_INFRASTRUCTURE_SOURCE:-} ]]; then
  source=(--source "$COSTROID_INFRASTRUCTURE_SOURCE")
fi

# refuse says why the plan cannot be read. With infrastructure-optional true,
# the step goes on with no plan, and the estimate step leaves the note.
refuse() {
  rm -f "$COSTROID_PLAN_JSON"
  [[ ${#optional[@]} -gt 0 ]] || fail "$1"
  echo "costroid: $1" >&2
  echo "costroid: infrastructure-optional is true, so the job goes on and the comment says the estimate is not available" >&2
  exit 0
}

# show writes a saved plan's JSON with the first of terraform and tofu on
# PATH. It runs in the plan's own directory, where init installed the
# providers the plan names: from anywhere else, show cannot read them.
# terraform-bin comes first: hashicorp/setup-terraform's wrapper, named
# terraform, writes more than the plan to stdout.
show() {
  local plan=$1 tool="" candidate directory file errors line
  for candidate in terraform-bin terraform tofu; do
    if command -v "$candidate" >/dev/null; then
      tool=$candidate
      break
    fi
  done
  [[ -n $tool ]] || refuse "infrastructure-plan $plan is a saved plan, and neither terraform nor tofu is on PATH to read it: name its terraform show -json output instead"
  directory=$(dirname "$plan")
  file=$(basename "$plan")
  if ! errors=$(cd "$directory" && umask 077 && "$tool" show -json -no-color "$file" 2>&1 >"$COSTROID_PLAN_JSON"); then
    line=$(grep -m 1 'Error:' <<<"$errors" | sed 's/^[^A-Za-z]*//') || line=$(head -n 1 <<<"$errors")
    refuse "${tool%-bin} show -json could not read $file in $directory/: $line"
  fi
}

read_plan() {
  [[ -z ${COSTROID_INFRASTRUCTURE_FILE:-} ]] ||
    fail "name infrastructure-file or infrastructure-plan, not both: each is an estimate of the same change"
  local plan=$COSTROID_INFRASTRUCTURE_PLAN prices=${COSTROID_INFRASTRUCTURE_PRICES:-build} start key
  rm -f "$COSTROID_PLAN_JSON"
  if [[ $prices != build && ! -f $prices/CURRENT && ! -f $prices/manifest.json ]]; then
    refuse "infrastructure-prices names $prices, which holds no price bundle"
  fi
  [[ -f $plan ]] || refuse "infrastructure-plan names $plan, which does not exist"
  # A saved plan is a zip, which starts with PK; JSON starts with a brace.
  start=$(LC_ALL=C head -c 64 "$plan" | LC_ALL=C tr -d '\000 \t\r\n' | LC_ALL=C head -c 2) || true
  case $start in
    "{"*) (umask 077 && cp "$plan" "$COSTROID_PLAN_JSON") ;;
    PK) show "$plan" ;;
    *) refuse "infrastructure-plan $plan is neither terraform show -json output nor a saved plan file: save one with terraform plan -out=plan.tfplan" ;;
  esac
  # The key also reads the plan, so JSON that is no plan is refused here.
  key=$(costroid prices build --for-plan "$COSTROID_PLAN_JSON" --cache-key) ||
    refuse "infrastructure-plan $plan is not a plan costroid can read, as the line above says"
  if [[ $prices == build && -n $key ]]; then
    # The restore key drops the day, so a bundle the cache kept on an earlier
    # day stands in when AWS's price list does not answer.
    printf 'cache-key=%s-%s\ncache-restore=%s-\n' "$key" "$(date -u +%Y-%m-%d)" "$key" >>"$GITHUB_OUTPUT"
  fi
}

estimate() {
  local json=$COSTROID_PLAN_JSON prices=${COSTROID_INFRASTRUCTURE_PRICES:-build} dir=$COSTROID_PRICES_DIR mirror=() status=0
  trap 'rm -f "$COSTROID_PLAN_JSON"' EXIT
  if [[ $prices == build && -f $json ]]; then
    if [[ -z ${COSTROID_PRICES_KEY:-} ]]; then
      # No resource a mapping prices: the build says so and names each.
      costroid prices build --for-plan "$json" --cache-key >/dev/null
      return 0
    fi
    [[ -z ${COSTROID_PRICE_LIST:-} ]] || mirror=(--price-list "$COSTROID_PRICE_LIST")
    if [[ ${COSTROID_PRICES_HIT:-} == true ]]; then
      echo "costroid: the cache kept today's prices for this plan, so none were built" >&2
    elif rm -rf "$dir.new" && costroid prices build --for-plan "$json" --out "$dir.new" "${mirror[@]}"; then
      rm -rf "$dir"
      mv "$dir.new" "$dir"
      echo "built=true" >>"$GITHUB_OUTPUT"
    elif [[ -n ${COSTROID_PRICES_RESTORED:-} ]]; then
      echo "costroid: warning: the prices could not be built, so the estimate reads the bundle the cache kept as $COSTROID_PRICES_RESTORED, the day it names" >&2
    elif [[ ${#optional[@]} -gt 0 ]]; then
      echo "costroid: the prices could not be built, and infrastructure-optional is true, so the job goes on and the comment says the estimate is not available" >&2
      rm -f "$json"
    else
      exit 125
    fi
    prices=$dir
  fi
  costroid infra estimate --plan "$json" --prices "$prices" --out "$COSTROID_ROWS" "${source[@]}" "${optional[@]}" || status=$?
  return "$status"
}

case ${COSTROID_INFRASTRUCTURE_STEP:-file} in
  plan)
    read_plan
    exit 0
    ;;
  estimate)
    estimate
    exit
    ;;
  file) ;;
  *) fail "COSTROID_INFRASTRUCTURE_STEP must be file, plan or estimate, got '$COSTROID_INFRASTRUCTURE_STEP'" ;;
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

exec costroid ingest-run --from "$format=$COSTROID_INFRASTRUCTURE_FILE" \
  "${stated[@]}" "${source[@]}" "${optional[@]}" --out "$COSTROID_ROWS"
