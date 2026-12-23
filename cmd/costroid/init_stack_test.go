package main

import (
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
			[]string{"holds a SAM app and no Terraform, so the workflow prices the stack of b.yaml. Set STACK_NAME, AWS_REGION and TEMPLATE_BUCKET in it to your own. TEMPLATE_BUCKET names a bucket", "init found 2 other templates, a.yaml and c.yaml, and the workflow does not price them."},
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
			[]string{"prices the stack of api/template.yaml. Its settings come from samconfig.toml: compare them with your own. The two secrets", "init found another template, other.yaml, and the workflow does not price it."},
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
	const app = "const app = new cdk.App();\nnew ShopStack(app, 'Shop', {});\nnew cdk.Stack(\n  app, \"Shop-Data\");\n"
	for name, c := range map[string]struct {
		files  map[string]string
		holds  []string
		says   []string
		absent string
	}{
		"npm, at the root": {
			map[string]string{"cdk.json": "{}", "package-lock.json": "{}", "bin/shop.ts": app, "test/shop.yaml": plainTemplate},
			[]string{
				"  # The stack, by the name npx cdk list gives it.\n  STACK_NAME: Shop\n  AWS_REGION: us-east-1\n\n",
				"            registry.npmjs.org:443\n            *.amazonaws.com:443\n",
				"          npm ci\n          npx cdk synth --quiet --no-notices \"$STACK_NAME\"\n",
				"          template=cdk.out/$STACK_NAME.template.json\n", "          TEMPLATE_BUCKET=cdk-hnb659fds-assets-$account-$AWS_REGION\n",
			},
			[]string{"holds a CDK app and no Terraform, so the workflow prices a stack of it. The step Synthesize builds the app of the repository's root. Set AWS_REGION in it to your own.", "init found 2 stacks in the app, Shop and Shop-Data, and STACK_NAME is the first."},
			"working-directory",
		},
		"yarn, above the app": {
			map[string]string{"yarn.lock": "", "packages/infra/cdk.json": `{"context": {"@aws-cdk/core:bootstrapQualifier": "shop01"}}`, "packages/infra/package.json": "{}"},
			[]string{
				"  STACK_NAME: my-stack\n", "            registry.npmjs.org:443\n            registry.yarnpkg.com:443\n",
				"        working-directory: packages/infra\n        run: |\n          (cd ../.. && yarn install --frozen-lockfile)\n          npx cdk synth ",
				"          template=packages/infra/cdk.out/$STACK_NAME.template.json\n", "          TEMPLATE_BUCKET=cdk-shop01-assets-$account-$AWS_REGION\n",
			},
			[]string{"builds the app of packages/infra. Set STACK_NAME and AWS_REGION in it to your own."},
			"hnb659fds",
		},
		"Python": {
			map[string]string{"cdk.json": `{"context": {"@aws-cdk/core:bootstrapQualifier": "a$(id)"}}`, "requirements.txt": "aws-cdk-lib\n", "app.py": "app = cdk.App()\nShopStack(app, \"shop\")\n"},
			[]string{"  STACK_NAME: shop\n", "            files.pythonhosted.org:443\n", "          pip install --requirement requirements.txt\n          npx --yes aws-cdk@2 synth ", "cdk-hnb659fds-assets-"},
			nil,
			"$(id)",
		},
		"no lock file": {
			map[string]string{"cdk.json": "not JSON"},
			[]string{"          npm install\n          npx cdk synth "},
			nil,
			"npm ci",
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

// TestTheGuideShowsTheStepsInitWritesForTheCDK holds the step and the lines of
// the guide to those of a workflow init writes.
func TestTheGuideShowsTheStepsInitWritesForTheCDK(t *testing.T) {
	written, _ := initStack(t, githubHost, map[string]string{"cdk.json": "{}", "package-lock.json": "{}"})
	at := func(language string) string {
		return docstest.At(t, repositoryRoot, docstest.Place{Page: "docs/infrastructure.md", Heading: "The CDK", Language: language})[0]
	}
	if step := at("yaml"); !strings.Contains(written, step+"\n") {
		t.Errorf("the guide shows\n%s", step)
	}
	if script := "          " + strings.ReplaceAll(at("sh"), "\n", "\n          "); !strings.Contains(written, script+"\n") {
		t.Errorf("the guide shows\n%s", script)
	}
}
