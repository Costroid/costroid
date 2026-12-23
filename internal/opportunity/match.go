package opportunity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"time"
	"unicode/utf8"
)

// MaxAsked bounds the resources one query names.
const MaxAsked = 200

// Query is the body of POST /opportunity-matches of integration/v0.11 and later.
type Query struct {
	ResourceIDs []string `json:"resource_ids"`
}

// List is the answer.
type List struct {
	ReadAt  string  `json:"read_at"`
	Matches []Match `json:"matches"`
}

// Match is one opportunity and the ids asked about that it names. One of a
// waste found on the bill has a Pattern and a FindingMonth. One of a list of
// cheaper settings, which integration/v0.18 answers too, has the rest.
type Match struct {
	OpportunityID string   `json:"opportunity_id"`
	Name          string   `json:"name"`
	Pattern       string   `json:"pattern"`
	FindingMonth  string   `json:"finding_month"`
	ResourceIDs   []string `json:"resource_ids"`
	// NamedOn is the day of the list, Resources how many ids the opportunity has
	// in all, and Changes the settings to write, all of them.
	NamedOn   string        `json:"named_on"`
	Resources int           `json:"resources"`
	Changes   []NamedChange `json:"changes"`
}

// NamedChange is what one rule named: settings that go together.
type NamedChange struct {
	Rule     string `json:"rule"`
	Settings []struct {
		Path string          `json:"path"`
		To   json.RawMessage `json:"to"`
	} `json:"settings"`
}

// maxNamed bounds the changes of one match, and maxNamedSettings the settings
// of one change.
const (
	maxNamed         = 16
	maxNamedSettings = 8
)

// ofList says that the match is of a list of cheaper settings.
func (m Match) ofList() bool { return m.Pattern == "" && m.FindingMonth == "" }

// formed says that the match is in the form the contract gives its kind.
func (m Match) formed() bool {
	if !idPattern.MatchString(m.OpportunityID) || !bounded(m.Name, maxName) || len(m.ResourceIDs) == 0 {
		return false
	}
	if !m.ofList() {
		return bounded(m.Pattern, maxPattern) && monthPattern.MatchString(m.FindingMonth) && m.NamedOn == "" && m.Resources == 0 && len(m.Changes) == 0
	}
	if _, err := time.Parse(time.DateOnly, m.NamedOn); err != nil || m.Resources < len(m.ResourceIDs) || len(m.Changes) == 0 || len(m.Changes) > maxNamed {
		return false
	}
	return !slices.ContainsFunc(m.Changes, func(change NamedChange) bool {
		if !rulePattern.MatchString(change.Rule) || len(change.Settings) == 0 || len(change.Settings) > maxNamedSettings {
			return true
		}
		for _, setting := range change.Settings {
			if !pathPattern.MatchString(setting.Path) || !valuePattern.Match(setting.To) {
				return true
			}
		}
		return false
	})
}

var monthPattern = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

// ParseList reads the answer to a query and holds it to the contract. An
// answer with a key the contract does not name is refused: an amount among
// them would be one no version allows.
func ParseList(data []byte, query Query) (List, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var list List
	if err := decoder.Decode(&list); err != nil {
		return List{}, fmt.Errorf("the answer is not a list of matches: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return List{}, errors.New("the answer holds more than a list of matches")
	}
	if !instantPattern.MatchString(list.ReadAt) || list.Matches == nil {
		return List{}, errors.New("the answer states no matches or no instant it was read at")
	}
	for n, match := range list.Matches {
		if !match.formed() {
			return List{}, fmt.Errorf("match %d is not in the form the contract gives it", n+1)
		}
		if slices.ContainsFunc(match.ResourceIDs, func(id string) bool { return !slices.Contains(query.ResourceIDs, id) }) {
			return List{}, fmt.Errorf("match %d names a resource that was not asked about", n+1)
		}
	}
	return list, nil
}

func bounded(text string, limit int) bool {
	return text != "" && utf8.RuneCountInString(text) <= limit
}

// read joins the platform's answer to what the change does. An opportunity
// of a waste the plan's own price of the resource does not show before the
// change is counted and left out.
func (n Note) read(list List) (entries []Entry, disagrees int) {
	for _, resource := range n.Changed {
		for _, match := range list.Matches {
			if match.ofList() || !slices.ContainsFunc(match.ResourceIDs, func(id string) bool { return fold(id) == fold(resource.BillID) }) {
				continue
			}
			entry := Entry{
				Project: n.Project,
				Address: CleanAddress(resource.Address), Construct: CleanAddress(resource.Construct), OpportunityID: match.OpportunityID,
				Name: clean(match.Name, outsideName, maxName), Pattern: clean(match.Pattern, outsideName, maxPattern),
				State: Named,
			}
			at := slices.IndexFunc(resource.Wastes, func(waste Waste) bool { return waste.Pattern == match.Pattern })
			switch {
			case at < 0:
			case resource.Wastes[at].Change == Absent:
				disagrees++
				continue
			case resource.Wastes[at].Change == Ended:
				entry.State = Acts
			case resource.Wastes[at].Setting != "":
				n.offer(&entry, resource.Wastes[at])
			}
			entries = append(entries, entry)
		}
	}
	return entries, disagrees
}

// made are the entries of a match of a list whose every change the plans make,
// on every resource it is about, and none where they leave one undone. A
// change is made where each of its settings has the value named after the
// change of the plan, and the plan gave one of them that value.
func (n Notes) made(match Match) (entries []Entry) {
	names := func(resource Changed, id string) bool {
		return slices.ContainsFunc(resource.Billed, func(billed string) bool { return fold(billed) == fold(id) })
	}
	done := map[int]bool{}
	if len(match.ResourceIDs) != match.Resources {
		return nil
	}
	for _, id := range match.ResourceIDs {
		reached := false
		for _, note := range n {
			for _, resource := range note.Changed {
				if !names(resource, id) {
					continue
				}
				for index, change := range match.Changes {
					if !resource.makes(change) {
						continue
					}
					reached = true
					entry := Entry{
						Project: note.Project, Address: CleanAddress(resource.Address), Construct: CleanAddress(resource.Construct),
						OpportunityID: match.OpportunityID, Name: clean(match.Name, outsideName, maxName),
						Pattern: change.Rule, State: Acts, NamedOn: match.NamedOn,
					}
					if done[index] = true; !slices.Contains(entries, entry) {
						entries = append(entries, entry)
					}
				}
			}
		}
		if !reached {
			return nil
		}
	}
	if len(done) != len(match.Changes) {
		return nil
	}
	return entries
}

// makes says that the change of the resource is the one named.
func (c Changed) makes(change NamedChange) bool {
	made := false
	for _, setting := range change.Settings {
		at := slices.IndexFunc(c.Set, func(set Set) bool { return set.Path == setting.Path && bytes.Equal(set.To, setting.To) })
		if at < 0 {
			return false
		}
		made = made || c.Set[at].Changed
	}
	return made
}

func (n Note) offer(entry *Entry, waste Waste) {
	entry.State, entry.Setting, entry.Value, entry.ValueUntil = Offer, waste.Setting, waste.Value, waste.ValueUntil
	if waste.Less == "" {
		entry.ChangeReason = waste.Reason
		return
	}
	entry.PricesFrom = n.PricesFrom
	entry.Change = &Change{
		Currency: n.Currency, ChargePeriodStart: n.Start, ChargePeriodEnd: n.End, CostBasis: "estimate",
		ListCostDecrease: waste.Less, Quality: waste.Quality, PriceBundle: n.PriceBundle,
	}
}
