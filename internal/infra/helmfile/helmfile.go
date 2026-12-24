// Package helmfile prints the manifests that helmfile deploys. It runs helmfile
// itself, with this program in the place of helm, so that a value which the
// repository holds encrypted, or which a secret store holds, is named and does
// not stop the rest. It reaches no cluster.
package helmfile

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/manifests"
)

// Image is helmfile's own image, which holds helm and its plugins too. It runs
// where helmfile is not installed.
const Image = "ghcr.io/helmfile/helmfile:v1.9.0@sha256:0f1c3ff4f6b38f4403a80963ef2bb13e0910af029125647926f5d4234fd2cfb5"

// imagePath is the PATH of that image.
const imagePath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// Options say what to print.
type Options struct {
	// Root is the directory of the repository, and Directory the one that
	// helmfile runs in.
	Root, Directory string
	// File is the helmfile, and Environment one of its environments. helmfile
	// chooses where they are empty.
	File, Environment string
	// Skip names the releases to leave out.
	Skip []string
	// Program is this program, which stands in for helm.
	Program string
	// Note takes what a reader has to know of the output, a line at a time.
	Note func(string)
}

// APIVersion and Kind are those of the object that stands in the output for a
// release of which a part was not read.
const (
	APIVersion = "helmfile.costroid.com/v1"
	Kind       = "HelmfileRelease"
)

// NotRead is the value in the place of one that the repository does not tell. No
// number can hold it.
const NotRead = "not-read"

// reader runs helmfile for one environment.
type reader struct {
	Options
	// temporary is a directory that only this user can read, gone at the end. The
	// stand-in for helm keeps its records there.
	temporary string
	// docker runs the image, where helmfile is not installed.
	docker bool
	// variables are those that a helmfile requires and the environment does not
	// hold.
	variables []string
}

// Print writes the manifests of each release, without Secrets and definitions of
// kinds. An object of the kind HelmfileRelease stands in the output for a release
// of which a part was not read, with a digest of that part, so that a change to
// it shows.
func Print(ctx context.Context, options Options, out io.Writer) error {
	r := &reader{Options: options}
	if _, err := exec.LookPath("helmfile"); err != nil {
		if _, err := exec.LookPath("docker"); err != nil {
			return errors.New("helmfile is not installed here, and neither is docker to run its image")
		}
		if runtime.GOOS != "linux" {
			return errors.New("helmfile is not installed here, and its image can stand in for it on Linux alone")
		}
		r.docker = true
	}
	temporary, err := os.MkdirTemp("", "costroid-helmfile-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temporary)
	if r.temporary, err = filepath.EvalSymlinks(temporary); err != nil {
		return err
	}
	for _, directory := range []string{"bin", "values", "cache"} {
		if err := os.Mkdir(filepath.Join(r.temporary, directory), 0o700); err != nil {
			return err
		}
	}
	for _, name := range helmNames {
		script := "#!/bin/sh\n" + ChildVariable + "=" + quoted(r.temporary) + " " + nameVariable + "=" + name + " exec " + quoted(r.Program) + ` "$@"` + "\n"
		if err := os.WriteFile(filepath.Join(r.temporary, "bin", name), []byte(script), 0o700); err != nil {
			return err
		}
	}

	var selected []string
	if len(r.Skip) > 0 {
		selected = []string{"--selector", "name!=" + strings.Join(r.Skip, ",name!=")}
	}
	printed, records, err := r.template(ctx, selected)
	none := err != nil && len(r.Skip) > 0 && strings.Contains(err.Error(), noReleases)
	if err != nil && !none {
		return err
	}
	noted := 0
	note := func() {
		for ; noted < len(r.variables); noted++ {
			r.Note(r.variables[noted] + " is not set, and the helmfile requires it: it is read as " + placeholder(noted))
		}
	}
	note()
	releases := r.told(records)
	skipped, unnamed, notSkipped := r.skipped(ctx)
	if notSkipped != nil {
		return notSkipped
	}
	if none && len(skipped) == 0 {
		return err
	}
	// The values of a release that is left out can require more.
	note()
	for _, name := range unnamed {
		if !slices.ContainsFunc(records, func(of record) bool { return of.Skipped == name }) {
			r.Note(cli.OneLine("--skip names " + name + ", and no release has that name"))
		}
	}
	sources, err := r.notShown(ctx, records, skipped)
	if err != nil {
		return err
	}
	if _, err := out.Write(printed); err != nil {
		return err
	}
	for _, of := range slices.Concat(releases, skipped) {
		if _, err := io.WriteString(out, of.marker()); err != nil {
			return err
		}
	}
	_, err = io.WriteString(out, manifests.SourcesNotRead(sources))
	return err
}

// notShown are the sources of values that nobody read and that no release shows,
// as where a template turns such a value into a number or compares it. What
// helmfile built of its files holds them among the values of the environment, and
// the rest of it shows which stand in a release, a repository or a namespace.
func (r *reader) notShown(ctx context.Context, records []record, skipped []release) ([]focusfile.ValueSource, error) {
	built, err := r.helmfile(ctx, nil, "build")
	if err != nil {
		return nil, err
	}
	variables := map[string]string{}
	var read, shown []mark
	for n, name := range r.variables {
		variables[placeholder(n)] = name
		read = append(read, marksIn(placeholder(n), variables)...)
	}
	for _, of := range records {
		for _, source := range of.Sources {
			if source.Type == focusfile.SourceVariable {
				shown = append(shown, mark{source.Name, source})
			}
		}
		shown = append(shown, marksIn(strings.Join(of.Unread, "\n"), nil)...)
	}
	for _, of := range skipped {
		shown = append(shown, marksIn(of.text, variables)...)
	}
	decoder := yaml.NewDecoder(bytes.NewReader(built))
	for {
		var state map[string]yaml.Node
		if err := decoder.Decode(&state); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, errors.New("helmfile builds its files in a form that is not known")
		}
		for name, part := range state {
			text, err := yaml.Marshal(&part)
			if err != nil {
				return nil, err
			}
			switch marks := marksIn(string(text), variables); name {
			case "renderedvalues":
				read = append(read, marks...)
			case "environments", "helmfiles", "values":
			default:
				shown = append(shown, marks...)
			}
		}
	}
	var from []focusfile.ValueSource
	for _, of := range read {
		if !slices.Contains(shown, of) && !slices.Contains(from, of.source) {
			from = append(from, of.source)
		}
	}
	slices.SortFunc(from, inOrder)
	for _, source := range from {
		r.Note("no release shows the value of " + said(source) + ", which is not read: a number of pods can rest on it")
	}
	return from, nil
}

// said is a source for the log.
func said(source focusfile.ValueSource) string {
	switch source.Type {
	case focusfile.SourceVariable:
		return source.Name
	case focusfile.SourceSecretStore:
		return "secret store " + source.Name
	}
	return "an encrypted file"
}

// template has helmfile render the releases. One that goes to several clusters is
// rendered once more, so that what each of them holds has a name of its own.
func (r *reader) template(ctx context.Context, selected []string) ([]byte, []record, error) {
	asked := asked{Skip: r.Skip}
	for {
		if err := asked.write(r.temporary); err != nil {
			return nil, nil, err
		}
		printed, err := r.helmfile(ctx, selected, "template")
		if err != nil {
			return nil, nil, err
		}
		records, err := r.records()
		if err != nil {
			return nil, nil, err
		}
		if len(bytes.TrimSpace(printed)) > 0 && !slices.ContainsFunc(records, func(of record) bool { return of.Name != "" }) {
			return nil, nil, errors.New("the helmfile names a program of its own in helmBinary, so what it renders cannot be followed: take helmBinary out, or name helm there")
		}
		if asked.Several = several(records); len(asked.Several) == 0 || asked.again {
			return printed, records, nil
		}
		asked.again = true
		for _, path := range asked.Several {
			r.Note("release " + path + " goes to more than one cluster: each counts, with the name of its cluster before its namespace")
		}
	}
}

// several are the releases that go to more than one cluster under one name.
func several(records []record) []string {
	clusters, names := map[string]string{}, []string{}
	for _, of := range records {
		if of.Name == "" {
			continue
		}
		path := of.path()
		if cluster, seen := clusters[path]; seen && cluster != of.Cluster && !slices.Contains(names, path) {
			names = append(names, path)
		}
		clusters[path] = of.Cluster
	}
	return names
}

// quoted is a word of a shell.
func quoted(word string) string { return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'" }

// noReleases is what helmfile says where the selectors leave none.
const noReleases = "no releases found"

// required is what helmfile says of a variable that it does not find.
var required = regexp.MustCompile("required env var `([A-Za-z_][A-Za-z0-9_]*)` is not set")

// maxVariables bounds the runs that find out which variables a helmfile requires.
const maxVariables = 50

// helmfile runs helmfile, and again for each variable that it requires and does
// not find.
func (r *reader) helmfile(ctx context.Context, selected []string, args ...string) ([]byte, error) {
	flags := []string{"--quiet", "--no-color"}
	if r.File != "" {
		flags = append(flags, "--file", r.File)
	}
	if r.Environment != "" {
		flags = append(flags, "--environment", r.Environment)
	}
	args = slices.Concat(flags, selected, args)
	for {
		if err := r.forget(); err != nil {
			return nil, err
		}
		command, err := r.command(ctx, args)
		if err != nil {
			return nil, err
		}
		var printed, said bytes.Buffer
		command.Dir, command.Stdout, command.Stderr = r.Directory, &printed, &said
		err = command.Run()
		if err == nil {
			return printed.Bytes(), nil
		}
		lacks := required.FindStringSubmatch(said.String())
		if lacks == nil || slices.Contains(r.variables, lacks[1]) || len(r.variables) == maxVariables {
			return nil, r.failure(said.String())
		}
		r.variables = append(r.variables, lacks[1])
	}
}

// command is helmfile with the stand-in for helm first on its PATH. It resolves
// no reference to a secret store.
func (r *reader) command(ctx context.Context, args []string) (*exec.Cmd, error) {
	bin := filepath.Join(r.temporary, "bin")
	stated := []string{"HELMFILE_DISABLE_VALS=true"}
	for n, name := range r.variables {
		stated = append(stated, name+"="+placeholder(n))
	}
	if !r.docker {
		command := exec.CommandContext(ctx, "helmfile", args...)
		command.Env = append(os.Environ(), append(stated, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))...)
		return command, nil
	}
	cache := filepath.Join(r.temporary, "cache")
	stated = append(stated, "PATH="+bin+":"+imagePath, "HELM_CACHE_HOME="+cache, "HELM_CONFIG_HOME="+cache, "XDG_CACHE_HOME="+cache)
	run := []string{
		"run", "--rm", "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()), "--workdir", r.Directory,
		"--volume", r.Root + ":" + r.Root, "--volume", r.temporary + ":" + r.temporary, "--volume", r.Program + ":" + r.Program + ":ro",
	}
	names, err := variablesRead(r.Root)
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		if _, set := os.LookupEnv(name); set {
			// docker takes the value from its own environment.
			run = append(run, "--env", name)
		}
	}
	for _, each := range stated {
		run = append(run, "--env", each)
	}
	return exec.CommandContext(ctx, "docker", slices.Concat(run, []string{Image, "helmfile"}, args)...), nil
}

// variable is a use of a variable of the environment in a template of helmfile.
var variable = regexp.MustCompile(`\b(?:env|requiredEnv)\s+["` + "`" + `]([A-Za-z_][A-Za-z0-9_]*)["` + "`" + `]`)

// proxies are the variables that helm reads to reach a host.
var proxies = []string{"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "no_proxy"}

// maxTemplate bounds a file that is searched for variables.
const maxTemplate = 1 << 20

// variablesRead are the variables of the environment that the repository's
// templates name. The image sees no others.
func variablesRead(root string) ([]string, error) {
	names := slices.Clone(proxies)
	err := filepath.WalkDir(root, func(file string, entry os.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir():
			if entry.Name() == ".git" || entry.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		case !entry.Type().IsRegular() || !slices.Contains([]string{".yaml", ".yml", ".gotmpl", ".tpl"}, filepath.Ext(file)):
			return nil
		}
		if info, err := entry.Info(); err != nil || info.Size() > maxTemplate {
			return err
		}
		text, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		for _, found := range variable.FindAllSubmatch(text, -1) {
			if name := string(found[1]); !slices.Contains(names, name) && !strings.HasPrefix(name, "HELM") && name != "PATH" && name != "HOME" {
				names = append(names, name)
			}
		}
		return nil
	})
	return names, err
}

// failure is why helmfile did not print the manifests. Its own report lists the
// arguments of helm, which can hold a value, so what the stand-in kept of helm's
// message comes first. It indents what a hook, an exec or another program printed,
// which can hold a value too. Of that, the first line of kustomize's error alone
// is repeated.
func (r *reader) failure(said string) error {
	records, err := r.records()
	if err != nil {
		return err
	}
	for _, of := range records {
		if of.Failed != "" {
			return errors.New(of.Failed)
		}
	}
	var kept []string
	patching, printed := false, false
	for line := range strings.Lines(said) {
		line = strings.TrimRight(line, " \r\n")
		if strings.Contains(line, "plugin secrets not installed") {
			return errors.New("the helmfile takes in encrypted files, and helm's plugin secrets, which helmfile asks for, is not installed here")
		}
		switch {
		case strings.HasPrefix(line, "in ./") || strings.HasPrefix(line, "err: ") || r.docker && strings.HasPrefix(line, "docker: "):
			kept = append(kept, line)
		case line == "COMMAND:":
			patching, printed = false, false
		case strings.HasPrefix(line, "  kustomize "):
			patching = true
		case line == "OUTPUT:":
			printed = patching
		case printed && strings.HasPrefix(line, "  Error: "):
			kept = append(kept, strings.TrimSpace(line))
			patching, printed = false, false
		}
	}
	if len(kept) == 0 {
		return errors.New("helmfile failed: " + cli.Reason(said))
	}
	return errors.New("helmfile failed: " + cli.Reason(strings.Join(kept, "\n")))
}

// release is one of the helmfile.
type release struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	// text is all that the repository holds of the part that was not read, and
	// notRead what manifests.NotRead says of the release.
	text, notRead string
}

func (r release) path() string {
	if r.Namespace == "" {
		return cli.OneLine(r.Name)
	}
	return cli.OneLine(r.Namespace + "/" + r.Name)
}

// marker is the object that stands for the release. The comparison names one that
// a change moves.
func (r release) marker() string {
	sum := sha256.Sum256([]byte(r.text))
	annotated := ""
	if r.notRead != "" {
		annotated = fmt.Sprintf("  annotations: {%s: %q}\n", manifests.NotReadAnnotation, r.notRead)
	}
	return fmt.Sprintf("---\napiVersion: %s\nkind: %s\nmetadata:\n  name: %q\n  namespace: %q\n%sspec:\n  notRead: %x\n", APIVersion, Kind, r.Name, r.Namespace, annotated, sum)
}

// told notes what the stand-in for helm could not read, and gives the releases
// that rest on it.
func (r *reader) told(records []record) []release {
	var releases []release
	noted := map[string]bool{}
	say := func(line string) {
		if line = cli.OneLine(line); !noted[line] {
			noted[line] = true
			r.Note(line)
		}
	}
	for _, of := range records {
		if of.Encrypted != "" {
			name := of.Encrypted
			if within, err := filepath.Rel(r.Root, name); err == nil && filepath.IsLocal(within) {
				name = filepath.ToSlash(within)
			}
			say(name + " is encrypted: no value in it is read")
		}
		if of.Repository != "" {
			say("chart repository " + of.Repository + " could not be read: a release with a chart of it fails, unless --skip leaves it out")
		}
		if len(of.Unread) == 0 {
			continue
		}
		var stores []string
		for _, text := range of.Unread {
			if store := storeOf(text); store == "" {
				say("release " + of.path() + " takes an encrypted value: it is rendered without it")
			} else if !slices.Contains(stores, store) {
				stores = append(stores, store)
			}
		}
		for _, store := range stores {
			say("release " + of.path() + " takes a value from " + store + ", which is not read: it is rendered without it")
		}
		of.release.text, of.release.notRead = strings.Join(of.Unread, "\n"), of.Annotation
		releases = append(releases, of.release)
	}
	return releases
}

// skipped are the releases that Skip names, each with its chart, its version and
// its values, and unnamed the words of it that name none.
func (r *reader) skipped(ctx context.Context) (releases []release, unnamed []string, err error) {
	if len(r.Skip) == 0 {
		return nil, nil, nil
	}
	var selected []string
	for _, name := range r.Skip {
		selected = append(selected, "--selector", "name="+name)
	}
	listed, err := r.helmfile(ctx, selected, "list", "--output", "json", "--skip-charts")
	if err != nil {
		if strings.Contains(err.Error(), noReleases) {
			return nil, r.Skip, nil
		}
		return nil, nil, err
	}
	var found []struct {
		release
		Enabled   bool   `json:"enabled"`
		Installed bool   `json:"installed"`
		Chart     string `json:"chart"`
		Version   string `json:"version"`
	}
	if err := json.Unmarshal(listed, &found); err != nil {
		return nil, nil, errors.New("helmfile lists the releases in a form that is not known")
	}
	values := filepath.Join(r.temporary, "values")
	if _, err := r.helmfile(ctx, selected, "write-values", "--skip-refresh", "--output-file-template", filepath.Join(values, "{{ .Release.Namespace }}.{{ .Release.Name }}")); err != nil {
		return nil, nil, err
	}
	unnamed = slices.Clone(r.Skip)
	for _, of := range found {
		unnamed = slices.DeleteFunc(unnamed, func(name string) bool { return name == of.Name })
		if !of.Enabled || !of.Installed {
			continue
		}
		text, err := os.ReadFile(filepath.Join(values, of.Namespace+"."+of.Name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, nil, err
		}
		of.text = of.Chart + "\n" + of.Version + "\n" + string(text)
		r.Note("release " + of.path() + " is left out: --skip names it")
		releases = append(releases, of.release)
	}
	slices.SortFunc(releases, func(a, b release) int { return cmp.Compare(a.path(), b.path()) })
	return releases, unnamed, nil
}

// withoutSOPS leaves out what SOPS adds to a file, which changes whenever one of
// its values does.
func withoutSOPS(text []byte) []byte {
	var document yaml.Node
	if yaml.Unmarshal(text, &document) != nil || len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return text
	}
	mapping := document.Content[0]
	for n := 0; n+1 < len(mapping.Content); n += 2 {
		if mapping.Content[n].Value == "sops" {
			mapping.Content = slices.Delete(mapping.Content, n, n+2)
			break
		}
	}
	if left, err := yaml.Marshal(&document); err == nil {
		return left
	}
	return text
}
