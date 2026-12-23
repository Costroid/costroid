package main

import (
	"bytes"
	"cmp"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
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
	// directory is the one the workflow plans, where it plans one.
	directory string
	// cloud is the provider of the one cloud it names, or empty for several and
	// for none, and state the backend it keeps its state in.
	cloud, state string
	// version is the release of Terraform it asks for, where the newest may not
	// be one it takes.
	version string
	// projects are the directories the workflow plans side by side, where it
	// plans several. versions are the releases they ask for, in the same order,
	// where those differ.
	projects, versions []string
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
		settings.version = releaseAsked(root, ".", settings.versionFile, "")
	} else {
		settings.hcp = usesOf(uses)
	}
	slices.Sort(clouds)
	if clouds = slices.Compact(clouds); len(clouds) == 1 {
		settings.cloud = clouds[0]
	}
	if settings.projects, _ = found.projects(); len(settings.projects) == 0 {
		if directory := found.directory(); directory != "" {
			settings.directory = directory
			settings.version = releaseAsked(root, directory, settings.versionFile, asked[directory])
		}
		return settings
	}
	for _, directory := range settings.projects {
		settings.versions = append(settings.versions, cmp.Or(releaseAsked(root, directory, settings.versionFile, asked[directory]), "latest"))
	}
	if one := slices.Compact(slices.Clone(settings.versions)); len(one) == 1 {
		settings.versions = nil
		if one[0] != "latest" {
			settings.version = one[0]
		}
	}
	return settings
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
	lines := s.projectLines()
	if s.terragrunt {
		lines = terragruntLines(s.version)
	} else if s.versions != nil {
		lines = append(lines, recipeLine{setupTerraform, "\n        with:\n          terraform_version: ${{ matrix.terraform }}"})
	} else if s.version != "" {
		lines = append(lines, recipeLine{setupTerraform, "\n        with:\n          terraform_version: \"" + s.version + "\""})
	}
	workspace := "${{ matrix.workspace }}"
	if len(s.projects) == 0 {
		workspace = s.hcp.workspaceOf(s.directory)
	}
	if env := append(s.modules.env(), s.hcp.env(workspace)...); len(env) > 0 {
		lines = append(lines, recipeLine{noCheckpoint, strings.ReplaceAll(strings.Join(append(env, `CHECKPOINT_DISABLE: "1"`), "\n          "), "$", "$$")})
	}
	lines = append(lines, s.hcp.lines()...)
	if s.hcp.plans {
		// The workspace holds the cloud's credential.
		lines = append(lines, recipeLine{awsSecrets, ""})
	}
	signIn, ok := planSignIns[s.cloud]
	if !ok {
		return lines
	}
	hosts := signIn.hosts
	if signIn.stateHost != "" && s.state == signIn.backend {
		hosts = append(slices.Clone(hosts), signIn.stateHost)
	}
	var credential []string
	for _, name := range signIn.secrets {
		credential = append(credential, fromSecret(name))
	}
	if s.oidc {
		credential = tokenSignIns[s.cloud].envLines()
	}
	if s.cloud == "azurerm" && !s.registers {
		// Version 4 of the provider registers services before each plan, which an
		// identity that can only read may not. Version 5 does not, and version 3
		// does not read the variable.
		credential = append(credential, "ARM_RESOURCE_PROVIDER_REGISTRATIONS: none")
	}
	lines = append(lines,
		recipeLine{planHostsNote, "The last ones are\n      # Terraform's and the cloud's own."},
		recipeLine{planHosts, strings.Join(hosts, "\n            ")},
	)
	if !s.hcp.plans {
		lines = append(lines, recipeLine{planCredential, strings.Join(credential, "\n          ")})
	}
	if signIn.priceKey != "" {
		lines = append(lines, recipeLine{estimateInputs, "env:\n          " + fromSecret(signIn.priceKey) + "\n        with:\n          stage: estimate"})
	}
	return lines
}

// fromSecret is a line of an env block that reads the secret of its own name.
func fromSecret(name string) string {
	return name + ": ${{ secrets." + name + " }}"
}
