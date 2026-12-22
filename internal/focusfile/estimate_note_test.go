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
