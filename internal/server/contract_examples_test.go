package server

import (
	"bytes"
	"cmp"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/contracttest"
	"github.com/Costroid/costroid/internal/docstest"
	"github.com/Costroid/costroid/internal/oidc"
	"github.com/Costroid/costroid/internal/oidc/oidctest"
	"github.com/Costroid/costroid/internal/store"
	"github.com/Costroid/costroid/internal/store/storetest"
)

// The examples of integration/v0.7 that costroid serve receives, as it
// receives them. The contract is written for Costroid Platform's wire, and the
// service's wire is its own, so each example is carried onto it unchanged in
// what it states:
//
//   - The run token is the bearer. An issuer the contract names is the stub of
//     its kind. An audience the contract builds for the examples' tenant, of
//     its rows or of a credential write, is the service's one audience, because
//     a token minted for this service carries it; any other stays foreign.
//   - A credential write is sent to the service's path: the attestation's key
//     id and repository in its body, the spend's repository in its body, the
//     key id in the spend's path. A token of a credential write carries the
//     gateway's environment, which the service requires and the contract does
//     not name.
//   - The tenant binds the owner id of the request's installation when the
//     installation is bound: a GitHub installation's owner id as a
//     github-owner binding, a GitLab namespace's id as a gitlab-namespace one.
//     A batch's tenant binds the examples' owner id.
//   - What the ledger holds before a request is written to the store as the
//     example states it.
//   - A row states the usage of the contract's export body, whose provider is
//     synthetic, at a model the pinned catalog prices.

const (
	// contractTenantAudience begins each audience the contract builds for the
	// examples' tenant.
	contractTenantAudience = "https://app.costroid.com/tenants/org_01JEXAMPLE0001"
	contractGitHubIssuer   = "https://token.actions.githubusercontent.com"
	contractGitLabIssuer   = "https://gitlab.com"
	// exampleIngestKey is the examples' tenant's ingest key, the bearer of a
	// batch sent without a run token.
	exampleIngestKey = "costroid_ik_example-test-key"
	exampleRepo      = "github.com/example/widgets"
	examplePull      = "1423"
	// differencesHeading names the table of docs/serve.md the walk holds.
	differencesHeading = "Where the service differs from the integration contract"
)

// contractAudience is an audience the contract builds for the examples'
// tenant: its rows, or one credential write of one key, run and attempt.
var contractAudience = regexp.MustCompile(`^` + regexp.QuoteMeta(contractTenantAudience) +
	`/(rows|credentials/[0-9a-f]{64}/[0-9]+/[0-9]+(/spend)?)$`)

// contractStatus is the status the contract's refusal tables give each code a
// statement or a run token is refused with. A batch's failure codes arrive on
// a batch that was accepted, 202.
var contractStatus = map[string]int{
	"TOOL_INPUT_INVALID":                  http.StatusBadRequest,
	"RUN_TOKEN_INVALID":                   http.StatusForbidden,
	"RUN_TOKEN_OWNER_MISMATCH":            http.StatusForbidden,
	"CREDENTIAL_RUN_UNPROTECTED":          http.StatusForbidden,
	"INSTALLATION_NOT_BOUND":              http.StatusConflict,
	"CREDENTIAL_ATTESTING_RUN_USED":       http.StatusConflict,
	"CREDENTIAL_ATTESTED_ELSEWHERE":       http.StatusConflict,
	"CREDENTIAL_NOT_ATTESTED":             http.StatusConflict,
	"CREDENTIAL_SPEND_HELD":               http.StatusConflict,
	"INSTALLATION_PROOF_KEYS_UNAVAILABLE": http.StatusServiceUnavailable,
	"RUN_TOKEN_MISSING":                   http.StatusAccepted,
	"ROW_IDENTITY_MISMATCH":               http.StatusAccepted,
	"ROW_ORIGIN_REFUSED":                  http.StatusAccepted,
	"UNPARSEABLE_FILE":                    http.StatusAccepted,
}

// contractRetryAfter is the Retry-After the contract gives a refusal with one.
var contractRetryAfter = map[string]string{"INSTALLATION_PROOF_KEYS_UNAVAILABLE": "60"}

// answered is an answer as the walk compares it: the status, the refusal's
// code and its Retry-After, and for a batch the rows the pull request its
// rows state reads after it.
type answered struct {
	status     int
	code       string
	retryAfter string
	filed      int
}

func (a answered) String() string {
	retry := ""
	if a.retryAfter != "" {
		retry = ", Retry-After " + a.retryAfter
	}
	return fmt.Sprintf("%d %s%s, %d row(s) filed", a.status, cmp.Or(a.code, "(no refusal)"), retry, a.filed)
}

// contractRefusal is the contract's answer of a refusal code.
func contractRefusal(code string) answered {
	return answered{status: contractStatus[code], code: code, retryAfter: contractRetryAfter[code]}
}

// raw is a value's JSON.
func raw(t *testing.T, value any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// heldAttestation and heldSpend are what a vector says the ledger holds.
type heldAttestation struct {
	KeyID      string `json:"key_id"`
	Repo       string `json:"repo"`
	RunID      string `json:"run_id"`
	RunAttempt string `json:"run_attempt"`
	HeadSHA    string `json:"head_sha"`
	AttestedBy struct {
		RunID      string `json:"run_id"`
		RunAttempt string `json:"run_attempt"`
		Ref        string `json:"ref"`
	} `json:"attested_by"`
}

type heldSpend struct {
	heldAttestation
	Spend string `json:"spend"`
}

type held struct {
	Attestations []heldAttestation `json:"attestations"`
	Spends       []heldSpend       `json:"spends"`
}

// credentialCase is a CredentialCase vector.
type credentialCase struct {
	At           time.Time `json:"at"`
	Installation struct {
		ID      string `json:"id"`
		OwnerID string `json:"owner_id"`
		Bound   bool   `json:"bound"`
	} `json:"installation"`
	KeysAvailable     bool                       `json:"keys_available"`
	SignatureVerifies bool                       `json:"signature_verifies"`
	Write             string                     `json:"write"`
	KeyID             string                     `json:"key_id"`
	Body              json.RawMessage            `json:"body"`
	Claims            map[string]json.RawMessage `json:"claims"`
	Held              held                       `json:"held"`
	Refusal           *string                    `json:"refusal"`
	Effect            *string                    `json:"effect"`
}

// ingestCase is a batch: the rows, each a whole row on the service's wire,
// under the run token's claims, or under the ingest key when there are none.
type ingestCase struct {
	at     time.Time
	claims map[string]json.RawMessage
	rows   [][]byte
	held   held
}

// walked is one case of the walk: what the contract answers it, whether it is
// a batch of rows or a credential write, and how it reaches the service.
type walked struct {
	name     string
	contract answered
	batch    bool
	send     func(t *testing.T) answered
}

// onTheService is what the service answers a case, and the rows of the
// page's table that say why it is not what the contract answers.
type onTheService struct {
	answered
	differs []string
}

func decodeExample(t *testing.T, name string, target any) {
	t.Helper()
	if err := json.Unmarshal(contracttest.Example(t, name), target); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

func credentialVector(t *testing.T, name string) credentialCase {
	t.Helper()
	var vector credentialCase
	decodeExample(t, name, &vector)
	return vector
}

// bindings are what the tenant binds for the vector's installation: its owner
// id, on the host of the installation's kind, when the installation is bound.
func (c credentialCase) bindings() []store.Binding {
	if !c.Installation.Bound {
		return nil
	}
	kind, _, _ := strings.Cut(c.Installation.ID, ":")
	host := "github.com"
	if kind == "gitlab-namespace" {
		host = "gitlab.com"
	}
	return []store.Binding{{Host: host, ID: c.Installation.OwnerID}}
}

// contractAnswer is what the contract answers a vector.
func (c credentialCase) contractAnswer() answered {
	if c.Refusal != nil {
		return contractRefusal(*c.Refusal)
	}
	if c.Effect != nil && *c.Effect == "unchanged" {
		return answered{status: http.StatusOK}
	}
	return answered{status: http.StatusCreated}
}

// refusedBy is the contract's answer to an example under rejected/, whose
// name is <schema>.<code>.<case>.json.
func refusedBy(name string) answered {
	return contractRefusal(strings.Split(strings.TrimPrefix(name, "rejected/"), ".")[1])
}

// contractWorld is costroid serve on Postgres for one case: a GitHub issuer
// whose key set answers or not, the gitlab.com issuer, and the examples'
// tenant, which holds the bindings given.
type contractWorld struct {
	*world
	gitlab *oidctest.Issuer
	ledger *store.Store
	tenant store.TenantID
}

func newContractWorld(t *testing.T, at time.Time, bindings []store.Binding, keysAvailable bool) *contractWorld {
	t.Helper()
	db := storetest.New(t)
	tenant := db.Tenant(t, "example", bindings, store.KeyDigest(exampleIngestKey))
	ledger, err := store.Open(context.Background(), db.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ledger.Close)
	pinned, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	github, gitlab := oidctest.New(t), oidctest.New(t)
	keys := github.URL() + "/keys"
	if !keysAvailable {
		down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
		t.Cleanup(down.Close)
		keys = down.URL
	}
	clock := func() time.Time { return at }
	verifier := oidc.NewVerifier(audience, github.Server.Client(), clock,
		oidc.Issuer{Kind: oidc.GitHubActions, URL: github.URL(), JWKSURL: keys, Host: "github.com"},
		oidc.Issuer{Kind: oidc.GitLabCI, URL: gitlab.URL(), JWKSURL: gitlab.URL() + "/keys", Host: "gitlab.com"})
	service := New(Config{
		Ledger: ledger, Spend: ledger, Verifier: verifier, Catalog: pinned, PseudonymKey: []byte(testMaster),
		GatewayEnvironment: gatewayEnvironment, Now: clock, Logger: slog.New(slog.DiscardHandler),
	})
	server := httptest.NewServer(service.Handler())
	t.Cleanup(server.Close)
	return &contractWorld{world: &world{t: t, issuer: github, server: service, http: server}, gitlab: gitlab, ledger: ledger, tenant: tenant}
}

func exampleOwnerID(t *testing.T) string {
	t.Helper()
	var claims struct {
		OwnerID string `json:"repository_owner_id"`
	}
	decodeExample(t, "CredentialRunTokenClaims.json", &claims)
	return claims.OwnerID
}

// hold writes what a vector says the ledger holds, as the store keeps it.
func (w *contractWorld) hold(t *testing.T, state held) {
	t.Helper()
	for _, a := range state.Attestations {
		if err := w.ledger.Attest(context.Background(), w.tenant, a.minted()); err != nil {
			t.Fatalf("hold the attestation of %s: %v", a.KeyID, err)
		}
	}
	for _, s := range state.Spends {
		spend := store.AttestedSpend{Key: s.minted(), Spend: s.Spend, AttestingRunID: s.AttestedBy.RunID, AttestingRunAttempt: s.AttestedBy.RunAttempt}
		if err := w.ledger.AttestSpend(context.Background(), w.tenant, spend); err != nil {
			t.Fatalf("hold the spend of %s: %v", s.KeyID, err)
		}
	}
}

func (a heldAttestation) minted() store.MintedCredential {
	return store.MintedCredential{
		KeySHA256: a.KeyID, Repository: a.Repo, RunID: a.RunID, RunAttempt: a.RunAttempt, HeadSHA: a.HeadSHA,
		AttestingRunID: a.AttestedBy.RunID, AttestingRunAttempt: a.AttestedBy.RunAttempt, AttestingRef: a.AttestedBy.Ref,
	}
}

// token signs the claims as the service's issuers would, with each issuer and
// audience the contract names carried onto the service's, and with a key no
// issuer holds when the signature is not to verify.
func (w *contractWorld) token(t *testing.T, claims map[string]json.RawMessage, verifies bool, extra map[string]any) string {
	t.Helper()
	signed := map[string]any{}
	for name, value := range claims {
		signed[name] = value
	}
	maps.Copy(signed, extra)
	var issuer string
	if json.Unmarshal(claims["iss"], &issuer) == nil {
		switch issuer {
		case contractGitHubIssuer:
			signed["iss"] = w.issuer.URL()
		case contractGitLabIssuer:
			signed["iss"] = w.gitlab.URL()
		}
	}
	signed["aud"] = serviceAudience(claims["aud"])
	key := w.issuer.Key
	if issuer == contractGitLabIssuer {
		key = w.gitlab.Key
	}
	if !verifies {
		key = oidctest.NewKey(t)
	}
	return oidctest.Sign(t, key, map[string]any{"alg": "RS256", "kid": oidctest.KeyID}, signed)
}

// serviceAudience carries an audience onto the service: an audience the
// contract builds for the examples' tenant becomes the service's own, in a
// string or a list, and any other stays as it is.
func serviceAudience(raw json.RawMessage) any {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		if contractAudience.MatchString(one) {
			return audience
		}
		return one
	}
	var many []string
	if json.Unmarshal(raw, &many) == nil {
		for i, value := range many {
			if contractAudience.MatchString(value) {
				many[i] = audience
			}
		}
		return many
	}
	return raw
}

// sendCredential sends a vector to the service's path for its write, on a
// world whose tenant and issuers are as the vector says. extra are the claims
// the token carries beyond the vector's: the gateway's environment when nil.
func sendCredential(t *testing.T, vector credentialCase, extra map[string]any) answered {
	t.Helper()
	w := newContractWorld(t, vector.At, vector.bindings(), vector.KeysAvailable)
	w.hold(t, vector.Held)
	if extra == nil {
		extra = map[string]any{"environment": gatewayEnvironment}
	}
	bearer := w.token(t, vector.Claims, vector.SignatureVerifies, extra)
	var repository string
	if err := json.Unmarshal(vector.Claims["repository"], &repository); err != nil {
		t.Fatalf("the token names no repository: %v", err)
	}
	stated := map[string]string{"repository": "github.com/" + repository}
	path := "/v1/credentials"
	if vector.Write == "spend" {
		path += "/" + vector.KeyID + "/spend"
	} else {
		stated["key_id"] = vector.KeyID
	}
	got := w.send(http.MethodPost, path, bearer, jsonType, onTheWire(t, vector.Body, stated))
	return w.reduce(t, got, false)
}

// onTheWire adds the fields the service's body carries to an object, and
// leaves any other body as it is.
func onTheWire(t *testing.T, body json.RawMessage, fields map[string]string) []byte {
	t.Helper()
	var object map[string]json.RawMessage
	if json.Unmarshal(body, &object) != nil || object == nil {
		return body
	}
	for name, value := range fields {
		if _, stated := object[name]; !stated {
			object[name] = raw(t, value)
		}
	}
	return raw(t, object)
}

// reduce reads an answer as the walk compares it. For a batch it reads the
// rows the examples' pull request holds, under the tenant's ingest key.
func (w *contractWorld) reduce(t *testing.T, got answer, batch bool) answered {
	t.Helper()
	reduced := answered{status: got.status, retryAfter: got.header.Get("Retry-After")}
	if got.status/100 != 2 {
		reduced.code = got.code(t)
	}
	if !batch {
		return reduced
	}
	read := w.send(http.MethodGet, "/v1/pulls/"+examplePull+"?repo="+exampleRepo, exampleIngestKey, "", nil).want(t, http.StatusOK)
	var view pullRequestView
	if err := json.Unmarshal(read.body, &view); err != nil {
		t.Fatal(err)
	}
	for _, line := range view.Lines {
		reduced.filed += int(line.Rows)
	}
	return reduced
}

// sendBatch sends a batch's rows to POST /v1/rows.
func sendBatch(t *testing.T, batch ingestCase) answered {
	t.Helper()
	w := newContractWorld(t, batch.at, []store.Binding{{Host: "github.com", ID: exampleOwnerID(t)}}, true)
	w.hold(t, batch.held)
	bearer := exampleIngestKey
	if batch.claims != nil {
		bearer = w.token(t, batch.claims, true, nil)
	}
	got := w.rows(bearer, bytes.Join(batch.rows, []byte("\n")))
	return w.reduce(t, got, true)
}

// exportRows are the rows of the contract's export body, each a JSON object
// on the service's wire.
func exportRows(t *testing.T) [][]byte {
	t.Helper()
	records, err := csv.NewReader(bytes.NewReader(contracttest.Example(t, "FocusRow.export-body.csv"))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	rows := make([][]byte, 0, len(records)-1)
	for _, record := range records[1:] {
		row := map[string]json.RawMessage{}
		for i, column := range records[0] {
			switch {
			case record[i] == "":
			case column == "Tags":
				row[column] = json.RawMessage(record[i])
			default:
				row[column] = raw(t, record[i])
			}
		}
		rows = append(rows, raw(t, row))
	}
	return rows
}

// priced moves a row of the examples' synthetic provider and model to one the
// pinned catalog prices, so the service, which prices every row it keeps,
// reaches the rule the example is about.
func priced(row []byte) []byte {
	return bytes.ReplaceAll(bytes.ReplaceAll(row, []byte("example-ai/"), []byte("anthropic/")), []byte("example-large-1"), []byte("claude-opus-5-5"))
}

func asPublished(row []byte) []byte {
	return row
}

// ingestVector reads an IngestCase vector: each of its rows' tags on the
// usage of the export body's row in its place, carried by at.
func ingestVector(t *testing.T, name string, at func([]byte) []byte) (ingestCase, answered) {
	t.Helper()
	var vector struct {
		Run     map[string]json.RawMessage `json:"run"`
		Rows    []json.RawMessage          `json:"rows"`
		Refusal *string                    `json:"refusal"`
	}
	decodeExample(t, name, &vector)
	usage := exportRows(t)
	batch := ingestCase{at: issuedAt(t, vector.Run, usage), claims: vector.Run}
	for i, tags := range vector.Rows {
		var cell string
		if json.Unmarshal(tags, &cell) == nil {
			tags = json.RawMessage(cell)
		}
		var row map[string]json.RawMessage
		if err := json.Unmarshal(usage[i], &row); err != nil {
			t.Fatal(err)
		}
		row["Tags"] = tags
		batch.rows = append(batch.rows, at(raw(t, row)))
	}
	contract := answered{status: http.StatusAccepted, filed: len(vector.Rows)}
	if vector.Refusal != nil {
		contract = contractRefusal(*vector.Refusal)
	}
	return batch, contract
}

// issuedAt is when a batch is sent: 20 seconds after its run token was
// issued, or a minute after its first row ends, without one.
func issuedAt(t *testing.T, claims map[string]json.RawMessage, rows [][]byte) time.Time {
	t.Helper()
	if claims != nil {
		var issued int64
		if err := json.Unmarshal(claims["iat"], &issued); err != nil {
			t.Fatal(err)
		}
		return time.Unix(issued, 0).UTC().Add(20 * time.Second)
	}
	var row struct {
		End time.Time `json:"ChargePeriodEnd"`
	}
	if err := json.Unmarshal(rows[0], &row); err != nil {
		t.Fatal(err)
	}
	return row.End.Add(time.Minute)
}

func claimsOf(t *testing.T, name string) map[string]json.RawMessage {
	t.Helper()
	var claims map[string]json.RawMessage
	decodeExample(t, name, &claims)
	return claims
}

func credentialWalk(name string, contract answered, vector credentialCase, extra map[string]any) walked {
	return walked{name: name, contract: contract, send: func(t *testing.T) answered { return sendCredential(t, vector, extra) }}
}

func batchWalk(name string, contract answered, batch ingestCase) walked {
	return walked{name: name, contract: contract, batch: true, send: func(t *testing.T) answered { return sendBatch(t, batch) }}
}

// credentialCases walks each CredentialCase vector, and each part of a
// credential write the contract publishes on its own, a body, a run token's
// claims and a key id, in the request of a vector the contract accepts.
func credentialCases(t *testing.T) []walked {
	t.Helper()
	var cases []walked
	for _, name := range exampleNames("CredentialCase.", "rejected/CredentialCase.") {
		vector := credentialVector(t, name)
		cases = append(cases, credentialWalk(name, vector.contractAnswer(), vector, nil))
	}
	attestation, spend := "CredentialCase.first-attestation.json", "CredentialCase.first-spend-from-the-closing-run.json"
	part := func(name, base string, change func(*credentialCase)) walked {
		vector := credentialVector(t, base)
		change(&vector)
		contract := vector.contractAnswer()
		if strings.HasPrefix(name, "rejected/") {
			contract = refusedBy(name)
		}
		return credentialWalk(name, contract, vector, nil)
	}
	for _, name := range exampleNames("CredentialAttestationBody.", "rejected/CredentialAttestationBody.") {
		cases = append(cases, part(name, attestation, func(c *credentialCase) { c.Body = contracttest.Example(t, name) }))
	}
	for _, name := range exampleNames("CredentialSpendBody.", "rejected/CredentialSpendBody.") {
		cases = append(cases, part(name, spend, func(c *credentialCase) { c.Body = contracttest.Example(t, name) }))
	}
	for _, name := range exampleNames("CredentialRunTokenClaims.", "rejected/CredentialRunTokenClaims.") {
		base := attestation
		if strings.HasSuffix(name, ".spend.json") {
			base = spend
		}
		cases = append(cases, part(name, base, func(c *credentialCase) { c.Claims = claimsOf(t, name) }))
	}
	for _, name := range exampleNames("KeyId.", "rejected/KeyId.") {
		var id string
		decodeExample(t, name, &id)
		cases = append(cases,
			part(name, attestation, func(c *credentialCase) { c.KeyID = id }),
			part(name+" on the spend path", spend, func(c *credentialCase) { c.KeyID = id }))
	}
	return append(cases, rulesOfTheService(t)...)
}

// rulesOfTheService builds, from the contract's own examples, a request for
// each rule of the service's that no example reaches.
func rulesOfTheService(t *testing.T) []walked {
	t.Helper()
	first := credentialVector(t, "CredentialCase.first-attestation.json")
	outside := credentialWalk("CredentialCase.first-attestation.json from a job in no environment", first.contractAnswer(), first, map[string]any{})

	// The closing run that wrote the figure of the first attempt's key sends
	// a first figure for the later attempt's key, which holds none.
	later := credentialVector(t, "CredentialCase.a-later-attempt-gets-a-key-of-its-own.json")
	second := credentialVector(t, "CredentialCase.first-spend-from-the-closing-run.json")
	var attested heldAttestation
	if err := json.Unmarshal(later.Body, &attested); err != nil {
		t.Fatal(err)
	}
	attested.KeyID, attested.Repo = later.KeyID, exampleRepo
	by := &attested.AttestedBy
	for claim, value := range map[string]*string{"run_id": &by.RunID, "run_attempt": &by.RunAttempt, "ref": &by.Ref} {
		if err := json.Unmarshal(later.Claims[claim], value); err != nil {
			t.Fatal(err)
		}
	}
	second.Held = later.Held
	second.Held.Attestations = append(second.Held.Attestations, attested)
	second.KeyID = later.KeyID
	var body map[string]string
	if err := json.Unmarshal(second.Body, &body); err != nil {
		t.Fatal(err)
	}
	body["run_attempt"] = attested.RunAttempt
	second.Body = raw(t, body)
	closing := credentialWalk("CredentialCase.first-spend-from-the-closing-run.json for a second key", second.contractAnswer(), second, nil)
	return append([]walked{outside, closing}, laterAttempts(t)...)
}

// laterAttempts sends two of the contract's attestations from the second
// attempt of the attesting run that sent the one the ledger holds, as a mint
// job run again sends them: the same attestation, which the contract refuses
// because another attesting run and attempt holds the key, and a second key,
// which it stores because this attempt holds none.
func laterAttempts(t *testing.T) []walked {
	t.Helper()
	later := func(name string) credentialCase {
		vector := credentialVector(t, name)
		vector.Claims["run_attempt"] = raw(t, "2")
		vector.Refusal, vector.Effect = nil, nil
		return vector
	}
	again := later("CredentialCase.retry-of-the-attestation.json")
	second := later("rejected/CredentialCase.CREDENTIAL_ATTESTING_RUN_USED.a-second-key.json")
	return []walked{
		credentialWalk("CredentialCase.retry-of-the-attestation.json from a later attempt of the attesting run", contractRefusal("CREDENTIAL_ATTESTED_ELSEWHERE"), again, nil),
		credentialWalk("rejected/CredentialCase.CREDENTIAL_ATTESTING_RUN_USED.a-second-key.json from a later attempt of the attesting run", second.contractAnswer(), second, nil),
	}
}

// batchCases walks each IngestCase vector, each run token's claims the export
// path reads under the rows of the vector sent with them, the export body,
// and the row from a developer's machine.
func batchCases(t *testing.T) []walked {
	t.Helper()
	var cases []walked
	for _, name := range exampleNames("IngestCase.", "rejected/IngestCase.") {
		batch, contract := ingestVector(t, name, priced)
		cases = append(cases, batchWalk(name, contract, batch))
	}
	published, contract := ingestVector(t, "IngestCase.rows-of-the-tokens-pull-request.json", asPublished)
	cases = append(cases, batchWalk("IngestCase.rows-of-the-tokens-pull-request.json at the examples' own provider", contract, published))
	for _, name := range exampleNames("RunTokenClaims.", "rejected/RunTokenClaims.", "ExportRunTokenClaims.", "rejected/ExportRunTokenClaims.") {
		rows := "IngestCase.rows-of-the-tokens-pull-request.json"
		if name == "ExportRunTokenClaims.pull-request-target.json" {
			rows = "IngestCase.a-stated-pull-request-under-pull-request-target.json"
		}
		batch, contract := ingestVector(t, rows, priced)
		batch.claims = claimsOf(t, name)
		if strings.HasPrefix(name, "rejected/") {
			contract = refusedBy(name)
		}
		cases = append(cases, batchWalk(name, contract, batch))
	}
	return append(cases, exportBody(t), developerMachine(t))
}

// exportBody sends the contract's export body under the run token's claims,
// issued as its last row ends, with the key its rows spend on attested.
func exportBody(t *testing.T) walked {
	t.Helper()
	body := exportRows(t)
	for i := range body {
		body[i] = priced(body[i])
	}
	var attested heldAttestation
	decodeExample(t, "CredentialAttestation.json", &attested)
	last := issuedAt(t, nil, body[len(body)-1:])
	claims := claimsOf(t, "RunTokenClaims.json")
	claims["iat"], claims["exp"] = raw(t, last.Add(-20*time.Second).Unix()), raw(t, last.Add(280*time.Second).Unix())
	batch := ingestCase{at: last, claims: claims, rows: body, held: held{Attestations: []heldAttestation{attested}}}
	return batchWalk("FocusRow.export-body.csv", answered{status: http.StatusAccepted, filed: len(body)}, batch)
}

// developerMachine sends the contract's row from a developer's machine, as
// published, under the run token's claims.
func developerMachine(t *testing.T) walked {
	t.Helper()
	name := "rejected/FocusRow.ROW_ORIGIN_REFUSED.developer-machine.json"
	var row bytes.Buffer
	if err := json.Compact(&row, contracttest.Example(t, name)); err != nil {
		t.Fatal(err)
	}
	batch := ingestCase{claims: claimsOf(t, "RunTokenClaims.json"), rows: [][]byte{row.Bytes()}}
	batch.at = issuedAt(t, batch.claims, nil)
	return batchWalk(name, contractRefusal("ROW_ORIGIN_REFUSED"), batch)
}

// exampleNames lists the held examples whose names begin with any prefix, in
// order.
func exampleNames(prefixes ...string) []string {
	var names []string
	for name := range contracttest.Examples {
		for _, prefix := range prefixes {
			if strings.HasPrefix(name, prefix) {
				names = append(names, name)
			}
		}
	}
	slices.Sort(names)
	return names
}

// The rows of docs/serve.md's table of the service's differences from the
// contract, by their first cell.
const (
	rowWrite        = "A write the ledger keeps"
	rowInput        = "Input"
	rowRunToken     = "A run token that fails"
	rowOwner        = "The owner"
	rowOrder        = "The order of checks"
	rowAudience     = "The audience"
	rowEnvironment  = "The gateway's environment"
	rowClosingRun   = "A closing run's second figure"
	rowRows         = "The rows"
	rowProvider     = "A row's provider"
	rowBasis        = "A row's cost basis"
	rowBatch        = "A batch"
	rowBatchFails   = "A batch the contract fails"
	rowNoRunToken   = "A row without a run token"
	rowStatedPull   = "A pull request the token does not name"
	rowEventAndRef  = "The run token's event and ref"
	rowKeySet       = "An issuer's key set that cannot be read"
	rowAttestingRun = "A spend from the attesting run"
	rowMintAgain    = "A mint job run again"
)

// carried is the contract's answer on the service's wire, where only the
// service's own form of it differs, and the rows that say so.
func carried(contract answered, batch bool) (answered, []string) {
	switch {
	case !batch && contract.code == "" && contract.status/100 == 2:
		return answered{status: http.StatusNoContent}, []string{rowWrite}
	case batch && contract.code == "" && contract.status == http.StatusAccepted:
		return answered{status: http.StatusOK, filed: contract.filed}, []string{rowBatch}
	}
	switch contract.code {
	case "TOOL_INPUT_INVALID":
		return answered{status: http.StatusBadRequest, code: codeMalformed}, []string{rowInput}
	case "RUN_TOKEN_INVALID":
		return answered{status: http.StatusUnauthorized, code: codeAuth}, []string{rowRunToken}
	case "INSTALLATION_NOT_BOUND", "RUN_TOKEN_OWNER_MISMATCH":
		return answered{status: http.StatusForbidden, code: codeNoTenant}, []string{rowOwner}
	case "ROW_IDENTITY_MISMATCH":
		return answered{status: http.StatusForbidden, code: codeJoinKey}, []string{rowBatchFails}
	case "ROW_ORIGIN_REFUSED", "UNPARSEABLE_FILE":
		return answered{status: http.StatusUnprocessableEntity, code: codeInvalidRow}, []string{rowBatchFails}
	case "INSTALLATION_PROOF_KEYS_UNAVAILABLE":
		return answered{status: http.StatusServiceUnavailable, code: codeKeysUnavailable, retryAfter: contract.retryAfter}, []string{rowKeySet}
	}
	return contract, nil
}

// answeredOtherwise are the cases the service answers otherwise than the
// contract's answer carried onto its wire, each with the rows that say why.
var answeredOtherwise = map[string]onTheService{
	"rejected/CredentialCase.INSTALLATION_NOT_BOUND.a-revoked-installation-and-an-expired-token.json": {
		answered{status: http.StatusUnauthorized, code: codeAuth}, []string{rowOrder, rowRunToken}},
	"rejected/CredentialCase.RUN_TOKEN_OWNER_MISMATCH.a-gitlab-installation-while-the-keys-are-down.json": {
		answered{status: http.StatusServiceUnavailable, code: codeKeysUnavailable, retryAfter: "60"}, []string{rowOrder, rowKeySet}},
	"rejected/CredentialCase.TOOL_INPUT_INVALID.a-pull-request-token-with-a-spend-as-a-number.json": {
		answered{status: http.StatusForbidden, code: codeRunUnprotected}, []string{rowOrder}},
	"rejected/CredentialCase.RUN_TOKEN_INVALID.another-audience-of-another-owner.json": {
		answered{status: http.StatusForbidden, code: codeNoTenant}, []string{rowAudience, rowOwner}},
	"rejected/CredentialCase.RUN_TOKEN_INVALID.attestation-audience-on-the-spend-path.json": {
		answered{status: http.StatusForbidden, code: codeSpendFromAttestingRun}, []string{rowAudience, rowAttestingRun}},
	"rejected/CredentialCase.RUN_TOKEN_INVALID.audience-of-another-attempt.json": {
		answered{status: http.StatusNoContent}, []string{rowAudience, rowWrite}},
	"rejected/CredentialCase.RUN_TOKEN_INVALID.audience-of-another-key.json": {
		answered{status: http.StatusNoContent}, []string{rowAudience, rowWrite}},
	"rejected/CredentialCase.RUN_TOKEN_INVALID.spend-audience-on-the-attestation-path.json": {
		answered{status: http.StatusNoContent}, []string{rowAudience, rowWrite}},
	"rejected/CredentialRunTokenClaims.RUN_TOKEN_INVALID.rows-audience.json": {
		answered{status: http.StatusNoContent}, []string{rowAudience, rowWrite}},
	"rejected/KeyId.TOOL_INPUT_INVALID.session-id.json on the spend path": {
		answered{status: http.StatusBadRequest, code: codeBadQuery}, []string{rowInput}},
	"rejected/KeyId.TOOL_INPUT_INVALID.upper-case.json on the spend path": {
		answered{status: http.StatusBadRequest, code: codeBadQuery}, []string{rowInput}},
	"CredentialCase.first-attestation.json from a job in no environment": {
		answered{status: http.StatusForbidden, code: codeAttestation}, []string{rowEnvironment}},
	"CredentialCase.first-spend-from-the-closing-run.json for a second key": {
		answered{status: http.StatusConflict, code: codeSpendHeld}, []string{rowClosingRun}},
	"CredentialCase.retry-of-the-attestation.json from a later attempt of the attesting run": {
		answered{status: http.StatusNoContent}, []string{rowMintAgain, rowWrite}},
	"rejected/CredentialCase.CREDENTIAL_ATTESTING_RUN_USED.a-second-key.json from a later attempt of the attesting run": {
		answered{status: http.StatusConflict, code: codeAttestingRunUsed}, []string{rowMintAgain}},
	"IngestCase.rows-of-the-tokens-pull-request.json at the examples' own provider": {
		answered{status: http.StatusUnprocessableEntity, code: codeUnknownPrice}, []string{rowProvider}},
	"IngestCase.a-stated-pull-request-under-pull-request-target.json": {
		answered{status: http.StatusOK}, []string{rowBatch, rowStatedPull}},
	"ExportRunTokenClaims.pull-request-target.json": {
		answered{status: http.StatusOK}, []string{rowBatch, rowStatedPull}},
	"rejected/IngestCase.RUN_TOKEN_MISSING.no-run-token.json": {
		answered{status: http.StatusOK, filed: 1}, []string{rowBatch, rowNoRunToken}},
	"rejected/ExportRunTokenClaims.RUN_TOKEN_INVALID.ref-as-null.json": {
		answered{status: http.StatusOK}, []string{rowEventAndRef, rowStatedPull}},
	"rejected/ExportRunTokenClaims.RUN_TOKEN_INVALID.without-event-name.json": {
		answered{status: http.StatusOK, filed: 2}, []string{rowEventAndRef}},
	"rejected/RunTokenClaims.RUN_TOKEN_INVALID.audience-list.json": {
		answered{status: http.StatusOK, filed: 2}, []string{rowAudience}},
	"FocusRow.export-body.csv": {
		answered{status: http.StatusUnprocessableEntity, code: codeInvalidRow}, []string{rowRows, rowBasis}},
}

// differenceRows reads the first cell of each row of docs/serve.md's table of
// the service's differences from the contract.
func differenceRows(t *testing.T) map[string]bool {
	t.Helper()
	text := docstest.Page(t, "../..", "docs/serve.md")
	_, section, found := strings.Cut(text, "\n## "+differencesHeading+"\n")
	if !found {
		t.Fatalf("docs/serve.md has no section %q", differencesHeading)
	}
	section, _, _ = strings.Cut(section, "\n## ")
	rows := map[string]bool{}
	for line := range strings.Lines(section) {
		cells := strings.Split(strings.TrimSpace(line), "|")
		if len(cells) < 3 || strings.Trim(cells[1], " -") == "" {
			continue
		}
		rows[strings.TrimSpace(cells[1])] = true
	}
	delete(rows, "Where")
	return rows
}

// TestTheServiceAnswersEachContractExampleAsTheContractOrItsPageSays sends
// each example of integration/v0.7 that costroid serve receives through its
// handler, on Postgres, and holds the answer to the contract's, carried onto
// the service's wire. Where the service answers otherwise, a row of the table
// "Where the service differs from the integration contract" on docs/serve.md
// says why, and each row of that table names a difference the walk meets.
func TestTheServiceAnswersEachContractExampleAsTheContractOrItsPageSays(t *testing.T) {
	stated := differenceRows(t)
	cases := append(credentialCases(t), batchCases(t)...)
	met, cited := map[string]bool{}, map[string]bool{}
	for _, c := range cases {
		want, differs := carried(c.contract, c.batch)
		if otherwise, listed := answeredOtherwise[c.name]; listed {
			if otherwise.answered == want {
				t.Errorf("%s: the service answers %v, as the contract's answer carried onto its wire, so no row is needed", c.name, want)
			}
			want, differs = otherwise.answered, otherwise.differs
		}
		met[c.name] = true
		for _, row := range differs {
			if !stated[row] {
				t.Errorf("%s: docs/serve.md states no row %q", c.name, row)
			}
			cited[row] = true
		}
		t.Run(c.name, func(t *testing.T) {
			if got := c.send(t); got != want {
				t.Errorf("the service answers %v; the contract answers %v, and the service is held to %v", got, c.contract, want)
			}
		})
	}
	for name := range answeredOtherwise {
		if !met[name] {
			t.Errorf("no case %s is walked", name)
		}
	}
	for row := range stated {
		if !cited[row] {
			t.Errorf("docs/serve.md states the row %q, and no case meets it", row)
		}
	}
}
