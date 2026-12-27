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
	"strings"

	"github.com/Costroid/costroid/internal/infra/tffiles"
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
var notRun = []string{"modules", "_modules", "examples", "example", "tests", "testdata", "fixtures"}

// foundTerraform is what a repository's files say of the Terraform it runs: the
// directories that hold some, from its root and in order, and whether it runs
// them through Terragrunt.
type foundTerraform struct {
	directories []string
	terragrunt  bool
	// units are the files of Terragrunt.
	units []string
	// modules are those it reads from repositories on GitHub.
	modules []moduleSource
	// opentofu says that they run OpenTofu.
	opentofu bool
	// wants is what a plan of each directory asks for, and environments are the
	// ones each is planned for.
	wants        map[string]*tffiles.Needs
	environments map[string][]planEnvironment
	// given are the variables that files of a directory give a value to by
	// themselves, and local the files that give one and that Git ignores.
	given, local map[string][]string
	// host is where the file init writes runs, for GitHub and GitLab.
	host string
	// beside says that the file reads the manifests of a cluster too.
	beside bool
	// aside are the directories that hold nothing Costroid prices, which the
	// workflow leaves out. unpriced says that none holds anything it does.
	aside    []string
	unpriced bool
}

// directory is the one directory the file plans, where it makes one plan. It is
// empty for several, for none, and for a repository of Terragrunt, which runs
// Terraform elsewhere.
func (f foundTerraform) directory() string {
	if planned, _ := f.jobs(); len(planned) == 1 {
		return planned[0].directory
	}
	return ""
}

// nameable says whether a pipeline can name the directory as it is.
func nameable(directory string) bool {
	return directory == "." || plainDirectory.MatchString(directory) && !yamlWord.MatchString(directory)
}

// needs writes a note of the shipped directory for what init found: the one
// directory, or why init named none.
func (f foundTerraform) needs(shipped string) string {
	return f.named(f.shippedNeeds(shipped))
}

// named names in a note the tool the repository runs.
func (f foundTerraform) named(note string) string {
	if f.opentofu {
		return openTofuNeeds.Replace(note)
	}
	return note
}

func (f foundTerraform) shippedNeeds(shipped string) string {
	directory := f.directory()
	switch {
	case directory != "" || !ownDirectory.MatchString(shipped):
		return inDirectory(shipped, directory)
	case f.terragrunt:
		return terragruntNeeds(shipped)
	case len(f.directories) == 0:
		return "init found no directory of Terraform to plan: it leaves out modules, examples and tests. " + shipped
	case len(f.directories) == 1:
		return fmt.Sprintf("init found Terraform in %q alone, a name it does not write for you. ", f.directories[0]) + shipped
	}
	named := listedDirectories(f.directories[:min(len(f.directories), namedDirectories)])
	if more := len(f.directories) - namedDirectories; more > 0 {
		named = strings.Replace(named, " and ", ", ", 1) + fmt.Sprintf(" and %d more", more)
	}
	return fmt.Sprintf("init found Terraform in %d directories, %s, and the file it wrote plans one. ", len(f.directories), named) + shipped
}

// namedDirectories is how many directories a note names before it counts the
// rest.
const namedDirectories = 4

// findTerraform reads the directories a repository runs Terraform in: those
// that hold some once the modules, the examples, the tests and what a tool
// downloaded are left out.
func findTerraform(root string) foundTerraform {
	holds, called := map[string]bool{}, map[string]bool{}
	terragrunt, units := false, []string(nil)
	tofu := map[string]bool{}
	var modules []moduleSource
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
		if strings.HasSuffix(name, ".hcl") && !strings.HasPrefix(name, ".") {
			if within, err := filepath.Rel(root, file); err == nil && entry.Type().IsRegular() {
				units = append(units, filepath.ToSlash(within))
				modules = append(modules, modulesOnGitHub(configurationOf(file))...)
			}
			terragrunt = terragrunt || isUnit(name)
			return nil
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
		if strings.HasSuffix(name, ".tofu") || strings.HasSuffix(name, ".tofu.json") {
			tofu[directory] = true
		}
		// A link or a pipe under such a name is not opened.
		if entry.Type().IsRegular() {
			source := configurationOf(file)
			if !slices.ContainsFunc(strings.Split(directory, "/"), func(part string) bool {
				return part != "modules" && part != "_modules" && slices.Contains(notRun, part)
			}) {
				modules = append(modules, modulesOnGitHub(source)...)
			}
			for _, module := range modulesOf(source) {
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
			// Terragrunt runs the modules themselves.
			return slices.Contains(notRun, part) && !(terragrunt && (part == "modules" || part == "_modules"))
		}) {
			own = append(own, directory)
		}
	}
	slices.Sort(own)
	if !terragrunt {
		units = nil
	}
	opentofu := openTofuRuns(root, append(unitDirectories(units), own...), slices.ContainsFunc(own, func(directory string) bool { return tofu[directory] }))
	found := foundTerraform{directories: own, terragrunt: terragrunt, units: units, modules: modules, opentofu: opentofu}
	if !terragrunt {
		found.readNeeds(root)
	}
	return found
}

// readNeeds reads what a plan of each directory asks for, and leaves out the
// directories whose plan would hold nothing to price.
func (f *foundTerraform) readNeeds(root string) {
	f.wants, f.environments = map[string]*tffiles.Needs{}, map[string][]planEnvironment{}
	f.given, f.local = map[string][]string{}, map[string][]string{}
	var priced, holds []string
	stated := false
	for _, directory := range f.directories {
		needs := tffiles.ReadNeeds(root, filepath.Join(root, filepath.FromSlash(directory)))
		f.wants[directory] = needs
		stated = stated || needs.Backend != ""
		if needs.Holds() {
			holds = append(holds, directory)
			if needs.Unread || needs.Modules || len(pricedClouds(needs)) > 0 {
				priced = append(priced, directory)
			}
		}
	}
	all := f.directories
	switch {
	case len(priced) > 0:
		f.directories = priced
	case len(holds) > 0:
		f.directories, f.unpriced = holds, true
	default:
		f.unpriced = true
	}
	for _, directory := range f.directories {
		f.environments[directory] = environmentsOf(root, directory, f.wants[directory], all)
		f.given[directory], f.local[directory] = valuesRead(root, directory, f.wants[directory])
	}
	// Where the others say where their state is, one that does not, names no
	// provider's settings and asks for a value that no file gives is a module.
	if run := slices.DeleteFunc(slices.Clone(f.directories), func(directory string) bool {
		needs := f.wants[directory]
		return stated && needs.Backend == "" && !configured(needs) && !needs.Unread && len(f.environments[directory]) == 0 && len(f.local[directory]) == 0 &&
			slices.ContainsFunc(needs.Variables, func(v tffiles.Variable) bool { return v.Required && !slices.Contains(f.given[directory], v.Name) })
	}); len(run) > 0 {
		f.directories = run
	}
	f.aside = slices.DeleteFunc(slices.Clone(all), func(directory string) bool { return slices.Contains(f.directories, directory) })
}

// modulesOf reads the directories the module blocks of a file name.
func modulesOf(source []byte) []string {
	var modules []string
	for _, match := range calledModule.FindAllSubmatch(source, -1) {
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

// configured says whether a provider block of the directory states something.
func configured(needs *tffiles.Needs) bool {
	for _, stated := range needs.Configured {
		if len(stated) > 0 {
			return true
		}
	}
	return false
}
