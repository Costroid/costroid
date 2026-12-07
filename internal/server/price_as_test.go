package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focus"
)

// mappedRow is a row as costroid run writes it for model, a name the
// repository's prices.models prices as claude-haiku-5-5: its SkuId and
// SkuPriceId name claude-haiku-5-5, its description is description, and its
// costroid/model names model.
func mappedRow(model, description string) map[string]any {
	r := row("req-1", focus.Output, 1000000)
	r["SkuId"] = "anthropic/claude-haiku-5-5/output"
	r["SkuPriceId"] = "anthropic:claude-haiku-5-5:global:standard:to-100000:output"
	r["ChargeDescription"] = description
	tags(r)[focus.TagModel] = model
	return r
}

// TestServePricesAMappedRowAsItsSkuId sends a row of corp-haiku, which
// prices.models priced as claude-haiku-5-5, and the row of claude-haiku-5-5
// itself. The ledger prices the mapped row from its SkuId, as it prices any
// row, at the same amount, USD 0.5 for 1000000 output tokens, stores its
// costroid/model as stated, so the reported name is kept, and its
// description states the mapping. No statement reaches serve.
func TestServePricesAMappedRowAsItsSkuId(t *testing.T) {
	stored := map[string]focus.Row{}
	for model, description := range map[string]string{
		"corp-haiku":       "claude-haiku-5-5 output tokens; " + focus.MappedNote("claude-haiku-5-5"),
		"claude-haiku-5-5": "claude-haiku-5-5 output tokens",
	} {
		w, ledger := memoryWorld(t)
		w.rows(w.token(), lines(t, mappedRow(model, description))).want(t, http.StatusOK)
		stored[model] = ledger.only(t, tenantA).Row
	}
	mapped, own := stored["corp-haiku"], stored["claude-haiku-5-5"]
	if mapped.ListCost.Cmp(own.ListCost) != 0 || mapped.ListCost.String() != "0.5" {
		t.Errorf("the mapped row costs USD %s, the row of claude-haiku-5-5 USD %s", mapped.ListCost, own.ListCost)
	}
	if mapped.SkuID != "anthropic/claude-haiku-5-5/output" || mapped.SkuPriceID != own.SkuPriceID {
		t.Errorf("the mapped row is stored as %s, %s", mapped.SkuID, mapped.SkuPriceID)
	}
	if mapped.Tags[focus.TagModel] != "corp-haiku" || own.Tags[focus.TagModel] != "claude-haiku-5-5" {
		t.Errorf("costroid/model reads %q and %q", mapped.Tags[focus.TagModel], own.Tags[focus.TagModel])
	}
	if model, noted := focus.MappedNoted(mapped.ChargeDescription); !noted || model != "claude-haiku-5-5" {
		t.Errorf("the mapped row's description reads %q", mapped.ChargeDescription)
	}
	if _, noted := focus.MappedNoted(own.ChargeDescription); noted {
		t.Errorf("the row of claude-haiku-5-5 states a mapping: %q", own.ChargeDescription)
	}
}

// refusedAsDisagreeing sends one row and holds that the ledger refuses it as
// a row whose costroid/model disagrees with its SkuId, and stores nothing.
func refusedAsDisagreeing(t *testing.T, name string, r map[string]any) {
	t.Helper()
	w, ledger := memoryWorld(t)
	answer := w.rows(w.token(), lines(t, r))
	if answer.status != http.StatusUnprocessableEntity || !strings.Contains(string(answer.body), "costroid/model disagrees with SkuId") || len(ledger.stored(t, tenantA)) != 0 {
		t.Errorf("%s: status %d, %s", name, answer.status, answer.body)
	}
}

// TestServeRefusesARowWhoseModelTagDiffersWithNoMappingStated sends rows whose
// costroid/model names another model than the SkuId, and whose description
// states no mapping in the run's form: none, no description, other words,
// the note inside another note, and two notes. Each is refused as a row whose
// tag disagrees with its SkuId always was.
func TestServeRefusesARowWhoseModelTagDiffersWithNoMappingStated(t *testing.T) {
	note := focus.MappedNote("claude-haiku-5-5")
	for name, description := range map[string]string{
		"no note":           "claude-haiku-5-5 output tokens",
		"no description":    "",
		"other words":       "claude-haiku-5-5 output tokens; priced as claude-haiku-5-5 by costroid.yml",
		"inside a note":     "claude-haiku-5-5 output tokens; " + note + " for this run",
		"two mapping notes": "claude-haiku-5-5 output tokens; " + note + "; " + focus.MappedNote("claude-opus-5-5"),
	} {
		refusedAsDisagreeing(t, name, mappedRow("corp-haiku", description))
	}
}

// TestServeRefusesAMappingNoteThatNamesAnotherModelThanTheSkuId sends a row
// whose description states the mapping in the run's form, to another model
// than the one its SkuId names. It is refused, and so is a mapped row whose
// reported name the tag set's pattern does not take.
func TestServeRefusesAMappingNoteThatNamesAnotherModelThanTheSkuId(t *testing.T) {
	refusedAsDisagreeing(t, "another model", mappedRow("corp-haiku", "claude-haiku-5-5 output tokens; "+focus.MappedNote("claude-opus-5-5")))
	refusedAsDisagreeing(t, "a name with a +", mappedRow("corp+haiku", "claude-haiku-5-5 output tokens; "+focus.MappedNote("claude-haiku-5-5")))
}
