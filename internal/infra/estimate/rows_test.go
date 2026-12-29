package estimate

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"unicode/utf8"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/usage"
)

func TestADescriptionPastTheContractDropsReasonsFromTheEnd(t *testing.T) {
	var reasons []string
	for range 12 {
		reasons = append(reasons, "availability_zone is not known until apply, so the prices are eu-central-1's")
	}
	notes := focusfile.Notes{Priced: &focusfile.Priced{BundleID: "0123456789abcdef", ManifestSHA256: strings.Repeat("a", 64), Quality: "defaulted_attribute"}}
	text := describe("aws_instance.web", notes, reasons)
	if utf8.RuneCountInString(text) > focusfile.MaxText || !strings.Contains(text, " more") {
		t.Errorf("%d characters: %s", utf8.RuneCountInString(text), text)
	}
	if !strings.Contains(text, "quality defaulted_attribute: ") || focusfile.Resource(text) != "aws_instance.web" {
		t.Errorf("%s names the resource %q", text, focusfile.Resource(text))
	}
	long := describe("module.a."+strings.Repeat("x", 600), notes, []string{"a; b"})
	if utf8.RuneCountInString(long) > focusfile.MaxText || strings.Contains(strings.TrimPrefix(long, "resource name "), "; b") {
		t.Errorf("a long address gave %d characters: %s", utf8.RuneCountInString(long), long)
	}
}

func TestTwoLongAddressesThatShareTheirStartNameTwoResources(t *testing.T) {
	notes := focusfile.Notes{Priced: &focusfile.Priced{BundleID: "0123456789abcdef", ManifestSHA256: strings.Repeat("a", 64), Quality: "complete"}}
	start := "module.edge." + strings.Repeat("x", 280)
	a := focusfile.Resource(describe(start+`["a"]`, notes, nil))
	b := focusfile.Resource(describe(start+`["b"]`, notes, nil))
	if a == b {
		t.Fatalf("two addresses read back as one name: %s", a)
	}
	for _, name := range []string{a, b} {
		if utf8.RuneCountInString(name) != keptAddress+16 || !strings.HasPrefix(name, start[:keptAddress]+"...#") {
			t.Errorf("a long address reads back as %q", name)
		}
	}
	if short := focusfile.Resource(describe("aws_instance.web", notes, nil)); short != "aws_instance.web" {
		t.Errorf("a short address reads back as %q", short)
	}
}

func TestAResourceInALocalZoneIsPricedThereAndAnUnknownZoneInItsRegion(t *testing.T) {
	f := newFixture(t)
	result, _ := f.run(t, "testdata/plans/istanbul")
	for _, resource := range result.Resources {
		for _, part := range resource.After {
			if part.Region != "eu-central-1-ist-1" {
				t.Errorf("%s %s is priced in %s", resource.Address, part.Component, part.Region)
			}
		}
	}
	result, _ = f.run(t, "testdata/plans/minimal")
	compute := result.Resources[0].After[0]
	if compute.Region != "eu-central-1" || !strings.Contains(strings.Join(compute.Reasons, ", "), "the zone of the subnets defaulted to eu-central-1") {
		t.Errorf("an unknown zone gave %+v", compute)
	}
}

func TestARemovedResourceStatesWhatItCostAndARowAtZero(t *testing.T) {
	f := newFixture(t)
	result, data := f.run(t, "testdata/plans/update")
	rows := result.Rows(RowOptions{Source: "infrastructure", Plan: data})
	removed := rows[0]
	notes := focusfile.ReadNotes(removed.ChargeDescription)
	if removed.SkuMeter != "storage, no longer used" || removed.SkuID == "unknown" || removed.Tags[focus.TagSkuMonthlyChange] != "-4" || removed.ListCost.Sign() != 0 || notes.Prior.String() != "4" || notes.Change.String() != "-4" || notes.Resources != 3 {
		t.Errorf("the removed volume's row: %s %s %s", removed.SkuMeter, removed.ListCost, removed.ChargeDescription)
	}
}

func TestAPriceAttributesMarkedSensitivePickAreNeverNamed(t *testing.T) {
	f := newFixture(t)
	doc := readDocument(t, "testdata/plans/minimal")
	change := doc.changes()[0]
	inner := change["change"].(map[string]any)
	after := inner["after"].(map[string]any)
	after["instance_type"] = "secret9.large"
	inner["after_sensitive"] = map[string]any{"instance_type": true}
	result := estimateOf(t, f, doc.with([]map[string]any{change}), &usage.File{})
	resource := result.Resources[0]
	if len(resource.LeftOut) == 0 {
		t.Fatalf("an instance type no price states was priced: %+v", resource)
	}
	for _, left := range resource.LeftOut {
		if strings.Contains(left.Reason, "secret9") {
			t.Errorf("a sensitive value was named: %s", left.Reason)
		}
	}
	if !strings.Contains(resource.LeftOut[0].Reason, "sensitive") {
		t.Errorf("the reason is %q", resource.LeftOut[0].Reason)
	}
}

// TestAPriceInAnotherUnitThanTheMappingsIsLeftOut changes the unit the
// instance's compute part asks for: the price the bundle answers states
// Hours, so the part is left out, never priced in a unit it does not state.
func TestAPriceInAnotherUnitThanTheMappingsIsLeftOut(t *testing.T) {
	f := newFixture(t)
	files := fstest.MapFS{}
	err := fs.WalkDir(mappings.Files, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(mappings.Files, path)
		if strings.HasSuffix(path, "aws_instance.yaml") {
			data = []byte(strings.Replace(string(data), "unit: Hours", "unit: Days", 1))
		}
		files[path] = &fstest.MapFile{Data: data}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.mappings, err = mapping.Load(files, nil); err != nil {
		t.Fatal(err)
	}
	result, _ := f.run(t, "testdata/plans/minimal")
	resource := result.Resources[0]
	if len(resource.After) != 0 || len(resource.LeftOut) == 0 || !strings.Contains(resource.LeftOut[0].Reason, "states the unit Hours, and the mapping prices Days") {
		t.Errorf("a part in another unit gave %+v", resource)
	}
}

// changedPlan is the update golden's plan with text of its resource changes
// replaced, each old text by the new one after it.
func changedPlan(t *testing.T, replace ...string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "plans", "update", "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]json.RawMessage
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	changes := string(document["resource_changes"])
	for n := 0; n < len(replace); n += 2 {
		if !strings.Contains(changes, replace[n]) {
			t.Fatalf("the plan does not hold %s", replace[n])
		}
		changes = strings.ReplaceAll(changes, replace[n], replace[n+1])
	}
	document["resource_changes"] = json.RawMessage(changes)
	if data, err = json.Marshal(document); err != nil {
		t.Fatal(err)
	}
	return data
}

// TestAPartPricedOnOneSideIsLeftOutOfTheIncreaseAndNamed changes the type of
// an instance to one the prices do not hold, from one, and the type of a
// resource to one no mapping prices: what the change adds is then not known.
func TestAPartPricedOnOneSideIsLeftOutOfTheIncreaseAndNamed(t *testing.T) {
	f := newFixture(t)
	usage := usageOf(t, filepath.Join("testdata", "plans", "update"))
	for name, tc := range map[string]struct {
		replace   []string
		increase  string
		unpriced  map[string][]string
		afterOnly []string
		// atSkus is the change at the SKU of each row of the instance, empty
		// where the row states none.
		atSkus map[string]string
	}{
		"a price on both sides": {nil, "-18.88", nil, nil, map[string]string{"compute": "59.52", "root volume": "0", "compute, no longer used": "-74.4"}},
		"no price after the change": {
			[]string{`"instance_type":"c7i.large"`, `"instance_type":"m7zz.large"`}, "-4",
			map[string][]string{"aws_instance.app": {"compute"}}, nil,
			map[string]string{"root volume": "0"},
		},
		"no price before the change": {
			[]string{`"instance_type":"m7i.large"`, `"instance_type":"m7zz.large"`}, "-4",
			map[string][]string{"aws_instance.app": {"compute"}}, []string{"compute"},
			map[string]string{"compute": "", "root volume": "0"},
		},
		"no price on either side": {
			[]string{`"instance_type":"m7i.large"`, `"instance_type":"m7zz.large"`, `"instance_type":"c7i.large"`, `"instance_type":"c7zz.large"`}, "-4",
			nil, nil, map[string]string{"root volume": "0"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			data := changedPlan(t, tc.replace...)
			result := estimateOf(t, f, data, usage)
			unpriced := map[string][]string{}
			for _, resource := range result.Resources {
				if len(resource.Unpriced) > 0 {
					unpriced[resource.Address] = resource.Unpriced
				}
				if resource.Address == "aws_instance.app" && !slices.Equal(resource.PricedAfterOnly(), tc.afterOnly) {
					t.Errorf("%s has a price after the change alone, want %s", resource.PricedAfterOnly(), tc.afterOnly)
				}
			}
			if !maps.EqualFunc(unpriced, tc.unpriced, slices.Equal) {
				t.Errorf("the parts with no price are %v, want %v", unpriced, tc.unpriced)
			}
			increase, count, listed, prior, atSkus := decimal.Decimal{}, 0, decimal.Decimal{}, decimal.Decimal{}, map[string]string{}
			for _, row := range result.Rows(RowOptions{Source: "infrastructure", Plan: data}) {
				if row.Tags[focus.TagResource] == "aws_instance.app" {
					atSkus[string(row.SkuMeter)] = row.Tags[focus.TagSkuMonthlyChange]
				}
				notes := focusfile.ReadNotes(row.ChargeDescription)
				increase, count = increase.Add(*notes.Increase()), count+notes.UnpricedChanges
				listed, prior = listed.Add(row.ListCost), prior.Add(notes.Prior.Add(*notes.Change))
			}
			if increase.String() != tc.increase || count != len(tc.unpriced) {
				t.Errorf("the rows state an increase of %s and %d parts with no price, want %s and %d", increase, count, tc.increase, len(tc.unpriced))
			}
			if !maps.Equal(atSkus, tc.atSkus) {
				t.Errorf("the rows state the changes %v at each SKU, want %v", atSkus, tc.atSkus)
			}
			if listed.Cmp(prior) != 0 {
				t.Errorf("the rows add up to %s, and what they state before the change and of it to %s", listed, prior)
			}
		})
	}
}

// TestThePartsTheChangeAddsWithNoPriceAreNamed adds resources to a plan: a
// type no mapping prices is named when the change creates it, and not when it
// was there before the change with no price too, nor when the change removes
// it. A resource of a provider that bills nothing is never named.
func TestThePartsTheChangeAddsWithNoPriceAreNamed(t *testing.T) {
	f := newFixture(t)
	change := func(address, provider, actions, before, after string) string {
		kind, name, _ := strings.Cut(address, ".")
		return `{"address":"` + address + `","mode":"managed","type":"` + kind + `","name":"` + name + `","provider_name":"` + provider +
			`","change":{"actions":[` + actions + `],"before":` + before + `,"after":` + after + `,"after_unknown":{},"before_sensitive":{},"after_sensitive":{}}},`
	}
	const aws, local = "registry.terraform.io/hashicorp/aws", "terraform.io/builtin/terraform"
	data := changedPlan(t)
	added := change("aws_no_such_type.new", aws, `"create"`, "null", "{}") +
		change("aws_no_such_type.kept", aws, `"update"`, "{}", "{}") +
		change("aws_no_such_type.gone", aws, `"delete"`, "{}", "null") +
		change("terraform_data.new", local, `"create"`, "null", "{}")
	text := strings.Replace(string(data), `"resource_changes":[`, `"resource_changes":[`+added, 1)
	if text == string(data) {
		t.Fatal("the plan lists no resource changes")
	}
	result := estimateOf(t, f, []byte(text), usageOf(t, filepath.Join("testdata", "plans", "update")))
	for _, resource := range result.Resources {
		if named := len(resource.Unpriced) > 0; named != (resource.Address == "aws_no_such_type.new") {
			t.Errorf("%s: parts with no price %q", resource.Address, resource.Unpriced)
		}
	}
	if len(result.Resources) < 4 {
		t.Fatalf("%d resources", len(result.Resources))
	}
}

// TestTheMonthNamesWhatHasNoPrice changes an instance to a type the prices do
// not hold, and holds resources of a type no mapping prices beside it: what the
// month lacks is named whether the change reaches it or not, and says whether it
// had a price before. Nothing is named of a resource the change removes, of one
// of a provider that bills nothing, or of one charged only for its use.
func TestTheMonthNamesWhatHasNoPrice(t *testing.T) {
	f := newFixture(t)
	change := func(address, provider, actions, before, after string) string {
		kind, name, _ := strings.Cut(address, ".")
		return `{"address":"` + address + `","mode":"managed","type":"` + kind + `","name":"` + name + `","provider_name":"` + provider +
			`","change":{"actions":[` + actions + `],"before":` + before + `,"after":` + after + `,"after_unknown":{},"before_sensitive":{},"after_sensitive":{}}},`
	}
	const aws, local = "registry.terraform.io/hashicorp/aws", "terraform.io/builtin/terraform"
	added := change("aws_no_such_type.new", aws, `"create"`, "null", "{}") +
		change("aws_no_such_type.kept", aws, `"no-op"`, "{}", "{}") +
		change("aws_no_such_type.gone", aws, `"delete"`, "{}", "null") +
		change("aws_sqs_queue.jobs", aws, `"create"`, "null", `{"region":"eu-central-1","fifo_queue":false}`) +
		change("terraform_data.new", local, `"create"`, "null", "{}")
	lost := string(changedPlan(t, `"instance_type":"c7i.large"`, `"instance_type":"m7zz.large"`))
	for name, tc := range map[string]struct {
		plan string
		want map[string][]NoPrice
	}{
		"every part has a price":                      {string(changedPlan(t)), nil},
		"a price before the change and none after it": {lost, map[string][]NoPrice{"aws_instance.app": {{Part: "compute", HadPrice: true}}}},
		"a price after the change alone": {
			string(changedPlan(t, `"instance_type":"m7i.large"`, `"instance_type":"m7zz.large"`)), nil,
		},
		"no price before the change and none after it": {
			string(changedPlan(t, `"instance_type":"m7i.large"`, `"instance_type":"m7zz.large"`, `"instance_type":"c7i.large"`, `"instance_type":"c7zz.large"`)),
			map[string][]NoPrice{"aws_instance.app": {{Part: "compute"}}},
		},
		"beside types with no price": {
			strings.Replace(lost, `"resource_changes":[`, `"resource_changes":[`+added, 1),
			map[string][]NoPrice{"aws_instance.app": {{Part: "compute", HadPrice: true}}, "aws_no_such_type.new": {{}}, "aws_no_such_type.kept": {{}}},
		},
	} {
		result := estimateOf(t, f, []byte(tc.plan), usageOf(t, filepath.Join("testdata", "plans", "update")))
		got := map[string][]NoPrice{}
		for _, resource := range result.Resources {
			if len(resource.NoPrice) > 0 {
				got[resource.Address] = resource.NoPrice
			}
			if resource.Address == "aws_sqs_queue.jobs" && !resource.ByUse {
				t.Errorf("%s: %s is not charged for its use alone: %+v", name, resource.Address, resource)
			}
		}
		if !maps.EqualFunc(got, tc.want, slices.Equal) {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
	gone := Resource{Before: []Priced{{Component: "nodes"}}, Unsupported: "nodes: no price"}
	if gone.lackPrices(); !slices.Equal(gone.NoPrice, []NoPrice{{HadPrice: true}}) {
		t.Errorf("a resource that lost every price is %+v", gone.NoPrice)
	}
}

// TestARowNamesItsResourceAndTheFirstItsChange prices the update plan, which
// makes an instance smaller, takes a volume away and leaves a NAT gateway as it
// is, for the project network. Every row names its resource and the project,
// and the first row of each resource alone states its change: what the notes
// state, below zero for the two that cost less, and 0 for the third. The page
// shows the instance's.
func TestARowNamesItsResourceAndTheFirstItsChange(t *testing.T) {
	f := newFixture(t)
	result, data := f.run(t, filepath.Join("testdata", "plans", "update"))
	changes := map[string]string{}
	parts := map[string]int{}
	for n, row := range result.Rows(RowOptions{Source: "infrastructure", Plan: data, Project: "network"}) {
		resource := row.Tags[focus.TagResource]
		if resource == "" || resource != focusfile.Resource(row.ChargeDescription) || row.Tags[focus.TagProject] != "network" {
			t.Errorf("row %d names %q of %q: %s", n+1, resource, row.Tags[focus.TagProject], row.ChargeDescription)
		}
		change, stated := row.Tags[focus.TagMonthlyChange]
		if stated != (parts[resource] == 0) {
			t.Errorf("part %d of %s states the change %q", parts[resource]+1, resource, change)
		}
		if parts[resource]++; stated {
			changes[resource] = change
			if notes := focusfile.ReadNotes(row.ChargeDescription); notes.Change == nil || notes.Change.String() != change {
				t.Errorf("%s states the change %s, and its notes %v", resource, change, notes.Change)
			}
		}
	}
	if want := map[string]string{"aws_ebs_volume.old": "-4", "aws_instance.app": "-14.88", "aws_nat_gateway.main": "0"}; !maps.Equal(changes, want) || parts["aws_instance.app"] != 3 {
		t.Errorf("the changes are %v over %v parts, want %v", changes, parts, want)
	}

	page, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "infrastructure.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, _ := strings.Cut(string(page), "### The resource a row prices\n")
	_, block, _ := strings.Cut(section, "```json\n")
	shown, _, _ := strings.Cut(block, "\n```")
	want := map[string]string{focus.TagResource: "aws_instance.app", focus.TagMonthlyChange: changes["aws_instance.app"], focus.TagSkuMonthlyChange: "59.52", focus.TagProject: "network"}
	var tags map[string]string
	if err := json.Unmarshal([]byte(shown), &tags); err != nil || !maps.Equal(tags, want) {
		t.Errorf("the page shows %s, want %v: %v", shown, want, err)
	}
}

// TestAMonthlyChangeLeavesOutAPartPricedOnOneSide holds the tag to the change
// the comment states: a part with a price on one side of the change is in the
// notes' change, and not in the tag's.
func TestAMonthlyChangeLeavesOutAPartPricedOnOneSide(t *testing.T) {
	oneSided := 0
	f := newFixture(t)
	result, data := f.run(t, filepath.Join("testdata", "plans", "pulumi-shop"))
	for _, row := range result.Rows(RowOptions{Source: "infrastructure", Plan: data}) {
		notes := focusfile.ReadNotes(row.ChargeDescription)
		change, stated := row.Tags[focus.TagMonthlyChange]
		if stated && change != notes.Increase().String() {
			t.Errorf("%s states the change %s, and the comment counts %s", row.Tags[focus.TagResource], change, notes.Increase())
		}
		if stated && notes.OneSided.Sign() != 0 {
			oneSided++
			if change == notes.Change.String() {
				t.Errorf("%s states %s, a change with a part priced on one side", row.Tags[focus.TagResource], change)
			}
		}
	}
	if oneSided == 0 {
		t.Error("no resource of the plan has a part priced on one side")
	}
}

// TestTheChangesAtEachSKUAddUpToTheResources prices every golden plan: over the
// rows of a resource, the changes at each SKU add up to the change that its
// first row states, a row of a SKU the resource leaves is at zero under the
// SKU's own unit price, and no two rows of a plan share an id.
func TestTheChangesAtEachSKUAddUpToTheResources(t *testing.T) {
	type resourceSums struct{ stated, atSkus decimal.Decimal }
	f := newFixture(t)
	eachGolden(t, func(t *testing.T, dir string) {
		amount := func(text string) decimal.Decimal {
			size, below := strings.CutPrefix(text, "-")
			value, err := decimal.Parse(size)
			if err != nil {
				t.Fatal(err)
			}
			if below {
				value = decimal.Decimal{}.Sub(value)
			}
			return value
		}
		result, data := f.run(t, dir)
		resources, ids := map[string]*resourceSums{}, map[string]bool{}
		for _, row := range result.Rows(RowOptions{Source: "infrastructure", Plan: data}) {
			if ids[row.RowID] {
				t.Errorf("two rows have the id %s", row.RowID)
			}
			ids[row.RowID] = true
			sums := resources[row.Tags[focus.TagResource]]
			if sums == nil {
				sums = &resourceSums{}
				resources[row.Tags[focus.TagResource]] = sums
			}
			if change, stated := row.Tags[focus.TagMonthlyChange]; stated {
				sums.stated = amount(change)
			}
			change, stated := row.Tags[focus.TagSkuMonthlyChange]
			if stated {
				sums.atSkus = sums.atSkus.Add(amount(change))
			}
			if focusfile.IsLeftMeter(string(row.SkuMeter)) && (!stated || amount(change).Sign() >= 0 || row.ListCost.Sign() != 0 ||
				row.PricingQuantity.Sign() != 0 || row.ListUnitPrice.Sign() <= 0 || row.SkuID == "unknown") {
				t.Errorf("%s: the row of %s, a SKU left, states %s of %s at %s, and the change %q", row.Tags[focus.TagResource], row.SkuID, row.ListCost, row.PricingQuantity, row.ListUnitPrice, change)
			}
		}
		for address, sums := range resources {
			if sums.stated.Cmp(sums.atSkus) != 0 {
				t.Errorf("%s states a change of %s, and its rows add up to %s", address, sums.stated, sums.atSkus)
			}
		}
	})
}

// TestAnEstimateWithNoResourceNamesNone estimates a plan of nothing for a
// project. Its one row names the project, and no resource and no change.
func TestAnEstimateWithNoResourceNamesNone(t *testing.T) {
	rows := (&Result{}).Rows(RowOptions{Source: "infrastructure", Project: "network"})
	if len(rows) != 1 {
		t.Fatalf("%d rows", len(rows))
	}
	for _, key := range []string{focus.TagResource, focus.TagMonthlyChange} {
		if value, stated := rows[0].Tags[key]; stated {
			t.Errorf("the row states %s %q", key, value)
		}
	}
	if rows[0].Tags[focus.TagProject] != "network" {
		t.Errorf("the row's tags are %v", rows[0].Tags)
	}
}

// TestAPartWhosePriceTakesAKeyNamesIt estimates a group whose policy leaves the
// type of its servers open. The key that decides the price is named with the
// resource, and the group has a price once the usage file states it.
func TestAPartWhosePriceTakesAKeyNamesIt(t *testing.T) {
	f := newFixture(t)
	data, err := os.ReadFile(filepath.Join("testdata", "plans", "asg-mixed", "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	const group = "aws_autoscaling_group.attributes"
	noPrice := func(text string) []NoPrice {
		t.Helper()
		file, err := usage.Parse([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range estimateOf(t, f, data, file).Resources {
			if r.Address == group {
				return r.NoPrice
			}
		}
		t.Fatal("the plan has no " + group)
		return nil
	}
	if got, want := noPrice("version: 1\n"), []NoPrice{{Key: "instance_type"}}; !slices.Equal(got, want) {
		t.Errorf("with no type stated it lacks %+v, want %+v", got, want)
	}
	for _, left := range noPrice("version: 1\nresources:\n  " + group + ":\n    instance_type: c7i.large\n") {
		if left.Part == "" || left.Key != "" {
			t.Errorf("with a type stated it lacks %+v", left)
		}
	}
}
