// Package bill turns what Anthropic or OpenAI answers an administrator into
// the bill of a month, as one FOCUS 1.5 file.
//
// The same answers give the same bytes, whoever converts them and in whatever
// order a page lists its rows. A month is written whole up to its last whole
// day, or not at all: an answer that cannot be turned into a bill exactly is
// refused, and no figure is rounded or left out in silence.
package bill

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/Costroid/costroid/internal/adminapi"
)

// Reason says why a run brought no bill, by integration/v0.20's names.
type Reason string

// The reasons a run fails for.
const (
	KeyMissing          Reason = "key_missing"
	KeyRefused          Reason = "key_refused"
	ProviderUnavailable Reason = "provider_unavailable"
	AnswerNotRead       Reason = "answer_not_read"
	Refused             Reason = "bill_refused"
)

// Failure is a run that brought no bill, and the sentence its log says.
type Failure struct {
	Reason Reason
	Say    string
	// Cause is the refusal behind it, where there is one.
	Cause error
}

func (f *Failure) Error() string { return f.Say }

func (f *Failure) Unwrap() error { return f.Cause }

func notRead(format string, values ...any) error {
	return &Failure{Reason: AnswerNotRead, Say: fmt.Sprintf(format, values...)}
}

// Account is the billing account every row names. Neither provider's cost
// answer states one.
type Account struct {
	ID   string
	Name string
}

// Check refuses an account that is blank or holds a control character.
func (a Account) Check() error {
	for _, field := range []struct{ flag, value string }{{"--account-id", a.ID}, {"--account-name", a.Name}} {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("%s names the billing account on every row, and it is empty", field.flag)
		}
		if strings.ContainsFunc(field.value, unicode.IsControl) {
			return fmt.Errorf("%s holds a control character", field.flag)
		}
	}
	return nil
}

// Month is a UTC month by its first instant.
type Month struct{ start time.Time }

// MonthOf is the month that holds an instant.
func MonthOf(at time.Time) Month {
	at = at.UTC()
	return Month{time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, time.UTC)}
}

func (m Month) String() string { return m.start.Format("2006-01") }

// Before is the month count months earlier.
func (m Month) Before(count int) Month { return Month{m.start.AddDate(0, -count, 0)} }

func (m Month) end() time.Time { return m.start.AddDate(0, 1, 0) }

// until is the end of the month, or of its last whole UTC day so far.
func (m Month) until(now time.Time) time.Time {
	if today := now.UTC().Truncate(24 * time.Hour); today.Before(m.end()) {
		return today
	}
	return m.end()
}

// Bill is what a provider answered for one month.
type Bill struct {
	Month Month
	// File is the FOCUS file. It is empty where the month so far cost nothing.
	File []byte
	Rows int
	// Through is the last day the provider's figures reach, or zero where it
	// had none.
	Through time.Time
	// WithoutTeam is how many people of the answer have no team, where teams
	// are written.
	WithoutTeam int
	// Apart is how many charges carry no tag, because the provider's two
	// answers do not state the same cost for them.
	Apart int
	// NamedByID says that the key may not read the names of the workspaces, so
	// the rows name each by its id.
	NamedByID bool
}

// answer is what a provider answered: the charges, the last day its figures
// reach, and what became of the teams.
type answer struct {
	charges            []charge
	through            time.Time
	withoutTeam, apart int
}

// Provider is one of the two whose bill can be read under an admin key.
type Provider struct {
	// Name is the first word of its source, and Title what its rows name.
	Name, Title string
	// Variable holds the admin key.
	Variable string

	service   string
	authorize func(string) adminapi.Authorizer
	columns   []column
	// NamesPeople says that the provider answers a cost by person.
	NamesPeople bool
	// detailsWhereStated adds the details of the price as a last column to a
	// file of which a charge states them.
	detailsWhereStated bool
	// first is the earliest month its API answers for, and reach how long
	// before now a month may begin. Zero values bound nothing.
	first Month
	reach time.Duration
	read  func(context.Context, *Reader, Month, time.Time) (answer, error)
}

// Providers are the two, by name.
var Providers = map[string]*Provider{"anthropic": anthropic, "openai": openAI}

// Reaches reports whether the provider still answers for a month.
func (p *Provider) Reaches(month Month, now time.Time) bool {
	return !month.start.Before(p.first.start) && (p.reach == 0 || now.Sub(month.start) <= p.reach)
}

// Reader reads one organization's bills.
type Reader struct {
	Provider *Provider
	Account  Account
	Client   adminapi.Doer
	Key      string
	// Waits are how long to wait before each time a request is asked again.
	Waits []time.Duration
	// Teams are who is in which team, or nil. Only Anthropic names people.
	Teams *Teams

	names        map[string]string
	namesRefused bool
}

// Read answers the bill of a month up to its last whole UTC day.
func (r *Reader) Read(ctx context.Context, month Month, now time.Time) (Bill, error) {
	until := month.until(now)
	bill := Bill{Month: month}
	if !until.After(month.start) {
		return bill, nil
	}
	read, err := r.Provider.read(ctx, r, month, until)
	if err != nil {
		return Bill{}, fmt.Errorf("%s: %w", month, err)
	}
	bill.Through, bill.Rows = read.through, len(read.charges)
	bill.WithoutTeam, bill.Apart, bill.NamedByID = read.withoutTeam, read.apart, r.namesRefused
	if len(read.charges) > 0 {
		bill.File = r.write(month, read.charges)
	}
	return bill, nil
}

// ask sends one request, and sends it again after each of the waits while the
// provider does not answer it. A key the provider refuses is asked once.
func (r *Reader) ask(ctx context.Context, address string, query url.Values) ([]byte, error) {
	endpoint := adminapi.Endpoint{Client: r.Client, URL: address, Authorize: r.Provider.authorize(r.Key)}
	for attempt := 0; ; attempt++ {
		body, err := endpoint.Get(ctx, query)
		if err == nil {
			return body, nil
		}
		var refused *adminapi.StatusError
		switch isStatus := errors.As(err, &refused); {
		case isStatus && (refused.Status == http.StatusUnauthorized || refused.Status == http.StatusForbidden):
			return nil, &Failure{Reason: KeyRefused, Say: fmt.Sprintf("%s refused the key in %s: %v", r.Provider.Title, r.Provider.Variable, err), Cause: err}
		case isStatus && refused.Status != http.StatusTooManyRequests && refused.Status < http.StatusInternalServerError:
			return nil, notRead("%s did not take the request: %v", r.Provider.Title, err)
		case attempt == len(r.Waits):
			return nil, &Failure{Reason: ProviderUnavailable, Say: fmt.Sprintf("%s did not answer, asked %d times: %v", r.Provider.Title, attempt+1, err)}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(r.Waits[attempt]):
		}
	}
}

// maxPages bounds a chain of pages that never ends.
const maxPages = 10000

// pages asks for each page of an answer in turn. each reads one and answers
// the next one's place, or "" after the last.
func (r *Reader) pages(ctx context.Context, address string, query url.Values, cursor string, each func([]byte) (string, error)) error {
	for range maxPages {
		body, err := r.ask(ctx, address, query)
		if err != nil {
			return err
		}
		next, err := each(body)
		if err != nil || next == "" {
			return err
		}
		if next == query.Get(cursor) {
			return notRead("%s named the same next page twice", r.Provider.Title)
		}
		query.Set(cursor, next)
	}
	return notRead("%s answered more than %d pages", r.Provider.Title, maxPages)
}

// next is the place of the page after this one, or "" after the last. An
// answer that says there is more and not where is not whole.
func next(hasMore bool, place *string) (string, error) {
	if !hasMore {
		return "", nil
	}
	if place == nil || *place == "" {
		return "", notRead("an answer has more pages and does not name the next one")
	}
	return *place, nil
}
