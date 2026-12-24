package reconcile

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/Costroid/costroid/internal/adminapi"
)

const maxPages = 10000

// Doer is the HTTP client a fetcher sends through.
type Doer = adminapi.Doer

// NewClient returns the client a fetcher uses in production. It follows no
// redirect.
func NewClient() *http.Client { return adminapi.NewClient() }

// page is the envelope both providers share. Only Anthropic stamps
// data_refreshed_at, and a stamp of null means no data exists yet.
type page[T any] struct {
	Data            []T        `json:"data"`
	HasMore         bool       `json:"has_more"`
	NextPage        *string    `json:"next_page"`
	DataRefreshedAt *time.Time `json:"data_refreshed_at"`
}

// pages walks a report to its last page.
func pages[T any](ctx context.Context, from adminapi.Endpoint, query url.Values, each func(page[T]) error) error {
	for range maxPages {
		body, err := from.Get(ctx, query)
		if err != nil {
			return err
		}
		var current page[T]
		if err := json.NewDecoder(bytes.NewReader(body)).Decode(&current); err != nil {
			return fmt.Errorf("%s: decode: %w", from.Path(), err)
		}
		if err := each(current); err != nil {
			return fmt.Errorf("%s: %w", from.Path(), err)
		}
		if !current.HasMore {
			return nil
		}
		if current.NextPage == nil || *current.NextPage == "" {
			return fmt.Errorf("%s: has_more with no next_page", from.Path())
		}
		query.Set("page", *current.NextPage)
	}
	return fmt.Errorf("%s: more than %d pages", from.Path(), maxPages)
}
