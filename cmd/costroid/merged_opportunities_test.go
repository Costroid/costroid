package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/opportunity"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

// newV11MergeStub is a platform that states integration/v0.11 beside every
// earlier version, with its closure paths.
func newV11MergeStub(t *testing.T) *mergeStub {
	t.Helper()
	stub := newV09MergeStub(t)
	stub.states[contractV11.path()] = contractV11
	return stub
}

// opportunityLines are lines a description names n opportunities on, opp-1
// first.
func opportunityLines(n int) (lines string, ids []string) {
	for i := range n {
		id := fmt.Sprintf("opp-%d", i+1)
		lines, ids = lines+"Costroid-Opportunity: "+id+"\n", append(ids, id)
	}
	return lines, ids
}

// describe gives a pull request of the host a description.
func describe(host *scmtest.Stub, number int, body string) *scmtest.Stub {
	for index := range host.Pulls {
		if host.Pulls[index].Number == number {
			host.Pulls[index].Body = body
		}
	}
	return host
}

// TestMergedSendsTheOpportunitiesADescriptionNames sends one pull request's
// fact for each form its description can take. A description that names none
// sends no key, which the contract's schema would refuse empty.
func TestMergedSendsTheOpportunitiesADescriptionNames(t *testing.T) {
	atSweepNow(t)
	schema := contractSchema(t, contractV11, "MergeDocument")
	eight, eightIDs := opportunityLines(8)
	nine, _ := opportunityLines(9)
	many, _ := opportunityLines(20)
	const past = "costroid: warning: merge 903114-1482 names the first 8 opportunities, the most a merge fact holds, and leaves out "
	const bad = " of its description that start Costroid-Opportunity: and name no id of an opportunity\n"
	for _, c := range []struct {
		name, body string
		want       []string
		says       []string
	}{
		{"no description", "", nil, nil},
		{"no line", "Moves the ledger to 16.\n", nil, nil},
		{"one", "Moves the ledger to 16.\r\n\r\nCostroid-Opportunity: opp-1\r\n", []string{"opp-1"}, []string{"costroid: merge 903114-1482 names 1 opportunity: opp-1\n"}},
		{"eight", eight, eightIDs, []string{"costroid: merge 903114-1482 names 8 opportunities: " + strings.Join(eightIDs, ", ") + "\n"}},
		{"a ninth", nine, eightIDs, []string{past + "opp-9\n"}},
		{"twenty", many, eightIDs, []string{past + "opp-9, opp-10, opp-11, opp-12, opp-13, opp-14, opp-15, opp-16 and 4 more\n"}},
		{"twice", "Costroid-Opportunity: opp-1\nCostroid-Opportunity: opp-1\n", []string{"opp-1"}, nil},
		{"one of another form", "Costroid-Opportunity: opp 1\nCostroid-Opportunity: opp-2\n", []string{"opp-2"}, []string{"costroid: warning: merge 903114-1482 leaves out 1 line" + bad}},
		{"none of the form", "Costroid-Opportunity: ::error::x\nCostroid-Opportunity: \n", nil, []string{"costroid: warning: merge 903114-1482 leaves out 2 lines" + bad}},
	} {
		t.Run(c.name, func(t *testing.T) {
			stub, host := newV11MergeStub(t), describe(mergeHost(t), 1482, c.body)
			code, _, stderr := stub.merged(t, stub.pushEnv(t, host, tipCommit))
			if code != 0 || !strings.HasPrefix(stderr, mergedVersionLine(contractV11)) || stub.puts[0].URL.Path != "/api/integration/v0.11/merges/903114-1482" {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			validMergeDocument(t, schema, stub.bodies[0])
			var sent map[string]any
			if err := json.Unmarshal(stub.bodies[0], &sent); err != nil {
				t.Fatal(err)
			}
			var ids []string
			listed, stated := sent["opportunities"].([]any)
			for _, id := range listed {
				ids = append(ids, id.(string))
			}
			if !slices.Equal(ids, c.want) || stated != (len(c.want) > 0) {
				t.Errorf("sent %s", stub.bodies[0])
			}
			for _, line := range c.says {
				if !strings.Contains(stderr, line) {
					t.Errorf("stderr lacks %q:\n%s", line, stderr)
				}
			}
			if strings.Contains(stderr, "leaves out") != strings.Contains(strings.Join(c.says, ""), "leaves out") || strings.Contains(stderr, "::error::") {
				t.Errorf("stderr:\n%s", stderr)
			}
		})
	}
	for _, line := range []string{
		"costroid: merge <id> names <count>: <ids>",
		"costroid: warning: merge <id> names the first <count> opportunities, the most a merge fact holds, and leaves out <ids>",
		"costroid: warning: merge <id> leaves out <count> of its description that start Costroid-Opportunity: and name no id of an opportunity",
	} {
		troubleshootingLists(t, line)
	}
}

// TestAnEarlierPlatformGetsNoOpportunities sends to a platform that states
// integration/v0.9, whose merge fact refuses the key.
func TestAnEarlierPlatformGetsNoOpportunities(t *testing.T) {
	atSweepNow(t)
	stub, host := newV09MergeStub(t), describe(mergeHost(t), 1482, "Costroid-Opportunity: opp-1\n")
	code, _, stderr := stub.merged(t, stub.pushEnv(t, host, tipCommit))
	line := "costroid: merge 903114-1482 went without the 1 opportunity it names, because integration/v0.9 takes none\n"
	if code != 0 || strings.Contains(string(stub.bodies[0]), "opportunities") || !strings.Contains(stderr, line) {
		t.Errorf("exit %d, sent %s, stderr lacks %q:\n%s", code, stub.bodies[0], line, stderr)
	}
	validMergeDocument(t, contractSchema(t, contractV09, "MergeDocument"), stub.bodies[0])
	troubleshootingLists(t, "costroid: merge <id> went without the <count> it names, because integration/v<version> takes none")
}

// TestAPlatformOfV11TakesTheClosuresToo holds a sweep by integration/v0.11 to
// the requests a sweep by integration/v0.9 makes, under its own paths, and to
// one more for each merge: the fact the platform holds.
func TestAPlatformOfV11TakesTheClosuresToo(t *testing.T) {
	atSweepNow(t)
	asked := map[contract][]string{}
	for version, stub := range map[contract]*mergeStub{contractV09: newV09MergeStub(t), contractV11: newV11MergeStub(t)} {
		if code, _, stderr := stub.merged(t, stub.scheduleEnv(t, sweepHost(t))); code != 0 || len(stub.closures.sweeps) != 1 {
			t.Fatalf("integration/v%s: exit %d, sweeps %v:\n%s", version.Version, code, stub.closures.sweeps, stderr)
		}
		for _, request := range stub.sentRequests() {
			if !strings.HasSuffix(request, "/identity") && !strings.HasPrefix(request, "GET "+version.path()+"/merges/") {
				asked[version] = append(asked[version], strings.Replace(request, version.path(), "", 1))
			}
		}
	}
	if len(asked[contractV09]) == 0 || !slices.Equal(asked[contractV11], asked[contractV09]) {
		t.Errorf("by v0.11 it asked %q, and by v0.9 %q", asked[contractV11], asked[contractV09])
	}
}

// TestALineChangedAfterTheMergeDoesNotFailEverySweep: the sweep reads the
// description again each day for two weeks. The first fact stands, the job
// passes, and the sweep goes.
func TestALineChangedAfterTheMergeDoesNotFailEverySweep(t *testing.T) {
	atSweepNow(t)
	stub := newV11MergeStub(t)
	host := func(body string) *scmtest.Stub { return describe(sweepHost(t), 1488, body) }
	first := "costroid: merge 903114-1488 names 1 opportunity: opp-1\n"
	code, _, stderr := stub.merged(t, stub.scheduleEnv(t, host("Costroid-Opportunity: opp-1\n")))
	if code != 0 || !strings.Contains(stderr, first) {
		t.Fatalf("exit %d, stderr lacks %q:\n%s", code, first, stderr)
	}
	code, _, stderr = stub.merged(t, stub.scheduleEnv(t, host("Costroid-Opportunity: opp-1\r\n\r\nCostroid-Opportunity: !\n")))
	if code != 0 || strings.Contains(stderr, "1488") {
		t.Errorf("the same ids: exit %d:\n%s", code, stderr)
	}
	const line = "costroid: warning: pull request 1488 of github.com/example/widgets already holds a different merge fact, which stands: a Costroid-Opportunity: line changed after the merge is not stored\n"
	for body, warns := range map[string]bool{"": false, "Costroid-Opportunity: opp-1\nCostroid-Opportunity: opp-2\n": true} {
		sweeps := len(stub.closures.calls)
		code, _, stderr = stub.merged(t, stub.scheduleEnv(t, host(body)))
		if code != 0 || strings.Contains(stderr, line) != warns || !slices.Contains(stub.closures.calls[sweeps:], "PUT /sweeps/"+sweepID) {
			t.Errorf("%q: exit %d, warns %t:\n%s", body, code, !warns, stderr)
		}
	}
	if held := stub.held["903114-1488"].Opportunities; !slices.Equal(held, []string{"opp-1"}) {
		t.Errorf("the platform holds %q", held)
	}
	troubleshootingLists(t, "costroid: warning: pull request <number> of <repo> already holds a different merge fact, which stands: a Costroid-Opportunity: line changed after the merge is not stored")
}

// TestAPushSentAgainWithAnotherLineSaysWhichFactStands runs a push's job a
// second time after its pull request's description changed.
func TestAPushSentAgainWithAnotherLineSaysWhichFactStands(t *testing.T) {
	atSweepNow(t)
	stub := newV11MergeStub(t)
	if code, _, stderr := stub.merged(t, stub.pushEnv(t, mergeHost(t), tipCommit)); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	code, _, stderr := stub.merged(t, stub.pushEnv(t, describe(mergeHost(t), 1482, "Costroid-Opportunity: opp-1\n"), tipCommit))
	line := "costroid: a Costroid-Opportunity: line changed after the merge makes the fact a different one, and the first stands\n"
	if code != exitRejected || !strings.Contains(stderr, line) {
		t.Errorf("exit %d, stderr lacks %q:\n%s", code, line, stderr)
	}
	troubleshootingLists(t, strings.TrimSuffix(line, "\n"))
}

// TestMergedDryRunPrintsTheOpportunities prints the document integration/v0.11
// takes, and what the description names that it leaves out.
func TestMergedDryRunPrintsTheOpportunities(t *testing.T) {
	atSweepNow(t)
	stub, host := newMergeStub(t), describe(mergeHost(t), 1482, "Costroid-Opportunity: opp-1\nCostroid-Opportunity: !\n")
	env := stub.pushEnv(t, host, tipCommit)
	var stdout, stderr bytes.Buffer
	code := merged(context.Background(), []string{"--dry-run"}, stub.server.Client(), func(name string) string { return env[name] }, testPace, &stdout, &stderr)
	if code != 0 || !strings.Contains(stdout.String(), `"opportunities":["opp-1"]}`) || !strings.Contains(stderr.String(), "costroid: warning: merge 903114-1482 leaves out 1 line of its description") {
		t.Errorf("exit %d, printed %s%s", code, stdout.String(), stderr.String())
	}
}

// reported gives a pull request of the host a last commit, and the comment a
// report left on commit, which names ids.
func reported(host *scmtest.Stub, number int, head, commit, login string, ids ...string) *scmtest.Stub {
	for index := range host.Pulls {
		if host.Pulls[index].Number == number {
			host.Pulls[index].HeadSHA = head
		}
	}
	host.Comments = append(host.Comments,
		scmtest.Comment{ID: 1, Body: "Looks good.", Login: "octocat"},
		scmtest.Comment{ID: 2, Body: comment.Marker + "\nThe report.\n\n" + opportunity.Report(commit, ids) + "\n", Login: login})
	return host
}

// sentOpportunities are the ids of the last merge fact sent.
func (s *mergeStub) sentOpportunities(t *testing.T) []string {
	t.Helper()
	var sent mergeDocument
	if len(s.bodies) == 0 {
		t.Fatal("no merge fact was sent")
	}
	if err := json.Unmarshal(s.bodies[len(s.bodies)-1], &sent); err != nil {
		t.Fatal(err)
	}
	return sent.Opportunities
}

// TestMergedSendsWhatTheReportSaysTheChangeActsOn: nobody writes a line. The
// comment counts when an App wrote it, and only for the last commit.
func TestMergedSendsWhatTheReportSaysTheChangeActsOn(t *testing.T) {
	atSweepNow(t)
	const bot = "github-actions[bot]"
	_, nine := opportunityLines(9)
	for _, c := range []struct {
		name, body, commit, login string
		ids, want                 []string
		says                      string
	}{
		{"the report", "", branchWork, bot, []string{"opp-7"}, []string{"opp-7"}, "names 1 opportunity: opp-7\n"},
		{"another App's report", "", branchWork, "costroid-example[bot]", []string{"opp-7"}, []string{"opp-7"}, "names 1 opportunity: opp-7\n"},
		{"beside a line", "Costroid-Opportunity: opp-2\n", branchWork, bot, []string{"opp-7", "opp-2"}, []string{"opp-2", "opp-7"}, "names 2 opportunities: opp-2, opp-7\n"},
		{"a ninth", "", branchWork, bot, nine, nine[:8], "names the first 8 opportunities, the most a merge fact holds, and leaves out opp-9\n"},
		{"a report on an earlier commit", "", groupCommit, bot, []string{"opp-7"}, nil, ""},
		{"a person's comment", "", branchWork, "octocat", []string{"opp-7"}, nil, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			stub := newV11MergeStub(t)
			host := reported(describe(mergeHost(t), 1482, c.body), 1482, branchWork, c.commit, c.login, c.ids...)
			code, _, stderr := stub.merged(t, stub.pushEnv(t, host, tipCommit))
			if got := stub.sentOpportunities(t); code != 0 || !slices.Equal(got, c.want) || !strings.Contains(stderr, c.says) || strings.Contains(stderr, "could not be read") {
				t.Errorf("exit %d, sent %q, want %q:\n%s", code, got, c.want, stderr)
			}
			validMergeDocument(t, contractSchema(t, contractV11, "MergeDocument"), stub.bodies[0])
		})
	}
	stub := newV09MergeStub(t)
	host := reported(mergeHost(t), 1482, branchWork, branchWork, bot, "opp-7")
	if code, _, stderr := stub.merged(t, stub.pushEnv(t, host, tipCommit)); code != 0 || stub.sentOpportunities(t) != nil || slices.ContainsFunc(host.Requests, func(asked string) bool { return strings.Contains(asked, "/comments") }) {
		t.Errorf("by v0.9: exit %d, sent %s, asked %q:\n%s", code, stub.bodies[0], host.Requests, stderr)
	}
}

// TestASweepReadsTheReportOnceForEachMerge: a fact the platform holds keeps its
// ids in every later sweep, also when the comment is gone.
func TestASweepReadsTheReportOnceForEachMerge(t *testing.T) {
	atSweepNow(t)
	stub := newV11MergeStub(t)
	host := reported(sweepHost(t), 1488, branchWork, branchWork, "github-actions[bot]", "opp-7")
	code, _, stderr := stub.merged(t, stub.scheduleEnv(t, host))
	if code != 0 || !slices.Equal(stub.held["903114-1488"].Opportunities, []string{"opp-7"}) || !strings.Contains(stderr, "costroid: merge 903114-1488 names 1 opportunity: opp-7\n") {
		t.Fatalf("exit %d, holds %+v:\n%s", code, stub.held["903114-1488"], stderr)
	}
	asked, puts := len(host.Requests), len(stub.puts)
	host.Comments = nil
	code, stdout, stderr := stub.merged(t, stub.scheduleEnv(t, host), "--json")
	if code != 0 || len(stub.puts) != puts || !strings.Contains(stderr, "already held the merge fact of 1 of the span's merged pull requests") ||
		!strings.Contains(stdout, `"merge_id":"903114-1488","pull_request":1488,"status":200,"run_identity":"unverified"`) {
		t.Errorf("again: exit %d, %d facts sent, printed %s:\n%s", code, len(stub.puts)-puts, stdout, stderr)
	}
	if slices.ContainsFunc(host.Requests[asked:], func(asked string) bool { return strings.Contains(asked, "/comments") }) {
		t.Errorf("the comments were read again: %q", host.Requests[asked:])
	}
}

// TestCommentsThatCannotBeReadLeaveTheDescription sends the fact all the same.
func TestCommentsThatCannotBeReadLeaveTheDescription(t *testing.T) {
	atSweepNow(t)
	stub := newV11MergeStub(t)
	host := reported(describe(mergeHost(t), 1482, "Costroid-Opportunity: opp-2\n"), 1482, branchWork, branchWork, "github-actions[bot]", "opp-7")
	host.Fail["GET /comments"] = http.StatusForbidden
	code, _, stderr := stub.merged(t, stub.pushEnv(t, host, tipCommit))
	if got := stub.sentOpportunities(t); code != 0 || !slices.Equal(got, []string{"opp-2"}) ||
		!strings.Contains(stderr, "costroid: warning: the comments of pull request 1482 of github.com/example/widgets could not be read (") ||
		!strings.Contains(stderr, "), so merge 903114-1482 names only the opportunities of its description\n") {
		t.Errorf("exit %d, sent %q:\n%s", code, got, stderr)
	}
	troubleshootingLists(t, "costroid: warning: the comments of pull request <number> of <repo> could not be read (<error>), so merge <id> names only the opportunities of its description")
}
