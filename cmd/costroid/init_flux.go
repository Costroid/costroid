package main

import (
	"bytes"
	"cmp"
	"errors"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// fluxCommand is what prints the manifests of a cluster that Flux syncs.
const fluxCommand = "costroid infra flux "

// fluxObject is the part of an object of Flux that init reads.
type fluxObject struct {
	APIVersion string `yaml:"apiVersion"`
	Kind       string `yaml:"kind"`
	Metadata   struct {
		Name string `yaml:"name"`
	} `yaml:"metadata"`
	Spec struct {
		Path   string        `yaml:"path"`
		Source fluxReference `yaml:"sourceRef"`
		Chart  struct {
			Spec fluxChart `yaml:"spec"`
		} `yaml:"chart"`
		ChartRef fluxReference `yaml:"chartRef"`

		fluxSource `yaml:",inline"`
		// Sync is what a FluxInstance of Flux Operator syncs. The operator's own
		// chart takes one among its values.
		Sync   syncedPath `yaml:"sync"`
		Values struct {
			Instance struct {
				Sync syncedPath `yaml:"sync"`
			} `yaml:"instance"`
		} `yaml:"values"`
	} `yaml:"spec"`
}

type syncedPath struct {
	Path string `yaml:"path"`
}

type fluxReference struct {
	Kind string `yaml:"kind"`
	Name string `yaml:"name"`
}

type fluxChart struct {
	Chart      yaml.Node     `yaml:"chart"`
	Source     fluxReference `yaml:"sourceRef"`
	fluxSource `yaml:",inline"`
}

// fluxSource is where a source fetches from, and what it signs in with.
type fluxSource struct {
	URL         string        `yaml:"url"`
	Provider    string        `yaml:"provider"`
	Secret      fluxReference `yaml:"secretRef"`
	Certificate fluxReference `yaml:"certSecretRef"`
}

// signsIn says that the cluster fetches from the source with a credential.
func (s fluxSource) signsIn() bool {
	return s.Secret.Name+s.Certificate.Name != "" || !slices.Contains([]string{"", "generic"}, s.Provider)
}

// host is the one that the source fetches from, and empty where a variable names
// it.
func (s fluxSource) host() string {
	from, err := url.Parse(s.URL)
	if err != nil || !slices.Contains([]string{"https", "http", "oci"}, from.Scheme) || from.Host == "" || !plainWord.MatchString(s.URL) {
		return ""
	}
	return withPort(from)
}

// foundFlux are the clusters that Flux syncs from a repository.
type foundFlux struct {
	clusters []string
	// skip are the releases whose chart takes a sign-in, and hosts those that the
	// others' charts come from.
	skip, hosts []string
	// charts are the directories of the repository that a release renders.
	charts map[string]bool
}

// readFlux reads the files that hold objects of Flux. overlays are the files of
// Kustomize, by their directory, and root is the directory of the repository.
func readFlux(root string, files map[string][]byte, overlays map[string][]byte) foundFlux {
	found := foundFlux{charts: map[string]bool{}}
	var releases []fluxObject
	sources, syncs, holds := map[fluxReference]fluxSource{}, map[string]string{}, map[string]bool{}
	var instances, inReleases []string
	for _, file := range slices.Sorted(maps.Keys(files)) {
		decoder := yaml.NewDecoder(bytes.NewReader(files[file]))
		for {
			var of fluxObject
			// A field of another kind's object can hold what this type does not.
			if err := decoder.Decode(&of); err != nil && !isTypeError(err) {
				break
			}
			switch group, _, _ := strings.Cut(of.APIVersion, "/"); group + " " + of.Kind {
			case "kustomize.toolkit.fluxcd.io Kustomization":
				// flux bootstrap writes one that syncs the directory it stands in.
				holds[path.Dir(file)] = true
				if to := path.Clean("./" + of.Spec.Path); to == "." && of.Spec.Source.Name == "flux-system" || path.Dir(file) == to || strings.HasPrefix(file, to+"/") {
					instances = append(instances, to)
				} else {
					syncs[to] = file
				}
			case "fluxcd.controlplane.io FluxInstance":
				if to := of.Spec.Sync.directory(root); to != "" {
					instances = append(instances, to)
				}
			case "helm.toolkit.fluxcd.io HelmRelease":
				if to := of.Spec.Values.Instance.Sync.directory(root); to != "" {
					instances = append(instances, to)
				}
				releases = append(releases, of)
				inReleases = append(inReleases, path.Dir(file))
			case "source.toolkit.fluxcd.io HelmRepository", "source.toolkit.fluxcd.io OCIRepository":
				sources[fluxReference{of.Kind, of.Metadata.Name}] = of.Spec.fluxSource
			}
		}
	}
	found.clusters = instances
	if len(found.clusters) == 0 {
		// What another Kustomization syncs is no cluster of its own.
		built := buildsOn(slices.Collect(maps.Keys(syncs)), overlays)
		for directory := range holds {
			if !slices.ContainsFunc(built, func(to string) bool { return directory == to || strings.HasPrefix(directory+"/", to+"/") }) {
				found.clusters = append(found.clusters, clusterOf(directory))
			}
		}
	}
	if len(found.clusters) == 0 && len(releases) > 0 {
		if tops := topOverlays(overlays); len(tops) > 0 && !slices.ContainsFunc(inReleases, func(directory string) bool { return !builtBy(directory, overlays) }) {
			found.clusters = tops
		} else {
			found.clusters = []string{sharedDirectory(inReleases)}
		}
	}
	slices.Sort(found.clusters)
	var tops []string
	for _, directory := range slices.Compact(found.clusters) {
		if wordable(directory) && !strings.HasPrefix(directory, "../") && !slices.ContainsFunc(tops, func(top string) bool { return top == "." || strings.HasPrefix(directory, top+"/") }) {
			tops = append(tops, directory)
		}
	}
	found.clusters = tops

	reached := map[string]bool{}
	for _, of := range releases {
		from, source := of.Spec.Chart.Spec, of.Spec.ChartRef
		if source.Name == "" {
			source = from.Source
		}
		fetched := cmp.Or(sources[source], from.fluxSource)
		switch host := fetched.host(); {
		case fetched.signsIn():
			if plainWord.MatchString(of.Metadata.Name) && !slices.Contains(found.skip, of.Metadata.Name) {
				found.skip = append(found.skip, of.Metadata.Name)
			}
		case host != "":
			reached[host] = true
		case source.Kind == "GitRepository":
			found.charts[path.Clean("./"+from.Chart.Value)] = true
		}
	}
	found.hosts = slices.Sorted(maps.Keys(reached))
	slices.Sort(found.skip)
	return found
}

// directory is the one that is synced, and empty where the repository has none of
// that name.
func (s syncedPath) directory(root string) string {
	to := path.Clean("./" + s.Path)
	if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(to))); s.Path == "" || !filepath.IsLocal(to) || err != nil || !info.IsDir() {
		return ""
	}
	return to
}

func isTypeError(err error) bool {
	_, is := errors.AsType[*yaml.TypeError](err)
	return is
}

// buildsOn are the directories and those that they build on, one through the
// other.
func buildsOn(directories []string, overlays map[string][]byte) []string {
	all := slices.Clone(directories)
	for n := 0; n < len(all); n++ {
		for directory, text := range overlays {
			if directory != all[n] && !strings.HasPrefix(directory, all[n]+"/") {
				continue
			}
			for _, on := range readOverlay(text).directories(directory) {
				if !slices.Contains(all, on) {
					all = append(all, on)
				}
			}
		}
	}
	return all
}

// clusterOf is the directory of a cluster that holds this one, by the name that
// Flux's guides give the directory of all clusters.
func clusterOf(directory string) string {
	parts := strings.Split(directory, "/")
	for n, part := range parts[:len(parts)-1] {
		if part == "clusters" {
			return path.Join(parts[:n+2]...)
		}
	}
	return directory
}

// builtBy says that a file of Kustomize stands in the directory or above it.
func builtBy(directory string, overlays map[string][]byte) bool {
	for ; ; directory = path.Dir(directory) {
		if _, holds := overlays[directory]; holds {
			return true
		}
		if directory == "." {
			return false
		}
	}
}

// command prints the manifests of a cluster.
func (f foundFlux) command(cluster string) string {
	command := fluxCommand
	for _, name := range f.skip {
		command += "--skip " + name + " "
	}
	return command + cluster
}
