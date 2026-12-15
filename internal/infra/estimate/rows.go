package estimate

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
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
	// Plan is the plan's bytes, which, with the source and the run, make
	// each row's id.
	Plan []byte
}

// provider is ServiceProviderName of every row: the bundle prices AWS's list
// prices, in USD.
const (
	provider = "AWS"
	currency = "USD"
)

// Rows are the estimate's rows: one for each part priced after the change,
// and one at zero for a resource whose cost the change ends. The first row
// of each resource states its monthly cost before the change and the change,
// and every other row states zero for both, so the rows add up to the
// plan's. The first row of all counts the resources no price matched and the
// parts left out.
func (r *Result) Rows(o RowOptions) []focus.Row {
	digest := sha256.Sum256(o.Plan)
	standIn := strings.Join([]string{o.Source, o.Tags[focus.TagCommitSHA], o.Tags[focus.TagWorkflowRunID], hex.EncodeToString(digest[:]), r.BundleID}, ":")
	type entry struct {
		address string
		part    Priced
		notes   focusfile.Notes
	}
	var entries []entry
	unmatched, leftOut := 0, 0
	for _, resource := range r.Sorted() {
		if resource.Unsupported != "" {
			unmatched++
			continue
		}
		leftOut += len(resource.LeftOut)
		var before, after decimal.Decimal
		for _, p := range resource.Before {
			before = before.Add(p.Cost)
		}
		for _, p := range resource.After {
			after = after.Add(p.Cost)
		}
		parts := resource.After
		if len(parts) == 0 {
			if before.Sign() == 0 {
				continue
			}
			parts = []Priced{ended(resource)}
		}
		for n, part := range parts {
			prior, change := decimal.Decimal{}, decimal.Decimal{}
			if n == 0 {
				prior, change = before, after.Sub(before)
			}
			entries = append(entries, entry{resource.Address, part, focusfile.Notes{Prior: &prior, Change: &change}})
		}
	}
	if len(entries) > 0 {
		entries[0].notes.Resources, entries[0].notes.Unmatched, entries[0].notes.LeftOut = len(r.Resources), unmatched, leftOut
	}
	rows := make([]focus.Row, 0, len(entries))
	for _, e := range entries {
		rows = append(rows, r.row(o, standIn, e.address, e.part, e.notes))
	}
	return rows
}

// ended is the part of a resource whose cost the change ends: nothing, at
// the worst quality of what it cost before.
func ended(resource Resource) Priced {
	part := Priced{Component: "removed", Service: resource.Before[0].Service, Category: resource.Before[0].Category, Region: resource.Before[0].Region}
	for _, before := range resource.Before {
		if before.Quality > part.Quality {
			part.Quality, part.Reasons = before.Quality, before.Reasons
		}
	}
	return part
}

func (r *Result) row(o RowOptions, standIn, address string, part Priced, notes focusfile.Notes) focus.Row {
	notes.Priced = &focusfile.Priced{BundleID: r.BundleID, ManifestSHA256: r.ManifestSHA256, Quality: part.Quality.String()}
	row := focusfile.Estimate{
		Figure: part.Cost, Currency: currency, Start: r.Start, End: r.End,
		Description:    describe(address, notes, part.Reasons),
		BillingAccount: o.BillingAccount, Provider: provider,
		ServiceName: part.Service, ServiceCategory: part.Category,
		SkuID: part.SkuID, SkuMeter: part.Component, SkuPriceID: part.SkuPriceID, Region: part.Region,
		Tags:  focusfile.EstimateTags(o.Source, o.Tags),
		RowID: focus.RowIdentity(standIn+":"+address+":"+part.Component, focus.TokenClass(part.Component)),
	}.Row()
	if part.Unit != "" {
		row.ListUnitPrice, row.ContractedUnitPrice = part.UnitPrice, part.UnitPrice
		row.PricingQuantity, row.ConsumedQuantity = part.Quantity, part.Quantity
		row.PricingUnit, row.ConsumedUnit = part.Unit, part.Unit
	}
	return row
}

// maxAddress bounds the resource address a row names, so the notes after
// it fit in the row contract's 512 characters.
const maxAddress = 256

// describe writes ChargeDescription. Past the row contract's 512
// characters, it drops reasons from the end until it fits, and says how many
// it dropped. No note holds the separator between notes.
func describe(address string, notes focusfile.Notes, reasons []string) string {
	if utf8.RuneCountInString(address) > maxAddress {
		address = string([]rune(address)[:maxAddress-3]) + "..."
	}
	clauses := make([]string, len(reasons))
	for n, reason := range reasons {
		clauses[n] = strings.ReplaceAll(reason, ";", ",")
	}
	for kept := len(clauses); ; kept-- {
		notes.Priced.Reasons = strings.Join(clauses[:kept], ", ")
		if dropped := len(clauses) - kept; dropped > 0 {
			notes.Priced.Reasons = strings.TrimPrefix(notes.Priced.Reasons+fmt.Sprintf(", and %d more", dropped), ", ")
		}
		text := notes.DescribeName(address)
		if utf8.RuneCountInString(text) <= focusfile.MaxText || kept == 0 {
			return text
		}
	}
}
