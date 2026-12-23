package mapping

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Costroid/costroid/internal/infra/mappings"
)

// avoidableRuleFile is a file of one rule, sound but for the lines given, each
// of which takes the place of the key it starts with. An empty value drops the
// key.
func avoidableRuleFile(lines ...string) string {
	keys := []string{"name", "type", "parts", "unless", "within", "beside", "add", "pays", "lacks", "ends", "page", "read", "check"}
	rule := map[string]string{
		"name":   "disk_data",
		"type":   "example_disk",
		"parts":  "[disk]",
		"unless": "{zone: private}",
		"within": "example_disk",
		"add":    "{type: example_pool, settings: [{path: tier, to: 'free.{region}', names: true}, {path: network, to: Near}]}",
		"pays":   "Data through",
		"lacks":  "This plan has no pool.",
		"ends":   "Adding one is free.",
		"page":   "https://example.com/pool",
		"read":   "2026-12-20",
		"check":  "{open_connections: open connections break.}",
	}
	for _, line := range lines {
		key, value, _ := strings.Cut(line, ": ")
		rule[key] = value
		if !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	var b strings.Builder
	b.WriteString("schema: costroid.avoidable/v1\nrules:\n  -\n")
	for _, key := range keys {
		if rule[key] != "" {
			fmt.Fprintf(&b, "    %s: %s\n", key, rule[key])
		}
	}
	return b.String()
}

func loadAvoidable(t *testing.T, rules string) (*Set, error) {
	t.Helper()
	return Load(fstest.MapFS{
		"example/schema.json":       {Data: []byte(testSchema)},
		"example/example_disk.yaml": {Data: []byte(remedied(""))},
		AvoidableRules:              {Data: []byte(rules)},
	}, nil)
}

func TestAnAvoidableRuleThatCannotBeHeldToIsRefusedAtLoad(t *testing.T) {
	set, err := loadAvoidable(t, avoidableRuleFile())
	if err != nil || len(set.Avoidable) != 1 {
		t.Fatalf("the rule the cases change: %v", err)
	}
	if naming := set.Avoidable[0].Add.Naming(); naming.Path != "tier" || naming.In("here-1") != "free.here-1" {
		t.Errorf("the pool is told by %+v", naming)
	}
	for _, tc := range []struct{ line, want string }{
		{"name: Disk Data", "needs a name in lower-case words"},
		{"type: ", "a resource type and its parts"},
		{"parts: ", "a resource type and its parts"},
		{"parts: [tape]", `names the part "tape"`},
		{"unless: {size: big}", `reads "size", which is no text attribute of example_disk`},
		{"within: ", "needs the type of the network it is within"},
		{"within: example_tape", "names example_tape, which no mapping knows"},
		{"beside: example_tape", "names example_tape, which no mapping knows"},
		{"add: {type: example_pool, settings: [{path: tier, to: free}]}", "needs one setting that names the resource"},
		{"add: {type: example_pool, settings: [{path: tier, to: a, names: true}, {path: network, to: b, names: true}]}", "needs one setting that names the resource"},
		{"add: {type: example_pool, settings: [{path: width, to: a, names: true}]}", `reads "width", which is no text attribute of example_pool`},
		{"add: {type: example_pool, settings: [{path: tier, to: 'a `b`', names: true}]}", "an attribute and a text to give it"},
		{"pays: Data goes through.", "needs pays, the start of a sentence"},
		{"pays: See [this](https://example.com)", "needs pays, the start of a sentence"},
		{"lacks: This plan has no pool", "needs lacks and ends, each a sentence"},
		{"ends: ", "needs lacks and ends, each a sentence"},
		{"page: http://example.com/pool", "the https url of the provider's page"},
		{"read: yesterday", "the day it was read"},
		{"check: {cable: the cable fits.}", "each check to be one a report knows"},
		{"check: {source_ip_policy: a policy}", "the end of a sentence"},
		{"saves: 9", "field saves not found"},
	} {
		if _, err := loadAvoidable(t, avoidableRuleFile(tc.line)); err == nil || !strings.HasPrefix(err.Error(), AvoidableRules+": ") || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", tc.line, err, tc.want)
		}
	}
	twice := avoidableRuleFile() + strings.TrimPrefix(avoidableRuleFile(), "schema: costroid.avoidable/v1\nrules:\n")
	if _, err := loadAvoidable(t, twice); err == nil || !strings.Contains(err.Error(), "is there twice") {
		t.Errorf("one name twice: %v", err)
	}
	if _, err := loadAvoidable(t, strings.Replace(avoidableRuleFile(), "avoidable/v1", "avoidable/v2", 1)); err == nil || !strings.Contains(err.Error(), "this release reads costroid.avoidable/v1") {
		t.Errorf("another format: %v", err)
	}
	if none, err := ReadAvoidable(fstest.MapFS{}); err != nil || none != nil {
		t.Errorf("a directory without the file: %v, %v", none, err)
	}
}

// TestTheShippedAvoidableRulesLoadWithTheTypesOfAnyPlan: a command loads the
// mappings of the types its plan holds, and the rules with them.
func TestTheShippedAvoidableRulesLoadWithTheTypesOfAnyPlan(t *testing.T) {
	rules, err := ReadAvoidable(mappings.Files)
	if err != nil {
		t.Fatal(err)
	}
	for _, types := range [][]string{nil, {"aws_nat_gateway"}, {"azurerm_managed_disk"}} {
		if set, err := Load(mappings.Files, types); err != nil || len(set.Avoidable) != len(rules) {
			t.Errorf("with the types %q: %v", types, err)
		}
	}
}
