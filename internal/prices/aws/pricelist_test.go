package aws

import (
	"github.com/Costroid/costroid/internal/prices"

	"context"
	"net/http"
	"time"
)

func testOptions(client *http.Client, base string, regions ...string) Options {
	return Options{
		PriceList: base, Services: []string{"AmazonEC2"}, Regions: regions, Classes: prices.Classes,
		Client: client, Now: func() time.Time { return time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC) },
		Sleep:   func(context.Context, time.Duration) error { return nil },
		Backoff: []time.Duration{0, 0, 0},
	}
}
