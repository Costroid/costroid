package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/Costroid/costroid/internal/cicontext"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/vcs"
)

// contractV14 is 0.13 whose merge fact takes the ID token of a GitLab.com job.
var contractV14 = contract{Version: "0.14", TagSet: "tags/v0.8", FocusRow: "focus-row/v0.13"}

// gitLabMergedContracts are the versions merged sends by from GitLab CI,
// newest first. A run token goes by the first three alone.
var gitLabMergedContracts = append([]contract{contractV22, contractV15, contractV14}, mergedContracts[2:]...)

// takesGitLabToken reports a version that takes GitLab's ID token with a merge
// fact.
func (c contract) takesGitLabToken() bool { return c.holdsToRunToken() || c == contractV14 }

// mergeTokenVariable holds the ID token of a GitLab job that runs merged.
const mergeTokenVariable = "COSTROID_PLATFORM_RUN_TOKEN"

// mergedOnGitLab is merged on GitLab CI. It asks about the pushed commit
// alone, because GitLab names no other commit of a push to a job, and each
// merge there is a push of its own.
func mergedOnGitLab(ctx context.Context, flags mergedFlags, client *http.Client, getenv func(string) string, send mergedSend) int {
	push, skip, err := readGitLabPush(getenv, flags)
	switch {
	case err != nil:
		return cli.Fail(send.stderr, err)
	case skip != "":
		cli.Say(send.stderr, "costroid: %s, so nothing was sent\n", skip)
		return 0
	}
	now := mergedNow()
	since, err := sweepStart(flags.since, now)
	if err != nil {
		return cli.Fail(send.stderr, cli.Mistaken("merged", err))
	}
	host, err := gitLabMergedHost(client, getenv)
	if err != nil {
		return cli.Fail(send.stderr, err)
	}
	send.gitLab, send.refProtected = true, getenv("CI_COMMIT_REF_PROTECTED")
	versions := gitLabMergedContracts
	if ownGitLab(send.installation) != "" {
		versions = []contract{contractV22, contractV15}
	}
	return send.run(ctx, host, push, since, now, flags.dryRun, func() int {
		_, code := send.negotiate(ctx, versions)
		if code != 0 || send.held {
			return code
		}
		if send.runToken, err = gitLabRunToken(getenv, send.version); err != nil {
			return cli.Fail(send.stderr, err)
		}
		return 0
	})
}

// readGitLabPush reads the push, or the schedule or start by hand, from GitLab
// CI. Any other pipeline, and a tag's, returns the reason it sends nothing.
// The ids of a GitLab other than gitlab.com hold its host's digits, and its
// facts go under the installation of that host alone.
func readGitLabPush(getenv func(string) string, flags mergedFlags) (pushRun, string, error) {
	host, repositoryID := gitLabHost(getenv), "gitlab-"
	if host != gitLabDotCom {
		repositoryID += hostDigits(host) + "-"
	}
	if own := gitlabInstanceKind + host; !flags.dryRun {
		switch {
		case host != gitLabDotCom && flags.installation != own:
			return pushRun{}, "", fmt.Errorf("CI_SERVER_HOST is %q, so this job sends under --installation-id %s, not %s", host, own, flags.installation)
		case host == gitLabDotCom && ownGitLab(flags.installation) != "":
			return pushRun{}, "", fmt.Errorf("--installation-id is %s, and this job runs on gitlab.com: pass gitlab-namespace: and the number in CI_PROJECT_NAMESPACE_ID", flags.installation)
		}
	}
	source := getenv("CI_PIPELINE_SOURCE")
	if !slices.Contains([]string{"push", "schedule", "web"}, source) {
		return pushRun{}, fmt.Sprintf("on GitLab CI merged sends the merge facts of a push and the closures of a push, a schedule or a start by hand, and CI_PIPELINE_SOURCE is %q", source), nil
	}
	if getenv("CI_COMMIT_BRANCH") == "" {
		return pushRun{}, "on GitLab CI merged runs in the pipeline of a branch, and this pipeline is for a tag", nil
	}
	run, _ := cicontext.Read(getenv)
	project, tip := getenv("CI_PROJECT_ID"), getenv("CI_COMMIT_SHA")
	pipeline, job := getenv("CI_PIPELINE_ID"), getenv("CI_JOB_ID")
	switch {
	case !vcs.IsCommit(tip):
		return pushRun{}, "", fmt.Errorf("CI_COMMIT_SHA is %q, not a full commit, so no pushed commit can be read", tip)
	case run.Repository == "":
		return pushRun{}, "", errors.New("CI_SERVER_HOST and CI_PROJECT_PATH name no repository that costroid/repo can hold")
	case !runNumberPattern.MatchString(project):
		return pushRun{}, "", fmt.Errorf("CI_PROJECT_ID is %q, not a number, so no merge id can be derived", project)
	case !runNumberPattern.MatchString(pipeline) || !runNumberPattern.MatchString(job):
		return pushRun{}, "", fmt.Errorf("CI_PIPELINE_ID is %q and CI_JOB_ID %q, not numbers, so no sweep id can be derived", pipeline, job)
	}
	return pushRun{
		repo: run.Repository, repositoryID: repositoryID + project, tip: tip, commits: []string{tip}, push: source == "push",
		runID: pipeline, attempt: job,
	}, "", nil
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
	if !version.takesGitLabToken() || token == "" {
		return "", nil
	}
	if !compactJWSPattern.MatchString(token) {
		return "", errors.New("COSTROID_PLATFORM_RUN_TOKEN does not hold an ID token: set it only through the job's id_tokens")
	}
	return token, nil
}
