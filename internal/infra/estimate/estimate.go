// Package estimate prices a plan's resources a month, from the mappings, the
// usage file and a price bundle the person built.
package estimate

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/azure"
	"github.com/Costroid/costroid/internal/prices/google"
)

// Options are what one estimate reads.
type Options struct {
	Plan     *plan.Plan
	Mappings *mapping.Set
	Usage    *usage.File
	Bundle   *prices.Bundle
	// At is the moment the prices hold at, and its UTC month is the month
	// priced.
	At time.Time

	// instead are the attributes after the change to read of the resources at
	// these addresses in place of the plan's, where another refers to them.
	instead map[string]plan.Object
	// probe, when set, asks one resource which usage keys it reads.
	probe *probe
	// read holds what the mappings answered of the plan's own resources, for
	// Run to ask of none of them twice. Those of one address, as an object
	// and the deposed one it replaces, stand in the order of the plan.
	read map[groupKey][]reading
	// eachAlone, which only a test sets, prices each part as if it were the
	// plan's only one: it compares resources whose addresses, and so their
	// order, are not the same.
	eachAlone bool
}

// Result is a plan's resources, each priced or said not to be.
type Result struct {
	// Start and End are the UTC month priced, End exclusive, and Hours its
	// hours.
	Start, End time.Time
	Hours      int
	// Partial says the plan is not the whole change.
	Partial bool
	// Covers is what the figures hold when that is not every resource: a
	// Covers word of focusfile, and empty otherwise.
	Covers string
	// BundleID and ManifestSHA256 name the prices, and Unsigned, when set,
	// says the bundle's signature was not checked, and why.
	BundleID, ManifestSHA256, Unsigned string
	Resources                          []Resource
	// Early counts the parts left out because the moment priced is before
	// their prices start, and FirstStart is the earliest of those starts.
	Early      int
	FirstStart time.Time
	// PricesFrom is when the oldest of the price lists the plan was priced
	// from was read, and PricesAge the whole days by which that is older than
	// the plan: the plan's timestamp, or the moment priced when it states
	// none. A list its provider has not changed for months still states
	// today's prices on the day it is read.
	PricesFrom time.Time
	PricesAge  int
	// GoogleFrom is when the bundle's oldest Google prices were read, when a
	// part is priced from them, and GoogleAge the whole days by which that is
	// older than the plan. Google states no day its prices were published,
	// and may change a price any day, so their age warns after GoogleStale
	// days.
	GoogleFrom time.Time
	GoogleAge  int
	// GoogleRegions and GoogleServices are the regions and services of the
	// bundle's Google prices, which the command that builds them again names.
	GoogleRegions, GoogleServices []string
	// GoogleWithOthers says the bundle holds other providers' prices beside
	// Google's, as one prices build --for-plan wrote for a plan of several,
	// so the command that builds it again builds them all.
	GoogleWithOthers bool
	// WaitForKey counts the resources not priced because the build set
	// their prices aside for want of a key.
	WaitForKey int

	// asked are the shards the plan's prices were looked up in, by path.
	asked map[string]bool
	// ranks keeps the places in each group rank counts among.
	ranks map[rankKey]places
	// groups keeps what each resource's mapping answers rank_by with.
	groups map[groupKey]rankGroup
	// unfilled says a redacted plan does not tell what one of its resources
	// uses of a price in tiers.
	unfilled bool
	// filled keeps what the plan's other parts fill of the tiers of each
	// part, nil until one asks.
	filled map[shareKey]decimal.Decimal
}

// GoogleStale is the days by which a bundle's Google prices may be older than
// the plan before the estimate warns.
const GoogleStale = 7

// Resource is one resource of the plan.
type Resource struct {
	Address, Type string
	// WrittenAs is the type the plan writes where Type is the one a mapping
	// prices: the Azure type of a resource of the azapi provider, the
	// CloudFormation type of one of a change set, or Pulumi's of one of a preview.
	WrittenAs string
	// Deleted says the change removes the resource.
	Deleted bool
	// Before and After are its parts priced before and after the change.
	Before, After []Priced
	// Unsupported, when set, says why no part of the resource is priced.
	Unsupported string
	// Free, when set, is the provider's page that says the type has no
	// charge of its own. PartOf, when set beside it, is the type of the
	// resource that pays for it.
	Free, PartOf string
	// ByUse says the resource has no fixed monthly charge: every part it
	// has is priced by its use, which no one stated. It is neither
	// unsupported nor a row, and LeftOut names each part with its usage key
	// and its unit price.
	ByUse bool
	// LeftOut are its parts after the change that are not priced: those no
	// price answered, and those its mapping names and does not price yet,
	// such as data transfer.
	LeftOut []LeftOut

	// Unpriced are the parts the change adds or changes that have no price,
	// or a price on one side of it only, by name. An empty name is the whole
	// resource. A part with no price on both sides is not among them, nor is
	// one that waits for its use.
	Unpriced []string
	// OneSided is what the parts with a price on one side only add to the
	// difference of After and Before, though nobody knows what the change
	// does to their cost. Where the whole resource has a price before the
	// change alone, that is all it cost.
	OneSided decimal.Decimal
	// NoPrice are the parts it has after the change that no price answers,
	// whether the change reaches them or not. The month's figure holds none.
	NoPrice []NoPrice

	// unpricedBefore names its parts before the change that no price
	// answered, and notPricedBefore those its mapping does not price.
	unpricedBefore, notPricedBefore []string
	// goneByDefault names its parts before the change that are gone with the
	// defaults of what the change takes out. Nothing says that they do not stay.
	goneByDefault []string
	// usedBefore says one of its parts before the change has a price and waits
	// for its quantity.
	usedBefore bool

	// FromBill are the quantities after the change that come from a bill, as
	// the usage file holds them.
	FromBill []FromBill
}

// NoPrice is a part of a resource with no price after the change. No name is
// the whole resource.
type NoPrice struct {
	Part string
	// HadPrice says that the part had a price before the change.
	HadPrice bool
	// Key is the usage key that no one gave and that decides its price, the first
	// one of a whole resource. It is empty where no key does.
	Key string
}

// lackPrices finds the parts that a month after the change has and that no
// price answers. A part charged only for its use is not among them, unless it
// had a price before the change.
func (r *Resource) lackPrices() {
	if r.Deleted {
		return
	}
	if r.Unsupported != "" {
		if had := len(r.Before) > 0; had || !r.waits() {
			whole := NoPrice{HadPrice: had}
			for _, left := range r.LeftOut {
				whole.Key = cmp.Or(whole.Key, left.PickedBy)
			}
			r.NoPrice = []NoPrice{whole}
		}
		return
	}
	for _, left := range r.LeftOut {
		if left.Elsewhere || left.Note {
			continue
		}
		names := left.names()
		had := len(r.goneInto(left)) > 0 || slices.ContainsFunc(r.Before, func(part Priced) bool { return slices.Contains(names, part.Component) })
		of := NoPrice{Part: partsInWords(names), HadPrice: had, Key: left.PickedBy}
		if (had || !left.ByUse) && !slices.Contains(r.NoPrice, of) {
			r.NoPrice = append(r.NoPrice, of)
		}
	}
}

// waits says that all a resource leaves out is charged for its use.
func (r Resource) waits() bool {
	return len(r.LeftOut) > 0 && !slices.ContainsFunc(r.LeftOut, func(left LeftOut) bool { return !left.ByUse && !left.Note && !left.Elsewhere })
}

// compare finds the parts whose cost the change moves by an amount no price
// tells. A resource or a part that is not there on one side costs nothing
// there, which is known.
func (r *Resource) compare(creates bool) {
	if r.Deleted {
		return
	}
	if r.Unsupported != "" {
		// Nothing of it is priced after the change. Where nothing was
		// before it either, no figure moves, and one that only waits for
		// its use is new as a matter of course.
		if creates && !r.waits() || len(r.Before) > 0 {
			r.Unpriced = []string{""}
		}
		for _, part := range r.Before {
			r.OneSided = r.OneSided.Sub(part.Cost)
		}
		return
	}
	add := func(name string) {
		if !slices.Contains(r.Unpriced, name) {
			r.Unpriced = append(r.Unpriced, name)
		}
	}
	for _, part := range r.After {
		if r.hadNoPrice(part.Component) {
			add(part.Component)
			r.OneSided = r.OneSided.Add(part.Cost)
		}
	}
	for _, left := range r.LeftOut {
		names, gone := r.lost(left), r.goneInto(left)
		if len(names)+len(gone) == 0 {
			continue
		}
		before := false
		for _, part := range r.Before {
			if slices.Contains(names, part.Component) || slices.Contains(gone, part.Component) {
				before = true
				r.OneSided = r.OneSided.Sub(part.Cost)
			}
		}
		if len(names) == 0 {
			names = left.names()
		}
		if before || !left.ByUse {
			add(partsInWords(names))
		}
	}
}

// goneInto names the parts with a price before the change and none after it
// whose place the entry of LeftOut takes, as a machine type with no price takes
// that of the vCPUs of the type before it.
func (r Resource) goneInto(left LeftOut) []string {
	return slices.DeleteFunc(slices.Clone(left.InsteadOf), func(name string) bool {
		is := func(part Priced) bool { return part.Component == name }
		return !slices.ContainsFunc(r.Before, is) || slices.ContainsFunc(r.After, is)
	})
}

// lost names the parts an entry of LeftOut stands for that have no price after
// the change, and that the resource either had at a price before it or did not
// have at all.
func (r Resource) lost(left LeftOut) []string {
	if left.Elsewhere || left.Note {
		return nil
	}
	return slices.DeleteFunc(left.names(), r.hadNoPrice)
}

// pricedBeforeOnly names the parts with a price before the change and none
// after it, though they are still there.
func (r Resource) pricedBeforeOnly() []string {
	if r.Deleted {
		return nil
	}
	var names []string
	for _, left := range r.LeftOut {
		names = append(append(names, r.lost(left)...), r.goneInto(left)...)
	}
	return names
}

// Missed counts the parts left out of the resource's figure, leaving aside
// those another resource of the plan prices and the notes.
func (r Resource) Missed() int {
	n := 0
	for _, left := range r.LeftOut {
		if !left.Elsewhere && !left.Note {
			n++
		}
	}
	return n
}

// hadNoPrice says the resource had the part before the change, with no price.
func (r Resource) hadNoPrice(part string) bool {
	return slices.Contains(r.unpricedBefore, part) || slices.Contains(r.notPricedBefore, part)
}

// PricedAfterOnly names the parts with a price after the change and none
// before it.
func (r Resource) PricedAfterOnly() []string {
	var names []string
	for _, part := range r.After {
		if !r.Deleted && r.hadNoPrice(part.Component) && !slices.Contains(names, part.Component) {
			names = append(names, part.Component)
		}
	}
	return names
}

// partsInWords names the parts one value decides on in a few words, no longer
// than the name of a part can be.
func partsInWords(names []string) string {
	switch len(names) {
	case 1:
		return names[0]
	case 2:
		if both := names[0] + " and " + names[1]; len(both) <= focusfile.MaxPartName {
			return both
		}
		return names[0] + " and 1 more part"
	}
	return fmt.Sprintf("%s and %d more parts", names[0], len(names)-1)
}

// leaveUndecided leaves out a part that may be there, for a reason that names
// the value that decides. The parts one value decides on share an entry.
func (r *Resource) leaveUndecided(component, reason string) {
	n := slices.IndexFunc(r.LeftOut, func(left LeftOut) bool { return left.Parts != nil && left.Reason == reason })
	if n < 0 {
		r.LeftOut = append(r.LeftOut, LeftOut{Component: component, Parts: []string{component}, Reason: reason})
		return
	}
	left := &r.LeftOut[n]
	if !slices.Contains(left.Parts, component) {
		left.Parts = append(left.Parts, component)
		last := len(left.Parts) - 1
		left.Component = strings.Join(left.Parts[:last], ", ") + " and " + left.Parts[last]
	}
}

// lose says of a part the resource had before the change that it is gone with
// the defaults of what the change takes out. The first part that stays says
// it, since the resource's figure rests on them, or else a note does.
func (r *Resource) lose(gone mapping.Part) {
	component := []string{gone.Component}
	if !r.held(component) || holds(*r, component) {
		return
	}
	r.goneByDefault = append(r.goneByDefault, gone.Component)
	switch {
	case len(r.After) == 0:
		r.LeftOut = append(r.LeftOut, LeftOut{Component: gone.Component, Reason: strings.Join(gone.Reasons, "; "), Note: true})
	default:
		first := &r.After[0]
		first.Quality = max(first.Quality, gone.Quality)
		for _, reason := range gone.Reasons {
			if !slices.Contains(first.Reasons, reason) {
				first.Reasons = append(slices.Clip(first.Reasons), reason)
			}
		}
	}
}

// FromBill is a usage key whose value the usage file has from a bill.
type FromBill struct {
	Key string
	// Month is the billed month, as 2026-11.
	Month string
	// Similar is of how many other resources the value is the middle one, 0
	// for the resource's own.
	Similar int
}

// Priced is one part of a resource's cost, priced.
type Priced struct {
	Component, Service, Category, Region string
	SkuID, SkuPriceID, Unit              string
	// BillIDs are the ids the bill charges the part under, none when they are
	// not known. It has several where the bill divides the part, as between the
	// nodes of a cache.
	BillIDs []string
	// Provider is the price's ServiceProviderName.
	Provider                  string
	UnitPrice, Quantity, Cost decimal.Decimal
	Quality                   mapping.Quality
	Reasons                   []string
	// AssumedImage is the part's of the mapping.
	AssumedImage string
	// Spot says the price is a Spot price, which the provider may change on
	// any day, and SpotRead when the oldest prices of that provider were read,
	// zero when the bundle does not say.
	Spot     bool
	SpotRead time.Time

	// sensitive says the plan marks a value the part reads as sensitive.
	sensitive bool
	// eachProject is eachProject of the price's row.
	eachProject bool
}

// LeftOut is a part of a resource's cost left out of the total.
type LeftOut struct {
	Component string
	// Parts, when set, are the parts the entry stands for, which Component
	// lists: those that one value not known until apply decides on.
	Parts []string
	// Provider, Service, Category and Region are the part's, when its price
	// was found and only its quantity is missing.
	Provider, Service, Category, Region string
	// Reason says why. A part whose quantity no one gave states its unit
	// price, as "USD 0.045 per unit GB", so the person can weigh it.
	Reason string
	// Missing, for a part whose quantity no one gave, is the usage key that
	// would give it and the part's unit price.
	Missing *Missing
	// PickedBy is the usage key that no one gave and that decides the part's
	// price, empty where no key does.
	PickedBy string
	// ByUse says the part is charged for its use, which the plan does not
	// state, so a resource the change adds has it as a matter of course.
	ByUse bool
	// Elsewhere says another resource of the plan prices the part, as the
	// node group prices the nodes of its node template.
	Elsewhere bool
	// Note says the entry is no part of the cost but a fact about the price
	// shown, as a discount the provider may give and the estimate does not
	// take off. It is not counted as left out.
	Note bool
	// On is the address of the resource that prices a part priced
	// elsewhere, when the mapping and the plan tell it.
	On string
	// InsteadOf names the components the part takes the place of, when the
	// mapping tells them.
	InsteadOf []string

	// starts is when the part's price starts, when the moment priced is
	// before it.
	starts time.Time
}

// names are the names of the parts the entry stands for, in a list of the
// caller's own.
func (l LeftOut) names() []string {
	if l.Parts == nil {
		return []string{l.Component}
	}
	return slices.Clone(l.Parts)
}

// Missing is a part's usage key and its price, when the part was left out
// for want of the key's value.
type Missing struct {
	Key, Currency, Unit string
	UnitPrice           decimal.Decimal
}

// providers maps a plan's provider source to the price bundle's provider.
// Google's beta provider prices as its provider does: it is the same
// provider with more attributes.
var providers = map[string]string{"hashicorp/aws": "aws", azurerm: "azure", "hashicorp/google": "google", "hashicorp/google-beta": "google"}

// azurerm is the provider whose types the mappings of Azure price.
const azurerm = "hashicorp/azurerm"

// local are the providers that make nothing at a provider that bills: values,
// files and waits on the machine that applies the plan. No change to one of
// their resources is a change of cost.
var local = []string{
	"azure/modtm", "builtin/terraform", "hashicorp/archive", "hashicorp/cloudinit", "hashicorp/external",
	"hashicorp/http", "hashicorp/local", "hashicorp/null", "hashicorp/random", "hashicorp/time", "hashicorp/tls",
}

// covers is what an estimate of the plan holds when that is not every
// resource.
func covers(p *plan.Plan) string {
	switch {
	case p.Partial:
		return focusfile.CoversPart
	case p.Stacks != nil && !p.Stacks.Whole(), p.Preview != nil && p.Preview.Unlisted > 0:
		return focusfile.CoversChanges
	}
	return ""
}

// Run prices every resource of the plan.
func Run(o Options) (*Result, error) {
	start, end := monthOf(o.At)
	r := &Result{
		Start: start, End: end, Hours: int(end.Sub(start) / time.Hour), Partial: o.Plan.Partial,
		Covers:   covers(o.Plan),
		BundleID: o.Bundle.Manifest.BundleID, ManifestSHA256: o.Bundle.ManifestSHA256,
	}
	switch {
	case !o.Bundle.Signed():
		r.Unsigned = "the prices come from an unsigned bundle"
	case !o.Bundle.Checked:
		r.Unsigned = "the prices come from a bundle whose signature was not checked: no trust key was named"
	}
	google := false
	whole := o
	if !o.eachAlone {
		whole.read = map[groupKey][]reading{}
		r.filled = r.fill(whole)
	}
	for _, resource := range o.Plan.Resources {
		priced, err := r.price(whole, resource)
		if err != nil {
			return nil, err
		}
		r.Resources = append(r.Resources, priced)
		google = google || providers[resource.Provider] == "google" && len(priced.Before)+len(priced.After) > 0
	}
	planned := cmp.Or(o.Plan.Timestamp, o.At)
	r.PricesFrom = pricesFrom(o.Bundle.Manifest, r.asked)
	if !r.PricesFrom.IsZero() && planned.After(r.PricesFrom) {
		r.PricesAge = int(planned.Sub(r.PricesFrom) / (24 * time.Hour))
	}
	if google {
		r.GoogleFrom, r.GoogleRegions, r.GoogleServices = readOf(o.Bundle.Manifest, "google")
		r.GoogleWithOthers = strings.Contains(o.Bundle.Manifest.Request.Provider, ",")
		if !r.GoogleFrom.IsZero() && planned.After(r.GoogleFrom) {
			r.GoogleAge = int(planned.Sub(r.GoogleFrom) / (24 * time.Hour))
		}
	}
	return r, nil
}

// monthOf answers the UTC month a moment is in, its end exclusive.
func monthOf(at time.Time) (start, end time.Time) {
	start = time.Date(at.UTC().Year(), at.UTC().Month(), 1, 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 1, 0)
}

// isOf says the entry leaves out the component, by itself or among others.
func (l LeftOut) isOf(component string) bool {
	return l.Component == component || slices.Contains(l.Parts, component)
}

// freeOf says whether a resource is of a type with no charge of its own, and
// what turns a charge on for it, empty when nothing does. A resource with such
// a charge, before the change or after it, or with one that waits for the
// apply, is not free when a mapping prices its type.
func freeOf(p *plan.Plan, mappings *mapping.Set, resource plan.Resource) (free mapping.Free, charged string, ok bool) {
	if resource.Provider == plan.Azapi && resource.Azure != nil && resource.Azure.Type != resource.Type {
		return changesNoPrice(mappings, resource)
	}
	if free, ok = mappings.Free(resource.Provider, resource.Type); !ok {
		return free, "", false
	}
	waits, was := "", ""
	if !resource.Creates() {
		was = free.Charged(resource.Before)
		charged = was
	}
	if !resource.Deletes() {
		charged = free.Charged(resource.After)
		waits = free.Waits(resource.After, func(path string) bool { return p.Refers(resource, path) })
	}
	if _, mapped := mappings.Lookup(resource.Provider, resource.Type); mapped && (was != "" || charged != "" || waits != "") {
		return free, "", false
	}
	switch {
	case charged != "":
		charged += ", which has a charge Costroid does not price yet"
	case waits != "":
		charged = waits + " can turn a charge on, and is not known until apply"
	}
	return free, charged, true
}

// costs says a resource is there on one side of the change and may cost
// something. One of a type that only an attribute turns a charge on for costs
// nothing on a side that does not have it.
func (o Options) costs(resource plan.Resource, after bool) bool {
	object, there := sideOf(resource, after)
	free, listed := o.Mappings.Free(resource.Provider, resource.Type)
	if !there || !listed || free.Always() || free.Charged(object) != "" {
		return there
	}
	return after && free.Waits(object, func(path string) bool { return o.Plan.Refers(resource, path) }) != ""
}

// turnedOff are the parts a resource had before a change that takes out what
// turned its charge on, none when it takes nothing out.
func (o Options) turnedOff(resource plan.Resource, before []Priced) []mapping.Part {
	free, _ := o.Mappings.Free(resource.Provider, resource.Type)
	path := free.TakenOut(resource.After)
	if path == "" {
		return nil
	}
	parts := make([]mapping.Part, len(before))
	for n, part := range before {
		parts[n] = mapping.Part{Component: part.Component, Quality: mapping.DefaultedAttribute, Reasons: []string{mapping.IsTakenOut(path)}}
	}
	return parts
}

// changesNoPrice is freeOf for a resource of the azapi provider that changes
// one something else makes. It has no charge of its own when it sets nothing
// that a price of the other's type reads, or when that type is free, and when
// it only asks for something.
func changesNoPrice(mappings *mapping.Set, resource plan.Resource) (free mapping.Free, charged string, ok bool) {
	of := resource.Azure
	if of.Asks {
		free, ok = mappings.Free(resource.Provider, resource.Type)
		return free, "", ok
	}
	free, ok = mappings.Free(azurerm, of.As)
	if !ok {
		free, ok = mappings.Free(resource.Provider, of.Type)
	}
	if ok {
		return free, "", len(of.Sets) == 0 && !of.Acts
	}
	free, _ = mappings.Free(resource.Provider, resource.Type)
	free.PartOf = of.As
	_, mapped := mappings.Lookup(azurerm, of.As)
	return free, "", mapped && len(of.Sets) == 0 && !of.Acts
}

// readBody adds the parts of a body that no mapping reads, and names an
// attribute that waits, or is not set, by its property of the body.
func (r *Resource) readBody(of *plan.Body) {
	for i, left := range r.LeftOut {
		attribute, rest, _ := strings.Cut(left.Reason, " ")
		if property := of.Property(attribute); property != "" && strings.HasPrefix(rest, "is not ") {
			r.LeftOut[i].Reason = property + " " + rest
		}
	}
	for _, part := range of.UnreadBefore {
		r.notPricedBefore = append(r.notPricedBefore, part.Name)
	}
	for _, part := range of.UnreadAfter {
		r.LeftOut = append(r.LeftOut, LeftOut{Component: part.Name, Reason: part.Reason})
	}
	r.note(of.Notes)
}

// note adds facts about the change that no attribute states.
func (r *Resource) note(notes []plan.Part) {
	for _, note := range notes {
		r.LeftOut = append(r.LeftOut, LeftOut{Component: note.Name, Reason: note.Reason, Note: true})
	}
}

// assumedImage is why the image that ran before the change was taken to be like
// the one after it, empty where it was not, and where the resource has no price
// after the change to set beside the one before.
func (r *Resource) assumedImage() string {
	if len(r.After) == 0 {
		return ""
	}
	for _, part := range r.Before {
		if part.AssumedImage != "" {
			return part.AssumedImage
		}
	}
	return ""
}

// noteImage says that of the resource. The parts after the change read their own
// image, so without it a move from Linux to Windows would read as no change.
func (r *Resource) noteImage() {
	if why := r.assumedImage(); why != "" {
		r.note([]plan.Part{{Name: "the image before the change", Reason: strings.ToUpper(why[:1]) + why[1:] +
			". Where the two images differ in their operating system, their software or their root volume, the monthly change does not hold that difference."}})
	}
}

// assume says of the parts priced after the change what their attributes take
// for granted.
func (r *Resource) assume(clauses []string) {
	for n := range r.After {
		if len(clauses) == 0 {
			return
		}
		part := &r.After[n]
		part.Quality = max(part.Quality, mapping.DefaultedAttribute)
		part.Reasons = slices.Concat(part.Reasons, clauses)
	}
}

func (r *Result) price(o Options, resource plan.Resource) (Resource, error) {
	out, err := r.sides(o, resource)
	if err == nil && !slices.Contains(local, resource.Provider) {
		out.compare(resource.Creates())
		out.lackPrices()
	}
	out.reword(o.words(resource))
	return out, err
}

// words gives a sentence about the resource the words of the tool that names
// it: Azure's for one of azapi or of a what-if, CloudFormation's for one of a
// change set, and Pulumi's for one of a preview. No apply follows any of the
// last three.
func (o Options) words(resource plan.Resource) func(string) string {
	return func(sentence string) string {
		sentence = resource.Words(sentence)
		if o.Plan.WhatIf != nil {
			sentence = bodied.ReplaceAllString(sentence, "$1")
		}
		switch {
		case o.Plan.Preview != nil:
			sentence = updated.Replace(sentence)
		case o.Plan.WhatIf != nil || resource.CloudFormation != nil || resource.Kubernetes != nil:
			sentence = deployed.Replace(sentence)
		}
		return sentence
	}
}

// UsageOf is what an entry of the usage file can name the resource by.
func UsageOf(resource plan.Resource) usage.Of {
	return usage.Of{Address: resource.Address, Type: resource.Type, Written: resource.WrittenAs(), Replaced: resource.Replaced()}
}

var (
	// deployed names what a what-if and a change set are followed by: a
	// deployment, where a plan of Terraform is followed by an apply.
	deployed = strings.NewReplacer("until the apply", "until the deployment", "until apply", "until the deployment")
	// updated names what a preview is followed by, which Pulumi calls an update.
	updated = strings.NewReplacer("until the apply", "until the update", "until apply", "until the update")
	// bodied is a property as azapi writes it. Bicep has no body above it.
	bodied = regexp.MustCompile(`\bbody\.([a-z])`)
)

// reword gives each sentence about the resource other words.
func (r *Resource) reword(words func(string) string) {
	r.Unsupported, r.PartOf = words(r.Unsupported), words(r.PartOf)
	for n := range r.LeftOut {
		r.LeftOut[n].Reason = words(r.LeftOut[n].Reason)
	}
	for _, side := range [][]Priced{r.Before, r.After} {
		for _, part := range side {
			for n := range part.Reasons {
				part.Reasons[n] = words(part.Reasons[n])
			}
		}
	}
}

// readable answers the mapping that prices the resource and its provider's name,
// or no mapping, once it has said on out why none does.
func (o Options) readable(resource plan.Resource, out *Resource) (*mapping.Mapping, string) {
	m, mapped := o.Mappings.Lookup(resource.Provider, resource.Type)
	provider, known := providers[resource.Provider]
	untold := resource.Untold
	if of := resource.Body(); of != nil {
		untold = cmp.Or(untold, of.UntoldAfter, of.UntoldBefore)
	}
	var free mapping.Free
	var charged string
	var isFree bool
	missed := o.Plan.Missed(func() { free, charged, isFree = freeOf(o.Plan, o.Mappings, resource) })
	switch {
	case untold != "" && isFree && (!free.Always() || resource.IsStack()) || resource.Untold != "" && !isFree:
		out.Unsupported = untold
	case isFree && missed != "" && !free.Always():
		out.Unsupported = missed
	case isFree && charged != "":
		out.Unsupported = charged
	case isFree:
		out.Free, out.PartOf = free.Source.URL, free.PartOf
	case o.Mappings.Named(resource.Provider, resource.Type) != "":
		out.Unsupported = o.Mappings.Named(resource.Provider, resource.Type)
	case !mapped || !known:
		out.Unsupported = fmt.Sprintf("no mapping prices %s of %s yet", resource.Type, resource.Provider)
		if of := resource.Azure; of != nil && of.Type != resource.Type {
			does := "changes"
			if len(of.Sets) > 0 {
				does = "sets " + strings.Join(of.Sets, ", ") + " of"
			}
			out.Unsupported = fmt.Sprintf("it %s a %s, and no mapping prices what %s changes yet", does, of.Type, resource.Type)
		}
	case untold != "":
		out.Unsupported = untold
	default:
		return m, provider
	}
	return nil, ""
}

// reading is what the mapping of a resource answers of one side of it, and the
// quantities it read that are of a bill.
type reading struct {
	parts    []mapping.Part
	fromBill []FromBill
}

// sideOf is a resource on one side of the change, unless it has none there.
func sideOf(resource plan.Resource, after bool) (plan.Object, bool) {
	if after {
		return resource.After, !resource.Deletes()
	}
	return resource.Before, !resource.Creates()
}

// asks is what the mapping reads of the resource on one side of the change. It
// keeps in noted each quantity of a bill that the mapping asks for.
func (r *Result) asks(o Options, m *mapping.Mapping, provider string, resource plan.Resource, after bool, noted *[]FromBill) mapping.Input {
	in := r.reads(o, m, provider, resource, after)
	if o.probe != nil && o.probe.before != after {
		in.Usage, in.Asked = o.probe.usage(in.Usage), func(ask mapping.Ask) { hear(o.probe.asked, ask) }
	}
	if after && o.probe == nil {
		in.Usage = noting(in.Usage, noted)
	}
	return in
}

// reads is asks with the usage as the file states it.
func (r *Result) reads(o Options, m *mapping.Mapping, provider string, resource plan.Resource, after bool) mapping.Input {
	p, now := o.Plan, resource
	if !after {
		p, resource = p.Stood(resource)
	}
	in := inPlace(p, o.Usage, resource, resource.After, r.Hours, o.At)
	if !after {
		in.MachineImage = r.imageReplaced(o, m, provider, now, in.MachineImage)
	}
	if after && resource.LeftBehind {
		// It goes on with what it was made from, which the change may take away.
		stood, was := p.Stood(resource)
		in = inPlace(stood, o.Usage, was, was.After, r.Hours, o.At)
	}
	if after && len(o.instead) > 0 {
		in.Referenced = o.referencedInstead(resource, in.Referenced)
	}
	group := func(of plan.Resource, object plan.Object) string {
		if other, mapped := o.Mappings.Lookup(of.Provider, of.Type); mapped && of.Type != resource.Type {
			return r.rankGroup(o, p, other, of, object, after)
		}
		return r.rankGroup(o, p, m, of, object, after)
	}
	among := in.Region
	if m.OnePlace() {
		among = everywhere
	}
	in.RankMissed = p.Missed(func() { in.Rank, in.First = r.rank(p, resource, among, after, "", group, m.RankWith...) })
	in.RankAmong = func(name string) (int, string) { return r.rank(p, resource, among, after, name, group, m.RankWith...) }
	in.HasLocalZone = func(region string) bool { return hasLocalZone(o.Bundle, provider, region) }
	in.SkuAttr = func(part mapping.Part, column string) (string, error) {
		return skuAttr(o, provider, part, column)
	}
	return in
}

// imageReplaced is stood, which answers the machine images of what stood before
// the change, but for an image it only takes to be like the one the plan read
// where the resource stays on it. That one was not replaced, so the plan tells
// as little of it before the change as it does after it.
func (r *Result) imageReplaced(o Options, m *mapping.Mapping, provider string, resource plan.Resource, stood func(string) (plan.MachineImage, bool)) func(string) (plan.MachineImage, bool) {
	// used are the images it runs from after the change.
	used := sync.OnceValue(func() map[string]bool {
		ids := map[string]bool{}
		if resource.Deletes() {
			return ids
		}
		in := r.reads(o, m, provider, resource, true)
		read := in.MachineImage
		in.MachineImage = func(id string) (plan.MachineImage, bool) {
			ids[id] = true
			return read(id)
		}
		// What fails here fails again where the resource is priced after the
		// change, and is told there.
		_, _ = m.Evaluate(in)
		return ids
	})
	return func(id string) (plan.MachineImage, bool) {
		image, ok := stood(id)
		if ok && image.Assumed != "" && used()[id] {
			return plan.MachineImage{}, false
		}
		return image, ok
	}
}

// kept takes what fill read of the resource out of o.read, where Run set it.
func (o Options) kept(resource plan.Resource, after bool) (reading, bool) {
	key := groupKey{resource.Address, after}
	of := o.read[key]
	if len(of) == 0 {
		return reading{}, false
	}
	o.read[key] = of[1:]
	return of[0], true
}

// sides prices the resource before the change and after it.
func (r *Result) sides(o Options, resource plan.Resource) (Resource, error) {
	out := Resource{Address: resource.Address, Type: resource.Type, WrittenAs: resource.WrittenAs(), Deleted: resource.Deletes()}
	m, provider := o.readable(resource, &out)
	if m == nil {
		// What stays of it is billed, though it has no charge of its own.
		out.note(resource.Notes)
		return out, nil
	}
	// refused says a part after the change has no price for a reason other
	// than a quantity no one gave.
	refused, byUse, noRegion := false, false, ""
	var gone []mapping.Part
	// untold are the parts of a resource the change removes that cost something
	// no price tells.
	var untold []string
	sides := []struct {
		into  *[]Priced
		after bool
	}{{&out.Before, false}, {&out.After, true}}
	for _, side := range sides {
		if !o.costs(resource, side.after) {
			if side.after {
				gone = append(gone, o.turnedOff(resource, out.Before)...)
			}
			continue
		}
		read, found := o.kept(resource, side.after)
		in := r.asks(o, m, provider, resource, side.after, &read.fromBill)
		if !found {
			var err error
			if read.parts, err = m.Evaluate(in); err != nil {
				return Resource{}, err
			}
		}
		noRegion = cmp.Or(noRegion, in.NoRegion)
		parts := mapping.InTiers(read.parts, func(shares string) decimal.Decimal {
			return r.past(o, shareKey{resource.Address, shares, side.after})
		})
		for _, part := range parts {
			if part.Undecided && side.after {
				out.leaveUndecided(part.Component, part.Unsupported)
				continue
			}
			if part.Gone {
				gone = append(gone, part)
				continue
			}
			priced, left := r.lookup(o, provider, part.Location, part)
			switch {
			case left != nil && side.after:
				out.LeftOut = append(out.LeftOut, *left)
				refused = refused || left.Missing == nil
				if !left.starts.IsZero() {
					r.Early++
					if r.FirstStart.IsZero() || left.starts.Before(r.FirstStart) {
						r.FirstStart = left.starts
					}
				}
			case left != nil:
				out.unpricedBefore = append(out.unpricedBefore, left.Component)
				out.usedBefore = out.usedBefore || left.Missing != nil
				if out.Deleted && !left.ByUse && !slices.Contains(untold, left.Component) {
					untold = append(untold, left.Component)
				}
				if o.probe != nil {
					o.probe.left = append(o.probe.left, *left)
				}
			case priced.Quantity.Sign() == 0:
				// A part of no quantity costs nothing and is no row; a
				// price of zero, as AWS states for an instance on a
				// Dedicated Host, is one.
				if len(part.TakenOut) > 0 {
					gone = append(gone, part)
				}
			default:
				*side.into = append(*side.into, priced)
				if side.after && part.Shares != "" {
					out.noteSteps(provider, priced, r.unfilled)
				}
			}
		}
		// The parts the mapping names and does not price are left out too,
		// each with its reason, so the person sees every one.
		unpriced, err := m.Unpriced(in)
		if err != nil {
			return Resource{}, err
		}
		if !side.after {
			for _, u := range unpriced {
				if !u.Elsewhere && !u.Note {
					out.notPricedBefore = append(out.notPricedBefore, u.Name)
					for _, name := range u.InsteadOf {
						if !slices.ContainsFunc(out.Before, func(part Priced) bool { return part.Component == name }) {
							out.notPricedBefore = append(out.notPricedBefore, name)
						}
					}
				}
			}
		}
		if side.after {
			for _, u := range unpriced {
				if u.Undecided {
					out.leaveUndecided(u.Name, u.Reason)
					continue
				}
				out.LeftOut = append(out.LeftOut, LeftOut{Component: u.Name, Reason: u.Reason, ByUse: u.ByUse, Elsewhere: u.Elsewhere, Note: u.Note, On: u.On, InsteadOf: u.InsteadOf})
			}
			if byUse, err = m.OnlyByUse(in); err != nil {
				return Resource{}, err
			}
			out.FromBill = read.fromBill
		}
	}
	for _, part := range gone {
		out.lose(part)
	}
	for _, again := range resource.Again {
		left := LeftOut{Component: again.Name, Reason: again.Reason}
		for _, part := range out.Before {
			if part.Component == again.Name || strings.HasPrefix(part.Component, again.Name+" ") {
				left.Parts = append(left.Parts, part.Component)
			}
		}
		out.LeftOut = append(out.LeftOut, left)
	}
	if of := resource.Body(); of != nil {
		out.readBody(of)
	}
	out.note(resource.Notes)
	out.noteImage()
	if of := resource.Kubernetes; of != nil {
		out.assume(of.Assumed)
	}
	if len(untold) > 0 && len(out.Before) == 0 {
		out.LeftOut = append(out.LeftOut, LeftOut{Component: "what it cost", Note: true, Reason: fmt.Sprintf(
			"The change removes it, and what it cost before is not known for %s. The month before the change leaves that out.", partsInWords(untold))})
	}
	// A resource whose cost another resource prices, as a node template
	// whose nodes its node group prices, is not unsupported though it has
	// no row of its own.
	// A note is no part of the cost, so it neither makes a resource
	// unsupported nor stands among the reasons.
	elsewhere := slices.ContainsFunc(out.LeftOut, func(left LeftOut) bool { return left.Elsewhere })
	// A resource with no fixed charge, whose every price was found, costs
	// nothing until it is used.
	out.ByUse = byUse && len(out.After) == 0 && !refused && !elsewhere &&
		slices.ContainsFunc(out.LeftOut, func(left LeftOut) bool { return left.Missing != nil })
	if !resource.Deletes() && len(out.After) == 0 && out.Missed() > 0 && !elsewhere && !out.ByUse {
		var reasons []string
		for _, left := range out.LeftOut {
			if left.Note {
				continue
			}
			// A reason that ends a sentence loses its full stop here, so
			// the list does not read ".;".
			reasons = append(reasons, left.Component+": "+strings.TrimSuffix(left.Reason, "."))
		}
		out.Unsupported = strings.Join(reasons, "; ")
		if noRegion != "" && slices.ContainsFunc(out.LeftOut, func(left LeftOut) bool { return left.Reason == noRegion }) {
			out.Unsupported, out.LeftOut = noRegion, nil
		}
		// Prices set aside for want of a key are the one cause the person
		// can act on, so the resource names it alone.
		if slices.ContainsFunc(out.LeftOut, func(left LeftOut) bool { return !left.Note && left.Reason == google.NeedsKey }) {
			out.Unsupported = google.NeedsKey
			r.WaitForKey++
		}
	}
	return out, nil
}

// noting answers what file does and keeps in noted each quantity that is of a
// bill.
func noting(file func(string) (mapping.Value, bool), noted *[]FromBill) func(string) (mapping.Value, bool) {
	return func(key string) (mapping.Value, bool) {
		value, ok := file(key)
		if ok && value.Month != "" && !slices.ContainsFunc(*noted, func(q FromBill) bool { return q.Key == key }) {
			*noted = append(*noted, FromBill{Key: key, Month: value.Month, Similar: value.Similar})
		}
		return value, ok
	}
}

// inPlace is input for a resource in the region of regionOf. One whose region
// the plan does not tell keeps the parts that have a price for the whole world,
// as a secret or a global address.
func inPlace(p *plan.Plan, u *usage.File, resource plan.Resource, object plan.Object, hours int, at time.Time) mapping.Input {
	region, err := regionOf(p, resource, object)
	in := input(p, u, resource, object, region, hours, at)
	if err != nil {
		in.NoRegion = err.Error()
	}
	return in
}

// input is what a mapping reads of a resource as it is in p, but for whether
// the prices hold a Local Zone, which the caller answers. What it was before
// the change is in the plan of plan.Stood.
func input(p *plan.Plan, u *usage.File, resource plan.Resource, object plan.Object, region string, hours int, at time.Time) mapping.Input {
	return mapping.Input{
		Missed: p.Missed, Address: resource.Address, Type: resource.Type, After: object, MonthHours: hours,
		Usage: func(key string) (mapping.Value, bool) {
			value, ok := u.Lookup(UsageOf(resource), key)
			return mapping.Value{Number: value.Number, Text: value.Text, From: value.From, Month: value.Month, Similar: value.Similar}, ok
		},
		Region: region,
		At:     at,
		Subnets: func(paths ...string) ([]string, bool) {
			if hops, rest, through := mapping.Via(paths); through {
				return p.SubnetZonesVia(resource, hops, rest...)
			}
			return p.SubnetZones(resource, object, paths...)
		},
		MachineImage: p.MachineImage,
		Referenced: func(path, resourceType string) (plan.Object, bool) {
			return p.Referenced(resource, path, resourceType)
		},
		Configured: func(name string) bool {
			return object.Given(name) || p.Configured(resource, name)
		},
		Stands: func(name string, beside ...string) bool {
			return p.Stands(resource, object, name, beside...)
		},
		HandsOnNothing: func(name string) bool {
			return p.HandsOnNothing(resource, name)
		},
		Unlinked: func(resourceType, path string) bool {
			return p.Unlinked(resource, resourceType, path)
		},
		ReferencedMoves: func(path, resourceType, name string) bool {
			return p.ReferencedMoves(resource, path, resourceType, name)
		},
		NamedIn: func(resourceType, path string) bool {
			return p.NamedIn(resource, resourceType, path)
		},
		Refers: func(path string) bool {
			return p.Refers(resource, path)
		},
		ReadByKey: func(path, resourceType string) string {
			return p.ReadByKey(resource, path, resourceType)
		},
		NotStated: func(path, resourceType string) string {
			return p.NotStated(resource, path, resourceType)
		},
		ReadByModule: func(path, resourceType string) string {
			return p.ReadByModule(resource, path, resourceType)
		},
		NamesMore: func(paths ...string) bool {
			return p.NamesMore(resource, paths...)
		},
		MayTakeFewer: func(paths ...string) (path, subnets string) {
			return p.MayTakeFewer(resource, object, paths...)
		},
		RefConfigured: func(path, resourceType, name string) bool {
			return p.ReferencedConfigured(resource, path, resourceType, name)
		},
		RefRefers: func(path, resourceType, attribute string) bool {
			return p.ReferencedRefers(resource, path, resourceType, attribute)
		},
		Referring: func(resourceType, path string) (int, bool) {
			return p.Referring(resource, resourceType, path)
		},
		Referrers: func(resourceType, path string) ([]plan.Object, bool) {
			return p.Referrers(resource, resourceType, path)
		},
		ReferrerByKey: func(resourceType, path string) (from, to string) {
			return p.ReferrerByKey(resource, resourceType, path)
		},
		ReferrerRefers: func(resourceType, path, attribute string) bool {
			return p.ReferrerRefers(resource, resourceType, path, attribute)
		},
		OfType: func(resourceType string) []mapping.Other {
			return ofType(p, resource, resourceType)
		},
		RefReferrers: func(path, resourceType, other, otherPath string) ([]plan.Object, bool) {
			return p.ReferencedReferrers(resource, path, resourceType, other, otherPath)
		},
		RefReferrerByKey: func(path, resourceType, other, otherPath string) (from, to string) {
			return p.ReferencedReferrerByKey(resource, path, resourceType, other, otherPath)
		},
		Shared: func(from, resourceType, path, through, other, otherPath string) bool {
			return p.Shared(resource, from, resourceType, path, through, other, otherPath)
		},
		ReferrerAddresses: func(resourceType, path string) ([]string, bool) {
			return p.ReferrerAddresses(resource, resourceType, path)
		},
		RefCount: func(path, resourceType string) int {
			return p.RefCount(resource, path, resourceType)
		},
		ReferencedAll: func(path, resourceType string) []plan.Object {
			return p.ReferencedAll(resource, path, resourceType)
		},
	}
}

// pricesFrom answers when the oldest of the price lists behind the asked
// shards was read, or published when the manifest names no day of reading:
// zero when it states neither. A plan that no shard answers for is judged by
// the whole bundle, since a newer one may hold its prices.
func pricesFrom(m *prices.Manifest, asked map[string]bool) time.Time {
	lists := map[string]bool{}
	for _, shard := range m.Shards {
		if asked[shard.Path] {
			lists[shard.Source] = true
		}
	}
	var oldest time.Time
	for _, source := range m.Sources {
		if len(lists) > 0 && !lists[source.URL] {
			continue
		}
		stamp, err := prices.ParseTime(cmp.Or(source.RetrievedAt, source.PublicationDate))
		if err == nil && (oldest.IsZero() || stamp.Before(oldest)) {
			oldest = stamp
		}
	}
	return oldest
}

// readOf answers when the manifest's oldest prices of a provider were read, and
// the regions and services they are of. A region leaves out global and the
// multi-regions, which a build for a region reads with it.
func readOf(m *prices.Manifest, provider string) (oldest time.Time, regions, services []string) {
	for _, source := range m.Sources {
		if cmp.Or(source.Provider, m.Request.Provider) != provider {
			continue
		}
		if stamp, err := prices.ParseTime(source.RetrievedAt); err == nil && (oldest.IsZero() || stamp.Before(oldest)) {
			oldest = stamp
		}
		if strings.Contains(source.Region, "-") && !slices.Contains(regions, source.Region) {
			regions = append(regions, source.Region)
		}
		if !slices.Contains(services, source.Service) {
			services = append(services, source.Service)
		}
	}
	slices.Sort(regions)
	slices.Sort(services)
	return oldest, regions, services
}

// regionOf answers the region of one side of a resource: the region the
// resource states, as AWS's provider states one for each resource since its
// version 6, else, for Google, the region of the zone or the location it
// states, else its provider configuration's.
func regionOf(p *plan.Plan, resource plan.Resource, object plan.Object) (region string, err error) {
	if missed := p.Missed(func() { region, err = placeOf(p, resource, object) }); missed != "" && err == nil {
		return "", errors.New(missed)
	}
	return region, err
}

func placeOf(p *plan.Plan, resource plan.Resource, object plan.Object) (string, error) {
	if providers[resource.Provider] == "azure" {
		// An Azure resource states its location, which its mapping reads.
		return "", nil
	}
	if text := knownText(object, "region"); text != "" {
		return text, nil
	}
	if providers[resource.Provider] == "google" {
		if region := zoneRegion(knownText(object, "zone")); region != "" {
			return region, nil
		}
		// A bucket, a cluster and a Cloud Run service state a location, which
		// is a region, a zone or several regions.
		if location := strings.ToLower(knownText(object, "location")); location != "" {
			if region := zoneRegion(location); region != "" {
				return region, nil
			}
			return location, nil
		}
	}
	return p.Region(resource)
}

// rankKey names the resources rank counts among: one type of one provider, or
// the types counted together, in one region, on one side of the change, and
// those whose attribute of the name holds the text, when a mapping names one,
// among those the mapping's rank_by answers the same for.
type rankKey struct {
	kind, provider, region string
	after                  bool
	name, text, group      string
}

// places are the resources of a rankKey by address, each with its place, and
// the address of the first. missed is what a redacted plan does not tell of
// one of them, which may then have another place.
type places struct {
	of            map[string]int
	first, missed string
}

// groupKey names one resource on one side of the change.
type groupKey struct {
	address string
	after   bool
}

// rankGroup is what rank_by says of a resource, and what a redacted plan left
// out of what it read.
type rankGroup struct{ text, missed string }

// rankGroup answers what the mapping's rank_by says of a resource, which is
// asked once for each side.
func (r *Result) rankGroup(o Options, p *plan.Plan, m *mapping.Mapping, resource plan.Resource, object plan.Object, after bool) string {
	if m.RankBy == "" {
		return ""
	}
	key := groupKey{resource.Address, after}
	group, found := r.groups[key]
	if !found {
		group.missed = p.Missed(func() {
			group.text = m.RankGroup(input(p, o.Usage, resource, object, "", r.Hours, o.At))
		})
		if r.groups == nil {
			r.groups = map[groupKey]rankGroup{}
		}
		r.groups[key] = group
	}
	p.Miss(group.missed)
	return group.text
}

// everywhere, in place of a region, has rank count the resources of every
// region: a price that holds in all of them counts them all together.
const everywhere = "*"

// rank answers the place of a resource among the plan's resources of its
// type and provider in its region on one side of the change, counted from 1:
// those that stand before the change first, then those it creates, each in
// address order, so a new resource moves no price of one that stood. The
// places of each such group are found once and kept, so a plan of thousands
// of resources of one type is read once for them, not once for each. With a name it counts the resources whose
// attribute of that name holds the text this one's does. Group answers the
// text of the mapping's rank_by, and only the resources of one text count
// together. With names the types that are counted beside the resource's own.
func (r *Result) rank(p *plan.Plan, resource plan.Resource, region string, after bool, name string, group func(plan.Resource, plan.Object) string, with ...string) (int, string) {
	stated := func(of plan.Resource) (plan.Object, string) {
		if name == "" {
			return of.After, ""
		}
		return of.After, knownText(of.After, name)
	}
	own, text := stated(resource)
	kinds := append([]string{resource.Type}, with...)
	slices.Sort(kinds)
	key := rankKey{strings.Join(kinds, " "), providers[resource.Provider], region, after, name, text, group(resource, own)}
	of, found := r.ranks[key]
	if !found {
		var standing, created []string
		missed := p.Missed(func() {
			for _, other := range p.Resources {
				if !slices.Contains(kinds, other.Type) || providers[other.Provider] != key.provider || other.Deletes() {
					continue
				}
				p.Miss(other.Untold)
				object, holds := stated(other)
				if place, err := regionOf(p, other, object); (region == everywhere || err == nil && place == region) && holds == text && group(other, object) == key.group {
					if other.Creates() {
						created = append(created, other.Address)
					} else {
						standing = append(standing, other.Address)
					}
				}
			}
		})
		slices.Sort(standing)
		slices.Sort(created)
		of = places{of: map[string]int{}, missed: missed}
		for n, address := range append(standing, created...) {
			of.of[address] = n + 1
			of.first = cmp.Or(of.first, address)
		}
		if r.ranks == nil {
			r.ranks = map[rankKey]places{}
		}
		r.ranks[key] = of
	}
	p.Miss(of.missed)
	if of.of[resource.Address] == 0 {
		return 0, ""
	}
	return of.of[resource.Address], of.first
}

// ofType answers the plan's resources of a type of the provider of resource,
// as they stand in it.
func ofType(p *plan.Plan, resource plan.Resource, resourceType string) []mapping.Other {
	var found []mapping.Other
	for _, other := range p.Resources {
		if other.Type != resourceType || providers[other.Provider] != providers[resource.Provider] || other.Deletes() {
			continue
		}
		p.Miss(other.Untold)
		found = append(found, mapping.Other{Object: other.After, Configured: func(name string) bool { return p.Configured(other, name) }})
	}
	return found
}

// knownText answers a top-level text attribute the plan knows, or "".
func knownText(object plan.Object, name string) string {
	if value, err := object.Get(name); err == nil && value.State == plan.Known {
		if text, ok := value.Raw.(string); ok {
			return text
		}
	}
	return ""
}

// zoneRegion answers the region of a Google zone, as europe-west3 of
// europe-west3-a: the zone's name less its last hyphen and letter. It
// answers "" for a text that is no zone's name.
func zoneRegion(zone string) string {
	i := strings.LastIndexByte(zone, '-')
	if i <= 0 || len(zone)-i != 2 || zone[i+1] < 'a' || zone[i+1] > 'z' {
		return ""
	}
	return zone[:i]
}

// hasLocalZone says the bundle holds prices of a Local Zone of a region, as
// eu-central-1-ist-1 is one of eu-central-1.
func hasLocalZone(bundle *prices.Bundle, provider, region string) bool {
	return slices.ContainsFunc(bundle.Manifest.Shards, func(s prices.Shard) bool {
		return s.Provider == provider && strings.HasPrefix(s.Region, region+"-")
	})
}

// lookup prices one part, or says why it is left out.
func (r *Result) lookup(o Options, provider, location string, part mapping.Part) (Priced, *LeftOut) {
	leave := func(reason string) (Priced, *LeftOut) {
		return Priced{}, &LeftOut{Component: part.Component, Reason: reason}
	}
	if part.Unsupported != "" {
		return Priced{}, &LeftOut{Component: part.Component, Reason: part.Unsupported, PickedBy: part.PickedBy}
	}
	query, why := queryOf(o, provider, location, part)
	if why != "" {
		return leave(why)
	}
	answer, err := inLastTier(o.Bundle, query, part.TiersUnder)
	if r.asked == nil {
		r.asked = map[string]bool{}
	}
	r.asked[prices.ShardPath(provider, part.Service, location, part.Class)] = true
	var refusal *prices.Refusal
	switch {
	case errors.As(err, &refusal) && part.Sensitive:
		return leave("no one price matches, and the attributes that pick it are sensitive, so none is named")
	case errors.As(err, &refusal) && refusal.Kind == prices.NoShard:
		return leave(noShard(o, refusal, provider, part.Service, location))
	case errors.As(err, &refusal) && refusal.Starts != nil:
		priced, left := leave(refusal.Reason)
		left.starts = *refusal.Starts
		return priced, left
	case errors.As(err, &refusal) && refusal.Kind == prices.NoMatch && part.Unsold != "":
		return leave(unsold(o, provider, location, part))
	case errors.As(err, &refusal) && refusal.Kind == prices.NoMatch:
		return leave(fmt.Sprintf("in %s, %s, so the price list sells no such part there", pricesOf(part.Service, location), refusal.Reason))
	case errors.As(err, &refusal):
		return leave(refusal.Reason)
	case err != nil:
		return leave(err.Error())
	}
	row := answer.Row
	switch {
	case row.PricingUnit != part.Unit:
		return leave(fmt.Sprintf("price %s states the unit %s, and the mapping prices %s", row.SkuPriceId, row.PricingUnit, part.Unit))
	case row.PriceBasis != prices.BasisPerUnit:
		return leave(fmt.Sprintf("price %s is not a price per unit", row.SkuPriceId))
	case row.PricingCurrency != currency:
		return leave(fmt.Sprintf("price %s is in %s, and an estimate's rows state %s", row.SkuPriceId, row.PricingCurrency, currency))
	}
	unitPrice, err := decimal.Parse(row.UnitPrice)
	if err != nil {
		return leave(fmt.Sprintf("price %s: %v", row.SkuPriceId, err))
	}
	if provider == "azure" && part.Service == "Virtual Machines" && unitPrice.Sign() == 0 {
		// Azure gives no VM away. Its list holds sizes at zero from before it
		// states what they cost.
		return leave(fmt.Sprintf("the price list states %s 0 for it in %s, and Azure gives no VM away, so its price is not known", currency, location))
	}
	if part.ThousandthBelow != nil && unitPrice.Cmp(*part.ThousandthBelow) < 0 {
		thousand := decimal.FromInt(1000)
		if part.NotSet != "" {
			unitPrice = unitPrice.Mul(thousand)
		}
		part.Quantity = part.Quantity.Mul(thousand)
	}
	if part.Withheld != "" {
		_, left := leave(fmt.Sprintf("%s; the price is %s %s per unit %s", part.Withheld, currency, unitPrice, row.PricingUnit))
		left.ByUse = true
		return Priced{}, left
	}
	if part.NotSet != "" {
		_, left := leave(fmt.Sprintf("%s is not set in the usage file, so the quantity is not known; the price is %s %s per unit %s", part.NotSet, currency, unitPrice, row.PricingUnit))
		left.Provider, left.Service, left.Category, left.Region = row.ServiceProviderName, part.Service, part.Category, location
		left.ByUse, left.Missing = true, &Missing{Key: part.NotSet, Currency: currency, Unit: row.PricingUnit, UnitPrice: unitPrice}
		return Priced{}, left
	}
	if part.Divided {
		// The cost of a row is its price times its quantity to the last
		// digit, so a price with many digits leaves the quantity fewer.
		part.Quantity = part.Quantity.Round(max(0, min(part.Quantity.Scale(), maxScale-unitPrice.Scale())))
	}
	cost := unitPrice.Mul(part.Quantity)
	if part.Quantity.Scale() > maxScale || cost.Scale() > maxScale {
		return leave(fmt.Sprintf("the quantity %s times the price %s has more than %d digits after the point", part.Quantity, unitPrice, maxScale))
	}
	priced := Priced{
		Component: part.Component, BillIDs: part.BillIDs, Service: part.Service, Category: part.Category, Region: location,
		SkuID: row.SkuId, SkuPriceID: row.SkuPriceId, Unit: row.PricingUnit, Provider: row.ServiceProviderName,
		UnitPrice: unitPrice, Quantity: part.Quantity, Cost: cost,
		Quality: part.Quality, Reasons: part.Reasons, AssumedImage: part.AssumedImage, Spot: spot(provider, row), sensitive: part.Sensitive,
		eachProject: provider == "google" && eachProject(row),
	}
	if priced.Spot {
		priced.SpotRead, _, _ = readOf(o.Bundle.Manifest, provider)
	}
	return priced, nil
}

// spot says a price is a Spot price, which the provider may change on any
// day: one of Google's whose usage type is Preemptible, or one of Azure's
// whose meter's name ends in Spot.
func spot(provider string, row prices.Row) bool {
	attributes, key := row.SkuAttributes, "meterName"
	switch provider {
	case "google":
		attributes, key = row.TermAttributes, "usageType"
	case "aws":
		return false
	}
	var stated map[string]any
	if json.Unmarshal([]byte(attributes), &stated) != nil {
		return false
	}
	name, _ := stated[key].(string)
	return provider == "google" && name == "Preemptible" || provider == "azure" && strings.HasSuffix(name, " Spot")
}

// inLastTier looks a price up, and where the price list states no tier that
// starts where the query's does, takes the nearest under it that has no end: a
// price Azure sells in steps in one region is one price in another.
func inLastTier(bundle *prices.Bundle, query prices.Query, under []string) (prices.Answer, error) {
	answer, err := bundle.Lookup(query)
	var refusal *prices.Refusal
	if !errors.As(err, &refusal) || refusal.Kind != prices.NoMatch || refusal.Starts != nil {
		return answer, err
	}
	for _, start := range under {
		query.TierMinimum = start
		if last, missed := bundle.Lookup(query); missed == nil {
			if last.Row.QuantityTierMaximum == nil {
				return last, nil
			}
			break
		}
	}
	return answer, err
}

// asSold writes a name as Azure's prices do. Azure takes the name of a VM size
// in any case, as STANDARD_DS2_V2 for Standard_DS2_v2, and its prices state one.
func asSold(bundle *prices.Bundle, service, location, key, name string) string {
	values, err := bundle.Values("azure", service, location, key)
	if err != nil || slices.Contains(values, name) {
		return name
	}
	if at := slices.IndexFunc(values, func(v string) bool { return strings.EqualFold(v, name) }); at >= 0 {
		return values[at]
	}
	return name
}

// queryOf is the query that asks for a part's price, or why none can be
// asked: a where_ends value the prices state none or several of.
func queryOf(o Options, provider, location string, part mapping.Part) (prices.Query, string) {
	// Azure states some prices twice under two meters, as a SQL Database
	// size for a single database and for a pool: the same price read from
	// either gives the same figure.
	query := prices.Query{Provider: provider, Service: part.Service, Region: location, Class: part.Class, TierMinimum: part.TierMinimum, Attributes: map[string]string{}, At: o.At, Alike: provider == "azure", Unit: part.Unit}
	twins := map[string]string{}
	for key, value := range part.Where {
		if provider == "azure" && key == "armSkuName" {
			value = asSold(o.Bundle, part.Service, location, key, value)
		}
		query.Attributes[key] = value
	}
	for key, suffix := range part.WhereEnds {
		values, err := o.Bundle.Values(provider, part.Service, location, key)
		var refusal *prices.Refusal
		if errors.As(err, &refusal) {
			return query, noShard(o, refusal, provider, part.Service, location)
		}
		if err != nil {
			return query, err.Error()
		}
		matches := ending(values, suffix)
		if len(matches) == 0 && part.Unsold != "" {
			return query, unsold(o, provider, location, part)
		}
		if len(matches) == 0 {
			return query, fmt.Sprintf("%s state no %s %s, so the price list sells no such part there", pricesOf(part.Service, location), key, suffix)
		}
		if len(matches) != 1 {
			return query, fmt.Sprintf("%s state %d values of %s that end in -%s, and one is needed", pricesOf(part.Service, location), len(matches), key, suffix)
		}
		query.Attributes[key] = matches[0]
		if twin := twinOf(matches[0], values); twin != "" {
			twins[key] = twin
		}
	}
	for key, start := range part.WhereStarts {
		values, err := o.Bundle.ValuesWhere(provider, part.Service, location, key, query.Attributes)
		var refusal *prices.Refusal
		if errors.As(err, &refusal) && refusal.Kind == prices.NoShard {
			return query, noShard(o, refusal, provider, part.Service, location)
		}
		if errors.As(err, &refusal) && part.Unsold != "" {
			return query, unsold(o, provider, location, part)
		}
		if errors.As(err, &refusal) {
			return query, fmt.Sprintf("%s state no price of %s, so the price list sells no such part there", pricesOf(part.Service, location), describeWhere(query.Attributes))
		}
		if err != nil {
			return query, err.Error()
		}
		// A value that starts so may also have to end, or not end, with a
		// text, as Google names a storage class's price and its early
		// deletion's alike but for " (Early Delete)" at the end.
		end, notEnd, without := part.WhereEnding[key], part.WhereNotEnding[key], part.WhereWithout[key]
		// Google writes one word of a SKU's name in either case from one
		// region to the next, as "RAM" and "Ram", so its names start alike
		// in any case.
		matches := slices.DeleteFunc(starting(values, start, provider == "google"), func(v string) bool {
			return !strings.HasSuffix(v, end) || notEnd != "" && strings.HasSuffix(v, notEnd) || without != "" && strings.Contains(v, without)
		})
		if len(matches) == 0 && part.Unsold != "" {
			return query, unsold(o, provider, location, part)
		}
		if len(matches) == 0 {
			return query, fmt.Sprintf("%s state no %s that starts %s%s, so the price list sells no such part there", pricesOf(part.Service, location), key, start, forWhere(query.Attributes))
		}
		if len(matches) != 1 {
			return query, fmt.Sprintf("%s state %d values of %s that start %s%s, and one is needed", pricesOf(part.Service, location), len(matches), key, start, forWhere(query.Attributes))
		}
		query.Attributes[key] = matches[0]
	}
	if part.VMSystem != "" {
		const key = "productName"
		values, err := o.Bundle.ValuesWhere(provider, part.Service, location, key, query.Attributes)
		var refusal *prices.Refusal
		if errors.As(err, &refusal) && refusal.Kind == prices.NoShard {
			return query, noShard(o, refusal, provider, part.Service, location)
		}
		if errors.As(err, &refusal) && part.Unsold != "" {
			return query, unsold(o, provider, location, part)
		}
		if errors.As(err, &refusal) {
			return query, fmt.Sprintf("%s state no price of %s, so the price list sells no such part there", pricesOf(part.Service, location), describeWhere(query.Attributes))
		}
		if err != nil {
			return query, err.Error()
		}
		matches := slices.DeleteFunc(values, func(v string) bool { return azure.VMSystem(v) != part.VMSystem })
		if len(matches) > 1 {
			// Azure sells a reservation of ten years on some sizes under a
			// product that states no other price, as "Virtual Machines
			// Dadsv5 Series v8" beside "Virtual Machines Dadsv5 Series".
			matches = slices.DeleteFunc(matches, func(v string) bool {
				of := query
				of.Attributes = maps.Clone(query.Attributes)
				of.Attributes[key] = v
				_, err := o.Bundle.Lookup(of)
				var refusal *prices.Refusal
				return errors.As(err, &refusal) && refusal.Kind == prices.NoMatch
			})
		}
		if len(matches) == 0 && part.Unsold != "" {
			return query, unsold(o, provider, location, part)
		}
		if len(matches) != 1 {
			return query, fmt.Sprintf("%s state %d products of a %s VM for %s, and one is needed", pricesOf(part.Service, location), len(matches), part.VMSystem, describeWhere(query.Attributes))
		}
		query.Attributes[key] = matches[0]
	}
	for _, key := range slices.Sorted(maps.Keys(endingKeys(part))) {
		values, err := o.Bundle.ValuesWhere(provider, part.Service, location, key, query.Attributes)
		var refusal *prices.Refusal
		if errors.As(err, &refusal) && refusal.Kind == prices.NoShard {
			return query, noShard(o, refusal, provider, part.Service, location)
		}
		if errors.As(err, &refusal) && part.Unsold != "" {
			return query, unsold(o, provider, location, part)
		}
		if errors.As(err, &refusal) {
			return query, fmt.Sprintf("%s state no price of %s, so the price list sells no such part there", pricesOf(part.Service, location), describeWhere(query.Attributes))
		}
		if err != nil {
			return query, err.Error()
		}
		end, notEnd := part.WhereEnding[key], part.WhereNotEnding[key]
		matches := slices.DeleteFunc(values, func(v string) bool {
			return !strings.HasSuffix(v, end) || notEnd != "" && strings.HasSuffix(v, notEnd)
		})
		if len(matches) == 2 {
			for _, match := range matches {
				if twin := twinOf(match, matches); twin != "" {
					matches, twins[key] = []string{match}, twin
					break
				}
			}
		}
		if len(matches) == 0 && part.Unsold != "" {
			return query, unsold(o, provider, location, part)
		}
		if len(matches) != 1 {
			return query, fmt.Sprintf("%s state %d values of %s%s for %s, and one is needed", pricesOf(part.Service, location), len(matches), key, endingText(end, notEnd), describeWhere(query.Attributes))
		}
		query.Attributes[key] = matches[0]
	}
	return query, differing(o, query, twins)
}

// twinOf is the value among values that is value after a location's prefix,
// as USE1-DataProcessing-Bytes is DataProcessing-Bytes. AWS names the usage
// types of us-east-1 without a prefix, and lists some a second time with one.
func twinOf(value string, values []string) string {
	for _, other := range values {
		if prefix, rest, cut := strings.Cut(other, "-"); cut && rest == value && usagePrefix.MatchString(prefix) {
			return other
		}
	}
	return ""
}

var usagePrefix = regexp.MustCompile(`^[A-Z]{3}[0-9]$`)

// differing says why no price is asked for a query that a price list
// answers a second time under a twin's name with another price or unit, and
// is empty when the two are alike or the twin states no such price.
func differing(o Options, query prices.Query, twins map[string]string) string {
	for _, key := range slices.Sorted(maps.Keys(twins)) {
		one, err := o.Bundle.Lookup(query)
		if err != nil {
			return ""
		}
		of := query
		of.Attributes = maps.Clone(query.Attributes)
		of.Attributes[key] = twins[key]
		other, err := o.Bundle.Lookup(of)
		var refusal *prices.Refusal
		if errors.As(err, &refusal) && refusal.Kind == prices.NoMatch {
			continue
		}
		if err != nil || one.Row.UnitPrice != other.Row.UnitPrice || one.Row.PricingUnit != other.Row.PricingUnit || one.Row.PricingCurrency != other.Row.PricingCurrency {
			return fmt.Sprintf("the prices of %s in %s state %s %s and %s at different prices, and one is needed", query.Service, query.Region, key, query.Attributes[key], twins[key])
		}
	}
	return ""
}

// endingKeys are the attributes a part asks to end, or not to end, with a
// text.
func endingKeys(part mapping.Part) map[string]bool {
	keys := map[string]bool{}
	for key := range part.WhereEnding {
		keys[key] = true
	}
	for key := range part.WhereNotEnding {
		keys[key] = true
	}
	return keys
}

// endingText says what a value was asked to end with, as ` that end with
// " Windows"` or ` that do not end with " Windows"`.
func endingText(end, notEnd string) string {
	var clauses []string
	if end != "" {
		clauses = append(clauses, fmt.Sprintf(" that end with %q", end))
	}
	if notEnd != "" {
		clauses = append(clauses, fmt.Sprintf(" that do not end with %q", notEnd))
	}
	return strings.Join(clauses, " and")
}

// unsold says a location's price list sells no such part as the mapping
// names, with the place the price list names when it names one, as
// "Turkey (Istanbul), eu-central-1-ist-1, sells no Multi-AZ RDS instance of
// class db.m7i.large".
func unsold(o Options, provider, location string, part mapping.Part) string {
	names, err := o.Bundle.Values(provider, part.Service, location, "Location")
	if err == nil && len(names) == 1 && names[0] != "" {
		return fmt.Sprintf("%s, %s, sells no %s", names[0], location, part.Unsold)
	}
	if location == azure.NoRegion {
		return "Azure sells no " + part.Unsold
	}
	return fmt.Sprintf("%s sells no %s", location, part.Unsold)
}

// describeWhere writes the attributes a query asks for, in key order.
func describeWhere(attributes map[string]string) string {
	parts := make([]string, 0, len(attributes))
	for _, key := range slices.Sorted(maps.Keys(attributes)) {
		parts = append(parts, key+"="+attributes[key])
	}
	return strings.Join(parts, ", ")
}

// forWhere is describeWhere after " for ", and nothing where there are none.
func forWhere(attributes map[string]string) string {
	if len(attributes) == 0 {
		return ""
	}
	return " for " + describeWhere(attributes)
}

// pricesOf names a service's prices in a location. A price that holds
// everywhere, as Google's for an address in use, is looked up in none.
func pricesOf(service, location string) string {
	if location == "" {
		return "the prices of " + service
	}
	return "the prices of " + service + " in " + location
}

// skuAttr answers a product attribute of the price a part picks, as the
// vCPU of an instance class's price.
func skuAttr(o Options, provider string, part mapping.Part, column string) (string, error) {
	query, why := queryOf(o, provider, part.Location, part)
	if why != "" {
		return "", errors.New(why)
	}
	answer, err := o.Bundle.Lookup(query)
	if err != nil {
		return "", err
	}
	var attributes map[string]string
	if err := json.Unmarshal([]byte(answer.Row.SkuAttributes), &attributes); err != nil {
		return "", fmt.Errorf("price %s: its attributes do not read: %w", answer.Row.SkuPriceId, err)
	}
	value, ok := attributes[column]
	if !ok {
		return "", fmt.Errorf("price %s states no %s", answer.Row.SkuPriceId, column)
	}
	return value, nil
}

// ending answers the values that are suffix after a location's prefix, as
// EUC1-NatGateway-Hours is NatGateway-Hours in eu-central-1. AWS writes no
// prefix in us-east-1, so a value that is suffix itself wins. A value with a
// word between, as EUC1-TS-LoadBalancerUsage, is another price.
func ending(values []string, suffix string) []string {
	if slices.Contains(values, suffix) {
		return []string{suffix}
	}
	return slices.DeleteFunc(values, func(v string) bool {
		_, rest, cut := strings.Cut(v, "-")
		return !cut || rest != suffix
	})
}

// starting answers the values that are start, or start with it after one
// word and a hyphen: the location's prefix, as EUC1- or IST1-. With
// anyCase, a value starts so in upper or lower case alike.
func starting(values []string, start string, anyCase bool) []string {
	prefix := strings.HasPrefix
	if anyCase {
		prefix = func(v, start string) bool { return len(v) >= len(start) && strings.EqualFold(v[:len(start)], start) }
	}
	return slices.DeleteFunc(values, func(v string) bool {
		if prefix(v, start) {
			return false
		}
		_, rest, cut := strings.Cut(v, "-")
		return !cut || !prefix(rest, start)
	})
}

// maxScale is the digits after the point an amount of the row contract holds.
const maxScale = 12

// noShard says why a part has no shard to be priced from: the build set its
// prices aside for want of a key, as the bundle's manifest says, or the
// bundle was not built for them, with the command that builds them.
func noShard(o Options, refusal *prices.Refusal, provider, service, region string) string {
	if waitsForKey(o.Bundle, provider, service, region) {
		return google.NeedsKey
	}
	return refusal.Reason + built(provider, service, region)
}

// waitsForKey says the build set a service's prices in a region aside for
// want of a key.
func waitsForKey(bundle *prices.Bundle, provider, service, region string) bool {
	return slices.ContainsFunc(bundle.Manifest.NeedsKey, func(set prices.Absent) bool {
		return set.Provider == provider && set.Service == service && set.Region == region
	})
}

// built is the command that builds a group's prices, after a refusal that
// says the bundle does not hold them.
func built(provider, service, region string) string {
	return fmt.Sprintf(": build them with costroid prices build --provider %s --service %s --region %s", provider, service, region)
}

// Totals are a side's cost of every resource, priced.
func (r *Result) Totals() (before, after decimal.Decimal) {
	for _, resource := range r.Resources {
		for _, p := range resource.Before {
			before = before.Add(p.Cost)
		}
		for _, p := range resource.After {
			after = after.Add(p.Cost)
		}
	}
	return before, after
}

// Sorted answers the resources in address order.
func (r *Result) Sorted() []Resource {
	return slices.SortedFunc(slices.Values(r.Resources), func(a, b Resource) int { return cmp.Compare(a.Address, b.Address) })
}
