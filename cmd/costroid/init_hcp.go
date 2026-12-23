package main

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
)

const (
	// hcpHost is HCP Terraform's own host. A configuration that names another
	// reads from a Terraform Enterprise there.
	hcpHost = "app.terraform.io"
	// hcpFiles serves the plans, the logs and the modules hcpHost holds.
	hcpFiles = "archivist.terraform.io"
	// hcpToken is the secret, under the name HashiCorp's own guides give it.
	hcpToken = "TF_API_TOKEN"
)

var (
	// workspaceBlock is the block that keeps a configuration's state in a
	// workspace of HCP Terraform, with what it holds.
	workspaceBlock = regexp.MustCompile(`(?m)^\s*(?:cloud|backend\s+"remote")\s*\{((?:[^{}]|\{[^{}]*\})*)\}`)
	// ofWorkspace is what such a block states, where it states anything.
	ofWorkspace   = regexp.MustCompile(`\b(?:organization|workspaces|hostname)\b`)
	workspaceHost = regexp.MustCompile(`(?m)^\s*hostname\s*=\s*"([^"]*)"`)
	plainHost     = regexp.MustCompile(`^[a-z0-9-]+(?:\.[a-z0-9-]+)+$`)
	// workspaceOwner and workspaceName are the two names of a workspace, where
	// the block states them.
	workspaceOwner = regexp.MustCompile(`(?m)^\s*organization\s*=\s*"([A-Za-z0-9_-]+)"`)
	workspaceName  = regexp.MustCompile(`\bworkspaces\s*\{[^{}]*\bname\s*=\s*"([A-Za-z0-9_-]+)"`)
	// hcpModule is a module of a private registry at hcpHost.
	hcpModule = regexp.MustCompile(`(?m)^\s*source\s*=\s*"` + regexp.QuoteMeta(hcpHost) + `/`)

	// The lines of the recipe that plans Terraform on GitHub which change where
	// a workspace of HCP Terraform makes the plan.
	heldByJob     = regexp.MustCompile(`(?m)^( +# sources the branch names, and the job holds )your cloud's credential\.$`)
	releaseHost   = regexp.MustCompile(`(?m)^( +)release-assets\.githubusercontent\.com:443$`)
	savedPlanFile = regexp.MustCompile(`(?m)^( +infrastructure-plan: .*/plan\.)tfplan$`)
)

// hcpTerraform is what a repository's Terraform reads from HCP Terraform or a
// Terraform Enterprise. Its host is empty where that is nothing, and where the
// directories name two of them.
type hcpTerraform struct {
	host string
	// plans says that every directory keeps its state in a workspace there. A
	// workspace makes the plan itself, unless it is set to leave that to the
	// machine that runs Terraform.
	plans bool
	// workspaces are the ones the directories name, each as organization/name.
	// One is empty where the configuration does not say.
	workspaces map[string]string
}

// hcpUse is what a directory reads from there: the host of its state, the
// workspace that keeps it, and whether it calls a module of the registry.
type hcpUse struct {
	directory, state, workspace string
	modules                     bool
}

// read adds what one file of the directory says.
func (u *hcpUse) read(source []byte) {
	u.modules = u.modules || hcpModule.Match(source)
	for _, block := range workspaceBlock.FindAllSubmatch(source, -1) {
		if held := block[1]; len(strings.TrimSpace(string(held))) > 0 && !ofWorkspace.Match(held) {
			continue
		} else if host := workspaceHost.FindSubmatch(held); host != nil {
			u.state = string(host[1])
		} else {
			u.state = hcpHost
		}
		if owner, name := workspaceOwner.FindSubmatch(block[1]), workspaceName.FindSubmatch(block[1]); owner != nil && name != nil {
			u.workspace = string(owner[1]) + "/" + string(name[1])
		}
	}
}

// usesOf joins what the directories read. They need one token, so two hosts
// leave the workflow as it is.
func usesOf(uses []hcpUse) hcpTerraform {
	var hosts []string
	workspaces := map[string]string{}
	plans := len(uses) > 0
	for _, use := range uses {
		if use.state != "" {
			hosts = append(hosts, use.state)
		}
		if use.modules {
			hosts = append(hosts, hcpHost)
		}
		plans = plans && use.state != ""
		workspaces[use.directory] = use.workspace
	}
	slices.Sort(hosts)
	if hosts = slices.Compact(hosts); len(hosts) != 1 || !plainHost.MatchString(hosts[0]) {
		return hcpTerraform{}
	}
	return hcpTerraform{host: hosts[0], plans: plans, workspaces: workspaces}
}

// tokenName is the variable Terraform reads the host's token from.
func (h hcpTerraform) tokenName() string {
	return "TF_TOKEN_" + strings.NewReplacer(".", "_", "-", "__").Replace(h.host)
}

// name is what a person calls it.
func (h hcpTerraform) name() string {
	if h.host == hcpHost {
		return "HCP Terraform"
	}
	return "Terraform Enterprise"
}

// workspaceToSet stands in the workflow where the configuration does not name
// its workspace.
const workspaceToSet = "organization/workspace"

// workspaceOf is the one of a directory, as the workflow names it.
func (h hcpTerraform) workspaceOf(directory string) string {
	return cmp.Or(h.workspaces[directory], workspaceToSet)
}

// env are the lines of the plan step's env block for it. workspace is the one
// to name there.
func (h hcpTerraform) env(workspace string) []string {
	if h.host == "" {
		return nil
	}
	env := []string{h.tokenName() + ": ${{ secrets." + hcpToken + " }}"}
	if h.plans {
		env = append(env, "HCP_WORKSPACE: "+workspace, "HEAD: ${{ github.event.pull_request.head.sha }}")
	}
	return env
}

// planned is the script of the plan step. HOST is the host, TOKEN the variable
// of its token and NAME what a person calls it.
const planned = `# The workspace makes the plan, with its own variables and its own sign-in
# to your cloud, and nothing here can apply it.
set -o pipefail
ask() {
  curl --fail --silent --show-error --location --retry 5 --header "Authorization: Bearer $TOKEN" "https://HOST/api/v2/$1"
}
workspace=$(ask "organizations/${HCP_WORKSPACE%/*}/workspaces/${HCP_WORKSPACE#*/}")
if [[ $(jq '.data.attributes["vcs-repo"]' <<<"$workspace") != null ]]; then
  # It is connected to the repository, so it plans the pull request itself.
  runs="workspaces/$(jq -r .data.id <<<"$workspace")/runs?filter%5Boperation%5D=plan_only&search%5Bcommit%5D=$HEAD"
  for _ in {1..20}; do
    run=$(ask "$runs" | jq -r '.data[0].id // empty')
    [[ -z $run ]] || break
    sleep 15
  done
  [[ -n $run ]] || { echo "::error::NAME has started no plan of this commit after 5 minutes: GUIDE says why"; exit 1; }
  terraform get
else
  terraform init -input=false
  terraform plan -input=false -lock=false -no-color | tee plan.log
  run=$(grep --max-count=1 --only-matching '/runs/run-[A-Za-z0-9]*' plan.log) || { echo "::error::The log names no run of NAME: GUIDE says why"; exit 1; }
fi
plan=$(ask "runs/${run##*/}" | jq -r .data.relationships.plan.data.id)
while true; do
  status=$(ask "plans/$plan" | jq -r .data.attributes.status)
  case $status in
    finished) break ;;
    errored | canceled | unreachable) echo "::error::NAME made no plan: ${run##*/} is $status"; exit 1 ;;
  esac
  sleep 10
done
# This form of the plan leaves out the values that are marked sensitive.
ask "plans/$plan/json-output-redacted" | jq 'del(.provider_schemas)' >plan.json`

// lines are the lines of the recipe that change for it, beside the step's
// variables.
func (h hcpTerraform) lines() []recipeLine {
	if h.host == "" {
		return nil
	}
	hosts := "release-assets.githubusercontent.com:443\n            " + h.host + ":443"
	if h.host == hcpHost {
		hosts += "\n            " + hcpFiles + ":443"
	}
	lines := []recipeLine{{releaseHost, hosts}}
	if !h.plans {
		return lines
	}
	script := strings.NewReplacer("HOST", h.host, "TOKEN", h.tokenName(), "NAME", h.name(), "GUIDE", cli.Documentation+"/infrastructure#plans-in-hcp-terraform", "\n", "\n          ", "$", "$$").Replace(planned)
	return append(lines,
		recipeLine{heldByJob, "a token of " + h.name() + "."},
		recipeLine{checkoutInput, "# " + h.name() + " plans the branch as it is, not its merge.\n          ref: $${{ github.event.pull_request.head.sha }}\n          persist-credentials: false"},
		recipeLine{planRun, script},
		recipeLine{savedPlanFile, "json"},
	)
}

// header words the header of the recipe for a plan the workspace makes.
func (h hcpTerraform) header(shipped string) string {
	return strings.NewReplacer(
		"the secrets of the plan step to a credential that can only read. Only the plan step gets them", "the secret of the plan step to a token of "+h.name()+" that can only read runs. Only the plan step gets it",
		"says how to sign in to a cloud another way", "says how to sign in to a cloud where the plan runs in the job",
	).Replace(shipped)
}

// needs is what init leaves to the person for it, after shipped, the note on
// the recipe. oidc is true where the job signs in to the cloud with its token,
// and named where the workflow names the workspaces.
func (h hcpTerraform) needs(shipped, cloud string, oidc, named bool) string {
	switch {
	case h.host == "":
		return shipped
	case !h.plans && oidc:
		return shipped + " " + hcpToken + " below holds a token for " + h.name() + ", which the Terraform reads from. Only the plan step gets it. Where a workspace there keeps the state, set its execution mode to Local, so that the plan runs in the job."
	case !h.plans:
		return shipped + " " + hcpToken + " holds a token for " + h.name() + ", which the Terraform reads from too."
	}
	said := ownSettings.FindString(shipped) + " The state is in " + h.name() + ", so the workspace there makes the plan, with its own variables and its own sign-in to your cloud."
	if !named {
		said += " Write " + workspaceToSet + " in the workflow as your own: the Terraform does not name it."
	}
	said += " " + hcpToken + " below holds a token that can only read runs, and only the plan step gets it: make a team there, give it the custom permission Runs: Read on the workspace, and use the team's token. A workspace that is not connected to this repository starts no plan itself, and its team needs the permission Plan. " + cli.Documentation + "/infrastructure#plans-in-hcp-terraform says more, and what to do where your organization has no teams."
	if cloud == "google" {
		said += googlePriceKey
	}
	return said
}
