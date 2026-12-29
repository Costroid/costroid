package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
)

// pastPlace is where requests were made: a repository, by its root, or a
// directory in none. Its path is empty where the agent's files state none.
type pastPlace struct {
	path       string
	repository bool
}

// pastPlaces finds the repository of each directory once.
type pastPlaces map[string]pastPlace

// of is the repository dir is in, found by the .git above it and without
// running git, which a machine need not have. The worktrees of a repository
// are all that repository. A directory that is gone since is placed by those
// still above it.
func (p pastPlaces) of(dir string) pastPlace {
	if !filepath.IsAbs(dir) {
		return pastPlace{path: dir}
	}
	if place, found := p[dir]; found {
		return place
	}
	place := pastPlace{path: filepath.Clean(dir)}
	for at := place.path; ; at = filepath.Dir(at) {
		if root, found := repositoryAt(at); found {
			place = pastPlace{path: root, repository: true}
			break
		}
		if at == filepath.Dir(at) {
			break
		}
	}
	p[dir] = place
	return place
}

// repositoryAt is the root of the repository whose working tree dir is, false
// where dir is the top of none.
func repositoryAt(dir string) (string, bool) {
	git := filepath.Join(dir, ".git")
	info, err := os.Stat(git)
	if err != nil {
		return "", false
	}
	root := dir
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		root = real
	}
	if info.IsDir() {
		// An empty directory named .git makes no repository.
		_, err := os.Stat(filepath.Join(git, "HEAD"))
		return root, err == nil
	}
	pointer, err := os.ReadFile(git)
	target, found := strings.CutPrefix(string(pointer), "gitdir: ")
	if err != nil || !found {
		return "", false
	}
	target = strings.TrimSpace(target)
	if !filepath.IsAbs(target) {
		target = filepath.Join(root, target)
	}
	// Of a worktree the file names <repository>/.git/worktrees/<name>, and of a
	// submodule .git/modules/<name>, which is a repository of its own.
	if common, worktree := filepath.Dir(target), filepath.Dir(filepath.Dir(target)); filepath.Base(common) == "worktrees" {
		if filepath.Base(worktree) == ".git" {
			return filepath.Dir(worktree), true
		}
		return worktree, true
	}
	return root, true
}

// short is a path as a person at this machine writes it.
func (p pastSessions) short(path string) string {
	if inside, found := strings.CutPrefix(path, p.home+string(filepath.Separator)); found && p.home != "" {
		path = "~" + string(filepath.Separator) + inside
	} else if path == p.home && path != "" {
		path = "~"
	}
	return cli.OneLine(path)
}
