package focus

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
)

const (
	currency          = "USD"
	unknownAccount    = "unknown"
	tokensUnit        = "Tokens"
	informationalUnit = "Informational Tokens"
	tokensPerMillion  = 6
	searchesUnit      = "Requests"
	// SearchPricingUnit is the unit a web search is priced in.
	SearchPricingUnit   = "1000 Requests"
	searchesPerThousand = 3

	// InstantLayout is the row contract's form of a UTC instant.
	InstantLayout = "2006-01-02T15:04:05Z"

	// RegionGlobal is default routing, which is no distinct region, so a row
	// served there carries a null RegionId.
	RegionGlobal = "global"
)

// Notes more than one writer of rows puts in ChargeDescription.
const (
	NoteInformational = "informational"
	// NoteFallback marks a row the catalog's fallback tier priced because its
	// sheet never named the model, tier and class.
	NoteFallback = fallbackTier + "the sheet does not name this model, tier and class"
	// NoteSubscription marks a row of a run that proved a subscription login.
	NoteSubscription = "subscription: list-equivalent, no provider report to reconcile"
)

// fallbackTier opens each note of a row the fallback tier priced. endedPrice
// follows it when the sheet's own price ended, and standInOpens and
// standInCloses hold the model whose price stood in.
const (
	fallbackTier  = "priced at the catalog fallback tier: "
	endedPrice    = "the sheet's price for this model, tier and class ended on "
	standInOpens  = "the sheet does not name this model, so it is priced as "
	standInCloses = ", the nearest version the sheet prices"
)

// Fallback is why the catalog's fallback tier priced a row. The zero value is
// a model, tier and class the sheet never named, at the sheet's highest price.
type Fallback struct {
	// EndedOn is the day the sheet's own price for the row's model, tier and
	// class ended, as YYYY-MM-DD.
	EndedOn string
	// StandIn is the model whose price stood in for the row's, which the sheet
	// does not name.
	StandIn string
}

// Note is the note of a row the fallback tier priced.
func (f Fallback) Note() string {
	switch {
	case f.StandIn != "":
		return fallbackTier + standInOpens + f.StandIn + standInCloses
	case f.EndedOn != "":
		return fallbackTier + endedPrice + f.EndedOn
	}
	return NoteFallback
}

// FallbackNoted reports whether a row's description notes the fallback tier,
// and why when the note says it. A note that gives a reason must be one whole
// note of the description, and a day it gives a calendar day.
func FallbackNoted(description string) (Fallback, bool) {
	for note := range strings.SplitSeq(description, "; ") {
		reason, noted := strings.CutPrefix(note, fallbackTier)
		if !noted {
			continue
		}
		if day, ended := strings.CutPrefix(reason, endedPrice); ended {
			if _, err := time.Parse(time.DateOnly, day); err == nil {
				return Fallback{EndedOn: day}, true
			}
		}
		rest, opens := strings.CutPrefix(reason, standInOpens)
		if model, closes := strings.CutSuffix(rest, standInCloses); opens && closes && model != "" {
			return Fallback{StandIn: model}, true
		}
	}
	return Fallback{}, strings.Contains(description, NoteFallback)
}

// mappedNote opens and closes the note of a row priced as another model than
// the one its costroid/model reports, by the repository's prices.models.
const (
	mappedOpens  = "priced as "
	mappedCloses = " by prices.models in costroid.yml"
)

// MappedNote is the note of a row priced as model, which its costroid/model
// does not name, by the repository's prices.models. The run writes it, and
// MappedNoted reads it.
func MappedNote(model string) string {
	return mappedOpens + model + mappedCloses
}

// MappedNoted reports the model a row's description says prices.models
// priced it as. The note must be one whole note of the description, and the
// only one of its kind: a description that names two models names none.
func MappedNoted(description string) (string, bool) {
	var models []string
	for note := range strings.SplitSeq(description, "; ") {
		rest, opens := strings.CutPrefix(note, mappedOpens)
		model, closes := strings.CutSuffix(rest, mappedCloses)
		if opens && closes && model != "" {
			models = append(models, model)
		}
	}
	if len(models) != 1 {
		return "", false
	}
	return models[0], true
}

// searchesLeft opens the note of a row whose request ran web searches no row
// prices. searchPriced and searchEach hold the price of one, and
// searchUnpriced stands in their place when the catalog has none.
const (
	searchesLeft   = "web searches left out: "
	searchPriced   = ", at USD "
	searchEach     = " each"
	searchUnpriced = ", with no price in the catalog"
)

// WebSearches are the searches a request ran on its provider's own search
// tool that no row of it prices. The provider bills each beside the tokens. A
// search the catalog prices has a row of its class WebSearch. One row of the
// request notes the searches the catalog has no price for, and so did the rows
// of the release before the class, for every search.
type WebSearches struct {
	Count int64
	// Each is what one costs at list, nil when the catalog states no price.
	Each *decimal.Decimal
}

// Note is the note one row of the request carries.
func (w WebSearches) Note() string {
	head := searchesLeft + strconv.FormatInt(w.Count, 10)
	if w.Each == nil {
		return head + searchUnpriced
	}
	return head + searchPriced + w.Each.String() + searchEach
}

// Cost is what the searches cost at list, zero when they have no price.
func (w WebSearches) Cost() decimal.Decimal {
	if w.Each == nil {
		return decimal.Decimal{}
	}
	return w.Each.Mul(decimal.FromInt(w.Count))
}

// WebSearchesNoted reads the web searches a row's description says its cost
// leaves out. The note must be one whole note of the description, as Note
// writes it, and the only one of its kind.
func WebSearchesNoted(description string) (WebSearches, bool) {
	var found []WebSearches
	for note := range strings.SplitSeq(description, "; ") {
		rest, opens := strings.CutPrefix(note, searchesLeft)
		if !opens {
			continue
		}
		stated, price, _ := strings.Cut(rest, ",")
		count, err := strconv.ParseInt(stated, 10, 64)
		if err != nil || count < 1 {
			continue
		}
		searches := WebSearches{Count: count}
		each, priced := strings.CutPrefix(","+price, searchPriced)
		if each, closes := strings.CutSuffix(each, searchEach); priced && closes {
			amount, err := decimal.Parse(each)
			if err != nil {
				continue
			}
			searches.Each = &amount
		}
		if searches.Note() == note {
			found = append(found, searches)
		}
	}
	if len(found) != 1 {
		return WebSearches{}, false
	}
	return found[0], true
}

// ResidencyNote states a residency multiplier in ChargeDescription.
func ResidencyNote(multiplier decimal.Decimal, region string) string {
	return fmt.Sprintf("list price times %s for data residency in %s", multiplier, region)
}

// Price is what a row needs from a catalog answer.
type Price struct {
	SkuPriceID    string
	PricingUnit   string
	ListUnitPrice decimal.Decimal
}

// Charge holds the facts of one request's one class. Tokens is the quantity
// the row consumed: the class's tokens, or the searches of WebSearch. A nil
// Price means
// an informational class, which never carries a cost. Its SkuPriceId takes the
// shape of the catalog's fallback ids, provider:informational:class.
//
// RequestKey is the key RequestKey makes of the id the row id hashes, and
// empty only where a sender's row stated none.
type Charge struct {
	RowID               string
	RequestKey          string
	Provider            string
	ServiceProviderName string
	Model               string
	Class               TokenClass
	Tokens              int64
	Start, End          time.Time
	Account             string
	Credential          string
	Region              string
	ServiceTier         string
	CatalogVersion      string
	Price               *Price
	Basis               CostBasis
	Tags                map[string]string
	Notes               []string
	OvershootBound      *decimal.Decimal
}

// serviceName is the service a charge is for. A provider's sheet prices its
// API, but for GitHub's, which prices the models Copilot serves.
func serviceName(c Charge) string {
	if c.Provider == "github-copilot" {
		return "GitHub Copilot"
	}
	return c.ServiceProviderName + " API"
}

// NewRow builds the row of one charge. Both the CLI and the ingest service
// write rows through it, so a row reads the same whichever of them priced it.
func NewRow(c Charge) Row {
	start, end := ChargePeriod(c.Start, c.End)
	periodStart, periodEnd := BillingPeriod(start)
	credential := CredentialID(c.Credential, c.Tags[TagSessionID])
	row := Row{
		BillingAccountID:    cmp.Or(c.Account, unknownAccount),
		BillingCurrency:     currency,
		BillingPeriodEnd:    periodEnd.Format(InstantLayout),
		BillingPeriodStart:  periodStart.Format(InstantLayout),
		ChargeCategory:      "Usage",
		ChargeDescription:   description(c),
		ChargeFrequency:     "Usage-Based",
		ChargePeriodEnd:     end.Format(InstantLayout),
		ChargePeriodStart:   start.Format(InstantLayout),
		ConsumedQuantity:    decimal.FromInt(c.Tokens),
		CredentialID:        credential,
		HostProviderName:    &c.ServiceProviderName,
		InvoiceIssuerName:   c.ServiceProviderName,
		PricingCategory:     PricingStandard,
		RequesterDetails:    requesterDetails(credential),
		ServiceCategory:     "AI and Machine Learning",
		ServiceName:         serviceName(c),
		ServiceProviderName: c.ServiceProviderName,
		ServiceSubcategory:  "Generative AI",
		SkuID:               fmt.Sprintf("%s/%s/%s", c.Provider, c.Model, c.Class),
		SkuMeter:            c.Class,
		SkuPriceDetails:     skuPriceDetails(c.Model, c.Class),
		SubAccountID:        optional(c.Credential),
		SubAccountName:      SubAccountName(c.Credential),
		Tags:                c.Tags,
		CatalogVersion:      &c.CatalogVersion,
		OvershootBound:      c.OvershootBound,
		RequestKey:          optional(c.RequestKey),
		RowID:               c.RowID,
		ServiceTier:         optional(c.ServiceTier),
	}
	if c.Region != "" && c.Region != RegionGlobal {
		row.RegionID, row.RegionName = &c.Region, &c.Region
	}
	if c.Price == nil {
		row.ConsumedUnit = informationalUnit
		row.PricingUnit = informationalUnit
		row.PricingQuantity = row.ConsumedQuantity
		row.SkuPriceID = fmt.Sprintf("%s:%s:%s", c.Provider, NoteInformational, c.Class)
		return row
	}
	row.ConsumedUnit = tokensUnit
	if c.Class == WebSearch {
		row.ConsumedUnit = searchesUnit
	}
	quantity := PricingQuantity(c.Class, row.ConsumedQuantity)
	cost := c.Price.ListUnitPrice.Mul(quantity)
	row.PricingUnit = c.Price.PricingUnit
	row.PricingQuantity = quantity
	row.SkuPriceID = c.Price.SkuPriceID
	row.ListUnitPrice = c.Price.ListUnitPrice
	row.ListCost = cost
	row.ContractedUnitPrice = c.Price.ListUnitPrice
	row.ContractedCost = cost
	if c.Basis == Measured {
		row.EffectiveCost = cost
	}
	return row
}

// PricingQuantity is a class's quantity in the unit its price is per: a million
// tokens, or a thousand web searches.
func PricingQuantity(class TokenClass, consumed decimal.Decimal) decimal.Decimal {
	if class == WebSearch {
		return consumed.DivPow10(searchesPerThousand)
	}
	return consumed.DivPow10(tokensPerMillion)
}

// gatewayKeyID is the form of the id of a key Costroid's gateway made for a
// run: the SHA-256 of the key in lower-case hex.
var gatewayKeyID = regexp.MustCompile(`^[0-9a-f]{64}$`)

// gatewayKeyName opens the name of a gateway key.
const gatewayKeyName = "gateway key "

// IsGatewayKeyID reports whether a credential has the form of a gateway key's
// id. No provider's own id has that form.
func IsGatewayKeyID(credential string) bool {
	return gatewayKeyID.MatchString(credential)
}

// SubAccountName is the name of the credential a row's SubAccountId states,
// and nil where the row states none. FOCUS 1.2, 1.4 and 1.5 say SubAccountName
// "MUST NOT be null when SubAccountId is not null". A gateway key's name is
// "gateway key " and its whole id, because the key has no other name and a
// part of the id could name two keys. Any other credential is a name the user
// gave, and is its own name. The name is made from the id alone, so a
// credential has one name on every row, whichever writer and release wrote
// it. A credential that reads like a key gets no name, so its value never
// reaches a second column.
func SubAccountName(credential string) *string {
	switch {
	case credential == "" || ReadsLikeKey(credential):
		return nil
	case IsGatewayKeyID(credential):
		name := gatewayKeyName + credential
		return &name
	}
	return &credential
}

func optional(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

// description joins what the row counts and the notes that say something: an
// empty note would leave the separator at the end of the cell.
func description(c Charge) string {
	parts := []string{DescriptionHead(c.Model, c.Class)}
	for _, note := range c.Notes {
		if note != "" {
			parts = append(parts, note)
		}
	}
	return strings.Join(parts, "; ")
}

// DescriptionHead opens a row's description: what the row counts, by model.
func DescriptionHead(model string, class TokenClass) string {
	if class == WebSearch {
		return model + " web searches"
	}
	return fmt.Sprintf("%s %s tokens", model, class)
}

// ChargePeriod widens a span to whole UTC seconds. The end is exclusive, so a
// span inside one second still ends after it starts.
func ChargePeriod(start, end time.Time) (time.Time, time.Time) {
	first := start.UTC().Truncate(time.Second)
	last := end.UTC().Truncate(time.Second)
	if last.Before(end.UTC()) || !last.After(first) {
		last = last.Add(time.Second)
	}
	return first, last
}

// BillingPeriod is the UTC month holding an instant.
func BillingPeriod(at time.Time) (time.Time, time.Time) {
	first := time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, time.UTC)
	return first, first.AddDate(0, 1, 0)
}

// RowIdentity is the row contract's id: SHA-256 of the provider's request id
// and the token class. Two writers of one request arrive at one id.
func RowIdentity(requestID string, class TokenClass) string {
	sum := sha256.Sum256([]byte(requestID + ":" + string(class)))
	return hex.EncodeToString(sum[:])
}

// RequestKey is the row contract's name for the request a row belongs to: the
// id the request's five-minute cache write takes, whether or not it has one.
// id is the text the row id hashes before the token class, so every row of
// one request, or of one stand-in for a coarser grain, carries one key.
func RequestKey(id string) string {
	return RowIdentity(id, CacheWrite5m)
}
