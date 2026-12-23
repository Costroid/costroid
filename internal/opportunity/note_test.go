package opportunity

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

const (
	arn    = "arn:aws:rds:eu-central-1:123456789012:db:ledger"
	other  = "arn:aws:rds:eu-central-1:123456789012:db:reports"
	bundle = "4d1f0c2b9a8e7f60@sha256:9b1c0d8f6e5a4b3c2d1e0f9a8b7c6d5e4f3a2b1c0d9e8f7a6b5c4d3e2f1a0b9c"
	rds    = "AWS RDS Extended Support"
	// planDigest names the plan of a note.
	planDigest = "0c4e1f7a9b2d6358e1a7c0f4d9b3826e5f70a1c4d8e2b6930f5a7c1e4d8b2f60"
)

// noted is a note of one resource with one waste the change keeps.
func noted() Note {
	return Note{
		Plan: planDigest, PriceBundle: bundle, Currency: "USD", Start: "2026-12-01T00:00:00Z", End: "2027-01-01T00:00:00Z", PricesFrom: "2026-12-15",
		Resources: Resources{Asked: 1, NoRule: 2},
		Changed: []Changed{{Address: "aws_db_instance.ledger", BillID: arn, Wastes: []Waste{{
			Pattern: rds, Change: Kept, Setting: "engine_version", Value: "15", ValueUntil: "2028-03-01T00:00:00Z",
			Less: "297.6", Quality: Complete,
		}}}},
	}
}

func TestANoteReadsBackAsWritten(t *testing.T) {
	withheld := noted()
	withheld.Withheld, withheld.Changed = true, nil
	none := noted()
	none.Resources, none.Changed, none.PricesFrom = Resources{Unchanged: 4}, nil, ""
	refused := noted()
	refused.Changed[0].Wastes = []Waste{
		{Pattern: rds, Change: Kept, Setting: "engine_version", Value: "15", Reason: "unsupported"},
		{Pattern: "Idle address", Change: Absent}, {Pattern: "Old volume", Change: Ended}, {Pattern: "Another", Change: Kept},
	}
	for name, note := range map[string]Note{"an offer": noted(), "withheld": withheld, "no resource": none, "no figure": refused} {
		text, err := note.Encode()
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if strings.Count(text, "\n") != 1 || !strings.HasSuffix(text, "\n") {
			t.Errorf("%s: not one line: %q", name, text)
		}
		if read, err := ParseNote([]byte(text)); err != nil || !reflect.DeepEqual(read, note) {
			t.Errorf("%s: read %+v, %v, want %+v", name, read, err, note)
		}
	}
	if text, _ := withheld.Encode(); strings.Contains(text, "arn:") {
		t.Errorf("a withheld note names a resource: %s", text)
	}
}

// TestANoteOffItsFormIsRefused changes one field of a good note at a time.
// The agent's job writes the note, so the report trusts none of it.
func TestANoteOffItsFormIsRefused(t *testing.T) {
	waste := func(edit func(*Waste)) func(*Note) { return func(n *Note) { edit(&n.Changed[0].Wastes[0]) } }
	for name, edit := range map[string]func(*Note){
		"no plan":                  func(n *Note) { n.Plan = "" },
		"a plan with markup":       func(n *Note) { n.Plan += "`" },
		"no bundle":                func(n *Note) { n.PriceBundle = "" },
		"a bundle with markup":     func(n *Note) { n.PriceBundle += "`" },
		"no currency":              func(n *Note) { n.Currency = "" },
		"no start":                 func(n *Note) { n.Start = "" },
		"an end before the start":  func(n *Note) { n.End = n.Start },
		"prices from no day":       func(n *Note) { n.PricesFrom = "2026-12-32" },
		"a count below zero":       func(n *Note) { n.Resources.NoRule = -1 },
		"a count past the limit":   func(n *Note) { n.Resources.Unchanged = 1_000_001 },
		"a count that differs":     func(n *Note) { n.Resources.Asked = 2 },
		"withheld and named":       func(n *Note) { n.Withheld = true },
		"no address":               func(n *Note) { n.Changed[0].Address = "" },
		"a long address":           func(n *Note) { n.Changed[0].Address = strings.Repeat("a", maxAddress+1) },
		"no id":                    func(n *Note) { n.Changed[0].BillID = "" },
		"a long id":                func(n *Note) { n.Changed[0].BillID = strings.Repeat("a", maxBillID+1) },
		"no pattern":               waste(func(w *Waste) { w.Pattern = "" }),
		"an unknown change":        waste(func(w *Waste) { w.Change = "gone" }),
		"a setting for an ended":   waste(func(w *Waste) { w.Change = Ended }),
		"a setting with markup":    waste(func(w *Waste) { w.Setting = "engine`version" }),
		"a value with markup":      waste(func(w *Waste) { w.Value = "15` [x](http://127.0.0.1)" }),
		"a value on two lines":     waste(func(w *Waste) { w.Value = "15\n16" }),
		"no value":                 waste(func(w *Waste) { w.Value = "" }),
		"a value until no instant": waste(func(w *Waste) { w.ValueUntil = "2028" }),
		"a figure and no setting":  waste(func(w *Waste) { w.Setting, w.Value, w.ValueUntil = "", "", "" }),
		"no figure and no reason":  waste(func(w *Waste) { w.Less, w.Quality = "", "" }),
		"a figure and a reason":    waste(func(w *Waste) { w.Reason = "unsupported" }),
		"an unknown reason":        waste(func(w *Waste) { w.Less, w.Quality, w.Reason = "", "", "because" }),
		"a figure of zero":         waste(func(w *Waste) { w.Less = "0" }),
		"a figure below zero":      waste(func(w *Waste) { w.Less = "-1" }),
		"a figure in e notation":   waste(func(w *Waste) { w.Less = "1e9" }),
		"a figure too long":        waste(func(w *Waste) { w.Less = strings.Repeat("9", 27) }),
		"a defaulted figure":       waste(func(w *Waste) { w.Quality = "defaulted_attribute" }),
	} {
		note := noted()
		edit(&note)
		if _, err := note.Encode(); err == nil {
			t.Errorf("%s: written", name)
		}
		text, err := json.Marshal(note)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ParseNote(text); err == nil {
			t.Errorf("%s: read", name)
		}
	}
	good, err := noted().Encode()
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"empty": "", "a list": "[]", "an unknown key": strings.Replace(good, "{", `{"verdict":"pass",`, 1),
		"too long": good + strings.Repeat(" ", MaxNoteBytes),
	} {
		if _, err := ParseNote([]byte(text)); err == nil {
			t.Errorf("%s: read", name)
		}
	}
}
