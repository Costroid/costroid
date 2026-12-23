package azure

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/azure/azuretest"
)

// items is n invented prices of one service in one region.
func items(service, region string, n int) []map[string]any {
	items := make([]map[string]any, n)
	for i := range items {
		items[i] = azuretest.Item(service, region, i)
	}
	return items
}

// run builds from server into a new directory, recording each pause.
func run(t *testing.T, server *azuretest.Server, services, regions []string) (*prices.Manifest, string, []time.Duration, error) {
	t.Helper()
	return runNarrowed(t, server, services, regions, nil)
}

// runNarrowed builds as run does, reading of each service in narrow only
// the prices its clause matches.
func runNarrowed(t *testing.T, server *azuretest.Server, services, regions []string, narrow map[string]string) (*prices.Manifest, string, []time.Duration, error) {
	t.Helper()
	listening := httptest.NewServer(server)
	t.Cleanup(listening.Close)
	out := t.TempDir()
	builder, err := prices.NewBuilder(out)
	if err != nil {
		t.Fatal(err)
	}
	defer builder.Abort()
	var pauses []time.Duration
	result, err := Build(context.Background(), Options{
		Endpoint: listening.URL + "/api/retail/prices", Services: services, Regions: regions, Classes: prices.Classes,
		Client: listening.Client(), Now: func() time.Time { return time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC) },
		Sleep: func(_ context.Context, d time.Duration) error { pauses = append(pauses, d); return nil }, Narrow: narrow,
	}, builder)
	if err != nil {
		return nil, out, pauses, err
	}
	m, err := builder.Finish(prices.Manifest{
		Generator: prices.Generator{Name: "costroid", Version: "test", Commit: "0000000"}, BuiltAt: "2026-12-15T12:00:00Z",
		Request: prices.Request{Provider: Provider, Services: services, Regions: regions, Classes: prices.Classes}, Sources: result.Sources,
	}, nil)
	return m, out, pauses, err
}

// waits leaves out the one-second pauses between requests.
func waits(pauses []time.Duration) []time.Duration {
	return slices.DeleteFunc(slices.Clone(pauses), func(d time.Duration) bool { return d == time.Second })
}

func TestAPartIsReadPageByPageAndEveryPriceReachesItsShard(t *testing.T) {
	server := &azuretest.Server{Parts: map[[2]string][]map[string]any{{"Virtual Machines", "westeurope"}: items("Virtual Machines", "westeurope", 2500)}}
	m, out, pauses, err := run(t, server, []string{"Virtual Machines"}, []string{"westeurope"})
	if err != nil {
		t.Fatal(err)
	}
	// Three pages, then the request past the last that finds none.
	var skips []string
	for _, request := range server.Requests {
		_, skip, _ := strings.Cut(request, "$skip=")
		skips = append(skips, skip)
	}
	if !slices.Equal(skips, []string{"", "1000", "2000", "2500"}) || len(waits(pauses)) != 0 {
		t.Errorf("the build asked for the pages that skip %q, with the waits %v", skips, waits(pauses))
	}
	if !strings.Contains(server.Requests[0], "api-version=2023-01-01-preview&$filter=serviceName%20eq%20%27Virtual%20Machines%27%20and%20armRegionName%20eq%20%27westeurope%27") {
		t.Errorf("the first request was %s", server.Requests[0])
	}
	source := m.Sources[0]
	if source.Rows != 2500 || source.Pages != 3 || source.LeftOut != 250 || source.Mirror == "" || !strings.HasPrefix(source.URL, RetailPrices+"?api-version=") || source.Version != APIVersion {
		t.Errorf("the manifest states the part as %+v", source)
	}
	rows := map[string][]prices.Row{}
	for _, class := range prices.Classes {
		if rows[class], err = prices.ReadShard(filepath.Join(out, m.BundleID, "azure/Virtual Machines/westeurope", class+".parquet")); err != nil {
			t.Fatal(err)
		}
	}
	// Of 2,500: 250 Dev/Test left out, 500 reservations, each paid at once
	// or monthly, 1,750 consumption prices, of which 583 state two savings
	// plan terms.
	if len(rows[prices.ClassOnDemand]) != 1750 || len(rows[prices.ClassCommitment]) != 1000 || len(rows[prices.ClassSavingsPlan]) != 1166 {
		t.Errorf("the shards hold %d, %d and %d rows", len(rows[prices.ClassOnDemand]), len(rows[prices.ClassCommitment]), len(rows[prices.ClassSavingsPlan]))
	}
	for _, model := range []string{"All Upfront", "No Upfront"} {
		reservation := rows[prices.ClassCommitment][slices.IndexFunc(rows[prices.ClassCommitment], func(r prices.Row) bool {
			return r.SkuPriceId == "00000000-0000-4000-8000-000000000001/TESTPRODUCT/0001/D1 invented/Reservation/0/3Years/"+strings.ReplaceAll(model, " ", "")
		})]
		if reservation.UnitPrice != "503" || reservation.PriceBasis != prices.BasisTermTotal || reservation.PricingUnit != "Units" || reservation.ProviderUnit != "1 Hour" ||
			*reservation.PurchaseDurationType != "3 Years" || *reservation.PurchasePaymentModel != model || reservation.TermAttributes != `{"reservationTerm":"3 Years","type":"Reservation"}` {
			t.Errorf("a reservation paid %s reads %+v", model, reservation)
		}
	}
	rate := rows[prices.ClassSavingsPlan][slices.IndexFunc(rows[prices.ClassSavingsPlan], func(r prices.Row) bool {
		return r.SkuPriceId == "00000000-0000-4000-8000-000000000000/TESTPRODUCT/0000/D0 invented/SavingsPlan/0/3Years"
	})]
	consumption := rows[prices.ClassOnDemand][slices.IndexFunc(rows[prices.ClassOnDemand], func(r prices.Row) bool {
		return r.SkuPriceId == "00000000-0000-4000-8000-000000000000/TESTPRODUCT/0000/D0 invented/Consumption/0"
	})]
	if rate.UnitPrice != "0.05" || *rate.CommitmentDiscountCategory != prices.CommitmentSpend || rate.SkuAttributes != consumption.SkuAttributes || rate.SkuId != consumption.SkuId {
		t.Errorf("a savings plan rate reads %+v, and its consumption price %+v", rate, consumption)
	}
	if consumption.UnitPrice != "0.1000" || consumption.PricingUnit != "Hours" || !*consumption.IsPrimaryMeterRegion ||
		consumption.SkuAttributes != `{"armRegionName":"westeurope","armSkuName":"Standard_D0","location":"Test Location","meterId":"00000000-0000-4000-8000-000000000000","meterName":"D0 invented","productId":"TESTPRODUCT","productName":"Invented Series","serviceFamily":"Compute","serviceId":"TESTSERVICE","serviceName":"Virtual Machines","skuId":"TESTPRODUCT/0000","skuName":"D0","unitOfMeasure":"1 Hour"}` {
		t.Errorf("a consumption price reads %+v", consumption)
	}
}

func TestAPageThatFailsIsAskedAgainAndOneThatKeepsFailingStopsTheBuild(t *testing.T) {
	parts := map[[2]string][]map[string]any{{"Invented Service", "northeurope"}: items("Invented Service", "northeurope", 1500)}
	server := &azuretest.Server{Parts: parts, Fail: map[int]int{1000: 2}, RetryAfter: "7"}
	m, _, pauses, err := run(t, server, []string{"Invented Service"}, []string{"northeurope"})
	if err != nil {
		t.Fatal(err)
	}
	if got := waits(pauses); !slices.Equal(got, []time.Duration{7 * time.Second, 7 * time.Second}) || m.Sources[0].Rows != 1500 {
		t.Errorf("a page that failed twice gave the waits %v and %d prices", got, m.Sources[0].Rows)
	}
	server = &azuretest.Server{Parts: parts, Fail: map[int]int{1000: -1}}
	_, out, pauses, err := run(t, server, []string{"Invented Service"}, []string{"northeurope"})
	if err == nil || !strings.Contains(err.Error(), "503") || !strings.Contains(err.Error(), "$skip=1000") {
		t.Errorf("a page that kept failing gave %v", err)
	}
	if got := waits(pauses); !slices.Equal(got, []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute}) {
		t.Errorf("a page that kept failing was asked again after %v", got)
	}
	if entries, _ := os.ReadDir(out); len(entries) != 0 {
		t.Errorf("a build that stopped left %d entries in its directory", len(entries))
	}
}

// TestAHostThatCannotBeReachedStopsTheBuildAtOnce: a proxy that refuses to
// connect and a refused connection are answers, which no wait changes, and
// the error names the host to let through. A proxy that is busy is waited
// for.
func TestAHostThatCannotBeReachedStopsTheBuildAtOnce(t *testing.T) {
	status := http.StatusForbidden
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
	t.Cleanup(proxy.Close)
	at, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	through := prices.Transport().(*http.Transport)
	through.Proxy = http.ProxyURL(at)
	closed := httptest.NewServer(nil)
	closed.Close()
	for name, tc := range map[string]struct {
		endpoint string
		status   int
		says     []string
		waits    bool
	}{
		"a proxy that refuses": {"https://prices.example.com", http.StatusForbidden, []string{"the proxy " + at.Host + " answered 403 Forbidden", "let this machine reach prices.example.com"}, false},
		"a proxy that is busy": {"https://prices.example.com", http.StatusServiceUnavailable, []string{"Service Unavailable"}, true},
		"nobody listens":       {closed.URL, 0, []string{"connection refused", "let this machine reach 127.0.0.1"}, false},
	} {
		status = tc.status
		client := &http.Client{Transport: through}
		if tc.status == 0 {
			client.Transport = prices.Transport()
		}
		builder, err := prices.NewBuilder(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer builder.Abort()
		waited := 0
		_, err = Build(context.Background(), Options{
			Endpoint: tc.endpoint + "/api/retail/prices", Client: client, Services: []string{"Invented Service"}, Regions: []string{"northeurope"}, Classes: prices.Classes,
			Sleep: func(context.Context, time.Duration) error { waited++; return nil },
		}, builder)
		if err == nil || waited > 0 != tc.waits {
			t.Errorf("%s: %v after %d waits, want some: %t", name, err, waited, tc.waits)
			continue
		}
		for _, text := range tc.says {
			if !strings.Contains(err.Error(), text) {
				t.Errorf("%s: %q does not say %q", name, err, text)
			}
		}
	}
}

func TestAWaitIsToldWithItsReason(t *testing.T) {
	parts := map[[2]string][]map[string]any{{"Invented Service", "northeurope"}: items("Invented Service", "northeurope", 10)}
	listening := httptest.NewServer(&azuretest.Server{Parts: parts, Fail: map[int]int{0: 1}})
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
			conn.Close()
		}
	}))
	t.Cleanup(broken.Close)
	t.Cleanup(listening.Close)
	for name, tc := range map[string]struct {
		endpoint, reason string
		waits            int
	}{
		"a server error": {listening.URL, "503", 1},
		"a lost answer":  {broken.URL, "EOF", 3},
	} {
		builder, err := prices.NewBuilder(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer builder.Abort()
		var reasons []string
		var told, slept []time.Duration
		_, err = Build(context.Background(), Options{
			Endpoint: tc.endpoint + "/api/retail/prices", Services: []string{"Invented Service"}, Regions: []string{"northeurope"}, Classes: prices.Classes,
			Sleep:   func(_ context.Context, d time.Duration) error { slept = append(slept, d); return nil },
			Waiting: func(reason string, wait time.Duration) { reasons, told = append(reasons, reason), append(told, wait) },
		}, builder)
		if (err != nil) != (tc.waits == 3) || len(told) != tc.waits || !slices.Equal(told, waits(slept)) {
			t.Errorf("%s: %v, told of the waits %v, slept %v", name, err, told, slept)
		}
		for _, reason := range reasons {
			if !strings.Contains(reason, tc.reason) || strings.Contains(reason, "http://") {
				t.Errorf("%s: a wait's reason reads %q", name, reason)
			}
		}
	}
}

func TestAPageThatRepeatsOrALastPageThatIsShortStopsTheBuild(t *testing.T) {
	parts := map[[2]string][]map[string]any{{"Invented Service", "westeurope"}: items("Invented Service", "westeurope", 3200)}
	_, _, _, err := run(t, &azuretest.Server{Parts: parts, Repeat: 2000}, []string{"Invented Service"}, []string{"westeurope"})
	if err == nil || !strings.Contains(err.Error(), "a page repeats or is missed") {
		t.Errorf("a page served twice gave %v", err)
	}
	_, _, _, err = run(t, &azuretest.Server{Parts: parts, Short: 50}, []string{"Invented Service"}, []string{"westeurope"})
	if err == nil || !strings.Contains(err.Error(), "50 more prices after the page that named no next one") {
		t.Errorf("a last page 50 prices short gave %v", err)
	}
}

func TestA400Or404PastTheLastPageEndsThePartAndOneToTheFirstPageStopsTheBuild(t *testing.T) {
	parts := map[[2]string][]map[string]any{{"Invented Service", "westeurope"}: items("Invented Service", "westeurope", 2500)}
	m, _, _, err := run(t, &azuretest.Server{Parts: parts, PastEnd: http.StatusBadRequest}, []string{"Invented Service"}, []string{"westeurope"})
	if err != nil || m.Sources[0].Rows != 2500 || m.Sources[0].Pages != 3 {
		t.Fatalf("a 400 to the request past the last page gave %v, %+v", err, m)
	}
	// A last page that is full and names a next page, which answers 404.
	full := map[[2]string][]map[string]any{{"Invented Service", "westeurope"}: items("Invented Service", "westeurope", 2000)}
	server := &azuretest.Server{Parts: full, PastEnd: http.StatusNotFound, LinkPastFull: true}
	m, _, pauses, err := run(t, server, []string{"Invented Service"}, []string{"westeurope"})
	if err != nil || m.Sources[0].Rows != 2000 || m.Sources[0].Pages != 2 || len(waits(pauses)) != 0 || len(server.Requests) != 3 {
		t.Fatalf("a 404 to the page a full last page names gave %v, %+v, waits %v, requests %v", err, m, waits(pauses), server.Requests)
	}
	_, _, _, err = run(t, &azuretest.Server{Parts: parts, FirstPage: http.StatusBadRequest}, []string{"Invented Service"}, []string{"westeurope"})
	if err == nil || !strings.Contains(err.Error(), "$filter=serviceName%20eq%20%27Invented%20Service%27") || !strings.HasSuffix(err.Error(), "the API answered 400 Bad Request") {
		t.Errorf("a 400 to the first page gave %v", err)
	}
}

func TestAFilterThatMatchesNothingIsAPartWithNoPrices(t *testing.T) {
	server := &azuretest.Server{Parts: map[[2]string][]map[string]any{{"Invented Service", "westeurope"}: items("Invented Service", "westeurope", 10)}}
	m, _, pauses, err := run(t, server, []string{"Invented Service"}, []string{"northeurope", "westeurope"})
	if err != nil {
		t.Fatal(err)
	}
	// The empty first page is asked once more, a minute later, since a
	// throttled request has come back empty.
	if got := waits(pauses); !slices.Equal(got, []time.Duration{time.Minute}) || len(server.Requests) != 4 {
		t.Errorf("an empty part was asked %d times, with the waits %v", len(server.Requests), got)
	}
	empty := m.Sources[slices.IndexFunc(m.Sources, func(s prices.Source) bool { return s.Region == "northeurope" })]
	if empty.Rows != 0 || empty.Pages != 1 || slices.ContainsFunc(m.Shards, func(s prices.Shard) bool { return s.Region == "northeurope" }) {
		t.Errorf("the empty part reads %+v, and the shards %+v", empty, m.Shards)
	}
	// An empty page once in the middle is asked again; the build goes on.
	server = &azuretest.Server{Parts: map[[2]string][]map[string]any{{"Invented Service", "westeurope"}: items("Invented Service", "westeurope", 2100)}, Empty: map[int]bool{1000: true}}
	if m, _, _, err = run(t, server, []string{"Invented Service"}, []string{"westeurope"}); err != nil || m.Sources[0].Rows != 2100 {
		t.Errorf("a page empty once gave %v", err)
	}
	// A build whose every part is empty is a name the API does not know.
	_, _, _, err = run(t, server, []string{"invented service"}, []string{"westeurope"})
	if err == nil || err.Error() != "the API states no price of invented service in westeurope: a serviceName is case-sensitive, as Virtual Machines, and a region is an armRegionName, as westeurope" {
		t.Errorf("a build of no price gave %v", err)
	}
}

func TestARefusedPreviewVersionFallsBackAndSaysSo(t *testing.T) {
	server := &azuretest.Server{Parts: map[[2]string][]map[string]any{{"Virtual Machines", "westeurope"}: items("Virtual Machines", "westeurope", 30)}, RefuseVersion: APIVersion}
	m, _, _, err := run(t, server, []string{"Virtual Machines"}, []string{"westeurope"})
	if err != nil {
		t.Fatal(err)
	}
	source := m.Sources[0]
	if source.Version != FallbackVersion || !strings.Contains(source.Note, "no savings plan rates") || !strings.Contains(source.URL, "api-version="+FallbackVersion) {
		t.Errorf("the manifest states the part as %+v", source)
	}
	// The invented server states savings plan rates under any version; the
	// build keeps none from an answer of a version that does not promise them.
	if slices.ContainsFunc(m.Shards, func(s prices.Shard) bool { return s.Class == prices.ClassSavingsPlan }) {
		t.Errorf("savings plan rates were kept from a %s answer", FallbackVersion)
	}
}

func TestAPriceStatedTwiceIsKeptOnceAndOneStatedTwiceWithTwoValuesRefused(t *testing.T) {
	same := items("Invented Service", "westeurope", 1200)
	same = append(same, same[4])
	m, _, _, err := run(t, &azuretest.Server{Parts: map[[2]string][]map[string]any{{"Invented Service", "westeurope"}: same}}, []string{"Invented Service"}, []string{"westeurope"})
	if err != nil {
		t.Fatal(err)
	}
	if m.Sources[0].Rows != 1201 || m.Sources[0].DuplicateRows != 1 {
		t.Errorf("a price stated twice the same gave %d prices read and %d repeated, want 1201 and 1", m.Sources[0].Rows, m.Sources[0].DuplicateRows)
	}
	differ := items("Invented Service", "westeurope", 1200)
	again := maps.Clone(differ[4])
	again["retailPrice"] = json.Number("0.2")
	differ = append(differ, again)
	_, _, _, err = run(t, &azuretest.Server{Parts: map[[2]string][]map[string]any{{"Invented Service", "westeurope"}: differ}}, []string{"Invented Service"}, []string{"westeurope"})
	if err == nil || !strings.Contains(err.Error(), "is stated twice, as prices 5 and 1201, with different values") {
		t.Errorf("a price stated twice with two values gave %v", err)
	}
}

// TestOneMeterUnderTwoNamesIsTwoPrices reads one storage meter that Azure
// states under two meter names, each at its own price, as it states the
// meter of a blob's read operations and its other operations: two prices,
// and no price stated twice.
func TestOneMeterUnderTwoNamesIsTwoPrices(t *testing.T) {
	stated := items("Storage", "westeurope", 1)
	stated[0]["meterName"], stated[0]["unitOfMeasure"] = "Read Operations", "10K"
	other := maps.Clone(stated[0])
	other["meterName"], other["retailPrice"], other["unitPrice"] = "All Other Operations", json.Number("0.3"), json.Number("0.3")
	m, out, _, err := run(t, &azuretest.Server{Parts: map[[2]string][]map[string]any{{"Storage", "westeurope"}: append(stated, other)}}, []string{"Storage"}, []string{"westeurope"})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := prices.ReadShard(filepath.Join(out, m.BundleID, "azure/Storage/westeurope", prices.ClassOnDemand+".parquet"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, row := range rows {
		got = append(got, row.SkuPriceId+" "+row.UnitPrice+" "+row.PricingUnit)
	}
	slices.Sort(got)
	if m.Sources[0].DuplicateRows != 0 || !slices.Equal(got, []string{
		"00000000-0000-4000-8000-000000000000/TESTPRODUCT/0000/All Other Operations/Consumption/0 0.3 10000 Units",
		"00000000-0000-4000-8000-000000000000/TESTPRODUCT/0000/Read Operations/Consumption/0 0.1000 10000 Units",
	}) {
		t.Errorf("one meter under two names gave %q, %d repeated", got, m.Sources[0].DuplicateRows)
	}
}

// TestACountOfOperationsKeepsItsCount writes a price per 10,000 or per
// million operations per that count, and keeps a count per month, whose unit
// Costroid does not map, with the refusal a lookup gives.
func TestACountOfOperationsKeepsItsCount(t *testing.T) {
	stated := items("Storage", "westeurope", 30)
	for i, unit := range []string{"10K", "1M", "10M", "10K/Month", "10", "1 GB Second", "1 GiB Second", "1", "1 Rotation", "1 Second", "1K", "1 Minute", "100K", "1 MB", "100 Hours"} {
		stated[2*i]["unitOfMeasure"] = unit
	}
	m, out, _, err := run(t, &azuretest.Server{Parts: map[[2]string][]map[string]any{{"Storage", "westeurope"}: stated[:29]}}, []string{"Storage"}, []string{"westeurope"})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := prices.ReadShard(filepath.Join(out, m.BundleID, "azure/Storage/westeurope", prices.ClassOnDemand+".parquet"))
	if err != nil {
		t.Fatal(err)
	}
	units := map[string]string{}
	for _, row := range rows {
		units[row.ProviderUnit] = row.PricingUnit
		if row.UnitRefusal != nil {
			units[row.ProviderUnit] = *row.UnitRefusal
		}
	}
	if !maps.Equal(units, map[string]string{"1": "Units", "10": "10 Units", "1K": "1000 Units", "10K": "10000 Units", "100K": "100000 Units", "1M": "1000000 Units", "10M": "10000000 Units", "1 Hour": "Hours", "100 Hours": "100 Hours", "1 MB": "MB", "1 GB Second": "GB-Seconds", "1 GiB Second": "GiB-Seconds", "1 Rotation": "Units", "1 Minute": "Minutes", "1 Second": "Seconds",
		"10K/Month": `Azure states the unit "10K/Month", which Costroid does not map to a FOCUS unit`}) {
		t.Errorf("the units read %q", units)
	}
}

// TestAPlansStorageIsReadOnlyForItsDisks narrows Storage as a build for a
// plan does: the build asks for the disk products alone and keeps no other
// price, while a build of every price keeps them all.
func TestAPlansStorageIsReadOnlyForItsDisks(t *testing.T) {
	stated := items("Storage", "westeurope", 5)
	for i, product := range []string{"Standard SSD Managed Disks", "General Block Blob v2", "Ultra Disks", "Azure Premium SSD v2", "Ultra Disks Reserved"} {
		stated[i]["productName"] = product
	}
	server := &azuretest.Server{Parts: map[[2]string][]map[string]any{{"Storage", "westeurope"}: stated}}
	products := func(narrow map[string]string) []string {
		t.Helper()
		m, out, _, err := runNarrowed(t, server, []string{"Storage"}, []string{"westeurope"}, narrow)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, shard := range m.Shards {
			if !slices.Contains(prices.Classes, shard.Class) {
				continue
			}
			rows, err := prices.ReadShard(filepath.Join(out, m.BundleID, "azure/Storage/westeurope", shard.Class+".parquet"))
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range rows {
				var attributes map[string]string
				if err := json.Unmarshal([]byte(row.SkuAttributes), &attributes); err != nil {
					t.Fatal(err)
				}
				if !slices.Contains(names, attributes["productName"]) {
					names = append(names, attributes["productName"])
				}
			}
		}
		slices.Sort(names)
		return names
	}
	if got := products(ForPlan); !slices.Equal(got, []string{"Azure Premium SSD v2", "General Block Blob v2", "Standard SSD Managed Disks", "Ultra Disks"}) {
		t.Errorf("a plan's read of Storage kept %q", got)
	}
	if last := server.Requests[len(server.Requests)-1]; !strings.Contains(last, "%20and%20%28contains%28productName") {
		t.Errorf("a plan's read of Storage asked %s", last)
	}
	if got := products(nil); len(got) != 5 {
		t.Errorf("a read of every price kept %q", got)
	}
}

// TestThePricesStatedWithNoRegionAreReadUnderANameOfTheirOwn builds the
// licences of images, whose armRegionName is empty, as a build for a plan
// does: Red Hat's and those of SQL Server, under NoRegion.
func TestThePricesStatedWithNoRegionAreReadUnderANameOfTheirOwn(t *testing.T) {
	const service = "Virtual Machines Licenses"
	stated := items(service, "", 4)
	for i, product := range []string{"Red Hat Enterprise Linux", "SQL Server Linux Web", "Red Hat Enterprise Linux with HA", "SLES"} {
		stated[i]["productName"] = product
	}
	server := &azuretest.Server{Parts: map[[2]string][]map[string]any{{service, ""}: stated, {service, NoRegion}: items(service, NoRegion, 5)}}
	m, out, _, err := runNarrowed(t, server, []string{service}, []string{NoRegion}, ForPlan)
	if err != nil {
		t.Fatal(err)
	}
	if source := m.Sources[0]; source.Rows != 2 || source.Region != NoRegion || !strings.Contains(source.URL, "armRegionName%20eq%20%27%27%20and%20%28productName%20eq%20%27Red%20Hat%20Enterprise%20Linux%27%20or%20") {
		t.Errorf("the part reads %+v", source)
	}
	rows, err := prices.ReadShard(filepath.Join(out, m.BundleID, "azure", service, NoRegion, prices.ClassOnDemand+".parquet"))
	if err != nil {
		t.Fatal(err)
	}
	var named []string
	for _, row := range rows {
		name, _, _ := strings.Cut(row.SkuPriceDescription, ", ")
		named = append(named, name)
		if row.PricingRegionId != nil {
			t.Errorf("%s states a region, %s", name, *row.PricingRegionId)
		}
	}
	slices.Sort(named)
	if !slices.Equal(named, []string{"Red Hat Enterprise Linux", "SQL Server Linux Web"}) {
		t.Errorf("the shard holds %q", named)
	}
}

// TestARefusedNarrowedFilterReadsTheWholeServiceAndSaysSo refuses the clause
// a plan's read of Storage adds, as the API might: the build reads every
// Storage price instead, and the manifest says why.
func TestARefusedNarrowedFilterReadsTheWholeServiceAndSaysSo(t *testing.T) {
	stated := items("Storage", "westeurope", 4)
	for i, product := range []string{"Standard SSD Managed Disks", "General Block Blob v2", "Tables", "Queues"} {
		stated[i]["productName"] = product
	}
	server := &azuretest.Server{Parts: map[[2]string][]map[string]any{{"Storage", "westeurope"}: stated}, RefuseOr: true}
	m, _, _, err := runNarrowed(t, server, []string{"Storage"}, []string{"westeurope"}, ForPlan)
	if err != nil {
		t.Fatal(err)
	}
	source := m.Sources[0]
	if source.Rows != 4 || !strings.HasPrefix(source.Note, "the API answered 400 Bad Request to "+RetailPrices+"?api-version=") ||
		!strings.HasSuffix(source.Note, "; read the whole service") || strings.Contains(source.URL, "productName") {
		t.Errorf("the part reads %+v", source)
	}
	if first, last := server.Requests[0], server.Requests[len(server.Requests)-1]; !strings.Contains(first, "%20or%20") || strings.Contains(last, "productName") {
		t.Errorf("the build asked %s first and %s last", first, last)
	}
	// A refusal of a filter that adds no clause still stops the build.
	server = &azuretest.Server{Parts: map[[2]string][]map[string]any{{"Storage", "westeurope"}: stated}, FirstPage: http.StatusBadRequest}
	if _, _, _, err := runNarrowed(t, server, []string{"Storage"}, []string{"westeurope"}, ForPlan); err == nil || len(server.Requests) != 2 {
		t.Errorf("a refusal of the whole service's first page gave %v after %d requests", err, len(server.Requests))
	}
}

func TestASUSEReservationIsPaidAtOnceAndOthersAtOnceOrMonthly(t *testing.T) {
	suse := items("Virtual Machines", "westeurope", 8)
	suse[3]["productName"] = "Invented Series SUSE Linux Enterprise Server"
	m, out, _, err := run(t, &azuretest.Server{Parts: map[[2]string][]map[string]any{{"Virtual Machines", "westeurope"}: suse}}, []string{"Virtual Machines"}, []string{"westeurope"})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := prices.ReadShard(filepath.Join(out, m.BundleID, "azure/Virtual Machines/westeurope/commitment.parquet"))
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, row := range rows {
		ids = append(ids, row.SkuPriceId)
	}
	slices.Sort(ids)
	want := []string{
		"00000000-0000-4000-8000-000000000001/TESTPRODUCT/0001/D1 invented/Reservation/0/3Years/AllUpfront",
		"00000000-0000-4000-8000-000000000003/TESTPRODUCT/0001/D3 invented/Reservation/0/3Years/AllUpfront",
		"00000000-0000-4000-8000-000000000003/TESTPRODUCT/0001/D3 invented/Reservation/0/3Years/NoUpfront",
	}
	if !slices.Equal(ids, want) {
		t.Errorf("the reservations are %v, want %v", ids, want)
	}
}

func TestATermOfAnyWholeNumberOfYearsIsReadAndAPriceOfAnotherShapeIsLeftOutAndNamed(t *testing.T) {
	shaped := items("Virtual Machines", "westeurope", 8)
	shaped[3]["reservationTerm"] = "10 Years"
	shaped[0]["savingsPlan"] = []map[string]any{{"unitPrice": json.Number("0.0400"), "retailPrice": json.Number("0.0400"), "term": "10 Years"}}
	shaped[1]["effectiveStartDate"] = "soon"
	shaped[2]["type"] = "Invented Type"
	shaped[7]["reservationTerm"] = "18 Months"
	shaped[5]["currencyCode"] = "EUR"
	m, out, _, err := run(t, &azuretest.Server{Parts: map[[2]string][]map[string]any{{"Virtual Machines", "westeurope"}: shaped}}, []string{"Virtual Machines"}, []string{"westeurope"})
	if err != nil {
		t.Fatal(err)
	}
	source := m.Sources[0]
	want := []string{
		`meter 00000000-0000-4000-8000-000000000000: effectiveStartDate "soon", not an RFC 3339 time`,
		`meter 00000000-0000-4000-8000-000000000001: the type "Invented Type", which this build does not read`,
		`meter 00000000-0000-4000-8000-000000000002: priced in "EUR", and the build reads USD prices`,
		`meter 00000000-0000-4000-8000-000000000003: the reservation term "18 Months", which this build does not read`,
	}
	if source.Unread != 4 || !slices.Equal(source.UnreadReasons, want) {
		t.Errorf("the manifest states %d prices left out unread, for %q", source.Unread, source.UnreadReasons)
	}
	var terms []string
	for _, class := range []string{prices.ClassCommitment, prices.ClassSavingsPlan} {
		rows, err := prices.ReadShard(filepath.Join(out, m.BundleID, "azure/Virtual Machines/westeurope", class+".parquet"))
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if row.SkuId == "00000000-0000-4000-8000-000000000001" || row.SkuId == "00000000-0000-4000-8000-000000000000" {
				terms = append(terms, row.SkuPriceId)
			}
			if row.SkuId == "00000000-0000-4000-8000-000000000001" && (row.PurchaseDurationType == nil || *row.PurchaseDurationType != "10 Years") {
				t.Errorf("a ten-year reservation states the duration %v", row.PurchaseDurationType)
			}
		}
	}
	slices.Sort(terms)
	if !slices.Equal(terms, []string{
		"00000000-0000-4000-8000-000000000000/TESTPRODUCT/0000/D0 invented/SavingsPlan/0/10Years",
		"00000000-0000-4000-8000-000000000001/TESTPRODUCT/0001/D1 invented/Reservation/0/10Years/AllUpfront",
		"00000000-0000-4000-8000-000000000001/TESTPRODUCT/0001/D1 invented/Reservation/0/10Years/NoUpfront",
	}) {
		t.Errorf("the ten-year terms are %v", terms)
	}
}

func TestATermIsAWholeNumberOfYears(t *testing.T) {
	for term, want := range map[string]bool{
		"1 Year": true, "3 Years": true, "5 Years": true, "10 Years": true,
		"1 Years": false, "3 Year": false, "0 Years": false, "-1 Years": false, "03 Years": false,
		"1.5 Years": false, "18 Months": false, "Years": false, "10Years": false, "10 years": false, "": false,
	} {
		if got, ok := years(term); ok != want || ok && got != term {
			t.Errorf("%q reads %q, %v", term, got, ok)
		}
	}
}

func TestAPriceStatedWithAnExponentIsWrittenPlainAndANegativeOneRefused(t *testing.T) {
	for number, want := range map[string]string{"6E-05": "0.00006", "1.5e2": "150", "0.10": "0.10", "12": "12"} {
		got, err := plain(json.Number(number))
		if err != nil || got != want {
			t.Errorf("%s reads %q, %v; want %s", number, got, err, want)
		}
	}
	if _, err := plain("-0.1"); err == nil {
		t.Error("a negative price was read")
	}
}

// keptHashes are the bytes the invented prices of one part build into. CI
// runs this test on linux/amd64 and linux/arm64. The manifest is left out: it
// names the test server's address, which changes from run to run.
var keptHashes = map[string]string{
	"azure/Virtual Machines/westeurope/attributes.parquet":  "5a890f986c62a2a9aa2025af2e7679b2c3e04ac13bb47a1a45ae5d6432976dc7",
	"azure/Virtual Machines/westeurope/commitment.parquet":  "0eff02454c1505a36337d87997abb4bcb812a044a7ba614fc935cde9846c8f5f",
	"azure/Virtual Machines/westeurope/ondemand.parquet":    "29add87d4a77500d019f660071c5556e3022f2a15ec64cd5fd837477694e1f54",
	"azure/Virtual Machines/westeurope/savingsplan.parquet": "56a36127e86ca1ffb3f5b2d3bb279de6fcc545ad06409722bae623011ede9ef6",
}

func TestThePricesOfAPartGiveTheSameShardsOnEveryRunAndMachine(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(0))
	var first map[string]string
	for i, procs := range []int{1, 8} {
		runtime.GOMAXPROCS(procs)
		server := &azuretest.Server{Parts: map[[2]string][]map[string]any{{"Virtual Machines", "westeurope"}: items("Virtual Machines", "westeurope", 2500)}}
		m, _, _, err := run(t, server, []string{"Virtual Machines"}, []string{"westeurope"})
		if err != nil {
			t.Fatal(err)
		}
		hashes := map[string]string{}
		for _, shard := range m.Shards {
			hashes[shard.Path] = shard.SHA256
		}
		if i == 0 {
			first = hashes
		} else if !maps.Equal(first, hashes) {
			t.Fatalf("the second build differs from the first:\n%v\n%v", first, hashes)
		}
	}
	for _, path := range slices.Sorted(maps.Keys(first)) {
		if keptHashes[path] != first[path] {
			t.Errorf("%s has sha256 %s on %s/%s, and the kept hash is %s", path, first[path], runtime.GOOS, runtime.GOARCH, keptHashes[path])
		}
	}
	if len(first) != len(keptHashes) {
		t.Errorf("the bundle holds %d shards, and %d hashes are kept", len(first), len(keptHashes))
	}
}
