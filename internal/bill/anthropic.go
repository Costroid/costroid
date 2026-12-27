package bill

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/adminapi"
)

const (
	anthropicPageSize = 1000
	// anthropicReach is how long before now the analytics API answers for,
	// 365 days, less a week.
	anthropicReach = 358 * 24 * time.Hour
	// noModel is what some rows of the days before 2026-11-01 say in place of
	// null, for a cost of no one model.
	noModel         = "no-model"
	serviceStandard = "standard"
	servicePriority = "priority"
)

var anthropic = &Provider{
	Name: "anthropic", Title: "Anthropic", Variable: "ANTHROPIC_ADMIN_KEY",
	NamesPeople: true,
	service:     "Claude API",
	authorize:   adminapi.Anthropic,
	columns: withColumns(
		skuPriceDetails,
		column{"Tags", func(_ *page, c *charge) string { return c.tags }},
		column{"x_CostType", func(_ *page, c *charge) string { return c.costType }},
	),
	first: Month{time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)},
	reach: anthropicReach,
	read:  readAnthropic,
}

// analyticsDimensions are five, the most the API takes: what splits a price or
// a payer, and not the place a request ran.
var analyticsDimensions = []string{"workspace_id", "api_key_id", "model", "service_tier", "speed"}

// analyticsGroup is what a cost row and a usage row are both split by, and so
// what joins them. An empty text stands for null: no id and no name is empty.
type analyticsGroup struct {
	Workspace stated[string] `json:"workspace_id"`
	APIKey    stated[string] `json:"api_key_id"`
	Model     stated[string] `json:"model"`
	Tier      stated[string] `json:"service_tier"`
	Speed     stated[string] `json:"speed"`
}

func (g analyticsGroup) whole() bool {
	return g.Workspace.present && g.APIKey.present && g.Model.present && g.Tier.present && g.Speed.present
}

// groupKey is the day and the five dimensions both answers are grouped by.
type groupKey struct {
	day                                   time.Time
	workspace, apiKey, model, tier, speed string
}

func (g analyticsGroup) key(day time.Time) groupKey {
	return groupKey{day, g.Workspace.or(""), g.APIKey.or(""), g.Model.or(""), g.Tier.or(""), g.Speed.or("")}
}

type analyticsPage[T any] struct {
	Data        stated[[]T]    `json:"data"`
	HasMore     stated[bool]   `json:"has_more"`
	NextPage    *string        `json:"next_page"`
	RefreshedAt stated[string] `json:"data_refreshed_at"`
}

type analyticsCost struct {
	StartingAt time.Time `json:"starting_at"`
	EndingAt   time.Time `json:"ending_at"`
	Group      struct {
		analyticsGroup
		CostType  stated[string] `json:"cost_type"`
		TokenType stated[string] `json:"token_type"`
	} `json:"group"`
	Cost analyticsAmount `json:"cost"`
}

type analyticsAmount struct {
	Amount     stated[string] `json:"amount"`
	ListAmount stated[string] `json:"list_amount"`
	Currency   stated[string] `json:"currency"`
}

// units are the amount after discounts and the amount at the list price, in
// units of the currency. Anthropic states both in its hundredths.
func (a analyticsAmount) units() (billed, list string, ok bool) {
	billed, billedOK := shiftLeft(a.Amount.or(""), 2)
	list, listOK := shiftLeft(a.ListAmount.or(""), 2)
	return billed, list, billedOK && listOK && a.Currency.has()
}

type analyticsUsage struct {
	StartingAt time.Time      `json:"starting_at"`
	EndingAt   time.Time      `json:"ending_at"`
	Group      analyticsGroup `json:"group"`
	Usage      struct {
		Uncached      stated[figure] `json:"uncached_input_tokens"`
		CacheCreation struct {
			Hour        stated[figure] `json:"ephemeral_1h_input_tokens"`
			FiveMinutes stated[figure] `json:"ephemeral_5m_input_tokens"`
		} `json:"cache_creation"`
		CacheRead  stated[figure] `json:"cache_read_input_tokens"`
		Output     stated[figure] `json:"output_tokens"`
		ServerTool struct {
			WebSearch stated[figure] `json:"web_search_requests"`
		} `json:"server_tool_use"`
	} `json:"usage"`
}

const (
	costTokens    = "tokens"
	costWebSearch = "web_search"
)

var costTypes = []string{costTokens, costWebSearch, "code_execution", "session_usage"}

// tokenTypes are the cost report's token types, each with what it is in FOCUS
// 1.5's own property names, in the order they are written.
var tokenTypes = map[string][][2]string{
	"uncached_input_tokens":                    {{"TokenDirection", "Input"}, {"TokenCacheAction", "Uncached"}},
	"cache_read_input_tokens":                  {{"TokenDirection", "Input"}, {"TokenCacheAction", "Read"}},
	"cache_creation.ephemeral_5m_input_tokens": {{"TokenDirection", "Input"}, {"TokenCacheAction", "Write"}, {"x_CacheWriteLifetime", "5m"}},
	"cache_creation.ephemeral_1h_input_tokens": {{"TokenDirection", "Input"}, {"TokenCacheAction", "Write"}, {"x_CacheWriteLifetime", "1h"}},
	"output_tokens":                            {{"TokenDirection", "Output"}},
}

// counted is one usage row's counts, by token type and by costWebSearch.
type counted map[string]int64

func (u analyticsUsage) counts() (counted, error) {
	counts := counted{}
	for name, value := range map[string]stated[figure]{
		"uncached_input_tokens":                    u.Usage.Uncached,
		"cache_read_input_tokens":                  u.Usage.CacheRead,
		"cache_creation.ephemeral_5m_input_tokens": u.Usage.CacheCreation.FiveMinutes,
		"cache_creation.ephemeral_1h_input_tokens": u.Usage.CacheCreation.Hour,
		"output_tokens":                            u.Usage.Output,
		costWebSearch:                              u.Usage.ServerTool.WebSearch,
	} {
		count, ok := value.or("").count()
		if !ok {
			return nil, notRead("Anthropic's usage answer states no whole count of %s", name)
		}
		counts[name] = count
	}
	return counts, nil
}

// analyticsSpan is the part of a month one answer is asked for.
type analyticsSpan struct{ from, until time.Time }

func (s analyticsSpan) holds(from, until time.Time) bool {
	return from.Equal(from.UTC().Truncate(24*time.Hour)) && until.Equal(from.Add(24*time.Hour)) && !from.Before(s.from) && !until.After(s.until)
}

func (s analyticsSpan) query(dimensions []string, more ...string) url.Values {
	return url.Values{
		"starting_at":       {s.from.Format(midnight)},
		"ending_at":         {s.until.Format(midnight)},
		"time_bucket_width": {"1d"},
		"group_by[]":        slices.Concat(dimensions, more),
		"limit":             {strconv.Itoa(anthropicPageSize)},
		"order_by":          {"time"},
		"order":             {"asc"},
	}
}

// analytics reads one answer to its last page, and the instant its figures are
// whole to: the earliest any page states, or zero where Anthropic had none.
func analytics[T any](ctx context.Context, r *Reader, address string, query url.Values, each func(T) error) (time.Time, error) {
	var whole time.Time
	err := r.pages(ctx, address, query, "page", func(body []byte) (string, error) {
		var answer analyticsPage[T]
		if err := decode(body, &answer); err != nil || !answer.Data.has() || !answer.HasMore.has() || !answer.RefreshedAt.present {
			return "", notRead("Anthropic's answer is not the report this release reads")
		}
		rows := *answer.Data.value
		if stamp := answer.RefreshedAt.value; stamp != nil {
			at, err := time.Parse(time.RFC3339, *stamp)
			if err != nil {
				return "", notRead("Anthropic's answer does not say when its figures were last whole")
			}
			if whole.IsZero() || at.Before(whole) {
				whole = at
			}
		} else if len(rows) > 0 {
			return "", notRead("Anthropic's answer holds figures and does not say when they were last whole")
		}
		for _, row := range rows {
			if err := each(row); err != nil {
				return "", err
			}
		}
		return next(*answer.HasMore.value, answer.NextPage)
	})
	return whole, err
}

func readAnthropic(ctx context.Context, r *Reader, month Month, until time.Time) (answer, error) {
	span := analyticsSpan{month.start, until}
	usage := map[groupKey]counted{}
	var costs []analyticsCost
	wholeUsage, err := analytics(ctx, r, adminapi.AnthropicUsage, span.query(analyticsDimensions), func(row analyticsUsage) error {
		key := row.Group.key(row.StartingAt.UTC())
		if _, twice := usage[key]; twice || !row.Group.whole() || !span.holds(row.StartingAt, row.EndingAt) {
			return notRead("Anthropic's usage answer holds a row twice, or one that is no day of the month")
		}
		counts, err := row.counts()
		usage[key] = counts
		return err
	})
	if err != nil {
		return answer{}, err
	}
	wholeCost, err := analytics(ctx, r, adminapi.AnthropicCost, span.query(analyticsDimensions, "cost_type", "token_type"), func(row analyticsCost) error {
		if !row.Group.whole() || !span.holds(row.StartingAt, row.EndingAt) {
			return notRead("Anthropic's cost answer holds a row that is no day of the month")
		}
		costs = append(costs, row)
		return nil
	})
	if err != nil || wholeCost.IsZero() {
		return answer{}, err
	}
	// The day the figures were last whole at is not whole itself.
	if wholeUsage.IsZero() || wholeCost.Before(wholeUsage) {
		wholeUsage = wholeCost
	}
	if whole := wholeUsage.UTC().Truncate(24 * time.Hour); whole.Before(until) {
		until = whole
	}
	if !until.After(month.start) {
		return answer{}, nil
	}
	through := until.AddDate(0, 0, -1)
	keyed, err := r.anthropicCharges(ctx, costs, usage, until)
	if err != nil || len(keyed) == 0 {
		return answer{through: through}, err
	}
	of, err := r.shares(ctx, span)
	if err != nil {
		return answer{}, err
	}
	read := answer{through: through}
	if r.Teams != nil {
		if read.withoutTeam, err = r.Teams.hold(of.people); err != nil {
			return answer{}, err
		}
	}
	read.charges, read.apart = r.tagged(keyed, of)
	return read, nil
}

func (r *Reader) anthropicCharges(ctx context.Context, costs []analyticsCost, usage map[groupKey]counted, until time.Time) ([]keyedCharge, error) {
	type costKey struct {
		sharedKey
		tier, speed string
	}
	seen := map[costKey]bool{}
	var charges []keyedCharge
	for _, cost := range costs {
		charge, err := cost.charge(usage)
		if err != nil {
			return nil, err
		}
		group, tier := cost.Group.key(charge.day), cost.Group.Tier.or("")
		shared := sharedKey{charge.day, group.workspace, group.apiKey, group.model, charge.costType, cost.Group.TokenType.or(""), charge.currency}
		key := costKey{shared, tier, group.speed}
		if seen[key] {
			return nil, notRead("Anthropic's cost answer holds a row twice")
		}
		seen[key] = true
		if !charge.day.Before(until) || charge.free(tier) {
			continue
		}
		if charge.subAccount != "" {
			if charge.subAccountName, err = r.nameOf(ctx, charge.subAccount); err != nil {
				return nil, err
			}
		}
		charges = append(charges, keyedCharge{charge, shared, tier == tierBatch})
	}
	return charges, nil
}

// free reports a row that states no money and no billed use, which is left
// out. Usage under a Priority Tier commitment is such a row: Anthropic prices
// it at zero because the commitment covers it.
func (c charge) free(tier string) bool {
	return isZero(c.billed) && isZero(c.list) && (isZero(c.consumed) || tier == servicePriority)
}

func (c analyticsCost) charge(usage map[groupKey]counted) (charge, error) {
	costType, tokenType := c.Group.CostType.or(""), c.Group.TokenType.or("")
	properties, known := tokenTypes[tokenType]
	switch {
	case !slices.Contains(costTypes, costType), tokenType != "" && !known:
		return charge{}, notRead("Anthropic's cost answer names a kind of cost this release does not read: %q %q", costType, tokenType)
	// A token's cost names its token type, and nothing else names one. It need
	// not name a model: on Claude Enterprise a flat fee can be such a cost.
	case !c.Group.TokenType.present, (costType == costTokens) != known, !c.Cost.Currency.has():
		return charge{}, notRead("Anthropic's cost answer holds a row this release does not read")
	}
	billed, list, stated := c.Cost.units()
	if !stated {
		return charge{}, notRead("Anthropic's cost answer states an amount that is no plain decimal of cents")
	}
	model, tier, speed := c.Group.Model.or(""), c.Group.Tier, c.Group.Speed
	if model == noModel {
		model = ""
	}
	of := charge{
		day: c.StartingAt.UTC(), currency: *c.Cost.Currency.value, billed: billed, list: list,
		credential: c.Group.APIKey.or(""), subAccount: c.Group.Workspace.or(""),
		sku: costType, skuPrice: costType, costType: costType,
	}
	kind := costType
	if known {
		kind = tokenType
		if model != "" {
			of.sku = model
		}
		of.skuPrice = strings.Join([]string{of.sku, tokenType, tier.or(""), speed.or("")}, "|")
		of.skuDetails = skuDetails(model, properties, tier, speed)
	}
	of.description = described(model, kind, tier, speed)
	// A flat fee pays for no count of tokens, so a cost of no model takes none
	// from the usage of no model beside it.
	if counts, found := usage[c.Group.key(of.day)]; found && (known && model != "" || costType == costWebSearch) {
		of.consumedUnit, of.pricedUnit = "Requests", "1000 Requests"
		if known {
			of.consumedUnit, of.pricedUnit = "Tokens", "1000000 Tokens"
		}
		of.count(strconv.FormatInt(counts[kind], 10))
	}
	return of, nil
}

// count states a whole number of tokens or requests, and the blocks of them
// that are priced.
func (c *charge) count(number string) {
	block := 3
	if c.consumedUnit == "Tokens" {
		block = 6
	}
	c.consumed = number
	c.priced, _ = shiftLeft(number, block)
}

// counted is the count, or 0 where the usage answer states none.
func (c charge) counted() string {
	if c.consumed == "" {
		return "0"
	}
	return c.consumed
}

// described is the model and what was charged, with the tier and the speed
// only where they are not the standard ones.
func described(model, kind string, tier, speed stated[string]) string {
	var parts []string
	if model != "" {
		parts = append(parts, model)
	}
	parts = append(parts, kind)
	for _, part := range []stated[string]{tier, speed} {
		if part.has() && *part.value != serviceStandard {
			parts = append(parts, *part.value)
		}
	}
	return strings.Join(parts, ", ")
}

// skuDetails is one JSON object whose names stand in one order, so the same
// charge gives the same bytes.
func skuDetails(model string, properties [][2]string, tier, speed stated[string]) string {
	var named [][2]string
	if model != "" {
		named = append(named, [2]string{"ModelId", model})
	}
	named = append(named, properties...)
	if tier.has() {
		named = append(named, [2]string{"x_ServiceTier", *tier.value})
	}
	if speed.has() {
		named = append(named, [2]string{"x_Speed", *speed.value})
	}
	return objectOf(named)
}

// objectOf is one JSON object of texts, whose names stand in the order given.
func objectOf(named [][2]string) string {
	object := []byte{'{'}
	for i, property := range named {
		if i > 0 {
			object = append(object, ',')
		}
		object = append(object, quoted(property[0])+":"+quoted(property[1])...)
	}
	return string(append(object, '}'))
}

// quoted is a text as JSON. One read from strict JSON is valid UTF-8, so it
// always quotes.
func quoted(text string) string {
	value, _ := jsontext.AppendQuote(nil, text)
	return string(value)
}

// nameOf is the name of a workspace. The list is asked for once in a run, with
// the archived ones and the default one, so it names every workspace a cost
// can carry. A key that may not read the list can still read the costs, as one
// with the scope read:analytics alone does, and its workspaces are then named
// by their ids.
func (r *Reader) nameOf(ctx context.Context, workspace string) (string, error) {
	if r.names == nil {
		query := url.Values{"limit": {strconv.Itoa(anthropicPageSize)}, "include_archived": {"true"}, "include_default": {"true"}}
		err := r.listNames(ctx, adminapi.AnthropicWorkspaces, query, "after_id")
		var refused *adminapi.StatusError
		switch {
		case errors.As(err, &refused) && refused.Status == http.StatusForbidden:
			r.names, r.namesRefused = map[string]string{}, true
		case err != nil:
			return "", err
		}
	}
	if r.namesRefused {
		return workspace, nil
	}
	name, listed := r.names[workspace]
	if !listed {
		return "", notRead("Anthropic's cost answer names the workspace %q, and its list of workspaces does not", workspace)
	}
	return name, nil
}

type nameList struct {
	Data stated[[]struct {
		ID   stated[string] `json:"id"`
		Name stated[string] `json:"name"`
	}] `json:"data"`
	HasMore stated[bool] `json:"has_more"`
	LastID  *string      `json:"last_id"`
}

// listNames reads a list of ids and names to its last page.
func (r *Reader) listNames(ctx context.Context, address string, query url.Values, cursor string) error {
	names := map[string]string{}
	err := r.pages(ctx, address, query, cursor, func(body []byte) (string, error) {
		var list nameList
		if err := decode(body, &list); err != nil || !list.Data.has() || !list.HasMore.has() {
			return "", notRead("%s did not answer the list of names this release reads", r.Provider.Title)
		}
		for _, entry := range *list.Data.value {
			if _, twice := names[entry.ID.or("")]; twice || !entry.ID.has() {
				return "", notRead("%s listed one id twice", r.Provider.Title)
			}
			names[*entry.ID.value] = entry.Name.or("")
		}
		return next(*list.HasMore.value, list.LastID)
	})
	if err == nil {
		r.names = names
	}
	return err
}
