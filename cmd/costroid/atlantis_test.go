package main

import (
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

const atlantisRecipe = "../../recipes/atlantis.yaml"

// atlantisServer runs the recipe's steps and its hook as Atlantis v0.50.0's
// own source runs them: sh -c, the server's environment and the variables of
// its documentation. Terraform is a script here, which writes a recorded plan.
// No test runs Atlantis itself.
type atlantisServer struct {
	t          *testing.T
	state, bin string
	golden     string
	host       *scmtest.Stub
	head, page string
	steps      []atlantisStep
	hook       string
	// planned is what Atlantis' database holds of each project of the pull
	// request, true for one whose plan failed.
	planned map[atlantisProject]bool
}

type atlantisStep struct {
	builtIn, name, command, output string
}

// atlantisProject is one project of a plan command. fails ends terraform plan
// in an error, locked stops the project before its first step, and unshown
// makes terraform show fail.
type atlantisProject struct {
	name, directory, workspace string
	fails, locked, unshown     bool
}

func readAtlantisRecipe(t *testing.T) (steps []atlantisStep, hook string) {
	t.Helper()
	var recipe struct {
		Workflows map[string]struct {
			Plan struct {
				Steps []yaml.Node `yaml:"steps"`
			} `yaml:"plan"`
		} `yaml:"workflows"`
		Repos []struct {
			Workflow string `yaml:"workflow"`
			Hooks    []struct {
				Run      string `yaml:"run"`
				Commands string `yaml:"commands"`
			} `yaml:"post_workflow_hooks"`
		} `yaml:"repos"`
	}
	if err := yaml.Unmarshal([]byte(readFile(t, atlantisRecipe)), &recipe); err != nil {
		t.Fatal(err)
	}
	for _, node := range recipe.Workflows[recipe.Repos[0].Workflow].Plan.Steps {
		if node.Kind == yaml.ScalarNode {
			steps = append(steps, atlantisStep{builtIn: node.Value})
			continue
		}
		var step struct {
			Env struct{ Name, Command string } `yaml:"env"`
			Run struct{ Command, Output string }
		}
		if err := node.Decode(&step); err != nil {
			t.Fatal(err)
		}
		steps = append(steps, atlantisStep{name: step.Env.Name, command: step.Env.Command + step.Run.Command, output: step.Run.Output})
	}
	return steps, recipe.Repos[0].Hooks[0].Run
}

func script(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+text), 0o755); err != nil {
		t.Fatal(err)
	}
}

func newAtlantis(t *testing.T) *atlantisServer {
	t.Helper()
	withoutBuildSystem(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	server := &atlantisServer{t: t, state: filepath.Join(t.TempDir(), "state"), bin: t.TempDir(), golden: goldenPlan(t, "update"), head: headCommit}
	server.planned = map[atlantisProject]bool{}
	server.steps, server.hook = readAtlantisRecipe(t)
	// Each plan is priced in December, so no figure follows the calendar.
	script(t, filepath.Join(server.bin, "costroid"), `[ "$1 $2 $3" != "infra estimate --plan" ] || set -- "$@" --at 2026-12-15T12:00:00Z
`+runsMain+`=1 exec "`+executable+`" "$@"`+"\n")
	script(t, filepath.Join(server.bin, "terraform1.17.3"), `[ "$1 $2" = "show -json" ] && [ -z "$UNSHOWN" ] || exit 1
cat "`+server.golden+`"
# The bytes of a plan are its own, as the moment in a real one makes them.
printf '%s\n' "$(cat "$3")" | tr -c '\n' ' '
`)
	stub := scmtest.New(t)
	stub.App, stub.Person = "", "atlantis"
	stub.Head, stub.HeadRepository, stub.BaseBranch, stub.Branches["main"] = headCommit, scmtest.Repository, "main", baseHead
	server.host, server.page = stub, stub.Server.URL+"/"+scmtest.Repository+"/pull/7"
	server.limit("100000")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("PATH", server.bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("COSTROID_STATE", server.state)
	t.Setenv("COSTROID_PRICES", estimatetest.Bundle(t))
	t.Setenv("ATLANTIS_GH_TOKEN", stub.Token)
	return server
}

func (s *atlantisServer) limit(amount string) {
	s.host.FilesAt[baseHead] = infrastructureLimit(amount)
}

func (s *atlantisServer) shell(command, directory string, variables map[string]string) (string, error) {
	cmd := exec.Command("sh", "-c", command)
	cmd.Dir, cmd.Env = directory, append(os.Environ(),
		"PULL_URL="+s.page, "PULL_NUM=7", "HEAD_COMMIT="+s.head, "BASE_REPO_OWNER=example", "BASE_REPO_NAME=widgets")
	for name, value := range variables {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	output, err := cmd.CombinedOutput()
	return string(output), err
}

// project runs the plan stage for one project and says whether it failed.
func (s *atlantisServer) project(project atlantisProject) (failed bool) {
	if project.locked {
		return true
	}
	directory := s.t.TempDir()
	variables := map[string]string{
		"DIR": directory, "REPO_REL_DIR": project.directory, "WORKSPACE": project.workspace, "PROJECT_NAME": project.name,
		"PLANFILE": filepath.Join(directory, "default.tfplan"), "ATLANTIS_TERRAFORM_DISTRIBUTION": "terraform", "ATLANTIS_TERRAFORM_VERSION": "1.17.3",
	}
	if project.unshown {
		variables["UNSHOWN"] = "yes"
	}
	for _, step := range s.steps {
		switch {
		case step.builtIn == "plan" && project.fails:
			return true
		case step.builtIn == "plan":
			if err := os.WriteFile(variables["PLANFILE"], []byte(project.directory+project.workspace), 0o600); err != nil {
				s.t.Error(err)
			}
		case step.builtIn != "":
		default:
			output, err := s.shell(step.command, directory, variables)
			if err != nil {
				s.t.Errorf("a step of the plan failed, and the plan with it: %v\n%s", err, output)
				return true
			}
			if step.name != "" {
				variables[step.name] = strings.TrimSuffix(output, "\n")
			}
		}
	}
	return false
}

// plan plans the projects at the same moment, as parallel_plan does, leaves the
// status Atlantis leaves of all of them, then runs the hook. A plan Atlantis
// starts itself tells the hook of no error, whatever happened. named is what a
// person gave with -p. It returns whether the hook passed, what its status says
// and what it printed.
func (s *atlantisServer) plan(named string, projects ...atlantisProject) (passed bool, status, output string) {
	s.t.Helper()
	failed := make([]bool, len(projects))
	var group sync.WaitGroup
	for i, project := range projects {
		group.Go(func() { failed[i] = s.project(project) })
	}
	group.Wait()
	if named == "" {
		clear(s.planned)
	}
	for i, project := range projects {
		s.planned[atlantisProject{name: project.name, directory: project.directory, workspace: project.workspace}] = failed[i]
	}
	state := "success"
	if slices.Contains(slices.Collect(maps.Values(s.planned)), true) {
		state = "failure"
	}
	s.host.Between(func() {
		for _, left := range []string{"pending", state} {
			s.host.Statuses = append(s.host.Statuses, scmtest.CommitStatus{Commit: s.head, Name: "atlantis/plan", State: left})
		}
	})
	clone := s.t.TempDir()
	file := filepath.Join(clone, "OUTPUT_STATUS_FILE")
	output, err := s.shell(s.hook, clone, map[string]string{
		"COMMAND_NAME": "autoplan", "COMMAND_HAS_ERRORS": "false", "OUTPUT_STATUS_FILE": file, "DIR": clone,
	})
	if data, err := os.ReadFile(file); err == nil {
		status = string(data)
	} else if !errors.Is(err, fs.ErrNotExist) {
		s.t.Error(err)
	}
	return err == nil, status, output
}

func (s *atlantisServer) comment() string {
	s.t.Helper()
	var bodies []string
	s.host.Between(func() {
		for _, comment := range s.host.Comments {
			bodies = append(bodies, comment.Body)
		}
	})
	if len(bodies) != 1 {
		s.t.Fatalf("%d comments", len(bodies))
	}
	return bodies[0]
}

const statusOfNeutral = "Not shown to be within a limit: Costroid's comment says why\n"

var (
	network = atlantisProject{name: "network", directory: "network", workspace: "default"}
	shop    = atlantisProject{name: "shop", directory: "shop", workspace: "default"}
	staging = atlantisProject{directory: "shop", workspace: "staging"}
)

// TestAtlantisPlansProjectsAtOneMoment prices three projects at once, two of
// them in one directory, and then plans all of them again at the same commit.
func TestAtlantisPlansProjectsAtOneMoment(t *testing.T) {
	server := newAtlantis(t)
	for _, time := range []string{"first", "second"} {
		passed, status, output := server.plan("", network, shop, staging)
		// Three times USD 91.68.
		if comment := server.comment(); !passed || status != "" || !strings.Contains(comment, "Within budget") || !strings.Contains(comment, "USD 275.04") {
			t.Fatalf("the %s plan: passed %v, %q, %s\n%s", time, passed, status, output, comment)
		}
	}
	// One project alone, planned again by its name.
	if passed, _, output := server.plan("shop", shop); !passed || !strings.Contains(server.comment(), "USD 275.04") {
		t.Errorf("passed %v: %s\n%s", passed, output, server.comment())
	}
	server.limit("100")
	if passed, _, output := server.plan("", network, shop, staging); passed || !strings.Contains(server.comment(), "Over budget") {
		t.Errorf("over the limit the hook passes: %s\n%s", output, server.comment())
	}
}

// TestAtlantisSaysWhichPlanNeverCame holds what the report says of the others
// when Terraform fails for one project, before its plan or after it.
func TestAtlantisSaysWhichPlanNeverCame(t *testing.T) {
	for name, wrong := range map[string]struct {
		change func(*atlantisProject)
		says   string
	}{
		"the plan fails":        {func(project *atlantisProject) { project.fails = true }, "The plan ended in an error"},
		"the plan is unread":    {func(project *atlantisProject) { project.unshown = true }, "Terraform show -json could not read the saved plan"},
		"the project is locked": {func(project *atlantisProject) { project.locked = true }, "The plan ended in an error"},
	} {
		t.Run(name, func(t *testing.T) {
			server := newAtlantis(t)
			broken := shop
			wrong.change(&broken)
			notDecided := func(when string, passed bool, status, output string) {
				t.Helper()
				comment := server.comment()
				if !passed || status != statusOfNeutral || strings.Contains(comment, "Within budget") ||
					!strings.Contains(comment, "Not decided, because another estimate is missing") || !strings.Contains(comment, wrong.says) {
					t.Errorf("%s: passed %v, %q: %s\n%s", when, passed, status, output, comment)
				}
			}
			passed, status, output := server.plan("", network, broken)
			notDecided("at first", passed, status, output)
			// A project that is locked leaves no file to name it.
			if named := strings.Contains(server.comment(), "not available for `"+shop.name+"` ("); named != (name != "the project is locked") {
				t.Errorf("the comment names the project %t:\n%s", named, server.comment())
			}
			// Another project's plan does not say that this one is well.
			passed, status, output = server.plan("network", network)
			notDecided("after another project's plan", passed, status, output)
			if passed, status, output = server.plan("", network, shop); !passed || status != "" || !strings.Contains(server.comment(), "Within budget") {
				t.Errorf("once all are planned: passed %v, %q: %s\n%s", passed, status, output, server.comment())
			}
		})
	}
}

// TestAtlantisCountsAProjectPlannedByItsDirectory unlocks a project with no
// name, which the hook could never tell from the others by the server's own
// variables, and plans it alone with atlantis plan -d.
func TestAtlantisCountsAProjectPlannedByItsDirectory(t *testing.T) {
	server := newAtlantis(t)
	locked := staging
	locked.locked = true
	if server.plan("", network, locked); !strings.Contains(server.comment(), "Not decided") {
		t.Errorf("while it is locked:\n%s", server.comment())
	}
	if passed, status, output := server.plan("-d shop", staging); !passed || status != "" || !strings.Contains(server.comment(), "Within budget") {
		t.Errorf("passed %v, %q: %s\n%s", passed, status, output, server.comment())
	}
}

// TestAtlantisFailsTheHookWhenNobodyCanReadWhy turns no answer into a pass:
// the hook passes over a report of what is not known only with its comment.
func TestAtlantisFailsTheHookWhenNobodyCanReadWhy(t *testing.T) {
	for name, wrong := range map[string]func(*atlantisServer){
		"a newer push":                  func(s *atlantisServer) { s.host.Head = laterCommit },
		"a fork's":                      func(s *atlantisServer) { s.host.HeadRepository = "someone/widgets" },
		"a comment that is refused":     func(s *atlantisServer) { s.host.Fail["POST /comments"] = http.StatusForbidden },
		"no token":                      func(s *atlantisServer) { s.t.Setenv("ATLANTIS_GH_TOKEN", "") },
		"a host Costroid does not know": func(s *atlantisServer) { s.page = "https://bitbucket.org/example/widgets/pull-requests/7" },
	} {
		t.Run(name, func(t *testing.T) {
			server := newAtlantis(t)
			wrong(server)
			if passed, status, output := server.plan("", shop); passed || status != "" || len(server.host.Comments) != 0 {
				t.Errorf("passed %v, %q, %d comments: %s", passed, status, len(server.host.Comments), output)
			}
		})
	}
}

func TestAtlantisWithNoProjectPostsNothing(t *testing.T) {
	server := newAtlantis(t)
	if passed, status, output := server.plan(""); !passed || status != "" || len(server.host.Comments) != 0 || !strings.Contains(output, "no project was planned at this commit and pull request 7 has no comment of an earlier one, so none is posted") {
		t.Errorf("passed %v, %q, %d comments: %s", passed, status, len(server.host.Comments), output)
	}
}

// TestAtlantisTakesBackTheFiguresOfAnEarlierCommit pushes a commit that is over
// the limit, then one that leaves no project to plan, then one that plans again.
func TestAtlantisTakesBackTheFiguresOfAnEarlierCommit(t *testing.T) {
	server := newAtlantis(t)
	server.limit("50")
	push := func(commit string) {
		server.head = commit
		server.host.Between(func() { server.host.Head = commit })
	}
	if passed, _, output := server.plan("", shop); passed || !strings.Contains(server.comment(), "Over budget") {
		t.Fatalf("over the limit the hook passes: %s", output)
	}
	push(laterCommit)
	passed, status, output := server.plan("")
	people, _, _ := strings.Cut(server.comment(), "<summary>Machine")
	if !passed || status != "" || !strings.Contains(people, "no project of this change was planned at this commit, so there is nothing to price") ||
		!strings.Contains(people, "commit `"+laterCommit[:7]+"`") || strings.Contains(people, "USD") {
		t.Errorf("passed %v, %q: %s\n%s", passed, status, output, people)
	}
	push(headCommit)
	if passed, _, output := server.plan("", shop); passed || !strings.Contains(server.comment(), "Over budget") {
		t.Errorf("planned again, the hook passes: %s", output)
	}
}

// TestAtlantisNamesTheProjectBesideEachResource plans one configuration as three
// projects: one with a name, one Atlantis knows by its directory and workspace
// alone, and one that no one can name in Markdown.
func TestAtlantisNamesTheProjectBesideEachResource(t *testing.T) {
	server := newAtlantis(t)
	odd := atlantisProject{directory: "live/a`b|c", workspace: "default"}
	server.plan("", network, staging, odd)
	for _, row := range []string{"| Project | Resource |", "| `network` | `", "| `shop staging` | `", "| `live/a?b?c` | `"} {
		if comment := server.comment(); !strings.Contains(comment, "\n"+row) {
			t.Errorf("the comment has no row %q:\n%s", row, comment)
		}
	}
}

// TestAtlantisKeepsNoPlan looks for the plan's JSON once it is priced, and at
// who can read what is kept.
func TestAtlantisKeepsNoPlan(t *testing.T) {
	server := newAtlantis(t)
	server.plan("", shop)
	left, err := os.ReadDir(os.Getenv("TMPDIR"))
	if err != nil || len(left) != 0 {
		t.Errorf("the temporary directory holds %v, %v", left, err)
	}
	directories, err := os.ReadDir(server.state)
	if err != nil || len(directories) != 1 {
		t.Fatalf("%v, %v", directories, err)
	}
	if info, err := directories[0].Info(); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("the directory of the figures is %v, %v", info.Mode(), err)
	}
}

// TestAtlantisNamesThePageOfAnAzurePullRequest turns the address of the API,
// which is what Atlantis names there, into the page's.
func TestAtlantisNamesThePageOfAnAzurePullRequest(t *testing.T) {
	server := newAtlantis(t)
	server.page = "https://dev.azure.com/fabrikam/0b9a5e6e-7e55-4f6b-9f0c-5d2f6f1f7a10/_apis/git/repositories/3411ebc1-d5aa-464f-9615-0b527bc66719/pullRequests/7"
	script(t, filepath.Join(server.bin, "costroid"), `echo "$*"`+"\n")
	output, err := server.shell(server.hook, t.TempDir(), map[string]string{
		"OUTPUT_STATUS_FILE": filepath.Join(t.TempDir(), "status"), "BASE_REPO_OWNER": "fabrikam/shop",
	})
	if err != nil || !strings.Contains(output, "--pull-request https://dev.azure.com/fabrikam/shop/_git/widgets/pullrequest/7 --commit "+headCommit+" --plan-status Atlantis Bot/atlantis/plan") {
		t.Errorf("%v: %s", err, output)
	}
}
