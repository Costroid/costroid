package comment

import (
	"errors"
	"slices"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focusfile"
)

// BlockLeftOut names what the estimates of an object leave out, as the note of
// the job that priced the plans says it. The unit price of a part is empty when
// amounts are withheld.
type BlockLeftOut struct {
	// ByUse counts the resources with no fixed monthly charge whose use no one
	// stated.
	ByUse                  int                      `json:"resources_by_use,omitempty"`
	Parts                  []focusfile.MissingPart  `json:"parts,omitempty"`
	PartsOmitted           int                      `json:"parts_omitted,omitempty"`
	UnpricedChanges        []focusfile.UnpricedPart `json:"unpriced_changes,omitempty"`
	UnpricedChangesOmitted int                      `json:"unpriced_changes_omitted,omitempty"`
	// NoPrice is what no price matched, nil where the job does not say.
	NoPrice *BlockNoPrice `json:"no_price,omitempty"`
	// Unchanged is what the month leaves out because the change does not reach it.
	Unchanged *focusfile.Unchanged `json:"unchanged,omitempty"`
}

// BlockNoPrice counts the parts of a plan after the change that no price matched,
// those of them that are a whole resource and those that had a price before the
// change, and names the first of them. Parts is 0 where a figure leaves resources
// out and each of them is charged for a use that nobody stated, or goes with the
// change.
type BlockNoPrice struct {
	Parts     int                     `json:"parts"`
	Resources int                     `json:"resources,omitempty"`
	HadPrice  int                     `json:"had_price,omitempty"`
	Named     []focusfile.NoPricePart `json:"named,omitempty"`
}

// note is the same as the note of the job that priced the plans holds it.
func (n BlockNoPrice) note() focusfile.NoteParts {
	return focusfile.NoteParts{NoPrice: n.Named, NoPriceMore: n.Parts - len(n.Named), HadPrice: n.HadPrice, NoPriceWhole: n.Resources}
}

// blockNoPrice is what no price matched, by this run's note. It is nil where
// nothing lacks a price, unless a figure of Costroid's leaves resources out: a
// reader would take those for resources with none.
func (i Input) blockNoPrice() *BlockNoPrice {
	note := i.EstimateNote
	left := BlockNoPrice{Parts: len(note.NoPrice) + note.NoPriceMore, Resources: note.NoPriceWhole, HadPrice: note.HadPrice, Named: slices.Clone(note.NoPrice)}
	if left.Parts == 0 && !slices.ContainsFunc(i.Ledger.Infrastructure.Figures, func(figure InfrastructureFigure) bool {
		return figure.Stated.Qualities != nil && figure.Stated.Unmatched > 0
	}) {
		return nil
	}
	for n := range left.Named {
		left.Named[n].Resource = string(cleanAddress(left.Named[n].Resource))
	}
	return &left
}

// BlockEstimateLeftOut counts what one estimate leaves out, as its rows state
// it: the resources that no price matched, of ResourcesRead, and the parts of
// those that have a price. OneSidedChange is what the parts with a price on one
// side of the change alone add to the difference, empty when it is zero or when
// amounts are withheld.
type BlockEstimateLeftOut struct {
	Resources      int    `json:"resources,omitempty"`
	ResourcesRead  int    `json:"resources_read,omitempty"`
	Parts          int    `json:"parts,omitempty"`
	OneSidedChange string `json:"one_sided_change,omitempty"`
}

// BlockSearchesLeft are a figure's web searches that no row prices: their
// number, and what they cost at list or how many of them have no price. All
// three are empty when amounts are withheld, because the number and a public
// price are an amount.
type BlockSearchesLeft struct {
	Count    string `json:"count,omitempty"`
	ListCost string `json:"list_cost,omitempty"`
	Unpriced string `json:"unpriced,omitempty"`
}

// BlockReceiptLeftOut counts what of the work on a pull request its receipt does
// not hold. WebSearches is 0 when amounts are withheld, because the number and a
// public price are an amount.
type BlockReceiptLeftOut struct {
	Sessions              int64 `json:"sessions,omitempty"`
	SessionsUnread        int64 `json:"sessions_unread,omitempty"`
	SessionsInTheRun      int   `json:"sessions_in_the_run,omitempty"`
	RequestsWithoutBranch int64 `json:"requests_without_branch,omitempty"`
	RequestsWithoutTime   int64 `json:"requests_without_time,omitempty"`
	RequestsUnnamed       int64 `json:"requests_unnamed,omitempty"`
	WebSearches           int64 `json:"web_searches,omitempty"`
	CommitsSince          int   `json:"commits_since,omitempty"`
	CommitNotListed       bool  `json:"commit_not_listed,omitempty"`
	OtherAccounts         int   `json:"other_accounts,omitempty"`
}

// orNil is what an object states of the things left out, nil for nothing.
func orNil[T comparable](left T) *T {
	var none T
	if left == none {
		return nil
	}
	return &left
}

// blockLeftOut is what the estimates leave out, by this run's note or by the
// report they are from, with each address as the comment shows it. It is nil for
// nothing.
func (i Input) blockLeftOut(shown bool) *BlockLeftOut {
	left := i.earlier.LeftOut
	if note := i.EstimateNote; note != nil && (note.Unchanged != nil || i.blockNoPrice() != nil || note.ByUse+len(note.Missing)+len(note.UnpricedChanges)+note.UnpricedChangesMore > 0) {
		left = &BlockLeftOut{ByUse: note.ByUse, Parts: slices.Clone(note.Missing), PartsOmitted: note.More, UnpricedChanges: slices.Clone(note.UnpricedChanges), UnpricedChangesOmitted: note.UnpricedChangesMore, NoPrice: i.blockNoPrice(), Unchanged: note.Unchanged}
		for n := range left.Parts {
			left.Parts[n].Resource = string(cleanAddress(left.Parts[n].Resource))
		}
		for n := range left.UnpricedChanges {
			left.UnpricedChanges[n].Resource = string(cleanAddress(left.UnpricedChanges[n].Resource))
		}
	}
	if !shown {
		return left.withoutAmounts()
	}
	return left
}

// waiting is what an object with no figure states: the parts whose keys would
// give the plan an estimate, and nothing that is said of a figure. It is nil
// where none is named.
func (l *BlockLeftOut) waiting() *BlockLeftOut {
	if l == nil || len(l.Parts) == 0 {
		return nil
	}
	return &BlockLeftOut{Parts: l.Parts, PartsOmitted: l.PartsOmitted}
}

// withoutAmounts is the same without a unit price, nil for nil.
func (l *BlockLeftOut) withoutAmounts() *BlockLeftOut {
	if l == nil {
		return nil
	}
	withheld := *l
	withheld.Parts = slices.Clone(l.Parts)
	for n := range withheld.Parts {
		part := &withheld.Parts[n]
		part.Currency, part.UnitPrice, part.Unit = "", "", ""
	}
	return &withheld
}

// check holds what an earlier object says to the forms of a note.
func (l *BlockLeftOut) check() error {
	if l.Unchanged != nil {
		if err := l.Unchanged.Check(); err != nil {
			return err
		}
	}
	if l.NoPrice != nil {
		if err := l.NoPrice.note().Check(); err != nil {
			return err
		}
	}
	if l.Unchanged == nil && l.NoPrice == nil && l.ByUse+len(l.Parts)+len(l.UnpricedChanges)+l.UnpricedChangesOmitted == 0 {
		return errors.New("comment: what the estimates leave out names nothing")
	}
	if len(l.Parts) == 0 && l.PartsOmitted != 0 {
		return errors.New("comment: what the estimates leave out is not in its one form")
	}
	return focusfile.NoteParts{Missing: l.Parts, More: l.PartsOmitted, ByUse: l.ByUse, UnpricedChanges: l.UnpricedChanges, UnpricedChangesMore: l.UnpricedChangesOmitted}.Check()
}

// blockLeftOut is what the object states of what the figure leaves out.
func (s StatedNotes) blockLeftOut(shown bool) *BlockEstimateLeftOut {
	left := BlockEstimateLeftOut{Parts: s.LeftOut}
	if s.Unmatched > 0 {
		left.Resources, left.ResourcesRead = s.Unmatched, s.Resources
	}
	if shown && s.Prior != nil && s.Change != nil && s.OneSided.Sign() != 0 {
		left.OneSidedChange = s.OneSided.String()
	}
	return orNil(left)
}

func (l *BlockEstimateLeftOut) withoutAmounts() *BlockEstimateLeftOut {
	if l == nil {
		return nil
	}
	withheld := *l
	withheld.OneSidedChange = ""
	return orNil(withheld)
}

// wellFormed holds what an earlier object's estimate leaves out to what a report
// writes, and takes one that leaves nothing out.
func (l *BlockEstimateLeftOut) wellFormed() bool {
	if l == nil {
		return true
	}
	if l.OneSidedChange != "" {
		if change, err := decimal.ParseNumber(l.OneSidedChange); err != nil || change.Sign() == 0 {
			return false
		}
	}
	return *l != BlockEstimateLeftOut{} && l.Resources >= 0 && l.Resources <= l.ResourcesRead && (l.Resources > 0 || l.ResourcesRead == 0) && l.Parts >= 0
}

// block is what the object states of the searches, nil for none.
func (s Searches) block(shown bool) *BlockSearchesLeft {
	switch {
	case !s.ran():
		return nil
	case !shown:
		return &BlockSearchesLeft{}
	case s.Unpriced.Sign() > 0:
		return &BlockSearchesLeft{Count: s.Count.String(), Unpriced: s.Unpriced.String()}
	}
	return &BlockSearchesLeft{Count: s.Count.String(), ListCost: s.Cost.String()}
}

// blockLeftOut is what partSentences and the line of a receipt say that it does
// not hold.
func (r Receipt) blockLeftOut(shown bool) *BlockReceiptLeftOut {
	left := BlockReceiptLeftOut{
		Sessions: r.LeftOut.Sessions, SessionsUnread: r.LeftOut.SessionsUnread, SessionsInTheRun: r.Held,
		RequestsWithoutBranch: r.LeftOut.RequestsWithoutBranch, RequestsWithoutTime: r.LeftOut.RequestsWithoutTime, RequestsUnnamed: r.LeftOut.RequestsUnnamed,
		WebSearches: r.LeftOut.WebSearches, CommitNotListed: r.Unlisted, OtherAccounts: r.Others,
	}
	if !r.Unlisted {
		left.CommitsSince = r.Behind
	}
	if !shown {
		return left.withoutAmounts()
	}
	return orNil(left)
}

func (l *BlockReceiptLeftOut) withoutAmounts() *BlockReceiptLeftOut {
	if l == nil {
		return nil
	}
	withheld := *l
	withheld.WebSearches = 0
	return orNil(withheld)
}

// leftOutValues are the values of an object that result/0.29 to 0.32 added below
// its top level.
func leftOutValues(block Block) []addedValue {
	var found []addedValue
	for _, field := range []struct {
		name  string
		holds bool
	}{
		{"figures.web_searches_left_out", slices.ContainsFunc(block.Figures, func(figure BlockFigure) bool { return figure.SearchesLeft != nil })},
		{"estimates.left_out", slices.ContainsFunc(block.Estimates, func(estimate BlockEstimate) bool { return estimate.LeftOut != nil })},
		{"receipts.left_out", slices.ContainsFunc(block.Receipts, func(receipt BlockReceipt) bool { return receipt.LeftOut != nil })},
		{"kubernetes.deployments.not_priced", inACluster(block, func(d focusfile.Deployment) bool { return d.NotPriced != focusfile.NotPriced{} })},
		{"kubernetes.deployments.custom_resources.note", inACluster(block, func(d focusfile.Deployment) bool {
			return slices.ContainsFunc(d.Custom, func(of focusfile.CustomResource) bool { return of.Note != "" })
		})},
	} {
		if field.holds {
			found = append(found, addedValue{"the field " + field.name, schemaV029})
		}
	}
	if inACluster(block, func(d focusfile.Deployment) bool { return len(d.ValuesNotRead)+d.MoreNotRead > 0 }) {
		found = append(found, addedValue{"the field kubernetes.deployments.values_not_read", schemaV030})
	}
	if inACluster(block, func(d focusfile.Deployment) bool { return len(d.SourcesNotRead)+d.MoreSources > 0 }) {
		found = append(found, addedValue{"the field kubernetes.deployments.sources_not_read", schemaV030})
	}
	if inACluster(block, func(d focusfile.Deployment) bool { return d.Gone }) {
		found = append(found, addedValue{"the field kubernetes.deployments.gone", schemaV030})
	}
	if block.LeftOut != nil && block.LeftOut.Unchanged != nil {
		found = append(found, addedValue{"the field left_out.unchanged", schemaV031})
	}
	if block.LeftOut != nil && block.LeftOut.NoPrice != nil {
		found = append(found, addedValue{"the field left_out.no_price", schemaV032})
	}
	return found
}

func inACluster(block Block, holds func(focusfile.Deployment) bool) bool {
	return block.Kubernetes != nil && slices.ContainsFunc(block.Kubernetes.Deployments, holds)
}
