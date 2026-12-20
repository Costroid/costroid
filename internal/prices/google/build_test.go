package google

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
