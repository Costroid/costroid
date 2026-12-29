package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/cicontext"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/opportunity"
	"github.com/Costroid/costroid/internal/revert"
	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/vcs"
)

const (
	mergeFactConflict = "MERGE_FACT_CONFLICT"
	mergeFactNotFound = "MERGE_FACT_NOT_FOUND"
	// maxPushCommits bounds the commits merged asks GitHub about, one request
	// each. A push past it is asked about at its tip alone.
	maxPushCommits = 100
	// mergedInstant is merged_at's form: UTC, to the second.
	mergedInstant = "2006-01-02T15:04:05Z"
)

// mergeRefusals are the meanings integration/v0.7, v0.6 and v0.5 give the
// refusals of a merge fact that merged prints no other sentence for.
var mergeRefusals = map[string]string{
	"AUTH_TOKEN_INVALID":           "The token is absent, unknown, expired or revoked",
	"AUTH_TOKEN_SCOPE":             "The token lacks merges:write",
	"RUN_TOKEN_INVALID":            "The run token fails verification",
	"RUN_TOKEN_OWNER_MISMATCH":     "The run token names another owner than the installation",
	"MERGE_FACT_IDENTITY_MISMATCH": "A verified run token names another repository than repo",
	"MERGE_FACT_INVALID":           "A key is missing, unknown or of the wrong form",
	"MERGE_FACT_AFTER_RUN_TOKEN":   "merged_at is more than 60 seconds after the run token was issued. Run this job again, for a new token",
	// INSTALLATION_PROOF_KEYS_UNAVAILABLE is a 503, sent again first, and
	// named once the resends have ended.
	"INSTALLATION_PROOF_KEYS_UNAVAILABLE": "The key set of GitHub, or of GitLab, cannot be read. Retry inside the run token's window",
}

var mergedHelp = cli.Page{
	Command: "merged",
	Summary: `merged sends Costroid Platform one merge fact for each pull request a push
closed: this pull request of this repository merged at this instant as this
commit.`,
	Usage: []string{
		"costroid merged --platform-url URL --installation-id ID [--json]",
		"costroid merged --dry-run",
		"costroid merged --platform-url URL --installation-id ID --since YYYY-MM-DD",
	},
	Examples: []string{
		"Example, in a job on a push to the default branch:",
		"costroid merged --platform-url https://app.costroid.com \\",
		"    --installation-id github-owner:7204411",
		"costroid merged --dry-run",
		"Example, once, to send the closures of the past 90 days:",
		"costroid merged --platform-url https://app.costroid.com \\",
		"    --installation-id github-owner:7204411 --since 2026-09-07",
	},
	Flags: []cli.Row{
		{"--platform-url URL", "Costroid Platform's https origin"},
		{"--installation-id ID", "the installation the facts come through: github:<id>, github-owner:<id>, gitlab-namespace:<id> or gitlab-instance:<host>"},
		{"--json", "print one object per fact sent"},
		{"--dry-run", "print the documents and send nothing"},
		{"--since YYYY-MM-DD", "the first day a sweep reads, 400 days back at most; 14 days before now when absent"},
	},
	Sections: []cli.Section{
		{Heading: "Where it runs", Body: []cli.Block{cli.Text(`It runs on GitHub Actions, on a push. It asks GitHub, under
GITHUB_TOKEN, which merged pull requests each commit the push event lists
closed, and sends nothing when they closed none. On a schedule or a start by
hand there is no push, so it sends only what the sweep finds. On any other
event it sends nothing and says so.

On GitLab CI it runs in a pipeline of a branch. On a push it asks GitLab,
under CI_JOB_TOKEN, which merge requests the pushed commit closed. On a push,
a schedule or a start by hand it then sends what the sweep finds, and in a
pipeline of another kind, or of a tag, it sends nothing. On a GitLab you run,
--installation-id is gitlab-instance: and the host in CI_SERVER_HOST.`)}},
		{Heading: "What it sends", Body: []cli.Block{cli.Text(`It sends by integration/v0.22, or by v0.15, v0.11, v0.9, v0.7, v0.6 or v0.5 to a
platform that states no later version, under the integration token in
COSTROID_PLATFORM_TOKEN, and names the version on standard error. The fact is
the same in each, but for the savings opportunities the pull request's
description names, which v0.11 and later take: each on a line of its own that
reads Costroid-Opportunity: and the id, eight at most.
--platform-url and --installation-id are read as
export reads them. The token needs identity:read and merges:write. The merge
id is the repository id and the pull request's number, joined by a hyphen, so
the same fact sent again changes nothing. The job's OIDC token rides with each
fact, as with a batch, and needs id-token: write on the job. The platform
stores a fact as token_verified when the run token names the fact's commit,
which is the tip of the push, and, by v0.6 or later, a protected branch,
which merged then names. A fact sent without a run token, a fact of a merge
queue's group whose commit is not the tip, or by v0.6 or later a fact of a
push to a branch that is not protected, is stored as unverified, and merged
says why.

From GitLab CI it sends by integration/v0.22, v0.15 or v0.14 where the platform
states one of them, and by the versions above where not. The merge id is
gitlab-, the project's id, a hyphen and the merge request's number. The job's
ID token in COSTROID_PLATFORM_RUN_TOKEN rides with each fact by v0.14 and
later, and the platform grades the fact by it as above. An earlier version
takes no run token from GitLab, so a fact by it is stored as unverified. A
closure and a sweep take GitLab.com's by v0.15 or later.

From a GitLab you run it sends by v0.15 or later, and the first 12 digits of the
SHA-256 of the host stand before the project's id in every id. The platform
takes the ID token of such a server with a merge fact alone, and when it holds
no key of the server for it, merged sends the fact again without the token,
and the fact is stored as unverified.

On GitHub merged also reads the pull request's comments for the report that a
workflow or a GitHub App posted on its last commit. The opportunities whose
saving that report says the change makes join the ones the description names,
eight at most in all.`)}},
		{Heading: "Closures and sweeps", Body: []cli.Block{cli.Text(`By integration/v0.9 or later, after the facts, merged lists the pull requests GitHub
updated since --since: the closed ones, and the open ones. It sends the
merge fact of each merged pull request the push did not send, so a merge
whose push job failed is not read as pending. Such a fact reads unverified
unless the run token names its commit, and a push job's token_verified fact
replaces it. It sends a
closure, which says a pull request closed at an instant without a merge, for
each closed without a merge, and withdraws the closure of each that is open
again. The closure id is the repository id and the pull request's number. A
closure the platform already holds as token_verified is not sent again. A
list of more than 100 pull requests is read again until two reads agree.
Once each fact, closure and withdrawal is stored, it sends a sweep, whose id is the repository id,
the run id and the attempt, with the span the lists covered; the span ends
at the Date of GitHub's first answer when that is before the runner's clock.
By integration/v0.15 or later a merge and a close may be 60 seconds later than the run
token and no more, so merged leaves a later one to the next run, and the span
ends when the token was issued. A platform shows the merged share and the cost
per merged pull request only up to the instant its sweeps cover without a gap.
When a fact, a closure or a withdrawal is refused, or three reads of a list
never agree, merged sends no sweep and says so. The token needs merges:write
for these too, and pull-requests: read is all GitHub is asked with.

On GitLab CI a pull request here is a merge request, and CI_JOB_TOKEN reads
the lists. The closure id is gitlab-, the project's id, a hyphen and the merge
request's number. The sweep id is gitlab-, the project's id, the pipeline's id
and the job's id, joined by hyphens.`)}},
		{Heading: "Reverts", Body: []cli.Block{cli.Text(`By integration/v0.22, after the closures, merged sends a revert for each pull
request that a merged one of the span says it reverts. It reads the words git,
GitHub and GitLab write: "Reverts #12", "This reverts merge request !12" and
"This reverts commit" with the whole SHA. They count in the description, or in
a commit's message when the title begins with Revert or Reapply. A revert is
the pull request's own word: nobody compares the code.

It is sent when the words stand for the whole of a pull request that merged
earlier. On GitHub the reverting one must also change at least half of the
other's files, which a GitLab job's token cannot read. merged withdraws a
revert that the pull request no longer states, so an edit of the description
takes a wrong one back. The revert id is the repository id, or on GitLab
gitlab- and the project's id, then the reverting number and the reverted one.

The sweep then says that the reverts of its span were sent. When one is
refused, when a pull request cannot be read, or past 500 questions about
reverts in one run, the sweep goes without that word and merged says why.`)}},
		{Heading: "When the platform does not take a fact", Body: []cli.Block{cli.Text(`A server error or a lost connection is sent again every 2 s for up to 60 s.
On 402 or 409 INSTALLATION_NOT_BOUND nothing in the fact is wrong, and
nothing keeps it: merged warns and exits 0, and the job sends it when it runs
again. On 429 it does the same. Where the code names a daily limit, such as
QUOTA_MERGES_PER_DAY, a job run after midnight UTC sends the fact. On 409 MERGE_FACT_CONFLICT the pull request already holds a different
fact, and merged does not send it again. https://docs.costroid.com/export lists every answer.`)}},
		{Heading: "What it prints", Body: []cli.Block{cli.Text(`--json prints, on standard output, one object per fact sent: its merge id,
its pull request, the status the platform answered, the fact's run_identity
and, on a token_verified fact by v0.6 or later, the ref of its branch, or the
refusal's code. --dry-run prints each fact's merge id and document instead,
then each closure's id and document, then each revert's, and reaches nothing
but the job's host.`)}},
	},
	Environment: []cli.Block{cli.Rows{
		{"GITHUB_TOKEN", "the token GitHub is asked with"},
		{platformTokenVariable, "the integration token"},
		{"GITHUB_*", "what GitHub Actions sets about the push"},
		{"CI_JOB_TOKEN", "the token GitLab is asked with"},
		{mergeTokenVariable, "a GitLab job's ID token, for the run token"},
		{"CI_*", "what GitLab CI sets about the push"},
	}},
	Exits: []cli.Row{
		{"0", `every fact, closure and revert was stored or already held, or
there was nothing to send, or the platform answered 402,
409 INSTALLATION_NOT_BOUND or 429`},
		{"1", `the platform refused a fact, a closure, a revert, a withdrawal
or a sweep, and the line names its code`},
		cli.UsageExit,
		{"125", `costroid could not read the run or the host's answer, or
reach Costroid Platform, or the platform does not serve
integration/v0.5 or later`},
	},
	Docs: "export",
}.String()

type mergedFlags struct {
	origin, installation, since string
	json, dryRun                bool
}

// mergedNow is merged's clock, which a sweep's span ends at.
var mergedNow = time.Now

// mergeDocument is the body of PUT /merges/{merge_id}, in the contract's key
// order.
type mergeDocument struct {
	Repo           string `json:"repo"`
	PullRequest    int    `json:"pull_request"`
	MergedAt       string `json:"merged_at"`
	MergeCommitSHA string `json:"merge_commit_sha"`
	// Opportunities are the savings opportunities the description names, and
	// those the report's comment says the change ends, sent by a version that
	// takes them. The key is absent when there are none.
	Opportunities []string `json:"opportunities,omitempty"`
}

func (d mergeDocument) equal(other mergeDocument) bool {
	return d.Repo == other.Repo && d.PullRequest == other.PullRequest && d.MergedAt == other.MergedAt &&
		d.MergeCommitSHA == other.MergeCommitSHA && slices.Equal(d.Opportunities, other.Opportunities)
}

type mergeFact struct {
	id       string
	document mergeDocument
	// head is the pull request's last commit, which its report is on.
	head string
	// past are the ids past the most one fact holds, and bad counts the
	// description's lines whose id is not of the contract's form.
	past []string
	bad  int
}

// name adds the ids the fact does not name yet, after those it does.
func (f *mergeFact) name(ids []string) {
	for _, id := range ids {
		switch {
		case slices.Contains(f.document.Opportunities, id) || slices.Contains(f.past, id):
		case len(f.document.Opportunities) < opportunity.MaxStated:
			f.document.Opportunities = append(f.document.Opportunities, id)
		default:
			f.past = append(f.past, id)
		}
	}
}

// mergedAs is the fact of one merged pull request.
func mergedAs(repo, repositoryID string, pull scm.MergedPull) mergeFact {
	named, bad := opportunity.Lines(pull.Body)
	fact := mergeFact{
		id: repositoryID + "-" + strconv.Itoa(pull.Number), head: pull.HeadSHA, bad: bad,
		document: mergeDocument{
			Repo: repo, PullRequest: pull.Number, MergedAt: pull.MergedAt.UTC().Format(mergedInstant),
			MergeCommitSHA: pull.MergeCommitSHA,
		},
	}
	fact.name(named)
	return fact
}

// reportHost is a host whose job token reads the report's comment.
type reportHost interface {
	ReportComments(ctx context.Context, pullRequest int, marker string) ([]string, error)
}

// readsReports says that a merge fact goes with the opportunities the
// report's comment names: the host lets the job read it, and the platform
// takes them.
func (s *mergedSend) readsReports() bool {
	return s.reports != nil && s.version.takesOpportunities()
}

// readReport adds the opportunities the comment of the pull request's report
// says the change ends. A comment on another commit than the last names none,
// because the change may be another since.
func (s *mergedSend) readReport(ctx context.Context, fact *mergeFact) {
	if !vcs.IsCommit(fact.head) {
		return
	}
	bodies, err := s.reports.ReportComments(ctx, fact.document.PullRequest, comment.Marker)
	if err != nil {
		fmt.Fprintf(s.stderr, "costroid: warning: the comments of pull request %d of %s could not be read (%v), so merge %s names only the opportunities of its description\n", fact.document.PullRequest, fact.document.Repo, err, fact.id)
		return
	}
	for _, body := range bodies {
		fact.name(opportunity.Reported(body, comment.Marker, fact.head))
	}
}

// pushRun is the run a merged job is: the repository, and on a push the
// commits its event lists, oldest first, the tip last. A run on a schedule or
// started by hand is no push, and sweeps alone.
type pushRun struct {
	repo, repositoryID, tip string
	commits                 []string
	push                    bool
	// runID and attempt name the run's sweep: on GitLab the pipeline and the
	// job, which a job run again gets anew.
	runID, attempt string
}

func (p pushRun) sweepRun() sweepRun {
	return sweepRun{repo: p.repo, repositoryID: p.repositoryID, runID: p.runID, attempt: p.attempt}
}

// mergedSend is what merged knows when it sends: where, with which run token,
// and the push the token names.
type mergedSend struct {
	target       platform
	version      contract
	installation string
	runToken     string
	tip          string
	// refProtected is the job's GITHUB_REF_PROTECTED, or its
	// CI_COMMIT_REF_PROTECTED. It names a cause of an unverified fact and
	// decides nothing.
	refProtected string
	// gitLab says that the job runs on GitLab CI, and keyUnknown that the
	// platform holds no key of the tenant's own GitLab for its run token.
	gitLab, keyUnknown bool
	// reports reads the comment a report left, nil on a host whose job token
	// cannot.
	reports reportHost
	// held is set when the platform answered 402, 429 or an unbound installation,
	// which nothing in a fact can change.
	held           bool
	pace           verdictPace
	json           bool
	stdout, stderr io.Writer
}

// heldTo is the instant a merge and a close are held to: when the run token
// was issued, by a version that refuses a later one. It is the zero time when
// nothing holds them.
func (s *mergedSend) heldTo() time.Time {
	if !s.version.holdsToRunToken() {
		return time.Time{}
	}
	return issuedAt(s.runToken)
}

// host names the job's host.
func (s *mergedSend) host() string {
	if s.gitLab {
		return "GitLab"
	}
	return "GitHub"
}

// noun is what the job's host calls a pull request.
func (s *mergedSend) noun() string {
	if s.gitLab {
		return "merge request"
	}
	return "pull request"
}

// capitalNoun is noun at the start of a sentence.
func (s *mergedSend) capitalNoun() string {
	noun := s.noun()
	return strings.ToUpper(noun[:1]) + noun[1:]
}

// mergedCommand sends with a client that follows no redirect, as export's does.
func mergedCommand(ctx context.Context, args []string, std stdio) int {
	client := &http.Client{
		Timeout:       platformTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return merged(ctx, args, asking(client, std.stderr), os.Getenv, ingestPace, std.stdout, std.stderr)
}

// merged reads the push and the host's answer before it reaches the platform. The send is asked again at
// export's verdict pace.
func merged(ctx context.Context, args []string, client *http.Client, getenv func(string) string, pace verdictPace, stdout, stderr io.Writer) int {
	flags, err := parseMerged(args, stdout, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return cli.Fail(stderr, cli.Mistaken("merged", err))
	}
	send := mergedSend{installation: flags.installation, pace: pace, json: flags.json, stdout: stdout, stderr: stderr}
	send.target = platform{client: client, origin: flags.origin, token: getenv(platformTokenVariable)}
	if cicontext.Detect(getenv) == cicontext.GitLabCI {
		return mergedOnGitLab(ctx, flags, client, getenv, send)
	}
	push, skip, err := readPush(getenv, stderr)
	switch {
	case err != nil:
		return cli.Fail(stderr, err)
	case skip != "":
		cli.Say(stderr, "costroid: %s, so nothing was sent\n", skip)
		return 0
	}
	now := mergedNow()
	since, err := sweepStart(flags.since, now)
	if err != nil {
		return cli.Fail(stderr, cli.Mistaken("merged", err))
	}
	host, err := mergedHost(client, getenv)
	if err != nil {
		return cli.Fail(stderr, err)
	}
	send.refProtected, send.reports = getenv("GITHUB_REF_PROTECTED"), host
	return send.run(ctx, host, push, since, now, flags.dryRun, func() int { return send.open(ctx, getenv) })
}

// endedHost is what merged asks a host: the merged pull requests whose merge
// put a commit on a branch, and those that ended or opened again since an
// instant.
type endedHost interface {
	MergedPullsAt(ctx context.Context, commit string) ([]scm.MergedPull, error)
	PullsChangedSince(ctx context.Context, state string, since time.Time) (scm.ChangedPulls, error)
	revert.Host
}

// run reads the push from its host, opens the send, and sends the facts of
// the push and then what the sweep finds. open settles the version and the
// run token, and returns the exit code of a failure, or 0. It sets held where
// the platform takes nothing for now.
func (s *mergedSend) run(ctx context.Context, host endedHost, push pushRun, since, now time.Time, dry bool, open func() int) int {
	stderr := s.stderr
	var facts []mergeFact
	if push.push {
		var err error
		facts, err = closedBy(push, func(commit string) ([]scm.MergedPull, error) {
			pulls, err := host.MergedPullsAt(ctx, commit)
			if err != nil {
				return nil, fmt.Errorf("ask %s which %ss commit %s closed: %w", s.host(), s.noun(), commit, err)
			}
			return pulls, nil
		})
		if err != nil {
			return cli.Fail(stderr, err)
		}
		if len(facts) == 0 {
			cli.Say(stderr, "costroid: the push to %s closed no %s, so no merge fact was sent\n", push.tip, s.noun())
		}
	}
	if dry {
		if s.reports != nil {
			for index := range facts {
				s.readReport(ctx, &facts[index])
			}
		}
		return s.dryRun(ctx, facts, host, push, since, now)
	}
	s.tip = push.tip
	if code := open(); code != 0 || s.held {
		return code
	}
	if s.readsReports() {
		for index := range facts {
			s.readReport(ctx, &facts[index])
		}
	}
	worst := s.all(ctx, facts)
	if worst != 0 || s.held {
		// A refusal of a merge fact names the token, the run token or the
		// plan, which a closure would meet again.
		return worst
	}
	if !s.version.takesClosures() {
		cli.Say(stderr, "costroid: Costroid Platform states integration/v%s, which has no closure path, so merged sent no closure\n", s.version.Version)
		return worst
	}
	plan, err := s.readSweep(ctx, host, push.sweepRun(), since, now)
	if err != nil {
		return cli.Fail(stderr, err)
	}
	return max(worst, s.sweep(ctx, host, push.sweepRun(), plan, facts))
}

// dryRun prints, for --dry-run, each merge fact and each closure merged would
// send, the push's facts first and then the sweep's, and reaches nothing but
// the host. Which closures a reopened pull request would withdraw needs the
// platform, so none is printed.
func (s *mergedSend) dryRun(ctx context.Context, facts []mergeFact, host endedHost, run pushRun, since, now time.Time) int {
	stdout, stderr := s.stdout, s.stderr
	plan, err := s.readSweep(ctx, host, run.sweepRun(), since, now)
	if err != nil {
		return cli.Fail(stderr, err)
	}
	for _, fact := range plan.merges {
		if !slices.ContainsFunc(facts, func(pushed mergeFact) bool { return pushed.id == fact.id }) {
			facts = append(facts, fact)
		}
	}
	if len(facts) > 0 {
		printFacts(facts, stdout, stderr)
	}
	reverts := s.readReverts(ctx, host, run.sweepRun(), plan.merged)
	defer s.printReverts(reverts)
	if len(plan.closures) == 0 {
		return 0
	}
	for _, c := range plan.closures {
		line, _ := json.Marshal(struct {
			Schema    string          `json:"schema"`
			ClosureID string          `json:"closure_id"`
			Document  closureDocument `json:"document"`
		}{mergedClosureSchema, c.id, c.document})
		fmt.Fprintf(stdout, "%s\n", line)
	}
	cli.Say(stderr, "costroid: --dry-run printed %d closures and sent none\n", len(plan.closures))
	return 0
}

func parseMerged(args []string, stdout, stderr io.Writer) (mergedFlags, error) {
	set := flag.NewFlagSet("merged", flag.ContinueOnError)
	address := set.String("platform-url", "", "Costroid Platform's https origin")
	installation := set.String("installation-id", "", "the installation the facts come through")
	asJSON := set.Bool("json", false, "print one object per fact sent")
	dryRun := set.Bool("dry-run", false, "print the documents and send nothing")
	since := set.String("since", "", "the first day a sweep reads, YYYY-MM-DD")
	if err := parseFlags(set, args, mergedHelp, stdout, stderr); err != nil {
		return mergedFlags{}, err
	}
	if set.NArg() > 0 {
		return mergedFlags{}, errors.New("merged takes no argument")
	}
	flags := mergedFlags{json: *asJSON, dryRun: *dryRun, since: *since}
	if *dryRun && *address == "" && *installation == "" {
		return flags, nil
	}
	if *address == "" || *installation == "" {
		return mergedFlags{}, errors.New("merged needs --platform-url and --installation-id, or --dry-run")
	}
	var err error
	if flags.installation, err = senderInstallation(*installation); err != nil {
		return mergedFlags{}, err
	}
	if flags.origin, err = platformOrigin(*address); err != nil {
		return mergedFlags{}, err
	}
	return flags, nil
}

// readPush reads the push from GitHub Actions. A run that is not on a push
// returns the reason it sends nothing.
func readPush(getenv func(string) string, stderr io.Writer) (pushRun, string, error) {
	switch cicontext.Detect(getenv) {
	case cicontext.NoSystem, cicontext.AzurePipelines:
		return pushRun{}, "", errors.New("merged runs in a GitHub Actions job or a GitLab CI job on a push, and this is neither")
	}
	event := getenv("GITHUB_EVENT_NAME")
	if !slices.Contains([]string{"push", "schedule", "workflow_dispatch"}, event) {
		return pushRun{}, fmt.Sprintf("merged sends the merge facts of a push and the closures of a push, a schedule or a start by hand, and this run is on %s", event), nil
	}
	run, _ := cicontext.Read(getenv)
	push := pushRun{
		repo: run.Repository, repositoryID: getenv("GITHUB_REPOSITORY_ID"), tip: getenv("GITHUB_SHA"), push: event == "push",
		runID: getenv("GITHUB_RUN_ID"), attempt: getenv("GITHUB_RUN_ATTEMPT"),
	}
	switch {
	case !runNumberPattern.MatchString(push.runID) || !runNumberPattern.MatchString(push.attempt):
		return pushRun{}, "", fmt.Errorf("GITHUB_RUN_ID is %q and GITHUB_RUN_ATTEMPT %q, not numbers, so no sweep id can be derived", push.runID, push.attempt)
	case !push.push && push.repo == "":
		return pushRun{}, "", errors.New("GITHUB_REPOSITORY names no repository that costroid/repo can hold")
	case !push.push && !runNumberPattern.MatchString(push.repositoryID):
		return pushRun{}, "", fmt.Errorf("GITHUB_REPOSITORY_ID is %q, not a number, so no closure id can be derived", push.repositoryID)
	case !push.push:
		return push, "", nil
	case !vcs.IsCommit(push.tip):
		return pushRun{}, "", fmt.Errorf("GITHUB_SHA is %q, not a full commit, so no pushed commit can be read", push.tip)
	case push.repo == "":
		return pushRun{}, "", errors.New("GITHUB_REPOSITORY names no repository that costroid/repo can hold")
	case !runNumberPattern.MatchString(push.repositoryID):
		return pushRun{}, "", fmt.Errorf("GITHUB_REPOSITORY_ID is %q, not a number, so no merge id can be derived", push.repositoryID)
	}
	push.commits = pushedCommits(getenv("GITHUB_EVENT_PATH"), push.tip, stderr)
	return push, "", nil
}

// pushedCommits are the commits the push event lists, oldest first, with the
// tip last. Each is asked about, because a merge queue's group puts more than
// one pull request's commit on the branch in one push, and a commit the event
// marks as pushed before, as a group's commits were to the queue's branch, can
// still be the one a pull request merged as.
func pushedCommits(path, tip string, stderr io.Writer) []string {
	var event struct {
		Commits []struct {
			ID string `json:"id"`
		} `json:"commits"`
	}
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, &event)
	}
	if err != nil {
		fmt.Fprintf(stderr, "costroid: warning: the event file could not be read (%v), so merged asks about the pushed commit alone\n", err)
		return []string{tip}
	}
	var commits []string
	for _, commit := range event.Commits {
		if commit.ID != tip && vcs.IsCommit(commit.ID) && !slices.Contains(commits, commit.ID) {
			commits = append(commits, commit.ID)
		}
	}
	if len(commits) >= maxPushCommits {
		fmt.Fprintf(stderr, "costroid: warning: the push lists %d commits, past the %d merged asks about, so it asks about the pushed commit alone\n", len(commits)+1, maxPushCommits)
		return []string{tip}
	}
	return append(commits, tip)
}

// closedBy asks the host, by ask, which merged pull requests each commit of
// the push closed, and builds one fact for each. The host's client runs in the
// customer's CI, outside the service's egress allowlist, under the job's token.
func closedBy(push pushRun, ask func(commit string) ([]scm.MergedPull, error)) ([]mergeFact, error) {
	var facts []mergeFact
	for _, commit := range push.commits {
		pulls, err := ask(commit)
		if err != nil {
			return nil, err
		}
		for _, pull := range pulls {
			made := mergedAs(push.repo, push.repositoryID, pull)
			if !slices.ContainsFunc(facts, func(fact mergeFact) bool { return fact.id == made.id }) {
				facts = append(facts, made)
			}
		}
	}
	return facts, nil
}

// mergedHost is GitHub under the job's token. GitHub's client runs in the
// customer's CI, outside the service's egress allowlist.
func mergedHost(client *http.Client, getenv func(string) string) (*scm.GitHub, error) {
	token := getenv("GITHUB_TOKEN")
	if token == "" {
		return nil, errors.New("GITHUB_TOKEN is not set: pass the job's token, which needs pull-requests: read, in GITHUB_TOKEN")
	}
	return scm.NewGitHub(scm.GitHubOptions{
		API:        getenv("GITHUB_API_URL"),
		Repository: getenv("GITHUB_REPOSITORY"),
		Tokens:     scm.StaticToken(token),
		Client:     client,
	})
}

// printFacts prints, for --dry-run, each fact's merge id and the document
// merged would send. A document of strings and a number always encodes.
func printFacts(facts []mergeFact, stdout, stderr io.Writer) int {
	for _, fact := range facts {
		line, _ := json.Marshal(struct {
			Schema   string        `json:"schema"`
			MergeID  string        `json:"merge_id"`
			Document mergeDocument `json:"document"`
		}{mergedFactSchema, fact.id, fact.document})
		fmt.Fprintf(stdout, "%s\n", line)
		fact.printLeftOut(stderr)
	}
	cli.Say(stderr, "costroid: --dry-run printed %d merge facts and sent none\n", len(facts))
	return 0
}

// open settles the version and mints the run token of a GitHub Actions job,
// and returns the exit code of a failure, or 0. A job without id-token: write
// sends its facts without a run token, and each is stored as unverified.
func (s *mergedSend) open(ctx context.Context, getenv func(string) string) int {
	tenant, code := s.negotiate(ctx, mergedContracts)
	if code != 0 || s.held || getenv("ACTIONS_ID_TOKEN_REQUEST_URL") == "" || getenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN") == "" {
		return code
	}
	var err error
	if s.runToken, err = s.target.runToken(ctx, getenv, tenant); err != nil {
		return cli.Fail(s.stderr, err)
	}
	return 0
}

// negotiate checks the integration token and reads which of versions, newest
// first, the platform states. It returns the token's tenant, and the exit code
// of a failure, or 0. It sets held where the platform answers 429, and then
// nothing can be sent.
func (s *mergedSend) negotiate(ctx context.Context, versions []contract) (string, int) {
	if err := checkIntegrationToken(s.target.token); err != nil {
		return "", cli.Fail(s.stderr, err)
	}
	stated, tenant, err := s.target.statedOf(ctx, versions)
	least := versions[len(versions)-1]
	var refused *refusal
	switch {
	case ownGitLab(s.installation) != "" && errors.Is(ownGitLabNotServed(err), errOwnGitLabNotServed):
		fmt.Fprintf(s.stderr, "costroid: %v, so nothing was sent\n", errOwnGitLabNotServed)
		return "", exitFailure
	case errors.As(err, &refused) && refused.status == http.StatusNotFound:
		fmt.Fprintf(s.stderr, "costroid: Costroid Platform does not serve integration/v%s, and a merge fact needs integration/v%s or later, so nothing was sent\n", least.Version, least.Version)
		return "", exitFailure
	case errors.As(err, &refused) && refused.tooMany():
		fmt.Fprintf(s.stderr, "costroid: warning: %v%s, so nothing was sent: run this job again later\n", err, refused.wait())
		s.held = true
		return "", 0
	case errors.As(err, &refused):
		fmt.Fprintf(s.stderr, "costroid: %v\n", err)
		return "", exitRejected
	case err != nil:
		return "", cli.Fail(s.stderr, err)
	}
	s.version = stated
	cli.Say(s.stderr, "costroid: Costroid Platform states integration/v%s, so merged sends the merge facts by it\n", stated.Version)
	return tenant, 0
}

// all sends each fact and returns the exit code of the worst answer. A
// failure to reach the platform stops the send.
func (s *mergedSend) all(ctx context.Context, facts []mergeFact) int {
	worst := 0
	for _, fact := range facts {
		code := s.one(ctx, fact)
		if code == exitFailure {
			return code
		}
		worst = max(worst, code)
	}
	return worst
}

// mergedSchema names the object --json prints for one fact sent, and
// mergedFactSchema the one --dry-run prints for one fact it would send.
const (
	mergedSchema        = "costroid.merged/0.1"
	mergedFactSchema    = "costroid.merged-fact/0.1"
	mergedClosureSchema = "costroid.merged-closure/0.1"
)

// mergedAnswer is the object --json prints for one fact.
type mergedAnswer struct {
	Schema      string `json:"schema"`
	MergeID     string `json:"merge_id"`
	PullRequest int    `json:"pull_request"`
	Status      int    `json:"status"`
	RunIdentity string `json:"run_identity,omitempty"`
	Ref         string `json:"ref,omitempty"`
	Code        string `json:"code,omitempty"`
}

// branchName admits a branch's name without a character git refuses in a
// ref, a control character, a space and a colon among them, so a name that
// reaches the log carries no workflow command.
var branchName = regexp.MustCompile(`^[^\x00-\x20\x7f~^:?*\[\\]{1,255}$`)

// storedFact is the part of the platform's answer merged reads. A ref of
// another form than a string leaves the grade readable.
type storedFact struct {
	RunIdentity string          `json:"run_identity"`
	Ref         json.RawMessage `json:"ref"`
}

// graded reports a grade of a merge fact.
func (f storedFact) graded() bool {
	return f.verified() || f.RunIdentity == unverified
}

// verified reports a grade a run token earned.
func (f storedFact) verified() bool {
	return f.RunIdentity == tokenVerified || f.RunIdentity == instanceVerified
}

// branch is the ref and the branch of a verified fact by
// integration/v0.6 or later, or empty. A version before 0.6 grades a fact
// from any branch and names none.
func (f storedFact) branch(version contract) (string, string) {
	var ref string
	if version == contractV05 || !f.verified() || json.Unmarshal(f.Ref, &ref) != nil {
		return "", ""
	}
	name, found := strings.CutPrefix(ref, "refs/heads/")
	if !found || !branchName.MatchString(name) {
		return "", ""
	}
	return ref, name
}

// one sends a fact and states the answer.
func (s *mergedSend) one(ctx context.Context, fact mergeFact) int {
	status, data, err := s.put(ctx, fact)
	var refused *refusal
	if errors.As(err, &refused) {
		s.printJSON(mergedAnswer{MergeID: fact.id, PullRequest: fact.document.PullRequest, Status: refused.status, Code: refused.code})
		return s.refused(fact, refused)
	}
	if err != nil {
		return cli.Fail(s.stderr, err)
	}
	var stored storedFact
	if json.Unmarshal(data, &stored) != nil || !stored.graded() {
		stored = storedFact{}
	}
	ref, branch := stored.branch(s.version)
	s.printJSON(mergedAnswer{MergeID: fact.id, PullRequest: fact.document.PullRequest, Status: status, RunIdentity: stored.RunIdentity, Ref: ref})
	s.printStored(fact, status, stored.RunIdentity, branch)
	return 0
}

func (s *mergedSend) printJSON(answer mergedAnswer) {
	if !s.json {
		return
	}
	answer.Schema = mergedSchema
	line, _ := json.Marshal(answer)
	fmt.Fprintf(s.stdout, "%s\n", line)
}

// printStored states the stored fact's grade, the branch a token_verified
// fact names, and why an unverified fact reads so.
func (s *mergedSend) printStored(fact mergeFact, status int, grade, branch string) {
	pull := fmt.Sprintf("merge %s, %s %d of %s", fact.id, s.noun(), fact.document.PullRequest, fact.document.Repo)
	switch {
	case grade == "":
		fmt.Fprintf(s.stderr, "costroid: warning: Costroid Platform stored %s, and its answer names no run_identity the integration contract defines\n", pull)
		return
	case status == http.StatusOK && branch != "":
		cli.Say(s.stderr, "costroid: %s: already held as %s, from a push to the protected branch %s, so nothing changed\n", pull, grade, branch)
	case status == http.StatusOK:
		cli.Say(s.stderr, "costroid: %s: already held as %s, so nothing changed\n", pull, grade)
	case branch != "":
		cli.Say(s.stderr, "costroid: %s: stored as %s, from a push to the protected branch %s\n", pull, grade, branch)
	default:
		cli.Say(s.stderr, "costroid: %s: stored as %s\n", pull, grade)
	}
	if grade == unverified {
		s.printCauses(fact)
	}
	s.printOpportunities(fact)
}

// printOpportunities states the savings opportunities a stored fact names,
// and each line of the description that is not in it.
func (s *mergedSend) printOpportunities(fact mergeFact) {
	if named := fact.document.Opportunities; len(named) > 0 {
		if !s.version.takesOpportunities() {
			cli.Say(s.stderr, "costroid: merge %s went without the %s it names, because integration/v%s takes none\n", fact.id, count(len(named)+len(fact.past), "opportunity", "opportunities"), s.version.Version)
			return
		}
		cli.Say(s.stderr, "costroid: merge %s names %s: %s\n", fact.id, count(len(named), "opportunity", "opportunities"), strings.Join(named, ", "))
	}
	fact.printLeftOut(s.stderr)
}

// printLeftOut warns of each line of the description the fact leaves out. An
// id past the most a fact holds is printed, since its form is checked, and a
// line of another form is only counted.
func (f mergeFact) printLeftOut(stderr io.Writer) {
	if len(f.past) > 0 {
		listed := strings.Join(f.past[:min(len(f.past), opportunity.MaxStated)], ", ")
		if more := len(f.past) - opportunity.MaxStated; more > 0 {
			listed += fmt.Sprintf(" and %d more", more)
		}
		fmt.Fprintf(stderr, "costroid: warning: merge %s names the first %d opportunities, the most a merge fact holds, and leaves out %s\n", f.id, opportunity.MaxStated, listed)
	}
	if f.bad > 0 {
		fmt.Fprintf(stderr, "costroid: warning: merge %s leaves out %s of its description that start %s and name no id of an opportunity\n", f.id, count(f.bad, "line", "lines"), strings.TrimSpace(opportunity.LineKey))
	}
}

// printCauses states each cause the contract gives for an unverified fact
// that is one of this send's. The job's own variable names the last, and only
// by a version that grades a fact by its branch.
func (s *mergedSend) printCauses(fact mergeFact) {
	switch {
	case s.keyUnknown:
		cli.Say(s.stderr, "costroid: merge %s reads unverified because Costroid Platform holds no signing key of %s for this job's ID token, so it went without the token\n", fact.id, ownGitLab(s.installation))
		return
	case s.gitLab && !s.version.takesGitLabToken():
		cli.Say(s.stderr, "costroid: merge %s reads unverified because integration/v%s takes no run token from GitLab CI\n", fact.id, s.version.Version)
		return
	case s.gitLab && s.runToken == "":
		cli.Say(s.stderr, "costroid: merge %s reads unverified because no run token went with it: give the job an ID token named COSTROID_PLATFORM_RUN_TOKEN, as https://docs.costroid.com/export shows\n", fact.id)
		return
	case s.runToken == "":
		cli.Say(s.stderr, "costroid: merge %s reads unverified because no run token went with it: give the job id-token: write, so the run token names the commit\n", fact.id)
		return
	case fact.document.MergeCommitSHA != s.tip:
		cli.Say(s.stderr, "costroid: merge %s reads unverified because its commit %s is not the tip of the push, %s, which the run token names, as in a merge queue's group\n", fact.id, fact.document.MergeCommitSHA, s.tip)
	}
	if s.version != contractV05 && s.refProtected == "false" {
		cli.Say(s.stderr, "costroid: merge %s reads unverified because the push was to a branch that is not protected, and a merge fact reads token_verified only from a protected branch\n", fact.id)
	}
}

// refused states a refusal and returns its exit code.
func (s *mergedSend) refused(fact mergeFact, refused *refusal) int {
	switch meaning, known := mergeRefusals[refused.code]; {
	case refused.status == http.StatusPaymentRequired:
		fmt.Fprintf(s.stderr, "costroid: warning: %v. Nothing in the merge fact is wrong, and nothing keeps it: run this job again once the plan allows writes\n", refused)
		s.held = true
		return 0
	case refused.spentDay():
		fmt.Fprintf(s.stderr, "costroid: warning: %v. The tenant stored as many merge facts today as it may, and nothing keeps this one: run this job again after midnight UTC\n", refused)
		s.held = true
		return 0
	case refused.tooMany():
		fmt.Fprintf(s.stderr, "costroid: warning: %v%s. Nothing in the merge fact is wrong, and nothing keeps it: run this job again later\n", refused, refused.wait())
		s.held = true
		return 0
	case refused.unbound():
		fmt.Fprintf(s.stderr, "costroid: warning: %v. %s, as https://docs.costroid.com/connect shows, then run this job again\n", refused, bindingCure(s.installation))
		s.held = true
		return 0
	case refused.status == http.StatusConflict && refused.code == mergeFactConflict:
		fmt.Fprintf(s.stderr, "costroid: %v. %s %d of %s already holds a different fact, and a %s merges once, so merged does not send it again\n", refused, s.capitalNoun(), fact.document.PullRequest, fact.document.Repo, s.noun())
		if s.version.takesOpportunities() {
			cli.Say(s.stderr, "costroid: a %s line changed after the merge makes the fact a different one, and the first stands\n", strings.TrimSpace(opportunity.LineKey))
		}
	case known:
		fmt.Fprintf(s.stderr, "costroid: %v. %s. Nothing was stored\n", refused, meaning)
	default:
		fmt.Fprintf(s.stderr, "costroid: %v\n", refused)
	}
	return exitRejected
}

// put sends one fact by PUT /merges/{merge_id}, and sends it again on a
// server error or a lost connection, every pace.interval for at most
// pace.limit. The contract makes the same document under the same id change
// nothing, so a repeat is safe. When the platform holds no key for the token
// of a tenant's own GitLab, the fact and each one after it go without it.
func (s *mergedSend) put(ctx context.Context, fact mergeFact) (int, []byte, error) {
	document := fact.document
	if !s.version.takesOpportunities() {
		document.Opportunities = nil
	}
	body, err := json.Marshal(document)
	if err != nil {
		return 0, nil, fmt.Errorf("encode merge %s: %w", fact.id, err)
	}
	wait, cancel := context.WithTimeout(ctx, s.pace.limit)
	defer cancel()
	var last error
	for {
		status, data, err := s.putOnce(wait, fact.id, body)
		var refused *refusal
		switch {
		case errors.As(err, &refused) && refused.code == runTokenKeyUnknown && s.runToken != "":
			s.runToken, s.keyUnknown = "", true
			continue
		case err == nil || errors.As(err, &refused) && refused.status < http.StatusInternalServerError:
			return status, data, err
		case wait.Err() != nil && last != nil:
			return 0, nil, last
		}
		last = err
		select {
		case <-wait.Done():
			return 0, nil, last
		case <-time.After(s.pace.interval):
		}
	}
}

func (s *mergedSend) putOnce(ctx context.Context, id string, body []byte) (int, []byte, error) {
	request, err := s.target.request(ctx, http.MethodPut, "/merges/"+id, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Costroid-Installation-Id", s.installation)
	if s.runToken != "" {
		request.Header.Set("Costroid-Run-Token", s.runToken)
	}
	response, data, err := s.target.do(request, "merge "+id)
	if err != nil {
		return 0, nil, err
	}
	return response.StatusCode, data, nil
}
