package estimate

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// pays is a resource that runs on an old version: the plan it is in, what its
// state holds beside what the plan gives it, and the fee its bill has.
type pays struct {
	plan, address string
	state         map[string]any
	setting       string
	old           string
	pattern       string
	// ids are the ids the bill charges the fee under.
	ids []string
	// value is what a remedy gives the setting, empty when none does.
	value string
	// newer is a version with no fee, for a type whose setting has no value
	// to offer.
	newer string
	// through is the resource whose setting it is, when it is another's.
	through string
	at      time.Time
}

// oldVersions are one resource of each type whose fee for an old version the
// bill names.
func oldVersions() map[string]pays {
	const account = ":eu-central-1:123456789012:"
	arn := func(service, rest string) string { return "arn:aws:" + service + account + rest }
	azure := func(rest string) string {
		return "/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/example/providers/" + rest
	}
	return map[string]pays{
		"an EKS cluster": {
			plan: "eks-typical", address: "aws_eks_cluster.legacy", state: map[string]any{"arn": arn("eks", "cluster/legacy")},
			setting: "version", old: "1.34", value: "1.36", pattern: "AWS EKS Extended Support", ids: []string{arn("eks", "cluster/legacy")},
		},
		"a cache": {
			plan: "cache-typical", address: "aws_elasticache_cluster.site", state: map[string]any{"arn": arn("elasticache", "cluster:site")},
			setting: "engine_version", old: "5.0.6", value: "7.1", pattern: "AWS ElastiCache Extended Support", ids: []string{arn("elasticache", "cluster:site")},
		},
		"a cache of two nodes": {
			plan: "cache-typical", address: "aws_elasticache_replication_group.old",
			state:   map[string]any{"arn": arn("elasticache", "replicationgroup:old"), "member_clusters": []any{"old-001", "old-002"}},
			setting: "engine_version", old: "5.0.6", value: "7.1", pattern: "AWS ElastiCache Extended Support",
			ids: []string{arn("elasticache", "cluster:old-001"), arn("elasticache", "cluster:old-002")},
		},
		"a search domain": {
			plan: "search-typical", address: "aws_opensearch_domain.old", state: map[string]any{"arn": arn("es", "domain/old")},
			setting: "engine_version", old: "Elasticsearch_7.4", value: "Elasticsearch_7.10", pattern: "AWS OpenSearch Extended Support", ids: []string{arn("es", "domain/old")},
		},
		"a search domain whose major version has none in support": {
			plan: "search-typical", address: "aws_opensearch_domain.older", state: map[string]any{"arn": arn("es", "domain/older")},
			setting: "engine_version", old: "Elasticsearch_5.6", newer: "OpenSearch_3.1", pattern: "AWS OpenSearch Extended Support", ids: []string{arn("es", "domain/older")},
			at: time.Date(2027, time.December, 15, 12, 0, 0, 0, time.UTC),
		},
		"a search domain of the older type": {
			plan: "search-typical", address: "aws_elasticsearch_domain.archive", state: map[string]any{"arn": arn("es", "domain/archive")},
			setting: "elasticsearch_version", old: "6.3", value: "6.8", pattern: "AWS OpenSearch Extended Support", ids: []string{arn("es", "domain/archive")},
		},
		"a DocumentDB instance": {
			plan: "documentdb-typical", address: "aws_docdb_cluster_instance.old", state: map[string]any{"arn": arn("rds", "db:old"), "engine_version": "3.6.0"},
			setting: "engine_version", old: "3.6.0", newer: "5.0.0", through: "aws_docdb_cluster.old",
			pattern: "AWS DocumentDB Extended Support", ids: []string{arn("rds", "db:old")},
		},
		"an Aurora instance": {
			plan: "cluster-typical", address: "aws_rds_cluster_instance.ledger[0]", state: map[string]any{"arn": arn("rds", "db:ledger-0"), "engine_version": "13.18"},
			setting: "engine_version", old: "13.18", newer: "16.6", through: "aws_rds_cluster.ledger",
			pattern: "AWS RDS Extended Support", ids: []string{arn("rds", "db:ledger-0")},
		},
		"a Multi-AZ cluster": {
			plan: "cluster-typical", address: "aws_rds_cluster.events",
			state: map[string]any{
				"arn": arn("rds", "cluster:events"), "cluster_resource_id": "cluster-EVENTS",
				"cluster_members": []any{"events-1", "events-2", "events-3"},
			},
			setting: "engine_version", old: "13.20", value: "15", pattern: "AWS RDS Extended Support",
			ids: []string{arn("rds", "cluster:cluster-EVENTS"), arn("rds", "db:events-1"), arn("rds", "db:events-2"), arn("rds", "db:events-3")},
		},
		"a PostgreSQL server of Azure": {
			plan: "az-postgres-typical", address: "azurerm_postgresql_flexible_server.orders",
			state:   map[string]any{"id": azure("Microsoft.DBforPostgreSQL/flexibleServers/orders-db")},
			setting: "version", old: "12", value: "16", pattern: "Azure PostgreSQL Extended Support",
			ids: []string{azure("Microsoft.DBforPostgreSQL/flexibleServers/orders-db")},
		},
		"a MySQL server of Azure": {
			plan: "az-mysql-typical", address: "azurerm_mysql_flexible_server.shop",
			state:   map[string]any{"id": azure("Microsoft.DBforMySQL/flexibleServers/shop-mysql")},
			setting: "version", old: "5.7", value: "8.4", pattern: "Azure MySQL Extended Support",
			ids: []string{azure("Microsoft.DBforMySQL/flexibleServers/shop-mysql")},
		},
	}
}

// planned is the options of a plan that leaves every resource as it runs but
// for the one named: it changes that one's setting from one version to
// another by the actions given.
func (r pays) planned(t *testing.T, f fixture, before, after string, actions ...any) Options {
	t.Helper()
	doc := readDocument(t, filepath.Join("testdata", "plans", r.plan))
	changes := doc.changes()
	for _, change := range changes {
		body := change["change"].(map[string]any)
		is := maps.Clone(body["after"].(map[string]any))
		if change["address"] == r.address {
			maps.Copy(is, r.state)
			body["after_unknown"] = map[string]any{}
		}
		will := maps.Clone(is)
		body["actions"], body["before"], body["after"] = []any{"no-op"}, is, will
		if change["address"] != r.changed() {
			continue
		}
		is[r.setting], will[r.setting] = before, after
		body["actions"] = actions
	}
	p, err := plan.Parse(doc.with(changes))
	if err != nil {
		t.Fatal(err)
	}
	at := r.at
	if at.IsZero() {
		at = estimatetest.At
	}
	return Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: at}
}

// changed is the address of the resource whose setting the version is.
func (r pays) changed() string {
	if r.through != "" {
		return r.through
	}
	return r.address
}

// lasting is a version with no fee.
func (r pays) lasting() string {
	if r.value != "" {
		return r.value
	}
	return r.newer
}

// touched is what the plan does to the resource, none when it is not named,
// and how many the plan leaves as they are.
func (r pays) touched(t *testing.T, o Options) (named *Touched, unchanged int) {
	t.Helper()
	result, err := Run(o)
	if err != nil {
		t.Fatal(err)
	}
	touches, err := result.Touched(o, 200)
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range touches.Resources {
		if one.Address == r.address {
			named = &one
		}
	}
	return named, touches.Unchanged
}

// TestAnUpgradeEndsTheFeeOfEveryOldVersion: the bill of each type names its
// fee under the ids given, and the change that moves the version ends it.
func TestAnUpgradeEndsTheFeeOfEveryOldVersion(t *testing.T) {
	f := newFixture(t)
	for name, r := range oldVersions() {
		t.Run(name, func(t *testing.T) {
			named, _ := r.touched(t, r.planned(t, f, r.old, r.lasting(), "update"))
			if named == nil {
				t.Fatal("the plan does not touch it")
			}
			if !slices.Equal(named.BillIDs, r.ids) {
				t.Errorf("the bill charges it under %q, want %q", named.BillIDs, r.ids)
			}
			if len(named.Wastes) != 1 || named.Wastes[0].Pattern != r.pattern || named.Wastes[0].Change != WasteEnded {
				t.Errorf("%+v, want %s ended", named.Wastes, r.pattern)
			}
		})
	}
}

// TestAChangeThatKeepsTheFeeNamesTheSettingThatEndsIt: the value a remedy
// gives is the one the offer of a cheaper setting gives the same resource.
func TestAChangeThatKeepsTheFeeNamesTheSettingThatEndsIt(t *testing.T) {
	f := newFixture(t)
	for name, r := range oldVersions() {
		t.Run(name, func(t *testing.T) {
			o := r.planned(t, f, r.old, r.old, "update")
			named, _ := r.touched(t, o)
			if r.through != "" {
				if named != nil {
					t.Errorf("%+v, and the plan leaves the instance and its cost as they are", named)
				}
				return
			}
			if named == nil {
				t.Fatal("the plan does not touch it")
			}
			waste := named.Wastes[0]
			if waste.Change != WasteKept || waste.Repriced.Value != r.value || (waste.Repriced.Setting == r.setting) != (r.value != "") {
				t.Fatalf("%+v, want %s %q", waste, r.setting, r.value)
			}
			if r.value != "" && (waste.Repriced.Less == nil || waste.Repriced.Less.Sign() <= 0) {
				t.Errorf("%s %s costs %s less: %s", r.setting, r.value, written(waste.Repriced.Less), waste.Repriced.Reason)
			}
			result, err := Run(o)
			if err != nil {
				t.Fatal(err)
			}
			found, err := result.Cheaper(o)
			if err != nil {
				t.Fatal(err)
			}
			offered := ""
			for _, offer := range found.Offers {
				if offer.Address == r.address && strings.HasSuffix(offer.Rule, "_extended_support") {
					offered, _ = offer.Settings[0].To.(string)
				}
			}
			if offered != r.value {
				t.Errorf("the offer of a cheaper setting is %s %q, want %q", r.setting, offered, r.value)
			}
		})
	}
}

// TestAResourceWithNoFeeHasNoneToEnd: a version in standard support has no
// such cost before the change, whatever the change does.
func TestAResourceWithNoFeeHasNoneToEnd(t *testing.T) {
	f := newFixture(t)
	for name, r := range oldVersions() {
		t.Run(name, func(t *testing.T) {
			named, unchanged := r.touched(t, r.planned(t, f, r.lasting(), r.lasting(), "update"))
			switch {
			case r.through != "" && (named != nil || unchanged == 0):
				t.Errorf("%+v, and the plan leaves the instance as it is", named)
			case r.through == "" && (named == nil || named.Wastes[0].Change != WasteAbsent):
				t.Errorf("%+v, want no such cost", named)
			}
		})
	}
}

// TestAnUpgradeInABicepFileEndsTheFee: a what-if names the server by the id
// the bill writes, so a Bicep file's upgrade ends the fee as a plan's does.
func TestAnUpgradeInABicepFileEndsTheFee(t *testing.T) {
	f := newFixture(t)
	const id = "/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/example/providers/Microsoft.DBforPostgreSQL/flexibleServers/orders-db"
	server := func(version string) string {
		return `{"apiVersion": "2024-08-01", "id": "` + id + `", "type": "Microsoft.DBforPostgreSQL/flexibleServers", "name": "orders-db", "resourceGroup": "example",
  "location": "westeurope", "sku": {"name": "Standard_D4ds_v5", "tier": "GeneralPurpose"},
  "properties": {"version": "` + version + `", "storage": {"storageSizeGB": 128, "autoGrow": "Disabled"}, "highAvailability": {"mode": "Disabled"}}}`
	}
	for _, c := range []struct {
		to    string
		want  WasteChange
		value string
	}{{"16", WasteEnded, ""}, {"12", WasteKept, "16"}} {
		p, err := plan.Parse([]byte(`{"status": "Succeeded", "changes": [{"resourceId": "` + id + `", "changeType": "Modify", "before": ` + server("12") + `, "after": ` + server(c.to) + `, "delta": []}]}`))
		if err != nil {
			t.Fatal(err)
		}
		o := Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At}
		result, err := Run(o)
		if err != nil {
			t.Fatal(err)
		}
		touches, err := result.Touched(o, 200)
		if err != nil {
			t.Fatal(err)
		}
		if len(touches.Resources) != 1 || !slices.Equal(touches.Resources[0].BillIDs, []string{id}) {
			t.Fatalf("%+v", touches)
		}
		if waste := touches.Resources[0].Wastes[0]; waste.Pattern != "Azure PostgreSQL Extended Support" || waste.Change != c.want || waste.Repriced.Value != c.value {
			t.Errorf("to version %s: %+v", c.to, waste)
		}
	}
}

// TestAnUpgradeOfAPulumiClusterEndsTheFeeOfItsInstances: the state of an
// instance holds the version its cluster gave it, which no program states, so
// the upgrade of the cluster moves it with either provider. A version that
// leaves a program of aws-native is a default, and the instance says so.
func TestAnUpgradeOfAPulumiClusterEndsTheFeeOfItsInstances(t *testing.T) {
	f := newFixture(t)
	const (
		classic = `{"config": {"aws:region": "eu-central-1"}, "steps": [
			{"op": "update", "urn": "urn:pulumi:p::s::aws:rds/cluster:Cluster::c",
				"oldState": {"custom": true, "type": "aws:rds/cluster:Cluster", "id": "ledger", "inputs": {"engine": "aurora-postgresql", "engineVersion": "13.18"}, "outputs": {"engine": "aurora-postgresql", "engineVersion": "13.18"}},
				"newState": {"custom": true, "type": "aws:rds/cluster:Cluster", "inputs": {"engine": "aurora-postgresql"%s}}},
			{"op": "same", "urn": "urn:pulumi:p::s::aws:rds/clusterInstance:ClusterInstance::i",
				"oldState": %[2]s, "newState": %[2]s}], "changeSummary": {"update": 1, "same": 1}}`
		instance = `{"custom": true, "type": "aws:rds/clusterInstance:ClusterInstance", "id": "ledger-0",
			"inputs": {"clusterIdentifier": "ledger", "engine": "aurora-postgresql", "instanceClass": "db.r6g.large"},
			"outputs": {"clusterIdentifier": "ledger", "engine": "aurora-postgresql", "instanceClass": "db.r6g.large", "engineVersion": "13.18"},
			"propertyDependencies": {"clusterIdentifier": ["urn:pulumi:p::s::aws:rds/cluster:Cluster::c"]}}`
	)
	native := strings.NewReplacer("aws:rds/cluster:Cluster", "aws-native:rds:DbCluster", "aws:rds/clusterInstance:ClusterInstance", "aws-native:rds:DbInstance",
		"aws:region", "aws-native:region", "clusterIdentifier", "dbClusterIdentifier", "instanceClass", "dbInstanceClass")
	const upgraded = `, "engineVersion": "16.6"`
	for name, c := range map[string]struct {
		form   *strings.Replacer
		to     string
		kept   bool
		reason string
	}{
		"aws, upgraded":        {form: strings.NewReplacer(), to: upgraded},
		"aws, taken out":       {form: strings.NewReplacer(), kept: true},
		"aws-native, upgraded": {form: native, to: upgraded},
		"aws-native, taken out": {form: native,
			reason: "the change takes out engineVersion of the aws-native:rds:DbCluster that dbClusterIdentifier refers to, so a default stands in for it"},
	} {
		t.Run(name, func(t *testing.T) {
			result := estimateOf(t, f, []byte(c.form.Replace(fmt.Sprintf(classic, c.to, instance))), &usage.File{})
			n := slices.IndexFunc(result.Resources, func(r Resource) bool { return strings.HasSuffix(r.Address, "::i") })
			if n < 0 {
				t.Fatalf("%+v", result.Resources)
			}
			fee := []string{"extended support"}
			if r := result.Resources[n]; !r.held(fee) || holds(r, fee) != c.kept || r.loses(fee) != (c.reason != "") {
				t.Errorf("before %+v, after %+v", r.Before, r.After)
			} else if c.reason != "" && !slices.Contains(r.After[0].Reasons, c.reason) {
				t.Errorf("the reasons are %q", r.After[0].Reasons)
			}
		})
	}
}
