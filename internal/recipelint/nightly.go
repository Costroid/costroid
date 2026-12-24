package recipelint

import (
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// A job that brings a bill or sends counts runs every night, and it holds a
// secret that no pull request's code may reach. On GitHub heldAlone holds it to
// the default branch. GitLab CI and Azure Pipelines say the same in words of
// their own.

var (
	// gitLabByHand are the terms of a rule that start a job on a schedule or by
	// hand alone. Both read the pipeline of the branch they are started for.
	gitLabByHand = regexp.MustCompile(`^\$CI_PIPELINE_SOURCE (?:== "(?:schedule|web)"|=~ /\^(?:schedule|\((?:schedule\|web|web\|schedule)\))\$/)$`)
	// azureByHand and azureBranch are the same two terms of a condition.
	azureByHand = regexp.MustCompile(`^(?:in\(variables\['Build\.Reason'\](?:, ?'(?:Schedule|Manual)')+\)|eq\(variables\['Build\.Reason'\], ?'(?:Schedule|Manual)'\))$`)
	azureBranch = regexp.MustCompile(`^eq\(variables\['Build\.SourceBranch'\], ?'refs/heads/[^']+'\)$`)
	// azureSecret is a value read from one variable and nothing else.
	azureSecret = regexp.MustCompile(`^\$\([A-Za-z_][A-Za-z0-9_.]*\)$`)
)

const (
	// databaseVariable holds the database's address, with its password, in the
	// recipes that count.
	databaseVariable = "DATABASE_URL"
	gitLabBranch     = "$CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH"
	gitLabNightly    = `$CI_PIPELINE_SOURCE =~ /^(schedule|web)$/ && ` + gitLabBranch
	azureReasonTerm  = "in(variables['Build.Reason'], 'Schedule', 'Manual')"
	azureBranchTerm  = "eq(variables['Build.SourceBranch'], 'refs/heads/main')"
)

// nightlyHold is what a job that runs script is held for, where it brings a
// bill or sends counts.
func nightlyHold(script string) (hold, bool) {
	switch {
	case billCommand.MatchString(script):
		return billHold, true
	case runsUnits(script):
		return unitsHold, true
	}
	return hold{}, false
}

// gitlabHeldAlone holds a job of GitLab CI, and each job it takes files from,
// to the default branch, to a schedule or a start by hand, and to an
// environment that its variables can be limited to.
func (l *linter) gitlabHeldAlone(root *yaml.Node, job entry, members []*yaml.Node, held hold) {
	l.gitlabHeld(root, job, members, held, "the job "+held.does)
	for _, need := range sequence(firstField(members, "needs")) {
		name := need.Value
		if need.Kind == yaml.MappingNode {
			name = scalarField(need, "job")
		}
		for _, other := range entries(root) {
			if other.key.Value == name {
				l.gitlabHeld(root, other, chain(root, other.value), held, "the job "+job.key.Value+" takes this one's files and "+held.does)
			}
		}
	}
}

func (l *linter) gitlabHeld(root *yaml.Node, job entry, members []*yaml.Node, held hold, why string) {
	rules := sequence(firstField(members, "rules"))
	runs := slices.DeleteFunc(slices.Clone(rules), func(rule *yaml.Node) bool { return scalarField(rule, "when") == "never" })
	if len(runs) == 0 || slices.ContainsFunc(runs, func(rule *yaml.Node) bool { return !gitLabDefaultBranch(scalarField(rule, "if")) }) {
		l.add(job.key, held.rule, "%s, and %s: each rule that starts it must be held to %s", why, held.secret, gitLabNightly)
	}
	if environmentName(members) == "" {
		l.add(job.key, held.rule, "%s and names no environment: a variable limited to none reaches every job of the default branch", why)
	}
	if len(agentsNamed(jobBody(members))) > 0 {
		l.add(job.key, held.rule, "a job that %s runs no agent, which could take the secret", held.does)
	}
	value := mergeVariables(variableLayers(root, members)...)
	for _, name := range slices.Compact(append([]string{databaseVariable, platformTokenVariable}, held.variables...)) {
		if value[name] != "" && !oneSecret.MatchString(value[name]) {
			l.add(job.key, held.rule, "%s is written in the file: keep it in a protected and masked variable of the project", name)
		}
	}
}

// gitLabDefaultBranch reports a rule's if that starts a job for the default
// branch alone, on a schedule or by hand.
func gitLabDefaultBranch(condition string) bool {
	terms, joined := conjuncts(strings.Join(strings.Fields(condition), " "))
	return joined && slices.Contains(terms, gitLabBranch) && slices.ContainsFunc(terms, gitLabByHand.MatchString)
}

// azureHeldAlone holds a job of Azure Pipelines to the default branch, to a
// schedule or a start by hand, and its secret to a variable group, the one
// place that a branch can be refused at.
func (l *linter) azureHeldAlone(root, name, job *yaml.Node, steps []*yaml.Node, held hold) {
	if pull := field(root, "pr"); pull == nil || pull.Value != "none" {
		l.add(firstOf(pull, root), held.rule, "a pipeline that %s sets pr to none: %s, and a pull request's code could take it", held.does, held.secret)
	}
	terms := azureTerms(scalarField(job, "condition"))
	if !slices.ContainsFunc(terms, azureByHand.MatchString) || !slices.ContainsFunc(terms, azureBranch.MatchString) {
		l.add(name, held.rule, "the job %s and its condition must hold it to the default branch: join %s and %s with and()", held.does, azureReasonTerm, azureBranchTerm)
	}
	if !slices.ContainsFunc(azureCredentials(job), func(key *yaml.Node) bool { return key.Value == "group" }) {
		l.add(name, held.rule, "the job %s and names no variable group: a build of any branch reads a pipeline's own variable, and a group can admit the default branch alone", held.does)
	}
	for _, step := range steps {
		script := azureScriptOf(step).Value
		if len(agentsNamed(script)) > 0 {
			l.add(step, held.rule, "a job that %s runs no agent, which could take the secret", held.does)
		}
		if own, found := nightlyHold(script); !found || own.rule != held.rule {
			continue
		}
		var given *yaml.Node
		for _, variable := range held.variables {
			given = firstOf(given, field(field(step, "env"), variable))
		}
		if given == nil || !azureSecret.MatchString(strings.TrimSpace(given.Value)) {
			l.add(firstOf(given, step), held.rule, "the step that %s must set %s in its env to one secret of the group, such as $(%s)", held.does, strings.Join(held.variables, " or "), held.variables[0])
		}
	}
}

// azureTerms splits a condition that joins its terms with and(). It answers
// none for any other condition.
func azureTerms(condition string) []string {
	condition = strings.Join(strings.Fields(condition), " ")
	inner, joined := strings.CutPrefix(condition, "and(")
	inner, closed := strings.CutSuffix(inner, ")")
	if !joined || !closed {
		return nil
	}
	var terms []string
	depth, quoted, start := 0, false, 0
	for i := range len(inner) {
		switch c := inner[i]; {
		case c == '\'':
			quoted = !quoted
		case quoted:
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			if depth--; depth < 0 {
				// The parenthesis that opened after and closes here, so
				// something else follows it.
				return nil
			}
		case c == ',' && depth == 0:
			terms = append(terms, strings.TrimSpace(inner[start:i]))
			start = i + 1
		}
	}
	return append(terms, strings.TrimSpace(inner[start:]))
}
