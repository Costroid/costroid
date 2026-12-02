package recipelint

import (
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// sends counts the rows' sends the curl stub saw, and slept lists the waits
// the sleep stub was asked for, none of which it waits.
func (s *shell) sends() (int, string) {
	s.t.Helper()
	sent, _ := os.ReadFile(filepath.Join(s.root, "sends"))
	slept, _ := os.ReadFile(filepath.Join(s.root, "slept"))
	return strings.Count(string(sent), "post\n"), strings.ReplaceAll(strings.TrimSpace(string(slept)), "\n", " ")
}

// TestIngestSendsTheRowsAgainWhenTheLedgerAnswersLater runs the ingest stage
// against a ledger that answers costroid serve's 503 with a Retry-After of
// 60 s, or that cannot be reached, as curl's exit 52 says of an empty reply
// and 7 of a refused connection. The rows go again after the Retry-After, or
// after 2 s, and the stage says why. Each send ends there once the ledger
// takes them.
func TestIngestSendsTheRowsAgainWhenTheLedgerAnswersLater(t *testing.T) {
	for name, tc := range map[string]struct {
		answers, slept, said string
	}{
		"serve's 503 once":      {"503 60;200 ", "60", "costroid: the ledger answered 503, so the rows are sent again in 60 s, within 150 s\n"},
		"an empty reply once":   {"exit 52;200 ", "2", "costroid: the ledger could not be reached, curl exit 52, so the rows are sent again in 2 s, within 150 s\n"},
		"a refused connection":  {"exit 7;exit 7;204 ", "2 2", "costroid: the ledger could not be reached, curl exit 7, so the rows are sent again in 2 s, within 150 s\n"},
		"a 502 with no wait":    {"502 ;200 ", "2", "costroid: the ledger answered 502, so the rows are sent again in 2 s, within 150 s\n"},
		"a Retry-After of zero": {"503 0;200 ", "2", "costroid: the ledger answered 503, so the rows are sent again in 2 s, within 150 s\n"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newShell(t)
			env := s.stubOIDC()
			code, output := s.run("ingest.sh", append(env, "STUB_POST_ANSWERS="+tc.answers)...)
			sends, slept := s.sends()
			if code != 0 || strings.Contains(output, "::warning::") || slept != tc.slept || sends != strings.Count(tc.answers, ";")+1 {
				t.Fatalf("exit %d, %d sends, slept %q, want %q: %s", code, sends, slept, tc.slept, output)
			}
			if !strings.Contains(output, tc.said) {
				t.Errorf("the stage did not say why it waits, %q: %s", tc.said, output)
			}
		})
	}
}

// TestIngestSendsTheRowsWithinItsBound runs the ingest stage against a ledger
// that answers 503 with a Retry-After of 60 s each time, one that names a
// Retry-After past the bound, and one that cannot be reached at all. The rows
// go while the waits stay within 150 s, three times under 60 s, then the
// stage warns that they were not sent and names the artifact that holds
// them, and the job does not fail.
func TestIngestSendsTheRowsWithinItsBound(t *testing.T) {
	for name, tc := range map[string]struct {
		answers string
		sends   int
		slept   string
	}{
		"serve's 503 each time":    {"503 60;503 60;503 60;503 60", 3, "60 60"},
		"a Retry-After of an hour": {"503 3600;200 ", 1, ""},
	} {
		t.Run(name, func(t *testing.T) {
			s := newShell(t)
			env := s.stubOIDC()
			code, output := s.run("ingest.sh", append(env, "STUB_POST_ANSWERS="+tc.answers)...)
			sends, slept := s.sends()
			if code != 0 || sends != tc.sends || slept != tc.slept {
				t.Fatalf("exit %d, %d sends, slept %q, want %d sends and %q: %s", code, sends, slept, tc.sends, tc.slept, output)
			}
			if !strings.Contains(output, "and the rows were not sent within 150 s: the run's costroid-rows artifact holds them") {
				t.Errorf("the stage did not say the rows were not sent and where they are: %s", output)
			}
		})
	}
	t.Run("no ledger to reach at all", func(t *testing.T) {
		s := newShell(t)
		env := s.stubOIDC()
		code, output := s.run("ingest.sh", append(env, "STUB_POST_ANSWERS="+strings.Repeat("exit 7;", 80))...)
		sends, slept := s.sends()
		waits := strings.Fields(slept)
		// Every send starts within 150 s: 76 at 2 s apart, fewer by the
		// whole seconds the clock turned while the stub ran.
		if code != 0 || sends < 70 || sends > 76 || len(waits) != sends-1 || strings.Trim(slept, "2 ") != "" {
			t.Fatalf("exit %d, %d sends, slept %q: %s", code, sends, slept, output)
		}
		if !strings.Contains(output, "::warning::costroid: the ledger could not be reached, curl exit 7, and the rows were not sent within 150 s: the run's costroid-rows artifact holds them") {
			t.Errorf("the stage did not say the rows were not sent and where they are: %s", output)
		}
	})
}

// TestIngestNeverSendsRefusedRowsAgain runs the ingest stage against a ledger
// that refuses the rows, with a Retry-After beside a 4xx too. The rows go
// once, and the stage warns.
func TestIngestNeverSendsRefusedRowsAgain(t *testing.T) {
	for _, answer := range []string{"400 ", "401 ", "403 ", "413 ", "429 1"} {
		s := newShell(t)
		env := s.stubOIDC()
		code, output := s.run("ingest.sh", append(env, "STUB_POST_ANSWERS="+answer+";200 ")...)
		sends, slept := s.sends()
		if code != 0 || sends != 1 || slept != "" || !strings.Contains(output, "::warning::costroid: the ledger refused the rows: it answered "+strings.Fields(answer)[0]) {
			t.Errorf("%s: exit %d, %d sends, slept %q: %s", answer, code, sends, slept, output)
		}
	}
}

// TestIngestReadsTheLedgersAnswerThroughCurl runs the ingest stage with this
// machine's curl and jq, against a ledger over TLS that answers 503 with a
// Retry-After of 60 s and then takes the rows. curl writes the status and the
// Retry-After as the stage reads them, and the rows go twice under the same
// token. Only sleep is a stub, so nothing waits.
func TestIngestReadsTheLedgersAnswerThroughCurl(t *testing.T) {
	for _, tool := range []string{"curl", "jq"} {
		if _, err := os.Stat(filepath.Join("/usr/bin", tool)); err != nil {
			t.Skipf("this machine has no /usr/bin/%s", tool)
		}
	}
	var mu sync.Mutex
	var bearers []string
	ledger := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			w.Write([]byte(`{"value":"a-token"}`))
			return
		}
		mu.Lock()
		defer mu.Unlock()
		bearers = append(bearers, r.Header.Get("Authorization"))
		if len(bearers) == 1 {
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte(`{"error":{"code":"ISSUER_KEYS_UNAVAILABLE"}}`))
			return
		}
		w.Write([]byte(`{"accepted":1}`))
	}))
	defer ledger.Close()
	s := newShell(t)
	s.stub("sleep", `echo "$1" >> "`+s.root+`/slept"`)
	authority := filepath.Join(s.root, "ledger.pem")
	write(t, authority, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ledger.Certificate().Raw})))
	rows := filepath.Join(s.root, "rows.jsonl")
	write(t, rows, "{}\n")
	code, output := s.run("ingest.sh",
		"COSTROID_ROWS="+rows,
		"COSTROID_INGEST_URL="+ledger.URL+"/v1/rows",
		"COSTROID_INGEST_AUDIENCE=costroid",
		"ACTIONS_ID_TOKEN_REQUEST_URL="+ledger.URL+"/token",
		"ACTIONS_ID_TOKEN_REQUEST_TOKEN=request-token",
		"CURL_CA_BUNDLE="+authority,
	)
	_, slept := s.sends()
	mu.Lock()
	defer mu.Unlock()
	if code != 0 || strings.Contains(output, "::warning::") || slept != "60" || len(bearers) != 2 || bearers[0] != bearers[1] || bearers[0] != "Bearer a-token" {
		t.Fatalf("exit %d, slept %q, sends under %q: %s", code, slept, bearers, output)
	}
}

// TestIngestSendsTheRowsThroughACurlOfEitherKind runs the ingest stage
// against a ledger that answers 503 with a Retry-After of 5 s and then takes
// the rows, through a curl of 7.84.0 or later and through one before it, as
// Ubuntu 22.04 packages 7.81.0, or one that states no version. Every curl
// sends the rows, and sends them again. Only a curl from 7.84.0 is asked for
// the Retry-After and waits it; any other waits a fixed 60 s and says once
// why.
func TestIngestSendsTheRowsThroughACurlOfEitherKind(t *testing.T) {
	for version, tc := range map[string]struct{ slept, said string }{
		"8.5.0":  {"5", ""},
		"7.84.0": {"5", ""},
		"7.81.0": {"60", "costroid: this runner's curl states version 7.81.0, and curl reads the ledger's Retry-After from 7.84.0, so after a server error the rows are sent again in a fixed 60 s\n"},
		"":       {"60", "costroid: this runner's curl states no version, and curl reads the ledger's Retry-After from 7.84.0, so after a server error the rows are sent again in a fixed 60 s\n"},
	} {
		t.Run("curl "+version, func(t *testing.T) {
			s := newShell(t)
			env := s.stubOIDC()
			code, output := s.run("ingest.sh", append(env, "STUB_CURL_VERSION="+version, "STUB_POST_ANSWERS=503 5;200 ")...)
			sends, slept := s.sends()
			post := read(t, filepath.Join(s.root, "post"))
			if code != 0 || sends != 2 || slept != tc.slept || strings.Contains(output, "::warning::") {
				t.Fatalf("exit %d, %d sends, slept %q, want 2 and %q: %s", code, sends, slept, tc.slept, output)
			}
			if strings.Contains(post, "%header{retry-after}") != (tc.said == "") || strings.Count(output, "this runner's curl") != strings.Count(tc.said, "this runner's curl") || !strings.Contains(output, tc.said) {
				t.Errorf("the curl was asked %q and the stage said: %s", post, output)
			}
		})
	}
}
