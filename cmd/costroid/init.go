package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	costroid "github.com/Costroid/costroid"
	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/recipelint"
	"github.com/Costroid/costroid/internal/vcs"
	"go.yaml.in/yaml/v3"
)

// commit is the commit a release was built from, set at link time. A
// development build has none.
var commit string

var initHelp = cli.Page{
	Command: "init",
	Summary: `init writes the recipe for a host and an agent as this release ships it, with
Costroid pinned to the commit and version of the release this binary belongs
to.`,
	Usage: []string{
		"costroid init [github|gitlab] --agent AGENT [--out PATH] [--force]",
		"              [--action-ref SHA] [--skills]",
		"costroid init github --agent AGENT [--post-review] [--platform-url URL]",
		"              [--pr [--key-env NAME | --keep-org-secret]] [--receipts]",
		"costroid init github --agent claude-code-action --auth subscription",
		"costroid init github --agent none --auth AUTH [--force]",
		"costroid init github --agent none [--platform-url URL] [--receipts]",
		"costroid init azure --agent none [--out PATH | --existing PATH] [--force]",
		"costroid init --ci jenkins [--out PATH] [--force]",
		"costroid init github [--action-ref SHA] [--post-review] [--receipts]",
		"costroid init github --existing PATH [--action-ref SHA] [--post-review]",
		"              [--platform-url URL] [--budget-usd AMOUNT] [--agent AGENT]",
		"              [--report-workflow] [--receipts]",
	},
	Examples: []string{
		"costroid init github --agent claude",
		"costroid init github --agent claude --pr",
		"costroid init gitlab --agent codex",
		"costroid init github --agent none",
		"costroid init gitlab --agent none",
		"costroid init azure --agent none",
		"costroid init --ci jenkins",
		"costroid init github --existing .github/workflows/review.yml > costroid.patch",
	},
	Flags: []cli.Row{
		{"--agent AGENT", "the agent the recipe runs or reads: claude, codex, claude-code-action, codex-action, claude-agent-sdk or codex-sdk on GitHub, and claude or codex on GitLab, or none on either, or on azure, to price a Terraform plan, a Pulumi stack, a Bicep deployment or a CloudFormation stack"},
		{"--host HOST", "the host the recipe runs on"},
		{"--ci SYSTEM", "the build system the pipeline runs on, where it is not the host's own: jenkins"},
		{"--out PATH", "the file to write the recipe to"},
		{"--force", "replace a file that exists"},
		{"--action-ref SHA", "the commit of Costroid's action to pin"},
		{"--skills", "write the skill for Codex and Claude Code"},
		{"--post-review", "post the agent's answer as a second comment, and do not ask; --post-review=false leaves it off"},
		{"--receipts", "have the report state the agent sessions developers ran on their own machines"},
		{"--platform-url URL", "Costroid Platform's address, for the ingest job"},
		{"--pr", "run the commands that are left and open the pull request"},
		{"--key-env NAME", "the environment variable that holds the agent's key, for --pr"},
		{"--keep-org-secret", "set no repository secret, so the run reads the organization's, for --pr"},
		{"--auth AUTH", "how the agent signs in: api-key or subscription; or oidc, to sign a plan in to your cloud with no stored key"},
		{"--existing PATH", "a workflow to print a patch for, or on azure the pipeline whose plan is priced"},
		{"--budget-usd AMOUNT", "the cap in USD --existing adds to claude_args that hold none"},
		{"--report-workflow", "write the --existing patch's report job as one call to Costroid's report workflow"},
	},
	Sections: []cli.Section{
		{Heading: "What it writes", Body: []cli.Block{cli.Text(`It runs anywhere inside a git repository and writes at its root:
.github/workflows/costroid.yml on GitHub and .gitlab/costroid.yml on GitLab,
or --out, a path inside the repository. It refuses to replace a file without
--force. It writes costroid.yml, with every key it reads commented out, only
when there is none. On GitLab it adds the template to the include of
.gitlab-ci.yml, and writes that file when there is none. Where a job there
runs terraform plan already, the template prices that plan, and init prints
the lines the job needs. --out .gitlab/costroid.yml has a plan job of
Costroid's own.

On Azure DevOps it writes .azuredevops/costroid.yml, and names the steps left
there. Where a pipeline there runs terraform plan already, it writes two
templates in .azuredevops that price that plan, and prints the lines that call
them. It changes no pipeline. --existing PATH names one that init does not
find, and --out .azuredevops/costroid.yml has the pipeline of Costroid's own.

It holds the recipe to the rules of lint-recipes before it writes it. Then it
prints what each push can spend and the commands that are left. It runs none
of them, unless --pr is given.`)}},
		{Heading: "The host and the agent", Body: []cli.Block{cli.Text(`The host is the one the repository's remote names. github, gitlab or --host
names it instead. --agent is claude, codex, claude-code-action, codex-action,
claude-agent-sdk, codex-sdk or none on GitHub, and claude, codex or none on
GitLab. On Azure DevOps the host is azure, and --agent is none.

--agent none writes a workflow, a GitLab template or an Azure pipeline that
runs no agent and reads no model key. It prices the Terraform plan of a pull request or a merge
request and states what the month will cost and what the change adds. In a
repository that holds no Terraform, it prices the stack of its Pulumi.yaml, the
deployment of its Bicep files, or the stack of its CloudFormation template, SAM
or CDK app. On GitHub, it refuses a repository where another workflow posts the
costroid check already: name the plan there.

In a repository that holds Kubernetes manifests and none of these, it says how
much CPU and memory the change asks the cluster for. init finds the Helm charts,
their values files and the Kustomize overlays, and writes the command that
renders each.

--auth subscription writes the claude-code-action recipe with a Claude
subscription's token, CLAUDE_CODE_OAUTH_TOKEN, in place of an API key.

--auth oidc, beside --agent none, signs the plan in to AWS, Azure or Google
Cloud with the job's ID token, so the repository stores no key of your cloud.
On GitHub the workflow reads the identity's name from repository variables. On
GitLab the template takes it from CI/CD variables, and init names them. Where a
workflow of the repository plans with an identity of that cloud already, init
signs in with it without the flag, and --auth api-key writes a stored key.
https://docs.costroid.com/infrastructure#sign-in-with-no-stored-key has the
commands that make the identity.`)}},
		{Heading: "On Jenkins", Body: []cli.Block{cli.Text(`--ci jenkins writes costroid.jenkinsfile, a declarative pipeline that prices the
Terraform plan of each pull request of a repository on GitHub or GitLab. It
runs no agent. It is no YAML, so lint-recipes does not read it. init names the
steps left in Jenkins.
https://docs.costroid.com/other-build-systems has them, and what Atlantis and
any other build system run.`)}},
		{Heading: "On GitHub Enterprise Server", Body: []cli.Block{cli.Text(`In a clone from a GitHub Enterprise Server, init --agent none writes the workflow
for a server, and so does init with no agent named. It prices the Terraform plan
of each pull request. init knows a server by the remote's address, and where
that has no github in it, name the host: costroid init github --agent none.
Beside these it takes --out and --force, and no other flag.
https://docs.costroid.com/github-enterprise-server has the runner, a mirror and
a certificate of your own.`)}},
		{Heading: "A workflow you already run", Body: []cli.Block{cli.Text(`With no --agent, a workflow that already runs anthropics/claude-code-action or
openai/codex-action switches init to --existing, and init says so. Of several,
init takes the one a pull request starts, when there is just one. --existing
reads such a workflow and prints a patch that adds a read step after the
agent's step and a report job that runs on pull requests. It writes nothing.
Where the repository holds no costroid.yml, the patch makes one.
On a claude-code-action step, the patch adds --max-budget-usd 5 to claude_args
when they hold no cap, or the amount in USD --budget-usd names, and gives the
read step and the report job the cap they hold. On a codex-action step that
sets no codex-home, the patch adds a step before it that makes one for the
job under runner.temp, and gives the action that codex-home.
https://docs.costroid.com/existing-workflow shows the result.

--report-workflow writes that report job as one call to Costroid's report
workflow, pinned to the read step's commit, in place of a job with one step.
A recorded run shows the call posting the check and the comment from kept
rows. None with an agent in the calling job is recorded yet, so the job with
one step stays the default.`)}},
		{Heading: "What it can add", Body: []cli.Block{cli.Text(`--post-review adds post-review: "true" to the agent's step and the report's
step, so the agent's own answer is posted as a second comment. https://docs.costroid.com/review
says what that comment shows. With no --post-review, init asks at a terminal
before it writes a GitHub workflow for claude, codex, claude-code-action or
codex-action. Only y or yes posts the answer, and Enter leaves it off. Where
standard input or standard error is not a terminal, init does not ask and the
answer is not posted.

--receipts adds receipts: "true" to the report's step on GitHub. The report then
reads the newest comment of the pull request's author that costroid receipt
printed, and states what those sessions cost at list prices on a line of its
own, apart from the run's figure. No budget reads that line. Where nobody posted
one, the line says so. https://docs.costroid.com/receipt says what a receipt holds.

--platform-url names Costroid Platform's address. init prints the command that
sets it as the repository variable COSTROID_PLATFORM_URL, which the recipe's
ingest job reads, and with --existing the patch adds that ingest job. It also
writes .github/workflows/costroid-connect.yml, pinned as the recipe is, which
binds the owner to the platform from the default branch. With --existing the
patch creates that file, unless the repository holds one. https://docs.costroid.com/export says
what else the platform needs.

--skills writes .agents/skills/costroid/SKILL.md for Codex and
.claude/skills/costroid/SKILL.md for Claude Code: a skill that reads a run's
status and the costroid check's result. A skill file that exists is left as
it is.`)}},
		{Heading: "Opening the pull request", Body: []cli.Block{cli.Text(`--pr runs the commands that are left on GitHub, and prints each before it
runs it. It sets the agent's key as a repository secret unless gh secret list
names that secret already, then switches to the branch try-costroid, commits,
pushes, opens the pull request, watches its run and prints the URL of
Costroid's comment. The key goes to gh secret set on standard input, read
from the environment variable --key-env names, or else from a prompt on the
terminal that does not echo it. init never prints it, logs it or writes it to
a file. Where standard input is not a terminal, init does not ask: it lists
the secrets first, and where none is the key it refuses before it writes a
file, so a script passes --key-env. A repository secret takes
precedence over an organization secret of the same name, so --keep-org-secret
sets none and the run reads the organization's. It stops at the first command
that fails and lists the ones left. A workflow that init wrote before, and
that nothing changed or committed, goes into the commit as it is.`)}},
		{Heading: "The release it pins", Body: []cli.Block{cli.Text(`A development build belongs to no release, so it pins nothing and refuses.
go install at a release's tag records the release's version and no commit,
so init reads the commit that tag names on github.com with git ls-remote.
--action-ref names the commit of Costroid's action to pin on GitHub instead.`)}},
	},
	Environment: []cli.Block{cli.Rows{
		{"the variable --key-env names", "with --pr, the agent's key"},
	}},
	Exits: []cli.Row{
		{"0", "written, or the patch printed"},
		{"1", "the recipe breaks a rule, which is a defect in costroid"},
		cli.UsageExit,
		{"125", `the directory is in no git repository, costroid could not
read or write a file or refused to, or a command --pr runs failed`},
	},
	Docs: "install",
}.String()

const (
	githubHost         = "github"
	gitlabHost         = "gitlab"
	azureHost          = "azure"
	costroidActionPath = "Costroid/costroid/action"
	reportWorkflowPath = "Costroid/costroid/.github/workflows/report.yml"
	claudeCodeAction   = "anthropics/claude-code-action"
	codexAction        = "openai/codex-action"
	agentLabel         = "costroid-agent"
	addedStepID        = "claude"
	addedCodexStepID   = "codex"
	gitlabCI           = ".gitlab-ci.yml"
	subscriptionAuth   = "subscription"
	apiKeyAuth         = "api-key"
	// oidcAuth signs a plan in to the cloud with the CI job's ID token.
	oidcAuth = "oidc"

	// noAgent is the --agent of a workflow that prices a Terraform plan and
	// runs no agent. bicepRecipe and stackRecipe take the place of its recipe
	// in a repository that deploys Bicep or CloudFormation, and pulumiRecipe in
	// one that deploys Pulumi.
	noAgent      = "none"
	bicepRecipe  = "github-bicep-what-if.yml"
	stackRecipe  = "github-cloudformation-change-set.yml"
	pulumiRecipe = "github-pulumi-preview.yml"
	// kubernetesRecipe takes its place in a repository that holds Kubernetes
	// manifests and none of the others.
	kubernetesRecipe = "github-kubernetes.yml"

	// pullRequestOnly is the report job's condition in a patch of a workflow
	// that no person's words start, so no other event starts a runner for it.
	// reportCondition has the one of the others.
	pullRequestOnly = "always() && github.event_name == 'pull_request'"

	// subscriptionBasis is what a run on a Claude subscription's token reads.
	subscriptionBasis = "Figures will read List-equivalent, not billed: a subscription sends no bill for its tokens."
)

// initRecipes names the shipped recipe for each host and agent.
var initRecipes = map[string]map[string]string{
	githubHost: {
		"claude":             "github-claude-code.yml",
		"codex":              "github-codex.yml",
		"claude-code-action": "github-claude-code-action.yml",
		"codex-action":       "github-codex-action.yml",
		"claude-agent-sdk":   "github-claude-agent-sdk.yml",
		"codex-sdk":          "github-codex-sdk.yml",
		noAgent:              "github-terraform-plan.yml",
	},
	gitlabHost: {
		"claude": "gitlab-ci.yml",
		"codex":  "gitlab-ci.yml",
		noAgent:  "gitlab-ci.yml",
	},
	azureHost: {noAgent: "azure-pipelines.yml"},
}

// templatePlans names, for each recipe that prices what a repository deploys
// with on GitHub, the plan the one template of GitLab, and the one of Azure
// Pipelines, prices in its place.
var templatePlans = map[string]string{
	bicepRecipe:  "bicep",
	stackRecipe:  "cloudformation",
	pulumiRecipe: "pulumi",
}

// The plans those two price in any other repository: Terraform's own, and that
// of Terragrunt where it runs Terraform. kubernetesPlan is what they read where
// there is nothing to price and there are manifests.
const (
	terraformPlan  = "terraform"
	terragruntPlan = "terragrunt"
	kubernetesPlan = "kubernetes"
)

// sdkProgram is the program an SDK recipe runs, and sdkLockFile the lock file
// npm ci installs its packages from, each from the repository's root.
const (
	sdkProgram  = "agent/review.mjs"
	sdkLockFile = "agent/package-lock.json"
)

// sdkPrograms says, for each recipe that runs a program on an agent's SDK,
// what the program must do for the run to be read. %s is the budget the
// recipe passes to --budget-usd.
var sdkPrograms = map[string]string{
	"claude-agent-sdk": "The program holds its own budget in maxBudgetUsd: set it to %s, the figure the recipe passes to --budget-usd, so the report states the budget the program held. It must leave persistSession on, because the rows come from the sessions Claude Code writes in CLAUDE_CONFIG_DIR.",
	"codex-sdk":        "The run stops the program at %s, the figure the recipe passes to --budget-usd. The program must leave CODEX_HOME as the recipe sets it, because the rows come from the threads Codex writes there.",
}

// sdkOutput says where an SDK program's output goes, and what it must keep
// out of the job's log.
const sdkOutput = "Print the program's output on standard output: the recipe keeps it in a file on the runner, and Costroid does not read it. Standard error reaches the job's log, which a public repository shows to anyone, so print nothing there that the agent read or wrote. https://docs.costroid.com/sdk says more."

// recipeBudget finds the budget a recipe passes to costroid run.
var recipeBudget = regexp.MustCompile(`--budget-usd ([0-9]+(?:\.[0-9]+)?)\b`)

// initOut is where each host reads the file init writes, from the root.
var initOut = map[string]string{
	githubHost: ".github/workflows/costroid.yml",
	gitlabHost: ".gitlab/costroid.yml",
	azureHost:  ".azuredevops/costroid.yml",
}

// hostNames is each host as its own pages write it.
var hostNames = map[string]string{githubHost: "GitHub", gitlabHost: "GitLab", azureHost: "Azure DevOps"}

// gitlabKeys names the provider key each agent reads on GitLab, where the
// template takes it from the job's environment.
var gitlabKeys = map[string]string{"claude": "ANTHROPIC_API_KEY", "codex": "CODEX_API_KEY"}

// gitlabPrograms names the program each agent of the one GitLab template runs.
var gitlabPrograms = map[string]string{"claude": "Claude Code", "codex": "Codex"}

// agentActions are the agents' own actions that --existing reads a run of,
// each with the agent name init knows it by and the id it gives a step that
// has none.
var agentActions = []agentAction{
	{uses: claudeCodeAction, agent: "claude-code-action", stepID: addedStepID},
	{uses: codexAction, agent: "codex-action", stepID: addedCodexStepID},
}

type agentAction struct {
	uses, agent, stepID string
}

// reservedKeys are the schema's top-level keys that this release reads
// nothing from, so the costroid.yml init writes leaves them out.
var reservedKeys = []string{"budget_owner", "assumptions", "catalog", "agents"}

var (
	releaseVersion   = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+([-.][0-9A-Za-z.-]+)?$`)
	fullSHA          = regexp.MustCompile(`^[0-9a-f]{40}$`)
	actionPin        = regexp.MustCompile(regexp.QuoteMeta(costroidActionPath) + `@[0-9a-f]{40}(?: #[^\n]*)?`)
	workflowPin      = regexp.MustCompile(regexp.QuoteMeta(reportWorkflowPath) + `@[0-9a-f]{40}(?: #[^\n]*)?`)
	gitlabVersion    = regexp.MustCompile(`(?m)^( +COSTROID_VERSION: ).*$`)
	gitlabCommit     = regexp.MustCompile(`(?m)^( +COSTROID_COMMIT: ).*$`)
	gitlabAgent      = regexp.MustCompile(`(?m)^( +COSTROID_AGENT: ).*$`)
	gitlabPlan       = regexp.MustCompile(`(?m)^( +COSTROID_PLAN: ).*$`)
	azurePlanDefault = regexp.MustCompile(`(?m)^( +- name: plan\n +type: string\n +default: ).*$`)
	gitlabBudget     = regexp.MustCompile(`(?m)^ +COSTROID_BUDGET_USD: "?([0-9]+(?:\.[0-9]+)?)"?$`)
	agentStage       = regexp.MustCompile(`(?m)^( +)stage: (?:run|read)\n`)
	reportStage      = regexp.MustCompile(`(?m)^( +)stage: report\n`)
	// reportCalled is a job's call of the report workflow, up to its inputs.
	reportCalled = regexp.MustCompile(`(?m)^( +)uses: ` + regexp.QuoteMeta(reportWorkflowPath) + `@[^\n]*\n +with:\n`)
	variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	plainAmount  = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)?$`)
	secretName   = regexp.MustCompile(`\$\{\{\s*secrets\.([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)
	apiKeyInput  = regexp.MustCompile(`(?m)^( +)anthropic_api_key: \$\{\{ secrets\.ANTHROPIC_API_KEY \}\}$`)
	// copyInstruction is a recipe header's sentence that tells a reader where
	// to copy the file, which init has done.
	copyInstruction = regexp.MustCompile(`Copy (?:to|into) .*?(?:\.(?: |$)|, then )`)
	// headerClause is the clause a recipe's header opens with: what the
	// recipe runs or reads, before what it does with the cost.
	headerClause = regexp.MustCompile(`^(.+?)(?:, then | and records |\.(?: |$))`)
)

var (
	errNoRepository = cli.Stopped("this directory is in no git repository", "init writes at a repository's root.", "Run costroid init inside your repository.")
	errNoGit        = cli.Stopped("git is not on PATH", "init writes at a git repository's root.", "Install git, then run costroid init again.")
)

// buildInfo is the release this binary belongs to: what the linker stamped,
// or what the go command recorded. tagCommit reads the commit a release's tag
// names, for a build that records its version and no commit, as go install's
// does.
type buildInfo struct {
	version, commit string
	tagCommit       func(tag string) (string, error)
}

// pin is the commit init pins Costroid to, and the release it belongs to.
// version is empty when --action-ref named the commit. fromTag is set when
// init read the commit from the release's tag.
type pin struct {
	commit, version string
	fromTag         bool
}

// uses names Costroid's action at this pin, and reportWorkflow the report
// workflow at the same commit, with the same note.
func (p pin) uses() string {
	return p.at(costroidActionPath)
}

func (p pin) reportWorkflow() string {
	return p.at(reportWorkflowPath)
}

func (p pin) at(path string) string {
	if p.version == "" {
		return path + "@" + p.commit + " # set by costroid init --action-ref"
	}
	return path + "@" + p.commit + " # v" + p.version
}

// tree is the git ref of Costroid's repository at this pin: the release's
// tag, or the commit --action-ref named.
func (p pin) tree() string {
	if p.version == "" {
		return p.commit
	}
	return "v" + p.version
}

func (p pin) String() string {
	if p.version == "" {
		return "pinned to " + p.commit + ", which --action-ref named"
	}
	if p.fromTag {
		return "pinned to v" + p.version + " at " + p.commit + ", the commit its tag names on " + repositoryURL
	}
	return "pinned to v" + p.version + " at " + p.commit
}

// repository is where init runs: the root of the working tree, and the
// directory the command was started in, inside it. noRemote is set when git
// lists no remote for it, so the push init prints has nowhere to go.
type repository struct {
	root, dir string
	noRemote  bool
}

// place reads a path as the shell that started init would, and returns it
// relative to the root. A path outside the root is refused.
func (r repository) place(name string) (string, error) {
	full := name
	if !filepath.IsAbs(full) {
		full = filepath.Join(r.dir, name)
	}
	relative, err := filepath.Rel(r.root, full)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s is outside the repository: name a file under its root", name)
	}
	return relative, nil
}

func (r repository) file(relative string) string {
	return filepath.Join(r.root, relative)
}

// locate finds the repository a command was started in.
type locate func() (repository, error)

func initCommand(ctx context.Context, args []string, std stdio) int {
	stdout, stderr := std.stdout, std.stderr
	// A build that records no commit reads it from the tag on github.com, and
	// says so before it waits there.
	tagCommit := func(tag string) (string, error) {
		cli.Say(stderr, "costroid: asking github.com for the commit of %s\n", tag)
		return remoteTagCommit(tag)
	}
	settings := prDefaults
	settings.ended = ctx.Done()
	return initRepository(locateRepository, buildInfo{version: version, commit: commit, tagCommit: tagCommit}, costroid.Recipes, settings, args, stdout, stderr)
}

// locateRepository asks git for the root of the working tree the current
// directory is in, and whether it has a remote.
func locateRepository() (repository, error) {
	dir, err := os.Getwd()
	if err != nil {
		return repository{}, fmt.Errorf("read the current directory: %w", err)
	}
	return locateIn(dir)
}

// locateIn is locateRepository for the working tree dir is in.
func locateIn(dir string) (repository, error) {
	command := exec.Command("git", "rev-parse", "--show-toplevel")
	command.Dir = dir
	output, err := command.Output()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		return repository{}, errNoRepository
	case errors.Is(err, exec.ErrNotFound):
		return repository{}, errNoGit
	case err != nil:
		return repository{}, fmt.Errorf("find the repository's root with git: %w", err)
	}
	root, err := filepath.EvalSymlinks(strings.TrimSpace(string(output)))
	if err != nil {
		return repository{}, fmt.Errorf("read the repository's root: %w", err)
	}
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		return repository{}, fmt.Errorf("read the current directory: %w", err)
	}
	remotes, err := gitOutput(root, "remote")
	return repository{root: root, dir: dir, noRemote: err == nil && strings.TrimSpace(remotes) == ""}, nil
}

// initRepository runs init in the repository find returns, with the recipes
// recipes holds under recipes/, and with pr for what --pr reads beyond the
// arguments.
func initRepository(find locate, build buildInfo, recipes fs.FS, pr prSettings, args []string, stdout, stderr io.Writer) int {
	flags, err := parseInit(args, stdout, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return cli.Fail(stderr, cli.Mistaken("init", err))
	}
	repo, err := find()
	if err != nil {
		return cli.Fail(stderr, err)
	}
	if flags.ci == jenkinsCI {
		return initJenkins(repo, flags, build, recipes, stderr)
	}
	if server := onServer(repo, flags); server != "" {
		return initServer(repo, flags, build, recipes, server, stderr)
	}
	flags, switched, err := resolveTarget(repo, flags, recipes)
	if err != nil {
		return cli.Fail(stderr, err)
	}
	release, err := resolvePin(build, flags.actionRef, flags.host)
	if err != nil {
		return cli.Fail(stderr, err)
	}
	if switched {
		cli.Say(stderr, "costroid: %s already runs %s, so init prints the patch that reports from it, as --existing %s does\n", filepath.ToSlash(flags.existing), actionFor(flags.agent).uses, filepath.ToSlash(flags.existing))
	}
	for _, workflow := range flags.later {
		cli.Say(stderr, "costroid: %s runs an agent too: once this patch is in, costroid init github --existing %s prints the one for it\n", workflow, workflow)
	}
	if flags.existing != "" && flags.host != azureHost {
		return printExistingPatch(repo, flags, release, recipes, stdout, stderr)
	}
	return writeRecipe(repo, flags, release, recipes, pr, stdout, stderr)
}

type initFlags struct {
	host, ci, agent, auth, out, existing, actionRef string
	keyEnv, platformURL, budgetUSD                  string
	force, postReview, receipts, skills             bool
	pr, keepOrg                                     bool
	reportWorkflow                                  bool
	// reviewStated says --post-review was given, as true or as false.
	reviewStated bool
	// plan is what the template of GitLab or of Azure Pipelines prices with
	// no agent, which init reads from the repository.
	plan string
	// own are the jobs of .gitlab-ci.yml that plan, where the template prices
	// their plan in place of one it makes.
	own []gitlabJob
	// directory is the one the repository runs Terraform in, or empty when init
	// cannot tell. terraform is what init found, and settings what the recipe of
	// GitHub takes from it.
	directory string
	terraform foundTerraform
	settings  terraformSettings
	// later are the workflows that run an agent too, where init prints the
	// patch of one of them.
	later []string
	// stack is what init found of the CloudFormation a repository deploys.
	stack foundStack
	// cluster is what init found of the Kubernetes manifests, and clusterToo
	// says that the file it writes prices something else.
	cluster    foundKubernetes
	clusterToo bool
	// file is the path of the file init writes, from the repository's root.
	file string
	// planner is the workflow of the repository that plans pull requests
	// already, empty where none does.
	planner string
	// beside is the same where one workflow reads them and plans too.
	beside foundKubernetes
}

func parseInit(args []string, stdout, stderr io.Writer) (initFlags, error) {
	set := flag.NewFlagSet("init", flag.ContinueOnError)
	var flags initFlags
	var host string
	set.StringVar(&host, "host", "", "the host the recipe runs on")
	set.StringVar(&flags.ci, "ci", "", "the build system the pipeline runs on, where it is not the host's own: jenkins")
	set.StringVar(&flags.agent, "agent", "", "the agent the recipe runs or reads")
	set.StringVar(&flags.auth, "auth", "", "how the agent signs in: api-key or subscription; with --agent none, oidc signs the plan in to your cloud with no stored key")
	set.StringVar(&flags.out, "out", "", "the file to write the recipe to")
	set.StringVar(&flags.existing, "existing", "", "a workflow to print a patch for")
	set.StringVar(&flags.actionRef, "action-ref", "", "the commit of Costroid's action to pin")
	set.BoolVar(&flags.force, "force", false, "replace a file that exists")
	set.BoolVar(&flags.postReview, "post-review", false, "post the agent's answer as a second comment")
	set.BoolVar(&flags.receipts, "receipts", false, "have the report state the agent sessions developers ran on their own machines")
	set.StringVar(&flags.platformURL, "platform-url", "", "Costroid Platform's address, for the ingest job")
	set.BoolVar(&flags.skills, "skills", false, "write the skill for Codex and Claude Code")
	set.BoolVar(&flags.pr, "pr", false, "run the commands that are left and open the pull request")
	set.StringVar(&flags.keyEnv, "key-env", "", "the environment variable that holds the agent's key, for --pr")
	set.BoolVar(&flags.keepOrg, "keep-org-secret", false, "set no repository secret, so the run reads the organization's, for --pr")
	set.StringVar(&flags.budgetUSD, "budget-usd", "", "the cap in USD --existing adds to claude_args that hold none")
	set.BoolVar(&flags.reportWorkflow, "report-workflow", false, "write the --existing patch's report job as one call to Costroid's report workflow")
	// With the host first, any word after the flags is one too many, and the
	// line below says so of that word. With the flags first, a flag after the
	// host is shown where it goes.
	parse := parseFlags
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		flags.host, args = args[0], args[1:]
		parse = parseLeadingFlags
	}
	if err := parse(set, args, initHelp, stdout, stderr); err != nil {
		return flags, err
	}
	set.Visit(func(given *flag.Flag) { flags.reviewStated = flags.reviewStated || given.Name == "post-review" })
	rest := set.Args()
	if flags.host == "" && len(rest) > 0 {
		flags.host, rest = rest[0], rest[1:]
	}
	if len(rest) > 0 {
		return flags, fmt.Errorf("unexpected %q: init takes one host", rest[0])
	}
	switch {
	case host == "":
	case flags.host != "" && flags.host != host:
		return flags, fmt.Errorf("the host is %s or --host %s, not both", flags.host, host)
	default:
		flags.host = host
	}
	if flags.platformURL != "" {
		origin, err := platformOrigin(flags.platformURL)
		if err != nil {
			return flags, err
		}
		flags.platformURL = origin
	}
	return flags, flags.check()
}

// check refuses flags that cannot go together, before init reads the
// repository.
func (f initFlags) check() error {
	if err := f.checkCI(); err != nil {
		return err
	}
	_, known := initRecipes[f.host]
	switch {
	case f.host != "" && !known:
		return fmt.Errorf("the host is github, gitlab or azure, not %q", f.host)
	case f.auth != "" && f.auth != apiKeyAuth && f.auth != subscriptionAuth && f.auth != oidcAuth:
		return fmt.Errorf("--auth is %s, %s or %s, not %q", apiKeyAuth, subscriptionAuth, oidcAuth, f.auth)
	case f.host == azureHost && f.existing != "" && f.out != "":
		return errors.New("--existing on azure writes two templates that the pipeline calls by their paths, so --out does not apply")
	case f.host != azureHost && f.existing != "" && (f.out != "" || f.force):
		return errors.New("--existing writes nothing, so --out and --force do not apply")
	case f.existing != "" && f.auth != "":
		return errors.New("--existing keeps the sign-in the workflow has, so --auth does not apply")
	case f.existing != "" && (f.pr || f.skills):
		return errors.New("--existing writes nothing, so --pr and --skills do not apply")
	case f.keyEnv != "" && !f.pr:
		return errors.New("--key-env names the key --pr sets as a secret, so it needs --pr")
	case f.keepOrg && !f.pr:
		return errors.New("--keep-org-secret stops --pr from setting the key, so it needs --pr")
	case f.keepOrg && f.keyEnv != "":
		return errors.New("--keep-org-secret sets no key, so --key-env does not apply")
	case f.keyEnv != "" && !variableName.MatchString(f.keyEnv):
		return fmt.Errorf("--key-env names an environment variable, such as ANTHROPIC_API_KEY, not %q", f.keyEnv)
	case f.budgetUSD != "" && (!plainAmount.MatchString(f.budgetUSD) || strings.Trim(f.budgetUSD, "0.") == ""):
		return fmt.Errorf(budgetForm, f.budgetUSD)
	}
	return nil
}

// checkHost refuses what only GitHub takes, once the host is known.
func (f initFlags) checkHost() error {
	if f.host == githubHost {
		return nil
	}
	switch {
	case f.host == azureHost && f.platformURL != "":
		return errors.New("--platform-url sets a GitHub repository variable, and the pipeline on Azure DevOps sends nothing to Costroid Platform")
	case f.host == azureHost && f.skills:
		return errors.New("--skills writes a skill that reads a coding agent's run, and the pipeline on Azure DevOps runs no agent")
	case f.pr:
		return errors.New("--pr opens a pull request with gh, which works on GitHub alone")
	case f.postReview:
		return errors.New("--post-review posts the agent's answer on GitHub alone")
	case f.receipts:
		return errors.New("--receipts has the report read receipts, which it does on GitHub alone")
	case f.platformURL != "":
		return errors.New("--platform-url sets a GitHub repository variable: on GitLab, set the CI/CD variables https://docs.costroid.com/export lists")
	}
	return nil
}

// resolveTarget settles the host, the agent and the workflow --existing
// reads, from the flags and the repository. It reports whether a workflow
// the repository already has switched init to --existing. A command line
// that names no agent, or neither the host nor the agent where the remote
// names no host, is refused once, with the agents the recipes hold.
func resolveTarget(repo repository, flags initFlags, recipes fs.FS) (initFlags, bool, error) {
	if flags.host == "" && flags.existing != "" {
		flags.host = githubHost
	}
	if flags.host == "" {
		host, err := remoteHost(repo.root)
		switch {
		case err != nil && flags.agent == "":
			return flags, false, neitherNamed(recipes, repo.root, err)
		case err != nil:
			return flags, false, fmt.Errorf("name the host, github, gitlab or azure: %w", err)
		}
		flags.host = host
	}
	agents := initRecipes[flags.host]
	switched := false
	if flags.host == azureHost && flags.existing != "" {
		placed, err := repo.place(flags.existing)
		if err != nil {
			return flags, false, err
		}
		flags.agent, flags.existing = cmp.Or(flags.agent, noAgent), placed
	} else if flags.existing != "" {
		placed, err := repo.place(flags.existing)
		if err != nil {
			return flags, false, err
		}
		flags.existing = placed
	} else if flags.host == githubHost && flags.agent == "" {
		found, err := existingWorkflows(repo.root)
		if err != nil {
			return flags, false, err
		}
		if len(found) > 1 {
			// The one a push to a pull request starts runs on each of them, so it
			// comes first, and init names the others.
			if started := slices.DeleteFunc(slices.Clone(found), func(w existingWorkflow) bool { return !w.onPullRequest }); len(started) == 1 {
				for _, workflow := range found {
					if workflow.path != started[0].path {
						flags.later = append(flags.later, filepath.ToSlash(workflow.path))
					}
				}
				found = started
			}
		}
		switch len(found) {
		case 0:
		case 1:
			flags.existing, flags.agent, switched = found[0].path, found[0].action.agent, true
		default:
			names := make([]string, len(found))
			for i, workflow := range found {
				names[i] = filepath.ToSlash(workflow.path)
			}
			return flags, false, cli.Mistaken("init", fmt.Errorf("%s each run an agent's action: name the one to report from with --existing", joinNames(names)))
		}
	}
	switch {
	case flags.existing != "" && flags.host == azureHost && flags.agent == noAgent && flags.budgetUSD == "" && !flags.reportWorkflow:
		return flags, false, cli.Mistaken("init", flags.checkHost())
	case flags.existing != "" && flags.host != githubHost:
		return flags, false, cli.Mistaken("init", fmt.Errorf("--existing reads a GitHub workflow that runs claude-code-action or codex-action, and the host is %s", flags.host))
	case flags.existing != "" && flags.agent != "" && actionFor(flags.agent).uses == "":
		return flags, false, cli.Mistaken("init", errors.New("--existing reads a GitHub workflow that runs claude-code-action or codex-action: pass one of those to --agent, or no --agent"))
	case flags.existing == "" && flags.budgetUSD != "":
		return flags, false, cli.Mistaken("init", errors.New("--budget-usd sets the cap the --existing patch adds to claude_args: the recipes init writes hold their own"))
	case flags.existing == "" && flags.reportWorkflow:
		return flags, false, cli.Mistaken("init", errors.New("--report-workflow writes the report job of the --existing patch: the recipes init writes hold their own"))
	case switched && (flags.pr || flags.skills):
		return flags, false, cli.Mistaken("init", fmt.Errorf("%s already runs %s, and init reads it as --existing does, which writes nothing: pass --agent to write a new workflow with --pr or --skills", filepath.ToSlash(flags.existing), actionFor(flags.agent).uses))
	case flags.existing != "":
		return flags, switched, cli.Mistaken("init", errors.Join(flags.checkAuth(), flags.checkHost()))
	case flags.agent == "":
		return flags, false, agentNotNamed(recipes, repo.root, flags.host)
	case agents[flags.agent] == "":
		return flags, false, cli.Mistaken("init", fmt.Errorf("--agent on %s is one of %s, not %q", flags.host, agentNames(agents), flags.agent))
	}
	return flags, false, errors.Join(cli.Mistaken("init", errors.Join(flags.checkAuth(), flags.checkHost(), flags.checkNoAgent())), flags.checkProgram(repo))
}

// checkNoAgent refuses what only a workflow with an agent takes.
func (f initFlags) checkNoAgent() error {
	switch {
	case f.agent != noAgent:
		return nil
	case f.postReview:
		return errors.New("--post-review posts the agent's answer, and --agent none runs no agent")
	case f.pr:
		return errors.New("--pr sets an agent's key and opens the pull request, and a plan needs your cloud's credential first: run init without --pr")
	}
	return nil
}

// checkProgram refuses what an SDK recipe cannot do. Costroid does not read
// the program's output, so it has no answer to post. --pr pushes a run that
// starts the program, so the program's lock file must be in the repository.
func (f initFlags) checkProgram(repo repository) error {
	if sdkPrograms[f.agent] == "" {
		return nil
	}
	if f.postReview {
		return cli.Mistaken("init", fmt.Errorf("--post-review posts the agent's answer, and Costroid does not read what a program on --agent %s prints", f.agent))
	}
	if !f.pr {
		return nil
	}
	switch _, err := os.Stat(repo.file(filepath.FromSlash(sdkLockFile))); {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("--pr opens a pull request whose run installs the program's packages from %s, and the repository has none: add the program at %s, or run init without --pr and change the path in the recipe", sdkLockFile, sdkProgram)
	case err != nil:
		return fmt.Errorf("read %s: %w", sdkLockFile, err)
	}
	return nil
}

func (f initFlags) checkAuth() error {
	if f.auth == subscriptionAuth && (f.host != githubHost || f.agent != "claude-code-action") {
		return errors.New("--auth subscription writes the claude-code-action recipe: pass github --agent claude-code-action, because the other recipes run the agent on an API key")
	}
	return f.checkOIDC()
}

func actionFor(agent string) agentAction {
	for _, action := range agentActions {
		if action.agent == agent {
			return action
		}
	}
	return agentAction{}
}

func agentNames(agents map[string]string) string {
	names := make([]string, 0, len(agents))
	for name := range agents {
		names = append(names, name)
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}

// agentNotNamed is the mistake of a command line with a host and no agent:
// it lists the host's agents, and init chooses none.
func agentNotNamed(recipes fs.FS, root, host string) error {
	choices, err := agentChoices(recipes, root, host)
	if err != nil {
		return err
	}
	return cli.Mistaken("init", cli.Stopped("name the agent with --agent", choices...))
}

// neitherNamed refuses a command line that names neither the host nor the
// agent, in a repository whose remote names no host, for the reason given.
// One refusal asks for both and lists each host's agents.
func neitherNamed(recipes fs.FS, root string, reason error) error {
	choices, err := agentChoices(recipes, root, githubHost, gitlabHost, azureHost)
	if err != nil {
		return err
	}
	return cli.Stopped("name the host and the agent: "+cli.Plain(reason), append(choices, cli.Usage("init"))...)
}

// agentChoices lists the agents init writes a recipe for on each host, each
// once: under the key its recipe reads, on one line beside what the recipe's
// header says it does. The list ends on the command that suits the repository
// at root on the first host.
func agentChoices(recipes fs.FS, root string, hosts ...string) ([]string, error) {
	var lines []string
	for _, host := range hosts {
		var keys []string
		agents := map[string][]string{}
		does := map[string]string{}
		for _, agent := range slices.Sorted(maps.Keys(initRecipes[host])) {
			name := initRecipes[host][agent]
			source, err := fs.ReadFile(recipes, path.Join("recipes", name))
			if err != nil {
				return nil, fmt.Errorf("read the shipped recipe: %w", err)
			}
			does[agent] = recipeDoes(source)
			if agent == noAgent {
				// GitLab names the request in its own words.
				does[agent] = "Prices a pull request's Terraform plan, Pulumi, Bicep or CloudFormation"
				if host == gitlabHost {
					does[agent] = strings.Replace(does[agent], "pull", "merge", 1)
				}
				continue
			}
			key := gitlabKeys[agent]
			if host == githubHost {
				secrets := secretNames(source)
				if len(secrets) == 0 {
					return nil, fmt.Errorf("recipes/%s reads no key, which is a defect in costroid", name)
				}
				key = secrets[0]
			}
			if !slices.Contains(keys, key) {
				keys = append(keys, key)
			}
			agents[key] = append(agents[key], agent)
			if host == gitlabHost {
				does[agent] = strings.Replace(does[agent], "Claude Code or Codex", gitlabPrograms[agent], 1)
			}
		}
		for _, key := range keys {
			lines = append(lines, fmt.Sprintf("Agents on %s that read %s:", host, key))
			widest := 0
			for _, agent := range agents[key] {
				widest = max(widest, len(agent))
			}
			for _, agent := range agents[key] {
				lines = append(lines, fmt.Sprintf("  %-*s  %s", widest, agent, does[agent]))
			}
		}
		if does[noAgent] != "" {
			lines = append(lines, fmt.Sprintf("With no agent and no model key on %s:", host), fmt.Sprintf("  %s  %s", noAgent, does[noAgent]))
		}
	}
	command, prices := suggestedInit(root, hosts[0])
	if prices != "" {
		lines = append(lines, "This repository holds "+prices+", and nothing in it names a coding agent.")
	}
	return append(lines, "Example:", "  "+command), nil
}

// initExample is the command that writes the recipe for Claude Code on host,
// or the one that runs no agent where a host has no other.
func initExample(host string) string {
	if initRecipes[host]["claude"] == "" {
		return "costroid init " + host + " --agent " + noAgent
	}
	return "costroid init " + host + " --agent claude"
}

// recipeDoes is what a recipe's header says the recipe does, up to what it
// does with the cost, which every recipe reports.
func recipeDoes(recipe []byte) string {
	header, _ := recipeHeader(recipe)
	if clause := headerClause.FindStringSubmatch(header); clause != nil {
		return clause[1]
	}
	return header
}

// remoteHost is the host the repository's remote names: origin's, or the
// only remote's.
func remoteHost(root string) (string, error) {
	name, address, err := remoteAddress(root)
	if err != nil {
		return "", err
	}
	server := remoteServer(address)
	switch {
	case onAzure(address):
		return azureHost, nil
	case strings.Contains(server, githubHost):
		return githubHost, nil
	case strings.Contains(server, gitlabHost):
		return gitlabHost, nil
	}
	return "", fmt.Errorf("the remote %s names none of them", name)
}

// remoteAddress is the name of that remote and its address.
func remoteAddress(root string) (name, address string, err error) {
	name, err = remoteName(root)
	if err != nil {
		return "", "", err
	}
	address, err = gitOutput(root, "remote", "get-url", name)
	if err != nil {
		return "", "", fmt.Errorf("git could not read the remote %s: %w", name, err)
	}
	return name, strings.TrimSpace(address), nil
}

// onAzure says whether a remote's address is one of Azure Repos, on Azure
// DevOps or on a server of its own. An organization there may hold another
// host's name.
func onAzure(address string) bool {
	_, azure := vcs.ParseAzure(address)
	return azure || strings.Contains(address, "/_git/")
}

// remoteName is the remote init reads the host from and --pr pushes to:
// origin, or the only remote.
func remoteName(root string) (string, error) {
	listed, err := gitOutput(root, "remote")
	if err != nil {
		return "", fmt.Errorf("git could not list the remotes: %w", err)
	}
	names := strings.Fields(listed)
	switch {
	case slices.Contains(names, "origin"):
		return "origin", nil
	case len(names) == 1:
		return names[0], nil
	case len(names) == 0:
		return "", errors.New("the repository has no remote")
	}
	return "", fmt.Errorf("the repository has %d remotes and none is origin", len(names))
}

// remoteServer is the lower-case host name of a remote's address, as a URL or
// in the user@host:path form.
func remoteServer(address string) string {
	if parsed, err := url.Parse(address); err == nil && parsed.Host != "" {
		return strings.ToLower(parsed.Hostname())
	}
	if _, after, found := strings.Cut(address, "@"); found {
		address = after
	}
	server, _, _ := strings.Cut(address, ":")
	return strings.ToLower(server)
}

func gitOutput(root string, args ...string) (string, error) {
	command := exec.Command("git", append([]string{"-C", root}, args...)...)
	output, err := command.Output()
	return string(output), err
}

// untracked reports a file of the repository at root that git does not
// track: git ls-files exits 1 on a path it does not know. A git that cannot
// be run, or that fails another way, reports nothing, so init then leaves
// the file out as it did.
func untracked(root, file string) bool {
	_, err := gitOutput(root, "ls-files", "--error-unmatch", "--", file)
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 1
}

// existingWorkflow is a workflow that runs an agent's own action.
type existingWorkflow struct {
	path          string
	action        agentAction
	onPullRequest bool
}

// existingWorkflows lists the workflows under .github/workflows that run one
// agent's action and do not call Costroid's yet, by path from the root.
func existingWorkflows(root string) ([]existingWorkflow, error) {
	directory := filepath.Join(".github", "workflows")
	entries, err := os.ReadDir(filepath.Join(root, directory))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the workflows: %w", err)
	}
	var found []existingWorkflow
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || (!strings.HasSuffix(name, ".yml") && !strings.HasSuffix(name, ".yaml")) {
			continue
		}
		source, err := os.ReadFile(filepath.Join(root, directory, name))
		if err != nil {
			return nil, fmt.Errorf("read the workflows: %w", err)
		}
		if bytes.Contains(source, []byte(costroidActionPath+"@")) {
			continue
		}
		var document yaml.Node
		if yaml.Unmarshal(source, &document) != nil || len(document.Content) != 1 {
			continue
		}
		_, jobs := mappingPair(document.Content[0], "jobs")
		if steps := agentSteps(jobs, ""); len(steps) > 0 {
			found = append(found, existingWorkflow{path: filepath.Join(directory, name), action: steps[0].action, onPullRequest: startsOnPush(source)})
		}
	}
	return found, nil
}

// resolvePin finds the commit to pin: --action-ref's, or the release's this
// binary was built from. A binary that names no release pins nothing. A
// release build that records no commit, as go install's, takes the commit its
// tag names.
func resolvePin(build buildInfo, actionRef, host string) (pin, error) {
	if actionRef != "" {
		if host != githubHost {
			return pin{}, cli.Mistaken("init", fmt.Errorf("--action-ref names a commit of Costroid's GitHub action, and the %s template installs a release by its version", hostNames[host]))
		}
		if !fullSHA.MatchString(actionRef) || strings.Trim(actionRef, "0") == "" {
			return pin{}, cli.Mistaken("init", fmt.Errorf("--action-ref must be a full commit SHA, 40 lowercase hex characters, not %q", actionRef))
		}
		return pin{commit: actionRef}, nil
	}
	fix := "run a released costroid"
	if host == githubHost {
		fix += ", or name the commit to pin with --action-ref <40 hex>"
	}
	if !releaseVersion.MatchString(build.version) {
		return pin{}, fmt.Errorf("this is a development build, version %s, which belongs to no release, so init pins nothing: %s", build.version, fix)
	}
	release := strings.TrimPrefix(build.version, "v")
	if build.commit == "" && build.tagCommit != nil {
		tagged, err := build.tagCommit("v" + release)
		if err != nil {
			return pin{}, fmt.Errorf("this build of %s records no commit, and %w, so init pins nothing: %s", build.version, err, fix)
		}
		if !fullSHA.MatchString(tagged) {
			return pin{}, fmt.Errorf("this build of %s records no commit, and its tag names %q, which is not a commit SHA, so init pins nothing: %s", build.version, tagged, fix)
		}
		return pin{commit: tagged, version: release, fromTag: true}, nil
	}
	if !fullSHA.MatchString(build.commit) {
		return pin{}, fmt.Errorf("this build of %s records no commit, so init pins nothing: %s", build.version, fix)
	}
	return pin{commit: build.commit, version: release}, nil
}

// written is a file init wrote or changed, by path from the root.
type written struct {
	path, line string
}

func writeRecipe(repo repository, flags initFlags, release pin, recipes fs.FS, pr prSettings, stdout, stderr io.Writer) int {
	if flags.pricesOwnPlan(repo) {
		return writeOwnPlan(repo, flags, release, recipes, stderr)
	}
	// What init says about what it wrote and what is left goes to standard
	// error, as its patch's notes do, and --quiet drops it. At a terminal a
	// line under costroid's name is wrapped for the person there.
	said := cli.NotesFor(stderr)
	name := initRecipes[flags.host][flags.agent]
	if flags.pricesOwnGitLabPlan(repo) {
		flags.plan, flags.own = ownPlanName, gitlabPlanners(repo.root)
	} else if flags.agent == noAgent {
		deployed := deployedWith(repo.root)
		if flags.host != githubHost {
			flags.plan = cmp.Or(templatePlans[deployed], terraformPlan)
		} else {
			name = cmp.Or(deployed, name)
		}
		if deployed == stackRecipe {
			flags.stack = findStack(repo.root)
		}
		if deployed == "" {
			flags.terraform = findTerraform(repo.root)
		}
		if found := findKubernetes(repo.root); len(found.deployments) > 0 {
			reads := deployed == "" && (len(flags.terraform.directories) == 0 && !flags.terraform.terragrunt || flags.terraform.unpriced)
			if !reads && (flags.host == githubHost || deployed == "" && !flags.terraform.terragrunt) {
				found.besidePlan = true
				flags.beside = found
			} else if flags.clusterToo = !reads; reads {
				// Nothing signs in to a cloud.
				found.oidc = flags.auth == oidcAuth
				found.unpriced = flags.terraform.directories
				flags.cluster, flags.auth = found, ""
				if flags.host == githubHost {
					name = kubernetesRecipe
				} else {
					flags.plan = kubernetesPlan
				}
			}
		}
		if deployed == "" && len(flags.cluster.deployments) == 0 {
			flags.terraform.host, flags.terraform.beside = flags.host, len(flags.beside.deployments) > 0
			flags.directory = flags.terraform.directory()
			flags.settings = readPlan(repo.root, flags.terraform)
			if flags.host != githubHost && flags.terraform.terragrunt {
				flags.plan = terragruntPlan
			}
			if flags.host == githubHost && len(flags.terraform.modules) > 0 {
				// With no remote, the modules named with an SSH address still
				// need the token.
				_, address, _ := remoteAddress(repo.root)
				flags.settings.modules = readsModules(flags.terraform.modules, address)
			}
			if flags.host == githubHost && !flags.settings.hcp.plans && flags.auth != apiKeyAuth {
				if held := identityHeld(repo.root, flags.settings.cloud, flags.settings.azure); held.known() {
					flags.settings.held, flags.auth = held, oidcAuth
				} else if flags.auth == "" {
					flags.settings.held = held
				}
			}
			if flags.auth == oidcAuth {
				// The job signs in to the cloud, so it is the job that plans.
				flags.settings.hcp.plans = false
			}
			if len(flags.beside.deployments) > 0 {
				if flags.settings = flags.settings.besideCluster(); flags.settings.listed() {
					flags.directory = ""
				}
				if flags.host == gitlabHost {
					flags.plan = terraformPlan + " " + kubernetesPlan
				}
			}
		}
	}
	source, err := fs.ReadFile(recipes, path.Join("recipes", name))
	if err != nil {
		return cli.Fail(stderr, fmt.Errorf("read the shipped recipe: %w", err))
	}
	out := filepath.FromSlash(initOut[flags.host])
	if flags.out != "" {
		if out, err = repo.place(flags.out); err != nil {
			return cli.Fail(stderr, fmt.Errorf("--out %w", err))
		}
	}
	shown := filepath.ToSlash(out)
	flags.file = shown
	recipe, err := buildRecipe(name, source, release, flags)
	if err != nil {
		return cli.Fail(stderr, err)
	}
	staged := ""
	if flags.host == gitlabHost {
		own := readPipeline(repo.root)
		recipe, staged = own.inStage(recipe)
		if slices.Contains(own.variables, "TF_HTTP_ADDRESS") {
			// The plan's job gets it too, as every job of the pipeline does.
			flags.settings.missing = slices.DeleteFunc(flags.settings.missing, func(setting string) bool { return setting == "address" })
		}
	}
	if flags.host == gitlabHost && shown == gitlabCI {
		return cli.Fail(stderr, fmt.Errorf("--out %s would replace the pipeline that includes the template: name another file", gitlabCI))
	}
	if !keepsRules(shown, name, recipe, stderr) {
		return exitRejected
	}
	var posting []byte
	if flags.mayPostReview() {
		if posting, err = withReview(name, source, release, flags); err != nil {
			return cli.Fail(stderr, err)
		}
		if !keepsRules(shown, name, posting, stderr) {
			return exitRejected
		}
	}
	if flags.agent == noAgent && flags.host == githubHost {
		other, err := reportingWorkflow(repo.root, shown)
		if err != nil {
			return cli.Fail(stderr, err)
		}
		if other == "" && !flags.force && reportsAgent(repo.file(out)) {
			other = shown
		}
		if other != "" && len(flags.cluster.deployments) > 0 {
			return cli.Fail(stderr, fmt.Errorf("%s posts the costroid check already, and a second workflow would write over it: add the job that reads your manifests to that one, as https://docs.costroid.com/infrastructure#say-what-a-kubernetes-change-asks-for shows", other))
		}
		if other != "" && reportsAgent(repo.file(filepath.FromSlash(other))) {
			return printPlanPatch(repo, flags, release, other, recipe, stdout, stderr)
		}
		flags.planner = plansAlready(repo.root, shown)
		if other != "" {
			return cli.Fail(stderr, fmt.Errorf("%s posts the costroid check already, and a second workflow would write over it: add your plan to that one, as https://docs.costroid.com/infrastructure#beside-an-agents-workflow shows", other))
		}
	}
	kept, left := false, false
	if len(flags.own) > 0 {
		switch held, err := os.ReadFile(repo.file(out)); {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return cli.Fail(stderr, err)
		case bytes.Equal(held, recipe):
			left = true
		case !flags.force:
			return cli.Fail(stderr, notAsWritten([]string{shown}))
		}
	}
	if posting != nil && !flags.force && isWritten(repo.file(out), posting) {
		// An earlier init asked, and the answer was yes.
		recipe, flags.postReview = posting, true
	}
	if flags.pr && flags.platformURL != "" && flags.connectsAlone() && inCommit(repo, shown) && sendsToPlatform(repo.file(out)) && absent(repo.file(filepath.FromSlash(connectWorkflow))) {
		return cli.Fail(stderr, cli.Stopped(shown+" is committed already and sends its rows once COSTROID_PLATFORM_URL is set, so --pr wrote nothing",
			fmt.Sprintf("Run the same command without --pr. It writes %s alone and lists the commands.", connectWorkflow)))
	}
	if flags.pr {
		if kept, err = keptForPR(repo, shown, recipe, flags.force); err != nil {
			return cli.Fail(stderr, err)
		}
	}
	var connect []byte
	if flags.platformURL != "" {
		if !bytes.Contains(recipe, []byte("platform-url: ${{ vars."+platformVariable+" }}")) {
			return cli.Fail(stderr, fmt.Errorf("recipes/%s has no ingest step that reads %s, which is a defect in costroid", name, platformVariable))
		}
		if connect, err = connectRecipe(repo, recipes, release, shown, flags, stderr); err != nil {
			if errors.Is(err, errRecipeRule) {
				return exitRejected
			}
			return cli.Fail(stderr, err)
		}
	}
	var beside []workflow
	if flags.agent != noAgent && flags.host == githubHost {
		if beside, err = agentsBeside(repo, shown); err != nil {
			return cli.Fail(stderr, err)
		}
	}
	var flow *prFlow
	if flags.pr {
		if flow, err = newPRFlow(repo, flags, pr, shown, recipe, stdout, stderr); err != nil {
			return cli.Fail(stderr, err)
		}
	}
	var include *written
	var pipeline []byte
	if flags.host == gitlabHost {
		if pipeline, include, err = planInclude(repo, shown); err != nil {
			return cli.Fail(stderr, err)
		}
	}
	if posting != nil && (flags.force || absent(repo.file(out))) {
		// Every check has passed and nothing is written yet, so whoever leaves
		// the question leaves the repository as it was.
		if flags.postReview, err = askReview(pr, stderr); err != nil {
			return cli.Fail(stderr, err)
		}
		if flags.postReview {
			recipe = posting
		}
	}
	if kept {
		fmt.Fprintf(said, "costroid: %s exists as init writes it, so init commits it as it is\n", shown)
		if flags.postReview && !flags.reviewStated {
			fmt.Fprint(said, reviewKeptOn)
		}
	} else if left {
		fmt.Fprintf(said, asWritten, shown)
	} else {
		switch err := createFile(repo.file(out), recipe, flags.force); {
		case errors.Is(err, fs.ErrExist) && connect != nil && flags.connectsAlone() && sendsToPlatform(repo.file(out)):
			return connectBeside(repo, flags, release, shown, connect, said, stderr)
		case errors.Is(err, fs.ErrExist):
			return cli.Fail(stderr, fmt.Errorf("%s exists: pass --force to replace it", shown))
		case err != nil:
			return cli.Fail(stderr, err)
		}
		fmt.Fprintf(said, "costroid: wrote %s from recipes/%s, %s\n", shown, name, release)
	}
	var changed []string
	if !left {
		changed = append(changed, shown)
	}
	if connect != nil {
		if err := createFile(repo.file(filepath.FromSlash(connectWorkflow)), connect, flags.force || flags.pr); err != nil {
			return cli.Fail(stderr, err)
		}
		fmt.Fprintf(said, "costroid: wrote %s from recipes/%s, %s\n", connectWorkflow, connectRecipeName, release)
		changed = append(changed, connectWorkflow)
	}
	switch commits, err := writeSettings(repo, release, append(flags.cluster.names(), flags.beside.names()...), flow != nil, said); {
	case err != nil:
		return cli.Fail(stderr, err)
	case commits:
		changed = append(changed, configFile)
	}
	if flags.skills {
		wrote, err := writeSkills(repo, said)
		changed = append(changed, wrote...)
		if err != nil {
			return cli.Fail(stderr, err)
		}
	}
	if include != nil {
		if pipeline != nil {
			if err := createFile(repo.file(gitlabCI), pipeline, true); err != nil {
				return cli.Fail(stderr, err)
			}
			changed = append(changed, gitlabCI)
		}
		fmt.Fprintln(said, include.line)
		if staged != "" {
			fmt.Fprintln(said, staged)
		}
	}
	if len(beside) > 0 {
		printBeside(said, beside, shown, flags.pr)
	}
	if flow == nil {
		printNextSteps(said, repo, flags, changed, recipe)
	} else {
		printSpend(said, flags, recipe)
		printProgram(said, flags, recipe)
		flow.files = changed
		if err := flow.run(); err != nil {
			return cli.Fail(stderr, err)
		}
		printAfterSteps(said, flags, changed, recipe)
	}
	for _, note := range recipelint.LintBytes(shown, recipe).Notes {
		fmt.Fprintf(said, "\nnote: %s\n", note)
	}
	if flow == nil {
		next := nextAfterInit
		if flags.host == gitlabHost {
			next = nextAfterInitOnGitLab
		}
		fmt.Fprintf(said, "\n%s\n", next)
	}
	return 0
}

// agentsBeside are the workflows other than out that start an agent on a pull
// request, so that each pull request pays for them beside the one init writes.
func agentsBeside(repo repository, out string) ([]workflow, error) {
	flows, err := readWorkflows(repo.root)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(flows, func(flow workflow) bool {
		return flow.path == out || !flow.agent || !onPullRequest(flow.root)
	}), nil
}

// printBeside says what the workflows beside out cost, and how to read the cost
// of one that runs an agent's action in place of paying for another run. opens
// says that init opens the pull request itself.
func printBeside(said io.Writer, beside []workflow, out string, opens bool) {
	names := make([]string, len(beside))
	for n, flow := range beside {
		names[n] = flow.path
	}
	runs := "runs"
	if len(names) > 1 {
		runs = "each run"
	}
	sentence := fmt.Sprintf("%s %s an agent on each pull request already, so with %s each pull request pays for %d runs.", joinNames(names), runs, out, len(names)+1)
	at := slices.IndexFunc(beside, func(flow workflow) bool { return len(flow.costroid) == 0 && flow.action != "" })
	if at < 0 {
		fmt.Fprint(said, "\n"+wrap(sentence+" Keep one of them.", usageWidth))
		return
	}
	instead := "delete " + out + " and run:"
	if opens {
		instead = "leave the pull request unmerged and run this on another branch:"
	}
	fmt.Fprint(said, "\n"+wrap(sentence+" To have the cost of the run you had instead, "+instead, usageWidth))
	fmt.Fprintf(said, "  costroid init github --existing %s > costroid.patch\n  git apply costroid.patch\n", beside[at].path)
}

// writeSettings writes costroid.yml, with every key commented out, where the
// repository has none, and reports whether the commit that adds the recipe takes
// it. With committing, init makes that commit itself, and it takes a file an
// earlier init wrote and nothing committed, with the workflow that reads it.
func writeSettings(repo repository, release pin, deployments []string, committing bool, said io.Writer) (bool, error) {
	settings, err := commentedConfig(release, deployments)
	if err != nil {
		return false, err
	}
	switch err := createFile(repo.file(configFile), settings, false); {
	case err == nil:
		fmt.Fprintf(said, "costroid: wrote %s, with every key commented out\n", configFile)
		return true, nil
	case errors.Is(err, fs.ErrExist) && committing && untracked(repo.root, configFile):
		fmt.Fprintf(said, "costroid: %s exists and git does not track it, so init left it as it is and commits it with the workflow\n", configFile)
		return true, nil
	case errors.Is(err, fs.ErrExist):
		fmt.Fprintf(said, "costroid: %s exists, and init left it as it is\n", configFile)
		return false, nil
	default:
		return false, err
	}
}

// reportingWorkflow is a workflow under .github/workflows, other than out,
// whose report posts the costroid check, or empty. Both write one check and
// one comment, so of two such workflows the later one's figures stand alone.
func reportingWorkflow(root, out string) (string, error) {
	directory := path.Dir(initOut[githubHost])
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(directory)))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read the workflows: %w", err)
	}
	for _, entry := range entries {
		name := path.Join(directory, entry.Name())
		if entry.IsDir() || name == out || path.Ext(name) != ".yml" && path.Ext(name) != ".yaml" {
			continue
		}
		source, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			return "", fmt.Errorf("read the workflows: %w", err)
		}
		if workflowPin.Match(source) || actionPin.Match(source) && reportStage.Match(source) {
			return name, nil
		}
	}
	return "", nil
}

// reportsAgent is true for a workflow that runs an agent under Costroid, or
// reads the run of one.
func reportsAgent(file string) bool {
	source, err := os.ReadFile(file)
	return err == nil && actionPin.Match(source) && agentStage.Match(source)
}

// connectRecipeName is the shipped workflow that binds the owner to Costroid
// Platform, which --platform-url writes to connectWorkflow.
const (
	connectRecipeName = "github-connect.yml"
	connectWorkflow   = ".github/workflows/costroid-connect.yml"
)

// errRecipeRule is a shipped recipe that breaks a rule of lint-recipes, whose
// findings are printed already.
var errRecipeRule = errors.New("a shipped recipe breaks a rule of lint-recipes")

// sendsToPlatform is true for a workflow whose ingest step reads Costroid
// Platform's address from the repository variable, as every recipe's does.
func sendsToPlatform(file string) bool {
	source, err := os.ReadFile(file)
	return err == nil && actionPin.Match(source) && bytes.Contains(source, []byte("platform-url: ${{ vars."+platformVariable+" }}"))
}

// connectBranch is not the branch that brought the check, which a clone often
// still holds after its merge.
const connectBranch = "connect-costroid"

// connectsAlone says that the flags ask for nothing of the check's workflow or
// beside it, so the connect workflow is all that a repository with the check
// lacks.
func (f initFlags) connectsAlone() bool {
	return !f.force && !f.postReview && !f.receipts && !f.skills
}

// connectBeside connects a repository that has the check already: it writes the
// connect workflow alone, leaves the check's own as it is, with what the team
// changed in it, and prints the commands that connect it.
func connectBeside(repo repository, flags initFlags, release pin, check string, connect []byte, said, stderr io.Writer) int {
	if err := createFile(repo.file(filepath.FromSlash(connectWorkflow)), connect, false); err != nil {
		return cli.Fail(stderr, err)
	}
	fmt.Fprintf(said, "costroid: %s exists and sends its rows once %s is set, so init left it as it is\n", check, platformVariable)
	fmt.Fprintf(said, "costroid: wrote %s from recipes/%s, %s\n", connectWorkflow, connectRecipeName, release)
	commands := append(repo.climb(), variableCommand(flags.platformURL))
	printCommands(said, repo, hostNames[flags.host], append(commands,
		"git switch -c "+connectBranch,
		"git add "+connectWorkflow,
		`git commit -m "Connect Costroid Platform"`,
		"git push --set-upstream origin "+connectBranch,
		"gh pr create --fill"))
	fmt.Fprint(said, "\n"+wrap(connectNeeds, usageWidth))
	return 0
}

// connectRecipe is the connect workflow as init writes it, pinned as the
// agent's recipe is. It refuses, before anything is written, a connect
// workflow that exists unless --force is set or --pr takes it as it is, and an
// --out that names its path.
func connectRecipe(repo repository, recipes fs.FS, release pin, out string, flags initFlags, stderr io.Writer) ([]byte, error) {
	if out == connectWorkflow {
		return nil, fmt.Errorf("--out %s names the workflow --platform-url writes to bind the owner: name another file", out)
	}
	recipe, err := pinnedConnect(recipes, release, stderr)
	if err != nil {
		return nil, err
	}
	switch exists, err := connectExists(repo); {
	case err != nil:
		return nil, err
	case exists && !flags.force && !(flags.pr && notCommitted(repo, connectWorkflow, recipe)):
		return nil, fmt.Errorf("%s exists: pass --force to replace it", connectWorkflow)
	}
	return recipe, nil
}

// connectExists reports whether the repository holds a connect workflow.
func connectExists(repo repository) (bool, error) {
	switch _, err := os.Lstat(repo.file(filepath.FromSlash(connectWorkflow))); {
	case err == nil:
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	default:
		return false, fmt.Errorf("read %s: %w", connectWorkflow, err)
	}
}

// pinnedConnect is recipes/github-connect.yml pinned to release, without its
// copy sentence, and held to the rules of lint-recipes.
func pinnedConnect(recipes fs.FS, release pin, stderr io.Writer) ([]byte, error) {
	source, err := fs.ReadFile(recipes, path.Join("recipes", connectRecipeName))
	if err != nil {
		return nil, fmt.Errorf("read the shipped recipe: %w", err)
	}
	recipe, err := pinRecipe(connectRecipeName, source, release, initFlags{})
	if err != nil {
		return nil, err
	}
	recipe = dropCopyInstruction(recipe)
	if !keepsRules(connectWorkflow, connectRecipeName, recipe, stderr) {
		return nil, errRecipeRule
	}
	return recipe, nil
}

// keepsRules holds recipe, which init is to write at file from the shipped
// recipe name, to the rules of lint-recipes. It prints what breaks one.
func keepsRules(file, name string, recipe []byte, stderr io.Writer) bool {
	report := recipelint.LintBytes(file, recipe)
	if len(report.Findings) == 0 {
		return true
	}
	for _, finding := range report.Findings {
		fmt.Fprintln(stderr, finding)
	}
	fmt.Fprintf(stderr, "costroid: init wrote nothing: recipes/%s breaks a rule of lint-recipes, which is a defect in costroid\n", name)
	return false
}

// buildRecipe is a shipped recipe as init writes it: pinned to release,
// without the header's sentence on where to copy it, and on a subscription's
// token when --auth asks for one.
func buildRecipe(name string, source []byte, release pin, flags initFlags) ([]byte, error) {
	recipe, err := pinRecipe(name, source, release, flags)
	if err != nil {
		return nil, err
	}
	recipe = dropCopyInstruction(recipe)
	if flags.auth == oidcAuth && flags.host == githubHost {
		recipe = flags.settings.held.into(rewordHeader(recipe, tokenHeader.Replace))
	}
	if flags.stack.app != "" && flags.host == githubHost {
		recipe = rewordHeader(recipe, cdkHeader.Replace)
	}
	if flags.settings.hcp.plans && flags.host == githubHost {
		recipe = rewordHeader(recipe, flags.settings.hcp.header)
	}
	if flags.postReview {
		if recipe, err = addPostReview(name, recipe); err != nil {
			return nil, err
		}
	}
	if flags.receipts {
		if recipe, err = addReceipts(name, recipe); err != nil {
			return nil, err
		}
	}
	if flags.auth != subscriptionAuth {
		return recipe, nil
	}
	if count := len(apiKeyInput.FindAllIndex(recipe, -1)); count != 1 {
		return nil, fmt.Errorf("recipes/%s passes anthropic_api_key on %d lines, want 1", name, count)
	}
	return apiKeyInput.ReplaceAll(recipe, []byte("${1}claude_code_oauth_token: ${{ secrets.CLAUDE_CODE_OAUTH_TOKEN }}")), nil
}

// addPostReview turns on the agent's answer in a GitHub recipe: post-review
// on the agent's step and on the report's step, after each one's stage.
func addPostReview(name string, recipe []byte) ([]byte, error) {
	for _, stage := range []*regexp.Regexp{agentStage, reportStage} {
		if count := len(stage.FindAllIndex(recipe, -1)); count != 1 {
			return nil, fmt.Errorf("recipes/%s has %d steps whose stage matches %s, want 1", name, count, stage)
		}
		recipe = stage.ReplaceAll(recipe, []byte("${0}${1}"+postReviewInput+"\n"))
	}
	return recipe, nil
}

// The inputs --post-review and --receipts add.
const (
	postReviewInput = `post-review: "true"`
	receiptsInput   = `receipts: "true"`
)

// addReceipts has the report of a GitHub recipe read receipts: the input goes
// on the report's step, after its stage, or first in the call of the report
// workflow.
func addReceipts(name string, recipe []byte) ([]byte, error) {
	if count := len(reportStage.FindAllIndex(recipe, -1)) + len(reportCalled.FindAllIndex(recipe, -1)); count != 1 {
		return nil, fmt.Errorf("recipes/%s reports in %d places, want 1", name, count)
	}
	recipe = reportStage.ReplaceAll(recipe, []byte("${0}${1}"+receiptsInput+"\n"))
	return reportCalled.ReplaceAll(recipe, []byte("${0}${1}  "+receiptsInput+"\n")), nil
}

// reportInputs are the inputs the flags add to the report's step.
func (f initFlags) reportInputs() []string {
	inputs := f.agentInputs()
	if f.receipts {
		inputs = append(inputs, receiptsInput)
	}
	return inputs
}

// agentInputs are the inputs the flags add to the agent's step.
func (f initFlags) agentInputs() []string {
	if f.postReview {
		return []string{postReviewInput}
	}
	return nil
}

// pinRecipe rewrites a shipped recipe's Costroid pins to release. On GitLab
// it also sets the template's agent, and there and on Azure DevOps what the
// template prices with none.
func pinRecipe(name string, source []byte, release pin, flags initFlags) ([]byte, error) {
	azure := name == initRecipes[azureHost][noAgent]
	if !azure && !strings.HasPrefix(name, gitlabHost) {
		count := len(actionPin.FindAllIndex(source, -1))
		if count == 0 {
			return nil, fmt.Errorf("recipes/%s pins no %s", name, costroidActionPath)
		}
		source = actionPin.ReplaceAllLiteral(source, []byte(release.uses()))
		source = workflowPin.ReplaceAllLiteral(source, []byte(release.reportWorkflow()))
		plan := flags.settings
		// The recipes that plan something else have their lines from tokenLines.
		plan.oidc = flags.auth == oidcAuth && name == initRecipes[githubHost][noAgent]
		settings := plan.lines()
		if flags.auth == oidcAuth {
			settings = append(settings, tokenLines(name, plan.clouds)...)
		}
		settings = append(settings, plan.workspaceLines(githubHost)...)
		// After the sign-in, which the lines of a CDK app need.
		settings = append(settings, flags.stack.lines(githubHost)...)
		settings = append(settings, flags.cluster.lines(githubHost)...)
		if flags.directory != "" {
			settings = append(settings, recipeLine{planDirectory, flags.directory})
		}
		written, err := setLines(name, source, settings)
		if plan.opentofu {
			written = withOpenTofu(written)
		}
		if err == nil && plan.listed() {
			written, err = withChangedJob(written)
		}
		if err == nil && len(flags.beside.deployments) > 0 {
			return withClusterJob(written, flags.beside, release)
		}
		return written, err
	}
	settings := []recipeLine{{gitlabVersion, release.version}, {gitlabCommit, release.commit}}
	plan := azurePlanDefault
	if !azure {
		plan = gitlabPlan
		settings = append(settings, recipeLine{gitlabAgent, flags.agent})
	}
	if flags.plan != "" {
		settings = append(settings, recipeLine{plan, flags.plan})
	}
	if flags.directory != "" {
		settings = append(settings, recipeLine{planDirectory, flags.directory})
	}
	if flags.settings.opentofu {
		settings = append(settings, recipeLine{planDistribution, "opentofu"})
	}
	if azure {
		settings = append(settings, azureProjectLines(flags.settings.jobs)...)
		settings = append(settings, environmentLines(inCapitals(flags.settings.alone.variables()), "  ")...)
		settings = append(settings, flags.settings.workspaceLines(azureHost)...)
	} else {
		settings = append(settings, gitlabProjectLines(flags.settings, flags.file)...)
		settings = append(settings, environmentLines(flags.settings.alone.variables(), "    ")...)
		settings = append(settings, flags.settings.workspaceLines(gitlabHost)...)
	}
	settings = append(settings, flags.stack.lines(flags.host)...)
	settings = append(settings, flags.beside.lines(flags.host)...)
	settings = append(settings, ownPlanLines(flags.own)...)
	written, err := setLines(name, source, append(settings, flags.cluster.lines(flags.host)...))
	if err == nil && azure && len(flags.beside.deployments) > 0 {
		return withClusterOnAzure(written, flags.file)
	}
	return written, err
}

// recipeLine is a line of a recipe that init sets, and what it sets there.
type recipeLine struct {
	line  *regexp.Regexp
	value string
}

// setLines sets lines of a recipe, each of which stands in it once.
func setLines(name string, source []byte, settings []recipeLine) ([]byte, error) {
	for _, set := range settings {
		if count := len(set.line.FindAllIndex(source, -1)); count != 1 {
			return nil, fmt.Errorf("recipes/%s has %d lines that match %s, want 1", name, count, set.line)
		}
		source = set.line.ReplaceAll(source, []byte("${1}"+set.value))
	}
	return source, nil
}

// recipeHeader splits a recipe into the comment lines it opens with, as one
// text, and the rest.
func recipeHeader(recipe []byte) (string, []byte) {
	var header []string
	rest, mark := recipe, headerMark(recipe)
	for bytes.HasPrefix(rest, []byte(mark)) {
		line, after, _ := bytes.Cut(rest, []byte("\n"))
		header = append(header, strings.TrimSpace(strings.TrimPrefix(string(line), mark)))
		rest = after
	}
	return strings.Join(header, " "), rest
}

// dropCopyInstruction takes the sentence on where to copy the recipe out of
// its header, and wraps the header again.
func dropCopyInstruction(recipe []byte) []byte {
	header, _ := recipeHeader(recipe)
	at := copyInstruction.FindStringIndex(header)
	if at == nil {
		return recipe
	}
	after := header[at[1]:]
	if strings.HasSuffix(header[at[0]:at[1]], " then ") && after != "" {
		after = strings.ToUpper(after[:1]) + after[1:]
	}
	return rewordHeader(recipe, func(string) string { return strings.TrimSpace(header[:at[0]] + after) })
}

// rewordHeader writes the recipe's header in the words reword gives it, and
// wraps it again.
func rewordHeader(recipe []byte, reword func(string) string) []byte {
	header, body := recipeHeader(recipe)
	var text strings.Builder
	writeComment(&text, headerMark(recipe)+" ", reword(header))
	return append([]byte(text.String()), body...)
}

// createFile writes data to a new file, or over an old one when replace is
// set. Without replace, a file that exists answers fs.ErrExist. Each error is
// the file's own, which names the path it failed on.
func createFile(name string, data []byte, replace bool) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	mode := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if !replace {
		mode |= os.O_EXCL
	}
	file, err := os.OpenFile(name, mode, 0o644)
	if err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// planInclude reads .gitlab-ci.yml and returns it as it reads with template
// included, nil when it includes the template already, and the line init
// prints for it. A file init cannot read, or whose include it does not write
// into, is refused before anything is written.
func planInclude(repo repository, template string) ([]byte, *written, error) {
	entry := "- local: " + template
	source, err := os.ReadFile(repo.file(gitlabCI))
	if errors.Is(err, fs.ErrNotExist) {
		return []byte("include:\n  " + entry + "\n"), &written{gitlabCI, fmt.Sprintf("costroid: wrote %s, which includes %s", gitlabCI, template)}, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", gitlabCI, err)
	}
	byHand := fmt.Sprintf("add %q to its include by hand", entry)
	top, err := pipelineRoot(source)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w, so init wrote nothing: %s", gitlabCI, err, byHand)
	}
	_, include := mappingPair(top, "include")
	if includes(include, template) {
		return nil, &written{gitlabCI, fmt.Sprintf("costroid: %s already includes %s", gitlabCI, template)}, nil
	}
	pipeline, err := addInclude(source, include, entry)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w, so init wrote nothing: %s", gitlabCI, err, byHand)
	}
	if top, err := pipelineRoot(pipeline); err != nil || !includes(field(top, "include"), template) {
		return nil, nil, fmt.Errorf("%s: adding the include would not read back, so init wrote nothing: %s", gitlabCI, byHand)
	}
	return pipeline, &written{gitlabCI, fmt.Sprintf("costroid: added %s to the include of %s", template, gitlabCI)}, nil
}

// pipelineRoot is the top-level mapping of a pipeline file of one YAML
// document. A file of comments alone has an empty one.
func pipelineRoot(source []byte) (*yaml.Node, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(source))
	var document yaml.Node
	switch err := decoder.Decode(&document); {
	case errors.Is(err, io.EOF):
		return &yaml.Node{Kind: yaml.MappingNode}, nil
	case err != nil:
		return nil, fmt.Errorf("init cannot read it as YAML: %w", err)
	}
	var next yaml.Node
	if err := decoder.Decode(&next); !errors.Is(err, io.EOF) {
		return nil, errors.New("it holds more than one YAML document")
	}
	if len(document.Content) == 0 {
		return &yaml.Node{Kind: yaml.MappingNode}, nil
	}
	top := document.Content[0]
	if top.Kind != yaml.MappingNode || top.Style&yaml.FlowStyle != 0 {
		return nil, errors.New("it is not a block of keys")
	}
	return top, nil
}

func field(node *yaml.Node, key string) *yaml.Node {
	_, value := mappingPair(node, key)
	return value
}

// includes says whether an include names template as a local file.
func includes(include *yaml.Node, template string) bool {
	if include == nil {
		return false
	}
	switch include.Kind {
	case yaml.ScalarNode:
		return strings.TrimPrefix(include.Value, "/") == template
	case yaml.MappingNode:
		local := field(include, "local")
		return local != nil && strings.TrimPrefix(local.Value, "/") == template
	case yaml.SequenceNode:
		return slices.ContainsFunc(include.Content, func(item *yaml.Node) bool { return includes(item, template) })
	}
	return false
}

// addInclude adds entry to a pipeline file: as a new include key at its end
// when it has none, or as the last item of its include list.
func addInclude(source []byte, include *yaml.Node, entry string) ([]byte, error) {
	if include == nil {
		text := string(source)
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		return []byte(text + "\ninclude:\n  " + entry + "\n"), nil
	}
	if include.Kind != yaml.SequenceNode || include.Style&yaml.FlowStyle != 0 || len(include.Content) == 0 {
		return nil, errors.New("its include is not a list init adds to")
	}
	lines, endsWithNewline := splitLines(source)
	last := include.Content[len(include.Content)-1]
	dash, err := dashIndent(lines, last)
	if err != nil {
		return nil, errors.New("its include is not a list init adds to")
	}
	end := blockEnd(lines, last.Line-1, dash) + 1
	lines = slices.Insert(lines, end, strings.Repeat(" ", dash)+entry)
	text := strings.Join(lines, "\n")
	if endsWithNewline || end == len(lines)-1 {
		text += "\n"
	}
	return []byte(text), nil
}

// wholeAmount is an amount written as digits, with or without a fraction,
// and statedAmount one that a sentence states after its currency.
var (
	wholeAmount  = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)?$`)
	statedAmount = regexp.MustCompile(`\bUSD [0-9]+(?:\.[0-9]+)?`)
)

// capAmount draws the cap a recipe or a patch states as every amount a person
// reads is drawn, with at least two decimal places. A cap that is a workflow
// expression stands as it was written.
func capAmount(figure string) string {
	if !wholeAmount.MatchString(figure) {
		return runCurrency + " " + figure
	}
	return comment.Money(runCurrency, figure)
}

// perPushSentence is the recipe header's statement of what each push runs,
// with the GitLab template's budget variable read as its amount.
func perPushSentence(recipe []byte) string {
	header, _ := recipeHeader(recipe)
	_, sentence, found := strings.Cut(header, "Each push")
	if !found {
		return ""
	}
	sentence = "Each push" + sentence
	if budget := gitlabBudget.FindSubmatch(recipe); budget != nil {
		sentence = strings.ReplaceAll(sentence, "COSTROID_BUDGET_USD", runCurrency+" "+string(budget[1]))
	}
	// The header writes the amount as the recipe's flag takes it. A person
	// reads it here, so it is drawn as every amount is.
	return statedAmount.ReplaceAllStringFunc(sentence, func(amount string) string {
		return capAmount(strings.TrimPrefix(amount, runCurrency+" "))
	})
}

func printNextSteps(said io.Writer, repo repository, flags initFlags, changed []string, recipe []byte) {
	printSpend(said, flags, recipe)
	printProgram(said, flags, recipe)
	if flags.agent == noAgent && flags.host == githubHost {
		printPlanNeeds(said, flags, recipe)
	}
	commands := repo.climb()
	if flags.host != githubHost && len(flags.beside.deployments) > 0 {
		fmt.Fprint(said, "\n"+wrap(bothNeeds(flags.host, "", true), usageWidth))
	}
	if flags.host != githubHost && len(flags.cluster.deployments) > 0 {
		fmt.Fprint(said, "\n"+wrap(flags.cluster.needs(flags.host), usageWidth))
	} else if len(flags.own) > 0 {
		if printOwnJobs(said, repo.root, flags.own) && !slices.Contains(changed, gitlabCI) {
			changed = append(changed, gitlabCI)
		}
		fmt.Fprint(said, "\n"+wrap(ownGitLabToken, usageWidth))
	} else if flags.host == gitlabHost && flags.agent == noAgent {
		needs := cmp.Or(flags.settings.gitlabNeeds(), gitlabPlanNeeds[flags.plan], gitlabPlanNeeds[terraformPlan])
		if flags.auth == oidcAuth {
			needs = oidcNeeds(needs, gitlabHost, plannedWith(flags.plan), flags.settings.cloud, flags.settings.clouds)
		}
		fmt.Fprint(said, "\n"+wrap(flags.terraform.needsOf(needs), usageWidth)+"\n"+wrap(gitlabPlanToken, usageWidth))
		for _, note := range append(flags.terraform.notes(), flags.settings.notes(gitlabHost)...) {
			fmt.Fprint(said, "\n"+wrap(note, usageWidth))
		}
		if planned := cmp.Or(flags.plan, terraformPlan); planned == terraformPlan || planned == terragruntPlan {
			if jobs := pipelineJobs(repo.root, runsAPlan); len(jobs) > 0 {
				fmt.Fprint(said, "\n"+wrap(ownPlan(jobs, planned), usageWidth))
			}
		}
	} else if flags.host == azureHost {
		fmt.Fprint(said, "\n"+wrap(flags.terraform.needsOf(cmp.Or(azurePlanNeeds[flags.plan], azurePlanNeeds[terraformPlan])), usageWidth)+"\n"+wrap(azureCredential, usageWidth))
		for _, note := range append(flags.terraform.notes(), flags.settings.notes(azureHost)...) {
			fmt.Fprint(said, "\n"+wrap(note, usageWidth))
		}
		if planned := cmp.Or(flags.plan, terraformPlan); planned == terraformPlan || planned == terragruntPlan {
			if files := pipelinesPlanning(repo.root); len(files) > 0 {
				fmt.Fprint(said, "\n"+wrap(ownAzurePlan(repo.root, files, flags.file), usageWidth))
			}
		}
	} else if flags.host == gitlabHost {
		for _, paragraph := range []string{fmt.Sprintf(gitlabAgentNeeds, variablesPage(repo.root), gitlabKeys[flags.agent]), gitlabUnprotected, fmt.Sprintf(gitlabAgentLabel, agentLabel), gitlabReview} {
			fmt.Fprint(said, "\n"+wrap(paragraph, usageWidth))
		}
		if jobs := pipelineJobs(repo.root, runsAgent); len(jobs) > 0 {
			fmt.Fprint(said, "\n"+wrap(secondAgent(jobs), usageWidth))
		}
	} else {
		commands = append(commands, planCommands(flags, recipe)...)
		if flags.platformURL != "" {
			commands = append(commands, variableCommand(flags.platformURL))
		}
	}
	if flags.host != githubHost && len(flags.beside.deployments) > 0 {
		fmt.Fprint(said, "\n"+wrap(flags.beside.needs(flags.host), usageWidth))
	}
	if len(changed) > 0 {
		commands = append(commands, addingCommands(changed, flags)...)
	}
	if flags.host == githubHost {
		commands = append(commands, "gh pr create --fill")
	}
	if len(changed) > 0 {
		printCommands(said, repo, hostNames[flags.host], commands)
	}
	if flags.host == azureHost {
		fmt.Fprint(said, "\n"+wrap(fmt.Sprintf(azureProjectSteps, changed[0]), usageWidth))
	}
	printAfterSteps(said, flags, changed, recipe)
}

// printPlanNeeds says what the plan of a recipe for GitHub needs before it runs.
func printPlanNeeds(said io.Writer, flags initFlags, recipe []byte) {
	if len(flags.cluster.deployments) > 0 {
		fmt.Fprint(said, "\n"+wrap(flags.cluster.needs(githubHost), usageWidth))
		return
	}
	needs, of := flags.settings.planNeeds(), ""
	switch {
	case bytes.Contains(recipe, []byte("\n  BICEP_FILE: ")):
		needs, of = bicepRecipeNeeds, bicepRecipe
	case bytes.Contains(recipe, []byte("\n  STACK_NAME: ")):
		needs, of = flags.stack.needs(stackRecipeNeeds), stackRecipe
	case bytes.Contains(recipe, []byte("\n  PULUMI_STACK: ")):
		needs, of = pulumiRecipeNeeds, pulumiRecipe
	}
	if flags.auth == oidcAuth {
		shipped := needs
		if needs = oidcNeeds(shipped, githubHost, of, flags.settings.cloud, flags.settings.clouds); flags.settings.held.known() {
			needs = flags.settings.held.needs(shipped)
		}
	}
	if len(flags.beside.deployments) > 0 {
		fmt.Fprint(said, "\n"+wrap(bothNeeds(githubHost, of, flags.settings.listed()), usageWidth))
		defer func() { fmt.Fprint(said, "\n"+wrap(flags.beside.needs(githubHost), usageWidth)) }()
	}
	needs = flags.settings.hcp.needs(needs, flags.settings.cloud, flags.auth == oidcAuth, !bytes.Contains(recipe, []byte(workspaceToSet))) + flags.settings.modules.needs()
	fmt.Fprint(said, "\n"+wrap(flags.terraform.needsOf(needs), usageWidth))
	for _, note := range append(flags.terraform.notes(), append(flags.settings.notes(githubHost), flags.stack.notes()...)...) {
		fmt.Fprint(said, "\n"+wrap(note, usageWidth))
	}
	if flags.planner != "" {
		fmt.Fprint(said, "\n"+wrap(secondPlan(flags.planner, flags.file), usageWidth))
	}
}

// planCommands set the secrets and the variables a workflow for GitHub reads.
func planCommands(flags initFlags, workflow []byte) []string {
	var commands []string
	held := flags.settings.held
	for _, name := range secretNames(workflow) {
		if !held.reads(name) {
			commands = append(commands, "gh secret set "+name)
		}
	}
	commands = append(commands, held.commands()...)
	for _, name := range signInVariables(workflow) {
		if held.values[name] == "" {
			commands = append(commands, "gh variable set "+name)
		}
	}
	if state := flags.settings.missing; len(state) > 0 {
		commands = append(commands, "gh variable set TF_CLI_ARGS_INIT --body \""+stateArguments(state)+"\"")
	}
	return commands
}

// climb is the command that goes to the repository's root from the directory
// init was started in, where that is another.
func (r repository) climb() []string {
	if r.dir == r.root {
		return nil
	}
	up, err := filepath.Rel(r.dir, r.root)
	if err != nil {
		return nil
	}
	return []string{"cd " + filepath.ToSlash(up)}
}

// addingCommands commit the files init wrote on a branch of their own. On
// GitLab the push opens the merge request too, with the label the agent's job
// waits for.
func addingCommands(changed []string, flags initFlags) []string {
	options := ""
	if flags.host == gitlabHost {
		options = "-o merge_request.create "
		if flags.agent != noAgent {
			options += "-o merge_request.label=" + agentLabel + " "
		}
	}
	return []string{"git switch -c try-costroid", "git add " + strings.Join(changed, " "), `git commit -m "Add the costroid check"`, "git push " + options + "--set-upstream origin try-costroid"}
}

// What the GitLab template leaves to the person where it runs an agent.
// GitLab's form for a variable selects Protect variable, and says nothing of
// merge requests.
const (
	gitlabAgentNeeds  = "Set two CI/CD variables before the push, under %s. %s holds the agent's key, with costroid-agent under Environments. COSTROID_GITLAB_TOKEN holds a project access token with the role Reporter and the scope api, with costroid-report under Environments. " + cli.Documentation + "/recipes#give-the-report-a-token says which token to use on GitLab.com's Free tier."
	gitlabUnprotected = "GitLab's form selects Protect variable: clear it on both. A protected variable does not reach the merge request of an ordinary branch: the agent then has no key, and no note is posted."
	gitlabAgentLabel  = "The push opens the merge request with the label %s. The agent runs only on a merge request that has it."
)

// variablesPage is where a project keeps its CI/CD variables. The address is
// known on gitlab.com alone: another GitLab can answer to the web elsewhere.
func variablesPage(root string) string {
	const menu = "Settings > CI/CD > Variables"
	_, address, err := remoteAddress(root)
	if err != nil || remoteServer(address) != "gitlab.com" {
		return menu
	}
	project := address
	if parsed, err := url.Parse(address); err == nil && parsed.Host != "" {
		project = parsed.Path
	} else if _, after, found := strings.Cut(address, ":"); found {
		project = after
	}
	project = strings.TrimSuffix(strings.Trim(strings.TrimSpace(project), "/"), ".git")
	if !projectOnGitLab.MatchString(project) {
		return menu
	}
	return menu + " at https://gitlab.com/" + project + "/-/settings/ci_cd"
}

// projectOnGitLab is the path of a project, in its group and any subgroups.
var projectOnGitLab = regexp.MustCompile(`^[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)+$`)

// printCommands lists the commands init leaves, under a line on the remote
// that a repository without one needs on hostName before the push.
func printCommands(said io.Writer, repo repository, hostName string, commands []string) {
	if repo.noRemote {
		fmt.Fprint(said, "\n"+wrap(fmt.Sprintf("This repository has no remote: create it on %s and add it as origin before the push.", hostName), usageWidth))
	}
	fmt.Fprint(said, "\nThese commands are left, and init ran none of them:\n")
	for _, command := range commands {
		fmt.Fprintf(said, "  %s\n", command)
	}
}

// printSpend says what each push can spend, and on a subscription what the
// figures read.
func printSpend(said io.Writer, flags initFlags, recipe []byte) {
	if sentence := perPushSentence(recipe); sentence != "" && flags.agent != noAgent {
		fmt.Fprint(said, "\n"+wrap(sentence, usageWidth))
	}
	if flags.auth == subscriptionAuth {
		fmt.Fprint(said, "\n"+wrap(subscriptionBasis, usageWidth))
	}
}

// printProgram says, for a recipe that runs a program on an agent's SDK,
// where the program sits, what it must do and what it must print.
func printProgram(said io.Writer, flags initFlags, recipe []byte) {
	needs := sdkPrograms[flags.agent]
	if needs == "" {
		return
	}
	budget := recipeBudget.FindSubmatch(recipe)
	if budget == nil {
		return
	}
	where := fmt.Sprintf("The recipe runs %s, with its package.json and package-lock.json in %s/. Change the path in the recipe to yours.", sdkProgram, path.Dir(sdkProgram))
	for _, paragraph := range []string{where, fmt.Sprintf(needs, capAmount(string(budget[1]))), sdkOutput} {
		fmt.Fprint(said, "\n"+wrap(paragraph, usageWidth))
	}
}

// printAfterSteps says that the workflow leaves out the manifests, what each
// developer does for the report to read a receipt, what the platform needs
// beyond its variable, when the agent's label is needed, and why the first
// comment names no budget.
func printAfterSteps(said io.Writer, flags initFlags, changed []string, recipe []byte) {
	if flags.clusterToo {
		fmt.Fprint(said, "\n"+wrap(clustersToo, usageWidth))
	}
	if flags.receipts {
		fmt.Fprint(said, "\n"+wrap(receiptSteps, usageWidth))
	}
	if flags.platformURL != "" {
		fmt.Fprint(said, "\n"+wrap(connectNeeds, usageWidth))
	}
	if flags.host == githubHost && bytes.Contains(recipe, []byte(agentLabel)) {
		fmt.Fprintf(said, "\nBefore a first-time contributor's pull request:\n  gh label create %s\n", agentLabel)
		fmt.Fprint(said, wrap(fmt.Sprintf("The label %s lets a maintainer start the agent on a first-time contributor's pull request.", agentLabel), usageWidth))
	}
	if flags.mayPostReview() && !flags.postReview {
		fmt.Fprint(said, "\n"+wrap(reviewLeftOff, usageWidth))
	}
	if slices.Contains(changed, configFile) {
		first := firstComment
		switch {
		case len(flags.cluster.deployments) > 0:
			first = firstClusterComment
		case flags.agent == noAgent:
			first = firstPlanComment
			if len(flags.beside.deployments) > 0 {
				first += " " + costOfClusters
			}
		}
		fmt.Fprint(said, "\n"+wrap(first, usageWidth))
	}
}

// deployedWith answers the recipe that prices what a repository deploys with
// no Terraform: a project of Pulumi, Bicep files or a CloudFormation template,
// and none for any other. It passes by the directories whose name starts with a dot and the
// packages npm installed.
func deployedWith(root string) string {
	bicep, project, stack, terraform := false, false, false, false
	// A directory that cannot be read names no file, and is no reason to stop.
	_ = filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fs.SkipDir
		}
		name := entry.Name()
		switch {
		case entry.IsDir() && file != root && (strings.HasPrefix(name, ".") || name == "node_modules"):
			return fs.SkipDir
		case entry.IsDir():
			return nil
		}
		switch filepath.Ext(name) {
		case ".bicep":
			bicep = true
		case ".tf", ".tofu":
			terraform = true
			return fs.SkipAll
		}
		project = project || name == "Pulumi.yaml" || name == "Pulumi.yml"
		stack = stack || isStack(file)
		return nil
	})
	switch {
	case terraform:
		return ""
	case project:
		return pulumiRecipe
	case bicep:
		return bicepRecipe
	case stack:
		return stackRecipe
	}
	return ""
}

// isStack says whether a file is a CloudFormation template or the settings of
// SAM or the CDK, which write one. A template says so in its first lines.
func isStack(file string) bool {
	switch name := filepath.Base(file); {
	case name == "cdk.json", name == "samconfig.toml":
		return true
	case !slices.Contains([]string{".yaml", ".yml", ".json", ".template"}, filepath.Ext(name)):
		return false
	}
	// A link or a pipe under such a name is not opened.
	if info, err := os.Lstat(file); err != nil || !info.Mode().IsRegular() {
		return false
	}
	opened, err := os.Open(file)
	if err != nil {
		return false
	}
	defer opened.Close()
	first, err := io.ReadAll(io.LimitReader(opened, 4096))
	return err == nil && (bytes.Contains(first, []byte("AWSTemplateFormatVersion")) || bytes.Contains(first, []byte("AWS::Serverless-2016-10-31")))
}

// planRecipeNeeds is what the recipe with no agent leaves to the person,
// bicepRecipeNeeds, stackRecipeNeeds and pulumiRecipeNeeds the same for a Bicep
// deployment, a CloudFormation stack and a Pulumi one, and firstPlanComment what the first comment of each
// says.
const (
	bicepRecipeNeeds  = "This repository holds Bicep files and no Terraform, so the workflow prices a Bicep deployment. Set BICEP_FILE, BICEP_PARAMETERS and AZURE_RESOURCE_GROUP in it to your own. The four secrets below hold an Azure identity that can only read and ask for a what-if, and only the what-if step gets them: Costroid's step does not. https://docs.costroid.com/infrastructure#price-a-bicep-deployment-on-each-pull-request says which roles it needs. With --auth oidc, init writes a sign-in that stores no secret."
	stackRecipeNeeds  = "This repository holds CloudFormation and no Terraform, so the workflow prices a CloudFormation stack. Set TEMPLATE_FILE, STACK_NAME and AWS_REGION in it to your own. The two secrets below hold an AWS key that can make a change set and cannot execute one, and only the change set step gets them: Costroid's step does not. https://docs.costroid.com/infrastructure#price-a-cloudformation-stack-on-each-pull-request says what the key needs, and what to change for SAM and the CDK. With --auth oidc, init writes a sign-in that stores no key."
	pulumiRecipeNeeds = "This repository holds a Pulumi project and no Terraform, so the workflow prices a Pulumi stack. Set PULUMI_DIRECTORY and PULUMI_STACK in it to your own. A preview runs the program of the pull request's branch beside the credentials in the three secrets below, so use a cloud key that can only read and a Pulumi token that can only preview the stack. Only the preview step gets them: Costroid's step does not. https://docs.costroid.com/infrastructure#price-a-pulumi-stack-on-each-pull-request says how to make both, and what to change for another cloud or language. With --auth oidc, init writes a sign-in that stores no key of your cloud."
	planRecipeNeeds   = "The plan step runs terraform in infra/. Set TF_DIRECTORY in the workflow to your own directory. The two secrets below hold a credential of your cloud that can only read, and only the plan step gets them: Costroid's step does not. With --auth oidc, init writes a sign-in that stores no key. For Azure or Google Cloud, https://docs.costroid.com/infrastructure#sign-in-another-way shows the change."
	firstPlanComment  = "The first comment states the estimate of the month and what the change adds. To limit what a change may add, remove the # before policy:, before infrastructure_increase and before the two keys under it in " + configFile + ", and set both. The check reads the base branch's file, so it applies once merged."
)

// gitlabPlanNeeds is what the GitLab template with no agent leaves to the
// person for each plan it prices, and gitlabPlanToken what it leaves for all.
var gitlabPlanNeeds = map[string]string{
	terraformPlan:               "The job costroid:terraform runs terraform in infra/. Set TF_DIRECTORY in the template to your own directory. Then set AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY as CI/CD variables, to a key that can only read. https://docs.costroid.com/gitlab-infrastructure#sign-in-to-your-cloud has Azure's and Google Cloud's, and a role in place of a key.",
	templatePlans[bicepRecipe]:  "This repository holds Bicep files and no Terraform, so the job costroid:bicep prices a Bicep deployment. Set BICEP_FILE, BICEP_PARAMETERS and AZURE_RESOURCE_GROUP in the template to your own. Then set AZURE_CLIENT_ID, AZURE_TENANT_ID, AZURE_SUBSCRIPTION_ID and, unless the identity trusts your GitLab, AZURE_CLIENT_SECRET as CI/CD variables, to an identity that can only read and ask for a what-if. https://docs.costroid.com/gitlab-infrastructure#sign-in-to-your-cloud says how to make one.",
	templatePlans[pulumiRecipe]: "This repository holds a Pulumi project and no Terraform, so the job costroid:pulumi prices a Pulumi stack. Set PULUMI_DIRECTORY and PULUMI_STACK in the template to your own. Then set PULUMI_ACCESS_TOKEN, AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY as CI/CD variables. A preview runs the program of the merge request's branch beside them, so use a token that can only preview the stack and a key that can only read. https://docs.costroid.com/gitlab-infrastructure#sign-in-to-your-cloud says how to make both, and has the other clouds'.",
	templatePlans[stackRecipe]:  "This repository holds CloudFormation and no Terraform, so the job costroid:cloudformation prices a CloudFormation stack. Set TEMPLATE_FILE, STACK_NAME and AWS_REGION in the template to your own. Then set AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY as CI/CD variables, to a key that can make a change set and cannot execute one. https://docs.costroid.com/gitlab-infrastructure#sign-in-to-your-cloud says what the key needs, and how to use a role in its place.",
}

const gitlabPlanToken = "Give each of them the environment scope costroid-plan, so no other job has it. Set COSTROID_GITLAB_TOKEN too, to a project access token with the role Reporter and the scope api, with the environment scope costroid-report. https://docs.costroid.com/recipes#give-the-report-a-token says which token to use on GitLab.com's Free tier. GitLab's form selects Protect variable: clear it on all of them, because a merge request of an ordinary branch does not get a protected one. Merge requests need no label, and the push opens the first."

// azurePlanNeeds is what the Azure Pipelines file leaves to the person for
// each plan it prices, azureCredential what it leaves for all, and
// azureProjectSteps what is left in Azure DevOps once the file is pushed.
var azurePlanNeeds = map[string]string{
	terraformPlan:               "The pipeline runs terraform in infra/. Set TF_DIRECTORY in the file to your own directory.",
	templatePlans[bicepRecipe]:  "This repository holds Bicep files and no Terraform, so the pipeline prices a Bicep deployment. Set BICEP_FILE, BICEP_PARAMETERS and AZURE_RESOURCE_GROUP in the file to your own. Its identity needs to read and to ask for a what-if, and nothing more.",
	templatePlans[pulumiRecipe]: "This repository holds a Pulumi project and no Terraform, so the pipeline prices a Pulumi stack. Set PULUMI_DIRECTORY and PULUMI_STACK in the file to your own, and PULUMI_ACCESS_TOKEN in a variable group. A preview runs the program of the pull request's branch beside the credentials, so use a token that can only preview the stack and a key that can only read.",
	templatePlans[stackRecipe]:  "This repository holds CloudFormation and no Terraform, so the pipeline prices a CloudFormation stack. Set TEMPLATE_FILE, STACK_NAME and AWS_REGION in the file to your own. Its key needs to make a change set, and must not be able to execute one.",
}

const (
	azureCredential   = "Then name your cloud's credential in the parameters at the top of the file: a service connection in azureConnection or awsConnection, or in secrets a variable group that holds a stored key. Azure DevOps looks each up before a build starts, so name only one that exists. https://docs.costroid.com/azure-devops#sign-in-to-your-cloud says how to make each."
	azureProjectSteps = "Three steps are then left in Azure DevOps. Create a pipeline from %s. Add it as build validation to the policies of the branch your pull requests go to. Allow the build service to contribute to pull requests on the repository. https://docs.costroid.com/azure-devops#add-it-to-your-project shows each."
)

// firstComment is said beside a costroid.yml that init commits for the first
// time: a recipe's cap gives the check no budget to state, and the check reads
// the file at the base branch.
const firstComment = "The first comment says No budget set. To hold each run to one, remove the # before policy: and before run_budget_usd in " + configFile + ", and set an amount below the cap. The check reads the base branch's file, so it applies once merged."

// secretNames lists the repository secrets a GitHub recipe needs, in order.
// The integration token is left out: a recipe sends to Costroid Platform only
// once COSTROID_PLATFORM_URL is set, and docs/connect.md keeps the token as an
// organization secret.
func secretNames(recipe []byte) []string {
	var names []string
	for _, match := range secretName.FindAllSubmatch(recipe, -1) {
		if name := string(match[1]); name != "GITHUB_TOKEN" && name != platformTokenVariable && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

// schemaNode is the part of costroid.schema.json init writes from: each key
// in the file's order, its description and its default.
type schemaNode struct {
	Description string           `json:"description"`
	Default     json.RawMessage  `json:"default"`
	Properties  schemaProperties `json:"properties"`
}

type schemaProperty struct {
	name string
	node schemaNode
}

// schemaProperties keeps an object's keys in the order the file lists them.
type schemaProperties []schemaProperty

func (p *schemaProperties) UnmarshalJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if _, err := decoder.Token(); err != nil {
		return err
	}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		name, ok := token.(string)
		if !ok {
			return fmt.Errorf("a property name reads %v", token)
		}
		var node schemaNode
		if err := decoder.Decode(&node); err != nil {
			return fmt.Errorf("property %s: %w", name, err)
		}
		*p = append(*p, schemaProperty{name: name, node: node})
	}
	return nil
}

// commentedConfig is a costroid.yml that sets nothing and names every key
// of the schema this release reads, each under its description and
// commented out. Its schema line names the schema at the pinned release, so
// a later change to the schema on main does not mark the file invalid.
func commentedConfig(release pin, deployments []string) ([]byte, error) {
	var schema schemaNode
	if err := json.Unmarshal(costroid.ConfigSchema, &schema); err != nil {
		return nil, fmt.Errorf("read the embedded schema of costroid.yml: %w", err)
	}
	var text strings.Builder
	fmt.Fprintf(&text, "# yaml-language-server: $schema=%s\n", configSchemaURL(release))
	writeComment(&text, "# ", schema.Description+" To set a key, remove the # before it and before each key it sits under. costroid validate checks the file.")
	for _, property := range schema.Properties {
		if slices.Contains(reservedKeys, property.name) {
			continue
		}
		text.WriteString("\n")
		writeCommentedKey(&text, property, "", 0)
		if property.name == clustersKey {
			writeClusters(&text, deployments)
		}
	}
	return []byte(text.String()), nil
}

// configSchemaURL is the schema of costroid.yml as the pinned release holds it.
func configSchemaURL(release pin) string {
	return "https://raw.githubusercontent.com/" + strings.TrimPrefix(modulePath, "github.com/") + "/" + release.tree() + "/costroid.schema.json"
}

// shownValues are values the costroid.yml init writes shows, commented out, for
// keys that have no default, each with the sentence that says why. The run
// budget is the one costroid demo holds its run to, so once the file is merged
// a pull request can read the budget line the demo's comment shows.
var shownValues = map[string]struct{ value, note string }{
	"policy.run_budget_usd": {
		value: strconv.Quote(demoRunBudget),
		note:  "Unset, no run is held to a budget. " + demoRunBudget + " is the budget costroid demo shows.",
	},
}

func writeCommentedKey(text *strings.Builder, property schemaProperty, parent string, depth int) {
	path := parent + property.name
	indent := strings.Repeat("  ", depth)
	prefix := "# "
	if depth > 0 {
		prefix = "# " + indent + "# "
	}
	writeComment(text, prefix, property.node.Description)
	line := "# " + indent + property.name + ":"
	if len(property.node.Default) > 0 {
		line += " " + string(property.node.Default)
	} else if shown, ok := shownValues[path]; ok {
		writeComment(text, prefix, shown.note)
		line += " " + shown.value
	}
	text.WriteString(line + "\n")
	for _, child := range property.node.Properties {
		writeCommentedKey(text, child, path+".", depth+1)
	}
}

func writeComment(text *strings.Builder, prefix, comment string) {
	if comment == "" {
		return
	}
	for line := range strings.SplitSeq(strings.TrimSuffix(wrap(comment, usageWidth-len(prefix)), "\n"), "\n") {
		text.WriteString(prefix + line + "\n")
	}
}

// edit replaces remove lines of a file, from the line at, with lines. With a
// remove of 0 it adds lines before the line at, or at the end when at is the
// line count.
type edit struct {
	at, remove int
	lines      []string
}

// agentStep is where a workflow runs an agent's own action.
type agentStep struct {
	jobKey, job, steps, step *yaml.Node
	action                   agentAction
}

// workflowPatch is what --existing adds to a workflow, and a sentence on what
// it adds to the agent's step: the cap it states, or the codex-home it gives.
// appSignIn says the step signs in as the Claude GitHub App.
type workflowPatch struct {
	edits     []edit
	note      string
	appSignIn bool
	// onBranch says the agent's job hands on the branch it makes for an issue,
	// and the report job reads it.
	onBranch bool
}

// addInputs adds inputs after a block's stage line, and the cap's lines after
// the line that opens with capAfter, each in that line's indentation.
func addInputs(block, inputs []string, capAfter string, cap []string) []string {
	out := make([]string, 0, len(block)+len(cap)+len(inputs))
	for _, line := range block {
		out = append(out, line)
		trimmed := strings.TrimLeft(line, " ")
		indent := line[:len(line)-len(trimmed)]
		if strings.HasPrefix(trimmed, "stage: ") {
			out = append(out, indented(indent, inputs)...)
		}
		if capAfter != "" && strings.HasPrefix(trimmed, capAfter) {
			out = append(out, indented(indent, cap)...)
		}
	}
	return out
}

// receiptSteps is what --receipts leaves to each developer, and who reads what
// they post.
const receiptSteps = "Each developer runs costroid receipt on once in their clone, which shows what it would post and asks them first. Each git push then brings one comment on their own pull request up to date. Everyone who can read the pull request can read it: session ids, days, models and token counts, and no prompt, path or code. Until its author posts one, the report says that no developer-machine sessions are stated. https://docs.costroid.com/receipt says more."

// platformNeeds is what the ingest job needs besides the variable, and
// connectNeeds the same once init wrote the connect workflow.
const (
	platformNeeds = "The ingest job sends the rows once the integration token is set as COSTROID_PLATFORM_TOKEN and the owner is bound to the platform. https://docs.costroid.com/connect says how."
	connectNeeds  = "The ingest job sends the rows once the integration token is set as COSTROID_PLATFORM_TOKEN and the owner is bound to the platform. The workflow costroid-connect.yml binds it from the default branch, on a push when that branch is protected and on its daily schedule otherwise. https://docs.costroid.com/connect says how."
)

// blocksByHand ends each refusal of a workflow init cannot write into.
const blocksByHand = "https://docs.costroid.com/existing-workflow shows the two blocks to add by hand"

func printExistingPatch(repo repository, flags initFlags, release pin, recipes fs.FS, stdout, stderr io.Writer) int {
	shown := filepath.ToSlash(flags.existing)
	source, err := os.ReadFile(repo.file(flags.existing))
	if err != nil {
		return cli.Fail(stderr, err)
	}
	if flags.platformURL != "" && sendsToPlatform(repo.file(flags.existing)) {
		// The check is here already, so all that is missing is what binds the owner.
		connect, left, err := existingConnect(repo, flags, recipes, release, stderr)
		if errors.Is(err, errRecipeRule) {
			return exitRejected
		}
		if err != nil {
			return cli.Fail(stderr, err)
		}
		if !left {
			fmt.Fprint(stdout, newFileDiff(connectWorkflow, connect))
			cli.Say(stderr, "costroid: %s already calls %s and sends its rows once %s is set, so init printed a patch for %s alone, and wrote nothing\n", shown, costroidActionPath, platformVariable, connectWorkflow)
			said := cli.Notes(stderr)
			fmt.Fprint(said, wrap("Apply it from the repository's root with git apply, and set the platform's address with:", usageWidth))
			fmt.Fprintf(said, "  %s\n", variableCommand(flags.platformURL))
			fmt.Fprint(said, wrap(connectNeeds, usageWidth))
			return 0
		}
	}
	if bytes.Contains(source, []byte(costroidActionPath+"@")) {
		cli.Say(stderr, "costroid: %s already calls %s, so init has nothing to add\n", shown, costroidActionPath)
		if flags.receipts {
			cli.Say(stderr, "costroid: to have its report read receipts, add %s under with: on the step whose stage is report, or on the job that calls %s\n", receiptsInput, reportWorkflowPath)
		}
		return 0
	}
	lines, endsWithNewline := splitLines(source)
	patch, err := existingEdits(source, lines, release, flags)
	if err != nil {
		return cli.Fail(stderr, fmt.Errorf("%s: %w", shown, err))
	}
	connect, connectLeft, err := existingConnect(repo, flags, recipes, release, stderr)
	if errors.Is(err, errRecipeRule) {
		return exitRejected
	}
	if err != nil {
		return cli.Fail(stderr, err)
	}
	settings, err := missingSettings(repo, release)
	if err != nil {
		return cli.Fail(stderr, err)
	}
	fmt.Fprint(stdout, unifiedDiff(shown, lines, endsWithNewline, patch.edits))
	if connect != nil {
		fmt.Fprint(stdout, newFileDiff(connectWorkflow, connect))
		cli.Say(stderr, "costroid: printed a patch for %s and %s, and wrote nothing\n", shown, connectWorkflow)
	} else {
		cli.Say(stderr, "costroid: printed a patch for %s, and wrote nothing\n", shown)
	}
	if settings != nil {
		fmt.Fprint(stdout, newFileDiff(configFile, settings))
		cli.Say(stderr, "costroid: the patch makes %s too, with every key commented out\n", configFile)
	}
	if connectLeft {
		cli.Say(stderr, "costroid: %s exists, and init left it as it is\n", connectWorkflow)
	}
	said := cli.Notes(stderr)
	runsOn := "on pull requests alone"
	if patch.onBranch {
		runsOn = "on pull requests and on the branch Claude makes for an issue"
	}
	text := fmt.Sprintf("Apply it from the repository's root with git apply. Your job keeps the permissions it has, and the read step asks for nothing more. The report job holds checks: write and pull-requests: write, runs %s, and runs nothing the pull request wrote. https://docs.costroid.com/existing-workflow says more.", runsOn)
	if patch.note != "" {
		text += " " + patch.note
	}
	fmt.Fprint(said, wrap(text, usageWidth))
	if settings != nil && len(flags.later) == 0 {
		others, err := existingWorkflows(repo.root)
		if err != nil {
			return cli.Fail(stderr, err)
		}
		var names []string
		for _, workflow := range others {
			if name := filepath.ToSlash(workflow.path); name != shown {
				names = append(names, name)
			}
		}
		if len(names) > 0 {
			runs := "runs"
			if len(names) > 1 {
				runs = "each run"
			}
			fmt.Fprint(said, "\n"+wrap(fmt.Sprintf(patchInTurn, joinNames(names), runs), usageWidth))
		}
	}
	if bytes.Contains(source, []byte("claude_code_oauth_token")) {
		fmt.Fprint(said, wrap(subscriptionBasis, usageWidth))
	}
	if other, err := reportingWorkflow(repo.root, shown); err == nil && other != "" && !reportsAgent(repo.file(filepath.FromSlash(other))) {
		fmt.Fprint(said, "\n"+wrap(fmt.Sprintf(twoReports, other), usageWidth))
	}
	for _, note := range eventNotes(source, patch.appSignIn, patch.onBranch) {
		fmt.Fprint(said, "\n"+wrap(note, usageWidth))
	}
	if flags.receipts {
		fmt.Fprint(said, "\n"+wrap(receiptSteps, usageWidth))
	}
	if flags.platformURL != "" {
		fmt.Fprint(said, "\n"+wrap("The ingest job holds id-token: write and reads the platform's address from a repository variable. Set it with:", usageWidth))
		fmt.Fprintf(said, "  %s\n", variableCommand(flags.platformURL))
		needs := platformNeeds
		if connect != nil {
			needs = connectNeeds
		}
		fmt.Fprint(said, wrap(needs, usageWidth))
	}
	return 0
}

// patchInTurn is said where another workflow can take a patch too: git refuses
// a patch that makes a file an earlier one made.
const patchInTurn = "%s %s an agent too. Apply this patch before you print the next one, which then leaves out " + configFile + "."

// missingSettings is the costroid.yml the --existing patch makes, with every
// key commented out, and nil where the repository holds one.
func missingSettings(repo repository, release pin) ([]byte, error) {
	switch _, err := os.Lstat(repo.file(configFile)); {
	case err == nil:
		return nil, nil
	case !errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("read %s: %w", configFile, err)
	}
	return commentedConfig(release, nil)
}

// appSkipsChange is what --existing says of a claude-code-action step with no
// github_token: the token exchange behind the Claude GitHub App refuses a
// workflow file that differs from the default branch's, and the action then
// ends without a run.
const appSkipsChange = "The pull request that adds this patch shows no figure. claude-code-action signs in as the Claude GitHub App here, and it skips a pull request that changes its own workflow. Merge the patch, and the next pull request shows one."

// existingConnect is the connect workflow the --existing patch creates when
// --platform-url is given, pinned as its other blocks are. left is true when
// the repository holds a connect workflow already, which the patch leaves as
// it is.
func existingConnect(repo repository, flags initFlags, recipes fs.FS, release pin, stderr io.Writer) (recipe []byte, left bool, err error) {
	if flags.platformURL == "" {
		return nil, false, nil
	}
	exists, err := connectExists(repo)
	if err != nil || exists {
		return nil, exists, err
	}
	recipe, err = pinnedConnect(recipes, release, stderr)
	return recipe, false, err
}

// newFileDiff prints a unified diff that creates the file name with data.
func newFileDiff(name string, data []byte) string {
	lines, endsWithNewline := splitLines(data)
	var out strings.Builder
	fmt.Fprintf(&out, "--- /dev/null\n+++ b/%s\n@@ -0,0 +1,%d @@\n", name, len(lines))
	for _, line := range lines {
		out.WriteString("+" + line + "\n")
	}
	if !endsWithNewline {
		out.WriteString("\\ No newline at end of file\n")
	}
	return out.String()
}

// variableCommand sets the repository variable the ingest job reads.
func variableCommand(platformURL string) string {
	return "gh variable set " + platformVariable + " --body " + platformURL
}

// existingEdits finds the one step that runs an agent's action, of
// flags.agent's when it is set, and the end of the jobs block, and returns
// the read step and the report job to add there, in the indentation the file
// already uses, with the cap, the answer's opt-in and the ingest job the
// flags ask for.
func existingEdits(source []byte, lines []string, release pin, flags initFlags) (workflowPatch, error) {
	jobsKey, jobs, err := workflowJobs(source)
	if err != nil {
		return workflowPatch{}, err
	}
	found := agentSteps(jobs, flags.agent)
	if len(found) != 1 {
		return workflowPatch{}, fmt.Errorf("runs %s in %d steps, and init adds to exactly one: %s", actionNames(flags.agent), len(found), blocksByHand)
	}
	step := found[0]
	stepID, addID, err := agentStepID(step)
	if err != nil {
		return workflowPatch{}, err
	}
	dash, err := dashIndent(lines, step.step)
	if err != nil {
		return workflowPatch{}, fmt.Errorf("writes the %s step in a layout init does not write into: %s", step.action.agent, blocksByHand)
	}
	jobIndent := step.jobKey.Column - 1
	unit := step.job.Content[0].Column - 1 - jobIndent
	if step.job.Style&yaml.FlowStyle != 0 || unit <= 0 {
		return workflowPatch{}, errors.New("indents the job in a way init does not write into: " + blocksByHand)
	}
	reportName, err := freeJobName(jobs, "report")
	if err != nil {
		return workflowPatch{}, err
	}
	var patch workflowPatch
	var readCap, reportCap []string
	if flags.budgetUSD != "" && step.action.uses != claudeCodeAction {
		return workflowPatch{}, fmt.Errorf("--budget-usd sets the cap init adds to the claude_args of %s, and the step runs %s, which takes none", claudeCodeAction, step.action.uses)
	}
	if step.action.uses == claudeCodeAction {
		held, err := claudeCap(lines, step, dash, unit, cmp.Or(flags.budgetUSD, defaultBudgetUSD))
		if err != nil {
			return workflowPatch{}, err
		}
		patch.edits, patch.note = held.edits, held.note
		patch.appSignIn = field(field(step.step, "with"), "github_token") == nil
		if flags.budgetUSD != "" && len(held.edits) == 0 {
			patch.note += fmt.Sprintf(" --budget-usd %s is not used, because init adds a cap only to claude_args it can read that hold none.", flags.budgetUSD)
		}
		if readCap, reportCap, err = held.inputs(); err != nil {
			return workflowPatch{}, err
		}
	}
	var added []string
	if addID {
		added = append(added, strings.Repeat(" ", step.step.Column-1)+"id: "+stepID)
	}
	if step.action.uses == codexAction {
		home, err := existingHome(lines, step, dash, unit)
		if err != nil {
			return workflowPatch{}, err
		}
		patch.edits, patch.note = home.edits, home.note
		read, err := codexReadStep(dash, unit, stepID, home.value, release)
		if err != nil {
			return workflowPatch{}, err
		}
		added = append(added, addInputs(read, flags.agentInputs(), "", nil)...)
	} else {
		added = append(added, addInputs(readStep(dash, unit, stepID, release), flags.agentInputs(), "execution-file:", readCap)...)
	}
	var report []string
	if step.action.uses == claudeCodeAction && startsOnIssue(source) {
		var output edit
		if output, patch.onBranch = handsOnBranch(lines, step, unit, stepID); patch.onBranch {
			patch.edits = append(patch.edits, output)
		}
	}
	condition := reportCondition(source, step.jobKey.Value, patch.onBranch)
	if flags.reportWorkflow {
		report = reportCall(jobIndent, unit, reportName, step.jobKey.Value, condition, release, flags.reportInputs(), reportCap)
	} else {
		report = addInputs(reportJob(jobIndent, unit, reportName, step.jobKey.Value, condition, release), flags.reportInputs(), "stage: report", reportCap)
	}
	if patch.onBranch {
		// The agent's result is the last input of both forms.
		last := report[len(report)-1]
		indent := last[:len(last)-len(strings.TrimLeft(last, " "))]
		report = append(report, indent+agentBranchInput+": ${{ needs."+step.jobKey.Value+".outputs."+agentBranchInput+" }}")
	}
	jobsAdded := append([]string{""}, report...)
	if flags.platformURL != "" {
		ingestName, err := freeJobName(jobs, "ingest")
		if err != nil {
			return workflowPatch{}, err
		}
		jobsAdded = append(append(jobsAdded, ""), ingestJob(jobIndent, unit, ingestName, step.jobKey.Value, release)...)
	}
	patch.edits = append(patch.edits,
		edit{at: blockEnd(lines, step.step.Line-1, dash) + 1, lines: added},
		edit{at: blockEnd(lines, jobsKey.Line-1, jobsKey.Column-1) + 1, lines: jobsAdded},
	)
	slices.SortStableFunc(patch.edits, func(a, b edit) int { return a.at - b.at })
	return patch, nil
}

// workflowJobs is a workflow's jobs block, with its key.
func workflowJobs(source []byte) (*yaml.Node, *yaml.Node, error) {
	var document yaml.Node
	if err := yaml.Unmarshal(source, &document); err != nil {
		return nil, nil, fmt.Errorf("not valid YAML: %w", err)
	}
	if len(document.Content) != 1 {
		return nil, nil, errors.New("holds no workflow: name the file that runs your agent")
	}
	jobsKey, jobs := mappingPair(document.Content[0], "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode || jobs.Style&yaml.FlowStyle != 0 {
		return nil, nil, errors.New("has no jobs block to add to: " + blocksByHand)
	}
	return jobsKey, jobs, nil
}

// defaultBudgetUSD is the cap --existing adds to claude_args that hold none
// when --budget-usd names no other, the recipes' own.
const defaultBudgetUSD = "5"

var (
	// capFlag finds --max-budget-usd in claude_args, and capValue reads its
	// figure: one expression, a quoted word or a bare one.
	capFlag  = regexp.MustCompile(`(?:^|\s)--max-budget-usd(?:[\s=]|$)`)
	capValue = regexp.MustCompile(`(?:^|\s)--max-budget-usd(?:=|\s+)(\$\{\{[^}]*\}\}|"[^"]*"|'[^']*'|\S+)`)
	// budgetAmount is a figure the read stage takes as budget-usd.
	budgetAmount = regexp.MustCompile(`^(?:[0-9]+(?:\.[0-9]+)?|\$\{\{[^}]*\}\})$`)
	// wholeExpression is an input that is one expression and nothing else.
	wholeExpression = regexp.MustCompile(`^\$\{\{[^}]*\}\}$`)
)

// heldCap is the cap a claude-code-action step holds once the patch applies:
// the edits that add --max-budget-usd to its claude_args, the figure, and the
// claude_args the read step is told. budget is empty when no cap is read.
// inputs gives them as YAML lines without their indentation.
type heldCap struct {
	edits        []edit
	budget, args string
	note         string
}

// inputs are the YAML lines of the cap for the read step and the report job.
func (c heldCap) inputs() ([]string, []string, error) {
	if c.budget == "" {
		return nil, nil, nil
	}
	budget, err := yamlEntry("budget-usd", c.budget)
	if err != nil {
		return nil, nil, err
	}
	args, err := yamlEntry("claude-args", c.args)
	if err != nil {
		return nil, nil, err
	}
	return append(slices.Clone(budget), args...), budget, nil
}

// yamlEntry is key: value as YAML lines, the value quoted or folded as YAML
// needs it.
func yamlEntry(key, value string) ([]string, error) {
	var data bytes.Buffer
	encoder := yaml.NewEncoder(&data)
	encoder.SetIndent(2)
	if err := encoder.Encode(map[string]string{key: value}); err != nil {
		return nil, fmt.Errorf("write %s: %w", key, err)
	}
	if err := encoder.Close(); err != nil {
		return nil, fmt.Errorf("write %s: %w", key, err)
	}
	return strings.Split(strings.TrimSuffix(data.String(), "\n"), "\n"), nil
}

// indented puts indent before each line that is not empty.
func indented(indent string, lines []string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		if line != "" {
			out[i] = indent + line
		}
	}
	return out
}

// claudeCap reads the cap a claude-code-action step's claude_args hold, and
// adds --max-budget-usd budget when they hold none. A layout init does not
// write into leaves the step as it is, with a note that says why.
func claudeCap(lines []string, step agentStep, dash, unit int, budget string) (heldCap, error) {
	withKey, with := mappingPair(step.step, "with")
	keys := strings.Repeat(" ", step.step.Column-1)
	added := "claude_args: --max-budget-usd " + budget
	switch {
	case withKey == nil:
		at := blockEnd(lines, step.step.Line-1, dash) + 1
		return addedCap(lines, step, budget, edit{at: at, lines: []string{keys + "with:", keys + strings.Repeat(" ", unit) + added}})
	case with.Kind == yaml.ScalarNode && with.Tag == "!!null" && with.Value == "":
		child := strings.Repeat(" ", withKey.Column-1+unit)
		return addedCap(lines, step, budget, edit{at: blockEnd(lines, withKey.Line-1, withKey.Column-1) + 1, lines: []string{child + added}})
	case with.Kind != yaml.MappingNode || with.Style&yaml.FlowStyle != 0:
		return unheldCap("its with is written in a layout init does not write into"), nil
	}
	argsKey, args := mappingPair(with, "claude_args")
	switch {
	case args == nil:
		at := blockEnd(lines, withKey.Line-1, withKey.Column-1) + 1
		return addedCap(lines, step, budget, edit{at: at, lines: []string{strings.Repeat(" ", with.Column-1) + added}})
	case args.Kind != yaml.ScalarNode:
		return unheldCap("its claude_args are not text"), nil
	case wholeExpression.MatchString(strings.TrimSpace(args.Value)):
		return unheldCap("its claude_args are one expression, which init cannot read"), nil
	case capFlag.MatchString(withoutComments(args.Value)):
		return statedCap(args.Value), nil
	}
	end := blockEnd(lines, argsKey.Line-1, argsKey.Column-1)
	if args.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		indent := contentIndent(lines[argsKey.Line : end+1])
		if indent == "" {
			return unheldCap("its claude_args are an empty block"), nil
		}
		return addedCap(lines, step, budget, edit{at: end + 1, lines: []string{indent + "--max-budget-usd " + budget}})
	}
	if end != argsKey.Line-1 || args.Line != argsKey.Line {
		return unheldCap("its claude_args run over more than one line"), nil
	}
	value, err := yamlScalar(strings.TrimSpace(args.Value + " --max-budget-usd " + budget))
	if err != nil {
		return heldCap{}, err
	}
	line := lines[args.Line-1][:args.Column-1] + value
	if args.LineComment != "" {
		line += " " + args.LineComment
	}
	return addedCap(lines, step, budget, edit{at: args.Line - 1, remove: 1, lines: []string{line}})
}

// addedCap is the cap once change adds --max-budget-usd budget to the step: it
// reads the patched workflow back and takes the claude_args it holds.
func addedCap(lines []string, step agentStep, budget string, change edit) (heldCap, error) {
	patched := []byte(strings.Join(applyEdits(lines, []edit{change}), "\n") + "\n")
	_, jobs, err := workflowJobs(patched)
	if err != nil {
		return heldCap{}, fmt.Errorf("adding --max-budget-usd would not read back: %w", err)
	}
	found := agentSteps(jobs, step.action.agent)
	if len(found) != 1 {
		return heldCap{}, errors.New("adding --max-budget-usd would not read back: https://docs.costroid.com/existing-workflow#hold-each-run-to-a-cap shows the lines to add by hand")
	}
	args := field(field(found[0].step, "with"), "claude_args")
	if args == nil || !capFlag.MatchString(withoutComments(args.Value)) {
		return heldCap{}, errors.New("adding --max-budget-usd would not read back: https://docs.costroid.com/existing-workflow#hold-each-run-to-a-cap shows the lines to add by hand")
	}
	return heldCap{
		edits:  []edit{change},
		budget: budget,
		args:   args.Value,
		note:   fmt.Sprintf("The patch adds --max-budget-usd %s to the claude_args of the claude-code-action step, so Claude Code stops a run once its own estimate passes %s, and gives the read step and the report job that cap. To change the cap, change it in claude_args, in claude-args and in both budget-usd inputs.", budget, capAmount(budget)),
	}, nil
}

// statedCap is the cap claude_args already hold: the last --max-budget-usd
// given, as claude-code-action reads them.
func statedCap(args string) heldCap {
	matches := capValue.FindAllStringSubmatch(withoutComments(args), -1)
	if len(matches) == 0 {
		return unheldCap("its claude_args hold --max-budget-usd with no figure")
	}
	figure := strings.Trim(matches[len(matches)-1][1], `"'`)
	if !budgetAmount.MatchString(figure) {
		return unheldCap(fmt.Sprintf("its claude_args hold --max-budget-usd %s, which init does not read as an amount", figure))
	}
	return heldCap{
		budget: figure,
		args:   args,
		note:   fmt.Sprintf("The read step and the report job are given the cap the step's claude_args hold, --max-budget-usd %s.", figure),
	}
}

func unheldCap(reason string) heldCap {
	return heldCap{note: "The claude-code-action step's claude_args are left as they are, because " + reason + ", so the patch states no cap. https://docs.costroid.com/existing-workflow#hold-each-run-to-a-cap shows the lines to add by hand."}
}

// withoutComments drops the lines of claude_args that start with #, as
// claude-code-action does.
func withoutComments(args string) string {
	var kept []string
	for line := range strings.SplitSeq(args, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// contentIndent is the indentation of the first line of a block scalar's
// content that is not empty.
func contentIndent(content []string) string {
	for _, line := range content {
		if trimmed := strings.TrimLeft(line, " "); trimmed != "" {
			return line[:len(line)-len(trimmed)]
		}
	}
	return ""
}

// yamlScalar is value as one YAML scalar, quoted where YAML needs it.
func yamlScalar(value string) (string, error) {
	data, err := yaml.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("write claude_args: %w", err)
	}
	return strings.TrimSuffix(string(data), "\n"), nil
}

// applyEdits is lines with edits applied. Edits are in the order of their
// lines.
func applyEdits(lines []string, edits []edit) []string {
	var out []string
	next := 0
	for _, change := range edits {
		out = append(out, lines[next:change.at]...)
		out = append(out, change.lines...)
		next = change.at + change.remove
	}
	return append(out, lines[next:]...)
}

// actionNames names the actions --existing looks for.
func actionNames(agent string) string {
	if action := actionFor(agent); action.uses != "" {
		return action.uses
	}
	names := make([]string, len(agentActions))
	for i, action := range agentActions {
		names[i] = action.uses
	}
	return strings.Join(names, " or ")
}

// agentSteps finds every step that runs an agent's action, or only agent's
// when it is set.
func agentSteps(jobs *yaml.Node, agent string) []agentStep {
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		return nil
	}
	var found []agentStep
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		_, steps := mappingPair(jobs.Content[i+1], "steps")
		if steps == nil || steps.Kind != yaml.SequenceNode {
			continue
		}
		for _, step := range steps.Content {
			uses := field(step, "uses")
			if uses == nil {
				continue
			}
			for _, action := range agentActions {
				if (agent == "" || agent == action.agent) && strings.HasPrefix(strings.ToLower(uses.Value), action.uses+"@") {
					found = append(found, agentStep{jobKey: jobs.Content[i], job: jobs.Content[i+1], steps: steps, step: step, action: action})
				}
			}
		}
	}
	return found
}

// agentStepID is the id the read step names: the step's own, or one init
// adds when it has none.
func agentStepID(found agentStep) (string, bool, error) {
	if id := field(found.step, "id"); id != nil {
		return id.Value, false, nil
	}
	for _, other := range found.steps.Content {
		if id := field(other, "id"); id != nil && id.Value == found.action.stepID {
			return "", false, fmt.Errorf("another step of job %s has the id %s: give the %s step an id and run init again", found.jobKey.Value, found.action.stepID, found.action.agent)
		}
	}
	return found.action.stepID, true, nil
}

// dashIndent is the column, from 0, of the dash that opens a list item.
func dashIndent(lines []string, item *yaml.Node) (int, error) {
	layout := errors.New("an item in a layout init does not write into")
	if item.Style&yaml.FlowStyle != 0 || item.Line < 1 || item.Line > len(lines) || item.Column < 3 || len(lines[item.Line-1]) < item.Column-1 {
		return 0, layout
	}
	prefix := lines[item.Line-1][:item.Column-1]
	if strings.TrimSpace(prefix) != "-" {
		return 0, layout
	}
	return strings.Index(prefix, "-"), nil
}

// freeJobName is name, or costroid-name when the workflow has a job of that
// name.
func freeJobName(jobs *yaml.Node, name string) (string, error) {
	for _, candidate := range []string{name, "costroid-" + name} {
		if _, job := mappingPair(jobs, candidate); job == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("already has jobs named %s and costroid-%s", name, name)
}

func mappingPair(node *yaml.Node, key string) (*yaml.Node, *yaml.Node) {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i], node.Content[i+1]
		}
	}
	return nil, nil
}

// blockEnd is the index of the last line of the block that opens on line
// start: the last line before one indented no deeper than indent.
func blockEnd(lines []string, start, indent int) int {
	last := start
	for i := start + 1; i < len(lines); i++ {
		trimmed := strings.TrimLeft(lines[i], " ")
		if trimmed == "" {
			continue
		}
		if len(lines[i])-len(trimmed) <= indent {
			break
		}
		last = i
	}
	return last
}

// readStep is docs/existing-workflow.md's first block.
func readStep(dash, unit int, stepID string, release pin) []string {
	key := strings.Repeat(" ", dash+2)
	child := key + strings.Repeat(" ", unit)
	return []string{
		strings.Repeat(" ", dash) + "- name: Read what the run cost",
		key + "if: always() && steps." + stepID + ".outputs.execution_file != ''",
		key + "uses: " + release.uses(),
		key + "with:",
		child + "stage: read",
		child + "execution-file: ${{ steps." + stepID + ".outputs.execution_file }}",
		child + "billing-account: ${{ github.repository_owner }}",
	}
}

// codexHomeDirectory is the codex-home recipes/github-codex-action.yml gives
// the action, and the --existing patch gives a step that sets none.
const codexHomeDirectory = "${{ runner.temp }}/codex-home"

// stepEnvironment finds the names of the variables an expression reads from
// env.
var stepEnvironment = regexp.MustCompile(`\benv\.([A-Za-z_][A-Za-z0-9_]*)`)

// heldHome is the codex-home the read step reads once the patch applies: the
// edits that add it, value, and a sentence on what the edits do. A step that
// sets its own codex-home takes no edits.
type heldHome struct {
	edits []edit
	value string
	note  string
}

// existingHome reads the codex-home of an openai/codex-action step. A step that
// sets none gets the recipe's: the step that makes the directory, before the
// action's step, and the input. One the read step cannot read is refused.
func existingHome(lines []string, step agentStep, dash, unit int) (heldHome, error) {
	withKey, with := mappingPair(step.step, "with")
	if home := field(with, "codex-home"); home != nil {
		return statedHome(step, home)
	}
	keys := strings.Repeat(" ", step.step.Column-1)
	input := "codex-home: " + codexHomeDirectory
	var change edit
	switch {
	case withKey == nil:
		change = edit{at: blockEnd(lines, step.step.Line-1, dash) + 1, lines: []string{keys + "with:", keys + strings.Repeat(" ", unit) + input}}
	case with.Kind == yaml.ScalarNode && with.Tag == "!!null" && with.Value == "":
		change = edit{at: blockEnd(lines, withKey.Line-1, withKey.Column-1) + 1, lines: []string{strings.Repeat(" ", withKey.Column-1+unit) + input}}
	case with.Kind != yaml.MappingNode || with.Style&yaml.FlowStyle != 0:
		return heldHome{}, errors.New("its openai/codex-action step writes its with in a layout init does not write into: add the codex-home step and input by hand, as https://docs.costroid.com/existing-workflow#on-openaicodex-action shows them")
	default:
		change = edit{at: blockEnd(lines, withKey.Line-1, withKey.Column-1) + 1, lines: []string{strings.Repeat(" ", with.Column-1) + input}}
	}
	made := edit{at: commentsAbove(lines, step.step.Line-1, dash), lines: makeHomeStep(dash, unit)}
	if err := readsBackHome([]edit{made, change}, lines, step); err != nil {
		return heldHome{}, err
	}
	return heldHome{
		edits: []edit{made, change},
		value: codexHomeDirectory,
		note:  "The patch gives the openai/codex-action step a codex-home under runner.temp, which a step before it makes for the job, so the read step reads this job's run alone.",
	}, nil
}

// statedHome is the codex-home a step sets already, when the read step, a
// step of its own, can read it: one line of text that reads no variable of
// the action step's own env.
func statedHome(step agentStep, home *yaml.Node) (heldHome, error) {
	refused := errors.New("its openai/codex-action step sets a codex-home the read step cannot read: set it to one directory made for the job under runner.temp, as recipes/github-codex-action.yml does, or leave it out and init adds one, then run init again")
	if home.Kind != yaml.ScalarNode || strings.TrimSpace(home.Value) == "" || strings.Contains(home.Value, "\n") {
		return heldHome{}, refused
	}
	own := field(step.step, "env")
	for _, match := range stepEnvironment.FindAllStringSubmatch(home.Value, -1) {
		if _, set := mappingPair(own, match[1]); set != nil {
			return heldHome{}, refused
		}
	}
	return heldHome{value: home.Value}, nil
}

// commentsAbove is the first of the comment lines right above line at, in
// the indentation of the step's dash, or line at when there are none, so a
// step added there leaves a step's comment above that step.
func commentsAbove(lines []string, at, dash int) int {
	prefix := strings.Repeat(" ", dash) + "#"
	for at > 0 && strings.HasPrefix(lines[at-1], prefix) {
		at--
	}
	return at
}

// makeHomeStep is the step of recipes/github-codex-action.yml that makes the
// codex-home for the job.
func makeHomeStep(dash, unit int) []string {
	key := strings.Repeat(" ", dash+2)
	child := key + strings.Repeat(" ", unit)
	return []string{
		strings.Repeat(" ", dash) + "# Costroid reads the run from this directory once the action ends. It is",
		strings.Repeat(" ", dash) + "# made for this job, so every rollout file in it is this job's.",
		strings.Repeat(" ", dash) + "- name: Make the Codex home",
		key + "env:",
		child + "CODEX_HOME: " + codexHomeDirectory,
		key + "run: |",
		child + `mkdir -p "$CODEX_HOME"`,
		child + `echo 'otel.log_user_prompt=false' >"$CODEX_HOME/config.toml"`,
	}
}

// readsBackHome applies the edits that add the codex-home and reads the
// workflow back: the action's step must hold it.
func readsBackHome(edits []edit, lines []string, step agentStep) error {
	failed := errors.New("adding codex-home would not read back: add the codex-home step and input by hand, as https://docs.costroid.com/existing-workflow#on-openaicodex-action shows them")
	_, jobs, err := workflowJobs([]byte(strings.Join(applyEdits(lines, edits), "\n") + "\n"))
	if err != nil {
		return failed
	}
	found := agentSteps(jobs, step.action.agent)
	if len(found) != 1 {
		return failed
	}
	if home := field(field(found[0].step, "with"), "codex-home"); home == nil || home.Value != codexHomeDirectory {
		return failed
	}
	return nil
}

// codexReadStep reads a codex-action run from the codex-home its step was
// given, as recipes/github-codex-action.yml does.
func codexReadStep(dash, unit int, stepID, home string, release pin) ([]string, error) {
	value, err := yaml.Marshal(home)
	if err != nil {
		return nil, fmt.Errorf("write its codex-home: %w", err)
	}
	key := strings.Repeat(" ", dash+2)
	child := key + strings.Repeat(" ", unit)
	return []string{
		strings.Repeat(" ", dash) + "- name: Read what the run cost",
		key + "if: always() && steps." + stepID + ".outcome != 'skipped'",
		key + "uses: " + release.uses(),
		key + "with:",
		child + "stage: read",
		child + "codex-home: " + strings.TrimSuffix(string(value), "\n"),
		child + "billing-account: ${{ github.repository_owner }}",
	}, nil
}

// reportJob is docs/existing-workflow.md's second block, under the condition
// reportCondition gives.
func reportJob(indent, unit int, name, agentJob, condition string, release pin) []string {
	at := func(level int) string { return strings.Repeat(" ", indent+level*unit) }
	step := at(2) + "  "
	return []string{
		at(0) + name + ":",
		at(1) + "needs: " + agentJob,
		at(1) + "if: " + condition,
		at(1) + "runs-on: ubuntu-24.04",
		at(1) + "timeout-minutes: 5",
		at(1) + "permissions:",
		at(2) + "checks: write",
		at(2) + "contents: read",
		at(2) + "pull-requests: write",
		at(1) + "steps:",
		at(2) + "- uses: " + release.uses(),
		step + "with:",
		step + strings.Repeat(" ", unit) + "stage: report",
		step + strings.Repeat(" ", unit) + "agent-result: ${{ needs." + agentJob + ".result }}",
	}
}

// reportCall is docs/existing-workflow.md's report job in one call: the
// report workflow at the read step's commit, given the inputs the report
// job's step takes, in the same order.
func reportCall(indent, unit int, name, agentJob, condition string, release pin, inputs, cap []string) []string {
	at := func(level int) string { return strings.Repeat(" ", indent+level*unit) }
	lines := []string{
		at(0) + name + ":",
		at(1) + "needs: " + agentJob,
		at(1) + "if: " + condition,
		at(1) + "permissions:",
		at(2) + "checks: write",
		at(2) + "contents: read",
		at(2) + "pull-requests: write",
		at(1) + "uses: " + release.reportWorkflow(),
		at(1) + "with:",
	}
	lines = append(lines, indented(at(2), inputs)...)
	lines = append(lines, indented(at(2), cap)...)
	return append(lines, at(2)+"agent-result: ${{ needs."+agentJob+".result }}")
}

// ingestJob sends the rows the read step kept to Costroid Platform, as the
// recipes' ingest job does, once the repository variable names it.
func ingestJob(indent, unit int, name, agentJob string, release pin) []string {
	at := func(level int) string { return strings.Repeat(" ", indent+level*unit) }
	with := at(2) + "  " + strings.Repeat(" ", unit)
	return []string{
		at(0) + name + ":",
		at(1) + "needs: " + agentJob,
		at(1) + "if: always() && needs." + agentJob + ".result != 'skipped' && vars." + platformVariable + " != ''",
		at(1) + "runs-on: ubuntu-24.04",
		at(1) + "timeout-minutes: 5",
		at(1) + "permissions:",
		at(2) + "id-token: write",
		at(1) + "steps:",
		at(2) + "- uses: " + release.uses(),
		at(2) + "  with:",
		with + "stage: ingest",
		with + "platform-url: ${{ vars." + platformVariable + " }}",
		with + "installation-id: github-owner:${{ github.repository_owner_id }}",
		with + "platform-token: ${{ secrets." + platformTokenVariable + " }}",
	}
}

// splitLines splits a file into its lines, and says whether the last one
// ends with a newline.
func splitLines(source []byte) ([]string, bool) {
	text := string(source)
	endsWithNewline := strings.HasSuffix(text, "\n")
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n"), endsWithNewline
}

const diffContext = 3

// unifiedDiff prints the edits as a unified diff with three lines of context.
// Edits are in the order of their lines.
func unifiedDiff(name string, lines []string, endsWithNewline bool, edits []edit) string {
	var out strings.Builder
	fmt.Fprintf(&out, "--- a/%s\n+++ b/%s\n", name, name)
	shift := 0
	for len(edits) > 0 {
		count, end := 1, edits[0].at+edits[0].remove
		for count < len(edits) && edits[count].at-diffContext <= end+diffContext {
			end = max(end, edits[count].at+edits[count].remove)
			count++
		}
		hunk := edits[:count]
		edits = edits[count:]
		start, stop := max(0, hunk[0].at-diffContext), min(len(lines), end+diffContext)
		added, removed := 0, 0
		for _, change := range hunk {
			added += len(change.lines)
			removed += change.remove
		}
		fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", start+1, stop-start, start+1+shift, stop-start-removed+added)
		writeHunk(&out, lines, endsWithNewline, start, stop, hunk)
		shift += added - removed
	}
	return out.String()
}

// writeHunk prints lines start to stop with the hunk's edits in place. The
// last line of a file with no final newline gains one when text follows it,
// so the diff replaces it.
func writeHunk(out *strings.Builder, lines []string, endsWithNewline bool, start, stop int, hunk []edit) {
	last := len(lines) - 1
	noNewline := func(index int) string {
		if index == last && !endsWithNewline {
			return "\n\\ No newline at end of file"
		}
		return ""
	}
	appended := !endsWithNewline && hunk[len(hunk)-1].at == len(lines)
	next := 0
	for index := start; index < stop || next < len(hunk); {
		if next < len(hunk) && hunk[next].at == index {
			change := hunk[next]
			next++
			for removed := index; removed < index+change.remove; removed++ {
				out.WriteString("-" + lines[removed] + noNewline(removed) + "\n")
			}
			for _, line := range change.lines {
				out.WriteString("+" + line + "\n")
			}
			index += change.remove
			continue
		}
		if index == last && appended {
			out.WriteString("-" + lines[index] + noNewline(index) + "\n+" + lines[index] + "\n")
		} else {
			out.WriteString(" " + lines[index] + noNewline(index) + "\n")
		}
		index++
	}
}
