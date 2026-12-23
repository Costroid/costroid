package main

import (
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
	// hcpModule is a module of a private registry at hcpHost.
	hcpModule = regexp.MustCompile(`(?m)^\s*source\s*=\s*"` + regexp.QuoteMeta(hcpHost) + `/`)

	// The lines of the recipe that plans Terraform on GitHub which change where
	// a workspace of HCP Terraform makes the plan.
	releaseHost   = regexp.MustCompile(`(?m)^( +)release-assets\.githubusercontent\.com:443$`)
	noCheckpoint  = regexp.MustCompile(`(?m)^( +)CHECKPOINT_DISABLE: "1"$`)
	savedPlan     = regexp.MustCompile(`(?m)^( +)terraform plan -input=false -lock=false -out=plan\.tfplan$`)
	savedPlanFile = regexp.MustCompile(`(?m)^( +infrastructure-plan: .*/plan\.)tfplan$`)
	// hcpHeader words the recipe's header for that plan.
	hcpHeader = strings.NewReplacer(
		"the secrets of the plan step to a credential that can only read. Only the plan step gets them", "the secret of the plan step to a token for HCP Terraform. Only the plan step gets it",
		"says how to sign in to a cloud another way", "says how to sign in to a cloud where the plan runs in the job",
	)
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
}

// hcpUse is what one directory reads from there.
type hcpUse struct {
	state   string
	modules bool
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
	}
}

// usesOf joins what the directories read. They need one token, so two hosts
// leave the workflow as it is.
func usesOf(uses []hcpUse) hcpTerraform {
	var hosts []string
	plans := len(uses) > 0
	for _, use := range uses {
		if use.state != "" {
			hosts = append(hosts, use.state)
		}
		if use.modules {
			hosts = append(hosts, hcpHost)
		}
		plans = plans && use.state != ""
	}
	slices.Sort(hosts)
	if hosts = slices.Compact(hosts); len(hosts) != 1 || !plainHost.MatchString(hosts[0]) {
		return hcpTerraform{}
	}
	return hcpTerraform{host: hosts[0], plans: plans}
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

// lines are the lines of the recipe that change for it.
func (h hcpTerraform) lines() []recipeLine {
	if h.host == "" {
		return nil
	}
	hosts := "release-assets.githubusercontent.com:443\n            " + h.host + ":443"
	if h.host == hcpHost {
		hosts += "\n            " + hcpFiles + ":443"
	}
	token := h.tokenName() + ": ${{ secrets." + hcpToken + " }}"
	lines := []recipeLine{{releaseHost, hosts}, {noCheckpoint, strings.ReplaceAll(token, "$", "$$") + "\n          CHECKPOINT_DISABLE: \"1\""}}
	if !h.plans {
		return lines
	}
	plan := []string{
		"# The workspace makes the plan, with its own variables and its own sign-in",
		"# to your cloud, and applies nothing. The log names its run.",
		"set -o pipefail",
		"terraform plan -input=false -lock=false -no-color | tee plan.log",
		"run=$(grep --max-count=1 --only-matching '/runs/run-[A-Za-z0-9]*' plan.log) || {",
		`  echo "::error::The log names no run of ` + h.name() + `: ` + cli.Documentation + `/infrastructure#plans-in-hcp-terraform says why"`,
		"  exit 1",
		"}",
		`curl --fail --silent --show-error --location --header "Authorization: Bearer $` + h.tokenName() + `" \`,
		`  "https://` + h.host + `/api/v2$run/plan/json-output" --output plan.json`,
	}
	return append(lines,
		recipeLine{savedPlan, strings.ReplaceAll(strings.Join(plan, "\n          "), "$", "$$")},
		recipeLine{savedPlanFile, "json"},
	)
}

// needs is what init leaves to the person for it, after shipped, the note on
// the recipe. oidc is true where the job signs in to the cloud with its token.
func (h hcpTerraform) needs(shipped, cloud string, oidc bool) string {
	switch {
	case h.host == "":
		return shipped
	case !h.plans && oidc:
		return shipped + " " + hcpToken + " below holds a token for " + h.name() + ", which the Terraform reads from. Only the plan step gets it. Where a workspace there keeps the state, set its execution mode to Local, so that the plan runs in the job."
	case !h.plans:
		return shipped + " " + hcpToken + " holds a token for " + h.name() + ", which the Terraform reads from too."
	}
	said := ownSettings.FindString(shipped) + " The state is in " + h.name() + ", so the workspace there makes the plan, with its own variables and its own sign-in to your cloud, and applies nothing. " + hcpToken + " below holds a token for it, and only the plan step gets it. The plan's JSON takes a token with admin permission on the workspace: give a team that permission there and nowhere else, and use its token. " + cli.Documentation + "/infrastructure#plans-in-hcp-terraform says more, and what to do where the workspace leaves the plan to the job."
	if cloud == "google" {
		said += googlePriceKey
	}
	return said
}
