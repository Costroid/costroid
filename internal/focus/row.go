// Package focus holds the Costroid FOCUS row, version 0.14, and its writer.
package focus

import (
	"fmt"
	"strings"

	"github.com/Costroid/costroid/internal/decimal"
)

// MaxScale is the row contract's limit on fractional digits.
const MaxScale = 12

const cacheWritePrefix = "cache_write_"

// The values of PricingCategory a row states. A model request is priced at
// the catalog's rate, which is Standard. An infrastructure estimate priced
// from a price the provider varies, such as a Spot price, is Dynamic, as
// FOCUS 1.4 requires of "pricing [that] is determined by the service
// provider and may change over time"; the row contract allows Dynamic on an
// estimate's row alone.
const (
	PricingStandard = "Standard"
	PricingDynamic  = "Dynamic"
)

// TokenClass is a value of SkuMeter: a class of tokens, or WebSearch.
type TokenClass string

// The classes a row can carry.
const (
	InputUncached       TokenClass = "input_uncached"
	CacheRead           TokenClass = "cache_read"
	CacheWrite5m        TokenClass = "cache_write_5m"
	CacheWrite1h        TokenClass = "cache_write_1h"
	CacheWrite30m       TokenClass = "cache_write_30m"
	CacheWrite12h       TokenClass = "cache_write_12h"
	Output              TokenClass = "output"
	ReasoningOutput     TokenClass = "reasoning_output"
	CachedInputReported TokenClass = "cached_input_reported"
	// WebSearch is the searches a request ran on its provider's own search
	// tool. It counts requests and no tokens, so its row's units are its own.
	WebSearch TokenClass = "web_search"
)

// Informational reports whether a class repeats tokens a billed class counts.
func (c TokenClass) Informational() bool {
	return c == ReasoningOutput || c == CachedInputReported
}

// Cached reports whether a class is input read from or written to a prompt
// cache: cache_read and every cache_write class.
func (c TokenClass) Cached() bool {
	return c == CacheRead || c.Lifetime() != ""
}

// Lifetime is the value costroid/assumed_ttl takes on a row of this class, and
// empty for a class that is not a cache write.
func (c TokenClass) Lifetime() string {
	lifetime, isWrite := strings.CutPrefix(string(c), cacheWritePrefix)
	if !isWrite {
		return ""
	}
	return lifetime
}

// Tag keys of the per-PR convention, version 0.2.
const (
	TagSessionID        = "costroid/session_id"
	TagAgent            = "costroid/agent"
	TagAgentVersion     = "costroid/agent_version"
	TagModel            = "costroid/model"
	TagCostSource       = "costroid/cost_source"
	TagCostBasis        = "costroid/cost_basis"
	TagAttributionGrade = "costroid/attribution_grade"
	TagEnforcementGrade = "costroid/enforcement_grade"
	TagRunIdentity      = "costroid/run_identity"
	TagRepo             = "costroid/repo"
	TagPR               = "costroid/pr"
	TagCommitSHA        = "costroid/commit_sha"
	TagWorkflowRunID    = "costroid/workflow_run_id"
	TagAssumedTTL       = "costroid/assumed_ttl"
	// TagUncachedUnitPrice is the list price of uncached input for a cache
	// row's request, from the catalog that priced the row (tags/v0.7).
	TagUncachedUnitPrice = "costroid/uncached_unit_price"
	// TagEstimateQuality and TagPriceBundle, of tags/v0.7, state how much
	// of an infrastructure estimate's figure rests on what the plan states,
	// and the price bundle it was priced from.
	TagEstimateQuality = "costroid/estimate_quality"
	TagPriceBundle     = "costroid/price_bundle"
	// TagResource, TagMonthlyChange and TagProject, of tags/v0.8, name the
	// resource an infrastructure estimate's row prices, what the change adds to
	// its monthly cost and the project whose plan was priced.
	TagResource      = "costroid/resource"
	TagMonthlyChange = "costroid/monthly_change"
	TagProject       = "costroid/project"
	// TagSkuMonthlyChange, of tags/v0.9, is what the change adds to the
	// resource's monthly cost at the row's own SKU.
	TagSkuMonthlyChange = "costroid/sku_monthly_change"
)

// CostBasis is a value of costroid/cost_basis.
type CostBasis string

// The two bases a wrapped run can carry.
const (
	Measured       CostBasis = "measured"
	ListEquivalent CostBasis = "list_equivalent"
)

// Row is one model request, or the finest grain an agent reports, for one
// token class. In JSON lines every column is present and an absent value is null.
type Row struct {
	BilledCost          decimal.Decimal `json:"BilledCost"`
	BillingAccountID    string          `json:"BillingAccountId"`
	BillingAccountName  *string         `json:"BillingAccountName"`
	BillingCurrency     string          `json:"BillingCurrency"`
	BillingPeriodEnd    string          `json:"BillingPeriodEnd"`
	BillingPeriodStart  string          `json:"BillingPeriodStart"`
	ChargeCategory      string          `json:"ChargeCategory"`
	ChargeClass         *string         `json:"ChargeClass"`
	ChargeDescription   string          `json:"ChargeDescription"`
	ChargeFrequency     string          `json:"ChargeFrequency"`
	ChargePeriodEnd     string          `json:"ChargePeriodEnd"`
	ChargePeriodStart   string          `json:"ChargePeriodStart"`
	ConsumedQuantity    decimal.Decimal `json:"ConsumedQuantity"`
	ConsumedUnit        string          `json:"ConsumedUnit"`
	ContractedCost      decimal.Decimal `json:"ContractedCost"`
	ContractedUnitPrice decimal.Decimal `json:"ContractedUnitPrice"`
	CredentialID        *string         `json:"CredentialId"`
	EffectiveCost       decimal.Decimal `json:"EffectiveCost"`
	HostProviderName    *string         `json:"HostProviderName"`
	InvoiceIssuerName   string          `json:"InvoiceIssuerName"`
	ListCost            decimal.Decimal `json:"ListCost"`
	ListUnitPrice       decimal.Decimal `json:"ListUnitPrice"`
	PricingCategory     string          `json:"PricingCategory"`
	PricingQuantity     decimal.Decimal `json:"PricingQuantity"`
	PricingUnit         string          `json:"PricingUnit"`
	// PrincipalID is null on every row: no row names a principal.
	PrincipalID      *string          `json:"PrincipalId"`
	RegionID         *string          `json:"RegionId"`
	RegionName       *string          `json:"RegionName"`
	RequesterDetails []RequesterEntry `json:"RequesterDetails"`
	// ResourceID is the id the provider's bill writes for the resource an
	// infrastructure estimate's row prices. It is null on every other row, and
	// where the id is not known.
	ResourceID          *string           `json:"ResourceId"`
	ServiceCategory     string            `json:"ServiceCategory"`
	ServiceName         string            `json:"ServiceName"`
	ServiceProviderName string            `json:"ServiceProviderName"`
	ServiceSubcategory  string            `json:"ServiceSubcategory"`
	SkuID               string            `json:"SkuId"`
	SkuMeter            TokenClass        `json:"SkuMeter"`
	SkuPriceDetails     *SkuPriceDetails  `json:"SkuPriceDetails"`
	SkuPriceID          string            `json:"SkuPriceId"`
	SubAccountID        *string           `json:"SubAccountId"`
	SubAccountName      *string           `json:"SubAccountName"`
	Tags                map[string]string `json:"Tags"`
	CatalogVersion      *string           `json:"x_CostroidCatalogVersion"`
	OvershootBound      *decimal.Decimal  `json:"x_CostroidOvershootBound"`
	// RequestKey names the request or stand-in the row id hashes. It is null
	// on a row that is not a model request's, and on a row whose sender
	// stated none.
	RequestKey  *string `json:"x_CostroidRequestKey"`
	RowID       string  `json:"x_CostroidRowId"`
	ServiceTier *string `json:"x_CostroidServiceTier"`
}

// Check refuses a row the contract's arithmetic rules out. Rounding to fit is
// never an option: a figure past the scale limit is an error.
func (r Row) Check() error {
	amounts := map[string]decimal.Decimal{
		"ConsumedQuantity":    r.ConsumedQuantity,
		"ContractedCost":      r.ContractedCost,
		"ContractedUnitPrice": r.ContractedUnitPrice,
		"EffectiveCost":       r.EffectiveCost,
		"ListCost":            r.ListCost,
		"ListUnitPrice":       r.ListUnitPrice,
		"PricingQuantity":     r.PricingQuantity,
	}
	for column, amount := range amounts {
		if amount.Scale() > MaxScale {
			return fmt.Errorf("focus: %s %s has more than %d fractional digits", column, amount, MaxScale)
		}
		if amount.Sign() < 0 {
			return fmt.Errorf("focus: %s %s is negative", column, amount)
		}
	}
	if r.BilledCost.Sign() != 0 {
		return fmt.Errorf("focus: BilledCost %s is not 0", r.BilledCost)
	}
	if r.ListCost.Cmp(r.ListUnitPrice.Mul(r.PricingQuantity)) != 0 {
		return fmt.Errorf("focus: ListCost %s is not ListUnitPrice %s times PricingQuantity %s", r.ListCost, r.ListUnitPrice, r.PricingQuantity)
	}
	if r.ContractedCost.Cmp(r.ContractedUnitPrice.Mul(r.PricingQuantity)) != 0 {
		return fmt.Errorf("focus: ContractedCost %s is not ContractedUnitPrice %s times PricingQuantity %s", r.ContractedCost, r.ContractedUnitPrice, r.PricingQuantity)
	}
	return nil
}
