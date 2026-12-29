package policy

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The copies of result/v0.9, result/v0.11, result/v0.12 and result/v0.16
// the comment package holds to their digests. The list of a policy result's
// reasons in result/v0.9 is every reason the default pack could return before
// result/v0.16, and so is result/v0.11's: that version adds a rule and no
// reason. result/v0.12 adds the rule customer_pack and its four reasons, which
// only the Go code sets. result/v0.16 adds the rule infrastructure_budget and
// its two reasons, which the default pack returns, and result/v0.20 the rule
// infrastructure_increase and its reason. result/v0.21 adds two reasons of
// the first, and result/v0.33 two of the rule monthly_budget.
var (
	resultSchema     = filepath.Join("..", "comment", "testdata", "result.schema.json")
	resultSchemaV011 = filepath.Join("..", "comment", "testdata", "result-v0.11.schema.json")
	resultSchemaV012 = filepath.Join("..", "comment", "testdata", "result-v0.12.schema.json")
	resultSchemaV016 = filepath.Join("..", "comment", "testdata", "result-v0.16.schema.json")
	resultSchemaV020 = filepath.Join("..", "comment", "testdata", "result-v0.20.schema.json")
	resultSchemaV021 = filepath.Join("..", "comment", "testdata", "result-v0.21.schema.json")
	resultSchemaV033 = filepath.Join("..", "comment", "testdata", "result-v0.33.schema.json")
)

// infrastructureReasons are the reasons result/v0.16, result/v0.20 and
// result/v0.21 added, and infrastructureRules the rules they added.
var (
	infrastructureReasons = []string{ReasonNoEstimate, ReasonOtherPeriod, ReasonNoPriorCost, ReasonChangesOnly, ReasonPartOnly}
	infrastructureRules   = []string{RuleInfrastructureBudget, RuleInfrastructureIncrease}
)

// monthReasons are the reasons result/v0.33 added.
var monthReasons = []string{ReasonMonthInPart, ReasonNoMonth}

// without is list with the values of drop taken out.
func without(list, drop []string) []string {
	return slices.DeleteFunc(slices.Clone(list), func(value string) bool { return slices.Contains(drop, value) })
}

// customerPackReasons are the reasons of Costroid's customer_pack result.
var customerPackReasons = []string{ReasonPackUnread, ReasonPackInvalid, ReasonPackBound, ReasonPackResult}

// resultLists are the closed lists a result schema states for a policy
// result: its rules and its reasons.
type resultLists struct {
	rules, reasons []string
}

type enum struct {
	Enum []string `json:"enum"`
}

func readResultLists(t *testing.T, path string) resultLists {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Defs struct {
			Policy struct {
				Properties struct {
					Results struct {
						Items struct {
							Properties struct {
								Rule   enum `json:"rule"`
								Reason enum `json:"reason"`
							} `json:"properties"`
						} `json:"items"`
					} `json:"results"`
				} `json:"properties"`
			} `json:"policy"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	items := schema.Defs.Policy.Properties.Results.Items
	return resultLists{rules: items.Properties.Rule.Enum, reasons: items.Properties.Reason.Enum}
}

// TestReasonsListEveryReasonTheResultCanHold holds the reasons the engine
// takes from the default pack equal to the reasons result/v0.33 lists beside
// the customer_pack reasons, and to every Reason constant of this package's
// source, so a reason the Go code sets is one the result can hold. Without
// the reasons of a month and of the two infrastructure rules, they are the reasons result/v0.9 and
// result/v0.11 list, and with customer_pack's, the reasons result/v0.12
// lists.
func TestReasonsListEveryReasonTheResultCanHold(t *testing.T) {
	v09, v011, v012 := readResultLists(t, resultSchema), readResultLists(t, resultSchemaV011), readResultLists(t, resultSchemaV012)
	v016, v020, v021 := readResultLists(t, resultSchemaV016), readResultLists(t, resultSchemaV020), readResultLists(t, resultSchemaV021)
	every := slices.Sorted(slices.Values(append(slices.Clone(reasons), customerPackReasons...)))
	v033 := every
	every = without(every, monthReasons)
	held := without(every, slices.Concat(infrastructureReasons, customerPackReasons))
	before := without(every, infrastructureReasons)
	if compacted := slices.Compact(slices.Clone(v033)); len(compacted) != len(v033) {
		t.Errorf("the reasons list a reason twice: %q", every)
	}
	for _, list := range []struct {
		name       string
		held, want []string
	}{
		{"result/v0.9's policy.results[].reason", held, v09.reasons},
		{"result/v0.11's policy.results[].reason", held, v011.reasons},
		{"result/v0.12's policy.results[].reason", before, v012.reasons},
		{"result/v0.16's policy.results[].reason", without(every, []string{ReasonNoPriorCost, ReasonChangesOnly, ReasonPartOnly}), v016.reasons},
		{"result/v0.20's policy.results[].reason", without(every, []string{ReasonChangesOnly, ReasonPartOnly}), v020.reasons},
		{"result/v0.21's policy.results[].reason", every, v021.reasons},
		{"result/v0.33's policy.results[].reason", v033, readResultLists(t, resultSchemaV033).reasons},
		{"the Reason constants of the source", v033, reasonConstants(t)},
	} {
		want := slices.Sorted(slices.Values(list.want))
		if len(want) == 0 {
			t.Errorf("%s is empty", list.name)
			continue
		}
		if !slices.Equal(list.held, want) {
			t.Errorf("the reasons are %q, and %s are %q", list.held, list.name, want)
		}
	}
}

// TestRulesAreTheRulesResultV011Lists holds the rules the engine takes from
// the pack, in the order a verdict lists them, without the infrastructure two,
// to the rules result/v0.11 lists for a policy result, and those beside
// customer_pack to the rules result/v0.12 lists. With infrastructure_budget,
// those are the rules result/v0.16 lists. The rules result/v0.21 lists are
// every rule a pack's result may not take.
func TestRulesAreTheRulesResultV011Lists(t *testing.T) {
	listed := readResultLists(t, resultSchemaV011).rules
	held := without(ruleOrder, infrastructureRules)
	if !slices.Equal(slices.Sorted(slices.Values(held)), slices.Sorted(slices.Values(listed))) {
		t.Errorf("the rules are %q, and result/v0.11 lists %q", held, listed)
	}
	reserved := slices.Sorted(slices.Values(reservedRules))
	if listed := readResultLists(t, resultSchemaV012).rules; !slices.Equal(slices.Sorted(slices.Values(listed)), without(reserved, infrastructureRules)) {
		t.Errorf("a pack's result may not take %q, and result/v0.12 lists %q", reserved, listed)
	}
	if listed := readResultLists(t, resultSchemaV016).rules; !slices.Equal(slices.Sorted(slices.Values(listed)), without(reserved, []string{RuleInfrastructureIncrease})) {
		t.Errorf("a pack's result may not take %q, and result/v0.16 lists %q", reserved, listed)
	}
	if listed := readResultLists(t, resultSchemaV021).rules; !slices.Equal(slices.Sorted(slices.Values(listed)), reserved) {
		t.Errorf("a pack's result may not take %q, and result/v0.21 lists %q", reserved, listed)
	}
	if index := slices.Index(ruleOrder, RuleInfrastructureBudget); index < 1 || ruleOrder[index-1] != RuleMonthlyBudget {
		t.Errorf("a verdict lists infrastructure_budget at %d of %q, want after monthly_budget", index, ruleOrder)
	}
	if index := slices.Index(ruleOrder, RuleInfrastructureIncrease); index < 1 || ruleOrder[index-1] != RuleInfrastructureBudget {
		t.Errorf("a verdict lists infrastructure_increase at %d of %q, want after infrastructure_budget", index, ruleOrder)
	}
	if index := slices.Index(ruleOrder, RuleRunP95); index < 1 || ruleOrder[index-1] != RuleRunIncreasePercent {
		t.Errorf("a verdict lists run_p95 at %d of %q, want after run_increase_percent", index, ruleOrder)
	}
}

// reasonConstants are the values of the string constants whose names start
// with Reason in this package's source outside its tests.
func reasonConstants(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			general, ok := decl.(*ast.GenDecl)
			if !ok || general.Tok != token.CONST {
				continue
			}
			for _, spec := range general.Specs {
				value := spec.(*ast.ValueSpec)
				for index, name := range value.Names {
					if !strings.HasPrefix(name.Name, "Reason") || index >= len(value.Values) {
						continue
					}
					literal, ok := value.Values[index].(*ast.BasicLit)
					if !ok || literal.Kind != token.STRING {
						continue
					}
					text, err := strconv.Unquote(literal.Value)
					if err != nil {
						t.Fatal(err)
					}
					found = append(found, text)
				}
			}
		}
	}
	return found
}
