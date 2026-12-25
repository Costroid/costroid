package policy

import (
	"bytes"
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

// MappedName is a model name a run's rows report and the statement prices as
// another model on the same provider's sheet. ServiceProvider is that sheet's
// provider as the catalog names it.
type MappedName struct {
	Name            string
	Target          catalog.Target
	ServiceProvider string
}

// Repriced is a model name whose rows the run priced as RowSaid, a model the
// statement does not price the name as. Stated is the model the statement
// prices it as, nil when it states nothing of the name, which is then priced
// as itself.
type Repriced struct {
	Name    string
	RowSaid string
	Stated  *catalog.Target
}

// Held is what holding a run's rows to a statement found: the names the
// statement maps, the names whose rows were priced again, and how many rows
// priced as another model than the statement gives their name could not be
// priced again, and stand as the run priced them.
type Held struct {
	Mapped   []MappedName
	Repriced []Repriced
	Unpriced int
}

// skuPattern is a row's SkuId: provider/model/class.
var skuPattern = regexp.MustCompile(`^([a-z0-9-]+)/(.+)/([a-z0-9_]+)$`)

// contextPattern is the context part of a price id: all, to-<tokens>,
// over-<tokens> or over-<tokens>-to-<tokens>.
var contextPattern = regexp.MustCompile(`^(?:all|to-[0-9]{1,12}|over-([0-9]{1,12})(?:-to-[0-9]{1,12})?)$`)

// The notes a row's writer puts in ChargeDescription about its price, which
// a row priced again no longer carries.
var priceNotes = []string{"priced at the catalog fallback tier: ", "priced as ", "input price times ", "list price times "}

// HoldRows holds a run's rows to a statement of what model names mean, as a
// report reads it at the base: each agent row is priced as the model the
// statement gives its costroid/model, or as that name itself when the
// statement gives none or names another sheet than the row's own. A row
// priced as another model is priced again, at the catalog load gives, and
// the rows come back with those rows rewritten, in memory, and every other
// line as it was, so a reader's line numbers still hold. A row whose
// context tier its price id does not state takes the highest tier, which
// may read high. load is called only when a row is priced again.
func HoldRows(rows []byte, names catalog.Names, load func() (*catalog.Catalog, error)) ([]byte, Held, error) {
	holder := rowHolder{names: names, load: load, repriced: map[[2]string]bool{}}
	lines := bytes.Split(rows, []byte("\n"))
	for index, line := range lines {
		text, carriage := bytes.CutSuffix(line, []byte("\r"))
		held, err := holder.hold(text)
		if err != nil {
			return nil, Held{}, err
		}
		if held != nil {
			if carriage {
				held = append(held, '\r')
			}
			lines[index] = held
		}
	}
	return bytes.Join(lines, []byte("\n")), holder.found, nil
}

type rowHolder struct {
	names  catalog.Names
	load   func() (*catalog.Catalog, error)
	prices *catalog.Catalog
	found  Held
	// repriced holds each name and model a row priced again named, so a
	// file of many rows is read in one pass.
	repriced map[[2]string]bool
}

// heldRow is what holding reads of one row.
type heldRow struct {
	ChargePeriodStart string     `json:"ChargePeriodStart"`
	ConsumedQuantity  string     `json:"ConsumedQuantity"`
	ChargeDescription string     `json:"ChargeDescription"`
	SkuID             string     `json:"SkuId"`
	SkuPriceID        string     `json:"SkuPriceId"`
	RegionID          *string    `json:"RegionId"`
	ServiceTier       *string    `json:"x_CostroidServiceTier"`
	Tags              focus.Tags `json:"Tags"`
}

// hold gives the row priced again, nil when the row stands as it is: a line
// that is no agent row, a row of an informational class, and a row priced as
// the statement says.
func (h *rowHolder) hold(line []byte) ([]byte, error) {
	var row heldRow
	if len(line) == 0 || json.Unmarshal(line, &row) != nil {
		return nil, nil
	}
	kind := Classify(row.Tags)
	reported, err := row.Tags.Text(focus.TagModel)
	parts := skuPattern.FindStringSubmatch(row.SkuID)
	if (kind != RunRow && kind != RecordedRow) || err != nil || reported == "" || parts == nil ||
		focus.TokenClass(parts[3]).Informational() {
		return nil, nil
	}
	provider, model, class := parts[1], parts[2], focus.TokenClass(parts[3])
	repriced := Repriced{Name: reported, RowSaid: model}
	want := reported
	if target, stated := h.names.PriceAs(reported); stated && target.Provider == provider {
		want, repriced.Stated = target.Model, &target
		if err := h.mapped(reported, target); err != nil {
			return nil, err
		}
	}
	if want == model {
		return nil, nil
	}
	held, err := h.priced(line, row, provider, want, class)
	switch {
	case err != nil:
		return nil, err
	case held == nil:
		h.found.Unpriced++
	case !h.repriced[[2]string{reported, model}]:
		h.repriced[[2]string{reported, model}] = true
		h.found.Repriced = append(h.found.Repriced, repriced)
	}
	return held, nil
}

// mapped notes a name the statement maps, once.
func (h *rowHolder) mapped(name string, target catalog.Target) error {
	if slices.ContainsFunc(h.found.Mapped, func(m MappedName) bool { return m.Name == name }) {
		return nil
	}
	prices, err := h.catalog()
	if err != nil {
		return err
	}
	provider, err := prices.ServiceProviderName(target.Provider)
	if err != nil {
		return err
	}
	h.found.Mapped = append(h.found.Mapped, MappedName{Name: name, Target: target, ServiceProvider: provider})
	return nil
}

func (h *rowHolder) catalog() (*catalog.Catalog, error) {
	if h.prices == nil {
		prices, err := h.load()
		if err != nil {
			return nil, err
		}
		h.prices = prices
	}
	return h.prices, nil
}

// priced writes the row again as the model want prices it, at the row's own
// sheet, tier, region, context tier and start. It gives nil for a row it
// cannot price again: a start that is no instant, a count that is no
// decimal, a sheet the catalog lacks, or no price and no fallback for the
// class. Holding counts such a row, and a reader says how many.
func (h *rowHolder) priced(line []byte, row heldRow, provider, want string, class focus.TokenClass) ([]byte, error) {
	prices, err := h.catalog()
	if err != nil {
		return nil, err
	}
	start, err := time.Parse(focus.InstantLayout, row.ChargePeriodStart)
	if err != nil {
		return nil, nil
	}
	consumed, err := decimal.Parse(row.ConsumedQuantity)
	if err != nil {
		return nil, nil
	}
	tier, context := row.tier(provider)
	region := catalog.RegionGlobal
	if row.RegionID != nil {
		region = *row.RegionID
	}
	var price catalog.Price
	if class == focus.WebSearch {
		// The provider charges for a search by the search, whatever the model.
		fee, stated, err := prices.WebSearch(provider, start)
		if err != nil || !stated {
			return nil, nil
		}
		price.SkuPriceID, price.PricingUnit, price.ListUnitPrice = fee.SkuPriceID, fee.PricingUnit, fee.ListUnitPrice
	} else if price, err = prices.Lookup(catalog.Query{
		Provider: provider, Model: want, Class: class, ServiceTier: tier, Region: region,
		ContextInputTokens: context, At: start,
	}); err != nil {
		return nil, nil
	}
	var columns map[string]json.RawMessage
	if err := json.Unmarshal(line, &columns); err != nil {
		return nil, nil
	}
	reported, _ := row.Tags.Text(focus.TagModel)
	cost := price.ListUnitPrice.Mul(focus.PricingQuantity(class, consumed))
	effective := decimal.Decimal{}
	if basis, _ := row.Tags.Text(focus.TagCostBasis); basis == string(focus.Measured) {
		effective = cost
	}
	set := map[string]any{
		"SkuId":               provider + "/" + want + "/" + string(class),
		"SkuPriceId":          price.SkuPriceID,
		"PricingUnit":         price.PricingUnit,
		"ListUnitPrice":       price.ListUnitPrice,
		"ListCost":            cost,
		"ContractedUnitPrice": price.ListUnitPrice,
		"ContractedCost":      cost,
		"EffectiveCost":       effective,
		"ChargeDescription":   described(row.ChargeDescription, reported, want, class, price, region),
	}
	for column, value := range set {
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		columns[column] = encoded
	}
	return json.Marshal(columns)
}

// tier is the service tier and the context input a row's columns state. The
// tier is the row's own, else its price id's, else the standard tier. The
// context is the lowest tier's when the price id names the row's own model
// and the lowest tier or no tier, one past the boundary it names above, and
// otherwise unknown: the highest tier applies.
func (r heldRow) tier(provider string) (string, int64) {
	tier := catalog.TierStandard
	parts := strings.Split(r.SkuPriceID, ":")
	sku := skuPattern.FindStringSubmatch(r.SkuID)
	named := len(parts) == 6 && sku != nil && parts[0] == provider && parts[1] == sku[2] && catalog.PricesClass(parts[5], focus.TokenClass(sku[3]))
	if named {
		tier = parts[3]
	}
	if r.ServiceTier != nil && *r.ServiceTier != "" {
		tier = *r.ServiceTier
	}
	if !named {
		return tier, math.MaxInt64
	}
	match := contextPattern.FindStringSubmatch(parts[4])
	switch {
	case match == nil:
		return tier, math.MaxInt64
	case match[1] == "":
		return tier, 0
	}
	boundary, err := strconv.ParseInt(match[1], 10, 64)
	if err != nil {
		return tier, math.MaxInt64
	}
	return tier, boundary + 1
}

// described writes a row's description again: its head names the model it
// is priced as, the notes on its old price are dropped, and the notes on its
// new price follow the head.
func described(description, reported, want string, class focus.TokenClass, price catalog.Price, region string) string {
	notes := strings.Split(description, "; ")
	kept := []string{focus.DescriptionHead(want, class)}
	if want != reported {
		kept = append(kept, focus.MappedNote(want))
	}
	if price.Fallback {
		kept = append(kept, price.FallbackNote())
	}
	if price.CacheMultiplier != nil {
		kept = append(kept, price.CacheMultiplier.CacheNote(class))
	}
	if price.ResidencyMultiplier != nil {
		kept = append(kept, focus.ResidencyNote(*price.ResidencyMultiplier, region))
	}
	for _, note := range notes[1:] {
		if !slices.ContainsFunc(priceNotes, func(prefix string) bool { return strings.HasPrefix(note, prefix) }) {
			kept = append(kept, note)
		}
	}
	return strings.Join(kept, "; ")
}
