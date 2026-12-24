package scm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Costroid/costroid/internal/vcs"
)

const (
	// maxForcePushes is how many of a pull request's force pushes are read, the
	// latest first.
	maxForcePushes = 30
	// maxReplacedCommits is how many commits of the heads they replaced are
	// listed, the latest first.
	maxReplacedCommits = 250
	// comparesAtOnce bounds the comparisons asked for at once.
	comparesAtOnce = 5
)

// forcePushQuery reads the head before each force push. The REST API's events
// name the head after it alone.
const forcePushQuery = `query($owner: String!, $name: String!, $number: Int!, $last: Int!) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { baseRefOid timelineItems(itemTypes: [HEAD_REF_FORCE_PUSHED_EVENT], last: $last) { pageInfo { hasPreviousPage } nodes { ... on HeadRefForcePushedEvent { beforeCommit { oid } } } } } } }`

// ReplacedCommits asks the GraphQL API for the heads that force pushes
// replaced, and compares each with the pull request's base for its commits.
// GitHub goes on answering for a commit that no branch holds, and for the check
// runs on it.
func (g *GitHub) ReplacedCommits(ctx context.Context, number int) ([]string, bool, error) {
	var answer struct {
		Data struct {
			Repository *struct {
				PullRequest *struct {
					Base  string `json:"baseRefOid"`
					Items struct {
						Page struct {
							More bool `json:"hasPreviousPage"`
						} `json:"pageInfo"`
						Nodes []struct {
							Before *struct {
								SHA string `json:"oid"`
							} `json:"beforeCommit"`
						} `json:"nodes"`
					} `json:"timelineItems"`
				} `json:"pullRequest"`
			} `json:"repository"`
		} `json:"data"`
	}
	owner, name, _ := strings.Cut(g.repository, "/")
	question := map[string]any{"query": forcePushQuery, "variables": map[string]any{"owner": owner, "name": name, "number": number, "last": maxForcePushes}}
	if err := g.graphQL(ctx, question, &answer); err != nil {
		return nil, false, err
	}
	if answer.Data.Repository == nil || answer.Data.Repository.PullRequest == nil {
		return nil, false, fmt.Errorf("scm: GitHub's GraphQL API answered no pull request %d", number)
	}
	pull := answer.Data.Repository.PullRequest
	capped := pull.Items.Page.More
	var heads []string
	for _, node := range pull.Items.Nodes {
		switch {
		case node.Before == nil:
			// GitHub no longer holds the commit.
			capped = true
		case !vcs.IsCommit(node.Before.SHA) || !vcs.IsCommit(pull.Base):
			return nil, false, errors.New("scm: a force push names a commit that is not a full SHA")
		case !slices.Contains(heads, node.Before.SHA):
			heads = append(heads, node.Before.SHA)
		}
	}
	lists, short, err := g.commitsSince(ctx, pull.Base, heads)
	if err != nil {
		return nil, false, err
	}
	var commits []string
	for _, list := range lists {
		for _, sha := range list {
			if !slices.Contains(commits, sha) {
				commits = append(commits, sha)
			}
		}
	}
	if over := len(commits) - maxReplacedCommits; over > 0 {
		commits, capped = commits[over:], true
	}
	return commits, capped || short, nil
}

// commitsSince lists the commits of each head that base does not hold, the head
// itself last. short says that a list leaves some out: the answer holds the
// first hundred.
func (g *GitHub) commitsSince(ctx context.Context, base string, heads []string) (lists [][]string, short bool, err error) {
	lists = make([][]string, len(heads))
	left, failed := make([]bool, len(heads)), make([]error, len(heads))
	slots := make(chan struct{}, comparesAtOnce)
	var group sync.WaitGroup
	for index, head := range heads {
		group.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			var answer struct {
				Total   int `json:"total_commits"`
				Commits []struct {
					SHA string `json:"sha"`
				} `json:"commits"`
			}
			if failed[index] = g.do(ctx, http.MethodGet, g.repo("/compare/"+base+"..."+head+"?per_page="+strconv.Itoa(commitsPerPage)), nil, &answer); failed[index] != nil {
				return
			}
			for _, commit := range answer.Commits {
				if !vcs.IsCommit(commit.SHA) {
					failed[index] = errors.New("scm: a comparison lists a commit that is not a full SHA")
					return
				}
				if commit.SHA != head {
					lists[index] = append(lists[index], commit.SHA)
				}
			}
			lists[index] = append(lists[index], head)
			left[index] = answer.Total > len(answer.Commits)
		})
	}
	group.Wait()
	return lists, slices.Contains(left, true), errors.Join(failed...)
}
