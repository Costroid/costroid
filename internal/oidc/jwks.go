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
	"sync"
	"time"
)

const (
	maxJWKSBytes   = 1 << 20
	minRSABits     = 2048
	keySetLifetime = time.Hour
	// ReadInterval is the least time between two reads of one issuer's key
	// set, whatever the first read gave. A token whose key the set read last
	// does not hold waits for the next read, so no stream of tokens, forged or
	// not, reads the set more often, and a sender told the set cannot be read
	// finds it read afresh once this much time has passed.
	ReadInterval = time.Minute
	// maxReadTime bounds one read of a key set, beside any timeout of the
	// client it is read through.
	maxReadTime = 10 * time.Second
)

// issuerKeys caches one issuer's key set. A key the set holds is used for
// keySetLifetime. A key it does not hold, or a stale one, reads the set again,
// at most once per ReadInterval. A read that fails is remembered for the same
// interval, and the keys of the last set read are used meanwhile.
type issuerKeys struct {
	issuer Issuer
	client *http.Client
	now    func() time.Time

	mu   sync.Mutex
	keys map[string]*rsa.PublicKey
	// fetched is when keys was read, and tried when the set was last asked
	// for. failure is why that read failed, nil when it gave a set.
	fetched time.Time
	tried   time.Time
	failure error
}

// key answers the key with this id, ErrKeySetUnavailable when the set cannot
// be read and no set read before holds the key, and ErrUnknownKeyID when the
// set read last holds no such key.
func (i *issuerKeys) key(ctx context.Context, id string) (*rsa.PublicKey, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	now := i.now()
	key, known := i.keys[id]
	if known && now.Sub(i.fetched) < keySetLifetime {
		return key, nil
	}
	if i.tried.IsZero() || now.Sub(i.tried) >= ReadInterval {
		i.read(ctx, now)
		key, known = i.keys[id]
	}
	switch {
	case known:
		return key, nil
	case i.failure != nil:
		return nil, i.failure
	}
	return nil, fmt.Errorf("%w: kid %q", ErrUnknownKeyID, id)
}

// read asks for the set once. It reads on after the request that asked for it
// has gone, so a sender that hangs up cannot make the set read as down.
func (i *issuerKeys) read(ctx context.Context, now time.Time) {
	i.tried = now
	bounded, cancel := context.WithTimeout(context.WithoutCancel(ctx), maxReadTime)
	defer cancel()
	keys, err := i.fetch(bounded)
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
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, i.issuer.JWKSURL, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrKeySetUnavailable, err)
	}
	response, err := i.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrKeySetUnavailable, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", ErrKeySetUnavailable, response.StatusCode)
	}
	var set keySet
	if err := json.NewDecoder(io.LimitReader(response.Body, maxJWKSBytes)).Decode(&set); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrKeySetUnavailable, err)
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
