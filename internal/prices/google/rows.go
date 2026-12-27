package google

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

// providerName is ServiceProviderName as Google writes it in its own FOCUS
// export.
const providerName = "Google Cloud"

// sku is one SKU as the API states it. Amounts are read as their text and
// never as a float: units is a string of a whole number, nanos a whole
// number of billionths, startUsageAmount a JSON number.
type sku struct {
	SkuID       string `json:"skuId"`
	Description string `json:"description"`
	Category    struct {
		ServiceDisplayName string `json:"serviceDisplayName"`
		ResourceFamily     string `json:"resourceFamily"`
		ResourceGroup      string `json:"resourceGroup"`
		UsageType          string `json:"usageType"`
	} `json:"category"`
	ServiceRegions      []string `json:"serviceRegions"`
	ServiceProviderName string   `json:"serviceProviderName"`
	GeoTaxonomy         struct {
		Type    string   `json:"type"`
		Regions []string `json:"regions"`
	} `json:"geoTaxonomy"`
	PricingInfo []struct {
		EffectiveTime     string `json:"effectiveTime"`
		PricingExpression struct {
			UsageUnit            string      `json:"usageUnit"`
			UsageUnitDescription string      `json:"usageUnitDescription"`
			DisplayQuantity      json.Number `json:"displayQuantity"`
			TieredRates          []struct {
				StartUsageAmount json.Number `json:"startUsageAmount"`
				UnitPrice        struct {
					CurrencyCode string      `json:"currencyCode"`
					Units        string      `json:"units"`
					Nanos        json.Number `json:"nanos"`
				} `json:"unitPrice"`
			} `json:"tieredRates"`
		} `json:"pricingExpression"`
		AggregationInfo *struct {
			AggregationLevel    string      `json:"aggregationLevel"`
			AggregationInterval string      `json:"aggregationInterval"`
			AggregationCount    json.Number `json:"aggregationCount"`
		} `json:"aggregationInfo"`
	} `json:"pricingInfo"`
}

// usageTypes are the usage types a build reads: the class of each, its FOCUS
// charge category and, of a commitment, its term. Google's resource-based
// committed use discounts are SKUs of their own, paid monthly.
var usageTypes = map[string]struct{ class, category, term string }{
	"OnDemand":    {prices.ClassOnDemand, prices.ChargeUsage, ""},
	"Preemptible": {prices.ClassOnDemand, prices.ChargeUsage, ""},
	"Commit1Yr":   {prices.ClassCommitment, prices.ChargePurchase, "1 Year"},
	"Commit3Yr":   {prices.ClassCommitment, prices.ChargePurchase, "3 Years"},
}

// units maps the API's usageUnit, a unit of the Unified Code for Units of
// Measure, to FOCUS's unit format. The unit price is a price of one
// usageUnit. A unit not here is carried as Google wrote it and the row says
// it is not understood.
var units = map[string]string{
	"s": "Seconds", "min": "Minutes", "h": "Hours", "mo": "Months", "d": "Days",
	"GiBy": "GiB", "GiBy.s": "GiB-Seconds", "GiBy.min": "GiB-Minutes", "GiBy.h": "GiB-Hours", "GiBy.mo": "GiB-Months", "GiBy.d": "GiB-Days",
	"MiBy": "MiB", "TiBy": "TiB", "TiBy.mo": "TiB-Months",
	"count": "Units",
}

// billed maps the units a bill of Google's writes, which are the API's
// usageUnitDescription, to the usageUnit they describe.
var billed = map[string]string{
	"second": "s", "minute": "min", "hour": "h", "month": "mo", "day": "d",
	"gibibyte": "GiBy", "gibibyte second": "GiBy.s", "gibibyte minute": "GiBy.min", "gibibyte hour": "GiBy.h", "gibibyte month": "GiBy.mo", "gibibyte day": "GiBy.d",
	"mebibyte": "MiBy", "tebibyte": "TiBy", "tebibyte month": "TiBy.mo", "count": "count",
}

// Unit answers the unit of a price by the text a bill writes for it, and false
// for a text no price has a unit for.
func Unit(provider string) (string, bool) {
	unit, ok := units[billed[provider]]
	return unit, ok
}

// counts are what write left out of a service's SKUs.
type counts struct {
	unread  int64
	reasons []string
	other   int64
}

// unreadNamed is how many unread SKUs a source names.
const unreadNamed = 10

// write turns a service's SKUs into rows, a group for each place asked for:
// each region asked for, global, and each multi-region that holds a region
// asked for. A SKU stated twice with two values stops the build; one whose
// shape the build cannot read is left out and counted.
func write(into *prices.Builder, raw []json.RawMessage, service, id string, opts Options, retrieved time.Time, pages int64) ([]prices.Source, error) {
	source := CatalogAPI + "/services/" + id + "/skus"
	asked := map[string]bool{Global: true}
	for _, location := range opts.Locations {
		asked[location] = true
	}
	byPlace := map[string][]prices.Row{}
	var c counts
	seen := map[string][]byte{}
	for n, text := range raw {
		var s sku
		decoder := json.NewDecoder(bytes.NewReader(text))
		decoder.UseNumber()
		if err := decoder.Decode(&s); err != nil {
			c.unread++
			if len(c.reasons) < unreadNamed {
				c.reasons = append(c.reasons, fmt.Sprintf("SKU %d: %v", n+1, err))
			}
			continue
		}
		places := placesOf(s, asked)
		if len(places) == 0 {
			c.other++
			continue
		}
		rows, err := skuRows(s, service, source)
		if err != nil {
			c.unread++
			if len(c.reasons) < unreadNamed {
				c.reasons = append(c.reasons, fmt.Sprintf("SKU %s: %v", s.SkuID, err))
			}
			continue
		}
		for _, place := range places {
			for _, row := range rows {
				if place != Global {
					row.PricingRegionId = prices.Text(place)
				}
				text, _ := json.Marshal(row)
				key := place + "\x00" + row.SkuPriceId
				if earlier, ok := seen[key]; ok {
					if bytes.Equal(earlier, text) {
						continue
					}
					return nil, fmt.Errorf("%s: price %s is stated twice in %s with different values", source, row.SkuPriceId, place)
				}
				seen[key] = text
				byPlace[place] = append(byPlace[place], row)
			}
		}
	}
	var sources []prices.Source
	for _, place := range slices.Sorted(func(yield func(string) bool) {
		for place := range asked {
			if !yield(place) {
				return
			}
		}
		for place := range byPlace {
			if !asked[place] && !yield(place) {
				return
			}
		}
	}) {
		if opts.Only != nil && !opts.Only[[2]string{service, place}] {
			continue
		}
		rows := byPlace[place]
		if len(rows) == 0 {
			continue
		}
		group := into.Group(Provider, service, place, source, opts.Classes)
		setTierMaximums(rows)
		for _, row := range rows {
			if err := group.Add(row); err != nil {
				return nil, err
			}
		}
		if err := group.Close(); err != nil {
			return nil, err
		}
		reasons := slices.Clone(c.reasons)
		if reasons == nil {
			reasons = []string{}
		}
		sources = append(sources, prices.Source{
			URL: source, Service: service, Region: place, Version: Version,
			RetrievedAt: retrieved.UTC().Format(prices.TimeLayout), Rows: int64(len(rows)), Pages: pages,
			Unread: c.unread, UnreadReasons: reasons, NotAsked: c.other,
		})
	}
	return sources, nil
}

// placesOf answers the places of the asked ones a SKU's prices hold in: a
// regional SKU each region it names, a global SKU global, and a
// multi-regional SKU each region asked for that its serviceRegions name.
// Google sells the VMs of Iowa, South Carolina and Oregon by one such SKU,
// "E2 Instance Core running in Americas". One whose serviceRegions name a
// multi-region, as "europe", goes to that name when the multi-region holds a
// region asked for or is itself asked for; one stated for several is named
// by them all, joined by "+".
func placesOf(s sku, asked map[string]bool) []string {
	var places []string
	switch s.GeoTaxonomy.Type {
	case "GLOBAL":
		places = append(places, Global)
	case "REGIONAL":
		for _, region := range s.GeoTaxonomy.Regions {
			if asked[region] {
				places = append(places, region)
			}
		}
	case "MULTI_REGIONAL":
		for _, region := range s.ServiceRegions {
			if asked[region] {
				places = append(places, region)
			}
		}
		if len(places) > 0 {
			break
		}
		name := strings.Join(slices.Sorted(slices.Values(s.ServiceRegions)), "+")
		if name != "" && (asked[name] || slices.ContainsFunc(s.GeoTaxonomy.Regions, func(r string) bool { return asked[r] })) {
			places = append(places, name)
		}
	default:
		// A SKU with no taxonomy states its regions in serviceRegions,
		// where "global" names every region.
		for _, region := range s.ServiceRegions {
			if asked[region] {
				places = append(places, region)
			}
		}
	}
	return slices.Compact(slices.Sorted(slices.Values(places)))
}

// skuRows are the rows of one SKU: one for each tier of its price. An error
// says why the build cannot read its shape.
func skuRows(s sku, service, source string) ([]prices.Row, error) {
	kind, ok := usageTypes[s.Category.UsageType]
	if !ok {
		return nil, fmt.Errorf("the usage type %q, which this build does not read", s.Category.UsageType)
	}
	if len(s.PricingInfo) != 1 {
		return nil, fmt.Errorf("%d pricing infos, and the build reads one", len(s.PricingInfo))
	}
	info := s.PricingInfo[0]
	start, err := time.Parse(time.RFC3339Nano, info.EffectiveTime)
	if err != nil {
		return nil, fmt.Errorf("effectiveTime %q, not an RFC 3339 time", info.EffectiveTime)
	}
	if len(info.PricingExpression.TieredRates) == 0 {
		return nil, fmt.Errorf("no tiered rates")
	}
	// Google writes a space before the description of a few SKUs, which would
	// hide them from a mapping that names how a description starts.
	description := strings.TrimSpace(s.Description)
	var attributes prices.Object
	attributes.Add("description", description)
	attributes.Add("geoTaxonomy", s.GeoTaxonomy.Type)
	attributes.Add("resourceFamily", s.Category.ResourceFamily)
	attributes.Add("resourceGroup", s.Category.ResourceGroup)
	attributes.Add("serviceProviderName", s.ServiceProviderName)
	attributes.Add("serviceRegions", strings.Join(s.ServiceRegions, ","))
	attributes.Add("usageType", s.Category.UsageType)
	skuAttributes, err := attributes.Close()
	if err != nil {
		return nil, err
	}
	var terms prices.Object
	if info.AggregationInfo != nil {
		terms.Add("aggregationCount", string(info.AggregationInfo.AggregationCount))
		terms.Add("aggregationInterval", info.AggregationInfo.AggregationInterval)
		terms.Add("aggregationLevel", info.AggregationInfo.AggregationLevel)
	}
	terms.Add("displayQuantity", string(info.PricingExpression.DisplayQuantity))
	terms.Add("usageType", s.Category.UsageType)
	termAttributes, err := terms.Close()
	if err != nil {
		return nil, err
	}
	stamp := start.UTC().Format(prices.TimeLayout)
	var rows []prices.Row
	for _, tier := range info.PricingExpression.TieredRates {
		if tier.UnitPrice.CurrencyCode != "USD" {
			return nil, fmt.Errorf("priced in %q, and the build reads USD prices", tier.UnitPrice.CurrencyCode)
		}
		minimum, err := plain(string(tier.StartUsageAmount))
		if err != nil {
			return nil, fmt.Errorf("startUsageAmount %q: %w", tier.StartUsageAmount, err)
		}
		price, err := Amount(tier.UnitPrice.Units, string(tier.UnitPrice.Nanos))
		if err != nil {
			return nil, err
		}
		row := prices.NewListRow()
		row.ServiceProviderName = providerName
		row.PricingServiceName = service
		row.SkuId = s.SkuID
		// Google's FOCUS export writes SkuPriceId as sku.id and
		// price.tier_start_amount joined, and names no separator.
		row.SkuPriceId = s.SkuID + minimum
		row.SkuPriceDescription = description
		row.QuantityTierMinimum = minimum
		row.UnitPrice = price
		row.SkuPriceEffectiveStart = prices.Text(stamp)
		// The API states no publication date; the moment a price takes
		// effect is the one it gives, and it keeps a shard's bytes the same
		// from one read to the next.
		row.SkuPriceCreated, row.SkuPriceLastUpdated = stamp, stamp
		row.ProviderUnit = info.PricingExpression.UsageUnit
		row.ChargeCategory, row.ChargeClass = kind.category, kind.class
		if kind.term != "" {
			row.CommitmentDiscountCategory = prices.Text(prices.CommitmentUsage)
			row.PurchaseDurationType = prices.Text(kind.term)
			// Google bills a resource commitment each month of its term.
			row.PurchasePaymentModel = prices.Text("No Upfront")
		}
		row.SkuAttributes, row.TermAttributes = skuAttributes, termAttributes
		row.SourceUrl, row.SourceVersion = source, Version
		setUnit(&row)
		rows = append(rows, row)
	}
	return rows, nil
}

// Amount writes a price the API states as whole units and billionths as one
// decimal, exactly: units "1" and nanos 750000000 are 1.75. Both have the
// same sign; a negative price is refused, as no list price is one.
func Amount(units, nanos string) (string, error) {
	whole, err := decimal.Parse(cmpOr(units, "0"))
	if err != nil || whole.Scale() != 0 {
		return "", fmt.Errorf("units %q, not a whole number", units)
	}
	billionths, err := decimal.Parse(cmpOr(nanos, "0"))
	if err != nil || billionths.Scale() != 0 || billionths.Cmp(decimal.FromInt(999_999_999)) > 0 || billionths.Cmp(decimal.FromInt(-999_999_999)) < 0 {
		return "", fmt.Errorf("nanos %q, not a whole number of billionths", nanos)
	}
	if whole.Sign() < 0 || billionths.Sign() < 0 {
		return "", fmt.Errorf("a negative price, units %q and nanos %q", units, nanos)
	}
	return whole.Add(billionths.DivPow10(9)).String(), nil
}

func cmpOr(text, otherwise string) string {
	if text == "" {
		return otherwise
	}
	return text
}

// plain writes a JSON number in plain notation, exactly: 1E+3 is 1000.
func plain(number string) (string, error) {
	value, err := decimal.ParseNumber(number)
	if err != nil {
		return "", err
	}
	if value.Sign() < 0 {
		return "", fmt.Errorf("a negative amount")
	}
	return value.String(), nil
}

// setUnit maps a row's unit, or says it is not understood.
func setUnit(row *prices.Row) {
	if unit, ok := units[row.ProviderUnit]; ok {
		row.PricingUnit = unit
		return
	}
	row.PricingUnit = row.ProviderUnit
	row.UnitRefusal = prices.Text(fmt.Sprintf("Google states the unit %q, which Costroid does not map to a FOCUS unit", row.ProviderUnit))
}

// setTierMaximums sets each tier's QuantityTierMaximum to where the next tier
// of the same SKU starts.
func setTierMaximums(rows []prices.Row) {
	tiers := map[string][]int{}
	for n, row := range rows {
		tiers[row.SkuId] = append(tiers[row.SkuId], n)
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
