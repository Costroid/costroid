package comment

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/adapter/ghaw"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/policy"
)

const (
	maxAmountLength = 64
	// maxFigures and maxNames bound the table and the block, so a rows file of
	// any size renders to a comment of a few kilobytes.
	maxFigures = 20
	maxNames   = 10
	// maxTraceLines bounds one figure's trace and maxTraceTotal every trace
	// together, so the traces stay well inside the comment's limit.
	maxTraceLines = 8
	maxTraceTotal = 40
	// informationalUnit is the PricingUnit of a class that repeats tokens a
	// billed class counts.
	informationalUnit = "Informational Tokens"
	// searchesPerUnit is how many searches one focus.SearchPricingUnit holds.
	searchesPerUnit = 1000
	// maxRequests bounds the requests kept per currency and basis for the
	// overshoot. Past it the overshoot in tokens is not stated.
	maxRequests = 100000
)

var (
	currencyPattern    = regexp.MustCompile(`^[A-Z]{3}$`)
	pricingUnitPattern = regexp.MustCompile(`^([1-9][0-9]{0,11}) Tokens$`)
)

var (
	costBases    = []string{string(focus.Measured), string(focus.ListEquivalent), "estimate", "billed", "derived"}
	grades       = []string{"exact", "windowed", "unattributed"}
	tokenClasses = []focus.TokenClass{
		focus.InputUncached, focus.CacheRead, focus.CacheWrite5m, focus.CacheWrite30m,
		focus.CacheWrite1h, focus.CacheWrite12h, focus.Output, focus.ReasoningOutput, focus.CachedInputReported,
	}
	// rowClasses are every class a row can carry, in the order a trace lists
	// them.
	rowClasses = append(slices.Clone(tokenClasses), focus.WebSearch)
)

// Figure is the exact sum of ListCost over rows that share a currency, a basis
// and both grades. No figure spans two currencies.
type Figure struct {
	Currency    string
	Basis       string
	Attribution string
	Enforcement string
	Cost        decimal.Decimal
	Rows        int
	// FallbackRows counts the rows the catalog priced at its fallback tier.
	FallbackRows int
	// Trace is the arithmetic behind Cost, one line per catalog, class and
	// price. TraceOmitted counts the lines left out of it.
	Trace        []Trace
	TraceOmitted int
	// Tokens is every token count of the figure by class, with no cap.
	Tokens map[focus.TokenClass]decimal.Decimal
	// Catalogs are the catalog versions of the figure's rows.
	Catalogs []Data
	// ProxyCap is the AI-credit cap gh-aw's proxy held the run to, as every
	// row of the figure states it, empty when one states none or another.
	ProxyCap string
	// Subscription is true when every row of the figure notes a run that
	// proved a subscription login.
	Subscription bool
	// Searched are the web searches the figure has rows for, which Cost holds
	// and no token count does.
	Searched Searches
	// SearchesLeft are the web searches the rows note, which Cost leaves out.
	SearchesLeft Searches
}

// Trace is the rows of one Figure that share a catalog, a class and a price.
// Cost is UnitPrice times Tokens over the size of Unit, exactly. On a line of
// web searches Tokens counts them.
type Trace struct {
	Catalog   Data
	Class     focus.TokenClass
	PriceID   Data
	UnitPrice decimal.Decimal
	// Unit is a count of tokens, informationalUnit for a class that carries no
	// price, or focus.SearchPricingUnit for web searches. Each form is
	// checked, so Unit is never free text.
	Unit   string
	Tokens decimal.Decimal
	Cost   decimal.Decimal
}

// Ledger is what a rows file says, reduced to the fields the comment shows.
type Ledger struct {
	Rows           int
	Figures        []Figure
	FiguresOmitted int
	Agents         []Data
	Models         []Data
	ModelsOmitted  int
	Catalogs       []Data
	// FallbackModels are the models of the rows priced at the fallback tier,
	// FallbackPrices the price ids that priced them and FallbackCatalogs the
	// catalogs those rows name.
	FallbackModels        []Data
	FallbackModelsOmitted int
	FallbackPrices        []Data
	FallbackPricesOmitted int
	FallbackCatalogs      []Data
	// NotNamed, StoodIn and Ended split the fallback rows by why the fallback
	// tier priced them: the sheet never named the model, tier and class, or it
	// named an earlier version whose price stood in, or its own price for them
	// had ended.
	NotNamed FallbackRows
	StoodIn  FallbackRows
	Ended    FallbackRows
	// Infrastructure is what the rows that are not an agent's say. Rows and
	// every field above count an agent's rows alone.
	Infrastructure Infrastructure
	// Recording says the rows are the demo's recorded run, each marked
	// costroid/origin recording: a run's rows, and no spend of the person who
	// holds the file. A report in a job refuses such a file, and its ledger
	// then says so and holds nothing else.
	Recording bool
	// requests holds each currency and basis's requests, for the overshoot.
	requests map[spendKey]*requestLog
	// ran are the agent, the provider and the basis the agent rows name, up
	// to two.
	ran []agentProvider
	// Cache is how well the prompt cache worked, per agent, model, currency
	// and basis: every figure, in no order. The comment and the result object
	// sort and cap them (cacheInOrder).
	Cache []CacheFigure
	// cacheLimit is how many of them a report has room for, 0 for the usual
	// maxCacheFigures.
	cacheLimit int
}

// FallbackRows names some of the rows the fallback tier priced: their models,
// each with the day the sheet's own price ended when it did, and the price ids
// that priced them.
type FallbackRows struct {
	Models        []FallbackModel
	ModelsOmitted int
	Prices        []Data
	PricesOmitted int
}

// FallbackModel is a model the fallback tier priced, and the day the sheet's
// own price for it ended, empty when the sheet never named it. StandIn is the
// earlier version whose price stood in for it, empty when none did. Suggested is
// the model a cloud's shape of a name the sheet never named reads as, as
// provider/model, empty when it reads as none.
type FallbackModel struct {
	Name      Data
	EndedOn   string
	StandIn   Data
	Suggested Data
}

// agentProvider is the agent a row's tag names, the provider its price id
// names and the cost basis it states. The agent or the provider is empty when
// the row names none: a row without an agent tag, or one priced at a
// fallback, which no provider's price is.
type agentProvider struct {
	agent, provider, basis string
}

// maxRan is how many agents and providers, with their bases, a ledger keeps:
// enough to know whether its rows name one.
const maxRan = 2

// RowError names the first line of a rows file that is not a valid row.
type RowError struct {
	Line int
	Err  error
}

func (e *RowError) Error() string {
	return fmt.Sprintf("comment: rows line %d: %v", e.Line, e.Err)
}

func (e *RowError) Unwrap() error {
	return e.Err
}

type row struct {
	BillingCurrency   string     `json:"BillingCurrency"`
	ChargePeriodStart string     `json:"ChargePeriodStart"`
	ChargePeriodEnd   string     `json:"ChargePeriodEnd"`
	ListCost          string     `json:"ListCost"`
	ListUnitPrice     string     `json:"ListUnitPrice"`
	PricingQuantity   string     `json:"PricingQuantity"`
	PricingUnit       string     `json:"PricingUnit"`
	ConsumedQuantity  string     `json:"ConsumedQuantity"`
	SkuMeter          string     `json:"SkuMeter"`
	SkuPriceID        string     `json:"SkuPriceId"`
	ChargeDescription string     `json:"ChargeDescription"`
	ServiceName       string     `json:"ServiceName"`
	Tags              focus.Tags `json:"Tags"`
	CatalogVersion    *string    `json:"x_CostroidCatalogVersion"`
}

// proxyCap is the cap a gh-aw row's description states its proxy held the run
// to, empty for any other row. The note is matched, and only its digits are
// kept.
func (r row) proxyCap() string {
	if agent, err := r.Tags.Text(focus.TagAgent); err != nil || agent != ghaw.Name {
		return ""
	}
	limit, _ := ghaw.ProxyCap(r.ChargeDescription)
	return limit
}

// fallback reports whether the writer noted the fallback tier. The note is
// matched, never shown.
func (r row) fallback() bool {
	_, noted := focus.FallbackNoted(r.ChargeDescription)
	return noted
}

// subscription reports whether the writer noted a run that proved a
// subscription login. The note must be one whole note of the description.
func (r row) subscription() bool {
	return slices.Contains(strings.Split(r.ChargeDescription, "; "), focus.NoteSubscription)
}

func (r row) catalog() Data {
	if r.CatalogVersion == nil {
		return ""
	}
	return Clean(*r.CatalogVersion)
}

type figureKey struct {
	currency, basis, attribution, enforcement string
}

type traceKey struct {
	catalog, priceID Data
	class            focus.TokenClass
	price, unit      string
}

type figureTally struct {
	figure   Figure
	traces   map[traceKey]*Trace
	catalogs map[Data]struct{}
	// proxyCaps are the gh-aw caps the rows state, an empty one for a row
	// that states none.
	proxyCaps map[string]struct{}
	// subscriptionRows counts the rows that note a subscription login.
	subscriptionRows int
}

// spendKey is what a budget is compared within: one currency, one basis.
type spendKey struct {
	currency, basis string
}

// requestSpend is one request's cost and its billed tokens. A class that
// repeats another's tokens is left out of the count.
type requestSpend struct {
	end    string
	cost   decimal.Decimal
	tokens decimal.Decimal
}

// requestKey is what the rows of one request share. A row writer emits each
// class of a request once, so a class seen again opens the next request.
type requestKey struct {
	start, end, session, model string
}

// requestLog keeps one currency and basis's requests in the order the rows
// name them.
type requestLog struct {
	requests []requestSpend
	current  requestKey
	classes  map[focus.TokenClass]bool
	// overflow says the log passed maxRequests and was dropped.
	overflow bool
}

type tally struct {
	rows                     int
	figures                  map[figureKey]*figureTally
	requests                 map[spendKey]*requestLog
	agents                   map[Data]struct{}
	models                   map[Data]struct{}
	catalogs                 map[Data]struct{}
	fallbackModels           map[Data]struct{}
	fallbackPrices           map[Data]struct{}
	fallbackCatalogs         map[Data]struct{}
	notNamed, stoodIn, ended fallbackTally
	infrastructure           infrastructureTally
	ran                      []agentProvider
	cache                    map[cacheKey]*cacheTally
	// recording follows whether the file is the demo's recorded run, and
	// fromJob says a job wrote the file, where a recorded row refuses it.
	recording policy.Recording
	fromJob   bool
}

// ReadRows reads FOCUS rows as JSON lines. One bad row refuses the file: a
// partial total would read as a smaller cost. A line at fault comes back as a
// RowError. policy.Classify says what each row is: an estimate's row is read
// into Ledger.Infrastructure and into no agent's figure, and a row from a
// developer's machine refuses the file with policy.ErrOriginRow. A file of
// the demo's recorded run is read as a run's rows, and Ledger.Recording says
// so. A recorded row beside any other refuses the file with
// policy.ErrMixedRecording.
func ReadRows(source io.Reader) (Ledger, error) {
	return readRows(source, false)
}

// ReadJobRows is ReadRows for a rows file a job wrote, which a report posts
// on a pull request. A row of the demo's recorded run refuses the file there
// with policy.ErrRecordedRow, as a row from a developer's machine does: a job
// that tagged its own run's rows so would have them read as no spend of its
// pull request.
func ReadJobRows(source io.Reader) (Ledger, error) {
	return readRows(source, true)
}

func readRows(source io.Reader, fromJob bool) (Ledger, error) {
	total := tally{
		fromJob:          fromJob,
		figures:          map[figureKey]*figureTally{},
		requests:         map[spendKey]*requestLog{},
		agents:           map[Data]struct{}{},
		models:           map[Data]struct{}{},
		catalogs:         map[Data]struct{}{},
		fallbackModels:   map[Data]struct{}{},
		fallbackPrices:   map[Data]struct{}{},
		fallbackCatalogs: map[Data]struct{}{},
		notNamed:         newFallbackTally(),
		stoodIn:          newFallbackTally(),
		ended:            newFallbackTally(),
		infrastructure:   infrastructureTally{figures: map[infrastructureKey]*InfrastructureFigure{}, projectSums: projectSums{sums: map[projectKey]*projectSum{}}},
		cache:            map[cacheKey]*cacheTally{},
	}
	err := focus.EachLine(source, total.add)
	var fault *focus.LineError
	if errors.As(err, &fault) {
		return Ledger{}, &RowError{Line: fault.Line, Err: fault.Err}
	}
	if err != nil {
		return Ledger{}, fmt.Errorf("comment: read rows: %w", err)
	}
	return total.ledger(), nil
}

func (t *tally) add(line []byte) error {
	var parsed row
	if err := json.Unmarshal(line, &parsed); err != nil {
		return err
	}
	if !currencyPattern.MatchString(parsed.BillingCurrency) {
		return fmt.Errorf("BillingCurrency %q is not an ISO code", string(Clean(parsed.BillingCurrency)))
	}
	kind := policy.Classify(parsed.Tags)
	switch {
	case kind == policy.ReceiptRow:
		return policy.ErrOriginRow
	case kind == policy.RecordedRow && t.fromJob:
		return policy.ErrRecordedRow
	}
	if err := t.recording.Hold(kind); err != nil {
		return err
	}
	if kind == policy.EstimateRow {
		return t.infrastructure.add(parsed)
	}
	priced, err := parsed.arithmetic()
	if err != nil {
		return err
	}
	key, err := parsed.key()
	if err != nil {
		return err
	}
	entry, found := t.figures[key]
	if !found {
		entry = &figureTally{
			figure: Figure{
				Currency: key.currency, Basis: key.basis, Attribution: key.attribution, Enforcement: key.enforcement,
				Tokens: map[focus.TokenClass]decimal.Decimal{},
			},
			traces:    map[traceKey]*Trace{},
			catalogs:  map[Data]struct{}{},
			proxyCaps: map[string]struct{}{},
		}
		t.figures[key] = entry
	}
	entry.figure.Cost = entry.figure.Cost.Add(priced.Cost)
	entry.figure.Rows++
	entry.add(priced)
	if err := t.addCache(parsed, priced, key); err != nil {
		return err
	}
	entry.proxyCaps[parsed.proxyCap()] = struct{}{}
	if searches, noted := focus.WebSearchesNoted(parsed.ChargeDescription); noted {
		left := Searches{Count: decimal.FromInt(searches.Count), Cost: searches.Cost()}
		if searches.Each == nil {
			left.Unpriced = left.Count
		}
		entry.figure.SearchesLeft.add(left)
	}
	if parsed.subscription() {
		entry.subscriptionRows++
	}
	t.logRequest(spendKey{key.currency, key.basis}, parsed, priced)
	if parsed.fallback() {
		entry.figure.FallbackRows++
		t.noteFallback(parsed)
	}
	t.rows++
	t.note(parsed)
	if pair := parsed.agentProvider(); len(t.ran) < maxRan && !slices.Contains(t.ran, pair) {
		t.ran = append(t.ran, pair)
	}
	return nil
}

// fallbackPriceID is the second part of a price id a sheet's fallback row
// states, as in anthropic:fallback:output.
const fallbackPriceID = "fallback"

// agentProvider names the row's agent, the provider of its price, the first
// part of its price id, and its basis. A row priced at a fallback names no
// provider, whatever its price id begins with.
func (r row) agentProvider() agentProvider {
	agent, _ := r.Tags.Text(focus.TagAgent)
	basis, _ := r.Tags.Text(focus.TagCostBasis)
	parts := strings.Split(r.SkuPriceID, ":")
	if r.fallback() || len(parts) < 2 || parts[1] == fallbackPriceID {
		return agentProvider{agent: agent, basis: basis}
	}
	return agentProvider{agent: agent, provider: parts[0], basis: basis}
}

func (f *figureTally) add(priced Trace) {
	key := traceKey{priced.Catalog, priced.PriceID, priced.Class, priced.UnitPrice.String(), priced.Unit}
	line, found := f.traces[key]
	if !found {
		line = &Trace{Catalog: priced.Catalog, Class: priced.Class, PriceID: priced.PriceID, UnitPrice: priced.UnitPrice, Unit: priced.Unit}
		f.traces[key] = line
	}
	line.Tokens = line.Tokens.Add(priced.Tokens)
	line.Cost = line.Cost.Add(priced.Cost)
	if priced.Class == focus.WebSearch {
		f.figure.Searched.add(Searches{Count: priced.Tokens, Cost: priced.Cost})
	} else {
		f.figure.Tokens[priced.Class] = f.figure.Tokens[priced.Class].Add(priced.Tokens)
	}
	if priced.Catalog != "" {
		f.catalogs[priced.Catalog] = struct{}{}
	}
}

// logRequest adds a row to its request, and opens the next request when the
// row belongs to another one.
func (t *tally) logRequest(key spendKey, parsed row, priced Trace) {
	log, found := t.requests[key]
	if !found {
		log = &requestLog{}
		t.requests[key] = log
	}
	if log.overflow {
		return
	}
	session, _ := parsed.Tags.Text(focus.TagSessionID)
	model, _ := parsed.Tags.Text(focus.TagModel)
	request := requestKey{parsed.ChargePeriodStart, parsed.ChargePeriodEnd, session, model}
	if len(log.requests) == 0 || request != log.current || log.classes[priced.Class] {
		if len(log.requests) == maxRequests {
			log.requests, log.overflow = nil, true
			return
		}
		log.requests = append(log.requests, requestSpend{end: parsed.ChargePeriodEnd})
		log.current, log.classes = request, map[focus.TokenClass]bool{}
	}
	log.classes[priced.Class] = true
	last := &log.requests[len(log.requests)-1]
	last.cost = last.cost.Add(priced.Cost)
	if !priced.Class.Informational() && priced.Class != focus.WebSearch {
		last.tokens = last.tokens.Add(priced.Tokens)
	}
}

// overshootTokens counts the billed tokens of the request that took one
// currency and basis's spend past the cap, and of every request that ended
// after it. Requests are taken in the order they ended. The answer is false
// when the rows hold too many requests to keep.
func (l Ledger) overshootTokens(currency, basis string, cap decimal.Decimal) (decimal.Decimal, bool) {
	log, found := l.requests[spendKey{currency, basis}]
	if !found || log.overflow {
		return decimal.Decimal{}, false
	}
	requests := slices.Clone(log.requests)
	slices.SortStableFunc(requests, func(a, b requestSpend) int { return cmp.Compare(a.end, b.end) })
	var spent, tokens decimal.Decimal
	over := false
	for _, request := range requests {
		spent = spent.Add(request.cost)
		over = over || spent.Cmp(cap) > 0
		if over {
			tokens = tokens.Add(request.tokens)
		}
	}
	return tokens, true
}

// arithmetic reads the columns a trace shows. A row whose own arithmetic does
// not hold is refused, because its trace would not recompute to its cost.
func (r row) arithmetic() (Trace, error) {
	cost, err := parseAmount("ListCost", r.ListCost)
	if err != nil {
		return Trace{}, err
	}
	price, err := parseAmount("ListUnitPrice", r.ListUnitPrice)
	if err != nil {
		return Trace{}, err
	}
	quantity, err := parseAmount("PricingQuantity", r.PricingQuantity)
	if err != nil {
		return Trace{}, err
	}
	tokens, err := parseAmount("ConsumedQuantity", r.ConsumedQuantity)
	if err != nil {
		return Trace{}, err
	}
	class := focus.TokenClass(r.SkuMeter)
	if !slices.Contains(rowClasses, class) {
		return Trace{}, fmt.Errorf("SkuMeter %q is not a class of an agent's row", string(Clean(r.SkuMeter)))
	}
	size, err := unitSize(class, r.PricingUnit)
	if err != nil {
		return Trace{}, err
	}
	if tokens.Cmp(quantity.Mul(size)) != 0 {
		return Trace{}, fmt.Errorf("ConsumedQuantity %s is not PricingQuantity %s times %s", tokens, quantity, size)
	}
	if cost.Cmp(price.Mul(quantity)) != 0 {
		return Trace{}, fmt.Errorf("ListCost %s is not ListUnitPrice %s times PricingQuantity %s", cost, price, quantity)
	}
	if class == focus.WebSearch && (tokens.Sign() == 0 || tokens.Scale() > 0) {
		return Trace{}, fmt.Errorf("ConsumedQuantity %s of the class %s is not a whole number of searches", tokens, class)
	}
	if class.Informational() && cost.Sign() != 0 {
		return Trace{}, fmt.Errorf("the informational class %s carries ListCost %s", class, cost)
	}
	return Trace{Catalog: r.catalog(), Class: class, PriceID: Clean(r.SkuPriceID), UnitPrice: price, Unit: r.PricingUnit, Tokens: tokens, Cost: cost}, nil
}

// unitSize is the number of tokens, or of web searches, one PricingUnit holds.
func unitSize(class focus.TokenClass, unit string) (decimal.Decimal, error) {
	if class.Informational() {
		if unit != informationalUnit {
			return decimal.Decimal{}, fmt.Errorf("PricingUnit of the informational class %s is not %q", class, informationalUnit)
		}
		return decimal.FromInt(1), nil
	}
	if class == focus.WebSearch {
		if unit != focus.SearchPricingUnit {
			return decimal.Decimal{}, fmt.Errorf("PricingUnit of the class %s is not %q", class, focus.SearchPricingUnit)
		}
		return decimal.FromInt(searchesPerUnit), nil
	}
	match := pricingUnitPattern.FindStringSubmatch(unit)
	if match == nil {
		return decimal.Decimal{}, fmt.Errorf("PricingUnit %q is not a count of tokens", string(Clean(unit)))
	}
	return decimal.Parse(match[1])
}

func parseAmount(column, text string) (decimal.Decimal, error) {
	if len(text) > maxAmountLength {
		return decimal.Decimal{}, fmt.Errorf("%s is past %d characters", column, maxAmountLength)
	}
	amount, err := decimal.Parse(text)
	if err != nil {
		return decimal.Decimal{}, fmt.Errorf("%s: %w", column, err)
	}
	if amount.Scale() > focus.MaxScale {
		return decimal.Decimal{}, fmt.Errorf("%s has more than %d fractional digits", column, focus.MaxScale)
	}
	return amount, nil
}

// artifactAttribution is the only grade a comment states.
const artifactAttribution = "unattributed"

func (r row) key() (figureKey, error) {
	basis, err := r.closedTag(focus.TagCostBasis, costBases)
	if err != nil {
		return figureKey{}, err
	}
	if _, err := r.closedTag(focus.TagAttributionGrade, grades); err != nil {
		return figureKey{}, err
	}
	enforcement, err := r.closedTag(focus.TagEnforcementGrade, enforcementOrder)
	if err != nil {
		return figureKey{}, err
	}
	// The agent's job can write this file, and only the service can prove a
	// grade, so a grade read here is never shown as one.
	return figureKey{r.BillingCurrency, basis, artifactAttribution, enforcement}, nil
}

func (r row) closedTag(key string, vocabulary []string) (string, error) {
	value, err := r.Tags.Text(key)
	if err != nil {
		return "", err
	}
	if !slices.Contains(vocabulary, value) {
		return "", fmt.Errorf("tag %s reads %q, outside its closed vocabulary", key, string(Clean(value)))
	}
	return value, nil
}

func (t *tally) note(parsed row) {
	if agent, err := parsed.Tags.Text(focus.TagAgent); err == nil {
		t.agents[Clean(agent)] = struct{}{}
	}
	if model, err := parsed.Tags.Text(focus.TagModel); err == nil {
		t.models[Clean(model)] = struct{}{}
	}
	if parsed.CatalogVersion != nil {
		t.catalogs[Clean(*parsed.CatalogVersion)] = struct{}{}
	}
}

// noteFallback keeps what the fallback sentences name. A row without a model
// tag still counts, as a model not shown.
func (t *tally) noteFallback(parsed row) {
	model, err := parsed.Tags.Text(focus.TagModel)
	if err != nil {
		model = string(notShown)
	}
	name, price := Clean(model), Clean(parsed.SkuPriceID)
	t.fallbackModels[name] = struct{}{}
	t.fallbackPrices[price] = struct{}{}
	if catalog := parsed.catalog(); catalog != "" {
		t.fallbackCatalogs[catalog] = struct{}{}
	}
	why := &t.notNamed
	noted, _ := focus.FallbackNoted(parsed.ChargeDescription)
	fallback := FallbackModel{Name: name, EndedOn: noted.EndedOn}
	switch {
	case noted.EndedOn != "":
		why = &t.ended
	case noted.StandIn != "":
		why, fallback.StandIn = &t.stoodIn, Clean(noted.StandIn)
	}
	why.models[fallback] = struct{}{}
	why.prices[price] = struct{}{}
	sheet, _, _ := strings.Cut(parsed.SkuPriceID, ":")
	if why.sheets[name] == nil {
		why.sheets[name] = map[string]struct{}{}
	}
	why.sheets[name][sheet] = struct{}{}
}

// fallbackTally gathers one reason's fallback models and price ids, and the
// sheets each model's rows were priced on.
type fallbackTally struct {
	models map[FallbackModel]struct{}
	prices map[Data]struct{}
	sheets map[Data]map[string]struct{}
}

func newFallbackTally() fallbackTally {
	return fallbackTally{models: map[FallbackModel]struct{}{}, prices: map[Data]struct{}{}, sheets: map[Data]map[string]struct{}{}}
}

// rows orders the models by the day their price ended, then by name, and
// caps both lists as every list of names is capped. Each model shown is given
// the model a cloud's shape of its name reads as on the sheet its rows were
// priced on.
func (f fallbackTally) rows() FallbackRows {
	models, modelsOmitted := cappedBy(f.models, func(a, b FallbackModel) int {
		return cmp.Or(cmp.Compare(a.EndedOn, b.EndedOn), cmp.Compare(a.Name, b.Name), cmp.Compare(a.StandIn, b.StandIn))
	})
	for index := range models {
		models[index].Suggested = suggested(models[index].Name, f.sheets[models[index].Name])
	}
	prices, pricesOmitted := capped(f.prices)
	return FallbackRows{Models: models, ModelsOmitted: modelsOmitted, Prices: prices, PricesOmitted: pricesOmitted}
}

func (t *tally) ledger() Ledger {
	figures := make([]Figure, 0, len(t.figures))
	for _, entry := range t.figures {
		figures = append(figures, entry.withTrace())
	}
	slices.SortFunc(figures, func(a, b Figure) int {
		return cmp.Or(
			cmp.Compare(a.Currency, b.Currency),
			cmp.Compare(a.Basis, b.Basis),
			cmp.Compare(a.Attribution, b.Attribution),
			cmp.Compare(slices.Index(enforcementOrder, a.Enforcement), slices.Index(enforcementOrder, b.Enforcement)),
		)
	})
	shownFigures := min(len(figures), maxFigures)
	figures = figures[:shownFigures]
	capTraces(figures)
	models, modelsOmitted := capped(t.models)
	agents, _ := capped(t.agents)
	catalogs, _ := capped(t.catalogs)
	fallbackModels, fallbackModelsOmitted := capped(t.fallbackModels)
	fallbackPrices, fallbackPricesOmitted := capped(t.fallbackPrices)
	fallbackCatalogs, _ := capped(t.fallbackCatalogs)
	return Ledger{
		Cache:                 t.cacheFigures(),
		Recording:             t.recording.Whole(),
		Rows:                  t.rows,
		Figures:               figures,
		FiguresOmitted:        len(t.figures) - shownFigures,
		Agents:                agents,
		Models:                models,
		ModelsOmitted:         modelsOmitted,
		Catalogs:              catalogs,
		FallbackModels:        fallbackModels,
		FallbackModelsOmitted: fallbackModelsOmitted,
		FallbackPrices:        fallbackPrices,
		FallbackPricesOmitted: fallbackPricesOmitted,
		FallbackCatalogs:      fallbackCatalogs,
		NotNamed:              t.notNamed.rows(),
		StoodIn:               t.stoodIn.rows(),
		Ended:                 t.ended.rows(),
		Infrastructure:        t.infrastructure.infrastructure(),
		requests:              t.requests,
		ran:                   t.ran,
	}
}

// withTrace orders the trace by catalog, then class in the contract's order,
// then price id and price.
func (f *figureTally) withTrace() Figure {
	figure := f.figure
	figure.Catalogs, _ = capped(f.catalogs)
	figure.Subscription = f.subscriptionRows == figure.Rows
	if len(f.proxyCaps) == 1 {
		for limit := range f.proxyCaps {
			figure.ProxyCap = limit
		}
	}
	figure.Trace = make([]Trace, 0, len(f.traces))
	for _, line := range f.traces {
		figure.Trace = append(figure.Trace, *line)
	}
	slices.SortFunc(figure.Trace, func(a, b Trace) int {
		return cmp.Or(
			cmp.Compare(a.Catalog, b.Catalog),
			cmp.Compare(slices.Index(rowClasses, a.Class), slices.Index(rowClasses, b.Class)),
			cmp.Compare(a.PriceID, b.PriceID),
			a.UnitPrice.Cmp(b.UnitPrice),
		)
	})
	return figure
}

// capTraces keeps each figure's first lines, inside the per-figure and the
// shared cap, and counts the lines it leaves out.
func capTraces(figures []Figure) {
	left := maxTraceTotal
	for index := range figures {
		figure := &figures[index]
		shown := min(len(figure.Trace), maxTraceLines, left)
		figure.TraceOmitted = len(figure.Trace) - shown
		figure.Trace = figure.Trace[:shown]
		left -= shown
	}
}

func capped(names map[Data]struct{}) ([]Data, int) {
	return cappedBy(names, cmp.Compare[Data])
}

// cappedBy is capped for names that compare does the ordering of.
func cappedBy[T comparable](names map[T]struct{}, compare func(a, b T) int) ([]T, int) {
	sorted := slices.SortedFunc(maps.Keys(names), compare)
	shown := min(len(sorted), maxNames)
	return sorted[:shown], len(sorted) - shown
}
