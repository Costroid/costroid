package main

import (
	"context"
	"sync"

	"github.com/Costroid/costroid/internal/scm"
)

// historyCache answers each question about the pull request's commits from
// the host once, so the lifetime and the baseline read one set of requests.
// A failed answer is not kept.
type historyCache struct {
	host scm.History

	mu      sync.Mutex
	commits map[int]pullCommits
	// replaced are the commits that force pushes took out.
	replaced map[int]pullCommits
	checks   map[string][]scm.ListedCheck
}

type pullCommits struct {
	commits []string
	capped  bool
}

func newHistoryCache(host scm.History) *historyCache {
	return &historyCache{host: host, commits: map[int]pullCommits{}, replaced: map[int]pullCommits{}, checks: map[string][]scm.ListedCheck{}}
}

func (c *historyCache) PullCommits(ctx context.Context, number int) ([]string, bool, error) {
	return c.once(ctx, c.commits, number, c.host.PullCommits)
}

// ReplacedCommits gives nothing on a host that does not say what a force push
// replaced.
func (c *historyCache) ReplacedCommits(ctx context.Context, number int) ([]string, bool, error) {
	host, ok := c.host.(scm.Replaced)
	if !ok {
		return nil, false, nil
	}
	return c.once(ctx, c.replaced, number, host.ReplacedCommits)
}

func (c *historyCache) once(ctx context.Context, lists map[int]pullCommits, number int, read func(context.Context, int) ([]string, bool, error)) ([]string, bool, error) {
	c.mu.Lock()
	kept, found := lists[number]
	c.mu.Unlock()
	if found {
		return kept.commits, kept.capped, nil
	}
	commits, capped, err := read(ctx, number)
	if err != nil {
		return nil, false, err
	}
	c.mu.Lock()
	lists[number] = pullCommits{commits, capped}
	c.mu.Unlock()
	return commits, capped, nil
}

func (c *historyCache) CheckRuns(ctx context.Context, sha, name string) ([]scm.ListedCheck, error) {
	key := name + "@" + sha
	c.mu.Lock()
	kept, found := c.checks[key]
	c.mu.Unlock()
	if found {
		return kept, nil
	}
	checks, err := c.host.CheckRuns(ctx, sha, name)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.checks[key] = checks
	c.mu.Unlock()
	return checks, nil
}
