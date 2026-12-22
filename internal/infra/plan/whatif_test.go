package plan

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const (
	aSubscription = "/subscriptions/00000000-0000-0000-0000-000000000000"
	aGroup        = aSubscription + "/resourceGroups/shop"
)

// whatIfOfChanges reads a what-if of the changes given.
func whatIfOfChanges(t *testing.T, changes ...string) *Plan {
	t.Helper()
	p, err := Parse([]byte(`{"status": "Succeeded", "error": null, "potentialChanges": null, "diagnostics": null, "changes": [` + strings.Join(changes, ",") + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// created is a change that creates the resource with an ID, with more keys of
// its snapshot and of the change.
func created(id, snapshot, change string) string {
	return fmt.Sprintf(`{"changeType": "Create", "resourceId": %q, "after": {"id": %q%s}%s}`, id, id, snapshot, change)
}

func addressesOf(p *Plan) []string {
	var out []string
	for _, r := range p.Resources {
		out = append(out, r.Address)
	}
	slices.Sort(out)
	return out
}

func at(t *testing.T, p *Plan, address string) Resource {
	t.Helper()
	n := slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == address })
	if n < 0 {
		t.Fatalf("the plan has no %s, and has %q", address, addressesOf(p))
	}
	return p.Resources[n]
}

// TestAFileThatIsNoWhatIfOrFailedIsRefused reads what a person may hand over
// in place of a what-if. Each refusal says what to give, and none repeats a
// text of the file.
func TestAFileThatIsNoWhatIfOrFailedIsRefused(t *testing.T) {
	const secret = "Hunter2"
	for _, c := range []struct{ name, file, want string }{
		{"an empty file", " \n", "the file is empty: the command that writes it failed, or wrote nothing"},
		{"a failed what-if", `{"status": "Failed", "error": {"code": "InvalidTemplate", "message": "the password Hunter2 is too short"}, "changes": null}`, "the what-if did not succeed"},
		{"an error of the API", `{"error": {"code": "AuthorizationFailed", "message": "Hunter2"}}`, "the what-if did not succeed"},
		{"an error beside changes", `{"status": "Succeeded", "error": {"code": "Hunter2"}, "changes": []}`, "the what-if did not succeed"},
		{"one that still runs", `{"status": "Hunter2", "changes": []}`, "the what-if did not succeed"},
		{"a stack's what-if", `{"id": "x", "properties": {"changes": {"resourceChanges": [{"id": "Hunter2"}]}, "provisioningState": "succeeded"}}`, "has a shape this release does not read"},
		{"changes that are texts", `{"status": "Succeeded", "changes": ["Hunter2"]}`, "has a shape this release does not read"},
		{"an ARM template", `{"$schema": "https://schema.management.azure.com/schemas/2019-04-01/deploymentTemplate.json#", "resources": [{"name": "Hunter2"}]}`, "az deployment group what-if --no-pretty-print"},
		{"a Bicep snapshot", `{"predictedResources": [{"name": "Hunter2"}], "diagnostics": []}`, "az deployment group what-if --no-pretty-print"},
	} {
		_, err := Parse([]byte(c.file))
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), secret) {
			t.Errorf("%s: %v, want %q in it", c.name, err, c.want)
		}
	}
}

// TestAPlanIsNotAWhatIf reads a Terraform plan that holds the keys of a
// what-if beside its own.
func TestAPlanIsNotAWhatIf(t *testing.T) {
	p, err := Parse([]byte(`{"format_version": "1.2", "status": "Failed", "changes": [], "resource_changes": []}`))
	if err != nil || p.WhatIf != nil {
		t.Errorf("a plan of Terraform reads as a what-if: %v", err)
	}
}

// TestAWhatIfNamesEachResourceOnce holds the addresses: a type with its
// symbolic name, the name where that is not told or not the only one, the
// group where two names are alike, and never a subscription.
func TestAWhatIfNamesEachResourceOnce(t *testing.T) {
	other := aSubscription + "/resourceGroups/jobs"
	elsewhere := "/subscriptions/11111111-1111-1111-1111-111111111111/resourceGroups/shop"
	const farm, disk, vault = "/providers/Microsoft.Web/serverfarms/", "/providers/Microsoft.Compute/disks/", "/providers/Microsoft.KeyVault/vaults/"
	p := whatIfOfChanges(t,
		created(aGroup+farm+"one", "", `, "symbolicName": "plan"`),
		created(aGroup+farm+"two", "", `, "symbolicName": "plans[1]"`),
		created(aGroup+disk+"data", "", `, "symbolicName": "disk"`),
		created(other+disk+"logs", "", `, "symbolicName": "disk"`),
		created(aGroup+vault+"keys", "", ""),
		created(other+vault+"keys", "", ""),
		created(elsewhere+vault+"keys", "", ""),
		created(aGroup+"/providers/Microsoft.Sql/servers/shop/databases/orders", "", `, "symbolicName": "orders; quality complete"`),
		created(aGroup+vault+"keys/providers/Microsoft.Authorization/locks/keep", "", ""),
		created(aGroup+vault+"a;b", "", ""),
		created(aSubscription+"/resourceGroups/new", "", ""),
		created("/subscriptions/11111111-1111-1111-1111-111111111111/resourceGroups/new", "", ""),
		`{"changeType": "Create", "resourceId": "[format('{0}', parameters('p'))]", "after": {"type": "Microsoft.Web/sites", "name": "[parameters('p')]"}}`,
		`{"changeType": "Unsupported", "resourceId": "[resourceId('x')]"}`,
		`{"changeType": "Create", "identifiers": {"uniqueName": "x"}, "extension": {"name": "MicrosoftGraph"}, "after": {}}`,
	)
	want := []string{
		"MicrosoftGraph/(name not known)",
		"Microsoft.Authorization/locks/keep",
		"Microsoft.Compute/disks/data",
		"Microsoft.Compute/disks/logs",
		"Microsoft.KeyVault/vaults/(name not known)",
		"Microsoft.Resources/resourceGroups/new",
		"Microsoft.Resources/resourceGroups/new (2)",
		"Microsoft.Sql/servers/databases/shop/orders",
		"Microsoft.Web/serverfarms.plan",
		"Microsoft.Web/serverfarms.plans[1]",
		"Microsoft.Web/sites/(name not known)",
		"jobs/Microsoft.KeyVault/vaults/keys",
		"resource/(name not known)",
		"shop/Microsoft.KeyVault/vaults/keys",
		"shop/Microsoft.KeyVault/vaults/keys (2)",
	}
	slices.Sort(want)
	if got := addressesOf(p); !slices.Equal(got, want) {
		t.Errorf("the addresses are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestAWhatIfListsAResourceOnce reads a resource two modules deploy, and one
// that is ignored beside the change to it.
func TestAWhatIfListsAResourceOnce(t *testing.T) {
	id := aGroup + "/providers/Microsoft.Compute/disks/data"
	p := whatIfOfChanges(t,
		`{"changeType": "Ignore", "resourceId": "`+strings.ToUpper(id)+`", "before": {}}`,
		created(id, `, "sku": {"name": "Premium_LRS"}`, ""),
		created(id, `, "sku": {"name": "Premium_LRS"}`, ""),
	)
	if len(p.Resources) != 1 || p.WhatIf.Untouched != 0 {
		t.Errorf("%d resources and %d untouched, want 1 and 0", len(p.Resources), p.WhatIf.Untouched)
	}
}

// TestTheActionsOfAWhatIf reads each change type as the actions a plan of
// Terraform states for the same change, and why the resource has no price. The
// types are Azure's words, in any case.
func TestTheActionsOfAWhatIf(t *testing.T) {
	const both, before, after = `"before": {"id": "x"}, "after": {"id": "x"}`, `"before": {"id": "x"}`, `"after": {"id": "x"}`
	for _, c := range []struct{ kind, sides, actions, untold string }{
		{"Create", both, "create", ""},
		{"create", after, "create", ""},
		{"Delete", both, "delete", ""},
		{"Modify", both, "update", ""},
		{"NoChange", both, "no-op", ""},
		{"NoChange", before, "no-op", ""},
		{"NoChange", after, "no-op", ""},
		{"Modify", after, "update", "does not hold its properties"},
		{"Modify", before, "update", "does not hold its properties"},
		{"Create", before, "create", "does not hold its properties"},
		{"Delete", after, "delete", "does not hold its properties"},
		{"Deploy", `"before": null`, "create", "does not hold its properties"},
		{"Deploy", both, "update", "does not know"},
		{"Unsupported", after, "create", "could not work out"},
		{"Unsupported", both, "update", "could not work out"},
	} {
		p := whatIfOfChanges(t, fmt.Sprintf(`{"changeType": %q, "resourceId": %q, %s}`, c.kind, aGroup+"/providers/Microsoft.Compute/disks/data", c.sides))
		r := at(t, p, "Microsoft.Compute/disks/data")
		if !slices.Equal(r.Actions, []string{c.actions}) || (r.Untold == "") != (c.untold == "") || !strings.Contains(r.Untold, c.untold) || r.Type != "azurerm_managed_disk" {
			t.Errorf("%s with %s: %v of %s, %q; want %s, %q", c.kind, c.sides, r.Actions, r.Type, r.Untold, c.actions, c.untold)
		}
	}
}

// TestAWhatIfNamesTheTypeOfWhatItCannotPrice reads resources that are none of
// the azapi table's: one whose ID nobody can work out, those of extensions, and
// IDs that name no resource.
func TestAWhatIfNamesTheTypeOfWhatItCannotPrice(t *testing.T) {
	extension := func(name string) string {
		return `{"changeType": "Create", "extension": {"name": "` + name + `"}, "after": {}}`
	}
	for change, want := range map[string]string{
		`{"changeType": "Unsupported", "resourceId": "[resourceId('x')]"}`: "resource",
		extension("Kubernetes"):                                                  "Kubernetes",
		extension("Hunter2 is it"):                                               "extension",
		created(aSubscription, "", ""):                                           "resource",
		created(aSubscription+"/locations/westeurope", "", ""):                   "resource",
		created(aGroup+"/moves/x", "", ""):                                       "resource",
		created(aGroup+"/providers/Microsoft.Compute", "", ""):                   "resource",
		created(aGroup+"/providers/Microsoft.Compute/disks", "", ""):             "resource",
		created(aGroup+"/providers/Microsoft.Compute/disks/data/more", "", ""):   "resource",
		created(aGroup+"/providers/Microsoft.Example/things/x", "", ""):          "Microsoft.Example/things",
		created(aGroup+"/providers/Microsoft.Example/things/x/parts/y/", "", ""): "Microsoft.Example/things/parts",
	} {
		p := whatIfOfChanges(t, change)
		if len(p.Resources) != 1 || p.Resources[0].Type != want {
			t.Errorf("%s reads as %+v, want one %s", change, p.Resources, want)
		}
	}
}

// TestTheLocationOfAWhatIf reads where a resource is: its own word, the
// group's, or the one it had, and nothing where only the deployment tells.
func TestTheLocationOfAWhatIf(t *testing.T) {
	const disk = "/providers/Microsoft.Compute/disks/data"
	group := func(location string) string { return created(aGroup, `, "location": "`+location+`"`, "") }
	update := func(before, after string) string {
		return fmt.Sprintf(`{"changeType": "Modify", "resourceId": %q, "before": {"location": %q}, "after": {"location": %q}}`, aGroup+disk, before, after)
	}
	for _, c := range []struct {
		name    string
		changes []string
		want    Value
	}{
		{"its own", []string{created(aGroup+disk, `, "location": "West Europe"`, "")}, Value{Raw: "westeurope"}},
		{"the group's", []string{created(aGroup+disk, `, "location": "[resourceGroup().location]"`, ""), group("North Europe")}, Value{Raw: "northeurope"}},
		{"a group that is not listed", []string{created(aGroup+disk, `, "location": "[resourceGroup().location]"`, "")}, Value{State: Unknown}},
		{"a group whose own is not known", []string{created(aGroup+disk, `, "location": "[resourceGroup().location]"`, ""), group("[parameters('l')]")}, Value{State: Unknown}},
		{"an expression", []string{created(aGroup+disk, `, "location": "[parameters('l')]"`, "")}, Value{State: Unknown}},
		{"none", []string{created(aGroup+disk, "", "")}, Value{State: Null}},
		{"the one it had", []string{update("westeurope", "[parameters('l')]")}, Value{Raw: "westeurope"}},
		{"the one it had, for one left out", []string{update("westeurope", "")}, Value{Raw: "westeurope"}},
	} {
		p := whatIfOfChanges(t, c.changes...)
		got, err := at(t, p, "Microsoft.Compute/disks/data").After.Get("location")
		if err != nil || got != c.want {
			t.Errorf("%s: %+v, %v, want %+v", c.name, got, err, c.want)
		}
	}
}

// TestAWhatIfStatesWhatEveryResourceHas reads the name, the ID, the tags and
// the parent of a resource, which no type's own properties hold, and a
// resource what-if tells nothing of.
func TestAWhatIfStatesWhatEveryResourceHas(t *testing.T) {
	server := aGroup + "/providers/Microsoft.Sql/servers/shop"
	p := whatIfOfChanges(t,
		created(server+"/databases/orders", `, "tags": {"team": "[parameters('t')]", "env": "test"}`, ""),
		created(server+"/databases/stock", "", ""),
		`{"changeType": "Modify", "resourceId": "`+server+`/databases/later"}`,
		`{"changeType": "Ignore", "resourceId": "`+server+`", "before": {"id": "x"}}`,
	)
	orders := at(t, p, "Microsoft.Sql/servers/databases/shop/orders")
	for path, want := range map[string]Value{
		"id": {Raw: server + "/databases/orders"}, "name": {Raw: "orders"}, "server_id": {Raw: server}, "tags.env": {Raw: "test"},
	} {
		if got, err := orders.After.Get(path); err != nil || got != want {
			t.Errorf("%s is %+v, %v, want %+v", path, got, err, want)
		}
	}
	if v, err := at(t, p, "Microsoft.Sql/servers/databases/shop/stock").After.Get("tags"); err != nil || v.State != Null {
		t.Errorf("the tags nobody states are %+v, %v", v, err)
	}
	if later := at(t, p, "Microsoft.Sql/servers/databases/shop/later").Azure; !strings.Contains(later.UntoldBefore, "body is not known") || !strings.Contains(later.UntoldAfter, "body is not known") {
		t.Errorf("a resource what-if tells nothing of has %q and %q", later.UntoldBefore, later.UntoldAfter)
	}
	if _, ok := p.Referenced(orders, "server_id", "azurerm_mssql_server"); !ok {
		t.Error("the database names no server")
	}
	databases, ok := p.ReferrerAddresses(p.ofType["azurerm_mssql_server"][0], "azurerm_mssql_database", "server_id", true)
	if of := p.ofType["azurerm_mssql_server"][0].Address; !ok || len(databases) != 3 || of != "Microsoft.Sql/servers/shop, which the deployment does not touch" {
		t.Errorf("%q names %q, %v", of, databases, ok)
	}
}

// TestAnExpressionIsAValueOnlyTheDeploymentTells reads each text in brackets.
func TestAnExpressionIsAValueOnlyTheDeploymentTells(t *testing.T) {
	for text, want := range map[string]State{
		"[parameters('sku')]": Unknown, "[reference('x').sku]": Unknown,
		"[[literal]": Known, "Premium_LRS": Known, "[open": Known, "": Known,
	} {
		sku, _ := json.Marshal(text)
		p := whatIfOfChanges(t, created(aGroup+"/providers/Microsoft.Network/ipGroups/x", `, "properties": {"list": [{"a": `+string(sku)+`}, 7]}`, ""))
		r := p.Resources[0]
		v, _ := r.Azure.body.property("properties")
		if v.State != Known {
			t.Fatalf("%q: the properties are %+v", text, v)
		}
		if got := r.Azure.body.each("properties.list[].a"); len(got) != 2 || got[0].State != want || got[1].State != Null {
			t.Errorf("%q reads as %+v, want %v", text, got, want)
		}
	}
}

// TestADiagnosticMakesAWhatIfPartial reads what Azure warns of. A word it
// gives may stand in a sentence, and a text it gives may not.
func TestADiagnosticMakesAWhatIfPartial(t *testing.T) {
	p, err := Parse([]byte(`{"status": "succeeded", "changes": [], "diagnostics": [
		{"level": "Warning", "code": "NestedDeploymentShortCircuited", "message": "Hunter2"},
		{"level": "warning", "code": "NestedDeploymentShortCircuited"},
		{"level": "Error", "code": "Hunter2 is the password"},
		{"level": "Info", "code": "Noted"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if !p.Partial || p.WhatIf.Diagnostics != 3 || !slices.Equal(p.WhatIf.Codes, []string{"NestedDeploymentShortCircuited"}) {
		t.Errorf("partial %v, %+v", p.Partial, p.WhatIf)
	}
	if p := whatIfOfChanges(t); p.Partial || p.WhatIf.Diagnostics != 0 {
		t.Errorf("a what-if with no diagnostic is partial: %+v", p.WhatIf)
	}
}

// TestANestedDeploymentIsNamedWhenItsResourcesAreNot reads the deployments
// inside a deployment.
func TestANestedDeploymentIsNamedWhenItsResourcesAreNot(t *testing.T) {
	const nested = "/providers/Microsoft.Resources/deployments/"
	link := `, "properties": {"templateLink": {"id": "x"}, "template": {"resources": []}}`
	p := whatIfOfChanges(t,
		created(aGroup+nested+"named", "", ""),
		created(aGroup+nested+"inline", `, "properties": {"template": {"resources": []}}`, ""),
		created(aGroup+nested+"spec", link, ""),
		created(aGroup+nested+"empty", "", ""),
		`{"changeType": "Ignore", "resourceId": "`+aGroup+nested+`old", "before": {}}`,
		created(aGroup+"/providers/Microsoft.Compute/disks/data", "", `, "deploymentId": "`+strings.ToUpper(aGroup+nested)+`NAMED"`),
	)
	want := []string{"Microsoft.Compute/disks/data", "Microsoft.Resources/deployments/empty", "Microsoft.Resources/deployments/spec"}
	if got := addressesOf(p); !slices.Equal(got, want) || p.WhatIf.Untouched != 0 {
		t.Errorf("the resources are %q, want %q; %d untouched", got, want, p.WhatIf.Untouched)
	}
	if r := at(t, p, want[2]); r.Untold == "" || r.Provider == Azapi {
		t.Errorf("a template spec reads as %+v", r)
	}
}

// TestAChildInsideItsParentIsAResource reads the resources a template writes
// inside another, on each side, down to a child of a child.
func TestAChildInsideItsParentIsAResource(t *testing.T) {
	server := aGroup + "/providers/Microsoft.Sql/servers/shop"
	child := func(name, more string) string {
		return `{"type": "databases", "name": "` + name + `", "location": "westeurope"` + more + `}`
	}
	full := `{"type": "Microsoft.Sql/servers/databases", "name": "shop/full"}`
	inner := `, "resources": [{"type": "Microsoft.Sql/servers/databases/auditingSettings", "name": "default"}]`
	list := func(items ...string) string { return `, "resources": [` + strings.Join(items, ",") + `]` }
	change := func(kind, before, after string) string {
		return fmt.Sprintf(`{"changeType": %q, "resourceId": %q, "before": {"id": "x"%s}, "after": {"id": "x"%s}}`, kind, server, before, after)
	}
	p := whatIfOfChanges(t, change("Modify", list(child("kept", ""), child("gone", "")), list(child("kept", ""), child("new", inner), child("own", ""), full, `{"type": "databases", "name": "[x]"}`)),
		created(server+"/databases/own", "", `, "symbolicName": "own"`))
	want := []string{
		"Microsoft.Sql/servers/databases.own", "Microsoft.Sql/servers/databases/auditingSettings/shop/new/default", "Microsoft.Sql/servers/databases/shop/full",
		"Microsoft.Sql/servers/databases/shop/kept", "Microsoft.Sql/servers/databases/shop/new", "Microsoft.Sql/servers/shop",
	}
	if got := addressesOf(p); !slices.Equal(got, want) {
		t.Fatalf("the resources are %q, want %q", got, want)
	}
	if kept, made := at(t, p, want[3]), at(t, p, want[4]); kept.Creates() || !made.Creates() || made.Type != "azurerm_mssql_database" {
		t.Errorf("kept %v, new %v of %s", kept.Actions, made.Actions, made.Type)
	}
	// What the result says of the child itself comes before what its parent holds.
	p, err := Parse([]byte(`{"status": "Succeeded", "changes": [` + change("Create", "", list(child("own", ""), child("", ""), `{"name": "x"}`)) + `,
		{"changeType": "Unsupported", "resourceId": "[x]", "after": {"id": "x"` + list(child("lost", "")) + `}}], "potentialChanges": [` + created(server+"/databases/own", "", "") + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := addressesOf(p); len(got) != 3 || at(t, p, "Microsoft.Sql/servers/databases/shop/own").Untold == "" {
		t.Errorf("the resources are %q, and the child reads as %+v", got, at(t, p, "Microsoft.Sql/servers/databases/shop/own"))
	}
	p = whatIfOfChanges(t, strings.Replace(change("Delete", list(child("gone", "")), ""), `"after"`, `"none"`, 1))
	if got := at(t, p, "Microsoft.Sql/servers/databases/shop/gone"); !got.Deletes() {
		t.Errorf("a child goes with its parent: %v", got.Actions)
	}
}

// TestANodePoolStandsInOnePlace reads clusters that state in their body the
// pools that are resources too.
func TestANodePoolStandsInOnePlace(t *testing.T) {
	cluster := aGroup + "/providers/Microsoft.ContainerService/managedClusters/shop"
	body := func(pools ...string) string {
		list := make([]string, len(pools))
		for n, pool := range pools {
			list[n] = `{"name": "` + pool + `", "count": 1}`
		}
		return `, "properties": {"kubernetesVersion": "1.35", "agentPoolProfiles": [` + strings.Join(list, ",") + `]}`
	}
	pool := func(name string) string { return created(cluster+"/agentPools/"+name, "", "") }
	count := func(p *Plan) (inBody int, addresses []string) {
		v, _ := at(t, p, "Microsoft.ContainerService/managedClusters/shop").After.Get("default_node_pool")
		list, _ := v.Raw.([]any)
		return len(list), addressesOf(p)
	}
	for _, c := range []struct {
		name    string
		changes []string
		inBody  int
		pools   int
	}{
		{"a pool of its own", []string{created(cluster, body("system", "user"), ""), pool("user")}, 1, 1},
		{"a pool only the body has", []string{created(cluster, body("system", "user"), ""), pool("other")}, 2, 1},
		{"the first pool twice", []string{created(cluster, body("system"), ""), pool("system")}, 1, 0},
		{"the first pool, second before the change", []string{`{"changeType": "Modify", "resourceId": "` + cluster + `", "before": {"id": "x"` + body("old", "system") + `}, "after": {"id": "x"` + body("system") + `}}`, pool("system")}, 1, 0},
		{"no pool of its own", []string{created(cluster, body("system", "user"), "")}, 2, 0},
	} {
		inBody, addresses := count(whatIfOfChanges(t, c.changes...))
		if inBody != c.inBody || len(addresses)-1 != c.pools {
			t.Errorf("%s: %d in the body and %q, want %d and %d of their own", c.name, inBody, addresses, c.inBody, c.pools)
		}
	}
	// A cluster the deployment does not touch has no price to count one in.
	p := whatIfOfChanges(t, `{"changeType": "Ignore", "resourceId": "`+cluster+`", "after": {"id": "x"`+body("system")+`}}`, pool("system"))
	if got := addressesOf(p); len(got) != 1 {
		t.Errorf("the resources are %q, want the pool", got)
	}
}

// TestAWhatIfRefersByID follows the ID in a property, of a parent and of each
// item of a list, to the resource of the result it names, touched or not.
func TestAWhatIfRefersByID(t *testing.T) {
	const lb = "/providers/Microsoft.Network/loadBalancers/"
	frontend := func(id string) string { return `{"properties": {"gatewayLoadBalancer": {"id": "` + id + `"}}}` }
	edge := func(items ...string) string {
		return created(aGroup+lb+"edge", `, "properties": {"frontendIPConfigurations": [`+strings.Join(items, ",")+`]}`, "")
	}
	inspect := created(aGroup+lb+"inspect", "", "")
	const path = "frontend_ip_configuration[].gateway_load_balancer_frontend_ip_configuration_id"
	for _, c := range []struct {
		name  string
		items []string
		want  int
		known bool
	}{
		{"a part of it, in any case", []string{frontend(strings.ToUpper(aGroup+lb+"inspect") + "/frontendIPConfigurations/in"), `{"properties": {}}`}, 1, true},
		{"two items", []string{frontend(aGroup + lb + "inspect"), frontend(aGroup + lb + "inspect")}, 2, true},
		{"one that is not here", []string{frontend(aGroup + lb + "another")}, 0, true},
		{"one only the deployment tells", []string{frontend("[reference('x').id]")}, 0, false},
	} {
		p := whatIfOfChanges(t, inspect, edge(c.items...))
		n, known := p.Referring(at(t, p, "Microsoft.Network/loadBalancers/inspect"), "azurerm_lb", path, true)
		if n != c.want || known != c.known {
			t.Errorf("%s: %d, %v, want %d, %v", c.name, n, known, c.want, c.known)
		}
	}

	for stated, want := range map[string]bool{
		"": true, `, "properties": {}`: true, `, "properties": {"frontendIPConfigurations": "[x]"}`: false, `, "properties": "[x]"`: false,
	} {
		p := whatIfOfChanges(t, inspect, created(aGroup+lb+"edge", stated, ""))
		if n, known := p.Referring(at(t, p, "Microsoft.Network/loadBalancers/inspect"), "azurerm_lb", path, true); n != 0 || known != want {
			t.Errorf("a load balancer with %q: %d, %v, want 0, %v", stated, n, known, want)
		}
	}

	account := aGroup + "/providers/Microsoft.DocumentDB/databaseAccounts/shop"
	container := created(account+"/sqlDatabases/catalog/containers/items", "", "")
	p := whatIfOfChanges(t, container, created(account+"/sqlDatabases/catalog", "", ""),
		`{"changeType": "Ignore", "resourceId": "`+account+`", "before": {"id": "x", "properties": {"capabilities": [{"name": "EnableServerless"}]}}}`)
	of := at(t, p, "Microsoft.DocumentDB/databaseAccounts/sqlDatabases/containers/shop/catalog/items")
	for attribute, kind := range map[string]string{"database_name": "azurerm_cosmosdb_sql_database", "account_name": "azurerm_cosmosdb_account"} {
		if _, ok := p.Referenced(of, attribute, kind); !ok {
			t.Errorf("%s names no %s", attribute, kind)
		}
	}

	storage := aGroup + "/providers/Microsoft.Storage/storageAccounts/shop"
	p = whatIfOfChanges(t, created(storage, "", ""), created(storage+"/fileServices/default", "", ""), created(storage+"/fileServices/default/shares/work", "", ""))
	if _, ok := p.Referenced(at(t, p, "Microsoft.Storage/storageAccounts/fileServices/shares/shop/default/work"), "storage_account_id", "azurerm_storage_account"); !ok {
		t.Error("a share names no account")
	}

	pool, database := aGroup+"/providers/Microsoft.Sql/servers/shop/elasticPools/shared", aGroup+"/providers/Microsoft.Sql/servers/shop/databases/orders"
	p = whatIfOfChanges(t, created(pool, "", ""), created(database, `, "properties": {"elasticPoolId": "`+pool+`"}`, ""))
	if types := p.Types(); len(types) != 2 || !slices.Contains(types, "azurerm_mssql_elasticpool") {
		t.Errorf("the types are %q", types)
	}
}
