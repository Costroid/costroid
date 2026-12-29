package scm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/vcs"
)

// Note is the note of Costroid's on a merge request, as it stands.
type Note struct {
	// Found says that the token's own user wrote one, and Body is its text.
	Found bool
	Body  string
	// UpdatedAt is when it last changed.
	UpdatedAt time.Time
	// OthersUpdatedAt is when another user's note that opens with the same
	// marker last changed, zero for none. A new token can be another user, and
	// its predecessor's note then stays.
	OthersUpdatedAt time.Time
	// ReadAt is the host's own clock when it answered, zero when it did not say.
	ReadAt time.Time
}

// Notes is a host that keeps no check runs. What earlier reports said stands
// there in their notes alone, which a report reads, and writes again with more.
type Notes interface {
	// NoteOn reads the note that opens with marker on one merge request.
	NoteOn(ctx context.Context, mergeRequest int, marker string) (Note, error)
	// RewriteNote is UpsertComment with a body made from the note as it is just
	// before the write. An empty body writes nothing. GitLab takes no condition
	// on a write, so what another report writes between the two is lost.
	RewriteNote(ctx context.Context, mergeRequest int, marker string, body func(Note) string) error
	// PullsUpdatedSince lists the merge requests that changed at or after since,
	// the latest change first, limit at most. more says that it can have left
	// some out.
	PullsUpdatedSince(ctx context.Context, since time.Time, limit int) (pulls []UpdatedPull, more bool, err error)
	// MergedInto is as in Merged.
	MergedInto(ctx context.Context, branch string, limit int) ([]MergedHead, error)
}

// NoteOn reads Costroid's note as UpsertComment finds it. It writes nothing.
func (g *GitLab) NoteOn(ctx context.Context, mergeRequest int, marker string) (Note, error) {
	_, note, err := g.noteOn(ctx, mergeRequest, marker)
	return note, err
}

// RewriteNote edits the sticky note in place, or writes the first one. It writes
// nothing for an empty body.
func (g *GitLab) RewriteNote(ctx context.Context, mergeRequest int, marker string, body func(Note) string) error {
	id, note, err := g.noteOn(ctx, mergeRequest, marker)
	if err != nil {
		return err
	}
	text := body(note)
	if text == "" {
		return nil
	}
	return g.writeNote(ctx, mergeRequest, id, text)
}

func (g *GitLab) noteOn(ctx context.Context, mergeRequest int, marker string) (int64, Note, error) {
	author, err := g.currentUser(ctx)
	if err != nil {
		return 0, Note{}, err
	}
	return g.findNote(ctx, mergeRequest, author, marker)
}

// PullsUpdatedSince lists the project's merge requests in every state from
// GitLab's list, which orders them by their last change.
func (g *GitLab) PullsUpdatedSince(ctx context.Context, since time.Time, limit int) ([]UpdatedPull, bool, error) {
	var pulls []UpdatedPull
	for page := 1; len(pulls) < limit; page++ {
		var answer []gitLabMergeRequest
		query := url.Values{
			"scope": {"all"}, "state": {"all"}, "order_by": {"updated_at"}, "sort": {"desc"},
			"per_page": {strconv.Itoa(pullsPerPage)}, "page": {strconv.Itoa(page)},
		}
		if !since.IsZero() {
			query.Set("updated_after", since.UTC().Format(time.RFC3339))
		}
		if err := g.do(ctx, http.MethodGet, g.projectPath("/merge_requests?"+query.Encode()), nil, &answer); err != nil {
			return nil, false, err
		}
		for _, request := range answer {
			if request.IID <= 0 || request.UpdatedAt.IsZero() {
				return nil, false, errors.New("scm: the list of merge requests names one with no number or no last change")
			}
			// A merge request that changes between two pages is on both.
			if !slices.ContainsFunc(pulls, func(pull UpdatedPull) bool { return pull.Number == request.IID }) {
				pulls = append(pulls, UpdatedPull{Number: request.IID, UpdatedAt: request.UpdatedAt.UTC()})
			}
		}
		if len(answer) < pullsPerPage {
			return pulls[:min(len(pulls), limit)], len(pulls) > limit, nil
		}
	}
	return pulls[:max(limit, 0)], true, nil
}

// MergedInto lists the merge requests merged into branch from one answer: the
// 100 merged ones into branch that changed last. It keeps the latest merges and
// skips none, as the method of GitHub does.
func (g *GitLab) MergedInto(ctx context.Context, branch string, limit int) ([]MergedHead, error) {
	if branch == "" {
		return nil, errors.New("scm: a list of merged merge requests needs a branch")
	}
	var answer []gitLabMergeRequest
	query := url.Values{
		"scope": {"all"}, "state": {"merged"}, "target_branch": {branch}, "order_by": {"updated_at"}, "sort": {"desc"},
		"per_page": {strconv.Itoa(pullsPerPage)}, "page": {"1"},
	}
	if err := g.do(ctx, http.MethodGet, g.projectPath("/merge_requests?"+query.Encode()), nil, &answer); err != nil {
		return nil, err
	}
	var after time.Time
	if len(answer) >= pullsPerPage {
		after = slices.MinFunc(answer, func(a, b gitLabMergeRequest) int { return a.UpdatedAt.Compare(b.UpdatedAt) }).UpdatedAt
	}
	var merged []MergedHead
	for _, request := range answer {
		if request.IID <= 0 || request.TargetBranch != branch || !vcs.IsCommit(request.SHA) {
			return nil, fmt.Errorf("scm: the list of merge requests merged into %s names merge request %d with another target or no head commit", branch, request.IID)
		}
		if request.MergedAt != nil && request.MergedAt.After(after) {
			merged = append(merged, MergedHead{Number: request.IID, HeadSHA: request.SHA, MergedAt: request.MergedAt.UTC()})
		}
	}
	slices.SortStableFunc(merged, func(a, b MergedHead) int { return b.MergedAt.Compare(a.MergedAt) })
	return merged[:min(len(merged), max(limit, 0))], nil
}

// opens reports a note a person or a token wrote that opens with marker.
func (n gitLabNote) opens(marker string) bool {
	return !n.System && strings.HasPrefix(n.Body, marker)
}
