package opportunity

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
)

// MaxNotesBytes bounds the notes beside one rows file, and those of one
// report: eight at their longest, and thousands of the usual ones.
const MaxNotesBytes = 8 * MaxNoteBytes

// Notes are the notes of the plans one report reads, one for each. They stay
// apart, because each states the prices and the month of its own figures. Two
// rows files can hold the same plan, as of two workspaces, and count twice.
type Notes []Note

// ParseNotes reads notes, one to a line, and refuses them all when one has a
// field out of its form.
func ParseNotes(data []byte) (Notes, error) {
	if len(data) > MaxNotesBytes {
		return nil, fmt.Errorf("it is over %d bytes", MaxNotesBytes)
	}
	var notes Notes
	for line := range bytes.Lines(data) {
		note, err := ParseNote(line)
		if err != nil {
			return nil, err
		}
		notes = notes.With(note)
	}
	if len(notes) == 0 {
		return nil, errors.New("it holds no note")
	}
	return notes, nil
}

// With is the notes of one rows file and one more. It takes the place of an
// earlier note of the same plan and project, so no resource is named or offered a setting twice.
func (n Notes) With(note Note) Notes {
	others := slices.DeleteFunc(slices.Clone(n), func(other Note) bool { return other.Plan == note.Plan && other.Project == note.Project })
	return append(others, note)
}

// Of says whether one of the notes is of the plan and project.
func (n Notes) Of(plan, project string) bool {
	return slices.ContainsFunc(n, func(note Note) bool { return note.Plan == plan && note.Project == project })
}

// Encode writes the notes, one to a line.
func (n Notes) Encode() (string, error) {
	var text []byte
	for _, note := range n {
		line, err := note.Encode()
		if err != nil {
			return "", err
		}
		text = append(text, line...)
	}
	if len(text) > MaxNotesBytes {
		return "", fmt.Errorf("the notes of %d plans are over %d bytes", len(n), MaxNotesBytes)
	}
	return string(text), nil
}

// Asked is the notes with no more ids named than one query takes. The
// resources past it are counted, as a plan's own are. A withheld note names
// none, and counts one id for each resource.
func (n Notes) Asked() Notes {
	asked, left := slices.Clone(n), MaxAsked
	for i := range asked {
		note := &asked[i]
		fits := 0
		for ; fits < note.Resources.Asked; fits++ {
			ids := 1
			if fits < len(note.Changed) {
				ids += len(note.Changed[fits].MoreBillIDs)
			}
			if ids > left {
				break
			}
			left -= ids
		}
		if past := note.Resources.Asked - fits; past > 0 {
			note.Resources.Asked, note.Resources.PastBound = fits, note.Resources.PastBound+past
			note.Changed = note.Changed[:min(len(note.Changed), fits)]
			left = 0
		}
	}
	return asked
}

// Resources adds up what the notes count.
func (n Notes) Resources() Resources {
	var all Resources
	for _, note := range n {
		r := note.Resources
		all.Asked += r.Asked
		all.NoBillID += r.NoBillID
		all.NoRule += r.NoRule
		all.PastBound += r.PastBound
		all.Unchanged += r.Unchanged
	}
	return all
}

// Withheld says that one of the notes names no resource it counts, so a query
// would leave out what the count holds.
func (n Notes) Withheld() bool {
	return slices.ContainsFunc(n, func(note Note) bool { return note.Withheld })
}

// Query names each id of the notes once. Two addresses can hold one id, as a
// resource imported twice does. The ids of the settings come after those of
// the resources, and the ones past what a query takes are left out.
func (n Notes) Query() Query {
	var query Query
	seen := map[string]bool{}
	add := func(ids ...string) {
		for _, id := range ids {
			if !seen[fold(id)] && len(query.ResourceIDs) < MaxAsked {
				seen[fold(id)] = true
				query.ResourceIDs = append(query.ResourceIDs, id)
			}
		}
	}
	for _, note := range n {
		for _, resource := range note.Changed {
			add(resource.billIDs()...)
		}
	}
	for _, note := range n {
		for _, resource := range note.Changed {
			add(resource.Billed...)
		}
	}
	return query
}

// Read joins the platform's answer to what the changes do.
func (n Notes) Read(list List) *Found {
	entries, omitted, disagrees := []Entry{}, 0, 0
	for _, note := range n {
		read, disagree := note.read(list)
		entries, disagrees = append(entries, read...), disagrees+disagree
	}
	for _, match := range list.Matches {
		if match.ofList() {
			entries = append(entries, n.made(match)...)
		}
	}
	slices.SortStableFunc(entries, func(a, b Entry) int {
		return cmp.Or(cmp.Compare(a.Address, b.Address), cmp.Compare(a.OpportunityID, b.OpportunityID), cmp.Compare(a.Project, b.Project))
	})
	if past := len(entries) - maxEntries; past > 0 {
		entries, omitted = entries[:maxEntries], past
	}
	return &Found{ReadAt: list.ReadAt, Entries: entries, EntriesOmitted: &omitted, PlanDisagrees: &disagrees, Resources: n.Resources()}
}

// CheaperSettings is what a report states of the notes' offers, nil when they
// leave nothing to state. An offer whose rule is not one of rules comes from
// another release and is left out, as is one leftOut says the repository turns
// off, which is counted.
func (n Notes) CheaperSettings(rules []CheaperRule, leftOut func(address string) bool) *CheaperFound {
	return n.cheaperSettings(rules, leftOut, maxEntries)
}

// EveryCheaperSetting is CheaperSettings with no bound on the entries, for a
// person who asks for all of them.
func (n Notes) EveryCheaperSetting(rules []CheaperRule, leftOut func(address string) bool) *CheaperFound {
	return n.cheaperSettings(rules, leftOut, math.MaxInt)
}

func (n Notes) cheaperSettings(rules []CheaperRule, leftOut func(address string) bool, most int) *CheaperFound {
	found := &CheaperFound{Entries: []CheaperEntry{}}
	for _, note := range n {
		n.addCheaper(note, found, rules, leftOut)
	}
	slices.SortStableFunc(found.Entries, func(a, b CheaperEntry) int {
		// Two currencies have no order, so each stands apart.
		return cmp.Or(cmp.Compare(a.Change.Currency, b.Change.Currency), CompareLess(b.Change.ListCostDecrease, a.Change.ListCostDecrease), cmp.Compare(a.Address, b.Address), cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Project, b.Project))
	})
	if past := len(found.Entries) - most; past > 0 {
		found.Entries, found.EntriesOmitted = found.Entries[:most], found.EntriesOmitted+past
	}
	if len(found.Entries) == 0 && found.NotOffered.TurnedOff > 0 {
		// The ones past the note's bound were turned off with the rest.
		found.EntriesOmitted, found.NotOffered.TurnedOff = 0, found.NotOffered.TurnedOff+found.EntriesOmitted
	}
	if len(found.Entries)+found.EntriesOmitted+found.NotOffered.ConditionUnknown+found.NotOffered.TurnedOff == 0 {
		return nil
	}
	return found
}
