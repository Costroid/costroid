package bill

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	anthropicCostPath       = "/v1/organizations/analytics/cost"
	anthropicUsagePath      = "/v1/organizations/analytics/usage"
	anthropicWorkspacesPath = "/v1/organizations/workspaces"
	openAICostsPath         = "/v1/organization/costs"
	openAIProjectsPath      = "/v1/organization/projects"

	sampleKey = "sample-admin-key-0123456789"
)

// answers is a provider that answers each path with its bodies in turn.
type answers struct {
	bodies map[string][]string
	asked  []*http.Request
}

func (a *answers) Do(request *http.Request) (*http.Response, error) {
	a.asked = append(a.asked, request)
	path := request.URL.Path
	if len(a.bodies[path]) == 0 {
		return nil, fmt.Errorf("%s was asked more often than there are pages", path)
	}
	body := a.bodies[path][0]
	a.bodies[path] = a.bodies[path][1:]
	status := http.StatusOK
	if number, found := strings.CutPrefix(body, "status "); found {
		if _, err := fmt.Sscan(number, &status); err != nil {
			return nil, err
		}
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func sample(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func at(t *testing.T, instant string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, instant)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func reader(provider *Provider, client *answers) *Reader {
	return &Reader{Provider: provider, Account: Account{"account-1", "Account One"}, Client: client, Key: sampleKey}
}

// The samples and the files they give are made ones. Another program wrote the
// files, from the same rules and before this one was written.
func TestTheSampleAnswersGiveTheBytesOfTheSampleFiles(t *testing.T) {
	openAIAccount := Account{"org-FixtureAiOrg00000000", "Costroid Fixture OpenAI Org"}
	for _, test := range []struct {
		provider *Provider
		account  Account
		month    string
		through  string
		bodies   map[string][]string
	}{
		{anthropic, Account{"11111111-2222-4333-8444-555555555555", "Costroid Fixture AI Org"}, "2026-11", "2026-11-30", map[string][]string{
			anthropicCostPath:       {"anthropic/cost-1.json", "anthropic/cost-2.json", "anthropic/products-1.json"},
			anthropicUsagePath:      {"anthropic/usage-1.json"},
			anthropicWorkspacesPath: {"anthropic/workspaces-1.json"},
		}},
		{openAI, openAIAccount, "2026-08", "2026-08-31", map[string][]string{
			openAICostsPath:    {"openai/costs-2026-08-1.json"},
			openAIProjectsPath: {"openai/projects-1.json", "openai/projects-2.json"},
		}},
		{openAI, openAIAccount, "2026-09", "2026-09-30", map[string][]string{
			openAICostsPath:    {"openai/costs-2026-09-1.json"},
			openAIProjectsPath: {"openai/projects-1.json", "openai/projects-2.json"},
		}},
		// The month whose costs name a model and a kind of token.
		{openAI, openAIAccount, "2026-10", "2026-10-06", map[string][]string{
			openAICostsPath:    {"openai/costs-2026-10-1.json"},
			openAIProjectsPath: {"openai/projects-1.json", "openai/projects-2.json"},
		}},
	} {
		t.Run(test.provider.Name+" "+test.month, func(t *testing.T) {
			client := &answers{bodies: map[string][]string{}}
			for path, files := range test.bodies {
				for _, file := range files {
					client.bodies[path] = append(client.bodies[path], sample(t, file))
				}
			}
			from := reader(test.provider, client)
			from.Account = test.account
			bill, err := from.Read(t.Context(), MonthOf(at(t, test.month+"-01T00:00:00Z")), at(t, "2026-12-24T06:00:00Z"))
			if err != nil {
				t.Fatal(err)
			}
			want := sample(t, test.provider.Name+"/"+test.month+".csv")
			if string(bill.File) != want {
				t.Errorf("the file differs:\n%s\nwant:\n%s", bill.File, want)
			}
			if rows := strings.Count(want, "\n") - 1; bill.Rows != rows {
				t.Errorf("%d rows, want %d", bill.Rows, rows)
			}
			if got := bill.Through.Format(time.DateOnly); got != test.through {
				t.Errorf("through %s, want %s", got, test.through)
			}
		})
	}
}

func reasonOf(err error) Reason {
	var failure *Failure
	if errors.As(err, &failure) {
		return failure.Reason
	}
	return ""
}

const costRow = `{"starting_at":"%[1]sT00:00:00Z","ending_at":"%[2]sT00:00:00Z","group":{"workspace_id":"ws-1","api_key_id":"key-1","model":"model-1","service_tier":"standard","speed":null,"cost_type":"tokens","token_type":"output_tokens"},"cost":{"amount":"%[3]s","list_amount":"%[3]s","currency":"USD"}}`

func costOn(t *testing.T, day, cents string) string {
	t.Helper()
	from := at(t, day+"T00:00:00Z")
	return fmt.Sprintf(costRow, day, from.AddDate(0, 0, 1).Format(time.DateOnly), cents)
}

func analyticsBody(stamp string, rows ...string) string {
	if stamp != "null" {
		stamp = `"` + stamp + `"`
	}
	return fmt.Sprintf(`{"data":[%s],"has_more":false,"next_page":null,"data_refreshed_at":%s}`, strings.Join(rows, ","), stamp)
}

const workspacesBody = `{"data":[{"id":"ws-1","name":"One"}],"has_more":false,"last_id":"ws-1"}`

// readAnalytics reads January 2027 from one cost answer and an empty usage
// answer of the same stamp.
func readAnalytics(t *testing.T, now, stamp string, rows ...string) (Bill, *answers, error) {
	t.Helper()
	client := &answers{bodies: map[string][]string{
		anthropicUsagePath:      {analyticsBody(stamp)},
		anthropicCostPath:       {analyticsBody(stamp, rows...), analyticsBody("null")},
		anthropicWorkspacesPath: {workspacesBody},
	}}
	bill, err := reader(anthropic, client).Read(t.Context(), MonthOf(at(t, "2027-01-01T00:00:00Z")), at(t, now))
	return bill, client, err
}

func TestARunningMonthIsAskedUpToTodayAndWrittenToTheLastWholeDay(t *testing.T) {
	rows := []string{costOn(t, "2027-01-11", "100"), costOn(t, "2027-01-12", "250")}
	bill, client, err := readAnalytics(t, "2027-01-13T06:00:00Z", "2027-01-13T04:00:00Z", rows...)
	if err != nil {
		t.Fatal(err)
	}
	if until := client.asked[0].URL.Query().Get("ending_at"); until != "2027-01-13T00:00:00Z" {
		t.Errorf("asked until %s, want today's first instant", until)
	}
	if through := bill.Through.Format(time.DateOnly); bill.Rows != 2 || through != "2027-01-12" {
		t.Errorf("%d rows through %s, want 2 through 2027-01-12", bill.Rows, through)
	}

	// Anthropic says its figures are whole to a moment of the 12th, so that day waits for the next run.
	bill, _, err = readAnalytics(t, "2027-01-13T06:00:00Z", "2027-01-12T20:00:00Z", rows...)
	if err != nil {
		t.Fatal(err)
	}
	if through := bill.Through.Format(time.DateOnly); bill.Rows != 1 || through != "2027-01-11" {
		t.Errorf("%d rows through %s, want 1 through 2027-01-11", bill.Rows, through)
	}
	if strings.Contains(string(bill.File), "2027-01-12T00:00:00Z,2027-01-13") || strings.Contains(string(bill.File), "2.50") {
		t.Errorf("the day that is not whole was written:\n%s", bill.File)
	}
}

func TestAMonthWithNoWholeDayIsNotAskedFor(t *testing.T) {
	client := &answers{}
	bill, err := reader(openAI, client).Read(t.Context(), MonthOf(at(t, "2027-01-01T00:00:00Z")), at(t, "2027-01-01T23:59:59Z"))
	if err != nil || bill.File != nil || len(client.asked) != 0 {
		t.Errorf("bill %v, error %v and %d requests, want none", bill, err, len(client.asked))
	}
}

func TestAMonthThatCostNothingHasNoFile(t *testing.T) {
	for _, stamp := range []string{"null", "2027-01-13T04:00:00Z"} {
		bill, _, err := readAnalytics(t, "2027-01-13T06:00:00Z", stamp)
		if err != nil || bill.File != nil || bill.Rows != 0 {
			t.Errorf("stamp %s: bill %v, error %v, want no file", stamp, bill, err)
		}
		if reached := !bill.Through.IsZero(); reached != (stamp != "null") {
			t.Errorf("stamp %s: through %s", stamp, bill.Through)
		}
	}
}

func TestAnAnswerThatIsNoExactBillIsRefused(t *testing.T) {
	whole := costOn(t, "2027-01-11", "100")
	for name, rows := range map[string][]string{
		"a row twice":                {whole, whole},
		"a day of another month":     {costOn(t, "2026-12-31", "100")},
		"an amount below zero":       {costOn(t, "2027-01-11", "-1")},
		"an amount with an exponent": {costOn(t, "2027-01-11", "1e2")},
		"an unknown kind of cost":    {strings.Replace(whole, `"tokens"`, `"seats"`, 1)},
		"an unknown kind of token":   {strings.Replace(whole, `"output_tokens"`, `"thought_tokens"`, 1)},
		"a group left out":           {strings.Replace(whole, `"api_key_id":"key-1",`, ``, 1)},
		"no list price":              {strings.Replace(whole, `"list_amount":"100",`, ``, 1)},
		"a name twice":               {strings.Replace(whole, `"amount":"100"`, `"amount":"100","amount":"900"`, 1)},
		"a workspace not listed":     {strings.Replace(whole, `"ws-1"`, `"ws-2"`, 1)},
		"half a day":                 {strings.Replace(whole, "2027-01-12T00", "2027-01-11T12", 1)},
	} {
		bill, _, err := readAnalytics(t, "2027-01-13T06:00:00Z", "2027-01-13T04:00:00Z", rows...)
		if reasonOf(err) != AnswerNotRead || bill.File != nil {
			t.Errorf("%s: error %v, want the answer refused", name, err)
		}
	}
	if _, _, err := readAnalytics(t, "2027-01-13T06:00:00Z", "null", whole); reasonOf(err) != AnswerNotRead {
		t.Errorf("figures under no stamp: error %v, want the answer refused", err)
	}
}

// On Claude Enterprise a flat fee can be a token's cost of no model, and no row
// names a workspace, because its key may not list them.
func TestACostOfNoModelIsKeptAndNamesNone(t *testing.T) {
	of := func(model, cents string) string {
		row := strings.Replace(costOn(t, "2027-01-11", cents), `"model-1"`, model, 1)
		return strings.Replace(strings.Replace(row, `"ws-1"`, `null`, 1), `"key-1"`, `null`, 1)
	}
	bill, client, err := readAnalytics(t, "2027-01-13T06:00:00Z", "2027-01-13T04:00:00Z", of(`null`, "4128"), of(`"no-model"`, "50"), of(`"model-1"`, "7"))
	if err != nil {
		t.Fatal(err)
	}
	const details = `""TokenDirection"":""Output"",""x_ServiceTier"":""standard""}"`
	for _, want := range []struct{ cost, end string }{
		{"41.28", `,tokens,"{` + details + `,tokens|output_tokens|standard|,,,,tokens`},
		{"0.50", `,tokens,"{` + details + `,tokens|output_tokens|standard|,,,,tokens`},
		{"0.07", `,model-1,"{""ModelId"":""model-1"",` + details + `,model-1|output_tokens|standard|,,,,tokens`},
	} {
		if !slices.ContainsFunc(strings.Split(string(bill.File), "\n"), func(row string) bool {
			return strings.HasPrefix(row, want.cost+",") && strings.HasSuffix(row, want.end)
		}) {
			t.Errorf("no row of %s ends on %s:\n%s", want.cost, want.end, bill.File)
		}
	}
	for _, request := range client.asked {
		if request.URL.Path == anthropicWorkspacesPath {
			t.Error("the workspaces were asked for, and no row names one")
		}
	}
	if bill.Rows != 3 || bill.NamedByID {
		t.Errorf("%d rows, named by id %v, want 3 rows and no such word", bill.Rows, bill.NamedByID)
	}
}

// A flat fee stands beside usage of no model, and pays for none of it.
func TestAFlatFeeTakesNoCountOfTokens(t *testing.T) {
	unnamed := strings.NewReplacer(`"model-1"`, `null`, `"ws-1"`, `null`, `"key-1"`, `null`)
	const usage = `{"starting_at":"2027-01-11T00:00:00Z","ending_at":"2027-01-12T00:00:00Z","group":{"workspace_id":%s,"api_key_id":%s,"model":%s,"service_tier":"standard","speed":null},"usage":{"uncached_input_tokens":0,"cache_creation":{"ephemeral_1h_input_tokens":0,"ephemeral_5m_input_tokens":0},"cache_read_input_tokens":0,"output_tokens":1200,"server_tool_use":{"web_search_requests":0}}}`
	client := &answers{bodies: map[string][]string{
		anthropicUsagePath:      {analyticsBody("2027-01-13T04:00:00Z", fmt.Sprintf(usage, "null", "null", "null"), fmt.Sprintf(usage, `"ws-1"`, `"key-1"`, `"model-1"`))},
		anthropicCostPath:       {analyticsBody("2027-01-13T04:00:00Z", unnamed.Replace(costOn(t, "2027-01-11", "4128")), costOn(t, "2027-01-11", "7")), analyticsBody("null")},
		anthropicWorkspacesPath: {workspacesBody},
	}}
	bill, err := reader(anthropic, client).Read(t.Context(), MonthOf(at(t, "2027-01-01T00:00:00Z")), at(t, "2027-01-13T06:00:00Z"))
	if err != nil || bill.Rows != 2 {
		t.Fatalf("%d rows, error %v", bill.Rows, err)
	}
	for _, row := range strings.Split(string(bill.File), "\n") {
		if strings.HasPrefix(row, "41.28,") && !strings.HasSuffix(row, ",tokens|output_tokens|standard|,,,,tokens") {
			t.Errorf("the flat fee states a count: %s", row)
		}
		if strings.HasPrefix(row, "0.07,") && !strings.Contains(row, ",1200,Tokens,") {
			t.Errorf("the model's cost states no count: %s", row)
		}
	}
}

func TestAKeyThatMayNotListTheWorkspacesStillBringsTheBill(t *testing.T) {
	for status, reason := range map[string]Reason{"status 403": "", "status 401": KeyRefused, "status 400": AnswerNotRead} {
		client := &answers{bodies: map[string][]string{
			anthropicUsagePath:      {analyticsBody("2027-01-13T04:00:00Z")},
			anthropicCostPath:       {analyticsBody("2027-01-13T04:00:00Z", costOn(t, "2027-01-11", "100"), costOn(t, "2027-01-12", "100")), analyticsBody("null")},
			anthropicWorkspacesPath: {status},
		}}
		bill, err := reader(anthropic, client).Read(t.Context(), MonthOf(at(t, "2027-01-01T00:00:00Z")), at(t, "2027-01-14T06:00:00Z"))
		if reasonOf(err) != reason || (reason == "") != (err == nil) {
			t.Errorf("%s: error %v, want %q", status, err, reason)
		}
		if reason == "" && (!bill.NamedByID || strings.Count(string(bill.File), ",ws-1,ws-1,") != 2) {
			t.Errorf("%s: named by id %v:\n%s", status, bill.NamedByID, bill.File)
		}
	}
}

func openAIBody(results string) string {
	return fmt.Sprintf(`{"data":[{"start_time":1799625600,"end_time":1799712000,"results":[%s]}],"has_more":false,"next_page":null}`, results)
}

func readCosts(t *testing.T, results string) (Bill, error) {
	t.Helper()
	client := &answers{bodies: map[string][]string{
		openAICostsPath:    {openAIBody(results)},
		openAIProjectsPath: {`{"data":[{"id":"proj_1","name":"One"}],"has_more":false}`},
	}}
	return reader(openAI, client).Read(t.Context(), MonthOf(at(t, "2027-01-01T00:00:00Z")), at(t, "2027-01-13T06:00:00Z"))
}

func TestOpenAIsFiguresKeepEveryDigitTheyWereWrittenWith(t *testing.T) {
	bill, err := readCosts(t, `{"amount":{"value":0.13080438340307526,"currency":"usd"},"line_item":"model-1, input","project_id":"proj_1","quantity":"12.50","quantity_unit":"1000_tokens"}`)
	if err != nil {
		t.Fatal(err)
	}
	_, row, _ := strings.Cut(string(bill.File), "\n")
	for _, cell := range []string{"0.13080438340307526,account-1,Account One,USD,", ",12500,Tokens,", ",12.5,1000 Tokens,", ",proj_1,One,1000_tokens\n"} {
		if !strings.Contains(row, cell) {
			t.Errorf("the row lacks %q: %s", cell, row)
		}
	}
	for name, result := range map[string]string{
		"no line item":                  `{"amount":{"value":1,"currency":"usd"},"line_item":null,"project_id":null}`,
		"a credit":                      `{"amount":{"value":-1,"currency":"usd"},"line_item":"a","project_id":null}`,
		"a list price of another money": `{"amount":{"value":1,"currency":"usd"},"list_amount":{"value":1,"currency":"eur"},"line_item":"a","project_id":null}`,
		"a quantity that is no number":  `{"amount":{"value":1,"currency":"usd"},"line_item":"a","project_id":null,"quantity":"many"}`,
		"a model that is no text":       `{"amount":{"value":1,"currency":"usd"},"line_item":"a","project_id":null,"model":1}`,
		"a project not listed":          `{"amount":{"value":1,"currency":"usd"},"line_item":"a","project_id":"proj_2"}`,
	} {
		if _, err := readCosts(t, result); reasonOf(err) != AnswerNotRead {
			t.Errorf("%s: error %v, want the answer refused", name, err)
		}
	}
}

func TestAKeyThatIsRefusedIsAskedOnceAndASilentProviderAgain(t *testing.T) {
	month, now := MonthOf(at(t, "2027-01-01T00:00:00Z")), at(t, "2027-01-13T06:00:00Z")
	costs := openAIBody("")
	for _, test := range []struct {
		name   string
		bodies []string
		asked  int
		reason Reason
	}{
		{"refused", []string{"status 401"}, 1, KeyRefused},
		{"not allowed", []string{"status 403"}, 1, KeyRefused},
		{"moved", []string{"status 302"}, 1, AnswerNotRead},
		{"unknown", []string{"status 400"}, 1, AnswerNotRead},
		{"busy, then well", []string{"status 429", "status 503", costs}, 3, ""},
		{"down", []string{"status 500", "status 500", "status 500"}, 3, ProviderUnavailable},
		{"no connection", nil, 3, ProviderUnavailable},
	} {
		client := &answers{bodies: map[string][]string{openAICostsPath: test.bodies}}
		from := reader(openAI, client)
		from.Waits = []time.Duration{0, 0}
		_, err := from.Read(t.Context(), month, now)
		if reasonOf(err) != test.reason || (test.reason == "") != (err == nil) || len(client.asked) != test.asked {
			t.Errorf("%s: error %v after %d requests, want %q after %d", test.name, err, len(client.asked), test.reason, test.asked)
		}
		if err != nil && strings.Contains(err.Error(), sampleKey) {
			t.Errorf("%s: the error holds the key: %v", test.name, err)
		}
	}
}

func TestPagesThatNeverEndOrNameNoNextOneAreRefused(t *testing.T) {
	month, now := MonthOf(at(t, "2027-01-01T00:00:00Z")), at(t, "2027-01-13T06:00:00Z")
	page := func(place string) string {
		return `{"data":[],"has_more":true,"next_page":` + place + `}`
	}
	for name, bodies := range map[string][]string{
		"none named":     {page("null")},
		"an empty name":  {page(`""`)},
		"the same again": {page(`"p2"`), page(`"p2"`)},
	} {
		client := &answers{bodies: map[string][]string{openAICostsPath: bodies}}
		if _, err := reader(openAI, client).Read(t.Context(), month, now); reasonOf(err) != AnswerNotRead {
			t.Errorf("%s: error %v, want the answer refused", name, err)
		}
	}
}

func TestAFigureIsShiftedAndNeverRounded(t *testing.T) {
	for _, test := range []struct {
		figure figure
		shift  int
		want   string
	}{
		{"425e-2", 0, "4.25"},
		{"1.5e+3", 0, "1500"},
		{"1.80000", 0, "1.8"},
		{"-0.0", 0, "0"},
		{"0.0125", 3, "12.5"},
		{"12", 3, "12000"},
		{"5E-05", 0, "0.00005"},
		{"100e-0002", 0, "1"},
	} {
		if got, ok := test.figure.exact(test.shift); !ok || got != test.want {
			t.Errorf("%s shifted by %d is %q, %t, want %q", test.figure, test.shift, got, ok, test.want)
		}
	}
	for _, refused := range []figure{"", "-1", "01", "1.", ".5", "1e", "1e100", "NaN", " 1", "+1", "1,000"} {
		if got, ok := refused.exact(0); ok {
			t.Errorf("%q was read as %s", refused, got)
		}
	}
	for cents, want := range map[string]string{"199.9891": "1.999891", "75": "0.75", "100": "1.00", "0": "0.00"} {
		if got, ok := shiftLeft(cents, 2); !ok || got != want {
			t.Errorf("%s cents are %q, %t, want %s", cents, got, ok, want)
		}
	}
	for text, whole := range map[figure]bool{"9007199254740991": true, "9007199254740992": false, "1.5": false, "1e3": true} {
		if _, ok := text.count(); ok != whole {
			t.Errorf("%s as a count: %t, want %t", text, ok, whole)
		}
	}
}

func TestACellIsQuotedOnlyWhereItMustBe(t *testing.T) {
	for value, want := range map[string]string{
		"":           "",
		"plain text": "plain text",
		"a,b":        `"a,b"`,
		`a "b"`:      `"a ""b"""`,
		"a\nb":       "\"a\nb\"",
		" a":         `" a"`,
		"a\u00a0":    "\"a\u00a0\"",
		"\ufeffa":    "\"\ufeffa\"",
		"a\u0085":    "a\u0085",
	} {
		if got := csvCell(value); got != want {
			t.Errorf("%q is written %q, want %q", value, got, want)
		}
	}
	if compareText("\U0001F600", "\uFFFD") >= 0 {
		t.Error("a character past U+FFFF sorts by its surrogates, before U+FFFD")
	}
}

func TestAnAccountIsNamed(t *testing.T) {
	for _, account := range []Account{{"", "One"}, {"1", "  "}, {"1", "One\nTwo"}} {
		if account.Check() == nil {
			t.Errorf("%+v was taken", account)
		}
	}
}

func TestAnthropicReachesBackAYearAndNotBefore2026(t *testing.T) {
	now := at(t, "2026-12-24T06:00:00Z")
	for month, reached := range map[string]bool{"2026-01": true, "2025-12": false} {
		if got := anthropic.Reaches(MonthOf(at(t, month+"-01T00:00:00Z")), now); got != reached {
			t.Errorf("%s: %t, want %t", month, got, reached)
		}
	}
	if anthropic.Reaches(MonthOf(at(t, "2026-01-01T00:00:00Z")), at(t, "2027-01-13T00:00:00Z")) {
		t.Error("a month a year back is past Anthropic's reach")
	}
}
