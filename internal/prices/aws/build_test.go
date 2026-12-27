package aws

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/aws/awstest"
)

// runBuild runs a whole build into out and answers the bundle it wrote.
func runBuild(t *testing.T, opts Options, out string) (*prices.Manifest, error) {
	t.Helper()
	builder, err := prices.NewBuilder(out)
	if err != nil {
		t.Fatal(err)
	}
	defer builder.Abort()
	result, err := Build(context.Background(), opts, builder)
	if err != nil {
		return nil, err
	}
	return builder.Finish(prices.Manifest{
		Generator: prices.Generator{Name: "costroid", Version: "test", Commit: "0000000"},
		BuiltAt:   "2026-12-15T12:00:00Z",
		Request:   prices.Request{Provider: Provider, Services: opts.Services, Regions: opts.Regions, Classes: opts.Classes},
		Sources:   result.Sources,
		Absent:    result.Absent,
	}, nil)
}

// hashes gives the SHA-256 of every file of a bundle, by its path in it.
func hashes(t *testing.T, dir string) map[string]string {
	t.Helper()
	sums := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		rel, _ := filepath.Rel(dir, path)
		sums[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return sums
}

// twoRegions is a price list of EC2 in two regions, and a savings plan file
// for the first. Its last 12 rates discount two SKUs the price list does not
// state.
// lambdaToo is a savings plan rate that, one in 500, discounts a Lambda price
// rather than an EC2 one.
func lambdaToo(region string, n int) []string {
	record := awstest.PlanRecord(region, n)
	if n%500 == 499 {
		record[7] = "AWSLambda"
	}
	return record
}

func twoRegions() *awstest.PriceList {
	return awstest.NewPriceList(map[[2]string][]byte{
		{"AmazonEC2", "eu-central-1"}:       awstest.File("AmazonEC2", "eu-central-1", 3000, awstest.Header, awstest.Record),
		{"AmazonEC2", "eu-central-1-ist-1"}: awstest.File("AmazonEC2", "eu-central-1-ist-1", 500, awstest.Header, awstest.Record),
	}, awstest.Plan{
		Offer: "AWSComputeSavingsPlan", Services: []string{"AmazonEC2"},
		Files: map[string][]byte{"eu-central-1": awstest.File("AmazonComputeSavingsPlan", "eu-central-1", 4512, awstest.PlanHeader, lambdaToo)},
	})
}

// byID finds a row by its SkuPriceId.
func byID(t *testing.T, rows []prices.Row, id string) prices.Row {
	t.Helper()
	at := slices.IndexFunc(rows, func(r prices.Row) bool { return r.SkuPriceId == id })
	if at < 0 {
		t.Fatalf("no row is %s", id)
	}
	return rows[at]
}

// classRows counts the prices of a bundle, leaving out its attribute tables.
func classRows(m *prices.Manifest) int64 {
	var rows int64
	for _, shard := range m.Shards {
		if shard.Class != prices.AttributesClass {
			rows += shard.Rows
		}
	}
	return rows
}

// keptHashes are the bytes the invented price list of twoRegions builds into.
// The same hashes hold on linux/amd64 and linux/arm64, which CI runs this
// test on: a release of a dependency that changes a byte turns it red.
var keptHashes = map[string]string{
	"manifest.json": "f19da56bc81d50710c69067755a9258b40875302fc2d282c9017c576df5eea34",
	"aws/AmazonEC2/eu-central-1/attributes.parquet":       "03f0546eb215f18558352c2920e1ac1892c8e1bf05b99732c43d77048d2b59ac",
	"aws/AmazonEC2/eu-central-1/commitment.parquet":       "ca1390acc794007697f766ddf1716635eee3f02c2ee584feb8275158a239922f",
	"aws/AmazonEC2/eu-central-1/ondemand.parquet":         "904a59ed6009c39c003222c097a67d045bc290e9e71af4b1ca0d02b51a5ad96e",
	"aws/AmazonEC2/eu-central-1/savingsplan.parquet":      "1cbd4a82753a5c89e1e785c3abba5838db87917f14bf766fdea64afed1dc423d",
	"aws/AmazonEC2/eu-central-1-ist-1/attributes.parquet": "fa4a267359a272727b33c59fc233689021f1fbdb5b3178559bea4ff22016a9b5",
	"aws/AmazonEC2/eu-central-1-ist-1/commitment.parquet": "dcf17cf4bdb34159507c6f261742ba16f0965a1f328a9dd54cecad3d34e682b3",
	"aws/AmazonEC2/eu-central-1-ist-1/ondemand.parquet":   "5621e329e347b6c03cc63d8623f7d23fba56e451264425586502f9561042b28d",
}

func TestTheSameRowsGiveTheSameShardsAndManifestTwiceAndAtAnyGOMAXPROCS(t *testing.T) {
	client := awstest.Client(twoRegions())
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(0))
	var first map[string]string
	for run, procs := range []int{1, 8, 8} {
		runtime.GOMAXPROCS(procs)
		out := t.TempDir()
		m, err := runBuild(t, testOptions(client, awstest.Base, "eu-central-1", "eu-central-1-ist-1"), out)
		if err != nil {
			t.Fatal(err)
		}
		got := hashes(t, filepath.Join(out, m.BundleID))
		if run == 0 {
			first = got
			continue
		}
		for path, sum := range first {
			if got[path] != sum {
				t.Errorf("run %d at GOMAXPROCS=%d: %s has sha256 %s, and the first run wrote %s", run+1, procs, path, got[path], sum)
			}
		}
	}
	for path, want := range keptHashes {
		if first[path] != want {
			t.Errorf("%s has sha256 %s on %s/%s, and the kept hash is %s", path, first[path], runtime.GOOS, runtime.GOARCH, want)
		}
	}
	if len(first) != len(keptHashes) {
		t.Errorf("the bundle holds %d files, and %d hashes are kept: %v", len(first), len(keptHashes), slices.Sorted(maps.Keys(first)))
	}
}

func TestTheBuildWritesTheRowsTheFileStates(t *testing.T) {
	client := awstest.Client(twoRegions())
	out := t.TempDir()
	m, err := runBuild(t, testOptions(client, awstest.Base, "eu-central-1"), out)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := prices.Open(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	if problems := bundle.Verify(); len(problems) > 0 {
		t.Fatal(problems)
	}
	rows, err := prices.ReadShard(filepath.Join(out, m.BundleID, "aws/AmazonEC2/eu-central-1/ondemand.parquet"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 750 {
		t.Fatalf("the on-demand shard holds %d rows, and the file states 750 on-demand prices", len(rows))
	}
	first := byID(t, rows, "TESTSKU000000000.JRTCKXETXF.6YS6EN2CT7")
	want := map[string]string{
		"SkuPriceId": "TESTSKU000000000.JRTCKXETXF.6YS6EN2CT7", "SkuId": "TESTSKU000000000", "UnitPrice": "0.1000000000",
		"PricingUnit": "Hours", "ChargeCategory": "Usage", "PricingServiceName": "AmazonEC2", "ServiceProviderName": "AWS",
		"SkuPriceEffectiveStart": "2026-11-01T00:00:00Z", "SkuPriceCreated": "2026-12-01T00:00:00Z",
		"SourceVersion": awstest.Version, "SourceUrl": PriceList + "/offers/v1.0/aws/AmazonEC2/" + awstest.Version + "/eu-central-1/index.csv",
		"SkuAttributes":  `{"CapacityStatus":"Used","Instance Type":"m7i.large","Location":"Test Region","Operating System":"Linux","Product Family":"Compute Instance","Tenancy":"Shared","operation":"RunInstances","serviceCode":"AmazonEC2","usageType":"TST-BoxUsage:m7i.large"}`,
		"TermAttributes": `{"OfferTermCode":"JRTCKXETXF","TermType":"OnDemand"}`,
	}
	got := map[string]string{
		"SkuPriceId": first.SkuPriceId, "SkuId": first.SkuId, "UnitPrice": first.UnitPrice, "PricingUnit": first.PricingUnit,
		"ChargeCategory": first.ChargeCategory, "PricingServiceName": first.PricingServiceName, "ServiceProviderName": first.ServiceProviderName,
		"SkuPriceEffectiveStart": *first.SkuPriceEffectiveStart, "SkuPriceCreated": first.SkuPriceCreated,
		"SourceVersion": first.SourceVersion, "SourceUrl": first.SourceUrl, "SkuAttributes": first.SkuAttributes, "TermAttributes": first.TermAttributes,
	}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("%s is %q, want %q", key, got[key], value)
		}
	}
	commitments, err := prices.ReadShard(filepath.Join(out, m.BundleID, "aws/AmazonEC2/eu-central-1/commitment.parquet"))
	if err != nil {
		t.Fatal(err)
	}
	reserved := byID(t, commitments, "TESTSKU000000000.TERM000001.1")
	if reserved.ChargeCategory != "Purchase" || *reserved.PurchaseDurationType != "1 Year" || *reserved.PurchasePaymentModel != "All Upfront" || reserved.QuantityTierMinimum != "0" || reserved.QuantityTierMaximum != nil {
		t.Errorf("a reservation reads %+v", reserved)
	}
	if source := m.Sources[0]; source.ETag != awstest.ETag || source.Version != awstest.Version || source.RetrievedAt != "2026-12-15T12:00:00Z" || source.Disclaimer != "Invented for a test." || source.Mirror != awstest.Base || source.Rows != 3000 {
		t.Errorf("the manifest states the source as %+v", source)
	}
}

func TestAColumnAddedAfterProductFamilyIsCarriedAndOneAmongTheTermColumnsRefusesTheFile(t *testing.T) {
	t.Run("product", func(t *testing.T) {
		header := append(slices.Clone(awstest.Header), "Dedicated Throughput Class")
		record := func(region string, n int) []string { return append(awstest.Record(region, n), "class-b") }
		list := awstest.NewPriceList(map[[2]string][]byte{{"AmazonEC2", "eu-central-1"}: awstest.File("AmazonEC2", "eu-central-1", 8, header, record)})
		out := t.TempDir()
		m, err := runBuild(t, testOptions(awstest.Client(list), awstest.Base, "eu-central-1"), out)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := prices.ReadShard(filepath.Join(out, m.BundleID, "aws/AmazonEC2/eu-central-1/ondemand.parquet"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(rows[0].SkuAttributes, `"Dedicated Throughput Class":"class-b"`) {
			t.Errorf("the new column is not carried: %s", rows[0].SkuAttributes)
		}
	})
	without := func(columns ...string) (*prices.Manifest, string, error) {
		drop := func(record []string) []string {
			var kept []string
			for i, value := range record {
				if !slices.Contains(columns, awstest.Header[i]) {
					kept = append(kept, value)
				}
			}
			return kept
		}
		record := func(region string, n int) []string { return drop(awstest.Record(region, n)) }
		list := awstest.NewPriceList(map[[2]string][]byte{{"AmazonEC2", "eu-central-1"}: awstest.File("AmazonEC2", "eu-central-1", 8, drop(awstest.Header), record)})
		out := t.TempDir()
		m, err := runBuild(t, testOptions(awstest.Client(list), awstest.Base, "eu-central-1"), out)
		return m, out, err
	}
	t.Run("no family", func(t *testing.T) {
		m, out, err := without("Product Family")
		if err != nil {
			t.Fatal(err)
		}
		rows, err := prices.ReadShard(filepath.Join(out, m.BundleID, "aws/AmazonEC2/eu-central-1/ondemand.parquet"))
		if err != nil {
			t.Fatal(err)
		}
		if got := rows[0].SkuAttributes; !strings.Contains(got, `"serviceCode":"AmazonEC2"`) || strings.Contains(got, "Product Family") {
			t.Errorf("a file with no families gives the attributes %s", got)
		}
	})
	t.Run("no product", func(t *testing.T) {
		if _, _, err := without("Product Family", "serviceCode"); err == nil || !strings.Contains(err.Error(), `neither a "Product Family" nor a "serviceCode" column`) {
			t.Fatalf("a header with no product gave %v", err)
		}
	})
	t.Run("term", func(t *testing.T) {
		at := slices.Index(awstest.Header, "Product Family")
		header := slices.Insert(slices.Clone(awstest.Header), at, "RateMultiplier")
		record := func(region string, n int) []string { return slices.Insert(awstest.Record(region, n), at, "2") }
		list := awstest.NewPriceList(map[[2]string][]byte{{"AmazonEC2", "eu-central-1"}: awstest.File("AmazonEC2", "eu-central-1", 8, header, record)})
		out := t.TempDir()
		_, err := runBuild(t, testOptions(awstest.Client(list), awstest.Base, "eu-central-1"), out)
		if err == nil || !strings.Contains(err.Error(), `term column "RateMultiplier"`) {
			t.Fatalf("a new term column gave %v, want a refusal that names it", err)
		}
		if names := dirNames(t, out); len(names) != 0 {
			t.Errorf("a refused build left %v", names)
		}
	})
}

func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// cutting serves a file and drops the connection after its first cut bytes;
// with cut 0 it serves the whole file. A request for a range gets what resume
// says: the range, a cut again, or the whole file, as when the file changed.
type cutting struct {
	list   *awstest.PriceList
	cut    int
	resume string
	ranges atomic.Int32
}

func (c *cutting) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, ok := c.list.Files[r.URL.Path]
	if !ok || !strings.HasSuffix(r.URL.Path, ".csv") || c.cut == 0 {
		c.list.ServeHTTP(w, r)
		return
	}
	if r.Header.Get("Range") != "" {
		c.ranges.Add(1)
		switch c.resume {
		case "serve":
			c.list.ServeHTTP(w, r)
			return
		case "changed":
			r.Header.Del("Range")
			w.Header().Set("ETag", `"another"`)
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			w.Write(body)
			return
		}
	}
	w.Header().Set("ETag", awstest.ETag)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Write(body[:c.cut])
	w.(http.Flusher).Flush()
	panic(http.ErrAbortHandler)
}

func TestACutConnectionLeavesNoShardNoManifestAndTheBundleInUse(t *testing.T) {
	for _, resume := range []string{"cut", "changed"} {
		t.Run(resume, func(t *testing.T) {
			out := t.TempDir()
			before, err := runBuild(t, testOptions(awstest.Client(twoRegions()), awstest.Base, "eu-central-1"), out)
			if err != nil {
				t.Fatal(err)
			}
			current, _ := os.ReadFile(filepath.Join(out, prices.CurrentFile))
			list := awstest.NewPriceList(map[[2]string][]byte{
				{"AmazonEC2", "eu-central-1"}: awstest.File("AmazonEC2", "eu-central-1", 4000, awstest.Header, awstest.Record),
			})
			server := httptest.NewServer(&cutting{list: list, cut: 150_000, resume: resume})
			defer server.Close()
			_, err = runBuild(t, testOptions(server.Client(), server.URL, "eu-central-1"), out)
			var cut *Cut
			if !errors.As(err, &cut) {
				t.Fatalf("a cut file gave %v, want a cut that names the file and the byte", err)
			}
			if resume == "changed" && !errors.Is(err, ErrChanged) {
				t.Errorf("a file that changed gave %v", err)
			}
			if names := dirNames(t, out); !slices.Equal(names, slices.Sorted(slices.Values([]string{before.BundleID, prices.CurrentFile}))) {
				t.Errorf("after the cut the directory holds %v, want only the bundle in use and %s", names, prices.CurrentFile)
			}
			if after, _ := os.ReadFile(filepath.Join(out, prices.CurrentFile)); string(after) != string(current) {
				t.Errorf("%s reads %q after the cut, and %q before", prices.CurrentFile, after, current)
			}
		})
	}
}

func TestACutConnectionResumesFromTheByteItStoppedAt(t *testing.T) {
	file := awstest.File("AmazonEC2", "eu-central-1", 4000, awstest.Header, awstest.Record)
	handler := &cutting{list: awstest.NewPriceList(map[[2]string][]byte{{"AmazonEC2", "eu-central-1"}: file}), resume: "serve"}
	server := httptest.NewServer(handler)
	defer server.Close()
	whole, err := runBuild(t, testOptions(server.Client(), server.URL, "eu-central-1"), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	handler.cut = 150_000
	resumed, err := runBuild(t, testOptions(server.Client(), server.URL, "eu-central-1"), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if handler.ranges.Load() != 1 {
		t.Errorf("the build asked for a range %d times, want once", handler.ranges.Load())
	}
	if resumed.BundleID != whole.BundleID {
		t.Errorf("the resumed build's shards make bundle %s, and the whole file's %s", resumed.BundleID, whole.BundleID)
	}
	if resumed.Sources[0].SHA256 != whole.Sources[0].SHA256 || resumed.Sources[0].Bytes != int64(len(file)) {
		t.Errorf("the resumed build read %d bytes, sha256 %s; the file is %d bytes, sha256 %s", resumed.Sources[0].Bytes, resumed.Sources[0].SHA256, len(file), whole.Sources[0].SHA256)
	}
}

func TestARegionNoServiceKnowsIsRefusedAndOneServiceLacksIsNamed(t *testing.T) {
	list := awstest.NewPriceList(map[[2]string][]byte{
		{"AmazonEC2", "eu-central-1-ist-1"}: awstest.File("AmazonEC2", "eu-central-1-ist-1", 8, awstest.Header, awstest.Record),
		{"AmazonRDS", "eu-central-1"}:       awstest.File("AmazonRDS", "eu-central-1", 0, awstest.Header, awstest.Record),
	})
	opts := testOptions(awstest.Client(list), awstest.Base, "eu-central-1-ist-1")
	opts.Services = []string{"AmazonEC2", "AmazonRDS"}
	m, err := runBuild(t, opts, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	want := prices.Absent{Service: "AmazonRDS", Region: "eu-central-1-ist-1", RegionIndex: awstest.Base + "/offers/v1.0/aws/AmazonRDS/current/region_index.json"}
	if len(m.Absent) != 1 || m.Absent[0] != want {
		t.Errorf("the manifest names %+v as absent, want %+v", m.Absent, want)
	}
	opts.Regions = []string{"eu-west-9"}
	if _, err := runBuild(t, opts, t.TempDir()); err == nil || !strings.Contains(err.Error(), "eu-west-9") {
		t.Errorf("a region no service knows gave %v", err)
	}
	opts.Regions, opts.Services = []string{"eu-central-1"}, []string{"AmazonEC3"}
	if _, err := runBuild(t, opts, t.TempDir()); err == nil || !strings.Contains(err.Error(), "AmazonEC3") {
		t.Errorf("a service AWS does not list gave %v", err)
	}
}

// TestRDSUnitsMapToFOCUSUnits holds the units of RDS prices: gp3
// throughput in MBPS-Mo is a MiBps a month, as its description says, and
// Extended Support and I/O requests are spelled as FOCUS writes them.
func TestRDSUnitsMapToFOCUSUnits(t *testing.T) {
	for aws, want := range map[string]string{"MBPS-Mo": "MiBps-Months", "vCPU-hour": "vCPU-Hours", "IOs": "Requests", "ACU-Hr": "ACU-Hours", "IOPS-Mo": "IOPS-Months"} {
		if got := units[aws]; got != want {
			t.Errorf("%s maps to %q, want %q", aws, got, want)
		}
	}
}

// TestTheUnitOfAWSConfigIsReadWithTheRegionsPrefix holds the prefixes the price
// list writes: Ireland's and Stockholm's has two letters.
func TestTheUnitOfAWSConfigIsReadWithTheRegionsPrefix(t *testing.T) {
	for aws, want := range map[string]string{
		"ConfigurationItemRecorded": "ConfigurationItems", "EUC1-ConfigurationItemRecorded": "ConfigurationItems", "EU-ConfigurationItemRecorded": "ConfigurationItems",
		"Custom-ConfigurationItemRecorded": "", "EU-Widget": "",
	} {
		if got, ok := Unit(aws); got != want || ok != (want != "") {
			t.Errorf("%s maps to %q, want %q", aws, got, want)
		}
	}
}

func TestAUnitCostroidDoesNotMapIsCarriedAndSaidSo(t *testing.T) {
	record := func(region string, n int) []string {
		r := awstest.Record(region, n)
		r[8] = "Widget-Mo"
		return r
	}
	list := awstest.NewPriceList(map[[2]string][]byte{{"AmazonEC2", "eu-central-1"}: awstest.File("AmazonEC2", "eu-central-1", 4, awstest.Header, record)})
	out := t.TempDir()
	m, err := runBuild(t, testOptions(awstest.Client(list), awstest.Base, "eu-central-1"), out)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := prices.ReadShard(filepath.Join(out, m.BundleID, "aws/AmazonEC2/eu-central-1/ondemand.parquet"))
	if err != nil {
		t.Fatal(err)
	}
	if rows[0].PricingUnit != "Widget-Mo" || rows[0].ProviderUnit != "Widget-Mo" || rows[0].UnitRefusal == nil {
		t.Errorf("a unit Costroid does not map reads PricingUnit %q, refusal %v", rows[0].PricingUnit, rows[0].UnitRefusal)
	}
}

func TestATermOrCurrencyThisBuildDoesNotReadRefusesTheFile(t *testing.T) {
	for name, change := range map[string]func([]string){
		`term type "Spot"`:              func(r []string) { r[3] = "Spot" },
		`in "CNY"`:                      func(r []string) { r[10] = "CNY" },
		`not a plain decimal`:           func(r []string) { r[9] = "-0.1" },
		`purchase option "Heavy Usage"`: func(r []string) { r[3], r[12], r[13] = "Reserved", "1yr", "Heavy Usage" },
	} {
		t.Run(name, func(t *testing.T) {
			record := func(region string, n int) []string {
				r := awstest.Record(region, n)
				if n == 0 {
					change(r)
				}
				return r
			}
			list := awstest.NewPriceList(map[[2]string][]byte{{"AmazonEC2", "eu-central-1"}: awstest.File("AmazonEC2", "eu-central-1", 4, awstest.Header, record)})
			_, err := runBuild(t, testOptions(awstest.Client(list), awstest.Base, "eu-central-1"), t.TempDir())
			if err == nil || !strings.Contains(err.Error(), name) {
				t.Errorf("got %v, want a refusal that says %s", err, name)
			}
		})
	}
}

func TestAPriceStatedTwiceIsKeptOnceWhenTheSameAndRefusedWhenNot(t *testing.T) {
	// The fifth record repeats the first, byte for byte or with another price.
	repeating := func(change func([]string)) func(string, int) []string {
		return func(region string, n int) []string {
			if n == 4 {
				r := awstest.Record(region, 0)
				change(r)
				return r
			}
			return awstest.Record(region, n)
		}
	}
	build := func(record func(string, int) []string) (*prices.Manifest, error) {
		list := awstest.NewPriceList(map[[2]string][]byte{{"AmazonEC2", "eu-central-1"}: awstest.File("AmazonEC2", "eu-central-1", 8, awstest.Header, record)})
		return runBuild(t, testOptions(awstest.Client(list), awstest.Base, "eu-central-1"), t.TempDir())
	}

	m, err := build(repeating(func([]string) {}))
	if err != nil {
		t.Fatal(err)
	}
	if rows := classRows(m); rows != 7 || m.Sources[0].DuplicateRows != 1 {
		t.Errorf("a row stated twice the same gave %d rows and %d duplicates, want 7 and 1", classRows(m), m.Sources[0].DuplicateRows)
	}

	_, err = build(repeating(func(r []string) { r[9] = "0.2000000000" }))
	want := "price TESTSKU000000000.JRTCKXETXF.6YS6EN2CT7 is stated twice, on lines 7 and 11, with different values"
	if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), awstest.Base+"/offers/") {
		t.Errorf("a price stated twice with two prices gave %v, want the file and %q", err, want)
	}
}

func TestASavingsPlanRateJoinsTheOnDemandPriceItDiscounts(t *testing.T) {
	out := t.TempDir()
	m, err := runBuild(t, testOptions(awstest.Client(twoRegions()), awstest.Base, "eu-central-1", "eu-central-1-ist-1"), out)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := prices.ReadShard(filepath.Join(out, m.BundleID, "aws/AmazonEC2/eu-central-1/ondemand.parquet"))
	if err != nil {
		t.Fatal(err)
	}
	rates, err := prices.ReadShard(filepath.Join(out, m.BundleID, "aws/AmazonEC2/eu-central-1/savingsplan.parquet"))
	if err != nil {
		t.Fatal(err)
	}
	price := byID(t, rows, "TESTSKU000000000.JRTCKXETXF.6YS6EN2CT7")
	rate := byID(t, rates, "TESTPLAN00000001.TESTSKU000000000")
	if rate.SkuId != price.SkuId || rate.SkuAttributes != price.SkuAttributes || rate.AttrSetId != price.AttrSetId {
		t.Errorf("the rate %s of SKU %s does not join the on-demand price %s", rate.SkuPriceId, rate.SkuId, price.SkuPriceId)
	}
	if rate.UnitPrice != "0.00501" || *rate.CommitmentDiscountCategory != prices.CommitmentSpend || rate.ChargeCategory != prices.ChargeUsage || rate.PurchaseDurationType != nil ||
		rate.TermAttributes != `{"LeaseContractLength":"1yr","PurchaseOption":"No Upfront","SavingsPlanSku":"TESTPLAN00000001","SavingsPlanType":"EC2InstanceSavingsPlans","TermType":"SavingsPlan"}` {
		t.Errorf("the rate reads %+v", rate)
	}
	// The last 12 rates discount SKUs the price list does not state: kept,
	// counted, with the attributes the rate names.
	at := slices.IndexFunc(m.Sources, func(s prices.Source) bool { return s.Service == "AWSComputeSavingsPlan" })
	if at < 0 || m.Sources[at].Unjoined != 12 || m.Sources[at].Rows != 4512 || !m.Sources[at].SavingsPlans || m.Sources[at].NotAsked != 9 {
		t.Fatalf("the manifest states the plan file as %+v", m.Sources)
	}
	unjoined := byID(t, rates, "TESTPLAN00000000.TESTSKU000000751")
	if unjoined.SkuAttributes != `{"Instance Type":"r7i.large","Location":"Test Region","Location Type":"AWS Region","operation":"RunInstances","usageType":"TST-BoxUsage:r7i.large"}` {
		t.Errorf("a rate for a SKU the price list lacks has the attributes %s", unjoined.SkuAttributes)
	}
	// Nine rates discount Lambda, which the build was not asked for.
	if len(rates) != 4503 {
		t.Errorf("the savings plan shard holds %d rates, want 4503", len(rates))
	}
	// Istanbul has no savings plan file here: named, not silent.
	if !slices.ContainsFunc(m.Absent, func(a prices.Absent) bool {
		return a.Service == "AWSComputeSavingsPlan" && a.Region == "eu-central-1-ist-1"
	}) {
		t.Errorf("the manifest does not name Istanbul's missing savings plan file: %+v", m.Absent)
	}
	// Left out on asking.
	opts := testOptions(awstest.Client(twoRegions()), awstest.Base, "eu-central-1")
	opts.Classes = []string{prices.ClassCommitment, prices.ClassOnDemand}
	without, err := runBuild(t, opts, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(without.Shards, func(s prices.Shard) bool { return s.Class == prices.ClassSavingsPlan }) || len(without.Sources) != 1 {
		t.Errorf("a build without savings plans read %d files and wrote %+v", len(without.Sources), without.Shards)
	}
}

func TestAMirrorAndAnotherRowOrderGiveTheSameShards(t *testing.T) {
	build := func(base string, list *awstest.PriceList) (*prices.Manifest, map[string]string) {
		out := t.TempDir()
		m, err := runBuild(t, testOptions(awstest.Client(list), base, "eu-central-1"), out)
		if err != nil {
			t.Fatal(err)
		}
		files := hashes(t, filepath.Join(out, m.BundleID))
		delete(files, prices.ManifestFile)
		return m, files
	}
	canonical, want := build(PriceList, twoRegions())
	mirrored, got := build("https://mirror.example", twoRegions())
	if !maps.Equal(got, want) || mirrored.BundleID != canonical.BundleID {
		t.Errorf("a mirror built %v, and AWS's own list %v", got, want)
	}
	if canonical.Sources[0].Mirror != "" || mirrored.Sources[0].Mirror != "https://mirror.example" || mirrored.Sources[0].URL != canonical.Sources[0].URL {
		t.Errorf("the manifests name their sources as %+v and %+v", canonical.Sources[0], mirrored.Sources[0])
	}
	reversed := awstest.NewPriceList(map[[2]string][]byte{
		{"AmazonEC2", "eu-central-1"}: awstest.File("AmazonEC2", "eu-central-1", 3000, awstest.Header, func(region string, n int) []string { return awstest.Record(region, 2999-n) }),
	}, awstest.Plan{
		Offer: "AWSComputeSavingsPlan", Services: []string{"AmazonEC2"},
		Files: map[string][]byte{"eu-central-1": awstest.File("AmazonComputeSavingsPlan", "eu-central-1", 4512, awstest.PlanHeader, func(region string, n int) []string { return lambdaToo(region, 4511-n) })},
	})
	if _, got := build(PriceList, reversed); !maps.Equal(got, want) {
		t.Errorf("the same prices in the reverse order built %v, and in their order %v", got, want)
	}
}

// A build holds a region's rows until the region's groups close, so it reads
// one region whole, its savings plan files included, before the next: it
// holds no more than its largest region.
func TestTheBuildReadsOneRegionWholeBeforeTheNext(t *testing.T) {
	opts := testOptions(awstest.Client(twoRegions()), awstest.Base, "eu-central-1-ist-1", "eu-central-1")
	var mu sync.Mutex
	var order []string
	opts.Reading = func(service, region string, _ int64) {
		mu.Lock()
		defer mu.Unlock()
		order = append(order, service+" "+region)
	}
	if _, err := runBuild(t, opts, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	want := []string{"AmazonEC2 eu-central-1", "AWSComputeSavingsPlan eu-central-1", "AmazonEC2 eu-central-1-ist-1"}
	if !slices.Equal(order, want) {
		t.Errorf("the build read %v, want %v", order, want)
	}
}

// Two services of one region are read at once, and what the build says of them
// is still said of one after the other, so that no line lands in another.
func TestTheBuildTellsOfOneFileAtATime(t *testing.T) {
	list := awstest.NewPriceList(map[[2]string][]byte{
		{"AWSELB", "eu-central-1"}:    awstest.File("AWSELB", "eu-central-1", 100, awstest.Header, awstest.Record),
		{"AmazonEC2", "eu-central-1"}: awstest.File("AmazonEC2", "eu-central-1", 100, awstest.Header, awstest.Record),
	})
	opts := testOptions(awstest.Client(list), awstest.Base, "eu-central-1")
	opts.Services, opts.Classes = []string{"AWSELB", "AmazonEC2"}, []string{prices.ClassOnDemand}
	var telling, told atomic.Int32
	opts.Reading = func(string, string, int64) {
		if telling.Add(1) > 1 {
			t.Error("the build told of a file while it told of another")
		}
		time.Sleep(50 * time.Millisecond)
		telling.Add(-1)
		told.Add(1)
	}
	if _, err := runBuild(t, opts, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if told.Load() != 2 {
		t.Errorf("the build told of %d files, want 2", told.Load())
	}
}

// A build asked only for savings plan rates builds the on-demand prices they
// discount too, and says so: a rate takes its product attributes from them.
func TestABuildOfSavingsPlansAloneAddsTheOnDemandPricesTheyDiscount(t *testing.T) {
	list := awstest.NewPriceList(map[[2]string][]byte{
		{"AmazonEC2", "eu-central-1-ist-1"}: awstest.File("AmazonEC2", "eu-central-1-ist-1", 500, awstest.Header, awstest.Record),
	}, awstest.Plan{
		Offer: "AWSComputeSavingsPlan", Services: []string{"AmazonEC2"},
		Files: map[string][]byte{"eu-central-1-ist-1": awstest.File("AmazonComputeSavingsPlan", "eu-central-1-ist-1", 750, awstest.PlanHeader, awstest.PlanRecord)},
	})
	opts := testOptions(awstest.Client(list), awstest.Base, "eu-central-1-ist-1")
	opts.Classes = []string{prices.ClassSavingsPlan}
	builder, err := prices.NewBuilder(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer builder.Abort()
	result, err := Build(context.Background(), opts, builder)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(result.Added, []string{prices.ClassOnDemand}) || !slices.Equal(result.Classes, []string{prices.ClassOnDemand, prices.ClassSavingsPlan}) {
		t.Errorf("the build added %v and built %v", result.Added, result.Classes)
	}
	plan := result.Sources[slices.IndexFunc(result.Sources, func(s prices.Source) bool { return s.SavingsPlans })]
	if plan.Rows != 750 || plan.Unjoined != 0 {
		t.Errorf("of the plan file's %d rates, %d did not join a SKU", plan.Rows, plan.Unjoined)
	}
}
