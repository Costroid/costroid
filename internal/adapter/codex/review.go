package codex

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
)

// reviewerSource is the session_meta thread_source of the thread that answers
// another's approval requests, where approvals_reviewer is auto_review. Codex
// keeps one such thread for a run and writes its rollout file. A review that
// starts while that thread is busy runs in a thread with no file. Codex
// 0.180.0 also names every review's response in the file of the thread that
// asked, as a raw_response_completed event with a guardian object. 0.164.0
// does not.
const reviewerSource = `"guardian_review"`

const reviewsUnseenWarning = "Codex's reviewer answered approval requests of this run, and this version of Codex writes no record of a review that starts while another runs: such a review is not counted"

const reviewsLeftOutWarning = "Codex's reviewer answered approval requests of this run, and the rows hold the totals of Codex's stream, which names no review: what the reviews cost is not counted"

// applyReview takes a review's response from the file of the thread that asked
// for it. The event is no part of the thread's own running total. It states
// when the response ended and not when it was asked for, so the request has no
// length. The reviewer asks for the thread's own service tier.
func (l *rolloutLog) applyReview(message eventMessage, at time.Time, asked asked) {
	var review *struct {
		Model string `json:"model"`
	}
	if json.Unmarshal(message.Review, &review) != nil || review == nil {
		return
	}
	var id string
	var used *usage
	if json.Unmarshal(message.ResponseID, &id) != nil || id == "" || json.Unmarshal(message.Usage, &used) != nil {
		l.refuse("an approval review's response could not be read")
		return
	}
	if used == nil {
		return
	}
	tokens, err := used.tokens()
	if err != nil {
		l.refuse("an approval review's usage does not add up")
		return
	}
	request := l.request(usageRecord{Model: review.Model, ResponseID: id, Usage: *used}, tokens, at, asked)
	request.Start = at
	l.reviews = append(l.reviews, request)
}

// withReviews are the requests the files settled and the reviews they name,
// each response once. A review the reviewer's own file holds is among them
// already. A subagent that starts with its parent's history can repeat the
// parent's responses in its own file, under the same ids and with the same
// tokens. Within one file the running total moved by each request, so none of
// its own is a repeat, even where a gateway gives every response one id.
func withReviews(logs []*rolloutLog) []adapter.Request {
	type response struct {
		id     string
		tokens adapter.Tokens
	}
	var all []adapter.Request
	settled, named := map[response]bool{}, map[string]bool{}
	for _, log := range logs {
		before := len(all)
		for _, request := range log.requests {
			if !settled[response{request.ID, request.Tokens}] {
				all = append(all, request)
			}
		}
		for _, request := range all[before:] {
			settled[response{request.ID, request.Tokens}], named[request.ID] = true, true
		}
	}
	for _, log := range logs {
		for _, review := range log.reviews {
			if !named[review.ID] {
				named[review.ID] = true
				all = append(all, review)
			}
		}
	}
	return all
}

// reviewsUnseen reports whether a reviewer worked and no file names a review.
func reviewsUnseen(logs []*rolloutLog) bool {
	var worked bool
	for _, log := range logs {
		if len(log.reviews) > 0 {
			return false
		}
		worked = worked || log.reviewer && len(log.requests) > 0
	}
	return worked
}

// reviewedSince reports whether a file holds a review that ended after start.
// An earlier one in a resumed thread's file is of another run.
func reviewedSince(logs []*rolloutLog, start time.Time) bool {
	after := func(request adapter.Request) bool { return !request.End.Before(start) }
	return slices.ContainsFunc(logs, func(log *rolloutLog) bool {
		return slices.ContainsFunc(log.reviews, after) || log.reviewer && slices.ContainsFunc(log.requests, after)
	})
}
