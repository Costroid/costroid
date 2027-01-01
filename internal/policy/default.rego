# The default pack. It holds one run's rows to the settings that costroid.yml
# states at the base commit, and returns one result per rule that ran.
#
# Input:
#   trust       "token_verified" when a ledger checked every row's run identity
#               against the job's OIDC token, "unverified" otherwise.
#   rows        the number of rows the check read.
#   usage       per currency: list_cost as a decimal string, rows,
#               unattributed_rows and joinable_rows.
#   settings    each amount key that is set and max_p95_factor, as decimal
#               strings, models when it is set, and infrastructure_budget and
#               infrastructure_increase, each its amount as a decimal string
#               and its currency, when they are set.
#   estimates   the infrastructure estimates the rows hold, one per currency,
#               source and charge period: currency, list_cost as a decimal
#               string, source, monthly, true when the period is one whole
#               calendar month, covers, "changes" when it holds only the
#               resources that change, "part" when it leaves others out and
#               empty when it holds them all, and increase, what the change
#               adds as a decimal string, below zero when it takes cost off,
#               present when the rows state the cost before the change.
#   model_rows  present when models is set. outside: the rows whose model the
#               allowlist refuses; unreadable: the rows whose model cannot be
#               read.
#   baseline    present when 10 or more earlier runs give a median: its trust,
#               runs, p50_usd and p95_usd, and for each increase key that is
#               set, the USD amount a run may reach. max_p95_factor is that
#               amount for run_p95, present only beside 20 runs.
#   lifetime    present when the pull request's earlier runs were read: its
#               trust, total_usd with this run included, may_repeat and
#               other_currency.
#   month       present when the month's runs on pull requests were read: its
#               trust, total_usd with this run included, in_part, true when
#               the total leaves out what could not be read, and
#               other_currency, unattributed, true when the ledger attributed
#               not every row of it, and unmeasured, true when neither a
#               gateway's count nor a provider's report stands behind them all.
#               no_rows, true when the ledger holds no row of the month yet.
#   warn_only   true while a rule that fails must warn instead.
package costroid

budget_rules := {
	"run_budget": "run_budget_usd",
	"run_cost_threshold": "max_run_cost_usd",
}

results contains result if {
	some rule, setting in budget_rules
	limit := input.settings[setting]
	result := object.union({"rule": rule, "limit_usd": limit}, run_held(limit, "over_limit", input.trust))
}

results contains result if {
	limit := input.settings.max_increase_usd
	result := object.union({"rule": "run_increase", "limit_usd": limit}, increase("max_increase_usd"))
}

results contains result if {
	limit := input.settings.max_increase_percent
	result := object.union({"rule": "run_increase_percent", "limit_percent": limit}, increase("max_increase_percent"))
}

# The P95 of fewer than 20 runs is their highest cost, so the binary states no
# limit for such a baseline, and the rule does not run.
results contains result if {
	factor := input.settings.max_p95_factor
	result := object.union({"rule": "run_p95", "limit_factor": factor}, increase("max_p95_factor"))
}

results contains result if {
	limit := input.settings.pr_budget_usd
	result := object.union({"rule": "pr_budget", "limit_usd": limit}, pull_request(limit))
}

results contains result if {
	limit := input.settings.monthly_budget_usd
	result := object.union({"rule": "monthly_budget", "limit_usd": limit}, month(limit))
}

results contains result if {
	budget := input.settings.infrastructure_budget
	limit := {"rule": "infrastructure_budget", "limit_amount": budget.amount, "limit_currency": budget.currency}
	result := object.union(limit, infrastructure(budget))
}

results contains result if {
	limit := input.settings.infrastructure_increase
	stated := {"rule": "infrastructure_increase", "limit_amount": limit.amount, "limit_currency": limit.currency}
	result := object.union(stated, infrastructure_added(limit))
}

results contains result if {
	input.settings.models
	result := object.union({"rule": "model_allowlist"}, allowlist)
}

# Attribution only warns, so it says nothing when it has nothing to warn of.
results contains {"rule": "attribution", "outcome": "warn", "reason": "joinable_rows"} if {
	total("joinable_rows") > 0
}

# A figure the agent's job wrote can prove a run went over a limit, and can
# never prove it stayed under one.
run_held(limit, reason, trust) := broken(reason) if {
	over(limit)
} else := {"outcome": "unproven", "reason": "no_rows"} if {
	input.rows == 0
} else := kept(trust, within_limit)

# The pack does not choose the baseline. One the agents' jobs wrote can show
# this run over it, and never within it.
increase(setting) := run_held(input.baseline[setting], "over_baseline", both(input.baseline.trust)) if {
	input.baseline[setting]
} else := {"outcome": "unproven", "reason": "no_baseline"}

# The pull request's total holds its earlier runs, so it can be over the
# budget while this run wrote no rows.
pull_request(limit) := {"outcome": "unproven", "reason": "no_lifetime"} if {
	not input.lifetime
} else := {"outcome": "unproven", "reason": "repeat_possible"} if {
	input.lifetime.may_repeat
} else := broken("over_limit") if {
	costroid.compare_decimal(input.lifetime.total_usd, limit) > 0
} else := {"outcome": "unproven", "reason": "no_rows"} if {
	input.rows == 0
} else := kept(both(input.lifetime.trust), pull_request_within)

pull_request_within := {"outcome": "unproven", "reason": "other_currency"} if {
	input.lifetime.other_currency
} else := within_limit

# A run with no rows added nothing to the month, so the month's total never
# fails its pull request. A total read in part can only read low: over the
# budget it is over, and within it, it proves nothing.
month(limit) := {"outcome": "unproven", "reason": "no_month"} if {
	not input.month
} else := {"outcome": "unproven", "reason": "no_rows"} if {
	input.rows == 0
} else := broken("over_limit") if {
	costroid.compare_decimal(input.month.total_usd, limit) > 0
} else := {"outcome": "unproven", "reason": "no_rows"} if {
	input.month.no_rows
} else := {"outcome": "unproven", "reason": "month_in_part"} if {
	input.month.in_part
} else := {"outcome": "unproven", "reason": "other_currency"} if {
	input.month.other_currency
} else := kept(both(input.month.trust), month_within)

month_within := {"outcome": "unproven", "reason": "unattributed_rows"} if {
	input.month.unattributed
} else := {"outcome": "unproven", "reason": "unmeasured_spend"} if {
	input.month.unmeasured
} else := within_limit

# The infrastructure budget states its own currency and a monthly amount, so
# only an estimate for a whole month in that currency is compared with it. An
# estimate in another currency is never converted: it keeps the rule from
# passing. Like the agent's rows, an estimate a workflow step wrote can show
# the change over the budget, and never within it. An estimate that does not
# hold every resource can be over by itself, and says nothing of the others.
infrastructure(budget) := broken("over_limit") if {
	some estimate in input.estimates
	estimate.currency == budget.currency
	estimate.monthly
	costroid.compare_decimal(estimate.list_cost, budget.amount) > 0
} else := unread if {
	unread := unread_estimate(budget)
} else := {"outcome": "unproven", "reason": "changes_only"} if {
	some estimate in input.estimates
	estimate.covers == "changes"
} else := {"outcome": "unproven", "reason": "part_only"} if {
	some estimate in input.estimates
	estimate.covers == "part"
} else := {"outcome": "unproven", "reason": "unverified_rows"} if {
	input.trust != "token_verified"
} else := {"outcome": "pass", "reason": "within_limit"}

# The increase is held as the budget is, on what the change adds to the month
# and not on what the month comes to. An estimate that states no cost before
# the change keeps the rule from passing. So does one of part of the
# resources, because the change can add to the others too. The resources a
# change set leaves out do not change, so an estimate of the ones that do
# holds the whole increase.
infrastructure_added(limit) := broken("over_limit") if {
	some estimate in input.estimates
	estimate.currency == limit.currency
	estimate.monthly
	costroid.compare_decimal(estimate.increase, limit.amount) > 0
} else := unread if {
	unread := unread_estimate(limit)
} else := {"outcome": "unproven", "reason": "no_prior_cost"} if {
	some estimate in input.estimates
	not estimate.increase
} else := {"outcome": "unproven", "reason": "part_only"} if {
	some estimate in input.estimates
	estimate.covers == "part"
} else := {"outcome": "unproven", "reason": "unverified_rows"} if {
	input.trust != "token_verified"
} else := {"outcome": "pass", "reason": "within_limit"}

# unread_estimate is why an estimate cannot be compared with an amount a month
# in one currency.
unread_estimate(limit) := {"outcome": "unproven", "reason": "no_estimate"} if {
	input.estimates == []
} else := {"outcome": "unproven", "reason": "other_currency"} if {
	some estimate in input.estimates
	estimate.currency != limit.currency
} else := {"outcome": "unproven", "reason": "other_period"} if {
	some estimate in input.estimates
	not estimate.monthly
}

# The allowlist reads every row, whatever its currency.
allowlist := broken("model_outside_allowlist") if {
	input.model_rows.outside > 0
} else := {"outcome": "unproven", "reason": "no_rows"} if {
	input.rows == 0
} else := {"outcome": "unproven", "reason": "unreadable_model"} if {
	input.model_rows.unreadable > 0
} else := kept(input.trust, {"outcome": "pass", "reason": "models_on_allowlist"})

# A USD limit says nothing of rows in another currency.
within_limit := {"outcome": "unproven", "reason": "other_currency"} if {
	some usage in input.usage
	usage.currency != "USD"
} else := {"outcome": "pass", "reason": "within_limit"}

# kept is the outcome when nothing was broken. Only rows a ledger checked and
# attributed reach it.
kept(trust, outcome) := {"outcome": "unproven", "reason": "unverified_rows"} if {
	trust != "token_verified"
} else := {"outcome": "unproven", "reason": "unattributed_rows"} if {
	total("unattributed_rows") > 0
} else := outcome

# both is token_verified only when this run and the earlier runs are.
both(earlier) := "token_verified" if {
	input.trust == "token_verified"
	earlier == "token_verified"
} else := "unverified"

over(limit) if {
	some usage in input.usage
	usage.currency == "USD"
	costroid.compare_decimal(usage.list_cost, limit) > 0
}

broken(reason) := {"outcome": "warn", "reason": reason, "held_by_warn_only": true} if {
	input.warn_only
} else := {"outcome": "fail", "reason": reason}

total(field) := sum([usage[field] | some usage in input.usage])

outcomes := {result.outcome | some result in results}

conclusion := "failure" if {
	"fail" in outcomes
} else := "success" if {
	outcomes == {"pass"}
} else := "neutral"

verdict := {"conclusion": conclusion, "results": results}
