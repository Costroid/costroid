// Package aws builds price shards from the AWS Price List Bulk API: public
// files that need no account and no key. It reads only the services and
// regions asked for, one CSV file at a time, as a stream.
package aws

import (
	"cmp"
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
	"regexp"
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
	"AWSAmplify", "AWSAppRunner", "AWSAppSync", "AWSBackup", "AWSCertificateManager",
	"AWSCloudFormation", "AWSCloudMap", "AWSCloudTrail", "AWSCloudWAN", "AWSCodeArtifact",
	"AWSCodeCommit", "AWSCodePipeline", "AWSConfig", "AWSDataTransfer",
	"AWSDatabaseMigrationSvc", "AWSDirectConnect", "AWSDirectoryService", "AWSELB",
	"AWSEvents", "AWSFMS", "AWSGlobalAccelerator", "AWSGlue", "AWSLambda",
	"AWSNetworkFirewall", "AWSQueueService", "AWSSecretsManager", "AWSSecurityHub",
	"AWSShield", "AWSSystemsManager", "AWSTransfer", "AmazonApiGateway", "AmazonAthena",
	"AmazonBedrock", "AmazonBedrockFoundationModels", "AmazonCloudFront",
	"AmazonCloudWatch", "AmazonCognito", "AmazonDAX", "AmazonDetective", "AmazonDocDB",
	"AmazonDynamoDB", "AmazonEC2", "AmazonECR", "AmazonECRPublic", "AmazonECS",
	"AmazonEFS", "AmazonEKS", "AmazonES", "AmazonElastiCache", "AmazonFSx",
	"AmazonGrafana", "AmazonGuardDuty", "AmazonInspectorV2", "AmazonKinesis",
	"AmazonKinesisAnalytics", "AmazonKinesisFirehose", "AmazonMQ", "AmazonMSK", "AmazonMWAA", "AmazonMacie",
	"AmazonMemoryDB", "AmazonNeptune", "AmazonPrometheus", "AmazonRDS", "AmazonRedshift",
	"AmazonRoute53", "AmazonS3", "AmazonSES", "AmazonSNS", "AmazonSageMaker",
	"AmazonSecurityLake", "AmazonStates", "AmazonVPC", "AuroraDSQL", "CodeBuild", "ElasticMapReduce",
	"auditmanager", "awskms", "awswaf",
}

// Options say what to build.
type Options struct {
	// PriceList is the base URL of the price list files, PriceList unless a
	// mirror is named.
	PriceList string
	Services  []string
	Regions   []string
	Classes   []string
	// Only, when set, names the services and regions to read, each as
	// {service, region}: a build for a plan reads no other pair of Services
	// and Regions. A pair AWS publishes no file for is absent, and a region
	// whose every pair is absent is no mistake.
	Only map[[2]string]bool
	// LocalZonesOf names services and regions, each as {service, region},
	// whose Local Zones the build reads too: each location the service's
	// region index lists that is a Local Zone of the region, as
	// eu-central-1-ist-1 is one of eu-central-1.
	LocalZonesOf map[[2]string]bool
	Client       *http.Client
	// Now and Sleep are the clock; tests set them.
	Now   func() time.Time
	Sleep func(context.Context, time.Duration) error
	// Backoff overrides the waits between attempts to resume a file.
	Backoff []time.Duration
	// Reading, when set, is told of each file as its read starts, of one file
	// at a time though several are read at once.
	Reading func(service, region string, bytes int64)
}

// Result is what the build read, for the manifest.
type Result struct {
	Sources []prices.Source
	Absent  []prices.Absent
	// Classes are the classes built, sorted; Added, those of them the
	// build added to the classes asked for.
	Classes, Added []string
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

	// groups are the groups the price list files fill, by service and
	// region, which the savings plan files then add their rates to.
	groups map[[2]string]*prices.Group
}

// file is one price list file to read: one service in one region, or one
// savings plan offer in one region. url is where it is read from, canonical
// where AWS publishes it, which is what rows and the manifest name.
type file struct {
	service, region, url, canonical string
	plan                            bool
}

// Build reads every file the options name into shards of into. On an error
// the caller aborts into, and nothing the build wrote remains.
func Build(ctx context.Context, opts Options, into *prices.Builder) (Result, error) {
	b := &build{
		base: strings.TrimSuffix(opts.PriceList, "/"), client: opts.Client, now: opts.Now, sleep: opts.Sleep,
		backoff: opts.Backoff, classes: slices.Sorted(slices.Values(opts.Classes)), reading: opts.Reading, into: into,
		groups: map[[2]string]*prices.Group{},
	}
	// A savings plan rate takes the product attributes of the on-demand
	// price it discounts, which only a build of that class holds.
	var added []string
	if slices.Contains(b.classes, prices.ClassSavingsPlan) && !slices.Contains(b.classes, prices.ClassOnDemand) {
		added = []string{prices.ClassOnDemand}
		b.classes = slices.Sorted(slices.Values(append(b.classes, prices.ClassOnDemand)))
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
	var telling sync.Mutex
	tell := b.reading
	b.reading = func(service, region string, bytes int64) {
		telling.Lock()
		defer telling.Unlock()
		tell(service, region, bytes)
	}
	files, plans, absent, err := b.plan(ctx, opts.Services, opts.Regions, opts.Only, opts.LocalZonesOf)
	if err != nil {
		return Result{}, err
	}
	regions := slices.Clone(opts.Regions)
	for _, f := range files {
		regions = append(regions, f.region)
	}
	// One region at a time: a region's groups hold its rows until they
	// close, and a savings plan file discounts only its own region, so the
	// build holds no more than its largest region. The sources keep the
	// order of the files, service by service.
	sources := make([]prices.Source, len(files)+len(plans))
	all := append(slices.Clone(files), plans...)
	for _, region := range slices.Compact(slices.Sorted(slices.Values(regions))) {
		var lists, rates []int
		for i, f := range all {
			switch {
			case f.region != region:
			case f.plan:
				rates = append(rates, i)
			default:
				lists = append(lists, i)
				b.groups[[2]string{f.service, f.region}] = into.Group(Provider, f.service, f.region, f.canonical, b.classes)
			}
		}
		// The savings plan files come second: a rate takes the attributes
		// of the SKU it discounts from that SKU's own price list.
		for _, at := range [][]int{lists, rates} {
			read, err := b.readAll(ctx, pick(all, at))
			if err != nil {
				return Result{}, err
			}
			for n, i := range at {
				sources[i] = read[n]
			}
		}
		for _, key := range slices.SortedFunc(maps.Keys(b.groups), func(a, b [2]string) int {
			return cmp.Or(strings.Compare(a[0], b[0]), strings.Compare(a[1], b[1]))
		}) {
			if err := b.groups[key].Close(); err != nil {
				return Result{}, err
			}
			delete(b.groups, key)
		}
	}
	return Result{Sources: sources, Absent: absent, Classes: b.classes, Added: added}, nil
}

// pick answers the files at the places given.
func pick(files []file, at []int) []file {
	picked := make([]file, len(at))
	for n, i := range at {
		picked[n] = files[i]
	}
	return picked
}

// canonical is where AWS publishes the file at path. A row names it, and the
// manifest the mirror it was read from, so a mirror builds the same shards.
func canonical(path string) string { return PriceList + path }

// plan finds the file of each service and region asked for, through the offer
// index and each service's region index.
func (b *build) plan(ctx context.Context, services, regions []string, only, localZonesOf map[[2]string]bool) ([]file, []file, []prices.Absent, error) {
	only = maps.Clone(only)
	var offers struct {
		Offers map[string]struct {
			RegionIndex string `json:"currentRegionIndexUrl"`
			PlanIndex   string `json:"currentSavingsPlanIndexUrl"`
		} `json:"offers"`
	}
	if err := b.getJSON(ctx, b.base+offerIndex, &offers); err != nil {
		return nil, nil, nil, err
	}
	planIndexes := map[string]bool{}
	var files []file
	var absent []prices.Absent
	known := map[string]bool{}
	for _, service := range slices.Sorted(slices.Values(services)) {
		offer, ok := offers.Offers[service]
		if !ok || offer.RegionIndex == "" {
			return nil, nil, nil, fmt.Errorf("AWS publishes no price list for a service named %s: the offer index %s does not list it", service, b.base+offerIndex)
		}
		if offer.PlanIndex != "" && slices.Contains(b.classes, prices.ClassSavingsPlan) {
			planIndexes[offer.PlanIndex] = true
		}
		var index struct {
			Regions map[string]struct {
				Version string `json:"currentVersionUrl"`
			} `json:"regions"`
		}
		indexURL := b.base + offer.RegionIndex
		if err := b.getJSON(ctx, indexURL, &index); err != nil {
			return nil, nil, nil, err
		}
		read := slices.Sorted(slices.Values(regions))
		for _, region := range read {
			if !localZonesOf[[2]string{service, region}] {
				continue
			}
			for _, location := range slices.Sorted(maps.Keys(index.Regions)) {
				if zone, ok := strings.CutPrefix(location, region+"-"); ok && localZoneName.MatchString(zone) && !slices.Contains(read, location) {
					read = append(read, location)
					if only != nil {
						only[[2]string{service, location}] = true
					}
				}
			}
		}
		for _, region := range read {
			if only != nil && !only[[2]string{service, region}] {
				continue
			}
			entry, ok := index.Regions[region]
			if !ok {
				absent = append(absent, prices.Absent{Service: service, Region: region, RegionIndex: indexURL})
				continue
			}
			csvPath, ok := strings.CutSuffix(entry.Version, "/index.json")
			if !ok {
				return nil, nil, nil, fmt.Errorf("%s names %q for %s, not a price list's index.json", indexURL, entry.Version, region)
			}
			known[region] = true
			files = append(files, file{service: service, region: region, url: b.base + csvPath + "/index.csv", canonical: canonical(csvPath + "/index.csv")})
		}
	}
	for _, region := range regions {
		if !known[region] && only == nil {
			return nil, nil, nil, fmt.Errorf("no service asked for has a price list for a region named %s", region)
		}
	}
	plans, planAbsent, err := b.planFiles(ctx, slices.Sorted(maps.Keys(planIndexes)), regions)
	if err != nil {
		return nil, nil, nil, err
	}
	return files, plans, append(absent, planAbsent...), nil
}

// localZoneName matches the part of a Local Zone's location after its
// region's, as ist-1 of eu-central-1-ist-1.
var localZoneName = regexp.MustCompile(`^[a-z]+-[0-9]+$`)

// planRegion is one region of a savings plan offer's region index, which
// lists its regions where a price list's index maps them.
type planRegion struct {
	Code    string `json:"regionCode"`
	Version string `json:"versionUrl"`
}

// planFiles finds the savings plan file of each region in each plan offer's
// region index. An offer's name is the directory its index sits in, as in
// /savingsPlan/v1.0/aws/AWSComputeSavingsPlan/current/region_index.json.
func (b *build) planFiles(ctx context.Context, indexes, regions []string) ([]file, []prices.Absent, error) {
	var files []file
	var absent []prices.Absent
	for _, indexPath := range indexes {
		parts := strings.Split(indexPath, "/")
		if len(parts) < 3 || parts[len(parts)-1] != "region_index.json" {
			return nil, nil, fmt.Errorf("the offer index names %q as a savings plan index, which is not a region_index.json", indexPath)
		}
		offer := parts[len(parts)-3]
		var index struct {
			Regions []planRegion `json:"regions"`
		}
		indexURL := b.base + indexPath
		if err := b.getJSON(ctx, indexURL, &index); err != nil {
			return nil, nil, err
		}
		for _, region := range slices.Sorted(slices.Values(regions)) {
			at := slices.IndexFunc(index.Regions, func(r planRegion) bool { return r.Code == region })
			if at < 0 {
				absent = append(absent, prices.Absent{Service: offer, Region: region, RegionIndex: indexURL})
				continue
			}
			csvPath, ok := strings.CutSuffix(index.Regions[at].Version, "/index.json")
			if !ok {
				return nil, nil, fmt.Errorf("%s names %q for %s, not a savings plan file's index.json", indexURL, index.Regions[at].Version, region)
			}
			files = append(files, file{service: offer, region: region, url: b.base + csvPath + "/index.csv", canonical: canonical(csvPath + "/index.csv"), plan: true})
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

// read streams one file into its groups: one row at a time, in the file's
// own order, never holding the file. The groups hold the rows, packed, until
// the build closes them.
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
	var add func(record []string) error
	var unjoined, notAsked int64
	if f.plan {
		rates, err := newRateColumns(header)
		if err != nil {
			return prices.Source{}, fmt.Errorf("%s: %w", f.url, err)
		}
		add = func(record []string) error {
			group, ok := b.groups[[2]string{rates.get(record, "DiscountedServiceCode"), rates.get(record, "DiscountedRegionCode")}]
			if !ok {
				notAsked++
				return nil
			}
			row, joined, err := rates.row(record, f, meta, group)
			if err != nil {
				return err
			}
			if !joined {
				unjoined++
			}
			return group.Add(row)
		}
	} else {
		columns, err := newColumns(header)
		if err != nil {
			return prices.Source{}, fmt.Errorf("%s: %w", f.url, err)
		}
		group := b.groups[[2]string{f.service, f.region}]
		add = func(record []string) error {
			row, err := columns.row(record, f, meta, b.classes)
			if err != nil || row == nil {
				return err
			}
			return group.Add(*row)
		}
	}
	// Both kinds of file name each price by its RateCode, which the column
	// rules above have found.
	rateCode := slices.Index(header, "RateCode")
	records.FieldsPerRecord = len(header)
	seen := stated{}
	var duplicates, rows int64
	for {
		record, err := records.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return prices.Source{}, fmt.Errorf("%s: %w", f.url, err)
		}
		line, _ := records.FieldPos(0)
		again, err := seen.add(record[rateCode], record, line)
		if err != nil {
			return prices.Source{}, fmt.Errorf("%s: %w", f.url, err)
		}
		if again {
			duplicates++
			continue
		}
		rows++
		if err := add(record); err != nil {
			return prices.Source{}, fmt.Errorf("%s: %w", f.url, err)
		}
	}
	if info.size >= 0 && stream.bytes != info.size {
		return prices.Source{}, fmt.Errorf("%s: read %d bytes of the %d it stated", f.url, stream.bytes, info.size)
	}
	source := prices.Source{
		URL: f.canonical, Service: f.service, Region: f.region, Version: meta.version, PublicationDate: meta.published,
		ETag: info.etag, LastModified: info.lastModified, Bytes: stream.bytes,
		SHA256: hex.EncodeToString(stream.digest.Sum(nil)), RetrievedAt: info.at.Format(prices.TimeLayout),
		Disclaimer: meta.disclaimer, DuplicateRows: duplicates, Rows: rows, Unjoined: unjoined,
		SavingsPlans: f.plan, NotAsked: notAsked,
	}
	if f.url != f.canonical {
		source.Mirror = b.base
	}
	return source, nil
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
	switch {
	case f.plan && !strings.Contains(values[4], "SavingsPlan"):
		return meta{}, fmt.Errorf("%s: the file is the price list of %s, not a savings plan's", f.url, values[4])
	case !f.plan && values[4] != f.service:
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
