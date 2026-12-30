package opportunity

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
)

// MaxNoteBytes bounds the note a report reads: MaxAsked resources, each id
// at its longest, and room for what the note says of each.
const MaxNoteBytes = 1 << 20

// Note is what infra estimate leaves beside the rows for the report: the
// resources the pull request changes, the ids the bill writes for them, and
// what the change does about each waste a mapping knows. The job that
// estimates holds no key to the platform, and the report holds no plan, so
// the note is where the two meet. The agent's job writes it, so ParseNote
// takes each field in its one form.
type Note struct {
	// Plan is the SHA-256 of the plan the note is of.
	Plan string `json:"plan_sha256"`
	// Project is the project the plan is of, when the estimate names one.
	Project string `json:"project,omitempty"`
	// Directory is the one that holds the plan's configuration, from the
	// repository's root, where costroid.yml asks for suggestions.
	Directory string `json:"directory,omitempty"`
	// PriceBundle, Currency, Start, End and PricesFrom say how the figures
	// were made: the bundle and its manifest's digest, the month priced with
	// End exclusive, and the day the oldest price list was published.
	PriceBundle string `json:"price_bundle"`
	Currency    string `json:"currency"`
	Start       string `json:"charge_period_start"`
	End         string `json:"charge_period_end"`
	PricesFrom  string `json:"prices_from,omitempty"`
	// Withheld says the note names no resource, because the repository is
	// not known to be private and does not turn opportunities on.
	Withheld  bool      `json:"withheld,omitempty"`
	Resources Resources `json:"resources"`
	Changed   []Changed `json:"changed,omitempty"`
	// Cheaper is what the rules offer the resources the plan adds or changes,
	// nil when they had nothing to say. It names no id of the bill, so a
	// withheld note holds it too.
	Cheaper *CheaperNote `json:"cheaper_settings,omitempty"`
	// Avoidable is what a free resource would end of what they pay for their
	// use, nil when no rule found a charge. A withheld note holds it too.
	Avoidable *AvoidableNote `json:"avoidable_charges,omitempty"`
}

// Changed is one resource the pull request changes.
type Changed struct {
	Address string `json:"address"`
	// Construct is the path of the CDK construct that makes the resource.
	Construct string `json:"construct,omitempty"`
	BillID    string `json:"bill_id"`
	// MoreBillIDs are the other ids the bill charges the resource under, as
	// those of a cache group's nodes after the first.
	MoreBillIDs []string `json:"more_bill_ids,omitempty"`
	Wastes      []Waste  `json:"wastes,omitempty"`
	// Set are settings that a list of cheaper ones can name, as they stand after
	// a change that makes one of them or more, and Billed the ids the bill
	// charges for them. Both are there or neither.
	Set    []Set    `json:"set,omitempty"`
	Billed []string `json:"billed,omitempty"`
}

func (c Changed) billIDs() []string { return append([]string{c.BillID}, c.MoreBillIDs...) }

// billedAs says the id is one of the resource's, in any letter case.
func (c Changed) billedAs(id string) bool {
	return slices.ContainsFunc(c.billIDs(), func(own string) bool { return fold(own) == fold(id) })
}

// Set is one setting after the change, its value the JSON of a text, a whole
// number or a bool, and whether the change gave it the value.
type Set struct {
	Path    string          `json:"path"`
	To      json.RawMessage `json:"to"`
	Changed bool            `json:"changed"`
}

// The values of a Waste's Change.
const (
	Absent = "absent"
	Kept   = "kept"
	Ended  = "ended"
)

// Waste is what the change does about one kind of waste, and the setting
// that ends one it keeps.
type Waste struct {
	Pattern    string `json:"pattern"`
	Change     string `json:"change"`
	Setting    string `json:"setting,omitempty"`
	Value      string `json:"value,omitempty"`
	ValueUntil string `json:"value_until,omitempty"`
	// Less is the figure and Quality its quality, or Reason is why there is
	// none.
	Less    string `json:"list_cost_decrease,omitempty"`
	Quality string `json:"quality,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// The qualities a figure can have, as costroid/estimate_quality names them.
const (
	Complete     = "complete"
	AssumedUsage = "assumed_usage"
	// Defaulted is of a figure with a part priced on a default, because the
	// plan does not state a value.
	Defaulted = "defaulted_attribute"
)

var (
	planPattern     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	bundlePattern   = regexp.MustCompile(`^[0-9a-f]{16}@sha256:[0-9a-f]{64}$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
	instantPattern  = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])T([01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9]Z$`)
	lessPattern     = regexp.MustCompile(`^[0-9]{1,26}(\.[0-9]{1,12})?$`)
	// qualities stand the best first.
	qualities = []string{Complete, AssumedUsage, Defaulted}
	// reasons hold defaulted_attribute for a note of an earlier release, which
	// stated no figure that rests on a default.
	reasons = []string{"unsupported", Defaulted, "not_lower"}
)

// maxBillID is the longest id a query names, in characters.
const maxBillID = 2048

// ParseNote reads a note and refuses one with a field out of its form.
func ParseNote(data []byte) (Note, error) {
	if len(data) > MaxNoteBytes {
		return Note{}, fmt.Errorf("it is over %d bytes", MaxNoteBytes)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var note Note
	if err := decoder.Decode(&note); err != nil {
		return Note{}, err
	}
	return note, note.check()
}

func (n Note) check() error {
	if !planPattern.MatchString(n.Plan) {
		return errors.New("it names no plan")
	}
	if n.Project != "" && !focusfile.IsProjectName(n.Project) {
		return errors.New("it names a project in no form an estimate writes")
	}
	if n.Directory != "" && !IsPath(n.Directory) {
		return errors.New("it names a directory outside the repository")
	}
	if !bundlePattern.MatchString(n.PriceBundle) || !currencyPattern.MatchString(n.Currency) {
		return errors.New("it names no price bundle or no currency")
	}
	if !instantPattern.MatchString(n.Start) || !instantPattern.MatchString(n.End) || n.Start >= n.End {
		return errors.New("it states no charge period")
	}
	if _, err := time.Parse(time.DateOnly, n.PricesFrom); n.PricesFrom != "" && err != nil {
		return errors.New("its prices are from no day")
	}
	r := n.Resources
	for _, count := range []int{r.Asked, r.NoBillID, r.NoRule, r.PastBound, r.Unchanged} {
		if count < 0 || count > 1_000_000 {
			return errors.New("it states a count out of range")
		}
	}
	if r.Asked > MaxAsked || n.Withheld && len(n.Changed) > 0 || !n.Withheld && len(n.Changed) != r.Asked {
		return errors.New("it does not name the resources it counts")
	}
	asked := 0
	for _, resource := range n.Changed {
		ids := resource.billIDs()
		if !bounded(resource.Address, maxAddress) || slices.ContainsFunc(ids, func(id string) bool { return !bounded(id, maxBillID) }) {
			return errors.New("a resource has no address or no id")
		}
		if resource.Construct != "" && !bounded(resource.Construct, maxAddress) {
			return errors.New("a resource's construct is longer than an address")
		}
		if asked += len(ids); asked > MaxAsked {
			return fmt.Errorf("its resources have over %d ids", MaxAsked)
		}
		for _, waste := range resource.Wastes {
			if err := waste.check(); err != nil {
				return err
			}
		}
		if err := resource.checkSet(); err != nil {
			return err
		}
	}
	return cmp.Or(n.Cheaper.check(), n.Avoidable.check())
}

// maxSet bounds the settings of one resource, and maxBilled the ids beside its
// own: an Aurora cluster has one for each of its instances, 16 at most.
const (
	maxSet    = 16
	maxBilled = 32
)

// NameSettings gives the resource its settings and their ids, and leaves out a
// setting whose value has no form a note holds. With no id, or more than a note
// holds, it gives none of either.
func (c *Changed) NameSettings(set []Set, billed []string) {
	set = slices.DeleteFunc(set, func(one Set) bool { return !pathPattern.MatchString(one.Path) || !valuePattern.Match(one.To) })
	c.Set, c.Billed = set, billed
	if len(set) == 0 || len(billed) == 0 || c.checkSet() != nil {
		c.Set, c.Billed = nil, nil
	}
}

func (c Changed) checkSet() error {
	if len(c.Set) > maxSet || len(c.Billed) > maxBilled || (len(c.Set) == 0) != (len(c.Billed) == 0) {
		return errors.New("a resource states settings with no id, or more than one resource has")
	}
	for _, id := range c.Billed {
		if !bounded(id, maxBillID) {
			return errors.New("a setting is billed under no id")
		}
	}
	for _, set := range c.Set {
		if !pathPattern.MatchString(set.Path) || !valuePattern.Match(set.To) {
			return errors.New("a setting is not one a rule gives")
		}
	}
	return nil
}

func (w Waste) check() error {
	if !bounded(w.Pattern, maxPattern) || !slices.Contains([]string{Absent, Kept, Ended}, w.Change) {
		return errors.New("a waste has no name, or a change the report does not know")
	}
	if w.Setting == "" {
		if w != (Waste{Pattern: w.Pattern, Change: w.Change}) {
			return errors.New("a waste with no setting states a figure")
		}
		return nil
	}
	if w.Change != Kept || !pathPattern.MatchString(w.Setting) || len(w.Value) > focus.MaxDataLength || !focus.DataPattern.MatchString(w.Value) {
		return errors.New("a setting is not one a remedy gives")
	}
	if w.ValueUntil != "" && !instantPattern.MatchString(w.ValueUntil) {
		return errors.New("a value holds until no instant")
	}
	if w.Reason != "" {
		if !slices.Contains(reasons, w.Reason) || w.Less != "" || w.Quality != "" {
			return errors.New("a figure is refused for no reason the report knows")
		}
		return nil
	}
	less, err := decimal.Parse(w.Less)
	if err != nil || !lessPattern.MatchString(w.Less) || less.Sign() <= 0 || !slices.Contains(qualities, w.Quality) {
		return errors.New("a figure is no amount above zero of a quality the report knows")
	}
	return nil
}

// Instant writes a moment as the note and the result do.
func Instant(at time.Time) string {
	return at.UTC().Format(focus.InstantLayout)
}

// Encode writes the note, one line.
func (n Note) Encode() (string, error) {
	if err := n.check(); err != nil {
		return "", err
	}
	text, err := json.Marshal(n)
	if err != nil {
		return "", err
	}
	if len(text)+1 > MaxNoteBytes {
		return "", fmt.Errorf("it is over %d bytes", MaxNoteBytes)
	}
	return strings.TrimSpace(string(text)) + "\n", nil
}
