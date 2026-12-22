package recipelint

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	noPriceList = "allowed-endpoints holds no price list, so the prices of infrastructure-plan cannot be built and the comment has no estimate: add pricing.us-east-1.amazonaws.com:443 for AWS, prices.azure.com:443 for Azure or cloudbilling.googleapis.com:443 for Google Cloud"
	noRegistry  = "the job runs terraform init, and allowed-endpoints lacks registry.terraform.io:443 and releases.hashicorp.com:443, so the providers cannot be installed and there is no plan to price: add them, and the hosts of your cloud's own API"
)

// TestAPlansMissingHostsAreNoted edits the recipe that plans, and an agent's
// recipe given a plan, and reads the plan-hosts notes of lint-recipes and of
// costroid lint. Both say the same.
func TestAPlansMissingHostsAreNoted(t *testing.T) {
	const (
		registry = "            registry.terraform.io:443\n"
		releases = "            releases.hashicorp.com:443\n"
		cloud    = "            *.amazonaws.com:443\n"
		plan     = "          infrastructure-plan: ${{ env.TF_DIRECTORY }}/plan.tfplan\n"
		jobStart = "    timeout-minutes: 30\n"
		run      = "          terraform init -input=false\n"
	)
	planned := read(t, filepath.Join(recipesDir, planRecipe))
	const file = "          infrastructure-file: ${{ runner.temp }}/infrastructure.csv\n"
	agents := read(t, filepath.Join(recipesDir, "github-claude-code-action-infrastructure.yml"))
	if strings.Count(agents, file) != 1 {
		t.Fatal("the agent's recipe does not read as this test edits it")
	}
	agents = strings.Replace(agents, file, "          infrastructure-plan: plan.tfplan\n", 1)
	for name, c := range map[string]struct {
		source string
		edits  []string
		want   []string
	}{
		"the recipe":                         {planned, nil, nil},
		"an agent's job with no price list":  {agents, nil, []string{noPriceList}},
		"no host of the cloud":               {planned, []string{cloud, ""}, []string{noPriceList}},
		"the cloud's API and no price list":  {planned, []string{cloud, "            sts.amazonaws.com:443\n"}, []string{noPriceList}},
		"another provider's price list":      {planned, []string{cloud, "            prices.azure.com:443\n"}, nil},
		"a host with no port":                {planned, []string{cloud, "            pricing.us-east-1.amazonaws.com\n"}, nil},
		"no registry":                        {planned, []string{registry + releases, ""}, []string{noRegistry}},
		"one of the registry's hosts":        {planned, []string{releases, ""}, []string{strings.NewReplacer("registry.terraform.io:443 and ", "", "add them", "add it").Replace(noRegistry)}},
		"neither":                            {planned, []string{registry + releases + cloud, ""}, []string{noPriceList, noRegistry}},
		"a directory given to init":          {planned, []string{registry, "", run, "          terraform -chdir=infra init\n"}, []string{strings.NewReplacer(" and releases.hashicorp.com:443", "", "add them", "add it").Replace(noRegistry)}},
		"providers from a directory":         {planned, []string{registry + releases, "", run, "          terraform init -plugin-dir=/opt/providers\n"}, nil},
		"providers from a mirror":            {planned, []string{registry + releases, "", jobStart, jobStart + "    env:\n      TF_CLI_CONFIG_FILE: /etc/terraformrc\n"}, nil},
		"no init in the job":                 {planned, []string{registry + releases, "", run, ""}, nil},
		"tofu with terraform's hosts":        {planned, []string{run, "          tofu init -input=false\n"}, []string{"the job runs tofu init, and allowed-endpoints lacks registry.opentofu.org:443, so the providers cannot be installed and there is no plan to price: add it, and the hosts of your cloud's own API"}},
		"a mirror of the price list":         {planned, []string{cloud, "", jobStart, jobStart + "    env:\n      COSTROID_PRICE_LIST: https://prices.example.com\n"}, nil},
		"a bundle in the repository":         {planned, []string{cloud, "", plan, plan + "          infrastructure-prices: prices\n"}, nil},
		"a list with an expression":          {planned, []string{registry + releases + cloud, "            ${{ vars.PLAN_HOSTS }}\n"}, nil},
		"a list with the gateway's variable": {planned, []string{cloud, "            ${{ vars.COSTROID_GATEWAY_HOST }}\n"}, []string{noPriceList}},
		"audit mode":                         {planned, []string{cloud, "", "egress-policy: block", "egress-policy: audit"}, nil},
		"no plan to price":                   {planned, []string{registry + releases + cloud, "", plan, "          infrastructure-file: estimate.csv\n"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			source := c.source
			for i := 0; i < len(c.edits); i += 2 {
				from, to := c.edits[i], c.edits[i+1]
				if strings.Count(source, from) != 1 {
					t.Fatalf("%q stands %d times in the source", from, strings.Count(source, from))
				}
				source = strings.Replace(source, from, to, 1)
			}
			for profile, notes := range map[string][]Finding{
				"lint-recipes": LintBytes("x.yml", []byte(source)).Notes,
				"lint":         LintCustomer("x.yml", []byte(source)).Notes,
			} {
				var got []string
				for _, note := range notes {
					if note.Rule == RulePlanHosts {
						got = append(got, note.Message)
					}
				}
				if !slices.Equal(got, c.want) {
					t.Errorf("%s notes %q, want %q", profile, got, c.want)
				}
			}
		})
	}
}

// TestTheGuideNamesEveryHostThePlanNeeds holds the guide's table and
// docs/lint.md to the hosts and the rule.
func TestTheGuideNamesEveryHostThePlanNeeds(t *testing.T) {
	guide := read(t, filepath.Join("..", "..", "docs", "infrastructure.md"))
	for host := range planHosts {
		if !regexp.MustCompile(`(?m)^\| .*` + "`" + regexp.QuoteMeta(host) + "`").MatchString(guide) {
			t.Errorf("docs/infrastructure.md lists no %s", host)
		}
	}
	if !regexp.MustCompile(`(?m)^\| note +\| ` + "`" + RulePlanHosts + "`").MatchString(read(t, lintDoc)) {
		t.Errorf("docs/lint.md has no note row for %s", RulePlanHosts)
	}
}
