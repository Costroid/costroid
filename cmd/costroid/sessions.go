package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/adapter/claudecode"
	"github.com/Costroid/costroid/internal/adapter/codex"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/fanout"
	"github.com/Costroid/costroid/internal/run"
)

const (
	// sessionsPlanVariable says what --plan and --plan-for say, for every call on
	// a machine.
	sessionsPlanVariable = "COSTROID_SESSIONS_PLAN"
	// sessionWeeks is how many weeks costroid sessions reads unless told, the
	// running one with them.
	sessionWeeks = 8
	// everyAgent is its value for the sessions of both.
	everyAgent = "all"
)

// pastAgents are the agents whose session files costroid sessions reads.
var pastAgents = []string{claudecode.Name, codex.Agent{}.Name()}

var sessionsHelp = cli.Page{
	Command: "sessions",
	Summary: `sessions says what your own Claude Code and Codex sessions on this machine cost
at list prices, by week, by model and by branch.`,
	Usage: []string{
		"costroid sessions [--by week|model|branch|repository] [--since DAY]",
		"                  [--until DAY] [--plan | --plan-for AGENT] [--json [--names]]",
	},
	Examples: []string{"costroid sessions", "costroid sessions --by branch", "costroid sessions --since 2026-12-01 --plan", "costroid sessions --json"},
	Flags: []cli.Row{
		{"--by GROUP", "print one whole table: week, model, branch or repository"},
		{"--since DAY", "the first day to read, as YYYY-MM-DD: eight weeks in all unless given"},
		{"--until DAY", "the last day to read, as YYYY-MM-DD: today unless given"},
		{"--plan", "say that a subscription covered the sessions"},
		{"--plan-for AGENT", "say that one covered those of claude-code or codex alone"},
		{"--json", "print one object on standard output, with no name of a branch, a directory or a file"},
		{"--names", "with --json, put those names in"},
	},
	Sections: []cli.Section{
		{Heading: "What it reads", Body: []cli.Block{cli.Text(`It reads the session files both agents keep on this machine, of every
directory: Claude Code's under CLAUDE_CONFIG_DIR or ~/.claude, and Codex's
under CODEX_HOME or ~/.codex, the archived ones too. It opens no file last
written before the first day. Of each line it reads what costroid receipt
reads, and never a prompt, an answer, a tool's input or output, or a file's
contents. It opens no connection and writes no file.`)}},
		{Heading: "What it counts", Body: []cli.Block{cli.Text(`A request counts once, in the week and on the branch where it was made, at the
list price of that day. So a session that spans two weeks, two branches or two
models is in the rows of both, each with its own part of the cost. A request
that two files hold, as after a fork, is the session's that made it.
Weeks run from Monday to Sunday in this machine's time zone.
A model with no price of its own in the catalog is named with its tokens, and
is in no amount.`)}},
		{Heading: "What you paid", Body: []cli.Block{cli.Text(`The amount is what the tokens cost by the API. Whether a subscription covered
a session, costroid does not know, so you say it: with --plan or --plan-for, or
for every call with COSTROID_SESSIONS_PLAN.`)}},
	},
	Environment: []cli.Block{cli.Rows{
		{claudeConfigVariable, "Claude Code's configuration directory, ~/.claude when unset"},
		{codexHomeVariable, "Codex's own directory, ~/.codex when unset"},
		{sessionsPlanVariable, "all, as --plan says, or claude-code or codex, as --plan-for says"},
		{"CI, GITHUB_ACTIONS, GITLAB_CI, TF_BUILD", "a CI job, where sessions refuses to run"},
	}},
	Exits: []cli.Row{
		{"0", "the cost is printed"},
		cli.UsageExit,
		{"125", "a CI job, or no session in those days"},
	},
	Docs: "sessions",
}.String()

var errSessionsInCI = cli.Stopped("sessions refused: this is a CI job", "It reads the sessions of a developer's own machine, and a CI run's rows already hold its sessions.", "Run costroid sessions on your machine.")

// sessionsAsked is what the command line asks for.
type sessionsAsked struct {
	by          string
	since       time.Time
	until       time.Time
	plan        planStated
	json, names bool
}

// planStated are the agents whose sessions a subscription covered, as the
// person says.
type planStated map[string]bool

func (p planStated) coverAll() {
	for _, agent := range pastAgents {
		p[agent] = true
	}
}

func (p planStated) cover(agent string) error {
	if !slices.Contains(pastAgents, agent) {
		return fmt.Errorf("%q is not %s", agent, strings.Join(pastAgents, " or "))
	}
	p[agent] = true
	return nil
}

func sessionsCommand(args []string, stdout, stderr io.Writer) int {
	machine := pastMachine{getenv: os.Getenv, now: time.Now(), zone: time.Local, find: locateRepository}
	return machine.sessions(args, stdout, stderr)
}

// pastMachine is the machine whose sessions are read.
type pastMachine struct {
	getenv func(string) string
	now    time.Time
	zone   *time.Location
	find   locate
}

func (m pastMachine) sessions(args []string, stdout, stderr io.Writer) int {
	asked, err := m.parse(args, stdout, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return cli.Fail(stderr, cli.Mistaken("sessions", err))
	}
	if inCI(m.getenv) {
		return cli.Fail(stderr, errSessionsInCI)
	}
	if err := m.print(asked, stdout, stderr); err != nil {
		return cli.Fail(stderr, err)
	}
	return 0
}

func (m pastMachine) parse(args []string, stdout, stderr io.Writer) (sessionsAsked, error) {
	asked := sessionsAsked{plan: planStated{}}
	set := flag.NewFlagSet("sessions", flag.ContinueOnError)
	set.StringVar(&asked.by, "by", "", "")
	since := set.String("since", "", "")
	until := set.String("until", "", "")
	plan := set.Bool("plan", false, "")
	set.Func("plan-for", "", asked.plan.cover)
	set.BoolVar(&asked.json, "json", false, "")
	set.BoolVar(&asked.names, "names", false, "")
	err := parseFlags(set, args, sessionsHelp, stdout, stderr)
	if err == nil {
		err = cli.NoArgument(set)
	}
	if err != nil {
		return asked, err
	}
	if asked.by != "" && !slices.Contains(sessionGroups, asked.by) {
		return asked, fmt.Errorf("--by %q is not week, model, branch or repository", asked.by)
	}
	if asked.names && !asked.json {
		return asked, errors.New("--names puts names into the object of --json, and needs it: the tables hold them already")
	}
	switch stated := m.getenv(sessionsPlanVariable); {
	case *plan || len(asked.plan) == 0 && stated == everyAgent:
		asked.plan.coverAll()
	case len(asked.plan) == 0 && stated != "":
		if err := asked.plan.cover(stated); err != nil {
			return asked, fmt.Errorf("%s: %w, or %s", sessionsPlanVariable, err, everyAgent)
		}
	}
	today := dayOf(m.now.In(m.zone))
	asked.until = today
	for _, bound := range []struct {
		name, text string
		day        *time.Time
	}{{"--since", *since, &asked.since}, {"--until", *until, &asked.until}} {
		if bound.text == "" {
			continue
		}
		day, err := time.ParseInLocation(time.DateOnly, bound.text, m.zone)
		if err != nil {
			return asked, fmt.Errorf("%s %q is not a day written YYYY-MM-DD", bound.name, bound.text)
		}
		*bound.day = day
	}
	if *since == "" {
		asked.since = mondayOf(asked.until).AddDate(0, 0, -7*(sessionWeeks-1))
	}
	switch {
	case asked.since.After(today):
		return asked, fmt.Errorf("--since %s is after today, %s", *since, today.Format(time.DateOnly))
	case asked.until.After(today):
		return asked, fmt.Errorf("--until %s is after today, %s", *until, today.Format(time.DateOnly))
	case asked.since.After(asked.until):
		return asked, fmt.Errorf("--since %s is after --until %s", *since, *until)
	}
	return asked, nil
}

// dayOf is the start of the day at is in.
func dayOf(at time.Time) time.Time {
	year, month, day := at.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, at.Location())
}

// mondayOf is the start of the week at is in.
func mondayOf(at time.Time) time.Time {
	return dayOf(at).AddDate(0, 0, -(int(at.Weekday())+6)%7)
}

// print reads, prices and prints the sessions asked for.
func (m pastMachine) print(asked sessionsAsked, stdout, stderr io.Writer) error {
	config, err := claudeConfig(m.getenv)
	if err != nil {
		return err
	}
	home := codexDirectory(m.getenv)
	read, err := readPast(config, home, asked.since)
	if err != nil {
		return err
	}
	prices, err := loadReceiptPrices(stderr)
	if err != nil {
		return err
	}
	now := m.now.In(m.zone)
	past := pastSessions{asked: asked, catalog: prices.pinned.Version(), zone: zoneOf(m.getenv, m.zone, now), home: m.getenv("HOME"), pastLeftOut: read.pastLeftOut, cleaning: cleaningOf(config, asked.since, now)}
	counted := past.within(read.requests, dayOf(now).AddDate(0, 0, 1))
	past.warn(stderr)
	if len(counted) == 0 {
		return past.none(config, home)
	}
	if err := prices.costs(counted); err != nil {
		return err
	}
	past.add(counted)
	if asked.json {
		return printObject(stdout, past.object())
	}
	if err := past.screen(stdout); err != nil {
		return err
	}
	if next := m.nextStep(); next != "" {
		cli.Say(stderr, "\n%s\n", next)
	}
	return nil
}

// none is the error of a window that holds no session.
func (p pastSessions) none(config, home string) error {
	where := "Claude Code's files are looked for under " + p.short(config)
	if home != "" {
		where += ", and Codex's under " + p.short(home)
	}
	return cli.Stopped(fmt.Sprintf("no session of Claude Code or Codex on this machine %s", p.days()), where+".",
		"--since reads further back. "+claudeConfigVariable+" and "+codexHomeVariable+" name the agents' own directories, where they are not the usual ones.")
}

// nextStep is the line that says how to put Costroid on the pull requests of
// the repository the working directory is in, empty where there is none or a
// job of it calls Costroid.
func (m pastMachine) nextStep() string {
	repo, err := m.find()
	if err != nil {
		return ""
	}
	flows, err := readWorkflows(repo.root)
	if err != nil || slices.ContainsFunc(flows, func(flow workflow) bool { return len(flow.costroid) > 0 }) || installedElsewhere(repo.root) {
		return ""
	}
	host, err := remoteHost(repo.root)
	if err != nil {
		return nextAfterSessions
	}
	return strings.Replace(nextAfterSessions, initExample(githubHost), initExample(host), 1)
}

// installedElsewhere reports a repository whose GitLab, Azure or Jenkins
// pipeline pins Costroid. One that cannot be read is taken for one that does,
// so that no line tells the reader to install what may be there.
func installedElsewhere(root string) bool {
	for _, read := range []func() ([]installTemplate, error){
		func() ([]installTemplate, error) { return readGitLabTemplates(root) },
		func() ([]installTemplate, error) {
			return readTemplates(root, templateVariable, azurePipelinePaths(root))
		},
		func() ([]installTemplate, error) { return readTemplates(root, jenkinsVariable, jenkinsPaths(root)) },
	} {
		if templates, err := read(); err != nil || len(templates) > 0 {
			return true
		}
	}
	return false
}

// pastRead is what the files of both agents hold.
type pastRead struct {
	requests []pastRequest
	pastLeftOut
}

// pastRequest is a request with the agent that made it and what it cost.
type pastRequest struct {
	adapter.PastRequest
	agent string
	cost  run.RequestCost
}

func readPast(config, home string, since time.Time) (pastRead, error) {
	var read pastRead
	claude, err := claudecode.ReadPast(config, since)
	if err != nil {
		return read, fmt.Errorf("read Claude Code's session files under %s: %w", config, err)
	}
	read.add(claudecode.Name, claude)
	other, err := codex.ReadPast(home, since)
	if err != nil {
		return read, fmt.Errorf("read Codex's session files under %s: %w", home, err)
	}
	read.add(codex.Agent{}.Name(), other)
	return read, nil
}

func (r *pastRead) add(agent string, past adapter.Past) {
	for _, request := range past.Requests {
		r.requests = append(r.requests, pastRequest{PastRequest: request, agent: agent})
	}
	r.unread = append(r.unread, past.Unread...)
	r.reviewsUnseen += past.ReviewsUnseen
	r.unnamed += past.Unnamed
}

// costs prices each request as a run's rows are priced.
func (p receiptPrices) costs(requests []pastRequest) error {
	options := run.Options{Catalog: p.pinned, Names: p.names}
	return fanout.Each(len(requests), func(_, index int) error {
		request := &requests[index]
		costs, err := run.CostOf(options, request.agent, adapter.Report{Requests: []adapter.Request{request.Request}})
		if err != nil {
			return err
		}
		request.cost = costs[0]
		return nil
	})
}

// zoneOf names the machine's time zone, with its distance from UTC where the
// machine states no name.
func zoneOf(getenv func(string) string, zone *time.Location, now time.Time) string {
	if name := zone.String(); name != "Local" {
		return name
	}
	name := strings.TrimPrefix(getenv("TZ"), ":")
	if name == "" {
		name, _ = filepath.EvalSymlinks("/etc/localtime")
	}
	if _, after, found := strings.Cut(name, "zoneinfo/"); found {
		name = after
	}
	if _, err := time.LoadLocation(name); err == nil && name != "" && !filepath.IsAbs(name) {
		return name
	}
	return "UTC" + now.In(zone).Format("-07:00")
}
