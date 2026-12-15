// Package prices holds cloud list prices as rows of the FOCUS 1.5 SkuPrice
// dataset, in Parquet shards that a signed manifest names, and answers a
// lookup with exactly one price or a refusal that says why.
//
// The shards are built at the user's site from the provider's own price
// list. Costroid publishes the code that builds them, never the prices.
package prices

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
)

// The values a row's columns take. FOCUS defines each; Costroid's own columns
// carry the x_Costroid prefix, as the ledger's do.
const (
	ChargeUsage    = "Usage"
	ChargePurchase = "Purchase"

	// ClassOnDemand, ClassCommitment and ClassSavingsPlan name a shard's
	// charge class and a row's x_CostroidChargeClass. A savings plan's rate is
	// a price a lookup gives only when asked for that class by name.
	ClassOnDemand    = "ondemand"
	ClassCommitment  = "commitment"
	ClassSavingsPlan = "savingsplan"

	// CommitmentSpend is FOCUS's commitment category of a plan that commits
	// to an amount an hour, as a savings plan does; CommitmentUsage of one
	// that commits to a resource, as a reservation does.
	CommitmentSpend = "Spend"
	CommitmentUsage = "Usage"

	// BasisPerUnit and BasisTermTotal say what UnitPrice is a price of: one
	// PricingUnit, or the whole term of a purchase, as Azure states a
	// reservation's price even where its unit reads "1 Hour".
	BasisPerUnit   = "per-unit"
	BasisTermTotal = "term-total"

	currencyUSD = "USD"
	payable     = "Payable"
	listPrice   = "List"
	// publicEligibility is FOCUS's value for a price anyone can buy at.
	publicEligibility = `{"IsGlobalScope":true}`
)

// Classes are the charge classes a build writes, in the order a bundle lists
// them.
var Classes = []string{ClassCommitment, ClassOnDemand, ClassSavingsPlan}

// Row is one price: a FOCUS 1.5 SkuPrice row and the columns that say where
// it came from. Every amount is a decimal string as the provider wrote it, and
// every time is RFC 3339 in UTC. A nil field is a null.
type Row struct {
	ChargeCategory             string  `parquet:"ChargeCategory"`
	CommitmentDiscountCategory *string `parquet:"CommitmentDiscountCategory,optional"`
	ContractId                 *string `parquet:"ContractId,optional"`
	PricingCurrency            string  `parquet:"PricingCurrency"`
	PricingCurrencyCategory    string  `parquet:"PricingCurrencyCategory"`
	PricingRegionId            *string `parquet:"PricingRegionId,optional"`
	PricingServiceName         string  `parquet:"PricingServiceName"`
	PricingUnit                string  `parquet:"PricingUnit"`
	PurchaseDurationType       *string `parquet:"PurchaseDurationType,optional"`
	PurchasePaymentModel       *string `parquet:"PurchasePaymentModel,optional"`
	QuantityTierMaximum        *string `parquet:"QuantityTierMaximum,optional"`
	QuantityTierMinimum        string  `parquet:"QuantityTierMinimum"`
	ServiceProviderName        string  `parquet:"ServiceProviderName"`
	SkuId                      string  `parquet:"SkuId"`
	SkuPriceCreated            string  `parquet:"SkuPriceCreated"`
	SkuPriceDescription        string  `parquet:"SkuPriceDescription"`
	SkuPriceEffectiveEnd       *string `parquet:"SkuPriceEffectiveEnd,optional"`
	SkuPriceEffectiveStart     *string `parquet:"SkuPriceEffectiveStart,optional"`
	SkuPriceEligibility        string  `parquet:"SkuPriceEligibility"`
	SkuPriceId                 string  `parquet:"SkuPriceId"`
	SkuPriceLastUpdated        string  `parquet:"SkuPriceLastUpdated"`
	UnitPrice                  string  `parquet:"UnitPrice"`
	UnitPriceType              string  `parquet:"UnitPriceType"`

	// ChargeClass is the shard the row belongs to: ondemand or commitment.
	ChargeClass string `parquet:"x_CostroidChargeClass"`
	// ProviderUnit is the unit as the provider wrote it.
	ProviderUnit string `parquet:"x_CostroidProviderUnit"`
	// UnitRefusal, when set, says why PricingUnit is the provider's text and
	// not a FOCUS unit. A lookup that reaches such a row is refused.
	UnitRefusal *string `parquet:"x_CostroidUnitRefusal,optional"`
	// PriceBasis says whether UnitPrice prices one PricingUnit or the whole
	// term: BasisPerUnit or BasisTermTotal.
	PriceBasis string `parquet:"x_CostroidPriceBasis"`
	// IsPrimaryMeterRegion is Azure's flag of a meter the bill charges in
	// this region; null where the provider states none.
	IsPrimaryMeterRegion *bool `parquet:"x_CostroidIsPrimaryMeterRegion,optional"`
	// SkuAttributes is every product attribute the provider states, as a JSON
	// object with sorted keys. A shard holds it once for each distinct object,
	// in the attribute table beside it, and a row holds the object's place in
	// that table, AttrSetId.
	SkuAttributes string `parquet:"-"`
	AttrSetId     int64  `parquet:"x_CostroidAttrSetId"`
	// TermAttributes is every term attribute the FOCUS columns do not hold,
	// as a JSON object with sorted keys.
	TermAttributes string `parquet:"x_CostroidTermAttributes"`
	// SourceUrl is the price list file the row was read from, and
	// SourceVersion the version that file states. The manifest gives the
	// time the file was read.
	SourceUrl     string `parquet:"x_CostroidSourceUrl"`
	SourceVersion string `parquet:"x_CostroidSourceVersion"`
}

// NewListRow is a row of a public list price in USD, with the columns every
// such row shares already set.
func NewListRow() Row {
	return Row{
		PricingCurrency:         currencyUSD,
		PricingCurrencyCategory: payable,
		UnitPriceType:           listPrice,
		PriceBasis:              BasisPerUnit,
		SkuPriceEligibility:     publicEligibility,
	}
}

// Check refuses a row that breaks a FOCUS rule the shard relies on: a missing
// required value, an amount that is not a plain decimal, a time that is not
// RFC 3339 in UTC, or a purchase column on a usage price.
func (r *Row) Check() error {
	for _, column := range [...]struct{ name, value string }{
		{"ChargeCategory", r.ChargeCategory}, {"PricingCurrency", r.PricingCurrency},
		{"PricingCurrencyCategory", r.PricingCurrencyCategory}, {"PricingServiceName", r.PricingServiceName},
		{"PricingUnit", r.PricingUnit}, {"QuantityTierMinimum", r.QuantityTierMinimum},
		{"ServiceProviderName", r.ServiceProviderName}, {"SkuId", r.SkuId}, {"SkuPriceCreated", r.SkuPriceCreated},
		{"SkuPriceDescription", r.SkuPriceDescription}, {"SkuPriceEligibility", r.SkuPriceEligibility},
		{"SkuPriceId", r.SkuPriceId}, {"SkuPriceLastUpdated", r.SkuPriceLastUpdated}, {"UnitPrice", r.UnitPrice},
		{"UnitPriceType", r.UnitPriceType}, {"x_CostroidChargeClass", r.ChargeClass}, {"x_CostroidPriceBasis", r.PriceBasis},
		{"x_CostroidSourceUrl", r.SourceUrl}, {"x_CostroidSourceVersion", r.SourceVersion},
	} {
		if column.value == "" {
			return fmt.Errorf("price %s has no %s", r.SkuPriceId, column.name)
		}
	}
	for _, column := range [...]struct {
		name  string
		value *string
	}{{"QuantityTierMaximum", r.QuantityTierMaximum}, {"QuantityTierMinimum", &r.QuantityTierMinimum}, {"UnitPrice", &r.UnitPrice}} {
		if column.value != nil {
			if _, err := decimal.Parse(*column.value); err != nil {
				return fmt.Errorf("price %s has %s %q, not a plain decimal: %w", r.SkuPriceId, column.name, *column.value, err)
			}
		}
	}
	for _, column := range [...]struct {
		name  string
		value *string
	}{{"SkuPriceCreated", &r.SkuPriceCreated}, {"SkuPriceEffectiveEnd", r.SkuPriceEffectiveEnd}, {"SkuPriceEffectiveStart", r.SkuPriceEffectiveStart}, {"SkuPriceLastUpdated", &r.SkuPriceLastUpdated}} {
		if column.value != nil {
			if _, err := ParseTime(*column.value); err != nil {
				return fmt.Errorf("price %s has %s %q: %w", r.SkuPriceId, column.name, *column.value, err)
			}
		}
	}
	if r.ChargeCategory == ChargeUsage && (r.PurchaseDurationType != nil || r.PurchasePaymentModel != nil) {
		return fmt.Errorf("price %s is a usage price with a purchase term", r.SkuPriceId)
	}
	if r.PriceBasis != BasisPerUnit && r.PriceBasis != BasisTermTotal {
		return fmt.Errorf("price %s has x_CostroidPriceBasis %q, not %s or %s", r.SkuPriceId, r.PriceBasis, BasisPerUnit, BasisTermTotal)
	}
	if r.ChargeCategory == ChargePurchase && r.PurchasePaymentModel == nil {
		return fmt.Errorf("price %s is a purchase with no PurchasePaymentModel", r.SkuPriceId)
	}
	for _, column := range [...][2]string{{"x_CostroidSkuAttributes", r.SkuAttributes}, {"x_CostroidTermAttributes", r.TermAttributes}} {
		if !stringObject(column[1]) {
			return fmt.Errorf("price %s has %s that is not a JSON object of strings", r.SkuPriceId, column[0])
		}
	}
	return nil
}

// stringObject reports whether text is one JSON object whose values are all
// strings.
func stringObject(text string) bool {
	decoder := jsontext.NewDecoder(strings.NewReader(text))
	if token, err := decoder.ReadToken(); err != nil || token.Kind() != '{' {
		return false
	}
	for decoder.PeekKind() == '"' {
		if _, err := decoder.ReadToken(); err != nil {
			return false
		}
		if token, err := decoder.ReadToken(); err != nil || token.Kind() != '"' {
			return false
		}
	}
	if token, err := decoder.ReadToken(); err != nil || token.Kind() != '}' {
		return false
	}
	_, err := decoder.ReadToken()
	return err == io.EOF
}

// TimeLayout is how a row writes a moment: FOCUS's DateTimeFormat.
const TimeLayout = "2006-01-02T15:04:05Z"

// ParseTime reads a moment as a row writes it.
func ParseTime(text string) (time.Time, error) {
	at, err := time.Parse(TimeLayout, text)
	if err != nil {
		return time.Time{}, errors.New("not a UTC time as 2006-01-02T15:04:05Z")
	}
	return at, nil
}

// An Object writes a JSON object of strings, as the attribute columns hold
// one. It keeps its members in the order they are added, so a caller that adds
// them by sorted key writes the same bytes for the same attributes. A member
// whose value is empty is left out.
type Object struct {
	text []byte
	err  error
}

// Add adds a member. A key or value that is not UTF-8 makes Close fail.
func (o *Object) Add(key, value string) {
	if value == "" || o.err != nil {
		return
	}
	if len(o.text) == 0 {
		o.text = append(o.text, '{')
	} else {
		o.text = append(o.text, ',')
	}
	if o.text, o.err = jsontext.AppendQuote(o.text, key); o.err != nil {
		return
	}
	o.text = append(o.text, ':')
	o.text, o.err = jsontext.AppendQuote(o.text, value)
}

// Close answers the object's text and empties the Object for the next one.
func (o *Object) Close() (string, error) {
	defer func() { o.text, o.err = o.text[:0], nil }()
	switch {
	case o.err != nil:
		return "", o.err
	case len(o.text) == 0:
		return "{}", nil
	}
	return string(o.text) + "}", nil
}

// Text is a pointer to text, for a column that allows nulls.
func Text(value string) *string { return &value }
