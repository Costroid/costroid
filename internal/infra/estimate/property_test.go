package estimate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// document is a golden plan as JSON, to make other plans from.
type document map[string]any

func readDocument(t *testing.T, dir string) document {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	return documentOf(t, data)
}

func documentOf(t *testing.T, data []byte) document {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var doc document
	if err := decoder.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if doc.ofStack() || doc.ofPreview() {
		doc[restOfFile] = data[decoder.InputOffset():]
	}
	return doc
}

// restOfFile is the key of what follows the first value of a file: the template
// of a change set and other change sets, or the previews of other stacks.
const restOfFile = "rest of the file"

// ofStack says the document is a CloudFormation change set.
func (d document) ofStack() bool { return d["StackId"] != nil }

// ofPreview says the document is what pulumi preview answers.
func (d document) ofPreview() bool { return d["steps"] != nil }

func (d document) changes() []map[string]any {
	list, _ := d["resource_changes"].([]any)
	if d.ofStack() {
		list, _ = d["Changes"].([]any)
	} else if d.ofPreview() {
		list, _ = d["steps"].([]any)
	} else if d.ofWhatIf() {
		if list, _ = d["changes"].([]any); list == nil {
			list = d["properties"].(map[string]any)["changes"].([]any)
		}
	}
	var out []map[string]any
	for _, change := range list {
		out = append(out, change.(map[string]any))
	}
	return out
}

// ofWhatIf says the plan is the result of Azure's what-if.
func (d document) ofWhatIf() bool {
	return d["format_version"] == nil && !d.ofStack() && !d.ofPreview()
}

// replicated answers the addresses of the root module's read replicas and
// the sources they refer to.
func (d document) replicated() map[string]bool {
	out := map[string]bool{}
	configuration, _ := d["configuration"].(map[string]any)
	root, _ := configuration["root_module"].(map[string]any)
	resources, _ := root["resources"].([]any)
	for _, resource := range resources {
		r := resource.(map[string]any)
		expressions, _ := r["expressions"].(map[string]any)
		source, _ := expressions["replicate_source_db"].(map[string]any)
		references, _ := source["references"].([]any)
		for _, reference := range references {
			out[r["address"].(string)] = true
			parts := strings.Split(reference.(string), ".")
			if len(parts) >= 2 {
				out[parts[0]+"."+parts[1]] = true
			}
		}
	}
	return out
}

// with is the plan with the resource changes given in place of its own.
func (d document) with(changes []map[string]any) []byte {
	copied := maps.Clone(d)
	rest, _ := d[restOfFile].([]byte)
	delete(copied, restOfFile)
	list := make([]any, len(changes))
	for n, change := range changes {
		list[n] = change
	}
	switch properties, _ := d["properties"].(map[string]any); {
	case d.ofStack():
		copied["Changes"] = list
	case d.ofPreview():
		copied["steps"] = list
	case !d.ofWhatIf():
		copied["resource_changes"] = list
	case properties == nil:
		copied["changes"] = list
	default:
		properties = maps.Clone(properties)
		properties["changes"] = list
		copied["properties"] = properties
	}
	data, err := json.Marshal(copied)
	if err != nil {
		panic(err)
	}
	return append(data, rest...)
}

// known is a value with every part after_unknown marks left out.
func known(value, unknown any) any {
	if unknown == true {
		return nil
	}
	switch v := value.(type) {
	case map[string]any:
		marks, _ := unknown.(map[string]any)
		out := map[string]any{}
		for key, item := range v {
			if kept := known(item, marks[key]); kept != nil || marks[key] == nil {
				out[key] = kept
			}
		}
		return out
	case []any:
		marks, _ := unknown.([]any)
		out := make([]any, len(v))
		for n, item := range v {
			var mark any
			if n < len(marks) {
				mark = marks[n]
			}
			out[n] = known(item, mark)
		}
		return out
	}
	return value
}

// as is the change of one resource remade with the actions given: created
// from nothing, deleted from what it would be, or left as it would be.
func as(change map[string]any, action string) map[string]any {
	inner := change["change"].(map[string]any)
	after := known(inner["after"], inner["after_unknown"])
	remade := map[string]any{}
	for key, value := range change {
		remade[key] = value
	}
	side := map[string]any{"actions": []any{action}, "before": nil, "after": inner["after"], "after_unknown": inner["after_unknown"]}
	switch action {
	case "delete":
		side = map[string]any{"actions": []any{action}, "before": after, "after": nil, "after_unknown": map[string]any{}}
	case "no-op":
		side = map[string]any{"actions": []any{action}, "before": after, "after": after, "after_unknown": map[string]any{}}
	}
	remade["change"] = side
	return remade
}

func estimateOf(t *testing.T, f fixture, data []byte, file *usage.File) *Result {
	t.Helper()
	return estimateWith(t, Options{Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: estimatetest.At}, data)
}

func estimateWith(t *testing.T, o Options, data []byte) *Result {
	t.Helper()
	p, err := plan.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	o.Plan = p
	result, err := Run(o)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func usageOf(t *testing.T, dir string) *usage.File {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(dir, "usage.yaml"))
	if err != nil {
		return &usage.File{}
	}
	file, err := usage.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

// TestTheChangeHasTheSignOfTheAction holds every resource of every golden,
// made with each action: created, it adds 0 or more and costs nothing
// before; deleted, it takes off what it cost and costs nothing after, but for
// what the estimate says stays; left as it is, it changes nothing.
func TestTheChangeHasTheSignOfTheAction(t *testing.T) {
	f := newFixture(t)
	var resources atomic.Int64
	eachGolden(t, func(t *testing.T, dir string) {
		doc, file := readDocument(t, dir), usageOf(t, dir)
		if doc.ofWhatIf() || doc.ofStack() || doc.ofPreview() {
			// TestAWhatIfAddsWhatItsChangeTypeSays holds them,
			// TestTheActionsOfAChangeSet those of a stack, and
			// TestTheOperationsOfAPreview those of a preview.
			return
		}
		for _, change := range doc.changes() {
			if change["change"].(map[string]any)["after"] == nil {
				continue
			}
			resources.Add(1)
			address := change["address"]
			created := estimateOf(t, f, doc.with([]map[string]any{as(change, "create")}), file)
			before, after := created.Totals()
			if before.Sign() != 0 || after.Sign() < 0 {
				t.Errorf("%s created: before %s, after %s", address, before, after)
			}
			deleted := estimateOf(t, f, doc.with([]map[string]any{as(change, "delete")}), file)
			deleted.Resources = slices.DeleteFunc(deleted.Resources, func(r Resource) bool {
				return slices.ContainsFunc(r.LeftOut, func(left LeftOut) bool { return left.Component == "what stays" })
			})
			before, after = deleted.Totals()
			if after.Sign() != 0 || before.Sign() < 0 {
				t.Errorf("%s deleted: before %s, after %s", address, before, after)
			}
			unchanged := estimateOf(t, f, doc.with([]map[string]any{as(change, "no-op")}), file)
			before, after = unchanged.Totals()
			if before.Cmp(after) != 0 {
				t.Errorf("%s left as it is: before %s, after %s", address, before, after)
			}
		}
	})
	if resources.Load() < 10 {
		t.Errorf("only %d resources were held", resources.Load())
	}
}

// TestTheOrderOfThePlanChangesNoRow shuffles each golden's resources: the
// rows are the same, byte for byte.
func TestTheOrderOfThePlanChangesNoRow(t *testing.T) {
	f := newFixture(t)
	eachGolden(t, func(t *testing.T, dir string) {
		shuffle := rand.New(rand.NewPCG(1, 2))
		doc, file := readDocument(t, dir), usageOf(t, dir)
		original := doc.with(doc.changes())
		want := rowsWith(t, estimateOf(t, f, original, file), original)
		for range 8 {
			changes := doc.changes()
			shuffle.Shuffle(len(changes), func(i, j int) { changes[i], changes[j] = changes[j], changes[i] })
			if got := rowsWith(t, estimateOf(t, f, doc.with(changes), file), original); !bytes.Equal(got, want) {
				t.Errorf("%s: another order gave other rows", dir)
			}
		}
	})
}

// rowsWith writes the rows as though the plan's bytes were identity's, so
// that only the estimate, not the bytes' order, makes them.
func rowsWith(t *testing.T, r *Result, identity []byte) []byte {
	t.Helper()
	return rowsOf(t, r, identity)
}

// TestTwoHalvesOfAPlanAddUpToTheWhole splits each golden's resources in two:
// the halves' figures before and after the change add up to the whole's.
// Subnets, subnet groups and resource groups, which tell a resource's zone or
// region and cost nothing, are in both. A cluster and its instances, whose
// price reads the cluster's storage, stay in one half together, as do an Auto
// Scaling group or an EKS node group and its launch template, whose instance
// type it reads, an ECS service and the task definition whose size it reads, a
// read replica and its source, whose engine it reads, an Azure cluster and its
// node pools, a key vault and its keys, a Container Apps environment and its
// apps and jobs, a Cosmos DB account and its databases, an API Management
// instance and its gateways, whose region they read, a load balancer and its
// rules and gateway chains, which it counts, a storage account and its shares,
// and a SQL server and its databases and pools, whose region and settings they
// read, and a scale set, VM or App Service plan and the autoscale settings and
// disk attachments that refer to it, as a private endpoint does to such an
// environment, an Event Hubs namespace and its event hubs, one of which may
// turn its capture on, Service Bus's Standard namespaces, the first of which
// carries the base charge, a firewall and its policy, which is charged when two
// use it, a gateway and its connections, which it counts, a cache and its
// links, and a storage account and the diagnostic settings that send logs to
// it, at its region. Google's forwarding rules, which are priced by their place
// among the plan's rules, stay together with the addresses and VMs whose use of
// an address prices it, as do a node group and its template, a GKE cluster and
// its node pools, an instance group and its template, a NAT gateway and the
// addresses it counts, a key or a secret and the versions that read its
// settings, an App Engine application and its versions, whose region it sets,
// BigQuery's reservations and the commitments that cover them, a reservation of
// VMs and the VMs that use it, a disk and its instant snapshots, the uptime
// checks of a project, which share its free million runs, and its certificates,
// which share the free hundred, a private certificate authority and its pool,
// OpenSearch's collections, the first of which pays the least compute, a
// Kinesis stream and its consumers, which read its shards, a network firewall
// and its policy, which says whether it inspects TLS, and a web ACL and its
// rule groups, whose rules count in each web ACL that has them, SES's managed
// pools, the first of which carries their fee, and a Cloud WAN core network and
// its policy, which carries the edges once it is in force. In a plan with
// an Elastic IP address, so do AWS's instances, NAT gateways and load
// balancers, whose use of the address prices it, and the health checks, which
// are priced by what they check. An instance and an environment of AWS Batch
// stay with the launch templates, one of which may ask for the Spot market.
// A cluster of AKS stays with the addresses it may egress through.
// Where one runs on dedicated hardware, all that can stay together, because
// the first of them carries the fee of the Region. The resources of the azapi
// provider, which are one type whatever they make, stay together, and so do
// those of a what-if, a change set and a preview. Each resource is priced from
// the first tier here: TestThePartsOfAPlanFillTheTiersOfAPriceTogether holds
// what the whole plan pays past it.
func TestTwoHalvesOfAPlanAddUpToTheWhole(t *testing.T) {
	f := newFixture(t)
	eachGolden(t, func(t *testing.T, dir string) {
		doc, file := readDocument(t, dir), usageOf(t, dir)
		if doc.ofWhatIf() || doc.ofStack() || doc.ofPreview() {
			return
		}
		replicated := doc.replicated()
		holds := func(kind string) bool {
			return slices.ContainsFunc(doc.changes(), func(change map[string]any) bool { return change["type"] == kind })
		}
		addressed, templated, clustered := holds("aws_eip"), holds("aws_launch_template"), holds("azurerm_kubernetes_cluster")
		dedicated := slices.ContainsFunc(doc.changes(), func(change map[string]any) bool {
			after, _ := change["change"].(map[string]any)["after"].(map[string]any)
			return after["tenancy"] == "dedicated"
		})
		var changes [][]map[string]any
		var context, clusters []map[string]any
		for _, change := range doc.changes() {
			switch {
			case slices.Contains([]any{"aws_subnet", "aws_db_subnet_group", "azurerm_resource_group"}, change["type"]):
				context = append(context, change)
			case together(change["type"].(string)) || replicated[change["address"].(string)] ||
				clustered && slices.Contains([]any{"azurerm_kubernetes_cluster", "azurerm_public_ip", "azurerm_public_ip_prefix"}, change["type"]) ||
				templated && slices.Contains([]any{"aws_batch_compute_environment", "aws_instance"}, change["type"]) ||
				dedicated && slices.Contains([]any{"aws_ec2_capacity_reservation", "aws_instance", "aws_spot_instance_request"}, change["type"]) ||
				addressed && slices.Contains([]any{"aws_alb", "aws_eip", "aws_eip_association", "aws_instance", "aws_lb", "aws_nat_gateway", "aws_route53_health_check", "aws_elb", "aws_cloudfront_distribution"}, change["type"]):
				clusters = append(clusters, change)
			default:
				changes = append(changes, []map[string]any{change})
			}
		}
		if len(clusters) > 0 {
			changes = append(changes, clusters)
		}
		half := func(part [][]map[string]any) []map[string]any { return slices.Concat(context, slices.Concat(part...)) }
		estimate := func(data []byte) *Result {
			return estimateWith(t, Options{Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: estimatetest.At, eachAlone: true}, data)
		}
		wholeBefore, wholeAfter := estimate(doc.with(half(changes))).Totals()
		for cut := 0; cut <= len(changes); cut++ {
			firstBefore, firstAfter := estimate(doc.with(half(changes[:cut]))).Totals()
			restBefore, restAfter := estimate(doc.with(half(changes[cut:]))).Totals()
			if firstBefore.Add(restBefore).Cmp(wholeBefore) != 0 || firstAfter.Add(restAfter).Cmp(wholeAfter) != 0 {
				t.Errorf("%s cut at %d: %s + %s before and %s + %s after, the whole %s and %s", dir, cut, firstBefore, restBefore, firstAfter, restAfter, wholeBefore, wholeAfter)
			}
		}
	})
}

// together says whether a resource of the type is priced from another's
// attributes, or another's price is counted from it, so that a half holds
// them all or none.
func together(kind string) bool {
	for _, prefix := range []string{
		"azapi_",
		"aws_autoscaling_group",
		"aws_bedrock_",
		"aws_cloudwatch_log_",
		"aws_db_",
		"aws_dynamodb_",
		"aws_ecs_",
		"aws_ebs_volume",
		"aws_ec2_fleet",
		"aws_efs_",
		"aws_eks_node_group",
		"aws_elb",
		"aws_elasticache_",
		"aws_eip",
		"aws_flow_log",
		"aws_fms_",
		"aws_fsx_",
		"aws_globalaccelerator_accelerator",
		"aws_imagebuilder_",
		"aws_instance",
		"aws_kinesis_stream",
		"aws_kms_",
		"aws_lambda_",
		"aws_lambdamicrovms_",
		"aws_launch_",
		"aws_lb",
		"aws_networkfirewall_",
		"aws_networkmanager_",
		"aws_opensearchserverless_",
		"aws_route53_resolver_firewall_",
		"aws_route53profiles_",
		"aws_memorydb_",
		"aws_rds_",
		"aws_redshift_",
		"aws_sesv2_dedicated_ip_pool",
		"aws_directory_service_",
		"aws_apprunner_",
		"aws_amplify_app",
		"aws_cloudfront_distribution",
		"aws_docdb_cluster",
		"aws_dx_",
		"aws_emr_",
		"aws_guardduty_",
		"aws_neptune_cluster",
		"aws_wafv2_web_acl_association",
		"aws_sagemaker_endpoint",
		"aws_spot_",
		"aws_subnet",
		"aws_vpc",
		"aws_shield_",
		"aws_vpn_connection",
		"aws_wafv2_",
		"azurerm_active_directory_domain_service",
		"azurerm_api_management",
		"azurerm_app_service_environment_v3",
		"azurerm_app_service_plan",
		"azurerm_application_load_balancer",
		"azurerm_backup_",
		"azurerm_batch_",
		"azurerm_cognitive_",
		"azurerm_container_app",
		"azurerm_cosmosdb_",
		"azurerm_data_factory",
		"azurerm_data_protection_backup_",
		"azurerm_network_watcher",
		"azurerm_eventhub",
		"azurerm_firewall",
		"azurerm_key_vault",
		"azurerm_kubernetes_cluster",
		"azurerm_lb",
		"azurerm_log_analytics_",
		"azurerm_linux_function_app",
		"azurerm_linux_virtual_machine",
		"azurerm_machine_learning_",
		"azurerm_managed_disk",
		"azurerm_monitor_autoscale_setting",
		"azurerm_monitor_diagnostic_setting",
		"azurerm_mssql_",
		"azurerm_network_interface",
		"azurerm_private_endpoint",
		"azurerm_recovery_services_vault",
		"azurerm_redis_",
		"azurerm_relay_",
		"azurerm_site_recovery_",
		"azurerm_traffic_manager_",
		"azurerm_service_plan",
		"azurerm_servicebus_namespace",
		"azurerm_signalr_service",
		"azurerm_storage_",
		"azurerm_synapse_",
		"azurerm_container_connected_registry",
		"azurerm_container_registry",
		"azurerm_eventgrid_",
		"azurerm_iothub",
		"azurerm_resource_group",
		"azurerm_express_route_",
		"azurerm_virtual_hub",
		"azurerm_virtual_network",
		"azurerm_virtual_wan",
		"azurerm_vpn_gateway",
		"azurerm_web_pubsub",
		"azurerm_windows_function_app",
		"azurerm_route_map",
		"google_alloydb_",
		"google_app_engine_",
		"google_apigee_",
		"google_healthcare_",
		"google_spanner_instance",
		"google_backup_dr_backup_plan_association",
		"google_bigquery_",
		"google_compute_address",
		"google_compute_disk",
		"google_compute_forwarding_rule",
		"google_compute_global_address",
		"google_compute_global_forwarding_rule",
		"google_compute_instance",
		"google_compute_instant_snapshot",
		"google_compute_node_",
		"google_compute_project_cloud_armor_tier",
		"google_compute_region_disk",
		"google_compute_region_instance_group_manager",
		"google_compute_region_instance_template",
		"google_compute_region_instant_snapshot",
		"google_compute_region_security_policy",
		"google_compute_region_target_",
		"google_compute_reservation",
		"google_compute_router_nat",
		"google_compute_security_policy",
		"google_compute_subnetwork",
		"google_compute_target_",
		"google_compute_vpn_gateway",
		"google_certificate_manager_certificate",
		"google_clouddeploy_",
		"google_container_",
		"google_database_migration_service_",
		"google_kms_",
		"google_monitoring_uptime_check_config",
		"google_netapp_",
		"google_network_connectivity_spoke",
		"google_privateca_",
		"google_secret_manager_",
	} {
		if strings.HasPrefix(kind, prefix) {
			return true
		}
	}
	return strings.Contains(kind, "virtual_machine")
}

// freePrices start the ids of the prices of zero the goldens meet. Each has
// its own line, under what it is the price of.
var freePrices = []string{
	// an instance on a Dedicated Host, which AWS bills through the host
	"EUC1SKU0004.",
	// the first 10 TB a month written to MemoryDB for Valkey
	"MDBSKU0010.JRTCKXETXF.6YS6EN2CT7",
	// the first 10,000 requests to AWS WAF Fraud Control
	"WFSKU0010.JRTCKXETXF.6YS6EN2CT7",
	// the first 14 million invocations of EventBridge Scheduler
	"EVTSKU0009.JRTCKXETXF.6YS6EN2CT7",
	// the first 50 GB of a public repository
	"PUBSKU0001.JRTCKXETXF.6YS6EN2CT7",
	// the small RStudio server
	"SGMSKU0026.JRTCKXETXF.6YS6EN2CT7",
	// the first 40 million samples of Managed Prometheus
	"AMPSKU0001.JRTCKXETXF.6YS6EN2CT7",
	// the first 10 GB of Managed Prometheus
	"AMPSKU0003.JRTCKXETXF.6YS6EN2CT7",
	// the first gigabyte Macie reads
	"MACSKU0006.JRTCKXETXF.6YS6EN2CT7",
	// the first million rule evaluations of Security Hub
	"SHBSKU0009.JRTCKXETXF.6YS6EN2CT7",
	// the first five users of CodeCommit
	"CDCSKU0000.JRTCKXETXF.6YS6EN2CT7",
	// a Free App Service plan, Windows
	"c0f5cb45-6fb1-41c9-8545-72ad400d9da4/DZH318Z0BQJM/000Z/",
	// a Free App Service plan, Linux
	"a90aec9f-eecb-42c7-8421-9b96716996dc/DZH318Z0C1K2/0002/",
	// the first 10 million pushes of a Basic Notification Hubs namespace
	"2be0cde9-a26f-41ec-8682-b0b9c3c37012/DZH318Z0BQBH/0032/Basic Pushes/Consumption/0",
	// the first 10 million pushes of a Standard one
	"5d392d84-c8d6-45d4-a758-790ed34f49c7/DZH318Z0BQBH/0030/Standard Pushes/Consumption/0",
	// the 13 million operations and 1,000 connections the base charge of
	// Service Bus includes
	"2a9992f8-e914-490b-a7a6-6d21ba55acda/DZH318Z0BQN0/0052/Standard Messaging Operations/Consumption/0",
	"85f84482-123e-44a9-a2d5-cb53f2abe0f8/DZH318Z0BQN0/0052/Standard Brokered Connection/Consumption/0",
}

// TestNoRowCostsNothingUnlessItsPriceIsNothing reads every golden's rows: a
// row's cost is its unit price times its quantity, and a row of no cost
// states a price of zero, or names a SKU that a resource leaves, or is the one
// row of a plan whose resources have no fixed charge or no charge at all.
func TestNoRowCostsNothingUnlessItsPriceIsNothing(t *testing.T) {
	f := newFixture(t)
	eachGolden(t, func(t *testing.T, dir string) {
		result, data := f.run(t, dir)
		for _, row := range result.Rows(RowOptions{Source: "infrastructure", Plan: data}) {
			if product := row.ListUnitPrice.Mul(row.PricingQuantity); product.Cmp(row.ListCost) != 0 {
				t.Errorf("%s: %s x %s is not %s", row.ChargeDescription, row.ListUnitPrice, row.PricingQuantity, row.ListCost)
			}
			if focusfile.IsLeftMeter(string(row.SkuMeter)) {
				if row.ListCost.Sign() != 0 {
					t.Errorf("%s costs %s at a SKU the resource leaves", row.ChargeDescription, row.ListCost)
				}
				continue
			}
			if row.ListCost.Sign() == 0 && row.ListUnitPrice.Sign() != 0 {
				t.Errorf("%s costs nothing at a price of %s", row.ChargeDescription, row.ListUnitPrice)
			}
			if row.ListCost.Sign() == 0 && row.SkuMeter != "fixed monthly charge" && row.SkuMeter != "no charge of its own" && !slices.ContainsFunc(freePrices, func(id string) bool { return strings.HasPrefix(row.SkuPriceID, id) }) {
				t.Errorf("%s costs nothing, and of the bundle's prices of the goldens only %q are zero", row.ChargeDescription, freePrices)
			}
		}
	})
}

// chosenByNothing names the types whose prices no attribute of the plan
// chooses, so that a part of one is complete, or on usage alone, though the
// plan knows none of its values. A name with a component is of that part
// alone. The price of data between zones or regions is chosen by the region
// alone, which is the provider's when the configuration sets no zone; the
// traffic-unknowns golden holds a zone it sets and the plan does not know.
//
// AWS: a bucket's prices follow the storage classes and requests the usage
// file states, a transit gateway attachment's its kind alone, a composite
// alarm has one price, and a Fargate profile's pods, which the usage file
// states, have one price for each of their parts. A key of every kind costs
// the same a month, as every secret and hosted zone does. An image
// repository's prices follow what the usage file states, and a CloudFront
// distribution's the place of its viewers, which the usage file states too. A
// CloudFront function has one price for its runs and one for its reads.
// Redshift Serverless has one price for its capacity, one for its storage and
// one for its snapshots, as Spectrum has for the data it scans. An OpenSearch
// collection, a serverless Kafka cluster and a Kafka replicator have one price
// for each of their parts, and so have a VPN concentrator, what is billed for
// a Client VPN endpoint, a backup vault, a backup framework, a restore test,
// the backups of an EFS file system, the hours of an accelerator, and what a
// database, cache or Kafka cluster exchanges with other zones. One price also
// serves a read of any secret, what a search domain keeps in managed storage,
// the logs of AWS services and the decompression of any delivery stream, what
// an EFS file system archives, the backups of a Lustre or ONTAP file system,
// the calls of a REST API, what an HTTP or WebSocket API sends to the
// internet, and the data of a network firewall. What an account is billed for
// by the event, the check, the metric or the registered resource has one price
// whatever makes it: EventBridge past the bus, AWS Config past the recorder,
// Cloud Map with its hosted zones, a dashboard, a metric filter, a metric
// stream, a crawler, the queries through a Resolver endpoint, the management
// events of a trail and the users who sign in through SAML or OIDC. A
// snapshot of an RDS instance costs the same whatever its engine, as one of
// each other kind of database does, and so does the data a Redshift cluster
// copies to another region. A vCPU of a hybrid node has one price, and so do the
// metadata of an Airflow environment or an MLflow server, the home directories
// of a SageMaker domain, and the data in and out of an endpoint. Security Hub,
// Detective, Audit Manager, a job of Macie, the scan of a bucket for malware
// and the rules of an organization have one price for each thing they count,
// and a subscription to Shield Advanced has one fee. An API of AppSync, an
// environment of AppConfig, a domain of CodeArtifact, the users of CodeCommit
// and what an app of Amplify stores and serves have one price each. So have an
// hour of fast restores, of a mirrored interface and of a peering, an analysis
// of the network, and what Lambda Web and the snapshots of a MicroVM use. So
// have an operation of a CloudFormation hook and a query a DNS firewall reads,
// what a data protection policy of SNS scans, each part of an Aurora DSQL
// cluster and of a VPC Lattice service, and the sessions and commands on a
// server registered with an activation.
//
// Azure: Microsoft states a NAT gateway's prices once, under Global, charges
// the hour whatever the gateway is attached to, and prices its two SKUs alike.
// It states one price for a public DNS zone and one for a private, and one for
// a private endpoint in every region. A route server, a network manager and a
// device provisioning service have one price for each of their parts, and so
// have the people who use a Grafana workspace. Defender for Storage has one for
// an account and one for its transactions.
//
// Google prices a VPN tunnel by its region alone, a Cloud Armor policy and
// its requests at one price each, and every kind of DNS zone alike, as every
// scheduled job, every task queue, every workflow, and every event over a bus
// or a channel. The backlog of any Pub/Sub subscription, an access of any
// secret, a request to any 2nd generation function, the backups of any Redis
// cluster, a firewall endpoint, the VMs of a firewall policy and the data that
// a mirroring policy copies have one price.
var chosenByNothing = map[string]bool{"aws_dsql_cluster": true, "aws_sns_topic_data_protection_policy": true, "aws_cloudwatch_composite_alarm": true, "aws_ec2_transit_gateway_vpc_attachment": true, "aws_ec2_transit_gateway_peering_attachment": true,
	"aws_ec2_transit_gateway_connect": true, "aws_backup_framework": true, "aws_backup_logically_air_gapped_vault": true, "aws_backup_restore_testing_plan": true, "aws_backup_vault": true, "aws_efs_file_system backups": true,
	"aws_ec2_client_vpn_endpoint connection hours": true, "aws_ec2_client_vpn_network_association": true, "aws_vpn_concentrator": true, "aws_eks_fargate_profile": true, "aws_s3_bucket": true,
	"aws_cloudwatch_contributor_insight_rule matched events": true, "aws_ssm_activation": true, "aws_vpclattice_service": true,
	"aws_rds_cluster_activity_stream": true, "aws_route53_traffic_policy_instance": true, "aws_vpc_encryption_control": true, "aws_vpc_route_server_endpoint": true,
	"aws_dx_private_virtual_interface data out": true, "aws_emrcontainers_virtual_cluster": true, "aws_emrserverless_application storage past 20 gb": true, "aws_grafana_workspace": true, "aws_prometheus_workspace": true, "aws_synthetics_canary": true,
	"aws_cloudfront_distribution": true, "aws_cloudfront_function": true, "aws_ecr_repository": true, "aws_kms_external_key": true, "aws_kms_key": true, "aws_kms_replica_external_key": true, "aws_kms_replica_key": true,
	"aws_route53_zone": true, "aws_secretsmanager_secret": true, "aws_opensearchserverless_collection": true, "aws_opensearch_domain managed storage": true, "aws_elasticsearch_domain managed storage": true,
	"aws_api_gateway_rest_api requests": true, "aws_api_gateway_rest_api requests next 667 million": true, "aws_api_gateway_rest_api requests next 19 billion": true, "aws_api_gateway_rest_api requests over 20 billion": true, "aws_apigatewayv2_api internet egress": true, "aws_apigatewayv2_api internet egress next 40 tb": true, "aws_apigatewayv2_api internet egress next 100 tb": true, "aws_apigatewayv2_api internet egress over 150 tb": true,
	"aws_networkfirewall_firewall data processed": true, "aws_networkfirewall_firewall threat protection data": true,
	"aws_efs_file_system archive storage": true, "aws_efs_file_system reads of archive": true, "aws_efs_file_system moves to archive": true, "aws_efs_file_system reads of infrequent access": true, "aws_efs_file_system moves to infrequent access": true,
	"aws_fsx_lustre_file_system backup storage": true, "aws_fsx_ontap_file_system backup storage": true,
	"aws_db_instance data between zones": true, "aws_elasticache_cluster data between zones": true, "aws_elasticache_replication_group data between zones": true, "aws_msk_cluster data between zones": true, "aws_rds_cluster data between zones": true,
	"aws_globalaccelerator_accelerator accelerator hours": true, "aws_globalaccelerator_custom_routing_accelerator accelerator hours": true,
	"aws_msk_replicator": true, "aws_msk_serverless_cluster": true, "aws_kinesis_firehose_delivery_stream decompression": true, "aws_kinesis_firehose_delivery_stream logs of aws services": true, "aws_kinesis_firehose_delivery_stream logs of aws services next 1536 tb": true, "aws_kinesis_firehose_delivery_stream logs of aws services over 2 pb": true,
	"aws_docdb_cluster backup storage": true, "aws_neptune_cluster backup storage": true, "aws_redshift_cluster spectrum": true, "aws_redshiftserverless_namespace": true, "aws_redshiftserverless_workgroup": true,
	"aws_cloudwatch_dashboard": true, "aws_cloudwatch_log_metric_filter": true, "aws_cloudwatch_metric_stream": true, "aws_cloudtrail copies of management events": true, "aws_cognito_user_pool federated users": true,
	"aws_cloudwatch_event_api_destination": true, "aws_cloudwatch_event_archive": true, "aws_pipes_pipe": true, "aws_scheduler_schedule": true, "aws_config_config_rule": true, "aws_config_conformance_pack": true,
	"aws_service_discovery_instance": true, "aws_service_discovery_private_dns_namespace": true, "aws_service_discovery_public_dns_namespace": true, "aws_service_discovery_service": true, "aws_glue_crawler": true,
	"aws_route53_resolver_endpoint queries": true, "aws_route53_resolver_endpoint queries over 1 billion": true,
	"aws_ecrpublic_repository": true, "aws_s3_bucket_analytics_configuration": true, "aws_s3_bucket_metadata_configuration metadata updates": true, "aws_s3_bucket_metric": true, "aws_s3_bucket_replication_configuration data to another region": true, "aws_s3control_access_grants_instance": true,
	"aws_db_instance_automated_backups_replication": true, "aws_db_snapshot": true, "aws_db_snapshot_copy": true, "aws_docdb_cluster_snapshot": true, "aws_neptune_cluster_snapshot": true, "aws_rds_cluster_snapshot_copy": true,
	"aws_redshift_snapshot_copy data copied": true, "aws_redshiftserverless_snapshot": true,
	"aws_eks_cluster hybrid nodes": true, "aws_eks_cluster hybrid nodes next 576000 hours": true, "aws_eks_cluster hybrid nodes next 4608000 hours": true, "aws_eks_cluster hybrid nodes next 5760000 hours": true, "aws_eks_cluster hybrid nodes over 11520000 hours": true,
	"aws_ses_domain_identity": true, "aws_ses_email_identity": true, "aws_sesv2_dedicated_ip_assignment": true, "aws_sesv2_email_identity": true, "aws_sesv2_multi_region_endpoint": true, "aws_sesv2_tenant": true,
	"aws_ami_from_instance": true, "aws_ebs_fast_snapshot_restore": true, "aws_ebs_volume_copy copy made once": true, "aws_ec2_network_insights_access_scope": true, "aws_ec2_network_insights_analysis": true, "aws_ec2_traffic_mirror_session": true, "aws_ec2_transit_gateway_peering_attachment_accepter": true,
	"aws_ecs_express_gateway_service load balancer hours": true, "aws_lambdamicrovms_image": true, "aws_lambdamicrovms_microvm snapshot writes": true, "aws_lambdamicrovms_microvm snapshot reads": true, "aws_lambdamicrovms_microvm snapshot storage": true, "aws_lambdaweb_function": true,
	"aws_cloudformation_stack": true, "aws_cloudformation_stack_set": true, "aws_route53_resolver_firewall_rule_group_association queries": true, "aws_route53_resolver_firewall_rule_group_association queries over 1 billion": true,
	"aws_amplify_app storage": true, "aws_amplify_app data served": true, "aws_appconfig_environment": true, "aws_appsync_api": true, "aws_appsync_graphql_api": true, "aws_codeartifact_domain": true, "aws_codecommit_repository": true,
	"aws_auditmanager_assessment": true, "aws_config_organization_conformance_pack": true, "aws_config_organization_custom_policy_rule": true, "aws_config_organization_custom_rule": true, "aws_config_organization_managed_rule": true,
	"aws_detective_graph": true, "aws_detective_member": true, "aws_guardduty_malware_protection_plan": true, "aws_macie2_classification_job": true, "aws_securityhub_account": true, "aws_securityhub_account_v2": true, "aws_shield_subscription": true,
	"aws_mwaa_environment database storage": true, "aws_sagemaker_domain": true, "aws_sagemaker_endpoint data in": true, "aws_sagemaker_endpoint data out": true, "aws_sagemaker_mlflow_tracking_server metadata storage": true,

	// Azure.
	"azurerm_dns_zone":              true,
	"azurerm_nat_gateway":           true,
	"azurerm_communication_service": true, "azurerm_private_dns_zone": true, "azurerm_private_endpoint": true, "azurerm_route_server": true,
	"azurerm_security_center_storage_defender defender for storage": true, "azurerm_security_center_storage_defender transactions past 73 million": true,
	"azurerm_network_manager": true, "azurerm_iothub_dps": true, "azurerm_dashboard_grafana active users": true,
	"azurerm_traffic_manager_profile queries": true, "azurerm_traffic_manager_profile queries over 1 billion": true,

	// Google Cloud.
	"google_compute_security_policy policy": true, "google_compute_security_policy requests": true, "google_compute_vpn_tunnel": true, "google_compute_instance data to other zones": true, "google_compute_instance data to another region": true,
	"google_compute_instance_group_manager data to other zones": true, "google_compute_instance_group_manager data to another region": true, "google_compute_region_instance_group_manager data to other zones": true,
	"google_compute_region_instance_group_manager data to another region": true,
	"google_cloud_scheduler_job":                                          true, "google_cloud_tasks_queue": true,
	"google_managed_kafka_cluster replication": true, "google_service_directory_endpoint": true, "google_service_directory_namespace": true, "google_service_directory_service": true, "google_workstations_workstation_cluster": true,
	"google_logging_billing_account_bucket_config logs stored": true, "google_logging_folder_bucket_config logs stored": true, "google_logging_organization_bucket_config logs stored": true, "google_logging_project_bucket_config logs stored": true,
	"google_certificate_manager_certificate connections with large keys": true, "google_certificate_manager_trust_config": true,
	"google_filestore_backup": true, "google_netapp_backup": true,
	"google_cloudfunctions_function requests": true, "google_compute_project_cloud_armor_tier protected resources": true,
	"google_dialogflow_cx_agent": true, "google_discovery_engine_data_store": true,
	"google_data_loss_prevention_discovery_config": true, "google_endpoints_service": true, "google_identity_platform_config": true,
	"google_dataflow_job vcpus": true, "google_dataflow_job memory": true, "google_dataflow_job disks": true,
	"google_network_management_connectivity_test": true, "google_recaptcha_enterprise_key": true, "google_sourcerepo_repository": true,
	"google_parameter_manager_parameter": true, "google_parameter_manager_parameter_version": true,
	"google_parameter_manager_regional_parameter": true, "google_parameter_manager_regional_parameter_version": true,
	"google_storage_anywhere_cache":          true,
	"google_healthcare_dicom_store requests": true, "google_healthcare_fhir_store requests": true, "google_healthcare_fhir_store complex requests": true,
	"google_healthcare_fhir_store bulk requests": true, "google_healthcare_dicom_store complex requests": true, "google_healthcare_dicom_store bulk requests": true,
	"google_healthcare_hl7_v2_store requests": true, "google_healthcare_hl7_v2_store complex requests": true, "google_healthcare_hl7_v2_store bulk requests": true, "google_integrations_client": true,
	"google_backup_dr_backup_vault": true, "google_cloud_ids_endpoint": true, "google_network_connectivity_regional_endpoint": true,
	"google_vertex_ai_feature_online_store data processing": true, "google_vertex_ai_index index building": true, "google_vertex_ai_tensorboard": true,
	"google_eventarc_channel": true, "google_eventarc_message_bus": true, "google_eventarc_pipeline messages": true, "google_eventarc_trigger events delivered": true,
	"google_workflows_workflow":                             true,
	"google_cloudfunctions2_function requests":              true,
	"google_dns_managed_zone":                               true,
	"google_pubsub_subscription backlog":                    true,
	"google_secret_manager_secret access operations":        true,
	"google_secret_manager_regional_secret active versions": true, "google_secret_manager_regional_secret access operations": true, "google_secret_manager_regional_secret_version": true,
	"google_redis_cluster backups":    true,
	"google_compute_packet_mirroring": true,
	"google_compute_firewall_policy":  true, "google_compute_firewall_policy_with_rules policy coverage": true, "google_network_security_firewall_endpoint": true,
}

// chosenByConfiguration names the types whose prices are chosen by what
// their configuration sets, read with configured(), or by the resources that
// refer to them or that they refer to, all of which the plan tells though it knows no value. A
// value the configuration sets and the plan does not know leaves the part
// unpriced: the unknowns goldens hold each type to that. A name with a
// component is of that part alone.
var chosenByConfiguration = map[string]bool{
	"azurerm_kubernetes_automatic_cluster nat gateway hours": true, "azurerm_kubernetes_automatic_cluster nat gateway data processed": true,
	"aws_acmpca_certificate_authority": true, "aws_cloudwatch_event_bus": true, "aws_cognito_user_pool essentials users": true, "aws_vpc_peering_connection": true, "aws_route53profiles_association": true,
	"aws_ami_copy": true, "aws_ebs_snapshot_import": true, "aws_imagebuilder_image storage": true, "aws_imagebuilder_image_pipeline": true, "aws_lambda_capacity_provider": true, "aws_lambdamicrovms_microvm vcpu": true, "aws_lambdamicrovms_microvm memory": true,
	"aws_route53_resolver_firewall_domain_list": true,
	"aws_amplify_app build minutes":             true, "aws_amplify_app firewall": true, "aws_guardduty_detector": true, "aws_macie2_account": true, "aws_macie2_member": true, "aws_shield_protection": true,
	"aws_ebs_snapshot": true, "aws_ebs_snapshot_copy": true, "aws_eip": true, "aws_lambda_function": true, "aws_rds_export_task": true, "aws_transfer_connector": true,
	"aws_cloudwatch_metric_alarm": true, "aws_cloudwatch_log_group": true, "aws_dynamodb_global_secondary_index": true, "aws_dynamodb_table_replica": true, "aws_fsx_backup": true, "aws_elasticache_cluster backup storage": true, "aws_efs_file_system standard storage": true, "aws_efs_file_system infrequent access storage": true, "aws_kinesis_stream payload units": true, "aws_kinesis_stream_consumer consumer hours": true, "aws_kinesis_stream_consumer data read": true, "aws_memorydb_cluster data to other regions": true, "aws_sfn_state_machine": true, "aws_vpn_connection": true,

	// Azure.
	"azurerm_eventgrid_event_subscription": true, "azurerm_virtual_hub route server": true,

	// Google Cloud.
	"google_eventarc_trigger events published": true,
	"google_kms_crypto_key":                    true, "google_kms_crypto_key_version": true,
}

// TestAValueThePlanDoesNotKnowIsNeverComplete makes every attribute of every
// golden resource unknown until apply: each part is then priced on a default
// or not priced, never complete and never on usage alone, unless no value of
// an attribute chooses the resource's prices.
func TestAValueThePlanDoesNotKnowIsNeverComplete(t *testing.T) {
	f := newFixture(t)
	eachGolden(t, func(t *testing.T, dir string) {
		doc, file := readDocument(t, dir), usageOf(t, dir)
		delete(doc, restOfFile)
		var changes []map[string]any
		for _, change := range doc.changes() {
			if doc.ofStack() {
				if waits(t, change) {
					changes = append(changes, change)
				}
				continue
			}
			if doc.ofPreview() {
				if created := laterOf(change); created != nil {
					changes = append(changes, created)
				}
				continue
			}
			if doc.ofWhatIf() {
				after, _ := change["after"].(map[string]any)
				for key := range after {
					if !slices.Contains([]string{"id", "name", "type"}, key) {
						after[key] = "[reference('later').value]"
					}
				}
				changes = append(changes, change)
				continue
			}
			inner := change["change"].(map[string]any)
			after, ok := inner["after"].(map[string]any)
			if !ok {
				continue
			}
			unknown := map[string]any{}
			for key := range after {
				unknown[key] = true
			}
			marks, _ := inner["after_unknown"].(map[string]any)
			for key := range marks {
				unknown[key] = true
			}
			remade := as(change, "create")
			remade["change"] = map[string]any{"actions": []any{"create"}, "before": nil, "after": map[string]any{}, "after_unknown": unknown}
			changes = append(changes, remade)
		}
		result := estimateOf(t, f, doc.with(changes), file)
		for _, resource := range result.Resources {
			if chosenByNothing[resource.Type] || chosenByConfiguration[resource.Type] {
				continue
			}
			for _, part := range resource.After {
				if part.Quality < mapping.DefaultedAttribute && !chosenByNothing[resource.Type+" "+part.Component] && !chosenByConfiguration[resource.Type+" "+part.Component] {
					t.Errorf("%s %s, of attributes all unknown, is %s: %v", resource.Address, part.Component, part.Quality, part.Reasons)
				}
			}
		}
	})
}

// laterOf is the step of a preview that creates the resource, every property of
// which only the update tells, and none for one it deletes. The stack, a provider
// and a component have none to tell.
func laterOf(step map[string]any) map[string]any {
	state, _ := step["newState"].(map[string]any)
	if state == nil {
		return nil
	}
	if state["custom"] != true || strings.HasPrefix(state["type"].(string), "pulumi:") {
		return step
	}
	inputs, _ := state["inputs"].(map[string]any)
	later := map[string]any{}
	for name := range inputs {
		later[name] = "04da6b54-80e4-46f7-96ec-b56ff0331ba9"
	}
	state = maps.Clone(state)
	delete(state, "outputs")
	delete(state, "id")
	state["inputs"] = later
	return map[string]any{"op": "create", "urn": step["urn"], "newState": state}
}

// FuzzEstimate prices any bytes as a plan, from the golden plans on, with the
// shipped mappings and the invented bundle. It may refuse the plan, and must
// not panic; every row of a plan it prices holds to the row contract the
// writer checks.
func FuzzEstimate(f *testing.F) {
	for i, dir := range goldens(f) {
		if i%raceSlowdown != 0 {
			continue // As eachGolden, which prices them on one bundle at once.
		}
		data, err := os.ReadFile(filepath.Join(dir, "plan.json"))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	fx := newFixture(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := plan.Parse(data)
		if err != nil {
			return
		}
		result, err := Run(Options{Plan: p, Mappings: fx.mappings, Usage: &usage.File{}, Bundle: fx.bundle, At: estimatetest.At})
		if err != nil {
			return
		}
		w := focus.NewWriter(io.Discard)
		for _, row := range result.Rows(RowOptions{Source: "infrastructure", Plan: data}) {
			if err := w.Write(row); err != nil {
				t.Errorf("%v: %s", err, row.ChargeDescription)
			}
		}
	})
}

// TestTheTimeOfAPlanGrowsWithItsResources prices a plan of 600 resources, the
// typical golden's repeated, and one of 2,400, and compares the times: four
// times the resources take about four times as long, and would take sixteen
// times as long were every resource compared with every other. It reads no
// clock against a fixed bound, since a slow machine is slow at both sizes. The
// small plan is priced four times in a row, so both clocks run about equally
// long: on a busy machine a short run finds a quiet moment and a long one does
// not. A machine can stall in either run, so it keeps the fastest of up to
// eight runs of each. The garbage collector stays out of the runs: on a busy
// machine it doubles the time of a run it falls into, and only the small plan
// can be done before it starts.
func TestTheTimeOfAPlanGrowsWithItsResources(t *testing.T) {
	const small, times, bound, runs = 600, 4, 7, 8
	f := newFixture(t)
	doc := readDocument(t, "testdata/plans/typical")
	planOf := func(resources int) []byte {
		var changes []map[string]any
		for n := 0; len(changes) < resources; n++ {
			for _, change := range doc.changes() {
				if len(changes) == resources {
					break
				}
				copied := maps.Clone(change)
				copied["address"], copied["name"] = fmt.Sprintf("%s_%d", change["address"], n), fmt.Sprintf("%s_%d", change["name"], n)
				changes = append(changes, copied)
			}
		}
		return doc.with(changes)
	}
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	price := func(data []byte, resources, repeats int) time.Duration {
		runtime.GC()
		start := time.Now()
		for range repeats {
			if result := estimateOf(t, f, data, &usage.File{}); len(result.Resources) != resources {
				t.Fatalf("%d resources priced, want %d", len(result.Resources), resources)
			}
		}
		return time.Since(start)
	}
	few, many := planOf(small), planOf(times*small)
	fewTook, manyTook := price(few, small, times), price(many, times*small, 1)
	// fewTook is the time of the small plan priced times over.
	past := func() bool { return times*manyTook > bound*fewTook }
	for run := 1; run < runs && past(); run++ {
		fewTook, manyTook = min(fewTook, price(few, small, times)), min(manyTook, price(many, times*small, 1))
	}
	t.Logf("%d resources took %s and %d took %s", small, fewTook/times, times*small, manyTook)
	if past() {
		t.Errorf("%d resources took %s, past %d times the %s of %d", times*small, manyTook, bound, fewTook/times, small)
	}
}
