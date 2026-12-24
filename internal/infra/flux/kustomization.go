package flux

import (
	"cmp"
	"context"
	"encoding/base64"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/fluxcd/pkg/envsubst"
	"go.yaml.in/yaml/v3"
)

// kustomization is a Kustomization of Flux.
type kustomization struct {
	of       object
	Metadata struct {
		Name      string `yaml:"name"`
		Namespace string `yaml:"namespace"`
	} `yaml:"metadata"`
	Spec struct {
		Path      string    `yaml:"path"`
		Source    reference `yaml:"sourceRef"`
		Suspend   bool      `yaml:"suspend"`
		Namespace string    `yaml:"targetNamespace"`
		Prefix    string    `yaml:"namePrefix"`
		Suffix    string    `yaml:"nameSuffix"`
		// The lists go to Kustomize as they stand.
		Patches       yaml.Node `yaml:"patches"`
		Images        yaml.Node `yaml:"images"`
		PatchesMerge  yaml.Node `yaml:"patchesStrategicMerge"`
		PatchesJSON   yaml.Node `yaml:"patchesJson6902"`
		Components    []string  `yaml:"components"`
		IgnoreMissing bool      `yaml:"ignoreMissingComponents"`
		PostBuild     struct {
			Substitute map[string]string `yaml:"substitute"`
			Strategy   string            `yaml:"substituteStrategy"`
			From       []struct {
				Kind     string `yaml:"kind"`
				Name     string `yaml:"name"`
				Optional bool   `yaml:"optional"`
			} `yaml:"substituteFrom"`
		} `yaml:"postBuild"`
	} `yaml:"spec"`
}

// reference names an object, in the namespace of the one that names it where it
// states none.
type reference struct {
	Kind      string `yaml:"kind"`
	Name      string `yaml:"name"`
	Namespace string `yaml:"namespace"`
}

func (r reference) in(namespace string) key {
	return key{r.Kind, cmp.Or(r.Namespace, namespace), r.Name}
}

func (k kustomization) source() key { return k.Spec.Source.in(k.Metadata.Namespace) }

func (k kustomization) key() key {
	return key{kindKustomization, k.Metadata.Namespace, k.Metadata.Name}
}

// next takes the Kustomization to build now: the first whose variables' sources
// have all been read. Where none has, a source is not in the repository.
func (r *reader) next() kustomization {
	n := max(0, slices.IndexFunc(r.kustomizations, func(k kustomization) bool {
		for _, from := range k.Spec.PostBuild.From {
			if _, held := r.known[key{from.Kind, k.Metadata.Namespace, from.Name}]; !held {
				return false
			}
		}
		return true
	}))
	k := r.kustomizations[n]
	r.kustomizations = slices.Delete(r.kustomizations, n, n+1)
	return k
}

// kustomize builds what a Kustomization deploys.
func (r *reader) kustomize(ctx context.Context, k kustomization) error {
	directory := within(k.Spec.Path)
	info, err := os.Stat(filepath.Join(r.Root, filepath.FromSlash(directory)))
	_, held := r.known[k.source()]
	there := directory != "" && err == nil && info.IsDir()
	if !r.ours(k.source()) || !held && !there {
		text := k.of.text
		if held {
			text += r.known[k.source()].text
		}
		r.leave(k.of, "it deploys "+k.source().String()+", which is not this repository", text)
		return nil
	}
	if !there {
		return fmt.Errorf("%s deploys %s, which is no directory of the repository", k.key(), k.Spec.Path)
	}
	if k.Spec.Suspend {
		r.say("%s is suspended: Flux deploys no change to it until it is resumed", k.key())
	}
	found, err := r.build(ctx, k)
	if err != nil {
		return err
	}
	if found, err = r.substitute(k, found); err != nil {
		return err
	}
	return r.take(found, "")
}

// kustomizeFiles are the names that Kustomize gives its file.
var kustomizeFiles = []string{"kustomization.yaml", "kustomization.yml", "Kustomization"}

func isOverlay(directory string) bool {
	return slices.ContainsFunc(kustomizeFiles, func(name string) bool {
		info, err := os.Stat(filepath.Join(directory, name))
		return err == nil && !info.IsDir()
	})
}

// build has kubectl build the directory of a Kustomization. What the
// Kustomization adds goes into an overlay of its own on the directory, so
// nothing is written into the repository.
func (r *reader) build(ctx context.Context, k kustomization) ([]object, error) {
	directory := filepath.Join(r.Root, filepath.FromSlash(within(k.Spec.Path)))
	resources, err := resourcesOf(directory)
	if err != nil || len(resources) == 0 {
		return nil, err
	}
	overlay := map[string]any{"apiVersion": "kustomize.config.k8s.io/v1beta1", "kind": "Kustomization"}
	for name, list := range map[string]*yaml.Node{
		"patches": &k.Spec.Patches, "images": &k.Spec.Images, "patchesStrategicMerge": &k.Spec.PatchesMerge, "patchesJson6902": &k.Spec.PatchesJSON,
	} {
		if len(list.Content) > 0 {
			overlay[name] = list
		}
	}
	for name, value := range map[string]string{"namespace": k.Spec.Namespace, "namePrefix": k.Spec.Prefix, "nameSuffix": k.Spec.Suffix} {
		if value != "" {
			overlay[name] = value
		}
	}
	at, err := r.directory()
	if err != nil {
		return nil, err
	}
	from := func(target string) (string, error) {
		name, err := filepath.Rel(at, target)
		return filepath.ToSlash(name), err
	}
	for n := range resources {
		if resources[n], err = from(resources[n]); err != nil {
			return nil, err
		}
	}
	overlay["resources"] = resources
	var components []string
	for _, component := range k.Spec.Components {
		target := filepath.Join(directory, filepath.FromSlash(component))
		if _, err := os.Stat(target); err != nil && k.Spec.IgnoreMissing {
			continue
		}
		name, err := from(target)
		if err != nil {
			return nil, err
		}
		components = append(components, name)
	}
	if len(components) > 0 {
		overlay["components"] = components
	}
	found, err := r.overlay(ctx, at, overlay)
	if err != nil {
		return nil, fmt.Errorf("%s could not be built: %w", cmp.Or(within(k.Spec.Path), k.Spec.Path), err)
	}
	return found, nil
}

// overlay has kubectl build an overlay in a directory of the reader's own. Like
// Flux, it lets one name files outside its directory.
func (r *reader) overlay(ctx context.Context, at string, overlay map[string]any) ([]object, error) {
	text, err := yaml.Marshal(overlay)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(at, kustomizeFiles[0]), text, 0o600); err != nil {
		return nil, err
	}
	printed, err := r.Run(ctx, at, "kubectl", "kustomize", "--load-restrictor=LoadRestrictionsNone", at)
	if err != nil {
		return nil, err
	}
	return objects(printed)
}

// resourcesOf are what Flux builds of a directory: the directory itself where it
// holds a file of Kustomize, and otherwise its manifests, with each directory
// under it that holds such a file.
func resourcesOf(directory string) ([]string, error) {
	if isOverlay(directory) {
		return []string{directory}, nil
	}
	var resources []string
	err := filepath.WalkDir(directory, func(file string, entry fs.DirEntry, err error) error {
		switch hidden := strings.HasPrefix(entry.Name(), "."); {
		case err != nil:
			return err
		case file == directory:
		case entry.IsDir() && hidden:
			return filepath.SkipDir
		case entry.IsDir() && isOverlay(file):
			resources = append(resources, file)
			return filepath.SkipDir
		case !entry.IsDir() && !hidden && (filepath.Ext(file) == ".yaml" || filepath.Ext(file) == ".yml"):
			resources = append(resources, file)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("the directory could not be read: %w", err)
	}
	return resources, nil
}

// notRead stands in the place of a value that the repository does not tell. It
// is a word that a name can hold and a number cannot, so a count or a size that
// rests on it fails and is never taken for another.
const notRead = "not-read"

// variables are what a Kustomization puts into its manifests.
type variables struct {
	values map[string]string
	// unread says of each variable that the repository names and hides where it
	// comes from. absent are the sources that the repository does not hold.
	unread map[string]secretValue
	absent []key
}

// secretValue is a value that the repository does not tell: the source it comes
// from, and the text where the repository holds it encrypted.
type secretValue struct{ from, text string }

var (
	variableName = regexp.MustCompile(`^[_[:alpha:]][_[:alpha:][:digit:]]*$`)
	// plainUse is a variable that is used with no value to fall back on.
	plainUse = regexp.MustCompile(`\$\{([_[:alpha:]][_[:alnum:]]*)(?:[^_[:alnum:]:=?+-]|:[^=?+-])`)
)

const noSubstitution = "kustomize.toolkit.fluxcd.io/substitute"

// variablesOf reads the variables of a Kustomization from what is known.
func (r *reader) variablesOf(k kustomization) (variables, error) {
	v := variables{values: map[string]string{}, unread: map[string]secretValue{}}
	for _, from := range k.Spec.PostBuild.From {
		source := key{from.Kind, k.Metadata.Namespace, from.Name}
		of, held := r.known[source]
		if !held {
			if hidden := r.sealed(source); hidden != "" || !from.Optional {
				v.absent = append(v.absent, source)
			}
			continue
		}
		data, hidden, err := of.data()
		if err != nil {
			return v, err
		}
		for name, value := range data {
			delete(v.unread, name)
			v.values[name] = strings.ReplaceAll(value, "\n", "")
		}
		for name, value := range hidden {
			delete(v.values, name)
			v.unread[name] = secretValue{from: source.String(), text: value}
		}
	}
	for name, value := range k.Spec.PostBuild.Substitute {
		delete(v.unread, name)
		v.values[name] = strings.ReplaceAll(value, "\n", "")
	}
	for _, name := range slices.Concat(slices.Collect(maps.Keys(v.values)), slices.Collect(maps.Keys(v.unread))) {
		if !variableName.MatchString(name) {
			return v, fmt.Errorf("%s has a variable that Flux takes no name like: one holds letters, digits and _", k.key())
		}
	}
	return v, nil
}

// substitute puts the variables of a Kustomization into what it built, with
// Flux's own reading of them.
func (r *reader) substitute(k kustomization, found []object) ([]object, error) {
	v, err := r.variablesOf(k)
	if err != nil {
		return nil, err
	}
	if len(v.values)+len(v.unread)+len(v.absent) == 0 && k.Spec.PostBuild.Strategy != "Always" {
		return found, nil
	}
	missing := make([]string, len(v.absent))
	for n, source := range v.absent {
		missing[n] = source.String()
	}
	used := map[string]secretValue{}
	for n, of := range found {
		if of.Metadata.Labels[noSubstitution] == "disabled" || of.Metadata.Annotations[noSubstitution] == "disabled" {
			continue
		}
		plain := map[string]bool{}
		for _, use := range plainUse.FindAllStringSubmatch(of.text, -1) {
			plain[use[1]] = true
		}
		text, err := envsubst.Eval(of.text, func(name string) (string, bool) {
			if value, held := v.values[name]; held {
				return value, true
			}
			if hidden, held := v.unread[name]; held {
				used[name] = hidden
				return notRead, true
			}
			if len(v.absent) > 0 {
				// A source that is absent here can state it.
				used[name] = secretValue{from: strings.Join(missing, " or ")}
				if plain[name] {
					return notRead, true
				}
			}
			return "", true
		})
		if err != nil {
			return nil, fmt.Errorf("%s: the variables in %s are not in a form that Flux reads", k.key(), of.key())
		}
		built, err := objects([]byte(text))
		if err != nil || len(built) != 1 {
			return nil, fmt.Errorf("%s: with its variables, %s is no YAML", k.key(), of.key())
		}
		found[n] = built[0]
	}
	hidden := ""
	for _, name := range slices.Sorted(maps.Keys(used)) {
		if _, held := v.unread[name]; held {
			r.say("%s takes %s from %s, which is encrypted: it is rendered without the value", k.key(), name, used[name].from)
		} else {
			r.say("%s takes %s from %s, which this repository does not hold: it is rendered without the value", k.key(), name, used[name].from)
		}
		hidden += used[name].text
	}
	for _, source := range v.absent {
		if len(used) > 0 {
			hidden += r.sealed(source)
		}
	}
	if hidden != "" {
		r.mark(k.of, hidden)
	}
	return found, nil
}

// data are the values of a ConfigMap or a Secret, and apart from them those that
// the repository holds encrypted, as they stand there.
func (o object) data() (values, hidden map[string]string, err error) {
	var fields struct {
		Data   map[string]string `yaml:"data"`
		String map[string]string `yaml:"stringData"`
	}
	if err := o.into(&fields); err != nil {
		return nil, nil, err
	}
	values, hidden = map[string]string{}, map[string]string{}
	take := func(name, value string) {
		if o.encrypted() && strings.HasPrefix(value, "ENC[") || sopsFile.MatchString(value) {
			hidden[name] = value
			return
		}
		values[name] = value
	}
	for name, value := range fields.Data {
		if o.Kind == kindSecret && !strings.HasPrefix(value, "ENC[") {
			decoded, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(value), ""))
			if err != nil {
				return nil, nil, fmt.Errorf("%s holds a value that is no base64", o.key())
			}
			value = string(decoded)
		}
		take(name, value)
	}
	for name, value := range fields.String {
		take(name, value)
	}
	return values, hidden, nil
}

// sopsFile is a mark of a whole file that SOPS encrypted, as a generator of
// Kustomize puts one into a Secret.
var sopsFile = regexp.MustCompile(`ENC\[AES256_GCM,data:`)

// sealed is the text of what makes a Secret in the cluster from a form that the
// repository holds, and empty where it holds none.
func (r *reader) sealed(secret key) string {
	if secret.kind != kindSecret {
		return ""
	}
	text := ""
	for _, kind := range []string{"SealedSecret", "ExternalSecret"} {
		if of, held := r.known[key{kind, secret.namespace, secret.name}]; held {
			text += of.text
		}
	}
	return text
}
