package run

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/gateway"
)

// gatewayKeyName is the name of gatewayKey's id, as every release that names a
// credential writes it.
const gatewayKeyName = "gateway key c42b2288e942f445d643bfcf1bfe46883f079ff000337f92be99191a4774f69b"

// runStating runs the recorded Claude Code run with credential as
// --credential states it, and no gateway.
func runStating(t *testing.T, credential string) outcome {
	t.Helper()
	installClaudeRun(t, oneRequest, oneRequestID)
	var rows, stdout, stderr bytes.Buffer
	result, err := Run(context.Background(), Options{
		Argv: []string{agentNamed(t, "claude"), "-p", "work"}, Budget: decimal.MustParse("5"), Credential: credential,
		Rows: &rows, Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr, Catalog: pinned(t), Now: testClock,
	})
	return outcome{result: result, stdout: stdout.String(), stderr: stderr.String(), err: err, rows: parseRows(t, rows.Bytes())}
}

// statedNames are the SubAccountId and SubAccountName each row states, one
// line per row.
func statedNames(rows []map[string]any) []string {
	stated := make([]string, len(rows))
	for i, row := range rows {
		stated[i] = fmt.Sprintf("%v / %v", row["SubAccountId"], row["SubAccountName"])
	}
	return stated
}

// TestEveryRowThatNamesACredentialStatesItsName holds costroid run's rows: a
// credential --credential states is its own name, a gateway key's rows name the
// key from its id, and a run with no credential states neither.
func TestEveryRowThatNamesACredentialStatesItsName(t *testing.T) {
	cases := map[string]struct {
		run  func(t *testing.T) outcome
		want string
	}{
		"the flag":      {func(t *testing.T) outcome { return runStating(t, claimedKey) }, claimedKey + " / " + claimedKey},
		"a gateway key": {func(t *testing.T) outcome { return runOnGatewayAgain(t) }, gateway.KeyID(gatewayKey) + " / " + gatewayKeyName},
		"no credential": {func(t *testing.T) outcome { return runStating(t, "") }, "<nil> / <nil>"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := tc.run(t)
			if got.err != nil || len(got.rows) == 0 {
				t.Fatalf("run: %v, %d rows, %s", got.err, len(got.rows), got.stderr)
			}
			for _, stated := range statedNames(got.rows) {
				if stated != tc.want {
					t.Errorf("a row states %s, want %s", stated, tc.want)
				}
			}
		})
	}
}

// runOnGatewayAgain is one more run on the fake gateway's one key, as a run
// of another day or another attempt on the same key would be.
func runOnGatewayAgain(t *testing.T) outcome {
	t.Helper()
	got, _ := gatewayRunWith(t, fakeGateway(t, keyInfoHolding, `{"status":"healthy","db":"connected"}`))
	return got
}

// TestAGatewayKeysNameIsTheSameOnEveryRowAndInEveryAttempt holds a gateway
// key's name to its id alone: the rows of two runs on one key name it alike,
// with the name this release pins, and two keys whose ids differ in one hex
// digit, first or last, never share a name.
func TestAGatewayKeysNameIsTheSameOnEveryRowAndInEveryAttempt(t *testing.T) {
	first, again := runOnGatewayAgain(t), runOnGatewayAgain(t)
	if first.err != nil || again.err != nil || len(first.rows) == 0 || len(again.rows) == 0 {
		t.Fatalf("runs: %v and %v", first.err, again.err)
	}
	for _, stated := range statedNames(append(first.rows, again.rows...)) {
		if stated != gateway.KeyID(gatewayKey)+" / "+gatewayKeyName {
			t.Errorf("a row of the key states %s, want the name %s", stated, gatewayKeyName)
		}
	}
	id := gateway.KeyID(gatewayKey)
	names := map[string]string{}
	for _, other := range []string{id, "0" + id[1:], id[:63] + "0", id[:12] + strings.Repeat("0", 52)} {
		name := focus.SubAccountName(other)
		if name == nil {
			t.Fatalf("the id %s has no name", other)
		}
		if held, taken := names[*name]; taken {
			t.Errorf("the ids %s and %s share the name %s", held, other, *name)
		}
		names[*name] = other
	}
}
