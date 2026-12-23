package azure

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/prices"
)

// item is one price as the API states it. Amounts are JSON numbers, read as
// their text and never as a float.
type item struct {
	CurrencyCode         string      `json:"currencyCode"`
	TierMinimumUnits     json.Number `json:"tierMinimumUnits"`
	RetailPrice          json.Number `json:"retailPrice"`
	ArmRegionName        string      `json:"armRegionName"`
	EffectiveStartDate   string      `json:"effectiveStartDate"`
	MeterID              string      `json:"meterId"`
	SkuID                string      `json:"skuId"`
	ProductName          string      `json:"productName"`
	SkuName              string      `json:"skuName"`
	MeterName            string      `json:"meterName"`
	ServiceName          string      `json:"serviceName"`
	UnitOfMeasure        string      `json:"unitOfMeasure"`
	Type                 string      `json:"type"`
	ReservationTerm      string      `json:"reservationTerm"`
	IsPrimaryMeterRegion *bool       `json:"isPrimaryMeterRegion"`
	SavingsPlan          []struct {
		RetailPrice json.Number `json:"retailPrice"`
		Term        string      `json:"term"`
	} `json:"savingsPlan"`
}

// columns are the fields a row's FOCUS columns or term attributes hold.
// Every other field whose value is text is a product attribute, under its
// own name, so a field Azure adds reaches the shard the day it appears.
var columns = []string{
	"currencyCode", "tierMinimumUnits", "retailPrice", "unitPrice", "effectiveStartDate",
	"type", "reservationTerm", "isPrimaryMeterRegion", "savingsPlan",
}

// Azure's price types: the class and FOCUS charge category of each. Dev/Test
// prices are paid only by Dev/Test subscriptions, so no shard holds them and
// the build counts them.
const devTest = "DevTestConsumption"

var types = map[string]struct{ class, category string }{
	"Consumption": {prices.ClassOnDemand, prices.ChargeUsage},
	"Reservation": {prices.ClassCommitment, prices.ChargePurchase},
}

// years reads a reservation or savings plan term, a whole number of years
// as Azure writes it, such as "1 Year" or "10 Years", into FOCUS's
// PurchaseDurationType, which has the same form.
func years(term string) (string, bool) {
	number, unit, _ := strings.Cut(term, " ")
	n, err := strconv.Atoi(number)
	if err != nil || n < 1 || strconv.Itoa(n) != number {
		return "", false
	}
	if (n == 1) != (unit == "Year") || (n > 1 && unit != "Years") {
		return "", false
	}
	return term, true
}

// units maps Azure's unitOfMeasure to FOCUS's unit format. A unit not here is
// carried as Azure wrote it and the row says it is not understood: among them
// counts of many units, such as "100 Seconds", which a price per one unit would
// misread, until a mapping needs one.
var units = map[string]string{
	"1 Hour": "Hours", "1/Hour": "Hours", "100 Hours": "100 Hours", "1 Day": "Days", "1/Day": "Days", "1/Month": "Months", "1 Month": "Months",
	"1 MB": "MB", "1 GB": "GB", "1 GB/Month": "GB-Months", "1 GB/Hour": "GB-Hours", "1 GB Hour": "GB-Hours", "1 GiB": "GiB", "1 GiB/Month": "GiB-Months",
	"1 Minute": "Minutes", "1 Second": "Seconds", "1 GiB/Hour": "GiB-Hours", "1 GiB Hour": "GiB-Hours", "1 GB Second": "GB-Seconds", "1 GiB Second": "GiB-Seconds", "1 TB": "TB", "1 TB/Month": "TB-Months", "1 IOPS/Month": "IOPS-Months",
	// A count of units keeps its count, so the price stays as Azure wrote
	// it: a mapping divides its quantity by the count.
	"1": "Units", "1 Count": "Units", "1 Rotation": "Units", "10": "10 Units", "1K": "1000 Units", "10K": "10000 Units", "100K": "100000 Units", "1M": "1000000 Units", "10M": "10000000 Units",
}

// Unit answers the unit of a price by Azure's text for it, which its bill
// writes too, and false for a text no price has a unit for.
func Unit(provider string) (string, bool) {
	unit, ok := units[provider]
	return unit, ok
}

// counts are what add left out or kept once of a part's prices.
type counts struct {
	devTest, duplicates int64
	// unread counts the prices whose shape the build cannot read, which it
	// left out; reasons names the first of them.
	unread  int64
	reasons []string
}

// unreadNamed is how many unread prices a part names.
const unreadNamed = 10

// add turns one part's prices into rows of group: a price for each price
// and, of a consumption price, one for each savings plan term it states. It
// leaves out Dev/Test prices and the meters whose shape it cannot read, and
// keeps a price repeated as it was once, counting each. A price stated twice
// with two values stops the build.
func add(group *prices.Group, raw []json.RawMessage, p part, version string) (counts, error) {
	var c counts
	type stated struct {
		text  []byte
		price int
	}
	seen := map[string]stated{}
	var rows []prices.Row
	var object prices.Object
	for n, text := range raw {
		var it item
		if err := json.Unmarshal(text, &it); err != nil {
			c.unread++
			if len(c.reasons) < unreadNamed {
				c.reasons = append(c.reasons, fmt.Sprintf("price %d: %v", n+1, err))
			}
			continue
		}
		if it.Type == devTest {
			c.devTest++
			continue
		}
		meter, err := meterRows(it, text, p, version, &object)
		if err != nil {
			c.unread++
			if len(c.reasons) < unreadNamed {
				c.reasons = append(c.reasons, fmt.Sprintf("meter %s: %v", it.MeterID, err))
			}
			continue
		}
		// Each row is kept once, before tiers are set, so that a repeated
		// price does not read as a tier of its own.
		for _, row := range meter {
			text, _ := json.Marshal(row)
			if earlier, ok := seen[row.SkuPriceId]; ok {
				if bytes.Equal(earlier.text, text) {
					c.duplicates++
					continue
				}
				return c, fmt.Errorf("price %s is stated twice, as prices %d and %d, with different values", row.SkuPriceId, earlier.price, n+1)
			}
			seen[row.SkuPriceId] = stated{text, n + 1}
			rows = append(rows, row)
		}
	}
	setTierMaximums(rows)
	for _, row := range rows {
		if err := group.Add(row); err != nil {
			return c, err
		}
	}
	return c, nil
}

// meterRows are the rows of one price: the price, once for each way a
// reservation is paid for, and a row for each savings plan term. An error
// says why the build cannot read its shape.
func meterRows(it item, text []byte, p part, version string, object *prices.Object) ([]prices.Row, error) {
	kind, ok := types[it.Type]
	if !ok {
		return nil, fmt.Errorf("the type %q, which this build does not read", it.Type)
	}
	if it.CurrencyCode != "USD" {
		return nil, fmt.Errorf("priced in %q, and the build reads USD prices", it.CurrencyCode)
	}
	attributes, err := productAttributes(text, object)
	if err != nil {
		return nil, err
	}
	tier, err := plain(it.TierMinimumUnits)
	if err != nil {
		return nil, fmt.Errorf("tierMinimumUnits %q: %w", it.TierMinimumUnits, err)
	}
	start, err := time.Parse(time.RFC3339, it.EffectiveStartDate)
	if err != nil {
		return nil, fmt.Errorf("effectiveStartDate %q, not an RFC 3339 time", it.EffectiveStartDate)
	}
	base := prices.NewListRow()
	base.ServiceProviderName = providerName
	base.PricingServiceName = it.ServiceName
	if it.ArmRegionName != "" {
		base.PricingRegionId = prices.Text(it.ArmRegionName)
	}
	base.SkuId = it.MeterID
	base.SkuPriceDescription = strings.Join(slices.DeleteFunc([]string{it.ProductName, it.SkuName, it.MeterName}, func(s string) bool { return s == "" }), ", ")
	base.QuantityTierMinimum = tier
	base.SkuPriceEffectiveStart = prices.Text(start.UTC().Format(prices.TimeLayout))
	// The API states no publication date; the day a price takes effect is
	// the one date it gives, and it keeps a shard's bytes the same from one
	// read to the next.
	base.SkuPriceCreated, base.SkuPriceLastUpdated = *base.SkuPriceEffectiveStart, *base.SkuPriceEffectiveStart
	base.ProviderUnit = it.UnitOfMeasure
	base.IsPrimaryMeterRegion = it.IsPrimaryMeterRegion
	base.SkuAttributes = attributes
	base.SourceUrl, base.SourceVersion = p.query(RetailPrices, version, 0), version
	setUnit(&base)

	var rows []prices.Row
	row := base
	row.ChargeCategory, row.ChargeClass = kind.category, kind.class
	if row.UnitPrice, err = plain(it.RetailPrice); err != nil {
		return nil, fmt.Errorf("retailPrice %q: %w", it.RetailPrice, err)
	}
	if it.Type == "Reservation" {
		duration, ok := years(it.ReservationTerm)
		if !ok {
			return nil, fmt.Errorf("the reservation term %q, which this build does not read", it.ReservationTerm)
		}
		// Azure states a reservation's price for its whole term, though its
		// unit reads per hour: one reservation, bought for the term.
		row.CommitmentDiscountCategory = prices.Text(prices.CommitmentUsage)
		row.PurchaseDurationType = prices.Text(duration)
		row.PricingUnit, row.UnitRefusal, row.PriceBasis = "Units", nil, prices.BasisTermTotal
		object.Add("reservationTerm", it.ReservationTerm)
	}
	// By sorted key, after reservationTerm.
	object.Add("type", it.Type)
	row.TermAttributes, _ = object.Close()
	row.SkuPriceId = priceID(it, tier, it.Type, it.ReservationTerm)
	if it.Type != "Reservation" {
		rows = append(rows, row)
	}
	for _, model := range paymentModels(it) {
		bought := row
		bought.PurchasePaymentModel = prices.Text(model)
		bought.SkuPriceId = row.SkuPriceId + "/" + strings.ReplaceAll(model, " ", "")
		rows = append(rows, bought)
	}

	// Only the pinned version states savings plan rates; what another
	// version's answer holds there is not read.
	plans := it.SavingsPlan
	if version != APIVersion {
		plans = nil
	}
	for _, plan := range plans {
		if it.Type != "Consumption" {
			return nil, fmt.Errorf("a savings plan rate on a %s price", it.Type)
		}
		if _, ok := years(plan.Term); !ok {
			return nil, fmt.Errorf("the savings plan term %q, which this build does not read", plan.Term)
		}
		rate := base
		rate.ChargeCategory, rate.ChargeClass = prices.ChargeUsage, prices.ClassSavingsPlan
		rate.CommitmentDiscountCategory = prices.Text(prices.CommitmentSpend)
		if rate.UnitPrice, err = plain(plan.RetailPrice); err != nil {
			return nil, fmt.Errorf("a savings plan retailPrice %q: %w", plan.RetailPrice, err)
		}
		object.Add("term", plan.Term)
		object.Add("type", "SavingsPlan")
		rate.TermAttributes, _ = object.Close()
		rate.SkuPriceId = priceID(it, tier, "SavingsPlan", plan.Term)
		rows = append(rows, rate)
	}
	return rows, nil
}

// paymentModels are the ways a reservation can be paid for, as FOCUS's
// PurchasePaymentModel names them. The API states neither. Microsoft sells
// each reservation paid at once or monthly, at the same total, except SUSE
// Linux and Red Hat reservations, which are paid at once
// (https://learn.microsoft.com/en-us/azure/cost-management-billing/reservations/prepare-buy-reservation,
// read on 2026-12-15). FOCUS 1.5 writes each way a purchase can be paid as
// its own price, at the same price when the total is the same.
func paymentModels(it item) []string {
	if it.Type != "Reservation" {
		return nil
	}
	if strings.Contains(it.ProductName, "SUSE") || strings.Contains(it.ProductName, "Red Hat") {
		return []string{"All Upfront"}
	}
	return []string{"All Upfront", "No Upfront"}
}

// priceID names one price: the meter, the SKU it is sold under, the price
// type, the tier it starts at and, for a term, the term without its space.
func priceID(it item, tier, kind, term string) string {
	// Azure states one meter under two meterNames at times, as a storage
	// meter for Read Operations and All Other Operations: two prices.
	id := it.MeterID + "/" + it.SkuID + "/" + it.MeterName + "/" + kind + "/" + tier
	if term != "" {
		id += "/" + strings.ReplaceAll(term, " ", "")
	}
	return id
}

// setUnit maps a row's unit, or says it is not understood.
func setUnit(row *prices.Row) {
	if unit, ok := units[row.ProviderUnit]; ok {
		row.PricingUnit = unit
		return
	}
	row.PricingUnit = row.ProviderUnit
	row.UnitRefusal = prices.Text(fmt.Sprintf("Azure states the unit %q, which Costroid does not map to a FOCUS unit", row.ProviderUnit))
}

// plain writes an amount the API states as a JSON number in plain notation,
// exactly: 6E-05 becomes 0.00006.
func plain(number json.Number) (string, error) {
	value, err := decimal.ParseNumber(string(number))
	if err != nil {
		return "", err
	}
	if value.Sign() < 0 {
		return "", fmt.Errorf("a negative amount")
	}
	if text := string(number); !strings.ContainsAny(text, "eE") {
		// As the API wrote it.
		return text, nil
	}
	return value.String(), nil
}

// productAttributes writes every field of a price that is text and no
// column, by sorted name.
func productAttributes(text []byte, object *prices.Object) (string, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(text, &fields); err != nil {
		return "", err
	}
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for name := range fields {
			if !yield(name) {
				return
			}
		}
	}) {
		if slices.Contains(columns, name) {
			continue
		}
		var value string
		if json.Unmarshal(fields[name], &value) != nil {
			continue
		}
		object.Add(name, value)
	}
	return object.Close()
}

// setTierMaximums sets each tier's QuantityTierMaximum to where the next tier
// of the same meter, SKU, type and term starts.
func setTierMaximums(rows []prices.Row) {
	tiers := map[string][]int{}
	for n, row := range rows {
		key := row.SkuId + "\x00" + row.ChargeClass + "\x00" + row.TermAttributes + "\x00" + row.SkuAttributes
		tiers[key] = append(tiers[key], n)
	}
	for _, members := range tiers {
		if len(members) < 2 {
			continue
		}
		slices.SortFunc(members, func(a, b int) int {
			return decimal.MustParse(rows[a].QuantityTierMinimum).Cmp(decimal.MustParse(rows[b].QuantityTierMinimum))
		})
		for i := range members[:len(members)-1] {
			rows[members[i]].QuantityTierMaximum = prices.Text(rows[members[i+1]].QuantityTierMinimum)
		}
	}
}
