package comment

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/opportunity"
)

const (
	// maxCheaperSettings bounds the cheaper settings the comment states. The
	// machine block states up to 20.
	maxCheaperSettings = 3
	// leastCheaper is the smallest figure a month the comment states one for,
	// in the currency of the price list.
	leastCheaper = "1"
)

// NamedCheaper are the cheaper settings the comment names of those found: the
// first maxCheaperSettings, which take off the most, and none under
// leastCheaper.
func NamedCheaper(found *opportunity.CheaperFound) []opportunity.CheaperEntry {
	if found == nil {
		return nil
	}
	for n, entry := range found.Entries {
		if n == maxCheaperSettings || opportunity.CompareLess(entry.Change.ListCostDecrease, leastCheaper) < 0 {
			return found.Entries[:n]
		}
	}
	return found.Entries
}

// cheaperParagraphs say, a paragraph each, which settings cost less at list
// price for a resource the change touches. They are nothing without their
// figure, so a comment that withholds amounts has none.
func (i Input) cheaperParagraphs(shown bool) []string {
	if i.CheaperSettings == nil || !shown {
		return nil
	}
	var paragraphs []string
	several := i.severalProjects()
	for _, entry := range NamedCheaper(i.CheaperSettings) {
		paragraphs = append(paragraphs, capital(inProject(entry.Project, several)+cheaperParagraph(entry)))
	}
	if past := len(i.CheaperSettings.Entries) + i.CheaperSettings.EntriesOmitted - len(paragraphs); past > 0 && len(paragraphs) == maxCheaperSettings {
		paragraphs[len(paragraphs)-1] += fmt.Sprintf(" The machine block counts %d more like these.", past)
	}
	return paragraphs
}

// couldSuggest says, under the fold's ways to pay less, that costroid.yml can
// put some of them on their lines. It is empty where a report could put none.
func (i Input) couldSuggest(ways int) string {
	could := min(i.CouldSuggest, MaxSuggestions)
	if could == 0 || ways == 0 {
		return ""
	}
	which := fmt.Sprintf("%d of these", could)
	switch {
	case ways == 1:
		which = "this"
	case could == ways:
		which = "these"
	case could == 1:
		which = "one of these"
	}
	return fmt.Sprintf("`comment.suggestions: true` in `costroid.yml` puts %s on %s, to accept with a press ([page](https://docs.costroid.com/suggestions)).",
		which, plural(could, "its line", "their lines"))
}

// payLessSummary labels the fold with the ways to pay less: how many it names,
// and what the first setting would take off, which is the most. It is empty when
// there is none.
func (i Input) payLessSummary(ways int) string {
	if ways == 0 {
		return ""
	}
	label := fmt.Sprintf("%d %s to pay less", ways, plural(ways, "way", "ways"))
	if i.CheaperSettings == nil || len(i.CheaperSettings.Entries) == 0 {
		return label
	}
	first := i.CheaperSettings.Entries[0].Change
	if opportunity.CompareLess(first.ListCostDecrease, leastCheaper) < 0 {
		return label
	}
	by := ", by "
	if ways > 1 {
		by = ", the first by "
	}
	return label + by + Cents(first.Currency, first.ListCostDecrease) + " a month at list price"
}

func cheaperParagraph(entry opportunity.CheaperEntry) string {
	words, change := entry.Words, entry.Change
	resource, together := ofConstruct(entry.Address, entry.Construct), ""
	if entry.Instances > 1 {
		resource, together = fmt.Sprintf("%d of %s", entry.Instances, resource), " together"
	}
	if words.MadeFrom {
		resource, together = "the instances made from "+resource, " together"
	}
	less := fmt.Sprintf("would%s cost %s a month less at list price", together, Cents(change.Currency, change.ListCostDecrease))
	last := settingText(entry.Settings[len(entry.Settings)-1].To)
	until := ""
	if words.Support && entry.Until != nil {
		if end, err := time.Parse(focus.InstantLayout, *entry.Until); err == nil {
			until = fmt.Sprintf("standard support for %s ends on %s.", last, end.Add(-time.Second).Format(time.DateOnly))
		}
	}
	upgrade := entry.AlreadyRuns && words.Now != ""
	var text string
	if upgrade {
		text = fmt.Sprintf("%s %s. %s %s %s. It is an upgrade to plan and test", resource, words.Now, words.Product, last, less)
		if until != "" {
			text += ", and " + until
		} else {
			text += "."
		}
	} else {
		text = fmt.Sprintf("%s %s with %s.", resource, less, cheaperSettings(entry))
		if until != "" {
			text += " " + capital(until)
		}
	}
	text += fmt.Sprintf(" %s ([page](%s)).", strings.TrimSuffix(words.Keeps, "."), entry.Page)
	if entry.AlreadyRuns {
		for _, says := range []string{words.Down, words.Steps} {
			if says != "" {
				text += " " + says
			}
		}
	}
	if !upgrade {
		// An upgrade to plan and test already says that a person looks first.
		for _, kind := range entry.Check {
			text += " Check first: " + words.Check[kind]
		}
	}
	return text + onQuality(change.Quality)
}

// cheaperSettings names the settings of an entry, each with its new value.
func cheaperSettings(entry opportunity.CheaperEntry) string {
	var settings []string
	for n, setting := range entry.Settings {
		set := fmt.Sprintf("%s to %s", span(setting.Path), settingText(setting.To))
		if n == 0 {
			set = fmt.Sprintf("%s set to %s", span(setting.Path), settingText(setting.To))
		}
		settings = append(settings, set)
	}
	return listed(settings, 0)
}

// onQuality is what a figure below complete says of itself.
func onQuality(quality string) string {
	switch quality {
	case opportunity.AssumedUsage:
		return " The figure rests on assumed usage."
	case opportunity.Defaulted:
		return onADefault
	}
	return ""
}

// settingText is a value of a setting as a code span.
func settingText(value json.RawMessage) string { return span(strings.Trim(string(value), `"`)) }
