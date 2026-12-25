package copilot_test

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/focus"
)

// loadedCatalog parses the embedded catalog once for the test binary.
var loadedCatalog = sync.OnceValues(catalog.Load)

// TestACopilotRecordOfAMappedNameWritesRows runs the stand-in under costroid
// run on the recorded session with every request on corp-haiku, a name whose
// start names no provider with a sheet, in records that do not say who served
// them. Without an entry the requests write no row and the watch cannot count
// them. With prices.models naming claude-haiku-5-5, each request writes its
// rows at that model's prices, the same amount as the session on
// claude-haiku-5-5 itself, the rows keep corp-haiku, and the run keeps the
// grade wrapper-watchdog.
func TestACopilotRecordOfAMappedNameWritesRows(t *testing.T) {
	served := func(model string) string {
		return writeEvents(t, editedEvents(t, func(events []line) {
			for i := range ofType(events, "session.usage_record") {
				renameRecord(t, events, i, model)
			}
		}))
	}
	prices, err := loadedCatalog()
	if err != nil {
		t.Fatal(err)
	}
	names, problems := prices.Names([]catalog.Entry{{Name: "corp-haiku", PriceAs: "anthropic/claude-haiku-5-5"}})
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	unmapped, none, err := runFakeOn(t, "copilot", "", "1", "0.05", served("corp-haiku"))
	if err != nil {
		t.Fatalf("the run failed: %v", err)
	}
	if len(none) != 0 || unmapped.Enforcement.Grade != adapter.GradeNone {
		t.Errorf("without an entry the run wrote %d rows at %s", len(none), unmapped.Enforcement.Grade)
	}
	mapped, rows, err := runFakeNamed(t, "copilot", "", "1", "0.05", served("corp-haiku"), names)
	if err != nil {
		t.Fatalf("the run failed: %v", err)
	}
	_, original, err := runFakeOn(t, "copilot", "", "1", "0.05", served("claude-haiku-5-5"))
	if err != nil {
		t.Fatalf("the run failed: %v", err)
	}
	if len(rows) == 0 || len(rows) != len(original) || listTotal(t, rows).Cmp(listTotal(t, original)) != 0 {
		t.Errorf("the mapped run wrote %d rows at USD %s, the run on claude-haiku-5-5 %d at USD %s", len(rows), listTotal(t, rows), len(original), listTotal(t, original))
	}
	if mapped.Enforcement.Grade != adapter.GradeWrapperWatchdog {
		t.Errorf("the mapped run earned %s", mapped.Enforcement.Grade)
	}
	for _, r := range rows {
		if r.Tags[focus.TagModel] != "corp-haiku" || !slices.Contains(strings.Split(r.ChargeDescription, "; "), "priced as claude-haiku-5-5 by prices.models in costroid.yml") {
			t.Errorf("a row reads %q: %q", r.Tags[focus.TagModel], r.ChargeDescription)
		}
	}
}
