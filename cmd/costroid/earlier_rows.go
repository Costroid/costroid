package main

import (
	"bytes"
	"encoding/json"
	"io"
	"strconv"
	"unicode/utf8"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
)

// rowsBefore16 are the rows as a version before 0.16 takes them, and what they
// lack beside the tags stampRows leaves out.
type rowsBefore16 struct {
	lines []byte
	// searches are the web searches whose rows are left out, and unsaid those
	// that no row of their request could say so for.
	searches, unsaid int64
	// left counts the rows left out because they name a SKU that a resource of
	// an estimate leaves.
	left int
}

// rowRead is what asBefore16 reads of a row.
type rowRead struct {
	Meter       string            `json:"SkuMeter"`
	Consumed    string            `json:"ConsumedQuantity"`
	UnitPrice   string            `json:"ListUnitPrice"`
	Description string            `json:"ChargeDescription"`
	RequestKey  string            `json:"x_CostroidRequestKey"`
	Tags        map[string]string `json:"Tags"`
}

// searches are the web searches of a row that prices them, and false for any
// other row.
func (r rowRead) searches() (focus.WebSearches, bool) {
	if r.Meter != string(focus.WebSearch) {
		return focus.WebSearches{}, false
	}
	count, err := strconv.ParseInt(r.Consumed, 10, 64)
	price, priceErr := decimal.Parse(r.UnitPrice)
	if err != nil || priceErr != nil || count < 1 {
		return focus.WebSearches{}, false
	}
	each := price.DivPow10(3) // The unit price is of 1000 searches.
	return focus.WebSearches{Count: count, Each: &each}, true
}

// sameResource says that two rows of an estimate price one resource.
func (r rowRead) sameResource(other rowRead) bool {
	return r.Tags[focus.TagResource] == other.Tags[focus.TagResource] && r.Tags[focus.TagProject] == other.Tags[focus.TagProject]
}

// asBefore16 makes the rows those an earlier release wrote. The row of a
// request's web searches goes, and the request's first other row notes how
// many there were and what each cost. The rows of the SKUs that a resource
// leaves go too, but for the first of a resource that has no other row: the
// change removes that resource, and its one row says so. A line it changes
// nothing in keeps its bytes, and one that is no row is left for the CSV
// writer to refuse.
func asBefore16(data []byte) rowsBefore16 {
	lines := bytes.Split(data, []byte("\n"))
	rows := make([]rowRead, len(lines))
	noted := map[string]focus.WebSearches{}
	// kept holds, by the line that opens a resource, whether a part of it is
	// still there after the change.
	opened, kept := -1, map[int]bool{}
	for i, line := range lines {
		if json.Unmarshal(line, &rows[i]) != nil {
			continue
		}
		if _, opens := rows[i].Tags[focus.TagMonthlyChange]; opens {
			opened = i
		}
		if opened >= 0 && !focusfile.IsLeftMeter(rows[i].Meter) && rows[i].sameResource(rows[opened]) {
			kept[opened] = true
		}
		if searches, ok := rows[i].searches(); ok {
			noted[rows[i].RequestKey] = searches
		}
	}
	earlier := rowsBefore16{}
	out := make([][]byte, 0, len(lines))
	opened = -1
	for i, line := range lines {
		row := rows[i]
		_, opens := row.Tags[focus.TagMonthlyChange]
		if opens {
			opened = i
		}
		if searches, ok := row.searches(); ok {
			earlier.searches += searches.Count
			continue
		}
		if focusfile.IsLeftMeter(row.Meter) {
			if !opens || kept[opened] {
				earlier.left++
				continue
			}
			line = restated(line, removedRow)
		} else if searches, ok := noted[row.RequestKey]; ok && row.RequestKey != "" {
			if description := row.Description + "; " + searches.Note(); utf8.RuneCountInString(description) <= focusfile.MaxText {
				line = restated(line, map[string]string{"ChargeDescription": description})
				delete(noted, row.RequestKey)
			}
		}
		out = append(out, line)
	}
	for _, searches := range noted {
		earlier.unsaid += searches.Count
	}
	earlier.lines = bytes.Join(out, []byte("\n"))
	return earlier
}

// removedRow is what the first row of a removed resource states as the one row
// an earlier release wrote for it, at no SKU and no price.
var removedRow = map[string]string{
	"SkuMeter": "removed", "SkuId": "unknown", "SkuPriceId": "unknown", "ListUnitPrice": "0", "ContractedUnitPrice": "0",
	"PricingQuantity": "1", "ConsumedQuantity": "1", "PricingUnit": "Estimate", "ConsumedUnit": "Estimate", "PricingCategory": focus.PricingStandard,
}

// restated is a row with other text in the columns named.
func restated(line []byte, columns map[string]string) []byte {
	var fields map[string]json.RawMessage
	if json.Unmarshal(line, &fields) != nil {
		return line
	}
	for column, value := range columns {
		fields[column], _ = json.Marshal(value)
	}
	changed, err := json.Marshal(fields)
	if err != nil {
		return line
	}
	return changed
}

// say names on stderr what a batch by the version lacks.
func (e rowsBefore16) say(version contract, stderr io.Writer) {
	if e.searches > 0 {
		word := "searches"
		if e.searches == 1 {
			word = "search"
		}
		cli.Say(stderr, "costroid: the batch leaves out the cost of %d web %s: integration %s has no row for it. The notes of the token rows count %d\n", e.searches, word, version.Version, e.searches-e.unsaid)
	}
	if e.left > 0 {
		cli.Say(stderr, "costroid: the batch leaves out %d %s of SKUs the change stops using: integration %s does not define them\n", e.left, plural("row", e.left), version.Version)
	}
}
