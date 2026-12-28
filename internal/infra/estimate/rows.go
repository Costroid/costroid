package estimate

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
)

// RowOptions are what the rows carry beside the estimate.
type RowOptions struct {
	// Source is costroid/cost_source on every row.
	Source string
	// Tags are the CI system's join keys.
	Tags           map[string]string
	BillingAccount string
	// Project is the project the plan is of, as focusfile.ProjectName writes
	// it, empty when no one named it. A name is part of each row's id, so two
	// workspaces with the same plan have rows of their own.
	Project string
	// Plan is the plan's bytes, which, with the source and the run, make
	// each row's id.
	Plan []byte
}

// currency is the currency of every row: a price in another is left out.
const currency = "USD"

// The row contract and the tag set the rows follow, as Costroid/costroid-schemas
// publishes them.
const (
	RowContract = "focus-row/v0.14"
	TagSet      = "tags/v0.9"
)

// Rows are the estimate's rows: one for each part priced after the change,
// and one at zero for each SKU that a part leaves, as each part of a resource
// the change removes does. The first row of each resource states its monthly
// cost before the change and the change, and every other row states zero for
// both, so the rows add up to the plan's. Each row's tag states what the change
// does at the row's own SKU. A resource that costs only what its use adds has
// no row, but a plan with no other row gets one at zero for the first of them.
// So does a plan whose every resource is known and costs nothing by itself:
// its estimate is zero, and not one that is missing. A plan with no price has
// no row only when Costroid does not know what one of its resources costs. The
// first row of all counts the resources no price matched, the parts left out,
// and the parts the change adds or changes that have no price. It says what the
// resources with no price after the change cost before it, as they have no row,
// and whether an image that ran before the change was assumed.
func (r *Result) Rows(o RowOptions) []focus.Row {
	digest := sha256.Sum256(o.Plan)
	standIn := strings.Join([]string{o.Source, o.Tags[focus.TagCommitSHA], o.Tags[focus.TagWorkflowRunID], hex.EncodeToString(digest[:]), r.BundleID}, ":")
	if o.Project != "" {
		standIn += ":" + o.Project
	}
	type entry struct {
		address string
		part    Priced
		notes   focusfile.Notes
		// first says that the row is the resource's first, the one that states
		// its change.
		first bool
		// moved is what the change does to the cost at the row's SKU, nil when
		// nobody knows.
		moved *decimal.Decimal
	}
	var entries []entry
	unmatched, leftOut, unpriced, assumedImage := 0, 0, 0, false
	var lost decimal.Decimal
	for _, resource := range r.Sorted() {
		unpriced += len(resource.Unpriced)
		if resource.Unsupported != "" {
			unmatched++
			lost = lost.Sub(resource.OneSided)
			continue
		}
		leftOut += resource.Missed()
		assumedImage = assumedImage || resource.assumedImage() != ""
		var before, after decimal.Decimal
		for _, p := range resource.Before {
			before = before.Add(p.Cost)
		}
		for _, p := range resource.After {
			after = after.Add(p.Cost)
		}
		parts := resource.moves()
		if len(parts) == 0 {
			if before.Sign() == 0 {
				continue
			}
			parts = []moved{{part: ended(resource)}}
		}
		for n, each := range parts {
			prior, change, oneSided := decimal.Decimal{}, decimal.Decimal{}, decimal.Decimal{}
			if n == 0 {
				prior, change, oneSided = before, after.Sub(before), resource.OneSided
			}
			entries = append(entries, entry{resource.Address, each.part, focusfile.Notes{Prior: &prior, Change: &change, OneSided: oneSided}, n == 0, each.by})
		}
	}
	if len(entries) == 0 {
		part, address, ok := r.unused()
		if !ok && r.CostsNothing() {
			part, address, ok = Priced{Component: focusfile.MeterNoCharge}, "", true
			if sorted := r.Sorted(); len(sorted) > 0 {
				address = sorted[0].Address
			}
		}
		if ok {
			prior, change := decimal.Decimal{}, decimal.Decimal{}
			entries = append(entries, entry{address, part, focusfile.Notes{Prior: &prior, Change: &change}, true, nil})
		}
	}
	if len(entries) > 0 {
		entries[0].notes.Resources, entries[0].notes.Unmatched, entries[0].notes.LeftOut = len(r.Resources), unmatched, leftOut
		entries[0].notes.UnpricedChanges, entries[0].notes.AssumedImage = unpriced, assumedImage
		entries[0].notes.LostPrior = lost
		if r.PricesAge > focusfile.StaleWarning {
			entries[0].notes.PricesAge = r.PricesAge
		}
	}
	rows := make([]focus.Row, 0, len(entries))
	for _, e := range entries {
		e.notes.Covers, e.notes.Project = r.Covers, o.Project
		row := r.row(o, standIn, e.address, e.part, e.notes)
		if e.first && e.address != "" {
			row.Tags[focus.TagMonthlyChange] = e.notes.Increase().String()
		}
		if e.moved != nil {
			row.Tags[focus.TagSkuMonthlyChange] = e.moved.String()
		}
		rows = append(rows, row)
	}
	return rows
}

// CostsNothing says that each resource of the plan is known, and that none has
// a charge by itself, before the change or after it.
func (r *Result) CostsNothing() bool {
	return !slices.ContainsFunc(r.Resources, func(resource Resource) bool {
		return resource.Unsupported != "" || resource.ByUse || resource.Missed() > 0 ||
			len(resource.Before)+len(resource.After)+len(resource.unpricedBefore)+len(resource.notPricedBefore) > 0
	})
}

// moved is a part of a resource, and what the change does to the monthly cost
// at the part's SKU, nil when nobody knows.
type moved struct {
	part Priced
	by   *decimal.Decimal
}

// atSku is one part's cost at one SKU.
type atSku struct{ component, sku string }

// moves are the parts priced after the change, then those of the SKUs that a
// part leaves, at zero. The changes add up to the resource's own, over the
// parts with a price on both sides.
func (r Resource) moves() []moved {
	before, after := map[atSku]decimal.Decimal{}, map[atSku]decimal.Decimal{}
	for _, part := range r.Before {
		at := atSku{part.Component, part.SkuID}
		before[at] = before[at].Add(part.Cost)
	}
	var all []moved
	for _, part := range r.After {
		if r.hadNoPrice(part.Component) {
			all = append(all, moved{part: part})
			continue
		}
		// A SKU's cost before the change comes off the first of its rows.
		at := atSku{part.Component, part.SkuID}
		by := part.Cost
		if _, counted := after[at]; !counted {
			by = by.Sub(before[at])
		}
		after[at] = after[at].Add(part.Cost)
		all = append(all, moved{part, &by})
	}
	lost := r.pricedBeforeOnly()
	for _, part := range r.Before {
		at := atSku{part.Component, part.SkuID}
		cost, held := before[at]
		if _, kept := after[at]; kept || !held || cost.Sign() == 0 || slices.Contains(lost, part.Component) {
			continue
		}
		delete(before, at)
		by := decimal.Decimal{}.Sub(cost)
		part.Component = focusfile.LeftMeter(part.Component)
		part.Cost, part.Quantity, part.SpotRead = decimal.Decimal{}, decimal.Decimal{}, time.Time{}
		all = append(all, moved{part, &by})
	}
	return all
}

// ended is the part of a resource that had a cost before the change, and of
// which nobody knows what a part costs after it: nothing, at the worst quality
// of what it cost before.
func ended(resource Resource) Priced {
	first := resource.Before[0]
	part := Priced{Component: "removed", BillIDs: first.BillIDs, Service: first.Service, Category: first.Category, Region: first.Region, Provider: first.Provider}
	for _, before := range resource.Before {
		if before.Quality > part.Quality {
			part.Quality, part.Reasons = before.Quality, before.Reasons
		}
	}
	return part
}

// unused is the part, at zero, of the first resource that costs only what
// its use adds, with its address: it carries the counts of a plan with no
// other row.
func (r *Result) unused() (Priced, string, bool) {
	for _, resource := range r.Sorted() {
		if !resource.ByUse {
			continue
		}
		for _, left := range resource.LeftOut {
			if left.Missing != nil {
				return Priced{
					Component: focusfile.MeterByUse, Service: left.Service, Category: left.Category, Region: left.Region, Provider: left.Provider,
					Reasons: []string{"the resource has no fixed monthly charge, and what its use adds is left out"},
				}, resource.Address, true
			}
		}
	}
	return Priced{}, "", false
}

func (r *Result) row(o RowOptions, standIn, address string, part Priced, notes focusfile.Notes) focus.Row {
	if r.BundleID != "" {
		notes.Priced = &focusfile.Priced{BundleID: r.BundleID, ManifestSHA256: r.ManifestSHA256, Quality: part.Quality.String()}
	}
	if !part.SpotRead.IsZero() {
		notes.SpotRead = part.SpotRead.Format(time.DateOnly)
	}
	row := focusfile.Estimate{
		Figure: part.Cost, Currency: currency, Start: r.Start, End: r.End,
		Description:    describe(address, notes, part.Reasons),
		BillingAccount: o.BillingAccount, Provider: part.Provider,
		ServiceName: part.Service, ServiceCategory: part.Category,
		SkuID: part.SkuID, SkuMeter: part.Component, SkuPriceID: part.SkuPriceID, Region: part.Region,
		Tags:  r.tags(o, address, part),
		RowID: focus.RowIdentity(standIn+":"+address+":"+part.Component, focus.TokenClass(part.Component)),
	}.Row()
	if part.Spot {
		row.PricingCategory = focus.PricingDynamic
	}
	if len(part.BillIDs) == 1 && address != "" && keptPrivate(o.Tags[focus.TagRepoVisibility]) {
		row.ResourceID = &part.BillIDs[0]
	}
	if part.Unit != "" {
		row.ListUnitPrice, row.ContractedUnitPrice = part.UnitPrice, part.UnitPrice
		row.PricingQuantity, row.ConsumedQuantity = part.Quantity, part.Quantity
		row.PricingUnit, row.ConsumedUnit = part.Unit, part.Unit
	}
	return row
}

// keptPrivate says a repository is known to be private or internal. The id of
// a resource on a bill can hold an account number, so no other repository's
// rows state one.
func keptPrivate(visibility string) bool {
	return visibility == focus.VisibilityPrivate || visibility == focus.VisibilityInternal
}

// tags are the row's tags: the estimate's, then the project and the resource
// the row is of, the part's quality and the bundle it was priced from. No tag
// the CI system names replaces one of them.
func (r *Result) tags(o RowOptions, address string, part Priced) map[string]string {
	tags := focusfile.EstimateTags(o.Source, o.Tags)
	if o.Project != "" {
		tags[focus.TagProject] = o.Project
	}
	if address != "" {
		tags[focus.TagResource] = outsideAddress.ReplaceAllLiteralString(shortened(address), "?")
	}
	if r.BundleID == "" {
		// The plan needed no price, so no bundle was built for it.
		return tags
	}
	tags[focus.TagEstimateQuality] = part.Quality.String()
	tags[focus.TagPriceBundle] = r.BundleID + "@sha256:" + r.ManifestSHA256
	return tags
}

// maxAddress bounds the resource address a row names, so the notes after
// it fit in the row contract's 512 characters. A longer address keeps its
// first keptAddress characters, then "...#" and the first 12 hex digits of
// the SHA-256 of the whole address, so two long addresses that share their
// start still name two resources.
const (
	maxAddress  = 256
	keptAddress = 240
)

// RowAddress is the address a row names for a resource, as a note of
// parts left out names it too.
func RowAddress(address string) string { return shortened(address) }

// shortened is the address a row names.
func shortened(address string) string {
	if utf8.RuneCountInString(address) <= maxAddress {
		return address
	}
	return cut(address, keptAddress+digestEnding)
}

// outsideAddress are the characters tags/v0.9 takes in no address. The key of
// an instance can hold any.
var outsideAddress = regexp.MustCompile(`[^A-Za-z0-9 .,:;()'=_/+?#\[\]"-]`)

// digestEnding is the length of "...#" and 12 digits.
const digestEnding = 16

// cut is an address in length characters, the last of them its digest's.
func cut(address string, length int) string {
	if utf8.RuneCountInString(address) <= length {
		return address
	}
	digest := sha256.Sum256([]byte(address))
	return string([]rune(address)[:length-digestEnding]) + "...#" + hex.EncodeToString(digest[:])[:12]
}

// describe writes ChargeDescription. Past the row contract's 512
// characters, it drops reasons from the end until it fits, and says how many
// it dropped, and then cuts the address shorter. No note holds the separator
// between notes.
func describe(address string, notes focusfile.Notes, reasons []string) string {
	whole := address
	address = shortened(address)
	fitting := func() string {
		text := notes.DescribeName(address)
		if past := utf8.RuneCountInString(text) - focusfile.MaxText; past > 0 {
			text = notes.DescribeName(cut(whole, max(utf8.RuneCountInString(address)-past, digestEnding+1)))
		}
		return text
	}
	if notes.Priced == nil {
		return fitting()
	}
	clauses := make([]string, len(reasons))
	for n, reason := range reasons {
		clauses[n] = strings.ReplaceAll(reason, ";", ",")
	}
	for kept := len(clauses); ; kept-- {
		notes.Priced.Reasons = strings.Join(clauses[:kept], ", ")
		switch dropped := len(clauses) - kept; {
		case dropped == 1 && kept == 0:
			notes.Priced.Reasons = "1 reason not shown"
		case dropped > 0 && kept == 0:
			notes.Priced.Reasons = fmt.Sprintf("%d reasons not shown", dropped)
		case dropped > 0:
			notes.Priced.Reasons += fmt.Sprintf(", and %d more", dropped)
		}
		if kept == 0 {
			return fitting()
		}
		if text := notes.DescribeName(address); utf8.RuneCountInString(text) <= focusfile.MaxText {
			return text
		}
	}
}
