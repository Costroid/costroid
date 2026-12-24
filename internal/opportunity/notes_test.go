package opportunity

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// ofPlan is the note of another plan, with a bundle of its own.
func ofPlan(n int) Note {
	note := noted()
	note.Plan = fmt.Sprintf("%064x", n)
	note.PriceBundle = fmt.Sprintf("%016x@sha256:%064x", n, n)
	return note
}

func TestNotesStandOneToALineAndOneToAPlan(t *testing.T) {
	first, second := ofPlan(1), ofPlan(2)
	text, err := Notes{first, second}.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(text, "\n") != 2 {
		t.Errorf("not a line for each: %q", text)
	}
	read, err := ParseNotes([]byte(text))
	if err != nil || !reflect.DeepEqual(read, Notes{first, second}) {
		t.Errorf("read %+v, %v", read, err)
	}
	again := first
	again.Resources.Unchanged = 9
	if got := read.With(again); !reflect.DeepEqual(got, Notes{second, again}) || !reflect.DeepEqual(read, Notes{first, second}) {
		t.Errorf("the plan's second note leaves %+v, and the notes it joins are %+v", got, read)
	}
	// Two workspaces of one project can have the same plan.
	staging := first
	staging.Project = "shop staging"
	if got := read.With(staging); !reflect.DeepEqual(got, Notes{first, second, staging}) || !got.Of(first.Plan, "shop staging") || got.Of(second.Plan, "shop staging") {
		t.Errorf("another project's note of the plan leaves %+v", got)
	}
	staging.Project = "a `name`"
	if _, err := (Notes{staging}).Encode(); err == nil {
		t.Error("a note that names a project no estimate writes was written")
	}
	for name, data := range map[string]string{
		"nothing": "", "an empty line": text + "\n", "a second that is no note": text + "{}\n",
		"a note too long": strings.Repeat(" ", MaxNoteBytes) + text, "too many": strings.Repeat(text, MaxNotesBytes/len(text)+1),
	} {
		if notes, err := ParseNotes([]byte(data)); err == nil || notes != nil {
			t.Errorf("%s: read %+v", name, notes)
		}
	}
	if _, err := (Notes{first, {}}).Encode(); err == nil {
		t.Error("a note that names no plan was written")
	}
}

// TestSeveralPlansAskOneQuery: one query takes MaxAsked ids, whichever plans
// name them, and the ones past it are counted.
func TestSeveralPlansAskOneQuery(t *testing.T) {
	var notes Notes
	for n := range 3 {
		note := ofPlan(n)
		note.Changed, note.Resources = nil, Resources{Asked: 90, NoBillID: 1, NoRule: 2, PastBound: 3, Unchanged: 4}
		for i := range 90 {
			note.Changed = append(note.Changed, Changed{Address: fmt.Sprintf("a%d", i), BillID: fmt.Sprintf("arn:%d:%d", n, i)})
		}
		notes = append(notes, note)
	}
	asked := notes.Asked()
	if got, want := asked.Resources(), (Resources{Asked: MaxAsked, NoBillID: 3, NoRule: 6, PastBound: 9 + 70, Unchanged: 12}); got != want {
		t.Errorf("counted %+v, want %+v", got, want)
	}
	if ids := asked.Query().ResourceIDs; len(ids) != MaxAsked || ids[0] != "arn:0:0" || ids[MaxAsked-1] != "arn:2:19" {
		t.Errorf("asks about %d ids: %q", len(ids), ids)
	}
	if len(notes[2].Changed) != 90 || notes[2].Resources.Asked != 90 {
		t.Error("the notes themselves changed")
	}
	if asked.Withheld() {
		t.Error("the notes read as withheld")
	}
	asked[1].Withheld = true
	if !asked.Withheld() {
		t.Error("a withheld note among others is not told")
	}
}

// TestAQueryTakesAllTheIDsOfAResourceOrNone: a resource of several ids that
// does not fit the query is past the bound with the ones after it.
func TestAQueryTakesAllTheIDsOfAResourceOrNone(t *testing.T) {
	first, second := ofPlan(1), ofPlan(2)
	first.Changed, first.Resources = nil, Resources{Asked: MaxAsked - 1}
	for i := range MaxAsked - 1 {
		first.Changed = append(first.Changed, Changed{Address: fmt.Sprintf("a%d", i), BillID: fmt.Sprintf("arn:%d", i)})
	}
	second.Changed = []Changed{{Address: "group", BillID: "node-1", MoreBillIDs: []string{"node-2"}}, {Address: "last", BillID: "last"}}
	second.Resources = Resources{Asked: 2}
	asked := Notes{first, second}.Asked()
	if got, want := asked.Resources(), (Resources{Asked: MaxAsked - 1, PastBound: 2}); got != want {
		t.Errorf("counted %+v, want %+v", got, want)
	}
	if ids := asked.Query().ResourceIDs; len(ids) != MaxAsked-1 {
		t.Errorf("asks about %d ids", len(ids))
	}
	first.Changed = append(first.Changed, second.Changed[0])
	first.Resources.Asked++
	if _, err := first.Encode(); err == nil {
		t.Error("a note of more ids than one query takes was written")
	}
}

// TestSeveralPlansKeepTheirOwnPrices joins what two plans offer. Each figure
// names the bundle it was made from.
func TestSeveralPlansKeepTheirOwnPrices(t *testing.T) {
	small, large, bare := ofPlan(1), ofPlan(2), ofPlan(3)
	large.Changed = []Changed{{Address: "aws_db_instance.a", BillID: other, Wastes: noted().Changed[0].Wastes}}
	small.Cheaper = &CheaperNote{Offers: []CheaperOffer{offeredDisk("aws_ebs_volume.small", "3")}, Omitted: 1, Unknown: 2}
	large.Cheaper = &CheaperNote{Offers: []CheaperOffer{offeredDisk("aws_ebs_volume.large", "20"), offeredDisk("aws_ebs_volume.off", "9")}, Omitted: 4, Unknown: 5}
	notes := Notes{small, large, bare}

	cheaper := notes.CheaperSettings([]CheaperRule{diskRule}, func(address string) bool { return strings.HasSuffix(address, "off") })
	var got []string
	for _, entry := range cheaper.Entries {
		got = append(got, entry.Address+" "+entry.Change.PriceBundle)
	}
	if want := []string{"aws_ebs_volume.large " + large.PriceBundle, "aws_ebs_volume.small " + small.PriceBundle}; !slices.Equal(got, want) {
		t.Errorf("offers %q, want %q", got, want)
	}
	if cheaper.EntriesOmitted != 5 || cheaper.NotOffered != (NotOffered{ConditionUnknown: 7, TurnedOff: 2}) {
		t.Errorf("counted %+v", cheaper)
	}

	list := List{ReadAt: "2026-12-21T09:30:00Z", Matches: []Match{{OpportunityID: "opp-1", Name: "One", Pattern: rds, ResourceIDs: []string{arn, other}}}}
	found := notes.Read(list)
	got = nil
	for _, entry := range found.Entries {
		got = append(got, entry.Address+" "+entry.Change.PriceBundle)
	}
	if want := []string{"aws_db_instance.a " + large.PriceBundle, "aws_db_instance.ledger " + small.PriceBundle, "aws_db_instance.ledger " + bare.PriceBundle}; !slices.Equal(got, want) {
		t.Errorf("read %q, want %q", got, want)
	}
	if found.Resources != (Resources{Asked: 3, NoRule: 6}) || *found.EntriesOmitted != 0 || *found.PlanDisagrees != 0 {
		t.Errorf("counted %+v", found)
	}
}
