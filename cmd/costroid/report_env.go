package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/Costroid/costroid/internal/cicontext"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/vcs"
)

// pullContext is what the CI environment says about the commit.
type pullContext struct {
	head string
	// base is the event's base commit, the merge-base on both hosts.
	base string
	// baseBranch names the base branch, and baseHead is the commit at its
	// head when the report resolved it.
	baseBranch  string
	baseHead    string
	pullRequest int
	// fork says the pull request's head is in another repository, or in one
	// the event no longer names.
	fork bool
	// title and description are the pull request's when the run started.
	title       string
	description string
	// branch says that head is the head of a branch with no pull request yet,
	// which the agent made for an issue. Its limits are the default branch's.
	branch bool
}

// readPullContext prefers the event file. On a pull request GITHUB_SHA names
// the test merge commit, and the check belongs on the head.
func readPullContext() (pullContext, error) {
	pull := pullContext{head: os.Getenv("GITHUB_SHA")}
	event, err := cicontext.ReadEvent(os.Getenv("GITHUB_EVENT_PATH"))
	if errors.Is(err, cicontext.ErrNoEventFile) {
		return pull, nil
	}
	if err != nil {
		return pull, err
	}
	if event.PullRequest != nil {
		pull.pullRequest = event.PullRequest.Number
		pull.head = cmp.Or(event.PullRequest.Head.SHA, pull.head)
		pull.base = event.PullRequest.Base.SHA
		pull.baseBranch, pull.title, pull.description, pull.fork = readPullEvent(os.Getenv("GITHUB_EVENT_PATH"))
	}
	return pull, nil
}

// readPullEvent reads what cicontext.Event does not carry of a pull request:
// the base branch's name, the title, the description, and whether the head is a fork's. A
// file that cannot be read names no branch and no fork.
func readPullEvent(path string) (baseBranch, title, description string, fork bool) {
	type side struct {
		Ref  string `json:"ref"`
		Repo *struct {
			ID int64 `json:"id"`
		} `json:"repo"`
	}
	var event struct {
		PullRequest *struct {
			Title string  `json:"title"`
			Body  *string `json:"body"`
			Head  side    `json:"head"`
			Base  side    `json:"base"`
		} `json:"pull_request"`
	}
	if readJSON(path, &event) != nil || event.PullRequest == nil {
		return "", "", "", false
	}
	pull := event.PullRequest
	if pull.Body != nil {
		description = *pull.Body
	}
	fork = pull.Base.Repo != nil && (pull.Head.Repo == nil || pull.Head.Repo.ID != pull.Base.Repo.ID)
	return pull.Base.Ref, pull.Title, description, fork
}

// onOwnBranch reports a job of a pull request or a merge request whose head is
// a branch of the repository itself, by what the job's environment says.
func onOwnBranch() bool {
	switch cicontext.Detect(os.Getenv) {
	case cicontext.GitHubActions:
		pull, err := readPullContext()
		return err == nil && pull.pullRequest > 0 && !pull.fork
	case cicontext.GitLabCI:
		project := os.Getenv("CI_MERGE_REQUEST_PROJECT_ID")
		return project != "" && os.Getenv("CI_MERGE_REQUEST_SOURCE_PROJECT_ID") == project
	case cicontext.AzurePipelines:
		return os.Getenv("SYSTEM_PULLREQUEST_PULLREQUESTID") != "" && !strings.EqualFold(os.Getenv("SYSTEM_PULLREQUEST_ISFORK"), "true")
	}
	return false
}

// settingsRef is the commit costroid.yml is read from. On a pull request that
// is the base branch's head, or the event's base when the head was not
// resolved, so a pull request cannot change its own setting. Nor can a branch an agent
// made for an issue, whose settings are the default branch's.
func (p pullContext) settingsRef() string {
	if p.pullRequest > 0 || p.branch {
		return cmp.Or(p.baseHead, p.base)
	}
	return p.head
}

// resolveBaseHead reads the commit at the head of the base branch. A head that
// cannot be read leaves the event's base, and a warning says so.
func resolveBaseHead(ctx context.Context, host scm.Reporter, pull pullContext, stderr io.Writer) pullContext {
	if pull.pullRequest == 0 {
		return pull
	}
	head, err := resolveBranchHead(ctx, host, pull.baseBranch)
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: %s is read at the event's base commit %s, not the base branch's head: %v\n", configFile, pull.base, err)
		return pull
	}
	pull.baseHead = head
	return pull
}

func resolveBranchHead(ctx context.Context, host scm.Reporter, branch string) (string, error) {
	branches, ok := host.(policy.Branches)
	if !ok {
		return "", errors.New("this host resolves no branch")
	}
	ctx, cancel := context.WithTimeout(ctx, baseHeadTimeout)
	defer cancel()
	return policy.BaseHead(ctx, branches, branch)
}

// runURL is the page of the CI run this report belongs to, empty when the
// environment does not name one. The comment checks its form again.
func runURL(system cicontext.System) string {
	switch system {
	case cicontext.GitLabCI:
		return os.Getenv("CI_PIPELINE_URL")
	case cicontext.AzurePipelines:
		// The project's id, because its name can hold a space.
		return strings.TrimRight(os.Getenv("SYSTEM_COLLECTIONURI"), "/") + "/" + os.Getenv("SYSTEM_TEAMPROJECTID") + "/_build/results?buildId=" + os.Getenv("BUILD_BUILDID")
	}
	server, repository, run := os.Getenv("GITHUB_SERVER_URL"), os.Getenv("GITHUB_REPOSITORY"), os.Getenv("GITHUB_RUN_ID")
	if server == "" || repository == "" || run == "" {
		return ""
	}
	return strings.TrimRight(server, "/") + "/" + repository + "/actions/runs/" + run
}

// platformVariable names Costroid Platform's origin, as the action's
// platform-url input sets it. The comment checks its form.
const platformVariable = "COSTROID_PLATFORM_URL"

// gitLabDotCom is the one GitLab host whose namespace ids the platform binds.
const gitLabDotCom = "gitlab.com"

// reportTarget is where a report goes and what it says about itself there.
// The platform and the repository let the comment link the pull request on
// Costroid Platform.
type reportTarget struct {
	host         scm.Reporter
	pull         pullContext
	installation string
	accountHost  string
	platform     string
	// platformToken is the integration token of the step, empty when it has
	// none.
	platformToken string
	repository    string
	// planMissing says that a plan of the pull request ended in an error, by
	// the status the job names, whatever the rows hold.
	planMissing bool
	// plansEnded says that the same status was read and has not failed.
	plansEnded bool
	// earlier is what earlier reports said of the commit and this one keeps,
	// empty but on a run that a person's words started.
	earlier comment.Earlier
	// started says that a person's words started the run.
	started bool
}

// targetFromEnvironment selects the adapter. A job on a known CI system gets an
// error when it lacks what a post needs, and that error ends as a line on
// stderr.
func targetFromEnvironment(ctx context.Context, system cicontext.System, flags reportFlags, stderr io.Writer) (reportTarget, error) {
	switch system {
	case cicontext.GitLabCI:
		return gitLabTarget()
	case cicontext.AzurePipelines:
		return azureTarget(ctx)
	}
	pull, err := readPullContext()
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: %v\n", err)
	}
	host, err := hostFromEnvironment(ctx, pull)
	return reportTarget{
		host:          host,
		pull:          pull,
		installation:  flags.installation,
		platform:      os.Getenv(platformVariable),
		platformToken: os.Getenv(platformTokenVariable),
		repository:    checkedRepository(),
	}, err
}

// checkedRepository is the repository as the costroid/repo tag names it, empty
// when the environment names none the tag allows. The repository does not
// depend on the event file, whose error readPullContext reports.
func checkedRepository() string {
	run, _ := cicontext.Read(os.Getenv)
	return run.Repository
}

// ciRunFromEnvironment is GitHub Actions' run id and attempt, nil outside it
// or when either is not a whole number from 1.
func ciRunFromEnvironment(getenv func(string) string) *comment.BlockCIRun {
	if cicontext.Detect(getenv) != cicontext.GitHubActions {
		return nil
	}
	id, idErr := strconv.ParseInt(getenv("GITHUB_RUN_ID"), 10, 64)
	attempt, attemptErr := strconv.Atoi(getenv("GITHUB_RUN_ATTEMPT"))
	if idErr != nil || attemptErr != nil || id < 1 || attempt < 1 {
		return nil
	}
	return &comment.BlockCIRun{ID: id, Attempt: attempt}
}

// hostFromEnvironment runs in the customer's CI, outside the service's egress
// allowlist, so its client is a plain one. A server's certificate is tried
// before anything is asked of it.
func hostFromEnvironment(ctx context.Context, pull pullContext) (scm.Reporter, error) {
	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		return nil, errors.New("GITHUB_TOKEN is not set")
	}
	if !vcs.IsCommit(pull.head) {
		return nil, errors.New("no head commit: GITHUB_SHA and the event file name none")
	}
	api, client := os.Getenv("GITHUB_API_URL"), &http.Client{}
	host, err := scm.NewGitHub(scm.GitHubOptions{
		API:        api,
		Repository: os.Getenv("GITHUB_REPOSITORY"),
		Tokens:     scm.StaticToken(token),
		Client:     client,
	})
	if err != nil {
		return nil, err
	}
	if err := trustsServer(ctx, client, api); err != nil {
		return nil, err
	}
	return host, nil
}

// gitLabTarget reads a merge request pipeline in the customer's CI, outside the
// service's egress allowlist, so its client is a plain one. The project is the merge
// request's, and a fork's pipeline is refused here as well as in the recipe's
// rules, so a fork's merge request never gets a post. The installation is the
// project's namespace on gitlab.com, the id the integration contract binds.
func gitLabTarget() (reportTarget, error) {
	run, err := cicontext.Read(os.Getenv)
	if err != nil {
		return reportTarget{}, err
	}
	token := os.Getenv(gitLabTokenVariable)
	project := os.Getenv("CI_MERGE_REQUEST_PROJECT_ID")
	switch {
	case token == "":
		return reportTarget{}, errors.New(gitLabTokenVariable + " is not set")
	case run.PullRequest == "":
		return reportTarget{}, errors.New("no merge request: CI_MERGE_REQUEST_IID names none")
	case run.Head == "":
		return reportTarget{}, errors.New("no head commit: CI_COMMIT_SHA names none")
	case os.Getenv("CI_MERGE_REQUEST_SOURCE_PROJECT_ID") != project || os.Getenv("CI_PROJECT_ID") != project:
		return reportTarget{}, errors.New("this pipeline is for a fork's merge request")
	}
	number, err := strconv.Atoi(run.PullRequest)
	if err != nil {
		return reportTarget{}, fmt.Errorf("merge request: %w", err)
	}
	host, err := scm.NewGitLab(scm.GitLabOptions{
		API:     os.Getenv("CI_API_V4_URL"),
		Project: project,
		Tokens:  scm.StaticToken(token),
		Client:  &http.Client{},
	})
	if err != nil {
		return reportTarget{}, err
	}
	return reportTarget{
		host:          host,
		pull:          pullContext{head: run.Head, base: run.Base, baseBranch: os.Getenv("CI_MERGE_REQUEST_TARGET_BRANCH_NAME"), pullRequest: number, description: os.Getenv("CI_MERGE_REQUEST_DESCRIPTION")},
		installation:  gitLabInstallation(),
		accountHost:   comment.AccountGitLab,
		platform:      os.Getenv(platformVariable),
		platformToken: os.Getenv(platformTokenVariable),
		repository:    run.Repository,
	}, nil
}

// azureTokenVariable holds the job's own token. Azure Pipelines gives it to a
// step that maps it, SYSTEM_ACCESSTOKEN: $(System.AccessToken), and to no other.
const azureTokenVariable = "SYSTEM_ACCESSTOKEN"

// azureTarget reads a pull request's build in the customer's pipeline, so its
// client is a plain one too. The variables name the pull request, and Azure
// Repos' answer says which branch it merges into and whether the change comes
// from a fork, which never gets a post. The address is the one the build
// states, so a server's token goes to that server alone. No account is bound
// to an organization, so the target names no installation and no platform.
func azureTarget(ctx context.Context) (reportTarget, error) {
	run, err := cicontext.Read(os.Getenv)
	if err != nil {
		return reportTarget{}, err
	}
	token := os.Getenv(azureTokenVariable)
	switch {
	case token == "":
		return reportTarget{}, errors.New(azureTokenVariable + " is not set")
	case run.Repository == "":
		return reportTarget{}, errors.New("BUILD_REPOSITORY_URI names no repository of Azure Repos")
	case run.PullRequest == "":
		return reportTarget{}, errors.New("no pull request: SYSTEM_PULLREQUEST_PULLREQUESTID names none")
	case run.Head == "":
		return reportTarget{}, errors.New("no head commit: SYSTEM_PULLREQUEST_SOURCECOMMITID names none")
	case strings.EqualFold(os.Getenv("SYSTEM_PULLREQUEST_ISFORK"), "true"):
		return reportTarget{}, errAzureFork
	}
	number, err := strconv.Atoi(run.PullRequest)
	if err != nil {
		return reportTarget{}, fmt.Errorf("pull request: %w", err)
	}
	host, err := scm.NewAzure(scm.AzureOptions{
		Collection: os.Getenv("SYSTEM_COLLECTIONURI"),
		Project:    os.Getenv("SYSTEM_TEAMPROJECTID"),
		Repository: os.Getenv("BUILD_REPOSITORY_ID"),
		Tokens:     scm.StaticToken(token),
		Client:     &http.Client{},
	})
	if err != nil {
		return reportTarget{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, settingsTimeout)
	defer cancel()
	stated, err := host.Pull(ctx, number)
	if err != nil {
		return reportTarget{}, err
	}
	if stated.Fork {
		return reportTarget{}, errAzureFork
	}
	return reportTarget{
		host:        host,
		pull:        pullContext{head: run.Head, base: stated.TargetSHA, baseBranch: stated.TargetBranch, pullRequest: number},
		accountHost: comment.AccountAzure,
		repository:  run.Repository,
	}, nil
}

var errAzureFork = errors.New("this build is for a fork's pull request")

// gitLabInstallation is the installation a GitLab job names. The integration
// contract binds a namespace only on gitlab.com, so a self-managed instance's
// job names none.
func gitLabInstallation() string {
	if os.Getenv("CI_SERVER_HOST") != gitLabDotCom {
		return ""
	}
	return os.Getenv("CI_PROJECT_NAMESPACE_ID")
}

// parseBudget reads --budget-usd as set holds it. A value that is empty or
// blank, as "$NAME" gives it where the job does not set NAME, is no budget and
// never a budget of 0, and empty says the flag was given so.
func parseBudget(set *flag.FlagSet, value string) (*decimal.Decimal, bool, error) {
	if strings.TrimSpace(value) == "" {
		given := false
		set.Visit(func(f *flag.Flag) { given = given || f.Name == "budget-usd" })
		return nil, given, nil
	}
	amount, err := decimal.Parse(value)
	if err != nil {
		return nil, false, fmt.Errorf("--budget-usd: %w", err)
	}
	return &amount, false, nil
}

// runCap is the cap the report states: the one the run's result object
// records, as costroid run and ingest-run --cap-usd write it, so the report's
// step needs no budget. --budget-usd is read only when no object was read, as
// for a run of an older release or an artifact the install refused. A
// --budget-usd beside an object that states another cap, or none, is ignored
// with one warning.
func runCap(flags reportFlags, stated statedReason, stderr io.Writer) *decimal.Decimal {
	if !stated.read {
		if flags.budgetEmpty {
			fmt.Fprintln(stderr, `costroid: warning: --budget-usd is empty, so the report states no cap. A variable that gives it, such as "$COSTROID_BUDGET_USD", reads empty where the job does not set it`)
		}
		return flags.budget
	}
	recorded := recordedCap(stated.Cap, stderr)
	switch {
	case flags.budget == nil:
	case recorded == nil:
		fmt.Fprintf(stderr, "costroid: warning: --budget-usd %s is ignored, because the run's result object states no cap, so the report states none: it states the cap the run or the read step was given\n", flags.budget)
	case recorded.Cmp(*flags.budget) != 0:
		fmt.Fprintf(stderr, "costroid: warning: --budget-usd %s is ignored, because the run's result object states a cap of %s, and the report states that one. The report reads the cap from that object, so its step needs no budget-usd\n", flags.budget, comment.Money(runCurrency, recorded.String()))
	}
	return recorded
}

// recordedCap reads the cap a run's object states, nil when it states none or
// one that is not an amount in USD above 0. The agent's job wrote the object,
// so a cap in any other form is ignored with a warning.
func recordedCap(stated *recordCap, stderr io.Writer) *decimal.Decimal {
	if stated == nil {
		return nil
	}
	amount, err := decimal.Parse(stated.Amount)
	if stated.Currency != "USD" || err != nil || amount.Sign() <= 0 {
		fmt.Fprintln(stderr, "costroid: warning: the run's result object states a cap that is not an amount in USD above 0, so the report states no cap")
		return nil
	}
	return &amount
}
