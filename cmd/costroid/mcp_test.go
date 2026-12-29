package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/mcpserver"
	"github.com/Costroid/costroid/internal/server"
	"github.com/Costroid/costroid/internal/status"
	"github.com/Costroid/costroid/internal/store"
)

// lockedBuffer is stderr for a command that runs on another goroutine.
type lockedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(data)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

// serveMCP runs costroid mcp with args in this process and connects the SDK's
// own client to its stdin and stdout. The command must exit 0 when the client
// closes.
func serveMCP(t *testing.T, args ...string) *mcp.ClientSession {
	t.Helper()
	serverIn, clientOut := io.Pipe()
	clientIn, serverOut := io.Pipe()
	stderr := &lockedBuffer{}
	exited := make(chan int, 1)
	go func() {
		code := dispatch(context.Background(), append([]string{"mcp"}, args...), serverIn, serverOut, stderr)
		serverOut.Close()
		exited <- code
	}()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).
		Connect(context.Background(), &mcp.IOTransport{Reader: clientIn, Writer: clientOut}, nil)
	if err != nil {
		t.Fatalf("%v: %s", err, stderr)
	}
	t.Cleanup(func() {
		session.Close()
		if code := <-exited; code != 0 {
			t.Errorf("costroid mcp exited %d: %s", code, stderr)
		}
	})
	return session
}

// callText calls a tool and returns its answer as the server wrote it.
func callText(t *testing.T, session *mcp.ClientSession, name string, arguments any) string {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var parts []string
	for _, content := range result.Content {
		if typed, ok := content.(*mcp.TextContent); ok {
			parts = append(parts, typed.Text)
		}
	}
	answer := strings.Join(parts, "\n")
	if result.IsError {
		t.Fatalf("%s failed: %s", name, answer)
	}
	return answer
}

func TestStdioServerListsFiveReadOnlyTools(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "costroid")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v: %s", err, output)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).
		Connect(ctx, &mcp.CommandTransport{Command: exec.Command(binary, "mcp")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if name := session.InitializeResult().ServerInfo.Name; name != "costroid" {
		t.Errorf("the binary names itself %q", name)
	}
	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s does not state that it only reads", tool.Name)
		}
	}
	slices.Sort(names)
	if want := []string{"change_cost", "ledger_pull", "policy_check", "pull_result", "run_status"}; !slices.Equal(names, want) {
		t.Errorf("the binary lists %v, want %v", names, want)
	}
}

func TestMCPCommandReadsTheStatusFileTheVariableNames(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "costroid-status.json")
	t.Setenv(status.FileVariable, missing)
	answer := callText(t, serveMCP(t), mcpserver.RunStatus, map[string]any{})
	if want := `{"status":null,"missing":"no status file at ` + missing + `: no costroid run has started an agent in this job"}`; answer != want {
		t.Errorf("run_status answered %s, want %s", answer, want)
	}
}

func TestPullResultReadsCheckRunNotComment(t *testing.T) {
	stub := reportEnvironment(t, pullRequestEvent())
	stub.Head = headCommit
	stub.Files[configFile] = "comment:\n  show_cost: false\n"
	stub.SetPrivate(false)
	if code, _, stderr := execute(t, "report", "--rows", realRows); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if len(stub.Checks) != 1 || len(stub.Comments) != 1 {
		t.Fatalf("%d checks, %d comments", len(stub.Checks), len(stub.Comments))
	}
	copied := commentBlock(t, stub.Comments[0].Body)
	if !strings.Contains(copied, `"amounts": "withheld"`) {
		t.Fatalf("the comment's copy does not withhold amounts:\n%s", copied)
	}
	before := len(stub.Requests)
	var answer struct {
		CheckRun int64           `json:"check_run"`
		Result   json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal([]byte(callText(t, serveMCP(t), mcpserver.PullResult, map[string]any{"pull_request": 7})), &answer); err != nil {
		t.Fatal(err)
	}
	check := stub.Checks[0]
	if answer.CheckRun != check.ID || string(answer.Result) != compactJSON(t, checkBlock(t, check.Text)) {
		t.Errorf("pull_result answered check run %d\n%s\nthe check run carries %d\n%s", answer.CheckRun, answer.Result, check.ID, checkBlock(t, check.Text))
	}
	for _, request := range stub.Requests[before:] {
		if !strings.HasPrefix(request, "GET ") || strings.Contains(request, "/comments") {
			t.Errorf("pull_result asked %s", request)
		}
	}
}

// TestMCPHelpNamesTheRepositoryResultReads holds the help of costroid mcp to
// the places costroid result reads the repository from, which pull_result
// shares.
func TestMCPHelpNamesTheRepositoryResultReads(t *testing.T) {
	const clause = "the repository from --repo, else GITHUB_REPOSITORY, else the GitHub repository the git remote origin names, or the only remote"
	for name, help := range map[string]string{"result": resultHelp, "mcp": mcpHelp} {
		if !strings.Contains(strings.Join(strings.Fields(help), " "), clause) {
			t.Errorf("costroid %s's help does not say it reads %s", name, clause)
		}
	}
}

// inRepository makes a git repository the working directory, as costroid
// mcp is started in one, and copies the run's rows into it: policy_check
// reads files inside that repository alone. It returns the root and the
// rows file's path.
func inRepository(t *testing.T) (root, rows string) {
	t.Helper()
	root = gitRepository(t)
	t.Chdir(root)
	rows = filepath.Join(root, "rows.jsonl")
	writeFile(t, rows, string(readFile(t, filepath.Join(sourceDir, realRows))))
	return root, rows
}

func TestPolicyCheckMatchesPolicyCommand(t *testing.T) {
	const at = "2026-11-06T00:00:00Z"
	root, repositoryRows := inRepository(t)
	for name, test := range map[string]struct {
		config, added, conclusion string
	}{
		"over the budget, warn-only":     {overBudget, "", "neutral"},
		"over the budget, enforced":      {overBudget, "2026-10-01T00:00:00Z", "failure"},
		"under the budget, unproven":     {"policy:\n  run_budget_usd: \"5\"\n  max_run_cost_usd: \"1\"\n", "2026-10-01T00:00:00Z", "neutral"},
		"no policy":                      {"comment:\n  show_cost: true\n", "", "neutral"},
		"a model off the allowlist":      {"policy:\n  models: [\"gpt-5.5\"]\n", "2026-10-01T00:00:00Z", "failure"},
		"a rows file that does not read": {overBudget, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			dir, err := os.MkdirTemp(root, "base-")
			if err != nil {
				t.Fatal(err)
			}
			config := filepath.Join(dir, "base.yml")
			writeFile(t, config, test.config)
			rows := repositoryRows
			if test.conclusion == "" {
				rows = filepath.Join(root, "absent.jsonl")
			}
			args := []string{"policy", "--rows", rows, "--config", config, "--at", at, "--json"}
			arguments := map[string]any{"rows": rows, "config": config, "at": at}
			if test.added != "" {
				args = append(args, "--workflow-added", test.added)
				arguments["workflow_added"] = test.added
			}
			code, stdout, stderr := execute(t, args...)
			result, err := serveMCP(t).CallTool(context.Background(), &mcp.CallToolParams{Name: mcpserver.PolicyCheck, Arguments: arguments})
			if err != nil {
				t.Fatal(err)
			}
			answer := result.Content[0].(*mcp.TextContent).Text
			if test.conclusion == "" {
				// The terminal says a missing file in words, and the tool
				// answers the error as it is: both name the file.
				if code != exitFailure || !result.IsError || stderr != "costroid: "+rows+" does not exist\n"+see("any-command") || !strings.Contains(answer, rows) {
					t.Errorf("policy exited %d with %q, policy_check answered %v %q", code, stderr, result.IsError, answer)
				}
				return
			}
			if result.IsError {
				t.Fatalf("policy_check failed: %s", answer)
			}
			// The command prints the verdict under its name and what its
			// rows are, in two first keys the tool's answer does not carry.
			named := "{\n  \"schema\": \"" + policySchema + "\",\n  \"rows_origin\": null,\n"
			printed, found := strings.CutPrefix(stdout, named)
			if !found || compactJSON(t, answer) != compactJSON(t, "{\n"+printed) {
				t.Errorf("policy_check answered\n%s\ncostroid policy printed\n%s", answer, stdout)
			}
			var verdict struct {
				Conclusion string `json:"conclusion"`
			}
			if err := json.Unmarshal([]byte(answer), &verdict); err != nil || verdict.Conclusion != test.conclusion {
				t.Errorf("policy_check concludes %q, want %s: %v", verdict.Conclusion, test.conclusion, err)
			}
		})
	}
}

// ledgerKey is the ingest key the test's ledger holds.
const ledgerKey = "costroid_ik_mcp-test-key"

// viewLedger is costroid serve's store holding one pull request's line, so
// the view comes from the service's own code. The methods it leaves out are
// never called on a read.
type viewLedger struct {
	server.Ledger
	line store.Line
}

func (viewLedger) TenantForKey(_ context.Context, digest string) (store.TenantID, error) {
	if digest != store.KeyDigest(ledgerKey) {
		return store.TenantID{}, store.ErrNotFound
	}
	return store.TenantID{}, nil
}

func (l viewLedger) PullRequest(_ context.Context, _ store.TenantID, repo store.Repo, pr string) ([]store.Line, error) {
	if repo.Name != "github.com/example/widgets" || pr != "7" {
		return nil, nil
	}
	return []store.Line{l.line}, nil
}

func serveLedger(t *testing.T) string {
	t.Helper()
	charged := time.Date(2026, 11, 1, 11, 15, 12, 0, time.UTC)
	line := store.Line{
		Currency: "USD", BillingAccountID: "unknown", ServiceCategory: "AI and Machine Learning",
		Agent: "claude-code", Model: "claude-haiku-5-5", SkuMeter: "input_uncached", ConsumedUnit: "Tokens",
		CostBasis: string(focus.Measured), CostSource: "agent", AttributionGrade: "unattributed", RunIdentity: "unverified",
		Rows: 4, ConsumedQuantity: decimal.MustParse("5632"), ListCost: decimal.MustParse(realTotal), EffectiveCost: decimal.MustParse(realTotal),
		FirstCharge: charged, LastCharge: charged.Add(3 * time.Second),
	}
	ledger := httptest.NewServer(server.New(server.Config{Ledger: viewLedger{line: line}}).Handler())
	t.Cleanup(ledger.Close)
	return ledger.URL
}

// moneyKeys name every field of any answer that holds an amount. The ones
// that end in _usd name their currency; the others sit beside a currency.
var moneyKeys = []string{"list_cost", "effective_cost", "amount", "cost", "remainder", "overshoot", "gateway_usd", "limit_usd", "cost_usd", "baseline_usd", "change", "limit", "held", "left", "over_by", "unit_price", "month_less"}

// checkAmounts holds every amount under value to a decimal string, or null,
// beside its currency, and counts them.
func checkAmounts(t *testing.T, tool string, value any) int {
	t.Helper()
	found := 0
	switch typed := value.(type) {
	case map[string]any:
		for key, field := range typed {
			found += checkAmounts(t, tool, field)
			if !slices.Contains(moneyKeys, key) || field == nil {
				continue
			}
			found++
			amount, isString := field.(string)
			if _, err := decimal.Parse(amount); !isString || err != nil {
				t.Errorf("%s answers %s as %T %v, not a decimal string", tool, key, field, field)
			}
			if _, named := typed["currency"].(string); !named && !strings.HasSuffix(key, "_usd") {
				t.Errorf("%s answers %s with no currency beside it", tool, key)
			}
		}
	case []any:
		for _, item := range typed {
			found += checkAmounts(t, tool, item)
		}
	}
	return found
}

func TestAmountsAreDecimalStrings(t *testing.T) {
	stub := reportEnvironment(t, pullRequestEvent())
	stub.Head = headCommit
	if code, _, stderr := execute(t, "report", "--rows", realRows, "--budget-usd", "0.001"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	statusPath := filepath.Join(t.TempDir(), "costroid-status.json")
	measured := focus.Measured
	spend := []status.Spend{{Currency: "USD", CostBasis: &measured, ListCost: decimal.MustParse(realTotal)}}
	at := time.Date(2026, 11, 8, 9, 30, 0, 0, time.UTC)
	if err := status.Write(statusPath, status.Status{
		State: status.Running, Agent: "claude-code", Updates: status.EachRequest, StartedAt: at, UpdatedAt: at,
		Spend: spend, Cap: status.NewCap(decimal.MustParse("0.5"), spend), EnforcementGrade: "wrapper-watchdog",
	}); err != nil {
		t.Fatal(err)
	}
	t.Setenv(status.FileVariable, statusPath)
	t.Setenv(ledgerTokenVariable, ledgerKey)
	root, rows := inRepository(t)
	session := serveMCP(t, "--ledger", serveLedger(t), "--prices", estimatetest.Bundle(t))
	config := filepath.Join(root, "base.yml")
	copyInto(t, examplePlan("cheaper-settings"), "plan.json")
	writeFile(t, configFile, costLimits)
	writeFile(t, config, "policy:\n  run_budget_usd: \"0.001\"\n  max_run_cost_usd: \"1\"\n")
	for tool, arguments := range map[string]map[string]any{
		mcpserver.RunStatus:   {},
		mcpserver.PullResult:  {"pull_request": 7},
		mcpserver.PolicyCheck: {"rows": rows, "config": config},
		mcpserver.ChangeCost:  {"plan": "plan.json", "at": costAt},
		mcpserver.LedgerPull:  {"pull_request": 7},
	} {
		decoder := json.NewDecoder(strings.NewReader(callText(t, session, tool, arguments)))
		decoder.UseNumber()
		var answer any
		if err := decoder.Decode(&answer); err != nil {
			t.Fatalf("%s: %v", tool, err)
		}
		if found := checkAmounts(t, tool, answer); found == 0 {
			t.Errorf("%s answered no amount, so the test proves nothing about it", tool)
		}
	}
}

// TestPolicyCheckReadsNoFileOutsideTheRepository names a rows file, a
// costroid.yml and a policy pack outside the repository costroid mcp was
// started in: by an absolute path, by a relative one that climbs out, and
// through a symbolic link inside the repository. Each is refused, and the
// answer names the file and no part of it. The same rows inside are answered.
func TestPolicyCheckReadsNoFileOutsideTheRepository(t *testing.T) {
	root, rows := inRepository(t)
	outside := t.TempDir()
	outsideRows := filepath.Join(outside, "rows.jsonl")
	writeFile(t, outsideRows, string(readFile(t, rows)))
	outsideConfig := filepath.Join(outside, "costroid.yml")
	writeFile(t, outsideConfig, overBudget)
	writeFile(t, filepath.Join(outside, "pack", "policy.rego"), "package costroid\n")
	climbing, err := filepath.Rel(root, outsideRows)
	if err != nil {
		t.Fatal(err)
	}
	linkedRows := filepath.Join(root, "linked.jsonl")
	if err := os.Symlink(outsideRows, linkedRows); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "pack"), filepath.Join(root, ".costroid")); err != nil {
		t.Fatal(err)
	}
	packConfig := filepath.Join(root, "costroid.yml")
	writeFile(t, packConfig, overBudget+"policy_pack: .costroid/policy.rego\n")
	session := serveMCP(t)
	for name, test := range map[string]struct{ rows, config, names string }{
		"rows by an absolute path":           {outsideRows, "", outsideRows},
		"rows by a relative path":            {climbing, "", climbing},
		"rows through a link":                {linkedRows, "", linkedRows},
		"a costroid.yml outside":             {rows, outsideConfig, outsideConfig},
		"a policy pack through a link":       {rows, packConfig, ".costroid/policy.rego"},
		"a missing file by a relative climb": {filepath.Join(filepath.Dir(climbing), "absent.jsonl"), "", "absent.jsonl"},
	} {
		t.Run(name, func(t *testing.T) {
			arguments := map[string]any{"rows": test.rows}
			if test.config != "" {
				arguments["config"] = test.config
			}
			result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: mcpserver.PolicyCheck, Arguments: arguments})
			if err != nil {
				t.Fatal(err)
			}
			answer := result.Content[0].(*mcp.TextContent).Text
			if !result.IsError || !strings.Contains(answer, "which is outside it") || !strings.Contains(answer, test.names) || strings.Contains(answer, "BilledCost") {
				t.Errorf("policy_check answered %v: %s", result.IsError, answer)
			}
		})
	}
	writeFile(t, packConfig, overBudget)
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: mcpserver.PolicyCheck, Arguments: map[string]any{"rows": "rows.jsonl"}})
	if err != nil || result.IsError {
		t.Errorf("the rows inside the repository: %v %v", err, result.Content)
	}
}
