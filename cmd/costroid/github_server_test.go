package main

import (
	"context"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	costroid "github.com/Costroid/costroid"
	"github.com/Costroid/costroid/internal/recipelint"
)

// TestGitHubServerKnowsAServerByItsRemote tells a server of a company's own from
// github.com under each name it goes by, and from the other hosts.
func TestGitHubServerKnowsAServerByItsRemote(t *testing.T) {
	for address, want := range map[string]string{
		"https://github.corp.example/acme/shop.git":      "github.corp.example",
		"https://GitHub.Corp.Example:8443/acme/shop.git": "github.corp.example",
		"git@github.corp.example:acme/shop.git":          "github.corp.example",
		"ssh://git@code.corp.example/acme/shop.git":      "code.corp.example",
		"git@github.company.com:acme/shop.git":           "github.company.com",
		"https://github.com/acme/shop.git":               "",
		"git@github.com:acme/shop.git":                   "",
		"ssh://git@ssh.github.com:443/acme/shop.git":     "",
		"git@github.com-work:acme/shop.git":              "",
		"git@work-github.com:acme/shop.git":              "",
		"org-1234@github.com:acme/shop.git":              "",
		"git@github-work:acme/shop.git":                  "",
		"https://acme.ghe.com/acme/shop.git":             "",
		"https://gitlab.example.com/acme/shop.git":       "",
		"https://bitbucket.org/acme/shop.git":            "",
		"https://dev.azure.com/acme/shop/_git/shop":      "",
		"https://acme.visualstudio.com/shop/_git/shop":   "",
		"../shop.git": "",
		"":            "",
	} {
		if got := gitHubServer(address); got != want {
			t.Errorf("%q is on %q, want %q", address, got, want)
		}
	}
	for address, want := range map[string]string{
		"https://github.corp.example:8443/acme/shop.git": "https://github.corp.example:8443/api/v3",
		"git@github.corp.example:acme/shop.git":          "https://github.corp.example/api/v3",
	} {
		if got := serverAPI(address); got != want {
			t.Errorf("%q has its API at %q, want %q", address, got, want)
		}
	}
}

// serverRepository is a repository on a server, with Terraform in infra/.
func serverRepository(t *testing.T, remote, source string) string {
	t.Helper()
	root := gitRepository(t)
	runGit(t, root, "remote", "add", "origin", remote)
	writeFile(t, filepath.Join(root, "infra", "main.tf"), source)
	return root
}

const awsBucket = "resource \"aws_s3_bucket\" \"logs\" {}\n"

// TestInitWritesTheWorkflowOfAServer runs init in a clone from a server. With no
// host and no agent named it writes the one workflow that runs there, pinned to
// the release, and names each step that is left.
func TestInitWritesTheWorkflowOfAServer(t *testing.T) {
	for name, test := range map[string]struct {
		remote string
		args   []string
	}{
		"nothing named":           {"git@github.corp.example:acme/shop.git", nil},
		"the host and no agent":   {"git@github.corp.example:acme/shop.git", []string{"github", "--agent", "none"}},
		"a name without GitHub's": {"https://code.corp.example/acme/shop.git", []string{"github"}},
	} {
		t.Run(name, func(t *testing.T) {
			root := serverRepository(t, test.remote, awsBucket)
			code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, test.args...)
			if code != 0 || stdout != "" {
				t.Fatalf("exit %d, stdout %q: %s", code, stdout, stderr)
			}
			written := readFile(t, filepath.Join(root, initOut[githubHost]))
			for _, want := range []string{"\n  COSTROID_VERSION: " + testRelease + "\n", "\n  COSTROID_COMMIT: " + testCommit + "\n", "\n  TF_DIRECTORY: infra\n", "AWS_ACCESS_KEY_ID: ${{ secrets.AWS_ACCESS_KEY_ID }}\n", "actions/upload-artifact@v3\n"} {
				if strings.Count(written, want) != 1 {
					t.Errorf("the workflow does not hold %q once", want)
				}
			}
			if strings.Contains(written, "Copy to") {
				t.Error("the header says where to copy the file")
			}
			server := gitHubServer(test.remote)
			flat := strings.Join(strings.Fields(stderr), " ")
			for _, want := range []string{
				"costroid: wrote " + initOut[githubHost] + " from recipes/" + serverRecipe + ", pinned to v" + testRelease + " at " + testCommit,
				inDirectory(serverNeeds, "infra") + serverClouds, "gh secret set AWS_ACCESS_KEY_ID gh secret set AWS_SECRET_ACCESS_KEY", "git add " + initOut[githubHost] + " costroid.yml",
				"to trust the certificate of " + server + ".", firstPlanComment, nextAfterInit,
			} {
				if !strings.Contains(flat, want) {
					t.Errorf("stderr does not say %q:\n%s", want, stderr)
				}
			}
			code, _, stderr = runInit(t, root, releaseBuild, costroid.Recipes, test.args...)
			if want := "costroid: " + initOut[githubHost] + " exists: pass --force to replace it\n"; code != exitFailure || !strings.HasPrefix(stderr, want) {
				t.Errorf("a second init: exit %d, stderr %q", code, stderr)
			}
		})
	}
}

// TestInitOnAServerReadsTheCloudAndTheDirectories writes the credential of the
// cloud the Terraform names, and every directory in the one setting.
func TestInitOnAServerReadsTheCloudAndTheDirectories(t *testing.T) {
	const remote = "https://github.corp.example/acme/shop.git"
	google := serverRepository(t, remote, "resource \"google_storage_bucket\" \"logs\" {}\n")
	azure := serverRepository(t, remote, "resource \"azurerm_storage_account\" \"logs\" {}\n")
	writeFile(t, filepath.Join(azure, "network", "main.tf"), "resource \"azurerm_nat_gateway\" \"out\" {}\n")
	for root, test := range map[string]struct{ holds, says []string }{
		google: {[]string{"          GOOGLE_CREDENTIALS: ${{ secrets.GOOGLE_CREDENTIALS }}\n", "          COSTROID_BILLING_ACCOUNT: ${{ github.repository_owner }}\n          COSTROID_GCP_API_KEY: ${{ secrets.COSTROID_GCP_API_KEY }}\n"}, []string{strings.TrimSpace(serverGoogleKey), "gh secret set COSTROID_GCP_API_KEY"}},
		azure:  {[]string{"          ARM_CLIENT_ID: ${{ secrets.ARM_CLIENT_ID }}\n          ARM_CLIENT_SECRET: ", "  TF_DIRECTORY: infra, network\n"}, []string{"in infra and network, one after another, and one comment states them all.", "gh secret set ARM_TENANT_ID"}},
	} {
		code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		written := readFile(t, filepath.Join(root, initOut[githubHost]))
		for _, want := range test.holds {
			if strings.Count(written, want) != 1 {
				t.Errorf("the workflow does not hold %q once", want)
			}
		}
		if strings.Contains(written, "secrets.AWS_") {
			t.Error("the workflow reads the credential of AWS")
		}
		flat := strings.Join(strings.Fields(stderr), " ")
		for _, want := range test.says {
			if !strings.Contains(flat, want) {
				t.Errorf("stderr does not say %q:\n%s", want, stderr)
			}
		}
	}
	for file, want := range map[string]string{"infra/main.bicep": serverOther, "live/terragrunt.hcl": serverTerragrunt} {
		root := gitRepository(t)
		runGit(t, root, "remote", "add", "origin", remote)
		writeFile(t, filepath.Join(root, filepath.FromSlash(file)), "")
		if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes); code != 0 || !strings.Contains(strings.Join(strings.Fields(stderr), " "), want) {
			t.Errorf("%s: exit %d, want %q: %s", file, code, want, stderr)
		}
	}
}

// TestInitOnAServerListsPlansPastTenOrWithEnvironments writes the list of the
// workflow for seven directories of two environments, and for twelve of none. The
// command that the workflow gives the list to reads it, and doctor finds each
// directory.
func TestInitOnAServerListsPlansPastTenOrWithEnvironments(t *testing.T) {
	const remote = "https://github.corp.example/acme/shop.git"
	environments := manyPlans(t, githubHost)
	runGit(t, environments, "remote", "set-url", "origin", remote)
	twelve := serverRepository(t, remote, awsBucket)
	for n := range 11 {
		writeFile(t, filepath.Join(twelve, "live", fmt.Sprintf("app%02d", n), "main.tf"), awsBucket)
	}
	for root, want := range map[string]struct {
		count             int
		entry, said, gone string
	}{
		environments: {14, "    - directory: web\n      environment: prod\n      workspace: prod\n      plan: -var-file=prod.tfvars\n", "and web (prod and dev). A pull request plans the ones of the list that it changes, production first and one after another: fifty at most, and as many as start in 20 minutes.", "web"},
		twelve:       {12, "    - directory: live/app03\n    - directory: live/app04\n", "and 2 more. A pull request plans the ones of the list that it changes,", "live/app03"},
	} {
		code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		written := readFile(t, filepath.Join(root, initOut[githubHost]))
		if !strings.Contains(written, want.entry) || !strings.Contains(written, "\n  TF_DIRECTORY: \"\"\n") || !strings.Contains(strings.Join(strings.Fields(stderr), " "), want.said) {
			t.Errorf("the workflow does not hold %q, or init does not say %q:\n%s\n%s", want.entry, want.said, written[:3000], stderr)
		}
		if findings := recipelint.LintBytes("costroid.yml", []byte(written)).Findings; len(findings) != 0 {
			t.Errorf("the workflow breaks the rules for one: %v", findings)
		}
		var workflow struct{ Env map[string]string }
		if err := yaml.Unmarshal([]byte(written), &workflow); err != nil {
			t.Fatal(err)
		}
		t.Chdir(root)
		variables := t.TempDir()
		done(t, "infra", "changed", "--plans", writeTemp(t, "plans.yml", workflow.Env["PLANS"]), "--files", writeTemp(t, "files", "costroid.yml"), "--workflow", "a.yml", "--most", "50", "--variables", variables)
		if made, err := os.ReadDir(variables); err != nil || len(made) != want.count {
			t.Errorf("%d plans are made of the list, want %d: %v", len(made), want.count, err)
		}
		named := func() string {
			var stdout strings.Builder
			host := serverDoctor(remote).host()
			host.client = &http.Client{Transport: refusing{}}
			doctor(context.Background(), root, releaseBuild, host, nil, &stdout, io.Discard)
			return stdout.String()
		}
		if said := named(); strings.Contains(said, "does not hold") {
			t.Errorf("doctor says of the list: %s", said)
		}
		if err := os.RemoveAll(filepath.Join(root, filepath.FromSlash(want.gone))); err != nil {
			t.Fatal(err)
		}
		if said := named(); strings.Count(said, " sets TF_DIRECTORY to "+want.gone+", which this repository does not hold") != 1 {
			t.Errorf("doctor does not say once that %s is gone: %s", want.gone, said)
		}
	}
}

// TestInitRefusesOnAServerWhatNeedsGitHubDotCom names the command that works in
// place of each flag that does not, and writes nothing.
func TestInitRefusesOnAServerWhatNeedsGitHubDotCom(t *testing.T) {
	root := serverRepository(t, "git@github.corp.example:acme/shop.git", awsBucket)
	before := tree(t, root)
	const is = "costroid: github.corp.example is a GitHub Enterprise Server, where init "
	for typed, want := range map[string]string{
		"--agent claude":                     is + "writes a workflow that runs no agent: run " + serverInitCommand + "\n",
		"github --agent claude-code-action":  is + "writes a workflow that runs no agent: run " + serverInitCommand + "\n",
		"--agent none --auth oidc":           is + "takes --out and --force, and --auth does not apply\n",
		"--existing .github/workflows/a.yml": is + "takes --out and --force, and --existing does not apply\n",
		"--pr":                               is + "takes --out and --force, and --pr does not apply\n",
	} {
		if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, strings.Fields(typed)...); code != exitUsage || !strings.HasPrefix(stderr, want) {
			t.Errorf("init %s: exit %d, want 2 and %q, stderr %q", typed, code, want, stderr)
		}
	}
	if after := tree(t, root); !maps.Equal(before, after) {
		t.Errorf("init wrote %v", after)
	}
	if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, "--ci", "jenkins"); code != 0 || !strings.Contains(stderr, jenkinsOut) {
		t.Errorf("--ci jenkins on a server: exit %d: %s", code, stderr)
	}
}

// ownServer answers as a server does under /api/v3, with a certificate that no
// public authority signed, which client trusts.
func ownServer(t *testing.T) (remote string, client *http.Client) {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/meta" || r.Header.Get("Authorization") != "" {
			t.Errorf("doctor asked for %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)
	return server.URL + "/acme/shop.git", server.Client()
}

// serverDoctor is a machine whose origin is remote and whose gh lists the
// secrets the workflow reads.
func serverDoctor(remote string) *fakeHost {
	host := ghHost("AWS_ACCESS_KEY_ID\t2026-12-01\nAWS_SECRET_ACCESS_KEY\t2026-12-01\n", "")
	host.programs = []string{"gh", "git"}
	host.outputs["git remote get-url origin"] = remote + "\n"
	host.outputs["git remote"] = "origin\n"
	return host
}

// TestDoctorReadsTheWorkflowOfAServer runs doctor after init in a clone from a
// server: with the server's certificate trusted every line is ok, and without
// it one line names the cause and the cure.
func TestDoctorReadsTheWorkflowOfAServer(t *testing.T) {
	remote, trusting := ownServer(t)
	root := serverRepository(t, strings.Replace(remote, "127.0.0.1", "github.corp.example", 1), awsBucket)
	if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes); code != 0 {
		t.Fatalf("init exited %d: %s", code, stderr)
	}
	server := strings.TrimSuffix(strings.TrimPrefix(remote, "https://"), "/acme/shop.git")
	check := func(client *http.Client) (int, string, string) {
		host := serverDoctor(remote).host()
		host.client = client
		var stdout, stderr strings.Builder
		code := doctor(context.Background(), root, releaseBuild, host, nil, &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}
	code, stdout, stderr := check(trusting)
	if code != 0 || strings.Contains(stdout, "warn: ") || strings.Contains(stdout, "fail: ") || stderr != nextAfterDoctor+"\n" {
		t.Errorf("exit %d:\n%s%s", code, stdout, stderr)
	}
	for _, want := range []string{
		"ok: " + server + " answers this machine, which trusts its certificate",
		"ok: " + initOut[githubHost] + ":" + lineNumber(t, filepath.Join(root, initOut[githubHost]), "  COSTROID_VERSION: ") + ": Costroid pinned to " + testRelease + " at the commit COSTROID_COMMIT names",
		"ok: the repository has the secret AWS_ACCESS_KEY_ID",
	} {
		if lineWith(stdout, want) == "" {
			t.Errorf("no line starts %q:\n%s", want, stdout)
		}
	}
	for _, never := range []string{"claude", "ANTHROPIC_API_KEY", "calls Costroid's action"} {
		if strings.Contains(stdout, never) {
			t.Errorf("doctor speaks of %s:\n%s", never, stdout)
		}
	}
	troubleshootingLists(t,
		"warn: no workflow in .github/workflows installs Costroid",
		"fail: <file>:<line>: Costroid/costroid/action@<ref> is on github.com, and it moves its files with an artifact action a server refuses",
		"fail: <file>:<line>: actions/upload-artifact@<ref> runs on github.com alone, and version 3 is the last a server takes",
		"warn: <file>:<line>: the job <name> asks for the runner <label>, and GitHub hosts none for a server",
		"fail: <file> is for a GitHub Enterprise Server, and github.com refuses version 3 of the artifact actions",
		"fail: this machine does not trust the certificate of <server>",
		"warn: <server> does not answer this machine: <error>",
		"costroid: not posted: "+untrustedError{server: "<server>"}.Error(),
	)
	code, stdout, _ = check(&http.Client{})
	want := "fail: this machine does not trust the certificate of " + server + ": name a file that holds your company's certificate in SSL_CERT_FILE, or add the certificate to the runner's own store, as " + serverPage + "#a-certificate-of-your-own shows"
	if code != exitRejected || lineWith(stdout, want) == "" || strings.Count(stdout, "certificate of ") != 1 {
		t.Errorf("exit %d, want 1 and %q:\n%s", code, want, stdout)
	}
}

// TestDoctorNamesWhatAServerDoesNotHave reads a workflow for github.com in a
// clone from a server, a server's workflow in a clone from github.com, and one
// changed to an artifact action a server refuses.
func TestDoctorNamesWhatAServerDoesNotHave(t *testing.T) {
	const server, dotCom = "git@github.corp.example:acme/shop.git", "git@github.com:acme/shop.git"
	path := initOut[githubHost]
	own := func(t *testing.T) string {
		root := serverRepository(t, server, awsBucket)
		if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes); code != 0 {
			t.Fatalf("init exited %d: %s", code, stderr)
		}
		return readFile(t, filepath.Join(root, path))
	}(t)
	for name, test := range map[string]struct {
		remote, workflow string
		want, never      string
	}{
		"a workflow for github.com":         {server, pinnedRecipe(t, "github-claude-code.yml", "claude"), "is on github.com, and it moves its files with an artifact action a server refuses: " + serverInitFix, "ubuntu-24.04"},
		"a server's workflow on github.com": {dotCom, own, "fail: " + path + " is for a GitHub Enterprise Server, and github.com refuses version 3 of the artifact actions: delete it, then run ", "answers this machine"},
		"a later artifact action":           {server, strings.Replace(own, "upload-artifact@v3", "upload-artifact@v7", 1), "actions/upload-artifact@v7 runs on github.com alone, and version 3 is the last a server takes: " + serverInitFix, "calls Costroid's action"},
		"a runner GitHub hosts":             {server, strings.Replace(own, "runs-on: [self-hosted, linux, x64]", "runs-on: ubuntu-24.04", 1), "the job plan asks for the runner ubuntu-24.04, and GitHub hosts none for a server: " + hostedFix, "fail: " + path},
		"no workflow":                       {server, "", "warn: no workflow in .github/workflows installs Costroid: " + serverInitFix, "ubuntu"},
		"a directory it does not hold":      {server, strings.Replace(own, "TF_DIRECTORY: infra", "TF_DIRECTORY: infra, gone", 1), "warn: " + path + " sets TF_DIRECTORY to gone, which this repository does not hold", "to infra,"},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{"infra/main.tf": awsBucket}
			if test.workflow != "" {
				files[path] = test.workflow
			}
			root := doctorRepository(t, files)
			host := serverDoctor(test.remote).host()
			host.client = &http.Client{Transport: refusing{}}
			var stdout, stderr strings.Builder
			doctor(context.Background(), root, releaseBuild, host, nil, &stdout, &stderr)
			if strings.Count(stdout.String(), test.want) != 1 || strings.Contains(stdout.String(), test.never) {
				t.Errorf("want %q once, and never %q:\n%s", test.want, test.never, stdout.String())
			}
		})
	}
}

// refusing answers no request.
type refusing struct{}

func (refusing) RoundTrip(*http.Request) (*http.Response, error) { return nil, os.ErrDeadlineExceeded }
