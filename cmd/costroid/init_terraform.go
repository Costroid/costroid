package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	planDirectory        = regexp.MustCompile(`(?m)^( +TF_DIRECTORY: ).*$`)
	jenkinsPlanDirectory = regexp.MustCompile(`(?m)^( +TF_DIRECTORY = ).*$`)
	// plainDirectory is a path that reads the same in YAML, in Groovy and in a
	// shell. A word YAML reads as something else, such as null, is no path of it.
	plainDirectory = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9._-]*(?:/[A-Za-z0-9_][A-Za-z0-9._-]*)*$`)
	yamlWord       = regexp.MustCompile(`(?i)^(?:null|true|false|yes|no|on|off|y|n)$`)
	// calledModule is a module block that names a directory. A block with
	// another in front of its source is not read, so what it calls counts as a
	// directory of its own.
	calledModule     = regexp.MustCompile(`(?m)^\s*module\s+"[^"]*"\s*\{[^{}]*?\bsource\s*=\s*"(\.\.?(?:/[^"]*)?)"`)
	terraformComment = regexp.MustCompile(`(?s:/\*.*?\*/)|(?m:^\s*(?:#|//).*$)`)
	// ownDirectory is what the notes say of a repository whose directory init
	// does not know.
	ownDirectory = regexp.MustCompile(`in infra/\. Set TF_DIRECTORY in (the \w+|it) to your own directory\.`)
)

// notRun names the directories whose Terraform nobody runs as it stands: modules
// for others to call, examples and what tests plan.
var notRun = []string{"modules", "examples", "example", "tests", "testdata", "fixtures"}

// foundTerraform is what a repository's files say of the Terraform it runs: the
// directories that hold some, from its root and in order, and whether it runs
// them through Terragrunt.
type foundTerraform struct {
	directories []string
	terragrunt  bool
}

// directory is the one directory found, when a pipeline can name it. It is empty
// for several, for none, and for a repository of Terragrunt, which runs
// Terraform elsewhere.
func (f foundTerraform) directory() string {
	if f.terragrunt || len(f.directories) != 1 {
		return ""
	}
	if own := f.directories[0]; own == "." || plainDirectory.MatchString(own) && !yamlWord.MatchString(own) {
		return own
	}
	return ""
}

// needs writes a note of the shipped directory for what init found: the one
// directory, or why init named none.
func (f foundTerraform) needs(shipped string) string {
	directory := f.directory()
	switch {
	case directory != "" || !ownDirectory.MatchString(shipped):
		return inDirectory(shipped, directory)
	case f.terragrunt:
		return "This repository runs Terraform through Terragrunt, and the file init wrote runs terraform alone. Change its plan step to one that saves a plan with Terragrunt. " + shipped
	case len(f.directories) == 0:
		return "init found no directory of Terraform to plan: it leaves out modules, examples and tests. " + shipped
	case len(f.directories) == 1:
		return fmt.Sprintf("init found Terraform in %q alone, a name it does not write for you. ", f.directories[0]) + shipped
	}
	var names []string
	for _, directory := range f.directories[:min(len(f.directories), namedDirectories)] {
		if directory == "." {
			directory = "the root"
		} else if !plainDirectory.MatchString(directory) {
			directory = strconv.Quote(directory)
		}
		names = append(names, directory)
	}
	if more := len(f.directories) - namedDirectories; more > 0 {
		names = append(names, fmt.Sprintf("%d more", more))
	}
	last := len(names) - 1
	return fmt.Sprintf("init found Terraform in %d directories, %s and %s, and the file it wrote plans one. ", len(f.directories), strings.Join(names[:last], ", "), names[last]) + shipped
}

// namedDirectories is how many directories a note names before it counts the
// rest.
const namedDirectories = 4

// findTerraform reads the directories a repository runs Terraform in: those
// that hold some once the modules, the examples, the tests and what a tool
// downloaded are left out.
func findTerraform(root string) foundTerraform {
	holds, called := map[string]bool{}, map[string]bool{}
	terragrunt := false
	// A directory that cannot be read names no file, and is no reason to stop.
	_ = filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fs.SkipDir
		}
		name := entry.Name()
		if entry.IsDir() {
			if file != root && (strings.HasPrefix(name, ".") || name == "node_modules") {
				return fs.SkipDir
			}
			return nil
		}
		if name == "terragrunt.hcl" {
			terragrunt = true
			return fs.SkipAll
		}
		if !slices.ContainsFunc([]string{".tf", ".tofu", ".tf.json", ".tofu.json"}, func(end string) bool { return strings.HasSuffix(name, end) }) {
			return nil
		}
		within, err := filepath.Rel(root, filepath.Dir(file))
		if err != nil {
			return nil
		}
		directory := filepath.ToSlash(within)
		holds[directory] = true
		// A link or a pipe under such a name is not opened.
		if entry.Type().IsRegular() {
			for _, module := range modulesOf(file) {
				if module = path.Join(directory, module); module != directory {
					called[module] = true
				}
			}
		}
		return nil
	})
	var own []string
	for directory := range holds {
		if !called[directory] && !slices.ContainsFunc(strings.Split(directory, "/"), func(part string) bool {
			return slices.Contains(notRun, part)
		}) {
			own = append(own, directory)
		}
	}
	slices.Sort(own)
	return foundTerraform{directories: own, terragrunt: terragrunt}
}

// modulesOf reads the directories the module blocks of a file name.
func modulesOf(file string) []string {
	var modules []string
	for _, match := range calledModule.FindAllSubmatch(configurationOf(file), -1) {
		modules = append(modules, string(match[1]))
	}
	return modules
}

// configurationOf reads a file of Terraform without its comments, and nothing
// of one it cannot read.
func configurationOf(file string) []byte {
	opened, err := os.Open(file)
	if err != nil {
		return nil
	}
	defer opened.Close()
	source, err := io.ReadAll(io.LimitReader(opened, 1<<20))
	if err != nil {
		return nil
	}
	return terraformComment.ReplaceAll(source, nil)
}

// inDirectory writes a note of the shipped directory for the one init found.
func inDirectory(needs, directory string) string {
	if directory == "" {
		return needs
	}
	where := directory + "/"
	if directory == "." {
		where = "the repository's root"
	}
	return ownDirectory.ReplaceAllString(needs, "in "+where+", the one directory of Terraform init found. If you run it in another, set TF_DIRECTORY in $1.")
}
