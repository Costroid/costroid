package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/Costroid/costroid/internal/docstest"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/usagereading"
)

const readingsPath = "/api/integration/v0.13/usage-readings"

// billStub answers POST /usage-readings: a quantity for each SKU asked of a
// resource, in turn, and the middle one of four others.
type billStub struct {
	*httptest.Server
	queries []usagereading.Query
	// firstDay is since when the bill holds each resource, and refuse, when
	// set, is the status and the code of every answer.
	firstDay string
	status   string
	refuse   turn
}

func newBillStub(t *testing.T) *billStub {
	t.Helper()
	asked, answered := contractSchema(t, contractV13, "UsageReadingQuery"), contractSchema(t, contractV13, "UsageReadingList")
	hold := func(schema *jsonschema.Schema, text []byte) {
		document, err := jsonschema.UnmarshalJSON(strings.NewReader(string(text)))
		if err == nil {
			err = schema.Validate(document)
		}
		if err != nil {
			t.Errorf("%s\nis not what the contract states: %v", text, err)
		}
	}
	b := &billStub{firstDay: "2026-10-01", status: "final"}
	b.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPost || r.URL.Path != readingsPath || r.Header.Get("Authorization") != "Bearer "+testIntegrationToken {
			t.Errorf("%s %s with %q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		if b.refuse.status != 0 {
			w.WriteHeader(b.refuse.status)
			io.WriteString(w, b.refuse.body)
			return
		}
		hold(asked, body)
		var query usagereading.Query
		if err := json.Unmarshal(body, &query); err != nil {
			t.Error(err)
		}
		b.queries = append(b.queries, query)
		month := "2026-11"
		list := usagereading.List{ReadAt: "2026-12-15T09:00:00Z", Month: &month, MonthStatus: &b.status, Readings: []usagereading.Reading{}, Typical: []usagereading.Middle{}}
		for _, resource := range query.Resources {
			for n, sku := range resource.SKUIDs {
				list.Readings = append(list.Readings, usagereading.Reading{
					ResourceID: resource.ResourceIDs[0], Provider: resource.Provider, SKUID: sku, Quantity: []string{"96.5", "38", "812.4"}[n%3], Unit: "GigaBytes", FirstDay: b.firstDay,
				})
			}
		}
		for n, kind := range query.Typical {
			list.Typical = append(list.Typical, usagereading.Middle{Kind: kind, Quantity: []string{"30", "640", "88.2"}[n%3], Unit: "GB", Resources: 4})
		}
		text, _ := json.Marshal(list)
		hold(answered, text)
		w.Write(text)
	}))
	t.Cleanup(b.Close)
	return b
}

// gatewaysPlan is a plan with a NAT gateway that is there and one it makes.
func gatewaysPlan(t *testing.T) string {
	t.Helper()
	const values = `"connectivity_type":"public","availability_mode":"zonal","region":"eu-central-1"`
	configured, changed := []string{}, []string{}
	for name, change := range map[string]string{
		"main":   `"actions":["no-op"],"before":{"id":"nat-0abc",` + values + `},"after":{"id":"nat-0abc",` + values + `},"after_unknown":{}`,
		"second": `"actions":["create"],"before":null,"after":{` + values + `},"after_unknown":{"id":true}`,
	} {
		address := fmt.Sprintf(`"address":"aws_nat_gateway.%s","mode":"managed","type":"aws_nat_gateway","name":%q`, name, name)
		configured = append(configured, "{"+address+`,"provider_config_key":"aws"}`)
		changed = append(changed, "{"+address+`,"provider_name":"registry.terraform.io/hashicorp/aws","change":{`+change+"}}")
	}
	path := filepath.Join(t.TempDir(), "plan.json")
	text := `{"format_version":"1.2","terraform_version":"1.9.0","configuration":{"provider_config":{"aws":{"name":"aws","full_name":"registry.terraform.io/hashicorp/aws","expressions":{"region":{"constant_value":"eu-central-1"}}}},"root_module":{"resources":[` +
		strings.Join(configured, ",") + `]}},"resource_changes":[` + strings.Join(changed, ",") + `]}`
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestInfraUsageReadsTheBill(t *testing.T) {
	clearCI(t)
	bundle, plan, bill := estimatetest.Bundle(t), gatewaysPlan(t), newBillStub(t)
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	t.Setenv(platformTokenVariable, testIntegrationToken)
	usage := func(more ...string) (string, string) {
		t.Helper()
		code, stdout, stderr := execute(t, append([]string{"infra", "usage", "--plan", plan, "--prices", bundle}, more...)...)
		if code != 0 {
			t.Fatalf("exit %d: %s%s", code, stdout, stderr)
		}
		return stdout, stderr
	}
	stdout, _ := usage("--platform-url", bill.URL)
	const said = "3 quantities come from your bill of November 2026 and 3 from similar resources."
	if !strings.HasPrefix(stdout, said+"\nWrote 4 keys for 2 resources to costroid-usage.yaml, each empty until you fill it in.") {
		t.Fatalf("the command said %q", stdout)
	}
	text := readFile(t, "costroid-usage.yaml")
	inOrder(t, text, "\nversion: 2\nresources:\n", "\nbilled:\n  month: 2026-11\n  resources:\n    aws_nat_gateway.main:\n", "      data_processed_gb: 812.4\n",
		"\ntypical:\n  month: 2026-11\n  resources:\n    aws_nat_gateway.second:\n", "      data_processed_gb: {middle: 640, of: 4}\n")
	page := docstest.Place{Page: "docs/infrastructure.md", Heading: "Fill it from your bill", Language: "yaml"}
	if shown := strings.TrimSpace(docstest.At(t, root, page)[0]); !strings.HasSuffix(strings.TrimSpace(text), "\n"+shown) {
		t.Errorf("the guide shows\n%s\nand the file is\n%s", shown, text)
	}
	page.Language = "text"
	if shown := strings.TrimSpace(docstest.At(t, root, page)[0]); shown != said {
		t.Errorf("the guide shows %q, and the command said %q", shown, stdout)
	}
	if n := strings.Count(text, "data_processed_gb:"); n != 2 {
		t.Errorf("the key the bill gives stands %d times:\n%s", n, text)
	}
	if len(bill.queries) != 1 || len(bill.queries[0].Resources) != 1 || len(bill.queries[0].Typical) != 3 || len(bill.queries[0].Typical[0].WithSKUIDs) == 0 {
		t.Fatalf("the platform was asked %+v", bill.queries)
	}

	// The estimate reads both, and says so under its figure and in its rows.
	code, stdout, stderr := execute(t, "infra", "estimate", "--plan", plan, "--prices", bundle, "--at", "2026-12-15T00:00:00Z")
	if want := "\n" + said + "\n"; code != 0 || !strings.Contains(stdout, want) {
		t.Errorf("exit %d, without %q: %s%s", code, want, stdout, stderr)
	}
	if code, _, stderr := execute(t, "infra", "estimate", "--plan", plan, "--prices", bundle, "--at", "2026-12-15T00:00:00Z", "--out", "rows.jsonl"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	rows := readFile(t, "rows.jsonl")
	for want := range strings.Lines(strings.TrimSpace(docstest.At(t, root, page)[1])) {
		if want = strings.TrimSpace(want); !strings.Contains(rows, want) {
			t.Errorf("no row says %q:\n%s", want, rows)
		}
	}
	if note := readFile(t, estimateNotePath("rows.jsonl")); !strings.Contains(note, `"from_bill":[{"month":"2026-11","own":3,"similar":3}]`) {
		t.Errorf("the note is %s", note)
	}

	// Without the flag, and from a platform that does not answer, the bill's
	// quantities stay as they are.
	usage()
	for _, tc := range []struct {
		refuse turn
		want   string
	}{
		{turn{404, refusedWith("NOT_FOUND")}, "costroid: warning: no quantity was read from a bill: the platform does not speak integration/v0.13\n"},
		{turn{403, refusedWith("AUTH_TOKEN_SCOPE")}, "costroid: warning: no quantity was read from a bill: the integration token does not hold usage:read, so an administrator issues one that holds it alone\n"},
		{turn{200, `{"read_at":"2026-12-15T09:00:00Z","month":null,"month_status":null,"readings":[],"typical":[]}`}, "costroid: warning: no quantity was read from a bill: the platform holds no whole month of a bill yet\n"},
	} {
		bill.refuse = tc.refuse
		if _, stderr := usage("--platform-url", bill.URL); !strings.Contains(stderr, tc.want) {
			t.Errorf("%d: %q, want %q", tc.refuse.status, stderr, tc.want)
		}
	}
	if now := readFile(t, "costroid-usage.yaml"); now != text {
		t.Errorf("the file changed:\n%s", now)
	}
	bill.refuse = turn{}

	// A person's value stays, and the run says where the bill differs. A
	// resource that began within the month gives no month's use.
	own := strings.Replace(text, "\nresources:\n", "\nresources:\n  aws_nat_gateway:\n    data_processed_gb: 500\n", 1)
	if own == text {
		t.Fatal("the file has no resources")
	}
	if err := os.WriteFile("costroid-usage.yaml", []byte(own), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, stderr := usage("--platform-url", bill.URL); !strings.Contains(stderr, "costroid: note: your value stays in costroid-usage.yaml: aws_nat_gateway.main: data_processed_gb is 500 in the file and 812.4 on the bill\n") {
		t.Errorf("the run said %q", stderr)
	}
	if now := readFile(t, "costroid-usage.yaml"); strings.Count(now, "data_processed_gb:") != 1 || !strings.Contains(now, "      internet_egress_gb: 96.5\n") {
		t.Errorf("the file is\n%s", now)
	}
	bill.firstDay, bill.status = "2026-11-09", "provisional"
	stdout, stderr = usage("--platform-url", bill.URL)
	if !strings.HasPrefix(stdout, "2 quantities come from similar resources on your bill of November 2026. That bill can still change.\n") || !strings.Contains(stderr, "costroid: note: aws_nat_gateway.main has no value from the bill, as it began within 2026-11\n") {
		t.Errorf("the run said %q and %q", stdout, stderr)
	}
	if now := readFile(t, "costroid-usage.yaml"); strings.Contains(now, "billed:") || !strings.Contains(now, "    internet_egress_gb:\n") {
		t.Errorf("the file is\n%s", now)
	}
}

func TestInfraUsageKeepsTheTokenOutOfAPullRequest(t *testing.T) {
	clearCI(t)
	bundle, plan, bill := estimatetest.Bundle(t), gatewaysPlan(t), newBillStub(t)
	t.Chdir(t.TempDir())
	event := filepath.Join(t.TempDir(), "event.json")
	if err := os.WriteFile(event, []byte(describedEvent(t, nil, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		environment map[string]string
		address     string
		want        string
	}{
		"a pull request's job": {map[string]string{platformTokenVariable: testIntegrationToken, "GITHUB_ACTIONS": "true", "GITHUB_EVENT_NAME": "pull_request", "GITHUB_EVENT_PATH": event}, bill.URL, "infra usage reads no bill in a job that a pull request starts"},
		"no token":             {map[string]string{platformTokenVariable: ""}, bill.URL, "COSTROID_PLATFORM_TOKEN is not an integration token"},
		"no origin":            {map[string]string{platformTokenVariable: testIntegrationToken}, "http://example.com", "--platform-url must be an https origin"},
	} {
		t.Run(name, func(t *testing.T) {
			for key, value := range tc.environment {
				t.Setenv(key, value)
			}
			code, stdout, stderr := execute(t, "infra", "usage", "--plan", plan, "--prices", bundle, "--platform-url", tc.address)
			if code == 0 || stdout != "" || !strings.Contains(stderr, tc.want) {
				t.Errorf("exit %d: %s%s", code, stdout, stderr)
			}
		})
	}
	if len(bill.queries) != 0 {
		t.Errorf("the platform was asked %+v", bill.queries)
	}
}

// TestTheUnitOfABillIsReadAsItsPricesUnit reads a unit as each provider's
// bill writes it, and leaves one no price has as it is.
func TestTheUnitOfABillIsReadAsItsPricesUnit(t *testing.T) {
	for _, tc := range [][3]string{
		{"aws", "Hrs", "Hours"}, {"aws", "GB-Mo", "GB-Months"}, {"aws", "Hours", "Hours"},
		{"aws", "Lambda-GB-Seconds", "GB-Seconds"}, {"aws", "MiB/Second-Months", "MiBps-Months"}, {"aws", "GiB/Second-Months", "GiBps-Months"}, {"aws", "GB-Months", "GB-Months"},
		{"aws", "USW2-AmazonApiGatewayRequests", "Requests"}, {"aws", "Bananas", "Bananas"},
		{"azure", "10K", "10000 Units"}, {"azure", "1 Hour", "Hours"}, {"azure", "Units", "Units"},
		{"google", "gibibyte month", "GiB-Months"}, {"google", "hour", "Hours"}, {"google", "h", "h"},
	} {
		if got := billedUnit(tc[0], tc[1]); got != tc[2] {
			t.Errorf("%s of %s is %s, want %s", tc[1], tc[0], got, tc[2])
		}
	}
}
