// Package adminapi asks Anthropic and OpenAI for what an organization used
// and spent, under an administrator's key.
//
// The key goes in one header to the provider's own host and nowhere else. No
// redirect is followed, and no text of a refused answer is kept: an error can
// quote what was sent.
package adminapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// MaxAnswer is the most bytes read of one answer.
const MaxAnswer = 64 << 20

const (
	userAgent      = "costroid"
	requestTimeout = 60 * time.Second
)

// Doer is the HTTP client a request is sent through.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// NewClient returns the client used in production. It follows no redirect:
// Go's client keeps x-api-key across hosts, and an admin key goes to the
// provider's own host or nowhere.
func NewClient() *http.Client {
	return &http.Client{
		Timeout: requestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// Anthropic's Usage and Cost Analytics API. The older cost report groups by
// workspace and description only, so it cannot answer per API key.
// https://platform.claude.com/docs/en/manage-claude/usage-cost-analytics-api
// retrieved 2026-11-01.
const (
	AnthropicUsage      = "https://api.anthropic.com/v1/organizations/analytics/usage"
	AnthropicCost       = "https://api.anthropic.com/v1/organizations/analytics/cost"
	AnthropicWorkspaces = "https://api.anthropic.com/v1/organizations/workspaces"

	anthropicVersion = "2023-06-01"
	anthropicBeta    = "analytics-usage-cost-2026-08-24"
)

// OpenAI's organization endpoints.
// https://developers.openai.com/api/reference/resources/admin/subresources/organization/subresources/usage
// retrieved 2026-11-01.
const (
	OpenAIUsage    = "https://api.openai.com/v1/organization/usage/completions"
	OpenAICosts    = "https://api.openai.com/v1/organization/costs"
	OpenAIProjects = "https://api.openai.com/v1/organization/projects"
)

// Authorizer sets a request's credentials.
type Authorizer func(http.Header)

// Anthropic authorizes with an Admin API key.
func Anthropic(key string) Authorizer {
	return func(header http.Header) {
		header.Set("anthropic-version", anthropicVersion)
		header.Set("anthropic-beta", anthropicBeta)
		header.Set("x-api-key", key)
	}
}

// OpenAI authorizes with an Admin API key: no read scope exists for these
// endpoints.
func OpenAI(key string) Authorizer {
	return func(header http.Header) {
		header.Set("Authorization", "Bearer "+key)
	}
}

// StatusError is an answer other than 200. Only its status is kept.
type StatusError struct {
	Path   string
	Status int
}

func (e *StatusError) Error() string { return fmt.Sprintf("%s: status %d", e.Path, e.Status) }

// Endpoint is one address of a provider, and the key it is asked under.
type Endpoint struct {
	Client    Doer
	URL       string
	Authorize Authorizer
}

// Path names the endpoint in an error.
func (e Endpoint) Path() string {
	parsed, err := url.Parse(e.URL)
	if err != nil {
		return e.URL
	}
	return parsed.Path
}

// Get answers the body of one GET.
func (e Endpoint) Get(ctx context.Context, query url.Values) (body []byte, err error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, e.URL+"?"+query.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("%s: build request: %w", e.Path(), err)
	}
	request.Header.Set("User-Agent", userAgent)
	e.Authorize(request.Header)
	response, err := e.Client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", e.Path(), err)
	}
	defer func() {
		err = errors.Join(err, response.Body.Close())
	}()
	if response.StatusCode != http.StatusOK {
		return nil, &StatusError{Path: e.Path(), Status: response.StatusCode}
	}
	if body, err = io.ReadAll(io.LimitReader(response.Body, MaxAnswer)); err != nil {
		return nil, fmt.Errorf("%s: read: %w", e.Path(), err)
	}
	return body, nil
}
