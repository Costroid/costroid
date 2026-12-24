package comment

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/opportunity"
)

// resultV025SchemaPath is result/v0.25 of Costroid/costroid-schemas, copied.
var resultV025SchemaPath = filepath.Join("testdata", "result-v0.25.schema.json")

// resultV025SchemaSHA256 is the SHA-256 of result/v0.25/result.schema.json in
// Costroid/costroid-schemas:
//
//	git show main:result/v0.25/result.schema.json | sha256sum
const resultV025SchemaSHA256 = "7051b16eb48a8287b3e0f7a7f701525f0dc3776fa51f822a3194a09c797ee303"

// TestResultV025SchemaCopyMatchesItsDigest holds the copied result/v0.25
// schema to the published file byte for byte, and the keys of the object to the
// ones it states.
func TestResultV025SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV025SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV025SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.25 is %s", got, resultV025SchemaSHA256)
	}
	var document struct {
		ID         string                     `json:"$id"`
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(document.ID, "/result/v0.25/result.schema.json") || !strings.Contains(string(document.Properties["schema"]), `"`+schemaV025+`"`) {
		t.Errorf("the copied schema is %s, naming %s; Block emits %q", document.ID, document.Properties["schema"], schemaV025)
	}
	if fromSchema, fromBlock := slices.Sorted(maps.Keys(document.Properties)), keysBeforeV027(); !slices.Equal(fromSchema, fromBlock) {
		t.Errorf("Block's keys %v, the schema's %v", fromBlock, fromSchema)
	}
}

const (
	stackDB = "shop/OrdersA9B65338"
	ordersL = "Shop/Orders/Resource"
)

// stackStates are reports of a change set: of a template that a person wrote,
// and of one that a CDK program made, whose resources have a construct. The
// last two are of a Terraform plan, whose offer has a part priced on a default.
func stackStates(t *testing.T) map[string]Input {
	t.Helper()
	offered := opportunity.Waste{Change: opportunity.Kept, Setting: "Properties.EngineVersion", Value: "15", ValueUntil: "2028-03-01T00:00:00Z", Less: "297.6", Quality: opportunity.Complete}
	defaulted := offered
	defaulted.Setting, defaulted.Quality = "engine_version", opportunity.Defaulted
	at := func(address, construct string, waste opportunity.Waste) Input {
		note := noteOf(map[string]opportunity.Waste{address: waste})
		note.Changed[0].Construct = construct
		input := realInput(t)
		input.Opportunities = opportunity.Notes{note}.Read(opportunity.List{ReadAt: "2026-12-21T20:40:11Z",
			Matches: []opportunity.Match{answerOf(extended, supported+" (USD)", supported, address)}})
		return input
	}
	of := func(construct string, waste opportunity.Waste) Input { return at(stackDB, construct, waste) }
	disk := cheaperOffer("shop/Data1B2C3D4E", "ebs_gp2_to_gp3", "Properties.VolumeType", "gp2", "gp3", "32.234375")
	disk.Construct = "Shop/Data"
	cheaper := withHCPEstimate(t, realInput(t), hcpEstimateLines(t, "USD"))
	cheaper.CheaperSettings = cheaperFound(t, opportunity.CheaperNote{Offers: []opportunity.CheaperOffer{disk}})
	return map[string]Input{
		"stack-offer":             of("", offered),
		"stack-offer-construct":   of(ordersL, offered),
		"stack-offer-withheld":    withheld(of(ordersL, offered)),
		"stack-acts-construct":    of(ordersL, opportunity.Waste{Change: opportunity.Ended}),
		"stack-named-construct":   of("Shop/<b>Orders`/Resource", opportunity.Waste{Change: opportunity.Kept}),
		"stack-cheaper-construct": cheaper,

		"opportunity-offer-on-a-default":          at(ordersDB, "", defaulted),
		"opportunity-offer-on-a-default-withheld": withheld(at(ordersDB, "", defaulted)),
	}
}

// addedIn025 reports whether the report holds what only a result/v0.25 object
// does: a failure or the estimates of an earlier report on the same commit, a
// construct, an opportunity's setting that is no attribute's name, or its figure
// with a part priced on a default.
func addedIn025(input Input) bool {
	return input.earlier.block() != nil && input.earlier.FailedCommit == "" || input.Opportunities != nil && slices.ContainsFunc(input.Opportunities.Entries, func(entry opportunity.Entry) bool {
		return entry.Construct != "" || entry.SetsNoAttribute() || entry.OnADefault()
	}) ||
		input.CheaperSettings != nil && slices.ContainsFunc(input.CheaperSettings.Entries, func(entry opportunity.CheaperEntry) bool { return entry.Construct != "" })
}

// TestAStacksWordsAreWrittenAsV025 holds each object to the copied schema,
// reads it and writes it again byte for byte. An object that says it is older is
// refused, and so is a 0.25 object that holds nothing new in it. The same
// change in Terraform's words is written as before.
func TestAStacksWordsAreWrittenAsV025(t *testing.T) {
	schema := compileSchemaFile(t, resultV025SchemaPath)
	for name, input := range stackStates(t) {
		input = whole(input)
		for copied, object := range copies(t, input) {
			var block Block
			if err := json.Unmarshal([]byte(object), &block); err != nil {
				t.Fatal(err)
			}
			if block.Amounts == amountsWithheld && input.Opportunities == nil {
				// The copy states no cheaper setting, so it holds no construct.
				if block.Schema == schemaV025 {
					t.Errorf("%s, %s: written as %s with no construct", name, copied, block.Schema)
				}
				continue
			}
			if err := resultSchemaErrors(schema, object); err != nil || block.Schema != schemaV025 {
				t.Errorf("%s, %s: written as %s, which breaks result/v0.25: %v\n%s", name, copied, block.Schema, err, object)
			}
		}
		object, err := Result(input)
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
		older := strings.Replace(object, `"`+schemaV025+`"`, `"`+schemaV024+`"`, 1)
		if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "which only costroid.result/0.25 defines") {
			t.Errorf("%s, stated as 0.24: %v", name, err)
		}
	}
	plain, err := Result(opportunityStates(t, realInput(t))["opportunity-offer"])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plain, `"`+schemaV019+`"`) {
		t.Errorf("an offer in Terraform's words is not written as 0.19:\n%s", plain)
	}
	if _, err := ParseResult(fenced(strings.Replace(plain, `"`+schemaV019+`"`, `"`+schemaV025+`"`, 1))); err == nil || !strings.Contains(err.Error(), "holds nothing only costroid.result/0.25 defines") {
		t.Errorf("a 0.25 object that 0.19 can state: %v", err)
	}
}

// TestTheCommentNamesTheConstruct reads what the comment calls a resource of a
// stack: its address, and the construct where one made it, with the characters
// that a code span cannot hold replaced. It reads too that a figure on a
// default says so.
func TestTheCommentNamesTheConstruct(t *testing.T) {
	const named = "`shop/OrdersA9B65338` (construct `Shop/Orders/Resource`)"
	want := map[string]string{
		"stack-offer":             "`shop/OrdersA9B65338` is named by the opportunity `AWS RDS Extended Support (USD)` on Costroid Platform, and this change leaves it in Extended Support. Setting `Properties.EngineVersion` to `15` would cost USD 297.60 a month less at list price",
		"stack-offer-construct":   named + " is named by the opportunity `AWS RDS Extended Support (USD)` on Costroid Platform, and this change leaves it in Extended Support. Setting `Properties.EngineVersion` to `15` would cost USD 297.60",
		"stack-offer-withheld":    named + " is named by the opportunity `AWS RDS Extended Support (USD)` on Costroid Platform, and this change leaves it in Extended Support. Setting `Properties.EngineVersion` to `15` would end that cost.",
		"stack-acts-construct":    "This change ends Extended Support on " + named + ", which the opportunity",
		"stack-named-construct":   "`shop/OrdersA9B65338` (construct `Shop/?b?Orders?/Resource`) is named by the opportunity",
		"stack-cheaper-construct": "`shop/Data1B2C3D4E` (construct `Shop/Data`) would cost USD 32.234375 a month less at list price with `Properties.VolumeType` set to `gp3`.",

		"opportunity-offer-on-a-default":          "Setting `engine_version` to `15` would cost USD 297.60 a month less at list price (estimated for 2026-12, prices of 2026-12-15). The figure takes a default for a value the plan does not state. Standard support for `15` ends on 2028-02-29.",
		"opportunity-offer-on-a-default-withheld": "Setting `engine_version` to `15` would end that cost. Standard support for `15` ends on 2028-02-29.",
	}
	for name, input := range stackStates(t) {
		body, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(body, want[name]) || want[name] == "" {
			t.Errorf("%s: the comment does not say %q:\n%s", name, want[name], body)
		}
	}
}
