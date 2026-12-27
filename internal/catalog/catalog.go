// Package catalog prices token classes against the pinned sheets.
package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"time"

	catalogdata "github.com/Costroid/costroid/catalog"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

// Region and tier values the sheets use for default routing.
const (
	RegionGlobal = focus.RegionGlobal
	TierStandard = "standard"
	// TierFast is fast mode, which the sheets name as a tier.
	TierFast = "fast"
)

const dayLayout = "2006-01-02"

// ErrNoPrice means a sheet has neither a price nor a fallback for a class.
var ErrNoPrice = errors.New("catalog: no price and no fallback")

// Query names one token class of one request.
type Query struct {
	Provider    string
	Model       string
	Class       focus.TokenClass
	ServiceTier string
	Region      string
	// ContextInputTokens selects a long-context tier. Zero means the agent
	// reported no per-request input, and the lowest tier applies.
	ContextInputTokens int64
	At                 time.Time
	// Bound asks for a price no lower than any the sheet states, for a figure
	// that must not come out below the provider's. A model the sheet does not
	// name then takes the fallback row, never an earlier version's price.
	Bound bool
}

// Price is the answer to a Query.
type Price struct {
	SkuPriceID    string
	ListUnitPrice decimal.Decimal
	PricingUnit   string
	Fallback      bool
	FallbackBasis string
	// EndedOn is set on a fallback price when the sheet names the model, tier
	// and class, and their rows that held before the query's day had all
	// ended by it: the day the last of them ended, as YYYY-MM-DD. It is empty
	// when no row of theirs ended by that day, as for a model the sheet never
	// names.
	EndedOn string
	// StandIn is set on a fallback price when the sheet does not name the
	// model and an earlier version of it priced the query in place of the
	// fallback row: the model whose price this is.
	StandIn             string
	ResidencyMultiplier *decimal.Decimal
	// CacheMultiplier is the sheet's prompt_cache multiplier when the sheet
	// states the tier's input price and not the class's, and the price is the
	// one times the other. Nil when a row states the class's price.
	CacheMultiplier *Multiplier
	// ContextTierMin and ContextTierMax are the matched row's context tier,
	// as the sheet states it: a request's input is above the first and at or
	// below the second. Nil means the tier is open on that side.
	ContextTierMin, ContextTierMax *int64
}

// Multiplier is one multiplier row of a sheet.
type Multiplier struct {
	SkuPriceID string
	Factor     decimal.Decimal
}

// CacheNote names the prompt_cache multiplier a price was composed with.
func (m Multiplier) CacheNote(class focus.TokenClass) string {
	return fmt.Sprintf("input price times %s for %s, by %s", m.Factor, class, m.SkuPriceID)
}

// Catalog is one pinned release.
type Catalog struct {
	version string
	sheets  map[string]*sheet
}

type sheet struct {
	Provider            string `json:"Provider"`
	ServiceProviderName string `json:"ServiceProviderName"`
	SheetDate           string `json:"SheetDate"`
	Rows                []row  `json:"rows"`
}

type row struct {
	RowType                   string   `json:"RowType"`
	SkuPriceID                string   `json:"SkuPriceId"`
	ModelID                   string   `json:"ModelId"`
	RegionID                  string   `json:"RegionId"`
	ServiceTier               string   `json:"ServiceTier"`
	ContextTierMinInputTokens *int64   `json:"ContextTierMinInputTokens"`
	ContextTierMaxInputTokens *int64   `json:"ContextTierMaxInputTokens"`
	TokenClass                string   `json:"TokenClass"`
	ListUnitPrice             string   `json:"ListUnitPrice"`
	PricingUnit               string   `json:"PricingUnit"`
	EffectiveStart            string   `json:"EffectiveStart"`
	EffectiveEnd              *string  `json:"EffectiveEnd"`
	FallbackBasis             string   `json:"FallbackBasis"`
	ModifierKind              string   `json:"ModifierKind"`
	Multiplier                string   `json:"Multiplier"`
	FeeName                   string   `json:"FeeName"`
	AppliesToModels           []string `json:"AppliesToModels"`
	AppliesToTokenClasses     []string `json:"AppliesToTokenClasses"`
	// follows is set by Parse on a unit_price row that takes over from an
	// earlier price of its own: see startsOn.
	follows bool
}

// Load reads the release embedded in the binary.
func Load() (*Catalog, error) {
	sub, err := fs.Sub(catalogdata.Sheets, catalogdata.Version)
	if err != nil {
		return nil, fmt.Errorf("catalog: open embedded release: %w", err)
	}
	return Parse(catalogdata.Version, sub)
}

// Parse reads every sheet in a release directory. A release holds one sheet
// per provider; a second one is refused, because the lookup would read only
// one of them. Two releases are two catalogs, each parsed on its own.
func Parse(version string, release fs.FS) (*Catalog, error) {
	names, err := fs.Glob(release, "*.json")
	if err != nil {
		return nil, fmt.Errorf("catalog: list sheets: %w", err)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("catalog: release %s holds no sheet", version)
	}
	c := &Catalog{version: version, sheets: map[string]*sheet{}}
	files := map[string]string{}
	for _, name := range names {
		data, err := fs.ReadFile(release, name)
		if err != nil {
			return nil, fmt.Errorf("catalog: read %s: %w", name, err)
		}
		var s sheet
		if err := json.Unmarshal(data, &s); err != nil {
			return nil, fmt.Errorf("catalog: parse %s: %w", name, err)
		}
		if first, ok := files[s.Provider]; ok {
			return nil, fmt.Errorf("catalog: release %s holds two sheets for %s: %s and %s", version, s.Provider, first, name)
		}
		files[s.Provider] = name
		s.markFollowers()
		c.sheets[s.Provider] = &s
	}
	return c, nil
}

// Version names the release.
func (c *Catalog) Version() string {
	return c.version
}

// ServiceProviderName is the provider's name as its sheet states it.
func (c *Catalog) ServiceProviderName(provider string) (string, error) {
	s, ok := c.sheets[provider]
	if !ok {
		return "", fmt.Errorf("catalog: no sheet for provider %q", provider)
	}
	return s.ServiceProviderName, nil
}

// Lookup prices one token class. At the fast tier, a cache class the sheet
// prices only as a multiple of the input price is the fast input price times
// the class's prompt_cache multiplier. A model, tier or class the sheet does
// not name, or whose price ended before the query's day, takes a fallback
// price, and the Price says so and why. For a model whose name shows an earlier
// version the sheet prices in that tier and class, it is that version's price.
// For any other it is the sheet's non-zero fallback row.
func (c *Catalog) Lookup(q Query) (Price, error) {
	s, ok := c.sheets[q.Provider]
	if !ok {
		return Price{}, fmt.Errorf("catalog: no sheet for provider %q", q.Provider)
	}
	q.Class = s.writeClass(q.Class)
	if r := s.unitPrice(q); r != nil {
		return s.priced(r, q, nil)
	}
	if q.ServiceTier == TierFast {
		cache, err := s.promptCache(q)
		if err != nil {
			return Price{}, err
		}
		input := q
		input.Class = focus.InputUncached
		if r := s.unitPrice(input); cache != nil && r != nil {
			return s.priced(r, q, cache)
		}
	}
	if standIn := s.standIn(q.Model); standIn != "" && !q.Bound {
		earlier := q
		earlier.Model = standIn
		answer, err := c.Lookup(earlier)
		// A model the provider gives away says nothing about what the next version costs.
		if err != nil || (!answer.Fallback && answer.ListUnitPrice.Sign() > 0) {
			answer.Fallback, answer.StandIn = true, standIn
			return answer, err
		}
	}
	for i := range s.Rows {
		candidate := &s.Rows[i]
		if candidate.RowType == "fallback" && candidate.TokenClass == string(q.Class) && s.holdsOn(candidate, q.At) {
			return s.fallback(candidate, q)
		}
	}
	return Price{}, fmt.Errorf("%w: %s %s %s", ErrNoPrice, q.Provider, q.Model, q.Class)
}

// CacheWriteUnspecified is the class of a sheet that prices a cache write and
// states no lifetime of it.
const CacheWriteUnspecified focus.TokenClass = "cache_write_unspecified"

// writeClass is the class the sheet prices a cache write under: the write's
// own, and on a sheet that prices no write by its lifetime the one it has for
// all. Any other class is itself.
func (s *sheet) writeClass(class focus.TokenClass) focus.TokenClass {
	if class.Lifetime() == "" {
		return class
	}
	unspecified := false
	for i := range s.Rows {
		r := &s.Rows[i]
		if r.TokenClass == string(class) || slices.Contains(r.AppliesToTokenClasses, string(class)) {
			return class
		}
		unspecified = unspecified || r.TokenClass == string(CacheWriteUnspecified)
	}
	if unspecified {
		return CacheWriteUnspecified
	}
	return class
}

// PricesClass reports whether the class a SkuPriceId names is the price of a
// row's class: the same class, or the one price a sheet has for every cache
// write.
func PricesClass(named string, class focus.TokenClass) bool {
	return named == string(class) || named == string(CacheWriteUnspecified) && class.Lifetime() != ""
}

// WritesAsInputNote says how a request's cache writes were counted on a model
// PricesWrites is false of.
const WritesAsInputNote = "the price list states no price of a cache write for this model, so this request's cache writes are counted as uncached input"

// PricesWrites reports whether the provider's sheet prices a cache write of
// the model. It is true of a model the sheet does not name, whose writes take
// the fallback price.
func (c *Catalog) PricesWrites(provider, model string) bool {
	s := c.sheets[provider]
	if s == nil || !s.names(model) {
		return true
	}
	for i := range s.Rows {
		r := &s.Rows[i]
		class := focus.TokenClass(r.TokenClass)
		if r.RowType == "unit_price" && r.ModelID == model && (class.Lifetime() != "" || class == CacheWriteUnspecified) {
			return true
		}
	}
	return false
}

// The fee row that prices a provider's own web search tool, and the one unit
// this reader takes it in.
const (
	webSearchFee = "web_search"
	perThousand  = focus.SearchPricingUnit
)

// WebSearch is the price of a web search on the provider's own search tool,
// which it bills beside the tokens, by the sheet's fee row that holds on the
// day: its id, its unit and what 1,000 searches cost. It is false when the
// sheet states none, or states it by another unit.
func (c *Catalog) WebSearch(provider string, at time.Time) (focus.Price, bool, error) {
	s, ok := c.sheets[provider]
	if !ok {
		return focus.Price{}, false, fmt.Errorf("catalog: no sheet for provider %q", provider)
	}
	for i := range s.Rows {
		r := &s.Rows[i]
		if r.RowType != "fee" || r.FeeName != webSearchFee || r.PricingUnit != perThousand || !s.holdsOn(r, at) {
			continue
		}
		price, err := decimal.Parse(r.ListUnitPrice)
		if err != nil {
			return focus.Price{}, false, fmt.Errorf("catalog: %s: %w", r.SkuPriceID, err)
		}
		return focus.Price{SkuPriceID: r.SkuPriceID, PricingUnit: r.PricingUnit, ListUnitPrice: price}, true, nil
	}
	return focus.Price{}, false, nil
}

// unitPrice is the first unit_price row that answers the query, nil when
// none does.
func (s *sheet) unitPrice(q Query) *row {
	for i := range s.Rows {
		if s.matches(&s.Rows[i], q) {
			return &s.Rows[i]
		}
	}
	return nil
}

// promptCache is the prompt_cache multiplier for the query's model and
// class. A row that names the model is narrower than one that names none,
// and wins. Nil means no row applies.
func (s *sheet) promptCache(q Query) (*Multiplier, error) {
	var general *row
	for i := range s.Rows {
		r := &s.Rows[i]
		if r.RowType != "multiplier" || r.ModifierKind != "prompt_cache" || !s.holdsOn(r, q.At) ||
			!slices.Contains(r.AppliesToTokenClasses, string(q.Class)) {
			continue
		}
		if slices.Contains(r.AppliesToModels, q.Model) {
			return r.multiplier()
		}
		if len(r.AppliesToModels) == 0 && general == nil {
			general = r
		}
	}
	if general == nil {
		return nil, nil
	}
	return general.multiplier()
}

func (r *row) multiplier() (*Multiplier, error) {
	factor, err := decimal.Parse(r.Multiplier)
	if err != nil {
		return nil, fmt.Errorf("catalog: %s: %w", r.SkuPriceID, err)
	}
	return &Multiplier{SkuPriceID: r.SkuPriceID, Factor: factor}, nil
}

func (s *sheet) matches(r *row, q Query) bool {
	return r.RowType == "unit_price" &&
		r.ModelID == q.Model &&
		r.TokenClass == string(q.Class) &&
		r.ServiceTier == q.ServiceTier &&
		r.RegionID == RegionGlobal &&
		s.holdsOn(r, q.At) &&
		r.holdsContext(q.ContextInputTokens)
}

func (r *row) holdsContext(tokens int64) bool {
	if r.ContextTierMinInputTokens != nil && tokens <= *r.ContextTierMinInputTokens {
		return false
	}
	return r.ContextTierMaxInputTokens == nil || tokens <= *r.ContextTierMaxInputTokens
}

// holdsOn compares calendar days. A row's end is the first day it no longer
// holds, and its start is the day startsOn names.
func (s *sheet) holdsOn(r *row, at time.Time) bool {
	day := at.UTC().Format(dayLayout)
	if day < s.startsOn(r) {
		return false
	}
	return r.EffectiveEnd == nil || day < *r.EffectiveEnd
}

// startsOn is the first day a row holds. A row that starts by the sheet's
// date starts the day it was seen in force, and a request made earlier is
// still priced by the pinned release, so it holds from any day: empty. A row
// that starts after the sheet's date is a change the provider announced, and
// a row that follows an earlier price of its own takes over on its start, so
// each holds from its start.
func (s *sheet) startsOn(r *row) string {
	if r.EffectiveStart > s.SheetDate || r.follows {
		return r.EffectiveStart
	}
	return ""
}

// markFollowers marks each unit_price row that follows an earlier price: a
// row of the same model, service tier, region and class, in a context tier
// that meets its own, ended on or before its start. Without the mark, a row
// that starts by the sheet's date would also hold before that end, and the
// lookup would take whichever of the two came first in the file.
func (s *sheet) markFollowers() {
	type key struct{ model, tier, region, class string }
	prices := map[key][]*row{}
	for i := range s.Rows {
		if r := &s.Rows[i]; r.RowType == "unit_price" {
			k := key{r.ModelID, r.ServiceTier, r.RegionID, r.TokenClass}
			prices[k] = append(prices[k], r)
		}
	}
	for _, rows := range prices {
		for _, r := range rows {
			for _, earlier := range rows {
				if earlier != r && earlier.EffectiveEnd != nil && *earlier.EffectiveEnd <= r.EffectiveStart && contextsMeet(earlier, r) {
					r.follows = true
				}
			}
		}
	}
}

// contextsMeet reports whether some input holds both rows' context tiers: the
// fewest tokens above both lower bounds lies in each.
func contextsMeet(a, b *row) bool {
	var least int64
	for _, low := range []*int64{a.ContextTierMinInputTokens, b.ContextTierMinInputTokens} {
		if low != nil {
			least = max(least, *low+1)
		}
	}
	return a.holdsContext(least) && b.holdsContext(least)
}

// priced answers from one unit_price row. With a cache multiplier the row is
// the tier's input price, and the answer is that price times the multiplier,
// under the row's id with the query's class in place of the input class.
func (s *sheet) priced(r *row, q Query, cache *Multiplier) (Price, error) {
	price, err := decimal.Parse(r.ListUnitPrice)
	if err != nil {
		return Price{}, fmt.Errorf("catalog: %s: %w", r.SkuPriceID, err)
	}
	answer := Price{
		SkuPriceID:     r.SkuPriceID,
		ListUnitPrice:  price,
		PricingUnit:    r.PricingUnit,
		ContextTierMin: r.ContextTierMinInputTokens,
		ContextTierMax: r.ContextTierMaxInputTokens,
	}
	if cache != nil {
		id, ok := ReadPriceID(r.SkuPriceID)
		if !ok || id.Class != string(focus.InputUncached) {
			return Price{}, fmt.Errorf("catalog: %s does not name its class, so no price can be composed from it", r.SkuPriceID)
		}
		price = price.Mul(cache.Factor)
		id.Class = string(q.Class)
		answer.SkuPriceID, answer.ListUnitPrice, answer.CacheMultiplier = id.String(), price, cache
	}
	if q.Region == "" || q.Region == RegionGlobal {
		return answer, nil
	}
	factor, err := s.residency(q)
	if err != nil || factor == nil {
		return answer, err
	}
	answer.SkuPriceID = inRegion(answer.SkuPriceID, q.Region)
	answer.ListUnitPrice = price.Mul(*factor)
	answer.ResidencyMultiplier = factor
	return answer, nil
}

// inRegion names a price served in a region: the unit price id with the
// region in place of global, so the id beside a multiplied price is not the
// id of the global price.
func inRegion(id, region string) string {
	fields := strings.Split(id, ":")
	if len(fields) < 6 || fields[2] != RegionGlobal {
		return id
	}
	fields[2] = region
	return strings.Join(fields, ":")
}

// residency is the data_residency multiplier for the query's model in its
// region, nil when none applies.
func (s *sheet) residency(q Query) (*decimal.Decimal, error) {
	for i := range s.Rows {
		r := &s.Rows[i]
		if r.RowType != "multiplier" || r.ModifierKind != "data_residency" || r.RegionID != q.Region {
			continue
		}
		if len(r.AppliesToModels) > 0 && !slices.Contains(r.AppliesToModels, q.Model) {
			continue
		}
		factor, err := decimal.Parse(r.Multiplier)
		if err != nil {
			return nil, fmt.Errorf("catalog: %s: %w", r.SkuPriceID, err)
		}
		return &factor, nil
	}
	return nil, nil
}

// fallbackResidency is the multiplier a fallback price takes in the query's
// region: the largest data_residency multiplier for the region, so the
// fallback bounds every regional price as it bounds every global one. A
// multiplier that names its models is skipped only for a model the sheet
// prices and the multiplier leaves out, whose regional price is its global one.
func (s *sheet) fallbackResidency(q Query) (*decimal.Decimal, error) {
	if q.Region == "" || q.Region == RegionGlobal {
		return nil, nil
	}
	named := s.names(q.Model)
	var largest *decimal.Decimal
	for i := range s.Rows {
		r := &s.Rows[i]
		if r.RowType != "multiplier" || r.ModifierKind != "data_residency" || r.RegionID != q.Region {
			continue
		}
		if named && len(r.AppliesToModels) > 0 && !slices.Contains(r.AppliesToModels, q.Model) {
			continue
		}
		factor, err := decimal.Parse(r.Multiplier)
		if err != nil {
			return nil, fmt.Errorf("catalog: %s: %w", r.SkuPriceID, err)
		}
		if largest == nil || factor.Cmp(*largest) > 0 {
			largest = &factor
		}
	}
	return largest, nil
}

// names says whether any unit_price row of the sheet prices the model.
func (s *sheet) names(model string) bool {
	return slices.ContainsFunc(s.Rows, func(r row) bool { return r.RowType == "unit_price" && r.ModelID == model })
}

// FallbackNote is the note of a row this price, a fallback, priced.
func (p Price) FallbackNote() string {
	return focus.Fallback{EndedOn: p.EndedOn, StandIn: p.StandIn}.Note()
}

// fallback answers from the sheet's fallback row for the class, times the
// region's residency multiplier when the query names a region.
func (s *sheet) fallback(r *row, q Query) (Price, error) {
	price, err := decimal.Parse(r.ListUnitPrice)
	if err != nil {
		return Price{}, fmt.Errorf("catalog: %s: %w", r.SkuPriceID, err)
	}
	answer := Price{
		SkuPriceID:    r.SkuPriceID,
		ListUnitPrice: price,
		PricingUnit:   r.PricingUnit,
		Fallback:      true,
		FallbackBasis: r.FallbackBasis,
		EndedOn:       s.endedOn(q),
	}
	factor, err := s.fallbackResidency(q)
	if err != nil || factor == nil {
		return answer, err
	}
	answer.ListUnitPrice = price.Mul(*factor)
	answer.ResidencyMultiplier = factor
	return answer, nil
}

// endedOn is the day the sheet's price for the query's model, tier, class and
// context tier ended, for a query no row of theirs prices: the latest end
// among their rows that ended by the query's day. It is empty when none did.
// A fast-tier class the sheet prices as a multiple of the input price ended
// when the input price did.
func (s *sheet) endedOn(q Query) string {
	if ended := s.lastEnd(q); ended != "" || q.ServiceTier != TierFast {
		return ended
	}
	input := q
	input.Class = focus.InputUncached
	return s.lastEnd(input)
}

func (s *sheet) lastEnd(q Query) string {
	day := q.At.UTC().Format(dayLayout)
	last := ""
	for i := range s.Rows {
		r := &s.Rows[i]
		if r.RowType != "unit_price" || r.ModelID != q.Model || r.TokenClass != string(q.Class) ||
			r.ServiceTier != q.ServiceTier || r.RegionID != RegionGlobal || !r.holdsContext(q.ContextInputTokens) ||
			r.EffectiveEnd == nil || *r.EffectiveEnd > day {
			continue
		}
		last = max(last, *r.EffectiveEnd)
	}
	return last
}

// Ended is a model, or one service tier of a model, that a sheet prices on no
// day from the one asked about on.
type Ended struct {
	Provider            string
	ServiceProviderName string
	Model               string
	// ServiceTier is the service tier whose every price ended, as the sheet's
	// rows write it, while the model keeps a price in another tier. It is
	// empty when every price of the model ended.
	ServiceTier string
	// On is the first day none of the prices named holds, as YYYY-MM-DD.
	On string
}

// Ended lists, by provider, model and service tier, each model whose every
// unit price in its sheet ended by at's day, and each service tier of any
// other model whose every unit price in that tier ended by then; in both the
// last of them ended after the sheet's date. A model listed prices at the
// fallback tier from On, whatever its tier and class; a model listed with a
// tier prices there in that tier alone. A model whose every price ended is
// listed once, never by its tiers. A model or tier whose prices had all ended
// by the sheet's date is left out: the sheet carries them for the days before
// their end, and no newer release prices them again on that account.
func (c *Catalog) Ended(at time.Time) []Ended {
	day := at.UTC().Format(dayLayout)
	var ended []Ended
	for _, provider := range slices.Sorted(maps.Keys(c.sheets)) {
		s := c.sheets[provider]
		named := Ended{Provider: provider, ServiceProviderName: s.ServiceProviderName}
		models := s.lastEnds(day)
		for _, model := range slices.Sorted(maps.Keys(models)) {
			named.Model = model
			tiers := models[model]
			if on, all := everyTierEnded(tiers); all {
				if on > s.SheetDate {
					named.ServiceTier, named.On = "", on
					ended = append(ended, named)
				}
				continue
			}
			for _, tier := range slices.Sorted(maps.Keys(tiers)) {
				if on := tiers[tier]; on > s.SheetDate {
					named.ServiceTier, named.On = tier, on
					ended = append(ended, named)
				}
			}
		}
	}
	return ended
}

// lastEnds maps each model of the sheet to its service tiers, and each tier
// to the day the last of its unit prices ended by day: empty while one of
// them has not ended.
func (s *sheet) lastEnds(day string) map[string]map[string]string {
	models := map[string]map[string]string{}
	for i := range s.Rows {
		r := &s.Rows[i]
		if r.RowType != "unit_price" {
			continue
		}
		tiers := models[r.ModelID]
		if tiers == nil {
			tiers = map[string]string{}
			models[r.ModelID] = tiers
		}
		on, seen := tiers[r.ServiceTier]
		switch {
		case r.EffectiveEnd == nil || *r.EffectiveEnd > day:
			tiers[r.ServiceTier] = ""
		case !seen || (on != "" && *r.EffectiveEnd > on):
			tiers[r.ServiceTier] = *r.EffectiveEnd
		}
	}
	return models
}

// everyTierEnded is the day the last of a model's tiers ended, and whether
// every one of them did.
func everyTierEnded(tiers map[string]string) (string, bool) {
	last := ""
	for _, on := range tiers {
		if on == "" {
			return "", false
		}
		last = max(last, on)
	}
	return last, true
}
