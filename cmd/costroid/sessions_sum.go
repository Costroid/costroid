package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/run"
)

// sessionGroups are what --by takes.
var sessionGroups = []string{"week", "model", "branch", "repository"}

// pastSessions is what the sessions of the days asked for come to.
type pastSessions struct {
	asked         sessionsAsked
	catalog, zone string
	home          string
	pastLeftOut
	cleaning *claudeCleaning

	whole                                         pastSum
	agents, weeks, models, branches, repositories []pastRow
	unpriced                                      []unpricedModel
}

// pastLeftOut is what no amount holds, beside the requests with no price.
type pastLeftOut struct {
	// unread are the files this release cannot read, whose sessions are left
	// out whole.
	unread []string
	// untimed counts the requests that state no time, or one still to come.
	untimed int
	// unnamed counts the answers that name no request, and reviewsUnseen the
	// sessions with an approval review that may stand in no file.
	unnamed, reviewsUnseen int
	// searches counts the web searches the catalog has no price for.
	searches int64
}

// pastSum adds up requests that have a price.
type pastSum struct {
	cost     decimal.Decimal
	requests int
	sessions map[string]bool
}

func (s *pastSum) add(request pastRequest) {
	if s.sessions == nil {
		s.sessions = map[string]bool{}
	}
	s.cost = s.cost.Add(request.cost.List)
	s.requests++
	s.sessions[request.agent+" "+request.Session] = true
}

// pastKey is what the requests of one row have in common. A table's rows
// differ in the fields the table is by, and hold the others empty.
type pastKey struct {
	agent, model string
	week         time.Time
	place        pastPlace
	branch       string
}

type pastRow struct {
	pastKey
	pastSum
}

// unpricedModel is a model the catalog has no price of its own for, with the
// tokens that no amount holds.
type unpricedModel struct {
	run.FallbackModel
	requests int
	tokens   adapter.Tokens
}

// within are the requests made in the days asked for. A request with no time,
// or one from tomorrow on, is of no day: past counts it.
func (p *pastSessions) within(requests []pastRequest, tomorrow time.Time) []pastRequest {
	end := p.asked.until.AddDate(0, 0, 1)
	var counted []pastRequest
	for _, request := range requests {
		switch {
		case request.Start.IsZero() || !request.Start.Before(tomorrow):
			p.untimed++
		case !request.Start.Before(p.asked.since) && request.Start.Before(end):
			counted = append(counted, request)
		}
	}
	return counted
}

// add sums the requests in all and by each group. One with a token class that
// has no price of its own is in no sum: its amount would be another model's.
func (p *pastSessions) add(requests []pastRequest) {
	agents, weeks, models, branches, repositories := pastTable{}, pastTable{}, pastTable{}, pastTable{}, pastTable{}
	unpriced := map[run.FallbackModel]*unpricedModel{}
	places := pastPlaces{}
	for _, request := range requests {
		if why := request.cost.Unpriced; why != nil {
			if unpriced[*why] == nil {
				unpriced[*why] = &unpricedModel{FallbackModel: *why}
			}
			unpriced[*why].requests++
			addTokens(&unpriced[*why].tokens, request.Tokens)
			continue
		}
		p.whole.add(request)
		p.searches += request.cost.UnpricedSearches
		place, branch := places.of(request.Dir), request.Branch
		if branch == "HEAD" {
			// Claude Code's word for a detached head.
			branch = ""
		}
		agents.add(pastKey{agent: request.agent}, request)
		weeks.add(pastKey{week: mondayOf(request.Start.In(p.asked.since.Location()))}, request)
		models.add(pastKey{model: request.cost.Model}, request)
		branches.add(pastKey{place: place, branch: branch}, request)
		repositories.add(pastKey{place: place}, request)
	}
	// The weeks before the first request are left out: whether no session ran
	// then or its file is gone, nothing here says.
	for week := firstWeek(weeks); !week.IsZero() && !week.After(p.asked.until); week = week.AddDate(0, 0, 7) {
		p.weeks = append(p.weeks, pastRow{pastKey: pastKey{week: week}, pastSum: weeks.sum(pastKey{week: week})})
	}
	p.agents, p.models, p.branches, p.repositories = agents.dearest(), models.dearest(), branches.dearest(), repositories.dearest()
	for _, model := range unpriced {
		p.unpriced = append(p.unpriced, *model)
	}
	slices.SortFunc(p.unpriced, func(a, b unpricedModel) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.EndedOn, b.EndedOn), strings.Compare(a.StandIn, b.StandIn))
	})
}

// firstWeek is the earliest week of a table by week, zero for an empty one.
func firstWeek(table pastTable) time.Time {
	var first time.Time
	for key := range table {
		if first.IsZero() || key.week.Before(first) {
			first = key.week
		}
	}
	return first
}

func addTokens(sum *adapter.Tokens, more adapter.Tokens) {
	sum.InputUncached += more.InputUncached
	sum.CacheRead += more.CacheRead
	sum.CacheWrite5m += more.CacheWrite5m
	sum.CacheWrite1h += more.CacheWrite1h
	sum.CacheWrite30m += more.CacheWrite30m
	sum.Output += more.Output
	sum.ReasoningOutput += more.ReasoningOutput
}

type pastTable map[pastKey]*pastSum

func (t pastTable) add(key pastKey, request pastRequest) {
	if t[key] == nil {
		t[key] = &pastSum{}
	}
	t[key].add(request)
}

func (t pastTable) sum(key pastKey) pastSum {
	if sum := t[key]; sum != nil {
		return *sum
	}
	return pastSum{}
}

// dearest are the rows from the highest cost down.
func (t pastTable) dearest() []pastRow {
	rows := make([]pastRow, 0, len(t))
	for key, sum := range t {
		rows = append(rows, pastRow{pastKey: key, pastSum: *sum})
	}
	slices.SortFunc(rows, func(a, b pastRow) int {
		return cmp.Or(b.cost.Cmp(a.cost), strings.Compare(a.agent, b.agent), strings.Compare(a.model, b.model), strings.Compare(a.place.path, b.place.path), strings.Compare(a.branch, b.branch))
	})
	return rows
}

// bounds are the first and the last day of a week, inside the days asked for.
func (p pastSessions) bounds(week time.Time) (string, string) {
	first, last := week, week.AddDate(0, 0, 6)
	if first.Before(p.asked.since) {
		first = p.asked.since
	}
	if last.After(p.asked.until) {
		last = p.asked.until
	}
	return first.Format(time.DateOnly), last.Format(time.DateOnly)
}

// claudeCleaning says that Claude Code has deleted session files of the days
// asked for, or may have.
type claudeCleaning struct {
	// days is how long it keeps a session after its last use, and before the
	// first day of which it still has every session.
	days   int
	before time.Time
}

// cleaningOf is nil where Claude Code keeps its files for longer than the days
// asked for reach back, or has written none here.
func cleaningOf(config string, since, now time.Time) *claudeCleaning {
	if _, err := os.Stat(filepath.Join(config, "projects")); err != nil {
		return nil
	}
	days := claudeKeepsDays(config)
	if before := dayOf(now).AddDate(0, 0, 1-days); before.After(since) {
		return &claudeCleaning{days: days, before: before}
	}
	return nil
}

// claudeKeepsDays is cleanupPeriodDays of the user's settings, or the default
// Claude Code documents.
func claudeKeepsDays(config string) int {
	const unlessSet = 30
	source, err := os.ReadFile(filepath.Join(config, "settings.json"))
	if err != nil {
		return unlessSet
	}
	var settings struct {
		Days *int `json:"cleanupPeriodDays"`
	}
	if json.Unmarshal(source, &settings) != nil || settings.Days == nil || *settings.Days < 1 {
		return unlessSet
	}
	// A larger number means the same, and a date has no room for it.
	return min(*settings.Days, 100*365)
}

// warn says on standard error what the amounts leave out.
func (p pastSessions) warn(stderr io.Writer) {
	const named = 10
	if count := len(p.unread); count > 0 {
		paths := make([]string, 0, named)
		for _, path := range p.unread[:min(count, named)] {
			paths = append(paths, p.short(path))
		}
		more := ""
		if count > named {
			more = fmt.Sprintf(" and %d more", count-named)
		}
		fmt.Fprintf(stderr, "costroid: warning: left out the session of %d %s this release cannot read: %s%s\n", count, plural("file", count), strings.Join(paths, ", "), more)
	}
	if p.untimed > 0 {
		fmt.Fprintf(stderr, "costroid: warning: left out %d %s with no time, or with one after today\n", p.untimed, plural("request", p.untimed))
	}
	if p.unnamed > 0 {
		fmt.Fprintf(stderr, "costroid: warning: left out %d %s of Claude Code whose line names no request, as behind a gateway that passes no request-id header on\n", p.unnamed, plural("answer", p.unnamed))
	}
	if p.reviewsUnseen > 0 {
		fmt.Fprintf(stderr, "costroid: warning: Codex's reviewer answered approval requests in %d %s, and that version of Codex writes no record of a review that starts while another runs: such a review is not counted\n", p.reviewsUnseen, plural("session", p.reviewsUnseen))
	}
}

// covered reports whether the person said a subscription covered every agent
// that has an amount, and whether it covered any.
func (p pastSessions) covered() (all, some bool) {
	all = len(p.asked.plan) > 0
	for _, row := range p.agents {
		if p.asked.plan[row.agent] {
			some = true
		} else {
			all = false
		}
	}
	return all, some
}

func agentsOf(rows []pastRow) string {
	names := make([]string, len(rows))
	for index, row := range rows {
		names[index] = agentWords(row.agent)
	}
	slices.Sort(names)
	return strings.Join(names, " and ")
}
