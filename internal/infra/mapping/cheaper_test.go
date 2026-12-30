package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Costroid/costroid/internal/infra/mappings"
)

// ruleFile is a file of one rule, sound but for the lines given, each of which
// takes the place of the key it starts with. An empty value drops the key.
func ruleFile(lines ...string) string {
	keys := []string{"name", "type", "when", "parts", "set", "keeps", "page", "read", "running", "apply", "now", "product", "check"}
	rule := map[string]string{
		"name":    "old_disk",
		"type":    "example_disk",
		"when":    `attr("kind").startsWith("ssd ")`,
		"set":     `[{path: kind, to: 'first_lasting("ends", "ssd ", 12)'}]`,
		"keeps":   "The size stays as it is.",
		"page":    "https://example.com/disk",
		"read":    "2026-12-21",
		"running": "same",
		"apply":   "{when: at_once, does: The disk stays in use., page: 'https://example.com/change'}",
	}
	for _, line := range lines {
		key, value, _ := strings.Cut(line, ": ")
		rule[key] = value
		if !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	var b strings.Builder
	b.WriteString("schema: costroid.cheaper/v1\nrules:\n  -\n")
	for _, key := range keys {
		if rule[key] != "" {
			fmt.Fprintf(&b, "    %s: %s\n", key, rule[key])
		}
	}
	return b.String()
}

func loadRules(t *testing.T, rules string) (*Set, error) {
	t.Helper()
	return Load(fstest.MapFS{
		"example/schema.json":       {Data: []byte(testSchema)},
		"example/example_disk.yaml": {Data: []byte(remedied(""))},
		CheaperRules:                {Data: []byte(rules)},
	}, nil)
}

func TestARuleThatCannotBeHeldToIsRefusedAtLoad(t *testing.T) {
	if _, err := loadRules(t, ruleFile()); err != nil {
		t.Fatalf("the rule the cases change: %v", err)
	}
	for _, tc := range []struct{ line, want string }{
		{"name: Old Disk", "needs a name in lower-case words"},
		{"type: example_tape", "is for example_tape, which no mapping prices"},
		{"when: ", "needs settings to change, and when or parts"},
		{"set: ", "needs settings to change, and when or parts"},
		{"when: attr(\"kind\")", "when: "},
		{"set: [{path: size, to: '\"9\"'}]", "size: "},
		{"set: [{path: weight, to: '\"9\"'}]", `sets "weight", which is no text, number or bool attribute`},
		{"set: [{path: kind, to: 'first_lasting(\"none\", \"\", 12)'}]", "the file states no table none"},
		{"parts: [tape]", `names the part "tape"`},
		{"becomes: {disk: tape}", `names the part "tape"`},
		{"keeps: The size stays", "a sentence that says what stays the same"},
		{"keeps: See [this](https://example.com).", "a sentence that says what stays the same"},
		{"page: http://example.com/disk", "the https url of the provider's page"},
		{"read: yesterday", "the day it was read"},
		{"running: maybe", "needs running: same, restart, upgrade or none"},
		{"running: upgrade", "needs now and product where running is upgrade"},
		{"running: restart", "needs down, a sentence, where running is restart"},
		{"down: The disk stops.", "needs down, a sentence, where running is restart"},
		{"product: Disk", "needs now and product where running is upgrade"},
		{"check: {cable: the cable fits.}", "each check to be one a report knows"},
		{"check: {image_drivers: the image has the driver}", "the end of a sentence"},
		{"saves: 9", "field saves not found"},
		{"without: [tape]", `names the part "tape"`},
		{"apart: [tape]", `names the part "tape"`},
		{"made_from: true", "needs paid_by and running: none where made_from is set"},
		{"apply: ", "needs apply with when: at_once, maintenance_window"},
		{"apply: {when: at night, does: It stops., page: 'https://example.com/change'}", "needs apply with when: at_once, maintenance_window"},
		{"apply: {when: new_instances, does: It stops., page: 'https://example.com/change'}", "new_instances where made_from is set"},
		{"apply: {when: maintenance_window, does: It stops., page: 'https://example.com/change'}", "waits for a maintenance window, and example_disk has no apply_immediately"},
		{"apply: {when: at_once, does: It stops, page: 'https://example.com/change'}", "needs does, a sentence, and page under apply"},
		{"apply: {when: at_once, does: It stops., before: '@here', page: 'https://example.com/change'}", "needs does, a sentence, and page under apply"},
		{"apply: {when: at_once, does: It stops.}", "needs does, a sentence, and page under apply"},
		{"apply: {when: at_once, does: It stops., page: 'https://example.com/change', also: [{path: allowed, to: 'true'}]}", `sets "allowed", which is no text, number or bool attribute`},
		{"look: {why: It can lose data., page: 'https://example.com/change'}", "under look, running: none and no apply"},
		{"paid_by: [{type: Example Shelf, through: disk}]", "needs a type and through of each it is paid by"},
		{"paid_by: [{type: example_disk}]", "needs a type and through of each it is paid by"},
		{"paid_by: [{type: example_disk, through: kind, unlike: {kind: '['}}]", "needs unlike to hold regular expressions"},
		{"paid_by: [{type: example_tape, through: kind}]", "is paid by example_tape, which no mapping prices"},
		{"paid_by: [{type: example_disk, through: kind or weight}]", `reads "weight", which is no text attribute of example_disk`},
		{"paid_by: [{type: example_disk, through: kind, repeats: size}]", `reads "size", which is no text attribute of example_disk`},
	} {
		if _, err := loadRules(t, ruleFile(tc.line)); err == nil || !strings.HasPrefix(err.Error(), CheaperRules+": ") || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", tc.line, err, tc.want)
		}
	}
	for _, line := range []string{
		"set: [{path: kind, to: 'attr(\"kind\")'}]",
		"check: {image_drivers: the image has the driver.}",
		"apply: {when: at_once, does: It stops., before: Copy it first., page: 'https://example.com/change'}",
	} {
		if _, err := loadRules(t, ruleFile("suggest: true", line)); err == nil || !strings.Contains(err.Error(), "needs suggest only where its first setting gets a plain text") {
			t.Errorf("suggest beside %s: %v", line, err)
		}
	}
	if _, err := loadRules(t, ruleFile("paid_by: [{type: example_disk, through: kind}]", "parts: [tape]")); err == nil || !strings.Contains(err.Error(), `names the part "tape"`) {
		t.Errorf("a part no payer has: %v", err)
	}
	twice := ruleFile() + strings.TrimPrefix(ruleFile(), "schema: costroid.cheaper/v1\nrules:\n")
	if _, err := loadRules(t, twice); err == nil || !strings.Contains(err.Error(), "is there twice") {
		t.Errorf("one name twice: %v", err)
	}
	if _, err := loadRules(t, strings.Replace(ruleFile(), "cheaper/v1", "cheaper/v2", 1)); err == nil || !strings.Contains(err.Error(), "this release reads costroid.cheaper/v1") {
		t.Errorf("another format: %v", err)
	}
}

func TestARuleOffersNothingOnAValueThePlanDoesNotState(t *testing.T) {
	set, err := loadRules(t, ruleFile())
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("example/cloud", "example_disk")
	at := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		after, unknown, offer string
		known                 bool
	}{
		{`{"kind": "ssd 9"}`, `{}`, "11", true},
		{`{"kind": "hdd 4"}`, `{}`, "", true},
		{`{}`, `{"kind": true}`, "", false},
		{`{}`, `{}`, "", false},
	} {
		offer, known, err := m.OfferOf(m.Cheaper[0], Input{After: object(t, tc.after, tc.unknown), At: at})
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if offer != nil {
			got = offer.Values[0].To.(string)
			if want := time.Date(2028, 3, 1, 0, 0, 0, 0, time.UTC); !offer.Until.Equal(want) {
				t.Errorf("%s: until %s, want %s", tc.after, offer.Until, want)
			}
		}
		if got != tc.offer || known != tc.known {
			t.Errorf("%s with %s: %q and %t, want %q and %t", tc.after, tc.unknown, got, known, tc.offer, tc.known)
		}
	}
}

// TestTheShippedRulesReachTheirMappings: a rule reaches the mapping of its
// type, in each provider's directory, and a set without the file has none.
func TestTheShippedRulesReachTheirMappings(t *testing.T) {
	rules, err := ReadCheaper(mappings.Files)
	if err != nil {
		t.Fatal(err)
	}
	set, err := Load(mappings.Files, nil)
	if err != nil {
		t.Fatal(err)
	}
	left := map[string]bool{}
	for _, rule := range rules {
		left[rule.Name] = true
	}
	for _, provider := range []string{"hashicorp/aws", "hashicorp/azurerm", "hashicorp/google"} {
		for _, rule := range rules {
			if m, found := set.Lookup(provider, rule.Type); found && slices.ContainsFunc(m.Cheaper, func(c Cheaper) bool { return c.Name == rule.Name }) {
				delete(left, rule.Name)
			}
		}
	}
	if len(left) > 0 {
		t.Errorf("no mapping has %s", strings.Join(slices.Sorted(maps.Keys(left)), ", "))
	}
	// A command that reads the types of its plan alone loads no other.
	if _, err := Load(mappings.Files, []string{"aws_instance"}); err != nil {
		t.Errorf("one type: %v", err)
	}
	if none, err := ReadCheaper(fstest.MapFS{}); err != nil || none != nil {
		t.Errorf("a directory without the file: %v, %v", none, err)
	}
}
