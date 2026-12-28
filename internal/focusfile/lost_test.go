package focusfile

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
)

// lostOf is the note of a plan that nothing prices after the change, whose
// resources cost prior before it.
func lostOf(project, month, prior string, resources int) EstimateNote {
	var named []LostResource
	for n := range resources {
		named = append(named, LostResource{Project: project, Resource: fmt.Sprintf("aws_instance.%s%d", project, n)})
	}
	return NotAvailableFor(DefaultSource, ReasonNothingPriced).OfProject(project).WithLost(month, "USD", decimal.MustParse(prior), named)
}

// TestTheNoteSaysWhatStoodBeforeAChangeThatLeavesNoPrice writes what a plan's
// resources cost before the change and reads it back. A plan that cost nothing
// states nothing. A release that does not know the key reads the note as one
// without it.
func TestTheNoteSaysWhatStoodBeforeAChangeThatLeavesNoPrice(t *testing.T) {
	note := lostOf("shop", "2026-12", "148.8", MaxUnpriced+2)
	data := must(json.Marshal(note))
	read, err := ParseEstimateNote(data)
	if err != nil || !reflect.DeepEqual(read, note) {
		t.Fatalf("%s reads back as %+v, %v", data, read, err)
	}
	if lost := read.Lost[0]; lost.Prior != "148.8" || lost.Count() != MaxUnpriced+2 || len(lost.Resources) != MaxUnpriced {
		t.Errorf("the note states %+v", lost)
	}
	if nothing := lostOf("shop", "2026-12", "0", 1); nothing.Lost != nil {
		t.Errorf("a plan that cost nothing states %+v", nothing.Lost)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	delete(fields, "lost")
	earlier, err := ParseEstimateNote(must(json.Marshal(fields)))
	without := note
	without.Lost = nil
	if err != nil || !reflect.DeepEqual(earlier, without) {
		t.Errorf("without its key the note reads as %+v, %v", earlier, err)
	}
}

// TestWhatStoodBeforeIsAddedUpForAMonth joins the notes of several plans. The
// costs of one month and currency are one amount, and those of two stay apart.
// They stand beside an estimate that is there and one that failed.
func TestWhatStoodBeforeIsAddedUpForAMonth(t *testing.T) {
	both := lostOf("shop", "2026-12", "148.8", 4).With(lostOf("net", "2026-12", "0.35", 3))
	if len(both.Lost) != 1 || both.Lost[0].Prior != "149.15" || both.Lost[0].Count() != 7 || len(both.Lost[0].Resources) != MaxUnpriced {
		t.Errorf("two plans of a month state %+v", both.Lost)
	}
	if apart := both.With(lostOf("late", "2027-01", "10", 1)); len(apart.Lost) != 2 || apart.Lost[0].Prior != "149.15" || apart.Lost[1].Prior != "10" {
		t.Errorf("plans of two months state %+v", apart.Lost)
	}
	one := lostOf("shop", "2026-12", "148.8", 1)
	for name, other := range map[string]EstimateNote{"parts left out": LeftOut(DefaultSource, nil, 2), "a plan that failed": NotAvailableFor(DefaultSource, ReasonPlanFailed)} {
		for _, joined := range []EstimateNote{one.With(other), other.With(one)} {
			read, err := ParseEstimateNote(must(json.Marshal(joined)))
			if err != nil || !reflect.DeepEqual(read.Lost, one.Lost) {
				t.Errorf("beside %s the note states %+v, %v", name, read.Lost, err)
			}
		}
	}
}

// TestACostBeforeTheChangeOutOfItsFormIsRefused changes one field at a time.
func TestACostBeforeTheChangeOutOfItsFormIsRefused(t *testing.T) {
	for name, edit := range map[string]func(*EstimateNote){
		"a month with a day":      func(n *EstimateNote) { n.Lost[0].Month = "2026-12-01" },
		"a lower-case currency":   func(n *EstimateNote) { n.Lost[0].Currency = "usd" },
		"no cost":                 func(n *EstimateNote) { n.Lost[0].Prior = "0" },
		"a cost below zero":       func(n *EstimateNote) { n.Lost[0].Prior = "-1" },
		"a cost in words":         func(n *EstimateNote) { n.Lost[0].Prior = "a lot" },
		"no resource":             func(n *EstimateNote) { n.Lost[0].Resources = nil },
		"more than the first":     func(n *EstimateNote) { n.Lost[0].Resources = make([]LostResource, MaxUnpriced+1) },
		"a count below zero":      func(n *EstimateNote) { n.Lost[0].More = -1 },
		"an address with a break": func(n *EstimateNote) { n.Lost[0].Resources[0].Resource = "a\nb" },
		"a long address":          func(n *EstimateNote) { n.Lost[0].Resources[0].Resource = strings.Repeat("a", 257) },
		"a project of markup":     func(n *EstimateNote) { n.Lost[0].Resources[0].Project = "<b>" },
		"too many months":         func(n *EstimateNote) { n.Lost = append(n.Lost, n.Lost[0], n.Lost[0], n.Lost[0]) },
		"no missing estimate":     func(n *EstimateNote) { n.Estimate, n.Reason, n.Projects, n.ByUse = partsLeftOut, "", nil, 1 },
	} {
		note := lostOf("shop", "2026-12", "148.8", 2)
		edit(&note)
		if read, err := ParseEstimateNote(must(json.Marshal(note))); err == nil {
			t.Errorf("%s: the note reads as %+v", name, read.Lost)
		}
	}
}
