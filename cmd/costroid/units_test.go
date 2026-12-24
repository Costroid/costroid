package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/docstest"
)

const unitsRunNow = "2027-01-05T02:17:40Z"

// unitCountsPlatform is Costroid Platform's side of integration/v0.21's counts:
// it holds the last document of each day of the metric orders.
type unitCountsPlatform struct {
	server *httptest.Server
	held   map[string]string
	token  string
	// refuse answers a day, or "token", with a status and a code, and busy
	// counts the server errors before the first answer.
	refuse map[string]turn
	busy   int
	seen   []seenRequest
}

func newUnitCountsPlatform(t *testing.T) *unitCountsPlatform {
	t.Helper()
	stub := &unitCountsPlatform{
		held: map[string]string{}, refuse: map[string]turn{},
		token: `{"id":"tok_1","scopes":["unit_counts:write"],"created_at":"2027-01-01T00:00:00Z","expires_at":"2027-04-01T00:00:00Z","last_used_at":null}`,
	}
	stub.server = httptest.NewTLSServer(http.HandlerFunc(stub.serve))
	t.Cleanup(stub.server.Close)
	return stub
}

func (s *unitCountsPlatform) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	path, found := strings.CutPrefix(r.URL.Path, contractV21.path())
	s.seen = append(s.seen, seenRequest{r.Method, path, r.Header.Clone(), body})
	day, isDay := strings.CutPrefix(path, "/unit-counts/orders/")
	asked := day
	if path == "/tokens/current" {
		asked = "token"
	}
	refused, isRefused := s.refuse[asked]
	switch {
	case s.busy > 0:
		s.busy--
		http.Error(w, "", http.StatusServiceUnavailable)
	case !found:
		http.Error(w, "", http.StatusNotFound)
	case isRefused:
		w.WriteHeader(refused.status)
		fmt.Fprintf(w, `{"error":{"code":%q,"message":"What the platform says stays there."}}`, refused.body)
	case asked == "token":
		io.WriteString(w, s.token)
	case isDay && r.Method == http.MethodPut:
		changed := s.held[day] != string(body)
		s.held[day] = string(body)
		fmt.Fprintf(w, `{"metric":"orders","day":%q,"values":%d,"changed":%t}`, day, strings.Count(string(body), `"value"`), changed)
	default:
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"error":{"code":"UNIT_METRIC_NOT_FOUND","message":"None."}}`)
	}
}

// send runs units send against the stub with stdin, and fails the test when
// the token is in what it prints.
func (s *unitCountsPlatform) send(t *testing.T, stdin string, env map[string]string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	values := map[string]string{platformVariable: s.server.URL, platformTokenVariable: testIntegrationToken + "\n"}
	for name, value := range env {
		values[name] = value
	}
	now, err := time.Parse(time.RFC3339, unitsRunNow)
	if err != nil {
		t.Fatal(err)
	}
	var out, said bytes.Buffer
	code = unitsThrough(t.Context(), append([]string{"send"}, args...), unitsWorld{
		getenv: func(name string) string { return values[name] }, now: func() time.Time { return now }, platform: s.server.Client(), pace: testPace,
	}, stdio{stdin: strings.NewReader(stdin), stdout: &out, stderr: &said})
	if strings.Contains(out.String()+said.String(), testIntegrationToken) {
		t.Errorf("the output holds the token: %s%s", out.String(), said.String())
	}
	return code, out.String(), said.String()
}

func (s *unitCountsPlatform) days() []string {
	var days []string
	for _, request := range s.seen {
		if day, isDay := strings.CutPrefix(request.path, "/unit-counts/orders/"); isDay {
			days = append(days, day)
		}
	}
	return days
}

func TestUnitsSendGivesYesterdaysCountsToThePlatform(t *testing.T) {
	stub := newUnitCountsPlatform(t)
	path := filepath.Join(t.TempDir(), "orders.csv")
	writeFile(t, path, "product,orders\ncheckout,1840\nsearch,96210\n")
	code, stdout, said := stub.send(t, "", nil, "--metric", "orders", "--counts", path, "--names", "checkout,search,returns")
	if want := "costroid: the first line is read as headings: product, orders\ncostroid: 2027-01-04: sent, 3 names, 1 of them with 0 from --names\n"; code != 0 || stdout != "" || said != want {
		t.Fatalf("exit %d, stdout %q, stderr %q, want %q", code, stdout, said, want)
	}
	const want = `{"counts":[{"value":"checkout","count":"1840"},{"value":"search","count":"96210"},{"value":"returns","count":"0"}]}`
	if got := stub.held["2027-01-04"]; got != want {
		t.Errorf("the day holds %s, want %s", got, want)
	}
	header := stub.seen[len(stub.seen)-1].header
	if header.Get("Content-Type") != "application/json" || header.Get("Authorization") != "Bearer "+testIntegrationToken {
		t.Errorf("the headers are %v", header)
	}
	// The same night again.
	if code, _, said := stub.send(t, "checkout,1840\nsearch,96210\nreturns,0\n", nil, "--metric", "orders", "--counts", "-"); code != 0 || said != "costroid: 2027-01-04: nothing new, 3 names\n" {
		t.Errorf("exit %d, stderr %q", code, said)
	}
	if code, _, said := stub.send(t, "checkout,1\n", nil, "--metric", "orders", "--counts", "-", "--day", "2026-12-31"); code != 0 || said != "costroid: 2026-12-31: sent, 1 name\n" {
		t.Errorf("exit %d, stderr %q", code, said)
	}
}

func TestUnitsSendGivesEachDayOfAMonthByItself(t *testing.T) {
	stub := newUnitCountsPlatform(t)
	stub.busy = 1
	code, _, said := stub.send(t, "2027-01-02,shop,2\n2027-01-01,shop,1\n2027-01-04,shop,4\n2027-01-04,mail,1\n", nil, "--metric", "orders", "--counts", "-")
	if days := stub.days(); code != 0 || !slices.Equal(days, []string{"2027-01-01", "2027-01-02", "2027-01-04"}) {
		t.Fatalf("exit %d, sent %v: %s", code, days, said)
	}
	if want := "costroid: warning: from 2027-01-01 to 2027-01-04 some days have no count of mail and shop, the first 2027-01-01: a month that lacks a day has no unit cost. Pass the names in --names to send 0 for such a day\n"; !strings.HasPrefix(said, want) {
		t.Errorf("the log starts %q, want %q", said, want)
	}
	if _, _, said := stub.send(t, "shop,1\nsoap,2\n", nil, "--metric", "orders", "--counts", "-", "--names", "shop"); !strings.HasPrefix(said, "costroid: warning: --names leaves out soap: add what it leaves out") {
		t.Errorf("the log does not name the new product: %s", said)
	}
}

func TestUnitsSendSaysInOneSentenceWhyItStopped(t *testing.T) {
	const file = "2027-01-02,shop,2\n2027-01-03,shop,3\n2027-01-04,shop,4\n"
	const stopped = "costroid: 1 of 3 days were sent, and none from 2027-01-03 on\n"
	for name, test := range map[string]struct {
		at     string
		refuse turn
		token  string
		code   int
		says   string
	}{
		"a token that ended":        {at: "token", refuse: turn{http.StatusUnauthorized, "AUTH_TOKEN_INVALID"}, code: exitRejected, says: "costroid: Costroid Platform refused the token in COSTROID_PLATFORM_TOKEN, because it ended, was revoked or was never issued: issue a new one there and put it in its place\n"},
		"a token of another job":    {token: `{"scopes":["bills:write"],"expires_at":"2027-04-01T00:00:00Z"}`, code: exitRejected, says: "costroid: the token in COSTROID_PLATFORM_TOKEN does not hold unit_counts:write, so it can send no count\n"},
		"a door that is shut":       {at: "token", refuse: turn{http.StatusNotFound, "NOT_FOUND"}, code: exitRejected, says: "it does not speak integration/v0.21, or its integration is not open\n"},
		"no such metric":            {at: "2027-01-03", refuse: turn{http.StatusNotFound, "UNIT_METRIC_NOT_FOUND"}, code: exitRejected, says: stopped + "costroid: Costroid Platform holds no unit metric orders: copy the id from the address of the metric's page\n"},
		"a metric of the whole":     {at: "2027-01-03", refuse: turn{http.StatusConflict, "UNIT_METRIC_COUNTS_WHOLE"}, code: exitRejected, says: stopped + "costroid: the unit metric orders counts the whole organization, so it takes no count of one name: name one that counts by a dimension\n"},
		"more names than it counts": {at: "2027-01-03", refuse: turn{http.StatusConflict, "UNIT_METRIC_LIMIT_COUNTED_VALUES"}, code: exitRejected, says: stopped + "costroid: Costroid Platform refused the counts of 2027-01-03, because a unit metric counts at most 200 names and all of an organization's together at most 1,000 (UNIT_METRIC_LIMIT_COUNTED_VALUES)\n"},
		"a limit of the day":        {at: "2027-01-03", refuse: turn{http.StatusTooManyRequests, "QUOTA_UNIT_COUNTS_PER_DAY"}, code: exitRejected, says: stopped + "costroid: Costroid Platform took no more days, because a limit of the organization is reached (QUOTA_UNIT_COUNTS_PER_DAY): send the same file again tomorrow\n"},
		"any other refusal":         {at: "2027-01-03", refuse: turn{http.StatusUnprocessableEntity, "UNIT_COUNTS_INVALID"}, code: exitRejected, says: stopped + "costroid: Costroid Platform refused the counts of 2027-01-03: 422 UNIT_COUNTS_INVALID\n"},
		"a server that is down":     {at: "2027-01-03", refuse: turn{http.StatusServiceUnavailable, ""}, code: exitFailure, says: stopped + "costroid: Costroid Platform refused the counts of 2027-01-03: 503 with no refusal code\n"},
	} {
		t.Run(name, func(t *testing.T) {
			stub := newUnitCountsPlatform(t)
			if test.at != "" {
				stub.refuse[test.at] = test.refuse
			}
			if test.token != "" {
				stub.token = test.token
			}
			code, _, said := stub.send(t, file, nil, "--metric", "orders", "--counts", "-")
			if code != test.code || !strings.Contains(said, test.says) {
				t.Errorf("exit %d, want %d and %q: %s", code, test.code, test.says, said)
			}
			if test.at != "2027-01-03" && len(stub.days()) != 0 {
				t.Errorf("sent %v under a token that is refused", stub.days())
			}
		})
	}
	stub := newUnitCountsPlatform(t)
	stub.token = strings.Replace(stub.token, "2027-04-01", "2027-01-10", 1)
	if code, _, said := stub.send(t, file, nil, "--metric", "orders", "--counts", "-"); code != 0 || !strings.HasSuffix(said, "costroid: warning: the token in COSTROID_PLATFORM_TOKEN ends on 2027-01-10. Issue a new one before then, or the counts stop coming\n") {
		t.Errorf("exit %d, and the log does not say that the token ends: %s", code, said)
	}
}

// TestUnitsSendReadsTheWholeFileBeforeItSendsADay holds a file that is wrong
// on its last line, or reaches into today, to no request at all.
func TestUnitsSendReadsTheWholeFileBeforeItSendsADay(t *testing.T) {
	for file, says := range map[string]string{
		"2027-01-03,shop,3\n2027-01-04,shop,3.000,5x\n": "costroid: no count was sent from standard input: line 2: ",
		"2027-01-04,shop,3\n2027-01-05,shop,1\n":        "costroid: no count was sent from standard input: 2027-01-05 has not ended in UTC, so leave out every day from 2027-01-05 on\n",
		"":                                              "costroid: no count was sent from standard input: it is empty, so the query that wrote it may have failed\n",
	} {
		stub := newUnitCountsPlatform(t)
		code, _, said := stub.send(t, file, nil, "--metric", "orders", "--counts", "-")
		if code != exitFailure || !strings.HasPrefix(said, says) || len(stub.seen) != 0 {
			t.Errorf("%q: exit %d after %d requests, stderr %q, want %q", file, code, len(stub.seen), said, says)
		}
	}
	stub := newUnitCountsPlatform(t)
	if code, _, said := stub.send(t, "2027-01-04,shop,3\n", nil, "--metric", "orders", "--counts", "-", "--day", "2027-01-03"); code != exitUsage || len(stub.seen) != 0 {
		t.Errorf("a day named twice exits %d: %s", code, said)
	}
	if code, _, said := stub.send(t, "shop,3\n", map[string]string{platformVariable: ""}, "--metric", "orders", "--counts", "-"); code != exitFailure || !strings.HasPrefix(said, "costroid: COSTROID_PLATFORM_URL is not set: it names the Costroid Platform the counts are sent to, or print them with --dry-run\n") {
		t.Errorf("exit %d with no platform: %s", code, said)
	}
}

// TestDryRunPrintsTheGuidesExampleAndSendsNothing holds the guide's example
// to what the command prints, and what it prints to what it reads again.
func TestDryRunPrintsTheGuidesExampleAndSendsNothing(t *testing.T) {
	block := func(language string) string {
		blocks := docstest.At(t, repositoryRoot, docstest.Place{Page: "docs/unit-counts.md", Heading: "Try your query first", Language: language})
		if len(blocks) != 1 {
			t.Fatalf("the guide shows %d blocks of %s, want 1", len(blocks), language)
		}
		return blocks[0]
	}
	stub := newUnitCountsPlatform(t)
	nothing := map[string]string{platformVariable: "", platformTokenVariable: ""}
	code, stdout, said := stub.send(t, block("csv"), nothing, "--counts", "-", "--dry-run")
	if code != 0 || strings.TrimSpace(stdout) != strings.TrimSpace(block("text")) || len(stub.seen) != 0 {
		t.Fatalf("exit %d after %d requests, stderr %q, stdout:\n%swant:\n%s", code, len(stub.seen), said, stdout, block("text"))
	}
	if code, again, said := stub.send(t, stdout, nothing, "--counts", "-", "--dry-run"); code != 0 || again != stdout {
		t.Errorf("exit %d, stderr %q, and what it printed reads as:\n%s", code, said, again)
	}
}
