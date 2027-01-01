package server

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/store"
)

const monthlyBudget = "policy:\n  monthly_budget_usd: \"7\"\n"

// otherToken is the token of otherPull's own run.
func (w *world) otherToken() string {
	claims := w.claims()
	claims["run_id"], claims["ref"] = otherRun, "refs/pull/"+otherPull+"/merge"
	return w.issuer.Token(claims)
}

// otherPullCounted sends one row of otherPull, whose charge began at began, on
// a key the gateway counted at usd. An empty usd leaves the key uncounted.
func otherPullCounted(t *testing.T, w *world, usd string, began time.Time) {
	t.Helper()
	key := w.mintFor(t, otherRun, "1")
	r := statingOf(key, "req-3")
	r["ChargePeriodStart"], r["ChargePeriodEnd"] = began.Format(time.RFC3339), began.Add(time.Second).Format(time.RFC3339)
	w.rows(w.otherToken(), lines(t, r)).want(t, http.StatusOK)
	if usd != "" {
		w.attestSpend(w.protectedToken(otherClose, nil), key, runSpend(otherRun, usd)).want(t, http.StatusNoContent)
	}
}

// TestTheMonthToDateHoldsEveryPullRequest asks for the verdict on the
// fixtures' pull request, whose one run the gateway counted at USD 0.5, under
// a budget of USD 7 for the month. Another pull request of the repository
// spent the rest, and decides it.
func TestTheMonthToDateHoldsEveryPullRequest(t *testing.T) {
	// The service's clock reads 2 November 2026, 09:00 UTC.
	november := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	onBothSpendWorlds(t, func(t *testing.T, open func(*testing.T) *world) {
		for name, c := range map[string]struct {
			send                              func(*testing.T, *world)
			outcome, reason, cost, conclusion string
		}{
			"within": {func(t *testing.T, w *world) { otherPullCounted(t, w, "6.5", november) },
				policy.Pass, policy.ReasonWithinLimit, "7", policy.Success},
			"over": {func(t *testing.T, w *world) { otherPullCounted(t, w, "6.51", november) },
				policy.Fail, policy.ReasonOverLimit, "7.01", policy.Failure},
			"over in the month before": {func(t *testing.T, w *world) { otherPullCounted(t, w, "100", november.Add(-time.Second)) },
				policy.Pass, policy.ReasonWithinLimit, "0.5", policy.Success},
			"a run the gateway has not counted": {func(t *testing.T, w *world) { otherPullCounted(t, w, "", november) },
				policy.Unproven, policy.ReasonUnmeasuredSpend, "", policy.Neutral},
			"a row nothing verified": {func(t *testing.T, w *world) {
				r := row("req-4", focus.Output, 1000)
				r["Tags"].(map[string]any)[store.TagRepo], r["Tags"].(map[string]any)[store.TagPR] = acmeRepo, otherPull
				w.rows(acmeKey, lines(t, r)).want(t, http.StatusOK)
			}, policy.Unproven, policy.ReasonUnverifiedRows, "", policy.Neutral},
		} {
			t.Run(name, func(t *testing.T) {
				w := open(t)
				readsTheBase(t, w, monthlyBudget)
				firstRunCounted(t, w)
				c.send(t, w)
				answer := w.verdict(t, w.token(), verdictBody(t, monthlyBudget, map[string]any{"installation": installationID}))
				got := ruleOf(t, answer.Policy, policy.RuleMonthlyBudget)
				if got.Outcome != c.outcome || got.Reason != c.reason || c.cost != "" && got.CostUSD != c.cost || got.LimitUSD != "7" || answer.Policy.Conclusion != c.conclusion {
					t.Errorf("%s: %+v, want %s, %s at USD %s and %s", answer.Policy.Conclusion, got, c.outcome, c.reason, c.cost, c.conclusion)
				}
			})
		}
	})
}

// TestAMonthWithNoRowYetSaysSo asks on 2 November for the verdict on a pull
// request whose one row is of October, before any row of November arrived.
// Nothing of the month is unverified, so the reason says that it holds no row.
func TestAMonthWithNoRowYetSaysSo(t *testing.T) {
	onBothSpendWorlds(t, func(t *testing.T, open func(*testing.T) *world) {
		w := open(t)
		readsTheBase(t, w, monthlyBudget)
		otherPullCounted(t, w, "6.5", time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC))
		answer := w.verdictOf(t, otherPull, w.otherToken(), monthlyBudget)
		if got := ruleOf(t, answer.Policy, policy.RuleMonthlyBudget); got.Outcome != policy.Unproven || got.Reason != policy.ReasonNoRows || got.CostUSD != "0" || answer.Policy.Conclusion != policy.Neutral {
			t.Errorf("%s: %+v, want unproven for no_rows at USD 0", answer.Policy.Conclusion, got)
		}
	})
}

// refusesTheMonth is a ledger that cannot read the month to date.
type refusesTheMonth struct {
	Ledger
}

func (refusesTheMonth) PullRequestsSpend(context.Context, store.TenantID, store.Repo, time.Time, time.Time) (store.PullRequestsSpend, error) {
	return store.PullRequestsSpend{}, context.DeadlineExceeded
}

// TestOnlyAMonthlyBudgetReadsTheMonth asks a ledger that cannot read the month
// for two verdicts. One with no monthly budget is answered. One with a budget
// is not, so it never reads as within it.
func TestOnlyAMonthlyBudgetReadsTheMonth(t *testing.T) {
	w := spendWorld(t, true)
	firstRunCounted(t, w)
	w.server.Ledger = refusesTheMonth{w.server.Ledger}
	w.verdict(t, w.token(), verdictBody(t, prBudget, nil))
	got := w.send(http.MethodPost, "/v1/pulls/"+acmePull+"/verdict?repo="+acmeRepo, w.token(), jsonType, verdictBody(t, monthlyBudget, nil))
	if got.status < http.StatusInternalServerError || strings.Contains(string(got.body), policy.RuleMonthlyBudget) {
		t.Errorf("a month that could not be read: %d %s", got.status, got.body)
	}
}
