package aws

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"runtime/metrics"
	"slices"
	"strconv"
	"strings"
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

func twoRegions() *awstest.PriceList {
	return awstest.NewPriceList(map[[2]string][]byte{
		{"AmazonEC2", "eu-central-1"}:       awstest.File("AmazonEC2", "eu-central-1", 3000, awstest.Header, awstest.Record),
		{"AmazonEC2", "eu-central-1-ist-1"}: awstest.File("AmazonEC2", "eu-central-1-ist-1", 500, awstest.Header, awstest.Record),
	})
}

// keptHashes are the bytes the invented price list of twoRegions builds into.
// The same hashes hold on linux/amd64 and linux/arm64, which CI runs this
// test on: a release of a dependency that changes a byte turns it red.
var keptHashes = map[string]string{
	"manifest.json": "ee5a7eae8890b68ce9bd0f527f995319abd2fe54e1d5797ae0c7e7909e29d0da",
	"aws/AmazonEC2/eu-central-1/commitment.parquet":       "00124e23ad267154a7996f3a5df1e15777125a3044290036ea3aa72d993a7fea",
	"aws/AmazonEC2/eu-central-1/ondemand.parquet":         "4cf25cd80da0a07dd52cb2967f6a69194b7bae87d47dcc8d014a82a0d4dbea9c",
	"aws/AmazonEC2/eu-central-1-ist-1/commitment.parquet": "e65ee31e8a5729d0286b474be05bbd1e4040c58e5bf514de132b8af0c66a2ed7",
	"aws/AmazonEC2/eu-central-1-ist-1/ondemand.parquet":   "750a79ecece8a0203dbe25be984345a8a90319d7b2520625df6b4836bd1a8b5f",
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
	first := rows[0]
	want := map[string]string{
		"SkuPriceId": "TESTSKU000000000.JRTCKXETXF.6YS6EN2CT7", "SkuId": "TESTSKU000000000", "UnitPrice": "0.1000000000",
		"PricingUnit": "Hours", "ChargeCategory": "Usage", "PricingServiceName": "AmazonEC2", "ServiceProviderName": "AWS",
		"SkuPriceEffectiveStart": "2026-11-01T00:00:00Z", "SkuPriceCreated": "2026-12-01T00:00:00Z",
		"SourceVersion": awstest.Version, "SourceUrl": awstest.Base + "/offers/v1.0/aws/AmazonEC2/" + awstest.Version + "/eu-central-1/index.csv",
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
	reserved := commitments[0]
	if reserved.ChargeCategory != "Purchase" || *reserved.PurchaseDurationType != "1 Year" || *reserved.PurchasePaymentModel != "All Upfront" || reserved.QuantityTierMinimum != "0" || reserved.QuantityTierMaximum != nil {
		t.Errorf("a reservation reads %+v", reserved)
	}
	if source := m.Sources[0]; source.ETag != awstest.ETag || source.Version != awstest.Version || source.RetrievedAt != "2026-12-15T12:00:00Z" || source.Disclaimer != "Invented for a test." {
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
			if names := dirNames(t, out); !slices.Equal(names, []string{before.BundleID, prices.CurrentFile}) {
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

// describedAtLength lengthens each price's description so a row is about as
// long as a row of AWS's EC2 file in Frankfurt on 2026-12-15: 280,450,324
// bytes over 364,083 rows, 770 bytes a row. The build holds a little for each
// price it has read, so the rows per megabyte are what the test bounds.
var describedAtLength = strings.Repeat(", an invented price", 26)

// rowBytes is the length of a row of streamed.
const rowBytes = 770

// streamed serves a price list file of on-demand prices that it writes as it
// goes, so the test holds no copy of it either.
type streamed struct {
	rows   int
	length int64
}

func (s *streamed) write(w io.Writer) {
	out := bufio.NewWriterSize(w, 64<<10)
	records := csv.NewWriter(out)
	records.WriteAll([][]string{{"FormatVersion", "v1.0"}, {"Disclaimer", "Invented for a test."}, {"Publication Date", "2026-12-01T00:00:00Z"}, {"Version", awstest.Version}, {"OfferCode", "AmazonEC2"}, awstest.Header})
	for n := range s.rows {
		record := awstest.Record("eu-central-1", n*4)
		record[4] += describedAtLength
		records.Write(record)
	}
	records.Flush()
	out.Flush()
}

func (s *streamed) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/offers/v1.0/aws/index.json":
		io.WriteString(w, `{"offers": {"AmazonEC2": {"currentRegionIndexUrl": "/offers/v1.0/aws/AmazonEC2/current/region_index.json"}}}`)
	case "/offers/v1.0/aws/AmazonEC2/current/region_index.json":
		io.WriteString(w, `{"regions": {"eu-central-1": {"currentVersionUrl": "/offers/v1.0/aws/AmazonEC2/`+awstest.Version+`/eu-central-1/index.json"}}}`)
	default:
		w.Header().Set("ETag", awstest.ETag)
		w.Header().Set("Content-Length", strconv.FormatInt(s.length, 10))
		s.write(w)
	}
}

type counter struct{ n int64 }

func (c *counter) Write(p []byte) (int, error) { c.n += int64(len(p)); return len(p), nil }

// heapBound is the most live heap the build may hold, above what the test
// held before it, while it reads a file of about fileBytes. Live heap is what
// the last collection kept, so garbage not yet collected does not count. It
// holds a row group of each column and its encoder, whatever the file's size.
const (
	fileBytes = 160 << 20
	heapBound = 128 << 20
)

// buildPeak builds a served file of about size bytes and answers the most live
// heap the build held above where it began.
func buildPeak(t *testing.T, size int64) int64 {
	t.Helper()
	file := &streamed{rows: int(size / rowBytes)}
	var length counter
	file.write(&length)
	file.length = length.n
	if file.length < size*9/10 || file.length > size*11/10 {
		t.Fatalf("the file is %d bytes, and the bound is stated for about %d", file.length, size)
	}
	server := httptest.NewServer(file)
	defer server.Close()
	runtime.GC()
	sample := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
	metrics.Read(sample)
	base := sample[0].Value.Uint64()
	var peak atomic.Uint64
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(2 * time.Millisecond)
		defer ticker.Stop()
		local := []metrics.Sample{{Name: sample[0].Name}}
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				metrics.Read(local)
				if v := local[0].Value.Uint64(); v > peak.Load() {
					peak.Store(v)
				}
			}
		}
	}()
	opts := testOptions(server.Client(), server.URL, "eu-central-1")
	opts.Classes = []string{"ondemand"}
	m, err := runBuild(t, opts, t.TempDir())
	close(done)
	if err != nil {
		t.Fatal(err)
	}
	if m.Sources[0].Bytes != file.length || m.Shards[0].Rows != int64(file.rows) {
		t.Fatalf("the build read %d bytes into %d rows, and the file is %d bytes of %d rows", m.Sources[0].Bytes, m.Shards[0].Rows, file.length, file.rows)
	}
	held := int64(peak.Load()) - int64(base)
	t.Logf("read %d MB into %d rows; the live heap peaked %d MB above where it began", file.length>>20, file.rows, held>>20)
	return held
}

// TestTheBuildReadsTheFileAsAStreamWithinABoundOfMemory reads a file and one
// four times its size. A build that held the file would hold three quarters
// of the larger file more; this one holds about the same, under heapBound.
func TestTheBuildReadsTheFileAsAStreamWithinABoundOfMemory(t *testing.T) {
	small := buildPeak(t, fileBytes/4)
	large := buildPeak(t, fileBytes)
	if grew := large - small; grew > fileBytes*3/4/2 {
		t.Errorf("the live heap peaked %d MB higher for a file %d MB larger: it grows with the file", grew>>20, (fileBytes*3/4)>>20)
	}
	if large > heapBound {
		t.Errorf("the live heap grew by %d MB while the build read a file of about %d MB; the bound is %d MB", large>>20, fileBytes>>20, heapBound>>20)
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

func TestAUnitCostroidDoesNotMapIsCarriedAndSaidSo(t *testing.T) {
	record := func(region string, n int) []string {
		r := awstest.Record(region, n)
		r[8] = "GiBps-mo"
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
	if rows[0].PricingUnit != "GiBps-mo" || rows[0].ProviderUnit != "GiBps-mo" || rows[0].UnitRefusal == nil {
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
	var rows int64
	for _, shard := range m.Shards {
		rows += shard.Rows
	}
	if rows != 7 || m.Sources[0].DuplicateRows != 1 {
		t.Errorf("a row stated twice the same gave %d rows and %d duplicates, want 7 and 1", rows, m.Sources[0].DuplicateRows)
	}

	_, err = build(repeating(func(r []string) { r[9] = "0.2000000000" }))
	want := "price TESTSKU000000000.JRTCKXETXF.6YS6EN2CT7 is stated twice, on lines 7 and 11, with different values"
	if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), awstest.Base+"/offers/") {
		t.Errorf("a price stated twice with two prices gave %v, want the file and %q", err, want)
	}
}
