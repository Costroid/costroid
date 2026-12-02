package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
)

// ledgerScale is the most fractional digits the ledger keeps of a figure.
const ledgerScale = 12

// keyIDPattern is a key's id as LiteLLM stores it: the SHA-256 of the key in
// hex.
var keyIDPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Count is what the gateway counted on a run's key: the key's id and its
// spend, in USD at the gateway's own prices.
type Count struct {
	KeyID string
	Spend decimal.Decimal
}

// Count reads the key with the alias, as the gateway's admin. It answers false
// when no key has the alias. LiteLLM keeps aliases unique, so a second key
// with the alias is an error.
func (c *Client) Count(ctx context.Context, adminKey, alias string) (Count, bool, error) {
	route := "/key/list?return_full_object=true&key_alias=" + url.QueryEscape(alias)
	var answer struct {
		Keys []struct {
			Token string      `json:"token"`
			Alias string      `json:"key_alias"`
			Spend json.Number `json:"spend"`
		} `json:"keys"`
	}
	if err := c.call(ctx, http.MethodGet, route, adminKey, nil, &answer); err != nil {
		return Count{}, false, err
	}
	var found []Count
	for _, key := range answer.Keys {
		if key.Alias != alias {
			continue
		}
		if !keyIDPattern.MatchString(key.Token) {
			return Count{}, false, errors.New("gateway: the key the gateway listed for the run has no SHA-256 id")
		}
		spend, err := spendOf(key.Spend)
		if err != nil {
			return Count{}, false, err
		}
		found = append(found, Count{KeyID: key.Token, Spend: spend})
	}
	switch len(found) {
	case 0:
		return Count{}, false, nil
	case 1:
		return found[0], true, nil
	}
	return Count{}, false, fmt.Errorf("gateway: the gateway lists %d keys with the run's alias", len(found))
}

// HeldKey is a key the gateway holds, as /key/list states it in full: its id,
// its alias, its budget window, and what /key/info states.
type HeldKey struct {
	KeyInfo
	ID             string  `json:"token"`
	Alias          string  `json:"key_alias"`
	BudgetDuration *string `json:"budget_duration"`
}

// Held reads the key with the id given, as the gateway's admin. It answers
// false when the gateway holds no such key. LiteLLM v1.108.1 filters
// /key/list by key_hash, the id, and lists a live key whatever its status
// when no status is asked for. A key is held only when the list names its id.
func (c *Client) Held(ctx context.Context, adminKey, keyID string) (HeldKey, bool, error) {
	var answer struct {
		Keys []HeldKey `json:"keys"`
	}
	route := "/key/list?return_full_object=true&key_hash=" + url.QueryEscape(keyID)
	if err := c.call(ctx, http.MethodGet, route, adminKey, nil, &answer); err != nil {
		return HeldKey{}, false, err
	}
	for _, key := range answer.Keys {
		if key.ID == keyID {
			return key, true, nil
		}
	}
	return HeldKey{}, false, nil
}

// HeldUnder lists the ids of the keys the gateway holds with the alias, as the
// gateway's admin.
func (c *Client) HeldUnder(ctx context.Context, adminKey, alias string) ([]string, error) {
	var answer struct {
		Keys []struct {
			Token string `json:"token"`
			Alias string `json:"key_alias"`
		} `json:"keys"`
	}
	route := "/key/list?return_full_object=true&key_alias=" + url.QueryEscape(alias)
	if err := c.call(ctx, http.MethodGet, route, adminKey, nil, &answer); err != nil {
		return nil, err
	}
	var ids []string
	for _, key := range answer.Keys {
		if key.Alias == alias {
			ids = append(ids, key.Token)
		}
	}
	return ids, nil
}

// Closed reports whether the gateway deleted a key under the alias before, as
// the gateway's admin. LiteLLM v1.108.1 keeps each key it deletes in an
// archive, which /key/list reads with status deleted, each entry with the
// time it was deleted. A gateway that keeps no archive and ignores the status
// lists its live keys in place of deleted ones, with no such time, so only an
// entry that states one counts.
func (c *Client) Closed(ctx context.Context, adminKey, alias string) (bool, error) {
	var answer struct {
		Keys []struct {
			Alias     string `json:"key_alias"`
			DeletedAt string `json:"deleted_at"`
		} `json:"keys"`
	}
	route := "/key/list?return_full_object=true&status=deleted&key_alias=" + url.QueryEscape(alias)
	if err := c.call(ctx, http.MethodGet, route, adminKey, nil, &answer); err != nil {
		return false, err
	}
	for _, key := range answer.Keys {
		if key.Alias == alias && key.DeletedAt != "" {
			return true, nil
		}
	}
	return false, nil
}

// spendOf reads a key's spend field exactly, as the number LiteLLM wrote.
func spendOf(field json.Number) (decimal.Decimal, error) {
	spend, err := decimal.ParseNumber(field.String())
	if err != nil || spend.Sign() < 0 {
		return decimal.Decimal{}, fmt.Errorf("gateway: the key's spend field reads %.40q, which is not a number of zero or more", field.String())
	}
	return spend, nil
}

// Counter reads what the gateway counted on a run's key once the figure has
// settled. LiteLLM writes spend to its store in batches, so a key read once
// can still lack its last request.
type Counter struct {
	Client   *Client
	AdminKey string
	Run      Binding
	// Poll is how often the key is read. Stable is how long a figure that has
	// moved must then hold to count as settled, and Settle bounds the whole
	// wait. settle says why.
	Poll, Stable, Settle time.Duration
}

// errNoKey is a key that is not there while its count is read.
var errNoKey = errors.New("gateway: no key has the run's alias")

// RegisteredAfterClose is a key the gateway holds under a run's alias after
// it deleted a key under that alias: a key registered after the run's close,
// whose count holds none of the run's spend.
type RegisteredAfterClose struct {
	Run Binding
}

func (r *RegisteredAfterClose) Error() string {
	return fmt.Sprintf("gateway: the gateway deleted the key of run %s, attempt %s, already, and holds a key under its alias again, registered after that", r.Run.Run, r.Run.Attempt)
}

// Settled blocks the run's key and reads it until its spend has settled as
// settle reads it, with no figure accepted early, since close has no rows to
// compare with. It answers false when no key has the run's alias. A figure
// still moving when Settle passes is answered with an error wrapping
// ErrUnsettled, and a settled figure of a key the gateway did not block with
// a *NotBlocked. When the
// gateway deleted a key under the alias before, a key it holds there now was
// registered after the run's close: its count is answered once, unsettled,
// with a *RegisteredAfterClose.
func (c Counter) Settled(ctx context.Context) (Count, bool, error) {
	read := func(ctx context.Context) (Count, error) {
		count, found, err := c.Client.Count(ctx, c.AdminKey, c.Run.Alias())
		if err == nil && !found {
			return Count{}, errNoKey
		}
		return count, err
	}
	closed, err := c.Client.Closed(ctx, c.AdminKey, c.Run.Alias())
	if err != nil {
		return Count{}, false, err
	}
	var count Count
	if closed {
		count, err = read(ctx)
		if err == nil {
			err = &RegisteredAfterClose{Run: c.Run}
		}
	} else if count, err = read(ctx); err == nil {
		count, err = c.blockAndSettle(ctx, count.KeyID, read)
	}
	if errors.Is(err, errNoKey) {
		return Count{}, false, nil
	}
	return count, true, err
}

// blockAndSettle blocks the key, so nothing spends on it from then on, and
// then reads its spend until it settles. A request that passed the gateway's
// authentication before the block can still end after it: its spend lands in
// a batch written 10 to 15 seconds after it ends, which the wait sees as a
// move when it lands inside the wait. A key the gateway did not block is read
// all the same, as releases before the block read every key, and a settled
// count comes with a *NotBlocked beside it.
func (c Counter) blockAndSettle(ctx context.Context, keyID string, read func(context.Context) (Count, error)) (Count, error) {
	blocked := c.Client.Block(ctx, c.AdminKey, keyID)
	wait := settling{poll: c.Poll, stable: c.Stable, bound: c.Settle}
	count, err := wait.settle(ctx, read, func(Count) bool { return false })
	if err != nil || blocked == nil {
		return count, err
	}
	return count, &NotBlocked{Err: blocked}
}

// NotBlocked is a key the gateway did not block before close read its count,
// so the key could still spend while close stated the figure.
type NotBlocked struct {
	Err error
}

func (n *NotBlocked) Error() string {
	return fmt.Sprintf("gateway: the key was not blocked: %v", n.Err)
}

func (n *NotBlocked) Unwrap() error { return n.Err }

// Unoffered reports a block the gateway does not offer the admin key: a route
// outside its allowed_routes, or one the gateway does not serve.
func (n *NotBlocked) Unoffered() bool {
	return errors.Is(n.Err, ErrRouteRefused) || errors.Is(n.Err, ErrNotFound)
}

// SpendAttestation tells the ledger what the gateway counted on a key minted
// for one run. The key's id is in the URL.
type SpendAttestation struct {
	Repository string `json:"repository"`
	RunID      string `json:"run_id"`
	RunAttempt string `json:"run_attempt"`
	Currency   string `json:"currency"`
	Spend      string `json:"spend"`
}

// SpendFor states a count for the run. The ledger keeps 12 fractional digits,
// so a figure with more is rounded up, and the ledger's figure is never below
// the gateway's.
func SpendFor(count Count, run Binding) SpendAttestation {
	return SpendAttestation{
		Repository: run.Repository, RunID: run.Run, RunAttempt: run.Attempt,
		Currency: "USD", Spend: roundUp(count.Spend, ledgerScale).String(),
	}
}

// roundUp rounds a figure of zero or more up to scale fractional digits.
func roundUp(figure decimal.Decimal, scale int) decimal.Decimal {
	if figure.Scale() <= scale {
		return figure
	}
	whole, fraction, _ := strings.Cut(figure.String(), ".")
	kept := decimal.MustParse(whole + "." + fraction[:scale])
	return kept.Add(decimal.MustParse("1").DivPow10(scale))
}

// SpendURL is where the ledger behind an ingest URL takes a key's spend.
func SpendURL(ingest, keyID string) (string, error) {
	credentials, err := CredentialsURL(ingest)
	if err != nil {
		return "", err
	}
	if !keyIDPattern.MatchString(keyID) {
		return "", errors.New("gateway: a key's id is 64 hexadecimal characters")
	}
	return credentials + "/" + keyID + "/spend", nil
}

// AttestSpend sends a key's spend to the ledger under the job's OIDC token.
func AttestSpend(ctx context.Context, client *http.Client, spendURL, token string, attestation SpendAttestation) error {
	return post(ctx, client, spendURL, token, attestation, "the ledger's spend attestation")
}
