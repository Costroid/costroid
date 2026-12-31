package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
	"github.com/Costroid/costroid/internal/recipelint"
)

// changedPlans names the plans infra changed prints for the files, by project.
func changedPlans(t *testing.T, list string, args []string, files ...string) (projects []string, said string) {
	t.Helper()
	code, stdout, stderr := execute(t, append([]string{"infra", "changed", "--plans", writeTemp(t, "plans.yml", list), "--files", writeTemp(t, "files", strings.Join(files, "\x00"))}, args...)...)
	if code != 0 {
		t.Fatalf("infra changed exited %d: %s", code, stderr)
	}
	var plans []listedPlan
	if err := json.Unmarshal([]byte(stdout), &plans); err != nil || strings.Count(stdout, "\n") != 1 || plans == nil {
		t.Fatalf("infra changed prints %q: %v", stdout, err)
	}
	for _, p := range plans {
		projects = append(projects, p.project())
	}
	return projects, stderr
}

// TestThePlansAChangeReaches changes one file at a time.
func TestThePlansAChangeReaches(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	for file, text := range map[string]string{
		"infra/main.tf": "module \"net\" {\n  source = \"../modules/net\"\n}\n" + vpc, "infra/dev.tfvars": "", "infra/prod.tfvars": "", "infra/all.tfvars": "", "infra/x.tpl": "",
		"infra/dns/main.tf": vpc, "infra/.github/x": "", "policies/limits.json": "", "rules/a/b.rego": "", "modules/net/main.tf": vpc, "live/main.tf": vpc, "live/state/prod.conf": "",
	} {
		writeFile(t, filepath.FromSlash(file), text)
	}
	const list = `
- directory: infra
  environment: nonprod
  plan: -var-file=all.tfvars -var-file=dev.tfvars
- directory: infra
  environment: prod
  terraform: "1.10"
  plan: -var-file=all.tfvars -var-file="prod.tfvars"
- directory: infra/dns
- TF_DIRECTORY: live
  COSTROID_PROJECT: live eu
  TF_CLI_ARGS_init: -backend-config=state/prod.conf
  reads: ../policies/limits.json ../rules/a/b.rego
- directory: gone
`
	for file, want := range map[string]string{
		"infra/main.tf":             "infra prod, infra nonprod",
		"infra/x.tpl":               "infra prod, infra nonprod",
		"infra/all.tfvars":          "infra prod, infra nonprod",
		"infra/dev.tfvars":          "infra nonprod",
		"infra/prod.tfvars":         "infra prod",
		"infra/was/there.tf":        "infra prod, infra nonprod",
		"infra/.github/x":           "",
		"infra/dns/main.tf":         "infra/dns",
		"modules/net/variables.tf":  "infra prod, infra nonprod",
		"modules/network/main.tf":   "",
		"live/state/prod.conf":      "live eu",
		"live/.terraform.lock.hcl":  "live eu",
		"policies/limits.json":      "live eu",
		"policies/other.json":       "",
		"rules/a/b.rego":            "live eu",
		"rules/a/c.rego":            "",
		"README.md":                 "",
		"gone/main.tf":              "",
		"modules":                   "infra prod, infra nonprod",
		"infrastructure/main.tf":    "",
		"infra/dns/README.md":       "infra/dns",
		"infra/.terraform.lock.hcl": "infra prod, infra nonprod",
	} {
		got, said := changedPlans(t, list, nil, file)
		if strings.Join(got, ", ") != want {
			t.Errorf("%s reaches %q, want %q", file, got, want)
		}
		if gone := strings.Contains(said, "gone holds no Terraform any more"); gone != strings.HasPrefix(file, "gone/") {
			t.Errorf("%s: infra changed says %s", file, said)
		}
	}
	// What cannot be read may read anything.
	writeFile(t, filepath.FromSlash("live/broken.tf"), "resource {")
	if got, said := changedPlans(t, list, nil, "README.md"); strings.Join(got, ", ") != "live eu" || !strings.Contains(said, "not every file that live reads could be read") {
		t.Errorf("an unread plan: %q: %s", got, said)
	}
}

// TestARunMakesAsManyPlansAsItIsTold gives a list of twelve and a number. The
// file of each plan's variables names its directory and its project.
func TestARunMakesAsManyPlansAsItIsTold(t *testing.T) {
	t.Chdir(t.TempDir())
	var list strings.Builder
	for n := range 12 {
		directory := fmt.Sprintf("app%02d", n)
		writeFile(t, filepath.Join(directory, "main.tf"), vpc)
		fmt.Fprintf(&list, "- directory: %s\n  environment: dev\n", directory)
	}
	for most, want := range map[string]int{"": 10, "3": 3, "50": 12} {
		variables, args := t.TempDir(), []string{"--workflow", "w.yml", "--out", filepath.Join(t.TempDir(), "rows.jsonl")}
		if most != "" {
			args = append(args, "--most", most)
		}
		made, said := changedPlans(t, list.String(), append(args, "--variables", variables), "w.yml")
		if len(made) != want {
			t.Errorf("--most %q makes %d plans, want %d: %s", most, len(made), want, said)
		}
		note := readFile(t, estimateNotePath(args[3]))
		if left := strings.Count(note, `"past_most"`); (left > 0) != (want < 12) || want == 3 && !strings.Contains(note, `"app11 dev"`) {
			t.Errorf("--most %q: the note reads %s", most, note)
		}
		if first := readFile(t, filepath.Join(variables, "1.sh")); !strings.Contains(first, "TF_DIRECTORY='app00'") || !strings.Contains(first, "COSTROID_PROJECT='app00 dev'") {
			t.Errorf("--most %q: the first plan's variables are %s", most, first)
		}
	}
}

// TestInfraChangedRefusesAListItCannotRead gives lists and flags that say
// nothing. The note it leaves says that a plan is missing.
func TestInfraChangedRefusesAListItCannotRead(t *testing.T) {
	t.Chdir(t.TempDir())
	writeFile(t, "files", "")
	for list, want := range map[string]string{
		"[]":                          "the list of plans is empty",
		"infra":                       "is not one of entries",
		"- environment: prod":         "plan 1 of the list names no directory",
		"- directory: ../other":       "plan 1 of the list names no directory",
		"- directory: a\n  'x;y': no": `holds the name "x;y"`,
	} {
		code, stdout, stderr := execute(t, "infra", "changed", "--plans", writeTemp(t, "plans.yml", list), "--files", "files", "--out", "rows.jsonl")
		if code != 125 || stdout != "" || !strings.Contains(strings.Join(strings.Fields(stderr), " "), want) {
			t.Errorf("%q: exit %d, %q: %s", list, code, stdout, stderr)
		}
		if note := readFile(t, "rows.infrastructure.json"); !strings.Contains(note, `"reason":"plan_failed"`) {
			t.Errorf("%q: the note is %s", list, note)
		}
	}
	for want, args := range map[string][]string{
		"needs --plans":       {"--files", "files"},
		"and not 0":           {"--plans", "a", "--files", "files", "--most", "0"},
		"both read stdin":     {"--plans", "-", "--files", "-"},
		"takes no arguments,": {"--plans", "a", "--files", "files", "infra"},
	} {
		if code, _, stderr := execute(t, append([]string{"infra", "changed"}, args...)...); code != exitUsage || !strings.Contains(strings.Join(strings.Fields(stderr), " "), want) {
			t.Errorf("%v: exit %d: %s", args, code, stderr)
		}
	}
}

// manyPlans is a repository of seven directories that each have two
// environments and call one module, with a commit on it.
func manyPlans(t *testing.T, host string) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "modules", "net", "main.tf"), vpc)
	for _, directory := range []string{"app", "data", "dns", "edge", "jobs", "log", "web"} {
		writeFile(t, filepath.Join(root, directory, "main.tf"), vpc+wholeS3+sizeAsked+"module \"net\" {\n  source = \"../modules/net\"\n}\n")
		for _, environment := range []string{"dev", "prod"} {
			writeFile(t, filepath.Join(root, directory, environment+".tfvars"), "size = 1\n")
		}
	}
	runGit(t, root, "init", "--quiet", "--initial-branch=main")
	runGit(t, root, "remote", "add", "origin", "https://"+host+".com/acme/app.git")
	writeFile(t, filepath.Join(root, ".git", "info", "exclude"), "costroid-*\n")
	committed(t, root)
	return root
}

func committed(t *testing.T, root string) string {
	t.Helper()
	runGit(t, root, "add", "--all")
	runGit(t, root, "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "--quiet", "--message", "x")
	return runGit(t, root, "rev-parse", "HEAD")
}

// costroidOnPath is the PATH with this program on it as costroid.
func costroidOnPath(t *testing.T) string {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script(t, filepath.Join(bin, "costroid"), runsMain+`=1 exec "`+executable+`" "$@"`+"\n")
	return "PATH=" + bin + ":" + os.Getenv("PATH")
}

// changesOfMany are what a pull request changes, and what the first job then
// lists: the plans to make, and the start of its note.
var changesOfMany = map[string]struct{ file, plans, note string }{
	"nothing of a plan": {"README.md", "", `"reason":"no_project"`},
	"one environment":   {"web/dev.tfvars", "web dev", `"directory":true`},
	"a directory":       {"web/new.tf", "web prod, web dev", `"directory":true`},
	"a module": {"modules/net/new.tf", "app prod, data prod, dns prod, edge prod, jobs prod, log prod, web prod, app dev, data dev, dns dev",
		`"reason":"past_most","source":"infrastructure","projects":[{"project":"edge dev"`},
}

// TestInitListsMorePlansThanARunMakes runs init over fourteen plans on GitHub,
// and the step of the first job it writes in a real shell and a real
// repository.
func TestInitListsMorePlansThanARunMakes(t *testing.T) {
	root := manyPlans(t, githubHost)
	code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, githubHost, "--agent", noAgent)
	if code != 0 {
		t.Fatalf("init exited %d: %s", code, stderr)
	}
	if said := strings.Join(strings.Fields(stdout+stderr), " "); !strings.Contains(said, "and web (prod and dev), and a pull request runs those of the 14 plans that it changes: ten at most, production first, each in a job of its own. One comment states them all. To leave one out, take it out of PLANS in the workflow.") ||
		!strings.Contains(said, "take their entries out of the list.") {
		t.Errorf("init says: %s", said)
	}
	workflow := readFile(t, filepath.Join(root, filepath.FromSlash(initOut[githubHost])))
	if findings := recipelint.LintBytes("costroid.yml", []byte(workflow)).Findings; len(findings) != 0 {
		t.Error(findings)
	}
	document := decodeYAML(t, workflow)
	plans, _ := document["env"].(map[string]any)["PLANS"].(string)
	if listed, err := readListedPlans([]byte(plans)); err != nil || len(listed) != 14 || strings.Count(workflow, "TF_DIRECTORY: ") != 1 {
		t.Fatalf("the workflow lists %v (%v):\n%s", listed, err, workflow)
	}
	jobs := document["jobs"].(map[string]any)
	for path, want := range map[string]string{
		"plan needs":  "changed",
		"plan if":     "github.event.pull_request.head.repo.full_name == github.repository && needs.changed.outputs.plans != '[]'",
		"report if":   "always() && needs.changed.result != 'skipped'",
		"changed if":  "github.event.pull_request.head.repo.full_name == github.repository",
		"ingest if":   "always() && needs.changed.result != 'skipped' && (vars.COSTROID_INGEST_URL != '' || vars.COSTROID_PLATFORM_URL != '')",
		"plan matrix": "map[include:${{ fromJSON(needs.changed.outputs.plans) }}]",
	} {
		name, key, _ := strings.Cut(path, " ")
		job := jobs[name].(map[string]any)
		got := fmt.Sprint(job[key])
		if key == "matrix" {
			got = fmt.Sprint(job["strategy"].(map[string]any)[key])
		}
		if got != want {
			t.Errorf("%s reads %q, want %q", path, got, want)
		}
	}
	if strings.Count(workflow, "plan-result: "+changedResult+"\n") != 2 || strings.Count(workflow, "    needs: [changed, plan]\n") != 2 {
		t.Errorf("a job that reads the rows does not know of the first job:\n%s", workflow)
	}

	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	var step string
	for _, one := range jobs["changed"].(map[string]any)["steps"].([]any) {
		if text, ok := one.(map[string]any)["run"].(string); ok {
			step += text
		}
	}
	onPath := costroidOnPath(t)
	// A branch that changes the workflow itself runs every plan.
	committed(t, root)
	for name, change := range changesOfMany {
		runGit(t, root, "checkout", "--quiet", "-B", "change", "main")
		writeFile(t, filepath.Join(root, filepath.FromSlash(change.file)), "# x\n")
		committed(t, root)
		temporary := t.TempDir()
		output := filepath.Join(temporary, "output")
		cmd := exec.Command(bash, "-e", "-c", strings.ReplaceAll(step, "HEAD^1", "main"))
		cmd.Dir = root
		cmd.Env = append(os.Environ(), onPath, "PLANS="+plans, "RUNNER_TEMP="+temporary, "GITHUB_OUTPUT="+output, "GITHUB_REPOSITORY=acme/app", "GITHUB_WORKFLOW_REF=acme/app/"+initOut[githubHost]+"@refs/pull/1/merge")
		if said, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v: %s", name, err, said)
		}
		var made []listedPlan
		if err := json.Unmarshal([]byte(strings.TrimPrefix(readFile(t, output), "plans=")), &made); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var projects []string
		for _, p := range made {
			projects = append(projects, p.project())
		}
		if got := strings.Join(projects, ", "); got != change.plans {
			t.Errorf("%s: the job lists %q, want %q", name, got, change.plans)
		}
		if note := readFile(t, filepath.Join(temporary, changedNote+".infrastructure.json")); !strings.Contains(note, change.note) {
			t.Errorf("%s: the note is %s, want one with %s", name, note, change.note)
		}
	}
}

// TestInitListsMorePlansThanARunMakesOnGitLab does the same with the jobs of the
// GitLab template: the first, the ten that plan and the report's reading of
// them. The jobs with nothing to plan end well before Costroid is installed.
func TestInitListsMorePlansThanARunMakesOnGitLab(t *testing.T) {
	root := manyPlans(t, gitlabHost)
	code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, gitlabHost, "--agent", noAgent)
	if code != 0 {
		t.Fatalf("init exited %d: %s", code, stderr)
	}
	if said := strings.Join(strings.Fields(stdout+stderr), " "); !strings.Contains(said, "and a merge request runs those of the 14 plans that it changes: ten at most, production first, each in a job of its own. One comment states them all. To leave one out, take it out of COSTROID_PLANS in the template.") {
		t.Errorf("init says: %s", said)
	}
	template := decodeYAML(t, readFile(t, filepath.Join(root, filepath.FromSlash(initOut[gitlabHost]))))
	first, plan, report := template["costroid:changed"].(map[string]any), template["costroid:terraform"].(map[string]any), template["costroid:report"].(map[string]any)
	plans := first["variables"].(map[string]any)["COSTROID_PLANS"].(string)
	if fmt.Sprint(plan["parallel"], plan["needs"]) != "10 [costroid:changed]" || plan["variables"] != nil {
		t.Errorf("the plan job reads %v", plan)
	}
	for _, name := range []string{"costroid:report", "costroid:ingest", "costroid:export"} {
		if needs := fmt.Sprint(template[name].(map[string]any)["needs"]); !strings.Contains(needs, "map[job:costroid:changed optional:true]") {
			t.Errorf("%s needs %s", name, needs)
		}
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	onPath := costroidOnPath(t)
	// A branch that changes the template itself runs every plan.
	base := committed(t, root)
	run := func(name, script string, env ...string) string {
		t.Helper()
		cmd := exec.Command(bash, "-e", "-o", "pipefail", "-c", script)
		cmd.Dir = root
		cmd.Env = append(append(os.Environ(), onPath, "CI_MERGE_REQUEST_DIFF_BASE_SHA="+base, "COSTROID_PLANS="+plans), env...)
		said, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", name, err, said)
		}
		return string(said)
	}
	runGit(t, root, "remote", "set-url", "origin", root)
	for name, change := range changesOfMany {
		runGit(t, root, "checkout", "--quiet", "-B", "change", "main")
		writeFile(t, filepath.Join(root, filepath.FromSlash(change.file)), "# x\n")
		committed(t, root)
		run(name, first["script"].([]any)[0].(string))
		if note := readFile(t, filepath.Join(root, "costroid-rows", "changed.infrastructure.json")); !strings.Contains(note, change.note) {
			t.Errorf("%s: the note is %s, want one with %s", name, note, change.note)
		}
		// Each job keeps its own files, and the report's job gets them all.
		all := t.TempDir()
		rows := filepath.Join(root, "costroid-rows")
		keepFiles(t, rows, all)
		made := make([]string, 0, maxPlanJobs)
		for n := 1; n <= maxPlanJobs; n++ {
			said := run(name, plan["before_script"].([]any)[0].(string)+`
[ "$TF_CLI_ARGS_plan" = "-var-file=$TF_WORKSPACE.tfvars" ] && [ -d "$TF_DIRECTORY" ]
rm -rf costroid-rows && mkdir costroid-rows && echo "$CI_NODE_TOTAL" >"costroid-rows/$CI_NODE_INDEX.total"
echo x >"costroid-rows/$CI_NODE_INDEX.jsonl"
echo "made $COSTROID_PROJECT"`, fmt.Sprintf("CI_NODE_INDEX=%d", n), fmt.Sprintf("CI_NODE_TOTAL=%d", maxPlanJobs))
			if project, ok := strings.CutPrefix(said, "made "); ok {
				made = append(made, strings.TrimSpace(project))
			} else if !strings.Contains(said, "changes fewer plans than 10, so this job has none") {
				t.Errorf("%s: job %d says %s", name, n, said)
			}
			keepFiles(t, rows, all)
		}
		if got := strings.Join(made, ", "); got != change.plans {
			t.Errorf("%s: the jobs plan %q, want %q", name, got, change.plans)
		}
		reading := report["script"].([]any)
		read := strings.Replace(reading[len(reading)-1].(string), "costroid report", `echo "$COSTROID_PLAN_RESULT"; true`, 1)
		keepFiles(t, all, rows)
		if said := run(name, read); said != "success\n" {
			t.Errorf("%s: the report reads the plans as %q", name, said)
		}
		// A job that ended before it could say so is missing.
		for _, file := range []string{"3.total", "3.jsonl", "3.infrastructure.json"} {
			if err := os.RemoveAll(filepath.Join(rows, file)); err != nil {
				t.Fatal(err)
			}
		}
		if said := run(name, read); said != "failure\n" {
			t.Errorf("%s: with a plan that is missing, the report reads %q", name, said)
		}
	}
}

// keepFiles copies the files of one directory into another.
func keepFiles(t *testing.T, from, to string) {
	t.Helper()
	entries, err := os.ReadDir(from)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if err := os.WriteFile(filepath.Join(to, entry.Name()), []byte(readFile(t, filepath.Join(from, entry.Name()))), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
