package estimate

import (
	"cmp"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/aws"
	"github.com/Costroid/costroid/internal/prices/aws/awstest"
)

const mainInstance = "aws_db_instance.main"

// supported is the plan of rds-update with its one updated instance on
// db.m7g.large, 2 vCPU, before and after, so the plan's own change is to its
// storage, 100 GB to 200. The fields given are set on both sides.
func supported(t *testing.T, fields map[string]any) document {
	t.Helper()
	doc := readDocument(t, filepath.Join("testdata", "plans", "rds-update"))
	for _, change := range doc.changes() {
		if change["address"] != mainInstance {
			continue
		}
		body := change["change"].(map[string]any)
		before, after := body["before"].(map[string]any), body["after"].(map[string]any)
		after["instance_class"], after["allocated_storage"] = "db.m7g.large", 200
		for name, value := range fields {
			before[name], after[name] = value, value
		}
	}
	return doc
}

func optionsOf(t *testing.T, f fixture, doc document, at time.Time) Options {
	t.Helper()
	p, err := plan.Parse(doc.with(doc.changes()))
	if err != nil {
		t.Fatal(err)
	}
	return Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: at}
}

func reprice(t *testing.T, o Options, address string) []Repriced {
	t.Helper()
	repriced, err := Reprice(o, address)
	if err != nil {
		t.Fatal(err)
	}
	return repriced
}

func written(d *decimal.Decimal) string {
	if d == nil {
		return "none"
	}
	return d.String()
}

// earlier is the fixture with an RDS price list whose prices start in April
// 2024 and that states PostgreSQL 11's price for years 1 and 2, which the
// shared one, of November 2026, does not.
func earlier(t *testing.T, f fixture) fixture {
	t.Helper()
	list, err := os.ReadFile(filepath.Join("estimatetest", "prices", "AmazonRDS", "eu-central-1.csv"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(list), ",2026-11-01,", ",2024-04-01,") +
		`RDSSKU9001,JRTCKXETXF,RDSSKU9001.JRTCKXETXF.6YS6EN2CT7,OnDemand,"PostgreSQL 11 Extended Support year 1 and 2 vCPU-hour, invented",2024-04-01,0,Inf,vCPU-hour,0.1013579000,USD,Extended Support,AmazonRDS,EU (Frankfurt),AWS Region,,,,PostgreSQL,,No license required,,EUC1-ExtendedSupport:Yr1-Yr2:PostgreSQL11,CreateDBInstance:0014,eu-central-1,Amazon Relational Database Service` + "\n"
	out := t.TempDir()
	builder, err := prices.NewBuilder(out)
	if err != nil {
		t.Fatal(err)
	}
	defer builder.Abort()
	services, regions, classes := []string{"AmazonRDS"}, []string{"eu-central-1"}, []string{prices.ClassOnDemand}
	built, err := aws.Build(context.Background(), aws.Options{
		PriceList: awstest.Base, Services: services, Regions: regions, Classes: classes,
		Client: awstest.Client(awstest.NewPriceList(map[[2]string][]byte{{"AmazonRDS", "eu-central-1"}: []byte(text)})),
		Now:    func() time.Time { return estimatetest.At }, Sleep: func(context.Context, time.Duration) error { return nil },
	}, builder)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := builder.Finish(prices.Manifest{
		Generator: prices.Generator{Name: "costroid", Version: "test", Commit: "0000000"}, BuiltAt: "2026-12-15T12:00:00Z",
		Request: prices.Request{Provider: aws.Provider, Services: services, Regions: regions, Classes: classes},
		Sources: built.Sources, Absent: built.Absent,
	}, nil); err != nil {
		t.Fatal(err)
	}
	bundle, err := prices.Open(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	return fixture{bundle, f.mappings}
}

// TestLeavingExtendedSupportCostsLessByWhatItCost holds the figure to an
// amount worked out by hand, and to the Extended Support the instance paid
// before the change, to the last digit. The plan changes its storage alone,
// so the two are one amount.
//
// PostgreSQL 11's year 1 started on 1 April 2024 and its year 3 on 1 April
// 2026, to 1 April 2027.
//
//	June 2024: 2 vCPU x 30 x 24 h = 1,440 vCPU-hours x 0.1013579 = 145.955376.
//	The oldest version with 12 months of standard support left on the 15th
//	is 13, to the end of February 2026: 12 has eight.
//	December 2026: 2 vCPU x 31 x 24 h = 1,488 vCPU-hours x 0.2 = 297.6.
//	The oldest is 15, to the end of February 2028: 14 has ten weeks.
//	The same with a standby, which pays too: 2,976 x 0.2 = 595.2.
//	MySQL 8.0 with a standby, whose year 1 started on 1 August 2026:
//	2,976 x 0.1 = 297.6.
//	The oldest is 8.4, to the end of July 2029.
//
// Every price is invented.
func TestLeavingExtendedSupportCostsLessByWhatItCost(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct {
		name               string
		prices             fixture
		at                 time.Time
		fields             map[string]any
		value, until, less string
	}{
		{"year 1", earlier(t, f), time.Date(2024, time.June, 15, 12, 0, 0, 0, time.UTC), map[string]any{"engine_version": "11.22"}, "13", "2026-03-01", "145.955376"},
		{"year 3", f, estimatetest.At, map[string]any{"engine_version": "11.22"}, "15", "2028-03-01", "297.6"},
		{"year 3 with a standby", f, estimatetest.At, map[string]any{"engine_version": "11.22", "multi_az": true}, "15", "2028-03-01", "595.2"},
		{"MySQL", f, estimatetest.At, map[string]any{"engine": "mysql", "engine_version": "8.0.40", "license_model": "general-public-license", "instance_class": "db.r7g.large", "multi_az": true}, "8.4", "2029-08-01", "297.6"},
	} {
		o := optionsOf(t, c.prices, supported(t, c.fields), c.at)
		result, err := Run(o)
		if err != nil {
			t.Fatal(err)
		}
		var paid decimal.Decimal
		for _, part := range resourceOf(t, result, mainInstance).Before {
			if strings.HasPrefix(part.Component, "extended support") {
				paid = paid.Add(part.Cost)
			}
		}
		got := reprice(t, o, mainInstance)
		if len(got) != 1 {
			t.Fatalf("%s: %d remedies: %+v", c.name, len(got), got)
		}
		g := got[0]
		if g.Remedy != "rds_extended_support" || g.Pattern != "AWS RDS Extended Support" || g.Setting != "engine_version" || g.Value != c.value || g.Until.Format("2006-01-02") != c.until || g.Refused != "" || g.Quality != mapping.Complete {
			t.Errorf("%s: %+v", c.name, g)
		}
		if written(g.Less) != c.less || paid.String() != c.less {
			t.Errorf("%s: costs %s less, and paid %s before: want %s", c.name, written(g.Less), paid, c.less)
		}
	}
}

// TestTheVersionNamedHasAYearOfStandardSupportLeft holds the offer to the
// two days around the day PostgreSQL 15 has a year left, whatever the hour,
// and to the calendar's end, where no version has a year and the one with the
// most is named, until its own support ends too.
func TestTheVersionNamedHasAYearOfStandardSupportLeft(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct{ version, at, value, until string }{
		{"13.20", "2027-03-01T00:00:00Z", "15", "2028-03-01T00:00:00Z"},
		{"13.20", "2027-03-01T23:59:59Z", "15", "2028-03-01T00:00:00Z"},
		{"13.20", "2027-03-02T00:00:00Z", "16", "2029-03-01T00:00:00Z"},
		{"17.4", "2030-03-01T00:00:00Z", "18", "2031-03-01T00:00:00Z"},
		{"17.4", "2030-03-02T00:00:00Z", "18", "2031-03-01T00:00:00Z"},
		{"17.4", "2031-02-28T23:59:59Z", "18", "2031-03-01T00:00:00Z"},
	} {
		at, err := time.Parse(time.RFC3339, c.at)
		if err != nil {
			t.Fatal(err)
		}
		got := reprice(t, optionsOf(t, f, supported(t, map[string]any{"engine_version": c.version}), at), mainInstance)
		if len(got) != 1 || got[0].Value != c.value || got[0].Until.Format(time.RFC3339) != c.until {
			t.Errorf("%s on %s: %+v, want %s until %s", c.version, c.at, got, c.value, c.until)
		}
	}
	// Every version's standard support has ended.
	at := time.Date(2031, time.March, 1, 0, 0, 0, 0, time.UTC)
	if got := reprice(t, optionsOf(t, f, supported(t, map[string]any{"engine_version": "17.4"}), at), mainInstance); len(got) != 1 || got[0].Refused != NoValue || got[0].Value != "" {
		t.Errorf("past the calendar: %+v", got)
	}
}

// TestAnInstanceThatPaysNoExtendedSupportHasNoRemedy: a version in standard
// support, an instance that opts out, one that takes AWS's default version
// and one the change deletes.
func TestAnInstanceThatPaysNoExtendedSupportHasNoRemedy(t *testing.T) {
	f := newFixture(t)
	for _, fields := range []map[string]any{
		{"engine_version": "16.6"},
		{"engine_version": "14.15"},
		{"engine_version": "11.22", "engine_lifecycle_support": "open-source-rds-extended-support-disabled"},
		{"engine_version": nil},
	} {
		if got := reprice(t, optionsOf(t, f, supported(t, fields), estimatetest.At), mainInstance); len(got) != 0 {
			t.Errorf("%v: %+v", fields, got)
		}
	}
	doc := supported(t, map[string]any{"engine_version": "11.22"})
	for _, change := range doc.changes() {
		if change["address"] == "aws_db_instance.old" {
			change["change"].(map[string]any)["before"].(map[string]any)["engine_version"] = "11.22"
		}
	}
	if got := reprice(t, optionsOf(t, f, doc, estimatetest.At), "aws_db_instance.old"); len(got) != 0 {
		t.Errorf("a deleted instance: %+v", got)
	}
}

// TestAResourceWithNoPriceIsRefusedByName: a class the price list does not
// sell, a version whose Extended Support it states no price for, a type no
// mapping prices and an address the plan does not hold. None is a figure,
// and none is zero.
func TestAResourceWithNoPriceIsRefusedByName(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct {
		fields map[string]any
		at     time.Time
		want   string
	}{
		{map[string]any{"engine_version": "11.22", "instance_class": "db.x9.huge"}, estimatetest.At, "instance hours has no price as planned"},
		// In December 2027, PostgreSQL 12 is in year 3, whose price the list
		// does not state.
		{map[string]any{"engine_version": "12.22"}, time.Date(2027, time.December, 15, 0, 0, 0, 0, time.UTC), "extended support year 3 has no price as planned"},
	} {
		got := reprice(t, optionsOf(t, f, supported(t, c.fields), c.at), mainInstance)
		if len(got) != 1 || got[0].Address != mainInstance || got[0].Less != nil || got[0].Refused != RefusedUnsupported || !strings.Contains(got[0].Reason, c.want) {
			t.Errorf("%v: %+v, want %q", c.fields, got, c.want)
		}
	}
	doc := supported(t, nil)
	for _, change := range doc.changes() {
		if change["address"] == mainInstance {
			change["type"] = "aws_unpriced_thing"
		}
	}
	for address, o := range map[string]Options{
		mainInstance:           optionsOf(t, f, doc, estimatetest.At),
		"aws_db_instance.none": optionsOf(t, f, supported(t, nil), estimatetest.At),
	} {
		if got, err := Reprice(o, address); err == nil || !strings.Contains(err.Error(), address) || got != nil {
			t.Errorf("%s: %+v, %v", address, got, err)
		}
	}
}

// TestAVersionThePlanHidesOrTakesFromElsewhereIsNotNamed: a version marked
// sensitive, and a read replica's, which is its source's to change.
func TestAVersionThePlanHidesOrTakesFromElsewhereIsNotNamed(t *testing.T) {
	f := newFixture(t)
	hide := func(name string) document {
		doc := supported(t, map[string]any{"engine_version": "11.22"})
		for _, change := range doc.changes() {
			if change["address"] == mainInstance {
				change["change"].(map[string]any)["after_sensitive"].(map[string]any)[name] = true
			}
		}
		return doc
	}
	for _, c := range []struct {
		doc           document
		address, want string
	}{
		{hide("engine_version"), mainInstance, "the plan marks engine_version sensitive"},
		{hide("engine"), mainInstance, "the plan marks a value it depends on sensitive"},
		{readDocument(t, filepath.Join("testdata", "plans", "rds-unknowns")), "aws_db_instance.follower_replica", "the plan does not state engine_version for the resource"},
	} {
		got := reprice(t, optionsOf(t, f, c.doc, estimatetest.At), c.address)
		if len(got) != 1 || got[0].Refused != NoValue || got[0].Reason != c.want || got[0].Setting != "" || got[0].Value != "" || !got[0].Until.IsZero() || got[0].Less != nil {
			t.Errorf("%s: %+v, want %q", c.address, got, c.want)
		}
	}
}

// TestAFigureNeedsBothSidesPricedAlike holds the refusals the RDS remedy
// does not reach: a cost that is no lower, and a part left out on one side
// alone. A default is no refusal, and the figure is of its quality.
func TestAFigureNeedsBothSidesPricedAlike(t *testing.T) {
	m := &mapping.Mapping{Components: []mapping.Component{{Name: "hours"}, {Name: "requests"}}}
	priced := func(cost string, q mapping.Quality, left ...LeftOut) Resource {
		return Resource{After: []Priced{{Component: "hours", Cost: decimal.MustParse(cost), Quality: q, Reasons: []string{"why"}}}, LeftOut: left}
	}
	metered := LeftOut{Component: "requests", Missing: &Missing{Key: "requests"}}
	for _, c := range []struct {
		name             string
		planned, changed Resource
		less             string
		quality          mapping.Quality
		refused          Refusal
		reason           string
	}{
		{"lower", priced("10.5", mapping.Complete, metered), priced("4.25", mapping.AssumedUsage, metered), "6.25", mapping.AssumedUsage, "", ""},
		{"equal", priced("10", mapping.Complete), priced("10", mapping.Complete), "none", mapping.Complete, RefusedNotLower, "it costs USD 10 a month as planned and USD 10 with size small"},
		{"higher", priced("10", mapping.Complete), priced("12", mapping.Complete), "none", mapping.Complete, RefusedNotLower, "it costs USD 10 a month as planned and USD 12 with size small"},
		{"defaulted", priced("10", mapping.Complete), priced("4", mapping.DefaultedAttribute), "6", mapping.DefaultedAttribute, "", ""},
		{"no price once changed", priced("10", mapping.Complete), priced("4", mapping.Complete, LeftOut{Component: "requests", Reason: "none is sold"}), "none", mapping.Complete, RefusedUnsupported, "requests has no price with size small: none is sold"},
		{"another part left out", priced("10", mapping.Complete), priced("4", mapping.Complete, LeftOut{Component: "transfer"}), "none", mapping.Complete, RefusedUnsupported, "the parts not priced differ: none as planned, transfer with size small"},
	} {
		got := Repriced{Setting: "size", Value: "small"}
		got.compare(m, c.planned, c.changed)
		if written(got.Less) != c.less || got.Refused != c.refused || got.Reason != c.reason || got.Quality != c.quality {
			t.Errorf("%s: %s, %+v", c.name, written(got.Less), got)
		}
	}
}

// TestRepricingChangesNoFigureOfThePlan reprices every resource of every
// golden plan and prices the plan again: its summary and its rows are the
// same bytes as before.
func TestRepricingChangesNoFigureOfThePlan(t *testing.T) {
	f := newFixture(t)
	var remedied atomic.Int64
	eachGolden(t, func(t *testing.T, dir string) {
		result, data := f.run(t, dir)
		before, rows := summary(result), rowsOf(t, result, data)
		p, err := plan.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		o := Options{Plan: p, Mappings: f.mappings, Usage: usageOf(t, dir), Bundle: f.bundle, At: estimatetest.At}
		for _, resource := range p.Resources {
			if repriced, err := Reprice(o, resource.Address); err == nil {
				remedied.Add(int64(len(repriced)))
			}
		}
		again, err := Run(o)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range []*Result{result, again} {
			if summary(r) != before || !slices.Equal(rowsOf(t, r, data), rows) {
				t.Errorf("%s: a figure changed", dir)
			}
		}
	})
	// The goldens held under the race detector may have none.
	if remedied.Load() == 0 && raceSlowdown == 1 {
		t.Error("no golden holds a remedy")
	}
}

// TestARemedyNamesTheSettingAsTheFileDoes writes one plan again as a change set
// and as a preview: the offer costs the same less, and its setting is the
// property that the template or the program has.
func TestARemedyNamesTheSettingAsTheFileDoes(t *testing.T) {
	f := newFixture(t)
	doc := supported(t, map[string]any{"engine_version": "11.22", "availability_zone": "eu-central-1a", "engine_lifecycle_support": "open-source-rds-extended-support"})
	data := doc.with(doc.changes())
	p, err := plan.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	stack, inStack, _ := stackWriter{types: stackTypes(t), properties: stackProperties(t)}.write(t, p, data)
	preview, inPreview := previewWriter{types: pulumiTypes(t)}.write(t, p, data)
	less := ""
	for _, c := range []struct {
		text             []byte
		address, setting string
	}{{data, mainInstance, "engine_version"}, {stack, inStack[mainInstance], "Properties.EngineVersion"}, {preview, inPreview[mainInstance], "engineVersion"}} {
		again, err := plan.Parse(c.text)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Reprice(Options{Plan: again, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At}, c.address)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].Setting != c.setting || got[0].Value != "15" || got[0].Less == nil {
			t.Fatalf("%s: %+v, want %s", c.address, got, c.setting)
		}
		if less = cmp.Or(less, got[0].Less.String()); got[0].Less.String() != less {
			t.Errorf("%s: %s less, and the plan %s", c.address, got[0].Less, less)
		}
	}
}
