package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/store"
	"github.com/Costroid/costroid/internal/store/storetest"
)

// TestTheRowsOfEveryPullRequestInASpan reads two pull requests' rows on two
// keys, and a third key attested for a pull request with no row. It leaves out
// a row at the span's end, one just before its start, one on no pull request,
// one of another repository and every row of another tenant. While the third
// key holds no count, the figure stands behind no row. A key with no row is in
// the span by when it was attested, so a span before today does not hold it.
func TestTheRowsOfEveryPullRequestInASpan(t *testing.T) {
	db := storetest.New(t)
	s := open(t, db)
	ctx := context.Background()
	a, b := tenants(t, db)
	from := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -1)
	until := from.AddDate(0, 0, 3)
	first, second, rowless := minted(rowID(71), "1"), minted(rowID(72), "2"), naming(rowID(73), "3", "13")
	for _, m := range []store.MintedCredential{first, second, rowless} {
		if err := s.Attest(ctx, a, m); err != nil {
			t.Fatal(err)
		}
	}
	at := func(id int, list string, key store.MintedCredential, began time.Time, repo, pr string) store.Record {
		r := runRow(rowID(id), list, key.KeySHA256, key.RunID, "1")
		r.Row.ChargePeriodStart, r.Row.ChargePeriodEnd = began.Format(time.RFC3339), began.Add(time.Second).Format(time.RFC3339)
		r.Row.Tags[store.TagRepo], r.Row.Tags[store.TagPR] = repo, pr
		if pr == "" {
			delete(r.Row.Tags, store.TagPR)
		}
		return r
	}
	rows := []store.Record{
		at(1, "1.25", first, from, repoA, prA),
		at(2, "2.5", second, until.Add(-time.Second), repoA, "13"),
		at(3, "100", second, until, repoA, "13"),
		at(4, "100", second, from.Add(-time.Second), repoA, "13"),
		at(5, "100", second, from, repoA, ""),
		at(6, "100", second, from, "github.com/acme/gadgets", "13"),
	}
	if _, err := s.Ingest(ctx, a, batch(rows...)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Ingest(ctx, b, batch(at(1, "100", first, from, repoA, prA))); err != nil {
		t.Fatal(err)
	}
	read := func(from, until time.Time) (list string, counted int64, gateway string) {
		t.Helper()
		spend, err := s.PullRequestsSpend(ctx, a, store.Repo{Name: repoA}, from, until)
		if err != nil {
			t.Fatal(err)
		}
		if len(spend.Lines) != 1 || !spend.Lines[0].BudgetEligible || spend.Lines[0].Rows != 2 {
			t.Fatalf("read %+v, want one line of two eligible rows", spend.Lines)
		}
		return spend.Lines[0].ListCost.String(), spend.GatewayRows, spend.GatewayUSD.String()
	}
	for _, m := range []struct {
		key   store.MintedCredential
		usd   string
		rows  int64
		total string
	}{{first, "3", 0, "3"}, {second, "4", 0, "7"}, {rowless, "5", 2, "12"}} {
		if err := s.AttestSpend(ctx, a, spent(m.key, m.usd)); err != nil {
			t.Fatal(err)
		}
		if list, counted, gateway := read(from, until); list != "3.75" || counted != m.rows || gateway != m.total {
			t.Errorf("with run %s counted: USD %s in rows, %d of them behind USD %s, want USD 3.75, %d and USD %s", m.key.RunID, list, counted, gateway, m.rows, m.total)
		}
	}
	earlier, err := s.PullRequestsSpend(ctx, a, store.Repo{Name: repoA}, from.AddDate(0, -1, 0), from)
	if err != nil {
		t.Fatal(err)
	}
	if len(earlier.Lines) != 1 || earlier.Lines[0].Rows != 1 || earlier.GatewayRows != 1 || earlier.GatewayUSD.String() != "4" {
		t.Errorf("the span before: %+v", earlier)
	}
}
