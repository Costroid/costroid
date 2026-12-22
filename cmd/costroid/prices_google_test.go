package main

import (
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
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

// TestAGooglePlanWithNoKeyIsNamedAndExitsZero builds the prices of a plan of
// Google resources alone with COSTROID_GCP_API_KEY unset, and estimates it:
// the build asks no server, says once what the key is, writes a bundle that
// names what it set aside and exits 0; the estimate names each resource as
// not priced for the key, adds no row, leaves the note that the key was not
// set and exits 0. No line names AWS.
func TestAGooglePlanWithNoKeyIsNamedAndExitsZero(t *testing.T) {
	api := estimatetest.CatalogAPI(t)
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	t.Setenv(google.KeyVariable, "")
	plan := goldenPlan(t, "gce-typical")
	t.Chdir(t.TempDir())
	code, stdout, stderr := execute(t, "prices", "build", "--for-plan", plan, "--at", "2026-12-15T12:00:00Z", "--out", "prices", "--price-list", "google="+server.URL)
	if code != 0 || strings.Count(stderr, google.NeedsKey) != 1 || len(api.Keys) != 0 || strings.Contains(stdout+stderr, "AWS") {
		t.Fatalf("build: exit %d after %d requests: %s%s", code, len(api.Keys), stdout, stderr)
	}
	if !strings.Contains(stdout, "google  Compute Engine  europe-west3  -  set aside: the prices need an API key") {
		t.Errorf("the build does not say what it set aside:\n%s", stdout)
	}
	code, _, stderr = execute(t, "infra", "estimate", "--plan", plan, "--prices", "prices", "--at", "2026-12-15T12:00:00Z", "--out", "rows.jsonl")
	if code != 0 || strings.Contains(stderr, "AWS") {
		t.Fatalf("estimate: exit %d: %s", code, stderr)
	}
	if data, err := os.ReadFile("rows.jsonl"); err == nil && len(data) > 0 {
		t.Errorf("rows were written:\n%s", data)
	}
	note, err := focusfile.ParseEstimateNote([]byte(readFile(t, estimateNotePath("rows.jsonl"))))
	if err != nil || note.Reason != focusfile.ReasonPriceKeyNotSet {
		t.Errorf("the note is %+v, %v", note, err)
	}
	for _, address := range []string{"google_compute_instance.app", "google_compute_instance.worker", "google_compute_region_instance_group_manager.web"} {
		if line := " resources are not priced: " + google.NeedsKey + ". The resources are "; !strings.Contains(stderr, line) || !strings.Contains(stderr, " "+address) {
			t.Errorf("stderr lacks %q:\n%s", line, stderr)
		}
	}
	if line := "costroid: the infrastructure estimate is not available: " + note.Sentence() + ". No rows were added to rows.jsonl\n"; !strings.Contains(stderr, line) {
		t.Errorf("stderr lacks %q:\n%s", line, stderr)
	}
}

// TestABundleBuiltWithoutTheKeyIsNotTheOneARunWithTheKeyReads asks for the
// cache key of a plan with Google resources with COSTROID_GCP_API_KEY unset
// and set to two values: the key of a run without it differs from that of a
// run with it, so a bundle built without the key is never the one the cache
// gives a later run that has it, and the key itself changes nothing and is
// in no line. A plan of AWS's resources alone keeps one cache key.
func TestABundleBuiltWithoutTheKeyIsNotTheOneARunWithTheKeyReads(t *testing.T) {
	keys := map[string]map[string]string{}
	for _, golden := range []string{"gce-minimal", "minimal"} {
		keys[golden] = map[string]string{}
		for _, key := range []string{"", googletest.Key, googletest.Key + "-other"} {
			t.Setenv(google.KeyVariable, key)
			code, stdout, stderr := execute(t, "prices", "build", "--for-plan", goldenPlan(t, golden), "--at", "2026-12-15T12:00:00Z", "--cache-key")
			if code != 0 || strings.TrimSpace(stdout) == "" || key != "" && strings.Contains(stdout+stderr, key) {
				t.Fatalf("%s, key %t: exit %d: %s%s", golden, key != "", code, stdout, stderr)
			}
			keys[golden][key] = stdout
		}
	}
	google := keys["gce-minimal"]
	if google[""] == google[googletest.Key] || google[googletest.Key] != google[googletest.Key+"-other"] {
		t.Errorf("gce-minimal's cache keys: %q", google)
	}
	aws := keys["minimal"]
	if aws[""] != aws[googletest.Key] {
		t.Errorf("minimal's cache keys: %q", aws)
	}
}
