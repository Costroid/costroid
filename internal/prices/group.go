package prices

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// AttributesFile is the attribute table of one provider's service in one
// region, beside that group's class shards. AttributesClass is its class in
// the manifest.
const (
	AttributesFile  = AttributesClass + ".parquet"
	AttributesClass = "attributes"
)

// Group holds the prices of one provider's service in one region until Close
// writes them: one attribute table and one shard for each class. Close sorts
// the rows, so the shards do not depend on the order the provider listed its
// prices in, and a lookup reads only the row groups that hold the attributes
// it asks for.
//
// A group holds each row in a packed form: every text is kept once and a row
// is a list of numbers, which is what lets EC2's largest regions, and the
// savings plans that discount them, be held and sorted in a bounded amount of
// memory.
type Group struct {
	builder *Builder
	entry   Shard
	classes []string

	mu sync.Mutex
	// texts holds each text once; a packed row names texts by place. Place 0
	// is the null.
	texts []string
	place map[string]uint32
	rows  map[string][]packed
	// sources is the price list file of each class's rows.
	sources map[string]string
	// bySku is each SkuId's attributes, kept from the first row that
	// states it, for Attributes.
	bySku map[uint32]uint32
}

// packed is a row with each text replaced by its place in the group's texts.
// SkuPriceId is the one text that rarely repeats, so it stays a string.
type packed struct {
	text [packedTexts]uint32
	id   string
}

// The texts of a row, in the order packed holds them. A required column
// never holds place 0.
var (
	required = [...]func(*Row) *string{
		func(r *Row) *string { return &r.ChargeCategory },
		func(r *Row) *string { return &r.PricingCurrency },
		func(r *Row) *string { return &r.PricingCurrencyCategory },
		func(r *Row) *string { return &r.PricingServiceName },
		func(r *Row) *string { return &r.PricingUnit },
		func(r *Row) *string { return &r.QuantityTierMinimum },
		func(r *Row) *string { return &r.ServiceProviderName },
		func(r *Row) *string { return &r.SkuId },
		func(r *Row) *string { return &r.SkuPriceCreated },
		func(r *Row) *string { return &r.SkuPriceDescription },
		func(r *Row) *string { return &r.SkuPriceEligibility },
		func(r *Row) *string { return &r.SkuPriceLastUpdated },
		func(r *Row) *string { return &r.UnitPrice },
		func(r *Row) *string { return &r.UnitPriceType },
		func(r *Row) *string { return &r.ChargeClass },
		func(r *Row) *string { return &r.ProviderUnit },
		func(r *Row) *string { return &r.PriceBasis },
		func(r *Row) *string { return &r.SkuAttributes },
		func(r *Row) *string { return &r.TermAttributes },
		func(r *Row) *string { return &r.SourceUrl },
		func(r *Row) *string { return &r.SourceVersion },
	}
	nullable = [...]func(*Row) **string{
		func(r *Row) **string { return &r.CommitmentDiscountCategory },
		func(r *Row) **string { return &r.ContractId },
		func(r *Row) **string { return &r.PricingRegionId },
		func(r *Row) **string { return &r.PurchaseDurationType },
		func(r *Row) **string { return &r.PurchasePaymentModel },
		func(r *Row) **string { return &r.QuantityTierMaximum },
		func(r *Row) **string { return &r.SkuPriceEffectiveEnd },
		func(r *Row) **string { return &r.SkuPriceEffectiveStart },
		func(r *Row) **string { return &r.UnitRefusal },
	}
)

const (
	packedTexts = len(required) + len(nullable) + 1
	// The places of the texts the sort and the join read.
	skuIDText      = 7
	attributesText = 17
	termsText      = 18
	primaryText    = packedTexts - 1
)

// Group starts the group of one provider's service in one region. source is
// the price list file the group's attribute table is read from; classes are
// the classes the build was asked for, and a row of another class is left
// out.
func (b *Builder) Group(provider, service, region, source string, classes []string) *Group {
	return &Group{
		builder: b,
		entry:   Shard{Provider: provider, Service: service, Region: region, Source: source},
		classes: classes,
		texts:   []string{""},
		place:   map[string]uint32{},
		rows:    map[string][]packed{},
		sources: map[string]string{},
	}
}

// keep gives a text's place, adding it the first time. It keeps a copy: a
// text read from a CSV record is part of the record's whole line, which
// would stay in memory with it.
func (g *Group) keep(text string) uint32 {
	if at, ok := g.place[text]; ok {
		return at
	}
	text = strings.Clone(text)
	at := uint32(len(g.texts))
	g.texts = append(g.texts, text)
	g.place[text] = at
	return at
}

// Add checks a row and holds it for Close. A row of a class the build was
// not asked for is left out.
func (g *Group) Add(row Row) error {
	if !slices.Contains(g.classes, row.ChargeClass) {
		return nil
	}
	if err := row.Check(); err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if source, ok := g.sources[row.ChargeClass]; ok && source != row.SourceUrl {
		return fmt.Errorf("price %s comes from %s, and the %s prices of %s in %s from %s", row.SkuPriceId, row.SourceUrl, row.ChargeClass, g.entry.Service, g.entry.Region, source)
	}
	g.sources[row.ChargeClass] = row.SourceUrl
	var p packed
	p.id = strings.Clone(row.SkuPriceId)
	for i, field := range required {
		p.text[i] = g.keep(*field(&row))
	}
	for i, field := range nullable {
		if value := *field(&row); value != nil {
			p.text[len(required)+i] = g.keep(*value)
		}
	}
	if row.IsPrimaryMeterRegion != nil {
		p.text[primaryText] = g.keep(strconv.FormatBool(*row.IsPrimaryMeterRegion))
	}
	g.rows[row.ChargeClass] = append(g.rows[row.ChargeClass], p)
	return nil
}

// Attributes gives the attributes of the first row added that states skuID,
// for a price that names the SKU it discounts.
func (g *Group) Attributes(skuID string) (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.bySku == nil {
		g.bySku = map[uint32]uint32{}
		for _, class := range slices.Sorted(maps.Keys(g.rows)) {
			for _, p := range g.rows[class] {
				if _, ok := g.bySku[p.text[skuIDText]]; !ok {
					g.bySku[p.text[skuIDText]] = p.text[attributesText]
				}
			}
		}
	}
	at, ok := g.place[skuID]
	if !ok {
		return "", false
	}
	attributes, ok := g.bySku[at]
	if !ok {
		return "", false
	}
	return g.texts[attributes], true
}

func (g *Group) unpack(p *packed, set int64) Row {
	var row Row
	for i, field := range required {
		*field(&row) = g.texts[p.text[i]]
	}
	for i, field := range nullable {
		if at := p.text[len(required)+i]; at != 0 {
			value := g.texts[at]
			*field(&row) = &value
		}
	}
	if at := p.text[primaryText]; at != 0 {
		primary := g.texts[at] == "true"
		row.IsPrimaryMeterRegion = &primary
	}
	row.SkuPriceId = p.id
	row.SkuAttributes, row.AttrSetId = "", set
	return row
}

// Close writes the group's attribute table and its class shards, sorted, and
// lets go of the rows. A group with no rows writes nothing.
func (g *Group) Close() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	defer func() { g.texts, g.place, g.rows, g.bySku = nil, nil, nil, nil }()
	// The attribute sets the rows state, sorted by their text: a set's id is
	// its place in that order.
	used := map[uint32]bool{}
	for _, rows := range g.rows {
		for _, p := range rows {
			used[p.text[attributesText]] = true
		}
	}
	if len(used) == 0 {
		return nil
	}
	sets := make([]uint32, 0, len(used))
	for at := range used {
		sets = append(sets, at)
	}
	slices.SortFunc(sets, func(a, b uint32) int { return strings.Compare(g.texts[a], g.texts[b]) })
	setOf := make(map[uint32]int64, len(sets))
	table := g.entry
	table.Class = AttributesClass
	if _, err := writeFile(g.builder, table, func(w *writer[AttributeSet]) error {
		for id, at := range sets {
			setOf[at] = int64(id)
			if err := w.add(AttributeSet{AttrSetId: int64(id), SkuAttributes: g.texts[at]}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	for _, class := range slices.Sorted(maps.Keys(g.rows)) {
		rows := g.rows[class]
		slices.SortFunc(rows, func(a, b packed) int {
			return cmp.Or(
				cmp.Compare(setOf[a.text[attributesText]], setOf[b.text[attributesText]]),
				strings.Compare(g.texts[a.text[termsText]], g.texts[b.text[termsText]]),
				strings.Compare(a.id, b.id),
			)
		})
		entry := g.entry
		entry.Class, entry.Source = class, g.sources[class]
		if _, err := writeFile(g.builder, entry, func(w *writer[Row]) error {
			for i := range rows {
				if err := w.add(g.unpack(&rows[i], setOf[rows[i].text[attributesText]])); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		g.rows[class] = nil
	}
	return nil
}

// writeFile writes one file of the bundle that entry names, with the rows
// fill adds, and records it for the manifest.
func writeFile[T any](b *Builder, entry Shard, fill func(*writer[T]) error) (Written, error) {
	entry.Path = ShardPath(entry.Provider, entry.Service, entry.Region, entry.Class)
	entry.MediaType = MediaType
	name := filepath.Join(b.staging, filepath.FromSlash(entry.Path))
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return Written{}, err
	}
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return Written{}, err
	}
	w := newWriter[T](file)
	err = fill(w)
	var written Written
	if err == nil {
		written, err = w.close()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return Written{}, err
	}
	entry.Bytes, entry.Rows, entry.SHA256 = written.Bytes, written.Rows, written.SHA256
	b.mu.Lock()
	b.shards = append(b.shards, entry)
	b.mu.Unlock()
	return written, nil
}
