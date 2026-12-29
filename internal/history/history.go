// Package history reads the result objects earlier reports posted on a pull
// request's commits, and adds their figures up with this run's.
package history

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm"
)

const (
	// maxText bounds the check run text read. A result object is a few
	// kilobytes.
	maxText = 1 << 20
	// parallel bounds the commits read at once.
	parallel = 5
	fence    = "```json\n"
	fenceEnd = "\n```"
)

// schemas are the result objects this release adds up: those that carry
// every figure with its amount in the check run.
var schemas = append([]string{"costroid.result/0.3", "costroid.result/0.4", "costroid.result/0.5"}, digestSchemas...)

// digestSchemas are the result objects that state the digest of their rows:
// 0.6 to 0.8, and every version this release posts, so a check run this
// release posts is always one it adds up again. result/0.15 is none of them:
// its figures are a recording's, which no job posts and no total or baseline
// takes. A result/0.16 or 0.17 object that states rows_origin is a
// recording's too, and Parse refuses it.
var digestSchemas = append([]string{"costroid.result/0.6", "costroid.result/0.7", "costroid.result/0.8"}, comment.PostedSchemas()...)

// usd is the one currency the policy's pull request budget is held in.
const usd = "USD"

var digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Report is one result object: an earlier run's, read from its check run, or
// this run's own.
type Report struct {
	// CheckRun is the check run that carried the object, 0 for this run's own.
	CheckRun int64
	Block    comment.Block
	// RowsSHA256 is the digest of the rows the object reports, empty when it
	// states none. Only a result/v0.6 or later object states one.
	RowsSHA256 string
}

// Totals is a pull request's reports added up twice: as the comment states
// them, and as the policy's pull request budget reads them.
type Totals struct {
	// Lifetime is every report, this run's included, per currency and basis.
	Lifetime comment.Lifetime
	// Earlier is the reports before this run's, in USD over every basis.
	Earlier policy.Lifetime
}

// Parse reads one result object. An object in a schema this release does not
// add up, with its amounts withheld or a figure left out, or with a figure
// comment.FigureCost refuses, is refused whole: a total without it would read
// as a smaller cost.
//
// The digest of the rows is read from a result/v0.6 or later object only. An
// older object states none, so it counts once per check run. The agent's own
// figure in a result/v0.7 or later object is never added, even in USD: it is
// the agent's claim, not Costroid's. Nor is an estimate in a result/v0.10
// object: it is not an agent's spend. An object of a recording's rows, which
// states rows_origin, is refused whole.
func Parse(object []byte) (Report, error) {
	var block comment.Block
	if err := json.Unmarshal(object, &block); err != nil {
		return Report{}, fmt.Errorf("history: result object: %w", err)
	}
	switch {
	case !slices.Contains(schemas, block.Schema):
		return Report{}, fmt.Errorf("history: schema %q is not one this release adds up", string(comment.Clean(block.Schema)))
	case block.Amounts != "shown":
		return Report{}, errors.New("history: the result object withholds its amounts")
	case block.FiguresOmitted != 0:
		return Report{}, errors.New("history: the result object leaves figures out")
	case block.RowsOrigin != "":
		return Report{}, fmt.Errorf("history: the result object states rows_origin %q, so its figures are no run's of this pull request", string(comment.Clean(block.RowsOrigin)))
	case block.RowsSHA256 != nil && !digestPattern.MatchString(*block.RowsSHA256):
		return Report{}, errors.New("history: rows_sha256 is not a SHA-256 digest")
	}
	for _, figure := range block.Figures {
		if _, err := comment.FigureCost(figure); err != nil {
			return Report{}, fmt.Errorf("history: %w", err)
		}
	}
	report := Report{Block: block}
	if slices.Contains(digestSchemas, block.Schema) && block.RowsSHA256 != nil {
		report.RowsSHA256 = *block.RowsSHA256
	}
	return report, nil
}

// parseText reads the fenced object a check run's text carries.
func parseText(text string) (Report, error) {
	if len(text) > maxText {
		return Report{}, fmt.Errorf("history: the check run's text is longer than %d bytes", maxText)
	}
	object, fenced := strings.CutPrefix(text, fence)
	object, closed := strings.CutSuffix(object, fenceEnd)
	if !fenced || !closed {
		return Report{}, errors.New("history: the check run's text is not a fenced result object")
	}
	return Parse([]byte(object))
}

// CheckRunBlocks reads the result objects of the costroid check runs on one
// commit, every attempt included. unread counts the check runs whose object
// Parse refused. A report on a recorded run's rows is left out: no run of
// this pull request spent its figures.
func CheckRunBlocks(ctx context.Context, host scm.History, sha string) (reports []Report, unread int, err error) {
	checks, err := host.CheckRuns(ctx, sha, comment.CheckName)
	if err != nil {
		return nil, 0, err
	}
	reports, unread = checkReports(checks)
	return reports, unread, nil
}

// checkReports reads the result objects of check runs as CheckRunBlocks does.
func checkReports(checks []scm.ListedCheck) (reports []Report, unread int) {
	for _, check := range checks {
		report, err := parseText(check.Text)
		if err != nil {
			unread++
			continue
		}
		if report.Block.Recorded != nil {
			continue
		}
		report.CheckRun = check.ID
		reports = append(reports, report)
	}
	return reports, unread
}

// Posted is the result object of one check run as the check run carries it.
type Posted struct {
	CheckRun int64
	Block    comment.Block
	// Object is the object's text, byte for byte.
	Object string
}

// ErrNoCheck reports a commit that no costroid check run reports on yet.
var ErrNoCheck = errors.New("history: no costroid check run is on the commit yet")

// Newest reads the result object of the newest costroid check run on the
// commit, every attempt included. GitHub numbers check runs in the order it
// creates them. An object comment.ParseResult refuses is an error, and an
// older check run is never read in its place: it would report a run the
// newest check has replaced.
func Newest(ctx context.Context, host scm.History, sha string) (Posted, error) {
	checks, err := host.CheckRuns(ctx, sha, comment.CheckName)
	if err != nil {
		return Posted{}, fmt.Errorf("history: read the check runs on %s: %w", sha, err)
	}
	if len(checks) == 0 {
		return Posted{}, ErrNoCheck
	}
	newest := slices.MaxFunc(checks, func(a, b scm.ListedCheck) int { return cmp.Compare(a.ID, b.ID) })
	block, err := comment.ParseResult(newest.Text)
	if err != nil {
		return Posted{}, fmt.Errorf("history: check run %d: %w", newest.ID, err)
	}
	if block.HeadSHA != sha {
		return Posted{}, fmt.Errorf("history: check run %d reports commit %s, not %s", newest.ID, string(comment.Clean(block.HeadSHA)), sha)
	}
	object := strings.TrimSuffix(strings.TrimPrefix(newest.Text, fence), fenceEnd)
	return Posted{CheckRun: newest.ID, Block: block, Object: object}, nil
}

// Before reads what the reports on the commit before this one said that a run
// a person's words start keeps: the failure of the newest, the newest estimate of
// the infrastructure, and the newest word on what the change asks of its clusters. A commit with no check gives nothing. A
// newest check whose object cannot be read is an error, because nobody can say
// then whether it failed. An older one is passed over.
func Before(ctx context.Context, host scm.History, sha string) (comment.Earlier, error) {
	checks, err := host.CheckRuns(ctx, sha, comment.CheckName)
	if err != nil {
		return comment.Earlier{}, fmt.Errorf("history: read the check runs on %s: %w", sha, err)
	}
	checks = slices.SortedFunc(slices.Values(checks), func(a, b scm.ListedCheck) int { return cmp.Compare(b.ID, a.ID) })
	var before comment.Earlier
	blocks := map[int64]comment.Block{}
	newest, asked := int64(0), comment.Earlier{}
	for index, check := range checks {
		block, err := comment.ParseResult(check.Text)
		if err != nil && index == 0 {
			return comment.Earlier{}, fmt.Errorf("history: check run %d, the newest: %w: %w", check.ID, errUnread, err)
		}
		if err != nil || block.HeadSHA != sha || block.Recorded != nil {
			continue
		}
		blocks[check.ID] = block
		newest = max(newest, check.ID)
		if estimate, ok := block.Estimated(check.ID); ok && before.Estimated == 0 {
			before = estimate
		}
		if asked.Asked == 0 {
			asked.Clusters, asked.Asked = block.Asked(check.ID)
		}
	}
	before.Clusters, before.Asked = asked.Clusters, asked.Asked
	if before.Estimated != 0 {
		// The object that states the estimates first holds what they found.
		before.ActsOn = blocks[before.Estimated].ActsOn()
	}
	if posted, ok := blocks[newest]; ok {
		before.Judged = posted.Earlier == nil || posted.Earlier.FailedHeadSHA == ""
	}
	failed, rules := blocks[newest].Failure(newest)
	if taken := blocks[newest].Earlier; taken != nil && failed == newest {
		// A limit that the estimates broke failed the check they are of first.
		if first, same := blocks[taken.EstimatesCheckRunID].Failure(taken.EstimatesCheckRunID); first != 0 && slices.Equal(same, rules) {
			failed = first
		}
	}
	if held, ok := blocks[failed]; ok && failed != newest {
		// The newest keeps the failure of one before it, which says of what.
		_, rules = held.Failure(failed)
	}
	before.Failed, before.FailedRules = failed, rules
	return before, nil
}

// Standing reads the failures that earlier reports on the commit posted and no
// later one cleared, the newest first, for a report that no person's words
// started. A check run is the last word on a commit, so a report that says
// nothing of an earlier failure would hide it. run is the CI run that asks: only
// a later attempt of the run that failed can clear its failure. A check run
// whose object cannot be read is passed over.
func Standing(ctx context.Context, host scm.History, sha string, run *comment.BlockCIRun) ([]comment.Failed, error) {
	checks, err := host.CheckRuns(ctx, sha, comment.CheckName)
	if err != nil {
		return nil, fmt.Errorf("history: read the check runs on %s: %w", sha, err)
	}
	checks = slices.SortedFunc(slices.Values(checks), func(a, b scm.ListedCheck) int { return cmp.Compare(b.ID, a.ID) })
	var standing []comment.Failed
	var later []comment.Block
	for _, check := range checks {
		block, err := comment.ParseResult(check.Text)
		if err != nil || block.HeadSHA != sha || block.Recorded != nil {
			continue
		}
		if failed, rules := block.Failure(check.ID); failed == check.ID {
			cleared := slices.ContainsFunc(later, func(after comment.Block) bool {
				return after.CIRun.Repeats(block.CIRun) && comment.Judges(after.Policy, rules)
			})
			if !cleared {
				standing = append(standing, comment.Failed{Check: failed, Rules: rules, Repeated: run.Repeats(block.CIRun)})
			}
		}
		later = append(later, block)
	}
	return standing, nil
}

// errUnread marks a newest check run whose object cannot be read.
var errUnread = errors.New("its object cannot be read")

// replacedCommits are the commits that force pushes took out of the pull
// request, none on a host that does not say.
func replacedCommits(ctx context.Context, host scm.History, number int) (commits []string, capped bool, err error) {
	replaced, ok := host.(scm.Replaced)
	if !ok {
		return nil, false, nil
	}
	return replaced.ReplacedCommits(ctx, number)
}

// inOrder lists the commits the pull request holds and those a force push
// replaced, the oldest first: what both hold, then what was replaced, then what
// came after.
func inOrder(commits, replaced []string) []string {
	var kept, gone, added []string
	for _, sha := range commits {
		if slices.Contains(replaced, sha) {
			kept = append(kept, sha)
		} else {
			added = append(added, sha)
		}
	}
	for _, sha := range replaced {
		if !slices.Contains(commits, sha) {
			gone = append(gone, sha)
		}
	}
	return slices.Concat(kept, gone, added)
}

// LastEstimate reads the newest infrastructure estimate that a report gave a
// commit of the pull request other than head, one that a force push replaced
// included, and nil when head has one of its
// own or no commit has. A commit whose newest check cannot be read is passed
// over, so an older failure stands and is never lost.
func LastEstimate(ctx context.Context, host scm.History, number int, head string) (*comment.LastEstimate, error) {
	commits, _, err := host.PullCommits(ctx, number)
	if err != nil {
		return nil, err
	}
	replaced, _, err := replacedCommits(ctx, host, number)
	if err != nil {
		return nil, err
	}
	commits = inOrder(commits, replaced)
	judged := false
	commits = append(slices.DeleteFunc(slices.Clone(commits), func(sha string) bool { return sha == head }), head)
	for _, sha := range slices.Backward(commits) {
		found, err := Before(ctx, host, sha)
		switch {
		case errors.Is(err, errUnread):
		case err != nil:
			return nil, err
		case sha == head && found.Estimated != 0:
			return nil, nil
		case sha == head:
			judged = found.Judged
		case found.Estimated != 0:
			found.Judged = judged
			return &comment.LastEstimate{Commit: sha, Earlier: found}, nil
		}
	}
	return nil, nil
}

// Read adds up the reports on every commit of the pull request, on those that a
// force push took out of it, and own, this run's report, whose check run is not
// posted yet. The head is read even when the host's list of commits leaves it
// out. A replaced commit that cannot be read leaves the total short, which it
// says.
func Read(ctx context.Context, host scm.History, number int, head string, own Report) (Totals, error) {
	commits, capped, err := host.PullCommits(ctx, number)
	if err != nil {
		return Totals{}, err
	}
	if !slices.Contains(commits, head) {
		commits = append(commits, head)
	}
	before := make(chan replacedRead, 1)
	go func() { before <- readReplaced(ctx, host, number, commits) }()
	reports, unread, err := readCommits(ctx, host, commits)
	if err != nil {
		return Totals{}, err
	}
	replaced := <-before
	reports, unread = append(replaced.reports, reports...), unread+replaced.unread
	figures, err := Total(append(reports, own))
	if err != nil {
		return Totals{}, err
	}
	earlier, err := Earlier(reports, own)
	if err != nil {
		return Totals{}, err
	}
	return Totals{Lifetime: comment.Lifetime{Figures: figures, Capped: capped, Unread: unread, ReplacedShort: replaced.short}, Earlier: earlier}, nil
}

// replacedTimeout bounds the reading of the commits that force pushes took out,
// so the ones the pull request holds are added up whatever the others do.
const replacedTimeout = 4 * time.Second

// replacedRead is what the reports on the commits that force pushes took out
// say. short says that some of them can be missing.
type replacedRead struct {
	reports []Report
	unread  int
	short   bool
}

// readReplaced reads the reports on the commits that force pushes took out of
// the pull request, but for those among held.
func readReplaced(ctx context.Context, host scm.History, number int, held []string) replacedRead {
	ctx, cancel := context.WithTimeout(ctx, replacedTimeout)
	defer cancel()
	commits, short, err := replacedCommits(ctx, host, number)
	if err != nil {
		return replacedRead{short: true}
	}
	commits = slices.DeleteFunc(slices.Clone(commits), func(sha string) bool { return slices.Contains(held, sha) })
	var lost atomic.Bool
	reports, unread, _ := readEach(ctx, commits, func(ctx context.Context, sha string) ([]Report, int, error) {
		reports, unread, err := CheckRunBlocks(ctx, host, sha)
		if err != nil {
			lost.Store(true)
		}
		return reports, unread, nil
	})
	return replacedRead{reports: reports, unread: unread, short: short || lost.Load()}
}

// Earlier adds up the reports before own, this run's, in USD over every
// basis, as the policy's pull request budget reads them. A report with own's
// digest is this run's rows reported again, so it is left out, and a repeated
// digest counts once. A report without a digest beside another report's
// figures may count the same rows twice, and the total says so. A check run
// is never more than a claim, so the total is unverified.
func Earlier(reports []Report, own Report) (policy.Lifetime, error) {
	earlier := policy.Lifetime{Trust: policy.Unverified}
	seen := map[string]bool{}
	if own.RowsSHA256 != "" {
		seen[own.RowsSHA256] = true
	}
	for _, report := range reports {
		if report.RowsSHA256 != "" {
			if seen[report.RowsSHA256] {
				continue
			}
			seen[report.RowsSHA256] = true
		}
		if len(report.Block.Figures) > 0 && (report.RowsSHA256 == "" || own.RowsSHA256 == "") {
			earlier.MayRepeat = true
		}
		for _, figure := range report.Block.Figures {
			cost, err := comment.FigureCost(figure)
			if err != nil {
				return policy.Lifetime{}, fmt.Errorf("history: %w", err)
			}
			if figure.Currency != usd {
				earlier.OtherCurrency = true
				continue
			}
			earlier.USD = earlier.USD.Add(cost)
		}
	}
	return earlier, nil
}

// readCommits reads the commits' check runs, parallel at a time, and keeps
// them in the commits' order. One commit that cannot be read fails the whole.
func readCommits(ctx context.Context, host scm.History, commits []string) ([]Report, int, error) {
	return readEach(ctx, commits, func(ctx context.Context, sha string) ([]Report, int, error) {
		return CheckRunBlocks(ctx, host, sha)
	})
}

// readEach reads each commit with read, parallel at a time, and keeps the
// reports in the commits' order. One commit that cannot be read fails the
// whole.
func readEach(ctx context.Context, commits []string, read func(context.Context, string) ([]Report, int, error)) ([]Report, int, error) {
	type commitRead struct {
		reports []Report
		unread  int
		err     error
	}
	reads := each(commits, func(sha string) commitRead {
		reports, unread, err := read(ctx, sha)
		return commitRead{reports, unread, err}
	})
	var reports []Report
	unread := 0
	for _, commit := range reads {
		if commit.err != nil {
			return nil, 0, commit.err
		}
		reports = append(reports, commit.reports...)
		unread += commit.unread
	}
	return reports, unread, nil
}

// each asks for each item's answer, parallel at a time, and keeps the answers in
// the items' order.
func each[Item, Answer any](items []Item, ask func(Item) Answer) []Answer {
	answers := make([]Answer, len(items))
	slots := make(chan struct{}, parallel)
	var group sync.WaitGroup
	for index, item := range items {
		group.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			answers[index] = ask(item)
		})
	}
	group.Wait()
	return answers
}

// Total adds the reports up per currency and basis. A report whose digest an
// earlier report stated is a repeat and is dropped. A report without a digest
// counts once per check run, and its figures say so.
func Total(reports []Report) ([]comment.LifetimeFigure, error) {
	type key struct{ currency, basis string }
	sums := map[key]*comment.LifetimeFigure{}
	seen := map[string]bool{}
	for _, report := range reports {
		if report.RowsSHA256 != "" {
			if seen[report.RowsSHA256] {
				continue
			}
			seen[report.RowsSHA256] = true
		}
		counted := map[key]bool{}
		for _, figure := range report.Block.Figures {
			cost, err := comment.FigureCost(figure)
			if err != nil {
				return nil, fmt.Errorf("history: %w", err)
			}
			at := key{figure.Currency, figure.CostBasis}
			sum, found := sums[at]
			if !found {
				sum = &comment.LifetimeFigure{Currency: at.currency, Basis: at.basis}
				sums[at] = sum
			}
			sum.Cost = sum.Cost.Add(cost)
			if !counted[at] {
				counted[at] = true
				sum.Reports++
				sum.Undigested = sum.Undigested || report.RowsSHA256 == ""
			}
		}
	}
	figures := make([]comment.LifetimeFigure, 0, len(sums))
	for _, sum := range sums {
		figures = append(figures, *sum)
	}
	slices.SortFunc(figures, func(a, b comment.LifetimeFigure) int {
		return cmp.Or(cmp.Compare(a.Currency, b.Currency), cmp.Compare(a.Basis, b.Basis))
	})
	return figures, nil
}
