package focusfile

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/decimal"
)

// UsePrices is what a change does to the price of the use that an estimate
// leaves out. It holds whatever the use is, so it needs no usage file.
type UsePrices struct {
	// Resources counts the resources whose use costs another amount.
	Resources int `json:"resources"`
	// Moves names the first MaxUseMoves moves, and More counts the rest.
	Moves []UseMove `json:"moves"`
	More  int       `json:"more,omitempty"`
}

// MaxUseMoves bounds the moves a note names.
const MaxUseMoves = 5

// UseMove is what a change does to the price of a unit of one usage key, for
// one resource or for several of a type that move alike.
type UseMove struct {
	// Project and Resource name the resource when it is the only one.
	Project  string `json:"project,omitempty"`
	Resource string `json:"resource,omitempty"`
	Type     string `json:"type"`
	Count    int    `json:"count"`
	Key      string `json:"usage_key"`
	// Price is the kind of move, and Percent, for UsePriceMoves alone, by how
	// much a unit costs more, or less where it is below zero.
	Price   string `json:"price"`
	Percent string `json:"percent,omitempty"`
}

// The kinds of move: a unit that costs another share of what it did, one that
// cost nothing before, one that costs nothing now, and one whose share the use
// itself decides. They stand in the order a note names them.
const (
	UsePriceStarts = "starts"
	UsePriceMoves  = "moves"
	UsePriceVaries = "varies"
	UsePriceEnds   = "ends"
)

var useKinds = []string{UsePriceStarts, UsePriceMoves, UsePriceVaries, UsePriceEnds}

// percent is a share as a note writes it, with a sign where it is lower.
var percent = regexp.MustCompile(`^-?(0|[1-9][0-9]{0,11})(\.[0-9]{1,2})?$`)

// share is the move's percentage, zero for a move of another kind.
func (m UseMove) share() decimal.Decimal {
	share, err := decimal.ParseNumber(m.Percent)
	if err != nil {
		return decimal.Decimal{}
	}
	return share
}

// WithUse is the note with what the change does to the price of use, for so
// many resources. Moves of one type that are alike become one.
func (u EstimateNote) WithUse(moves []UseMove, resources int) EstimateNote {
	u.Use = nil
	if len(moves) > 0 {
		u.Use = usePrices(moves, resources, 0)
	}
	return u
}

func usePrices(moves []UseMove, resources, more int) *UsePrices {
	all := AllUse(moves)
	kept := min(len(all), MaxUseMoves)
	return &UsePrices{Resources: bounded(resources), Moves: all[:kept], More: bounded(more + len(all) - kept)}
}

// AllUse makes one of the moves of one type that are alike, and puts first
// those that a reader looks for first.
func AllUse(moves []UseMove) []UseMove {
	var all []UseMove
	for _, move := range moves {
		n := slices.IndexFunc(all, func(o UseMove) bool {
			return o.Type == move.Type && o.Key == move.Key && o.Price == move.Price && o.Percent == move.Percent
		})
		if n < 0 {
			all = append(all, move)
			continue
		}
		all[n].Count = bounded(all[n].Count + move.Count)
		all[n].Project, all[n].Resource = "", ""
	}
	slices.SortStableFunc(all, func(a, b UseMove) int {
		return cmp.Or(cmp.Compare(slices.Index(useKinds, a.Price), slices.Index(useKinds, b.Price)), b.share().Cmp(a.share()), cmp.Compare(b.Count, a.Count))
	})
	return all
}

// useWith is the price of use of two notes together.
func (u EstimateNote) useWith(later EstimateNote) *UsePrices {
	switch {
	case u.Use == nil:
		return later.Use
	case later.Use == nil:
		return u.Use
	}
	return usePrices(slices.Concat(u.Use.Moves, later.Use.Moves), u.Use.Resources+later.Use.Resources, u.Use.More+later.Use.More)
}

func (p UsePrices) check() error {
	if p.Resources < 1 || !counted(p.Resources) || !counted(p.More) || len(p.Moves) == 0 || len(p.Moves) > MaxUseMoves {
		return errors.New("the price of use is not in its one form")
	}
	for _, m := range p.Moves {
		switch {
		case !address(m.Type), m.Count < 1, !counted(m.Count), len(m.Key) > maxMissingName, !missingName.MatchString(m.Key),
			!slices.Contains(useKinds, m.Price), (m.Price == UsePriceMoves) != percent.MatchString(m.Percent), m.Price != UsePriceMoves && m.Percent != "":
			return errors.New("a move of the price of use is not in its one form")
		case (m.Count == 1) != (m.Resource != ""), m.Resource != "" && !address(m.Resource), m.Project != "" && (m.Resource == "" || !IsProjectName(m.Project)):
			return errors.New("a move of the price of use names no resource an estimate writes")
		}
	}
	return nil
}

// Sentence says what one more unit of the key costs, with each name as code
// writes it.
func (m UseMove) Sentence(code func(string) string) string {
	of := code(m.Resource)
	if m.Count > 1 {
		of = fmt.Sprintf("%d %s", m.Count, code(m.Type))
	}
	line := code(m.Key) + " of " + of
	switch m.Price {
	case UsePriceStarts:
		return line + " cost nothing before, and has a price now"
	case UsePriceEnds:
		return line + " costs nothing now"
	case UsePriceVaries:
		return line + " has another price, and how much it moves depends on the use"
	}
	return line + " costs " + moreOrLess(m.share())
}

// moreOrLess says a share in words, to a tenth of a percent.
func moreOrLess(share decimal.Decimal) string {
	word := "more"
	if share.Sign() < 0 {
		word, share = "less", decimal.Decimal{}.Sub(share)
	}
	shown := share.Round(1)
	if shown.Sign() == 0 {
		return "under 0.1% " + word
	}
	return shown.String() + "% " + word
}

// Said is what the change does to the price of use in a few words, to follow a
// sentence on the estimate's amount. A resource costs at most what the unit
// that moves the most says, as its other units move by less.
func (p UsePrices) Said() string {
	count, have := fmt.Sprintf("%d resources", p.Resources), "have a new cost for their use"
	if p.Resources == 1 {
		count, have = "1 resource", "has a new cost for its use"
	}
	kind := func(price string) bool {
		return p.More == 0 && !slices.ContainsFunc(p.Moves, func(m UseMove) bool { return m.Price != price })
	}
	switch {
	case kind(UsePriceMoves):
		most, least := p.Moves[0].share(), p.Moves[len(p.Moves)-1].share()
		up, down := moreOrLess(most), moreOrLess(least)
		switch {
		case least.Sign() > 0:
			return "the use of " + count + " costs " + upTo(up)
		case most.Sign() < 0:
			return "the use of " + count + " costs " + upTo(down)
		}
		return "the use of " + count + " costs from " + down + " to " + up
	case kind(UsePriceStarts):
		return count + " " + have
	}
	return "it changes what the use of " + count + " costs"
}

func upTo(share string) string {
	if strings.HasPrefix(share, "under ") {
		return share
	}
	return "up to " + share
}
