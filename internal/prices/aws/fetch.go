package aws

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Backoff is how long the build waits before each attempt to resume a file
// whose connection was cut. After the last, the build stops.
var Backoff = []time.Duration{time.Second, 4 * time.Second, 16 * time.Second}

// body reads one price list file and resumes it where it was cut, asking for
// the rest by range and only while the file is the one it started reading.
type body struct {
	ctx     context.Context
	client  *http.Client
	url     string
	etag    string
	size    int64
	offset  int64
	current io.ReadCloser
	backoff []time.Duration
	sleep   func(context.Context, time.Duration) error
	tries   int
}

// fetched is what the response to the first request said of the file.
type fetched struct {
	etag, lastModified string
	size               int64
	at                 time.Time
}

func (b *build) open(ctx context.Context, url string) (*body, fetched, error) {
	response, err := b.get(ctx, url)
	if err != nil {
		return nil, fetched{}, err
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fetched{}, fmt.Errorf("GET %s answered %s", url, response.Status)
	}
	info := fetched{
		etag:         response.Header.Get("ETag"),
		lastModified: response.Header.Get("Last-Modified"),
		size:         response.ContentLength,
		at:           b.now().UTC(),
	}
	return &body{
		ctx: ctx, client: b.client, url: url, etag: info.etag, size: info.size,
		current: response.Body, backoff: b.backoff, sleep: b.sleep,
	}, info, nil
}

func (b *build) get(ctx context.Context, url string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	response, err := b.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	return response, nil
}

// ErrChanged is a file that changed while the build read it.
var ErrChanged = errors.New("the file changed while it was read")

// Cut is a file the build could not read to its end.
type Cut struct {
	URL    string
	Offset int64
	Err    error
}

func (c *Cut) Error() string {
	return fmt.Sprintf("reading %s stopped at byte %d: %v", c.URL, c.Offset, c.Err)
}

func (c *Cut) Unwrap() error { return c.Err }

func (b *body) Read(p []byte) (int, error) {
	for {
		if b.current == nil {
			if err := b.resume(); err != nil {
				return 0, &Cut{URL: b.url, Offset: b.offset, Err: err}
			}
		}
		n, err := b.current.Read(p)
		b.offset += int64(n)
		switch {
		case err == nil:
			return n, nil
		case errors.Is(err, io.EOF) && (b.size < 0 || b.offset == b.size):
			return n, io.EOF
		case errors.Is(err, io.EOF):
			err = io.ErrUnexpectedEOF
		}
		b.current.Close()
		b.current = nil
		if b.ctx.Err() != nil {
			return n, b.ctx.Err()
		}
		if b.tries == len(b.backoff) {
			return n, &Cut{URL: b.url, Offset: b.offset, Err: err}
		}
		if n > 0 {
			return n, nil
		}
	}
}

// resume waits, then asks for the file from the byte it stopped at. A file
// with no ETag cannot be shown to be the same file, so it is not resumed.
func (b *body) resume() error {
	if b.tries == len(b.backoff) {
		return errors.New("no attempt is left")
	}
	if b.etag == "" || b.size < 0 {
		b.tries = len(b.backoff)
		return errors.New("the server stated no ETag or length, so the read cannot resume")
	}
	if err := b.sleep(b.ctx, b.backoff[b.tries]); err != nil {
		return err
	}
	b.tries++
	request, err := http.NewRequestWithContext(b.ctx, http.MethodGet, b.url, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Range", fmt.Sprintf("bytes=%d-", b.offset))
	request.Header.Set("If-Range", b.etag)
	response, err := b.client.Do(request)
	if err != nil {
		return err
	}
	if response.StatusCode == http.StatusOK {
		response.Body.Close()
		b.tries = len(b.backoff)
		return ErrChanged
	}
	if response.StatusCode != http.StatusPartialContent || !strings.HasPrefix(response.Header.Get("Content-Range"), "bytes "+strconv.FormatInt(b.offset, 10)+"-") {
		response.Body.Close()
		return fmt.Errorf("asked for the rest from byte %d, and the server answered %s", b.offset, response.Status)
	}
	b.current = response.Body
	return nil
}

func (b *body) Close() error {
	if b.current != nil {
		return b.current.Close()
	}
	return nil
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
