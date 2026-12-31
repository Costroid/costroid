package server

import (
	"context"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/egress"
	"github.com/Costroid/costroid/internal/oidc"
	"github.com/Costroid/costroid/internal/store"
)

const pseudonymInfo = "costroid user pseudonym v1"

// caller is who a request proved to be. A nil identity means the tenant is
// known and the run is not.
type caller struct {
	tenant   store.TenantID
	identity *oidc.Identity
}

func (s *Server) authenticate(r *http.Request) (caller, error) {
	scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return caller{}, invalidToken()
	}
	if strings.HasPrefix(token, store.KeyPrefix) {
		return s.authenticateKey(r.Context(), token)
	}
	return s.authenticateToken(r.Context(), token)
}

func invalidToken() *refusal {
	return refuse(http.StatusUnauthorized, codeAuth, "The token is absent, expired or not valid for this service.")
}

// keySetLine says why an issuer's key set cannot be read, and names the cure
// where the service does not know the authority that signed the certificate.
func keySetLine(err error) []any {
	line := []any{"error", err}
	if egress.UnknownAuthority(err) {
		line = append(line, "next", "the service does not trust this certificate: put your company's certificate in a directory and name it in SSL_CERT_DIR, as "+cli.Documentation+"/serve#a-certificate-of-your-own shows")
	}
	return line
}

// offTheList names a host the operator configured, or one a listed host
// redirected to. A sender supplies neither.
func offTheList(host string) *refusal {
	return refuse(http.StatusServiceUnavailable, codeEgress,
		"The egress allowlist does not hold "+host+", where this token's issuer keeps its signing keys. The operator adds it with "+egress.Flag+".")
}

// keysUnavailable answers a token whose issuer's key set cannot be read. It
// says nothing about the token: the same token can verify once the set is
// read again, which Retry-After waits for.
func keysUnavailable() *refusal {
	refused := refuse(http.StatusServiceUnavailable, codeKeysUnavailable, fmt.Sprintf(
		"The service cannot read the signing keys of this token's issuer, so it cannot check the token now. Send the same request again in %d seconds.",
		int(oidc.ReadInterval.Seconds())))
	refused.retryAfter = oidc.ReadInterval
	return refused
}

func (s *Server) authenticateKey(ctx context.Context, key string) (caller, error) {
	tenant, err := s.Ledger.TenantForKey(ctx, store.KeyDigest(key))
	if errors.Is(err, store.ErrNotFound) {
		return caller{}, invalidToken()
	}
	if err != nil {
		return caller{}, err
	}
	return caller{tenant: tenant}, nil
}

func (s *Server) authenticateToken(ctx context.Context, token string) (caller, error) {
	identity, err := s.Verifier.Verify(ctx, token)
	var blocked *egress.RefusedError
	if errors.As(err, &blocked) {
		s.Logger.Warn("issuer off the egress allowlist", "host", blocked.Host)
		return caller{}, offTheList(blocked.Host)
	}
	if errors.Is(err, oidc.ErrKeySetUnavailable) {
		s.Logger.Warn("issuer's key set cannot be read", keySetLine(err)...)
		return caller{}, keysUnavailable()
	}
	if err != nil {
		s.Logger.Info("token refused", "reason", refusalReason(err))
		return caller{}, invalidToken()
	}
	owner := store.Owner{Host: identity.Host, ID: identity.OwnerID, Name: identity.Namespace, Login: identity.Owner,
		Carry:      s.CarriedLogins[store.LoginKey(identity.Host, identity.Owner)],
		Repository: store.Repo{Name: identity.Repository, ID: identity.RepositoryID}}
	admission, err := s.Ledger.TenantForOwnerID(ctx, owner)
	var held *store.LoginHeldError
	switch {
	case errors.Is(err, store.ErrNotFound):
		s.logUnbound(identity)
		return caller{}, notBound()
	case errors.Is(err, store.ErrLoginNotStated):
		s.logNotStated(identity)
		return caller{}, notBound()
	case errors.As(err, &held):
		s.logHeld(identity, held)
		return caller{}, notBound()
	case err != nil:
		return caller{}, err
	}
	s.logAdmitted(identity, admission)
	return caller{tenant: admission.Tenant, identity: &identity}, nil
}

// notBound answers a token of an owner no binding holds. It says the same
// whether a binding of its login holds another owner's id, so a sender who
// took a login learns nothing of the ledger; the log tells the cases apart.
func notBound() *refusal {
	return refuse(http.StatusForbidden, codeNoTenant, "No tenant holds this repository's owner.")
}

// ownerLines keeps the request-time lines about owners to one a key an hour,
// and keeps at most maxOwnerLines keys, so a flood of tokens cannot fill the
// log. first holds each binding a token was admitted under since start.
type ownerLines struct {
	mu      sync.Mutex
	written map[string]time.Time
	first   map[string]bool
}

const (
	ownerLineInterval = time.Hour
	maxOwnerLines     = 1024
)

func newOwnerLines() *ownerLines {
	return &ownerLines{written: map[string]time.Time{}, first: map[string]bool{}}
}

// due reports whether the line for key is due at now, and notes it written.
func (o *ownerLines) due(key string, now time.Time) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if last, ok := o.written[key]; ok && now.Sub(last) < ownerLineInterval {
		return false
	}
	if len(o.written) >= maxOwnerLines {
		maps.DeleteFunc(o.written, func(_ string, at time.Time) bool { return now.Sub(at) >= ownerLineInterval })
		if len(o.written) >= maxOwnerLines {
			return false
		}
	}
	o.written[key] = now
	return true
}

// firstSinceStart reports whether binding admits its first token since start,
// and notes it admitted.
func (o *ownerLines) firstSinceStart(binding string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.first[binding] {
		return false
	}
	o.first[binding] = true
	return true
}

func (s *Server) logUnbound(identity oidc.Identity) {
	if !s.owners.due("unbound "+store.BindingKey(identity.Host, identity.OwnerID), s.Now()) {
		return
	}
	s.Logger.Warn("token of an unbound owner", "host", identity.Host, "owner_id", identity.OwnerID,
		"owner", identity.Namespace, "note", "bind this id only if the owner is yours")
}

func (s *Server) logNotStated(identity oidc.Identity) {
	binding := store.LoginKey(identity.Host, identity.Owner)
	if !s.owners.due("not stated "+binding+" "+identity.OwnerID, s.Now()) {
		return
	}
	s.Logger.Warn("token of a login the command line does not state", "host", identity.Host, "login", identity.Namespace,
		"owner_id", identity.OwnerID, "binding", binding,
		"note", "the ledger holds this binding by login, which is carried over only while the command line states it; state it if the owner is yours")
}

func (s *Server) logHeld(identity oidc.Identity, held *store.LoginHeldError) {
	if !s.owners.due("held "+held.Binding+" "+identity.OwnerID, s.Now()) {
		return
	}
	attributes := []any{"host", identity.Host, "login", identity.Namespace, "owner_id", identity.OwnerID}
	if held.HeldID != "" {
		attributes = append(attributes, "bound_owner_id", held.HeldID)
	}
	attributes = append(attributes, "note", "the login has changed hands; do not bind this id unless the owner is yours")
	s.Logger.Error("token of a bound login with another owner id", attributes...)
}

func (s *Server) logAdmitted(identity oidc.Identity, admission store.Admission) {
	binding := bindingFlag(identity.Kind, identity.Host, identity.OwnerID)
	if admission.Pinned != "" {
		s.Logger.Warn("binding by login, carried by its owner id", "binding", admission.Pinned, "name", identity.Namespace,
			"owner_id", identity.OwnerID, "repository", identity.Repository, "replace_with", binding)
	}
	if s.owners.firstSinceStart(binding) {
		s.Logger.Info("binding's first token since start", "binding", binding, "login", identity.Namespace)
	}
}

// bindingFlag is the --bind value of an owner's id on a host, github-owner or
// gitlab-namespace. It names the host unless that is github.com or gitlab.com.
func bindingFlag(kind oidc.Kind, host, id string) string {
	prefix, usual := kindGitLabNamespace, gitlabHost
	if kind == oidc.GitHubActions {
		prefix, usual = kindGitHubOwner, githubHost
	}
	if host == usual {
		return prefix + ":" + id
	}
	return prefix + ":" + id + "@" + host
}

// refusalReason names a verification failure for the log, and never echoes
// the token or anything inside it.
func refusalReason(err error) string {
	for _, known := range []error{
		oidc.ErrMalformed, oidc.ErrAlgorithm, oidc.ErrIssuer, oidc.ErrUnknownKeyID, oidc.ErrSignature,
		oidc.ErrAudience, oidc.ErrExpired, oidc.ErrNotYetValid, oidc.ErrClaims,
	} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return "oidc: unknown"
}

// pseudonym replaces an address with a per-tenant HMAC. Two tenants get
// unrelated values for one address, and the key is never stored.
func (s *Server) pseudonym(tenant store.TenantID, email string) (string, error) {
	key, err := hkdf.Key(sha256.New, s.PseudonymKey, []byte(tenant.String()), pseudonymInfo, sha256.Size)
	if err != nil {
		return "", fmt.Errorf("server: derive pseudonym key: %w", err)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(strings.ToLower(strings.TrimSpace(email))))
	return "hmac:" + hex.EncodeToString(mac.Sum(nil)), nil
}
