package comment

import (
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
)

func reverted(number int, atLeast bool, amounts ...string) Reverted {
	pull := Reverted{PullRequest: number, AtLeast: atLeast}
	for _, amount := range amounts {
		currency, cost, _ := strings.Cut(amount, " ")
		pull.Costs = append(pull.Costs, RevertedCost{Currency: currency, Cost: decimal.MustParse(cost)})
	}
	return pull
}

// TestTheRevertedLine holds each form of the line, and that no currency joins
// another.
func TestTheRevertedLine(t *testing.T) {
	long := "13.104275125"
	for name, c := range map[string]struct {
		pulls []Reverted
		want  string
	}{
		"none":                       {nil, ""},
		"one with no cost":           {[]Reverted{reverted(1482, true)}, ""},
		"one":                        {[]Reverted{reverted(1482, false, "USD 3.1")}, "Reverts #1482, whose recorded agent runs cost USD 3.10 at list prices."},
		"one in part":                {[]Reverted{reverted(1482, true, "USD 3.1")}, "Reverts #1482, whose recorded agent runs cost at least USD 3.10 at list prices."},
		"one in two currencies":      {[]Reverted{reverted(1482, false, "EUR 1", "USD 3.1")}, "Reverts #1482, whose recorded agent runs cost EUR 1.00 and USD 3.10 at list prices."},
		"three":                      {[]Reverted{reverted(1482, false, "USD 3.1"), reverted(1479, true, "USD 0.42"), reverted(1455, false, "USD 1")}, "Reverts #1482 (USD 3.10), #1479 (at least USD 0.42) and #1455 (USD 1.00), the cost of their recorded agent runs at list prices."},
		"three too long for a line":  {[]Reverted{reverted(1482, true, "USD "+long), reverted(1479, true, "USD "+long), reverted(1455, true, "USD "+long)}, "Reverts 3 pull requests whose recorded agent runs cost at least USD 39.312825375 together at list prices."},
		"four in several currencies": {[]Reverted{reverted(4, false, "USD 1"), reverted(3, false, "EUR 2"), reverted(2, false, "EUR 0.5", "USD 1"), reverted(1, false, "GBP 1")}, "Reverts 4 pull requests whose recorded agent runs cost EUR 2.50, GBP 1.00 and USD 2.00 together at list prices."},
	} {
		if got := (Input{Reverted: c.pulls}).revertedLine(true); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		if got := (Input{Reverted: c.pulls}).revertedLine(false); got != "" {
			t.Errorf("%s: withheld, it says %q", name, got)
		}
	}
}

// TestTheRevertedLineGivesWayFirst holds the line to the one place under the
// run's own cost, and takes it off before any entry of a list when the comment
// is full.
func TestTheRevertedLineGivesWayFirst(t *testing.T) {
	input := exampleInput(t)
	input.Reverted = []Reverted{reverted(1482, false, "USD 3.1")}
	line := input.revertedLine(true)
	said, err := Comment(input)
	if err != nil {
		t.Fatal(err)
	}
	if at := strings.Index(said, "\n"+line+"\n"); at < strings.Index(said, input.telling().sentence()) || at > strings.Index(said, "### Costroid") {
		t.Errorf("the line does not stand under the run's cost:\n%s", said)
	}
	input = widestInput(t)
	cut := input
	if !trims[0](&cut) || cut.revertedLine(true) != "" || trims[0](&cut) {
		t.Error("the first cut leaves the line")
	}
	fitted, err := input.fitted()
	if err != nil {
		t.Fatal(err)
	}
	if fitted.Reverted != nil {
		t.Error("the line stands in a report that is cut")
	}
	if len(input.Reverted) != 1 {
		t.Error("the cut wrote to the report it was given")
	}
}
