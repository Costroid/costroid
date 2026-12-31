package comment

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
)

// manyProjects are reports of fourteen directories: twelve that the change moves
// up and down, one whose plan failed and one the run had no time for.
func manyProjects(t *testing.T) map[string]Input {
	t.Helper()
	var rows strings.Builder
	for n, change := range []string{"1", "-90", "3", "40", "0.5", "-6", "7", "8.5", "-9", "10", "11", "12"} {
		rows.WriteString(ofProject(t, fmt.Sprintf("app-%02d", n+1), change))
	}
	many := noAgentInput(t, rows.String(), "policy:\n  infrastructure_increase:\n    amount: \"200\"\n    currency: USD\n", insidePeriod)
	note := focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonNoTime).OfProject("zone").With(
		focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonPlanFailed).OfProject("broken"))
	many.EstimateNote = &note
	late := many
	noTime := focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonNoTime).OfProject("zone")
	late.EstimateNote = &noTime
	return map[string]Input{"projects-many": many, "projects-many-withheld": withheld(many), "projects-out-of-time": late}
}

// openText is the comment without its machine block.
func openText(t *testing.T, input Input) string {
	t.Helper()
	people, _, _ := strings.Cut(commentOf(t, input), "<summary>Machine")
	return people
}

// TestAReportOfManyProjectsHasALineForEach reads the table: ten lines, a rise
// and a fall by their size alone, then each project with no estimate by a word
// and with no amount, then the rest in one line that adds them up.
func TestAReportOfManyProjectsHasALineForEach(t *testing.T) {
	const table = "\n| Project | Monthly change, and the new monthly cost | Basis |\n| --- | --- | --- |\n" +
		"| `app-02` | -USD 90.00, to USD 164.27 | Estimated |\n" +
		"| `app-04` | +USD 40.00, to USD 164.27 | Estimated |\n" +
		"| `app-12` | +USD 12.00, to USD 164.27 | Estimated |\n" +
		"| `app-11` | +USD 11.00, to USD 164.27 | Estimated |\n" +
		"| `app-10` | +USD 10.00, to USD 164.27 | Estimated |\n" +
		"| `app-09` | -USD 9.00, to USD 164.27 | Estimated |\n" +
		"| `app-08` | +USD 8.50, to USD 164.27 | Estimated |\n" +
		"| `app-07` | +USD 7.00, to USD 164.27 | Estimated |\n" +
		"| `app-06` | -USD 6.00, to USD 164.27 | Estimated |\n" +
		"| `app-03` | +USD 3.00, to USD 164.27 | Estimated |\n" +
		"| `broken` | Plan failed |  |\n" +
		"| `zone` | Not planned |  |\n" +
		"| 2 more projects | +USD 1.50, to USD 328.54 | Estimated |\n\n"
	states := manyProjects(t)
	if open := openPart(openText(t, states["projects-many"])); !strings.Contains(open, table) {
		t.Errorf("the open part of the comment does not hold\n%s\nbut\n%s", table, open)
	}
	if text := openText(t, states["projects-many-withheld"]); strings.Contains(text, "| Project | Monthly change, and") || !strings.Contains(text, "`broken`") {
		t.Errorf("a report that withholds amounts has a table of them, or does not name the plan that failed:\n%s", text)
	}
}

// TestTheTableStartsAtThreeProjects counts the priced projects and the ones with
// no estimate together, and takes none that has both for two.
func TestTheTableStartsAtThreeProjects(t *testing.T) {
	missing := func(projects ...string) *focusfile.EstimateNote {
		if len(projects) == 0 {
			return nil
		}
		note := focusfile.PastMost(focusfile.DefaultSource, projects)
		return &note
	}
	for name, c := range map[string]struct {
		priced []string
		note   *focusfile.EstimateNote
		stands bool
	}{
		"one":                               {[]string{"a"}, nil, false},
		"two":                               {[]string{"a", "b"}, nil, false},
		"three":                             {[]string{"a", "b", "c"}, nil, true},
		"one and one missing":               {[]string{"a"}, missing("b"), false},
		"one and two missing":               {[]string{"a"}, missing("b", "c"), true},
		"two, one of them missing as well":  {[]string{"a", "b"}, missing("b"), false},
		"three missing and none priced":     {nil, missing("a", "b", "c"), false},
		"rows of no project, three missing": {[]string{""}, missing("a", "b", "c"), false},
	} {
		var rows strings.Builder
		for _, project := range c.priced {
			rows.WriteString(ofProject(t, project, "2"))
		}
		input := noAgentInput(t, rows.String(), "", insidePeriod)
		input.EstimateNote = c.note
		if stands := strings.Contains(openText(t, input), "| Project | Monthly change, and"); stands != c.stands {
			t.Errorf("%s: the table stands: %t, want %t", name, stands, c.stands)
		}
	}
}

// TestNoLineOfProjectsAddsTwoCurrencies gives twelve projects a cost in two
// currencies. Each has lines and a rest of its own.
func TestNoLineOfProjectsAddsTwoCurrencies(t *testing.T) {
	var rows strings.Builder
	for n := range 12 {
		line := ofProject(t, fmt.Sprintf("app-%02d", n+1), fmt.Sprint(n+1))
		rows.WriteString(line + strings.ReplaceAll(line, `"BillingCurrency":"USD"`, `"BillingCurrency":"EUR"`))
	}
	text := openText(t, noAgentInput(t, rows.String(), "", insidePeriod))
	for _, line := range []string{
		"| `app-12` | +EUR 12.00, to EUR 164.27 | Estimated |\n", "| `app-08` | +EUR 8.00, to EUR 164.27 | Estimated |\n| `app-12` | +USD 12.00, to USD 164.27 | Estimated |\n",
		"| `app-08` | +USD 8.00, to USD 164.27 | Estimated |\n| 7 more projects | +EUR 28.00, to EUR 1149.89 | Estimated |\n| 7 more projects | +USD 28.00, to USD 1149.89 | Estimated |\n",
	} {
		if !strings.Contains(text, line) {
			t.Errorf("the comment does not hold %q:\n%s", line, text)
		}
	}
}

// TestATableOfFiguresThatDifferSaysOfWhichEachAmountIs gives one project an
// estimate from another source.
func TestATableOfFiguresThatDifferSaysOfWhichEachAmountIs(t *testing.T) {
	other := strings.ReplaceAll(ofProject(t, "c", "4"), `"hcp-terraform"`, `"infrastructure"`)
	text := openText(t, noAgentInput(t, ofProject(t, "a", "2")+ofProject(t, "b", "3")+other, "", insidePeriod))
	for _, line := range []string{"| `b` | +USD 3.00, to USD 164.27, from `hcp-terraform` | Estimated |\n", "| `c` | +USD 4.00, to USD 164.27, from `infrastructure` | Estimated |\n"} {
		if !strings.Contains(text, line) {
			t.Errorf("the comment does not hold %q:\n%s", line, text)
		}
	}
}

// TestAnUnstatedChangeIsNotCountedAsNone leaves the change out of the line of a
// project of which one row does not state it, and out of the rest that holds it.
func TestAnUnstatedChangeIsNotCountedAsNone(t *testing.T) {
	stated := projectSum{project: "a", change: &decimal.Decimal{}}
	stated.join(projectSum{cost: decimal.MustParse("1")})
	stated.join(projectSum{cost: decimal.MustParse("2"), change: &decimal.Decimal{}})
	if stated.change != nil || stated.cost.String() != "3" {
		t.Errorf("the sum is %+v", stated)
	}
}

// TestAFileOfTooManyProjectsHoldsNoTable reads more projects than a tally holds.
func TestAFileOfTooManyProjectsHoldsNoTable(t *testing.T) {
	sums := projectSums{sums: map[projectKey]*projectSum{}}
	key := infrastructureKey{currency: "USD", basis: string(focus.ListEquivalent)}
	for n := range maxHeldProjects + 1 {
		if n == maxHeldProjects && len(sums.ofFigure(key)) != maxHeldProjects {
			t.Fatalf("%d projects are held of %d", len(sums.ofFigure(key)), n)
		}
		sums.add(key, Data(fmt.Sprint(n)), decimal.Decimal{}, nil)
	}
	if held := sums.ofFigure(key); held != nil {
		t.Errorf("a file of more projects than a tally holds gives %d of them", len(held))
	}
}

// TestARunOutOfTimeSaysSoAndItsObjectSaysPastTheMost reads the finer reason in
// the comment, and the one word the published schema has in the object, which
// reads back. No object states the finer one.
func TestARunOutOfTimeSaysSoAndItsObjectSaysPastTheMost(t *testing.T) {
	for name, input := range manyProjects(t) {
		text := openText(t, input)
		if !strings.Contains(text, "for `zone` (the run had no time left to plan it)") {
			t.Errorf("%s: the comment does not say why `zone` has no estimate:\n%s", name, text)
		}
		for copied, object := range copies(t, input) {
			if strings.Contains(object, focusfile.ReasonNoTime) || !strings.Contains(object, focusfile.ReasonPastMost) {
				t.Errorf("%s, %s: the object states\n%s", name, copied, object)
			}
		}
	}
	stated := missingEntry(focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonNoTime).OfProject("zone"))
	finer, named := stated, stated
	finer.Reason = focusfile.ReasonNoTime
	named.Projects = []focusfile.MissingProject{{Project: "zone", Reason: focusfile.ReasonNoTime}}
	if !stated.wellFormed() || finer.wellFormed() || named.wellFormed() {
		t.Error("an earlier object is read with a reason its schema does not have, or not read without one")
	}
	if text := openText(t, manyProjects(t)["projects-out-of-time"]); !strings.Contains(text, "The run had no time left to plan it.") {
		t.Errorf("the verdict does not say that the run had no time left:\n%s", text)
	}
}

// TestTheObjectNamesFiveOfTheProjectsWithNoEstimate counts the rest, as its
// schema asks, where the comment names a hundred.
func TestTheObjectNamesFiveOfTheProjectsWithNoEstimate(t *testing.T) {
	names := make([]string, 103)
	for n := range names {
		names[n] = fmt.Sprintf("app-%03d", n)
	}
	input := noAgentInput(t, ofProject(t, "priced", "2"), "", insidePeriod)
	note := focusfile.PastMost(focusfile.DefaultSource, names)
	input.EstimateNote = &note
	text := openText(t, input)
	for _, line := range []string{"`app-099` (the change reaches more plans than one run makes), nor for 3 more.", "| `app-009` | Not planned |  |\n| 93 more projects | Not planned |  |\n"} {
		if !strings.Contains(text, line) {
			t.Errorf("the comment does not hold %q:\n%s", line, text)
		}
	}
	schema := compileSchemaFile(t, resultV033SchemaPath)
	for copied, object := range copies(t, input) {
		if err := resultSchemaErrors(schema, strings.Replace(object, "costroid.result/0.28", "costroid.result/0.33", 1)); err != nil && !strings.Contains(object, "costroid.result/0.28") {
			t.Errorf("%s: %v", copied, err)
		}
		if squeezed := strings.ReplaceAll(object, " ", ""); !strings.Contains(squeezed, `"projects_omitted":98`) || strings.Contains(object, "app-005") {
			t.Errorf("%s: the object names\n%s", copied, object)
		}
	}
}

// TestAReportOfManyMissingProjectsFits gives every figure its most projects and
// a note its most names, each at its longest, beside the widest lists of both.
func TestAReportOfManyMissingProjectsFits(t *testing.T) {
	name := func(n int) string { return strings.Repeat("p", 61) + fmt.Sprintf("%03d", n) }
	names := make([]string, focusfile.MaxMissingProjects+7)
	for n := range names {
		names[n] = name(n)
	}
	widest, planned := widestInput(t), noAgentStates(t)["no-agent-no-estimate"]
	change := decimal.Decimal{}.Sub(decimal.MustParse("999999999999.999999999999"))
	for n := range widest.Ledger.Infrastructure.Figures {
		figure := &widest.Ledger.Infrastructure.Figures[n]
		for p := range 2 * maxProjectLines {
			figure.projects = append(figure.projects, projectSum{project: Data(name(500 + p)), cost: change, change: &change})
		}
	}
	note := widest.EstimateNote.With(focusfile.PastMost(focusfile.DefaultSource, names))
	planned.Ledger.Infrastructure, planned.EstimateNote = widest.Ledger.Infrastructure, &note
	for of, input := range map[string]Input{"beside an agent's run": widest, "with names of missing ones": planned} {
		check, err := Check(input)
		if err != nil {
			t.Fatal(err)
		}
		for name, text := range map[string]string{"comment": commentOf(t, input), "check's summary": check.Summary, "check's text": check.Text} {
			if len(text) > githubLimit {
				t.Errorf("%s: the %s is %d bytes", of, name, len(text))
			}
		}
	}
}
