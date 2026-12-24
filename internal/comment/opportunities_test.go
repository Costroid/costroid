package comment

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/opportunity"
)

// resultV019SchemaPath is result/v0.19 of Costroid/costroid-schemas, copied.
var resultV019SchemaPath = filepath.Join("testdata", "result-v0.19.schema.json")

// resultV019SchemaSHA256 is the SHA-256 of result/v0.19/result.schema.json in
// Costroid/costroid-schemas:
//
//	git show main:result/v0.19/result.schema.json | sha256sum
const resultV019SchemaSHA256 = "c076cc0729cd44d1294e02537932fc01a1859b73ef4679188fac9c72aeb27a43"

const (
	ordersDB  = "module.db.aws_db_instance.orders"
	billingDB = "module.db.aws_db_instance.billing"
	supported = "AWS RDS Extended Support"
	extended  = "3f6c2a8e-91d4-4b0f-a2e7-5c18d9b04e61"
	idle      = "b7d10c52-6e3a-4f98-8c41-0a92e5d73f16"
)

func billID(address string) string {
	return "arn:aws:rds:eu-central-1:111122223333:db:" + address[strings.LastIndex(address, ".")+1:]
}

// noteOf is a note of resources the plan changes, each with what the change
// does about Extended Support.
func noteOf(wastes map[string]opportunity.Waste) opportunity.Note {
	note := opportunity.Note{
		Plan: strings.Repeat("5e", 32), PriceBundle: "4f1c09d27ab3e865@sha256:" + strings.Repeat("c3a1f0e2", 8), Currency: "USD",
		Start: "2026-12-01T00:00:00Z", End: "2027-01-01T00:00:00Z", PricesFrom: "2026-12-15",
		Resources: opportunity.Resources{Asked: len(wastes), NoRule: 2, Unchanged: 11},
	}
	for _, address := range slices.Sorted(maps.Keys(wastes)) {
		waste := wastes[address]
		waste.Pattern = supported
		note.Changed = append(note.Changed, opportunity.Changed{Address: address, BillID: billID(address), Wastes: []opportunity.Waste{waste}})
	}
	return note
}

// answerOf is the platform's answer that the opportunity of a pattern names
// each address.
func answerOf(id, name, pattern string, addresses ...string) opportunity.Match {
	match := opportunity.Match{OpportunityID: id, Name: name, Pattern: pattern, FindingMonth: "2026-11"}
	for _, address := range addresses {
		match.ResourceIDs = append(match.ResourceIDs, billID(address))
	}
	return match
}

// opportunityStates are a report's states beside what Costroid Platform
// answered: each state of an entry, an offer with and without its figure, and
// each kind of report that read nothing.
func opportunityStates(t *testing.T, base Input) map[string]Input {
	t.Helper()
	offered := opportunity.Waste{Change: opportunity.Kept, Setting: "engine_version", Value: "15", ValueUntil: "2028-03-01T00:00:00Z", Less: "297.6", Quality: opportunity.Complete}
	assumed := offered
	assumed.Quality = opportunity.AssumedUsage
	unpriced := offered
	unpriced.Less, unpriced.Quality, unpriced.Reason = "", "", "unsupported"
	kept, ended := opportunity.Waste{Change: opportunity.Kept}, opportunity.Waste{Change: opportunity.Ended}
	name := supported + " (USD)"
	read := func(note opportunity.Note, matches ...opportunity.Match) Input {
		input := base
		input.Opportunities = opportunity.Notes{note}.Read(opportunity.List{ReadAt: "2026-12-21T20:40:11Z", Matches: matches})
		return input
	}
	both := map[string]opportunity.Waste{ordersDB: ended, billingDB: ended}
	states := map[string]Input{
		"opportunity-offer":               read(noteOf(map[string]opportunity.Waste{ordersDB: offered}), answerOf(extended, name, supported, ordersDB)),
		"opportunity-offer-assumed-usage": read(noteOf(map[string]opportunity.Waste{ordersDB: assumed}), answerOf(extended, name, supported, ordersDB)),
		"opportunity-offer-no-figure":     read(noteOf(map[string]opportunity.Waste{ordersDB: unpriced}), answerOf(extended, name, supported, ordersDB)),
		"opportunity-acts":                read(noteOf(both), answerOf(extended, name, supported, ordersDB, billingDB)),
		"opportunity-named":               read(noteOf(map[string]opportunity.Waste{ordersDB: kept, billingDB: offered}), answerOf(extended, name, supported, ordersDB), answerOf(idle, "Idle databases (USD)", "Idle databases", billingDB)),
		"opportunity-plan-disagrees":      read(noteOf(map[string]opportunity.Waste{ordersDB: {Change: opportunity.Absent}}), answerOf(extended, name, supported, ordersDB)),
	}
	graviton := noteOf(map[string]opportunity.Waste{ordersDB: ended})
	graviton.Changed[0].Wastes = nil
	graviton.Changed[0].NameSettings([]opportunity.Set{{Path: "instance_class", To: opportunity.SettingValue("db.m8g.large"), Changed: true}}, []string{billID(ordersDB)})
	var listed opportunity.Match
	if err := json.Unmarshal([]byte(`{"opportunity_id":"`+idle+`","name":"`+ordersDB+`","pattern":null,"finding_month":null,"named_on":"2026-12-20","resources":1,`+
		`"changes":[{"rule":"rds_to_graviton","settings":[{"path":"instance_class","to":"db.m8g.large"}]}],"resource_ids":["`+billID(ordersDB)+`"]}`), &listed); err != nil {
		t.Fatal(err)
	}
	states["opportunity-acts-listed"] = read(graviton, listed)
	states["opportunity-offer-withheld"] = withheld(states["opportunity-offer"])
	stated := states["opportunity-acts"]
	stated.StatedOpportunities = []string{extended}
	states["opportunity-acts-stated"] = stated
	unread := base
	unread.Opportunities = opportunity.NotReadFor(opportunity.NoToken, noteOf(both).Resources)
	states["opportunity-not-read"] = unread
	return states
}

func TestResultV019SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV019SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV019SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.19 is %s", got, resultV019SchemaSHA256)
	}
	var document struct {
		ID         string                     `json:"$id"`
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(document.ID, "/result/v0.19/result.schema.json") || !strings.Contains(string(document.Properties["schema"]), `"`+schemaV019+`"`) {
		t.Errorf("the copied schema is %s, naming %s; Block emits %q", document.ID, document.Properties["schema"], schemaV019)
	}
	if fromSchema, fromBlock := slices.Sorted(maps.Keys(document.Properties)), blockKeysBefore021(); !slices.Equal(fromSchema, fromBlock) {
		t.Errorf("Block's keys %v, the schema's %v", fromBlock, fromSchema)
	}
}

// TestAReportOfAPlanIsWrittenAsV019 writes the objects of each state, and of
// each beside a prompt-cache figure, a receipt, a demoted rule, a budget and
// an estimate: each is result/v0.19 and holds to its copied schema, each is
// read and written again byte for byte, and only a copy that shows amounts
// states what a setting would take off. Without the opportunities the same
// report writes the object it wrote before.
func TestAReportOfAPlanIsWrittenAsV019(t *testing.T) {
	schema := compileSchemaFile(t, resultV019SchemaPath)
	golden := goldenStates(t)
	for name, input := range golden {
		golden[name] = whole(input)
	}
	for _, base := range []string{"neutral-shown", "prompt-cache-cost-more", "receipt", "demoted-run-budget", "infrastructure-budget-over", "infrastructure", "infrastructure-without-agent-rows"} {
		for name, input := range opportunityStates(t, golden[base]) {
			figure := strings.HasPrefix(name, "opportunity-offer") && name != "opportunity-offer-no-figure"
			for copied, object := range copies(t, input) {
				if err := resultSchemaErrors(schema, object); err != nil {
					t.Errorf("%s, %s, %s breaks result/v0.19: %v\n%s", base, name, copied, err, object)
				}
				var block Block
				if err := json.Unmarshal([]byte(object), &block); err != nil {
					t.Fatal(err)
				}
				if shown := block.Amounts == amountsShown; strings.Contains(object, "list_cost_decrease") != (shown && figure) {
					t.Errorf("%s, %s, %s: amounts %s, with a figure %t", base, name, copied, block.Amounts, !shown)
				}
				if copied == "run before a check" {
					continue
				}
				if again, err := ParseResult(fenced(object)); err != nil {
					t.Errorf("%s, %s, %s is not read: %v", base, name, copied, err)
				} else if written, err := again.encode(); err != nil || written != object {
					t.Errorf("%s, %s, %s is not written again byte for byte: %v", base, name, copied, err)
				}
			}
			without := input
			without.Opportunities, without.StatedOpportunities = nil, nil
			before, err := Result(without)
			if err != nil {
				t.Fatal(err)
			}
			if want, err := Result(golden[base]); err != nil || before != want {
				t.Errorf("%s, %s: without opportunities the object is another: %v", base, name, err)
			}
			plain := golden[base]
			plain.Amounts = input.Amounts
			if input.Conclusion() != plain.Conclusion() || VerdictSentence(input) != VerdictSentence(plain) {
				t.Errorf("%s, %s: the opportunities change the check's conclusion or its title", base, name)
			}
		}
	}
	plain, err := Result(golden["neutral-shown"])
	if err != nil {
		t.Fatal(err)
	}
	var block Block
	if err := json.Unmarshal([]byte(plain), &block); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseResult(fenced(strings.Replace(plain, `"`+block.Schema+`"`, `"`+schemaV019+`"`, 1))); err == nil || !strings.Contains(err.Error(), "holds nothing only costroid.result/0.19 defines") {
		t.Errorf("a 0.19 object that holds no opportunities: %v", err)
	}
}

// TestTheCommentSaysWhatTheChangeDoesAboutAnOpportunity reads the paragraphs
// of each state.
func TestTheCommentSaysWhatTheChangeDoesAboutAnOpportunity(t *testing.T) {
	const sent = " Costroid Platform measures the saving after the merge, once [`costroid merged`](https://docs.costroid.com/export#the-opportunities-a-pull-request-names) has sent it."
	named := "`" + ordersDB + "` is named by the opportunity `AWS RDS Extended Support (USD)` on Costroid Platform"
	want := map[string][]string{
		"opportunity-offer":               {named + ", and this change leaves it in Extended Support. Setting `engine_version` to `15` would cost USD 297.60 a month less at list price (estimated for 2026-12, prices of 2026-12-15). Standard support for `15` ends on 2028-02-29."},
		"opportunity-offer-assumed-usage": {named + ", and this change leaves it in Extended Support. Setting `engine_version` to `15` would cost USD 297.60 a month less at list price (estimated with assumed usage for 2026-12, prices of 2026-12-15). Standard support for `15` ends on 2028-02-29."},
		"opportunity-offer-withheld":      {named + ", and this change leaves it in Extended Support. Setting `engine_version` to `15` would end that cost. Standard support for `15` ends on 2028-02-29."},
		"opportunity-offer-no-figure":     {named + ", and this change leaves it in Extended Support. Setting `engine_version` to `15` would end that cost. Costroid states no figure for it, because a part of the resource has no price. Standard support for `15` ends on 2028-02-29."},
		"opportunity-acts":                {"This change ends Extended Support on `" + billingDB + "` and `" + ordersDB + "`, which the opportunity `AWS RDS Extended Support (USD)` names." + sent},
		"opportunity-acts-listed":         {"This change makes the cheaper setting on `" + ordersDB + "` that the opportunity `" + ordersDB + "` names, from the list of 2026-12-20." + sent},
		"opportunity-acts-stated":         {"This change ends Extended Support on `" + billingDB + "` and `" + ordersDB + "`, which the opportunity `AWS RDS Extended Support (USD)` names. Costroid Platform measures the saving after the merge."},
		"opportunity-named":               {"`" + billingDB + "` is named by the opportunity `Idle databases (USD)` on Costroid Platform.", named + "."},
		"opportunity-plan-disagrees":      nil,
		"opportunity-not-read":            nil,
	}
	states := opportunityStates(t, goldenStates(t)["neutral-shown"])
	if len(states) != len(want) {
		t.Fatalf("%d states, and %d are told", len(states), len(want))
	}
	for name, input := range states {
		if got := input.opportunityParagraphs(input.Amounts == AmountsShown); !slices.Equal(got, want[name]) {
			t.Errorf("%s reads\n%s\nwant\n%s", name, strings.Join(got, "\n\n"), strings.Join(want[name], "\n\n"))
		}
		comment, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		for _, paragraph := range want[name] {
			if !strings.Contains(visiblePart(comment), "\n"+paragraph+"\n") {
				t.Errorf("%s: the comment does not say in the open\n%s", name, paragraph)
			}
		}
		if strings.Contains(comment, "arn:aws") {
			t.Errorf("%s: the comment states an id the bill writes", name)
		}
	}
}

// TestAGitLabNoteAsksForTheLineInTheMergeRequest says merge request there.
func TestAGitLabNoteAsksForTheLineInTheMergeRequest(t *testing.T) {
	input := opportunityStates(t, goldenStates(t)["neutral-shown"])["opportunity-acts"]
	input.AccountHost = AccountGitLab
	line := "add this line to the merge request's description:\n\n```\nCostroid-Opportunity: " + extended + "\n```"
	if got := input.opportunityParagraphs(true); len(got) != 1 || !strings.Contains(got[0], line) || input.acted() != "" {
		t.Errorf("a GitLab note reads %q", got)
	}
}

// TestTheCommentsLastLineNamesWhatTheChangeActsOn: costroid merged reads it
// there after the merge, for the head the report is on.
func TestTheCommentsLastLineNamesWhatTheChangeActsOn(t *testing.T) {
	for name, input := range opportunityStates(t, goldenStates(t)["neutral-shown"]) {
		var want []string
		if strings.HasPrefix(name, "opportunity-acts") {
			want = []string{extended}
		}
		if name == "opportunity-acts-listed" {
			want = []string{idle}
		}
		text, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		if got := opportunity.Reported(text, Marker, input.HeadSHA); !slices.Equal(got, want) || strings.Contains(text, "costroid:opportunities") != (want != nil) {
			t.Errorf("%s: the comment names %q, want %q", name, got, want)
		}
	}
}

// TestManyOpportunitiesStayInsideTheCommentsLimit renders 200 resources whose
// every text is at its longest, each named by an opportunity of its own.
func TestManyOpportunitiesStayInsideTheCommentsLimit(t *testing.T) {
	wastes, matches := map[string]opportunity.Waste{}, []opportunity.Match{}
	for n := range opportunity.MaxAsked {
		address := fmt.Sprintf("%s.db%03d", strings.Repeat("a", 250), n)
		wastes[address] = opportunity.Waste{Change: opportunity.Ended}
		matches = append(matches, answerOf(fmt.Sprintf("%064d", n), strings.Repeat("n", 256), supported, address))
	}
	input := goldenStates(t)["infrastructure"]
	input.Opportunities = opportunity.Notes{noteOf(wastes)}.Read(opportunity.List{ReadAt: "2026-12-21T20:40:11Z", Matches: matches})
	paragraphs := input.opportunityParagraphs(true)
	if len(paragraphs) != maxOpportunities+1 || !strings.Contains(paragraphs[maxOpportunities], ": 195 are not listed here.") {
		t.Errorf("%d paragraphs, the last %q", len(paragraphs), paragraphs[len(paragraphs)-1])
	}
	for _, problem := range goldenProblems(input, renderState(t, input)) {
		t.Error(problem)
	}
}

// TestAnOfferNamesTheFeeInItsProvidersWords reads the offers of fees whose
// value has a day it lasts until, and of one whose value has none.
func TestAnOfferNamesTheFeeInItsProvidersWords(t *testing.T) {
	for _, c := range []struct{ pattern, setting, value, until, want string }{
		{"AWS EKS Extended Support", "version", "1.36", "2027-08-02T00:00:00Z",
			"and this change leaves it in extended support. Setting `version` to `1.36` would end that cost. Standard support for `1.36` ends on 2027-08-01."},
		{"AWS OpenSearch Extended Support", "engine_version", "OpenSearch_2.19", "2028-11-07T00:00:00Z",
			"and this change leaves it in Extended Support. Setting `engine_version` to `OpenSearch_2.19` would end that cost. Standard support for `OpenSearch_2.19` ends on 2028-11-06."},
		{"Azure PostgreSQL Extended Support", "version", "16", "",
			"and this change leaves it in extended support. Setting `version` to `16` would end that cost."},
	} {
		got := offered(opportunity.Entry{
			Address: "a", Name: "An opportunity", Pattern: c.pattern, Setting: c.setting, Value: c.value, ValueUntil: c.until, Change: &opportunity.Change{},
		}, false)
		if !strings.HasSuffix(got, ", "+c.want) {
			t.Errorf("%s: %q, want it to end %q", c.pattern, got, c.want)
		}
	}
}

// TestEveryRemedysWasteHasWords holds the comment's words to the shipped
// mappings: a remedy of a waste the comment has no words for would be offered
// without its name.
func TestEveryRemedysWasteHasWords(t *testing.T) {
	pattern := regexp.MustCompile(`(?m)^    pattern: (.+)$`)
	found := map[string]bool{}
	err := fs.WalkDir(mappings.Files, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(mappings.Files, path)
		for _, match := range pattern.FindAllStringSubmatch(string(data), -1) {
			found[match[1]] = true
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := slices.Sorted(maps.Keys(found)), slices.Sorted(maps.Keys(wasteWords)); !slices.Equal(got, want) {
		t.Errorf("the mappings' remedies end %v, and the comment has words for %v", got, want)
	}
}
