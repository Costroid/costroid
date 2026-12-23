#!/bin/sh
# Answers for terragrunt in a run with no network. It takes the commits of the
# filter, reads from git which units differ between them, and writes the
# planned.json of each beside a report, as a run over all units does.
set -eu
[ -n "$AWS_SECRET_ACCESS_KEY" ] && [ -x "$TG_TF_PATH" ]
for argument; do
	case ${last:-} in
	--filter) commits=${argument#[} commits=${commits%]} ;;
	--json-out-dir) plans=$argument ;;
	--report-file) report=$argument ;;
	esac
	last=$argument
done
mkdir -p "$plans"
units=
for file in $(git diff --name-only "$commits" -- '*terragrunt.hcl'); do
	unit=${file%/terragrunt.hcl}
	mkdir -p "$plans/@HEAD/$unit"
	cp "$unit/planned.json" "$plans/@HEAD/$unit/tfplan.json"
	cat "$unit/planned.json"
	units="$units${units:+,}{\"Name\":\"$unit\",\"Result\":\"succeeded\"}"
done
echo "[$units]" >"$report"
