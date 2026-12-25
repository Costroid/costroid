package main

import (
	"bytes"
	"cmp"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/helmfile"
)

// foundKubernetes is what a repository's files say of the manifests it
// deploys: a command for each deployment that prints them.
type foundKubernetes struct {
	deployments []rendered
	// left counts those past what one comment names.
	left int
	// hosts are the ones that the charts and their dependencies come from.
	hosts []string
	// skipped are the releases of Flux and helmfile whose chart takes a sign-in.
	skipped []string
	// helmfile says that a command runs helmfile, which comes in an image.
	helmfile bool
	// oidc says that init was asked for a sign-in, and rendering has none.
	oidc bool
	// besidePlan says that a job beside this one plans, and unpriced names the
	// directories of a Terraform that holds nothing to price, so none does.
	besidePlan bool
	unpriced   []string
}

// rendered is a deployment by the name the comment gives it, and the command
// that prints its manifests. chart is the directory of the chart it prints, where
// this repository holds one.
type rendered struct {
	name, command, chart string
	// application prints a line where the repository holds the Application of
	// Argo CD that the command reads. There is nothing to print where it does not.
	application string
	// newest says that the command names no version of a chart that a workflow
	// takes at the version a variable holds.
	newest bool
}

// line is the command as DEPLOYMENTS holds it.
func (d rendered) line() string {
	if d.application == "" {
		return d.command
	}
	// No name follows a dollar sign: GitLab and its runner put their own values,
	// or nothing, in place of $name and of $1 in a job's variables.
	return d.application + " | while read -r _; do " + d.command + "; done"
}

var (
	// clusterLines are a recipe's deployments, the last of a job's variables on
	// GitLab, and clusterHost the last host that the job on GitHub reaches.
	clusterLines = regexp.MustCompile(`(?m)^( +DEPLOYMENTS: \|\n)(?:    .*\n)+`)
	clusterHost  = regexp.MustCompile(`(?m)^( +)tuf-repo-cdn\.sigstore\.dev:443$`)
	// clusterImage is the image of the job on GitLab that renders.
	clusterImage = regexp.MustCompile(`alpine/k8s:\S+`)

	// helmCommand is a line of a workflow that installs a chart or prints it.
	helmCommand = regexp.MustCompile(`\bhelm\s+(?:upgrade|install|template)\s+([^\n;&|]*)`)
	// helmRepository is a line of a workflow that names a chart repository, and
	// helmLogin one that signs in to a registry.
	helmRepository = regexp.MustCompile(`\bhelm\s+repo\s+add\s+([^\n;&|]*)`)
	helmLogin      = regexp.MustCompile(`\bhelm\s+registry\s+login\s+([^\n;&|]*)`)
	// plainWord is an argument that reads the same in any shell.
	plainWord = regexp.MustCompile(`^[A-Za-z0-9._=,:/@%+-]+$`)
	// chartVersion is a version of a chart, or a range of them in one word.
	chartVersion = regexp.MustCompile(`^[~^<>=]*[A-Za-z0-9.*+-]+$`)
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
// repository. How its workflows, Argo CD's Applications and Flux deploy a chart
// comes before the values files that stand beside it.
func findKubernetes(root string) foundKubernetes {
	charts, values, overlays, plain := map[string]chartFile{}, map[string][]string{}, map[string][]byte{}, map[string]bool{}
	applications, fluxed := map[string][]byte{}, map[string][]byte{}
	var helmfiles []string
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
		if (helmfileName.MatchString(base) || path.Base(path.Dir(name)) == "helmfile.d") && wordable(name) && !inChart(name) {
			helmfiles = append(helmfiles, name)
			return
		}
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
			applications[name] = text
		case bytes.Contains(text, []byte("toolkit.fluxcd.io/")) || bytes.Contains(text, []byte("fluxcd.controlplane.io/")):
			fluxed[name] = text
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
	// A chart of a registry comes after the repository's own.
	var fetched []release
	add := func(of release) {
		if of.host != "" {
			fetched = append(fetched, of)
			return
		}
		stated[of.chart] = true
		found.add(of.rendered)
	}
	workflows := workflowsOf(root)
	repositories := chartRepositories(workflows)
	for _, text := range workflows {
		readHelm(string(text), charts, repositories, add)
	}
	for _, file := range slices.Sorted(maps.Keys(applications)) {
		readApplications(root, file, applications[file], charts, add)
	}
	flux := readFlux(root, fluxed, overlays)
	for _, cluster := range flux.clusters {
		name := path.Base(cluster)
		if cluster == "." {
			name = "app"
		}
		found.add(rendered{name: name, command: flux.command(cluster)})
	}
	if len(flux.clusters) > 0 {
		// Flux deploys the overlays, the plain manifests and the charts of its
		// releases.
		clear(overlays)
		clear(plain)
		maps.Copy(stated, flux.charts)
		found.skipped = flux.skip
		for _, host := range flux.hosts {
			found.reach(host)
		}
	}
	run := readHelmfiles(root, helmfiles)
	for _, d := range run.deployments {
		found.add(rendered{name: d.name, command: d.command})
	}
	if len(run.deployments) > 0 {
		found.helmfile = true
		for directory := range charts {
			stated[directory] = stated[directory] || run.renders(directory)
		}
		maps.DeleteFunc(overlays, func(directory string, _ []byte) bool { return run.renders(directory) })
		found.skipped = append(found.skipped, run.skip...)
		for _, host := range run.hosts {
			found.reach(host)
		}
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
			found.add(rendered{name: environment, command: command + " --values " + file, chart: directory})
		}
		if len(values[directory]) == 0 {
			found.add(rendered{name: release, command: command, chart: directory})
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
		found.add(rendered{name: name, command: "kubectl kustomize " + directory})
	}
	if len(found.deployments) == 0 && len(plain) > 0 {
		directory := sharedDirectory(slices.Sorted(maps.Keys(plain)))
		name := path.Base(directory)
		if directory == "." {
			name = "app"
		}
		found.add(rendered{name: name, command: `find ` + directory + ` -name '*.y*ml' -not -path '*/.*' -exec awk 'FNR == 1 {print "---"} 1' {} +`})
	}
	found.withDependencies(root, charts)
	for _, of := range fetched {
		found.add(of.rendered)
		found.reach(of.host)
	}
	found.order()
	return found
}

// add names a deployment, once for each command, and by a name of its own.
func (f *foundKubernetes) add(of rendered) {
	taken := func(name string) bool {
		return slices.ContainsFunc(f.deployments, func(d rendered) bool { return d.name == name })
	}
	if slices.ContainsFunc(f.deployments, func(d rendered) bool { return d.line() == of.line() }) {
		return
	}
	name := of.name
	for n := 2; taken(of.name); n++ {
		of.name = fmt.Sprintf("%s-%d", name, n)
	}
	f.deployments = append(f.deployments, of)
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

// release is a deployment of a chart, as a workflow or an Application states it.
type release struct {
	rendered
	// host is where a chart that is not in the repository is fetched from.
	host string
}

// words are the arguments of a command that take no flag, and the values of its
// flags in their order.
func words(line string) (named []string, flags [][2]string) {
	all := strings.Fields(line)
	for n := 0; n < len(all); n++ {
		word := strings.Trim(all[n], `"'`)
		if !strings.HasPrefix(word, "-") {
			named = append(named, word)
			continue
		}
		flag, value, joined := strings.Cut(word, "=")
		if !joined && slices.Contains(helmValued, flag) && n+1 < len(all) {
			n++
			value = strings.Trim(all[n], `"'`)
		}
		flags = append(flags, [2]string{flag, value})
	}
	return named, flags
}

// helmLines are the arguments of the commands of a workflow that the pattern
// finds, with a mark that is no plain word for each value of the workflow.
func helmLines(text string, of *regexp.Regexp) []string {
	var lines []string
	for _, match := range of.FindAllStringSubmatch(workflowsValue.ReplaceAllString(continuedLine.ReplaceAllString(text, " "), "$$"), -1) {
		lines = append(lines, match[1])
	}
	return lines
}

// chartRepositories are the addresses that the workflows give the names of
// chart repositories. One that takes a password is left out, and so is a
// registry that a workflow signs in to: the job that renders holds no secret.
func chartRepositories(workflows [][]byte) map[string]string {
	repositories := map[string]string{}
	for _, text := range workflows {
		for _, line := range helmLines(string(text), helmRepository) {
			if named, flags := words(line); len(named) == 2 && !signsIn(flags) {
				repositories[named[0]] = named[1]
			}
		}
	}
	for _, text := range workflows {
		for _, line := range helmLines(string(text), helmLogin) {
			if named, _ := words(line); len(named) > 0 {
				repositories[signedIn+strings.TrimPrefix(named[0], "oci://")] = ""
			}
		}
	}
	return repositories
}

// signedIn starts the key of a registry that a workflow signs in to, which no
// name of a chart repository does.
const signedIn = "login "

func signsIn(flags [][2]string) bool {
	return slices.ContainsFunc(flags, func(flag [2]string) bool {
		return slices.Contains([]string{"--username", "--password", "--password-stdin", "--cert-file"}, flag[0])
	})
}

// fromRegistry gives the arguments of helm that name a chart of a registry or
// of a chart repository, and the host it is fetched from. It gives none for a
// chart that takes a sign-in, or that a variable names.
func fromRegistry(chart, repository string, repositories map[string]string) (arguments, host string) {
	address := chart
	switch alias, name, joined := strings.Cut(chart, "/"); {
	case strings.HasPrefix(chart, "oci://"):
	case repository != "" && !joined:
		address = repository
	case repository == "" && joined && !strings.Contains(name, "/") && repositories[alias] != "":
		chart, address = name, repositories[alias]
	default:
		return "", ""
	}
	from, err := url.Parse(address)
	if err != nil || !slices.Contains([]string{"https", "http", "oci"}, from.Scheme) || from.User != nil || from.Host == "" || !plainWord.MatchString(address) || !plainWord.MatchString(chart) {
		return "", ""
	}
	if _, signed := repositories[signedIn+from.Host]; signed {
		return "", ""
	}
	if address != chart {
		chart += " --repo " + address
	}
	return chart, withPort(from)
}

// withPort is the host of an address with the port it is reached at.
func withPort(address *url.URL) string {
	switch {
	case address.Port() != "":
		return address.Host
	case address.Scheme == "http":
		return address.Host + ":80"
	}
	return address.Host + ":443"
}

// readHelm finds the charts that a workflow installs, of the repository and of
// a registry, with the values files and the settings it states. A chart or a
// values file named by a variable of the workflow is no deployment init can
// name.
func readHelm(text string, charts map[string]chartFile, repositories map[string]string, add func(release)) {
	for _, line := range helmLines(text, helmCommand) {
		named, flags := words(line)
		var options, files []string
		known, newest, version, repository := true, false, "", ""
		for _, flag := range flags {
			value := flag[1]
			plain := plainWord.MatchString(value)
			switch flag[0] {
			case "-f", "--values":
				known = known && plain
				for file := range strings.SplitSeq(value, ",") {
					files = append(files, path.Clean(file))
				}
			case "-n", "--namespace", "--set", "--set-string":
				if plain {
					options = append(options, flag[0]+" "+value)
				}
			case "--version":
				if plain {
					version = " --version " + value
				} else if chartVersion.MatchString(value) {
					version = " --version '" + value + "'"
				} else {
					newest = true
				}
			case "--repo":
				repository = value
			}
		}
		if len(named) == 0 || !known {
			continue
		}
		stated, name := named[len(named)-1], ""
		if len(named) > 1 && plainWord.MatchString(named[0]) {
			name = named[0]
		}
		if chart := path.Clean(stated); repository == "" {
			if _, holds := charts[chart]; holds {
				add(release{rendered: rendered{name: deploymentName(name, chart, files), command: helmTemplate(name, chart, chart, files, options), chart: chart}})
				continue
			}
		}
		if arguments, host := fromRegistry(stated, repository, repositories); host != "" && !signsIn(flags) {
			add(release{host: host, rendered: rendered{name: deploymentName(name, stated, files), command: helmTemplate(name, stated, arguments+version, files, options), newest: newest}})
		}
	}
}

// helmTemplate is the command that prints a chart, which the arguments name.
func helmTemplate(release, chart, arguments string, files, options []string) string {
	command := "helm template " + cmp.Or(release, defaultRelease(chart)) + " " + arguments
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

// application is an Application of Argo CD.
type application struct {
	Kind     string `yaml:"kind"`
	Metadata struct {
		Name string `yaml:"name"`
	} `yaml:"metadata"`
	Spec struct {
		Source      *applicationSource  `yaml:"source"`
		Sources     []applicationSource `yaml:"sources"`
		Destination struct {
			Namespace string `yaml:"namespace"`
		} `yaml:"destination"`
	} `yaml:"spec"`
}

type applicationSource struct {
	Path       string `yaml:"path"`
	Chart      string `yaml:"chart"`
	Repository string `yaml:"repoURL"`
	// Ref names the source, for the values files of another to start with.
	Ref  string `yaml:"ref"`
	Helm struct {
		Release    string    `yaml:"releaseName"`
		Files      []string  `yaml:"valueFiles"`
		Values     string    `yaml:"values"`
		Object     yaml.Node `yaml:"valuesObject"`
		Parameters []struct {
			Name  string `yaml:"name"`
			Value string `yaml:"value"`
		} `yaml:"parameters"`
	} `yaml:"helm"`
}

// readApplications finds the charts that Applications of Argo CD deploy, of the
// repository and of a registry. What an Application states itself, the version
// of a chart, the values and the parameters, the command reads from the file, so
// that a change to it counts.
func readApplications(root, file string, text []byte, charts map[string]chartFile, add func(release)) {
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	for {
		var of application
		if decoder.Decode(&of) != nil {
			return
		}
		if of.Kind != "Application" || !plainWord.MatchString(of.Metadata.Name) {
			continue
		}
		// The file may hold more documents, now or on the other side of a change,
		// and one side may hold neither this one nor the file.
		reads := func(what string) string {
			return `yq 'select(.kind == "Application" and .metadata.name == "` + of.Metadata.Name + `") | ` + what + "' " + file
		}
		there, held := "[ ! -e "+file+" ] || "+reads(".kind"), reads(".spec")
		if of.Spec.Source != nil && len(of.Spec.Sources) == 0 {
			of.from(*of.Spec.Source, there, held, ".source", root, charts, add)
		}
		for n, source := range of.Spec.Sources {
			at := ".sources[]"
			if of.sharesChart(n) {
				at = fmt.Sprintf(".sources[%d]", n)
			}
			of.from(source, there, held, at, root, charts, add)
		}
	}
}

// key is what tells a source from the others of an Application, with its value.
func (s applicationSource) key() (name, value string) {
	if s.Chart != "" {
		return "chart", s.Chart
	}
	return "path", s.Path
}

// sharesChart says that another source has the same chart, or that its path does
// not read the same in a command. Its place then tells it from the others, which
// a change can move.
func (a application) sharesChart(n int) bool {
	key, value := a.Spec.Sources[n].key()
	return !plainWord.MatchString(value) || slices.ContainsFunc(slices.Delete(slices.Clone(a.Spec.Sources), n, n+1), func(other applicationSource) bool {
		of, its := other.key()
		return of == key && its == value
	})
}

// from adds the deployment that one source of an Application makes. there prints
// a line where the file holds the Application, held prints its spec, and at is
// where that holds the source.
func (a application) from(source applicationSource, there, held, at, root string, charts map[string]chartFile, add func(release)) {
	made := release{rendered: rendered{chart: path.Clean(cmp.Or(source.Path, "/")), application: there}}
	// The chart that the command names is the one that the Application has, or yq
	// finds nothing and fails.
	found := at
	if key, value := source.key(); plainWord.MatchString(value) {
		found += fmt.Sprintf(" | select(.%s == %q) | ", key, value)
	}
	if strings.HasSuffix(at, "[]") {
		at = found
	}
	argument := func(what string) string { return `"$(` + held + " | yq '" + at + what + `')"` }
	arguments := made.chart
	if source.Chart != "" {
		address := source.Repository
		if !strings.Contains(address, "://") {
			// Argo CD names a registry without the scheme.
			address = "oci://" + address
		}
		if strings.HasPrefix(address, "oci://") {
			arguments, made.host = fromRegistry(address+"/"+source.Chart, "", nil)
		} else {
			arguments, made.host = fromRegistry(source.Chart, address, nil)
		}
		if made.host == "" {
			return
		}
		arguments += " --version " + argument(`.targetRevision // ""`)
	} else if _, holds := charts[made.chart]; !holds {
		return
	}
	var files, options []string
	for _, file := range source.Helm.Files {
		if file = a.valuesFile(source, file, root); file == "" {
			return
		}
		files = append(files, file)
	}
	for _, each := range source.Helm.Parameters {
		if !plainWord.MatchString(each.Name) || strings.Contains(each.Value, ",") {
			return
		}
	}
	// The values come through a pipe, whose failure is the command's. One of a yq
	// inside an argument of helm is not.
	files = append(files, "-")
	options = append(options, "--set "+argument(`.helm.parameters // [] | map(.name + "=" + .value) | join(",")`))
	if plainWord.MatchString(a.Spec.Destination.Namespace) {
		options = append(options, "--namespace "+a.Spec.Destination.Namespace)
	}
	name := cmp.Or(source.Helm.Release, a.Metadata.Name)
	if !plainWord.MatchString(name) {
		return
	}
	made.name, made.command = a.Metadata.Name, held+" | yq -e '"+found+`.helm | .valuesObject // .values // ""' | `+helmTemplate(name, "", arguments, files, options)
	if made.host != "" {
		made.chart = ""
	}
	add(made)
}

// valuesFile is the path of a values file from the repository's root, and empty
// for one that this repository does not hold. Argo CD reads it from the chart's
// directory, or from the source that its first part names.
func (a application) valuesFile(source applicationSource, file, root string) string {
	of, within, _ := strings.Cut(file, "/")
	switch ref, named := strings.CutPrefix(of, "$"); {
	case named && slices.ContainsFunc(a.Spec.Sources, func(other applicationSource) bool { return other.Ref == ref }):
		file = path.Clean(within)
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(file))); err != nil {
			return ""
		}
	case source.Chart != "":
		return ""
	default:
		file = path.Join(path.Clean(source.Path), file)
	}
	if !plainWord.MatchString(file) || strings.HasPrefix(file, "../") {
		return ""
	}
	return file
}

// topOverlays are the directories of Kustomize that no other one builds on.
func topOverlays(overlays map[string][]byte) []string {
	built := map[string]bool{}
	for directory, text := range overlays {
		of := readOverlay(text)
		if of.unread || of.Kind == "Component" {
			built[directory] = true
		}
		for _, on := range of.directories(directory) {
			built[on] = true
		}
	}
	return slices.DeleteFunc(slices.Sorted(maps.Keys(overlays)), func(directory string) bool { return built[directory] || !wordable(directory) })
}

// overlayFile is the part of a file of Kustomize that says what it builds on.
type overlayFile struct {
	Kind       string   `yaml:"kind"`
	Resources  []string `yaml:"resources"`
	Bases      []string `yaml:"bases"`
	Components []string `yaml:"components"`

	unread bool
}

func readOverlay(text []byte) overlayFile {
	var of overlayFile
	of.unread = yaml.Unmarshal(text, &of) != nil
	return of
}

// directories are what an overlay in a directory names.
func (o overlayFile) directories(directory string) []string {
	var all []string
	for _, from := range slices.Concat(o.Resources, o.Bases, o.Components) {
		all = append(all, path.Join(directory, from))
	}
	return all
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
			f.reach(withPort(from))
		}
		for n, d := range f.deployments {
			if fetches && d.chart == directory {
				d.command = "helm dependency update " + directory + " >&2 && " + d.command
				f.deployments[n] = d
			}
		}
	}
}

// reach adds a host that the job fetches a chart from.
func (f *foundKubernetes) reach(host string) {
	if !slices.Contains(f.hosts, host) {
		f.hosts = append(f.hosts, host)
	}
}

var (
	// dockerHub are the hosts that Docker Hub signs a download in at and sends
	// it to. Docker's list of them is at
	// https://docs.docker.com/desktop/setup/allow-list/, read 2026-12-24. The one
	// of CloudFront is where a chart of 2026-12-24 came from. The one of S3 is not
	// on the list: recorded GitHub Actions run 51516569018 was sent there on the
	// same day.
	dockerHub = []string{
		"auth.docker.io:443", "production.cloudflare.docker.com:443", "production.cloudfront.docker.com:443",
		"docker-images-prod.6aa30f8b08e16409b46e0173d6de2f56.r2.cloudflarestorage.com:443",
		"docker-images-prod.s3.dualstack.us-east-1.amazonaws.com:443",
	}
	// sentTo are the other hosts that a download from a registry takes.
	sentTo = map[string][]string{
		"registry-1.docker.io:443": dockerHub,
		// Its index names charts of Docker Hub:
		// https://blog.bitnami.com/2024/10/bitnami-helm-charts-moving-to-oci.html.
		"charts.bitnami.com:443": append([]string{"registry-1.docker.io:443"}, dockerHub...),
		// https://docs.github.com/en/actions/reference/runners/github-hosted-runners
		"ghcr.io:443": {"pkg-containers.githubusercontent.com:443"},
		// https://access.redhat.com/articles/7084334, read 2026-12-24.
		"quay.io:443": {"cdn.quay.io:443", "cdn01.quay.io:443", "cdn02.quay.io:443", "cdn03.quay.io:443", "cdn04.quay.io:443", "cdn05.quay.io:443", "cdn06.quay.io:443"},
	}
)

// reached are the hosts that the charts come from, with those that a known
// registry sends the download to.
func (f foundKubernetes) reached() []string {
	var all []string
	hosts := f.hosts
	if f.helmfile {
		from, _, _ := strings.Cut(helmfile.Image, "/")
		hosts = append([]string{from + ":443"}, hosts...)
	}
	for _, host := range hosts {
		for _, each := range append([]string{host}, sentTo[host]...) {
			if !slices.Contains(all, each) {
				all = append(all, each)
			}
		}
	}
	return all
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
		text += indent + d.name + " " + d.line() + "\n"
	}
	lines := []recipeLine{{clusterLines, strings.ReplaceAll(text, "$", "$$")}}
	if host == gitlabHost && f.helmfile {
		lines = append(lines, recipeLine{clusterImage, helmfile.Image})
	}
	if host == githubHost && len(f.reached()) > 0 {
		lines = append(lines, recipeLine{clusterHost, "tuf-repo-cdn.sigstore.dev:443\n            " + strings.Join(f.reached(), "\n            ")})
	}
	return lines
}

const clusterGuide = cli.Documentation + "/infrastructure#say-what-a-kubernetes-change-asks-for"

// clustersKey is the key of costroid.yml that states where deployments run.
const clustersKey = "kubernetes"

// What is left on GitLab and on Azure Pipelines beside the deployments.
const (
	gitlabClusterNeeds = " Set COSTROID_GITLAB_TOKEN as a CI/CD variable with the environment scope costroid-report, and clear Protect variable, which GitLab's form selects. " + cli.Documentation + "/recipes#give-the-report-a-token says which token. The job reads no other credential and reaches no cluster. Merge requests need no label."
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
	const compare = " Compare the commands in DEPLOYMENTS with how you deploy: a values file or a setting that is missing there changes the count."
	said := "This repository holds Kubernetes manifests and no Terraform to plan, so the " + job + " says how much more or less CPU and memory a " + change + " asks the cluster for. It reads " + joinNames(names) + "." + compare + left
	switch {
	case f.besidePlan:
		said = "The Kubernetes job reads " + joinNames(names) + ". It holds no secret and reaches no cluster, so it works before you set any." + compare
	case len(f.unpriced) > 0:
		said = strings.Replace(said, " and no Terraform to plan, so", " too, so", 1)
		said = "The Terraform in " + listedDirectories(f.unpriced) + " names no cloud that Costroid prices, so the " + job + " does not plan it. " + said
	}
	if f.left > 0 {
		them := "them"
		if f.left == 1 {
			them = "it"
		}
		said += fmt.Sprintf(" init found %d more and left %s out, since a comment names %d.", f.left, them, focusfile.MaxDeployments)
	}
	var newest []string
	for _, d := range f.deployments {
		if d.newest {
			newest = append(newest, d.name)
		}
	}
	switch len(newest) {
	case 0:
	case 1:
		said += " You deploy the chart of " + newest[0] + " at a version that a variable holds. Its line names none, so it prints the newest one: write the version there."
	default:
		said += " You deploy the charts of " + joinNames(newest) + " at versions that variables hold. Their lines name none, so they print the newest ones: write the versions there."
	}
	if len(f.hosts) > 0 {
		said += " Charts come from " + joinNames(f.hosts) + "."
		if host == githubHost && slices.ContainsFunc(f.hosts, func(host string) bool { return sentTo[host] == nil }) {
			said += " A host that sends the download elsewhere needs that one in allowed-endpoints too."
		}
	}
	if len(f.skipped) > 0 {
		said += " The charts of " + joinNames(f.skipped) + " take a sign-in, which the job does not have, so --skip leaves them out."
	}
	if f.oidc {
		said += " It signs in to no cloud, so --auth oidc has nothing to change."
	}
	return said + " " + clusterGuide + " says how to read the comment."
}

// firstClusterComment is what the first comment of the workflow says.
const firstClusterComment = "The first comment says what the change asks for. " + costOfClusters

const costOfClusters = "For what the pods cost, uncomment " + clustersKey + " in " + configFile + " and state the region and a node of each cluster. The job reads the branch's own file, so the next comment shows it."

// clustersToo is the note for a repository that holds manifests beside what the
// file init wrote prices.
const clustersToo = "This repository holds Kubernetes manifests too, and what init wrote does not read them. To have the same comment say what a change asks of the cluster, add a job as " + clusterGuide + " shows."
