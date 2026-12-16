// Package azuretest serves pages in the shape of the Azure Retail Prices API
// to tests, with the faults a crawl must survive or refuse. Every price in
// them is invented.
package azuretest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Item is one invented price of a service in a region: n picks its meter,
// its type and its price. Every fourth is a reservation, every tenth a
// Dev/Test price, and the others consumption prices, of which every third
// states two savings plan terms.
func Item(service, region string, n int) map[string]any {
	meter := fmt.Sprintf("00000000-0000-4000-8000-%012d", n/2)
	kind := "Consumption"
	switch {
	case n%10 == 9:
		kind = "DevTestConsumption"
	case n%4 == 3:
		kind = "Reservation"
	}
	price := json.Number(fmt.Sprintf("0.%04d", 1000+n%997))
	item := map[string]any{
		"currencyCode": "USD", "tierMinimumUnits": json.Number("0"), "retailPrice": price, "unitPrice": price,
		"armRegionName": region, "location": "Test Location", "effectiveStartDate": "2026-11-01T00:00:00Z",
		"meterId": meter, "meterName": fmt.Sprintf("D%d invented", n/2), "productId": "TESTPRODUCT", "skuId": fmt.Sprintf("TESTPRODUCT/%04d", n%2),
		"productName": "Invented Series", "skuName": fmt.Sprintf("D%d", n/2), "serviceName": service, "serviceId": "TESTSERVICE",
		"serviceFamily": "Compute", "unitOfMeasure": "1 Hour", "type": kind, "isPrimaryMeterRegion": true,
		"armSkuName": fmt.Sprintf("Standard_D%d", n/2),
	}
	switch {
	case kind == "Reservation":
		item["reservationTerm"] = []string{"1 Year", "3 Years"}[n%2]
		item["retailPrice"] = json.Number(fmt.Sprintf("%d", 500+n%997))
	case kind == "Consumption" && n%3 == 0:
		item["savingsPlan"] = []map[string]any{
			{"unitPrice": json.Number("0.0700"), "retailPrice": json.Number("0.0700"), "term": "1 Year"},
			{"unitPrice": json.Number("5E-02"), "retailPrice": json.Number("5E-02"), "term": "3 Years"},
		}
	}
	return item
}

// Server answers the API's pages of Parts, 1,000 prices a page, with a
// next-page link on each but the last, as the API does, and the faults set.
type Server struct {
	// Parts are the prices of each service and region.
	Parts map[[2]string][]map[string]any

	mu sync.Mutex
	// Fail answers 503 to the page that skips this many prices, the number
	// of times given; -1 for always. RetryAfter, when set, goes with it.
	Fail       map[int]int
	RetryAfter string
	// Empty answers an empty page to the page that skips this many, once.
	Empty map[int]bool
	// Repeat answers the page that skips this many with the page before it.
	Repeat int
	// Short leaves this many prices off the last page, though a request past
	// it still finds them.
	Short int
	// RefuseVersion refuses this API version, as the API refuses one it does
	// not know.
	RefuseVersion string
	// PastEnd, when set, is the status answered to a page past a part's
	// end, in place of an empty page; FirstPage, the status answered to a
	// part's first page.
	PastEnd, FirstPage int
	// LinkPastFull names a next page after a last page that is full.
	LinkPastFull bool
	// RefuseOr answers 400 to a filter that joins clauses with or, as the
	// API might refuse one.
	RefuseOr bool
	// Requests are the URLs asked for, in order.
	Requests []string
}

// ServeHTTP answers one page.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Requests = append(s.Requests, r.URL.RequestURI())
	query := r.URL.Query()
	version := query.Get("api-version")
	if version == s.RefuseVersion {
		http.Error(w, `{"Error":{"Code":"InvalidApiVersionParameter","Message":"The api-version is invalid."}}`, http.StatusBadRequest)
		return
	}
	if s.RefuseOr && strings.Contains(query.Get("$filter"), " or ") {
		http.Error(w, `{"Error":{"Code":"BadRequest","Message":"Invalid OData filter."}}`, http.StatusBadRequest)
		return
	}
	service, region, products, ok := parse(query.Get("$filter"))
	if !ok {
		http.Error(w, "a filter this server does not read", http.StatusBadRequest)
		return
	}
	skip, _ := strconv.Atoi(query.Get("$skip"))
	if skip == 0 && s.FirstPage != 0 {
		http.Error(w, `{"Error":{"Code":"BadRequest"}}`, s.FirstPage)
		return
	}
	if skip > 0 && skip >= len(s.Parts[[2]string{service, region}]) && s.PastEnd != 0 {
		http.Error(w, `{"Error":{"Code":"BadRequest"}}`, s.PastEnd)
		return
	}
	if times, ok := s.Fail[skip]; ok && times != 0 {
		s.Fail[skip] = times - 1
		if s.RetryAfter != "" {
			w.Header().Set("Retry-After", s.RetryAfter)
		}
		http.Error(w, "busy", http.StatusServiceUnavailable)
		return
	}
	items := s.Parts[[2]string{service, region}]
	if products != nil {
		var kept []map[string]any
		for _, item := range items {
			if name, _ := item["productName"].(string); products(name) {
				kept = append(kept, item)
			}
		}
		items = kept
	}
	if s.Empty[skip] {
		delete(s.Empty, skip)
		items = nil
	}
	served := skip
	if s.Repeat > 0 && skip == s.Repeat {
		served = skip - 1000
	}
	end := min(served+1000, len(items))
	last := end == len(items) && !(s.LinkPastFull && end > served && end%1000 == 0)
	if last && s.Short > 0 && skip+s.Short < len(items) && served == skip {
		end -= s.Short
	}
	page := []map[string]any{}
	if served < end {
		page = items[served:end]
	}
	answer := map[string]any{"BillingCurrency": "USD", "CustomerEntityId": "Default", "CustomerEntityType": "Retail", "Items": page, "Count": len(page), "NextPageLink": nil}
	if !last {
		next := url.Values{"api-version": {version}, "$filter": {query.Get("$filter")}, "$skip": {strconv.Itoa(served + 1000)}}
		answer["NextPageLink"] = "https://" + r.Host + ":443" + r.URL.Path + "?" + next.Encode()
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(answer)
}

// parse reads the filter a build sends: serviceName eq '...' and
// armRegionName eq '...', and when it narrows, a clause of products:
// contains(productName, '...') and productName eq '...', joined by or in
// parentheses. products answers whether a productName is among them, nil
// when the filter does not narrow.
func parse(filter string) (service, region string, products func(string) bool, ok bool) {
	filter, narrow, narrowed := strings.Cut(filter, "' and (")
	if !narrowed {
		filter, narrow, narrowed = strings.Cut(filter, "' and contains(")
		narrow = "contains(" + narrow + ")"
	}
	if narrowed {
		filter += "'"
		var tests []func(string) bool
		for _, test := range strings.Split(strings.TrimSuffix(narrow, ")"), " or ") {
			if text, ok := strings.CutPrefix(test, "contains(productName, '"); ok && strings.HasSuffix(text, "')") {
				text = strings.ReplaceAll(strings.TrimSuffix(text, "')"), "''", "'")
				tests = append(tests, func(name string) bool { return strings.Contains(name, text) })
			} else if text, ok := strings.CutPrefix(test, "productName eq '"); ok && strings.HasSuffix(text, "'") {
				text = strings.ReplaceAll(strings.TrimSuffix(text, "'"), "''", "'")
				tests = append(tests, func(name string) bool { return name == text })
			} else {
				return "", "", nil, false
			}
		}
		products = func(name string) bool {
			return slices.ContainsFunc(tests, func(test func(string) bool) bool { return test(name) })
		}
	}
	service, region, ok = strings.Cut(strings.TrimPrefix(filter, "serviceName eq '"), "' and armRegionName eq '")
	if !ok || !strings.HasPrefix(filter, "serviceName eq '") || !strings.HasSuffix(region, "'") {
		return "", "", nil, false
	}
	return strings.ReplaceAll(service, "''", "'"), strings.ReplaceAll(strings.TrimSuffix(region, "'"), "''", "'"), products, true
}
