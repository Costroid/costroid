package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/opportunity"
	"github.com/Costroid/costroid/internal/revert"
	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/vcs"
)

// contractV09 is 0.8 with closures and sweeps: a pull request closed without
// a merge, its withdrawal when it opens again, and a statement that every
// closure of a span was sent. merged sends merge facts by it as by 0.7, whose
// merge fact it keeps.
var contractV09 = contract{Version: "0.9", TagSet: "tags/v0.6", FocusRow: "focus-row/v0.8"}

// mergedContracts are the versions merged sends by, newest first. Versions 0.8,
// 0.10, 0.12, 0.13 and 0.16 to 0.21 changed no merge fact and no closure, and
// 0.14 only what GitLab sends, so a platform that states one of them states the
// version before it as well.
var mergedContracts = []contract{contractV22, contractV15, contractV11, contractV09, contractV07, contractV06, contractV05}

// takesClosures reports a version with the closure and sweep paths, and
// takesOpportunities one whose merge fact names savings opportunities.
func (c contract) takesClosures() bool { return c.takesOpportunities() || c == contractV09 }
func (c contract) takesOpportunities() bool {
	return c.holdsToRunToken() || c == contractV14 || c == contractV11
}

// holdsToRunToken reports a version that refuses a merge or a close later than
// the run token, and takes GitLab.com's token with a closure and a sweep.
func (c contract) holdsToRunToken() bool { return c == contractV22 || c == contractV15 }

const (
	// sweepDays is how far back a sweep reads closed and reopened pull
	// requests when --since names no day.
	sweepDays = 14
	// maxSweepDays is the longest span integration/v0.9 takes in one sweep.
	maxSweepDays = 400
	// closuresAsked is the most pull requests one GET /closures names.
	closuresAsked = 100

	closureMerged   = "CLOSURE_MERGED"
	closureNotFound = "CLOSURE_NOT_FOUND"
	closureConflict = "CLOSURE_CONFLICT"
	closureHeld     = "CLOSURE_HELD"
)

// closureRefusals are the meanings the contract gives the refusals of a
// closure, a revert, a withdrawal and a sweep that merged prints no other
// sentence for.
var closureRefusals = map[string]string{
	"AUTH_TOKEN_INVALID":                  "The token is absent, unknown, expired or revoked",
	"AUTH_TOKEN_SCOPE":                    "The token lacks merges:write",
	"RUN_TOKEN_INVALID":                   "The run token fails verification",
	"RUN_TOKEN_OWNER_MISMATCH":            "The run token names another owner than the installation",
	closureConflict:                       "The closure id, or the pull request, holds a closure this document may not replace",
	closureHeld:                           "A token_verified closure is withdrawn only under a run token that would store one",
	"CLOSURE_IDENTITY_MISMATCH":           "A verified run token names another repository than repo",
	"CLOSURE_INVALID":                     "A key is missing, unknown or of the wrong form",
	"CLOSURE_AFTER_RUN_TOKEN":             "closed_at is more than 60 seconds after the run token was issued. Run this job again, for a new token",
	"REVERT_CONFLICT":                     "The revert id, or the pair of pull requests, holds a revert this document may not replace",
	"REVERT_LIMIT":                        "The reverting pull request holds 20 other reverts",
	"REVERT_HELD":                         "A token_verified revert is withdrawn only under a run token that would store one",
	"REVERT_IDENTITY_MISMATCH":            "A verified run token names another repository than repo",
	"REVERT_AFTER_RUN_TOKEN":              "reverted_at is more than 60 seconds after the run token was issued. Run this job again, for a new token",
	"REVERT_INVALID":                      "A key is missing, unknown or of the wrong form",
	"SWEEP_CONFLICT":                      "The sweep id holds a different document",
	"SWEEP_IDENTITY_MISMATCH":             "A verified run token names another repository than repo",
	"SWEEP_INVALID":                       "A key is missing, unknown or of the wrong form, or the span is not one the platform takes",
	"INSTALLATION_PROOF_KEYS_UNAVAILABLE": "The key set of GitHub, or of GitLab, cannot be read. Retry inside the run token's window",
}

// closureDocument is the body of PUT /closures/{closure_id}, in the
// contract's key order.
type closureDocument struct {
	Repo        string `json:"repo"`
	PullRequest int    `json:"pull_request"`
	ClosedAt    string `json:"closed_at"`
}

// sweepDocument is the body of PUT /sweeps/{sweep_id}.
type sweepDocument struct {
	Repo string `json:"repo"`
	From string `json:"from"`
	To   string `json:"to"`
	// Reverts states as much of the span's reverts. The key is absent where
	// it cannot be said.
	Reverts bool `json:"reverts,omitempty"`
}

type closure struct {
	id       string
	document closureDocument
}

// heldClosure is the part of a stored closure merged reads.
type heldClosure struct {
	PullRequest int    `json:"pull_request"`
	ClosedAt    string `json:"closed_at"`
	RunIdentity string `json:"run_identity"`
}

// sweepRun is what a sweep needs of the job: the repository, its id, and the
// run that names the sweep.
type sweepRun struct {
	repo, repositoryID, runID, attempt string
}

// sweepPlan is what the host said in one pass: the merge facts of the merged
// pull requests, the closures to send, the open pull requests whose closures
// are withdrawn, and the span the lists cover. moved names a list that kept
// moving while it was read, which may be missing a pull request.
type sweepPlan struct {
	merges []mergeFact
	// merged are the pull requests of merges as the host lists them, whose
	// text says what they reverted.
	merged   []scm.ChangedPull
	closures []closure
	open     []int
	from, to time.Time
	moved    string
	// later counts the merges and the closes that came after the run token.
	later int
}

// readSweep lists the repository's closed and open pull requests that its host
// updated at or after since. A close and a reopening update a pull request,
// so the lists hold each one of the span. When a list stops at its bound, the
// span starts a second after the oldest update it read. The span ends at the
// instant the host's first answer to the closed list states, when that is
// before now, so a runner's clock ahead of the host's claims no second the list
// could not have held. A merged pull request of the closed list gives a merge
// fact, as a push would have sent it, so a merge whose push job failed is not
// read as pending. A platform that holds an instant to the run token refuses a
// merge or a close that came after it, so those wait for the next run, and the
// span ends when the token was issued.
func (s *mergedSend) readSweep(ctx context.Context, host endedHost, run sweepRun, since, now time.Time) (sweepPlan, error) {
	plan := sweepPlan{from: since.UTC().Truncate(time.Second), to: now.UTC().Truncate(time.Second)}
	issued := s.heldTo()
	if !issued.IsZero() && issued.Before(plan.to) {
		plan.to = issued
	}
	later := func(ended time.Time) bool {
		return !issued.IsZero() && ended.Truncate(time.Second).After(issued.Add(runTokenSkew))
	}
	for _, state := range []string{"closed", "open"} {
		list, err := host.PullsChangedSince(ctx, state, plan.from)
		if err != nil {
			return sweepPlan{}, fmt.Errorf("ask %s for the %s %ss: %w", s.host(), state, s.noun(), err)
		}
		pulls, reached := list.Pulls, list.Reached
		if state == "closed" && !list.AsOf.IsZero() && list.AsOf.Before(plan.to) {
			plan.to = list.AsOf.Truncate(time.Second)
		}
		if list.Moved && plan.moved == "" {
			plan.moved = state
		}
		if !reached.IsZero() {
			start := reached.Truncate(time.Second).Add(time.Second)
			fmt.Fprintf(s.stderr, "costroid: warning: the list of %s %ss stopped at %d, so the sweep covers from %s\n", state, s.noun(), len(pulls), start.Format(mergedInstant))
			if start.After(plan.from) {
				plan.from = start
			}
		}
		for _, pull := range pulls {
			switch {
			case state == "open":
				plan.open = append(plan.open, pull.Number)
			case pull.Merged && later(pull.MergedAt) || !pull.Merged && later(pull.ClosedAt):
				plan.later++
			case pull.Merged && !vcs.IsCommit(pull.MergeCommitSHA):
				plan.merged = append(plan.merged, pull)
				fmt.Fprintf(s.stderr, "costroid: warning: %s names %s %d merged with no merge commit, so the sweep sends no merge fact for it\n", s.host(), s.noun(), pull.Number)
			case pull.Merged:
				plan.merged = append(plan.merged, pull)
				plan.merges = append(plan.merges, mergedAs(run.repo, run.repositoryID, scm.MergedPull{
					Number: pull.Number, MergedAt: pull.MergedAt, MergeCommitSHA: pull.MergeCommitSHA, Body: pull.Body, HeadSHA: pull.HeadSHA,
				}))
			default:
				plan.closures = append(plan.closures, closure{
					id:       run.repositoryID + "-" + strconv.Itoa(pull.Number),
					document: closureDocument{Repo: run.repo, PullRequest: pull.Number, ClosedAt: pull.ClosedAt.Format(mergedInstant)},
				})
			}
		}
	}
	slices.SortFunc(plan.merges, func(a, b mergeFact) int { return a.document.PullRequest - b.document.PullRequest })
	slices.SortFunc(plan.closures, func(a, b closure) int { return a.document.PullRequest - b.document.PullRequest })
	slices.Sort(plan.open)
	return plan, nil
}

// sweepStart is the first instant a sweep reads: --since's day, or sweepDays
// before now.
func sweepStart(since string, now time.Time) (time.Time, error) {
	if since == "" {
		return now.UTC().Add(-sweepDays * 24 * time.Hour).Truncate(time.Second), nil
	}
	day, err := time.Parse(time.DateOnly, since)
	switch {
	case err != nil:
		return time.Time{}, fmt.Errorf("--since takes a day as YYYY-MM-DD, not %q", since)
	case !day.Before(now):
		return time.Time{}, fmt.Errorf("--since %s is not before now", since)
	case now.Sub(day) > maxSweepDays*24*time.Hour:
		return time.Time{}, fmt.Errorf("--since %s is more than %d days back, the longest span a sweep states", since, maxSweepDays)
	}
	return day, nil
}

// sweep sends a pass: the merge fact of each merged pull request that the
// push half of this run did not send, each closure the platform does not
// already hold, each withdrawal, and, once every one of them is stored, the
// sweep. It returns the exit code of the worst answer.
func (s *mergedSend) sweep(ctx context.Context, host revert.Host, run sweepRun, plan sweepPlan, sent []mergeFact) int {
	if plan.later > 0 {
		cli.Say(s.stderr, "costroid: %s ended after this job's run token was issued, and the next run sends what they say\n", count(plan.later, s.noun(), s.noun()+"s"))
	}
	worst, whole, held := 0, true, 0
	for _, fact := range plan.merges {
		if slices.ContainsFunc(sent, func(pushed mergeFact) bool { return pushed.id == fact.id }) {
			continue
		}
		code, done, already := s.sweptMerge(ctx, fact)
		if code == exitFailure {
			return code
		}
		worst, whole = max(worst, code), whole && done
		if already {
			held++
		}
	}
	if held > 0 {
		cli.Say(s.stderr, "costroid: the platform already held the merge fact of %d of the span's merged %ss\n", held, s.noun())
	}
	numbers := slices.Clone(plan.open)
	for _, c := range plan.closures {
		numbers = append(numbers, c.document.PullRequest)
	}
	closures, code := s.heldClosures(ctx, run.repo, numbers)
	if closures == nil {
		return max(worst, code)
	}
	for _, number := range plan.open {
		if _, found := closures[number]; !found {
			continue
		}
		code, done := s.withdraw(ctx, run.repositoryID+"-"+strconv.Itoa(number), number, run.repo)
		if code == exitFailure {
			return code
		}
		worst, whole = max(worst, code), whole && done
	}
	for _, c := range plan.closures {
		if stored, found := closures[c.document.PullRequest]; found && stored.ClosedAt == c.document.ClosedAt && (stored.RunIdentity == tokenVerified || s.closureToken() == "") {
			continue
		}
		code, done := s.sendClosure(ctx, c)
		if code == exitFailure {
			return code
		}
		worst, whole = max(worst, code), whole && done
	}
	switch {
	case !whole:
		cli.Say(s.stderr, "costroid: no sweep was sent, because a merge fact, a closure or a withdrawal was not stored: the job sends it when it runs again\n")
	case plan.moved != "":
		cli.Say(s.stderr, "costroid: no sweep was sent, because %ss kept changing state while the list of %s %ss was read, three times over: the job sends it when it runs again\n", s.noun(), plan.moved, s.noun())
	case !plan.from.Before(plan.to):
		cli.Say(s.stderr, "costroid: no sweep was sent, because the lists of %ss cover no time\n", s.noun())
	default:
		code, reverts := s.sweepReverts(ctx, host, run, plan)
		if code == exitFailure {
			return code
		}
		worst = max(worst, code, s.sendSweep(ctx, run, plan, reverts))
	}
	return worst
}

// sweptMerge sends the merge fact of a merged pull request the sweep read.
// done is whether the platform holds a fact for the pull request, and held
// whether it held this one already, which is said once for all of them. A
// fact stored here reads as the run token grades it, unverified unless the
// token names its commit, and a push job's token_verified fact replaces it.
func (s *mergedSend) sweptMerge(ctx context.Context, fact mergeFact) (code int, done, held bool) {
	pull := fmt.Sprintf("merge %s, %s %d of %s", fact.id, s.noun(), fact.document.PullRequest, fact.document.Repo)
	if s.readsReports() {
		held, err := s.asHeld(ctx, &fact)
		if err != nil {
			return cli.Fail(s.stderr, err), false, false
		}
		if held {
			return 0, true, true
		}
	}
	status, data, err := s.put(ctx, fact)
	var refused *refusal
	switch {
	case errors.As(err, &refused) && refused.status == http.StatusConflict && refused.code == mergeFactConflict:
		s.printJSON(mergedAnswer{MergeID: fact.id, PullRequest: fact.document.PullRequest, Status: refused.status, Code: refused.code})
		if s.version.takesOpportunities() {
			// Of what the fact says, only the description can change after
			// a merge, and every sweep of the span would meet the change.
			fmt.Fprintf(s.stderr, "costroid: warning: %s %d of %s already holds a different merge fact, which stands: a %s line changed after the merge is not stored\n", s.noun(), fact.document.PullRequest, fact.document.Repo, strings.TrimSpace(opportunity.LineKey))
			return 0, true, false
		}
		fmt.Fprintf(s.stderr, "costroid: %v. %s %d of %s already holds a different fact, so the sweep counts it as sent and does not send it again\n", refused, s.capitalNoun(), fact.document.PullRequest, fact.document.Repo)
		return exitRejected, true, false
	case errors.As(err, &refused):
		s.printJSON(mergedAnswer{MergeID: fact.id, PullRequest: fact.document.PullRequest, Status: refused.status, Code: refused.code})
		return s.refused(fact, refused), false, false
	case err != nil:
		return cli.Fail(s.stderr, err), false, false
	}
	var stored storedFact
	if json.Unmarshal(data, &stored) != nil || !stored.graded() {
		fmt.Fprintf(s.stderr, "costroid: warning: Costroid Platform stored %s, and its answer names no run_identity the integration contract defines\n", pull)
		return 0, true, false
	}
	ref, _ := stored.branch(s.version)
	s.printJSON(mergedAnswer{MergeID: fact.id, PullRequest: fact.document.PullRequest, Status: status, RunIdentity: stored.RunIdentity, Ref: ref})
	if status == http.StatusOK {
		return 0, true, true
	}
	cli.Say(s.stderr, "costroid: %s: no push job sent it, so the sweep did; stored as %s\n", pull, stored.RunIdentity)
	s.printOpportunities(fact)
	return 0, true, false
}

// asHeld gives a merge fact the sweep read the opportunities it goes with. A
// fact the platform holds keeps the ones it holds, where the description names
// no other, so what a report said is read from the host once for each merge
// and not in every sweep of the span. held says that the platform holds the
// fact as it is and that this run could not raise its grade.
func (s *mergedSend) asHeld(ctx context.Context, fact *mergeFact) (held bool, err error) {
	_, data, err := s.closureRequest(ctx, http.MethodGet, "/merges/"+fact.id, nil, false, "merge "+fact.id)
	var refused *refusal
	switch {
	case errors.As(err, &refused) && refused.code == mergeFactNotFound:
		s.readReport(ctx, fact)
		return false, nil
	case errors.As(err, &refused):
		// The fact meets the same refusal, and it is stated there.
		return false, nil
	case err != nil:
		return false, err
	}
	var stored struct {
		mergeDocument
		storedFact
	}
	if json.Unmarshal(data, &stored) != nil || !stored.graded() ||
		slices.ContainsFunc(fact.document.Opportunities, func(id string) bool { return !slices.Contains(stored.Opportunities, id) }) {
		return false, nil
	}
	document := fact.document
	document.Opportunities = stored.Opportunities
	if !document.equal(stored.mergeDocument) {
		return false, nil
	}
	fact.document = document
	if !stored.verified() && s.runToken != "" && document.MergeCommitSHA == s.tip {
		return false, nil
	}
	ref, _ := stored.branch(s.version)
	s.printJSON(mergedAnswer{MergeID: fact.id, PullRequest: document.PullRequest, Status: http.StatusOK, RunIdentity: stored.RunIdentity, Ref: ref})
	return true, nil
}

// heldClosures asks which of the numbers hold a closure, a hundred at a time.
// It returns none, not an empty list, where the platform did not answer, with
// the exit code of that.
func (s *mergedSend) heldClosures(ctx context.Context, repo string, numbers []int) (map[int]heldClosure, int) {
	held := map[int]heldClosure{}
	for batch := range slices.Chunk(numbers, closuresAsked) {
		listed := make([]string, len(batch))
		for index, number := range batch {
			listed[index] = strconv.Itoa(number)
		}
		query := url.Values{"repo": {repo}, "pull_requests": {strings.Join(listed, ",")}}
		_, data, err := s.closureRequest(ctx, http.MethodGet, "/closures?"+query.Encode(), nil, false, "the list of closures")
		var refused *refusal
		if errors.As(err, &refused) {
			return nil, s.closureRefused(refused)
		}
		if err != nil {
			return nil, cli.Fail(s.stderr, err)
		}
		var answer struct {
			Closures []heldClosure `json:"closures"`
		}
		if err := json.Unmarshal(data, &answer); err != nil {
			return nil, cli.Fail(s.stderr, fmt.Errorf("the list of closures Costroid Platform answered is not the contract's ClosureList: %w", err))
		}
		for _, stored := range answer.Closures {
			if slices.Contains(batch, stored.PullRequest) {
				held[stored.PullRequest] = stored
			}
		}
	}
	return held, 0
}

// sendClosure sends one closure and states the answer. done is whether the
// platform holds what the closure says, or a merge in its place.
func (s *mergedSend) sendClosure(ctx context.Context, c closure) (int, bool) {
	body, _ := json.Marshal(c.document)
	pull := fmt.Sprintf("closure %s, %s %d of %s", c.id, s.noun(), c.document.PullRequest, c.document.Repo)
	status, data, err := s.closureRequest(ctx, http.MethodPut, "/closures/"+c.id, body, true, "closure "+c.id)
	var refused *refusal
	switch {
	case errors.As(err, &refused) && refused.status == http.StatusConflict && refused.code == closureMerged:
		cli.Say(s.stderr, "costroid: %s: the %s holds a merge fact, so the merge stands and no closure was stored\n", pull, s.noun())
		return 0, true
	case errors.As(err, &refused):
		return s.closureRefused(refused), false
	case err != nil:
		return cli.Fail(s.stderr, err), false
	}
	var stored storedFact
	if json.Unmarshal(data, &stored) != nil || stored.RunIdentity != tokenVerified && stored.RunIdentity != unverified {
		fmt.Fprintf(s.stderr, "costroid: warning: Costroid Platform stored %s, and its answer names no run_identity the integration contract defines\n", pull)
		return 0, true
	}
	if status == http.StatusOK {
		cli.Say(s.stderr, "costroid: %s: already held as %s, so nothing changed\n", pull, stored.RunIdentity)
	} else {
		cli.Say(s.stderr, "costroid: %s: stored as %s\n", pull, stored.RunIdentity)
	}
	return 0, true
}

// withdraw removes the closure of a pull request that is open again.
func (s *mergedSend) withdraw(ctx context.Context, id string, number int, repo string) (int, bool) {
	pull := fmt.Sprintf("closure %s, %s %d of %s", id, s.noun(), number, repo)
	_, _, err := s.closureRequest(ctx, http.MethodDelete, "/closures/"+id, nil, true, "the withdrawal of closure "+id)
	var refused *refusal
	switch {
	case errors.As(err, &refused) && refused.status == http.StatusNotFound && refused.code == closureNotFound:
		cli.Say(s.stderr, "costroid: %s: the platform holds no such closure, so there was nothing to withdraw\n", pull)
		return 0, true
	case errors.As(err, &refused):
		return s.closureRefused(refused), false
	case err != nil:
		return cli.Fail(s.stderr, err), false
	}
	cli.Say(s.stderr, "costroid: %s: withdrawn, because the %s is open again\n", pull, s.noun())
	return 0, true
}

// sendSweep states that every closure of the span was sent.
func (s *mergedSend) sendSweep(ctx context.Context, run sweepRun, plan sweepPlan, reverts bool) int {
	id := strings.Join([]string{run.repositoryID, run.runID, run.attempt}, "-")
	document := sweepDocument{Repo: run.repo, From: plan.from.Format(mergedInstant), To: plan.to.Format(mergedInstant), Reverts: reverts}
	body, _ := json.Marshal(document)
	_, data, err := s.closureRequest(ctx, http.MethodPut, "/sweeps/"+id, body, true, "sweep "+id)
	var refused *refusal
	switch {
	case errors.As(err, &refused):
		return s.closureRefused(refused)
	case err != nil:
		return cli.Fail(s.stderr, err)
	}
	var stored storedFact
	if json.Unmarshal(data, &stored) != nil || stored.RunIdentity != tokenVerified && stored.RunIdentity != unverified {
		stored.RunIdentity = "a grade the integration contract does not define"
	}
	also := ""
	if reverts {
		also = ", and every revert the merged ones state,"
	}
	cli.Say(s.stderr, "costroid: sweep %s of %s: every %s closed without a merge from %s to %s%s is sent, stored as %s\n", id, run.repo, s.noun(), document.From, document.To, also, stored.RunIdentity)
	return 0
}

// closureRefused states a refusal of a closure, a withdrawal, a list or a
// sweep, and returns its exit code. 402, 429 and an unbound installation keep
// nothing from the next run.
func (s *mergedSend) closureRefused(refused *refusal) int {
	switch meaning, known := closureRefusals[refused.code]; {
	case refused.status == http.StatusPaymentRequired:
		fmt.Fprintf(s.stderr, "costroid: warning: %v. Nothing in it is wrong: run this job again once the plan allows writes\n", refused)
		return 0
	case refused.spentDay():
		fmt.Fprintf(s.stderr, "costroid: warning: %v. The tenant stored as many of these today as it may: run this job again after midnight UTC\n", refused)
		return 0
	case refused.tooMany():
		fmt.Fprintf(s.stderr, "costroid: warning: %v%s. Nothing in it is wrong: run this job again later\n", refused, refused.wait())
		return 0
	case refused.unbound():
		fmt.Fprintf(s.stderr, "costroid: warning: %v. %s, as https://docs.costroid.com/connect shows, then run this job again\n", refused, bindingCure(s.installation))
		return 0
	case known:
		fmt.Fprintf(s.stderr, "costroid: %v. %s. Nothing was stored\n", refused, meaning)
	default:
		fmt.Fprintf(s.stderr, "costroid: %v\n", refused)
	}
	return exitRejected
}

// closureToken is the run token of a closure, a withdrawal and a sweep. No
// version before 0.15 takes GitLab's on their paths, and none takes one that a
// tenant's own GitLab signed, so from such a job they go without one and are
// stored as unverified.
func (s *mergedSend) closureToken() string {
	if s.gitLab && (!s.version.holdsToRunToken() || ownGitLab(s.installation) != "") {
		return ""
	}
	return s.runToken
}

// closureRequest makes one request of the closure paths, with the
// installation and the run token where the path reads them, and sends it
// again on a server error or a lost connection, as put does. Every closure
// path changes nothing when asked twice.
func (s *mergedSend) closureRequest(ctx context.Context, method, path string, body []byte, signed bool, what string) (int, []byte, error) {
	wait, cancel := context.WithTimeout(ctx, s.pace.limit)
	defer cancel()
	var last error
	for {
		status, data, err := s.closureRequestOnce(wait, method, path, body, signed, what)
		var refused *refusal
		switch {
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

func (s *mergedSend) closureRequestOnce(ctx context.Context, method, path string, body []byte, signed bool, what string) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := s.target.request(ctx, method, path, reader)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if signed {
		request.Header.Set("Costroid-Installation-Id", s.installation)
		if token := s.closureToken(); token != "" {
			request.Header.Set("Costroid-Run-Token", token)
		}
	}
	response, data, err := s.target.do(request, what)
	if err != nil {
		return 0, nil, err
	}
	return response.StatusCode, data, nil
}
