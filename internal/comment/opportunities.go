package comment

import (
	"fmt"
	"slices"
	"time"

	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/opportunity"
)

// maxOpportunities bounds the paragraphs the comment gives opportunities. The
// machine block states up to 20 entries.
const maxOpportunities = 5

const standardSupport = "Standard support for %s ends on %s."

// wasteWords are the words the comment has for a waste a remedy ends: what
// the cost is called, and what keeps a value free of it until its last day.
// The list is closed, so the comment never carries the words of a note.
var wasteWords = map[string]struct{ cost, until string }{
	"AWS DocumentDB Extended Support":   {"Extended Support", standardSupport},
	"AWS EKS Extended Support":          {"extended support", standardSupport},
	"AWS ElastiCache Extended Support":  {"Extended Support", standardSupport},
	"AWS OpenSearch Extended Support":   {"Extended Support", standardSupport},
	"AWS RDS Extended Support":          {"Extended Support", standardSupport},
	"Azure MySQL Extended Support":      {"extended support", standardSupport},
	"Azure PostgreSQL Extended Support": {"extended support", standardSupport},
}

// onADefault says beside a figure that a part of it is priced on a default.
const onADefault = " The figure takes a default for a value the plan does not state."

// changeReasons say why an offer has no figure.
var changeReasons = map[string]string{
	"unsupported":         "Costroid states no figure for it, because a part of the resource has no price.",
	"defaulted_attribute": "Costroid states no figure for it, because the plan does not state a value the price needs.",
	"not_lower":           "At list price the resource would cost no less in all.",
}

// opportunityParagraphs say, a paragraph each, what the change does about the
// savings opportunities that name its resources. Nothing is said of a report
// that read none, and never that there is none.
func (i Input) opportunityParagraphs(shown bool) []string {
	if i.Opportunities == nil {
		return nil
	}
	var paragraphs []string
	several := i.severalProjects()
	told, past := map[string]bool{}, 0
	for _, entry := range i.Opportunities.Entries {
		if entry.State == opportunity.Acts && told[entry.OpportunityID] {
			continue
		}
		if len(paragraphs) == maxOpportunities {
			past++
			continue
		}
		switch entry.State {
		case opportunity.Offer:
			paragraphs = append(paragraphs, capital(inProject(entry.Project, several))+offered(entry, shown))
		case opportunity.Acts:
			// One line in the description serves every resource the
			// opportunity names.
			told[entry.OpportunityID] = true
			paragraphs = append(paragraphs, i.actedOn(entry, several))
		default:
			paragraphs = append(paragraphs, fmt.Sprintf("%s is named by the opportunity %s on Costroid Platform.", capital(inProject(entry.Project, several))+ofConstruct(entry.Address, entry.Construct), span(entry.Name)))
		}
	}
	if past += *orZero(i.Opportunities.EntriesOmitted); past > 0 {
		paragraphs = append(paragraphs, fmt.Sprintf("The machine block holds more of the resources that opportunities name: %d are not listed here.", past))
	}
	return paragraphs
}

func orZero(count *int) *int {
	if count == nil {
		return new(int)
	}
	return count
}

// span writes a text the result object cleaned as a code span. Its allowlist
// holds no backtick.
func span(text string) string { return "`" + text + "`" }

// ofConstruct writes the address of a resource as a code span, and after it the
// CDK construct that makes it, which is what its author knows it by.
func ofConstruct(address, construct string) string {
	if construct == "" {
		return span(address)
	}
	return span(address) + " (construct " + span(construct) + ")"
}

func offered(entry opportunity.Entry, shown bool) string {
	words, known := wasteWords[entry.Pattern]
	text := fmt.Sprintf("%s is named by the opportunity %s on Costroid Platform", ofConstruct(entry.Address, entry.Construct), span(entry.Name))
	if known {
		text += ", and this change leaves it in " + words.cost + "."
	} else {
		text += ", and this change leaves the cost the opportunity is about."
	}
	setting := fmt.Sprintf(" Setting %s to %s would", span(entry.Setting), span(entry.Value))
	switch change := entry.Change; {
	case change == nil:
		text += setting + " end that cost. " + changeReasons[entry.ChangeReason]
	case !shown:
		text += setting + " end that cost."
	default:
		text += fmt.Sprintf("%s cost %s a month less at list price (%s).", setting, Money(change.Currency, change.ListCostDecrease), basisOf(entry))
	}
	if shown && entry.OnADefault() {
		text += onADefault
	}
	if until, err := time.Parse(focus.InstantLayout, entry.ValueUntil); err == nil && known {
		text += " " + fmt.Sprintf(words.until, span(entry.Value), until.Add(-time.Second).Format(time.DateOnly))
	}
	return text
}

// basisOf says what an offer's figure rests on.
func basisOf(entry opportunity.Entry) string {
	text := "estimated"
	if entry.Change.Quality == opportunity.AssumedUsage {
		text += " with assumed usage"
	}
	if start, err := time.Parse(focus.InstantLayout, entry.Change.ChargePeriodStart); err == nil {
		text += " for " + start.Format("2006-01")
	}
	if entry.PricesFrom != "" {
		text += ", prices of " + entry.PricesFrom
	}
	return text
}

// acted is the comment's line for costroid merged, which reads it on GitHub.
// GitLab's job token reads no notes, so there the description names the
// opportunities.
func (i Input) acted() string {
	if !i.onGitHub() {
		return ""
	}
	if i.Opportunities == nil {
		return opportunity.Report(i.HeadSHA, i.earlier.ActsOn)
	}
	return opportunity.Report(i.HeadSHA, actsOn(i.Opportunities.Entries))
}

// actsOn are the ids of the opportunities the change acts on, each once.
func actsOn(entries []opportunity.Entry) []string {
	var ids []string
	for _, entry := range entries {
		if entry.State == opportunity.Acts && !slices.Contains(ids, entry.OpportunityID) {
			ids = append(ids, entry.OpportunityID)
		}
	}
	return ids
}

// actedOn says that the change ends the cost an opportunity is about, on
// each resource of the report's it names, and what has the platform measure
// it.
func (i Input) actedOn(first opportunity.Entry, several bool) string {
	var addresses []string
	for _, entry := range i.Opportunities.Entries {
		if entry.State != opportunity.Acts || entry.OpportunityID != first.OpportunityID {
			continue
		}
		address := ofConstruct(entry.Address, entry.Construct)
		if several && entry.Project != "" {
			address += " in " + span(entry.Project)
		}
		if !slices.Contains(addresses, address) {
			addresses = append(addresses, address)
		}
	}
	cost := "the cost"
	if words, known := wasteWords[first.Pattern]; known {
		cost = words.cost
	}
	text := fmt.Sprintf("This change ends %s on %s, which the opportunity %s names.", cost, listed(addresses, 0), span(first.Name))
	if first.NamedOn != "" {
		text = fmt.Sprintf("This change makes the cheaper setting on %s that the opportunity %s names, from the list of %s.", listed(addresses, 0), span(first.Name), first.NamedOn)
	}
	if slices.Contains(i.StatedOpportunities, first.OpportunityID) {
		return text + " Costroid Platform measures the saving after the merge."
	}
	if i.acted() != "" {
		return text + " Costroid Platform measures the saving after the merge, once [`costroid merged`](https://docs.costroid.com/export#the-opportunities-a-pull-request-names) has sent it."
	}
	return text + fmt.Sprintf(" To have Costroid Platform measure the saving after the merge, add this line to the %s's description:\n\n```\n%s%s\n```", i.request(), opportunity.LineKey, first.OpportunityID)
}
