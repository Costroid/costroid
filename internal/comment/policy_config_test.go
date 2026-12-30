package comment

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
	"github.com/Costroid/costroid/internal/config"
	"github.com/Costroid/costroid/internal/policy"
)

// TestSchemaMatchesParsers lists the keys of the published schema, of the
// comment's reader and of the policy's parser, and holds them equal at every
// level.
func TestSchemaMatchesParsers(t *testing.T) {
	type properties map[string]struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	var schema struct {
		Properties properties `json:"properties"`
	}
	if err := json.Unmarshal(costroid.ConfigSchema, &schema); err != nil {
		t.Fatal(err)
	}
	top := slices.Sorted(maps.Keys(schema.Properties))
	read := slices.Sorted(maps.Keys(knownKeys[""]))
	reserved := slices.Sorted(maps.Keys(reservedKeys))
	if want := slices.Sorted(slices.Values(append(slices.Clone(read), reserved...))); !slices.Equal(top, want) {
		t.Errorf("the schema names %v, the comment reads %v and reserves %v", top, read, reserved)
	}
	for _, section := range []string{"comment", "policy"} {
		if got, want := slices.Sorted(maps.Keys(schema.Properties[section].Properties)), slices.Sorted(maps.Keys(knownKeys[section])); !slices.Equal(got, want) {
			t.Errorf("%s: the schema names %v, the comment reads %v", section, got, want)
		}
	}
	if got, want := slices.Sorted(maps.Keys(schema.Properties["policy"].Properties)), policy.Keys(); !slices.Equal(got, want) {
		t.Errorf("policy: the schema names %v, the policy parses %v", got, want)
	}
}

func TestShowCostNonBoolWarns(t *testing.T) {
	for _, tc := range []struct {
		document, warning string
		show              bool
	}{
		{"comment:\n  show_cost: yes\n", "costroid: warning: costroid.yml: comment.show_cost is a YAML 1.1 word and reads as true; write true or false\n", true},
		{"comment:\n  show_cost: no\n", "costroid: warning: costroid.yml: comment.show_cost is a YAML 1.1 word and reads as false; write true or false\n", false},
		{"comment:\n  show_cost: off\n", "costroid: warning: costroid.yml: comment.show_cost is a YAML 1.1 word and reads as false; write true or false\n", false},
		{"comment:\n  show_cost: false\n", "", false},
	} {
		config, output := parseWarnings(t, tc.document)
		if config.ShowCost != tc.show || output != tc.warning {
			t.Errorf("%q: show %v, printed:\n%s", tc.document, config.ShowCost, output)
		}
	}
	for _, document := range []string{
		"comment:\n  show_cost: maybe\n",
		"comment:\n  show_cost: 1\n",
		"comment:\n  show_cost: \"false\"\n",
		"comment:\n  show_cost: \"x\\n::warning::forged\"\n",
		"comment:\n  show_cost: [false]\n",
	} {
		_, _, err := ParseConfig([]byte(document))
		if err == nil || err.Error() != "comment: comment.show_cost in costroid.yml must be true or false" {
			t.Errorf("%q: %v", document, err)
		}
	}
}

// TestPolicySentencesNameEachRule renders every result the pack can give for
// the rules a setting turns on, with amounts shown and withheld.
func TestPolicySentencesNameEachRule(t *testing.T) {
	results := []struct {
		result      policy.Result
		shown, held string
	}{
		{policy.Result{Rule: policy.RuleRunIncrease, Reason: policy.ReasonOverBaseline, LimitUSD: "0.5", CostUSD: "3", BaselineUSD: "2"},
			"Increase over baseline: USD 3.00 at list (every basis together) is more than USD 0.50 over the USD 2.00 at list median of earlier runs.",
			"Increase over baseline: the run is more than the allowed increase over the median of earlier runs."},
		{policy.Result{Rule: policy.RuleRunIncreasePercent, Reason: policy.ReasonWithinLimit, LimitPercent: "12.5", CostUSD: "2.2", BaselineUSD: "2"},
			"Percent increase over baseline: USD 2.20 at list (every basis together) is at most 12.5% over the USD 2.00 at list median of earlier runs.",
			"Percent increase over baseline: the run is at most 12.5% over the median of earlier runs."},
		{policy.Result{Rule: policy.RuleRunIncrease, Reason: policy.ReasonNoBaseline, LimitUSD: "0.5"},
			"Increase over baseline: no baseline of 10 or more earlier runs reached this check, so the rule did not run.", ""},
		{policy.Result{Rule: policy.RuleRunIncrease, Reason: policy.ReasonUnverifiedRows, LimitUSD: "0.5", CostUSD: "1", BaselineUSD: "2"},
			"Increase over baseline: USD 1.00 at list (every basis together) is at most USD 0.50 over the USD 2.00 at list median of earlier runs, by the job's own figures, so this rule stays neutral.",
			"Increase over baseline: only the job itself wrote the figures, so this rule stays neutral."},
		{policy.Result{Rule: policy.RuleRunIncreasePercent, Reason: policy.ReasonUnattributedRows, LimitPercent: "12.5", CostUSD: "2.2", BaselineUSD: "2"},
			"Percent increase over baseline: USD 2.20 at list (every basis together) is at most 12.5% over the USD 2.00 at list median of earlier runs, but a ledger did not attribute every row, so this rule stays neutral.",
			"Percent increase over baseline: a ledger did not attribute every row, so this rule stays neutral."},
		{policy.Result{Rule: policy.RulePullRequestBudget, Reason: policy.ReasonOverLimit, LimitUSD: "10", CostUSD: "10.5"},
			"Pull request budget: USD 10.50 at list (every basis together) over this pull request's runs is over the USD 10.00 budget.",
			"Pull request budget: this pull request's runs are over the budget. The total adds every basis together, at list."},
		{policy.Result{Rule: policy.RulePullRequestBudget, Reason: policy.ReasonNoLifetime, LimitUSD: "10"},
			"Pull request budget: this check read no total for the pull request's earlier runs, so the rule did not run.", ""},
		{policy.Result{Rule: policy.RulePullRequestBudget, Reason: policy.ReasonRepeatPossible, LimitUSD: "10", CostUSD: "90"},
			"Pull request budget: the pull request's total may count a report twice, so it cannot show the budget broken or kept.", ""},
		{policy.Result{Rule: policy.RulePullRequestBudget, Reason: policy.ReasonOtherCurrency, LimitUSD: "10", CostUSD: "2"},
			"Pull request budget: rows in another currency are never held to a USD budget, so it cannot pass.", ""},
		{policy.Result{Rule: policy.RuleMonthlyBudget, Reason: policy.ReasonNoLedger, LimitUSD: "100"},
			"Monthly budget: the month to date comes only from a ledger, and this check has none, so the rule did not run.", ""},
		{policy.Result{Rule: policy.RuleMonthlyBudget, Reason: policy.ReasonOverLimit, LimitUSD: "7", CostUSD: "7.5"},
			"Monthly budget: USD 7.50 at list (every basis together) over this month's runs on pull requests (UTC) is over the USD 7.00 budget.",
			"Monthly budget: this month's runs on pull requests (UTC) are over the budget. The total adds every basis together, at list."},
		{policy.Result{Rule: policy.RuleMonthlyBudget, Reason: policy.ReasonOverLimit, LimitUSD: "7", CostUSD: "7.5", InPart: true},
			"Monthly budget: at least USD 7.50 at list (every basis together) over this month's runs on pull requests (UTC) is over the USD 7.00 budget.",
			"Monthly budget: this month's runs on pull requests (UTC) are over the budget. The total adds every basis together, at list."},
		{policy.Result{Rule: policy.RuleMonthlyBudget, Reason: policy.ReasonUnverifiedRows, LimitUSD: "7", CostUSD: "6.5"},
			"Monthly budget: USD 6.50 at list (every basis together) over this month's runs on pull requests (UTC) is within the USD 7.00 budget, by the job's own figures, so this rule stays neutral.",
			"Monthly budget: only the job itself wrote the figures, so this rule stays neutral."},
		{policy.Result{Rule: policy.RuleMonthlyBudget, Reason: policy.ReasonMonthInPart, LimitUSD: "7", CostUSD: "6.5", InPart: true},
			"Monthly budget: at least USD 6.50 at list (every basis together) over this month's runs on pull requests (UTC) is within the USD 7.00 budget, but part of the month could not be read, so this rule cannot pass.",
			"Monthly budget: part of the month could not be read, so this month's runs on pull requests (UTC) cannot show the budget kept."},
		{policy.Result{Rule: policy.RuleMonthlyBudget, Reason: policy.ReasonNoMonth, LimitUSD: "7"},
			"Monthly budget: this check read no total for this month's runs on pull requests (UTC), so the rule did not run.", ""},
		{policy.Result{Rule: policy.RuleMonthlyBudget, Reason: policy.ReasonNoRows, LimitUSD: "7", CostUSD: "6"},
			"Monthly budget: this check read no rows, so it cannot pass.", ""},
		{policy.Result{Rule: policy.RuleModelAllowlist, Reason: policy.ReasonOutsideAllowlist, Models: []string{"gpt-5.5"}},
			"Model allowlist: the run used `gpt-5.5`, which is not on the list.", ""},
		{policy.Result{Rule: policy.RuleModelAllowlist, Reason: policy.ReasonOutsideAllowlist, Models: []string{"a", "b@c"}},
			"Model allowlist: the run used `a`, `not-shown`, which are not on the list.", ""},
		{policy.Result{Rule: policy.RuleModelAllowlist, Reason: policy.ReasonUnreadableModel},
			"Model allowlist: a row names no model this check can read, so the rule cannot pass.", ""},
		{policy.Result{Rule: policy.RuleModelAllowlist, Reason: policy.ReasonUnverifiedRows},
			"Model allowlist: unchecked rows cannot show that every model was on the list.", ""},
		{policy.Result{Rule: policy.RuleModelAllowlist, Reason: policy.ReasonOnAllowlist},
			"Model allowlist: every row names a model on the list.", ""},
	}
	for _, tc := range results {
		withheld := tc.held
		if withheld == "" {
			withheld = tc.shown
		}
		verdict := policy.Verdict{Results: []policy.Result{tc.result}}
		if got := resultSentence(tc.result, 0, true, addedBases{}, RequestNoun(AccountGitHub), false); got != tc.shown {
			t.Errorf("shown:\n got %s\nwant %s", got, tc.shown)
		}
		if got := resultSentence(verdict.WithoutAmounts().Results[0], 0, false, addedBases{}, RequestNoun(AccountGitHub), false); got != withheld {
			t.Errorf("withheld:\n got %s\nwant %s", got, withheld)
		}
	}
}

// switchReaders read each boolean key of costroid.yml as the report, the
// policy and the approval read it.
var switchReaders = map[string]func([]byte) (bool, error){
	"comment.show_cost": func(data []byte) (bool, error) {
		config, _, err := ParseConfig(data)
		return config.ShowCost, err
	},
	"comment.receipts": func(data []byte) (bool, error) {
		config, _, err := ParseConfig(data)
		return !config.ReceiptsOff, err
	},
	"comment.opportunities": func(data []byte) (bool, error) {
		config, _, err := ParseConfig(data)
		return config.Opportunities != nil && *config.Opportunities, err
	},
	"policy.enforce": func(data []byte) (bool, error) {
		settings, err := policy.ParseSettings(data)
		return settings.Enforce, err
	},
	"comment.suggestions": func(data []byte) (bool, error) {
		config, _, err := ParseConfig(data)
		return config.Suggestions, err
	},
	"policy.auto_demote": func(data []byte) (bool, error) {
		settings, err := policy.ParseSettings(data)
		return !settings.DemotionOff, err
	},
	"approval.allow_author": func(data []byte) (bool, error) {
		settings, err := policy.ParseApproval(data)
		return settings.AllowAuthor, err
	},
}

// TestEveryBooleanKeyReadsAsYAMLWritesIt walks every boolean key the schema
// of costroid.yml states, over each spelling YAML reads as a boolean. The
// setting read is the value written, and validate takes the file: a switch is
// never read by its spelling, so True turns a setting on and FALSE turns it
// off.
func TestEveryBooleanKeyReadsAsYAMLWritesIt(t *testing.T) {
	var schema struct {
		Properties map[string]struct {
			Properties map[string]struct {
				Type json.RawMessage `json:"type"`
			} `json:"properties"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(costroid.ConfigSchema, &schema); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for section, entry := range schema.Properties {
		for key, property := range entry.Properties {
			if string(property.Type) == `"boolean"` {
				keys = append(keys, section+"."+key)
			}
		}
	}
	slices.Sort(keys)
	if want := slices.Sorted(maps.Keys(switchReaders)); !slices.Equal(keys, want) {
		t.Fatalf("the schema's boolean keys are %v, and this test reads %v", keys, want)
	}
	spellings := map[string]bool{"true": true, "True": true, "TRUE": true, "false": false, "False": false, "FALSE": false}
	for _, key := range keys {
		section, name, _ := strings.Cut(key, ".")
		for spelling, want := range spellings {
			document := []byte(section + ":\n  " + name + ": " + spelling + "\n")
			got, err := switchReaders[key](document)
			if err != nil || got != want {
				t.Errorf("%s: %s reads as %t, want %t: %v", key, spelling, got, want, err)
			}
			if problems, err := config.Validate(document); err != nil || len(problems) != 0 {
				t.Errorf("%s: %s: validate says %v, %v", key, spelling, problems, err)
			}
		}
	}
}
