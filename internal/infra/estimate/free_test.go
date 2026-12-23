package estimate

import (
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// changes is a plan of resources, each its type, its actions and the
// attributes on the side the change leaves or deletes. Its Google provider
// states a project and no region, as many do.
func freePlan(t *testing.T, resources ...[3]string) *plan.Plan {
	t.Helper()
	var list []string
	for _, r := range resources {
		provider, sides := "google", `"before": null, "after": `+r[2]
		if strings.HasPrefix(r[0], "azurerm_") {
			provider = "azurerm"
		}
		if strings.HasPrefix(r[0], "aws_") {
			provider = "aws"
		}
		if r[1] == "delete" {
			sides = `"before": ` + r[2] + `, "after": null`
		}
		list = append(list, `{"address": "`+r[0]+`.a", "mode": "managed", "type": "`+r[0]+`", "provider_name": "registry.terraform.io/hashicorp/`+provider+
			`", "change": {"actions": ["`+r[1]+`"], `+sides+`, "after_unknown": {}}}`)
	}
	p, err := plan.Parse([]byte(`{"format_version": "1.2", "timestamp": "2026-12-15T12:00:00Z", "resource_changes": [` + strings.Join(list, ",") +
		`], "configuration": {"provider_config": {"google": {"name": "google", "full_name": "registry.terraform.io/hashicorp/google", "expressions": {"project": {"constant_value": "example"}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// TestAFreeResourceIsNoMissingPrice prices a plan of resources with no
// charge of their own: none is unsupported, none is a row, and none needs a
// price. One whose attribute turns a charge on is unsupported, and the
// attribute is named.
func TestAFreeResourceIsNoMissingPrice(t *testing.T) {
	f := newFixture(t)
	p := freePlan(t,
		[3]string{"google_service_account", "create", `{}`},
		[3]string{"google_compute_subnetwork", "create", `{"region": "europe-west3", "log_config": []}`},
		[3]string{"google_compute_firewall", "delete", `{"log_config": []}`},
		[3]string{"google_sql_user", "create", `{"instance": "main"}`},
		[3]string{"azurerm_network_interface", "create", `{"auxiliary_sku": "None"}`},
		[3]string{"aws_vpc", "create", `{"cidr_block": "10.0.0.0/16"}`},
		[3]string{"aws_acm_certificate", "create", `{"options": [{"export": "DISABLED"}]}`},
		[3]string{"aws_lb_listener", "create", `{"port": 443}`},
		[3]string{"aws_ecs_cluster", "create", `{"setting": [{"name": "containerInsights", "value": "disabled"}]}`},
		[3]string{"aws_kms_alias", "create", `{"name": "alias/example"}`},
		[3]string{"aws_sns_topic_subscription", "create", `{"protocol": "sqs", "filter_policy_scope": "MessageAttributes"}`},
		[3]string{"aws_organizations_account", "create", `{"name": "example"}`},
		[3]string{"aws_accessanalyzer_analyzer", "create", `{"type": "ACCOUNT"}`},
		[3]string{"aws_codedeploy_deployment_group", "create", `{"on_premises_instance_tag_filter": []}`},
		[3]string{"aws_cloudwatch_log_stream", "create", `{"log_group_name": "example"}`},
		[3]string{"azurerm_monitor_autoscale_setting", "create", `{"enabled": true}`},
		[3]string{"azurerm_storage_management_policy", "create", `{}`},
		[3]string{"google_billing_budget", "create", `{}`},
		[3]string{"google_spanner_database_iam_member", "create", `{"role": "roles/spanner.databaseReader"}`},
		[3]string{"google_storage_notification", "create", `{"payload_format": "JSON_API_V1"}`},
		[3]string{"google_compute_region_network_endpoint_group", "create", `{"network_endpoint_type": "SERVERLESS"}`},
		[3]string{"google_dns_policy", "create", `{"enable_logging": false}`},
		[3]string{"google_compute_backend_service", "create", `{"enable_cdn": false, "custom_request_headers": []}`})
	result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range result.Resources {
		if partOf := map[string]string{"google_sql_user": "google_sql_database_instance", "aws_lb_listener": "aws_lb",
			"aws_kms_alias": "aws_kms_key", "aws_sns_topic_subscription": "aws_sns_topic", "aws_cloudwatch_log_stream": "aws_cloudwatch_log_group",
			"azurerm_storage_management_policy": "azurerm_storage_account", "google_storage_notification": "google_storage_bucket"}[r.Type]; r.Unsupported != "" || r.Free == "" || r.PartOf != partOf || r.ByUse {
			t.Errorf("%s: %+v", r.Address, r)
		}
	}
	if rows := result.Rows(RowOptions{}); len(rows) != 1 || rows[0].SkuMeter != "no charge of its own" || rows[0].ListCost.Sign() != 0 {
		t.Errorf("the rows are %+v, want one that says the plan costs nothing", rows)
	}
	if needs, unmapped, err := Needs(p, f.mappings, &usage.File{}, estimatetest.At); err != nil || len(needs) != 0 || len(unmapped) != 0 {
		t.Errorf("needs %v, unmapped %v, %v", needs, unmapped, err)
	}

	charged := freePlan(t,
		[3]string{"google_compute_subnetwork", "create", `{"region": "europe-west3", "log_config": [{"flow_sampling": 0.5}]}`},
		[3]string{"google_compute_firewall", "delete", `{"log_config": [{"metadata": "INCLUDE_ALL_METADATA"}]}`},
		[3]string{"azurerm_network_interface", "create", `{"auxiliary_sku": "A2"}`},
		[3]string{"aws_acm_certificate", "create", `{"options": [{"export": "ENABLED"}]}`},
		[3]string{"aws_acm_certificate", "create", `{"certificate_authority_arn": "arn:aws:acm-pca:eu-central-1:123456789012:certificate-authority/example"}`},
		[3]string{"aws_ecs_cluster", "create", `{"setting": [{"name": "containerInsights", "value": "enhanced"}]}`},
		[3]string{"aws_ecs_cluster", "create", `{"setting": [{"name": "containerInsights", "value": "enabled"}]}`},
		[3]string{"aws_sns_topic_subscription", "create", `{"protocol": "sqs", "filter_policy_scope": "MessageBody"}`},
		[3]string{"aws_accessanalyzer_analyzer", "create", `{"type": "ORGANIZATION_UNUSED_ACCESS"}`},
		[3]string{"aws_accessanalyzer_analyzer", "create", `{"type": "ACCOUNT_INTERNAL_ACCESS"}`},
		[3]string{"aws_codedeploy_deployment_group", "create", `{"on_premises_instance_tag_filter": [{"key": "role", "type": "KEY_ONLY"}]}`},
		[3]string{"google_compute_region_network_endpoint_group", "create", `{"network_endpoint_type": "INTERNET_FQDN_PORT"}`},
		[3]string{"google_dns_policy", "create", `{"enable_logging": true}`},
		[3]string{"google_compute_backend_service", "create", `{"enable_cdn": true}`},
		[3]string{"google_compute_backend_service", "create", `{"enable_cdn": false, "custom_request_headers": ["X-Country: {client_region}"]}`})
	if result, err = Run(Options{Plan: charged, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At}); err != nil {
		t.Fatal(err)
	}
	for i, charged := range []string{"log_config is set", "log_config is set", "auxiliary_sku is set", "options[0].export is ENABLED", "certificate_authority_arn is set",
		"setting[0].value is enhanced", "setting[0].value is enabled", "filter_policy_scope is MessageBody",
		"type is ORGANIZATION_UNUSED_ACCESS", "type is ACCOUNT_INTERNAL_ACCESS", "on_premises_instance_tag_filter is set",
		"network_endpoint_type is INTERNET_FQDN_PORT", "enable_logging is set", "enable_cdn is set", "custom_request_headers is set"} {
		if r := result.Resources[i]; r.Free != "" || r.Unsupported != charged+", which has a charge Costroid does not price yet" {
			t.Errorf("%s: %+v", r.Address, r)
		}
	}
}

// TestAMappingPricesATypeThatIsFreeOnlyAtSomeValues prices a parameter by
// its tier on either side of a change: it is free with no charge before or
// after, and the mapping prices it otherwise, also when the tier waits for
// the apply. A tier the provider fills in turns nothing on.
func TestAMappingPricesATypeThatIsFreeOnlyAtSomeValues(t *testing.T) {
	f := newFixture(t)
	advanced, standard := `{"tier": "Advanced"}`, `{"tier": "Standard"}`
	for _, c := range []struct {
		name, action, before, after, unknown, expressions string
		free                                              bool
		was, is                                           int
		unsupported                                       string
	}{
		{"made a standard one", "create", "null", standard, "{}", "{}", true, 0, 0, ""},
		{"kept a standard one", "update", standard, standard, "{}", "{}", true, 0, 0, ""},
		{"made an advanced one", "create", "null", advanced, "{}", "{}", false, 0, 1, ""},
		{"turned advanced", "update", standard, advanced, "{}", "{}", false, 0, 1, ""},
		{"turned standard", "update", advanced, standard, "{}", "{}", false, 1, 0, ""},
		{"removed an advanced one", "delete", advanced, "null", "{}", "{}", false, 1, 0, ""},
		{"filled in by the provider", "create", "null", "{}", `{"tier": true}`, "{}", true, 0, 0, ""},
		{"given and not known", "create", "null", "{}", `{"tier": true}`, `{"tier": {"references": ["terraform_data.a.output"]}}`, false, 0, 0, "tier decides, and is not known until apply"},
	} {
		p, err := plan.Parse([]byte(`{"format_version": "1.2", "timestamp": "2026-12-15T12:00:00Z", "resource_changes": [{"address": "aws_ssm_parameter.a", "mode": "managed",
			"type": "aws_ssm_parameter", "name": "a", "provider_name": "registry.terraform.io/hashicorp/aws",
			"change": {"actions": ["` + c.action + `"], "before": ` + c.before + `, "after": ` + c.after + `, "after_unknown": ` + c.unknown + `}}],
			"configuration": {"provider_config": {"aws": {"name": "aws", "full_name": "registry.terraform.io/hashicorp/aws", "expressions": {"region": {"constant_value": "eu-central-1"}}}},
			"root_module": {"resources": [{"address": "aws_ssm_parameter.a", "mode": "managed", "type": "aws_ssm_parameter", "name": "a", "provider_config_key": "aws", "expressions": ` + c.expressions + `}]}}}`))
		if err != nil {
			t.Fatal(err)
		}
		result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At})
		if err != nil {
			t.Fatal(err)
		}
		r := result.Resources[0]
		if (r.Free != "") != c.free || len(r.Before) != c.was || len(r.After) != c.is || !strings.Contains(r.Unsupported, c.unsupported) || (r.Unsupported != "") != (c.unsupported != "") {
			t.Errorf("a parameter %s: %+v", c.name, r)
		}
		needs, _, err := Needs(p, f.mappings, &usage.File{}, estimatetest.At)
		if err != nil || (len(needs) == 0) != (c.was+c.is == 0) {
			t.Errorf("a parameter %s needs %v, %v", c.name, needs, err)
		}
	}
}

// TestOnlyAResourceWhoseEveryPriceIsFoundCostsByUseAlone keeps apart the
// three ways a resource has no figure: nothing but its use costs, a price
// is missing, and a fixed charge has no price beside a part priced by use.
func TestOnlyAResourceWhoseEveryPriceIsFoundCostsByUseAlone(t *testing.T) {
	f := newFixture(t)
	bucket := func(region string) string {
		return `{"location": "` + region + `", "storage_class": "STANDARD"}`
	}
	for _, c := range []struct {
		name, kind, action, attributes string
		byUse                          bool
		unsupported                    string
	}{
		{"a bucket", "google_storage_bucket", "create", bucket("EUROPE-WEST3"), true, ""},
		{"a deleted bucket", "google_storage_bucket", "delete", bucket("EUROPE-WEST3"), false, ""},
		{"a bucket where no price is", "google_storage_bucket", "create", bucket("EUROPE-NORTH1"), false, "holds no prices of"},
		{"a VM of a size with no price", "azurerm_linux_virtual_machine", "create",
			`{"location": "westeurope", "size": "Standard_D2s_v99", "os_disk": [{"storage_account_type": "Standard_LRS"}]}`, false, "compute: westeurope sells no VM of size Standard_D2s_v99"},
	} {
		result, err := Run(Options{Plan: freePlan(t, [3]string{c.kind, c.action, c.attributes}), Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At})
		if err != nil {
			t.Fatal(err)
		}
		r := result.Resources[0]
		if r.ByUse != c.byUse || (r.Unsupported != "") != (c.unsupported != "") || !strings.Contains(r.Unsupported, c.unsupported) {
			t.Errorf("%s: by use %v, unsupported %q", c.name, r.ByUse, r.Unsupported)
		}
		if rows := result.Rows(RowOptions{}); (len(rows) == 1) != c.byUse {
			t.Errorf("%s: %d rows", c.name, len(rows))
		}
	}
}

// TestAnUnpricedAzapiResourceIsNamedByItsAzureType names what a resource of
// the azapi provider is, as its Terraform type is the same for all of them,
// and counts one of a provider that makes nothing in a cloud as free.
func TestAnUnpricedAzapiResourceIsNamedByItsAzureType(t *testing.T) {
	f := newFixture(t)
	const catalog = `{"type": "Microsoft.Purview/accounts@2021-12-01"}`
	for _, c := range []struct{ kind, provider, action, before, after, unknown, unsupported string }{
		{"azapi_resource", "azure/azapi", "create", "null", catalog, "{}", "no mapping prices Microsoft.Purview/accounts of azure/azapi yet"},
		{"azapi_resource", "Azure/azapi", "delete", catalog, "null", "{}", "no mapping prices Microsoft.Purview/accounts of azure/azapi yet"},
		{"azapi_resource", "azure/azapi", "create", "null", `{"type": "a text\nof two lines"}`, "{}", "no mapping prices azapi_resource of azure/azapi yet"},
		{"azapi_resource", "azure/azapi", "create", "null", "{}", `{"type": true}`, "no mapping prices azapi_resource of azure/azapi yet"},
		{"example_disk", "example/cloud", "create", "null", catalog, "{}", "no mapping prices example_disk of example/cloud yet"},
		{"random_id", "hashicorp/random", "create", "null", `{"byte_length": 4}`, "{}", ""},
	} {
		p, err := plan.Parse([]byte(`{"format_version": "1.2", "timestamp": "2026-12-15T12:00:00Z", "resource_changes": [{"address": "` + c.kind + `.a", "mode": "managed",
			"type": "` + c.kind + `", "name": "a", "provider_name": "registry.terraform.io/` + c.provider + `",
			"change": {"actions": ["` + c.action + `"], "before": ` + c.before + `, "after": ` + c.after + `, "after_unknown": ` + c.unknown + `}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At})
		if err != nil {
			t.Fatal(err)
		}
		if r := result.Resources[0]; r.Unsupported != c.unsupported || (r.Free != "") != (c.unsupported == "") {
			t.Errorf("%s of %s: %+v, want %q", c.kind, c.provider, r, c.unsupported)
		}
	}
}
