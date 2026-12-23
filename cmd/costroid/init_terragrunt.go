package main

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
)

// The release of Terragrunt the workflow installs, and the SHA-256 its
// release states for the binary.
const (
	terragruntVersion = "1.2.4"
	terragruntSHA256  = "333353b0cf5de257062f8794028f6dafe3c321782776b3ae8462954afa740bf7"
)

// terragruntPlans is the directory the workflow keeps the plans in, one for
// each unit.
const terragruntPlans = "terragrunt-plans"

var (
	// terragruntState is where a configuration of Terragrunt keeps its state.
	terragruntState = regexp.MustCompile(`(?m)^\s*remote_state\s*\{[^{}]*?\bbackend\s*=\s*"([a-z0-9]+)"`)

	// The parts of the recipe that plans Terraform on GitHub which change for
	// Terragrunt.
	directorySentence = regexp.MustCompile(`TF_DIRECTORY to the directory of your configuration, and (?:# )?`)
	checkoutInput     = regexp.MustCompile(`(?m)^( +)persist-credentials: false$`)
	terraformStep     = regexp.MustCompile(`(?m)^()( +# The plan reads your state, .*\n(?: +#.*\n)*) +- name: Plan\n +working-directory: .*\n`)
	planRun           = regexp.MustCompile(`(?m)^( +)terraform init -input=false\n +terraform plan -input=false -lock=false -out=plan\.tfplan$`)
	planPath          = regexp.MustCompile(`(?m)^( +infrastructure-plan: ).*$`)
	terragruntSetUp   = `      # Installs Terragrunt from its release on GitHub. For another release, set
      # both to its own.
      - name: Install Terragrunt
        env:
          TERRAGRUNT_VERSION: "` + terragruntVersion + `"
          TERRAGRUNT_SHA256: ` + terragruntSHA256 + `
        run: |
          mkdir -p "$RUNNER_TEMP/bin"
          curl --fail --silent --show-error --location --output "$RUNNER_TEMP/bin/terragrunt" \
            "https://github.com/gruntwork-io/terragrunt/releases/download/v$TERRAGRUNT_VERSION/terragrunt_linux_amd64"
          echo "$TERRAGRUNT_SHA256  $RUNNER_TEMP/bin/terragrunt" | sha256sum --check --strict
          chmod +x "$RUNNER_TEMP/bin/terragrunt"
          echo "$RUNNER_TEMP/bin" >>"$GITHUB_PATH"
`
	terragruntRun = `# Plans the units the pull request changes and no other: HEAD^1 is the base
# branch. A unit it removes is planned as removed. No unit is applied.
terragrunt run --all --non-interactive \
  --filter '[HEAD^1...HEAD]' --filter-allow-destroy \
  --json-out-dir "$PWD/` + terragruntPlans + `" \
  --report-file "$PWD/` + terragruntPlans + `/units.json" --report-format json \
  -- plan -input=false -lock=false`
)

// terragruntLines are the lines of the recipe that change where Terragrunt
// runs the plans: one job plans every unit the pull request changes.
//
// The setup action's wrapper keeps all the tool prints as outputs of the step.
// Terragrunt reads the plan's JSON from there, so the wrapper is left out.
func terragruntLines(version string) []recipeLine {
	const inScript = "          "
	with := "\n        with:\n"
	if version != "" {
		with += inScript + "terraform_version: \"" + version + "\"\n"
	}
	return []recipeLine{
		{directorySentence, ""},
		{oneDirectory, ""},
		{checkoutInput, "persist-credentials: false\n          # The pull request's commit and the two it joins, to tell what changes.\n          fetch-depth: 2"},
		{terraformStep, strings.ReplaceAll(terragruntSetUp, "$", "$$") + "${2}      - name: Plan\n"},
		{planRun, strings.ReplaceAll(strings.ReplaceAll(terragruntRun, "$", "$$"), "\n", "\n"+inScript)},
		{planPath, terragruntPlans},
		{setupTerraform, with + inScript + "# Terragrunt reads what the tool itself prints.\n" + inScript + "terraform_wrapper: false"},
	}
}

// terragruntNeeds words the note on a recipe for Terragrunt, whose first two
// sentences are of the one directory the recipe plans.
func terragruntNeeds(shipped string) string {
	who, change, answer := "one job", "a pull request", "comment"
	switch {
	case strings.HasPrefix(shipped, "The job costroid:terraform "):
		who, change, answer = "the job costroid:terragrunt", "a merge request", "note"
	case strings.HasPrefix(shipped, "The pipeline "):
		who = "the pipeline"
	case strings.HasPrefix(shipped, "The file "):
		who = "the file"
	}
	rest := ownDirectoryNote.ReplaceAllString(shipped, "")
	if then, ok := strings.CutPrefix(rest, "Then "); ok {
		rest = strings.ToUpper(then[:1]) + then[1:]
	}
	if rest != "" {
		rest += " "
	}
	return "This repository runs Terraform through Terragrunt, so " + who + " plans every unit " + change + " changes, and one " + answer + " states them all. " + rest + cli.Documentation + "/infrastructure#terragrunt says more."
}

// ownDirectoryNote is what a note says of the directory the recipe plans.
var ownDirectoryNote = regexp.MustCompile(`^(?:The plan step|The job costroid:terraform|The pipeline|The file) runs terraform in infra/\. Set TF_DIRECTORY in (?:the workflow|the template|the file|it) to your own directory\. ?`)

// readTerragrunt reads the cloud and the backend from the files of
// Terragrunt, whose units often generate both.
func (s *terraformSettings) readTerragrunt(root string, files []string) (clouds []string) {
	var backends []string
	for _, file := range files {
		source := configurationOf(filepath.Join(root, filepath.FromSlash(file)))
		clouds = append(clouds, cloudsIn(source)...)
		if match := terragruntState.FindSubmatch(source); match != nil {
			backends = append(backends, string(match[1]))
		}
		s.registers = s.registers || ownRegistration.Match(source)
		for _, match := range readsVariable.FindAllSubmatch(source, -1) {
			if name := string(match[1]); variableOfRepository.MatchString(name) && !strings.HasPrefix(name, "GITHUB_") && !strings.HasPrefix(name, "CI") && !slices.Contains(ofTheMachine, name) && !slices.Contains(s.reads, name) {
				s.reads = append(s.reads, name)
			}
		}
	}
	slices.Sort(s.reads)
	if len(backends) > 0 {
		s.state = backends[0]
	}
	if len(clouds) == 0 {
		// Modules of another repository name their provider there. The state is
		// then the only word on the cloud.
		for _, backend := range backends {
			if cloud := map[string]string{"s3": "aws", "azurerm": "azurerm", "gcs": "google"}[backend]; cloud != "" {
				clouds = append(clouds, cloud)
			}
		}
	}
	return clouds
}

// readsVariable is a variable of the environment that a file of Terragrunt
// reads and gives no other value for, and ofTheMachine are the ones every
// runner has, or that the sign-in sets.
var (
	readsVariable = regexp.MustCompile(`\bget_env\(\s*"([^"]+)"\s*\)`)
	ofTheMachine  = []string{"HOME", "PATH", "PWD", "USER", "AWS_ACCESS_KEY_ID", "AWS_PROFILE", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN", "ARM_CLIENT_ID", "ARM_CLIENT_SECRET", "ARM_SUBSCRIPTION_ID", "ARM_TENANT_ID", "GOOGLE_CREDENTIALS"}
)

// isUnit says that a file makes its directory one Terragrunt runs.
func isUnit(name string) bool {
	return name == "terragrunt.hcl" || name == "terragrunt.stack.hcl"
}

// unitDirectories are the directories of the units among the files.
func unitDirectories(files []string) []string {
	var directories []string
	for _, file := range files {
		if isUnit(path.Base(file)) {
			directories = append(directories, path.Dir(file))
		}
	}
	return directories
}
