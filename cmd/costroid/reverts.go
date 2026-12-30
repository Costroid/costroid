package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/revert"
	"github.com/Costroid/costroid/internal/scm"
)

// contractV22 is 0.21 with the revert: one merged pull request says that it
// reverted another, and a sweep says that every revert of its span was sent.
// merged sends its merge facts and closures by it as by 0.15.
var contractV22 = contract{Version: "0.22", TagSet: "tags/v0.9", FocusRow: "focus-row/v0.14"}

// takesReverts reports a version with the revert paths.
func (c contract) takesReverts() bool { return c == contractV22 }

const (
	// maxRevertAsked is how many questions about reverts one run asks its
	// host. A job's token may ask GitHub 1,000 things an hour, of every
	// workflow of the repository together.
	maxRevertAsked = 500
	// revertsAsked is the most pull requests one GET /reverts names.
	revertsAsked = 100

	revertNotFound = "REVERT_NOT_FOUND"

	mergedRevertSchema = "costroid.merged-revert/0.1"
)

// revertIDPattern is the contract's RevertId.
var revertIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// revertDocument is the body of PUT /reverts/{revert_id}, in the contract's
// key order.
type revertDocument struct {
	Repo        string `json:"repo"`
	PullRequest int    `json:"pull_request"`
	RevertedBy  int    `json:"reverted_by"`
	RevertedAt  string `json:"reverted_at"`
	StatedIn    string `json:"stated_in"`
}

type statedRevert struct {
	id       string
	document revertDocument
}

// heldRevert is a revert the platform holds.
type heldRevert struct {
	ID string `json:"revert_id"`
	revertDocument
	RunIdentity string `json:"run_identity"`
}

// revertPlan is what the merged pull requests of a sweep say they reverted.
// read are the ones whose word was read, and whole says that it was every one.
type revertPlan struct {
	stated []statedRevert
	read   []int
	whole  bool
}

// sweepReverts reads and sends the reverts of a sweep, and reports whether the
// sweep can state them.
func (s *mergedSend) sweepReverts(ctx context.Context, host revert.Host, run sweepRun, plan sweepPlan) (int, bool) {
	if !s.version.takesReverts() {
		cli.Say(s.stderr, "costroid: Costroid Platform states integration/v%s, which takes no revert, so merged sent none\n", s.version.Version)
		return 0, false
	}
	return s.reverts(ctx, run.repo, s.readReverts(ctx, host, run, plan.merged))
}

// readReverts reads, from its host, what each merged pull request of a sweep
// says it reverted, the newest first. A pull request that cannot be read, and
// one past maxRevertAsked, leaves the plan short, and the sweep then says
// nothing of reverts.
func (s *mergedSend) readReverts(ctx context.Context, host revert.Host, run sweepRun, merged []scm.ChangedPull) revertPlan {
	reader := revert.NewReader(host, run.repo, s.gitLab)
	plan := revertPlan{whole: true}
	merged = slices.Clone(merged)
	slices.SortFunc(merged, func(a, b scm.ChangedPull) int { return b.MergedAt.Compare(a.MergedAt) })
	for _, by := range merged {
		if reader.Asked() >= maxRevertAsked {
			fmt.Fprintf(s.stderr, "costroid: warning: one run stops after %d questions about reverts, and this one asked %s %d, so the %ss merged up to %s were not read for reverts and the sweep says nothing of reverts\n", maxRevertAsked, s.host(), reader.Asked(), s.noun(), by.MergedAt.Format(mergedInstant))
			plan.whole = false
			return plan
		}
		found, err := reader.Of(ctx, by)
		if err != nil {
			fmt.Fprintf(s.stderr, "costroid: warning: what %s %d of %s reverted could not be read (%v), so the sweep says nothing of reverts\n", s.noun(), by.Number, run.repo, err)
			plan.whole = false
			continue
		}
		plan.read = append(plan.read, by.Number)
		s.printLeft(by.Number, found)
		for _, one := range found.Reverts {
			plan.stated = append(plan.stated, statedRevert{
				id: strings.Join([]string{run.repositoryID, strconv.Itoa(by.Number), strconv.Itoa(one.PullRequest)}, "-"),
				document: revertDocument{
					Repo: run.repo, PullRequest: one.PullRequest, RevertedBy: by.Number,
					RevertedAt: by.MergedAt.Format(mergedInstant), StatedIn: one.StatedIn,
				},
			})
		}
	}
	return plan
}

// printLeft states each pull request that is named and is not sent as
// reverted.
func (s *mergedSend) printLeft(by int, found revert.Found) {
	for _, left := range found.Left {
		if left.Files {
			cli.Say(s.stderr, "costroid: %s %d says it reverts %d and changes %d of its %s, so %d is not sent as reverted\n", s.noun(), by, left.PullRequest, left.Part, count(left.Of, "file", "files"), left.PullRequest)
			continue
		}
		cli.Say(s.stderr, "costroid: %s %d reverts %d of the %s of %d, so %d is not sent as reverted\n", s.noun(), by, left.Part, count(left.Of, "commit", "commits"), left.PullRequest, left.PullRequest)
	}
	if found.Over > 0 {
		fmt.Fprintf(s.stderr, "costroid: warning: %s %d says it reverts more than %d %ss, the most one states, so the %d with the lowest numbers are not sent as reverted\n", s.noun(), by, revert.Max, s.noun(), found.Over)
	}
}

// reverts sends what a plan states, after it withdraws what the platform
// holds and a pull request of the plan no longer says. whole is whether the
// platform now holds every revert of the plan and no other of its pull
// requests. One that is refused ends the reverts and leaves the sweep of the
// closures alone.
func (s *mergedSend) reverts(ctx context.Context, repo string, plan revertPlan) (code int, whole bool) {
	held, code := s.heldReverts(ctx, repo, plan.read)
	if held == nil {
		return code, false
	}
	type pair struct{ by, of int }
	stated := map[pair]revertDocument{}
	for _, one := range plan.stated {
		stated[pair{one.document.RevertedBy, one.document.PullRequest}] = one.document
	}
	kept := map[pair]bool{}
	for _, one := range held {
		at := pair{one.RevertedBy, one.PullRequest}
		document, found := stated[at]
		switch {
		case found && one.revertDocument == document && (one.RunIdentity == tokenVerified || s.closureToken() == ""):
			kept[at] = true
		case !found || !slices.ContainsFunc(plan.stated, func(own statedRevert) bool { return own.id == one.ID }):
			// A pair holds one revert, so another sender's under another id
			// makes room for this one.
			if code, done := s.withdrawRevert(ctx, one, found); !done {
				return code, false
			}
		}
	}
	for _, one := range plan.stated {
		if kept[pair{one.document.RevertedBy, one.document.PullRequest}] {
			continue
		}
		if code, done := s.sendRevert(ctx, one); !done {
			return code, false
		}
	}
	return 0, plan.whole
}

// heldReverts asks which reverts the pull requests state on the platform, a
// hundred at a time. It returns none, not an empty list, where the platform
// did not answer, with the exit code of that.
func (s *mergedSend) heldReverts(ctx context.Context, repo string, by []int) ([]heldRevert, int) {
	held := []heldRevert{}
	for batch := range slices.Chunk(by, revertsAsked) {
		listed := make([]string, len(batch))
		for index, number := range batch {
			listed[index] = strconv.Itoa(number)
		}
		query := url.Values{"repo": {repo}, "reverted_by": {strings.Join(listed, ",")}}
		_, data, err := s.closureRequest(ctx, http.MethodGet, "/reverts?"+query.Encode(), nil, false, "the list of reverts")
		var refused *refusal
		if errors.As(err, &refused) {
			return nil, s.closureRefused(refused)
		}
		if err != nil {
			return nil, cli.Fail(s.stderr, err)
		}
		var answer struct {
			Reverts []heldRevert `json:"reverts"`
		}
		if err := json.Unmarshal(data, &answer); err != nil {
			return nil, cli.Fail(s.stderr, fmt.Errorf("the list of reverts Costroid Platform answered is not the contract's RevertList: %w", err))
		}
		for _, one := range answer.Reverts {
			if slices.Contains(batch, one.RevertedBy) && revertIDPattern.MatchString(one.ID) {
				held = append(held, one)
			}
		}
	}
	return held, 0
}

func (s *mergedSend) sendRevert(ctx context.Context, one statedRevert) (int, bool) {
	body, _ := json.Marshal(one.document)
	pair := fmt.Sprintf("revert %s, %s %d of %s says it reverts %d", one.id, s.noun(), one.document.RevertedBy, one.document.Repo, one.document.PullRequest)
	status, data, err := s.closureRequest(ctx, http.MethodPut, "/reverts/"+one.id, body, true, "revert "+one.id)
	var refused *refusal
	switch {
	case errors.As(err, &refused):
		return s.closureRefused(refused), false
	case err != nil:
		return cli.Fail(s.stderr, err), false
	}
	var stored storedFact
	switch {
	case json.Unmarshal(data, &stored) != nil || stored.RunIdentity != tokenVerified && stored.RunIdentity != unverified:
		fmt.Fprintf(s.stderr, "costroid: warning: Costroid Platform stored %s, and its answer names no run_identity the integration contract defines\n", pair)
	case status == http.StatusOK:
		cli.Say(s.stderr, "costroid: %s: already held as %s, so nothing changed\n", pair, stored.RunIdentity)
	default:
		cli.Say(s.stderr, "costroid: %s: stored as %s\n", pair, stored.RunIdentity)
	}
	return 0, true
}

// withdrawRevert removes a revert that its pull request no longer states, or
// that stands under another id than this job's.
func (s *mergedSend) withdrawRevert(ctx context.Context, one heldRevert, stated bool) (int, bool) {
	pair := fmt.Sprintf("revert %s, %s %d of %s", one.ID, s.noun(), one.RevertedBy, one.Repo)
	_, _, err := s.closureRequest(ctx, http.MethodDelete, "/reverts/"+one.ID, nil, true, "the withdrawal of revert "+one.ID)
	var refused *refusal
	switch {
	case errors.As(err, &refused) && refused.status == http.StatusNotFound && refused.code == revertNotFound:
		return 0, true
	case errors.As(err, &refused):
		return s.closureRefused(refused), false
	case err != nil:
		return cli.Fail(s.stderr, err), false
	}
	if stated {
		cli.Say(s.stderr, "costroid: %s: withdrawn, because this job sends it under an id of its own\n", pair)
		return 0, true
	}
	cli.Say(s.stderr, "costroid: %s: withdrawn, because the %s no longer says it reverts %d\n", pair, s.noun(), one.PullRequest)
	return 0, true
}

// printReverts prints, for --dry-run, each revert merged would send.
func (s *mergedSend) printReverts(plan revertPlan) {
	if len(plan.stated) == 0 {
		return
	}
	for _, one := range plan.stated {
		line, _ := json.Marshal(struct {
			Schema   string         `json:"schema"`
			RevertID string         `json:"revert_id"`
			Document revertDocument `json:"document"`
		}{mergedRevertSchema, one.id, one.document})
		fmt.Fprintf(s.stdout, "%s\n", line)
	}
	cli.Say(s.stderr, "costroid: --dry-run printed %s and sent none\n", count(len(plan.stated), "revert", "reverts"))
}
