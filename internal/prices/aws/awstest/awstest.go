// Package awstest serves price lists in the shape of AWS's Price List Bulk
// API to tests. Every price in them is invented.
package awstest

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"
)

// The price list's address, and what its files state.
const (
	Base         = "https://pricing.example"
	Version      = "20261201000000"
	ETag         = `"0123456789abcdef0123456789abcdef-1"`
	LastModified = "Tue, 01 Dec 2026 00:30:00 GMT"
)

// Header is the header row of an invented EC2 price list file.
var Header = []string{
	"SKU", "OfferTermCode", "RateCode", "TermType", "PriceDescription", "EffectiveDate",
	"StartingRange", "EndingRange", "Unit", "PricePerUnit", "Currency",
	"RelatedTo", "LeaseContractLength", "PurchaseOption", "OfferingClass",
	"Product Family", "serviceCode", "Location", "Instance Type", "Tenancy", "Operating System", "usageType", "operation", "CapacityStatus",
}

// Record is one invented price: n picks the instance type, the term and
// the price.
func Record(region string, n int) []string {
	sku := fmt.Sprintf("TESTSKU%09d", n/4)
	instance := []string{"m7i.large", "m7i.xlarge", "c7i.large", "r7i.large"}[(n/4)%4]
	price := fmt.Sprintf("0.%04d000000", 1000+n%997)
	if n%4 == 0 {
		return []string{sku, "JRTCKXETXF", sku + ".JRTCKXETXF.6YS6EN2CT7", "OnDemand", "$" + price + " per On Demand Linux " + instance + " Instance Hour", "2026-11-01",
			"0", "Inf", "Hrs", price, "USD", "", "", "", "",
			"Compute Instance", "AmazonEC2", "Test Region", instance, "Shared", "Linux", "TST-BoxUsage:" + instance, "RunInstances", "Used"}
	}
	option := []string{"", "All Upfront", "Partial Upfront", "NoUpfront"}[n%4]
	return []string{sku, fmt.Sprintf("TERM%06d", n%4), fmt.Sprintf("%s.TERM%06d.%d", sku, n%4, n%7), "Reserved", "Reserved price, invented", "2026-11-01",
		"", "", "Hrs", price, "USD", "", []string{"", "1yr", "3 yr", "1 yr"}[n%4], option, "standard",
		"Compute Instance", "AmazonEC2", "Test Region", instance, "Shared", "Linux", "TST-BoxUsage:" + instance, "RunInstances", "Used"}
}

// File writes a price list file of rows records for one service and
// region, with header as its header row.
func File(service, region string, rows int, header []string, record func(region string, n int) []string) []byte {
	var out bytes.Buffer
	w := csv.NewWriter(&out)
	w.UseCRLF = false
	w.WriteAll([][]string{
		{"FormatVersion", "v1.0"},
		{"Disclaimer", "Invented for a test."},
		{"Publication Date", "2026-12-01T00:00:00Z"},
		{"Version", Version},
		{"OfferCode", service},
		header,
	})
	for n := range rows {
		w.Write(record(region, n))
	}
	w.Flush()
	return out.Bytes()
}

// PlanHeader is the header row of an invented savings plan file.
var PlanHeader = []string{
	"SKU", "RateCode", "Unit", "EffectiveDate", "DiscountedRate", "Currency",
	"DiscountedSKU", "DiscountedServiceCode", "DiscountedUsageType", "DiscountedOperation",
	"PurchaseOption", "LeaseContractLength", "LeaseContractLengthUnit",
	"ServiceCode", "UsageType", "Operation", "Description", "Instance Family",
	"Location", "Location Type", "Granularity", "Product Family",
	"DiscountedRegionCode", "DiscountedInstanceType",
}

// PlanRecord is one invented rate of a savings plan: it discounts the
// on-demand price of Record's SKU n/6 under one of six plans.
func PlanRecord(region string, n int) []string {
	discounted := fmt.Sprintf("TESTSKU%09d", n/6)
	instance := []string{"m7i.large", "m7i.xlarge", "c7i.large", "r7i.large"}[(n/6)%4]
	kind := []string{"ComputeSavingsPlans", "EC2InstanceSavingsPlans"}[n%2]
	option := []string{"No Upfront", "Partial Upfront", "All Upfront"}[(n/2)%3]
	plan := fmt.Sprintf("TESTPLAN%08d", n%6)
	return []string{plan, plan + "." + discounted, "Hrs", "2026-11-01T00:00:00Z", fmt.Sprintf("0.0%04d", 500+n%499), "USD",
		discounted, "AmazonEC2", "TST-BoxUsage:" + instance, "RunInstances", option, "1", "year",
		"ComputeSavingsPlans", "TST-SP:1yr" + strings.ReplaceAll(option, " ", ""), "", "1 year " + option + " plan, invented", "",
		"Test Region", "AWS Region", "hourly", kind, region, instance}
}

// Plan is a savings plan offer: the services it discounts and its file of
// each region.
type Plan struct {
	Offer    string
	Services []string
	Files    map[string][]byte
}

// PriceList serves an offer index, one region index per service and the
// Files, as AWS lays them out.
type PriceList struct {
	// Files are the bodies it serves, by path.
	Files map[string][]byte
}

// NewPriceList serves files, by service and region, and the savings plan
// offers plans.
func NewPriceList(Files map[[2]string][]byte, plans ...Plan) *PriceList {
	p := &PriceList{Files: map[string][]byte{}}
	services := map[string][]string{}
	for key, body := range Files {
		service, region := key[0], key[1]
		services[service] = append(services[service], region)
		p.Files[fmt.Sprintf("/offers/v1.0/aws/%s/%s/%s/index.csv", service, Version, region)] = body
	}
	planOf := map[string]string{}
	for _, plan := range plans {
		var entries []string
		for region, body := range plan.Files {
			entries = append(entries, fmt.Sprintf(`{"regionCode": %q, "versionUrl": "/savingsPlan/v1.0/aws/%s/%s/%s/index.json"}`, region, plan.Offer, Version, region))
			p.Files[fmt.Sprintf("/savingsPlan/v1.0/aws/%s/%s/%s/index.csv", plan.Offer, Version, region)] = body
		}
		index := "/savingsPlan/v1.0/aws/" + plan.Offer + "/current/region_index.json"
		p.Files[index] = []byte(`{"regions": [` + strings.Join(entries, ", ") + `]}`)
		for _, service := range plan.Services {
			planOf[service] = index
		}
	}
	var offers []string
	for service, regions := range services {
		planIndex := ""
		if index, ok := planOf[service]; ok {
			planIndex = fmt.Sprintf(`, "currentSavingsPlanIndexUrl": %q`, index)
		}
		offers = append(offers, fmt.Sprintf(`%q: {"offerCode": %q, "currentRegionIndexUrl": "/offers/v1.0/aws/%s/current/region_index.json"%s}`, service, service, service, planIndex))
		var entries []string
		for _, region := range regions {
			entries = append(entries, fmt.Sprintf(`%q: {"regionCode": %q, "currentVersionUrl": "/offers/v1.0/aws/%s/%s/%s/index.json"}`, region, region, service, Version, region))
		}
		p.Files["/offers/v1.0/aws/"+service+"/current/region_index.json"] = []byte(`{"regions": {` + strings.Join(entries, ", ") + `}}`)
	}
	p.Files["/offers/v1.0/aws/index.json"] = []byte(`{"formatVersion": "v1.0", "offers": {` + strings.Join(offers, ", ") + `}}`)
	return p
}

// ServeHTTP answers ranges and If-Range as S3 does, through ServeContent.
func (p *PriceList) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, ok := p.Files[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("ETag", ETag)
	w.Header().Set("Last-Modified", LastModified)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
}

// Client answers every request from handler, with no network.
func Client(handler http.Handler) *http.Client {
	return &http.Client{Transport: InMemory{Handler: handler}}
}

// InMemory is a transport that answers every request from a handler, so the
// URLs a build records are the same on every run.
type InMemory struct{ Handler http.Handler }

// RoundTrip answers the request from the handler.
func (m InMemory) RoundTrip(r *http.Request) (*http.Response, error) {
	recorder := httptest.NewRecorder()
	m.Handler.ServeHTTP(recorder, r)
	response := recorder.Result()
	response.Request = r
	return response, nil
}
