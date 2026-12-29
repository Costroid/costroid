package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/scm/scmtest"
)

const (
	ownHost         = "gitlab.example.com"
	ownInstallation = "gitlab-instance:" + ownHost
	ownMergeID      = "gitlab-b84e2e8ded4f-4242-12"
	ownSweepID      = "gitlab-b84e2e8ded4f-4242-88120-731905"
	ownRepository   = ownHost + "/example/tools/widgets"
)

// newV15MergeStub is a platform that states every version merged sends by.
func newV15MergeStub(t *testing.T) *mergeStub {
	t.Helper()
	stub := newV14MergeStub(t)
	stub.states[contractV15.path()] = contractV15
	return stub
}

// ownPushEnv is gitLabPushEnv on a GitLab server of the team's own.
func ownPushEnv(host *scmtest.GitLab, changed map[string]string) map[string]string {
	env := gitLabPushEnv(host, changed)
	env["CI_SERVER_HOST"] = ownHost
	return env
}

// tokenIssuedAt is a run token that names no more than when it was issued.
func tokenIssuedAt(at time.Time) string {
	part := base64.RawURLEncoding.EncodeToString
	return part([]byte(`{"alg":"RS256"}`)) + "." + part(fmt.Appendf(nil, `{"iat":%d}`, at.Unix())) + ".c2lnbmF0dXJl"
}

// The contract's example of a merge id of a GitLab a tenant runs, and its
// installation id, are what this binary writes.
func TestTheIDsOfAGitLabOfYourOwnAreTheContracts(t *testing.T) {
	if got := "gitlab-" + hostDigits(ownHost) + "-42-318"; got != "gitlab-b84e2e8ded4f-42-318" {
		t.Errorf("the merge id is %s", got)
	}
	schema := contractSchema(t, contractV15, "InstallationId")
	for given, want := range map[string]string{
		ownInstallation:                      ownInstallation,
		"gitlab-instance:GitLab.Example.com": ownInstallation,
		"gitlab-instance:10.0.0.7":           "gitlab-instance:10.0.0.7",
		mergeNamespace:                       mergeNamespace,
		"58120394":                           "github:58120394",
	} {
		got, err := senderInstallation(given)
		if err != nil || got != want || schema.Validate(got) != nil {
			t.Errorf("%s is read as %q, %v", given, got, err)
		}
	}
	for _, given := range []string{"gitlab-instance:", "gitlab-instance:gitlab.com", "gitlab-instance:gitlab.example.com:8443", "gitlab-instance:https://gitlab.example.com", "gitlab-instance:gitlab.example.com/gitlab", "gitlab-instance:-a", mergeNamespace + "@" + ownHost} {
		if got, err := senderInstallation(given); err == nil {
			t.Errorf("%s is read as %s", given, got)
		}
	}
}

// A job of a team's own GitLab sends by integration/v0.15 alone, under the
// server's installation, with the host's digits in each id. The platform holds
// no key of the server, so the facts go again without the token, the first
// refusal is the last, and no closure path is given the token.
func TestMergedFromAGitLabOfYourOwn(t *testing.T) {
	stub, host := newV15MergeStub(t), sweepGitLab(t)
	stub.closures.held["gitlab-b84e2e8ded4f-4242-15"] = storedClosure{closureDocument{ownRepository, 15, "2026-12-01T09:00:00Z"}, unverified}
	code, _, stderr := stub.merged(t, ownPushEnv(host, nil), "--installation-id", ownInstallation)
	const at = " of " + ownRepository + ": "
	want := mergedVersionLine(contractV15) +
		"costroid: merge " + ownMergeID + ", merge request 12" + at + "stored as unverified\n" +
		"costroid: merge " + ownMergeID + " reads unverified because Costroid Platform holds no signing key of gitlab.example.com for this job's ID token, so it went without the token\n" +
		"costroid: merge gitlab-b84e2e8ded4f-4242-16, merge request 16" + at + "no push job sent it, so the sweep did; stored as unverified\n" +
		"costroid: closure gitlab-b84e2e8ded4f-4242-15, merge request 15" + at + "withdrawn, because the merge request is open again\n" +
		"costroid: closure gitlab-b84e2e8ded4f-4242-14, merge request 14" + at + "stored as unverified\n" + noRevertPath(contractV15) +
		"costroid: sweep " + ownSweepID + " of " + ownRepository + ": every merge request closed without a merge from " + sweepFrom + " to " + sweepTo + " is sent, stored as unverified\n"
	if code != 0 || stderr != want {
		t.Fatalf("exit %d, stderr %q, want %q", code, stderr, want)
	}
	if got := stub.requests[:5]; !slices.Equal(got, []string{
		"GET /api/integration/v0.22/identity",
		"GET /api/integration/v0.15/identity",
		"PUT /api/integration/v0.15/merges/" + ownMergeID, "PUT /api/integration/v0.15/merges/" + ownMergeID,
		"PUT /api/integration/v0.15/merges/gitlab-b84e2e8ded4f-4242-16",
	}) {
		t.Errorf("the platform was asked %q", stub.requests)
	}
	for index, token := range []string{testRunToken, "", ""} {
		if sent := stub.puts[index].Header; sent.Get("Costroid-Run-Token") != token || sent.Get("Costroid-Installation-Id") != ownInstallation {
			t.Errorf("fact %d went with the headers %v", index, sent)
		}
	}
	if slices.ContainsFunc(stub.closures.tokens, func(token string) bool { return token != "" }) {
		t.Errorf("a closure path was given a run token: %q", stub.closures.tokens)
	}
	validMergeDocument(t, contractSchema(t, contractV15, "MergeDocument"), stub.bodies[0])
}

// Once the tenant stated the server's key, the fact reads instance_verified
// and names its branch.
func TestMergedFromAGitLabOfYourOwnWhoseKeyIsStated(t *testing.T) {
	stub := newV15MergeStub(t)
	stub.keyStated = true
	code, stdout, stderr := stub.merged(t, ownPushEnv(gitLabMerges(t), nil), "--installation-id", ownInstallation, "--json")
	if want := "merge request 12 of " + ownRepository + ": stored as instance_verified, from a push to the protected branch main\n"; code != 0 || !strings.Contains(stderr, want) || strings.Contains(stderr, "reads unverified") {
		t.Errorf("exit %d, stderr lacks %q:\n%s", code, want, stderr)
	}
	if want := `"status":201,"run_identity":"instance_verified","ref":"refs/heads/main"}` + "\n"; !strings.HasSuffix(stdout, want) {
		t.Errorf("--json printed %s", stdout)
	}
}

// What names no server, another server or a platform that knows none is said
// in one line, and nothing is sent.
func TestMergedFromAGitLabOfYourOwnSaysWhyItSentNothing(t *testing.T) {
	const notServed = "costroid: this Costroid Platform does not serve integration/v0.15, the first version that takes a GitLab you run, so nothing was sent\n"
	for name, check := range map[string]struct {
		stub               func(*testing.T) *mergeStub
		host, installation string
		code               int
		want               string
	}{
		"an earlier platform": {newV14MergeStub, ownHost, ownInstallation, exitFailure, notServed},
		"another server": {newV15MergeStub, "gitlab.example.net", ownInstallation, exitFailure,
			"costroid: CI_SERVER_HOST is \"gitlab.example.net\", so this job sends under --installation-id gitlab-instance:gitlab.example.net, not " + ownInstallation + "\n" + seeTroubleshooting},
		"a job on gitlab.com": {newV15MergeStub, "gitlab.com", ownInstallation, exitFailure,
			"costroid: --installation-id is " + ownInstallation + ", and this job runs on gitlab.com: pass gitlab-namespace: and the number in CI_PROJECT_NAMESPACE_ID\n" + seeTroubleshooting},
	} {
		t.Run(name, func(t *testing.T) {
			stub := check.stub(t)
			env := gitLabPushEnv(gitLabMerges(t), map[string]string{"CI_SERVER_HOST": check.host})
			code, _, stderr := stub.merged(t, env, "--installation-id", check.installation)
			if code != check.code || stderr != check.want || len(stub.puts) != 0 {
				t.Errorf("exit %d, stderr %q, want %q", code, stderr, check.want)
			}
		})
	}
	stub := newV15MergeStub(t)
	stub.answers[ownMergeID] = []turn{{http.StatusConflict, `{"error":{"code":"INSTALLATION_NOT_BOUND","message":"x"}}`}}
	code, _, stderr := stub.merged(t, ownPushEnv(gitLabMerges(t), nil), "--installation-id", ownInstallation)
	if want := "The tenant does not hold " + ownInstallation + ": an administrator adds it on Costroid Platform's CI integration page, as https://docs.costroid.com/connect shows, then run this job again\n"; code != 0 || !strings.HasSuffix(stderr, want) {
		t.Errorf("a server nobody added: exit %d, stderr %q, want it to end %q", code, stderr, want)
	}
}

// By integration/v0.15 GitLab.com's ID token goes with a closure, a withdrawal
// and a sweep as it goes with a merge fact.
func TestMergedOnGitLabComSendsItsTokenWithAClosure(t *testing.T) {
	stub, host := newV15MergeStub(t), sweepGitLab(t)
	code, _, stderr := stub.merged(t, gitLabPushEnv(host, nil), "--installation-id", mergeNamespace)
	if want := []string{"GET /closures", "PUT /closures/gitlab-4242-14", "PUT /sweeps/" + gitLabSweepID}; code != 0 || !slices.Equal(stub.closures.calls, want) {
		t.Fatalf("exit %d, asked %q, want %q:\n%s", code, stub.closures.calls, want, stderr)
	}
	if want := []string{"", testRunToken, testRunToken}; !slices.Equal(stub.closures.tokens, want) {
		t.Errorf("the closure paths were given the run tokens %q, want %q", stub.closures.tokens, want)
	}
	if !strings.HasPrefix(stderr, mergedVersionLine(contractV15)) || !strings.HasSuffix(stderr, " is sent, stored as token_verified\n") {
		t.Errorf("stderr %q", stderr)
	}
}

// A close and a merge more than 60 seconds after the run token wait for the
// next run, one inside them goes, and the sweep ends when the token was issued.
func TestMergedHoldsASweepToItsRunToken(t *testing.T) {
	issued := sweepNow.Add(-10 * time.Minute)
	closed := func(number int, after time.Duration) scmtest.MergeRequest {
		return scmtest.MergeRequest{Number: number, State: "closed", UpdatedAt: issued.Add(after), ClosedAt: issued.Add(after)}
	}
	host := gitLabMerges(t)
	host.Merges = append(host.Merges, closed(20, 60*time.Second), closed(21, 61*time.Second),
		scmtest.MergeRequest{Number: 22, State: "merged", MergedAt: issued.Add(2 * time.Minute), UpdatedAt: issued.Add(2 * time.Minute), MergeCommitSHA: merge1488})
	stub := newV15MergeStub(t)
	stub.runToken = tokenIssuedAt(issued)
	env := gitLabPushEnv(host, map[string]string{mergeTokenVariable: stub.runToken})
	code, _, stderr := stub.merged(t, env, "--installation-id", mergeNamespace)
	if want := "costroid: 2 merge requests ended after this job's run token was issued, and the next run sends what they say\n"; code != 0 || !strings.Contains(stderr, want) {
		t.Errorf("exit %d, stderr lacks %q:\n%s", code, want, stderr)
	}
	if want := []string{"GET /closures", "PUT /closures/gitlab-4242-20", "PUT /sweeps/" + gitLabSweepID}; !slices.Equal(stub.closures.calls, want) || len(stub.puts) != 1 {
		t.Errorf("%d merge facts, and the closure paths were asked %q, want %q", len(stub.puts), stub.closures.calls, want)
	}
	if got := stub.closures.sweeps[gitLabSweepID]; got.To != "2026-12-06T03:07:04Z" {
		t.Errorf("the sweep is %+v", got)
	}

	// A version before it holds nothing to the token.
	earlier := newV14MergeStub(t)
	earlier.runToken = stub.runToken
	if code, _, stderr := earlier.merged(t, env, "--installation-id", mergeNamespace); code != 0 || earlier.closures.sweeps[gitLabSweepID].To != sweepTo || len(earlier.closures.held) != 2 {
		t.Errorf("by v0.14: exit %d, the sweep %+v:\n%s", code, earlier.closures.sweeps, stderr)
	}
}

// GitHub's sweep is held to its token too.
func TestMergedOnGitHubHoldsASweepToItsRunToken(t *testing.T) {
	atSweepNow(t)
	stub := newV15MergeStub(t)
	stub.runToken = tokenIssuedAt(sweepNow.Add(-5 * time.Second))
	code, _, stderr := stub.merged(t, stub.pushEnv(t, mergeHost(t), groupCommit, tipCommit))
	if got := stub.closures.sweeps[sweepID]; code != 0 || got.To != "2026-12-06T03:16:59Z" || !strings.HasPrefix(stderr, mergedVersionLine(contractV15)) {
		t.Errorf("exit %d, the sweep %+v:\n%s", code, got, stderr)
	}
}

// connect asks for nothing but the tenant's installations, by the version that
// lists a server, and sends no proof even when the job holds one.
func TestConnectLooksUpAGitLabOfYourOwn(t *testing.T) {
	const held = `[{"id":"` + ownInstallation + `","tenant_id":"` + testTenant + `","owner_id":"` + ownHost + `","status":"active","proof_kind":"stated","bound_at":"2026-12-23T08:02:11Z","proven_at":"2026-12-23T08:02:11Z","ended_at":null}]`
	inJob := gitlabEnv()
	inJob["CI_SERVER_HOST"] = "GitLab.Example.com"
	outside := map[string]string{platformTokenVariable: testIntegrationToken}
	for name, check := range map[string]struct {
		installations, refused string
		env                    map[string]string
		args                   []string
		code                   int
		want                   string
	}{
		"added":            {held, "", inJob, nil, 0, "costroid: tenant " + testTenant + " holds " + ownInstallation + ", as an administrator added it, so its jobs can send without a proof\n"},
		"added, by its id": {held, "", outside, []string{"--installation-id", ownInstallation}, 0, "costroid: tenant " + testTenant + " holds " + ownInstallation + ", as an administrator added it, so its jobs can send without a proof\n"},
		"not added": {"[]", "", inJob, nil, exitFailure,
			"costroid: tenant " + testTenant + " does not hold " + ownInstallation + ": an administrator adds it on Costroid Platform's CI integration page\n" + seeTroubleshooting},
		"ended": {strings.Replace(held, `"active"`, `"revoked"`, 1), "", inJob, nil, exitFailure,
			"costroid: tenant " + testTenant + " does not hold " + ownInstallation + ": an administrator adds it on Costroid Platform's CI integration page\n" + seeTroubleshooting},
		"an earlier platform": {held, "404 NOT_FOUND", inJob, nil, exitRejected,
			"costroid: this Costroid Platform does not serve integration/v0.15, the first version that takes a GitLab you run\n"},
		"a token without identity:read": {held, "403 AUTH_TOKEN_SCOPE", inJob, nil, exitRejected,
			"costroid: Costroid Platform refused the identity request: 403 AUTH_TOKEN_SCOPE. The integration token needs identity:read.\n"},
		"another server's id": {held, "", inJob, []string{"--installation-id", "gitlab-instance:gitlab.example.net"}, exitFailure,
			"costroid: --installation-id is gitlab-instance:gitlab.example.net, and this job runs under " + ownInstallation + ": a job proves only its own owner\n" + seeTroubleshooting},
		"no host": {held, "", map[string]string{"GITLAB_CI": "true", platformTokenVariable: testIntegrationToken}, nil, exitFailure,
			"costroid: CI_SERVER_HOST is \"\", not the host of a GitLab\n" + seeTroubleshooting},
	} {
		t.Run(name, func(t *testing.T) {
			stub := newConnectStub(t)
			stub.server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/integration/v0.15/identity" || r.Header.Get("Authorization") != "Bearer "+testIntegrationToken {
					t.Errorf("connect asked %s %s", r.Method, r.URL.Path)
				}
				if status, code, refused := strings.Cut(check.refused, " "); refused {
					refuse(w, map[string]int{"403": http.StatusForbidden, "404": http.StatusNotFound}[status], code)
					return
				}
				w.Write([]byte(`{"contract":{"version":"0.15"},"tenant":{"id":"` + testTenant + `"},"installations":` + check.installations + `}`))
			})
			code, stdout, stderr := stub.connect(t, check.env, check.args...)
			if code != check.code || stdout != "" || stderr != check.want {
				t.Errorf("exit %d, stdout %q, stderr %q, want %q", code, stdout, stderr, check.want)
			}
		})
	}
}

// Rows of a team's own GitLab go by integration/v0.16, or by v0.15 to a platform
// that states no later version, under the server's installation and with no run
// token.
func TestExportFromAGitLabOfYourOwn(t *testing.T) {
	env := map[string]string{"GITLAB_CI": "true", "CI_SERVER_HOST": ownHost, platformTokenVariable: testIntegrationToken}
	args := []string{"--installation-id", ownInstallation, "--batch-id", "4242-88120-0123456789abcdef"}
	for _, version := range []contract{contractV16, contractV15} {
		stub := newPlatformStub(t, http.StatusAccepted, `{}`)
		if version == contractV15 {
			delete(stub.states, contractV16.path())
		}
		stub.states[contractV15.path()] = contractV15
		code, _, stderr := stub.export(t, env, args...)
		if code != 0 || len(stub.exports) != 1 || len(stub.identity) != 1 {
			t.Fatalf("v%s: exit %d, %d batches, identity answered %d times: %s", version.Version, code, len(stub.exports), len(stub.identity), stderr)
		}
		sent := stub.exports[0]
		if sent.URL.Path != version.path()+"/exports/4242-88120-0123456789abcdef" || sent.Header.Get("Costroid-Installation-Id") != ownInstallation || len(sent.Header.Values("Costroid-Run-Token")) != 0 {
			t.Errorf("the batch went to %s with %v", sent.URL.Path, sent.Header)
		}
		// The same rows of a job on GitLab.com go alike, byte for byte.
		other := newPlatformStub(t, http.StatusAccepted, `{}`)
		if other.export(t, env, "--installation-id", mergeNamespace, "--batch-id", "one"); len(other.bodies) != 1 || string(other.bodies[0]) != string(stub.bodies[0]) {
			t.Errorf("by v%s the rows are others than from GitLab.com", version.Version)
		}
	}
}

// Every way such rows are not taken is a line of its own, and no version
// before 0.15 is tried.
func TestExportFromAGitLabOfYourOwnSaysWhyItSentNothing(t *testing.T) {
	env := map[string]string{platformTokenVariable: testIntegrationToken}
	args := []string{"--installation-id", ownInstallation, "--batch-id", "one"}
	for name, check := range map[string]struct {
		set  func(*platformStub)
		rows string
		code int
		want string
	}{
		"an earlier platform": {func(stub *platformStub) { stub.states = speaksBefore16() }, exampleRows, exitRejected,
			"costroid: this Costroid Platform does not serve integration/v0.15, the first version that takes a GitLab you run, so nothing was sent, and " + exampleRows + " is kept\n"},
		"a token without identity:read": {func(stub *platformStub) {
			stub.identityRefused = &turn{http.StatusForbidden, `{"error":{"code":"AUTH_TOKEN_SCOPE","message":"x"}}`}
		}, exampleRows, exitRejected, "costroid: Costroid Platform refused the identity request: 403 AUTH_TOKEN_SCOPE\n"},
		"rows of an earlier release": {func(*platformStub) {}, earlierRows, exitFailure,
			"costroid: " + earlierRows + " holds rows an earlier release wrote, and integration/v0.15, the first version that takes a GitLab you run, does not take them\n" + seeTroubleshooting},
	} {
		t.Run(name, func(t *testing.T) {
			stub := newPlatformStub(t, http.StatusAccepted, `{}`)
			stub.states[contractV15.path()] = contractV15
			check.set(stub)
			code, _, stderr := stub.export(t, env, append(args, "--rows", check.rows)...)
			if code != check.code || stderr != check.want || len(stub.exports) != 0 {
				t.Errorf("exit %d, %d batches, stderr %q, want %q", code, len(stub.exports), stderr, check.want)
			}
		})
	}
	stub := newPlatformStub(t, http.StatusConflict, `{"error":{"code":"INSTALLATION_NOT_BOUND","message":"x"}}`)
	stub.states[contractV15.path()] = contractV15
	if code, _, stderr := stub.export(t, env, args...); code != 0 || !strings.HasSuffix(stderr, ": an administrator adds it on Costroid Platform's CI integration page, as https://docs.costroid.com/connect shows, and "+exampleRows+" is kept to send again\n") {
		t.Errorf("a server nobody added: exit %d, stderr %q", code, stderr)
	}
}

// In a job of such a server doctor asks for no scope to bind, and says whether
// an administrator added the server.
func TestDoctorLooksUpAGitLabOfYourOwn(t *testing.T) {
	for name, check := range map[string]struct {
		installations string
		served        bool
		want          string
	}{
		"added":               {`[{"id":"` + ownInstallation + `","status":"active"}]`, true, "ok: tenant " + testTenant + " holds " + ownInstallation + ", as an administrator added it"},
		"not added":           {"[]", true, "warn: tenant " + testTenant + " does not hold " + ownInstallation + ", so Costroid Platform refuses its rows with INSTALLATION_NOT_BOUND: an administrator adds it on Costroid Platform's CI integration page"},
		"an earlier platform": {"[]", false, "warn: this Costroid Platform does not serve integration/v0.15, the first version that takes a GitLab you run: update the platform, or send nothing from here"},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == integrationPath+"/tokens/current":
					w.Write([]byte(`{"scopes":["identity:read","rows:write"],"expires_at":"2027-01-01T08:00:00Z"}`))
				case check.served && r.URL.Path == contractV15.path()+"/identity":
					w.Write([]byte(`{"tenant":{"id":"` + testTenant + `"},"installations":` + check.installations + `}`))
				default:
					refuse(w, http.StatusNotFound, "NOT_FOUND")
				}
			}))
			defer server.Close()
			host := ghHost("", "")
			host.env[platformVariable], host.env[platformTokenVariable] = server.URL, doctorToken
			host.env["GITLAB_CI"], host.env["CI_SERVER_HOST"] = "true", ownHost
			lines := platformLines(context.Background(), t.TempDir(), host.host(), gitlabHost)
			if len(lines) != 2 || !strings.HasPrefix(lines[0].String(), "ok: COSTROID_PLATFORM_TOKEN in this shell carries identity:read and rows:write") || lines[1].String() != check.want {
				t.Errorf("doctor says %q, want %q", lines, check.want)
			}
		})
	}
}
