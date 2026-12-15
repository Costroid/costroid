package prices

import (
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// Query asks for one price. Attributes are matched against the product
// attributes a row states, and Term against its term attributes, each value
// exactly. TierMinimum, when set, picks the quantity tier that starts there.
type Query struct {
	Provider, Service, Region, Class string
	Attributes                       map[string]string
	Term                             map[string]string
	TierMinimum                      string
	// At is the moment the price must hold at.
	At time.Time
}

// Answer is the one price a query matched.
type Answer struct {
	Row            Row
	BundleID       string
	ManifestSHA256 string
	// Unsigned, when set, says the price came from a bundle whose signature
	// was not checked, and why.
	Unsigned string
}

// RefusalKind says why a lookup gave no price.
type RefusalKind int

const (
	// NoShard: the bundle holds no shard for the provider, service, region
	// and class.
	NoShard RefusalKind = iota + 1
	// NoMatch: no price has every attribute asked for.
	NoMatch
	// Ambiguous: more than one price matches, and the query does not say
	// which.
	Ambiguous
	// OutOfRange: prices match, and none of them holds at the moment asked.
	OutOfRange
	// UnitNotUnderstood: the one price matched states a unit Costroid does
	// not map to FOCUS, so it is not used.
	UnitNotUnderstood
)

// Refusal is a lookup that gives no price, and why.
type Refusal struct {
	Kind   RefusalKind
	Reason string
	// Candidates are the SkuPriceIds that matched, for Ambiguous.
	Candidates []string
	// Deciding names the attributes whose values differ between the
	// candidates, any of which would pick one.
	Deciding []string
}

func (r *Refusal) Error() string { return r.Reason }

type shardIndex struct {
	rows []Row
	// terms are each row's term attributes. Rows that state the same terms
	// share one map.
	terms []map[string]string
	// postings lists, for each key=value of the product attributes, the rows
	// that state it.
	postings map[string][]int32
}

// newShardIndex indexes a shard's rows. A text that many rows repeat, such as
// a product's attributes on each of its reservation terms or the source URL
// on every row, is kept once, and a row's product attributes are parsed again
// only when a refusal names what tells candidates apart.
func newShardIndex(rows []Row) (*shardIndex, error) {
	index := &shardIndex{rows: rows, terms: make([]map[string]string, len(rows)), postings: map[string][]int32{}}
	kept := map[string]string{}
	keep := func(text *string) {
		if text == nil {
			return
		}
		if once, ok := kept[*text]; ok {
			*text = once
			return
		}
		kept[*text] = *text
	}
	parsed := map[string]map[string]string{}
	// postingsOf holds the posting keys of each product attributes text, while
	// the index is built.
	postingsOf := map[string][]string{}
	for i := range rows {
		r := &rows[i]
		for _, text := range []*string{
			&r.ChargeCategory, r.CommitmentDiscountCategory, &r.PricingCurrency, &r.PricingCurrencyCategory,
			r.PricingRegionId, &r.PricingServiceName, &r.PricingUnit, r.PurchaseDurationType, r.PurchasePaymentModel,
			r.QuantityTierMaximum, &r.QuantityTierMinimum, &r.ServiceProviderName, &r.SkuPriceCreated,
			&r.SkuPriceDescription, r.SkuPriceEffectiveStart, r.SkuPriceEffectiveEnd, &r.SkuPriceEligibility,
			&r.SkuPriceLastUpdated, &r.UnitPrice, &r.UnitPriceType, &r.ChargeClass, &r.ProviderUnit,
			r.UnitRefusal, &r.SkuAttributes, &r.TermAttributes, &r.SourceUrl, &r.SourceVersion,
		} {
			keep(text)
		}
		terms, ok := parsed[r.TermAttributes]
		if !ok {
			if err := json.Unmarshal([]byte(r.TermAttributes), &terms); err != nil {
				return nil, fmt.Errorf("price %s: %w", r.SkuPriceId, err)
			}
			parsed[r.TermAttributes] = terms
		}
		index.terms[i] = terms
		keys, ok := postingsOf[r.SkuAttributes]
		if !ok {
			var err error
			if keys, err = postingKeys(r.SkuAttributes); err != nil {
				return nil, fmt.Errorf("price %s: %w", r.SkuPriceId, err)
			}
			for n := range keys {
				keep(&keys[n])
			}
			postingsOf[r.SkuAttributes] = keys
		}
		for _, posting := range keys {
			index.postings[posting] = append(index.postings[posting], int32(i))
		}
	}
	return index, nil
}

// postingKeys reads a JSON object of strings into its key=value pairs,
// without building a map.
func postingKeys(text string) ([]string, error) {
	decoder := jsontext.NewDecoder(strings.NewReader(text))
	if token, err := decoder.ReadToken(); err != nil || token.Kind() != '{' {
		return nil, errors.New("the product attributes are not a JSON object")
	}
	var keys []string
	for decoder.PeekKind() == '"' {
		token, err := decoder.ReadToken()
		if err != nil {
			return nil, err
		}
		key := token.String()
		value, err := decoder.ReadToken()
		if err != nil || value.Kind() != '"' {
			return nil, errors.New("the product attributes hold a value that is not a string")
		}
		keys = append(keys, key+"="+value.String())
	}
	if token, err := decoder.ReadToken(); err != nil || token.Kind() != '}' {
		return nil, errors.New("the product attributes are not a JSON object")
	}
	return keys, nil
}

// attributesOf parses a row's product attributes.
func attributesOf(r *Row) (map[string]string, error) {
	var attrs map[string]string
	if err := json.Unmarshal([]byte(r.SkuAttributes), &attrs); err != nil {
		return nil, fmt.Errorf("price %s: %w", r.SkuPriceId, err)
	}
	return attrs, nil
}

// Lookup answers exactly one price or a *Refusal. It never picks one of
// several prices that match.
func (b *Bundle) Lookup(q Query) (Answer, error) {
	index, err := b.shard(q.Provider, q.Service, q.Region, q.Class)
	if err != nil {
		return Answer{}, err
	}
	matched, refusal := index.match(q)
	if refusal != nil {
		return Answer{}, refusal
	}
	var holding []int32
	for _, i := range matched {
		if holdsAt(&index.rows[i], q.At) {
			holding = append(holding, i)
		}
	}
	switch {
	case len(holding) == 0:
		return Answer{}, &Refusal{Kind: OutOfRange, Reason: fmt.Sprintf("%d prices match, and none holds at %s", len(matched), q.At.UTC().Format(TimeLayout))}
	case len(holding) > 1:
		refusal, err := index.ambiguous(holding)
		if err != nil {
			return Answer{}, err
		}
		return Answer{}, refusal
	}
	row := index.rows[holding[0]]
	if row.UnitRefusal != nil {
		return Answer{}, &Refusal{Kind: UnitNotUnderstood, Reason: fmt.Sprintf("price %s: %s", row.SkuPriceId, *row.UnitRefusal), Candidates: []string{row.SkuPriceId}}
	}
	answer := Answer{Row: row, BundleID: b.Manifest.BundleID, ManifestSHA256: b.ManifestSHA256}
	switch {
	case !b.Signed():
		answer.Unsigned = "the price comes from an unsigned bundle"
	case !b.Checked:
		answer.Unsigned = "the price comes from a bundle whose signature was not checked: no trust key was named"
	}
	return answer, nil
}

// shard loads the shard a query names, checking it against the manifest the
// first time.
func (b *Bundle) shard(provider, service, region, class string) (*shardIndex, error) {
	want := ShardPath(provider, service, region, class)
	b.mu.Lock()
	defer b.mu.Unlock()
	if index, ok := b.loaded[want]; ok {
		return index, nil
	}
	at := slices.IndexFunc(b.Manifest.Shards, func(s Shard) bool { return s.Path == want })
	if at < 0 {
		return nil, &Refusal{Kind: NoShard, Reason: fmt.Sprintf("bundle %s holds no %s prices of %s %s in %s", b.Manifest.BundleID, class, provider, service, region)}
	}
	rows, err := b.readChecked(b.Manifest.Shards[at])
	if err != nil {
		return nil, err
	}
	index, err := newShardIndex(rows)
	if err != nil {
		return nil, &ShardMismatch{Path: want, Reason: err.Error()}
	}
	b.loaded[want] = index
	return index, nil
}

func (s *shardIndex) match(q Query) ([]int32, *Refusal) {
	keys := slices.Sorted(maps.Keys(q.Attributes))
	var candidates []int32
	for n, key := range keys {
		posting, ok := s.postings[key+"="+q.Attributes[key]]
		if !ok {
			return nil, &Refusal{Kind: NoMatch, Reason: fmt.Sprintf("no price states %s=%s", key, q.Attributes[key])}
		}
		if n == 0 {
			candidates = slices.Clone(posting)
			continue
		}
		candidates = intersect(candidates, posting)
	}
	if len(keys) == 0 {
		candidates = make([]int32, len(s.rows))
		for i := range candidates {
			candidates[i] = int32(i)
		}
	}
	candidates = slices.DeleteFunc(candidates, func(i int32) bool {
		for key, value := range q.Term {
			if s.terms[i][key] != value {
				return true
			}
		}
		return q.TierMinimum != "" && s.rows[i].QuantityTierMinimum != q.TierMinimum
	})
	if len(candidates) == 0 {
		return nil, &Refusal{Kind: NoMatch, Reason: fmt.Sprintf("no price states every attribute and term asked for: %s", describe(q))}
	}
	return candidates, nil
}

func describe(q Query) string {
	var parts []string
	for _, key := range slices.Sorted(maps.Keys(q.Attributes)) {
		parts = append(parts, key+"="+q.Attributes[key])
	}
	for _, key := range slices.Sorted(maps.Keys(q.Term)) {
		parts = append(parts, "term "+key+"="+q.Term[key])
	}
	if q.TierMinimum != "" {
		parts = append(parts, "QuantityTierMinimum="+q.TierMinimum)
	}
	return strings.Join(parts, ", ")
}

// namedCandidates is the most candidates a refusal's reason names. Its
// Candidates field holds them all.
const namedCandidates = 10

// ambiguous names the candidates and the attributes that tell them apart. A
// term attribute is named with "term " before it, as describe writes it.
func (s *shardIndex) ambiguous(rows []int32) (*Refusal, error) {
	ids := make([]string, len(rows))
	differ := map[string]bool{}
	first := rows[0]
	firstAttrs, err := attributesOf(&s.rows[first])
	if err != nil {
		return nil, err
	}
	for n, i := range rows {
		ids[n] = s.rows[i].SkuPriceId
		attrs, err := attributesOf(&s.rows[i])
		if err != nil {
			return nil, err
		}
		differing(differ, "", firstAttrs, attrs)
		differing(differ, "term ", s.terms[first], s.terms[i])
		if s.rows[i].QuantityTierMinimum != s.rows[first].QuantityTierMinimum {
			differ["QuantityTierMinimum"] = true
		}
	}
	slices.Sort(ids)
	deciding := slices.Sorted(maps.Keys(differ))
	named := ids
	if len(named) > namedCandidates {
		named = append(slices.Clone(ids[:namedCandidates]), fmt.Sprintf("and %d more", len(ids)-namedCandidates))
	}
	reason := fmt.Sprintf("%d prices match: %s", len(ids), strings.Join(named, ", "))
	if len(deciding) > 0 {
		reason += "; name one of " + strings.Join(deciding, ", ") + " to pick one"
	}
	return &Refusal{Kind: Ambiguous, Reason: reason, Candidates: ids, Deciding: deciding}, nil
}

// differing marks each key whose value differs between a and b.
func differing(differ map[string]bool, prefix string, a, b map[string]string) {
	for key := range a {
		if a[key] != b[key] {
			differ[prefix+key] = true
		}
	}
	for key := range b {
		if a[key] != b[key] {
			differ[prefix+key] = true
		}
	}
}

func intersect(a, b []int32) []int32 {
	var out []int32
	for i, j := 0, 0; i < len(a) && j < len(b); {
		switch {
		case a[i] < b[j]:
			i++
		case a[i] > b[j]:
			j++
		default:
			out = append(out, a[i])
			i++
			j++
		}
	}
	return out
}

// holdsAt says the row's price is in effect at the moment: from its start,
// before its end. A null start is the earliest moment and a null end the
// latest, as FOCUS reads them.
func holdsAt(r *Row, at time.Time) bool {
	if r.SkuPriceEffectiveStart != nil {
		start, err := ParseTime(*r.SkuPriceEffectiveStart)
		if err != nil || at.Before(start) {
			return false
		}
	}
	if r.SkuPriceEffectiveEnd != nil {
		end, err := ParseTime(*r.SkuPriceEffectiveEnd)
		if err != nil || !at.Before(end) {
			return false
		}
	}
	return true
}
