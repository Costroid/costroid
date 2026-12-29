package scmtest

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// monthRequest is a GraphQL query of the month's reader.
type monthRequest struct {
	Query     string `json:"query"`
	Variables struct {
		Owner  string `json:"owner"`
		Name   string `json:"name"`
		Check  string `json:"check"`
		First  int    `json:"first"`
		After  string `json:"after"`
		Before string `json:"before"`
	} `json:"variables"`
}

var (
	askedPulls   = regexp.MustCompile(`p([0-9]+): pullRequest\(number: ([0-9]+)\)`)
	askedCommits = regexp.MustCompile(`commits\(last: ([0-9]+)`)
	askedForced  = regexp.MustCompile(`timelineItems\(itemTypes: \[HEAD_REF_FORCE_PUSHED_EVENT\], last: ([0-9]+)\)`)
	askedBehind  = regexp.MustCompile(`history\(first: ([0-9]+)\)`)
	askedSuites  = regexp.MustCompile(`checkSuites\(first: ([0-9]+)`)
	askedRuns    = regexp.MustCompile(`checkRuns\(first: ([0-9]+)`)
)

// asked is the number a query states where pattern finds it, 0 where it does
// not.
func asked(pattern *regexp.Regexp, query string) int {
	found := pattern.FindStringSubmatch(query)
	if found == nil {
		return 0
	}
	number, _ := strconv.Atoi(found[1])
	return number
}

// answerUpdatedPulls lists the pull requests, the latest change first, from the
// one after the cursor on.
func (s *Stub) answerUpdatedPulls(w http.ResponseWriter, request monthRequest) {
	pulls := slices.Clone(s.Pulls)
	slices.SortStableFunc(pulls, func(a, b Pull) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	from, _ := strconv.Atoi(request.Variables.After)
	until := min(from+request.Variables.First, len(pulls))
	nodes := []map[string]any{}
	for _, pull := range pulls[min(from, until):until] {
		nodes = append(nodes, map[string]any{"number": pull.Number, "updatedAt": pull.UpdatedAt.UTC().Format(time.RFC3339)})
	}
	s.answer(w, map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequests": map[string]any{
		"pageInfo": map[string]any{"endCursor": strconv.Itoa(until), "hasNextPage": until < len(pulls)}, "nodes": nodes,
	}}}})
	s.pullLists++
	if s.PullsAnswered != nil {
		s.PullsAnswered(s, s.pullLists)
	}
}

// answerPullChecks answers each pull request a query names: its last commits
// and the heads that force pushes replaced, each with its check runs. One the
// repository does not hold is null, beside an error.
func (s *Stub) answerPullChecks(w http.ResponseWriter, request monthRequest) {
	if s.PullsRefused != nil && s.PullsRefused(len(askedPulls.FindAllString(request.Query, -1))) {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	repository := map[string]any{}
	var faults []map[string]string
	for _, named := range askedPulls.FindAllStringSubmatch(request.Query, -1) {
		number, _ := strconv.Atoi(named[2])
		at := slices.IndexFunc(s.Pulls, func(pull Pull) bool { return pull.Number == number })
		if at < 0 {
			repository["p"+named[1]], faults = nil, append(faults, map[string]string{"type": "NOT_FOUND"})
			continue
		}
		repository["p"+named[1]] = s.pullChecks(s.Pulls[at], request)
	}
	answer := map[string]any{"data": map[string]any{"repository": repository}}
	if len(faults) > 0 {
		answer["errors"] = faults
	}
	s.answer(w, answer)
}

func (s *Stub) pullChecks(pull Pull, request monthRequest) map[string]any {
	commits := pull.Commits
	if len(commits) == 0 && pull.HeadSHA != "" {
		commits = []string{pull.HeadSHA}
	}
	until := len(commits)
	if request.Variables.Before != "" {
		until, _ = strconv.Atoi(request.Variables.Before)
	}
	from := max(0, until-asked(askedCommits, request.Query))
	nodes := []map[string]any{}
	for _, sha := range commits[from:until] {
		nodes = append(nodes, map[string]any{"commit": s.commitChecks(sha, request)})
	}
	answer := map[string]any{
		"isCrossRepository": pull.HeadRepository != request.Variables.Owner+"/"+request.Variables.Name,
		"commits": map[string]any{
			"totalCount": len(commits), "pageInfo": map[string]any{"startCursor": strconv.Itoa(from), "hasPreviousPage": from > 0}, "nodes": nodes,
		},
	}
	if most := asked(askedForced, request.Query); most > 0 {
		forced := []map[string]any{}
		if pull.ReplacedGone {
			forced = append(forced, map[string]any{"beforeCommit": nil})
		}
		depth := asked(askedBehind, request.Query)
		for _, replaced := range pull.Replaced {
			before := s.commitChecks(replaced[len(replaced)-1], request)
			if depth > 0 {
				history := []map[string]any{}
				for _, sha := range slices.Backward(replaced[max(0, len(replaced)-depth):]) {
					history = append(history, s.commitChecks(sha, request))
				}
				before = map[string]any{"history": map[string]any{"nodes": history}}
			}
			forced = append(forced, map[string]any{"createdAt": pull.UpdatedAt.UTC().Format(time.RFC3339), "beforeCommit": before})
		}
		first := max(0, len(forced)-most)
		if depth > 0 {
			most = asked(regexp.MustCompile(fmt.Sprintf(`p%d: pullRequest\(number: %d\) \{ timelineItems\(itemTypes: \[HEAD_REF_FORCE_PUSHED_EVENT\], last: ([0-9]+)`, pull.Number, pull.Number)), request.Query)
			first = max(0, len(forced)-most)
		}
		answer["timelineItems"] = map[string]any{"pageInfo": map[string]bool{"hasPreviousPage": first > 0 || pull.ReplacedMore}, "nodes": forced[first:]}
	}
	return answer
}

// commitChecks answers a commit's check suites as GitHub does under a filter
// on the check's name: one App's check runs are in one suite, and the suite is
// listed once for each of them.
func (s *Stub) commitChecks(sha string, request monthRequest) map[string]any {
	most := asked(askedRuns, request.Query)
	suites := []map[string]any{}
	of := map[string][]map[string]any{}
	total := 0
	for _, check := range s.Checks {
		if check.HeadSHA != sha || check.Name != request.Variables.Check {
			continue
		}
		status := "COMPLETED"
		if check.Running {
			status = "IN_PROGRESS"
		}
		total++
		of[check.App] = append(of[check.App], map[string]any{"databaseId": check.ID, "status": status, "startedAt": check.StartedAt.UTC().Format(time.RFC3339), "text": check.Text})
	}
	for app, runs := range of {
		for range runs {
			suites = append(suites, map[string]any{
				"id": "CS_" + sha + app, "app": map[string]string{"slug": app},
				"checkRuns": map[string]any{"totalCount": len(runs), "nodes": runs[:min(most, len(runs))]},
			})
		}
	}
	slices.SortFunc(suites, func(a, b map[string]any) int { return strings.Compare(a["id"].(string), b["id"].(string)) })
	return map[string]any{"checkSuites": map[string]any{"totalCount": total, "nodes": suites[:min(asked(askedSuites, request.Query), len(suites))]}}
}
