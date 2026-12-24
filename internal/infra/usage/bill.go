package usage

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/decimal"
)

// BillVersion is the version of a file that holds quantities of a bill. A
// release that knows version 1 alone refuses it, where it would refuse the
// sections anyway.
const BillVersion = 2

// Bill is what a usage file holds of a month's bill: the sections billed and
// typical, which costroid infra usage writes and a person does not. A value
// the file states under resources comes before both.
type Bill struct {
	// Month is the billed month, as 2026-11.
	Month string
	// Billed holds what the bill says of a resource itself, by its address
	// and its usage key.
	Billed map[string]map[string]decimal.Decimal
	// Typical holds, for a resource no bill knows yet, what others of its
	// kind used.
	Typical map[string]map[string]Middle
}

// Middle is the middle value of a usage key over some resources of a bill.
type Middle struct {
	Value decimal.Decimal
	Of    int
}

// Empty says the bill gives no value.
func (b Bill) Empty() bool { return len(b.Billed) == 0 && len(b.Typical) == 0 }

// fewest is the smallest number of resources a middle value is of.
const fewest = 3

func (b Bill) lookup(address, key string) (Value, bool) {
	if number, ok := b.Billed[address][key]; ok {
		return Value{Number: &number, From: "billed " + address, Month: b.Month}, true
	}
	if middle, ok := b.Typical[address][key]; ok {
		return Value{Number: &middle.Value, From: "typical " + address, Month: b.Month, Similar: middle.Of}, true
	}
	return Value{}, false
}

// of is lookup for a resource, which goes on with the bill of the address it
// had where nothing is billed under its own.
func (b Bill) of(of Of, key string) (Value, bool) {
	value, ok := b.lookup(of.Address, key)
	if !ok && of.Replaced != "" {
		return b.lookup(of.Replaced, key)
	}
	return value, ok
}

type billedSection struct {
	Month     string                          `yaml:"month"`
	Resources map[string]map[string]yaml.Node `yaml:"resources"`
}

type typicalSection struct {
	Month     string `yaml:"month"`
	Resources map[string]map[string]struct {
		Middle yaml.Node `yaml:"middle"`
		Of     int       `yaml:"of"`
	} `yaml:"resources"`
}

var month = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

// readBill reads the two sections. Both are of one month.
func readBill(billed *billedSection, typical *typicalSection) (Bill, error) {
	var out Bill
	fail := func(section, address, key string, err error) (Bill, error) {
		return Bill{}, fmt.Errorf("the usage file's %s, %s.%s: %w. costroid infra usage writes this section", section, address, key, err)
	}
	number := func(node yaml.Node) (decimal.Decimal, error) {
		value, err := read(node)
		if err == nil && value.Number == nil {
			err = errors.New("is not a number")
		}
		if err != nil {
			return decimal.Decimal{}, err
		}
		return *value.Number, nil
	}
	if billed != nil {
		out.Month, out.Billed = billed.Month, map[string]map[string]decimal.Decimal{}
		for address, keys := range billed.Resources {
			out.Billed[address] = map[string]decimal.Decimal{}
			for key, node := range keys {
				value, err := number(node)
				if err != nil {
					return fail("billed", address, key, err)
				}
				out.Billed[address][key] = value
			}
		}
	}
	if typical != nil {
		if billed != nil && typical.Month != billed.Month {
			return Bill{}, fmt.Errorf("the usage file's billed is of the month %q and its typical of %q", billed.Month, typical.Month)
		}
		out.Month, out.Typical = typical.Month, map[string]map[string]Middle{}
		for address, keys := range typical.Resources {
			out.Typical[address] = map[string]Middle{}
			for key, stated := range keys {
				value, err := number(stated.Middle)
				if err == nil && stated.Of < fewest {
					err = fmt.Errorf("is of %d resources, and a middle value is of %d or more", stated.Of, fewest)
				}
				if err != nil {
					return fail("typical", address, key, err)
				}
				out.Typical[address][key] = Middle{Value: value, Of: stated.Of}
			}
		}
	}
	if (billed != nil || typical != nil) && !month.MatchString(out.Month) {
		return Bill{}, fmt.Errorf("the usage file states the bill's month as %q, and it is written as 2026-11", out.Month)
	}
	return out, nil
}

var (
	// billHead stands above the sections, and typicalHead above the second.
	billHead = []string{
		"From your bill. costroid infra usage writes these quantities again each time, so do",
		"not change them here: a value of your own under resources comes first.",
	}
	typicalHead = []string{
		"For resources no bill knows yet: the middle value of others of their kind.",
	}
)

// SetBill puts the quantities of a bill into the text of a usage file, in
// place of those it holds. Every other line stays as it is, but for the
// version, which says whether the file holds such quantities.
func SetBill(text []byte, bill Bill) ([]byte, error) {
	old, err := Parse(text)
	if err != nil {
		return nil, err
	}
	if old.Bill.Empty() && bill.Empty() {
		return text, nil
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(text, &doc); err != nil {
		return nil, err
	}
	top := doc.Content[0]
	if top.Style&yaml.FlowStyle != 0 {
		return nil, ErrLayout
	}
	end := "\n"
	if bytes.Contains(text, []byte("\r\n")) {
		end = "\r\n"
	}
	lines := strings.SplitAfter(string(text), "\n")
	bare := func(n int) string { return strings.TrimRight(lines[n], "\r\n") }
	for _, name := range []string{"billed", "typical"} {
		key, value := child(top, name)
		if key == nil {
			continue
		}
		first := key.Line - 1
		for first > 0 && slices.ContainsFunc(append(slices.Clone(billHead), typicalHead...), func(line string) bool { return bare(first-1) == comment("", line) }) {
			first--
		}
		if first > 0 && strings.TrimSpace(bare(first-1)) == "" {
			first--
		}
		for n := first; n < lastLine(value); n++ {
			lines[n] = ""
		}
	}
	version := Version
	if !bill.Empty() {
		version = BillVersion
	}
	_, stated := child(top, "version")
	line, column := stated.Line-1, stated.Column-1
	lines[line] = lines[line][:column] + fmt.Sprint(version) + lines[line][column+len(stated.Value):]
	out := strings.Join(lines, "")
	if !bill.Empty() {
		out = strings.TrimRight(out, "\r\n") + end + end + strings.Join(bill.text(), end) + end
	}
	now, err := Parse([]byte(out))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrLayout, err)
	}
	if !now.Bill.Equal(bill) || !slices.EqualFunc(old.entries, now.entries, func(a, b entry) bool {
		return a.key == b.key && sameValues(a, b) && maps.Equal(a.empty, b.empty)
	}) {
		return nil, fmt.Errorf("%w: it would not state what it does now", ErrLayout)
	}
	return []byte(out), nil
}

// lastLine is the last line a node of a document is on, counted from 1.
func lastLine(node *yaml.Node) int {
	last := node.Line
	for _, inner := range node.Content {
		last = max(last, lastLine(inner))
	}
	return last
}

// Equal says the two hold the same quantities of the same month.
func (b Bill) Equal(other Bill) bool {
	if b.Empty() && other.Empty() {
		return true
	}
	return b.Month == other.Month &&
		maps.EqualFunc(b.Billed, other.Billed, func(a, b map[string]decimal.Decimal) bool {
			return maps.EqualFunc(a, b, func(a, b decimal.Decimal) bool { return a.Cmp(b) == 0 })
		}) &&
		maps.EqualFunc(b.Typical, other.Typical, func(a, b map[string]Middle) bool {
			return maps.EqualFunc(a, b, func(a, b Middle) bool { return a.Of == b.Of && a.Value.Cmp(b.Value) == 0 })
		})
}

// text writes the sections, the addresses and their keys in order.
func (b Bill) text() []string {
	var out []string
	for _, line := range billHead {
		out = append(out, comment("", line))
	}
	if len(b.Billed) > 0 {
		out = append(out, "billed:", "  month: "+b.Month, "  resources:")
		for _, address := range slices.Sorted(maps.Keys(b.Billed)) {
			out = append(out, "    "+keyText(address)+":")
			for _, key := range slices.Sorted(maps.Keys(b.Billed[address])) {
				out = append(out, "      "+key+": "+b.Billed[address][key].String())
			}
		}
	}
	if len(b.Typical) > 0 {
		for _, line := range typicalHead {
			out = append(out, comment("", line))
		}
		out = append(out, "typical:", "  month: "+b.Month, "  resources:")
		for _, address := range slices.Sorted(maps.Keys(b.Typical)) {
			out = append(out, "    "+keyText(address)+":")
			for _, key := range slices.Sorted(maps.Keys(b.Typical[address])) {
				middle := b.Typical[address][key]
				out = append(out, fmt.Sprintf("      %s: {middle: %s, of: %d}", key, middle.Value, middle.Of))
			}
		}
	}
	return out
}
