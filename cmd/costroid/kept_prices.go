package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/infra/estimate"
	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/aws"
	"github.com/Costroid/costroid/internal/prices/google"
)

// priceListVariable names a mirror of the price lists that infra estimate
// reads when it builds the prices itself, as --price-list does for a build.
// The action reads the same variable.
const priceListVariable = "COSTROID_PRICE_LIST"

// keptPrices is where infra estimate keeps the prices it builds for a plan
// when --prices names none: a directory of the user's cache for each day in
// UTC, under a key that names this release and what the plan needs. Two plans
// that need the same prices read the same bundle.
type keptPrices struct {
	root, key, day string
}

func keptPricesOf(needs []estimate.Need, now time.Time) (keptPrices, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return keptPrices{}, err
	}
	return keptPrices{
		root: filepath.Join(cache, "costroid", "prices"),
		key:  needsKey(needs, os.Getenv(google.KeyVariable) != ""),
		day:  now.UTC().Format(time.DateOnly),
	}, nil
}

func (k keptPrices) dir(day string) string { return filepath.Join(k.root, k.key+"-"+day) }

// bundleOf is the bundle kept on the day, if one is. A build puts it there whole,
// and each of its files is checked against its manifest when it is read.
func (k keptPrices) bundleOf(day string) (*prices.Bundle, bool) {
	bundle, err := prices.Open(k.dir(day), nil)
	return bundle, err == nil
}

// stagingPrefix starts the name of a directory a build still writes.
const stagingPrefix = "building-"

// keptDay finds the days in the names of the directories this file makes, and
// matches no other name.
var keptDay = regexp.MustCompile(`^(costroid-prices-v[0-9]+-.+)-([0-9]{4}-[0-9]{2}-[0-9]{2})$`)

// earlier lists the days before today, back to keptFor, that the key's prices
// were kept on, the newest first.
func (k keptPrices) earlier(now time.Time) []string {
	oldest := now.UTC().Add(-keptFor).Format(time.DateOnly)
	entries, _ := os.ReadDir(k.root)
	var days []string
	for _, entry := range entries {
		if found := keptDay.FindStringSubmatch(entry.Name()); found != nil && found[1] == k.key && found[2] < k.day && found[2] >= oldest {
			days = append(days, found[2])
		}
	}
	slices.Sort(days)
	slices.Reverse(days)
	return days
}

// keptFor is how long a bundle stays to stand in for a price list that does
// not answer.
const keptFor = 7 * 24 * time.Hour

// removeOld removes the bundles kept longer ago, of any plan and release, and what
// a build that was killed left.
func (k keptPrices) removeOld(now time.Time) {
	entries, _ := os.ReadDir(k.root)
	before := now.UTC().Add(-keptFor)
	for _, entry := range entries {
		found := keptDay.FindStringSubmatch(entry.Name())
		old := found != nil && found[2] < before.Format(time.DateOnly)
		if strings.HasPrefix(entry.Name(), stagingPrefix) {
			info, err := entry.Info()
			old = err == nil && info.ModTime().Before(before)
		}
		if old && entry.IsDir() {
			os.RemoveAll(filepath.Join(k.root, entry.Name()))
		}
	}
}

// priceSource finds the prices of the needs, where nobody named a bundle.
type priceSource func(ctx context.Context, needs []estimate.Need, now func() time.Time, stderr io.Writer) (*prices.Bundle, error)

// errNotKept says that no estimate kept the prices of the needs in time.
var errNotKept = errors.New("no prices are kept for it")

// pricesKept is the priceSource that opens no connection: the prices that
// infra estimate kept today for the same needs, or else on the newest day that
// is not older than keptFor. The estimate may have had a Google key that this
// environment lacks, or lacked one that it has.
func pricesKept(_ context.Context, needs []estimate.Need, now func() time.Time, _ io.Writer) (*prices.Bundle, error) {
	started := now()
	kept, err := keptPricesOf(needs, started)
	if err != nil {
		return nil, err
	}
	keys := []string{kept.key, needsKey(needs, true), needsKey(needs, false)}
	for _, key := range keys {
		kept.key = key
		if bundle, ok := kept.bundleOf(kept.day); ok {
			return bundle, nil
		}
	}
	for _, key := range keys {
		kept.key = key
		for _, day := range kept.earlier(started) {
			if bundle, ok := kept.bundleOf(day); ok {
				return bundle, nil
			}
		}
	}
	return nil, errNotKept
}

// pricesForPlan answers the prices a plan needs when --prices names none:
// those kept today, or else a new build, which it keeps. When the price list
// does not answer, those kept on an earlier day stand in. It says on stderr
// where the prices are.
func pricesForPlan(ctx context.Context, needs []estimate.Need, now func() time.Time, stderr io.Writer) (*prices.Bundle, error) {
	started := now()
	kept, err := keptPricesOf(needs, started)
	if err != nil {
		return nil, fmt.Errorf("the prices the plan needs have no place to be kept: %w. Build them with costroid prices build --for-plan, and name them with --prices", err)
	}
	dir := kept.dir(kept.day)
	if bundle, ok := kept.bundleOf(kept.day); ok {
		cli.Say(stderr, "costroid: reading the prices built for this plan today, kept in %s\n", dir)
		return bundle, nil
	}
	mirrors, err := mirrorsOf(os.Getenv(priceListVariable), aws.Provider)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", priceListVariable, err)
	}
	cli.Say(stderr, "costroid: no --prices is given, so the prices the plan needs are built now from the providers' price lists\n")
	bundle, err := kept.buildToday(ctx, needs, mirrors, now, stderr)
	if err == nil {
		kept.removeOld(started)
		cli.Say(stderr, "costroid: built in %s and kept for the day in %s\n", now().Sub(started).Round(100*time.Millisecond), dir)
		return bundle, nil
	}
	if ctx.Err() == nil {
		for _, day := range kept.earlier(started) {
			if bundle, ok := kept.bundleOf(day); ok {
				fmt.Fprintf(stderr, "costroid: warning: the prices could not be built: %v. The estimate reads those built on %s, kept in %s\n", err, day, kept.dir(day))
				return bundle, nil
			}
		}
	}
	return nil, fmt.Errorf("the prices the plan needs could not be built: %w", err)
}

// buildToday writes the bundle beside its place and moves it there whole, so a
// build that is stopped leaves nothing an estimate reads. Another command may
// have kept the same prices in the meantime; those are then as good.
func (k keptPrices) buildToday(ctx context.Context, needs []estimate.Need, mirrors map[string]string, now func() time.Time, stderr io.Writer) (*prices.Bundle, error) {
	if err := os.MkdirAll(k.root, 0o700); err != nil {
		return nil, err
	}
	staging, err := os.MkdirTemp(k.root, stagingPrefix)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(staging)
	if _, err := (&priceBuild{providers: buildsOf(needs), out: staging, mirrors: mirrors}).writeShards(ctx, now, stderr); err != nil {
		return nil, err
	}
	dir := k.dir(k.day)
	if _, whole := k.bundleOf(k.day); !whole {
		if err := os.RemoveAll(dir); err != nil {
			return nil, err
		}
		if err := os.Rename(staging, dir); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	return prices.Open(dir, nil)
}

// keptToday is the bundle kept today for the plan's needs, or an empty one.
func keptToday(needs []estimate.Need, now time.Time, stderr io.Writer) *prices.Bundle {
	if len(needs) > 0 {
		if kept, err := keptPricesOf(needs, now); err == nil {
			if bundle, ok := kept.bundleOf(kept.day); ok {
				cli.Say(stderr, "costroid: reading the prices built for this plan today, kept in %s\n", kept.dir(kept.day))
				return bundle
			}
		}
	}
	return prices.Empty()
}
