// Package server is the ingest service behind costroid serve: the result-stream
// and OTLP paths, pricing against the pinned catalog, and the per-PR view.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/oidc"
	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/store"
)

const (
	// maxBodyBytes caps a request before and after decompression.
	maxBodyBytes = 32 << 20
	maxRowBytes  = 64 << 10
	// maxTextColumn is the row contract's limit on a text column.
	maxTextColumn = 512
)

// Ledger is what the service needs from the store.
type Ledger interface {
	// TenantForOwnerID resolves a CI token's owner by its id, and carries a
	// binding by login over to that id at its first token.
	TenantForOwnerID(ctx context.Context, owner store.Owner) (store.Admission, error)
	TenantForKey(ctx context.Context, keySHA256 string) (store.TenantID, error)
	Ingest(ctx context.Context, tenant store.TenantID, batch store.Batch) (store.Receipt, error)
	// PullRequest reads a pull request's lines of the repository, as
	// store.Repo says which: under a CI token, every name its id has carried,
	// leaving out what another repository's id stated; under an ingest key,
	// its name alone.
	PullRequest(ctx context.Context, tenant store.TenantID, repo store.Repo, pr string) ([]store.Line, error)
	// PullRequestsSpend reads what the rows of every pull request of the
	// repository cost from from, until until.
	PullRequestsSpend(ctx context.Context, tenant store.TenantID, repo store.Repo, from, until time.Time) (store.PullRequestsSpend, error)
	Attest(ctx context.Context, tenant store.TenantID, minted store.MintedCredential) error
	MintedCredentials(ctx context.Context, tenant store.TenantID, keys []string) (map[string]store.MintedCredential, error)
}

// SpendLedger keeps what costroid gateway close attests: the gateway's own
// count of a minted key's spend, in USD. The count is the gateway's, so it
// stands as a budget's evidence where the token counts on the rows cannot.
type SpendLedger interface {
	// AttestSpend records a key's USD spend once. The key must be attested as
	// minted for the run named, or store.ErrNotMinted says it is not. A key
	// holds one figure: the same string again, from any attesting run,
	// changes nothing, and another string answers store.ErrSpendHeld. An
	// attesting run and attempt writes one figure, so its figure for another
	// key that holds none answers store.ErrAttestingRunUsed. A figure is never
	// replaced, so the larger of two is never kept.
	AttestSpend(ctx context.Context, tenant store.TenantID, attested store.AttestedSpend) error
	// GatewaySpend reads the pull request's measured spend. USD adds up, each
	// key once, the spend a protected run attested for every key the pull
	// request's budget-eligible rows name, minted for the row's own run, with
	// credential_basis minted, and for every key an attesting run named the
	// pull request for, whether a row of it arrived or not. Rows counts the
	// eligible rows on the first kind of key, and is 0 while a key of the
	// second kind holds no spend. It reads the repository as PullRequest does.
	GatewaySpend(ctx context.Context, tenant store.TenantID, repo store.Repo, pr string) (rows int64, usd decimal.Decimal, err error)
}

// TokenVerifier checks a CI OIDC token.
type TokenVerifier interface {
	Verify(ctx context.Context, token string) (oidc.Identity, error)
}

// Config wires a Server.
type Config struct {
	Ledger   Ledger
	Verifier TokenVerifier
	Catalog  *catalog.Catalog
	// PseudonymKey is the master key the per-tenant HMAC keys derive from.
	PseudonymKey []byte
	// GatewayEnvironment is the GitHub environment whose jobs may attest a
	// minted credential, when a run of a protected branch that workflow_run
	// started runs them. Empty trusts none, and then no row reads exact.
	GatewayEnvironment string
	// Spend keeps the gateway's attested spend. Nil, the service refuses a
	// spend attestation and treats every token-verified spend as agent counts.
	Spend SpendLedger
	// App serves POST /webhooks/github. Nil, the route is not served.
	App *GitHubApp
	// CarriedLogins holds the bindings by login the command line states, by
	// store.LoginKey. Only a token of one of them may carry its binding over
	// to the token's owner id; every other token is found by its id alone.
	CarriedLogins map[string]bool
	Now           func() time.Time
	Logger        *slog.Logger
}

// Server handles ingest and the view.
type Server struct {
	Config
	webhook *scm.Webhook
	queue   *scm.Queue
	owners  *ownerLines
}

// New returns the service. Now and Logger default to the real clock and the
// default logger.
func New(config Config) *Server {
	if config.Now == nil {
		config.Now = time.Now
	}
	if config.Logger == nil {
		config.Logger = slog.Default()
	}
	server := &Server{Config: config, owners: newOwnerLines()}
	if config.App != nil {
		server.webhook, server.queue = newWebhook(config)
	}
	return server
}

// Handler returns the service's routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("POST /v1/rows", s.handleRows)
	mux.HandleFunc("POST /v1/credentials", s.handleCredentials)
	mux.HandleFunc("POST /v1/credentials/{key}/spend", s.handleSpend)
	mux.HandleFunc("POST /otlp/v1/traces", s.handleTraces)
	mux.HandleFunc("POST /otlp/v1/logs", s.handleLogs)
	mux.HandleFunc("POST /otlp/v1/metrics", s.handleMetrics)
	mux.HandleFunc("GET /v1/pulls/{pr}", s.handlePullRequest)
	mux.HandleFunc("POST /v1/pulls/{pr}/verdict", s.handleVerdict)
	if s.webhook != nil {
		mux.Handle("POST "+webhookPath, s.webhook)
	}
	return mux
}

// refusal is a typed answer. The code is the contract, the message is for
// people, and neither carries a value the sender supplied.
type refusal struct {
	status  int
	code    string
	message string
	// retryAfter, when set, is sent as Retry-After in whole seconds.
	retryAfter time.Duration
}

func (r *refusal) Error() string {
	return r.code + ": " + r.message
}

func refuse(status int, code, message string) *refusal {
	return &refusal{status: status, code: code, message: message}
}

// Refusal codes.
const (
	codeAuth         = "AUTH_TOKEN_INVALID"
	codeNoTenant     = "TENANT_NOT_BOUND"
	codeJoinKey      = "JOIN_KEY_MISMATCH"
	codeAttestation  = "ATTESTATION_FORBIDDEN"
	codeInvalidRow   = "ROW_INVALID"
	codeUnknownPrice = "PROVIDER_UNKNOWN"
	codeBodyTooLarge = "BODY_TOO_LARGE"
	codeMalformed    = "BODY_MALFORMED"
	codeWrongRepo    = "REPOSITORY_FORBIDDEN"
	codeBadQuery     = "QUERY_INVALID"
	codeEgress       = "EGRESS_REFUSED"
	// codeKeysUnavailable answers a token whose issuer's key set cannot be
	// read, beside EGRESS_REFUSED, on every path that takes a CI token.
	codeKeysUnavailable = "ISSUER_KEYS_UNAVAILABLE"
	codeNoSpend         = "SPEND_NOT_KEPT"
	codeInternal        = "INTERNAL"
)

const (
	contentTypeHeader = "Content-Type"
	jsonType          = "application/json"
)

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set(contentTypeHeader, jsonType)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// fail answers a refusal, or a bare INTERNAL for anything unplanned, which is
// logged here and never sent.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var typed *refusal
	if !errors.As(err, &typed) {
		s.Logger.Error("request failed", "path", r.URL.Path, "error", err)
		typed = refuse(http.StatusInternalServerError, codeInternal, "The request could not be completed.")
	}
	if typed.retryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(typed.retryAfter.Seconds())))
	}
	writeJSON(w, typed.status, map[string]any{"error": map[string]string{"code": typed.code, "message": typed.message}})
}
