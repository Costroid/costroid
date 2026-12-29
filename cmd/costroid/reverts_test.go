package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/scm/scmtest"
)

const (
	revertID     = "903114-1490-1482"
	revertedLine = "costroid: revert " + revertID + ", pull request 1490 of github.com/example/widgets says it reverts 1482: stored as token_verified\n"
	// revertBody is integration/v0.22's examples/RevertDocument.json, on one
	// line.
	revertBody = `{"repo":"github.com/example/widgets","pull_request":1482,"reverted_by":1490,"reverted_at":"2026-12-05T09:12:40Z","stated_in":"description"}`
)

// newV22MergeStub is a platform that states every version merged sends by,
// with its revert paths, whose sweeps are held to integration/v0.22.
func newV22MergeStub(t *testing.T) *mergeStub {
	t.Helper()
	stub := newV15MergeStub(t)
	stub.states[contractV22.path()] = contractV22
	stub.closures.reverts = map[string]heldRevert{}
	for _, name := range []string{"SweepDocument", "Sweep", "RevertDocument", "Revert", "RevertList"} {
		stub.closures.schemas[name] = contractSchema(t, contractV22, name)
	}
	return stub
}

func (c *closureStub) revertAnswer(held heldRevert) []byte {
	document := map[string]any{
		"revert_id": held.ID, "repo": held.Repo, "pull_request": held.PullRequest, "reverted_by": held.RevertedBy,
		"reverted_at": held.RevertedAt, "stated_in": held.StatedIn, "run_identity": held.RunIdentity, "ref": nil,
	}
	if held.RunIdentity == tokenVerified {
		document["ref"] = c.parent.ref
	}
	data, _ := json.Marshal(document)
	c.valid("Revert", data)
	return data
}

// serveReverts answers the revert paths as the contract's table says.
func (c *closureStub) serveReverts(w http.ResponseWriter, r *http.Request, rest string, body []byte) {
	id := strings.TrimPrefix(rest, "/reverts/")
	held, found := c.reverts[id]
	grade := c.grade(r)
	switch r.Method {
	case http.MethodGet:
		c.asked = append(c.asked, r.URL.Query())
		var listed []json.RawMessage
		for _, one := range c.reverts {
			if one.Repo == r.URL.Query().Get("repo") && slices.Contains(strings.Split(r.URL.Query().Get("reverted_by"), ","), strconv.Itoa(one.RevertedBy)) {
				listed = append(listed, c.revertAnswer(one))
			}
		}
		answer, _ := json.Marshal(map[string]any{"reverts": append([]json.RawMessage{}, listed...)})
		c.valid("RevertList", answer)
		w.Write(answer)
	case http.MethodDelete:
		switch {
		case !found:
			refuse(w, http.StatusNotFound, revertNotFound)
		case held.RunIdentity == tokenVerified && grade != tokenVerified:
			refuse(w, http.StatusConflict, "REVERT_HELD")
		default:
			delete(c.reverts, id)
			w.WriteHeader(http.StatusNoContent)
		}
	case http.MethodPut:
		c.valid("RevertDocument", body)
		sent := heldRevert{ID: id, RunIdentity: grade}
		json.Unmarshal(body, &sent.revertDocument)
		for other, one := range c.reverts {
			if other != id && one.PullRequest == sent.PullRequest && one.RevertedBy == sent.RevertedBy {
				refuse(w, http.StatusConflict, "REVERT_CONFLICT")
				return
			}
		}
		switch {
		case found && held.revertDocument == sent.revertDocument && (held.RunIdentity == tokenVerified || grade == unverified):
			w.WriteHeader(http.StatusOK)
		case found && held.RunIdentity == tokenVerified && grade == unverified:
			refuse(w, http.StatusConflict, "REVERT_CONFLICT")
			return
		default:
			c.reverts[id] = sent
			w.WriteHeader(http.StatusCreated)
		}
		w.Write(c.revertAnswer(c.reverts[id]))
	}
}

// revertHost is GitHub with a pull request, 1490, that says it reverts 1482,
// which the push of the tests merged, and one, 1488, that says nothing.
func revertHost(t *testing.T) *scmtest.Stub {
	t.Helper()
	host := sweepHost(t)
	for index := range host.Pulls {
		if host.Pulls[index].Number == 1482 {
			host.Pulls[index].Files = []scmtest.File{{Name: "a.go"}, {Name: "b.go"}}
		}
	}
	merged := time.Date(2026, 12, 5, 9, 12, 40, 0, time.UTC)
	for index := range host.Pulls {
		if host.Pulls[index].Number == 1490 {
			host.Pulls[index] = scmtest.Pull{
				Number: 1490, State: "closed", UpdatedAt: merged, MergedAt: merged, MergeCommitSHA: otherMerge,
				Title: `Revert "Add a table"`, Body: "Reverts example/widgets#1482", Files: []scmtest.File{{Name: "a.go"}},
			}
		}
	}
	return host
}

// say changes the description of 1490 on the host.
func say(host *scmtest.Stub, body string) {
	for index := range host.Pulls {
		if host.Pulls[index].Number == 1490 {
			host.Pulls[index].Body = body
		}
	}
}

func (c *closureStub) revertCalls() []string {
	return slices.DeleteFunc(slices.Clone(c.calls), func(call string) bool { return strings.Contains(call, "/closures") })
}

// TestMergedSendsWhatAPullRequestReverted sends the contract's own example,
// then a sweep that states the reverts. A second run sends nothing the
// platform holds. Once the description no longer says it, the revert is
// withdrawn.
func TestMergedSendsWhatAPullRequestReverted(t *testing.T) {
	atSweepNow(t)
	stub, host := newV22MergeStub(t), revertHost(t)
	code, _, stderr := stub.merged(t, stub.scheduleEnv(t, host))
	if want := []string{"GET /reverts", "PUT /reverts/" + revertID, "PUT /sweeps/" + sweepID}; code != 0 || !slices.Equal(stub.closures.revertCalls(), want) {
		t.Fatalf("exit %d, asked %q, want %q:\n%s", code, stub.closures.revertCalls(), want, stderr)
	}
	if got := string(stub.closures.bodies["PUT /reverts/"+revertID]); got != revertBody {
		t.Errorf("the revert is %s", got)
	}
	if asked := stub.closures.asked[len(stub.closures.asked)-1]; asked.Get("reverted_by") != "1490,1488" || asked.Get("repo") != "github.com/example/widgets" {
		t.Errorf("GET /reverts asked %v", asked)
	}
	if got := stub.closures.sweeps[sweepID]; got != (sweepDocument{"github.com/example/widgets", sweepFrom, sweepTo, true}) {
		t.Errorf("the sweep is %+v", got)
	}
	for _, line := range []string{mergedVersionLine(contractV22), revertedLine, " to " + sweepTo + ", and every revert the merged ones state, is sent, stored as token_verified\n"} {
		if !strings.Contains(stderr, line) {
			t.Errorf("stderr lacks %q:\n%s", line, stderr)
		}
	}

	again := func(wants ...string) string {
		t.Helper()
		stub.closures.calls = nil
		code, _, stderr := stub.merged(t, stub.scheduleEnv(t, host))
		if want := append(append([]string{"GET /reverts"}, wants...), "PUT /sweeps/"+sweepID); code != 0 || !slices.Equal(stub.closures.revertCalls(), want) || !stub.closures.sweeps[sweepID].Reverts {
			t.Fatalf("exit %d, asked %q, want %q:\n%s", code, stub.closures.revertCalls(), want, stderr)
		}
		return stderr
	}
	again()
	say(host, "Reverts #1482\n\nThe same, said another way.")
	again()
	say(host, "It takes nothing back.")
	stderr = again("DELETE /reverts/" + revertID)
	if want := "costroid: revert " + revertID + ", pull request 1490 of github.com/example/widgets: withdrawn, because the pull request no longer says it reverts 1482\n"; !strings.Contains(stderr, want) || len(stub.closures.reverts) != 0 {
		t.Errorf("stderr lacks %q:\n%s", want, stderr)
	}
	troubleshootingLists(t,
		"costroid: Costroid Platform states integration/v<version>, which takes no revert, so merged sent none",
		"costroid: revert <id>, pull request <number> of <repo> says it reverts <number>: stored as <grade>",
		"costroid: revert <id>, pull request <number> of <repo>: withdrawn, because the pull request no longer says it reverts <number>",
		"costroid: revert <id>, pull request <number> of <repo>: withdrawn, because this job sends it under an id of its own",
		"costroid: pull request <number> reverts <count> of the <count> commits of <number>, so <number> is not sent as reverted",
		"costroid: pull request <number> says it reverts <number> and changes <count> of its <count> files, so <number> is not sent as reverted",
		"costroid: warning: pull request <number> says it reverts more than 20 pull requests, the most one states, so the <count> with the lowest numbers are not sent as reverted",
		"costroid: warning: what pull request <number> of <repo> reverted could not be read (<error>), so the sweep says nothing of reverts",
		"costroid: warning: one run stops after 500 questions about reverts, and this one asked <host> <count>, so the pull requests merged up to <instant> were not read for reverts and the sweep says nothing of reverts",
		"costroid: --dry-run printed <count> reverts and sent none",
		"costroid: the list of reverts Costroid Platform answered is not the contract's RevertList: <error>",
	)
}

// TestMergedPutsAHeldRevertRight replaces a revert of a lower grade, and one
// that another sender keeps under an id of its own and says otherwise. One of
// that sender that says the same stays.
func TestMergedPutsAHeldRevertRight(t *testing.T) {
	atSweepNow(t)
	document := revertDocument{"github.com/example/widgets", 1482, 1490, "2026-12-05T09:12:40Z", "description"}
	older := document
	older.StatedIn = "commit"
	for name, c := range map[string]struct {
		held heldRevert
		want []string
	}{
		"a lower grade":                       {heldRevert{revertID, document, unverified}, []string{"PUT /reverts/" + revertID}},
		"another place":                       {heldRevert{revertID, older, tokenVerified}, []string{"PUT /reverts/" + revertID}},
		"another sender's":                    {heldRevert{"theirs", older, unverified}, []string{"DELETE /reverts/theirs", "PUT /reverts/" + revertID}},
		"another sender's that says the same": {heldRevert{"theirs", document, tokenVerified}, nil},
	} {
		stub := newV22MergeStub(t)
		stub.closures.reverts[c.held.ID] = c.held
		code, _, stderr := stub.merged(t, stub.scheduleEnv(t, revertHost(t)))
		want := append(append([]string{"GET /reverts"}, c.want...), "PUT /sweeps/"+sweepID)
		if code != 0 || !slices.Equal(stub.closures.revertCalls(), want) || !stub.closures.sweeps[sweepID].Reverts || len(stub.closures.reverts) != 1 {
			t.Errorf("%s: exit %d, asked %q, want %q:\n%s", name, code, stub.closures.revertCalls(), want, stderr)
		}
		if own := "costroid: revert theirs, pull request 1490 of github.com/example/widgets: withdrawn, because this job sends it under an id of its own\n"; (name == "another sender's") != strings.Contains(stderr, own) {
			t.Errorf("%s: stderr\n%s", name, stderr)
		}
		for _, one := range stub.closures.reverts {
			if one.RunIdentity != tokenVerified || one.revertDocument != document {
				t.Errorf("%s: the platform holds %+v", name, one)
			}
		}
	}
}

// TestASweepSaysNothingOfRevertsThatDidNotGo answers each step of the reverts
// with a refusal, and each question to GitHub with a failure. The sweep of
// the closures goes all the same, without the key.
func TestASweepSaysNothingOfRevertsThatDidNotGo(t *testing.T) {
	atSweepNow(t)
	refusal := func(status int, code string) []turn {
		return []turn{{status: status, body: `{"error":{"code":"` + code + `","message":"x"}}`}}
	}
	for name, c := range map[string]struct {
		answers map[string][]turn
		fail    map[string]int
		body    string
		held    bool
		code    int
		says    string
	}{
		"the list is refused":        {answers: map[string][]turn{"GET /reverts": refusal(403, "AUTH_TOKEN_SCOPE")}, code: 1, says: "The token lacks merges:write"},
		"a revert is refused":        {answers: map[string][]turn{"PUT /reverts/" + revertID: refusal(422, "REVERT_IDENTITY_MISMATCH")}, code: 1, says: "A verified run token names another repository than repo"},
		"the day is spent":           {answers: map[string][]turn{"PUT /reverts/" + revertID: refusal(429, "QUOTA_REVERTS_PER_DAY")}, says: "run this job again after midnight UTC"},
		"a withdrawal is refused":    {answers: map[string][]turn{"DELETE /reverts/" + revertID: refusal(409, "REVERT_HELD")}, body: "Nothing.", held: true, code: 1, says: "is withdrawn only under a run token"},
		"the files cannot be read":   {fail: map[string]int{"GET /repos/example/widgets/pulls/1490/files": 403}, says: "warning: what pull request 1490 of github.com/example/widgets reverted could not be read (scm: GET "},
		"a number cannot be read":    {fail: map[string]int{"GET /repos/example/widgets/pulls/1482": 500}, says: "so the sweep says nothing of reverts\n"},
		"the commits cannot be read": {fail: map[string]int{"GET /repos/example/widgets/pulls/1490/commits": 502}, body: "It broke.", says: "so the sweep says nothing of reverts\n"},
	} {
		stub, host := newV22MergeStub(t), revertHost(t)
		stub.closures.answers = c.answers
		if stub.closures.answers == nil {
			stub.closures.answers = map[string][]turn{}
		}
		host.Fail = c.fail
		if c.body != "" {
			say(host, c.body)
		}
		if c.held {
			stub.closures.reverts[revertID] = heldRevert{revertID, revertDocument{"github.com/example/widgets", 1482, 1490, "2026-12-05T09:12:40Z", "description"}, tokenVerified}
		}
		code, _, stderr := stub.merged(t, stub.scheduleEnv(t, host))
		sweep, sent := stub.closures.sweeps[sweepID]
		if code != c.code || !sent || sweep.Reverts || !strings.Contains(stderr, c.says) || strings.Contains(string(stub.closures.bodies["PUT /sweeps/"+sweepID]), "reverts") {
			t.Errorf("%s: exit %d, sweep %+v (%v), stderr lacks %q:\n%s", name, code, sweep, sent, c.says, stderr)
		}
	}
}

// TestAnEarlierPlatformGetsNoRevert sends by integration/v0.15 what it always
// sent, and asks GitHub nothing about reverts.
func TestAnEarlierPlatformGetsNoRevert(t *testing.T) {
	atSweepNow(t)
	stub, host := newV15MergeStub(t), revertHost(t)
	code, _, stderr := stub.merged(t, stub.scheduleEnv(t, host))
	if want := "costroid: Costroid Platform states integration/v0.15, which takes no revert, so merged sent none\n"; code != 0 || !strings.Contains(stderr, want) || !slices.Equal(stub.closures.revertCalls(), []string{"PUT /sweeps/" + sweepID}) {
		t.Errorf("exit %d, asked %q, stderr lacks %q:\n%s", code, stub.closures.revertCalls(), want, stderr)
	}
	if got := string(stub.closures.bodies["PUT /sweeps/"+sweepID]); strings.Contains(got, "reverts") {
		t.Errorf("the sweep is %s", got)
	}
	if slices.ContainsFunc(host.Requests, func(asked string) bool { return strings.Contains(asked, "/files") }) {
		t.Errorf("GitHub was asked %q", host.Requests)
	}
}

// TestMergedSaysWhatItDoesNotTakeForARevert names the part of the files and
// of the commits, and states the sweep: nothing is left to send.
func TestMergedSaysWhatItDoesNotTakeForARevert(t *testing.T) {
	atSweepNow(t)
	const part = "7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d105b0e2f"
	for body, want := range map[string]string{
		"Reverts #1488":                     "costroid: pull request 1490 says it reverts 1488 and changes 0 of its 1 file, so 1488 is not sent as reverted\n",
		"This reverts commit " + part + ".": "costroid: pull request 1490 reverts 1 of the 2 commits of 1488, so 1488 is not sent as reverted\n",
	} {
		stub, host := newV22MergeStub(t), revertHost(t)
		say(host, body)
		for index := range host.Pulls {
			if host.Pulls[index].Number == 1488 {
				host.Pulls[index].Files, host.Pulls[index].Commits = []scmtest.File{{Name: "z.go"}}, []string{part, branchWork}
			}
		}
		code, _, stderr := stub.merged(t, stub.scheduleEnv(t, host))
		if code != 0 || !strings.Contains(stderr, want) || !stub.closures.sweeps[sweepID].Reverts || len(stub.closures.reverts) > 0 {
			t.Errorf("exit %d, stderr lacks %q:\n%s", code, want, stderr)
		}
	}
}

// TestOneRunAsksSoMuchAboutReverts stops at the most questions one run asks,
// sends the newest, and states no reverts in the sweep.
func TestOneRunAsksSoMuchAboutReverts(t *testing.T) {
	atSweepNow(t)
	stub, host := newV22MergeStub(t), revertHost(t)
	var lines strings.Builder
	for number := 1; number <= 100; number++ {
		fmt.Fprintf(&lines, "Reverts #%d\n", number)
	}
	for index := range 6 {
		at := sweepNow.Add(-time.Duration(24+index) * time.Hour)
		host.Pulls = append(host.Pulls, scmtest.Pull{Number: 1500 - index, State: "closed", UpdatedAt: at, MergedAt: at, MergeCommitSHA: otherMerge, Body: lines.String()})
	}
	code, _, stderr := stub.merged(t, stub.scheduleEnv(t, host))
	if want := "costroid: warning: one run stops after 500 questions about reverts, and this one asked GitHub 50"; code != 0 || !strings.Contains(stderr, want) || stub.closures.sweeps[sweepID].Reverts {
		t.Errorf("exit %d, sweep %+v, stderr lacks %q:\n%s", code, stub.closures.sweeps[sweepID], want, stderr)
	}
	// 1490 merged after the sixth, so it was read and sent.
	if len(stub.closures.reverts) != 1 {
		t.Errorf("the platform holds %+v", stub.closures.reverts)
	}
}

// TestMergedDryRunPrintsTheReverts prints the revert as one object and
// reaches no platform.
func TestMergedDryRunPrintsTheReverts(t *testing.T) {
	atSweepNow(t)
	stub := newV22MergeStub(t)
	code, stdout, stderr := stub.merged(t, stub.scheduleEnv(t, revertHost(t)), "--dry-run")
	want := `{"schema":"costroid.merged-revert/0.1","revert_id":"` + revertID + `","document":` + revertBody + "}\n"
	if code != 0 || !strings.HasSuffix(stdout, want) || !strings.HasSuffix(stderr, "costroid: --dry-run printed 1 revert and sent none\n") || len(stub.sentRequests()) > 0 {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// TestMergedOnGitLabSendsWhatAMergeRequestReverted reads the message of the
// commit a merge request merged as, and sends the revert with the job's token.
func TestMergedOnGitLabSendsWhatAMergeRequestReverted(t *testing.T) {
	const id = "gitlab-4242-16-12"
	stub, host := newV22MergeStub(t), sweepGitLab(t)
	for index := range host.Merges {
		if host.Merges[index].Number == 16 {
			host.Merges[index].Title = `Revert "Add a table"`
		}
	}
	host.Landed = map[string]scmtest.Landed{merge1488: {Message: "Revert \"Add a table\"\n\nThis reverts commit " + tipCommit}}
	code, _, stderr := stub.merged(t, gitLabPushEnv(host, nil), "--installation-id", mergeNamespace)
	want := heldRevert{id, revertDocument{"gitlab.com/example/tools/widgets", 12, 16, "2026-12-02T03:17:04Z", "commit"}, tokenVerified}
	if code != 0 || stub.closures.reverts[id] != want || !stub.closures.sweeps[gitLabSweepID].Reverts {
		t.Errorf("exit %d, the platform holds %+v:\n%s", code, stub.closures.reverts, stderr)
	}
	if line := "costroid: revert " + id + ", merge request 16 of gitlab.com/example/tools/widgets says it reverts 12: stored as token_verified\n"; !strings.Contains(stderr, line) {
		t.Errorf("stderr lacks %q:\n%s", line, stderr)
	}
}
