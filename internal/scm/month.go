package scm

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// UpdatedPull is a pull request, open, merged or closed, and when it last
// changed.
type UpdatedPull struct {
	Number    int
	UpdatedAt time.Time
}

// StartedCheck is one check run, and when the host started it. The host sets
// ID and Started. A job that may write check runs can change the rest.
type StartedCheck struct {
	ID        int64
	Started   time.Time
	Completed bool
	Text      string
	// Behind says that the check run is on a commit behind a head that a force
	// push replaced. Such a commit can be the base branch's too, and then the
	// check run can be another pull request's.
	Behind bool
}

// PullChecks is what a pull request's commits carry.
type PullChecks struct {
	Number int
	// Fork says its head is in another repository.
	Fork   bool
	Checks []StartedCheck
	// Short says that a commit that was read carries more check runs than the
	// answer holds.
	Short bool
	// Older says that commits before those that were read were left out: the
	// pull request has more of them, or more force pushes, or GitHub no longer
	// holds one.
	Older bool
}

// Reach is how much of each pull request CheckRunsOfPulls reads.
type Reach int

const (
	// Heads reads the check runs on the last commit alone.
	Heads Reach = iota
	// Whole reads those on every commit, on each head that a force push
	// replaced, and on the commits behind that head.
	Whole
)

// Month reads what reports posted on every pull request that changed in a
// month.
type Month interface {
	// PullsUpdatedSince lists the pull requests that changed at or after since,
	// the latest change first, limit at most. more says that it left some out.
	PullsUpdatedSince(ctx context.Context, since time.Time, limit int) (pulls []UpdatedPull, more bool, err error)
	// CheckRunsOfPulls reads the check runs named name that GitHub Actions or
	// this token's own App posted on the pull requests. Of a head that a force
	// push replaced before since it reads no commit behind. Beside an error it
	// returns the pull requests that it read, so what is missing is known.
	CheckRunsOfPulls(ctx context.Context, numbers []int, name string, reach Reach, since time.Time) ([]PullChecks, error)
}

const (
	// updatedPerPage is how many pull requests one page of the list holds.
	updatedPerPage = 100
	// monthQueriesAtOnce bounds the queries asked for at once. Ten at once
	// read 200 pull requests in 2.2 seconds.
	monthQueriesAtOnce = 10
	// deepPages is how many pages of a pull request's commits are read. The
	// host lists 250 commits of a pull request at most.
	deepPages = 3
	// behindCommits is how many commits are read of a head that a force push
	// replaced, itself included, behindPerPull how many such heads of one pull
	// request, and behindPerQuery how many one query holds, unless one pull
	// request has more.
	behindCommits  = 20
	behindPerPull  = 30
	behindPerQuery = 15
)

// monthShape is how much one query of check runs asks for. GitHub counts what
// a query could return, so the common one stays small and a pull request that
// holds more gets one of its own.
type monthShape struct {
	pulls, commits, forced, suites, runs int
}

var (
	headShape  = monthShape{pulls: 25, commits: 1, suites: 2, runs: 20}
	wholeShape = monthShape{pulls: 10, commits: 10, forced: 10, suites: 2, runs: 20}
	deepShape  = monthShape{pulls: 1, commits: 100, forced: 100, suites: 5, runs: 50}
)

const updatedPullsQuery = `query($owner: String!, $name: String!, $first: Int!, $after: String) { repository(owner: $owner, name: $name) { pullRequests(first: $first, after: $after, orderBy: {field: UPDATED_AT, direction: DESC}) { pageInfo { endCursor hasNextPage } nodes { number updatedAt } } } }`

// graphFault is an error that the GraphQL API states beside its data.
type graphFault struct {
	Type string `json:"type"`
}

// errRateLimited is the GraphQL API's refusal for the hour.
var errRateLimited = errors.New("scm: GitHub's GraphQL API has no more points for this hour")

func faulted(faults []graphFault, otherwise string) error {
	if slices.ContainsFunc(faults, func(fault graphFault) bool { return fault.Type == "RATE_LIMITED" }) {
		return errRateLimited
	}
	return errors.New(otherwise)
}

// PullsUpdatedSince pages through the list, the latest change first. A pull
// request that changes while a later page is read moves to the top, past what
// was read, so a list of more than one page ends with its first page again.
func (g *GitHub) PullsUpdatedSince(ctx context.Context, since time.Time, limit int) ([]UpdatedPull, bool, error) {
	var pulls []UpdatedPull
	at := map[int]int{}
	add := func(page []UpdatedPull) (ended bool) {
		for _, pull := range page {
			if pull.UpdatedAt.Before(since) {
				return true
			}
			if index, seen := at[pull.Number]; seen {
				pulls[index] = pull
				continue
			}
			at[pull.Number] = len(pulls)
			pulls = append(pulls, pull)
		}
		return false
	}
	after, more := "", false
	for pages := 1; ; pages++ {
		page, next, err := g.updatedPage(ctx, after)
		if err != nil {
			return nil, false, err
		}
		if add(page) || next == "" || len(pulls) >= limit {
			more = len(pulls) >= limit && next != "" && !page[len(page)-1].UpdatedAt.Before(since)
			if pages > 1 {
				if page, _, err = g.updatedPage(ctx, ""); err != nil {
					return nil, false, err
				}
				add(page)
			}
			break
		}
		after = next
	}
	slices.SortStableFunc(pulls, func(a, b UpdatedPull) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	if len(pulls) > limit {
		pulls, more = pulls[:limit], true
	}
	return pulls, more, nil
}

// updatedPage reads one page of the list, and the cursor of the next, empty
// on the last.
func (g *GitHub) updatedPage(ctx context.Context, after string) ([]UpdatedPull, string, error) {
	var answer struct {
		Data struct {
			Repository *struct {
				Pulls struct {
					Page struct {
						End  string `json:"endCursor"`
						More bool   `json:"hasNextPage"`
					} `json:"pageInfo"`
					Nodes []struct {
						Number    int       `json:"number"`
						UpdatedAt time.Time `json:"updatedAt"`
					} `json:"nodes"`
				} `json:"pullRequests"`
			} `json:"repository"`
		} `json:"data"`
		Errors []graphFault `json:"errors"`
	}
	variables := g.repositoryVariables()
	variables["first"] = updatedPerPage
	if after != "" {
		variables["after"] = after
	}
	if err := g.graphQL(ctx, map[string]any{"query": updatedPullsQuery, "variables": variables}, &answer); err != nil {
		return nil, "", err
	}
	if answer.Data.Repository == nil {
		return nil, "", faulted(answer.Errors, "scm: GitHub's GraphQL API answered no list of pull requests")
	}
	list := answer.Data.Repository.Pulls
	var pulls []UpdatedPull
	for _, node := range list.Nodes {
		if node.Number <= 0 || node.UpdatedAt.IsZero() {
			return nil, "", errors.New("scm: the list of pull requests names one with no number or no time")
		}
		pulls = append(pulls, UpdatedPull{Number: node.Number, UpdatedAt: node.UpdatedAt.UTC()})
	}
	if !list.Page.More || len(pulls) == 0 {
		return pulls, "", nil
	}
	return pulls, list.Page.End, nil
}

func (g *GitHub) repositoryVariables() map[string]any {
	owner, name, _ := strings.Cut(g.repository, "/")
	return map[string]any{"owner": owner, "name": name}
}

// pullAnswer is one pull request as a query of check runs answers it.
type pullAnswer struct {
	Fork    bool `json:"isCrossRepository"`
	Commits struct {
		Total int `json:"totalCount"`
		Page  struct {
			Start string `json:"startCursor"`
			More  bool   `json:"hasPreviousPage"`
		} `json:"pageInfo"`
		Nodes []struct {
			Commit commitChecks `json:"commit"`
		} `json:"nodes"`
	} `json:"commits"`
	Forced struct {
		Page struct {
			More bool `json:"hasPreviousPage"`
		} `json:"pageInfo"`
		Nodes []struct {
			At     time.Time     `json:"createdAt"`
			Before *commitChecks `json:"beforeCommit"`
		} `json:"nodes"`
	} `json:"timelineItems"`
}

// commitChecks are the check suites on one commit that hold a check run of the
// name asked for.
type commitChecks struct {
	Suites struct {
		Total int `json:"totalCount"`
		Nodes []struct {
			ID  string `json:"id"`
			App *struct {
				Slug string `json:"slug"`
			} `json:"app"`
			Runs struct {
				Total int `json:"totalCount"`
				Nodes []struct {
					ID        int64     `json:"databaseId"`
					Status    string    `json:"status"`
					StartedAt time.Time `json:"startedAt"`
					Text      *string   `json:"text"`
				} `json:"nodes"`
			} `json:"checkRuns"`
		} `json:"nodes"`
	} `json:"checkSuites"`
	History struct {
		Nodes []commitChecks `json:"nodes"`
	} `json:"history"`
}

// read gives the commit's check runs of the named Apps, and whether every one
// was read. GitHub lists a suite once for each of its check runs of that name,
// so two entries can be one suite, and the number of suites is then the number
// of check runs.
func (c commitChecks) read(apps []string) (checks []StartedCheck, whole bool) {
	suites, runs, whole := map[string]bool{}, map[int64]bool{}, true
	for _, suite := range c.Suites.Nodes {
		if suites[suite.ID] {
			continue
		}
		suites[suite.ID] = true
		whole = whole && len(suite.Runs.Nodes) >= suite.Runs.Total
		for _, run := range suite.Runs.Nodes {
			if runs[run.ID] {
				continue
			}
			runs[run.ID] = true
			if suite.App != nil && slices.Contains(apps, suite.App.Slug) {
				checks = append(checks, StartedCheck{ID: run.ID, Started: run.StartedAt.UTC(), Completed: run.Status == "COMPLETED", Text: textOf(run.Text)})
			}
		}
	}
	repeated := len(suites) < len(c.Suites.Nodes)
	return checks, whole && (len(c.Suites.Nodes) >= c.Suites.Total || repeated && len(runs) == c.Suites.Total)
}

// checksQuestion asks for a commit's check runs of the name $check.
func (s monthShape) checksQuestion() string {
	return fmt.Sprintf(`checkSuites(first: %d, filterBy: {checkName: $check}) { totalCount nodes { id app { slug } checkRuns(first: %d, filterBy: {checkName: $check, checkType: ALL}) { totalCount nodes { databaseId status startedAt text } } } }`, s.suites, s.runs)
}

// question writes the query for the pull requests, one alias for each. before
// is the cursor of an earlier page of commits, and is given to one alone.
func (s monthShape) question(numbers []int, before bool) string {
	checks := s.checksQuestion()
	cursor, declared := "", ""
	if before {
		cursor, declared = ", before: $before", ", $before: String"
	}
	pull := fmt.Sprintf(`{ isCrossRepository commits(last: %d%s) { totalCount pageInfo { startCursor hasPreviousPage } nodes { commit { %s } } }`, s.commits, cursor, checks)
	if s.forced > 0 && !before {
		pull += fmt.Sprintf(` timelineItems(itemTypes: [HEAD_REF_FORCE_PUSHED_EVENT], last: %d) { pageInfo { hasPreviousPage } nodes { ... on HeadRefForcePushedEvent { createdAt beforeCommit { %s } } } }`, s.forced, checks)
	}
	pull += " }"
	var query strings.Builder
	query.WriteString(`query($owner: String!, $name: String!, $check: String!` + declared + `) { repository(owner: $owner, name: $name) {`)
	for _, number := range numbers {
		fmt.Fprintf(&query, " p%d: pullRequest(number: %d) %s", number, number, pull)
	}
	query.WriteString(" } }")
	return query.String()
}

// replacedHeads are the last heads of a pull request that force pushes replaced.
type replacedHeads struct{ number, heads int }

// behindQuestion writes the query for the commits behind those heads.
func behindQuestion(pulls []replacedHeads) string {
	var query strings.Builder
	query.WriteString(`query($owner: String!, $name: String!, $check: String!) { repository(owner: $owner, name: $name) {`)
	for _, pull := range pulls {
		fmt.Fprintf(&query, ` p%d: pullRequest(number: %d) { timelineItems(itemTypes: [HEAD_REF_FORCE_PUSHED_EVENT], last: %d) { nodes { ... on HeadRefForcePushedEvent { beforeCommit { history(first: %d) { nodes { %s } } } } } } }`,
			pull.number, pull.number, pull.heads, behindCommits, wholeShape.checksQuestion())
	}
	query.WriteString(" } }")
	return query.String()
}

// replacedSince is how many of the heads were replaced at or after since.
func (a pullAnswer) replacedSince(since time.Time) int {
	heads := 0
	for _, node := range a.Forced.Nodes {
		if !node.At.Before(since) {
			heads++
		}
	}
	return heads
}

// CheckRunsOfPulls asks for several pull requests in one query, and side by
// side. One that holds more than such a query reads is asked for again alone,
// and so are the commits behind the heads that force pushes replaced.
func (g *GitHub) CheckRunsOfPulls(ctx context.Context, numbers []int, name string, reach Reach, since time.Time) ([]PullChecks, error) {
	shape := headShape
	if reach == Whole {
		shape = wholeShape
	}
	var (
		mu     sync.Mutex
		read   []PullChecks
		failed []error
		deeper []int
		behind []replacedHeads
	)
	// follow notes the heads whose commits are still to be read.
	follow := func(pull *PullChecks, answer pullAnswer) {
		heads := answer.replacedSince(since)
		if reach != Whole || heads == 0 {
			return
		}
		pull.Older = pull.Older || heads > behindPerPull
		mu.Lock()
		defer mu.Unlock()
		behind = append(behind, replacedHeads{pull.Number, min(heads, behindPerPull)})
	}
	slots := make(chan struct{}, monthQueriesAtOnce)
	each := func(parts [][]int, ask func([]int) ([]PullChecks, error)) {
		var group sync.WaitGroup
		for _, part := range parts {
			group.Go(func() {
				slots <- struct{}{}
				defer func() { <-slots }()
				pulls, err := ask(part)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					failed = append(failed, err)
				}
				read = append(read, pulls...)
			})
		}
		group.Wait()
	}
	each(slices.Collect(slices.Chunk(numbers, shape.pulls)), func(part []int) ([]PullChecks, error) {
		answers, err := g.askPulls(ctx, shape, part, name)
		var pulls []PullChecks
		for number, answer := range answers {
			pull := g.pullChecks(number, answer)
			if pull.Short || reach == Whole && (answer.Commits.Page.More || answer.Forced.Page.More) {
				mu.Lock()
				deeper = append(deeper, number)
				mu.Unlock()
				continue
			}
			follow(&pull, answer)
			pulls = append(pulls, pull)
		}
		return pulls, err
	})
	slices.Sort(deeper)
	each(slices.Collect(slices.Chunk(deeper, 1)), func(part []int) ([]PullChecks, error) {
		pull, first, err := g.wholePull(ctx, part[0], name)
		if err != nil {
			return nil, err
		}
		follow(&pull, first)
		return []PullChecks{pull}, nil
	})
	if err := g.readBehind(ctx, behind, name, read); err != nil {
		failed = append(failed, err)
	}
	slices.SortFunc(read, func(a, b PullChecks) int { return slices.Index(numbers, a.Number) - slices.Index(numbers, b.Number) })
	return read, errors.Join(failed...)
}

// readBehind adds to the pull requests what the commits behind their replaced
// heads carry.
func (g *GitHub) readBehind(ctx context.Context, behind []replacedHeads, name string, read []PullChecks) error {
	slices.SortFunc(behind, func(a, b replacedHeads) int { return a.number - b.number })
	var parts [][]replacedHeads
	held := 0
	for _, pull := range behind {
		if len(parts) == 0 || held+pull.heads > behindPerQuery {
			parts, held = append(parts, nil), 0
		}
		parts[len(parts)-1], held = append(parts[len(parts)-1], pull), held+pull.heads
	}
	var (
		mu     sync.Mutex
		failed []error
		group  sync.WaitGroup
		found  = map[int]pullAnswer{}
		slots  = make(chan struct{}, monthQueriesAtOnce)
	)
	for _, part := range parts {
		group.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			variables, numbers := g.repositoryVariables(), make([]int, len(part))
			variables["check"] = name
			for index, pull := range part {
				numbers[index] = pull.number
			}
			answers, err := g.askOnce(ctx, behindQuestion(part), variables, numbers)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failed = append(failed, err)
			}
			maps.Copy(found, answers)
		})
	}
	group.Wait()
	for index := range read {
		answer, asked := found[read[index].Number]
		if !asked {
			continue
		}
		var commits []commitChecks
		for _, node := range answer.Forced.Nodes {
			if node.Before != nil {
				commits = append(commits, node.Before.History.Nodes...)
			}
		}
		g.addChecks(&read[index], commits, true)
	}
	return errors.Join(failed...)
}

// addChecks adds the commits' check runs that the pull request does not hold.
func (g *GitHub) addChecks(pull *PullChecks, commits []commitChecks, behind bool) {
	apps := []string{actionsApp, strings.TrimSuffix(g.ownLogin(), botSuffix)}
	seen := map[int64]bool{}
	for _, check := range pull.Checks {
		seen[check.ID] = true
	}
	for _, commit := range commits {
		checks, whole := commit.read(apps)
		pull.Short = pull.Short || !whole
		for _, check := range checks {
			if !seen[check.ID] {
				seen[check.ID], check.Behind = true, behind
				pull.Checks = append(pull.Checks, check)
			}
		}
	}
}

// pullChecks reads one answer. A commit that GitHub no longer holds can have
// carried a check run too.
func (g *GitHub) pullChecks(number int, answer pullAnswer) PullChecks {
	pull := PullChecks{Number: number, Fork: answer.Fork}
	var commits []commitChecks
	for _, node := range answer.Commits.Nodes {
		commits = append(commits, node.Commit)
	}
	for _, node := range answer.Forced.Nodes {
		if node.Before == nil {
			pull.Older = true
			continue
		}
		commits = append(commits, *node.Before)
	}
	g.addChecks(&pull, commits, false)
	return pull
}

// wholePull reads one pull request alone, its commits page by page, and gives
// the first answer, which holds its force pushes.
func (g *GitHub) wholePull(ctx context.Context, number int, name string) (PullChecks, pullAnswer, error) {
	var (
		whole  PullChecks
		first  pullAnswer
		before string
	)
	for page := 1; ; page++ {
		variables := g.repositoryVariables()
		variables["check"] = name
		if before != "" {
			variables["before"] = before
		}
		answers, err := g.askOnce(ctx, deepShape.question([]int{number}, before != ""), variables, []int{number})
		if err != nil {
			return PullChecks{}, pullAnswer{}, err
		}
		answer := answers[number]
		pull := g.pullChecks(number, answer)
		if page == 1 {
			whole, first = pull, answer
			whole.Older = whole.Older || answer.Forced.Page.More
		} else {
			whole.Checks = append(whole.Checks, pull.Checks...)
			whole.Short = whole.Short || pull.Short
		}
		if !answer.Commits.Page.More {
			return whole, first, nil
		}
		if page == deepPages || answer.Commits.Page.Start == "" {
			whole.Older = true
			return whole, first, nil
		}
		before = answer.Commits.Page.Start
	}
}

// askPulls asks for the pull requests in one query, and in two halves when the
// answer is too long or too late for one. GitHub's refusal for the hour is not
// asked again.
func (g *GitHub) askPulls(ctx context.Context, shape monthShape, numbers []int, name string) (map[int]pullAnswer, error) {
	variables := g.repositoryVariables()
	variables["check"] = name
	answers, err := g.askOnce(ctx, shape.question(numbers, false), variables, numbers)
	if err == nil || len(numbers) == 1 || ctx.Err() != nil || errors.Is(err, errRateLimited) || refused(err) {
		return answers, err
	}
	answers = map[int]pullAnswer{}
	var failed []error
	for part := range slices.Chunk(numbers, (len(numbers)+1)/2) {
		half, err := g.askPulls(ctx, shape, part, name)
		for number, answer := range half {
			answers[number] = answer
		}
		if err != nil {
			failed = append(failed, err)
		}
	}
	return answers, errors.Join(failed...)
}

// refused reports an answer that a smaller question does not change.
func refused(err error) bool {
	var status *StatusError
	return errors.As(err, &status) && status.Status < 500
}

func (g *GitHub) askOnce(ctx context.Context, query string, variables map[string]any, numbers []int) (map[int]pullAnswer, error) {
	var answer struct {
		Data struct {
			Repository map[string]*pullAnswer `json:"repository"`
		} `json:"data"`
		Errors []graphFault `json:"errors"`
	}
	if err := g.graphQL(ctx, map[string]any{"query": query, "variables": variables}, &answer); err != nil {
		return nil, err
	}
	answers := map[int]pullAnswer{}
	for _, number := range numbers {
		pull := answer.Data.Repository["p"+strconv.Itoa(number)]
		if pull == nil {
			return nil, faulted(answer.Errors, fmt.Sprintf("scm: GitHub's GraphQL API answered no pull request %d", number))
		}
		answers[number] = *pull
	}
	return answers, nil
}
