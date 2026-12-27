package usagereading

import (
	"fmt"
	"strings"
	"testing"
)

func TestSplitKeepsEachQueryToTheContract(t *testing.T) {
	var resources []Resource
	for n := range 201 {
		resources = append(resources, Resource{Provider: "aws", ResourceIDs: []string{fmt.Sprintf("id-%d", n)}, SKUIDs: []string{"S"}})
	}
	resources = append(resources,
		Resource{Provider: "aws", ResourceIDs: []string{"ID-0", "arn:0"}, SKUIDs: []string{"S"}}, // the id of the first
		Resource{Provider: "aws", ResourceIDs: []string{""}, SKUIDs: []string{"S"}},
		Resource{Provider: "aws", ResourceIDs: []string{"long"}, SKUIDs: []string{strings.Repeat("s", 257)}},
	)
	kinds := make([]Kind, 401)
	for n := range kinds {
		kinds[n] = Kind{Provider: "aws", SKUID: fmt.Sprint(n)}
	}
	out, left := Split(resources, kinds, 20)
	if len(out) != 3 || left != 2 {
		t.Fatalf("%d queries, %d left out", len(out), left)
	}
	if len(out[0].Resources) != 200 || len(out[1].Resources) != 2 || out[1].Resource[1] != 201 || len(out[2].Resources) != 0 {
		t.Errorf("the queries ask of %d, %d and %d resources, %v", len(out[0].Resources), len(out[1].Resources), len(out[2].Resources), out[1].Resource)
	}
	if len(out[1].Typical) != 200 || len(out[2].Typical) != 1 || out[2].Kind[0] != 400 || out[2].Typical[0].WithSKUIDs == nil || out[2].Resources == nil {
		t.Errorf("the queries ask of %d and %d kinds", len(out[1].Typical), len(out[2].Typical))
	}
	if out, left := Split(resources[:201], kinds[:201], 1); len(out) != 1 || left != 2 {
		t.Errorf("one query is %d, and leaves %d out", len(out), left)
	}
}

func TestAnAnswerIsHeldToItsQuery(t *testing.T) {
	query := Query{
		Resources: []Resource{{Provider: "aws", ResourceIDs: []string{"api", "arn:api"}, SKUIDs: []string{"S1", "S2"}}},
		Typical:   []Kind{{Provider: "aws", SKUID: "S1", WithSKUIDs: []string{"S3"}}},
	}
	const (
		reading = `{"resource_id":"api","provider":"aws","sku_id":"S1","quantity":"812.4","unit":"GB","first_day":"2026-10-01"}`
		typical = `{"provider":"aws","sku_id":"S1","with_sku_ids":["S3"],"quantity":"640","unit":"GB","resources":4}`
	)
	answer := func(month, readings, typical string) string {
		return `{"read_at":"2026-12-15T09:00:00Z",` + month + `,"readings":[` + readings + `],"typical":[` + typical + `]}`
	}
	const november, none = `"month":"2026-11","month_status":"final"`, `"month":null,"month_status":null`
	list, err := ParseList([]byte(answer(november, reading, typical)), query)
	if err != nil {
		t.Fatal(err)
	}
	if is, unit, part, ok := list.Of(query.Resources[0], "S1"); !ok || part || is.String() != "812.4" || unit != "GB" {
		t.Errorf("the reading is %s %s, %v, %v", is, unit, part, ok)
	}
	if _, _, _, ok := list.Of(query.Resources[0], "S2"); ok {
		t.Error("a SKU the answer leaves out has a reading")
	}
	if middle, ok := list.OfKind(query.Typical[0]); !ok || middle.Quantity != "640" || middle.Resources != 4 {
		t.Errorf("the middle is %+v, %v", middle, ok)
	}
	if list, err := ParseList([]byte(answer(none, "", "")), query); err != nil || list.Month != nil {
		t.Errorf("no month: %+v, %v", list, err)
	}
	within, err := ParseList([]byte(answer(november, strings.Replace(reading, "2026-10-01", "2026-11-02", 1), "")), query)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, part, ok := within.Of(query.Resources[0], "S1"); !ok || !part {
		t.Error("a resource that began within the month has a whole month's reading")
	}
	for name, text := range map[string]string{
		"not JSON":                "months",
		"more than one":           answer(november, "", "") + "{}",
		"an amount":               answer(november, strings.Replace(reading, `"unit"`, `"cost":"5","unit"`, 1), ""),
		"a month of no form":      answer(`"month":"November","month_status":"final"`, "", ""),
		"no status":               answer(`"month":"2026-11","month_status":null`, "", ""),
		"readings of no month":    answer(none, reading, ""),
		"no list":                 `{"read_at":"2026-12-15T09:00:00Z",` + november + `,"readings":null,"typical":[]}`,
		"another resource":        answer(november, strings.Replace(reading, `"api"`, `"other"`, 1), ""),
		"another provider":        answer(november, strings.Replace(reading, `"aws"`, `"azure"`, 1), ""),
		"another SKU":             answer(november, strings.Replace(reading, "S1", "S9", 1), ""),
		"a reading twice":         answer(november, reading+","+reading, ""),
		"a quantity below zero":   answer(november, strings.Replace(reading, "812.4", "-1", 1), ""),
		"a day of no form":        answer(november, strings.Replace(reading, "2026-10-01", "October", 1), ""),
		"a middle of two":         answer(november, "", strings.Replace(typical, `:4}`, `:2}`, 1)),
		"another kind":            answer(november, "", strings.Replace(typical, "S3", "S4", 1)),
		"a middle that is a word": answer(november, "", strings.Replace(typical, "640", "much", 1)),
	} {
		if _, err := ParseList([]byte(text), query); err == nil {
			t.Errorf("%s: the answer is read", name)
		}
	}
}

// TestEachResourceHasItsOwnReadings asks about two resources and three kinds
// that share a SKU, and finds each one's own quantity.
func TestEachResourceHasItsOwnReadings(t *testing.T) {
	orders := Resource{Provider: "aws", ResourceIDs: []string{"orders", "arn:orders"}, SKUIDs: []string{"GB", "HOURS"}}
	stock := Resource{Provider: "aws", ResourceIDs: []string{"stock"}, SKUIDs: []string{"GB", "HOURS"}}
	account := Resource{Provider: "azure", ResourceIDs: []string{"/subscriptions/1/stock"}, SKUIDs: []string{"GB"}}
	alone, beside, azure := Kind{Provider: "aws", SKUID: "GB"}, Kind{Provider: "aws", SKUID: "GB", WithSKUIDs: []string{"HOURS"}}, Kind{Provider: "azure", SKUID: "GB"}
	hours := Kind{Provider: "aws", SKUID: "HOURS"}
	list, err := ParseList([]byte(`{"read_at":"2026-12-15T09:00:00Z","month":"2026-11","month_status":"provisional","readings":[
		{"resource_id":"stock","provider":"aws","sku_id":"HOURS","quantity":"720","unit":"Hrs","first_day":"2026-11-01"},
		{"resource_id":"arn:orders","provider":"aws","sku_id":"GB","quantity":"12","unit":"GB","first_day":"2026-11-02"},
		{"resource_id":"stock","provider":"aws","sku_id":"GB","quantity":"7.5","unit":"GB","first_day":"2026-10-31"},
		{"resource_id":"/subscriptions/1/stock","provider":"azure","sku_id":"GB","quantity":"3","unit":"1 GB","first_day":"2026-10-01"}
	],"typical":[
		{"provider":"azure","sku_id":"GB","with_sku_ids":[],"quantity":"1","unit":"1 GB","resources":3},
		{"provider":"aws","sku_id":"HOURS","with_sku_ids":[],"quantity":"2","unit":"Hrs","resources":4},
		{"provider":"aws","sku_id":"GB","with_sku_ids":["HOURS"],"quantity":"4","unit":"GB","resources":5},
		{"provider":"aws","sku_id":"GB","with_sku_ids":[],"quantity":"8","unit":"GB","resources":6}
	]}`), Query{Resources: []Resource{orders, stock, account}, Typical: []Kind{alone, beside, azure, hours}})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		of         Resource
		sku, want  string
		part, none bool
	}{
		{of: orders, sku: "GB", want: "12", part: true},
		{of: orders, sku: "HOURS", none: true},
		// The first day of the month is a whole month's, as one of the month before is.
		{of: stock, sku: "HOURS", want: "720"},
		{of: stock, sku: "GB", want: "7.5"},
		{of: account, sku: "GB", want: "3"},
	} {
		is, _, part, ok := list.Of(c.of, c.sku)
		if ok == c.none || ok && (is.String() != c.want || part != c.part) {
			t.Errorf("%s of %v is %s, begun within the month %v, read %v, want %+v", c.sku, c.of.ResourceIDs, is, part, ok, c)
		}
	}
	for want, kind := range map[string]Kind{"8": alone, "4": beside, "1": azure, "2": hours} {
		if middle, ok := list.OfKind(kind); !ok || middle.Quantity != want {
			t.Errorf("the middle of %+v is %q, want %s", kind, middle.Quantity, want)
		}
	}
	if _, ok := list.OfKind(Kind{Provider: "google", SKUID: "GB"}); ok {
		t.Error("a kind that nobody asked about has a middle")
	}
}
