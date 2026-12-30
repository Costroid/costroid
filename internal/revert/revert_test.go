package revert

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/scm"
)

func at(day int) time.Time { return time.Date(2026, 12, day, 9, 0, 0, 0, time.UTC) }

// sha is a commit that stands for a letter.
func sha(letter string) string { return strings.Repeat(letter, 40) }

// pull is a pull request of the fake host.
type pull struct {
	merged  time.Time
	as      string
	commits []scm.PullCommit
	files   []scm.PullFile
}

func files(names ...string) []scm.PullFile {
	var listed []scm.PullFile
	for _, name := range names {
		listed = append(listed, scm.PullFile{Name: name})
	}
	return listed
}

func commits(letters ...string) []scm.PullCommit {
	var listed []scm.PullCommit
	for _, letter := range letters {
		listed = append(listed, scm.PullCommit{SHA: sha(letter), Message: "Work"})
	}
	return listed
}

// gitHub is a host that lists commits and files. landed are the commits a
// merge by rebase put on the branch, by the pull request, the last aside.
type gitHub struct {
	pulls  map[int]pull
	landed map[int][]string
	fails  string
	calls  []string
}

func (h *gitHub) asked(what string, number int) error {
	h.calls = append(h.calls, fmt.Sprintf("%s %d", what, number))
	if h.fails == what {
		return errors.New("the host is away")
	}
	return nil
}

func (h *gitHub) MergedPull(_ context.Context, number int) (scm.MergedPull, bool, error) {
	held, found := h.pulls[number]
	return scm.MergedPull{Number: number, MergedAt: held.merged, MergeCommitSHA: held.as}, found && !held.merged.IsZero(), h.asked("pull", number)
}

func (h *gitHub) PullsWith(_ context.Context, commit string) ([]scm.MergedPull, error) {
	var listed []scm.MergedPull
	for number, held := range h.pulls {
		own := slices.ContainsFunc(held.commits, func(c scm.PullCommit) bool { return c.SHA == commit })
		if own || held.as == commit || slices.Contains(h.landed[number], commit) {
			listed = append(listed, scm.MergedPull{Number: number, MergedAt: held.merged, MergeCommitSHA: held.as})
		}
	}
	return listed, h.asked("with", 0)
}

func (h *gitHub) Messages(_ context.Context, by scm.ChangedPull) ([]string, error) {
	var messages []string
	for _, commit := range h.pulls[by.Number].commits {
		messages = append(messages, commit.Message)
	}
	return messages, h.asked("messages", by.Number)
}

func (h *gitHub) PullCommitAuthors(_ context.Context, number int) ([]scm.PullCommit, bool, error) {
	return h.pulls[number].commits, false, h.asked("commits", number)
}

func (h *gitHub) PullFiles(_ context.Context, number int) ([]scm.PullFile, error) {
	return h.pulls[number].files, h.asked("files", number)
}

// host holds: 10, a squash of two commits in four files; 11, merged by a
// merge commit with commits of its own and a merge of its base; 12, a rebase
// of two commits; 13, open; 14, which merged after the reverting ones.
func host() *gitHub {
	merge := scm.PullCommit{SHA: sha("5"), Message: "Merge branch 'main'", Merge: true}
	return &gitHub{
		pulls: map[int]pull{
			10: {merged: at(1), as: sha("a"), commits: commits("1", "2"), files: files("a", "b", "c", "d")},
			11: {merged: at(2), as: sha("b"), commits: append(commits("3", "4"), merge), files: files("a")},
			12: {merged: at(3), as: sha("d"), commits: commits("6", "7"), files: files("a", "b")},
			13: {files: files("a")},
			14: {merged: at(9), as: sha("e"), commits: commits("8"), files: files("a")},
			20: {merged: at(5), as: sha("f"), files: files("a", "b")},
		},
		landed: map[int][]string{12: {sha("c")}},
	}
}

func git(letter string) string { return "This reverts commit " + sha(letter) + ".\n" }

// TestARevertLeadsToTheWholeOfAMergedPullRequest holds each way a pull
// request is named, and each check that takes a revert away.
func TestARevertLeadsToTheWholeOfAMergedPullRequest(t *testing.T) {
	renamed := func(h *gitHub) {
		held := h.pulls[20]
		held.files = []scm.PullFile{{Name: "new/a", Previous: "a"}, {Name: "b"}}
		h.pulls[20] = held
	}
	for _, c := range []struct {
		name, title, body string
		change            func(*gitHub)
		want              []Revert
		left              []Left
	}{
		{"by its number", "Undo", "Reverts #10", nil, []Revert{{10, InDescription}}, nil},
		{"by the commit of a squash", "Undo", git("a"), nil, []Revert{{10, InDescription}}, nil},
		{"by the merge commit", "Undo", git("b"), nil, []Revert{{11, InDescription}}, nil},
		{"by each commit, a merge of its base aside", "Undo", git("4") + git("3"), nil, []Revert{{11, InDescription}}, nil},
		{"by the merge commit and one of its commits", "Undo", git("b") + git("3"), nil, []Revert{{11, InDescription}}, nil},
		{"by one of two commits", "Undo", git("3"), nil, nil, []Left{{PullRequest: 11, Part: 1, Of: 2}}},
		{"by both landed commits of a rebase", "Undo", git("d") + git("c"), nil, []Revert{{12, InDescription}}, nil},
		{"by the first landed commit of a rebase", "Undo", git("c"), nil, nil, []Left{{PullRequest: 12, Part: 1, Of: 2}}},
		{"by its number and its commit", "Undo", "Reverts #10\n" + git("a"), nil, []Revert{{10, InDescription}}, nil},
		{"three, the highest number first", "Undo", "Reverts #10\nReverts #12\nReverts #11", nil, []Revert{{12, InDescription}, {11, InDescription}, {10, InDescription}}, nil},
		{"one that is open", "Undo", "Reverts #13", nil, nil, nil},
		{"one that merged later", "Undo", "Reverts #14", nil, nil, nil},
		{"itself", "Undo", "Reverts #20", nil, nil, nil},
		{"one that is not there", "Undo", "Reverts #99", nil, nil, nil},
		{"a commit of nothing merged", "Undo", git("9"), nil, nil, nil},
		{"none, by a title of git's", `Revert "Work"`, "It broke.", nil, nil, nil},
		{"by the message of a commit", `Revert "Work"`, "It broke.", func(h *gitHub) {
			held := h.pulls[20]
			held.commits = []scm.PullCommit{{SHA: sha("0"), Message: "Revert \"Work\"\n\n" + git("a")}}
			h.pulls[20] = held
		}, []Revert{{10, InCommit}}, nil},
		{"by the message of a commit, under another title", "Undo", "It broke.", func(h *gitHub) {
			held := h.pulls[20]
			held.commits = []scm.PullCommit{{SHA: sha("0"), Message: git("a")}}
			h.pulls[20] = held
		}, nil, nil},
		{"with exactly half of its files", "Undo", "Reverts #10", nil, []Revert{{10, InDescription}}, nil},
		{"with less than half of its files", "Undo", "Reverts #10", func(h *gitHub) {
			held := h.pulls[20]
			held.files = files("a", "z")
			h.pulls[20] = held
		}, nil, []Left{{PullRequest: 10, Part: 1, Of: 4, Files: true}}},
		{"with a file under its older name", "Undo", "Reverts #12", renamed, []Revert{{12, InDescription}}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			held := host()
			if c.change != nil {
				c.change(held)
			}
			got, err := NewReader(held, "github.com/example/widgets", false).Of(context.Background(), scm.ChangedPull{Number: 20, Title: c.title, Body: c.body, MergedAt: at(5)})
			if err != nil || !slices.Equal(got.Reverts, c.want) || !slices.Equal(got.Left, c.left) || got.Over != 0 || len(got.Pulls) != len(c.want) {
				t.Errorf("read %+v, %v", got, err)
			}
		})
	}
}

// TestAPullRequestThatNamesNothingAsksNothing holds the cost of a pull
// request that reverts none: no question to the host.
func TestAPullRequestThatNamesNothingAsksNothing(t *testing.T) {
	held := host()
	reader := NewReader(held, "github.com/example/widgets", false)
	if got, err := reader.Of(context.Background(), scm.ChangedPull{Number: 20, Title: "Add a table", Body: "Closes #4", MergedAt: at(5)}); err != nil || len(got.Reverts) > 0 || len(held.calls) > 0 || reader.Asked() != 0 {
		t.Errorf("read %+v, %v, after %q", got, err, held.calls)
	}
	reader.Of(context.Background(), scm.ChangedPull{Number: 20, Body: "Reverts #10\nReverts #12\n" + git("b"), MergedAt: at(5)})
	if reader.Asked() != len(held.calls) || reader.Asked() != 7 {
		t.Errorf("it counts %d questions of %q", reader.Asked(), held.calls)
	}
}

// TestAHostThatDoesNotAnswerIsNoRevert holds that nothing is read from half
// of what the host was asked.
func TestAHostThatDoesNotAnswerIsNoRevert(t *testing.T) {
	for _, fails := range []string{"pull", "with", "messages", "commits", "files"} {
		held := host()
		held.fails = fails
		body := "Reverts #10\n" + git("3")
		if fails == "messages" {
			body = ""
		}
		got, err := NewReader(held, "github.com/example/widgets", false).Of(context.Background(), scm.ChangedPull{Number: 20, Title: "Revert", Body: body, MergedAt: at(5)})
		if err == nil || len(got.Reverts) > 0 {
			t.Errorf("%s: read %+v", fails, got)
		}
	}
}

// TestOnePullRequestStatesTwentyAtMost keeps the highest numbers.
func TestOnePullRequestStatesTwentyAtMost(t *testing.T) {
	held, body := host(), ""
	for number := 101; number <= 123; number++ {
		held.pulls[number] = pull{merged: at(1), as: sha("a")}
		body += fmt.Sprintf("Reverts #%d\n", number)
	}
	got, err := NewReader(held, "github.com/example/widgets", false).Of(context.Background(), scm.ChangedPull{Number: 200, Body: body, MergedAt: at(5)})
	if err != nil || len(got.Reverts) != Max || got.Reverts[0].PullRequest != 123 || got.Reverts[Max-1].PullRequest != 104 || got.Over != 3 {
		t.Errorf("read %+v, %v", got, err)
	}
}

// plain is a host that lists neither commits nor files.
type plain struct{ Host }

// TestAHostThatListsNoFilesChecksNone takes the pull requests such a host
// names as whole.
func TestAHostThatListsNoFilesChecksNone(t *testing.T) {
	held := host()
	got, err := NewReader(plain{held}, "gitlab.com/example/tools/widgets", true).Of(context.Background(), scm.ChangedPull{Number: 20, Body: "This reverts merge request example/tools/widgets!10", MergedAt: at(5)})
	if err != nil || !slices.Equal(got.Reverts, []Revert{{10, InDescription}}) || !slices.Equal(held.calls, []string{"pull 10"}) {
		t.Errorf("read %+v, %v, after %q", got, err, held.calls)
	}
}

// TestARevertOfARevertIsKnownByItsOwnWord holds the one question States asks,
// and only of a title that says what the description does not.
func TestARevertOfARevertIsKnownByItsOwnWord(t *testing.T) {
	for _, c := range []struct {
		name, title, body string
		want              bool
		calls             int
	}{
		{"by its description", `Revert "Add a table"`, "Reverts #12", true, 0},
		{"by a commit", `Revert "Add a table"`, "", true, 1},
		{"with a title alone", "Reverting is easier now", "", false, 0},
		{"with neither", "Add a table", "Closes #4", false, 0},
	} {
		held := host()
		held.pulls[11] = pull{commits: []scm.PullCommit{{SHA: sha("3"), Message: git("a")}}}
		got, err := NewReader(held, "github.com/example/widgets", false).States(context.Background(), scm.MergedPull{Number: 11, Title: c.title, Body: c.body})
		if err != nil || got != c.want || len(held.calls) != c.calls {
			t.Errorf("%s: %v, %v, after %q", c.name, got, err, held.calls)
		}
	}
}
