package main

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

// rowsOfVersion13 compiles focus-row/v0.13 with tags/v0.8 beside it, the row
// contract integration/v0.13 names, each copied and held to its SHA-256.
func rowsOfVersion13(t *testing.T) publishedContract {
	t.Helper()
	return publishedContract{
		path: "testdata/focus-row-v0.13.schema.json", sha256: "4561f3b75f9f9b79b4fc596ab2f2766a74f625dda8a97e5a49db8291d056fca0",
		beside: map[string]publishedContract{"https://raw.githubusercontent.com/Costroid/costroid-schemas/main/tags/v0.8/tags.schema.json": {
			path: "testdata/tags-v0.8.schema.json", sha256: "3605a2305b7dadf338c2fdf61b782dbb87e608cea36f7aee1abee72dfa84794e",
		}},
	}
}

// changedRun is a rows file of a run that searched the web three times and of
// the update plan, which makes an instance smaller, takes a volume away and
// leaves a NAT gateway as it is.
func changedRun(t *testing.T) string {
	t.Helper()
	rows, _ := searchedRun(t)
	if code, _, stderr := execute(t, "infra", "estimate", "--plan", goldenPlan(t, "update"), "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z", "--out", rows); code != 0 {
		t.Fatalf("infra estimate: exit %d: %s", code, stderr)
	}
	return rows
}

// TestAnEarlierPlatformGetsNoRowItDoesNotKnow sends such a file to a platform
// that states integration/v0.13. The searches' row is out and the token row of
// the request says how many there were. The rows of the size and the disk that
// the change leaves are out as well, but for the one that says the volume is
// removed. Each row that goes is a row of that version's contract, and export
// says what the batch lacks.
func TestAnEarlierPlatformGetsNoRowItDoesNotKnow(t *testing.T) {
	path := changedRun(t)
	stub := newPlatformStub(t, http.StatusAccepted, acceptedBatch)
	stub.states = speaksBefore16()
	code, stderr := exportBy(t, stub, stub.githubEnv(), "--rows", path, "--batch-id", "one")
	if code != 0 || len(stub.exports) != 1 {
		t.Fatalf("exit %d, %d exports: %s", code, len(stub.exports), stderr)
	}
	want := versionLine(contractV13) +
		"costroid: the batch leaves out the cost of 3 web searches: integration 0.13 has no row for it. The notes of the token rows count 3\n" +
		"costroid: the batch leaves out 1 row of SKUs the change stops using: integration 0.13 does not define them\n" +
		"costroid: the batch leaves costroid/sku_monthly_change out of 4 rows: integration 0.13 does not define it\n"
	if !strings.HasPrefix(stderr, want) || !strings.Contains(stderr, ", 5 rows, sha256 ") {
		t.Errorf("export says\n%s\nwant it to begin\n%s", stderr, want)
	}
	cells, err := csv.NewReader(strings.NewReader(string(stub.bodies[0]))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var meters []string
	for _, row := range cells[1:] {
		meters = append(meters, row[slices.Index(cells[0], "SkuMeter")])
	}
	if want := []string{"output", "removed", "compute", "root volume", "hours"}; !slices.Equal(meters, want) {
		t.Errorf("the batch holds %q, want %q", meters, want)
	}

	schema := rowsOfVersion13(t).compile(t)
	lines, _, _, _ := stampRows(asBefore16([]byte(readFile(t, path))).lines, runClaim{}, contractV13)
	for index, line := range strings.Split(strings.TrimSpace(string(lines)), "\n") {
		if err := breaks(t, schema, line); err != nil {
			t.Errorf("row %d breaks %s: %v", index+1, contractV13.FocusRow, err)
		}
		var row focusRowRead
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		switch index {
		case 0:
			if searches, noted := focus.WebSearchesNoted(row.ChargeDescription); !noted || searches.Count != 3 || searches.Cost().String() != "0.03" {
				t.Errorf("the token row reads %q", row.ChargeDescription)
			}
		case 1:
			if notes := focusfile.ReadNotes(row.ChargeDescription); row.Tags[focus.TagMonthlyChange] != "-4" || notes.Change.String() != "-4" || row.SkuID != "unknown" || row.PricingUnit != "Estimate" {
				t.Errorf("the volume's row reads %+v", row)
			}
		}
	}
}

type focusRowRead struct {
	ChargeDescription string            `json:"ChargeDescription"`
	SkuID             string            `json:"SkuId"`
	PricingUnit       string            `json:"PricingUnit"`
	Tags              map[string]string `json:"Tags"`
}

// TestTheRowsOfAFileThatHoldsNothingNewAreAsTheyWere reads rows with no search
// and no estimate: a version before 0.16 takes them byte for byte.
func TestTheRowsOfAFileThatHoldsNothingNewAreAsTheyWere(t *testing.T) {
	data, err := os.ReadFile(exampleRows)
	if err != nil {
		t.Fatal(err)
	}
	if earlier := asBefore16(data); string(earlier.lines) != string(data) || earlier.searches != 0 || earlier.left != 0 {
		t.Errorf("%d searches and %d rows are left out, and the rows read\n%s", earlier.searches, earlier.left, earlier.lines)
	}
}

// TestASearchNoRowCanNoteIsCounted leaves out a search whose request has no
// other row, and one whose token row's description has no room for the note.
// Export then counts the ones that no note says.
func TestASearchNoRowCanNoteIsCounted(t *testing.T) {
	row := func(request, meter, description string) string {
		return `{"SkuMeter":"` + meter + `","ConsumedQuantity":"2","ListUnitPrice":"10","ChargeDescription":"` + description + `","x_CostroidRequestKey":"` + request + `","Tags":{}}` + "\n"
	}
	earlier := asBefore16([]byte(row("alone", "web_search", "searches") + row("full", "output", strings.Repeat("a", focusfile.MaxText)) + row("full", "web_search", "searches") +
		row("room", "input_uncached", "tokens") + row("room", "output", "tokens") + row("room", "web_search", "searches")))
	if text := string(earlier.lines); earlier.searches != 6 || earlier.unsaid != 4 || strings.Contains(text, "web_search") || strings.Count(text, "tokens; web searches left out: 2, at USD 0.01 each") != 1 {
		t.Errorf("%d searches are left out, %d unsaid, and the rows read\n%s", earlier.searches, earlier.unsaid, text)
	}
}

// TestARemovedResourceIsToldFromTheRowsAfterIt reads the rows of two projects
// with a resource of one name. The first removes it and the second keeps it in
// another size, so the first keeps one row and the second loses the row of the
// size it leaves.
func TestARemovedResourceIsToldFromTheRowsAfterIt(t *testing.T) {
	row := func(project, meter, tags string) string {
		return `{"SkuMeter":"` + meter + `","Tags":{"costroid/project":"` + project + `","costroid/resource":"aws_instance.web"` + tags + `}}` + "\n"
	}
	first := `,"costroid/monthly_change":"-9"`
	earlier := asBefore16([]byte(row("one", "compute, no longer used", first) + row("one", "root volume, no longer used", "") + row("two", "compute", first) + row("two", "compute, no longer used", "")))
	text := string(earlier.lines)
	if earlier.left != 2 || strings.Count(text, `"SkuMeter":"removed"`) != 1 || strings.Count(text, `"SkuMeter":"compute"`) != 1 || strings.Contains(text, "no longer used") {
		t.Errorf("%d rows are left out, and the rest read\n%s", earlier.left, text)
	}
}
