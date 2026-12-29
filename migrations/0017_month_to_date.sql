-- monthly_budget holds the rows of a repository's pull requests in one
-- calendar month, by when their charge began. The index holds those rows
-- alone, in that order, so the month to date reads no earlier one.

CREATE INDEX focus_rows_month ON focus_rows (tenant_id, repo, charge_period_start)
    WHERE pr IS NOT NULL;
