package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/Costroid/costroid/internal/cicontext"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/vcs"
)

// contractV14 is 0.13 whose merge fact takes the ID token of a GitLab.com job.
var contractV14 = contract{Version: "0.14", TagSet: "tags/v0.8", FocusRow: "focus-row/v0.13"}

// gitLabMergedContracts are the versions merged sends by from GitLab CI,
// newest first. A run token goes by the first alone.
var gitLabMergedContracts = append([]contract{contractV14}, mergedContracts...)

// mergeTokenVariable holds the ID token of a GitLab job that runs merged.
const mergeTokenVariable = "COSTROID_PLATFORM_RUN_TOKEN"

// mergedOnGitLab is merged on GitLab CI. It asks about the pushed commit
// alone, because GitLab names no other commit of a push to a job, and each
// merge there is a push of its own.
func mergedOnGitLab(ctx context.Context, flags mergedFlags, client *http.Client, getenv func(string) string, send mergedSend) int {
	if flags.since != "" {
		return cli.Fail(send.stderr, cli.Mistaken("merged", errors.New("--since reads the closures of pull requests on GitHub, and on GitLab CI merged sends the merge facts of a push alone")))
	}
	push, skip, err := readGitLabPush(getenv, flags.dryRun)
	switch {
	case err != nil:
		return cli.Fail(send.stderr, err)
	case skip != "":
		cli.Say(send.stderr, "costroid: %s, so nothing was sent\n", skip)
		return 0
	}
	host, err := gitLabMergedHost(client, getenv)
	if err != nil {
		return cli.Fail(send.stderr, err)
	}
	facts, err := closedBy(push, func(commit string) ([]scm.MergedPull, error) {
		pulls, err := host.MergedPullsAt(ctx, commit)
		if err != nil {
			return nil, fmt.Errorf("ask GitLab which merge requests commit %s closed: %w", commit, err)
		}
		return pulls, nil
	})
	if err != nil {
		return cli.Fail(send.stderr, err)
	}
	if len(facts) == 0 {
		cli.Say(send.stderr, "costroid: the push to %s closed no merge request, so no merge fact was sent\n", push.tip)
		return 0
	}
	if flags.dryRun {
		return printFacts(facts, send.stdout, send.stderr)
	}
	send.gitLab, send.tip, send.refProtected = true, push.tip, getenv("CI_COMMIT_REF_PROTECTED")
	if _, code := send.negotiate(ctx, gitLabMergedContracts); code != 0 {
		return code
	}
	if send.runToken, err = gitLabRunToken(getenv, send.version); err != nil {
		return cli.Fail(send.stderr, err)
	}
	return send.all(ctx, facts)
}

// readGitLabPush reads the push from GitLab CI. A pipeline that is not of a
// push to a branch returns the reason it sends nothing. A self-managed
// instance is refused, except on a dry run, which asks GitLab alone.
func readGitLabPush(getenv func(string) string, dryRun bool) (pushRun, string, error) {
	if host := getenv("CI_SERVER_HOST"); host != gitLabDotCom && !dryRun {
		return pushRun{}, "", fmt.Errorf("CI_SERVER_HOST is %q, and Costroid Platform binds a GitLab namespace only on gitlab.com, so it takes no merge fact from here", host)
	}
	if source := getenv("CI_PIPELINE_SOURCE"); source != "push" {
		return pushRun{}, fmt.Sprintf("on GitLab CI merged sends the merge facts of a push, and CI_PIPELINE_SOURCE is %q", source), nil
	}
	if getenv("CI_COMMIT_BRANCH") == "" {
		return pushRun{}, "on GitLab CI merged sends the merge facts of a push to a branch, and this pipeline is for a tag", nil
	}
	run, _ := cicontext.Read(getenv)
	project, tip := getenv("CI_PROJECT_ID"), getenv("CI_COMMIT_SHA")
	switch {
	case !vcs.IsCommit(tip):
		return pushRun{}, "", fmt.Errorf("CI_COMMIT_SHA is %q, not a full commit, so no pushed commit can be read", tip)
	case run.Repository == "":
		return pushRun{}, "", errors.New("CI_SERVER_HOST and CI_PROJECT_PATH name no repository that costroid/repo can hold")
	case !runNumberPattern.MatchString(project):
		return pushRun{}, "", fmt.Errorf("CI_PROJECT_ID is %q, not a number, so no merge id can be derived", project)
	}
	return pushRun{repo: run.Repository, repositoryID: "gitlab-" + project, tip: tip, commits: []string{tip}, push: true}, "", nil
}

// gitLabMergedHost is the job's GitLab under the job's own token.
func gitLabMergedHost(client *http.Client, getenv func(string) string) (*scm.GitLab, error) {
	token := getenv("CI_JOB_TOKEN")
	if token == "" {
		return nil, errors.New("CI_JOB_TOKEN is not set: run merged in a GitLab CI job, which GitLab gives one")
	}
	return scm.NewGitLab(scm.GitLabOptions{
		API: getenv("CI_API_V4_URL"), Project: getenv("CI_PROJECT_ID"),
		Tokens: scm.StaticToken(token), JobToken: true, Client: client,
	})
}

// gitLabRunToken is the job's ID token, by a version that takes one. A job
// without it sends its facts without a run token, as one on GitHub does.
func gitLabRunToken(getenv func(string) string, version contract) (string, error) {
	token := getenv(mergeTokenVariable)
	if version != contractV14 || token == "" {
		return "", nil
	}
	if !compactJWSPattern.MatchString(token) {
		return "", errors.New("COSTROID_PLATFORM_RUN_TOKEN does not hold an ID token: set it only through the job's id_tokens")
	}
	return token, nil
}
