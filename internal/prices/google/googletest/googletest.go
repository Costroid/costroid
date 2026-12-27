// Package googletest answers requests in the shape of the Cloud Billing
// Catalog API to tests, with the faults a build must survive or refuse.
// Every price it serves is invented.
package googletest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Key is an invented value as long as a Google API key, which tests pass as
// the key and then look for in everything the build wrote. It does not
// start as Google's keys do, so no secret scanner takes it for one.
const Key = "invented-google-key-7f3a9c2e5b1d4068-not-real"

// SKU is one invented SKU of a service: n picks its id, its region and its
// price, as units and nanos.
func SKU(service, region string, n int) map[string]any {
	return map[string]any{
		"name":        fmt.Sprintf("services/TEST-%s/skus/%04X-0000-0000", strings.ReplaceAll(service, " ", ""), n),
		"skuId":       fmt.Sprintf("%04X-0000-0000", n),
		"description": fmt.Sprintf("Invented Instance Core %d running in Test City", n),
		"category": map[string]any{
			"serviceDisplayName": service, "resourceFamily": "Compute", "resourceGroup": "CPU", "usageType": "OnDemand",
		},
		"serviceRegions":      []string{region},
		"serviceProviderName": "Google",
		"geoTaxonomy":         map[string]any{"type": "REGIONAL", "regions": []string{region}},
		"pricingInfo": []map[string]any{{
			"summary":       "",
			"effectiveTime": "2026-12-01T08:00:00.000000Z",
			"pricingExpression": map[string]any{
				"usageUnit": "h", "usageUnitDescription": "hour", "displayQuantity": json.Number("1"),
				"baseUnit": "s", "baseUnitDescription": "second", "baseUnitConversionFactor": json.Number("3600"),
				"tieredRates": []map[string]any{{
					"startUsageAmount": json.Number("0"),
					"unitPrice":        map[string]any{"currencyCode": "USD", "units": "0", "nanos": json.Number(strconv.Itoa(10_000_000 + n*1_000))},
				}},
			},
			"aggregationInfo":        map[string]any{"aggregationLevel": "ACCOUNT", "aggregationInterval": "DAILY", "aggregationCount": json.Number("1")},
			"currencyConversionRate": json.Number("1"),
		}},
	}
}

// Fixture is an invented SKU in a short form, as a test's file states it:
// its id and description, the place it is sold in, "global", a region or
// several joined by "+", its usage unit and usage type, its resource family and group, and its
// tiers, each a start amount and a price in USD, both decimal texts.
type Fixture struct {
	ID          string      `json:"id"`
	Description string      `json:"description"`
	Place       string      `json:"place"`
	Unit        string      `json:"unit"`
	UsageType   string      `json:"usageType"`
	Family      string      `json:"family"`
	Group       string      `json:"group"`
	Tiers       [][2]string `json:"tiers"`
}

// Item answers the SKU a fixture states, in the shape of the API's, for the
// service of the display name.
func (f Fixture) Item(serviceID, service string) (map[string]any, error) {
	var rates []map[string]any
	for _, tier := range f.Tiers {
		units, nanos, err := unitsAndNanos(tier[1])
		if err != nil {
			return nil, fmt.Errorf("SKU %s: %w", f.ID, err)
		}
		rates = append(rates, map[string]any{
			"startUsageAmount": json.Number(tier[0]),
			"unitPrice":        map[string]any{"currencyCode": "USD", "units": units, "nanos": json.Number(nanos)},
		})
	}
	taxonomy := map[string]any{"type": "REGIONAL", "regions": []string{f.Place}}
	regions := []string{f.Place}
	switch {
	case f.Place == "global":
		taxonomy = map[string]any{"type": "GLOBAL"}
	case strings.Contains(f.Place, "+"):
		regions = strings.Split(f.Place, "+")
		taxonomy = map[string]any{"type": "MULTI_REGIONAL", "regions": regions}
	}
	return map[string]any{
		"name":        "services/" + serviceID + "/skus/" + f.ID,
		"skuId":       f.ID,
		"description": f.Description,
		"category": map[string]any{
			"serviceDisplayName": service, "resourceFamily": f.Family, "resourceGroup": f.Group, "usageType": f.UsageType,
		},
		"serviceRegions":      regions,
		"serviceProviderName": "Google",
		"geoTaxonomy":         taxonomy,
		"pricingInfo": []map[string]any{{
			"summary":       "",
			"effectiveTime": "2026-12-01T08:00:00.000000Z",
			"pricingExpression": map[string]any{
				"usageUnit": f.Unit, "usageUnitDescription": f.Unit, "displayQuantity": json.Number("1"),
				"baseUnit": f.Unit, "baseUnitDescription": f.Unit, "baseUnitConversionFactor": json.Number("1"),
				"tieredRates": rates,
			},
			"aggregationInfo":        map[string]any{"aggregationLevel": "ACCOUNT", "aggregationInterval": "MONTHLY", "aggregationCount": json.Number("1")},
			"currencyConversionRate": json.Number("1"),
		}},
	}, nil
}

// unitsAndNanos splits a decimal text of at most nine digits after the
// point into whole units and billionths, as "0.041" is 0 and 41000000.
func unitsAndNanos(text string) (string, string, error) {
	whole, fraction, _ := strings.Cut(text, ".")
	if whole == "" || len(fraction) > 9 || strings.Trim(whole, "0123456789") != "" || strings.Trim(fraction, "0123456789") != "" {
		return "", "", fmt.Errorf("price %q is not a decimal of at most nine digits after the point", text)
	}
	nanos, err := strconv.Atoi(fraction + strings.Repeat("0", 9-len(fraction)))
	if err != nil {
		return "", "", err
	}
	return whole, strconv.Itoa(nanos), nil
}

// Service is a service the server names, with its SKUs.
type Service struct {
	ID, DisplayName string
	SKUs            []map[string]any
}

// Server answers services.list and services.skus.list for its services,
// PageSize SKUs a page, and the faults set.
type Server struct {
	Services []Service
	// PageSize is the SKUs a page holds: the API's 5,000 unless set.
	PageSize int

	mu sync.Mutex
	// Keys are the key headers each request carried, and Queries their
	// query strings, in order.
	Keys, Queries []string
	// Status answers this status, with Body, to the request of this number,
	// counted from 1, every time it is asked: a fault the build must fail
	// on or retry.
	Status map[int]int
	Body   string
	// Redirect answers the request of this number with a redirect to
	// Location.
	Redirect int
	Location string
	// Malformed answers the request of this number with text that is no
	// JSON object, once.
	Malformed int
	answered  map[int]bool
	// RepeatToken names, on every page, the same next-page token.
	RepeatToken bool
}

// ServeHTTP answers one request.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.Keys = append(s.Keys, r.Header.Get("X-Goog-Api-Key"))
	s.Queries = append(s.Queries, r.URL.RawQuery)
	number := len(s.Keys)
	if s.answered == nil {
		s.answered = map[int]bool{}
	}
	status, failing := s.Status[number]
	redirect := s.Redirect == number
	malformed := s.Malformed == number && !s.answered[number]
	s.answered[number] = true
	s.mu.Unlock()
	switch {
	case failing:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(s.Body))
		return
	case redirect:
		http.Redirect(w, r, s.Location, http.StatusFound)
		return
	case malformed:
		_, _ = w.Write([]byte("<html>not a page</html>"))
		return
	}
	size := s.PageSize
	if size == 0 {
		size = 5000
	}
	start := 0
	if token := r.URL.Query().Get("pageToken"); token != "" {
		n, err := strconv.Atoi(strings.TrimPrefix(token, "page-"))
		if err != nil {
			http.Error(w, `{"error":{"code":400,"status":"INVALID_ARGUMENT"}}`, http.StatusBadRequest)
			return
		}
		start = n
	}
	path := strings.TrimPrefix(r.URL.Path, "/v1")
	if path == "/services" {
		var services []map[string]any
		for _, service := range s.Services {
			services = append(services, map[string]any{"name": "services/" + service.ID, "serviceId": service.ID, "displayName": service.DisplayName, "businessEntityName": "businessEntities/GCP"})
		}
		writeJSON(w, map[string]any{"services": services, "nextPageToken": ""})
		return
	}
	id, ok := strings.CutSuffix(strings.TrimPrefix(path, "/services/"), "/skus")
	i := slices.IndexFunc(s.Services, func(service Service) bool { return service.ID == id })
	if !ok || i < 0 {
		http.Error(w, `{"error":{"code":404,"status":"NOT_FOUND"}}`, http.StatusNotFound)
		return
	}
	skus := s.Services[i].SKUs
	end := min(start+size, len(skus))
	next := ""
	if end < len(skus) {
		next = "page-" + strconv.Itoa(end)
	}
	if s.RepeatToken {
		next = "page-" + strconv.Itoa(size)
	}
	page := skus[min(start, len(skus)):end]
	if page == nil {
		page = []map[string]any{}
	}
	writeJSON(w, map[string]any{"skus": page, "nextPageToken": next})
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
