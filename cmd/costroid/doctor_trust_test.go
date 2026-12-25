package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
)

// The calls doctor makes to read the last run of the workflow init writes.
const (
	lastRunCall = `gh run list --workflow costroid.yml --event pull_request --status completed --limit 20 --json conclusion,databaseId --jq ` +
		`[.[] | select(.conclusion == "failure" or .conclusion == "success")][0] | select(.conclusion == "failure") | .databaseId`
	failedLogCall = "gh run view 4711 --log-failed"
	subjectCall   = "gh api repos/{owner}/{repo}/actions/oidc/customization/sub --jq select(.use_default != false) | .sub_claim_prefix"
)

// signedInPlan is a repository whose workflow signs its plan in with the
// job's ID token.
func signedInPlan(t *testing.T) (root, workflow string) {
	t.Helper()
	root = doctorRepository(t, map[string]string{"infra/main.tf": `provider "aws" { region = "eu-central-1" }` + "\n"})
	code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, githubHost, "--agent", noAgent, "--auth", oidcAuth)
	if code != 0 {
		t.Fatalf("init = %d %q %q", code, stdout, stderr)
	}
	return root, readFile(t, filepath.Join(root, initOut[githubHost]))
}

func TestDoctorNamesATrustThatRefusedTheSignIn(t *testing.T) {
	root, workflow := signedInPlan(t)
	const (
		shows = ", as https://docs.costroid.com/infrastructure#sign-in-with-no-stored-key shows, or go back to a stored key with costroid init github --agent none --auth api-key --force"
		start = "warn: the last run of .github/workflows/costroid.yml could not sign in to "
		token = ", which refused the job's ID token: "
	)
	for name, test := range map[string]struct {
		log, subject, workflow, want string
	}{
		"AWS": {
			log:     "plan\tPlan\tError: Cannot assume IAM Role: operation error STS: AssumeRoleWithWebIdentity, https response error StatusCode: 403, api error AccessDenied: Not authorized to perform sts:AssumeRoleWithWebIdentity",
			subject: "repo:acme/shop\n",
			want:    start + "AWS" + token + "check the role's ARN and have the role's trust policy accept the subject repo:acme/shop:pull_request" + shows,
		},
		"AWS, a job in an environment": {
			log:      "Not authorized to perform sts:AssumeRoleWithWebIdentity",
			subject:  "repo:acme@1234/shop@5678\n",
			workflow: strings.Replace(workflow, "    permissions:\n      contents: read\n      id-token: write\n", "    environment: staging\n    permissions:\n      contents: read\n      id-token: write\n", 1),
			want:     start + "AWS" + token + "check the role's ARN and have the role's trust policy accept the subject repo:acme@1234/shop@5678:environment:staging" + shows,
		},
		"AWS, a subject of the repository's own": {
			log:  "Not authorized to perform sts:AssumeRoleWithWebIdentity",
			want: start + "AWS" + token + "check the role's ARN and have the role's trust policy accept this workflow's pull requests" + shows,
		},
		"Azure": {
			log:     "AADSTS700213: No matching federated identity record found for presented assertion subject 'repo:acme/shop:pull_request'.",
			subject: "repo:acme/shop\n",
			want:    start + "Azure" + token + "have the identity's federated credential accept the subject repo:acme/shop:pull_request" + shows,
		},
		"Google Cloud, the provider": {
			log:     `{"error":"unauthorized_client","error_description":"The given credential is rejected by the attribute condition."}`,
			subject: "repo:acme/shop\n",
			want:    start + "Google Cloud" + token + "have the workload identity provider's condition accept this workflow's pull requests" + shows,
		},
		"Google Cloud, the service account": {
			log:  "Permission 'iam.serviceAccounts.getAccessToken' denied on resource (or it may not exist).",
			want: start + "Google Cloud" + token + "grant the role Workload Identity User on the service account to this workflow's pull requests" + shows,
		},
	} {
		t.Run(name, func(t *testing.T) {
			if test.workflow == "" {
				test.workflow = workflow
			} else if test.workflow == workflow {
				t.Fatal("the workflow's plan job has other permissions than this test looks for")
			}
			writeFile(t, filepath.Join(root, initOut[githubHost]), test.workflow)
			host := ghHost("", "")
			host.outputs[lastRunCall] = "4711\n"
			host.outputs[failedLogCall] = test.log
			host.outputs[subjectCall] = test.subject
			_, stdout, stderr := runDoctor(t, root, host)
			if !strings.Contains(stdout, test.want+"\n") {
				t.Errorf("doctor printed\n%s%s\nnot\n%s", stdout, stderr, test.want)
			}
		})
	}
}

// TestDoctorSaysNothingOfATrustNoRunShowed holds the ways in which no run
// shows a refused sign-in.
func TestDoctorSaysNothingOfATrustNoRunShowed(t *testing.T) {
	root, workflow := signedInPlan(t)
	for name, change := range map[string]func(host *fakeHost) string{
		"the last run passed": func(host *fakeHost) string { host.outputs[lastRunCall] = ""; return workflow },
		"gh lists no run":     func(host *fakeHost) string { delete(host.outputs, lastRunCall); return workflow },
		"another fault": func(host *fakeHost) string {
			host.outputs[failedLogCall] = "Error: No value for required variable"
			return workflow
		},
		"no log":      func(host *fakeHost) string { delete(host.outputs, failedLogCall); return workflow },
		"no ID token": func(*fakeHost) string { return strings.ReplaceAll(workflow, "id-token: write", "id-token: none") },
	} {
		t.Run(name, func(t *testing.T) {
			host := ghHost("", "")
			host.outputs[lastRunCall] = "4711\n"
			host.outputs[failedLogCall] = "Not authorized to perform sts:AssumeRoleWithWebIdentity"
			writeFile(t, filepath.Join(root, initOut[githubHost]), change(host))
			_, stdout, _ := runDoctor(t, root, host)
			if strings.Contains(stdout, "could not sign in") {
				t.Errorf("doctor printed\n%s", stdout)
			}
			if name == "no ID token" && slices.Contains(host.ran, lastRunCall) {
				t.Error("doctor read the runs of a workflow that asks for no ID token")
			}
		})
	}
}
