package export

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// fromText is the rule a reader of focus-csv applies to get a row's text back:
// one apostrophe comes off a cell that begins with one and, after its
// apostrophes, starts with a character a spreadsheet runs as a formula.
func fromText(cell string) string {
	rest := strings.TrimLeft(cell, "'")
	if rest != cell && rest != "" && strings.ContainsRune(formulaStarts, rune(rest[0])) {
		return cell[1:]
	}
	return cell
}

// TestFocusCSVWritesAFormulaAsText writes rows whose words begin as a
// spreadsheet formula would, in a name, a description and a tag-free column.
// Each such cell is written behind one apostrophe, a cell the row began with
// an apostrophe keeps it and gains one where a formula follows, and every
// amount and every other cell is written as the row states it.
func TestFocusCSVWritesAFormulaAsText(t *testing.T) {
	for _, test := range []struct{ text, want string }{
		{`=HYPERLINK("https://example.com","x")`, `'=HYPERLINK("https://example.com","x")`},
		{"+1 555 0100", "'+1 555 0100"},
		{"-team", "'-team"},
		{"@SUM(A1)", "'@SUM(A1)"},
		{"\tnote", "'\tnote"},
		{"\rnote", "'\rnote"},
		{"'=already", "''=already"},
		{"''", "''"},
		{"'plain", "'plain"},
		{"plain = words", "plain = words"},
		{"Example Inc", "Example Inc"},
	} {
		t.Run(test.text, func(t *testing.T) {
			lines := exampleLines(t)
			lines[0]["BillingAccountName"] = test.text
			lines[0]["ChargeDescription"] = test.text
			lines[0]["SubAccountName"] = test.text
			written := write(t, FocusCSV, encodeLines(t, lines))
			table := records(t, written.Files[0])
			header, first := table[0], table[1]
			for _, column := range []string{"BillingAccountName", "ChargeDescription", "SubAccountName"} {
				if got := first[slices.Index(header, column)]; got != test.want {
					t.Errorf("%s is %q, want %q", column, got, test.want)
				}
			}
			for _, column := range []string{"ListCost", "EffectiveCost", "PricingQuantity", "x_CostroidOvershootBound"} {
				if got, want := first[slices.Index(header, column)], lines[0][column]; got != want {
					t.Errorf("%s is %q, want %q as the row states it", column, got, want)
				}
			}
			unchanged := write(t, FocusCSV, encodeLines(t, exampleLines(t)))
			if got, want := table[2:], records(t, unchanged.Files[0])[2:]; !slices.EqualFunc(got, want, slices.Equal) {
				t.Error("a row with no formula is not written as the row contract's CSV writes it")
			}
		})
	}
}

// TestTheApostropheRuleLosesNothing holds the reader's rule to the writer's:
// every text read back through fromText is the text asText was given.
func TestTheApostropheRuleLosesNothing(t *testing.T) {
	for _, text := range []string{
		"", "'", "''", "'''", "=", "'=", "''=", "=1", "'=1", "''=1", "+", "-", "@", "\t", "\r",
		"'+x", "'-x", "'@x", "'\tx", "'\rx", "x", "'x", "''x", "x=", "x'", "Example Inc", "-5", "'-5",
	} {
		if got := fromText(asText(text)); got != text {
			t.Errorf("%q is written as %q and read back as %q", text, asText(text), got)
		}
	}
}

// FuzzTheApostropheRuleLosesNothing is TestTheApostropheRuleLosesNothing over
// any text, and holds that asText adds one apostrophe at most.
func FuzzTheApostropheRuleLosesNothing(f *testing.F) {
	for _, seed := range []string{"", "'", "''=", "=1", "'=1", "-5", "@x", "\tx", "plain"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		written := asText(text)
		if got := fromText(written); got != text {
			t.Fatalf("%q is written as %q and read back as %q", text, written, got)
		}
		if written != text && written != "'"+text {
			t.Fatalf("%q is written as %q", text, written)
		}
		if utf8.ValidString(text) && !utf8.ValidString(written) {
			t.Fatalf("%q is written as invalid UTF-8", text)
		}
	})
}
