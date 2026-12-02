package server

import (
	"context"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"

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
		s.Logger.Warn("issuer's key set cannot be read", "error", err)
		return caller{}, keysUnavailable()
	}
	if err != nil {
		s.Logger.Info("token refused", "reason", refusalReason(err))
		return caller{}, invalidToken()
	}
	tenant, err := s.Ledger.TenantForOwner(ctx, identity.Host, identity.Owner)
	if errors.Is(err, store.ErrNotFound) {
		return caller{}, refuse(http.StatusForbidden, codeNoTenant, "No tenant holds this repository's owner.")
	}
	if err != nil {
		return caller{}, err
	}
	return caller{tenant: tenant, identity: &identity}, nil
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
