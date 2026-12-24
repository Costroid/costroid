package main

import (
	"bytes"
	"cmp"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/focusfile"
)

// foundKubernetes is what a repository's files say of the manifests it
// deploys: a command for each deployment that prints them.
type foundKubernetes struct {
	deployments []rendered
	// left counts those past what one comment names.
	left int
	// hosts are the ones that the charts take their dependencies from.
	hosts []string
	// oidc says that init was asked for a sign-in, and rendering has none.
	oidc bool
}

// rendered is a deployment by the name the comment gives it, and the command
// that prints its manifests.
type rendered struct{ name, command string }

var (
	// clusterLines are a recipe's deployments, the last of a job's variables on
	// GitLab, and clusterHost the last host that the job on GitHub reaches.
	clusterLines = regexp.MustCompile(`(?m)^( +DEPLOYMENTS: \|\n)(?:    .*\n)+`)
	clusterHost  = regexp.MustCompile(`(?m)^( +)tuf-repo-cdn\.sigstore\.dev:443$`)

	// helmCommand is a line of a workflow that installs a chart or prints it.
	helmCommand = regexp.MustCompile(`\bhelm\s+(?:upgrade|install|template)\s+([^\n;&|]*)`)
	// plainWord is an argument that reads the same in any shell.
	plainWord = regexp.MustCompile(`^[A-Za-z0-9._=,:/@%+-]+$`)
	// clusterValues is the name of a file that holds the values of one environment.
	clusterValues = regexp.MustCompile(`^(?:values[-._]([A-Za-z0-9][A-Za-z0-9._-]*)|([A-Za-z0-9][A-Za-z0-9._-]*?)[-._]values)\.ya?ml$`)
	// makesPodsKind is a line of a plain manifest of a workload.
	makesPodsKind = regexp.MustCompile(`(?m)^kind: *["']?(?:Deployment|StatefulSet|DaemonSet|CronJob|Rollout)\b`)
)

// wordable says whether a command can hold the path as one word, unquoted.
func wordable(name string) bool { return nameable(name) && plainWord.MatchString(name) }

// helmValued are the flags of helm that take a value after a space.
var helmValued = []string{
	"-f", "--values", "-n", "--namespace", "--set", "--set-string", "--set-file", "--set-json", "--version", "--timeout", "--kube-context",
	"--kubeconfig", "--repo", "--history-max", "--description", "--username", "--password", "--output", "-o",
}

// chartFile is the part of a Chart.yaml that init reads.
type chartFile struct {
	Type         string `yaml:"type"`
	Dependencies []struct {
		Name       string `yaml:"name"`
		Repository string `yaml:"repository"`
	} `yaml:"dependencies"`
}

// findKubernetes reads the charts, the overlays and the plain manifests of a
// repository. How its workflows and Argo CD's Applications deploy a chart comes
// before the values files that stand beside it.
func findKubernetes(root string) foundKubernetes {
	charts, values, overlays, plain := map[string]chartFile{}, map[string][]string{}, map[string][]byte{}, map[string]bool{}
	var applications [][]byte
	walkOwn(root, func(file, name string, _ fs.DirEntry) {
		if text, err := readStart(file); path.Base(name) == "Chart.yaml" && err == nil {
			var chart chartFile
			if wordable(path.Dir(name)) && yaml.Unmarshal(text, &chart) == nil {
				charts[path.Dir(name)] = chart
			}
		}
	})
	inChart := func(name string) bool {
		for directory := path.Dir(name); ; directory = path.Dir(directory) {
			if _, holds := charts[directory]; holds {
				return true
			}
			if directory == "." || directory == "/" {
				return false
			}
		}
	}
	walkOwn(root, func(file, name string, _ fs.DirEntry) {
		base := path.Base(name)
		if ending := path.Ext(base); ending != ".yaml" && ending != ".yml" || !wordable(name) {
			return
		}
		for directory := range charts {
			if within, inside := strings.CutPrefix(name, strings.TrimPrefix(directory+"/", "./")); inside && environmentOf(within) != "" {
				values[directory] = append(values[directory], name)
			}
		}
		text, err := readStart(file)
		switch {
		case err != nil || inChart(name):
		case base == "kustomization.yaml" || base == "kustomization.yml":
			overlays[path.Dir(name)] = text
		case bytes.Contains(text, []byte("argoproj.io/")) && bytes.Contains(text, []byte("kind: Application")):
			applications = append(applications, text)
		case makesPodsKind.Match(text):
			plain[path.Dir(name)] = true
		}
	})
	// A chart inside another's charts directory is part of that one, and a
	// library has nothing to install.
	for directory, chart := range charts {
		if chart.Type == "library" || path.Base(path.Dir(directory)) == "charts" && inChart(path.Dir(path.Dir(directory))+"/x") {
			delete(charts, directory)
		}
	}

	var found foundKubernetes
	stated := map[string]bool{}
	add := func(chart, name, command string) {
		stated[chart] = true
		found.add(name, command)
	}
	for _, text := range workflowsOf(root) {
		readHelm(string(text), charts, add)
	}
	for _, text := range applications {
		readApplications(text, charts, add)
	}
	for _, directory := range slices.Sorted(maps.Keys(charts)) {
		if stated[directory] {
			continue
		}
		release := path.Base(directory)
		if directory == "." {
			release = "app"
		}
		command := "helm template " + release + " " + directory
		slices.Sort(values[directory])
		for _, file := range values[directory] {
			environment := environmentOf(strings.TrimPrefix(file, strings.TrimPrefix(directory+"/", "./")))
			if len(charts) > 1 {
				environment = release + "-" + environment
			}
			found.add(environment, command+" --values "+file)
		}
		if len(values[directory]) == 0 {
			found.add(release, command)
		}
	}
	tops := topOverlays(overlays)
	for _, directory := range tops {
		name := path.Base(directory)
		if directory == "." {
			name = "app"
		}
		if len(charts) > 0 || slices.ContainsFunc(tops, func(other string) bool { return other != directory && path.Base(other) == path.Base(directory) }) {
			name = overlayOwner(directory) + name
		}
		found.add(name, "kubectl kustomize "+directory)
	}
	if len(found.deployments) == 0 && len(plain) > 0 {
		directory := sharedDirectory(slices.Sorted(maps.Keys(plain)))
		name := path.Base(directory)
		if directory == "." {
			name = "app"
		}
		found.add(name, `find `+directory+` -name '*.y*ml' -not -path '*/.*' -exec awk 'FNR == 1 {print "---"} 1' {} +`)
	}
	found.withDependencies(root, charts)
	found.order()
	return found
}

// add names a deployment, once for each command, and by a name of its own.
func (f *foundKubernetes) add(name, command string) {
	taken := func(name string) bool {
		return slices.ContainsFunc(f.deployments, func(d rendered) bool { return d.name == name })
	}
	if slices.ContainsFunc(f.deployments, func(d rendered) bool { return d.command == command }) {
		return
	}
	unique := name
	for n := 2; taken(unique); n++ {
		unique = fmt.Sprintf("%s-%d", name, n)
	}
	f.deployments = append(f.deployments, rendered{unique, command})
}

// order puts production first, and keeps as many as one comment names.
func (f *foundKubernetes) order() {
	first := func(d rendered) int {
		if slices.ContainsFunc(strings.FieldsFunc(d.name, func(r rune) bool { return strings.ContainsRune("-._", r) }), func(word string) bool {
			return slices.Contains([]string{"production", "prod", "prd", "live"}, word)
		}) {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(f.deployments, func(a, b rendered) int { return cmp.Compare(first(a), first(b)) })
	kept := min(len(f.deployments), focusfile.MaxDeployments)
	f.deployments, f.left = f.deployments[:kept], len(f.deployments)-kept
}

// environmentOf is the environment whose values a file of a chart holds, by the
// file's path from the chart, and empty for any other file.
func environmentOf(within string) string {
	name := path.Base(within)
	environment := ""
	switch directory := path.Dir(within); {
	case clusterValues.MatchString(name):
		match := clusterValues.FindStringSubmatch(name)
		environment = match[1] + match[2]
	case slices.Contains([]string{"values", "env", "envs", "environments"}, directory):
		environment = strings.TrimSuffix(name, path.Ext(name))
	}
	if first, _, _ := strings.Cut(within, "/"); slices.Contains([]string{"templates", "charts", "crds", "ci", "tests", "examples"}, first) ||
		slices.Contains([]string{"example", "examples", "sample", "test", "ci", "schema"}, environment) || !plainWord.MatchString(environment) {
		return ""
	}
	return environment
}

// workflowsOf are the texts of the workflows and pipelines of a repository, on
// each host. A file that names deployments for Costroid is left out: those may
// be the example's, and init names the ones it wrote again the same way.
func workflowsOf(root string) [][]byte {
	files := globbed(root, ".github/workflows/*.yml", ".github/workflows/*.yaml", gitlabCI, ".gitlab/*.yml", ".gitlab/*/*.yml")
	var texts [][]byte
	for _, file := range append(files, azurePipelinePaths(root)...) {
		if text, err := readStart(filepath.Join(root, filepath.FromSlash(file))); err == nil && !gitlabVersion.Match(text) && !clusterLines.Match(text) {
			texts = append(texts, text)
		}
	}
	return texts
}

var (
	continuedLine  = regexp.MustCompile(`\\\n\s*`)
	workflowsValue = regexp.MustCompile(`\$\{\{.*?\}\}`)
)

// readHelm finds the charts of the repository that a workflow installs, with
// the values files and the settings it states. A chart or a values file named
// by a variable of the workflow is no deployment init can name.
func readHelm(text string, charts map[string]chartFile, add func(chart, name, command string)) {
	for _, match := range helmCommand.FindAllStringSubmatch(workflowsValue.ReplaceAllString(continuedLine.ReplaceAllString(text, " "), "$$"), -1) {
		var named, options, files []string
		known := true
		words := strings.Fields(match[1])
		for n := 0; n < len(words); n++ {
			word := strings.Trim(words[n], `"'`)
			if !strings.HasPrefix(word, "-") {
				named = append(named, word)
				continue
			}
			flag, value, joined := strings.Cut(word, "=")
			if !joined && slices.Contains(helmValued, flag) && n+1 < len(words) {
				n++
				value = strings.Trim(words[n], `"'`)
			}
			plain := plainWord.MatchString(value)
			switch flag {
			case "-f", "--values":
				known = known && plain
				for file := range strings.SplitSeq(value, ",") {
					files = append(files, path.Clean(file))
				}
			case "-n", "--namespace", "--set", "--set-string":
				if plain {
					options = append(options, flag+" "+value)
				}
			}
		}
		if len(named) == 0 || !known {
			continue
		}
		chart, release := path.Clean(named[len(named)-1]), ""
		if len(named) > 1 && plainWord.MatchString(named[0]) {
			release = named[0]
		}
		if _, holds := charts[chart]; !holds {
			continue
		}
		add(chart, deploymentName(release, chart, files), helmTemplate(release, chart, files, options))
	}
}

// helmTemplate is the command that prints a chart.
func helmTemplate(release, chart string, files, options []string) string {
	command := "helm template " + cmp.Or(release, defaultRelease(chart)) + " " + chart
	for _, file := range files {
		command += " --values " + file
	}
	for _, option := range options {
		command += " " + option
	}
	return command
}

func defaultRelease(chart string) string {
	if chart == "." {
		return "app"
	}
	return path.Base(chart)
}

// deploymentName is the environment of the last values file that states one,
// after the release, or the release alone.
func deploymentName(release, chart string, files []string) string {
	release = cmp.Or(release, defaultRelease(chart))
	for _, file := range slices.Backward(files) {
		environment := environmentOf(path.Base(file))
		if environment == "" && path.Base(file) == "values.yaml" && path.Dir(file) != path.Clean(chart) {
			environment = path.Base(path.Dir(file))
		}
		if environment != "" && environment != "." && !strings.Contains(release, environment) {
			return release + "-" + environment
		}
	}
	return release
}

// readApplications finds the charts of the repository that Applications of Argo
// CD deploy.
func readApplications(text []byte, charts map[string]chartFile, add func(chart, name, command string)) {
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	for {
		var application struct {
			Kind     string `yaml:"kind"`
			Metadata struct {
				Name string `yaml:"name"`
			} `yaml:"metadata"`
			Spec struct {
				Source struct {
					Path string `yaml:"path"`
					Helm struct {
						Release string   `yaml:"releaseName"`
						Files   []string `yaml:"valueFiles"`
					} `yaml:"helm"`
				} `yaml:"source"`
				Destination struct {
					Namespace string `yaml:"namespace"`
				} `yaml:"destination"`
			} `yaml:"spec"`
		}
		if decoder.Decode(&application) != nil {
			return
		}
		source := application.Spec.Source
		chart := path.Clean(cmp.Or(source.Path, "/"))
		if _, holds := charts[chart]; application.Kind != "Application" || !holds || !plainWord.MatchString(application.Metadata.Name) {
			continue
		}
		var files, options []string
		for _, file := range source.Helm.Files {
			// Argo CD reads a values file from the chart's directory.
			files = append(files, path.Join(chart, file))
		}
		if slices.ContainsFunc(files, func(file string) bool { return !plainWord.MatchString(file) || strings.HasPrefix(file, "../") }) {
			continue
		}
		if plainWord.MatchString(application.Spec.Destination.Namespace) {
			options = append(options, "--namespace "+application.Spec.Destination.Namespace)
		}
		release := cmp.Or(source.Helm.Release, application.Metadata.Name)
		if plainWord.MatchString(release) {
			add(chart, application.Metadata.Name, helmTemplate(release, chart, files, options))
		}
	}
}

// topOverlays are the directories of Kustomize that no other one builds on.
func topOverlays(overlays map[string][]byte) []string {
	built := map[string]bool{}
	for directory, text := range overlays {
		var kustomization struct {
			Kind       string   `yaml:"kind"`
			Resources  []string `yaml:"resources"`
			Bases      []string `yaml:"bases"`
			Components []string `yaml:"components"`
		}
		if yaml.Unmarshal(text, &kustomization) != nil || kustomization.Kind == "Component" {
			built[directory] = true
		}
		for _, from := range slices.Concat(kustomization.Resources, kustomization.Bases, kustomization.Components) {
			built[path.Join(directory, from)] = true
		}
	}
	return slices.DeleteFunc(slices.Sorted(maps.Keys(overlays)), func(directory string) bool { return built[directory] || !wordable(directory) })
}

// overlayOwner is the directory that an overlay belongs to, as the start of a
// name, and empty for one that has none.
func overlayOwner(overlay string) string {
	for directory := path.Dir(overlay); directory != "."; directory = path.Dir(directory) {
		if base := path.Base(directory); !slices.Contains([]string{"overlays", "overlay", "environments", "envs", "env"}, base) {
			return base + "-"
		}
	}
	return ""
}

// sharedDirectory is the deepest directory that holds all of the others.
func sharedDirectory(directories []string) string {
	shared := directories[0]
	for _, directory := range directories[1:] {
		for shared != "." && directory != shared && !strings.HasPrefix(directory, shared+"/") {
			shared = path.Dir(shared)
		}
	}
	return shared
}

// withDependencies has the charts that keep no copy of their dependencies in the
// repository fetch them first, and names the hosts that takes.
func (f *foundKubernetes) withDependencies(root string, charts map[string]chartFile) {
	for _, directory := range slices.Sorted(maps.Keys(charts)) {
		fetches := false
		for _, dependency := range charts[directory].Dependencies {
			from, err := url.Parse(dependency.Repository)
			if err != nil || !slices.Contains([]string{"https", "http", "oci"}, from.Scheme) || !plainWord.MatchString(from.Host) || !plainWord.MatchString(dependency.Name) {
				continue
			}
			kept, _ := filepath.Glob(filepath.Join(root, filepath.FromSlash(directory), "charts", dependency.Name+"*"))
			if len(kept) > 0 {
				continue
			}
			fetches = true
			host := from.Host
			if from.Port() == "" {
				host += ":443"
			}
			if !slices.Contains(f.hosts, host) {
				f.hosts = append(f.hosts, host)
			}
		}
		for n, d := range f.deployments {
			if fetches && strings.HasPrefix(d.command, "helm template ") && strings.Fields(d.command)[3] == directory {
				f.deployments[n].command = "helm dependency update " + directory + " >&2 && " + d.command
			}
		}
	}
}

// lines are those the recipe of a host takes from what init found.
func (f foundKubernetes) lines(host string) []recipeLine {
	if len(f.deployments) == 0 {
		return nil
	}
	text, indent := "", "    "
	if host == gitlabHost {
		indent = "      "
	}
	for _, d := range f.deployments {
		text += indent + d.name + " " + d.command + "\n"
	}
	lines := []recipeLine{{clusterLines, strings.ReplaceAll(text, "$", "$$")}}
	if host == githubHost && len(f.hosts) > 0 {
		lines = append(lines, recipeLine{clusterHost, "tuf-repo-cdn.sigstore.dev:443\n            " + strings.Join(f.hosts, "\n            ")})
	}
	return lines
}

const clusterGuide = cli.Documentation + "/infrastructure#say-what-a-kubernetes-change-asks-for"

// clustersKey is the key of costroid.yml that states where deployments run.
const clustersKey = "kubernetes"

// What is left on GitLab and on Azure Pipelines beside the deployments.
const (
	gitlabClusterNeeds = " Set COSTROID_GITLAB_TOKEN as a CI/CD variable with the environment scope costroid-report, and leave it unprotected. " + cli.Documentation + "/recipes#give-the-report-a-token says which token. The job reads no other credential and reaches no cluster. Merge requests need no label."
	azureClusterNeeds  = " It needs no service connection and no secret, and reaches no cluster. Microsoft's agents hold helm and kubectl, and an agent of your own has to."
)

// names are the deployments the workflow reads.
func (f foundKubernetes) names() []string {
	names := make([]string, len(f.deployments))
	for n, d := range f.deployments {
		names[n] = d.name
	}
	return names
}

// writeClusters writes a cluster for each deployment, commented out, below the
// key of the costroid.yml that init writes. The region and the node are ones to
// replace: nothing in a repository's manifests says where they run.
func writeClusters(text *strings.Builder, deployments []string) {
	if len(deployments) == 0 {
		deployments = []string{"production"}
	}
	writeComment(text, "#   # ", "The region and the node are examples: put those of each cluster.")
	for _, name := range deployments {
		fmt.Fprintf(text, "#   - name: %s\n#     region: eu-central-1\n#     node: m7g.xlarge\n", name)
	}
}

// needs says what the recipe of a host reads, and what is left to compare.
func (f foundKubernetes) needs(host string) string {
	names := f.names()
	job, change, left := "workflow", "pull request", " The workflow needs no secret and reaches no cluster."
	switch host {
	case gitlabHost:
		job, change, left = "job costroid:kubernetes", "merge request", gitlabClusterNeeds
	case azureHost:
		job, left = "pipeline", azureClusterNeeds
	}
	said := "This repository holds Kubernetes manifests and no Terraform to plan, so the " + job + " says how much more or less CPU and memory a " + change + " asks the cluster for. It reads " + joinNames(names) + ". Compare the commands in DEPLOYMENTS with how you deploy: a values file or a setting that is missing there changes the count." + left
	if f.left > 0 {
		them := "them"
		if f.left == 1 {
			them = "it"
		}
		said += fmt.Sprintf(" init found %d more and left %s out, since a comment names %d.", f.left, them, focusfile.MaxDeployments)
	}
	if len(f.hosts) > 0 {
		said += " Charts fetch their dependencies from " + joinNames(f.hosts) + "."
		if host == githubHost {
			said += " A host that sends the download elsewhere needs that one in allowed-endpoints too."
		}
	}
	if f.oidc {
		said += " It signs in to no cloud, so --auth oidc has nothing to change."
	}
	return said + " " + clusterGuide + " says how to read the comment."
}

// firstClusterComment is what the first comment of the workflow says.
const firstClusterComment = "The first comment says what the change asks for. For what that costs, uncomment " + clustersKey + " in " + configFile + " and state the region and a node of each cluster. The workflow reads the pull request's own file, so the next one shows it."

// clustersToo is the note for a repository that holds manifests beside what the
// file init wrote prices.
const clustersToo = "This repository holds Kubernetes manifests too, and what init wrote does not read them. To have the same comment say what a change asks of the cluster, add a job as " + clusterGuide + " shows."
