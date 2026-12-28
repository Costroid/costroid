package focusfile

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

// NotStated stands in for a text column the row contract requires and the
// estimate does not fill.
const NotStated = notStated

// The notes an estimate that states more than its figure adds to
// ChargeDescription, after the resource it is for. The comment reads them
// back, so each has one fixed form. No name or id holds the separator
// between notes, so none can add a note of its own.
const (
	projectNote  = "project "
	priorNote    = "prior monthly cost "
	changeNote   = "monthly change "
	oneSidedNote = "change priced on one side "
	// lostPriorNote does not open as priorNote does: a release before
	// 1.0.0-alpha.74 would read it as a prior cost it cannot make out.
	lostPriorNote      = "cost before the change of resources with no price after it "
	unpricedNote       = "changed parts with no price "
	unmatchedNote      = "unmatched resources "
	leftOutNote        = "components left out "
	currencyStatedNote = "currency stated by the workflow"
	changesNote        = "estimate of the resources that change alone"
	partNote           = "estimate of part of the resources"
	assumedImageNote   = "image before the change assumed"
)

// pricesAge is the note of an estimate whose prices are older than its
// plan by more than StaleWarning days.
var pricesAge = regexp.MustCompile(`^prices ([1-9][0-9]{0,5}) days older than the plan$`)

// spotNote is the note of a figure priced from a Spot price, which the
// provider changes as often as daily, and the day the price was read.
var spotNote = regexp.MustCompile(`^Spot price read on ([0-9]{4}-[0-9]{2}-[0-9]{2}), which the provider may change any day$`)

// noLongerUsed ends the SkuMeter of a row at zero that names a SKU a part of
// the resource leaves.
const noLongerUsed = ", no longer used"

// LeftMeter is the SkuMeter of the row of a SKU that the component leaves.
func LeftMeter(component string) string { return component + noLongerUsed }

// IsLeftMeter says that a SkuMeter is one LeftMeter writes.
func IsLeftMeter(meter string) bool { return strings.HasSuffix(meter, noLongerUsed) }

// CutLeftMeter is the component of a SkuMeter that LeftMeter wrote, and whether
// it wrote it.
func CutLeftMeter(meter string) (component string, left bool) {
	return strings.CutSuffix(meter, noLongerUsed)
}

// StaleWarning and Stale are the days by which an estimate's prices may be
// older than its plan before the comment says so, and before it says they
// are stale.
const (
	StaleWarning = 35
	Stale        = 90
)

var (
	unmatchedPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,8}) of (0|[1-9][0-9]{0,8})$`)
	countPattern     = regexp.MustCompile(`^[1-9][0-9]{0,8}$`)
	signedAmount     = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?$`)
)

// What an estimate holds that does not hold every resource. The words are
// those of the result object's estimates.covers.
const (
	// CoversChanges is the resources the change creates, changes or removes,
	// because the plan lists no others, as a change set does.
	CoversChanges = "changes"
	// CoversPart is some of the resources, because the plan says that it
	// leaves others out, as one made with a target does.
	CoversPart = "part"
)

// Narrower is what two estimates hold together that hold a and b: part of the
// resources when either does, and then the changes when either does.
func Narrower(a, b string) string {
	for _, covers := range []string{CoversPart, CoversChanges} {
		if a == covers || b == covers {
			return covers
		}
	}
	return ""
}

// Notes are what an estimate states beside its figure: the monthly cost
// before the change and the change itself, the resources it could not match
// to a price, and whether the workflow, not the estimate, stated the currency.
type Notes struct {
	// Project is the project whose plan holds the resource, as ProjectName
	// writes it, and empty when the estimate names none.
	Project string
	// Prior and Change are nil when the estimate states neither.
	Prior, Change *decimal.Decimal
	// OneSided is how much of Change comes from parts with a price on one
	// side of the change only, so that nobody knows what the change does to
	// their cost.
	OneSided decimal.Decimal
	// LostPrior is what the resources of the plan that have no price after the
	// change cost before it. They have no row of their own, and neither Prior
	// nor Change holds it.
	LostPrior decimal.Decimal
	// UnpricedChanges counts the parts the change adds or changes that have
	// no price, or a price on one side only.
	UnpricedChanges int
	// Resources counts the resources the estimate looked at, and Unmatched
	// those it matched to no price. Both 0 when it states no count.
	Resources, Unmatched int
	// LeftOut counts the components of priced resources the estimate left
	// out of its figure, 0 when it states no count.
	LeftOut int
	// CurrencyStated says the estimate names no currency, and the workflow
	// stated it.
	CurrencyStated bool
	// Covers is what the estimate holds when that is not every resource,
	// CoversChanges or CoversPart, and empty otherwise.
	Covers string
	// PricesAge is the days by which the prices are older than the plan,
	// when that is more than StaleWarning, and 0 otherwise.
	PricesAge int
	// SpotRead, when set, is the day, as 2026-12-15, the Spot price of the
	// figure was read: a price the provider may change on any day.
	SpotRead string
	// AssumedImage says that the plan does not hold an image that ran before
	// the change, and that the estimate took it to be like the one after it.
	AssumedImage bool
	// Priced, when set, names the prices the figure came from and how much
	// of it rests on what the plan states, in a sentence for people. The
	// row's tags state both for code, and ReadNotes does not read it back.
	Priced *Priced
}

// Priced is the note of a figure Costroid priced from a price bundle: the
// bundle, its manifest's SHA-256, the figure's quality, and the reasons for
// it, as one sentence a person reads.
type Priced struct {
	BundleID, ManifestSHA256 string
	// Quality is complete, assumed_usage, defaulted_attribute or unsupported.
	Quality string
	// Reasons say what the quality rests on, empty when it is complete.
	Reasons string
}

// String is the note's sentence, as
// "Estimated from price bundle 0123456789abcdef (manifest sha256 ...),
// quality assumed_usage: operating_system defaulted to Linux".
func (p Priced) String() string {
	text := fmt.Sprintf("Estimated from price bundle %s (manifest sha256 %s), quality %s", p.BundleID, p.ManifestSHA256, p.Quality)
	if p.Reasons != "" {
		text += ": " + p.Reasons
	}
	return text
}

// Describe writes ChargeDescription for an estimate of the resource id: the
// id, then each note the estimate states.
func (n Notes) Describe(id string) string {
	return n.describe(resourceIDNote + oneNote(id))
}

// DescribeName writes ChargeDescription for an estimate of the resource
// named, as a plan addresses it: the name, then each note the estimate
// states. An estimate of a plan with no resource names none.
func (n Notes) DescribeName(name string) string {
	if name == "" {
		return n.describe("")
	}
	return n.describe(resourceNameNote + oneNote(name))
}

func (n Notes) describe(resource string) string {
	var notes []string
	if resource != "" {
		notes = append(notes, resource)
	}
	if n.Project != "" {
		notes = append(notes, projectNote+n.Project)
	}
	if n.Priced != nil {
		notes = append(notes, n.Priced.String())
	}
	if n.Prior != nil && n.Change != nil {
		notes = append(notes, priorNote+n.Prior.String(), changeNote+n.Change.String())
		if n.OneSided.Sign() != 0 {
			notes = append(notes, oneSidedNote+n.OneSided.String())
		}
		if n.LostPrior.Sign() > 0 {
			notes = append(notes, lostPriorNote+n.LostPrior.String())
		}
	}
	if n.UnpricedChanges > 0 {
		notes = append(notes, fmt.Sprintf("%s%d", unpricedNote, n.UnpricedChanges))
	}
	if n.Resources > 0 {
		notes = append(notes, fmt.Sprintf("%s%d of %d", unmatchedNote, n.Unmatched, n.Resources))
	}
	if n.LeftOut > 0 {
		notes = append(notes, fmt.Sprintf("%s%d", leftOutNote, n.LeftOut))
	}
	if n.CurrencyStated {
		notes = append(notes, currencyStatedNote)
	}
	switch n.Covers {
	case CoversChanges:
		notes = append(notes, changesNote)
	case CoversPart:
		notes = append(notes, partNote)
	}
	if n.AssumedImage {
		notes = append(notes, assumedImageNote)
	}
	if n.PricesAge > StaleWarning {
		notes = append(notes, fmt.Sprintf("prices %d days older than the plan", n.PricesAge))
	}
	if n.SpotRead != "" {
		notes = append(notes, fmt.Sprintf("Spot price read on %s, which the provider may change any day", n.SpotRead))
	}
	return strings.Join(notes, noteSeparator)
}

// ReadNotes reads the notes back from ChargeDescription. A note that does not
// read in its one form is left out, as text of the estimate's own.
func ReadNotes(description string) Notes {
	var notes Notes
	var prior, change, oneSided, lostPrior *decimal.Decimal
	for _, note := range strings.Split(description, noteSeparator) {
		switch {
		case note == currencyStatedNote:
			notes.CurrencyStated = true
		case note == assumedImageNote:
			notes.AssumedImage = true
		case note == changesNote:
			notes.Covers = Narrower(notes.Covers, CoversChanges)
		case note == partNote:
			notes.Covers = Narrower(notes.Covers, CoversPart)
		case strings.HasPrefix(note, projectNote) && IsProjectName(strings.TrimPrefix(note, projectNote)):
			notes.Project = strings.TrimPrefix(note, projectNote)
		case strings.HasPrefix(note, lostPriorNote):
			lostPrior = readSigned(strings.TrimPrefix(note, lostPriorNote), false)
		case strings.HasPrefix(note, priorNote):
			prior = readSigned(strings.TrimPrefix(note, priorNote), false)
		case strings.HasPrefix(note, changeNote):
			change = readSigned(strings.TrimPrefix(note, changeNote), true)
		case strings.HasPrefix(note, oneSidedNote):
			oneSided = readSigned(strings.TrimPrefix(note, oneSidedNote), true)
		case strings.HasPrefix(note, unpricedNote) && countPattern.MatchString(strings.TrimPrefix(note, unpricedNote)):
			notes.UnpricedChanges, _ = strconv.Atoi(strings.TrimPrefix(note, unpricedNote))
		case strings.HasPrefix(note, unmatchedNote):
			notes.Unmatched, notes.Resources = readUnmatched(strings.TrimPrefix(note, unmatchedNote))
		case strings.HasPrefix(note, leftOutNote) && countPattern.MatchString(strings.TrimPrefix(note, leftOutNote)):
			notes.LeftOut, _ = strconv.Atoi(strings.TrimPrefix(note, leftOutNote))
		case spotNote.MatchString(note):
			if day := spotNote.FindStringSubmatch(note)[1]; validDay(day) {
				notes.SpotRead = day
			}
		case pricesAge.MatchString(note):
			if days, _ := strconv.Atoi(pricesAge.FindStringSubmatch(note)[1]); days > StaleWarning {
				notes.PricesAge = days
			}
		}
	}
	if prior != nil && change != nil {
		notes.Prior, notes.Change = prior, change
		if oneSided != nil {
			notes.OneSided = *oneSided
		}
		if lostPrior != nil {
			notes.LostPrior = *lostPrior
		}
	}
	return notes
}

// Increase is what the change adds over the parts with a price on both sides
// of it, nil when the notes state no change.
func (n Notes) Increase() *decimal.Decimal {
	if n.Prior == nil || n.Change == nil {
		return nil
	}
	increase := n.Change.Sub(n.OneSided)
	return &increase
}

// oneNote writes a name or an id as one note: a semicolon in it becomes a
// comma, so the text after it cannot read as a note.
func oneNote(text string) string {
	return strings.ReplaceAll(text, ";", ",")
}

// readSigned reads an amount a note states, nil when it does not read. Only
// a change can be negative.
func readSigned(text string, signed bool) *decimal.Decimal {
	negative := strings.HasPrefix(text, "-")
	if !signedAmount.MatchString(text) || negative && !signed {
		return nil
	}
	amount, err := readAmount(strings.TrimPrefix(text, "-"))
	if err != nil {
		return nil
	}
	if negative {
		amount = decimal.Decimal{}.Sub(amount)
	}
	return &amount
}

// readUnmatched reads "N of M", with N at most M and M above 0, and 0 and 0
// when it does not read.
func readUnmatched(text string) (unmatched, resources int) {
	parts := unmatchedPattern.FindStringSubmatch(text)
	if parts == nil {
		return 0, 0
	}
	unmatched, _ = strconv.Atoi(parts[1])
	resources, _ = strconv.Atoi(parts[2])
	if resources == 0 || unmatched > resources {
		return 0, 0
	}
	return unmatched, resources
}

// EstimateTags are the tags of an estimate's row from the source named: the
// CI system's join keys, the source and the basis, and the grades of a row
// nothing holds and nothing verified.
func EstimateTags(source string, ciTags map[string]string) map[string]string {
	tags := map[string]string{
		focus.TagCostSource:       source,
		focus.TagCostBasis:        Basis,
		focus.TagAttributionGrade: "unattributed",
		focus.TagEnforcementGrade: "none",
		focus.TagRunIdentity:      "unverified",
	}
	for key, value := range ciTags {
		tags[key] = value
	}
	return tags
}

// validDay says whether a text is a day of the calendar, as 2026-12-15.
func validDay(text string) bool {
	_, err := time.Parse(time.DateOnly, text)
	return err == nil
}
