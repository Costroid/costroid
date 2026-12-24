package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// azurePart is a part of the file for Azure Pipelines by the texts it starts
// with and stops before.
type azurePart struct{ from, to string }

// The parts of the file that its two more jobs are made of.
var (
	azurePlanPart = azurePart{"  # Asks your cloud what the change does", "  # Writes the comment with the build's own token"}
	azureTop      = azurePart{"    steps:\n      - checkout: self", "      # Each of these two steps leaves the credential"}
	// What the job that reads manifests leaves out of the plan's: the sign-ins,
	// the credential and what plans.
	azureSignIns     = azurePart{"      # Each of these two steps leaves the credential", "      - bash: |\n          set -euo pipefail\n          umask 077\n"}
	azureCredentials = azurePart{"          # A name the variable group does not hold", "          case \"$COSTROID_PLAN\" in\n"}
	azurePlanners    = azurePart{"            # The plan reads your state,", "            # Prints the manifests of each deployment"}
	azureSecrets     = azurePart{"          ${{ if ne(parameters.secrets, '') }}:\n            AWS_ACCESS_KEY_ID", "      # Public prices, and nothing of the plan."}
	azurePlanSet     = regexp.MustCompile(`COSTROID_PLAN: \$\{\{ parameters\.plan \}\}`)
	azureCondition   = regexp.MustCompile(`(?m)^(  - job: plan\n    displayName: .*\n)    condition: and\((.*)\)\n`)
	azureReports     = regexp.MustCompile(`(?m)^()    dependsOn: plan\n`)
	azureResults     = regexp.MustCompile(`(?m)^( +planResult: \$\[ dependencies\.plan\.result \]\n)`)
	azureResultRead  = regexp.MustCompile(`(?m)^( +)case \$\{PLANRESULT:-\} in Failed \| Canceled\) (.*)$`)
)

// in finds the part in a text, which holds it once.
func (p azurePart) in(text string) (from, to int, err error) {
	from = strings.Index(text, p.from)
	if from < 0 || strings.Count(text, p.from) != 1 {
		return 0, 0, fmt.Errorf("the file for Azure Pipelines does not hold %q once", p.from)
	}
	length := strings.Index(text[from:], p.to)
	if length < 0 {
		return 0, 0, fmt.Errorf("the file for Azure Pipelines does not hold %q after %q", p.to, p.from)
	}
	return from, from + length, nil
}

// put sets another text in the place of the part.
func (p azurePart) put(text, other string) (string, error) {
	from, to, err := p.in(text)
	if err != nil {
		return "", err
	}
	return text[:from] + other + text[to:], nil
}

// withClusterOnAzure adds to the file that plans on Azure Pipelines the job that
// reads the manifests, and before both the job that says what the change
// reaches. Neither names a service connection or a variable group, so nothing in
// them can sign in.
func withClusterOnAzure(source []byte, file string) ([]byte, error) {
	text := string(source)
	from, to, err := azurePlanPart.in(text)
	if err != nil {
		return nil, err
	}
	plan := text[from:to]
	start, end, err := azureTop.in(plan)
	if err != nil {
		return nil, err
	}
	head := azureCondition.FindStringSubmatch(plan)
	if head == nil {
		return nil, errors.New("the file for Azure Pipelines lacks the head of its plan job")
	}
	install, cluster := strings.Replace(plan[start:end], "which tell\n        # Terragrunt what changes.", "which tell\n        # what changes.", 1), plan[start:]
	for _, left := range []struct {
		part  azurePart
		other string
	}{
		{azureSignIns, "      # Runs each command on both sides of the pull request, with no credential.\n"},
		{azureCredentials, ""},
		{azurePlanners, ""},
		{azureSecrets, ""},
	} {
		if cluster, err = left.part.put(cluster, left.other); err != nil {
			return nil, err
		}
	}
	cluster = azurePlanSet.ReplaceAllString(cluster, "COSTROID_PLAN: "+kubernetesPlan)
	when := func(output string) string {
		return "    dependsOn: changed\n    condition: and(" + head[2] + ", eq(dependencies.changed.outputs['reached." + output + "'], 'true'))\n"
	}
	changed := strings.NewReplacer("{condition}", head[2], "{install}", install, "{file}", file, "{note}", changedNote).Replace(azureChangedJob)
	manifests := `  # Reads the Kubernetes manifests on both sides of the pull request. It names no
  # service connection and no variable group, and it reaches no cluster.
  - job: kubernetes
    displayName: Read the Kubernetes deployments
` + when("kubernetes") + `    timeoutInMinutes: 15
    variables:
      # Keeps its rows apart from those of the plans.
      COSTROID_PROJECT: ` + clusterProject + "\n" + cluster
	plan = strings.Replace(plan, head[0], head[1]+when("plans"), 1)
	return setLines("azure-pipelines.yml", []byte(text[:from]+changed+plan+manifests+text[to:]), []recipeLine{
		{azureReports, "    dependsOn: [changed, plan, kubernetes]\n"},
		{azureResults, "      changedResult: $$[ dependencies.changed.result ]\n      kubernetesResult: $$[ dependencies.kubernetes.result ]\n"},
		{azureResultRead, `case " $${CHANGEDRESULT:-} $${PLANRESULT:-} $${KUBERNETESRESULT:-} " in *" Failed "* | *" Canceled "*) ${2}`},
	})
}

// azureChangedJob is the first job. The names in braces are filled in.
const azureChangedJob = `  # Says what the change reaches: whether a plan of the matrix below reads a file it
  # touches, and whether it can change the Kubernetes deployments. The job of a side
  # that is not reached does not run. This one names no service connection and no
  # variable group, so it holds no credential.
  - job: changed
    displayName: Read what the change reaches
    condition: and({condition})
    timeoutInMinutes: 10
{install}      - bash: |
          set -euo pipefail
          # The build checks out the merge of the pull request. Of the two commits
          # it joins, the one that is not the branch's is the target's.
          base=$(git rev-parse --verify HEAD^1)
          [ "$base" != "$SYSTEM_PULLREQUEST_SOURCECOMMITID" ] || base=$(git rev-parse --verify HEAD^2)
          scratch="$AGENT_TEMPDIRECTORY/costroid"
          rows="$AGENT_TEMPDIRECTORY/costroid-rows"
          mkdir -p "$scratch" "$rows"
          touch "$rows/costroid-rows.jsonl"
          git diff --no-renames --name-only -z "$base" HEAD >"$scratch/files"
          printf '%s' "$DEPLOYMENTS" >"$scratch/deployments"
          # The plans are those of the matrix in this file. A change to the file or
          # to costroid.yml reaches everything.
          plans=$(costroid infra changed --plans {file} --workflow {file} --files "$scratch/files" --deployments "$scratch/deployments" --variables "$scratch/changed" --out "$rows/costroid-rows.jsonl")
          [ "$plans" = "[]" ] || echo "##vso[task.setvariable variable=plans;isOutput=true]true"
          [ ! -e "$scratch/changed/kubernetes.sh" ] || echo "##vso[task.setvariable variable=kubernetes;isOutput=true]true"
        name: reached
        displayName: Read the change
      # What the comment says of the side that does not run.
      - task: PublishBuildArtifacts@1
        displayName: Keep the note
        condition: succeededOrFailed()
        inputs:
          PathtoPublish: $(Agent.TempDirectory)/costroid-rows
          ArtifactName: {note}-$(System.JobAttempt)
          publishLocation: Container

`
