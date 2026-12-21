package opportunity

import (
	"slices"
	"strings"
	"testing"
)

// TestLinesReadsEachIDOnALineOfItsOwn holds the reading to the contract's:
// nothing before the key or after the id but a carriage return, each id once,
// in the order written.
func TestLinesReadsEachIDOnALineOfItsOwn(t *testing.T) {
	const a, b = "8f14e45f-ceea-467f-a8d5-0b8b1f5c7a10", "opp_2.b"
	for _, c := range []struct {
		name, body string
		ids        []string
		bad        int
	}{
		{"none", "Moves the database.\n", nil, 0},
		{"empty", "", nil, 0},
		{"one", "Moves the database.\n\nCostroid-Opportunity: " + a + "\n", []string{a}, 0},
		{"at the end with no newline", "Costroid-Opportunity: " + a, []string{a}, 0},
		{"carriage returns", "Costroid-Opportunity: " + a + "\r\nCostroid-Opportunity: " + b + "\r\n", []string{a, b}, 0},
		{"the order written", "Costroid-Opportunity: " + b + "\nCostroid-Opportunity: " + a + "\n", []string{b, a}, 0},
		{"twice", "Costroid-Opportunity: " + a + "\nCostroid-Opportunity: " + a + "\n", []string{a}, 0},
		{"inside a sentence", "See Costroid-Opportunity: " + a + "\n", nil, 0},
		{"indented", " Costroid-Opportunity: " + a + "\n", nil, 0},
		{"in a list", "- Costroid-Opportunity: " + a + "\n", nil, 0},
		{"another case", "costroid-opportunity: " + a + "\n", nil, 0},
		{"no space", "Costroid-Opportunity:" + a + "\n", nil, 0},
		{"trailing space", "Costroid-Opportunity: " + a + " \n", nil, 1},
		{"two ids", "Costroid-Opportunity: " + a + ", " + b + "\n", nil, 1},
		{"no id", "Costroid-Opportunity: \n", nil, 1},
		{"the comment's example", "Costroid-Opportunity: <id>\n", nil, 1},
		{"a letter outside the form", "Costroid-Opportunity: opp\u0131\n", nil, 1},
		{"64 characters", "Costroid-Opportunity: " + strings.Repeat("a", 64) + "\n", []string{strings.Repeat("a", 64)}, 0},
		{"65 characters", "Costroid-Opportunity: " + strings.Repeat("a", 65) + "\n", nil, 1},
		{"a bad one among good ones", "Costroid-Opportunity: " + a + "\nCostroid-Opportunity: !\nCostroid-Opportunity: " + b + "\n", []string{a, b}, 1},
	} {
		if ids, bad := Lines(c.body); !slices.Equal(ids, c.ids) || bad != c.bad {
			t.Errorf("%s: %q and %d bad, want %q and %d", c.name, ids, bad, c.ids, c.bad)
		}
	}
}
