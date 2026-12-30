package revert

import (
	"context"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/scm"
)

const (
	// Max is the most pull requests one pull request states it reverted.
	Max = 20
	// maxNamed bounds the numbers, and maxCommits the commits, that are asked
	// about for one pull request. A pull request holds 250 commits at most in
	// GitHub's list.
	maxNamed   = 100
	maxCommits = 250
)

// The places a revert is stated in, in the integration contract's words.
const (
	InDescription = "description"
	InCommit      = "commit"
)

// Host is what is asked of the host of a repository.
type Host interface {
	// MergedPull reads a pull request by its number, and reports whether
	// there is one and it merged.
	MergedPull(ctx context.Context, number int) (scm.MergedPull, bool, error)
	// PullsWith lists the merged pull requests a commit belongs to.
	PullsWith(ctx context.Context, sha string) ([]scm.MergedPull, error)
	// Messages are the messages of a merged pull request's commits.
	Messages(ctx context.Context, pull scm.ChangedPull) ([]string, error)
}

// CodeHost is a host that also lists the commits and the files of a pull
// request. On one that does not, PullsWith lists only the pull requests that
// merged as the commit, whole, and no check of the files is made.
type CodeHost interface {
	PullCommitAuthors(ctx context.Context, number int) (commits []scm.PullCommit, capped bool, err error)
	PullFiles(ctx context.Context, number int) ([]scm.PullFile, error)
}

// Reader reads the reverts of one repository's pull requests.
type Reader struct {
	host Host
	// code is nil on a host that lists neither commits nor files.
	code CodeHost
	// repository is the path of the repository on its host.
	repository string
	gitLab     bool
	asked      int
}

// NewReader reads repository, written host and path, by host.
func NewReader(host Host, repository string, gitLab bool) *Reader {
	_, path, _ := strings.Cut(repository, "/")
	code, _ := host.(CodeHost)
	return &Reader{host: host, code: code, repository: path, gitLab: gitLab}
}

// Asked is how many questions went to the host so far.
func (r *Reader) Asked() int { return r.asked }

// Revert is a merged pull request that another one says it reverted.
type Revert struct {
	PullRequest int
	StatedIn    string
}

// Left is a pull request that is named and not stated as reverted, because
// Part of its Of commits are named, or with Files because Part of its Of files
// are changed.
type Left struct {
	PullRequest, Part, Of int
	Files                 bool
}

// Found is what one pull request says it reverted, the highest number first.
// Over counts the ones past Max.
type Found struct {
	Reverts []Revert
	// Pulls are the pull requests of Reverts, in its order, as the host
	// answered them.
	Pulls []scm.MergedPull
	Left  []Left
	Over  int
}

// named is a merged pull request that a text names: by its number, or by
// those of its commits.
type named struct {
	pull     scm.MergedPull
	byNumber bool
	commits  []string
}

// Of reads what the pull request by says it reverts. One that has not merged
// is read as if it merged at by.MergedAt. A sign is taken
// from its description, or, where that has none and the title opens with
// git's word, from the messages of its commits. Three checks follow, and each
// can only take a revert away: the sign leads to the whole of a merged pull
// request, that one merged first, and by changes at least half of its files.
func (r *Reader) Of(ctx context.Context, by scm.ChangedPull) (Found, error) {
	read, statedIn, err := r.signs(ctx, by)
	if err != nil {
		return Found{}, err
	}
	candidates, err := r.lead(ctx, by, read)
	if err != nil {
		return Found{}, err
	}
	var found Found
	var files map[string]bool
	for index, candidate := range candidates {
		if len(found.Reverts) == Max {
			found.Over = len(candidates) - index
			break
		}
		left, err := r.partOf(ctx, candidate)
		if err == nil && left == nil && r.code != nil {
			if files == nil {
				files, err = r.names(ctx, by.Number)
			}
			if err == nil {
				left, err = r.fewFiles(ctx, candidate.pull.Number, files)
			}
		}
		if err != nil {
			return Found{}, err
		}
		if left != nil {
			found.Left = append(found.Left, *left)
			continue
		}
		found.Reverts = append(found.Reverts, Revert{PullRequest: candidate.pull.Number, StatedIn: statedIn})
		found.Pulls = append(found.Pulls, candidate.pull)
	}
	return found, nil
}

// States says whether a merged pull request names one that it reverts, by the
// signs Of starts from and none of its checks.
func (r *Reader) States(ctx context.Context, pull scm.MergedPull) (bool, error) {
	read, _, err := r.signs(ctx, scm.ChangedPull{Number: pull.Number, Title: pull.Title, Body: pull.Body, MergeCommitSHA: pull.MergeCommitSHA})
	return !read.empty(), err
}

// signs reads what the pull request names, and the place that names it. The
// host is asked only where the title opens with git's word and the description
// names nothing.
func (r *Reader) signs(ctx context.Context, by scm.ChangedPull) (signs, string, error) {
	read := described(by.Body, r.repository, r.gitLab)
	if !read.empty() || !titled(by.Title) {
		return read, InDescription, nil
	}
	r.asked++
	messages, err := r.host.Messages(ctx, by)
	if err != nil {
		return signs{}, "", err
	}
	for _, message := range messages {
		read.add(written(message, r.repository, r.gitLab))
	}
	return read, InCommit, nil
}

// lead asks the host which pull requests the signs lead to, and keeps those
// that merged before by, the highest number first.
func (r *Reader) lead(ctx context.Context, by scm.ChangedPull, read signs) ([]*named, error) {
	var candidates []*named
	keep := func(pull scm.MergedPull) *named {
		if pull.Number == by.Number || !pull.MergedAt.Before(by.MergedAt) {
			return nil
		}
		for _, held := range candidates {
			if held.pull.Number == pull.Number {
				return held
			}
		}
		candidates = append(candidates, &named{pull: pull})
		return candidates[len(candidates)-1]
	}
	slices.SortFunc(read.numbers, func(a, b int) int { return b - a })
	for _, number := range read.numbers[:min(len(read.numbers), maxNamed)] {
		r.asked++
		pull, merged, err := r.host.MergedPull(ctx, number)
		if err != nil {
			return nil, err
		}
		if merged {
			if held := keep(pull); held != nil {
				held.byNumber = true
			}
		}
	}
	for _, commit := range read.commits[:min(len(read.commits), maxCommits)] {
		r.asked++
		pulls, err := r.host.PullsWith(ctx, commit)
		if err != nil {
			return nil, err
		}
		for _, pull := range pulls {
			if held := keep(pull); held != nil {
				held.commits = append(held.commits, commit)
			}
		}
	}
	slices.SortFunc(candidates, func(a, b *named) int { return b.pull.Number - a.pull.Number })
	return candidates, nil
}

// partOf returns how much of the pull request is named where that is not the
// whole of it. One is whole when it is named by its number, by the one commit
// it merged as, or by as many commits as it has, merges of its base aside. A
// merge by rebase lands each commit anew and names the last alone, so where
// another landed commit is named beside it, the commits are counted.
func (r *Reader) partOf(ctx context.Context, candidate *named) (*Left, error) {
	asOne := slices.Contains(candidate.commits, candidate.pull.MergeCommitSHA)
	if candidate.byNumber || asOne && len(candidate.commits) == 1 || r.code == nil {
		return nil, nil
	}
	r.asked++
	commits, _, err := r.code.PullCommitAuthors(ctx, candidate.pull.Number)
	if err != nil {
		return nil, err
	}
	own, held := 0, false
	for _, commit := range commits {
		if !commit.Merge {
			own++
		}
		held = held || slices.Contains(candidate.commits, commit.SHA) && commit.SHA != candidate.pull.MergeCommitSHA
	}
	if asOne && held || len(candidate.commits) >= own {
		return nil, nil
	}
	return &Left{PullRequest: candidate.pull.Number, Part: len(candidate.commits), Of: own}, nil
}

// fewFiles returns how many of the pull request's files are among changed
// where that is less than half of them.
func (r *Reader) fewFiles(ctx context.Context, number int, changed map[string]bool) (*Left, error) {
	r.asked++
	files, err := r.code.PullFiles(ctx, number)
	if err != nil {
		return nil, err
	}
	among := 0
	for _, file := range files {
		if changed[file.Name] || changed[file.Previous] {
			among++
		}
	}
	if 2*among >= len(files) {
		return nil, nil
	}
	return &Left{PullRequest: number, Part: among, Of: len(files), Files: true}, nil
}

// names are the files the pull request changed, each renamed one by both of
// its names.
func (r *Reader) names(ctx context.Context, number int) (map[string]bool, error) {
	r.asked++
	files, err := r.code.PullFiles(ctx, number)
	names := map[string]bool{}
	for _, file := range files {
		names[file.Name] = true
		if file.Previous != "" {
			names[file.Previous] = true
		}
	}
	return names, err
}
