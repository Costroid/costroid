package policy

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
)

const (
	maxAmountLength = 64
	// maxModelLength is the longest model id a comment prints.
	maxModelLength = 128
	// maxNamedModels bounds the models a verdict names, so a rows file with
	// many models cannot grow the check run past what the host stores.
	maxNamedModels = 10
)

var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

// modelPattern is a model id a comment may print as a code span, and the
// only one a verdict names.
var modelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/+-]*$`)

// rowModelPattern is a model id a run's rows state: the tag set's
// costroid/model, opened by a letter or a digit, such as a cloud's id with an
// @ version. A row whose costroid/model is outside both patterns has a model
// the check cannot read.
var rowModelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@-]*$`)

// readableModel says whether the check reads a model id.
func readableModel(model string) bool {
	return len(model) <= maxModelLength && (modelPattern.MatchString(model) || rowModelPattern.MatchString(model))
}

// Usage is one run's rows, reduced to what the pack reads.
type Usage struct {
	Rows       int
	Currencies []CurrencyUsage
	// Recording says the rows are the demo's recorded run, each marked
	// costroid/origin recording: no spend of the person who holds the file.
	Recording bool
	// Estimates are the figures of the estimate rows at the basis estimate,
	// one per currency, source and charge period, sorted. No rule but
	// infrastructure_budget and infrastructure_increase reads them.
	Estimates []EstimateFigure
}

// EstimateFigure is the exact sum of the estimate rows that share a
// currency, a source and a charge period.
type EstimateFigure struct {
	Currency string
	Source   string
	ListCost decimal.Decimal
	// Increase is what the change adds to the monthly cost, over the parts
	// with a price on both sides of it. Nil unless every row states the cost
	// before the change.
	Increase *decimal.Decimal
	// UnpricedChanges counts the parts the change adds or changes that have
	// no price, or a price on one side only, which Increase leaves out.
	UnpricedChanges int
	// Covers is what the rows hold when that is not every resource, so that
	// ListCost is not what the month costs: a Covers word of focusfile, and
	// empty otherwise.
	Covers string
	// Start and End are the charge period, the end exclusive.
	Start, End time.Time
}

// Monthly reports whether the figure is for one whole UTC calendar month,
// the period the infrastructure settings state an amount for.
func (e EstimateFigure) Monthly() bool {
	first := time.Date(e.Start.Year(), e.Start.Month(), 1, 0, 0, 0, 0, time.UTC)
	return e.Start.Equal(first) && e.End.Equal(first.AddDate(0, 1, 0))
}

// CurrencyUsage is the rows of one currency. ListCost is their exact sum, and
// no sum spans two currencies.
type CurrencyUsage struct {
	Currency string
	ListCost decimal.Decimal
	Rows     int
	// UnattributedRows never satisfy a budget rule.
	UnattributedRows int
	// JoinableRows are unattributed, and name a credential, a pull
	// request and a head commit, so a token-verified join would grade them
	// exact.
	JoinableRows int
	// Models counts the rows that name each model in their costroid/model
	// tag.
	Models map[string]int
	// UnreadableModels counts the rows whose costroid/model tag is absent,
	// not a string, or not a model id.
	UnreadableModels int
}

func (u Usage) usd() (decimal.Decimal, bool) {
	for _, entry := range u.Currencies {
		if entry.Currency == "USD" {
			return entry.ListCost, true
		}
	}
	return decimal.Decimal{}, false
}

func (u Usage) joinable() int {
	count := 0
	for _, entry := range u.Currencies {
		count += entry.JoinableRows
	}
	return count
}

// modelRows counts the rows whose model the allowlist refuses and the rows
// whose model cannot be read. outside names the refused models a comment may
// print, sorted, at most maxNamedModels of them.
func (u Usage) modelRows(settings Settings) (refused, unreadable int, outside []string) {
	names := map[string]bool{}
	for _, entry := range u.Currencies {
		unreadable += entry.UnreadableModels
		for model, rows := range entry.Models {
			if !settings.allows(model) {
				refused += rows
				names[model] = modelPattern.MatchString(model)
			}
		}
	}
	maps.DeleteFunc(names, func(_ string, printed bool) bool { return !printed })
	outside = slices.Sorted(maps.Keys(names))
	return refused, unreadable, outside[:min(len(outside), maxNamedModels)]
}

type usageRow struct {
	BillingCurrency   string     `json:"BillingCurrency"`
	ListCost          string     `json:"ListCost"`
	ChargePeriodStart string     `json:"ChargePeriodStart"`
	ChargePeriodEnd   string     `json:"ChargePeriodEnd"`
	ChargeDescription string     `json:"ChargeDescription"`
	SubAccountID      *string    `json:"SubAccountId"`
	Tags              focus.Tags `json:"Tags"`
}

// tag reads a string tag, empty when it is absent or not a string.
func (r usageRow) tag(key string) string {
	value, _ := r.Tags.Text(key)
	return value
}

// joinable applies the ledger's rule for an exact grade to a row that
// lacks only the token: a credential that is not the session id, a pull
// request and a head.
func (r usageRow) joinable() bool {
	credential := ""
	if r.SubAccountID != nil {
		credential = *r.SubAccountID
	}
	return credential != "" && credential != r.tag(focus.TagSessionID) &&
		r.tag(focus.TagPR) != "" && r.tag(focus.TagCommitSHA) != ""
}

// TagOrigin says what a row is when it is not a run's own row to send and
// store. OriginDeveloperMachine marks a row counted on a developer's own
// machine, whose session counts the developer stated in a receipt.
// OriginRecording marks a row of the recorded run costroid demo --out writes.
const (
	TagOrigin              = "costroid/origin"
	OriginDeveloperMachine = "developer_machine"
	OriginRecording        = "recording"
)

// ErrOriginRow refuses a rows file that holds a row stating
// costroid/origin. Such a row is counted from a developer's own session file,
// and a report keeps it in memory alone: no rows file carries one. A job that
// tagged its own run's rows so would make them vanish from the run's figure
// and every rule, so the file is refused whole, as for any row that is not
// valid.
var ErrOriginRow = errors.New("the row states costroid/origin, which marks a row from a developer's machine, and a rows file never carries one")

// ErrRecordedRow refuses a rows file that holds a row of the demo's recorded
// run wherever rows are sent, written for another tool or reported from a
// job. A recording is no spend of the person who holds it. A job that tagged
// its own run's rows so would have them read as no spend of its pull request,
// so the file is refused whole there, as for any value of costroid/origin.
var ErrRecordedRow = errors.New("the row states costroid/origin recording, which marks the demo's recorded run, no spend of yours: only costroid policy and costroid report --preview read such a file")

// ErrMixedRecording refuses a rows file that holds a row of the demo's
// recorded run beside a row that is not one. What reads a recording says that
// its figures are recorded, and that would be false of the other rows.
var ErrMixedRecording = errors.New("the file mixes rows of the demo's recorded run, marked costroid/origin recording, with rows that are not: a recording stands alone in its file")

// RefuseOriginRows holds a rows file a job wrote to the rule a report in a
// job applies as it reads: it refuses the file at the first row that states
// costroid/origin, with ErrRecordedRow for a row of the demo's recorded run
// and ErrOriginRow for any other, before a command sends or writes any of
// it. A line that is no row is left to the command's own reader, which
// refuses it in its own words.
func RefuseOriginRows(rows []byte) error {
	err := focus.EachLine(bytes.NewReader(rows), func(line []byte) error {
		var row struct {
			Tags focus.Tags `json:"Tags"`
		}
		if json.Unmarshal(line, &row) != nil {
			return nil
		}
		switch Classify(row.Tags) {
		case ReceiptRow:
			return ErrOriginRow
		case RecordedRow:
			return ErrRecordedRow
		}
		return nil
	})
	var fault *focus.LineError
	if errors.As(err, &fault) && (errors.Is(fault.Err, ErrOriginRow) || errors.Is(fault.Err, ErrRecordedRow)) {
		return fmt.Errorf("rows line %d: %w", fault.Line, fault.Err)
	}
	return nil
}

// Kind is what a row is to a report.
type Kind int

// The kinds of row. Only a run's row reaches a rule, a budget, a total or a
// figure of the run.
const (
	// RunRow is a row of the run's own agent.
	RunRow Kind = iota
	// EstimateRow states a cost source and names no agent: an infrastructure
	// estimate the workflow added.
	EstimateRow
	// ReceiptRow carries costroid/origin at any value but recording: a row
	// counted from a developer's own session file.
	ReceiptRow
	// RecordedRow carries costroid/origin recording: a row of the demo's
	// recorded run. It is a run's row, of a run that is not the reader's own.
	// costroid policy and a preview read a file of them as a run's rows and
	// say so, and nothing sends, stores or reports one.
	RecordedRow
)

// Classify says what a row is, by its tags. It is the one place that decides
// which rows are a run's: every reader that sums or judges a run's rows reads
// through it. A row that names costroid/origin is never a run's own, whatever
// else the row says, so a row from a developer's machine can neither raise
// nor satisfy a budget. Only the value recording, as a string, makes it a
// RecordedRow. Any other value reads as a ReceiptRow.
func Classify(tags focus.Tags) Kind {
	if _, stated := tags[TagOrigin]; stated {
		if origin, err := tags.Text(TagOrigin); err == nil && origin == OriginRecording {
			return RecordedRow
		}
		return ReceiptRow
	}
	agent, _ := tags.Text(focus.TagAgent)
	source, _ := tags.Text(focus.TagCostSource)
	if agent == "" && source != "" {
		return EstimateRow
	}
	return RunRow
}

// ClassifyRow is Classify for a row a writer holds.
func ClassifyRow(row focus.Row) Kind {
	tags := make(focus.Tags, len(row.Tags))
	for key, value := range row.Tags {
		tags[key], _ = json.Marshal(value)
	}
	return Classify(tags)
}

// Recording follows the rows of one file as they are read, and says whether
// the file is the demo's recorded run: every row a RecordedRow.
type Recording struct {
	recorded, other bool
}

// Hold takes the kind of the next row. It answers ErrMixedRecording at the
// first row that makes the file hold a recorded row beside one that is not.
func (r *Recording) Hold(kind Kind) error {
	if kind == RecordedRow {
		r.recorded = true
	} else {
		r.other = true
	}
	if r.recorded && r.other {
		return ErrMixedRecording
	}
	return nil
}

// Whole reports whether the file held rows, each one recorded.
func (r Recording) Whole() bool {
	return r.recorded && !r.other
}

// ReadUsage reads FOCUS rows as JSON lines from a file the agent's job wrote.
// Every row is unattributed whatever its tags claim, because the job could
// write any tag. One bad row refuses the file: a partial total would read as a
// smaller cost. Classify says what each row is: an estimate's row is not read,
// and a row from a developer's machine refuses the file with ErrOriginRow. A
// file of the demo's recorded run is read as a run's rows, and Usage.Recording
// says so. A recorded row beside any other refuses the file with
// ErrMixedRecording.
func ReadUsage(source io.Reader) (Usage, error) {
	totals := map[string]*CurrencyUsage{}
	estimates := map[estimateKey]*EstimateFigure{}
	rows := 0
	var recording Recording
	err := focus.EachLine(source, func(line []byte) error {
		read, err := add(totals, estimates, &recording, line)
		if read {
			rows++
		}
		return err
	})
	var fault *focus.LineError
	switch {
	case errors.As(err, &fault) && errors.Is(fault.Err, focus.ErrLongLine):
		return Usage{}, fmt.Errorf("policy: rows line %d is past %d bytes", fault.Line, focus.MaxLineBytes)
	case errors.As(err, &fault):
		return Usage{}, fmt.Errorf("policy: rows line %d: %w", fault.Line, fault.Err)
	case err != nil:
		return Usage{}, fmt.Errorf("policy: read rows: %w", err)
	}
	usage := Usage{Rows: rows, Recording: recording.Whole()}
	for _, entry := range totals {
		usage.Currencies = append(usage.Currencies, *entry)
	}
	slices.SortFunc(usage.Currencies, func(a, b CurrencyUsage) int { return cmp.Compare(a.Currency, b.Currency) })
	for _, figure := range estimates {
		usage.Estimates = append(usage.Estimates, *figure)
	}
	slices.SortFunc(usage.Estimates, func(a, b EstimateFigure) int {
		return cmp.Or(cmp.Compare(a.Currency, b.Currency), a.Start.Compare(b.Start), a.End.Compare(b.End), cmp.Compare(a.Source, b.Source))
	})
	return usage, nil
}

type estimateKey struct {
	currency, source string
	start, end       time.Time
}

// addEstimate adds an estimate row to its figure. A row at another basis
// states no estimate, so no figure holds it. A row whose charge period does
// not read refuses the file, as the report's reader refuses it.
func addEstimate(estimates map[estimateKey]*EstimateFigure, row usageRow, cost decimal.Decimal) error {
	if row.tag(focus.TagCostBasis) != focusfile.Basis {
		return nil
	}
	start, err := time.Parse(focus.InstantLayout, row.ChargePeriodStart)
	if err != nil {
		return errors.New("ChargePeriodStart of an estimate row is not a UTC instant")
	}
	end, err := time.Parse(focus.InstantLayout, row.ChargePeriodEnd)
	if err != nil || !end.After(start) {
		return errors.New("ChargePeriodEnd of an estimate row is not a UTC instant after its start")
	}
	key := estimateKey{row.BillingCurrency, row.tag(focus.TagCostSource), start, end}
	figure, found := estimates[key]
	if !found {
		figure = &EstimateFigure{Currency: key.currency, Source: key.source, Increase: &decimal.Decimal{}, Start: start, End: end}
		estimates[key] = figure
	}
	figure.ListCost = figure.ListCost.Add(cost)
	notes := focusfile.ReadNotes(row.ChargeDescription)
	figure.UnpricedChanges += notes.UnpricedChanges
	figure.Covers = focusfile.Narrower(figure.Covers, notes.Covers)
	if added := notes.Increase(); added == nil || figure.Increase == nil {
		figure.Increase = nil
	} else {
		sum := figure.Increase.Add(*added)
		figure.Increase = &sum
	}
	return nil
}

// add adds one row to its currency's totals, and reports whether it read it:
// an estimate's row is checked as every row is and added to its figure, apart
// from every run's total, and a row from a developer's machine is refused. A recorded row is read as a run's row.
func add(totals map[string]*CurrencyUsage, estimates map[estimateKey]*EstimateFigure, recording *Recording, line []byte) (bool, error) {
	var row usageRow
	if err := json.Unmarshal(line, &row); err != nil {
		return false, err
	}
	if !currencyPattern.MatchString(row.BillingCurrency) {
		return false, errors.New("BillingCurrency is not an ISO code")
	}
	if len(row.ListCost) > maxAmountLength {
		return false, fmt.Errorf("ListCost is past %d characters", maxAmountLength)
	}
	cost, err := decimal.Parse(row.ListCost)
	if err != nil {
		return false, fmt.Errorf("ListCost: %w", err)
	}
	if cost.Scale() > focus.MaxScale {
		return false, fmt.Errorf("ListCost has more than %d fractional digits", focus.MaxScale)
	}
	kind := Classify(row.Tags)
	if kind == ReceiptRow {
		return false, ErrOriginRow
	}
	if err := recording.Hold(kind); err != nil {
		return false, err
	}
	if kind == EstimateRow {
		return false, addEstimate(estimates, row, cost)
	}
	entry, found := totals[row.BillingCurrency]
	if !found {
		entry = &CurrencyUsage{Currency: row.BillingCurrency, Models: map[string]int{}}
		totals[row.BillingCurrency] = entry
	}
	if model := row.tag(focus.TagModel); readableModel(model) {
		entry.Models[model]++
	} else {
		entry.UnreadableModels++
	}
	entry.ListCost = entry.ListCost.Add(cost)
	entry.Rows++
	entry.UnattributedRows++
	if row.joinable() {
		entry.JoinableRows++
	}
	return true, nil
}
