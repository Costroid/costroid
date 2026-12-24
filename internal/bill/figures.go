package bill

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"regexp"
	"strconv"
	"strings"
)

// decode reads strict JSON: a name that stands twice in one object is refused,
// because choosing one of two statements is a guess.
func decode(body []byte, into any) error { return json.Unmarshal(body, into) }

// stated is a field the answer must hold. A null is a statement, and an absent
// field is another report than the one asked for.
type stated[T any] struct {
	present bool
	value   *T
}

func (s *stated[T]) UnmarshalJSON(data []byte) error {
	s.present = true
	return json.Unmarshal(data, &s.value)
}

// has reports a field that is there and is not null.
func (s stated[T]) has() bool { return s.present && s.value != nil }

// or is the value, or other where it is null or absent.
func (s stated[T]) or(other T) T {
	if s.value == nil {
		return other
	}
	return *s.value
}

// figure is a number as the text it was written in, whether the provider wrote
// a JSON number or a string of digits. No figure passes through a float.
type figure string

func (f *figure) UnmarshalJSON(data []byte) error {
	if jsontext.Value(data).Kind() == '0' {
		*f = figure(data)
		return nil
	}
	return json.Unmarshal(data, (*string)(f))
}

// numberLiteral is JSON's number, with an exponent of at most two digits: a
// longer one is no price.
var numberLiteral = regexp.MustCompile(`^(-?)(0|[1-9][0-9]*)(?:\.([0-9]+))?(?:[eE]([+-]?)0*([1-9][0-9]?|0))?$`)

// exact is the figure times 10^shift as a plain decimal, with every digit it
// states and no zero at its end. A figure below zero is not read: a cost is a
// charge, and neither report states a credit.
func (f figure) exact(shift int) (string, bool) {
	match := numberLiteral.FindStringSubmatch(string(f))
	if match == nil {
		return "", false
	}
	whole, fraction := match[2], match[3]
	exponent, _ := strconv.Atoi(match[5])
	if match[4] == "-" {
		exponent = -exponent
	}
	digits := whole + fraction
	point := len(whole) + exponent + shift
	switch {
	case point <= 0:
		whole, fraction = "0", strings.Repeat("0", -point)+digits
	case point >= len(digits):
		whole, fraction = digits+strings.Repeat("0", point-len(digits)), ""
	default:
		whole, fraction = digits[:point], digits[point:]
	}
	whole, fraction = trimWhole(whole), strings.TrimRight(fraction, "0")
	switch {
	case match[1] == "-" && (whole != "0" || fraction != ""):
		return "", false
	case fraction == "":
		return whole, true
	}
	return whole + "." + fraction, true
}

func trimWhole(digits string) string {
	if trimmed := strings.TrimLeft(digits, "0"); trimmed != "" {
		return trimmed
	}
	return "0"
}

var plainDecimal = regexp.MustCompile(`^(0|[1-9][0-9]*)(?:\.([0-9]+))?$`)

// shiftLeft moves the point of a plain decimal places to the left and keeps
// every digit: 199.9891 cents are 1.999891 dollars, and 100 are 1.00.
func shiftLeft(digits string, places int) (string, bool) {
	match := plainDecimal.FindStringSubmatch(digits)
	if match == nil {
		return "", false
	}
	whole := match[1]
	if short := places + 1 - len(whole); short > 0 {
		whole = strings.Repeat("0", short) + whole
	}
	cut := len(whole) - places
	return trimWhole(whole[:cut]) + "." + whole[cut:] + match[2], true
}

// maxCount is the largest whole number a JSON number holds exactly where it is
// read as a double, so both converters refuse the same counts.
const maxCount = 1<<53 - 1

// count is the figure as a whole number of at most maxCount.
func (f figure) count() (int64, bool) {
	text, ok := f.exact(0)
	if !ok {
		return 0, false
	}
	number, err := strconv.ParseInt(text, 10, 64)
	return number, err == nil && number <= maxCount
}

// isZero reports an amount that states no money.
func isZero(amount string) bool { return !strings.ContainsAny(amount, "123456789") }
