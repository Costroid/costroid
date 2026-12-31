package oidc

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/oidc/oidctest"
)

const testServer = "github.example.com"

// besideAServer verifies tokens of github.com, played by s, and of a server.
func besideAServer(s *stubIssuer, server *oidctest.Issuer) *Verifier {
	return NewVerifier(testAudience, server.Server.Client(), func() time.Time { return testNow },
		s.issuer(GitHubActions), GitHubAt(testServer, server.ServerIssuer()))
}

func TestAServersKeysAreReadWhereItsDiscoveryDocumentSays(t *testing.T) {
	server := oidctest.NewServer(t)
	got, err := besideAServer(newStubIssuer(t), server).Verify(context.Background(), server.Token(githubClaimsOf(server.ServerIssuer())))
	if err != nil {
		t.Fatal(err)
	}
	if got.Host != testServer || got.Repository != testServer+"/acme/widgets" || got.OwnerID != "7204411" || got.Kind != GitHubActions {
		t.Fatalf("got %+v", got)
	}
}

func TestAnIssuerOfItsOwnIsReadAtTheDocumentBelowIt(t *testing.T) {
	for issuer, want := range map[string]string{
		"https://github.example.com" + ServerIssuerPath: "https://github.example.com/_services/token/.well-known/openid-configuration",
		"https://token.actions.acme.ghe.com":            "https://token.actions.acme.ghe.com/.well-known/openid-configuration",
		"https://token.actions.acme.ghe.com/":           "https://token.actions.acme.ghe.com/.well-known/openid-configuration",
	} {
		if got := GitHubAt(testServer, issuer); got.DiscoveryURL != want || got.URL != issuer || got.JWKSURL != "" {
			t.Errorf("%s: %+v", issuer, got)
		}
	}
}

// TestNeitherGitHubSignsForTheOther signs a token of each issuer with the
// other's key, under the one key id both use.
func TestNeitherGitHubSignsForTheOther(t *testing.T) {
	public, server := newStubIssuer(t), oidctest.NewServer(t)
	verifier := besideAServer(public, server)
	for name, token := range map[string]string{
		"the server's key under github.com's issuer": server.Token(githubClaimsOf(public.URL())),
		"github.com's key under the server's issuer": public.Token(githubClaimsOf(server.ServerIssuer())),
	} {
		if _, err := verifier.Verify(context.Background(), token); !errors.Is(err, ErrSignature) {
			t.Errorf("%s: %v", name, err)
		}
	}
	unnamed := NewVerifier(testAudience, server.Server.Client(), func() time.Time { return testNow }, public.issuer(GitHubActions))
	if _, err := unnamed.Verify(context.Background(), server.Token(githubClaimsOf(server.ServerIssuer()))); !errors.Is(err, ErrIssuer) {
		t.Errorf("a server no flag names: %v", err)
	}
}

func TestADiscoveryDocumentThatDoesNotLeadToTheKeysIsRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		answer func(server *oidctest.Issuer, w http.ResponseWriter)
		says   string
	}{
		"another issuer's": {func(server *oidctest.Issuer, w http.ResponseWriter) {
			oidctest.WriteDiscovery(w, "https://other.example.com", server.ServerKeys())
		}, `is of the issuer "https://other.example.com"`},
		"keys on http": {func(server *oidctest.Issuer, w http.ResponseWriter) {
			oidctest.WriteDiscovery(w, server.ServerIssuer(), strings.Replace(server.ServerKeys(), "https:", "http:", 1))
		}, "not an https:// address"},
		"another port": {func(server *oidctest.Issuer, w http.ResponseWriter) {
			oidctest.WriteDiscovery(w, server.ServerIssuer(), "https://127.0.0.1:1/keys")
		}, "another port of the issuer's own host"},
		"a redirect off https": {func(_ *oidctest.Issuer, w http.ResponseWriter) {
			w.Header().Set("Location", "http://127.0.0.1:1/openid-configuration")
			w.WriteHeader(http.StatusFound)
		}, "leaves https"},
		"no keys": {func(server *oidctest.Issuer, w http.ResponseWriter) {
			oidctest.WriteDiscovery(w, server.ServerIssuer(), "")
		}, "not an https:// address"},
		"a page":      {func(_ *oidctest.Issuer, w http.ResponseWriter) { _, _ = w.Write([]byte("<html>Sign in</html>")) }, "invalid character"},
		"no document": {func(_ *oidctest.Issuer, w http.ResponseWriter) { w.WriteHeader(http.StatusNotFound) }, "openid-configuration answered status 404"},
	} {
		t.Run(name, func(t *testing.T) {
			server := oidctest.NewServer(t)
			token := server.Token(githubClaimsOf(server.ServerIssuer()))
			server.Answer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { tc.answer(server, w) }))
			_, err := besideAServer(newStubIssuer(t), server).Verify(context.Background(), token)
			if !errors.Is(err, ErrKeySetUnavailable) || !strings.Contains(err.Error(), tc.says) {
				t.Fatalf("got %v, want %q", err, tc.says)
			}
			if hits := server.Hits(); hits != 1 {
				t.Errorf("%d requests: the document alone may be read", hits)
			}
		})
	}
}

// TestAStreamOfUnknownKeysAsksAServerOncePerInterval counts two requests for
// one read, the document and the keys, however many tokens name a key the
// server does not hold.
func TestAStreamOfUnknownKeysAsksAServerOncePerInterval(t *testing.T) {
	server := oidctest.NewServer(t)
	now := testNow
	verifier := NewVerifier(testAudience, server.Server.Client(), func() time.Time { return now }, GitHubAt(testServer, server.ServerIssuer()))
	claims := githubClaimsOf(server.ServerIssuer())
	for minute := range 2 {
		for i := range 20 {
			token := oidctest.Sign(t, server.Key, map[string]any{"alg": "RS256", "kid": fmt.Sprintf("made-up-%d", i)}, claims)
			if _, err := verifier.Verify(context.Background(), token); !errors.Is(err, ErrUnknownKeyID) {
				t.Fatal(err)
			}
		}
		if hits := server.Hits(); hits != int64(2*(minute+1)) {
			t.Fatalf("%d requests after %d reads", hits, minute+1)
		}
		now = now.Add(ReadInterval)
	}
}

func TestTheAllowlistNeedsTheHostOfAServersDocument(t *testing.T) {
	if got := GitHubAt(testServer, "https://keys.example.com:8443/token").KeySetHost(); got != "keys.example.com" {
		t.Fatalf("got %q", got)
	}
}
