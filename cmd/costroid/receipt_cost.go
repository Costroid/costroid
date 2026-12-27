package main

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/comment"
	receipts "github.com/Costroid/costroid/internal/receipt"
	"github.com/Costroid/costroid/internal/run"
)

// receiptPrices are what a receipt's requests are priced with on the machine
// they ran on. They are the ones a report would take: the binary's catalog,
// and prices.models of the costroid.yml in the working directory.
type receiptPrices struct {
	pinned *catalog.Catalog
	names  catalog.Names
}

func loadReceiptPrices(stderr io.Writer) (receiptPrices, error) {
	pinned, err := catalog.Load()
	if err != nil {
		return receiptPrices{}, err
	}
	return receiptPrices{pinned: pinned, names: runNames(pinned, stderr)}, nil
}

func (p receiptPrices) price(stated receipts.Receipt) (receipts.Priced, error) {
	return receipts.Rows(pricedAs(stated, p.names), p.pinned, nil, nil)
}

// warn says which models of a receipt have no price of their own.
func (p receiptPrices) warn(stderr io.Writer, priced receipts.Priced) {
	for _, model := range receipts.Fallbacks(priced) {
		warnFallback(stderr, p.pinned.Version(), run.FallbackModel{Name: model.Model, EndedOn: model.EndedOn, StandIn: model.StandIn})
	}
}

// printReceiptCost shows a person at a terminal what a receipt's requests
// cost at list prices, by model. The comment itself holds no amount, because
// the report prices it.
func printReceiptCost(stated receipts.Receipt, stdout, stderr io.Writer) error {
	prices, err := loadReceiptPrices(stderr)
	if err != nil {
		return err
	}
	all, err := prices.price(stated)
	if err != nil {
		return err
	}
	table := []string{"| Model | Sessions | Requests | At list prices |"}
	for _, model := range receiptModels(stated) {
		one := stated
		one.Sessions = slices.DeleteFunc(slices.Clone(stated.Sessions), func(s receipts.Session) bool { return s.Model != model })
		priced, err := prices.price(one)
		if err != nil {
			return err
		}
		var requests int64
		for _, session := range one.Sessions {
			requests += session.Requests
		}
		_, _, sessions := receipts.Days(one, nil)
		table = append(table, fmt.Sprintf("| %s | %d | %d | %s |", model, sessions, requests, receiptAmount(priced)))
	}
	first, last, sessions := receipts.Days(stated, nil)
	days := "on " + first
	if first != last {
		days = "from " + first + " to " + last
	}
	texts := []string{
		wrap(fmt.Sprintf("%s at list prices: %d Claude Code %s on branch %s, %s (UTC).", receiptAmount(all), sessions, plural("session", sessions), stated.Branch, days), terminalWidth),
		alignedTable(table) + "\n",
	}
	if sessions > 1 {
		one := stated
		last := lastBegun(stated)
		one.Sessions = slices.DeleteFunc(slices.Clone(stated.Sessions), func(s receipts.Session) bool { return s.SessionID != last })
		priced, err := prices.price(one)
		if err != nil {
			return err
		}
		texts = append(texts, wrap(fmt.Sprintf("The session that began last cost %s.", receiptAmount(priced)), terminalWidth))
	}
	texts = append(texts,
		wrap(fmt.Sprintf("The prices are those of catalog %s. A Claude subscription bills its own price in place of this amount.", prices.pinned.Version()), terminalWidth),
		wrap("costroid receipt > receipt.md writes the comment for the pull request, with the counts and no amount. costroid receipt on posts it with each push.", terminalWidth))
	for _, text := range texts {
		if _, err := fmt.Fprint(stdout, "\n", text); err != nil {
			return err
		}
	}
	prices.warn(stderr, all)
	return nil
}

// lastBegun is the session that began last. A receipt states its entries in the
// order they began, and a session has one for each model.
func lastBegun(stated receipts.Receipt) string {
	seen := map[string]bool{}
	var last string
	for _, session := range stated.Sessions {
		if !seen[session.SessionID] {
			seen[session.SessionID] = true
			last = session.SessionID
		}
	}
	return last
}

// sayReceiptCost says the amount on standard error where the comment goes to
// standard output.
func sayReceiptCost(stated receipts.Receipt, stderr io.Writer) error {
	prices, err := loadReceiptPrices(stderr)
	if err != nil {
		return err
	}
	priced, err := prices.price(stated)
	if err != nil {
		return err
	}
	cli.Say(stderr, "costroid: these requests cost %s at list prices. The comment holds the counts and no amount\n", receiptAmount(priced))
	prices.warn(stderr, priced)
	return nil
}

// receiptModels are the models of a receipt, in the order of their names.
func receiptModels(stated receipts.Receipt) []string {
	models := make([]string, len(stated.Sessions))
	for index, session := range stated.Sessions {
		models[index] = session.Model
	}
	slices.Sort(models)
	return slices.Compact(models)
}

// receiptAmount is the cost of a receipt's rows, one amount for each currency.
func receiptAmount(priced receipts.Priced) string {
	var amounts []string
	for _, figure := range receipts.Figures(priced) {
		amounts = append(amounts, comment.Money(figure.Currency, figure.Cost.String()))
	}
	return cmp.Or(strings.Join(amounts, " and "), comment.Money(runCurrency, "0"))
}
