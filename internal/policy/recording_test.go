package policy_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/policy"
)

// recordedRow is runRow as costroid demo --out marks it.
var recordedRow = strings.Replace(runRow, `"costroid/agent":"codex"`, `"costroid/agent":"codex","costroid/origin":"recording"`, 1)

// TestOnlyTheStringRecordingMakesARecordedRow classifies a row by each value
// costroid/origin could hold. The string recording alone reads as a recorded
// row. Every other value, another string, another case, a number, a list or
// null, reads as a row from a developer's machine, which every reader
// refuses, so no spelling of the tag makes a row a run's own.
func TestOnlyTheStringRecordingMakesARecordedRow(t *testing.T) {
	for value, want := range map[string]policy.Kind{
		`"recording"`:         policy.RecordedRow,
		`"developer_machine"`: policy.ReceiptRow,
		`"Recording"`:         policy.ReceiptRow,
		`"recording "`:        policy.ReceiptRow,
		`["recording"]`:       policy.ReceiptRow,
		`7`:                   policy.ReceiptRow,
		`null`:                policy.ReceiptRow,
	} {
		tags := focus.Tags{focus.TagAgent: []byte(`"codex"`), policy.TagOrigin: []byte(value)}
		if got := policy.Classify(tags); got != want {
			t.Errorf("costroid/origin %s reads as kind %d, want %d", value, got, want)
		}
	}
	if got := policy.Classify(focus.Tags{focus.TagAgent: []byte(`"codex"`)}); got != policy.RunRow {
		t.Errorf("a row without the tag reads as kind %d", got)
	}
}

// TestARecordingIsReadAsARunsRowsAndSaysSo gives ReadUsage, which costroid
// policy and a preview read through, the same two rows of USD 0.4 as a run's
// and as the demo's recorded run. Both read as two rows of USD 0.8, so a
// recording is judged as a run is, and only the recording says it is one.
func TestARecordingIsReadAsARunsRowsAndSaysSo(t *testing.T) {
	for name, file := range map[string]struct {
		rows      string
		recording bool
	}{
		"a run's rows": {runRow + runRow, false},
		"a recording":  {recordedRow + recordedRow, true},
	} {
		usage, err := policy.ReadUsage(strings.NewReader(file.rows))
		if err != nil || usage.Rows != 2 || len(usage.Currencies) != 1 || usage.Currencies[0].ListCost.String() != "0.8" || usage.Currencies[0].UnattributedRows != 2 {
			t.Fatalf("%s: usage %+v, %v", name, usage, err)
		}
		if usage.Recording != file.recording {
			t.Errorf("%s: Recording reads %t", name, usage.Recording)
		}
	}
	if usage, err := policy.ReadUsage(strings.NewReader("")); err != nil || usage.Recording {
		t.Errorf("a file of no rows reads as a recording: %+v, %v", usage, err)
	}
}

// TestARecordingMixedWithOtherRowsIsRefused gives ReadUsage a recorded row
// beside a run's row and beside an estimate's, in each order: the file is
// refused on the line where the two kinds meet, and no row of it is read. A
// recording says its figures are recorded, which would be false of the rest.
func TestARecordingMixedWithOtherRowsIsRefused(t *testing.T) {
	estimate := `{"BillingCurrency":"USD","ListCost":"3","SubAccountId":null,"Tags":{"costroid/cost_source":"infrastructure"}}` + "\n"
	for name, rows := range map[string]string{
		"a run's row, then a recorded row":      runRow + recordedRow,
		"a recorded row, then a run's row":      recordedRow + runRow,
		"an estimate's row, then a recorded":    estimate + recordedRow,
		"a recorded row, then an estimate's":    recordedRow + estimate,
		"a recorded row between two run's rows": runRow + recordedRow + runRow,
	} {
		usage, err := policy.ReadUsage(strings.NewReader(rows))
		if !errors.Is(err, policy.ErrMixedRecording) || !strings.Contains(err.Error(), "rows line 2") || usage.Rows != 0 || usage.Recording {
			t.Errorf("%s: usage %+v, %v", name, usage, err)
		}
	}
}

// TestRefuseOriginRowsNamesARecordedRowAsOne holds the check every sender
// runs before it sends: a recorded row refuses the file on its line with
// ErrRecordedRow, whose words say what the row is, alone and after a run's
// row. A row from a developer's machine keeps its own refusal, and a run's
// rows pass.
func TestRefuseOriginRowsNamesARecordedRowAsOne(t *testing.T) {
	machine := strings.Replace(recordedRow, `"recording"`, `"developer_machine"`, 1)
	for name, file := range map[string]struct {
		rows string
		want error
		line string
	}{
		"a recording":                       {recordedRow + recordedRow, policy.ErrRecordedRow, "rows line 1"},
		"a recorded row after a run's row":  {runRow + recordedRow, policy.ErrRecordedRow, "rows line 2"},
		"a row from a developer's machine":  {runRow + machine, policy.ErrOriginRow, "rows line 2"},
		"a recorded row, then a machine's":  {recordedRow + machine, policy.ErrRecordedRow, "rows line 1"},
		"a machine's row, then a recording": {machine + recordedRow, policy.ErrOriginRow, "rows line 1"},
	} {
		err := policy.RefuseOriginRows([]byte(file.rows))
		if !errors.Is(err, file.want) || !strings.HasPrefix(err.Error(), file.line+": ") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := policy.RefuseOriginRows([]byte(runRow + runRow)); err != nil {
		t.Errorf("a run's rows: %v", err)
	}
	if !strings.Contains(policy.ErrRecordedRow.Error(), "the demo's recorded run") || strings.Contains(policy.ErrRecordedRow.Error(), "developer") {
		t.Errorf("the refusal does not say what the row is: %v", policy.ErrRecordedRow)
	}
}
