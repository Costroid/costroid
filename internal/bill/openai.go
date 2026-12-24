package bill

import (
	"context"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/adminapi"
)

const (
	openAIBuckets  = "31"
	openAIListSize = "100"
)

var openAI = &Provider{
	Name: "openai", Title: "OpenAI", Variable: "OPENAI_ADMIN_KEY",
	service:   "OpenAI API",
	authorize: adminapi.OpenAI,
	columns:   withColumns(column{"x_QuantityUnit", func(_ *page, c *charge) string { return c.quantityUnit }}),
	read:      readOpenAI,

	detailsWhereStated: true,
}

type amount struct {
	Value    stated[figure] `json:"value"`
	Currency stated[string] `json:"currency"`
}

type costsPage struct {
	Data stated[[]struct {
		StartTime stated[figure]       `json:"start_time"`
		EndTime   stated[figure]       `json:"end_time"`
		Results   stated[[]costResult] `json:"results"`
	}] `json:"data"`
	HasMore  stated[bool] `json:"has_more"`
	NextPage *string      `json:"next_page"`
}

// costResult is one cost. The request groups by project and line item, so both
// stand in every result, null or not. The rest is optional in OpenAI's own
// reference.
type costResult struct {
	Amount    stated[amount] `json:"amount"`
	LineItem  stated[string] `json:"line_item"`
	ProjectID stated[string] `json:"project_id"`
	APIKeyID  *string        `json:"api_key_id"`
	// ListAmount is null for every day before 2026-12-17.
	ListAmount   *amount `json:"list_amount"`
	Quantity     *figure `json:"quantity"`
	QuantityUnit *string `json:"quantity_unit"`
	// Model and TokenType are null for a cost of no model or of no known kind
	// of token.
	Model     *string `json:"model"`
	TokenType *string `json:"token_type"`
}

// openAITokens are the kinds of token OpenAI names, in FOCUS 1.5's own words. A
// cost of one not here, as total, names its model alone.
var openAITokens = map[string][][2]string{
	"input":                 {{"TokenDirection", "Input"}, {"TokenCacheAction", "Uncached"}},
	"input_cached":          {{"TokenDirection", "Input"}, {"TokenCacheAction", "Read"}},
	"input_cache_write_30m": {{"TokenDirection", "Input"}, {"TokenCacheAction", "Write"}, {"x_CacheWriteLifetime", "30m"}},
	"input_cache_write_12h": {{"TokenDirection", "Input"}, {"TokenCacheAction", "Write"}, {"x_CacheWriteLifetime", "12h"}},
	"output":                {{"TokenDirection", "Output"}},
}

// details are the model and the kind of token as FOCUS writes them, empty where
// OpenAI names no model.
func (c costResult) details() string {
	if c.Model == nil {
		return ""
	}
	named := [][2]string{{"ModelId", *c.Model}}
	if c.TokenType != nil {
		named = append(named, openAITokens[*c.TokenType]...)
	}
	return objectOf(named)
}

// quantityUnits are the units OpenAI names, with FOCUS's and the power of ten
// between them. A unit not here gives a row no quantity.
var quantityUnits = map[string]struct {
	consumed, priced string
	shift            int
}{
	"tokens":           {"Tokens", "Tokens", 0},
	"1000_tokens":      {"Tokens", "1000 Tokens", 3},
	"duration_seconds": {"Seconds", "Seconds", 0},
	"duration_minutes": {"Minutes", "Minutes", 0},
	"duration_hours":   {"Hours", "Hours", 0},
	"gibibyte_hours":   {"GiB-Hours", "GiB-Hours", 0},
	"images":           {"Images", "Images", 0},
	"characters":       {"Characters", "Characters", 0},
}

var currencyCode = regexp.MustCompile(`^[A-Za-z]{3}$`)

func readOpenAI(ctx context.Context, r *Reader, month Month, until time.Time) ([]charge, time.Time, error) {
	var charges []charge
	var through time.Time
	days := map[time.Time]bool{}
	query := url.Values{
		"start_time":   {strconv.FormatInt(month.start.Unix(), 10)},
		"end_time":     {strconv.FormatInt(until.Unix(), 10)},
		"bucket_width": {"1d"},
		"limit":        {openAIBuckets},
		"group_by[]":   {"project_id", "line_item", "api_key_id"},
	}
	err := r.pages(ctx, adminapi.OpenAICosts, query, "page", func(body []byte) (string, error) {
		var answer costsPage
		if err := decode(body, &answer); err != nil || !answer.Data.has() || !answer.HasMore.has() {
			return "", notRead("OpenAI's answer is not the cost report this release reads")
		}
		for _, bucket := range *answer.Data.value {
			from, fromOK := bucket.StartTime.or("").count()
			to, toOK := bucket.EndTime.or("").count()
			day := time.Unix(from, 0).UTC()
			span := analyticsSpan{month.start, until}
			if !fromOK || !toOK || !bucket.Results.has() || days[day] || !span.holds(day, time.Unix(to, 0).UTC()) {
				return "", notRead("OpenAI's cost report holds a day twice, or one that is no day of the month")
			}
			days[day] = true
			for _, result := range *bucket.Results.value {
				charge, err := result.charge(day)
				if err != nil {
					return "", err
				}
				charges = append(charges, charge)
			}
			if len(*bucket.Results.value) > 0 && day.After(through) {
				through = day
			}
		}
		return next(*answer.HasMore.value, answer.NextPage)
	})
	if err != nil {
		return nil, time.Time{}, err
	}
	for i := range charges {
		if err := r.nameProject(ctx, &charges[i]); err != nil {
			return nil, time.Time{}, err
		}
	}
	return charges, through, nil
}

func (c costResult) charge(day time.Time) (charge, error) {
	if !c.Amount.has() || !c.LineItem.has() || !c.ProjectID.present {
		return charge{}, notRead("OpenAI's cost report holds a cost with no amount or no line item")
	}
	stated := *c.Amount.value
	billed, ok := stated.Value.or("").exact(0)
	currency := stated.Currency.or("")
	if !ok || !currencyCode.MatchString(currency) {
		return charge{}, notRead("OpenAI's cost report states an amount this release cannot keep exactly")
	}
	of := charge{
		day: day, currency: strings.ToUpper(currency), billed: billed, list: billed,
		description: *c.LineItem.value, sku: *c.LineItem.value, skuPrice: *c.LineItem.value,
		subAccount: c.ProjectID.or(""), skuDetails: c.details(),
	}
	if c.APIKeyID != nil {
		of.credential = *c.APIKeyID
	}
	if c.ListAmount != nil {
		// One row has one currency, so a list price in another has no cell.
		if of.list, ok = c.ListAmount.Value.or("").exact(0); !ok || !strings.EqualFold(c.ListAmount.Currency.or(""), currency) {
			return charge{}, notRead("OpenAI's cost report states a list price this release cannot keep exactly")
		}
	}
	if c.QuantityUnit != nil {
		of.quantityUnit = *c.QuantityUnit
	}
	if c.Quantity != nil {
		// A quantity that cannot be kept exactly is never dropped in silence,
		// whatever its unit.
		priced, ok := c.Quantity.exact(0)
		if !ok {
			return charge{}, notRead("OpenAI's cost report states a quantity this release cannot keep exactly")
		}
		if unit, known := quantityUnits[of.quantityUnit]; known {
			of.consumed, _ = c.Quantity.exact(unit.shift)
			of.consumedUnit, of.priced, of.pricedUnit = unit.consumed, priced, unit.priced
		}
	}
	return of, nil
}

// nameProject names the project of a charge. Projects are archived and never
// deleted, so the list with the archived ones names each. A cost with no
// project has no sub-account.
func (r *Reader) nameProject(ctx context.Context, of *charge) error {
	if of.subAccount == "" {
		return nil
	}
	if r.names == nil {
		query := url.Values{"limit": {openAIListSize}, "include_archived": {"true"}}
		if err := r.listNames(ctx, adminapi.OpenAIProjects, query, "after"); err != nil {
			return err
		}
	}
	name, listed := r.names[of.subAccount]
	if !listed {
		return notRead("OpenAI's cost report names the project %q, and its list of projects does not", of.subAccount)
	}
	of.subAccountName = name
	return nil
}
