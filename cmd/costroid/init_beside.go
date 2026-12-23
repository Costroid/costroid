package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/recipelint"
)

// twoReports is what --existing says where another workflow plans and posts the
// report: the two would write over each other's.
const twoReports = "%[1]s posts the costroid check for your plan, and the two reports would write over each other. So once this patch is in, delete %[1]s and run costroid init github --agent none, which prints a patch that adds the plan to this workflow."

// The parts of the recipe that a workflow of an agent takes, and what names one
// plan in the comment and keeps its rows apart from the agent's.
var (
	recipeEnv     = regexp.MustCompile(`(?m)^env:\n((?:  .*\n)+)`)
	recipeEnvKey  = regexp.MustCompile(`(?m)^  ([A-Z][A-Z0-9_]*):`)
	jobCondition  = regexp.MustCompile(`(?m)^    if: `)
	jobSteps      = regexp.MustCompile(`(?m)^    steps:\n`)
	jobEnv        = regexp.MustCompile(`(?m)^    env:\n`)
	pricesAPlan   = regexp.MustCompile(`(?m)^ +(?:stage: estimate|infrastructure-(?:plan|file): .*)$`)
	planNames     = []string{planDirectoryKey, "STACK_NAME", "PULUMI_STACK", "BICEP_FILE"}
	rootDirectory = regexp.MustCompile(`(?m)^  ` + planDirectoryKey + `: \.$`)
)

const planDirectoryKey = "TF_DIRECTORY"

// errPlanByHand says that init has no patch for the workflow, and why.
type errPlanByHand struct{ why string }

func (e errPlanByHand) Error() string {
	return e.why + ": set infrastructure-plan on its run or read step instead, as https://docs.costroid.com/infrastructure#price-a-plan-in-the-action shows"
}

// printPlanPatch prints the patch that has the workflow of an agent plan too, in
// a job of its own, and says what the plan needs. A repository has one report, so
// init writes no second workflow. It writes nothing.
func printPlanPatch(repo repository, flags initFlags, release pin, shown string, recipe []byte, stdout, stderr io.Writer) int {
	if flags.pr || flags.skills || flags.platformURL != "" {
		return cli.Fail(stderr, cli.Mistaken("init", fmt.Errorf("%s reports what an agent's run cost, so init prints a patch for it and writes nothing: leave out --pr, --skills and --platform-url", shown)))
	}
	source, err := os.ReadFile(repo.file(shown))
	if err != nil {
		return cli.Fail(stderr, err)
	}
	edits, job, err := planEdits(source, recipe, flags, release)
	if err != nil {
		return cli.Fail(stderr, fmt.Errorf("%s reports what an agent's run cost, and %w", shown, err))
	}
	lines, endsWithNewline := splitLines(source)
	patched := []byte(strings.Join(applyEdits(lines, edits), "\n") + "\n")
	if findings := recipelint.LintBytes(shown, patched).Findings; len(findings) > len(recipelint.LintBytes(shown, source).Findings) {
		// The workflow may hold what lint names already. The patch adds nothing to it.
		for _, finding := range findings {
			fmt.Fprintln(stderr, finding)
		}
		return cli.Fail(stderr, fmt.Errorf("%s reports what an agent's run cost, and %w", shown, errPlanByHand{"a job that plans would break a rule of costroid lint there"}))
	}
	fmt.Fprint(stdout, unifiedDiff(shown, lines, endsWithNewline, edits))
	said := cli.NotesFor(stderr)
	fmt.Fprintf(said, "costroid: printed a patch for %s, and wrote nothing\n", shown)
	fmt.Fprint(said, wrap("That workflow reports what your agent's runs cost, and a repository has one report. So the patch adds the plan to it as a job of its own, beside the agent's, and the one comment states both. Apply it from the repository's root with git apply. https://docs.costroid.com/infrastructure#beside-an-agents-workflow says more.", usageWidth))
	if events, _ := workflowEvents(source); slices.ContainsFunc(events, isWrittenEvent) {
		fmt.Fprint(said, "\n"+wrap("A push to a pull request makes the plan. A run that a comment starts makes none, so it states the estimate that an earlier report gave the same commit.", usageWidth))
	}
	printPlanNeeds(said, flags, recipe)
	if flags.receipts {
		fmt.Fprint(said, "\n"+wrap(receiptSteps, usageWidth))
	}
	if commands := append(repo.climb(), planCommands(flags, []byte(job))...); len(commands) > 0 {
		printCommands(said, repo, hostNames[githubHost], commands)
	}
	return 0
}

// planEdits are the edits that add the recipe's plan to an agent's workflow: the
// jobs that make it, and in the jobs that read the rows the wait for them and
// their result. Costroid's pins move to release, whose report reads both jobs.
func planEdits(source, recipe []byte, flags initFlags, release pin) ([]edit, string, error) {
	switch {
	case flags.settings.terragrunt:
		return nil, "", errPlanByHand{"Terragrunt makes its plans in one job, whose rows would take the place of the agent's"}
	case pricesAPlan.Match(source):
		return nil, "", errors.New("prices a plan already, so init has nothing to add")
	case !startsOnPush(source):
		return nil, "", errors.New("does not start on pull_request, so no push would make a plan: add pull_request to its events, let the agent's job run on the events it has now, and run init again")
	}
	jobsKey, jobs, err := workflowJobs(source)
	if err != nil {
		return nil, "", err
	}
	lines, _ := splitLines(source)
	names := map[string]string{}
	for _, name := range []string{"plan", "changed"} {
		if names[name], err = freeJobName(jobs, name); err != nil {
			return nil, "", err
		}
	}
	added, waits, err := planJobs(source, recipe, names)
	if err != nil {
		return nil, "", err
	}
	result := planResultInput
	if len(waits) > 1 {
		result = strings.TrimSuffix(planResultInput, "${{ needs.plan.result }}") + changedResult
	}
	edits, err := readingEdits(lines, jobs, waits, renamed(result, names), flags.receipts)
	if err != nil {
		return nil, "", err
	}
	for i, line := range lines {
		pinned := actionPin.ReplaceAllLiteralString(line, release.uses())
		if pinned = workflowPin.ReplaceAllLiteralString(pinned, release.reportWorkflow()); pinned != line {
			edits = append(edits, edit{at: i, remove: 1, lines: []string{pinned}})
		}
	}
	margin := strings.Repeat(" ", max(0, jobs.Content[0].Column-1-2))
	block := []string{""}
	for line := range strings.Lines(added) {
		if line = strings.TrimSuffix(line, "\n"); line != "" {
			line = margin + line
		}
		block = append(block, line)
	}
	edits = append(edits, edit{at: blockEnd(lines, jobsKey.Line-1, jobsKey.Column-1) + 1, lines: block})
	slices.SortStableFunc(edits, func(a, b edit) int { return a.at - b.at })
	return edits, added, nil
}

// renamed gives the recipe's jobs the names they have in the workflow.
func renamed(text string, names map[string]string) string {
	for from, to := range names {
		text = strings.NewReplacer("needs."+from+".", "needs."+to+".", "\n  "+from+":\n", "\n  "+to+":\n", "needs: "+from+"\n", "needs: "+to+"\n").Replace(text)
	}
	return text
}

// planJobs are the recipe's jobs that make its plans, as another workflow holds
// them: with the environment of the recipe's own, and a name for a single plan,
// and only on a push where words start the workflow too. waits names them.
func planJobs(source, recipe []byte, names map[string]string) (text string, waits []string, err error) {
	_, jobs, err := workflowJobs(recipe)
	if err != nil {
		return "", nil, err
	}
	lines, _ := splitLines(recipe)
	environment := recipeEnv.FindSubmatch(recipe)
	events, _ := workflowEvents(source)
	var parts []string
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		key := jobs.Content[i]
		if names[key.Value] == "" {
			continue
		}
		start := key.Line - 1
		end := blockEnd(lines, start, key.Column-1)
		for start > 0 && strings.HasPrefix(lines[start-1], "  #") {
			start--
		}
		for strings.HasPrefix(lines[end], "  #") {
			end--
		}
		job := "\n" + strings.Join(lines[start:end+1], "\n") + "\n"
		if environment != nil && namesOneOf(job, environment[1]) {
			job = withRecipeEnv(job, string(environment[1]))
		}
		if slices.ContainsFunc(events, func(event string) bool { return event != reportEvent }) {
			job = jobCondition.ReplaceAllString(job, "${0}github.event_name == 'pull_request' && ")
		}
		if key.Value == "plan" && !strings.Contains(job, " infrastructure-project: ") {
			if job, err = withProject(job, recipe); err != nil {
				return "", nil, err
			}
		}
		parts = append(parts, strings.TrimPrefix(renamed(job, names), "\n"))
		waits = append(waits, names[key.Value])
	}
	if len(parts) == 0 {
		return "", nil, errors.New("the recipe has no job that plans, which is a defect in costroid")
	}
	return strings.Join(parts, "\n"), waits, nil
}

func namesOneOf(job string, environment []byte) bool {
	return slices.ContainsFunc(recipeEnvKey.FindAllSubmatch(environment, -1), func(key [][]byte) bool {
		return strings.Contains(job, "env."+string(key[1])) || strings.Contains(job, "$"+string(key[1]))
	})
}

// withRecipeEnv gives a job the environment a recipe states for all of its own.
func withRecipeEnv(job, environment string) string {
	var held strings.Builder
	for line := range strings.Lines(environment) {
		held.WriteString("    " + line)
	}
	if jobEnv.MatchString(job) {
		return jobEnv.ReplaceAllString(job, "${0}"+strings.ReplaceAll(held.String(), "$", "$$"))
	}
	return jobSteps.ReplaceAllString(job, "    env:\n"+strings.ReplaceAll(held.String(), "$", "$$")+"${0}")
}

// withProject names the plan by what the recipe plans, so the action keeps its
// rows in an artifact of their own.
func withProject(job string, recipe []byte) (string, error) {
	for _, name := range planNames {
		if !bytes.Contains(recipe, []byte("\n  "+name+": ")) {
			continue
		}
		project := "${{ env." + name + " }}"
		if rootDirectory.Match(recipe) {
			project = "root"
		}
		return planInput.ReplaceAllString(job, "${1}          infrastructure-project: "+strings.ReplaceAll(project, "$", "$$")+"\n"), nil
	}
	return "", errors.New("the recipe does not say what it plans, which is a defect in costroid")
}

// readingEdits have the jobs that read the rows, the report's and the ledger's,
// wait for the plan and read its result. With receipts, the report states what
// developers ran on their own machines too.
func readingEdits(lines []string, jobs *yaml.Node, waits []string, result string, receipts bool) ([]edit, error) {
	var edits []edit
	reports := 0
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		job := jobs.Content[i+1]
		var with []*yaml.Node
		if uses := field(job, "uses"); uses != nil && strings.HasPrefix(uses.Value, reportWorkflowPath+"@") {
			with = append(with, field(job, "with"))
			reports++
		}
		runs := false
		if steps := field(job, "steps"); steps != nil {
			for _, step := range steps.Content {
				uses, inputs := field(step, "uses"), field(step, "with")
				if uses == nil || !strings.HasPrefix(uses.Value, costroidActionPath+"@") {
					continue
				}
				switch stage := field(inputs, "stage"); {
				case stage == nil:
				case stage.Value == "report":
					with = append(with, inputs)
					reports++
				case stage.Value == "ingest":
					with = append(with, inputs)
				default:
					runs = true
				}
			}
		}
		if len(with) == 0 {
			continue
		}
		if runs {
			return nil, errPlanByHand{"one job there runs the agent and reports it"}
		}
		wait, err := waitEdit(lines, field(job, "needs"), waits)
		if err != nil {
			return nil, err
		}
		edits = append(edits, wait)
		for _, inputs := range with {
			if inputs == nil || len(inputs.Content) == 0 || inputs.Style&yaml.FlowStyle != 0 {
				return nil, errPlanByHand{"its report job is in a layout init does not write into"}
			}
			after := inputs.Content[0]
			if key, _ := mappingPair(inputs, "agent-result"); key != nil {
				after = key
			}
			margin := strings.Repeat(" ", after.Column-1)
			added := []string{margin + result}
			if stage := field(inputs, "stage"); receipts && field(inputs, "receipts") == nil && (stage == nil || stage.Value == "report") {
				added = append(added, margin+receiptsInput)
			}
			edits = append(edits, edit{at: blockEnd(lines, after.Line-1, after.Column-1) + 1, lines: added})
		}
	}
	if reports != 1 {
		return nil, errPlanByHand{fmt.Sprintf("%d jobs there post the report, and init adds to exactly one", reports)}
	}
	return edits, nil
}

// waitEdit adds the plan's jobs to what a job needs.
func waitEdit(lines []string, needs *yaml.Node, waits []string) (edit, error) {
	layout := errPlanByHand{"a job that reads the rows names what it needs in a layout init does not write into"}
	if needs == nil {
		return edit{}, layout
	}
	line := lines[needs.Line-1]
	switch {
	case needs.Kind == yaml.ScalarNode:
		if !strings.HasPrefix(strings.TrimSpace(line), "needs: "+needs.Value) {
			return edit{}, layout
		}
		return edit{at: needs.Line - 1, remove: 1, lines: []string{strings.Replace(line, "needs: "+needs.Value, "needs: ["+needs.Value+", "+strings.Join(waits, ", ")+"]", 1)}}, nil
	case needs.Kind == yaml.SequenceNode && len(needs.Content) > 0 && needs.Style&yaml.FlowStyle != 0:
		before, after, closed := strings.Cut(line, "]")
		if !closed {
			return edit{}, layout
		}
		return edit{at: needs.Line - 1, remove: 1, lines: []string{strings.TrimRight(before, " ") + ", " + strings.Join(waits, ", ") + "]" + after}}, nil
	case needs.Kind == yaml.SequenceNode && len(needs.Content) > 0:
		last := needs.Content[len(needs.Content)-1]
		dash, err := dashIndent(lines, last)
		if err != nil {
			return edit{}, layout
		}
		var added []string
		for _, wait := range waits {
			added = append(added, strings.Repeat(" ", dash)+"- "+wait)
		}
		return edit{at: last.Line, lines: added}, nil
	}
	return edit{}, layout
}
