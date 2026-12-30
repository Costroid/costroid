package opportunity

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"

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
	Address string `json:"address"`
	// Construct is the path of the CDK construct that makes the resource.
	Construct string           `json:"construct,omitempty"`
	Instances int              `json:"instances"`
	Rule      string           `json:"rule"`
	Runs      bool             `json:"already_runs,omitempty"`
	Settings  []CheaperSetting `json:"settings"`
	Until     string           `json:"until,omitempty"`
	// Less is the sum over the instances, and Quality the worst of theirs.
	Less    string `json:"list_cost_decrease"`
	Quality string `json:"quality"`
	// Place is where the settings are written, nil where they cannot be changed
	// in one place, or where costroid.yml asks for no suggestions.
	Place *Place `json:"place,omitempty"`
}

// Place is the file of the repository that writes a block.
type Place struct {
	// File is its path from the repository's root, and SHA256 the digest of the
	// text the plan was made from.
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
}

// maxPath bounds a path of the repository, in bytes.
const maxPath = 512

// IsPath says that the text is a path a note holds: one from the repository's
// root that stays in it, of characters that print.
func IsPath(name string) bool {
	return len(name) <= maxPath && fs.ValidPath(name) && !strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) || r == '\\' })
}

// CheaperSetting is one setting, what the plan states and the value to give
// it. Each value is the JSON of a text, a whole number or a bool, and From is
// null where the plan states nothing.
type CheaperSetting struct {
	Path string          `json:"path"`
	From json.RawMessage `json:"from"`
	To   json.RawMessage `json:"to"`
}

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
	if o.Construct != "" && !bounded(o.Construct, maxAddress) {
		return errors.New("a cheaper setting's construct is longer than an address")
	}
	if len(o.Settings) == 0 || len(o.Settings) > maxSettings {
		return errors.New("a cheaper setting names no setting")
	}
	for _, setting := range o.Settings {
		if !pathPattern.MatchString(setting.Path) || !valuePattern.Match(setting.To) || string(setting.From) != "null" && !valuePattern.Match(setting.From) {
			return errors.New("a cheaper setting is not one a rule gives")
		}
	}
	if o.Place != nil && (!IsPath(o.Place.File) || o.Place.File == "." || !planPattern.MatchString(o.Place.SHA256)) {
		return errors.New("a cheaper setting is written in no file of the repository")
	}
	if o.Until != "" && !instantPattern.MatchString(o.Until) {
		return errors.New("a cheaper setting holds until no instant")
	}
	less, err := decimal.Parse(o.Less)
	if err != nil || !lessPattern.MatchString(o.Less) || less.Sign() <= 0 || !slices.Contains(qualities, o.Quality) {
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
	return qualities[max(slices.Index(qualities, a), slices.Index(qualities, b), 0)]
}

// CheaperRule is what a report says of a rule the program carries. None of it
// comes from the note.
type CheaperRule struct {
	Name, Page, Read string
	// Keeps says what stays the same, and Down when the change takes a resource
	// that runs down, empty where it does not. Now and Product are set for a rule that
	// offers a resource that runs an upgrade: what it does now, and what its
	// new version is one of. Support says the value offered is a version.
	Keeps, Down, Now, Product string
	Support                   bool
	// MadeFrom says that the instances made from the resource pay, and not the
	// resource itself.
	MadeFrom bool
	// Does says what a change does to a resource that runs, Steps that its
	// provider takes a new version one at a time, and Before what has to be done
	// first, with ApplyPage the provider's page of all three. Look is why such a
	// resource gets no figure, and is there in their place.
	Does, Steps, Before, Look, ApplyPage string
	// Check is what a person looks at first, in words, by its kind.
	Check map[string]string
	// Suggests is set for a rule whose settings a report can offer as a
	// suggestion.
	Suggests *Suggests
}

// Suggests is what a suggestion of a rule changes. A note's own words for it are
// held to these, because the job that writes the note is not the one that posts.
type Suggests struct {
	// Type is the resource type, Paths the settings, and To the first one's
	// value as JSON.
	Type  string
	Paths []string
	To    string
}

// changes says that the settings are those of the rule, and that no value but the
// first one is a text.
func (s *Suggests) changes(settings []CheaperSetting) bool {
	return s != nil && string(settings[0].To) == s.To &&
		slices.EqualFunc(settings, s.Paths, func(setting CheaperSetting, path string) bool { return setting.Path == path }) &&
		!slices.ContainsFunc(settings[1:], func(setting CheaperSetting) bool { return setting.To[0] == '"' })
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
	// Project is the project whose plan holds the block, when the estimate
	// names one.
	Project     string           `json:"project,omitempty"`
	Address     string           `json:"address"`
	Construct   string           `json:"construct,omitempty"`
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
	// Place is where a suggestion of the settings stands, nil where there is
	// none to make. The object does not hold it.
	Place *Place `json:"-"`
}

// place is where a suggestion of the offer stands, nil where there is none to
// make. Another plan of the same directory, as of another workspace, has to take
// the same settings for the block, because one change of the file is a change of
// both.
func (n Notes) place(of Note, offer CheaperOffer, rule CheaperRule) *Place {
	if offer.Place == nil || !rule.Suggests.changes(offer.Settings) || path.Dir(offer.Place.File) != of.Directory {
		return nil
	}
	for _, other := range n {
		if other.Directory != of.Directory {
			continue
		}
		if other.Cheaper == nil || !slices.ContainsFunc(other.Cheaper.Offers, func(same CheaperOffer) bool {
			return same.Rule == offer.Rule && same.Address == offer.Address && same.Place != nil && *same.Place == *offer.Place &&
				slices.EqualFunc(same.Settings, offer.Settings, CheaperSetting.same)
		}) {
			return nil
		}
	}
	return offer.Place
}

func (s CheaperSetting) same(other CheaperSetting) bool {
	return s.Path == other.Path && bytes.Equal(s.From, other.From) && bytes.Equal(s.To, other.To)
}

// addCheaper adds the note's offers to what the report found.
func (n Notes) addCheaper(note Note, found *CheaperFound, rules []CheaperRule, leftOut func(address string) bool) {
	if note.Cheaper == nil {
		return
	}
	found.EntriesOmitted += note.Cheaper.Omitted
	found.NotOffered.ConditionUnknown += note.Cheaper.Unknown
	for _, offer := range note.Cheaper.Offers {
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
			Project: note.Project,
			Address: address, Construct: CleanAddress(offer.Construct), Instances: offer.Instances, Rule: rule.Name, AlreadyRuns: offer.Runs, Settings: offer.Settings,
			Page: rule.Page, PageRead: rule.Read, Check: []string{}, Words: rule, Place: n.place(note, offer, rule),
			Change: Change{
				Currency: note.Currency, ChargePeriodStart: note.Start, ChargePeriodEnd: note.End, CostBasis: "estimate",
				ListCostDecrease: offer.Less, Quality: offer.Quality, PriceBundle: note.PriceBundle,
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
}

// CompareLess orders two figures an offer states.
func CompareLess(a, b string) int {
	one, _ := decimal.Parse(a)
	other, _ := decimal.Parse(b)
	return one.Cmp(other)
}
