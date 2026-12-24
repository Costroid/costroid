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
// leaves out. It says a share, or the least and the most of one, so it needs no
// usage file.
type UsePrices struct {
	// Resources counts the resources whose use costs another amount.
	Resources int `json:"resources"`
	// Moves names the first MaxUseMoves moves, and More counts the rest. The
	// result object holds the same, for the next report on the commit.
	Moves []UseMove `json:"moves"`
	More  int       `json:"moves_omitted,omitempty"`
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
	// much the use costs more, or less where it is below zero. Where that depends
	// on how much is used, Percent is the most of it and Least the least.
	Price   string `json:"price"`
	Percent string `json:"percent,omitempty"`
	Least   string `json:"least_percent,omitempty"`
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

// shares are the least and the most of the move's percentage, zero for a move
// of another kind.
func (m UseMove) shares() (least, most decimal.Decimal) {
	most, err := decimal.ParseNumber(m.Percent)
	if err != nil {
		return decimal.Decimal{}, decimal.Decimal{}
	}
	if least, err = decimal.ParseNumber(m.Least); err != nil {
		least = most
	}
	return least, most
}

// SameShare says two percentages read the same, to a tenth of a percent.
func SameShare(a, b decimal.Decimal) bool { return a.Round(1).Cmp(b.Round(1)) == 0 }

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
			return o.Type == move.Type && o.Key == move.Key && o.Price == move.Price && o.Percent == move.Percent && o.Least == move.Least
		})
		if n < 0 {
			all = append(all, move)
			continue
		}
		all[n].Count = bounded(all[n].Count + move.Count)
		all[n].Project, all[n].Resource = "", ""
	}
	slices.SortStableFunc(all, func(a, b UseMove) int {
		_, more := a.shares()
		_, than := b.shares()
		return cmp.Or(cmp.Compare(slices.Index(useKinds, a.Price), slices.Index(useKinds, b.Price)), than.Cmp(more), cmp.Compare(b.Count, a.Count))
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

// Check says what is wrong with the price of use, nil when a note can hold it.
func (p UsePrices) Check() error {
	if p.Resources < 1 || !counted(p.Resources) || !counted(p.More) || len(p.Moves) == 0 || len(p.Moves) > MaxUseMoves {
		return errors.New("the price of use is not in its one form")
	}
	for _, m := range p.Moves {
		switch {
		case !address(m.Type), m.Count < 1, !counted(m.Count), len(m.Key) > maxMissingName, !missingName.MatchString(m.Key),
			!slices.Contains(useKinds, m.Price), (m.Price == UsePriceMoves) != percent.MatchString(m.Percent), m.Price != UsePriceMoves && m.Percent+m.Least != "",
			m.Least != "" && !percent.MatchString(m.Least), !inOrder(m.shares()):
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
	least, most := m.shares()
	if SameShare(least, most) {
		return line + " costs " + moreOrLess(most)
	}
	return line + " costs " + between(least, most) + ", depending on how much is used"
}

func inOrder(least, most decimal.Decimal) bool { return least.Cmp(most) <= 0 }

// between says two shares that do not read the same in words.
func between(least, most decimal.Decimal) string {
	near, far := least, most
	switch {
	case most.Sign() <= 0:
		near, far = most, least
	case least.Sign() < 0:
		return "from " + moreOrLess(least) + " to " + moreOrLess(most)
	}
	if near.Round(1).Sign() == 0 {
		return upTo(moreOrLess(far))
	}
	if near.Sign() < 0 {
		near = decimal.Decimal{}.Sub(near)
	}
	return near.Round(1).String() + "% to " + moreOrLess(far)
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
// sentence on the estimate's amount. A resource costs at most what the use that
// moves the most says, as its other use moves by less.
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
		least, most := p.Moves[0].shares()
		for _, move := range p.Moves[1:] {
			if other, _ := move.shares(); other.Cmp(least) < 0 {
				least = other
			}
		}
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
