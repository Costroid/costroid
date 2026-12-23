package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/recipelint"
)

// inWorkspace is a configuration whose state a workspace holds: block opens the
// block that says so, and held is what else stands in it.
func inWorkspace(block, held, rest string) string {
	return "terraform {\n  " + block + " {\n" + held + "    organization = \"acme\"\n    workspaces {\n      name = \"shop\"\n    }\n  }\n}\n" + rest
}

// TestInitLetsAWorkspaceMakeThePlan runs init over repositories that read from
// HCP Terraform or a Terraform Enterprise. Where a workspace holds the state of
// every directory it makes the plans, and the job gets its token in place of
// the cloud's credential. Elsewhere the token stands beside that credential.
func TestInitLetsAWorkspaceMakeThePlan(t *testing.T) {
	const (
		aws      = "provider \"aws\" {\n}\n"
		google   = "provider \"google\" {\n}\n"
		cloud    = "cloud"
		remote   = `backend "remote"`
		awsKey   = "AWS_SECRET_ACCESS_KEY: ${{ secrets.AWS_SECRET_ACCESS_KEY }}\n"
		hcpKey   = "TF_TOKEN_app_terraform_io: ${{ secrets.TF_API_TOKEN }}\n"
		hcpHosts = "            app.terraform.io:443\n            archivist.terraform.io:443\n"
		saved    = "/plan.tfplan\n"
	)
	module := "module \"vpc\" {\n  source  = \"app.terraform.io/acme/vpc/aws\"\n  version = \"1.0.0\"\n}\n"
	for name, c := range map[string]struct {
		files       map[string]string
		wants, lack []string
		says        string
	}{
		"a cloud block": {map[string]string{"live/main.tf": inWorkspace(cloud, "", aws)},
			[]string{hcpKey, hcpHosts, "/api/v2$run/plan/json-output\"", "/plan.json\n"}, []string{awsKey, saved}, "The state is in HCP Terraform, so the workspace there makes the plan"},
		"a cloud block that states nothing": {map[string]string{"live/main.tf": "terraform {\n  cloud {}\n}\n" + aws},
			[]string{hcpKey, "/plan.json\n"}, []string{awsKey, saved}, "The state is in HCP Terraform"},
		"a remote backend": {map[string]string{"live/main.tf": inWorkspace(remote, "", aws)},
			[]string{hcpKey, hcpHosts, "/plan.json\n"}, []string{awsKey, saved}, "The state is in HCP Terraform"},
		"Google Cloud": {map[string]string{"live/main.tf": inWorkspace(cloud, "", google)},
			[]string{hcpKey, "COSTROID_GCP_API_KEY: ", "*.googleapis.com:443"}, []string{"GOOGLE_CREDENTIALS", "AWS_", saved}, "COSTROID_GCP_API_KEY opens Google's public price list"},
		"a Terraform Enterprise": {map[string]string{"live/main.tf": inWorkspace(cloud, "    hostname = \"tfe.my-shop.example\"\n", aws)},
			[]string{"TF_TOKEN_tfe_my__shop_example: ${{ secrets.TF_API_TOKEN }}\n", "            tfe.my-shop.example:443\n", "https://tfe.my-shop.example/api/v2$run/"}, []string{awsKey, saved, "terraform.io:443\n            archivist"}, "The state is in Terraform Enterprise"},
		"two directories": {map[string]string{"dev/main.tf": inWorkspace(cloud, "", aws), "prod/main.tf": inWorkspace(cloud, "", aws)},
			[]string{hcpKey, "/plan.json\n          infrastructure-project: ", "        directory:\n          - dev\n          - prod\n"}, []string{awsKey, saved}, "in dev and prod, each in a job of its own"},
		"OpenTofu": {map[string]string{"live/main.tofu": inWorkspace(cloud, "    hostname = \"app.terraform.io\"\n", aws)},
			[]string{hcpKey, hcpHosts, "          tofu plan -input=false -lock=false -no-color | tee plan.log\n"}, []string{awsKey, saved, "terraform plan"}, "The state is in HCP Terraform"},
		"one directory of two": {map[string]string{"dev/main.tf": aws, "prod/main.tf": inWorkspace(cloud, "", aws)},
			[]string{hcpKey, hcpHosts, awsKey, saved}, []string{"json-output"}, "TF_API_TOKEN holds a token for HCP Terraform, which the Terraform reads from too."},
		"a private module": {map[string]string{"live/main.tf": aws + module},
			[]string{hcpKey, hcpHosts, awsKey, saved}, []string{"json-output"}, "TF_API_TOKEN holds a token for HCP Terraform"},
		"two hosts": {map[string]string{"live/main.tf": inWorkspace(cloud, "    hostname = \"tfe.example.com\"\n", aws+module)},
			[]string{awsKey, saved}, []string{"TF_TOKEN", "app.terraform.io"}, "The plan step runs terraform in live/"},
		"a host no workflow can name": {map[string]string{"live/main.tf": inWorkspace(cloud, "    hostname = \"${{ secrets.X }}.example.com\"\n", aws)},
			[]string{awsKey, saved}, []string{"TF_TOKEN", "secrets.X"}, "The plan step runs terraform in live/"},
		"a block in a comment": {map[string]string{"live/main.tf": "/*\n" + inWorkspace(cloud, "", "") + "*/\n" + aws},
			[]string{awsKey, saved}, []string{"TF_TOKEN"}, "The plan step runs terraform in live/"},
		"another backend": {map[string]string{"live/main.tf": "terraform {\n  backend \"s3\" {\n    bucket = \"state\"\n  }\n}\n" + aws},
			[]string{awsKey, saved}, []string{"TF_TOKEN"}, "The plan step runs terraform in live/"},
	} {
		workflow, said := initPlanWorkflow(t, c.files)
		for _, want := range c.wants {
			if strings.Count(string(workflow), want) != 1 {
				t.Errorf("%s: the workflow does not hold %q once:\n%s", name, want, workflow)
			}
		}
		for _, lack := range c.lack {
			if strings.Contains(string(workflow), lack) {
				t.Errorf("%s: the workflow holds %q", name, lack)
			}
		}
		if !strings.Contains(said, c.says) || strings.Contains(said, "gh secret set TF_API_TOKEN") != strings.Contains(string(workflow), "TF_TOKEN_") {
			t.Errorf("%s: init says %s", name, said)
		}
		report := recipelint.LintBytes("costroid.yml", workflow)
		if notes := slices.DeleteFunc(report.Notes, func(f recipelint.Finding) bool { return f.Rule != recipelint.RulePlanHosts }); len(report.Findings)+len(notes) != 0 {
			t.Errorf("%s: %v %v", name, report.Findings, notes)
		}
	}
}

// TestTheJobPlansWhereItSignsInToTheCloud runs init with --auth oidc over a
// configuration whose state a workspace holds. The job then makes the plan, and
// init says what the workspace must be set to.
func TestTheJobPlansWhereItSignsInToTheCloud(t *testing.T) {
	workflow, said := oidcWorkflow(t, githubHost, "live/main.tf", inWorkspace("cloud", "", "provider \"aws\" {\n}\n"))
	step, _ := planStep(t, workflow, "Plan")
	for _, want := range []string{"AWS_ROLE_ARN: ${{ vars.AWS_ROLE_ARN }}\n", "TF_TOKEN_app_terraform_io: ${{ secrets.TF_API_TOKEN }}\n", "-out=plan.tfplan\n"} {
		if !strings.Contains(step, want) {
			t.Errorf("the plan step does not hold %q:\n%s", want, step)
		}
	}
	if !strings.Contains(said, "set its execution mode to Local, so that the plan runs in the job.") {
		t.Errorf("init says %s", said)
	}
}

// TestThePlanStepReadsTheWorkspacesPlan runs the plan step with stand-ins for
// terraform and curl. It reads the plan of the run the log names first, since
// what a plan prints can hold an address too, and leaves no plan where there is
// none to read.
func TestThePlanStepReadsTheWorkspacesPlan(t *testing.T) {
	workflow, _ := initPlanWorkflow(t, map[string]string{"main.tf": inWorkspace("cloud", "", "")})
	_, script := planStep(t, string(workflow), "Plan")
	const (
		terraform = "#!/bin/sh\n[ \"$1\" = plan ] || exit 0\nprintf '%s\\n' \"$LOG\"\nexit \"${PLAN_EXIT:-0}\"\n"
		curl      = `#!/bin/bash
[ -z "$REFUSED" ] || { echo "curl: (22) The requested URL returned error: 404" >&2; exit 22; }
printf '%s\n' "$*" >asked
while [ "$1" != --output ]; do shift; done
echo '{}' >"$2"
`
		page = "https://app.terraform.io/app/acme/shop/runs/"
	)
	for name, c := range map[string]struct {
		env    []string
		passes bool
		prints string
	}{
		"a run":                 {[]string{"LOG=To view this run in a browser, visit:\n" + page + "run-First1\n\n+ url = \"" + page + "run-Other2\""}, true, "run-First1"},
		"a plan in the job":     {[]string{"LOG=Plan: 1 to add, 0 to change, 0 to destroy."}, false, "::error::The log names no run of HCP Terraform: "},
		"a plan that fails":     {[]string{"LOG=" + page + "run-First1", "PLAN_EXIT=1"}, false, "run-First1"},
		"a token with no admin": {[]string{"LOG=" + page + "run-First1", "REFUSED=1"}, false, "error: 404"},
	} {
		bin, work := t.TempDir(), t.TempDir()
		for program, text := range map[string]string{"terraform": terraform, "curl": curl} {
			if err := os.WriteFile(filepath.Join(bin, program), []byte(text), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		command := exec.Command("bash", "-e", "-c", script)
		command.Dir = work
		command.Env = append(c.env, "PATH="+bin+":"+os.Getenv("PATH"), "TF_TOKEN_app_terraform_io=team.token")
		printed, err := command.CombinedOutput()
		if (err == nil) != c.passes || !strings.Contains(string(printed), c.prints) || strings.Contains(string(printed), "team.token") {
			t.Errorf("%s: %v\n%s", name, err, printed)
		}
		if _, err := os.Stat(filepath.Join(work, "plan.json")); (err == nil) != c.passes {
			t.Errorf("%s: the plan's file: %v", name, err)
		}
		if !c.passes {
			continue
		}
		if asked := readFile(t, filepath.Join(work, "asked")); !strings.Contains(asked, "Authorization: Bearer team.token https://app.terraform.io/api/v2/runs/run-First1/plan/json-output ") {
			t.Errorf("%s: curl was asked %s", name, asked)
		}
	}
}
