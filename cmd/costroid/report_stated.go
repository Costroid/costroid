package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/cicontext"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/vcs"
)

// What a job on a build system Costroid does not know states of its pull
// request, and the token of an Azure Repos repository there.
const (
	pullRequestVariable = "COSTROID_PULL_REQUEST"
	commitVariable      = "COSTROID_HEAD_COMMIT"
	azurePersonalToken  = "COSTROID_AZURE_TOKEN"
	gitHubTokenVariable = "GITHUB_TOKEN"
)

// statedPull is a pull request as the job states it, by the address of its
// page and the commit that was planned. The host is asked for the rest.
type statedPull struct {
	pull   vcs.Pull
	commit string
	// planStatus names the status with which the build system says that every
	// plan of the pull request ended well, empty when the job names none.
	planStatus string
}

// parseStatement reads --pull-request and --commit, or their variables, nil
// when the job states neither. An empty flag states nothing, as the variable
// of a build that is for no pull request does.
func parseStatement(set *flag.FlagSet, address, commit string) (*statedPull, error) {
	given := map[string]bool{}
	set.Visit(func(f *flag.Flag) { given[f.Name] = true })
	switch {
	case address == "" && given["pull-request"]:
		return nil, errors.New("--pull-request is empty, so this build states no pull request: run report in a pull request's build alone")
	case address == "" && given["commit"]:
		return nil, errors.New("--commit states the head of a pull request, so it needs --pull-request")
	case address == "":
		return nil, nil
	case commit == "":
		return nil, fmt.Errorf("--pull-request needs --commit, the pull request's head commit that was planned, or %s", commitVariable)
	case !vcs.IsCommit(commit):
		return nil, errors.New("--commit takes a full commit id, 40 or 64 hex digits in lower case")
	}
	pull, err := vcs.ParsePull(address)
	if err != nil {
		return nil, fmt.Errorf("--pull-request takes the address of a pull request's page, and %w", err)
	}
	return &statedPull{pull: pull, commit: commit}, nil
}

// statedAgentResult is the agent's result of a report whose pull request is
// stated. What identifies an agent's run comes from a build system Costroid
// knows, so such a report is of a workflow with no agent.
func statedAgentResult(result string) (string, error) {
	if result != "" && result != noAgentRuns {
		return "", fmt.Errorf("--pull-request is for a job that prices a plan and runs no agent, so --agent-result is %s or left out there, not %q", noAgentRuns, result)
	}
	return noAgentRuns, nil
}

var errStatedAgent = errors.New("the rows hold an agent's run, and a report takes the pull request of a run from GitHub Actions, GitLab CI or Azure Pipelines alone")

// statedTarget asks the host for the pull request the job states, with the
// token of that host's product, and refuses what the statement got wrong. It
// writes nothing. The branch the policy is read from is the host's answer and
// never the job's.
func statedTarget(ctx context.Context, stated statedPull, flags reportFlags) (reportTarget, error) {
	target := reportTarget{installation: flags.installation, platform: os.Getenv(platformVariable), platformToken: os.Getenv(platformTokenVariable)}
	target.pull.head, target.pull.pullRequest = stated.commit, stated.pull.Number
	host, err := stated.host()
	if err != nil {
		return target, err
	}
	server := strings.TrimPrefix(strings.TrimPrefix(stated.pull.Server, "https://"), "http://")
	switch stated.pull.Product {
	case vcs.GitHub:
		target.repository = strings.ToLower(server + "/" + stated.pull.Repository)
	case vcs.GitLab:
		target.accountHost, target.installation = comment.AccountGitLab, ""
		target.repository = strings.ToLower(server + "/" + stated.pull.Repository)
	case vcs.AzureRepos:
		// No account is bound to an organization, as in a pipeline there.
		target.accountHost, target.installation, target.platform, target.platformToken = comment.AccountAzure, "", "", ""
	}
	ctx, cancel := context.WithTimeout(ctx, settingsTimeout)
	defer cancel()
	pull, err := host.ReadPull(ctx, stated.pull.Number)
	if err != nil {
		if stated.pull.Product == vcs.GitHub {
			err = certificateError(err, server)
		}
		return target, err
	}
	noun := comment.RequestNoun(target.accountHost)
	switch {
	case !pull.Open:
		return target, fmt.Errorf("%s %d is closed", noun, stated.pull.Number)
	case pull.Fork:
		return target, fmt.Errorf("%s %d comes from a fork", noun, stated.pull.Number)
	case pull.HeadSHA != stated.commit:
		return target, fmt.Errorf("the head of %s %d is %s, and --commit states %s: a newer push has a build of its own", noun, stated.pull.Number, pull.HeadSHA, stated.commit)
	}
	if stated.planStatus != "" {
		if target.planMissing, err = stated.planMissing(ctx, host, flags.rows.directory != nil && flags.rows.directory.empty); err != nil {
			return target, err
		}
	}
	target.host = asked(host)
	target.pull.base, target.pull.baseBranch, target.pull.description = pull.BaseSHA, pull.BaseBranch, pull.Description
	return target, nil
}

// A host can answer for a moment with the status before the newest, which says
// that the plans still run.
const statusTries = 4

var statusWait = time.Second

// planMissing reports that the status the job names has failed, so a plan of
// the pull request is missing whatever the rows hold. A status that is not
// there or has not ended says nothing of the plans, so the report refuses it.
// Where no plan ran, none need have left a status.
func (s statedPull) planMissing(ctx context.Context, host scm.StatusReader, noneRan bool) (bool, error) {
	status, err := host.CommitStatus(ctx, s.pull.Number, s.commit, s.planStatus)
	for try := 1; try < statusTries && err == nil && status == scm.StatusOpen; try++ {
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(statusWait):
		}
		status, err = host.CommitStatus(ctx, s.pull.Number, s.commit, s.planStatus)
	}
	switch {
	case err != nil:
		return false, err
	case status == scm.StatusAbsent && noneRan:
		return false, nil
	case status == scm.StatusAbsent:
		return false, fmt.Errorf("commit %s has no status %s, which --plan-status names", s.commit, s.planStatus)
	case status == scm.StatusOpen:
		return false, fmt.Errorf("the status %s, which --plan-status names, has not ended at commit %s", s.planStatus, s.commit)
	}
	return status == scm.StatusFailed, nil
}

// withPlanMissing says beside the job's own notes that a plan is missing, and the
// reason, which no estimate said, because none ran for it. Where a note names a project
// that is missing for one of the reasons a failed plan leaves, the status is
// explained, and the name stays.
func withPlanMissing(input comment.Input, reason string, explained ...string) comment.Input {
	note := focusfile.NotAvailableFor(focusfile.DefaultSource, reason)
	if input.EstimateNote != nil {
		if of := input.EstimateNote.Kubernetes; of != nil && slices.ContainsFunc(of.Deployments, func(d focusfile.Deployment) bool { return d.Unread }) {
			// The job that reads the manifests failed, and its note says at which.
			return input
		}
		if slices.ContainsFunc(input.EstimateNote.Projects, func(p focusfile.MissingProject) bool { return slices.Contains(explained, p.Reason) }) {
			return input
		}
		note = input.EstimateNote.With(note)
	}
	input.EstimateNote = &note
	return input
}

// statedHost is a host that can be asked for a pull request by its number.
type statedHost interface {
	scm.Reporter
	scm.PullReader
	scm.StatusReader
	scm.CommentFinder
	policy.Branches
}

// host is the adapter of the address's product. The token of another product
// is never read, and the adapter follows no redirect with the one it has.
func (s statedPull) host() (statedHost, error) {
	token := func(variable string) (scm.TokenSource, error) {
		value := os.Getenv(variable)
		if value == "" {
			return nil, errors.New(variable + " is not set")
		}
		return scm.StaticToken(value), nil
	}
	client := &http.Client{}
	switch s.pull.Product {
	case vcs.GitHub:
		tokens, err := token(gitHubTokenVariable)
		if err != nil {
			return nil, err
		}
		return scm.NewGitHub(scm.GitHubOptions{API: gitHubAPI(s.pull.Server), Repository: s.pull.Repository, Tokens: tokens, Client: client, AnyAccount: true})
	case vcs.GitLab:
		tokens, err := token(gitLabTokenVariable)
		if err != nil {
			return nil, err
		}
		return scm.NewGitLab(scm.GitLabOptions{API: s.pull.Server + "/api/v4", Project: s.pull.Repository, Tokens: tokens, Client: client})
	}
	tokens, err := token(azurePersonalToken)
	if err != nil {
		return nil, err
	}
	repository := s.pull.Azure
	return scm.NewAzure(scm.AzureOptions{Collection: repository.Collection, Project: repository.Project, Repository: repository.Name, Tokens: tokens, Personal: true, Client: client})
}

// gitHubAPI is the API of the GitHub that serves a page: github.com's, that of
// an enterprise on ghe.com, or an Enterprise Server's own.
func gitHubAPI(server string) string {
	name := strings.TrimPrefix(server, "https://")
	switch {
	case name == "github.com":
		return scm.DefaultAPI
	case strings.HasSuffix(name, ".ghe.com"):
		return "https://api." + name
	}
	return server + "/api/v3"
}

// asked leaves of a host what a report with no agent reads and writes. What
// earlier runs of an agent cost, a receipt, a review that approves a run and
// the age of a workflow are of a build system Costroid knows.
func asked(host statedHost) scm.Reporter {
	plain := struct {
		scm.Reporter
		scm.CommentFinder
		policy.Branches
	}{host, host, host}
	if threads, ok := host.(scm.ThreadReporter); ok {
		return struct {
			scm.Reporter
			scm.CommentFinder
			policy.Branches
			scm.ThreadReporter
		}{host, host, host, threads}
	}
	return plain
}

// statedRunURL is the page of the build: the known system's, or the one
// Jenkins names.
func statedRunURL(system cicontext.System) string {
	if system == cicontext.NoSystem {
		return strings.TrimRight(os.Getenv("BUILD_URL"), "/")
	}
	return runURL(system)
}

// orVariable is a flag's value, or its variable's when the flag is empty.
func orVariable(value, variable string) string { return cmp.Or(value, os.Getenv(variable)) }
