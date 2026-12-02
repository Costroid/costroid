package server

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/oidc"
	"github.com/Costroid/costroid/internal/oidc/oidctest"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/store"
	"github.com/Costroid/costroid/internal/store/storetest"
)

// renamedRepo is acmeRepo after its owner renamed itself from acme to
// acme-corp. The owner and the repository keep their ids.
const renamedRepo = "github.com/acme-corp/widgets"

// renamedToken is a token of the fixtures' run after the owner's rename: the
// new names, and the ids the tokens before it stated.
func (w *world) renamedToken() string {
	claims := w.claims()
	claims["repository"], claims["repository_owner"] = "acme-corp/widgets", "acme-corp"
	claims["repository_owner_id"], claims["repository_id"] = oidctest.ID("acme"), oidctest.ID("acme/widgets")
	return w.issuer.Token(claims)
}

// budgetList is the list cost of a pull request's budget, in USD.
func budgetList(t *testing.T, budget budgetView) decimal.Decimal {
	t.Helper()
	if len(budget.Spend) != 1 || budget.Spend[0].Currency != "USD" {
		t.Fatalf("budget %+v", budget)
	}
	return decimal.MustParse(budget.Spend[0].ListCost)
}

// TestAPullRequestReadsItsRowsAcrossARepositoryRename sends a pull request's
// rows under acme/widgets, renames its owner to acme-corp, and sends more
// under acme-corp/widgets. A token of the repository reads both, in the view
// and in the verdict, under the owner's old login and its new one. An ingest
// key reads each name alone.
func TestAPullRequestReadsItsRowsAcrossARepositoryRename(t *testing.T) {
	w := postgresWorld(t)
	w.rows(w.token(), lines(t, row("req-before", focus.Output, 1000))).want(t, http.StatusOK)
	w.rows(w.renamedToken(), lines(t, row("req-after", focus.Output, 3000))).want(t, http.StatusOK)

	before := budgetList(t, w.view(t, acmeKey, acmeRepo, acmePull).Budget)
	after := budgetList(t, w.view(t, acmeKey, renamedRepo, acmePull).Budget)
	both := before.Add(after)
	for name, read := range map[string]struct{ token, repo string }{
		"the new login": {w.renamedToken(), renamedRepo},
		"the old login": {w.token(), acmeRepo},
	} {
		t.Run(name, func(t *testing.T) {
			view := w.view(t, read.token, read.repo, acmePull)
			if got := budgetList(t, view.Budget); got.Cmp(both) != 0 {
				t.Fatalf("the view reads USD %s, want USD %s of the rows under both names", got, both)
			}
			var rows int64
			for _, line := range view.Lines {
				rows += line.Rows
			}
			if rows != 2 {
				t.Fatalf("the view reads %d rows, want 2", rows)
			}
			answered := w.send(http.MethodPost, "/v1/pulls/"+acmePull+"/verdict?repo="+read.repo, read.token, jsonType,
				verdictBody(t, "", nil)).want(t, http.StatusOK)
			var verdict verdictAnswer
			if err := json.Unmarshal(answered.body, &verdict); err != nil {
				t.Fatal(err)
			}
			if got := budgetList(t, verdict.Budget); got.Cmp(both) != 0 {
				t.Fatalf("the verdict reads USD %s, want USD %s", got, both)
			}
		})
	}
}

// TestOnlyAVerifiedTokenOfABoundOwnerNamesARepository has an ingest key send
// rows that state a repository, a token of an owner no binding holds send
// rows, and the App's webhook keep an approval. None of them maps a name to a
// repository's id. A token of the bound owner maps its own repository's.
func TestOnlyAVerifiedTokenOfABoundOwnerNamesARepository(t *testing.T) {
	db := storetest.New(t)
	tenant := db.Tenant(t, "example", []store.Binding{{Host: "github.com", ID: oidctest.ID("example")}}, store.KeyDigest(acmeKey))
	ledger, err := store.Open(context.Background(), db.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ledger.Close)
	w := newDemotionWorld(t, ledger, storeOverrides{OverrideRecord: ledger.OverrideRecord(), demotions: ledger.DemotionRecord()}, tenant)
	names := func() int {
		return superCount(t, db, `SELECT count(*) FROM repository_names`)
	}

	stated := row("req-key", focus.Output, 100)
	tags(stated)[store.TagRepo], tags(stated)[store.TagPR] = widgetsRepo, "7"
	w.rows(acmeKey, lines(t, stated)).want(t, http.StatusOK)
	w.rows(w.token(), lines(t, row("req-unbound", focus.Output, 100))).want(t, http.StatusForbidden)
	w.press(t, "press-as-the-owner", approverLogin, acmeSHA)
	if got := superCount(t, db, `SELECT count(*) FROM pull_request_approvals WHERE repo = $1`, widgetsRepo); got != 1 {
		t.Fatalf("%d approvals kept, want the press's", got)
	}
	if got := names(); got != 0 {
		t.Fatalf("a key's rows, a refused token and a webhook delivery named %d repositories", got)
	}

	claims := w.claims()
	claims["repository"], claims["repository_owner"] = "example/widgets", "example"
	w.rows(w.issuer.Token(claims), lines(t, row("req-bound", focus.Output, 100))).want(t, http.StatusOK)
	if got := superCount(t, db, `SELECT count(*) FROM repository_names WHERE host = 'github.com' AND repo_id = $1 AND repo = $2`,
		oidctest.ID("example/widgets"), widgetsRepo); got != 1 || names() != 1 {
		t.Fatalf("the bound owner's token named %d repositories, want its own", names())
	}
}

// TestAVerdictUnderACITokenKeepsItsRepositoryIDInTheRecord has a verdict that
// reached the override record keep a failure and a demotion, once under a CI
// token and once under an ingest key. Under the token both keep the id the
// token states for the repository, so a repository that takes the name later
// reads neither. Under the key, which names a repository by name alone, they
// keep none.
func TestAVerdictUnderACITokenKeepsItsRepositoryIDInTheRecord(t *testing.T) {
	ctx := context.Background()
	repositoryID := oidctest.ID("acme/widgets")
	for name, bearer := range map[string]struct {
		identity *oidc.Identity
		want     string
	}{
		"a CI token":    {&oidc.Identity{Repository: acmeRepo, RepositoryID: repositoryID}, repositoryID},
		"an ingest key": {nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			keeper := newMemoryOverrides()
			service := New(Config{Ledger: demotionLedger{Ledger: newMemoryLedger(), overrideStore: keeper}})
			tenant := tenantID(t, tenantA)
			who := caller{tenant: tenant, identity: bearer.identity}
			base := baseRead{pull: scm.PullRequest{HeadSHA: acmeHead, BaseBranch: "main"}}
			record, reach := service.verdictRecord(tenant, readOf(who, acmeRepo), acmePull, base)
			if reach != reachRecorded {
				t.Fatalf("the verdict reached %s", reach)
			}
			if err := record.AddFailure(ctx, policy.RulePullRequestBudget, decimal.MustParse("5"), testNow); err != nil {
				t.Fatal(err)
			}
			if _, err := record.KeepDemotion(ctx, policy.RulePullRequestBudget, policy.Demotion{Limit: decimal.MustParse("5"), Rearmed: testNow}); err != nil {
				t.Fatal(err)
			}
			failures, demotions := keeper.failures[tenant], keeper.demotions[tenant]
			if len(failures) != 1 || failures[0].RepositoryID != bearer.want {
				t.Fatalf("the failure kept %+v, want repository id %q", failures, bearer.want)
			}
			if len(demotions) != 1 || demotions[0].RepositoryID != bearer.want {
				t.Fatalf("the demotion kept %+v, want repository id %q", demotions, bearer.want)
			}
		})
	}
}
