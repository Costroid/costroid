// Package aws builds price shards from the AWS Price List Bulk API: public
// files that need no account and no key. It reads only the services and
// regions asked for, one CSV file at a time, as a stream.
package aws

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Costroid/costroid/internal/prices"
)

const (
	// PriceList is where AWS publishes its price list files.
	PriceList = "https://pricing.us-east-1.amazonaws.com"
	// Provider is the provider's name in a shard's path.
	Provider = "aws"
	// providerName is ServiceProviderName as AWS writes it in its own FOCUS
	// export.
	providerName = "AWS"
	offerIndex   = "/offers/v1.0/aws/index.json"
	parallel     = 4
)

// Services are the services a build reads when none is named: the first
// families the estimator prices.
var Services = []string{
	"AWSDataTransfer", "AWSELB", "AWSLambda", "AmazonCloudWatch", "AmazonEC2",
	"AmazonEKS", "AmazonRDS", "AmazonS3", "AmazonVPC",
}

// Options say what to build.
type Options struct {
	// PriceList is the base URL of the price list files, PriceList unless a
	// mirror is named.
	PriceList string
	Services  []string
	Regions   []string
	Classes   []string
	Client    *http.Client
	// Now and Sleep are the clock; tests set them.
	Now   func() time.Time
	Sleep func(context.Context, time.Duration) error
	// Backoff overrides the waits between attempts to resume a file.
	Backoff []time.Duration
	// Reading, when set, is told of each file as its read starts.
	Reading func(service, region string, bytes int64)
}

// Result is what the build read, for the manifest.
type Result struct {
	Sources []prices.Source
	Absent  []prices.Absent
}

type build struct {
	base    string
	client  *http.Client
	now     func() time.Time
	sleep   func(context.Context, time.Duration) error
	backoff []time.Duration
	classes []string
	reading func(string, string, int64)
	into    *prices.Builder
}

// file is one price list file to read: one service in one region.
type file struct {
	service, region, url string
}

// Build reads every file the options name into shards of into. On an error
// the caller aborts into, and nothing the build wrote remains.
func Build(ctx context.Context, opts Options, into *prices.Builder) (Result, error) {
	b := &build{
		base: strings.TrimSuffix(opts.PriceList, "/"), client: opts.Client, now: opts.Now, sleep: opts.Sleep,
		backoff: opts.Backoff, classes: opts.Classes, reading: opts.Reading, into: into,
	}
	if b.base == "" {
		b.base = PriceList
	}
	if b.client == nil {
		b.client = http.DefaultClient
	}
	if b.now == nil {
		b.now = time.Now
	}
	if b.sleep == nil {
		b.sleep = sleep
	}
	if b.backoff == nil {
		b.backoff = Backoff
	}
	if b.reading == nil {
		b.reading = func(string, string, int64) {}
	}
	files, absent, err := b.plan(ctx, opts.Services, opts.Regions)
	if err != nil {
		return Result{}, err
	}
	sources, err := b.readAll(ctx, files)
	if err != nil {
		return Result{}, err
	}
	return Result{Sources: sources, Absent: absent}, nil
}

// plan finds the file of each service and region asked for, through the offer
// index and each service's region index.
func (b *build) plan(ctx context.Context, services, regions []string) ([]file, []prices.Absent, error) {
	var offers struct {
		Offers map[string]struct {
			RegionIndex string `json:"currentRegionIndexUrl"`
		} `json:"offers"`
	}
	if err := b.getJSON(ctx, b.base+offerIndex, &offers); err != nil {
		return nil, nil, err
	}
	var files []file
	var absent []prices.Absent
	known := map[string]bool{}
	for _, service := range slices.Sorted(slices.Values(services)) {
		offer, ok := offers.Offers[service]
		if !ok || offer.RegionIndex == "" {
			return nil, nil, fmt.Errorf("AWS publishes no price list for a service named %s: the offer index %s does not list it", service, b.base+offerIndex)
		}
		var index struct {
			Regions map[string]struct {
				Version string `json:"currentVersionUrl"`
			} `json:"regions"`
		}
		indexURL := b.base + offer.RegionIndex
		if err := b.getJSON(ctx, indexURL, &index); err != nil {
			return nil, nil, err
		}
		for _, region := range slices.Sorted(slices.Values(regions)) {
			entry, ok := index.Regions[region]
			if !ok {
				absent = append(absent, prices.Absent{Service: service, Region: region, RegionIndex: indexURL})
				continue
			}
			csvPath, ok := strings.CutSuffix(entry.Version, "/index.json")
			if !ok {
				return nil, nil, fmt.Errorf("%s names %q for %s, not a price list's index.json", indexURL, entry.Version, region)
			}
			known[region] = true
			files = append(files, file{service: service, region: region, url: b.base + csvPath + "/index.csv"})
		}
	}
	for _, region := range regions {
		if !known[region] {
			return nil, nil, fmt.Errorf("no service asked for has a price list for a region named %s", region)
		}
	}
	return files, absent, nil
}

func (b *build) getJSON(ctx context.Context, url string, into any) error {
	response, err := b.get(ctx, url)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s answered %s", url, response.Status)
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 64<<20)).Decode(into); err != nil {
		return fmt.Errorf("read %s: %w", url, err)
	}
	return nil
}

// readAll reads the files a few at a time. Each writes only its own shards,
// so the order they end in never reaches a byte of the bundle.
func (b *build) readAll(outer context.Context, files []file) ([]prices.Source, error) {
	ctx, cancel := context.WithCancel(outer)
	defer cancel()
	sources := make([]prices.Source, len(files))
	errs := make([]error, len(files))
	next := make(chan int)
	var workers sync.WaitGroup
	for range min(parallel, len(files)) {
		workers.Go(func() {
			for i := range next {
				sources[i], errs[i] = b.read(ctx, files[i])
				if errs[i] != nil {
					cancel()
				}
			}
		})
	}
	for i := range files {
		select {
		case next <- i:
		case <-ctx.Done():
		}
	}
	close(next)
	workers.Wait()
	// The first error that is not another file stopping for it is the cause.
	for _, err := range errs {
		if err != nil && !errors.Is(err, context.Canceled) {
			return nil, err
		}
	}
	if err := outer.Err(); err != nil {
		return nil, err
	}
	return sources, nil
}

// counting hashes and counts the bytes that pass through it.
type counting struct {
	r      io.Reader
	digest hash.Hash
	bytes  int64
}

func (c *counting) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.digest.Write(p[:n])
	c.bytes += int64(n)
	return n, err
}

// read streams one file into its shards: one row at a time, in the file's
// own order, never holding the file.
func (b *build) read(ctx context.Context, f file) (prices.Source, error) {
	body, info, err := b.open(ctx, f.url)
	if err != nil {
		return prices.Source{}, err
	}
	defer body.Close()
	b.reading(f.service, f.region, info.size)
	stream := &counting{r: body, digest: sha256.New()}
	records := csv.NewReader(stream)
	records.FieldsPerRecord = -1
	records.ReuseRecord = true
	meta, err := readMeta(records, f)
	if err != nil {
		return prices.Source{}, err
	}
	header, err := records.Read()
	if err != nil {
		return prices.Source{}, fmt.Errorf("%s: read the header: %w", f.url, err)
	}
	columns, err := newColumns(header)
	if err != nil {
		return prices.Source{}, fmt.Errorf("%s: %w", f.url, err)
	}
	records.FieldsPerRecord = len(header)
	shards := newShards(b.into, f, b.classes)
	defer shards.discard()
	seen := stated{}
	var duplicates int64
	for {
		record, err := records.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return prices.Source{}, fmt.Errorf("%s: %w", f.url, err)
		}
		line, _ := records.FieldPos(0)
		again, err := seen.add(columns.get(record, "RateCode"), record, line)
		if err != nil {
			return prices.Source{}, fmt.Errorf("%s: %w", f.url, err)
		}
		if again {
			duplicates++
			continue
		}
		row, class, err := columns.row(record, f, meta)
		if err != nil {
			return prices.Source{}, fmt.Errorf("%s: %w", f.url, err)
		}
		if err := shards.write(class, row); err != nil {
			return prices.Source{}, fmt.Errorf("%s: %w", f.url, err)
		}
	}
	if info.size >= 0 && stream.bytes != info.size {
		return prices.Source{}, fmt.Errorf("%s: read %d bytes of the %d it stated", f.url, stream.bytes, info.size)
	}
	if err := shards.close(); err != nil {
		return prices.Source{}, err
	}
	return prices.Source{
		URL: f.url, Service: f.service, Region: f.region, Version: meta.version, PublicationDate: meta.published,
		ETag: info.etag, LastModified: info.lastModified, Bytes: stream.bytes,
		SHA256: hex.EncodeToString(stream.digest.Sum(nil)), RetrievedAt: info.at.Format(prices.TimeLayout),
		Disclaimer: meta.disclaimer, DuplicateRows: duplicates,
	}, nil
}

// stated remembers each price a file states, by the first half of its rate
// code's SHA-256, with the first half of its record's SHA-256 and its line: 36
// bytes a price, so EC2's 364,083 prices in Frankfurt need about 13 MB before
// the map's own room.
type stated map[[16]byte]statedPrice

type statedPrice struct {
	sum  [16]byte
	line int32
}

// add records a price. It answers true for a record that repeats an earlier
// one byte for byte, which the build keeps once, and refuses a rate code the
// file states twice with different values, naming both lines.
func (s stated) add(id string, record []string, line int) (bool, error) {
	key := half(sha256.Sum256([]byte(id)))
	digest := sha256.New()
	for _, field := range record {
		digest.Write([]byte(field))
		digest.Write([]byte{0})
	}
	sum := half([sha256.Size]byte(digest.Sum(nil)))
	if earlier, ok := s[key]; ok {
		if earlier.sum == sum {
			return true, nil
		}
		return false, fmt.Errorf("price %s is stated twice, on lines %d and %d, with different values", id, earlier.line, line)
	}
	s[key] = statedPrice{sum, int32(line)}
	return false, nil
}

func half(sum [sha256.Size]byte) [16]byte { return [16]byte(sum[:16]) }

// meta is what the five lines above a file's header state.
type meta struct {
	version, published, disclaimer string
}

func readMeta(records *csv.Reader, f file) (meta, error) {
	want := []string{"FormatVersion", "Disclaimer", "Publication Date", "Version", "OfferCode"}
	values := make([]string, len(want))
	for i, name := range want {
		record, err := records.Read()
		if err != nil {
			return meta{}, fmt.Errorf("%s: read line %d: %w", f.url, i+1, err)
		}
		if len(record) != 2 || record[0] != name {
			return meta{}, fmt.Errorf("%s: line %d is not %q and its value, as a price list file of format v1.0 opens", f.url, i+1, name)
		}
		values[i] = record[1]
	}
	if values[0] != "v1.0" {
		return meta{}, fmt.Errorf("%s: a price list file of format %q, and this build reads v1.0", f.url, values[0])
	}
	if values[4] != f.service {
		return meta{}, fmt.Errorf("%s: the file is the price list of %s, not of %s", f.url, values[4], f.service)
	}
	published, err := time.Parse(time.RFC3339, values[2])
	if err != nil {
		return meta{}, fmt.Errorf("%s: Publication Date %q is not an RFC 3339 time", f.url, values[2])
	}
	if values[3] == "" {
		return meta{}, fmt.Errorf("%s: the file states no Version", f.url)
	}
	return meta{version: values[3], published: published.UTC().Format(prices.TimeLayout), disclaimer: values[1]}, nil
}

// shards holds the open shard of each class one file writes.
type shards struct {
	into    *prices.Builder
	f       file
	classes []string
	open    map[string]*prices.ShardFile
}

func newShards(into *prices.Builder, f file, classes []string) *shards {
	return &shards{into: into, f: f, classes: classes, open: map[string]*prices.ShardFile{}}
}

func (s *shards) write(class string, row prices.Row) error {
	if !slices.Contains(s.classes, class) {
		return nil
	}
	shard, ok := s.open[class]
	if !ok {
		var err error
		shard, err = s.into.Create(prices.Shard{Provider: Provider, Service: s.f.service, Region: s.f.region, Class: class, Source: s.f.url})
		if err != nil {
			return err
		}
		s.open[class] = shard
	}
	return shard.Write(row)
}

func (s *shards) close() error {
	for _, class := range slices.Sorted(maps.Keys(s.open)) {
		shard := s.open[class]
		delete(s.open, class)
		if err := shard.Close(); err != nil {
			return err
		}
	}
	return nil
}

// discard closes what close did not; the builder's abort removes the files.
func (s *shards) discard() {
	for _, shard := range s.open {
		shard.Discard()
	}
}
