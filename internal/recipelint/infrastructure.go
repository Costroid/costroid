package recipelint

import (
	"cmp"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// RuleInfrastructureFile names a step of Costroid's action whose estimate
// inputs do nothing or cannot work: another estimate input without
// infrastructure-file or infrastructure-plan, both of them, either on a stage
// that keeps no rows, a source name the command refuses, an optional setting
// that is neither true nor false, a format the action does not read, a
// currency where the format states its own or none where it states none, a
// format or currency beside a plan, prices without one, one side of the
// Kubernetes manifests alone, or projects whose rows the report cannot tell
// apart or does not read.
const RuleInfrastructureFile = "infrastructure-file"

const (
	infrastructureFileInput     = "infrastructure-file"
	infrastructureSourceInput   = "infrastructure-source"
	infrastructureOptionalInput = "infrastructure-optional"
	infrastructureFormatInput   = "infrastructure-format"
	infrastructureCurrencyInput = "infrastructure-currency"
	infrastructurePlanInput     = "infrastructure-plan"
	infrastructurePricesInput   = "infrastructure-prices"
	infrastructureProjectInput  = "infrastructure-project"
	manifestsBeforeInput        = "manifests-before"
	manifestsAfterInput         = "manifests-after"
	planResultInput             = "plan-result"
)

// The formats infrastructure-format names.
const (
	focusFormat        = "focus"
	hcpTerraformFormat = "hcp-terraform"
)

// sourceName is the rule costroid ingest-run --source holds a name to.
var sourceName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// rowStages are the stages that keep rows: the agent's, which an estimate
// joins, or in stage estimate the estimate's alone.
var rowStages = map[string]bool{"run": true, "read": true, estimateStage: true, "all": true}

// estimateStage is the stage that keeps an estimate's rows and reads no agent.
const estimateStage = "estimate"

// estimateGap is one way a step's estimate inputs fail, with the node to name.
type estimateGap struct {
	node    *yaml.Node
	message string
}

// estimateGaps lists what is wrong with a Costroid action step's estimate
// inputs. A value that is one expression is not read.
func estimateGaps(step *yaml.Node) []estimateGap {
	stage := costroidStage(step)
	if stage == "" {
		return nil
	}
	with := field(step, "with")
	file, plan := set(field(with, infrastructureFileInput)), set(field(with, infrastructurePlanInput))
	gaps := manifestGaps(with, stage)
	switch {
	case file == nil && plan == nil && set(field(with, manifestsAfterInput)) != nil:
		return gaps
	case file == nil && plan == nil:
		if stage == estimateStage {
			return append(gaps, estimateGap{step, "stage estimate reads infrastructure-plan, infrastructure-file or manifests-after, and none is set, so the step fails: set infrastructure-plan to the plan your plan step saves"})
		}
		for _, name := range []string{infrastructureFormatInput, infrastructureCurrencyInput, infrastructureSourceInput, infrastructureOptionalInput, infrastructurePricesInput, infrastructureProjectInput} {
			if input := field(with, name); input != nil {
				gaps = append(gaps, estimateGap{input, name + " is set and neither infrastructure-file nor infrastructure-plan is, so no estimate is read: set infrastructure-plan to the plan your plan step saves"})
			}
		}
		return gaps
	case file != nil && plan != nil:
		return append(gaps, estimateGap{plan, "infrastructure-file and infrastructure-plan are both set, so the step fails: each is an estimate of the same change, so keep one"})
	case plan != nil:
		if !rowStages[stage] {
			gaps = append(gaps, estimateGap{plan, "infrastructure-plan is set on stage " + stage + ", which keeps no rows, so the estimate never reaches the report: set it on the step whose stage is run, read or estimate"})
		}
		for _, name := range []string{infrastructureFormatInput, infrastructureCurrencyInput} {
			if input := field(with, name); input != nil {
				gaps = append(gaps, estimateGap{input, name + " is for infrastructure-file, and a plan's rows state the price list's own currency, so it does nothing: remove it"})
			}
		}
		if project := set(field(with, infrastructureProjectInput)); project != nil && stage != estimateStage {
			gaps = append(gaps, estimateGap{project, "infrastructure-project is for stage estimate, and stage " + stage + " keeps one file of rows whatever it says, so it does nothing: remove it"})
		}
		return append(gaps, sourceGaps(with)...)
	}
	if project := set(field(with, infrastructureProjectInput)); project != nil {
		gaps = append(gaps, estimateGap{project, "infrastructure-project names the project of infrastructure-plan, and the rows of infrastructure-file name none, so the step fails: remove it"})
	}
	if !rowStages[stage] {
		gaps = append(gaps, estimateGap{file, "infrastructure-file is set on stage " + stage + ", which keeps no rows, so the estimate never reaches the report: set it on the step whose stage is run, read or estimate"})
	}
	if prices := field(with, infrastructurePricesInput); prices != nil {
		gaps = append(gaps, estimateGap{prices, "infrastructure-prices is for infrastructure-plan, so it does nothing beside infrastructure-file: remove it"})
	}
	gaps = append(gaps, sourceGaps(with)...)
	return append(gaps, formatGaps(with, file)...)
}

// manifestGaps lists what is wrong with a step's Kubernetes manifests.
func manifestGaps(with *yaml.Node, stage string) []estimateGap {
	before, after := set(field(with, manifestsBeforeInput)), set(field(with, manifestsAfterInput))
	switch {
	case after == nil && before != nil:
		return []estimateGap{{before, "manifests-before is set and manifests-after is not, so no manifests are read: set manifests-after to the manifests of the change"}}
	case after != nil && before == nil:
		return []estimateGap{{after, "manifests-after is set and manifests-before is not, so the step fails: set it to the manifests of the base commit"}}
	case after != nil && !rowStages[stage]:
		return []estimateGap{{after, "manifests-after is set on stage " + stage + ", which keeps no rows, so nothing of it reaches the report: set it on the step whose stage is run, read or estimate"}}
	}
	return nil
}

// projectGaps lists what parts the plans of a job from the report: jobs of a
// matrix that keep their rows under one name, of which GitHub takes the first
// alone, a job that does so beside the agent's, and a job that reads the rows and
// is not told that each project has its own.
func projectGaps(root, job *yaml.Node) []estimateGap {
	estimates, projects, agents := 0, 0, 0
	for _, other := range entries(field(root, "jobs")) {
		for _, step := range sequence(field(other.value, "steps")) {
			switch costroidStage(step) {
			case "run", "read":
				agents++
				continue
			case estimateStage:
			default:
				continue
			}
			estimates++
			if set(field(field(step, "with"), infrastructureProjectInput)) != nil {
				projects++
			}
		}
	}
	var gaps []estimateGap
	reads := func(at, with *yaml.Node) {
		result := set(field(with, planResultInput))
		switch {
		case result == nil && projects > 0:
			gaps = append(gaps, estimateGap{at, "a step of this workflow sets infrastructure-project, so each project's rows are kept apart, and this job reads none of them: set plan-result to that job's result, such as ${{ needs.plan.result }}"})
		case result != nil && estimates > 0 && projects == 0:
			gaps = append(gaps, estimateGap{result, "plan-result has this job read the rows of each project, and no step of this workflow sets infrastructure-project, so it finds none: set it on the step whose stage is estimate, or remove plan-result"})
		}
	}
	if callsReportWorkflow(job) {
		reads(field(job, "uses"), field(job, "with"))
	}
	for _, step := range sequence(field(job, "steps")) {
		switch with := field(step, "with"); costroidStage(step) {
		case "report", "ingest":
			reads(step, with)
		case estimateStage:
			if set(field(with, infrastructureProjectInput)) != nil {
				continue
			}
			if agents > 0 {
				gaps = append(gaps, estimateGap{step, "the agent's job keeps its rows under the same name, and GitHub takes the first alone: set infrastructure-project to what the job plans, such as its directory, and plan-result on the report"})
			}
			if field(field(job, "strategy"), "matrix") != nil {
				gaps = append(gaps, estimateGap{step, "each job of the matrix keeps its rows under one name, and GitHub takes the first alone: set infrastructure-project to what tells the jobs apart, such as ${{ matrix.directory }}"})
			}
		}
	}
	return gaps
}

// set is an input that is there and not empty, or nil.
func set(input *yaml.Node) *yaml.Node {
	if input == nil || strings.TrimSpace(input.Value) == "" {
		return nil
	}
	return input
}

// sourceGaps lists what is wrong with a step's infrastructure-source and
// infrastructure-optional. A value that is one expression is not read.
func sourceGaps(with *yaml.Node) []estimateGap {
	var gaps []estimateGap
	if source := field(with, infrastructureSourceInput); source != nil && !wholeExpression.MatchString(source.Value) && (len(source.Value) > 64 || !sourceName.MatchString(source.Value)) {
		gaps = append(gaps, estimateGap{source, "infrastructure-source takes 1 to 64 lower-case letters, digits and single hyphens, so the step fails: name the estimator, such as hcp-terraform"})
	}
	if optional := field(with, infrastructureOptionalInput); optional != nil && !wholeExpression.MatchString(optional.Value) && optional.Value != "true" && optional.Value != "false" {
		gaps = append(gaps, estimateGap{optional, "infrastructure-optional is neither true nor false, so the step fails: write true to let a fork's pull request run without the file"})
	}
	return gaps
}

// formatGaps lists what is wrong with a step's infrastructure-format and
// infrastructure-currency: a format the action does not read, a currency
// beside a FOCUS file, which states its own, or no currency beside an HCP
// Terraform estimate, which states none. A value that is one expression is
// not read.
func formatGaps(with, file *yaml.Node) []estimateGap {
	format, currency := field(with, infrastructureFormatInput), field(with, infrastructureCurrencyInput)
	name := focusFormat
	if format != nil {
		if wholeExpression.MatchString(format.Value) {
			return nil
		}
		name = format.Value
	}
	stated := currency != nil && strings.TrimSpace(currency.Value) != ""
	switch {
	case name != focusFormat && name != hcpTerraformFormat:
		return []estimateGap{{format, "infrastructure-format is neither focus nor hcp-terraform, so the step fails: write the format of the file your estimator step writes"}}
	case name == focusFormat && stated:
		return []estimateGap{{currency, "infrastructure-currency is set beside a FOCUS cost file, which states BillingCurrency on every row, so the step fails: set infrastructure-format to hcp-terraform, or remove the currency"}}
	case name == hcpTerraformFormat && !stated:
		return []estimateGap{{cmp.Or(currency, format, file), "infrastructure-format is hcp-terraform and infrastructure-currency is not set, so the step fails: HCP Terraform states no currency, so state the one its estimates are in, such as USD"}}
	}
	return nil
}

// estimateInputs holds each of a job's Costroid action steps to its estimate
// inputs, as a finding, and notes the hosts the job's plan lacks.
func (l *linter) estimateInputs(root, job *yaml.Node) {
	for _, step := range sequence(field(job, "steps")) {
		for _, gap := range estimateGaps(step) {
			l.add(gap.node, RuleInfrastructureFile, "%s", gap.message)
		}
	}
	for _, gap := range projectGaps(root, job) {
		l.add(gap.node, RuleInfrastructureFile, "%s", gap.message)
	}
	for _, gap := range planHostGaps(root, job) {
		l.note(gap.node, RulePlanHosts, "%s", gap.message)
	}
}

// customerEstimateInputs holds a team's Costroid action steps to their
// estimate inputs, as notes: a wrong input costs the estimate, never money.
func (l *linter) customerEstimateInputs(root, job *yaml.Node) {
	for _, step := range sequence(field(job, "steps")) {
		for _, gap := range estimateGaps(step) {
			l.flag(gap.node, Note, RuleInfrastructureFile, "%s", gap.message)
		}
	}
	for _, gap := range projectGaps(root, job) {
		l.flag(gap.node, Note, RuleInfrastructureFile, "%s", gap.message)
	}
	for _, gap := range planHostGaps(root, job) {
		l.flag(gap.node, Note, RulePlanHosts, "%s", gap.message)
	}
}
