package scm_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

const notesMarker = "<!-- costroid:comment -->"

// TestTheNoteOfThisTokensUserIsRead reads the note of the token's own user, says
// when another user's stands before it, and asks who the user is once.
func TestTheNoteOfThisTokensUserIsRead(t *testing.T) {
	stub := scmtest.NewGitLab(t)
	host := gitLabAdapter(t, stub)
	stub.Notes = []scmtest.Note{
		{ID: 1, AuthorID: 5, Body: notesMarker + "\nold", Request: 11, UpdatedAt: minute(1)},
		{ID: 2, AuthorID: stub.UserID, Body: "a person quotes " + notesMarker, Request: 11, UpdatedAt: minute(2)},
		{ID: 3, AuthorID: stub.UserID, Body: notesMarker + "\nnew", Request: 11, UpdatedAt: minute(3)},
		{ID: 4, AuthorID: 5, Body: notesMarker + "\nanother", Request: 12, UpdatedAt: minute(4)},
		{ID: 5, AuthorID: stub.UserID, Body: notesMarker, System: true, Request: 12, UpdatedAt: minute(5)},
	}
	note, err := host.NoteOn(context.Background(), 11, notesMarker)
	if err != nil || !note.Found || note.Body != notesMarker+"\nnew" || !note.UpdatedAt.Equal(minute(3)) || !note.OthersUpdatedAt.Equal(minute(1)) || note.ReadAt.IsZero() {
		t.Errorf("the note of merge request 11 is %+v, %v", note, err)
	}
	note, err = host.NoteOn(context.Background(), 12, notesMarker)
	if err != nil || note.Found || !note.OthersUpdatedAt.Equal(minute(4)) {
		t.Errorf("the note of merge request 12 is %+v, %v", note, err)
	}
	if asked := slices.DeleteFunc(slices.Clone(stub.Requests), func(line string) bool { return !strings.HasSuffix(line, "/user") }); len(asked) != 1 {
		t.Errorf("the token's user was asked for %d times", len(asked))
	}
}

func TestANoteIsRewrittenFromWhatItHolds(t *testing.T) {
	stub := scmtest.NewGitLab(t)
	host := gitLabAdapter(t, stub)
	for _, want := range []string{notesMarker + "+", notesMarker + "++"} {
		err := host.RewriteNote(context.Background(), 11, notesMarker, func(note scm.Note) string {
			if !note.Found {
				return notesMarker + "+"
			}
			return note.Body + "+"
		})
		if err != nil || len(stub.Notes) != 1 || stub.Notes[0].Body != want {
			t.Fatalf("the notes are %+v, %v, want one that reads %q", stub.Notes, err, want)
		}
	}
	stub.Fail["GET /notes"] = 502
	if err := host.RewriteNote(context.Background(), 11, notesMarker, func(scm.Note) string { return "" }); err == nil || len(stub.Notes) != 1 {
		t.Errorf("a note that could not be read was written: %v", err)
	}
}

// TestGitLabListsTheMergeRequestsThatChanged reads two pages, the latest change
// first, whatever their state, and says when it left some out.
func TestGitLabListsTheMergeRequestsThatChanged(t *testing.T) {
	stub := scmtest.NewGitLab(t)
	for number := 1; number <= 130; number++ {
		stub.Merges = append(stub.Merges, scmtest.MergeRequest{Number: number, State: []string{"opened", "merged", "closed"}[number%3], Head: sampleSHA, UpdatedAt: minute(number)})
	}
	host := gitLabAdapter(t, stub)
	for _, test := range []struct {
		since         time.Time
		limit, listed int
		more          bool
	}{
		{time.Time{}, 200, 130, false},
		{time.Time{}, 100, 100, true},
		{minute(121), 100, 10, false},
		{minute(200), 100, 0, false},
	} {
		pulls, more, err := host.PullsUpdatedSince(context.Background(), test.since, test.limit)
		if err != nil || len(pulls) != test.listed || more != test.more {
			t.Fatalf("since %v at most %d: %d merge requests, more %v, %v", test.since, test.limit, len(pulls), more, err)
		}
		for index, pull := range pulls {
			if pull.Number != 130-index || !pull.UpdatedAt.Equal(minute(130-index)) {
				t.Fatalf("entry %d is %+v", index, pull)
			}
		}
	}
}

func TestGitLabListsTheLatestMergesIntoTheBranch(t *testing.T) {
	stub := scmtest.NewGitLab(t)
	stub.Merges = []scmtest.MergeRequest{
		{Number: 1, State: "merged", Head: sampleSHA, UpdatedAt: minute(90), MergedAt: minute(10)},
		{Number: 2, State: "merged", Head: sampleSHA, MergedAt: minute(20)},
		{Number: 3, State: "closed", Head: sampleSHA, UpdatedAt: minute(30)},
		{Number: 4, State: "merged", Head: sampleSHA, MergedAt: minute(40), Target: "release"},
	}
	host := gitLabAdapter(t, stub)
	pulls, err := host.MergedInto(context.Background(), "main", 30)
	if got := numbersOf(pulls); err != nil || !slices.Equal(got, []int{2, 1}) {
		t.Errorf("merged %v, %v, want 2 and 1, the latest merge first", got, err)
	}
	if pulls, err = host.MergedInto(context.Background(), "main", 1); err != nil || len(pulls) != 1 || pulls[0].Number != 2 {
		t.Errorf("at most one: %+v, %v", pulls, err)
	}
	if _, err := host.MergedInto(context.Background(), "", 30); err == nil {
		t.Error("a list with no branch was read")
	}
	// Of a full page, a merge before the oldest change on it can hide others.
	stub.Merges = nil
	for number := 1; number <= 100; number++ {
		stub.Merges = append(stub.Merges, scmtest.MergeRequest{Number: number, State: "merged", Head: sampleSHA, UpdatedAt: minute(100 + number), MergedAt: minute(number * 2)})
	}
	pulls, err = host.MergedInto(context.Background(), "main", 100)
	if err != nil || len(pulls) != 50 || pulls[len(pulls)-1].Number != 51 {
		t.Errorf("a full page gives %d merges, %v", len(pulls), fmt.Sprint(err))
	}
}
