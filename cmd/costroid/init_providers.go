package main

import (
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/infra/tffiles"
)

// The providers whose resources Costroid prices, by their sources, and the
// cloud of each.
var pricedProviders = map[string]string{
	"hashicorp/aws":         "aws",
	"hashicorp/awscc":       "aws",
	"hashicorp/azurerm":     "azurerm",
	"azure/azapi":           "azurerm",
	"hashicorp/google":      "google",
	"hashicorp/google-beta": "google",
}

// ownService is what a provider that is no cloud needs of the plan's job: the
// hosts of its service, and the variables that hold its credential there.
type ownService struct {
	hosts []string
	// secrets and variables are what the provider reads from the environment.
	// Each line names the secret or the variable of the repository itself.
	secrets, variables []string
	// stated are the arguments of its block that hold the credential. Where the
	// configuration states one of them, the environment gives none.
	stated []string
}

// ownServices are those of the providers teams run most beside a cloud, by the
// provider's name without the owner, since forks read the same variables. The
// names come from each provider's own documentation.
var ownServices = map[string]ownService{
	"azuread":      {hosts: []string{"graph.microsoft.com:443"}},
	"cloudflare":   {hosts: []string{"api.cloudflare.com:443"}, secrets: []string{"CLOUDFLARE_API_TOKEN"}, stated: []string{"api_token", "api_key"}},
	"datadog":      {hosts: []string{"*.datadoghq.com:443", "*.datadoghq.eu:443"}, secrets: []string{"DD_API_KEY", "DD_APP_KEY"}, stated: []string{"api_key", "app_key"}},
	"newrelic":     {hosts: []string{"*.newrelic.com:443"}, secrets: []string{"NEW_RELIC_API_KEY"}, variables: []string{"NEW_RELIC_ACCOUNT_ID"}, stated: []string{"api_key", "account_id"}},
	"fastly":       {hosts: []string{"api.fastly.com:443"}, secrets: []string{"FASTLY_API_KEY"}, stated: []string{"api_key"}},
	"statuscake":   {hosts: []string{"api.statuscake.com:443"}, secrets: []string{"STATUSCAKE_API_TOKEN"}, stated: []string{"api_token"}},
	"auth0":        {hosts: []string{"*.auth0.com:443"}, secrets: []string{"AUTH0_CLIENT_SECRET"}, variables: []string{"AUTH0_CLIENT_ID", "AUTH0_DOMAIN"}, stated: []string{"client_secret", "client_id", "domain"}},
	"pagerduty":    {hosts: []string{"api.pagerduty.com:443", "api.eu.pagerduty.com:443"}, secrets: []string{"PAGERDUTY_TOKEN"}, stated: []string{"token"}},
	"digitalocean": {hosts: []string{"api.digitalocean.com:443"}, secrets: []string{"DIGITALOCEAN_TOKEN"}, stated: []string{"token"}},
	"github":       {hosts: []string{"api.github.com:443"}, stated: []string{"token", "app_auth"}},
	"tfe":          {hosts: []string{"app.terraform.io:443"}, secrets: []string{"TFE_TOKEN"}, stated: []string{"token"}},
}

// githubProviderToken is the secret for the provider of GitHub itself. GitHub
// takes no secret whose name starts with GITHUB_.
const githubProviderToken = "GH_PROVIDER_TOKEN"

// withoutService are the providers that reach no service of their own, or that
// reach one inside the cloud, such as a cluster.
var withoutService = []string{
	"archive", "assert", "cloudinit", "corefunc", "ct", "deepmerge", "docker", "dotenv", "environment", "external", "helm", "http", "ignition",
	"jq", "jsonnet", "kubectl", "kubernetes", "local", "null", "opa", "pkcs12", "random", "shell", "sops", "template", "time", "tls", "toml", "utils", "validation",
}

// azureHosts are the ones that resources of Azure's provider read beside its
// management API, by the start of their types.
var azureHosts = []struct{ types, host string }{
	{"azurerm_key_vault_", "*.vault.azure.net:443"},
	{"azurerm_storage_", "*.core.windows.net:443"},
}

// clusterProviders reach the API of a cluster, which Azure serves under a name
// of its own. Those of AWS are under *.amazonaws.com.
var clusterProviders = []string{"helm", "kubectl", "kubernetes"}

// services is what the configurations of the planned directories reach beside
// the APIs of their clouds.
type services struct {
	hosts []string
	// env are the lines that give the plan step the credentials, and unknown the
	// providers init does not know the needs of.
	env, unknown []string
}

// add adds what one directory needs.
func (s *services) add(n *tffiles.Needs) {
	addAll := func(held *[]string, more ...string) {
		for _, one := range more {
			if !slices.Contains(*held, one) {
				*held = append(*held, one)
			}
		}
	}
	clouds := pricedClouds(n)
	for _, source := range n.Providers {
		own := source[strings.LastIndex(source, "/")+1:]
		if slices.Contains(clusterProviders, own) && slices.Contains(clouds, "azurerm") {
			addAll(&s.hosts, "*.azmk8s.io:443")
		}
		if pricedProviders[source] != "" || slices.Contains(withoutService, own) {
			continue
		}
		service, known := ownServices[own]
		if !known {
			addAll(&s.unknown, own)
			continue
		}
		addAll(&s.hosts, service.hosts...)
		states := func(argument string) bool { return slices.Contains(n.Configured[source], argument) }
		if slices.ContainsFunc(service.stated, states) {
			continue
		}
		for _, name := range service.secrets {
			addAll(&s.env, fromSecret(name))
		}
		for _, name := range service.variables {
			addAll(&s.env, fromVariable(name))
		}
		if own == "github" {
			addAll(&s.env, "GITHUB_TOKEN: ${{ secrets."+githubProviderToken+" }}")
			if !states("owner") {
				addAll(&s.env, "GITHUB_OWNER: ${{ github.repository_owner }}")
			}
		}
	}
	for _, at := range azureHosts {
		if slices.ContainsFunc(n.Types, func(of string) bool { return strings.HasPrefix(of, at.types) }) {
			addAll(&s.hosts, at.host)
		}
	}
	for _, host := range n.Hosts {
		addAll(&s.hosts, host+":443")
	}
}

// pricedClouds are the clouds a configuration names whose resources Costroid
// prices.
func pricedClouds(n *tffiles.Needs) []string {
	var clouds []string
	for _, source := range n.Providers {
		if cloud := pricedProviders[source]; cloud != "" && !slices.Contains(clouds, cloud) {
			clouds = append(clouds, cloud)
		}
	}
	return clouds
}

// fromVariable is a line of an env block that reads the repository variable of
// its own name.
func fromVariable(name string) string {
	return name + ": ${{ vars." + name + " }}"
}
