package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
	"github.com/Costroid/costroid/internal/docstest"
	"github.com/Costroid/costroid/internal/recipelint"
)

// initStack runs init with no agent in a repository of the files, and answers
// the file it wrote for the host and what it said, on one line.
func initStack(t *testing.T, host string, files map[string]string) (written, said string) {
	t.Helper()
	root := t.TempDir()
	for file, text := range files {
		writeFile(t, filepath.Join(root, filepath.FromSlash(file)), text)
	}
	const out = "ci/costroid.yml"
	code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, host, "--agent", noAgent, "--out", out)
	if code != 0 {
		t.Fatalf("%s: init exits %d: %s", host, code, stderr)
	}
	return readFile(t, filepath.Join(root, filepath.FromSlash(out))), strings.Join(strings.Fields(stdout+stderr), " ")
}

const (
	plainTemplate = "AWSTemplateFormatVersion: '2010-09-09'\n"
	samTemplate   = plainTemplate + "Transform: AWS::Serverless-2016-10-31\n"
)

// TestInitNamesTheStackARepositoryDeploys holds the settings init writes to the
// templates of a repository and to the settings SAM keeps, on every host, and
// what it says to what is left to set.
func TestInitNamesTheStackARepositoryDeploys(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		sets  []string
		says  []string
	}{
		"one template": {
			map[string]string{"infra/shop.yaml": plainTemplate},
			[]string{"TEMPLATE_FILE: infra/shop.yaml", "STACK_NAME: my-stack", "AWS_REGION: us-east-1", `TEMPLATE_BUCKET: ""`},
			[]string{"prices the stack of infra/shop.yaml. Set STACK_NAME and AWS_REGION in it to your own. The two secrets"},
		},
		"several, and the longest": {
			map[string]string{"a.yaml": plainTemplate, "b.yaml": samTemplate + "# longer\n", "c.yaml": plainTemplate, "cdk.out/d.json": plainTemplate + samTemplate + samTemplate},
			[]string{"TEMPLATE_FILE: b.yaml"},
			[]string{"holds a SAM app and no Terraform, so the workflow prices the stack of b.yaml. Set STACK_NAME, AWS_REGION and TEMPLATE_BUCKET in it to your own. TEMPLATE_BUCKET names a bucket", "init found 2 other templates, a.yaml and c.yaml, and the workflow does not price them. To price one too, name its stack in STACK_NAME after the first, as jobs=a.yaml."},
		},
		"SAM's settings": {
			map[string]string{"api/template.yaml": samTemplate, "other.yaml": plainTemplate + strings.Repeat("# longer\n", 20), "api/samconfig.toml": `version = 0.1
[default.deploy.parameters]
stack_name = "shop-api"
s3_bucket = "shop-builds" # ours
region = "eu-west-1"
capabilities = "CAPABILITY_IAM"
[staging.deploy.parameters]
stack_name = "shop-api-staging"
`},
			[]string{"TEMPLATE_FILE: api/template.yaml", "STACK_NAME: shop-api", "AWS_REGION: eu-west-1", "TEMPLATE_BUCKET: shop-builds"},
			[]string{"prices the stack of api/template.yaml. Its settings come from samconfig.toml: compare them with your own. The two secrets", "init found another template, other.yaml, and the workflow does not price it. To price it too, name its stack in STACK_NAME after the first, as jobs=other.yaml."},
		},
		"SAM's settings of two environments": {
			map[string]string{"template.yaml": samTemplate, "samconfig.toml": `[prod.deploy.parameters]
stack_name = "shop-prod"
region = "eu-west-1"
s3_bucket = "prod-builds"
["default".global.parameters]
stack_name = "shop"
[default.deploy.parameters]
region = "eu-central-1"
`},
			[]string{"STACK_NAME: shop", "AWS_REGION: eu-central-1", `TEMPLATE_BUCKET: ""`},
			[]string{"Set TEMPLATE_BUCKET in it to your own."},
		},
		"SAM's settings with no default": {
			map[string]string{"template.yaml": samTemplate, "samconfig.toml": "[test.deploy.parameters]\nregion = \"eu-west-1\"\n[prod.deploy.parameters]\nstack_name = \"shop-prod\"\n"},
			[]string{"STACK_NAME: my-stack", "AWS_REGION: eu-west-1"},
			nil,
		},
		"a name YAML would read otherwise": {
			map[string]string{"my stack.yaml": plainTemplate, "samconfig.toml": "stack_name = \"a: b\"\n"},
			[]string{"TEMPLATE_FILE: template.yaml", "STACK_NAME: my-stack"},
			[]string{"Set TEMPLATE_FILE, STACK_NAME and AWS_REGION in it to your own."},
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, host := range []string{githubHost, gitlabHost, azureHost} {
				written, said := initStack(t, host, c.files)
				for _, line := range c.sets {
					if !strings.Contains(written, " "+line+"\n") {
						t.Errorf("%s: the file does not hold %q", host, line)
					}
				}
				for _, sentence := range c.says {
					if host == githubHost && !strings.Contains(said, sentence) {
						t.Errorf("init does not say %q:\n%s", sentence, said)
					}
				}
			}
		})
	}
}

// TestInitWritesTheStepsOfACDKApp holds the workflow of a CDK app to the step
// that writes its templates, in the app's directory and with its own package
// manager, to the bucket the CDK keeps and to the stacks the code names. The
// step stands before the one that holds the credential.
func TestInitWritesTheStepsOfACDKApp(t *testing.T) {
	const app = "const app = new cdk.App();\n// new ShopStack(app, 'Old', {});\nnew ShopStack(app, 'Shop', {});\nnew cdk.Stack(\n  app, \"Shop-Data\");\n"
	for name, c := range map[string]struct {
		files  map[string]string
		holds  []string
		says   []string
		absent string
	}{
		"npm, at the root": {
			map[string]string{"cdk.json": "{}", "package-lock.json": "{}", "bin/shop.ts": app, "test/shop.yaml": plainTemplate},
			[]string{
				"  # The stack, by the name npx cdk list gives it. For several, list them with a\n  # space between.\n  STACK_NAME: Shop Shop-Data\n  AWS_REGION: us-east-1\n\n",
				"            registry.npmjs.org:443\n            *.amazonaws.com:443\n",
				"          npm ci\n          xargs npx cdk synth --quiet --no-notices <<<\"$STACK_NAME\"\n",
				"          find cdk.out -name '*.template.json' | while read -r template; do\n",
				"            # One stack leaves", "              found=$(find cdk.out -name manifest.json ", "              TEMPLATE_BUCKET=cdk-hnb659fds-assets-$account-$AWS_REGION\n",
			},
			[]string{"holds a CDK app and no Terraform, so the workflow prices the stacks of it. The step Synthesize builds the app of the repository's root. Set AWS_REGION in it to your own.", "init found 2 stacks in the app, and STACK_NAME lists them: Shop and Shop-Data. Take out those you do not deploy."},
			"working-directory",
		},
		"yarn, above the app": {
			map[string]string{"yarn.lock": "", "packages/infra/cdk.json": `{"context": {"@aws-cdk/core:bootstrapQualifier": "shop01"}}`, "packages/infra/package.json": "{}"},
			[]string{
				"  STACK_NAME: my-stack\n", "            registry.npmjs.org:443\n            registry.yarnpkg.com:443\n",
				"        working-directory: packages/infra\n        run: |\n          (cd ../.. && yarn install --frozen-lockfile)\n          xargs npx cdk synth ",
				"              found=$(find packages/infra/cdk.out -name manifest.json ", "              TEMPLATE_BUCKET=cdk-shop01-assets-$account-$AWS_REGION\n",
			},
			[]string{"builds the app of packages/infra. Set STACK_NAME and AWS_REGION in it to your own."},
			"hnb659fds",
		},
		"Python": {
			map[string]string{"cdk.json": `{"context": {"@aws-cdk/core:bootstrapQualifier": "a$(id)"}}`, "requirements.txt": "aws-cdk-lib\n", "app.py": "app = cdk.App()\nShopStack(app, \"shop\")\n"},
			[]string{"  STACK_NAME: shop\n", "            files.pythonhosted.org:443\n", "          pip install --requirement requirements.txt\n          xargs npx --yes aws-cdk@2 synth ", "cdk-hnb659fds-assets-"},
			nil,
			"$(id)",
		},
		"Python, with the CDK's command in a package.json": {
			map[string]string{"cdk.json": `{"app": "python3 app.py"}`, "requirements.txt": "aws-cdk-lib\n", "package.json": "{}", "package-lock.json": "{}"},
			[]string{"            registry.npmjs.org:443\n            pypi.org:443\n", "          pip install --requirement requirements.txt\n          npm ci\n          xargs npx cdk synth "},
			nil,
			"npx --yes",
		},
		"Python, with no list of its packages": {
			map[string]string{"cdk.json": `{"app": "poetry run python app.py"}`, "poetry.lock": ""},
			[]string{"        run: |\n          xargs npx --yes aws-cdk@2 synth "},
			[]string{"init found no requirements.txt or package.json of the app, so the step Synthesize does not install its packages. Add the command that does, and the hosts it reaches to allowed-endpoints."},
			"npm install",
		},
		"no lock file": {
			map[string]string{"infra/cdk.json": "not JSON", "package.json": "{}"},
			[]string{"          (cd .. && npm install)\n          xargs npx cdk synth "},
			nil,
			"npm ci",
		},
		"several apps": {
			map[string]string{"api/examples/cdk.json": "{}", "cdk.json": "{}", "package-lock.json": "{}", "web/cdk.json": "{}"},
			[]string{"              found=$(find cdk.out -name manifest.json "},
			[]string{"builds the app of the repository's root.", "init found 2 other CDK apps, web and api/examples, and the workflow does not price them."},
			"working-directory",
		},
	} {
		written, said := initStack(t, githubHost, c.files)
		for _, part := range c.holds {
			if strings.Count(written, part) != 1 {
				t.Errorf("%s: the workflow holds %d times\n%s", name, strings.Count(written, part), part)
			}
		}
		for _, sentence := range c.says {
			if !strings.Contains(said, sentence) {
				t.Errorf("%s: init does not say %q:\n%s", name, sentence, said)
			}
		}
		for _, never := range []string{c.absent, "TEMPLATE_FILE", `TEMPLATE_BUCKET: ""`} {
			if strings.Contains(written, never) {
				t.Errorf("%s: the workflow holds %q", name, never)
			}
		}
		if at, held := strings.Index(written, "- name: Synthesize\n"), strings.Index(written, "secrets.AWS_ACCESS_KEY_ID"); at < 0 || at > held {
			t.Errorf("%s: the step that writes the template stands at %d, and the credential at %d", name, at, held)
		}
		if findings := recipelint.LintBytes("costroid.yml", []byte(written)).Findings; len(findings) != 0 {
			t.Errorf("%s: %v", name, findings)
		}
	}
}

// TestTheGuideShowsTheStepInitWritesForTheCDK holds the step of the guide to
// that of a workflow init writes.
func TestTheGuideShowsTheStepInitWritesForTheCDK(t *testing.T) {
	written, _ := initStack(t, githubHost, map[string]string{"cdk.json": "{}", "package-lock.json": "{}"})
	if step := docstest.At(t, repositoryRoot, docstest.Place{Page: "docs/infrastructure.md", Heading: "The CDK", Language: "yaml"})[0]; !strings.Contains(written, step+"\n") {
		t.Errorf("the guide shows\n%s", step)
	}
}

// TestInitListsTenStacksOfALargeApp holds the list to as many stacks as init
// ever plans, and what it says to how many there are.
func TestInitListsTenStacksOfALargeApp(t *testing.T) {
	var app strings.Builder
	for i := range maxPlanJobs + 2 {
		fmt.Fprintf(&app, "new ShopStack(app, 'S%d');\n", i)
	}
	written, said := initStack(t, githubHost, map[string]string{"cdk.json": "{}", "bin/shop.ts": app.String()})
	if !strings.Contains(written, "  STACK_NAME: S0 S1 S2 S3 S4 S5 S6 S7 S8 S9\n") || !strings.Contains(said, "init found 12 stacks in the app, S0, S1, S2, S3, S4, S5, S6, S7, S8, S9 and 2 more, and STACK_NAME lists the first 10. Keep those you deploy.") {
		t.Errorf("init says %q", said)
	}
}

// TestTheChangeSetStepOfACDKAppGoesWhereTheCDKSays runs the step init writes
// for a CDK app against a stand-in for aws. The template, the name AWS knows a
// stack by and its Region come from what the CDK wrote, in a directory of its
// own for each stage. A stack of another account gets no change set, nor does
// one the app does not have, and the others are read.
func TestTheChangeSetStepOfACDKAppGoesWhereTheCDKSays(t *testing.T) {
	written, _ := initStack(t, githubHost, map[string]string{"cdk.json": "{}", "package-lock.json": "{}"})
	_, script := planStep(t, written, "Change set")
	const aws = `#!/bin/sh
printf '%s %s\n' "$AWS_REGION" "$*" >>"$RUNNER_TEMP/asked"
case "$*" in *get-caller-identity*) echo 111122223333 ;; *" deploy "*) echo 'No changes to deploy' ;; esac
`
	bin, temp, checkout := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "aws"), []byte(aws), 0o755); err != nil {
		t.Fatal(err)
	}
	const stack = `{"type": "aws:cloudformation:stack", "environment": "aws://%s", "displayName": %q, "properties": {"templateFile": "%s.template.json"%s}}`
	writeFile(t, filepath.Join(checkout, "cdk.out", "manifest.json"), fmt.Sprintf(`{"artifacts": {
"assembly-Prod": {"type": "cdk:cloud-assembly", "properties": {"directoryName": "assembly-Prod"}},
"Network.assets": {"type": "cdk:asset-manifest", "properties": {"file": "Network.assets.json"}},
"Network": `+stack+`, "Edge": `+stack+`, "Other": `+stack+`,
"Jobs": {"type": "aws:cloudformation:stack", "environment": "aws://unknown-account/eu-north-1", "properties": {"templateFile": "Jobs.template.json"}}}}`,
		"unknown-account/unknown-region", "Network", "Network", "",
		"111122223333/us-east-1", "Edge", "Edge", `, "stackName": "shop-edge"`,
		"444455556666/us-east-1", "Other", "Other", ""))
	writeFile(t, filepath.Join(checkout, "cdk.out", "assembly-Prod", "manifest.json"), fmt.Sprintf(`{"artifacts": {"ProdNetwork5D2C": `+stack+`}}`,
		"111122223333/eu-west-3", "Prod/Network", "ProdNetwork5D2C", `, "stackName": "Prod-Network"`))
	command := exec.Command("bash", "-e", "-c", script)
	command.Dir = checkout
	command.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "RUNNER_TEMP=" + temp, "STACK_NAME=Network Edge Other Jobs Prod/Network Gone", "AWS_REGION=eu-west-1"}
	printed, err := command.CombinedOutput()
	if err == nil || !strings.Contains(string(printed), "::error::Other is for another AWS account than the one the key is of.") || !strings.Contains(string(printed), "::error::The app has no stack named Gone.") || strings.Contains(string(printed), "111122223333") || strings.Contains(string(printed), "444455556666") {
		t.Errorf("the step ends with %v:\n%s", err, printed)
	}
	asked := readFile(t, filepath.Join(temp, "asked"))
	for stack, of := range map[string][2]string{"Network": {"eu-west-1", "Network"}, "shop-edge": {"us-east-1", "Edge"}, "Jobs": {"eu-north-1", "Jobs"}, "Prod-Network": {"eu-west-3", "assembly-Prod/ProdNetwork5D2C"}} {
		region := of[0]
		if want := region + " cloudformation package --template-file cdk.out/" + of[1] + ".template.json "; !strings.Contains(asked, want) {
			t.Errorf("aws was not asked with %q:\n%s", want, asked)
		}
		if want := region + " cloudformation deploy --no-execute-changeset --no-fail-on-empty-changeset --s3-bucket cdk-hnb659fds-assets-111122223333-" + region + " --s3-prefix costroid --stack-name " + stack + " "; !strings.Contains(asked, want) {
			t.Errorf("aws was not asked with %q:\n%s", want, asked)
		}
	}
	if strings.Contains(asked, "--stack-name Other") {
		t.Errorf("the stack of another account is asked for:\n%s", asked)
	}
	if refused := readFile(t, filepath.Join(temp, "change-set", "stacks.json")); refused != `[{"Name":"Other","Result":"failed"},{"Name":"Gone","Result":"failed"}]`+"\n" {
		t.Errorf("the step names %s", refused)
	}
	for _, name := range []string{"Edge", "Prod/Network"} {
		if _, err := os.Stat(filepath.Join(temp, "change-set", name, "plan.json")); err != nil {
			t.Error(err)
		}
	}
}
