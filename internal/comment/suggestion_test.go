package comment

import (
	"slices"
	"strings"
	"testing"
)

// TestTheReviewOfSuggestionsSaysThatTheyAreOptional writes the review of one
// setting and of two. Each names its settings in the hidden line that a later
// report reads.
func TestTheReviewOfSuggestionsSaysThatTheyAreOptional(t *testing.T) {
	one, two := strings.Repeat("a", 16), strings.Repeat("b", 16)
	for want, settings := range map[string][]string{
		"Costroid has a suggestion for a setting that costs less. It is optional, and the check's verdict does not depend on it. Where the branch asks for resolved conversations, accept or resolve it before you merge. `comment.suggestions: false` in `costroid.yml` turns these off.\n":                {one},
		"Costroid has 2 suggestions for settings that cost less. They are optional, and the check's verdict does not depend on them. Where the branch asks for resolved conversations, accept or resolve each one before you merge. `comment.suggestions: false` in `costroid.yml` turns these off.\n": {one, two},
	} {
		got := Suggested(settings)
		if mark, text, _ := strings.Cut(got, "\n"); text != want || !strings.HasPrefix(mark, SuggestedMarker) {
			t.Errorf("the review of %d settings reads\n%s\nwant\n%s", len(settings), got, want)
		}
		if named := ReadSuggested(got); !slices.Equal(named, settings) {
			t.Errorf("the review names %q, want %q", named, settings)
		}
	}
}
