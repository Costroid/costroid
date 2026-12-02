package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"path"
	"slices"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	catalogdata "github.com/Costroid/costroid/catalog"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

// earlierAnswers is the SHA-256 of what each release before 0.4.4 answers,
// as earlierAnswersOf writes it, recorded before a row that follows another
// price stopped reaching back before its own start.
var earlierAnswers = map[string]string{
	"0.1.0": "c4cfa182b7494d9235e968d8ef37da5be943acf5ddae22d85b90f31d9e9ecba3",
	"0.2.0": "b95af96a54f75d5595b0b8227b535ebeb7cc0b37287d40cdbd3e08fce26ed79f",
	"0.3.0": "aa78f6953a566d6c2537113aee9a49a80f53ce86108046715e8d328cff5b68df",
	"0.4.1": "8dfea7d0d2a6780294817a2cbf3add2661300c999a8f82567f93b3576b1c0db6",
	"0.4.2": "4f732fd8904c908bc8053a9ad8c987658687164abab97604464ec44683b24f85",
	"0.4.3": "0251fa012927642cc594afdc1df61c1fda6943d2d9f3b89f93cd4849bbd6c6ea",
}

// earlierAnswersOf prices each unit_price row's own model, tier, class and
// context tier in a release on 2026-10-01, before every release, on the row's
// first day and on its last, which is the day before its end or 2030-01-01,
// one line an answer, and the number of lookups.
func earlierAnswersOf(t *testing.T, c *Catalog) (string, int) {
	t.Helper()
	answers, lookups := sha256.New(), 0
	for _, provider := range []string{"anthropic", "cursor", "github-copilot", "google", "openai"} {
		s := c.sheets[provider]
		if s == nil {
			continue
		}
		for i := range s.Rows {
			r := &s.Rows[i]
			if r.RowType != "unit_price" {
				continue
			}
			last := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
			if r.EffectiveEnd != nil {
				last = day(t, *r.EffectiveEnd).AddDate(0, 0, -1)
			}
			for _, at := range []time.Time{time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), firstDay(t, r), last} {
				q := Query{Provider: provider, Model: r.ModelID, Class: focus.TokenClass(r.TokenClass), ServiceTier: r.ServiceTier,
					Region: RegionGlobal, ContextInputTokens: insideTier(r), At: at}
				got, err := c.Lookup(q)
				lookups++
				fmt.Fprintf(answers, "%s %s %s %s %d %s: %s %s %t %q %v\n", provider, r.ModelID, r.ServiceTier, r.TokenClass, q.ContextInputTokens,
					at.Format(dayLayout), got.SkuPriceID, got.ListUnitPrice, got.Fallback, got.EndedOn, err)
			}
		}
	}
	return hex.EncodeToString(answers.Sum(nil)), lookups
}

// TestEarlierReleasesAnswerAsTheyDid holds releases 0.1.0 to 0.4.3 to the
// answers they gave before a row that follows an ended price stopped holding
// before its own start: none of them carries such a row, so every one of their
// 24,318 lookups answers as it did.
func TestEarlierReleasesAnswerAsTheyDid(t *testing.T) {
	total := 0
	for _, version := range []string{"0.1.0", "0.2.0", "0.3.0", "0.4.1", "0.4.2", "0.4.3"} {
		got, lookups := earlierAnswersOf(t, embedded(t, version))
		if got != earlierAnswers[version] {
			t.Errorf("release %s answers %s, recorded %s", version, got, earlierAnswers[version])
		}
		total += lookups
	}
	if total != 24318 {
		t.Errorf("%d lookups, want 24318", total)
	}
}

// reordered parses an embedded release with each sheet's rows put in the
// order arrange gives them.
func reordered(t *testing.T, version string, arrange func(rows []json.RawMessage)) *Catalog {
	t.Helper()
	names, err := fs.Glob(catalogdata.Sheets, version+"/*.json")
	if err != nil {
		t.Fatal(err)
	}
	release := fstest.MapFS{}
	for _, name := range names {
		data, err := fs.ReadFile(catalogdata.Sheets, name)
		if err != nil {
			t.Fatal(err)
		}
		var sheet map[string]json.RawMessage
		if err := json.Unmarshal(data, &sheet); err != nil {
			t.Fatal(err)
		}
		var rows []json.RawMessage
		if err := json.Unmarshal(sheet["rows"], &rows); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		arrange(rows)
		if sheet["rows"], err = json.Marshal(rows); err != nil {
			t.Fatal(err)
		}
		if data, err = json.Marshal(sheet); err != nil {
			t.Fatal(err)
		}
		release[path.Base(name)] = &fstest.MapFile{Data: data}
	}
	c, err := Parse(version, release)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

var (
	reversedMu sync.Mutex
	reversed   = map[string]*Catalog{}
)

// reversedRelease is an embedded release with each sheet's rows in reverse
// order, parsed once for the test binary.
func reversedRelease(t *testing.T, version string) *Catalog {
	t.Helper()
	reversedMu.Lock()
	defer reversedMu.Unlock()
	if c, ok := reversed[version]; ok {
		return c
	}
	c := reordered(t, version, slices.Reverse[[]json.RawMessage])
	reversed[version] = c
	return c
}

// rowIndex is the place of the row with the id in the sheet, -1 when the
// sheet holds none.
func rowIndex(s *sheet, id string) int {
	return slices.IndexFunc(s.Rows, func(r row) bool { return r.SkuPriceID == id })
}

// shuffleSeed orders the rows of the shuffled release.
const shuffleSeed = 20261201

// TestALookupAnswersTheSameInAnyRowOrder holds the lookup to the dates of
// release 0.4.4's rows, not their order. Read as each row holding from any day
// when it starts by its sheet's date, 114 pairs of rows would both price one
// query on each day before 2026-12-01: a price that ended on 2026-12-01 and
// the price that follows it from that day. For each pair, on 2026-11-01, on
// 2026-11-30 and on 2026-12-01, the release in file order, with every sheet's
// rows reversed, and with them shuffled by shuffleSeed answers the same row:
// the earlier price before the follower's start, and the follower from it.
func TestALookupAnswersTheSameInAnyRowOrder(t *testing.T) {
	const version = "0.4.4"
	inFile := embedded(t, version)
	orders := map[string]*Catalog{
		"file order": inFile,
		"reversed":   reordered(t, version, slices.Reverse[[]json.RawMessage]),
		"shuffled": reordered(t, version, func(rows []json.RawMessage) {
			shuffle := rand.New(rand.NewPCG(shuffleSeed, 0))
			shuffle.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
		}),
	}
	anyDay := func(s *sheet, r *row) string {
		if r.EffectiveStart > s.SheetDate {
			return r.EffectiveStart
		}
		return ""
	}
	pairs, checked := 0, 0
	for provider, s := range inFile.sheets {
		for i := range s.Rows {
			for j := i + 1; j < len(s.Rows); j++ {
				a, b := &s.Rows[i], &s.Rows[j]
				if a.RowType != "unit_price" || b.RowType != "unit_price" || a.ModelID != b.ModelID || a.ServiceTier != b.ServiceTier ||
					a.RegionID != b.RegionID || a.TokenClass != b.TokenClass || !overlapsInContext(a, b) {
					continue
				}
				start := max(anyDay(s, a), anyDay(s, b))
				if (a.EffectiveEnd != nil && *a.EffectiveEnd <= start) || (b.EffectiveEnd != nil && *b.EffectiveEnd <= start) {
					continue
				}
				pairs++
				earlier, follower := a, b
				if b.EffectiveEnd != nil && *b.EffectiveEnd == a.EffectiveStart {
					earlier, follower = b, a
				}
				if earlier.EffectiveEnd == nil || *earlier.EffectiveEnd != follower.EffectiveStart {
					t.Fatalf("%s: %s and %s are not a price and the one that follows it", provider, a.SkuPriceID, b.SkuPriceID)
				}
				var tokens int64
				for _, low := range []*int64{a.ContextTierMinInputTokens, b.ContextTierMinInputTokens} {
					if low != nil {
						tokens = max(tokens, *low+1)
					}
				}
				for on, want := range map[string]*row{"2026-11-01": earlier, "2026-11-30": earlier, "2026-12-01": follower} {
					q := Query{Provider: provider, Model: a.ModelID, Class: focus.TokenClass(a.TokenClass), ServiceTier: a.ServiceTier,
						Region: RegionGlobal, ContextInputTokens: tokens, At: day(t, on)}
					for order, c := range orders {
						got, err := c.Lookup(q)
						if err != nil {
							t.Fatal(err)
						}
						if got.Fallback || got.SkuPriceID != want.SkuPriceID || got.ListUnitPrice.Cmp(decimal.MustParse(want.ListUnitPrice)) != 0 {
							t.Errorf("%s in %s on %s: %s at %s, fallback %t; want %s at %s", a.SkuPriceID, order, on, got.SkuPriceID, got.ListUnitPrice, got.Fallback, want.SkuPriceID, want.ListUnitPrice)
						}
						checked++
					}
				}
			}
		}
	}
	if pairs != 114 || checked != 114*3*3 {
		t.Errorf("%d pairs and %d lookups, want 114 and %d", pairs, checked, 114*3*3)
	}
}

// TestARowFollowsOnlyAPriceInAContextTierThatMeetsItsOwn holds which earlier
// price a row follows. In a sheet dated 2026-11-21, model m's price up to
// 1,000 input tokens ended on 2026-11-15, and its price above 1,000 tokens
// starts on 2026-11-21 with nothing before it in its own tier, so it still
// holds on 2026-11-01. Model n's price up to 1,000 tokens ended on 2026-11-15
// and its price for every input starts on 2026-11-15, so it follows the ended
// price and holds from its start only: before it, n is priced at the fallback.
func TestARowFollowsOnlyAPriceInAContextTierThatMeetsItsOwn(t *testing.T) {
	c, err := Parse("0.0.1", fstest.MapFS{"openai-2026-11-21.json": {Data: []byte(`{"Provider":"openai","ServiceProviderName":"OpenAI","SheetDate":"2026-11-21","rows":[
{"RowType":"unit_price","SkuPriceId":"m:to-1000","ModelId":"m","RegionId":"global","ServiceTier":"standard","ContextTierMaxInputTokens":1000,"TokenClass":"output","ListUnitPrice":"8","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-01","EffectiveEnd":"2026-11-15"},
{"RowType":"unit_price","SkuPriceId":"m:over-1000","ModelId":"m","RegionId":"global","ServiceTier":"standard","ContextTierMinInputTokens":1000,"TokenClass":"output","ListUnitPrice":"12","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-21","EffectiveEnd":null},
{"RowType":"unit_price","SkuPriceId":"n:to-1000","ModelId":"n","RegionId":"global","ServiceTier":"standard","ContextTierMaxInputTokens":1000,"TokenClass":"output","ListUnitPrice":"8","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-01","EffectiveEnd":"2026-11-15"},
{"RowType":"unit_price","SkuPriceId":"n:all","ModelId":"n","RegionId":"global","ServiceTier":"standard","TokenClass":"output","ListUnitPrice":"10","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-15","EffectiveEnd":null},
{"RowType":"fallback","SkuPriceId":"openai:fallback:output","TokenClass":"output","ListUnitPrice":"600","PricingUnit":"1000000 Tokens","FallbackBasis":"m:over-1000","EffectiveStart":"2026-11-01","EffectiveEnd":null}]}`)}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		model, on string
		tokens    int64
		want      string
	}{
		{"m", "2026-11-01", 1001, "m:over-1000"},
		{"m", "2026-11-14", 1000, "m:to-1000"},
		{"n", "2026-11-14", 2000, "openai:fallback:output"},
		{"n", "2026-11-14", 1000, "n:to-1000"},
		{"n", "2026-11-15", 1000, "n:all"},
	} {
		q := query(ProviderOpenAI, tc.model, focus.Output)
		q.ContextInputTokens, q.At = tc.tokens, day(t, tc.on)
		got, err := c.Lookup(q)
		if err != nil || got.SkuPriceID != tc.want {
			t.Errorf("%s at %d tokens on %s: %s, %v; want %s", tc.model, tc.tokens, tc.on, got.SkuPriceID, err, tc.want)
		}
	}
}
