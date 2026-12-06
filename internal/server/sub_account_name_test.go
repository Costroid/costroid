package server

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/gateway"
)

// fixturesKeyName is the name of the fixtures' gateway key, as every release
// that names a credential writes it.
const fixturesKeyName = "gateway key 415ddf7c369d322367c34c448d98e06c342ca1760b4637626973127e30600eab"

// TestEveryRowThatNamesACredentialStatesItsName holds the ingest service's
// rows: a gateway key's id, a credential the sender names, the session id
// stated as the credential and an estimate's sub account each take a name
// beside the id, and a row with no credential states neither. The sender's own
// name is never read: the service names the credential, as costroid run does.
func TestEveryRowThatNamesACredentialStatesItsName(t *testing.T) {
	if gateway.KeyID(fixturesKey) != strings.TrimPrefix(fixturesKeyName, "gateway key ") {
		t.Fatalf("the fixtures' key id is %s", gateway.KeyID(fixturesKey))
	}
	named := func(id, sent any) map[string]any {
		r := row("req-"+strings.ReplaceAll(id.(string), " ", "-"), focus.Output, 10)
		r["SubAccountId"], r["SubAccountName"] = id, sent
		return r
	}
	none := row("req-none", focus.Output, 10)
	none["SubAccountId"], none["SubAccountName"] = nil, "a name with no credential"
	w, ledger := memoryWorld(t)
	body := lines(t,
		named(gateway.KeyID(fixturesKey), nil),
		named("apikey_01Example", "Another name"),
		named("session-1", nil),
		none,
	)
	w.rows(w.token(), append(body, estimateBody(t, "12")...)).want(t, http.StatusOK)
	want := map[string]string{
		focus.RowIdentity("req-"+gateway.KeyID(fixturesKey), focus.Output): fixturesKeyName,
		focus.RowIdentity("req-apikey_01Example", focus.Output):            "apikey_01Example",
		focus.RowIdentity("req-session-1", focus.Output):                   "session-1",
		focus.RowIdentity("req-none", focus.Output):                        "",
	}
	estimates := 0
	for _, record := range ledger.stored(t, tenantA) {
		id, name := deref(record.Row.SubAccountID), deref(record.Row.SubAccountName)
		if record.Row.Tags[focus.TagCostBasis] == focusfile.Basis {
			estimates++
			if id != "example-account-a" || name != "example-account-a" {
				t.Errorf("the estimate states SubAccountId %q and SubAccountName %q", id, name)
			}
			continue
		}
		expected, known := want[record.Row.RowID]
		if !known {
			t.Fatalf("an unexpected row %s", record.Row.RowID)
		}
		if name != expected || (id == "") != (expected == "") {
			t.Errorf("SubAccountId %q states SubAccountName %q, want %q", id, name, expected)
		}
		delete(want, record.Row.RowID)
	}
	if len(want) != 0 || estimates != 1 {
		t.Errorf("rows not stored: %v, and %d estimates", want, estimates)
	}
	if row := (focusfile.Estimate{SubAccountName: "a name with no sub account"}).Row(); row.SubAccountID != nil || row.SubAccountName != nil {
		t.Errorf("an estimate with no sub account states SubAccountId %q and SubAccountName %q", deref(row.SubAccountID), deref(row.SubAccountName))
	}
}

func deref(text *string) string {
	if text == nil {
		return ""
	}
	return *text
}

// unnameStored sets SubAccountName null in every stored row, as a ledger of
// a release before the name stored them.
func (w restateWorld) unnameStored(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, w.db.SuperURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, `UPDATE focus_rows SET document = (document::jsonb || '{"SubAccountName": null}')::json`); err != nil {
		t.Fatal(err)
	}
}

// storedNames counts the stored rows by the SubAccountName each states,
// "null" for none.
func (w restateWorld) storedNames(t *testing.T) map[string]int {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, w.db.SuperURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	rows, err := conn.Query(ctx, `SELECT coalesce(document->>'SubAccountName', 'null') FROM focus_rows`)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]int{}
	var name string
	if _, err := pgx.ForEachRow(rows, []any{&name}, func() error {
		names[name]++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return names
}

// withName is a run's row as a release that names its credential sends it.
func withName(r map[string]any) { r["SubAccountName"] = fixturesKeyName }

// withoutName is a run's row as a release before the name sends it.
func withoutName(r map[string]any) { r["SubAccountName"] = nil }

// TestALedgerReadsRowsWithAndWithoutANameAsOneCredential holds costroid serve
// on Postgres to one reading of a credential, whatever its rows state of its
// name. Every reader sees what a ledger that only ever held named rows sees:
// the view, the verdict, the month, the gateway's figure and the row count.
// A run an earlier release sent and this one restates; a run an earlier ledger
// stored and this one is sent again after the upgrade; and a pull request
// whose rows are of both kinds. Nothing counts twice, the gateway's figure
// counts the key once, and a restatement never renames a stored row: the
// first statement stands.
func TestALedgerReadsRowsWithAndWithoutANameAsOneCredential(t *testing.T) {
	reference := newRestateWorld(t)
	reference.sendRun(t, reference.token(), withName).want(t, http.StatusOK)
	want := reference.state(t)
	if !strings.Contains(want, "gateway 3 rows, USD 0.5\n") || !strings.Contains(want, "rows 3\n") {
		t.Fatalf("the reference reads:\n%s", want)
	}
	if names := reference.storedNames(t); names[fixturesKeyName] != 3 {
		t.Fatalf("the reference stores %v", names)
	}
	cases := map[string]struct {
		build func(t *testing.T, w restateWorld)
		names map[string]int
	}{
		"a run an earlier release sent, restated by this one": {func(t *testing.T, w restateWorld) {
			w.sendRun(t, w.token(), withoutName).want(t, http.StatusOK)
			w.sendRun(t, w.token(), withName).want(t, http.StatusOK)
		}, map[string]int{fixturesKeyName: 3}},
		"a run an earlier ledger stored, sent again after the upgrade": {func(t *testing.T, w restateWorld) {
			w.sendRun(t, w.token(), withoutName).want(t, http.StatusOK)
			w.unnameStored(t)
			w.sendRun(t, w.token(), withName).want(t, http.StatusOK)
		}, map[string]int{"null": 3}},
		"a pull request whose rows are of both kinds": {func(t *testing.T, w restateWorld) {
			rows := runRows()
			for _, r := range rows {
				withoutName(r)
			}
			w.rows(w.token(), lines(t, rows[:2]...)).want(t, http.StatusOK)
			w.unnameStored(t)
			withName(rows[2])
			w.rows(w.token(), lines(t, rows[2])).want(t, http.StatusOK)
		}, map[string]int{"null": 2, fixturesKeyName: 1}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w := newRestateWorld(t)
			tc.build(t, w)
			if got := w.state(t); got != want {
				t.Errorf("readers see:\n%s\na ledger of named rows shows:\n%s", got, want)
			}
			names := w.storedNames(t)
			if len(names) != len(tc.names) {
				t.Errorf("the ledger stores %v, want %v", names, tc.names)
			}
			for stated, count := range tc.names {
				if names[stated] != count {
					t.Errorf("the ledger stores %v, want %v", names, tc.names)
				}
			}
		})
	}
}
