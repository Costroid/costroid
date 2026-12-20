package reconcile

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

const dayLayout = "2006-01-02"

// Provider fetches one source's report for the credentials the ledger names.
type Provider interface {
	Name() string
	Fetch(ctx context.Context, days Range, credentials []string) (Report, error)
}

// Usage is one provider or ledger token record of one credential on one day.
type Usage struct {
	Credential string
	Day        string
	Model      string
	Tier       string
	Region     string
	Tokens     map[focus.TokenClass]decimal.Decimal
}

// Cost is one line of a cost report in USD. Tokens is false for a line that
// bills anything else. List is the same line at list price, where the provider
// states one.
//
// Label is the provider's own name for a line the report splits by token
// type, and empty on a line it does not split. Class is the token class the
// label names, and empty when it names none Costroid reads. Model, Tier and
// Region place the line where the report states them. ListFigure is the
// figure a price is proven from, as the report wrote it.
type Cost struct {
	Credential string
	Day        string
	Amount     decimal.Decimal
	List       *decimal.Decimal
	Tokens     bool
	Label      string
	Class      focus.TokenClass
	Model      string
	Tier       string
	Region     string
	ListFigure *Stated
}

// Report is one source's records for a range. Unsettled names the days the
// provider says it has not finished reporting. Refreshed holds, per day, the
// earliest freshness stamp of the pages that carried it. Lag is how long
// after a day's end to wait when the provider stamps no such thing.
type Report struct {
	Source    string
	Usage     []Usage
	Costs     []Cost
	Unsettled map[string]bool
	Refreshed map[string]time.Time
	Lag       time.Duration
}

// refreshedAt is the day's stamp, or nil when no page stamped it.
func (r Report) refreshedAt(day string) *time.Time {
	stamp, found := r.Refreshed[day]
	if !found {
		return nil
	}
	return &stamp
}

func (r Report) usageOf(key Key) []Usage {
	var records []Usage
	for _, record := range r.Usage {
		if record.Credential == key.Credential && record.Day == key.Day {
			records = append(records, record)
		}
	}
	return records
}

func (r Report) costLines(key Key) []Cost {
	return r.costLinesOver(key.Credential, []string{key.Day})
}

// costLinesOver is one credential's cost lines on any of the days.
func (r Report) costLinesOver(credential string, days []string) []Cost {
	var lines []Cost
	for _, cost := range r.Costs {
		if cost.Credential == credential && slices.Contains(days, cost.Day) {
			lines = append(lines, cost)
		}
	}
	return lines
}

// costTotal is one credential's days. List is nil unless every token line
// stated a list figure.
type costTotal struct {
	amount, other decimal.Decimal
	list          *decimal.Decimal
}

// costOver totals one credential's cost lines over the days.
func (r Report) costOver(credential string, days []string) costTotal {
	var total costTotal
	var list decimal.Decimal
	stated := false
	missing := false
	for _, cost := range r.costLinesOver(credential, days) {
		if !cost.Tokens {
			total.other = total.other.Add(cost.Amount)
			continue
		}
		total.amount = total.amount.Add(cost.Amount)
		if cost.List == nil {
			missing = true
			continue
		}
		stated = true
		list = list.Add(*cost.List)
	}
	if stated && !missing {
		total.list = &list
	}
	return total
}

// Range is an inclusive run of UTC days.
type Range struct {
	From, To time.Time
}

// ParseRange reads two YYYY-MM-DD days.
func ParseRange(from, to string) (Range, error) {
	first, err := time.Parse(dayLayout, from)
	if err != nil {
		return Range{}, fmt.Errorf("reconcile: from day %q must read like 2026-11-04", from)
	}
	last, err := time.Parse(dayLayout, to)
	if err != nil {
		return Range{}, fmt.Errorf("reconcile: to day %q must read like 2026-11-04", to)
	}
	if last.Before(first) {
		return Range{}, fmt.Errorf("reconcile: to day %s is before from day %s", to, from)
	}
	return Range{From: first, To: last}, nil
}

func (r Range) holds(day string) bool {
	return day >= r.From.Format(dayLayout) && day <= r.To.Format(dayLayout)
}

// window is a half-open span of whole days, as the providers read one.
type window struct {
	start, end time.Time
}

func (w window) days() []string {
	var days []string
	for at := w.start; at.Before(w.end); at = at.AddDate(0, 0, 1) {
		days = append(days, at.Format(dayLayout))
	}
	return days
}

// windows cuts the range into spans of at most limit days.
func (r Range) windows(limit int) []window {
	var spans []window
	end := r.To.AddDate(0, 0, 1)
	for start := r.From; start.Before(end); start = start.AddDate(0, 0, limit) {
		spans = append(spans, window{start, minTime(start.AddDate(0, 0, limit), end)})
	}
	return spans
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func parseDay(day string) time.Time {
	at, err := time.Parse(dayLayout, day)
	if err != nil {
		panic(fmt.Sprintf("reconcile: day %q was not built by this package: %v", day, err))
	}
	return at
}

func endOfDay(day string) time.Time {
	return parseDay(day).AddDate(0, 0, 1)
}

// grains says which report dimension each credential needs, by the id's
// prefix. Everything else is an API key.
func grains(credentials []string, scopePrefix, keyGrain, scopeGrain string) []string {
	var needed []string
	for _, credential := range credentials {
		grain := keyGrain
		if strings.HasPrefix(credential, scopePrefix) {
			grain = scopeGrain
		}
		if !slices.Contains(needed, grain) {
			needed = append(needed, grain)
		}
	}
	return needed
}

// parseAmount reads a provider's figure exactly. Unlike a row's amounts it may
// carry a sign, and OpenAI's are JSON numbers, which can carry an exponent.
func parseAmount(text string) (decimal.Decimal, error) {
	return decimal.ParseNumber(text)
}
