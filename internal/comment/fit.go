package comment

import (
	"math"
	"slices"
)

// MaxText is the most bytes a comment holds, and a check's summary and its text
// each: GitHub refuses a longer one, and the pull request then has no check.
// GitHub counts characters, and a character takes one byte or more. Of the
// hosts a report posts on GitHub's is the lowest limit: GitLab takes about a
// million characters, and Azure Repos 150,000.
const MaxText = 65535

// fitted is the input with as much of its long lists as every text of the
// report has room for. What does not fit is counted where the list counts what
// it leaves out, so each text says that there is more. The figures, the
// estimates, the total and the verdict are never cut. Every text of one report
// is cut alike, and none that fits is cut at all.
func (i Input) fitted() (Input, error) {
	for {
		past, err := i.past()
		if past <= 0 || err != nil {
			return i, err
		}
		// So many entries are too many for certain, so the texts are written
		// again only after all of them are cut.
		for range 1 + past/longestEntry {
			if !slices.ContainsFunc(trims, func(cut func(*Input) bool) bool { return cut(&i) }) {
				return i, nil
			}
		}
	}
}

// longestEntry is more than the bytes one entry of any list takes in one text.
const longestEntry = 4096

// past renders each text a host stores and says by how many bytes the longest
// is over MaxText. A check run's id takes its longest form, because the check is
// written before GitHub names it.
func (i Input) past() (int, error) {
	id := int64(math.MaxInt64)
	i.CheckRunID, i.IDInCheck = &id, true
	check, err := i.check()
	if err != nil {
		return 0, err
	}
	body, err := i.comment(i.Lifetime)
	if err != nil {
		return 0, err
	}
	return max(len(body), len(check.Summary), len(check.Text)) - MaxText, nil
}

// trims each take one entry off a list, and report false when it has no more to
// give, which for most leaves it one. They run in this order: the first goes on
// until it has nothing to give, and the next starts then. What a change could do
// comes off before what the run did, and each list ends on what counts least.
var trims = []func(*Input) bool{
	func(i *Input) bool {
		stated := len(i.Reverted) > 0
		i.Reverted = nil
		return stated
	},
	func(i *Input) bool {
		found := i.AvoidableCharges
		if found == nil || len(found.Entries) < 2 {
			return false
		}
		copied := *found
		cutLast(&copied.Entries, &copied.EntriesOmitted)
		i.keepProjects()
		i.AvoidableCharges = &copied
		return true
	},
	func(i *Input) bool {
		found := i.CheaperSettings
		if found == nil || len(found.Entries) < 2 {
			return false
		}
		copied := *found
		cutLast(&copied.Entries, &copied.EntriesOmitted)
		i.keepProjects()
		i.CheaperSettings = &copied
		return true
	},
	func(i *Input) bool {
		if i.Opportunities == nil || len(i.Opportunities.Entries) < 2 {
			return false
		}
		copied, omitted := *i.Opportunities, *orZero(i.Opportunities.EntriesOmitted)
		cutLast(&copied.Entries, &omitted)
		copied.EntriesOmitted = &omitted
		i.keepProjects()
		i.Opportunities = &copied
		return true
	},
	func(i *Input) bool {
		return cutLast(&i.Ledger.Infrastructure.Rows, &i.Ledger.Infrastructure.RowsOmitted)
	},
	(*Input).cutCluster,
	func(i *Input) bool {
		return i.cutTrace(2)
	},
	func(i *Input) bool {
		if left := i.Ledger.cacheKept(); left > 1 {
			i.Ledger.cacheLimit = left - 1
			return true
		}
		return false
	},

	func(i *Input) bool {
		if i.EstimateNote == nil || len(i.EstimateNote.Missing) < 2 {
			return false
		}
		copied := *i.EstimateNote
		cutLast(&copied.Missing, &copied.More)
		i.keepProjects()
		i.EstimateNote = &copied
		return true
	},
	func(i *Input) bool {
		if i.EstimateNote == nil || len(i.EstimateNote.UnpricedChanges) < 2 {
			return false
		}
		copied := *i.EstimateNote
		cutLast(&copied.UnpricedChanges, &copied.UnpricedChangesMore)
		i.keepProjects()
		i.EstimateNote = &copied
		return true
	},
	func(i *Input) bool {
		if i.EstimateNote == nil || len(i.EstimateNote.NoPrice) < 2 {
			return false
		}
		copied := *i.EstimateNote
		cutLast(&copied.NoPrice, &copied.NoPriceMore)
		i.keepProjects()
		i.EstimateNote = &copied
		return true
	},
	func(i *Input) bool {
		if i.EstimateNote == nil {
			return false
		}
		for n := range i.EstimateNote.Lost {
			if len(i.EstimateNote.Lost[n].Resources) < 2 {
				continue
			}
			copied := *i.EstimateNote
			copied.Lost = slices.Clone(copied.Lost)
			cutLast(&copied.Lost[n].Resources, &copied.Lost[n].More)
			i.keepProjects()
			i.EstimateNote = &copied
			return true
		}
		return false
	},
	func(i *Input) bool {
		return i.cutEarlier(func(left *BlockLeftOut) bool { return cutLast(&left.Parts, &left.PartsOmitted) })
	},
	func(i *Input) bool {
		return i.cutEarlier(func(left *BlockLeftOut) bool { return cutLast(&left.UnpricedChanges, &left.UnpricedChangesOmitted) })
	},
	func(i *Input) bool { return i.cutEarlierNoPrice(2) },
	func(i *Input) bool {
		if i.EstimateNote == nil || i.EstimateNote.Use == nil || len(i.EstimateNote.Use.Moves) < 2 {
			return false
		}
		copied, use := *i.EstimateNote, *i.EstimateNote.Use
		cutLast(&use.Moves, &use.More)
		copied.Use, i.EstimateNote = &use, &copied
		return true
	},
	func(i *Input) bool {
		if i.earlier.Use == nil || len(i.earlier.Use.Moves) < 2 {
			return false
		}
		use := *i.earlier.Use
		cutLast(&use.Moves, &use.More)
		i.earlier.Use = &use
		return true
	},
	func(i *Input) bool { return cutLast(&i.Prices.Mapped, &i.Prices.MappedOmitted) },
	func(i *Input) bool { return cutLast(&i.Prices.Repriced, &i.Prices.RepricedOmitted) },
	func(i *Input) bool { return cutLast(&i.Ledger.FallbackPrices, &i.Ledger.FallbackPricesOmitted) },
	func(i *Input) bool { return cutLast(&i.Ledger.FallbackModels, &i.Ledger.FallbackModelsOmitted) },
	func(i *Input) bool { return cutLast(&i.Ledger.Models, &i.Ledger.ModelsOmitted) },
	func(i *Input) bool {
		for _, rows := range []*FallbackRows{&i.Ledger.StoodIn, &i.Ledger.Ended, &i.Ledger.NotNamed} {
			if cutLast(&rows.Prices, &rows.PricesOmitted) || cutLast(&rows.Models, &rows.ModelsOmitted) {
				return true
			}
		}
		return false
	},
	(*Input).cutDeployment,
	(*Input).cutCustom,
	func(i *Input) bool {
		if i.EstimateNote == nil || len(i.EstimateNote.UnpricedChanges) == 0 {
			return false
		}
		copied := *i.EstimateNote
		copied.UnpricedChangesMore += len(copied.UnpricedChanges)
		copied.UnpricedChanges = nil
		i.keepProjects()
		i.EstimateNote = &copied
		return true
	},
	func(i *Input) bool {
		if i.EstimateNote == nil || len(i.EstimateNote.NoPrice) == 0 {
			return false
		}
		copied := *i.EstimateNote
		copied.NoPriceMore += len(copied.NoPrice)
		copied.NoPrice = nil
		i.keepProjects()
		i.EstimateNote = &copied
		return true
	},
	func(i *Input) bool {
		if i.EstimateNote == nil {
			return false
		}
		copied := *i.EstimateNote
		copied.Lost = slices.Clone(copied.Lost)
		named := 0
		for n := range copied.Lost {
			lost := &copied.Lost[n]
			named += len(lost.Resources)
			lost.Resources, lost.More = nil, lost.Count()
		}
		if named == 0 {
			return false
		}
		i.keepProjects()
		i.EstimateNote = &copied
		return true
	},
	func(i *Input) bool {
		return i.cutEarlier(func(left *BlockLeftOut) bool {
			named := len(left.UnpricedChanges)
			left.UnpricedChanges, left.UnpricedChangesOmitted = nil, left.UnpricedChangesOmitted+named
			return named > 0
		})
	},
	func(i *Input) bool { return i.cutEarlierNoPrice(1) },
	// The estimate's log says each of these, so a count of them stands alone.
	func(i *Input) bool {
		if i.EstimateNote == nil || len(i.EstimateNote.UsageFiles) == 0 {
			return false
		}
		copied := *i.EstimateNote
		copied.UsageFiles, copied.UsageFilesMore = nil, copied.UsageFilesMore+len(copied.UsageFiles)
		i.EstimateNote = &copied
		return true
	},
	func(i *Input) bool {
		if i.EstimateNote == nil || i.EstimateNote.BillsTogether || len(i.EstimateNote.FromBill) < 2 {
			return false
		}
		copied := *i.EstimateNote
		copied.BillsTogether = true
		i.EstimateNote = &copied
		return true
	},
	func(i *Input) bool {
		rows := &i.Ledger.Infrastructure
		if len(rows.Rows) == 0 {
			return false
		}
		rows.Rows, rows.RowsOmitted = nil, rows.RowsOmitted+len(rows.Rows)
		return true
	},
	func(i *Input) bool {
		figures := slices.Clone(i.Ledger.Infrastructure.Figures)
		held := false
		for n := range figures {
			held = held || figures[n].projects != nil
			figures[n].projects = nil
		}
		i.Ledger.Infrastructure.Figures = figures
		return held
	},
	// What is left is told elsewhere: a figure's arithmetic by the rows, and the
	// comment's copy of the machine block by the check run or by --json.
	func(i *Input) bool { return i.cutTrace(1) },
	func(i *Input) bool {
		first := !i.blockApart
		i.blockApart = true
		return first
	},
}

// cutEarlierNoPrice takes the name of the last part with no price off an earlier
// report's list, and reports false when it names fewer than least. The count is
// of all of them, so it stays.
func (i *Input) cutEarlierNoPrice(least int) bool {
	return i.cutEarlier(func(left *BlockLeftOut) bool {
		if left.NoPrice == nil || len(left.NoPrice.Named) < least {
			return false
		}
		i.keepProjects()
		copied := *left.NoPrice
		copied.Named = copied.Named[:len(copied.Named)-1]
		left.NoPrice = &copied
		return true
	})
}

// cutEarlier cuts a list of what the estimates of an earlier report leave out.
func (i *Input) cutEarlier(cut func(*BlockLeftOut) bool) bool {
	if i.earlier.LeftOut == nil {
		return false
	}
	copied := *i.earlier.LeftOut
	if !cut(&copied) {
		return false
	}
	i.earlier.LeftOut = &copied
	return true
}

// cutTrace takes a line off the longest trace, so that each figure keeps some of
// its own, and reports false when none has least lines.
func (i *Input) cutTrace(least int) bool {
	longest := -1
	for n, figure := range i.Ledger.Figures {
		if len(figure.Trace) >= least && (longest < 0 || len(figure.Trace) >= len(i.Ledger.Figures[longest].Trace)) {
			longest = n
		}
	}
	if longest < 0 {
		return false
	}
	i.Ledger.Figures = slices.Clone(i.Ledger.Figures)
	figure := &i.Ledger.Figures[longest]
	figure.Trace, figure.TraceOmitted = figure.Trace[:len(figure.Trace)-1], figure.TraceOmitted+1
	return true
}

// cutLast takes the last entry off a list and counts it, and reports false when
// the list has one entry or none. It never writes to the entries, which another
// copy of the input can share.
func cutLast[T any](list *[]T, omitted *int) bool {
	if len(*list) < 2 {
		return false
	}
	*list = (*list)[:len(*list)-1]
	*omitted++
	return true
}

// keepProjects remembers that the report is of several projects before an entry
// that says so is cut, so that the ones left still name theirs.
func (i *Input) keepProjects() { i.manyProjects = i.severalProjects() }
