#!/bin/sh
# Writes the plan of each golden under internal/infra/estimate/testdata/plans:
# terraform init, plan and show -json, with invented keys and no account, and
# with the plan's timestamp set to one instant so the file is the same on
# every run. Plans of Azure resources take a token from scripts/infra-token,
# which this script starts, so it needs Go. A Google golden's provider block
# names an invented access token, which a plan without a refresh never sends.
# A directory with no main.tf holds the answer of a Bicep deployment's what-if,
# a CloudFormation change set or a Pulumi preview, which need an account to
# write, so it is left as it is. A directory with a terraform.tfstate plans from
# that state, without a refresh, and a directory beside main.tf is a module it
# calls. Run it from the repository's root:
#
#   scripts/infra-goldens.sh terraform
#   scripts/infra-goldens.sh tofu check
#
# The first argument is the binary, terraform or tofu. With check, nothing is
# written: each plan's resource changes are compared with the committed plan's,
# and the script exits 1 when one differs. It needs jq for that.
set -eu

binary=${1:?name terraform or tofu}
mode=${2:-write}
root=internal/infra/estimate/testdata/plans
fixed='"timestamp":"2026-12-15T12:00:00Z"'
failed=0
# changes are the resource changes, with the registry's host left out of each
# provider's name: OpenTofu names its own registry, Terraform HashiCorp's.
changes='.resource_changes | map(.provider_name |= sub("^[^/]+/"; ""))'

# The azurerm provider asks for an access token when it starts, though a plan
# with -refresh=false reads nothing from Azure: a local command answers with
# an unsigned one, which no request takes anywhere. Its versions 3 and 4 also
# ask Azure for its regions unless they are told not to.
export ARM_PROVIDER_ENHANCED_VALIDATION=false
if grep -qs 'hashicorp/azurerm' "$root"/*/main.tf; then
	token=$(mktemp -d)
	go build -o "$token/infra-token" ./scripts/infra-token
	"$token/infra-token" &
	token_pid=$!
	trap 'kill "$token_pid" 2>/dev/null; rm -rf "$token"' EXIT
	sleep 1
fi

for dir in "$root"/*/; do
	dir=${dir%/}
	[ -f "$dir/main.tf" ] || continue
	name=$(basename "$dir")
	work=$(mktemp -d)
	# The configuration is main.tf and any module directory beside it.
	cp -R "$dir/." "$work/"
	rm -f "$work/plan.json" "$work/want.jsonl" "$work/want.txt" "$work/usage.yaml"
	(
		cd "$work"
		"$binary" init -input=false -no-color >init.log
		"$binary" plan -input=false -lock=false -refresh=false -no-color -out=plan.bin >plan.log
		"$binary" show -json plan.bin >plan.raw
	)
	sed -e "s/\"timestamp\":\"[^\"]*\"/$fixed/" "$work/plan.raw" >"$work/plan.json"
	if [ "$mode" = check ]; then
		if ! jq -S "$changes" "$work/plan.json" >"$work/got" ||
			! jq -S "$changes" "$dir/plan.json" >"$work/want" ||
			! diff -u "$work/want" "$work/got"; then
			echo "$name: $binary plans other resource changes than the committed plan" >&2
			failed=1
		fi
	else
		cp "$work/plan.json" "$dir/plan.json"
		echo "$name: wrote $dir/plan.json"
	fi
	rm -rf "$work"
done
exit "$failed"
