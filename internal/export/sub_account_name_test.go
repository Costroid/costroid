package export

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
)

// gatewayKeyIDForTests is the id of a key a gateway made: the SHA-256 of
// "sk-export-tests-key" in lower-case hex.
const gatewayKeyIDForTests = "ea88c5572cfe030c5ae3ee6d52d976bd0364975becf5f6fc686dd86a3ffc7a54"

// wholeRowFormats are the formats that write whole FOCUS rows, each of which
// holds both SubAccountId and SubAccountName.
var wholeRowFormats = []Format{FocusCSV, Harness, Cloudability, Ternary, Focus15}

// rowsOfBothKinds are the example rows, one of which states a credential with
// no name, and two rows of a gateway key: one as this release writes it, and
// one as a release before the name wrote it.
func rowsOfBothKinds(t *testing.T) []map[string]any {
	t.Helper()
	lines := exampleLines(t)
	written := focus.NewRow(focus.Charge{
		RowID: focus.RowIdentity("req-export-gateway", focus.Output), Provider: "example-ai", ServiceProviderName: "Example AI",
		Model: "example-large-1", Class: focus.Output, Tokens: 1000,
		Start: time.Date(2026, 10, 14, 12, 0, 0, 0, time.UTC), End: time.Date(2026, 10, 14, 12, 0, 1, 0, time.UTC),
		Account: "org-example-0001", Credential: gatewayKeyIDForTests, CatalogVersion: "0.0.0",
		Price: &focus.Price{SkuPriceID: "example-ai/example-large-1/output/standard", PricingUnit: "1000000 Tokens", ListUnitPrice: decimal.MustParse("15")},
		Basis: focus.Measured, Tags: map[string]string{
			"costroid/repo": "github.com/example/widgets", "costroid/pr": "1423", "costroid/workflow_run_id": "16873409921",
			focus.TagCostBasis: string(focus.Measured), focus.TagModel: "example-large-1",
		},
	})
	var encoded bytes.Buffer
	if err := focus.NewWriter(&encoded).Write(written); err != nil {
		t.Fatal(err)
	}
	var fields, earlier map[string]any
	for _, into := range []*map[string]any{&fields, &earlier} {
		if err := json.Unmarshal(encoded.Bytes(), into); err != nil {
			t.Fatal(err)
		}
	}
	earlier["x_CostroidRowId"] = focus.RowIdentity("req-export-gateway-earlier", focus.Output)
	earlier["SubAccountName"] = nil
	return append(lines, fields, earlier)
}

// csvBodies are the CSV files an export wrote, each by its name and read as
// plain text: a gzip file is opened, and a metadata file is left out.
func csvBodies(t *testing.T, written Export) map[string][]byte {
	t.Helper()
	bodies := map[string][]byte{}
	for _, file := range written.Files {
		switch {
		case file.Name == "" || strings.HasSuffix(file.Name, ".csv"):
			bodies[file.Name] = file.Body
		case strings.HasSuffix(file.Name, ".csv.gz"):
			bodies[file.Name] = gunzipped(t, file.Body)
		}
	}
	if len(bodies) == 0 {
		t.Fatal("the export wrote no CSV file")
	}
	return bodies
}

// TestTheFocusFilesStateSubAccountNameBesideEverySubAccountId reads every
// FOCUS file export writes, of rows of both kinds, and finds a name beside
// every SubAccountId and none beside a null one. A credential the rows name is
// its own name, and a gateway key's id is named "gateway key " and the id,
// whether its row stated the name or not.
func TestTheFocusFilesStateSubAccountNameBesideEverySubAccountId(t *testing.T) {
	want := map[string]string{
		"workspace-ci":       "CI",
		"gateway-key-ci":     "gateway-key-ci",
		gatewayKeyIDForTests: "gateway key " + gatewayKeyIDForTests,
		"":                   "",
	}
	for _, format := range wholeRowFormats {
		t.Run(string(format), func(t *testing.T) {
			written := write(t, format, encodeLines(t, rowsOfBothKinds(t)))
			seen := map[string]int{}
			for file, body := range csvBodies(t, written) {
				header, rows := parsedCSV(t, body)
				for _, record := range rows {
					id, name := cellOf(t, header, record, "SubAccountId"), cellOf(t, header, record, "SubAccountName")
					expected, known := want[id]
					if !known || name != expected {
						t.Errorf("%s: SubAccountId %q states SubAccountName %q, want %q", file, id, name, expected)
					}
					seen[id]++
				}
			}
			if seen[gatewayKeyIDForTests] != 2 || seen["gateway-key-ci"] != 1 || seen["workspace-ci"] == 0 || seen[""] == 0 {
				t.Errorf("the files hold the credentials %v", seen)
			}
		})
	}
}

// TestANameNeverHoldsAKeysValue holds the name to the refusal that keeps a key
// out of SubAccountId: no writer copies a value that reads like a key into the
// name, a FOCUS file a run reads never keeps a name that does, every format
// leaves such a credential unnamed, and FOCUS 1.5 refuses a row whose name
// reads like a key without repeating it.
func TestANameNeverHoldsAKeysValue(t *testing.T) {
	const key = "sk-ant-api03-example-not-a-real-key"
	if row := focus.NewRow(focus.Charge{Credential: key, Class: focus.Output}); row.SubAccountName != nil {
		t.Errorf("a row of a credential that reads like a key names it %q", *row.SubAccountName)
	}
	for stated, want := range map[[2]string]string{
		{"workspace-ci", key}: "workspace-ci",
		{key, ""}:             "",
		{key, key}:            "",
	} {
		row := focusfile.Estimate{SubAccount: stated[0], SubAccountName: stated[1], Figure: decimal.MustParse("1"), Currency: "USD"}.Row()
		got := ""
		if row.SubAccountName != nil {
			got = *row.SubAccountName
		}
		if got != want {
			t.Errorf("an estimate of %q stating %q is named %q, want %q", stated[0], stated[1], got, want)
		}
	}
	keyed := exampleLines(t)
	keyed[0]["SubAccountId"], keyed[0]["SubAccountName"] = key, nil
	for _, format := range []Format{FocusCSV, Harness, Cloudability, Ternary} {
		for name, body := range csvBodies(t, write(t, format, encodeLines(t, keyed))) {
			if count := bytes.Count(body, []byte(key)); count != 1 {
				t.Errorf("%s %s holds the key %d times, want once, in SubAccountId", format, name, count)
			}
		}
	}
	named := exampleLines(t)
	named[0]["SubAccountName"] = key
	_, err := Write(Focus15, bytes.NewReader(encodeLines(t, named)), testOptions)
	var refused *RowsError
	if !errors.As(err, &refused) || !strings.Contains(err.Error(), "row 1 ") || !strings.Contains(err.Error(), "SubAccountName reads like a key") {
		t.Fatalf("a name that reads like a key: %v", err)
	}
	if strings.Contains(err.Error(), key) {
		t.Error("the refusal repeats the key")
	}
}
