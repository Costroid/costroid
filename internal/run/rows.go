package run

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/cicontext"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

const (
	attributionGrade = "unattributed"
	runIdentity      = "unverified"
	nestedNote       = "nested session: started and ended inside this run"
	// unknownModel stands in for a model name outside modelPattern.
	unknownModel = "unknown-model"
)

// The tag convention's value patterns. A value that misses one is omitted,
// and a tag with no value is never written.
var (
	sessionTagPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,256}$`)
	versionTagPattern = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,64}$`)
	// modelPattern is the tag convention's pattern for costroid/model, with
	// its 128-character cap, and a name opens with a letter or a digit, as a
	// row's description opens with it. The agent writes the model name, so a
	// row states it only when it passes, and a name a team's prices.models can
	// state, such as a cloud's id with an @ version, reaches the rows as the
	// agent wrote it.
	modelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@-]{0,127}$`)
	// rowIDPattern is the shape of an x_CostroidRowId.
	rowIDPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// containModels returns the report with every model name outside
// modelPattern read as unknown-model, nested sessions included, and how many
// requests it renamed. The report it was given is left as it was.
func containModels(report adapter.Report) (adapter.Report, int) {
	renamed := 0
	report.Requests = slices.Clone(report.Requests)
	for i := range report.Requests {
		if !modelPattern.MatchString(report.Requests[i].Model) {
			report.Requests[i].Model = unknownModel
			renamed++
		}
	}
	report.Nested = slices.Clone(report.Nested)
	for i := range report.Nested {
		var count int
		report.Nested[i], count = containModels(report.Nested[i])
		renamed += count
	}
	return report, renamed
}

func unknownModelLine(renamed int) string {
	if renamed == 1 {
		return "1 request named a model outside the allowed characters, so its rows read " + unknownModel
	}
	return fmt.Sprintf("%d requests named a model outside the allowed characters, so their rows read %s", renamed, unknownModel)
}

// rowsDigest is the SHA-256 of the rows' x_CostroidRowId values, sorted, each
// followed by a line feed. It is empty for no rows, and for a row whose id is
// not 64 lower-case hex digits.
func rowsDigest(rows []focus.Row) string {
	if len(rows) == 0 {
		return ""
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		if !rowIDPattern.MatchString(row.RowID) {
			return ""
		}
		ids = append(ids, row.RowID)
	}
	slices.Sort(ids)
	digest := sha256.New()
	for _, id := range ids {
		digest.Write([]byte(id + "\n"))
	}
	return hex.EncodeToString(digest.Sum(nil))
}

// rowBuilder prices one report into rows.
type rowBuilder struct {
	catalog     *catalog.Catalog
	agent       string
	enforcement adapter.Enforcement
	account     string
	credential  string
	ci          cicontext.Context
	// held is the run's gateway key, nil without one. Its id is the rows'
	// credential, and its limits state the overshoot bound.
	held *heldKey
	// names is what costroid.yml states of model names under prices.models.
	names catalog.Names
}

// rows prices the run's requests, then each nested session's under its own
// session id, with a note that names it nested.
func (b rowBuilder) rows(report adapter.Report) ([]focus.Row, error) {
	rows, err := b.sessionRows(report, nil)
	if err != nil {
		return nil, err
	}
	for _, nested := range report.Nested {
		more, err := b.sessionRows(nested, []string{nestedNote})
		if err != nil {
			return nil, err
		}
		rows = append(rows, more...)
	}
	return rows, nil
}

// sessionRows prices one session's requests. A session that proved a
// subscription login says so on every row.
func (b rowBuilder) sessionRows(report adapter.Report, notes []string) ([]focus.Row, error) {
	if report.Subscription {
		notes = append(slices.Clone(notes), focus.NoteSubscription)
	}
	var rows []focus.Row
	for _, request := range report.Requests {
		if err := request.Tokens.Check(); err != nil {
			return nil, fmt.Errorf("run: request %s: %w", request.ID, err)
		}
		request = b.asked(request)
		reported := request.Model
		searches := b.settleWrites(b.pricedAs(request))
		request, err := b.withContextTier(searches)
		if err != nil {
			return nil, err
		}
		price, err := b.searchPrice(request)
		if err != nil {
			return nil, err
		}
		var unpriced []string
		if request.WebSearches > 0 && price == nil {
			unpriced = []string{focus.WebSearches{Count: request.WebSearches}.Note()}
		}
		for _, count := range request.Tokens.Counts() {
			row, err := b.row(report, request, reported, count, slices.Concat(notes, unpriced))
			if err != nil {
				return nil, err
			}
			rows = append(rows, row)
			// One row of the request notes the searches no row prices, so a
			// reader that adds the rows' notes counts each search once.
			unpriced = nil
		}
		if price == nil {
			continue
		}
		row, err := b.searchRow(report, searches, reported, price, notes)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// searchPrice is what the catalog says the web searches a request ran cost. It
// is nil for a request that ran none, and where the catalog states no price.
func (b rowBuilder) searchPrice(request adapter.Request) (*focus.Price, error) {
	if request.WebSearches <= 0 {
		return nil, nil
	}
	start, _ := focus.ChargePeriod(request.Start, request.End)
	price, priced, err := b.catalog.WebSearch(request.Provider, start)
	if err != nil || !priced {
		return nil, err
	}
	return &price, nil
}

// searchRow is the row of the web searches a request ran, which its provider
// bills beside the tokens. A search has no context tier, so request is the
// one whose tier was not read yet, without what that reading notes.
func (b rowBuilder) searchRow(report adapter.Report, request adapter.Request, reported string, price *focus.Price, notes []string) (focus.Row, error) {
	charge, err := b.charge(report, request, reported, adapter.Count{Class: focus.WebSearch, Tokens: request.WebSearches})
	if err != nil {
		return focus.Row{}, err
	}
	charge.Price = price
	charge.Notes = b.notes(request, reported, notes, nil)
	return focus.NewRow(charge), nil
}

// asked is the request with the model and the service tier its agent asked the
// provider for. A name made of a model and a mode becomes that model in that
// mode's tier, unless prices.models says how to price the name. A tier the
// sheet does not price the model in becomes the standard tier, where a provider
// serves a request whose tier it does not sell for the model.
func (b rowBuilder) asked(request adapter.Request) adapter.Request {
	if _, stated := b.names.PriceAs(request.Model); request.ModeNamed && !stated {
		if mode, found := b.catalog.Mode(request.Provider, request.Model); found {
			request.Model, request.ServiceTier = mode.Model, mode.ServiceTier
			return noted(request, mode.Words)
		}
	}
	if !request.TierAsked || request.ServiceTier == catalog.TierStandard {
		return request
	}
	tier := request.ServiceTier
	if b.catalog.LacksTier(request.Provider, b.pricedAs(request).Model, tier) {
		request.ServiceTier = catalog.TierStandard
		return noted(request, fmt.Sprintf("asked for the %s service tier, in which the catalog holds no price for the model, so the standard tier prices it", tier))
	}
	return noted(request, fmt.Sprintf("priced at the %s service tier the run asked for: its session file does not say which tier served it", tier))
}

// settleWrites counts the cache writes of a request GitHub served as uncached
// input where GitHub's price list states no price of a write for the model.
func (b rowBuilder) settleWrites(request adapter.Request) adapter.Request {
	writes := request.Tokens.CacheWrite5m + request.Tokens.CacheWrite1h + request.Tokens.CacheWrite30m
	if writes == 0 || request.Provider != catalog.ProviderGitHubCopilot || b.catalog.PricesWrites(request.Provider, request.Model) {
		return request
	}
	request.Tokens.InputUncached += writes
	request.Tokens.CacheWrite5m, request.Tokens.CacheWrite1h, request.Tokens.CacheWrite30m = 0, 0, 0
	request.AssumedWrite = ""
	return noted(request, catalog.WritesAsInputNote)
}

func noted(request adapter.Request, note string) adapter.Request {
	if request.Note != "" {
		note = request.Note + "; " + note
	}
	request.Note = note
	return request
}

// pricedAs is the request as its rows are priced: on a name prices.models
// prices as a model of the request's own sheet, that model. An entry on
// another sheet is not applied, because the two sheets do not price the same
// token classes.
func (b rowBuilder) pricedAs(request adapter.Request) adapter.Request {
	if target, stated := b.names.PriceAs(request.Model); stated && target.Provider == request.Provider {
		request.Model = target.Model
	}
	return request
}

// otherSheets says, for each name prices.models prices on another sheet than
// the one the run's requests on it are priced at, that its entry is not
// applied. Nested sessions are read too.
func (b rowBuilder) otherSheets(report adapter.Report) []string {
	var lines []string
	seen := map[string]bool{}
	var walk func(adapter.Report)
	walk = func(report adapter.Report) {
		for _, request := range report.Requests {
			target, stated := b.names.PriceAs(request.Model)
			if !stated || target.Provider == request.Provider || seen[request.Model] {
				continue
			}
			seen[request.Model] = true
			lines = append(lines, fmt.Sprintf("prices.models prices %s on the %s sheet, and this run's requests on it are priced on the %s sheet: the two sheets do not price the same token classes, so the entry is not applied", request.Model, target.Provider, request.Provider))
		}
		for _, nested := range report.Nested {
			walk(nested)
		}
	}
	walk(report)
	return lines
}

// row prices one class of a request as pricedAs gave it. reported is the
// model name the agent reported, which the row's costroid/model keeps.
func (b rowBuilder) row(report adapter.Report, request adapter.Request, reported string, count adapter.Count, notes []string) (focus.Row, error) {
	charge, err := b.charge(report, request, reported, count)
	if err != nil {
		return focus.Row{}, err
	}
	if count.Class.Informational() {
		charge.Notes = []string{focus.NoteInformational}
	} else {
		start, _ := focus.ChargePeriod(request.Start, request.End)
		price, err := b.catalog.Lookup(catalog.Query{
			Provider:           request.Provider,
			Model:              request.Model,
			Class:              count.Class,
			ServiceTier:        request.ServiceTier,
			Region:             request.Region,
			ContextInputTokens: reach(request),
			At:                 start,
		})
		if err != nil {
			return focus.Row{}, err
		}
		charge.Price = &focus.Price{SkuPriceID: price.SkuPriceID, PricingUnit: price.PricingUnit, ListUnitPrice: price.ListUnitPrice}
		charge.Notes = priceNotes(price, request, count.Class)
		if count.Class.Cached() {
			uncached, err := b.catalog.Lookup(catalog.Query{
				Provider:           request.Provider,
				Model:              request.Model,
				Class:              focus.InputUncached,
				ServiceTier:        request.ServiceTier,
				Region:             request.Region,
				ContextInputTokens: reach(request),
				At:                 start,
			})
			// A cache row states the uncached price only when the catalog
			// gives one in the row's own unit: a reader multiplies the row's
			// PricingQuantity by it.
			if err == nil && uncached.PricingUnit == price.PricingUnit {
				charge.Tags[focus.TagUncachedUnitPrice] = uncached.ListUnitPrice.String()
			}
		}
	}
	charge.Notes = b.notes(request, reported, notes, charge.Notes)
	return focus.NewRow(charge), nil
}

// charge is one class of a request with every fact but its price and notes.
func (b rowBuilder) charge(report adapter.Report, request adapter.Request, reported string, count adapter.Count) (focus.Charge, error) {
	provider, err := b.catalog.ServiceProviderName(request.Provider)
	if err != nil {
		return focus.Charge{}, err
	}
	charge := focus.Charge{
		RowID:               focus.RowIdentity(request.ID, count.Class),
		RequestKey:          focus.RequestKey(request.ID),
		Provider:            request.Provider,
		ServiceProviderName: provider,
		Model:               request.Model,
		Class:               count.Class,
		Tokens:              count.Tokens,
		Start:               request.Start,
		End:                 request.End,
		Account:             b.account,
		Credential:          b.credentialID(),
		Region:              request.Region,
		ServiceTier:         request.ServiceTier,
		CatalogVersion:      b.catalog.Version(),
		Basis:               report.CostBasis,
		Tags:                b.tags(report, request, reported, count.Class),
	}
	if b.enforcement.Grade == adapter.GradeGatewayPrecheck && b.held != nil {
		bound, err := overshootBound(b.catalog, b.held.grant, request)
		if err != nil {
			return focus.Charge{}, err
		}
		charge.OvershootBound = &bound
	}
	return charge, nil
}

// notes are a row's notes in their order: the session's, the request's own,
// what priced the row and how the run was held.
func (b rowBuilder) notes(request adapter.Request, reported string, session, priced []string) []string {
	var own []string
	if request.Note != "" {
		own = []string{request.Note}
	}
	if reported != request.Model {
		own = append(own, focus.MappedNote(request.Model))
	}
	return slices.Concat(session, own, priced, []string{b.enforcement.Note})
}

// reach is the input that selects an entry's context tier: the most any one
// request in it could hold. A request's own input is exact. The input of an
// entry coarser than a request is a sum over its requests, which none of them
// can pass, so the tier it selects is the highest any of them could reach, and
// prices the entry. A coarse entry that states no whole input is bounded the
// same way by its own input tokens. An entry with tier evidence has its input
// read by withContextTier.
func reach(request adapter.Request) int64 {
	if request.Grain == adapter.PerRequest || request.ContextInputTokens != 0 || request.TierEvidence != nil {
		return request.ContextInputTokens
	}
	tokens := request.Tokens
	return tokens.InputUncached + tokens.CacheRead + tokens.CacheWrite5m + tokens.CacheWrite1h + tokens.CacheWrite30m
}

// credentialID is the gateway key's id when the run holds one: a credential the
// wrapper drew and the gateway confirmed, in place of any the caller stated.
func (b rowBuilder) credentialID() string {
	if b.held != nil {
		return b.held.grant.KeyID
	}
	return b.credential
}

func priceNotes(price catalog.Price, request adapter.Request, class focus.TokenClass) []string {
	var notes []string
	if price.Fallback {
		notes = append(notes, price.FallbackNote())
	}
	if price.CacheMultiplier != nil {
		notes = append(notes, price.CacheMultiplier.CacheNote(class))
	}
	if price.ResidencyMultiplier != nil {
		notes = append(notes, focus.ResidencyNote(*price.ResidencyMultiplier, request.Region))
	}
	if note := tierNote(price, request); note != "" {
		notes = append(notes, note)
	}
	if request.AssumedWrite != "" {
		notes = append(notes, "cache lifetime assumed")
	}
	return notes
}

// tierNote says how far the context tier of an entry coarser than a request
// holds. The entry's input bounds each request's in it: at or below the
// matched tier's top, every request is in that tier. Past the lowest tier the
// sum says nothing about any one request, so the tier it selects, the highest
// any request could reach, prices the entry, and the note says its tier is
// unknown and the figure may read high. An entry with tier evidence keeps an
// input past a floor only when the agent's own figure puts its tokens in that
// tier or puts them in no tier, and keeps none when the figure puts them in
// the lowest tier; its own note says which, so this one says nothing.
func tierNote(price catalog.Price, request adapter.Request) string {
	if request.Grain == adapter.PerRequest || request.TierEvidence != nil && (request.ContextInputTokens == 0 || price.ContextTierMin != nil) {
		return ""
	}
	input, stated := reach(request), request.ContextInputTokens != 0
	switch {
	case input == 0:
		return ""
	case price.ContextTierMin != nil && stated:
		return fmt.Sprintf("one %s's input of %d tokens is a sum over its requests and passes the %d-token context tier boundary, and its requests' own inputs are unknown, so its context tier is unknown, and the prices above %d input tokens apply, which may read high", request.Grain, input, *price.ContextTierMin, *price.ContextTierMin)
	case price.ContextTierMin != nil:
		return fmt.Sprintf("one %s's total, and its source states no whole input, so its context tier is unknown, and the prices above %d input tokens, the most its %d input tokens could reach, apply, which may read high", request.Grain, *price.ContextTierMin, input)
	case price.ContextTierMax != nil && stated:
		return fmt.Sprintf("one %s's input of %d tokens is within the %d-token context tier, so each of its requests is too", request.Grain, input, *price.ContextTierMax)
	case price.ContextTierMax != nil:
		return fmt.Sprintf("one %s's total, and its source states no whole input, but its %d input tokens are within the %d-token context tier, so each of its requests is too", request.Grain, input, *price.ContextTierMax)
	}
	return ""
}

func (b rowBuilder) tags(report adapter.Report, request adapter.Request, reported string, class focus.TokenClass) map[string]string {
	source := report.CostSource
	if request.CostSource != "" {
		source = request.CostSource
	}
	tags := map[string]string{
		focus.TagAgent:            b.agent,
		focus.TagModel:            reported,
		focus.TagCostSource:       source,
		focus.TagCostBasis:        string(report.CostBasis),
		focus.TagAttributionGrade: attributionGrade,
		focus.TagEnforcementGrade: b.enforcement.Grade,
		focus.TagRunIdentity:      runIdentity,
	}
	if sessionTagPattern.MatchString(report.SessionID) {
		tags[focus.TagSessionID] = report.SessionID
	}
	if versionTagPattern.MatchString(report.AgentVersion) {
		tags[focus.TagAgentVersion] = report.AgentVersion
	}
	if class == request.AssumedWrite {
		tags[focus.TagAssumedTTL] = class.Lifetime()
	}
	maps.Copy(tags, b.ci.Tags())
	return tags
}

func listTotal(rows []focus.Row) decimal.Decimal {
	var total decimal.Decimal
	for _, row := range rows {
		total = total.Add(row.ListCost)
	}
	return total
}

// unpricedSearches counts the web searches the catalog states no price for,
// which the rows note and their total leaves out.
func unpricedSearches(rows []focus.Row) int64 {
	var count int64
	for _, row := range rows {
		searches, _ := focus.WebSearchesNoted(row.ChargeDescription)
		count += searches.Count
	}
	return count
}

// FallbackModel is a model with tokens the catalog's fallback tier priced.
type FallbackModel struct {
	Name string
	// EndedOn is the day the catalog's own price ended, empty when the catalog
	// states none for the model, tier and class.
	EndedOn string
	// StandIn is the earlier version whose price stood in, empty when the
	// sheet's highest price did.
	StandIn string
}

// fallbackModels are the models the rows name whose tokens the fallback tier
// priced, each once for each reason, in the rows' order.
func fallbackModels(rows []focus.Row) []FallbackModel {
	var models []FallbackModel
	for _, row := range rows {
		why, noted := focus.FallbackNoted(row.ChargeDescription)
		model := FallbackModel{Name: row.Tags[focus.TagModel], EndedOn: why.EndedOn, StandIn: why.StandIn}
		if noted && !slices.Contains(models, model) {
			models = append(models, model)
		}
	}
	return models
}
