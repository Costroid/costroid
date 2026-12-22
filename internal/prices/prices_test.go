package prices

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/parquet-go/parquet-go"
	"github.com/parquet-go/parquet-go/format"
)

// Every price in these tests is invented.

func testRow(id, instance, system, price string) Row {
	row := NewListRow()
	row.ServiceProviderName = "AWS"
	row.PricingServiceName = "AmazonEC2"
	row.PricingRegionId = Text("eu-central-1")
	row.SkuId, row.SkuPriceId = id, id+".JRTCKXETXF.6YS6EN2CT7"
	row.SkuPriceDescription = "invented"
	row.ChargeCategory, row.ChargeClass = ChargeUsage, ClassOnDemand
	row.PricingUnit, row.ProviderUnit = "Hours", "Hrs"
	row.UnitPrice, row.QuantityTierMinimum = price, "0"
	row.SkuPriceEffectiveStart = Text("2026-11-01T00:00:00Z")
	row.SkuPriceCreated, row.SkuPriceLastUpdated = "2026-12-01T00:00:00Z", "2026-12-01T00:00:00Z"
	var object Object
	object.Add("Instance Type", instance)
	object.Add("Operating System", system)
	object.Add("Tenancy", "Shared")
	row.SkuAttributes, _ = object.Close()
	object.Add("TermType", "OnDemand")
	row.TermAttributes, _ = object.Close()
	row.SourceUrl, row.SourceVersion = "https://pricing.example/index.csv", "20261201000000"
	return row
}

// writeBundle builds a bundle of one group into out.
func writeBundle(t *testing.T, out string, rows []Row, key *testKey) *Manifest {
	t.Helper()
	builder, err := NewBuilder(out)
	if err != nil {
		t.Fatal(err)
	}
	defer builder.Abort()
	group := builder.Group("aws", "AmazonEC2", "eu-central-1", "https://pricing.example/index.csv", Classes)
	for _, row := range rows {
		if err := group.Add(row); err != nil {
			t.Fatal(err)
		}
	}
	if err := group.Close(); err != nil {
		t.Fatal(err)
	}
	m := Manifest{Generator: Generator{Name: "costroid", Version: "test"}, BuiltAt: "2026-12-15T12:00:00Z", Request: Request{Provider: "aws"}}
	var signed *Manifest
	if key != nil {
		signed, err = builder.Finish(m, key.private)
	} else {
		signed, err = builder.Finish(m, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

var invented = []Row{
	testRow("SKUA", "m7i.large", "Linux", "0.1000000000"),
	testRow("SKUB", "m7i.large", "Windows", "0.1900000000"),
	testRow("SKUC", "c7i.large", "Linux", "0.0900000000"),
}

var december = time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)

func TestALookupThatMatchesTwoPricesIsRefusedNamingBoth(t *testing.T) {
	out := t.TempDir()
	writeBundle(t, out, invented, nil)
	bundle, err := Open(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	query := Query{Provider: "aws", Service: "AmazonEC2", Region: "eu-central-1", Class: ClassOnDemand, Attributes: map[string]string{"Instance Type": "m7i.large"}, At: december}
	_, err = bundle.Lookup(query)
	var refusal *Refusal
	if !errors.As(err, &refusal) || refusal.Kind != Ambiguous {
		t.Fatalf("two matching prices gave %v, want an Ambiguous refusal", err)
	}
	if want := []string{"SKUA.JRTCKXETXF.6YS6EN2CT7", "SKUB.JRTCKXETXF.6YS6EN2CT7"}; !slices.Equal(refusal.Candidates, want) {
		t.Errorf("the refusal names %v, want %v", refusal.Candidates, want)
	}
	if !slices.Equal(refusal.Deciding, []string{"Operating System"}) {
		t.Errorf("the refusal says %v would decide, want Operating System", refusal.Deciding)
	}
	query.Attributes["Operating System"] = "Windows"
	answer, err := bundle.Lookup(query)
	if err != nil {
		t.Fatal(err)
	}
	if answer.Row.SkuPriceId != "SKUB.JRTCKXETXF.6YS6EN2CT7" || answer.Row.UnitPrice != "0.1900000000" {
		t.Errorf("the lookup answered %s at %s", answer.Row.SkuPriceId, answer.Row.UnitPrice)
	}
	if answer.Unsigned == "" {
		t.Error("a price from an unsigned bundle does not say so")
	}
}

// TestALookupForAlikePricesTakesTheLeastIdOnlyWhenEveryPriceAgrees asks
// for a price two meters state, as Azure states a SQL Database size for a
// single database and a pool: with Alike the lookup answers the least id
// and counts the other, and without it, or when the prices differ, it
// refuses.
func TestALookupForAlikePricesTakesTheLeastIdOnlyWhenEveryPriceAgrees(t *testing.T) {
	twin := testRow("SKUT", "m7i.large", "Linux", "0.1000000000")
	differs := testRow("SKUU", "c7i.large", "Linux", "0.0910000000")
	out := t.TempDir()
	writeBundle(t, out, append(slices.Clone(invented), twin, differs), nil)
	bundle, err := Open(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	query := Query{Provider: "aws", Service: "AmazonEC2", Region: "eu-central-1", Class: ClassOnDemand, Attributes: map[string]string{"Instance Type": "m7i.large", "Operating System": "Linux"}, At: december}
	var refusal *Refusal
	if _, err := bundle.Lookup(query); !errors.As(err, &refusal) || refusal.Kind != Ambiguous {
		t.Errorf("two alike prices without Alike gave %v, want an Ambiguous refusal", err)
	}
	query.Alike = true
	answer, err := bundle.Lookup(query)
	if err != nil || answer.Row.SkuPriceId != "SKUA.JRTCKXETXF.6YS6EN2CT7" || answer.Alike != 1 {
		t.Errorf("two alike prices with Alike gave %s, %d others, %v", answer.Row.SkuPriceId, answer.Alike, err)
	}
	query.Attributes["Instance Type"] = "c7i.large"
	if _, err := bundle.Lookup(query); !errors.As(err, &refusal) || refusal.Kind != Ambiguous {
		t.Errorf("two prices that differ with Alike gave %v, want an Ambiguous refusal", err)
	}
	// The same number on another basis is another price.
	perUnit, whole := testRow("SKUV", "m6i.large", "Linux", "0.0500000000"), testRow("SKUW", "m6i.large", "Linux", "0.0500000000")
	whole.PriceBasis = BasisTermTotal
	out = t.TempDir()
	writeBundle(t, out, append(slices.Clone(invented), perUnit, whole), nil)
	if bundle, err = Open(out, nil); err != nil {
		t.Fatal(err)
	}
	query.Attributes["Instance Type"] = "m6i.large"
	if _, err := bundle.Lookup(query); !errors.As(err, &refusal) || refusal.Kind != Ambiguous {
		t.Errorf("one price on two bases with Alike gave %v, want an Ambiguous refusal", err)
	}
}

// TestALookupThatStatesAUnitTellsTwoPricesOfOneNameApart asks for a price
// two rows state under one description, by the hour and by the GiB: the unit
// asked for picks its row, and one neither row states leaves both.
func TestALookupThatStatesAUnitTellsTwoPricesOfOneNameApart(t *testing.T) {
	hour, data := testRow("SKUX", "endpoint", "Linux", "1.7000000000"), testRow("SKUY", "endpoint", "Linux", "0.0900000000")
	data.PricingUnit = "GiB"
	out := t.TempDir()
	writeBundle(t, out, append(slices.Clone(invented), hour, data), nil)
	bundle, err := Open(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	query := Query{Provider: "aws", Service: "AmazonEC2", Region: "eu-central-1", Class: ClassOnDemand, Attributes: map[string]string{"Instance Type": "endpoint", "Operating System": "Linux"}, At: december}
	for _, want := range []Row{hour, data} {
		query.Unit = want.PricingUnit
		answer, err := bundle.Lookup(query)
		if err != nil || answer.Row.UnitPrice != want.UnitPrice {
			t.Errorf("the price by the %s is %s, %v, want %s", want.PricingUnit, answer.Row.UnitPrice, err, want.UnitPrice)
		}
	}
	for _, unit := range []string{"", "Requests"} {
		query.Unit = unit
		var refusal *Refusal
		if _, err := bundle.Lookup(query); !errors.As(err, &refusal) || refusal.Kind != Ambiguous {
			t.Errorf("with the unit %q the lookup gave %v, want an Ambiguous refusal", unit, err)
		}
	}
}

func TestAnAmbiguousLookupGivesEachMatchsValueOfTheAttributesThatTellThemApart(t *testing.T) {
	tiered := testRow("SKUF", "m7i.large", "Linux", "0.0800000000")
	tiered.QuantityTierMinimum = "100"
	var object Object
	object.Add("Instance Type", "m7i.large")
	object.Add("Operating System", "Linux")
	object.Add("Pre Installed S/W", "SQL Std")
	object.Add("Tenancy", "Shared")
	tiered.SkuAttributes, _ = object.Close()
	out := t.TempDir()
	writeBundle(t, out, append(slices.Clone(invented), tiered), nil)
	bundle, err := Open(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = bundle.Lookup(Query{Provider: "aws", Service: "AmazonEC2", Region: "eu-central-1", Class: ClassOnDemand, Attributes: map[string]string{"Instance Type": "m7i.large"}, At: december})
	var refusal *Refusal
	if !errors.As(err, &refusal) || refusal.Kind != Ambiguous {
		t.Fatalf("three matching prices gave %v, want an Ambiguous refusal", err)
	}
	if want := []string{"Operating System", "Pre Installed S/W", "QuantityTierMinimum"}; !slices.Equal(refusal.Deciding, want) {
		t.Fatalf("the refusal says %v would decide, want %v", refusal.Deciding, want)
	}
	want := []Match{
		{"SKUA.JRTCKXETXF.6YS6EN2CT7", []string{"Linux", "", "0"}},
		{"SKUB.JRTCKXETXF.6YS6EN2CT7", []string{"Windows", "", "0"}},
		{"SKUF.JRTCKXETXF.6YS6EN2CT7", []string{"Linux", "SQL Std", "100"}},
	}
	if !reflect.DeepEqual(refusal.Matches, want) {
		t.Errorf("the refusal gives the matches %v, want %v", refusal.Matches, want)
	}
}

func TestALookupSaysWhyItGivesNoPrice(t *testing.T) {
	ended := testRow("SKUD", "r7i.large", "Linux", "0.2000000000")
	ended.SkuPriceEffectiveEnd = Text("2026-12-01T00:00:00Z")
	odd := testRow("SKUE", "x9.large", "Linux", "0.3000000000")
	odd.PricingUnit, odd.UnitRefusal = "Widget-Mo", Text("AWS states the unit \"Widget-Mo\", which Costroid does not map to a FOCUS unit")
	out := t.TempDir()
	writeBundle(t, out, append(slices.Clone(invented), ended, odd), nil)
	bundle, err := Open(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		query Query
		kind  RefusalKind
	}{
		{Query{Provider: "aws", Service: "AmazonEC2", Region: "eu-central-1", Class: ClassOnDemand, Attributes: map[string]string{"Instance Type": "m9.large"}}, NoMatch},
		{Query{Provider: "aws", Service: "AmazonEC2", Region: "eu-central-1", Class: ClassOnDemand, Attributes: map[string]string{"Instance Type": "r7i.large"}}, OutOfRange},
		{Query{Provider: "aws", Service: "AmazonEC2", Region: "eu-central-1", Class: ClassOnDemand, Attributes: map[string]string{"Instance Type": "x9.large"}}, UnitNotUnderstood},
		{Query{Provider: "aws", Service: "AmazonEC2", Region: "eu-central-1-ist-1", Class: ClassOnDemand}, NoShard},
	} {
		test.query.At = december
		_, err := bundle.Lookup(test.query)
		var refusal *Refusal
		if !errors.As(err, &refusal) || refusal.Kind != test.kind {
			t.Errorf("%+v gave %v, want refusal kind %d", test.query.Attributes, err, test.kind)
		}
	}
	answer, err := bundle.Lookup(Query{Provider: "aws", Service: "AmazonEC2", Region: "eu-central-1", Class: ClassOnDemand, Attributes: map[string]string{"Instance Type": "r7i.large"}, At: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)})
	if err != nil || answer.Row.SkuId != "SKUD" {
		t.Errorf("a price on a day it held gave %v, %v", answer.Row.SkuId, err)
	}
}

func TestAChangedShardByteFailsOfflineVerificationNamingTheShard(t *testing.T) {
	out := t.TempDir()
	m := writeBundle(t, out, invented, nil)
	path := filepath.Join(out, m.BundleID, "aws/AmazonEC2/eu-central-1/ondemand.parquet")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)/2] ^= 0x01
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	bundle, err := Open(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	problems := bundle.Verify()
	var mismatch *ShardMismatch
	if len(problems) != 1 || !errors.As(problems[0], &mismatch) {
		t.Fatalf("a changed byte gave %v, want one shard that does not match", problems)
	}
	if mismatch.Path != "aws/AmazonEC2/eu-central-1/ondemand.parquet" || !strings.Contains(mismatch.Error(), "aws/AmazonEC2/eu-central-1/ondemand.parquet") || !strings.Contains(mismatch.Reason, "sha256") {
		t.Errorf("the line reads %q", mismatch.Error())
	}
	if _, err := bundle.Lookup(Query{Provider: "aws", Service: "AmazonEC2", Region: "eu-central-1", Class: ClassOnDemand, At: december}); !errors.As(err, &mismatch) {
		t.Errorf("a lookup in the changed shard gave %v, want the mismatch", err)
	}
}

func TestEveryColumnOfAShardIsPlainEncoded(t *testing.T) {
	out := t.TempDir()
	m := writeBundle(t, out, invented, nil)
	for _, name := range []string{"ondemand.parquet", AttributesFile} {
		file, err := os.Open(filepath.Join(out, m.BundleID, "aws/AmazonEC2/eu-central-1", name))
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		info, _ := file.Stat()
		opened, err := parquet.OpenFile(file, info.Size())
		if err != nil {
			t.Fatal(err)
		}
		plainAndZstd(t, opened)
	}
}

func plainAndZstd(t *testing.T, opened *parquet.File) {
	t.Helper()
	for _, group := range opened.Metadata().RowGroups {
		for _, column := range group.Columns {
			for _, encoding := range column.MetaData.Encoding {
				if encoding != format.Plain && encoding != format.RLE {
					t.Errorf("column %s is encoded %s; a dictionary's indexes differ between amd64 and arm64", column.MetaData.PathInSchema, encoding)
				}
			}
			if column.MetaData.Codec != format.Zstd {
				t.Errorf("column %s is compressed with %s, not zstd", column.MetaData.PathInSchema, column.MetaData.Codec)
			}
		}
	}
	if got := opened.Metadata().CreatedBy; got != "costroid price-bundle version 2" {
		t.Errorf("created_by is %q", got)
	}
}

func TestAManifestOrShardPathThatLeavesTheBundleIsRefused(t *testing.T) {
	out := t.TempDir()
	m := writeBundle(t, out, invented, nil)
	text, err := os.ReadFile(filepath.Join(out, m.BundleID, ManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string][2]string{
		"a path out of the bundle": {`"path": "aws/AmazonEC2/eu-central-1/ondemand.parquet"`, `"path": "../ondemand.parquet"`},
		"another bundle id":        {`"bundle_id": "` + m.BundleID, `"bundle_id": "0000000000000000`},
		"a field it does not know": {`"schema":`, `"extra": 1, "schema":`},
		"another currency":         {`"pricing_currency": "USD"`, `"pricing_currency": "TRY"`},
	} {
		if _, err := parseManifest([]byte(strings.Replace(string(text), change[0], change[1], 1))); err == nil {
			t.Errorf("%s was read", name)
		}
	}
}

func TestAnAttributeObjectLeavesOutEmptyValuesAndRefusesTextThatIsNotUTF8(t *testing.T) {
	var object Object
	object.Add("Instance Type", "m7i.large")
	object.Add("Licence", "")
	object.Add("Note", `a "quoted" <word>`)
	if text, err := object.Close(); err != nil || text != `{"Instance Type":"m7i.large","Note":"a \"quoted\" <word>"}` {
		t.Errorf("the object reads %s, %v", text, err)
	}
	if text, err := object.Close(); err != nil || text != "{}" {
		t.Errorf("an object with no member reads %s, %v", text, err)
	}
	object.Add("Location", "Frankfurt\xff")
	if _, err := object.Close(); err == nil {
		t.Error("a value that is not UTF-8 was written")
	}
	for text, want := range map[string]bool{`{"a":"b"}`: true, `{}`: true, `{"a":1}`: false, `["a"]`: false, `{"a":"b"} {}`: false, ``: false} {
		if stringObject(text) != want {
			t.Errorf("stringObject(%q) is %v", text, !want)
		}
	}
}

func TestABuildRemovesOnlyTheFilesOfItsOwnOlderBundles(t *testing.T) {
	out := t.TempDir()
	mine := map[string]string{
		"my-web-app/manifest.json":          `{"name":"an app of mine"}`,
		"my-web-app/index.html":             "<p>mine</p>",
		"notes/plan.txt":                    "mine",
		"README.txt":                        "mine",
		"0123456789abcdef/manifest.json":    `{"schema":"costroid.price-bundle/v1"}`,
		"0123456789abcdef/aws/kept.parquet": "mine",
	}
	for name, text := range mine {
		path := filepath.Join(out, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	oldest := writeBundle(t, out, invented[:1], nil)
	// A file of mine inside a bundle's directory keeps the directory.
	if err := os.WriteFile(filepath.Join(out, oldest.BundleID, "aws", "note.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := writeBundle(t, out, invented[:2], nil)
	current := writeBundle(t, out, invented, nil)

	for name, text := range mine {
		if got, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(name))); err != nil || string(got) != text {
			t.Errorf("%s reads %q, %v after the builds", name, got, err)
		}
	}
	if got, err := os.ReadFile(filepath.Join(out, oldest.BundleID, "aws", "note.txt")); err != nil || string(got) != "mine" {
		t.Errorf("a file of mine in an old bundle's directory reads %q, %v", got, err)
	}
	for _, name := range []string{ManifestFile, filepath.FromSlash(oldest.Shards[0].Path)} {
		if _, err := os.Stat(filepath.Join(out, oldest.BundleID, name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the oldest bundle's %s is still there: %v", name, err)
		}
	}
	for _, m := range []*Manifest{before, current} {
		if _, err := os.Stat(filepath.Join(out, m.BundleID, ManifestFile)); err != nil {
			t.Errorf("bundle %s, in use or in use before, is gone: %v", m.BundleID, err)
		}
	}
	entries, _ := os.ReadDir(out)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), stagingPrefix) {
			t.Errorf("%s was left behind", entry.Name())
		}
	}
}

func TestValuesAnswersWhatAnAttributeStatesInOrder(t *testing.T) {
	out := t.TempDir()
	writeBundle(t, out, invented, nil)
	bundle, err := Open(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	values, err := bundle.Values("aws", "AmazonEC2", "eu-central-1", "Instance Type")
	if err != nil || !slices.Equal(values, []string{"c7i.large", "m7i.large"}) {
		t.Errorf("Instance Type states %v, %v", values, err)
	}
	for range 2 {
		values[0] = "changed"
		values, _ = bundle.Values("aws", "AmazonEC2", "eu-central-1", "Instance Type")
	}
	if again := values; !slices.Equal(again, []string{"c7i.large", "m7i.large"}) {
		t.Errorf("asked again, Instance Type states %v: a caller's change reached the next", again)
	}
	if values, err := bundle.Values("aws", "AmazonEC2", "eu-central-1", "Nothing"); err != nil || len(values) != 0 {
		t.Errorf("an attribute no price states gave %v, %v", values, err)
	}
	var refusal *Refusal
	if _, err := bundle.Values("aws", "AmazonEC2", "eu-west-1", "Instance Type"); !errors.As(err, &refusal) || refusal.Kind != NoShard {
		t.Errorf("a region the bundle does not hold gave %v", err)
	}
}

// TestValuesWhereAnswersOnlyWhatThePricesOfAQueryState narrows an
// attribute's values to the prices that state every attribute asked for.
func TestValuesWhereAnswersOnlyWhatThePricesOfAQueryState(t *testing.T) {
	out := t.TempDir()
	writeBundle(t, out, invented, nil)
	bundle, err := Open(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		where map[string]string
		want  []string
	}{
		{map[string]string{"Operating System": "Windows"}, []string{"m7i.large"}},
		{map[string]string{"Operating System": "Linux"}, []string{"c7i.large", "m7i.large"}},
		{nil, []string{"c7i.large", "m7i.large"}},
	} {
		values, err := bundle.ValuesWhere("aws", "AmazonEC2", "eu-central-1", "Instance Type", tc.where)
		if err != nil || !slices.Equal(values, tc.want) {
			t.Errorf("where %v: %v, %v; want %v", tc.where, values, err, tc.want)
		}
	}
	var refusal *Refusal
	if _, err := bundle.ValuesWhere("aws", "AmazonEC2", "eu-central-1", "Instance Type", map[string]string{"Operating System": "Plan 9"}); !errors.As(err, &refusal) || refusal.Kind != NoMatch {
		t.Errorf("a value no price states gave %v", err)
	}
	if _, err := bundle.ValuesWhere("aws", "AmazonEC2", "eu-west-1", "Instance Type", map[string]string{"Operating System": "Linux"}); !errors.As(err, &refusal) || refusal.Kind != NoShard {
		t.Errorf("a region the bundle does not hold gave %v", err)
	}
}

// TestTheSameQueryAskedAgainReadsNoRowAgain asks one query twice, as a plan of
// many instances of one type does, and a query in another order of the same
// attributes: only the first reads the shard. A refusal asked again is a copy
// the caller may change.
func TestTheSameQueryAskedAgainReadsNoRowAgain(t *testing.T) {
	out := t.TempDir()
	writeBundle(t, out, invented, nil)
	bundle, err := Open(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	query := func(attributes map[string]string) Query {
		return Query{Provider: "aws", Service: "AmazonEC2", Region: "eu-central-1", Class: ClassOnDemand, Attributes: attributes, At: december}
	}
	first, err := bundle.Lookup(query(map[string]string{"Instance Type": "m7i.large", "Operating System": "Windows"}))
	if err != nil {
		t.Fatal(err)
	}
	shard := bundle.shards[ShardPath("aws", "AmazonEC2", "eu-central-1", ClassOnDemand)]
	read := shard.read.Load()
	again, err := bundle.Lookup(query(map[string]string{"Operating System": "Windows", "Instance Type": "m7i.large"}))
	if err != nil || again.Row.SkuPriceId != first.Row.SkuPriceId {
		t.Fatalf("asked again: %s, %v", again.Row.SkuPriceId, err)
	}
	if shard.read.Load() != read {
		t.Errorf("the same query read %d row groups again", shard.read.Load()-read)
	}
	_, err = bundle.Lookup(query(map[string]string{"Instance Type": "m9.large"}))
	var refusal *Refusal
	if !errors.As(err, &refusal) {
		t.Fatalf("an instance type no price states gave %v", err)
	}
	refusal.Reason = "changed"
	_, err = bundle.Lookup(query(map[string]string{"Instance Type": "m9.large"}))
	if errors.As(err, &refusal) && refusal.Reason == "changed" {
		t.Error("a refusal asked again is the one an earlier caller changed")
	}
	if other, err := bundle.Lookup(Query{Provider: "aws", Service: "AmazonEC2", Region: "eu-central-1", Class: ClassOnDemand,
		Attributes: map[string]string{"Instance Type": "m7i.large", "Operating System": "Windows"}, At: december.AddDate(-1, 0, 0)}); err == nil && other.Row.SkuPriceId == first.Row.SkuPriceId && shard.read.Load() == read {
		t.Error("a query at another moment was answered from the first")
	}
}
