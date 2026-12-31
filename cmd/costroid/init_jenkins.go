package main

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
)

const (
	// jenkinsCI is the --ci of a repository that Jenkins builds, whichever host
	// the repository is on. The pull request's address names the host.
	jenkinsCI     = "jenkins"
	jenkinsRecipe = "Jenkinsfile"
	// jenkinsOut is not Jenkinsfile, so a repository that has one keeps it: a
	// job of its own can take this file by its path.
	jenkinsOut         = "costroid.jenkinsfile"
	jenkinsPage        = cli.Documentation + "/other-build-systems#jenkins"
	jenkinsInitCommand = "costroid init --ci " + jenkinsCI
)

var (
	jenkinsVersion = regexp.MustCompile(`(?m)^( +COSTROID_VERSION = ).*$`)
	jenkinsPlan    = regexp.MustCompile(`(?m)^( +COSTROID_PLAN = ).*$`)
	jenkinsCommit  = regexp.MustCompile(`(?m)^( +COSTROID_COMMIT = ).*$`)
)

const (
	jenkinsNeeds = "The file runs terraform in infra/. Set TF_DIRECTORY in it to your own directory. Then name your cloud's credential in its withCredentials, by the IDs Jenkins knows it by. That credential needs to read, and nothing more."
	// jenkinsOther is said of a repository that deploys with something other
	// than Terraform, whose plan the file does not make.
	jenkinsOther = "This repository holds no Terraform, and the file runs terraform. " + cli.Documentation + "/other-build-systems#price-another-kind-of-plan says what to run in its place."
	// jenkinsOnAzure is said of a repository in Azure Repos, whose pull requests
	// no plugin Costroid knows of finds.
	jenkinsOnAzure = "Costroid knows of no Jenkins plugin that finds the pull requests of Azure Repos, so this file may never run there. " + azureInitCommand + " writes a pipeline for Azure Pipelines."
	jenkinsSteps   = "Two steps are then left in Jenkins. Add a token that can comment on pull requests as a Secret text with the ID costroid-token. Create a Multibranch Pipeline for the repository, with %s as its script path. " + jenkinsPage + " shows each."
)

// checkCI refuses a build system init writes nothing for, and beside one that
// it does, the flags of the workflows it writes for a host.
func (f initFlags) checkCI() error {
	switch {
	case f.host == jenkinsCI:
		return fmt.Errorf("jenkins is a build system and no host: run %s", jenkinsInitCommand)
	case f.ci == "":
		return nil
	case f.ci != jenkinsCI:
		return fmt.Errorf("--ci is %s, not %q: %s/other-build-systems says what any other build system runs", jenkinsCI, f.ci, cli.Documentation)
	case f.agent != "" && f.agent != noAgent:
		return errors.New("--ci jenkins writes a pipeline that runs no agent, so --agent does not apply")
	}
	if other := f.ofOtherWorkflows(); other != "" {
		return fmt.Errorf("--ci jenkins takes --out and --force, and %s does not apply", other)
	}
	return nil
}

// ofOtherWorkflows names a flag given that a file which runs no agent and none
// of Costroid's actions has no use for, or nothing.
func (f initFlags) ofOtherWorkflows() string {
	for _, other := range []struct {
		name  string
		given bool
	}{
		{"--existing", f.existing != ""},
		{"--auth", f.auth != ""},
		{"--action-ref", f.actionRef != ""},
		{"--post-review", f.postReview},
		{"--receipts", f.receipts},
		{"--platform-url", f.platformURL != ""},
		{"--skills", f.skills},
		{"--pr", f.pr},
		{"--key-env", f.keyEnv != ""},
		{"--keep-org-secret", f.keepOrg},
		{"--budget-usd", f.budgetUSD != ""},
		{"--report-workflow", f.reportWorkflow},
	} {
		if other.given {
			return other.name
		}
	}
	return ""
}

// initJenkins writes the pipeline for Jenkins, pinned to the release, and
// costroid.yml where the repository has none, and names what is left. It runs
// nothing.
func initJenkins(repo repository, flags initFlags, build buildInfo, recipes fs.FS, stderr io.Writer) int {
	release, err := resolvePin(build, "", jenkinsCI)
	if err != nil {
		return cli.Fail(stderr, err)
	}
	source, err := fs.ReadFile(recipes, path.Join("recipes", jenkinsRecipe))
	if err != nil {
		return cli.Fail(stderr, fmt.Errorf("read the shipped recipe: %w", err))
	}
	found := findTerraform(repo.root)
	settings, planned, left := found.inOnePlace(jenkinsPlanDirectory, func(value string) string { return "'" + value + "'" })
	settings = append(settings, recipeLine{jenkinsVersion, "'" + release.version + "'"}, recipeLine{jenkinsCommit, "'" + release.commit + "'"})
	if found.terragrunt {
		settings = append(settings, recipeLine{jenkinsPlan, "'" + terragruntPlan + "'"})
	}
	if source, err = setLines(jenkinsRecipe, source, settings); err != nil {
		return cli.Fail(stderr, err)
	}
	said := cli.NotesFor(stderr)
	changed, wrote, err := writePipeline(repo, flags, jenkinsRecipe, jenkinsOut, source, release, said)
	if err != nil {
		return cli.Fail(stderr, err)
	}
	shown := changed[0]
	needs := found.needsOf(jenkinsNeeds)
	if len(planned) > 1 {
		needs = found.named(inOnePlaceNeeds(jenkinsNeeds, planned, left))
	}
	if deployedWith(repo.root) != "" {
		needs = jenkinsOther
	}
	fmt.Fprint(said, "\n"+wrap(needs, usageWidth))
	for _, note := range found.notes() {
		fmt.Fprint(said, "\n"+wrap(note, usageWidth))
	}
	if host, err := remoteHost(repo.root); err == nil && host == azureHost {
		fmt.Fprint(said, "\n"+wrap(jenkinsOnAzure, usageWidth))
	}
	printCommands(said, repo, "the host your team uses", append(repo.climb(), addingCommands(changed, initFlags{})...))
	fmt.Fprint(said, "\n"+wrap(fmt.Sprintf(jenkinsSteps, shown), usageWidth))
	if wrote {
		fmt.Fprint(said, "\n"+wrap(firstPlanComment, usageWidth))
	}
	fmt.Fprintf(said, "\n%s\n", nextAfterInit)
	return 0
}

// headerMark opens each comment line of a recipe's header: a pipeline of
// Jenkins is Groovy, and every other recipe YAML.
func headerMark(recipe []byte) string {
	if bytes.HasPrefix(recipe, []byte("//")) {
		return "//"
	}
	return "#"
}

// inOnePlace is where a file that makes every plan in one job runs Terraform or
// OpenTofu: one directory, or several with commas between them. planned are the
// plans it makes, and left the ones it does not.
func (f *foundTerraform) inOnePlace(line *regexp.Regexp, quoted func(string) string) (settings []recipeLine, planned, left []planJob) {
	// Such a file gives a plan no environment of these yet.
	f.environments = nil
	planned, left = f.jobs()
	directories := make([]string, len(planned))
	for i, job := range planned {
		directories[i] = job.directory
	}
	if len(planned) > 0 {
		settings = append(settings, recipeLine{line, quoted(strings.Join(directories, ", "))})
	}
	if f.opentofu {
		settings = append(settings, recipeLine{planDistribution, "opentofu"})
	}
	return settings, planned, left
}

// writePipeline writes such a file, pinned to the release, and costroid.yml
// where the repository has none. changed are the files it wrote, the pipeline
// first, and settings says that costroid.yml is one of them.
func writePipeline(repo repository, flags initFlags, name, at string, source []byte, release pin, said io.Writer) (changed []string, settings bool, err error) {
	out, err := repo.place(cmp.Or(flags.out, filepath.Join(repo.root, at)))
	if err != nil {
		return nil, false, fmt.Errorf("--out %w", err)
	}
	shown := filepath.ToSlash(out)
	switch err := createFile(repo.file(out), dropCopyInstruction(source), flags.force); {
	case errors.Is(err, fs.ErrExist):
		return nil, false, fmt.Errorf("%s exists: pass --force to replace it", shown)
	case err != nil:
		return nil, false, err
	}
	fmt.Fprintf(said, "costroid: wrote %s from recipes/%s, %s\n", shown, name, release)
	changed = []string{shown}
	if settings, err = writeSettings(repo, release, nil, false, said); settings {
		changed = append(changed, configFile)
	}
	return changed, settings, err
}

// inOnePlaceNeeds writes the note of the shipped directory for a file that
// plans several, one after another in one job.
func inOnePlaceNeeds(shipped string, planned, left []planJob) string {
	where := "in " + listedJobs(planned) + ", one after another, and one comment states them all. To leave one out, take it out of TF_DIRECTORY."
	where += othersFound(planned, left)
	return ownDirectory.ReplaceAllLiteralString(shipped, where)
}
