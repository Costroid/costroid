package estimate

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// copied answers the plan of a golden whose resources stand in as many modules
// as it takes to hold at least so many of them, and the number of modules.
func copied(t *testing.T, golden string, resources int) ([]byte, int) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata/plans", golden, "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	var whole map[string]any
	if err := json.Unmarshal(data, &whole); err != nil {
		t.Fatal(err)
	}
	configuration := whole["configuration"].(map[string]any)
	root, own := configuration["root_module"], whole["resource_changes"].([]any)
	copies := (resources + len(own) - 1) / len(own)
	calls, changes := map[string]any{}, make([]any, 0, copies*len(own))
	for n := range copies {
		name := fmt.Sprintf("team%05d", n)
		calls[name] = map[string]any{"source": "./" + name, "module": root}
		for _, change := range own {
			one := maps.Clone(change.(map[string]any))
			one["address"], one["module_address"] = "module."+name+"."+one["address"].(string), "module."+name
			changes = append(changes, one)
		}
	}
	configuration["root_module"], whole["resource_changes"] = map[string]any{"module_calls": calls}, changes
	delete(whole, "planned_values")
	delete(whole, "relevant_attributes")
	if data, err = json.Marshal(whole); err != nil {
		t.Fatal(err)
	}
	return data, copies
}

// heldAtMost runs do and answers the most heap that was in use at once, with
// the collector as a program has it.
func heldAtMost(do func()) uint64 {
	defer debug.SetGCPercent(debug.SetGCPercent(100))
	runtime.GC()
	var most atomic.Uint64
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		sample := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
		for ticker := time.Tick(5 * time.Millisecond); ; {
			select {
			case <-done:
				return
			case <-ticker:
				metrics.Read(sample)
				most.Store(max(most.Load(), sample[0].Value.Uint64()))
			}
		}
	}()
	do()
	close(done)
	<-stopped
	return most.Load()
}

// TestAPlanOfTenThousandResourcesIsPricedWithinItsBound prices 10,000
// resources, which is the plan of a large company's one root, in under 30
// seconds and 1 GiB. Each copy has the price of the golden by itself.
func TestAPlanOfTenThousandResourcesIsPricedWithinItsBound(t *testing.T) {
	if raceSlowdown != 1 || testing.Short() {
		t.Skip("measures a plan of 10,000 resources")
	}
	f := newFixture(t)
	alone := estimateOf(t, f, readPlan(t, "testdata/plans/asg-typical"), &usage.File{})
	_, each := alone.Totals()
	data, copies := copied(t, "asg-typical", 10_000)
	var result *Result
	started := time.Now()
	held := heldAtMost(func() { result = estimateOf(t, f, data, &usage.File{}) })
	took := time.Since(started)
	t.Logf("%d resources, %d MiB, in %s with %d MiB held at most", len(result.Resources), len(data)>>20, took.Round(100*time.Millisecond), held>>20)
	if took > 30*time.Second || held > 1<<30 {
		t.Errorf("the bound is 30 seconds and 1024 MiB")
	}
	if _, all := result.Totals(); all.Cmp(each.Mul(decimal.FromInt(int64(copies)))) != 0 {
		t.Errorf("%d copies cost %s, and one costs %s", copies, all, each)
	}
}

// TestTheResourcesOfATypeAreFoundOnce asks a plan of 20,000 resources for
// those of a type 20,000 times, as each of so many resources asks what else
// the plan holds. To look through the plan for each takes minutes.
func TestTheResourcesOfATypeAreFoundOnce(t *testing.T) {
	data, copies := copied(t, "asg-typical", 20_000/raceSlowdown)
	p, err := plan.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	asking := p.Resources[0]
	started := time.Now()
	for range p.Resources {
		if found := ofType(p, asking, "aws_vpc"); len(found) != 0 {
			t.Fatalf("the plan holds %d networks", len(found))
		}
	}
	if took := time.Since(started); took > time.Second {
		t.Errorf("asking took %s", took)
	}
	if found := ofType(p, asking, "aws_launch_template"); len(found) != 4*copies {
		t.Errorf("found %d launch templates of %d", len(found), 4*copies)
	}
}

// TestMappingsReadOncePriceEachPlanAsItsOwnDo prices every golden with one set
// that is made ready for each in turn, as the plans of a directory are, and
// again with a set that holds every mapping from the start.
func TestMappingsReadOncePriceEveryGoldenTheSame(t *testing.T) {
	f := newFixture(t)
	kept, err := mapping.Open(mappings.Files)
	if err != nil {
		t.Fatal(err)
	}
	for i, dir := range goldens(t) {
		if i%raceSlowdown != 0 {
			continue
		}
		p, err := plan.Parse(readPlan(t, dir))
		if err != nil {
			t.Fatal(err)
		}
		if err := kept.Ready(p.Types()); err != nil {
			t.Fatal(err)
		}
		file, results := usageOf(t, dir), [2]string{}
		for n, set := range []*mapping.Set{kept, f.mappings} {
			result, err := Run(Options{Plan: p, Mappings: set, Usage: file, Bundle: f.bundle, At: estimatetest.At})
			if err != nil {
				t.Fatal(err)
			}
			results[n] = summary(result)
		}
		if results[0] != results[1] {
			t.Errorf("%s: with mappings read once\n%s\nand with every mapping\n%s", filepath.Base(dir), results[0], results[1])
		}
	}
}
