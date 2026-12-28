package catalog

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	catalogdata "github.com/Costroid/costroid/catalog"
)

// TestPricesReadIsTheDayOfTheEmbeddedSheets reads the day of each release the
// binary carries from its sheets, and none for a release it does not carry.
func TestPricesReadIsTheDayOfTheEmbeddedSheets(t *testing.T) {
	for version, want := range map[string]string{"0.1.0": "2026-11-01", "0.2.0": "2026-11-07", "0.3.0": "2026-11-08", "0.4.1": "2026-11-12", "0.4.2": "2026-11-14", "0.4.3": "2026-11-21", "0.4.4": "2026-12-01", "0.4.5": "2026-12-02", "0.4.6": "2026-12-06", "0.4.8": "2026-12-21", "0.4.9": "2026-12-23"} {
		if day, known := PricesRead(version); !known || day != want {
			t.Errorf("release %s: %q, %t, want %s", version, day, known, want)
		}
	}
	if _, known := PricesRead(catalogdata.Version); !known {
		t.Errorf("the pinned release %s has no day", catalogdata.Version)
	}
	for _, version := range []string{"", "9.9.9", ".", "0.3.0/anthropic-2026-11-08.json"} {
		if day, known := PricesRead(version); known {
			t.Errorf("release %q reads %s", version, day)
		}
	}
	entries, err := catalogdata.Sheets.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if _, err := releaseDay(catalogdata.Sheets, entry.Name()); err != nil {
			t.Error(err)
		}
	}
}

func dated(date string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(`{"Provider":"p","SheetDate":"` + date + `","rows":[]}`)}
}

// TestPricesReadStatesTheOldestSheetOfARelease takes the oldest day when the
// sheets of one release state different days, and refuses a day it cannot
// read rather than guess one.
func TestPricesReadStatesTheOldestSheetOfARelease(t *testing.T) {
	sheets := fstest.MapFS{
		"1.0.0/a.json": dated("2026-11-08"),
		"1.0.0/b.json": dated("2026-10-30"),
		"1.0.0/c.json": dated("2026-11-09"),
		"1.0.0/SUMS":   {Data: []byte("not a sheet")},
		"1.1.0/a.json": dated("2026-11-12"),
		"notes.md":     {Data: []byte("not a release")},
	}
	for version, want := range map[string]string{"1.0.0": "2026-10-30", "1.1.0": "2026-11-12"} {
		if day, err := releaseDay(sheets, version); err != nil || day != want {
			t.Errorf("release %s: %q, %v, want %s", version, day, err, want)
		}
	}
	if day, err := releaseDay(sheets, "notes.md"); err == nil {
		t.Errorf("a file read as a release of %s", day)
	}
	for name, release := range map[string]fstest.MapFS{
		"a date that is no day": {"1.0.0/a.json": dated("2026-11-31")},
		"no date":               {"1.0.0/a.json": {Data: []byte(`{"Provider":"p","rows":[]}`)}},
		"not JSON":              {"1.0.0/a.json": {Data: []byte("{")}},
		"no sheet":              {"1.0.0/SUMS": {Data: []byte("x")}},
	} {
		if day, err := releaseDay(release, "1.0.0"); err == nil {
			t.Errorf("%s: read as %s", name, day)
		}
	}
}

// opened counts the files of each release that were read.
type opened struct {
	fs.FS
	files map[string]int
}

func (o opened) Open(name string) (fs.File, error) {
	if release, _, inside := strings.Cut(name, "/"); inside {
		o.files[release]++
	}
	return o.FS.Open(name)
}

// TestTheDayOfAReleaseReadsNoOtherRelease holds that costroid --version does
// not take longer with each release of the catalog the binary carries.
func TestTheDayOfAReleaseReadsNoOtherRelease(t *testing.T) {
	sheets := opened{catalogdata.Sheets, map[string]int{}}
	if _, err := releaseDay(sheets, catalogdata.Version); err != nil {
		t.Fatal(err)
	}
	if sheets.files[catalogdata.Version] == 0 || len(sheets.files) != 1 {
		t.Errorf("files read, by release: %v, want those of %s alone", sheets.files, catalogdata.Version)
	}
}
