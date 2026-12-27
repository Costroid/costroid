package estimate

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/usage"
	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/aws"
	"github.com/Costroid/costroid/internal/prices/aws/awstest"
)

// pricedMonth prices resources in eu-central-1 with the usage text, and gives the
// month after the change and the names of the parts that are left out, each
// once, notes among them.
func pricedMonth(t *testing.T, f fixture, uses string, resources ...planning) (string, map[string]string) {
	t.Helper()
	file := &usage.File{}
	if uses != "" {
		var err error
		if file, err = usage.Parse([]byte("version: 1\nresources:\n" + uses)); err != nil {
			t.Fatal(err)
		}
	}
	result := estimateOf(t, f, planText(resources...), file)
	_, after := result.Totals()
	named := map[string]string{}
	for _, left := range leftOut(result) {
		named[left.Component] = left.Reason
	}
	return after.String(), named
}

// TestTheLicencesOfAnSQLServerClassAreNamed prices one instance of a class
// whose hour holds the licences and one of a class that AWS bills them apart
// for.
func TestTheLicencesOfAnSQLServerClassAreNamed(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct {
		engine, class string
		want          bool
	}{
		{"sqlserver-se", "db.m6i.xlarge", false},
		{"sqlserver-se", "db.m7i.xlarge", true},
		{"sqlserver-ee", "db.x2m.xlarge", true},
		{"mysql", "db.m7i.xlarge", false},
	} {
		_, named := pricedMonth(t, f, "", planning{"aws_db_instance.main", "create", "",
			`{"engine": "` + c.engine + `", "instance_class": "` + c.class + `", "license_model": "license-included", "allocated_storage": 100, "storage_type": "gp3", "multi_az": false}`, "", ""})
		reason, got := named["sql server and windows licences"]
		if got != c.want || got && !strings.Contains(reason, "for each vCPU") {
			t.Errorf("%s on %s: the licences are named as %q, want them named: %v", c.engine, c.class, reason, c.want)
		}
	}
}

// TestALogGroupKeepsDataAtOnePriceInBothClasses holds AWS's words that the two
// classes differ in the price of ingestion alone.
func TestALogGroupKeepsDataAtOnePriceInBothClasses(t *testing.T) {
	f := newFixture(t)
	kept := func(class string) string {
		month, _ := pricedMonth(t, f, "  aws_cloudwatch_log_group.main: {ingested_gb: 0, stored_gb: 1000}\n",
			planning{"aws_cloudwatch_log_group.main", "create", "", `{"name": "main", "log_group_class": "` + class + `"}`, "", ""})
		return month
	}
	if standard, rare := kept("STANDARD"), kept("INFREQUENT_ACCESS"); standard == "0" || standard != rare {
		t.Errorf("1000 GB kept cost %s in the Standard class and %s in the Infrequent Access class, want one price", standard, rare)
	}
}

// withRows is the fixture with a price list of one service in place of its
// own: the fixture's file for eu-central-1 as edit changes it.
func withRows(t *testing.T, service string, edit func(list string) string) fixture {
	t.Helper()
	list, err := os.ReadFile("estimatetest/prices/" + service + "/eu-central-1.csv")
	if err != nil {
		t.Fatal(err)
	}
	changed := edit(string(list))
	if changed == string(list) {
		t.Fatalf("the edit leaves the price list of %s as it was", service)
	}
	out := t.TempDir()
	builder, err := prices.NewBuilder(out)
	if err != nil {
		t.Fatal(err)
	}
	defer builder.Abort()
	classes := []string{prices.ClassOnDemand}
	result, err := aws.Build(context.Background(), aws.Options{PriceList: awstest.Base, Services: []string{service}, Regions: []string{"eu-central-1"}, Classes: classes,
		Client: awstest.Client(awstest.NewPriceList(map[[2]string][]byte{{service, "eu-central-1"}: []byte(changed)})), Now: func() time.Time { return estimatetest.At }}, builder)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := builder.Finish(prices.Manifest{Generator: prices.Generator{Name: "costroid", Version: "test", Commit: "0000000"}, BuiltAt: "2026-12-15T12:00:00Z",
		Request: prices.Request{Provider: aws.Provider, Services: []string{service}, Regions: []string{"eu-central-1"}, Classes: classes}, Sources: result.Sources, Absent: result.Absent}, nil); err != nil {
		t.Fatal(err)
	}
	bundle, err := prices.Open(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	return fixture{bundle, newFixture(t).mappings}
}

// TestAPortIsPricedWhereThePriceListStatesNoOperation prices a port of a
// location whose prices, as those of many, leave the operation empty.
func TestAPortIsPricedWhereThePriceListStatesNoOperation(t *testing.T) {
	port := planning{"aws_dx_connection.main", "create", "", `{"name": "main", "location": "EqFA5", "bandwidth": "10Gbps"}`, "", ""}
	want, _ := pricedMonth(t, newFixture(t), "", port)
	f := withRows(t, "AWSDirectConnect", func(list string) string { return strings.ReplaceAll(list, "CreateDirectConnectPort", "") })
	if got, named := pricedMonth(t, f, "", port); got == "0" || got != want {
		t.Errorf("the port costs %s with no operation and %s with one, and leaves out %v", got, want, named)
	}
}

// TestABrokerPairIsPricedBesideThePriceOfItsReplication gives the hours of a
// pair a second price of the same usage type, as us-east-1 has.
func TestABrokerPairIsPricedBesideThePriceOfItsReplication(t *testing.T) {
	broker := planning{"aws_mq_broker.main", "create", "", `{"engine_type": "ActiveMQ", "host_instance_type": "mq.m5.large", "deployment_mode": "ACTIVE_STANDBY_MULTI_AZ"}`, "", ""}
	want, _ := pricedMonth(t, newFixture(t), "", broker)
	f := withRows(t, "AmazonMQ", func(list string) string {
		for _, line := range strings.Split(list, "\n") {
			if strings.Contains(line, "Multi-AZUsage:mq.m5.large") {
				return strings.TrimRight(list, "\n") + "\n" + strings.NewReplacer("MQSKU", "MQSKU9", "CreateBroker:0001", "ActiveMQ-CRDR").Replace(line) + "\n"
			}
		}
		return list
	})
	if got, named := pricedMonth(t, f, "", broker); got == "0" || got != want {
		t.Errorf("the pair costs %s beside the price of replication and %s without it, and leaves out %v", got, want, named)
	}
}

// TestABrokersDeploymentIsReadInSmallLetters holds that the provider takes a
// deployment in either case.
func TestABrokersDeploymentIsReadInSmallLetters(t *testing.T) {
	f := newFixture(t)
	pair := func(mode string) string {
		month, _ := pricedMonth(t, f, "", planning{"aws_mq_broker.main", "create", "", `{"engine_type": "ActiveMQ", "host_instance_type": "mq.m5.large", "deployment_mode": "` + mode + `"}`, "", ""})
		return month
	}
	if capitals, small := pair("ACTIVE_STANDBY_MULTI_AZ"), pair("active_standby_multi_az"); capitals == "0" || capitals != small {
		t.Errorf("the pair costs %s in capitals and %s in small letters", capitals, small)
	}
}

// TestAClusterThatGrowsPaysForItsNewNodes grows a running cluster of one node,
// whose plan still states the type that the state holds.
func TestAClusterThatGrowsPaysForItsNewNodes(t *testing.T) {
	f := newFixture(t)
	cluster := func(nodes string) planning {
		return planning{"aws_redshift_cluster.main", "update", `{"node_type": "ra3.xlplus", "cluster_type": "single-node", "number_of_nodes": 1}`,
			`{"node_type": "ra3.xlplus", "cluster_type": "single-node", "number_of_nodes": ` + nodes + `}`, "", `{"node_type": {}, "number_of_nodes": {}}`}
	}
	one, _ := pricedMonth(t, f, "", cluster("1"))
	four, _ := pricedMonth(t, f, "", cluster("4"))
	if want := decimal.MustParse(one).Mul(decimal.MustParse("4")); one == "0" || four != want.String() {
		t.Errorf("four nodes cost %s and one costs %s", four, one)
	}
}

// TestAConsumerOfAStreamThatStatesNoModeIsPriced prices a consumer beside a
// stream of three shards that leaves its mode out, which the plan then says is
// not known until apply, and one whose mode a variable of the apply decides.
func TestAConsumerOfAStreamThatStatesNoModeIsPriced(t *testing.T) {
	f := newFixture(t)
	consumer := planning{"aws_kinesis_stream_consumer.main", "create", "", `{"name": "main"}`, `{"stream_arn": true}`, `{"name": {}, "stream_arn": {"references": ["aws_kinesis_stream.main.arn", "aws_kinesis_stream.main"]}}`}
	stream := func(after, unknown, block string) (string, map[string]string) {
		return pricedMonth(t, f, "", planning{"aws_kinesis_stream.main", "create", "", after, unknown, block}, consumer)
	}
	stated, _ := stream(`{"name": "main", "shard_count": 3, "stream_mode_details": [{"stream_mode": "PROVISIONED"}]}`, `{"arn": true}`, `{"name": {}, "shard_count": {}, "stream_mode_details": [{"stream_mode": {}}]}`)
	left, named := stream(`{"name": "main", "shard_count": 3}`, `{"arn": true, "stream_mode_details": true}`, `{"name": {}, "shard_count": {}}`)
	if _, missing := named["capacity mode"]; stated == "0" || left != stated || missing {
		t.Errorf("the stream and its consumer cost %s with no mode stated and %s with the mode it then has, and leave out %v", left, stated, named)
	}
	if _, named := stream(`{"name": "main", "shard_count": 3, "stream_mode_details": [{}]}`, `{"arn": true, "stream_mode_details": [{"stream_mode": true}]}`,
		`{"name": {}, "shard_count": {}, "stream_mode_details": [{"stream_mode": {"references": ["terraform_data.mode.output", "terraform_data.mode"]}}]}`); named["capacity mode"] == "" {
		t.Error("a mode that is not known until apply is not named")
	}
}

// TestAMetricsInsightsAlarmIsReadOverItsLines writes the query of an alarm on
// one line, over several and behind a function whose name holds no query.
func TestAMetricsInsightsAlarmIsReadOverItsLines(t *testing.T) {
	f := newFixture(t)
	alarm := func(expression string) string {
		month, _ := pricedMonth(t, f, "  aws_cloudwatch_metric_alarm.main: {metrics_analyzed: 25}\n", planning{"aws_cloudwatch_metric_alarm.main", "create", "",
			`{"alarm_name": "main", "metric_query": [{"id": "q", "expression": "` + expression + `", "period": 300, "return_data": true, "metric": []}]}`, "", ""})
		return month
	}
	line, lines := alarm("SELECT AVG(CPUUtilization) FROM EC2"), alarm(`SELECT\n  AVG(CPUUtilization)\nFROM EC2`)
	if line == "0" || line != lines {
		t.Errorf("the alarm costs %s with its query on one line and %s over three", line, lines)
	}
}

// TestATunnelEndpointIsNamed holds that an endpoint of a type with no price
// here is not passed over as a gateway endpoint, which is free, is.
func TestATunnelEndpointIsNamed(t *testing.T) {
	f := newFixture(t)
	for kind, want := range map[string]bool{"Tunnel": true, "Gateway": false} {
		_, named := pricedMonth(t, f, "", planning{"aws_vpc_endpoint.main", "create", "", `{"vpc_id": "vpc-1", "vpc_endpoint_type": "` + kind + `"}`, "", ""})
		if _, got := named["tunnel endpoint"]; got != want {
			t.Errorf("an endpoint of type %s: named %v, want %v", kind, got, want)
		}
	}
}

// TestAMemberOfAMultiRegionClusterRunsValkey prices a member that states no
// engine beside one that states the only one a multi-Region cluster can have.
func TestAMemberOfAMultiRegionClusterRunsValkey(t *testing.T) {
	f := newFixture(t)
	member := func(engine string) string {
		month, _ := pricedMonth(t, f, "", planning{"aws_memorydb_cluster.main", "create", "", `{"node_type": "db.r7g.large", "num_shards": 2, "multi_region_cluster_name": "abcde-main"` + engine + `}`, "", `{"multi_region_cluster_name": {"constant_value": "abcde-main"}}`})
		return month
	}
	if stated, left := member(`, "engine": "valkey"`), member(""); stated == "0" || left != stated {
		t.Errorf("a member costs %s on Valkey and %s with no engine stated", stated, left)
	}
}

// TestAVolumeOnAnOutpostHasNoPriceOfItsOwn makes one volume in the Region and
// one on an Outpost.
func TestAVolumeOnAnOutpostHasNoPriceOfItsOwn(t *testing.T) {
	f := newFixture(t)
	volume := func(more, block string) (string, map[string]string) {
		return pricedMonth(t, f, "", planning{"aws_ebs_volume.main", "create", "", `{"availability_zone": "eu-central-1a", "type": "gp3", "size": 100, "iops": 4000, "throughput": 200` + more + `}`, "", block})
	}
	if month, named := volume("", ""); month == "0" || named["volume on an outpost"] != "" {
		t.Errorf("a volume in the Region costs %s and leaves out %v", month, named)
	}
	if month, named := volume(`, "outpost_arn": "arn:aws:outposts:eu-central-1:123456789012:outpost/op-1"`, `{"outpost_arn": {"constant_value": "arn"}}`); month != "0" || named["volume on an outpost"] == "" {
		t.Errorf("a volume on an Outpost costs %s and leaves out %v", month, named)
	}
}

// TestAKeyRotatedOnDemandPaysForItsVersions states the rotations of a key
// whose automatic rotation is off.
func TestAKeyRotatedOnDemandPaysForItsVersions(t *testing.T) {
	f := newFixture(t)
	key := func(rotates string) string {
		month, _ := pricedMonth(t, f, "  aws_kms_key.main: {key_rotations: 2}\n", planning{"aws_kms_key.main", "create", "",
			`{"customer_master_key_spec": "SYMMETRIC_DEFAULT", "enable_key_rotation": ` + rotates + `}`, "", ""})
		return month
	}
	if by, own := key("false"), key("true"); own == "0" || by != own {
		t.Errorf("a key rotated twice costs %s on demand and %s by itself", by, own)
	}
}

// TestTheLeastUseOfAProxyIsNamed states the use of a proxy of serverless
// instances, which AWS bills for a least at every hour, and leaves it out,
// where the estimate takes that least.
func TestTheLeastUseOfAProxyIsNamed(t *testing.T) {
	f := newFixture(t)
	proxy := func(uses string) bool {
		_, named := pricedMonth(t, f, uses,
			planning{"aws_rds_cluster.main", "no-op", `{"cluster_identifier": "main", "engine": "aurora-postgresql"}`, `{"cluster_identifier": "main", "engine": "aurora-postgresql"}`, "", ""},
			planning{"aws_rds_cluster_instance.main", "no-op", `{"cluster_identifier": "main", "engine": "aurora-postgresql", "instance_class": "db.serverless"}`, `{"cluster_identifier": "main", "engine": "aurora-postgresql", "instance_class": "db.serverless"}`, "", `{"cluster_identifier": {"references": ["aws_rds_cluster.main.cluster_identifier", "aws_rds_cluster.main"]}}`},
			planning{"aws_db_proxy_target.main", "create", "", `{"db_proxy_name": "main", "target_group_name": "default", "db_cluster_identifier": "main"}`, "", `{"db_cluster_identifier": {"references": ["aws_rds_cluster.main.cluster_identifier", "aws_rds_cluster.main"]}}`})
		return named["least use of serverless instances"] != ""
	}
	if stated, left := proxy("  aws_db_proxy_target.main: {acu_hours: 400}\n"), proxy(""); !stated || left {
		t.Errorf("the least is named with the use stated: %v, and without it: %v", stated, left)
	}
}

// TestADashboardWithTheExpandedPrefixesReportIsOfTheAdvancedTier prices a
// dashboard whose only advanced setting is that report.
func TestADashboardWithTheExpandedPrefixesReportIsOfTheAdvancedTier(t *testing.T) {
	f := newFixture(t)
	dashboard := func(more, block string) string {
		month, _ := pricedMonth(t, f, "  aws_s3control_storage_lens_configuration.main: {objects_monitored: 1000000000}\n", planning{"aws_s3control_storage_lens_configuration.main", "create", "",
			`{"config_id": "main", "storage_lens_configuration": [{"enabled": true, "account_level": [{"bucket_level": [{}]}]` + more + `}]}`, "", `{"storage_lens_configuration": [{"enabled": {}` + block + `}]}`})
		return month
	}
	if free, advanced := dashboard("", ""), dashboard(`, "expanded_prefixes_data_export": [{"s3_bucket_destination": []}]`, `, "expanded_prefixes_data_export": [{}]`); free != "0" || advanced == "0" {
		t.Errorf("the dashboard costs %s without the report and %s with it", free, advanced)
	}
}

// TestATrainiumInstanceHasNoCPUCredits holds that trn1, whose name starts with
// the letter of the burstable types, spends none.
func TestATrainiumInstanceHasNoCPUCredits(t *testing.T) {
	f := newFixture(t)
	for class, want := range map[string]bool{"t3.medium": true, "t4g.medium": true, "trn1.2xlarge": false} {
		for _, kind := range []string{"aws_instance", "aws_spot_instance_request"} {
			_, named := pricedMonth(t, f, "", planning{kind + ".main", "create", "", `{"instance_type": "` + class + `"}`, "", ""})
			if _, got := named["cpu credits"]; got != want {
				t.Errorf("%s of type %s: the credits are named %v, want %v", kind, class, got, want)
			}
		}
	}
}

// TestAGroupInACapacityBlockIsNotPricedByTheHour makes a group from a template
// that asks for the market of Capacity Blocks, and one from a plain template.
func TestAGroupInACapacityBlockIsNotPricedByTheHour(t *testing.T) {
	f := newFixture(t)
	group := func(market string) (string, map[string]string) {
		return pricedMonth(t, f, "",
			planning{"aws_launch_template.main", "no-op", `{"id": "lt-1", "latest_version": 1, "default_version": 1, "instance_type": "m7i.large"` + market + `}`, `{"id": "lt-1", "latest_version": 1, "default_version": 1, "instance_type": "m7i.large"` + market + `}`, "", ""},
			planning{"aws_autoscaling_group.main", "create", "", `{"desired_capacity": 2, "min_size": 2, "max_size": 2, "availability_zones": ["eu-central-1a"], "launch_template": [{"id": "lt-1", "version": "$Latest"}]}`, "",
				`{"desired_capacity": {}, "availability_zones": {}, "launch_template": [{"id": {"references": ["aws_launch_template.main.id", "aws_launch_template.main"]}, "version": {"constant_value": "$Latest"}}]}`})
	}
	if month, named := group(""); month == "0" || named["capacity block"] != "" {
		t.Errorf("a plain group costs %s and leaves out %v", month, named)
	}
	if month, named := group(`, "instance_market_options": [{"market_type": "capacity-block", "spot_options": []}]`); month != "0" || named["capacity block"] == "" {
		t.Errorf("a group in a Capacity Block costs %s and leaves out %v", month, named)
	}
}

// TestAFleetWhoseOverridesStateNoWeightIsPriced leaves the weights out, which
// the plan then says are not known until apply.
func TestAFleetWhoseOverridesStateNoWeightIsPriced(t *testing.T) {
	f := newFixture(t)
	fleet := func(weight, unknown, block string) (string, map[string]string) {
		return pricedMonth(t, f, "",
			planning{"aws_launch_template.main", "no-op", `{"id": "lt-1", "latest_version": 1, "default_version": 1}`, `{"id": "lt-1", "latest_version": 1, "default_version": 1}`, "", ""},
			planning{"aws_spot_fleet_request.main", "create", "", `{"target_capacity": 3, "launch_template_config": [{"launch_template_specification": [{"id": "lt-1", "version": "$Latest"}], "overrides": [{"instance_type": "m7i.large"` + weight + `}]}]}`,
				`{"launch_template_config": [{"launch_template_specification": [{}], "overrides": [{` + unknown + `}]}]}`,
				`{"target_capacity": {}, "launch_template_config": [{"launch_template_specification": [{"id": {"references": ["aws_launch_template.main.id", "aws_launch_template.main"]}, "version": {"constant_value": "$Latest"}}], "overrides": [{"instance_type": {}` + block + `}]}]}`})
	}
	one, _ := fleet(`, "weighted_capacity": 1`, "", `, "weighted_capacity": {}`)
	if left, named := fleet("", `"weighted_capacity": true`, ""); one == "0" || left != one {
		t.Errorf("the fleet costs %s with a weight of 1 and %s with none, and leaves out %v", one, left, named)
	}
}

// TestAPolicyOnMetricMathReadsItsPeriods prices the alarms of a policy whose
// metrics are read every 10 seconds, and of one that reads them every minute.
func TestAPolicyOnMetricMathReadsItsPeriods(t *testing.T) {
	f := newFixture(t)
	policy := func(specification string) string {
		month, _ := pricedMonth(t, f, "  aws_autoscaling_policy.main: {alarm_metrics: 2}\n", planning{"aws_autoscaling_policy.main", "create", "",
			`{"autoscaling_group_name": "main", "policy_type": "TargetTrackingScaling", "target_tracking_configuration": [{"customized_metric_specification": [` + specification + `]}]}`, "", ""})
		return month
	}
	metric := func(period string) string {
		return policy(`{"metrics": [{"id": "a", "metric_stat": [{"stat": "Sum", "period": ` + period + `}]}, {"id": "b", "expression": "a / 2"}]}`)
	}
	fast, slow, plain := metric("10"), metric("60"), policy(`{"metric_name": "load", "namespace": "app", "statistic": "Average", "period": 10}`)
	if fast != plain || slow == fast || slow == "0" {
		t.Errorf("the alarms cost %s every 10 seconds by a formula, %s by one metric and %s every minute", fast, plain, slow)
	}
}

// TestAWorkerOfAQuarterOfADPUIsPriced runs four of them beside one worker of a
// whole DPU, and states the DPU in the usage file.
func TestAWorkerOfAQuarterOfADPUIsPriced(t *testing.T) {
	f := newFixture(t)
	job := func(uses, workers string) string {
		month, _ := pricedMonth(t, f, "  aws_glue_job.main: {run_minutes: 600"+uses+"}\n", planning{"aws_glue_job.main", "create", "",
			`{"name": "main", "glue_version": "5.0", "command": [{"name": "glueetl"}]` + workers + `}`, "", `{"worker_type": {}, "number_of_workers": {}}`})
		return month
	}
	quarters := job("", `, "worker_type": "G.025X", "number_of_workers": 4`)
	whole, stated := job("", `, "worker_type": "G.1X", "number_of_workers": 1`), job(", dpus: 1", "")
	if whole == "0" || quarters != whole || stated != whole {
		t.Errorf("four quarters cost %s, one whole %s and a DPU of the usage file %s", quarters, whole, stated)
	}
}

// TestAnAddOnThatTurnsOnMonitoringIsNotFree names two add-ons of EKS that
// CloudWatch bills for, beside one that costs nothing.
func TestAnAddOnThatTurnsOnMonitoringIsNotFree(t *testing.T) {
	f := newFixture(t)
	for name, want := range map[string]bool{"amazon-cloudwatch-observability": false, "aws-network-flow-monitoring-agent": false, "coredns": true} {
		result := estimateOf(t, f, planText(planning{"aws_eks_addon.main", "create", "", `{"cluster_name": "main", "addon_name": "` + name + `"}`, "", ""}), &usage.File{})
		if got := result.Resources[0].Free != ""; got != want {
			t.Errorf("the add-on %s is free: %v, want %v", name, got, want)
		}
	}
}

// TestAFreeTypeNamesTheResourceThatPays holds the payer that three families of
// free types are said to be part of.
func TestAFreeTypeNamesTheResourceThatPays(t *testing.T) {
	f := newFixture(t)
	for kind, want := range map[string]string{
		"aws_opensearchserverless_access_policy": "aws_opensearchserverless_collection",
		"aws_elasticsearch_domain_policy":        "aws_elasticsearch_domain",
		"aws_opensearch_domain_policy":           "aws_opensearch_domain",
		"aws_mskconnect_custom_plugin":           "aws_mskconnect_connector",
		"aws_msk_configuration":                  "aws_msk_cluster",
	} {
		result := estimateOf(t, f, planText(planning{kind + ".main", "create", "", `{"name": "main"}`, "", ""}), &usage.File{})
		if got := result.Resources[0].PartOf; got != want {
			t.Errorf("%s is said to be part of %s, want %s", kind, got, want)
		}
	}
}

// TestALogSourceOfOneOtherRegionIsPricedThere names a Region that is not the
// provider's, and whose prices the bundle does not hold.
func TestALogSourceOfOneOtherRegionIsPricedThere(t *testing.T) {
	f := newFixture(t)
	source := func(regions string) (string, map[string]string) {
		return pricedMonth(t, f, "  aws_securitylake_aws_log_source.main: {ingested_gb: 100}\n", planning{"aws_securitylake_aws_log_source.main", "create", "",
			`{"source": [{"source_name": "ROUTE53", "regions": ` + regions + `}]}`, "", ""})
	}
	if month, named := source(`["eu-central-1"]`); month == "0" {
		t.Errorf("a source of the provider's Region costs %s and leaves out %v", month, named)
	}
	if month, named := source(`["us-west-2"]`); month != "0" || !strings.Contains(named["log data taken in"], "us-west-2") {
		t.Errorf("a source of another Region costs %s and leaves out %v", month, named)
	}
}

// TestAGroupWithInsightsAndAnAutomationTaskAreNotFree names two settings that
// AWS bills for on types that cost nothing without them.
func TestAGroupWithInsightsAndAnAutomationTaskAreNotFree(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct {
		address, after string
		want           bool
	}{
		{"aws_xray_group.main", `{"group_name": "main", "insights_configuration": [{"insights_enabled": true}]}`, false},
		{"aws_xray_group.main", `{"group_name": "main", "insights_configuration": [{"insights_enabled": false}]}`, true},
		{"aws_ssm_maintenance_window_task.main", `{"task_type": "AUTOMATION", "task_arn": "AWS-StopEC2Instance"}`, false},
		{"aws_ssm_maintenance_window_task.main", `{"task_type": "RUN_COMMAND", "task_arn": "AWS-RunShellScript"}`, true},
	} {
		result := estimateOf(t, f, planText(planning{c.address, "create", "", c.after, "", ""}), &usage.File{})
		if got := result.Resources[0].Free != ""; got != c.want {
			t.Errorf("%s with %s is free: %v, want %v", c.address, c.after, got, c.want)
		}
	}
}

// TestTheLeastOfAnInMemoryStoreIsNamed holds the note to the in-memory store.
func TestTheLeastOfAnInMemoryStoreIsNamed(t *testing.T) {
	f := newFixture(t)
	for kind, want := range map[string]bool{"InMemory": true, "Standard": false} {
		_, named := pricedMonth(t, f, "", planning{"aws_sagemaker_feature_group.main", "create", "",
			`{"feature_group_name": "main", "online_store_config": [{"enable_online_store": true, "storage_type": "` + kind + `"}]}`, "", ""})
		if _, got := named["least of the in memory store"]; got != want {
			t.Errorf("the least of a store of type %s is named: %v, want %v", kind, got, want)
		}
	}
}

// TestAPausedServiceKeepsNoMemoryReady changes a service that runs, and one
// that is paused.
func TestAPausedServiceKeepsNoMemoryReady(t *testing.T) {
	f := newFixture(t)
	service := func(status string) (string, map[string]string) {
		at := `{"service_name": "main", "status": "` + status + `", "source_configuration": [{"auto_deployments_enabled": false}], "instance_configuration": [{"cpu": "1024", "memory": "2048"}]}`
		return pricedMonth(t, f, "", planning{"aws_apprunner_service.main", "no-op", at, at, "", ""})
	}
	if month, named := service("RUNNING"); month == "0" || named["paused service"] != "" {
		t.Errorf("a service that runs costs %s and leaves out %v", month, named)
	}
	if month, named := service("PAUSED"); month != "0" || named["paused service"] == "" {
		t.Errorf("a paused service costs %s and leaves out %v", month, named)
	}
}

// TestAVectorCollectionSharesNoComputeWithTheOthers puts a second collection
// beside one of type SEARCH.
func TestAVectorCollectionSharesNoComputeWithTheOthers(t *testing.T) {
	f := newFixture(t)
	beside := func(kind string) decimal.Decimal {
		month, _ := pricedMonth(t, f, "", planning{"aws_opensearchserverless_collection.a", "create", "", `{"name": "a", "type": "SEARCH", "standby_replicas": "ENABLED"}`, "", ""},
			planning{"aws_opensearchserverless_collection.b", "create", "", `{"name": "b", "type": "` + kind + `", "standby_replicas": "ENABLED"}`, "", ""})
		return decimal.MustParse(month)
	}
	shared, apart := beside("TIMESERIES"), beside("VECTORSEARCH")
	if shared.Sign() == 0 || apart.Cmp(shared.Mul(decimal.MustParse("2"))) != 0 {
		t.Errorf("two collections cost %s, and %s where one is of vectors, want twice as much", shared, apart)
	}
}

// TestTheStorageOfANextGenCollectionIsHot adds the price of hot storage to the
// list, and keeps a gigabyte in a collection of a group of either generation.
func TestTheStorageOfANextGenCollectionIsHot(t *testing.T) {
	f := withRows(t, "AmazonES", func(list string) string {
		for _, line := range strings.Split(list, "\n") {
			if strings.Contains(line, "StorageUsedInS3ByteHour") {
				return strings.TrimRight(list, "\n") + "\n" + strings.NewReplacer("ESSKU", "ESSKU9", "UsedInS3", "UsedInHot", "0.0330000000", "0.3300000000").Replace(line) + "\n"
			}
		}
		return list
	})
	kept := func(generation string) decimal.Decimal {
		group := `{"name": "main", "generation": "` + generation + `", "standby_replicas": "ENABLED"}`
		month, _ := pricedMonth(t, f, "  aws_opensearchserverless_collection.main: {storage_gb: 100}\n", planning{"aws_opensearchserverless_collection_group.main", "no-op", group, group, "", ""},
			planning{"aws_opensearchserverless_collection.main", "create", "", `{"name": "main", "type": "SEARCH", "collection_group_name": "main"}`, "",
				`{"collection_group_name": {"references": ["aws_opensearchserverless_collection_group.main.name", "aws_opensearchserverless_collection_group.main"]}}`})
		return decimal.MustParse(month)
	}
	if classic, next := kept("CLASSIC"), kept("NEXTGEN"); classic.Sign() == 0 || next.Cmp(classic.Mul(decimal.MustParse("10"))) != 0 {
		t.Errorf("100 GB cost %s in a classic collection and %s in a NextGen one, want ten times as much", classic, next)
	}
}

// TestALogVolumeAndAnOutpostAreNamed names two settings of an instance that
// AWS bills and the estimate does not price.
func TestALogVolumeAndAnOutpostAreNamed(t *testing.T) {
	f := newFixture(t)
	for more, want := range map[string]string{`, "dedicated_log_volume": true`: "dedicated log volume", `, "backup_target": "outposts"`: "instance on an outpost", `, "customer_owned_ip_enabled": true`: "instance on an outpost", "": ""} {
		_, named := pricedMonth(t, f, "", planning{"aws_db_instance.main", "create", "", `{"engine": "postgres", "instance_class": "db.m7g.large", "allocated_storage": 100, "storage_type": "gp3"` + more + `}`, "", ""})
		for _, name := range []string{"dedicated log volume", "instance on an outpost"} {
			if _, got := named[name]; got != (name == want) {
				t.Errorf("with%s the %s is named: %v", more, name, got)
			}
		}
	}
}

// TestAReplicaOfAKeyRotatedOnDemandPaysForItsVersions states the rotations of
// a replica whose key is not rotated by itself.
func TestAReplicaOfAKeyRotatedOnDemandPaysForItsVersions(t *testing.T) {
	f := newFixture(t)
	replica := func(uses string) decimal.Decimal {
		key := `{"customer_master_key_spec": "SYMMETRIC_DEFAULT", "enable_key_rotation": false}`
		month, _ := pricedMonth(t, f, uses, planning{"aws_kms_key.main", "no-op", key, key, "", ""},
			planning{"aws_kms_replica_key.main", "create", "", `{}`, `{"primary_key_arn": true}`, `{"primary_key_arn": {"references": ["aws_kms_key.main.arn", "aws_kms_key.main"]}}`})
		return decimal.MustParse(month)
	}
	// The key and its replica cost the same, and two versions twice as much more.
	if none, twice := replica(""), replica("  aws_kms_replica_key.main: {key_rotations: 2}\n"); none.Sign() == 0 || twice.Cmp(none.Mul(decimal.MustParse("2"))) != 0 {
		t.Errorf("a key and its replica cost %s, and %s once the replica holds two versions more", none, twice)
	}
}

// TestAnInstanceOfAHostResourceGroupRunsOnItsHosts leaves the tenancy out, as
// the provider asks for beside such a group.
func TestAnInstanceOfAHostResourceGroupRunsOnItsHosts(t *testing.T) {
	f := newFixture(t)
	instance := func(more, unknown, block string) string {
		month, _ := pricedMonth(t, f, "", planning{"aws_instance.main", "create", "", `{"instance_type": "m7i.large"` + more + `}`, unknown, block})
		return month
	}
	group := `, "host_resource_group_arn": "arn:aws:resource-groups:eu-central-1:123456789012:group/hosts"`
	stated := instance(group+`, "tenancy": "host"`, "", `{"host_resource_group_arn": {}, "tenancy": {}}`)
	left := instance(group, `{"tenancy": true}`, `{"host_resource_group_arn": {}}`)
	shared := instance("", `{"tenancy": true}`, `{}`)
	if left != stated || shared == stated {
		t.Errorf("an instance of a group of hosts costs %s with no tenancy stated and %s with one, and a shared one %s", left, stated, shared)
	}
	// A module that hands on null for the group leaves it to the apply, and the
	// plan shows nothing that it waits for, or something that is no group.
	const waits = `{"host_resource_group_arn": true, "tenancy": true}`
	for _, references := range []string{`"local.instance"`, `"aws_subnet.main.id", "aws_subnet.main"`} {
		if none := instance("", waits, `{"host_resource_group_arn": {"references": [`+references+`]}}`); none != shared {
			t.Errorf("an instance whose module hands on no group, from %s, costs %s, and a shared one %s", references, none, shared)
		}
	}
	made, _ := pricedMonth(t, f, "",
		planning{"aws_instance.main", "create", "", `{"instance_type": "m7i.large"}`, waits, `{"host_resource_group_arn": {"references": ["aws_resourcegroups_group.hosts.arn", "aws_resourcegroups_group.hosts"]}}`},
		planning{"aws_resourcegroups_group.hosts", "create", "", `{"name": "hosts"}`, `{"arn": true}`, `{"name": {}}`})
	if made != stated {
		t.Errorf("an instance of a group that the change makes costs %s, and %s with the group stated", made, stated)
	}
}
