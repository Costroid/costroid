package aws

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/aws/awstest"
)

// The shape of EC2's largest region, us-east-1, as its price list and
// savings plan file stated it on 2026-12-15: 122,218 on-demand prices, each
// of a product of its own with about 1.2 kB of attributes; about 2.2
// reservation prices and 6.3 savings plan rates for each product. A build
// holds every row until it sorts them, so this is the most it holds today.
const (
	shapeProducts = 122_218
	// buildBound is the most live heap a build may hold for it: the peak
	// measured on 2026-12-15, 558 MiB on linux/amd64 and on linux/arm64,
	// and a fifth more. With livePeak's collector at a tenth of the heap,
	// eight runs inside go test ./... on amd64 read 551 to 562 MiB, and a
	// build that kept each text's whole CSV line read 699 to 707 MiB.
	buildBound = 670 << 20
)

// productText lengthens a product's attributes to the measured 1.2 kB.
var productText = strings.Repeat("an invented attribute ", 42)

// shaped serves an EC2 price list and a savings plan file of that shape,
// written as they are read, so the test holds no copy of either.
type shaped struct {
	lengths map[string]int64
}

func (s *shaped) priceList(w io.Writer) {
	out := bufio.NewWriterSize(w, 64<<10)
	records := csv.NewWriter(out)
	records.WriteAll([][]string{{"FormatVersion", "v1.0"}, {"Disclaimer", "Invented for a test."}, {"Publication Date", "2026-12-01T00:00:00Z"}, {"Version", awstest.Version}, {"OfferCode", "AmazonEC2"}, awstest.Header})
	for product := range shapeProducts {
		sku := fmt.Sprintf("SHAPESKU%08d", product)
		price := fmt.Sprintf("0.%04d000000", 1000+product%997)
		attributes := []string{"Compute Instance", "AmazonEC2", "Test Region, " + productText, "m7i.large", "Shared", "Linux", "TST-BoxUsage:" + sku, "RunInstances", "Used"}
		records.Write(append([]string{sku, "JRTCKXETXF", sku + ".JRTCKXETXF.6YS6EN2CT7", "OnDemand", "$" + price + " per On Demand Linux hour, invented", "2026-11-01",
			"0", "Inf", "Hrs", price, "USD", "", "", "", ""}, attributes...))
		for term := range 2 + product%4/3 {
			records.Write(append([]string{sku, fmt.Sprintf("TERM%06d", term), fmt.Sprintf("%s.TERM%06d.6YS6EN2CT7", sku, term), "Reserved", "Reserved price, invented", "2026-11-01",
				"", "", "Hrs", price, "USD", "", "1yr", []string{"No Upfront", "Partial Upfront", "All Upfront"}[term], "standard"}, attributes...))
		}
	}
	records.Flush()
	out.Flush()
}

func (s *shaped) plans(w io.Writer) {
	out := bufio.NewWriterSize(w, 64<<10)
	records := csv.NewWriter(out)
	records.WriteAll([][]string{{"FormatVersion", "v1.0"}, {"Disclaimer", "Invented for a test."}, {"Publication Date", "2026-12-01T00:00:00Z"}, {"Version", awstest.Version}, {"OfferCode", "AmazonComputeSavingsPlan"}, awstest.PlanHeader})
	for product := range shapeProducts {
		sku := fmt.Sprintf("SHAPESKU%08d", product)
		for plan := range 6 + product%3/2 {
			planSku := fmt.Sprintf("SHAPEPLAN%04d", plan)
			records.Write([]string{planSku, planSku + "." + sku, "Hrs", "2026-11-01T00:00:00Z", fmt.Sprintf("0.0%04d", 500+product%499), "USD",
				sku, "AmazonEC2", "TST-BoxUsage:" + sku, "RunInstances", "No Upfront", "1", "year",
				"ComputeSavingsPlans", "TST-SP:1yrNoUpfront", "", "1 year No Upfront plan, invented", "",
				"Test Region", "AWS Region", "hourly", "ComputeSavingsPlans", "us-east-1", "m7i.large"})
		}
	}
	records.Flush()
	out.Flush()
}

func (s *shaped) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	write := map[string]func(io.Writer){
		"/offers/v1.0/aws/AmazonEC2/" + awstest.Version + "/us-east-1/index.csv":                  s.priceList,
		"/savingsPlan/v1.0/aws/AWSComputeSavingsPlan/" + awstest.Version + "/us-east-1/index.csv": s.plans,
	}
	switch r.URL.Path {
	case "/offers/v1.0/aws/index.json":
		io.WriteString(w, `{"offers": {"AmazonEC2": {"currentRegionIndexUrl": "/offers/v1.0/aws/AmazonEC2/current/region_index.json", "currentSavingsPlanIndexUrl": "/savingsPlan/v1.0/aws/AWSComputeSavingsPlan/current/region_index.json"}}}`)
	case "/offers/v1.0/aws/AmazonEC2/current/region_index.json":
		io.WriteString(w, `{"regions": {"us-east-1": {"currentVersionUrl": "/offers/v1.0/aws/AmazonEC2/`+awstest.Version+`/us-east-1/index.json"}}}`)
	case "/savingsPlan/v1.0/aws/AWSComputeSavingsPlan/current/region_index.json":
		io.WriteString(w, `{"regions": [{"regionCode": "us-east-1", "versionUrl": "/savingsPlan/v1.0/aws/AWSComputeSavingsPlan/`+awstest.Version+`/us-east-1/index.json"}]}`)
	default:
		body, ok := write[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("ETag", awstest.ETag)
		w.Header().Set("Content-Length", strconv.FormatInt(s.lengths[r.URL.Path], 10))
		body(w)
	}
}

type counter struct{ n int64 }

func (c *counter) Write(p []byte) (int, error) { c.n += int64(len(p)); return len(p), nil }

// livePeak runs do and answers the most live heap it held above where it
// began. Live heap is what the last collection kept, so garbage not yet
// collected does not count.
func livePeak(do func()) int64 {
	// The live heap is what the last collection marked. At the usual
	// GOGC a build of this size collects a few times, so the figure moves
	// by more than 100 MB with when those collections land and with the load
	// on the machine; collecting at a tenth of the heap reads close to the
	// true peak.
	defer debug.SetGCPercent(debug.SetGCPercent(10))
	// The second collection's figure leaves out what the first freed.
	runtime.GC()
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
	do()
	close(done)
	return int64(peak.Load()) - int64(base)
}

// TestTheBuildHoldsEC2sLargestRegionAndItsSavingsPlansWithinItsBound builds a
// price list and a savings plan file of the shape of EC2's largest region,
// about 720 MB of CSV and 1.17 million prices, and holds the live heap the
// build kept under buildBound.
func TestTheBuildHoldsEC2sLargestRegionAndItsSavingsPlansWithinItsBound(t *testing.T) {
	if testing.Short() {
		t.Skip("reads about 720 MB of generated CSV")
	}
	file := &shaped{lengths: map[string]int64{}}
	for path, body := range map[string]func(io.Writer){
		"/offers/v1.0/aws/AmazonEC2/" + awstest.Version + "/us-east-1/index.csv":                  file.priceList,
		"/savingsPlan/v1.0/aws/AWSComputeSavingsPlan/" + awstest.Version + "/us-east-1/index.csv": file.plans,
	} {
		var length counter
		body(&length)
		file.lengths[path] = length.n
	}
	server := httptest.NewServer(file)
	defer server.Close()
	var m *prices.Manifest
	var err error
	started := time.Now()
	held := livePeak(func() { m, err = runBuild(t, testOptions(server.Client(), server.URL, "us-east-1"), t.TempDir()) })
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]int64{}
	for _, shard := range m.Shards {
		rows[shard.Class] = shard.Rows
	}
	if rows[prices.ClassOnDemand] != shapeProducts || rows[prices.AttributesClass] != shapeProducts || rows[prices.ClassSavingsPlan] < 6*shapeProducts {
		t.Fatalf("the build wrote %v rows by class", rows)
	}
	t.Logf("read %d MB into %v rows in %s; the live heap peaked %d MB above where it began", (m.Sources[0].Bytes+m.Sources[1].Bytes)>>20, rows, time.Since(started).Round(time.Second), held>>20)
	if held > buildBound {
		t.Errorf("the live heap grew by %d MB, and the bound is %d MB", held>>20, buildBound>>20)
	}
}
