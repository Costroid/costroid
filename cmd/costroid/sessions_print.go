package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/comment"
)

// dearestShown is how many branches the output names unless told to print
// them all.
const dearestShown = 5

// screen prints the sessions for a person to read.
func (p pastSessions) screen(stdout io.Writer) error {
	texts := []string{wrap(p.headline(), terminalWidth)}
	if len(p.agents) > 0 {
		texts = append(texts, wrap(p.paid(), terminalWidth))
		texts = append(texts, p.tables()...)
	}
	if len(p.unpriced) > 0 {
		texts = append(texts, wrap("In no amount, because the catalog states no price for the model itself:", terminalWidth)+"\n"+p.unpricedTable())
	}
	if p.searches > 0 {
		texts = append(texts, wrap(fmt.Sprintf("Web searches in no amount, because the catalog states no price for them: %d.", p.searches), terminalWidth))
	}
	texts = append(texts, wrap(fmt.Sprintf("The prices are those of catalog %s, for the day of each request.", p.catalog), terminalWidth))
	if cleaning := p.cleaning; cleaning != nil {
		texts = append(texts, wrap(fmt.Sprintf("Claude Code deletes a session's files %d %s after its last use, so sessions last used before %s may be missing here. cleanupPeriodDays in its settings keeps them longer.",
			cleaning.days, plural("day", cleaning.days), cleaning.before.Format(time.DateOnly)), terminalWidth))
	}
	for _, text := range texts {
		if _, err := fmt.Fprint(stdout, "\n", text); err != nil {
			return err
		}
	}
	return nil
}

// headline says the amount, and whether a subscription covered it, as far as
// the person said.
func (p pastSessions) headline() string {
	count := len(p.whole.sessions)
	if count == 0 {
		return fmt.Sprintf("No amount: the catalog states no price for a model used on this machine %s.", p.days())
	}
	of := fmt.Sprintf("%d %s of %s on this machine, %s.", count, plural("session", count), agentsOf(p.agents), p.days())
	amount := comment.Money(runCurrency, p.whole.cost.String())
	if all, _ := p.covered(); all {
		return "Covered by your plan, as you say. By the API the same tokens cost " + amount + " at list prices: " + of
	}
	return amount + " at list prices: " + of
}

// paid says what the amount is, and what it does not say about the bill.
func (p pastSessions) paid() string {
	all, some := p.covered()
	switch {
	case all:
		return "The plan bills its own price in place of this amount."
	case some:
		var covered, open []string
		for _, row := range p.agents {
			amount := comment.Money(runCurrency, row.cost.String()) + " of " + agentWords(row.agent)
			if p.asked.plan[row.agent] {
				covered = append(covered, amount)
			} else {
				open = append(open, amount)
			}
		}
		return fmt.Sprintf("Covered by your plan, as you say: %s. Whether a subscription covered the %s, costroid does not know.", strings.Join(covered, " and "), strings.Join(open, " and "))
	}
	return "This is what the tokens cost by the API. Whether a subscription covered them, costroid does not know: if one did, say so with --plan."
}

// days are the days asked for, with the time zone they are of.
func (p pastSessions) days() string {
	first, last := p.asked.since.Format(time.DateOnly), p.asked.until.Format(time.DateOnly)
	if first == last {
		return fmt.Sprintf("on %s (%s)", first, p.zone)
	}
	return fmt.Sprintf("from %s to %s (%s)", first, last, p.zone)
}

// tables are the one asked for, whole, or those that open the output unless
// one is.
func (p pastSessions) tables() []string {
	switch p.asked.by {
	case "week":
		return []string{p.table("Week", p.weeks)}
	case "model":
		return []string{p.table("Model", p.models)}
	case "branch":
		return []string{p.table("Branch", p.branches)}
	case "repository":
		return []string{p.table("Repository", p.repositories)}
	}
	title, rows, rest := "Branch", p.branches, []pastRow(nil)
	if len(rows) > dearestShown+1 {
		title, rows, rest = "Dearest branches", rows[:dearestShown], rows[dearestShown:]
	}
	return []string{p.table("Week", p.weeks), p.table("Model", p.models), p.table(title, rows, rest...)}
}

// table is a table of rows, with those left out of it on one row, so that
// each table comes to the whole amount.
func (p pastSessions) table(title string, rows []pastRow, rest ...pastRow) string {
	cells := [][]string{{title, "Sessions", "Requests", "At list prices"}}
	add := func(label string, sum pastSum) {
		cells = append(cells, []string{label, strconv.Itoa(len(sum.sessions)), strconv.Itoa(sum.requests), comment.Money(runCurrency, sum.cost.String())})
	}
	for _, row := range rows {
		add(p.label(row.pastKey), row.pastSum)
	}
	if len(rest) > 0 {
		others := pastSum{sessions: map[string]bool{}}
		for _, row := range rest {
			others.cost = others.cost.Add(row.cost)
			others.requests += row.requests
			for session := range row.sessions {
				others.sessions[session] = true
			}
		}
		add(fmt.Sprintf("the other %d", len(rest)), others)
	}
	return alignedRows(cells) + "\n"
}

func (p pastSessions) label(key pastKey) string {
	where := p.short(key.place.path)
	switch {
	case !key.week.IsZero():
		first, last := p.bounds(key.week)
		return first + " to " + last
	case key.model != "":
		return cli.OneLine(key.model)
	case where == "":
		where = "a directory not recorded"
	}
	switch {
	case key.branch != "":
		return cli.OneLine(key.branch) + " in " + where
	case key.place.repository && p.asked.by != "repository":
		return "no branch in " + where
	}
	return where
}

// unpricedTable names each model with no price of its own, and why.
func (p pastSessions) unpricedTable() string {
	cells := [][]string{{"Model", "Requests", "Tokens", "Why"}}
	for _, model := range p.unpriced {
		var tokens int64
		for _, count := range model.tokens.Counts() {
			if !count.Class.Informational() {
				tokens += count.Tokens
			}
		}
		why := "no price"
		switch {
		case model.EndedOn != "":
			why = "its price ended on " + model.EndedOn
		case model.StandIn != "":
			why = "only " + model.StandIn + " has one"
		}
		cells = append(cells, []string{cli.OneLine(model.Name), strconv.Itoa(model.requests), strconv.FormatInt(tokens, 10), why})
	}
	return alignedRows(cells) + "\n"
}

// sessionsSchema names the object sessions --json prints.
const sessionsSchema = "costroid.sessions/0.1"

// sessionsObject is costroid.sessions/0.1. A breakdown --by did not ask for is
// left out, and so is each name of this machine unless --names asked for them.
type sessionsObject struct {
	Schema    string        `json:"schema"`
	Currency  string        `json:"currency"`
	CostBasis string        `json:"cost_basis"`
	Catalog   string        `json:"catalog"`
	TimeZone  string        `json:"time_zone"`
	Since     string        `json:"since"`
	Until     string        `json:"until"`
	Agents    []agentObject `json:"agents"`
	sumObject
	Weeks        []weekObject     `json:"weeks,omitempty"`
	Models       []modelObject    `json:"models,omitempty"`
	Branches     []placeObject    `json:"branches,omitempty"`
	Repositories []placeObject    `json:"repositories,omitempty"`
	Unpriced     []unpricedObject `json:"unpriced"`
	LeftOut      leftOutObject    `json:"left_out"`
	Cleaning     *cleaningObject  `json:"claude_code_cleaning"`
}

// leftOutObject counts what no amount holds, beside the requests with no price.
type leftOutObject struct {
	UnreadFiles int      `json:"unread_files"`
	UnreadPaths []string `json:"unread_paths,omitempty"`
	Untimed     int      `json:"requests_without_time"`
	Unnamed     int      `json:"answers_without_request_id"`
	// ReviewsUnseen counts sessions, not reviews: nothing says how many ran.
	ReviewsUnseen int   `json:"sessions_with_unseen_reviews"`
	Searches      int64 `json:"web_searches_without_price"`
}

type sumObject struct {
	ListCost string `json:"list_cost"`
	Sessions int    `json:"sessions"`
	Requests int    `json:"requests"`
}

type agentObject struct {
	Agent string `json:"agent"`
	// CoveredByPlan is true where the person said so, else null.
	CoveredByPlan *bool `json:"covered_by_plan"`
	sumObject
}

type weekObject struct {
	From string `json:"from"`
	To   string `json:"to"`
	sumObject
}

type modelObject struct {
	Model string `json:"model"`
	sumObject
}

type placeObject struct {
	Repository string `json:"repository,omitempty"`
	Directory  string `json:"directory,omitempty"`
	Branch     string `json:"branch,omitempty"`
	sumObject
}

type unpricedObject struct {
	Model    string       `json:"model"`
	EndedOn  *string      `json:"price_ended_on"`
	Nearest  *string      `json:"nearest_priced_model"`
	Requests int          `json:"requests"`
	Tokens   tokensObject `json:"tokens"`
}

type tokensObject struct {
	InputUncached string `json:"input_uncached"`
	CacheRead     string `json:"cache_read"`
	CacheWrite5m  string `json:"cache_write_5m"`
	CacheWrite30m string `json:"cache_write_30m"`
	CacheWrite1h  string `json:"cache_write_1h"`
	Output        string `json:"output"`
}

type cleaningObject struct {
	Days          int    `json:"days"`
	MissingBefore string `json:"missing_before"`
}

func (p pastSessions) object() sessionsObject {
	object := sessionsObject{
		Schema: sessionsSchema, Currency: runCurrency, CostBasis: "list-equivalent", Catalog: p.catalog, TimeZone: p.zone,
		Since: p.asked.since.Format(time.DateOnly), Until: p.asked.until.Format(time.DateOnly),
		Agents: []agentObject{}, sumObject: p.whole.object(), Unpriced: []unpricedObject{},
		LeftOut: leftOutObject{UnreadFiles: len(p.unread), Untimed: p.untimed, Unnamed: p.unnamed, ReviewsUnseen: p.reviewsUnseen, Searches: p.searches},
	}
	for _, row := range p.agents {
		agent := agentObject{Agent: row.agent, sumObject: row.object()}
		if covered := p.asked.plan[row.agent]; covered {
			agent.CoveredByPlan = &covered
		}
		object.Agents = append(object.Agents, agent)
	}
	asked := func(group string) bool { return p.asked.by == "" || p.asked.by == group }
	if asked("week") {
		for _, row := range p.weeks {
			first, last := p.bounds(row.week)
			object.Weeks = append(object.Weeks, weekObject{From: first, To: last, sumObject: row.object()})
		}
	}
	if asked("model") {
		for _, row := range p.models {
			object.Models = append(object.Models, modelObject{Model: row.model, sumObject: row.object()})
		}
	}
	if asked("branch") {
		object.Branches = p.placeObjects(p.branches)
	}
	if asked("repository") {
		object.Repositories = p.placeObjects(p.repositories)
	}
	for _, model := range p.unpriced {
		object.Unpriced = append(object.Unpriced, unpricedObject{
			Model: model.Name, EndedOn: nullUnless(model.EndedOn), Nearest: nullUnless(model.StandIn), Requests: model.requests, Tokens: tokensOf(model.tokens),
		})
	}
	if p.asked.names {
		object.LeftOut.UnreadPaths = p.unread
	}
	if p.cleaning != nil {
		object.Cleaning = &cleaningObject{Days: p.cleaning.days, MissingBefore: p.cleaning.before.Format(time.DateOnly)}
	}
	return object
}

// nullUnless is a text of the object, null where there is none.
func nullUnless(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

func (p pastSessions) placeObjects(rows []pastRow) []placeObject {
	objects := make([]placeObject, len(rows))
	for index, row := range rows {
		objects[index].sumObject = row.object()
		if !p.asked.names {
			continue
		}
		objects[index].Branch = row.branch
		if row.place.repository {
			objects[index].Repository = row.place.path
		} else {
			objects[index].Directory = row.place.path
		}
	}
	return objects
}

func (s pastSum) object() sumObject {
	return sumObject{ListCost: s.cost.String(), Sessions: len(s.sessions), Requests: s.requests}
}

func tokensOf(tokens adapter.Tokens) tokensObject {
	text := func(count int64) string { return strconv.FormatInt(count, 10) }
	return tokensObject{
		InputUncached: text(tokens.InputUncached), CacheRead: text(tokens.CacheRead),
		CacheWrite5m: text(tokens.CacheWrite5m), CacheWrite30m: text(tokens.CacheWrite30m), CacheWrite1h: text(tokens.CacheWrite1h),
		Output: text(tokens.Output),
	}
}
