package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/opportunity"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

const (
	ledgerARN     = "arn:aws:rds:eu-central-1:123456789012:db:ledger"
	ledgerAddress = "aws_db_instance.ledger"
	matchesPath   = "/api/integration/v0.11/opportunity-matches"
	listedPath    = "/api/integration/v0.18/opportunity-matches"
	ledgerMatches = `{"read_at":"2026-12-21T09:30:00Z","matches":[{"opportunity_id":"opp-1","name":"RDS Extended Support","pattern":"AWS RDS Extended Support","finding_month":"2026-11","resource_ids":["` + ledgerARN + `"]}]}`
)

// matcher answers as Costroid Platform does to the report's one query, and
// keeps what it was sent.
type matcher struct {
	server *httptest.Server
	answer turn
	// wait, when set, holds each answer until it is closed.
	wait chan struct{}
	// listed, when set, is what the platform answers by integration/v0.18.
	// Unset, it speaks no later version than 0.11.
	listed string

	mu       sync.Mutex
	requests []string
	tokens   []string
	bodies   []string
}

func newMatcher(t *testing.T, status int, body string) *matcher {
	t.Helper()
	m := &matcher{answer: turn{status, body}}
	m.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		m.mu.Lock()
		m.requests = append(m.requests, r.Method+" "+r.URL.Path)
		m.tokens = append(m.tokens, r.Header.Get("Authorization"))
		m.bodies = append(m.bodies, string(body))
		m.mu.Unlock()
		if m.wait != nil {
			<-m.wait
		}
		if r.URL.Path == listedPath {
			if m.listed == "" {
				refuse(w, http.StatusNotFound, "NOT_FOUND")
				return
			}
			io.WriteString(w, m.listed)
			return
		}
		w.WriteHeader(m.answer.status)
		io.WriteString(w, m.answer.body)
	}))
	t.Cleanup(m.server.Close)
	return m
}

func refusedWith(code string) string {
	return `{"error":{"code":"` + code + `","message":"::error::forged"}}`
}

// ledgerNote is the note of a plan that changes the one instance ledgerMatches
// names, with the change given.
func ledgerNote(change string) opportunity.Note {
	waste := opportunity.Waste{Pattern: "AWS RDS Extended Support", Change: change}
	if change == opportunity.Kept {
		waste.Setting, waste.Value, waste.ValueUntil = "engine_version", "15", "2028-03-01T00:00:00Z"
		waste.Less, waste.Quality = "297.6", opportunity.Complete
	}
	return opportunity.Note{
		Plan: strings.Repeat("5e", 32), PriceBundle: "4d1f0c2b9a8e7f60@sha256:" + strings.Repeat("9b", 32), Currency: "USD",
		Start: "2026-12-01T00:00:00Z", End: "2027-01-01T00:00:00Z", PricesFrom: "2026-12-15",
		Resources: opportunity.Resources{Asked: 1, Unchanged: 3},
		Changed:   []opportunity.Changed{{Address: ledgerAddress, BillID: ledgerARN, Wastes: []opportunity.Waste{waste}}},
	}
}

// notedRows copies the real rows beside the note, as a job's artifact holds
// them, and returns the rows' path.
func notedRows(t *testing.T, note opportunity.Note) string {
	t.Helper()
	rows := filepath.Join(t.TempDir(), "costroid-rows.jsonl")
	text, err := note.Encode()
	if err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{rows: readFile(t, realRows), opportunityNotePath(rows): text} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return rows
}

// describedEvent is a pull request's event with a description, from the head
// repository given: 1 is the base's own.
func describedEvent(t *testing.T, body any, headRepository int) string {
	t.Helper()
	event, err := json.Marshal(map[string]any{"pull_request": map[string]any{
		"number": 7, "body": body,
		"head": map[string]any{"sha": headCommit, "repo": map[string]any{"id": headRepository}},
		"base": map[string]any{"sha": baseCommit, "ref": "main", "repo": map[string]any{"id": 1}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return string(event)
}

// withPlatform sets the step's platform and token.
func withPlatform(t *testing.T, m *matcher) {
	t.Helper()
	t.Setenv(platformVariable, m.server.URL)
	t.Setenv(platformTokenVariable, testIntegrationToken)
}

// reportFound runs report and returns the opportunities of its result, the
// posted comment and what the command said.
func reportFound(t *testing.T, stub *scmtest.Stub, rows string) (*opportunity.Found, string, string) {
	t.Helper()
	code, stdout, stderr := execute(t, "report", "--rows", rows, "--json")
	if code != 0 || len(stub.Checks) != 1 || len(stub.Comments) != 1 {
		t.Fatalf("exit %d, %d checks, %d comments: %s", code, len(stub.Checks), len(stub.Comments), stderr)
	}
	if conclusion := stub.Checks[0].Conclusion; conclusion != "neutral" {
		t.Errorf("the check concludes %q", conclusion)
	}
	if strings.Contains(stdout+stderr+stub.Comments[0].Body+stub.Checks[0].Text, testIntegrationToken) {
		t.Error("the integration token is out in the open")
	}
	if strings.Contains(stdout+stderr+stub.Comments[0].Body+stub.Checks[0].Text, ledgerARN) {
		t.Error("the id on the bill is out in the open")
	}
	var result struct {
		Schema        string             `json:"schema"`
		Opportunities *opportunity.Found `json:"opportunities"`
	}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatal(err)
	}
	return result.Opportunities, stub.Comments[0].Body, stderr
}

// TestTheReportAsksThePlatformOnceAndStatesWhatTheChangeDoes runs each state
// an opportunity can have, from the plan's note to the comment.
func TestTheReportAsksThePlatformOnceAndStatesWhatTheChangeDoes(t *testing.T) {
	const line = "Costroid-Opportunity: opp-1"
	unknown := ledgerNote(opportunity.Kept)
	unknown.Changed[0].Wastes = nil
	for _, c := range []struct {
		name  string
		note  opportunity.Note
		body  any
		state string
		says  []string
		not   []string
	}{
		{"offer", ledgerNote(opportunity.Kept), nil, opportunity.Offer, []string{"Setting `engine_version` to `15` would cost USD 297.60 a month less at list price", "opportunity `RDS Extended Support`"}, []string{line}},
		{"acts", ledgerNote(opportunity.Ended), "Moves the ledger to 16.\n", opportunity.Acts, []string{"This change ends Extended Support on `" + ledgerAddress + "`", "has sent it.", " opp-1 -->"}, []string{"USD 297.60", line}},
		{"acts, with the line", ledgerNote(opportunity.Ended), "Moves the ledger to 16.\r\n\r\n" + line + "\r\n", opportunity.Acts, []string{"Costroid Platform measures the saving after the merge."}, []string{line}},
		{"acts, with another's line", ledgerNote(opportunity.Ended), "Costroid-Opportunity: opp-2\n", opportunity.Acts, []string{"has sent it."}, []string{"opp-2"}},
		{"named", unknown, nil, opportunity.Named, []string{"`" + ledgerAddress + "` is named by the opportunity `RDS Extended Support` on Costroid Platform."}, []string{line}},
	} {
		t.Run(c.name, func(t *testing.T) {
			stub := reportEnvironment(t, describedEvent(t, c.body, 1))
			stub.SetPrivate(true)
			m := newMatcher(t, http.StatusOK, ledgerMatches)
			withPlatform(t, m)
			found, body, stderr := reportFound(t, stub, notedRows(t, c.note))
			if found == nil || len(found.Entries) != 1 || found.Entries[0].State != c.state || found.Entries[0].OpportunityID != "opp-1" || found.NotRead != "" {
				t.Fatalf("found %+v: %s", found, stderr)
			}
			for _, want := range c.says {
				if !strings.Contains(body, want) {
					t.Errorf("no %q in\n%s", want, body)
				}
			}
			prose, _, _ := strings.Cut(body, "<details>\n<summary>Machine")
			for _, never := range c.not {
				if strings.Contains(prose, never) {
					t.Errorf("%q in\n%s", never, prose)
				}
			}
			if !slices.Equal(m.requests, []string{"POST " + listedPath, "POST " + matchesPath}) || m.tokens[0] != "Bearer "+testIntegrationToken {
				t.Errorf("asked %v", m.requests)
			}
			if want := `{"resource_ids":["` + ledgerARN + `"]}`; m.bodies[0] != want {
				t.Errorf("sent %s, want %s", m.bodies[0], want)
			}
			if err := breaks(t, contractSchema(t, contractV11, "OpportunityMatchQuery"), m.bodies[0]); err != nil {
				t.Errorf("the query is not the contract's: %v", err)
			}
		})
	}
	if err := breaks(t, contractSchema(t, contractV11, "OpportunityMatchList"), ledgerMatches); err != nil {
		t.Errorf("the stub's answer is not the contract's: %v", err)
	}
}

// TestAChangeThatMakesAnEntryOfAListIsSaidAndNamed runs a plan's note against a
// platform of integration/v0.18, whose answer holds a waste and an entry.
func TestAChangeThatMakesAnEntryOfAListIsSaidAndNamed(t *testing.T) {
	const listed = `{"read_at":"2026-12-21T09:30:00Z","matches":[` +
		`{"opportunity_id":"opp-1","name":"RDS Extended Support","pattern":"AWS RDS Extended Support","finding_month":"2026-11","named_on":null,"resources":null,"changes":null,"resource_ids":["` + ledgerARN + `"]},` +
		`{"opportunity_id":"opp-7","name":"aws_db_instance.ledger","pattern":null,"finding_month":null,"named_on":"2026-12-20","resources":1,"changes":[{"rule":"rds_to_graviton","settings":[{"path":"instance_class","to":"db.m8g.large"}]}],"resource_ids":["` + ledgerARN + `"]}]}`
	if err := breaks(t, contractSchema(t, contractV18, "OpportunityMatchList"), listed); err != nil {
		t.Fatalf("the stub's answer is not the contract's: %v", err)
	}
	for class, want := range map[string][]string{"db.m8g.large": {opportunity.Offer, opportunity.Acts}, "db.m8g.xlarge": {opportunity.Offer}} {
		note := ledgerNote(opportunity.Kept)
		note.Changed[0].NameSettings([]opportunity.Set{{Path: "instance_class", To: opportunity.SettingValue(class), Changed: true}}, []string{ledgerARN})
		stub := reportEnvironment(t, describedEvent(t, nil, 1))
		stub.SetPrivate(true)
		m := newMatcher(t, http.StatusOK, ledgerMatches)
		m.listed = listed
		withPlatform(t, m)
		found, body, stderr := reportFound(t, stub, notedRows(t, note))
		var states []string
		for _, entry := range found.Entries {
			states = append(states, entry.State)
		}
		if !slices.Equal(states, want) || !slices.Equal(m.requests, []string{"POST " + listedPath}) {
			t.Errorf("%s: found %+v, asked %q: %s", class, found, m.requests, stderr)
		}
		acts := len(want) == 2
		if says := strings.Contains(body, "This change makes the cheaper setting on `aws_db_instance.ledger`"); says != acts || slices.Contains(opportunity.Reported(body, comment.Marker, headCommit), "opp-7") != acts {
			t.Errorf("%s: the comment says it %t:\n%s", class, says, body)
		}
		if err := breaks(t, contractSchema(t, contractV18, "OpportunityMatchQuery"), m.bodies[0]); err != nil {
			t.Errorf("the query is not the contract's: %v", err)
		}
	}
}

// TestAWasteThePlanDoesNotShowIsCountedAndNotSaid: the platform's finding is
// older than what the plan shows of the resource.
func TestAWasteThePlanDoesNotShowIsCountedAndNotSaid(t *testing.T) {
	stub := reportEnvironment(t, describedEvent(t, nil, 1))
	stub.SetPrivate(true)
	withPlatform(t, newMatcher(t, http.StatusOK, ledgerMatches))
	found, body, _ := reportFound(t, stub, notedRows(t, ledgerNote(opportunity.Absent)))
	if found == nil || len(found.Entries) != 0 || *found.PlanDisagrees != 1 || strings.Contains(body, "RDS Extended Support") {
		t.Errorf("found %+v:\n%s", found, body)
	}
}

// TestNoAnswerChangesTheCheck takes each reason the report reads no
// opportunity. reportFound holds the exit code and the check's conclusion,
// which are the same for all of them.
func TestNoAnswerChangesTheCheck(t *testing.T) {
	withheld, none := ledgerNote(opportunity.Kept), ledgerNote(opportunity.Kept)
	withheld.Withheld, withheld.Changed = true, nil
	none.Resources, none.Changed = opportunity.Resources{NoRule: 1}, nil
	kept := ledgerNote(opportunity.Kept)
	refusal := func(status int, code string) turn { return turn{status, refusedWith(code)} }
	for _, c := range []struct {
		name   string
		note   opportunity.Note
		answer turn
		edit   func(*testing.T, *scmtest.Stub)
		fork   bool
		want   string
		asked  int
		said   string
	}{
		{"a fork", kept, turn{200, ledgerMatches}, nil, true, opportunity.Fork, 0, "comes from a fork"},
		{"no resource", none, turn{200, ledgerMatches}, nil, false, opportunity.NoResource, 0, "changes no resource whose id on the bill is known"},
		{"no token", kept, turn{200, ledgerMatches}, func(t *testing.T, _ *scmtest.Stub) { t.Setenv(platformTokenVariable, "") }, false, opportunity.NoToken, 0, platformTokenVariable + " is not set"},
		{"a token of another form", kept, turn{200, ledgerMatches}, func(t *testing.T, _ *scmtest.Stub) { t.Setenv(platformTokenVariable, "short") }, false, opportunity.NoToken, 0, "no savings opportunity was read"},
		{"no platform", kept, turn{200, ledgerMatches}, func(t *testing.T, _ *scmtest.Stub) { t.Setenv(platformVariable, "") }, false, opportunity.Unreachable, 0, platformVariable + " is not set"},
		{"a platform over http", kept, turn{200, ledgerMatches}, func(t *testing.T, _ *scmtest.Stub) { t.Setenv(platformVariable, "http://costroid.example") }, false, opportunity.Unreachable, 0, "is not an https origin"},
		{"a note that names nothing", withheld, turn{200, ledgerMatches}, nil, false, opportunity.Withheld, 0, "comment.opportunities is off"},
		{"a public repository", kept, turn{200, ledgerMatches}, func(_ *testing.T, stub *scmtest.Stub) { stub.SetPrivate(false) }, false, opportunity.Withheld, 0, "comment.opportunities is off"},
		{"a repository of unknown visibility", kept, turn{200, ledgerMatches}, func(_ *testing.T, stub *scmtest.Stub) { stub.Private = nil }, false, opportunity.Withheld, 0, "comment.opportunities is off"},
		{"turned off", kept, turn{200, ledgerMatches}, func(_ *testing.T, stub *scmtest.Stub) {
			stub.Files[configFile] = "comment:\n  opportunities: false\n"
		}, false, opportunity.Withheld, 0, "comment.opportunities is off"},
		{"an earlier platform", kept, refusal(404, "NOT_FOUND"), nil, false, opportunity.Version, 2, "does not speak integration/v0.11"},
		{"a token without the scope", kept, refusal(403, "AUTH_TOKEN_SCOPE"), nil, false, opportunity.Scope, 2, "does not hold opportunities:read"},
		{"a revoked token", kept, refusal(401, "AUTH_TOKEN_INVALID"), nil, false, opportunity.Scope, 2, "AUTH_TOKEN_INVALID"},
		{"a refused query", kept, refusal(422, "OPPORTUNITY_MATCH_INVALID"), nil, false, opportunity.Unreachable, 2, "OPPORTUNITY_MATCH_INVALID"},
		{"a platform that is down", kept, turn{503, ""}, nil, false, opportunity.Unreachable, 2, "503"},
		{"an answer that is not one", kept, turn{200, "<!doctype html>"}, nil, false, opportunity.Unreachable, 2, "cannot be read"},
		{"an answer with an amount", kept, turn{200, strings.Replace(ledgerMatches, `"finding_month"`, `"estimated_monthly_saving":"12.00","finding_month"`, 1)}, nil, false, opportunity.Unreachable, 2, "cannot be read"},
		{"a redirect", kept, turn{302, ""}, nil, false, opportunity.Unreachable, 2, "no savings opportunity was read"},
	} {
		t.Run(c.name, func(t *testing.T) {
			head := 1
			if c.fork {
				head = 2
			}
			stub := reportEnvironment(t, describedEvent(t, nil, head))
			stub.SetPrivate(true)
			m := newMatcher(t, c.answer.status, c.answer.body)
			withPlatform(t, m)
			if c.edit != nil {
				c.edit(t, stub)
			}
			found, body, stderr := reportFound(t, stub, notedRows(t, c.note))
			if found == nil || found.NotRead != c.want || found.Entries != nil || found.Resources != c.note.Resources {
				t.Errorf("found %+v, want %s", found, c.want)
			}
			if len(m.requests) != c.asked {
				t.Errorf("asked %v", m.requests)
			}
			if strings.Contains(body, "RDS Extended Support") {
				t.Errorf("the comment states an opportunity:\n%s", body)
			}
			if !strings.Contains(stderr, "costroid: no savings opportunity was read: ") || !strings.Contains(stderr, c.said) || strings.Contains(stderr, "::error::") {
				t.Errorf("no %q in\n%s", c.said, stderr)
			}
		})
	}
}

// TestAJobWithNoPlatformSaysNothingOfOpportunities: most jobs have neither
// the URL nor the token, and the log does not nag them.
func TestAJobWithNoPlatformSaysNothingOfOpportunities(t *testing.T) {
	stub := reportEnvironment(t, describedEvent(t, nil, 1))
	stub.SetPrivate(true)
	found, body, stderr := reportFound(t, stub, notedRows(t, ledgerNote(opportunity.Kept)))
	if found == nil || found.NotRead != opportunity.NoToken || strings.Contains(stderr, "opportunit") {
		t.Errorf("found %+v: %s", found, stderr)
	}
	if prose, _, _ := strings.Cut(body, "<!--"); strings.Contains(prose, "Costroid Platform") {
		t.Errorf("the comment names the platform:\n%s", body)
	}
}

// TestAReportWithNoPlanStatesNoOpportunities keeps the object out of a result
// whose rows no note stands beside, and out of one whose note is not a note.
func TestAReportWithNoPlanStatesNoOpportunities(t *testing.T) {
	for name, spoil := range map[string]func(path string) error{
		"no note":          os.Remove,
		"a broken note":    func(path string) error { return os.WriteFile(path, []byte("{"), 0o644) },
		"a note too large": func(path string) error { return os.Truncate(path, opportunity.MaxNotesBytes+1) },
		"a link": func(path string) error {
			if err := os.Rename(path, path+".kept"); err != nil {
				return err
			}
			return os.Symlink(path+".kept", path)
		},
	} {
		t.Run(name, func(t *testing.T) {
			stub := reportEnvironment(t, describedEvent(t, nil, 1))
			stub.SetPrivate(true)
			m := newMatcher(t, http.StatusOK, ledgerMatches)
			withPlatform(t, m)
			rows := notedRows(t, ledgerNote(opportunity.Kept))
			if err := spoil(opportunityNotePath(rows)); err != nil {
				t.Fatal(err)
			}
			found, _, stderr := reportFound(t, stub, rows)
			if found != nil || len(m.requests) != 0 {
				t.Errorf("found %+v, asked %v", found, m.requests)
			}
			if warned := strings.Contains(stderr, "costroid: warning: the note "); warned != (name != "no note") {
				t.Errorf("said %q", stderr)
			}
		})
	}
}

// TestAPublicRepositoryThatTurnsOpportunitiesOnReadsThem reads the key from
// the base branch, as every key of the comment is.
func TestAPublicRepositoryThatTurnsOpportunitiesOnReadsThem(t *testing.T) {
	stub := reportEnvironment(t, describedEvent(t, nil, 1))
	stub.SetPrivate(false)
	stub.Files[configFile] = "comment:\n  opportunities: true\n"
	withPlatform(t, newMatcher(t, http.StatusOK, ledgerMatches))
	if found, _, _ := reportFound(t, stub, notedRows(t, ledgerNote(opportunity.Kept))); found == nil || len(found.Entries) != 1 {
		t.Errorf("found %+v", found)
	}
}

// TestASlowPlatformCostsTheReportNoMoreThanItsTimeout holds the answer back
// past the request's own limit.
func TestASlowPlatformCostsTheReportNoMoreThanItsTimeout(t *testing.T) {
	if testing.Short() {
		t.Skip("waits out the request's timeout")
	}
	stub := reportEnvironment(t, describedEvent(t, nil, 1))
	stub.SetPrivate(true)
	m := newMatcher(t, http.StatusOK, ledgerMatches)
	m.wait = make(chan struct{})
	defer close(m.wait)
	withPlatform(t, m)
	started := time.Now()
	found, _, stderr := reportFound(t, stub, notedRows(t, ledgerNote(opportunity.Kept)))
	if took := time.Since(started); took > opportunitiesTimeout+5*time.Second {
		t.Errorf("took %s", took)
	}
	if found == nil || found.NotRead != opportunity.Unreachable {
		t.Errorf("found %+v: %s", found, stderr)
	}
}

// TestInfraEstimateLeavesTheNoteBesideItsRows estimates a plan of a private
// repository and one of a public one. The public one's note names nothing,
// because anyone can read its artifact.
func TestInfraEstimateLeavesTheNoteBesideItsRows(t *testing.T) {
	bundle := estimatetest.Bundle(t)
	// The plan changes two instances. The first gets the ARN a real plan
	// states, and the second states none.
	head, before, _ := strings.Cut(readFile(t, goldenPlan(t, "rds-update")), `"before":{`)
	named := head + `"before":{` + strings.Replace(before, `"arn":null`, `"arn":"`+ledgerARN+`"`, 1)
	if !strings.Contains(named, ledgerARN) {
		t.Fatal("the plan has no attribute to state the ARN in")
	}
	for _, c := range []struct {
		name, visibility, config string
		withheld                 bool
	}{
		{"private", focus.VisibilityPrivate, "", false},
		{"internal", focus.VisibilityInternal, "", false},
		{"public", focus.VisibilityPublic, "", true},
		{"unknown", "", "", true},
		{"public and turned on", focus.VisibilityPublic, "comment:\n  opportunities: true\n", false},
		{"private and turned off", focus.VisibilityPrivate, "comment:\n  opportunities: false\n", true},
		{"a file that does not parse", focus.VisibilityPrivate, "comment: [", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			plan, out := writeTemp(t, "plan.json", named), agentRows(t)
			inPullRequest(t)
			t.Setenv("GITHUB_EVENT_PATH", writeTemp(t, "event.json", `{"repository":{"visibility":"`+c.visibility+`"},"pull_request":{"number":7}}`))
			t.Chdir(t.TempDir())
			if c.config != "" {
				if err := os.WriteFile(configFile, []byte(c.config), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(opportunityNotePath(out), []byte("an earlier run's"), 0o644); err != nil {
				t.Fatal(err)
			}
			if code, _, stderr := execute(t, "infra", "estimate", "--plan", plan, "--prices", bundle, "--at", "2026-12-15T12:00:00Z", "--out", out); code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			note, err := opportunity.ParseNote([]byte(readFile(t, opportunityNotePath(out))))
			if err != nil {
				t.Fatal(err)
			}
			if note.Withheld != c.withheld || note.Resources != (opportunity.Resources{Asked: 1, NoBillID: 1}) || note.Currency != "USD" ||
				note.Start != "2026-12-01T00:00:00Z" || note.End != "2027-01-01T00:00:00Z" {
				t.Errorf("the note reads %+v", note)
			}
			if c.withheld {
				if len(note.Changed) != 0 {
					t.Errorf("the note names %+v", note.Changed)
				}
			} else if len(note.Changed) != 1 || note.Changed[0].Address != "aws_db_instance.main" || note.Changed[0].BillID != ledgerARN {
				t.Errorf("the note names %+v", note.Changed)
			}
		})
	}
}

// ofCDK is a file of a CDK stack's change set and its template, whose database
// the change moves from the version to another and gives more storage. The
// construct that makes it is in the template alone. stated are the properties
// it has beside those every database here has.
func ofCDK(t *testing.T, from, to, stated string) string {
	t.Helper()
	database := func(version string, size int) string {
		return fmt.Sprintf(`{"DBInstanceIdentifier":"ledger","DBInstanceClass":"db.m7g.large","Engine":"postgres","EngineVersion":%q,"LicenseModel":"postgresql-license","AllocatedStorage":"%d","StorageType":"gp3","MultiAZ":false%s}`, version, size, stated)
	}
	return writeTemp(t, "change-set.json", fmt.Sprintf(`{"ChangeSetId":"arn:aws:cloudformation:eu-central-1:123456789012:changeSet/pr/1","ChangeSetName":"pr","StackName":"shop",
"StackId":"arn:aws:cloudformation:eu-central-1:123456789012:stack/shop/1","Status":"CREATE_COMPLETE","CreationTime":"2026-12-15T12:00:00+00:00",
"Changes":[{"Type":"Resource","ResourceChange":{"Action":"Modify","Replacement":"False","LogicalResourceId":"LedgerA9B65338","PhysicalResourceId":"ledger","ResourceType":"AWS::RDS::DBInstance",
"BeforeContext":%q,"AfterContext":%q}}]}
{"TemplateBody":{"Resources":{"LedgerA9B65338":{"Type":"AWS::RDS::DBInstance","Properties":%s,"Metadata":{"aws:cdk:path":"Shop/Ledger/Resource"}}}}}`,
		`{"Properties":`+database(from, 100)+`}`, `{"Properties":`+database(to, 200)+`}`, database(to, 200)))
}

// TestAChangeSetIsAskedAboutAsAPlanIs runs a change set from the estimate to
// the comment. The report asks about the ARN made of the id, the Region and the
// account, and names the setting and the construct as the CDK program does.
func TestAChangeSetIsAskedAboutAsAPlanIs(t *testing.T) {
	bundle := estimatetest.Bundle(t)
	const named = "`shop/LedgerA9B65338` (construct `Shop/Ledger/Resource`)"
	const zone = `,"AvailabilityZone":"eu-central-1a","EngineLifecycleSupport":"open-source-rds-extended-support"`
	for _, c := range []struct{ name, from, to, stated, state, says string }{
		{"stays in Extended Support", "11.22", "11.22", zone, opportunity.Offer, named + " is named by the opportunity `RDS Extended Support` on Costroid Platform, and this change leaves it in Extended Support. Setting `Properties.EngineVersion` to `15` would cost USD 297.60 a month less at list price"},
		{"states no more than it must", "11.22", "11.22", "", opportunity.Offer, "would cost USD 297.60 a month less at list price (estimated for 2026-12, prices of 2026-12-15). The figure takes a default for a value the plan does not state."},
		{"is upgraded", "11.22", "16.6", zone, opportunity.Acts, "This change ends Extended Support on " + named + ", which the opportunity `RDS Extended Support` names."},
	} {
		t.Run(c.name, func(t *testing.T) {
			stub := reportEnvironment(t, describedEvent(t, nil, 1))
			stub.SetPrivate(true)
			m := newMatcher(t, http.StatusOK, ledgerMatches)
			withPlatform(t, m)
			changes, rows := ofCDK(t, c.from, c.to, c.stated), agentRows(t)
			t.Chdir(t.TempDir())
			if err := os.WriteFile(configFile, []byte("comment:\n  opportunities: true\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if code, _, stderr := execute(t, "infra", "estimate", "--plan", changes, "--prices", bundle, "--at", "2026-12-15T12:00:00Z", "--out", rows); code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			note, err := opportunity.ParseNote([]byte(readFile(t, opportunityNotePath(rows))))
			if err != nil {
				t.Fatal(err)
			}
			if len(note.Changed) != 1 || note.Changed[0].BillID != ledgerARN {
				t.Fatalf("the note names %+v", note)
			}
			found, body, stderr := reportFound(t, stub, rows)
			if found == nil || len(found.Entries) != 1 || found.Entries[0].State != c.state || found.Entries[0].Construct != "Shop/Ledger/Resource" {
				t.Fatalf("found %+v: %s", found, stderr)
			}
			if !strings.Contains(body, c.says) || !strings.Contains(body, `"schema": "costroid.result/0.29"`) {
				t.Errorf("no %q in\n%s", c.says, body)
			}
			if want := `{"resource_ids":["` + ledgerARN + `"]}`; m.bodies[0] != want {
				t.Errorf("sent %s, want %s", m.bodies[0], want)
			}
		})
	}
}

// TestAnEstimateThatPricesNothingLeavesNoNoteOfAnEarlierOne: a note of an
// earlier plan would name resources this one does not change.
func TestAnEstimateThatPricesNothingLeavesNoNoteOfAnEarlierOne(t *testing.T) {
	out := agentRows(t)
	if err := os.WriteFile(opportunityNotePath(out), []byte("an earlier run's"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := execute(t, "infra", "estimate", "--optional", "--plan", filepath.Join(t.TempDir(), "none.json"), "--prices", estimatetest.Bundle(t), "--out", out); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if _, err := os.Stat(opportunityNotePath(out)); !os.IsNotExist(err) {
		t.Errorf("the note is still there: %v", err)
	}
	// So would a note whose rows someone removed.
	rows := notedRows(t, ledgerNote(opportunity.Kept))
	if err := os.Remove(rows); err != nil {
		t.Fatal(err)
	}
	done(t, "infra", "estimate", "--unavailable", "plan_failed", "--out", rows)
	if _, err := os.Stat(opportunityNotePath(rows)); !os.IsNotExist(err) {
		t.Errorf("the note without rows is still there: %v", err)
	}
}
