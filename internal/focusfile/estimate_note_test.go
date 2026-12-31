package focusfile

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestANoteOfPartsLeftOutReadsInItsOneForm writes a note of parts left out
// and reads it back, and refuses each field out of its form: the agent's job
// writes the note, and the comment shows it.
func TestANoteOfPartsLeftOutReadsInItsOneForm(t *testing.T) {
	part := MissingPart{Resource: "module.edge.aws_lb.web", Part: "capacity units", Key: "capacity_unit_hours", Currency: "USD", UnitPrice: "0.0101", Unit: "LCU-Hours"}
	parts := []MissingPart{part, part, part, part, part, part}
	note := LeftOut("infrastructure", parts, 0)
	if len(note.Missing) != MaxMissing || note.More != 1 {
		t.Fatalf("the note names %d parts and %d more", len(note.Missing), note.More)
	}
	data, err := json.Marshal(note)
	if err != nil {
		t.Fatal(err)
	}
	read, err := ParseEstimateNote(data)
	if err != nil || read.Sentence() != "" || len(read.Missing) != MaxMissing {
		t.Fatalf("read %+v, %v", read, err)
	}
	data, err = json.Marshal(LeftOut("infrastructure", nil, 7))
	if err != nil {
		t.Fatal(err)
	}
	if read, err := ParseEstimateNote(data); err != nil || read.ByUse != 7 || len(read.Missing) != 0 {
		t.Errorf("a note of resources that cost by use alone reads %+v, %v", read, err)
	}
	for name, edit := range map[string]func(*MissingPart){
		"a backquote in the resource": func(p *MissingPart) { p.Resource = "aws_lb.web`" },
		"a part in capitals":          func(p *MissingPart) { p.Part = "Capacity Units" },
		"a part with markup":          func(p *MissingPart) { p.Part = "capacity_units_" },
		"a key with a space first":    func(p *MissingPart) { p.Key = " key" },
		"a unit with a bracket":       func(p *MissingPart) { p.Unit = "[Hours]" },
		"a lower-case currency":       func(p *MissingPart) { p.Currency = "usd" },
		"a price with an exponent":    func(p *MissingPart) { p.UnitPrice = "8e-3" },
		"a long resource":             func(p *MissingPart) { p.Resource = strings.Repeat("a", 257) },
	} {
		bad := part
		edit(&bad)
		data, err := json.Marshal(LeftOut("infrastructure", []MissingPart{bad}, 0))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ParseEstimateNote(data); err == nil {
			t.Errorf("%s: the note is read", name)
		}
	}
	for name, text := range map[string]string{
		"no parts":                         `{"estimate":"left_out","source":"infrastructure"}`,
		"a reason beside":                  `{"estimate":"left_out","reason":"no_file","source":"infrastructure","left_out":[` + string(must(json.Marshal(part))) + `]}`,
		"parts beside":                     `{"estimate":"not_available","reason":"no_file","source":"infrastructure","left_out":[` + string(must(json.Marshal(part))) + `]}`,
		"parts out of form in their place": `{"estimate":"not_available","reason":"no_file","source":"infrastructure","beside":{"by_use":-1}}`,
		"their place beside no reason":     `{"estimate":"left_out","source":"infrastructure","by_use":2,"beside":{"by_use":2}}`,
		"by use beside":                    `{"estimate":"not_available","reason":"no_file","source":"infrastructure","by_use":2}`,
		"a negative count":                 `{"estimate":"left_out","source":"infrastructure","by_use":-1}`,
		"a negative free":                  `{"estimate":"left_out","source":"infrastructure","by_use":1,"free":-1}`,
		"a part_of too large":              `{"estimate":"left_out","source":"infrastructure","part_of":1000001}`,
		"a count of no plan":               `{"estimate":"not_available","reason":"no_file","source":"infrastructure","free":2}`,
		"a count too large":                `{"estimate":"left_out","source":"infrastructure","by_use":1000001}`,
		"a reason off a list":              `{"estimate":"not_available","reason":"because","source":"infrastructure"}`,
	} {
		if _, err := ParseEstimateNote([]byte(text)); err == nil {
			t.Errorf("%s: the note is read", name)
		}
	}
}

// TestTheNoteSaysWhichResourcesHaveNoChargeOfTheirOwn writes each pair of
// counts, reads it back, and finds its one sentence.
func TestANoteWithNoFigureNamesTheKeysThatWouldGiveOne(t *testing.T) {
	part := MissingPart{Resource: "aws_lb.a", Part: "hours", Key: "availability_zones", Currency: "USD", UnitPrice: "0.015", Unit: "Hours"}
	for _, parts := range [][]MissingPart{nil, {part}, slices.Repeat([]MissingPart{part}, MaxMissing+3)} {
		note := NotAvailableFor(DefaultSource, ReasonNothingPriced).WithMissing(parts)
		data, err := json.Marshal(note)
		if err != nil {
			t.Fatal(err)
		}
		read, err := ParseEstimateNote(data)
		if err != nil || read.Reason != ReasonNothingPriced || len(read.Missing)+read.More != len(parts) || len(read.Missing) > MaxMissing {
			t.Errorf("%d parts read back as %+v, %v", len(parts), read, err)
		}
	}
}

func TestTheNoteSaysWhichResourcesHaveNoChargeOfTheirOwn(t *testing.T) {
	for _, c := range []struct {
		free, partOf int
		want         string
	}{
		{0, 0, ""},
		{1, 0, "1 resource is known and has no charge of its own: it is free."},
		{0, 1, "1 resource is known and has no charge of its own: it is billed as part of another resource."},
		{3, 0, "3 resources are known and have no charge of their own: they are free."},
		{0, 2, "2 resources are known and have no charge of their own: they are billed as part of another resource."},
		{1, 1, "2 resources are known and have no charge of their own: 1 is free, and 1 is billed as part of another resource."},
		{12, 2, "14 resources are known and have no charge of their own: 12 are free, and 2 are billed as part of another resource."},
	} {
		for _, note := range []EstimateNote{LeftOut("infrastructure", nil, 1), LeftOut("infrastructure", nil, 0), NotAvailableFor("infrastructure", ReasonNothingPriced)} {
			if note.Estimate == partsLeftOut && note.ByUse+c.free+c.partOf == 0 {
				continue
			}
			read, err := ParseEstimateNote(must(json.Marshal(note.WithoutCharge(c.free, c.partOf))))
			if err != nil || read.NoCharge() != c.want {
				t.Errorf("%d free and %d of another read %q, %v, want %q", c.free, c.partOf, read.NoCharge(), err, c.want)
			}
		}
	}
}

// TestTheNoteCountsTheQuantitiesOfABill writes each count, reads it back and
// finds its sentence, and joins the notes of two estimates by month.
func TestTheNoteCountsTheQuantitiesOfABill(t *testing.T) {
	for want, counts := range map[string][]BillQuantities{
		"1 quantity comes from your bill of November 2026.":                                                                        {{"2026-11", 1, 0}},
		"9 quantities come from your bill of November 2026 and 1 from similar resources.":                                          {{"2026-11", 9, 1}},
		"1 quantity comes from your bill of November 2026 and 2 from similar resources.":                                           {{"2026-11", 1, 2}},
		"2 quantities come from similar resources on your bill of November 2026.":                                                  {{"2026-11", 0, 1}, {"2026-11", 0, 1}},
		"1 quantity comes from similar resources on your bill of October 2026. 3 quantities come from your bill of November 2026.": {{"2026-11", 3, 0}, {"2026-10", 0, 1}, {"2026-09", 0, 0}},
	} {
		note := LeftOut("infrastructure", nil, 0).WithBill(counts)
		read, err := ParseEstimateNote(must(json.Marshal(note)))
		if err != nil || read.Billed() != want {
			t.Errorf("%v reads %q, %v, want %q", counts, read.Billed(), err, want)
		}
	}
	for want, counts := range map[string][]BillQuantities{
		"1 quantity comes from your bill of November 2026 and 2 from similar resources.":                                   {{"2026-11", 1, 2}},
		"13 quantities come from your bills of 3 months from December 2025 to November 2026 and 1 from similar resources.": {{"2026-11", 9, 1}, {"2025-12", 1, 0}, {"2026-10", 3, 0}},
		"1 quantity comes from your bills of 2 months from October 2026 to November 2026 and 1 from similar resources.":    {{"2026-11", 1, 0}, {"2026-10", 0, 1}},
		"2 quantities come from similar resources on your bills of 2 months from October 2026 to November 2026.":           {{"2026-11", 0, 1}, {"2026-10", 0, 1}},
	} {
		note := LeftOut("infrastructure", nil, 0).WithBill(counts)
		if note.BillsTogether = true; note.Billed() != want {
			t.Errorf("%v together read %q, want %q", counts, note.Billed(), want)
		}
	}
	a, b := LeftOut("edge", nil, 0).WithBill([]BillQuantities{{"2026-11", 9, 0}}), LeftOut("network", nil, 0).WithBill([]BillQuantities{{"2026-11", 1, 2}})
	if both := a.With(b); both.Billed() != "10 quantities come from your bill of November 2026 and 2 from similar resources." || a.FromBill[0].Own != 9 {
		t.Errorf("two estimates have %q", both.Billed())
	}
	if both := a.With(NotAvailableFor("network", ReasonPlanFailed)); both.Billed() != a.Billed() {
		t.Errorf("beside a failed plan it is %q", both.Billed())
	}
	for _, counts := range []string{`{"month":"2026-13","own":1,"similar":0}`, `{"month":"2026-11","own":0,"similar":0}`, `{"month":"2026-11","own":-1,"similar":2}`, `{"month":"2026-11","own":1000001,"similar":0}`, `{"month":"[x](y)","own":1,"similar":0}`} {
		if _, err := ParseEstimateNote([]byte(`{"estimate":"left_out","source":"infrastructure","from_bill":[` + counts + `]}`)); err == nil {
			t.Errorf("%s is read", counts)
		}
	}
	if _, err := ParseEstimateNote([]byte(`{"estimate":"not_available","reason":"no_file","source":"infrastructure","from_bill":[{"month":"2026-11","own":1,"similar":0}]}`)); err == nil {
		t.Error("quantities beside no estimate are read")
	}
}

func must(data []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return data
}

// TestANoteNamesThePartsOfTheChangeWithNoPrice writes a note of more parts
// than it names, at the longest each may be, and reads it back within the
// bound a reader takes. It refuses a part out of its form, and one beside an
// estimate that is not available.
func TestANoteNamesThePartsOfTheChangeWithNoPrice(t *testing.T) {
	long := UnpricedPart{Resource: strings.Repeat("ş", maxMissingResource), Part: strings.Repeat("a", maxMissingName)}
	missing := MissingPart{Resource: long.Resource, Part: long.Part, Key: strings.Repeat("k", 64), Currency: "USD", UnitPrice: "0.0101", Unit: "LCU-Hours"}
	note := LeftOut("infrastructure", []MissingPart{missing, missing, missing, missing, missing}, 0).
		WithUnpriced([]UnpricedPart{{Resource: "azurerm_frontdoor.edge"}, long, long, long, long, long, long})
	if len(note.UnpricedChanges) != MaxUnpriced || note.UnpricedChangesMore != 2 {
		t.Fatalf("the note names %d parts and counts %d more", len(note.UnpricedChanges), note.UnpricedChangesMore)
	}
	data, err := json.Marshal(note)
	if err != nil || len(data) > MaxEstimateNoteBytes {
		t.Fatalf("%d bytes, past the bound of %d: %v", len(data), MaxEstimateNoteBytes, err)
	}
	read, err := ParseEstimateNote(data)
	if err != nil || len(read.UnpricedChanges) != MaxUnpriced || read.UnpricedChanges[0].Part != "" || read.UnpricedChanges[1] != long || read.UnpricedChangesMore != 2 {
		t.Errorf("read %+v, %v", read, err)
	}
	alone, err := json.Marshal(LeftOut("infrastructure", nil, 0).WithUnpriced([]UnpricedPart{{Resource: "azurerm_frontdoor.edge"}}))
	if err != nil {
		t.Fatal(err)
	}
	if read, err := ParseEstimateNote(alone); err != nil || len(read.UnpricedChanges) != 1 {
		t.Errorf("a note of one part of the change: %+v, %v", read, err)
	}
	for name, text := range map[string]string{
		"no resource":                `{"estimate":"left_out","source":"infrastructure","unpriced_changes":[{"part":"compute"}]}`,
		"a backquote":                "{\"estimate\":\"left_out\",\"source\":\"infrastructure\",\"unpriced_changes\":[{\"resource\":\"a.b`\"}]}",
		"a line break":               `{"estimate":"left_out","source":"infrastructure","unpriced_changes":[{"resource":"a.b\nc"}]}`,
		"a part with markup":         `{"estimate":"left_out","source":"infrastructure","unpriced_changes":[{"resource":"a.b","part":"*compute*"}]}`,
		"a negative count":           `{"estimate":"left_out","source":"infrastructure","by_use":1,"unpriced_changes_more":-1}`,
		"beside no estimate":         `{"estimate":"not_available","reason":"no_file","source":"infrastructure","unpriced_changes":[{"resource":"a.b"}]}`,
		"a count beside no estimate": `{"estimate":"not_available","reason":"no_file","source":"infrastructure","unpriced_changes_more":1}`,
	} {
		if _, err := ParseEstimateNote([]byte(text)); err == nil {
			t.Errorf("%s: the note is read", name)
		}
	}
}

// TestANoteNamesTheProjectsWithNoEstimate joins notes that name a project, or
// none. A release before the names reads the note as it read it without them.
func TestANoteNamesTheProjectsWithNoEstimate(t *testing.T) {
	failed := func(project, reason string) EstimateNote {
		return NotAvailableFor("infrastructure", reason).OfProject(project)
	}
	many := failed("a", ReasonPlanFailed)
	for _, name := range []string{"b", "c", "d", "e", "f", "g"} {
		many = many.With(failed(name, ReasonPlanFailed))
	}
	left := LeftOut("infrastructure", nil, 2)
	for name, c := range map[string]struct {
		note EstimateNote
		want string
	}{
		"one":                          {failed("net", ReasonPlanFailed), "net:plan_failed"},
		"two":                          {failed("net", ReasonPlanFailed).With(failed("shop", ReasonShowFailed)), "net:plan_failed shop:show_failed"},
		"one twice":                    {failed("net", ReasonPlanFailed).With(failed("net", ReasonShowFailed)), "net:show_failed"},
		"one with no name":             {failed("net", ReasonPlanFailed).With(failed("", ReasonPlanFailed)), ""},
		"one beside parts left out":    {failed("net", ReasonPlanFailed).With(left), "net:plan_failed"},
		"parts left out before it":     {left.With(failed("net", ReasonPlanFailed)), "net:plan_failed"},
		"one that says less is priced": {failed("net", ReasonNothingPriced).With(failed("shop", ReasonPlanFailed)), "shop:plan_failed"},
		"no fault":                     {failed("net", ReasonUnchanged), ""},
		"seven":                        {many, "a:plan_failed b:plan_failed c:plan_failed d:plan_failed e:plan_failed f:plan_failed g:plan_failed"},
	} {
		data, err := json.Marshal(c.note)
		if err != nil {
			t.Fatal(err)
		}
		read, err := ParseEstimateNote(data)
		if err != nil {
			t.Errorf("%s: %s: %v", name, data, err)
		}
		var got []string
		for _, project := range read.Projects {
			got = append(got, project.Project+":"+project.Reason)
		}
		if read.ProjectsMore > 0 {
			got = append(got, fmt.Sprintf("+%d", read.ProjectsMore))
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: the note names %q, want %q", name, got, c.want)
		}
	}
	for name, text := range map[string]string{
		"markup in a name":       `[{"project":"<b>","reason":"plan_failed"}]`,
		"no name":                `[{"reason":"plan_failed"}]`,
		"words for a reason":     `[{"project":"net","reason":"it broke"}]`,
		"a reason of no fault":   `[{"project":"net","reason":"no_project"}]`,
		"more than a note names": "[" + strings.TrimSuffix(strings.Repeat(`{"project":"net","reason":"plan_failed"},`, MaxMissingProjects+1), ",") + "]",
		"a count alone":          `[],"projects_more":2`,
	} {
		if _, err := ParseEstimateNote([]byte(`{"estimate":"not_available","reason":"plan_failed","source":"infrastructure","projects":` + text + `}`)); err == nil {
			t.Errorf("%s: the note is read", name)
		}
	}
	if _, err := ParseEstimateNote([]byte(`{"estimate":"left_out","source":"infrastructure","by_use":1,"projects":[{"project":"net","reason":"plan_failed"}]}`)); err == nil {
		t.Error("a note of parts left out names a project with no estimate")
	}
}

// TestANoteNamesFirstWhatHadAPrice writes the parts of a plan that have no
// price. Those that had one before the change are named first and whole resources
// next, in one note and in two joined, and all of them are counted past the ones
// it names. A note
// that counts more of them than parts is refused.
func TestANoteNamesFirstWhatHadAPrice(t *testing.T) {
	part := func(resource string, had bool) NoPricePart {
		return NoPricePart{UnpricedPart: UnpricedPart{Resource: resource, Part: "compute"}, HadPrice: had}
	}
	never := LeftOut("infrastructure", nil, 0).WithNoPrice([]NoPricePart{part("a.one", false), part("a.two", false), part("a.three", false), part("a.four", true)})
	lost := LeftOut("infrastructure", nil, 0).WithNoPrice([]NoPricePart{part("b.one", true), part("b.two", false), part("b.three", true)})
	whole := LeftOut("infrastructure", nil, 0).WithNoPrice([]NoPricePart{part("c.one", false), {UnpricedPart: UnpricedPart{Resource: "c.two"}}})
	named := func(note EstimateNote) string {
		var names []string
		for _, of := range note.NoPrice {
			names = append(names, of.Resource)
		}
		return fmt.Sprintf("%s, %d more, %d had a price, %d whole", strings.Join(names, " "), note.NoPriceMore, note.HadPrice, note.NoPriceWhole)
	}
	for name, c := range map[string]struct {
		note EstimateNote
		want string
	}{
		"one note":                {never, "a.four a.one a.two a.three, 0 more, 1 had a price, 0 whole"},
		"two notes":               {never.With(lost), "a.four b.one b.three a.one a.two, 2 more, 3 had a price, 0 whole"},
		"whole resources":         {never.With(whole), "a.four c.two a.one a.two a.three, 1 more, 1 had a price, 1 whole"},
		"beside a missing one":    {never.With(NotAvailableFor("network", ReasonPlanFailed)), "a.four a.one a.two a.three, 0 more, 1 had a price, 0 whole"},
		"more had one than named": {lost.With(lost).With(lost), "b.one b.three b.one b.three b.one, 4 more, 6 had a price, 0 whole"},
		"none is without a price": {LeftOut("infrastructure", nil, 1).WithNoPrice(nil), ", 0 more, 0 had a price, 0 whole"},
	} {
		read, err := ParseEstimateNote(must(json.Marshal(c.note)))
		if got := named(read); err != nil || got != c.want {
			t.Errorf("%s: read %s, %v, want %s", name, got, err, c.want)
		}
	}
	long := NoPricePart{UnpricedPart{Resource: strings.Repeat("ş", maxMissingResource), Part: strings.Repeat("a", maxMissingName)}, true, strings.Repeat("k", maxMissingName)}
	if data := must(json.Marshal(LeftOut("infrastructure", nil, 0).WithUnpriced(slices.Repeat([]UnpricedPart{long.UnpricedPart}, 9)).WithNoPrice(slices.Repeat([]NoPricePart{long}, 9)))); len(data) > MaxEstimateNoteBytes {
		t.Errorf("a note of the longest names has %d bytes, past the bound of %d", len(data), MaxEstimateNoteBytes)
	}
	for name, text := range map[string]string{
		"no resource":                 `"no_price":[{"part":"compute"}]`,
		"more had one than there are": `"no_price":[{"resource":"a.b"}],"had_price":2`,
		"more whole than there are":   `"no_price":[{"resource":"a.b"}],"no_price_whole":2`,
		"a count below zero":          `"no_price":[{"resource":"a.b"}],"no_price_more":-1`,
	} {
		if _, err := ParseEstimateNote([]byte(`{"estimate":"left_out","source":"infrastructure",` + text + `}`)); err == nil {
			t.Errorf("%s: the note is read", name)
		}
	}
}

// TestTheNoteOfTwoEstimatesForgetsNeither joins the notes of two estimates in
// one rows file in both orders. A missing estimate stays missing, whatever
// the other says, and each joined note reads back in its one form.
func TestTheNoteOfTwoEstimatesForgetsNeither(t *testing.T) {
	part := MissingPart{Resource: "aws_lb.web", Part: "hours", Key: "availability_zones", Currency: "USD", UnitPrice: "0.0123", Unit: "Hours"}
	unpriced := UnpricedPart{Resource: "aws_lb.web", Part: "hours"}
	failed, unchanged := NotAvailableFor("network", ReasonPlanFailed), NotAvailableFor("edge", ReasonUnchanged)
	free := NotAvailableFor("roles", ReasonNothingPriced).WithoutCharge(3, 1)
	left := LeftOut("edge", []MissingPart{part, part, part}, 2).WithoutCharge(4, 0).WithUnpriced([]UnpricedPart{unpriced, unpriced, unpriced})
	for name, c := range map[string]struct {
		a, b           EstimateNote
		reason, source string
	}{
		"a failed plan and parts left out":  {failed, left, ReasonPlanFailed, "network"},
		"a failed plan and no change":       {failed, unchanged, ReasonPlanFailed, "network"},
		"a failed plan and nothing priced":  {failed, free, ReasonPlanFailed, "network"},
		"nothing priced and no change":      {free, unchanged, ReasonNothingPriced, "roles"},
		"nothing priced and parts left out": {free, left, ReasonNothingPriced, "roles"},
		"no change and parts left out":      {unchanged, left, ReasonUnchanged, "edge"},
	} {
		for order, both := range map[string]EstimateNote{"": c.a.With(c.b), ", turned round": c.b.With(c.a)} {
			data, err := json.Marshal(both)
			if err != nil {
				t.Fatal(err)
			}
			read, err := ParseEstimateNote(data)
			if err != nil || read.Reason != c.reason || read.Source != c.source {
				t.Errorf("%s%s: the note is %s, %v", name, order, data, err)
			}
			if want := c.a.partsWith(c.b.NoteParts); !reflect.DeepEqual(read.NoteParts, want) {
				t.Errorf("%s%s: what stands beside reads %+v, want %+v", name, order, read.NoteParts, want)
			}
			// An earlier release refuses a note of no estimate that holds parts
			// where it reads them, and would then not say that one is missing.
			var earlier map[string]json.RawMessage
			if err := json.Unmarshal(data, &earlier); err != nil || earlier["left_out"] != nil || earlier["by_use"] != nil || earlier["unpriced_changes"] != nil {
				t.Errorf("%s%s: an earlier release refuses %s, %v", name, order, data, err)
			}
		}
	}
	if both := free.With(left); both.Free != 7 || both.PartOf != 1 {
		t.Errorf("the resources with no charge are %d and %d", both.Free, both.PartOf)
	}
	left.Plan = PlanWhatIf
	if got := failed.With(left.With(failed)).Plan; got != PlanWhatIf {
		t.Errorf("beside failed plans the kind of file is %q", got)
	}
	left.Plan = ""
	if both := NotAvailable("edge").With(failed); both.Reason != ReasonPlanFailed {
		t.Errorf("of two failures the note keeps %s, not the later", both.Reason)
	}
	both := left.With(left)
	data, err := json.Marshal(both)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseEstimateNote(data); err != nil || len(both.Missing) != MaxMissing || both.More != 1 || both.ByUse != 4 || both.Free != 8 ||
		len(both.UnpricedChanges) != MaxUnpriced || both.UnpricedChangesMore != 1 {
		t.Errorf("two notes of parts left out join as %s, %v", data, err)
	}
	if len(left.Missing) != 3 || len(left.UnpricedChanges) != 3 {
		t.Error("joining two notes changed one of them")
	}
}

// TestTheNoteNamesTheUsageFilesOfEachEstimate joins the notes of several
// projects: a file two of them read is named once, a missing estimate keeps the
// names beside it, and no name leaves the characters a code span can hold.
func TestTheNoteNamesTheUsageFilesOfEachEstimate(t *testing.T) {
	of := func(name string) EstimateNote { return LeftOut("infrastructure", nil, 0).WithUsageFile(name) }
	both := of("dev/costroid-usage.yaml").With(of("costroid-usage.yaml")).With(of("dev/costroid-usage.yaml")).With(of("a`b.yaml"))
	both = both.With(NotAvailableFor("infrastructure", ReasonPlanFailed))
	read, err := ParseEstimateNote(must(json.Marshal(both)))
	if err != nil || read.Reason != ReasonPlanFailed || strings.Join(read.UsageFiles, " ") != "dev/costroid-usage.yaml costroid-usage.yaml" || read.UsageFilesMore != 1 {
		t.Errorf("the note reads %+v, %v", read, err)
	}
	many := of("0.yaml")
	for _, name := range []string{"1", "2", "3", "4", "5", "6"} {
		many = many.With(of(name + ".yaml"))
	}
	if len(many.UsageFiles) != maxUsageFiles || many.UsageFilesMore != 2 {
		t.Errorf("seven files are named as %+v", many)
	}
	if none := of(""); none.UsageFiles != nil || none.UsageFilesMore != 0 {
		t.Errorf("no file is named as %+v", none)
	}
	for _, files := range []string{`["a` + "`" + `b"]`, `["a\nb"]`, `[""]`, `["1","2","3","4","5","6"]`, `["` + strings.Repeat("a", 257) + `"]`} {
		if _, err := ParseEstimateNote([]byte(`{"estimate":"left_out","source":"infrastructure","usage_files":` + files + `}`)); err == nil {
			t.Errorf("%.40s is read", files)
		}
	}
}

// TestANoteSaysThatThePlansCameAsADirectory reads a note that says nothing
// else, and keeps the word in the note of two estimates, whichever has it.
func TestANoteSaysThatThePlansCameAsADirectory(t *testing.T) {
	of := LeftOut(DefaultSource, nil, 0)
	of.Directory = true
	text, err := json.Marshal(of)
	if err != nil {
		t.Fatal(err)
	}
	read, err := ParseEstimateNote(text)
	if err != nil || !read.Directory {
		t.Fatalf("%s reads as %+v, %v", text, read, err)
	}
	other := NotAvailableFor(DefaultSource, ReasonPlanFailed)
	if !of.With(other).Directory || !other.With(of).Directory || other.With(other).Directory {
		t.Error("the note of two estimates forgets that one is of a directory")
	}
}

// TestTheNoteOfTwoEstimatesNamesTheirKindOfPlan keeps the kind of file only
// where both estimates were made from one.
func TestTheNoteOfTwoEstimatesNamesTheirKindOfPlan(t *testing.T) {
	of := func(kind string) EstimateNote {
		note := LeftOut(DefaultSource, nil, 1)
		note.Plan = kind
		return note
	}
	for _, c := range [][3]string{{PlanChangeSet, PlanChangeSet, PlanChangeSet}, {PlanChangeSet, "", ""}, {"", PlanPreview, ""}, {PlanWhatIf, PlanPreview, ""}} {
		if got := of(c[0]).With(of(c[1])).Plan; got != c[2] {
			t.Errorf("%q with %q is %q, want %q", c[0], c[1], got, c[2])
		}
	}
}
