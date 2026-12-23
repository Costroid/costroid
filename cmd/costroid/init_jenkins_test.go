package main

import (
	"bytes"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
)

// TestInitWritesAJenkinsfile runs init --ci jenkins in a repository of each
// host. What it writes is the shipped pipeline pinned to the release, without
// the sentence on where to copy it. It names each step that is left, and runs
// none.
func TestInitWritesAJenkinsfile(t *testing.T) {
	shipped := string(shippedRecipe(t, jenkinsRecipe))
	for name, test := range map[string]struct {
		remote string
		args   []string
	}{
		"GitHub":               {"https://github.com/example/shop.git", nil},
		"GitLab, and --agent":  {"https://gitlab.com/example/shop.git", []string{"--agent", noAgent}},
		"Azure Repos":          {"https://dev.azure.com/example/shop/_git/shop", nil},
		"a server of a team's": {"https://git.example.com/shop.git", nil},
	} {
		t.Run(name, func(t *testing.T) {
			root := gitRepository(t)
			runGit(t, root, "remote", "add", "origin", test.remote)
			writeFile(t, filepath.Join(root, "Jenkinsfile"), "pipeline {}\n")
			writeFile(t, filepath.Join(root, "infra", "main.tf"), "")
			code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, append([]string{"--ci", "jenkins"}, test.args...)...)
			if code != 0 || stdout != "" {
				t.Fatalf("exit %d, stdout %q: %s", code, stdout, stderr)
			}
			written := readFile(t, filepath.Join(root, jenkinsOut))
			for _, want := range []string{"    COSTROID_VERSION = '" + testRelease + "'\n", "    COSTROID_COMMIT = '" + testCommit + "'\n"} {
				if strings.Count(written, want) != 1 {
					t.Errorf("the pipeline does not set %q once", want)
				}
			}
			if strings.Contains(written, "Copy to") || !strings.HasPrefix(written, "// Prices what a pull request changes") {
				t.Errorf("the header is not the shipped one without its copy sentence:\n%s", written[:600])
			}
			body := func(text string) string {
				_, body, _ := strings.Cut(text, "\n\n")
				return regexp.MustCompile(`(?m)^( +COSTROID_(?:VERSION|COMMIT) = ).*$`).ReplaceAllString(body, "$1")
			}
			if body(written) != body(shipped) {
				t.Error("init changed more of the pipeline than its header and its pins")
			}
			if got := readFile(t, filepath.Join(root, "Jenkinsfile")); got != "pipeline {}\n" {
				t.Errorf("init wrote over the Jenkinsfile the repository had: %q", got)
			}
			flat := strings.Join(strings.Fields(stderr), " ")
			for _, want := range []string{
				"costroid: wrote " + jenkinsOut + " from recipes/Jenkinsfile, pinned to v" + testRelease + " at " + testCommit,
				"costroid: wrote costroid.yml, with every key commented out",
				inDirectory(jenkinsNeeds, "infra"), "git add " + jenkinsOut + " costroid.yml", "with " + jenkinsOut + " as its script path", firstPlanComment, nextAfterInit,
			} {
				if !strings.Contains(flat, want) {
					t.Errorf("stderr does not say %q:\n%s", want, stderr)
				}
			}
			if strings.Contains(flat, jenkinsOnAzure) != (name == "Azure Repos") {
				t.Errorf("stderr speaks of Azure Repos for a repository elsewhere, or not for one there:\n%s", stderr)
			}
			if strings.Contains(stderr, "gh ") || strings.Contains(stderr, jenkinsOther) {
				t.Errorf("stderr names another host's step:\n%s", stderr)
			}

			code, _, stderr = runInit(t, root, releaseBuild, costroid.Recipes, "--ci", "jenkins")
			if want := "costroid: " + jenkinsOut + " exists: pass --force to replace it\n"; code != exitFailure || !strings.HasPrefix(stderr, want) {
				t.Errorf("a second init: exit %d, stderr %q", code, stderr)
			}
			if code, _, stderr = runInit(t, root, releaseBuild, costroid.Recipes, "--ci", "jenkins", "--force", "--out", "Jenkinsfile"); code != 0 || !strings.Contains(stderr, "with Jenkinsfile as its script path") || strings.Contains(stderr, "uncomment policy") {
				t.Errorf("--out: exit %d, stderr %q", code, stderr)
			}
		})
	}
}

// TestInitOnJenkinsSaysWhenThePlanIsNotTerraforms runs init --ci jenkins where
// Bicep files deploy the repository: the pipeline runs terraform.
func TestInitOnJenkinsSaysWhenThePlanIsNotTerraforms(t *testing.T) {
	root := gitRepository(t)
	writeFile(t, filepath.Join(root, "infra", "main.bicep"), "")
	t.Chdir(root)
	var said bytes.Buffer
	code := initRepository(locateRepository, releaseBuild, costroid.Recipes, testPR, []string{"--ci", "jenkins"}, &said, &said)
	if flat := strings.Join(strings.Fields(said.String()), " "); code != 0 || !strings.Contains(flat, jenkinsOther) || strings.Contains(flat, jenkinsNeeds) || !strings.Contains(flat, "create it on the host your team uses") {
		t.Errorf("exit %d, output %q", code, said.String())
	}
}

// TestInitRefusesWhatJenkinsHasNoUseFor holds --ci to the one build system init
// writes a file for, and to the flags that file has.
func TestInitRefusesWhatJenkinsHasNoUseFor(t *testing.T) {
	root := gitRepository(t)
	for typed, want := range map[string]string{
		"jenkins":                                 "jenkins is a build system and no host: run costroid init --ci jenkins",
		"--host jenkins --ci jenkins":             "jenkins is a build system and no host: run costroid init --ci jenkins",
		"--ci atlantis":                           `--ci is jenkins, not "atlantis": https://docs.costroid.com/other-build-systems says what any other build system runs`,
		"--ci jenkins --agent claude":             "--ci jenkins writes a pipeline that runs no agent, so --agent does not apply",
		"--ci jenkins --pr":                       "--ci jenkins takes --out and --force, and --pr does not apply",
		"--ci jenkins --receipts":                 "--ci jenkins takes --out and --force, and --receipts does not apply",
		"--ci jenkins --existing ci.yml":          "--ci jenkins takes --out and --force, and --existing does not apply",
		"--ci jenkins --action-ref " + testCommit: "--ci jenkins takes --out and --force, and --action-ref does not apply",
		"bitbucket --ci jenkins":                  `the host is github, gitlab or azure, not "bitbucket"`,
	} {
		code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, strings.Fields(typed)...)
		if code != exitUsage || !strings.HasPrefix(stderr, "costroid: "+want+"\n") {
			t.Errorf("init %s: exit %d, want 2 and %q, stderr %q", typed, code, want, stderr)
		}
	}
	if files := tree(t, root); len(files) != 0 {
		t.Errorf("init wrote %v", files)
	}
}

// TestDoctorReadsAJenkinsfile runs doctor after init --ci jenkins. It names what
// is still the example's, then a pin that is none, and speaks of no server it
// has not read.
func TestDoctorReadsAJenkinsfile(t *testing.T) {
	root := doctorRepository(t, map[string]string{"stacks/-a/main.tf": "", "stacks/-b/main.tf": "", "Jenkinsfile": "pipeline {}\n"})
	if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, "--ci", "jenkins"); code != 0 {
		t.Fatalf("init exited %d: %s", code, stderr)
	}
	host := ghHost("", "")
	host.programs = []string{"gh"}
	host.env = map[string]string{platformVariable: "https://app.costroid.com"}
	path := filepath.Join(root, jenkinsOut)
	left := []string{
		"warn: " + jenkinsOut + " sets TF_DIRECTORY to infra, which this repository does not hold: set it to your own path",
		"warn: " + jenkinsOut + " names no credential, so the plan reaches no cloud: name yours in withCredentials, or delete the example there where the agent has a role of its own, as " + jenkinsPage + " says",
	}
	_, stdout, stderr := runDoctor(t, root, host)
	for _, want := range left {
		if lineWith(stdout, want) == "" {
			t.Errorf("no line starts %q:\n%s", want, stdout)
		}
	}
	if strings.Count(stdout, "warn: ") != len(left) || strings.Contains(stdout, "fail: ") || strings.Contains(stderr, "Next:") {
		t.Errorf("doctor wants more than %d settings:\n%s%s", len(left), stdout, stderr)
	}

	written := readFile(t, path)
	for old, set := range map[string]string{"TF_DIRECTORY = 'infra'": "TF_DIRECTORY = 'stacks'", "// string(credentialsId: 'costroid-aws-key-id'": "string(credentialsId: 'my-key'", "COSTROID_MIRROR = ''": "COSTROID_MIRROR = 'https://mirror.example.com/costroid'"} {
		if strings.Count(written, old) != 1 {
			t.Fatalf("the pipeline holds %q %d times", old, strings.Count(written, old))
		}
		written = strings.Replace(written, old, set, 1)
	}
	writeFile(t, path, written)
	code, stdout, stderr := runDoctor(t, root, host)
	if code != 0 || strings.Contains(stdout, "warn: ") || stderr != nextAfterDoctorOnJenkins+"\n" {
		t.Errorf("exit %d once each is set:\n%s%s", code, stdout, stderr)
	}
	for _, want := range []string{
		"ok: " + jenkinsOut + ":" + lineNumber(t, path, "    COSTROID_VERSION = ") + ": Costroid pinned to " + testRelease + " at the commit COSTROID_COMMIT names",
		"ok: " + jenkinsOut + ":" + lineNumber(t, path, "    COSTROID_MIRROR = ") + " names the mirror https://mirror.example.com/costroid",
		"ok: doctor reads nothing on a Jenkins server; the pipeline needs a credential with the ID costroid-token and a Multibranch Pipeline whose script path is " + jenkinsOut + ", as " + jenkinsPage + " says",
		"ok: " + platformVariable + " is set in this shell, and the pipeline on Jenkins sends nothing to Costroid Platform, so doctor did not ask it",
	} {
		if lineWith(stdout, want) == "" {
			t.Errorf("no line starts %q:\n%s", want, stdout)
		}
	}
	for _, command := range host.ran {
		if strings.HasPrefix(command, "gh ") {
			t.Errorf("doctor ran %s", command)
		}
	}
	for _, never := range []string{"claude", "ANTHROPIC_API_KEY", ".github/workflows", "GitLab", "Azure", "lint-recipes"} {
		if strings.Contains(stdout, never) {
			t.Errorf("doctor speaks of %s:\n%s", never, stdout)
		}
	}

	writeFile(t, path, strings.Replace(written, testCommit, "main", 1))
	want := "fail: " + jenkinsOut + ":" + lineNumber(t, path, "    COSTROID_COMMIT = ") + ": COSTROID_COMMIT main is not a full commit SHA: set COSTROID_VERSION to a release and COSTROID_COMMIT to the full commit SHA its tag names, as " + jenkinsInitCommand + " writes them"
	if code, stdout, _ := runDoctor(t, root, host); code != exitRejected || lineWith(stdout, want) == "" {
		t.Errorf("exit %d, want 1 and %q:\n%s", code, want, stdout)
	}
}

// TestDoctorReadsAWorkflowBeforeAJenkinsfile leaves a repository whose workflow
// runs Costroid to the checks it had, whatever its Jenkinsfile installs.
func TestDoctorReadsAWorkflowBeforeAJenkinsfile(t *testing.T) {
	root := gitRepository(t)
	for _, args := range [][]string{{"--ci", "jenkins"}, {"github", "--agent", "claude"}} {
		if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, args...); code != 0 {
			t.Fatalf("init %v exited %d: %s", args, code, stderr)
		}
	}
	if _, stdout, _ := runDoctor(t, root, ghHost("", "")); strings.Contains(stdout, "enkins") || !strings.Contains(stdout, initOut[githubHost]) {
		t.Errorf("doctor reads the Jenkinsfile in place of the workflow:\n%s", stdout)
	}
}
