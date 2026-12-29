package history

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/scm"
)

// Recorded reads what the runs of a merged pull request cost, from the check
// runs on its last commit alone. The newest that states the pull request's
// total gives it, digit for digit: that report added up the runs on every
// commit. Where none states one, the runs on the last commit are added up. The
// costs are empty where no run left one, or where a total can hold a run twice.
func Recorded(ctx context.Context, host scm.History, pull scm.MergedPull) (comment.Reverted, error) {
	recorded := comment.Reverted{PullRequest: pull.Number}
	reports, unread, err := CheckRunBlocks(ctx, host, pull.HeadSHA)
	if err != nil {
		return recorded, fmt.Errorf("history: read the check runs on %s: %w", pull.HeadSHA, err)
	}
	slices.SortFunc(reports, func(a, b Report) int { return cmp.Compare(b.CheckRun, a.CheckRun) })
	onHead, err := Total(reports)
	if err != nil {
		return recorded, err
	}
	figures, short := onHead, true
	if index := slices.IndexFunc(reports, func(report Report) bool { return report.Block.Lifetime != nil }); index >= 0 {
		if figures, err = stated(*reports[index].Block.Lifetime); err != nil {
			return recorded, err
		}
		short = lacks(reports[index], figures, onHead, reports[:index])
	}
	recorded.AtLeast = short || unread > 0 || slices.ContainsFunc(reports, costUnknown)
	for _, figure := range figures {
		if figure.Undigested && figure.Reports > 1 {
			return comment.Reverted{PullRequest: pull.Number}, nil
		}
		if last := len(recorded.Costs) - 1; last >= 0 && recorded.Costs[last].Currency == figure.Currency {
			recorded.Costs[last].Cost = recorded.Costs[last].Cost.Add(figure.Cost)
			continue
		}
		recorded.Costs = append(recorded.Costs, comment.RevertedCost{Currency: figure.Currency, Cost: figure.Cost})
	}
	recorded.Costs = slices.DeleteFunc(recorded.Costs, func(cost comment.RevertedCost) bool { return cost.Cost.Sign() <= 0 })
	return recorded, nil
}

// stated is the total a result object states, in Total's order.
func stated(lifetime comment.BlockLifetime) ([]comment.LifetimeFigure, error) {
	var figures []comment.LifetimeFigure
	for _, figure := range lifetime.Figures {
		cost, err := comment.FigureCost(comment.BlockFigure{Currency: figure.Currency, CostBasis: figure.CostBasis, ListCost: figure.ListCost})
		if err != nil {
			return nil, fmt.Errorf("history: %w", err)
		}
		figures = append(figures, comment.LifetimeFigure{Currency: figure.Currency, Basis: figure.CostBasis, Cost: cost, Reports: figure.Reports, Undigested: figure.MayRepeat})
	}
	slices.SortFunc(figures, byCurrencyAndBasis)
	return figures, nil
}

// lacks says whether a run can be missing from the total that by states: by
// its own word, because a later report is on the commit, or because the total
// counts fewer reports than the commit holds. Two reports posted at one moment
// each miss the other.
func lacks(by Report, total, onHead []comment.LifetimeFigure, later []Report) bool {
	lifetime := by.Block.Lifetime
	if lifetime.Capped || lifetime.Unread > 0 || lifetime.FiguresOmitted > 0 {
		return true
	}
	if slices.ContainsFunc(later, func(report Report) bool {
		return len(report.Block.Figures) > 0 && (report.RowsSHA256 == "" || report.RowsSHA256 != by.RowsSHA256)
	}) {
		return true
	}
	return slices.ContainsFunc(onHead, func(held comment.LifetimeFigure) bool {
		at, found := slices.BinarySearchFunc(total, held, byCurrencyAndBasis)
		return !found || total[at].Reports < held.Reports
	})
}

func byCurrencyAndBasis(a, b comment.LifetimeFigure) int {
	return cmp.Or(cmp.Compare(a.Currency, b.Currency), cmp.Compare(a.Basis, b.Basis))
}

// costUnknown reports a run whose cost, or a part of it, no figure holds: its
// rows were not there or could not be read, or web searches have no price.
func costUnknown(report Report) bool {
	if report.Block.State != comment.Reported {
		switch report.Block.Reason {
		case comment.AgentSkipped, comment.NoAgent, comment.ForkNoRows:
			return false
		}
		return true
	}
	return slices.ContainsFunc(report.Block.Figures, func(figure comment.BlockFigure) bool { return figure.SearchesLeft != nil })
}
