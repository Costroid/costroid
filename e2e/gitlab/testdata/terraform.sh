#!/bin/sh
# Answers for terraform in a run with no network. It saves the planned.json of
# the directory it runs in as the plan, after the four bytes a zip starts with,
# as terraform saves one, and shows it without them. It fails as a provider does
# when it is given no key. The claims of the job's ID token go to the log,
# without the token.
set -e
case $1 in
init) echo "Terraform has been successfully initialized!" ;;
plan)
	if [ -z "$AWS_ACCESS_KEY_ID" ] || [ -z "$AWS_SECRET_ACCESS_KEY" ]; then
		echo "Error: No valid credential sources found" >&2
		exit 1
	fi
	claims=$(printf '%s' "$ARM_OIDC_TOKEN" | cut -d. -f2 | tr '_-' '/+')
	while [ $((${#claims} % 4)) -ne 0 ]; do claims="$claims="; done
	printf 'claims %s\n' "$(printf '%s' "$claims" | base64 -d)" >&2
	cat planned.json
	for argument; do
		case $argument in -out=*) { printf 'PK\003\004'; cat planned.json; } >"${argument#-out=}" ;; esac
	done
	;;
show)
	for plan; do :; done
	tail -c +5 "$plan"
	;;
esac
