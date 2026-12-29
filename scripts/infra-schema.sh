#!/bin/sh
# Writes internal/infra/mappings/<provider>/schema.json, the attribute paths
# of each resource type a mapping prices, from the schema of the pinned
# provider: hashicorp/aws for aws, hashicorp/azurerm for azure and
# hashicorp/google for google. A mapping's attr() paths are checked against
# that file when the mappings load. Run it from the repository's root:
#
#   scripts/infra-schema.sh
#   scripts/infra-schema.sh check
#
# With check, nothing is written, and the script exits 1 when a provider's
# schema gives another file than the committed one. terraform must be on
# PATH and reach each provider at the version below, from the registry or
# from a filesystem mirror TF_CLI_CONFIG_FILE names.
set -eu

mode=${1:-write}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
status=0

# schema DIRECTORY SOURCE VERSION [TYPE...] writes the schema of the
# mappings in internal/infra/mappings/DIRECTORY, and of the types named,
# which a mapping reads through a reference.
schema() {
	directory=$1 source=$2 version=$3
	shift 3
	file=internal/infra/mappings/$directory/schema.json
	mkdir -p "$work/$directory"
	cat >"$work/$directory/main.tf" <<EOF
terraform {
  required_providers {
    ${source#*/} = {
      source  = "$source"
      version = "= $version"
    }
  }
}
EOF
	(
		cd "$work/$directory"
		terraform init -input=false -no-color >init.log
		terraform providers schema -json >providers.json
	)
	types=$*
	for mapping in internal/infra/mappings/"$directory"/*.yaml; do
		[ -e "$mapping" ] || continue
		name=${mapping##*/}
		# tables.yaml holds the tables every mapping of the provider reads,
		# and free.yaml the types with no charge of their own.
		[ "$name" = tables.yaml ] || [ "$name" = free.yaml ] && continue
		types="${types:+$types }${name%.yaml}"
	done
	free=internal/infra/mappings/$directory/free.yaml
	[ -e "$free" ] || free=
	# shellcheck disable=SC2086 # the types are words
	go run ./scripts/infra-schema -provider "registry.terraform.io/$source" -version "$version" -free "$free" $types \
		<"$work/$directory/providers.json" >"$work/$directory/schema.json"
	if [ "$mode" = check ]; then
		if ! diff -u "$file" "$work/$directory/schema.json"; then
			echo "$file differs from the schema of $source $version: run scripts/infra-schema.sh and commit the file" >&2
			status=1
		else
			echo "$file holds the schema of $source $version for $types"
		fi
	else
		cp "$work/$directory/schema.json" "$file"
		echo "wrote $file for $types"
	fi
}

# An RDS instance reads the subnets of its aws_db_subnet_group. An instance
# reads whether its aws_subnet gives it a public address, and it and an Elastic
# IP address whether an aws_eip_association joins them. A bucket reads whether
# an aws_s3_bucket_lifecycle_configuration can move its objects to another
# storage class, and an Auto Scaling group its aws_launch_configuration. A
# replication group reads whether an aws_elasticache_global_replication_group
# copies it, a database cluster whether an aws_rds_global_cluster or an
# aws_docdb_global_cluster is made from it, and an EFS file system whether an
# aws_efs_backup_policy backs it up. A firewall reads whether its
# aws_networkfirewall_firewall_policy inspects TLS. A trust store counts the
# listeners that use it, and a log delivery reads its source and its
# destination. A proxy's target reads the kind of engine its aws_db_proxy
# speaks to. A load balancer counts its rules and the network interfaces
# chained to it, a node pool reads its cluster's location, a scale set its
# autoscale setting, a database its server's location, and an API Management
# instance counts its workspaces. An App Service plan reads the instances that
# its function apps keep ready. A VM reads whether the plan makes the
# azurerm_dedicated_host_group it runs on, and an instance whether it makes the
# aws_resourcegroups_group of its hosts. The copy of a VM is in the region of
# its azurerm_site_recovery_fabric. A workspace counts the linked services that
# name it. An association of Route 53 Profiles reads whether the plan makes its
# aws_route53profiles_profile.
# mappings/left.yaml names an aws_fsx_ontap_volume.
schema aws hashicorp/aws 6.75.0 aws_alb_listener aws_apprunner_auto_scaling_configuration_version aws_cloudwatch_log_delivery_destination aws_cloudwatch_log_delivery_source aws_db_proxy aws_db_subnet_group aws_docdb_global_cluster aws_efs_backup_policy aws_eip_association aws_elasticache_global_replication_group aws_fsx_ontap_volume aws_imagebuilder_infrastructure_configuration aws_launch_configuration aws_lb_listener aws_networkfirewall_firewall_policy aws_rds_global_cluster aws_resourcegroups_group aws_route53_resolver_firewall_rule aws_route53_resolver_firewall_rule_group aws_route53profiles_profile aws_s3_bucket_lifecycle_configuration aws_subnet aws_vpc aws_vpc_ipam_pool aws_wafv2_web_acl_association
schema azure hashicorp/azurerm 5.16.0 azurerm_dedicated_host_group azurerm_api_management_workspace azurerm_application_load_balancer_security_policy azurerm_mssql_virtual_machine azurerm_batch_account azurerm_data_protection_backup_vault azurerm_eventhub azurerm_firewall azurerm_lb_outbound_rule azurerm_lb_rule azurerm_linux_function_app azurerm_log_analytics_linked_service azurerm_machine_learning_workspace azurerm_monitor_autoscale_setting azurerm_mssql_managed_instance_start_stop_schedule azurerm_mssql_server azurerm_network_interface azurerm_network_watcher azurerm_recovery_services_vault azurerm_redis_linked_server azurerm_resource_group azurerm_route_map azurerm_site_recovery_fabric azurerm_virtual_hub_security_partner_provider azurerm_virtual_machine_data_disk_attachment azurerm_virtual_network azurerm_virtual_network_gateway_connection azurerm_virtual_wan azurerm_windows_function_app
# A node pool reads its cluster's location and a node group its node
# template's node type, which are mapped. A forwarding rule tells its load
# balancer by its target, and reads the region of its subnet.
# An address reads whether a google_compute_router_nat_address gives it to a
# gateway, and a Firestore database whether a google_firestore_backup_schedule
# backs it up. What stays when a disk goes is told by what attaches a schedule
# to it.
schema google hashicorp/google 8.12.0 google_apigee_instance_attachment google_app_engine_application google_clouddeploy_target google_compute_disk_resource_policy_attachment google_compute_region_disk_resource_policy_attachment google_compute_region_target_http_proxy google_compute_region_target_https_proxy google_compute_region_target_tcp_proxy google_compute_router_nat_address google_compute_subnetwork google_compute_target_grpc_proxy google_compute_target_http_proxy google_compute_target_https_proxy google_compute_target_instance google_compute_target_pool google_compute_target_ssl_proxy google_compute_target_tcp_proxy google_compute_vpn_gateway google_database_migration_service_connection_profile google_firestore_backup_schedule google_healthcare_dataset google_netapp_backup_vault
exit $status
