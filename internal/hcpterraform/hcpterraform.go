// Package hcpterraform reads a cost estimate that HCP Terraform or Terraform
// Enterprise made for a run, as the API's GET /cost-estimates/:id answers it,
// and turns it into one Costroid row with the basis estimate.
//
// The estimate is a workspace's monthly cost if the run's plan were applied.
// HashiCorp's API reference states its amounts as decimal strings and names
// no currency, so the caller states the currency and the row says it did.
// The reference documents the per-resource detail in the estimate's
// resources attribute as low-level detail whose keys and structure may
// change, so the reader reads the totals and the resource counts alone.
//
// The workflow fetches the estimate with its own token. Costroid never calls
// the API and never holds a token.
package hcpterraform

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
)

const (
	// MaxBytes bounds the document. The totals and counts take a few hundred
	// bytes; the resources attribute of a large workspace takes more.
	MaxBytes = 4 << 20
	// DefaultSource is the costroid/cost_source of the row when the caller
	// names none.
	DefaultSource = "hcp-terraform"
	// resourceType is the JSON:API type of a cost estimate.
	resourceType = "cost-estimates"
	// finished is the one status whose figures the reader takes.
	finished = "finished"
	// maxID bounds the estimate's id, which the row and the comment repeat.
	maxID = 64
	// serviceName names what made the figure, since the estimate names no
	// cloud service of its own.
	serviceName = "HCP Terraform cost estimation"
)

var (
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
	idPattern       = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	signedPattern   = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?$`)
)

// Options are what the caller states about the estimate and adds to the row.
type Options struct {
	// Currency is the ISO 4217 code of the estimate's amounts, which the API
	// does not state. It is required.
	Currency string
	// Source is costroid/cost_source, DefaultSource when empty.
	Source string
	// Tags are the CI system's join keys. The document never sets them.
	Tags map[string]string
	// BillingAccount fills BillingAccountId. The estimate names none.
	BillingAccount string
}

// Estimate is what the reader took from the document.
type Estimate struct {
	ID string
	// Prior is the workspace's monthly cost before the run, Proposed after
	// it, and Change the difference, which can be negative.
	Prior, Proposed, Change decimal.Decimal
	// Resources counts the resources the estimate looked at, and Unmatched
	// those it matched to no price, whose cost no figure holds.
	Resources, Unmatched int
	// FinishedAt is when the estimate finished. Its UTC month is the row's
	// charge period.
	FinishedAt time.Time
}

// MatchesNothing says that no resource of the estimate has a price, so its
// zero is no cost that anything was held to.
func (e Estimate) MatchesNothing() bool {
	return e.Resources > 0 && e.Unmatched == e.Resources && e.Prior.Sign() == 0 && e.Proposed.Sign() == 0
}

// Read reads the body of GET /cost-estimates/:id and returns the estimate
// and its row. The row's ListCost is the proposed monthly cost: the row
// contract holds no negative amount, and the change can be one. The prior
// cost, the change and the count of unmatched resources are notes in its
// ChargeDescription. A document the reader refuses adds no row.
func Read(source io.Reader, options Options) (Estimate, focus.Row, error) {
	if !currencyPattern.MatchString(options.Currency) {
		return Estimate{}, focus.Row{}, ErrNoCurrency
	}
	sourceName := options.Source
	if sourceName == "" {
		sourceName = DefaultSource
	}
	if err := focusfile.CheckSource(sourceName); err != nil {
		return Estimate{}, focus.Row{}, fmt.Errorf("hcpterraform: the source %w", err)
	}
	data, err := io.ReadAll(io.LimitReader(source, MaxBytes+1))
	if err != nil {
		return Estimate{}, focus.Row{}, fmt.Errorf("hcpterraform: read: %w", err)
	}
	if len(data) > MaxBytes {
		return Estimate{}, focus.Row{}, ErrTooLarge
	}
	estimate, err := parse(data)
	if err != nil {
		return Estimate{}, focus.Row{}, err
	}
	digest := sha256.Sum256(data)
	standIn := strings.Join([]string{sourceName, options.Tags[focus.TagCommitSHA], options.Tags[focus.TagWorkflowRunID], hex.EncodeToString(digest[:])}, ":")
	return estimate, estimate.row(sourceName, options, standIn), nil
}

// document is the part of the API's answer the reader reads. data is an
// object, as JSON:API states a single resource, or an array of one, as the
// sample in HashiCorp's API reference shows it.
type document struct {
	Data json.RawMessage `json:"data"`
}

type resource struct {
	ID         string     `json:"id"`
	Type       string     `json:"type"`
	Attributes attributes `json:"attributes"`
}

type attributes struct {
	Status           *string         `json:"status"`
	ErrorMessage     *string         `json:"error-message"`
	StatusTimestamps map[string]any  `json:"status-timestamps"`
	Resources        *int            `json:"resources-count"`
	Unmatched        *int            `json:"unmatched-resources-count"`
	Prior            json.RawMessage `json:"prior-monthly-cost"`
	Proposed         json.RawMessage `json:"proposed-monthly-cost"`
	Change           json.RawMessage `json:"delta-monthly-cost"`
}

func parse(data []byte) (Estimate, error) {
	var doc document
	if err := json.Unmarshal(data, &doc); err != nil {
		return Estimate{}, fmt.Errorf("%w: %v", ErrNotJSON, err)
	}
	found, err := oneResource(doc.Data)
	if err != nil {
		return Estimate{}, err
	}
	switch {
	case found.Type != resourceType:
		return Estimate{}, &Refusal{Field: "data.type", Value: found.Type, Err: ErrNotEstimate}
	case len(found.ID) > maxID || !idPattern.MatchString(found.ID):
		return Estimate{}, &Refusal{Field: "data.id", Value: found.ID, Err: ErrID}
	}
	return found.Attributes.estimate(found.ID)
}

// oneResource reads data as one resource: an object, or an array that holds
// exactly one.
func oneResource(data json.RawMessage) (resource, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return resource{}, &Refusal{Field: "data", Err: ErrNoData}
	}
	if trimmed[0] == '[' {
		var many []resource
		if err := json.Unmarshal(trimmed, &many); err != nil {
			return resource{}, &Refusal{Field: "data", Err: fmt.Errorf("%w: %v", ErrNotEstimate, err)}
		}
		if len(many) != 1 {
			return resource{}, &Refusal{Field: "data", Value: fmt.Sprintf("%d resources", len(many)), Err: ErrNotOne}
		}
		return many[0], nil
	}
	var one resource
	if err := json.Unmarshal(trimmed, &one); err != nil {
		return resource{}, &Refusal{Field: "data", Err: fmt.Errorf("%w: %v", ErrNotEstimate, err)}
	}
	return one, nil
}

func (a attributes) estimate(id string) (Estimate, error) {
	switch {
	case a.Status == nil:
		return Estimate{}, &Refusal{Field: field("status"), Err: ErrNoStatus}
	case *a.Status != finished:
		return Estimate{}, &Refusal{Field: field("status"), Value: *a.Status, Err: ErrNotFinished}
	}
	estimate := Estimate{ID: id}
	var err error
	if estimate.Prior, err = readAmount("prior-monthly-cost", a.Prior, false); err != nil {
		return Estimate{}, err
	}
	if estimate.Proposed, err = readAmount("proposed-monthly-cost", a.Proposed, false); err != nil {
		return Estimate{}, err
	}
	if estimate.Change, err = readAmount("delta-monthly-cost", a.Change, true); err != nil {
		return Estimate{}, err
	}
	if !a.addsUp(estimate) {
		return Estimate{}, &Refusal{Field: field("delta-monthly-cost"), Value: estimate.Change.String(), Err: ErrChange}
	}
	if estimate.Resources, err = readCount("resources-count", a.Resources); err != nil {
		return Estimate{}, err
	}
	if estimate.Unmatched, err = readCount("unmatched-resources-count", a.Unmatched); err != nil {
		return Estimate{}, err
	}
	if estimate.Unmatched > estimate.Resources {
		return Estimate{}, &Refusal{Field: field("unmatched-resources-count"), Value: fmt.Sprint(estimate.Unmatched), Err: ErrCounts}
	}
	if estimate.FinishedAt, err = finishedAt(a.StatusTimestamps); err != nil {
		return Estimate{}, err
	}
	return estimate, nil
}

// addsUp says that the change stated is the proposed cost less the prior one.
// Each of the three may have been rounded by itself, so they may be apart by
// one unit of the last digit any of them states.
func (a attributes) addsUp(e Estimate) bool {
	digits := 0
	for _, raw := range []json.RawMessage{a.Prior, a.Proposed, a.Change} {
		// Each was read as the text of a decimal.
		_, fraction, _ := strings.Cut(strings.Trim(string(raw), `"`), ".")
		digits = max(digits, len(fraction))
	}
	unit := decimal.MustParse("1")
	if digits > 0 {
		unit = decimal.MustParse("0." + strings.Repeat("0", digits-1) + "1")
	}
	apart := e.Proposed.Sub(e.Prior).Sub(e.Change)
	return apart.Cmp(unit) <= 0 && apart.Cmp(decimal.Decimal{}.Sub(unit)) >= 0
}

func field(name string) string {
	return "data.attributes." + name
}

// readAmount reads a decimal the API states as a string. Only the change can
// be negative. Each amount keeps at most the row contract's 12 fractional
// digits, so the notes repeat what the row can hold.
func readAmount(name string, raw json.RawMessage, signed bool) (decimal.Decimal, error) {
	var text string
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return decimal.Decimal{}, &Refusal{Field: field(name), Err: ErrNoAmount}
	}
	if err := json.Unmarshal(raw, &text); err != nil {
		return decimal.Decimal{}, &Refusal{Field: field(name), Value: string(raw), Err: ErrNotString}
	}
	negative := strings.HasPrefix(text, "-")
	switch {
	case len(text) > decimal.MaxLength || !signedPattern.MatchString(text):
		return decimal.Decimal{}, &Refusal{Field: field(name), Value: text, Err: ErrNotDecimal}
	case negative && !signed:
		return decimal.Decimal{}, &Refusal{Field: field(name), Value: text, Err: ErrNegative}
	}
	amount, err := focusfile.ReadFigure(strings.TrimPrefix(text, "-"))
	if err != nil {
		return decimal.Decimal{}, &Refusal{Field: field(name), Value: text, Err: err}
	}
	if negative {
		amount = decimal.Decimal{}.Sub(amount)
	}
	return amount, nil
}

func readCount(name string, count *int) (int, error) {
	switch {
	case count == nil:
		return 0, &Refusal{Field: field(name), Err: ErrNoCount}
	case *count < 0:
		return 0, &Refusal{Field: field(name), Value: fmt.Sprint(*count), Err: ErrCounts}
	}
	return *count, nil
}

// finishedAt reads status-timestamps.finished-at, in RFC 3339 with an
// offset, as the reference's sample writes it.
func finishedAt(timestamps map[string]any) (time.Time, error) {
	const name = "status-timestamps.finished-at"
	text, stated := timestamps["finished-at"].(string)
	if !stated {
		return time.Time{}, &Refusal{Field: field(name), Err: ErrNoFinish}
	}
	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return time.Time{}, &Refusal{Field: field(name), Value: text, Err: ErrNoFinish}
	}
	return at.UTC(), nil
}

// row is the estimate's one row: the proposed monthly cost over the UTC
// month the estimate finished in.
func (e Estimate) row(source string, options Options, standIn string) focus.Row {
	start, end := focus.BillingPeriod(e.FinishedAt)
	notes := focusfile.Notes{
		Prior:          &e.Prior,
		Change:         &e.Change,
		Resources:      e.Resources,
		Unmatched:      e.Unmatched,
		CurrencyStated: true,
	}
	return focusfile.Estimate{
		Figure:         e.Proposed,
		Currency:       options.Currency,
		Start:          start,
		End:            end,
		Description:    notes.Describe(e.ID),
		BillingAccount: options.BillingAccount,
		ServiceName:    serviceName,
		Tags:           focusfile.EstimateTags(source, options.Tags),
		RowID:          focus.RowIdentity(standIn, focus.TokenClass(focusfile.NotStated)),
	}.Row()
}

// The refusals. Each says what is wrong and what to do instead.
var (
	ErrNoCurrency  = errors.New("HCP Terraform states no currency for its estimates: state the currency the workspace's prices are in, as an ISO 4217 code such as USD")
	ErrTooLarge    = fmt.Errorf("the document is over %d bytes: save the answer of GET /cost-estimates/:id for one estimate", MaxBytes)
	ErrNotJSON     = errors.New("the document is not JSON: save the body of GET /cost-estimates/:id as the API answered it")
	ErrNoData      = errors.New("the document holds no data: save the body of GET /cost-estimates/:id, not an error object")
	ErrNotOne      = errors.New("data holds more than one resource: save one cost estimate per file")
	ErrNotEstimate = errors.New("data is not a cost estimate: save the body of GET /cost-estimates/:id, whose data has the type cost-estimates")
	ErrID          = fmt.Errorf("the estimate's id is empty, longer than %d characters or holds characters outside letters, digits, hyphens and underscores", maxID)
	ErrNoStatus    = errors.New("the estimate states no status: save the body of GET /cost-estimates/:id")
	ErrNotFinished = errors.New("the estimate has not finished, so its figures are not final: fetch it again once its status reads finished")
	ErrNoAmount    = errors.New("the estimate states no amount here")
	ErrNotString   = errors.New("the amount is not a JSON string, as the API states it")
	ErrNotDecimal  = errors.New("not a plain decimal, such as 25.488")
	ErrNegative    = errors.New("negative, and only the change between two monthly costs can be")
	ErrChange      = errors.New("not the proposed monthly cost less the prior one, so the three contradict each other: save the answer of GET /cost-estimates/:id as the API gave it")
	ErrNoCount     = errors.New("the estimate states no resource count here")
	ErrCounts      = errors.New("the resource counts do not add up: no count is negative, and the unmatched resources are some of all the resources")
	ErrNoFinish    = errors.New("the estimate states no time it finished, in RFC 3339, which sets the month its figure is for")
)

// Refusal is a document Read refused: the field at fault, the value it
// holds, and why.
type Refusal struct {
	Field string
	Value string
	Err   error
}

// maxQuoted bounds the part of a refused value an error repeats.
const maxQuoted = 64

func (r *Refusal) Error() string {
	where := r.Field
	if r.Value != "" {
		value := []rune(r.Value)
		if len(value) > maxQuoted {
			value = append(value[:maxQuoted], []rune("...")...)
		}
		where += fmt.Sprintf(" %q", string(value))
	}
	return where + ": " + r.Err.Error()
}

func (r *Refusal) Unwrap() error {
	return r.Err
}
