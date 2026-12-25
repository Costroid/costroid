package recipelint

import (
	"archive/zip"
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The jobs of the GitLab template that ask a cloud what a merge request
// changes, and the environment their credential is scoped to.
var planJobs = []string{"costroid:terraform", "costroid:cloudformation", "costroid:bicep", "costroid:pulumi", terragruntJob}

const (
	planEnvironment = "costroid-plan"
	terragruntJob   = "costroid:terragrunt"
	ownPlanJob      = "costroid:own"
	planNeeds       = "    - job: costroid:terraform\n      optional: true\n    - job: costroid:terragrunt\n      optional: true\n    - job: costroid:pulumi\n      optional: true\n    - job: costroid:cloudformation\n      optional: true\n    - job: costroid:bicep\n      optional: true\n    - job: costroid:kubernetes\n      optional: true\n    - job: costroid:own\n      optional: true\n"
	installLines    = "[.costroid-install, before_script]"
	// planSecret stands in for what a plan holds and no one else may read.
	planSecret = "the-database-password"
)

// cloudCredential matches every variable that pulumi, a cloud's command line or
// a provider of Terraform's signs in with, and the ID token the plan's job
// trades for a role.
var cloudCredential = regexp.MustCompile(`\b(AWS_(ACCESS_KEY_ID|SECRET_ACCESS_KEY|SESSION_TOKEN|ROLE_ARN|WEB_IDENTITY_TOKEN_FILE)|ARM_[A-Z_]+|AZURE_(CLIENT|TENANT|SUBSCRIPTION)_[A-Z_]+|GOOGLE_[A-Z_]+|PULUMI_(ACCESS_TOKEN|CONFIG_PASSPHRASE)|COSTROID_CLOUD_TOKEN)\b`)

// The credential of a team's cloud stands in the plan's job alone. It is
// scoped to one environment, so no other job may name that environment, the
// credential or the job's ID token. The plan's job names no token of the
// report's, runs on no fork's merge request, and waits for no label.
func TestGitLabCloudCredentialStandsInThePlanJobAlone(t *testing.T) {
	source, root := gitLabTemplate(t)
	named := 0
	for _, item := range entries(root) {
		name := item.key.Value
		if name == ".costroid-plan" || slices.Contains(planJobs, name) {
			named += len(cloudCredential.FindAllString(wholeText(t, item.value), -1))
			continue
		}
		if found := cloudCredential.FindString(wholeText(t, item.value)); found != "" {
			t.Errorf("%s names %s", name, found)
		}
		if !strings.HasPrefix(name, ".") && !gitLabReserved[name] && environmentName(chain(root, item.value)) == planEnvironment {
			t.Errorf("%s runs in the environment %s", name, planEnvironment)
		}
	}
	if named == 0 {
		t.Fatal("the plan's jobs name no credential, so the pattern matches nothing")
	}
	for _, name := range planJobs {
		members := chain(root, field(root, name))
		if got := environmentName(members); got != planEnvironment {
			t.Errorf("%s runs in the environment %q", name, got)
		}
		for _, member := range members {
			if strings.Contains(wholeText(t, member), gitLabNoteToken) {
				t.Errorf("%s names %s", name, gitLabNoteToken)
			}
		}
		var conditions []string
		for _, rule := range sequence(field(field(root, name), "rules")) {
			conditions = append(conditions, scalarField(rule, "if")+" "+scalarField(rule, "when"))
		}
		plan := `== "` + strings.TrimPrefix(name, "costroid:") + `"`
		if name == "costroid:terraform" {
			plan = "=~ /^terraform( kubernetes)?$/"
		}
		want := []string{
			`$CI_PIPELINE_SOURCE != "merge_request_event" never`,
			`$CI_MERGE_REQUEST_SOURCE_PROJECT_ID != $CI_MERGE_REQUEST_PROJECT_ID never`,
			`$COSTROID_AGENT == "none" && $COSTROID_PLAN ` + plan + " ",
		}
		if !slices.Equal(conditions, want) {
			t.Errorf("%s runs on %q, want %q", name, conditions, want)
		}
	}
	if !strings.Contains(source, planNeeds) {
		t.Error("ingest and the report do not wait for the plan's jobs")
	}
}

// wholeText is a node as YAML, with its keys and without its comments.
func wholeText(t *testing.T, node *yaml.Node) string {
	t.Helper()
	encoded, err := yaml.Marshal(node)
	if err != nil {
		t.Fatal(err)
	}
	return regexp.MustCompile(`(?m)^\s*#.*$`).ReplaceAllString(string(encoded), "")
}

// A plan can hold secrets, and an artifact or a cache can be read by whoever
// can read the project. The template keeps these paths and no other. What the
// jobs write runs in TestGitLabPlanJobsKeepThePlanOutOfTheCheckout.
func TestGitLabKeepsNoPlanAsAnArtifact(t *testing.T) {
	_, root := gitLabTemplate(t)
	known := []string{"costroid-rows.jsonl", "costroid-rows.run.json", "costroid-rows.infrastructure.json", "costroid-rows.opportunities.json", "costroid-rows/"}
	kept := 0
	for _, item := range entries(root) {
		artifacts := field(item.value, "artifacts")
		if item.key.Value == showPart {
			// What a job of the team's own hands to costroid:own. No person gets it.
			if len(entries(artifacts)) != 3 || scalarField(artifacts, "access") != "none" || scalarField(artifacts, "expire_in") != "1 hour" || text(field(artifacts, "paths")) != ".costroid-plans/" {
				t.Errorf("%s keeps the plan as %s", showPart, wholeText(t, artifacts))
			}
			continue
		}
		for _, entry := range entries(artifacts) {
			if !slices.Contains([]string{"when", "expire_in", "paths"}, entry.key.Value) {
				t.Errorf("%s keeps artifacts by %s", item.key.Value, entry.key.Value)
			}
		}
		for _, path := range sequence(field(artifacts, "paths")) {
			kept++
			if !slices.Contains(known, path.Value) {
				t.Errorf("%s keeps %s", item.key.Value, path.Value)
			}
		}
		if cache := field(item.value, "cache"); cache != nil && !(cache.Tag == "!reference" && text(cache) == ".costroid-plan\ncache") && text(field(cache, "paths")) != ".costroid-prices/" {
			t.Errorf("%s caches %q", item.key.Value, text(field(cache, "paths")))
		}
	}
	if kept != 12 {
		t.Errorf("read %d paths, want 12", kept)
	}
}

// planShell runs a plan job's own lines with the programs it calls replaced:
// costroid records what it was given and the plan it read, and the cloud's
// programs answer with a plan that holds planSecret.
type planShell struct {
	*shell
	checkout string
	path     string
}

func newPlanShell(t *testing.T) *planShell {
	t.Helper()
	s := &planShell{shell: newShell(t)}
	s.checkout = filepath.Join(s.root, "checkout")
	temporary := filepath.Join(s.root, "tmp")
	for _, directory := range []string{filepath.Join(s.checkout, "infra"), temporary} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// PATH leaves out each directory of this machine's that holds a program the
	// jobs look for, so its terraform is never the one that answers. The links
	// stand in for the other tools of such a directory.
	system := filepath.Join(s.root, "system")
	if err := os.Mkdir(system, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"bash", "env", "basename", "cat", "chmod", "cp", "cut", "date", "dirname", "find", "grep", "head", "ls", "mkdir", "mktemp", "mv", "realpath", "rm", "sed", "sha256sum", "sort", "stat", "tail", "touch", "unzip"} {
		found, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(found, filepath.Join(system, tool)); err != nil {
			t.Fatal(err)
		}
	}
	directories := []string{s.bin}
	for _, directory := range filepath.SplitList(os.Getenv("PATH")) {
		if !slices.ContainsFunc([]string{"terraform", "tofu", "terragrunt", "bicep"}, func(program string) bool {
			_, err := os.Stat(filepath.Join(directory, program))
			return err == nil
		}) {
			directories = append(directories, directory)
		}
	}
	s.path = strings.Join(append(directories, system), ":")
	s.stub("costroid", `printf '%s ' "$@" >> "$STUB_ROOT/argv"; echo >> "$STUB_ROOT/argv"
env >> "$STUB_ROOT/env"
case "$1 $2 $3" in
  "infra estimate --plan") cp -r "$4" "$STUB_ROOT/read.json"; exit "${STUB_ESTIMATE:-0}" ;;
  "prices build --for-plan") exit "${STUB_READABLE:-0}" ;;
esac`)
	return s
}

// job runs a plan job's before_script and script as one, as a runner does,
// with the install left out.
func (s *planShell) job(name string, env ...string) (int, string) {
	s.t.Helper()
	return s.jobAfter(name, nil, env...)
}

// jobAfter is job with a team's own lines at the end of the before_script.
func (s *planShell) jobAfter(name string, own []string, env ...string) (int, string) {
	s.t.Helper()
	_, root := gitLabTemplate(s.t)
	members := chain(root, field(root, name))
	before := sequence(field(field(root, ".costroid-plan"), "before_script"))
	if len(before) != 2 || before[0].Tag != "!reference" || text(before[0]) != ".costroid-install\nbefore_script" {
		s.t.Fatalf("the plan's jobs do not start with %s", installLines)
	}
	lines := append([]string{"fail() { echo \"costroid: $1\" >&2; exit 1; }", before[1].Value}, own...)
	for _, line := range sequence(field(members[0], "script")) {
		if line.Tag == "!reference" {
			from := sequence(line)
			for _, shared := range sequence(field(field(root, from[0].Value), from[1].Value)) {
				lines = append(lines, shared.Value)
			}
			continue
		}
		lines = append(lines, line.Value)
	}
	given := []string{"PATH=" + s.path, "STUB_ROOT=" + s.root, "TMPDIR=" + filepath.Join(s.root, "tmp"), "CI_PROJECT_DIR=" + s.checkout, "COSTROID_CLOUD_TOKEN=the-id-token"}
	for key, value := range mergeVariables(variableLayers(root, members)...) {
		if !strings.Contains(value, "$") {
			given = append(given, key+"="+value)
		}
	}
	return s.runLines(s.checkout, lines, append(given, env...)...)
}

// alone runs the script of a job that has no lines of its own before it.
func (s *planShell) alone(name string, env ...string) (int, string) {
	s.t.Helper()
	_, root := gitLabTemplate(s.t)
	job := field(root, name)
	if field(job, "before_script") != nil {
		s.t.Fatalf("%s has a before_script of its own", name)
	}
	var lines []string
	for _, line := range sequence(field(job, "script")) {
		lines = append(lines, line.Value)
	}
	given := []string{"PATH=" + s.path, "STUB_ROOT=" + s.root, "CI_PROJECT_DIR=" + s.checkout, "CI_JOB_NAME=" + name}
	return s.runLines(s.checkout, lines, append(given, env...)...)
}

func (s *planShell) recorded(name string) string {
	s.t.Helper()
	data, err := os.ReadFile(filepath.Join(s.root, name))
	if err != nil && !os.IsNotExist(err) {
		s.t.Fatal(err)
	}
	return string(data)
}

// clean fails the test when the job left the plan, or anything else, behind.
func (s *planShell) clean(output string) {
	s.t.Helper()
	left, err := os.ReadDir(filepath.Join(s.root, "tmp"))
	if err != nil {
		s.t.Fatal(err)
	}
	if len(left) > 0 {
		s.t.Errorf("the job left %v in its temporary directory", left)
	}
	if strings.Contains(output, planSecret) {
		s.t.Errorf("the log shows the plan:\n%s", output)
	}
	err = filepath.WalkDir(s.checkout, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if data, err := os.ReadFile(path); err != nil || bytes.Contains(data, []byte(planSecret)) {
			s.t.Errorf("%s holds the plan (%v)", path, err)
		}
		return nil
	})
	if err != nil {
		s.t.Fatal(err)
	}
	for _, line := range strings.Split(s.recorded("env"), "\n") {
		name, _, _ := strings.Cut(line, "=")
		if cloudCredential.MatchString(name) {
			s.t.Errorf("costroid was given %s", name)
		}
	}
}

const terraformStub = `case $1 in
  init) echo "installed the providers"; ;;
  plan) echo "password = ` + planSecret + `"; env > "$STUB_ROOT/signed-in"
    [ -z "${AWS_WEB_IDENTITY_TOKEN_FILE:-}" ] || cp "$AWS_WEB_IDENTITY_TOKEN_FILE" "$STUB_ROOT/token"
    [ -z "${GOOGLE_APPLICATION_CREDENTIALS:-}" ] || cp "$GOOGLE_APPLICATION_CREDENTIALS" "$STUB_ROOT/google.json"
    [ -z "${STUB_PLAN:-}" ] || { echo "Error: no credential" >&2; exit "$STUB_PLAN"; }
    for argument; do case $argument in -out=*) echo saved > "${argument#-out=}" ;; esac; done ;;
  show) echo '{"password": "` + planSecret + `"}'; exit "${STUB_SHOW:-0}" ;;
esac`

const awsStub = `echo "$*" >> "$STUB_ROOT/calls"
case $2 in
  deploy) [ -z "${STUB_PLAN:-}" ] || { echo "the template is refused" >&2; exit "$STUB_PLAN"; }
    if [ -n "${STUB_UNCHANGED:-}" ]; then echo "No changes to deploy. Stack my-stack is up to date"
    else echo "aws cloudformation describe-change-set --change-set-name arn:aws:cloudformation:us-east-1:111122223333:changeSet/one/two"; fi ;;
  describe-change-set) echo '{"Changes": ["` + planSecret + `"]}'; exit "${STUB_SHOW:-0}" ;;
  get-template) echo '{"TemplateBody": {}}' ;;
esac`

const azStub = `echo "$*" >> "$STUB_ROOT/calls"
case $1 in
  login) echo "$AZURE_CONFIG_DIR" > "$STUB_ROOT/config" ;;
  deployment) [ -z "${STUB_PLAN:-}" ] || exit "$STUB_PLAN"; echo '{"changes": ["` + planSecret + `"]}' ;;
esac`

// pulumiStub ends a preview that fails as Pulumi does: with what the program
// said in the answer, which the log may not show.
const pulumiStub = `echo "$PWD $*" >> "$STUB_ROOT/calls"
case $1 in
  preview) echo '{"steps": ["` + planSecret + `"]}'; exit "${STUB_PLAN:-0}" ;;
esac`

const bicepStub = `for argument; do case $last in --outfile) echo '{}' > "$argument" ;; esac; last=$argument; done`

func (s *planShell) stubClouds() {
	s.t.Helper()
	s.stub("terraform", terraformStub)
	s.stub("aws", awsStub)
	s.stub("az", azStub)
	s.stub("bicep", bicepStub)
	s.stub("pulumi", pulumiStub)
}

// Each plan job prices what its cloud answered in the job itself. The answer
// never reaches the checkout, where an artifact could take it, or the log, and
// it is deleted however the job ends. Costroid starts with no credential. A
// plan that failed fails the job, one that could not be priced does not, and
// each leaves the note that says why.
func TestGitLabPlanJobsKeepThePlanOutOfTheCheckout(t *testing.T) {
	credentials := []string{
		"AWS_ACCESS_KEY_ID=key", "AWS_SECRET_ACCESS_KEY=secret", "AWS_SESSION_TOKEN=session", "AWS_ROLE_ARN=arn:aws:iam::111122223333:role/costroid-plan",
		"ARM_CLIENT_SECRET=secret", "AZURE_CLIENT_SECRET=secret", "GOOGLE_CREDENTIALS={}", "PULUMI_ACCESS_TOKEN=token", "PULUMI_CONFIG_PASSPHRASE=phrase",
	}
	const unavailable = "infra estimate --unavailable %s --out costroid-rows.jsonl \n"
	for _, test := range []struct {
		name string
		env  []string
		code int
		argv string
		jobs []string
	}{
		{"priced", nil, 0, "infra estimate --plan PLAN --out costroid-rows.jsonl \n", planJobs[:4]},
		{"priced from a bundle", []string{"COSTROID_PRICES=prices"}, 0, "infra estimate --plan PLAN --prices prices --out costroid-rows.jsonl \n", planJobs[:4]},
		{"the plan failed", []string{"STUB_PLAN=3"}, 3, fmt.Sprintf(unavailable, "plan_failed"), planJobs[:3]},
		{"the preview failed", []string{"STUB_PLAN=3"}, 1, fmt.Sprintf(unavailable, "plan_failed"), planJobs[3:4]},
		{"the saved plan does not read", []string{"STUB_SHOW=4"}, 4, fmt.Sprintf(unavailable, "show_failed"), planJobs[:1]},
		{"the change set does not read", []string{"STUB_SHOW=4"}, 4, fmt.Sprintf(unavailable, "plan_failed"), planJobs[1:2]},
		{"no price list answers", []string{"STUB_ESTIMATE=125"}, 0, "infra estimate --plan PLAN --out costroid-rows.jsonl \nprices build --for-plan PLAN --cache-key \n" + fmt.Sprintf(unavailable, "prices_not_built"), planJobs[:4]},
		{"costroid cannot read the plan", []string{"STUB_ESTIMATE=125", "STUB_READABLE=125"}, 0, "infra estimate --plan PLAN --out costroid-rows.jsonl \nprices build --for-plan PLAN --cache-key \n" + fmt.Sprintf(unavailable, "plan_unreadable"), planJobs[:4]},
		{"the stack does not change", []string{"STUB_UNCHANGED=1"}, 0, "infra estimate --plan PLAN --out costroid-rows.jsonl \n", planJobs[1:2]},
	} {
		for _, job := range test.jobs {
			t.Run(test.name+"/"+job, func(t *testing.T) {
				s := newPlanShell(t)
				s.stubClouds()
				code, output := s.job(job, append(credentials, test.env...)...)
				if code != test.code {
					t.Fatalf("exit %d, want %d: %s", code, test.code, output)
				}
				argv := regexp.MustCompile(regexp.QuoteMeta(filepath.Join(s.root, "tmp"))+`/\S+/plan\.json`).ReplaceAllString(s.recorded("argv"), "PLAN")
				if argv != test.argv {
					t.Errorf("costroid ran with\n%swant\n%s", argv, test.argv)
				}
				if job == "costroid:cloudformation" && !slices.Contains(test.env, "STUB_PLAN=3") && !slices.Contains(test.env, "STUB_UNCHANGED=1") &&
					!strings.Contains(s.recorded("calls"), "cloudformation delete-change-set --change-set-name arn:aws:cloudformation:us-east-1:111122223333:changeSet/one/two\n") {
					t.Errorf("the change set is not deleted:\n%s", s.recorded("calls"))
				}
				s.clean(output)
			})
		}
	}
}

// The job that prices a plan made elsewhere signs in to nothing and leaves the
// plan where it found it. It prices each plan it is given, names each of
// several, and leaves a note of each that is missing or has no price. None of
// that fails the job, because the job that makes the plan failed already.
func TestGitLabPricesAPlanThatAJobOfTheTeamMade(t *testing.T) {
	const (
		one         = "infra estimate --plan %s --out costroid-rows.jsonl \n"
		unavailable = "infra estimate --unavailable %s --out costroid-rows.jsonl \n"
	)
	_, root := gitLabTemplate(t)
	if members := chain(root, field(root, ownPlanJob)); environmentName(members) != "" || firstField(members, "id_tokens") != nil {
		t.Errorf("%s has an environment or an ID token", ownPlanJob)
	}
	for name, c := range map[string]struct {
		files string
		held  []string
		env   []string
		argv  string
		said  string
		total string
	}{
		"one plan":               {files: "plan.json", held: []string{"plan.json"}, argv: fmt.Sprintf(one, "plan.json")},
		"one with a bundle":      {files: "plan.json", held: []string{"plan.json"}, env: []string{"COSTROID_PRICES=prices"}, argv: fmt.Sprintf(one, "plan.json --prices prices")},
		"a usage file beside it": {files: "infra/plan.json", held: []string{"infra/plan.json", "infra/costroid-usage.yaml"}, argv: fmt.Sprintf(one, "infra/plan.json --usage infra/costroid-usage.yaml")},
		"no plan":                {files: "plan.json", argv: fmt.Sprintf(unavailable, "no_file"), said: "costroid: there is no plan.json here"},
		"nothing to plan":        {files: "", held: []string{"plan.json"}, argv: fmt.Sprintf(unavailable, "no_project")},
		"no price": {files: "plan.json", held: []string{"plan.json"}, env: []string{"STUB_ESTIMATE=125"},
			argv: fmt.Sprintf(one, "plan.json") + "prices build --for-plan plan.json --cache-key \n" + fmt.Sprintf(unavailable, "prices_not_built")},
		"no plan's JSON": {files: "plan.json", held: []string{"plan.json"}, env: []string{"STUB_ESTIMATE=125", "STUB_READABLE=125"},
			argv: fmt.Sprintf(one, "plan.json") + "prices build --for-plan plan.json --cache-key \n" + fmt.Sprintf(unavailable, "plan_unreadable")},
		"one that its job showed": {files: "infra/plan.tfplan", held: []string{"infra/plan.tfplan", ".costroid-plans/infra/plan.tfplan.json", "infra/costroid-usage.yaml"},
			argv: fmt.Sprintf(one, ".costroid-plans/infra/plan.tfplan.json --usage infra/costroid-usage.yaml")},
		"one that nobody showed": {files: "p.tfplan", held: []string{"p.tfplan=PK"}, argv: fmt.Sprintf(unavailable, "plan_unreadable"), said: "costroid: p.tfplan is a saved plan, which only the job that made it can show"},
		"several that were shown": {files: "plan.cache dev/tfplan dev/a.tfplan", held: []string{".costroid-plans/plan.cache.json", ".costroid-plans/dev/tfplan.json", ".costroid-plans/dev/a.tfplan.json"}, total: "3\n",
			argv: "infra estimate --plan .costroid-plans/plan.cache.json --project root --out costroid-rows/1.jsonl \n" +
				"infra estimate --plan .costroid-plans/dev/tfplan.json --project dev --out costroid-rows/2.jsonl \n" +
				"infra estimate --plan .costroid-plans/dev/a.tfplan.json --project dev/a --out costroid-rows/3.jsonl \n"},
		"several, one missing": {files: "plan.json live/dev/plan.json live/prod.json", held: []string{"plan.json", "live/prod.json"}, total: "3\n", said: "costroid: there is no live/dev/plan.json here",
			argv: "infra estimate --plan plan.json --project root --out costroid-rows/1.jsonl \n" +
				"infra estimate --unavailable no_file --project live/dev --out costroid-rows/2.jsonl \n" +
				"infra estimate --plan live/prod.json --project live/prod --out costroid-rows/3.jsonl \n"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newPlanShell(t)
			for _, held := range c.held {
				held, content, _ := strings.Cut(held, "=")
				path := filepath.Join(s.checkout, filepath.FromSlash(held))
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				write(t, path, cmp.Or(content, "{}"))
			}
			code, output := s.alone(ownPlanJob, append([]string{"PLAN_FILES=" + c.files}, c.env...)...)
			if code != 0 || s.recorded("argv") != c.argv || !strings.Contains(output, c.said) {
				t.Errorf("exit %d, costroid ran with\n%swant\n%sand the log is\n%s", code, s.recorded("argv"), c.argv, output)
			}
			for number := range strings.Fields(c.files) {
				path := filepath.Join(s.checkout, "costroid-rows", fmt.Sprintf("%d.total", number+1))
				if data, _ := os.ReadFile(path); string(data) != c.total {
					t.Errorf("%s holds %q, want %q", path, data, c.total)
				}
			}
		})
	}
}

// A role in place of a stored key takes the job's ID token: from a file on AWS
// and Google Cloud, from ARM_OIDC_TOKEN in Terraform's Azure provider, and on
// the command line of az, which gets no stored password then.
func TestGitLabPlanJobsSignInWithTheIDToken(t *testing.T) {
	s := newPlanShell(t)
	s.stubClouds()
	const provider = "projects/123456789012/locations/global/workloadIdentityPools/gitlab/providers/gitlab"
	if code, output := s.job("costroid:terraform", "AWS_ROLE_ARN=arn:aws:iam::111122223333:role/costroid-plan", "GOOGLE_WORKLOAD_IDENTITY_PROVIDER="+provider); code != 0 {
		t.Fatalf("exit %d: %s", code, output)
	}
	if got := s.recorded("token"); got != "the-id-token" {
		t.Errorf("AWS_WEB_IDENTITY_TOKEN_FILE holds %q", got)
	}
	if signedIn := s.recorded("signed-in"); !strings.Contains(signedIn, "\nARM_OIDC_TOKEN=the-id-token\n") {
		t.Errorf("terraform ran with\n%s", signedIn)
	}
	var config struct {
		Type, Audience string
		Source         struct{ File string } `json:"credential_source"`
	}
	if err := json.Unmarshal([]byte(s.recorded("google.json")), &config); err != nil {
		t.Fatal(err)
	}
	if config.Type != "external_account" || config.Audience != "//iam.googleapis.com/"+provider || !strings.HasSuffix(config.Source.File, "/token") {
		t.Errorf("Google's credential file reads %+v", config)
	}

	s = newPlanShell(t)
	s.stubClouds()
	if code, output := s.job("costroid:terraform"); code != 0 {
		t.Fatalf("exit %d: %s", code, output)
	}
	if signedIn := s.recorded("signed-in"); strings.Contains(signedIn, "AWS_WEB_IDENTITY_TOKEN_FILE=") || strings.Contains(signedIn, "GOOGLE_APPLICATION_CREDENTIALS=") {
		t.Errorf("with no role named, terraform ran with\n%s", signedIn)
	}

	for env, want := range map[string]string{"AZURE_CLIENT_SECRET=stored": "--password=stored", "AZURE_CLIENT_SECRET=": "--federated-token the-id-token"} {
		s := newPlanShell(t)
		s.stubClouds()
		if code, output := s.job("costroid:bicep", "AZURE_CLIENT_ID=client", "AZURE_TENANT_ID=tenant", "AZURE_SUBSCRIPTION_ID=subscription", env); code != 0 {
			t.Fatalf("exit %d: %s", code, output)
		}
		if calls := s.recorded("calls"); !strings.HasPrefix(calls, "login --service-principal --username client "+want+" --tenant tenant ") {
			t.Errorf("with %s, az ran with\n%s", env, calls)
		}
		if config := s.recorded("config"); !strings.HasPrefix(config, filepath.Join(s.root, "tmp")) {
			t.Errorf("az keeps its sign-in in %s", config)
		}
	}
}

// The jobs that find no terraform or bicep in their image install one, and
// only when it matches the SHA-256 the template pins. An image that holds
// tofu in place of terraform needs no install. For OpenTofu the job takes tofu
// alone, whatever else the image holds.
func TestGitLabPlanJobsInstallOnlyWhatMatchesItsPin(t *testing.T) {
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	for _, tool := range []string{"terraform", "tofu"} {
		header := &zip.FileHeader{Name: tool}
		header.SetMode(0o755)
		file, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte("#!/usr/bin/env bash\necho \"$(basename \"$0\") runs\"\n" + terraformStub + "\n")); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	pin := fmt.Sprintf("%x", sha256.Sum256(archive.Bytes()))
	for _, test := range []struct {
		name, job, pin string
		stubs          map[string]string
		code           int
		output, argv   string
	}{
		{"terraform as pinned", planJobs[0], "TERRAFORM_SHA256=" + pin, nil, 0, "terraform runs\ninstalled the providers", "infra estimate --plan "},
		{"another terraform", planJobs[0], "", nil, 1, "costroid: terraform 1.17.3 does not match its pinned SHA-256", "infra estimate --unavailable plan_failed "},
		{"another bicep", planJobs[2], "", map[string]string{"az": azStub}, 1, "costroid: bicep 0.50.24 does not match its pinned SHA-256", "infra estimate --unavailable plan_failed "},
		{"tofu as pinned", planJobs[0], "TERRAFORM_DISTRIBUTION=opentofu OPENTOFU_SHA256=" + pin, map[string]string{"terraform": "exit 9"}, 0, "tofu runs\ninstalled the providers", "infra estimate --plan "},
		{"another tofu", planJobs[0], "TERRAFORM_DISTRIBUTION=opentofu", nil, 1, "costroid: tofu 1.13.13 does not match its pinned SHA-256", "infra estimate --unavailable plan_failed "},
		{"an unknown tool", planJobs[0], "TERRAFORM_DISTRIBUTION=tofu", nil, 1, "costroid: TERRAFORM_DISTRIBUTION is terraform or opentofu, not tofu", "infra estimate --unavailable plan_failed "},
		{"another terragrunt", terragruntJob, "", map[string]string{"terraform": terraformStub}, 1, "costroid: terragrunt 1.2.4 does not match its pinned SHA-256", "infra estimate --unavailable plan_failed "},
		{"tofu in the image", planJobs[0], "", map[string]string{"tofu": terraformStub}, 0, "installed the providers", "infra estimate --plan "},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := newPlanShell(t)
			if err := os.WriteFile(filepath.Join(s.root, "archive"), archive.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			s.stub("curl", `for argument; do case $last in --output) cp "$STUB_ROOT/archive" "$argument" ;; esac; last=$argument; done`)
			for name, body := range test.stubs {
				s.stub(name, body)
			}
			code, output := s.job(test.job, strings.Fields(test.pin)...)
			if code != test.code || !strings.Contains(output, test.output) || !strings.HasPrefix(s.recorded("argv"), test.argv) {
				t.Errorf("exit %d, want %d, costroid ran with %q:\n%s", code, test.code, s.recorded("argv"), output)
			}
			s.clean(output)
		})
	}
}

// With no agent, the report is told so, and its comment names none.
func TestGitLabReportIsToldThatNoAgentRuns(t *testing.T) {
	for agent, want := range map[string]string{"none": "COSTROID_AGENT_RESULT=none\n", "claude": ""} {
		s := newShell(t)
		s.stubAgents()
		if code, output := s.gitlabScript("costroid:report", "COSTROID_AGENT="+agent, noteToken); code != 0 {
			t.Fatalf("exit %d: %s", code, output)
		}
		env := read(t, filepath.Join(s.root, "env"))
		if got := strings.Contains(env, "COSTROID_AGENT_RESULT="); got != (want != "") || !strings.Contains(env, want) {
			t.Errorf("with COSTROID_AGENT %s, the report ran with\n%s", agent, env)
		}
	}
}

// Several plans of one job, as parallel: matrix gives it, each keep rows of
// their own under their project, and read the usage file beside their plan. One
// alone keeps what it always did.
func TestGitLabPlanJobsKeepSeveralPlansApart(t *testing.T) {
	for _, test := range []struct {
		name, job string
		env       []string
		argv      string
	}{
		{"a directory", planJobs[0], []string{"TF_DIRECTORY=infra"}, "infra estimate --plan PLAN --project infra --usage infra/costroid-usage.yaml --out costroid-rows/2.jsonl \n"},
		{"the root", planJobs[0], []string{"TF_DIRECTORY=."}, "infra estimate --plan PLAN --project root --out costroid-rows/2.jsonl \n"},
		{"a workspace", planJobs[0], []string{"TF_DIRECTORY=infra", "TF_WORKSPACE=eu"}, "infra estimate --plan PLAN --project infra eu --usage infra/costroid-usage.yaml --out costroid-rows/2.jsonl \n"},
		{"the plan of an environment", planJobs[0], []string{"TF_DIRECTORY=infra", "COSTROID_PROJECT=infra prod", "TF_CLI_ARGS_plan=-var-file=prod.tfvars"}, "infra estimate --plan PLAN --project infra prod --usage infra/costroid-usage.yaml --out costroid-rows/2.jsonl \n"},
		{"a stack", planJobs[1], []string{"COSTROID_PLAN=cloudformation", "STACK_NAME=shop-eu", "TEMPLATE_FILE=infra/shop.yaml"}, "infra estimate --plan PLAN --project shop-eu --usage infra/costroid-usage.yaml --out costroid-rows/2.jsonl \n"},
		{"one that failed", planJobs[0], []string{"TF_DIRECTORY=infra", "STUB_PLAN=3"}, "infra estimate --unavailable plan_failed --project infra --out costroid-rows/2.jsonl \n"},
		{"one alone", planJobs[0], []string{"TF_DIRECTORY=infra", "CI_NODE_TOTAL=1", "CI_NODE_INDEX="}, "infra estimate --plan PLAN --usage infra/costroid-usage.yaml --out costroid-rows.jsonl \n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := newPlanShell(t)
			s.stubClouds()
			write(t, filepath.Join(s.checkout, "infra", "costroid-usage.yaml"), "version: 1\n")
			_, output := s.job(test.job, append([]string{"CI_NODE_TOTAL=3", "CI_NODE_INDEX=2"}, test.env...)...)
			argv := regexp.MustCompile(regexp.QuoteMeta(filepath.Join(s.root, "tmp"))+`/\S+/plan\.json`).ReplaceAllString(s.recorded("argv"), "PLAN")
			if argv != test.argv {
				t.Errorf("costroid ran with\n%swant\n%s%s", argv, test.argv, output)
			}
			total, err := os.ReadFile(filepath.Join(s.checkout, "costroid-rows", "2.total"))
			if several := test.name != "one alone"; several != (string(total) == "3\n") {
				t.Errorf("the job says %q of how many plans there are, %v", total, err)
			}
			s.clean(output)
		})
	}
}

// uploadedFirst are the calls of a job that names a bucket for its template, up
// to the change set.
var uploadedFirst = regexp.MustCompile(`^cloudformation package --template-file template\.yaml --s3-bucket shop-builds --s3-prefix costroid --output-template-file (\S+/template\.yaml)
cloudformation deploy --no-execute-changeset --no-fail-on-empty-changeset --s3-bucket shop-builds --s3-prefix costroid --stack-name my-stack --template-file (\S+/template\.yaml) `)

// TestGitLabUploadsATemplateToTheBucketItIsGiven holds the job to the order of
// the recipe for GitHub: the template goes to the bucket, and the change set is
// made of what was uploaded.
func TestGitLabUploadsATemplateToTheBucketItIsGiven(t *testing.T) {
	s := newPlanShell(t)
	s.stubClouds()
	if code, output := s.job("costroid:cloudformation", "COSTROID_PLAN=cloudformation", "TEMPLATE_BUCKET=shop-builds"); code != 0 {
		t.Fatalf("exit %d: %s", code, output)
	}
	if made := uploadedFirst.FindStringSubmatch(s.recorded("calls")); made == nil || made[1] != made[2] {
		t.Errorf("aws was asked\n%s", s.recorded("calls"))
	}
}

// The jobs that read the rows take those of several plans together, with their
// notes, and the report is told when one of them left nothing.
func TestGitLabReadsSeveralPlansTogether(t *testing.T) {
	kept := func(t *testing.T, s *shell, files map[string]string) {
		if err := os.Mkdir(filepath.Join(s.root, "costroid-rows"), 0o755); err != nil {
			t.Fatal(err)
		}
		for name, text := range files {
			write(t, filepath.Join(s.root, "costroid-rows", name), text)
		}
	}
	for name, test := range map[string]struct {
		files  map[string]string
		result string
	}{
		"each priced, or with its reason": {map[string]string{"1.total": "2\n", "2.total": "2\n", "1.jsonl": "{}\n", "2.infrastructure.json": "{}"}, "success"},
		"one ended before its plan":       {map[string]string{"1.total": "2\n", "2.total": "2\n", "1.jsonl": "{}\n"}, "failure"},
		"one never started":               {map[string]string{"1.total": "2\n", "1.jsonl": "{}\n"}, "failure"},
	} {
		s := newShell(t)
		s.stub("costroid", `printf '%s ' "$@" > "`+s.root+`/argv"; echo "$COSTROID_PLAN_RESULT" > "`+s.root+`/result"`)
		kept(t, s, test.files)
		code, output := s.gitlabScript("costroid:report", "COSTROID_AGENT=none", noteToken)
		if argv, result := read(t, filepath.Join(s.root, "argv")), read(t, filepath.Join(s.root, "result")); code != 0 || argv != "report --rows costroid-rows " || result != test.result+"\n" {
			t.Errorf("%s: exit %d, costroid ran with %q and the result %q: %s", name, code, argv, result, output)
		}
	}
	for rows, files := range map[string]map[string]string{
		"{\"a\":1}\n{\"b\":2}\n": {"1.jsonl": "{\"a\":1}\n", "2.jsonl": "{\"b\":2}\n", "3.infrastructure.json": "{}"},
		"":                       {"1.infrastructure.json": "{}"},
	} {
		s, env := exportShell(t, "")
		kept(t, s, files)
		code, output, argv := s.exportJobRun(env...)
		if got := read(t, filepath.Join(s.root, "costroid-rows.jsonl")); code != 0 || got != rows || len(argv) != 9 || argv[2] != "costroid-rows" {
			t.Errorf("exit %d, the job sends %q with %q: %s", code, got, argv, output)
		}
	}
}
