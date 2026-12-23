package focusfile

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/focus"
)

// The outcomes of a plan that was read and priced no part, as
// integration/v0.16 names them.
const (
	// NoCostChange is a plan that holds nothing with a cost, before the change
	// or after it, or that changes nothing.
	NoCostChange = "no_cost_change"
	// NoPrice is a plan that may hold something with a cost, and no part of
	// which has a known price.
	NoPrice = "no_price"
)

// The SkuMeter of the one row, at zero, of an estimate that prices no part: a
// plan whose resources cost nothing by themselves, and one whose resources
// cost only what their use adds.
const (
	MeterNoCharge = "no charge of its own"
	MeterByUse    = "fixed monthly charge"
)

// PricesNothing says that a row is the one at zero of an estimate that prices
// no part, and which outcome its plan has.
func PricesNothing(meter, skuID string) (string, bool) {
	switch {
	case skuID != notStated:
	case meter == MeterNoCharge:
		return NoCostChange, true
	case meter == MeterByUse:
		return NoPrice, true
	}
	return "", false
}

// MaxOutcomes bounds the projects a statement names.
const MaxOutcomes = 100

// PlanOutcome is what the plan of one project came to, nil for a project no one
// named.
type PlanOutcome struct {
	Project *string `json:"project"`
	Outcome string  `json:"outcome"`
}

// Statement says that at a commit of a pull request the plan of each project it
// names was read and priced no part. It is the document that
// PUT /estimates/{estimate_id} of integration/v0.16 takes, and holds no amount.
type Statement struct {
	Repository  string `json:"repo"`
	PullRequest int64  `json:"pull_request"`
	Commit      string `json:"commit_sha"`
	// PlannedAt is the instant the first of the estimates began, before it
	// read a plan.
	PlannedAt string        `json:"planned_at"`
	Outcomes  []PlanOutcome `json:"outcomes"`
}

// Of is the statement with the project whose plan has the outcome, empty when
// no one named it.
func (s Statement) Of(project, outcome string) *Statement {
	stated := PlanOutcome{Outcome: outcome}
	if project != "" {
		stated.Project = &project
	}
	s.Outcomes = []PlanOutcome{stated}
	return &s
}

// The forms of integration/v0.16.
var (
	statedRepository = regexp.MustCompile(`^[a-z0-9.-]+(/[a-z0-9._~%-]+){1,8}$`)
	statedCommit     = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
)

const (
	maxStatedRepository  = 256
	maxStatedPullRequest = 1<<53 - 1
)

func (s Statement) check() error {
	_, planned := time.Parse(focus.InstantLayout, s.PlannedAt)
	if len(s.Repository) > maxStatedRepository || !statedRepository.MatchString(s.Repository) || s.PullRequest < 1 || s.PullRequest > maxStatedPullRequest ||
		!statedCommit.MatchString(s.Commit) || planned != nil || len(s.Outcomes) == 0 || len(s.Outcomes) > MaxOutcomes {
		return errors.New("the statement of the plans that priced nothing is not in its one form")
	}
	for n, stated := range s.Outcomes {
		if stated.Project != nil && !IsProjectName(*stated.Project) || stated.Outcome != NoCostChange && stated.Outcome != NoPrice ||
			slices.ContainsFunc(s.Outcomes[:n], func(earlier PlanOutcome) bool { return earlier.name() == stated.name() }) {
			return errors.New("a plan's outcome is not in its one form")
		}
	}
	return nil
}

// name is the project's name, empty for one no one named.
func (o PlanOutcome) name() string {
	if o.Project == nil {
		return ""
	}
	return *o.Project
}

// Without is the statement without the projects that priced holds, and nil
// when it then names none. A project no one named goes when any project is
// priced or stated beside it, because what it is of is then not known.
func (s *Statement) Without(priced map[string]bool) *Statement {
	if s == nil {
		return nil
	}
	left := *s
	named := slices.ContainsFunc(s.Outcomes, func(o PlanOutcome) bool { return o.Project != nil })
	left.Outcomes = slices.DeleteFunc(slices.Clone(s.Outcomes), func(o PlanOutcome) bool {
		return priced[o.name()] || o.Project == nil && (named || len(priced) > 0)
	})
	if len(left.Outcomes) == 0 {
		return nil
	}
	return &left
}

// statementWith is the one statement of two notes of the same rows file. A
// later estimate of a project takes the place of an earlier one, also when it
// failed. Two plans no one named cannot be told apart, so of their outcomes
// the one that says less stands. Statements of two commits are never joined:
// the later stands.
func (u EstimateNote) statementWith(later EstimateNote) *Statement {
	if u.Statement == nil || later.Statement != nil && !u.Statement.sameCommit(*later.Statement) {
		return later.Statement
	}
	both := *u.Statement
	both.Outcomes = slices.DeleteFunc(slices.Clone(both.Outcomes), func(o PlanOutcome) bool {
		if later.Failed() && len(later.Projects) == 0 {
			return o.Project == nil
		}
		return slices.ContainsFunc(later.Projects, func(p MissingProject) bool { return p.Project == o.name() })
	})
	if later.Statement != nil {
		both.PlannedAt = min(both.PlannedAt, later.Statement.PlannedAt)
		for _, stated := range later.Statement.Outcomes {
			n := slices.IndexFunc(both.Outcomes, func(o PlanOutcome) bool { return o.name() == stated.name() })
			switch {
			case n < 0:
				both.Outcomes = append(both.Outcomes, stated)
			case stated.Project != nil || stated.Outcome == NoPrice:
				both.Outcomes[n] = stated
			}
		}
	}
	if len(both.Outcomes) == 0 {
		return nil
	}
	slices.SortStableFunc(both.Outcomes, func(a, b PlanOutcome) int { return strings.Compare(a.name(), b.name()) })
	both.Outcomes = both.Outcomes[:min(len(both.Outcomes), MaxOutcomes)]
	return &both
}

func (s Statement) sameCommit(other Statement) bool {
	return s.Repository == other.Repository && s.PullRequest == other.PullRequest && s.Commit == other.Commit
}
