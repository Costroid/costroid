package helmfile

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/flux"
	"github.com/Costroid/costroid/internal/infra/manifests"
)

// ChildVariable names the directory of the run whose helm this process stands in
// for.
const ChildVariable = "COSTROID_AS_HELM"

// nameVariable names the program that this process stands in for: one of
// helmNames, which are those that a helmfile states in helmBinary.
const nameVariable = "COSTROID_AS_HELM_NAME"

var helmNames = []string{"helm", "helm3", "helm4"}

// asked is what Print asks of the stand-in, in a file of the run's directory.
type asked struct {
	// Skip names the releases that are not printed. A helmfile that another one
	// takes in with selectors of its own does not hold to those of the command.
	Skip []string `json:"skip,omitempty"`
	// Several are the releases that go to more than one cluster.
	Several []string `json:"several,omitempty"`
	again   bool
}

const askedName = "asked.json"

func (a asked) write(directory string) error {
	text, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(directory, askedName), text, 0o600)
}

func readAsked(directory string) (a asked, err error) {
	text, err := os.ReadFile(filepath.Join(directory, askedName))
	if err != nil {
		return a, err
	}
	return a, json.Unmarshal(text, &a)
}

// record is what the stand-in for helm keeps of one call.
type record struct {
	release
	// Unread are the texts in the values of the release that stand for a value
	// which the repository does not tell.
	Unread []string `json:"unread,omitempty"`
	// Sources are where the values come from that the release was rendered without,
	// and Annotation is what manifests.NotRead says of them.
	Sources    []focusfile.ValueSource `json:"sources,omitempty"`
	Annotation string                  `json:"annotation,omitempty"`
	// Encrypted is a file that the repository holds encrypted, and Repository the
	// name of a chart repository that could not be read.
	Encrypted  string `json:"encrypted,omitempty"`
	Repository string `json:"repository,omitempty"`
	// Cluster is the context of kubectl that the release states.
	Cluster string `json:"cluster,omitempty"`
	// Skipped is a release that asked.Skip names.
	Skipped string `json:"skipped,omitempty"`
	// Failed is why a release could not be rendered, or its chart fetched.
	Failed string `json:"failed,omitempty"`
}

func (r record) rank() int {
	switch {
	case r.Encrypted != "":
		return 2
	case r.Repository != "":
		return 1
	}
	return 0
}

const recordName = "record-"

// keep writes the record to a file of its own: helmfile runs several helms at
// once.
func (r record) keep(directory string) error {
	file, err := os.CreateTemp(directory, recordName)
	if err != nil {
		return err
	}
	return errors.Join(json.NewEncoder(file).Encode(r), file.Close())
}

// records are those of the last run of helmfile, in an order that does not depend
// on which helm was faster.
func (r *reader) records() ([]record, error) {
	files, err := filepath.Glob(filepath.Join(r.temporary, recordName+"*"))
	if err != nil {
		return nil, err
	}
	var all []record
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var of record
		if err := json.Unmarshal(text, &of); err != nil {
			return nil, err
		}
		all = append(all, of)
	}
	// The files come first, then the repositories, then the releases.
	slices.SortFunc(all, func(a, b record) int {
		return cmp.Or(cmp.Compare(b.rank(), a.rank()), cmp.Compare(a.Encrypted, b.Encrypted), cmp.Compare(a.Repository, b.Repository), cmp.Compare(a.path(), b.path()), cmp.Compare(a.Failed, b.Failed))
	})
	return all, nil
}

// forget deletes the records of an earlier run.
func (r *reader) forget() error {
	files, err := filepath.Glob(filepath.Join(r.temporary, recordName+"*"))
	for _, file := range files {
		err = errors.Join(err, os.Remove(file))
	}
	return err
}

// Child stands in for helm where helmfile, started by Print, calls it, and
// reports whether it did. Every executable that calls Print calls it first.
func Child() (code int, child bool) {
	directory := os.Getenv(ChildVariable)
	if directory == "" {
		return 0, false
	}
	if err := standIn(directory, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() > 0 {
			return exit.ExitCode(), true
		}
		fmt.Fprintln(os.Stderr, err)
		return 1, true
	}
	return 0, true
}

// standIn answers one call of helm.
func standIn(directory string, args []string, stdout, stderr io.Writer) error {
	// The helm that this process stands in for comes after it on PATH.
	var paths []string
	for _, each := range filepath.SplitList(os.Getenv("PATH")) {
		if each != filepath.Join(directory, "bin") {
			paths = append(paths, each)
		}
	}
	os.Setenv("PATH", strings.Join(paths, string(os.PathListSeparator)))
	name := os.Getenv(nameVariable)
	if _, err := exec.LookPath(name); err != nil {
		name = "helm"
	}
	os.Unsetenv(ChildVariable)
	os.Unsetenv(nameVariable)
	helm := func(out io.Writer, args []string) error {
		command := exec.Command(name, args...)
		command.Stdin, command.Stdout, command.Stderr = os.Stdin, out, stderr
		return command.Run()
	}
	call := strings.Join(args[:min(len(args), 2)], " ")
	switch {
	case len(args) > 2 && (call == "secrets decrypt" || call == "secrets view"):
		return decrypt(directory, args[2], stdout)
	case len(args) > 2 && (call == "repo add" || call == "registry login"):
		// The releases with charts of another one render all the same.
		if helm(stdout, args) != nil {
			return record{Repository: args[2]}.keep(directory)
		}
		return nil
	case len(args) > 1 && (args[0] == "pull" || args[0] == "fetch"):
		return fetch(directory, name, "chart "+args[1], args, stdout, stderr)
	case len(args) > 2 && args[0] == "dependency":
		return fetch(directory, name, "a dependency of chart "+args[2], args, stdout, stderr)
	case len(args) > 0 && args[0] == "template":
		return template(directory, name, args, stdout, stderr, helm)
	}
	return helm(stdout, args)
}

// fetch has helm get what a release needs, and keeps why it could not.
func fetch(directory, helm, what string, args []string, stdout, stderr io.Writer) error {
	var said bytes.Buffer
	command := exec.Command(helm, args...)
	command.Stdout, command.Stderr = stdout, io.MultiWriter(stderr, &said)
	err := command.Run()
	if err == nil {
		return nil
	}
	return errors.Join(err, record{Failed: cli.OneLine(what) + " could not be fetched: " + because(err, said.String())}.keep(directory))
}

// because is what helm said when it failed.
func because(err error, said string) string {
	if errors.Is(err, exec.ErrNotFound) {
		return "helm is not installed here"
	}
	return cli.Reason(said)
}

// decrypt prints a file that helm-secrets would decrypt as the repository holds
// it.
func decrypt(directory, file string, stdout io.Writer) error {
	text, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if bytes.Contains(text, []byte("ENC[AES256_GCM,")) {
		if err := (record{Encrypted: file}).keep(directory); err != nil {
			return err
		}
		text = withoutSOPS(text)
	}
	_, err = stdout.Write(text)
	return err
}

// escaped are the characters that helmfile escapes in a value of --set.
var escaped = strings.NewReplacer(`\,`, ",", `\{`, "{", `\}`, "}")

// untold is a text that stands for a value: one that SOPS encrypted, or a
// reference to a secret store in the form of vals.
var untold = regexp.MustCompile(`ENC\[AES256_GCM\\?,[^\]]*\]|\b(?:secret)?ref\+[A-Za-z][A-Za-z0-9.-]*://[^\s"'+]*\+?`)

// storeOf is the kind of the store that a reference names, and empty for an
// encrypted value.
func storeOf(text string) string {
	if _, reference, found := strings.Cut(text, "ref+"); found && !strings.HasPrefix(text, "ENC[") {
		store, _, _ := strings.Cut(reference, "://")
		return store
	}
	return ""
}

// placeholder is the value of the nth variable that a helmfile requires and the
// job does not hold.
func placeholder(n int) string {
	if n == 0 {
		return NotRead
	}
	return fmt.Sprintf("%s-%d", NotRead, n+1)
}

var placeholderForm = regexp.MustCompile(regexp.QuoteMeta(NotRead) + `(?:-[0-9]+)?`)

// mark is what stands in a text for a value that nobody read: the name of the
// variable, or what untold finds. Two values of one encrypted file have two marks
// and one source.
type mark struct {
	text   string
	source focusfile.ValueSource
}

// marksIn finds the marks of a text. variables are the names of variables by
// their placeholders.
func marksIn(text string, variables map[string]string) []mark {
	var marks []mark
	for _, found := range placeholderForm.FindAllString(text, -1) {
		if name := cmp.Or(variables[found], variables[NotRead]); name != "" {
			marks = append(marks, mark{name, focusfile.ValueSource{Type: focusfile.SourceVariable, Name: name}})
		}
	}
	for _, found := range untold.FindAllString(escaped.Replace(text), -1) {
		if store := storeOf(found); store != "" {
			marks = append(marks, mark{found, focusfile.ValueSource{Type: focusfile.SourceSecretStore, Name: store}})
		} else {
			marks = append(marks, mark{found, focusfile.ValueSource{Type: focusfile.SourceEncryptedFile}})
		}
	}
	return marks
}

func inOrder(a, b focusfile.ValueSource) int {
	return cmp.Or(cmp.Compare(a.Type, b.Type), cmp.Compare(a.Name, b.Name))
}

// template renders a release without the values that the repository does not
// tell, and keeps which release it was.
func template(directory, name string, args []string, stdout, stderr io.Writer, helm func(io.Writer, []string) error) error {
	var kept record
	variables := map[string]string{}
	for _, each := range os.Environ() {
		name, value, _ := strings.Cut(each, "=")
		variables[value] = name
	}
	read := func(text string) string {
		for _, of := range marksIn(text, variables) {
			kept.Sources = append(kept.Sources, of.source)
		}
		return untold.ReplaceAllStringFunc(text, func(found string) string {
			if found = escaped.Replace(found); !slices.Contains(kept.Unread, found) {
				kept.Unread = append(kept.Unread, found)
			}
			return NotRead
		})
	}
	// copied is a file of values without those that the repository does not tell.
	copied := func(name string) (string, error) {
		text, err := os.ReadFile(name)
		if err != nil {
			// helm says why.
			return name, nil
		}
		file, err := os.CreateTemp(filepath.Join(directory, "values"), "")
		if err != nil {
			return "", err
		}
		_, err = file.WriteString(read(string(text)))
		return file.Name(), errors.Join(err, file.Close())
	}
	args = slices.Clone(args)
	// chartify renders a chart that a release patches into files first.
	between := false
	for n := 1; n < len(args); n++ {
		flag, value, joined := strings.Cut(args[n], "=")
		if !joined && n+1 < len(args) {
			value = args[n+1]
		}
		switch flag {
		case "--output-dir":
			between = true
		case "--namespace", "-n":
			kept.Namespace = value
		case "--kube-context":
			kept.Cluster = value
		case "--values", "-f", "--set-file":
			key, file := "", value
			if flag == "--set-file" {
				if name, stated, found := strings.Cut(value, "="); found {
					key, file = name+"=", stated
				}
			}
			file, err := copied(file)
			if err != nil {
				return err
			}
			if joined {
				args[n] = flag + "=" + key + file
			} else if n+1 < len(args) {
				n++
				args[n] = key + file
			}
		default:
			args[n] = read(args[n])
		}
	}
	if between || len(args) < 3 || strings.HasPrefix(args[1], "-") {
		return helm(stdout, args)
	}
	kept.Name = args[1]
	run, err := readAsked(directory)
	if err != nil {
		return err
	}
	if slices.Contains(run.Skip, kept.Name) {
		return record{Skipped: kept.Name}.keep(directory)
	}
	cluster := ""
	if slices.Contains(run.Several, kept.path()) {
		cluster = cmp.Or(flux.ClusterName(kept.Cluster), "default")
	}
	within := kept.Namespace
	kept.Namespace = flux.InCluster(cluster, kept.Namespace)
	slices.Sort(kept.Unread)
	slices.SortFunc(kept.Sources, inOrder)
	kept.Annotation = manifests.NotRead(focusfile.WorkloadName{Kind: Kind, Namespace: kept.Namespace, Name: kept.Name}, kept.Sources)
	var printed, said bytes.Buffer
	command := exec.Command(name, args...)
	command.Stdout, command.Stderr = &printed, &said
	if err := command.Run(); err != nil {
		kept.Failed = "release " + kept.path() + " could not be rendered: " + because(err, said.String())
		stderr.Write(said.Bytes())
		return errors.Join(err, kept.keep(directory))
	}
	text, err := flux.Deployed(printed.Bytes(), cluster, within, kept.Annotation)
	if err != nil {
		kept.Failed = "release " + kept.path() + " could not be read: " + err.Error()
		return errors.Join(err, kept.keep(directory))
	}
	if err := kept.keep(directory); err != nil {
		return err
	}
	_, err = io.WriteString(stdout, text)
	return err
}
