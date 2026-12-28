#!/bin/sh
# Writes the plan of each golden under internal/infra/estimate/testdata/plans:
# terraform init, plan and show -json, with invented keys and no account, and
# with the plan's timestamp set to one instant so the file is the same on
# every run. Plans of Azure resources take a token from scripts/infra-token,
# and plans that read an image of AWS take it from scripts/infra-images. This
# script starts both, so it needs Go. A Google golden's provider block names an
# invented access token, which a plan without a refresh never sends.
# A directory with no main.tf holds the answer of a Bicep deployment's what-if,
# a CloudFormation change set or a Pulumi preview, which need an account to
# write, so it is left as it is, and so is one whose main.tf says that its plan
# is written by hand. A directory with a terraform.tfstate plans from that
# state, without a refresh, and a directory beside main.tf is a module it
# calls. Run it from the repository's root:
#
#   scripts/infra-goldens.sh terraform
#   scripts/infra-goldens.sh tofu check
#   scripts/infra-goldens.sh terraform write ec2-typical rds-typical
#
# The first argument is the binary, terraform or tofu. With check, nothing is
# written: each plan's resource changes are compared with the committed plan's,
# and the script exits 1 when one differs or cannot be made, after it has tried
# them all. It needs jq for that. Names after the mode are the goldens to plan,
# all of them when there is none. As many are planned at once as the machine
# has processors, or as INFRA_GOLDENS_JOBS says.
set -eu

binary=${1:?name terraform or tofu}
mode=${2:-write}
[ $# -lt 2 ] || shift
shift
root=internal/infra/estimate/testdata/plans
fixed='"timestamp":"2026-12-15T12:00:00Z"'
# changes are the resource changes, without what sets the two tools apart:
# OpenTofu names its own registry and Terraform HashiCorp's, and a
# terraform_data has a store in Terraform alone, null unless it is set.
changes='.resource_changes | map(
	.provider_name |= sub("^[^/]+/"; "")
	| if .type == "terraform_data" and .change.before.store == null then del(.change.before.store) else . end
	| if .type == "terraform_data" and .change.after.store == null then del(.change.after.store) else . end)'

# one plans the golden $1, and says what is wrong with it.
one() {
	dir=$root/$1
	work=$(mktemp -d)
	status=0
	# The configuration is main.tf and any module directory beside it.
	cp -R "$dir/." "$work/"
	rm -f "$work/plan.json" "$work/want.jsonl" "$work/want.txt" "$work/usage.yaml"
	if ! (
		cd "$work"
		# Versions 3 and 4 of the azurerm provider ask Azure for its regions
		# unless they are told not to. Version 5 does not, and refuses to be
		# told.
		if grep -q 'hashicorp/azurerm", version = "[34]\.' main.tf; then
			export ARM_PROVIDER_ENHANCED_VALIDATION=false
		fi
		"$binary" init -input=false -no-color &&
			"$binary" plan -input=false -lock=false -refresh=false -no-color -out=plan.bin &&
			"$binary" show -json plan.bin >plan.raw
	) >"$work/log" 2>&1; then
		{
			echo "$1: $binary cannot plan it"
			cat "$work/log"
		} >"$work/report"
		status=1
	else
		sed -e "s/\"timestamp\":\"[^\"]*\"/$fixed/" "$work/plan.raw" >"$work/plan.json"
		if [ "$mode" != check ]; then
			cp "$work/plan.json" "$dir/plan.json"
			echo "$1: wrote $dir/plan.json" >"$work/report"
		elif ! jq -S "$changes" "$work/plan.json" >"$work/got" ||
			! jq -S "$changes" "$dir/plan.json" >"$work/want" ||
			! diff -u "$work/want" "$work/got" >"$work/report"; then
			echo "$1: $binary plans other resource changes than the committed plan" >>"$work/report"
			status=1
		fi
	fi
	cat "$work/report"
	rm -rf "$work"
	return "$status"
}

if [ "${INFRA_GOLDENS_ONE:-}" ]; then
	one "$1"
	exit
fi

services=$(mktemp -d)
pids=
trap 'kill $pids 2>/dev/null || true; rm -rf "$services"' EXIT
names=$services/names
if [ $# -gt 0 ]; then
	printf '%s\n' "$@"
else
	for file in "$root"/*/main.tf; do
		basename "$(dirname "$file")"
	done
fi >"$services/all"
while read -r name; do
	grep -q 'plan beside this file is written by hand' "$root/$name/main.tf" || echo "$name"
done <"$services/all" >"$names"

# The azurerm provider asks for an access token when it starts, though a plan
# with -refresh=false reads nothing from Azure: a local command answers with
# an unsigned one, which no request takes anywhere. A data source is read all
# the same, so another answers the aws provider with invented images.
for service in infra-token infra-images; do
	go build -o "$services/$service" "./scripts/$service"
	"$services/$service" &
	pids="$pids $!"
done
export AWS_ENDPOINT_URL_EC2=http://127.0.0.1:8798
sleep 1

# Each provider is read from its registry once. The goldens that plan side by
# side find it in the cache, which two of them must not fill at a time.
export TF_PLUGIN_CACHE_DIR="${TF_PLUGIN_CACHE_DIR:-$services/plugins}"
export TF_PLUGIN_CACHE_MAY_BREAK_DEPENDENCY_LOCK_FILE=1
mkdir -p "$TF_PLUGIN_CACHE_DIR"
: >"$services/seen"
while read -r name; do
	providers=$(grep -h 'source *= *"[^"]*", *version *= *"' "$root/$name/main.tf" | tr -d ' ' | sort | tr '\n' ' ')
	grep -qxF "$providers" "$services/seen" && continue
	echo "$providers" >>"$services/seen"
	mkdir "$services/first"
	cp -R "$root/$name/." "$services/first/"
	# A golden that fails here fails below as well, where it is named.
	(cd "$services/first" && "$binary" init -input=false -no-color >/dev/null 2>&1) || true
	rm -rf "$services/first"
done <"$names"

INFRA_GOLDENS_ONE=1 xargs -P "${INFRA_GOLDENS_JOBS:-$(getconf _NPROCESSORS_ONLN)}" -n 1 "$0" "$binary" "$mode" <"$names"
