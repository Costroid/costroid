package aws

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/prices"
)

// rateColumns are the columns of a savings plan file. Each row is one rate:
// the price an hour of one SKU costs under one plan.
var rateColumns = []string{
	"SKU", "RateCode", "Unit", "EffectiveDate", "DiscountedRate", "Currency",
	"DiscountedSKU", "DiscountedServiceCode", "DiscountedUsageType", "DiscountedOperation",
	"PurchaseOption", "LeaseContractLength", "LeaseContractLengthUnit",
	"ServiceCode", "UsageType", "Operation", "Description", "Instance Family",
	"Location", "Location Type", "Granularity", "Product Family",
	"DiscountedRegionCode", "DiscountedInstanceType",
}

// rates finds each column of a savings plan file by its name.
type rates struct {
	at     map[string]int
	object prices.Object
}

// newRateColumns refuses a savings plan file whose header lacks a column or
// has one this build does not know: a new column can change what a rate
// means.
func newRateColumns(header []string) (*rates, error) {
	r := &rates{at: map[string]int{}}
	for i, name := range header {
		if !slices.Contains(rateColumns, name) {
			return nil, fmt.Errorf("the header has a column %q this build does not read, so it cannot say what the file's rates mean; a newer release of Costroid may", name)
		}
		if _, twice := r.at[name]; twice {
			return nil, fmt.Errorf("the header names the column %q twice", name)
		}
		r.at[name] = i
	}
	for _, name := range rateColumns {
		if _, ok := r.at[name]; !ok {
			return nil, fmt.Errorf("the header has no %q column", name)
		}
	}
	return r, nil
}

func (r *rates) get(record []string, name string) string { return record[r.at[name]] }

// planDurations names a plan's term as the reservations' term attribute
// does, so one lookup flag reads both.
var planDurations = map[[2]string]string{{"1", "year"}: "1yr", {"3", "year"}: "3yr"}

// row reads one rate into a row of class savingsplan. The rate takes the
// attributes of the SKU it discounts from that SKU's own price list, so a
// lookup asks for it as it asks for the on-demand price; joined says it found
// them. A rate whose SKU that list does not state keeps the attributes the
// rate itself names.
func (r *rates) row(record []string, f file, m meta, group *prices.Group) (prices.Row, bool, error) {
	id := r.get(record, "RateCode")
	if currency := r.get(record, "Currency"); currency != "USD" {
		return prices.Row{}, false, fmt.Errorf("rate %s is in %q, and AWS's public price list is in USD", id, currency)
	}
	length := [2]string{r.get(record, "LeaseContractLength"), r.get(record, "LeaseContractLengthUnit")}
	duration, ok := planDurations[length]
	if !ok {
		return prices.Row{}, false, fmt.Errorf("rate %s has the term %s %s, which this build does not read", id, length[0], length[1])
	}
	if _, ok := payments[strings.ReplaceAll(r.get(record, "PurchaseOption"), " ", "")]; !ok {
		return prices.Row{}, false, fmt.Errorf("rate %s has the purchase option %q, which this build does not read", id, r.get(record, "PurchaseOption"))
	}
	effective, err := time.Parse(time.RFC3339, r.get(record, "EffectiveDate"))
	if err != nil {
		return prices.Row{}, false, fmt.Errorf("rate %s has EffectiveDate %q, not an RFC 3339 time", id, r.get(record, "EffectiveDate"))
	}
	row := prices.NewListRow()
	row.ServiceProviderName = providerName
	row.PricingServiceName = r.get(record, "DiscountedServiceCode")
	row.PricingRegionId = prices.Text(r.get(record, "DiscountedRegionCode"))
	row.SkuId = r.get(record, "DiscountedSKU")
	row.SkuPriceId = id
	row.SkuPriceDescription = r.get(record, "Description")
	row.ChargeCategory = prices.ChargeUsage
	row.CommitmentDiscountCategory = prices.Text(prices.CommitmentSpend)
	row.ChargeClass = prices.ClassSavingsPlan
	row.UnitPrice = r.get(record, "DiscountedRate")
	row.QuantityTierMinimum = "0"
	row.SkuPriceEffectiveStart = prices.Text(effective.UTC().Format(prices.TimeLayout))
	row.SkuPriceCreated, row.SkuPriceLastUpdated = m.published, m.published
	row.ProviderUnit = r.get(record, "Unit")
	if unit, ok := unitOf(row.ProviderUnit); ok {
		row.PricingUnit = unit
	} else {
		row.PricingUnit = row.ProviderUnit
		row.UnitRefusal = prices.Text(fmt.Sprintf("AWS states the unit %q, which Costroid does not map to a FOCUS unit", row.ProviderUnit))
	}
	// The plan's own terms, by sorted name.
	r.object.Add("LeaseContractLength", duration)
	r.object.Add("PurchaseOption", r.get(record, "PurchaseOption"))
	r.object.Add("SavingsPlanSku", r.get(record, "SKU"))
	r.object.Add("SavingsPlanType", r.get(record, "Product Family"))
	r.object.Add("TermType", "SavingsPlan")
	if row.TermAttributes, err = r.object.Close(); err != nil {
		return prices.Row{}, false, fmt.Errorf("rate %s has a term attribute that is not UTF-8", id)
	}
	attributes, joined := group.Attributes(row.SkuId)
	if !joined {
		r.object.Add("Instance Type", r.get(record, "DiscountedInstanceType"))
		r.object.Add("Location", r.get(record, "Location"))
		r.object.Add("Location Type", r.get(record, "Location Type"))
		r.object.Add("operation", r.get(record, "DiscountedOperation"))
		r.object.Add("usageType", r.get(record, "DiscountedUsageType"))
		if attributes, err = r.object.Close(); err != nil {
			return prices.Row{}, false, fmt.Errorf("rate %s has a product attribute that is not UTF-8", id)
		}
	}
	row.SkuAttributes = attributes
	row.SourceUrl, row.SourceVersion = f.canonical, m.version
	return row, joined, nil
}
