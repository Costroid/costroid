package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
	"go.yaml.in/yaml/v3"
)

// TestReadGitLabJob reads where a job saves its plan and what it keeps, from the
// ways that people write one.
func TestReadGitLabJob(t *testing.T) {
	script := func(lines ...string) string {
		return "plan:\n  script:\n    - " + strings.Join(lines, "\n    - ") + "\n"
	}
	for name, c := range map[string]struct {
		source string
		plans  []string
		want   gitlabJob
	}{
		"at the root":                {source: script("terraform plan -out=plan.cache"), plans: []string{"plan.cache"}},
		"after cd":                   {source: script("cd infra", "terraform plan -out=plan.cache"), plans: []string{"infra/plan.cache"}},
		"after a shared cd":          {source: "variables:\n  TF_ROOT: ${CI_PROJECT_DIR}/infra\ndefault:\n  before_script:\n    - cd \"${TF_ROOT}\"\n" + script("terraform plan -out=plan.cache"), plans: []string{"infra/plan.cache"}},
		"a before_script of its own": {source: "before_script: [cd other]\n" + script("terraform plan -out=p") + "  before_script: [cd infra]\n", plans: []string{"infra/p"}},
		"variables of what it extends": {source: ".tf:\n  variables: {DIR: a, OUT: p.tfplan}\n  script: [\"cd $DIR && tofu plan -out=$OUT\"]\nplan:\n  extends: .tf\n  variables:\n    DIR: {value: live/dev, description: where}\n",
			plans: []string{"live/dev/p.tfplan"}},
		"an anchor":        {source: ".tf: &tf\n  script: [terraform plan -out=p]\nplan:\n  <<: *tf\n", plans: []string{"p"}},
		"a reference":      {source: ".tf:\n  script: [cd infra, terraform plan -out=p]\n" + script("!reference [.tf, script]"), plans: []string{"infra/p"}},
		"GitLab's wrapper": {source: "variables: {TF_ROOT: \"${CI_PROJECT_DIR}/infra\"}\n" + script("gitlab-terraform init", "gitlab-terraform plan", "gitlab-terraform plan-json"), plans: []string{"infra/plan.cache"}},
		"a matrix": {source: script("cd live/$ENV/$PART", "terraform plan -out=p") + "  parallel:\n    matrix:\n      - ENV: [dev, prod]\n        PART: net\n      - ENV: old\n        PART: [db]\n",
			plans: []string{"live/dev/net/p", "live/prod/net/p", "live/old/db/p"}},
		"a matrix with one name": {source: script("terraform plan -out=p") + "  parallel:\n    matrix:\n      - TF_WORKSPACE: [dev, prod]\n", plans: []string{"p", "p"}, want: gitlabJob{shared: true}},
		"copies of one job":      {source: script("terraform plan -out=p") + "  parallel: 2\n", plans: []string{"p"}},
		"its JSON": {source: script("cd infra", "terraform plan -out=p", "terraform show -json p >plan.json") + "  artifacts:\n    paths: [infra/plan.json]\n", plans: []string{"infra/plan.json"},
			want: gitlabJob{shows: true, kept: true}},
		"the counts of GitLab's widget": {source: script("terraform plan -out=p", "'terraform show --json p | jq -r .x > plan.json'") + "  artifacts:\n    paths: [p]\n    reports: {terraform: plan.json}\n", plans: []string{"p"}},
		"no file":                       {source: script("cd infra", "terraform plan"), plans: []string{"infra/plan.tfplan"}, want: gitlabJob{unsaved: true}},
		"a variable nobody states":      {source: script("terraform plan -out=$PLAN"), want: gitlabJob{unread: true}},
		"a file outside the repository": {source: script("terraform plan -out=/tmp/p"), plans: []string{"/tmp/p"}},
		"a directory from a command":    {source: script("terraform plan -out=$(mktemp)"), want: gitlabJob{unread: true}},
		"the lines in place": {source: script("terraform plan -out=p", "!reference [.costroid-show, script]") + "  artifacts: !reference [.costroid-show, artifacts]\n", plans: []string{"p"},
			want: gitlabJob{called: true, kept: true}},
		"kept beside others":        {source: script("terraform plan -out=p") + "  artifacts:\n    paths:\n      - p\n      - $CI_PROJECT_DIR/.costroid-plans\n", plans: []string{"p"}, want: gitlabJob{kept: true}},
		"a JSON kept by a pattern":  {source: script("terraform plan -out=p", "terraform show -json p > live/dev/plan.json") + "  artifacts:\n    paths: [\"live/**/*.json\"]\n", plans: []string{"live/dev/plan.json"}, want: gitlabJob{shows: true, kept: true}},
		"a rule for merge requests": {source: script("terraform plan -out=p") + "  rules:\n    - if: $CI_MERGE_REQUEST_IID\n", plans: []string{"p"}, want: gitlabJob{runs: runsAlways}},
		"rules on what changes": {source: script("terraform plan -out=p") + "  rules:\n    - if: $CI_COMMIT_TAG\n      when: never\n    - if: $CI_PIPELINE_SOURCE == 'merge_request_event'\n      changes: [infra/**/*]\n    - changes: [modules/**/*, infra/**/*]\n",
			plans: []string{"p"}, want: gitlabJob{runs: runsAlways, changes: []string{"infra/**/*", "modules/**/*"}}},
		"one rule on what changes": {source: script("terraform plan -out=p") + "  rules:\n    - changes: [infra/**/*]\n    - when: manual\n", plans: []string{"p"}, want: gitlabJob{runs: runsAlways}},
		"a rule for a branch":      {source: script("terraform plan -out=p") + "  rules:\n    - if: $CI_COMMIT_BRANCH == \"main\"\n", plans: []string{"p"}, want: gitlabJob{runs: runsUnknown}},
		"only merge requests":      {source: script("terraform plan -out=p") + "  only: [merge_requests]\n", plans: []string{"p"}, want: gitlabJob{runs: runsAlways}},
		"only with refs":           {source: script("terraform plan -out=p") + "  only:\n    refs: [merge_requests]\n", plans: []string{"p"}, want: gitlabJob{runs: runsAlways}},
	} {
		t.Run(name, func(t *testing.T) {
			jobs := gitlabPlanners(doctorRepository(t, map[string]string{gitlabCI: c.source}))
			if len(jobs) != 1 {
				t.Fatalf("read %d jobs of\n%s", len(jobs), c.source)
			}
			got := jobs[0]
			if !strings.Contains(c.source, "rules:") && !strings.Contains(c.source, "only:") {
				c.want.runs = runsNever
			}
			if got.name != "plan" || !slices.Equal(got.plans, c.plans) || !slices.Equal(got.changes, c.want.changes) || got.runs != c.want.runs ||
				got.unread != c.want.unread || got.unsaved != c.want.unsaved || got.shared != c.want.shared || got.shows != c.want.shows || got.called != c.want.called || got.kept != c.want.kept {
				t.Errorf("read %+v, want the plans %q and %+v", got, c.plans, c.want)
			}
		})
	}
}

const ownGitLabJob = `stages: [validate, deploy]

plan:
  stage: validate
  image: hashicorp/terraform:1.9
  rules:
    - if: $CI_PIPELINE_SOURCE == "merge_request_event"
  script:
    - cd infra
    - terraform init -input=false
    - terraform plan -input=false -out=plan.tfplan
`

// TestInitPricesThePlanOfAGitLabJob follows init in a project whose job plans
// already: the template it writes, the lines it prints, a second run, the lines
// in place, and a file that somebody changed.
func TestInitPricesThePlanOfAGitLabJob(t *testing.T) {
	template := initOut[gitlabHost]
	root := doctorRepository(t, map[string]string{"infra/main.tf": onAWS, gitlabCI: ownGitLabJob})
	held := func() [3]string {
		var files [3]string
		for i, name := range []string{template, gitlabCI, configFile} {
			files[i] = readFile(t, filepath.Join(root, filepath.FromSlash(name)))
		}
		return files
	}
	run := func(args ...string) (int, string) {
		code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, append([]string{gitlabHost, "--agent", noAgent}, args...)...)
		return code, stderr
	}
	code, stderr := run()
	first := held()
	const include = "include:\n  - local: .gitlab/costroid.yml\n"
	if code != 0 || !strings.Contains(first[1], include) || !strings.Contains(first[1], ownGitLabJob) {
		t.Fatalf("exit %d, and the pipeline is\n%s\n%s", code, first[1], stderr)
	}
	for _, want := range []string{
		"\n  COSTROID_AGENT: none\n", "\n  COSTROID_PLAN: own\n", "\n  COSTROID_PLAN_FILES: infra/plan.tfplan\n",
		"\n  needs:\n    - job: plan\n      optional: true\n  stage: validate\n",
	} {
		if strings.Count(first[0], want) != 1 {
			t.Errorf("the template has not one %q", want)
		}
	}
	const line, artifacts = "    - !reference [.costroid-show, script]\n", "  artifacts: !reference [.costroid-show, artifacts]\n"
	for _, want := range []string{"the plan that the job plan in .gitlab-ci.yml", "script of plan:\n" + line, "beside its script:\n" + artifacts, "Set COSTROID_GITLAB_TOKEN as a CI/CD variable", " git add .gitlab/costroid.yml costroid.yml .gitlab-ci.yml\n"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("init does not print %q:\n%s", want, stderr)
		}
	}
	for _, never := range []string{"rules:", "costroid-plan", "AWS_ACCESS_KEY_ID", "plans once more. To price"} {
		if strings.Contains(stderr, never) {
			t.Errorf("init prints %q:\n%s", never, stderr)
		}
	}
	_, said, _ := runDoctor(t, root, ghHost("", ""))
	const unread = "warn: the job plan in .gitlab-ci.yml keeps no plan that costroid:own can read"
	if !strings.Contains(said, unread) {
		t.Errorf("doctor does not say %q:\n%s", unread, said)
	}
	if code, stderr := run(); code != 0 || held() != first || !strings.Contains(stderr, "costroid: "+template+" exists as init writes it, and init left it as it is") {
		t.Errorf("a second run: exit %d, and it changed something:\n%s", code, stderr)
	}

	const last = "    - terraform plan -input=false -out=plan.tfplan\n"
	writeFile(t, filepath.Join(root, gitlabCI), strings.Replace(first[1], last, last+line+artifacts, 1))
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(held()[1]), &document); err != nil {
		t.Fatal(err)
	}
	before := held()
	if code, stderr := run(); code != 0 || held() != before || before[0] != first[0] || !strings.Contains(strings.Join(strings.Fields(stderr), " "), ".gitlab-ci.yml has the lines Costroid needs already, so there is nothing to paste.") || strings.Contains(stderr, "!reference") || strings.Contains(stderr, "git add") {
		t.Errorf("a run with the lines in place: exit %d:\n%s", code, stderr)
	}
	if _, said, _ := runDoctor(t, root, ghHost("", "")); strings.Contains(said, unread) {
		t.Errorf("doctor still says %q:\n%s", unread, said)
	}

	writeFile(t, filepath.Join(root, filepath.FromSlash(template)), strings.Replace(first[0], `COSTROID_MIRROR: ""`, "COSTROID_MIRROR: https://mirror.example.com", 1))
	before = held()
	if code, stderr := run(); code != exitFailure || held() != before || !strings.Contains(stderr, template+" is not what this release writes, so init left every file as it is: pass --force to replace it") {
		t.Errorf("a file that somebody changed: exit %d:\n%s", code, stderr)
	}
	if code, stderr := run("--force"); code != 0 || held()[0] != first[0] {
		t.Errorf("with --force: exit %d:\n%s", code, stderr)
	}
	troubleshootingHolds(t, "keeps no plan that costroid:own can read")
}

// TestInitSaysWhatAGitLabJobLacks reads jobs that need more than the two lines,
// and the projects where the template makes a plan of its own.
func TestInitSaysWhatAGitLabJobLacks(t *testing.T) {
	const (
		request = "  rules:\n    - if: $CI_PIPELINE_SOURCE == \"merge_request_event\"\n"
		plan    = "plan:\n" + request + "  script:\n    - terraform plan -out=p.tfplan\n"
		chart   = "apiVersion: v2\nname: shop\nversion: 1.0.0\n"
	)
	for name, c := range map[string]struct {
		pipeline string
		files    map[string]string
		args     []string
		says     []string
		holds    []string
		whole    bool
	}{
		"no rules": {pipeline: "plan:\n    script:\n    - terraform plan -out=p\n",
			says: []string{"The job plan has no rules, and GitLab then runs it for branches and tags", "\n    rules:\n      - if: $CI_PIPELINE_SOURCE == \"merge_request_event\"\n      - if: $CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH\n"}},
		"a rule for a branch": {pipeline: "plan:\n  rules:\n    - if: $CI_COMMIT_BRANCH\n  script:\n    - terraform plan -out=p\n",
			says: []string{"No rule of the job plan names a merge request.", "\n    - if: $CI_PIPELINE_SOURCE == \"merge_request_event\"\n"}},
		"no saved plan": {pipeline: "plan:\n" + request + "  script:\n    - terraform -chdir=infra plan\n", says: []string{"The job plan saves no plan. Add -out=plan.tfplan to its plan command."}, holds: []string{"COSTROID_PLAN_FILES: infra/plan.tfplan\n"}},
		"one text":      {pipeline: "plan:\n" + request + "  script: terraform plan -out=p\n", says: []string{"The script of plan is one text.", "\n    - !reference [.costroid-show, script]\n"}},
		"a shared script": {pipeline: ".tf:\n  script:\n    - terraform plan -out=$OUT\ndev:\n  extends: .tf\n  variables: {OUT: dev.tfplan}\n" + request + "\"prod:eu\":\n  extends: .tf\n  stage: deploy\n  variables: {OUT: prod.tfplan}\n" + request,
			says:  []string{"the plans that the jobs dev and prod:eu in .gitlab-ci.yml make", "As the last line of the script of .tf:", "Under dev, beside", "Under prod:eu, beside"},
			holds: []string{"COSTROID_PLAN_FILES: dev.tfplan prod.tfplan\n", "    - job: dev\n      optional: true\n    - job: prod:eu\n      optional: true\n  stage: deploy\n"}},
		"artifacts with paths":   {pipeline: plan + "  artifacts:\n    paths:\n    - p.tfplan\n", says: []string{"Under the paths of the artifacts of plan:\n    - .costroid-plans/\n", "\n    access: none\n"}},
		"artifacts of reports":   {pipeline: plan + "  artifacts:\n    access: developer\n    reports: {terraform: x.json}\n", says: []string{"Under the artifacts of plan:\n    paths:\n      - .costroid-plans/\n"}},
		"a JSON nobody keeps":    {pipeline: plan + "    - terraform show -json p.tfplan >plan.json\n", says: []string{"beside its script:\n  artifacts:\n    access: none\n    expire_in: 1 hour\n    paths:\n      - plan.json\n"}, holds: []string{"COSTROID_PLAN_FILES: plan.json\n"}},
		"a plan in a variable":   {pipeline: "plan:\n" + request + "  script:\n    - terraform plan -out=$PLAN\n", says: []string{"init cannot read", "\n  COSTROID_PLAN_FILES: infra/plan.tfplan\n"}},
		"one that is named":      {pipeline: "variables:\n  COSTROID_PLAN_FILES: x.tfplan\nplan:\n" + request + "  script:\n    - terraform plan -out=$PLAN\n", says: []string{"script of plan:"}},
		"a matrix with one name": {pipeline: plan + "  parallel:\n    matrix:\n      - TF_WORKSPACE: [dev, prod]\n", says: []string{"The matrix of plan saves several plans under one name"}},
		"a change of a directory": {pipeline: strings.Replace(plan, "event\"\n", "event\"\n      changes: [\"infra/**/*\", \"*.tf\"]\n", 1),
			holds: []string{"      changes:\n        - infra/**/*\n        - \"*.tf\"\n      when: always\n", "      variables:\n        PLAN_FILES: \"\"\n"}},
		"a job that does not run for it": {pipeline: plan + "drift:\n  rules:\n    - if: $CI_PIPELINE_SOURCE == \"schedule\"\n  script: terraform plan\n", says: []string{"the plan that the job plan in"}, holds: []string{"COSTROID_PLAN_FILES: p.tfplan\n"}},
		"a path of its own":              {pipeline: plan, args: []string{"--out", initOut[gitlabHost]}, whole: true},
		"a role to sign in with":         {pipeline: plan, args: []string{"--auth", oidcAuth}, whole: true},
		"a job that only validates":      {pipeline: "plan:\n  script: terraform validate\n", whole: true},
		"a cluster beside it":            {pipeline: plan, files: map[string]string{"charts/shop/Chart.yaml": chart}, whole: true},
		"Terragrunt":                     {pipeline: "plan:\n  script: terragrunt plan\n", files: map[string]string{"live/terragrunt.hcl": "terraform {\n  source = \"../infra\"\n}\n"}, whole: true},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{"infra/main.tf": onAWS, gitlabCI: c.pipeline}
			for name, text := range c.files {
				files[name] = text
			}
			root := doctorRepository(t, files)
			code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, append([]string{gitlabHost, "--agent", noAgent}, c.args...)...)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			flat := strings.Join(strings.Fields(stderr), " ")
			for _, want := range c.says {
				if !strings.Contains(stderr, want) && !strings.Contains(flat, want) {
					t.Errorf("init does not say %q:\n%s", want, stderr)
				}
			}
			if name == "one that is named" && strings.Contains(flat, "init cannot read") {
				t.Errorf("init asks for the file again:\n%s", stderr)
			}
			written := readFile(t, filepath.Join(root, filepath.FromSlash(initOut[gitlabHost])))
			if strings.Contains(written, "\n  COSTROID_PLAN: own\n") == c.whole {
				t.Errorf("that the template plans itself is %v, want %v", !c.whole, c.whole)
			}
			for _, want := range c.holds {
				if !strings.Contains(written, want) {
					t.Errorf("the template holds no %q", want)
				}
			}
		})
	}
}

// TestAliasesOfAPipelineAreRead puts what an alias names in its place, and
// comes back from one that holds itself.
func TestAliasesOfAPipelineAreRead(t *testing.T) {
	for source, want := range map[string]int{
		".a: &a {script: [terraform plan], stage: x}\n.b: &b {stage: y}\nplan: {<<: [*b, *a]}\n": 1,
		"plan: &p\n  script: [terraform plan]\n  variables: {x: *p}\n":                           1,
		".a: &a {script: [terraform plan]}\nplan: {<<: *a, script: [make]}\n":                    0,
	} {
		root := doctorRepository(t, map[string]string{gitlabCI: source})
		if jobs := pipelineJobs(root, runsAPlan); len(jobs) != want {
			t.Errorf("%d jobs plan in\n%swant %d", len(jobs), source, want)
		}
	}
	if jobs := gitlabPlanners(t.TempDir()); jobs != nil {
		t.Errorf("a project with no pipeline has the jobs %v", jobs)
	}
}
