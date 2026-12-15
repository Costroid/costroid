package prices

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// The shape of the largest shard a lookup reads: EC2's commitment prices in
// us-east-1, as AWS stated them on 2026-12-15. 122,327 products, each with
// about 1.2 kB of attributes, and 272,181 reservation prices on them.
const (
	shapeSets = 122_327
	shapeRows = 272_181
	// lookupBound is the most live heap a lookup may hold, from opening the
	// bundle to its answer.
	lookupBound = 128 << 20
)

// shapedBundle writes a bundle of that shape, with prices invented: product p
// states usageType TST-p, and has two or three reservation prices.
func shapedBundle(t *testing.T) string {
	t.Helper()
	out := t.TempDir()
	builder, err := NewBuilder(out)
	if err != nil {
		t.Fatal(err)
	}
	defer builder.Abort()
	group := builder.Group("aws", "AmazonEC2", "us-east-1", "https://pricing.example/index.csv", Classes)
	padding := strings.Repeat("an invented attribute ", 48)
	var object Object
	rows := 0
	for product := range shapeSets {
		row := testRow(fmt.Sprintf("SHAPESKU%08d", product), "m7i.large", "Linux", "0.1000000000")
		object.Add("Description", padding)
		object.Add("Instance Type", "m7i.large")
		object.Add("usageType", fmt.Sprintf("TST-%d", product))
		row.SkuAttributes, _ = object.Close()
		row.ChargeCategory, row.ChargeClass = ChargePurchase, ClassCommitment
		row.CommitmentDiscountCategory = Text(CommitmentUsage)
		row.PurchaseDurationType = Text("1 Year")
		for term := 0; term < 2+product%9/8*3 && rows < shapeRows; term++ {
			row.SkuPriceId = fmt.Sprintf("SHAPESKU%08d.TERM%d", product, term)
			row.PurchasePaymentModel = Text([]string{"No Upfront", "Partial Upfront", "All Upfront", "No Upfront", "All Upfront"}[term])
			object.Add("LeaseContractLength", "1yr")
			object.Add("PurchaseOption", *row.PurchasePaymentModel)
			object.Add("TermType", fmt.Sprintf("Reserved%d", term))
			row.TermAttributes, _ = object.Close()
			if err := group.Add(row); err != nil {
				t.Fatal(err)
			}
			rows++
		}
	}
	if err := group.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := builder.Finish(Manifest{Generator: Generator{Name: "costroid", Version: "test"}, BuiltAt: "2026-12-15T12:00:00Z", Request: Request{Provider: "aws"}}, nil); err != nil {
		t.Fatal(err)
	}
	return out
}

// livePeak runs do and answers the most live heap it held above where it
// began. Live heap is what the last collection kept; the collector runs at
// every 5% of growth meanwhile, so the figure follows what do holds.
func livePeak(do func()) int64 {
	defer debug.SetGCPercent(debug.SetGCPercent(5))
	// The second collection's figure leaves out what the first freed.
	runtime.GC()
	runtime.GC()
	sample := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
	metrics.Read(sample)
	base := sample[0].Value.Uint64()
	var peak atomic.Uint64
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(time.Millisecond)
		defer ticker.Stop()
		local := []metrics.Sample{{Name: sample[0].Name}}
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				metrics.Read(local)
				if v := local[0].Value.Uint64(); v > peak.Load() {
					peak.Store(v)
				}
			}
		}
	}()
	do()
	close(done)
	return int64(peak.Load()) - int64(base)
}

// TestALookupInTheLargestShardReadsOneRowGroupWithinItsBound opens a bundle of
// the largest shard's shape and looks up one price. The lookup reads the
// attribute table into postings and only the row groups that can hold the
// product asked for: its live heap stays under lookupBound, where reading
// every row held about 2 GB of a real shard.
func TestALookupInTheLargestShardReadsOneRowGroupWithinItsBound(t *testing.T) {
	if testing.Short() {
		t.Skip("writes a shard of 272,181 rows")
	}
	out := shapedBundle(t)
	var answer Answer
	var lookupErr error
	var bundle *Bundle
	held := livePeak(func() {
		var err error
		if bundle, err = Open(out, nil); err != nil {
			lookupErr = err
			return
		}
		answer, lookupErr = bundle.Lookup(Query{
			Provider: "aws", Service: "AmazonEC2", Region: "us-east-1", Class: ClassCommitment,
			Attributes: map[string]string{"usageType": "TST-61001"}, Term: map[string]string{"TermType": "Reserved1"}, At: december,
		})
	})
	if lookupErr != nil {
		t.Fatal(lookupErr)
	}
	if answer.Row.SkuPriceId != "SHAPESKU00061001.TERM1" || !strings.Contains(answer.Row.SkuAttributes, `"usageType":"TST-61001"`) {
		t.Errorf("the lookup gave %s with the attributes %.80s", answer.Row.SkuPriceId, answer.Row.SkuAttributes)
	}
	shard := bundle.shards[ShardPath("aws", "AmazonEC2", "us-east-1", ClassCommitment)]
	read, groups := shard.read.Load(), len(shard.file.RowGroups())
	t.Logf("read %d of %d row groups; the live heap peaked %d MB above where it began", read, groups, held>>20)
	if read > 2 {
		t.Errorf("the lookup read %d of the shard's %d row groups, and one product's prices sit in one or two", read, groups)
	}
	if held > lookupBound {
		t.Errorf("the live heap grew by %d MB, and the bound is %d MB", held>>20, lookupBound>>20)
	}
}

// TestALookupThatNamesNoAttributeIsRefusedWithinItsBound looks up the largest
// shard's shape with no attribute named, which matches every price: the
// lookup stops one past candidateCap and asks for a narrower query, within
// lookupBound.
func TestALookupThatNamesNoAttributeIsRefusedWithinItsBound(t *testing.T) {
	if testing.Short() {
		t.Skip("writes a shard of 272,181 rows")
	}
	out := shapedBundle(t)
	var lookupErr error
	held := livePeak(func() {
		bundle, err := Open(out, nil)
		if err != nil {
			lookupErr = err
			return
		}
		_, lookupErr = bundle.Lookup(Query{Provider: "aws", Service: "AmazonEC2", Region: "us-east-1", Class: ClassCommitment, At: december})
	})
	var refusal *Refusal
	if !errors.As(lookupErr, &refusal) || refusal.Kind != Ambiguous || !strings.HasPrefix(refusal.Reason, "more than 1000 prices match, and a lookup reads no more: narrow the query with --where or --term, as by one of ") {
		t.Fatalf("a lookup that names no attribute gave %v", lookupErr)
	}
	t.Logf("the live heap peaked %d MB above where it began: %s", held>>20, refusal.Reason)
	if held > lookupBound {
		t.Errorf("the live heap grew by %d MB, and the bound is %d MB", held>>20, lookupBound>>20)
	}
}

func TestABundleOfTheFirstLayoutIsRefusedNamingItsLayout(t *testing.T) {
	out := t.TempDir()
	m := writeBundle(t, out, invented, nil)
	path := filepath.Join(out, m.BundleID, ManifestFile)
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(text), Schema, "costroid.price-bundle/v1", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = Open(out, nil)
	var layout *LayoutMismatch
	if !errors.As(err, &layout) || layout.Schema != "costroid.price-bundle/v1" || !strings.Contains(err.Error(), "build it again") {
		t.Errorf("a bundle of the first layout gave %v, want a refusal that names its layout", err)
	}
}
