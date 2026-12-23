package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
	"go.yaml.in/yaml/v3"
)

// TestInitReadsModulesInPrivateRepositories runs init in repositories whose
// Terraform calls modules in others, and asks Git itself which address each
// one is read from with the settings of the plan step.
func TestInitReadsModulesInPrivateRepositories(t *testing.T) {
	const (
		opened = "https://x-access-token:TOKEN@github.com/"
		public = "https://github.com/"
	)
	module := func(source string) string { return "module \"m\" {\n  source = \"" + source + "\"\n}\n" }
	provider := "provider \"aws\" {\n}\n"
	for name, c := range map[string]struct {
		remote string
		files  map[string]string
		// reads is the address each source is read from.
		reads map[string]string
		says  []string
	}{
		"one's own over HTTPS": {"https://github.com/acme/app.git",
			map[string]string{"infra/main.tf": provider + module("github.com/acme/modules//vpc?ref=v1")},
			map[string]string{"https://github.com/acme/modules.git": opened + "acme/modules.git", "https://github.com/hashicorp/x.git": public + "hashicorp/x.git"},
			[]string{"It reads modules from acme/modules. Where that is public, leave MODULES_TOKEN out. Where it is private, MODULES_TOKEN below", "personal-access-tokens/new?name=costroid-modules&target_name=acme&contents=read&expires_in=90 makes it", "gh secret set MODULES_TOKEN"}},
		"with a key, and another owner's": {"git@github.com:acme/app.git",
			map[string]string{"infra/main.tf": provider + module("git@github.com:acme/modules.git//vpc") + module("git::ssh://git@github.com/other/shared.git")},
			map[string]string{"git@github.com:acme/modules.git": opened + "acme/modules.git", "ssh://git@github.com/acme/modules.git": opened + "acme/modules.git",
				"ssh://git@github.com/other/shared.git": public + "other/shared.git", "git@github.com:other/shared.git": public + "other/shared.git"},
			[]string{"from acme/modules. Where that is public", "It reads other/shared with no token, so each has to be public."}},
		"an owner of modules alone": {"https://github.com/acme/app",
			map[string]string{"infra/main.tf": provider + module("git@github.com:acme-platform/modules.git")},
			map[string]string{"git@github.com:acme-platform/modules.git": opened + "acme-platform/modules.git"}, []string{"from acme-platform/modules. Where that is public"}},
		"an owner spelled in two ways": {"https://github.com/Acme/app",
			map[string]string{"infra/main.tf": provider + module("github.com/acme/a") + module("github.com/Acme/b")},
			map[string]string{"https://github.com/acme/a.git": opened + "acme/a.git", "https://github.com/Acme/b.git": opened + "Acme/b.git"}, []string{"from Acme/b and acme/a. Where those are public"}},
		"a unit of Terragrunt": {"https://github.com/acme/app",
			map[string]string{"root.hcl": provider, "live/dev/terragrunt.hcl": "terraform {\n  source = \"git::git@github.com:acme/modules.git//app\"\n}\n"},
			map[string]string{"git@github.com:acme/modules.git": opened + "acme/modules.git"}, []string{"from acme/modules. Where that is public"}},
		"one that is public": {"https://github.com/acme/app",
			map[string]string{"infra/main.tf": provider + module("github.com/hashicorp/example") + module("terraform-aws-modules/vpc/aws") + module("../local")}, nil, nil},
		"one an example calls": {"https://github.com/acme/app",
			map[string]string{"infra/main.tf": provider, "examples/a/main.tf": module("github.com/acme/modules")}, nil, nil},
	} {
		root := doctorRepository(t, c.files)
		for _, args := range [][]string{{"init", "--quiet"}, {"remote", "add", "origin", c.remote}} {
			if _, err := gitOutput(root, args...); err != nil {
				t.Fatal(err)
			}
		}
		code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, githubHost, "--agent", noAgent)
		if code != 0 {
			t.Fatalf("%s: init exited %d: %s", name, code, stderr)
		}
		said := strings.Join(strings.Fields(stdout+stderr), " ")
		workflow := readFile(t, filepath.Join(root, filepath.FromSlash(initOut[githubHost])))
		if len(c.reads) == 0 && (strings.Contains(workflow, "GIT_CONFIG") || strings.Contains(said, modulesToken)) {
			t.Errorf("%s: init asks for a token:\n%s", name, said)
		}
		for _, want := range c.says {
			if !strings.Contains(said, want) {
				t.Errorf("%s: init does not say %q: %s", name, want, said)
			}
		}
		secret := "${{ secrets." + modulesToken + " }}"
		settings := planEnvOf(t, workflow)
		if strings.Count(workflow, secret) != strings.Count(settings, secret) {
			t.Errorf("%s: a step beside the plan holds the token:\n%s", name, workflow)
		}
		env := append(os.Environ(), strings.Split(strings.ReplaceAll(settings, secret, "TOKEN"), "\n")...)
		for source, want := range c.reads {
			// This names the address and asks no server.
			git := exec.Command("git", "ls-remote", "--get-url", source)
			git.Env = env
			if got, err := git.Output(); err != nil || strings.TrimSpace(string(got)) != want {
				t.Errorf("%s: Git reads %s from %s (%v), not %s", name, source, got, err, want)
			}
		}
	}
}

// planEnvOf is the environment of the workflow's plan step, a line for each
// variable.
func planEnvOf(t *testing.T, workflow string) string {
	t.Helper()
	var read struct {
		Jobs map[string]struct {
			Steps []struct {
				Name string
				Env  map[string]string
			}
		}
	}
	if err := yaml.Unmarshal([]byte(workflow), &read); err != nil {
		t.Fatal(err)
	}
	var env []string
	for _, step := range read.Jobs["plan"].Steps {
		if step.Name == "Plan" {
			for name, value := range step.Env {
				env = append(env, name+"="+value)
			}
		}
	}
	return strings.Join(env, "\n")
}
