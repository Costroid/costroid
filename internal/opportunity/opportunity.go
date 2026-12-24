// Package opportunity joins the savings opportunities of Costroid Platform
// to the resources a pull request changes: the note infra estimate leaves of
// what the change does to each, the platform's answer to which opportunities
// name them, and what the check's result states of the two together.
package opportunity

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// The states of an Entry.
const (
	// Offer is a change that leaves the waste, with a setting that ends it.
	Offer = "offer"
	// Acts is a change that ends the waste.
	Acts = "acts"
	// Named is a resource an opportunity names and no setting is known for.
	Named = "named"
)

// The reasons nothing was read. The list is result/v0.19's.
const (
	NoToken     = "no_token"
	Fork        = "fork"
	Scope       = "scope"
	Version     = "version"
	Unreachable = "unreachable"
	Withheld    = "withheld"
	NoResource  = "no_resource"
)

// maxEntries bounds the entries a result states, and maxAddress, maxName and
// maxPattern their texts.
const (
	maxEntries = 20
	maxAddress = 256
	maxName    = 256
	maxPattern = 128
)

// Found is the opportunities object of a check's result. When NotRead is
// set, it and Resources are all it states.
type Found struct {
	NotRead string `json:"not_read,omitempty"`
	ReadAt  string `json:"read_at,omitempty"`
	// Entries is nil when nothing was read, and otherwise states an empty
	// list too.
	Entries        []Entry   `json:"entries,omitzero"`
	EntriesOmitted *int      `json:"entries_omitted,omitempty"`
	PlanDisagrees  *int      `json:"plan_disagrees,omitempty"`
	Resources      Resources `json:"resources"`
}

// Resources counts the plan's resources of a type Costroid prices, each
// once.
type Resources struct {
	Asked     int `json:"asked"`
	NoBillID  int `json:"no_bill_id"`
	NoRule    int `json:"no_rule"`
	PastBound int `json:"past_bound"`
	Unchanged int `json:"unchanged"`
}

// Entry is one resource and one opportunity that names it.
type Entry struct {
	// Project is the project whose plan holds the resource, when the estimate
	// names one.
	Project string `json:"project,omitempty"`
	Address string `json:"address"`
	// Construct is the path of the CDK construct that makes the resource, empty
	// when no template states one.
	Construct     string `json:"construct,omitempty"`
	OpportunityID string `json:"opportunity_id"`
	Name          string `json:"name"`
	Pattern       string `json:"pattern"`
	State         string `json:"state"`
	// Setting to Change are an offer's: the setting, by its name in the form
	// the resource is written in, the value that ends
	// the waste and until when it does, and what the resource would cost
	// less, or ChangeReason, why no figure stands there.
	Setting      string  `json:"setting,omitempty"`
	Value        string  `json:"value,omitempty"`
	ValueUntil   string  `json:"value_until,omitempty"`
	Change       *Change `json:"change,omitempty"`
	ChangeReason string  `json:"change_reason,omitempty"`
	// PricesFrom is the day of the prices Change is made from. The comment
	// names it, and the object does not hold it.
	PricesFrom string `json:"-"`
	// NamedOn is the day of the list that named the change, empty for a waste
	// found on the bill, and Pattern is then the rule. The object leaves it out.
	NamedOn string `json:"-"`
}

// Change is what a resource would cost less with one setting changed.
type Change struct {
	Currency          string `json:"currency"`
	ChargePeriodStart string `json:"charge_period_start"`
	ChargePeriodEnd   string `json:"charge_period_end"`
	CostBasis         string `json:"cost_basis"`
	// ListCostDecrease is empty in a copy that withholds amounts.
	ListCostDecrease string `json:"list_cost_decrease,omitempty"`
	Quality          string `json:"quality"`
	PriceBundle      string `json:"price_bundle"`
}

// attribute is the form of an attribute of Terraform, the only one a setting
// had before result/v0.25.
var attribute = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// SetsNoAttribute says that the entry names a setting in another form, as a
// template or a program does.
func (e Entry) SetsNoAttribute() bool { return e.Setting != "" && !attribute.MatchString(e.Setting) }

// OnADefault says that the entry's figure has a part priced on a default,
// which only result/v0.25 and later can state.
func (e Entry) OnADefault() bool { return e.Change != nil && e.Change.Quality == Defaulted }

// NotReadFor is the object of a report that read no opportunity.
func NotReadFor(reason string, resources Resources) *Found {
	return &Found{NotRead: reason, Resources: resources}
}

// WithoutAmounts is the object as a copy that withholds amounts states it.
func (f *Found) WithoutAmounts() *Found {
	if f == nil {
		return nil
	}
	copied := *f
	copied.Entries = slices.Clone(f.Entries)
	for n, entry := range copied.Entries {
		if entry.Change != nil {
			change := *entry.Change
			change.ListCostDecrease = ""
			copied.Entries[n].Change = &change
		}
	}
	return &copied
}

// outsideAddress and outsideName are the characters result/v0.19 replaces in
// an address and in a name. Neither list holds one that closes a code span,
// opens a tag or starts a mention.
var (
	outsideAddress = regexp.MustCompile(`[^A-Za-z0-9 .,:;()'=_/+?#\[\]"-]`)
	outsideName    = regexp.MustCompile(`[^A-Za-z0-9 .,:;()'=_/+?-]`)
)

// CleanAddress is an address as the report's object holds it.
func CleanAddress(address string) string { return clean(address, outsideAddress, maxAddress) }

func clean(text string, outside *regexp.Regexp, limit int) string {
	if utf8.RuneCountInString(text) > limit {
		text = string([]rune(text)[:limit])
	}
	return outside.ReplaceAllLiteralString(text, "?")
}

// fold writes the letters A to Z as a to z, and leaves every other one: the
// folding the platform compares ids with.
func fold(id string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, id)
}
