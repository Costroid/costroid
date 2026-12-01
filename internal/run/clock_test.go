package run

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	catalogdata "github.com/Costroid/costroid/catalog"
	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/focus"
)

// pricedOn is the moment the tests' clock starts at: a day on which the
// embedded sheets price every model these tests run at its own rows. A run
// the tests start is priced on this day, whatever day they run.
var pricedOn = time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)

// clockShiftVariable hands the tests' clock to a fake agent, as nanoseconds
// behind the wall clock, so a line the agent dates reads the same clock as
// the run that reads it.
const clockShiftVariable = "COSTROID_TEST_CLOCK_SHIFT_NS"

// clockShift is how far the tests' clock stands behind the wall clock. A fake
// agent takes the shift of the test that started it.
var clockShift = func() time.Duration {
	if stated, err := strconv.ParseInt(os.Getenv(clockShiftVariable), 10, 64); err == nil {
		return time.Duration(stated)
	}
	return time.Since(pricedOn)
}()

// testClock is the tests' clock: pricedOn when the test binary started, and
// moving on in step with the wall clock, so a span a test times is real.
func testClock() time.Time {
	return time.Now().Add(-clockShift)
}

// startedOn is the UTC day the test binary started.
var startedOn = time.Now().UTC().Format(time.DateOnly)

// pinned is the embedded catalog with every row ended on the day the test
// binary started. On any earlier day it prices as the embedded catalog does.
// On the day the tests run, or later, no row holds, not even a fallback, so a
// test that prices at the wall clock fails with no price in place of passing
// or failing by the calendar.
func pinned(t *testing.T) *catalog.Catalog {
	t.Helper()
	c, err := pinnedOnce()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// pinnedOnce builds that catalog once for the test binary. A parsed catalog
// is only read, so every test shares it.
var pinnedOnce = sync.OnceValues(func() (*catalog.Catalog, error) {
	return endRelease(func(_ string, data []byte) []byte { return data })
})

// endedRelease reads the embedded release, passes each sheet through edit,
// ends every row on the day the test binary started and parses the result.
func endedRelease(t *testing.T, edit func(name string, data []byte) []byte) *catalog.Catalog {
	t.Helper()
	c, err := endRelease(edit)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func endRelease(edit func(name string, data []byte) []byte) (*catalog.Catalog, error) {
	release := fstest.MapFS{}
	err := fs.WalkDir(catalogdata.Sheets, catalogdata.Version, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".json" {
			return err
		}
		data, err := fs.ReadFile(catalogdata.Sheets, path)
		if err != nil {
			return err
		}
		ended, err := endEveryRow(edit(filepath.Base(path), data), startedOn)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		release[filepath.Base(path)] = &fstest.MapFile{Data: ended}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return catalog.Parse(catalogdata.Version, release)
}

// endEveryRow ends each row of a sheet on day at the latest: a row that ends
// earlier keeps its own end.
func endEveryRow(data []byte, day string) ([]byte, error) {
	var sheet map[string]json.RawMessage
	if err := json.Unmarshal(data, &sheet); err != nil {
		return nil, err
	}
	var rows []map[string]any
	if err := json.Unmarshal(sheet["rows"], &rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		if end, ok := row["EffectiveEnd"].(string); !ok || end > day {
			row["EffectiveEnd"] = day
		}
	}
	ended, err := json.Marshal(rows)
	if err != nil {
		return nil, err
	}
	sheet["rows"] = ended
	return json.Marshal(sheet)
}

// TestTheTestsCatalogPricesNothingOnTheDayTheTestsRun holds the catalog every
// run in these tests prices with. On the tests' own day it answers as the
// embedded catalog does. At the wall clock it holds no price, not even the
// fallback, so a test that prices a run at the wall clock fails the day it is
// written, never on the day a sheet's price ends.
func TestTheTestsCatalogPricesNothingOnTheDayTheTestsRun(t *testing.T) {
	embedded, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	tests := pinned(t)
	for _, query := range []catalog.Query{
		{Provider: "openai", Model: "gpt-5.6-sol", Class: focus.Output, ServiceTier: catalog.TierStandard, Region: catalog.RegionGlobal, ContextInputTokens: 1},
		{Provider: "openai", Model: "gpt-5-nano", Class: focus.InputUncached, ServiceTier: catalog.TierStandard, Region: catalog.RegionGlobal},
		{Provider: "anthropic", Model: "claude-haiku-5-5", Class: focus.CacheRead, ServiceTier: catalog.TierStandard, Region: catalog.RegionGlobal},
		{Provider: "openai", Model: "unknown", Class: focus.Output, ServiceTier: catalog.TierStandard, Region: catalog.RegionGlobal},
	} {
		query.At = testClock()
		want, err := embedded.Lookup(query)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := tests.Lookup(query); err != nil || got.SkuPriceID != want.SkuPriceID || got.ListUnitPrice.Cmp(want.ListUnitPrice) != 0 {
			t.Errorf("%s %s on %s: %s %s, %v; the embedded catalog answers %s %s", query.Model, query.Class, query.At.Format(time.DateOnly), got.SkuPriceID, got.ListUnitPrice, err, want.SkuPriceID, want.ListUnitPrice)
		}
		query.At = time.Now()
		if got, err := tests.Lookup(query); !errors.Is(err, catalog.ErrNoPrice) {
			t.Errorf("%s %s at the wall clock: %s, %v; want no price", query.Model, query.Class, got.SkuPriceID, err)
		}
	}
}
