// Command pins reads the tools and images the GitLab template pins for the
// jobs that plan, and says which have a newer release: Terraform, OpenTofu,
// Bicep and the image of each plan. It reads the Terragrunt costroid init pins
// in a workflow for GitHub too. It changes nothing. A person moves a pin,
// with the SHA-256 or the digest that goes with it. Run it from the
// repository's root:
//
//	go run ./scripts/pins
//
// It exits 1 when a pin is behind or a list of releases could not be read.
// .github/workflows/pins.yml runs it once a month.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	template   = "recipes/gitlab-ci.yml"
	terragrunt = "cmd/costroid/init_terragrunt.go"
)

func main() {
	text, err := os.ReadFile(template)
	var source []byte
	if err == nil {
		source, err = os.ReadFile(terragrunt)
	}
	if err == nil {
		var pins []pin
		if pins, err = pinned(string(text), string(source)); err == nil && !report(os.Stdout, pins, read) {
			os.Exit(1)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "pins:", err)
		os.Exit(1)
	}
}

// pin is one tool or image and the version the template names.
type pin struct {
	name, version string
	// released lists the versions its publisher has released, read with get.
	released func(get getter) ([]string, error)
}

// getter reads the JSON an address answers into a value, with a bearer token
// when one is given.
type getter func(address, token string, into any) error

var (
	toolVersion = regexp.MustCompile(`(?m)^ +([A-Z]+)_VERSION: (\S+)\n +[A-Z]+_SHA256: `)
	planImage   = regexp.MustCompile(`(?m)^ +COSTROID_PLAN_IMAGE: ([^\s:@]+):([^\s@]+)@sha256:[0-9a-f]{64}$`)
	inWorkflow  = regexp.MustCompile(`terragruntVersion = "([^"]+)"`)
	version     = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
)

// tools are the tools the template downloads for a plan, each with the host
// it downloads them from.
var tools = map[string]pin{
	"TERRAFORM": {name: "Terraform", released: func(get getter) ([]string, error) {
		var index struct {
			Versions map[string]struct{} `json:"versions"`
		}
		err := get("https://releases.hashicorp.com/terraform/index.json", "", &index)
		var found []string
		for name := range index.Versions {
			found = append(found, name)
		}
		return found, err
	}},
	"OPENTOFU": {name: "OpenTofu", released: func(get getter) ([]string, error) {
		var index struct {
			Versions []struct {
				ID string `json:"id"`
			} `json:"versions"`
		}
		err := get("https://get.opentofu.org/tofu/api.json", "", &index)
		var found []string
		for _, release := range index.Versions {
			found = append(found, release.ID)
		}
		return found, err
	}},
	"BICEP": {name: "Bicep", released: func(get getter) ([]string, error) {
		var index struct {
			Versions []string `json:"versions"`
		}
		err := get("https://api.nuget.org/v3-flatcontainer/azure.bicep.commandline.linux-x64/index.json", "", &index)
		return index.Versions, err
	}},
	"TERRAGRUNT": {name: "Terragrunt", released: func(get getter) ([]string, error) {
		var releases []struct {
			Tag        string `json:"tag_name"`
			Prerelease bool   `json:"prerelease"`
		}
		err := get("https://api.github.com/repos/gruntwork-io/terragrunt/releases?per_page=100", "", &releases)
		var found []string
		for _, release := range releases {
			if !release.Prerelease {
				found = append(found, strings.TrimPrefix(release.Tag, "v"))
			}
		}
		return found, err
	}},
}

// installed are the tools of the template's install step, which every job
// runs. A release of Costroid moves them.
var installed = []string{"COSIGN"}

// pinned finds the pins in the template, and Terragrunt's in the source of
// init. A tool it does not know is an
// error, so that a new one joins the check with the template.
func pinned(text, source string) ([]pin, error) {
	var pins []pin
	for _, match := range toolVersion.FindAllStringSubmatch(text, -1) {
		if slices.Contains(installed, match[1]) {
			continue
		}
		tool, known := tools[match[1]]
		if !known {
			return nil, fmt.Errorf("%s pins %s_VERSION, and nothing here says where its releases are listed", template, match[1])
		}
		tool.version = match[2]
		pins = append(pins, tool)
	}
	for _, match := range planImage.FindAllStringSubmatch(text, -1) {
		image := match[1]
		pins = append(pins, pin{name: "The image " + image, version: match[2], released: func(get getter) ([]string, error) {
			return tags(get, image)
		}})
	}
	if match := inWorkflow.FindStringSubmatch(source); match != nil {
		tool := tools["TERRAGRUNT"]
		tool.version = match[1]
		pins = append(pins, tool)
	}
	if len(pins) == 0 {
		return nil, errors.New("no pin found in " + template)
	}
	return pins, nil
}

// tags lists an image's tags: from its own registry when the name states
// one, and from Docker Hub, which wants a token for any reader, when not.
func tags(get getter, image string) ([]string, error) {
	registry, repository, _ := strings.Cut(image, "/")
	token := ""
	if !strings.Contains(registry, ".") {
		registry, repository = "registry-1.docker.io", image
		var granted struct {
			Token string `json:"token"`
		}
		if err := get("https://auth.docker.io/token?service=registry.docker.io&scope=repository:"+image+":pull", "", &granted); err != nil {
			return nil, err
		}
		token = granted.Token
	}
	var list struct {
		Tags []string `json:"tags"`
	}
	err := get("https://"+registry+"/v2/"+repository+"/tags/list", token, &list)
	return list.Tags, err
}

// report writes a line for each pin, and says whether every one is the
// newest release.
func report(out io.Writer, pins []pin, get getter) bool {
	current := true
	for _, p := range pins {
		released, err := p.released(get)
		newest := slices.MaxFunc(append(released, ""), compare)
		switch {
		case err != nil:
			fmt.Fprintf(out, "%s %s: its releases could not be read: %v\n", p.name, p.version, err)
		case !slices.Contains(released, p.version):
			fmt.Fprintf(out, "%s %s: the list of releases does not hold it\n", p.name, p.version)
		case compare(newest, p.version) > 0:
			fmt.Fprintf(out, "%s %s: %s is out\n", p.name, p.version, newest)
		default:
			fmt.Fprintf(out, "%s %s is the newest release\n", p.name, p.version)
			continue
		}
		current = false
	}
	return current
}

// compare orders two versions by number. What is no release, such as a beta
// or a tag that names an architecture, comes before every release.
func compare(a, b string) int {
	return slices.Compare(numbers(a), numbers(b))
}

func numbers(text string) []int {
	if !version.MatchString(text) {
		return nil
	}
	var found []int
	for _, part := range strings.Split(text, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil
		}
		found = append(found, n)
	}
	return found
}

// maxList bounds a list of releases. HashiCorp's, the longest, is under 2 MB.
const maxList = 16 << 20

func read(address, token string, into any) error {
	request, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	client := http.Client{Timeout: time.Minute}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", request.URL.Host, response.Status)
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxList)).Decode(into); err != nil {
		return fmt.Errorf("%s answered no list: %w", request.URL.Host, err)
	}
	return nil
}
