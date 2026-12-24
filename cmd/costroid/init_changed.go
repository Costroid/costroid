package main

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Costroid/costroid"
)

// listed says whether the workflow holds a list of its plans, and a first job
// that names those the change reaches: it has more than a run makes, or a
// cluster beside them that the same job answers for.
func (s terraformSettings) listed() bool {
	return len(s.jobs) > maxPlanJobs || s.beside && len(s.jobs) > 0
}

// besideCluster is the settings of plans that share their workflow with a
// cluster. One plan then stands in the list too.
func (s terraformSettings) besideCluster() terraformSettings {
	s.beside = true
	if len(s.jobs) == 0 && s.directory != "" {
		s.jobs = []planJob{{directory: s.directory, planEnvironment: s.alone}}
		s.directory, s.alone = "", planEnvironment{}
	}
	return s
}

// listedPlansNote stands above the list in a workflow.
const listedPlansNote = `  # Your plans, each with the directory terraform runs in, from the repository's
# root. A pull request runs the ones it changes, ten at most, production first.
`

// changedResult is what stands for the plan job's result where a first job
// lists the plans: with none to make, that job is skipped, and nothing failed.
const changedResult = "${{ needs.changed.result == 'success' && needs.changed.outputs.plans == '[]' && 'success' || needs.plan.result }}"

// changedNote is the file of the first job's note. The report takes no other
// name than sixteen hexadecimal digits, which each project's own job makes of
// the project's name.
const changedNote = "costroid-rows-0000000000000000"

// The parts of the recipe that the first job repeats or changes.
var (
	planJobHead   = regexp.MustCompile(`(?m)^  plan:\n(?:    #.*\n)*    if: (.*)\n`)
	sharedSteps   = regexp.MustCompile(`(?m)^      - uses: step-security/harden-runner@.*\n(?:        .*\n)*?            tuf-repo-cdn\.sigstore\.dev:443\n`)
	checkoutStep  = regexp.MustCompile(`(?m)^      - uses: actions/checkout@.*\n        with:\n(?:          .*\n)+`)
	uploadStep    = regexp.MustCompile(`(?m)^ +uses: (actions/upload-artifact@.*)$`)
	needsPlan     = regexp.MustCompile(`(?m)^    needs: plan$`)
	planNotForked = regexp.MustCompile(`needs\.plan\.result != 'skipped'`)
)

// withChangedJob adds the job that lists the changed plans to a workflow for
// GitHub, before the job that makes them.
func withChangedJob(source []byte) ([]byte, error) {
	head, hosts, checkout, action := planJobHead.FindSubmatchIndex(source), sharedSteps.Find(source), checkoutStep.Find(source), actionPin.Find(source)
	// The recipe of a scheduled run holds the pin of the step that keeps a file.
	other, err := costroid.Recipes.ReadFile("recipes/github-usage-from-bill.yml")
	if err != nil {
		return nil, fmt.Errorf("read the shipped recipe: %w", err)
	}
	upload := uploadStep.FindSubmatch(other)
	if head == nil || hosts == nil || checkout == nil || action == nil || upload == nil {
		return nil, fmt.Errorf("recipes/%s lacks a part of its plan job that the list of plans needs", initRecipes[githubHost][noAgent])
	}
	condition := string(source[head[2]:head[3]])
	job := `  # Lists the plans that the pull request changes: those that read a file it
  # touches, in their directory, in a local module or in a file they are given.
  changed:
    if: ` + condition + `
    runs-on: ubuntu-24.04
    timeout-minutes: 10
    permissions:
      contents: read
    outputs:
      plans: ${{ steps.changed.outputs.plans }}
    steps:
` + string(hosts) + string(checkout) + `          # The merge commit and the base branch's commit before it.
          fetch-depth: 2
      - uses: ` + string(action) + `
        with:
          stage: install
      - name: List the plans to make
        id: changed
        run: |
          git diff --no-renames --name-only -z HEAD^1 HEAD >"$RUNNER_TEMP/files"
          # This file, by its path in the repository. A change to it runs everything.
          workflow=${GITHUB_WORKFLOW_REF#"$GITHUB_REPOSITORY"/}
          plans=$(printf '%s' "$PLANS" | costroid infra changed --plans - --files "$RUNNER_TEMP/files" --workflow "${workflow%%@*}" --out "$RUNNER_TEMP/` + changedNote + `.jsonl")
          echo "plans=$plans" >>"$GITHUB_OUTPUT"
      # What the comment says of the plans that do not run.
      - uses: ` + string(upload[1]) + `
        with:
          name: ` + changedNote + `
          path: ${{ runner.temp }}/` + changedNote + `.infrastructure.json
          if-no-files-found: ignore
          retention-days: 7

`
	plan := strings.Replace(string(source[head[0]:head[1]]), "  plan:\n", "  plan:\n    needs: changed\n", 1)
	plan = strings.Replace(plan, "    if: "+condition+"\n", "    if: "+condition+" && needs.changed.outputs.plans != '[]'\n", 1)
	rest := needsPlan.ReplaceAll(source[head[1]:], []byte("    needs: [changed, plan]"))
	rest = planNotForked.ReplaceAll(rest, []byte("needs.changed.result != 'skipped'"))
	return append([]byte(string(source[:head[0]])+job+plan), rest...), nil
}

// gitlabChangedLines are the lines of the GitLab template that change where a
// first job lists the plans. GitLab makes the jobs of a pipeline before any
// runs, so there are ten of them, and one with nothing to plan ends at once.
// Beside a cluster the first job answers for its deployments too, and there are
// as many jobs as plans. template is the file's own path.
func gitlabChangedLines(jobs []planJob, beside bool, template string) []recipeLine {
	var list []string
	for _, job := range jobs {
		list = append(list, "- TF_DIRECTORY: "+job.directory, "  COSTROID_PROJECT: "+job.project())
		for _, line := range job.variables() {
			list = append(list, "  "+line)
		}
	}
	lists, variables, command, kept := `# Lists the plans that the merge request changes: those that read a file it
# touches, in their directory, in a local module or in a file they are given.
`, "", "", ""
	if beside {
		lists = `# Lists what the merge request changes: the plans that read a file it touches, in
# their directory, in a local module or in a file they are given, and whether it
# reaches the Kubernetes deployments.
`
		variables = "    DEPLOYMENTS: !reference [costroid:kubernetes, variables, DEPLOYMENTS]\n"
		kept = "      printf '%s' \"$DEPLOYMENTS\" >\"$files.deployments\"\n"
		command = ` --deployments "$files.deployments"`
	}
	first := lists + `costroid:changed:
  extends: .costroid-install
  stage: test
  timeout: 10 minutes
  variables:
    # Your plans, each with the directory terraform runs in, from the repository's
    # root. A merge request runs the ones it changes, ten at most, production first.
    COSTROID_PLANS: |
` + listLines(list, 6) + variables + `  rules:
    - !reference [costroid:terraform, rules]
  artifacts:
    when: always
    expire_in: 7 days
    paths:
      - costroid-plans/
      # What the note says of the plans that do not run.
      - costroid-rows/
  script:
    - |
      base=${CI_MERGE_REQUEST_TARGET_BRANCH_SHA:-$CI_MERGE_REQUEST_DIFF_BASE_SHA}
      git fetch --quiet --depth 1 origin "$base"
      files=$(mktemp)
      git diff --no-renames --name-only -z "$base" HEAD >"$files"
      rm -rf costroid-plans costroid-rows
      mkdir costroid-plans costroid-rows
` + kept + `      # A change to this file or to costroid.yml runs everything.
      printf '%s' "$COSTROID_PLANS" |
        costroid infra changed --plans - --files "$files" --workflow ` + template + ` --variables costroid-plans` + command + ` --out costroid-rows/changed.jsonl
      # What a job says that has nothing to do.
      costroid infra estimate --unavailable no_project --replace --out costroid-plans/none.jsonl

`
	many := min(len(jobs), maxPlanJobs)
	second := `  # A job for each plan of the list. One past its end has nothing to do.
  parallel: ` + fmt.Sprint(many) + `
  needs: ["costroid:changed"]
  before_script:
    - |
      if [ ! -e "costroid-plans/$CI_NODE_INDEX.sh" ]; then
        rm -rf costroid-rows
        mkdir costroid-rows
        cp costroid-plans/none.infrastructure.json "costroid-rows/$CI_NODE_INDEX.infrastructure.json"
        echo "$CI_NODE_TOTAL" >"costroid-rows/$CI_NODE_INDEX.total"
        echo "costroid: the merge request changes fewer plans than $CI_NODE_TOTAL, so this job has none"
        exit 0
      fi
      . "./costroid-plans/$CI_NODE_INDEX.sh"
    - !reference [.costroid-plan, before_script]
`
	if many == 1 {
		// GitLab numbers no job that stands alone.
		second = strings.NewReplacer(
			"  # A job for each plan of the list. One past its end has nothing to do.\n  parallel: 1\n", "  # Has nothing to do where the merge request does not change the plan.\n",
			"$CI_NODE_INDEX", "1", `echo "$CI_NODE_TOTAL"`, "echo 1",
			"the merge request changes fewer plans than $CI_NODE_TOTAL, so this job has none", "the merge request does not change the plan, so this job has nothing to do",
		).Replace(second)
	}
	escape := func(text string) string { return strings.ReplaceAll(text, "$", "$$") }
	lines := []recipeLine{{gitlabDirectory, ""}, {gitlabPlanHead, escape(first) + "${2}" + escape(second)}}
	if beside {
		lines = append(lines, recipeLine{gitlabClusterHead, "${2}" + escape(`  # Has nothing to do where the merge request does not change the deployments.
  needs: ["costroid:changed"]
  before_script:
    - |
      if [ ! -e costroid-plans/kubernetes.sh ]; then
        rm -rf costroid-rows
        mkdir costroid-rows
        cp costroid-plans/none.infrastructure.json costroid-rows/kubernetes.infrastructure.json
        echo "costroid: the merge request does not change the Kubernetes deployments, so this job has nothing to do"
        exit 0
      fi
    - !reference [.costroid-install, before_script]
`)})
	}
	return lines
}

// gitlabClusterHead is the head of the job that reads manifests. Its first group
// is empty.
var gitlabClusterHead = regexp.MustCompile(`(?m)^()(costroid:kubernetes:\n  extends: .*\n)`)

// gitlabPlanHead is the head of that job, with the comment above it. Its first
// group is empty.
var gitlabPlanHead = regexp.MustCompile(`(?m)^()((?:#.*\n)*costroid:terraform:\n  extends: .*\n)`)
