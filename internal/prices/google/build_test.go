package google

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/google/googletest"
)

const computeID = "TEST-0000-COMPUTE"

// skus is n invented SKUs of Compute Engine, spread over three regions.
func skus(n int) []map[string]any {
	regions := []string{"europe-west3", "europe-west1", "us-central1"}
	all := make([]map[string]any, n)
	for i := range all {
		all[i] = googletest.SKU("Compute Engine", regions[i%3], i)
	}
	return all
}

// run builds from server into a new directory, recording each pause.
func run(t *testing.T, server *googletest.Server, client *http.Client, locations []string) (*prices.Manifest, string, []time.Duration, error) {
	t.Helper()
	listening := httptest.NewServer(server)
	t.Cleanup(listening.Close)
	if client == nil {
		client = listening.Client()
	}
	out := t.TempDir()
	builder, err := prices.NewBuilder(out)
	if err != nil {
		t.Fatal(err)
	}
	defer builder.Abort()
	var pauses []time.Duration
	result, err := Build(context.Background(), Options{
		Endpoint: listening.URL + "/v1", Key: googletest.Key, Services: []string{"Compute Engine"}, Locations: locations, Classes: prices.Classes,
		Client: client, Now: func() time.Time { return time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC) },
		Sleep: func(_ context.Context, d time.Duration) error { pauses = append(pauses, d); return nil },
	}, builder)
	if err != nil {
		return nil, out, pauses, err
	}
	m, err := builder.Finish(prices.Manifest{
		Generator: prices.Generator{Name: "costroid", Version: "test", Commit: "0000000"}, BuiltAt: "2026-12-20T12:00:00Z",
		Request: prices.Request{Provider: Provider, Services: []string{"Compute Engine"}, Regions: locations, Classes: prices.Classes}, Sources: result.Sources,
	}, nil)
	return m, out, pauses, err
}

// waits leaves out the one-second pauses between requests.
func waits(pauses []time.Duration) []time.Duration {
	return slices.DeleteFunc(slices.Clone(pauses), func(d time.Duration) bool { return d == time.Second })
}

func compute(list []map[string]any) []googletest.Service {
	return []googletest.Service{{ID: computeID, DisplayName: "Compute Engine", SKUs: list}}
}

func TestEveryPageIsReadAndEachSKUReachesTheShardOfItsPlace(t *testing.T) {
	list := skus(12000)
	global := googletest.SKU("Compute Engine", "global", 90001)
	global["geoTaxonomy"] = map[string]any{"type": "GLOBAL"}
	multi := googletest.SKU("Compute Engine", "europe", 90002)
	multi["geoTaxonomy"] = map[string]any{"type": "MULTI_REGIONAL", "regions": []string{"europe-west1", "europe-west3", "europe-west4"}}
	asia := googletest.SKU("Compute Engine", "asia", 90003)
	asia["geoTaxonomy"] = map[string]any{"type": "MULTI_REGIONAL", "regions": []string{"asia-east1"}}
	list = append(list, global, multi, asia)
	server := &googletest.Server{Services: compute(list)}
	m, out, pauses, err := run(t, server, nil, []string{"europe-west3"})
	if err != nil {
		t.Fatal(err)
	}
	// The services, then three pages of SKUs.
	if len(server.Queries) != 4 || !strings.Contains(server.Queries[3], "pageToken=page-10000") || len(waits(pauses)) != 0 {
		t.Errorf("the build asked %q, with the waits %v", server.Queries, waits(pauses))
	}
	places := map[string]int64{}
	for _, source := range m.Sources {
		places[source.Region] = source.Rows
		if source.URL != CatalogAPI+"/services/"+computeID+"/skus" || source.Pages != 3 || source.Version != Version || source.NotAsked != 8001 {
			t.Errorf("the manifest states %+v", source)
		}
	}
	if len(places) != 3 || places["europe-west3"] != 4000 || places[Global] != 1 || places["europe"] != 1 {
		t.Errorf("the build wrote the places %v", places)
	}
	rows, err := prices.ReadShard(filepath.Join(out, m.BundleID, "google/Compute Engine/europe-west3/ondemand.parquet"))
	if err != nil {
		t.Fatal(err)
	}
	first := rows[slices.IndexFunc(rows, func(r prices.Row) bool { return r.SkuId == "0000-0000-0000" })]
	if first.UnitPrice != "0.01" || first.SkuPriceId != "0000-0000-00000" || first.PricingUnit != "Hours" || first.ProviderUnit != "h" ||
		*first.PricingRegionId != "europe-west3" || first.ServiceProviderName != "Google Cloud" || first.PricingServiceName != "Compute Engine" ||
		*first.SkuPriceEffectiveStart != "2026-12-01T08:00:00Z" || first.SourceUrl != CatalogAPI+"/services/"+computeID+"/skus" ||
		first.TermAttributes != `{"aggregationCount":"1","aggregationInterval":"DAILY","aggregationLevel":"ACCOUNT","displayQuantity":"1","usageType":"OnDemand"}` {
		t.Errorf("a SKU's row reads %+v", first)
	}
	var attributes map[string]string
	if err := json.Unmarshal([]byte(first.SkuAttributes), &attributes); err != nil || attributes["description"] != "Invented Instance Core 0 running in Test City" || attributes["usageType"] != "OnDemand" || attributes["geoTaxonomy"] != "REGIONAL" {
		t.Errorf("its attributes read %v (%v)", attributes, err)
	}
}

// TestAPriceOfSeveralRegionsIsInTheShardOfEach builds a SKU Google sells in
// three regions at once, as it names the VMs of its first three American
// ones: each region asked for has the price, and no place is named by the
// three joined, where nothing would look for it.
func TestAPriceOfSeveralRegionsIsInTheShardOfEach(t *testing.T) {
	americas := googletest.SKU("Compute Engine", "us-central1", 90004)
	americas["description"] = "E2 Instance Core running in Americas"
	americas["serviceRegions"] = []string{"us-central1", "us-east1", "us-west1"}
	americas["geoTaxonomy"] = map[string]any{"type": "MULTI_REGIONAL", "regions": []string{"us-central1", "us-east1", "us-west1"}}
	server := &googletest.Server{Services: compute([]map[string]any{americas})}
	m, _, _, err := run(t, server, nil, []string{"us-central1", "us-west1", "europe-west3"})
	if err != nil {
		t.Fatal(err)
	}
	places := map[string]int64{}
	for _, source := range m.Sources {
		places[source.Region] = source.Rows
	}
	if len(places) != 2 || places["us-central1"] != 1 || places["us-west1"] != 1 {
		t.Errorf("the build wrote the places %v", places)
	}
}

func TestAPriceIsUnitsAndBillionthsExactly(t *testing.T) {
	for _, c := range []struct{ units, nanos, want string }{
		{"1", "750000000", "1.75"}, {"0", "0", "0"}, {"", "1", "0.000000001"}, {"12", "", "12"},
		{"0", "999999999", "0.999999999"}, {"3", "40000", "3.00004"},
	} {
		if got, err := Amount(c.units, c.nanos); err != nil || got != c.want {
			t.Errorf("units %q and nanos %q read as %q (%v), not %s", c.units, c.nanos, got, err, c.want)
		}
	}
	for _, c := range [][2]string{{"1.5", "0"}, {"0", "1000000000"}, {"-1", "0"}, {"0", "-5"}, {"x", "0"}, {"0", "0.5"}} {
		if got, err := Amount(c[0], c[1]); err == nil {
			t.Errorf("units %q and nanos %q read as %q", c[0], c[1], got)
		}
	}
}

// TestASpaceBeforeADescriptionIsNotPartOfIt: Google writes one before the
// description of a few SKUs, and a mapping names how a description starts.
func TestASpaceBeforeADescriptionIsNotPartOfIt(t *testing.T) {
	spaced := googletest.SKU("Compute Engine", "europe-west3", 7)
	want := spaced["description"].(string)
	spaced["description"] = " " + want
	m, out, _, err := run(t, &googletest.Server{Services: compute([]map[string]any{spaced})}, nil, []string{"europe-west3"})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := prices.ReadShard(filepath.Join(out, m.BundleID, "google/Compute Engine/europe-west3/ondemand.parquet"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].SkuPriceDescription != want || !strings.Contains(rows[0].SkuAttributes, `"description":"`+want+`"`) {
		t.Errorf("the rows read %+v, and the description is %q", rows, want)
	}
}

func TestEachTierIsARowThatEndsWhereTheNextStarts(t *testing.T) {
	tiered := googletest.SKU("Compute Engine", "europe-west3", 7)
	expression := tiered["pricingInfo"].([]map[string]any)[0]["pricingExpression"].(map[string]any)
	expression["usageUnit"] = "GiBy.mo"
	expression["tieredRates"] = []map[string]any{
		{"startUsageAmount": json.Number("0"), "unitPrice": map[string]any{"currencyCode": "USD", "units": "0", "nanos": json.Number("0")}},
		{"startUsageAmount": json.Number("1024"), "unitPrice": map[string]any{"currencyCode": "USD", "units": "0", "nanos": json.Number("20000000")}},
		{"startUsageAmount": json.Number("1E+4"), "unitPrice": map[string]any{"currencyCode": "USD", "units": "0", "nanos": json.Number("15000000")}},
	}
	m, out, _, err := run(t, &googletest.Server{Services: compute([]map[string]any{tiered})}, nil, []string{"europe-west3"})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := prices.ReadShard(filepath.Join(out, m.BundleID, "google/Compute Engine/europe-west3/ondemand.parquet"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, row := range rows {
		maximum := "-"
		if row.QuantityTierMaximum != nil {
			maximum = *row.QuantityTierMaximum
		}
		got = append(got, row.SkuPriceId+" "+row.QuantityTierMinimum+" "+maximum+" "+row.UnitPrice+" "+row.PricingUnit)
	}
	slices.Sort(got)
	want := []string{"0007-0000-00000 0 1024 0 GiB-Months", "0007-0000-000010000 10000 - 0.015 GiB-Months", "0007-0000-00001024 1024 10000 0.02 GiB-Months"}
	if !slices.Equal(got, want) {
		t.Errorf("the tiers read %q, not %q", got, want)
	}
}

func TestACommitmentIsAMonthlyPaidPurchaseInItsOwnShard(t *testing.T) {
	commitment := googletest.SKU("Compute Engine", "europe-west3", 3)
	commitment["category"].(map[string]any)["usageType"] = "Commit3Yr"
	spot := googletest.SKU("Compute Engine", "europe-west3", 4)
	spot["category"].(map[string]any)["usageType"] = "Preemptible"
	m, out, _, err := run(t, &googletest.Server{Services: compute([]map[string]any{commitment, spot})}, nil, []string{"europe-west3"})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := prices.ReadShard(filepath.Join(out, m.BundleID, "google/Compute Engine/europe-west3/commitment.parquet"))
	if err != nil || len(rows) != 1 {
		t.Fatalf("the commitment shard holds %d rows (%v)", len(rows), err)
	}
	row := rows[0]
	if row.ChargeCategory != prices.ChargePurchase || *row.PurchaseDurationType != "3 Years" || *row.PurchasePaymentModel != "No Upfront" || *row.CommitmentDiscountCategory != prices.CommitmentUsage {
		t.Errorf("a commitment reads %+v", row)
	}
	onDemand, err := prices.ReadShard(filepath.Join(out, m.BundleID, "google/Compute Engine/europe-west3/ondemand.parquet"))
	if err != nil || len(onDemand) != 1 || !strings.Contains(onDemand[0].SkuAttributes, `"usageType":"Preemptible"`) {
		t.Errorf("the on-demand shard holds %+v (%v)", onDemand, err)
	}
}

func TestASKUWhoseShapeTheBuildCannotReadIsLeftOutAndCounted(t *testing.T) {
	list := skus(6)
	list[0]["category"].(map[string]any)["usageType"] = "Commit1Mo"
	info := list[3]["pricingInfo"].([]map[string]any)
	list[3]["pricingInfo"] = append(info, info[0])
	rates := info[0]["pricingExpression"].(map[string]any)["tieredRates"].([]map[string]any)
	list[3]["pricingInfo"].([]map[string]any)[0] = map[string]any{"effectiveTime": "2026-12-01T08:00:00Z", "pricingExpression": map[string]any{"usageUnit": "h", "tieredRates": rates}}
	odd := googletest.SKU("Compute Engine", "europe-west3", 9)
	odd["pricingInfo"].([]map[string]any)[0]["pricingExpression"].(map[string]any)["usageUnit"] = "GBy.s"
	list = append(list, odd)
	m, out, _, err := run(t, &googletest.Server{Services: compute(list)}, nil, []string{"europe-west3"})
	if err != nil {
		t.Fatal(err)
	}
	source := m.Sources[0]
	if source.Unread != 2 || len(source.UnreadReasons) != 2 || !strings.Contains(source.UnreadReasons[0], `the usage type "Commit1Mo"`) || !strings.Contains(source.UnreadReasons[1], "2 pricing infos") {
		t.Errorf("the manifest states %+v", source)
	}
	rows, err := prices.ReadShard(filepath.Join(out, m.BundleID, "google/Compute Engine/europe-west3/ondemand.parquet"))
	if err != nil {
		t.Fatal(err)
	}
	refused := rows[slices.IndexFunc(rows, func(r prices.Row) bool { return r.SkuId == "0009-0000-0000" })]
	if refused.UnitRefusal == nil || !strings.Contains(*refused.UnitRefusal, `"GBy.s"`) {
		t.Errorf("a row of a unit not understood reads %+v", refused)
	}
}

func TestAFailedPageIsAskedAgainAfterEachWait(t *testing.T) {
	// Each request is counted: the services, then the first page of SKUs and
	// each retry of it.
	server := &googletest.Server{Services: compute(skus(10)), Status: map[int]int{2: 503, 3: 503, 4: 503, 5: 503}, Body: `{"error":{"code":503,"status":"UNAVAILABLE"}}`}
	_, _, pauses, err := run(t, server, nil, []string{"europe-west3"})
	if err == nil || !strings.Contains(err.Error(), "503 Service Unavailable UNAVAILABLE, after 3 retries") || !slices.Equal(waits(pauses), []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute}) {
		t.Errorf("a page that kept failing gave %v, with the waits %v", err, waits(pauses))
	}
	flaky := &googletest.Server{Services: compute(skus(10)), Status: map[int]int{2: 429}}
	if _, _, pauses, err := run(t, flaky, nil, []string{"europe-west3"}); err != nil || !slices.Equal(waits(pauses), []time.Duration{time.Minute}) {
		t.Errorf("a page that answered on its retry gave %v, with the waits %v", err, waits(pauses))
	}
}

func TestARepeatedPageTokenStopsTheBuild(t *testing.T) {
	server := &googletest.Server{Services: compute(skus(30)), PageSize: 10, RepeatToken: true}
	if _, _, _, err := run(t, server, nil, []string{"europe-west3"}); err == nil || !strings.Contains(err.Error(), "a page repeats") {
		t.Errorf("a repeated token gave %v", err)
	}
}

func TestAServiceTheAPIDoesNotNameIsRefused(t *testing.T) {
	server := &googletest.Server{Services: []googletest.Service{{ID: "X", DisplayName: "Compute engine"}}}
	if _, _, _, err := run(t, server, nil, []string{"europe-west3"}); err == nil || !strings.Contains(err.Error(), `names no service "Compute Engine"`) {
		t.Errorf("an unnamed service gave %v", err)
	}
}

func TestABuildWithNoKeyFailsWithTheSentenceThatSaysWhatItNeeds(t *testing.T) {
	builder, err := prices.NewBuilder(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer builder.Abort()
	if _, err := Build(context.Background(), Options{Services: Services, Locations: []string{"europe-west3"}}, builder); err == nil || err.Error() != NeedsKey {
		t.Errorf("a build with no key gave %v", err)
	}
}

// timeoutTransport fails every request as a timeout does, with an error
// whose text names the request's URL and a header, as a client's might.
type timeoutTransport struct{}

type timeoutError struct{ text string }

func (e timeoutError) Error() string   { return e.text }
func (e timeoutError) Timeout() bool   { return true }
func (e timeoutError) Temporary() bool { return true }

func (timeoutTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return nil, timeoutError{text: r.URL.String() + " " + r.Header.Get("X-Goog-Api-Key") + ": i/o timeout"}
}

func TestTheKeyTravelsInAHeaderAndNowhereElse(t *testing.T) {
	server := &googletest.Server{Services: compute(skus(12)), PageSize: 5}
	m, out, _, err := run(t, server, nil, []string{"europe-west3"})
	if err != nil {
		t.Fatal(err)
	}
	for i, query := range server.Queries {
		if server.Keys[i] != googletest.Key || strings.Contains(query, "key") || strings.Contains(query, googletest.Key) {
			t.Errorf("request %d carried the key header %q and the query %q", i+1, server.Keys[i], query)
		}
	}
	text, _ := m.Marshal()
	if strings.Contains(string(text), googletest.Key) {
		t.Error("the manifest holds the key")
	}
	err = filepath.WalkDir(out, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(data), googletest.Key) {
			t.Errorf("%s holds the key", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestNoAnswerOfTheAPIPutsTheKeyInAnError(t *testing.T) {
	// An error body that quotes the key, as an API might quote what it was
	// sent.
	echo := `{"error":{"code":400,"message":"API key ` + googletest.Key + ` not valid","status":"INVALID_ARGUMENT","details":[{"reason":"API_KEY_INVALID"}]}}`
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("the build followed a redirect, with the key header %q", r.Header.Get("X-Goog-Api-Key"))
	}))
	t.Cleanup(elsewhere.Close)
	cases := []struct {
		name   string
		server *googletest.Server
		client *http.Client
		want   string
	}{
		{"400", &googletest.Server{Status: map[int]int{1: 400}, Body: echo}, nil, "400 Bad Request INVALID_ARGUMENT (API_KEY_INVALID)"},
		{"401", &googletest.Server{Status: map[int]int{1: 401}, Body: echo}, nil, "the key in " + KeyVariable + " was refused"},
		{"403", &googletest.Server{Status: map[int]int{1: 403}, Body: `{"error":{"code":403,"status":"PERMISSION_DENIED","details":[{"reason":"ACCESS_DENIED"}]}}`}, nil, "403 Forbidden PERMISSION_DENIED (ACCESS_DENIED): the key in " + KeyVariable + " was refused, or the Cloud Billing API is not enabled in its project"},
		{"404", &googletest.Server{Status: map[int]int{1: 404}, Body: echo}, nil, "404 Not Found"},
		{"429", &googletest.Server{Status: map[int]int{1: 429, 2: 429, 3: 429, 4: 429}, Body: echo}, nil, "429 Too Many Requests"},
		{"500", &googletest.Server{Status: map[int]int{1: 500, 2: 500, 3: 500, 4: 500}, Body: echo}, nil, "500 Internal Server Error"},
		{"redirect", &googletest.Server{Redirect: 1, Location: elsewhere.URL + "/v1/services?key=" + googletest.Key}, nil, "a redirect, which the build does not follow"},
		{"malformed", &googletest.Server{Status: map[int]int{1: 200, 2: 200, 3: 200, 4: 200}, Body: "<html>" + googletest.Key + "</html>"}, nil, "the answer is not a JSON object"},
		{"timeout", &googletest.Server{}, &http.Client{Transport: timeoutTransport{}}, "the request timed out"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, _, err := run(t, c.server, c.client, []string{"europe-west3"})
			if err == nil {
				t.Fatal("the build succeeded")
			}
			if strings.Contains(err.Error(), googletest.Key) || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), CatalogAPI+"/services") {
				t.Errorf("the error reads %q, and should name %q and the page, never the key", err, c.want)
			}
		})
	}
	// An error whose text holds the key loses it.
	b := &build{key: googletest.Key}
	if err := b.scrub(errors.New("quoted " + googletest.Key)); strings.Contains(err.Error(), googletest.Key) {
		t.Errorf("scrub left %q", err)
	}
}

// TestAReasonThatQuotesTheKeyLosesIt reads a SKU whose usage type quotes
// the key, as an answer might quote what it was sent: the manifest names
// the SKU as unread, and its reason holds no key.
func TestAReasonThatQuotesTheKeyLosesIt(t *testing.T) {
	list := skus(6)
	list[0]["category"].(map[string]any)["usageType"] = "Echo " + googletest.Key
	m, _, _, err := run(t, &googletest.Server{Services: compute(list)}, nil, []string{"europe-west3"})
	if err != nil {
		t.Fatal(err)
	}
	reasons := strings.Join(m.Sources[0].UnreadReasons, "; ")
	if m.Sources[0].Unread != 1 || strings.Contains(reasons, googletest.Key) || !strings.Contains(reasons, "[the API key]") {
		t.Errorf("the manifest states %d unread: %q", m.Sources[0].Unread, reasons)
	}
}

// TestAMirrorThatWouldSendTheKeyInTheClearIsRefused builds from mirrors:
// an https one, or an http one on this machine, gets the key; any other is
// refused before a request is sent, and the refusal names the mirror
// without its query.
func TestAMirrorThatWouldSendTheKeyInTheClearIsRefused(t *testing.T) {
	for endpoint, allowed := range map[string]bool{
		"https://prices.example.com/v1": true,
		"http://127.0.0.1:9/v1":         true,
		"http://[::1]:9/v1":             true,
		"http://localhost:9/v1":         true,
		"http://10.0.0.7:9/v1":          false,
		"http://prices.example.com/v1":  false,
		"ftp://127.0.0.1/v1":            false,
		"http://192.0.2.1/v1?token=abc": false,
	} {
		err := mirrorTakesTheKey(endpoint)
		if (err == nil) != allowed {
			t.Errorf("%s: %v, allowed %t", endpoint, err, allowed)
		}
		if err != nil && (strings.Contains(err.Error(), "abc") || !strings.Contains(err.Error(), "would get the API key")) {
			t.Errorf("%s: %q", endpoint, err)
		}
	}
	builder, err := prices.NewBuilder(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer builder.Abort()
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		t.Errorf("a request went to %s", r.URL)
		return nil, errors.New("no request")
	})}
	noWait := func(context.Context, time.Duration) error { return nil }
	if _, err := Build(context.Background(), Options{Endpoint: "http://192.0.2.1/v1", Key: googletest.Key, Services: Services, Client: client, Sleep: noWait}, builder); err == nil {
		t.Error("a build read from an http mirror on another machine")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// keptHashes are the bytes the invented SKUs of one service build into. CI
// runs this test on linux/amd64 and linux/arm64. The manifest is left out: it
// names the test server's address, which changes from run to run.
var keptHashes = map[string]string{
	"google/Compute Engine/europe-west1/attributes.parquet": "0c676e0ed6070e77e9783a44a882f21b8ccc0cdd9d035ce4ca851258684c75b0",
	"google/Compute Engine/europe-west1/ondemand.parquet":   "0c95d8cb97120d58a47d6780d09807a812b271918f9e7817f5632221a65614e5",
	"google/Compute Engine/europe-west3/attributes.parquet": "6a097b8ec9aa95bc47a430712adc5d142d7dca8acf5e09ee97141424d1d99ea9",
	"google/Compute Engine/europe-west3/ondemand.parquet":   "cedc69a517b86c4bdba8c2910cbae3d1067ddede2d8049c1a003c32bf3d14fd8",
}

// TestTheSameSKUsGiveTheSameShardsTwiceAndAtAnyGOMAXPROCS builds one
// service's SKUs at one thread and at eight: each build writes the same
// shards, byte for byte, and the bytes are the kept ones on every machine.
func TestTheSameSKUsGiveTheSameShardsTwiceAndAtAnyGOMAXPROCS(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(0))
	var first map[string]string
	for i, procs := range []int{1, 8} {
		runtime.GOMAXPROCS(procs)
		m, _, _, err := run(t, &googletest.Server{Services: compute(skus(6000))}, nil, []string{"europe-west3", "europe-west1"})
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
