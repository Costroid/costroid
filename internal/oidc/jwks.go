package oidc

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"sync"
	"time"
)

const (
	maxJWKSBytes   = 1 << 20
	minRSABits     = 2048
	keySetLifetime = time.Hour
	// maxKeyAge bounds how long a key read once verifies while its issuer's
	// set cannot be read again. Past it, a token of that key answers that the
	// set cannot be read, so a key the issuer withdrew during an outage does
	// not verify for the whole of it.
	maxKeyAge = 24 * time.Hour
	// ReadInterval is the least time between two reads of one issuer's key
	// set, whatever the first read gave. A token whose key the set read last
	// does not hold waits for the next read, so no stream of tokens, forged or
	// not, reads the set more often, and a sender told the set cannot be read
	// finds it read afresh once this much time has passed.
	ReadInterval = time.Minute
	// maxReadTime bounds one read of a key set, beside any timeout of the
	// client it is read through.
	maxReadTime = 10 * time.Second
	// maxRedirects bounds the redirects one read follows from a server.
	maxRedirects = 3
)

// issuerKeys caches one issuer's key set. A key the set holds is used for
// keySetLifetime. A key it does not hold, or a stale one, reads the set again,
// at most once per ReadInterval. A read that fails is remembered for the same
// interval, and the keys of the last set read are used meanwhile, for at most
// maxKeyAge from that read. A read runs outside the lock: a token whose key is
// fresh never waits for it, and a token that needs it waits for the one read
// in flight.
type issuerKeys struct {
	issuer Issuer
	client *http.Client
	now    func() time.Time

	mu   sync.Mutex
	keys map[string]*rsa.PublicKey
	// fetched is when keys was read, and tried when the set was last asked
	// for. failure is why that read failed, nil when it gave a set. reading
	// is closed when the read in flight ends, and nil when none is.
	fetched time.Time
	tried   time.Time
	failure error
	reading chan struct{}
}

// key answers the key with this id, ErrKeySetUnavailable when the set cannot
// be read and no set read in the last maxKeyAge holds the key, and
// ErrUnknownKeyID when the set read last holds no such key. The sender that
// starts a read waits for it whatever its context does. Another sender that
// hangs up while it waits for that read is answered its context's error.
func (i *issuerKeys) key(ctx context.Context, id string) (*rsa.PublicKey, error) {
	i.mu.Lock()
	now := i.now()
	if key, known := i.keys[id]; known && now.Sub(i.fetched) < keySetLifetime {
		i.mu.Unlock()
		return key, nil
	}
	done, start := i.reading, false
	if done == nil && (i.tried.IsZero() || now.Sub(i.tried) >= ReadInterval) {
		done, start = make(chan struct{}), true
		i.reading, i.tried = done, now
	}
	i.mu.Unlock()
	switch {
	case start:
		i.read(ctx, now, done)
	case done != nil:
		select {
		case <-done:
		case <-ctx.Done():
			return nil, fmt.Errorf("oidc: the sender hung up while the key set was read: %w", ctx.Err())
		}
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	key, known := i.keys[id]
	switch {
	case known && now.Sub(i.fetched) < maxKeyAge:
		return key, nil
	case i.failure != nil:
		return nil, i.failure
	case known:
		return nil, fmt.Errorf("%w: the set was last read more than %s ago", ErrKeySetUnavailable, maxKeyAge)
	}
	return nil, fmt.Errorf("%w: kid %q", ErrUnknownKeyID, id)
}

// read asks for the set once, outside the lock, and closes done when the
// answer is kept. It reads on after the request that asked for it has gone,
// so a sender that hangs up cannot make the set read as down.
func (i *issuerKeys) read(ctx context.Context, now time.Time, done chan struct{}) {
	bounded, cancel := context.WithTimeout(context.WithoutCancel(ctx), maxReadTime)
	defer cancel()
	keys, err := i.fetch(bounded)
	i.mu.Lock()
	defer i.mu.Unlock()
	defer close(done)
	i.reading = nil
	if err != nil {
		i.failure = err
		return
	}
	i.keys, i.fetched, i.failure = keys, now, nil
}

type keySet struct {
	Keys []struct {
		Type     string `json:"kty"`
		ID       string `json:"kid"`
		Modulus  string `json:"n"`
		Exponent string `json:"e"`
	} `json:"keys"`
}

func (i *issuerKeys) fetch(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	address := i.issuer.JWKSURL
	if i.issuer.DiscoveryURL != "" {
		var err error
		if address, err = i.discover(ctx); err != nil {
			return nil, err
		}
	}
	var set keySet
	if err := i.get(ctx, address, &set); err != nil {
		return nil, err
	}
	if set.Keys == nil {
		return nil, fmt.Errorf("%w: the answer holds no keys", ErrKeySetUnavailable)
	}
	keys := make(map[string]*rsa.PublicKey, len(set.Keys))
	for _, entry := range set.Keys {
		if entry.Type != "RSA" || entry.ID == "" {
			continue
		}
		key, err := rsaKey(entry.Modulus, entry.Exponent)
		if err != nil {
			return nil, fmt.Errorf("%w: kid %q: %w", ErrKeySetUnavailable, entry.ID, err)
		}
		keys[entry.ID] = key
	}
	return keys, nil
}

// discover answers the address of the keys that the issuer's own document
// names. A document of another issuer is refused, as OpenID Connect Discovery
// asks. So are keys that would cross the network unprotected, and keys at
// another port of the issuer's own host. Another host is the allowlist's to
// refuse, where the client keeps one.
func (i *issuerKeys) discover(ctx context.Context) (string, error) {
	var document struct {
		Issuer string `json:"issuer"`
		Keys   string `json:"jwks_uri"`
	}
	if err := i.get(ctx, i.issuer.DiscoveryURL, &document); err != nil {
		return "", err
	}
	if document.Issuer != i.issuer.URL {
		return "", fmt.Errorf("%w: the discovery document at %s is of the issuer %q", ErrKeySetUnavailable, i.issuer.DiscoveryURL, document.Issuer)
	}
	keys, err := url.Parse(document.Keys)
	if err != nil || keys.Scheme != "https" || keys.Hostname() == "" {
		return "", fmt.Errorf("%w: the discovery document at %s names %q for the keys, not an https:// address", ErrKeySetUnavailable, i.issuer.DiscoveryURL, document.Keys)
	}
	if own, err := url.Parse(i.issuer.URL); err != nil || keys.Hostname() == own.Hostname() && keys.Port() != own.Port() {
		return "", fmt.Errorf("%w: the discovery document at %s names %q for the keys, another port of the issuer's own host", ErrKeySetUnavailable, i.issuer.DiscoveryURL, document.Keys)
	}
	return document.Keys, nil
}

// httpsAlone is client, following no redirect off https.
func httpsAlone(client *http.Client) *http.Client {
	bound := *client
	bound.CheckRedirect = func(request *http.Request, via []*http.Request) error {
		switch {
		case request.URL.Scheme != "https":
			return fmt.Errorf("a redirect to %s leaves https", request.URL.Host)
		case len(via) >= maxRedirects:
			return fmt.Errorf("stopped after %d redirects", maxRedirects)
		}
		return nil
	}
	return &bound
}

// get reads one JSON answer of the issuer into target.
func (i *issuerKeys) get(ctx context.Context, address string, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrKeySetUnavailable, err)
	}
	response, err := i.client.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrKeySetUnavailable, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %s answered status %d", ErrKeySetUnavailable, address, response.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxJWKSBytes)).Decode(target); err != nil {
		return fmt.Errorf("%w: %w", ErrKeySetUnavailable, err)
	}
	return nil
}

func rsaKey(modulus, exponent string) (*rsa.PublicKey, error) {
	n, err := base64.RawURLEncoding.DecodeString(modulus)
	if err != nil {
		return nil, fmt.Errorf("modulus: %w", err)
	}
	e, err := base64.RawURLEncoding.DecodeString(exponent)
	if err != nil {
		return nil, fmt.Errorf("exponent: %w", err)
	}
	key := &rsa.PublicKey{N: new(big.Int).SetBytes(n)}
	if key.N.BitLen() < minRSABits {
		return nil, fmt.Errorf("modulus of %d bits", key.N.BitLen())
	}
	value := new(big.Int).SetBytes(e)
	if !value.IsInt64() || value.Int64() < 3 || value.Int64() > 1<<31-1 {
		return nil, fmt.Errorf("exponent %s", value)
	}
	key.E = int(value.Int64())
	return key, nil
}
