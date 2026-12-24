package flux

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	extensionGroup = "source.extensions.fluxcd.io"

	kindArtifact  = "ExternalArtifact"
	kindGenerator = "ArtifactGenerator"
)

// generator is an ArtifactGenerator of Flux, which makes the sources of
// Kustomizations out of parts of a repository.
type generator struct {
	Spec struct {
		Sources []struct {
			Alias     string `yaml:"alias"`
			reference `yaml:",inline"`
		} `yaml:"sources"`
		// Pattern makes the artifacts once for each directory that it matches.
		Pattern   string     `yaml:"pathPattern"`
		Artifacts []assembly `yaml:"artifacts"`
	} `yaml:"spec"`
}

// assembly is one source that a generator makes, and copies what goes into it.
type assembly struct {
	Name      string     `yaml:"name"`
	Namespace string     `yaml:"namespace"`
	Copies    []copyStep `yaml:"copy"`
}

type copyStep struct {
	From     string   `yaml:"from"`
	To       string   `yaml:"to"`
	Exclude  []string `yaml:"exclude"`
	Strategy string   `yaml:"strategy"`
	Optional bool     `yaml:"optional"`
}

// made is an artifact and the generator that makes it. aliases are the sources
// by the name that its copies give them.
type made struct {
	assembly
	by      object
	aliases map[string]key
}

// generated finds what makes an ExternalArtifact, nil where the repository holds
// no generator of it.
func (r *reader) generated(source key) (*made, error) {
	if source.kind != kindArtifact {
		return nil, nil
	}
	for _, held := range slices.SortedFunc(maps.Keys(r.known), func(a, b key) int { return strings.Compare(a.String(), b.String()) }) {
		of := r.known[held]
		if held.cluster != source.cluster || of.Kind != kindGenerator || of.group() != extensionGroup {
			continue
		}
		var g generator
		if err := of.into(&g); err != nil {
			return nil, err
		}
		aliases := map[string]key{}
		for _, from := range g.Spec.Sources {
			aliases[from.Alias] = from.by(held)
		}
		captures := []map[string]string{{}}
		if g.Spec.Pattern != "" {
			alias, pattern := aliased(g.Spec.Pattern)
			if ours, _ := r.ours(aliases[alias]); !ours {
				continue
			}
			captures = r.captured(pattern)
		}
		for _, stated := range g.Spec.Artifacts {
			for _, captured := range captures {
				one := stated.with(captured)
				if one.Name == source.name && cmp.Or(one.Namespace, of.Metadata.Namespace) == source.namespace {
					return &made{assembly: one, by: of, aliases: aliases}, nil
				}
			}
		}
	}
	return nil, nil
}

// aliased cuts a path such as @repo/apps into the name of its source and the
// path in it.
func aliased(name string) (alias, rest string) {
	alias, rest, _ = strings.Cut(strings.TrimPrefix(name, "@"), "/")
	return alias, rest
}

var (
	capture = regexp.MustCompile(`\{([a-zA-Z_][a-zA-Z0-9_]*)\}`)
	// labelValue is what a directory's name has to be for Flux to take it.
	labelValue = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]{0,61}[A-Za-z0-9])?$`)
)

// captured finds the directories of the repository that a pattern such as
// apps/{app} matches, and gives what each name in braces stands for.
func (r *reader) captured(pattern string) []map[string]string {
	type place struct {
		directory string
		values    map[string]string
	}
	at := []place{{r.Root, map[string]string{}}}
	for part := range strings.SplitSeq(path.Clean(pattern), "/") {
		names := capture.FindAllStringSubmatch(part, -1)
		matches, err := regexp.Compile("^" + capture.ReplaceAllString(strings.NewReplacer(`\{`, "{", `\}`, "}").Replace(regexp.QuoteMeta(part)), "([^/]+)") + "$")
		if err != nil {
			return nil
		}
		var next []place
		for _, from := range at {
			entries, err := os.ReadDir(from.directory)
			if err != nil {
				continue
			}
			for _, entry := range entries {
				found := matches.FindStringSubmatch(entry.Name())
				if !entry.IsDir() || found == nil || slices.ContainsFunc(found[1:], func(value string) bool { return !labelValue.MatchString(value) }) {
					continue
				}
				values := maps.Clone(from.values)
				for n, name := range names {
					values[name[1]] = found[n+1]
				}
				next = append(next, place{filepath.Join(from.directory, entry.Name()), values})
			}
		}
		at = next
	}
	var all []map[string]string
	for _, found := range at {
		all = append(all, found.values)
	}
	return all
}

// with puts what a pattern captured into an artifact: in lower case into its
// name, and as it stands into its paths.
func (a assembly) with(captured map[string]string) assembly {
	put := func(text string) string {
		return capture.ReplaceAllStringFunc(text, func(named string) string {
			if value, held := captured[strings.Trim(named, "{}")]; held {
				return value
			}
			return named
		})
	}
	a.Name, a.Namespace = strings.ToLower(put(a.Name)), strings.ToLower(put(a.Namespace))
	a.Copies = slices.Clone(a.Copies)
	for n := range a.Copies {
		a.Copies[n].From, a.Copies[n].To = put(a.Copies[n].From), put(a.Copies[n].To)
	}
	return a
}

// errNotRead is a form of an artifact that this command does not read.
var errNotRead = errors.New("not read")

// assemble copies the files of an artifact into a directory of the reader's own.
// Like Flux, it copies no link.
func (r *reader) assemble(m *made) (string, error) {
	directory, err := r.directory()
	if err != nil {
		return "", err
	}
	root, err := os.OpenRoot(r.Root)
	if err != nil {
		return "", err
	}
	defer root.Close()
	into, err := os.OpenRoot(directory)
	if err != nil {
		return "", err
	}
	defer into.Close()
	for _, step := range m.Copies {
		alias, from := aliased(step.From)
		ours, _ := r.ours(m.aliases[alias])
		excludes, err := excluding(step.Exclude)
		if !ours || err != nil || !slices.Contains([]string{"", "Overwrite", "Merge"}, step.Strategy) {
			return "", errNotRead
		}
		found, err := step.copy(root, into, from, excludes)
		if err != nil {
			return "", fmt.Errorf("%s of %s could not be copied: %w", step.From, m.by.key(), err)
		}
		if !found && !step.Optional {
			return "", fmt.Errorf("%s of %s names nothing in the repository", step.From, m.by.key())
		}
	}
	return directory, nil
}

// patternSigns are what makes a path a pattern.
const patternSigns = "*?[]"

// copy does one step as cp does, and says whether it named anything.
func (s copyStep) copy(root, into *os.Root, from string, excludes func(name, base string) bool) (bool, error) {
	_, to := aliased(s.To)
	files, slashed := root.FS(), to == "" || strings.HasSuffix(to, "/")
	if to = within(to); to == "" {
		return false, errors.New("it goes outside the artifact")
	}
	if !strings.ContainsAny(from, patternSigns) {
		from = path.Clean("./" + from)
		info, err := fs.Stat(files, from)
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, errors.New("it cannot be read")
		}
		base := "."
		if info.IsDir() {
			base, to = from, path.Join(to, path.Base(from))
		} else if held, err := into.Stat(to); slashed || err == nil && held.IsDir() {
			to = path.Join(to, path.Base(from))
		}
		return true, s.tree(files, into, from, to, base, excludes)
	}
	matches, err := fs.Glob(files, from)
	if err != nil {
		return false, errors.New("it is no pattern")
	}
	prefix, whole := strings.CutSuffix(from, "/**")
	for _, match := range matches {
		if info, err := fs.Lstat(files, match); err != nil || info.Mode()&fs.ModeSymlink != 0 {
			continue
		}
		target := match
		if whole {
			target = strings.TrimPrefix(match, prefix+"/")
		}
		if err := s.tree(files, into, match, path.Join(to, target), beforePattern(from), excludes); err != nil {
			return false, err
		}
	}
	return len(matches) > 0, nil
}

// beforePattern is the directory in front of the first pattern in a path, or the
// path itself where it holds none.
func beforePattern(name string) string {
	if at := strings.IndexAny(name, patternSigns); at >= 0 {
		name = path.Dir("./" + name[:at] + "x")
	}
	return path.Clean("./" + name)
}

// tree copies a file, or a directory with what is in it.
func (s copyStep) tree(files fs.FS, into *os.Root, from, to, base string, excludes func(name, base string) bool) error {
	return fs.WalkDir(files, from, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return errors.New("it cannot be read")
		}
		if entry.Name() == ".git" || excludes(name, base) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		target := path.Join(to, strings.TrimPrefix(name, from))
		if from == "." {
			target = path.Join(to, name)
		}
		text, err := fs.ReadFile(files, name)
		if err != nil {
			return errors.New("it cannot be read")
		}
		if held, err := into.ReadFile(target); err == nil && s.Strategy == "Merge" {
			if text, err = merged(held, text); err != nil {
				return err
			}
		}
		if err := into.MkdirAll(path.Dir(target), 0o700); err != nil {
			return err
		}
		return into.WriteFile(target, text, 0o600)
	})
}

// merged puts the values of one file over those of another.
func merged(under, over []byte) ([]byte, error) {
	values, more := map[string]any{}, map[string]any{}
	if yaml.Unmarshal(under, &values) != nil || yaml.Unmarshal(over, &more) != nil {
		return nil, errors.New("a file to merge is no YAML")
	}
	merge(values, more)
	return yaml.Marshal(values)
}

// excluding reads the patterns of what a step leaves out: each by the path in the
// source or under the step's own directory, and one with no slash by a file's
// name.
func excluding(patterns []string) (func(name, base string) bool, error) {
	var paths, names []*regexp.Regexp
	for _, pattern := range patterns {
		if strings.ContainsAny(pattern, `[]{}\`) {
			return nil, errNotRead
		}
		text := strings.ReplaceAll(regexp.QuoteMeta(pattern), `\*\*/`, `(?:.*/)?`)
		if start, all := strings.CutSuffix(text, `/\*\*`); all {
			text = start + `(?:/.*)?`
		}
		read, err := regexp.Compile("^" + strings.NewReplacer(`\*`, `[^/]*`, `\?`, `[^/]`).Replace(text) + "$")
		if err != nil {
			return nil, errNotRead
		}
		paths = append(paths, read)
		if !strings.Contains(pattern, "/") {
			names = append(names, read)
		}
	}
	matches := func(all []*regexp.Regexp, name string) bool {
		return slices.ContainsFunc(all, func(of *regexp.Regexp) bool { return of.MatchString(name) })
	}
	return func(name, base string) bool {
		under, inside := strings.CutPrefix(name, base+"/")
		return matches(paths, name) || inside && matches(paths, under) || matches(names, path.Base(name))
	}, nil
}

// contents is a digest of the files of this repository that an artifact is made
// of, so that a change to one of them shows where the artifact is not read.
func (r *reader) contents(m *made) string {
	root, err := os.OpenRoot(r.Root)
	if err != nil {
		return ""
	}
	defer root.Close()
	sum := sha256.New()
	for _, step := range m.Copies {
		alias, from := aliased(step.From)
		if ours, _ := r.ours(m.aliases[alias]); !ours {
			continue
		}
		_ = fs.WalkDir(root.FS(), beforePattern(from), func(name string, entry fs.DirEntry, err error) error {
			switch {
			case err != nil || entry.Name() == ".git":
				return fs.SkipDir
			case entry.Type().IsRegular():
				if text, err := fs.ReadFile(root.FS(), name); err == nil {
					fmt.Fprintf(sum, "%s %x\n", name, sha256.Sum256(text))
				}
			}
			return nil
		})
	}
	return fmt.Sprintf("%x", sum.Sum(nil))
}
