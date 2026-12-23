package usage

import (
	"errors"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
)

const byHand = `# Our own words.
version: 1 # the form
resources:
  aws_nat_gateway.main:
    data_processed_gb: 500 # what we expect
  aws_instance.web:
    internet_egress_gb:

# The end.
`

func ofNovember() Bill {
	return Bill{
		Month: "2026-11",
		Billed: map[string]map[string]decimal.Decimal{
			"aws_nat_gateway.main":        {"data_processed_gb": decimal.MustParse("812.4")},
			`module.a["x"].aws_lb.edge`:   {"lcus": decimal.MustParse("0.25"), "internet_egress_gb": decimal.MustParse("37")},
			"aws_lambda_function.unknown": {"requests": decimal.MustParse("0")},
		},
		Typical: map[string]map[string]Middle{"aws_nat_gateway.new": {"data_processed_gb": {decimal.MustParse("640"), 4}}},
	}
}

func TestTheQuantitiesOfABillStandInSectionsOfTheirOwn(t *testing.T) {
	for name, text := range map[string]string{"lines": byHand, "Windows": strings.ReplaceAll(byHand, "\n", "\r\n"), "no resource": "version: 1\nresources: {}\n"} {
		with, err := SetBill([]byte(text), ofNovember())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		f, err := Parse(with)
		if err != nil || !f.Bill.Equal(ofNovember()) {
			t.Fatalf("%s: %v\n%s", name, err, with)
		}
		if again, err := SetBill(with, ofNovember()); err != nil || string(again) != string(with) {
			t.Errorf("%s: a second run changes the file, %v:\n%s", name, err, again)
		}
		if without, err := SetBill(with, Bill{}); err != nil || string(without) != text {
			t.Errorf("%s: the file without them is not what it was, %v:\n%q", name, err, without)
		}
	}
	with, _ := SetBill([]byte(byHand), ofNovember())
	const want = `
# The end.

# From your bill. costroid infra usage writes these quantities again each time, so do
# not change them here: a value of your own under resources comes first.
billed:
  month: 2026-11
  resources:
    aws_lambda_function.unknown:
      requests: 0
    aws_nat_gateway.main:
      data_processed_gb: 812.4
    module.a["x"].aws_lb.edge:
      internet_egress_gb: 37
      lcus: 0.25
# For resources no bill knows yet: the middle value of others of their kind.
typical:
  month: 2026-11
  resources:
    aws_nat_gateway.new:
      data_processed_gb: {middle: 640, of: 4}
`
	if !strings.HasPrefix(string(with), "# Our own words.\nversion: 2 # the form\n") || !strings.HasSuffix(string(with), want) {
		t.Errorf("the file is\n%s", with)
	}
}

func TestAPersonsValueComesBeforeTheBills(t *testing.T) {
	text, err := SetBill([]byte(byHand), ofNovember())
	if err != nil {
		t.Fatal(err)
	}
	f, err := Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		address, key, value, month string
		similar                    int
	}{
		{"aws_nat_gateway.main", "data_processed_gb", "500", "", 0},
		{`module.a["x"].aws_lb.edge`, "lcus", "0.25", "2026-11", 0},
		{"aws_nat_gateway.new", "data_processed_gb", "640", "2026-11", 4},
		{"aws_nat_gateway.other", "data_processed_gb", "", "", 0},
	} {
		value, ok := f.Lookup(Of{Address: tc.address}, tc.key)
		if ok != (tc.value != "") || ok && value.Number.String() != tc.value || value.Month != tc.month || value.Similar != tc.similar {
			t.Errorf("%s of %s is %+v, %v", tc.key, tc.address, value, ok)
		}
	}
	if !f.Names(Of{Address: "aws_nat_gateway.new"}, "data_processed_gb") || f.Names(Of{Address: "aws_nat_gateway.other"}, "data_processed_gb") {
		t.Error("a key the bill gives is one the file names")
	}
	if _, ok := f.Words().Lookup(Of{Address: "aws_nat_gateway.new"}, "data_processed_gb"); ok {
		t.Error("the words of a file hold a quantity of a bill")
	}
}

func TestASectionOffItsFormIsRefused(t *testing.T) {
	const head = "version: 2\nresources: {}\n"
	for text, want := range map[string]string{
		"version: 1\nresources: {}\nbilled: {month: 2026-11, resources: {}}\n":                       "states version 1 and holds quantities of a bill, which version 2 does",
		head + "billed: {month: 2026-13, resources: {}}\n":                                           `states the bill's month as "2026-13"`,
		head + "billed: {month: 2026-11, resources: {aws_a.b: {x: many}}}\n":                         "billed, aws_a.b.x: is not a number",
		head + "typical: {month: 2026-11, resources: {aws_a.b: {x: {middle: 5, of: 2}}}}\n":          "is of 2 resources, and a middle value is of 3 or more",
		head + "typical: {month: 2026-11, resources: {aws_a.b: {x: {middle: -5, of: 3}}}}\n":         `"-5" is not a number from 0`,
		head + "billed: {month: 2026-11, resources: {}}\ntypical: {month: 2026-10, resources: {}}\n": `billed is of the month "2026-11" and its typical of "2026-10"`,
		head + "billed: {month: 2026-11, resources: {}, amount: 5}\n":                                "field amount not found",
	} {
		if _, err := Parse([]byte(text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
	}
	if _, err := SetBill([]byte("{version: 1, resources: {}}\n"), ofNovember()); !errors.Is(err, ErrLayout) {
		t.Errorf("a file on one line: %v", err)
	}
}
