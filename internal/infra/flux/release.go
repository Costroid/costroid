package flux

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/manifests"
)

// helmRelease is a HelmRelease of Flux.
type helmRelease struct {
	of   object
	Spec struct {
		Name      string    `yaml:"releaseName"`
		Namespace string    `yaml:"targetNamespace"`
		Suspend   bool      `yaml:"suspend"`
		Elsewhere elsewhere `yaml:"kubeConfig"`
		Chart     struct {
			Kind string    `yaml:"kind"`
			Spec chartSpec `yaml:"spec"`
		} `yaml:"chart"`
		ChartRef   reference `yaml:"chartRef"`
		Values     yaml.Node `yaml:"values"`
		ValuesFrom []struct {
			Kind     string `yaml:"kind"`
			Name     string `yaml:"name"`
			Key      string `yaml:"valuesKey"`
			Target   string `yaml:"targetPath"`
			Optional bool   `yaml:"optional"`
			Literal  bool   `yaml:"literal"`
		} `yaml:"valuesFrom"`
		PostRenderers []struct {
			Kustomize map[string]yaml.Node `yaml:"kustomize"`
		} `yaml:"postRenderers"`
	} `yaml:"spec"`
}

// chartSpec is where a chart comes from: the fields of a HelmChart, or those of
// an OCIRepository.
type chartSpec struct {
	Chart         string    `yaml:"chart"`
	Version       string    `yaml:"version"`
	Source        reference `yaml:"sourceRef"`
	Files         []string  `yaml:"valuesFiles"`
	File          string    `yaml:"valuesFile"`
	IgnoreMissing bool      `yaml:"ignoreMissingValuesFiles"`

	URL      string `yaml:"url"`
	Type     string `yaml:"type"`
	Artifact struct {
		Tag    string `yaml:"tag"`
		Semver string `yaml:"semver"`
		Filter string `yaml:"semverFilter"`
		Digest string `yaml:"digest"`
	} `yaml:"ref"`
}

// chart is one that helm can render. directory is where the repository holds
// it, and the arguments name another one.
type chart struct {
	directory string
	arguments []string
	files     []string
	// ignore says that a values file that is not there is left out.
	ignore bool
}

func (h helmRelease) namespace() string {
	return cmp.Or(h.Spec.Namespace, h.of.Metadata.Namespace)
}

// maxReleaseName is the length of a release's name that Helm takes.
const maxReleaseName = 53

// name is that of the release in Helm, as Flux composes and shortens it.
func (h helmRelease) name() string {
	if h.Spec.Name != "" {
		return h.Spec.Name
	}
	name := h.of.Metadata.Name
	if h.Spec.Namespace != "" {
		name = h.Spec.Namespace + "-" + name
	}
	if len(name) <= maxReleaseName {
		return name
	}
	sum := sha256.Sum256([]byte(name))
	return name[:40] + "-" + hex.EncodeToString(sum[:])[:12]
}

// leave leaves out what an object of Flux deploys, and says so. text is all that
// the repository holds of it, so that a change to it shows.
func (r *reader) leave(of object, why, text string) {
	r.say("%s is left out: %s", of.key(), why)
	r.mark(of, text)
}

// mark prints an object of Flux with the digest of what was not read of it. The
// comparison names one that a change moves.
func (r *reader) mark(of object, text string) {
	sum := sha256.Sum256([]byte(text))
	r.printed = append(r.printed, object{text: fmt.Sprintf("apiVersion: %q\nkind: %s\nmetadata:\n  name: %q\n  namespace: %q\nspec:\n  notRead: %x\n",
		of.APIVersion, of.Kind, of.Metadata.Name, InCluster(of.cluster, of.Metadata.Namespace), sum)})
}

// atOnce bounds the charts that are fetched and rendered at one time.
const atOnce = 4

// release renders every HelmRelease that waits, and takes what they print.
func (r *reader) release(ctx context.Context) error {
	releases := r.releases
	r.releases = nil
	found, failed, clusters := make([][]object, len(releases)), make([]error, len(releases)), make([]string, len(releases))
	var running sync.WaitGroup
	room := make(chan struct{}, atOnce)
	for n, h := range releases {
		// What touches the reader is done here, one release after the other.
		run, err := r.prepare(h)
		if err != nil || run == nil {
			failed[n] = err
			continue
		}
		clusters[n] = r.clusterOf(h.of.key(), h.Spec.Elsewhere)
		running.Go(func() {
			room <- struct{}{}
			defer func() { <-room }()
			found[n], failed[n] = run(ctx)
		})
	}
	running.Wait()
	for n, err := range failed {
		if err != nil {
			failed[n] = fmt.Errorf("%s could not be rendered: %w", releases[n].of.key(), err)
		}
	}
	if err := errors.Join(failed...); err != nil {
		return err
	}
	for n, h := range releases {
		if err := r.take(found[n], clusters[n], h.namespace()); err != nil {
			return err
		}
	}
	return nil
}

// prepare finds the chart and the values of a release, and gives what renders
// it. It gives nothing for one that is left out.
func (r *reader) prepare(h helmRelease) (func(context.Context) ([]object, error), error) {
	from, why, source := r.chartOf(h)
	if why != "" {
		r.leave(h.of, why, h.of.text+source)
		return nil, nil
	}
	if h.Spec.Suspend {
		r.say("%s is suspended: Flux deploys no change to it until it is resumed", h.of.key())
	}
	values, unread, err := r.valuesOf(h)
	if err != nil {
		return nil, err
	}
	without := manifests.NotRead(h.of.key().release(), unread)
	for _, word := range slices.Concat([]string{h.name(), h.namespace()}, from.arguments[:min(1, len(from.arguments))]) {
		if strings.HasPrefix(word, "-") {
			return nil, fmt.Errorf("%q is no name", word)
		}
	}
	at, err := r.directory()
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context) ([]object, error) {
		arguments, err := r.fetch(ctx, at, from)
		if err != nil {
			return nil, err
		}
		arguments = slices.Concat([]string{"template", h.name()}, arguments, values)
		if h.namespace() != "" {
			arguments = append(arguments, "--namespace="+h.namespace())
		}
		printed, err := r.Run(ctx, at, "helm", arguments...)
		if err != nil {
			return nil, err
		}
		found, err := objects(printed)
		if err != nil {
			return nil, err
		}
		if found, err = r.render(ctx, at, h, found); err != nil || without == "" {
			return found, err
		}
		for n := range found {
			found[n].without = unread
			if err := found[n].annotate(manifests.NotReadAnnotation, without); err != nil {
				return nil, err
			}
		}
		return found, nil
	}, nil
}

// chartOf finds the chart of a release. why says what keeps it from being read,
// and text is what the repository holds of its source.
func (r *reader) chartOf(h helmRelease) (from chart, why, text string) {
	spec, by := h.Spec.Chart.Spec, h.of.key()
	kind := cmp.Or(h.Spec.Chart.Kind, kindChart)
	if h.Spec.ChartRef.Name != "" {
		named := h.Spec.ChartRef.by(by)
		of, held := r.known[named]
		if !held {
			return from, "its chart is " + named.String() + ", which this repository does not hold", ""
		}
		var fields struct {
			Spec chartSpec `yaml:"spec"`
		}
		if of.into(&fields) != nil {
			return from, named.String() + " is not in the form of its kind", of.text
		}
		spec, by, kind, text = fields.Spec, named, named.kind, of.text
	}
	switch kind {
	case kindOCI:
		from, why = artifact(spec)
		return from, why, text
	case kindChart:
	default:
		return from, "its chart is of the kind " + kind + ", which this command does not read", text
	}
	from.files, from.ignore = spec.Files, spec.IgnoreMissing
	if spec.File != "" {
		from.files = append(slices.Clone(from.files), spec.File)
	}
	source := spec.Source.by(by)
	of, held := r.known[source]
	text += of.text
	switch {
	case source.kind == kindGit || source.kind == kindOCI && source.name == "flux-system":
		if ours, why := r.ours(source); !ours {
			return from, "its chart is of " + source.String() + ", " + why, text
		}
		if from.directory = within(spec.Chart); from.directory == "" {
			return from, "its chart is outside the repository", text
		}
		return from, "", text
	case source.kind != kindHelm:
		return from, "its chart is of " + source.String() + ", which this command does not read", text
	case !held:
		return from, "its chart is of " + source.String() + ", which this repository does not hold", text
	}
	var repository struct {
		Spec chartSpec `yaml:"spec"`
	}
	if of.into(&repository) != nil {
		return from, source.String() + " is not in the form of its kind", text
	}
	url := strings.TrimSuffix(repository.Spec.URL, "/")
	if strings.HasPrefix(url, "oci://") {
		from.arguments = []string{url + "/" + spec.Chart}
	} else {
		from.arguments = []string{spec.Chart, "--repo=" + url}
	}
	if spec.Version != "" {
		from.arguments = append(from.arguments, "--version="+spec.Version)
	}
	return from, "", text
}

// artifact is a chart that an OCIRepository names.
func artifact(spec chartSpec) (chart, string) {
	ref := spec.Artifact
	switch {
	case ref.Digest != "":
		return chart{arguments: []string{spec.URL + "@" + ref.Digest}}, ""
	case ref.Semver != "" && ref.Filter != "":
		return chart{}, "its OCIRepository chooses a version with semverFilter, which this command does not read"
	case ref.Semver != "" || ref.Tag != "":
		return chart{arguments: []string{spec.URL, "--version=" + cmp.Or(ref.Semver, ref.Tag)}}, ""
	}
	return chart{}, "its OCIRepository names no version, and Flux takes the tag latest"
}

// valuesOf writes the values of a release as files, and gives the arguments of
// helm that read them in Flux's order: the references, the release's own, and
// then those with a path of their own. unread are the sources that could not be
// read.
func (r *reader) valuesOf(h helmRelease) (arguments []string, unread []focusfile.ValueSource, err error) {
	var files, paths []string
	unread = slices.Clone(h.of.without)
	add := func(data []byte) error {
		directory, err := r.file("values.yaml", data)
		files = append(files, "--values="+filepath.Join(directory, "values.yaml"))
		return err
	}
	hidden := ""
	for _, from := range h.Spec.ValuesFrom {
		source := h.of.key().beside(from.Kind, from.Name)
		of, held := r.known[source]
		if !held {
			r.say("%s takes values from %s, which this repository does not hold: it is rendered without them", h.of.key(), source)
			hidden += r.sealed(source)
			unread = append(unread, source.source())
			continue
		}
		data, encrypted, err := of.data()
		if err != nil {
			return nil, nil, err
		}
		unread = append(unread, of.without...)
		name := cmp.Or(from.Key, "values.yaml")
		value, stated := data[name]
		if text, closed := encrypted[name]; closed {
			r.say("%s takes values from %s, which is encrypted: it is rendered without them", h.of.key(), source)
			hidden += text
			unread = append(unread, source.source())
			continue
		}
		if !stated {
			if from.Optional {
				continue
			}
			return nil, nil, fmt.Errorf("%s has no key %s", source, name)
		}
		if from.Target == "" {
			if err := add([]byte(value)); err != nil {
				return nil, nil, err
			}
			continue
		}
		paths = append(paths, atPath(from.Target, value, from.Literal))
	}
	if hidden != "" {
		r.mark(h.of, hidden)
		if without := manifests.NotRead(h.of.key().release(), unread); without != "" {
			if err := r.printed[len(r.printed)-1].annotate(manifests.NotReadAnnotation, without); err != nil {
				return nil, nil, err
			}
		}
	}
	if !h.Spec.Values.IsZero() {
		text, err := yaml.Marshal(&h.Spec.Values)
		if err != nil {
			return nil, nil, err
		}
		if err := add(text); err != nil {
			return nil, nil, err
		}
	}
	return append(files, paths...), unread, nil
}

// literally escapes what helm's --set reads as its own signs.
var literally = strings.NewReplacer(`\`, `\\`, `,`, `\,`, `[`, `\[`, `]`, `\]`, `{`, `\{`, `}`, `\}`)

// atPath is the argument of helm that sets one value, as Flux reads it: a value
// in quotes is a text.
func atPath(target, value string, literal bool) string {
	quoted := len(value) > 1 && (strings.HasPrefix(value, `"`) && strings.HasSuffix(value, `"`) || strings.HasPrefix(value, `'`) && strings.HasSuffix(value, `'`))
	switch {
	case literal:
		return "--set-string=" + target + "=" + literally.Replace(value)
	case quoted:
		return "--set-string=" + target + "=" + strings.Trim(value, `'"`)
	}
	return "--set=" + target + "=" + value
}

// fetch gives the arguments of helm that name the chart. One whose values files
// replace its own, or that lacks a dependency, is copied first.
func (r *reader) fetch(ctx context.Context, at string, from chart) ([]string, error) {
	if from.directory == "" {
		if len(from.files) == 0 {
			return from.arguments, nil
		}
		into := filepath.Join(at, "chart")
		if _, err := r.Run(ctx, at, "helm", slices.Concat([]string{"pull"}, from.arguments, []string{"--untar", "--untardir=" + into})...); err != nil {
			return nil, err
		}
		pulled, err := os.ReadDir(into)
		if err != nil {
			return nil, err
		}
		for _, entry := range pulled {
			if directory := filepath.Join(into, entry.Name()); entry.IsDir() {
				return []string{directory}, from.replaceValues(directory, directory)
			}
		}
		return nil, errors.New("helm pulled no chart")
	}
	directory := filepath.Join(r.Root, filepath.FromSlash(from.directory))
	fetches, err := lacksDependency(directory)
	if err != nil || !fetches && len(from.files) == 0 {
		return []string{directory}, err
	}
	copied := filepath.Join(at, "repository")
	if err := r.copyChart(copied, from.directory, map[string]bool{}); err != nil {
		return nil, err
	}
	directory = filepath.Join(copied, filepath.FromSlash(from.directory))
	if fetches {
		if _, err := r.Run(ctx, at, "helm", "dependency", "update", directory); err != nil {
			return nil, err
		}
	}
	if len(from.files) == 0 {
		return []string{directory}, nil
	}
	return []string{directory}, from.replaceValues(directory, r.Root)
}

// chartFile is the part of a Chart.yaml that says what a chart is made of.
type chartFile struct {
	Dependencies []dependency `yaml:"dependencies"`
}

type dependency struct {
	Name       string `yaml:"name"`
	Repository string `yaml:"repository"`
}

func readChart(directory string) (chartFile, error) {
	var file chartFile
	text, err := os.ReadFile(filepath.Join(directory, "Chart.yaml"))
	if err != nil {
		return file, errors.New("its chart has no Chart.yaml in the repository")
	}
	if yaml.Unmarshal(text, &file) != nil {
		return file, errors.New("the Chart.yaml of its chart is not in its form")
	}
	return file, nil
}

// lacksDependency says that the repository keeps no copy of a chart's
// dependency.
func lacksDependency(directory string) (bool, error) {
	file, err := readChart(directory)
	return slices.ContainsFunc(file.Dependencies, func(on dependency) bool {
		kept, _ := filepath.Glob(filepath.Join(directory, "charts", on.Name+"*"))
		return len(kept) == 0
	}), err
}

// copyChart copies a chart of the repository, and those that it names by their
// place beside it, each to the same place in the copy.
func (r *reader) copyChart(into, directory string, copied map[string]bool) error {
	if copied[directory] || directory == "" {
		return nil
	}
	copied[directory] = true
	from := filepath.Join(r.Root, filepath.FromSlash(directory))
	if err := copyFiles(filepath.Join(into, filepath.FromSlash(directory)), from); err != nil {
		return fmt.Errorf("its chart could not be copied: %w", err)
	}
	file, err := readChart(from)
	if err != nil {
		return err
	}
	for _, on := range file.Dependencies {
		if beside, found := strings.CutPrefix(on.Repository, "file://"); found && !path.IsAbs(beside) {
			if err := r.copyChart(into, within(path.Join(directory, beside)), copied); err != nil {
				return err
			}
		}
	}
	return nil
}

// copyFiles copies a directory and none of the links in it: Flux takes none, and
// what is written into the copy could follow one out of it.
func copyFiles(into, from string) error {
	return filepath.WalkDir(from, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(from, file)
		if err != nil {
			return err
		}
		switch {
		case entry.IsDir():
			return os.MkdirAll(filepath.Join(into, name), 0o700)
		case !entry.Type().IsRegular():
			return nil
		}
		text, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(into, name), text, 0o600)
	})
}

// replaceValues writes the values files over the chart's own values, since Flux
// packs the chart with them in its place. root is where their paths start.
func (c chart) replaceValues(directory, root string) error {
	values := map[string]any{}
	for _, name := range c.files {
		file := within(name)
		if file == "" {
			return fmt.Errorf("its values file %s is outside its source", name)
		}
		text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if errors.Is(err, os.ErrNotExist) && c.ignore {
			continue
		}
		if err != nil {
			return fmt.Errorf("its values file %s is not there", name)
		}
		var more map[string]any
		if yaml.Unmarshal(text, &more) != nil {
			return fmt.Errorf("its values file %s is no YAML", name)
		}
		merge(values, more)
	}
	text, err := yaml.Marshal(values)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(directory, "values.yaml"), text, 0o600)
}

// merge puts values over others, as Helm merges files.
func merge(values, more map[string]any) {
	for name, value := range more {
		if inner, nested := value.(map[string]any); nested {
			if held, both := values[name].(map[string]any); both {
				merge(held, inner)
				continue
			}
		}
		values[name] = value
	}
}

// chartName is a line that helm writes in front of a document. Kustomize reads
// none of them.
var chartName = regexp.MustCompile(`(?m)^# Source: .*\n`)

// render applies the patches of the release's own post renderers.
func (r *reader) render(ctx context.Context, at string, h helmRelease, found []object) ([]object, error) {
	for n, renderer := range h.Spec.PostRenderers {
		overlay := map[string]any{"apiVersion": "kustomize.config.k8s.io/v1beta1", "kind": "Kustomization", "resources": []string{"rendered.yaml"}}
		patches := false
		for _, name := range []string{"patches", "patchesStrategicMerge", "patchesJson6902"} {
			if list := renderer.Kustomize[name]; len(list.Content) > 0 {
				overlay[name], patches = &list, true
			}
		}
		// The images move no count and no size.
		if !patches {
			continue
		}
		directory := filepath.Join(at, fmt.Sprintf("patched-%d", n))
		if err := os.Mkdir(directory, 0o700); err != nil {
			return nil, err
		}
		text := ""
		for _, of := range found {
			text += "---\n" + chartName.ReplaceAllString(of.text, "")
		}
		if err := os.WriteFile(filepath.Join(directory, "rendered.yaml"), []byte(text), 0o600); err != nil {
			return nil, err
		}
		var err error
		if found, err = r.overlay(ctx, directory, overlay); err != nil {
			return nil, err
		}
	}
	return found, nil
}
