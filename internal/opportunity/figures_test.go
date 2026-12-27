package opportunity

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
)

// TestEveryOfferIsCountedOnce reads two notes of three offers each. One rule is
// of another release, one address is turned off, and the notes left four offers
// out themselves.
func TestEveryOfferIsCountedOnce(t *testing.T) {
	rules := []CheaperRule{{Name: "one", Page: "page", Read: "2026-11-01", Check: map[string]string{"b": "", "a": ""}}}
	offers := func(prefix string) *CheaperNote {
		offer := func(name, rule, less string) CheaperOffer {
			return CheaperOffer{Address: prefix + name, Construct: "Stack/" + name, Instances: 3, Rule: rule, Runs: true, Less: less, Quality: Defaulted, Until: "2027-01-01T00:00:00Z",
				Settings: []CheaperSetting{{Path: "instance_type", From: []byte(`"m5.large"`), To: []byte(`"m6g.large"`)}}}
		}
		return &CheaperNote{Omitted: 2, Unknown: 5, Offers: []CheaperOffer{offer("kept", "one", "3.5"), offer("off", "one", "9"), offer("other", "another", "9")}}
	}
	notes := Notes{
		{Project: "a", Currency: "USD", Start: "2026-12-01T00:00:00Z", End: "2027-01-01T00:00:00Z", PriceBundle: "bundle", Cheaper: offers("a.")},
		{Project: "b", Currency: "USD", Start: "2026-12-01T00:00:00Z", End: "2027-01-01T00:00:00Z", PriceBundle: "bundle", Cheaper: offers("b.")},
	}
	leftOut := func(address string) bool { return address == "a.off" || address == "b.off" }
	found := notes.CheaperSettings(rules, leftOut)
	if found == nil || found.EntriesOmitted != 4 || found.NotOffered != (NotOffered{ConditionUnknown: 10, TurnedOff: 6}) || len(found.Entries) != 2 {
		t.Fatalf("found %+v", found)
	}
	until := "2027-01-01T00:00:00Z"
	want := CheaperEntry{
		Project: "a", Address: "a.kept", Construct: "Stack/kept", Instances: 3, Rule: "one", AlreadyRuns: true, Settings: notes[0].Cheaper.Offers[0].Settings,
		Page: "page", PageRead: "2026-11-01", Check: []string{"a", "b"}, Until: &until, Words: rules[0],
		Change: Change{Currency: "USD", ChargePeriodStart: "2026-12-01T00:00:00Z", ChargePeriodEnd: until, CostBasis: "estimate", ListCostDecrease: "3.5", Quality: Defaulted, PriceBundle: "bundle"},
	}
	if !reflect.DeepEqual(found.Entries[0], want) {
		t.Errorf("the entry is %+v, want %+v", found.Entries[0], want)
	}
	// With every offer turned off, those past the notes' bound are too.
	all := notes.CheaperSettings(rules, func(string) bool { return true })
	if all == nil || all.EntriesOmitted != 0 || all.NotOffered != (NotOffered{ConditionUnknown: 10, TurnedOff: 16}) || len(all.Entries) != 0 {
		t.Errorf("all turned off: %+v", all)
	}
	for name, note := range map[string]*CheaperNote{"one left out": {Omitted: 1}, "one unknown": {Unknown: 1}} {
		if found := (Notes{{Cheaper: note}}).CheaperSettings(rules, leftOut); found == nil {
			t.Errorf("%s says nothing", name)
		}
	}
	if found := (Notes{{Cheaper: &CheaperNote{}}}).CheaperSettings(rules, leftOut); found != nil {
		t.Errorf("a note of nothing says %+v", found)
	}
}

// TestAQuerysIDsAreSharedOutInOrder gives the first plan its two resources of
// three ids and leaves the second one id short, so what it names after that is
// counted and no more is.
func TestAQuerysIDsAreSharedOutInOrder(t *testing.T) {
	note := func(prefix string, resources, ids int) Note {
		var one Note
		for n := range resources {
			changed := Changed{Address: fmt.Sprintf("%s%d", prefix, n), BillID: fmt.Sprintf("%s%d-0", prefix, n)}
			for id := 1; id < ids; id++ {
				changed.MoreBillIDs = append(changed.MoreBillIDs, fmt.Sprintf("%s%d-%d", prefix, n, id))
			}
			one.Changed = append(one.Changed, changed)
		}
		one.Resources = Resources{Asked: resources, PastBound: 7}
		return one
	}
	// The first note takes all but five of the ids, so two resources of two ids
	// fit and the third does not. The last note has nothing left.
	notes := Notes{note("a", MaxAsked-5, 1), note("b", 4, 2), note("c", 1, 1)}
	asked := notes.Asked()
	for i, want := range []Resources{{Asked: MaxAsked - 5, PastBound: 7}, {Asked: 2, PastBound: 9}, {Asked: 0, PastBound: 8}} {
		if asked[i].Resources != want || len(asked[i].Changed) != want.Asked {
			t.Errorf("note %d asks %+v and names %d, want %+v", i, asked[i].Resources, len(asked[i].Changed), want)
		}
	}
	if all, want := asked.Resources(), (Resources{Asked: MaxAsked - 3, PastBound: 24}); all != want {
		t.Errorf("together they ask %+v, want %+v", all, want)
	}
	if ids := asked.Query().ResourceIDs; len(ids) != MaxAsked-1 || slices.Contains(ids, "b2-0") {
		t.Errorf("the query names %d ids", len(ids))
	}
}
