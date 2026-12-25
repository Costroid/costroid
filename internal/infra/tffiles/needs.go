package tffiles

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

// Needs is what a plan of a directory asks for beyond its own files, as those
// files and the ones of the modules beside them say.
type Needs struct {
	// Variables are the ones the directory declares, in the order of its files.
	Variables []Variable
	// Backend is where it says its state is, such as s3, or empty. Settings are
	// the ones it states of it.
	Backend  string
	Settings []string
	// Providers are the providers its resources, data sources and provider
	// blocks name, each by its source, such as hashicorp/aws, in order.
	Providers []string
	// Configured are the providers whose block in the directory states
	// something, each with the names of what it states.
	Configured map[string][]string
	// Azure is what the block of Azure's provider with no alias states, by
	// argument: a constant as it is, a variable of the directory as
	// ${var.name}, and anything else as ${}. It is nil where there is no such
	// block.
	Azure map[string]string
	// Regionless says that a block of AWS's provider in the directory states no
	// Region, or that there is no such block.
	Regionless bool
	// Types are the resources and data sources, each by its type.
	Types []string
	// Releases are the required_version of the directory and of the modules.
	Releases []string
	// Hosts are the ones that charts of Helm and data sources of HTTP name.
	Hosts []string
	// Modules says that it calls one that is not in the repository.
	Modules bool
	// Workspaces says that a value depends on the workspace.
	Workspaces bool
	// Unread says that a file could not be read, so any of this may lack
	// something.
	Unread bool
}

// Variable is a variable that a configuration declares.
type Variable struct {
	Name string
	// Required says that it has no default, and Secret that it is marked as
	// sensitive.
	Required, Secret bool
	// Allowed are the values its validation lists, where it lists any.
	Allowed []string
}

// Holds says whether the configuration plans anything.
func (n *Needs) Holds() bool {
	return n.Unread || n.Modules || len(n.Types) > 0
}

// ReadNeeds reads what a plan of the directory asks for. root bounds the
// modules it follows: one outside it counts as one that is not there.
func ReadNeeds(root, directory string) *Needs {
	r := newNeedsReader(root, directory)
	r.module(r.plan, 0)
	slices.Sort(r.needs.Providers)
	r.needs.Regionless = slices.Contains(r.needs.Providers, "hashicorp/aws") && (r.needs.Regionless || r.needs.Configured["hashicorp/aws"] == nil)
	return r.needs
}

func newNeedsReader(root, directory string) needsReader {
	if real, err := filepath.EvalSymlinks(root); err == nil && root != "" {
		if within, err := filepath.Rel(root, directory); err == nil {
			root, directory = real, filepath.Join(real, within)
		}
	}
	return needsReader{root: filepath.Clean(root), plan: filepath.Clean(directory), needs: &Needs{Configured: map[string][]string{}}, seen: map[string]bool{}}
}

type needsReader struct {
	// root is the repository's, and plan the directory the plan runs in.
	root, plan string
	needs      *Needs
	seen       map[string]bool
	files      int
	// named are the paths the configuration names, nil where no one asks.
	named map[string]bool
}

// planned names the files of a directory that Terraform or OpenTofu reads. A
// .tofu file stands for the .tf file of its name.
func planned(directory string) ([]string, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, err
	}
	var names, all []string
	for _, entry := range entries {
		if !entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			all = append(all, entry.Name())
		}
	}
	for _, name := range all {
		if of, tofu := strings.CutSuffix(name, ".tf"); tofu && slices.Contains(all, of+".tofu") {
			continue
		}
		if held := strings.TrimSuffix(name, ".json"); strings.HasSuffix(held, ".tf") || strings.HasSuffix(held, ".tofu") {
			names = append(names, name)
		}
	}
	return names, nil
}

func (r *needsReader) module(directory string, depth int) {
	if r.seen[directory] || depth > maxDepth {
		return
	}
	r.seen[directory] = true
	names, err := planned(directory)
	if errors.Is(err, fs.ErrNotExist) {
		// terraform init brings the ones under .terraform.
		r.needs.Modules = true
		return
	}
	if err != nil {
		r.needs.Unread = true
		return
	}
	// sources are the providers by the names this module gives them.
	sources := map[string]string{}
	var bodies []*hclsyntax.Body
	for _, name := range names {
		if r.files++; r.files > maxFiles {
			r.needs.Unread = true
			break
		}
		// Directories share a file by a link, which counts where it stays in the
		// repository.
		file, err := filepath.EvalSymlinks(filepath.Join(directory, name))
		if within, outside := filepath.Rel(r.root, file); err != nil || outside != nil || !filepath.IsLocal(within) {
			r.needs.Unread = true
			continue
		}
		body, _, err := parseFile(file)
		if err != nil {
			r.needs.Unread = true
			continue
		}
		bodies = append(bodies, body)
		for _, block := range body.Blocks {
			if block.Type == "terraform" {
				requiredSources(block.Body, sources)
			}
		}
	}
	for _, body := range bodies {
		if r.named != nil {
			r.paths(directory, body)
		}
		_ = hclsyntax.VisitAll(body, func(node hclsyntax.Node) hcl.Diagnostics {
			if e, ok := node.(*hclsyntax.ScopeTraversalExpr); ok && e.Traversal.RootName() == "terraform" && len(e.Traversal) > 1 {
				if of, ok := e.Traversal[1].(hcl.TraverseAttr); ok && of.Name == "workspace" {
					r.needs.Workspaces = true
				}
			}
			return nil
		})
		for _, block := range body.Blocks {
			r.block(directory, block, sources, depth)
		}
	}
}

func (r *needsReader) block(directory string, block *hclsyntax.Block, sources map[string]string, depth int) {
	n := r.needs
	label := ""
	if len(block.Labels) > 0 {
		label = block.Labels[0]
	}
	switch block.Type {
	case "resource", "data", "ephemeral":
		n.Types = include(n.Types, label)
		name, _, _ := strings.Cut(label, "_")
		if given := block.Body.Attributes["provider"]; given != nil {
			if of, ok := providerNamed(given.Expr); ok {
				name, _, _ = strings.Cut(of, ".")
			}
		}
		// What Terraform has built in needs no provider.
		if name != "terraform" {
			n.Providers = include(n.Providers, cmp.Or(sources[name], "hashicorp/"+name))
		}
		for of, attribute := range map[string]string{"helm_release": "repository", "http": "url"} {
			if label == of {
				n.Hosts = include(n.Hosts, hostOf(block.Body, attribute))
			}
		}
	case "provider":
		source := cmp.Or(sources[label], "hashicorp/"+label)
		n.Providers = include(n.Providers, source)
		if depth > 0 {
			return
		}
		if n.Configured[source] == nil {
			n.Configured[source] = []string{}
		}
		if source == "hashicorp/aws" && block.Body.Attributes["region"] == nil {
			n.Regionless = true
		}
		for name := range block.Body.Attributes {
			if name != "alias" && name != "version" {
				n.Configured[source] = include(n.Configured[source], name)
			}
		}
		for _, held := range block.Body.Blocks {
			n.Configured[source] = include(n.Configured[source], held.Type)
		}
		slices.Sort(n.Configured[source])
		if source == "hashicorp/azurerm" && block.Body.Attributes["alias"] == nil {
			n.Azure = statedIn(block.Body)
		}
	case "module":
		from, ok := constantText(block.Body, "source")
		if !ok || !strings.HasPrefix(from, "./") && !strings.HasPrefix(from, "../") && from != "." && from != ".." {
			n.Modules = true
			return
		}
		called := filepath.Join(directory, filepath.FromSlash(from))
		if within, err := filepath.Rel(r.root, called); err != nil || !filepath.IsLocal(within) {
			n.Modules = true
			return
		}
		r.module(called, depth+1)
	case "variable":
		if depth > 0 {
			return
		}
		secret := false
		if marked := block.Body.Attributes["sensitive"]; marked != nil {
			value, ok := constant(marked.Expr)
			secret = ok && string(value) == "true"
		}
		n.Variables = append(n.Variables, Variable{Name: label, Required: block.Body.Attributes["default"] == nil, Secret: secret, Allowed: allowedValues(label, block.Body)})
	case "terraform":
		if asked, ok := constantText(block.Body, "required_version"); ok {
			n.Releases = include(n.Releases, asked)
		}
		for _, held := range block.Body.Blocks {
			if depth > 0 || held.Type != "backend" && held.Type != "cloud" {
				continue
			}
			n.Backend = held.Type
			if len(held.Labels) > 0 {
				n.Backend = held.Labels[0]
			}
			for name := range held.Body.Attributes {
				n.Settings = include(n.Settings, name)
			}
			slices.Sort(n.Settings)
		}
	}
}

// statedIn is what the arguments of a block hold, as Needs.Azure words it. One
// that is null or an empty text states nothing.
func statedIn(body *hclsyntax.Body) map[string]string {
	stated := map[string]string{}
	for name, given := range body.Attributes {
		if value, ok := constant(given.Expr); ok {
			switch text, isText := textOf(given.Expr); {
			case strings.HasPrefix(text, "${"):
				stated[name] = "${}"
			case isText:
				stated[name] = text
			case string(value) != "null" && string(value) != `""`:
				stated[name] = string(value)
			}
			continue
		}
		stated[name] = "${}"
		if of, ok := providerNamed(given.Expr); ok && strings.HasPrefix(of, "var.") && strings.Count(of, ".") == 1 {
			stated[name] = "${" + of + "}"
		}
	}
	return stated
}

// allowedValues are the ones a validation of the form contains([...], var.name)
// lists, or none where no validation has that form.
func allowedValues(name string, variable *hclsyntax.Body) []string {
	for _, block := range variable.Blocks {
		if block.Type != "validation" || block.Body.Attributes["condition"] == nil {
			continue
		}
		call, ok := block.Body.Attributes["condition"].Expr.(*hclsyntax.FunctionCallExpr)
		if !ok || call.Name != "contains" || len(call.Args) != 2 {
			continue
		}
		list, ok := call.Args[0].(*hclsyntax.TupleConsExpr)
		if of, named := providerNamed(call.Args[1]); !ok || !named || of != "var."+name {
			continue
		}
		var values []string
		for _, e := range list.Exprs {
			if value, ok := textOf(e); ok {
				values = append(values, value)
			}
		}
		return values
	}
	return nil
}

// requiredSources adds the providers a terraform block names, by the name the
// module gives each.
func requiredSources(terraform *hclsyntax.Body, sources map[string]string) {
	for _, block := range terraform.Blocks {
		if block.Type != "required_providers" {
			continue
		}
		for name, given := range block.Body.Attributes {
			object, ok := given.Expr.(*hclsyntax.ObjectConsExpr)
			if !ok {
				continue
			}
			for _, item := range object.Items {
				if key, _ := providerNamed(item.KeyExpr); key != "source" {
					continue
				}
				if source, ok := textOf(item.ValueExpr); ok {
					parts := strings.Split(strings.ToLower(source), "/")
					if len(parts) == 1 {
						parts = append([]string{"hashicorp"}, parts...)
					}
					sources[name] = strings.Join(parts[len(parts)-2:], "/")
				}
			}
		}
	}
}

// constantText is an attribute that is a text and refers to nothing.
func constantText(body *hclsyntax.Body, name string) (string, bool) {
	given := body.Attributes[name]
	if given == nil {
		return "", false
	}
	return textOf(given.Expr)
}

func textOf(e hclsyntax.Expression) (string, bool) {
	value, ok := constant(e)
	var text string
	return text, ok && json.Unmarshal(value, &text) == nil && text != ""
}

// hostOf is the host an address over HTTPS names, or empty.
func hostOf(body *hclsyntax.Body, name string) string {
	text, _ := constantText(body, name)
	address, err := url.Parse(text)
	if err != nil || address.Scheme != "https" || address.Port() != "" {
		return ""
	}
	return address.Hostname()
}

// include adds a name to the ones held, once, and nothing for an empty one.
func include(held []string, name string) []string {
	if name == "" || slices.Contains(held, name) {
		return held
	}
	return append(held, name)
}

// Values names what a file of variables, or of the settings of a backend,
// gives a value to, or nothing where it is no such file.
func Values(path string) []string {
	if strings.HasSuffix(path, ".json") {
		data, err := readFile(path)
		if err != nil {
			return nil
		}
		return jsonKeys(data)
	}
	body, _, err := parseFile(path)
	if err != nil || len(body.Blocks) > 0 {
		return nil
	}
	var names []string
	for name := range body.Attributes {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func jsonKeys(data []byte) []string {
	var held map[string]json.RawMessage
	if json.Unmarshal(data, &held) != nil {
		return nil
	}
	var names []string
	for name := range held {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
