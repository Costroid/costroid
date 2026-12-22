#!/bin/sh
# Writes internal/infra/pulumi/tables/<package>.json, the tables that say
# which resource type each type of a Pulumi provider makes and what Pulumi
# calls its attributes, from the files Pulumi publishes in the provider's
# repository. Run it from the repository's root:
#
#   scripts/infra-pulumi.sh
#   scripts/infra-pulumi.sh check
#
# With check, nothing is written, and the script exits 1 when Pulumi's files
# give another table than the committed one. Run it again after a type is added
# to the mappings or to a list of free types. It needs curl, terraform and
# about 400 MB of disk, and reads the mappings' own schema.json, which
# scripts/infra-schema.sh writes.
set -eu

mode=${1:-write}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
status=0
tables=internal/infra/pulumi/tables

# fetch NAME SHA256 PATH downloads a file of a repository of Pulumi's.
fetch() {
	curl -sSfL --retry 4 -o "$work/$1" "https://raw.githubusercontent.com/pulumi/$3"
	echo "$2  $work/$1" | sha256sum -c --quiet -
}

# attributes SOURCE VERSION writes the schema of a provider of Terraform's.
attributes() {
	mkdir -p "$work/terraform/${1#*/}"
	(
		cd "$work/terraform/${1#*/}"
		cat >main.tf <<EOF
terraform {
  required_providers {
    ${1#*/} = {
      source  = "$1"
      version = "= $2"
    }
  }
}
EOF
		terraform init -input=false -no-color >init.log
		terraform providers schema -json >providers.json
	)
}

# table PACKAGE ARGUMENTS... writes the table of a package.
table() {
	package=$1
	shift
	go run ./scripts/infra-pulumi -package "$package" "$@" >"$work/$package.json"
	if [ "$mode" != check ]; then
		cp "$work/$package.json" "$tables/$package.json"
		echo "wrote $tables/$package.json"
	elif diff -u "$tables/$package.json" "$work/$package.json"; then
		echo "$tables/$package.json is what Pulumi's files give"
	else
		echo "$tables/$package.json differs from what Pulumi's files give: run scripts/infra-pulumi.sh and commit the file" >&2
		status=1
	fi
}

# bridged PACKAGE VERSION SOURCE UPSTREAM MAPPINGS PINNED writes the table of a
# provider that Pulumi makes from one of Terraform's. PINNED is the version of
# that provider the mappings are written for.
bridged() {
	attributes "$3" "$6"
	table "$1" -version "$2" -of "$3" -upstream "$4" -mappings "internal/infra/mappings/$5" \
		-bridge "$work/$1-bridge.json" -schema "$work/$1-schema.json" -terraform "$work/terraform/${3#*/}/providers.json"
}

fetch aws-bridge.json d75834af432ef81e2ac6cd6c95738e505fcf4d688379f39fdb677facaf9a9f22 pulumi-aws/v7.58.0/provider/cmd/pulumi-resource-aws/bridge-metadata.json
fetch aws-schema.json 55f02ba6ab44d50a8479fb54b394f24a9d03f7f237311e5edbcc469147fcc56d pulumi-aws/v7.58.0/provider/cmd/pulumi-resource-aws/schema.json
fetch azure-bridge.json 63698ad5a7299a6a94bd79bfbd37b60de2edd1e0a129e0cf46ec317db7ea599f pulumi-azure/v6.40.2/provider/cmd/pulumi-resource-azure/bridge-metadata.json
fetch azure-schema.json 58db7a00e77e21d2b42ded5b4ec595da0ba48305aa207c778c8c430ae8f792b8 pulumi-azure/v6.40.2/provider/cmd/pulumi-resource-azure/schema.json
fetch gcp-bridge.json 19845164a5020ea944080ad9355f6fe13027fae00da381e85ea042c8f38112e7 pulumi-gcp/v10.6.0/provider/cmd/pulumi-resource-gcp/bridge-metadata.json
fetch gcp-schema.json ad2405c8c5af82cb61f31a917261054dee6f011237397bc8d7884403a7da9a07 pulumi-gcp/v10.6.0/provider/cmd/pulumi-resource-gcp/schema.json
fetch azure-native-paths.json b091952dc267b776347fb9ab0ea5bd53c6e230ec0cc636d203a32243095b32df pulumi-azure-native/v3.32.2/reports/tokenPaths.json
fetch aws-native-metadata.json e96e91f6b04ee102f34f3ea307a194fba25fe27301cfb648983cbcd04f8e96a2 pulumi-aws-native/v1.89.0/provider/cmd/pulumi-resource-aws-native/metadata.json

bridged aws 7.58.0 hashicorp/aws 6.75.0 aws 6.75.0
bridged azure 6.40.2 hashicorp/azurerm 4.81.0 azure 5.16.0
bridged gcp 10.6.0 hashicorp/google 8.12.0 google 8.12.0
table azure-native -version 3.32.2 -of azure/azapi -mappings internal/infra/mappings/azure/azapi -paths "$work/azure-native-paths.json"
table aws-native -version 1.89.0 -of aws/cloudformation -mappings internal/infra/mappings/aws/cloudformation -metadata "$work/aws-native-metadata.json"
exit $status
