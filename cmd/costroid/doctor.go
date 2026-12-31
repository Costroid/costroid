package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/config"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/recipelint"
	"github.com/Costroid/costroid/internal/run"
	"go.yaml.in/yaml/v3"
)

var doctorHelp = cli.Page{
	Command: "doctor",
	Summary: `doctor checks a repository, from its root, before a pull request runs
Costroid: this binary's release, costroid.yml, the workflows and their pins,
the agents and keys on this machine, and the repository's secrets and
variables.`,
	Usage:    []string{"costroid doctor [--ci] [--json]"},
	Examples: []string{"costroid doctor", "costroid doctor --ci", "costroid doctor --json"},
	Flags: []cli.Row{
		{"--ci", "add the checks only a GitHub Actions job can make"},
		{"--json", "print the checks as one JSON object"},
	},
	Sections: []cli.Section{
		{Heading: "What it prints", Body: []cli.Block{cli.Text(`It prints one line per check: ok, warn or fail, the fact and, after
warn or fail, the fix. It reads secret names through gh secret list when gh is
on PATH, and those of the environment a job names through gh secret list
--env. It never prints a secret's value, prefix or length.

--json prints one object on stdout in their place, costroid.doctor/0.1: each
check's status and line, and the count of each status. https://docs.costroid.com/output
describes the object.`)}},
		{Heading: "On GitLab, and outside a repository", Body: []cli.Block{cli.Text(`On GitLab it checks the template that installs Costroid, .gitlab/costroid.yml
or a local file .gitlab-ci.yml includes, and its pins, in place of the
workflows. It reads no CI/CD variable there and runs no gh. Outside a git
repository it checks this machine alone, and says so in a fail line.

On Azure DevOps it checks the pipeline that installs Costroid,
.azuredevops/costroid.yml or a file it finds beside it, in .azure-pipelines or
under a name that starts azure-pipelines, with its pins and the settings that
are not yours yet. It reads nothing in the project there, and names what the
project needs.

In a clone from a GitHub Enterprise Server it names what a workflow asks for
that a server does not have, and asks the server for its version with no token,
to see whether this machine trusts its certificate.

Where none of these installs Costroid and a Jenkinsfile does, it checks that
file the same way: costroid.jenkinsfile, or one it finds at the root, in jenkins
or in .jenkins. It reads nothing on the Jenkins server.`)}},
		{Heading: "Costroid Platform", Body: []cli.Block{cli.Text(`With COSTROID_PLATFORM_URL set in the shell, doctor asks Costroid Platform for
the scopes of the integration token in COSTROID_PLATFORM_TOKEN and for the
binding of the repository's owner. It names the token by that variable alone.`)}},
		{Heading: "In a workflow job", Body: []cli.Block{cli.Text(`--ci runs it as a step of a GitHub Actions job, and adds what only the job
sees: the event, whether the head is a fork, the OIDC token and the job's
declared permissions.`)}},
	},
	Environment: []cli.Block{cli.Rows{
		{platformVariable, "Costroid Platform's origin; when set, doctor asks the platform"},
		{platformTokenVariable, "the integration token whose scopes doctor asks for"},
		{"GITHUB_*", "with --ci, what GitHub Actions sets about the job"},
	}},
	Exits: []cli.Row{
		{"0", "no fail"},
		{"1", "a fail"},
		cli.UsageExit,
		{"125", "costroid could not run the checks"},
	},
	Docs: "troubleshooting",
}.String()

// verdict is how one check ended.
type verdict string

const (
	verdictOK   verdict = "ok"
	verdictWarn verdict = "warn"
	verdictFail verdict = "fail"
)

// finding is one line of doctor's table. fix is empty on an ok line.
type finding struct {
	verdict   verdict
	fact, fix string
}

func (f finding) String() string {
	if f.fix == "" {
		return string(f.verdict) + ": " + f.fact
	}
	return string(f.verdict) + ": " + f.fact + ": " + f.fix
}

func ok(format string, args ...any) finding {
	return finding{verdict: verdictOK, fact: fmt.Sprintf(format, args...)}
}

func warn(fact, fix string) finding { return finding{verdict: verdictWarn, fact: fact, fix: fix} }

func fail(fact, fix string) finding { return finding{verdict: verdictFail, fact: fact, fix: fix} }

// doctorHost is what doctor reads outside the repository's files: the
// environment, the programs on PATH and their output, and Costroid Platform.
// Tests replace each.
type doctorHost struct {
	getenv   func(string) string
	lookPath func(string) (string, error)
	// output runs a program in dir and returns its stdout.
	output func(ctx context.Context, dir, name string, args ...string) ([]byte, error)
	// client asks Costroid Platform about the integration token.
	client *http.Client
	now    func() time.Time
}

// doctorTimeout bounds each program doctor runs.
const doctorTimeout = 30 * time.Second

func runOutput(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, doctorTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, name, args...)
	command.Dir = dir
	out, err := command.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return out, fmt.Errorf("%s exited %d: %s", name, exit.ExitCode(), firstLineOf(string(exit.Stderr)))
	}
	return out, err
}

// askingGitHub is output with one line said on stderr before the first run of
// gh, which waits on GitHub. --quiet drops the line.
func askingGitHub(output func(ctx context.Context, dir, name string, args ...string) ([]byte, error), stderr io.Writer) func(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	var once sync.Once
	return func(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
		if name == "gh" {
			once.Do(func() { cli.Say(stderr, "costroid: asking GitHub through gh\n") })
		}
		return output(ctx, dir, name, args...)
	}
}

func firstLineOf(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return line
}

// doctorCommand asks the platform with a client that follows no redirect, so
// the token reaches only the origin named, as connect's does.
func doctorCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	client := &http.Client{
		Timeout:       doctorTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	host := doctorHost{getenv: os.Getenv, lookPath: exec.LookPath, output: askingGitHub(runOutput, stderr), client: asking(client, stderr), now: time.Now}
	return doctor(ctx, ".", buildInfo{version: version, commit: commit}, host, args, stdout, stderr)
}

// doctorSchema names the object doctor --json prints.
const doctorSchema = "costroid.doctor/0.1"

// checkup is what doctor found: costroid.doctor/0.1. A check's line is the
// line doctor prints for it.
type checkup struct {
	Schema string        `json:"schema"`
	Checks []doctorCheck `json:"checks"`
	Count  doctorCount   `json:"count"`
}

type doctorCheck struct {
	Status verdict `json:"status"`
	Line   string  `json:"line"`
}

type doctorCount struct {
	Fail int `json:"fail"`
	Warn int `json:"warn"`
	OK   int `json:"ok"`
}

// doctor checks the repository at root and prints its table.
func doctor(ctx context.Context, root string, build buildInfo, host doctorHost, args []string, stdout, stderr io.Writer) int {
	set := flag.NewFlagSet("doctor", flag.ContinueOnError)
	ci := set.Bool("ci", false, "add the checks only a GitHub Actions job can make")
	asJSON := set.Bool("json", false, "print the checks as one JSON object")
	err := parseFlags(set, args, doctorHelp, stdout, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err == nil && set.NArg() > 0 {
		err = fmt.Errorf("unexpected %q: doctor takes no path, and reads the repository it runs in", set.Arg(0))
	}
	if err != nil {
		return cli.Fail(stderr, cli.Mistaken("doctor", err))
	}
	if *ci && host.getenv("GITHUB_ACTIONS") != "true" {
		return cli.Fail(stderr, errors.New("--ci runs as a step of a GitHub Actions job, and GITHUB_ACTIONS is not true here"))
	}
	lines, on, err := examine(ctx, root, build, host, *ci)
	if err != nil {
		return cli.Fail(stderr, cli.File(err))
	}
	found := checkup{Schema: doctorSchema, Checks: []doctorCheck{}}
	for _, line := range lines {
		found.Checks = append(found.Checks, doctorCheck{Status: line.verdict, Line: line.String()})
		switch line.verdict {
		case verdictFail:
			found.Count.Fail++
		case verdictWarn:
			found.Count.Warn++
		default:
			found.Count.OK++
		}
	}
	if *asJSON {
		if err := printObject(stdout, found); err != nil {
			return cli.Fail(stderr, err)
		}
	} else {
		// A check is one line, in the object and wherever a program reads
		// the checks. At a terminal it is wrapped for the person there, with
		// its state as the first word of the check.
		wrapped := cli.AtTerminal(stdout)
		for _, check := range found.Checks {
			line := check.Line
			if wrapped {
				line = cli.Hang(line)
			}
			fmt.Fprintln(stdout, line)
		}
		fmt.Fprintf(stdout, "costroid: doctor: %d fail, %d warn, %d ok\n", found.Count.Fail, found.Count.Warn, found.Count.OK)
	}
	if found.Count.Fail > 0 {
		return exitRejected
	}
	if found.Count.Warn == 0 && !*ci {
		next := nextAfterDoctor
		switch on {
		case gitlabHost:
			next = nextAfterDoctorOnGitLab
		case azureHost:
			next = nextAfterDoctorOnAzure
		case jenkinsCI:
			next = nextAfterDoctorOnJenkins
		}
		cli.Say(stderr, "%s\n", next)
	}
	return 0
}

// examine runs every check in the order the table prints them, and says
// which host the repository runs Costroid on. It reads the repository that
// holds root from its top. Outside a git repository it checks this machine
// alone. On GitLab and Azure DevOps it reads the templates that install
// Costroid in place of the workflows, and never runs gh. A repository that
// Jenkins checks is read the same way.
func examine(ctx context.Context, root string, build buildInfo, host doctorHost, ci bool) ([]finding, string, error) {
	root, outside := workingTree(ctx, root, host)
	if outside {
		ended, err := endedLines(root, nil, host.now())
		if err != nil {
			return nil, "", err
		}
		lines := append([]finding{releaseLine(build, nil, nil)}, ended...)
		lines = append(lines, fail("this directory is in no git repository, so doctor checked only this machine", "run doctor at the root of your repository"))
		return append(lines, machineLines(ctx, root, host, agentsRun(nil, nil))...), "", nil
	}
	flows, err := readWorkflows(root)
	if err != nil {
		return nil, "", err
	}
	templates, on, err := templatesOn(ctx, root, host, flows)
	if err != nil {
		return nil, "", err
	}
	ended, err := endedLines(root, flows, host.now())
	if err != nil {
		return nil, "", err
	}
	lines := append([]finding{releaseLine(build, flows, templates)}, ended...)
	settings, err := configLines(root)
	if err != nil {
		return nil, "", err
	}
	lines = append(lines, settings...)
	if on == githubHost {
		lines = append(lines, workflowLines(root, flows)...)
		lines = append(lines, workflowSettingLines(root, flows)...)
		models, err := modelLines(root, flows)
		if err != nil {
			return nil, "", err
		}
		lines = append(lines, models...)
	}
	address := ""
	if on == serverHost {
		address = originAddress(ctx, root, host)
		lines = append(lines, serverWorkflowLines(root, flows, templates, address)...)
	}
	lines = append(lines, templateLines(root, templates, on)...)
	lines = append(lines, installHostsLine(flows, templates, on)...)
	agents := agentsRun(flows, templates)
	lines = append(lines, machineLines(ctx, root, host, agents)...)
	switch on {
	case gitlabHost:
		lines = append(lines, gitlabVariableLines(root, templates)...)
	case azureHost:
		lines = append(lines, azureSettingLines(root, templates)...)
	case jenkinsCI:
		lines = append(lines, jenkinsLines(root, templates)...)
	case serverHost:
		lines = append(lines, serverLines(ctx, host, address)...)
		lines = append(lines, repositoryLines(ctx, root, host, flows)...)
	default:
		lines = append(lines, repositoryLines(ctx, root, host, flows)...)
	}
	lines = append(lines, platformLines(ctx, root, host, on)...)
	if ci {
		lines = append(lines, jobLines(root, host)...)
	}
	return lines, on, nil
}

// machineLines check the agents and the keys on this machine.
func machineLines(ctx context.Context, root string, host doctorHost, agents []localAgent) []finding {
	var lines []finding
	for _, agent := range agents {
		lines = append(lines, agentLine(ctx, root, host, agent))
	}
	return append(lines, keyLines(host, agents)...)
}

// workingTree asks git for the top of the working tree that holds dir, and
// whether dir is outside every working tree. doctor reads the repository from
// its top, so that it finds costroid.yml and the workflows from any directory
// in it. Without git on PATH doctor cannot tell, and reads dir as the top.
func workingTree(ctx context.Context, dir string, host doctorHost) (top string, outside bool) {
	path, err := host.lookPath("git")
	if err != nil {
		return dir, false
	}
	out, err := host.output(ctx, dir, path, "rev-parse", "--show-toplevel")
	if err != nil {
		return dir, strings.Contains(err.Error(), notARepository)
	}
	if top := strings.TrimSpace(string(out)); filepath.IsAbs(top) {
		return top, false
	}
	return dir, false
}

// notARepository is what git and gh print outside a working tree.
const notARepository = "not a git repository"

// workflow is one file under .github/workflows and what doctor reads from it.
type workflow struct {
	path   string
	source []byte
	root   *yaml.Node
	// costroid lists the refs of Costroid's action the file calls, with the
	// release each records.
	costroid []costroidRef
	// agent is set when the file starts a coding agent.
	agent bool
	// action is the agent's own action the file calls, by the name init's
	// --agent takes, or empty.
	action string
	// installs is set when the file installs Costroid itself, as the workflow for
	// a GitHub Enterprise Server does.
	installs bool
}

type costroidRef struct {
	line                 int
	action, ref, release string
}

var (
	costroidUses = regexp.MustCompile(`(?i)^(costroid/costroid/action|costroid/costroid-action)@(.*)$`)
	recordedPin  = regexp.MustCompile(`^#\s*v?([0-9]+\.[0-9]+\.[0-9]+\S*)`)
	agentVersion = regexp.MustCompile(`[0-9]+\.[0-9]+\.[0-9]+[0-9A-Za-z.-]*`)
)

// readWorkflows reads every workflow GitHub would run: the YAML files at the
// top of .github/workflows.
func readWorkflows(root string) ([]workflow, error) {
	entries, err := os.ReadDir(filepath.Join(root, defaultWorkflows))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", defaultWorkflows, err)
	}
	var flows []workflow
	for _, entry := range entries {
		extension := filepath.Ext(entry.Name())
		if entry.IsDir() || extension != ".yml" && extension != ".yaml" {
			continue
		}
		name := filepath.ToSlash(filepath.Join(defaultWorkflows, entry.Name()))
		source, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		flows = append(flows, readWorkflow(name, source))
	}
	return flows, nil
}

func readWorkflow(name string, source []byte) workflow {
	flow := workflow{path: name, source: source, agent: recipelint.LintCustomer(name, source).Agents > 0}
	var document yaml.Node
	if yaml.Unmarshal(source, &document) != nil || len(document.Content) == 0 {
		return flow
	}
	flow.root = document.Content[0]
	recipelint.Uses(flow.root, func(key, value *yaml.Node) {
		for _, action := range agentActions {
			if flow.action == "" && strings.HasPrefix(value.Value, action.uses+"@") {
				flow.action = action.agent
			}
		}
		if match := costroidUses.FindStringSubmatch(value.Value); match != nil {
			comment := value.LineComment
			if comment == "" {
				comment = key.LineComment
			}
			pin := costroidRef{line: value.Line, action: match[1], ref: match[2]}
			if recorded := recordedPin.FindStringSubmatch(comment); recorded != nil {
				pin.release = recorded[1]
			}
			flow.costroid = append(flow.costroid, pin)
		}
	})
	flow.installs = len(flow.costroid) == 0 && installsVersion.Match(source) && installsCommit.Match(source)
	return flow
}

// releaseLine states this binary's release beside the releases the
// workflows and the templates pin.
func releaseLine(build buildInfo, flows []workflow, templates []installTemplate) finding {
	if !releaseVersion.MatchString(build.version) {
		return warn("costroid "+build.version+" is a development build, which belongs to no release", "install a release, as https://docs.costroid.com/install shows")
	}
	have := strings.TrimPrefix(build.version, "v")
	pinsOther := func(path string, line int, release string) finding {
		if laterRelease(have, release) {
			return warn(fmt.Sprintf("costroid %s is newer than %s, which %s:%d pins", have, release, path, line),
				"to move the pin, run the costroid init command that wrote the file again with --force and put back the lines you had changed, as https://docs.costroid.com/upgrade shows, or install "+release)
		}
		return warn(fmt.Sprintf("costroid %s, and %s:%d pins %s", have, path, line, release),
			"install "+release+", the release the workflow runs, as https://docs.costroid.com/install shows")
	}
	for _, flow := range flows {
		for _, pin := range flow.costroid {
			if pin.release != "" && pin.release != have {
				return pinsOther(flow.path, pin.line, pin.release)
			}
		}
	}
	for _, template := range templates {
		if release := template.version.value; release != "" && release != have {
			return pinsOther(template.path, template.version.line, release)
		}
	}
	return ok("costroid %s", have)
}

// laterRelease reports whether release a comes after release b, in the order
// of Semantic Versioning: 1.0.0-alpha.10 comes after 1.0.0-alpha.9 and before
// 1.0.0.
func laterRelease(a, b string) bool {
	numbersA, stageA, earlyA := strings.Cut(strings.TrimPrefix(a, "v"), "-")
	numbersB, stageB, earlyB := strings.Cut(strings.TrimPrefix(b, "v"), "-")
	if order := comparePoints(numbersA, numbersB); order != 0 {
		return order > 0
	}
	if earlyA != earlyB {
		return earlyB
	}
	return comparePoints(stageA, stageB) > 0
}

// comparePoints orders two texts part by part, where points part them. Two
// numbers compare as numbers, a number comes before a word, and a text that
// goes on comes after the one that ends.
func comparePoints(a, b string) int {
	return slices.CompareFunc(strings.Split(a, "."), strings.Split(b, "."), func(a, b string) int {
		numberA, errA := strconv.Atoi(a)
		numberB, errB := strconv.Atoi(b)
		switch {
		case errA == nil && errB == nil:
			return cmp.Compare(numberA, numberB)
		case errA == nil:
			return -1
		case errB == nil:
			return 1
		}
		return cmp.Compare(a, b)
	})
}

// configLines holds costroid.yml to its schema, as costroid validate does.
func configLines(root string) ([]finding, error) {
	data, err := os.ReadFile(filepath.Join(root, configFile))
	if errors.Is(err, fs.ErrNotExist) {
		return []finding{ok("%s: no file, so the defaults apply", configFile)}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", configFile, err)
	}
	problems, err := config.Validate(data)
	if err != nil {
		return nil, err
	}
	if len(problems) == 0 {
		return []finding{ok("%s: valid", configFile)}, nil
	}
	var lines []finding
	for _, problem := range problems {
		lines = append(lines, fail(configFile+": "+problem.String(), "https://docs.costroid.com/configuration lists each key"))
	}
	return lines, nil
}

// workflowLines judges the workflows as costroid lint does, checks each pin
// of Costroid's action, and finds a pull request that pays for two agents.
// A repository whose workflow already runs an agent's action is sent to
// init --existing, which reports from that workflow instead of adding one.
func workflowLines(root string, flows []workflow) []finding {
	if !slices.ContainsFunc(flows, func(flow workflow) bool { return len(flow.costroid) > 0 }) {
		fix := initFix(root, githubHost)
		if index := slices.IndexFunc(flows, func(flow workflow) bool { return flow.action != "" }); index >= 0 {
			fix = existingFix(flows[index])
		}
		if _, err := os.Stat(filepath.Join(root, gitlabCI)); err == nil {
			fix += ", or on GitLab " + initFix(root, gitlabHost)
		}
		return []finding{warn("no workflow in "+defaultWorkflows+" calls Costroid's action", fix)}
	}
	var lines []finding
	for _, flow := range flows {
		lines = append(lines, lintLines(flow)...)
		lines = append(lines, pinLines(flow)...)
	}
	return append(lines, twoAgentLine(flows)...)
}

func lintLines(flow workflow) []finding {
	report := recipelint.LintCustomer(flow.path, flow.source)
	var lines []finding
	for _, problem := range report.Findings {
		line := warn(problem.String(), "https://docs.costroid.com/lint says what the rule guards")
		if problem.Severity == recipelint.High {
			line.verdict = verdictFail
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 && flow.agent {
		lines = append(lines, ok("%s: costroid lint finds nothing high or medium", flow.path))
	}
	return lines
}

// pinLines holds each call of Costroid's action to the commit of a release:
// the action installs only the release its own commit belongs to.
func pinLines(flow workflow) []finding {
	const fix = "pin the full commit SHA of a release tag with its version in a comment, as costroid init writes it"
	var lines []finding
	for _, pin := range flow.costroid {
		where := fmt.Sprintf("%s:%d: %s@%s", flow.path, pin.line, pin.action, pin.ref)
		switch {
		case !fullSHA.MatchString(pin.ref):
			lines = append(lines, fail(where+" is not a full commit SHA", fix))
		case strings.Trim(pin.ref, "0") == "":
			lines = append(lines, fail(where+" is the zero SHA, which names no release", fix))
		case pin.release == "":
			lines = append(lines, warn(where+" records no release in its comment", fix))
		default:
			lines = append(lines, ok("%s:%d: %s pinned to the commit of %s", flow.path, pin.line, pin.action, pin.release))
		}
	}
	return lines
}

// twoAgentLine warns when more than one workflow starts an agent on the same
// pull request event, so each pull request pays for every one of them.
func twoAgentLine(flows []workflow) []finding {
	var paying []string
	for _, flow := range flows {
		if flow.agent && onPullRequest(flow.root) {
			paying = append(paying, flow.path)
		}
	}
	if len(paying) < 2 {
		return nil
	}
	fix := "keep one of them"
	for _, flow := range flows {
		if flow.agent && len(flow.costroid) == 0 && flow.action != "" {
			fix = "keep one of them. To keep " + flow.path + ", delete the others and " + existingFix(flow)
			break
		}
	}
	return []finding{warn(joinNames(paying)+" each run an agent on pull_request, so each pull request pays for "+fmt.Sprint(len(paying))+" runs", fix)}
}

// existingFix sends a workflow that runs an agent's action to init
// --existing.
func existingFix(flow workflow) string {
	return "run costroid init github --agent " + flow.action + " --existing " + flow.path + ", which prints the patch that reports from it"
}

// onPullRequest reads the workflow's events as costroid lint does, so a
// trigger written through an alias counts.
func onPullRequest(root *yaml.Node) bool {
	return slices.ContainsFunc(recipelint.EventNames(root), func(event string) bool {
		return event == "pull_request" || event == "pull_request_target"
	})
}

func joinNames(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// localAgent is an agent costroid run starts on this machine, and what in
// the repository installs its own for CI: the workflow, the template, or
// nothing.
type localAgent struct {
	name, installedBy string
}

// agentsRun names the agents the workflows and the templates start, or claude
// when none does. Workflows that call Costroid and start no agent need none,
// and neither do templates that all run none.
func agentsRun(flows []workflow, templates []installTemplate) []localAgent {
	var agents []localAgent
	add := func(name, installedBy string) {
		if !slices.ContainsFunc(agents, func(agent localAgent) bool { return agent.name == name }) {
			agents = append(agents, localAgent{name: name, installedBy: installedBy})
		}
	}
	for _, template := range templates {
		if _, known := gitlabKeys[template.agent]; known {
			add(template.agent, "template")
		}
	}
	for _, flow := range flows {
		text := string(flow.source)
		if strings.Contains(text, "anthropics/claude-code-action@") || strings.Contains(text, "@anthropic-ai/claude-code@") {
			add("claude", "workflow")
		}
		if strings.Contains(text, "openai/codex-action@") || strings.Contains(text, "@openai/codex@") {
			add("codex", "workflow")
		}
	}
	pricesAlone := slices.ContainsFunc(flows, func(flow workflow) bool { return len(flow.costroid) > 0 }) &&
		!slices.ContainsFunc(flows, func(flow workflow) bool { return flow.agent })
	if len(templates) > 0 {
		pricesAlone = !slices.ContainsFunc(templates, func(template installTemplate) bool { return template.agent != noAgent })
	}
	if len(agents) == 0 && !pricesAlone {
		add("claude", "")
	}
	slices.SortFunc(agents, func(a, b localAgent) int { return strings.Compare(a.name, b.name) })
	return agents
}

// agentLine checks that an agent is on PATH, for costroid run on this
// machine. An agent that is not there is no warning where a workflow or a
// template of the repository installs its own: a pull request's run does not
// need this machine's.
func agentLine(ctx context.Context, root string, host doctorHost, agent localAgent) finding {
	path, err := host.lookPath(agent.name)
	if err != nil && agent.installedBy != "" {
		return ok("%s is not on PATH: the %s installs its own, and only costroid run on this machine needs it", agent.name, agent.installedBy)
	}
	if err != nil {
		missing := (&run.MissingAgentError{Name: agent.name}).Error()
		fact, fix, _ := strings.Cut(missing, ": ")
		return warn(fact+", so costroid run cannot start it on this machine, though CI installs its own", fix)
	}
	out, err := host.output(ctx, root, path, "--version")
	found := agentVersion.FindString(string(out))
	if err != nil || found == "" {
		return warn(agent.name+" --version printed no version", "reinstall "+agent.name)
	}
	return ok("%s %s is on PATH", agent.name, found)
}

// keyVariables are the variables each agent reads its provider key from.
var keyVariables = map[string][]string{
	"claude": {"ANTHROPIC_API_KEY"},
	"codex":  {"CODEX_API_KEY", "OPENAI_API_KEY"},
}

// keyLines say whether each provider key is set in this shell, and never
// what it holds.
func keyLines(host doctorHost, agents []localAgent) []finding {
	var lines []finding
	for _, agent := range agents {
		var set []string
		for _, name := range keyVariables[agent.name] {
			if host.getenv(name) != "" {
				set = append(set, name)
			}
		}
		if len(set) > 0 {
			verb := "is"
			if len(set) > 1 {
				verb = "are"
			}
			lines = append(lines, ok("%s %s set in this shell", joinNames(set), verb))
		} else {
			lines = append(lines, ok("%s is not set in this shell, so a local run of %s uses its own sign-in, priced as https://docs.costroid.com/bases says", strings.Join(keyVariables[agent.name], " or "), agent.name))
		}
	}
	if focus.ReadsLikeKey(host.getenv(credentialVariable)) {
		lines = append(lines, fail(credentialVariable+" reads like a key, and every row would carry it", "set it to the key's id from the provider's console, never the key"))
	}
	return lines
}

// ghNoRemote is what gh prints when the repository has no remote it can name
// a GitHub repository from. Every gh read then fails alike.
const ghNoRemote = "no git remotes found"

// ghNotFound are what gh prints when GitHub answers that the repository does
// not exist, which is also its answer to an account that cannot read it.
var ghNotFound = []string{"HTTP 404", "Could not resolve to a Repository"}

// ghSignedOut are what gh prints when it holds no sign-in. gh exits 4 when a
// command needs a sign-in it does not hold.
var ghSignedOut = []string{"gh auth login", "gh exited 4:"}

// ghSignIn are what gh prints when it holds no sign-in, or one GitHub
// refuses. Every gh read then fails alike.
var ghSignIn = append([]string{"HTTP 401"}, ghSignedOut...)

// ghFix says what to do about a failed gh read, from gh's own error. Only a
// missing or refused sign-in is sent to gh auth login.
func ghFix(err error) string {
	text := err.Error()
	switch {
	case strings.Contains(text, ghNoRemote):
		return "add a GitHub remote, or push the repository first"
	case strings.Contains(text, notARepository):
		return "run doctor at the root of your repository"
	case containsAny(text, ghNotFound):
		return "the repository is not on GitHub yet, or this account cannot read it: push it, then run doctor again"
	case containsAny(text, ghSignIn):
		return "run gh auth login, then doctor again"
	}
	return "fix what gh's error says, then run doctor again"
}

// ghStops says whether a failed gh read fails every other read alike: the
// repository has no remote, is not on GitHub, or is no repository.
func ghStops(err error) bool {
	text := err.Error()
	return strings.Contains(text, ghNoRemote) || strings.Contains(text, notARepository) || containsAny(text, ghNotFound)
}

func containsAny(text string, parts []string) bool {
	return slices.ContainsFunc(parts, func(part string) bool { return strings.Contains(text, part) })
}

// repositoryLines say whether the repository has a remote, then read, through
// gh, what it holds: its secrets' and variables' names and its visibility.
// With the platform's URL set, in this shell or as a repository variable, the
// integration token's secret is needed by name. A sign-in gh lacks, or one
// GitHub refuses, fails every read alike and is one line.
func repositoryLines(ctx context.Context, root string, host doctorHost, flows []workflow) []finding {
	lines := remoteLines(ctx, root, host)
	needed := secretsNeeded(flows)
	if _, err := host.lookPath("gh"); err != nil {
		if host.getenv(platformVariable) != "" {
			needed = append(needed, platformTokenVariable)
		}
		var kinds, unseen []string
		if len(needed) > 0 {
			kinds, unseen = append(kinds, "secrets"), append(unseen, needed...)
		}
		if identities := identitiesNeeded(flows); len(identities) > 0 {
			kinds, unseen = append(kinds, "variables"), append(unseen, identities...)
		}
		if len(unseen) == 0 {
			return lines
		}
		return append(lines, warn("gh is not on PATH, so doctor did not list the repository's "+strings.Join(kinds, " and "),
			"install gh, or check that the repository's settings hold "+joinNames(unseen)))
	}
	const unread = ", so doctor did not read the repository's secrets, variables or visibility"
	variables, err := ghNames(ctx, root, host, "variable", "list")
	if err != nil {
		switch text := err.Error(); {
		case len(lines) > 0 && strings.Contains(text, ghNoRemote):
			return lines
		case containsAny(text, ghSignedOut):
			return append(lines, warn("gh is not signed in"+unread, ghFix(err)))
		case ghStops(err) || containsAny(text, ghSignIn):
			return append(lines, warn("gh variable list failed"+unread+": "+text, ghFix(err)))
		}
	}
	if host.getenv(platformVariable) != "" || slices.Contains(variables, platformVariable) {
		needed = append(needed, platformTokenVariable)
	}
	lines = append(lines, secretLines(ctx, root, host, needed, secretReaders(flows))...)
	if err == nil {
		lines = append(lines, signInLines(flows, variables)...)
	}
	lines = append(lines, variableLines(variables, err)...)
	lines = append(lines, trustLines(ctx, root, host, flows)...)
	return append(lines, visibilityLines(ctx, root, host, flows)...)
}

// remoteLines warn of a repository for which git lists no remote. Without
// git on PATH doctor cannot tell, and says nothing.
func remoteLines(ctx context.Context, root string, host doctorHost) []finding {
	path, err := host.lookPath("git")
	if err != nil {
		return nil
	}
	listed, err := host.output(ctx, root, path, "remote")
	if err != nil || strings.TrimSpace(string(listed)) != "" {
		return nil
	}
	return []finding{warn("the repository has no remote, so no pull request can be opened from it", "create it on GitHub and add it as origin")}
}

// secretsNeeded lists the secrets the workflows that run Costroid or an agent
// read, other than the token GitHub gives every job.
func secretsNeeded(flows []workflow) []string {
	var names []string
	for _, flow := range flows {
		if len(flow.costroid) == 0 && !flow.agent && !flow.installs {
			continue
		}
		for _, name := range secretNames(flow.source) {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	slices.Sort(names)
	return names
}

// secretLines say where each needed secret is held: in the environment a job
// that reads it names, or in the repository. A secret no job of an
// environment reads is looked for in the repository alone.
func secretLines(ctx context.Context, root string, host doctorHost, needed []string, jobs []workflowJob) []finding {
	if len(needed) == 0 {
		return nil
	}
	have, err := ghNames(ctx, root, host, "secret", "list")
	if err != nil {
		return []finding{warn("gh secret list failed, so doctor did not check the repository's secrets: "+err.Error(), ghFix(err))}
	}
	environments := environmentSecrets{ctx: ctx, root: root, host: host, listed: map[string]environmentListing{}}
	var lines []finding
	add := func(line finding) {
		if !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	var unread []unreadEnvironment
	for _, name := range needed {
		readers := slices.DeleteFunc(slices.Clone(jobs), func(job workflowJob) bool { return !slices.Contains(job.secrets, name) })
		for _, job := range readers {
			switch {
			case job.environment == "":
				continue
			case job.expression && !slices.Contains(have, name):
				unread = withUnread(unread, job, name)
			case job.expression:
				add(repositorySecretLine(have, name))
			default:
				add(environmentSecretLine(&environments, have, job.environment, name))
			}
		}
		if len(readers) == 0 || slices.ContainsFunc(readers, func(job workflowJob) bool { return job.environment == "" }) {
			add(repositorySecretLine(have, name))
		}
	}
	for _, environment := range unread {
		add(warn(environment.path+" names an environment by the expression "+environment.expression+", which doctor does not resolve, so it did not list that environment's secrets",
			"check that every environment it can name holds "+joinNames(environment.secrets)))
	}
	return lines
}

// repositorySecretLine says whether the repository holds the secret name.
func repositorySecretLine(have []string, name string) finding {
	if slices.Contains(have, name) {
		return ok("the repository has the secret %s", name)
	}
	return warn("gh secret list names no repository secret "+name+"; an organization or environment secret of that name is not listed here", "gh secret set "+name+", unless the organization or the environment already holds it")
}

// environmentSecretLine says whether a job of environment reaches the secret
// name: from the environment, or else from the repository. A failed listing
// of the environment is its own line.
func environmentSecretLine(environments *environmentSecrets, have []string, environment, name string) finding {
	held, err := environments.names(environment)
	switch {
	case err != nil:
		return warn("gh secret list --env "+environment+" failed, so doctor did not check the secrets of the environment "+environment+": "+err.Error(), ghFix(err))
	case slices.Contains(held, name):
		return ok("the environment %s has the secret %s", environment, name)
	case slices.Contains(have, name):
		return repositorySecretLine(have, name)
	}
	return warn("gh secret list names no secret "+name+" in the environment "+environment+" or the repository; an organization secret of that name is not listed here", "gh secret set "+name+" --env "+environment+", unless the organization already holds it")
}

// environmentSecrets lists each environment's secrets through gh once.
type environmentSecrets struct {
	ctx    context.Context
	root   string
	host   doctorHost
	listed map[string]environmentListing
}

type environmentListing struct {
	names []string
	err   error
}

func (e *environmentSecrets) names(environment string) ([]string, error) {
	listing, found := e.listed[environment]
	if !found {
		listing.names, listing.err = ghNames(e.ctx, e.root, e.host, "secret", "list", "--env", environment)
		e.listed[environment] = listing
	}
	return listing.names, listing.err
}

// unreadEnvironment is an environment a workflow names by an expression, with
// the secrets its jobs read that the repository does not hold.
type unreadEnvironment struct {
	path, expression string
	secrets          []string
}

func withUnread(unread []unreadEnvironment, job workflowJob, name string) []unreadEnvironment {
	index := slices.IndexFunc(unread, func(environment unreadEnvironment) bool {
		return environment.path == job.path && environment.expression == job.environment
	})
	if index < 0 {
		return append(unread, unreadEnvironment{path: job.path, expression: job.environment, secrets: []string{name}})
	}
	if !slices.Contains(unread[index].secrets, name) {
		unread[index].secrets = append(unread[index].secrets, name)
	}
	return unread
}

// workflowJob is one job of a workflow that runs Costroid or an agent: the
// environment it names and the secrets it reads.
type workflowJob struct {
	path string
	// environment is the environment's name as the job writes it, or empty.
	environment string
	// expression is set when that name is an expression doctor cannot resolve.
	expression bool
	// secrets lists the secrets the job reads, through the workflow's env too.
	secrets []string
}

// secretReaders reads each job of the workflows that run Costroid or an agent,
// through aliases and merge keys.
func secretReaders(flows []workflow) []workflowJob {
	var jobs []workflowJob
	for _, flow := range flows {
		if len(flow.costroid) == 0 && !flow.agent && !flow.installs || flow.root == nil {
			continue
		}
		inherited := referencedSecrets(recipelint.Field(flow.root, "env"))
		all := recipelint.Field(flow.root, "jobs")
		var named map[string]yaml.Node
		if all == nil || all.Decode(&named) != nil {
			continue
		}
		for _, name := range slices.Sorted(maps.Keys(named)) {
			job := recipelint.Field(all, name)
			environment := jobEnvironment(job)
			secrets := slices.Clone(inherited)
			for _, secret := range referencedSecrets(job) {
				if !slices.Contains(secrets, secret) {
					secrets = append(secrets, secret)
				}
			}
			jobs = append(jobs, workflowJob{path: flow.path, environment: environment, expression: strings.Contains(environment, "${{"), secrets: secrets})
		}
	}
	return jobs
}

// jobEnvironment is the environment a job names, as a string or as name:.
func jobEnvironment(job *yaml.Node) string {
	environment := recipelint.Field(job, "environment")
	if environment != nil && environment.Kind == yaml.MappingNode {
		environment = recipelint.Field(environment, "name")
	}
	if environment == nil || environment.Kind != yaml.ScalarNode {
		return ""
	}
	return strings.TrimSpace(environment.Value)
}

// referencedSecrets lists the secrets the scalars under node read, through
// aliases.
func referencedSecrets(node *yaml.Node) []string {
	var names []string
	seen := map[*yaml.Node]bool{}
	var walk func(*yaml.Node)
	walk = func(node *yaml.Node) {
		if node == nil || seen[node] {
			return
		}
		seen[node] = true
		if node.Kind == yaml.AliasNode {
			walk(node.Alias)
			return
		}
		for _, match := range secretName.FindAllStringSubmatch(node.Value, -1) {
			if !slices.Contains(names, match[1]) {
				names = append(names, match[1])
			}
		}
		for _, child := range node.Content {
			walk(child)
		}
	}
	walk(node)
	return names
}

// identitiesNeeded lists the variables that name the identity a plan signs in
// to its cloud with, over the workflows that call Costroid.
func identitiesNeeded(flows []workflow) []string {
	var names []string
	for _, flow := range flows {
		if len(flow.costroid) == 0 {
			continue
		}
		for _, name := range signInVariables(flow.source) {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	return names
}

// signInLines say whether the repository holds each variable that names the
// identity a plan signs in to its cloud with. With one missing the plan fails.
func signInLines(flows []workflow, have []string) []finding {
	var lines []finding
	for _, name := range identitiesNeeded(flows) {
		if slices.Contains(have, name) {
			lines = append(lines, ok("the repository has the variable %s", name))
			continue
		}
		lines = append(lines, warn("gh variable list names no repository variable "+name+", so the plan cannot sign in to your cloud; an organization or environment variable of that name is not listed here", "gh variable set "+name+", unless the organization or the environment already holds it"))
	}
	return lines
}

// variableLines judge the variables gh variable list named, or the error it
// failed with.
func variableLines(have []string, err error) []finding {
	if err != nil {
		return []finding{warn("gh variable list failed, so doctor did not check the repository's variables: "+err.Error(), ghFix(err))}
	}
	var lines []finding
	url, audience := slices.Contains(have, "COSTROID_INGEST_URL"), slices.Contains(have, "COSTROID_INGEST_AUDIENCE")
	switch {
	case url && !audience:
		lines = append(lines, warn("the repository sets COSTROID_INGEST_URL and not COSTROID_INGEST_AUDIENCE", "set COSTROID_INGEST_AUDIENCE to the audience your ledger requires, as https://docs.costroid.com/recipes#send-rows-to-a-ledger says"))
	case url:
		lines = append(lines, ok("the repository sets COSTROID_INGEST_URL and COSTROID_INGEST_AUDIENCE, so the ingest job sends the rows"))
	}
	if slices.Contains(have, platformVariable) {
		lines = append(lines, ok("the repository sets %s, so the ingest job sends the rows to Costroid Platform", platformVariable))
	}
	return lines
}

// ghNames runs a gh list command and keeps the first column, the names. A
// variable's value is in the second column, and it is never read.
func ghNames(ctx context.Context, root string, host doctorHost, args ...string) ([]string, error) {
	out, err := host.output(ctx, root, "gh", args...)
	if err != nil {
		return nil, err
	}
	var names []string
	for line := range strings.SplitSeq(string(out), "\n") {
		if fields := strings.Fields(line); len(fields) > 0 {
			names = append(names, fields[0])
		}
	}
	return names, nil
}

func visibilityLines(ctx context.Context, root string, host doctorHost, flows []workflow) []finding {
	out, err := host.output(ctx, root, "gh", "repo", "view", "--json", "isPrivate", "--jq", ".isPrivate")
	if err != nil {
		return []finding{warn("gh repo view failed, so doctor did not read whether the repository is private: "+err.Error(), ghFix(err))}
	}
	if strings.TrimSpace(string(out)) != "true" {
		return []finding{ok("the repository is public, so the comment shows amounts unless %s sets comment.show_cost: false", configFile)}
	}
	lines := []finding{ok("the repository is private, so the comment always shows amounts")}
	for _, flow := range flows {
		if bytes.Contains(flow.source, []byte("step-security/harden-runner@")) {
			lines = append(lines, warn(flow.path+" runs step-security/harden-runner, which needs a paid plan on a private repository",
				"read https://docs.costroid.com/recipes#egress-in-the-agents-job, and keep the step or delete it"))
		}
	}
	return lines
}

// tokenScopes are the scopes docs/connect.md gives the one token per owner:
// connect uses the first two, and export the first and the third. A job of a
// GitLab the tenant runs binds nothing, so its token needs no second one.
var (
	tokenScopes     = []string{"identity:read", "installations:write", "rows:write"}
	ownGitLabScopes = []string{"identity:read", "rows:write"}
)

var scopePattern = regexp.MustCompile(`^[a-z]+:[a-z]+$`)

const (
	// bindingCurrentFor is how long a binding stays current after its last
	// proof, under integration/v0.2.
	bindingCurrentFor = 7 * 24 * time.Hour
	connectFix        = "run costroid connect from a scheduled job, as https://docs.costroid.com/connect says"
)

// platformLines ask Costroid Platform, when COSTROID_PLATFORM_URL is set in
// this shell, for the scopes of the integration token in
// COSTROID_PLATFORM_TOKEN and for the binding of the repository's owner. They
// name the token by its variable alone. On GitLab, outside its CI job, the
// owner is not read, since doctor runs no gh there. The pipelines on Azure
// DevOps and Jenkins send nothing to the platform.
func platformLines(ctx context.Context, root string, host doctorHost, on string) []finding {
	address := host.getenv(platformVariable)
	if address == "" {
		return nil
	}
	if on == azureHost {
		return []finding{ok("%s is set in this shell, and the pipeline on Azure DevOps sends nothing to Costroid Platform, so doctor did not ask it", platformVariable)}
	}
	if on == serverHost {
		return []finding{ok("%s is set in this shell, and the workflow on a GitHub Enterprise Server sends nothing to Costroid Platform, so doctor did not ask it", platformVariable)}
	}
	if on == jenkinsCI {
		return []finding{ok("%s is set in this shell, and the pipeline on Jenkins sends nothing to Costroid Platform, so doctor did not ask it", platformVariable)}
	}
	origin, err := platformOrigin(address)
	if err != nil {
		return []finding{warn(platformVariable+" is not an https origin, so doctor did not ask Costroid Platform", "set it to https://app.costroid.com, or to http on a loopback address")}
	}
	token := host.getenv(platformTokenVariable)
	if token == "" {
		return []finding{ok("%s is not set in this shell, so doctor did not read its scopes or the binding; set it to the integration token to check them", platformTokenVariable)}
	}
	if !integrationTokenPattern.MatchString(token) {
		if strings.HasPrefix(strings.TrimSpace(token), integrationTokenPrefix) {
			return []finding{fail(platformTokenVariable+" starts costroid_it_ but is not a whole integration token", "copy it again from Costroid Platform, with no space or line break around it")}
		}
		return []finding{fail(platformTokenVariable+" is not an integration token, which starts costroid_it_", "create one on Costroid Platform, as https://docs.costroid.com/connect says")}
	}
	target := platform{client: host.client, origin: origin, base: origin + integrationPath, token: token}
	scopes, err := target.currentScopes(ctx)
	if err != nil {
		return []finding{platformFailure("the token request", err)}
	}
	needed := tokenScopes
	if host.getenv("GITLAB_CI") == "true" && gitLabHost(host.getenv) != gitLabDotCom {
		needed = ownGitLabScopes
	}
	lines := []finding{scopeLine(scopes, needed)}
	if !slices.Contains(scopes.Scopes, "identity:read") {
		return lines
	}
	return append(lines, bindingLines(ctx, root, host, target, on)...)
}

// tokenAnswer is the part of GET /tokens/current that doctor reads. The
// answer never holds the secret.
type tokenAnswer struct {
	Scopes    []string `json:"scopes"`
	ExpiresAt string   `json:"expires_at"`
	expires   time.Time
}

func (p platform) currentScopes(ctx context.Context) (tokenAnswer, error) {
	request, err := p.request(ctx, http.MethodGet, "/tokens/current", nil)
	if err != nil {
		return tokenAnswer{}, err
	}
	_, data, err := p.do(request, "the token request")
	if err != nil {
		return tokenAnswer{}, err
	}
	var answer tokenAnswer
	if err := json.Unmarshal(data, &answer); err != nil || len(answer.Scopes) == 0 ||
		slices.ContainsFunc(answer.Scopes, func(scope string) bool { return !scopePattern.MatchString(scope) }) {
		return tokenAnswer{}, errors.New("the token answer of Costroid Platform names no scope it can print")
	}
	answer.expires, err = time.Parse(time.RFC3339, answer.ExpiresAt)
	if err != nil {
		return tokenAnswer{}, errors.New("the token answer of Costroid Platform names no time it expires")
	}
	return answer, nil
}

// scopeLine states the token's scopes, and the ones docs/connect.md gives it
// that it lacks.
func scopeLine(token tokenAnswer, needed []string) finding {
	held := fmt.Sprintf("%s in this shell carries %s, and expires at %s", platformTokenVariable, joinNames(token.Scopes), token.expires.UTC().Format(time.RFC3339))
	var lacks []string
	for _, scope := range needed {
		if !slices.Contains(token.Scopes, scope) {
			lacks = append(lacks, scope)
		}
	}
	if len(lacks) == 0 {
		return ok("%s", held)
	}
	return warn(held+", and lacks "+joinNames(lacks), "create one with "+joinNames(needed)+", as https://docs.costroid.com/connect says")
}

// bindingLines state the binding of the installation a CI job of this
// repository proves, as GET /identity lists it, and on a line of its own a
// binding of the same owner made through the GitHub App.
func bindingLines(ctx context.Context, root string, host doctorHost, target platform, on string) []finding {
	installation, err := ownerInstallation(ctx, root, host, on)
	if err != nil {
		fix := "run doctor where gh can read the repository, or as a step of the connect job"
		switch {
		case on == gitlabHost:
			fix = "run doctor as a step of the connect job"
		case ghStops(err):
			fix = ghFix(err)
		}
		return []finding{warn("doctor did not read the binding, because it could not name the repository's owner: "+err.Error(), fix)}
	}
	own := ownGitLab(installation) != ""
	if own {
		target.under(contractV15)
	}
	identity, err := target.identity(ctx)
	switch {
	case own && errors.Is(ownGitLabNotServed(err), errOwnGitLabNotServed):
		return []finding{warn(errOwnGitLabNotServed.Error(), "update the platform, or send nothing from here")}
	case err != nil:
		return []finding{platformFailure("the identity request", err)}
	case own && identity.holds(installation):
		return []finding{ok("tenant %s holds %s, as an administrator added it", identity.Tenant.ID, installation)}
	case own:
		return []finding{warn(fmt.Sprintf("tenant %s does not hold %s, so Costroid Platform refuses its rows with %s", identity.Tenant.ID, installation, installationNotBound), "an administrator adds it on Costroid Platform's CI integration page")}
	}
	lines := []finding{bindingLine(installation, identity, host.now())}
	if app, found := identity.app(installation); found {
		lines = append(lines, ok("tenant %s also holds owner %s through the GitHub App installation %s, proven at %s", identity.Tenant.ID, app.owner, app.id, app.provenAt.UTC().Format(time.RFC3339)))
	}
	return lines
}

// bindingLine states the binding of the installation, which only a job's
// proof makes.
func bindingLine(installation string, identity identityAnswer, now time.Time) finding {
	tenant := identity.Tenant.ID
	var ended *installationAnswer
	for index, held := range identity.Installations {
		if held.ID != installation {
			continue
		}
		if held.Status != "active" {
			ended = &identity.Installations[index]
			continue
		}
		proven, err := time.Parse(time.RFC3339, held.ProvenAt)
		if err != nil {
			return warn(fmt.Sprintf("tenant %s lists %s as active, with no time it was proven", tenant, installation), connectFix)
		}
		at := proven.UTC().Format(time.RFC3339)
		if now.Sub(proven) >= bindingCurrentFor {
			return warn(fmt.Sprintf("%s is bound to tenant %s, last proven at %s, more than 7 days ago, so another tenant's proof can displace it", installation, tenant, at), connectFix)
		}
		return ok("%s is bound to tenant %s, proven at %s", installation, tenant, at)
	}
	if ended != nil && installationStatus.MatchString(ended.Status) {
		return warn(fmt.Sprintf("%s was bound to tenant %s and is %s, so Costroid Platform refuses its rows with %s", installation, tenant, ended.Status, installationNotBound), connectFix)
	}
	return warn(fmt.Sprintf("tenant %s holds no binding of %s, so Costroid Platform refuses its rows with %s", tenant, installation, installationNotBound), connectFix)
}

// installationStatus is integration/v0.2's InstallationStatus for an ended
// binding, so nothing else the platform sends is printed.
var installationStatus = regexp.MustCompile(`^(revoked|displaced)$`)

// ownerInstallation names the installation a CI job of this repository
// proves: from the job's own variables in CI, as connect reads them, and
// elsewhere from the owner's account id that gh reads.
func ownerInstallation(ctx context.Context, root string, host doctorHost, on string) (string, error) {
	if host.getenv("GITHUB_ACTIONS") == "true" || host.getenv("GITLAB_CI") == "true" {
		job, err := connectJob("", host.getenv)
		return job.installation, err
	}
	if on == gitlabHost {
		return "", errors.New("outside its CI job, doctor does not read a GitLab project's owner")
	}
	if _, err := host.lookPath("gh"); err != nil {
		return "", errors.New("gh is not on PATH")
	}
	out, err := host.output(ctx, root, "gh", "api", "repos/{owner}/{repo}", "--jq", ".owner.id")
	if err != nil {
		return "", err
	}
	owner := strings.TrimSpace(string(out))
	if !installationNumber.MatchString(owner) {
		return "", errors.New("gh api named no owner's number")
	}
	return githubOwnerKind + owner, nil
}

// platformFailure states a request doctor could not complete: a refusal by
// its status and code, as connect prints it, or the error.
func platformFailure(what string, err error) finding {
	var refused *refusal
	if !errors.As(err, &refused) {
		return warn("doctor could not ask Costroid Platform: "+err.Error(), "check "+platformVariable+" and the network, then doctor again")
	}
	code := refused.code
	if code == "" {
		code = "with no refusal code"
	}
	fact := fmt.Sprintf("Costroid Platform refused %s: %d %s", what, refused.status, code)
	switch refused.code {
	case "AUTH_TOKEN_INVALID":
		return warn(fact, "the token is unknown, expired or revoked, so create one on Costroid Platform")
	case "AUTH_TOKEN_SCOPE":
		return warn(fact, "create a token with "+joinNames(tokenScopes)+", as https://docs.costroid.com/connect says")
	default:
		return warn(fact, "the contract's refusals in https://docs.costroid.com/connect say what each code means")
	}
}

// jobLines are what only a GitHub Actions job sees.
func jobLines(root string, host doctorHost) []finding {
	var lines []finding
	if event := host.getenv("GITHUB_EVENT_NAME"); event == reportEvent || isPersonEvent(event) {
		lines = append(lines, ok("the event is %s", event))
	} else {
		lines = append(lines, warn("the event is "+event+", and costroid report posts only on pull_request, on a comment or a review on a pull request, and for a run that an issue starts", "run the report job on one of them"))
	}
	lines = append(lines, forkLine(host))
	if host.getenv("ACTIONS_ID_TOKEN_REQUEST_URL") != "" {
		lines = append(lines, ok("this job holds id-token: write, which the ingest job needs and an agent's job must not hold"))
	} else {
		lines = append(lines, ok("this job does not hold id-token: write, so the ingest stage cannot send rows from it"))
	}
	return append(lines, permissionLine(root, host))
}

// forkLine reads the event file for the pull request's head repository.
func forkLine(host doctorHost) finding {
	data, err := os.ReadFile(host.getenv("GITHUB_EVENT_PATH"))
	if err != nil {
		return warn("the event file cannot be read", "run doctor --ci as a step of a job, where GITHUB_EVENT_PATH names it")
	}
	var event struct {
		PullRequest *struct {
			Head struct {
				Repo struct {
					FullName string `json:"full_name"`
				} `json:"repo"`
			} `json:"head"`
		} `json:"pull_request"`
	}
	if err := json.Unmarshal(data, &event); err != nil || event.PullRequest == nil {
		return warn("the event names no pull request", "run the job on pull_request")
	}
	head, repository := event.PullRequest.Head.Repo.FullName, host.getenv("GITHUB_REPOSITORY")
	if head != repository {
		return warn("the pull request's head is the fork "+head+", which receives no secrets and cannot post the check",
			"add recipes/github-follow-up.yml, which posts it from "+repository)
	}
	return ok("the pull request's head is a branch of %s", repository)
}

// permissionLine reads the job's declared permissions from the workflow file
// the job runs.
func permissionLine(root string, host doctorHost) finding {
	ref, job := host.getenv("GITHUB_WORKFLOW_REF"), host.getenv("GITHUB_JOB")
	repository := host.getenv("GITHUB_REPOSITORY")
	name, _, _ := strings.Cut(strings.TrimPrefix(ref, repository+"/"), "@")
	source, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if name == "" || job == "" || err != nil {
		return warn("the workflow file of job "+job+" cannot be read from this checkout", "check the repository out before this step")
	}
	var document yaml.Node
	if yaml.Unmarshal(source, &document) != nil || len(document.Content) == 0 {
		return warn(name+" is not valid YAML", "costroid lint "+name+" says where")
	}
	declared := recipelint.Field(recipelint.Field(document.Content[0], "jobs"), job)
	permissions := recipelint.Field(declared, "permissions")
	if permissions == nil {
		permissions = recipelint.Field(document.Content[0], "permissions")
	}
	if permissions == nil {
		return warn("job "+job+" of "+name+" declares no permissions, so it holds the repository's default token", "declare the permissions the job needs, as the recipes do")
	}
	granted, err := flowPermissions(permissions)
	if err != nil {
		return warn("job "+job+" of "+name+" declares permissions doctor cannot read: "+err.Error(), "costroid lint "+name+" says where")
	}
	return ok("job %s of %s declares permissions %s", job, name, granted)
}

// flowPermissions writes a permissions block on one line: a scalar as it
// is, a mapping as its pairs in name order, read through aliases and merge
// keys.
func flowPermissions(node *yaml.Node) (string, error) {
	if node.Kind == yaml.ScalarNode {
		return node.Value, nil
	}
	var granted map[string]string
	if err := node.Decode(&granted); err != nil {
		return "", err
	}
	if len(granted) == 0 {
		return "{}", nil
	}
	var pairs []string
	for _, name := range slices.Sorted(maps.Keys(granted)) {
		pairs = append(pairs, name+": "+granted[name])
	}
	return strings.Join(pairs, ", "), nil
}
