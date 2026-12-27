package estimate

import (
	"fmt"
	"testing"
)

// nothing is a usage file that states nothing of a plan.
const nothing = "aws_x.none: {}"

// TestAnOldDatabasePaysForSupportByTheYear follows versions past their standard
// support on RDS, DocumentDB and ElastiCache through the months in which the fee
// changes. PostgreSQL 13 pays from 1 March 2026 and more from 1 March 2028, at a
// price that the list of the tests does not have. DocumentDB 3.6 pays from
// 31 March 2026, more from 31 March 2028, so that month is parted at its last
// day, and nothing from 31 March 2029. Redis 5 does from 1 February of the years.
func TestAnOldDatabasePaysForSupportByTheYear(t *testing.T) {
	cases := map[string]changed{}
	for _, c := range []struct {
		golden, address, month, want string
	}{
		// An instance of 2 vCPUs, in a month of 696, 744 and 672 hours.
		{"rds-typical", "aws_db_instance.billing", "2028-02", "extended support 1392, extended support year 3 -"},
		{"rds-typical", "aws_db_instance.billing", "2028-03", "extended support -"},
		// One with a standby, whose vCPUs pay as well.
		{"rds-typical", "aws_db_instance.orders", "2028-07", "extended support 2976, extended support year 3 -"},
		{"rds-typical", "aws_db_instance.orders", "2028-08", "extended support -"},
		// PostgreSQL 11 on 4 vCPUs, whose fee ends on 1 April 2027.
		{"rds-typical", "aws_db_instance.legacy", "2027-03", "extended support -, extended support year 3 2976"},
		{"rds-typical", "aws_db_instance.legacy", "2027-04", "extended support -, extended support year 3 -"},
		// A cluster of three instances of 2 vCPUs.
		{"cluster-typical", "aws_rds_cluster.events", "2028-02", "extended support 4176, extended support year 3 -"},
		{"cluster-typical", "aws_rds_cluster.events", "2028-03", "extended support -"},
		// An instance of 8 vCPUs: 30 days at the first price and one at the other.
		{"documentdb-typical", "aws_docdb_cluster_instance.old", "2028-02", "extended support 5568, extended support year 3 -"},
		{"documentdb-typical", "aws_docdb_cluster_instance.old", "2028-03", "extended support 5760, extended support year 3 192"},
		{"documentdb-typical", "aws_docdb_cluster_instance.old", "2028-04", "extended support -, extended support year 3 5760"},
		{"documentdb-typical", "aws_docdb_cluster_instance.old", "2029-03", "extended support -, extended support year 3 5760"},
		{"documentdb-typical", "aws_docdb_cluster_instance.old", "2029-04", "extended support -, extended support year 3 -"},
		// A group of two nodes.
		{"cache-typical", "aws_elasticache_replication_group.old", "2028-01", "extended support 1488, extended support year 3 -"},
		{"cache-typical", "aws_elasticache_replication_group.old", "2028-02", "extended support -, extended support year 3 1392"},
		{"cache-typical", "aws_elasticache_replication_group.old", "2029-01", "extended support -, extended support year 3 1488"},
		{"cache-typical", "aws_elasticache_replication_group.old", "2029-02", "extended support -, extended support year 3 -"},
	} {
		cases[c.address+" in "+c.month] = changed{golden: c.golden, at: c.month, want: map[string]string{c.address: c.want}}
	}
	// Two vCPUs with a standby, and the cluster of three, on PostgreSQL 11.
	cases["a standby"] = changed{golden: "rds-typical", set: map[string]string{"aws_db_instance.legacy|multi_az": "true", "aws_db_instance.legacy|instance_class": `"db.m5.large"`},
		want: map[string]string{"aws_db_instance.legacy": "extended support -, extended support year 3 2976"}}
	cases["a cluster"] = changed{golden: "cluster-typical", set: map[string]string{"aws_rds_cluster.events|engine_version": `"11.22"`},
		want: map[string]string{"aws_rds_cluster.events": "extended support -, extended support year 3 4464"}}
	checkChanged(t, cases)
}

// TestAGP3DatabasePaysPastWhatItsSizeIncludes: storage of 400 GiB and more holds
// 12,000 IOPS and 500 MiB/s, on Oracle from 200 GiB, and smaller storage 3,000
// and 125, which is all that SQL Server's holds at any size.
func TestAGP3DatabasePaysPastWhatItsSizeIncludes(t *testing.T) {
	cases := map[string]changed{}
	for _, c := range []struct {
		database         string
		size             int
		iops, throughput int
	}{
		{"orders", 399, 12000, 475}, {"orders", 400, 3000, 100}, {"orders", 401, 3000, 100},
		{"archive", 199, 12000, 475}, {"archive", 200, 3000, 100},
		{"intranet", 200, 12000, 475}, {"intranet", 1000, 12000, 475},
	} {
		address := "aws_db_instance." + c.database
		cases[fmt.Sprint(c.database, " of ", c.size)] = changed{golden: "rds-typical", set: map[string]string{address + "|allocated_storage": fmt.Sprint(c.size)},
			want: map[string]string{address: fmt.Sprintf("storage %d, gp3 iops %d, gp3 throughput %d", c.size, c.iops, c.throughput)}}
	}
	checkChanged(t, cases)
}

// TestAWSCountsWhatASettingAsksFor is of settings that no plan of the tests has.
// The month has 744 hours.
func TestAWSCountsWhatASettingAsksFor(t *testing.T) {
	checkChanged(t, map[string]changed{
		"a Spot task costs what a regular one does until its share is stated": {golden: "ecs-tasks", usage: "aws_ecs_task_definition.crawl:\n    fargate_spot_task_hours: 200",
			want: map[string]string{"aws_ecs_task_definition.crawl": "spot vcpu 50, spot memory 100, spot storage past 20 gb 2000"}},
		"a Spot job too": {golden: "batch-jobs", usage: "aws_batch_job_definition.crawl:\n    fargate_spot_job_hours: 200",
			want: map[string]string{"aws_batch_job_definition.crawl": "spot vcpu 100, spot memory 200, spot storage past 20 gb 2000"}},
		"a cluster of EMR on Spot": {golden: "emr-typical", usage: "aws_emr_cluster.nightly:\n    running_hours: 120\n    core_instances: 6",
			want: map[string]string{"aws_emr_cluster.nightly": "primary spot compute 120, core spot compute 720"}},
		"each of EMR's volumes is there twice on each node": {golden: "emr-typical", set: map[string]string{
			"aws_emr_instance_group.tasks|ebs_config.0.volumes_per_instance":                         "2",
			"aws_emr_instance_group.tasks|bid_price":                                                 `"0.10"`,
			"aws_emr_instance_fleet.extra|instance_type_configs.0.ebs_config.0.volumes_per_instance": "3",
			"aws_emr_cluster.steady|master_instance_group.0.ebs_config.0.volumes_per_instance":       "2",
			"aws_emr_cluster.steady|core_instance_group.0.ebs_config.0.volumes_per_instance":         "2",
			"aws_emr_cluster.steady|core_instance_group.0.instance_count":                            "5",
		}, want: map[string]string{
			// Two nodes of 2 x 64 GB, and 5 nodes of 3 x 50 and of 200 GB.
			"aws_emr_instance_group.tasks": "volumes 256, root volumes 30",
			"aws_emr_instance_fleet.extra": "volumes 750, volumes 2 1000",
			// Three nodes of 2 x 50 GB and five of 2 x 100 GB, and 15 GB each beside.
			"aws_emr_cluster.steady": "primary volumes 300, core volumes 1000, root volumes 120",
		}},
		"a Spot instance with an address, watched, sends data both ways": {golden: "spot-typical", set: map[string]string{
			"aws_spot_instance_request.worker|associate_public_ip_address": "true",
			"aws_spot_instance_request.worker|monitoring":                  "true",
		}, usage: "aws_spot_instance_request.worker:\n    cross_zone_gb: 40",
			want: map[string]string{"aws_spot_instance_request.worker": "public ipv4 address 744, detailed monitoring 7, data to other zones 80"}},
		"a cache without a limit pays what it uses": {golden: "cache-typical", set: map[string]string{
			"aws_elasticache_serverless_cache.launch|cache_usage_limits.0.ecpu_per_second": "[]",
		}, usage: "aws_elasticache_serverless_cache.launch:\n    processing_units: 7", want: map[string]string{"aws_elasticache_serverless_cache.launch": "processing units 7"}},
		"one with a least of one unit a second": {golden: "cache-typical", set: map[string]string{
			"aws_elasticache_serverless_cache.launch|cache_usage_limits.0.ecpu_per_second": `[{"minimum": 1}]`,
		}, usage: "aws_elasticache_serverless_cache.launch:\n    processing_units: 7", want: map[string]string{"aws_elasticache_serverless_cache.launch": "processing units 2678400"}},
		"a group of collections pays its least of one": {golden: "private-endpoints", usage: nothing,
			want: map[string]string{"aws_opensearchserverless_collection_group.stated": "indexing compute 744, search compute -"}},
		"a function has 512 MB of its own": {golden: "lambda-typical", set: map[string]string{
			// 250,000 runs of 2,000 ms with 1 GB past it.
			"aws_lambda_function.unpack|ephemeral_storage": `[{"size": 1536}]`,
		}, usage: "aws_lambda_function.unpack:\n    requests: 250000\n    average_duration_ms: 2000", want: map[string]string{"aws_lambda_function.unpack": "ephemeral storage 500000"}},
		"and pays for none until more is asked for": {golden: "lambda-typical", set: map[string]string{
			"aws_lambda_function.unpack|ephemeral_storage": "[]",
		}, usage: "aws_lambda_function.unpack:\n    requests: 250000\n    average_duration_ms: 2000", want: map[string]string{"aws_lambda_function.unpack": "ephemeral storage -"}},
		"a connector's worker has one unit": {golden: "streams-typical", set: map[string]string{
			"aws_mskconnect_connector.sink|capacity.0.provisioned_capacity.0": `{"worker_count": 3}`,
			"aws_mskconnect_connector.source|capacity.0.autoscaling.0":        `{"min_worker_count": 2, "max_worker_count": 6}`,
		}, usage: nothing, want: map[string]string{
			"aws_mskconnect_connector.sink":   "worker hours 2232",
			"aws_mskconnect_connector.source": "worker hours 1488",
		}},
		"an endpoint is there in each subnet": {golden: "private-endpoints", set: map[string]string{
			"aws_msk_vpc_connection.orders|client_subnets":              `["subnet-0a", "subnet-0b", "subnet-0c"]`,
			"aws_opensearch_vpc_endpoint.logs|vpc_options.0.subnet_ids": `["subnet-0a"]`,
			"aws_opensearchserverless_vpc_endpoint.docs|subnet_ids":     `["subnet-0a", "subnet-0b"]`,
		}, usage: nothing, want: map[string]string{
			"aws_msk_vpc_connection.orders":              "endpoint hours 2232",
			"aws_opensearch_vpc_endpoint.logs":           "endpoint hours 744",
			"aws_opensearchserverless_vpc_endpoint.docs": "endpoint hours 1488",
		}},
		"a proxy's too": {golden: "rds-proxies", set: map[string]string{
			"aws_db_proxy_endpoint.elsewhere|vpc_subnet_ids": `["subnet-0a", "subnet-0b"]`,
		}, want: map[string]string{"aws_db_proxy_endpoint.elsewhere": "endpoint hours 1488"}},
	})
}

// TestAWindowsTaskPaysItsLicenceByTheVCPU is of the one part that Windows adds to
// a task of 1 vCPU and 2 GB, and to a job of 2 vCPUs and 4 GB.
func TestAWindowsTaskPaysItsLicenceByTheVCPU(t *testing.T) {
	checkChanged(t, map[string]changed{
		"a task": {golden: "ecs-tasks", usage: "aws_ecs_task_definition.windows:\n    fargate_task_hours: 100",
			want: map[string]string{"aws_ecs_task_definition.windows": "vcpu 100, memory 200, windows licence 100"}},
		"a job": {golden: "batch-jobs", set: map[string]string{
			"aws_batch_job_definition.report|container_properties": `"{\"image\":\"r\",\"resourceRequirements\":[{\"type\":\"VCPU\",\"value\":\"2\"},{\"type\":\"MEMORY\",\"value\":\"4096\"}],\"runtimePlatform\":{\"operatingSystemFamily\":\"WINDOWS_SERVER_2022_CORE\"}}"`,
		}, usage: "aws_batch_job_definition.report:\n    fargate_job_hours: 100",
			want: map[string]string{"aws_batch_job_definition.report": "vcpu 200, memory 400, windows licence 200"}},
	})
}
