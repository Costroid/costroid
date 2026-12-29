package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Costroid/costroid/internal/decimal"
)

// PullRequestsSpend is what the rows of a repository's pull requests cost over
// a span of time.
type PullRequestsSpend struct {
	// Lines state Currency, CostBasis, CostSource, AttributionGrade,
	// RunIdentity, BudgetEligible, Rows and ListCost, and nothing else.
	Lines []Line
	// GatewayUSD adds up, each key once, the spend a protected run attested
	// for every key a budget-eligible row of the span names, and for every key
	// attested in the span for a pull request, whether a row of it arrived or
	// not. GatewayRows counts the rows on the first kind of key, and is 0 while
	// a key of the second kind holds no spend.
	GatewayUSD  decimal.Decimal
	GatewayRows int64
}

const (
	pullRequestsLines = `
SELECT billing_currency, cost_basis, cost_source, attribution_grade, run_identity, budget_eligible, count(*), sum(list_cost)::text
FROM ledger_rows
WHERE repo = ANY($1::text[]) AND pr IS NOT NULL AND ($2::text IS NULL OR repo_id IS NULL OR repo_id = $2)
	AND charge_period_start >= $3 AND charge_period_start < $4
GROUP BY 1, 2, 3, 4, 5, 6
ORDER BY 1, 2, 3, 4, 5, 6`

	// pullRequestsGatewaySpend is pullRequestSpend over every pull request, in
	// a span: a row is in it by when its charge began, and a key whose row
	// never arrived by when it was attested.
	pullRequestsGatewaySpend = `
WITH counted AS (
	SELECT m.key_sha256
	FROM ledger_rows f
	JOIN credential_attestations m ON m.key_sha256 = f.document->>'SubAccountId'
		AND coalesce(m.repo_id = f.repo_id, m.repo = f.repo)
		AND m.workflow_run_id = f.workflow_run_id AND m.run_attempt = f.run_attempt
	JOIN credential_spend g ON g.key_sha256 = m.key_sha256
	WHERE f.repo = ANY($1::text[]) AND f.pr IS NOT NULL AND ($2::text IS NULL OR f.repo_id IS NULL OR f.repo_id = $2)
		AND f.charge_period_start >= $3 AND f.charge_period_start < $4
		AND f.budget_eligible AND f.credential_basis = 'minted'
), named AS (
	SELECT DISTINCT m.key_sha256
	FROM credential_pulls p
	JOIN credential_attestations m ON m.key_sha256 = p.key_sha256
	WHERE m.repo = ANY($1::text[]) AND ($2::text IS NULL OR m.repo_id IS NULL OR m.repo_id = $2)
		AND m.attested_at >= $3 AND m.attested_at < $4
), uncounted AS (
	SELECT FROM named n WHERE NOT EXISTS (SELECT FROM credential_spend g WHERE g.key_sha256 = n.key_sha256)
)
SELECT (SELECT count(*) FROM counted WHERE NOT EXISTS (SELECT FROM uncounted)),
	(SELECT coalesce(sum(spend::numeric), 0) FROM credential_spend
		WHERE key_sha256 IN (SELECT key_sha256 FROM counted UNION SELECT key_sha256 FROM named))::text`
)

// PullRequestsSpend reads what the repository's pull requests cost from from,
// until until. It reads the repository as PullRequest does.
func (s *Store) PullRequestsSpend(ctx context.Context, tenant TenantID, repo Repo, from, until time.Time) (PullRequestsSpend, error) {
	var spend PullRequestsSpend
	err := s.inTenant(ctx, tenant, func(tx pgx.Tx) error {
		names, err := repo.names(ctx, tx)
		if err != nil {
			return err
		}
		id := emptyAsNull(repo.ID)
		rows, err := tx.Query(ctx, pullRequestsLines, names, id, from, until)
		if err != nil {
			return err
		}
		spend.Lines, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Line, error) {
			var line Line
			var list string
			if err := row.Scan(&line.Currency, &line.CostBasis, &line.CostSource, &line.AttributionGrade, &line.RunIdentity,
				&line.BudgetEligible, &line.Rows, &list); err != nil {
				return Line{}, err
			}
			var err error
			line.ListCost, err = decimal.Parse(list)
			return line, err
		})
		if err != nil {
			return err
		}
		var total string
		if err := tx.QueryRow(ctx, pullRequestsGatewaySpend, names, id, from, until).Scan(&spend.GatewayRows, &total); err != nil {
			return err
		}
		spend.GatewayUSD, err = decimal.Parse(total)
		return err
	})
	if err != nil {
		return PullRequestsSpend{}, fmt.Errorf("store: read what the pull requests cost: %w", err)
	}
	return spend, nil
}
