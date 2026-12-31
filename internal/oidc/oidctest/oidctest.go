// Package oidctest is a stub OIDC issuer for tests: an RSA key, a JWKS endpoint
// and a signer. It imports nothing from package oidc, so oidc's own tests can
// use it.
package oidctest

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"hash/fnv"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

// KeyID is the stub's one key id.
const KeyID = "key-1"

// Issuer is a running stub. It holds its port for the test's life, so an
// issuer that fails is this stub answering otherwise, never a closed address
// another server may take.
type Issuer struct {
	t      testing.TB
	Key    *rsa.PrivateKey
	Server *httptest.Server
	hits   atomic.Int64
	answer atomic.Pointer[http.Handler]
}

// New starts a stub that closes with the test.
func New(t testing.TB) *Issuer {
	t.Helper()
	i := &Issuer{t: t, Key: NewKey(t)}
	i.Server = httptest.NewServer(i.handler())
	t.Cleanup(i.Server.Close)
	return i
}

func (i *Issuer) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i.hits.Add(1)
		if answer := i.answer.Load(); answer != nil {
			(*answer).ServeHTTP(w, r)
			return
		}
		WriteKeySet(w, map[string]*rsa.PublicKey{KeyID: &i.Key.PublicKey})
	})
}

// The paths of the stand-in for a GitHub Enterprise Server. GitHub documents
// the issuer and the discovery document. It names no path for the keys, so this
// one is made up, and only the document leads to it.
const (
	serverIssuer    = "/_services/token"
	serverDiscovery = serverIssuer + "/.well-known/openid-configuration"
	serverKeys      = serverIssuer + "/keys-of-this-server"
)

// NewServer starts a stand-in for the Actions issuer of a GitHub Enterprise
// Server: on https, with a certificate no public authority signed, and with its
// keys where its discovery document says. Nobody has compared it with a real
// server.
func NewServer(t testing.TB) *Issuer {
	t.Helper()
	i := &Issuer{t: t, Key: NewKey(t)}
	i.Answer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case serverDiscovery:
			WriteDiscovery(w, i.ServerIssuer(), i.ServerKeys())
		case serverKeys:
			WriteKeySet(w, map[string]*rsa.PublicKey{KeyID: &i.Key.PublicKey})
		default:
			http.NotFound(w, r)
		}
	}))
	i.Server = httptest.NewTLSServer(i.handler())
	t.Cleanup(i.Server.Close)
	return i
}

// ServerIssuer is the issuer the tokens of a NewServer state.
func (i *Issuer) ServerIssuer() string { return i.URL() + serverIssuer }

// ServerKeys is where a NewServer keeps its keys.
func (i *Issuer) ServerKeys() string { return i.URL() + serverKeys }

// WriteDiscovery answers an OpenID configuration.
func WriteDiscovery(w http.ResponseWriter, issuer, keys string) {
	_ = json.NewEncoder(w).Encode(map[string]string{"issuer": issuer, "jwks_uri": keys})
}

// Answer replaces what the key set endpoint answers, as an issuer that fails
// or rotates its keys would. Nil restores the stub's own key set.
func (i *Issuer) Answer(handler http.Handler) {
	if handler == nil {
		i.answer.Store(nil)
		return
	}
	i.answer.Store(&handler)
}

// WriteKeySet answers a key set that holds each key under its id.
func WriteKeySet(w http.ResponseWriter, keys map[string]*rsa.PublicKey) {
	entries := make([]map[string]string, 0, len(keys))
	for id, key := range keys {
		entries = append(entries, map[string]string{
			"kty": "RSA",
			"kid": id,
			"n":   base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"keys": entries})
}

// NewKey generates a 2048-bit key.
func NewKey(t testing.TB) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// URL is both the issuer and the JWKS address.
func (i *Issuer) URL() string {
	return i.Server.URL
}

// Hits counts JWKS fetches.
func (i *Issuer) Hits() int64 {
	return i.hits.Load()
}

// Token signs claims with the stub's key under its key id. GitHub and GitLab
// state the owner's and the repository's ids on every token, so the stub does
// too where the claims hold none: ID of the owner and of the repository's path,
// for claims that name a repository, GitHub's, or a project_path, GitLab's. A
// test of a token without them signs it with Sign.
func (i *Issuer) Token(claims map[string]any) string {
	i.t.Helper()
	return Sign(i.t, i.Key, map[string]any{"alg": "RS256", "kid": KeyID}, withIDs(claims))
}

// withIDs adds to a copy of claims each id the issuer of their kind states and
// they hold none of.
func withIDs(claims map[string]any) map[string]any {
	stated := maps.Clone(claims)
	add := func(claim, name string) {
		if _, held := stated[claim]; !held {
			stated[claim] = ID(name)
		}
	}
	if path, ok := claims["repository"].(string); ok {
		owner, _, _ := strings.Cut(path, "/")
		add("repository_owner_id", owner)
		add("repository_id", path)
	}
	if path, ok := claims["project_path"].(string); ok {
		namespace := path
		if last := strings.LastIndex(path, "/"); last >= 0 {
			namespace = path[:last]
		}
		add("namespace_id", namespace)
		add("project_id", path)
	}
	return stated
}

// ID is the number the stub states for an owner or a repository, read from its
// name in any case. One name keeps one number, as an account keeps its id.
func ID(name string) string {
	sum := fnv.New32a()
	sum.Write([]byte(strings.ToLower(name)))
	return strconv.FormatUint(uint64(sum.Sum32())+1, 10)
}

// Sign builds a token with any header and any key, for the refusal tests.
func Sign(t testing.TB, key *rsa.PrivateKey, header, claims map[string]any) string {
	t.Helper()
	encode := func(v any) string {
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return base64.RawURLEncoding.EncodeToString(data)
	}
	input := encode(header) + "." + encode(claims)
	digest := sha256.Sum256([]byte(input))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(signature)
}
