#!/bin/sh
# Writes internal/infra/mappings/aws/schema.json, the attribute paths of each
# resource type a mapping prices, from the schema of the pinned aws provider.
# A mapping's attr() paths are checked against that file when the mappings
# load. Run it from the repository's root:
#
#   scripts/infra-schema.sh
#   scripts/infra-schema.sh check
#
# With check, nothing is written, and the script exits 1 when the provider's
# schema gives another file than the committed one. terraform must be on PATH
# and reach hashicorp/aws at the version below, from the registry or from a
# filesystem mirror TF_CLI_CONFIG_FILE names.
set -eu

mode=${1:-write}
version=6.75.0
file=internal/infra/mappings/aws/schema.json

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cat >"$work/main.tf" <<EOF
terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "= $version"
    }
  }
}
EOF
(
	cd "$work"
	terraform init -input=false -no-color >init.log
	terraform providers schema -json >providers.json
)

# The types are the mappings' own, one file each, named after the type, and
# the types a mapping reads through a reference: an RDS instance reads the
# subnets of its aws_db_subnet_group.
set --
for mapping in internal/infra/mappings/aws/*.yaml; do
	name=${mapping##*/}
	set -- "$@" "${name%.yaml}"
done
set -- "$@" aws_db_subnet_group
go run ./scripts/infra-schema -provider registry.terraform.io/hashicorp/aws -version "$version" "$@" \
	<"$work/providers.json" >"$work/schema.json"

if [ "$mode" = check ]; then
	if ! diff -u "$file" "$work/schema.json"; then
		echo "$file differs from the schema of hashicorp/aws $version: run scripts/infra-schema.sh and commit the file" >&2
		exit 1
	fi
	echo "$file holds the schema of hashicorp/aws $version for $*"
else
	cp "$work/schema.json" "$file"
	echo "wrote $file for $*"
fi
