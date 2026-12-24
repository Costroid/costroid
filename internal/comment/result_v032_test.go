package comment

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/policy"
)

// resultV032SchemaPath is result/v0.32 of Costroid/costroid-schemas, copied.
var resultV032SchemaPath = filepath.Join("testdata", "result-v0.32.schema.json")

// resultV032SchemaSHA256 is the SHA-256 of result/v0.32/result.schema.json in
// Costroid/costroid-schemas:
//
//	git show main:result/v0.32/result.schema.json | sha256sum
const resultV032SchemaSHA256 = "e2ee549d66f29dbf725d0a9eb2b9aa25bcc4268fb7df37136ff43c8cd74f07a8"

// TestResultV032SchemaCopyMatchesItsDigest holds the copied result/v0.32 schema
// to the published file byte for byte, and the keys of what the estimates leave
// out to the ones it states.
func TestResultV032SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV032SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV032SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.32 is %s", got, resultV032SchemaSHA256)
	}
	var document struct {
		ID string `json:"$id"`
		schemaKeys
		Defs map[string]schemaKeys `json:"$defs"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(document.ID, "/result/v0.32/result.schema.json") || !strings.Contains(string(document.Properties["schema"]), `"`+schemaV032+`"`) {
		t.Errorf("the copied schema is %s, naming %s; Block emits %q", document.ID, document.Properties["schema"], schemaV032)
	}
	named := append(jsonKeys(reflect.TypeFor[focusfile.UnpricedPart]()), "had_price", "usage_key")
	slices.Sort(named)
	for name, c := range map[string]struct {
		code   []string
		schema schemaKeys
	}{
		"the object":                {jsonKeys(reflect.TypeFor[Block]()), document.schemaKeys},
		"what the estimates leave":  {jsonKeys(reflect.TypeFor[BlockLeftOut]()), document.Defs["leftOut"]},
		"what no price matched":     {jsonKeys(reflect.TypeFor[BlockNoPrice]()), document.Defs["noPrice"]},
		"a part that none matched":  {named, document.Defs["partWithNoPrice"]},
		"the reports before it":     {jsonKeys(reflect.TypeFor[BlockEarlier]()), document.Defs["earlier"]},
		"an unpriced change, as is": {jsonKeys(reflect.TypeFor[focusfile.UnpricedPart]()), document.Defs["unpricedChange"]},
	} {
		if fromSchema := c.schema.keys(); !slices.Equal(c.code, fromSchema) {
			t.Errorf("%s: the code writes %v, result/v0.32 states %v", name, c.code, fromSchema)
		}
	}
}

// withoutPrices is the report of an estimate by Costroid that leaves out some of
// its resources, with a note of the parts that no price matched.
func withoutPrices(t *testing.T, parts ...focusfile.NoPricePart) Input {
	t.Helper()
	input := noAgentStates(t)["no-agent-budget-without-prices"]
	note := focusfile.LeftOut(focusfile.DefaultSource, nil, 0).WithNoPrice(parts)
	input.EstimateNote = &note
	if len(input.Ledger.Infrastructure.Figures) != 1 || input.Ledger.Infrastructure.Figures[0].Stated.Unmatched != 0 {
		t.Fatalf("the sample's estimate is %+v", input.Ledger.Infrastructure.Figures)
	}
	input.Ledger.Infrastructure.Figures = slices.Clone(input.Ledger.Infrastructure.Figures)
	input.Ledger.Infrastructure.Figures[0].Stated.Resources, input.Ledger.Infrastructure.Figures[0].Stated.Unmatched = 14, 2
	return input
}

// TestWhatHasNoPriceIsWrittenAsV032 holds each copy of the object to the copied
// schema, reads it and writes it again byte for byte. An object that says it is
// older is refused, and so is a 0.32 object that holds nothing 0.32 adds.
func TestWhatHasNoPriceIsWrittenAsV032(t *testing.T) {
	lost := lostPrices()
	unnamed := lost
	unnamed.NoPrice, unnamed.NoPriceMore = nil, 7
	noRoom := withoutPrices(t)
	noRoom.EstimateNote = &unnamed
	for name, c := range map[string]struct {
		input Input
		want  string
	}{
		"some had one":  {withoutPrices(t, lost.NoPrice...), `"no_price":{"parts":5,"resources":3,"had_price":2,"named":[{"resource":"aws_db_instance.orders","had_price":true},{"resource":"aws_msk_cluster.events","had_price":true},{"resource":"azurerm_frontdoor.edge"},{"resource":"aws_lb.api","part":"capacity units"},{"resource":"aws_instance.a","part":"root volume"}]}`},
		"a part alone":  {withoutPrices(t, lost.NoPrice[3]), `"no_price":{"parts":1,"named":[{"resource":"aws_lb.api","part":"capacity units"}]}`},
		"a key decides": {withoutPrices(t, focusfile.NoPricePart{UnpricedPart: focusfile.UnpricedPart{Resource: "aws_autoscaling_group.workers"}, Key: "instance_type"}), `"no_price":{"parts":1,"resources":1,"named":[{"resource":"aws_autoscaling_group.workers","usage_key":"instance_type"}]}`},
		"no room":       {noRoom, `"left_out":{"no_price":{"parts":7,"resources":3,"had_price":2}}`},
		"all wait":      {withoutPrices(t), `"left_out":{"no_price":{"parts":0}}`},
	} {
		for copied, object := range copies(t, c.input) {
			if err := resultSchemaErrors(compileSchemaFile(t, resultV032SchemaPath), object); err != nil {
				t.Errorf("%s, %s breaks %s: %v\n%s", name, copied, schemaV032, err, object)
			}
			if !strings.Contains(compact(t, object), c.want) {
				t.Errorf("%s, %s does not say %s:\n%s", name, copied, c.want, object)
			}
		}
		object, err := Result(c.input)
		if err != nil {
			t.Fatal(err)
		}
		block, err := ParseResult(fenced(object))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if again, err := block.encode(); err != nil || again != object {
			t.Errorf("%s: written again as\n%s\nwant\n%s (%v)", name, again, object, err)
		}
		older := strings.Replace(object, `"`+schemaV032+`"`, `"`+schemaV031+`"`, 1)
		if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "which only costroid.result/0.32 defines") {
			t.Errorf("%s, stated as 0.31: %v", name, err)
		}
	}
	object, err := Result(noAgentStates(t)["no-agent-budget-on-part"])
	if err != nil || !strings.Contains(object, `"`+schemaV031+`"`) {
		t.Fatalf("an object that lacks no price is no 0.31 object (%v):\n%s", err, object)
	}
	newer := strings.Replace(object, `"`+schemaV031+`"`, `"`+schemaV032+`"`, 1)
	if _, err := ParseResult(fenced(newer)); err == nil || !strings.Contains(err.Error(), "holds nothing only costroid.result/0.32 defines") {
		t.Errorf("an object with nothing new, stated as 0.32: %v", err)
	}
}

// TestAnotherReportSaysTheSameOfABudget has a comment's run report on a commit
// whose budget was judged without some parts. Its title and its line on the
// budget say of them what the first report said, names included, and an approval
// of the first report keeps its words too. The report of an object that cannot
// tell the parts apart speaks of the figure's resources, as before.
func TestAnotherReportSaysTheSameOfABudget(t *testing.T) {
	inShop := func(resource, part string, had bool) focusfile.NoPricePart {
		return focusfile.NoPricePart{UnpricedPart: focusfile.UnpricedPart{Project: "shop", Resource: resource, Part: part}, HadPrice: had}
	}
	inEdge := inShop("aws_msk_cluster.events", "", false)
	inEdge.Project = "edge"
	for name, c := range map[string]struct {
		first Input
		title string
		line  string
	}{
		"some had one": {withoutPrices(t, inShop("aws_db_instance.orders", "", true), inEdge), "2 parts of the plan have no price, and 1 of them had one before the change.",
			"The infrastructure budget is judged without 2 parts of the plan that have no price. 1 of them had one before the change: in `shop`, `aws_db_instance.orders`. The rest had none: in `edge`, `aws_msk_cluster.events`."},
		"a part alone": {withoutPrices(t, inShop("aws_lb.api", "capacity units", false)), "", "The infrastructure budget is judged without 1 part of the plan that has no price: `aws_lb.api`, capacity units."},
		"all wait":     {withoutPrices(t), "", ""},
	} {
		again := withVerdict(t, goldenVerdict(t, "policy:\n  infrastructure_budget:\n    amount: \"200\"\n    currency: USD\n", policy.Unverified, insidePeriod)).WithEarlier(saidBefore(t, c.first))
		for which, input := range map[string]Input{"the first report": c.first, "the later report": again} {
			body, err := Comment(input)
			if err != nil {
				t.Fatal(err)
			}
			body, _, _ = strings.Cut(body, "<summary>Machine")
			if c.line != "" && !strings.Contains(body, c.line) || c.line == "" && strings.Contains(body, "judged without") {
				t.Errorf("%s, %s does not say %q of the budget:\n%s", name, which, c.line, body)
			}
			title := input.telling().sentence()
			if c.title != "" && !strings.Contains(title, c.title) || c.title == "" && strings.Contains(title, "no price") {
				t.Errorf("%s, the title of %s is %q, want %q in it", name, which, title, c.title)
			}
		}
	}
}

// TestAReportTakesNoPartWithNoPriceThatACountDenies refuses what an earlier
// object says of parts with no price where its counts and its names disagree.
func TestAReportTakesNoPartWithNoPriceThatACountDenies(t *testing.T) {
	named := lostPrices().NoPrice[:3]
	for name, left := range map[string]BlockNoPrice{
		"minus one part":            {Parts: -1},
		"more resources than parts": {Parts: 1, Resources: 2},
		"more had one than parts":   {Parts: 1, HadPrice: 2},
		"more names than parts":     {Parts: 2, Resources: 2, HadPrice: 2, Named: named},
		"more names had one":        {Parts: 3, Resources: 3, HadPrice: 1, Named: named},
		"more resources named":      {Parts: 3, Resources: 2, HadPrice: 2, Named: named},
		"a key with a line end":     {Parts: 1, Resources: 1, Named: []focusfile.NoPricePart{{UnpricedPart: focusfile.UnpricedPart{Resource: "aws_lb.api"}, Key: "instance\ntype"}}},
	} {
		if (&BlockLeftOut{NoPrice: &left}).check() == nil {
			t.Errorf("%s: a report takes it from a check run", name)
		}
	}
	if err := (&BlockLeftOut{NoPrice: &BlockNoPrice{Parts: 9, Resources: 3, HadPrice: 2, Named: named}}).check(); err != nil {
		t.Errorf("the form a report writes is refused: %v", err)
	}
}
