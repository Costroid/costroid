package tffiles

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// needsOf writes the files into a repository of their own and reads what a plan
// of the directory needs.
func needsOf(t *testing.T, files map[string]string, directory string) (*Needs, string) {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return ReadNeeds(root, filepath.Join(root, filepath.FromSlash(directory))), root
}

// TestReadNeedsOfADirectoryAndItsModules reads everything one directory asks
// for: its own variables and backend, and the providers, hosts and releases of
// the modules it calls in the repository.
func TestReadNeedsOfADirectoryAndItsModules(t *testing.T) {
	got, _ := needsOf(t, map[string]string{
		"live/main.tf": `terraform {
  required_version = ">= 1.5"
  required_providers {
    cf  = { source = "cloudflare/cloudflare" }
    aws = { source = "aws" }
  }
  backend "s3" {
    key    = "live"
    bucket = "b"
  }
}
provider "aws" {
  alias   = "eu"
  profile = "shop"
  assume_role {}
}
variable "size" { default = 1 }
variable "password" {
  type      = string
  sensitive = true
}
variable "env" {
  validation {
    condition     = contains(["test", "prod"], var.env)
    error_message = "One of them."
  }
}
module "app" { source = "../modules/app" }
resource "cloudflare_record" "a" { provider = cf }
`,
		"modules/app/main.tf": `terraform { required_version = "~> 1.9.0" }
variable "inner" {}
resource "aws_vpc" "a" { tags = { of = terraform.workspace } }
resource "helm_release" "a" { repository = "https://charts.example.com/stable" }
data "http" "a" { url = "https://ip.example.com" }
data "terraform_remote_state" "a" {}
`,
		"modules/unused/main.tf": `resource "google_project" "a" {}`,
	}, "live")
	want := &Needs{
		Variables:  []Variable{{Name: "size"}, {Name: "password", Required: true, Secret: true}, {Name: "env", Required: true, Allowed: []string{"test", "prod"}}},
		Backend:    "s3",
		Settings:   []string{"bucket", "key"},
		Providers:  []string{"cloudflare/cloudflare", "hashicorp/aws", "hashicorp/helm", "hashicorp/http"},
		Configured: map[string][]string{"hashicorp/aws": {"assume_role", "profile"}},
		Regionless: true,
		Types:      []string{"aws_vpc", "helm_release", "http", "terraform_remote_state", "cloudflare_record"},
		Releases:   []string{">= 1.5", "~> 1.9.0"},
		Hosts:      []string{"charts.example.com", "ip.example.com"},
		Workspaces: true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the needs are\n%+v, want\n%+v", got, want)
	}
}

// TestReadNeedsReadsWhatAzuresProviderStates reads the block that signs in: the
// one with no alias, in the directory of the plan.
func TestReadNeedsReadsWhatAzuresProviderStates(t *testing.T) {
	got, _ := needsOf(t, map[string]string{
		"live/main.tf": `provider "azurerm" {
  features {}
  use_oidc        = true
  client_id       = var.client_id
  tenant_id       = "a tenant"
  subscription_id = local.subscription
  client_secret   = null
  environment     = ""
}
provider "azurerm" {
  alias     = "other"
  tenant_id = "another"
}
module "app" { source = "../app" }
`,
		"app/main.tf": `provider "azurerm" { tenant_id = "a module's" }`,
	}, "live")
	want := map[string]string{"use_oidc": "true", "client_id": "${var.client_id}", "tenant_id": "a tenant", "subscription_id": "${}"}
	if !reflect.DeepEqual(got.Azure, want) {
		t.Errorf("the block states %v, want %v", got.Azure, want)
	}
	if got, _ := needsOf(t, map[string]string{"live/main.tf": `provider "azurerm" { alias = "other" }`}, "live"); got.Azure != nil {
		t.Errorf("a block with an alias states %v", got.Azure)
	}
}

// TestReadNeedsSaysWhatItCannotRead reads directories that lack a file, a
// provider or a module, and ones that hold nothing to plan.
func TestReadNeedsSaysWhatItCannotRead(t *testing.T) {
	const network = "resource \"aws_vpc\" \"a\" {\n}\n"
	for name, c := range map[string]struct {
		text                               string
		holds, unread, modules, regionless bool
	}{
		"nothing":                   {"variable \"a\" {}\n", false, false, false, false},
		"no block of AWS":           {network, true, false, false, true},
		"a Region":                  {network + "provider \"aws\" {\n  region = \"eu-west-1\"\n}\n", true, false, false, false},
		"a module of a registry":    {"module \"a\" {\n  source = \"terraform-aws-modules/vpc/aws\"\n}\n", true, false, true, false},
		"a module above the root":   {"module \"a\" {\n  source = \"../../other\"\n}\n", true, false, true, false},
		"a source it cannot tell":   {"module \"a\" {\n  source = var.a\n}\n", true, false, true, false},
		"a module that is not here": {"module \"a\" {\n  source = \"./gone\"\n}\n", true, false, true, false},
		"no HCL":                    {"resource {{{", true, true, false, false},
	} {
		got, _ := needsOf(t, map[string]string{"live/main.tf": c.text}, "live")
		if got.Holds() != c.holds || got.Unread != c.unread || got.Modules != c.modules || got.Regionless != c.regionless {
			t.Errorf("%s: holds %t, unread %t, modules %t, regionless %t", name, got.Holds(), got.Unread, got.Modules, got.Regionless)
		}
	}
}

// TestReadNeedsFollowsLinksInTheRepository reads a file that directories share
// by a link, and none that a link names outside the repository.
func TestReadNeedsFollowsLinksInTheRepository(t *testing.T) {
	_, root := needsOf(t, map[string]string{"shared/backend.tf": "terraform {\n  backend \"gcs\" {}\n}\n", "live/main.tf": ""}, "live")
	outside := filepath.Join(t.TempDir(), "outside.tf")
	if err := os.WriteFile(outside, []byte("resource \"aws_vpc\" \"a\" {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../shared/backend.tf", filepath.Join(root, "live", "backend.tf")); err != nil {
		t.Fatal(err)
	}
	if got := ReadNeeds(root, filepath.Join(root, "live")); got.Backend != "gcs" || got.Unread {
		t.Errorf("over a link: %+v", got)
	}
	if err := os.Symlink(outside, filepath.Join(root, "live", "outside.tf")); err != nil {
		t.Fatal(err)
	}
	if got := ReadNeeds(root, filepath.Join(root, "live")); len(got.Types) != 0 || !got.Unread {
		t.Errorf("over a link out of the repository: %+v", got)
	}
}

// TestAllowedValuesOfAVariable reads the values of validations of one form.
func TestAllowedValuesOfAVariable(t *testing.T) {
	for condition, want := range map[string]string{
		`contains(["dev", "prod"], var.env)`:   "dev prod",
		`contains(["dev", "prod"], var.other)`: "",
		`contains(local.names, var.env)`:       "",
		`length(var.env) > 2`:                  "",
	} {
		got, _ := needsOf(t, map[string]string{"main.tf": "variable \"env\" {\n  validation {\n    condition = " + condition + "\n  }\n}\n"}, ".")
		if allowed := strings.Join(got.Variables[0].Allowed, " "); allowed != want {
			t.Errorf("%s allows %q, want %q", condition, allowed, want)
		}
	}
}

// TestValuesOfAFile names what files of variables and of a backend's settings
// give a value to.
func TestValuesOfAFile(t *testing.T) {
	directory := t.TempDir()
	for _, c := range []struct{ name, text, want string }{
		{"prod.tfvars", "size = 3\nname = \"a\"\n", "name size"},
		{"prod.tfvars.json", `{"size": 3, "name": "a"}`, "name size"},
		{"prod.s3.tfbackend", "key = \"prod\"\n", "key"},
		{"block.hcl", "include {\n}\nkey = 1\n", ""},
		{"broken.tfvars.json", `[1]`, ""},
		{"broken.tfvars", "a = = 1", ""},
	} {
		file := filepath.Join(directory, c.name)
		if err := os.WriteFile(file, []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(Values(file), " "); got != c.want {
			t.Errorf("%s gives %q, want %q", c.name, got, c.want)
		}
	}
	if got := Values(filepath.Join(directory, "gone.tfvars.json")); got != nil {
		t.Errorf("a file that is not there gives %q", got)
	}
}
