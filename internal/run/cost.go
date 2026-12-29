package run

import (
	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

// RequestCost is what one request comes to at list prices.
type RequestCost struct {
	// Model is the name the request's rows would state.
	Model string
	// List is what the catalog's prices give, the priced web searches with it.
	List decimal.Decimal
	// Unpriced is why List rests on a stand-in price for one of the request's
	// token classes, nil where the catalog states a price for each.
	Unpriced *FallbackModel
	// UnpricedSearches counts the web searches the catalog has no price for.
	UnpricedSearches int64
}

// CostOf prices each request of a report by itself, as Record prices it in the
// report's rows. It writes nothing, and reads no nested session.
func CostOf(opts Options, agent string, report adapter.Report) ([]RequestCost, error) {
	report, _ = containModels(report)
	builder := opts.builder(agent, report.Enforcement)
	costs := make([]RequestCost, len(report.Requests))
	for index, request := range report.Requests {
		one := report
		one.Requests, one.Nested = []adapter.Request{request}, nil
		rows, err := builder.rows(one)
		if err != nil {
			return nil, err
		}
		costs[index] = costOfRows(request.Model, rows)
	}
	return costs, nil
}

func costOfRows(model string, rows []focus.Row) RequestCost {
	cost := RequestCost{Model: model, List: listTotal(rows), UnpricedSearches: unpricedSearches(rows)}
	if stood := fallbackModels(rows); len(stood) > 0 {
		cost.Unpriced = &stood[0]
	}
	return cost
}
