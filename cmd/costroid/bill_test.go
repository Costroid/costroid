package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/cli"
)

const billRunNow = "2027-01-13T06:23:40Z"

// providerBillPlatform is Costroid Platform's side of integration/v0.20's bill paths:
// it holds the last file of each month and the last run.
type providerBillPlatform struct {
	server *httptest.Server
	// held is the status each month's file has, and digests its bytes.
	held    map[string]string
	digests map[string]string
	// verdict is the status a new file gets, by month, or "counted".
	verdict map[string]string
	token   string
	// refuse answers a method and path with a status and a code.
	refuse map[string]turn
	seen   []seenRequest
	runs   []map[string]any
}

func newProviderBillPlatform(t *testing.T) *providerBillPlatform {
	t.Helper()
	stub := &providerBillPlatform{
		held: map[string]string{}, digests: map[string]string{}, verdict: map[string]string{}, refuse: map[string]turn{},
		token: `{"id":"tok_1","scopes":["bills:write"],"created_at":"2027-01-01T00:00:00Z","expires_at":"2027-04-01T00:00:00Z","last_used_at":null}`,
	}
	stub.server = httptest.NewTLSServer(http.HandlerFunc(stub.serve))
	t.Cleanup(stub.server.Close)
	return stub
}

func (s *providerBillPlatform) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	path, found := strings.CutPrefix(r.URL.Path, contractV20.path())
	s.seen = append(s.seen, seenRequest{r.Method, path, r.Header.Clone(), body})
	refused, isRefused := s.refuse[r.Method+" "+path]
	month, isBill := strings.CutPrefix(path, "/bills/anthropic/")
	answer := func(status int) {
		because := "null"
		if s.held[month] == "waiting" {
			because = `"less_than_held"`
		}
		w.WriteHeader(status)
		fmt.Fprintf(w, `{"source":"anthropic","month":%q,"status":%q,"waits_because":%s,"failure":null}`, month, s.held[month], because)
	}
	switch {
	case !found:
		http.Error(w, "", http.StatusNotFound)
	case isRefused:
		w.WriteHeader(refused.status)
		fmt.Fprintf(w, `{"error":{"code":%q,"message":"What the platform says stays there."}}`, refused.body)
	case path == "/tokens/current":
		io.WriteString(w, s.token)
	case strings.HasPrefix(path, "/bill-runs/"):
		var run map[string]any
		json.Unmarshal(body, &run)
		s.runs = append(s.runs, run)
		w.Write(body)
	case isBill && r.Method == http.MethodPut:
		digest := r.Header.Get("Costroid-Content-SHA256")
		if s.digests[month] == digest {
			answer(http.StatusOK)
			return
		}
		s.digests[month], s.held[month] = digest, "accepted"
		answer(http.StatusAccepted)
	case isBill && s.held[month] == "":
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"error":{"code":"BILL_NOT_FOUND","message":"None."}}`)
	case isBill:
		answer(http.StatusOK)
		if s.held[month] == "accepted" {
			s.held[month] = "counted"
			if verdict := s.verdict[month]; verdict != "" {
				s.held[month] = verdict
			}
		}
	}
}

// sent names the months whose file was sent.
func (s *providerBillPlatform) sent() []string {
	var months []string
	for _, request := range s.seen {
		if month, isBill := strings.CutPrefix(request.path, "/bills/anthropic/"); isBill && request.method == http.MethodPut {
			months = append(months, month)
		}
	}
	return months
}

// billedOrganization is an Anthropic that bills one cost on the first day of
// every month, with figures whole to an hour before now. Its status, when it
// is not 0, is what it answers in place of them.
type billedOrganization struct {
	status int
	cents  string
	asked  int
	// teams is what standard input holds.
	teams string
	// wanted counts the questions that asked for people.
	wanted int
	// people are who cost something, one person where it is nil.
	people []string
	// workspace is where everything ran. Its key may not list the workspaces.
	workspace string
}

func (o *billedOrganization) Do(request *http.Request) (*http.Response, error) {
	o.asked++
	if request.Header.Get("x-api-key") != sentinelKey {
		return nil, fmt.Errorf("the key was sent as %q", request.Header.Get("x-api-key"))
	}
	if o.status != 0 {
		return &http.Response{StatusCode: o.status, Body: io.NopCloser(strings.NewReader("the key " + sentinelKey + " was refused"))}, nil
	}
	if strings.HasSuffix(request.URL.Path, "/workspaces") {
		return &http.Response{StatusCode: http.StatusForbidden, Body: http.NoBody}, nil
	}
	body := `{"data":[],"has_more":false,"next_page":null,"data_refreshed_at":"2027-01-13T05:00:00Z"}`
	if strings.HasSuffix(request.URL.Path, "/analytics/cost") {
		from := request.URL.Query().Get("starting_at")
		first, err := time.Parse(time.RFC3339, from)
		if err != nil {
			return nil, err
		}
		groups := request.URL.Query()["group_by[]"]
		if slices.Equal(groups, []string{"actor"}) {
			o.wanted++
			actors := o.people
			if actors == nil {
				actors = []string{"ada.byron@example.com"}
			}
			var rows []string
			for _, address := range actors {
				rows = append(rows, fmt.Sprintf(`{"group":{"actor":{"type":"user_actor","user_id":"id-%[1]s","name":"Ada","email_address":%[1]q}},"cost":{}}`, address))
			}
			body = strings.Replace(body, `[]`, `[`+strings.Join(rows, ",")+`]`, 1)
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
		}
		// Its second answer names the product and, where people are asked for,
		// the one person who ran everything.
		by := `"service_tier":null,"speed":null`
		if slices.Contains(groups, "product") {
			by = `"product":"claude_code","actor":null`
			if slices.Contains(groups, "actor") {
				o.wanted++
				by = `"product":"claude_code","actor":{"type":"user_actor","user_id":"user_01","name":"Ada Byron","email_address":"ada.byron@example.com"}`
			}
		}
		workspace := "null"
		if o.workspace != "" {
			workspace = strconv.Quote(o.workspace)
		}
		row := fmt.Sprintf(`{"starting_at":%q,"ending_at":%q,"group":{"workspace_id":%s,"api_key_id":"key-1","model":null,%s,"cost_type":"code_execution","token_type":null},"cost":{"amount":%q,"list_amount":%q,"currency":"USD"}}`,
			from, first.AddDate(0, 0, 1).Format(time.RFC3339), workspace, by, o.cents, o.cents)
		body = strings.Replace(body, `[]`, `[`+row+`]`, 1)
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

// bring runs the command against the stub, and fails the test when a secret
// is anywhere but in the one header that carries it, or a person anywhere.
func (s *providerBillPlatform) bring(t *testing.T, organization *billedOrganization, extra map[string]string, args ...string) (int, string) {
	t.Helper()
	values := map[string]string{anthropicKeyVariable: sentinelKey + "\n", platformVariable: s.server.URL, platformTokenVariable: testIntegrationToken}
	for name, value := range extra {
		values[name] = value
	}
	now, err := time.Parse(time.RFC3339, billRunNow)
	if err != nil {
		t.Fatal(err)
	}
	if organization.cents == "" {
		organization.cents = "150"
	}
	var stdout, stderr bytes.Buffer
	code := billThrough(t.Context(), append([]string{"anthropic", "--account-id", "org-1", "--account-name", "Example Inc"}, args...), billWorld{
		getenv: func(name string) string { return values[name] }, client: organization, waits: []time.Duration{0},
		now: func() time.Time { return now }, platform: s.server.Client(), pace: testPace,
	}, stdio{stdin: strings.NewReader(organization.teams), stdout: &stdout, stderr: &stderr})
	for _, secret := range []string{testIntegrationToken, sentinelKey, "Ada", "ada", "user_01"} {
		if strings.Contains(stdout.String()+stderr.String(), secret) {
			t.Errorf("the output holds a secret: %s%s", stdout.String(), stderr.String())
		}
	}
	for _, request := range s.seen {
		held := fmt.Sprint(request.path, request.header, string(request.body))
		for _, secret := range []string{sentinelKey, "Ada", "ada", "user_01"} {
			if strings.Contains(held, secret) {
				t.Errorf("a request to the platform holds %s: %s", secret, held)
			}
		}
	}
	return code, stderr.String()
}

func (s *providerBillPlatform) lastRun(t *testing.T) string {
	t.Helper()
	if len(s.runs) == 0 {
		return ""
	}
	run := s.runs[len(s.runs)-1]
	return fmt.Sprint(run["outcome"], " ", run["reason"], " ", run["through"], " ", run["ended_at"])
}

func TestTheFirstRunBringsTheMonthsAnthropicReachesAndTheNextTwo(t *testing.T) {
	stub := newProviderBillPlatform(t)
	code, said := stub.bring(t, &billedOrganization{}, nil)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, said)
	}
	months := stub.sent()
	if len(months) != 12 || months[0] != "2026-02" || !slices.IsSorted(months) || months[11] != "2027-01" {
		t.Errorf("sent %v, want the twelve months to 2027-01, oldest first", months)
	}
	if got := stub.lastRun(t); got != "sent <nil> 2027-01-12 "+billRunNow {
		t.Errorf("the run says %q", got)
	}
	if !strings.Contains(said, "costroid: 2027-01 through 2027-01-12, 1 row: sent, and it counts\n") {
		t.Errorf("the log does not name the newest month: %s", said)
	}

	// The next day's run finds the two newest held, and nothing new in them.
	stub.seen = nil
	code, said = stub.bring(t, &billedOrganization{}, nil)
	if months := stub.sent(); code != 0 || !slices.Equal(months, []string{"2026-12", "2027-01"}) {
		t.Errorf("exit %d, sent %v, want the last two: %s", code, months, said)
	}
	if got := stub.lastRun(t); got != "nothing_new <nil> 2027-01-12 "+billRunNow {
		t.Errorf("the run says %q", got)
	}
}

func TestAFileIsSentAsTheContractAsks(t *testing.T) {
	stub := newProviderBillPlatform(t)
	stub.held["2026-12"] = "counted"
	if code, said := stub.bring(t, &billedOrganization{}, nil); code != 0 {
		t.Fatalf("exit %d: %s", code, said)
	}
	at := slices.IndexFunc(stub.seen, func(request seenRequest) bool { return request.method == http.MethodPut })
	header := stub.seen[at].header
	if header.Get("Content-Type") != "text/csv" || header.Get("Costroid-Focus-Version") != "1.5" || header.Get("Authorization") != "Bearer "+testIntegrationToken {
		t.Errorf("the headers are %v", header)
	}
	rows := strings.Split(string(stub.seen[at].body), "\n")
	if !strings.HasPrefix(rows[1], "1.50,org-1,Example Inc,USD,2027-01-01T00:00:00Z,2026-12-01T00:00:00Z,Usage,,code_execution,") {
		t.Errorf("the row is %s", rows[1])
	}
}

func TestARunThatFailsSaysWhyInItsLogAndOnThePlatform(t *testing.T) {
	const refusedKey = "costroid: 2026-12: Anthropic refused the key in ANTHROPIC_ADMIN_KEY: /v1/organizations/analytics/usage: status 401\n"
	for _, test := range []struct {
		name     string
		provider billedOrganization
		env      map[string]string
		refuse   map[string]turn
		code     int
		run      string
		says     string
	}{
		{name: "the provider refuses the key", provider: billedOrganization{status: 401}, code: exitRejected, run: "failed key_refused <nil>", says: refusedKey},
		{name: "no key", env: map[string]string{anthropicKeyVariable: ""}, code: exitFailure, run: "failed key_missing <nil>", says: "costroid: ANTHROPIC_ADMIN_KEY is not set, and Anthropic answers its costs to an admin key alone\n"},
		{name: "the provider is down", provider: billedOrganization{status: 503}, code: exitFailure, run: "failed provider_unavailable <nil>", says: "Anthropic did not answer, asked 2 times"},
		{name: "an answer that is no bill", provider: billedOrganization{cents: "-1"}, code: exitRejected, run: "failed answer_not_read <nil>", says: "states an amount that is no plain decimal of cents"},
		{name: "a limit of the plan", refuse: map[string]turn{"PUT /bills/anthropic/2026-12": {http.StatusTooManyRequests, "QUOTA_BILLS_PER_DAY"}}, code: 0, run: "failed bill_refused <nil>", says: "costroid: warning: Costroid Platform took no more files, because a limit of the organization is reached (QUOTA_BILLS_PER_DAY): the next run tries again\n"},
		{name: "no room for another file", refuse: map[string]turn{"PUT /bills/anthropic/2026-12": {http.StatusTooManyRequests, "QUOTA_FREE_BYTES_KEPT"}}, code: 0, run: "failed bill_refused <nil>", says: "is reached (QUOTA_FREE_BYTES_KEPT): the next run tries again\n"},
		{name: "a limit before the bill is read", refuse: map[string]turn{"GET /bills/anthropic/2027-01": {http.StatusTooManyRequests, "QUOTA_REQUESTS"}}, code: 0, run: "failed bill_refused <nil>", says: "costroid: warning: Costroid Platform took no more files"},
		{name: "a limit on the first question", refuse: map[string]turn{"GET /tokens/current": {http.StatusTooManyRequests, "QUOTA_REQUESTS"}}, code: 0, run: "failed bill_refused <nil>", says: "costroid: warning: Costroid Platform took no more files"},
		{name: "a plan that ended, on the question of what is held", refuse: map[string]turn{"GET /bills/anthropic/2026-12": {http.StatusPaymentRequired, "PLAN_REQUIRED"}}, code: 0, run: "failed bill_refused <nil>", says: "costroid: warning: Costroid Platform took no more files"},
		{name: "a file too large", refuse: map[string]turn{"PUT /bills/anthropic/2026-12": {http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE"}}, code: exitRejected, run: "failed bill_refused <nil>", says: "costroid: Costroid Platform refused the bill of 2026-12, because the file is larger than it takes (FILE_TOO_LARGE)\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			stub := newProviderBillPlatform(t)
			stub.held["2026-12"] = "counted"
			if test.refuse != nil {
				stub.refuse = test.refuse
			}
			code, said := stub.bring(t, &test.provider, test.env)
			if code != test.code || !strings.Contains(said, test.says) {
				t.Errorf("exit %d, want %d and %q: %s", code, test.code, test.says, said)
			}
			if got := stub.lastRun(t); got != test.run+" "+billRunNow {
				t.Errorf("the run says %q, want %q", got, test.run)
			}
		})
	}
}

// A limit only waits, so a run that also met something to cure ends on that.
func TestALimitGivesWayToAFailureThatSomebodyHasToCure(t *testing.T) {
	stub := newProviderBillPlatform(t)
	stub.held["2026-12"] = "counted"
	stub.refuse = map[string]turn{
		"PUT /bills/anthropic/2026-12": {http.StatusTooManyRequests, "QUOTA_BILLS_PER_DAY"},
		"PUT /bill-runs/anthropic":     {http.StatusUnauthorized, "AUTH_TOKEN_REVOKED"},
	}
	code, said := stub.bring(t, &billedOrganization{}, nil)
	if code != exitRejected || !strings.Contains(said, "costroid: warning: Costroid Platform took no more files") || !strings.Contains(said, "costroid: Costroid Platform refused the token") {
		t.Errorf("exit %d, want %d and both lines: %s", code, exitRejected, said)
	}
}

func TestTheTeamsGoWithTheBillAndThePeopleDoNot(t *testing.T) {
	const teams = "address,team\nada.byron@example.com,Web\n"
	stub := newProviderBillPlatform(t)
	stub.held["2026-12"] = "counted"
	organization := &billedOrganization{teams: teams}
	code, said := stub.bring(t, organization, nil, "--teams", "-", "--team-tag", "squad")
	if want := "costroid: 1 team in standard input has one person: whoever sees such a team's cost sees what one person cost\n"; code != 0 || !strings.HasPrefix(said, want) {
		t.Errorf("exit %d, want 0 and %q: %s", code, want, said)
	}
	at := slices.IndexFunc(stub.seen, func(request seenRequest) bool { return request.method == http.MethodPut })
	if body := string(stub.seen[at].body); !strings.Contains(body, `,"{""squad"":""Web"",""anthropic/product"":""claude_code""}",code_execution`) {
		t.Errorf("the row carries no team: %s", body)
	}

	stub = newProviderBillPlatform(t)
	stub.held["2026-12"] = "counted"
	organization = &billedOrganization{teams: "address,team\nleft@example.com,Web\nalso@example.com,Web\n"}
	code, said = stub.bring(t, organization, nil, "--teams", "-")
	if want := "costroid: 2027-01: 1 person has no team in the file, so that part of the bill names none\n"; code != 0 || !strings.Contains(said, want) {
		t.Errorf("exit %d, want 0 and %q: %s", code, want, said)
	}

	organization = &billedOrganization{}
	if code, said = stub.bring(t, organization, nil); code != 0 || organization.wanted != 0 {
		t.Errorf("exit %d and people were asked for %d times with no file of teams: %s", code, organization.wanted, said)
	}
}

func TestAKeyThatMayNotListTheWorkspacesIsSaidOnce(t *testing.T) {
	stub := newProviderBillPlatform(t)
	stub.held["2026-12"] = "counted"
	code, said := stub.bring(t, &billedOrganization{workspace: "wrkspc_01"}, nil)
	if want := "costroid: the key in ANTHROPIC_ADMIN_KEY may not list the workspaces, so the bill names each by its id\n"; code != 0 || strings.Count(said, want) != 1 {
		t.Errorf("exit %d, want 0 and once %q: %s", code, want, said)
	}
	at := slices.IndexFunc(stub.seen, func(request seenRequest) bool { return request.method == http.MethodPut })
	if body := string(stub.seen[at].body); !strings.Contains(body, ",wrkspc_01,wrkspc_01,") {
		t.Errorf("the row does not name the workspace by its id: %s", body)
	}
}

func TestABillIsNotBroughtWithoutTheTeamsItWasAskedFor(t *testing.T) {
	folder := t.TempDir()
	for _, test := range []struct{ name, file, says string }{
		{"no such file", "", "no such file or directory"},
		{"an address twice", "address,team\nada.byron@example.com,Web\nada.byron@example.com,Data\n", "line 3 names a person whom line 2 names already"},
		{"a person's name for a team", "address,team\nada.byron@example.com,Ada Byron\n", "line 2 of the file of teams has a person's name where the team stands"},
	} {
		path := filepath.Join(folder, "teams.csv")
		if test.file != "" {
			if err := os.WriteFile(path, []byte(test.file), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		stub := newProviderBillPlatform(t)
		stub.held["2026-12"] = "counted"
		code, said := stub.bring(t, &billedOrganization{}, nil, "--teams", path)
		if code != exitRejected || !strings.Contains(said, test.says) || len(stub.sent()) != 0 {
			t.Errorf("%s: exit %d after %v, want 1, nothing sent and %q: %s", test.name, code, stub.sent(), test.says, said)
		}
		if got := stub.lastRun(t); got != "failed bill_refused <nil> "+billRunNow {
			t.Errorf("%s: the run says %q", test.name, got)
		}
	}
}

func TestTheListKeepsTheTeamsItHasAndAddsWhoIsNew(t *testing.T) {
	path := filepath.Join(t.TempDir(), "teams.csv")
	stub := newProviderBillPlatform(t)
	organization := &billedOrganization{}
	list := func(want int, says string, quiet ...string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		now, _ := time.Parse(time.RFC3339, billRunNow)
		code := billThrough(t.Context(), append([]string{"anthropic", "--list-people", path}, quiet...), billWorld{
			getenv: func(name string) string {
				return map[string]string{anthropicKeyVariable: sentinelKey, platformVariable: stub.server.URL, platformTokenVariable: testIntegrationToken}[name]
			},
			client: organization, waits: []time.Duration{0}, now: func() time.Time { return now }, platform: stub.server.Client(), pace: testPace,
		}, stdio{stdin: strings.NewReader(""), stdout: &stdout, stderr: &stderr})
		said := stdout.String() + stderr.String()
		if code != want || !strings.Contains(said, says) || strings.Contains(said, "example.com") {
			t.Errorf("exit %d, want %d and %q with nobody named: %s", code, want, says, said)
		}
	}
	holds := func(want string) {
		t.Helper()
		if data, _ := os.ReadFile(path); string(data) != want {
			t.Errorf("the file holds %q, want %q", data, want)
		}
	}

	organization.people = []string{}
	list(0, "Anthropic names nobody who cost something, so "+path+" is not written")
	if _, err := os.Stat(path); err == nil {
		t.Error("a list of nobody was written")
	}
	organization.people = nil
	list(0, path+": 1 added, 1 in all, 1 with no team")
	holds("address,team\nada.byron@example.com,\n")
	list(0, "", "-q")
	if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Errorf("others may read the list: %v %v", info.Mode(), err)
	}

	const typed = "address,team\nada.byron@example.com,\"Web, and more\"\nleft@example.com,Data"
	if err := os.WriteFile(path, []byte(typed), 0o600); err != nil {
		t.Fatal(err)
	}
	organization.people = []string{"new@example.com", "ADA.Byron@example.com"}
	list(0, path+": 1 added, 3 in all, 1 with no team")
	const kept = typed + "\nnew@example.com,\n"
	holds(kept)
	list(0, path+": 0 added, 3 in all, 1 with no team")
	holds(kept)

	organization.status = http.StatusUnauthorized
	list(1, "Anthropic refused the key")
	holds(kept)
	const broken = "address,team\n,Web\n"
	if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	asked := organization.asked
	list(1, "the list in "+path+" could not be read, so nobody was added to it: line 2 has a team and no address")
	holds(broken)
	if organization.asked != asked {
		t.Error("Anthropic was asked for a list that cannot be written")
	}
	if len(stub.seen) != 0 {
		t.Errorf("Costroid Platform was asked %d times by a run that lists people", len(stub.seen))
	}
}

func TestATokenThatEndedIsSaidBeforeTheProviderIsAsked(t *testing.T) {
	for name, test := range map[string]struct {
		refuse turn
		token  string
		says   string
	}{
		"ended":        {turn{http.StatusUnauthorized, "AUTH_TOKEN_INVALID"}, "", "costroid: Costroid Platform refused the token in COSTROID_PLATFORM_TOKEN, because it ended, was revoked or was never issued: issue a new one there and put it in its place\n"},
		"not mounted":  {turn{http.StatusNotFound, "NOT_FOUND"}, "", "it does not speak integration/v0.20, or its integration is not open\n"},
		"another kind": {turn{}, `{"scopes":["rows:write"],"expires_at":"2027-04-01T00:00:00Z"}`, "costroid: the token in COSTROID_PLATFORM_TOKEN does not hold bills:write, so it can send no bill\n"},
	} {
		stub := newProviderBillPlatform(t)
		if test.refuse.status != 0 {
			stub.refuse["GET /tokens/current"] = test.refuse
		} else {
			stub.token = test.token
		}
		organization := &billedOrganization{}
		code, said := stub.bring(t, organization, nil)
		if code != exitRejected || !strings.HasSuffix(said, test.says) || organization.asked != 0 || len(stub.sent()) != 0 {
			t.Errorf("%s: exit %d, the provider was asked %d times: %s", name, code, organization.asked, said)
		}
	}

	stub := newProviderBillPlatform(t)
	stub.token = strings.Replace(stub.token, "2027-04-01", "2027-01-20", 1)
	if code, said := stub.bring(t, &billedOrganization{}, nil); code != 0 || !strings.HasSuffix(said, "costroid: warning: the token in COSTROID_PLATFORM_TOKEN ends on 2027-01-20. Issue a new one before then, or the bill stops coming\n") {
		t.Errorf("exit %d, and the log does not say that the token ends: %s", code, said)
	}
}

func TestAFileThatWaitsIsAWarningAndOneThatCannotBeReadAFailure(t *testing.T) {
	stub := newProviderBillPlatform(t)
	stub.held["2026-12"] = "counted"
	stub.verdict["2027-01"] = "waiting"
	code, said := stub.bring(t, &billedOrganization{}, nil)
	if want := "costroid: warning: 2027-01 through 2027-01-12, 1 row: the file waits for an answer on Costroid Platform's Uploads page, because it holds fewer days or a smaller sum than the file that counts\n"; code != 0 || !strings.Contains(said, want) {
		t.Errorf("exit %d, want 0 and %q: %s", code, want, said)
	} else if page := readFile(t, filepath.Join(repositoryRoot, "docs", "bill.md")); !strings.Contains(strings.Replace(page, "151 rows", "1 row", 1), want) {
		t.Errorf("docs/bill.md does not show what the run says: %s", want)
	}
	stub = newProviderBillPlatform(t)
	stub.held["2026-12"] = "counted"
	stub.verdict["2027-01"] = "failed"
	code, said = stub.bring(t, &billedOrganization{}, nil)
	if got := stub.lastRun(t); code != exitRejected || !strings.HasPrefix(got, "failed bill_refused") {
		t.Errorf("exit %d and the run says %q, want 1 and bill_refused: %s", code, got, said)
	}
}

func TestOutWritesTheFilesAndSendsNothing(t *testing.T) {
	stub := newProviderBillPlatform(t)
	folder := filepath.Join(t.TempDir(), "bills")
	code, said := stub.bring(t, &billedOrganization{}, map[string]string{platformTokenVariable: "", platformVariable: ""}, "--source", "anthropic-research", "--out", folder)
	if code != 0 || len(stub.seen) != 0 {
		t.Fatalf("exit %d after %d requests to the platform: %s", code, len(stub.seen), said)
	}
	files, err := os.ReadDir(folder)
	if err != nil || len(files) != 12 || files[11].Name() != "anthropic-research-2027-01-focus-1.5.csv" {
		t.Errorf("the folder holds %v, error %v", files, err)
	}
	for _, file := range files {
		if strings.Contains(readFile(t, filepath.Join(folder, file.Name())), sentinelKey) {
			t.Errorf("%s holds the admin key", file.Name())
		}
	}
}

func TestBillRefusesACommandLineThatIsWrong(t *testing.T) {
	account := []string{"--account-id", "org-1", "--account-name", "Example Inc"}
	for _, args := range [][]string{
		account,
		append([]string{"gemini"}, account...),
		{"anthropic", "--account-id", "org-1"},
		append([]string{"anthropic", "--source", "openai"}, account...),
		append([]string{"anthropic", "--source", "anthropic-Research"}, account...),
		append([]string{"anthropic", "again"}, account...),
		append([]string{"openai", "--teams", "teams.csv"}, account...),
		{"openai", "--list-people", "teams.csv"},
		{"anthropic", "--list-people", ""},
		{"anthropic", "--list-people", "-"},
		append([]string{"anthropic", "--list-people", "teams.csv"}, account...),
		append([]string{"anthropic", "--teams", ""}, account...),
		append([]string{"anthropic", "--team-tag", "squad"}, account...),
		append([]string{"anthropic", "--teams", "teams.csv", "--team-tag", "anthropic/product"}, account...),
	} {
		var stdout, stderr bytes.Buffer
		if code := billThrough(t.Context(), args, billWorld{}, stdio{stdout: &stdout, stderr: &stderr}); code != cli.ExitUsage {
			t.Errorf("%v exits %d, want 2: %s", args, code, stderr.String())
		}
	}
}
