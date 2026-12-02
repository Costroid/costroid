package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/gateway"
)

// TestASpendFromTheRunThatAttestedTheKeyIsRefused sends the key's figure under
// the token of the run that attested the key, in its attempt and in a later
// one, as a leaked attestation token would inside its 300 seconds. Each is
// refused with CREDENTIAL_SPEND_FROM_ATTESTING_RUN and stores nothing, so the
// closing run's own figure is then taken. It runs on the memory ledger and on
// Postgres.
func TestASpendFromTheRunThatAttestedTheKeyIsRefused(t *testing.T) {
	t.Run("in memory", func(t *testing.T) {
		spendFromTheAttestingRunIsRefused(t, spendWorld(t, true))
	})
	t.Run("on Postgres", func(t *testing.T) {
		spendFromTheAttestingRunIsRefused(t, postgresSpendWorld(t))
	})
}

func spendFromTheAttestingRunIsRefused(t *testing.T, w *world) {
	keyID := gateway.KeyID(fixturesKey)
	sentence := "Run " + fixturesMintRun + " attested this key, so it states no spend of it. A key's spend comes from the closing run, a run of its own."
	for name, token := range map[string]string{
		"the attesting run and attempt": w.protectedToken(fixturesMintRun, nil),
		"a later attempt of the attesting run": w.protectedToken(fixturesMintRun, func(claims map[string]any) {
			claims["run_attempt"] = "2"
		}),
	} {
		got := w.attestSpend(token, keyID, fixturesSpend("9.5"))
		if got.status != http.StatusForbidden || got.code(t) != codeSpendFromAttestingRun || !strings.Contains(string(got.body), sentence) {
			t.Errorf("%s: %d %s", name, got.status, got.body)
		}
	}
	w.attestSpend(w.closeToken(), keyID, fixturesSpend("0.5")).want(t, http.StatusNoContent)
	w.attestSpend(w.closeToken(), keyID, fixturesSpend("0.5")).want(t, http.StatusNoContent)
	got := w.attestSpend(w.closeToken(), keyID, fixturesSpend("9.5"))
	if got.status != http.StatusConflict || got.code(t) != codeSpendHeld {
		t.Fatalf("the closing run's figure did not stand: %d %s", got.status, got.body)
	}
}
