package main

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
	"go.yaml.in/yaml/v3"
)

const (
	// showScript is the part of the GitLab template that ends the script of a job
	// that plans, and shownPlans the directory it leaves the JSON in.
	showScript = ".costroid-show"
	shownPlans = ".costroid-plans/"
	// planFilesVariable names the files of the plans that costroid:own prices.
	planFilesVariable = "COSTROID_PLAN_FILES"
	mergeRequestRule  = `- if: $CI_PIPELINE_SOURCE == "merge_request_event"`
	// matrixLimit is the number of jobs GitLab lets a matrix make.
	matrixLimit = 200
)

var (
	planFilesLine = regexp.MustCompile(`(?m)^( +` + planFilesVariable + `: ).*$`)
	ownJobLines   = regexp.MustCompile(`(?m)^(costroid:own:\n  extends: \.costroid-install\n)  stage: .*$`)
	ownJobRule    = regexp.MustCompile(`(?m)^(    # Runs when your job failed too, .*\n)    - if: \$COSTROID_AGENT == "none" && \$COSTROID_PLAN == "own"\n      when: always$`)
	plainWords    = regexp.MustCompile(`^[A-Za-z0-9_./][A-Za-z0-9_./*+-]*(?:[: ]?[A-Za-z0-9_./*+-]+)*$`)
	pipelineValue = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}|\$([A-Za-z_][A-Za-z0-9_]*)`)
	// wrapsPlan is a plan by the wrapper of GitLab's own images, which saves it
	// as plan.cache in TF_ROOT.
	wrapsPlan = regexp.MustCompile(`\bgitlab-(?:terraform|tofu)\b.*\splan(?:\s|$)`)
)

// gitlabJob is a job of .gitlab-ci.yml that plans, as far as the file tells.
type gitlabJob struct {
	name, stage string
	// column is where the keys of the job stand.
	column int
	// plans are the files its plan is saved to, one for each job that a matrix
	// makes. None is known where unread is set, and unsaved says that the job
	// names no file, and shared that a matrix saves several plans to one.
	plans                   []string
	unread, unsaved, shared bool
	// shows is set where the job writes the plan's JSON itself.
	shows bool
	// script and artifacts are what the job sets, each with the name of the job
	// that sets it, which can be one it extends.
	scriptOf, artifactsOf string
	script, artifacts     *yaml.Node
	// called and kept say that the template's line stands in the script, and
	// that an artifact holds the plan.
	called, kept bool
	// runs says whether the job runs for a merge request, as its rules tell.
	runs runsOnMerge
	// changes are the paths without which no rule adds the job.
	changes []string
}

type runsOnMerge int

const (
	runsUnknown runsOnMerge = iota
	runsAlways
	// runsNever is a job with no rules, which GitLab adds to the pipelines of
	// branches and tags alone.
	runsNever
)

// gitlabPlanners reads the jobs of .gitlab-ci.yml that make a plan. Where one
// is known to run for a merge request, the ones that are not are left out.
func gitlabPlanners(root string) []gitlabJob {
	source, err := os.ReadFile(filepath.Join(root, gitlabCI))
	if err != nil {
		return nil
	}
	top, err := pipelineRoot(source)
	if err != nil {
		return nil
	}
	withoutAliases(top, map[*yaml.Node]bool{})
	var jobs []gitlabJob
	for _, name := range pipelineJobs(root, runsAPlan) {
		jobs = append(jobs, readGitLabJob(top, name))
	}
	inRequest := func(job gitlabJob) bool { return job.runs == runsAlways }
	if slices.ContainsFunc(jobs, inRequest) {
		jobs = slices.DeleteFunc(jobs, func(job gitlabJob) bool { return !inRequest(job) })
	}
	return jobs
}

func readGitLabJob(top *yaml.Node, name string) gitlabJob {
	node := field(top, name)
	set := func(key string) (string, *yaml.Node) { return setBy(top, node, name, key, map[string]bool{}) }
	job := gitlabJob{name: name, column: 3}
	if len(node.Content) > 0 {
		job.column = node.Content[0].Column
	}
	if _, stage := set("stage"); stage != nil {
		job.stage = stage.Value
	}
	job.scriptOf, job.script = set("script")
	job.artifactsOf, job.artifacts = set("artifacts")
	_, before := set("before_script")
	for _, shared := range []*yaml.Node{field(top, "default"), top} {
		if before == nil {
			before = field(shared, "before_script")
		}
	}
	lines := append(pipelineCommands(top, before, 0), pipelineCommands(top, job.script, 0)...)
	_, parallel := set("parallel")
	for _, values := range matrixOf(field(parallel, "matrix")) {
		plan, directory, plans := savedPlan([]scriptStep{{commands: filledIn(lines, pipelineVariables(top, node, values)), directory: "."}})
		if !plans {
			continue
		}
		if plan == "" {
			job.unsaved = true
			if plan = unreadPath; directory != unreadPath {
				plan = path.Join(directory, "plan.tfplan")
			}
		}
		if plan == unreadPath || strings.ContainsAny(plan, "$ ") {
			job.unread = true
			continue
		}
		job.shared = job.shared || slices.Contains(job.plans, plan)
		job.shows = strings.HasSuffix(plan, ".json")
		job.plans = append(job.plans, plan)
	}
	job.unread = job.unread || len(job.plans) == 0
	job.called = job.script != nil && refersTo(job.script, showScript)
	needed := job.plans
	if !job.shows {
		needed = []string{shownPlans}
	}
	values := pipelineVariables(top, node, nil)
	paths := field(job.artifacts, "paths")
	job.kept = refersTo(job.artifacts, showScript) || len(needed) > 0 && !slices.ContainsFunc(needed, func(plan string) bool { return !keeps(paths, plan, values) })
	job.runs, job.changes = requestRules(top, node)
	return job
}

// refersTo reports whether a !reference under node names a part of the template.
func refersTo(node *yaml.Node, part string) bool {
	if node == nil {
		return false
	}
	if node.Tag == "!reference" {
		return len(node.Content) > 0 && node.Content[0].Value == part
	}
	return slices.ContainsFunc(node.Content, func(child *yaml.Node) bool { return refersTo(child, part) })
}

// pipelineCommands are the lines of a script, with those it takes from another
// part of the file by !reference. depth ends one that goes around.
func pipelineCommands(top, script *yaml.Node, depth int) []string {
	switch {
	case script == nil || depth > 10:
		return nil
	case script.Tag == "!reference":
		from := top
		for _, key := range script.Content {
			from = field(from, key.Value)
		}
		return pipelineCommands(top, from, depth+1)
	case script.Kind == yaml.ScalarNode:
		return commandLines(script.Value)
	}
	var lines []string
	for _, item := range script.Content {
		lines = append(lines, pipelineCommands(top, item, depth)...)
	}
	return lines
}

// pipelineVariables are the values a job's script has by the file: those of
// the pipeline, then those of what the job extends, its own, and the matrix's.
func pipelineVariables(top, job *yaml.Node, matrix map[string]string) map[string]string {
	values := map[string]string{}
	var add func(from *yaml.Node, depth int)
	add = func(from *yaml.Node, depth int) {
		if from == nil || depth > 10 {
			return
		}
		for _, name := range slices.Backward(extended(from)) {
			add(field(top, name), depth+1)
		}
		variables := field(from, "variables")
		if variables == nil || variables.Kind != yaml.MappingNode {
			return
		}
		for i := 0; i+1 < len(variables.Content); i += 2 {
			value := variables.Content[i+1]
			if value.Kind == yaml.MappingNode {
				value = cmp.Or(field(value, "value"), value)
			}
			values[variables.Content[i].Value] = value.Value
		}
	}
	add(top, 0)
	add(job, 0)
	for name, value := range matrix {
		values[name] = value
	}
	return values
}

// matrixOf are the variables of each job that a matrix makes. Without one there
// is one job, with none.
func matrixOf(matrix *yaml.Node) []map[string]string {
	if matrix == nil || matrix.Kind != yaml.SequenceNode {
		return []map[string]string{nil}
	}
	var jobs []map[string]string
	for _, entry := range matrix.Content {
		made := []map[string]string{{}}
		for i := 0; i+1 < len(entry.Content); i += 2 {
			name, choices := entry.Content[i].Value, []*yaml.Node{entry.Content[i+1]}
			if choices[0].Kind == yaml.SequenceNode {
				choices = choices[0].Content
			}
			var next []map[string]string
			for _, so := range made {
				for _, choice := range choices {
					with := map[string]string{name: choice.Value}
					for key, value := range so {
						with[key] = value
					}
					if next = append(next, with); len(next) > matrixLimit {
						return []map[string]string{nil}
					}
				}
			}
			made = next
		}
		jobs = append(jobs, made...)
	}
	return jobs
}

// filledIn puts the values of a pipeline's variables into the lines of a
// script. One whose value the file does not say stays.
func filledIn(lines []string, values map[string]string) []string {
	filled := make([]string, len(lines))
	for i, line := range lines {
		if wrapsPlan.MatchString(line) && !outOption.MatchString(line) {
			line += " -chdir=" + cmp.Or(values["TF_ROOT"], ".") + " -out=plan.cache"
		}
		filled[i] = fillIn(line, values)
	}
	return filled
}

func fillIn(text string, values map[string]string) string {
	// A value can name another variable.
	for range 5 {
		text = pipelineValue.ReplaceAllStringFunc(text, func(variable string) string {
			name := strings.Trim(variable, "${}")
			if name == "CI_PROJECT_DIR" {
				return sourcesDirectory
			}
			if value, stated := values[name]; stated {
				return value
			}
			return variable
		})
	}
	return text
}

// keeps reports whether the paths of a job's artifacts hold a file, or a
// directory where name ends with a slash.
func keeps(paths *yaml.Node, name string, values map[string]string) bool {
	if paths == nil {
		return false
	}
	return slices.ContainsFunc(paths.Content, func(item *yaml.Node) bool {
		kept := joinAzure(".", strings.Trim(fillIn(item.Value, values), `"'`))
		if kept == "." || kept == strings.TrimSuffix(name, "/") || strings.HasPrefix(name, kept+"/") {
			return true
		}
		if before, after, deep := strings.Cut(kept, "**/"); deep && strings.HasPrefix(name, before) {
			matched, _ := path.Match(path.Base(after), path.Base(name))
			return matched
		}
		matched, _ := path.Match(kept, name)
		return matched
	})
}

// requestRules reads whether a job runs for a merge request, and the paths one
// has to change for that, where every rule that adds the job names some.
func requestRules(top, job *yaml.Node) (runsOnMerge, []string) {
	rules := inherited(top, job, "rules", map[string]bool{})
	if rules == nil {
		only := inherited(top, job, "only", map[string]bool{})
		if only == nil {
			return runsNever, nil
		}
		if only.Kind == yaml.MappingNode {
			only = field(only, "refs")
		}
		if only != nil && (only.Value == "merge_requests" || slices.ContainsFunc(only.Content, func(ref *yaml.Node) bool { return ref.Value == "merge_requests" })) {
			return runsAlways, nil
		}
		return runsNever, nil
	}
	runs, narrowed := runsUnknown, true
	var changes []string
	for _, rule := range rules.Content {
		if when := field(rule, "when"); when != nil && when.Value == "never" || rule.Kind != yaml.MappingNode {
			continue
		}
		if condition := field(rule, "if"); condition != nil && !strings.Contains(strings.ToLower(condition.Value), "merge_request") {
			continue
		}
		runs = runsAlways
		paths := field(rule, "changes")
		if paths == nil || paths.Kind != yaml.SequenceNode {
			narrowed = false
			continue
		}
		for _, item := range paths.Content {
			if !slices.Contains(changes, item.Value) {
				changes = append(changes, item.Value)
			}
		}
	}
	if !narrowed {
		changes = nil
	}
	return runs, changes
}

// pricesOwnGitLabPlan reports whether the template prices the plan of a job
// there is, in place of making one. --out and --auth ask for a job of
// Costroid's own, and a template that has one stays with it. So does a
// repository with the manifests of a cluster, which one template reads beside
// its own plan.
func (f initFlags) pricesOwnGitLabPlan(repo repository) bool {
	if f.host != gitlabHost || f.agent != noAgent || f.out != "" || f.auth != "" {
		return false
	}
	if source, err := os.ReadFile(repo.file(filepath.FromSlash(initOut[gitlabHost]))); err == nil && gitlabPlanOf(repo.root, installTemplate{source: source}) != ownPlanName {
		return false
	}
	if deployedWith(repo.root) != "" || findTerraform(repo.root).terragrunt || len(findKubernetes(repo.root).deployments) > 0 {
		return false
	}
	return len(pipelineJobs(repo.root, runsAPlan)) > 0
}

// ownPlanLines are the lines of the GitLab template that name the jobs that
// plan, their stage and their files.
func ownPlanLines(jobs []gitlabJob) []recipeLine {
	if len(jobs) == 0 {
		return nil
	}
	var needs strings.Builder
	var files, changes []string
	stage, narrowed := "!reference [.costroid-plan, stage]", true
	needs.WriteString("  # The jobs that plan. One that a pipeline does not have is left out.\n  needs:\n")
	for _, job := range jobs {
		fmt.Fprintf(&needs, "    - job: %s\n      optional: true\n", plainYAML(job.name))
		if job.stage != "" && job.stage != templateStage {
			stage = plainYAML(job.stage)
		}
		for _, plan := range job.plans {
			if !slices.Contains(files, plan) {
				files = append(files, plan)
			}
		}
		narrowed = narrowed && len(job.changes) > 0
		changes = append(changes, job.changes...)
	}
	lines := []recipeLine{{ownJobLines, needs.String() + "  stage: " + stage}}
	if len(files) > 0 {
		lines = append(lines, recipeLine{planFilesLine, plainYAML(strings.Join(files, " "))})
	}
	if narrowed {
		const condition = `    - if: $COSTROID_AGENT == "none" && $COSTROID_PLAN == "own"` + "\n"
		var rule strings.Builder
		rule.WriteString(condition + "      changes:\n")
		for _, name := range changes {
			rule.WriteString("        - " + plainYAML(name) + "\n")
		}
		rule.WriteString("      when: always\n    # A change of nothing that is planned has nothing to price.\n" + condition + "      variables:\n        PLAN_FILES: \"\"")
		lines = append(lines, recipeLine{ownJobRule, rule.String()})
	}
	for i := range lines {
		lines[i].value = strings.ReplaceAll(lines[i].value, "$", "$$")
	}
	return lines
}

// ownGitLabToken is what is left in GitLab where a job there is makes the plan.
const ownGitLabToken = "Set COSTROID_GITLAB_TOKEN as a CI/CD variable, to a project access token with the role Reporter and the scope api, with the environment scope costroid-report. " + cli.Documentation + "/recipes#give-the-report-a-token says which token to use on GitLab.com's Free tier. GitLab's form selects Protect variable: clear it, because a merge request of an ordinary branch does not get a protected one. Merge requests need no label, and the push opens the first."

// printOwnJobs prints the lines that the jobs that plan still lack, and reports
// whether there are any.
func printOwnJobs(said io.Writer, root string, jobs []gitlabJob) bool {
	say := func(text string) { fmt.Fprint(said, "\n"+wrap(text, usageWidth)) }
	var listed []string
	for _, job := range jobs {
		listed = append(listed, job.name)
	}
	makes, one := "makes", "the plan that the job "
	if len(jobs) > 1 {
		makes, one = "make", "the plans that the jobs "
	}
	say("Costroid prices " + one + joinNames(listed) + " in " + gitlabCI + " " + makes + ", and gets no credential of your cloud. For a job of Costroid's own, which plans once more, pass --out " + initOut[gitlabHost] + ".")
	pasted := map[string]bool{}
	paste := func(where string, column int, lines ...string) {
		// Two jobs can take one script from a third.
		if text := where + strings.Join(lines, "\n"); !pasted[text] {
			pasted[text] = true
			say(where)
			printLines(said, column, lines)
		}
	}
	source, _ := os.ReadFile(filepath.Join(root, gitlabCI))
	named := planFilesLine.Match(source)
	for _, job := range jobs {
		job.printLacks(say, paste, named)
	}
	if len(pasted) == 0 {
		say(gitlabCI + " has the lines Costroid needs already, so there is nothing to paste.")
	}
	return len(pasted) > 0
}

// printLacks says what one job lacks. named is set where the pipeline names the
// files of the plans itself.
func (job gitlabJob) printLacks(say func(string), paste func(string, int, ...string), named bool) {
	if job.unsaved {
		say("The job " + job.name + " saves no plan. Add -out=plan.tfplan to its plan command.")
	}
	if job.unread && !named {
		paste("init cannot read from the script of "+job.name+" where its plan is saved. In place of infra/plan.tfplan, write the path of the file that -out names, from the repository's root. Under variables at the top of "+gitlabCI+":", 3, planFilesVariable+": infra/plan.tfplan")
	}
	if job.shared {
		say("The matrix of " + job.name + " saves several plans under one name, and Costroid reads one of them. Give each a name of its own, with a variable of the matrix in -out.")
	}
	if !job.shows && !job.called && job.script != nil {
		line := "- !reference [" + showScript + ", script]"
		switch {
		case job.script.Kind == yaml.SequenceNode && len(job.script.Content) > 0:
			paste("As the last line of the script of "+job.scriptOf+":", job.script.Column, line)
		default:
			paste("The script of "+job.scriptOf+" is one text. Make that text the first entry of a list, and this line the last:", job.column+2, line)
		}
	}
	if !job.kept {
		job.printArtifacts(paste)
	}
	switch job.runs {
	case runsNever:
		paste("The job "+job.name+" has no rules, and GitLab then runs it for branches and tags, not for merge requests. Under "+job.name+", for merge requests and the default branch:", job.column,
			"rules:", "  "+mergeRequestRule, "  - if: $CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH")
	case runsUnknown:
		paste("No rule of the job "+job.name+" names a merge request. If it does not run for one, add to its rules:", job.column+2, mergeRequestRule)
	}
}

// printArtifacts prints what keeps the plan for costroid:own.
func (job gitlabJob) printArtifacts(paste func(string, int, ...string)) {
	kept := []string{shownPlans}
	if job.shows {
		kept = job.plans
	}
	var items []string
	for _, plan := range kept {
		items = append(items, "- "+plainYAML(plan))
	}
	paths := field(job.artifacts, "paths")
	switch {
	case job.artifacts == nil && !job.shows:
		paste("Under "+job.name+", beside its script:", job.column, "artifacts: !reference ["+showScript+", artifacts]")
	case job.artifacts == nil:
		lines := []string{"artifacts:", "  access: none", "  expire_in: 1 hour", "  paths:"}
		for _, item := range items {
			lines = append(lines, "    "+item)
		}
		paste("Under "+job.name+", beside its script:", job.column, lines...)
	case paths == nil:
		lines := []string{"paths:"}
		for _, item := range items {
			lines = append(lines, "  "+item)
		}
		paste("Under the artifacts of "+job.artifactsOf+":", keyColumn(job.artifacts), lines...)
	default:
		paste("Under the paths of the artifacts of "+job.artifactsOf+":", paths.Column, items...)
	}
	if job.artifacts != nil && field(job.artifacts, "access") == nil {
		paste("A plan states each value in the clear. Where nobody downloads these artifacts by hand, close them to people too, under the artifacts of "+job.artifactsOf+":", keyColumn(job.artifacts), "access: none")
	}
}

// plainYAML is a text as YAML takes it, in quotes where a character of it means
// something there.
func plainYAML(value string) string {
	if !plainWords.MatchString(value) {
		return strconv.Quote(value)
	}
	return yamlText(value)
}

// withoutAliases puts what each alias names in its place, and the keys that a
// mapping merges with << beside its own. under holds the nodes around, which
// an alias in them can name.
func withoutAliases(node *yaml.Node, under map[*yaml.Node]bool) {
	under[node] = true
	defer delete(under, node)
	for i, child := range node.Content {
		if child.Kind == yaml.AliasNode && !under[child.Alias] {
			node.Content[i] = child.Alias
		}
		withoutAliases(node.Content[i], under)
	}
	if node.Kind != yaml.MappingNode {
		return
	}
	merged := field(node, "<<")
	if merged == nil {
		return
	}
	from := []*yaml.Node{merged}
	if merged.Kind == yaml.SequenceNode {
		from = merged.Content
	}
	for _, mapping := range from {
		for i := 0; mapping.Kind == yaml.MappingNode && i+1 < len(mapping.Content); i += 2 {
			if field(node, mapping.Content[i].Value) == nil {
				node.Content = append(node.Content, mapping.Content[i], mapping.Content[i+1])
			}
		}
	}
}

// unreadPlanLines name the jobs that make a plan that costroid:own cannot read.
// A job whose script does not say where the plan goes may keep it.
func unreadPlanLines(root string) []finding {
	var lines []finding
	for _, job := range gitlabPlanners(root) {
		if !job.unread && (!job.kept || !job.shows && !job.called) {
			lines = append(lines, warn("the job "+job.name+" in "+gitlabCI+" keeps no plan that costroid:own can read", "paste the lines that "+gitlabInitCommand+" prints into "+gitlabCI))
		}
	}
	return lines
}

// keyColumn is where the keys of a mapping stand. An empty one has none, and
// takes them two levels in, as a job's artifacts do.
func keyColumn(node *yaml.Node) int {
	const secondLevel = 5
	if len(node.Content) == 0 {
		return secondLevel
	}
	return node.Content[0].Column
}
