package main

import (
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/prices/google"
	"github.com/Costroid/costroid/internal/prices/google/googletest"
)

// TestTheGoogleKeyReachesNoOutput builds Google prices with a key-shaped
// value from the environment, prices a plan from them and writes its rows:
// the API is asked with the key in its header, and the key is in no line
// of either command's output, no file of the bundle and no row or note.
func TestTheGoogleKeyReachesNoOutput(t *testing.T) {
	api := estimatetest.CatalogAPI(t)
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	t.Setenv(google.KeyVariable, googletest.Key)
	plan := goldenPlan(t, "gce-typical")
	t.Chdir(t.TempDir())
	code, buildOut, buildErr := execute(t, "prices", "build", "--provider", "google", "--region", "europe-west3", "--service", "Compute Engine",
		"--out", "prices", "--price-list", server.URL)
	if code != 0 {
		t.Fatalf("build: exit %d: %s", code, buildErr)
	}
	if len(api.Keys) == 0 {
		t.Fatal("the build asked the API nothing")
	}
	for n, key := range api.Keys {
		if key != googletest.Key || strings.Contains(api.Queries[n], googletest.Key) {
			t.Fatalf("request %d carried the key header %q and the query %q", n+1, key, api.Queries[n])
		}
	}
	code, estimateOut, estimateErr := execute(t, "infra", "estimate", "--plan", plan, "--prices", "prices", "--out", "rows.jsonl")
	if code != 0 {
		t.Fatalf("estimate: exit %d: %s", code, estimateErr)
	}
	if !strings.Contains(readFile(t, "rows.jsonl"), `"ServiceProviderName":"Google Cloud"`) {
		t.Fatal("the rows hold no Google price")
	}
	texts := map[string]string{"build stdout": buildOut, "build stderr": buildErr, "estimate stdout": estimateOut, "estimate stderr": estimateErr}
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		texts[path] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(texts) < 8 {
		t.Fatalf("only %d outputs were read", len(texts))
	}
	for name, text := range texts {
		if strings.Contains(text, googletest.Key) || strings.Contains(text, googletest.Key[:20]) {
			t.Errorf("%s holds the key", name)
		}
	}
}

// TestAGoogleLookupSetsSpotPricesAside looks up the one SKU group that holds
// f1-micro's on-demand and Spot prices: the Spot price is left out and the
// answer says how to ask for it, by Google's own attribute names, and a
// lookup that names usageType gets it.
func TestAGoogleLookupSetsSpotPricesAside(t *testing.T) {
	server := httptest.NewServer(estimatetest.CatalogAPI(t))
	t.Cleanup(server.Close)
	t.Setenv(google.KeyVariable, googletest.Key)
	t.Chdir(t.TempDir())
	if code, _, stderr := execute(t, "prices", "build", "--provider", "google", "--region", "europe-west3", "--service", "Compute Engine",
		"--out", "prices", "--price-list", server.URL); code != 0 {
		t.Fatalf("build: exit %d: %s", code, stderr)
	}
	lookup := []string{"prices", "lookup", "--provider", "google", "--service", "Compute Engine", "--region", "europe-west3", "--where", "resourceGroup=F1Micro"}
	code, stdout, stderr := execute(t, append(lookup, "prices")...)
	if code != 0 || !strings.Contains(stdout, "Micro Instance with burstable CPU running in Frankfurt") ||
		!strings.Contains(stdout, "\nleft out: 1 Spot price matches and is left out: name usageType or description with --where to ask for it\n") {
		t.Fatalf("exit %d: %s%s", code, stdout, stderr)
	}
	code, stdout, stderr = execute(t, append(lookup, "--where", "usageType=Preemptible", "prices")...)
	if code != 0 || !strings.Contains(stdout, "Spot Preemptible Micro Instance with burstable CPU running in Frankfurt") || strings.Contains(stdout, "left out:") {
		t.Fatalf("with usageType: exit %d: %s%s", code, stdout, stderr)
	}
}

// TestAGoogleBuildWithNoKeySaysWhatItNeeds refuses --provider google when
// COSTROID_GCP_API_KEY is not set, with the sentence that names it, and
// asks no server anything.
func TestAGoogleBuildWithNoKeySaysWhatItNeeds(t *testing.T) {
	api := estimatetest.CatalogAPI(t)
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	t.Setenv(google.KeyVariable, "")
	t.Chdir(t.TempDir())
	code, _, stderr := execute(t, "prices", "build", "--provider", "google", "--region", "europe-west3", "--out", "prices", "--price-list", server.URL)
	if code != exitUsage || !strings.Contains(stderr, google.NeedsKey) || len(api.Keys) != 0 {
		t.Errorf("exit %d after %d requests: %s", code, len(api.Keys), stderr)
	}
}
