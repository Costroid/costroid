package comment

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

// The prompt-cache figures are the Tokenomics Foundation's, from its "AI
// Tokenomics Prompt Cache Explainer" (CC BY 4.0), read over a run's rows:
//
//   - the cache hit rate is cache reads ÷ (cache reads + cache writes +
//     uncached input), in tokens;
//   - the cache cost efficiency is 1 − the input's cost ÷ the cost of the
//     same tokens as uncached input, both at list prices.
//
// Each is one agent's, on one model, in one currency and at one basis, and
// nothing is added across them.

// CacheState says what a CacheFigure can state.
type CacheState string

const (
	// CacheFigured states both figures.
	CacheFigured CacheState = "figured"
	// CacheUnpriced states the hit rate alone: a cache row states no
	// uncached price above zero, so the input has no uncached cost to compare
	// with.
	CacheUnpriced CacheState = "unpriced"
	// CacheNoPrices states neither: the catalog prices no cache read or
	// write for the model, so there is no cache to measure, which is not a
	// cache that read nothing.
	CacheNoPrices CacheState = "no_cache_prices"
	// CacheNoInput states neither: the rows hold no input tokens.
	CacheNoInput CacheState = "no_input"
	// CacheReleaseUnread states neither: nothing was cached, and this binary
	// does not carry the catalog release the rows name, so it cannot tell a
	// cache that read nothing from a model with no cache prices.
	CacheReleaseUnread CacheState = "release_unread"
)

const (
	// ratioPlaces is how many decimal places a figure is rounded to, half
	// to even, in the result object.
	ratioPlaces = 4
	// maxCacheFigures bounds the folded table and the result object.
	maxCacheFigures = 20
	// maxCacheLines bounds the lines under the figures table.
	maxCacheLines = 3
	// cacheLineShare is the least share of its currency and basis's input
	// cost, in percent, a model takes to get a line under the figures table.
	cacheLineShare = 1
)

// CacheFigure is how well one agent's prompt cache worked on one model, in
// one currency, at one basis.
type CacheFigure struct {
	Agent    Data
	Model    Data
	Currency string
	Basis    string
	State    CacheState
	Catalogs []Data
	// Tokens holds the input classes alone: input_uncached, cache_read and
	// each cache_write class the rows name.
	Tokens map[focus.TokenClass]decimal.Decimal
	// PromptCost is the ListCost of the input rows.
	PromptCost decimal.Decimal
	// UncachedEquivalent is what the same tokens cost as uncached input:
	// the input_uncached rows' ListCost, and each cache row's PricingQuantity
	// times its costroid/uncached_unit_price. It holds only when State is
	// CacheFigured.
	UncachedEquivalent decimal.Decimal
	// HitRate and Efficiency are rounded to ratioPlaces, half to even. Nil
	// when the state states none.
	HitRate    *decimal.Decimal
	Efficiency *decimal.Decimal
	// AssumedTTL are the lifetimes an adapter's rule assigned to the cache
	// writes, from costroid/assumed_ttl, sorted.
	AssumedTTL []string
	// FallbackRows counts the input rows the catalog priced at its fallback.
	FallbackRows int
	// UnpricedRows counts the cache rows that state no uncached price.
	UnpricedRows int
}

// cacheKey is one figure's agent, model, currency and basis.
type cacheKey struct {
	agent, model    Data
	currency, basis string
}

// cacheProbe is what the no_cache_prices check reads: the sheet, the model
// the catalog priced and the release, from the price id of a row.
type cacheProbe struct {
	provider, model, release string
	day                      time.Time
}

type cacheTally struct {
	figure   CacheFigure
	catalogs map[Data]struct{}
	assumed  map[string]struct{}
	probe    *cacheProbe
}

// addCache counts an agent's row into its cache figure. Only the three input
// buckets count: output, reasoning and the informational cache count are
// not input to a cache.
func (t *tally) addCache(parsed row, priced Trace, key figureKey) error {
	class := priced.Class
	if class != focus.InputUncached && !class.Cached() {
		return nil
	}
	agent, _ := parsed.Tags.Text(focus.TagAgent)
	model, _ := parsed.Tags.Text(focus.TagModel)
	k := cacheKey{Clean(agent), Clean(model), key.currency, key.basis}
	entry, found := t.cache[k]
	if !found {
		entry = &cacheTally{
			figure: CacheFigure{
				Agent: k.agent, Model: k.model, Currency: k.currency, Basis: k.basis,
				Tokens: map[focus.TokenClass]decimal.Decimal{},
			},
			catalogs: map[Data]struct{}{},
			assumed:  map[string]struct{}{},
		}
		t.cache[k] = entry
	}
	figure := &entry.figure
	figure.Tokens[class] = figure.Tokens[class].Add(priced.Tokens)
	figure.PromptCost = figure.PromptCost.Add(priced.Cost)
	if priced.Catalog != "" {
		entry.catalogs[priced.Catalog] = struct{}{}
	}
	if parsed.fallback() {
		figure.FallbackRows++
	}
	if entry.probe == nil && parsed.CatalogVersion != nil {
		entry.probe = parsed.cacheProbe()
	}
	if class == focus.InputUncached {
		figure.UncachedEquivalent = figure.UncachedEquivalent.Add(priced.Cost)
		return nil
	}
	if lifetime, err := parsed.Tags.Text(focus.TagAssumedTTL); err == nil && lifetime != "" {
		entry.assumed[lifetime] = struct{}{}
	}
	if _, stated := parsed.Tags[focus.TagUncachedUnitPrice]; !stated {
		// A row of no tokens costs nothing either way.
		if priced.Tokens.Sign() > 0 {
			figure.UnpricedRows++
		}
		return nil
	}
	text, err := parsed.Tags.Text(focus.TagUncachedUnitPrice)
	if err != nil {
		return err
	}
	price, err := parseAmount(focus.TagUncachedUnitPrice, text)
	if err != nil {
		return err
	}
	quantity, err := parseAmount("PricingQuantity", parsed.PricingQuantity)
	if err != nil {
		return err
	}
	figure.UncachedEquivalent = figure.UncachedEquivalent.Add(price.Mul(quantity))
	return nil
}

// cacheProbe reads the sheet and the model from the row's price id, as
// <sheet>:<model>:…. A row priced at the fallback names the fallback in place
// of its model, and probes the sheet's fallback.
func (r row) cacheProbe() *cacheProbe {
	parts := strings.Split(r.SkuPriceID, ":")
	if len(parts) < 2 {
		return nil
	}
	model := parts[1]
	if r.fallback() || model == fallbackPriceID {
		model = ""
	}
	day, err := time.Parse(time.RFC3339, r.ChargePeriodStart)
	if err != nil {
		return nil
	}
	return &cacheProbe{provider: parts[0], model: model, release: *r.CatalogVersion, day: day}
}

// cachePrices is what a probe's release says about the model's cache.
type cachePrices int

const (
	// cachePriced: the release prices a cache read or write for the model.
	cachePriced cachePrices = iota
	// cacheUnpriced: the release prices no cache for the model.
	cacheUnpriced
	// cacheReleaseUnread: the binary does not carry the release, or no row
	// names one, so nothing is known.
	cacheReleaseUnread
)

// cachePrices reads the probe's release, when the binary carries it.
func (p *cacheProbe) cachePrices() cachePrices {
	if p == nil {
		return cacheReleaseUnread
	}
	release, err := catalog.Release(p.release)
	if err != nil {
		return cacheReleaseUnread
	}
	if release.PricesCache(p.provider, p.model, p.day) {
		return cachePriced
	}
	return cacheUnpriced
}

// cacheFigures states every figure. Where the comment shows amounts it
// sorts and caps them by cost; a copy that withholds them sorts them by
// name (cacheInOrder).
func (t *tally) cacheFigures() []CacheFigure {
	figures := make([]CacheFigure, 0, len(t.cache))
	for _, entry := range t.cache {
		figures = append(figures, entry.state())
	}
	return figures
}

// cacheInOrder sorts and caps the figures a comment or a result object
// states. With amounts shown they run by currency, then basis, then the
// input's cost from the most. A copy that withholds amounts sorts by currency,
// basis, agent and model alone, and caps that order, so neither the order nor
// which figures are left out tells which model cost more.
func (l Ledger) cacheInOrder(shown bool) ([]CacheFigure, int) {
	ordered := slices.Clone(l.Cache)
	slices.SortFunc(ordered, func(a, b CacheFigure) int {
		byCost := 0
		if shown {
			byCost = b.PromptCost.Cmp(a.PromptCost)
		}
		return cmp.Or(
			cmp.Compare(a.Currency, b.Currency),
			cmp.Compare(a.Basis, b.Basis),
			byCost,
			cmp.Compare(a.Agent, b.Agent),
			cmp.Compare(a.Model, b.Model),
		)
	})
	kept := l.cacheKept()
	return ordered[:kept], len(ordered) - kept
}

// cacheKept is how many of the cache's figures a report states.
func (l Ledger) cacheKept() int {
	return min(len(l.Cache), cmp.Or(l.cacheLimit, maxCacheFigures))
}

func (c *cacheTally) state() CacheFigure {
	figure := c.figure
	figure.Catalogs, _ = capped(c.catalogs)
	for lifetime := range c.assumed {
		figure.AssumedTTL = append(figure.AssumedTTL, lifetime)
	}
	slices.Sort(figure.AssumedTTL)
	var read, input decimal.Decimal
	for class, tokens := range figure.Tokens {
		input = input.Add(tokens)
		if class == focus.CacheRead {
			read = tokens
		}
	}
	cached := input.Sub(figure.Tokens[focus.InputUncached])
	prices := cachePriced
	if cached.Sign() == 0 {
		prices = c.probe.cachePrices()
	}
	switch {
	case input.Sign() == 0:
		figure.State = CacheNoInput
	case prices == cacheUnpriced:
		figure.State = CacheNoPrices
	case prices == cacheReleaseUnread:
		figure.State = CacheReleaseUnread
	default:
		hit := read.Quo(input, ratioPlaces)
		figure.HitRate = &hit
		figure.State = CacheUnpriced
		if figure.UnpricedRows == 0 && figure.UncachedEquivalent.Sign() > 0 {
			saved := figure.UncachedEquivalent.Sub(figure.PromptCost).Quo(figure.UncachedEquivalent, ratioPlaces)
			figure.Efficiency = &saved
			figure.State = CacheFigured
		}
	}
	if figure.State != CacheFigured {
		figure.UncachedEquivalent = decimal.Decimal{}
	}
	return figure
}

// cacheLines picks the figures that get a line under the figures table, at
// most maxCacheLines, in the figures' order. With amounts shown, a figure
// gets one when its input cost is at least cacheLineShare percent of its
// currency and basis's. A copy that withholds amounts gives one to each
// figure with input, so the choice says nothing about cost.
func cacheLines(figures []CacheFigure, shown bool) []CacheFigure {
	if !shown {
		var lines []CacheFigure
		for _, figure := range figures {
			if figure.State != CacheNoInput && len(lines) < maxCacheLines {
				lines = append(lines, figure)
			}
		}
		return lines
	}
	totals := map[spendKey]decimal.Decimal{}
	for _, figure := range figures {
		key := spendKey{figure.Currency, figure.Basis}
		totals[key] = totals[key].Add(figure.PromptCost)
	}
	var lines []CacheFigure
	hundred := decimal.FromInt(100)
	for _, figure := range figures {
		total := totals[spendKey{figure.Currency, figure.Basis}]
		if figure.State == CacheNoInput || total.Sign() == 0 {
			continue
		}
		if figure.PromptCost.Mul(hundred).Cmp(total.Mul(decimal.FromInt(cacheLineShare))) < 0 {
			continue
		}
		lines = append(lines, figure)
		if len(lines) == maxCacheLines {
			break
		}
	}
	return lines
}

// Percent draws numerator ÷ denominator as a person reads it: one decimal
// place, then %, and a minus sign when the drawn figure is below zero. It is
// rounded once, half to even, from the exact operands, never from the
// four-place figure the result object stores, so a reader who divides the
// token counts in the folded table gets the same digit.
func Percent(numerator, denominator decimal.Decimal) string {
	text := numerator.Mul(decimal.FromInt(100)).Quo(denominator, 1).Fixed(1)
	if minus, found := strings.CutPrefix(text, "-"); found {
		return "−" + minus + "%"
	}
	return text + "%"
}

// hitOperands are a figure's cache reads and its whole input, in tokens.
func (f CacheFigure) hitOperands() (decimal.Decimal, decimal.Decimal) {
	var input decimal.Decimal
	for _, tokens := range f.Tokens {
		input = input.Add(tokens)
	}
	return f.Tokens[focus.CacheRead], input
}

// hitPercent draws the hit rate from its token counts.
func (f CacheFigure) hitPercent() string {
	return Percent(f.hitOperands())
}

// efficiencyPercent draws the cost efficiency from its amounts: what the
// cache saved over the uncached equivalent.
func (f CacheFigure) efficiencyPercent() string {
	return Percent(f.UncachedEquivalent.Sub(f.PromptCost), f.UncachedEquivalent)
}

// lifetimeWords names an assumed lifetime as a sentence does.
var lifetimeWords = map[string]string{"5m": "5 minutes", "1h": "1 hour", "30m": "30 minutes", "12h": "12 hours"}

// assumedWords names the assumed lifetimes, as "5 minutes" or "5 minutes or
// 1 hour".
func assumedWords(lifetimes []string) string {
	words := make([]string, 0, len(lifetimes))
	for _, lifetime := range lifetimes {
		if word, known := lifetimeWords[lifetime]; known {
			words = append(words, word)
		}
	}
	return strings.Join(words, " or ")
}

// cacheLine is the line a figure gets under the figures table. amounts says
// whether the comment shows amounts: the efficiency follows them, and the
// hit rate counts tokens alone, so it always shows.
func cacheLine(figure CacheFigure, agents bool, amounts bool) string {
	name := figure.Model.Code()
	if agents {
		name = figure.Agent.Code() + " on " + figure.Model.Code()
	}
	basis := basisLabels[figure.Basis]
	catalogs := codes(figure.Catalogs)
	head := fmt.Sprintf("Prompt cache, %s", name)
	switch figure.State {
	case CacheNoPrices:
		return fmt.Sprintf("%s: none. Catalog %s prices no prompt cache for this model.", head, catalogs)
	case CacheNoInput:
		return fmt.Sprintf("%s: no input tokens.", head)
	case CacheReleaseUnread:
		return fmt.Sprintf("%s: not figured. %s", head, releaseUnreadWords(figure))
	}
	line := fmt.Sprintf("%s: hit rate %s", head, figure.hitPercent())
	switch {
	case !amounts:
	case figure.State == CacheUnpriced:
		line += ". No cost efficiency: " + unpricedWords(figure)
		return line + fmt.Sprintf(" (%s, catalog %s).", basis, catalogs)
	default:
		efficiency := figure.efficiencyPercent()
		line += ", cost efficiency " + efficiency + " at list prices"
		if words := assumedWords(figure.AssumedTTL); words != "" {
			line += ", if its cache writes lasted " + words + ", which the agent did not state"
		}
		// The drawn figure decides, so "0.0%" never stands beside it.
		if strings.HasPrefix(efficiency, "−") {
			line += ". The cache writes cost more than the cache reads saved"
		}
	}
	fallback := ""
	if figure.FallbackRows > 0 {
		fallback = ", some at the catalog's fallback price"
	}
	return line + fmt.Sprintf(" (%s%s, catalog %s).", basis, fallback, catalogs)
}

// releaseUnreadWords says why a figure states neither ratio when the binary
// cannot read the catalog release the rows name.
func releaseUnreadWords(figure CacheFigure) string {
	if len(figure.Catalogs) == 0 {
		return "No cache was read or written, and the rows name no catalog release that says whether the model has a prompt cache."
	}
	return fmt.Sprintf("No cache was read or written, and this release of Costroid does not carry catalog %s, which says whether the model has a prompt cache.", codes(figure.Catalogs))
}

// unpricedWords says why a figure states no efficiency.
func unpricedWords(figure CacheFigure) string {
	if figure.UnpricedRows > 0 {
		return fmt.Sprintf("%d cache %s no uncached price, so the uncached cost is unknown",
			figure.UnpricedRows, plural(figure.UnpricedRows, "row states", "rows state"))
	}
	return "the uncached price is zero, so caching saved nothing to measure"
}

// codes joins names as code spans.
func codes(names []Data) string {
	spans := make([]string, 0, len(names))
	for _, name := range names {
		spans = append(spans, name.Code())
	}
	return strings.Join(spans, ", ")
}

// blockCache writes the figures as result/0.17 holds them, in
// cacheInOrder's order and cap. Withheld, an entry keeps its hit rate and
// drops every amount, token count and the efficiency, which is a ratio of
// amounts.
func blockCache(ledger Ledger, shown bool) ([]BlockCache, int) {
	figures, omitted := ledger.cacheInOrder(shown)
	entries := make([]BlockCache, 0, len(figures))
	for _, figure := range figures {
		entry := BlockCache{
			Agent:        figure.Agent,
			Model:        figure.Model,
			Currency:     figure.Currency,
			CostBasis:    figure.Basis,
			State:        figure.State,
			Catalogs:     nonNil(figure.Catalogs),
			AssumedTTL:   append([]string{}, figure.AssumedTTL...),
			FallbackRows: figure.FallbackRows,
			UnpricedRows: figure.UnpricedRows,
		}
		if figure.HitRate != nil {
			entry.HitRate = figure.HitRate.Fixed(ratioPlaces)
		}
		if shown {
			entry.Tokens = tokenStrings(figure.Tokens)
			entry.PromptCost = figure.PromptCost.String()
			if figure.State == CacheFigured {
				entry.UncachedEquivalent = figure.UncachedEquivalent.String()
				entry.CostEfficiency = figure.Efficiency.Fixed(ratioPlaces)
			}
		}
		entries = append(entries, entry)
	}
	return entries, omitted
}

// cacheView is the folded table of every figure.
type cacheView struct {
	Shown   bool
	Rows    []cacheRow
	Omitted int
	Credit  string
}

// cacheRow is one figure as the folded table states it. A cell the state has
// no figure for says why.
type cacheRow struct {
	Agent, Model, Basis                string
	Read, Write, Uncached              string
	HitRate                            string
	PromptCost, Equivalent, Efficiency string
}

// cacheDocs is the page that states the definitions and credits them.
const cacheDocs = "https://docs.costroid.com/prompt-cache"

// cacheCredit closes the folded table: whose definitions the figures are,
// under which licence, and where Costroid says how it reads them.
const cacheCredit = `Both figures follow the Tokenomics Foundation's "AI Tokenomics Prompt Cache Explainer" (CC BY 4.0). [How Costroid works them out](` + cacheDocs + `)`

// cacheOf states the lines under the figures table and the folded table, and
// nothing for a ledger with no input on a model.
func cacheOf(ledger Ledger, shown bool) ([]string, *cacheView) {
	if len(ledger.Cache) == 0 {
		return nil, nil
	}
	agents := map[Data]struct{}{}
	for _, figure := range ledger.Cache {
		agents[figure.Agent] = struct{}{}
	}
	figures, omitted := ledger.cacheInOrder(shown)
	var lines []string
	for _, figure := range cacheLines(figures, shown) {
		lines = append(lines, cacheLine(figure, len(agents) > 1, shown))
	}
	table := &cacheView{Shown: shown, Omitted: omitted, Credit: cacheCredit + "."}
	for _, figure := range figures {
		table.Rows = append(table.Rows, cacheRowOf(figure, shown))
	}
	return lines, table
}

func cacheRowOf(figure CacheFigure, shown bool) cacheRow {
	row := cacheRow{Agent: figure.Agent.Code(), Model: figure.Model.Code(), Basis: basisLabels[figure.Basis]}
	switch figure.State {
	case CacheNoPrices:
		row.HitRate, row.Equivalent, row.Efficiency = "No prompt cache in the catalog", "Not figured", "Not figured"
	case CacheNoInput:
		row.HitRate, row.Equivalent, row.Efficiency = "No input", "Not figured", "Not figured"
	case CacheReleaseUnread:
		row.HitRate, row.Equivalent, row.Efficiency = "Catalog not carried", "Not figured", "Not figured"
	default:
		row.HitRate = figure.hitPercent()
	}
	if !shown {
		return row
	}
	var write decimal.Decimal
	for class, tokens := range figure.Tokens {
		if class.Lifetime() != "" {
			write = write.Add(tokens)
		}
	}
	row.Read, row.Write, row.Uncached = figure.Tokens[focus.CacheRead].String(), write.String(), figure.Tokens[focus.InputUncached].String()
	row.PromptCost = Money(figure.Currency, figure.PromptCost.String())
	switch figure.State {
	case CacheFigured:
		row.Equivalent = Money(figure.Currency, figure.UncachedEquivalent.String())
		row.Efficiency = figure.efficiencyPercent()
		if len(figure.AssumedTTL) > 0 {
			row.Efficiency += ", if writes lasted " + assumedWords(figure.AssumedTTL)
		}
	case CacheUnpriced:
		row.Equivalent, row.Efficiency = "Unknown", "Unknown"
		if figure.UnpricedRows > 0 {
			row.Efficiency = fmt.Sprintf("No uncached price on %d %s", figure.UnpricedRows, plural(figure.UnpricedRows, "row", "rows"))
		}
	}
	return row
}
