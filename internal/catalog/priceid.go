package catalog

import (
	"regexp"
	"strings"
)

// PriceID is what the id of a unit price states:
// provider:model:region:tier:context:class, and :from-<day> after it on a
// price that takes over from an earlier one of its own.
type PriceID struct {
	Provider, Model, Region, Tier, Context, Class string
	// From is the day the id ends in, as :from-YYYY-MM-DD, and empty on an
	// id that states none.
	From string
}

const priceIDParts = 6

var fromPattern = regexp.MustCompile(`^from-[0-9]{4}-[0-9]{2}-[0-9]{2}$`)

// ReadPriceID reads a unit price's id, false for an id of another shape, such
// as a fallback's or a fee's.
func ReadPriceID(id string) (PriceID, bool) {
	parts := strings.Split(id, ":")
	from := ""
	if len(parts) == priceIDParts+1 && fromPattern.MatchString(parts[priceIDParts]) {
		from, parts = ":"+parts[priceIDParts], parts[:priceIDParts]
	}
	if len(parts) != priceIDParts {
		return PriceID{}, false
	}
	return PriceID{Provider: parts[0], Model: parts[1], Region: parts[2], Tier: parts[3], Context: parts[4], Class: parts[5], From: from}, true
}

// String is the id as a sheet writes it.
func (p PriceID) String() string {
	return strings.Join([]string{p.Provider, p.Model, p.Region, p.Tier, p.Context, p.Class}, ":") + p.From
}
