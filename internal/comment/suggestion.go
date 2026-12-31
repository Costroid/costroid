package comment

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Costroid/costroid/internal/opportunity"
)

// MaxSuggestions bounds the suggestions one pull request ever gets.
const MaxSuggestions = maxCheaperSettings

// SuggestionMark opens a comment that offers a cheaper setting as a suggestion.
// It names what the suggestion is of by digests alone, so that no text of a plan
// or of a file is in it.
type SuggestionMark struct {
	// Directory is the plan's, Setting the block and the rule, and File the text
	// of the file the suggestion was made for, each the first digits of a
	// SHA-256.
	Directory, Setting, File string
}

const (
	// SuggestionMarker starts the first line of each such comment, and
	// SuggestedMarker that of the review that posts them, which names their
	// settings and stands after a person deletes the comments.
	SuggestionMarker = "<!-- costroid:suggestion "
	SuggestedMarker  = "<!-- costroid:suggested "
)

var (
	suggestionMark = regexp.MustCompile(`^<!-- costroid:suggestion ([0-9a-f]{16}) ([0-9a-f]{16}) ([0-9a-f]{16}) -->\n`)
	suggestedMark  = regexp.MustCompile(`^<!-- costroid:suggested ((?:[0-9a-f]{16} )+)-->\n`)
)

func (m SuggestionMark) line() string {
	return fmt.Sprintf("%s%s %s %s -->\n", SuggestionMarker, m.Directory, m.Setting, m.File)
}

// ReadSuggestionMark reads the mark of a comment.
func ReadSuggestionMark(body string) (SuggestionMark, bool) {
	found := suggestionMark.FindStringSubmatch(body)
	if found == nil {
		return SuggestionMark{}, false
	}
	return SuggestionMark{Directory: found[1], Setting: found[2], File: found[3]}, true
}

// ReadSuggested reads the settings that a review of suggestions names.
func ReadSuggested(body string) []string {
	found := suggestedMark.FindStringSubmatch(body)
	if found == nil {
		return nil
	}
	return strings.Fields(found[1])
}

// Suggestion is the comment that offers the entry's settings as lines to put in
// the place of the ones it stands on. Nothing in it but those lines is of the
// plan or of the file, and none of them holds a fence.
func Suggestion(mark SuggestionMark, entry opportunity.CheaperEntry, lines []string) string {
	words, change := entry.Words, entry.Change
	who := ""
	if entry.Instances > 1 {
		who = fmt.Sprintf("For the %d resources of this block together, ", entry.Instances)
	}
	text := fmt.Sprintf("%s%s costs %s a month less at list price. %s ([page](%s)).",
		who, cheaperSettings(entry), Cents(change.Currency, change.ListCostDecrease), strings.TrimSuffix(words.Keeps, "."), entry.Page)
	if entry.AlreadyRuns {
		text += " " + words.Does
	}
	return mark.line() + text + onQuality(change.Quality) + "\n\n```suggestion\n" + strings.Join(lines, "\n") + "\n```\n"
}

// Suggested is the text of the review that posts the suggestions of settings.
func Suggested(settings []string) string {
	text := "Costroid has a suggestion for a setting that costs less. It is optional, and the check's verdict does not depend on it. Where the branch asks for resolved conversations, accept or resolve it before you merge."
	if len(settings) > 1 {
		text = fmt.Sprintf("Costroid has %d suggestions for settings that cost less. They are optional, and the check's verdict does not depend on them. Where the branch asks for resolved conversations, accept or resolve each one before you merge.", len(settings))
	}
	return SuggestedMarker + strings.Join(settings, " ") + " -->\n" + text + " `comment.suggestions: false` in `costroid.yml` turns these off.\n"
}

// Withdrawn is what a suggestion says once it must not be accepted.
func Withdrawn(mark SuggestionMark) string {
	return mark.line() + "Costroid took this suggestion back. The setting has changed, or the suggestion no longer fits this pull request.\n"
}
