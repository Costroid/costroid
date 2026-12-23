package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// setupOpenTofu is OpenTofu's own setup action. It reads the list of releases
// at get.opentofu.org, installs one from GitHub and checks its SHA-256.
const setupOpenTofu = "opentofu/setup-opentofu@a1320f892987e89d278cc92dc5adc984fb93aca4 # v2.0.2"

var (
	setupTerraformPin = regexp.MustCompile(`hashicorp/setup-terraform@.*`)
	// planDistribution is the line of the other systems' recipes that names what
	// plans.
	planDistribution = regexp.MustCompile(`(?m)^( +TERRAFORM_DISTRIBUTION(?:: | = '))terraform`)
	// openTofuRecipe turns the recipe that plans on GitHub into one that runs
	// tofu, and openTofuNeeds what init says of a recipe.
	openTofuRecipe = strings.NewReplacer(
		"the Terraform plan", "the OpenTofu plan",
		"directory terraform runs", "directory tofu runs",
		"directories terraform runs", "directories tofu runs",
		"# Terraform's and", "# OpenTofu's and",
		"registry.terraform.io:443", "registry.opentofu.org:443",
		"releases.hashicorp.com:443", "get.opentofu.org:443",
		"newest Terraform", "newest OpenTofu",
		"terraform_version", "tofu_version",
		"terraform_wrapper", "tofu_wrapper",
		"            terraform: ", "            tofu: ",
		"matrix.terraform ", "matrix.tofu ",
		"terraform init ", "tofu init ",
		"terraform plan ", "tofu plan ",
		"terraform workspace ", "tofu workspace ",
		"terraform get\n", "tofu get\n",
	)
	openTofuNeeds = strings.NewReplacer(
		"runs terraform in", "runs tofu in",
		"directory of Terraform", "directory of OpenTofu",
		"found Terraform in", "found OpenTofu in",
		"The Terraform is", "The configuration is",
	)
)

// withOpenTofu writes the recipe that plans on GitHub for OpenTofu.
func withOpenTofu(recipe []byte) []byte {
	return []byte(openTofuRecipe.Replace(string(setupTerraformPin.ReplaceAllLiteral(recipe, []byte(setupOpenTofu)))))
}

// openTofuRuns says whether the repository runs its configuration with OpenTofu:
// the lock files there name the registry their providers came from. Where there
// is none, a .opentofu-version file says so, and a file that only OpenTofu reads.
func openTofuRuns(root string, directories []string, own bool) bool {
	var tofu, terraform bool
	for _, directory := range directories {
		lock := configurationOf(filepath.Join(root, filepath.FromSlash(directory), ".terraform.lock.hcl"))
		tofu = tofu || bytes.Contains(lock, []byte(`provider "registry.opentofu.org/`))
		terraform = terraform || bytes.Contains(lock, []byte(`provider "registry.terraform.io/`))
	}
	if tofu || terraform {
		return !terraform
	}
	for _, directory := range append([]string{"."}, directories...) {
		if held, err := os.Lstat(filepath.Join(root, filepath.FromSlash(directory), openTofuVersion)); err == nil && held.Mode().IsRegular() {
			return true
		}
	}
	return own
}

// openTofuVersion and terraformVersion name the release a directory asks for, in
// a file version managers read.
const (
	openTofuVersion  = ".opentofu-version"
	terraformVersion = ".terraform-version"
)
