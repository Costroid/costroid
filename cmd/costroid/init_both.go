package main

import (
	"cmp"
	"fmt"
	"regexp"
	"strings"

	"github.com/Costroid/costroid"
)

// The parts of the recipes that one workflow for a plan and a cluster is made
// of. The recipe that reads manifests gives the block of deployments and the
// job, and the recipe that plans has the rest.
var (
	deploymentsBlock = regexp.MustCompile(`(?m)^  # A line for each deployment:.*\n(?:  #.*\n)*  DEPLOYMENTS: \|\n(?:    .*\n)+`)
	clusterJob       = regexp.MustCompile(`(?m)^  # Runs for a fork's pull request too\..*\n  plan:\n(?:(?:    .*)?\n)*?(  ingest:\n)`)
	concurrencyKey   = regexp.MustCompile(`(?m)^()concurrency:\n`)
	ingestHead       = regexp.MustCompile(`(?m)^()  ingest:\n`)
	manifestsInput   = regexp.MustCompile(`(?m)^( +)manifests-before: `)
	needsOfReaders   = regexp.MustCompile(`(?m)^    needs: (?:plan|\[changed, plan\])$`)
	planNotSkipped   = regexp.MustCompile(`needs\.(?:plan|changed)\.result != 'skipped'`)
	planResultLine   = regexp.MustCompile(`(?m)^( +)plan-result: .*\n`)
	changedOutputs   = regexp.MustCompile(`(?m)^(      )plans: \$\{\{ steps\.changed\.outputs\.plans \}\}\n`)
	changedJobHead   = regexp.MustCompile(`(?m)^  # Lists the plans that the pull request changes:.*\n(?:  #.*\n)*  changed:\n    if: .*\n`)
	changedCommand   = regexp.MustCompile(`(?m)^( +)(plans=\$\(.* infra changed )(.*\n +echo "plans=\$plans" >>"\$GITHUB_OUTPUT"\n)`)
	filesGiven       = regexp.MustCompile(`(?m)^( +)git diff --no-renames .*\n`)
)

const (
	sameRepository = "github.event.pull_request.head.repo.full_name == github.repository"
	// clusterProject names the rows of the manifests, and not a deployment: the
	// comment has each one's own name.
	clusterProject = "kubernetes"
	// bothResults is the result of the jobs a report waits for. One that did not
	// run because the change does not reach it is no failure.
	bothResults = "${{ contains(needs.*.result, 'failure') && 'failure' || contains(needs.*.result, 'cancelled') && 'cancelled' || 'success' }}"
)

// withClusterJob adds the job that reads Kubernetes manifests to a workflow for
// GitHub that plans, so that one report states both. The job holds no secret,
// and the plan's holds the cloud's, so each keeps to itself.
func withClusterJob(source []byte, found foundKubernetes, release pin) ([]byte, error) {
	const name = kubernetesRecipe
	shipped, err := costroid.Recipes.ReadFile("recipes/" + name)
	if err != nil {
		return nil, fmt.Errorf("read the shipped recipe: %w", err)
	}
	other, err := pinRecipe(name, shipped, release, initFlags{host: githubHost, agent: noAgent, cluster: found})
	if err != nil {
		return nil, err
	}
	block, job := deploymentsBlock.Find(other), clusterJob.FindSubmatchIndex(other)
	if block == nil || job == nil {
		return nil, fmt.Errorf("recipes/%s lacks a part that a workflow for a plan and a cluster takes from it", name)
	}
	text := string(other[job[0]:job[2]])
	listed := changedJobHead.Match(source)
	needs, head := "[plan, kubernetes]", "  kubernetes:\n"
	if listed {
		needs, head = "[changed, plan, kubernetes]", head+"    needs: changed\n    if: needs.changed.outputs.kubernetes == 'true'\n"
	}
	text = strings.Replace(text, "  plan:\n", head, 1)
	text = manifestsInput.ReplaceAllString(text, "${1}infrastructure-project: "+clusterProject+"\n${0}")
	literal := func(text string) string { return strings.ReplaceAll(text, "$", "$$") }
	settings := []recipeLine{
		{concurrencyKey, literal(string(block)) + "\nconcurrency:\n"},
		{ingestHead, literal(text) + "  ingest:\n"},
	}
	if !planResultLine.Match(source) {
		result := literal("plan-result: " + bothResults + "\n")
		settings = append(settings, recipeLine{ingestStage, "          " + result}, recipeLine{noAgentReported, "      " + result})
	}
	if listed {
		settings = append(settings,
			recipeLine{changedJobHead, "  # Lists what the pull request changes: the plans that read a file it touches, in\n  # their directory, in a local module or in a file they are given, and whether it\n  # reaches the Kubernetes deployments. The job holds no secret, and it runs for a\n  # fork's pull request too.\n  changed:\n"},
			recipeLine{changedOutputs, literal("plans: ${{ steps.changed.outputs.plans }}\n      kubernetes: ${{ steps.changed.outputs.kubernetes }}\n")},
			recipeLine{filesGiven, literal("git diff --no-renames --name-only -z HEAD^1 HEAD >\"$RUNNER_TEMP/files\"\n          printf '%s' \"$DEPLOYMENTS\" >\"$RUNNER_TEMP/deployments\"\n")},
			recipeLine{changedCommand, "${2}" + literal(`--deployments "$RUNNER_TEMP/deployments" --variables "$RUNNER_TEMP/changed" `) + "${3}" + literal("          [ ! -e \"$RUNNER_TEMP/changed/kubernetes.sh\" ] || echo \"kubernetes=true\" >>\"$GITHUB_OUTPUT\"\n")},
		)
	}
	written, err := setLines("github-*.yml", source, settings)
	if err != nil {
		return nil, err
	}
	written = needsOfReaders.ReplaceAll(written, []byte("    needs: "+needs))
	written = planNotSkipped.ReplaceAll(written, []byte(sameRepository))
	written = planResultLine.ReplaceAll(written, []byte("${1}"+literal("plan-result: "+bothResults+"\n")))
	return rewordHeader(written, func(header string) string { return bothHeader(header, listed) }), nil
}

// bothHeader is the header of a recipe that plans, with what the job beside the
// plan reads.
func bothHeader(header string, listed bool) string {
	said := " It says too what the change asks of your Kubernetes cluster, from the deployments under DEPLOYMENTS. That job holds no secret and reaches no cluster. Under kubernetes in costroid.yml, state the region and a node of each cluster, and the comment says what that costs too."
	if !listed {
		said += " Both jobs run on each change, whichever side it is of."
	}
	first, rest, _ := strings.Cut(header, " It runs no coding agent")
	return first + said + " The workflow runs no coding agent" + rest
}

// bothNeeds says what a file does that plans and reads manifests, for the recipe
// that plans, or for Terraform where that is empty.
func bothNeeds(host, recipe string, listed bool) string {
	job, change, skipped := "workflow", "pull request", "a side it does not touch does not run"
	switch host {
	case gitlabHost:
		job, change, skipped = "pipeline", "merge request", "the job of a side it does not touch ends at once"
	case azureHost:
		job = "pipeline"
	}
	what := cmp.Or(map[string]string{pulumiRecipe: "a Pulumi project", stackRecipe: "a CloudFormation stack", bicepRecipe: "a Bicep file"}[recipe], "Terraform")
	said := "This repository holds " + what + " and Kubernetes manifests, so the " + job + " checks both, and one comment states them with one month."
	if !listed {
		return said + " Both jobs run on each " + change + ", whichever side it changes."
	}
	return said + " A first job reads which files a " + change + " changes, and " + skipped + "."
}
