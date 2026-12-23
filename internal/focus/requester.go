package focus

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// focus15Columns are the columns row version 0.11 adds to version 0.10's. The
// first four are FOCUS 1.5's, and the last is the row contract's own. A line
// of a rows file states all of them or, where an earlier release wrote it,
// none.
var focus15Columns = []string{columnCredentialID, columnPrincipalID, columnRequesterDetails, columnSkuPriceDetails, ColumnRequestKey}

const (
	columnCredentialID     = "CredentialId"
	columnPrincipalID      = "PrincipalId"
	columnRequesterDetails = "RequesterDetails"
	columnSkuPriceDetails  = "SkuPriceDetails"
	// ColumnRequestKey is the column that names the request a row belongs to.
	ColumnRequestKey = "x_CostroidRequestKey"
)

// CredentialID is a row's CredentialId: the credential its SubAccountId
// states. A session id joins rows and names no credential, so a row whose
// SubAccountId is its costroid/session_id states none. FOCUS 1.5 says
// CredentialId "MUST NOT contain a credential value that authenticates a
// request", so a value that reads like a key states none either.
func CredentialID(subAccount, session string) *string {
	if subAccount == session || ReadsLikeKey(subAccount) {
		return nil
	}
	return optional(subAccount)
}

// CredentialDetails are the properties of the Credential entry of
// RequesterDetails. FOCUS 1.5 requires the entry's value to hold at least one
// property. Type is the kind of credential, stated only where Costroid knows
// it: a gateway key's id names an API key. Any other credential is a name the
// rows state, which Costroid did not issue and whose kind it does not know,
// so the entry says only that: x_CredentialBasis "stated".
type CredentialDetails struct {
	Type  string `json:"Type,omitempty"`
	Basis string `json:"x_CredentialBasis,omitempty"`
}

// RequesterEntry is one entry of RequesterDetails.
type RequesterEntry struct {
	Key   string            `json:"key"`
	Value CredentialDetails `json:"value"`
}

// requesterDetails is a row's RequesterDetails: one Credential entry beside a
// CredentialId, and null where the row names no credential.
func requesterDetails(credential *string) []RequesterEntry {
	if credential == nil {
		return nil
	}
	details := CredentialDetails{Basis: "stated"}
	if IsGatewayKeyID(*credential) {
		details = CredentialDetails{Type: "API Key"}
	}
	return []RequesterEntry{{Key: "Credential", Value: details}}
}

// SkuPriceDetails holds the properties a row states of its SKU price. ModelID
// is the model the row is priced as, the one its SkuId names: the details of
// one SkuPriceId are one on every row of it, and a repository's prices.models
// can price two names as one model. The name the agent reported stays in the
// row's costroid/model tag. The row states no model developer, family or
// version, so it names none. TokenCacheAction has no lifetime, and FOCUS 1.5
// says cache retention duration is not one of its values, so a cache write
// keeps its lifetime in x_CacheWriteLifetime.
type SkuPriceDetails struct {
	ModelID            string `json:"ModelId,omitempty"`
	TokenCacheAction   string `json:"TokenCacheAction,omitempty"`
	TokenDirection     string `json:"TokenDirection,omitempty"`
	CacheWriteLifetime string `json:"x_CacheWriteLifetime,omitempty"`
}

// skuPriceDetails is the SkuPriceDetails of a model request's row: its model,
// with FOCUS 1.5's TokenDirection and TokenCacheAction of its class, and a
// cache write's lifetime. An informational class repeats tokens another row
// counts, a web search counts none, and a class this version does not know says
// nothing of them, so none of the three carries a token property.
func skuPriceDetails(model string, class TokenClass) *SkuPriceDetails {
	details := SkuPriceDetails{ModelID: model}
	switch {
	case class == InputUncached:
		details.TokenDirection, details.TokenCacheAction = "Input", "Uncached"
	case class == CacheRead:
		details.TokenDirection, details.TokenCacheAction = "Input", "Read"
	case class.Lifetime() != "":
		details.TokenDirection, details.TokenCacheAction = "Input", "Write"
		details.CacheWriteLifetime = class.Lifetime()
	case class == Output:
		details.TokenDirection = "Output"
	}
	return &details
}

// SkuModel is the model a SkuId names: what lies between the first and the
// last slash of provider/model/class. A SkuId of another shape is its own
// model.
func SkuModel(skuID string) string {
	_, rest, _ := strings.Cut(skuID, "/")
	if end := strings.LastIndex(rest, "/"); end >= 0 {
		return rest[:end]
	}
	return skuID
}

// StatesFocus15 reports whether a line of a rows file holds the columns row
// version 0.11 adds.
func StatesFocus15(fields map[string]json.RawMessage) bool {
	for _, column := range focus15Columns {
		if _, stated := fields[column]; !stated {
			return false
		}
	}
	return true
}

// fillFocus15 adds the columns of row version 0.11 to a line an earlier
// release wrote, which holds none of them. The credential, the requester and
// the SKU price details follow from columns such a line does state. The
// request key does not, because the line names no request, so it is null. A
// line that holds some of the columns is left as it is, for the caller to
// refuse. A line whose other columns do not read is filled with nulls, and
// the caller refuses it for its own fault.
func fillFocus15(fields map[string]json.RawMessage) error {
	for _, column := range focus15Columns {
		if _, stated := fields[column]; stated {
			return nil
		}
	}
	for _, column := range focus15Columns {
		fields[column] = json.RawMessage("null")
	}
	var tags Tags
	if json.Unmarshal(fields[columnTags], &tags) != nil {
		return nil
	}
	model, _ := tags.Text(TagModel)
	if model == "" {
		return nil
	}
	session, _ := tags.Text(TagSessionID)
	credential := CredentialID(textOf(fields["SubAccountId"]), session)
	if sku := textOf(fields["SkuId"]); strings.Count(sku, "/") >= 2 {
		model = SkuModel(sku)
	}
	for column, value := range map[string]any{
		columnCredentialID:     credential,
		columnRequesterDetails: requesterDetails(credential),
		columnSkuPriceDetails:  skuPriceDetails(model, TokenClass(textOf(fields["SkuMeter"]))),
	} {
		cell, err := CompactJSON(value)
		if err != nil {
			return fmt.Errorf("write %s: %w", column, err)
		}
		fields[column] = cell
	}
	return nil
}

// textOf reads a string column, empty where it is null or no string.
func textOf(raw json.RawMessage) string {
	var text string
	_ = json.Unmarshal(raw, &text)
	return text
}

// CompactJSON is a value as a JSON cell holds it: on one line, its strings as
// written.
func CompactJSON(value any) (json.RawMessage, error) {
	var cell bytes.Buffer
	encoder := json.NewEncoder(&cell)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(cell.Bytes()), nil
}
