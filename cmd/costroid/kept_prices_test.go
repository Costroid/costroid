package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

// keptUnder points the user's cache at an empty directory, on every system
// os.UserCacheDir reads, and answers where estimates keep prices in it.
func keptUnder(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for name, value := range map[string]string{"HOME": home, "XDG_CACHE_HOME": filepath.Join(home, ".cache"), "LocalAppData": home} {
		t.Setenv(name, value)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(cache, "costroid", "prices")
}

// names lists what stands in a directory that may not be there.
func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var found []string
	for _, entry := range entries {
		found = append(found, entry.Name())
	}
	return found
}

// TestAnEstimateBuildsItsPricesAndKeepsThemForTheDay runs infra estimate with
// no --prices over four days. The first run builds and prints what a build
// and an estimate of its prices print. The second reads what the first kept
// and asks no price list, as infra usage does. The next day builds again. On
// the third the list does not answer, so the day before stands in, with a
// warning. A week later nothing does.
func TestAnEstimateBuildsItsPricesAndKeepsThemForTheDay(t *testing.T) {
	kept := keptUnder(t)
	var asked atomic.Int64
	var down atomic.Bool
	list := estimatetest.PriceList(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if down.Load() {
			http.Error(w, "down", http.StatusNotFound)
			return
		}
		list.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	t.Setenv(priceListVariable, server.URL)
	plan := goldenPlan(t, "lb-typical")
	t.Chdir(t.TempDir())
	if code, _, stderr := execute(t, "prices", "build", "--for-plan", plan, "--out", "prices", "--price-list", server.URL); code != 0 {
		t.Fatalf("build: exit %d: %s", code, stderr)
	}

	estimateOn := func(day string) (string, string, error) {
		t.Helper()
		at, err := time.Parse(time.RFC3339, day+"T12:00:00Z")
		if err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		err = infraEstimate(context.Background(), []string{"--plan", plan, "--at", "2026-12-15T12:00:00Z"}, func() time.Time { return at }, &stdout, &stderr)
		return stdout.String(), stderr.String(), err
	}
	asked.Store(0)
	first, stderr, err := estimateOn("2026-12-15")
	if err != nil {
		t.Fatalf("%v: %s", err, stderr)
	}
	stands := names(t, kept)
	if len(stands) != 1 || !regexp.MustCompile(`^costroid-prices-v1-.+-[0-9a-f]{16}-2026-12-15$`).MatchString(stands[0]) {
		t.Fatalf("the first run keeps %q", stands)
	}
	dir := filepath.Join(kept, stands[0])
	if !strings.Contains(first, "a month for 2026-12") || strings.Contains(stderr, "unsigned") ||
		!strings.Contains(stderr, "costroid: no --prices is given, so the prices the plan needs are built now from the providers' price lists\n") ||
		!strings.Contains(stderr, " and kept for the day in "+dir+"\n") || asked.Load() == 0 {
		t.Errorf("the first run asked the list %d times and printed:\n%s\n%s", asked.Load(), first, stderr)
	}
	if !strings.Contains(first, "costroid infra usage --plan "+plan+" writes a usage file") {
		t.Errorf("the advice names a price directory:\n%s", first)
	}
	_, table, _ := execute(t, "infra", "estimate", "--plan", plan, "--prices", "prices", "--at", "2026-12-15T12:00:00Z")
	figures := func(text string) string {
		text, _, _ = strings.Cut(text, "costroid infra usage")
		return text
	}
	if figures(table) != figures(first) {
		t.Errorf("without --prices:\n%s\nfrom a build:\n%s", first, table)
	}

	asked.Store(0)
	again, stderr, err := estimateOn("2026-12-15")
	if err != nil || again != first || asked.Load() != 0 || !strings.Contains(stderr, "costroid: reading the prices built for this plan today, kept in "+dir+"\n") {
		t.Errorf("the second run, %v, asked the list %d times:\n%s\n%s", err, asked.Load(), again, stderr)
	}
	var usage bytes.Buffer
	if err := infraUsageFile(t.Context(), []string{"--plan", plan}, func() time.Time { return time.Date(2026, 12, 15, 13, 0, 0, 0, time.UTC) }, &usage, &usage); err != nil {
		t.Fatal(err)
	}
	if written := readFile(t, defaultUsageFile); asked.Load() != 0 || !strings.Contains(usage.String(), "kept in "+dir) || !strings.Contains(written, "at USD ") {
		t.Errorf("the usage file states no price of the day:\n%s\n%s", usage.String(), written)
	}
	if err := os.Remove(defaultUsageFile); err != nil {
		t.Fatal(err)
	}

	// What stands beside the prices and is not theirs stays.
	for _, name := range []string{"notes-2026-01-01", "costroid-prices-v1-old-00-2026-12-01", "costroid-prices-v1-old-00-2026-12-10", stagingPrefix + "killed"} {
		if err := os.MkdirAll(filepath.Join(kept, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	week := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(kept, stagingPrefix+"killed"), week, week); err != nil {
		t.Fatal(err)
	}
	if _, stderr, err := estimateOn("2026-12-16"); err != nil || !strings.Contains(stderr, "and kept for the day in ") {
		t.Errorf("the next day: %v\n%s", err, stderr)
	}
	key := strings.TrimSuffix(stands[0], "-2026-12-15")
	want := []string{key + "-2026-12-15", key + "-2026-12-16", "costroid-prices-v1-old-00-2026-12-10", "notes-2026-01-01"}
	slices.Sort(want)
	if got := names(t, kept); !slices.Equal(got, want) {
		t.Errorf("the cache holds %q, want %q", got, want)
	}

	down.Store(true)
	late, stderr, err := estimateOn("2026-12-17")
	if err != nil || late != first || !strings.Contains(stderr, "costroid: warning: the prices could not be built: ") ||
		!strings.Contains(stderr, ". The estimate reads those built on 2026-12-16, kept in "+filepath.Join(kept, key+"-2026-12-16")+"\n") {
		t.Errorf("with the list down: %v\n%s\n%s", err, late, stderr)
	}
	if _, _, err := estimateOn("2026-12-24"); err == nil || !strings.HasPrefix(err.Error(), "the prices the plan needs could not be built: ") {
		t.Errorf("a week later with the list down: %v", err)
	}
	if got := names(t, kept); !slices.Equal(got, want) {
		t.Errorf("a build that failed left %q, want %q", got, want)
	}
}

// TestAnEstimateWithNoPricesNamedSaysWhatItLacks runs infra estimate with no
// --prices where it can build nothing: a trust key with no bundle to check, a
// system that names no cache, and a mirror that is no address.
func TestAnEstimateWithNoPricesNamedSaysWhatItLacks(t *testing.T) {
	kept := keptUnder(t)
	plan := goldenPlan(t, "lb-typical")
	t.Chdir(t.TempDir())
	if code, _, stderr := execute(t, "infra", "estimate", "--plan", plan, "--trust-key", "ours.pub"); code != exitUsage || !strings.Contains(stderr, "--trust-key checks a bundle someone signed, so it needs --prices") {
		t.Errorf("a trust key: exit %d: %s", code, stderr)
	}
	t.Setenv(priceListVariable, "prices.example.com")
	if code, _, stderr := execute(t, "infra", "estimate", "--plan", plan); code != exitFailure || !strings.Contains(stderr, priceListVariable+": ") || !strings.Contains(stderr, "is an http or https URL") {
		t.Errorf("a mirror with no scheme: exit %d: %s", code, stderr)
	}
	for _, name := range []string{"HOME", "XDG_CACHE_HOME", "LocalAppData"} {
		t.Setenv(name, "")
	}
	if code, _, stderr := execute(t, "infra", "estimate", "--plan", plan); code != exitFailure || !strings.Contains(stderr, "have no place to be kept: ") {
		t.Errorf("no cache directory: exit %d: %s", code, stderr)
	}
	if got := names(t, kept); len(got) != 0 {
		t.Errorf("the cache holds %q", got)
	}
}
