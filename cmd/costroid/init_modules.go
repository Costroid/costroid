package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
)

// modulesToken is the secret that reads the modules a repository keeps in
// others.
const modulesToken = "MODULES_TOKEN"

var (
	// githubModule is a module, or the source of a Terragrunt unit, in a
	// repository on GitHub: how it is reached, its owner and its name.
	githubModule = regexp.MustCompile(`\bsource\s*=\s*"(?:git::)?(https://|ssh://git@|git@)?github\.com[/:]([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+)`)
	// githubRemote is a remote on GitHub, and its owner.
	githubRemote = regexp.MustCompile(`(?i)^(?:https://(?:[^/@]*@)?|ssh://git@|git@)github\.com[/:]([A-Za-z0-9_.-]+)/`)
)

// moduleSource is a module in a repository on GitHub.
type moduleSource struct {
	owner, name string
	// ssh says that Terraform reads it with a key, which the job has not.
	ssh bool
}

// modulesOnGitHub lists the modules a file of Terraform or Terragrunt reads
// from repositories on GitHub.
func modulesOnGitHub(source []byte) []moduleSource {
	var modules []moduleSource
	for _, match := range githubModule.FindAllSubmatch(source, -1) {
		modules = append(modules, moduleSource{
			owner: string(match[2]),
			name:  strings.TrimSuffix(string(match[3]), ".git"),
			ssh:   strings.HasSuffix(string(match[1]), "git@"),
		})
	}
	return modules
}

// moduleAccess is how the plan step reads the modules in other repositories
// on GitHub. The job's own token opens none of them.
type moduleAccess struct {
	// owner is the one whose repositories the token opens, and private the
	// ones the configuration names.
	owner   string
	private []string
	// open are those of other owners, named with an SSH address. The step
	// reads them over HTTPS, with no token.
	open []string
}

// readsModules says how to read the modules found. A module of the
// repository's own owner needs the token, and where there is none, one that is
// named with an SSH address does. A module of another owner that is named with
// an HTTPS address is public, or the configuration would work for nobody.
func readsModules(modules []moduleSource, remote string) moduleAccess {
	var a moduleAccess
	if own := githubRemote.FindStringSubmatch(strings.TrimSpace(remote)); own != nil && slices.ContainsFunc(modules, func(m moduleSource) bool { return strings.EqualFold(m.owner, own[1]) }) {
		a.owner = own[1]
	} else if at := slices.IndexFunc(modules, func(m moduleSource) bool { return m.ssh }); at >= 0 {
		a.owner = modules[at].owner
	}
	for _, m := range modules {
		if name := m.owner + "/" + m.name; strings.EqualFold(m.owner, a.owner) {
			a.private = append(a.private, name)
		} else if m.ssh {
			a.open = append(a.open, name)
		}
	}
	slices.Sort(a.private)
	slices.Sort(a.open)
	a.private, a.open = slices.Compact(a.private), slices.Compact(a.open)
	return a
}

// env gives the plan step the token. Git reads these settings from the
// environment, so no file holds it, and sends it for that owner alone.
//
// Terraform and OpenTofu ask Git for ssh://git@github.com/ where the
// configuration says git@github.com:, and Terragrunt asks for what it says.
func (a moduleAccess) env() []string {
	if a.owner == "" {
		return nil
	}
	type rewrite struct{ to, from string }
	// The first two read a public repository over HTTPS with no token. They are
	// all the step has where the repository holds none.
	rewrites := []rewrite{{"https://github.com/", "ssh://git@github.com/"}, {"https://github.com/", "git@github.com:"}}
	// Git tells an Acme from an acme, and GitHub does not.
	var spelled []string
	for _, repository := range a.private {
		owner, _, _ := strings.Cut(repository, "/")
		spelled = append(spelled, owner)
	}
	for _, owner := range slices.Compact(spelled) {
		with := "https://x-access-token:${{ secrets." + modulesToken + " }}@github.com/" + owner + "/"
		for _, from := range []string{"https://github.com/", "ssh://git@github.com/", "git@github.com:"} {
			rewrites = append(rewrites, rewrite{with, from + owner + "/"})
		}
	}
	env := []string{
		"# Git reads the modules in " + a.owner + "'s other repositories with this token.",
		fromSecret(modulesToken),
		fmt.Sprintf("GIT_CONFIG_COUNT: %q", fmt.Sprint(len(rewrites))),
	}
	for i, r := range rewrites {
		env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d: url.%s.insteadOf", i, r.to), fmt.Sprintf("GIT_CONFIG_VALUE_%d: %q", i, r.from))
	}
	return env
}

// withoutToken is the line of the plan step's script for a repository that
// holds no token, since the modules are public. An empty one opens nothing.
const withoutToken = `# With no token, only public modules are read.
[[ -n $MODULES_TOKEN ]] || export GIT_CONFIG_COUNT=2
`

// tokenPage is GitHub's page for a new token, filled in but for the choice of
// repositories. The token lasts 90 days.
func (a moduleAccess) tokenPage() string {
	return "https://github.com/settings/personal-access-tokens/new?name=costroid-modules&target_name=" + a.owner + "&contents=read&expires_in=90"
}

// needs is what init says of them.
func (a moduleAccess) needs() string {
	if a.owner == "" {
		return ""
	}
	those, them := "that repository", "it"
	if len(a.private) > 1 {
		those, them = "those repositories", "them"
	}
	said := " It reads modules from " + listedRepositories(a.private) + ". Where that is public, leave " + modulesToken + " out. Where it is private, " + modulesToken + " below holds a token that can read " + those + " and nothing else. The page " + a.tokenPage() + " makes it: select " + them + " there. Only the plan step gets it. " + cli.Documentation + "/infrastructure#modules-in-private-repositories says more."
	if len(a.open) > 0 {
		said += " It reads " + listedRepositories(a.open) + " with no token, so each has to be public."
	}
	if len(a.private) > 1 {
		said = strings.Replace(said, "Where that is public", "Where those are public", 1)
		said = strings.Replace(said, "Where it is private", "Where one is private", 1)
	}
	return said
}

// listedRepositories names the first repositories and counts the rest.
func listedRepositories(repositories []string) string {
	if more := len(repositories) - namedDirectories; more > 0 {
		return strings.Join(repositories[:namedDirectories], ", ") + fmt.Sprintf(" and %d more", more)
	}
	return joinNames(repositories)
}
