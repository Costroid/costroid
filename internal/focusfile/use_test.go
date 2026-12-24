package focusfile

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func usePrice(resource, key, price, percent string) UseMove {
	return UseMove{Resource: resource, Type: "aws_lambda_function", Count: 1, Key: key, Price: price, Percent: percent}
}

// TestTheNoteSaysWhatAChangeDoesToThePriceOfUse reads the few words that follow
// an estimate's amount and the line for each move.
func TestTheNoteSaysWhatAChangeDoesToThePriceOfUse(t *testing.T) {
	const duration, requests = "average_duration_ms", "requests"
	for name, c := range map[string]struct {
		moves     []UseMove
		resources int
		said      string
		lines     string
	}{
		"several alike": {
			[]UseMove{usePrice("a", duration, UsePriceMoves, "100"), usePrice("b", duration, UsePriceMoves, "100")}, 2,
			"the use of 2 resources costs up to 100% more", "average_duration_ms of 2 aws_lambda_function costs 100% more",
		},
		"one": {
			[]UseMove{usePrice("a", duration, UsePriceMoves, "33.33")}, 1,
			"the use of 1 resource costs up to 33.3% more", "average_duration_ms of a costs 33.3% more",
		},
		"less": {
			[]UseMove{usePrice("a", requests, UsePriceMoves, "-16.67"), usePrice("a", duration, UsePriceMoves, "-25")}, 1,
			"the use of 1 resource costs up to 25% less", "requests of a costs 16.7% less\naverage_duration_ms of a costs 25% less",
		},
		"more and less": {
			[]UseMove{usePrice("a", "storage_gb", UsePriceMoves, "-60"), usePrice("a", requests, UsePriceMoves, "25")}, 1,
			"the use of 1 resource costs from 60% less to 25% more", "requests of a costs 25% more\nstorage_gb of a costs 60% less",
		},
		"hardly": {
			[]UseMove{usePrice("a", duration, UsePriceMoves, "0.04")}, 1,
			"the use of 1 resource costs under 0.1% more", "average_duration_ms of a costs under 0.1% more",
		},
		"more, by the use": {
			[]UseMove{{Resource: "a", Type: "t", Count: 1, Key: requests, Price: UsePriceMoves, Percent: "47.12", Least: "35.9"}}, 1,
			"the use of 1 resource costs up to 47.1% more", "requests of a costs 35.9% to 47.1% more, depending on how much is used",
		},
		"less, by the use": {
			[]UseMove{{Resource: "a", Type: "t", Count: 1, Key: requests, Price: UsePriceMoves, Percent: "-13.7", Least: "-62.31"}, usePrice("b", duration, UsePriceMoves, "-20")}, 2,
			"the use of 2 resources costs up to 62.3% less", "requests of a costs 13.7% to 62.3% less, depending on how much is used\naverage_duration_ms of b costs 20% less",
		},
		"more or less, by the use": {
			[]UseMove{{Resource: "a", Type: "t", Count: 1, Key: requests, Price: UsePriceMoves, Percent: "85", Least: "-30.42"}}, 1,
			"the use of 1 resource costs from 30.4% less to 85% more", "requests of a costs from 30.4% less to 85% more, depending on how much is used",
		},
		"from hardly more, by the use": {
			[]UseMove{{Resource: "a", Type: "t", Count: 1, Key: requests, Price: UsePriceMoves, Percent: "3.2", Least: "0.01"}}, 1,
			"the use of 1 resource costs up to 3.2% more", "requests of a costs up to 3.2% more, depending on how much is used",
		},
		"new": {
			[]UseMove{usePrice("a", requests, UsePriceStarts, "")}, 1,
			"1 resource has a new cost for its use", "requests of a cost nothing before, and has a price now",
		},
		"new for several": {
			[]UseMove{usePrice("a", requests, UsePriceStarts, ""), usePrice("b", requests, UsePriceStarts, "")}, 2,
			"2 resources have a new cost for their use", "requests of 2 aws_lambda_function cost nothing before, and has a price now",
		},
		"of several kinds": {
			[]UseMove{usePrice("a", requests, UsePriceEnds, ""), usePrice("a", "x", UsePriceVaries, ""), usePrice("b", duration, UsePriceMoves, "5")}, 2,
			"it changes what the use of 2 resources costs", "average_duration_ms of b costs 5% more\nx of a has another price, and how much it moves depends on the use\nrequests of a costs nothing now",
		},
	} {
		note := LeftOut("infrastructure", nil, 0).WithUse(c.moves, c.resources)
		if got := note.Use.Said(); got != c.said {
			t.Errorf("%s: it says %q, want %q", name, got, c.said)
		}
		var lines []string
		for _, move := range note.Use.Moves {
			lines = append(lines, move.Sentence(func(text string) string { return text }))
		}
		if got := strings.Join(lines, "\n"); got != c.lines {
			t.Errorf("%s: the lines read\n%s\nwant\n%s", name, got, c.lines)
		}
		data, err := json.Marshal(note)
		if err != nil {
			t.Fatal(err)
		}
		if read, err := ParseEstimateNote(data); err != nil || read.Use.Said() != c.said {
			t.Errorf("%s: the note reads back as %+v, %v", name, read.Use, err)
		}
	}
	if note := LeftOut("infrastructure", nil, 1).WithUse(nil, 0); note.Use != nil {
		t.Errorf("a change that moves no price is noted as %+v", note.Use)
	}
}

// TestTheNoteBoundsTheMovesItNames holds the note of two estimates to the
// first moves of both, and a note that names less than all to a sentence that
// states no share.
func TestTheNoteBoundsTheMovesItNames(t *testing.T) {
	var moves []UseMove
	for n := range MaxUseMoves + 2 {
		moves = append(moves, usePrice(fmt.Sprintf("a%d", n), "requests", UsePriceMoves, fmt.Sprint(n+1)))
	}
	one, two := LeftOut("infrastructure", nil, 0).WithUse(moves[:4], 4), LeftOut("infrastructure", nil, 0).WithUse(moves[3:], 4)
	both := one.With(two)
	if use := both.Use; use.Resources != 8 || len(use.Moves) != MaxUseMoves || use.More != 2 || use.Moves[0].Percent != "7" || use.Moves[3].Count != 2 || use.Moves[3].Resource != "" {
		t.Errorf("two notes together read %+v", use)
	}
	if got := both.Use.Said(); got != "it changes what the use of 8 resources costs" {
		t.Errorf("it says %q", got)
	}
	if alone := one.With(LeftOut("infrastructure", nil, 2)); alone.Use.Resources != 4 {
		t.Errorf("beside a note that moves no price it reads %+v", alone.Use)
	}
	if missing := one.With(NotAvailable("infrastructure")); !reflect.DeepEqual(missing.Use, one.Use) {
		t.Errorf("beside an estimate that is missing it reads %+v", missing.Use)
	}
}

// TestANoteOfThePriceOfUseReadsInItsOneForm refuses what no estimate writes:
// an agent's job writes the file.
func TestANoteOfThePriceOfUseReadsInItsOneForm(t *testing.T) {
	const (
		note = `{"estimate":"` + partsLeftOut + `","source":"infrastructure","use":{"resources":1,"moves":[%s]}}`
		good = `{"resource":"a","type":"t","count":1,"usage_key":"requests","price":"moves","percent":"5"}`
	)
	if _, err := ParseEstimateNote(fmt.Appendf(nil, note, good)); err != nil {
		t.Fatalf("the form is refused: %v", err)
	}
	for _, change := range [][2]string{
		{`"count":1`, `"count":0`}, {`"count":1`, `"count":2`}, {`"count":1`, `"count":2000000`},
		{`"resource":"a"`, "\"resource\":\"a`\""}, {`"resource":"a",`, ``}, {`"type":"t"`, `"type":""`},
		{`"requests"`, "\"re`quests\""}, {`"price":"moves"`, `"price":"grows"`}, {`"price":"moves"`, `"price":"starts"`},
		{`"5"`, `"5%"`}, {`"5"`, `"1e9"`}, {`"5"`, `""`}, {`"5"`, `"5","least_percent":"6"`}, {`"5"`, `"5","least_percent":"some"`}, {`"price":"moves","percent":"5"`, `"price":"starts","least_percent":"5"`},
		{good, ``}, {good, strings.Repeat(good+",", MaxUseMoves) + good},
	} {
		if _, err := ParseEstimateNote(fmt.Appendf(nil, note, strings.Replace(good, change[0], change[1], 1))); err == nil {
			t.Errorf("%s in place of %s is read", change[1], change[0])
		}
	}
}
