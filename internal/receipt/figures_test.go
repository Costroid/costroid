package receipt

import (
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/adapter/claudecode"
	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/focus"
)

// TestASessionsRequestsAreSummedByClass sums two requests of one session and
// one model, the later one read first. Each class has figures of its own, so a
// sum that takes one class for another shows.
func TestASessionsRequestsAreSummedByClass(t *testing.T) {
	made := func(day int, tokens adapter.Tokens, input, searches int64, assumed focus.TokenClass) claudecode.LocalRequest {
		return claudecode.LocalRequest{
			Request: adapter.Request{
				Model: "claude-sonnet-5", ServiceTier: catalog.TierStandard, Region: catalog.RegionGlobal, Start: time.Date(2026, 11, day, 9, 0, 0, 0, time.UTC),
				Tokens: tokens, ContextInputTokens: input, WebSearches: searches, AssumedWrite: assumed,
			},
			Session: sessionA, Version: "2.1.319", Branch: branch, Dir: "/work/app/cmd",
		}
	}
	found := claudecode.LocalSessions{Unread: 2, Requests: []claudecode.LocalRequest{
		made(12, adapter.Tokens{InputUncached: 1, CacheRead: 20, CacheWrite5m: 300, CacheWrite1h: 4000, Output: 50000}, 4321, 1, focus.CacheWrite5m),
		made(10, adapter.Tokens{InputUncached: 5, CacheRead: 60, CacheWrite5m: 700, CacheWrite1h: 8000, Output: 90000}, 8765, 2, ""),
	}}
	for _, change := range []func(*claudecode.LocalRequest){
		func(r *claudecode.LocalRequest) { r.Start = time.Time{} },
		func(r *claudecode.LocalRequest) { r.Start = today.AddDate(0, 0, 1) },
		func(r *claudecode.LocalRequest) { r.Session = "" },
		func(r *claudecode.LocalRequest) { r.Version = "" },
		func(r *claudecode.LocalRequest) { r.Dir = "" },
		func(r *claudecode.LocalRequest) { r.Dir = "/work/app2" },
	} {
		left := made(11, adapter.Tokens{InputUncached: 1_000_000}, 1_000_000, 100, "")
		change(&left)
		found.Requests = append(found.Requests, left)
	}
	stated, tally, err := Collect(found, Scope{Branch: branch, Head: head, Roots: []string{"/work/app/"}, Now: today})
	if err != nil {
		t.Fatal(err)
	}
	want := tally
	want.Counted, want.WebSearches, want.Untimed, want.Unnamed, want.Outside = 2, 3, 2, 2, 2
	want.Elsewhere, want.NoBranch, want.Earlier, want.SessionsOmitted = 0, 0, 0, 0
	if tally != want {
		t.Errorf("the tally is %+v, want %+v", tally, want)
	}
	if want := (LeftOut{SessionsUnread: 2, RequestsWithoutTime: 2, RequestsUnnamed: 2, WebSearches: 3}); *stated.LeftOut != want {
		t.Errorf("the receipt leaves out %+v, want %+v", *stated.LeftOut, want)
	}
	if len(stated.Sessions) != 1 {
		t.Fatalf("%d entries: %+v", len(stated.Sessions), stated.Sessions)
	}
	got := stated.Sessions[0]
	if want := (Tokens{InputUncached: "6", CacheRead: "80", CacheWrite5m: "1000", CacheWrite1h: "12000", Output: "140000"}); got.Tokens != want {
		t.Errorf("the tokens are %+v, want %+v", got.Tokens, want)
	}
	if got.Requests != 2 || got.LargestInput != "8765" || got.FirstDay != "2026-11-10" || got.LastDay != "2026-11-12" || len(got.AssumedTTL) != 1 || got.AssumedTTL[0] != "5m" ||
		got.ServiceTier == nil || *got.ServiceTier != catalog.TierStandard || got.Region != nil {
		t.Errorf("the entry is %+v", got)
	}
}

// TestASumStopsShortOfWhatAReceiptStates sums output up to the largest count a
// receipt states, and refuses one token more and a count below zero.
func TestASumStopsShortOfWhatAReceiptStates(t *testing.T) {
	sum := func(counts ...int64) (Receipt, error) {
		var found claudecode.LocalSessions
		for _, count := range counts {
			found.Requests = append(found.Requests, claudecode.LocalRequest{
				Request: adapter.Request{Model: "claude-sonnet-5", Start: today, Tokens: adapter.Tokens{Output: count}},
				Session: sessionA, Version: "2.1.319", Branch: branch, Dir: "/work/app",
			})
		}
		stated, _, err := Collect(found, Scope{Branch: branch, Head: head, Roots: []string{"/work/app"}, Now: today})
		return stated, err
	}
	if stated, err := sum(999_999_999_999_998, 1); err != nil || stated.Sessions[0].Tokens.Output != "999999999999999" {
		t.Errorf("up to the largest count: %+v, %v", stated.Sessions, err)
	}
	if stated, err := sum(999_999_999_999_998, 2); err == nil {
		t.Errorf("past the largest count: %+v", stated.Sessions)
	}
	if stated, err := sum(-1); err == nil {
		t.Errorf("below zero: %+v", stated.Sessions)
	}
}
