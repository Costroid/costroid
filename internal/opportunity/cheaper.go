package opportunity

import (
	"cmp"
	"encoding/json"
	"errors"
	"regexp"
	"slices"

	"github.com/Costroid/costroid/internal/decimal"
)

// CheaperNote is the part of the note about the settings that give at least
// the same for a lower list price.
type CheaperNote struct {
	// Offers are the largest first, and at most MaxCheaper of them. Omitted
	// counts the ones past it.
	Offers  []CheaperOffer `json:"offers,omitempty"`
	Omitted int            `json:"omitted,omitempty"`
	// Unknown counts the resources one rule or more has no offer for because
	// the plan does not state a value it reads.
	Unknown int `json:"condition_unknown,omitempty"`
}

// MaxCheaper bounds the offers a note names.
const MaxCheaper = 200

// maxSettings bounds the settings of one offer.
const maxSettings = 4

// CheaperOffer is what one rule offers one block of the configuration: the
// resources of it that take the same settings.
type CheaperOffer struct {
	// Address is the resource's, and the block's where Instances is above 1.
	Address   string           `json:"address"`
	Instances int              `json:"instances"`
	Rule      string           `json:"rule"`
	Runs      bool             `json:"already_runs,omitempty"`
	Settings  []CheaperSetting `json:"settings"`
	Until     string           `json:"until,omitempty"`
	// Less is the sum over the instances, and Quality the worst of theirs.
	Less    string `json:"list_cost_decrease"`
	Quality string `json:"quality"`
}

// CheaperSetting is one setting, what the plan states and the value to give
// it. Each value is the JSON of a text, a whole number or a bool, and From is
// null where the plan states nothing.
type CheaperSetting struct {
	Path string          `json:"path"`
	From json.RawMessage `json:"from"`
	To   json.RawMessage `json:"to"`
}

// Defaulted is the quality of a figure with a part priced on a default. An
// opportunity has no such figure, and an offer of a rule's states it.
const Defaulted = "defaulted_attribute"

// cheaperQualities are the qualities of an offer's figure, the best first.
var cheaperQualities = []string{Complete, AssumedUsage, Defaulted}

var (
	rulePattern  = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	pathPattern  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.\[\]]{0,95}$`)
	valuePattern = regexp.MustCompile(`^(?:true|false|0|[1-9][0-9]{0,17}|"[A-Za-z0-9][A-Za-z0-9._:/+_-]{0,47}")$`)
)

func (n *CheaperNote) check() error {
	if n == nil {
		return nil
	}
	if len(n.Offers) > MaxCheaper || n.Omitted < 0 || n.Omitted > 1_000_000 || n.Unknown < 0 || n.Unknown > 1_000_000 {
		return errors.New("it states more cheaper settings than a note holds")
	}
	for _, offer := range n.Offers {
		if err := offer.check(); err != nil {
			return err
		}
	}
	return nil
}

func (o CheaperOffer) check() error {
	if !bounded(o.Address, maxAddress) || !rulePattern.MatchString(o.Rule) || o.Instances < 1 || o.Instances > 1_000_000 {
		return errors.New("a cheaper setting has no resource or no rule")
	}
	if len(o.Settings) == 0 || len(o.Settings) > maxSettings {
		return errors.New("a cheaper setting names no setting")
	}
	for _, setting := range o.Settings {
		if !pathPattern.MatchString(setting.Path) || !valuePattern.Match(setting.To) || string(setting.From) != "null" && !valuePattern.Match(setting.From) {
			return errors.New("a cheaper setting is not one a rule gives")
		}
	}
	if o.Until != "" && !instantPattern.MatchString(o.Until) {
		return errors.New("a cheaper setting holds until no instant")
	}
	less, err := decimal.Parse(o.Less)
	if err != nil || !lessPattern.MatchString(o.Less) || less.Sign() <= 0 || !slices.Contains(cheaperQualities, o.Quality) {
		return errors.New("a cheaper setting's figure is no amount above zero of a quality the report knows")
	}
	return nil
}

// SettingValue writes a value as a CheaperSetting holds it, null for one that
// is no text, whole number or bool of its form.
func SettingValue(value any) json.RawMessage {
	text, err := json.Marshal(value)
	if err != nil || !valuePattern.Match(text) {
		return json.RawMessage("null")
	}
	return text
}

// Worse is the worse of two qualities of an offer's figure.
func Worse(a, b string) string {
	return cheaperQualities[max(slices.Index(cheaperQualities, a), slices.Index(cheaperQualities, b), 0)]
}

// CheaperRule is what a report says of a rule the program carries. None of it
// comes from the note.
type CheaperRule struct {
	Name, Page, Read string
	// Keeps says what stays the same. Now and Product are set for a rule that
	// offers a resource that runs an upgrade: what it does now, and what its
	// new version is one of. Support says the value offered is a version.
	Keeps, Now, Product string
	Support             bool
	// MadeFrom says that the instances made from the resource pay, and not the
	// resource itself.
	MadeFrom bool
	// Check is what a person looks at first, in words, by its kind.
	Check map[string]string
}

// CheaperFound is the cheaper_settings object of a check's result.
type CheaperFound struct {
	Entries        []CheaperEntry `json:"entries"`
	EntriesOmitted int            `json:"entries_omitted"`
	NotOffered     NotOffered     `json:"not_offered"`
}

// NotOffered counts the resources that leave out a value a rule reads, once
// each, and the offers the repository turns off, once per resource and rule.
type NotOffered struct {
	ConditionUnknown int `json:"condition_unknown"`
	TurnedOff        int `json:"turned_off"`
}

// CheaperEntry is one block of the configuration and one rule.
type CheaperEntry struct {
	Address     string           `json:"address"`
	Instances   int              `json:"instances"`
	Rule        string           `json:"rule"`
	AlreadyRuns bool             `json:"already_runs"`
	Settings    []CheaperSetting `json:"settings"`
	Page        string           `json:"page"`
	PageRead    string           `json:"page_read"`
	Check       []string         `json:"check"`
	Until       *string          `json:"until"`
	Change      Change           `json:"change"`
	// Words are the rule's. The comment writes them, and the object does not
	// hold them.
	Words CheaperRule `json:"-"`
}

// CheaperSettings is what a report states of the note's offers, nil when they
// leave nothing to state. An offer whose rule is not one of rules comes from
// another release and is left out, as is one leftOut says the repository turns
// off, which is counted.
func (n Note) CheaperSettings(rules []CheaperRule, leftOut func(address string) bool) *CheaperFound {
	if n.Cheaper == nil {
		return nil
	}
	found := &CheaperFound{Entries: []CheaperEntry{}, EntriesOmitted: n.Cheaper.Omitted, NotOffered: NotOffered{ConditionUnknown: n.Cheaper.Unknown}}
	for _, offer := range n.Cheaper.Offers {
		at := slices.IndexFunc(rules, func(rule CheaperRule) bool { return rule.Name == offer.Rule })
		if at < 0 {
			continue
		}
		rule := rules[at]
		address := clean(offer.Address, outsideAddress, maxAddress)
		if leftOut(address) {
			found.NotOffered.TurnedOff += offer.Instances
			continue
		}
		entry := CheaperEntry{
			Address: address, Instances: offer.Instances, Rule: rule.Name, AlreadyRuns: offer.Runs, Settings: offer.Settings,
			Page: rule.Page, PageRead: rule.Read, Check: []string{}, Words: rule,
			Change: Change{
				Currency: n.Currency, ChargePeriodStart: n.Start, ChargePeriodEnd: n.End, CostBasis: "estimate",
				ListCostDecrease: offer.Less, Quality: offer.Quality, PriceBundle: n.PriceBundle,
			},
		}
		for kind := range rule.Check {
			entry.Check = append(entry.Check, kind)
		}
		slices.Sort(entry.Check)
		if offer.Until != "" {
			entry.Until = &offer.Until
		}
		found.Entries = append(found.Entries, entry)
	}
	slices.SortStableFunc(found.Entries, func(a, b CheaperEntry) int {
		return cmp.Or(CompareLess(b.Change.ListCostDecrease, a.Change.ListCostDecrease), cmp.Compare(a.Address, b.Address), cmp.Compare(a.Rule, b.Rule))
	})
	if past := len(found.Entries) - maxEntries; past > 0 {
		found.Entries, found.EntriesOmitted = found.Entries[:maxEntries], found.EntriesOmitted+past
	}
	if len(found.Entries) == 0 && found.NotOffered.TurnedOff > 0 {
		// The ones past the note's bound were turned off with the rest.
		found.EntriesOmitted, found.NotOffered.TurnedOff = 0, found.NotOffered.TurnedOff+found.EntriesOmitted
	}
	if len(found.Entries)+found.EntriesOmitted+found.NotOffered.ConditionUnknown+found.NotOffered.TurnedOff == 0 {
		return nil
	}
	return found
}

// CompareLess orders two figures an offer states.
func CompareLess(a, b string) int {
	one, _ := decimal.Parse(a)
	other, _ := decimal.Parse(b)
	return one.Cmp(other)
}
