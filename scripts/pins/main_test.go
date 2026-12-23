package main

import (
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
)

// answers are what each host lists, cut to the forms that matter: a beta, a
// tag that names an architecture, and versions that sort by number and not
// by letter.
var answers = map[string]string{
	"https://releases.hashicorp.com/terraform/index.json":                                          `{"name": "terraform", "versions": {"1.9.8": {}, "1.17.3": {"builds": []}, "1.18.0-beta1": {}}}`,
	"https://get.opentofu.org/tofu/api.json":                                                       `{"versions": [{"id": "1.13.13", "files": ["tofu_1.13.13_linux_amd64.zip"]}, {"id": "1.13.12"}, {"id": "1.14.0-beta1"}]}`,
	"https://api.nuget.org/v3-flatcontainer/azure.bicep.commandline.linux-x64/index.json":          `{"versions": ["0.9.1", "0.48.1", "0.50.24"]}`,
	"https://auth.docker.io/token?service=registry.docker.io&scope=repository:amazon/aws-cli:pull": `{"token": "granted"}`,
	"https://registry-1.docker.io/v2/amazon/aws-cli/tags/list":                                     `{"tags": ["2.44.7", "2.9.23", "2.45.0-arm64", "latest"]}`,
	"https://api.github.com/repos/gruntwork-io/terragrunt/releases?per_page=100":                   `[{"tag_name": "v1.3.0-rc1", "prerelease": true}, {"tag_name": "v1.2.5"}, {"tag_name": "v1.2.4"}]`,
	"https://mcr.microsoft.com/v2/azure-cli/tags/list":                                             `{"tags": ["2.94.1", "2.95.0", "2.95.0-azurelinux3.0"]}`,
}

func recorded(address, token string, into any) error {
	answer, held := answers[address]
	if !held {
		return errors.New("no answer is recorded for " + address)
	}
	if strings.Contains(address, "registry-1.docker.io") != (token == "granted") {
		return errors.New("the wrong token went to " + address)
	}
	return json.Unmarshal([]byte(answer), into)
}

const digest = "@sha256:0000000000000000000000000000000000000000000000000000000000000000\n"

// TestReportNamesEachPinWithANewerRelease reads a template with one pin of
// each kind of host, one at the newest release and one behind.
func TestReportNamesEachPinWithANewerRelease(t *testing.T) {
	text := "    COSIGN_VERSION: v3.0.6\n    COSIGN_SHA256: 00\n" +
		"    TERRAFORM_VERSION: 1.17.3\n    TERRAFORM_SHA256: 00\n" +
		"    OPENTOFU_VERSION: 1.13.12\n    OPENTOFU_SHA256: 00\n" +
		"    BICEP_VERSION: 0.48.1\n    BICEP_SHA256: 00\n" +
		"    COSTROID_PLAN_IMAGE: amazon/aws-cli:2.44.7" + digest +
		"    COSTROID_PLAN_IMAGE: mcr.microsoft.com/azure-cli:2.94.1" + digest
	pins, err := pinned(text, "\tterragruntVersion = \"1.2.4\"\n")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	current := report(&out, pins, recorded)
	const want = `Terraform 1.17.3 is the newest release
OpenTofu 1.13.12: 1.13.13 is out
Bicep 0.48.1: 0.50.24 is out
The image amazon/aws-cli 2.44.7 is the newest release
The image mcr.microsoft.com/azure-cli 2.94.1: 2.95.0 is out
Terragrunt 1.2.4: 1.2.5 is out
`
	if out.String() != want || current {
		t.Errorf("current %t, and the report reads\n%s", current, out.String())
	}

	out.Reset()
	if !report(&out, []pin{pins[0], pins[3]}, recorded) {
		t.Errorf("two pins at their newest release are called behind:\n%s", out.String())
	}
}

// TestReportFailsOnWhatItCannotRead holds the check to saying so: a host
// that answers nothing, and a version its publisher does not list.
func TestReportFailsOnWhatItCannotRead(t *testing.T) {
	pins, err := pinned("    COSTROID_PLAN_IMAGE: example/none:1.0.0"+digest+"    TERRAFORM_VERSION: 1.17.9\n    TERRAFORM_SHA256: 00\n", "")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if report(&out, pins, recorded) {
		t.Error("the report passed")
	}
	for _, want := range []string{"Terraform 1.17.9: the list of releases does not hold it\n", "The image example/none 1.0.0: its releases could not be read: "} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the report lacks %q:\n%s", want, out.String())
		}
	}
}

// TestEveryPlanningPinOfTheTemplateIsWatched counts the pins in the template
// that ships, so that a new tool or image joins the check.
func TestEveryPlanningPinOfTheTemplateIsWatched(t *testing.T) {
	text, err := os.ReadFile("../../" + template)
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile("../../" + terragrunt)
	if err != nil {
		t.Fatal(err)
	}
	pins, err := pinned(string(text), string(source))
	if err != nil {
		t.Fatal(err)
	}
	images := len(regexp.MustCompile(`(?m)^ +COSTROID_PLAN_IMAGE:`).FindAll(text, -1))
	sums := len(regexp.MustCompile(`(?m)^ +(TERRAFORM|OPENTOFU|BICEP)_SHA256:`).FindAll(text, -1))
	if images != 3 || sums != 3 || len(pins) != images+sums+1 {
		t.Errorf("the template pins %d images and %d tools, init pins Terragrunt, and %d are watched", images, sums, len(pins))
	}
	for _, p := range pins {
		if !version.MatchString(p.version) {
			t.Errorf("%s is pinned at %q, which names no release", p.name, p.version)
		}
	}
	if _, err := pinned("    OTHER_VERSION: 1.0.0\n    OTHER_SHA256: 00\n", ""); err == nil || !strings.Contains(err.Error(), "OTHER_VERSION") {
		t.Errorf("a tool with no list of releases is let through: %v", err)
	}
}
