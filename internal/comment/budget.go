package comment

import (
	"fmt"
	"regexp"
	"slices"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/reconcile/state"
)

// capCheck sets the run's cap beside the figures in its currency. A cap is
// compared with one figure only: the figures of one currency and one basis.
type capCheck struct {
	amount decimal.Decimal
	// limits are what the line's amounts are drawn beside.
	limits limitsBy
	// grade is the weakest enforcement grade of the figures, empty with none.
	grade string
	// compared says one currency and basis matched the budget's, and the
	// fields below hold.
	compared bool
	cost     decimal.Decimal
	basis    string
	// partial are the bases of figures that leave web searches out.
	partial map[spendKey]string
	// searched are the web searches the cost holds.
	searched  Searches
	remainder decimal.Decimal
	overshoot decimal.Decimal
	// overshootTokens is nil when the rows hold too many requests to keep.
	overshootTokens *decimal.Decimal
}

// capCheck is nil when the report was not told the cap.
func (i Input) capCheck() *capCheck {
	if i.Budget == nil {
		return nil
	}
	check := &capCheck{amount: *i.Budget, limits: i.limits(), grade: weakestGrade(i.Ledger.Figures), partial: i.Ledger.partial()}
	bases := map[string]bool{}
	for _, figure := range i.Ledger.Figures {
		if figure.Currency == budgetCurrency {
			bases[figure.Basis] = true
			check.cost = check.cost.Add(figure.Cost)
			check.searched.add(figure.Searched)
			check.basis = figure.Basis
		}
	}
	// An omitted figure could be in the cap's currency, so a total of the
	// figures shown would be short.
	if len(bases) != 1 || i.Ledger.FiguresOmitted > 0 {
		return &capCheck{amount: check.amount, grade: check.grade}
	}
	check.compared = true
	if over := check.cost.Sub(check.amount); over.Sign() > 0 {
		check.overshoot = over
	} else {
		check.remainder = check.amount.Sub(check.cost)
	}
	if tokens, known := i.Ledger.overshootTokens(budgetCurrency, check.basis, check.amount); known {
		check.overshootTokens = &tokens
	}
	return check
}

// weakestGrade reads the grades from the weakest up, so a run of two grades
// is never shown as the stronger one.
func weakestGrade(figures []Figure) string {
	weakest := len(enforcementOrder)
	for _, figure := range figures {
		weakest = min(weakest, slices.Index(enforcementOrder, figure.Enforcement))
	}
	if weakest == len(enforcementOrder) {
		return ""
	}
	return enforcementOrder[weakest]
}

func (c *capCheck) block() *BlockCap {
	if c == nil {
		return nil
	}
	held := &BlockCap{Currency: budgetCurrency, Amount: c.amount.String()}
	if c.grade != "" {
		held.EnforcementGrade = &c.grade
	}
	if !c.compared {
		return held
	}
	held.Cost, held.CostBasis = text(c.cost.String()), &c.basis
	held.Remainder, held.Overshoot = text(c.remainder.String()), text(c.overshoot.String())
	if c.overshootTokens != nil {
		held.OvershootTokens = text(c.overshootTokens.String())
	}
	return held
}

func text(value string) *string {
	return &value
}

// capLine is the cap line of a report that shows amounts. A cap is stated in
// USD and never in turns, beside what held the run to it, and a run nothing
// held states no cap. A cap the report was not told is named by what held it
// alone, so it never reads as a missing budget.
func (i Input) capLine() string {
	if i.Budget != nil {
		return i.capCheck().line(i.Preview)
	}
	switch grade := weakestGrade(i.Ledger.Figures); grade {
	case "":
		return ""
	case "none":
		return noCap
	default:
		return fmt.Sprintf("Cap: %s. The rows do not record its amount, and the report was not given it.", enforcementNotes[grade])
	}
}

const noCap = "No cap held this run."

// passed reports a run that a grade held to a cap and that went past it. Its
// cap line stands above the fold, because a reviewer judges the run by it.
func (c *capCheck) passed() bool {
	return c != nil && c.compared && c.grade != "none" && c.overshoot.Sign() > 0
}

// line states the cap beside the cost. A run nothing held states no cap,
// unless a preview gave it one: then the line compares the cost with it, as
// the result object does.
func (c *capCheck) line(preview bool) string {
	if c.grade == "none" {
		if !preview || !c.compared {
			return noCap
		}
		return noCap + " Cap: " + Money(budgetCurrency, c.amount.String()) + ", which nothing enforced." + c.spent()
	}
	if !c.compared {
		return c.held() + " The figures above are not one " + budgetCurrency + " figure of one basis, so none is compared with the cap."
	}
	return c.held() + c.spent()
}

// held names the cap and what held the run to it, in words. The grade's id
// stays in the machine block.
func (c *capCheck) held() string {
	return "Cap: " + Money(budgetCurrency, c.amount.String()) + " (" + enforcementNotes[c.grade] + ")."
}

// spent states the cost with its basis and, in the same sentence, how far
// under or over the cap it is, so the difference never stands apart from the
// basis of the cost it was taken from.
func (c *capCheck) spent() string {
	spent := " Cost: " + c.limits.cents(budgetCurrency, c.cost.String()) + atList([]string{markedBasis(c.partial, budgetCurrency, c.basis)}) + ", "
	if c.overshoot.Sign() == 0 {
		return spent + c.limits.cents(budgetCurrency, c.remainder.String()) + " under the cap."
	}
	if !c.passed() {
		return spent + c.over()
	}
	return spent + c.over() + " " + whetherStopped
}

// whetherStopped follows a cost over the cap. The last request can take a run
// that ends well past it too, and the rows do not say which of the two this is.
const whetherStopped = "If the cap stopped the agent before its work was done, its job log says so."

// over states how far the run went over the cap, in its currency and, when
// the rows tell, in tokens.
func (c *capCheck) over() string {
	over := c.limits.cents(budgetCurrency, c.overshoot.String())
	if c.overshootTokens != nil {
		over += fmt.Sprintf(" and %s tokens", c.overshootTokens)
	}
	over += " over the cap."
	if c.searched.took(c.cost, c.amount) {
		over += " " + tookOver("this run")
	}
	return over
}

// Reconciliation is the last reconciliation of one credential's day.
type Reconciliation struct {
	// Credential is the row's SubAccountId, a string from the rows.
	Credential Data
	// Day is the UTC day reconciled, as YYYY-MM-DD.
	Day   string
	State state.State
}

var dayPattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)

var reconciliationNotes = map[state.State]string{
	state.Matched:    "tokens matched the provider's report within 1%",
	state.TokensMiss: "a token class missed the provider's report by more than 1%",
	state.Pending:    "the provider had not finished reporting the day",
}

// reconciliationLines states each reconciliation in a closed sentence. One
// with a malformed day or an unknown state is left out.
func reconciliationLines(reconciliations []Reconciliation) []string {
	var lines []string
	for _, last := range reconciliations {
		note, known := reconciliationNotes[last.State]
		if !known || !dayPattern.MatchString(last.Day) {
			continue
		}
		lines = append(lines, fmt.Sprintf("Last reconciliation of %s: %s, %s.", last.Credential.Code(), last.Day, note))
	}
	return lines
}

// limitSettings name the costroid.yml key each budget rule reads.
var limitSettings = map[string]string{
	policy.RuleRunBudget:        "policy.run_budget_usd",
	policy.RuleRunCostThreshold: "policy.max_run_cost_usd",
}

// limitLines state each limit the policy checked and the setting it came
// from, so a policy's budget is never read as the run's cap, and name each
// line's kind of limit. A run that a cap held is told the verdict does not
// check that cap.
func limitLines(verdict *policy.Verdict, grade string) (lines, nouns []string) {
	if verdict == nil {
		return nil, nil
	}
	for _, result := range verdict.Results {
		setting, budgetRule := limitSettings[result.Rule]
		if !budgetRule || result.LimitUSD == "" {
			continue
		}
		line := fmt.Sprintf("%s: %s, from `%s` in `costroid.yml`.", ruleLabels[result.Rule], Money(budgetCurrency, result.LimitUSD), setting)
		if grade != "none" {
			line += fmt.Sprintf(" The verdict checks this %s, never the cap.", limitNouns[result.Rule])
		}
		lines, nouns = append(lines, line), append(nouns, limitNouns[result.Rule])
	}
	return lines, nouns
}
