package comment

import (
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/policy"
)

// minPlaces is how many decimal places an amount shows at least where its
// currency has cents, or is not known.
const minPlaces = 2

// leastSmall is the least number of two whole digits: a sentence states two
// digits of an amount at least.
var leastSmall = decimal.FromInt(10)

// otherPlaces are the places of the currencies whose smallest unit is no
// hundredth, from ISO 4217.
var otherPlaces = map[string]int{
	"BIF": 0, "CLP": 0, "DJF": 0, "GNF": 0, "ISK": 0, "JPY": 0, "KMF": 0, "KRW": 0,
	"PYG": 0, "RWF": 0, "UGX": 0, "VND": 0, "VUV": 0, "XAF": 0, "XOF": 0, "XPF": 0,
	"BHD": 3, "IQD": 3, "JOD": 3, "KWD": 3, "LYD": 3, "OMR": 3, "TND": 3,
}

func placesOf(currency string) int {
	if places, other := otherPlaces[currency]; other {
		return places
	}
	return minPlaces
}

// Places draws an exact decimal string with at least minPlaces decimal
// places. It only adds zeros: no digit is read as a number, rounded or
// dropped. The machine block, the outputs and --json keep the exact string,
// and an agent that quotes an amount of change_cost gets the drawn one.
func Places(exact string) string { return filled(exact, minPlaces) }

func filled(exact string, places int) string {
	whole, fraction, _ := strings.Cut(exact, ".")
	if len(fraction) >= places {
		return exact
	}
	return whole + "." + fraction + strings.Repeat("0", places-len(fraction))
}

// Money draws an amount after its currency code with every digit it has: a
// figure of a table in a fold, a unit price, and a limit as its setting states
// it.
func Money(currency, exact string) string {
	return currency + " " + filled(exact, placesOf(currency))
}

// Cents draws an amount as a sentence states it: to the currency's smallest
// unit, half away from zero, and with two digits at least from the first that
// is not a zero, so USD 0.0517 reads as USD 0.052 and no cost ever reads as
// zero. Where that would put it on another side of a limit, or on it, it takes
// the fewest further digits that do not: USD 5.004 is over a budget of USD
// 5.00, and never reads as USD 5.00.
func Cents(currency, exact string, limits ...decimal.Decimal) string {
	amount, err := decimal.ParseNumber(exact)
	if err != nil {
		return Money(currency, exact)
	}
	return Money(currency, beside(currency, amount, limits).String())
}

func beside(currency string, amount decimal.Decimal, limits []decimal.Decimal) decimal.Decimal {
	return legible(currency, amount, func(shown decimal.Decimal) bool {
		return !slices.ContainsFunc(limits, func(limit decimal.Decimal) bool { return shown.Cmp(limit) != amount.Cmp(limit) })
	})
}

// legible rounds an amount to the fewest places a sentence may state it with at
// which holds says that it still tells the truth.
func legible(currency string, amount decimal.Decimal, holds func(shown decimal.Decimal) bool) decimal.Decimal {
	for places := max(placesOf(currency), smallPlaces(amount)); places < amount.Scale(); places++ {
		if shown := amount.RoundAway(places); holds(shown) {
			return shown
		}
	}
	return amount
}

// smallPlaces is how many places show an amount's first two digits.
func smallPlaces(amount decimal.Decimal) int {
	size, places := unsigned(amount), 0
	for size.Sign() != 0 && size.Cmp(leastSmall) < 0 {
		size, places = size.Mul(decimal.FromInt(10)), places+1
	}
	return places
}

func unsigned(amount decimal.Decimal) decimal.Decimal {
	if amount.Sign() < 0 {
		return decimal.Decimal{}.Sub(amount)
	}
	return amount
}

// limitsBy are the amounts that the rules of a check, and the run's cap, let a
// cost reach, by currency. Every sentence of a comment that could be read
// against one of them draws its amount beside all of them, so no rounded amount
// seems to break or to keep a limit, and one amount has one reading.
type limitsBy map[string][]decimal.Decimal

func limitsOf(verdict *policy.Verdict, most *decimal.Decimal) limitsBy {
	limits := limitsBy{}
	if most != nil {
		limits[budgetCurrency] = append(limits[budgetCurrency], *most)
	}
	if verdict == nil {
		return limits
	}
	for _, result := range verdict.Results {
		if limit, stated := costLimit(result); stated {
			currency := budgetCurrency
			if result.LimitCurrency != "" {
				currency = result.LimitCurrency
			}
			limits[currency] = append(limits[currency], limit)
		}
	}
	return limits
}

func (l limitsBy) cents(currency, exact string) string {
	return Cents(currency, exact, l[currency]...)
}

// signed is cents of what a change moves, its sign before the currency.
func (l limitsBy) signed(currency string, change decimal.Decimal) string {
	return signOf(change) + l.cents(currency, unsigned(change).String())
}

func signOf(change decimal.Decimal) string {
	switch change.Sign() {
	case 1:
		return "+"
	case -1:
		return "-"
	}
	return ""
}

// typical draws the median or the P95 that a rule makes its limit of, so that
// the limit a reader works out from it leaves the cost, as the comment draws
// it, on its own side.
func (l limitsBy) typical(result policy.Result, exact string) string {
	amount, err := decimal.Parse(exact)
	cost, costErr := decimal.Parse(result.CostUSD)
	limit, stated := costLimit(result)
	if err != nil || costErr != nil || !stated {
		return l.cents(budgetCurrency, exact)
	}
	drawn := beside(budgetCurrency, cost, l[budgetCurrency])
	shown := legible(budgetCurrency, amount, func(shown decimal.Decimal) bool {
		of := result
		of.BaselineUSD, of.P95USD = shown.String(), shown.String()
		reached, _ := costLimit(of)
		return drawn.Cmp(reached) == cost.Cmp(limit)
	})
	return Money(budgetCurrency, shown.String())
}
