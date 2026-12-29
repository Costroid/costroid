package estimate

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

const (
	whatIfGroup = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shop"
	whatIfFarm  = whatIfGroup + "/providers/Microsoft.Web/serverfarms/shop-plan"
)

// farm is an App Service plan of a what-if, with a number of instances.
func farm(instances int) string {
	return fmt.Sprintf(`{"id": %q, "name": "shop-plan", "type": "Microsoft.Web/serverfarms", "location": "westeurope", "kind": "linux", "sku": {"name": "P1v3", "capacity": %d}, "properties": {"reserved": true}}`, whatIfFarm, instances)
}

func whatIf(changes ...string) []byte {
	return []byte(`{"status": "Succeeded", "changes": [` + strings.Join(changes, ",") + `]}`)
}

// TestAWhatIfAddsWhatItsChangeTypeSays prices one plan of one instance, at
// 121.272 a month, under each change type. Where the result does not tell the
// change, the plan is named and no figure is given.
func TestAWhatIfAddsWhatItsChangeTypeSays(t *testing.T) {
	f := newFixture(t)
	const one, two = "121.272", "242.544"
	for _, c := range []struct {
		kind, before, after      string
		wantBefore, wantAfter    string
		unsupported, unpricedWas string
	}{
		{kind: "Create", after: farm(1), wantBefore: "0", wantAfter: one},
		{kind: "Delete", before: farm(1), wantBefore: one, wantAfter: "0"},
		{kind: "Modify", before: farm(1), after: farm(2), wantBefore: one, wantAfter: two},
		{kind: "NoChange", before: farm(1), after: farm(1), wantBefore: one, wantAfter: one},
		{kind: "NoChange", before: farm(1), wantBefore: one, wantAfter: one},
		{kind: "nochange", after: farm(1), wantBefore: one, wantAfter: one},
		{kind: "Ignore", before: farm(1), after: farm(1), wantBefore: "0", wantAfter: "0"},
		{kind: "Create", wantBefore: "0", wantAfter: "0", unsupported: "does not hold its properties"},
		{kind: "Modify", after: farm(2), wantBefore: "0", wantAfter: "0", unsupported: "does not hold its properties"},
		{kind: "Deploy", wantBefore: "0", wantAfter: "0", unsupported: "does not hold its properties"},
		{kind: "Unsupported", after: farm(1), wantBefore: "0", wantAfter: "0", unsupported: "could not work out"},
		{kind: "Detach", before: farm(1), after: farm(1), wantBefore: "0", wantAfter: "0", unsupported: "does not know"},
	} {
		change := fmt.Sprintf(`{"changeType": %q, "resourceId": %q, "symbolicName": "plan"`, c.kind, whatIfFarm)
		if c.before != "" {
			change += `, "before": ` + c.before
		}
		if c.after != "" {
			change += `, "after": ` + c.after
		}
		result := estimateOf(t, f, whatIf(change+"}"), &usage.File{})
		before, after := result.Totals()
		if before.String() != c.wantBefore || after.String() != c.wantAfter {
			t.Errorf("%s: before %s, after %s, want %s and %s", c.kind, before, after, c.wantBefore, c.wantAfter)
		}
		switch {
		case c.kind == "Ignore":
			if len(result.Resources) != 0 {
				t.Errorf("a resource the deployment does not touch is in the estimate: %s", summary(result))
			}
		case len(result.Resources) != 1 || result.Resources[0].Address != "Microsoft.Web/serverfarms.plan":
			t.Errorf("%s: %s", c.kind, summary(result))
		case (c.unsupported == "") != (result.Resources[0].Unsupported == "") || !strings.Contains(result.Resources[0].Unsupported, c.unsupported):
			t.Errorf("%s: unsupported says %q, want %q", c.kind, result.Resources[0].Unsupported, c.unsupported)
		}
	}
}

// TestAFreeTypeIsFreeWhateverTheWhatIfTells reads types with no charge from a
// result that holds no property of theirs. One that a setting can turn a
// charge on for is not told to be free.
func TestAFreeTypeIsFreeWhateverTheWhatIfTells(t *testing.T) {
	f := newFixture(t)
	for kind, free := range map[string]bool{
		"Microsoft.Network/virtualNetworks": true, "Microsoft.ManagedIdentity/userAssignedIdentities": true,
		"Microsoft.Insights/diagnosticSettings": false, "Microsoft.Resources/deployments": false,
	} {
		id := whatIfGroup + "/providers/" + kind + "/shop"
		result := estimateOf(t, f, whatIf(fmt.Sprintf(`{"changeType": "Deploy", "resourceId": %q}`, id)), &usage.File{})
		if got := result.Resources[0]; (got.Free != "") != free || (got.Unsupported != "") == free {
			t.Errorf("%s: free %q, unsupported %q", kind, got.Free, got.Unsupported)
		}
	}
}

// TestNoValueOfAWhatIfIsPrinted plants a password in every property of the
// golden results that no price reads, and in each text Azure writes beside
// them: none of it is in the estimate, its rows or its usage keys.
func TestNoValueOfAWhatIfIsPrinted(t *testing.T) {
	f := newFixture(t)
	const password = "Hunter2-Tr0ub4dor"
	for _, name := range []string{"az-whatif-group", "az-whatif-subscription"} {
		doc := readDocument(t, "testdata/plans/"+name)
		planted := 0
		plant := func(object map[string]any, keys ...string) {
			for _, key := range keys {
				object[key] = password
				planted++
			}
		}
		for _, change := range doc.changes() {
			plant(change, "unsupportedReason")
			change["delta"] = []any{map[string]any{"path": "properties.administratorLoginPassword", "before": password, "after": password, "propertyChangeType": "Modify"}}
			for _, side := range []string{"before", "after"} {
				of, _ := change[side].(map[string]any)
				if of == nil {
					continue
				}
				plant(of, "managedBy", "administratorLoginPassword")
				of["tags"] = map[string]any{"secret": password, password: "x"}
				if properties, _ := of["properties"].(map[string]any); properties != nil {
					plant(properties, "administratorLoginPassword", "customData")
					properties["siteConfig"] = map[string]any{"appSettings": []any{map[string]any{"name": "DB", "value": password}}}
				}
			}
		}
		if planted < 20 {
			t.Fatalf("only %d places hold the password", planted)
		}
		data := doc.with(doc.changes())
		result := estimateOf(t, f, data, &usage.File{})
		printed := summary(result) + string(rowsOf(t, result, data)) + fmt.Sprintf("%+v", keysOf(t, f, data, nil))
		if strings.Contains(strings.ToLower(printed), strings.ToLower(password)) {
			t.Errorf("%s: the password is printed", name)
		}
		for _, id := range []string{"00000000-0000", "/subscriptions/"} {
			if strings.Contains(printed, id) {
				t.Errorf("%s: the estimate names the subscription", name)
			}
		}
	}
}

// TestEveryReasonOfAWhatIfNamesTheDeployment reads the reasons of a result
// that knows nothing: an apply is a word of Terraform's.
func TestEveryReasonOfAWhatIfNamesTheDeployment(t *testing.T) {
	f := newFixture(t)
	for _, name := range []string{"az-whatif-group", "az-whatif-subscription"} {
		doc := readDocument(t, "testdata/plans/"+name)
		changes := slices.DeleteFunc(doc.changes(), func(change map[string]any) bool { return change["after"] == nil })
		for _, change := range changes {
			after := change["after"].(map[string]any)
			for key := range after {
				if !slices.Contains([]string{"id", "name", "type", "location"}, key) {
					after[key] = "[reference('later').value]"
				}
			}
		}
		if got := summary(estimateOf(t, f, doc.with(changes), &usage.File{})); strings.Contains(got, "apply") || !strings.Contains(got, "until the deployment") {
			t.Errorf("%s: %s", name, got)
		}
	}
}

// TestTheTwoFormsOfAWhatIfReadAlike writes the changes as Azure's command
// does, at the top, and as its API does, under properties.
func TestTheTwoFormsOfAWhatIfReadAlike(t *testing.T) {
	f := newFixture(t)
	doc := readDocument(t, "testdata/plans/az-whatif-group")
	flat := doc.with(doc.changes())
	inner, err := json.Marshal(map[string]any{"status": "Succeeded", "properties": map[string]any{"changes": doc["changes"]}})
	if err != nil {
		t.Fatal(err)
	}
	if a, b := summary(estimateOf(t, f, flat, nil)), summary(estimateOf(t, f, inner, nil)); a != b {
		t.Errorf("the two forms differ:\n%s\n%s", a, b)
	}
	if p, err := plan.Parse(inner); err != nil || p.WhatIf.Untouched != 1 {
		t.Errorf("the untouched resource is not counted: %v", err)
	}
}

// TestABackupOfAWhatIfReadsItsVault prices the backups of a VM in a vault
// the deployment makes. The redundancy of the vault is in the name of their
// price, and only the vault states it.
func TestABackupOfAWhatIfReadsItsVault(t *testing.T) {
	f := newFixture(t)
	const vault = whatIfGroup + "/providers/Microsoft.RecoveryServices/vaults/safe"
	create := func(id, name, properties string) string {
		return fmt.Sprintf(`{"changeType": "Create", "resourceId": %q, "symbolicName": %q, "after": {"id": %q, "location": "westeurope", "properties": %s}}`, id, name, id, properties)
	}
	const items = "/backupFabrics/Azure/protectionContainers/"
	file, err := usage.Parse([]byte(`version: 1
resources:
  azurerm_backup_protected_vm: {protected_gb: 100, backup_gb: 200}
`))
	if err != nil {
		t.Fatal(err)
	}
	for redundancy, name := range map[string]string{"LocallyRedundant": "LRS", "GeoRedundant": "GRS"} {
		result := estimateOf(t, f, whatIf(
			create(vault, "safe", fmt.Sprintf(`{"redundancySettings": {"standardTierStorageRedundancy": %q, "crossRegionRestore": "Disabled"}}`, redundancy)),
			create(vault+items+"iaasvmcontainer;web/protectedItems/vm;web", "web", `{"protectedItemType": "Microsoft.Compute/virtualMachines"}`),
		), file)
		found := false
		for _, resource := range result.Resources {
			for _, part := range resource.After {
				if part.Component == "backup storage" {
					found = true
					if part.Quantity.String() != "200" || !strings.Contains(part.SkuPriceID, "Standard "+name+" Data Stored") {
						t.Errorf("%s: %+v", redundancy, part)
					}
				}
			}
		}
		if !found {
			t.Errorf("%s: no price of the backups: %s", redundancy, summary(result))
		}
	}
}
