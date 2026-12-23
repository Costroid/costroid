package opportunity

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func answer(matches string) []byte {
	return []byte(`{"read_at":"2026-12-21T09:30:00Z","matches":[` + matches + `]}`)
}

const ledgerMatch = `{"opportunity_id":"opp-1","name":"RDS Extended Support","pattern":"AWS RDS Extended Support","finding_month":"2026-11","resource_ids":["` + arn + `"]}`

func TestTheAnswerIsHeldToTheContract(t *testing.T) {
	query := Notes{noted()}.Query()
	list, err := ParseList(answer(ledgerMatch), query)
	want := List{ReadAt: "2026-12-21T09:30:00Z", Matches: []Match{{
		OpportunityID: "opp-1", Name: "RDS Extended Support", Pattern: rds, FindingMonth: "2026-11", ResourceIDs: []string{arn},
	}}}
	if err != nil || !reflect.DeepEqual(list, want) {
		t.Fatalf("%+v, %v", list, err)
	}
	if list, err := ParseList(answer(""), query); err != nil || len(list.Matches) != 0 {
		t.Errorf("no match: %+v, %v", list, err)
	}
	change := func(from, to string) string { return strings.Replace(string(answer(ledgerMatch)), from, to, 1) }
	for name, text := range map[string]string{
		"empty":                     "",
		"a page":                    "<!doctype html>",
		"null matches":              `{"read_at":"2026-12-21T09:30:00Z","matches":null}`,
		"no matches":                `{"read_at":"2026-12-21T09:30:00Z"}`,
		"no instant":                change("2026-12-21T09:30:00Z", ""),
		"two answers":               string(answer(ledgerMatch)) + string(answer("")),
		"an amount beside the list": change(`{"read_at"`, `{"billed_cost":"12.00","read_at"`),
		"an amount in a match":      change(`"finding_month"`, `"estimated_monthly_saving":"12.00","finding_month"`),
		"an id of another form":     change("opp-1", "opp 1"),
		"no name":                   change("RDS Extended Support", ""),
		"a long name":               change("RDS Extended Support", strings.Repeat("n", maxName+1)),
		"a long pattern":            change(rds, strings.Repeat("p", maxPattern+1)),
		"no month":                  change("2026-11", "2026-13"),
		"no resource":               change(`"`+arn+`"`, ""),
		"a resource not asked":      change(arn, other),
	} {
		if _, err := ParseList([]byte(text), query); err == nil {
			t.Errorf("%s: read", name)
		}
	}
}

// TestAQueryNamesEachIDOnce folds the letters A to Z alone, as the platform
// does when it compares.
func TestAQueryNamesEachIDOnce(t *testing.T) {
	note := noted()
	for _, id := range []string{strings.ToUpper(arn), other, arn + "\u0130", arn + "i\u0307"} {
		note.Changed = append(note.Changed, Changed{Address: "x", BillID: id})
	}
	if got, want := (Notes{note}).Query().ResourceIDs, []string{arn, other, arn + "\u0130", arn + "i\u0307"}; !slices.Equal(got, want) {
		t.Errorf("asked %q, want %q", got, want)
	}
}

func TestReadStatesWhatTheChangeDoes(t *testing.T) {
	list, err := ParseList(answer(ledgerMatch), Notes{noted()}.Query())
	if err != nil {
		t.Fatal(err)
	}
	offer := Entry{
		Address: "aws_db_instance.ledger", OpportunityID: "opp-1", Name: "RDS Extended Support", Pattern: rds, State: Offer,
		Setting: "engine_version", Value: "15", ValueUntil: "2028-03-01T00:00:00Z", PricesFrom: "2026-12-15",
		Change: &Change{
			Currency: "USD", ChargePeriodStart: "2026-12-01T00:00:00Z", ChargePeriodEnd: "2027-01-01T00:00:00Z",
			CostBasis: "estimate", ListCostDecrease: "297.6", Quality: Complete, PriceBundle: bundle,
		},
	}
	named := Entry{Address: offer.Address, OpportunityID: offer.OpportunityID, Name: offer.Name, Pattern: rds, State: Named}
	acts, unpriced := named, offer
	acts.State = Acts
	unpriced.Change, unpriced.ChangeReason, unpriced.PricesFrom = nil, "not_lower", ""
	for _, c := range []struct {
		name      string
		wastes    []Waste
		want      []Entry
		disagrees int
	}{
		{"kept", noted().Changed[0].Wastes, []Entry{offer}, 0},
		{"kept with no figure", []Waste{{Pattern: rds, Change: Kept, Setting: "engine_version", Value: "15", ValueUntil: "2028-03-01T00:00:00Z", Reason: "not_lower"}}, []Entry{unpriced}, 0},
		{"kept with no setting", []Waste{{Pattern: rds, Change: Kept}}, []Entry{named}, 0},
		{"ended", []Waste{{Pattern: rds, Change: Ended}}, []Entry{acts}, 0},
		{"absent", []Waste{{Pattern: rds, Change: Absent}}, []Entry{}, 1},
		{"another waste", []Waste{{Pattern: "Idle address", Change: Ended}}, []Entry{named}, 0},
		{"no waste known", nil, []Entry{named}, 0},
	} {
		note := noted()
		note.Changed[0].Wastes = c.wastes
		got := Notes{note}.Read(list)
		if !reflect.DeepEqual(got.Entries, c.want) || *got.PlanDisagrees != c.disagrees || *got.EntriesOmitted != 0 ||
			got.ReadAt != list.ReadAt || got.NotRead != "" || got.Resources != note.Resources {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}

// TestAnIDThatNamesNothingProposesNothing: the platform answers no match for
// it, or a match of another resource the plan changes. The change keeps the
// cost, so a setting would be offered for the id if anything named it.
func TestAnIDThatNamesNothingProposesNothing(t *testing.T) {
	note := noted()
	if note.Changed[0].Wastes[0].Setting == "" {
		t.Fatal("the note has no setting to offer")
	}
	for name, matches := range map[string][]Match{
		"no match":         {},
		"another resource": {{OpportunityID: "opp-1", Name: "RDS Extended Support", Pattern: rds, ResourceIDs: []string{other}}},
		"the start of it":  {{OpportunityID: "opp-1", Name: "RDS Extended Support", Pattern: rds, ResourceIDs: []string{arn + "-replica"}}},
	} {
		got := Notes{note}.Read(List{ReadAt: "2026-12-21T09:30:00Z", Matches: matches})
		if len(got.Entries) != 0 || *got.PlanDisagrees != 0 || got.NotRead != "" || got.Resources.Asked != note.Resources.Asked {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// TestAResourceBilledUnderSeveralIDsIsReadOnce: the bill names each node of a
// cache group, and an opportunity can name any of them.
func TestAResourceBilledUnderSeveralIDsIsReadOnce(t *testing.T) {
	note := noted()
	note.Changed = []Changed{{Address: "a", BillID: arn, MoreBillIDs: []string{other, arn + "-3"}, Wastes: []Waste{{Pattern: rds, Change: Ended}}}}
	text, err := note.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if note, err = ParseNote([]byte(text)); err != nil {
		t.Fatal(err)
	}
	if got, want := (Notes{note}).Query().ResourceIDs, []string{arn, other, arn + "-3"}; !slices.Equal(got, want) {
		t.Errorf("asked %q, want %q", got, want)
	}
	for _, named := range [][]string{{other}, {arn, other, strings.ToUpper(arn + "-3")}} {
		got := Notes{note}.Read(List{ReadAt: "2026-12-21T09:30:00Z", Matches: []Match{{OpportunityID: "opp-1", Name: "One", Pattern: rds, ResourceIDs: named}}})
		if len(got.Entries) != 1 || got.Entries[0].State != Acts || got.Entries[0].Address != "a" || got.Resources.Asked != 1 {
			t.Errorf("%q: %+v", named, got)
		}
	}
}

// TestReadSortsJoinsAndBoundsTheEntries: two addresses can hold one id, two
// opportunities can name one resource, and the ids are compared folded.
func TestReadSortsJoinsAndBoundsTheEntries(t *testing.T) {
	note := noted()
	note.Changed = []Changed{{Address: "b", BillID: strings.ToUpper(arn)}, {Address: "a", BillID: arn}, {Address: "c", BillID: other}}
	list := List{ReadAt: "2026-12-21T09:30:00Z", Matches: []Match{
		{OpportunityID: "opp-2", Name: "Two", Pattern: rds, ResourceIDs: []string{arn}},
		{OpportunityID: "opp-1", Name: "One `x` @you", Pattern: "P<b>", ResourceIDs: []string{arn}},
	}}
	var got []string
	for _, entry := range (Notes{note}).Read(list).Entries {
		got = append(got, entry.Address+" "+entry.OpportunityID+" "+entry.Name+" "+entry.Pattern)
	}
	if want := []string{"a opp-1 One ?x? ?you P?b?", "a opp-2 Two " + rds, "b opp-1 One ?x? ?you P?b?", "b opp-2 Two " + rds}; !slices.Equal(got, want) {
		t.Errorf("read %q, want %q", got, want)
	}

	note.Changed = nil
	for n := range maxEntries + 3 {
		note.Changed = append(note.Changed, Changed{Address: fmt.Sprintf("r%02d", n), BillID: arn})
	}
	list.Matches = list.Matches[:1]
	found := Notes{note}.Read(list)
	if len(found.Entries) != maxEntries || *found.EntriesOmitted != 3 || found.Entries[0].Address != "r00" {
		t.Errorf("%d entries from %s, %d left out", len(found.Entries), found.Entries[0].Address, *found.EntriesOmitted)
	}
}

func TestWithoutAmountsKeepsTheObjectItCopies(t *testing.T) {
	list, err := ParseList(answer(ledgerMatch), Notes{noted()}.Query())
	if err != nil {
		t.Fatal(err)
	}
	found := Notes{noted()}.Read(list)
	copied := found.WithoutAmounts()
	if copied.Entries[0].Change.ListCostDecrease != "" || found.Entries[0].Change.ListCostDecrease != "297.6" {
		t.Errorf("copied %+v from %+v", copied.Entries[0].Change, found.Entries[0].Change)
	}
	if (*Found)(nil).WithoutAmounts() != nil {
		t.Error("nothing read became something")
	}
}
