package main

import (
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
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
	terraformComment = regexp.MustCompile(`(?s)/\*.*?\*/|(?m:^\s*(?:#|//).*$)`)
	// ownDirectory is what the notes say of a repository whose directory init
	// does not know.
	ownDirectory = regexp.MustCompile(`in infra/\. Set TF_DIRECTORY in (the \w+|it) to your own directory\.`)
)

// notRun names the directories whose Terraform nobody runs as it stands: modules
// for others to call, examples and what tests plan.
var notRun = []string{"modules", "examples", "example", "tests", "testdata", "fixtures"}

// terraformDirectory answers the directory a repository runs Terraform in, from
// its root, when the files leave no other: one directory holds Terraform once
// the modules, the examples, the tests and what a tool downloaded are left out. It answers
// nothing for several, for none, and for a repository of Terragrunt, which runs
// Terraform elsewhere.
func terraformDirectory(root string) string {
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
	if terragrunt || len(own) != 1 {
		return ""
	}
	if own[0] != "." && (!plainDirectory.MatchString(own[0]) || yamlWord.MatchString(own[0])) {
		return ""
	}
	return own[0]
}

// modulesOf reads the directories the module blocks of a file name.
func modulesOf(file string) []string {
	opened, err := os.Open(file)
	if err != nil {
		return nil
	}
	defer opened.Close()
	source, err := io.ReadAll(io.LimitReader(opened, 1<<20))
	if err != nil {
		return nil
	}
	var modules []string
	for _, match := range calledModule.FindAllSubmatch(terraformComment.ReplaceAll(source, nil), -1) {
		modules = append(modules, string(match[1]))
	}
	return modules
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
