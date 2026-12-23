// Package azure builds price shards from the Azure Retail Prices API: a
// public API that needs no account and no key, and answers 1,000 prices a
// page. The build reads one service in one region at a time, and proves it
// read every page of each.
package azure

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/prices"
)

const (
	// RetailPrices is where Microsoft publishes the API.
	RetailPrices = "https://prices.azure.com/api/retail/prices"
	// Provider is the provider's name in a shard's path.
	Provider = "azure"
	// APIVersion is the version the build reads with. It is a preview, and
	// the only version that states savings plan rates.
	APIVersion = "2023-01-01-preview"
	// FallbackVersion is the version the build reads with when APIVersion is
	// refused. It states no savings plan rates.
	FallbackVersion = "2021-10-01"
	// providerName is ServiceProviderName as Azure writes it in its own
	// FOCUS export.
	providerName = "Microsoft"
	// NoRegion names the prices the API states without a region: their
	// armRegionName is empty. The licences of Linux images are among them.
	NoRegion = "no-region"
)

// Services are the services a build reads when none is named, by their
// serviceName, whose case the API matches exactly. Only a name Microsoft's
// own page on the API states is here: the page names Virtual Machines
// alone. --service reads any other.
var Services = []string{"Virtual Machines"}

// ForPlan narrows the services a build for a plan reads to the products a
// plan's resources are priced from, as a clause the filter adds: Storage
// holds every storage product, and a plan's disks, block blobs, file shares,
// tables, queues, encryption scopes, inventories and file systems need only
// theirs, and Virtual Machines Licenses holds the licences of every
// publisher. Microsoft's page on the API shows contains in a
// filter; the API also takes or and parentheses, which a read of it on
// 2026-12-16 showed: a clause of the managed disk products read the four
// Managed Disks products, Ultra Disks and Azure Premium SSD v2, and nothing
// else. Should the API refuse a clause, the build reads the whole service.
var ForPlan = map[string]string{"Storage": "(contains(productName, 'Managed Disks') or productName eq 'Ultra Disks' or productName eq 'Azure Premium SSD v2'" +
	" or productName eq 'General Block Blob v2' or productName eq 'Azure Data Lake Storage Gen2 Hierarchical Namespace' or productName eq 'Blob Storage'" +
	" or productName eq 'Premium Block Blob' or productName eq 'Files v2' or productName eq 'Premium Files'" +
	" or productName eq 'Tables' or productName eq 'Queues' or productName eq 'Queues v2' or productName eq 'Blob Features' or productName eq 'Azure Elastic SAN' or productName eq 'Azure Managed Lustre' or productName eq 'File Sync'" +
	" or productName eq 'General Block Blob v2 Hierarchical Namespace' or productName eq 'Premium Block Blob v2 Hierarchical Namespace')",
	"Virtual Machines Licenses": "(productName eq 'Red Hat Enterprise Linux' or contains(productName, 'SQL Server Web') or contains(productName, 'SQL Server Standard')" +
		" or contains(productName, 'SQL Server Enterprise') or contains(productName, 'SQL Server Linux'))"}

// Options say what to build.
type Options struct {
	// Endpoint is the API's URL, RetailPrices unless a mirror is named.
	Endpoint string
	Services []string
	// Regions are armRegionName values, such as westeurope, and NoRegion.
	Regions []string
	// Only, when set, names the services and regions to read, each as
	// {service, region}, of those Services and Regions cross.
	Only map[[2]string]bool
	// Narrow adds a clause to a service's filter, as ForPlan does.
	Narrow  map[string]string
	Classes []string
	Client  *http.Client
	// Interval is the pause between two requests: one a second unless set.
	Interval time.Duration
	// Waits are the pauses before each retry of a page that failed or came
	// back empty: a minute, then two, then four, unless set. A Retry-After
	// the API states takes the place of the wait it answers.
	Waits []time.Duration
	// Now and Sleep are the clock; tests set them.
	Now   func() time.Time
	Sleep func(context.Context, time.Duration) error
	// Reading, when set, is told of each part as its read starts.
	Reading func(service, region string)
	// Waiting, when set, is told why a page is asked for again, and after
	// how long, as the wait starts.
	Waiting func(reason string, wait time.Duration)
}

// Result is what the build read, for the manifest.
type Result struct {
	Sources []prices.Source
	// Version is the API version the build read with.
	Version string
}

type build struct {
	endpoint string
	client   *http.Client
	interval time.Duration
	waits    []time.Duration
	now      func() time.Time
	sleep    func(context.Context, time.Duration) error
	waiting  func(string, time.Duration)
	classes  []string
	version  string
	note     string
	requests int
}

// Build reads every service in every region the options name into shards of
// into, one group for each. On an error the caller aborts into, and nothing
// the build wrote remains.
func Build(ctx context.Context, opts Options, into *prices.Builder) (Result, error) {
	b := &build{
		endpoint: strings.TrimSuffix(cmp.Or(opts.Endpoint, RetailPrices), "/"), client: opts.Client,
		interval: opts.Interval, waits: opts.Waits, now: opts.Now, sleep: opts.Sleep, waiting: opts.Waiting,
		classes: opts.Classes, version: APIVersion,
	}
	if b.client == nil {
		b.client = &http.Client{Timeout: 2 * time.Minute, Transport: prices.Transport()}
	}
	if b.interval == 0 {
		b.interval = time.Second
	}
	if b.waits == nil {
		b.waits = []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute}
	}
	if b.now == nil {
		b.now = time.Now
	}
	if b.waiting == nil {
		b.waiting = func(string, time.Duration) {}
	}
	if b.sleep == nil {
		b.sleep = sleep
	}
	var sources []prices.Source
	for _, service := range slices.Sorted(slices.Values(opts.Services)) {
		for _, region := range slices.Sorted(slices.Values(opts.Regions)) {
			if opts.Only != nil && !opts.Only[[2]string{service, region}] {
				continue
			}
			if opts.Reading != nil {
				opts.Reading(service, region)
			}
			part := b.part(service, region, opts.Narrow[service])
			items, source, err := b.read(ctx, part)
			var refused *clientRefused
			if opts.Narrow[service] != "" && errors.As(err, &refused) && refused.first {
				// The API took the narrowed filter on 2026-12-16 but may
				// refuse it later: the whole service is then read, which
				// costs time and holds every price the narrowed read would.
				narrowed := part.query(RetailPrices, b.version, 0)
				part = b.part(service, region, "")
				items, source, err = b.read(ctx, part)
				source.Note = strings.TrimPrefix(source.Note+"; ", "; ") + fmt.Sprintf("the API answered %s to %s; read the whole service", refused.status, narrowed)
			}
			if err != nil {
				return Result{}, err
			}
			group := into.Group(Provider, service, region, source.URL, b.classes)
			var c counts
			c, err = add(group, items, part, b.version)
			source.LeftOut, source.DuplicateRows, source.Unread, source.UnreadReasons = c.devTest, c.duplicates, c.unread, c.reasons
			if err != nil {
				return Result{}, fmt.Errorf("%s: %w", source.URL, err)
			}
			if err := group.Close(); err != nil {
				return Result{}, err
			}
			sources = append(sources, source)
		}
	}
	if !slices.ContainsFunc(sources, func(s prices.Source) bool { return s.Rows > 0 }) {
		return Result{}, fmt.Errorf("the API states no price of %s in %s: a serviceName is case-sensitive, as Virtual Machines, and a region is an armRegionName, as westeurope",
			strings.Join(slices.Sorted(slices.Values(opts.Services)), ", "), strings.Join(slices.Sorted(slices.Values(opts.Regions)), ", "))
	}
	return Result{Sources: sources, Version: b.version}, nil
}

// part is one service in one region: one filter, read page by page.
type part struct {
	service, region, filter string
}

func (b *build) part(service, region, narrow string) part {
	name := region
	if region == NoRegion {
		name = ""
	}
	filter := fmt.Sprintf("serviceName eq '%s' and armRegionName eq '%s'", quote(service), quote(name))
	if narrow != "" {
		filter += " and " + narrow
	}
	return part{service: service, region: region, filter: filter}
}

// quote doubles a quote, as OData writes one inside a string.
func quote(text string) string { return strings.ReplaceAll(text, "'", "''") }

// query is a part's URL from base: the API version, the filter and, past
// the first page, how many prices to skip.
func (p part) query(base, version string, skip int) string {
	escape := func(text string) string { return strings.ReplaceAll(url.QueryEscape(text), "+", "%20") }
	query := base + "?api-version=" + escape(version) + "&$filter=" + escape(p.filter)
	if skip > 0 {
		query += "&$skip=" + strconv.Itoa(skip)
	}
	return query
}

// page is one answer of the API.
type page struct {
	Items        []json.RawMessage `json:"Items"`
	NextPageLink string            `json:"NextPageLink"`
	Count        int               `json:"Count"`
}

// read reads every page of a part. It proves it read them all: each
// next-page link skips exactly the prices read so far, under the same filter
// and version, and a request past the last page answers none, or answers 400
// or 404, as the API has answered a $skip past the end. A page that fails or
// comes back empty is asked again after a wait, because the API has answered
// a throttled request with an empty page; one that stays so fails the build,
// unless it is the first, when the filter matches nothing. A 400 or 404 to
// the first page fails the build, unless Build can read the part without
// the clause that narrows it.
func (b *build) read(ctx context.Context, p part) ([]json.RawMessage, prices.Source, error) {
	var items []json.RawMessage
	retrieved := b.now()
	pages := 0
	past := false
	for {
		got, err := b.page(ctx, p, len(items), pages)
		if pages > 0 && pastEnd(err) {
			past = true
			break
		}
		var refused *clientRefused
		if pages == 0 && errors.As(err, &refused) {
			refused.first = true
		}
		if err != nil {
			return nil, prices.Source{}, err
		}
		if len(got.Items) == 0 && pages > 0 {
			return nil, prices.Source{}, fmt.Errorf("%s: page %d was empty after a full page and its retries", p.query(b.endpoint, b.version, len(items)), pages+1)
		}
		pages++
		items = append(items, got.Items...)
		if got.NextPageLink == "" {
			break
		}
		if err := b.checkLink(got.NextPageLink, p, len(items), pages); err != nil {
			return nil, prices.Source{}, err
		}
	}
	if len(items) > 0 && !past {
		// The probe past the last page.
		probe, err := b.retrying(ctx, p.query(b.endpoint, b.version, len(items)))
		if pastEnd(err) {
			probe, err = &page{}, nil
		}
		if err != nil {
			return nil, prices.Source{}, err
		}
		if len(probe.Items) > 0 {
			return nil, prices.Source{}, fmt.Errorf("%s: %d more prices after the page that named no next one", p.query(b.endpoint, b.version, len(items)), len(probe.Items))
		}
	}
	source := prices.Source{
		URL: p.query(RetailPrices, b.version, 0), Service: p.service, Region: p.region, Version: b.version,
		RetrievedAt: retrieved.UTC().Format(prices.TimeLayout), Rows: int64(len(items)), Pages: int64(pages), Note: b.note,
	}
	if b.endpoint != RetailPrices {
		source.Mirror = b.endpoint
	}
	return items, source, nil
}

// checkLink refuses a next-page link that does not skip exactly the prices
// read, or that names another filter or version: a link that repeats a page
// or skips one.
func (b *build) checkLink(link string, p part, read, page int) error {
	at := p.query(b.endpoint, b.version, 0)
	// Only the link's query is read: the build asks its own endpoint, and
	// the API writes its host with the port, as prices.azure.com:443.
	_, query, ok := strings.Cut(link, "?")
	values, err := url.ParseQuery(query)
	if !ok || err != nil {
		return fmt.Errorf("%s: page %d names the next-page link %q, which has no query this build can read", at, page, link)
	}
	switch {
	case values.Get("$skip") != strconv.Itoa(read):
		return fmt.Errorf("%s: page %d names a next page that skips %s prices, and %d were read: a page repeats or is missed", at, page, cmp.Or(values.Get("$skip"), "no"), read)
	case values.Get("$filter") != p.filter:
		return fmt.Errorf("%s: page %d names a next page with the filter %q, not %q", at, page, values.Get("$filter"), p.filter)
	case values.Get("api-version") != b.version:
		return fmt.Errorf("%s: page %d names a next page with the version %q, not %q", at, page, values.Get("api-version"), b.version)
	}
	return nil
}

// page reads the page that starts at skip. A page that comes back empty is
// asked again after each wait, as the API has answered a throttled request
// with an empty page; the first page of a part only once, as its filter may
// match nothing. The first request of the build that the pinned preview
// version is refused on falls back to FallbackVersion, once, for the whole
// build.
func (b *build) page(ctx context.Context, p part, skip, number int) (*page, error) {
	waits := b.waits
	if number == 0 {
		waits = waits[:min(1, len(waits))]
	}
	for attempt := 0; ; attempt++ {
		got, err := b.retrying(ctx, p.query(b.endpoint, b.version, skip))
		var refused *versionRefused
		if errors.As(err, &refused) && b.version == APIVersion && b.requests == 1 {
			b.version = FallbackVersion
			b.note = fmt.Sprintf("the API answered %s to version %s; read with %s, which states no savings plan rates", refused.status, APIVersion, FallbackVersion)
			attempt = -1
			continue
		}
		if err != nil {
			return nil, err
		}
		if len(got.Items) == 0 && attempt < len(waits) {
			b.waiting("the API answered an empty page", waits[attempt])
			if err := b.sleep(ctx, waits[attempt]); err != nil {
				return nil, err
			}
			continue
		}
		return got, nil
	}
}

// retrying asks for a page again after each wait while it fails.
func (b *build) retrying(ctx context.Context, query string) (*page, error) {
	for attempt := 0; ; attempt++ {
		got, err := b.get(ctx, query)
		var failed *pageFailed
		if errors.As(err, &failed) && attempt < len(b.waits) {
			wait := cmp.Or(failed.retryAfter, b.waits[attempt])
			b.waiting(failed.reason, wait)
			if err := b.sleep(ctx, wait); err != nil {
				return nil, err
			}
			continue
		}
		return got, err
	}
}

// pageFailed is a page the API did not answer, which a wait may cure.
type pageFailed struct {
	url        string
	reason     string
	retryAfter time.Duration
}

func (e *pageFailed) Error() string { return fmt.Sprintf("%s: %s", e.url, e.reason) }

// clientRefused is a 400 or 404 the API answered: past a part's last page,
// its end; to a part's first page, a request it does not take.
type clientRefused struct {
	url, status string
	// first says the request was for a part's first page.
	first bool
}

func (e *clientRefused) Error() string { return e.url + ": the API answered " + e.status }

// pastEnd says err is the API's answer to a page past a part's end: a 400 or
// 404, whatever its text.
func pastEnd(err error) bool {
	var refused *clientRefused
	var version *versionRefused
	return errors.As(err, &refused) || errors.As(err, &version)
}

// versionRefused is the API refusing the version asked for.
type versionRefused struct {
	status string
}

func (e *versionRefused) Error() string {
	return "the API refused version " + APIVersion + ": " + e.status
}

// get asks for one page, at most one request each interval.
func (b *build) get(ctx context.Context, query string) (*page, error) {
	if b.requests > 0 {
		if err := b.sleep(ctx, b.interval); err != nil {
			return nil, err
		}
	}
	b.requests++
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, query, nil)
	if err != nil {
		return nil, err
	}
	response, err := b.client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if refused := prices.Refused(err, query); refused != nil {
			return nil, refused
		}
		// The client's error repeats the page's address, which pageFailed
		// states already.
		var failed *url.Error
		if errors.As(err, &failed) {
			err = failed.Err
		}
		return nil, &pageFailed{url: query, reason: err.Error()}
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 64<<20))
	switch {
	case err != nil:
		return nil, &pageFailed{url: query, reason: err.Error()}
	case response.StatusCode == http.StatusBadRequest && strings.Contains(string(body), "api-version"):
		return nil, &versionRefused{status: response.Status}
	case response.StatusCode == http.StatusBadRequest || response.StatusCode == http.StatusNotFound:
		return nil, &clientRefused{url: query, status: response.Status}
	case response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500:
		return nil, &pageFailed{url: query, reason: "the API answered " + response.Status, retryAfter: retryAfter(response.Header)}
	case response.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%s: the API answered %s", query, response.Status)
	}
	var got page
	decoder := json.NewDecoder(bytes.NewReader(body))
	if err := decoder.Decode(&got); err != nil {
		return nil, &pageFailed{url: query, reason: "the answer is not a page of prices: " + err.Error()}
	}
	if got.Count != len(got.Items) {
		return nil, &pageFailed{url: query, reason: fmt.Sprintf("the page states Count %d and holds %d prices", got.Count, len(got.Items))}
	}
	return &got, nil
}

// retryAfter reads the wait an answer asks for, in seconds.
func retryAfter(header http.Header) time.Duration {
	for _, name := range []string{"x-ms-ratelimit-retailPrices-retry-after", "Retry-After"} {
		if seconds, err := strconv.Atoi(header.Get(name)); err == nil && seconds > 0 && seconds <= 3600 {
			return time.Duration(seconds) * time.Second
		}
	}
	return 0
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
