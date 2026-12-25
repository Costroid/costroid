package main

import (
	"cmp"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/infra/tffiles"
)

// planEnvironment is one of the environments a directory is planned for: its name,
// and what terraform init and terraform plan are given for it. A directory
// whose files hold everything has one with no name and nothing in it.
type planEnvironment struct {
	name       string
	init, plan []string
	// workspace is the one that keeps its state, where one backend keeps those
	// of several.
	workspace string
	// given are the variables its files give a value to, and settings those of
	// the backend.
	given, settings []string
}

// backendSettings are the settings a backend cannot do without. A
// configuration may leave them to -backend-config.
var backendSettings = map[string][]string{
	"azurerm": {"container_name", "key", "storage_account_name"},
	"gcs":     {"bucket"},
	"http":    {"address"},
	"s3":      {"bucket", "key", "region"},
}

// moreSettings are the others a file of settings holds, beside those it must.
var moreSettings = map[string][]string{
	"azurerm": {"access_key", "client_id", "resource_group_name", "snapshot", "subscription_id", "tenant_id", "use_azuread_auth", "use_oidc"},
	"gcs":     {"encryption_key", "impersonate_service_account", "kms_encryption_key", "prefix"},
	"http":    {"lock_address", "lock_method", "retry_wait_min", "unlock_address", "unlock_method", "username"},
	"s3":      {"acl", "assume_role", "dynamodb_table", "encrypt", "kms_key_id", "profile", "role_arn", "session_name", "skip_metadata_api_check", "skip_region_validation", "use_lockfile", "workspace_key_prefix"},
}

var (
	// valuesFile is a file that can hold the values of an environment.
	valuesFile = regexp.MustCompile(`\.(?:tfvars|tfvars\.json|tfbackend|backend|config|conf|hcl)$`)
	// notValues is one that a tool or a person reads and no plan does.
	notValues = regexp.MustCompile(`(?i)(?:^|[/._-])(?:examples?|samples?|templates?|dist|local|terragrunt)(?:[/._-]|$)`)
	// loaded is a file Terraform reads by itself.
	loaded = regexp.MustCompile(`^(?:terraform\.tfvars(?:\.json)?|.*\.auto\.tfvars(?:\.json)?)$`)
	// plainFile is a path that needs no quotes in YAML or in a shell.
	plainFile = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)
	// ofKind are the words of a path that say what a file is and not which
	// environment it is for.
	ofKind = regexp.MustCompile(`(?i)^(?:terraform|tofu|tf|tfvars|tfbackend|vars?|variables?|values|inputs?|backends?|backend_config|configs?|configuration|conf|state|tfstate|remote_state|s3|gcs|azurerm|envs?|environments?|workspaces?|remote|projects?|subscriptions?|params?|parameters|settings|common|shared|global|defaults?|base|main|json|hcl|)$`)
	// production is an environment that is likely to cost the most.
	production = regexp.MustCompile(`(?i)(?:^|[/._-])(?:[a-z]*prod(?:uction)?|prd|live)(?:[0-9]*)(?:[/._-]|$)`)
	// notProduction is one whose name says that it is another.
	notProduction = regexp.MustCompile(`(?i)(?:non|not|pre)[-_]?pro?d`)
	// beside are the directories that hold the values of others.
	beside = regexp.MustCompile(`(?i)^(?:tfvars|vars|variables|configs?|envs?|environments?|backends?|workspace_variables|parameters)$`)
	// environmentVariable is a variable that states the environment's name.
	environmentVariable = regexp.MustCompile(`^(?:env|env_name|environment|environment_name)$`)
)

// valuesDepth is how far below a directory its values are looked for.
const valuesDepth = 5

// environmentsOf reads the environments of a directory from the files of
// variables and of settings in it, or beside it where it holds none. roots are
// all the directories Terraform runs in.
func environmentsOf(root, directory string, needs *tffiles.Needs, roots []string) []planEnvironment {
	if needs.Backend == "cloud" || needs.Backend == "remote" {
		// The workspace there holds the values.
		return nil
	}
	found := environmentsFrom(root, directory, directory, needs, valuesUnder(root, directory, roots), roots)
	for at := directory; len(found) == 0 && at != "."; {
		at = path.Dir(at)
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(at)))
		if err != nil {
			return nil
		}
		var files []string
		for _, entry := range entries {
			own := path.Join(at, entry.Name())
			if entry.IsDir() && beside.MatchString(entry.Name()) && !slices.ContainsFunc(roots, func(other string) bool { return other == own || strings.HasPrefix(other, own+"/") }) {
				files = append(files, valuesUnder(root, own, roots)...)
			}
		}
		found = environmentsFrom(root, directory, at, needs, files, roots)
	}
	return found
}

// valuesUnder lists the files under a directory that can hold the values of an
// environment, by their paths from the repository's root.
func valuesUnder(root, directory string, roots []string) []string {
	var files []string
	top := filepath.Join(root, filepath.FromSlash(directory))
	// A directory that cannot be read names no file, and is no reason to stop.
	_ = filepath.WalkDir(top, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fs.SkipDir
		}
		within, err := filepath.Rel(root, file)
		if err != nil {
			return nil
		}
		at := filepath.ToSlash(within)
		if entry.IsDir() {
			if file != top && (strings.HasPrefix(entry.Name(), ".") || slices.Contains(notRun, entry.Name()) || entry.Name() == "node_modules" ||
				slices.Contains(roots, at) || strings.Count(at, "/")-strings.Count(directory, "/") > valuesDepth) {
				return fs.SkipDir
			}
			return nil
		}
		if entry.Type().IsRegular() && valuesFile.MatchString(entry.Name()) && !strings.HasPrefix(entry.Name(), ".") && !notValues.MatchString(at) && plainFile.MatchString(at) &&
			(path.Dir(at) != directory || !loaded.MatchString(entry.Name())) {
			files = append(files, at)
		}
		return nil
	})
	kept, _ := keptByGit(root, files)
	return kept
}

// valuesRead reads the files of variables in a directory of Terraform. given
// are the variables that Terraform finds a value for by itself there, in files
// that a job has too. local are the files that Git ignores and that give a
// value the directory asks for: they are on this machine alone.
func valuesRead(root, directory string, needs *tffiles.Needs) (given, local []string) {
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(directory)))
	if err != nil {
		return nil, nil
	}
	var files []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && (loaded.MatchString(entry.Name()) || path.Ext(entry.Name()) == ".tfvars") {
			files = append(files, path.Join(directory, entry.Name()))
		}
	}
	held := func(file string) []string { return tffiles.Values(filepath.Join(root, filepath.FromSlash(file))) }
	kept, ignored := keptByGit(root, files)
	for _, file := range kept {
		if loaded.MatchString(path.Base(file)) {
			given = append(given, held(file)...)
		}
	}
	for _, file := range ignored {
		values := held(file)
		if slices.ContainsFunc(needs.Variables, func(v tffiles.Variable) bool {
			return v.Required && slices.Contains(values, v.Name) && !slices.Contains(given, v.Name)
		}) {
			local = append(local, file)
		}
	}
	return given, local
}

// keptByGit parts the files that a clone of the repository can hold from those
// that Git ignores. Outside a repository it keeps them all.
func keptByGit(root string, files []string) (kept, ignored []string) {
	if len(files) == 0 {
		return nil, nil
	}
	// It exits 1 where it ignores none of them.
	output, _ := gitOutput(root, append([]string{"-c", "core.quotePath=false", "check-ignore", "--"}, files...)...)
	named := strings.Split(output, "\n")
	for _, file := range files {
		if slices.Contains(named, file) {
			ignored = append(ignored, file)
		} else {
			kept = append(kept, file)
		}
	}
	return kept, ignored
}

// environmentsFrom sorts the files by the environment their paths name, from
// the directory within. One that names none is for all of them.
func environmentsFrom(root, directory, within string, needs *tffiles.Needs, files, roots []string) []planEnvironment {
	missing := lacksOfBackend(needs, nil)
	named := map[string]*planEnvironment{}
	var common planEnvironment
	// whole are the environments of files whose paths name none.
	var whole []string
	for _, file := range files {
		if ofAnother(file, directory, roots) {
			continue
		}
		values := tffiles.Values(filepath.Join(root, filepath.FromSlash(file)))
		name := environmentName(strings.TrimPrefix(file, within+"/"), path.Base(directory))
		if name == "" && setsBackend(values, missing, needs.Backend) && len(lacksOfBackend(needs, values)) == 0 {
			// One that says where a state is says it of one environment.
			name = strings.TrimLeft(strings.SplitN(path.Base(file), ".", 2)[0], "_-")
			whole = append(whole, name)
		}
		of := &common
		if name != "" {
			if of = named[name]; of == nil {
				of = &planEnvironment{name: name}
			}
		}
		from, err := filepath.Rel(filepath.FromSlash(directory), filepath.FromSlash(file))
		if err != nil {
			continue
		}
		switch from = filepath.ToSlash(from); {
		case setsBackend(values, missing, needs.Backend):
			of.init = append(of.init, "-backend-config="+from)
			of.settings = append(of.settings, values...)
		case strings.Contains(path.Base(file), ".tfvars") && slices.ContainsFunc(needs.Variables, func(v tffiles.Variable) bool { return slices.Contains(values, v.Name) }):
			of.plan = append(of.plan, "-var-file="+from)
			of.given = append(of.given, values...)
		default:
			continue
		}
		if name != "" {
			named[name] = of
		}
	}
	if len(named) == len(whole) && len(whole) == 1 {
		// The one state there is needs no name.
		common.init, common.settings = append(common.init, named[whole[0]].init...), append(common.settings, named[whole[0]].settings...)
		delete(named, whole[0])
	}
	var found []planEnvironment
	states := slices.ContainsFunc(slices.Collect(maps.Values(named)), func(e *planEnvironment) bool { return len(e.init) > 0 })
	values := slices.ContainsFunc(slices.Collect(maps.Values(named)), func(e *planEnvironment) bool { return len(e.plan) > 0 })
	for _, e := range named {
		// One that lacks what the others have is another kind of file.
		if states && len(e.init) == 0 || values && len(e.plan) == 0 {
			continue
		}
		e.init, e.plan = append(slices.Clone(common.init), e.init...), append(slices.Clone(common.plan), e.plan...)
		e.given, e.settings = append(e.given, common.given...), append(e.settings, common.settings...)
		for _, v := range needs.Variables {
			if v.Required && environmentVariable.MatchString(v.Name) && !slices.Contains(e.given, v.Name) {
				if value := allowedName(e.name, v.Allowed); value != "" {
					e.plan, e.given = append(e.plan, "-var="+v.Name+"="+value), append(e.given, v.Name)
				}
			}
		}
		if needs.Backend != "" && len(missing) == 0 && (len(named) > 1 || needs.Workspaces) {
			// One state cannot hold several environments, so each has a workspace.
			e.workspace = path.Base(e.name)
		}
		found = append(found, *e)
	}
	if len(found) == 0 && len(common.init)+len(common.plan) > 0 {
		return []planEnvironment{common}
	}
	slices.SortFunc(found, func(a, b planEnvironment) int {
		return cmp.Or(productionFirst(a.name, b.name), strings.Compare(a.name, b.name))
	})
	return found
}

// productionFirst orders two names, the one of production before the other.
func productionFirst(a, b string) int {
	place := func(name string) string {
		if production.MatchString(name) && !notProduction.MatchString(name) {
			return "first"
		}
		return "second"
	}
	return strings.Compare(place(a), place(b))
}

// allowedName is what a variable is given for the environment of that name: the
// name itself, or the one part of it that the variable's validation allows. It
// is empty where the variable would refuse them all.
func allowedName(name string, allowed []string) string {
	if len(allowed) == 0 && !strings.Contains(name, "/") || slices.Contains(allowed, name) {
		return name
	}
	parts := strings.FieldsFunc(name, func(r rune) bool { return r == '/' || r == '-' || r == '_' || r == '.' })
	parts = slices.DeleteFunc(parts, func(part string) bool { return !slices.Contains(allowed, part) })
	if len(parts) != 1 {
		return ""
	}
	return parts[0]
}

// ofAnother says whether a file has the name of another directory that
// Terraform runs in, and not of this one.
func ofAnother(file, directory string, roots []string) bool {
	parts := strings.FieldsFunc(file, func(r rune) bool { return r == '/' || r == '.' })
	if strings.HasPrefix(file, directory+"/") || directory == "." || slices.Contains(parts, path.Base(directory)) {
		return false
	}
	return slices.ContainsFunc(roots, func(other string) bool {
		return other != directory && other != "." && slices.Contains(parts, path.Base(other)) && !strings.HasPrefix(directory+"/", other+"/")
	})
}

// setsBackend says whether a file's names are all settings of the backend, one
// of which the configuration leaves out.
func setsBackend(names, missing []string, backend string) bool {
	return slices.ContainsFunc(names, func(name string) bool { return slices.Contains(missing, name) }) &&
		!slices.ContainsFunc(names, func(name string) bool {
			return !slices.Contains(backendSettings[backend], name) && !slices.Contains(moreSettings[backend], name)
		})
}

// lacksOfBackend lists the settings of its backend that neither a configuration
// nor the environment's files state.
func lacksOfBackend(needs *tffiles.Needs, given []string) []string {
	return slices.DeleteFunc(slices.Clone(backendSettings[needs.Backend]), func(name string) bool {
		return slices.Contains(needs.Settings, name) || slices.Contains(given, name)
	})
}

// environmentName is what a path says of the environment, without the words
// that say what the file is and without the directory's own name.
func environmentName(file, own string) string {
	for end := path.Ext(file); valuesFile.MatchString("x"+end) || end == ".json"; end = path.Ext(file) {
		file = strings.TrimSuffix(file, end)
	}
	var named []string
	for _, part := range strings.Split(file, "/") {
		if part == own {
			continue
		}
		words := strings.FieldsFunc(part, func(r rune) bool { return r == '.' || r == '_' || r == '-' })
		for len(words) > 0 && ofKind.MatchString(words[0]) {
			words = words[1:]
		}
		for len(words) > 0 && ofKind.MatchString(words[len(words)-1]) {
			words = words[:len(words)-1]
		}
		if len(words) == 0 {
			continue
		}
		from := strings.Index(part, words[0])
		to := strings.LastIndex(part, words[len(words)-1]) + len(words[len(words)-1])
		if from >= 0 && to > from {
			named = append(named, part[from:to])
		}
	}
	return strings.Join(named, "/")
}

// planJob is one plan of the workflow: a directory, for an environment.
type planJob struct {
	directory string
	planEnvironment
	// version is the release of the tool it asks for.
	version string
}

// initArguments is the variable of Terraform's own that gives init more
// arguments. The repository's variable of the same name holds the ones that no
// file does.
const (
	initArguments       = "TF_CLI_ARGS_init"
	initArgumentsOfRepo = "${{ vars.TF_CLI_ARGS_INIT }}"
)

// variables are the lines that give the job its environment.
func (e planEnvironment) variables() []string {
	var lines []string
	for _, of := range [][2]string{{"TF_WORKSPACE", e.workspace}, {initArguments, strings.Join(e.init, " ")}, {"TF_CLI_ARGS_plan", strings.Join(e.plan, " ")}} {
		if of[1] != "" {
			lines = append(lines, of[0]+": "+yamlText(of[1]))
		}
	}
	return lines
}

// inCapitals writes the names of variables as Azure Pipelines passes them to a
// script, which the pipeline's own step hands to Terraform.
func inCapitals(variables []string) []string {
	var lines []string
	for _, line := range variables {
		name, value, _ := strings.Cut(line, ":")
		lines = append(lines, strings.ToUpper(name)+":"+value)
	}
	return lines
}

var (
	planInit         = regexp.MustCompile(`(?m)^( +)terraform init -input=false$`)
	templatePlanInit = regexp.MustCompile(`(?m)^( +)"\$terraform" init -input=false$`)
)

// workspaceLines end the step where a state has no workspace of the name.
// Terraform would make one, with nothing in it, and then plan every resource as
// new. Several backends make it in init, so init and the list run in the
// workspace every state has.
func (s terraformSettings) workspaceLines(host string) []recipeLine {
	if s.alone.workspace == "" && !slices.ContainsFunc(s.jobs, func(j planJob) bool { return j.workspace != "" }) {
		return nil
	}
	if host != githubHost {
		return []recipeLine{{templatePlanInit, `TF_WORKSPACE="" "$$terraform" init -input=false
${1}# Terraform would make a workspace that is not there, and plan all as new.
${1}if [ -n "$${TF_WORKSPACE:-}" ] && ! TF_WORKSPACE="" "$$terraform" workspace list | tr -d ' *' | grep -xF "$$TF_WORKSPACE" >/dev/null; then
${1}  fail "the state has no workspace $$TF_WORKSPACE: write the name of the one that holds it in ` + initOut[host] + `"
${1}fi`}}
	}
	return []recipeLine{{planInit, `TF_WORKSPACE="" terraform init -input=false
          # Terraform would make a workspace that is not there, and plan all as new.
          if [[ -n $$TF_WORKSPACE ]] && ! TF_WORKSPACE="" terraform workspace list | tr -d ' *' | grep -xF "$$TF_WORKSPACE" >/dev/null; then
            echo "::error::The state has no workspace $$TF_WORKSPACE: write the name of the one that holds it in this workflow"; exit 1
          fi`}}
}

// project is the name the comment gives the job's plan.
func (j planJob) project() string {
	name := j.directory
	if name == "." {
		name = "root"
	}
	return strings.TrimSpace(name + " " + j.name)
}

// stateLacks lists the settings of its state that no file gives a plan. The
// Region is not among them: AWS_REGION gives it.
func (f foundTerraform) stateLacks(j planJob) []string {
	needs := f.wants[j.directory]
	if needs == nil {
		return nil
	}
	return slices.DeleteFunc(lacksOfBackend(needs, j.settings), func(name string) bool { return name == "region" })
}

// sharesState says whether one variable of the repository can give the settings
// to every plan. Where there are several, the ones that tell states apart
// cannot be the same.
func (f foundTerraform) sharesState(settings []string) bool {
	if initOut[f.host] == "" {
		return false
	}
	if len(f.directories) == 1 && len(f.environments[f.directories[0]]) < 2 {
		return true
	}
	if slices.Contains(settings, "key") || slices.Contains(settings, "address") {
		return false
	}
	// On GitLab a variable of the project takes the place of the job's own.
	return f.host != gitlabHost || !slices.ContainsFunc(slices.Concat(slices.Collect(maps.Values(f.environments))...), func(e planEnvironment) bool { return len(e.init) > 0 })
}

// lacks are what a plan needs that init cannot write: a setting of its state, a
// profile, or a service it does not know.
func (f foundTerraform) lacks(j planJob) []string {
	needs := f.wants[j.directory]
	if needs == nil || needs.Backend == "cloud" || needs.Backend == "remote" {
		return nil
	}
	var lacks []string
	if settings := f.stateLacks(j); len(settings) > 0 && !f.sharesState(settings) {
		lacks = append(lacks, joinNames(settings)+" for the state")
	}
	if slices.Contains(needs.Configured["hashicorp/aws"], "profile") || slices.Contains(needs.Settings, "profile") || slices.Contains(j.settings, "profile") {
		lacks = append(lacks, "a profile of the AWS CLI, which the job does not have")
	}
	var others services
	others.add(needs)
	if len(others.unknown) > 0 {
		lacks = append(lacks, "the host and the credential of "+joinNames(others.unknown))
	}
	return lacks
}

// jobs are the plans the workflow makes, and left the ones it does not. Every
// directory has its first environment before any has its second. A
// plan that lacks what only a person knows would fail, so it is left while
// another lacks nothing.
func (f foundTerraform) jobs() (planned, left []planJob) {
	if f.terragrunt {
		return nil, nil
	}
	var all [][]planJob
	ready := func(j planJob) bool { return nameable(j.directory) && len(f.lacks(j)) == 0 }
	count := 0
	for _, directory := range f.directories {
		var of []planJob
		for _, e := range f.environments[directory] {
			of = append(of, planJob{directory: directory, planEnvironment: e})
		}
		if len(of) == 0 {
			of = []planJob{{directory: directory}}
		}
		all = append(all, of)
		for _, job := range of {
			if ready(job) {
				count++
			}
		}
	}
	some, most := count > 0, maxPlanJobs
	if f.host == githubHost || f.host == gitlabHost {
		// Of a longer list, a first job starts the ones a change reaches.
		most = max(most, count)
	}
	chosen := make([][]bool, len(all))
	for i, of := range all {
		chosen[i] = make([]bool, len(of))
	}
	for taken, round := 0, 0; taken < most; round++ {
		more := false
		for i, of := range all {
			if round >= len(of) || taken == most {
				continue
			}
			more = true
			if nameable(of[round].directory) && (!some || ready(of[round])) {
				chosen[i][round] = true
				taken++
			}
		}
		if !more {
			break
		}
	}
	for i, of := range all {
		for n, job := range of {
			if chosen[i][n] {
				planned = append(planned, job)
			} else {
				left = append(left, job)
			}
		}
	}
	return planned, left
}

// listedJobs names plans by their directories, each with its environments.
func listedJobs(jobs []planJob) string {
	var names, directories []string
	of := map[string][]string{}
	for _, job := range jobs {
		if !slices.Contains(directories, job.directory) {
			directories = append(directories, job.directory)
		}
		if job.name != "" {
			of[job.directory] = append(of[job.directory], job.name)
		}
	}
	more := len(directories) - maxPlanJobs
	for _, directory := range directories[:min(len(directories), maxPlanJobs)] {
		name := listedDirectories([]string{directory})
		if held := of[directory]; len(held) > maxPlanJobs {
			name += fmt.Sprintf(" (%s and %d more)", strings.Join(held[:maxPlanJobs], ", "), len(held)-maxPlanJobs)
		} else if len(held) > 0 {
			name += " (" + joinNames(held) + ")"
		}
		names = append(names, name)
	}
	if more > 0 {
		return strings.Join(names, ", ") + fmt.Sprintf(" and %d more", more)
	}
	return joinNames(names)
}
