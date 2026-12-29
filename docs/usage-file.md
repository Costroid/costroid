# The usage file

The usage file, `costroid-usage.yaml`, tells [`costroid infra estimate`](infrastructure.md) what a plan cannot state, such as how many gigabytes a NAT gateway processes or which operating system an AMI runs:

```yaml
version: 1
resources:
  aws_nat_gateway:
    data_processed_gb: 500
  aws_nat_gateway.egress:
    availability_zones: 3
  module.build.*:
    operating_system: Windows
```

A key is a resource address, an address with `*`, or a resource type. For each value, the most exact key that states it wins: an address, then the pattern with the fewest `*`, then the type. A key no mapping reads is refused, so a typing mistake does not pass unseen. An address or a pattern that no resource of the plan has is named on standard error, as an address without its `[0]` is. The run goes on, because one file can serve several plans. For a directory of plans that share one file, the log names none of them, and it never names a resource type that the plan lacks. [Write the usage file](infrastructure.md#write-the-usage-file) shows the command that writes the file for a plan.

## Azure's own types

A resource of a Bicep file, of an ARM template or of the `azapi` provider takes its Azure type as a key, in any case and with no API version:

```yaml
version: 1
resources:
  Microsoft.Web/serverfarms:
    internet_egress_gb: 300
  Microsoft.Web/serverfarms.reports:
    internet_egress_gb: 20
```

Here every App Service plan sends 300 GB a month to the internet, but for the one whose symbolic name is `reports`. The table below names each type as `azurerm` does. [The Azure types and their names in `azurerm`](priced-resources.md#azure-resources-of-the-azapi-provider) stand side by side in another table, or let `costroid infra usage` write the keys for you. The `azurerm` type is a key of such a resource too, and gives way to the Azure type. A resource of `azurerm` itself takes the `azurerm` type alone.

## CloudFormation's own types

A resource of [a change set](infrastructure.md#estimate-a-cloudformation-sam-or-cdk-stack) takes its CloudFormation type as a key, such as `AWS::EC2::NatGateway`, or its own name, such as `shop/Web`. The `aws` provider's type is a key of such a resource too, and gives way to the CloudFormation type. The usage keys under a type are those of the `aws` provider's type in the table below, and `costroid infra usage` writes them for you.

## Pulumi's own types

A resource of [a preview](infrastructure.md#estimate-a-pulumi-stack) takes its Pulumi type as a key, in the short form or in full, or its own name:

```yaml
version: 1
resources:
  aws:ec2:NatGateway:
    data_processed_gb: 500
  aws:ec2/instance:Instance:
    internet_egress_gb: 10
  aws:ec2:Instance::reports:
    internet_egress_gb: 200
```

The usage keys under a type are those of the Terraform type in the table below that makes the same thing, and `costroid infra usage` writes them for you. That type is a key of such a resource too, and gives way to Pulumi's.

## Every key

State data between zones and regions once, on the resource that sends it. The keys mean the same on each resource that takes them:

```yaml
version: 1
resources:
  google_compute_instance.api:
    cross_zone_gb: 900 # calls to the database in another zone
    cross_region_gb: 250 # the nightly copy
    cross_region_to: us-east4
  aws_instance.api:
    cross_zone_gb: 900
    cross_region_gb: 250
    cross_region_to: eu-west-1
```

| Usage key              | Resource          | Value                                                                                                                             |
| ---------------------- | ----------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| `operating_system`     | `aws_instance`, `aws_spot_instance_request`, `aws_autoscaling_group`, `aws_eks_node_group`, `aws_ec2_fleet`, `aws_spot_fleet_request`, `aws_batch_compute_environment`, `aws_imagebuilder_image`, `aws_imagebuilder_image_pipeline` | `Linux`, the fallback where the plan does not hold the image, `Windows`, `RHEL`, `SUSE`, `Red Hat Enterprise Linux with HA` or `Ubuntu Pro`                              |
| `data_processed_gb`    | `aws_nat_gateway`, `aws_vpc_endpoint`, `aws_ec2_transit_gateway_vpc_attachment` | GB a month, such as `500` or `0.5`. No fallback: without it, data processed is left out                                           |
| `availability_zones`   | `aws_nat_gateway`, `aws_lb`, `aws_vpc_endpoint` | The Availability Zones a regional NAT gateway spans when the plan does not list them, or a gateway load balancer or an interface endpoint is in when the plan cannot place its subnets. No fallback |
| `data_processed_gb`, `availability_zones` | `aws_opensearch_vpc_endpoint`, `aws_opensearchserverless_vpc_endpoint`, `aws_msk_vpc_connection` | GB a month through the endpoint, and the Availability Zones it is in when the plan cannot place its subnets. No fallback. |
| `storage_gb` | `aws_ebs_snapshot`, `aws_ebs_snapshot_copy` | GB a month the snapshot is billed for: in the standard tier the blocks changed since the snapshot before it, in the archive tier the full snapshot. No fallback |
| `archive_retrieval_gb` | `aws_ebs_snapshot`, `aws_ebs_snapshot_copy` | GB a month restored from the archive tier. No fallback |
| `public_ipv4_addresses` | `aws_instance`, `aws_autoscaling_group`, `aws_eks_node_group`, `aws_lb`, `aws_alb`, `aws_elb` | The public IPv4 addresses the resource has on average in a month, read when the plan does not tell them. No fallback |
| `node_volume_type` | `aws_eks_node_group` | `gp2` or `gp3`, the type of each node's root volume in a group with no launch template, or with one that maps none. No fallback |
| `node_volume_gb` | `aws_eks_node_group` | The size in GB of each node's root volume, where the launch template maps none. No fallback |
| `root_volume_type` | `aws_instance`, `aws_spot_instance_request`, `aws_autoscaling_group`, `aws_ec2_fleet`, `aws_spot_fleet_request`, `aws_batch_compute_environment`, `aws_elastic_beanstalk_environment`, `aws_lambda_capacity_provider` | `gp2` or `gp3`, the type of each instance's root volume, where the plan does not tell it. No fallback |
| `root_volume_gb` | `aws_instance`, `aws_spot_instance_request`, `aws_autoscaling_group`, `aws_ec2_fleet`, `aws_spot_fleet_request`, `aws_batch_compute_environment`, `aws_elastic_beanstalk_environment`, `aws_lambda_capacity_provider` | The size in GB of each instance's root volume, where the plan does not tell it. No fallback |
| `auto_mode_instances` | `aws_eks_cluster` | The On-Demand instances EKS Auto Mode runs on average in a month, a whole number. No fallback |
| `auto_mode_spot_instances` | `aws_eks_cluster` | The Spot instances EKS Auto Mode runs on average in a month, a whole number. No fallback |
| `auto_mode_instance_type` | `aws_eks_cluster` | The type of those instances, such as `m7i.large`. No fallback |
| `hybrid_node_vcpus` | `aws_eks_cluster` | The vCPUs of the cluster's hybrid nodes, all added up, on average in a month. AWS bills at most 32 for one node, so count a larger node as 32. No fallback |
| `internet_egress_gb` | `aws_instance`, `aws_autoscaling_group`, `aws_ecs_service`, `aws_ecs_task_set`, `aws_eks_node_group`, `aws_nat_gateway`, `aws_lb`, `aws_alb`, `aws_elb`, `aws_s3_bucket`, `aws_ecr_repository`, `aws_api_gateway_rest_api`, `aws_apigatewayv2_api`, `aws_vpn_connection` | GB a month sent out to the internet, stated on the resource it leaves from: what an instance sends through a NAT gateway or a load balancer belongs on that. AWS gives each account 100 GB a month free, and the estimate does not take it off. No fallback |
| `fargate_tasks` | `aws_ecs_service`, `aws_ecs_task_set` | The On-Demand Fargate tasks the service or task set runs on average in a month, a whole number. Without it, the On-Demand share of `desired_count`, or a task set's share of it, or no price when the plan does not say the tasks run on Fargate |
| `fargate_spot_tasks` | `aws_ecs_service`, `aws_ecs_task_set` | The Fargate Spot tasks the service or task set runs on average in a month, a whole number. State it beside `fargate_tasks` when the service runs both. Without it, the Spot share of `desired_count` by the base and weight of the capacity provider strategy |
| `fargate_task_hours` | `aws_ecs_task_definition` | The hours that all tasks started from the definition run on Fargate in a month, such as 15 for a task of 30 minutes a day. Leave out the tasks a service runs. No fallback |
| `fargate_spot_task_hours` | `aws_ecs_task_definition` | The same hours on Fargate Spot. Not priced unless stated |
| `spot_price_percent` | `aws_instance`, `aws_spot_instance_request`, `aws_autoscaling_group`, `aws_eks_node_group`, `aws_eks_cluster`, `aws_ecs_service`, `aws_ecs_task_set`, `aws_ecs_task_definition`, `aws_emr_cluster`, `aws_emr_instance_group`, `aws_emr_instance_fleet`, `aws_ec2_fleet`, `aws_spot_fleet_request`, `aws_batch_compute_environment`, `aws_batch_job_definition`, `aws_elastic_beanstalk_environment` | What you pay for Spot, as a whole percentage of the On-Demand price, such as `35`. Without it, 100 at `defaulted_attribute`, [the most a Spot instance can cost](priced-resources.md#aws-spot-prices) |
| `fargate_vcpu_hours`, `fargate_memory_gb_hours` | `aws_eks_fargate_profile` | The vCPU-hours and GB-hours of the profile's pods in a month, at the size Fargate gives each pod. No fallback |
| `fargate_storage_gb_hours` | `aws_eks_fargate_profile` | GB-hours a month of ephemeral storage above the 20 GB each pod has at no charge. No fallback |
| `instances` | `aws_autoscaling_group` | The instances the group runs on average in a month, a whole number, read when the plan does not know the desired capacity, or states it in vCPUs or memory. A group whose policy weights its types counts it in weights. Without it, `min_size`, at `defaulted_attribute` |
| `instance_type` | `aws_autoscaling_group` | The type the instances of a mixed instances policy have, such as `m7g.large`, in place of the first the policy lists. A policy that picks its types by their attributes needs it |
| `io_requests_millions` | `aws_ebs_volume`  | Millions of I/O requests a month to a `standard` volume, such as `2` or `0.5`. No fallback: without it, the requests are left out |
| `capacity_unit_hours`  | `aws_lb`, `aws_alb` | Capacity unit-hours a month above any the load balancer reserves, such as `1488` for an average of 2 in December. No fallback |
| `data_processed_gb`    | `aws_elb`         | GB a month the Classic Load Balancer processes. No fallback                                                                        |
| `backup_storage_gb`    | `aws_db_instance`, `aws_rds_cluster` | GB a month of backups past the free amount, the storage provisioned in the account and Region, or an Aurora cluster's size. No fallback |
| `client_cross_zone_gb` | `aws_db_instance`, `aws_rds_cluster`, `aws_elasticache_cluster`, `aws_elasticache_replication_group`, `aws_msk_cluster` | GB a month between the service and its clients in other Availability Zones, both ways. AWS bills the client alone for a database or a cache, and both ends for an MSK cluster, so the estimate counts each GB once or twice. State it here and not on the client. What AWS copies between the zones of a Multi-AZ database or between MSK brokers costs nothing. No fallback |
| `io_requests`          | `aws_db_instance`, `aws_rds_cluster` | I/O requests a month to magnetic storage, or to an Aurora cluster on Standard storage. No fallback |
| `cpu_credit_vcpu_hours` | `aws_instance`, `aws_autoscaling_group`, `aws_eks_node_group`, `aws_db_instance`, `aws_rds_cluster_instance`, `aws_docdb_cluster_instance`, `aws_neptune_cluster_instance`, `aws_dms_replication_instance` | vCPU-hours of CPU credits the resource's burstable instances spend past their baseline in a month, all together. No fallback |
| `dcu_hours` | `aws_dms_replication_config` | Hours of DMS capacity units a month: 4 DCUs over 100 hours are `400`. Without them, the least capacity of a replication that keeps running, at `defaulted_attribute`. |
| `detailed_monitoring_metrics` | `aws_instance`, `aws_autoscaling_group`, `aws_eks_node_group` | The metrics each instance sends with detailed monitoring on, which depends on its type. Without it, 7, the number in AWS's own example, at `defaulted_attribute` |
| `enhanced_monitoring_gb` | `aws_db_instance`, `aws_rds_cluster_instance` | GB a month of log data Enhanced Monitoring sends to CloudWatch Logs, more at a shorter `monitoring_interval`. No fallback |
| `storage_gb` | `aws_s3_bucket` | GB in S3 Standard on average in a month, older versions of objects included. No fallback |
| `put_requests`, `get_requests` | `aws_s3_bucket` | Requests a month to S3 Standard: PUT, COPY, POST and LIST in the first, GET and the rest in the second. No fallback |
| `standard_ia_storage_gb`, `one_zone_ia_storage_gb`, `glacier_instant_storage_gb`, `glacier_flexible_storage_gb` | `aws_s3_bucket` | GB in each class on average in a month. A class not stated is not priced |
| `intelligent_tiering_frequent_gb`, `intelligent_tiering_infrequent_gb`, `intelligent_tiering_archive_instant_gb` | `aws_s3_bucket` | GB in each tier of S3 Intelligent-Tiering on average in a month. A tier not stated is not priced |
| `intelligent_tiering_objects` | `aws_s3_bucket` | The objects of 128 KB and above that Intelligent-Tiering monitors. Not priced unless stated |
| `standard_ia_retrieval_gb`, `one_zone_ia_retrieval_gb`, `glacier_instant_retrieval_gb` | `aws_s3_bucket` | GB a month read from each class. Not priced unless stated |
| `requests` | `aws_lambda_function`, `aws_lambda_provisioned_concurrency_config` | Runs a month: on the function those on-demand capacity serves, on the provisioned concurrency those it serves. No fallback |
| `average_duration_ms` | `aws_lambda_function`, `aws_lambda_provisioned_concurrency_config` | How long one of those runs is billed for on average, in milliseconds. No fallback |
| `read_capacity_units`, `write_capacity_units` | `aws_dynamodb_table` | The capacity units a provisioned table and its global indexes have on average in a month, for a table that scales. Without it, the plan's |
| `read_request_units`, `write_request_units` | `aws_dynamodb_table`, `aws_dynamodb_table_replica`, `aws_dynamodb_global_secondary_index` | The request units an on-demand table and its global indexes use in a month, or an index that is a resource of its own. A replica's writes are those of its table over all its Regions. No fallback |
| `replica_read_request_units` | `aws_dynamodb_table` | The read request units each `replica` of an on-demand table serves in a month. No fallback |
| `storage_gb` | `aws_dynamodb_global_secondary_index` | GB the index holds on average in a month. No fallback |
| `storage_gb`, `recovery_storage_gb` | `aws_dynamodb_table`, `aws_dynamodb_table_replica` | GB the table and its indexes hold on average in a month, and GB point-in-time recovery is billed for, which are the table's and its local indexes'. No fallback |
| `stream_read_requests` | `aws_dynamodb_table` | GetRecords requests a month to the table's stream from readers of your own. Not priced unless stated |
| `nodes` | `aws_elasticache_replication_group`, `aws_memorydb_cluster` | The nodes it runs on average in a month over all its shards, for one that scales. Without it, the plan's |
| `backup_storage_gb` | `aws_elasticache_replication_group`, `aws_elasticache_cluster`, `aws_elasticache_serverless_cache`, `aws_memorydb_cluster` | GB of backups kept on average in a month. For MemoryDB, those past the size of all the account's clusters in the Region, which AWS keeps free. No fallback |
| `global_datastore_gb`, `replicated_gb` | `aws_elasticache_replication_group`, `aws_memorydb_cluster` | GB a month sent to other Regions, by a Global Datastore's primary group and by a multi-Region cluster. No fallback |
| `data_mb` | `aws_elasticache_serverless_cache` | MB the cache holds on average in a month, a whole number, 1,000 to the GB. Without it, the least AWS bills |
| `processing_units` | `aws_elasticache_serverless_cache` | ElastiCache processing units a month. A simple read or write uses one for each KB it moves. No fallback, but for a cache with a minimum |
| `data_written_gb` | `aws_memorydb_cluster` | GB written to the cluster in a month. No fallback |
| `managed_storage_gb` | `aws_opensearch_domain`, `aws_elasticsearch_domain` | GB on average in UltraWarm, cold storage and the managed storage of OpenSearch optimized instances. No fallback |
| `indexing_ocu_hours`, `search_ocu_hours` | `aws_opensearchserverless_collection` | Hours of OpenSearch compute units a month, stated on one of the collections that share an encryption key. Without them, the least AWS bills, on the first collection |
| `indexing_ocu_hours`, `search_ocu_hours` | `aws_opensearchserverless_collection_group` | The same over all the collections of a group. Without them, the least capacity the group states. |
| `storage_gb` | `aws_opensearchserverless_collection` | GB the collection holds on average in a month. No fallback |
| `ocus` | `aws_osis_pipeline` | The compute units the pipeline runs on average in a month. Without it, `min_units`, at `defaulted_attribute` |
| `put_payload_units` | `aws_kinesis_stream` | Payload units written to a provisioned stream in a month, one for each 25 KB of each record. No fallback |
| `written_gb` | `aws_kinesis_stream`, `aws_msk_cluster`, `aws_msk_serverless_cluster`, `aws_rds_cluster_activity_stream` | GB written in a month to an on-demand stream, by a database to its activity stream, to Express brokers or to a serverless cluster. No fallback |
| `read_gb` | `aws_kinesis_stream`, `aws_kinesis_stream_consumer`, `aws_msk_serverless_cluster`, `aws_rds_cluster_activity_stream` | GB read in a month. On a stream, those that consumers without enhanced fan-out read from an on-demand one. No fallback |
| `extended_storage_gb`, `long_term_storage_gb`, `long_term_read_gb` | `aws_kinesis_stream` | GB on average of an on-demand stream's records between one and seven days old, GB on average of records older than seven days, and GB of those read from a provisioned stream in a month. No fallback |
| `shards` | `aws_kinesis_stream_consumer` | The shards of a provisioned stream that is not in the plan. Without it, such a consumer has no figure |
| `ingested_gb`, `vended_logs_gb` | `aws_kinesis_firehose_delivery_stream` | GB the stream takes in during a month, and GB of logs that AWS services send to it themselves. Count a record sent through the API or read from Kinesis Data Streams in steps of 5 KB. No fallback |
| `partitioned_objects`, `jq_hours`, `decompressed_gb` | `aws_kinesis_firehose_delivery_stream` | Objects that dynamic partitioning writes in a month, hours its JQ parser runs, and GB of CloudWatch logs decompressed. No fallback |
| `availability_zones` | `aws_kinesis_firehose_delivery_stream` | The Availability Zones a stream delivers in, when the plan does not tell the subnets of its VPC destination. No fallback |
| `storage_gb` | `aws_msk_cluster`, `aws_msk_serverless_cluster` | GB that Express brokers or a serverless cluster keep on average in a month. No fallback |
| `tiered_storage_gb`, `tiered_read_gb` | `aws_msk_cluster` | GB on average in the low-cost tier, and GB read from it in a month. No fallback |
| `private_connectivity_gb` | `aws_msk_cluster` | GB a month through private connectivity to other VPCs. No fallback |
| `partitions` | `aws_msk_serverless_cluster` | The partitions of all its topics on average in a month. No fallback |
| `storage_gb`, `io_requests`, `backup_storage_gb` | `aws_docdb_cluster`, `aws_neptune_cluster` | GB the cluster holds on average in a month, once whatever the number of instances. The I/O requests of a month, which I/O-Optimized storage does not bill. GB of backups past the size of the cluster. No fallback |
| `dcu_hours`, `ncu_hours` | `aws_docdb_cluster_instance`, `aws_neptune_cluster_instance` | The capacity unit hours a serverless instance uses in a month. No fallback |
| `storage_gb`, `snapshot_gb` | `aws_redshift_cluster`, `aws_redshiftserverless_namespace` | GB in managed storage on average in a month, which a DC2 node includes in its price, and GB of snapshots that are not free. No fallback |
| `concurrency_scaling_seconds`, `spectrum_scanned_tb` | `aws_redshift_cluster` | The seconds that added clusters run in a month past the free hour a day, and TB that queries scan in S3. Priced only when stated |
| `rpu_hours` | `aws_redshiftserverless_workgroup` | The RPU-hours of a month: the workgroup's capacity in RPUs times the hours its queries run. No fallback |
| `storage_gb` | `aws_mq_broker` | GB of messages the broker keeps on average in a month. No fallback |
| `scaled_worker_hours`, `scaled_webserver_hours` | `aws_mwaa_environment` | The hours in a month of the workers and web servers that run past the least the environment states, all added up. No fallback |
| `metadata_database_gb` | `aws_mwaa_environment` | GB the metadata database holds on average in a month. No fallback |
| `uploaded_gb`, `downloaded_gb` | `aws_transfer_server` | GB clients send to and fetch from the server in a month over SFTP, FTPS and FTP. No fallback |
| `as2_messages_received` | `aws_transfer_server` | The AS2 messages the server receives in a month. No fallback |
| `as2_messages_sent` | `aws_transfer_connector` | The messages an AS2 connector sends in a month. No fallback |
| `connector_calls`, `sent_gb`, `retrieved_gb` | `aws_transfer_connector` | The calls to an SFTP connector in a month, each file sent, fetched, moved or deleted and each listing counted as one, and the GB it sends and fetches. No fallback |
| `decrypted_gb` | `aws_transfer_workflow` | GB the workflow decrypts in a month. No fallback |
| `running_hours` | `aws_sagemaker_app`, `aws_sagemaker_mlflow_tracking_server`, `aws_sagemaker_notebook_instance` | The hours of the month it runs, such as `176` for office hours. Every hour of the month unless given |
| `instances` | `aws_sagemaker_endpoint` | The instances each variant of an endpoint that scales runs on average in a month. Without it, the `initial_instance_count` of each variant |
| `data_in_gb`, `data_out_gb` | `aws_sagemaker_endpoint` | GB in the requests to the endpoint and in its answers in a month. No fallback |
| `serverless_seconds`, `provisioned_seconds` | `aws_sagemaker_endpoint` | The seconds each serverless variant computes in a month, past its provisioned concurrency and on it. No fallback |
| `metadata_storage_gb` | `aws_sagemaker_mlflow_tracking_server` | GB of metadata the server holds on average in a month. No fallback |
| `home_storage_gb` | `aws_sagemaker_domain` | GB the home directories of its users hold on average in a month. No fallback |
| `write_request_units`, `read_request_units`, `online_store_gb` | `aws_sagemaker_feature_group` | The request units of a month, a write unit for each KB of a record written and a read unit for each 4 KB read, or each KB of the in-memory store, and the GB the online store holds on average. No fallback |
| `running_hours` | `aws_emr_cluster`, `aws_emr_instance_group`, `aws_emr_instance_fleet` | The hours of the month it runs, such as `120` for a job of each night. Every hour of the month unless given |
| `core_instances` | `aws_emr_cluster` | The instances of the core group on average in a month, a whole number. Without it, the `instance_count` of the group |
| `primary_instance_type`, `core_instance_type` | `aws_emr_cluster` | Where a fleet lists several types, the one it runs, such as `m7i.xlarge`. No fallback |
| `instances` | `aws_emr_instance_group` | The instances of the group on average in a month, a whole number. Without it, its `instance_count` |
| `instance_type` | `aws_emr_instance_fleet` | Where a fleet lists several types, the one it runs, such as `m7i.xlarge`. No fallback |
| `vcpu_hours`, `memory_gb_hours` | `aws_emrserverless_application`, `aws_emrcontainers_virtual_cluster` | The vCPU-hours and GB-hours of memory of the workers or jobs in a month. On EKS, those on EC2 nodes. No fallback |
| `storage_gb_hours` | `aws_emrserverless_application` | GB-hours of storage past the 20 GB each worker has free. Not priced unless stated |
| `fargate_vcpu_hours`, `fargate_memory_gb_hours` | `aws_emrcontainers_virtual_cluster` | The vCPU-hours and GB-hours of memory of the jobs on Fargate in a month. Not priced unless stated |
| `editors`, `viewers` | `aws_grafana_workspace` | The users active in a month: administrators and editors, with service accounts and API keys, and those who only view. One editor unless given. Viewers are not priced unless stated |
| `users` | `aws_grafana_license_association` | The active users of the workspace in a month, each of whom pays for the Enterprise plugins. No fallback |
| `samples_ingested`, `query_samples` | `aws_prometheus_workspace` | The metric samples taken in and those that queries, dashboards and rules read in a month. No fallback |
| `storage_gb` | `aws_prometheus_workspace` | GB of samples and metadata held on average in a month. No fallback |
| `samples_collected` | `aws_prometheus_scraper` | The metric samples the scraper collects in a month. No fallback |
| `sent_gb` | `aws_dx_private_virtual_interface`, `aws_dx_transit_virtual_interface`, `aws_dx_public_virtual_interface` | GB AWS sends to the Direct Connect location in a month. What comes in is free. No fallback |
| `location_code` | `aws_dx_private_virtual_interface`, `aws_dx_transit_virtual_interface`, `aws_dx_public_virtual_interface` | The code of the location, such as `EqFA5`, when the plan does not hold the connection. Read from the connection |
| `active_instance_hours` | `aws_apprunner_service` | The hours in a month that instances handle requests, all added up. No fallback |
| `added_instance_hours` | `aws_apprunner_service` | The hours in a month of the instances past `min_size`, all added up. Not priced unless stated |
| `build_minutes` | `aws_apprunner_service` | The minutes App Runner builds the service from source code in a month. No fallback |
| `runs` | `aws_synthetics_canary` | The runs of the canary in a month. Those its `rate` gives, when the plan starts it |
| `management_events`, `network_logs_gb` | `aws_guardduty_detector`, `aws_guardduty_organization_configuration` | The CloudTrail management events of a month, and GB of VPC flow logs and DNS query logs. GuardDuty reads the logs itself, also where the account keeps none. No fallback |
| `s3_data_events`, `kubernetes_audit_events`, `malware_scanned_gb`, `lambda_network_logs_gb` | `aws_guardduty_detector`, `aws_guardduty_detector_feature`, `aws_guardduty_member_detector_feature`, `aws_guardduty_organization_configuration_feature` | The CloudTrail data events of S3, the audit log events of EKS, GB of volumes scanned after a finding, and GB of network logs of Lambda functions in a month. No fallback |
| `database_vcpus`, `database_acus` | `aws_guardduty_detector`, `aws_guardduty_detector_feature`, `aws_guardduty_member_detector_feature`, `aws_guardduty_organization_configuration_feature` | The vCPUs of the RDS and Aurora instances watched on average in a month, and the capacity units of Aurora Serverless. No fallback. `database_acus` is priced only when stated |
| `eks_vcpus`, `fargate_vcpus`, `ec2_vcpus`, `ai_events_gb` | `aws_guardduty_detector_feature`, `aws_guardduty_member_detector_feature`, `aws_guardduty_organization_configuration_feature` | The vCPUs that run the agent of Runtime Monitoring on average in a month, on EKS nodes, on Fargate tasks of ECS and on EC2 instances, and GB of CloudTrail data events of Bedrock and SageMaker. No fallback |
| `scanned_gb`, `scanned_objects` | `aws_guardduty_malware_protection_plan` | GB and number of the new objects scanned in a month. No fallback |
| `security_checks`, `findings`, `rule_evaluations` | `aws_securityhub_account`, `aws_securityhub_organization_configuration` | The checks of a month, one for each resource a control looks at, the findings of other products taken in, and the times automation rules look at a finding. No fallback. `rule_evaluations` is priced only when stated |
| `ec2_instances`, `container_images`, `functions`, `iam_users`, `iam_roles` | `aws_securityhub_account_v2` | The resources of the account on average in a month. No fallback |
| `code_scanned_functions`, `threat_events`, `threat_logs_gb`, `runtime_vcpus` | `aws_securityhub_account_v2` | The additions to the plan: functions whose code is scanned, CloudTrail events and GB of logs read for threats in a month, and vCPUs watched. Not priced unless stated |
| `ec2_instances`, `agentless_ec2_instances`, `functions` | `aws_inspector2_enabler`, `aws_inspector2_organization_configuration` | The instances with the agent and without it, and the Lambda functions, on average in a month. No fallback. `agentless_ec2_instances` is priced only when stated |
| `images_pushed`, `images_scanned_again` | `aws_inspector2_enabler`, `aws_inspector2_organization_configuration` | The images pushed to ECR in a month, and the times an image is scanned again. No fallback |
| `dependency_scans`, `code_scans`, `template_scans` | `aws_inspector2_enabler`, `aws_inspector2_organization_configuration` | The scans of repositories in a month, by kind: dependencies, own code and infrastructure code. No fallback |
| `buckets`, `objects` | `aws_macie2_account`, `aws_macie2_member`, `aws_macie2_organization_configuration` | The S3 buckets and the objects in them on average in a month. No fallback |
| `scanned_gb` | `aws_macie2_account`, `aws_macie2_member`, `aws_macie2_organization_configuration`, `aws_macie2_classification_job` | GB read in a month, by Macie itself or by the job, once unpacked. No fallback |
| `ingested_gb` | `aws_detective_graph`, `aws_detective_member`, `aws_detective_organization_configuration` | GB of logs and findings Detective takes in in a month. No fallback |
| `ingested_gb` | `aws_securitylake_aws_log_source` | GB of the source taken in in a month, over all the accounts and Regions it names. No fallback |
| `payer_subscriptions` | `aws_shield_subscription` | The subscriptions the payer account has besides this one. With one, the fee is paid already. None unless given |
| `data_out_gb` | `aws_shield_protection` | GB the protected resource sends to the internet in a month. No fallback |
| `shield_advanced` | `aws_fms_policy` | `yes` when the organization subscribes to Shield Advanced, which includes its web ACL policies, and `no` when it does not. Without it, an `aws_shield_subscription` in the plan answers |
| `shield_protected` | `aws_wafv2_web_acl`, `aws_wafv2_web_acl_rule`, `aws_wafv2_web_acl_rule_group_association`, `aws_wafv2_rule_group` | `yes` when Shield Advanced protects each resource that the web ACL is associated with, and `no` when it does not. Without it, the `aws_shield_protection` resources in the plan answer |
| `resource_assessments` | `aws_auditmanager_assessment` | The pieces of evidence collected in a month, one for each resource and control each time it looks. No fallback |
| `evaluations` | `aws_config_organization_managed_rule`, `aws_config_organization_custom_rule`, `aws_config_organization_custom_policy_rule`, `aws_config_organization_conformance_pack` | The checks of a month over all the accounts, one for each resource a rule checks. No fallback |
| `operations`, `realtime_updates`, `connection_minutes` | `aws_appsync_graphql_api` | The queries and mutations of a month, the messages sent to subscribers, each step of 5 KB counted as one, and the minutes clients are connected. No fallback |
| `operations`, `connection_minutes` | `aws_appsync_api` | The messages published and sent, the handlers called, and the connections, subscriptions and pings of a month, and the minutes clients are connected. No fallback |
| `configuration_requests`, `configurations_received`, `experiment_hours` | `aws_appconfig_environment` | The calls that ask for a configuration in a month, the configurations delivered, one for each new version and host, and the hours experiments run. No fallback |
| `storage_gb`, `requests` | `aws_codeartifact_domain` | GB of packages held on average in a month, and the requests, each file of a package counted as one. No fallback |
| `active_users` | `aws_codecommit_repository` | The people and roles who use any repository of the account in a month, the five free ones included. State them on one repository. No fallback |
| `build_minutes`, `storage_gb`, `served_gb` | `aws_amplify_app` | The minutes of the builds of all the branches in a month, GB of the app held, and GB sent to its visitors. No fallback |
| `ssr_requests`, `ssr_gb_hours` | `aws_amplify_app` | The requests the server of the app answers in a month, and its memory in GB times the hours it works. No fallback |
| `machines` | `aws_codebuild_fleet` | The machines of the fleet on average in a month, when it scales. `base_capacity` |
| `machine` | `aws_codebuild_fleet` | The machine CodeBuild picks for the attributes, as the price list writes it, such as `36cpu.72gib` or `72cpu.144gib.NVME`. The machine with exactly the vCPUs and memory the plan asks for |
| `used_instances` | `aws_ec2_capacity_reservation` | The instances that run in the reservation on average in a month, a whole number. They are billed on their own resources, and the reservation for the rest. 0, at `defaulted_attribute` |
| `instance_type` | `aws_ec2_fleet`, `aws_spot_fleet_request`, `aws_batch_compute_environment`, `aws_elastic_beanstalk_environment`, `aws_lambda_capacity_provider`, `aws_imagebuilder_image`, `aws_imagebuilder_image_pipeline` | The type to price, such as `m7g.large`, where the plan lists several or none. No fallback |
| `instances`, `spot_instances` | `aws_ec2_fleet`, `aws_spot_fleet_request` | The On-Demand and the Spot instances of the fleet on average in a month, where the plan states its capacity in vCPUs or memory, its types have different weights, or the fleet does not run at its target. The instances the target capacity asks for |
| `instances` | `aws_elastic_beanstalk_environment` | The instances of the environment on average in a month. Its `MinSize`, or 1, at `defaulted_attribute` |
| `fargate_job_hours` | `aws_batch_job_definition` | The hours that all jobs of the definition run on Fargate in a month, each job of an array and each retry too. Leave them out of the compute environment's `vcpu_hours` and `memory_gb_hours`. No fallback |
| `fargate_spot_job_hours` | `aws_batch_job_definition` | The same hours on Fargate Spot. Not priced unless stated |
| `instance_hours`, `vcpu_hours`, `memory_gb_hours` | `aws_batch_compute_environment` | The hours all the instances of the environment run in a month, or for Fargate the vCPUs and the GB of memory of the jobs times the hours they run, but for jobs whose definition states its hours. No fallback |
| `tasks`, `load_balancers` | `aws_ecs_express_gateway_service` | The tasks of the service on average in a month, and the load balancers to price on it. State 1 on one service of those that share a load balancer. For `tasks`, the least its scaling keeps, at `defaulted_attribute`. For `load_balancers`, none |
| `instance_hours` | `aws_lambda_capacity_provider` | The hours all the instances of the provider run in a month. No fallback |
| `architecture` | `aws_lambdamicrovms_microvm` | `arm64` or `x86_64`, where the plan does not hold the image the machine runs. No fallback |
| `vcpu_hours`, `memory_gb_hours` | `aws_lambdamicrovms_microvm`, `aws_lambdaweb_function` | The vCPUs and the GB of memory times the hours they are billed in a month. No fallback |
| `snapshot_written_gb`, `snapshot_read_gb`, `snapshot_storage_gb` | `aws_lambdamicrovms_microvm`, `aws_lambdamicrovms_image` | GB written to and read from snapshots in a month, and GB they hold on average. An image has no `snapshot_read_gb`. No fallback |
| `requests` | `aws_lambdaweb_function` | The requests of a month. No fallback |
| `storage_gb` | `aws_ami_copy`, `aws_ami_from_instance`, `aws_ebs_snapshot_import`, `aws_imagebuilder_image`, `aws_imagebuilder_image_pipeline` | GB the snapshots of the images are billed for on average in a month: the blocks of their volumes that hold data. No fallback |
| `archive_retrieval_gb` | `aws_ebs_snapshot_import` | GB a month restored from the archive tier. No fallback |
| `copied_gb`, `io_requests_millions` | `aws_ebs_volume_copy` | GB of the source that hold data when the copy is made, billed once, and the millions of I/O requests of a `standard` volume in a month. No fallback |
| `build_hours` | `aws_imagebuilder_image`, `aws_imagebuilder_image_pipeline` | The hours that instances build and test images in a month, all added up. No fallback |
| `analyses` | `aws_ec2_network_insights_analysis` | The analyses Terraform starts in a month, one each time it makes the resource. 1, at `defaulted_attribute` |
| `interfaces_analyzed` | `aws_ec2_network_insights_access_scope` | The network interfaces all the analyses of the scope look at in a month. No fallback |
| `alarm_metrics` | `aws_autoscaling_policy`, `aws_appautoscaling_policy` | The metrics that the alarms AWS made for the policy read, an alarm of one metric counting once. The CloudWatch console lists them under names that start with `TargetTracking`. Two for a policy that reads one metric and scales an Auto Scaling group or an ECS service both ways, and none for any other |
| `active_ip_addresses` | `aws_vpc_ipam` | The addresses, or prefixes, of network interfaces that a resource uses, on average in a month, in every account and Region that IPAM watches. No fallback |
| `data_processed_gb` | `aws_vpclattice_service`, `aws_networkmanager_vpc_attachment`, `aws_networkmanager_site_to_site_vpn_attachment` | The GB a month that pass through the service, or that the VPC or the VPN connection sends into the core network. No fallback |
| `billed_requests`, `billed_connections` | `aws_vpclattice_service` | The requests of a month past the first 300,000 of each hour, and for a listener with TLS passthrough the connections past them. Priced only when stated |
| `sessions`, `command_invocations` | `aws_ssm_activation` | The sessions of Session Manager and the invocations of Run Command a month on the servers registered with the activation. One command on ten servers is ten. No fallback |
| `matched_events` | `aws_cloudwatch_contributor_insight_rule` | The log events that match the rule in a month. No fallback |
| `kpus`, `snapshot_gb` | `aws_kinesisanalyticsv2_application` | The KPUs that do the work of the application, on average in a month and without the one for its orchestration, and the GB of its snapshots. Those of the parallelism of an Apache Flink application unless given. No fallback for a notebook, for SQL and for snapshots |
| `domain_names` | `aws_route53_resolver_firewall_domain_list` | The domain names the list holds on average in a month. The names the plan lists |
| `queries` | `aws_route53_resolver_firewall_rule_group_association` | The DNS queries of the VPC that the firewall inspects in a month. When the VPC has several associations, state them on one. No fallback |
| `handler_operations` | `aws_cloudformation_stack`, `aws_cloudformation_stack_set` | The operations of hooks and of resource types from outside AWS in a month, past the 1,000 a month that each account has free. Not priced unless stated |
| `api_requests` | `aws_ssm_parameter` | The calls in a month that read or change an advanced parameter. Priced only when stated |
| `metrics` | `aws_cloudwatch_log_metric_filter` | The custom metrics the filter makes, one for each combination of the values of its dimensions. 1 when not stated |
| `metric_updates` | `aws_cloudwatch_metric_stream` | The metric updates of a month. No fallback |
| `log_gb` | `aws_flow_log` | GB the flow log delivers in a month, before compression. No fallback |
| `log_gb` | `aws_cloudwatch_log_delivery` | GB delivered in a month, before compression. For the logs of CloudFront and AWS WAF, only what passes the size for each request that the service's own price includes. No fallback. |
| `cross_zone_gb`, `sent_gb`, `received_gb` | `aws_vpc_peering_connection` | GB that crosses zones in a month within the Region, both ways together, and for a VPC in another Region GB sent there and GB received from it. `received_gb` is priced only when stated, the others have no fallback |
| `events` | `aws_cloudwatch_event_bus` | The events of a month, each 64 KB of an event counted as one. No fallback |
| `archived_gb`, `stored_gb` | `aws_cloudwatch_event_archive` | GB of events archived in a month, and GB kept on average. No fallback |
| `invocations` | `aws_cloudwatch_event_api_destination`, `aws_scheduler_schedule` | The events sent to the destination in a month, each 64 KB counted as one, and the times a schedule runs. A schedule is taken to run once a minute, the most it can; a destination has no fallback |
| `requests` | `aws_pipes_pipe` | The requests of a month that pass the filter, each 64 KB of a request counted as one. No fallback |
| `registered_resources`, `discovery_requests` | `aws_service_discovery_service` | The resources registered on average in a month, those the plan holds left out, and the calls that look them up. `discovery_requests` is priced only when stated, `registered_resources` has no fallback |
| `queries` | `aws_service_discovery_public_dns_namespace`, `aws_route53_resolver_endpoint` | DNS queries in a month. No fallback |
| `data_events`, `network_events`, `insights_events`, `insights_data_events`, `extra_management_events` | `aws_cloudtrail` | The events of a month of each kind, and the management events that another trail records already. `insights_data_events` is priced only when stated, the others have no fallback |
| `configuration_items`, `daily_configuration_items` | `aws_config_configuration_recorder` | The items of a month for the types recorded as they change, and for those recorded once a day. No fallback |
| `evaluations` | `aws_config_config_rule`, `aws_config_conformance_pack` | The checks of a month, one for each resource a rule checks. No fallback |
| `action_minutes` | `aws_codepipeline` | The minutes the actions of a V2 pipeline run in a month. No fallback |
| `build_minutes` | `aws_codebuild_project` | The minutes the builds run in a month, each build rounded up to a whole minute. No fallback |
| `monthly_active_users`, `federated_users` | `aws_cognito_user_pool` | The users of a month, and those who sign in through SAML or OIDC, who are not among the first. `federated_users` is priced only when stated, `monthly_active_users` has no fallback |
| `run_minutes`, `dpus`, `shell_dpu_hours` | `aws_glue_job` | The whole minutes the runs last in a month. The DPUs of a run, when the plan does not say or the job scales. The DPU-hours of a Python shell job. `dpus` comes from the workers of the plan when it is not stated, the others have no fallback |
| `dpu_hours` | `aws_glue_crawler` | The DPU-hours of the runs of a month. No fallback |
| `scanned_tb` | `aws_athena_workgroup` | TB the queries scan in a month. No fallback |
| `certificates` | `aws_acmpca_certificate_authority` | The certificates the authority issues in a month. No fallback |
| `event_poller_units` | `aws_lambda_event_source_mapping` | The event poller units the mapping has on average, one poller each for a queue and ten for Kafka. The minimum of the plan when not stated |
| `custom_resources` | `aws_eks_capability` | The custom resources the capability manages on average. Priced only when stated |
| `emails`, `attachment_gb` | `aws_sesv2_email_identity`, `aws_ses_domain_identity`, `aws_ses_email_identity` | The emails sent in a month, counted once for each recipient, and GB of attachments. `attachment_gb` is priced only when stated, `emails` has no fallback |
| `emails` | `aws_sesv2_dedicated_ip_pool`, `aws_sesv2_account_vdm_attributes`, `aws_sesv2_tenant`, `aws_sesv2_multi_region_endpoint` | The emails of a month that go through it, counted once for each recipient. The identity they come from states them too. No fallback |
| `emails_received`, `mail_chunks` | `aws_ses_receipt_rule` | The emails received in a month, and the full chunks of 256 KB in them. `mail_chunks` is priced only when stated, `emails_received` has no fallback |
| `images_scanned`, `image_rescans` | `aws_ecr_registry_scanning_configuration` | The images scanned for the first time in a month, and the scans of images scanned before. `image_rescans` is priced only when stated, `images_scanned` has no fallback |
| `replicated_gb`, `replicated_to` | `aws_ecr_replication_configuration`, `aws_s3_bucket_replication_configuration` | GB copied in a month, to each destination for images, and for a bucket the Region of the other one. `replicated_to` is the Region of the bucket when not stated, `replicated_gb` has no fallback |
| `storage_gb` | `aws_ecrpublic_repository`, `aws_s3_directory_bucket` | GB kept on average in a month. No fallback |
| `objects_listed` | `aws_s3_bucket_inventory` | The objects all the lists of a month name. No fallback |
| `objects_monitored` | `aws_s3_bucket_analytics_configuration`, `aws_s3control_storage_lens_configuration` | The objects watched over the month. No fallback |
| `pod_vcpus`            | `google_container_cluster` | The vCPUs an Autopilot cluster's general-purpose pods request, on average over the month. No fallback |
| `metrics` | `aws_s3_bucket_metric` | The request metrics the filter sends. 16 when not stated |
| `updates`, `objects` | `aws_s3_bucket_metadata_configuration` | The changes written to the metadata tables in a month, and the objects of the live inventory table. `objects` is priced only when stated and above a billion, `updates` has no fallback |
| `accelerated_in_gb`, `accelerated_in_elsewhere_gb`, `accelerated_out_gb` | `aws_s3_bucket_accelerate_configuration` | GB uploaded in a month through edge locations in the United States, Europe and Japan, GB uploaded through others, and GB downloaded. `accelerated_in_elsewhere_gb` is priced only when stated, the others have no fallback |
| `write_requests`, `read_requests`, `upload_gb`, `retrieval_gb` | `aws_s3_directory_bucket` | The requests of a month that write, copy or list, all others, and GB they write and read. Priced only when stated |
| `data_access_requests` | `aws_s3control_access_grants_instance` | The requests for credentials in a month. No fallback |
| `vcpus` | `aws_db_proxy_target` | The vCPUs of the instances behind the proxy, all added up. Read from the plan when it holds the database, and needed when it does not |
| `acu_hours` | `aws_db_proxy_target` | Aurora capacity unit-hours that the Serverless v2 instances behind the proxy use in a month. 8 for each hour when not stated, the least AWS bills |
| `data_processed_gb`, `availability_zones` | `aws_db_proxy_endpoint` | GB the endpoint processes in a month, and its zones when the plan does not tell its subnets. No fallback |
| `storage_gb` | `aws_db_snapshot`, `aws_db_snapshot_copy`, `aws_db_cluster_snapshot`, `aws_rds_cluster_snapshot_copy`, `aws_db_instance_automated_backups_replication`, `aws_docdb_cluster_snapshot`, `aws_neptune_cluster_snapshot`, `aws_memorydb_snapshot`, `aws_redshift_cluster_snapshot`, `aws_redshiftserverless_snapshot` | GB of the snapshot or the copy that are billed on average in a month. Leave out what the database already states as `backup_storage_gb` or `snapshot_gb`. No fallback |
| `copied_gb`, `storage_gb` | `aws_redshift_snapshot_copy` | GB copied to the other Region in a month, and GB of manual snapshots kept there. `storage_gb` is priced only when stated, `copied_gb` has no fallback |
| `exported_gb` | `aws_rds_export_task` | GB of the snapshot. AWS bills the whole of it when the task exports a part. No fallback |
| `replicated_gb` | `aws_msk_replicator` | GB the replicator copies in a month, metadata included. No fallback |
| `dpus`, `storage_gb`, `recovery_storage_gb` | `aws_dsql_cluster` | DPUs used in a month, which CloudWatch states as `TotalDPU`, and GB of data and of point-in-time recovery kept on average. No fallback. |
| `workers` | `aws_mskconnect_connector` | The workers a connector with autoscaling runs on average in a month. Without it, `min_worker_count`, at `defaulted_attribute` |
| `storage_gb` | `aws_efs_file_system` | GB in Standard or One Zone storage on average in a month. No fallback for the storage. Without it, provisioned throughput is priced whole, at `defaulted_attribute` |
| `infrequent_access_gb`, `archive_gb` | `aws_efs_file_system` | GB in each class on average in a month, a file under 128 KB counted as one of 128 KB. No fallback |
| `read_gb`, `written_gb` | `aws_efs_file_system` | GB read and written in a month with elastic throughput. No fallback |
| `infrequent_access_read_gb`, `infrequent_access_moved_gb`, `archive_read_gb`, `archive_moved_gb` | `aws_efs_file_system` | GB read from each class and moved to it in a month. Not priced unless stated |
| `backup_gb` | `aws_efs_file_system` | GB of its backups that AWS Backup keeps on average in a month. No fallback for a file system with a backup policy, and not priced on another unless stated. |
| `backup_storage_gb` | `aws_fsx_windows_file_system`, `aws_fsx_ontap_file_system`, `aws_fsx_openzfs_file_system`, `aws_fsx_lustre_file_system` | GB of backups kept on average in a month. No fallback |
| `storage_gb` | `aws_fsx_backup` | GB the backup holds on average in a month: what changed since the backup before it. Leave it out of the file system's `backup_storage_gb`. No fallback |
| `storage_gb`, `replicated_gb` | `aws_efs_replication_configuration` | GB a replica holds on average in a month, when the replication creates it, and GB the replication sends in a month. No fallback |
| `capacity_pool_gb`, `capacity_pool_reads`, `capacity_pool_writes` | `aws_fsx_ontap_file_system` | GB in the capacity pool on average, and its reads and writes in a month. No fallback for the storage, and requests are not priced unless stated |
| `frequent_access_gb`, `infrequent_access_gb`, `archive_instant_access_gb` | `aws_fsx_openzfs_file_system`, `aws_fsx_lustre_file_system` | GB in each tier of Intelligent-Tiering on average in a month, whole numbers. No fallback |
| `read_requests`, `write_requests` | `aws_fsx_openzfs_file_system`, `aws_fsx_lustre_file_system` | Reads of Intelligent-Tiering storage and writes to it in a month. No fallback |
| `requests` | `aws_api_gateway_rest_api`, `aws_apigatewayv2_api` | Calls to a REST or an HTTP API a month. An HTTP API counts each 512 KB of a call as one. No fallback |
| `load_balancers` | `aws_lb_trust_store` | The load balancers whose listeners use the trust store. Without it, the listeners of the plan are counted. |
| `messages`, `connection_minutes` | `aws_apigatewayv2_api` | Messages a WebSocket API sends and receives in a month, each 32 KB counted as one, and the minutes clients are connected to it, added up over all of them. No fallback |
| `data_processed_gb` | `aws_vpn_connection`, `aws_vpn_concentrator` | GB a month sent to the transit gateway. No fallback |
| `connection_hours` | `aws_ec2_client_vpn_endpoint` | The hours clients are connected in a month, added over all of them: 20 people for 88 hours each are `1760`. No fallback |
| `ebs_backup_gb`, `efs_backup_gb`, `efs_cold_backup_gb`, `s3_backup_gb`, `dynamodb_backup_gb`, `dynamodb_cold_backup_gb` | `aws_backup_vault`, `aws_backup_logically_air_gapped_vault` | GB of backups the vault keeps on average in a month, by the service they are of and in warm or cold storage. No fallback: with none of them the vault is named as not priced. State the backups of an EFS file system on it or on the vault, not on both |
| `rds_backup_gb`, `aurora_backup_gb` | `aws_backup_logically_air_gapped_vault` | The same for RDS instances and Aurora clusters |
| `evaluations` | `aws_backup_framework` | The times a month a resource is evaluated against a control. No fallback |
| `tested_backups` | `aws_backup_restore_testing_plan` | The backups restored a month to test them. No fallback |
| `state_transitions` | `aws_sfn_state_machine` | State transitions a month of a standard workflow, over all of its runs. No fallback |
| `requests`, `average_duration_ms`, `memory_mb` | `aws_sfn_state_machine` | Runs a month of an express workflow, how long one is billed for on average, in milliseconds, and the memory it is billed for, in MB. No fallback for the first two. Without `memory_mb` a run is priced at 64 MB, the least AWS bills |
| `data_processed_gb`, `threat_protection_gb` | `aws_networkfirewall_firewall` | GB a month the firewall processes over all of its endpoints, and the part of it that active threat defense inspects. No fallback for the first, and the second is not priced unless stated |
| `requests`, `capacity_units` | `aws_wafv2_web_acl` | Requests a month the web ACL inspects, and the WCUs it uses, which AWS shows on it. No fallback for the requests. Without `capacity_units` they are priced at 1,500 WCUs, the most the base price covers |
| `bot_control_requests`, `targeted_bot_control_requests`, `fraud_control_requests`, `ddos_protection_requests`, `captcha_attempts`, `challenges` | `aws_wafv2_web_acl` | Requests a month that each paid rule group inspects, CAPTCHA puzzles completed and challenge pages served. No fallback for a rule group the web ACL has, and the rest is not priced unless stated |
| `web_acls` | `aws_wafv2_rule_group` | The web ACLs that have the rule group, when the plan does not hold them. No fallback |
| `requests` | `aws_kms_key`, `aws_kms_external_key`, `aws_kms_replica_key`, `aws_kms_replica_external_key`, `aws_secretsmanager_secret`, `aws_sqs_queue`, `aws_sns_topic` | Requests a month to the key, secret or queue, or messages published to the topic. SQS and a standard SNS topic count each 64 KB of a message as one. No fallback |
| `key_rotations` | `aws_kms_key`, `aws_kms_replica_key` | How many times the key has rotated so far, `0` for a new one. AWS charges for the first two alone. No fallback |
| `storage_gb` | `aws_ecr_repository` | GB of images the repository keeps on average in a month. No fallback |
| `archive_storage_gb`, `archive_retrieval_gb` | `aws_ecr_repository` | GB of images kept in the archive storage class, and GB a month restored from it. Not priced unless stated |
| `fair_requests` | `aws_sqs_queue` | Those of a standard queue's requests that carry a message group id. Not priced unless stated |
| `http_deliveries`, `email_deliveries`, `firehose_deliveries` | `aws_sns_topic` | Messages a standard topic delivers each way in a month. Not priced unless stated |
| `scanned_gb`, `audit_report_gb` | `aws_sns_topic_data_protection_policy` | GB of messages the policy scans in a month, each counted as at least 1 KB, and GB of audit reports it writes. No fallback. |
| `published_gb`, `subscription_messages`, `delivered_gb` | `aws_sns_topic` | GB a month published to a FIFO topic, and the messages and GB it delivers. No fallback |
| `archived_gb`, `archive_processed_gb` | `aws_sns_topic` | GB a FIFO topic's archive keeps on average, and GB a month written to it. No fallback |
| `queries` | `aws_route53_zone` | DNS queries a month to a public zone, without those to alias records of AWS resources, which cost nothing. No fallback |
| `latency_queries`, `geo_queries` | `aws_route53_zone` | Queries a month to records routed by latency and by geolocation. Not priced unless stated |
| `endpoint` | `aws_route53_health_check` | Whether what is checked runs on AWS: `aws`, the fallback, or `other` |
| `accelerated_gb` | `aws_globalaccelerator_accelerator`, `aws_globalaccelerator_custom_routing_accelerator`, `aws_vpn_connection` | GB a month through the accelerator, or an accelerated connection, in the direction that carries more. No fallback |
| `endpoint_location`, `client_location` | The same | Where the endpoints run and where most clients are, or the two ends of an accelerated connection, AWS's first: `NA`, `EU`, `AP` for the rest of Asia Pacific, `AU`, `IN`, `KR`, `ME`, `SA` or `ZA`. The endpoints' fallback is the place of the resource's Region, and the clients' is the endpoints'. |
| `viewer_location` | `aws_cloudfront_distribution` | Where most viewers are: `US`, the fallback, `CA`, `EU`, `JP`, `AU`, `AP` for the rest of Asia Pacific, `IN`, `SA`, `ME` or `ZA` |
| `internet_egress_gb`, `https_requests` | `aws_cloudfront_distribution` | GB a month sent to viewers, and HTTPS requests from them. AWS gives each account 1 TB and 10 million requests a month free, and the estimate takes nothing off for them. No fallback |
| `invocations`, `key_value_reads` | `aws_cloudfront_function` | The times the function runs, and its reads from its key value store, in a month. No fallback |
| `http_requests`, `origin_upload_gb`, `invalidation_paths` | `aws_cloudfront_distribution` | HTTP requests, GB sent to the origins and paths invalidated in a month. Not priced unless stated |
| `metrics_analyzed` | `aws_cloudwatch_metric_alarm` | The metrics a Metrics Insights query alarm reads, on average in a month. No fallback |
| `ingested_gb` | `aws_cloudwatch_log_group` | GB of log data your own systems send to the group in a month, before compression. No fallback |
| `stored_gb` | `aws_cloudwatch_log_group` | GB of log data the group keeps on average in a month, as CloudWatch compresses it. No fallback |
| `storage_gb`           | `aws_rds_cluster` | GB a month an Aurora cluster stores, which Aurora bills by use. No fallback |
| `acu_hours`            | `aws_rds_cluster_instance` | Aurora capacity unit-hours a Serverless v2 instance uses in a month. No fallback |
| `transactions`         | `azurerm_managed_disk` | Billable transactions a month of a Standard SSD or HDD disk, such as `2000000`. No fallback |
| `os_disk_transactions` | `azurerm_linux_virtual_machine`, `azurerm_windows_virtual_machine`, `azurerm_virtual_machine` | Billable transactions a month of a Standard SSD or HDD OS disk. No fallback |
| `data_processed_gb`    | `azurerm_lb`, `azurerm_nat_gateway`, `azurerm_firewall`, `azurerm_kubernetes_cluster`, `azurerm_kubernetes_automatic_cluster` | GB a month the load balancer, gateway or firewall processes, or the load balancer or NAT gateway of the cluster. No fallback |
| `data_in_gb`, `data_out_gb` | `azurerm_private_endpoint` | GB a month read from the service through the endpoint, and GB written to it. No fallback |
| `capacity_units`       | `azurerm_application_gateway` | The capacity units the gateway uses in an average hour, a whole number. The units it reserves unless given; a gateway that reserves none has no fallback |
| `nodes`                | `azurerm_kubernetes_cluster`, `azurerm_kubernetes_cluster_node_pool` | The nodes a pool that scales runs on average in a month. `min_count` unless given; a pool whose `min_count` is 0 has no fallback |
| `egress_public_ips`    | `azurerm_kubernetes_cluster` | The public IPs AKS creates for the cluster's egress. The plan's `managed_outbound_ip_count`, else 1, unless given |
| `load_balancer_rules`  | `azurerm_kubernetes_cluster` | The rules of the cluster's load balancer: the outbound rule of its egress and those of its Kubernetes services of type LoadBalancer together. The first five are in the estimate without it. No fallback. |
| `transactions`, `scanned_gb` | `azurerm_security_center_storage_defender` | The transactions of the storage account a month, of which those past 73 million are charged, and the GB that malware scanning reads. No fallback |
| `backup_storage_gb`    | `azurerm_postgresql_flexible_server`, `azurerm_mysql_flexible_server`, `azurerm_mssql_database` | GB a month of backups past the free amount, for a SQL database its maximum data size. No fallback |
| `io_requests`          | `azurerm_mysql_flexible_server` | IO requests a month of a server with autoscale IOPS. No fallback |
| `instances`            | `azurerm_linux_virtual_machine_scale_set`, `azurerm_windows_virtual_machine_scale_set`, `azurerm_orchestrated_virtual_machine_scale_set`, `azurerm_service_plan` | The VMs an autoscaled scale set, or the instances an App Service plan that scales, runs on average in a month. The minimum of the autoscale setting's first profile unless given, and for an Elastic Premium plan the instances its function apps keep ready where those are more |
| `executions`, `execution_gb_seconds` | `azurerm_service_plan` | Executions a month of the functions on a Consumption or Flex Consumption plan, and their memory by the second they run. No fallback |
| `active_replica_seconds` | `azurerm_container_app`, `azurerm_container_app_job` | The seconds a month the replicas are active, added up over all of them. An app's minimum replicas are priced at the idle rate for the rest of the month. No fallback |
| `extra_instance_hours` | `azurerm_container_app_environment` | The hours a month of the instances beyond the minimum of its one dedicated profile, added up over them. No fallback |
| `requests` | `azurerm_container_app` | The requests a month from outside the environment. No fallback |
| `run_seconds`          | `azurerm_container_group` | The seconds a month a group runs whose `restart_policy` is `OnFailure` or `Never`. No fallback. |
| `samples_ingested`, `samples_processed`, `query_samples` | `azurerm_monitor_workspace` | The metric samples a month the workspace takes in, those Azure counts as processed, and those that queries, dashboards and Prometheus rules read. No fallback. |
| `queries`              | `Microsoft.Network/dnsResolverPolicies` | The DNS queries a month from the networks linked to the policy, once it has a rule. No fallback. |
| `domain_count`         | `Microsoft.Network/dnsResolverDomainLists` | The domains of a list whose body does not tell them, as one filled from a file. No fallback. |
| `queries`              | `azurerm_traffic_manager_profile` | The DNS queries a month the profile answers. No fallback. |
| `api_requests` | `azurerm_api_management` | The API requests a month in every region, on the Consumption tier and on Basic v2 and Standard v2, which include 10 and 50 million. No fallback |
| `autoscale_ru_per_second` | The `azurerm_cosmosdb_` types with `autoscale_settings` | The highest RU/s of each hour, on average over the hours of the month. No fallback. A tenth of the maximum is priced without it |
| `request_units` | `azurerm_cosmosdb_account` | The request units a serverless account uses in a month. No fallback |
| `built_in_actions`, `standard_connector_actions`, `enterprise_connector_actions`, `retained_gb` | `azurerm_logic_app_workflow` | The triggers and actions the workflow runs in a month, by kind, each pass of a loop counted, and the GB its run history holds on average. No fallback |
| `standard_connector_calls`, `enterprise_connector_calls` | `azurerm_logic_app_standard` | The calls the app makes to managed connectors in a month. No fallback |
| `operations`, `brokered_connections` | `azurerm_servicebus_namespace` | The operations of the namespace in a month, and the AMQP connections open to a Standard namespace on average. No fallback |
| `ingress_events` | `azurerm_eventhub_namespace` | The events sent to a Basic or Standard namespace in a month, one for each 64 KB of an event. No fallback |
| `throughput_units` | `azurerm_eventhub_namespace` with `auto_inflate_enabled` | The throughput units it holds on average. The units it starts with |
| `extended_retention_gb` | `azurerm_eventhub_namespace` on the Premium tier, `azurerm_eventhub_cluster` | The GB kept past the storage the units include, on average over the month. No fallback |
| `p2s_connections` | `azurerm_virtual_network_gateway` with `vpn_client_configuration` | The point-to-site connections open on average over the month, the 128 the gateway includes counted, a whole number. No fallback. |
| `routing_units`        | `azurerm_virtual_hub` | The routing infrastructure units the hub runs on average, a whole number, the two it starts with counted. The fewest it keeps, when it is not stated. |
| `processed_gb`         | `azurerm_virtual_hub` | The GB a month its router passes from one virtual network to another. No fallback. |
| `received_gb`, `sent_gb` | `azurerm_virtual_network_peering`, `azurerm_virtual_hub_connection` | The GB a month the network receives and sends through the peering or the connection. No fallback. |
| `outbound_gb`          | `azurerm_express_route_circuit` | The GB a month a circuit with the metered plan takes out of Azure. No fallback. |
| `internet_egress_gb`   | `azurerm_bastion_host` | The GB a month the host sends to those who connect through it. No fallback. |
| `protected_ips`        | `azurerm_network_ddos_protection_plan` | The public addresses the plan protects in every subscription that uses it, on average over the month, a whole number. No fallback. |
| `bandwidth_overage_gb` | `azurerm_static_web_app` | The GB a month the app sends past the 100 GB its subscription has free. No fallback. |
| `requests`, `outbound_gb`, `origin_gb` | `azurerm_cdn_frontdoor_profile` | The requests a month that clients send to the profile, the GB a month it sends to them, and the GB a month it sends to its origins. No fallback. |
| `overage_requests`     | `azurerm_app_configuration` | The requests a month past those the store's tier holds each day. No fallback. |
| `replica_overage_requests` | `azurerm_app_configuration` | The requests a month that each replica answers past those its tier holds each day. No fallback. |
| `messages_past_quota`  | `azurerm_signalr_service`, `azurerm_web_pubsub`, `azurerm_web_pubsub_socketio` | The outbound messages a month, each 2 KB counted as one, past those the units have free each day. No fallback. |
| `units`                | `azurerm_signalr_service`, `azurerm_web_pubsub`, `azurerm_web_pubsub_socketio`, `azurerm_servicebus_namespace`, `azurerm_api_management` | The units a service that scales by itself runs on average over the month. The minimum of its autoscale setting unless given. |
| `activity_runs`        | `azurerm_data_factory`, `azurerm_data_factory_integration_runtime_azure`, `azurerm_data_factory_integration_runtime_self_hosted` | The activity runs a month of the pipelines that use the runtime. A factory's usage stands for the runtime every factory has. No fallback. |
| `copy_diu_hours`       | `azurerm_data_factory`, `azurerm_data_factory_integration_runtime_azure` | The hours a month that copy activities run, times the data integration units each uses. No fallback. |
| `copy_hours`           | `azurerm_data_factory_integration_runtime_self_hosted` | The hours a month that copy activities run on the runtime. No fallback. |
| `pipeline_activity_hours` | `azurerm_data_factory`, `azurerm_data_factory_integration_runtime_azure`, `azurerm_data_factory_integration_runtime_self_hosted` | The hours a month that activities such as Lookup and Get Metadata run. No fallback. |
| `external_activity_hours` | `azurerm_data_factory`, `azurerm_data_factory_integration_runtime_azure`, `azurerm_data_factory_integration_runtime_self_hosted` | The hours a month that activities of other services run, such as a Databricks notebook. No fallback. |
| `data_flow_vcore_hours` | `azurerm_data_factory`, `azurerm_data_factory_integration_runtime_azure` | The vCore-hours a month of the clusters that run data flows. No fallback. |
| `running_hours`        | `azurerm_data_factory_integration_runtime_azure_ssis` | The hours a month the runtime is started. No fallback. |
| `collected_gb_past_free` | `azurerm_network_watcher_flow_log` | The GB of logs a month the flow log collects, past the 5 GB its subscription has free. No fallback. |
| `analytics_gb`         | `azurerm_network_watcher_flow_log` | The GB of logs a month that traffic analytics processes. No fallback. |
| `virtual_networks`, `managed_ips` | `azurerm_network_manager` | The virtual networks the manager's configurations are deployed to, and the addresses in use in the networks its pools manage, both on average over the month. No fallback. |
| `reachability_analyses` | `azurerm_network_manager` | The analyses its verifier workspaces run in a month. No fallback. |
| `operations`           | `azurerm_iothub_dps` | The billable operations a month, such as the registrations of devices. No fallback. |
| `active_users`         | `azurerm_dashboard_grafana` | The people who use the workspace in a month and no other workspace of its subscription. No fallback. |
| `semantic_queries`     | `azurerm_search_service` | The queries a month the semantic ranker ranks, a whole number, the free 1,000 included. No fallback. |
| `job_minutes_past_free` | `azurerm_automation_account` | The minutes a month its runbooks run, past the 500 its subscription has free. No fallback. |
| `watcher_hours_past_free` | `azurerm_automation_account` | The hours a month its watchers run, past the 744 Azure has free. No fallback. |
| `zone`                 | `azurerm_express_route_circuit`, `azurerm_express_route_port` | The price zone of the peering location, a whole number from 1 to 4, for a port, a circuit on a port and a place Microsoft's list does not name. No fallback. |
| `p2s_connections`      | `azurerm_point_to_site_vpn_gateway` | The users connected to the gateway, on average over every hour of the month. No fallback. |
| `scale_units` | `azurerm_virtual_network_gateway` of the `ErGwScale` SKU that scales | The scale units it runs on average over the month. `minimum_scale_unit` unless given. |
| `always_ready_executions`, `always_ready_gb_seconds` | `azurerm_function_app_flex_consumption` | The same for what always ready instances serve. No fallback |
| `internet_egress_gb`   | `azurerm_linux_virtual_machine`, `azurerm_windows_virtual_machine`, `azurerm_virtual_machine`, `azurerm_linux_virtual_machine_scale_set`, `azurerm_windows_virtual_machine_scale_set`, `azurerm_orchestrated_virtual_machine_scale_set`, `azurerm_kubernetes_cluster`, `azurerm_service_plan` | The GB a month the VM sends to the internet, or the scale set's VMs, the cluster's node pools or the plan's apps together, through a load balancer or gateway or not. Priced from Azure's tier that starts at 100 GB a month. No fallback |
| `cross_region_gb`, `cross_region_to` | As for `internet_egress_gb` | The GB a month it sends to another region, and that region, such as `northeurope`. Azure charges the sender alone, at one price to a region of its own continent and another to any other continent, so one key without the other prices nothing. A build with `--for-plan` and the usage file reads the prices; one with `--region` needs the name of the sender's continent, such as `Europe`, or `Intercontinental`. No fallback |
| `vcore_hours`          | `azurerm_mssql_database` | vCore-hours a serverless database is billed in a month. With auto-pause off, `min_capacity` for every hour unless given, or the least memory at 3 GB a vCore where that is more; else no fallback |
| `ltr_backup_gb`        | `azurerm_mssql_database` | GB a month of long-term retention backups. No fallback |
| `backup_gb_past_free`  | `azurerm_mssql_managed_instance` | GB of backups for a restore to a point in time, kept on average in a month past the size of the storage. No fallback. |
| `long_term_backup_gb`  | `azurerm_mssql_managed_instance` | GB of long-term retention backups kept on average in a month. No fallback. |
| `protected_gb`         | `azurerm_backup_protected_vm`, `azurerm_backup_container_storage_account`, `azurerm_data_protection_backup_instance_blob_storage`, `azurerm_data_protection_backup_instance_data_lake_storage`, `azurerm_data_protection_backup_instance_postgresql_flexible_server`, `azurerm_data_protection_backup_instance_cosmosdb_account` | GB of what is backed up, a whole number: of a virtual machine the space its disks use, of a storage account the shares backed up by snapshots alone, or the data. No fallback. |
| `vaulted_gb`           | `azurerm_backup_container_storage_account` | GB of the shares of the account that are backed up into the vault, a whole number. Named as not priced when it is not stated. |
| `backup_gb`            | `azurerm_backup_protected_vm`, `azurerm_backup_container_storage_account`, `azurerm_data_protection_backup_instance_blob_storage`, `azurerm_data_protection_backup_instance_data_lake_storage`, `azurerm_data_protection_backup_instance_postgresql_flexible_server`, `azurerm_data_protection_backup_instance_cosmosdb_account`, `azurerm_data_protection_backup_instance_kubernetes_cluster` | GB of backups the vault keeps on average in a month. No fallback. |
| `snapshot_gb`          | `azurerm_snapshot`, `azurerm_backup_protected_vm`, `azurerm_data_protection_backup_instance_disk`, `azurerm_data_protection_backup_instance_kubernetes_cluster` | GB of snapshots kept on average in a month. No fallback. |
| `namespaces`           | `azurerm_data_protection_backup_instance_kubernetes_cluster` | The namespaces of the cluster that are backed up. No fallback. |
| `write_operations`     | `azurerm_data_protection_backup_instance_blob_storage`, `azurerm_data_protection_backup_instance_data_lake_storage` | The writes a month Azure Backup makes to the vault. No fallback. |
| `storage_gb`           | `azurerm_container_registry`, `azurerm_cosmosdb_account`, `azurerm_mssql_database`, `azurerm_storage_account`, `azurerm_storage_share` | GB a month a registry keeps, a Cosmos DB account keeps in one region, a Hyperscale database allocates, or an account's blobs or a Standard share hold. No fallback |
| `write_operations`, `read_operations`, `list_operations`, `other_operations` | `azurerm_storage_account`, `azurerm_storage_share` | Operations of each kind in a month, such as `3000000`, priced by the 10,000. No fallback |
| `data_retrieval_gb`    | `azurerm_storage_account`, `azurerm_storage_share` | GB a month read from a Cool or Cold account, or a Cool share. No fallback |
| `operations`, `advanced_key_operations` | `azurerm_key_vault` | Requests a month for secrets, certificates and RSA 2048-bit keys, and operations a month with larger RSA and elliptic-curve keys, priced by the 10,000. No fallback |
| `certificate_renewals`, `key_rotations` | `azurerm_key_vault` | Certificates renewed and keys rotated in a month. No fallback |
| `active_versions`      | `azurerm_key_vault_key` | The versions of a key in an HSM that were used in the last 30 days. 1 unless given |
| `task_vcpu_seconds`    | `azurerm_container_registry` | vCPU-seconds a month of the registry's tasks. No fallback |
| `ingested_gb`, `retained_gb` | `azurerm_log_analytics_workspace` | GB a month the workspace takes in, and GB it keeps past the first 31 days. No fallback |
| `time_series` | `azurerm_monitor_metric_alert`, `azurerm_monitor_scheduled_query_rules_alert_v2`, `azurerm_monitor_scheduled_query_rules_alert` | The time series the rule watches, a whole number: one for each metric of each resource, or for each value of a dimension it splits by. For a query's rule, count the first, which its price includes. For a metric rule, those the plan states unless given; else no fallback. |
| `emails`, `web_hooks` | `azurerm_monitor_action_group` | The emails, and the calls to web hooks, the group sends in a month, each receiver counted. No fallback. |
| `exported_gb` | `azurerm_monitor_diagnostic_setting` | The GB of JSON the setting sends to its storage account in a month, without the categories Azure exports at no charge. No fallback. |
| `running_hours`        | `azurerm_synapse_sql_pool`, `azurerm_kusto_cluster`, `azurerm_stream_analytics_job`, `azurerm_machine_learning_compute_instance` | The hours a month the resource is not paused or stopped. Every hour of the month, when it is not stated. |
| `devices`              | `azurerm_stream_analytics_job` | The devices an Edge job is deployed to. No fallback. |
| `node_hours`           | `azurerm_synapse_spark_pool`, `azurerm_machine_learning_compute_cluster` | The hours a month the nodes run, over all of them. For a cluster that keeps nodes, those for the whole month, when it is not stated. |
| `sql_processed_tb`     | `azurerm_synapse_workspace` | TB a month that queries of the serverless SQL pool read. No fallback. |
| `activity_runs`, `copy_diu_hours`, `pipeline_activity_hours`, `external_activity_hours`, `data_flow_vcore_hours` | `azurerm_synapse_workspace` | What the pipelines of the workspace run in a month, in the units of `azurerm_data_factory`. No fallback. |
| `storage_gb`           | `azurerm_storage_table`, `azurerm_storage_queue` | GB the table or the queue holds on average in a month. No fallback. |
| `write_operations`, `batch_write_operations`, `read_operations`, `scan_operations`, `list_operations`, `delete_operations` | `azurerm_storage_table` | Operations of each kind in a month, priced by the 10,000. A batch counts once. No fallback. |
| `class_1_operations`, `class_2_operations` | `azurerm_storage_queue` | Operations of each class in a month. Azure's page lists which are of which. No fallback. |
| `input_tokens`, `cached_input_tokens`, `output_tokens` | `azurerm_cognitive_deployment` | Tokens a month of the prompts, of the prompts read from the cache, which `input_tokens` leaves out, and of what the model writes. No fallback. |
| `image_gb`             | `azurerm_image`, `azurerm_shared_image_version` | GB the disks of the image have in use, for one replica. A whole number for a version. No fallback. |
| `cool_data_gib`        | `azurerm_netapp_pool` with `cool_access_enabled` | GiB in the cool tier on average in a month, a whole number. All of the pool is priced as data that stays, when it is not stated. |
| `running_hours`        | `azurerm_powerbi_embedded` | The hours a month the capacity is not paused. Every hour of the month, when it is not stated. |
| `all_purpose_dbus`, `jobs_dbus`, `sql_dbus`, `sql_pro_dbus`, `serverless_sql_dbus`, `serverless_jobs_dbus`, `serverless_notebook_dbus` | `azurerm_databricks_workspace` | DBUs a month of each kind of compute. Photon raises how many a cluster uses. No fallback. |
| `mqtt_operations`, `event_operations` | `azurerm_eventgrid_namespace` | Operations of each kind in a month, one for each 64 KB of a message or an event. No fallback. |
| `operations`           | `azurerm_eventgrid_topic`, `azurerm_eventgrid_domain`, `azurerm_eventgrid_system_topic`, `azurerm_eventgrid_event_subscription` | Events taken in, attempts to deliver them and matches of advanced filters in a month, one for each 64 KB of an event. No fallback. |
| `pushes`               | `azurerm_notification_hub_namespace` | Notifications a month, the 10 million included. Azure adds them up over the subscription, and the estimate over the plan. No fallback. |
| `node_hours`           | `azurerm_batch_pool` | The hours a month the dedicated nodes run, over all of them. Those of `fixed_scale` for the whole month, when it is not stated. |
| `instances`            | `azurerm_virtual_machine_scale_set` | The VMs an autoscaled scale set runs on average in a month. The autoscale setting's minimum is priced, when it is not stated. |
| `internet_egress_gb`   | `azurerm_virtual_machine_scale_set` | GB all its VMs send to the internet in a month. No fallback. |
| `cross_region_gb`, `cross_region_to` | `azurerm_virtual_machine_scale_set` | GB all its VMs send to another region in a month, and that region. No fallback. |
| `worker_nodes`         | `azurerm_hdinsight_hadoop_cluster`, `azurerm_hdinsight_spark_cluster`, `azurerm_hdinsight_hbase_cluster`, `azurerm_hdinsight_interactive_query_cluster` | The workers a cluster that scales by itself runs on average in a month. The fewest it scales to or, when it scales by the hours of the day, the count it starts with is priced, when it is not stated. |
| `running_hours`        | `azurerm_fabric_capacity`, `azurerm_analysis_services_server` | The hours a month it is not paused. Every hour of the month, when it is not stated. |
| `premium_messages`     | `azurerm_bot_service_azure_bot`, `azurerm_bot_channels_registration`, `azurerm_bot_web_app` | Messages a month over Direct Line and Web Chat, in both directions. No fallback. |
| `emails`, `email_data_mb` | `azurerm_communication_service` | Emails sent in a month, one for each recipient, and their size in MB over all of them. No fallback. |
| `export_gb`            | `azurerm_log_analytics_data_export_rule` | GB the rule exports in a month, counted as JSON. No fallback. |
| `capacity_units`       | `azurerm_application_load_balancer` | The capacity units used in an average hour. One is 2,500 connections or 2.22 Mbps, whichever needs more. No fallback. |
| `registered_servers`   | `azurerm_storage_sync` | Servers registered, but for those with Software Assurance, which Azure does not charge for. No fallback. |
| `scanned_objects`      | `azurerm_storage_blob_inventory_policy` | Blobs, snapshots, versions and containers looked at in a month, counted again for every report. No fallback. |
| `relay_hours`, `relay_messages` | `azurerm_relay_namespace` | The hours a month its WCF relays are open, over all of them, and their messages, one for each 64 KB. No fallback. |
| `listeners`, `overage_gb` | `azurerm_relay_hybrid_connection` | Listeners connected in an average hour, and GB sent in a month past the 5 GB each has in its price. No fallback. |
| `devices`              | `azurerm_iotcentral_application` | Devices connected, on average over the month, the first two included. No fallback. |
| `overage_messages`     | `azurerm_iotcentral_application` | Messages a month past those the plan has for each device: 400 on `ST0`, 5,000 on `ST1` and 30,000 on `ST2`. No fallback. |
| `operations`, `messages`, `query_units` | `azurerm_digital_twins_instance` | API operations, messages sent to an endpoint, one for each KB, and query units a month. No fallback. |
| `ingested_gb`, `queried_gb` | `azurerm_log_analytics_workspace_table`, `azurerm_log_analytics_workspace_table_custom_log` | GB a month a table on the Basic plan takes in, and GB its queries scan. No fallback. |
| `long_term_gb`         | `azurerm_log_analytics_workspace_table`, `azurerm_log_analytics_workspace_table_custom_log`, `azurerm_log_analytics_workspace_table_microsoft` | GB the table keeps past its interactive retention, on average over the month. No fallback. |
| `size_gb`              | `google_compute_disk`, `google_compute_region_disk` | The GiB of a disk whose size the plan does not state, as one made from a snapshot. No fallback |
| `boot_disk_size_gb`    | `google_compute_instance`, `google_compute_instance_group_manager`, `google_compute_instance_from_template`, `google_compute_region_instance_group_manager` | The GiB of a boot disk whose size the plan does not state. 10 unless given |
| `instance_count`       | `google_compute_instance_group_manager`, `google_compute_region_instance_group_manager` | The VMs a group runs on average in a month, when the plan states no `target_size`. No fallback |
| `internet_egress_gb`   | `google_compute_instance`, `google_compute_instance_group_manager`, `google_compute_instance_from_template`, `google_compute_region_instance_group_manager`, `google_container_node_pool` | The GiB a month the VM, or the group or pool together, sends to the internet. No fallback |
| `internet_egress_to`   | As for `internet_egress_gb` | Where that data goes: `Western Europe`, the fallback, `Eastern Europe`, `Americas`, `Middle East` or `Africa`. The Standard Tier's price does not depend on it |
| `instances` | `google_vpc_access_connector` | The instances the connector runs on average over the month. The fewest it runs unless given. |
| `active_storage_gb`, `long_term_storage_gb` | `google_bigquery_dataset` | The GiB its tables hold on average in a month, in tables and partitions changed in the last 90 days and in the others. Logical bytes, or physical ones when `storage_billing_model` is `PHYSICAL`. No fallback |
| `queried_tb` | `google_bigquery_dataset` | The TiB that on-demand queries read from the dataset in a month. Leave out queries run in a reservation. No fallback |
| `autoscaled_slot_hours` | `google_bigquery_reservation` | The slots autoscaling adds past `slot_capacity` in a month, each times the hours it is held. No fallback |
| `cross_zone_gb` | `aws_instance`, `aws_autoscaling_group`, `aws_eks_node_group`, `aws_ecs_service`, `aws_ecs_task_set`, `aws_nat_gateway`, `aws_lb`, `aws_alb` | GB a month the resource sends to other Availability Zones of its Region. AWS charges the sender and the receiver, so the estimate counts each GB twice, and it belongs on the sender alone. The line of an AWS bill for traffic between zones holds both ends: halve its GB before you state them here. A load balancer takes it when it is a network load balancer. Data exchanged with a database, a cache or an MSK cluster belongs on that, as `client_cross_zone_gb`. No fallback. |
| `cross_region_gb`, `cross_region_to` | Those of `cross_zone_gb`, `aws_elb`, `aws_s3_bucket`, `aws_ecr_repository` | GB a month it sends to another Region, and that Region or Local Zone, such as `eu-west-1`. The price depends on both, so one without the other prices nothing. No fallback. |
| `cross_zone_gb`        | `google_compute_instance`, `google_compute_instance_group_manager`, `google_compute_instance_from_template`, `google_compute_region_instance_group_manager`, `google_container_node_pool` | The GiB a month the VM, or the group or pool together, sends to other zones of its own region. Google charges the sender alone, so state it on the VM the data leaves from. No fallback |
| `cross_region_gb`, `cross_region_to` | As for `cross_zone_gb` | The GiB a month it sends to another region, and that region, such as `us-east4`. The price depends on both regions, so one without the other prices nothing. No fallback |
| `vm_count`, `nat_ip_count`, `data_processed_gb` | `google_compute_router_nat` | The VMs that use the gateway, its addresses when Google picks them, 1 unless given, and the GiB a month it processes. No fallback for the others |
| `inbound_gb`, `outbound_gb` | `google_compute_forwarding_rule` | The GiB a month the load balancer or the endpoint takes in from its clients, and sends to them. No fallback. |
| `proxy_instances` | `google_compute_forwarding_rule`, `google_compute_global_forwarding_rule` | The proxies an internal application load balancer runs for the rule, on average over the month, as a whole number. 3 unless given, and never fewer. |
| `mirrored_gb` | `google_compute_packet_mirroring` | The GiB a month the policy mirrors to its collector. No fallback. |
| `requests` | `google_compute_security_policy`, `google_compute_region_security_policy` | The HTTP requests a month the policy looks at. No fallback. |
| `pod_memory_gb`        | `google_container_cluster` | The GiB of memory an Autopilot cluster's general-purpose pods request, on average over the month. No fallback |
| `storage_gb`, `class_a_operations`, `class_b_operations` | `google_storage_bucket` | The GiB a bucket holds on average, and its operations of each class in a month. No fallback |
| `storage_gb`           | `google_artifact_registry_repository` | The GiB of artifacts the repository stores on average in a month. No fallback |
| `instance_seconds`     | `google_cloud_run_v2_service`, `google_cloud_run_service`, `google_cloudfunctions2_function` | The seconds a month the service's or function's instances are billed for, added up over all of them: the time they handle requests with request-based billing, or the time they run, minimum instances included, with instance-based billing. No fallback |
| `requests`             | `google_cloud_run_v2_service`, `google_cloud_run_service`, `google_cloudfunctions2_function` | The requests a month, for request-based billing. No fallback |
| `instance_seconds`, `requests` | `google_cloudfunctions_function` | The seconds a month the instances handle requests, added up over all of them, and the requests. No fallback. |
| `protected_resources` | `google_compute_project_cloud_armor_tier` | The backend services and buckets the project protects past the two its fee includes. No fallback. |
| `task_seconds`         | `google_cloud_run_v2_job` | The seconds a month the job's tasks run, added up over all tasks and executions. A task that runs less than a minute counts as 60. No fallback |
| `active_versions`      | `google_secret_manager_secret` | The versions the secret holds on average over the month, enabled or disabled, beside those the plan has. No fallback |
| `access_operations`    | `google_secret_manager_secret` | The times a month a version of the secret is read. No fallback |
| `rotations`            | `google_secret_manager_secret` | The rotation notices a month, for a secret with a rotation period. No fallback |
| `active_versions`      | `google_kms_crypto_key` | The versions the key holds on average over the month that are not destroyed. The one version made with the key, when it is not stated |
| `key_operations`       | `google_kms_crypto_key` | The operations a month with the key, such as encrypt, decrypt and sign. No fallback |
| `published_gb`         | `google_pubsub_topic` | GiB published to the topic, or taken from its source, in a month. A request counts for at least 1 KB. No fallback |
| `retained_gb`          | `google_pubsub_topic` | GiB of messages a topic with a retention duration keeps on average in a month. No fallback |
| `delivered_gb`         | `google_pubsub_subscription` | GiB delivered from the subscription in a month, the messages a filter drops included. No fallback |
| `retained_acked_gb`    | `google_pubsub_subscription` | GiB of acknowledged messages the subscription keeps on average, when it retains them. No fallback |
| `backlog_gb`           | `google_pubsub_subscription` | GiB of messages older than a day that wait to be acknowledged, on average. No fallback |
| `transformed_gb`       | `google_pubsub_topic`, `google_pubsub_subscription` | GiB the JavaScript functions process in a month, the larger of what goes in and what comes out. No fallback |
| `operations`           | `google_cloud_tasks_queue` | The API calls and delivery attempts of the queue in a month. Each 32 KB of a task counts as one. No fallback. |
| `internal_steps`       | `google_workflows_workflow` | The steps a month that stay inside Google Cloud, each retry counted. No fallback. |
| `external_steps`       | `google_workflows_workflow` | The steps a month that call an address outside Google Cloud or wait for a callback. No fallback. |
| `events_gb`            | `google_eventarc_trigger`, `google_eventarc_channel` | GiB of events in a month. An event counts for at least 1 KB. No fallback. |
| `events`               | `google_eventarc_message_bus` | The events a month published to the bus. Each 16 KiB of an event counts as one. No fallback. |
| `messages`             | `google_eventarc_pipeline` | The messages a month sent to the pipeline. Each 16 KiB of a message counts as one. No fallback. |
| `transformations`      | `google_eventarc_pipeline` | The messages a month the pipeline changes, or writes in another format. No fallback. |
| `stored_gb`            | `google_logging_*_bucket_config` | GiB of logs streamed into the bucket in a month, without the network logs. No fallback. |
| `network_gb`           | `google_logging_*_bucket_config` | GiB of the logs of VPC flows, firewall rules and Cloud NAT streamed into the bucket in a month. Left out of the estimate, with no line, when it is not stated. |
| `retained_gb`          | `google_logging_*_bucket_config` | GiB of logs older than 30 days the bucket keeps on average, for one with `retention_days` above 30. No fallback. |
| `data_points`          | `google_logging_metric`, `google_monitoring_metric_descriptor` | The points a month written to the time series of the metric. No fallback. |
| `executions`           | `google_monitoring_uptime_check_config` | The times a month a synthetic monitor runs. Once in each period, when it is not stated. |
| `large_key_connections` | `google_certificate_manager_certificate` | The connections a month to load balancers that use the certificate, when its key is RSA-3072 or RSA-4096. Left out of the estimate, with a note on a certificate you upload, when it is not stated. |
| `mtls_connections`     | `google_certificate_manager_trust_config` | The mutual TLS connections a month to the load balancers that check clients against the trust config. No fallback. |
| `certificates`         | `google_privateca_ca_pool` | The certificates the authorities of the pool issue in a month. No fallback. |
| `build_minutes`        | `google_cloudbuild_trigger`, `google_cloudbuild_worker_pool` | The minutes a month the builds of the trigger, or the builds in the pool, run. No fallback. |
| `storage_gb`           | `google_filestore_backup` | The GiB of compressed data the backup stores on average in a month. No fallback. |
| `storage_gb`           | `google_spanner_instance`, `google_bigtable_instance` | The GiB of data the databases or tables hold on average in a month, on SSD for Spanner, counted once whatever the number of replicas or clusters. No fallback. |
| `hdd_storage_gb`       | `google_spanner_instance` | The GiB of data the databases keep on HDD, counted the same way. Not priced unless stated. |
| `processing_units`     | `google_spanner_instance` | The processing units an instance that scales by itself runs on average. A node is 1,000. The least its autoscaling keeps, when it is not stated. |
| `nodes`                | `google_bigtable_instance` | The nodes each cluster that scales by itself runs on average. The least its autoscaling keeps, when it is not stated. |
| `storage_gb`           | `google_alloydb_cluster`, `google_alloydb_backup` | The GiB the databases of the cluster, or the backup, hold on average in a month. No fallback. |
| `backup_storage_gb`    | `google_alloydb_cluster` | The GiB of the cluster's automated and continuous backups, on average in a month. No fallback. |
| `backup_storage_gb`    | `google_memorystore_instance`, `google_redis_cluster` | The GiB of the instance's backups, on average in a month. No fallback. |
| `stored_gb`            | `google_firestore_database` | GiB the database stores with its indexes, on average in a month, past the free 1 GiB for the one free database of a project. No fallback. |
| `document_reads`       | `google_firestore_database` | The documents and index entries read in a month, past the free ones, for the Standard edition. No fallback. |
| `document_writes`      | `google_firestore_database` | The documents written in a month, past the free ones, for the Standard edition. No fallback. |
| `document_deletes`     | `google_firestore_database` | The documents deleted in a month, past the free ones, for the Standard edition. No fallback. |
| `ttl_deletes`          | `google_firestore_database` | The documents a time-to-live policy deletes in a month, for the Standard edition. Left out of the estimate, with no line, when it is not stated. |
| `read_units`           | `google_firestore_database` | The read units of a month, past the free ones, for the Enterprise edition. No fallback. |
| `write_units`          | `google_firestore_database` | The write units of a month, past the free ones, for the Enterprise edition. No fallback. |
| `realtime_units`       | `google_firestore_database` | The units of real-time updates of a month, past the free ones, for the Enterprise edition. Left out of the estimate, with no line, when it is not stated. |
| `backup_gb`            | `google_firestore_database` | GiB of backups kept on average in a month. Left out of the estimate, with no line, when it is not stated. |
| `stored_gb`            | `google_compute_snapshot`, `google_compute_image` | GiB the snapshot stores, compressed, or the archive of the image, on average in a month. No fallback. |
| `stored_gb`            | `google_compute_resource_policy` | GiB all snapshots of the schedule store, compressed, on average in a month, for every disk the policy is attached to. No fallback. |
| `inspected_gb`         | `google_compute_*firewall_policy_rule`, `google_compute_*firewall_policy_with_rules` | GiB in a month that a rule evaluates or sends for inspection. For domain names, countries and lists of threats, only the traffic from and to the internet. No fallback. |
| `standard_gb`          | `google_compute_*firewall_policy_with_rules` | GiB in a month from and to the internet that the rules on domain names, countries or lists of threats evaluate. No fallback. |
| `virtual_machines`     | `google_compute_firewall_policy`, `google_compute_firewall_policy_with_rules` | The VMs the policy applies to, on average in a month. No fallback. |
| `rule_attributes`      | `google_compute_firewall_policy`, `google_compute_firewall_policy_with_rules` | The attributes of all rules of the policy. At most 500, when it is not stated. |
| `instance_seconds`     | `google_cloud_run_v2_worker_pool` | The seconds a month the instances of the pool run, over all of them, with the minimum instances. No fallback. |
| `dcu_hours`            | `google_composer_environment` | The DCU-hours of a month of an environment of Gen 3, for its components and its size together. No fallback. |
| `worker_hours`         | `google_composer_environment` | The hours a month the workers of an environment of Gen 2 run, over all of them, with the ones it always keeps. Named as not priced when it is not stated. |
| `database_gb`          | `google_composer_environment` | GiB of the database's disk, on average in a month. The 10 GiB it starts with, when it is not stated. |
| `cold_tier_gb`         | `google_netapp_storage_pool` | GiB a Premium or Extreme pool with auto-tiering keeps in its cold tier on average over the month, as a whole number. 0 when it is not stated, so all of the pool is priced as hot. |
| `backup_storage_gb`    | `google_netapp_volume`, `google_netapp_backup` | GiB the scheduled backups of the volume, or the backup, keep on average in a month: the first copy, and what changed after it. No fallback. |
| `replicated_gb`        | `google_netapp_volume_replication` | GiB the replication sends in a month, after compression. In the first month that is all the data of the volume. No fallback. |
| `chat_requests`, `playbook_chat_requests`, `voice_seconds`, `playbook_voice_seconds` | `google_dialogflow_cx_agent` | The chat requests and the seconds of audio a month in turns that flows alone answer, and in turns that a playbook, a data store or a generator answers. No fallback. |
| `pages`, `documents` | `google_document_ai_processor` | The pages a text processor reads in a month, and the invoices an invoice processor reads, one for each 10 pages or fewer. No fallback. |
| `queries`, `advanced_answers` | `google_discovery_engine_search_engine` | The queries a month, and those of them that ask for an advanced generative answer. No fallback. |
| `index_gb`             | `google_discovery_engine_data_store` | The GiB of raw data in the index on average. No fallback. |
| `transferred_gb`       | `google_parallelstore_instance` | The GiB that the ImportData and ExportData calls move in a month. No fallback. |
| `job_type`             | `google_dataflow_job`, `google_dataflow_flex_template_job` | `batch` or `streaming`, for a job whose plan does not turn the Streaming Engine on. `batch` when it is not stated. |
| `vcpu_hours`, `memory_gb_hours`, `disk_gb_hours` | `google_dataflow_job`, `google_dataflow_flex_template_job` | The vCPU-hours of the job's workers in a month, over all its runs, and the GiB-hours of their memory and of their standard disks. Dataflow states them for each job. No fallback. |
| `shuffle_gb`, `streaming_gb`, `streaming_compute_units` | `google_dataflow_job`, `google_dataflow_flex_template_job` | The chargeable GiB Dataflow Shuffle handles for a batch job in a month. For a job on the Streaming Engine, the GiB it handles, or its compute units. No fallback. |
| `cdc_gb`, `backfill_gb` | `google_datastream_stream`, `google_database_migration_service_migration_job` | The GiB of changes and the GiB of existing data read from the source in a month. No fallback. |
| `transferred_gb`       | `google_storage_transfer_job` | The GiB that arrive in a month, over all the runs of the job. No fallback. |
| `inspected_gb`, `transformed_gb` | `google_data_loss_prevention_job_trigger` | The GiB the jobs inspect in a month, and the GiB they transform. No fallback. |
| `profiled_gb`          | `google_data_loss_prevention_discovery_config` | The GiB profiled in a month. A large table or bucket counts for 3 TB at the most. 0 when a subscription pays for discovery. No fallback. |
| `active_users`, `federated_active_users` | `google_identity_platform_config` | The accounts that sign in during a month past the first 50,000 of the billing account, and those past the first 50 of the project that do so with OpenID Connect or SAML. No fallback. |
| `assessments`          | `google_recaptcha_enterprise_key` | The assessments made with the key in a month, past the first 100,000 of the organization. No fallback. |
| `test_runs`            | `google_network_management_connectivity_test` | The times the test runs in a month. No fallback. |
| `api_calls`            | `google_endpoints_service` | The calls to the API of the service in a month. No fallback. |
| `storage_gb`, `egress_gb` | `google_sourcerepo_repository` | The GiB the repository holds on average, and the GiB read from it in a month. No fallback. |
| `cache_storage_gb`, `ingested_gb`, `read_gb`, `read_operations` | `google_storage_anywhere_cache` | The GiB the cache keeps on average, the GiB written to it and read from it in a month, and the reads it serves. No fallback. |
| `access_operations`    | `google_parameter_manager_parameter`, `google_parameter_manager_regional_parameter` | The times a version of the parameter is read or rendered in a month. No fallback. |
| `index_shards`         | `google_vertex_ai_index_endpoint_deployed_index` | The shards the index is split into, which is about its size over the shard size. `1` when it is not stated. |
| `built_gb`, `streamed_gb` | `google_vertex_ai_index` | The GiB of vectors the builds of the index read in a month, over all of them, and the GiB streamed into it. No fallback. |
| `serving_replicas`, `online_storage_gb`, `processing_node_hours` | `google_vertex_ai_feature_online_store` | The replicas of an optimized store that run on average, `2` when it is not stated, the GiB a store on Bigtable keeps, and the hours the data processing nodes run in a month. No fallback for the last two. |
| `storage_gb`           | `google_vertex_ai_tensorboard` | The GiB of logs kept on average in a month. No fallback. |
| `hub_data_gb`          | `google_network_connectivity_spoke` | The GiB a VPC network sends to other networks through the hub in a month. No fallback. |
| `processed_gb`         | `google_network_connectivity_regional_endpoint` | The GiB sent to and received from the API in a month. No fallback. |
| `inspected_gb`         | `google_cloud_ids_endpoint` | The GiB of traffic the endpoint inspects in a month. No fallback. |
| `protected_gb`, `backup_gb` | `google_backup_dr_backup_plan_association` | The GiB of the VM's disks together, or of a disk the plan does not hold, and the GiB of backups of a database or a file share. No fallback. |
| `backup_gb`            | `google_backup_dr_backup_vault` | The GiB of backups the vault holds on average in a month. No fallback. |
| `regions`, `extra_deployments` | `google_apigee_environment` | The regions an environment runs in when its instance attachments are not in the plan, `1` when it is not stated, and the proxies and shared flows past the 100 of a Comprehensive environment in each region. No fallback for the last. |
| `standard_calls`, `extensible_calls` | `google_apigee_organization` | The API calls a month that Standard proxies and Extensible proxies take. No fallback. |
| `security_calls`       | `google_apigee_addons_config` | The API calls a month that Advanced API Security reads. No fallback. |
| `analytics_calls`      | `google_apigee_environment_addons_config` | The API calls a month that API Analytics reads. No fallback. |
| `nodes`, `data_processed_gb` | `google_integration_connectors_connection` | The nodes that run on average, and when it is not stated the fewest the plan keeps, or the 2 Google starts with; and the GiB it receives and sends in a month. No fallback for the last. |
| `executions`           | `google_integrations_client` | The integrations run in a month. No fallback. |
| `storage_gb`, `requests`, `complex_requests`, `multi_operation_requests` | `google_healthcare_fhir_store`, `google_healthcare_hl7_v2_store`, `google_healthcare_dicom_store` | The GiB the store keeps on average, with its indexes, and its requests in a month, by kind. No fallback. |
| `image_storage_gb`     | `google_healthcare_dicom_store` | The GiB of DICOM files the store keeps on average. No fallback. |
| `processing_units`, `storage_gb` | `google_spanner_instance_partition` | The processing units a partition that scales by itself runs on average, the fewest its autoscaling keeps when it is not stated, and the GiB it keeps, counted once. No fallback for the last. |
| `external_ip_addresses` | `google_dataproc_cluster` | `all` or `none`, whether the cluster's nodes have external addresses. Read when `internal_ip_only` is not `true`, as the image version of the cluster then decides it. No fallback. |
| `scaled_unit_hours`    | `google_dataproc_metastore_service` | The hours of a scaling factor of 1 a service that scales by itself runs above its least in a month: at a factor of 3 for 10 hours, with a least of 1, 20. No fallback. |
| `long_term_storage_gb` | `google_managed_kafka_cluster` | GiB of the topics kept in tiered storage on average over the month, one replica of each. No fallback. |
| `replicated_gb`        | `google_managed_kafka_cluster` | GiB the brokers copy to other zones in a month. A topic with three replicas copies twice what is produced to it. No fallback. |
| `workstation_hours`    | `google_workstations_workstation_config` | The hours all workstations of the configuration run in a month, added up. No fallback. |
| `processed_gb`         | `google_network_services_gateway` | GiB the web proxy handles in a month. No fallback. |
| `api_calls`            | `google_service_directory_namespace` | The calls to the Service Directory API for the namespace in a month. No fallback. |
| `capacity`             | `google_compute_interconnect_attachment` | The capacity a partner gives an attachment of the type `PARTNER`, as Google writes it, such as `BPS_1G`. No fallback. |
| `namespaces`           | `google_gke_backup_backup_plan` | The namespaces a plan protects that does not list them, without those of the system. No fallback. |
| `backup_gb`            | `google_gke_backup_backup_plan` | GiB of backups kept on average in a month. No fallback. |
| `active_versions`      | `google_secret_manager_regional_secret` | The versions the secret holds on average over the month, beside those the plan has. No fallback. |
| `access_operations`    | `google_secret_manager_regional_secret` | The times a month a version of the secret is read. No fallback. |
| `rotations`            | `google_secret_manager_regional_secret` | The rotation notices a month, for a secret with a rotation period. No fallback. |
| `changed_gb`           | `google_compute_instant_snapshot`, `google_compute_region_instant_snapshot` | GiB that changed on the disk since the snapshot was taken, on average over the month. No fallback. |
| `instance_hours`       | `google_app_engine_standard_app_version`, `google_app_engine_flexible_app_version` | The instance hours a month past those of the instances the plan keeps running. No fallback. |
| `internet_egress_gb`   | `google_app_engine_standard_app_version` | GiB the version sends out in a month. No fallback. |
| `queries`              | `google_dns_managed_zone` | The queries a month the zone answers. No fallback |
| `backup_storage_gb`    | `google_sql_database_instance` | The GiB of backups Cloud SQL keeps, on average over the month. No fallback |
