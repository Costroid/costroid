package main

import (
	"bytes"
	"encoding/csv"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

const acceptedBatch = `{"batch_id":"903114-16873409921-1","status":"accepted"}`

// earlierRelease is the line export prints for a rows file an earlier release
// wrote.
func earlierRelease(path string) string {
	return "costroid: " + path + " holds rows an earlier release wrote, which name no request, so export sends them by integration/v0.7 or earlier\n"
}

// TestVersion10IsTheContractThatTakesRowsAsWritten holds the version export
// sends by first to the contract's own copy, and to the row contract and the
// tag set this binary's rows are held to.
func TestVersion10IsTheContractThatTakesRowsAsWritten(t *testing.T) {
	if contractV10.FocusRow != writtenRowContract || contractV10.TagSet != writtenTagSet {
		t.Errorf("version 0.10 takes %s with %s, and this binary writes %s with %s", contractV10.FocusRow, contractV10.TagSet, writtenRowContract, writtenTagSet)
	}
	schema := contractSchema(t, contractV10, "Contract")
	for _, stated := range []struct {
		contract contract
		holds    bool
	}{{contractV10, true}, {contractV07, false}} {
		body := `{"version":"` + stated.contract.Version + `","tag_set":"` + stated.contract.TagSet + `","focus_row":"` + stated.contract.FocusRow + `"}`
		if err := breaks(t, schema, body); (err == nil) != stated.holds {
			t.Errorf("%s: %v", body, err)
		}
	}
}

// TestAnEarlierPlatformGetsTheRowsItAlwaysDid sends the rows of version 0.11
// to a platform that states integration/v0.7. The batch is the earlier
// version's CSV, byte for byte, under FOCUS 1.4.
func TestAnEarlierPlatformGetsTheRowsItAlwaysDid(t *testing.T) {
	stub := newPlatformStub(t, http.StatusAccepted, acceptedBatch)
	stub.states = speaksBefore10()
	code, stderr := exportBy(t, stub, stub.githubEnv(), "--rows", exampleRows)
	if code != 0 || len(stub.exports) != 1 || !strings.HasPrefix(stderr, versionLine(contractV07)) {
		t.Fatalf("exit %d, %d exports: %s", code, len(stub.exports), stderr)
	}
	if want := withWindowedUnverified(t, earlierCSV); !bytes.Equal(stub.bodies[0], want) {
		t.Errorf("the batch is not the earlier version's CSV:\n%s", stub.bodies[0])
	}
	if got := stub.exports[0].Header.Get("Costroid-Focus-Version"); got != "1.4" {
		t.Errorf("Costroid-Focus-Version: %q", got)
	}
}

// TestRowsOfAnEarlierReleaseGoByTheVersionTheyWereWrittenFor sends a rows file
// an earlier release wrote to a platform that states integration/v0.10. That
// version requires each request's key, which no such row states, so export
// says so, never asks for v0.10, and sends the file by v0.7 as the earlier
// release did. A file that holds one such row among newer ones goes the same
// way.
func TestRowsOfAnEarlierReleaseGoByTheVersionTheyWereWrittenFor(t *testing.T) {
	first, _, _ := strings.Cut(readFile(t, earlierRows), "\n")
	_, rest, _ := strings.Cut(readFile(t, exampleRows), "\n")
	mixed := filepath.Join(t.TempDir(), "rows.jsonl")
	if err := os.WriteFile(mixed, []byte(first+"\n\n"+rest), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, rows := range []string{earlierRows, mixed} {
		stub := newPlatformStub(t, http.StatusAccepted, acceptedBatch)
		code, stderr := exportBy(t, stub, stub.githubEnv(), "--rows", rows)
		if code != 0 || len(stub.exports) != 1 || !strings.HasPrefix(stderr, earlierRelease(rows)+versionLine(contractV07)) {
			t.Fatalf("%s: exit %d, %d exports: %s", rows, code, len(stub.exports), stderr)
		}
		if want := withWindowedUnverified(t, earlierCSV); !bytes.Equal(stub.bodies[0], want) {
			t.Errorf("%s: the batch is not the earlier version's CSV:\n%s", rows, stub.bodies[0])
		}
		if len(stub.identity) != 1 {
			t.Errorf("%s: GET /identity answered %d times, want once", rows, len(stub.identity))
		}
	}
}

// TestVersion10CarriesARowAsItStands sends an estimate with a Spot price,
// beside the agent's rows, some of which name a workload. By integration/v0.10
// nothing is taken out: the batch is the rows file as focus-csv's contract
// writes it, but for the run identity each row goes with, and export names no
// tag it left out and no category it restated.
func TestVersion10CarriesARowAsItStands(t *testing.T) {
	out := agentRows(t)
	if code, _, stderr := execute(t, "infra", "estimate", "--plan", goldenPlan(t, "gce-typical"), "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z", "--out", out); code != 0 {
		t.Fatalf("infra estimate: exit %d: %s", code, stderr)
	}
	stub := newPlatformStub(t, http.StatusAccepted, acceptedBatch)
	code, stderr := exportBy(t, stub, pullRequestRun(stub), "--rows", out)
	if code != 0 || len(stub.exports) != 1 || !strings.HasPrefix(stderr, versionLine(contractV10)) {
		t.Fatalf("exit %d, %d exports: %s", code, len(stub.exports), stderr)
	}
	for _, said := range []string{"leaves", "Dynamic"} {
		if strings.Contains(stderr, said) {
			t.Errorf("export says %q:\n%s", said, stderr)
		}
	}
	var stated bytes.Buffer
	if _, err := focus.WriteCSV(&stated, strings.NewReader(readFile(t, out))); err != nil {
		t.Fatal(err)
	}
	want, err := csv.NewReader(&stated).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	got, err := csv.NewReader(bytes.NewReader(stub.bodies[0])).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	tags := slices.Index(want[0], "Tags")
	if len(got) != len(want) || !slices.Equal(got[0], want[0]) {
		t.Fatalf("%d rows under %v, want %d under %v", len(got), got[0], len(want), want[0])
	}
	dynamic, quality := 0, 0
	for i := range want[1:] {
		sent, wrote := slices.Clone(got[i+1]), slices.Clone(want[i+1])
		if slices.Contains(sent, focus.PricingDynamic) {
			dynamic++
		}
		if strings.Contains(sent[tags], focus.TagEstimateQuality) {
			quality++
		}
		sent[tags], wrote[tags] = "", ""
		if !slices.Equal(sent, wrote) {
			t.Errorf("row %d went as %v, want %v", i+1, sent, wrote)
		}
	}
	if dynamic == 0 || quality == 0 {
		t.Errorf("%d rows went as Dynamic and %d with their quality", dynamic, quality)
	}
}

// TestVersion10BindsABatchToItsAttempt sends one attempt's rows, then another
// attempt's under the same batch id, to a platform of integration/v0.10. The
// second is refused, as by v0.7, and the line says the attempt it belongs to
// is the one that restates it.
func TestVersion10BindsABatchToItsAttempt(t *testing.T) {
	p := newAttemptPlatform(t)
	p.version = contractV10
	rows := []byte(readFile(t, exampleRows))
	if code, said := p.send(t, "1", "--rows", rowsOfAttempt(t, rows, 1), "--batch-id", "nightly"); code != 0 || !strings.Contains(said, versionLine(contractV10)) {
		t.Fatalf("exit %d: %s", code, said)
	}
	other := rows[:bytes.LastIndexByte(bytes.TrimSpace(rows), '\n')+1]
	code, said := p.send(t, "2", "--rows", rowsOfAttempt(t, other, 2), "--batch-id", "nightly")
	if code != exitRejected || !strings.Contains(said, "409 EXPORT_BATCH_RUN_BOUND. The batch holds token_verified rows, so it belongs to the run and the attempt that sent it") {
		t.Errorf("exit %d: %s", code, said)
	}
	if stored := p.stored(); stored != 11 {
		t.Errorf("the platform holds %d rows, want the first attempt's 11", stored)
	}
}

// TestExportSaysTheRowsAreHeldAsAnotherBatch reads the refusal version 0.8
// adds, of bytes the platform holds already under another batch id. Nothing
// was stored and the rows count once, so the line says which id to use and
// export exits 1.
func TestExportSaysTheRowsAreHeldAsAnotherBatch(t *testing.T) {
	stub := newPlatformStub(t, http.StatusConflict, `{"error":{"code":"EXPORT_BATCH_HELD_ELSEWHERE","message":"These rows are held already, as batch 903114-16873409921-1. Send them again under that batch id."}}`)
	code, stdout, stderr := stub.export(t, stub.githubEnv())
	want := "costroid: Costroid Platform refused batch 903114-16873409921-1: 409 EXPORT_BATCH_HELD_ELSEWHERE. The platform holds these rows already, as another batch, so they count once and sending them again needs that batch's id. Nothing was stored, and " + exampleRows + " is kept\n"
	if code != exitRejected || stdout != "" || stderr != want {
		t.Errorf("exit %d, stdout %q, stderr %q, want %q", code, stdout, stderr, want)
	}
}
