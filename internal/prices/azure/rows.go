package azure

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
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

// durations are the reservation and savings plan terms Azure states, as
// FOCUS names them.
var durations = map[string]string{"1 Year": "1 Year", "3 Years": "3 Years", "5 Years": "5 Years"}

// units maps Azure's unitOfMeasure to FOCUS's unit format. A unit not here is
// carried as Azure wrote it and the row says it is not understood: among them
// counts of many units, such as "100 Hours" or "10K", which a price per one
// unit would misread.
var units = map[string]string{
	"1 Hour": "Hours", "1/Hour": "Hours", "1 Day": "Days", "1/Day": "Days", "1/Month": "Months", "1 Month": "Months",
	"1 GB": "GB", "1 GB/Month": "GB-Months", "1 GB/Hour": "GB-Hours", "1 GiB": "GiB", "1 GiB/Month": "GiB-Months",
	"1 GiB/Hour": "GiB-Hours", "1 TB/Month": "TB-Months",
}

// add turns one part's prices into rows of group: a price for each price
// and, of a consumption price, one for each savings plan term it states. It
// answers how many Dev/Test prices it left out and how many prices repeated
// an earlier one, which it kept once. A price stated twice with two values
// stops the build.
func add(group *prices.Group, raw []json.RawMessage, p part, version string) (int64, int64, error) {
	var leftOut, duplicates int64
	type stated struct {
		text  []byte
		price int
	}
	seen := map[string]stated{}
	var rows []prices.Row
	var object prices.Object
	for n, text := range raw {
		// keep keeps a row once, before tiers are set, so that a repeated
		// price does not read as a tier of its own.
		keep := func(row prices.Row) error {
			text, _ := json.Marshal(row)
			if earlier, ok := seen[row.SkuPriceId]; ok {
				if bytes.Equal(earlier.text, text) {
					duplicates++
					return nil
				}
				return fmt.Errorf("price %s is stated twice, as prices %d and %d, with different values", row.SkuPriceId, earlier.price, n+1)
			}
			seen[row.SkuPriceId] = stated{text, n + 1}
			rows = append(rows, row)
			return nil
		}
		var it item
		if err := json.Unmarshal(text, &it); err != nil {
			return 0, 0, fmt.Errorf("price %d: %w", n+1, err)
		}
		if it.Type == devTest {
			leftOut++
			continue
		}
		kind, ok := types[it.Type]
		if !ok {
			return 0, 0, fmt.Errorf("meter %s has the type %q, which this build does not read", it.MeterID, it.Type)
		}
		if it.CurrencyCode != "USD" {
			return 0, 0, fmt.Errorf("meter %s is priced in %q, and the build reads USD prices", it.MeterID, it.CurrencyCode)
		}
		attributes, err := productAttributes(text, &object)
		if err != nil {
			return 0, 0, fmt.Errorf("meter %s: %w", it.MeterID, err)
		}
		tier, err := plain(it.TierMinimumUnits)
		if err != nil {
			return 0, 0, fmt.Errorf("meter %s has tierMinimumUnits %q: %w", it.MeterID, it.TierMinimumUnits, err)
		}
		start, err := time.Parse(time.RFC3339, it.EffectiveStartDate)
		if err != nil {
			return 0, 0, fmt.Errorf("meter %s has effectiveStartDate %q, not an RFC 3339 time", it.MeterID, it.EffectiveStartDate)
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
		// the one date it gives, and it keeps a shard's bytes the same from
		// one read to the next.
		base.SkuPriceCreated, base.SkuPriceLastUpdated = *base.SkuPriceEffectiveStart, *base.SkuPriceEffectiveStart
		base.ProviderUnit = it.UnitOfMeasure
		base.IsPrimaryMeterRegion = it.IsPrimaryMeterRegion
		base.SkuAttributes = attributes
		base.SourceUrl, base.SourceVersion = p.query(RetailPrices, version, 0), version
		setUnit(&base)

		row := base
		row.ChargeCategory, row.ChargeClass = kind.category, kind.class
		if row.UnitPrice, err = plain(it.RetailPrice); err != nil {
			return 0, 0, fmt.Errorf("meter %s has retailPrice %q: %w", it.MeterID, it.RetailPrice, err)
		}
		if it.Type == "Reservation" {
			duration, ok := durations[it.ReservationTerm]
			if !ok {
				return 0, 0, fmt.Errorf("meter %s has the reservation term %q, which this build does not read", it.MeterID, it.ReservationTerm)
			}
			// Azure states a reservation's price for its whole term, though
			// its unit reads per hour: one reservation, bought for the term.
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
			if err := keep(row); err != nil {
				return 0, 0, err
			}
		}
		for _, model := range paymentModels(it) {
			bought := row
			bought.PurchasePaymentModel = prices.Text(model)
			bought.SkuPriceId = row.SkuPriceId + "/" + strings.ReplaceAll(model, " ", "")
			if err := keep(bought); err != nil {
				return 0, 0, err
			}
		}

		// Only the pinned version states savings plan rates; what another
		// version's answer holds there is not read.
		plans := it.SavingsPlan
		if version != APIVersion {
			plans = nil
		}
		for _, plan := range plans {
			if it.Type != "Consumption" {
				return 0, 0, fmt.Errorf("meter %s states a savings plan rate on a %s price", it.MeterID, it.Type)
			}
			if _, ok := durations[plan.Term]; !ok {
				return 0, 0, fmt.Errorf("meter %s has the savings plan term %q, which this build does not read", it.MeterID, plan.Term)
			}
			rate := base
			rate.ChargeCategory, rate.ChargeClass = prices.ChargeUsage, prices.ClassSavingsPlan
			rate.CommitmentDiscountCategory = prices.Text(prices.CommitmentSpend)
			if rate.UnitPrice, err = plain(plan.RetailPrice); err != nil {
				return 0, 0, fmt.Errorf("meter %s has a savings plan retailPrice %q: %w", it.MeterID, plan.RetailPrice, err)
			}
			object.Add("term", plan.Term)
			object.Add("type", "SavingsPlan")
			rate.TermAttributes, _ = object.Close()
			rate.SkuPriceId = priceID(it, tier, "SavingsPlan", plan.Term)
			if err := keep(rate); err != nil {
				return 0, 0, err
			}
		}
	}
	setTierMaximums(rows)
	for _, row := range rows {
		if err := group.Add(row); err != nil {
			return 0, 0, err
		}
	}
	return leftOut, duplicates, nil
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
	id := it.MeterID + "/" + it.SkuID + "/" + kind + "/" + tier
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
