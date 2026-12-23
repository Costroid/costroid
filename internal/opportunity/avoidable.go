package opportunity

import (
	"cmp"
	"errors"
	"math"
	"regexp"
	"slices"

	"github.com/Costroid/costroid/internal/decimal"
)

// AvoidableNote is the part of the note about the charges by use that a free
// resource beside the planned one ends.
type AvoidableNote struct {
	// Charges are in the byte order of address and rule, and at most
	// MaxAvoidable of them. Omitted counts the ones past it.
	Charges []AvoidableCharge `json:"charges,omitempty"`
	Omitted int               `json:"omitted,omitempty"`
}

// MaxAvoidable bounds the charges a note names.
const MaxAvoidable = 200

// maxAddedSettings bounds the settings of one resource to add, and
// addedSettingPattern the text of one. The rules name two, and a report that
// states twenty charges at these bounds stays inside what GitHub stores.
const maxAddedSettings = 4

// AvoidableCharge is what one rule finds on one block of the configuration: the
// resources of it that pay the same price and lack the same free resource.
type AvoidableCharge struct {
	// Address is the resource's, and the block's where Instances is above 1.
	Address   string `json:"address"`
	Instances int    `json:"instances"`
	Rule      string `json:"rule"`
	Runs      bool   `json:"already_runs,omitempty"`
	// Unit and UnitPrice are the list price of one unit of what is used. The
	// plan does not say how many there are.
	Unit      string   `json:"pricing_unit"`
	UnitPrice string   `json:"list_unit_price"`
	Add       AddedFor `json:"add"`
}

// AddedFor is the free resource to add, in the names of the form the plan is
// written in.
type AddedFor struct {
	Type     string         `json:"type"`
	Settings []AddedSetting `json:"settings"`
}

// AddedSetting is one setting of a resource to add, and its value.
type AddedSetting struct {
	Path string `json:"path"`
	To   string `json:"to"`
}

var (
	addedPattern        = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_:./-]{0,127}$`)
	addedSettingPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:/\[\]-]{0,63}$`)
	namePattern         = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/+_-]{0,127}$`)
)

func (n *AvoidableNote) check() error {
	if n == nil {
		return nil
	}
	if len(n.Charges) > MaxAvoidable || n.Omitted < 0 || n.Omitted > 1_000_000 {
		return errors.New("it states more avoidable charges than a note holds")
	}
	for _, charge := range n.Charges {
		if err := charge.check(); err != nil {
			return err
		}
	}
	return nil
}

func (c AvoidableCharge) check() error {
	if !bounded(c.Address, maxAddress) || !rulePattern.MatchString(c.Rule) || c.Instances < 1 || c.Instances > 1_000_000 {
		return errors.New("an avoidable charge has no resource or no rule")
	}
	price, err := decimal.Parse(c.UnitPrice)
	if err != nil || !lessPattern.MatchString(c.UnitPrice) || price.Sign() <= 0 || !namePattern.MatchString(c.Unit) {
		return errors.New("an avoidable charge has no price above zero, or no unit")
	}
	if !addedPattern.MatchString(c.Add.Type) || len(c.Add.Settings) == 0 || len(c.Add.Settings) > maxAddedSettings {
		return errors.New("an avoidable charge names no resource to add")
	}
	for _, setting := range c.Add.Settings {
		if !pathPattern.MatchString(setting.Path) || !addedSettingPattern.MatchString(setting.Path) || !addedSettingPattern.MatchString(setting.To) {
			return errors.New("an avoidable charge names a resource to add that no rule gives")
		}
	}
	return nil
}

// AvoidableRule is what a report says of a rule the program carries. None of it
// comes from the note.
type AvoidableRule struct {
	Name, Page, Read string
	// Pays starts the sentence that names the resource and the price, Lacks says
	// what the plan does not have, and Ends what adding it does.
	Pays, Lacks, Ends string
	// Check is what a person looks at first, in words, by its kind.
	Check map[string]string
	// Running is the kind of Check that is only for a resource that runs.
	Running string
}

// AvoidableFound is the avoidable_charges object of a check's result.
type AvoidableFound struct {
	Entries        []AvoidableEntry `json:"entries"`
	EntriesOmitted int              `json:"entries_omitted"`
}

// AvoidableEntry is one block of the configuration and one rule.
type AvoidableEntry struct {
	// Project is the project whose plan holds the block, when the estimate
	// names one.
	Project     string        `json:"project,omitempty"`
	Address     string        `json:"address"`
	Instances   int           `json:"instances"`
	Rule        string        `json:"rule"`
	AlreadyRuns bool          `json:"already_runs"`
	Charge      AvoidableUnit `json:"charge"`
	Add         AddedFor      `json:"add"`
	Page        string        `json:"page"`
	PageRead    string        `json:"page_read"`
	Check       []string      `json:"check"`
	// Words are the rule's. The comment writes them, and the object does not
	// hold them.
	Words AvoidableRule `json:"-"`
}

// AvoidableUnit is the list price of one unit in one price bundle.
type AvoidableUnit struct {
	Currency      string `json:"currency"`
	PricingUnit   string `json:"pricing_unit"`
	ListUnitPrice string `json:"list_unit_price"`
	PriceBundle   string `json:"price_bundle"`
}

// AvoidableCharges is what a report states of the notes' charges, nil when they
// leave nothing to state. One whose rule is not one of rules comes from another
// release and is left out, as is one leftOut says the repository turns off.
func (n Notes) AvoidableCharges(rules []AvoidableRule, leftOut func(address string) bool) *AvoidableFound {
	return n.avoidableCharges(rules, leftOut, maxEntries)
}

// EveryAvoidableCharge is AvoidableCharges with no bound on the entries.
func (n Notes) EveryAvoidableCharge(rules []AvoidableRule, leftOut func(address string) bool) *AvoidableFound {
	return n.avoidableCharges(rules, leftOut, math.MaxInt)
}

func (n Notes) avoidableCharges(rules []AvoidableRule, leftOut func(address string) bool, most int) *AvoidableFound {
	found := &AvoidableFound{}
	for _, note := range n {
		if note.Avoidable == nil {
			continue
		}
		found.EntriesOmitted += note.Avoidable.Omitted
		for _, charge := range note.Avoidable.Charges {
			at := slices.IndexFunc(rules, func(rule AvoidableRule) bool { return rule.Name == charge.Rule })
			address := clean(charge.Address, outsideAddress, maxAddress)
			if at < 0 || leftOut(address) {
				continue
			}
			rule := rules[at]
			entry := AvoidableEntry{
				Project: note.Project,
				Address: address, Instances: charge.Instances, Rule: rule.Name, AlreadyRuns: charge.Runs,
				Charge: AvoidableUnit{Currency: note.Currency, PricingUnit: charge.Unit, ListUnitPrice: charge.UnitPrice, PriceBundle: note.PriceBundle},
				Add:    charge.Add, Page: rule.Page, PageRead: rule.Read, Check: []string{}, Words: rule,
			}
			for kind := range rule.Check {
				if kind != rule.Running || charge.Runs {
					entry.Check = append(entry.Check, kind)
				}
			}
			slices.Sort(entry.Check)
			found.Entries = append(found.Entries, entry)
		}
	}
	if len(found.Entries) == 0 {
		return nil
	}
	slices.SortStableFunc(found.Entries, func(a, b AvoidableEntry) int {
		return cmp.Or(cmp.Compare(a.Address, b.Address), cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Project, b.Project))
	})
	if past := len(found.Entries) - most; past > 0 {
		found.Entries, found.EntriesOmitted = found.Entries[:most], found.EntriesOmitted+past
	}
	return found
}
