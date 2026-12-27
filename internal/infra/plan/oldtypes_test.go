package plan

import (
	"fmt"
	"strings"
	"testing"
)

// TestAnOldTypeReadsAsTheOneThatTookItsPlace reads a plan of types that newer
// versions of azurerm do not have.
func TestAnOldTypeReadsAsTheOneThatTookItsPlace(t *testing.T) {
	parse := func(kind, after, unknown string) Resource {
		t.Helper()
		p, err := Parse(fmt.Appendf(nil, `{"format_version": "1.2", "resource_changes": [{"address": "%s.a", "mode": "managed", "type": %q, "name": "a",
			"provider_name": "registry.terraform.io/hashicorp/azurerm", "change": {"actions": ["create"], "before": null, "after": %s, "after_unknown": %s}}]}`, kind, kind, after, unknown))
		if err != nil {
			t.Fatal(err)
		}
		return p.Resources[0]
	}
	plan := parse("azurerm_app_service_plan", `{"location": "westeurope", "kind": "Linux", "reserved": true, "sku": [{"tier": "PremiumV2", "size": "P1V2", "capacity": 3}]}`, `{"id": true}`)
	if plan.Address != "azurerm_app_service_plan.a" || plan.Type != "azurerm_service_plan" || plan.Untold != "" {
		t.Errorf("the plan reads as %s of type %s, untold %q", plan.Address, plan.Type, plan.Untold)
	}
	for path, want := range map[string]string{"location": "westeurope", "os_type": "Linux", "sku_name": "P1v2", "worker_count": "3"} {
		if v, err := plan.After.Get(path); err != nil || v.State != Known || fmt.Sprint(v.Raw) != want {
			t.Errorf("%s is %v, %v, want %s", path, v, err, want)
		}
	}
	if as := plan.WrittenAs(); as != "azurerm_app_service_plan" {
		t.Errorf("the plan is written as %q", as)
	}
	for sentence, want := range map[string]string{
		"worker_count defaulted to 1: the azurerm_service_plan states none": "sku[0].capacity defaulted to 1: the azurerm_app_service_plan states none",
		"an azurerm_linux_web_app runs on it":                               "an azurerm_linux_web_app runs on it",
	} {
		if got := plan.Words(sentence); got != want {
			t.Errorf("%q is written as %q, want %q", sentence, got, want)
		}
	}
	// The tier stands beside the size, so one setting does not change it.
	if size, zones := plan.Setting("sku_name"), plan.Setting("zone_balancing_enabled"); size != "" || zones != "zone_balancing_enabled" {
		t.Errorf("sku_name is the setting %q and zone_balancing_enabled %q", size, zones)
	}
	if v, err := plan.After.Get("id"); err != nil || v.State != Unknown {
		t.Errorf("id is %v, %v, want one that waits for the apply", v, err)
	}
	for _, c := range []struct{ kind, after, unknown, as, untold string }{
		{"azurerm_app_service_plan", `{"sku": [{"tier": "Standard"}]}`, `{"sku": [{"size": true}]}`, "azurerm_service_plan", "sku[0].size is not known until the apply"},
		{"azurerm_app_service_plan", `{"sku": [{"tier": "Isolated", "size": "I1"}]}`, `{}`, "azurerm_service_plan", "sku[0].size is I1, which this release does not read"},
		{"azurerm_app_service_plan", `{"is_xenon": true, "sku": [{"tier": "PremiumV3", "size": "P1v3"}]}`, `{}`, "azurerm_service_plan", "Windows containers"},
		{"azurerm_app_service", `{"name": "a"}`, `{}`, "azurerm_linux_web_app", ""},
		{"azurerm_sql_server", `{"name": "a"}`, `{}`, "azurerm_mssql_server", ""},
		{"azurerm_mysql_server", `{"sku_name": "GP_Gen5_2"}`, `{}`, "azurerm_mysql_server", "MySQL Single Server is retired"},
		{"azurerm_sql_database", `{"name": "a"}`, `{}`, "azurerm_sql_database", "An azurerm_mssql_database makes the same database"},
	} {
		if r := parse(c.kind, c.after, c.unknown); r.Type != c.as || (c.untold == "") != (r.Untold == "") || !strings.Contains(r.Untold, c.untold) {
			t.Errorf("%s of %s reads as %s, untold %q, want %s and %q", c.kind, c.after, r.Type, r.Untold, c.as, c.untold)
		}
	}
}

// TestAListOfOldTypesSaysWhatEachIs refuses a list that does not.
func TestAListOfOldTypesSaysWhatEachIs(t *testing.T) {
	for text, want := range map[string]string{
		"schema: costroid.old/v2\n": "this release reads costroid.old/v1",
		"schema: costroid.old/v1\ntypes:\n  aws_a_b: {reason: It is gone.}\n":                               "needs the form of a type",
		"schema: costroid.old/v1\ntypes:\n  azurerm_a_b: {}\n":                                              "needs one of as and reason",
		"schema: costroid.old/v1\ntypes:\n  azurerm_a_b: {as: azurerm_c_d, reason: It is gone.}\n":          "needs one of as and reason",
		"schema: costroid.old/v1\ntypes:\n  azurerm_a_b: {as: azurerm_c_d, settings: {size: {from: ''}}}\n": "azurerm_a_b",
		"schema: costroid.old/v1\ntypes:\n  azurerm_a_b: {as: azurerm_c_d, setting: {}}\n":                  "not found",
	} {
		if _, err := readOldTypes([]byte(text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q is read with %v, want %q", text, err, want)
		}
	}
}
