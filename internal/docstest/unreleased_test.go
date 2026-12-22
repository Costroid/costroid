package docstest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// unreleasedMark is the sentence that marks a part of the docs main has and
// no release does yet. It names the latest release, so the pin that moves the
// docs to the next one refuses each mark, and the release removes them.
var unreleasedMark = regexp.MustCompile("In no release yet: this is on `main`, after ([0-9A-Za-z.-]+)\\.")

// unreleased are the parts of the docs main has and the latest release does
// not: a page, and the first line of it that names the part, a heading or a
// table row. Each must stand under a heading whose section opens with the
// mark, or carry the mark on its own line. A release removes the marks and
// empties this list.
var unreleased = []struct{ page, line string }{
	{"infrastructure.md", "| `azurerm_servicebus_namespace` |"},
	{"infrastructure.md", "| `azurerm_eventhub_namespace` |"},
	{"infrastructure.md", "| `azurerm_eventhub_cluster` |"},
	{"infrastructure.md", "| `google_cloudfunctions2_function` |"},
	{"infrastructure.md", "| `google_redis_instance` |"},
	{"infrastructure.md", "| `google_vpc_access_connector` |"},
	{"infrastructure.md", "| `instances` | `google_vpc_access_connector`"},
	{"infrastructure.md", "| `aws_backup_vault` | T"},
	{"infrastructure.md", "| `aws_backup_logically_air_gapped_vault` | T"},
	{"infrastructure.md", "| `aws_backup_plan` |"},
	{"infrastructure.md", "| `aws_backup_framework`, `aws_backup_restore_testing_plan` |"},
	{"infrastructure.md", "| `aws_sfn_state_machine` |"},
	{"infrastructure.md", "| `aws_networkfirewall_firewall` |"},
	{"infrastructure.md", "| `aws_networkfirewall_vpc_endpoint_association` |"},
	{"infrastructure.md", "| `aws_wafv2_web_acl`, "},
	{"infrastructure.md", "| `aws_wafv2_rule_group` |"},
	{"infrastructure.md", "| `aws_vpn_connection` |"},
	{"infrastructure.md", "| `aws_vpn_concentrator` |"},
	{"infrastructure.md", "| `aws_ec2_client_vpn_endpoint`, "},
	{"infrastructure.md", "| `backup_gb` |"},
	{"infrastructure.md", "| `cross_zone_gb` | `aws_instance`"},
	{"infrastructure.md", "| `cross_region_gb`, `cross_region_to` | Those of `cross_zone_gb`, `aws_elb`"},
	{"infrastructure.md", "| `aws_autoscaling_group` |"},
	{"infrastructure.md", "### AWS Spot prices"},
	{"infrastructure.md", "| `aws_instance` |"},
	{"infrastructure.md", "| `aws_spot_instance_request` |"},
	{"infrastructure.md", "| `aws_eks_node_group` |"},
	{"infrastructure.md", "| `aws_ecs_service` |"},
	{"infrastructure.md", "| `aws_ecs_task_set` |"},
	{"infrastructure.md", "| `auto_mode_spot_instances` |"},
	{"infrastructure.md", "| `fargate_spot_tasks` |"},
	{"infrastructure.md", "| `spot_price_percent` |"},
	{"infrastructure.md", "| `aws_eks_cluster` |"},
	{"infrastructure.md", "| `instance_type` | `aws_autoscaling_group`"},
	{"infrastructure.md", "| `hybrid_node_vcpus` |"},
	{"infrastructure.md", "| `azurerm_redis_cache` "},
	{"infrastructure.md", "| `azurerm_firewall` "},
	{"infrastructure.md", "| `azurerm_firewall_policy` "},
	{"infrastructure.md", "| `azurerm_virtual_network_gateway` "},
	{"infrastructure.md", "| `p2s_connections` "},
	{"infrastructure.md", "| `scale_units` "},
	{"infrastructure.md", "| `azurerm_monitor_metric_alert` "},
	{"infrastructure.md", "| `azurerm_monitor_scheduled_query_rules_alert_v2`, `azurerm_monitor_scheduled_query_rules_alert` "},
	{"infrastructure.md", "| `azurerm_monitor_action_group` "},
	{"infrastructure.md", "| `azurerm_monitor_diagnostic_setting` "},
	{"infrastructure.md", "| `azurerm_application_insights_standard_web_test` "},
	{"infrastructure.md", "| `azurerm_application_insights_web_test` "},
	{"infrastructure.md", "| `time_series` "},
	{"infrastructure.md", "| `emails`, `web_hooks` "},
	{"infrastructure.md", "| `exported_gb` "},
	{"infrastructure.md", "Azure's Spot VMs, scale sets and node pools"},
	{"infrastructure.md", "An Azure public IP address with `ddos_protection_mode`"},
	{"infrastructure.md", "A priced part whose condition waits for a value"},
	{"infrastructure.md", "On AWS the list also holds AWS Organizations"},
	{"infrastructure.md", "On Azure and Google Cloud the list also holds budgets"},
	{"infrastructure.md", "Resources with no charge of their own are counted on one line too"},
	{"infrastructure.md", "| `aws_fsx_backup` |"},
	{"infrastructure.md", "| `aws_efs_replication_configuration` |"},
	{"infrastructure.md", "| `aws_globalaccelerator_accelerator`,"},
	{"infrastructure.md", "| `client_cross_zone_gb` |"},
	{"infrastructure.md", "| `storage_gb` | `aws_fsx_backup` |"},
	{"infrastructure.md", "| `storage_gb`, `replicated_gb` | `aws_efs_replication_configuration` |"},
	{"infrastructure.md", "| `accelerated_gb` |"},
	{"infrastructure.md", "| `endpoint_location`, `client_location` |"},
	{"infrastructure.md", "| `aws_docdb_cluster`, `aws_neptune_cluster` |"},
	{"infrastructure.md", "| `aws_docdb_cluster_instance`, `aws_neptune_cluster_instance` |"},
	{"infrastructure.md", "| `aws_redshift_cluster` |"},
	{"infrastructure.md", "| `aws_redshiftserverless_workgroup`, `aws_redshiftserverless_namespace` |"},
	{"infrastructure.md", "| `aws_mq_broker` |"},
	{"infrastructure.md", "| `aws_directory_service_directory`, `aws_directory_service_region`, `aws_directory_service_shared_directory` |"},
	{"infrastructure.md", "| `aws_dms_replication_instance` |"},
	{"infrastructure.md", "| `aws_mwaa_environment` |"},
	{"infrastructure.md", "| `aws_transfer_server` |"},
	{"infrastructure.md", "| `aws_transfer_connector` |"},
	{"infrastructure.md", "| `aws_transfer_web_app` |"},
	{"infrastructure.md", "| `aws_transfer_workflow` |"},
	{"infrastructure.md", "| `aws_sagemaker_endpoint` |"},
	{"infrastructure.md", "| `aws_sagemaker_endpoint_configuration` |"},
	{"infrastructure.md", "| `aws_sagemaker_notebook_instance` |"},
	{"infrastructure.md", "| `aws_sagemaker_app` |"},
	{"infrastructure.md", "| `aws_sagemaker_space` |"},
	{"infrastructure.md", "| `aws_sagemaker_domain` |"},
	{"infrastructure.md", "| `aws_sagemaker_mlflow_tracking_server` |"},
	{"infrastructure.md", "| `aws_sagemaker_feature_group` |"},
	{"infrastructure.md", "| `scaled_worker_hours`, `scaled_webserver_hours` | `aws_mwaa_environment` |"},
	{"infrastructure.md", "| `metadata_database_gb` | `aws_mwaa_environment` |"},
	{"infrastructure.md", "| `uploaded_gb`, `downloaded_gb` | `aws_transfer_server` |"},
	{"infrastructure.md", "| `as2_messages_received` | `aws_transfer_server` |"},
	{"infrastructure.md", "| `as2_messages_sent` | `aws_transfer_connector` |"},
	{"infrastructure.md", "| `connector_calls`, `sent_gb`, `retrieved_gb` | `aws_transfer_connector` |"},
	{"infrastructure.md", "| `decrypted_gb` | `aws_transfer_workflow` |"},
	{"infrastructure.md", "| `running_hours` | `aws_sagemaker_app`, `aws_sagemaker_mlflow_tracking_server`, `aws_sagemaker_notebook_instance` |"},
	{"infrastructure.md", "| `instances` | `aws_sagemaker_endpoint` |"},
	{"infrastructure.md", "| `data_in_gb`, `data_out_gb` | `aws_sagemaker_endpoint` |"},
	{"infrastructure.md", "| `serverless_seconds`, `provisioned_seconds` | `aws_sagemaker_endpoint` |"},
	{"infrastructure.md", "| `metadata_storage_gb` | `aws_sagemaker_mlflow_tracking_server` |"},
	{"infrastructure.md", "| `home_storage_gb` | `aws_sagemaker_domain` |"},
	{"infrastructure.md", "| `write_request_units`, `read_request_units`, `online_store_gb` | `aws_sagemaker_feature_group` |"},
	{"infrastructure.md", "| `aws_emr_cluster`, `aws_emr_instance_group`, `aws_emr_instance_fleet` |"},
	{"infrastructure.md", "| `aws_emrserverless_application` |"},
	{"infrastructure.md", "| `aws_emrcontainers_virtual_cluster` |"},
	{"infrastructure.md", "| `aws_grafana_workspace`, `aws_grafana_license_association` |"},
	{"infrastructure.md", "| `aws_prometheus_workspace` |"},
	{"infrastructure.md", "| `aws_prometheus_scraper` |"},
	{"infrastructure.md", "| `aws_dx_connection` |"},
	{"infrastructure.md", "| `aws_dx_hosted_connection` |"},
	{"infrastructure.md", "| `aws_dx_private_virtual_interface`, `aws_dx_transit_virtual_interface`, `aws_dx_public_virtual_interface` |"},
	{"infrastructure.md", "| `aws_apprunner_service` |"},
	{"infrastructure.md", "| `aws_synthetics_canary` |"},
	{"infrastructure.md", "| `running_hours` | `aws_emr_cluster`, `aws_emr_instance_group`, `aws_emr_instance_fleet` |"},
	{"infrastructure.md", "| `core_instances` | `aws_emr_cluster` |"},
	{"infrastructure.md", "| `primary_instance_type`, `core_instance_type` | `aws_emr_cluster` |"},
	{"infrastructure.md", "| `instances` | `aws_emr_instance_group` |"},
	{"infrastructure.md", "| `instance_type` | `aws_emr_instance_fleet` |"},
	{"infrastructure.md", "| `vcpu_hours`, `memory_gb_hours` | `aws_emrserverless_application`, `aws_emrcontainers_virtual_cluster` |"},
	{"infrastructure.md", "| `storage_gb_hours` | `aws_emrserverless_application` |"},
	{"infrastructure.md", "| `fargate_vcpu_hours`, `fargate_memory_gb_hours` | `aws_emrcontainers_virtual_cluster` |"},
	{"infrastructure.md", "| `editors`, `viewers` | `aws_grafana_workspace` |"},
	{"infrastructure.md", "| `users` | `aws_grafana_license_association` |"},
	{"infrastructure.md", "| `samples_ingested`, `query_samples` | `aws_prometheus_workspace` |"},
	{"infrastructure.md", "| `storage_gb` | `aws_prometheus_workspace` |"},
	{"infrastructure.md", "| `samples_collected` | `aws_prometheus_scraper` |"},
	{"infrastructure.md", "| `sent_gb` | `aws_dx_private_virtual_interface`, `aws_dx_transit_virtual_interface`, `aws_dx_public_virtual_interface` |"},
	{"infrastructure.md", "| `location_code` | `aws_dx_private_virtual_interface`, `aws_dx_transit_virtual_interface`, `aws_dx_public_virtual_interface` |"},
	{"infrastructure.md", "| `active_instance_hours` | `aws_apprunner_service` |"},
	{"infrastructure.md", "| `added_instance_hours` | `aws_apprunner_service` |"},
	{"infrastructure.md", "| `build_minutes` | `aws_apprunner_service` |"},
	{"infrastructure.md", "| `runs` | `aws_synthetics_canary` |"},
	{"infrastructure.md", "| `aws_guardduty_detector` |"},
	{"infrastructure.md", "| `aws_guardduty_detector_feature`, `aws_guardduty_member_detector_feature`, `aws_guardduty_organization_configuration_feature` |"},
	{"infrastructure.md", "| `aws_guardduty_organization_configuration` |"},
	{"infrastructure.md", "| `aws_guardduty_malware_protection_plan` |"},
	{"infrastructure.md", "| `aws_securityhub_account`, `aws_securityhub_organization_configuration` |"},
	{"infrastructure.md", "| `aws_guardduty_member`, `aws_securityhub_member` |"},
	{"infrastructure.md", "| `aws_securityhub_account_v2` |"},
	{"infrastructure.md", "| `aws_inspector2_enabler`, `aws_inspector2_organization_configuration` |"},
	{"infrastructure.md", "| `aws_macie2_account`, `aws_macie2_member`, `aws_macie2_organization_configuration` |"},
	{"infrastructure.md", "| `aws_macie2_classification_job` |"},
	{"infrastructure.md", "| `aws_detective_graph`, `aws_detective_member`, `aws_detective_organization_configuration` |"},
	{"infrastructure.md", "| `aws_shield_subscription` |"},
	{"infrastructure.md", "| `aws_shield_protection` |"},
	{"infrastructure.md", "| `aws_fms_policy` |"},
	{"infrastructure.md", "| `aws_auditmanager_assessment` |"},
	{"infrastructure.md", "| `aws_securitylake_aws_log_source` |"},
	{"infrastructure.md", "| `aws_config_organization_managed_rule`, `aws_config_organization_custom_rule`, `aws_config_organization_custom_policy_rule`, `aws_config_organization_conformance_pack` |"},
	{"infrastructure.md", "| `management_events`, `network_logs_gb` | `aws_guardduty_detector`, `aws_guardduty_organization_configuration` |"},
	{"infrastructure.md", "| `s3_data_events`, `kubernetes_audit_events`, `malware_scanned_gb`, `lambda_network_logs_gb` | `aws_guardduty_detector`, `aws_guardduty_detector_feature`, `aws_guardduty_member_detector_feature`, `aws_guardduty_organization_configuration_feature` |"},
	{"infrastructure.md", "| `database_vcpus`, `database_acus` | `aws_guardduty_detector`, `aws_guardduty_detector_feature`, `aws_guardduty_member_detector_feature`, `aws_guardduty_organization_configuration_feature` |"},
	{"infrastructure.md", "| `eks_vcpus`, `fargate_vcpus`, `ec2_vcpus`, `ai_events_gb` | `aws_guardduty_detector_feature`, `aws_guardduty_member_detector_feature`, `aws_guardduty_organization_configuration_feature` |"},
	{"infrastructure.md", "| `scanned_gb`, `scanned_objects` | `aws_guardduty_malware_protection_plan` |"},
	{"infrastructure.md", "| `security_checks`, `findings`, `rule_evaluations` | `aws_securityhub_account`, `aws_securityhub_organization_configuration` |"},
	{"infrastructure.md", "| `ec2_instances`, `container_images`, `functions`, `iam_users`, `iam_roles` | `aws_securityhub_account_v2` |"},
	{"infrastructure.md", "| `code_scanned_functions`, `threat_events`, `threat_logs_gb`, `runtime_vcpus` | `aws_securityhub_account_v2` |"},
	{"infrastructure.md", "| `ec2_instances`, `agentless_ec2_instances`, `functions` | `aws_inspector2_enabler`, `aws_inspector2_organization_configuration` |"},
	{"infrastructure.md", "| `images_pushed`, `images_scanned_again` | `aws_inspector2_enabler`, `aws_inspector2_organization_configuration` |"},
	{"infrastructure.md", "| `dependency_scans`, `code_scans`, `template_scans` | `aws_inspector2_enabler`, `aws_inspector2_organization_configuration` |"},
	{"infrastructure.md", "| `buckets`, `objects` | `aws_macie2_account`, `aws_macie2_member`, `aws_macie2_organization_configuration` |"},
	{"infrastructure.md", "| `scanned_gb` | `aws_macie2_account`, `aws_macie2_member`, `aws_macie2_organization_configuration`, `aws_macie2_classification_job` |"},
	{"infrastructure.md", "| `ingested_gb` | `aws_detective_graph`, `aws_detective_member`, `aws_detective_organization_configuration` |"},
	{"infrastructure.md", "| `ingested_gb` | `aws_securitylake_aws_log_source` |"},
	{"infrastructure.md", "| `payer_subscriptions` | `aws_shield_subscription` |"},
	{"infrastructure.md", "| `data_out_gb` | `aws_shield_protection` |"},
	{"infrastructure.md", "| `shield_advanced` | `aws_fms_policy` |"},
	{"infrastructure.md", "| `resource_assessments` | `aws_auditmanager_assessment` |"},
	{"infrastructure.md", "| `evaluations` | `aws_config_organization_managed_rule`, `aws_config_organization_custom_rule`, `aws_config_organization_custom_policy_rule`, `aws_config_organization_conformance_pack` |"},
	{"infrastructure.md", "| `aws_appsync_graphql_api`, `aws_appsync_api` |"},
	{"infrastructure.md", "| `aws_appsync_api_cache` |"},
	{"infrastructure.md", "| `aws_appconfig_environment` |"},
	{"infrastructure.md", "| `aws_codeartifact_domain` |"},
	{"infrastructure.md", "| `aws_codecommit_repository` |"},
	{"infrastructure.md", "| `aws_amplify_app` |"},
	{"infrastructure.md", "| `aws_codebuild_fleet` |"},
	{"infrastructure.md", "| `operations`, `realtime_updates`, `connection_minutes` | `aws_appsync_graphql_api` |"},
	{"infrastructure.md", "| `operations`, `connection_minutes` | `aws_appsync_api` |"},
	{"infrastructure.md", "| `configuration_requests`, `configurations_received`, `experiment_hours` | `aws_appconfig_environment` |"},
	{"infrastructure.md", "| `storage_gb`, `requests` | `aws_codeartifact_domain` |"},
	{"infrastructure.md", "| `active_users` | `aws_codecommit_repository` |"},
	{"infrastructure.md", "| `build_minutes`, `storage_gb`, `served_gb` | `aws_amplify_app` |"},
	{"infrastructure.md", "| `ssr_requests`, `ssr_gb_hours` | `aws_amplify_app` |"},
	{"infrastructure.md", "| `machines` | `aws_codebuild_fleet` |"},
	{"infrastructure.md", "| `machine` | `aws_codebuild_fleet` |"},
	{"infrastructure.md", "Version 6.75.0 of the AWS provider has 1,775 resource types"},
	{"infrastructure.md", "| `storage_gb`, `io_requests`, `backup_storage_gb` | `aws_docdb_cluster`, `aws_neptune_cluster` |"},
	{"infrastructure.md", "| `dcu_hours`, `ncu_hours` |"},
	{"infrastructure.md", "| `storage_gb`, `snapshot_gb` | `aws_redshift_cluster`, `aws_redshiftserverless_namespace` |"},
	{"infrastructure.md", "| `concurrency_scaling_seconds`, `spectrum_scanned_tb` |"},
	{"infrastructure.md", "| `rpu_hours` |"},
	{"infrastructure.md", "| `storage_gb` | `aws_mq_broker` |"},
	{"infrastructure.md", "| `aws_ssm_parameter` |"},
	{"infrastructure.md", "| `aws_cloudwatch_dashboard`, `aws_cloudwatch_log_metric_filter` |"},
	{"infrastructure.md", "| `aws_cloudwatch_metric_stream` |"},
	{"infrastructure.md", "| `aws_flow_log` |"},
	{"infrastructure.md", "| `aws_vpc_peering_connection` |"},
	{"infrastructure.md", "| `aws_cloudwatch_event_bus`, `aws_cloudwatch_event_archive`, `aws_cloudwatch_event_api_destination` |"},
	{"infrastructure.md", "| `aws_pipes_pipe`, `aws_scheduler_schedule` |"},
	{"infrastructure.md", "| `aws_service_discovery_service`, `aws_service_discovery_instance` |"},
	{"infrastructure.md", "| `aws_service_discovery_private_dns_namespace`, `aws_service_discovery_public_dns_namespace` |"},
	{"infrastructure.md", "| `aws_route53_resolver_endpoint` |"},
	{"infrastructure.md", "| `aws_cloudtrail` |"},
	{"infrastructure.md", "| `aws_config_configuration_recorder`, `aws_config_config_rule`, `aws_config_conformance_pack` |"},
	{"infrastructure.md", "| `aws_codepipeline`, `aws_codebuild_project` |"},
	{"infrastructure.md", "| `aws_cognito_user_pool` |"},
	{"infrastructure.md", "| `aws_glue_job`, `aws_glue_crawler` |"},
	{"infrastructure.md", "| `aws_athena_workgroup`, `aws_athena_capacity_reservation` |"},
	{"infrastructure.md", "| `aws_acmpca_certificate_authority` |"},
	{"infrastructure.md", "| `api_requests` | `aws_ssm_parameter` |"},
	{"infrastructure.md", "| `metrics` | `aws_cloudwatch_log_metric_filter` |"},
	{"infrastructure.md", "| `metric_updates` | `aws_cloudwatch_metric_stream` |"},
	{"infrastructure.md", "| `log_gb` | `aws_flow_log` |"},
	{"infrastructure.md", "| `cross_zone_gb`, `sent_gb`, `received_gb` | `aws_vpc_peering_connection` |"},
	{"infrastructure.md", "| `events` | `aws_cloudwatch_event_bus` |"},
	{"infrastructure.md", "| `archived_gb`, `stored_gb` | `aws_cloudwatch_event_archive` |"},
	{"infrastructure.md", "| `invocations` | `aws_cloudwatch_event_api_destination`, `aws_scheduler_schedule` |"},
	{"infrastructure.md", "| `requests` | `aws_pipes_pipe` |"},
	{"infrastructure.md", "| `registered_resources`, `discovery_requests` | `aws_service_discovery_service` |"},
	{"infrastructure.md", "| `queries` | `aws_service_discovery_public_dns_namespace`, `aws_route53_resolver_endpoint` |"},
	{"infrastructure.md", "| `data_events`, `network_events`, `insights_events`, `insights_data_events`, `extra_management_events` | `aws_cloudtrail` |"},
	{"infrastructure.md", "| `configuration_items`, `daily_configuration_items` | `aws_config_configuration_recorder` |"},
	{"infrastructure.md", "| `evaluations` | `aws_config_config_rule`, `aws_config_conformance_pack` |"},
	{"infrastructure.md", "| `action_minutes` | `aws_codepipeline` |"},
	{"infrastructure.md", "| `build_minutes` | `aws_codebuild_project` |"},
	{"infrastructure.md", "| `monthly_active_users`, `federated_users` | `aws_cognito_user_pool` |"},
	{"infrastructure.md", "| `run_minutes`, `dpus`, `shell_dpu_hours` | `aws_glue_job` |"},
	{"infrastructure.md", "| `dpu_hours` | `aws_glue_crawler` |"},
	{"infrastructure.md", "| `scanned_tb` | `aws_athena_workgroup` |"},
	{"infrastructure.md", "| `certificates` | `aws_acmpca_certificate_authority` |"},
	{"infrastructure.md", "| `aws_lambda_event_source_mapping` |"},
	{"infrastructure.md", "| `aws_eks_capability` |"},
	{"infrastructure.md", "| `aws_sesv2_email_identity`, `aws_ses_domain_identity`, `aws_ses_email_identity` |"},
	{"infrastructure.md", "| `aws_sesv2_dedicated_ip_pool`, `aws_sesv2_dedicated_ip_assignment` |"},
	{"infrastructure.md", "| `aws_sesv2_account_vdm_attributes` |"},
	{"infrastructure.md", "| `aws_sesv2_tenant`, `aws_sesv2_multi_region_endpoint` |"},
	{"infrastructure.md", "| `aws_ses_receipt_rule` |"},
	{"infrastructure.md", "| `aws_ecr_registry_scanning_configuration` |"},
	{"infrastructure.md", "| `aws_ecr_replication_configuration` |"},
	{"infrastructure.md", "| `aws_ecrpublic_repository` |"},
	{"infrastructure.md", "| `aws_s3_bucket_inventory`, `aws_s3_bucket_analytics_configuration` |"},
	{"infrastructure.md", "| `aws_s3_bucket_metric` |"},
	{"infrastructure.md", "| `aws_s3_bucket_metadata_configuration` |"},
	{"infrastructure.md", "| `aws_s3control_storage_lens_configuration` |"},
	{"infrastructure.md", "| `aws_s3_bucket_accelerate_configuration` |"},
	{"infrastructure.md", "| `aws_s3_bucket_replication_configuration` |"},
	{"infrastructure.md", "| `aws_s3_directory_bucket` |"},
	{"infrastructure.md", "| `aws_s3control_access_grants_instance` |"},
	{"infrastructure.md", "| `event_poller_units` | `aws_lambda_event_source_mapping` |"},
	{"infrastructure.md", "| `custom_resources` | `aws_eks_capability` |"},
	{"infrastructure.md", "| `emails`, `attachment_gb` | `aws_sesv2_email_identity`, `aws_ses_domain_identity`, `aws_ses_email_identity` |"},
	{"infrastructure.md", "| `emails` | `aws_sesv2_dedicated_ip_pool`, `aws_sesv2_account_vdm_attributes`, `aws_sesv2_tenant`, `aws_sesv2_multi_region_endpoint` |"},
	{"infrastructure.md", "| `emails_received`, `mail_chunks` | `aws_ses_receipt_rule` |"},
	{"infrastructure.md", "| `images_scanned`, `image_rescans` | `aws_ecr_registry_scanning_configuration` |"},
	{"infrastructure.md", "| `replicated_gb`, `replicated_to` | `aws_ecr_replication_configuration`, `aws_s3_bucket_replication_configuration` |"},
	{"infrastructure.md", "| `storage_gb` | `aws_ecrpublic_repository`, `aws_s3_directory_bucket` |"},
	{"infrastructure.md", "| `objects_listed` | `aws_s3_bucket_inventory` |"},
	{"infrastructure.md", "| `objects_monitored` | `aws_s3_bucket_analytics_configuration`, `aws_s3control_storage_lens_configuration` |"},
	{"infrastructure.md", "| `metrics` | `aws_s3_bucket_metric` |"},
	{"infrastructure.md", "| `updates`, `objects` | `aws_s3_bucket_metadata_configuration` |"},
	{"infrastructure.md", "| `accelerated_in_gb`, `accelerated_in_elsewhere_gb`, `accelerated_out_gb` | `aws_s3_bucket_accelerate_configuration` |"},
	{"infrastructure.md", "| `write_requests`, `read_requests`, `upload_gb`, `retrieval_gb` | `aws_s3_directory_bucket` |"},
	{"infrastructure.md", "| `data_access_requests` | `aws_s3control_access_grants_instance` |"},
	{"infrastructure.md", "| `aws_db_instance` | Inst"},
	{"infrastructure.md", "| `aws_rds_cluster` | Aur"},
	{"infrastructure.md", "| `aws_rds_cluster_instance` | Aur"},
	{"infrastructure.md", "| `aws_db_proxy_target` |"},
	{"infrastructure.md", "| `aws_db_proxy_endpoint` |"},
	{"infrastructure.md", "| `aws_db_snapshot`, `aws_db_snapshot_copy`, `aws_db_cluster_snapshot`, `aws_rds_cluster_snapshot_copy`, `aws_db_instance_automated_backups_replication` |"},
	{"infrastructure.md", "| `aws_docdb_cluster_snapshot`, `aws_neptune_cluster_snapshot`, `aws_memorydb_snapshot`, `aws_redshift_cluster_snapshot`, `aws_redshiftserverless_snapshot` |"},
	{"infrastructure.md", "| `aws_redshift_snapshot_copy` |"},
	{"infrastructure.md", "| `aws_rds_export_task` |"},
	{"infrastructure.md", "| `vcpus` | `aws_db_proxy_target` |"},
	{"infrastructure.md", "| `acu_hours` | `aws_db_proxy_target` |"},
	{"infrastructure.md", "| `data_processed_gb`, `availability_zones` | `aws_db_proxy_endpoint` |"},
	{"infrastructure.md", "| `storage_gb` | `aws_db_snapshot`, `aws_db_snapshot_copy`, `aws_db_cluster_snapshot`, `aws_rds_cluster_snapshot_copy`, `aws_db_instance_automated_backups_replication`, `aws_docdb_cluster_snapshot`, `aws_neptune_cluster_snapshot`, `aws_memorydb_snapshot`, `aws_redshift_cluster_snapshot`, `aws_redshiftserverless_snapshot` |"},
	{"infrastructure.md", "| `copied_gb`, `storage_gb` | `aws_redshift_snapshot_copy` |"},
	{"infrastructure.md", "| `exported_gb` | `aws_rds_export_task` |"},
	{"infrastructure.md", "Some types are free until a setting asks for a charge, and are priced from then on."},
	{"troubleshooting.md", "| `costroid: <address> is not priced: <attribute> can turn a charge on"},
	{"troubleshooting.md", "| `costroid: <address>, <parts>, are left out: <path> decides, and is not known until apply`"},
	{"infrastructure.md", "| `google_compute_vpn_tunnel` "},
	{"infrastructure.md", "| `inbound_gb`, `outbound_gb` "},
	{"infrastructure.md", "| `proxy_instances` "},
	{"infrastructure.md", "| `google_compute_security_policy`, `google_compute_region_security_policy` "},
	{"infrastructure.md", "| `google_compute_security_policy_rule`, `google_compute_region_security_policy_rule` "},
	{"infrastructure.md", "| `requests` | `google_compute_security_policy`"},
	{"infrastructure.md", "| `google_cloud_tasks_queue` "},
	{"infrastructure.md", "| `google_workflows_workflow` "},
	{"infrastructure.md", "| `google_eventarc_trigger`, `google_eventarc_channel` "},
	{"infrastructure.md", "| `google_eventarc_message_bus`, `google_eventarc_pipeline` "},
	{"infrastructure.md", "| `operations` "},
	{"infrastructure.md", "| `internal_steps` "},
	{"infrastructure.md", "| `external_steps` "},
	{"infrastructure.md", "| `events_gb` "},
	{"infrastructure.md", "| `events` "},
	{"infrastructure.md", "| `messages` "},
	{"infrastructure.md", "| `transformations` "},
	{"infrastructure.md", "| `google_logging_project_bucket_config`, `google_logging_folder_bucket_config`, `google_logging_organization_bucket_config`, `google_logging_billing_account_bucket_config` "},
	{"infrastructure.md", "| `google_logging_metric`, `google_monitoring_metric_descriptor` "},
	{"infrastructure.md", "| `google_monitoring_uptime_check_config` "},
	{"infrastructure.md", "| `stored_gb`            | `google_"},
	{"infrastructure.md", "| `network_gb` "},
	{"infrastructure.md", "| `retained_gb`          | `google_logging"},
	{"infrastructure.md", "| `data_points` "},
	{"infrastructure.md", "| `executions`           | `google_"},
	{"infrastructure.md", "| `google_certificate_manager_certificate` "},
	{"infrastructure.md", "| `google_certificate_manager_trust_config` "},
	{"infrastructure.md", "| `google_privateca_certificate_authority` "},
	{"infrastructure.md", "| `google_privateca_ca_pool` "},
	{"infrastructure.md", "| `large_key_connections` "},
	{"infrastructure.md", "| `mtls_connections` "},
	{"infrastructure.md", "| `certificates`         | `google_"},
	{"infrastructure.md", "| `google_cloudbuild_trigger` "},
	{"infrastructure.md", "| `google_cloudbuild_worker_pool` "},
	{"infrastructure.md", "| `google_clouddeploy_delivery_pipeline` "},
	{"infrastructure.md", "| `build_minutes` "},
	{"infrastructure.md", "| `google_filestore_instance` "},
	{"infrastructure.md", "| `google_filestore_backup` "},
	{"infrastructure.md", "| `google_memcache_instance` "},
	{"infrastructure.md", "| `storage_gb`           | `google_filestore"},
	{"infrastructure.md", "| `google_spanner_instance` "},
	{"infrastructure.md", "| `google_bigtable_instance` "},
	{"infrastructure.md", "| `storage_gb`           | `google_spanner"},
	{"infrastructure.md", "| `hdd_storage_gb` "},
	{"infrastructure.md", "| `processing_units`     | `google_spanner"},
	{"infrastructure.md", "| `nodes`                | `google_bigtable"},
	{"infrastructure.md", "| `google_dataproc_cluster`"},
	{"infrastructure.md", "| `google_memorystore_instance`, `google_redis_cluster` | Every"},
	{"infrastructure.md", "| `google_firestore_database` | "},
	{"infrastructure.md", "| `google_compute_snapshot` | "},
	{"infrastructure.md", "| `google_compute_resource_policy` | "},
	{"infrastructure.md", "| `google_compute_image` | "},
	{"infrastructure.md", "| `google_network_security_firewall_endpoint` | "},
	{"infrastructure.md", "| `google_compute_firewall_policy_rule`, `google_compute_network_firewall_policy_rule`, `google_compute_region_network_firewall_policy_rule` | "},
	{"infrastructure.md", "| `google_compute_firewall_policy_with_rules`, `google_compute_network_firewall_policy_with_rules`, `google_compute_region_network_firewall_policy_with_rules` | "},
	{"infrastructure.md", "| `google_compute_firewall_policy` | "},
	{"infrastructure.md", "| `google_cloud_run_v2_worker_pool` | "},
	{"infrastructure.md", "| `stored_gb`            | `google_firestore_database`"},
	{"infrastructure.md", "| `document_reads`       | "},
	{"infrastructure.md", "| `document_writes`      | "},
	{"infrastructure.md", "| `document_deletes`     | "},
	{"infrastructure.md", "| `ttl_deletes`          | "},
	{"infrastructure.md", "| `read_units`           | "},
	{"infrastructure.md", "| `write_units`          | "},
	{"infrastructure.md", "| `realtime_units`       | "},
	{"infrastructure.md", "| `backup_gb`            | `google_firestore_database`"},
	{"infrastructure.md", "| `stored_gb`            | `google_compute_snapshot`"},
	{"infrastructure.md", "| `stored_gb`            | `google_compute_resource_policy`"},
	{"infrastructure.md", "| `inspected_gb`         | "},
	{"infrastructure.md", "| `standard_gb`          | "},
	{"infrastructure.md", "| `virtual_machines`     | "},
	{"infrastructure.md", "| `rule_attributes`      | "},
	{"infrastructure.md", "| `instance_seconds`     | `google_cloud_run_v2_worker_pool`"},
	{"infrastructure.md", "| `google_composer_environment` "},
	{"infrastructure.md", "| `google_compute_interconnect` "},
	{"infrastructure.md", "| `google_compute_interconnect_attachment` "},
	{"infrastructure.md", "| `google_gke_backup_backup_plan` "},
	{"infrastructure.md", "| `dcu_hours`            |"},
	{"infrastructure.md", "| `worker_hours`         |"},
	{"infrastructure.md", "| `database_gb`          |"},
	{"infrastructure.md", "| `capacity`             | `google_compute_int"},
	{"infrastructure.md", "| `namespaces`           | `google_gke"},
	{"infrastructure.md", "| `backup_gb`            | `google_gke"},
	{"infrastructure.md", "| `google_compute_region_instance_template` "},
	{"infrastructure.md", "| `backup_storage_gb`    | `google_memorystore"},
	{"infrastructure.md", "| `google_alloydb_instance` "},
	{"infrastructure.md", "| `google_alloydb_cluster` "},
	{"infrastructure.md", "| `google_alloydb_backup` "},
	{"infrastructure.md", "| `storage_gb`           | `google_alloydb"},
	{"infrastructure.md", "| `backup_storage_gb`    | `google_alloydb"},
	{"infrastructure.md", "| `azurerm_virtual_hub` "},
	{"infrastructure.md", "| `azurerm_vpn_gateway`, `azurerm_vpn_gateway_connection` "},
	{"infrastructure.md", "| `azurerm_point_to_site_vpn_gateway` "},
	{"infrastructure.md", "| `azurerm_express_route_gateway`"},
	{"infrastructure.md", "| `azurerm_virtual_network_peering`"},
	{"infrastructure.md", "| `routing_units`"},
	{"infrastructure.md", "| `processed_gb`         | `azurerm_virtual_hub"},
	{"infrastructure.md", "| `received_gb`, `sent_gb`"},
	{"infrastructure.md", "| `p2s_connections`      | `azurerm_point"},
	{"infrastructure.md", "| `azurerm_express_route_circuit` | The fee"},
	{"infrastructure.md", "| `azurerm_express_route_port`"},
	{"infrastructure.md", "| `outbound_gb`          | `azurerm_express"},
	{"infrastructure.md", "| `zone`                 | `azurerm_express"},
	{"infrastructure.md", "| `azurerm_bastion_host`"},
	{"infrastructure.md", "| `azurerm_private_dns_resolver_inbound"},
	{"infrastructure.md", "| `azurerm_route_server`"},
	{"infrastructure.md", "| `azurerm_network_ddos_protection_plan`"},
	{"infrastructure.md", "| `azurerm_static_web_app`"},
	{"infrastructure.md", "| `azurerm_cdn_frontdoor_profile`"},
	{"infrastructure.md", "| `requests`, `outbound_gb`, `origin_gb` | `azurerm_cdn"},
	{"infrastructure.md", "| `protected_ips`     "},
	{"infrastructure.md", "| `bandwidth_overage_gb`"},
	{"infrastructure.md", "| `internet_egress_gb`   | `azurerm_bastion"},
	{"infrastructure.md", "| `azurerm_data_factory`,"},
	{"infrastructure.md", "| `azurerm_data_factory_integration_runtime_azure_ssis`"},
	{"infrastructure.md", "| `azurerm_automation_account`"},
	{"infrastructure.md", "| `activity_runs`"},
	{"infrastructure.md", "| `copy_diu_hours`"},
	{"infrastructure.md", "| `copy_hours`"},
	{"infrastructure.md", "| `pipeline_activity_hours`"},
	{"infrastructure.md", "| `external_activity_hours`"},
	{"infrastructure.md", "| `data_flow_vcore_hours`"},
	{"infrastructure.md", "| `running_hours`"},
	{"infrastructure.md", "| `job_minutes_past_free`"},
	{"infrastructure.md", "| `watcher_hours_past_free`"},
	{"infrastructure.md", "| `azurerm_public_ip_prefix`"},
	{"infrastructure.md", "| `azurerm_network_watcher_flow_log`"},
	{"infrastructure.md", "| `azurerm_network_manager`"},
	{"infrastructure.md", "| `azurerm_iothub`"},
	{"infrastructure.md", "| `azurerm_iothub_dps`"},
	{"infrastructure.md", "| `azurerm_dashboard_grafana`"},
	{"infrastructure.md", "| `collected_gb_past_free`"},
	{"infrastructure.md", "| `analytics_gb`"},
	{"infrastructure.md", "| `virtual_networks`, `managed_ips`"},
	{"infrastructure.md", "| `reachability_analyses`"},
	{"infrastructure.md", "| `operations`           | `azurerm_iothub_dps`"},
	{"infrastructure.md", "| `active_users`"},
	{"infrastructure.md", "| `azurerm_traffic_manager_profile` "},
	{"infrastructure.md", "| `azurerm_traffic_manager_azure_endpoint`"},
	{"infrastructure.md", "| `azurerm_traffic_manager_nested_endpoint` "},
	{"infrastructure.md", "| `azurerm_container_group` "},
	{"infrastructure.md", "| `azurerm_search_service` "},
	{"infrastructure.md", "| `azurerm_managed_redis` "},
	{"infrastructure.md", "| `azurerm_mssql_managed_instance` "},
	{"infrastructure.md", "| `backup_gb_past_free` "},
	{"infrastructure.md", "| `long_term_backup_gb` "},
	{"infrastructure.md", "| `azurerm_snapshot` "},
	{"infrastructure.md", "| `azurerm_backup_protected_vm` "},
	{"infrastructure.md", "| `azurerm_backup_container_storage_account` "},
	{"infrastructure.md", "| `azurerm_data_protection_backup_instance_blob_storage`"},
	{"infrastructure.md", "| `azurerm_data_protection_backup_instance_postgresql_flexible_server`"},
	{"infrastructure.md", "| `azurerm_data_protection_backup_instance_disk`"},
	{"infrastructure.md", "| `azurerm_site_recovery_replicated_vm`"},
	{"infrastructure.md", "| `protected_gb`         | `azurerm_"},
	{"infrastructure.md", "| `vaulted_gb`           | `azurerm_"},
	{"infrastructure.md", "| `backup_gb`            | `azurerm_backup"},
	{"infrastructure.md", "| `snapshot_gb`          | `azurerm_"},
	{"infrastructure.md", "| `write_operations`     | `azurerm_data"},
	{"infrastructure.md", "| `run_seconds` "},
	{"infrastructure.md", "| `queries`              | `azurerm_traffic"},
	{"infrastructure.md", "| `azurerm_app_configuration`"},
	{"infrastructure.md", "| `azurerm_signalr_service`"},
	{"infrastructure.md", "| `overage_requests`"},
	{"infrastructure.md", "| `replica_overage_requests`"},
	{"infrastructure.md", "| `messages_past_quota`"},
	{"infrastructure.md", "| `units`                | `azurerm_signalr"},
	{"infrastructure.md", "| `azurerm_mssql_database` "},
	{"infrastructure.md", "| `azurerm_mssql_elasticpool` "},
	{"infrastructure.md", "| `google_secret_manager_regional_secret`"},
	{"infrastructure.md", "| `google_bigquery_capacity_commitment` "},
	{"infrastructure.md", "| `google_bigquery_bi_reservation` "},
	{"infrastructure.md", "| `google_compute_instant_snapshot`"},
	{"infrastructure.md", "| `google_compute_reservation` "},
	{"infrastructure.md", "| `google_workbench_instance` "},
	{"infrastructure.md", "| `google_app_engine_standard_app_version` "},
	{"infrastructure.md", "| `google_app_engine_flexible_app_version` "},
	{"infrastructure.md", "| `namespaces`           | `azurerm_"},
	{"infrastructure.md", "| `semantic_queries` "},
	{"infrastructure.md", "| `active_versions`      | `google_secret_manager_regional"},
	{"infrastructure.md", "| `access_operations`    | `google_secret_manager_regional"},
	{"infrastructure.md", "| `rotations`            | `google_secret_manager_regional"},
	{"infrastructure.md", "| `changed_gb` "},
	{"infrastructure.md", "| `instance_hours`       | `google_app"},
	{"infrastructure.md", "| `internet_egress_gb`   | `google_app"},
	{"infrastructure.md", "| `azurerm_app_service_environment_v3` |"},
	{"infrastructure.md", "| `azurerm_storage_table` |"},
	{"infrastructure.md", "| `azurerm_storage_queue` |"},
	{"infrastructure.md", "| `azurerm_storage_encryption_scope` |"},
	{"infrastructure.md", "| `azurerm_synapse_sql_pool` |"},
	{"infrastructure.md", "| `azurerm_synapse_spark_pool` |"},
	{"infrastructure.md", "| `azurerm_synapse_workspace` |"},
	{"infrastructure.md", "| `azurerm_kusto_cluster` |"},
	{"infrastructure.md", "| `azurerm_stream_analytics_job` |"},
	{"infrastructure.md", "| `azurerm_stream_analytics_cluster` |"},
	{"infrastructure.md", "| `azurerm_cognitive_deployment` |"},
	{"infrastructure.md", "| `azurerm_cognitive_account` |"},
	{"infrastructure.md", "| `azurerm_machine_learning_compute_instance` |"},
	{"infrastructure.md", "| `azurerm_machine_learning_compute_cluster` |"},
	{"infrastructure.md", "| `google_compute_instance_from_template` |"},
	{"infrastructure.md", "| `running_hours`        | `azurerm_synapse_sql_pool`"},
	{"infrastructure.md", "| `devices`              | `azurerm_stream_analytics_job`"},
	{"infrastructure.md", "| `node_hours`           | `azurerm_synapse_spark_pool`"},
	{"infrastructure.md", "| `sql_processed_tb`     | `azurerm_synapse_workspace`"},
	{"infrastructure.md", "| `activity_runs`, `copy_diu_hours`, `pipeline_activity_hours`, `external_activity_hours`, `data_flow_vcore_hours` | `azurerm_synapse_workspace`"},
	{"infrastructure.md", "| `storage_gb`           | `azurerm_storage_table`"},
	{"infrastructure.md", "| `write_operations`, `batch_write_operations`, `read_operations`, `scan_operations`, `list_operations`, `delete_operations` | `azurerm_storage_table`"},
	{"infrastructure.md", "| `class_1_operations`, `class_2_operations` | `azurerm_storage_queue`"},
	{"infrastructure.md", "| `input_tokens`, `cached_input_tokens`, `output_tokens` | `azurerm_cognitive_deployment`"},
	{"infrastructure.md", "| `azurerm_image` |"},
	{"infrastructure.md", "| `azurerm_shared_image_version` |"},
	{"infrastructure.md", "| `azurerm_elastic_san` |"},
	{"infrastructure.md", "| `azurerm_netapp_pool` |"},
	{"infrastructure.md", "| `azurerm_databricks_workspace` |"},
	{"infrastructure.md", "| `azurerm_powerbi_embedded` |"},
	{"infrastructure.md", "| `azurerm_eventgrid_namespace` |"},
	{"infrastructure.md", "| `azurerm_eventgrid_topic`, `azurerm_eventgrid_domain`, `azurerm_eventgrid_system_topic` |"},
	{"infrastructure.md", "| `azurerm_eventgrid_event_subscription` |"},
	{"infrastructure.md", "| `azurerm_notification_hub_namespace` |"},
	{"infrastructure.md", "| `image_gb`             | `azurerm_image`"},
	{"infrastructure.md", "| `cool_data_gib`        | `azurerm_netapp_pool` with `cool_access_enabled`"},
	{"infrastructure.md", "| `running_hours`        | `azurerm_powerbi_embedded`"},
	{"infrastructure.md", "| `all_purpose_dbus`, `jobs_dbus`, `sql_dbus`, `sql_pro_dbus`, `serverless_sql_dbus`, `serverless_jobs_dbus`, `serverless_notebook_dbus` | `azurerm_databricks_workspace`"},
	{"infrastructure.md", "| `mqtt_operations`, `event_operations` | `azurerm_eventgrid_namespace`"},
	{"infrastructure.md", "| `operations`           | `azurerm_eventgrid_topic`"},
	{"infrastructure.md", "| `pushes`               | `azurerm_notification_hub_namespace`"},
	{"infrastructure.md", "| `azurerm_virtual_machine_scale_set` |"},
	{"infrastructure.md", "| `azurerm_batch_pool` |"},
	{"infrastructure.md", "| `azurerm_fabric_capacity` |"},
	{"infrastructure.md", "| `azurerm_analysis_services_server` |"},
	{"infrastructure.md", "| `azurerm_hdinsight_hadoop_cluster`, `azurerm_hdinsight_spark_cluster`, `azurerm_hdinsight_hbase_cluster`, `azurerm_hdinsight_interactive_query_cluster`, `azurerm_hdinsight_kafka_cluster` |"},
	{"infrastructure.md", "| `azurerm_bot_service_azure_bot`, `azurerm_bot_channels_registration`, `azurerm_bot_web_app` |"},
	{"infrastructure.md", "| `azurerm_communication_service` |"},
	{"infrastructure.md", "| `azurerm_key_vault_managed_hardware_security_module` |"},
	{"infrastructure.md", "| `azurerm_log_analytics_data_export_rule` |"},
	{"infrastructure.md", "| `node_hours`           | `azurerm_batch_pool`"},
	{"infrastructure.md", "| `instances`            | `azurerm_virtual_machine_scale_set`"},
	{"infrastructure.md", "| `internet_egress_gb`   | `azurerm_virtual_machine_scale_set`"},
	{"infrastructure.md", "| `cross_region_gb`, `cross_region_to` | `azurerm_virtual_machine_scale_set`"},
	{"infrastructure.md", "| `worker_nodes`         | `azurerm_hdinsight_hadoop_cluster`"},
	{"infrastructure.md", "| `running_hours`        | `azurerm_fabric_capacity`"},
	{"infrastructure.md", "| `premium_messages`     | `azurerm_bot_service_azure_bot`"},
	{"infrastructure.md", "| `emails`, `email_data_mb` | `azurerm_communication_service`"},
	{"infrastructure.md", "| `export_gb`            | `azurerm_log_analytics_data_export_rule`"},
}

// latestRelease is the version of the first release CHANGELOG.md describes.
func latestRelease(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`(?m)^## ([0-9][0-9A-Za-z.-]*) \(`).FindSubmatch(data)
	if found == nil {
		t.Fatal("CHANGELOG.md describes no release")
	}
	return string(found[1])
}

// level is the heading level of a line, 0 when it is no heading.
func level(line string) int {
	marks := len(line) - len(strings.TrimLeft(line, "#"))
	if marks == 0 || marks > 6 || !strings.HasPrefix(line[marks:], " ") {
		return 0
	}
	return marks
}

// marked says whether the line at index of lines carries the mark, or stands
// under a heading, its own or any above it, whose section opens with it.
func marked(lines []string, index int) bool {
	if unreleasedMark.MatchString(lines[index]) {
		return true
	}
	opens := func(heading int) bool {
		for _, line := range lines[heading+1:] {
			if strings.TrimSpace(line) == "" {
				continue
			}
			return strings.HasPrefix(line, "> ") && unreleasedMark.MatchString(line)
		}
		return false
	}
	below := 7
	for i := index; i >= 0; i-- {
		if depth := level(lines[i]); depth > 0 && depth < below {
			if opens(i) {
				return true
			}
			below = depth
		}
	}
	return false
}

// TestTheDocsMarkWhatNoReleaseHasYet holds each part of the docs that main
// has and the latest release does not to the mark, so a reader who installs
// the release the recipes pin is not sent to a command, a flag, a key, an
// input or an attribute that release refuses. Every mark names the latest
// release CHANGELOG.md describes.
func TestTheDocsMarkWhatNoReleaseHasYet(t *testing.T) {
	release := latestRelease(t)
	pages := map[string][]string{}
	read := func(page string) []string {
		if lines, ok := pages[page]; ok {
			return lines
		}
		data, err := os.ReadFile(filepath.Join("../../docs", page))
		if err != nil {
			t.Fatal(err)
		}
		pages[page] = strings.Split(string(data), "\n")
		return pages[page]
	}
	for _, part := range unreleased {
		lines := read(part.page)
		index := -1
		for i, line := range lines {
			if strings.HasPrefix(line, part.line) {
				index = i
				break
			}
		}
		if index < 0 {
			t.Errorf("docs/%s has no line that opens with %q", part.page, part.line)
			continue
		}
		if !marked(lines, index) {
			t.Errorf("docs/%s:%d is in no release yet and is not marked: %s", part.page, index+1, part.line)
		}
	}
	all, err := filepath.Glob("../../docs/*.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range append(all, "../../README.md") {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			for _, mark := range unreleasedMark.FindAllStringSubmatch(line, -1) {
				if mark[1] != release {
					t.Errorf("%s:%d marks a part as after %s, and the latest release is %s", filepath.Base(path), i+1, mark[1], release)
				}
			}
			if strings.Contains(line, "In no release yet") && !unreleasedMark.MatchString(line) {
				t.Errorf("%s:%d writes the mark otherwise: %s", filepath.Base(path), i+1, line)
			}
		}
	}
}
