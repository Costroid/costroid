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
#   neither   fails stage estimate, which has no input to read.
#
# With infrastructure-optional true, a file or plan that is not there, a plan
# that cannot be read, or prices that cannot be built add no rows and leave a
# note the report reads to say why, from a closed list of reasons. A plan
# with no resource Costroid prices leaves that note too.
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

# The project joins an estimate of a plan, as one of several.
project=()
if [[ -n ${COSTROID_INFRASTRUCTURE_PROJECT:-} ]]; then
  project=(--project "$COSTROID_INFRASTRUCTURE_PROJECT")
fi

# The usage file at the workspace's root is read, or else the one beside the plan:
# costroid reads the plan's JSON from the runner's temp directory, where none is.
usage=()
if [[ -n ${COSTROID_INFRASTRUCTURE_PLAN:-} && ! -e costroid-usage.yaml ]]; then
  beside=$(dirname -- "$COSTROID_INFRASTRUCTURE_PLAN")/costroid-usage.yaml
  [[ ! -e $beside ]] || usage=(--usage "$beside")
fi

# A directory holds a plan of each project in it, and is read where it is. The
# path of each plan names its project, so infrastructure-project names only the
# artifact that keeps this job's rows apart.
directory=false
if [[ -n ${COSTROID_INFRASTRUCTURE_PLAN:-} && -d $COSTROID_INFRASTRUCTURE_PLAN ]]; then
  directory=true project=()
fi

# The plan HCP Terraform gives to a token that only reads holds no
# configuration. It is read where it is, beside the .tf files, and is left there:
# HCP Terraform has taken the secrets out.
redacted=false
if [[ $directory == false && -f ${COSTROID_INFRASTRUCTURE_PLAN:-} ]] && LC_ALL=C grep -q '"plan_format_version"' -- "$COSTROID_INFRASTRUCTURE_PLAN"; then
  redacted=true
fi

# refuse says why the plan cannot be read. With infrastructure-optional true,
# the step goes on with no plan, and names the reason, the second argument,
# for the estimate step's note.
refuse() {
  rm -f "$COSTROID_PLAN_JSON"
  [[ ${#optional[@]} -gt 0 ]] || fail "$1"
  echo "costroid: $1" >&2
  echo "costroid: infrastructure-optional is true, so the job goes on and the comment says the estimate is not available" >&2
  printf 'unavailable=%s\n' "$2" >>"$GITHUB_OUTPUT"
  exit 0
}

# show writes a saved plan's JSON with the first of terraform and tofu on
# PATH. It runs in the plan's own directory, where init installed the
# providers the plan names: from anywhere else, show cannot read them.
# terraform-bin and tofu-bin come first: hashicorp/setup-terraform and
# opentofu/setup-opentofu install a wrapper under the plain name that keeps
# all the command writes as the step's outputs, and moves the binary aside.
show() {
  local plan=$1 tool="" candidate directory file errors line
  for candidate in terraform-bin tofu-bin terraform tofu; do
    if command -v "$candidate" >/dev/null; then
      tool=$candidate
      break
    fi
  done
  [[ -n $tool ]] || refuse "infrastructure-plan $plan is a saved plan, and neither terraform nor tofu is on PATH to read it: name its terraform show -json output instead" no_terraform
  directory=$(dirname -- "$plan")
  file=$(basename -- "$plan")
  if ! errors=$(cd -- "$directory" && umask 077 && "$tool" show -json -no-color "./$file" 2>&1 >"$COSTROID_PLAN_JSON"); then
    line=$(grep -m 1 'Error:' <<<"$errors" | sed 's/^[^A-Za-z]*//') || line=$(head -n 1 <<<"$errors")
    refuse "${tool%-bin} show -json could not read $file in $directory/: $line" show_failed
  fi
}

# keep_key names the cache key of the prices the plan needs, the first
# argument, for the steps that follow. The second says where the prices are.
keep_key() {
  local key=$1 prices=$2
  # The key is empty when no resource of the plan needs a price: a build for
  # that plan wrote no bundle, and the estimate reads none.
  if [[ $prices != build && -n $key && ! -f $prices/CURRENT && ! -f $prices/manifest.json ]]; then
    refuse "infrastructure-prices names $prices, which holds no price bundle" no_price_bundle
  fi
  if [[ $prices == build && -n $key ]]; then
    # The restore key drops the day, so a bundle the cache kept on an earlier
    # day stands in when AWS's price list does not answer.
    printf 'cache-key=%s-%s\ncache-restore=%s-\n' "$key" "$(date -u +%Y-%m-%d)" "$key" >>"$GITHUB_OUTPUT"
  fi
}

read_plan() {
  [[ -z ${COSTROID_INFRASTRUCTURE_FILE:-} ]] ||
    fail "name infrastructure-file or infrastructure-plan, not both: each is an estimate of the same change"
  local plan=$COSTROID_INFRASTRUCTURE_PLAN json=$COSTROID_PLAN_JSON prices=${COSTROID_INFRASTRUCTURE_PRICES:-build} start key
  rm -f "$COSTROID_PLAN_JSON"
  if [[ $directory == true ]]; then
    if ! key=$(costroid prices build --for-plan "$plan" --cache-key "${usage[@]}"); then
      refuse "costroid cannot read the plans in infrastructure-plan $plan, as the line above says" no_file
    fi
    keep_key "$key" "$prices"
    return
  fi
  [[ -f $plan ]] || refuse "infrastructure-plan names $plan, which does not exist" no_file
  # A saved plan is a zip, which starts with PK; JSON starts with a brace.
  start=$(LC_ALL=C head -c 64 -- "$plan" | LC_ALL=C tr -d '\000 \t\r\n' | LC_ALL=C head -c 2) || true
  case $start in
    "{"*)
      if [[ $redacted == true ]]; then
        json=$plan
      else
        (umask 077 && cp -- "$plan" "$COSTROID_PLAN_JSON")
      fi
      ;;
    PK) show "$plan" ;;
    *) refuse "infrastructure-plan $plan is neither terraform show -json output nor a saved plan file: save one with terraform plan -out=plan.tfplan" not_a_plan_file ;;
  esac
  # The estimate holds the plan's own time to that of the last checkout.
  [[ $redacted == true ]] || touch -r "$plan" -- "$COSTROID_PLAN_JSON"
  # The key also reads the plan and the usage file, so JSON that is no plan
  # is refused here, with costroid's own line above.
  if ! key=$(costroid prices build --for-plan "$json" --cache-key "${usage[@]}"); then
    # Terraform saves a plan that failed too, with errored set and often no
    # resource: a plan step with no credential ends so.
    if LC_ALL=C grep -q '"errored":[[:space:]]*true' "$json"; then
      refuse "infrastructure-plan $plan is of a plan that ended in an error, as the line above says: read the log of the step that plans" plan_failed
    fi
    refuse "costroid cannot read infrastructure-plan $plan or its usage file, as the line above says" plan_unreadable
  fi
  keep_key "$key" "$prices"
}

# unavailable adds no rows and leaves the note that says why, a reason from
# the closed list.
unavailable() {
  costroid infra estimate --unavailable "$1" --out "$COSTROID_ROWS" "${source[@]}" "${project[@]}"
}

# usable says a bundle the cache gave is whole: one whose shards do not match
# its manifest is no bundle to price from.
usable() {
  [[ -d $1 ]] && costroid prices verify "$1" >/dev/null
}

estimate() {
  local json=$COSTROID_PLAN_JSON prices=${COSTROID_INFRASTRUCTURE_PRICES:-build} dir=$COSTROID_PRICES_DIR mirror=() status=0
  # A build that fails can leave part of a bundle in $dir.new. The trap
  # removes it, so no later step or job on the runner finds it.
  trap 'rm -f "$COSTROID_PLAN_JSON"; [[ -z $COSTROID_PRICES_DIR ]] || rm -rf "$COSTROID_PRICES_DIR.new"' EXIT
  if [[ -n ${COSTROID_UNAVAILABLE:-} ]]; then
    unavailable "$COSTROID_UNAVAILABLE"
    return
  fi
  [[ $directory == false && $redacted == false ]] || json=$COSTROID_INFRASTRUCTURE_PLAN
  # The .tf files are beside the plan, and its JSON is in the temp directory.
  if [[ -n ${COSTROID_INFRASTRUCTURE_PLAN:-} ]]; then
    COSTROID_PLAN_DIRECTORY=$(dirname -- "$COSTROID_INFRASTRUCTURE_PLAN")
    export COSTROID_PLAN_DIRECTORY
  fi
  if [[ $prices == build && -e $json ]]; then
    if [[ -z ${COSTROID_PRICES_KEY:-} ]]; then
      # Nothing needs a price: no resource is one a mapping prices, or a
      # change set holds no change. The estimate says which, names each
      # resource and leaves the note, and reads no price list.
      costroid infra estimate --plan "$json" --out "$COSTROID_ROWS" "${source[@]}" "${project[@]}" "${usage[@]}"
      return
    fi
    [[ -z ${COSTROID_PRICE_LIST:-} ]] || mirror=(--price-list "$COSTROID_PRICE_LIST")
    local hit=${COSTROID_PRICES_HIT:-} restored=${COSTROID_PRICES_RESTORED:-}
    if [[ -n $restored ]] && ! usable "$dir"; then
      echo "costroid: warning: the bundle the cache kept as $restored does not match its manifest, so it is not used" >&2
      hit="" restored=""
    fi
    if [[ $hit == true ]]; then
      echo "costroid: the cache kept today's prices for this plan, so none were built" >&2
    elif rm -rf "$dir.new" && costroid prices build --for-plan "$json" --out "$dir.new" "${mirror[@]}" "${usage[@]}"; then
      rm -rf "$dir"
      mv "$dir.new" "$dir"
      echo "built=true" >>"$GITHUB_OUTPUT"
    elif [[ -n $restored ]]; then
      echo "costroid: warning: the prices could not be built, so the estimate reads the bundle the cache kept as $restored, the day it names" >&2
    elif [[ ${#optional[@]} -gt 0 ]]; then
      echo "costroid: the prices could not be built, and infrastructure-optional is true, so the job goes on and the comment says the estimate is not available" >&2
      unavailable prices_not_built
      return
    else
      exit 125
    fi
    prices=$dir
  fi
  costroid infra estimate --plan "$json" --prices "$prices" --out "$COSTROID_ROWS" "${source[@]}" "${project[@]}" "${usage[@]}" "${optional[@]}" || status=$?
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
  neither) fail "the estimate stage reads infrastructure-plan, infrastructure-file or manifests-after, and all are empty: name what an earlier step saved" ;;
  file) ;;
  *) fail "COSTROID_INFRASTRUCTURE_STEP must be file, plan, estimate or neither, got '$COSTROID_INFRASTRUCTURE_STEP'" ;;
esac

[[ ${#project[@]} -eq 0 ]] ||
  fail "infrastructure-project names the project of a plan, and the rows of infrastructure-file name none: set infrastructure-plan, or leave the project out"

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
