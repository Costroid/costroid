package main

import (
	"bytes"
	"cmp"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Costroid/costroid/internal/infra/tffiles"
)

// planSignIn is what the recipe that plans Terraform on GitHub holds for a
// cloud in place of AWS's, with which it ships, and what init says of it.
type planSignIn struct {
	// secrets are the credential the plan step reads.
	secrets []string
	// hosts are the cloud's own, and stateHost the one a state kept in its
	// storage needs too, where the first do not cover it.
	hosts               []string
	backend, stateHost  string
	priceKey, planNeeds string
	// gitlabNeeds is what init says of it where GitLab's template plans.
	gitlabNeeds string
}

var planSignIns = map[string]planSignIn{
	"azurerm": {
		secrets:     []string{"ARM_CLIENT_ID", "ARM_CLIENT_SECRET", "ARM_SUBSCRIPTION_ID", "ARM_TENANT_ID"},
		hosts:       []string{"login.microsoftonline.com:443", "management.azure.com:443", "prices.azure.com:443"},
		backend:     "azurerm",
		stateHost:   "*.blob.core.windows.net:443",
		planNeeds:   "The plan step runs terraform in infra/. Set TF_DIRECTORY in the workflow to your own directory. The Terraform is Azure's, so the four secrets below hold an Azure identity that can only read, and only the plan step gets them: Costroid's step does not. With --auth oidc, init writes a sign-in that stores no secret.",
		gitlabNeeds: "The job costroid:terraform runs terraform in infra/. Set TF_DIRECTORY in the template to your own directory. The Terraform is Azure's, so set ARM_CLIENT_ID, ARM_CLIENT_SECRET, ARM_TENANT_ID and ARM_SUBSCRIPTION_ID as CI/CD variables, to an identity that can only read. https://docs.costroid.com/gitlab-infrastructure#sign-in-to-your-cloud has a sign-in with no stored secret.",
	},
	"google": {
		secrets:     []string{"GOOGLE_CREDENTIALS"},
		hosts:       []string{"*.googleapis.com:443"},
		priceKey:    "COSTROID_GCP_API_KEY",
		planNeeds:   "The plan step runs terraform in infra/. Set TF_DIRECTORY in the workflow to your own directory. The Terraform is Google Cloud's, so GOOGLE_CREDENTIALS holds the key of a service account that can only read, and only the plan step gets it. COSTROID_GCP_API_KEY opens Google's public price list and nothing in your project, and only Costroid's step gets it: https://docs.costroid.com/infrastructure#make-a-google-api-key shows how to make one. With --auth oidc, init writes a sign-in that stores no key of your project.",
		gitlabNeeds: "The job costroid:terraform runs terraform in infra/. Set TF_DIRECTORY in the template to your own directory. The Terraform is Google Cloud's, so set GOOGLE_CREDENTIALS as a CI/CD variable, to the key of a service account that can only read. Set COSTROID_GCP_API_KEY too: it opens Google's public price list and nothing in your project. https://docs.costroid.com/gitlab-infrastructure#sign-in-to-your-cloud has a sign-in with no stored key.",
	},
}

var (
	// cloudBlock is a block that names a cloud by its provider: the provider's
	// own, or a resource or a data source of it.
	cloudBlock   = regexp.MustCompile(`(?m)^\s*(?:provider\s+"(aws|azurerm|azapi|google)(?:-beta)?"|(?:resource|data)\s+"(aws|azurerm|azapi|google)_)`)
	stateBackend = regexp.MustCompile(`(?m)^\s*backend\s+"([a-z]+)"`)
	askedRelease = regexp.MustCompile(`(?m)^\s*required_version\s*=\s*"\s*(=|~>)?\s*([0-9]+\.[0-9]+\.[0-9]+)\s*"`)
	// ownRegistration is the provider's setting for the services it registers in
	// the subscription, under the name of its version 4 or of the ones before.
	ownRegistration = regexp.MustCompile(`(?m)^\s*(?:resource_provider_registrations|skip_provider_registration)\s*=`)
	releaseAlone    = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	planHostsNote   = regexp.MustCompile(`(?m)^( +# Block mode: the job reaches only these hosts\. ).*(?:\n +#.*)*$`)
	planHosts       = regexp.MustCompile(`(?m)^( +)\*\.amazonaws\.com:443$`)
	planCredential  = regexp.MustCompile(`(?m)^( +)AWS_ACCESS_KEY_ID: .*\n +AWS_SECRET_ACCESS_KEY: .*$`)
	estimateInputs  = regexp.MustCompile(`(?m)^( +)with:\n +stage: estimate$`)
	awsSecrets      = regexp.MustCompile(`(?m)^() +AWS_ACCESS_KEY_ID: .*\n +AWS_SECRET_ACCESS_KEY: .*\n`)
	noCheckpoint    = regexp.MustCompile(`(?m)^( +)CHECKPOINT_DISABLE: "1"$`)
	setupTerraform  = regexp.MustCompile(`(?m)^(?: +#.*\n)*( +- uses: hashicorp/setup-terraform@.*)$`)
)

// terraformSettings is what init reads from the Terraform it found and writes
// into the recipe that plans it.
type terraformSettings struct {
	// beside says that the workflow reads the manifests of a cluster too.
	beside bool
	// directory is the one the workflow plans, where it plans one.
	directory string
	// cloud is the provider of the one cloud it names, or empty for several and
	// for none, and state the backend it keeps its state in.
	cloud, state string
	// version is the release of Terraform it asks for, where the newest may not
	// be one it takes.
	version string
	// clouds are all of them, in order.
	clouds []string
	// jobs are the plans the workflow makes side by side, where it makes several,
	// each with the release it asks for where those differ. alone is the
	// environment of the one plan it makes otherwise.
	jobs  []planJob
	alone planEnvironment
	// asks are the variables no file gives a value to, region says that AWS's
	// provider states none, and services is what else the plans reach.
	asks []tffiles.Variable
	// local are the files that give one of them on this machine and that Git
	// ignores.
	local []string
	// held is the sign-in to its cloud that a workflow of the repository plans
	// with.
	held heldIdentity
	// azure is what the block of Azure's provider states, in every directory
	// that has one: ${} where they differ.
	azure map[string]string
	// reads are the variables of the environment that files of Terragrunt read.
	reads []string
	// missing are the settings of the state that no file gives and that one
	// variable of the repository can hold for every plan.
	missing  []string
	region   bool
	services services
	// registers is true where the Terraform says itself which services Azure's
	// provider registers.
	registers bool
	// oidc signs the plan in with the job's ID token, in place of a stored key.
	oidc bool
	// opentofu plans with OpenTofu, and versionFile names the file that states
	// the release of the tool.
	opentofu    bool
	versionFile string
	// terragrunt says that Terragrunt runs it.
	terragrunt bool
	// modules are those it reads from other repositories.
	modules moduleAccess
	// hcp is what it reads from HCP Terraform.
	hcp hcpTerraform
}

// readPlan reads the settings from the Terraform in the directories found.
func readPlan(root string, found foundTerraform) terraformSettings {
	var settings terraformSettings
	var clouds []string
	var uses []hcpUse
	asked := map[string]string{}
	settings.opentofu, settings.versionFile = found.opentofu, terraformVersion
	if found.opentofu {
		settings.versionFile = openTofuVersion
	}
	for _, directory := range found.directories {
		files, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(directory)))
		if err != nil {
			continue
		}
		use := hcpUse{directory: directory}
		for _, file := range files {
			if name := file.Name(); !file.Type().IsRegular() || !strings.HasSuffix(name, ".tf") && !strings.HasSuffix(name, ".tofu") {
				continue
			}
			source := configurationOf(filepath.Join(root, filepath.FromSlash(directory), file.Name()))
			clouds = append(clouds, cloudsIn(source)...)
			use.read(source)
			settings.registers = settings.registers || ownRegistration.Match(source)
			if match := stateBackend.FindSubmatch(source); match != nil {
				settings.state = string(match[1])
			}
			if match := askedRelease.FindSubmatch(source); match != nil {
				asked[directory] = strings.TrimPrefix(strings.Replace(string(match[1]), "~>", "~", 1), "=") + string(match[2])
			}
		}
		uses = append(uses, use)
	}
	if settings.terragrunt = found.terragrunt; found.terragrunt {
		clouds = append(clouds, settings.readTerragrunt(root, found.units)...)
		for _, directory := range found.directories {
			settings.services.add(tffiles.ReadNeeds(root, filepath.Join(root, filepath.FromSlash(directory))))
		}
		settings.version = releaseAsked(root, ".", settings.versionFile, "")
	} else {
		settings.hcp = usesOf(uses)
	}
	planned, _ := found.jobs()
	for _, job := range planned {
		job.given = append(slices.Clone(job.given), found.given[job.directory]...)
		clouds = append(clouds, settings.ask(found.wants[job.directory], job)...)
		if wants := found.wants[job.directory]; wants != nil {
			settings.azure = statedByAll(settings.azure, wants.Azure)
		}
		for _, file := range found.local[job.directory] {
			if !settings.hcp.plans && !slices.Contains(settings.local, file) {
				settings.local = append(settings.local, file)
			}
		}
		if lacks := found.stateLacks(job); found.sharesState(lacks) {
			settings.missing = append(settings.missing, lacks...)
		}
	}
	slices.Sort(settings.missing)
	settings.missing = slices.Compact(settings.missing)
	slices.Sort(clouds)
	if settings.clouds = slices.Compact(clouds); len(settings.clouds) == 1 {
		settings.cloud = settings.clouds[0]
	}
	releaseOf := func(directory string) string {
		return releaseAsked(root, directory, settings.versionFile, cmp.Or(asked[directory], releaseRange(found.wants[directory])))
	}
	if len(planned) == 1 {
		settings.directory, settings.alone = planned[0].directory, planned[0].planEnvironment
		settings.version = releaseOf(settings.directory)
	}
	if len(planned) < 2 {
		return settings
	}
	settings.jobs = planned
	versions := make([]string, len(planned))
	for i, job := range planned {
		versions[i] = cmp.Or(releaseOf(job.directory), "latest")
	}
	if one := slices.Compact(slices.Clone(versions)); len(one) > 1 {
		for i := range planned {
			planned[i].version = versions[i]
		}
	} else if one[0] != "latest" {
		settings.version = one[0]
	}
	return settings
}

// ask adds what one plan asks for beside its files, and lists the clouds it
// names. A workspace of HCP Terraform that makes the plan holds all of it.
func (s *terraformSettings) ask(needs *tffiles.Needs, job planJob) []string {
	if needs == nil {
		return nil
	}
	clouds := pricedClouds(needs)
	if s.hcp.plans {
		return clouds
	}
	for _, variable := range needs.Variables {
		if at := slices.IndexFunc(s.asks, func(held tffiles.Variable) bool { return held.Name == variable.Name }); at >= 0 {
			s.asks[at].Secret = s.asks[at].Secret || variable.Secret
		} else if variable.Required && !slices.Contains(job.given, variable.Name) {
			s.asks = append(s.asks, variable)
		}
	}
	slices.SortFunc(s.asks, func(a, b tffiles.Variable) int { return strings.Compare(a.Name, b.Name) })
	s.region = s.region || needs.Regionless || slices.Contains(lacksOfBackend(needs, job.settings), "region")
	s.services.add(needs)
	return clouds
}

// constraint is one part of a required_version.
var constraint = regexp.MustCompile(`^(=|!=|>=|<=|>|<|~>)?\s*v?([0-9]+(?:\.[0-9]+){0,2})$`)

// releaseRange writes what a configuration and its modules ask of the release,
// as the setup actions read a range, or nothing where the newest will do.
func releaseRange(needs *tffiles.Needs) string {
	if needs == nil {
		return ""
	}
	var parts []string
	bounded := false
	for _, asked := range needs.Releases {
		for _, one := range strings.Split(asked, ",") {
			match := constraint.FindStringSubmatch(strings.TrimSpace(one))
			if match == nil {
				return ""
			}
			numbers := strings.Split(match[2], ".")
			var part []string
			switch match[1] {
			case "!=":
				return ""
			case ">=", ">":
				part = []string{match[1] + match[2]}
			case "~>":
				// ~> 1.9.2 stays below 1.10, and ~> 1.9 below 2.
				last := max(0, len(numbers)-2)
				number, _ := strconv.Atoi(numbers[last])
				part = []string{">=" + match[2], "<" + strings.Join(append(slices.Clone(numbers[:last]), strconv.Itoa(number+1)), ".")}
				bounded = bounded || len(numbers) == 3 || numbers[0] == "0"
			default:
				part = []string{match[1] + match[2]}
				bounded = true
			}
			for _, of := range part {
				if !slices.Contains(parts, of) {
					parts = append(parts, of)
				}
			}
		}
	}
	if !bounded {
		return ""
	}
	return strings.Join(parts, " ")
}

// cloudsIn lists the clouds a configuration names by their providers.
func cloudsIn(source []byte) []string {
	var clouds []string
	for _, match := range cloudBlock.FindAllSubmatch(source, -1) {
		clouds = append(clouds, strings.Replace(string(match[1])+string(match[2]), "azapi", "azurerm", 1))
	}
	return clouds
}

// releaseAsked is the release of the tool a directory's configuration asks for:
// the one versionFile names, there or at the root, or else what its
// required_version states.
func releaseAsked(root, directory, versionFile, required string) string {
	for _, at := range []string{directory, "."} {
		file := filepath.Join(root, filepath.FromSlash(at), versionFile)
		// A link or a pipe under that name is not opened.
		if held, err := os.Lstat(file); err != nil || !held.Mode().IsRegular() {
			continue
		}
		if version := string(bytes.TrimSpace(configurationOf(file))); releaseAlone.MatchString(version) {
			return version
		}
	}
	return required
}

// lines are the lines of the recipe the settings change.
func (s terraformSettings) lines() []recipeLine {
	alone := s.alone.variables()
	if len(s.missing) > 0 {
		// Terraform reads one variable, so it holds what the files give too.
		alone = slices.DeleteFunc(alone, func(line string) bool { return strings.HasPrefix(line, initArguments+": ") })
		alone = append(alone, initArguments+": "+strings.Join(append(slices.Clone(s.alone.init), initArgumentsOfRepo), " "))
	}
	if len(s.jobs) > 0 {
		alone = nil
	}
	lines := append(s.projectLines(), environmentLines(alone, "  ")...)
	if s.terragrunt {
		lines = terragruntLines(s.version)
	} else if slices.ContainsFunc(s.jobs, func(j planJob) bool { return j.version != "" }) {
		lines = append(lines, recipeLine{setupTerraform, "\n        with:\n          terraform_version: ${{ matrix.terraform }}"})
	} else if s.version != "" {
		lines = append(lines, recipeLine{setupTerraform, "\n        with:\n          terraform_version: \"" + s.version + "\""})
	}
	workspace := "${{ matrix.workspace }}"
	if len(s.jobs) == 0 {
		workspace = s.hcp.workspaceOf(s.directory)
	}
	if env := slices.Concat(s.askedLines(), s.services.env, s.modules.env(), s.hcp.env(workspace)); len(env) > 0 {
		lines = append(lines, recipeLine{noCheckpoint, strings.ReplaceAll(strings.Join(append(env, `CHECKPOINT_DISABLE: "1"`), "\n          "), "$", "$$")})
	}
	var first string
	if slices.ContainsFunc(s.asks, giveable) {
		first += emptyVariables
	}
	if s.modules.owner != "" {
		first += withoutToken
	}
	if first != "" && !s.hcp.plans {
		lines = append(lines, recipeLine{planScript, strings.NewReplacer("$", "$$", "\n", "\n          ").Replace(first) + "${2}"})
	}
	lines = append(lines, s.hcp.lines()...)
	if s.hcp.plans {
		// The workspace holds the cloud's credential.
		lines = append(lines, recipeLine{awsSecrets, ""})
	}
	clouds := s.clouds
	if len(clouds) == 0 {
		// The recipe ships with AWS's sign-in.
		clouds = []string{"aws"}
	}
	var hosts, credential []string
	for _, cloud := range clouds {
		if cloud == "aws" {
			hosts = append(hosts, "*.amazonaws.com:443")
			credential = append(credential, awsCredential(s.oidc)...)
			continue
		}
		signIn := planSignIns[cloud]
		hosts = append(hosts, signIn.hosts...)
		if signIn.stateHost != "" && s.state == signIn.backend && !slices.Contains(s.services.hosts, "*.core.windows.net:443") {
			hosts = append(hosts, signIn.stateHost)
		}
		if s.oidc {
			credential = append(credential, tokenSignIns[cloud].envLines()...)
		} else {
			for _, name := range signIn.secrets {
				credential = append(credential, fromSecret(name))
			}
		}
		if cloud == "azurerm" && !s.registers {
			// Version 4 of the provider registers services before each plan, which an
			// identity that can only read may not. Version 5 does not, and version 3
			// does not read the variable.
			credential = append(credential, "ARM_RESOURCE_PROVIDER_REGISTRATIONS: none")
		}
		if signIn.priceKey != "" {
			lines = append(lines, recipeLine{estimateInputs, "env:\n          " + fromSecret(signIn.priceKey) + "\n        with:\n          stage: estimate"})
		}
	}
	if hosts = append(hosts, s.services.hosts...); !slices.Equal(hosts, []string{"*.amazonaws.com:443"}) {
		lines = append(lines,
			recipeLine{planHostsNote, "The last ones are\n      # Terraform's and the cloud's own."},
			recipeLine{planHosts, strings.Join(hosts, "\n            ")},
		)
	}
	if !s.hcp.plans && (s.oidc || !slices.Equal(clouds, []string{"aws"})) {
		lines = append(lines, recipeLine{planCredential, strings.ReplaceAll(strings.Join(credential, "\n          "), "$", "$$")})
	}
	return lines
}

// emptyVariables is the line of the plan step's script for a value that the
// repository does not hold.
const emptyVariables = `# One that is not set yet is empty here, which Terraform would take for a value.
for name in ${!TF_VAR_@}; do [[ -n ${!name} ]] || unset "$name"; done
`

// awsCredential is what the plan step's env holds for AWS.
func awsCredential(oidc bool) []string {
	if oidc {
		return awsRole.envLines()
	}
	return []string{fromSecret("AWS_ACCESS_KEY_ID"), fromSecret("AWS_SECRET_ACCESS_KEY")}
}

// variableOfRepository is the name GitHub takes for a variable or a secret.
var variableOfRepository = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// giveable says whether a variable of the repository can hold the value.
func giveable(v tffiles.Variable) bool { return variableOfRepository.MatchString(v.Name) }

// secretWords are what the name of a variable that holds a secret says.
var secretWords = regexp.MustCompile(`(?i)(?:passw|passphrase|secret|token|credential|private|webhook|connection_string|key$|(?:^|_)(?:pass|pwd|auth|pat)(?:_|$))`)

// heldValue is a line of an env block that reads a value from the repository: a
// secret where it is one, or where its name says so, and a variable otherwise.
func heldValue(name string, secret bool) string {
	from := "vars"
	if secret || secretWords.MatchString(name) {
		from = "secrets"
	}
	return name + ": ${{ " + from + "." + strings.ToUpper(name) + " }}"
}

// askedLines give the plan step the values that no file gives, from the
// variables and the secrets of the repository.
func (s terraformSettings) askedLines() []string {
	var lines []string
	for _, v := range s.asks {
		if !giveable(v) {
			continue
		}
		lines = append(lines, heldValue("TF_VAR_"+v.Name, v.Secret))
	}
	for _, name := range s.reads {
		lines = append(lines, heldValue(name, false))
	}
	if s.region {
		lines = append(lines, fromVariable("AWS_REGION"))
	}
	return lines
}

// fromSecret is a line of an env block that reads the secret of its own name.
func fromSecret(name string) string {
	return name + ": ${{ secrets." + name + " }}"
}
