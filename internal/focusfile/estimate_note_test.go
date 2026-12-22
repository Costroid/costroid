package focusfile

import (
	"encoding/json"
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
		"no parts":            `{"estimate":"left_out","source":"infrastructure"}`,
		"a reason beside":     `{"estimate":"left_out","reason":"no_file","source":"infrastructure","left_out":[` + string(must(json.Marshal(part))) + `]}`,
		"parts beside":        `{"estimate":"not_available","reason":"no_file","source":"infrastructure","left_out":[` + string(must(json.Marshal(part))) + `]}`,
		"by use beside":       `{"estimate":"not_available","reason":"no_file","source":"infrastructure","by_use":2}`,
		"a negative count":    `{"estimate":"left_out","source":"infrastructure","by_use":-1}`,
		"a negative free":     `{"estimate":"left_out","source":"infrastructure","by_use":1,"free":-1}`,
		"a part_of too large": `{"estimate":"left_out","source":"infrastructure","part_of":1000001}`,
		"a count of no plan":  `{"estimate":"not_available","reason":"no_file","source":"infrastructure","free":2}`,
		"a count too large":   `{"estimate":"left_out","source":"infrastructure","by_use":1000001}`,
		"a reason off a list": `{"estimate":"not_available","reason":"because","source":"infrastructure"}`,
	} {
		if _, err := ParseEstimateNote([]byte(text)); err == nil {
			t.Errorf("%s: the note is read", name)
		}
	}
}

// TestTheNoteSaysWhichResourcesHaveNoChargeOfTheirOwn writes each pair of
// counts, reads it back, and finds its one sentence.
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
