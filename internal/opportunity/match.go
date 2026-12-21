package opportunity

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"unicode/utf8"
)

// MaxAsked bounds the resources one query names.
const MaxAsked = 200

// Query is the body of POST /opportunity-matches of integration/v0.11.
type Query struct {
	ResourceIDs []string `json:"resource_ids"`
}

// List is the answer.
type List struct {
	ReadAt  string  `json:"read_at"`
	Matches []Match `json:"matches"`
}

// Match is one opportunity and the ids asked about that it names.
type Match struct {
	OpportunityID string   `json:"opportunity_id"`
	Name          string   `json:"name"`
	Pattern       string   `json:"pattern"`
	FindingMonth  string   `json:"finding_month"`
	ResourceIDs   []string `json:"resource_ids"`
}

var monthPattern = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

// Query names each id of the note once. Two addresses can hold one id, as a
// resource imported twice does.
func (n Note) Query() Query {
	var query Query
	seen := map[string]bool{}
	for _, resource := range n.Changed {
		if id := fold(resource.BillID); !seen[id] {
			seen[id] = true
			query.ResourceIDs = append(query.ResourceIDs, resource.BillID)
		}
	}
	return query
}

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
		if !idPattern.MatchString(match.OpportunityID) || !bounded(match.Name, maxName) || !bounded(match.Pattern, maxPattern) ||
			!monthPattern.MatchString(match.FindingMonth) || len(match.ResourceIDs) == 0 {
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

// Read joins the platform's answer to what the change does. An opportunity
// of a waste the plan's own price of the resource does not show before the
// change is counted and left out.
func (n Note) Read(list List) *Found {
	disagrees := 0
	entries := []Entry{}
	for _, resource := range n.Changed {
		for _, match := range list.Matches {
			if !slices.ContainsFunc(match.ResourceIDs, func(id string) bool { return fold(id) == fold(resource.BillID) }) {
				continue
			}
			entry := Entry{
				Address: clean(resource.Address, outsideAddress, maxAddress), OpportunityID: match.OpportunityID,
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
	slices.SortStableFunc(entries, func(a, b Entry) int {
		return cmp.Or(cmp.Compare(a.Address, b.Address), cmp.Compare(a.OpportunityID, b.OpportunityID))
	})
	omitted := max(0, len(entries)-maxEntries)
	return &Found{
		ReadAt: list.ReadAt, Entries: entries[:len(entries)-omitted], EntriesOmitted: &omitted,
		PlanDisagrees: &disagrees, Resources: n.Resources,
	}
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
