package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/gateway"
	"github.com/Costroid/costroid/internal/oidc"
	"github.com/Costroid/costroid/internal/oidc/oidctest"
)

// keysUnavailableMessage is the whole sentence of the answer to a token whose
// issuer's key set cannot be read. It says nothing about the token.
const keysUnavailableMessage = "The service cannot read the signing keys of this token's issuer, so it cannot check the token now. Send the same request again in 60 seconds."

// onAClock gives w's service a verifier of w's issuer on a clock the test
// moves.
func onAClock(w *world, clock *time.Time) {
	w.server.Verifier = oidc.NewVerifier(audience, w.issuer.Server.Client(), func() time.Time { return *clock },
		oidc.Issuer{Kind: oidc.GitHubActions, URL: w.issuer.URL(), JWKSURL: w.issuer.URL() + "/keys", Host: "github.com"})
}

func message(t *testing.T, got answer) string {
	t.Helper()
	var refusal struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(got.body, &refusal); err != nil {
		t.Fatalf("status %d, body %s", got.status, got.body)
	}
	return refusal.Error.Message
}

// TestAKeySetThatCannotBeReadAnswersEachPathWithARetry sends a good token to
// each path that takes one while its issuer's key set answers 503. Each
// answers 503 ISSUER_KEYS_UNAVAILABLE with Retry-After: 60 and a sentence that
// says nothing about the token, stores nothing, and the set is asked for
// once. Once a minute has passed and the issuer answers, the same token is
// taken.
func TestAKeySetThatCannotBeReadAnswersEachPathWithARetry(t *testing.T) {
	w := spendWorld(t, true)
	clock := testNow
	onAClock(w, &clock)
	w.issuer.Answer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(http.StatusServiceUnavailable) }))
	token := w.protectedToken(closeRun, nil)
	keyID := gateway.KeyID(fixturesKey)
	attestation, err := json.Marshal(fixturesRun(gateway.KeyID("sk-a-key-of-its-own")))
	if err != nil {
		t.Fatal(err)
	}
	spend, err := json.Marshal(fixturesSpend("0.5"))
	if err != nil {
		t.Fatal(err)
	}
	for _, request := range []struct {
		method, path string
		body         []byte
	}{
		{http.MethodPost, "/v1/rows", lines(t, row("req-1", focus.Output, 100))},
		{http.MethodPost, "/v1/credentials", attestation},
		{http.MethodPost, "/v1/credentials/" + keyID + "/spend", spend},
		{http.MethodPost, "/otlp/v1/logs", []byte(`{}`)},
		{http.MethodPost, "/otlp/v1/traces", []byte(`{}`)},
		{http.MethodPost, "/otlp/v1/metrics", []byte(`{}`)},
		{http.MethodGet, "/v1/pulls/" + acmePull + "?repo=" + acmeRepo, nil},
		{http.MethodPost, "/v1/pulls/" + acmePull + "/verdict?repo=" + acmeRepo, verdictBody(t, prBudget, nil)},
	} {
		got := w.send(request.method, request.path, token, jsonType, request.body)
		if got.status != http.StatusServiceUnavailable || got.code(t) != codeKeysUnavailable || got.header.Get("Retry-After") != "60" ||
			message(t, got) != keysUnavailableMessage {
			t.Errorf("%s %s: %d, Retry-After %q: %s", request.method, request.path, got.status, got.header.Get("Retry-After"), got.body)
		}
	}
	ledger, _ := w.server.Spend.(*spendLedger)
	if len(ledger.rows) != 0 || len(ledger.spend) != 0 || len(ledger.minted[tenantID(t, tenantA)]) != 1 {
		t.Fatalf("a request was stored while the key set could not be read: %d rows, %d spends, %d attestations",
			len(ledger.rows), len(ledger.spend), len(ledger.minted[tenantID(t, tenantA)]))
	}
	if hits := w.issuer.Hits(); hits != 1 {
		t.Fatalf("eight requests read the key set %d times, want once", hits)
	}

	w.issuer.Answer(nil)
	clock = clock.Add(oidc.ReadInterval)
	w.rows(w.token(), lines(t, row("req-1", focus.Output, 100))).want(t, http.StatusOK)
	w.attestSpend(token, keyID, fixturesSpend("0.5")).want(t, http.StatusNoContent)
}

// TestATokenOfAKeyTheSetDoesNotHoldAnswersAsABadToken sends a stream of
// tokens of key ids the issuer's key set does not hold, among good tokens.
// Each forged token answers 401 AUTH_TOKEN_INVALID with no Retry-After, each
// good one is taken, and the set is read once.
func TestATokenOfAKeyTheSetDoesNotHoldAnswersAsABadToken(t *testing.T) {
	w, _ := memoryWorld(t)
	forger := oidctest.NewKey(t)
	for i := range 20 {
		forged := oidctest.Sign(t, forger, map[string]any{"alg": "RS256", "kid": fmt.Sprintf("forged-%d", i)}, w.claims())
		got := w.rows(forged, lines(t, row(fmt.Sprintf("req-%d", i), focus.Output, 100)))
		if got.status != http.StatusUnauthorized || got.code(t) != codeAuth || got.header.Get("Retry-After") != "" {
			t.Fatalf("a token of a key id the set does not hold: %d, Retry-After %q: %s", got.status, got.header.Get("Retry-After"), got.body)
		}
		w.rows(w.token(), lines(t, row(fmt.Sprintf("req-%d", i), focus.Output, 100))).want(t, http.StatusOK)
	}
	if hits := w.issuer.Hits(); hits != 1 {
		t.Fatalf("forty tokens read the key set %d times, want once", hits)
	}
}
