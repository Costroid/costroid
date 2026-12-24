package bill

import (
	"bytes"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

const midnight = "2006-01-02T15:04:05Z"

// charge is one row, by what differs from row to row.
type charge struct {
	day                        time.Time
	currency, billed, list     string
	description                string
	consumed, consumedUnit     string
	priced, pricedUnit         string
	credential                 string
	subAccount, subAccountName string
	sku, skuDetails, skuPrice  string
	costType, quantityUnit     string
	tags                       string
}

// page is what every row of one file states alike.
type page struct {
	account      Account
	month        Month
	title, whose string
}

type column struct {
	name string
	cell func(*page, *charge) string
}

func fixed(value string) func(*page, *charge) string {
	return func(*page, *charge) string { return value }
}

// columns are the FOCUS 1.5 columns both providers' files hold. A column a
// provider states nothing for is left out of its file: an absent column is a
// fact about the file, and an empty one is a claim about every row.
var columns = []column{
	{"BilledCost", func(_ *page, c *charge) string { return c.billed }},
	{"BillingAccountId", func(p *page, _ *charge) string { return p.account.ID }},
	{"BillingAccountName", func(p *page, _ *charge) string { return p.account.Name }},
	{"BillingCurrency", func(_ *page, c *charge) string { return c.currency }},
	{"BillingPeriodEnd", func(p *page, _ *charge) string { return p.month.end().Format(midnight) }},
	{"BillingPeriodStart", func(p *page, _ *charge) string { return p.month.start.Format(midnight) }},
	{"ChargeCategory", fixed("Usage")},
	{"ChargeClass", fixed("")},
	{"ChargeDescription", func(_ *page, c *charge) string { return c.description }},
	{"ChargeFrequency", fixed("Usage-Based")},
	{"ChargePeriodEnd", func(_ *page, c *charge) string { return c.day.AddDate(0, 0, 1).Format(midnight) }},
	{"ChargePeriodStart", func(_ *page, c *charge) string { return c.day.Format(midnight) }},
	{"ConsumedQuantity", func(_ *page, c *charge) string { return c.consumed }},
	{"ConsumedUnit", func(_ *page, c *charge) string { return c.consumedUnit }},
	{"ContractedCost", func(_ *page, c *charge) string { return c.billed }},
	{"CredentialId", func(_ *page, c *charge) string { return c.credential }},
	{"EffectiveCost", func(_ *page, c *charge) string { return c.billed }},
	{"HostProviderName", func(p *page, _ *charge) string { return p.title }},
	{"InvoiceId", fixed("")},
	{"InvoiceIssuerName", func(p *page, _ *charge) string { return p.title }},
	{"ListCost", func(_ *page, c *charge) string { return c.list }},
	{"PricingCategory", fixed("Standard")},
	{"PricingQuantity", func(_ *page, c *charge) string { return c.priced }},
	{"PricingUnit", func(_ *page, c *charge) string { return c.pricedUnit }},
	{"ServiceCategory", fixed("AI and Machine Learning")},
	{"ServiceName", func(p *page, _ *charge) string { return p.whose }},
	{"ServiceProviderName", func(p *page, _ *charge) string { return p.title }},
	{"SkuId", func(_ *page, c *charge) string { return c.sku }},
	{"SkuPriceId", func(_ *page, c *charge) string { return c.skuPrice }},
	{"SubAccountId", func(_ *page, c *charge) string { return c.subAccount }},
	{"SubAccountName", func(_ *page, c *charge) string { return c.subAccountName }},
}

var skuPriceDetails = column{"SkuPriceDetails", func(_ *page, c *charge) string { return c.skuDetails }}

// withColumns adds a provider's own columns, in the order of their names.
func withColumns(own ...column) []column {
	all := slices.Concat(columns, own)
	slices.SortFunc(all, func(one, other column) int { return strings.Compare(one.name, other.name) })
	return all
}

// write sorts the charges and writes the file: UTF-8, LF line ends and a last
// LF. A day, a sub-account, a credential and a description come first, and
// the whole line last, so no two charges are a tie.
func (r *Reader) write(month Month, charges []charge) []byte {
	of := page{account: r.Account, month: month, title: r.Provider.Title, whose: r.Provider.service}
	type line struct {
		*charge
		text string
	}
	held := r.Provider.columns
	if r.Provider.detailsWhereStated && slices.ContainsFunc(charges, func(c charge) bool { return c.skuDetails != "" }) {
		held = append(slices.Clip(held), skuPriceDetails)
	}
	lines := make([]line, len(charges))
	for i := range charges {
		cells := make([]string, len(held))
		for at, column := range held {
			cells[at] = csvCell(column.cell(&of, &charges[i]))
		}
		lines[i] = line{&charges[i], strings.Join(cells, ",")}
	}
	slices.SortFunc(lines, func(one, other line) int {
		if order := one.day.Compare(other.day); order != 0 {
			return order
		}
		for _, pair := range [][2]string{
			{one.subAccount, other.subAccount},
			{one.credential, other.credential},
			{one.description, other.description},
			{one.text, other.text},
		} {
			if order := compareText(pair[0], pair[1]); order != 0 {
				return order
			}
		}
		return 0
	})
	names := make([]string, len(held))
	for at, column := range held {
		names[at] = column.name
	}
	var file bytes.Buffer
	file.WriteString(strings.Join(names, ",") + "\n")
	for _, line := range lines {
		file.WriteString(line.text + "\n")
	}
	return file.Bytes()
}

// csvCell quotes a cell that holds a comma, a quotation mark, a line break or
// white space at an edge.
func csvCell(value string) string {
	first, _ := utf8.DecodeRuneInString(value)
	last, _ := utf8.DecodeLastRuneInString(value)
	if !strings.ContainsAny(value, ",\"\n\r") && !isEdgeSpace(first) && !isEdgeSpace(last) {
		return value
	}
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}

// isEdgeSpace is the white space and the line ends of ECMAScript, which the
// other converter of these answers trims by.
func isEdgeSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', '\u2028', '\u2029', '\uFEFF':
		return true
	}
	return unicode.Is(unicode.Zs, r)
}

// compareText orders by UTF-16 units, as the other converter does. It differs
// from the order of the bytes where one text holds a character past U+FFFF.
func compareText(one, other string) int {
	if one == other {
		return 0
	}
	return slices.Compare(utf16.Encode([]rune(one)), utf16.Encode([]rune(other)))
}
