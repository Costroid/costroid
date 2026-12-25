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

	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/opportunity"
)

// resultV023SchemaPath is result/v0.23 of Costroid/costroid-schemas, copied.
var resultV023SchemaPath = filepath.Join("testdata", "result-v0.23.schema.json")

// resultV023SchemaSHA256 is the SHA-256 of result/v0.23/result.schema.json in
// Costroid/costroid-schemas:
//
//	git show main:result/v0.23/result.schema.json | sha256sum
const resultV023SchemaSHA256 = "0e6092fe3524b8f0154d28e722fa3399ee4e7be08f52e862345f87f44ffc576f"

// TestResultV023SchemaCopyMatchesItsDigest holds the copied result/v0.23
// schema to the published file byte for byte, and the keys of the object to the
// ones it states.
func TestResultV023SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV023SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV023SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.23 is %s", got, resultV023SchemaSHA256)
	}
	var document struct {
		ID         string                     `json:"$id"`
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(document.ID, "/result/v0.23/result.schema.json") || !strings.Contains(string(document.Properties["schema"]), `"`+schemaV023+`"`) {
		t.Errorf("the copied schema is %s, naming %s; Block emits %q", document.ID, document.Properties["schema"], schemaV023)
	}
	if fromSchema, fromBlock := slices.Sorted(maps.Keys(document.Properties)), keysBeforeV025(); !slices.Equal(fromSchema, fromBlock) {
		t.Errorf("Block's keys %v, the schema's %v", fromBlock, fromSchema)
	}
}

// gatewayCharge is the charge of a NAT gateway for data to a service that has a
// gateway endpoint, as infra estimate notes it.
func gatewayCharge(address, service string) opportunity.AvoidableCharge {
	return opportunity.AvoidableCharge{
		Address: address, Instances: 1, Rule: "nat_gateway_data_to_" + service, Unit: "GB", UnitPrice: "0.052",
		Add: opportunity.AddedFor{Type: "aws_vpc_endpoint", Settings: []opportunity.AddedSetting{
			{Path: "service_name", To: "com.amazonaws.eu-central-1." + service}, {Path: "vpc_endpoint_type", To: "Gateway"},
		}},
	}
}

// avoidableRules are the rules the program carries, as a report reads them.
func avoidableRules(t *testing.T) []opportunity.AvoidableRule {
	t.Helper()
	carried, err := mapping.ReadAvoidable(mappings.Files)
	if err != nil {
		t.Fatal(err)
	}
	var rules []opportunity.AvoidableRule
	for _, rule := range carried {
		rules = append(rules, opportunity.AvoidableRule{
			Name: rule.Name, Page: rule.Page, Read: rule.Read, Pays: rule.Pays, Lacks: rule.Lacks, Ends: rule.Ends,
			Check: rule.Check, Running: mapping.OpenConnections,
		})
	}
	return rules
}

// withCharges is the report with what the note of a project names.
func withCharges(t *testing.T, input Input, project string, cheaper *opportunity.CheaperNote, charges ...opportunity.AvoidableCharge) Input {
	t.Helper()
	note := noteOf(nil)
	note.Project, note.Cheaper, note.Avoidable = project, cheaper, &opportunity.AvoidableNote{Charges: charges}
	text, err := note.Encode()
	if err != nil {
		t.Fatal(err)
	}
	notes, err := opportunity.ParseNotes([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	none := func(string) bool { return false }
	input.CheaperSettings, input.AvoidableCharges = notes.CheaperSettings(carriedRules(t), none), notes.AvoidableCharges(avoidableRules(t), none)
	return input
}

// avoidableStates are reports of a plan whose NAT gateways carry data an
// endpoint would: one gateway the change adds, three of a block that run beside
// two cheaper settings, more than the comment names, and beside an agent that
// searched the web.
func avoidableStates(t *testing.T) map[string]Input {
	t.Helper()
	plan := func() Input { return noAgentInput(t, hcpEstimateLines(t, "USD"), "version: 1\n", insidePeriod) }
	zones := gatewayCharge("aws_nat_gateway.zone", "s3")
	zones.Instances, zones.Runs = 3, true
	disks := cheaperOffer("aws_ebs_volume.data", "ebs_gp2_to_gp3", "type", "gp2", "gp3", "35.7")
	orders := cheaperOffer("module.db.aws_db_instance.orders", "rds_postgres_extended_support", "engine_version", "12", "15", "178.12")
	orders.Runs = true
	states := map[string]Input{
		"avoidable-charge": withCharges(t, plan(), "", nil, gatewayCharge("aws_nat_gateway.main", "s3")),
		"avoidable-charge-beside-cheaper-settings": withCharges(t, plan(), "network",
			&opportunity.CheaperNote{Offers: []opportunity.CheaperOffer{orders, disks}, Unknown: 1}, zones),
		"avoidable-charge-more": withCharges(t, plan(), "", nil,
			gatewayCharge("aws_nat_gateway.zone", "s3"), gatewayCharge("aws_nat_gateway.main", "dynamodb"),
			gatewayCharge("aws_nat_gateway.zone", "dynamodb"), gatewayCharge("aws_nat_gateway.main", "s3")),
		"avoidable-charge-beside-web-searches": withCharges(t, searchedInput(t), "", nil, gatewayCharge("aws_nat_gateway.main", "s3")),
	}
	states["avoidable-charge-withheld"] = withheld(states["avoidable-charge"])
	return states
}

// TestTheCommentStatesTheAvoidableCharges reads the paragraphs of each state,
// which the comment folds. A copy that withholds amounts has none.
func TestTheCommentStatesTheAvoidableCharges(t *testing.T) {
	const (
		s3       = "This plan has no gateway endpoint for S3 in its VPC. Adding one is free, and the data then no longer passes the NAT gateway ([page](https://docs.aws.amazon.com/vpc/latest/privatelink/vpc-endpoints-s3.html))."
		dynamodb = "This plan has no gateway endpoint for DynamoDB in its VPC. Adding one is free, and the data then no longer passes the NAT gateway ([page](https://docs.aws.amazon.com/vpc/latest/privatelink/vpc-endpoints-ddb.html))."
		bucket   = " Check first: a bucket policy that lets a caller in by its public IP address."
	)
	one := "Data to S3 through `aws_nat_gateway.main` costs USD 0.052 a GB at list price. " + s3 + bucket
	want := map[string][]string{
		"avoidable-charge": {one},
		"avoidable-charge-beside-cheaper-settings": {
			"Data to S3 through each of 3 `aws_nat_gateway.zone` costs USD 0.052 a GB at list price. " + s3 + " Check first: open connections to S3 break when the endpoint is added." + bucket},
		"avoidable-charge-more": {
			"Data to DynamoDB through `aws_nat_gateway.main` costs USD 0.052 a GB at list price. " + dynamodb + " Check first: a policy that lets a caller in by its public IP address.",
			one + " The machine block counts 2 more like this."},
		"avoidable-charge-beside-web-searches": {one},
		"avoidable-charge-withheld":            nil,
	}
	states := avoidableStates(t)
	if len(states) != len(want) {
		t.Fatalf("%d states, and %d are told", len(states), len(want))
	}
	for name, input := range states {
		if got := input.avoidableParagraphs(input.Amounts == AmountsShown); !slices.Equal(got, want[name]) {
			t.Errorf("%s reads\n%s\nwant\n%s", name, strings.Join(got, "\n\n"), strings.Join(want[name], "\n\n"))
		}
		comment, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		for _, paragraph := range want[name] {
			if fold := payLessFold.FindString(comment); !strings.Contains(fold, "\n"+paragraph+"\n") {
				t.Errorf("%s: the fold with the ways to pay less does not say\n%s", name, paragraph)
			}
		}
		if len(want[name]) == 0 && strings.Contains(readable(comment), "NAT gateway") {
			t.Errorf("%s: the comment names a charge", name)
		}
	}
}

// TestAvoidableChargesAreWrittenAsV023 holds the objects of each state to the
// copied schema. The charges change neither the check's conclusion nor its
// title, and a copy that withholds amounts is the object the same report writes
// without them.
func TestAvoidableChargesAreWrittenAsV023(t *testing.T) {
	schema := compileSchemaFile(t, resultV023SchemaPath)
	for name, input := range avoidableStates(t) {
		input = whole(input)
		without := input
		without.AvoidableCharges = nil
		if input.Conclusion() != without.Conclusion() || VerdictSentence(input) != VerdictSentence(without) {
			t.Errorf("%s: the charges change the check's conclusion or its title", name)
		}
		before := copies(t, without)
		for copied, object := range copies(t, input) {
			var block Block
			if err := json.Unmarshal([]byte(object), &block); err != nil {
				t.Fatal(err)
			}
			if block.Amounts != amountsShown {
				if object != before[copied] {
					t.Errorf("%s, %s: a withheld copy states them:\n%s", name, copied, object)
				}
				continue
			}
			if err := resultSchemaErrors(schema, object); err != nil || block.Schema != schemaV023 {
				t.Errorf("%s, %s: written as %s, which breaks result/v0.23: %v\n%s", name, copied, block.Schema, err, object)
			}
			if copied == "run before a check" {
				continue
			}
			again, err := ParseResult(fenced(object))
			if err != nil {
				t.Errorf("%s, %s is not read: %v", name, copied, err)
				continue
			}
			if written, err := again.encode(); err != nil || written != object {
				t.Errorf("%s, %s is not written again byte for byte: %v", name, copied, err)
			}
			withheld, err := again.withoutAmounts().encode()
			if err != nil || strings.Contains(withheld, "avoidable_charges") {
				t.Errorf("%s, %s: a copy without amounts holds them: %v", name, copied, err)
			}
			older := strings.Replace(object, `"`+schemaV023+`"`, `"`+schemaV022+`"`, 1)
			if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "which only costroid.result/0.23 defines") {
				t.Errorf("%s, stated as 0.22: %v", name, err)
			}
		}
	}
	plain, err := Result(whole(cheaperStates(t)["cheaper-settings"]))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseResult(fenced(strings.Replace(plain, `"`+schemaV021+`"`, `"`+schemaV023+`"`, 1))); err == nil || !strings.Contains(err.Error(), "holds nothing only costroid.result/0.23 defines") {
		t.Errorf("an object with no charge, stated as 0.23: %v", err)
	}
}

// TestManyAvoidableChargesStayInsideTheCommentsLimit renders as many as a note
// holds, each text of the note's at its longest.
func TestManyAvoidableChargesStayInsideTheCommentsLimit(t *testing.T) {
	var charges []opportunity.AvoidableCharge
	for n := range opportunity.MaxAvoidable {
		charge := gatewayCharge(fmt.Sprintf("%s.nat%03d", strings.Repeat("a", 249), n), "s3")
		charge.Runs, charge.UnitPrice, charge.Unit = true, "99999999999999999999999999.999999999999", strings.Repeat("u", 128)
		charge.Add.Settings = slices.Repeat([]opportunity.AddedSetting{{Path: strings.Repeat("p", 64), To: strings.Repeat("v", 64)}}, 4)
		charges = append(charges, charge)
	}
	input := withCharges(t, goldenStates(t)["infrastructure"], "", nil, charges...)
	if found := input.AvoidableCharges; len(found.Entries) != 20 || found.EntriesOmitted != opportunity.MaxAvoidable-20 {
		t.Errorf("%d entries, %d omitted", len(found.Entries), found.EntriesOmitted)
	}
	for _, problem := range goldenProblems(input, renderState(t, input)) {
		t.Error(problem)
	}
}
