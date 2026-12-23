package estimate

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// offered is every offer the rules make on the golden plans, one to a line, by
// plan. A plan that is not here gets none, and unstated counts the resources
// of the ones that do that leave a value out.
var offered = map[string]struct {
	offers   []string
	unstated int
}{
	"asg-typical": {offers: []string{
		"aws_launch_template.reports launch_template_gp2_to_gp3: block_device_mappings[0].ebs[0].volume_type gp2 to gp3, block_device_mappings[0].ebs[0].iops <nil> to 3000, block_device_mappings[0].ebs[0].throughput <nil> to 128, USD 1.0828125 less, complete",
	}},
	"az-databases-old-versions": {offers: []string{
		"azurerm_mysql_flexible_server.shop azure_mysql_extended_support: version 5.7 to 8.4, USD 3135.5136 less, complete",
		"azurerm_mysql_flexible_server.wiki azure_mysql_extended_support: version 5.7 to 8.4, USD 195.9696 less, complete",
		"azurerm_postgresql_flexible_server.ledger azure_postgresql_extended_support: version 11 to 16, USD 104.8296 less, complete",
		"azurerm_postgresql_flexible_server.orders azure_postgresql_extended_support: version 12 to 16, USD 419.3184 less, complete",
		"azurerm_postgresql_flexible_server.stock azure_postgresql_extended_support: version 13 to 16, USD 209.6592 less, complete",
	}, unstated: 2},
	"az-disk-typical": {offers: []string{
		`azurerm_managed_disk.journal["journal"] premium_ssd_to_v2: storage_account_type Premium_LRS to PremiumV2_LRS, disk_iops_read_write <nil> to 3500, disk_mbps_read_write <nil> to 170, logical_sector_size <nil> to 512, USD 5.902688 less, complete`,
	}},
	"az-plan-typical": {offers: []string{
		"azurerm_service_plan.scaled app_service_to_premium_v3: sku_name P1v2 to P0v3, USD 209.808 less, defaulted_attribute",
		"azurerm_service_plan.shop app_service_to_premium_v3: sku_name S1 to P0v3, USD 71.424 less, complete",
	}},
	"az-plan-unknowns": {offers: []string{
		"azurerm_service_plan.scaled app_service_to_premium_v3: sku_name P1v2 to P0v3, USD 209.808 less, defaulted_attribute",
	}},
	"cache-typical": {offers: []string{
		"aws_elasticache_replication_group.old elasticache_group_extended_support: engine_version 5.0.6 to 7.1, USD 223.2 less, complete",
		"aws_elasticache_replication_group.tiered elasticache_redis_to_valkey: engine redis to valkey, engine_version 7.1 to 7.2, USD 502.2 less, complete",
	}, unstated: 5},
	"cfn-defaults": {offers: []string{
		"bare/Disk ebs_gp2_to_gp3: Properties.VolumeType <nil> to gp3, Properties.Iops <nil> to 3000, Properties.Throughput <nil> to 128, USD 0.2828125 less, defaulted_attribute",
	}, unstated: 1},
	"cheaper-settings": {offers: []string{
		"aws_db_instance.stock rds_to_graviton: instance_class db.m5.large to db.m6g.large, USD 148.8 less, defaulted_attribute",
		`aws_ebs_volume.data["a"] ebs_gp2_to_gp3: type gp2 to gp3, iops <nil> to 3600, throughput <nil> to 250, USD 16.1171875 less, complete`,
		`aws_ebs_volume.data["b"] ebs_gp2_to_gp3: type gp2 to gp3, iops <nil> to 3600, throughput <nil> to 250, USD 16.1171875 less, complete`,
		"aws_ebs_volume.ledger ebs_io1_to_io2: type io1 to io2, USD 156 less, complete",
		"aws_ebs_volume.plain ebs_gp2_to_gp3: type <nil> to gp3, iops <nil> to 3000, throughput <nil> to 128, USD 1.0828125 less, defaulted_attribute",
		"aws_ebs_volume.scratch ebs_gp2_to_gp3: type gp2 to gp3, iops <nil> to 3000, throughput <nil> to 128, USD 1.8828125 less, complete",
		"aws_elasticache_cluster.session elasticache_cluster_extended_support: engine_version 5.0.6 to 7.1, USD 111.6 less, complete",
		"aws_elasticache_serverless_cache.pages elasticache_serverless_redis_to_valkey: engine redis to valkey, major_engine_version 7 to 7, USD 131.688 less, assumed_usage",
		"aws_instance.index ec2_i2_to_i3: instance_type i2.xlarge to i3.xlarge, USD 595.2 less, defaulted_attribute",
		"aws_instance.web ec2_previous_generation: instance_type m4.large to m5.large, USD 3.72 less, defaulted_attribute",
		"aws_instance.web ec2_root_gp2_to_gp3: root_block_device[0].volume_type gp2 to gp3, root_block_device[0].iops <nil> to 3000, root_block_device[0].throughput <nil> to 128, USD 1.8828125 less, complete",
		"aws_memorydb_cluster.profiles memorydb_redis_to_valkey: engine redis to valkey, engine_version 7.1 to 7.2, USD 178.56 less, complete",
		"aws_rds_cluster_instance.shop aurora_to_graviton: instance_class db.r5.large to db.r6g.large, USD 44.64 less, defaulted_attribute",
	}},
	"cheaper-settings-clusters": {offers: []string{
		"aws_docdb_cluster_instance.orders documentdb_to_graviton: instance_class db.t3.medium to db.t4g.medium, USD 467.232 less, defaulted_attribute",
		"aws_neptune_cluster_instance.links neptune_to_graviton: instance_class db.t3.medium to db.t4g.medium, USD 967.944 less, defaulted_attribute",
	}},
	"cheaper-settings-payers": {offers: []string{
		"aws_instance.files ec2_disk_gp2_to_gp3: ebs_block_device[0].volume_type gp2 to gp3, ebs_block_device[0].iops <nil> to 3600, ebs_block_device[0].throughput <nil> to 250, USD 16.1171875 less, complete",
		"aws_launch_template.index launch_template_i2_to_i3: instance_type i2.xlarge to i3.xlarge, USD 595.2 less, defaulted_attribute",
		"aws_launch_template.web launch_template_gp2_to_gp3: block_device_mappings[0].ebs[0].volume_type gp2 to gp3, block_device_mappings[0].ebs[0].iops <nil> to 3000, block_device_mappings[0].ebs[0].throughput <nil> to 128, USD 2.165625 less, defaulted_attribute",
		"aws_launch_template.web launch_template_previous_generation: instance_type m4.large to m5.large, USD 7.44 less, defaulted_attribute",
		"aws_rds_cluster.ledger aurora_postgres_extended_support: engine_version 13.18 to 15, USD 297.6 less, defaulted_attribute, until 2028-03-01",
		"aws_rds_cluster.shop rds_cluster_mysql_extended_support: engine_version 8.0.40 to 8.4, USD 446.4 less, defaulted_attribute, until 2029-08-01",
	}, unstated: 2},
	"cheaper-settings-payers-running": {offers: []string{
		"aws_rds_cluster.ledger aurora_postgres_extended_support: engine_version 13.18 to 15, USD 297.6 less, defaulted_attribute, until 2028-03-01, already runs",
	}},
	"cheaper-settings-running": {offers: []string{
		"aws_db_instance.orders rds_postgres_extended_support: engine_version 13.20 to 15, USD 297.6 less, complete, until 2028-03-01, already runs",
		"aws_db_instance.stock rds_to_graviton: instance_class db.t3.medium to db.t4g.medium, USD 29.76 less, complete, already runs",
		"aws_ebs_volume.data ebs_gp2_to_gp3: type gp2 to gp3, iops 900 to 3600, throughput 0 to 250, USD 16.1171875 less, complete, already runs",
		"aws_ebs_volume.plain ebs_gp2_to_gp3: type <nil> to gp3, iops <nil> to 3600, throughput <nil> to 250, USD 16.1171875 less, defaulted_attribute",
	}, unstated: 1},
	"cluster-typical": {offers: []string{
		"aws_rds_cluster.events rds_cluster_postgres_extended_support: engine_version 13.20 to 15, USD 446.4 less, defaulted_attribute, until 2028-03-01",
		"aws_rds_cluster.forum aurora_mysql_extended_support: engine_version 5.7.mysql_aurora.2.12.4 to 8.0, USD 297.6 less, defaulted_attribute, until 2028-05-01",
		"aws_rds_cluster.ledger aurora_postgres_extended_support: engine_version 13.18 to 15, USD 297.6 less, defaulted_attribute, until 2028-03-01",
	}},
	"documentdb-typical": {offers: []string{
		"aws_docdb_cluster.old documentdb_extended_support: engine_version 3.6.0 to 5.0.0, USD 1783.2192 less, complete",
	}, unstated: 2},
	"eks-typical": {offers: []string{
		"aws_eks_cluster.legacy eks_extended_support: version 1.34 to 1.36, USD 288 less, defaulted_attribute, until 2027-08-02",
	}},
	"gke-extended-support": {offers: []string{
		"google_container_cluster.shop gke_extended_period: min_master_version 1.32 to 1.36, USD 530.472 less, complete, until 2027-08-09",
		"google_container_cluster.stock gke_extended_period: min_master_version 1.33.5-gke.1080000 to 1.36, USD 530.472 less, complete, until 2027-08-09",
	}, unstated: 2},
	"hosts-reservations": {offers: []string{
		"aws_ebs_volume.plain ebs_gp2_to_gp3: type <nil> to gp3, iops <nil> to 3000, throughput <nil> to 128, USD 0.6828125 less, defaulted_attribute",
	}, unstated: 1},
	"instance-templates": {offers: []string{
		"aws_launch_template.older launch_template_gp2_to_gp3: block_device_mappings[0].ebs[0].volume_type gp2 to gp3, block_device_mappings[0].ebs[0].iops <nil> to 3000, block_device_mappings[0].ebs[0].throughput <nil> to 250, USD 15.1171875 less, complete",
		"aws_launch_template.older launch_template_previous_generation: instance_type m4.large to m5.large, USD 3.72 less, defaulted_attribute",
	}, unstated: 7},
	"nodes-typical": {offers: []string{
		"aws_launch_template.edge launch_template_gp2_to_gp3: block_device_mappings[0].ebs[0].volume_type gp2 to gp3, block_device_mappings[0].ebs[0].iops <nil> to 3000, block_device_mappings[0].ebs[0].throughput <nil> to 128, USD 2.8153125 less, complete",
	}},
	"rds-istanbul": {offers: []string{
		"aws_db_instance.local rds_postgres_extended_support: engine_version 13.20 to 15, USD 193.44 less, defaulted_attribute, until 2028-03-01",
	}},
	"rds-notes": {offers: []string{
		"aws_db_instance.ending rds_postgres_extended_support: engine_version 11.22 to 15, USD 297.6 less, defaulted_attribute, until 2028-03-01",
	}},
	"rds-typical": {offers: []string{
		"aws_db_instance.billing rds_postgres_extended_support: engine_version 13.20 to 15, USD 148.8 less, defaulted_attribute, until 2028-03-01",
		"aws_db_instance.legacy rds_postgres_extended_support: engine_version 11.22 to 15, USD 595.2 less, defaulted_attribute, until 2028-03-01",
		"aws_db_instance.orders rds_mysql_extended_support: engine_version 8.0.40 to 8.4, USD 297.6 less, defaulted_attribute, until 2029-08-01",
	}},
	"rds-unknowns": {offers: []string{
		"aws_db_instance.primary rds_postgres_extended_support: engine_version 13.20 to 15, USD 148.8 less, defaulted_attribute, until 2028-03-01",
	}, unstated: 4},
	"search-minimal": {offers: []string{
		"aws_elasticsearch_domain.older elasticsearch_gp2_to_gp3: ebs_options[0].volume_type gp2 to gp3, ebs_options[0].iops <nil> to 3000, ebs_options[0].throughput <nil> to 128, USD 0.13 less, complete",
	}},
	"search-typical": {offers: []string{
		"aws_elasticsearch_domain.archive elasticsearch_extended_support: elasticsearch_version 6.3 to 6.8, USD 900.24 less, complete, until 2027-11-07",
		"aws_opensearch_domain.old opensearch_extended_support: engine_version Elasticsearch_7.4 to Elasticsearch_7.10, USD 1243.968 less, complete, until 2027-11-07",
		"aws_opensearch_domain.old opensearch_gp2_to_gp3: ebs_options[0].volume_type gp2 to gp3, ebs_options[0].iops <nil> to 3000, ebs_options[0].throughput <nil> to 128, USD 3.46 less, complete",
	}, unstated: 1},
	"sql-old-versions": {offers: []string{
		"google_sql_database_instance.ledger cloud_sql_postgres_extended_support: database_version POSTGRES_9_6 to POSTGRES_15, USD 88.2384 less, complete, until 2028-02-01",
		"google_sql_database_instance.orders cloud_sql_postgres_extended_support: database_version POSTGRES_12 to POSTGRES_15, USD 359.5008 less, complete, until 2028-02-01",
		"google_sql_database_instance.shop cloud_sql_mysql_extended_support: database_version MYSQL_5_7 to MYSQL_8_4, USD 343.1328 less, complete",
		"google_sql_database_instance.stock cloud_sql_postgres_extended_support: database_version POSTGRES_13 to POSTGRES_15, USD 1411.8144 less, complete, until 2028-02-01",
	}},
	"unknowns": {offers: []string{
		"aws_ebs_volume.logs ebs_gp2_to_gp3: type <nil> to gp3, iops <nil> to 3000, throughput <nil> to 250, USD 15.1171875 less, defaulted_attribute",
		"aws_instance.worker ec2_root_gp2_to_gp3: root_block_device[0].volume_type gp2 to gp3, root_block_device[0].iops <nil> to 3000, root_block_device[0].throughput <nil> to 128, USD 0.2828125 less, defaulted_attribute",
	}},
}

// offerLine writes an offer as offered has it.
func offerLine(offer CheaperOffer) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s:", offer.Address, offer.Rule)
	for _, setting := range offer.Settings {
		fmt.Fprintf(&b, " %s %v to %v,", setting.Path, setting.From, setting.To)
	}
	fmt.Fprintf(&b, " USD %s less, %s", offer.Less, offer.Quality)
	if !offer.Until.IsZero() {
		fmt.Fprintf(&b, ", until %s", offer.Until.Format("2006-01-02"))
	}
	if offer.Runs {
		b.WriteString(", already runs")
	}
	return b.String()
}

// cheaper answers the offers for a plan, and their lines.
func cheaper(t *testing.T, o Options) (CheaperOffers, []string) {
	t.Helper()
	result, err := Run(o)
	if err != nil {
		t.Fatal(err)
	}
	found, err := result.Cheaper(o)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, offer := range found.Offers {
		if offer.Less.Sign() <= 0 {
			t.Errorf("%s of %s costs USD %s less, which is no offer", offer.Rule, offer.Address, offer.Less)
		}
		lines = append(lines, offerLine(offer))
	}
	return found, lines
}

func TestTheGoldenPlansGetTheOffersOfTheRules(t *testing.T) {
	f := newFixture(t)
	eachGolden(t, func(t *testing.T, dir string) {
		o := optionsOf(t, f, readDocument(t, dir), estimatetest.At)
		found, lines := cheaper(t, o)
		want := offered[filepath.Base(dir)]
		if !slices.Equal(lines, want.offers) {
			t.Errorf("offers\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want.offers, "\n"))
		}
		if len(want.offers) > 0 && found.Unknown != want.unstated {
			t.Errorf("%d resources leave a value out, want %d", found.Unknown, want.unstated)
		}
	})
}

// rulesByName are the rules the program carries.
func rulesByName(t *testing.T) map[string]mapping.Cheaper {
	t.Helper()
	rules, err := mapping.ReadCheaper(mappings.Files)
	if err != nil {
		t.Fatal(err)
	}
	named := map[string]mapping.Cheaper{}
	for _, rule := range rules {
		named[rule.Name] = rule
	}
	return named
}

func TestEveryRuleHasAGoldenPlanItMakesAnOfferOn(t *testing.T) {
	left := rulesByName(t)
	for _, golden := range offered {
		for _, line := range golden.offers {
			rule, _, _ := strings.Cut(strings.Fields(line)[1], ":")
			delete(left, rule)
		}
	}
	if len(left) > 0 {
		t.Errorf("no golden plan gets an offer from %s", strings.Join(slices.Sorted(maps.Keys(left)), ", "))
	}
}

var ruleReads = regexp.MustCompile(`\battr\("([^"]+)"`)

// TestAnUnstatedValueLeavesTheOfferOut makes each value a rule reads one the
// plan knows only after apply, and then a sensitive one: the rule makes no
// offer, and the resource is counted.
func TestAnUnstatedValueLeavesTheOfferOut(t *testing.T) {
	f := newFixture(t)
	rules := rulesByName(t)
	for golden, want := range offered {
		if strings.HasPrefix(golden, "cfn-") {
			continue // A change set has no marks like a plan's.
		}
		t.Run(golden, func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join("testdata", "plans", golden)
			for _, line := range want.offers {
				address, rest, _ := strings.Cut(line, " ")
				name, _, _ := strings.Cut(rest, ":")
				rule := rules[name]
				texts := []string{rule.When}
				paths := []string{rule.Set[0].Path}
				for _, set := range rule.Set {
					texts = append(texts, set.To)
				}
				for _, match := range ruleReads.FindAllStringSubmatch(strings.Join(texts, " "), -1) {
					paths = append(paths, match[1])
				}
				slices.Sort(paths)
				for _, path := range slices.Compact(paths) {
					// The rule asks for the tenancy only of an instance whose
					// configuration sets one, or sets the block that holds it.
					block, _, _ := strings.Cut(path, "[0]")
					if strings.Contains(rule.When, `!configured("`+block+`")`) {
						continue
					}
					for _, mark := range []string{"after_unknown", "after_sensitive"} {
						doc := readDocument(t, dir)
						markAt(t, doc, address, path, mark)
						found, lines := cheaper(t, optionsOf(t, f, doc, estimatetest.At))
						if slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, address+" "+name+":") }) {
							t.Errorf("%s offers %s other settings with %s in %s", name, address, path, mark)
						}
						if found.Unknown == 0 {
							t.Errorf("%s of %s: no resource is counted with %s in %s", name, address, path, mark)
						}
					}
				}
			}
		})
	}
}

// TestOnlyATypeLeftOutIsReadAsGp2: AWS makes a volume with no type gp2, and
// a type the plan cannot tell may be any.
func TestOnlyATypeLeftOutIsReadAsGp2(t *testing.T) {
	f := newFixture(t)
	for _, mark := range []string{"after_unknown", "after_sensitive"} {
		doc := readDocument(t, filepath.Join("testdata", "plans", "cheaper-settings"))
		markAt(t, doc, "aws_ebs_volume.scratch", "type", mark)
		found, lines := cheaper(t, optionsOf(t, f, doc, estimatetest.At))
		if text := strings.Join(lines, "\n"); strings.Contains(text, "aws_ebs_volume.scratch ") || !strings.Contains(text, "aws_ebs_volume.plain ") {
			t.Errorf("%s: offers\n%s\nwant one of plain and none of scratch", mark, text)
		}
		if found.Unknown != 1 {
			t.Errorf("%s: %d resources leave a value out, want 1", mark, found.Unknown)
		}
	}
}

// TestPremiumV3TakesThePlaceOfEachOlderSize prices one plan by its size and
// system. The fixture has Premium v3 above Standard on Windows, as Azure does.
func TestPremiumV3TakesThePlaceOfEachOlderSize(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct {
		size, system string
		runs         bool
		want         string
	}{
		{"S1", "Linux", false, "sku_name S1 to P0v3, USD 71.424 less"},
		{"P1v2", "Linux", false, "sku_name P1v2 to P0v3, USD 139.872 less"},
		{"P1v2", "Linux", true, ""},
		{"S1", "Windows", false, ""},
		{"P1v3", "Linux", false, ""},
		{"B1", "Linux", false, ""},
	} {
		doc := readDocument(t, filepath.Join("testdata", "plans", "az-plan-typical"))
		after := afterOf(t, doc, "azurerm_service_plan.shop")
		after["sku_name"], after["os_type"] = c.size, c.system
		if c.runs {
			for _, resource := range doc.changes() {
				if resource["address"] == "azurerm_service_plan.shop" {
					change := resource["change"].(map[string]any)
					before := maps.Clone(after)
					before["worker_count"] = 1
					change["actions"], change["before"] = []any{"update"}, before
				}
			}
		}
		_, lines := cheaper(t, optionsOf(t, f, doc, estimatetest.At))
		got := ""
		for _, line := range lines {
			if strings.HasPrefix(line, "azurerm_service_plan.shop ") {
				got = line
			}
		}
		if (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s on %s, running %t: %q, want %q", c.size, c.system, c.runs, got, c.want)
		}
	}
}

// TestGravitonIsOfferedWhereTheVersionRunsOnIt changes the class or the version
// of one database, or makes it from another with no version of its own. AWS's
// tables name the versions.
func TestGravitonIsOfferedWhereTheVersionRunsOnIt(t *testing.T) {
	f := newFixture(t)
	const single, aurora = "aws_db_instance.stock", "aws_rds_cluster_instance.shop"
	for _, c := range []struct {
		address string
		set     map[string]any
		offered bool
	}{
		{single, map[string]any{"engine_version": "16"}, true},
		{single, map[string]any{"engine_version": "12.7"}, true},
		{single, map[string]any{"engine_version": "12.22-rds.20250508"}, true},
		{single, map[string]any{"engine_version": "12.6"}, false},
		{single, map[string]any{"engine_version": "11.22"}, false},
		{single, map[string]any{"engine_version": nil}, true},
		{single, map[string]any{"engine_version": nil, "replicate_source_db": "arn:aws:rds:eu-central-1:123456789012:db:other"}, false},
		{single, map[string]any{"engine_version": nil, "snapshot_identifier": "before"}, false},
		{single, map[string]any{"instance_class": "db.m5.24xlarge"}, false},
		{single, map[string]any{"instance_class": "db.m5d.large"}, false},
		{single, map[string]any{"instance_class": "db.m6i.large"}, false},
		{single, map[string]any{"engine": "oracle-se2", "engine_version": "19"}, false},
		{aurora, map[string]any{"engine_version": "13.3"}, true},
		{aurora, map[string]any{"engine_version": "17.3"}, false},
		{aurora, map[string]any{"engine_version": "11.21"}, false},
		{aurora, map[string]any{"instance_class": "db.r5.24xlarge"}, false},
	} {
		doc := readDocument(t, filepath.Join("testdata", "plans", "cheaper-settings"))
		after := afterOf(t, doc, c.address)
		for path, value := range c.set {
			after[path] = value
			configure(t, doc, c.address, path, value)
		}
		_, lines := cheaper(t, optionsOf(t, f, doc, estimatetest.At))
		if got := slices.ContainsFunc(lines, func(line string) bool {
			return strings.HasPrefix(line, c.address+" ") && strings.Contains(line, "_to_graviton:")
		}); got != c.offered {
			t.Errorf("%s with %v: offered %t, want %t", c.address, c.set, got, c.offered)
		}
	}
}

// TestGravitonIsOfferedByTheClustersVersion changes the cluster of a DocumentDB
// or a Neptune instance, which states the version its instances run.
func TestGravitonIsOfferedByTheClustersVersion(t *testing.T) {
	f := newFixture(t)
	const (
		orders, ordersCluster = "aws_docdb_cluster_instance.orders", "aws_docdb_cluster.orders"
		links, linksCluster   = "aws_neptune_cluster_instance.links", "aws_neptune_cluster.links"
	)
	for _, c := range []struct {
		instance, changed string
		set               map[string]any
		offered           bool
	}{
		{orders, ordersCluster, map[string]any{"engine_version": "4.0.0"}, true},
		{orders, ordersCluster, map[string]any{"engine_version": "8.0.0"}, true},
		{orders, ordersCluster, map[string]any{"engine_version": "3.6.0"}, false},
		{orders, ordersCluster, map[string]any{"engine_version": nil}, true},
		{orders, ordersCluster, map[string]any{"engine_version": nil, "snapshot_identifier": "before"}, false},
		{orders, ordersCluster, map[string]any{"engine_version": nil, "restore_to_point_in_time": []any{map[string]any{"source_cluster_identifier": "old"}}}, false},
		{orders, ordersCluster, map[string]any{"global_cluster_identifier": "world"}, false},
		{orders, orders, map[string]any{"instance_class": "db.r4.large"}, false},
		{orders, orders, map[string]any{"instance_class": "db.r5.24xlarge"}, false},
		{links, linksCluster, map[string]any{}, true},
		{links, linksCluster, map[string]any{"engine_version": "1.4.5.0"}, true},
		{links, linksCluster, map[string]any{"engine_version": "1.0.5.1"}, false},
		{links, linksCluster, map[string]any{"snapshot_identifier": "before"}, false},
		{links, links, map[string]any{"instance_class": "db.r5d.large"}, false},
	} {
		doc := readDocument(t, filepath.Join("testdata", "plans", "cheaper-settings-clusters"))
		after := afterOf(t, doc, c.changed)
		for path, value := range c.set {
			// The provider chooses what the configuration leaves out.
			markAt(t, doc, c.changed, path, "after_unknown")
			if value != nil {
				after[path] = value
				unmarkAt(t, doc, c.changed, path)
			}
			configure(t, doc, c.changed, path, value)
		}
		_, lines := cheaper(t, optionsOf(t, f, doc, estimatetest.At))
		if got := slices.ContainsFunc(lines, func(line string) bool {
			return strings.HasPrefix(line, c.instance+" ") && strings.Contains(line, "_to_graviton:")
		}); got != c.offered {
			t.Errorf("%s with %v on %s: offered %t, want %t", c.instance, c.set, c.changed, got, c.offered)
		}
	}
}

// TestEachEngineRunsOnGravitonFromAVersion holds the rules' own expressions to
// the versions AWS lists, with no price in the way.
func TestEachEngineRunsOnGravitonFromAVersion(t *testing.T) {
	rules := rulesByName(t)
	for _, c := range []struct {
		rule, database string
		runs           bool
	}{
		{"rds_to_graviton", "mysql 8.0.40", true},
		{"rds_to_graviton", "mysql 8.4", true},
		{"rds_to_graviton", "mysql 5.7.44", false},
		{"rds_to_graviton", "mariadb 10.4.13", true},
		{"rds_to_graviton", "mariadb 10.3.39", false},
		{"rds_to_graviton", "mariadb 11.8.3", true},
		{"rds_to_graviton", "mariadb 11.5.2", false},
		{"rds_to_graviton", "postgres 17.6", true},
		{"rds_to_graviton", "postgres 10.23", false},
		{"aurora_to_graviton", "aurora-mysql 8.0.mysql_aurora.3.08.0", true},
		{"aurora_to_graviton", "aurora-mysql 5.7.mysql_aurora.2.12.4", true},
		{"aurora_to_graviton", "aurora-postgresql 12.7", false},
		{"aurora_to_graviton", "aurora-postgresql 14.10", true},
		{"aurora_to_graviton", "aurora-postgresql latest", false},
	} {
		// The last pattern of the rule is the one of the versions.
		patterns := regexp.MustCompile(`matches\("([^"]+)"\)`).FindAllStringSubmatch(rules[c.rule].When, -1)
		if got := regexp.MustCompile(patterns[len(patterns)-1][1]).MatchString(c.database); got != c.runs {
			t.Errorf("%s on %s: %t, want %t", c.rule, c.database, got, c.runs)
		}
	}
}

// configure states path in the configuration of one resource, and takes it out
// for a nil value.
func configure(t *testing.T, doc document, address, path string, value any) {
	t.Helper()
	root := doc["configuration"].(map[string]any)["root_module"].(map[string]any)
	for _, one := range root["resources"].([]any) {
		if resource := one.(map[string]any); resource["address"] == address {
			expressions := resource["expressions"].(map[string]any)
			delete(expressions, path)
			if value != nil {
				expressions[path] = map[string]any{"constant_value": value}
			}
			return
		}
	}
	t.Fatalf("the configuration has no %s", address)
}

// TestPremiumSSDV2IsOfferedWhereNothingIsLost changes the disk, or how a
// machine takes it. The amounts hold the IOPS and the throughput of the size.
func TestPremiumSSDV2IsOfferedWhereNothingIsLost(t *testing.T) {
	f := newFixture(t)
	const (
		disk     = `azurerm_managed_disk.journal["journal"]`
		attached = `azurerm_virtual_machine_data_disk_attachment.journal["journal"]`
	)
	for _, c := range []struct {
		address, path string
		to            any
		want          string
	}{
		{disk, "disk_size_gb", json.Number("1024"), "disk_iops_read_write <nil> to 5000, disk_mbps_read_write <nil> to 200, logical_sector_size <nil> to 512, USD 48.4450112 less"},
		{disk, "disk_size_gb", json.Number("2048"), "disk_iops_read_write <nil> to 7500, disk_mbps_read_write <nil> to 250,"},
		{disk, "disk_size_gb", json.Number("8"), ""},
		{disk, "zone", nil, ""},
		{disk, "tier", "P30", ""},
		{disk, "max_shares", json.Number("2"), ""},
		{disk, "on_demand_bursting_enabled", true, ""},
		{disk, "on_demand_bursting_enabled", false, "USD 5.902688 less"},
		{disk, "performance_plus_enabled", true, ""},
		{disk, "create_option", "Copy", ""},
		{disk, "storage_account_type", "Premium_ZRS", ""},
		{attached, "caching", "ReadOnly", ""},
		{attached, "write_accelerator_enabled", true, ""},
	} {
		doc := readDocument(t, filepath.Join("testdata", "plans", "az-disk-typical"))
		afterOf(t, doc, c.address)[c.path] = c.to
		block, _, _ := strings.Cut(c.address, "[")
		configure(t, doc, block, c.path, c.to)
		_, lines := cheaper(t, optionsOf(t, f, doc, estimatetest.At))
		got := ""
		for _, line := range lines {
			if strings.HasPrefix(line, disk+" ") {
				got = line
			}
		}
		if (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s %s %v: %q, want %q", c.address, c.path, c.to, got, c.want)
		}
	}
	doc := readDocument(t, filepath.Join("testdata", "plans", "az-disk-typical"))
	markAt(t, doc, attached, "caching", "after_unknown")
	if found, lines := cheaper(t, optionsOf(t, f, doc, estimatetest.At)); len(lines) > 0 || found.Unknown != 1 {
		t.Errorf("a caching not known until apply: %q, and %d resources leave a value out", lines, found.Unknown)
	}
}

// TestAPayerDecidesWhetherItsClusterGetsAnOffer changes one instance of the
// Aurora cluster that two instances pay for.
func TestAPayerDecidesWhetherItsClusterGetsAnOffer(t *testing.T) {
	f := newFixture(t)
	const (
		offer  = "aws_rds_cluster.ledger aurora_postgres_extended_support:"
		reader = "aws_rds_cluster_instance.reader"
		writer = "aws_rds_cluster_instance.writer"
	)
	set := func(address, path string, value any) func(*testing.T, document) {
		return func(t *testing.T, doc document) { afterOf(t, doc, address)[path] = value }
	}
	mark := func(address, path, mark string) func(*testing.T, document) {
		return func(t *testing.T, doc document) { markAt(t, doc, address, path, mark) }
	}
	for _, c := range []struct {
		name    string
		change  func(*testing.T, document)
		less    string
		unknown int
	}{
		{"as planned", func(*testing.T, document) {}, "297.6", 2},
		{"a class the newer version does not run on", set(reader, "instance_class", "db.r4.large"), "", 2},
		{"a class not known", mark(writer, "instance_class", "after_unknown"), "", 4},
		{"a sensitive class", mark(writer, "instance_class", "after_sensitive"), "", 4},
		{"a repeated version not known", mark(writer, "engine_version", "after_unknown"), "", 2},
		{"the cluster in a global database", set("aws_rds_cluster.ledger", "global_cluster_identifier", "world"), "", 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			doc := readDocument(t, filepath.Join("testdata", "plans", "cheaper-settings-payers"))
			c.change(t, doc)
			found, lines := cheaper(t, optionsOf(t, f, doc, estimatetest.At))
			n := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, offer) })
			switch {
			case c.less == "" && n >= 0:
				t.Errorf("offers %s", lines[n])
			case c.less != "" && (n < 0 || !strings.Contains(lines[n], "USD "+c.less+" less")):
				t.Errorf("the offers are %q, want one of %s less", lines, c.less)
			}
			if found.Unknown != c.unknown {
				t.Errorf("%d resources leave a value out, want %d", found.Unknown, c.unknown)
			}
		})
	}
}

// afterOf is what the plan makes of one resource.
func afterOf(t *testing.T, doc document, address string) map[string]any {
	t.Helper()
	for _, resource := range doc.changes() {
		if resource["address"] == address {
			return resource["change"].(map[string]any)["after"].(map[string]any)
		}
	}
	t.Fatalf("the plan has no %s", address)
	return nil
}

// unmarkAt makes the value at path of one resource known.
func unmarkAt(t *testing.T, doc document, address, path string) {
	t.Helper()
	for _, resource := range doc.changes() {
		if resource["address"] == address {
			delete(resource["change"].(map[string]any)["after_unknown"].(map[string]any), path)
		}
	}
}

// markAt marks the value at path of one resource in after_unknown, which takes
// it out of after, or in after_sensitive.
func markAt(t *testing.T, doc document, address, path, mark string) {
	t.Helper()
	for _, resource := range doc.changes() {
		if resource["address"] != address {
			continue
		}
		change := resource["change"].(map[string]any)
		steps := strings.Split(strings.ReplaceAll(path, "[0]", ""), ".")
		after := change["after"].(map[string]any)
		marks, is := change[mark].(map[string]any)
		if !is {
			marks = map[string]any{}
			change[mark] = marks
		}
		for _, step := range steps[:len(steps)-1] {
			after = after[step].([]any)[0].(map[string]any)
			under, is := marks[step].([]any)
			if !is {
				under = []any{map[string]any{}}
				marks[step] = under
			}
			marks = under[0].(map[string]any)
		}
		marks[steps[len(steps)-1]] = true
		if mark == "after_unknown" {
			delete(after, steps[len(steps)-1])
		}
		return
	}
	t.Fatalf("the plan has no %s", address)
}

// TestTheOffersNameTheSettingsAsTheResourceIsWritten reads plans of the other
// forms, each with one word changed so that a rule has something to offer.
func TestTheOffersNameTheSettingsAsTheResourceIsWritten(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct {
		golden, old, with string
		want              []string
	}{
		{"cfn-changes", `gp3`, `gp2`, []string{
			"site/Data ebs_gp2_to_gp3: Properties.VolumeType gp2 to gp3, Properties.Iops <nil> to 3000, Properties.Throughput <nil> to 128, USD 0.8828125 less, complete",
			"site/Jobs/Worker ec2_root_gp2_to_gp3: Properties.BlockDeviceMappings[0].Ebs.VolumeType gp2 to gp3, Properties.BlockDeviceMappings[0].Ebs.Iops <nil> to 3000, Properties.BlockDeviceMappings[0].Ebs.Throughput <nil> to 128, USD 0.8828125 less, complete",
		}},
		// The root volume stands second in the template, and the other first.
		{"cfn-first", `{\"DeviceName\":\"/dev/xvda\",\"Ebs\":{\"VolumeType\":\"gp3\",\"VolumeSize\":\"50\"}}`,
			`{\"DeviceName\":\"/dev/sdf\",\"Ebs\":{\"VolumeType\":\"gp2\",\"VolumeSize\":\"1200\"}},{\"DeviceName\":\"/dev/xvda\",\"Ebs\":{\"VolumeType\":\"gp2\",\"VolumeSize\":\"50\"}}`, []string{
				"shop/Web ec2_disk_gp2_to_gp3: Properties.BlockDeviceMappings[0].Ebs.VolumeType gp2 to gp3, Properties.BlockDeviceMappings[0].Ebs.Iops <nil> to 3600, Properties.BlockDeviceMappings[0].Ebs.Throughput <nil> to 250, USD 16.1171875 less, defaulted_attribute",
				"shop/Web ec2_root_gp2_to_gp3: Properties.BlockDeviceMappings[1].Ebs.VolumeType gp2 to gp3, Properties.BlockDeviceMappings[1].Ebs.Iops <nil> to 3000, Properties.BlockDeviceMappings[1].Ebs.Throughput <nil> to 128, USD 0.8828125 less, defaulted_attribute",
			}},
		{"pulumi-shop", `"gp3"`, `"gp2"`, []string{
			"aws:ebs:Volume::data ebs_gp2_to_gp3: type gp2 to gp3, iops <nil> to 3000, throughput <nil> to 250, USD 1.1171875 less, complete",
			"aws:ec2:Instance::hidden ec2_root_gp2_to_gp3: rootBlockDevice.volumeType gp2 to gp3, rootBlockDevice.iops <nil> to 3000, rootBlockDevice.throughput <nil> to 128, USD 0.2828125 less, defaulted_attribute",
			"aws:ec2:Instance::server ec2_root_gp2_to_gp3: rootBlockDevice.volumeType gp2 to gp3, rootBlockDevice.iops <nil> to 3000, rootBlockDevice.throughput <nil> to 128, USD 0.2828125 less, defaulted_attribute",
			"aws:ec2:Instance::spare ec2_root_gp2_to_gp3: rootBlockDevice.volumeType gp2 to gp3, rootBlockDevice.iops <nil> to 3000, rootBlockDevice.throughput <nil> to 128, USD 0.2828125 less, defaulted_attribute",
			"shop:web:Service$aws:ec2:Instance::server ec2_root_gp2_to_gp3: rootBlockDevice.volumeType gp2 to gp3, rootBlockDevice.iops <nil> to 3000, rootBlockDevice.throughput <nil> to 128, USD 0.2828125 less, complete, already runs",
		}},
		{"az-azapi-data", `"version":"17"`, `"version":"12"`, []string{
			"azapi_resource.postgres azure_postgresql_extended_support: body.properties.version 12 to 16, USD 419.3184 less, complete",
		}},
		{"az-azapi-data", `"version":"8.0.21"`, `"version":"5.7"`, []string{
			"azapi_resource.mysql azure_mysql_extended_support: body.properties.version 5.7 to 8.4, USD 195.9696 less, complete",
		}},
		{"az-azapi-apps", `"name":"P1V3"`, `"name":"P1v2"`, []string{
			"azapi_resource.site app_service_to_premium_v3: body.sku.name P1v2 to P0v3, USD 209.808 less, complete",
		}},
	} {
		t.Run(c.golden+" "+c.with, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", "plans", c.golden, "plan.json"))
			if err != nil {
				t.Fatal(err)
			}
			p, err := plan.Parse([]byte(strings.ReplaceAll(string(data), c.old, c.with)))
			if err != nil {
				t.Fatal(err)
			}
			_, lines := cheaper(t, Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At})
			if !slices.Equal(lines, c.want) {
				t.Errorf("offers\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}

// TestAStackThatWouldReplaceTheRunningResourceGetsNoOffer: CloudFormation
// replaces an instance whose root volume takes another type, where Terraform
// changes the volume in place.
func TestAStackThatWouldReplaceTheRunningResourceGetsNoOffer(t *testing.T) {
	f := newFixture(t)
	data, err := os.ReadFile(filepath.Join("testdata", "plans", "cfn-changes", "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	const added = `"Action": "Add",
    "LogicalResourceId": "Worker",`
	text := strings.ReplaceAll(string(data), "gp3", "gp2")
	if !strings.Contains(text, added) {
		t.Fatal("the change set does not add Worker")
	}
	p, err := plan.Parse([]byte(strings.Replace(text, added, strings.Replace(added, `"Add",`, `"Modify", "Replacement": "False", "PhysicalResourceId": "i-0", "BeforeContext": "{\"Properties\":{}}",`, 1), 1)))
	if err != nil {
		t.Fatal(err)
	}
	_, lines := cheaper(t, Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At})
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "site/Data ebs_gp2_to_gp3") {
		t.Errorf("offers\n%s\nwant one, of site/Data", strings.Join(lines, "\n"))
	}
}

// TestGp3KeepsWhatGp2GivesAtEachSize: gp2 gives 128 MiB/s up to 170 GiB and
// 250 above, and 3 IOPS a GiB from 3,000 to 16,000.
func TestGp3KeepsWhatGp2GivesAtEachSize(t *testing.T) {
	f := newFixture(t)
	for size, want := range map[int]string{
		1:     "",
		6:     "USD 0.0028125 less",
		170:   "iops <nil> to 3000, throughput <nil> to 128, USD 3.2828125 less",
		171:   "",
		244:   "",
		245:   "iops <nil> to 3000, throughput <nil> to 250, USD 0.0171875 less",
		1000:  "iops <nil> to 3000, throughput <nil> to 250, USD 15.1171875 less",
		1001:  "iops <nil> to 3003, throughput <nil> to 250, USD 15.1221875 less",
		5333:  "iops <nil> to 15999, throughput <nil> to 250, USD 36.7821875 less",
		5334:  "iops <nil> to 16000, throughput <nil> to 250, USD 36.7971875 less",
		16384: "iops <nil> to 16000, throughput <nil> to 250, USD 257.7971875 less",
	} {
		doc := readDocument(t, filepath.Join("testdata", "plans", "cheaper-settings"))
		for _, resource := range doc.changes() {
			if resource["address"] == "aws_ebs_volume.scratch" {
				resource["change"].(map[string]any)["after"].(map[string]any)["size"] = size
			}
		}
		_, lines := cheaper(t, optionsOf(t, f, doc, estimatetest.At))
		got := ""
		for _, line := range lines {
			if strings.HasPrefix(line, "aws_ebs_volume.scratch ") {
				got = line
			}
		}
		if (got == "") != (want == "") || !strings.Contains(got, want) {
			t.Errorf("%d GiB: %q, want %q", size, got, want)
		}
	}
}
