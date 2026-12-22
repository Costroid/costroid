package policy

import (
	"strings"
	"testing"
)

// amountOf reads one amount key the way costroid.yml states it.
func amountOf(t *testing.T, literal string) (string, error) {
	t.Helper()
	settings, err := ParseSettings([]byte("policy:\n  run_budget_usd: " + literal + "\n"))
	if err != nil {
		return "", err
	}
	return settings.Amounts[keyRunBudget].String(), nil
}

// TestUnquotedDecimalAmountIsRead holds that an amount written as a plain
// decimal is read from its text, quoted or not, at up to twelve fractional
// digits, with no float between the text and the figure.
func TestUnquotedDecimalAmountIsRead(t *testing.T) {
	for literal, want := range map[string]string{
		"2.50":             "2.5",
		`"2.50"`:           "2.5",
		"0.1":              "0.1",
		"0":                "0",
		"0.5":              "0.5",
		"5":                "5",
		"5.0":              "5",
		"0.000000000001":   "0.000000000001",
		"9007199254740993": "9007199254740993",
		"2.000000000001":   "2.000000000001",
	} {
		got, err := amountOf(t, literal)
		if err != nil || got != want {
			t.Errorf("%s read as %q, %v, want %s", literal, got, err, want)
		}
	}
	if got, err := amountOf(t, "0.1234567890123"); err == nil {
		t.Errorf("thirteen fractional digits read as %s", got)
	}
}

// TestExponentAmountIsStillRefused holds that an amount in scientific
// notation, infinity or not-a-number is refused, quoted or not, in the
// sentence that shows the accepted form.
func TestExponentAmountIsStillRefused(t *testing.T) {
	for _, literal := range []string{"1e3", "1E3", "1.5e2", "1e-3", `"1e3"`, ".inf", "-.inf", ".nan", ".NaN", "1.", ".5"} {
		got, err := amountOf(t, literal)
		if err == nil || !strings.Contains(err.Error(), `policy.run_budget_usd must be a plain decimal of at most 12 fractional digits, such as 5, 2.50 or "2.50"`) {
			t.Errorf("%s read as %q, %v", literal, got, err)
		}
	}
}

// TestNonDecimalIntegerFormsAreRefused holds that YAML's other ways to write
// a whole number are refused: hex, octal in either spelling, underscores and
// a sign. A leading zero is octal, so 017 would read as 15.
func TestNonDecimalIntegerFormsAreRefused(t *testing.T) {
	for _, literal := range []string{"0x10", "0X10", "0o17", "017", "00", "1_000", "+5", "-5", "-0", "+0", `"017"`, `"+5"`} {
		if got, err := amountOf(t, literal); err == nil || !strings.Contains(err.Error(), "must be a plain decimal") {
			t.Errorf("%s read as %q, %v", literal, got, err)
		}
	}
}

// TestAnAliasReadsAsTheNodeItNames holds that *name under policy and approval
// reads as the node &name marks, as a key, as a value and as an entry of
// policy.models, the way validate reads it.
func TestAnAliasReadsAsTheNodeItNames(t *testing.T) {
	body := []byte("budget_owner: &amount \"5\"\ncatalog: &key max_run_cost_usd\ncomment:\n  show_cost: &on true\n" +
		"policy:\n  run_budget_usd: *amount\n  *key : 2.50\n  enforce: *on\n  models: [*key, codex]\n" +
		"approval:\n  allow_author: *on\n")
	settings, err := ParseSettings(body)
	if err != nil {
		t.Fatal(err)
	}
	if got := settings.Amounts[keyRunBudget].String() + " " + settings.Amounts[keyMaxRunCost].String(); got != "5 2.5" || !settings.Enforce ||
		strings.Join(settings.Models, " ") != "max_run_cost_usd codex" {
		t.Errorf("read amounts %s, enforce %t, models %v", got, settings.Enforce, settings.Models)
	}
	approval, err := ParseApproval(body)
	if err != nil || !approval.AllowAuthor {
		t.Errorf("approval read as %+v, %v", approval, err)
	}
	if _, err := ParseSettings([]byte("budget_owner: &amount \"0x10\"\npolicy:\n  run_budget_usd: *amount\n")); err == nil {
		t.Error("an alias to 0x10 read as an amount")
	}
}

// TestTheInfrastructureSettingsStateAnAmountAndItsCurrency holds that
// policy.infrastructure_budget and policy.infrastructure_increase each read as
// an amount and an ISO 4217 code, both required, 0 included, and refuse
// anything else: an amount alone, a currency alone, a key of its own, a
// lower-case code, an amount in another form, and a key with no value.
func TestTheInfrastructureSettingsStateAnAmountAndItsCurrency(t *testing.T) {
	for key, read := range map[string]func(Settings) *InfrastructureLimit{
		"infrastructure_budget":   func(s Settings) *InfrastructureLimit { return s.Infrastructure },
		"infrastructure_increase": func(s Settings) *InfrastructureLimit { return s.InfrastructureIncrease },
	} {
		for written, want := range map[string]string{"500.50": "500.5", "0": "0", `"2.50"`: "2.5"} {
			settings, err := ParseSettings([]byte("policy:\n  " + key + ":\n    amount: " + written + "\n    currency: EUR\n"))
			if limit := read(settings); err != nil || limit == nil || limit.Amount.String() != want || limit.Currency != "EUR" {
				t.Fatalf("%s: %s read as %+v, %v", key, written, limit, err)
			}
			if (settings.Infrastructure == nil) == (settings.InfrastructureIncrease == nil) {
				t.Errorf("%s alone set both: %+v", key, settings)
			}
		}
		if settings, err := ParseSettings([]byte("policy:\n  run_budget_usd: \"5\"\n")); err != nil || read(settings) != nil {
			t.Errorf("a file without %s set %+v, %v", key, read(settings), err)
		}
		for _, body := range []string{
			"    amount: \"500\"\n",
			"    currency: USD\n",
			"    amount: \"500\"\n    currency: USD\n    period: month\n",
			"    amount: \"500\"\n    currency: usd\n",
			"    amount: \"500\"\n    currency: US\n",
			"    amount: \"500\"\n    currency: 840\n",
			"    amount: 1e3\n    currency: USD\n",
			"    amount: -5\n    currency: USD\n",
			"    amount: \"0.1234567890123\"\n    currency: USD\n",
			"    amount: [500]\n    currency: USD\n",
		} {
			if got, err := ParseSettings([]byte("policy:\n  " + key + ":\n" + body)); err == nil || !strings.Contains(err.Error(), "policy."+key+" must hold amount") {
				t.Errorf("%s: %q read as %+v, %v", key, body, read(got), err)
			}
		}
		for _, value := range []string{"\n", " \"500\"\n", " [USD, \"500\"]\n"} {
			if got, err := ParseSettings([]byte("policy:\n  " + key + ":" + value)); err == nil {
				t.Errorf("%s: %q read as %+v", key, value, read(got))
			}
		}
	}
}
