package oidc

import (
	"context"
	"crypto/rsa"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/oidc/oidctest"
)

// status answers a key set request with a status alone.
func status(code int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) })
}

// publishing answers a key set that holds these keys.
func publishing(keys map[string]*rsa.PublicKey) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { oidctest.WriteKeySet(w, keys) })
}

// clocked is a verifier of the stub on a clock the test moves.
func (s *stubIssuer) clocked(client *http.Client, clock *time.Time) *Verifier {
	return NewVerifier(testAudience, client, func() time.Time { return *clock }, s.issuer(GitHubActions))
}

// signedAs signs claims with key under the key id named.
func signedAs(t *testing.T, key *rsa.PrivateKey, id string, claims map[string]any) string {
	t.Helper()
	return oidctest.Sign(t, key, map[string]any{"alg": "RS256", "kid": id}, claims)
}

// TestAKeySetThatCannotBeReadIsToldApartFromAKeyItDoesNotHold sends a good
// token while the issuer's key set endpoint fails in each way it can, and
// each answers ErrKeySetUnavailable, which says nothing about the token. A key
// set read whole that does not hold the token's key id answers
// ErrUnknownKeyID, a token no key of the issuer's proves.
func TestAKeySetThatCannotBeReadIsToldApartFromAKeyItDoesNotHold(t *testing.T) {
	const bound = 200 * time.Millisecond
	for name, answer := range map[string]http.Handler{
		"down":    status(http.StatusServiceUnavailable),
		"failing": status(http.StatusInternalServerError),
		"moved":   status(http.StatusNotFound),
		"slow past its bound": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(10 * bound):
			}
		}),
		"dropping the connection": http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			connection, _, err := http.NewResponseController(w).Hijack()
			if err == nil {
				_ = connection.Close()
			}
		}),
		"answering a web page": http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html><body>Service unavailable</body></html>"))
		}),
		"answering JSON that is not a key set": http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"issuer":"https://token.actions.githubusercontent.com"}`))
		}),
	} {
		t.Run(name, func(t *testing.T) {
			s := newStubIssuer(t)
			s.Answer(answer)
			client := *s.Server.Client()
			client.Timeout = bound
			clock := testNow
			_, err := s.clocked(&client, &clock).Verify(context.Background(), s.Token(s.claims()))
			if !errors.Is(err, ErrKeySetUnavailable) || errors.Is(err, ErrUnknownKeyID) {
				t.Fatalf("got %v, want the key set unavailable", err)
			}
		})
	}
	t.Run("holding no such key id", func(t *testing.T) {
		s := newStubIssuer(t)
		s.Answer(publishing(map[string]*rsa.PublicKey{"another-key": &oidctest.NewKey(t).PublicKey}))
		_, err := s.verifier(GitHubActions).Verify(context.Background(), s.Token(s.claims()))
		if !errors.Is(err, ErrUnknownKeyID) || errors.Is(err, ErrKeySetUnavailable) {
			t.Fatalf("got %v, want an unknown key id", err)
		}
	})
}

// TestAKeySetThatCannotBeReadIsAskedForOncePerInterval sends a stream of
// tokens, good, forged and of unknown key ids, many at once, while the key set
// is down. The set is asked for once, and every token answers that it cannot
// be read. Once ReadInterval has passed the set is asked for again, and a good
// token verifies once it answers.
func TestAKeySetThatCannotBeReadIsAskedForOncePerInterval(t *testing.T) {
	s := newStubIssuer(t)
	s.Answer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(50 * time.Millisecond)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	clock := testNow
	v := s.clocked(s.Server.Client(), &clock)
	forger := oidctest.NewKey(t)
	tokens := []string{s.Token(s.claims()), signedAs(t, forger, oidctest.KeyID, s.claims())}
	for i := range 30 {
		tokens = append(tokens, signedAs(t, forger, fmt.Sprintf("forged-%d", i), s.claims()))
	}
	var wg sync.WaitGroup
	failures := make(chan error, len(tokens))
	for _, token := range tokens {
		wg.Go(func() {
			if _, err := v.Verify(context.Background(), token); !errors.Is(err, ErrKeySetUnavailable) {
				failures <- err
			}
		})
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Errorf("got %v, want the key set unavailable", err)
	}
	if got := s.Hits(); got != 1 {
		t.Fatalf("%d tokens read the key set %d times while it was down, want once", len(tokens), got)
	}

	s.Answer(nil)
	clock = clock.Add(ReadInterval - time.Second)
	if _, err := v.Verify(context.Background(), s.Token(s.claims())); !errors.Is(err, ErrKeySetUnavailable) || s.Hits() != 1 {
		t.Fatalf("inside the interval: %v after %d reads", err, s.Hits())
	}
	clock = clock.Add(time.Second)
	if _, err := v.Verify(context.Background(), s.Token(s.claims())); err != nil || s.Hits() != 2 {
		t.Fatalf("once the interval has passed: %v after %d reads", err, s.Hits())
	}
}

// TestAKeyRotatedInVerifiesOnceTheSetIsReadAgain publishes a second key after
// the set was read. A token of the new key answers ErrUnknownKeyID until
// ReadInterval has passed since that read, and verifies from then on. A key
// rotated out stops verifying once the set that left it out is read.
func TestAKeyRotatedInVerifiesOnceTheSetIsReadAgain(t *testing.T) {
	s := newStubIssuer(t)
	clock := testNow
	v := s.clocked(s.Server.Client(), &clock)
	if _, err := v.Verify(context.Background(), s.Token(s.claims())); err != nil {
		t.Fatal(err)
	}
	next := oidctest.NewKey(t)
	s.Answer(publishing(map[string]*rsa.PublicKey{oidctest.KeyID: &s.Key.PublicKey, "key-2": &next.PublicKey}))
	at := func(offset time.Duration, key *rsa.PrivateKey, id string) error {
		clock = testNow.Add(offset)
		claims := s.claims()
		claims["exp"] = clock.Add(5 * time.Minute).Unix()
		_, err := v.Verify(context.Background(), signedAs(t, key, id, claims))
		return err
	}
	if err := at(30*time.Second, next, "key-2"); !errors.Is(err, ErrUnknownKeyID) || s.Hits() != 1 {
		t.Fatalf("a new key inside the interval: %v after %d reads", err, s.Hits())
	}
	if err := at(ReadInterval, next, "key-2"); err != nil || s.Hits() != 2 {
		t.Fatalf("a new key once the interval has passed: %v after %d reads", err, s.Hits())
	}
	s.Answer(publishing(map[string]*rsa.PublicKey{"key-2": &next.PublicKey}))
	if err := at(ReadInterval+keySetLifetime, s.Key, oidctest.KeyID); !errors.Is(err, ErrUnknownKeyID) || s.Hits() != 3 {
		t.Fatalf("a key rotated out: %v after %d reads", err, s.Hits())
	}
}

// TestASenderThatHangsUpCannotMakeTheKeySetReadAsDown asks for the set under
// a request that has gone already. The read goes on, so the next sender's
// token verifies from that set, with no second read.
func TestASenderThatHangsUpCannotMakeTheKeySetReadAsDown(t *testing.T) {
	s := newStubIssuer(t)
	clock := testNow
	v := s.clocked(s.Server.Client(), &clock)
	gone, hangUp := context.WithCancel(context.Background())
	hangUp()
	forged := signedAs(t, oidctest.NewKey(t), "forged", s.claims())
	if _, err := v.Verify(gone, forged); !errors.Is(err, ErrUnknownKeyID) {
		t.Fatalf("a sender that hung up: %v", err)
	}
	if _, err := v.Verify(context.Background(), s.Token(s.claims())); err != nil || s.Hits() != 1 {
		t.Fatalf("the next sender: %v after %d reads", err, s.Hits())
	}
}

// TestAKeyReadOnceStopsVerifyingAtItsMaximumAge reads the set once, then
// takes it down. A token of the key read keeps verifying while the set
// cannot be read, until maxKeyAge has passed since that read, and from then
// on answers that the set cannot be read.
func TestAKeyReadOnceStopsVerifyingAtItsMaximumAge(t *testing.T) {
	s := newStubIssuer(t)
	clock := testNow
	v := s.clocked(s.Server.Client(), &clock)
	at := func(offset time.Duration) error {
		clock = testNow.Add(offset)
		claims := s.claims()
		claims["exp"] = clock.Add(5 * time.Minute).Unix()
		_, err := v.Verify(context.Background(), s.Token(claims))
		return err
	}
	if err := at(0); err != nil {
		t.Fatal(err)
	}
	s.Answer(status(http.StatusServiceUnavailable))
	if err := at(2 * keySetLifetime); err != nil {
		t.Fatalf("a key read %s ago, with the set down: %v", 2*keySetLifetime, err)
	}
	if err := at(maxKeyAge - time.Second); err != nil {
		t.Fatalf("a key read a second inside its maximum age: %v", err)
	}
	if err := at(maxKeyAge); !errors.Is(err, ErrKeySetUnavailable) {
		t.Fatalf("a key read %s ago, with the set down: %v", maxKeyAge, err)
	}
	s.Answer(nil)
	if err := at(maxKeyAge + ReadInterval); err != nil {
		t.Fatalf("once the set answers again: %v", err)
	}
}

// TestATokenOfAFreshKeyDoesNotWaitForARead holds a read of the set open, one
// that a token of an unknown key id started. A token of a key the last read
// gave verifies meanwhile, without waiting for the read to end.
func TestATokenOfAFreshKeyDoesNotWaitForARead(t *testing.T) {
	s := newStubIssuer(t)
	clock := testNow
	v := s.clocked(s.Server.Client(), &clock)
	if _, err := v.Verify(context.Background(), s.Token(s.claims())); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	asked := make(chan struct{}, 1)
	s.Answer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- struct{}{}
		select {
		case <-release:
		case <-r.Context().Done():
		}
		oidctest.WriteKeySet(w, map[string]*rsa.PublicKey{oidctest.KeyID: &s.Key.PublicKey})
	}))
	defer close(release)
	clock = clock.Add(ReadInterval)
	forged := signedAs(t, oidctest.NewKey(t), "unknown", s.claims())
	go func() { _, _ = v.Verify(context.Background(), forged) }()
	<-asked
	verified := make(chan error, 1)
	go func() {
		_, err := v.Verify(context.Background(), s.Token(s.claims()))
		verified <- err
	}()
	select {
	case err := <-verified:
		if err != nil {
			t.Fatalf("a token of a fresh key: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a token of a fresh key waited for the read of the set")
	}
}
