package estimate

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
	"github.com/Costroid/costroid/internal/prices"
)

var update = flag.Bool("update", false, "rewrite each golden's want files")

// goldens are the plans under testdata/plans, which scripts/infra-goldens.sh
// writes from each directory's main.tf.
func goldens(t testing.TB) []string {
	t.Helper()
	dirs, err := filepath.Glob("testdata/plans/*")
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no golden plans: %v", err)
	}
	return dirs
}

// eachGolden holds every golden to check, several at a time, as they read
// one fixture and change nothing of it. Under the race detector it holds one
// golden in three: the check job holds them all, and the detector looks for
// what two goldens share, not for a price.
//
// The test itself runs beside the others that hold every golden. One plan can
// take as long as all of a test's others, and one test at a time would leave
// the other processors idle until it ends.
func eachGolden(t *testing.T, check func(t *testing.T, dir string)) {
	t.Helper()
	t.Parallel()
	// The group ends when its last golden does, so that a test can count
	// over all of them after it.
	t.Run("goldens", func(t *testing.T) {
		for i, dir := range goldens(t) {
			if i%raceSlowdown != 0 {
				continue
			}
			t.Run(filepath.Base(dir), func(t *testing.T) {
				t.Parallel()
				check(t, dir)
			})
		}
	})
}

type fixture struct {
	bundle   *prices.Bundle
	mappings *mapping.Set
}

// newFixture answers the price bundle and the mappings that the package's
// tests share. A test that changes the bundle opens one with ownFixture.
func newFixture(t testing.TB) fixture {
	t.Helper()
	sharedOnce.Do(func() { shared = ownFixture(t) })
	if shared.bundle == nil {
		t.Fatal("the first test to open the price bundle could not")
	}
	return shared
}

// ownFixture opens the bundle for one test alone, which has read none of its
// prices yet.
func ownFixture(t testing.TB) fixture {
	t.Helper()
	builtOnce.Do(func() { estimatetest.BundleIn(t, builtBundle) })
	bundle, err := prices.Open(builtBundle, nil)
	if err != nil {
		t.Fatal(err)
	}
	set, err := shipped()
	if err != nil {
		t.Fatal(err)
	}
	return fixture{bundle, set}
}

// builtBundle is the directory of the price bundle every fixture opens. The
// first builds it, as to build it for each test is most of what the
// package's tests cost. shared is that bundle opened once: it keeps the
// prices it has read, and to read them again for each test is most of what is
// left.
var (
	builtBundle string
	builtOnce   sync.Once
	shared      fixture
	sharedOnce  sync.Once
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "costroid-estimate-")
	if err != nil {
		panic(err)
	}
	builtBundle = dir
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// shipped is the shipped mappings, read once for the package's tests: an
// estimate changes none of them, and to compile them is most of what a
// fixture costs.
var shipped = sync.OnceValues(func() (*mapping.Set, error) { return mapping.Load(mappings.Files, nil) })

// run estimates a golden's plan, with its usage file when it has one.
func (f fixture) run(t testing.TB, dir string) (*Result, []byte) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	return f.runPlan(t, dir, data), data
}

// runPlan estimates a plan with the usage file of the golden in dir.
func (f fixture) runPlan(t testing.TB, dir string, data []byte) *Result {
	t.Helper()
	p, err := plan.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	file := &usage.File{}
	if text, err := os.ReadFile(filepath.Join(dir, "usage.yaml")); err == nil {
		if file, err = usage.Parse(text); err != nil {
			t.Fatal(err)
		}
	}
	result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: estimatetest.At})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// summary is what a person checks a golden by: each resource's parts, their
// quantity, unit price and cost, and what was left out.
func summary(r *Result) string {
	var b strings.Builder
	before, after := r.Totals()
	fmt.Fprintf(&b, "month %s, %d hours; before %s, after %s\n", r.Start.Format("2006-01"), r.Hours, before, after)
	for _, resource := range r.Sorted() {
		fmt.Fprintf(&b, "%s", resource.Address)
		if resource.Deleted {
			b.WriteString(" (deleted)")
		}
		b.WriteString("\n")
		if resource.Unsupported != "" {
			fmt.Fprintf(&b, "  unsupported: %s\n", resource.Unsupported)
		}
		if resource.Free != "" {
			fmt.Fprintf(&b, "  free: %s\n", strings.TrimSpace(resource.Free+" "+resource.PartOf))
		}
		if resource.ByUse {
			b.WriteString("  no fixed monthly charge\n")
		}
		for _, side := range []struct {
			name  string
			parts []Priced
		}{{"before", resource.Before}, {"after", resource.After}} {
			for _, p := range side.parts {
				fmt.Fprintf(&b, "  %s %s: %s %s x %s USD = %s USD, %s in %s, %s", side.name, p.Component, p.Quantity, p.Unit, p.UnitPrice, p.Cost, p.SkuPriceID, p.Region, p.Quality)
				if len(p.Reasons) > 0 {
					fmt.Fprintf(&b, ": %s", strings.Join(p.Reasons, ", "))
				}
				b.WriteString("\n")
			}
		}
		for _, left := range resource.LeftOut {
			state := "left out"
			switch {
			case left.Elsewhere && left.On != "":
				state = "priced on " + left.On + ","
			case left.Elsewhere:
				state = "priced elsewhere"
			case left.Note:
				state = "note on"
			}
			fmt.Fprintf(&b, "  %s %s: %s\n", state, left.Component, left.Reason)
		}
	}
	return b.String()
}

func rowsOf(t testing.TB, r *Result, data []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	w := focus.NewWriter(&out)
	for _, row := range r.Rows(RowOptions{Source: "infrastructure", Plan: data}) {
		if err := w.Write(row); err != nil {
			t.Fatal(err)
		}
	}
	return out.Bytes()
}

// wants are the files a golden plan's result writes. They name its bundle by
// fixed words, so that a new fixture price changes the goldens it prices and
// no other. TestTheRowsNameTheBundleTheyCameFrom holds the real names.
func wants(t testing.TB, r *Result, data []byte) map[string][]byte {
	t.Helper()
	named := *r
	named.BundleID, named.ManifestSHA256 = "fixture-bundle", "fixture-manifest"
	return map[string][]byte{
		"want.txt":   []byte(strings.ReplaceAll(summary(r), "bundle "+r.BundleID, "bundle "+named.BundleID)),
		"want.jsonl": rowsOf(t, &named, data),
	}
}

// TestTheRowsNameTheBundleTheyCameFrom reads the manifest of the bundle the
// goldens are priced from: each row's tag and description name its id and
// the SHA-256 of the file.
func TestTheRowsNameTheBundleTheyCameFrom(t *testing.T) {
	f := newFixture(t)
	manifest, err := os.ReadFile(filepath.Join(f.bundle.Dir, prices.ManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	var stated struct {
		BundleID string `json:"bundle_id"`
	}
	if err := json.Unmarshal(manifest, &stated); err != nil || stated.BundleID == "" {
		t.Fatalf("the manifest names no bundle: %v", err)
	}
	id, sum := stated.BundleID, fmt.Sprintf("%x", sha256.Sum256(manifest))
	result, data := f.run(t, filepath.Join("testdata", "plans", "update"))
	rows := result.Rows(RowOptions{Source: "infrastructure", Plan: data})
	if len(rows) == 0 {
		t.Fatal("the update golden writes no row")
	}
	for _, row := range rows {
		if want := id + "@sha256:" + sum; row.Tags[focus.TagPriceBundle] != want {
			t.Errorf("a row's tag names the bundle %q, want %q", row.Tags[focus.TagPriceBundle], want)
		}
		if want := "Estimated from price bundle " + id + " (manifest sha256 " + sum + "), "; !strings.Contains(row.ChargeDescription, want) {
			t.Errorf("a row says %q, want %q in it", row.ChargeDescription, want)
		}
	}
}

// TestTheGoldenPlansPriceAsTheirWantFilesSay prices each golden plan against
// the invented bundle and compares the summary and the rows with the files
// beside the plan. go test -run Golden -update rewrites them, and the diff is
// then read by eye against the invented prices.
func TestTheGoldenPlansPriceAsTheirWantFilesSay(t *testing.T) {
	f := newFixture(t)
	eachGolden(t, func(t *testing.T, dir string) {
		result, data := f.run(t, dir)
		for name, got := range wants(t, result, data) {
			path := filepath.Join(dir, name)
			if *update {
				if err := os.WriteFile(path, got, 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("%s differs:\n%s", path, got)
			}
		}
	})
}

// TestTheVolumesOfAnImageAreNotCalledGuessed prices servers whose image the plan
// holds. A server that maps no device of its own gets the volumes the image
// states, so no default was taken for them.
func TestTheVolumesOfAnImageAreNotCalledGuessed(t *testing.T) {
	result, _ := newFixture(t).run(t, filepath.Join("testdata", "plans", "image-volumes"))
	seen := map[string]int{}
	for _, resource := range result.Resources {
		if !strings.HasPrefix(resource.Address, "aws_instance.") && !strings.HasPrefix(resource.Address, "aws_spot_instance_request.") {
			continue
		}
		for _, part := range resource.After {
			if !strings.HasPrefix(part.Component, "image volume") {
				continue
			}
			seen[resource.Address]++
			if part.Quality != mapping.Complete {
				t.Errorf("%s: %s is %s: %q", resource.Address, part.Component, part.Quality, part.Reasons)
			}
		}
	}
	for _, address := range []string{"aws_instance.all", "aws_instance.mapped", "aws_spot_instance_request.all"} {
		if seen[address] == 0 {
			t.Errorf("%s has no volume of its image", address)
		}
	}
}

// TestTheNameOfSeveralPartsFitsTheNote names the parts that one value decides on.
// The report refuses a note that holds a name longer than a part's can be, and
// with it every part the estimate leaves out.
func TestTheNameOfSeveralPartsFitsTheNote(t *testing.T) {
	const first, later = "insights retention first month", "insights retention later months"
	for want, names := range map[string][]string{
		first:                       {first},
		"storage and iops":          {"storage", "iops"},
		first + " and 1 more part":  {first, later},
		first + " and 2 more parts": {first, later, "storage"},
	} {
		if got := partsInWords(names); got != want || len(got) > focusfile.MaxPartName {
			t.Errorf("%q are named %q, want %q", names, got, want)
		}
	}
	f := newFixture(t)
	eachGolden(t, func(t *testing.T, dir string) {
		result, _ := f.run(t, dir)
		for _, resource := range result.Resources {
			names := slices.Clone(resource.Unpriced)
			for _, part := range resource.NoPrice {
				names = append(names, part.Part)
			}
			for _, name := range names {
				if len(name) > focusfile.MaxPartName {
					t.Errorf("%s: the note cannot hold %q", resource.Address, name)
				}
			}
		}
	})
}

// bundleNames are the names of a bundle in a row's ChargeDescription.
var bundleNames = regexp.MustCompile(`price bundle [0-9a-f]{16} \(manifest sha256 [0-9a-f]{64}\)`)

// TestTheInfrastructurePageQuotesAGoldenRow holds the ChargeDescription the
// page shows to the row the update golden writes, but for the names of the
// bundle, which are those of the day the page was written.
func TestTheInfrastructurePageQuotesAGoldenRow(t *testing.T) {
	page, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "infrastructure.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, after, found := strings.Cut(string(page), "### Quality\n")
	_, block, _ := strings.Cut(after, "```text\n")
	shown, _, _ := strings.Cut(block, "\n```")
	if !found || shown == "" {
		t.Fatal("docs/infrastructure.md shows no row under Quality")
	}
	rows, err := os.ReadFile(filepath.Join("testdata", "plans", "update", "want.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	quoted := bundleNames.ReplaceAllString(shown, "price bundle fixture-bundle (manifest sha256 fixture-manifest)")
	if quoted == shown || !bytes.Contains(rows, []byte(`"ChargeDescription":"`+quoted+`"`)) {
		t.Errorf("the page shows %q, and the update golden writes no such row", shown)
	}
	if notes := focusfile.ReadNotes(shown); !strings.Contains(shown, "quality assumed_usage: operating_system defaulted to Linux; ") || notes.Change == nil {
		t.Errorf("the page's row reads back as %+v", notes)
	}
}

func TestAValueEndsAfterTheLocationsPrefixAndNoOtherWord(t *testing.T) {
	values := []string{"EUC1-LoadBalancerUsage", "EUC1-TS-LoadBalancerUsage", "EUC1-Outposts-LoadBalancerUsage", "EUC1-LCUUsage"}
	if got := ending(slices.Clone(values), "LoadBalancerUsage"); !slices.Equal(got, []string{"EUC1-LoadBalancerUsage"}) {
		t.Errorf("Frankfurt's values give %q", got)
	}
	virginia := []string{"LoadBalancerUsage", "TS-LoadBalancerUsage", "Outposts-LoadBalancerUsage"}
	if got := ending(slices.Clone(virginia), "LoadBalancerUsage"); !slices.Equal(got, []string{"LoadBalancerUsage"}) {
		t.Errorf("us-east-1's values, with no prefix, give %q", got)
	}
	if got := ending(slices.Clone(values), "TS-LoadBalancerUsage"); !slices.Equal(got, []string{"EUC1-TS-LoadBalancerUsage"}) {
		t.Errorf("a suffix of two words gives %q", got)
	}
}

// TestExtendedSupportFollowsTheVersionsDates prices the typical EKS golden
// in the months around 1.34's dates. Standard support ends at the start of
// 2 December 2026, so December pays extended support for its 720 hours from
// then, whatever moment of December --at names, and November none; January
// 2027 pays all 744. Extended support ends at the start of 2 December 2027,
// so that December pays its first 24 hours and names the rest, which AWS
// upgrades, and January 2028 pays none.
func TestExtendedSupportFollowsTheVersionsDates(t *testing.T) {
	f := newFixture(t)
	data, err := os.ReadFile(filepath.Join("testdata", "plans", "eks-typical", "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := plan.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ at, want string }{
		{"2026-11-30T23:59:59Z", "cluster hours 720"},
		{"2026-12-01T00:00:00Z", "cluster hours 744, extended support 720"},
		{"2026-12-02T00:00:00Z", "cluster hours 744, extended support 720"},
		{"2026-12-31T23:59:59Z", "cluster hours 744, extended support 720"},
		{"2027-01-15T12:00:00Z", "cluster hours 744, extended support 744"},
		{"2027-11-15T12:00:00Z", "cluster hours 720, extended support 720"},
		{"2027-12-01T00:00:00Z", "cluster hours 744, extended support 24; left out support after extended support"},
		{"2027-12-31T23:59:59Z", "cluster hours 744, extended support 24; left out support after extended support"},
		{"2028-01-15T12:00:00Z", "cluster hours 744; left out support after extended support"},
	} {
		moment, _ := time.Parse(time.RFC3339, c.at)
		r, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: moment})
		if err != nil {
			t.Fatal(err)
		}
		for _, resource := range r.Resources {
			if resource.Address != "aws_eks_cluster.legacy" {
				continue
			}
			var parts, left []string
			for _, part := range resource.After {
				parts = append(parts, part.Component+" "+part.Quantity.String())
			}
			for _, l := range resource.LeftOut {
				left = append(left, "left out "+l.Component)
			}
			got := strings.Join(parts, ", ")
			if len(left) > 0 {
				got += "; " + strings.Join(left, ", ")
			}
			if got != c.want {
				t.Errorf("at %s: %s, want %s", c.at, got, c.want)
			}
		}
	}
}

// TestAReasonNamesNoEmptyPlace holds the sentence of a price that is looked up
// in no location or by no other attribute to say neither.
func TestAReasonNamesNoEmptyPlace(t *testing.T) {
	for got, want := range map[string]string{
		pricesOf("Compute Engine", ""):             "the prices of Compute Engine",
		pricesOf("Compute Engine", "europe-west1"): "the prices of Compute Engine in europe-west1",
		forWhere(nil): "",
		forWhere(map[string]string{"b": "2", "a": "1"}): " for a=1, b=2",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
