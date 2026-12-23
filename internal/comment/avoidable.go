package comment

import (
	"fmt"

	"github.com/Costroid/costroid/internal/opportunity"
)

// maxAvoidableCharges bounds the avoidable charges the comment states. The
// machine block states up to 20.
const maxAvoidableCharges = 2

// avoidableParagraphs say, a paragraph each, what a resource the change touches
// pays for its use that a free resource beside it ends. They are nothing
// without their price, so a comment that withholds amounts has none.
func (i Input) avoidableParagraphs(shown bool) []string {
	if i.AvoidableCharges == nil || !shown {
		return nil
	}
	var paragraphs []string
	several := i.severalProjects()
	for _, entry := range i.AvoidableCharges.Entries[:min(len(i.AvoidableCharges.Entries), maxAvoidableCharges)] {
		paragraphs = append(paragraphs, capital(inProject(entry.Project, several)+avoidableParagraph(entry)))
	}
	if past := len(i.AvoidableCharges.Entries) + i.AvoidableCharges.EntriesOmitted - len(paragraphs); past > 0 {
		paragraphs[len(paragraphs)-1] += fmt.Sprintf(" The machine block counts %d more like this.", past)
	}
	return paragraphs
}

func avoidableParagraph(entry opportunity.AvoidableEntry) string {
	words, charge := entry.Words, entry.Charge
	resource := span(entry.Address)
	if entry.Instances > 1 {
		resource = fmt.Sprintf("each of %d %s", entry.Instances, resource)
	}
	ends := words.Ends[:len(words.Ends)-len(".")]
	text := fmt.Sprintf("%s %s costs %s %s a %s at list price. %s %s ([page](%s)).",
		words.Pays, resource, charge.Currency, charge.ListUnitPrice, charge.PricingUnit, words.Lacks, ends, entry.Page)
	for _, kind := range entry.Check {
		text += " Check first: " + words.Check[kind]
	}
	return text
}
