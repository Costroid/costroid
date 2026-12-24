package main

import (
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// helmfileCommand is what prints the manifests of an environment of a helmfile.
const helmfileCommand = "costroid infra helmfile"

var (
	// helmfileName is the name of a helmfile, and templated a part of one that is
	// filled in when helmfile runs.
	helmfileName = regexp.MustCompile(`^helmfile(?:[-._][A-Za-z0-9._-]+)?\.ya?ml(?:\.gotmpl)?$`)
	templated    = regexp.MustCompile(`\{\{[^\n]*?\}\}`)
	// documentLine is the line between two documents.
	documentLine = regexp.MustCompile(`(?m)^---[ \t]*$`)
)

// helmfileText is the part of a helmfile that init reads.
type helmfileText struct {
	Bases        []string             `yaml:"bases"`
	Helmfiles    []yaml.Node          `yaml:"helmfiles"`
	Environments map[string]yaml.Node `yaml:"environments"`
	Repositories []struct {
		Name     string `yaml:"name"`
		URL      string `yaml:"url"`
		Username string `yaml:"username"`
		Password string `yaml:"password"`
		CertFile string `yaml:"certFile"`
		Managed  string `yaml:"managed"`
	} `yaml:"repositories"`
	Releases []struct {
		Name  string `yaml:"name"`
		Chart string `yaml:"chart"`
	} `yaml:"releases"`
}

// foundHelmfiles are the helmfiles of a repository that no other one takes in.
type foundHelmfiles struct {
	deployments []rendered
	// skip are the releases whose chart takes a sign-in, and hosts those that the
	// others' charts come from.
	skip, hosts []string
	// charts are the directories that a release renders where the repository holds
	// them, as patterns.
	charts map[string]bool
}

// renders says that a release renders the directory.
func (f foundHelmfiles) renders(directory string) bool {
	for chart := range f.charts {
		if matched, err := path.Match(chart, directory); matched && err == nil {
			return true
		}
	}
	return false
}

// helmfileReader gathers what one helmfile and those that it takes in state.
type helmfileReader struct {
	root         string
	seen         map[string]bool
	environments map[string]bool
	// closed are the chart repositories that take a sign-in.
	closed, hosts map[string]bool
	releases      map[string]string
	charts        map[string]bool
}

// readHelmfiles reads the files that are named as helmfiles. A directory
// helmfile.d holds the parts of one.
func readHelmfiles(root string, files []string) foundHelmfiles {
	found := foundHelmfiles{charts: map[string]bool{}}
	parts := map[string][]string{}
	for _, file := range files {
		top := file
		if path.Base(path.Dir(file)) == "helmfile.d" {
			top = path.Dir(file)
		}
		parts[top] = append(parts[top], file)
	}
	read, takenIn := map[string]*helmfileReader{}, map[string]bool{}
	for _, top := range slices.Sorted(maps.Keys(parts)) {
		r := &helmfileReader{
			root: root, seen: map[string]bool{}, environments: map[string]bool{}, closed: map[string]bool{}, hosts: map[string]bool{},
			releases: map[string]string{}, charts: map[string]bool{},
		}
		for _, file := range parts[top] {
			r.read(file)
		}
		for file := range r.seen {
			if !slices.Contains(parts[top], file) {
				takenIn[file] = true
			}
		}
		read[top] = r
	}
	// One that holds no release is a part of another.
	tops := slices.DeleteFunc(slices.Sorted(maps.Keys(parts)), func(top string) bool {
		return len(read[top].releases) == 0 || !slices.ContainsFunc(parts[top], func(file string) bool { return !takenIn[file] })
	})
	hosts := map[string]bool{}
	for _, top := range tops {
		r := read[top]
		maps.Copy(found.charts, r.charts)
		maps.Copy(hosts, r.hosts)
		command := helmfileCommand
		if directory, name := path.Split(top); directory != "" || !slices.Contains([]string{"helmfile.yaml", "helmfile.yaml.gotmpl", "helmfile.d"}, name) {
			command += " --file " + top
		}
		var skip []string
		for name, chart := range r.releases {
			if repository, _, _ := strings.Cut(chart, "/"); r.closed[repository] && releaseName.MatchString(name) {
				skip = append(skip, name)
			}
		}
		slices.Sort(skip)
		for _, name := range skip {
			command += " --skip " + name
			if !slices.Contains(found.skip, name) {
				found.skip = append(found.skip, name)
			}
		}
		owner := ""
		if directory := path.Dir(top); len(tops) > 1 && directory != "." {
			owner = path.Base(directory)
		}
		environments := slices.DeleteFunc(slices.Sorted(maps.Keys(r.environments)), func(name string) bool { return name == "default" || !nameable(name) || !plainWord.MatchString(name) })
		for _, name := range environments {
			full := name
			if owner != "" {
				full = owner + "-" + name
			}
			found.deployments = append(found.deployments, rendered{name: full, command: command + " --environment " + name})
		}
		if len(environments) == 0 {
			if owner == "" {
				owner = "app"
			}
			found.deployments = append(found.deployments, rendered{name: owner, command: command})
		}
	}
	found.hosts = slices.Sorted(maps.Keys(hosts))
	return found
}

// read reads a helmfile, with the bases and the helmfiles that it names in the
// repository.
func (r *helmfileReader) read(file string) {
	if r.seen[file] || !wordable(file) || strings.HasPrefix(file, "../") {
		return
	}
	text, err := readStart(filepath.Join(r.root, filepath.FromSlash(file)))
	if err != nil {
		return
	}
	r.seen[file] = true
	at := path.Dir(file)
	for _, document := range documentLine.Split(string(text), -1) {
		var lines []string
		for line := range strings.Lines(document) {
			// A line that is an action alone, such as an if, is no YAML.
			if left := templated.ReplaceAllString(line, "templated"); strings.Trim(strings.ReplaceAll(left, "templated", ""), " \t\r\n") != "" || !strings.Contains(line, "{{") {
				lines = append(lines, left)
			}
		}
		var of helmfileText
		if yaml.Unmarshal([]byte(strings.Join(lines, "")), &of) != nil {
			continue
		}
		for name := range of.Environments {
			if name != "templated" {
				r.environments[name] = true
			}
		}
		for _, repository := range of.Repositories {
			if repository.Username+repository.Password+repository.CertFile+repository.Managed != "" {
				r.closed[repository.Name] = true
				continue
			}
			r.reach(repository.URL)
		}
		for _, release := range of.Releases {
			r.releases[release.Name] = release.Chart
			if strings.HasPrefix(release.Chart, "oci://") {
				r.reach(release.Chart)
			} else {
				r.charts[path.Join(at, strings.ReplaceAll(release.Chart, "templated", "*"))] = true
			}
		}
		for _, base := range of.Bases {
			r.read(path.Join(at, base))
		}
		for _, node := range of.Helmfiles {
			var stated struct {
				Path string `yaml:"path"`
			}
			if node.Decode(&stated.Path) != nil && node.Decode(&stated) != nil {
				continue
			}
			names, _ := filepath.Glob(filepath.Join(r.root, filepath.FromSlash(path.Join(at, stated.Path))))
			for _, name := range names {
				within, err := filepath.Rel(r.root, name)
				if err != nil {
					continue
				}
				if info, err := os.Stat(name); err == nil && info.IsDir() {
					inside, _ := filepath.Glob(filepath.Join(name, "*.y*ml*"))
					for _, each := range inside {
						r.read(path.Join(filepath.ToSlash(within), filepath.Base(each)))
					}
					continue
				}
				r.read(filepath.ToSlash(within))
			}
		}
	}
}

// reach adds the host of an address, which for a registry has no scheme.
func (r *helmfileReader) reach(address string) {
	if !strings.Contains(address, "://") {
		address = "oci://" + address
	}
	from, err := url.Parse(address)
	if err == nil && slices.Contains([]string{"https", "http", "oci"}, from.Scheme) && from.Host != "" && plainWord.MatchString(address) && !strings.Contains(address, "templated") {
		r.hosts[withPort(from)] = true
	}
}
