// Package decimal is an exact base-10 number for money and quantities.
//
// A Decimal is an integer coefficient over a power of ten, so addition and
// multiplication never round. Scale limits are the caller's to enforce.
package decimal

import (
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

var literal = regexp.MustCompile(`^(0|[1-9][0-9]*)(\.[0-9]+)?$`)

// Decimal is an exact non-negative or negative decimal value. The zero value is 0.
type Decimal struct {
	coefficient *big.Int
	scale       int
}

// MaxLength bounds the text Parse reads. A ledger amount is numeric(38, 12),
// at most 39 characters as text, and a row's figures are shorter still, so
// 64 characters hold every figure a caller sends with room to spare.
const MaxLength = 64

// Parse reads a plain decimal string of at most MaxLength characters. It
// refuses signs, exponents and blanks.
func Parse(text string) (Decimal, error) {
	if len(text) > MaxLength {
		return Decimal{}, fmt.Errorf("decimal: a literal of %d characters is longer than %d", len(text), MaxLength)
	}
	return parse(text)
}

// parse reads a plain decimal string of any length. Trailing fractional zeros
// are cut from the text before the integer is built, so the work is linear in
// the text's length, never one big-integer division per zero.
func parse(text string) (Decimal, error) {
	if !literal.MatchString(text) {
		return Decimal{}, fmt.Errorf("decimal: %q is not a plain non-negative decimal", text)
	}
	whole, fraction, _ := strings.Cut(text, ".")
	fraction = strings.TrimRight(fraction, "0")
	coefficient, ok := new(big.Int).SetString(whole+fraction, 10)
	if !ok {
		return Decimal{}, fmt.Errorf("decimal: %q has no integer form", text)
	}
	return Decimal{coefficient: coefficient, scale: len(fraction)}, nil
}

// maxExponent bounds a number's scientific notation. Anything larger is not a
// money figure.
const maxExponent = 64

// ParseNumber reads a figure another program wrote as a JSON number, exactly.
// Unlike Parse it takes a leading minus and an exponent, as in -0.25 or
// 1.2e-05, because a provider's report or a gateway's float can carry either.
// Its value, written plainly, holds to Parse's bound, so Parse reads it back.
func ParseNumber(text string) (Decimal, error) {
	digits, negative := strings.CutPrefix(text, "-")
	mantissa, exponent, scientific := strings.Cut(strings.ToLower(digits), "e")
	value, err := Parse(mantissa)
	if err != nil {
		return Decimal{}, fmt.Errorf("decimal: %q is not a number", text)
	}
	if scientific {
		shift, err := strconv.Atoi(exponent)
		if err != nil || shift > maxExponent || shift < -maxExponent {
			return Decimal{}, fmt.Errorf("decimal: the exponent of %q is out of range", text)
		}
		value = value.shift(shift)
	}
	if printed := value.String(); len(printed) > MaxLength {
		return Decimal{}, fmt.Errorf("decimal: %q is longer than %d characters in plain notation", text, MaxLength)
	}
	if negative {
		return Decimal{}.Sub(value), nil
	}
	return value, nil
}

// shift returns d × 10^power, exactly.
func (d Decimal) shift(power int) Decimal {
	if power < 0 {
		return d.DivPow10(-power)
	}
	factor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(power)), nil)
	return Decimal{coefficient: new(big.Int).Mul(d.int(), factor), scale: d.scale}.normal()
}

// MustParse is Parse for literals the program itself states.
func MustParse(text string) Decimal {
	d, err := Parse(text)
	if err != nil {
		panic(err)
	}
	return d
}

// FromInt converts a whole count.
func FromInt(value int64) Decimal {
	return Decimal{coefficient: big.NewInt(value)}
}

func (d Decimal) int() *big.Int {
	if d.coefficient == nil {
		return new(big.Int)
	}
	return d.coefficient
}

func (d Decimal) normal() Decimal {
	coefficient := new(big.Int).Set(d.int())
	scale := d.scale
	ten := big.NewInt(10)
	for scale > 0 {
		quotient, remainder := new(big.Int).QuoRem(coefficient, ten, new(big.Int))
		if remainder.Sign() != 0 {
			break
		}
		coefficient, scale = quotient, scale-1
	}
	return Decimal{coefficient: coefficient, scale: scale}
}

// aligned returns both coefficients at the larger of the two scales.
func aligned(a, b Decimal) (*big.Int, *big.Int, int) {
	scale := max(a.scale, b.scale)
	return rescale(a, scale), rescale(b, scale), scale
}

func rescale(d Decimal, scale int) *big.Int {
	factor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale-d.scale)), nil)
	return new(big.Int).Mul(d.int(), factor)
}

// Add returns d + other, exactly.
func (d Decimal) Add(other Decimal) Decimal {
	a, b, scale := aligned(d, other)
	return Decimal{coefficient: new(big.Int).Add(a, b), scale: scale}.normal()
}

// Sub returns d - other, exactly.
func (d Decimal) Sub(other Decimal) Decimal {
	a, b, scale := aligned(d, other)
	return Decimal{coefficient: new(big.Int).Sub(a, b), scale: scale}.normal()
}

// Mul returns d × other, exactly.
func (d Decimal) Mul(other Decimal) Decimal {
	product := new(big.Int).Mul(d.int(), other.int())
	return Decimal{coefficient: product, scale: d.scale + other.scale}.normal()
}

// DivPow10 returns d ÷ 10^power, exactly.
func (d Decimal) DivPow10(power int) Decimal {
	return Decimal{coefficient: d.int(), scale: d.scale + power}.normal()
}

// Cmp returns -1, 0 or 1 as d is below, equal to or above other.
func (d Decimal) Cmp(other Decimal) int {
	a, b, _ := aligned(d, other)
	return a.Cmp(b)
}

// Sign returns -1, 0 or 1.
func (d Decimal) Sign() int {
	return d.int().Sign()
}

// Scale returns the number of fractional digits the value needs.
func (d Decimal) Scale() int {
	return d.normal().scale
}

// String writes the value in plain notation with no padding.
func (d Decimal) String() string {
	return d.normal().text()
}

// text writes the coefficient at the value's own scale.
func (d Decimal) text() string {
	n := d
	digits := new(big.Int).Abs(n.int()).String()
	sign := ""
	if n.int().Sign() < 0 {
		sign = "-"
	}
	if n.scale == 0 {
		return sign + digits
	}
	if len(digits) <= n.scale {
		digits = strings.Repeat("0", n.scale-len(digits)+1) + digits
	}
	point := len(digits) - n.scale
	return sign + digits[:point] + "." + digits[point:]
}

// MarshalJSON writes the value as a JSON string, never a JSON number.
func (d Decimal) MarshalJSON() ([]byte, error) {
	return []byte(`"` + d.String() + `"`), nil
}

// Quo returns d ÷ other rounded to places fractional digits, half to even.
// It panics when other is zero, as integer division does: a caller checks.
func (d Decimal) Quo(other Decimal, places int) Decimal {
	a, b, _ := aligned(d, other)
	if b.Sign() == 0 {
		panic("decimal: division by zero")
	}
	if b.Sign() < 0 {
		a, b = new(big.Int).Neg(a), new(big.Int).Neg(b)
	}
	// a/b × 10^places, as an integer quotient and its remainder.
	a = new(big.Int).Mul(a, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil))
	quotient, remainder := new(big.Int).QuoRem(a, b, new(big.Int))
	// Compare twice the remainder's size with the divisor's to round.
	twice := new(big.Int).Mul(new(big.Int).Abs(remainder), big.NewInt(2))
	switch twice.Cmp(b) {
	case 1:
		quotient.Add(quotient, big.NewInt(int64(a.Sign())))
	case 0:
		if quotient.Bit(0) == 1 {
			quotient.Add(quotient, big.NewInt(int64(a.Sign())))
		}
	}
	return Decimal{coefficient: quotient, scale: places}.normal()
}

// Round returns d rounded to places fractional digits, half to even.
func (d Decimal) Round(places int) Decimal {
	return d.Quo(FromInt(1), places)
}

// RoundAway returns d rounded to places fractional digits, half away from zero,
// as a person rounds an amount.
func (d Decimal) RoundAway(places int) Decimal {
	half := Decimal{coefficient: big.NewInt(5 * int64(d.Sign())), scale: places + 1}
	n := d.Add(half)
	if n.scale <= places {
		return n
	}
	divisor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n.scale-places)), nil)
	return Decimal{coefficient: new(big.Int).Quo(n.int(), divisor), scale: places}.normal()
}

// Fixed writes the value with exactly places fractional digits. A value with
// more digits than that is written as String writes it, so nothing is cut.
func (d Decimal) Fixed(places int) string {
	n := d.normal()
	if n.scale > places {
		return n.String()
	}
	return Decimal{coefficient: rescale(n, places), scale: places}.text()
}
