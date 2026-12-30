package scm_test

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

// TestLineCommentsAreTheTokensOwn lists comments past one page: another
// account's with the marker and the token's own without it are not among them,
// and one whose lines a push took out has none.
func TestLineCommentsAreTheTokensOwn(t *testing.T) {
	stub := scmtest.New(t)
	for range 100 {
		stub.LineComments = append(stub.LineComments, scmtest.LineComment{ID: 1, Login: "someone", Path: "main.tf", Line: 1, Body: walkMarker})
	}
	own := "github-actions[bot]"
	stub.LineComments = append(stub.LineComments,
		scmtest.LineComment{ID: 2, Login: own, Path: "main.tf", Line: 1, Body: "another text"},
		scmtest.LineComment{ID: 3, Login: own, Path: "main.tf", StartLine: 4, Line: 6, Body: walkMarker + " a"},
		scmtest.LineComment{ID: 4, Login: own, Path: "main.tf", Line: 7, Body: walkMarker + " b"},
		scmtest.LineComment{ID: 5, Login: own, Path: "main.tf", Body: walkMarker + " c"})
	stub.Reviews = []scmtest.Review{{Login: "someone", Body: walkMarker}, {Login: own, Body: "another text"}, {Login: own, Body: walkMarker + " a"}}
	host := adapter(t, stub)
	got, err := host.LineComments(context.Background(), 7, walkMarker)
	want := []scm.LineComment{
		{ID: 3, Path: "main.tf", Lines: scm.LineRange{From: 4, To: 6}, Body: walkMarker + " a"},
		{ID: 4, Path: "main.tf", Lines: scm.LineRange{From: 7, To: 7}, Body: walkMarker + " b"},
		{ID: 5, Path: "main.tf", Body: walkMarker + " c"},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%+v, %v", got, err)
	}
	reviews, err := host.OwnReviews(context.Background(), 7, walkMarker)
	if err != nil || !reflect.DeepEqual(reviews, []string{walkMarker + " a"}) {
		t.Errorf("%q, %v", reviews, err)
	}
}

// TestShownLinesAreTheHeadsOwn reads each part of a change, one that only takes
// lines away, and a file whose change is too large to show.
func TestShownLinesAreTheHeadsOwn(t *testing.T) {
	stub := scmtest.New(t)
	for range 100 {
		stub.Changed = append(stub.Changed, scmtest.ChangedFile{Name: "a.txt", Patch: "@@ -1 +1 @@\n-a\n+b"})
	}
	stub.Changed = append(stub.Changed,
		scmtest.ChangedFile{Name: "main.tf", Patch: "@@ -1,3 +1,4 @@ resource\n a\n+@@ -9,9 +9,9 @@\n@@ -20 +21 @@\n-a\n+b\n@@ -30,2 +30,0 @@\n-a"},
		scmtest.ChangedFile{Name: "large.tf"})
	shown, err := adapter(t, stub).ShownLines(context.Background(), 7, []string{"main.tf", "large.tf", "other.tf"})
	want := map[string][]scm.LineRange{"main.tf": {{From: 1, To: 4}, {From: 21, To: 21}}}
	if err != nil || !reflect.DeepEqual(shown, want) {
		t.Errorf("%+v, %v", shown, err)
	}
}

// TestAReviewIsTakenWholeOrNotAtAll posts comments on one line and on several,
// edits one, and posts one on a line the change does not show.
func TestAReviewIsTakenWholeOrNotAtAll(t *testing.T) {
	stub := scmtest.New(t)
	stub.Head = sampleSHA
	stub.Changed = []scmtest.ChangedFile{{Name: "main.tf", Patch: "@@ -1,3 +1,4 @@"}}
	host := adapter(t, stub)
	on := func(from, to int) scm.LineComment {
		return scm.LineComment{Path: "main.tf", Lines: scm.LineRange{From: from, To: to}, Body: "body"}
	}
	if err := host.PostReview(context.Background(), 7, sampleSHA, "review", []scm.LineComment{on(1, 1), on(2, 4)}); err != nil {
		t.Fatal(err)
	}
	if err := host.EditLineComment(context.Background(), stub.LineComments[1].ID, "newer"); err != nil {
		t.Fatal(err)
	}
	if got := stub.LineComments; len(got) != 2 || got[0].StartLine != 0 || got[1].StartLine != 2 || got[1].Line != 4 || got[1].Body != "newer" {
		t.Errorf("%+v", got)
	}
	if err := host.PostReview(context.Background(), 7, sampleSHA, "review", []scm.LineComment{on(1, 1), on(4, 5)}); err == nil || len(stub.LineComments) != 2 {
		t.Errorf("%v, and %d comments", err, len(stub.LineComments))
	}
	stub.Fail["GET /pulls"] = http.StatusBadGateway
	if _, err := host.ShownLines(context.Background(), 7, []string{"main.tf"}); err == nil || !strings.Contains(err.Error(), "502") {
		t.Errorf("a refused list: %v", err)
	}
}
