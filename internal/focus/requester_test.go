package focus

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestNewRowStatesTheTokenClassAsFocus15Does holds SkuPriceDetails to FOCUS
// 1.5's TokenDirection and TokenCacheAction for every class a row can carry.
// An informational class repeats tokens another row counts, so it states
// neither.
func TestNewRowStatesTheTokenClassAsFocus15Does(t *testing.T) {
	for class, want := range map[TokenClass]string{
		InputUncached:       `{"ModelId":"claude-sonnet-5","TokenCacheAction":"Uncached","TokenDirection":"Input"}`,
		CacheRead:           `{"ModelId":"claude-sonnet-5","TokenCacheAction":"Read","TokenDirection":"Input"}`,
		CacheWrite5m:        `{"ModelId":"claude-sonnet-5","TokenCacheAction":"Write","TokenDirection":"Input","x_CacheWriteLifetime":"5m"}`,
		CacheWrite1h:        `{"ModelId":"claude-sonnet-5","TokenCacheAction":"Write","TokenDirection":"Input","x_CacheWriteLifetime":"1h"}`,
		CacheWrite30m:       `{"ModelId":"claude-sonnet-5","TokenCacheAction":"Write","TokenDirection":"Input","x_CacheWriteLifetime":"30m"}`,
		CacheWrite12h:       `{"ModelId":"claude-sonnet-5","TokenCacheAction":"Write","TokenDirection":"Input","x_CacheWriteLifetime":"12h"}`,
		Output:              `{"ModelId":"claude-sonnet-5","TokenDirection":"Output"}`,
		ReasoningOutput:     `{"ModelId":"claude-sonnet-5"}`,
		CachedInputReported: `{"ModelId":"claude-sonnet-5"}`,
	} {
		charge := sampleCharge()
		charge.Model, charge.Class = "claude-sonnet-5", class
		if got := asJSON(t, NewRow(charge).SkuPriceDetails); got != want {
			t.Errorf("%s: %s, want %s", class, got, want)
		}
	}
}

// TestNewRowNamesItsCredential holds CredentialId and RequesterDetails to what
// the row knows of its credential. A session id is no credential, and a value
// that reads like a key never reaches the column. No row names a principal.
func TestNewRowNamesItsCredential(t *testing.T) {
	gatewayKey := strings.Repeat("a1", 32)
	for name, check := range map[string]struct {
		credential, session, id, details string
	}{
		"a stated name":     {"gateway-key-ci", "s-1", `"gateway-key-ci"`, `[{"key":"Credential","value":{"x_CredentialBasis":"stated"}}]`},
		"a gateway key":     {gatewayKey, "s-1", `"` + gatewayKey + `"`, `[{"key":"Credential","value":{"Type":"API Key"}}]`},
		"the session id":    {"s-1", "s-1", "null", "null"},
		"none":              {"", "", "null", "null"},
		"none in a session": {"", "s-1", "null", "null"},
		"a key's own value": {"sk-example-not-a-key", "s-1", "null", "null"},
	} {
		charge := sampleCharge()
		charge.Credential, charge.Tags = check.credential, map[string]string{TagSessionID: check.session}
		row := NewRow(charge)
		if got := asJSON(t, row.CredentialID); got != check.id {
			t.Errorf("%s: CredentialId %s, want %s", name, got, check.id)
		}
		if got := asJSON(t, row.RequesterDetails); got != check.details {
			t.Errorf("%s: RequesterDetails %s, want %s", name, got, check.details)
		}
		if row.PrincipalID != nil {
			t.Errorf("%s: PrincipalId %s", name, *row.PrincipalID)
		}
	}
}

// TestTheRequestKeyIsTheFiveMinuteWritesRowID pins the key to the contract's
// text, the SHA-256 of <id>:cache_write_5m, and a charge without one to null.
func TestTheRequestKeyIsTheFiveMinuteWritesRowID(t *testing.T) {
	const want = "ef1e967d74683ebb75c21ae447ff8985f085fd2615a269027090f4903ba86775"
	if got := RequestKey("req_example_0001"); got != want || got != RowIdentity("req_example_0001", CacheWrite5m) {
		t.Errorf("the key is %s", got)
	}
	charge := sampleCharge()
	charge.RequestKey = RequestKey("req_example_0001")
	if row := NewRow(charge); row.RequestKey == nil || *row.RequestKey != charge.RequestKey {
		t.Errorf("the row's key is %s", asJSON(t, row.RequestKey))
	}
	charge.RequestKey = ""
	if row := NewRow(charge); row.RequestKey != nil {
		t.Errorf("a charge that names no request has the key %s", *row.RequestKey)
	}
}

func asJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestAnOlderLineTakesItsModelFromItsSku reads three lines of a release before
// row version 0.11. The model of SkuPriceDetails is the one the price was read
// for, which the SkuId names between its provider and its class. A SkuId of
// another shape names none, and the model the agent reported stands.
func TestAnOlderLineTakesItsModelFromItsSku(t *testing.T) {
	for sku, want := range map[string]string{
		"anthropic/claude-haiku-5-5/output":    "claude-haiku-5-5",
		"openrouter/meta-llama/llama-4/output": "meta-llama/llama-4",
		"anthropic/claude-haiku-5-5":           "corp-haiku",
		"":                                     "corp-haiku",
	} {
		fields := map[string]json.RawMessage{
			"Tags":     json.RawMessage(`{"costroid/model":"corp-haiku"}`),
			"SkuId":    json.RawMessage(`"` + sku + `"`),
			"SkuMeter": json.RawMessage(`"output"`),
		}
		if err := fillFocus15(fields); err != nil {
			t.Fatal(err)
		}
		if got, want := string(fields["SkuPriceDetails"]), `{"ModelId":"`+want+`","TokenDirection":"Output"}`; got != want {
			t.Errorf("SkuId %q: %s, want %s", sku, got, want)
		}
	}
}
