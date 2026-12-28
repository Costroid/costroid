package comment

import (
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/policy"
)

// lostEverything is the note of a plan of one server group that moves to a type
// with no price.
func lostEverything(project string) focusfile.EstimateNote {
	return focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonNothingPriced).OfProject(project).
		WithLost("2026-12", "USD", decimal.MustParse("148.8"), []focusfile.LostResource{{Project: project, Resource: "aws_autoscaling_group.web"}})
}

// TestAChangeThatLeavesNoPriceIsTold reads the report of a plan that nothing
// prices after the change, with no agent, with one, and beside another project.
// Its title or the line under it says what stood, that the change is not known
// and which resource it is. No rule reads what stood as a cost.
func TestAChangeThatLeavesNoPriceIsTold(t *testing.T) {
	const (
		rules = "policy:\n  infrastructure_increase:\n    amount: \"1\"\n    currency: USD\n  infrastructure_budget:\n    amount: \"1\"\n    currency: USD\n"
		which = "1 resource had a price before the change and has none after it: `aws_autoscaling_group.web`."
		title = "No infrastructure estimate: USD 148.80 a month for 2026-12 stood before the change and nothing has a price after it, so what the change does to the month is not known."
		open  = "Infrastructure: what stood at USD 148.80 a month for 2026-12 before the change has no price after it, so what the change does to it is not known. "
	)
	with := func(input Input, notes ...focusfile.EstimateNote) Input {
		note := notes[0]
		for _, more := range notes[1:] {
			note = note.With(more)
		}
		input.EstimateNote = &note
		return input
	}
	alone := with(noAgentInput(t, "", rules, afterPeriod), lostEverything(""))
	for _, result := range alone.Verdict.Results {
		if result.Outcome != policy.Unproven || result.Reason != policy.ReasonNoEstimate || result.IncreaseAmount != "" {
			t.Errorf("%s concludes %s for %s", result.Rule, result.Outcome, result.Reason)
		}
	}
	if alone.Verdict.Conclusion != policy.Neutral {
		t.Errorf("the check concludes %s", alone.Verdict.Conclusion)
	}
	failed := focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonPlanFailed).OfProject("net")
	for name, c := range map[string]struct {
		input       Input
		title, line string
	}{
		"no agent":                  {alone, title, which},
		"no agent, amounts off":     {withheld(alone), "No infrastructure estimate: nothing has a price after the change, so what the change does to the month is not known. Amounts are withheld here.", which},
		"an agent's run":            {with(realInput(t), lostEverything("")), "", open + which},
		"beside another's figure":   {with(noAgentInput(t, costroidEstimateLines(t), "version: 1\n", insidePeriod), lostEverything("")), "Infrastructure, estimated: ", open + which},
		"beside a plan that failed": {with(noAgentInput(t, "", "version: 1\n", insidePeriod), lostEverything("shop"), failed), "No infrastructure estimate: the plan ended in an error", open + strings.Replace(which, "`aws", "in `shop`, `aws", 1)},
	} {
		body, err := Comment(c.input)
		if err != nil {
			t.Fatal(err)
		}
		if said := VerdictSentence(c.input); !strings.HasPrefix(said, c.title) {
			t.Errorf("%s: the title is %q", name, said)
		}
		before, _, _ := strings.Cut(body, "<details>")
		if !strings.Contains(before, "\n"+c.line+"\n") {
			t.Errorf("%s: the comment does not say %q in the open:\n%s", name, c.line, readable(body))
		}
		if c.input.Amounts != AmountsShown && strings.Contains(body, "148.8") {
			t.Errorf("%s: the comment states the amount", name)
		}
	}
}
