package estimate

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

const extendedSupport = "AWS RDS Extended Support"

// unidentified is the fixture with the rule for the id of an RDS instance
// turned off.
func unidentified(t *testing.T, f fixture) fixture {
	t.Helper()
	const file, rule = "aws/aws_db_instance.yaml", "\nbill_id:\n"
	files := fstest.MapFS{}
	for _, name := range []string{file, "aws/schema.json"} {
		data, err := fs.ReadFile(mappings.Files, name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	text := string(files[file].Data)
	if strings.Count(text, rule) != 1 {
		t.Fatalf("%s states %d rules for the id on the bill", file, strings.Count(text, rule))
	}
	files[file].Data = []byte(strings.Replace(text, rule, rule+"  off: No bill has been read.\n", 1))
	set, err := mapping.Load(files, nil)
	if err != nil {
		t.Fatal(err)
	}
	return fixture{f.bundle, set}
}

func arnOf(name string) string { return "arn:aws:rds:eu-central-1:123456789012:db:" + name }

// planned is a change to one RDS instance from a version to another, "" for
// the side the actions do not have.
func planned(t *testing.T, name, before, after string, actions ...string) map[string]any {
	t.Helper()
	var change map[string]any
	for _, one := range supported(t, nil).changes() {
		if one["address"] == mainInstance {
			change = one
		}
	}
	change["address"], change["name"] = "aws_db_instance."+name, name
	body := change["change"].(map[string]any)
	list := make([]any, len(actions))
	for n, action := range actions {
		list[n] = action
	}
	body["actions"] = list
	side := func(key, version string) {
		if version == "" {
			body[key] = nil
			return
		}
		body[key].(map[string]any)["engine_version"] = version
	}
	side("before", before)
	side("after", after)
	if before != "" {
		body["before"].(map[string]any)["arn"] = arnOf(name)
	}
	return change
}

func planOf(t *testing.T, changes ...map[string]any) *plan.Plan {
	t.Helper()
	p, err := plan.Parse(supported(t, nil).with(changes))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func touchedOf(t *testing.T, f fixture, p *plan.Plan, limit int) Touches {
	t.Helper()
	o := Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At}
	result, err := Run(o)
	if err != nil {
		t.Fatal(err)
	}
	touches, err := result.Touched(o, limit)
	if err != nil {
		t.Fatal(err)
	}
	return touches
}

// TestTouchedSaysWhatTheChangeDoesAboutAWaste reads each way a plan can
// change an instance. An upgrade, a deletion and a replacement by a newer
// version end the cost; a change of storage keeps it.
func TestTouchedSaysWhatTheChangeDoesAboutAWaste(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct {
		name, before, after string
		actions             []string
		want                WasteChange
	}{
		{"storage_only", "11.22", "11.22", []string{"update"}, WasteKept},
		{"upgraded", "11.22", "16.6", []string{"update"}, WasteEnded},
		{"deleted", "11.22", "", []string{"delete"}, WasteEnded},
		{"replaced_newer", "11.22", "16.6", []string{"delete", "create"}, WasteEnded},
		{"replaced_same", "11.22", "11.22", []string{"create", "delete"}, WasteKept},
		{"current", "16.6", "16.6", []string{"update"}, WasteAbsent},
		{"downgraded", "16.6", "11.22", []string{"delete", "create"}, WasteAbsent},
	} {
		touches := touchedOf(t, f, planOf(t, planned(t, c.name, c.before, c.after, c.actions...)), 200)
		if len(touches.Resources) != 1 {
			t.Errorf("%s: %+v", c.name, touches)
			continue
		}
		got := touches.Resources[0]
		if got.Address != "aws_db_instance."+c.name || !slices.Equal(got.BillIDs, []string{arnOf(c.name)}) || len(got.Wastes) != 1 ||
			got.Wastes[0].Pattern != extendedSupport || got.Wastes[0].Change != c.want {
			t.Errorf("%s: %+v, want change %d", c.name, got, c.want)
			continue
		}
		if again := got.Wastes[0].Repriced; (again.Setting != "") != (c.want == WasteKept) {
			t.Errorf("%s: a setting is offered for change %d: %+v", c.name, c.want, again)
		}
	}
}

// TestTouchedNamesTheSettingsARuleCanChange: a report compares them with the
// entries of a list, so the plan's value stands beside whether the plan gave
// it, and a change of anything else names none.
func TestTouchedNamesTheSettingsARuleCanChange(t *testing.T) {
	f := newFixture(t)
	upgrade := planned(t, "upgraded", "11.22", "16.6", "update")
	graviton := planned(t, "graviton", "16.6", "16.6", "update")
	graviton["change"].(map[string]any)["after"].(map[string]any)["instance_class"] = "db.m8g.large"
	for _, c := range []struct {
		name    string
		change  map[string]any
		changed []string
	}{
		{"upgraded", upgrade, []string{"engine_version"}},
		{"graviton", graviton, []string{"instance_class"}},
		{"storage_only", planned(t, "storage_only", "11.22", "11.22", "update"), nil},
		{"deleted", planned(t, "deleted", "11.22", "", "delete"), nil},
	} {
		touches := touchedOf(t, f, planOf(t, c.change), 200)
		if len(touches.Resources) != 1 {
			t.Fatalf("%s: %+v", c.name, touches)
		}
		got := touches.Resources[0]
		var changed []string
		values := map[string]any{}
		for _, set := range got.Set {
			values[set.Path] = set.To
			if set.Changed {
				changed = append(changed, set.Path)
			}
		}
		if !slices.Equal(changed, c.changed) {
			t.Errorf("%s: the change gives %v, want %v", c.name, got.Set, c.changed)
		}
		if c.changed == nil {
			if got.Set != nil || got.Billed != nil {
				t.Errorf("%s: names %v under %v", c.name, got.Set, got.Billed)
			}
			continue
		}
		after := c.change["change"].(map[string]any)["after"].(map[string]any)
		if values["engine_version"] != after["engine_version"] || values["instance_class"] != after["instance_class"] || !slices.Equal(got.Billed, []string{arnOf(c.name)}) {
			t.Errorf("%s: %v under %v", c.name, got.Set, got.Billed)
		}
	}
}

// TestAWasteIsNotEndedByAVersionNotKnownUntilApply: a change that gives the
// version a value only the apply tells may end the cost or keep it, so it is
// not said to end.
func TestAWasteIsNotEndedByAVersionNotKnownUntilApply(t *testing.T) {
	f := newFixture(t)
	change := planned(t, "later", "11.22", "11.22", "update")
	body := change["change"].(map[string]any)
	delete(body["after"].(map[string]any), "engine_version")
	body["after_unknown"] = map[string]any{"engine_version": true}
	var whole map[string]any
	if err := json.Unmarshal(supported(t, nil).with([]map[string]any{change}), &whole); err != nil {
		t.Fatal(err)
	}
	whole["configuration"] = map[string]any{"root_module": map[string]any{"resources": []any{map[string]any{
		"address": "aws_db_instance.later", "mode": "managed", "type": "aws_db_instance", "name": "later",
		"expressions": map[string]any{"engine_version": map[string]any{"references": []string{"terraform_data.version.output", "terraform_data.version"}}},
	}}}}
	text, err := json.Marshal(whole)
	if err != nil {
		t.Fatal(err)
	}
	p, err := plan.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	touches := touchedOf(t, f, p, 200)
	if len(touches.Resources) != 1 || len(touches.Resources[0].Wastes) != 1 || touches.Resources[0].Wastes[0].Change != WasteKept {
		t.Fatalf("%+v, want the waste kept", touches)
	}
	if again := touches.Resources[0].Wastes[0].Repriced; again.Refused == "" || again.Less != nil {
		t.Errorf("a saving is offered for a version not known: %+v", again)
	}
}

// TestTouchedOffersWhatTheWasteCosts holds the offered figure to the Extended
// Support the instance pays before a change to its storage alone.
func TestTouchedOffersWhatTheWasteCosts(t *testing.T) {
	f := newFixture(t)
	p := planOf(t, planned(t, "main", "11.22", "11.22", "update"))
	again := touchedOf(t, f, p, 200).Resources[0].Wastes[0].Repriced
	result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At})
	if err != nil {
		t.Fatal(err)
	}
	paid := decimal.Decimal{}
	for _, part := range resourceOf(t, result, mainInstance).Before {
		if strings.HasPrefix(part.Component, "extended support") {
			paid = paid.Add(part.Cost)
		}
	}
	if paid.Sign() <= 0 || again.Less == nil || again.Less.Cmp(paid) != 0 || again.Setting != "engine_version" || again.Value != "15" {
		t.Errorf("offered %s for %s %s, and the instance pays %s", written(again.Less), again.Setting, again.Value, paid)
	}
}

// TestAWasteWithNoPriceBeforeTheChangeIsStillThere: PostgreSQL 12 is in year
// 3 in December 2027, whose price the list does not state. The instance pays
// for it all the same.
func TestAWasteWithNoPriceBeforeTheChangeIsStillThere(t *testing.T) {
	f := newFixture(t)
	for after, want := range map[string]WasteChange{"12.22": WasteKept, "16.6": WasteEnded} {
		o := Options{
			Plan: planOf(t, planned(t, "main", "12.22", after, "update")), Mappings: f.mappings, Usage: &usage.File{},
			Bundle: f.bundle, At: estimatetest.At.AddDate(1, 0, 0),
		}
		result, err := Run(o)
		if err != nil {
			t.Fatal(err)
		}
		touches, err := result.Touched(o, 200)
		if err != nil {
			t.Fatal(err)
		}
		waste := touches.Resources[0].Wastes[0]
		if waste.Change != want || waste.Repriced.Less != nil {
			t.Errorf("to %s: %+v, want change %d and no figure", after, waste, want)
		}
	}
}

// TestTouchedCountsEachResourceOnce counts one resource of each kind under
// its reason, and none twice.
func TestTouchedCountsEachResourceOnce(t *testing.T) {
	f := newFixture(t)
	hidden := planned(t, "hidden", "11.22", "11.22", "update")
	hidden["change"].(map[string]any)["before_sensitive"] = map[string]any{"arn": true}
	unstated := planned(t, "unstated", "11.22", "11.22", "update")
	delete(unstated["change"].(map[string]any)["before"].(map[string]any), "arn")
	changes := []map[string]any{
		planned(t, "b", "11.22", "16.6", "update"),
		planned(t, "a", "11.22", "16.6", "update"),
		planned(t, "c", "11.22", "16.6", "update"),
		planned(t, "still", "11.22", "11.22", "no-op"),
		planned(t, "forgotten", "11.22", "", "forget"),
		planned(t, "new", "", "16.6", "create"),
		hidden, unstated,
	}
	for _, other := range readDocument(t, filepath.Join("testdata", "plans", "streams-typical")).changes() {
		if other["type"] == "aws_kinesis_stream" {
			changes = append(changes, other)
			break
		}
	}
	p := planOf(t, changes...)
	touches := touchedOf(t, f, p, 2)
	var names []string
	for _, resource := range touches.Resources {
		names = append(names, resource.Address)
	}
	if !slices.Equal(names, []string{"aws_db_instance.a", "aws_db_instance.b"}) {
		t.Errorf("touched %v", names)
	}
	touches.Resources = nil
	got := fmt.Sprintf("%+v", touches)
	if want := fmt.Sprintf("%+v", Touches{NoBillID: 3, NoRule: 1, PastBound: 1, Unchanged: 2}); got != want {
		t.Errorf("counted %s, want %s", got, want)
	}
}

func TestNoResourceIsNamedWhileItsRuleIsOff(t *testing.T) {
	touches := touchedOf(t, unidentified(t, newFixture(t)), planOf(t, planned(t, "main", "11.22", "11.22", "update")), 200)
	if len(touches.Resources) != 0 || touches.NoRule != 1 {
		t.Errorf("%+v", touches)
	}
}

// TestTouchedChangesNoFigureOfThePlan asks of every golden plan and prices it
// again: its summary and its rows are the same bytes as before.
func TestTouchedChangesNoFigureOfThePlan(t *testing.T) {
	f := newFixture(t)
	eachGolden(t, func(t *testing.T, dir string) {
		result, data := f.run(t, dir)
		want, rows := summary(result), rowsOf(t, result, data)
		again, _ := f.run(t, dir)
		p, err := plan.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := again.Touched(Options{Plan: p, Mappings: f.mappings, Usage: usageOf(t, dir), Bundle: f.bundle, At: estimatetest.At}, 200); err != nil {
			t.Errorf("%s: %v", dir, err)
		}
		if summary(again) != want || !slices.Equal(rowsOf(t, again, data), rows) {
			t.Errorf("%s: a figure changed", dir)
		}
	})
}

// TestAPropertyTakenOutEndsNoCost: AWS does not say whether a property that
// leaves a template keeps its value, so a version that leaves it is not said to
// end the fee of the old one.
func TestAPropertyTakenOutEndsNoCost(t *testing.T) {
	f := newFixture(t)
	context := func(properties string) string {
		text, err := json.Marshal(`{"Properties":{` + properties + `}}`)
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	set := func(kind, before, after string) string {
		return fmt.Sprintf(`{"ChangeSetId": "arn:aws:cloudformation:eu-central-1:123456789012:changeSet/x/1", "ChangeSetName": "x", "StackId": "arn:aws:cloudformation:eu-central-1:123456789012:stack/web/1",
			"StackName": "web", "Status": "CREATE_COMPLETE", "CreationTime": "2026-12-01T00:00:00+00:00", "Changes": [{"Type": "Resource", "ResourceChange": {"Action": "Modify", "LogicalResourceId": "Data", "PhysicalResourceId": "old",
			"ResourceType": "%[1]s", "Replacement": "False", "BeforeContext": %[2]s, "AfterContext": %[3]s}}]}
			{"TemplateBody": {"Resources": {"Data": {"Type": "%[1]s", "Properties": {%[4]s}}}}}`, kind, context(before), context(after), after)
	}
	const (
		database = `"Engine":"postgres","DBInstanceClass":"db.m7g.large","AllocatedStorage":"100","StorageType":"gp3"`
		domain   = `"DomainName":"old","ClusterConfig":{"InstanceType":"m6g.large.search","InstanceCount":2},"EBSOptions":{"EBSEnabled":true,"VolumeSize":100,"VolumeType":"gp3"}`
	)
	for name, c := range map[string]struct {
		text string
		want WasteChange
	}{
		"a database's version": {set("AWS::RDS::DBInstance", database+`,"EngineVersion":"11.22"`, database), WasteKept},
		"its engine":           {set("AWS::RDS::DBInstance", database+`,"EngineVersion":"11.22"`, `"EngineVersion":"11.22"`+strings.TrimPrefix(database, `"Engine":"postgres"`)), WasteKept},
		"a cluster's version":  {set("AWS::EKS::Cluster", `"Version":"1.32"`, ``), WasteKept},
		"a fee with no price":  {set("AWS::OpenSearchService::Domain", domain+`,"EngineVersion":"Elasticsearch_7.4"`, domain), WasteKept},
		"a version that moves": {set("AWS::RDS::DBInstance", database+`,"EngineVersion":"11.22"`, database+`,"EngineVersion":"16.6"`), WasteEnded},
	} {
		t.Run(name, func(t *testing.T) {
			p, err := plan.Parse([]byte(c.text))
			if err != nil {
				t.Fatal(err)
			}
			touches := touchedOf(t, f, p, 200)
			if len(touches.Resources) != 1 || len(touches.Resources[0].Wastes) != 1 || touches.Resources[0].Wastes[0].Change != c.want {
				t.Fatalf("%+v, want change %d", touches, c.want)
			}
			if again := touches.Resources[0].Wastes[0].Repriced; again.Setting != "" || (again.Reason != "") != (c.want == WasteKept) {
				t.Errorf("a remedy is offered, or nothing says why none is: %+v", again)
			}
		})
	}
}
