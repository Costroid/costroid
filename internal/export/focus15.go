package export

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/focus"
)

// FOCUS 1.5, the tag v1.5 of the specification (commit
// 09d09ab07fbbb098eea09452222154c5d14eb407), released 2026-12-03 with the
// files FOCUS_spec-v1_5.pdf, FOCUS_specification-v1.5.zip and model-1.5.json
// (https://github.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS_Spec/releases/tag/v1.5,
// retrieved 2026-12-06), adds the SkuPriceDetails properties of AI Model
// Billing and the columns of requester attribution. The schema metadata
// declares it as the release names it, 1.5.
const (
	focus15Version = "1.5"
	// focus15SchemaDate is the day this schema was written. A change to the
	// columns or the version makes a new schema, with a new id and a new date.
	focus15SchemaDate = "2026-12-06T00:00:00Z"
	focus15Generator  = "Costroid"
	focus15Instance   = "Costroid rows"
	focus15Dataset    = "CostAndUsage"
	focus15DataFile   = "data/cost-and-usage.csv"
	focus15DataIndex  = "data/cost-and-usage-metadata.json"
	focus15Generators = "metadata/data_generator.json"
	focus15Instances  = "metadata/dataset_instances.json"
	focus15TagPrefix  = "costroid/"
)

// focus15Column is a column of the file and its FOCUS data type.
type focus15Column struct{ name, kind string }

// focus15Columns are the columns of a file of default rows: every FOCUS 1.5
// column a row fills, in the specification's alphabetical order, then the
// custom columns. Each FOCUS column has the data type of its Cost and Usage
// column table.
var focus15Columns = []focus15Column{
	{"BilledCost", "DECIMAL"}, {"BillingAccountId", "STRING"}, {"BillingAccountName", "STRING"},
	{"BillingCurrency", "STRING"}, {"BillingPeriodEnd", "DATETIME"}, {"BillingPeriodStart", "DATETIME"},
	{"ChargeCategory", "STRING"}, {"ChargeClass", "STRING"}, {"ChargeDescription", "STRING"},
	{"ChargeFrequency", "STRING"}, {"ChargePeriodEnd", "DATETIME"}, {"ChargePeriodStart", "DATETIME"},
	{"ConsumedQuantity", "DECIMAL"}, {"ConsumedUnit", "STRING"}, {"ContractedCost", "DECIMAL"},
	{"ContractedUnitPrice", "DECIMAL"}, {"CredentialId", "STRING"}, {"EffectiveCost", "DECIMAL"},
	{"HostProviderName", "STRING"}, {"InvoiceIssuerName", "STRING"}, {"ListCost", "DECIMAL"},
	{"ListUnitPrice", "DECIMAL"}, {"PricingCategory", "STRING"}, {"PricingQuantity", "DECIMAL"},
	{"PricingUnit", "STRING"}, {"PrincipalId", "STRING"}, {"RegionId", "STRING"},
	{"RegionName", "STRING"}, {"RequesterDetails", "JSON"}, {"ServiceCategory", "STRING"},
	{"ServiceName", "STRING"}, {"ServiceProviderName", "STRING"}, {"ServiceSubcategory", "STRING"},
	{"SkuId", "STRING"}, {"SkuMeter", "STRING"}, {"SkuPriceDetails", "JSON"},
	{"SkuPriceId", "STRING"}, {"SubAccountId", "STRING"}, {"SubAccountName", "STRING"},
	{"Tags", "JSON"}, {"x_CostroidCatalogVersion", "STRING"}, {"x_CostroidOvershootBound", "DECIMAL"},
	{"x_CostroidRowId", "STRING"}, {"x_CostroidServiceTier", "STRING"},
}

// focus15StrictColumns are the columns of a file of strict rows: the default
// file's, with x_CostroidMeasuredCost in its alphabetical place among the
// custom columns. The columns differ, so the schema and its id differ too.
var focus15StrictColumns = withColumn(focus15Columns, focus15Column{focus.ColumnMeasuredCost, "DECIMAL"})

// withColumn is the columns with one more custom column, placed before the
// first custom column whose name sorts after it, so the custom columns stay in
// name order.
func withColumn(columns []focus15Column, added focus15Column) []focus15Column {
	at := slices.IndexFunc(columns, func(column focus15Column) bool {
		return strings.HasPrefix(column.name, "x_") && column.name > added.name
	})
	if at < 0 {
		at = len(columns)
	}
	return slices.Insert(slices.Clone(columns), at, added)
}

// skuPriceDetails holds the properties a row states. ModelId is the model
// the row is priced as, the one its SkuId names: the details of one
// SkuPriceId are one on every row of it, and a repository's prices.models can
// price two names as one model. The name the agent reported stays in the
// row's costroid/model tag. The row states no model developer, family or
// version, so the file names none. TokenCacheAction has no lifetime, and FOCUS 1.5 says
// cache retention duration is not one of its values, so a cache write keeps
// its lifetime in x_CacheWriteLifetime. x_CatalogSkuPriceId is the catalog's
// id of a row the file gives an id of its own.
type skuPriceDetails struct {
	ModelID            string `json:"ModelId,omitempty"`
	TokenCacheAction   string `json:"TokenCacheAction,omitempty"`
	TokenDirection     string `json:"TokenDirection,omitempty"`
	CacheWriteLifetime string `json:"x_CacheWriteLifetime,omitempty"`
	CatalogSkuPriceID  string `json:"x_CatalogSkuPriceId,omitempty"`
}

// tokenProperties are FOCUS 1.5's TokenDirection and TokenCacheAction of a
// class, and a cache write's lifetime. A class this version does not know
// carries neither property.
func tokenProperties(class focus.TokenClass) skuPriceDetails {
	switch {
	case class == focus.InputUncached:
		return skuPriceDetails{TokenDirection: "Input", TokenCacheAction: "Uncached"}
	case class == focus.CacheRead:
		return skuPriceDetails{TokenDirection: "Input", TokenCacheAction: "Read"}
	case class.Lifetime() != "":
		return skuPriceDetails{TokenDirection: "Input", TokenCacheAction: "Write", CacheWriteLifetime: class.Lifetime()}
	case class == focus.Output:
		return skuPriceDetails{TokenDirection: "Output"}
	}
	return skuPriceDetails{}
}

// columnDefinition is one column of the schema metadata. NumberScale is the
// row contract's 12 fractional digits.
type columnDefinition struct {
	ColumnName          string   `json:"ColumnName"`
	DataType            string   `json:"DataType"`
	NumberScale         int      `json:"NumberScale,omitempty"`
	ProviderTagPrefixes []string `json:"ProviderTagPrefixes,omitempty"`
}

type focus15Schema struct {
	SchemaID          string             `json:"SchemaId"`
	FocusVersion      string             `json:"FocusVersion"`
	CreationDate      string             `json:"CreationDate"`
	DatasetInstanceID string             `json:"DatasetInstanceId"`
	ColumnDefinition  []columnDefinition `json:"ColumnDefinition"`
}

type datasetInstance struct {
	DatasetInstanceID   string `json:"DatasetInstanceId"`
	DatasetInstanceName string `json:"DatasetInstanceName"`
	FocusDatasetID      string `json:"FocusDatasetId"`
}

type dataLocation struct {
	Filepath   string `json:"filepath"`
	TotalBytes int    `json:"total_bytes"`
	TotalRows  int    `json:"total_rows"`
}

type dataIndex struct {
	SchemaID     string         `json:"SchemaId"`
	DataLocation []dataLocation `json:"data_location"`
}

// writeFocus15 writes the rows as FOCUS 1.5's Cost and Usage dataset, with
// its metadata laid out as the specification's metadata examples lay theirs
// out: the data generator, the dataset instance and the schema under
// metadata/, and beside the data, a file naming its schema. An informational
// row is left out, because its tokens are counted on another row, and FOCUS
// 1.5's ConsumedQuantity "MUST NOT include tokens counted on a different row"
// as a cache read or write.
//
// A file holds rows of one profile. A file of strict rows has EffectiveCost 0
// on every row, as the rows state it, and the figure in x_CostroidMeasuredCost,
// so its columns, and with them its schema, are its own. A file whose rows mix
// the two profiles is refused, with the first row of each named: some of its
// figures would stand in EffectiveCost and the rest beside it.
func writeFocus15(rows table, profiles []rowProfile) (Export, error) {
	sources := rows.rows()
	if len(profiles) != len(sources) {
		return Export{}, fmt.Errorf("export: %d rows and the profiles of %d", len(sources), len(profiles))
	}
	profile, err := fileProfile(sources, profiles)
	if err != nil {
		return Export{}, err
	}
	columns := focus15Columns
	if profile == focus.ProfileStrict {
		columns = focus15StrictColumns
	}
	records := make([][]string, 0, len(rows.records))
	omitted := 0
	for i, source := range sources {
		if focus.TokenClass(source.cell("SkuMeter")).Informational() {
			omitted++
			continue
		}
		record, err := focus15Record(source, columns, profiles[i].measured)
		if err != nil {
			return Export{}, err
		}
		records = append(records, record)
	}
	header := make([]string, len(columns))
	for i, column := range columns {
		header[i] = column.name
	}
	body, err := csvFile(header, records)
	if err != nil {
		return Export{}, err
	}
	instance := datasetInstance{DatasetInstanceID: derivedID(focus15Generator + " " + focus15Instance), DatasetInstanceName: focus15Instance, FocusDatasetID: focus15Dataset}
	schema, err := focus15SchemaOf(instance.DatasetInstanceID, columns)
	if err != nil {
		return Export{}, err
	}
	parts := []struct {
		name, note string
		value      any
	}{
		{focus15Generators, "FOCUS data generator metadata", map[string]string{"DataGenerator": focus15Generator}},
		{focus15Instances, "FOCUS dataset instance metadata", []datasetInstance{instance}},
		{"metadata/schemas/schema-" + schema.SchemaID + ".json", "FOCUS schema metadata", schema},
		{focus15DataIndex, "FOCUS schema reference", dataIndex{SchemaID: schema.SchemaID, DataLocation: []dataLocation{{Filepath: focus15DataFile, TotalBytes: len(body), TotalRows: len(records)}}}},
	}
	files := []File{{Name: focus15DataFile, Body: body, Rows: len(records)}}
	for _, part := range parts {
		encoded, err := encodeJSON(part.value)
		if err != nil {
			return Export{}, err
		}
		files = append(files, File{Name: part.name, Body: encoded, Note: part.note})
	}
	return Export{Files: files, OmittedInformational: omitted}, nil
}

// fileProfile is the one profile of the file's rows, or the refusal of rows
// that mix two, which names the first row of each.
func fileProfile(sources []row, profiles []rowProfile) (focus.Profile, error) {
	first := map[focus.Profile]int{}
	for i, stated := range profiles {
		if _, seen := first[stated.profile]; !seen {
			first[stated.profile] = i
		}
	}
	if len(first) < 2 {
		if len(profiles) > 0 {
			return profiles[0].profile, nil
		}
		return focus.ProfileDefault, nil
	}
	return "", &RowsError{
		Format: Focus15,
		Rows: []string{
			sources[first[focus.ProfileDefault]].name() + ", the first default row",
			sources[first[focus.ProfileStrict]].name() + ", the first strict row",
		},
		Reason: "a file holds rows of one profile: a default row keeps its figure in EffectiveCost, and a strict row in " + focus.ColumnMeasuredCost,
	}
}

// focus15Record is a row's cells in the file's columns. measured is a strict
// row's figure, which x_CostroidMeasuredCost holds.
func focus15Record(source row, columns []focus15Column, measured string) ([]string, error) {
	_, tags, err := orderedTags(source.cell("Tags"))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", source.name(), err)
	}
	credential, err := credentialOf(source, tags)
	if err != nil {
		return nil, err
	}
	priceID, catalogID := skuPriceIDOf(source)
	details, err := skuPriceDetailsOf(source, tags, catalogID)
	if err != nil {
		return nil, err
	}
	requester, err := requesterDetailsOf(source, credential)
	if err != nil {
		return nil, err
	}
	record := make([]string, len(columns))
	for i, column := range columns {
		switch column.name {
		case focus.ColumnMeasuredCost:
			record[i] = measured
		case "CredentialId":
			record[i] = credential
		case "PrincipalId":
			// No row states a principal, so PrincipalId is null.
		case "RequesterDetails":
			record[i] = requester
		case "SkuPriceDetails":
			record[i] = details
		case "SkuPriceId":
			record[i] = priceID
		default:
			record[i] = source.cell(column.name)
		}
	}
	return record, nil
}

// credentialOf is a row's CredentialId: the credential its SubAccountId
// states. FOCUS 1.5 states CredentialId "MUST NOT contain a credential value
// that authenticates a request", so a SubAccountId that reads like a key
// refuses the export, and the value is never repeated. So does a
// SubAccountName that reads like a key, because the name stands for the same
// credential. A SubAccountId that is the session id names no credential, so
// CredentialId is null.
func credentialOf(source row, tags map[string]string) (string, error) {
	stated := source.cell("SubAccountId")
	if focus.ReadsLikeKey(stated) {
		return "", &RowsError{Format: Focus15, Rows: []string{source.name()}, Reason: "SubAccountId reads like a key, and a CredentialId never holds a value that authenticates a request"}
	}
	if focus.ReadsLikeKey(source.cell("SubAccountName")) {
		return "", &RowsError{Format: Focus15, Rows: []string{source.name()}, Reason: "SubAccountName reads like a key, and a credential's name never holds a value that authenticates a request"}
	}
	if stated == tags[focus.TagSessionID] {
		return "", nil
	}
	return stated, nil
}

// credentialDetails are the properties of the Credential entry of
// RequesterDetails. FOCUS 1.5 requires the entry's value to hold at least one
// property. Type is the kind of credential, stated only where Costroid knows
// it: a gateway key's id names an API key. Any other credential is a name the
// rows state, which Costroid did not issue and whose kind it does not know,
// so the entry says only that: x_CredentialBasis "stated".
type credentialDetails struct {
	Type  string `json:"Type,omitempty"`
	Basis string `json:"x_CredentialBasis,omitempty"`
}

// requesterEntry is one entry of RequesterDetails.
type requesterEntry struct {
	Key   string            `json:"key"`
	Value credentialDetails `json:"value"`
}

// requesterDetailsOf is a row's RequesterDetails: one Credential entry beside
// a CredentialId, and null where the row names no credential.
func requesterDetailsOf(source row, credential string) (string, error) {
	if credential == "" {
		return "", nil
	}
	details := credentialDetails{Basis: "stated"}
	if focus.IsGatewayKeyID(credential) {
		details = credentialDetails{Type: "API Key"}
	}
	return compactJSON(source, "RequesterDetails", []requesterEntry{{Key: "Credential", Value: details}})
}

// skuPriceIDOf is a row's SkuPriceId in the file, and the catalog's id where
// the file gives the row another. A row the catalog's fallback tier priced
// holds the fallback's id, <provider>:fallback:<class>, which names no model.
// FOCUS 1.5 says a SkuPriceId "MUST have one and only one parent SkuId" and
// "one and only one ListUnitPrice" for a provider, a currency and a
// ChargePeriodStart. So the file gives such a row an id made of what decides
// its price in one catalog: the catalog's id, for the provider and the class;
// the region, or global, for the data-residency multiplier; and the model of
// its SkuId, which decides whether that multiplier applies and is the id's one
// parent. The model goes last, because a model's name may hold a colon. Like
// the catalog's own ids, the id names no catalog version, so it stays the
// same across releases. A row that states no catalog version was priced by no
// catalog, so the id it states is no catalog's, and it keeps it.
func skuPriceIDOf(source row) (id, catalogID string) {
	id = source.cell("SkuPriceId")
	noted, _ := focus.FallbackNoted(source.cell("ChargeDescription"))
	if !noted || id == "" || source.cell("x_CostroidCatalogVersion") == "" {
		return id, ""
	}
	region := cmp.Or(source.cell("RegionId"), focus.RegionGlobal)
	return strings.Join([]string{id, region, skuModel(source.cell("SkuId"))}, ":"), id
}

// skuModel is the model a SkuId names: what lies between the first and the
// last slash of provider/model/class. A SkuId of another shape is its own
// model.
func skuModel(skuID string) string {
	_, rest, _ := strings.Cut(skuID, "/")
	if end := strings.LastIndex(rest, "/"); end >= 0 {
		return rest[:end]
	}
	return skuID
}

// skuPriceDetailsOf is a row's SkuPriceDetails, null where the row has no
// SkuPriceId or states no property. Where the file gives a fallback row an id
// of its own, x_CatalogSkuPriceId keeps the catalog's id, so the row can be
// joined back to the sheet's fallback row.
func skuPriceDetailsOf(source row, tags map[string]string, catalogID string) (string, error) {
	if source.cell("SkuPriceId") == "" {
		return "", nil
	}
	details := tokenProperties(focus.TokenClass(source.cell("SkuMeter")))
	details.ModelID = tags[focus.TagModel]
	if sku := source.cell("SkuId"); details.ModelID != "" && strings.Count(sku, "/") >= 2 {
		details.ModelID = skuModel(sku)
	}
	details.CatalogSkuPriceID = catalogID
	if details == (skuPriceDetails{}) {
		return "", nil
	}
	return compactJSON(source, "SkuPriceDetails", details)
}

// compactJSON is a JSON cell of a row's column, on one line, its strings as
// written.
func compactJSON(source row, column string, value any) (string, error) {
	var cell bytes.Buffer
	encoder := json.NewEncoder(&cell)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return "", fmt.Errorf("%s: write %s: %w", source.name(), column, err)
	}
	return string(bytes.TrimSpace(cell.Bytes())), nil
}

// focus15SchemaOf is the schema of the file's columns. Its id is derived from
// the version and the columns, so the same columns keep the same id.
func focus15SchemaOf(instance string, columns []focus15Column) (focus15Schema, error) {
	definitions := make([]columnDefinition, len(columns))
	for i, column := range columns {
		definitions[i] = columnDefinition{ColumnName: column.name, DataType: column.kind}
		if column.kind == "DECIMAL" {
			definitions[i].NumberScale = focus.MaxScale
		}
		if column.name == "Tags" {
			definitions[i].ProviderTagPrefixes = []string{focus15TagPrefix}
		}
	}
	shape, err := json.Marshal(definitions)
	if err != nil {
		return focus15Schema{}, fmt.Errorf("write the FOCUS schema: %w", err)
	}
	return focus15Schema{
		SchemaID:          derivedID(focus15Version + " " + string(shape)),
		FocusVersion:      focus15Version,
		CreationDate:      focus15SchemaDate,
		DatasetInstanceID: instance,
		ColumnDefinition:  definitions,
	}, nil
}

// derivedID is a GUID derived from text: the first 16 bytes of its SHA-256,
// marked as a version 8 UUID, the version RFC 9562 leaves to custom content.
func derivedID(text string) string {
	sum := sha256.Sum256([]byte(text))
	id := slices.Clone(sum[:16])
	id[6] = id[6]&0x0f | 0x80
	id[8] = id[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[0:4], id[4:6], id[6:8], id[8:10], id[10:16])
}

// encodeJSON is a value as indented JSON with a final newline, its strings
// as written.
func encodeJSON(value any) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return nil, fmt.Errorf("write JSON: %w", err)
	}
	return out.Bytes(), nil
}
