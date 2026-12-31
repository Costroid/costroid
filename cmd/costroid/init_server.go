package main

import (
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
)

// serverRecipe is the workflow for a GitHub Enterprise Server. No other recipe
// for GitHub runs there: each calls an action or a workflow of Costroid's on
// github.com, and moves its files with an artifact action a server refuses.
const serverRecipe = "github-enterprise-server.yml"

const serverInitCommand = "costroid init " + githubHost + " --agent " + noAgent

// serverDirectory is the setting of the recipe that says where Terraform runs,
// serverPlans the list that stands in its place, and serverPriceEnv the first variable of the step that prices the plan.
var (
	serverDirectory = regexp.MustCompile(`(?m)^( +TF_DIRECTORY: ).*$`)
	serverPlans     = regexp.MustCompile(`(?m)^(  PLANS: )""$`)
	serverPriceEnv  = regexp.MustCompile(`(?m)^( +)COSTROID_BILLING_ACCOUNT: .*$`)
)

const (
	serverNeeds = "The workflow runs terraform in infra/. Set TF_DIRECTORY in it to your own directory. The secrets below hold a credential of your cloud that can only read, and only the plan step gets them."
	// serverClouds is said where the Terraform names several clouds or none.
	serverClouds    = " For Azure or Google Cloud, " + cli.Documentation + "/infrastructure#sign-in-another-way shows the change."
	serverGoogleKey = " COSTROID_GCP_API_KEY opens Google's public price list and nothing in your project, and only the step that prices gets it: " + cli.Documentation + "/infrastructure#make-a-google-api-key shows how to make one."
	// serverOther is said of a repository that deploys with something other than
	// Terraform, whose plan the file does not make.
	serverOther      = "This repository holds no Terraform, and the workflow runs terraform. " + serverPage + "#another-kind-of-plan says what to run in its place."
	serverTerragrunt = "This repository runs Terragrunt, which no workflow for a server does yet. Set TF_DIRECTORY to the directories that terraform plans alone, or leave the file out."
	serverSteps      = "The jobs run on a runner of your own with the labels self-hosted, linux and x64. Where it cannot reach github.com, name a mirror in COSTROID_MIRROR. " + serverPage + " shows both, and what a job in a container needs to trust the certificate of %s."
)

// onServer is the GitHub Enterprise Server a repository's remote names, where
// the host is GitHub or none is named, or empty.
func onServer(repo repository, flags initFlags) string {
	if flags.host != "" && flags.host != githubHost {
		return ""
	}
	_, address, err := remoteAddress(repo.root)
	if err != nil {
		return ""
	}
	server := gitHubServer(address)
	if flags.host == "" && !strings.Contains(server, githubHost) {
		return ""
	}
	return server
}

// checkServer refuses what a workflow on a server cannot do.
func (f initFlags) checkServer(server string) error {
	if f.agent != "" && f.agent != noAgent {
		return fmt.Errorf("%s is a GitHub Enterprise Server, where init writes a workflow that runs no agent: run %s", server, serverInitCommand)
	}
	if other := f.ofOtherWorkflows(); other != "" {
		return fmt.Errorf("%s is a GitHub Enterprise Server, where init takes --out and --force, and %s does not apply", server, other)
	}
	return nil
}

// initServer writes the workflow for a GitHub Enterprise Server, pinned to the
// release, and costroid.yml where the repository has none, and names what is
// left. It runs nothing.
func initServer(repo repository, flags initFlags, build buildInfo, recipes fs.FS, server string, stderr io.Writer) int {
	if err := flags.checkServer(server); err != nil {
		return cli.Fail(stderr, cli.Mistaken("init", err))
	}
	release, err := resolvePin(build, "", "")
	if err != nil {
		return cli.Fail(stderr, err)
	}
	source, err := fs.ReadFile(recipes, path.Join("recipes", serverRecipe))
	if err != nil {
		return cli.Fail(stderr, fmt.Errorf("read the shipped recipe: %w", err))
	}
	found := findTerraform(repo.root)
	signIn := planSignIns[readPlan(repo.root, found).cloud]
	jobs, others := found.onServer()
	settings, planned, left := found.inOnePlace(serverDirectory, func(value string) string { return value })
	listed := len(jobs) > maxPlanJobs || slices.ContainsFunc(jobs, func(j planJob) bool { return j.name != "" })
	if listed {
		planned, left = jobs, others
		list := listLines(entriesOf(jobs, statedEntries(jobs, ofEnvironment)), 4)
		settings = append(settings, recipeLine{serverDirectory, `""`}, recipeLine{serverPlans, "|\n" + strings.TrimSuffix(strings.ReplaceAll(list, "$", "$$"), "\n")})
	}
	settings = append(settings, recipeLine{gitlabVersion, release.version}, recipeLine{gitlabCommit, release.commit})
	if len(signIn.secrets) > 0 {
		settings = append(settings, recipeLine{planCredential, readSecrets(signIn.secrets...)})
	}
	if signIn.priceKey != "" {
		settings = append(settings, recipeLine{serverPriceEnv, "COSTROID_BILLING_ACCOUNT: $${{ github.repository_owner }}\n${1}" + readSecrets(signIn.priceKey)})
	}
	if source, err = setLines(serverRecipe, source, settings); err != nil {
		return cli.Fail(stderr, err)
	}
	said := cli.NotesFor(stderr)
	changed, wrote, err := writePipeline(repo, flags, serverRecipe, initOut[githubHost], source, release, said)
	if err != nil {
		return cli.Fail(stderr, err)
	}
	shipped := serverNeeds + serverClouds
	if signIn.priceKey != "" {
		shipped = serverNeeds + serverGoogleKey
	} else if len(signIn.secrets) > 0 {
		shipped = serverNeeds
	}
	needs := found.needsOf(shipped)
	switch {
	case deployedWith(repo.root) != "":
		needs = serverOther
	case found.terragrunt:
		needs = serverTerragrunt
	case listed:
		needs = found.named(serverListNeeds(shipped, planned, left))
	case len(planned) > 1:
		needs = found.named(inOnePlaceNeeds(shipped, planned, left))
	}
	fmt.Fprint(said, "\n"+wrap(needs, usageWidth))
	for _, note := range found.notes() {
		fmt.Fprint(said, "\n"+wrap(note, usageWidth))
	}
	commands := repo.climb()
	for _, name := range secretNames(source) {
		commands = append(commands, "gh secret set "+name)
	}
	printCommands(said, repo, server, append(commands, addingCommands(changed, initFlags{})...))
	fmt.Fprint(said, "\n"+wrap(fmt.Sprintf(serverSteps, server), usageWidth))
	if wrote {
		fmt.Fprint(said, "\n"+wrap(firstPlanComment, usageWidth))
	}
	fmt.Fprintf(said, "\n%s\n", nextAfterInit)
	return 0
}

// onServer are the plans of a list, which holds every one that init can write,
// each with its environment, and the ones it cannot.
func (f foundTerraform) onServer() (planned, left []planJob) {
	f.host = githubHost
	return f.jobs()
}

// serverListNeeds writes the note of the shipped directory for a file that
// holds a list of plans.
func serverListNeeds(shipped string, planned, left []planJob) string {
	where := "in " + listedJobs(planned) + ". A pull request plans the ones of the list that it changes, production first and one after another: fifty at most, and as many as start in 20 minutes. One comment states them all. To leave one out, take it out of PLANS in the workflow."
	return ownDirectory.ReplaceAllLiteralString(shipped, where+othersFound(planned, left))
}

// readSecrets reads each secret into a variable of its own name, one to a line,
// as the replacement of lines whose indentation is ${1}. The first line has it
// from setLines.
func readSecrets(names ...string) string {
	lines := make([]string, len(names))
	for i, name := range names {
		lines[i] = name + ": $${{ secrets." + name + " }}"
	}
	return strings.Join(lines, "\n${1}")
}
