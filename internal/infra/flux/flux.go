// Package flux prints the manifests that Flux deploys from a directory of a
// repository. It follows the Kustomizations and the HelmReleases found there,
// and reaches no cluster: kubectl builds the overlays and helm the charts.
package flux

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/manifests"
)

// Options say what to print.
type Options struct {
	// Root is the directory of the repository, and Cluster the path in it that
	// Flux syncs a cluster from, with slashes.
	Root, Cluster string
	// Skip names the HelmReleases and the Kustomizations to leave out, each as a
	// name or as namespace/name.
	Skip []string
	// Run runs kubectl and helm.
	Run Runner
	// Note takes what a reader has to know of the output, a line at a time.
	Note func(string)
}

// Runner runs a program in a directory and gives what it prints. Its error holds
// what the program says is wrong.
type Runner func(ctx context.Context, directory, program string, args ...string) ([]byte, error)

const (
	kustomizeGroup = "kustomize.toolkit.fluxcd.io"
	helmGroup      = "helm.toolkit.fluxcd.io"
	sourceGroup    = "source.toolkit.fluxcd.io"
	fluxDomain     = ".toolkit.fluxcd.io"

	kindKustomization = "Kustomization"
	kindRelease       = "HelmRelease"
	kindGit           = "GitRepository"
	kindHelm          = "HelmRepository"
	kindOCI           = "OCIRepository"
	kindChart         = "HelmChart"
	kindConfigMap     = "ConfigMap"
	kindSecret        = "Secret"
)

// key names an object of a cluster: of the one that the repository's directory
// stands for where cluster is empty, or of another that this one deploys to.
type key struct{ kind, namespace, name, cluster string }

// beside is the key of an object that this one names, in its own namespace.
func (k key) beside(kind, name string) key { return key{kind, k.namespace, name, k.cluster} }

// release and source are the object as one that takes values, and as one that
// holds them.
func (k key) release() focusfile.WorkloadName {
	return focusfile.WorkloadName{Kind: k.kind, Namespace: InCluster(k.cluster, k.namespace), Name: k.name}
}

func (k key) source() focusfile.ValueSource {
	return focusfile.ValueSource{Type: focusfile.SourceObject, Kind: k.kind, Namespace: InCluster(k.cluster, k.namespace), Name: k.name}
}

func (k key) String() string {
	name := k.name
	if in := InCluster(k.cluster, k.namespace); in != "" {
		name = in + "/" + name
	}
	return cli.OneLine(k.kind + " " + name)
}

// object is one manifest, as text and as the parts that every manifest has.
type object struct {
	text string
	// cluster is that of its key, and without are the sources of values that the
	// repository does not tell and that the object may rest on.
	cluster string
	without []focusfile.ValueSource

	APIVersion string    `yaml:"apiVersion"`
	Kind       string    `yaml:"kind"`
	SOPS       yaml.Node `yaml:"sops"`
	Metadata   struct {
		Name        string            `yaml:"name"`
		Namespace   string            `yaml:"namespace"`
		Annotations map[string]string `yaml:"annotations"`
		Labels      map[string]string `yaml:"labels"`
	} `yaml:"metadata"`
}

func (o object) key() key { return key{o.Kind, o.Metadata.Namespace, o.Metadata.Name, o.cluster} }

func (o object) group() string {
	group, _, _ := strings.Cut(o.APIVersion, "/")
	return group
}

// encrypted says that SOPS keeps the object, so its values are not the ones that
// the cluster holds.
func (o object) encrypted() bool { return !o.SOPS.IsZero() }

// into reads the object's fields. The library's error can repeat a value of the
// manifest, so it is not passed on.
func (o object) into(fields any) error {
	if yaml.Unmarshal([]byte(o.text), fields) != nil {
		return fmt.Errorf("%s is not in the form of its kind", o.key())
	}
	return nil
}

// separator is the line between two documents.
var separator = regexp.MustCompile(`(?m)^---[ \t]*(?:#.*)?\r?$`)

// objects reads the documents that kubectl or helm printed. The annotation
// manifests.NotReadAnnotation is Costroid's own word, so one that the repository
// wrote is emptied, and an object of manifests.OwnVersion is dropped.
func objects(printed []byte) ([]object, error) {
	var all []object
	for _, text := range separator.Split(string(printed), -1) {
		var of object
		if err := yaml.Unmarshal([]byte(text), &of); err != nil {
			return nil, errors.New("it printed what is no YAML")
		}
		if of.Kind != "" && of.APIVersion != manifests.OwnVersion {
			of.text = strings.Trim(text, "\r\n") + "\n"
			if of.Metadata.Annotations[manifests.NotReadAnnotation] != "" {
				if err := of.annotate(manifests.NotReadAnnotation, ""); err != nil {
					return nil, err
				}
			}
			all = append(all, of)
		}
	}
	return all, nil
}

// reader gathers what a cluster holds, as far as the repository tells.
type reader struct {
	Options
	// temporary is a directory that only this user can read, gone at the end.
	temporary string
	made      int
	known     map[key]object
	// own are the addresses of the repository itself, as Flux and git name it, and
	// synced is what the cluster syncs of it, nil where nothing says.
	own    []string
	synced *revision
	// artifacts are the directories of what an ArtifactGenerator makes.
	artifacts map[key]string
	seen      map[key]bool
	// clusters are the others that this one deploys to, each by the name that it
	// has here.
	clusters map[string]key
	// matched are the words of Skip that name an object.
	matched map[string]bool

	kustomizations []kustomization
	releases       []helmRelease
	printed        []object
	noted          map[string]bool
}

// maxBuilt ends the reading of Kustomizations that make one another without end,
// each with another name. The error states the number.
const maxBuilt = 2000

// Print writes the manifests that Flux deploys from the directory. It leaves out
// Secrets, definitions of kinds and Flux's own objects. An object of Flux stands
// in the output where a part of the repository that it deploys could not be
// read, with a digest of that part, so that a change to it shows. What a release
// prints that was rendered without some of its values says so in the annotation
// manifests.NotReadAnnotation.
func Print(ctx context.Context, options Options, out io.Writer) error {
	temporary, err := os.MkdirTemp("", "costroid-flux-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temporary)
	if temporary, err = filepath.EvalSymlinks(temporary); err != nil {
		return err
	}
	if options.Root, err = filepath.EvalSymlinks(options.Root); err != nil {
		return err
	}
	r := &reader{Options: options, temporary: temporary, known: map[key]object{}, seen: map[key]bool{}, artifacts: map[key]string{}, clusters: map[string]key{}, matched: map[string]bool{}, noted: map[string]bool{}}
	if remote := originOf(options.Root); remote != "" {
		r.own = append(r.own, remote)
	}
	if err := r.start(ctx); err != nil {
		return err
	}
	for built := 0; len(r.kustomizations)+len(r.releases) > 0; built++ {
		if built == maxBuilt {
			return errors.New(r.Cluster + " holds more than 2000 Kustomizations")
		}
		if len(r.kustomizations) > 0 {
			err = r.kustomize(ctx, r.next())
		} else {
			err = r.release(ctx)
		}
		if err != nil {
			return err
		}
	}
	for _, word := range r.Skip {
		if !r.matched[word] {
			r.say("--skip names %s, and no HelmRelease or Kustomization has that name", word)
		}
	}
	for _, of := range r.printed {
		if _, err := io.WriteString(out, "---\n"+of.text); err != nil {
			return err
		}
	}
	return nil
}

// start reads the directory of the cluster. Where it holds the Kustomization
// that syncs the directory itself, as flux bootstrap writes one, that one's
// variables and patches apply to it.
func (r *reader) start(ctx context.Context) error {
	first := kustomization{}
	first.Spec.Path = r.Cluster
	first.Metadata.Name = r.Cluster
	found, err := r.build(ctx, first, r.Root)
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return fmt.Errorf("%s holds no manifests", r.Cluster)
	}
	for _, of := range found {
		if of.Kind != kindKustomization || of.group() != kustomizeGroup {
			continue
		}
		own := kustomization{of: of}
		if err := of.into(&own); err != nil {
			return err
		}
		if own.Spec.Source.Kind != kindGit && own.Spec.Source.Kind != kindOCI || path.Clean("/"+own.Spec.Path) != path.Clean("/"+r.Cluster) {
			continue
		}
		r.seen[of.key()] = true
		for _, source := range found {
			if source.key() == own.source() {
				var git gitRepository
				if err := source.into(&git); err != nil {
					return err
				}
				r.own, r.synced = append(r.own, address(git.Spec.URL)), &git.Spec.Revision
			}
		}
		// Its variables can stand in the directory that it syncs.
		r.keep(found)
		return r.kustomize(ctx, own)
	}
	return r.take(found, "", "")
}

// keep remembers the objects that others name.
func (r *reader) keep(found []object) {
	for _, of := range found {
		r.known[of.key()] = of
	}
}

// take sorts what was built for a cluster into what is to be built next and what
// is printed. An object with no namespace is in the one that is given.
func (r *reader) take(found []object, cluster, namespace string) error {
	for n := range found {
		found[n].cluster = cluster
		if namespace != "" && found[n].Metadata.Namespace == "" && !slices.Contains(clusterWide, found[n].Kind) {
			if err := found[n].move(namespace); err != nil {
				return err
			}
		}
	}
	r.keep(found)
	for _, of := range found {
		switch group := of.group(); {
		case group == kustomizeGroup && of.Kind == kindKustomization, group == helmGroup && of.Kind == kindRelease:
			if r.seen[of.key()] {
				continue
			}
			r.seen[of.key()] = true
			if r.skipped(of) {
				r.leave(of, "--skip names it", of.text)
				continue
			}
			if of.encrypted() {
				r.leave(of, "it is encrypted", of.text)
				continue
			}
			if of.Kind == kindRelease {
				release := helmRelease{of: of}
				if err := of.into(&release); err != nil {
					return err
				}
				r.releases = append(r.releases, release)
				continue
			}
			next := kustomization{of: of}
			if err := of.into(&next); err != nil {
				return err
			}
			r.kustomizations = append(r.kustomizations, next)
		case group == "fluxcd.controlplane.io" && of.Kind == "ResourceSet":
			r.leave(of, "it is a template of Flux Operator", of.text)
		case strings.HasSuffix(group, fluxDomain), group == extensionGroup, of.Kind == kindSecret && of.APIVersion == "v1", of.Kind == "CustomResourceDefinition":
		default:
			if cluster != "" && !slices.Contains(clusterWide, of.Kind) {
				if err := of.move(InCluster(cluster, of.Metadata.Namespace)); err != nil {
					return err
				}
			}
			r.printed = append(r.printed, of)
		}
	}
	return nil
}

// clusterWide are the kinds that this reading uses and that take no namespace.
var clusterWide = []string{
	"APIService", "ClusterRole", "ClusterRoleBinding", "CSIDriver", "CustomResourceDefinition", "GatewayClass", "IngressClass", "IngressClassParams",
	"MutatingWebhookConfiguration", "Namespace", "PersistentVolume", "PriorityClass", "RuntimeClass", "StorageClass", "ValidatingWebhookConfiguration",
}

// move puts an object that names no namespace in one.
func (o *object) move(namespace string) error {
	return o.edit(func(of *yaml.Node) {
		if metadata := fieldOf(of, "metadata"); metadata != nil && metadata.Kind == yaml.MappingNode {
			state(metadata, "namespace", word(namespace))
			o.Metadata.Namespace = namespace
		}
	})
}

// annotate gives an object one more annotation.
func (o *object) annotate(name, value string) error {
	return o.edit(func(of *yaml.Node) {
		for _, part := range []string{"metadata", "annotations"} {
			held := fieldOf(of, part)
			switch {
			case held == nil || held.Kind == yaml.ScalarNode:
				state(of, part, &yaml.Node{Kind: yaml.MappingNode})
			case held.Kind == yaml.AliasNode:
				// The fields it stands for stay, and its anchor keeps its own.
				state(of, part, &yaml.Node{Kind: yaml.MappingNode, Content: slices.Clone(held.Alias.Content)})
			}
			of = fieldOf(of, part)
		}
		state(of, name, word(value))
	})
}

// edit changes the text of an object by its fields.
func (o *object) edit(change func(*yaml.Node)) error {
	var document yaml.Node
	if yaml.Unmarshal([]byte(o.text), &document) != nil || len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("%s is not in the form of its kind", o.key())
	}
	change(document.Content[0])
	text, err := yaml.Marshal(&document)
	if err == nil {
		o.text = string(text)
	}
	return err
}

func word(text string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: text}
}

// state gives a key of a mapping a value, in the place of the one it has.
func state(mapping *yaml.Node, name string, value *yaml.Node) {
	if held := fieldOf(mapping, name); held != nil {
		*held = *value
		return
	}
	mapping.Content = append(mapping.Content, word(name), value)
}

// fieldOf is the value of a key of a mapping, nil where it has none.
func fieldOf(mapping *yaml.Node, name string) *yaml.Node {
	if mapping.Kind != yaml.MappingNode {
		return nil
	}
	for n := 0; n+1 < len(mapping.Content); n += 2 {
		if mapping.Content[n].Value == name {
			return mapping.Content[n+1]
		}
	}
	return nil
}

// skipped says that a word of Skip names the object, and remembers the word.
func (r *reader) skipped(of object) bool {
	found := false
	for _, word := range r.Skip {
		if word == of.Metadata.Name || word == of.Metadata.Namespace+"/"+of.Metadata.Name {
			found, r.matched[word] = true, true
		}
	}
	return found
}

// say notes a line once.
func (r *reader) say(format string, args ...any) {
	line := cli.OneLine(fmt.Sprintf(format, args...))
	if !r.noted[line] {
		r.noted[line] = true
		r.Note(line)
	}
}

// file writes a file of a directory of its own, and gives that directory.
func (r *reader) file(name string, data []byte) (string, error) {
	directory, err := r.directory()
	if err != nil {
		return "", err
	}
	return directory, os.WriteFile(filepath.Join(directory, name), data, 0o600)
}

// directory makes an empty directory.
func (r *reader) directory() (string, error) {
	r.made++
	directory := filepath.Join(r.temporary, fmt.Sprint(r.made))
	return directory, os.Mkdir(directory, 0o700)
}

// within is the path in the repository that a field of Flux names, empty for one
// outside it.
func within(name string) string {
	name = path.Clean("./" + name)
	if name == ".." || strings.HasPrefix(name, "../") {
		return ""
	}
	return name
}

// gitRepository is the part of a source that names a repository.
type gitRepository struct {
	Spec struct {
		URL      string   `yaml:"url"`
		Revision revision `yaml:"ref"`
	} `yaml:"spec"`
}

// revision is what a source takes of a repository.
type revision struct {
	Branch string `yaml:"branch"`
	Tag    string `yaml:"tag"`
	Semver string `yaml:"semver"`
	Name   string `yaml:"name"`
	Commit string `yaml:"commit"`
}

// address is the path of a repository on its host: a cluster and a job reach
// one by different schemes and names.
func address(url string) string {
	if _, after, found := strings.Cut(url, "://"); found {
		_, url, _ = strings.Cut(after, "/")
	} else if _, after, found := strings.Cut(url, ":"); found {
		url = after
	}
	return strings.ToLower(strings.TrimSuffix(strings.Trim(url, "/"), ".git"))
}

// originOf is the address of the remote that a clone, or a worktree of one, came
// from, and empty where git's own files do not say.
func originOf(root string) string {
	directory := filepath.Join(root, ".git")
	if text, err := os.ReadFile(directory); err == nil {
		at, _ := strings.CutPrefix(strings.TrimSpace(string(text)), "gitdir: ")
		if !filepath.IsAbs(at) {
			at = filepath.Join(root, at)
		}
		directory = at
		if common, err := os.ReadFile(filepath.Join(at, "commondir")); err == nil {
			directory = strings.TrimSpace(string(common))
			if !filepath.IsAbs(directory) {
				directory = filepath.Join(at, directory)
			}
		}
	}
	text, err := os.ReadFile(filepath.Join(directory, "config"))
	if err != nil {
		return ""
	}
	inOrigin := false
	for line := range bytes.Lines(text) {
		name, value, stated := strings.Cut(strings.TrimSpace(string(line)), "=")
		switch {
		case strings.HasPrefix(name, "["):
			inOrigin = name == `[remote "origin"]`
		case inOrigin && stated && strings.TrimSpace(name) == "url":
			return address(strings.TrimSpace(value))
		}
	}
	return ""
}

// ours says whether a source is this repository, and if not, what it is. One that
// the repository does not hold is taken for it: flux bootstrap and Flux Operator
// make that one.
func (r *reader) ours(source key) (bool, string) {
	const another = "which is not this repository"
	of, held := r.known[source]
	if source.kind == kindOCI && source.name == "flux-system" || !held && source.kind == kindGit {
		return true, ""
	}
	var git gitRepository
	if source.kind != kindGit || of.into(&git) != nil || !slices.Contains(r.own, address(git.Spec.URL)) {
		return false, another
	}
	// A tag, or a branch beside the one that the cluster syncs, does not move with
	// the change that is read here.
	takes := git.Spec.Revision
	if r.synced != nil && takes != *r.synced || r.synced == nil && takes != (revision{Branch: takes.Branch}) {
		return false, "which is another branch or tag of this repository"
	}
	return true, ""
}
