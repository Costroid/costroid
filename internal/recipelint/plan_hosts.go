package recipelint

import (
	"path"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// RulePlanHosts names an allowed-endpoints that lacks a host the job needs to
// plan or to price a Terraform plan: every price list, where the action builds
// the prices, or the registry an init in the job reads its providers from. The
// calls are blocked, so the comment has no estimate.
const RulePlanHosts = "plan-hosts"

// priceHosts are the providers' public price lists, one a provider, in the
// words the note names them.
var priceHosts = []struct{ host, provider string }{
	{"pricing.us-east-1.amazonaws.com:443", "AWS"},
	{"prices.azure.com:443", "Azure"},
	{"cloudbilling.googleapis.com:443", "Google Cloud"},
}

// planTools are the commands that write a plan, each with the hosts its init
// finds HashiCorp's providers at. OpenTofu's registry sends a download to
// GitHub, which every recipe allows.
var planTools = []struct {
	name  string
	init  *regexp.Regexp
	hosts []string
}{
	{"terraform", initCommand("terraform"), []string{"registry.terraform.io:443", "releases.hashicorp.com:443"}},
	{"tofu", initCommand("tofu"), []string{"registry.opentofu.org:443"}},
}

// initCommand finds the tool's init in a script, with or without -chdir. One
// that names a -plugin-dir reads its providers from there.
func initCommand(tool string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)(?:^|[\s;&|(])` + tool + `\s+(?:-chdir=\S+\s+)?init\b([^\n;&|]*)`)
}

// planHostGaps lists what a job's allowed-endpoints lacks for its plan. It
// reads a job that sets infrastructure-plan, behind harden-runner in block
// mode. An expression may name any host, so a list that holds one is not
// read, unless it is the gateway's. A mirror of the prices or of the providers, named in
// an environment the file states, needs none of these hosts.
func planHostGaps(root, job *yaml.Node) []estimateGap {
	steps := sequence(field(job, "steps"))
	list := blockedList(steps)
	if list == nil {
		return nil
	}
	allowed := allowedEndpoints(list.Value)
	for _, entry := range endpointToken.FindAllString(list.Value, -1) {
		if strings.Contains(entry, "${{") && !egressHosts[allowedEndpoints(entry)[0]] {
			return nil
		}
	}
	var gaps []estimateGap
	planned := false
	for _, step := range steps {
		if !pricesPlan(step) {
			continue
		}
		planned = true
		if buildsPrices(step) && !stated("COSTROID_PRICE_LIST", root, job, step) && !allowsAPriceList(allowed) {
			var hosts []string
			for _, price := range priceHosts {
				hosts = append(hosts, price.host+" for "+price.provider)
			}
			gaps = append(gaps, estimateGap{list, "allowed-endpoints holds no price list, so the prices of infrastructure-plan cannot be built and the comment has no estimate: add " + orList(hosts)})
			break
		}
	}
	if !planned {
		return nil
	}
	for _, tool := range planTools {
		var missing []string
		for _, host := range tool.hosts {
			if !allowsHost(allowed, host) {
				missing = append(missing, host)
			}
		}
		if len(missing) > 0 && runsInit(root, job, steps, tool.init) {
			them := "it"
			if len(missing) > 1 {
				them = "them"
			}
			gaps = append(gaps, estimateGap{list, "the job runs " + tool.name + " init, and allowed-endpoints lacks " + strings.Join(missing, " and ") + ", so the providers cannot be installed and there is no plan to price: add " + them + ", and the hosts of your cloud's own API"})
		}
	}
	return gaps
}

// blockedList is the allowed-endpoints of the job's harden-runner step in
// block mode, or nil where the job limits nothing or egressGap says what is
// wrong with it.
func blockedList(steps []*yaml.Node) *yaml.Node {
	for _, step := range steps {
		uses := field(step, "uses")
		if uses == nil || !isHardenRunner(uses) {
			continue
		}
		if node, _ := egressGap(step); node != nil || !blocks(field(step, "with")) {
			return nil
		}
		return field(field(step, "with"), "allowed-endpoints")
	}
	return nil
}

// buildsPrices reports a step that builds the prices its plan needs. A path of
// a bundle needs no host, and an expression is not read.
func buildsPrices(step *yaml.Node) bool {
	prices := set(field(field(step, "with"), infrastructurePricesInput))
	return prices == nil || prices.Value == "build"
}

// stated reports a variable that the environment of any of the nodes sets.
func stated(variable string, nodes ...*yaml.Node) bool {
	for _, node := range nodes {
		if set(field(field(node, "env"), variable)) != nil {
			return true
		}
	}
	return false
}

func runsInit(root, job *yaml.Node, steps []*yaml.Node, command *regexp.Regexp) bool {
	for _, step := range steps {
		if stated("TF_CLI_CONFIG_FILE", root, job, step) {
			continue
		}
		for _, found := range command.FindAllStringSubmatch(scalarField(step, "run"), -1) {
			if !strings.Contains(found[1], "-plugin-dir") {
				return true
			}
		}
	}
	return false
}

func allowsAPriceList(allowed []string) bool {
	for _, price := range priceHosts {
		if allowsHost(allowed, price.host) {
			return true
		}
	}
	return false
}

// allowsHost reports a host an entry names, whole or by a wildcard.
func allowsHost(allowed []string, host string) bool {
	for _, endpoint := range allowed {
		if !strings.Contains(endpoint, ":") {
			endpoint += ":443"
		}
		if match, err := path.Match(strings.ToLower(endpoint), host); err == nil && match {
			return true
		}
	}
	return false
}
