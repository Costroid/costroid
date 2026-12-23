package mapping

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
)

// billedIDs are the id the bill writes for one resource of each type that has
// a rule, by the attributes a plan states for it. The AWS and the Azure forms
// are those of the rows in FOCUS's public sample data, FOCUS-1.0 of
// FinOps-Open-Cost-and-Usage-Spec/FOCUS-Sample-Data, whose letters are masked.
// A bucket stands there under no id, and a bill of AWS's own names it. A
// search domain's is the one AWS's queries of the bill read, and that of a
// PostgreSQL server Microsoft's page on the fields of its cost files states.
var billedIDs = map[string]struct{ attributes, id string }{
	"aws_alb":                                    {`{"arn": "arn:aws:elasticloadbalancing:eu-central-1:111122223333:loadbalancer/app/web/50dc6c495c0c9188"}`, "arn:aws:elasticloadbalancing:eu-central-1:111122223333:loadbalancer/app/web/50dc6c495c0c9188"},
	"aws_apprunner_service":                      {`{"arn": "arn:aws:apprunner:eu-central-1:111122223333:service/api/8fe1e10304f84fd2b0df550fe98a71fa"}`, "arn:aws:apprunner:eu-central-1:111122223333:service/api/8fe1e10304f84fd2b0df550fe98a71fa"},
	"aws_cloudfront_distribution":                {`{"arn": "arn:aws:cloudfront::111122223333:distribution/E1B2EXAMPLE"}`, "arn:aws:cloudfront::111122223333:distribution/E1B2EXAMPLE"},
	"aws_cloudwatch_log_group":                   {`{"arn": "arn:aws:logs:eu-central-1:111122223333:log-group:/app/web"}`, "arn:aws:logs:eu-central-1:111122223333:log-group:/app/web"},
	"aws_db_cluster_snapshot":                    {`{"db_cluster_snapshot_arn": "arn:aws:rds:eu-central-1:111122223333:cluster-snapshot:before"}`, "arn:aws:rds:eu-central-1:111122223333:cluster-snapshot:before"},
	"aws_db_instance":                            {`{"arn": "arn:aws:rds:eu-central-1:111122223333:db:orders", "id": "db-ABCDEFGHIJKLMNOPQRSTUVWXYZ"}`, "arn:aws:rds:eu-central-1:111122223333:db:orders"},
	"aws_docdb_cluster":                          {`{"arn": "arn:aws:rds:eu-central-1:111122223333:cluster:docs", "cluster_resource_id": "cluster-ABC123"}`, "arn:aws:rds:eu-central-1:111122223333:cluster:cluster-ABC123"},
	"aws_docdb_cluster_instance":                 {`{"arn": "arn:aws:rds:eu-central-1:111122223333:db:docs-1"}`, "arn:aws:rds:eu-central-1:111122223333:db:docs-1"},
	"aws_dynamodb_table":                         {`{"arn": "arn:aws:dynamodb:eu-central-1:111122223333:table/orders"}`, "arn:aws:dynamodb:eu-central-1:111122223333:table/orders"},
	"aws_ebs_snapshot":                           {snapshotState, snapshotID},
	"aws_ebs_snapshot_copy":                      {snapshotState, snapshotID},
	"aws_ebs_snapshot_import":                    {snapshotState, snapshotID},
	"aws_ebs_volume":                             {`{"id": "vol-0abc12345def67890", "arn": "arn:aws:ec2:eu-central-1:111122223333:volume/vol-0abc12345def67890"}`, "vol-0abc12345def67890"},
	"aws_ec2_transit_gateway_peering_attachment": {`{"arn": "arn:aws:ec2:eu-central-1:111122223333:transit-gateway-attachment/tgw-attach-0abc"}`, "arn:aws:ec2:eu-central-1:111122223333:transit-gateway-attachment/tgw-attach-0abc"},
	"aws_ec2_transit_gateway_vpc_attachment":     {`{"arn": "arn:aws:ec2:eu-central-1:111122223333:transit-gateway-attachment/tgw-attach-0def"}`, "arn:aws:ec2:eu-central-1:111122223333:transit-gateway-attachment/tgw-attach-0def"},
	"aws_ecr_repository":                         {`{"arn": "arn:aws:ecr:eu-central-1:111122223333:repository/web"}`, "arn:aws:ecr:eu-central-1:111122223333:repository/web"},
	"aws_ecrpublic_repository":                   {`{"arn": "arn:aws:ecr-public::111122223333:repository/web"}`, "arn:aws:ecr-public::111122223333:repository/web"},
	"aws_efs_file_system":                        {`{"arn": "arn:aws:elasticfilesystem:eu-central-1:111122223333:file-system/fs-0abc"}`, "arn:aws:elasticfilesystem:eu-central-1:111122223333:file-system/fs-0abc"},
	"aws_eip":                                    {`{"arn": "arn:aws:ec2:eu-central-1:111122223333:elastic-ip/eipalloc-0abc", "id": "eipalloc-0abc"}`, "arn:aws:ec2:eu-central-1:111122223333:elastic-ip/eipalloc-0abc"},
	"aws_eks_cluster":                            {`{"arn": "arn:aws:eks:eu-central-1:111122223333:cluster/main"}`, "arn:aws:eks:eu-central-1:111122223333:cluster/main"},
	"aws_elasticache_cluster":                    {`{"arn": "arn:aws:elasticache:eu-central-1:111122223333:cluster:sessions"}`, "arn:aws:elasticache:eu-central-1:111122223333:cluster:sessions"},
	"aws_elasticsearch_domain":                   {`{"arn": "arn:aws:es:eu-central-1:111122223333:domain/logs"}`, "arn:aws:es:eu-central-1:111122223333:domain/logs"},
	"aws_elb":                                    {`{"arn": "arn:aws:elasticloadbalancing:eu-central-1:111122223333:loadbalancer/classic"}`, "arn:aws:elasticloadbalancing:eu-central-1:111122223333:loadbalancer/classic"},
	"aws_instance":                               {`{"id": "i-0abc12345def67890", "arn": "arn:aws:ec2:eu-central-1:111122223333:instance/i-0abc12345def67890"}`, "i-0abc12345def67890"},
	"aws_kms_key":                                {`{"arn": "arn:aws:kms:eu-central-1:111122223333:key/ac7e5b35-1e26-4f57-88ba-0123456789ab"}`, "arn:aws:kms:eu-central-1:111122223333:key/ac7e5b35-1e26-4f57-88ba-0123456789ab"},
	"aws_lambda_function":                        {`{"arn": "arn:aws:lambda:eu-central-1:111122223333:function:resize", "id": "resize"}`, "arn:aws:lambda:eu-central-1:111122223333:function:resize"},
	"aws_lb":                                     {`{"arn": "arn:aws:elasticloadbalancing:eu-central-1:111122223333:loadbalancer/net/tcp/50dc6c495c0c9188"}`, "arn:aws:elasticloadbalancing:eu-central-1:111122223333:loadbalancer/net/tcp/50dc6c495c0c9188"},
	"aws_nat_gateway":                            {`{"id": "nat-0abc", "subnet_id": "subnet-0abc"}`, "arn:aws:ec2:eu-central-1:111122223333:natgateway/nat-0abc"},
	"aws_opensearch_domain":                      {`{"arn": "arn:aws:es:eu-central-1:111122223333:domain/search"}`, "arn:aws:es:eu-central-1:111122223333:domain/search"},
	"aws_opensearchserverless_collection":        {`{"arn": "arn:aws:aoss:eu-central-1:111122223333:collection/s2cc6tlu2o8c"}`, "arn:aws:aoss:eu-central-1:111122223333:collection/s2cc6tlu2o8c"},
	"aws_rds_cluster":                            {`{"arn": "arn:aws:rds:eu-central-1:111122223333:cluster:orders", "id": "orders", "cluster_resource_id": "cluster-VT2MFF65C76"}`, "arn:aws:rds:eu-central-1:111122223333:cluster:cluster-VT2MFF65C76"},
	"aws_rds_cluster_instance":                   {`{"arn": "arn:aws:rds:eu-central-1:111122223333:db:orders-1"}`, "arn:aws:rds:eu-central-1:111122223333:db:orders-1"},
	"aws_redshiftserverless_namespace":           {`{"arn": "arn:aws:redshift-serverless:eu-central-1:111122223333:namespace/894e186b-bc38-4523-ab0b-237a29b9b8c1"}`, "arn:aws:redshift-serverless:eu-central-1:111122223333:namespace/894e186b-bc38-4523-ab0b-237a29b9b8c1"},
	"aws_route53_zone":                           {`{"arn": "arn:aws:route53:::hostedzone/Z14JEXAMPLE"}`, "arn:aws:route53:::hostedzone/Z14JEXAMPLE"},
	"aws_s3_bucket":                              {`{"id": "example-logs", "arn": "arn:aws:s3:::example-logs"}`, "example-logs"},
	"aws_secretsmanager_secret":                  {`{"arn": "arn:aws:secretsmanager:eu-central-1:111122223333:secret:db-AbCdEf"}`, "arn:aws:secretsmanager:eu-central-1:111122223333:secret:db-AbCdEf"},
	"aws_sfn_state_machine":                      {`{"arn": "arn:aws:states:eu-central-1:111122223333:stateMachine:orders"}`, "arn:aws:states:eu-central-1:111122223333:stateMachine:orders"},
	"aws_sns_topic":                              {`{"arn": "arn:aws:sns:eu-central-1:111122223333:orders"}`, "arn:aws:sns:eu-central-1:111122223333:orders"},
	"aws_sqs_queue":                              {`{"arn": "arn:aws:sqs:eu-central-1:111122223333:orders"}`, "arn:aws:sqs:eu-central-1:111122223333:orders"},
	"aws_transfer_server":                        {`{"arn": "arn:aws:transfer:eu-central-1:111122223333:server/s-0abc"}`, "arn:aws:transfer:eu-central-1:111122223333:server/s-0abc"},
	"aws_vpc_endpoint":                           {`{"arn": "arn:aws:ec2:eu-central-1:111122223333:vpc-endpoint/vpce-0abc"}`, "arn:aws:ec2:eu-central-1:111122223333:vpc-endpoint/vpce-0abc"},
	"aws_vpn_connection":                         {`{"arn": "arn:aws:ec2:eu-central-1:111122223333:vpn-connection/vpn-0abc", "id": "vpn-0abc"}`, "arn:aws:ec2:eu-central-1:111122223333:vpn-connection/vpn-0abc"},
	"aws_wafv2_web_acl":                          {`{"arn": "arn:aws:wafv2:eu-central-1:111122223333:regional/webacl/shop/f7663b20-43fe-4239-94cb-1e64f40bf8fa"}`, "arn:aws:wafv2:eu-central-1:111122223333:regional/webacl/shop/f7663b20-43fe-4239-94cb-1e64f40bf8fa"},
}

const (
	snapshotState = `{"id": "snap-0abc", "arn": "arn:aws:ec2:eu-central-1::snapshot/snap-0abc", "owner_id": "111122223333"}`
	snapshotID    = "arn:aws:ec2:eu-central-1:111122223333:snapshot/snap-0abc"
)

// billedInAzure are the azurerm types with a rule, and the type Azure's bill
// names in the id of each.
var billedInAzure = map[string]string{
	"azurerm_app_configuration":                      "Microsoft.AppConfiguration/configurationStores",
	"azurerm_application_gateway":                    "Microsoft.Network/applicationGateways",
	"azurerm_container_group":                        "Microsoft.ContainerInstance/containerGroups",
	"azurerm_container_registry":                     "Microsoft.ContainerRegistry/registries",
	"azurerm_dns_zone":                               "Microsoft.Network/dnszones",
	"azurerm_express_route_circuit":                  "Microsoft.Network/expressRouteCircuits",
	"azurerm_fabric_capacity":                        "Microsoft.Fabric/capacities",
	"azurerm_key_vault":                              "Microsoft.KeyVault/vaults",
	"azurerm_kubernetes_cluster":                     "Microsoft.ContainerService/managedClusters",
	"azurerm_lb":                                     "Microsoft.Network/loadBalancers",
	"azurerm_linux_virtual_machine":                  "Microsoft.Compute/virtualMachines",
	"azurerm_linux_virtual_machine_scale_set":        "Microsoft.Compute/virtualMachineScaleSets",
	"azurerm_log_analytics_workspace":                "Microsoft.OperationalInsights/workspaces",
	"azurerm_logic_app_workflow":                     "Microsoft.Logic/workflows",
	"azurerm_managed_disk":                           "Microsoft.Compute/disks",
	"azurerm_monitor_action_group":                   "Microsoft.Insights/actionGroups",
	"azurerm_mssql_database":                         "Microsoft.Sql/servers/main/databases",
	"azurerm_mssql_elasticpool":                      "Microsoft.Sql/servers/main/elasticPools",
	"azurerm_mysql_flexible_server":                  "Microsoft.DBforMySQL/flexibleServers",
	"azurerm_orchestrated_virtual_machine_scale_set": "Microsoft.Compute/virtualMachineScaleSets",
	"azurerm_postgresql_flexible_server":             "Microsoft.DBforPostgreSQL/flexibleServers",
	"azurerm_private_dns_zone":                       "Microsoft.Network/privateDnsZones",
	"azurerm_private_endpoint":                       "Microsoft.Network/privateEndpoints",
	"azurerm_public_ip":                              "Microsoft.Network/publicIPAddresses",
	"azurerm_service_plan":                           "Microsoft.Web/serverFarms",
	"azurerm_servicebus_namespace":                   "Microsoft.ServiceBus/namespaces",
	"azurerm_storage_account":                        "Microsoft.Storage/storageAccounts",
	"azurerm_storage_sync":                           "Microsoft.StorageSync/storageSyncServices",
	"azurerm_synapse_spark_pool":                     "Microsoft.Synapse/workspaces/main/bigDataPools",
	"azurerm_synapse_workspace":                      "Microsoft.Synapse/workspaces",
	"azurerm_virtual_machine":                        "Microsoft.Compute/virtualMachines",
	"azurerm_virtual_machine_scale_set":              "Microsoft.Compute/virtualMachineScaleSets",
	"azurerm_virtual_network_gateway":                "Microsoft.Network/virtualNetworkGateways",
	"azurerm_windows_virtual_machine":                "Microsoft.Compute/virtualMachines",
	"azurerm_windows_virtual_machine_scale_set":      "Microsoft.Compute/virtualMachineScaleSets",
}

// TestEachBillIDIsInTheFormABillWrites reads the id of a resource of each type
// that has a rule. A new rule needs its line in a table above.
func TestEachBillIDIsInTheFormABillWrites(t *testing.T) {
	set, err := Load(mappings.Files, nil)
	if err != nil {
		t.Fatal(err)
	}
	subnet := object(t, `{"id": "subnet-0abc", "arn": "arn:aws:ec2:eu-central-1:111122223333:subnet/subnet-0abc"}`, `{}`)
	seen := 0
	for _, m := range set.byType {
		if m.BillID == nil || !m.HasBillID() {
			continue
		}
		seen++
		state, ok := billedIDs[m.Type]
		if kind, azure := billedInAzure[m.Type]; azure {
			state.id = "/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/rg/providers/" + kind + "/one"
			state.attributes, ok = fmt.Sprintf(`{"id": %q}`, state.id), true
		}
		if !ok {
			t.Errorf("no table here holds the form a bill writes for %s", m.Type)
			continue
		}
		in := Input{After: object(t, state.attributes, `{}`), Referenced: func(path, other string) (plan.Object, bool) {
			return subnet, path == "subnet_id" && other == "aws_subnet"
		}}
		if id, why, err := m.BillIDOf(in); err != nil || why != "" || id != state.id {
			t.Errorf("%s: %q, %q, %v, want %q", m.Type, id, why, err, state.id)
		}
		if id, why, err := m.BillIDOf(Input{After: object(t, `{}`, `{}`)}); err != nil || why == "" || id != "" {
			t.Errorf("%s with no attribute stated: %q, %q, %v", m.Type, id, why, err)
		}
	}
	if want := len(billedIDs) + len(billedInAzure); seen != want {
		t.Errorf("%d types have a rule, and the tables hold %d", seen, want)
	}
}

// billedInParts are the types whose parts the bill divides between several ids,
// by a component, the attributes a state holds and the ids.
var billedInParts = map[string]struct {
	component, attributes string
	ids                   []string
}{
	"aws_elasticache_replication_group": {
		"extended support year 3",
		`{"arn": "arn:aws:elasticache:eu-central-1:111122223333:replicationgroup:sessions", "member_clusters": ["sessions-0001-001", "sessions-0001-002"]}`,
		[]string{"arn:aws:elasticache:eu-central-1:111122223333:cluster:sessions-0001-001", "arn:aws:elasticache:eu-central-1:111122223333:cluster:sessions-0001-002"},
	},
	"aws_rds_cluster": {
		"instance hours",
		`{"arn": "arn:aws:rds:eu-central-1:111122223333:cluster:orders", "cluster_resource_id": "cluster-ABC", "cluster_members": ["orders-instance-1", "orders-instance-2"]}`,
		[]string{"arn:aws:rds:eu-central-1:111122223333:db:orders-instance-1", "arn:aws:rds:eu-central-1:111122223333:db:orders-instance-2"},
	},
}

func TestABillDividesAPartBetweenIDs(t *testing.T) {
	set, err := Load(mappings.Files, nil)
	if err != nil {
		t.Fatal(err)
	}
	for kind, tc := range billedInParts {
		m, _ := set.Lookup("hashicorp/aws", kind)
		of := func(attributes, sensitive string) []string {
			ids, err := m.partBillIDs(tc.component, &evaluation{in: Input{After: databaseBefore(t, attributes, sensitive)}, m: m})
			if err != nil {
				t.Fatal(err)
			}
			return ids
		}
		if ids := of(tc.attributes, `{}`); !slices.Equal(ids, tc.ids) || !m.HasBillIDFor(tc.component) {
			t.Errorf("%s: %q, want %q", kind, ids, tc.ids)
		}
		// One id that is not known leaves the bill with a part no one names.
		for _, none := range [][2]string{{`{}`, `{}`}, {tc.attributes, `{"arn": true}`}, {strings.Replace(tc.attributes, `": ["`, `": [null, "`, 1), `{}`}} {
			if ids := of(none[0], none[1]); ids != nil {
				t.Errorf("%s of %s: %q", kind, none[0], ids)
			}
		}
	}
	group, _ := set.Lookup("hashicorp/aws", "aws_elasticache_replication_group")
	if _, why, err := group.BillIDOf(Input{}); err != nil || why != "no rule gives the id the bill writes for aws_elasticache_replication_group" || group.HasBillIDFor("backup storage") {
		t.Errorf("the group itself is named on the bill: %q, %v", why, err)
	}
}

// TestABillIDThatCannotBeOneIsNone reads values that no bill writes for a
// resource, and one the plan marks sensitive.
func TestABillIDThatCannotBeOneIsNone(t *testing.T) {
	set, err := Load(mappings.Files, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ provider, kind, attributes, sensitive, why string }{
		{"hashicorp/aws", "aws_ebs_volume", `{"id": "*"}`, `{}`, "the plan states no id a bill writes"},
		{"hashicorp/aws", "aws_ebs_volume", `{"id": ""}`, `{}`, "the plan states no id a bill writes"},
		{"hashicorp/aws", "aws_ebs_volume", `{"id": "` + strings.Repeat("v", MaxBillID+1) + `"}`, `{}`, "the plan states no id a bill writes"},
		{"hashicorp/aws", "aws_ebs_volume", `{"id": "vol-0abc"}`, `{"id": true}`, "the plan marks a value it depends on sensitive"},
		{"hashicorp/aws", "aws_ebs_volume", `{"id": null}`, `{}`, "id is not set in the plan, and the mapping gives no default"},
		{"hashicorp/azurerm", "azurerm_key_vault", `{"id": "https://example.vault.azure.net/"}`, `{}`, "the plan states no id a bill writes"},
		{"hashicorp/aws", "aws_kinesis_stream", `{"id": "clicks"}`, `{}`, "no rule gives the id the bill writes for aws_kinesis_stream"},
	} {
		m, _ := set.Lookup(tc.provider, tc.kind)
		if id, why, err := m.BillIDOf(Input{After: databaseBefore(t, tc.attributes, tc.sensitive)}); err != nil || id != "" || why != tc.why {
			t.Errorf("%s %.40s: %q, %q, %v, want %q", tc.kind, tc.attributes, id, why, err, tc.why)
		}
	}
}

// TestABillIDNamesPartsTheMappingHas refuses a rule that names no component,
// or a block in a component that is priced once.
func TestABillIDNamesPartsTheMappingHas(t *testing.T) {
	for parts, want := range map[string]string{
		`{names: []}`:                             "bill_id, part 1 names no component",
		`{names: [dis]}`:                          `bill_id names the part "dis", and no component's name starts so`,
		`{names: [disk], value: 'attr("none")'}`:  "bill_id, part disk: ",
		`{names: [disk], values: 'attr("kind")'}`: "bill_id, part disk: ",
		`{names: [disk], value: 'attr("kind")', values: '[attr("kind")]'}`: "bill_id, part disk has both a value and values",
		`{names: [disk], value: 'attr("block[each].subnet")'}`:             "only a component that states each has a block to read",
	} {
		_, err := load(t, remedied("bill_id: {value: 'attr(\"kind\")', parts: ["+parts+"]}\n"))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", parts, err, want)
		}
	}
}

// TestTheGuideListsEachTypeWithABillID holds the guide's table to the rules.
func TestTheGuideListsEachTypeWithABillID(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "infrastructure.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, _ := strings.Cut(string(data), "\n### The id on the bill\n")
	section, _, _ = strings.Cut(section, "\n### ")
	listed := map[string]bool{}
	for _, line := range strings.Split(section, "\n") {
		if types, _, isRow := strings.Cut(strings.TrimPrefix(line, "| "), " | "); isRow {
			for _, name := range regexp.MustCompile("`([a-z0-9_]+)`").FindAllStringSubmatch(types, -1) {
				listed[name[1]] = true
			}
		}
	}
	kinds := slices.Concat(slices.Collect(maps.Keys(billedIDs)), slices.Collect(maps.Keys(billedInAzure)), slices.Collect(maps.Keys(billedInParts)))
	slices.Sort(kinds)
	for _, kind := range slices.Compact(kinds) {
		if !listed[kind] {
			t.Errorf("the guide does not list %s", kind)
		}
		delete(listed, kind)
	}
	for kind := range listed {
		t.Errorf("the guide lists %s, which has no rule", kind)
	}
}
