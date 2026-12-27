package prices

import (
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Costroid/costroid/internal/decimal"

	"github.com/parquet-go/parquet-go"
)

// Query asks for one price. Attributes are matched against the product
// attributes a row states, and Term against its term attributes, each value
// exactly. TierMinimum, when set, picks the quantity tier that starts there:
// the amounts are compared as numbers, since a price list may write 3000 as
// 3000.0.
type Query struct {
	Provider, Service, Region, Class string
	Attributes                       map[string]string
	Term                             map[string]string
	TierMinimum                      string
	// At is the moment the price must hold at.
	At time.Time
	// Alike, when set, takes several prices that match and state the same
	// unit price, unit, currency and basis as one: the answer is the one
	// with the least SkuPriceId, and Answer.Alike counts the others. Azure
	// states some prices twice under two meters, as a SQL Database size
	// for a single database and for a pool, and the figure is the same
	// whichever is read.
	Alike bool
	// Unit, when set, chooses among several prices that match: only those
	// that state this PricingUnit are kept, when any does. Google names the
	// hour of a Cloud IDS endpoint and the GiB it inspects alike.
	Unit string
}

// Answer is the one price a query matched.
type Answer struct {
	Row            Row
	BundleID       string
	ManifestSHA256 string
	// Unsigned, when set, says the price came from a bundle whose signature
	// was not checked, and why.
	Unsigned string
	// SetAside counts the Spot and Low Priority prices that match and that
	// the lookup left out, as SetAsideNote says; past candidateCap it
	// is candidateCap+1.
	SetAside int
	// Alike counts the other prices that matched and state the same price,
	// when the query asked for Alike.
	Alike int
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
	// Matches are up to ten of the prices that match, in SkuPriceId order,
	// each with its value of every Deciding attribute.
	Matches []Match
	// Starts, for OutOfRange, is the earliest moment a matched price starts
	// after the moment asked, when one does: the moment is before the
	// prices the bundle holds.
	Starts *time.Time
}

// SetAsideNote says how many Spot and Low Priority prices of a provider a
// lookup left out and how to ask for one; "" when it left out none.
func SetAsideNote(provider string, n int) string {
	kind, named := "Spot or Low Priority", "meterName or skuName"
	if provider == "google" {
		kind, named = "Spot", "usageType or description"
	}
	switch {
	case n == 0:
		return ""
	case n == 1:
		return fmt.Sprintf("1 %s price matches and is left out: name %s with --where to ask for it", kind, named)
	case n > candidateCap:
		return fmt.Sprintf("more than %d %s prices match and are left out: name %s with --where to ask for one", candidateCap, kind, named)
	}
	return fmt.Sprintf("%d %s prices match and are left out: name %s with --where to ask for one", n, kind, named)
}

// Match is one price an ambiguous lookup matched: its id and its values of
// the refusal's Deciding attributes, in their order, "" where it states none.
type Match struct {
	SkuPriceId string
	Values     []string
}

func (r *Refusal) Error() string { return r.Reason }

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

// Lookup answers exactly one price or a *Refusal. It never picks one of
// several prices that match.
//
// It reads the group's attribute table into postings once, then only the row
// groups of the class shard whose attribute set ids can hold a match: the
// rows are sorted by that id, and each row group states its least and
// greatest.
//
// An Azure lookup leaves out Spot and Low Priority meters unless it names
// meterName or skuName. An answer counts them in SetAside, and a refusal's
// reason says how many.
func (b *Bundle) Lookup(q Query) (Answer, error) {
	key := q.key()
	b.mu.Lock()
	known, ok := b.answers[key]
	b.mu.Unlock()
	if !ok {
		answer, err := b.lookup(q)
		known = memo{answer, err}
		b.mu.Lock()
		b.answers[key] = known
		b.mu.Unlock()
	}
	var refusal *Refusal
	if errors.As(known.err, &refusal) {
		again := *refusal
		return known.answer, &again
	}
	return known.answer, known.err
}

// memo is a lookup's answer, kept for the same query asked again: a plan of
// many resources of one type asks the same few queries many times.
type memo struct {
	answer Answer
	err    error
}

// key writes a query as one text, each map in key order.
func (q Query) key() string {
	var b strings.Builder
	for _, field := range []string{q.Provider, q.Service, q.Region, q.Class, q.TierMinimum, q.At.UTC().Format(time.RFC3339Nano), strconv.FormatBool(q.Alike), q.Unit} {
		b.WriteString(strconv.Quote(field))
	}
	for _, m := range []map[string]string{q.Attributes, q.Term} {
		b.WriteByte('|')
		for _, k := range slices.Sorted(maps.Keys(m)) {
			b.WriteString(strconv.Quote(k) + strconv.Quote(m[k]))
		}
	}
	return b.String()
}

func (b *Bundle) lookup(q Query) (Answer, error) {
	want := ShardPath(q.Provider, q.Service, q.Region, q.Class)
	at := slices.IndexFunc(b.Manifest.Shards, func(s Shard) bool { return s.Path == want })
	if q.Class == AttributesClass || at < 0 {
		return Answer{}, &Refusal{Kind: NoShard, Reason: fmt.Sprintf("bundle %s holds no %s prices of %s %s in %s", b.Manifest.BundleID, q.Class, q.Provider, q.Service, q.Region)}
	}
	group, err := b.group(q.Provider, q.Service, q.Region)
	if err != nil {
		return Answer{}, err
	}
	shard, err := b.classShard(b.Manifest.Shards[at])
	if err != nil {
		return Answer{}, err
	}
	sets, refusal := group.match(q.Attributes)
	if refusal != nil {
		return Answer{}, refusal
	}
	sets, aside := group.setAside(sets, q)
	matched, err := shard.rows(sets, q)
	if err != nil {
		return Answer{}, &ShardMismatch{Path: want, Reason: err.Error()}
	}
	setAside := 0
	if len(aside) > 0 {
		left, err := shard.rows(aside, q)
		if err != nil {
			return Answer{}, &ShardMismatch{Path: want, Reason: err.Error()}
		}
		setAside = len(left)
	}
	answer, err := b.answer(group, matched, q, want)
	var refused *Refusal
	switch {
	case errors.As(err, &refused):
		if note := SetAsideNote(q.Provider, setAside); note != "" {
			refused.Reason += "; " + note
		}
	case err == nil:
		answer.SetAside = setAside
	}
	return answer, err
}

// answer picks the one price of matched that holds at the moment asked, or
// refuses.
func (b *Bundle) answer(group *groupIndex, matched []Row, q Query, want string) (Answer, error) {
	if len(matched) > candidateCap {
		refusal, err := group.ambiguous(matched, true)
		if err != nil {
			return Answer{}, err
		}
		return Answer{}, refusal
	}
	if len(matched) == 0 {
		return Answer{}, &Refusal{Kind: NoMatch, Reason: fmt.Sprintf("no price states every attribute and term asked for: %s", describe(q))}
	}
	var holding []Row
	for _, row := range matched {
		if holdsAt(&row, q.At) {
			holding = append(holding, row)
		}
	}
	if q.Unit != "" && slices.ContainsFunc(holding, func(r Row) bool { return r.PricingUnit == q.Unit }) {
		holding = slices.DeleteFunc(holding, func(r Row) bool { return r.PricingUnit != q.Unit })
	}
	switch {
	case len(holding) == 0:
		return Answer{}, &Refusal{Kind: OutOfRange, Reason: fmt.Sprintf("%s match, and none holds at %s", count(len(matched), "price", "prices"), q.At.UTC().Format(TimeLayout)), Starts: firstStart(matched, q.At)}
	case len(holding) > 1 && q.Alike && alike(holding):
		slices.SortFunc(holding, func(a, b Row) int { return strings.Compare(a.SkuPriceId, b.SkuPriceId) })
	case len(holding) > 1:
		refusal, err := group.ambiguous(holding, false)
		if err != nil {
			return Answer{}, err
		}
		return Answer{}, refusal
	}
	row := holding[0]
	attributes, err := group.attributes(row.AttrSetId)
	if err != nil {
		return Answer{}, &ShardMismatch{Path: want, Reason: err.Error()}
	}
	row.SkuAttributes = attributes
	if row.UnitRefusal != nil {
		return Answer{}, &Refusal{Kind: UnitNotUnderstood, Reason: fmt.Sprintf("price %s: %s", row.SkuPriceId, *row.UnitRefusal), Candidates: []string{row.SkuPriceId}}
	}
	answer := Answer{Row: row, BundleID: b.Manifest.BundleID, ManifestSHA256: b.ManifestSHA256, Alike: len(holding) - 1}
	switch {
	case !b.Signed():
		answer.Unsigned = "the price comes from an unsigned bundle"
	case !b.Checked:
		answer.Unsigned = "the price comes from a bundle whose signature was not checked: no trust key was named"
	}
	return answer, nil
}

// alike says every row states the same unit price, unit, currency and
// basis, and none a unit Costroid does not read.
func alike(rows []Row) bool {
	first := rows[0]
	for _, row := range rows {
		if row.UnitPrice != first.UnitPrice || row.PricingUnit != first.PricingUnit || row.PricingCurrency != first.PricingCurrency ||
			row.PriceBasis != first.PriceBasis || row.UnitRefusal != nil {
			return false
		}
	}
	return true
}

// Values answers the values the product attributes of a provider's service
// in a region state for key, in order: the values a lookup can ask for. A
// group the bundle does not hold is a *Refusal of kind NoShard.
func (b *Bundle) Values(provider, service, region, key string) ([]string, error) {
	at := ShardPath(provider, service, region, AttributesClass)
	if !slices.ContainsFunc(b.Manifest.Shards, func(s Shard) bool { return s.Path == at }) {
		return nil, &Refusal{Kind: NoShard, Reason: fmt.Sprintf("bundle %s holds no prices of %s %s in %s", b.Manifest.BundleID, provider, service, region)}
	}
	group, err := b.group(provider, service, region)
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if values, ok := group.values[key]; ok {
		return slices.Clone(values), nil
	}
	var values []string
	for posting := range group.postings {
		if value, found := strings.CutPrefix(posting, key+"="); found {
			values = append(values, value)
		}
	}
	slices.Sort(values)
	group.values[key] = values
	return slices.Clone(values), nil
}

// ValuesWhere answers the values the product attributes state for key, in
// order, of the prices that state every attribute of where: Values narrowed
// to what a lookup of where can still ask for. A where no price states is a
// *Refusal of kind NoMatch.
func (b *Bundle) ValuesWhere(provider, service, region, key string, where map[string]string) ([]string, error) {
	values, err := b.Values(provider, service, region, key)
	if err != nil || len(where) == 0 {
		return values, err
	}
	group, err := b.group(provider, service, region)
	if err != nil {
		return nil, err
	}
	sets, refusal := group.match(where)
	if refusal != nil {
		return nil, refusal
	}
	return slices.DeleteFunc(values, func(value string) bool {
		return len(intersect(sets, group.postings[key+"="+value])) == 0
	}), nil
}

// count writes n with the noun that agrees with it.
func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// groupIndex is a group's attribute table, read into postings: for each
// key=value of the product attributes, the ids of the sets that state it.
type groupIndex struct {
	table    *parquet.File
	sets     int64
	postings map[string][]int32
	// values are the values of each key Values was asked for, in order.
	values map[string][]string
	// spot are the sets of Azure's Spot and Low Priority meters, or of
	// Google's Spot SKUs, in order; spotNamed, the attributes that, named by
	// a query, keep them, when not Azure's meterName and skuName.
	spot      []int32
	spotNamed []string
}

// group loads the attribute table of a provider's service in a region,
// checking it against the manifest the first time.
func (b *Bundle) group(provider, service, region string) (*groupIndex, error) {
	want := ShardPath(provider, service, region, AttributesClass)
	b.mu.Lock()
	defer b.mu.Unlock()
	if index, ok := b.groups[want]; ok {
		return index, nil
	}
	at := slices.IndexFunc(b.Manifest.Shards, func(s Shard) bool { return s.Path == want })
	if at < 0 {
		return nil, &ShardMismatch{Path: want, Reason: "the manifest names no attribute table"}
	}
	table, err := b.openChecked(b.Manifest.Shards[at], tableSchema)
	if err != nil {
		return nil, err
	}
	index := &groupIndex{table: table, sets: table.NumRows(), postings: map[string][]int32{}, values: map[string][]string{}}
	kept := map[string]string{}
	err = eachSet(table, func(set *AttributeSet) error {
		keys, err := postingKeys(set.SkuAttributes)
		if err != nil {
			return fmt.Errorf("attribute set %d: %w", set.AttrSetId, err)
		}
		for _, key := range keys {
			if once, ok := kept[key]; ok {
				key = once
			} else {
				kept[key] = key
			}
			index.postings[key] = append(index.postings[key], int32(set.AttrSetId))
		}
		return nil
	})
	if err != nil {
		return nil, &ShardMismatch{Path: want, Reason: err.Error()}
	}
	if provider == "azure" {
		for key, posting := range index.postings {
			if strings.HasPrefix(key, "meterName=") && (strings.HasSuffix(key, " Spot") || strings.HasSuffix(key, " Low Priority")) {
				index.spot = append(index.spot, posting...)
			}
		}
		slices.Sort(index.spot)
		index.spot = slices.Compact(index.spot)
	}
	if provider == "google" {
		// Google states a Spot VM's prices as SKUs of usage type
		// Preemptible beside the on-demand ones.
		index.spot = slices.Clone(index.postings["usageType=Preemptible"])
		index.spotNamed = []string{"usageType", "description"}
	}
	b.groups[want] = index
	return index, nil
}

// setAside splits the sets a lookup matched, nil for every set, into those it
// reads and Azure's Spot and Low Priority meters, which it leaves out unless
// the query names meterName or skuName: one size of virtual machine has a
// Spot and a Low Priority price beside each of its Linux and Windows prices,
// and a lookup by its armSkuName means the price most pay. Google's Spot
// SKUs are set aside the same way unless the query names usageType or
// description.
func (g *groupIndex) setAside(sets []int32, q Query) (kept, aside []int32) {
	named := g.spotNamed
	if named == nil {
		named = []string{"meterName", "skuName"}
	}
	if len(g.spot) == 0 || slices.ContainsFunc(named, func(key string) bool { _, ok := q.Attributes[key]; return ok }) {
		return sets, nil
	}
	if sets == nil {
		sets = make([]int32, g.sets)
		for n := range sets {
			sets[n] = int32(n)
		}
	}
	kept = []int32{}
	for _, set := range sets {
		if _, ok := slices.BinarySearch(g.spot, set); ok {
			aside = append(aside, set)
		} else {
			kept = append(kept, set)
		}
	}
	return kept, aside
}

// eachSet reads an attribute table a batch at a time and refuses one whose
// ids are not its places or whose sets are not in order.
func eachSet(table *parquet.File, do func(*AttributeSet) error) (err error) {
	defer refusePanic(&err)
	reader := parquet.NewGenericReader[AttributeSet](table)
	defer reader.Close()
	batch := make([]AttributeSet, 512)
	var place int64
	var last string
	for {
		n, err := reader.Read(batch)
		for i := range batch[:n] {
			set := &batch[i]
			if set.AttrSetId != place {
				return fmt.Errorf("attribute set %d sits at place %d", set.AttrSetId, place)
			}
			if place > 0 && set.SkuAttributes <= last {
				return fmt.Errorf("attribute set %d is not after the one before it", place)
			}
			if err := do(set); err != nil {
				return err
			}
			last = set.SkuAttributes
			place++
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// match gives the ids of the sets that state every attribute asked for, in
// order; nil when none was asked for, which every set matches.
func (g *groupIndex) match(attributes map[string]string) ([]int32, *Refusal) {
	keys := slices.Sorted(maps.Keys(attributes))
	var sets []int32
	for n, key := range keys {
		posting, ok := g.postings[key+"="+attributes[key]]
		if !ok {
			return nil, &Refusal{Kind: NoMatch, Reason: fmt.Sprintf("no price states %s=%s", key, attributes[key])}
		}
		if n == 0 {
			sets = slices.Clone(posting)
			continue
		}
		sets = intersect(sets, posting)
	}
	if len(keys) > 0 && len(sets) == 0 {
		return nil, &Refusal{Kind: NoMatch, Reason: fmt.Sprintf("no price states every attribute asked for: %s", describe(Query{Attributes: attributes}))}
	}
	return sets, nil
}

// attributes reads one set's attributes from the table.
func (g *groupIndex) attributes(id int64) (text string, err error) {
	defer refusePanic(&err)
	if id < 0 || id >= g.sets {
		return "", fmt.Errorf("a price names attribute set %d, and the table holds %d", id, g.sets)
	}
	reader := parquet.NewGenericReader[AttributeSet](g.table)
	defer reader.Close()
	if err := reader.SeekToRow(id); err != nil {
		return "", err
	}
	set := make([]AttributeSet, 1)
	if n, err := reader.Read(set); n != 1 {
		return "", fmt.Errorf("read attribute set %d: %w", id, err)
	}
	return set[0].SkuAttributes, nil
}

// classShard is one class's shard of a group, opened after its bytes were
// checked against the manifest.
type classShard struct {
	file *parquet.File
	// set is the column of x_CostroidAttrSetId.
	set int
	// read counts the row groups lookups have read.
	read atomic.Int64
}

func (b *Bundle) classShard(entry Shard) (*classShard, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if shard, ok := b.shards[entry.Path]; ok {
		return shard, nil
	}
	file, err := b.openChecked(entry, rowSchema)
	if err != nil {
		return nil, err
	}
	column, ok := file.Schema().Lookup("x_CostroidAttrSetId")
	if !ok {
		return nil, &ShardMismatch{Path: entry.Path, Reason: "no x_CostroidAttrSetId column"}
	}
	shard := &classShard{file: file, set: column.ColumnIndex}
	b.shards[entry.Path] = shard
	return shard, nil
}

// rows reads the rows whose set is among sets, or every row when sets is nil,
// and whose terms and tier are the query's. It reads only the row groups
// whose least and greatest set id can hold one of sets.
// candidateCap is the most prices a lookup collects. A lookup that matches
// more is refused once it has read one past it, before it holds them all: a
// savings plan lookup in EC2's shard of eu-central-1 that named no attribute
// held 2.8 GB collecting its 775,637 matches on 2026-12-15.
const candidateCap = 1000

// rows reads the prices of the sets and terms asked for, and stops at one
// past candidateCap.
func (s *classShard) rows(sets []int32, q Query) (out []Row, err error) {
	defer refusePanic(&err)
	terms := map[string]map[string]string{}
	batch := make([]Row, 512)
	for _, group := range s.file.RowGroups() {
		if sets != nil && !holdsSet(group.ColumnChunks()[s.set], sets) {
			continue
		}
		s.read.Add(1)
		reader := parquet.NewGenericRowGroupReader[Row](group)
		for {
			n, err := reader.Read(batch)
			for i := range batch[:n] {
				row := &batch[i]
				if sets != nil {
					if _, ok := slices.BinarySearch(sets, int32(row.AttrSetId)); !ok {
						continue
					}
				}
				stated, ok := terms[row.TermAttributes]
				if !ok {
					if err := json.Unmarshal([]byte(row.TermAttributes), &stated); err != nil {
						reader.Close()
						return nil, fmt.Errorf("price %s: %w", row.SkuPriceId, err)
					}
					terms[row.TermAttributes] = stated
				}
				if !termsHold(stated, row, q) || !tierHolds(row.QuantityTierMinimum, q.TierMinimum) {
					continue
				}
				out = append(out, *row)
				if len(out) > candidateCap {
					reader.Close()
					return out, nil
				}
			}
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				reader.Close()
				return nil, err
			}
		}
		reader.Close()
	}
	return out, nil
}

// termsHold says a row states every term asked for. PurchasePaymentModel is
// matched against its own column where the row's term attributes do not
// state it, as Azure's do not.
func termsHold(stated map[string]string, row *Row, q Query) bool {
	for key, value := range q.Term {
		got, ok := stated[key]
		if !ok && key == paymentModel && row.PurchasePaymentModel != nil {
			got = *row.PurchasePaymentModel
		}
		if got != value {
			return false
		}
	}
	return true
}

// paymentModel is the FOCUS column a --term can name.
const paymentModel = "PurchasePaymentModel"

// holdsSet says a row group's column of set ids can hold one of sets: its
// least and greatest id, from the column index parquet-go writes, enclose one.
// A row group with no index is read.
func holdsSet(chunk parquet.ColumnChunk, sets []int32) bool {
	index, err := chunk.ColumnIndex()
	if err != nil || index.NumPages() == 0 {
		return true
	}
	least, greatest := index.MinValue(0).Int64(), index.MaxValue(0).Int64()
	for page := 1; page < index.NumPages(); page++ {
		least, greatest = min(least, index.MinValue(page).Int64()), max(greatest, index.MaxValue(page).Int64())
	}
	from, _ := slices.BinarySearch(sets, int32(least))
	return from < len(sets) && int64(sets[from]) <= greatest
}

// tierHolds says whether a row's tier starts at the amount a query asks
// for, as numbers: Azure writes a tier's start as the API states it, which
// may be 3000.0. An empty ask holds for every tier.
func tierHolds(stated, asked string) bool {
	if asked == "" {
		return true
	}
	a, errA := decimal.Parse(stated)
	b, errB := decimal.Parse(asked)
	if errA != nil || errB != nil {
		return stated == asked
	}
	return a.Cmp(b) == 0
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

// ambiguous refuses rows that match alike, naming up to ten of them and the
// attributes that tell them apart. A term attribute is named with "term "
// before it, as describe writes it. With more, the rows are the first past
// candidateCap, and the refusal asks for a narrower query.
func (g *groupIndex) ambiguous(rows []Row, more bool) (*Refusal, error) {
	ids := make([]string, len(rows))
	differ := map[string]bool{}
	parsed := map[int64]map[string]string{}
	attributesOf := func(id int64) (map[string]string, error) {
		if attrs, ok := parsed[id]; ok {
			return attrs, nil
		}
		text, err := g.attributes(id)
		if err != nil {
			return nil, err
		}
		var attrs map[string]string
		if err := json.Unmarshal([]byte(text), &attrs); err != nil {
			return nil, fmt.Errorf("attribute set %d: %w", id, err)
		}
		parsed[id] = attrs
		return attrs, nil
	}
	first := &rows[0]
	firstAttrs, err := attributesOf(first.AttrSetId)
	if err != nil {
		return nil, err
	}
	var firstTerms map[string]string
	if err := json.Unmarshal([]byte(first.TermAttributes), &firstTerms); err != nil {
		return nil, err
	}
	termsOf := make([]map[string]string, len(rows))
	for n := range rows {
		row := &rows[n]
		ids[n] = row.SkuPriceId
		attrs, err := attributesOf(row.AttrSetId)
		if err != nil {
			return nil, err
		}
		var terms map[string]string
		if err := json.Unmarshal([]byte(row.TermAttributes), &terms); err != nil {
			return nil, err
		}
		termsOf[n] = terms
		differing(differ, "", firstAttrs, attrs)
		differing(differ, "term ", firstTerms, terms)
		if _, stated := terms[paymentModel]; !stated && !reflect.DeepEqual(row.PurchasePaymentModel, first.PurchasePaymentModel) {
			differ["term "+paymentModel] = true
		}
		if row.QuantityTierMinimum != first.QuantityTierMinimum {
			differ["QuantityTierMinimum"] = true
		}
	}
	slices.Sort(ids)
	deciding := slices.Sorted(maps.Keys(differ))
	order := make([]int, len(rows))
	for n := range order {
		order[n] = n
	}
	slices.SortFunc(order, func(a, b int) int { return strings.Compare(rows[a].SkuPriceId, rows[b].SkuPriceId) })
	matches := make([]Match, 0, min(len(rows), namedCandidates))
	for _, n := range order[:min(len(order), namedCandidates)] {
		row := &rows[n]
		match := Match{SkuPriceId: row.SkuPriceId, Values: make([]string, len(deciding))}
		for i, key := range deciding {
			switch term, isTerm := strings.CutPrefix(key, "term "); {
			case key == "QuantityTierMinimum":
				match.Values[i] = row.QuantityTierMinimum
			case isTerm && term == paymentModel && termsOf[n][term] == "" && row.PurchasePaymentModel != nil:
				match.Values[i] = *row.PurchasePaymentModel
			case isTerm:
				match.Values[i] = termsOf[n][term]
			default:
				match.Values[i] = parsed[row.AttrSetId][key]
			}
		}
		matches = append(matches, match)
	}
	named := ids
	if len(named) > namedCandidates {
		named = append(slices.Clone(ids[:namedCandidates]), fmt.Sprintf("and %d more", len(ids)-namedCandidates))
	}
	reason := fmt.Sprintf("%d prices match: %s", len(ids), strings.Join(named, ", "))
	if len(deciding) > 0 {
		reason += "; name one of " + strings.Join(deciding, ", ") + " to pick one"
	}
	if more {
		reason = fmt.Sprintf("more than %d prices match, and a lookup reads no more: narrow the query with --where or --term", candidateCap)
		if len(deciding) > 0 {
			reason += ", as by one of " + strings.Join(deciding[:min(len(deciding), namedCandidates)], ", ")
		}
		ids = nil
	}
	return &Refusal{Kind: Ambiguous, Reason: reason, Candidates: ids, Deciding: deciding, Matches: matches}, nil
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

// firstStart answers the earliest start of the rows that start after at,
// nil when none does.
func firstStart(rows []Row, at time.Time) *time.Time {
	var first *time.Time
	for _, row := range rows {
		if row.SkuPriceEffectiveStart == nil {
			continue
		}
		start, err := ParseTime(*row.SkuPriceEffectiveStart)
		if err == nil && at.Before(start) && (first == nil || start.Before(*first)) {
			first = &start
		}
	}
	return first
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
