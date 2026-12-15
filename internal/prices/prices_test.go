package prices

import (
	"errors"
	"os"
	"path/filepath"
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

// writeBundle builds a bundle of one on-demand shard into out.
func writeBundle(t *testing.T, out string, rows []Row, key *testKey) *Manifest {
	t.Helper()
	builder, err := NewBuilder(out)
	if err != nil {
		t.Fatal(err)
	}
	defer builder.Abort()
	shard, err := builder.Create(Shard{Provider: "aws", Service: "AmazonEC2", Region: "eu-central-1", Class: ClassOnDemand, Source: "https://pricing.example/index.csv"})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if err := shard.Write(row); err != nil {
			t.Fatal(err)
		}
	}
	if err := shard.Close(); err != nil {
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

func TestALookupSaysWhyItGivesNoPrice(t *testing.T) {
	ended := testRow("SKUD", "r7i.large", "Linux", "0.2000000000")
	ended.SkuPriceEffectiveEnd = Text("2026-12-01T00:00:00Z")
	odd := testRow("SKUE", "x9.large", "Linux", "0.3000000000")
	odd.PricingUnit, odd.UnitRefusal = "GiBps-mo", Text("AWS states the unit \"GiBps-mo\", which Costroid does not map to a FOCUS unit")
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
	file, err := os.Open(filepath.Join(out, m.BundleID, "aws/AmazonEC2/eu-central-1/ondemand.parquet"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	info, _ := file.Stat()
	opened, err := parquet.OpenFile(file, info.Size())
	if err != nil {
		t.Fatal(err)
	}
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
	if got := opened.Metadata().CreatedBy; got != "costroid price-bundle version 1" {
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
