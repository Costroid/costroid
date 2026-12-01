package reconcile

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

// Anthropic's cost report writes every amount in cents to six places, so its
// last written digit is USD 0.00000001
// (https://platform.claude.com/docs/en/manage-claude/usage-cost-analytics-api,
// retrieved 2026-12-01). From the day 2026-11-23 on, the report rounds each
// line to 0.0001 cents, USD 0.000001, and still writes six places, the last
// two of them zero. The documentation states no rounding.
const (
	anthropicWrittenPlaces = 8
	anthropicRoundedPlaces = 6
	anthropicRoundedFrom   = "2026-11-23"
)

// Precision is the decimal place, in USD, that a row's figures from the cost
// report are compared at: 6 is USD 0.000001. Rounded says the report writes
// places past it, every one of them zero.
type Precision struct {
	Places  int
	Rounded bool
}

// Unit is one unit of the place.
func (p Precision) Unit() decimal.Decimal {
	return unitAt(p.Places)
}

// precisionOf is the precision of one credential's day. An Anthropic day from
// 2026-11-23 on is compared at USD 0.000001 when every figure the row states
// from the report is a whole multiple of it, and any other Anthropic day at
// the last digit the report writes. A figure with a digit past USD 0.000001
// shows that the report did not round that day, so the day keeps the written
// digit. It is false for OpenAI, whose report writes a JSON number with no
// fixed places: each of its figures is held to the last digit it shows.
func precisionOf(source, day string, figures []decimal.Decimal) (Precision, bool) {
	if source != SourceAnthropic {
		return Precision{}, false
	}
	finer := func(figure decimal.Decimal) bool { return figure.Scale() > anthropicRoundedPlaces }
	if day < anthropicRoundedFrom || slices.ContainsFunc(figures, finer) {
		return Precision{Places: anthropicWrittenPlaces}, true
	}
	return Precision{Places: anthropicRoundedPlaces, Rounded: true}, true
}

// reportFigures lists every figure the row states from the cost report.
func (r Row) reportFigures() []decimal.Decimal {
	var figures []decimal.Decimal
	for _, check := range r.Prices {
		figures = append(figures, check.ProviderList)
	}
	if r.Dollars == nil {
		return figures
	}
	figures = append(figures, r.Dollars.Provider, r.Dollars.ProviderEffective, r.Dollars.OtherCost)
	if r.Dollars.ProviderList != nil {
		figures = append(figures, *r.Dollars.ProviderList)
	}
	for _, class := range r.Dollars.Classes {
		figures = append(figures, class.Provider)
	}
	return figures
}

// Rounding is what the cost report's rounding allows one row. Known is false
// where the report writes no fixed places. Classes are the classes outside
// 1% whose difference from the report's figure is less than the rounding of
// the lines in it.
type Rounding struct {
	Precision Precision
	Known     bool
	Classes   []ClassRounding
}

// ClassRounding is one class held to the report's rounding. Bound is one unit
// of the precision for each price the row proves in the class, one per line
// of the report: a class figure sums its lines, and each line is rounded on
// its own.
type ClassRounding struct {
	Class focus.TokenClass
	Bound decimal.Decimal
}

// Rounding reads the report's rounding from the row's own figures, so a
// reader of the row can check it by hand.
func (r Row) Rounding() Rounding {
	precision, known := precisionOf(r.Source, r.Day, r.reportFigures())
	rounding := Rounding{Precision: precision, Known: known}
	if !known || r.Dollars == nil {
		return rounding
	}
	for _, class := range r.Dollars.Classes {
		bound := precision.Unit().Mul(decimal.FromInt(int64(r.pricesIn(class.Class))))
		if !class.Within && absolute(class.Delta).Cmp(bound) < 0 {
			rounding.Classes = append(rounding.Classes, ClassRounding{Class: class.Class, Bound: bound})
		}
	}
	return rounding
}

// Within reports whether the class is held within the report's rounding.
func (r Rounding) Within(class focus.TokenClass) (decimal.Decimal, bool) {
	index := slices.IndexFunc(r.Classes, func(held ClassRounding) bool { return held.Class == class })
	if index < 0 {
		return decimal.Decimal{}, false
	}
	return r.Classes[index].Bound, true
}

// How a row's figures from the cost report were read: at the last digit the
// report writes, or at the place it rounds to.
const (
	ReadWrittenDigit   = "written_digit"
	ReadReportRounding = "report_rounding"
)

// ComparedAt is what one row's figures from the cost report were compared
// at. Unit is one unit of that place in USD, and null where each figure is
// held to the last digit it shows, as on OpenAI, whose report writes a JSON
// number with no fixed places.
type ComparedAt struct {
	Key
	Unit *decimal.Decimal `json:"unit"`
	Read string           `json:"read"`
}

// ComparedAtOf lists what each row was compared at, and reports whether any
// row was compared at the report's rounding. A pending row compares nothing
// and is not listed.
func ComparedAtOf(rows []Row) ([]ComparedAt, bool) {
	compared := []ComparedAt{}
	rounded := false
	for _, row := range rows {
		if row.State == Pending {
			continue
		}
		at := ComparedAt{Key: row.Key, Read: ReadWrittenDigit}
		if rounding := row.Rounding(); rounding.Known {
			unit := rounding.Precision.Unit()
			at.Unit = &unit
			if rounding.Precision.Rounded {
				at.Read = ReadReportRounding
				rounded = true
			}
		}
		compared = append(compared, at)
	}
	return compared, rounded
}

// Inside is the words that say a class's difference is inside the report's
// rounding: one unit of the precision for each line.
func (r Rounding) Inside() string {
	return "inside the report's rounding of USD " + r.Precision.Unit().String() + " a line"
}

// pricesIn counts the prices the row proves in a class. The class of cache
// writes compared as one figure holds every lifetime's.
func (r Row) pricesIn(class focus.TokenClass) int {
	count := 0
	for _, check := range r.Prices {
		if check.Class == class || (class == cacheWrite && slices.Contains(writeClasses, check.Class)) {
			count++
		}
	}
	return count
}

// storedRow is the part of a row, as --out writes it, that its rounding is
// read from.
type storedRow struct {
	Key
	Prices []struct {
		Class        focus.TokenClass `json:"class"`
		ProviderList string           `json:"provider_list"`
	} `json:"prices"`
	Dollars *struct {
		Classes []struct {
			Class    focus.TokenClass `json:"class"`
			Provider string           `json:"provider"`
			Delta    string           `json:"delta"`
			Within   bool             `json:"within"`
		} `json:"classes"`
		Provider          string  `json:"provider"`
		ProviderEffective string  `json:"provider_effective"`
		ProviderList      *string `json:"provider_list"`
		OtherCost         string  `json:"other_cost"`
	} `json:"dollars"`
}

// StoredRounding reads the report's rounding from one row as --out writes it.
func StoredRounding(line []byte) (Rounding, error) {
	var stored storedRow
	if err := json.Unmarshal(line, &stored); err != nil {
		return Rounding{}, fmt.Errorf("reconcile: read a row's rounding: %w", err)
	}
	reader := figureReader{}
	row := Row{Key: stored.Key}
	for _, check := range stored.Prices {
		row.Prices = append(row.Prices, PriceCheck{Class: check.Class, ProviderList: reader.read(check.ProviderList)})
	}
	if stored.Dollars != nil {
		dollars := &DollarCheck{
			Provider:          reader.read(stored.Dollars.Provider),
			ProviderEffective: reader.read(stored.Dollars.ProviderEffective),
			OtherCost:         reader.read(stored.Dollars.OtherCost),
		}
		if stored.Dollars.ProviderList != nil {
			list := reader.read(*stored.Dollars.ProviderList)
			dollars.ProviderList = &list
		}
		for _, class := range stored.Dollars.Classes {
			dollars.Classes = append(dollars.Classes, ClassDollars{Class: class.Class, Provider: reader.read(class.Provider), Delta: reader.read(class.Delta), Within: class.Within})
		}
		row.Dollars = dollars
	}
	if reader.err != nil {
		return Rounding{}, fmt.Errorf("reconcile: read the rounding of %s %s %s: %w", row.Source, row.Credential, row.Day, reader.err)
	}
	return row.Rounding(), nil
}

// figureReader reads a row's amounts and keeps the first that does not parse.
type figureReader struct {
	err error
}

func (f *figureReader) read(text string) decimal.Decimal {
	figure, err := parseAmount(text)
	if err != nil && f.err == nil {
		f.err = err
	}
	return figure
}
