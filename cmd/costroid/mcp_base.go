package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/mcpserver"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm"
)

// localGit reads the objects a clone holds, and never fetches one.
type localGit struct{ root string }

// output runs git, which may open no connection: a clone that leaves objects
// out would otherwise ask its remote for them.
func (g localGit) output(ctx context.Context, args ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, "git", append([]string{"-C", g.root}, args...)...)
	command.Env = append(os.Environ(), "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=none", "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	return command.Output()
}

// line is what git prints, on one line, and empty where it fails.
func (g localGit) line(ctx context.Context, args ...string) string {
	out, err := g.output(ctx, args...)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// ReadFile reads a file at a commit. A clone answers scm.ErrNotFound for a file
// the commit does not hold, as a host does.
func (g localGit) ReadFile(ctx context.Context, path, commit string) ([]byte, error) {
	listed, err := g.output(ctx, "ls-tree", "--full-tree", "-z", commit, "--", path)
	if err != nil {
		return nil, fmt.Errorf("this clone does not hold commit %s", commit)
	}
	// An entry reads: mode, type, id, a tab and the path.
	entry, _, _ := bytes.Cut(listed, []byte("\t"))
	fields := strings.Fields(string(entry))
	switch {
	case len(fields) == 0:
		return nil, scm.ErrNotFound
	case len(fields) != 3 || !strings.HasPrefix(fields[0], "100"):
		return nil, fmt.Errorf("%s is a link or no file", path)
	}
	data, err := g.output(ctx, "cat-file", "blob", fields[2])
	if err != nil {
		return nil, fmt.Errorf("this clone does not hold %s at commit %s", path, commit)
	}
	return data, nil
}

// base is a branch of the remote as the clone last fetched it, and its commit.
type base struct{ branch, commit string }

// remote is the remote the pull request goes to: origin, or the only one.
func (g localGit) remote(ctx context.Context) string {
	remotes := strings.Fields(g.line(ctx, "remote"))
	if len(remotes) == 1 || slices.Contains(remotes, "origin") {
		if len(remotes) == 1 {
			return remotes[0]
		}
		return "origin"
	}
	return ""
}

// base finds the branch named, or else the remote's default one. It reads the
// remote's branch and never the one of that name in the clone, which can hold
// the change.
func (g localGit) base(ctx context.Context, branch string) (base, bool) {
	remote := g.remote(ctx)
	if remote == "" {
		return base{}, false
	}
	refs := "refs/remotes/" + remote + "/"
	branches := []string{branch}
	if branch == "" {
		branches = []string{strings.TrimPrefix(g.line(ctx, "symbolic-ref", "--quiet", refs+"HEAD"), refs), "main", "master"}
	}
	for _, name := range branches {
		if !policy.IsBranch(name) {
			continue
		}
		if commit := g.line(ctx, "rev-parse", "--verify", "--quiet", "--end-of-options", refs+name+"^{commit}"); commit != "" {
			return base{name, commit}, true
		}
	}
	return base{}, false
}

// costSettings are the settings a change is held to, and where they are from:
// nil where the clone holds no base branch to read them at.
type costSettings struct {
	config policy.ConfigFile
	pack   policy.Pack
	from   *mcpserver.CostConfig
}

// comments are the comment's settings, and nil where the file does not read,
// which turns the cheaper settings off as a report does.
func (s costSettings) comments() *comment.Config {
	if s.config.Unread != nil {
		return nil
	}
	settings, _, err := comment.ParseConfig(s.config.Data)
	if err != nil {
		return nil
	}
	return &settings
}

// settings reads costroid.yml and the pack it names at the base branch, as the
// check does. The file of the working tree never stands in for it: the change
// can hold an edit of it.
func (c changeCoster) settings(ctx context.Context, branch string) costSettings {
	git := localGit{c.root}
	at, found := git.base(ctx, branch)
	if !found {
		return costSettings{}
	}
	config := policy.ReadConfig(ctx, git, policy.Commits{Base: at.commit, PullRequest: true})
	return costSettings{config, policy.ReadPack(ctx, git, config), &mcpserver.CostConfig{Branch: at.branch, Commit: at.commit, Means: mcpserver.CostConfigMeans}}
}
