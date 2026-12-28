package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sync"
	"time"

	catalogdata "github.com/Costroid/costroid/catalog"
)

// PricesRead is the day the prices of a release the binary carries were read,
// as YYYY-MM-DD: the date its sheets state, and the oldest one when its sheets
// state several. It is false for a release the binary does not carry. It reads
// that release alone, so a further release in the binary does not slow it.
func PricesRead(version string) (string, bool) {
	if day, read := daysRead.Load(version); read {
		return day.(string), true
	}
	day, err := releaseDay(catalogdata.Sheets, version)
	if err != nil {
		return "", false
	}
	daysRead.Store(version, day)
	return day, true
}

// daysRead holds the day of each embedded release that PricesRead has read,
// by its version. It never holds a release the binary does not carry.
var daysRead sync.Map

// releaseDay reads the day of the release that a directory in sheets is named
// for.
func releaseDay(sheets fs.FS, version string) (string, error) {
	entries, err := fs.ReadDir(sheets, ".")
	if err != nil {
		return "", fmt.Errorf("catalog: list releases: %w", err)
	}
	if !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.IsDir() && e.Name() == version }) {
		return "", fmt.Errorf("catalog: no release %q", version)
	}
	release, err := fs.Sub(sheets, version)
	if err != nil {
		return "", fmt.Errorf("catalog: open release %s: %w", version, err)
	}
	day, err := oldestSheetDate(release)
	if err != nil {
		return "", fmt.Errorf("catalog: release %s: %w", version, err)
	}
	return day, nil
}

// oldestSheetDate is the oldest SheetDate of a release's sheets. A sheet
// whose date is not a calendar day is refused, so no day is ever guessed.
func oldestSheetDate(release fs.FS) (string, error) {
	names, err := fs.Glob(release, "*.json")
	if err != nil {
		return "", fmt.Errorf("list sheets: %w", err)
	}
	oldest := ""
	for _, name := range names {
		data, err := fs.ReadFile(release, name)
		if err != nil {
			return "", fmt.Errorf("read %s: %w", name, err)
		}
		var dated struct {
			SheetDate string `json:"SheetDate"`
		}
		if err := json.Unmarshal(data, &dated); err != nil {
			return "", fmt.Errorf("parse %s: %w", name, err)
		}
		if _, err := time.Parse(dayLayout, dated.SheetDate); err != nil {
			return "", fmt.Errorf("%s: SheetDate %q is not a calendar day", name, dated.SheetDate)
		}
		if oldest == "" || dated.SheetDate < oldest {
			oldest = dated.SheetDate
		}
	}
	if oldest == "" {
		return "", errors.New("no sheet")
	}
	return oldest, nil
}
