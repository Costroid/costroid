package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
)

const (
	maxAnswerBytes = 1 << 20
	dailyWindow    = "1d"
	storeConnected = "connected"
)

// ErrNotFound is a gateway's answer that the key, team or user is absent.
var ErrNotFound = errors.New("gateway: not found")

// ErrRouteRefused is LiteLLM's 403 for a route outside the admin key's
// allowed_routes, which says "not allowed to call this route" in its answer:
// RouteChecks in litellm/proxy/auth/route_checks.py at v1.108.1.
var ErrRouteRefused = errors.New("gateway: the admin key may not call the route")

// routeRefusal is the words of LiteLLM's answer for a route outside the admin
// key's allowed_routes.
var routeRefusal = []byte("not allowed to call this route")

// Client speaks LiteLLM's proxy API. It never logs a key: errors name the
// route and the status, and quote no request.
type Client struct {
	URL  string
	HTTP *http.Client
}

// NewClient trims the URL and sets a timeout per call. A redirect comes back
// as the answer: Go sends the body of a 307 or 308 on to its target, and the
// body of a key's registration holds the key.
func NewClient(base string) *Client {
	return &Client{URL: strings.TrimRight(base, "/"), HTTP: &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// loopbackHosts may serve the gateway over plain http: a key sent to them
// never leaves the machine.
var loopbackHosts = []string{"localhost", "127.0.0.1"}

// CheckURL refuses a gateway URL a key would cross the network in the clear
// to. Every call sends the admin key or the run's key in its Authorization
// header, so the URL must be https, except on localhost and 127.0.0.1.
func CheckURL(base string) error {
	address, err := url.Parse(base)
	if err != nil || address.Host == "" {
		return errors.New("gateway: the gateway's URL is not an absolute URL")
	}
	switch {
	case address.Scheme == "https":
		return nil
	case address.Scheme == "http" && slices.Contains(loopbackHosts, address.Hostname()):
		return nil
	}
	return fmt.Errorf("gateway: the gateway's URL %s is not https, and every call sends a key in its Authorization header: use https, or http only on localhost or 127.0.0.1", address.Redacted())
}

// KeySpec is one run's key as the gateway registers it.
type KeySpec struct {
	Key         string
	Alias       string
	MaxBudget   decimal.Decimal
	Lifetime    time.Duration
	MaxParallel int
	Metadata    map[string]string
	Team        string
	User        string
}

// KeyInfo is what the gateway says about a key.
type KeyInfo struct {
	MaxBudget *json.Number `json:"max_budget"`
	Spend     json.Number  `json:"spend"`
	// Expires is read as it came, so a form other than RFC 3339 is named
	// rather than failing the whole answer.
	Expires     json.RawMessage `json:"expires"`
	MaxParallel *int            `json:"max_parallel_requests"`
	Metadata    map[string]any  `json:"metadata"`
	Team        *string         `json:"team_id"`
	User        *string         `json:"user_id"`
	Status      string          `json:"status"`
}

// Readiness is the gateway's public health answer.
type Readiness struct {
	HTTPStatus int
	Store      string
}

// Generate registers a key the caller drew.
func (c *Client) Generate(ctx context.Context, adminKey string, spec KeySpec) error {
	body := map[string]any{
		"key":                   spec.Key,
		"key_alias":             spec.Alias,
		"max_budget":            json.Number(spec.MaxBudget.String()),
		"duration":              fmt.Sprintf("%ds", int64(spec.Lifetime/time.Second)),
		"max_parallel_requests": spec.MaxParallel,
		"metadata":              spec.Metadata,
	}
	if spec.Team != "" {
		body["team_id"] = spec.Team
	}
	if spec.User != "" {
		body["user_id"] = spec.User
	}
	return c.call(ctx, http.MethodPost, "/key/generate", adminKey, body, nil)
}

// Info reads a key. Bearer is the key itself, or the admin key with id naming
// the key by its id.
func (c *Client) Info(ctx context.Context, bearer, id string) (KeyInfo, error) {
	route := "/key/info"
	if id != "" {
		route += "?key=" + url.QueryEscape(id)
	}
	var answer struct {
		Info KeyInfo `json:"info"`
	}
	err := c.call(ctx, http.MethodGet, route, bearer, nil, &answer)
	return answer.Info, err
}

// Delete deletes the keys with the alias. A key already gone is not an error.
func (c *Client) Delete(ctx context.Context, adminKey, alias string) (bool, error) {
	var answer struct {
		Deleted []string `json:"deleted_keys"`
	}
	err := c.call(ctx, http.MethodPost, "/key/delete", adminKey, map[string]any{"key_aliases": []string{alias}}, &answer)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return len(answer.Deleted) > 0, err
}

// Block stops the key with the id from authenticating any request, as the
// gateway's admin, and keeps it and its spend. LiteLLM v1.108.1 sets the
// key's blocked field, which its authentication refuses before any other
// check, and evicts the key from its cache: /key/block in
// litellm/proxy/management_endpoints/key_management_endpoints.py, and the
// check in litellm/proxy/auth/user_api_key_auth.py. Neither checks for an
// Enterprise licence. A request already past authentication still ends, and
// its spend is written in the next batch.
func (c *Client) Block(ctx context.Context, adminKey, keyID string) error {
	return c.call(ctx, http.MethodPost, "/key/block", adminKey, map[string]string{"key": keyID}, nil)
}

// ExpiresAt reads the key's expiry. A key with none reads false. An expiry
// that is not an RFC 3339 time with a zone offset is an error naming the field.
func (k KeyInfo) ExpiresAt() (time.Time, bool, error) {
	if len(k.Expires) == 0 || string(k.Expires) == "null" {
		return time.Time{}, false, nil
	}
	var text string
	if err := json.Unmarshal(k.Expires, &text); err != nil {
		return time.Time{}, false, fmt.Errorf("the key's expires field is not a string: it reads %.40q", k.Expires)
	}
	at, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("the key's expires field reads %q, which is not an RFC 3339 time with a zone offset", text)
	}
	return at, true, nil
}

// Readiness asks the gateway's public health route, which needs no key.
func (c *Client) Readiness(ctx context.Context) (Readiness, error) {
	if err := CheckURL(c.URL); err != nil {
		return Readiness{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/health/readiness", nil)
	if err != nil {
		return Readiness{}, fmt.Errorf("gateway: %w", err)
	}
	response, err := c.HTTP.Do(request)
	if err != nil {
		return Readiness{}, fmt.Errorf("gateway: GET /health/readiness: %w", err)
	}
	defer response.Body.Close()
	var answer struct {
		DB string `json:"db"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxAnswerBytes)).Decode(&answer); err != nil {
		return Readiness{HTTPStatus: response.StatusCode}, nil
	}
	return Readiness{HTTPStatus: response.StatusCode, Store: answer.DB}, nil
}

// EnsureDailyBudget creates a team or a user with a daily budget, or sets the
// budget of one that exists. Kind is team or user.
func (c *Client) EnsureDailyBudget(ctx context.Context, adminKey, kind, id string, budget decimal.Decimal) error {
	field := kind + "_id"
	err := c.call(ctx, http.MethodGet, "/"+kind+"/info?"+field+"="+url.QueryEscape(id), adminKey, nil, nil)
	route := "/" + kind + "/update"
	switch {
	case errors.Is(err, ErrNotFound):
		route = "/" + kind + "/new"
	case err != nil:
		return err
	}
	body := map[string]any{field: id, "max_budget": json.Number(budget.String()), "budget_duration": dailyWindow}
	return c.call(ctx, http.MethodPost, route, adminKey, body, nil)
}

func (c *Client) call(ctx context.Context, method, route, bearer string, body, answer any) error {
	if err := CheckURL(c.URL); err != nil {
		return err
	}
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("gateway: encode %s: %w", route, err)
		}
		payload = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.URL+route, payload)
	if err != nil {
		return fmt.Errorf("gateway: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+bearer)
	request.Header.Set("Content-Type", "application/json")
	response, err := c.HTTP.Do(request)
	if err != nil {
		return fmt.Errorf("gateway: %s %s: %w", method, routeName(route), err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxAnswerBytes))
	if err != nil {
		return fmt.Errorf("gateway: read %s: %w", routeName(route), err)
	}
	if response.StatusCode == http.StatusNotFound || notFound(data) {
		return fmt.Errorf("%w: %s %s", ErrNotFound, method, routeName(route))
	}
	if response.StatusCode == http.StatusForbidden && bytes.Contains(data, routeRefusal) {
		return fmt.Errorf("%w: %s %s answered %d", ErrRouteRefused, method, routeName(route), response.StatusCode)
	}
	if response.StatusCode/100 != 2 {
		return fmt.Errorf("gateway: %s %s answered %d", method, routeName(route), response.StatusCode)
	}
	if answer == nil {
		return nil
	}
	if err := json.Unmarshal(data, answer); err != nil {
		return fmt.Errorf("gateway: parse %s: %w", routeName(route), err)
	}
	return nil
}

// notFound reads LiteLLM's error body, which can carry 404 in its code under
// another HTTP status.
func notFound(data []byte) bool {
	var answer struct {
		Error *struct {
			Code json.RawMessage `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &answer) != nil || answer.Error == nil {
		return false
	}
	return strings.Trim(string(answer.Error.Code), `"`) == "404"
}

// routeName drops the query, which can hold a key id.
func routeName(route string) string {
	name, _, _ := strings.Cut(route, "?")
	return name
}
