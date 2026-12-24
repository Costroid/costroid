package hcpterraform

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
)

// ciTags are the join keys a CI system states for a pull request's run.
var ciTags = map[string]string{
	focus.TagRepo:          "github.com/example/widgets",
	focus.TagPR:            "7",
	focus.TagCommitSHA:     "0123456789abcdef0123456789abcdef01234567",
	focus.TagWorkflowRunID: "1234",
}

// sample is the API reference's sample response, made JSON, as
// testdata/README.md says.
func sample(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "cost-estimate.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// edited is the sample with one attribute set to value, or removed when
// value is nil.
func edited(t *testing.T, attribute string, value any) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(sample(t), &doc); err != nil {
		t.Fatal(err)
	}
	attributes := doc["data"].([]any)[0].(map[string]any)["attributes"].(map[string]any)
	if value == nil {
		delete(attributes, attribute)
	} else {
		attributes[attribute] = value
	}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func read(data []byte, currency string) (Estimate, focus.Row, error) {
	return Read(bytes.NewReader(data), Options{Currency: currency, Tags: ciTags})
}

func TestTheSampleGivesOneRowOfTheProposedMonthlyCost(t *testing.T) {
	estimate, row, err := read(sample(t), "USD")
	if err != nil {
		t.Fatal(err)
	}
	if estimate.ID != "ce-W4qN7rTzK2pXv8Lc" || estimate.Prior.String() != "118.42" || estimate.Proposed.String() != "164.27" || estimate.Change.String() != "45.85" || estimate.Resources != 9 || estimate.Unmatched != 1 {
		t.Errorf("the estimate reads %+v", estimate)
	}
	for column, got := range map[string]string{
		"ListCost":          row.ListCost.String(),
		"ContractedCost":    row.ContractedCost.String(),
		"BilledCost":        row.BilledCost.String(),
		"EffectiveCost":     row.EffectiveCost.String(),
		"BillingCurrency":   row.BillingCurrency,
		"ChargePeriodStart": row.ChargePeriodStart,
		"ChargePeriodEnd":   row.ChargePeriodEnd,
		"ServiceName":       row.ServiceName,
		"ChargeDescription": row.ChargeDescription,
		"cost_source":       row.Tags[focus.TagCostSource],
		"cost_basis":        row.Tags[focus.TagCostBasis],
		"pull request":      row.Tags[focus.TagPR],
	} {
		want := map[string]string{
			"ListCost":          "164.27",
			"ContractedCost":    "164.27",
			"BilledCost":        "0",
			"EffectiveCost":     "0",
			"BillingCurrency":   "USD",
			"ChargePeriodStart": "2026-12-01T00:00:00Z",
			"ChargePeriodEnd":   "2027-01-01T00:00:00Z",
			"ServiceName":       "HCP Terraform cost estimation",
			"ChargeDescription": "resource id ce-W4qN7rTzK2pXv8Lc; prior monthly cost 118.42; monthly change 45.85; unmatched resources 1 of 9; currency stated by the workflow",
			"cost_source":       "hcp-terraform",
			"cost_basis":        "estimate",
			"pull request":      "7",
		}[column]
		if got != want {
			t.Errorf("%s reads %q, want %q", column, got, want)
		}
	}
	if _, stated := row.Tags[focus.TagAgent]; stated {
		t.Error("the row names an agent, so the report would read it as a run's")
	}
}

func TestTheRowsNotesReadBack(t *testing.T) {
	_, row, err := read(sample(t), "EUR")
	if err != nil {
		t.Fatal(err)
	}
	notes := focusfile.ReadNotes(row.ChargeDescription)
	if notes.Prior == nil || notes.Prior.String() != "118.42" || notes.Change == nil || notes.Change.String() != "45.85" || notes.Unmatched != 1 || notes.Resources != 9 || !notes.CurrencyStated {
		t.Errorf("the notes read back as %+v", notes)
	}
	if got := focusfile.Resource(row.ChargeDescription); got != "ce-W4qN7rTzK2pXv8Lc" {
		t.Errorf("the comment would name the resource %q", got)
	}
}

func TestDataAsOneObjectReadsAsTheArrayOfOne(t *testing.T) {
	var doc struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(sample(t), &doc); err != nil {
		t.Fatal(err)
	}
	object := append(append([]byte(`{"data":`), doc.Data[0]...), '}')
	_, fromObject, err := read(object, "USD")
	if err != nil {
		t.Fatal(err)
	}
	_, fromArray, err := read(sample(t), "USD")
	if err != nil {
		t.Fatal(err)
	}
	if fromObject.ChargeDescription != fromArray.ChargeDescription || fromObject.ListCost.String() != fromArray.ListCost.String() {
		t.Errorf("the object reads %+v, the array %+v", fromObject, fromArray)
	}
}

func TestANegativeChangeIsANoteAndNeverTheFigure(t *testing.T) {
	data := edited(t, "prior-monthly-cost", "190.12")
	data = editedIn(t, data, "delta-monthly-cost", "-25.85")
	estimate, row, err := read(data, "USD")
	if err != nil {
		t.Fatal(err)
	}
	if estimate.Change.String() != "-25.85" || row.ListCost.String() != "164.27" {
		t.Errorf("the change reads %s and the figure %s", estimate.Change, row.ListCost)
	}
	if !strings.Contains(row.ChargeDescription, "monthly change -25.85") {
		t.Errorf("the description reads %q", row.ChargeDescription)
	}
}

// TestTheChangeIsTheDifferenceOfTheTwoCosts: the three amounts may each be
// rounded, and a change further off than that contradicts them.
func TestTheChangeIsTheDifferenceOfTheTwoCosts(t *testing.T) {
	for _, tc := range []struct {
		prior, proposed, change string
		ok                      bool
	}{
		{"118.42", "164.27", "45.85", true},
		{"118.42", "164.27", "45.86", true},
		{"118.42", "164.27", "45.84", true},
		{"118.42", "164.27", "45.87", false},
		{"118.42", "164.27", "4.58", false},
		{"118.42", "164.27", "-45.85", false},
		{"118.42", "164.27", "0.0", false},
		{"0.0", "25.488", "25.488", true},
		{"0.0", "25.488", "25.5", false},
		{"118", "164", "47", true},
		{"118", "164", "48", false},
	} {
		data := editedIn(t, editedIn(t, edited(t, "prior-monthly-cost", tc.prior), "proposed-monthly-cost", tc.proposed), "delta-monthly-cost", tc.change)
		if _, _, err := read(data, "USD"); (err == nil) != tc.ok || err != nil && !errors.Is(err, ErrChange) {
			t.Errorf("%s to %s, a change of %s: %v", tc.prior, tc.proposed, tc.change, err)
		}
	}
}

// editedIn is edited on a document already edited.
func editedIn(t *testing.T, data []byte, attribute string, value any) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	doc["data"].([]any)[0].(map[string]any)["attributes"].(map[string]any)[attribute] = value
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTheSameDocumentInTheSameRunGivesTheSameRowID(t *testing.T) {
	_, first, err := read(sample(t), "USD")
	if err != nil {
		t.Fatal(err)
	}
	_, again, err := read(sample(t), "USD")
	if err != nil {
		t.Fatal(err)
	}
	otherRun := map[string]string{focus.TagCommitSHA: ciTags[focus.TagCommitSHA], focus.TagWorkflowRunID: "1235"}
	_, other, err := Read(bytes.NewReader(sample(t)), Options{Currency: "USD", Tags: otherRun})
	if err != nil {
		t.Fatal(err)
	}
	if first.RowID != again.RowID || first.RowID == other.RowID || len(first.RowID) != 64 {
		t.Errorf("row ids %s, %s and %s from another run", first.RowID, again.RowID, other.RowID)
	}
}

func TestADocumentIsRefusedForWhatItLacks(t *testing.T) {
	for name, test := range map[string]struct {
		data     []byte
		currency string
		want     error
	}{
		"no currency stated":            {sample(t), "", ErrNoCurrency},
		"a currency in lower case":      {sample(t), "usd", ErrNoCurrency},
		"a document that is not JSON":   {[]byte("not json"), "USD", ErrNotJSON},
		"an error object":               {[]byte(`{"errors":[{"status":"404","title":"not found"}]}`), "USD", ErrNoData},
		"two estimates":                 {[]byte(`{"data":[{},{}]}`), "USD", ErrNotOne},
		"a run, not an estimate":        {[]byte(`{"data":{"id":"run-CZcmD7eagjhyX0vN","type":"runs","attributes":{}}}`), "USD", ErrNotEstimate},
		"a queued estimate":             {edited(t, "status", "queued"), "USD", ErrNotFinished},
		"an errored estimate":           {edited(t, "status", "errored"), "USD", ErrNotFinished},
		"no status":                     {edited(t, "status", nil), "USD", ErrNoStatus},
		"no proposed cost":              {edited(t, "proposed-monthly-cost", nil), "USD", ErrNoAmount},
		"a proposed cost as a number":   {edited(t, "proposed-monthly-cost", 164.27), "USD", ErrNotString},
		"a negative proposed cost":      {edited(t, "proposed-monthly-cost", "-1.00"), "USD", ErrNegative},
		"a negative prior cost":         {edited(t, "prior-monthly-cost", "-1.00"), "USD", ErrNegative},
		"an amount with an exponent":    {edited(t, "proposed-monthly-cost", "2.5e1"), "USD", ErrNotDecimal},
		"an amount with grouping":       {edited(t, "proposed-monthly-cost", "1,000.00"), "USD", ErrNotDecimal},
		"thirteen fractional digits":    {edited(t, "proposed-monthly-cost", "0.0000000000001"), "USD", focusfile.ErrScale},
		"no change":                     {edited(t, "delta-monthly-cost", nil), "USD", ErrNoAmount},
		"no resource count":             {edited(t, "resources-count", nil), "USD", ErrNoCount},
		"no unmatched count":            {edited(t, "unmatched-resources-count", nil), "USD", ErrNoCount},
		"more unmatched than resources": {edited(t, "unmatched-resources-count", 12), "USD", ErrCounts},
		"no finish time":                {edited(t, "status-timestamps", map[string]any{"queued-at": "2026-12-07T09:14:05+00:00"}), "USD", ErrNoFinish},
	} {
		_, _, err := read(test.data, test.currency)
		if !errors.Is(err, test.want) {
			t.Errorf("%s: %v, want %v", name, err, test.want)
		}
	}
}

func TestARefusalNamesTheFieldAndTheValue(t *testing.T) {
	_, _, err := read(edited(t, "status", "canceled"), "USD")
	want := `data.attributes.status "canceled": the estimate has not finished, so its figures are not final: fetch it again once its status reads finished`
	if err == nil || err.Error() != want {
		t.Errorf("%v, want %s", err, want)
	}
}

func TestADocumentPastTheBoundIsRefused(t *testing.T) {
	data := append(sample(t), bytes.Repeat([]byte(" "), MaxBytes)...)
	if _, _, err := read(data, "USD"); !errors.Is(err, ErrTooLarge) {
		t.Errorf("%v, want %v", err, ErrTooLarge)
	}
}

func FuzzRead(f *testing.F) {
	data, err := os.ReadFile(filepath.Join("testdata", "cost-estimate.json"))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(data)
	f.Add([]byte(`{"data":null}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, row, err := Read(bytes.NewReader(data), Options{Currency: "USD"})
		if err != nil {
			return
		}
		if row.ListCost.Sign() < 0 || row.BillingCurrency != "USD" {
			t.Errorf("a row of %s %s from %q", row.BillingCurrency, row.ListCost, data)
		}
	})
}
