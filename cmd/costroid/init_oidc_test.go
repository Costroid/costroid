package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
	"github.com/Costroid/costroid/internal/recipelint"
)

// oidcWorkflow runs init with --auth oidc in a repository that holds one file,
// and returns the workflow or template and what init says.
func oidcWorkflow(t *testing.T, host, file, text string) (workflow, said string) {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, filepath.FromSlash(file)), text)
	code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, host, "--agent", noAgent, "--auth", oidcAuth)
	if code != 0 {
		t.Fatalf("init exited %d: %s", code, stderr)
	}
	return readFile(t, filepath.Join(root, filepath.FromSlash(initOut[host]))), strings.Join(strings.Fields(stdout+stderr), " ")
}

// planStep cuts the step that holds the credential out of a workflow's plan
// job, and returns its script without the workflow's indent.
func planStep(t *testing.T, workflow, name string) (step, script string) {
	t.Helper()
	_, step, found := strings.Cut(workflow, "      - name: "+name+"\n")
	step, _, ends := strings.Cut(step, "      - name: Estimate\n")
	_, script, runs := strings.Cut(step, "        run: |\n")
	if !found || !ends || !runs {
		t.Fatalf("the workflow has no step %s:\n%s", name, workflow)
	}
	var lines []string
	for line := range strings.Lines(script) {
		if text, ok := strings.CutPrefix(line, "          "); ok {
			lines = append(lines, text)
		}
	}
	return step, strings.Join(lines, "")
}

// TestInitSignsAPlanInWithTheJobsToken runs init with --auth oidc over what
// each recipe with no agent prices. The workflow passes the lint and names an
// identity in repository variables, in the step that plans and in no other. It
// reads no secret of a cloud, and init lists what is to be set.
func TestInitSignsAPlanInWithTheJobsToken(t *testing.T) {
	provider := func(name string) string { return "provider \"" + name + "\" {\n}\n" }
	for name, c := range map[string]struct {
		file, text, step   string
		variables, secrets []string
	}{
		"AWS":            {"infra/main.tf", provider("aws"), "Plan", []string{"AWS_ROLE_ARN", "AWS_REGION"}, nil},
		"two clouds":     {"infra/main.tf", provider("aws") + provider("google"), "Plan", []string{"AWS_ROLE_ARN", "GOOGLE_WORKLOAD_IDENTITY_PROVIDER", "AWS_REGION"}, []string{"COSTROID_GCP_API_KEY"}},
		"Azure":          {"infra/main.tf", provider("azurerm"), "Plan", []string{"ARM_CLIENT_ID", "ARM_SUBSCRIPTION_ID", "ARM_TENANT_ID"}, nil},
		"Google Cloud":   {"infra/main.tf", provider("google"), "Plan", []string{"GOOGLE_WORKLOAD_IDENTITY_PROVIDER"}, []string{"COSTROID_GCP_API_KEY"}},
		"Bicep":          {"main.bicep", "param a string\n", "What-if", []string{"AZURE_CLIENT_ID", "AZURE_TENANT_ID", "AZURE_SUBSCRIPTION_ID"}, nil},
		"CloudFormation": {"stack.yaml", "AWSTemplateFormatVersion: '2010-09-09'\n", "Change set", []string{"AWS_ROLE_ARN"}, nil},
		"the CDK":        {"cdk.json", "{}", "Change set", []string{"AWS_ROLE_ARN"}, nil},
		"Pulumi":         {"Pulumi.yaml", "name: shop\nruntime: nodejs\n", "Preview", []string{"AWS_ROLE_ARN"}, []string{"PULUMI_ACCESS_TOKEN"}},
	} {
		workflow, said := oidcWorkflow(t, githubHost, c.file, c.text)
		if got := secretNames([]byte(workflow)); !slices.Equal(got, c.secrets) {
			t.Errorf("%s: the workflow reads the secrets %v, want %v", name, got, c.secrets)
		}
		if got := signInVariables([]byte(workflow)); !slices.Equal(got, c.variables) {
			t.Errorf("%s: the workflow reads the variables %v, want %v", name, got, c.variables)
		}
		step, _ := planStep(t, workflow, c.step)
		for _, variable := range c.variables {
			if strings.Count(workflow, "vars."+variable+" ") != 1 || !strings.Contains(step, "          "+variable+": ${{ vars."+variable+" }}\n") {
				t.Errorf("%s: %s is not in the step %s alone:\n%s", name, variable, c.step, workflow)
			}
			if !strings.Contains(said, "gh variable set "+variable+" ") {
				t.Errorf("%s: init does not list %s: %s", name, variable, said)
			}
		}
		if !strings.Contains(workflow, "    permissions:\n      contents: read\n      id-token: write\n    steps:\n") {
			t.Errorf("%s: the plan job may not ask for a token", name)
		}
		if !strings.Contains(workflow, "            *.actions.githubusercontent.com:443\n") {
			t.Errorf("%s: the plan job does not reach the host that gives the token", name)
		}
		header, _ := recipeHeader([]byte(workflow))
		if held := strings.Contains(header, "secret"); held != (name == "Pulumi") {
			t.Errorf("%s: the header speaks of a secret: %t: %s", name, held, header)
		}
		if strings.Contains(said, "secrets below") || !strings.Contains(said, "stores no key of your cloud") || !strings.Contains(said, "/infrastructure#sign-in-with-no-stored-key ") {
			t.Errorf("%s: init says %s", name, said)
		}
		if findings := recipelint.LintBytes("costroid.yml", []byte(workflow)).Findings; len(findings) != 0 {
			t.Errorf("%s: %v", name, findings)
		}
	}
	azure, _ := oidcWorkflow(t, githubHost, "infra/main.tf", provider("azurerm"))
	if step, _ := planStep(t, azure, "Plan"); !strings.Contains(step, "          ARM_USE_OIDC: \"true\"\n          ARM_RESOURCE_PROVIDER_REGISTRATIONS: none\n") {
		t.Errorf("Azure's provider is not told to use the token:\n%s", step)
	}
}

// TestTheTokenSignsThePlanInAndNoFurther runs the step of each workflow that
// asks for the token itself, against stand-ins for curl and for the cloud's
// commands. The tool that plans finds the credential. Nothing the step prints
// or leaves behind holds it, and with no token the tool does not start.
func TestTheTokenSignsThePlanInAndNoFurther(t *testing.T) {
	const (
		curl = `#!/bin/sh
printf '%s\n' "$*" >>"$RUNNER_TEMP/curl"
case "$ANSWER" in refused) echo "curl: (22) 403" >&2; exit 22 ;; esac
printf '%s' "$ANSWER"
`
		tool = `#!/bin/bash
printf '%s %s\n' "$(basename "$0")" "$*" >>"$RUNNER_TEMP/asked"
if [ "$1 $2" = "sts assume-role-with-web-identity" ]; then
	printf 'KEYID\tkey/Secret+1\tsession==\n'
	exit 0
fi
printf '%s|%s|%s\n' "$AWS_ACCESS_KEY_ID" "$AWS_SECRET_ACCESS_KEY" "$AWS_SESSION_TOKEN" >"$RUNNER_TEMP/credential"
[ -z "$GOOGLE_APPLICATION_CREDENTIALS" ] || cp "$GOOGLE_APPLICATION_CREDENTIALS" "$RUNNER_TEMP/read.json"
case "$*" in *what-if*) echo '{}' ;; *" deploy "*) echo 'No changes to deploy' ;; *get-caller-identity*) echo 111122223333 ;; esac
`
		signed = "KEYID|key/Secret+1|session==\n"
	)
	for name, c := range map[string]struct {
		file, text, step, audience, asks, credential string
	}{
		"Terraform on AWS": {"infra/main.tf", "provider \"aws\" {\n}\n", "Plan", "sts.amazonaws.com", "terraform plan ", signed},
		"CloudFormation":   {"stack.yaml", "AWSTemplateFormatVersion: '2010-09-09'\n", "Change set", "sts.amazonaws.com", "aws cloudformation deploy ", signed},
		"the CDK":          {"cdk.json", "{}", "Change set", "sts.amazonaws.com", "aws cloudformation package --template-file cdk.out/shop.template.json --s3-bucket cdk-hnb659fds-assets-111122223333-eu-west-1 --s3-prefix costroid ", signed},
		"Pulumi":           {"Pulumi.yaml", "name: shop\nruntime: nodejs\n", "Preview", "sts.amazonaws.com", "pulumi preview ", signed},
		"Bicep":            {"main.bicep", "param a string\n", "What-if", "api://AzureADTokenExchange", "az login --service-principal --username client --federated-token job.token.value --tenant tenant ", "||\n"},
		"Google Cloud":     {"infra/main.tf", "provider \"google\" {\n}\n", "Plan", "", "terraform plan ", "||\n"},
	} {
		workflow, _ := oidcWorkflow(t, githubHost, c.file, c.text)
		_, script := planStep(t, workflow, c.step)
		for answer, passes := range map[string]bool{`{"count":1,"value":"job.token.value"}`: true, "refused": false, `{"message":"no"}`: false} {
			if c.audience == "" && !passes {
				// Google's library asks for the token, not the step.
				continue
			}
			bin, temp := t.TempDir(), t.TempDir()
			for program, text := range map[string]string{"curl": curl, "aws": tool, "az": tool, "terraform": tool, "pulumi": tool} {
				if err := os.WriteFile(filepath.Join(bin, program), []byte(text), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			command := exec.Command("bash", "-e", "-c", script)
			command.Dir = t.TempDir()
			writeFile(t, filepath.Join(command.Dir, "cdk.out", "manifest.json"), `{"artifacts": {"shop": {"type": "aws:cloudformation:stack", "environment": "aws://unknown-account/unknown-region", "properties": {"templateFile": "shop.template.json"}}}}`)
			command.Env = []string{
				"PATH=" + bin + ":" + os.Getenv("PATH"), "RUNNER_TEMP=" + temp, "ANSWER=" + answer,
				"STACK_NAME=shop", "AWS_REGION=eu-west-1",
				"ACTIONS_ID_TOKEN_REQUEST_URL=https://token.example/id?v=2", "ACTIONS_ID_TOKEN_REQUEST_TOKEN=may-ask",
				"AWS_ROLE_ARN=arn:aws:iam::111122223333:role/plan", "AZURE_CLIENT_ID=client", "AZURE_TENANT_ID=tenant", "AZURE_CONFIG_DIR=" + filepath.Join(temp, "azure"),
			}
			google := filepath.Join(temp, "google.json")
			if c.audience == "" {
				command.Env = append(command.Env, "GOOGLE_APPLICATION_CREDENTIALS="+google, "GOOGLE_WORKLOAD_IDENTITY_PROVIDER=projects/1/locations/global/workloadIdentityPools/costroid/providers/github")
			}
			printed, err := command.CombinedOutput()
			if (err == nil) != passes {
				t.Errorf("%s, answer %q: %v\n%s", name, answer, err, printed)
			}
			for _, secret := range []string{"job.token", "key/Secret", "session==", "may-ask"} {
				if strings.Contains(string(printed), secret) {
					t.Errorf("%s, answer %q: the step prints %s:\n%s", name, answer, secret, printed)
				}
			}
			asked, _ := os.ReadFile(filepath.Join(temp, "asked"))
			if strings.Contains(string(asked), c.asks) != passes {
				t.Errorf("%s, answer %q: the tools were asked\n%s", name, answer, asked)
			}
			if _, err := os.Stat(google); !os.IsNotExist(err) {
				t.Errorf("%s: the step leaves Google's file behind: %v", name, err)
			}
			if !passes {
				continue
			}
			if credential := readFile(t, filepath.Join(temp, "credential")); credential != c.credential {
				t.Errorf("%s: the tool finds %q, want %q", name, credential, c.credential)
			}
			if c.audience == "" {
				googleReads(t, filepath.Join(temp, "read.json"))
				continue
			}
			if want := "Authorization: bearer may-ask https://token.example/id?v=2&audience=" + c.audience + "\n"; !strings.HasSuffix(readFile(t, filepath.Join(temp, "curl")), want) {
				t.Errorf("%s: curl was not asked with %q", name, want)
			}
		}
	}
}

// googleReads holds the file Google's libraries read to where it says the
// token is, and for whom.
func googleReads(t *testing.T, file string) {
	t.Helper()
	var held struct {
		Type, Audience string
		Source         struct {
			URL     string
			Headers map[string]string
			Format  map[string]string
		} `json:"credential_source"`
	}
	if err := json.Unmarshal([]byte(readFile(t, file)), &held); err != nil {
		t.Fatal(err)
	}
	const provider = "iam.googleapis.com/projects/1/locations/global/workloadIdentityPools/costroid/providers/github"
	if held.Type != "external_account" || held.Audience != "//"+provider || held.Source.URL != "https://token.example/id?v=2&audience=https://"+provider ||
		held.Source.Headers["Authorization"] != "bearer may-ask" || held.Source.Format["subject_token_field_name"] != "value" {
		t.Errorf("Google's file reads %+v", held)
	}
}

// TestInitNamesTheTokensVariablesOnGitLab runs init with --auth oidc for the
// GitLab template, which holds the sign-in already. The template is the one init
// writes without the flag, and init names the variables that turn it on.
func TestInitNamesTheTokensVariablesOnGitLab(t *testing.T) {
	for name, c := range map[string]struct{ file, text, want, not string }{
		"AWS":            {"infra/main.tf", "provider \"aws\" {\n}\n", "Set AWS_ROLE_ARN as CI/CD variables, to an AWS role that trusts this project and can only read.", "AWS_SECRET"},
		"Azure":          {"infra/main.tf", "provider \"azurerm\" {\n}\n", "Set ARM_USE_OIDC to true, and ARM_CLIENT_ID, ARM_SUBSCRIPTION_ID and ARM_TENANT_ID as CI/CD variables, to an Azure identity", "ARM_CLIENT_SECRET"},
		"Google Cloud":   {"infra/main.tf", "provider \"google\" {\n}\n", "COSTROID_GCP_API_KEY opens Google's public price list", "GOOGLE_CREDENTIALS"},
		"Bicep":          {"main.bicep", "param a string\n", "can only read and ask for a what-if.", "AZURE_CLIENT_SECRET"},
		"CloudFormation": {"stack.yaml", "AWSTemplateFormatVersion: '2010-09-09'\n", "can make a change set and cannot execute one.", "AWS_SECRET"},
		"Pulumi":         {"Pulumi.yaml", "name: shop\nruntime: nodejs\n", "PULUMI_ACCESS_TOKEN is still a secret.", "AWS_SECRET"},
	} {
		template, said := oidcWorkflow(t, gitlabHost, c.file, c.text)
		if !strings.Contains(said, c.want) || strings.Contains(said, c.not) || !strings.Contains(said, "/gitlab-infrastructure#trust-the-jobs-id-token ") {
			t.Errorf("%s: init says %s", name, said)
		}
		root := t.TempDir()
		writeFile(t, filepath.Join(root, filepath.FromSlash(c.file)), c.text)
		if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, gitlabHost, "--agent", noAgent); code != 0 {
			t.Fatalf("init exited %d: %s", code, stderr)
		}
		if readFile(t, filepath.Join(root, filepath.FromSlash(initOut[gitlabHost]))) != template {
			t.Errorf("%s: the flag changes the template", name)
		}
	}
}

// TestInitRefusesATokenWhereNoPlanSignsIn passes --auth oidc where init writes
// no plan that could use it.
func TestInitRefusesATokenWhereNoPlanSignsIn(t *testing.T) {
	for _, c := range []struct {
		arguments []string
		want      string
	}{
		{[]string{"github", "--agent", "claude"}, "only --agent none writes a workflow that plans: pass --agent none"},
		{[]string{"gitlab", "--agent", "codex"}, "only --agent none writes a workflow that plans: pass --agent none"},
		{[]string{"azure", "--agent", "none"}, "a service connection signs the plan in and stores no key there"},
		{[]string{"--ci", "jenkins"}, "--auth does not apply"},
	} {
		root := t.TempDir()
		code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, append(c.arguments, "--auth", oidcAuth)...)
		if code != 2 || !strings.Contains(strings.Join(strings.Fields(stderr), " "), c.want) {
			t.Errorf("%v: exit %d: %s", c.arguments, code, stderr)
		}
	}
}

// TestDoctorListsTheVariablesAPlanSignsInWith runs doctor over a workflow that
// signs in with the job's token. Each variable the repository lacks is a
// warning, and a workflow that reads a key draws no such line.
func TestDoctorListsTheVariablesAPlanSignsInWith(t *testing.T) {
	workflow, _ := oidcWorkflow(t, githubHost, "infra/main.tf", "provider \"azurerm\" {\n}\n")
	root := doctorRepository(t, map[string]string{".github/workflows/costroid.yml": workflow, "infra/main.tf": "", "costroid.yml": ""})
	_, stdout, _ := runDoctor(t, root, ghHost("", "ARM_CLIENT_ID\tx\nARM_TENANT_ID\tx\n"))
	for _, want := range []string{
		"ok: the repository has the variable ARM_CLIENT_ID",
		"ok: the repository has the variable ARM_TENANT_ID",
		"warn: gh variable list names no repository variable ARM_SUBSCRIPTION_ID, so the plan cannot sign in to your cloud; ",
	} {
		if strings.Count(stdout, want) != 1 {
			t.Errorf("doctor does not say %q once:\n%s", want, stdout)
		}
	}
	keyed := doctorRepository(t, map[string]string{".github/workflows/costroid.yml": pinnedRecipe(t, initRecipes[githubHost][noAgent], noAgent), "costroid.yml": ""})
	if _, stdout, _ := runDoctor(t, keyed, ghHost("", "")); strings.Contains(stdout, "repository variable") {
		t.Errorf("doctor lists variables for a stored key:\n%s", stdout)
	}
}
