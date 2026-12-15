// Package estimatetest builds a price bundle for tests from price list files
// in the shape of AWS's, for eu-central-1 and its Istanbul Local Zone. Every
// price in them is invented.
package estimatetest

import (
	"context"
	"embed"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/aws"
	"github.com/Costroid/costroid/internal/prices/aws/awstest"
)

//go:embed prices/*.csv
var files embed.FS

// Regions are the regions the bundle prices.
var Regions = []string{"eu-central-1", "eu-central-1-ist-1"}

// At is a moment the bundle's prices hold at, in December 2026.
var At = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

// Bundle builds the bundle into a directory of the test's own, unsigned, and
// answers the directory, which prices.Open reads.
func Bundle(t testing.TB) string {
	t.Helper()
	lists := map[[2]string][]byte{}
	for _, region := range Regions {
		data, err := files.ReadFile("prices/" + region + ".csv")
		if err != nil {
			t.Fatal(err)
		}
		lists[[2]string{"AmazonEC2", region}] = data
	}
	out := t.TempDir()
	builder, err := prices.NewBuilder(out)
	if err != nil {
		t.Fatal(err)
	}
	defer builder.Abort()
	opts := aws.Options{
		PriceList: awstest.Base, Services: []string{"AmazonEC2"}, Regions: Regions, Classes: []string{prices.ClassOnDemand},
		Client: awstest.Client(awstest.NewPriceList(lists)), Now: func() time.Time { return At },
		Sleep:   func(context.Context, time.Duration) error { return nil },
		Backoff: []time.Duration{0, 0, 0},
	}
	result, err := aws.Build(context.Background(), opts, builder)
	if err != nil {
		t.Fatal(err)
	}
	_, err = builder.Finish(prices.Manifest{
		Generator: prices.Generator{Name: "costroid", Version: "test", Commit: "0000000"},
		BuiltAt:   "2026-12-15T12:00:00Z",
		Request:   prices.Request{Provider: aws.Provider, Services: opts.Services, Regions: opts.Regions, Classes: opts.Classes},
		Sources:   result.Sources,
		Absent:    result.Absent,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
