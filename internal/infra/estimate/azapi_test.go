package estimate

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// azapiSetting and azapiType are what these tests read of plan.AzapiTypes and
// plan.CloudFormationTypes.
type azapiSetting struct {
	From   string                  `yaml:"from"`
	Parent bool                    `yaml:"parent"`
	Of     string                  `yaml:"of"`
	On     string                  `yaml:"on"`
	Number bool                    `yaml:"number"`
	Where  map[string]any          `yaml:"where"`
	Items  map[string]azapiSetting `yaml:"items"`
	Prefix *azapiPart              `yaml:"prefix"`
	Suffix *azapiPart              `yaml:"suffix"`
	Means  map[string]string       `yaml:"means"`
	Times  int64                   `yaml:"times"`
	Per    int64                   `yaml:"per"`
	Which  map[string]any          `yaml:"which"`
	// Default is what stands for an attribute no property states, and New what
	// does for one of a new resource.
	Default any `yaml:"default"`
	New     any `yaml:"new"`
	// Words are the texts the property takes.
	Words []string `yaml:"words"`
}

// UnmarshalYAML reads a setting, or the text that is its From alone.
func (s *azapiSetting) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		s.From = node.Value
		return nil
	}
	type fields azapiSetting
	return node.Decode((*fields)(s))
}

type azapiPart struct {
	From  string            `yaml:"from"`
	Means map[string]string `yaml:"means"`
}

type azapiType struct {
	As    string `yaml:"as"`
	Kinds []struct {
		As string `yaml:"as"`
		// When is stated, not stated or a list of texts, by the property.
		When map[string]any `yaml:"when"`
	} `yaml:"kinds"`
	Here     string                  `yaml:"here"`
	Settings map[string]azapiSetting `yaml:"settings"`
	Ignores  map[string]string       `yaml:"ignores"`
	Also     map[string]azapiType    `yaml:"also"`
}

// makes answers the types of Terraform that make the same thing.
func (of azapiType) makes() []string {
	if of.As != "" {
		return []string{of.As}
	}
	var out []string
	for _, kind := range of.Kinds {
		if kind.As != "" && !slices.Contains(out, kind.As) {
			out = append(out, kind.As)
		}
	}
	return out
}

// placed says the settings state the attribute at path, which may be one of
// an instance of a block, or the block.
func placed(settings map[string]azapiSetting, path string) bool {
	if _, ok := settings[path]; ok {
		return true
	}
	// A reference is asked for with [], also where there is one block at most.
	if _, ok := settings[strings.ReplaceAll(path, "[]", "[0]")]; ok {
		return true
	}
	for name, setting := range settings {
		if strings.HasPrefix(name, path+"[") {
			return true
		}
		inner, within := strings.CutPrefix(path, name+"[")
		if _, inner, _ = strings.Cut(inner, "]."); within && placed(setting.Items, inner) {
			return true
		}
	}
	return false
}

func azapiTypes(t *testing.T) map[string]azapiType {
	t.Helper()
	text, err := fs.ReadFile(mappings.Files, plan.AzapiTypes)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Types map[string]azapiType `yaml:"types"`
	}
	if err := yaml.Unmarshal(text, &file); err != nil {
		t.Fatal(err)
	}
	return file.Types
}

var (
	// ownPath is an attribute a mapping reads of its own resource.
	ownPath = regexp.MustCompile(`\b(?:attr|known|known_later|configured|values|quantities|thousandths)\("([^"]+)"`)
	// stepPath is an attribute that a reference passes through on its way, as
	// the VPC of the subnet in "subnet_id > aws_subnet.vpc_id".
	stepPath = regexp.MustCompile(` > ((?:azurerm|aws|google)_[a-z0-9_]+)\.([a-z0-9_.\[\]]+)`)
	// otherPaths are the texts a mapping writes after another type, among
	// them the attributes it reads of a resource of that type.
	otherPaths = regexp.MustCompile(`"((?:azurerm|aws|google)_[a-z0-9_]+)"((?:, "[^"]*")+)`)
)

// directories are those of a mapping's file before its type, which may be one of
// Azure's and have a / of its own.
var directories = regexp.MustCompile(`^(?:aws/|azure/(?:azapi/)?|google/)`)

// attributesRead answers, by the type of Terraform, the attributes that the
// mappings of a provider read, of their own resource or of one it refers to.
// own are those every resource has, which are not the body's.
func attributesRead(t *testing.T, provider string, own ...string) map[string]map[string]bool {
	t.Helper()
	reads := map[string]map[string]bool{}
	read := func(kind, path string) {
		if reads[kind] == nil {
			reads[kind] = map[string]bool{}
		}
		if !slices.Contains(own, path) {
			reads[kind][path] = true
		}
	}
	kinds := kindsOfAttributes(t)
	files, err := fs.Glob(mappings.Files, provider)
	if err != nil || len(files) == 0 {
		t.Fatalf("no mapping is in %s: %v", provider, err)
	}
	ownTypes, err := fs.Glob(mappings.Files, "azure/azapi/*/*.yaml")
	if err != nil || len(ownTypes) == 0 {
		t.Fatalf("no mapping of a type of Azure's own: %v", err)
	}
	for _, file := range append(files, ownTypes...) {
		text, err := fs.ReadFile(mappings.Files, file)
		if err != nil {
			t.Fatal(err)
		}
		kind := strings.TrimSuffix(directories.ReplaceAllString(file, ""), ".yaml")
		for _, match := range ownPath.FindAllStringSubmatch(string(text), -1) {
			read(kind, match[1])
		}
		for _, match := range stepPath.FindAllStringSubmatch(string(text), -1) {
			read(match[1], match[2])
		}
		for _, match := range otherPaths.FindAllStringSubmatch(string(text), -1) {
			for _, path := range strings.Split(strings.Trim(match[2], `, "`), `", "`) {
				if kinds[match[1]][indexed.ReplaceAllString(path, "[]")] != "" {
					read(match[1], path)
				}
			}
		}
	}
	return reads
}

// TestEveryAttributeAPriceReadsHasItsPlaceInTheBody holds every attribute of
// azurerm that a mapping reads, of its own resource or of one it refers to,
// to a property of the body of each Azure type that makes the same thing, or
// to the reason there is none. A mapping that starts to read another
// attribute fails here until its property is found.
func TestEveryAttributeAPriceReadsHasItsPlaceInTheBody(t *testing.T) {
	set, err := shipped()
	if err != nil {
		t.Fatal(err)
	}
	reads := attributesRead(t, "azure/azurerm_*.yaml", "id", "location", "name", "tags")
	makes := map[string]string{}
	for name, of := range azapiTypes(t) {
		unread := maps.Clone(of.Ignores)
		for _, as := range of.makes() {
			if other, twice := makes[as]; twice {
				t.Errorf("%s and %s are both %s", name, other, as)
			}
			makes[as] = name
			_, priced := set.Lookup(azurerm, as)
			if _, free := set.Free(azurerm, as); !priced && !free {
				t.Errorf("%s is %s, which nothing prices or lists as free", name, as)
			}
			for path := range reads[as] {
				top, _, _ := strings.Cut(path, "[")
				if placed(of.Settings, path) == (cmp.Or(of.Ignores[path], of.Ignores[top]) != "") {
					t.Errorf("%s: a price reads %s of %s: give its property of the body, or the reason there is none", name, path, as)
				}
				delete(unread, path)
			}
		}
		for path := range unread {
			t.Errorf("%s: says why %s has no property, and no price reads it", name, path)
		}
	}
}

// TestAPlanOfAzapiCostsWhatTheSamePlanOfAzurermDoes writes the resources of
// every golden plan of Azure again as the azapi provider would, and holds
// each part of each to the price it has in the plan of azurerm.
func TestAPlanOfAzapiCostsWhatTheSamePlanOfAzurermDoes(t *testing.T) {
	f := newFixture(t)
	types := azapiTypes(t)
	var mu sync.Mutex
	compared := map[string]int{}
	eachGolden(t, func(t *testing.T, dir string) {
		if !strings.HasPrefix(filepath.Base(dir), "az-") || strings.HasPrefix(filepath.Base(dir), "az-azapi-") {
			return
		}
		data, err := os.ReadFile(filepath.Join(dir, "plan.json"))
		if err != nil {
			t.Fatal(err)
		}
		stated, err := os.ReadFile(filepath.Join(dir, "usage.yaml"))
		if err != nil {
			stated = []byte("version: 1\n")
		}
		written, renamed, ignores := asAzapi(t, data, types)
		if len(renamed) == 0 {
			return
		}
		statedAgain := string(stated)
		for from, to := range renamed {
			statedAgain = regexp.MustCompile(regexp.QuoteMeta(from)+`\b`).ReplaceAllString(statedAgain, to)
		}
		was, is := map[string]Resource{}, map[string]Resource{}
		for _, side := range []struct {
			plan, usage []byte
			into        map[string]Resource
		}{{data, stated, was}, {written, []byte(statedAgain), is}} {
			p, err := plan.Parse(side.plan)
			if err != nil {
				t.Fatalf("%s: %v", dir, err)
			}
			u, err := usage.Parse(side.usage)
			if err != nil {
				t.Fatalf("%s: %v\n%s", dir, err, side.usage)
			}
			result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: u, Bundle: f.bundle, At: estimatetest.At})
			if err != nil {
				t.Fatalf("%s: %v", dir, err)
			}
			for _, resource := range result.Resources {
				side.into[resource.Address] = resource
			}
		}
		for address, before := range was {
			again := address
			for from, to := range renamed {
				again = regexp.MustCompile(regexp.QuoteMeta(from)+`\b`).ReplaceAllString(again, to)
			}
			after, ok := is[again]
			if !ok {
				t.Fatalf("%s: %s is not in the plan written again", dir, again)
			}
			if again != address {
				mu.Lock()
				compared[before.Type]++
				mu.Unlock()
			}
			if again != address && (ignores[address] || noTwin[filepath.Base(dir)+": "+address] != "") {
				continue
			}
			if a, b := costsOf(before), costsOf(after); a != b || (before.Free != "") != (after.Free != "") {
				t.Errorf("%s: %s as azurerm:\n%s\nas azapi:\n%s%s%v", dir, address, a, b, after.Unsupported, after.LeftOut)
			}
		}
	})
	if raceSlowdown != 1 {
		return // Some goldens are left out, so not every type is compared.
	}
	set, err := shipped()
	if err != nil {
		t.Fatal(err)
	}
	for name, of := range types {
		for _, as := range of.makes() {
			if _, priced := set.Lookup(azurerm, as); priced && as != name && compared[as] == 0 {
				t.Errorf("no golden plan holds a %s to compare %s with", as, name)
			}
		}
	}
}

// TestTheGuideListsTheAzureTypesWithAPrice holds the table of the guide to
// the types a mapping prices, its next one to those azurerm has no type for,
// its count to the others, and its example to a resource of a golden plan.
func TestTheGuideListsTheAzureTypesWithAPrice(t *testing.T) {
	text, err := os.ReadFile("../../../docs/priced-resources.md")
	if err != nil {
		t.Fatal(err)
	}
	set, err := shipped()
	if err != nil {
		t.Fatal(err)
	}
	configuration, err := os.ReadFile("testdata/plans/az-azapi-typical/main.tf")
	if err != nil {
		t.Fatal(err)
	}
	example := regexp.MustCompile("(?ms)^```hcl\n(resource \"azapi_resource\" .*?^}\n)```$").FindSubmatch(text)
	if example == nil || !bytes.Contains(configuration, example[1]) {
		t.Error("the guide's example is no resource of az-azapi-typical")
	}
	listed := map[string]string{}
	for _, row := range regexp.MustCompile("(?m)^\\| `(Microsoft\\.[^`]+)` \\| (`azurerm_[a-z0-9_]+`(?:(?:, | or )`azurerm_[a-z0-9_]+`)*) \\|$").FindAllStringSubmatch(string(text), -1) {
		listed[row[1]] = row[2]
	}
	priced := map[string]string{}
	others := 0
	for name, of := range azapiTypes(t) {
		as := of.makes()
		if as[0] == name {
			if !regexp.MustCompile("(?m)^\\| `" + name + "` \\| [A-Z]").Match(text) {
				t.Errorf("the guide does not say what the price of %s holds", name)
			}
		} else if _, ok := set.Lookup(azurerm, as[0]); ok {
			priced[name] = "`" + strings.Join(as, "` or `") + "`"
			if last := len(as) - 1; last > 1 {
				priced[name] = "`" + strings.Join(as[:last], "`, `") + "` or `" + as[last] + "`"
			}
		} else {
			others++
		}
	}
	if !maps.Equal(listed, priced) {
		t.Errorf("the guide lists %v, and the types with a price are %v", listed, priced)
	}
	if others <= 370 || !strings.Contains(string(text), "More than 370 others have no charge of their own") {
		t.Errorf("%d other types are read, and the guide counts more than 370 of them", others)
	}
}

// TestABodyThatLacksWhatAPriceNeedsSaysWhat holds each type to the property
// its price depends on: with none, the estimate names it and states no price.
func TestABodyThatLacksWhatAPriceNeedsSaysWhat(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct{ kind, body, missing string }{
		{"Microsoft.AAD/domainServices", `{}`, "properties.sku"},
		{"Microsoft.AnalysisServices/servers", `{}`, "sku.name"},
		{"Microsoft.ApiManagement/service", `{}`, "sku.name"},
		{"Microsoft.AppConfiguration/configurationStores", `{}`, "sku.name"},
		{"Microsoft.Batch/batchAccounts/pools", `{"properties": {"vmSize": "Standard_D2s_v5"}}`, "properties.deploymentConfiguration.virtualMachineConfiguration.nodeAgentSkuId"},
		{"Microsoft.Batch/batchAccounts/pools", `{"properties": {"deploymentConfiguration": {"virtualMachineConfiguration": {"nodeAgentSkuId": "batch.node.ubuntu 24.04"}}}}`, "properties.vmSize"},
		{"Microsoft.BotService/botServices", `{"kind": "azurebot"}`, "sku.name"},
		{"Microsoft.Devices/IotHubs", `{}`, "sku.name"},
		{"Microsoft.ElasticSan/elasticSans", `{"properties": {"sku": {"name": "Premium_LRS"}}}`, "properties.baseSizeTiB"},
		{"Microsoft.ElasticSan/elasticSans", `{"properties": {"baseSizeTiB": 1}}`, "properties.sku.name"},
		{"Microsoft.EventHub/clusters", `{}`, "sku.name"},
		{"Microsoft.EventHub/namespaces", `{}`, "sku.name"},
		{"Microsoft.Fabric/capacities", `{}`, "sku.name"},
		{"Microsoft.IoTCentral/iotApps", `{}`, "sku.name"},
		{"Microsoft.KeyVault/managedHSMs", `{}`, "sku.name"},
		{"Microsoft.KeyVault/vaults/keys", `{}`, "properties.kty"},
		{"Microsoft.Kusto/clusters", `{}`, "sku.name"},
		{"Microsoft.Logic/integrationAccounts", `{}`, "sku.name"},
		{"Microsoft.Network/expressRouteCircuits", `{"sku": {"tier": "Standard"}}`, "sku.family"},
		{"Microsoft.Network/expressRouteCircuits", `{"sku": {"family": "MeteredData"}}`, "sku.tier"},
		{"Microsoft.Network/expressRoutePorts", `{}`, "properties.bandwidthInGbps"},
		{"Microsoft.Network/networkWatchers/flowLogs", `{}`, "properties.enabled"},
		{"Microsoft.Network/publicIPPrefixes", `{}`, "properties.prefixLength"},
		{"Microsoft.NotificationHubs/namespaces", `{}`, "sku.name"},
		{"Microsoft.OperationalInsights/clusters", `{}`, "sku.capacity"},
		{"Microsoft.PowerBIDedicated/capacities", `{}`, "sku.name"},
		{"Microsoft.Search/searchServices", `{}`, "sku.name"},
		{"Microsoft.ServiceBus/namespaces", `{}`, "sku.name"},
		{"Microsoft.SignalRService/signalR", `{}`, "sku.name"},
		{"Microsoft.SignalRService/webPubSub", `{}`, "sku.name"},
		{"Microsoft.Sql/servers/jobAgents", `{}`, "sku.name"},
		{"Microsoft.StorageCache/amlFilesystems", `{"properties": {"storageCapacityTiB": 48}}`, "sku.name"},
		{"Microsoft.StorageCache/amlFilesystems", `{"sku": {"name": "AMLFS-Durable-Premium-125"}}`, "properties.storageCapacityTiB"},
		{"Microsoft.StreamAnalytics/clusters", `{}`, "sku.capacity"},
		{"Microsoft.Synapse/workspaces/bigDataPools", `{"properties": {"nodeSizeFamily": "MemoryOptimized"}}`, "properties.nodeSize"},
		{"Microsoft.Synapse/workspaces/bigDataPools", `{"properties": {"nodeSize": "Small"}}`, "properties.nodeSizeFamily"},
		{"Microsoft.Synapse/workspaces/sqlPools", `{}`, "sku.name"},
		{"Microsoft.Web/staticSites", `{}`, "sku.tier"},
		{"Microsoft.ContainerInstance/containerGroups", `{"properties": {"containers": [{"properties": {"resources": {"requests": {"cpu": 1}}}}]}}`, "properties.containers[0].properties.resources.requests.memoryInGB"},
		{"Microsoft.ContainerInstance/containerGroups", `{"properties": {"containers": [{"properties": {"resources": {"requests": {"memoryInGB": 1}}}}]}}`, "properties.containers[0].properties.resources.requests.cpu"},
	} {
		p, err := plan.Parse([]byte(`{"format_version": "1.2", "timestamp": "2026-12-15T12:00:00Z", "resource_changes": [{"address": "azapi_resource.a", "mode": "managed",
			"type": "azapi_resource", "name": "a", "provider_name": "registry.terraform.io/azure/azapi", "change": {"actions": ["create"], "before": null,
			"after": {"type": "` + c.kind + `@2025-01-01", "location": "westeurope", "body": ` + c.body + `}, "after_unknown": {}}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At})
		if err != nil {
			t.Fatal(err)
		}
		want := "body." + c.missing + " is not stated, and the price depends on it"
		if r := result.Resources[0]; r.Unsupported != want || len(r.After) > 0 {
			t.Errorf("%s with %s: %q and %d parts, want %q", c.kind, c.body, r.Unsupported, len(r.After), want)
		}
	}
}

// The provider took a body as the JSON text of an object before its version 2,
// which takes an object alone, so no golden plan holds one.
func TestABodyWrittenAsATextCostsWhatTheObjectDoes(t *testing.T) {
	f := newFixture(t)
	price := func(body string) Resource {
		p, err := plan.Parse([]byte(`{"format_version": "1.2", "timestamp": "2026-12-15T12:00:00Z", "resource_changes": [{"address": "azapi_resource.jump", "mode": "managed",
			"type": "azapi_resource", "name": "jump", "provider_name": "registry.terraform.io/azure/azapi", "change": {"actions": ["create"], "before": null,
			"after": {"type": "Microsoft.Network/bastionHosts@2024-05-01", "location": "westeurope", "body": ` + body + `}, "after_unknown": {}}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At})
		if err != nil {
			t.Fatal(err)
		}
		return result.Resources[0]
	}
	object, text := price(`{"sku": {"name": "Basic"}}`), price(`"{\"sku\": {\"name\": \"Basic\"}}"`)
	if len(text.After) == 0 || text.After[0].Quantity.String() != "744" || text.After[0].UnitPrice.String() != "0.253" {
		t.Errorf("the text costs %s, want 744 hours of a Basic host at 0.253", costsOf(text))
	}
	if costsOf(text) != costsOf(object) {
		t.Errorf("the text costs %s, and the object %s", costsOf(text), costsOf(object))
	}
}

// costsOf writes what a resource's parts cost before and after the change.
func costsOf(r Resource) string {
	var out strings.Builder
	for _, side := range [][]Priced{r.Before, r.After} {
		for _, part := range side {
			out.WriteString(part.Component + ": " + part.SkuPriceID + ", " + part.Quantity.String() + " x " + part.UnitPrice.String() + " in " + part.Region + "\n")
		}
		out.WriteString("--\n")
	}
	return out.String()
}

// asAzapi writes a plan's resources of the azurerm types that types names as
// the azapi provider would, and answers the new address of each, and which
// ones state what the body has no place for. An attribute the configuration
// does not give is not in the body, as Azure fills it in.
func asAzapi(t *testing.T, data []byte, types map[string]azapiType) (text []byte, renamed map[string]string, ignores map[string]bool) {
	t.Helper()
	p, err := plan.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	// The table has the attributes of the newest types, and not those of a type
	// they took the place of.
	old := map[string]bool{}
	for _, r := range p.Resources {
		old[r.Address] = r.Azure == nil && r.WrittenAs() != ""
	}
	names := map[string]string{}
	for name, of := range types {
		for _, as := range of.makes() {
			names[as] = name
		}
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	renamed, ignores = map[string]string{}, map[string]bool{}
	configs := map[string]map[string]any{}
	var walk func(prefix string, module map[string]any)
	walk = func(prefix string, module map[string]any) {
		for _, r := range list(module["resources"]) {
			configs[prefix+r["address"].(string)] = r
		}
		for name, call := range object(module["module_calls"]) {
			walk(prefix+"module."+name+".", object(object(call)["module"]))
		}
	}
	walk("", object(object(doc["configuration"])["root_module"]))
	written := map[string]bool{}
	for _, change := range list(doc["resource_changes"]) {
		kind := change["type"].(string)
		name, listed := names[kind]
		if !listed || change["mode"] != "managed" || old[change["address"].(string)] {
			continue
		}
		of := types[name]
		from := kind + "." + change["name"].(string)
		renamed[from] = "azapi_resource." + kind + "_" + change["name"].(string)
		change["type"], change["provider_name"] = "azapi_resource", "registry.terraform.io/azure/azapi"
		at := indexed.ReplaceAllString(regexp.MustCompile(`\["[^"]*"\]`).ReplaceAllString(change["address"].(string), ""), "")
		config := configs[at]
		given := object(config["expressions"])
		for attribute := range of.Ignores {
			ignores[change["address"].(string)] = ignores[change["address"].(string)] || given[attribute] != nil
		}
		of.write(name, kind, object(change["change"]), given)
		if config == nil || written[at] {
			continue
		}
		written[at] = true
		config["type"] = "azapi_resource"
		config["expressions"] = of.expressions(given)
	}
	text, err = json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	// Longer names first, so that a name that starts another is not taken
	// for it.
	for _, from := range slices.SortedFunc(maps.Keys(renamed), func(a, b string) int { return len(b) - len(a) }) {
		text = regexp.MustCompile(`\b`+regexp.QuoteMeta(from)+`\b`).ReplaceAll(text, []byte(renamed[from]))
	}
	return text, renamed, ignores
}

// write turns a change of the azurerm type into one of azapi's.
func (of azapiType) write(name, as string, change, given map[string]any) {
	for _, side := range []string{"before", "after"} {
		if change[side] == nil {
			continue
		}
		values, unknown := object(change[side]), map[string]any{}
		if side == "after" {
			unknown = object(change["after_unknown"])
		}
		if of.As == "azurerm_app_service_environment_v3" {
			// azurerm reads the location from the subnet, and a body states it.
			values["location"], unknown["location"] = "westeurope", nil
		}
		body, bodyLater := map[string]any{}, map[string]any{}
		out := map[string]any{"type": name + "@2024-05-01", "id": values["id"], "name": values["name"], "location": values["location"], "body": body}
		later := map[string]any{"body": bodyLater, "id": unknown["id"], "location": unknown["location"], "name": unknown["name"]}
		writeSettings(as, of.Settings, values, unknown, given, body, bodyLater)
		of.choose(as, body)
		if of.As == "azurerm_log_analytics_solution" {
			if solution, ok := values["solution_name"].(string); ok {
				put(body, "plan.product", "OMSGallery/"+solution)
			}
		}
		change[side] = out
		if side == "after" {
			change["after_unknown"] = later
		}
	}
	change["before_sensitive"], change["after_sensitive"] = false, false
}

// writeSettings states the attributes of a resource, or of an instance of a
// block, in the properties of an object of the body.
func writeSettings(as string, settings map[string]azapiSetting, values, unknown, given, body, bodyLater map[string]any) {
	for _, attribute := range slices.Sorted(maps.Keys(settings)) {
		setting := settings[attribute]
		top, inner, nested := strings.Cut(attribute, "[")
		_, configured := given[top]
		switch {
		case setting.Parent:
		case setting.Items != nil && unknown[top] == true:
			put(bodyLater, setting.From, configured)
		case setting.Items != nil:
			writeBlock(as, setting, list(values[top]), list(unknown[top]), given[top], body, bodyLater)
		case nested:
			_, inner, _ = strings.Cut(inner, "].")
			blocks, laters := list(values[top]), list(unknown[top])
			if !strings.Contains(setting.From, "[].") {
				block, later, says := firstOf(blocks), firstOf(laters), object(itemAt(given[top], 0))
				for head, rest, deeper := strings.Cut(inner, "[0]."); deeper; head, rest, deeper = strings.Cut(inner, "[0].") {
					block, later, says = firstOf(list(block[head])), firstOf(list(later[head])), object(itemAt(says[head], 0))
					inner = rest
				}
				switch {
				case block[inner] != nil:
					setting.state(body, block[inner])
				case later[inner] == true && len(refsIn(says[inner])) > 0:
					put(bodyLater, setting.From, true)
				}
				continue
			}
			at, property, _ := strings.Cut(setting.From, "[].")
			items, itemsLater := make([]any, len(blocks)), make([]any, len(blocks))
			for i, block := range blocks {
				item, itemLater := map[string]any{}, map[string]any{}
				if block[inner] != nil && block[inner] != "" {
					put(item, property, block[inner])
				}
				// Azure answers one no configuration gives it.
				if i < len(laters) && laters[i][inner] == true && len(refsIn(object(itemAt(given[top], i))[inner])) > 0 {
					put(itemLater, property, true)
				}
				items[i], itemsLater[i] = item, itemLater
			}
			put(body, at, items)
			put(bodyLater, at, itemsLater)
		case unknown[top] == true:
			if configured {
				put(bodyLater, setting.From, true)
			}
		case setting.On != "":
			if values[top] == true || values[top] == false && configured {
				setting.state(body, values[top])
			}
		case top == "os_type" && values[top] == "WindowsContainer":
			put(body, "properties.hyperV", true)
		case values[top] != nil && values[top] != "":
			value := values[top]
			if setting.From == "sku.name" && as == "azurerm_storage_account" {
				version := ""
				if values["provisioned_billing_model_version"] == "V2" {
					version = "V2"
				}
				tier, _ := values["account_tier"].(string)
				replication, _ := values["account_replication_type"].(string)
				if tier == "" || replication == "" {
					// Half a name is one that waits for the apply.
					put(bodyLater, setting.From, true)
					continue
				}
				value = tier + version + "_" + replication
			}
			setting.state(body, value)
		}
	}
}

// firstOf answers the first instance of a block, and nil of none.
func firstOf(blocks []map[string]any) map[string]any {
	if len(blocks) == 0 {
		return nil
	}
	return blocks[0]
}

// lists are the properties whose value is a list of what a block states, and
// not one object.
var lists = []string{
	"additionalLocations", "agentPoolProfiles", "allOf", "alwaysReady", "azureAppPushReceivers", "capabilities", "containers",
	"dataDisks", "dimensions", "emailReceivers", "ipConfigurations", "itsmReceivers", "locations", "networkInterfaceConfigurations",
	"profiles", "roles", "smsReceivers", "targetRegions", "testGroups", "voiceReceivers", "webhookReceivers", "workloadProfiles",
}

// writeBlock states the instances of a block. A value inside one that waits
// for the apply is in the body when the configuration refers to it.
func writeBlock(as string, setting azapiSetting, blocks, laters []map[string]any, given any, body, bodyLater map[string]any) {
	items, itemsLater := make([]any, len(blocks)), make([]any, len(blocks))
	for i, block := range blocks {
		item, itemLater := map[string]any{}, map[string]any{}
		unknown := map[string]any{}
		if i < len(laters) {
			unknown = laters[i]
		}
		of := object(itemAt(given, i))
		gives := map[string]any{}
		for name := range of {
			if unknown[name] != true || len(refsIn(of[name])) > 0 {
				gives[name] = of[name]
			}
		}
		writeSettings(as, setting.Items, block, unknown, gives, item, itemLater)
		for property, says := range setting.Where {
			put(item, property, says.([]any)[0])
		}
		items[i], itemsLater[i] = item, itemLater
	}
	path := strings.Split(setting.From, ".")
	switch {
	case len(blocks) == 0:
	case slices.Contains(lists, path[len(path)-1]):
		// Two blocks may be one list of the body.
		before, _ := stated(body, setting.From).([]any)
		beforeLater, _ := stated(bodyLater, setting.From).([]any)
		put(body, setting.From, append(before, items...))
		put(bodyLater, setting.From, append(beforeLater, itemsLater...))
	case path[len(path)-1] == "useAadAuth":
		put(body, setting.From, true)
	default:
		put(body, setting.From, items[0])
		put(bodyLater, setting.From, itemsLater[0])
	}
}

// choose states in the body what makes it the azurerm type, by the kind that
// needs the least of it.
func (of azapiType) choose(as string, body map[string]any) {
	var least map[string]any
	for _, kind := range of.Kinds {
		if kind.As != as {
			continue
		}
		needs := map[string]any{}
		fits := true
		for path, says := range kind.When {
			value := stated(body, path)
			switch words, isList := says.([]any); {
			case says == "not stated":
				fits = fits && value == nil
			case isList && (value == nil || !slices.ContainsFunc(words, func(word any) bool { return strings.EqualFold(fmt.Sprint(word), fmt.Sprint(value)) })):
				needs[path] = words[0]
			case value == nil:
				needs[path] = map[string]any{}
			}
		}
		if fits && (least == nil || len(needs) < len(least)) {
			least = needs
		}
	}
	for path, value := range least {
		put(body, path, value)
	}
}

// stated is the property at path of a body, nil when it is not there.
func stated(body map[string]any, path string) any {
	names := strings.Split(path, ".")
	for _, name := range names[:len(names)-1] {
		body = object(body[name])
	}
	return body[names[len(names)-1]]
}

// sized is a text that ends in a number, as a SKU's name in its size.
var sized = regexp.MustCompile(`^(.+)_([0-9]+)$`)

// state writes the property of a body that gives the attribute its value.
func (s azapiSetting) state(body map[string]any, value any) {
	if on, isBool := value.(bool); isBool && s.On != "" {
		value = s.On
		if !on {
			value = "Not" + s.On
		}
	}
	if number, ok := new(big.Rat).SetString(fmt.Sprint(value)); ok && (s.Times > 0 || s.Per > 0) {
		value = json.Number(number.Mul(number, big.NewRat(max(s.Per, 1), max(s.Times, 1))).RatString())
	}
	text, _ := value.(string)
	if yes, isBool := value.(bool); isBool && s.Means != nil {
		text = fmt.Sprint(yes)
	}
	if s.Prefix != nil {
		var tier string
		tier, text, _ = strings.Cut(text, "_")
		value = text
		put(body, s.Prefix.From, stands(s.Prefix.Means, tier))
	}
	if s.Means != nil && text != "" {
		text = stands(s.Means, text)
		value = text
		if text == "true" || text == "false" {
			value = text == "true"
		}
	}
	if parts := sized.FindStringSubmatch(text); s.Suffix != nil && parts != nil {
		value = parts[1]
		capacity, _ := strconv.Atoi(parts[2])
		put(body, s.Suffix.From, capacity)
	}
	if s.Number {
		value = fmt.Sprint(value)
	}
	if word, isText := value.(string); isText && len(s.Words) > 0 {
		value = strings.ToUpper(word) // Azure reads its words in any case.
	}
	put(body, s.From, value)
}

// stands is the first text that means another, or that one.
func stands(means map[string]string, text string) string {
	for _, key := range slices.Sorted(maps.Keys(means)) {
		if means[key] == text {
			return key
		}
	}
	return text
}

// expressions writes the configuration's expressions as azapi's: what the
// whole body refers to stands in one list.
func (of azapiType) expressions(given map[string]any) map[string]any {
	out := map[string]any{}
	if location := given["location"]; location != nil {
		out["location"] = location
	}
	var refs []any
	for _, attribute := range slices.Sorted(maps.Keys(given)) {
		found := refsIn(given[attribute])
		switch setting := of.Settings[attribute]; {
		case setting.Of != "":
		case setting.Parent:
			out["parent_id"] = map[string]any{"references": found}
		case attribute != "location" && attribute != "name" && attribute != "resource_group_name":
			refs = append(refs, found...)
		}
	}
	out["body"] = map[string]any{}
	if len(refs) > 0 {
		out["body"] = map[string]any{"references": refs}
	}
	return out
}

// itemAt is the item of a list at an index, nil past its end.
func itemAt(value any, index int) any {
	items, _ := value.([]any)
	if index >= len(items) {
		return nil
	}
	return items[index]
}

func refsIn(expression any) []any {
	switch e := expression.(type) {
	case map[string]any:
		if refs, ok := e["references"].([]any); ok {
			return refs
		}
		var out []any
		for _, key := range slices.Sorted(maps.Keys(e)) {
			out = append(out, refsIn(e[key])...)
		}
		return out
	case []any:
		var out []any
		for _, inner := range e {
			out = append(out, refsIn(inner)...)
		}
		return out
	}
	return nil
}

func object(value any) map[string]any {
	m, _ := value.(map[string]any)
	return m
}

func list(value any) []map[string]any {
	items, _ := value.([]any)
	out := make([]map[string]any, len(items))
	for i, item := range items {
		out[i] = object(item)
	}
	return out
}

// TestAChangeOfAResourceMadeElsewhereNeedsNoOtherOfItsType prices a plan with
// the mappings its own types name, as the command does. An update of an agent
// pool ended the command when no pool was in the plan as a resource. An action
// that asks for credentials, registers a provider of resources or makes a pair
// of SSH keys is free.
func TestAChangeOfAResourceMadeElsewhereNeedsNoOtherOfItsType(t *testing.T) {
	bundle := newFixture(t).bundle
	for _, c := range []struct{ change, kind, sets, reason string }{
		{"azapi_update_resource", "Microsoft.ContainerService/managedClusters/agentPools", `"body": {"properties": {"count": 3}}`, "it sets body.properties.count of a Microsoft.ContainerService/managedClusters/agentPools"},
		{"azapi_update_resource", "Microsoft.Compute/disks", `"body": {"properties": {"networkAccessPolicy": "DenyAll"}}`, ""},
		{"azapi_resource_action", "Microsoft.ContainerService/managedClusters", `"action": "listClusterUserCredential", "method": "POST"`, ""},
		{"azapi_resource_action", "Microsoft.Resources/subscriptions", `"action": "providers/Microsoft.App/register", "method": "POST"`, ""},
		{"azapi_resource_action", "Microsoft.Compute/sshPublicKeys", `"action": "generateKeyPair", "method": "POST"`, ""},
		{"azapi_resource", "Microsoft.Compute/sshPublicKeys", `"name": "a"`, ""},
		{"azapi_resource_action", "Microsoft.Compute/virtualMachines", `"action": "start"`, "it changes a Microsoft.Compute/virtualMachines"},
	} {
		p, err := plan.Parse([]byte(`{"format_version": "1.2", "resource_changes": [{"address": "` + c.change + `.a", "mode": "managed", "type": "` + c.change + `",
			"provider_name": "registry.terraform.io/Azure/azapi", "change": {"actions": ["create"], "before": null,
			"after": {"type": "` + c.kind + `@2024-01-01", ` + c.sets + `}, "after_unknown": {}}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		set, err := mapping.Load(mappings.Files, p.Types())
		if err != nil {
			t.Fatal(err)
		}
		result, err := Run(Options{Plan: p, Mappings: set, Usage: &usage.File{}, Bundle: bundle, At: estimatetest.At})
		if err != nil {
			t.Fatal(err)
		}
		if got := result.Resources[0].Unsupported; !strings.HasPrefix(got, c.reason) || (got == "") != (c.reason == "") {
			t.Errorf("a change of a %s is not priced: %q, want %q", c.kind, got, c.reason)
		}
	}
}
