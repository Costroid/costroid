package main

import (
	"context"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/recipelint"
	"go.yaml.in/yaml/v3"
)

// tokenRefusal is how a cloud's sign-in says in a job's log that it did not
// take the job's ID token.
type tokenRefusal struct {
	says  []string
	cloud string
	// fix has the cloud accept what %s stands for.
	fix string
	// bySubject is set where the trust names the token's subject.
	bySubject bool
}

var tokenRefusals = []tokenRefusal{
	{says: []string{"Not authorized to perform sts:AssumeRoleWithWebIdentity"}, cloud: "AWS",
		fix: "check the role's ARN and have the role's trust policy accept %s", bySubject: true},
	// AADSTS700211, 700212 and 700213 name the part that did not match, and
	// AADSTS70025 an identity that trusts nobody.
	{says: []string{"AADSTS70021", "AADSTS70025"}, cloud: "Azure",
		fix: "have the identity's federated credential accept %s", bySubject: true},
	{says: []string{"rejected by the attribute condition"}, cloud: "Google Cloud",
		fix: "have the workload identity provider's condition accept %s"},
	{says: []string{"iam.serviceAccounts.getAccessToken"}, cloud: "Google Cloud",
		fix: "grant the role Workload Identity User on the service account to %s"},
}

// tokenSubject is the start of the subject of a repository's ID tokens.
var tokenSubject = regexp.MustCompile(`^repo:[A-Za-z0-9._@/-]+$`)

// trustLines warn of a workflow whose last run on a pull request ended because
// a cloud refused the job's ID token. They read the log of the failed jobs
// through gh and print nothing of it. Where gh cannot read the runs they say
// nothing, as no run has shown a fault.
func trustLines(ctx context.Context, root string, host doctorHost, flows []workflow) []finding {
	var lines []finding
	for _, flow := range flows {
		job := jobSignedInToPlan(flow)
		if job == nil {
			continue
		}
		run, err := host.output(ctx, root, "gh", "run", "list", "--workflow", path.Base(flow.path), "--event", "pull_request", "--status", "completed", "--limit", "20",
			"--json", "conclusion,databaseId", "--jq", `[.[] | select(.conclusion == "failure" or .conclusion == "success")][0] | select(.conclusion == "failure") | .databaseId`)
		id := strings.TrimSpace(string(run))
		if err != nil || id == "" {
			continue
		}
		log, err := host.output(ctx, root, "gh", "run", "view", id, "--log-failed")
		if err != nil {
			continue
		}
		at := slices.IndexFunc(tokenRefusals, func(of tokenRefusal) bool { return containsAny(string(log), of.says) })
		if at < 0 {
			continue
		}
		refused, sender := tokenRefusals[at], "this workflow's pull requests"
		if refused.bySubject {
			if subject := pullRequestSubject(ctx, root, host, jobEnvironment(job)); subject != "" {
				sender = "the subject " + subject
			}
		}
		fix := fmt.Sprintf(refused.fix, sender) + ", as " + cli.Documentation + "/infrastructure#sign-in-with-no-stored-key shows"
		if flow.path == initOut[githubHost] && !flow.agent {
			fix += ", or go back to a stored key with costroid init github --agent none --auth " + apiKeyAuth + " --force"
		}
		lines = append(lines, warn("the last run of "+flow.path+" could not sign in to "+refused.cloud+", which refused the job's ID token", fix))
	}
	return lines
}

// jobSignedInToPlan is the job of the workflow that has Costroid price a plan
// and may ask GitHub for an ID token, or nil.
func jobSignedInToPlan(flow workflow) *yaml.Node {
	all := recipelint.Field(flow.root, "jobs")
	var jobs map[string]yaml.Node
	if len(flow.costroid) == 0 || all == nil || all.Decode(&jobs) != nil {
		return nil
	}
	for _, name := range slices.Sorted(maps.Keys(jobs)) {
		job := recipelint.Field(all, name)
		permissions := recipelint.Field(job, "permissions")
		if permissions == nil {
			permissions = recipelint.Field(flow.root, "permissions")
		}
		token, steps := recipelint.Field(permissions, "id-token"), recipelint.Field(job, "steps")
		if token == nil || token.Value != "write" || steps == nil {
			continue
		}
		if slices.ContainsFunc(steps.Content, func(step *yaml.Node) bool {
			plan := recipelint.Field(recipelint.Field(step, "with"), "infrastructure-plan")
			return plan != nil && plan.Value != ""
		}) {
			return job
		}
	}
	return nil
}

// pullRequestSubject is the subject of the ID token that a pull request's job
// in the environment gets, empty where GitHub does not say it, where the
// repository words its own, and where the environment is an expression.
func pullRequestSubject(ctx context.Context, root string, host doctorHost, environment string) string {
	if strings.Contains(environment, "${{") {
		return ""
	}
	out, err := host.output(ctx, root, "gh", "api", "repos/{owner}/{repo}/actions/oidc/customization/sub", "--jq", "select(.use_default != false) | .sub_claim_prefix")
	prefix := strings.TrimSpace(string(out))
	if err != nil || !tokenSubject.MatchString(prefix) {
		return ""
	}
	if environment != "" {
		return prefix + ":environment:" + environment
	}
	return prefix + ":pull_request"
}
