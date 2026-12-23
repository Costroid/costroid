// Package google builds price shards from Google's Cloud Billing Catalog
// API. The API needs an API key: the build reads one from the environment,
// sends it only in a request header, and writes it nowhere. It reads every
// SKU of a service page by page, 5,000 a page, and sorts each into the
// places its geographic taxonomy names.
package google

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/prices"
)

const (
	// CatalogAPI is where Google publishes the API.
	CatalogAPI = "https://cloudbilling.googleapis.com/v1"
	// Provider is the provider's name in a shard's path.
	Provider = "google"
	// KeyVariable is the environment variable the key is read from.
	KeyVariable = "COSTROID_GCP_API_KEY"
	// Version is the API version the build reads, in each row's
	// x_CostroidSourceVersion.
	Version = "v1"
	// Global is the place of a price Google states once for every region.
	Global = "global"
	// pageSize is the most SKUs the API answers a page.
	pageSize = 5000
	// keyHeader carries the key. Google's page on API keys names it, and
	// says the key query parameter exposes the key in the URL.
	keyHeader = "X-Goog-Api-Key"
)

// NeedsKey is the sentence a build prints, or fails with, when the key is not
// set.
const NeedsKey = "the Google Cloud prices need an API key: set " + KeyVariable + " to a key from a project with the Cloud Billing API enabled (https://docs.costroid.com/infrastructure#make-a-google-api-key says how)"

// Services are the services a build reads when none is named, by the
// display name the API states for each.
var Services = []string{"Artifact Registry", "Cloud DNS", "Cloud Key Management Service (KMS)", "Cloud Pub/Sub", "Cloud Run", "Cloud SQL", "Cloud Storage", "Compute Engine", "Kubernetes Engine", "Networking", "Secret Manager"}

// Options say what to build.
type Options struct {
	// Endpoint is the API's base URL, CatalogAPI unless a mirror is named.
	Endpoint string
	// Key is the API key. It is sent in a header and never written.
	Key      string
	Services []string
	// Locations are the regions asked for, such as europe-west3. A build
	// also writes the prices Google states for every region, under
	// "global", and those of each multi-region that holds a region asked
	// for, under the name Google gives it.
	Locations []string
	// Only, when set, names the services and places to write, each as
	// {service, place}.
	Only    map[[2]string]bool
	Classes []string
	Client  *http.Client
	// Interval is the pause between two requests: a second unless set.
	Interval time.Duration
	// Waits are the pauses before each retry of a page that failed: a
	// minute, then two, then four, unless set.
	Waits []time.Duration
	// Now and Sleep are the clock; tests set them.
	Now   func() time.Time
	Sleep func(context.Context, time.Duration) error
	// Reading, when set, is told of each service as its read starts.
	Reading func(service string)
}

// Result is what the build read, for the manifest.
type Result struct {
	Sources []prices.Source
	// ServiceIDs are the id the API gave each service read, by display name.
	ServiceIDs map[string]string
}

type build struct {
	endpoint string
	key      string
	client   *http.Client
	interval time.Duration
	waits    []time.Duration
	now      func() time.Time
	sleep    func(context.Context, time.Duration) error
	requests int
}

// Build reads every service the options name into shards of into: a group
// for each service and place. On an error the caller aborts into, and
// nothing the build wrote remains. No error, log line or shard holds the
// key.
func Build(ctx context.Context, opts Options, into *prices.Builder) (Result, error) {
	if opts.Key == "" {
		return Result{}, errors.New(NeedsKey)
	}
	if err := mirrorTakesTheKey(opts.Endpoint); err != nil {
		return Result{}, err
	}
	b := &build{
		endpoint: strings.TrimSuffix(cmp.Or(opts.Endpoint, CatalogAPI), "/"), key: opts.Key,
		interval: opts.Interval, waits: opts.Waits, now: opts.Now, sleep: opts.Sleep,
	}
	b.client = refusingRedirects(opts.Client)
	if b.interval == 0 {
		b.interval = time.Second
	}
	if b.waits == nil {
		b.waits = []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute}
	}
	if b.now == nil {
		b.now = time.Now
	}
	if b.sleep == nil {
		b.sleep = sleep
	}
	ids, err := b.services(ctx)
	if err != nil {
		return Result{}, b.scrub(err)
	}
	result := Result{ServiceIDs: map[string]string{}}
	for _, service := range slices.Sorted(slices.Values(opts.Services)) {
		id, ok := ids[service]
		if !ok {
			return Result{}, fmt.Errorf("the Cloud Billing Catalog API names no service %q: a service is named as the API's displayName, such as Compute Engine", service)
		}
		result.ServiceIDs[service] = id
		if opts.Reading != nil {
			opts.Reading(service)
		}
		retrieved := b.now()
		skus, pages, err := b.skus(ctx, id)
		if err != nil {
			return Result{}, b.scrub(err)
		}
		sources, err := write(into, skus, service, id, opts, retrieved, pages)
		if err != nil {
			return Result{}, b.scrub(err)
		}
		// A reason quotes what the API answered, as an error may, so it is
		// scrubbed as an error is before the manifest keeps it.
		for i := range sources {
			for j, reason := range sources[i].UnreadReasons {
				sources[i].UnreadReasons[j] = b.scrubText(reason)
			}
		}
		result.Sources = append(result.Sources, sources...)
	}
	if !slices.ContainsFunc(result.Sources, func(s prices.Source) bool { return s.Rows > 0 }) {
		return Result{}, fmt.Errorf("the API states no price of %s in %s or %s: a location is a region, as europe-west3",
			strings.Join(slices.Sorted(slices.Values(opts.Services)), ", "), strings.Join(slices.Sorted(slices.Values(opts.Locations)), ", "), Global)
	}
	return result, nil
}

// refusingRedirects answers a client that follows no redirect: Go sends a
// request's own headers to where a redirect points, and the key is one.
func refusingRedirects(client *http.Client) *http.Client {
	refusing := &http.Client{Timeout: 2 * time.Minute, Transport: prices.Transport()}
	if client != nil {
		copied := *client
		refusing = &copied
	}
	refusing.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return refusing
}

// scrub takes the key out of an error's text, though no error the build
// writes holds it: an answer the API gives might quote what it was sent.
func (b *build) scrub(err error) error {
	if err == nil || b.key == "" || !strings.Contains(err.Error(), b.key) {
		return err
	}
	return errors.New(b.scrubText(err.Error()))
}

// scrubText takes the key out of a text.
func (b *build) scrubText(text string) string {
	if b.key == "" {
		return text
	}
	return strings.ReplaceAll(text, b.key, "[the API key]")
}

// mirrorTakesTheKey refuses a mirror the key would travel to in the clear:
// the key goes to the mirror in a header, so a mirror is https, or http on
// this machine only.
func mirrorTakesTheKey(endpoint string) error {
	if endpoint == "" {
		return nil
	}
	u, err := url.Parse(endpoint)
	if err == nil && u.Scheme == "https" && u.Host != "" {
		return nil
	}
	if err == nil && u.Scheme == "http" && loopback(u.Hostname()) {
		return nil
	}
	return fmt.Errorf("the mirror %s would get the API key: name an https mirror, or an http one on this machine, as http://127.0.0.1:8080", redactedURL(endpoint))
}

// loopback says whether a host is this machine: localhost, or an address of
// the loopback network.
func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// redactedURL is a URL without its user information or query, which might
// hold a secret.
func redactedURL(text string) string {
	u, err := url.Parse(text)
	if err != nil {
		return "named"
	}
	u.User, u.RawQuery, u.Fragment = nil, "", ""
	return u.String()
}

// servicesPage is one answer of services.list.
type servicesPage struct {
	Services []struct {
		ServiceID   string `json:"serviceId"`
		DisplayName string `json:"displayName"`
	} `json:"services"`
	NextPageToken string `json:"nextPageToken"`
}

// services reads every service the API names, by display name. A name
// stated twice is refused, as it would not say which service to read.
func (b *build) services(ctx context.Context) (map[string]string, error) {
	ids := map[string]string{}
	err := b.pages(ctx, "/services", func(body []byte) (string, error) {
		var page servicesPage
		if err := json.Unmarshal(body, &page); err != nil {
			return "", fmt.Errorf("the answer is not a page of services: %w", err)
		}
		for _, service := range page.Services {
			if earlier, twice := ids[service.DisplayName]; twice && earlier != service.ServiceID {
				return "", fmt.Errorf("the API names two services %q, %s and %s", service.DisplayName, earlier, service.ServiceID)
			}
			ids[service.DisplayName] = service.ServiceID
		}
		return page.NextPageToken, nil
	})
	return ids, err
}

// skusPage is one answer of services.skus.list, each SKU kept as it was
// read.
type skusPage struct {
	Skus          []json.RawMessage `json:"skus"`
	NextPageToken string            `json:"nextPageToken"`
}

// skus reads every SKU of a service, and the pages it took.
func (b *build) skus(ctx context.Context, id string) ([]json.RawMessage, int64, error) {
	var all []json.RawMessage
	var pages int64
	err := b.pages(ctx, "/services/"+url.PathEscape(id)+"/skus", func(body []byte) (string, error) {
		var page skusPage
		if err := json.Unmarshal(body, &page); err != nil {
			return "", fmt.Errorf("the answer is not a page of SKUs: %w", err)
		}
		pages++
		all = append(all, page.Skus...)
		return page.NextPageToken, nil
	})
	return all, pages, err
}

// pages reads every page at path: it follows each next-page token until a
// page names none, and refuses a token it was given before, as that page
// would be read twice.
func (b *build) pages(ctx context.Context, path string, read func([]byte) (string, error)) error {
	seen := map[string]bool{}
	token := ""
	for page := 1; ; page++ {
		query := url.Values{"pageSize": {strconv.Itoa(pageSize)}}
		if token != "" {
			query.Set("pageToken", token)
		}
		body, err := b.retrying(ctx, b.endpoint+path+"?"+query.Encode(), CatalogAPI+path)
		if err != nil {
			return err
		}
		next, err := read(body)
		if err != nil {
			return fmt.Errorf("%s: page %d: %w", CatalogAPI+path, page, err)
		}
		if next == "" {
			return nil
		}
		if seen[next] {
			return fmt.Errorf("%s: page %d names a next page the build read before: a page repeats", CatalogAPI+path, page)
		}
		seen[next] = true
		token = next
	}
}

// pageFailed is a page the API did not answer, which a wait may cure.
type pageFailed struct {
	at, reason string
}

func (e *pageFailed) Error() string { return e.at + ": " + e.reason }

// retrying asks for a page again after each wait while it fails.
func (b *build) retrying(ctx context.Context, query, at string) ([]byte, error) {
	for attempt := 0; ; attempt++ {
		body, err := b.get(ctx, query, at)
		var failed *pageFailed
		if errors.As(err, &failed) && attempt < len(b.waits) {
			if err := b.sleep(ctx, b.waits[attempt]); err != nil {
				return nil, err
			}
			continue
		}
		if errors.As(err, &failed) {
			return nil, fmt.Errorf("%w, after %d retries", err, len(b.waits))
		}
		return body, err
	}
}

// apiError is the error Google's APIs answer with.
type apiError struct {
	Error struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
		Details []struct {
			Reason string `json:"reason"`
		} `json:"details"`
	} `json:"error"`
}

// reason names an answer's status and Google's reason, from its error body
// when it has one.
func reason(response *http.Response, body []byte) string {
	var answer apiError
	text := "the API answered " + response.Status
	if json.Unmarshal(body, &answer) != nil {
		return text
	}
	if answer.Error.Status != "" {
		text += " " + answer.Error.Status
	}
	for _, detail := range answer.Error.Details {
		if detail.Reason != "" {
			text += " (" + detail.Reason + ")"
			break
		}
	}
	return text
}

// get asks for one page, at most one request each interval. The key goes in
// a header; at, the page's address on the API without the key or a mirror,
// names the page in an error.
func (b *build) get(ctx context.Context, query, at string) ([]byte, error) {
	if b.requests > 0 {
		if err := b.sleep(ctx, b.interval); err != nil {
			return nil, err
		}
	}
	b.requests++
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, query, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", at, err)
	}
	request.Header.Set(keyHeader, b.key)
	response, err := b.client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if refused := prices.Refused(err, query); refused != nil {
			return nil, refused
		}
		// An error of the client names the URL, which holds no key; its
		// text is not kept all the same, past the kind of failure.
		var timeout interface{ Timeout() bool }
		if errors.As(err, &timeout) && timeout.Timeout() {
			return nil, &pageFailed{at: at, reason: "the request timed out"}
		}
		return nil, &pageFailed{at: at, reason: "the request failed before an answer came"}
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 256<<20))
	switch {
	case err != nil:
		return nil, &pageFailed{at: at, reason: "the answer broke off"}
	case response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500:
		return nil, &pageFailed{at: at, reason: reason(response, body)}
	case response.StatusCode == http.StatusForbidden || response.StatusCode == http.StatusUnauthorized:
		return nil, fmt.Errorf("%s: %s: the key in %s was refused, or the Cloud Billing API is not enabled in its project", at, reason(response, body), KeyVariable)
	case response.StatusCode >= 300 && response.StatusCode < 400:
		return nil, fmt.Errorf("%s: the API answered %s, a redirect, which the build does not follow, as it would send the key on", at, response.Status)
	case response.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%s: %s", at, reason(response, body))
	}
	if !json.Valid(body) || !bytes.HasPrefix(bytes.TrimSpace(body), []byte("{")) {
		return nil, &pageFailed{at: at, reason: "the answer is not a JSON object"}
	}
	return body, nil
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
