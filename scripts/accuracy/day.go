package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/reconcile"
)

const (
	dayLayout = "2006-01-02"
	maxRow    = 1 << 20

	// The exit codes of costroid reconcile that carry a result.
	reconcileMatched = 0
	reconcileMissed  = 1
)

// keptDay is one directory of inputs. Digest covers every file in it.
type keptDay struct {
	directory string
	record    dayRecord
	digest    string
}

// readDays lists the kept days in order. Anything under inputs that is not a
// kept day is refused, so nothing sits there unread.
func readDays(inputs string) ([]keptDay, error) {
	entries, err := os.ReadDir(inputs)
	if err != nil {
		return nil, fmt.Errorf("read the kept days: %w", err)
	}
	var days []keptDay
	for _, entry := range entries {
		if _, err := time.Parse(dayLayout, entry.Name()); err != nil || !entry.IsDir() {
			return nil, fmt.Errorf("%s is not a kept day: inputs hold one directory per day, named YYYY-MM-DD", filepath.Join(inputs, entry.Name()))
		}
		day, err := readDay(filepath.Join(inputs, entry.Name()))
		if err != nil {
			return nil, err
		}
		days = append(days, day)
	}
	return days, nil
}

func readDay(directory string) (keptDay, error) {
	data, err := os.ReadFile(filepath.Join(directory, dayFile))
	if err != nil {
		return keptDay{}, err
	}
	var record dayRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return keptDay{}, fmt.Errorf("%s: %w", filepath.Join(directory, dayFile), err)
	}
	switch {
	case record.Day != filepath.Base(directory):
		return keptDay{}, fmt.Errorf("%s keeps %q, not the day it is named for", directory, record.Day)
	case record.Report != reportSaved && record.Report != reportNone:
		return keptDay{}, fmt.Errorf("%s: report reads %q, want %s or %s", directory, record.Report, reportSaved, reportNone)
	}
	if _, err := time.Parse(focus.InstantLayout, record.SavedAt); err != nil {
		return keptDay{}, fmt.Errorf("%s: saved_at: %w", directory, err)
	}
	digest, err := digestOf(directory)
	if err != nil {
		return keptDay{}, err
	}
	return keptDay{directory: directory, record: record, digest: digest}, nil
}

// digestOf is the SHA-256 of a listing that names each file's SHA-256 and its
// path, in the form sha256sum prints, in path order.
func digestOf(directory string) (string, error) {
	var listing bytes.Buffer
	err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("%s is not a regular file", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(directory, path)
		if err != nil {
			return err
		}
		fmt.Fprintf(&listing, "%x  %s\n", sha256.Sum256(data), filepath.ToSlash(relative))
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("digest %s: %w", directory, err)
	}
	sum := sha256.Sum256(listing.Bytes())
	return hex.EncodeToString(sum[:]), nil
}

// reconciledRow is one row of `costroid reconcile --out`. Amounts stay the
// strings the command wrote. rounding is the cost report's rounding, read
// from the row's own figures as `costroid reconcile` reads it.
type reconciledRow struct {
	Source     string        `json:"source"`
	Credential string        `json:"credential"`
	Day        string        `json:"day"`
	State      string        `json:"state"`
	Tokens     []tokenFigure `json:"tokens"`
	Dollars    *dollarFigure `json:"dollars"`
	Span       *spanFigure   `json:"span"`
	rounding   reconcile.Rounding
}

// spanFigure is the days a run crossed midnight UTC over, compared as one on
// the row of From.
type spanFigure struct {
	From string `json:"from"`
}

// laterInSpan reports a later day of a span, which holds no comparison of its
// own and reads by its first day's row.
func (r reconciledRow) laterInSpan() bool {
	return r.Span != nil && r.Day != r.Span.From
}

// firstOf is the row of the span's first day a later day reads by.
func firstOf(row reconciledRow, reconciled []reconciledRow) (reconciledRow, error) {
	index := slices.IndexFunc(reconciled, func(other reconciledRow) bool {
		return other.Source == row.Source && other.Credential == row.Credential && other.Day == row.Span.From
	})
	if index < 0 {
		return reconciledRow{}, fmt.Errorf("the row of %s is a later day of a span from %s, and no row of %s was written", row.Day, row.Span.From, row.Span.From)
	}
	return reconciled[index], nil
}

type tokenFigure struct {
	Class    string `json:"class"`
	Ledger   string `json:"ledger"`
	Provider string `json:"provider"`
	Delta    string `json:"delta"`
	Within   bool   `json:"within"`
}

type dollarFigure struct {
	Classes      []classFigure `json:"classes"`
	Verdict      string        `json:"verdict"`
	Ledger       string        `json:"ledger"`
	Provider     string        `json:"provider"`
	Residual     string        `json:"residual"`
	Causes       []cause       `json:"causes"`
	Unattributed string        `json:"unattributed"`
}

// classFigure is one token class's dollars at list price on both sides. It
// is the first line of the dollar comparison, read only where the cost report
// splits token cost by class.
type classFigure struct {
	Class    string `json:"class"`
	Ledger   string `json:"ledger"`
	Provider string `json:"provider"`
	Delta    string `json:"delta"`
	Within   bool   `json:"within"`
}

type cause struct {
	Name   string `json:"name"`
	Amount string `json:"amount"`
}

// errReconcileRefused is a day whose inputs `costroid reconcile` would not
// read. It is a failed day, never a missing one.
var errReconcileRefused = errors.New("costroid reconcile refused the inputs")

// reconcileDay re-runs `costroid reconcile` on one kept day.
func reconcileDay(ctx context.Context, binary string, day keptDay, scratch string, stderr io.Writer) ([]reconciledRow, error) {
	return reconcileInputs(ctx, binary, reconcileInput{
		from:       day.record.Day,
		to:         day.record.Day,
		directory:  day.directory,
		savedAt:    day.record.SavedAt,
		credential: day.record.Credential,
	}, filepath.Join(scratch, day.record.Day+".jsonl"), stderr)
}

// reconcileInput is what one pass of `costroid reconcile` reads: the days
// from and to, and a directory that holds rows.jsonl and the saved reports.
type reconcileInput struct {
	from, to, directory, savedAt, credential string
}

// reconcileInputs runs `costroid reconcile` and reads the rows it wrote to out.
// The command runs in out's directory, a temporary one, so nothing it writes
// lands in the working directory; every path it is given is absolute.
func reconcileInputs(ctx context.Context, binary string, input reconcileInput, out string, stderr io.Writer) ([]reconciledRow, error) {
	directory, err := filepath.Abs(input.directory)
	if err != nil {
		return nil, err
	}
	out, err = filepath.Abs(out)
	if err != nil {
		return nil, err
	}
	args := []string{
		"reconcile",
		"--rows", filepath.Join(directory, rowsFile),
		"--from", input.from,
		"--to", input.to,
		"--reports", filepath.Join(directory, reportsDirectory),
		"--as-of", input.savedAt,
		"--out", out,
	}
	if input.credential != "" {
		args = append(args, "--credential", input.credential)
	}
	command := exec.CommandContext(ctx, binary, args...)
	command.Dir = filepath.Dir(out)
	var said bytes.Buffer
	command.Stdout = io.Discard
	command.Stderr = &said
	err = command.Run()
	var exit *exec.ExitError
	switch {
	case err == nil, errors.As(err, &exit) && exit.ExitCode() == reconcileMissed:
	case errors.As(err, &exit):
		fmt.Fprintf(stderr, "accuracy: %s: costroid reconcile exited %d: %s", input.from, exit.ExitCode(), said.String())
		return nil, errReconcileRefused
	default:
		return nil, fmt.Errorf("%s: run %s: %w", input.from, binary, err)
	}
	return readReconciled(out)
}

func readReconciled(path string) ([]reconciledRow, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var rows []reconciledRow
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, maxRow)
	for scanner.Scan() {
		var row reconciledRow
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		rounding, err := reconcile.StoredRounding(scanner.Bytes())
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		row.rounding = rounding
		rows = append(rows, row)
	}
	return rows, scanner.Err()
}

// labelRow is the part of a ledger row that names who ran, what priced it
// and what it cost.
type labelRow struct {
	BillingCurrency     string     `json:"BillingCurrency"`
	ChargePeriodStart   time.Time  `json:"ChargePeriodStart"`
	ListCost            string     `json:"ListCost"`
	ServiceProviderName string     `json:"ServiceProviderName"`
	SubAccountID        *string    `json:"SubAccountId"`
	Tags                focus.Tags `json:"Tags"`
	CatalogVersion      *string    `json:"x_CostroidCatalogVersion"`
}

// tag reads one tag. A value that is not a string reads as absent, as
// reconciliation reads it: the convention's tags are strings.
func (r labelRow) tag(key string) string {
	value, _ := r.Tags.Text(key)
	return value
}

// labels holds the day's rows, read for what the page names beside a figure.
type labels struct {
	rows []labelRow
}

func readLabels(day keptDay) (labels, error) {
	file, err := os.Open(filepath.Join(day.directory, rowsFile))
	if err != nil {
		return labels{}, err
	}
	defer file.Close()
	var kept labels
	decoder := json.NewDecoder(file)
	for {
		var row labelRow
		err := decoder.Decode(&row)
		if errors.Is(err, io.EOF) {
			return kept, nil
		}
		if err != nil {
			return labels{}, fmt.Errorf("%s: %w", file.Name(), err)
		}
		if row.ChargePeriodStart.UTC().Format(dayLayout) == day.record.Day {
			kept.rows = append(kept.rows, row)
		}
	}
}

// named is what a line says about the rows behind it: the agents, the
// catalogs, the sources and the measured cost, each currency on its own.
type named struct {
	agent, catalog, source, measured string
}

// of reads the rows that match a source and credential. Empty strings match
// every row. The measured cost is the rows' own list cost at the measured
// basis, so it reads even on a day with no provider report.
func (l labels) of(source, credential, fallback string) (named, error) {
	var agents, catalogs, sources []string
	measured := map[string]decimal.Decimal{}
	for _, row := range l.rows {
		rowSource := strings.ToLower(row.ServiceProviderName)
		rowCredential := fallback
		if row.SubAccountID != nil {
			rowCredential = *row.SubAccountID
		}
		if (source != "" && rowSource != source) || (credential != "" && rowCredential != credential) {
			continue
		}
		agents = appendNew(agents, strings.TrimSpace(row.tag(focus.TagAgent)+" "+row.tag(focus.TagAgentVersion)))
		if row.CatalogVersion != nil {
			catalogs = appendNew(catalogs, *row.CatalogVersion)
		}
		sources = appendNew(sources, rowSource)
		if focus.CostBasis(row.tag(focus.TagCostBasis)) != focus.Measured {
			continue
		}
		cost, err := decimal.Parse(row.ListCost)
		if err != nil {
			return named{}, fmt.Errorf("ListCost: %w", err)
		}
		measured[row.BillingCurrency] = measured[row.BillingCurrency].Add(cost)
	}
	return named{agent: joined(agents), catalog: joined(catalogs), source: joined(sources), measured: costs(measured)}, nil
}

// costs writes one amount per currency. Currencies are never added together.
func costs(byCurrency map[string]decimal.Decimal) string {
	amounts := make([]string, 0, len(byCurrency))
	for currency, amount := range byCurrency {
		amounts = append(amounts, amount.String()+" "+currency)
	}
	return joined(amounts)
}

func appendNew(names []string, name string) []string {
	if name == "" || slices.Contains(names, name) {
		return names
	}
	return append(names, name)
}

func joined(names []string) string {
	if len(names) == 0 {
		return noFigure
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}

// linesOf recomputes one kept day's lines.
func linesOf(ctx context.Context, binary string, day keptDay, scratch string, stderr io.Writer) ([]line, error) {
	if day.record.Report == reportNone {
		return wholeDay(day, failNoReport)
	}
	reconciled, err := reconcileDay(ctx, binary, day, scratch, stderr)
	if errors.Is(err, errReconcileRefused) {
		return wholeDay(day, failRefused)
	}
	if err != nil {
		return nil, err
	}
	return reconciledLines(day, reconciled, reconciled)
}

// wholeDay is the one line of a day no reconciliation row stands for.
func wholeDay(day keptDay, failure string) ([]line, error) {
	rows, err := readLabels(day)
	if err != nil {
		return nil, err
	}
	about, err := rows.of("", "", day.record.Credential)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", day.record.Day, err)
	}
	if about.source == noFigure {
		failure = failNoRows
	}
	return []line{{day: day.record.Day, named: about, digest: day.digest, failures: []string{failure}}}, nil
}

// reconciledLines judges the reconciliation rows of one kept day. pass holds
// every row of the reconciliation they came from, so a later day of a span
// reads by its first day's row, as the contract's reader does.
func reconciledLines(day keptDay, reconciled, pass []reconciledRow) ([]line, error) {
	if len(reconciled) == 0 {
		return wholeDay(day, failNoReconciliation)
	}
	rows, err := readLabels(day)
	if err != nil {
		return nil, err
	}
	lines := make([]line, 0, len(reconciled))
	for _, row := range reconciled {
		about, err := rows.of(row.Source, row.Credential, day.record.Credential)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", day.record.Day, err)
		}
		judged, err := judgeIn(row, pass)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", day.record.Day, err)
		}
		about.source = row.Source
		judged.named, judged.digest = about, day.digest
		lines = append(lines, judged)
	}
	return lines, nil
}

// The verdicts a line can fail with.
const (
	failNoReport         = "no provider report"
	failNoRows           = "no rows"
	failRefused          = "inputs refused"
	failNoReconciliation = "nothing reconciled"
	failPending          = "pending"
	failTokens           = "token miss"
	failPrices           = "price miss"
	failNoBill           = "no API bill"
	failClassDollars     = "class dollar miss"
	failDollars          = "dollar miss"
)

// judgeIn judges a row, and a later day of a span by its first day's row: it
// takes that row's verdict and holds no figure of its own, so the span counts
// once among the days reconciled.
func judgeIn(row reconciledRow, pass []reconciledRow) (line, error) {
	if !row.laterInSpan() {
		return judge(row)
	}
	first, err := firstOf(row, pass)
	if err != nil {
		return line{}, err
	}
	judged, err := judge(first)
	if err != nil {
		return line{}, err
	}
	judged.day, judged.tokens, judged.dollars, judged.rounding = row.Day, nil, nil, reconcile.Rounding{}
	return judged, nil
}

// judge reads one reconciliation row. Tokens and prices pass only as
// `reconcile` judged them, at the precision the cost report states. Each
// class's dollars pass within 1%, as `reconcile` judged them, where the cost
// report splits them, or by less than the report's rounding of the lines in
// the class. The day's dollars pass within 10%, or within 10% once the named
// causes are taken out of the residual.
func judge(row reconciledRow) (line, error) {
	judged := line{day: row.Day, tokens: row.Tokens, dollars: row.Dollars, rounding: row.rounding}
	switch reconcile.State(row.State) {
	case reconcile.Pending:
		judged.failures = append(judged.failures, failPending)
		return judged, nil
	case reconcile.TokensMiss:
		judged.failures = append(judged.failures, failTokens)
	case reconcile.PriceMiss:
		judged.failures = append(judged.failures, failPrices)
	case reconcile.Matched:
	default:
		return line{}, fmt.Errorf("unknown state %q", row.State)
	}
	if row.Dollars == nil {
		return line{}, errors.New("a settled row has no dollar figures")
	}
	missed := func(class classFigure) bool {
		_, rounded := row.rounding.Within(focus.TokenClass(class.Class))
		return !class.Within && !rounded
	}
	if slices.ContainsFunc(row.Dollars.Classes, missed) {
		judged.failures = append(judged.failures, failClassDollars)
	}
	switch reconcile.DollarVerdict(row.Dollars.Verdict) {
	case reconcile.Within:
	case reconcile.NoBill:
		judged.failures = append(judged.failures, failNoBill)
	case reconcile.Outside:
		explained, err := explained(*row.Dollars)
		if err != nil {
			return line{}, err
		}
		if !explained {
			judged.failures = append(judged.failures, failDollars)
		}
		judged.explained = explained
	default:
		return line{}, fmt.Errorf("unknown dollar verdict %q", row.Dollars.Verdict)
	}
	return judged, nil
}

// explained reports whether named causes bring the residual inside the
// tolerance: what no cause reached is at most 10% of the provider's figure.
func explained(dollars dollarFigure) (bool, error) {
	if len(dollars.Causes) == 0 {
		return false, nil
	}
	unattributed, err := amountOf(dollars.Unattributed)
	if err != nil {
		return false, err
	}
	provider, err := amountOf(dollars.Provider)
	if err != nil {
		return false, err
	}
	size, known := reconcile.PercentOf(unattributed, provider).Size()
	if !known {
		return unattributed.Sign() == 0, nil
	}
	return size.Cmp(big.NewRat(reconcile.DollarTolerancePercent, 1)) <= 0, nil
}
