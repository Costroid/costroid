// Package usagereading is what a sender asks Costroid Platform about the use
// of its resources on a month's bill, and the answer: POST /usage-readings of
// integration/v0.13. A reading is a quantity and never an amount.
package usagereading

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
)

// Query is what one request asks.
type Query struct {
	Resources []Resource `json:"resources"`
	Typical   []Kind     `json:"typical"`
}

// Resource is a resource a bill can hold, and the SKUs asked about.
type Resource struct {
	// Provider is aws, azure or google.
	Provider    string   `json:"provider"`
	ResourceIDs []string `json:"resource_ids"`
	SKUIDs      []string `json:"sku_ids"`
}

// Kind is a SKU of a kind of resource, which the other SKUs name, to answer
// the middle quantity of.
type Kind struct {
	Provider   string   `json:"provider"`
	SKUID      string   `json:"sku_id"`
	WithSKUIDs []string `json:"with_sku_ids"`
}

func (k Kind) equal(other Kind) bool {
	return k.Provider == other.Provider && k.SKUID == other.SKUID && slices.Equal(k.WithSKUIDs, other.WithSKUIDs)
}

// The bounds of the contract on one query.
const (
	maxAsked       = 200
	maxResourceIDs = 4
	maxSKUs        = 64
	maxSKU         = 256
	maxID          = 2048
	maxWith        = 16
	fewestAlike    = 3
)

// Asking is a query, and which of the resources and kinds given it asks
// about, by their place in the lists.
type Asking struct {
	Query
	Resource, Kind []int
}

// Split puts the resources and kinds into queries that each keep to the
// contract. No query names an id twice: a function and a bucket of one name go
// into two. It answers how many it left out past most queries. A SKU or an id
// longer than the contract takes is left out too.
func Split(resources []Resource, kinds []Kind, most int) (out []Asking, left int) {
	named := []map[string]bool{}
	fits := func(n int, ids []string) bool {
		return len(out[n].Resources) < maxAsked && !slices.ContainsFunc(ids, func(id string) bool { return named[n][fold(id)] })
	}
	open := func() bool {
		if len(out) == most {
			return false
		}
		out = append(out, Asking{Query: Query{Resources: []Resource{}, Typical: []Kind{}}})
		named = append(named, map[string]bool{})
		return true
	}
	for place, r := range resources {
		r.ResourceIDs = short(r.ResourceIDs, maxID, maxResourceIDs)
		r.SKUIDs = short(r.SKUIDs, maxSKU, maxSKUs)
		if len(r.ResourceIDs) == 0 || len(r.SKUIDs) == 0 {
			left++
			continue
		}
		n := 0
		for n < len(out) && !fits(n, r.ResourceIDs) {
			n++
		}
		if n == len(out) && !open() {
			left++
			continue
		}
		out[n].Resources, out[n].Resource = append(out[n].Resources, r), append(out[n].Resource, place)
		for _, id := range r.ResourceIDs {
			named[n][fold(id)] = true
		}
	}
	for place, kind := range kinds {
		kind.WithSKUIDs = append([]string{}, kind.WithSKUIDs...)
		if len(kind.SKUID) > maxSKU || len(short(kind.WithSKUIDs, maxSKU, maxWith)) < len(kind.WithSKUIDs) {
			left++
			continue
		}
		n := 0
		for n < len(out) && len(out[n].Typical) == maxAsked {
			n++
		}
		if n == len(out) && !open() {
			left++
			continue
		}
		out[n].Typical, out[n].Kind = append(out[n].Typical, kind), append(out[n].Kind, place)
	}
	return out, left
}

// short is the first texts of a list that are neither empty nor over limit.
func short(texts []string, limit, most int) []string {
	kept := slices.DeleteFunc(slices.Clone(texts), func(text string) bool { return text == "" || len(text) > limit })
	return kept[:min(len(kept), most)]
}

// List is the platform's answer.
type List struct {
	ReadAt string `json:"read_at"`
	// Month is the newest ended month whose bill is whole, as 2026-11, and nil
	// when there is none.
	Month *string `json:"month"`
	// MonthStatus is final, or provisional while the provider can restate the
	// month.
	MonthStatus *string   `json:"month_status"`
	Readings    []Reading `json:"readings"`
	Typical     []Middle  `json:"typical"`
}

// Provisional is the month status of a bill the provider can still restate.
const Provisional = "provisional"

// Reading is the quantity of one SKU of one resource in the month.
type Reading struct {
	ResourceID string `json:"resource_id"`
	Provider   string `json:"provider"`
	SKUID      string `json:"sku_id"`
	Quantity   string `json:"quantity"`
	Unit       string `json:"unit"`
	// FirstDay is the first day, in the month or the one before it, that the
	// bill holds the resource on.
	FirstDay string `json:"first_day"`
}

// Middle is the middle quantity of a kind over so many resources.
type Middle struct {
	Kind
	Quantity  string `json:"quantity"`
	Unit      string `json:"unit"`
	Resources int    `json:"resources"`
}

var (
	month    = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)
	quantity = regexp.MustCompile(`^(0|[1-9][0-9]{0,29})(\.[0-9]{1,30})?$`)
)

// ParseList reads the answer to a query and holds it to the contract: it
// answers nothing that was not asked.
func ParseList(data []byte, query Query) (List, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var list List
	if err := decoder.Decode(&list); err != nil {
		return List{}, fmt.Errorf("the answer is not a list of readings: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return List{}, errors.New("the answer holds more than a list of readings")
	}
	if _, err := time.Parse(time.RFC3339, list.ReadAt); err != nil || list.Readings == nil || list.Typical == nil {
		return List{}, errors.New("the answer states no readings or no instant it was read at")
	}
	if list.Month == nil {
		if list.MonthStatus != nil || len(list.Readings)+len(list.Typical) > 0 {
			return List{}, errors.New("the answer states no month and holds readings of one")
		}
		return list, nil
	}
	if !month.MatchString(*list.Month) || list.MonthStatus == nil || *list.MonthStatus != "final" && *list.MonthStatus != Provisional {
		return List{}, errors.New("the answer's month is not in the form the contract gives it")
	}
	for n, r := range list.Readings {
		if _, err := time.Parse(time.DateOnly, r.FirstDay); err != nil || !quantity.MatchString(r.Quantity) || r.Unit == "" {
			return List{}, fmt.Errorf("reading %d is not in the form the contract gives it", n+1)
		}
		if !slices.ContainsFunc(query.Resources, func(asked Resource) bool {
			return asked.Provider == r.Provider && slices.Contains(asked.ResourceIDs, r.ResourceID) && slices.Contains(asked.SKUIDs, r.SKUID)
		}) || slices.ContainsFunc(list.Readings[:n], func(earlier Reading) bool {
			return earlier.ResourceID == r.ResourceID && earlier.SKUID == r.SKUID
		}) {
			return List{}, fmt.Errorf("reading %d was not asked for, or is stated twice", n+1)
		}
	}
	for n, m := range list.Typical {
		if !quantity.MatchString(m.Quantity) || m.Unit == "" || m.Resources < fewestAlike {
			return List{}, fmt.Errorf("entry %d of typical is not in the form the contract gives it", n+1)
		}
		if !slices.ContainsFunc(query.Typical, m.equal) || slices.ContainsFunc(list.Typical[:n], func(earlier Middle) bool { return earlier.equal(m.Kind) }) {
			return List{}, fmt.Errorf("entry %d of typical was not asked for, or is stated twice", n+1)
		}
	}
	return list, nil
}

// Of answers the reading of a SKU of a resource, that of a month in which the
// bill holds it from the first day on. part says it began within the month,
// so its quantity is not a month's.
func (l List) Of(r Resource, sku string) (is decimal.Decimal, unit string, part, ok bool) {
	for _, reading := range l.Readings {
		if reading.SKUID == sku && reading.Provider == r.Provider && slices.Contains(r.ResourceIDs, reading.ResourceID) {
			return decimal.MustParse(reading.Quantity), reading.Unit, reading.FirstDay > *l.Month+"-01", true
		}
	}
	return decimal.Decimal{}, "", false, false
}

// OfKind answers the middle quantity of a kind.
func (l List) OfKind(kind Kind) (Middle, bool) {
	n := slices.IndexFunc(l.Typical, func(m Middle) bool { return m.equal(kind) })
	if n < 0 {
		return Middle{}, false
	}
	return l.Typical[n], true
}

// fold reads A to Z as a to z, as the contract compares ids.
func fold(id string) string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, id)
}
